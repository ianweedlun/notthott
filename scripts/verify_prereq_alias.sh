#!/usr/bin/env bash
# verify_prereq_alias.sh — Verify Ask `prereqs for <quest title>` routing to
# quest.prereq (instead of falling through to item.fact) while preserving CSV
# quest.fact (`prereqs for quest 135`), `chain for X`, and non-quest fallback.
#
# Env:
#   PORT          loopback preview port (default 18801; any integer 1024..65535
#                 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18801}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-prereq-alias.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0

stop_preview() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in $(seq 1 25); do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  SERVER_PID=""
}

cleanup() {
  stop_preview
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Mode: EXTERNAL_BASE GET-only probes against $BASE_URL (no server started/stopped)"
else
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ] || [ "$PORT" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024..65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi

  BASE_URL="http://127.0.0.1:${PORT}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/api/v1/ask?q=prereqs%20for%20quest%20135" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then
      READY=1
      break
    fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_process_exited_early"
      tail -20 "$TMP_WORK/server.log" || true
      echo "SUMMARY pass_count=0 fail_count=1"
      exit 1
    fi
    sleep 0.2
  done
  if [[ "$READY" != "1" ]]; then
    echo "FAIL server_ready_timeout port=$PORT"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

PY_STATUS=0
PYTHONDONTWRITEBYTECODE=1 python3 -B - "$BASE_URL" "$DSN_RO" "$TMP_WORK/counts.json" <<'PY' || PY_STATUS=$?
import json
import os
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
import warnings
from html.parser import HTMLParser

import jsonschema

warnings.filterwarnings("ignore")

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
COUNTS_FILE = sys.argv[3]

pass_count = 0
fail_count = 0


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if len(detail) > 240:
        detail = detail[:240] + "..."
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))
    sys.stdout.flush()


def http_get(path, timeout=30):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return resp.status, resp.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


def ask_json(q):
    code, txt = http_get("/api/v1/ask?q=" + urllib.parse.quote(q))
    data = json.loads(txt) if code == 200 else {}
    return code, data


def sql_scalar(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=30,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:300]}")
    return r.stdout.strip()


class VisibleHTMLAudit(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.details_depth = 0
        self.skip_depth = 0
        self.in_h2 = False
        self.h2_texts = []
        self.visible_text = []
        self.visible_links = []

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag in ("script", "style"):
            self.skip_depth += 1
        elif tag == "details":
            self.details_depth += 1
        elif self.details_depth == 0 and self.skip_depth == 0:
            if tag == "h2":
                self.in_h2 = True
                self.h2_texts.append("")
            elif tag == "a" and "href" in d:
                self.visible_links.append(d["href"])

    def handle_endtag(self, tag):
        if tag in ("script", "style") and self.skip_depth > 0:
            self.skip_depth -= 1
        elif tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        elif tag == "h2" and self.in_h2:
            self.in_h2 = False

    def handle_data(self, data):
        if self.details_depth == 0 and self.skip_depth == 0:
            self.visible_text.append(data)
            if self.in_h2 and self.h2_texts:
                self.h2_texts[-1] += data


# SQL ground-truth checks (read-only)
q5_title = json.loads(sql_scalar("SELECT value_json::text FROM public.statements WHERE kind='quest' AND entity_id='5' AND property='title' LIMIT 1;"))
q5_prereq = json.loads(sql_scalar("SELECT value_json::text FROM public.statements WHERE kind='quest' AND entity_id='5' AND property='prereq' LIMIT 1;"))
q163_title = json.loads(sql_scalar("SELECT value_json::text FROM public.statements WHERE kind='quest' AND entity_id='163' AND property='title' LIMIT 1;"))
q64_title = json.loads(sql_scalar("SELECT value_json::text FROM public.statements WHERE kind='quest' AND entity_id='64' AND property='title' LIMIT 1;"))
q64_prereq_raw = sql_scalar("SELECT value_json::text FROM public.statements WHERE kind='quest' AND entity_id='64' AND property='prereq' LIMIT 1;")
q64_prereq = json.loads(q64_prereq_raw) if q64_prereq_raw else []
report(
    q5_title == "Jitters' Growling Gut" and q163_title == "Raven Hill" and any(p.get("quest") == 163 for p in q5_prereq) and q64_title == "The Forgotten Heirloom",
    "sql_ground_truth",
    f"q5={q5_title!r} q163={q163_title!r} q64={q64_title!r} q64_prereqs={len(q64_prereq)}",
)

# OpenAPI schema
spec_code, spec_txt = http_get("/api/v1/openapi.json")
spec = json.loads(spec_txt) if spec_code == 200 else {}
ask_schema = (spec.get("components") or {}).get("schemas", {}).get("AskResult")
resolver = jsonschema.RefResolver.from_schema(spec) if spec else None
sampled_responses = []


def check_ask(name, q, cond_fn):
    code, data = ask_json(q)
    sampled_responses.append((q, code, data))
    ok = code == 200 and cond_fn(data)
    report(ok, name, f"code={code} intent={data.get('intent')} status={data.get('status')} reason={data.get('reason')} entity={((data.get('entity') or {}).get('id'))} main={str(data.get('main', ''))[:80]!r}")
    return data


def is_quest_prereq(d, qid):
    return (
        d.get("intent") == "quest.prereq"
        and f"quest · {qid}" in (d.get("trace") or [])
        and f"(#{qid})" in str(d.get("main", ""))
    )


# 1-9: Positive title-alias cases
check_ask(
    "alias_jitters_prereqs_for",
    "prereqs for Jitters' Growling Gut",
    lambda d: is_quest_prereq(d, 5) and d.get("status") == "answered" and "Raven Hill" in str(d.get("main", "")),
)
check_ask(
    "alias_jitters_prereq_of",
    "prereq of Jitters' Growling Gut",
    lambda d: is_quest_prereq(d, 5) and d.get("status") == "answered",
)
check_ask(
    "alias_jitters_prerequisite_for",
    "prerequisite for Jitters' Growling Gut",
    lambda d: is_quest_prereq(d, 5) and d.get("status") == "answered",
)
check_ask(
    "alias_jitters_prerequisites_for",
    "prerequisites for Jitters' Growling Gut",
    lambda d: is_quest_prereq(d, 5) and d.get("status") == "answered",
)
check_ask(
    "alias_jitters_what_are_prereqs_of",
    "What are prerequisites of Jitters' Growling Gut?",
    lambda d: is_quest_prereq(d, 5) and d.get("status") == "answered",
)

for tag, q in [
    ("alias_heirloom_prereqs_for", "prereqs for The Forgotten Heirloom"),
    ("alias_heirloom_prerequisites_for", "prerequisites for The Forgotten Heirloom"),
    ("alias_heirloom_prerequisite_for", "prerequisite for The Forgotten Heirloom"),
    ("alias_heirloom_what_are_prereqs_for", "What are the prerequisites for The Forgotten Heirloom?"),
]:
    check_ask(
        tag,
        q,
        lambda d: is_quest_prereq(d, 64),
    )

# Controls
check_ask(
    "control_prereqs_quest_135",
    "prereqs for quest 135",
    lambda d: d.get("intent") == "quest.fact" and d.get("status") == "answered",
)
check_ask(
    "control_chain_quest_135",
    "chain for quest 135",
    lambda d: d.get("intent") == "quest.fact" and d.get("status") == "answered",
)
check_ask(
    "control_chain_jitters",
    "chain for Jitters' Growling Gut",
    lambda d: d.get("intent") == "chain" and d.get("status") == "answered" and isinstance((d.get("view") or {}).get("edges"), list),
)
check_ask(
    "control_chain_heirloom_edges",
    "chain for The Forgotten Heirloom",
    lambda d: (
        d.get("intent") == "chain"
        and d.get("status") == "answered"
        and isinstance(d.get("view"), dict)
        and "edges" in d["view"]
        and isinstance(d["view"]["edges"], list)
        and (len(q64_prereq) > 0 or len(d["view"]["edges"]) == 0)
    ),
)
check_ask(
    "control_chain_of_quest_5",
    "chain of quest 5",
    lambda d: d.get("intent") == "chain" and d.get("status") == "answered" and isinstance((d.get("view") or {}).get("edges"), list),
)
check_ask(
    "control_next_quest_after_5",
    "What is the next quest after quest 5",
    lambda d: d.get("intent") == "chain" and d.get("status") == "answered" and isinstance((d.get("view") or {}).get("edges"), list),
)
check_ask(
    "control_canonical_wave4_q5",
    "What do I need to do before quest 5?",
    lambda d: is_quest_prereq(d, 5) and d.get("status") == "answered",
)
check_ask(
    "control_prereq_of_heirloom",
    "prereqs of The Forgotten Heirloom",
    lambda d: is_quest_prereq(d, 64),
)
check_ask(
    "control_nonexistent_falls_through",
    "prereqs for ZxqwNonexistentQuest999",
    lambda d: d.get("intent") != "quest.prereq",
)
check_ask(
    "control_nonquest_frostbolt_honest",
    "prereqs for Frostbolt",
    lambda d: d.get("intent") != "quest.prereq" or d.get("status") == "not_found",
)
check_ask(
    "control_nonchain_map_locate",
    "Where is Jitters?",
    lambda d: d.get("status") == "answered" and isinstance(d.get("view"), dict) and "edges" not in d["view"],
)

# OpenAPI AskResult validation on EVERY fetched /api/v1/ask response (zero exclusions)
total_fetched = len(sampled_responses)
distinct_queries = len({q for q, _, _ in sampled_responses})
openapi_checked = 0
openapi_failures = 0
for q, code, data in sampled_responses:
    openapi_checked += 1
    if code == 200 and ask_schema and resolver:
        try:
            jsonschema.validate(instance=data, schema=ask_schema, resolver=resolver)
        except Exception as e:
            openapi_failures += 1
            print(f"SCHEMA_ERR {q!r}: {e}")
    else:
        openapi_failures += 1
        print(f"SCHEMA_ERR {q!r}: code={code} missing schema/resolver")
report(
    total_fetched >= 20 and distinct_queries >= 20 and openapi_checked == total_fetched and openapi_failures == 0,
    "openapi_askresult_all",
    f"openapi_valid={openapi_checked - openapi_failures}/{total_fetched} distinct={distinct_queries} checked={openapi_checked} failures={openapi_failures}",
)

# HTML render checks
for tag, q, must_name, req_links in [
    ("html_heirloom", "prereqs for The Forgotten Heirloom", "Forgotten Heirloom", [f"/quests/{p['quest']}" for p in q64_prereq if p.get("quest")]),
    ("html_jitters", "prereqs for Jitters' Growling Gut", "Jitters", ["/quests/163"]),
]:
    hcode, html = http_get("/ask?q=" + urllib.parse.quote(q))
    parser = VisibleHTMLAudit()
    parser.feed(html)
    vis = " ".join(parser.visible_text)
    h2s = [h.strip() for h in parser.h2_texts if h.strip()]
    has_links = all(any(href.startswith(req) for href in parser.visible_links) for req in req_links)
    ok_html = (
        hcode == 200
        and len(h2s) >= 1
        and must_name in vis
        and all("No match" not in h for h in h2s)
        and "quest.prereq" not in vis
        and has_links
    )
    report(ok_html, tag, f"code={hcode} h2s={h2s[:2]} req_links={req_links} has_links={has_links}")

with open(COUNTS_FILE, "w", encoding="utf-8") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)

sys.exit(1 if fail_count > 0 else 0)
PY

if [[ "$SELF_STARTED" == "1" ]]; then
  stop_preview
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_still_bound_after_stop port=$PORT"
    exit 1
  fi
fi

PASS_COUNT="$(python3 -c "import json; d=json.load(open('$TMP_WORK/counts.json')); print(d['pass_count'])" 2>/dev/null || echo 0)"
FAIL_COUNT="$(python3 -c "import json; d=json.load(open('$TMP_WORK/counts.json')); print(d['fail_count'])" 2>/dev/null || echo 1)"
echo "SUMMARY pass_count=$PASS_COUNT fail_count=$FAIL_COUNT"
if [[ "$FAIL_COUNT" -gt 0 ]] || [[ "$PY_STATUS" -ne 0 ]]; then
  exit 1
fi
exit 0
