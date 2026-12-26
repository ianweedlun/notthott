#!/usr/bin/env bash
# verify_ask_json_main.sh — Verify /api/v1/ask JSON `main` projection carries
# value-bearing Wave 3 spell-attribute and item class-mask answers (not hollow
# "Frostbolt — Rank 1" / "Name Ley Orb"), matching /ask HTML Headline wording,
# with OpenAPI AskResult schema conformance on every sampled JSON response.
#
# SAFETY: LOCAL READ-ONLY PREVIEW ONLY. Never restarts or modifies an external
# server. All preview DB sessions run read-only enforced BOTH via DSN
# options='-c default_transaction_read_only=on' AND PGOPTIONS. Probes only HTTP
# GET requests. Never uses port 8123 for self-started previews.
#
# Env:
#   PORT          loopback preview port (default 18371; 8123 refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset)
#   EXTERNAL_BASE optional base URL of an already-running server (e.g.
#                 http://127.0.0.1:8123 for read-only pre-fix sabotage GETs).
#                 When set, NO preview server is started or stopped; HTTP GETs
#                 are issued against EXTERNAL_BASE only.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18371}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

if [[ -z "$EXTERNAL_BASE" && "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_8123 (production port is never used for self-start)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-ask-json-main.XXXXXX)"
SERVER_PID=""
PORT_OK=1
BASE_URL=""

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    for _ in $(seq 1 25); do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/ask" 2>/dev/null || true)"
  if [[ "$CODE" != "200" ]]; then
    echo "FAIL external_base_unreachable base=$BASE_URL code=$CODE"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  echo "Probing EXTERNAL_BASE=$BASE_URL with read-only HTTP GETs (no server lifecycle changes)..."
else
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  BASE_URL="http://127.0.0.1:${PORT}"
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/ask" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$ROOT" "$TMP_WORK/result.json" <<'PY'
import html
import json
import sys
import urllib.parse
import urllib.request

import jsonschema

BASE = sys.argv[1].rstrip("/")
ROOT = sys.argv[2]
RESULT_FILE = sys.argv[3]

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if len(detail) > 260:
        detail = detail[:260] + "..."
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))
    sys.stdout.flush()

def http_get(path):
    with urllib.request.urlopen(BASE + path, timeout=60) as resp:
        return resp.status, resp.read().decode("utf-8", errors="replace")

def ask_json(q):
    code, txt = http_get("/api/v1/ask?q=" + urllib.parse.quote(q))
    return code, json.loads(txt)

def ask_html(q):
    code, txt = http_get("/ask?q=" + urllib.parse.quote(q))
    return code, txt

# (name, query, expected_status, expected_intent_or_None, main_substrings, main_absent, body_substrings)
checks = [
    ("cast_time_possessive", "What is Frostbolt's cast time?", "answered", "spell.attr",
     ["Frostbolt", "Cast time: 1.5 sec", "1500 ms"], ["$"], ["cast_time_ms", "116"]),
    ("cast_time_of", "What is the cast time of Frostbolt?", "answered", "spell.attr",
     ["Cast time: 1.5 sec"], ["Tome of Frostbolt", "$"], ["cast_time_ms"]),
    ("range_of", "What is the range of Frostbolt?", "answered", "spell.attr",
     ["Range", "30"], ["$"], ["range_min_yards", "range_max_yards"]),
    ("cooldown_of", "What is the cooldown of Frostbolt?", "answered", "spell.attr",
     ["Cooldown", "none"], ["not recorded"], ["cooldown_ms"]),
    ("duration_last", "How long does Frostbolt last?", "answered", "spell.attr",
     ["Duration: 5 sec"], ["not recorded"], ["duration_ms"]),
    ("gcd_of", "What is Frostbolt's GCD?", "answered", "spell.attr",
     ["Global cooldown", "1.5 sec"], ["$"], ["gcd_ms"]),
    ("ley_orb_classes", "Which classes can use Ley Orb?", "answered", "item.class_mask",
     ["Ley Orb", "Mage"], ["Name Ley Orb"], ["AllowableClass", "armor/skill proficiency"]),
    ("black_mageweave_robe_classes_unrestricted", "Which classes can use Black Mageweave Robe?", "answered", "item.class_mask",
     ["No explicit class restriction", "client mask"], ["Warrior"], ["AllowableClass = -1"]),
    ("item_22011_classes_unrestricted", "Which classes can use item 22011?", "answered", "item.class_mask",
     ["No explicit class restriction"], ["Name "], ["AllowableClass = -1"]),
    ("item_22011_can_mage_yes", "Can a mage use item 22011?", "answered", "item.class_mask",
     ["Allowed by client class mask", "no class restriction recorded"], ["Not allowed"], ["AllowableClass = -1"]),
    ("item_226885_classes_hunter", "Which classes can use item 226885?", "answered", "item.class_mask",
     ["Hunter"], ["Mage"], ["Hunter"]),
    ("what_classes_item_226885", "What classes can use item 226885?", "answered", "item.class_mask",
     ["Classes (client mask): Hunter"], ["Mage"], ["AllowableClass"]),
    ("item_226885_can_mage_no", "Can a mage use item 226885?", "answered", "item.class_mask",
     ["Not allowed by client class mask: Mage"], [], ["Hunter"]),
    ("item_226885_can_hunter_yes", "Can a hunter use item 226885?", "answered", "item.class_mask",
     ["Allowed by client class mask: Hunter"], ["Not allowed"], ["bit 2 set"]),
    ("nonexistent_item_id_not_found", "Can a mage use item 99999999?", "not_found", None,
     [], [], []),
]

fetched = {}
for name, q, want_status, want_intent, main_has, main_no, body_has in checks:
    try:
        jc, j = ask_json(q)
        hc, h = ask_html(q)
        m = j.get("main") if isinstance(j.get("main"), str) else ""
        b = j.get("body") if isinstance(j.get("body"), str) else ""
        ok = (
            jc == 200 and hc == 200
            and j.get("status") == want_status
            and (want_intent is None or j.get("intent") == want_intent)
            and isinstance(j.get("status"), str) and j.get("status") != ""
            and isinstance(j.get("intent"), str) and j.get("intent") != ""
            and m != ""
            and all(s in m for s in main_has)
            and all(s not in m for s in main_no)
            and all(s in b for s in body_has)
        )
        # On answered pages, JSON main text is part of the /ask HTML rendering too.
        if want_status == "answered":
            ok = ok and (html.unescape(m) in html.unescape(h) or m in h)
        report(ok, name, f"status={j.get('status')} intent={j.get('intent')} main={m!r} body={b!r}")
        fetched[name] = j
    except Exception as e:
        report(False, name, f"error={e}")

# Ambiguous bare dual-name conflict must stay ambiguous with both item IDs linked.
try:
    _, j = ask_json("Can a mage use Beastmaster's Bindings?")
    cands = j.get("candidates") or []
    ids = [c.get("id") for c in cands if isinstance(c, dict) and c.get("kind") == "item"]
    ok = j.get("status") == "ambiguous" and 22011 in ids and 226885 in ids and len(cands) >= 2
    report(ok, "beastmasters_bindings_ambiguous_conflict",
           f"status={j.get('status')} intent={j.get('intent')} candidate_ids={ids} main={j.get('main')!r}")
    fetched["ambiguous_beastmasters"] = j
except Exception as e:
    report(False, "beastmasters_bindings_ambiguous_conflict", f"error={e}")

# Negative controls stay on their pre-existing intents.
controls = [
    ("control_mana_cost_ambiguous_spell_fact", "What is the mana cost of Frostbolt?",
     lambda j: j.get("intent") == "spell.fact" and j.get("status") == "ambiguous" and (j.get("candidates") or [{}])[0].get("id") == 116),
    ("control_turn_in_quest_5", "Who do I turn in quest 5 to?",
     lambda j: "Turn in to Chef Grual" in (j.get("main") or "") and "272" in (j.get("main") or "")),
]
for name, q, pred in controls:
    try:
        _, j = ask_json(q)
        report(bool(pred(j)), name, f"intent={j.get('intent')} status={j.get('status')} main={j.get('main')!r}")
        fetched[name] = j
    except Exception as e:
        report(False, name, f"error={e}")

# OpenAPI AskResult schema validation for every sampled JSON envelope.
spec = json.load(open(ROOT + "/head/internal/surfaces/apiv1/openapi.json"))
def resolve_refs(node):
    if isinstance(node, dict):
        if "$ref" in node and node["$ref"].startswith("#/"):
            cur = spec
            for part in node["$ref"][2:].split("/"):
                cur = cur[part]
            return resolve_refs(cur)
        return {k: resolve_refs(v) for k, v in node.items() if k != "$ref"}
    if isinstance(node, list):
        return [resolve_refs(x) for x in node]
    return node

validator = jsonschema.Draft202012Validator(resolve_refs({"$ref": "#/components/schemas/AskResult"}))
bad = []
for name, j in fetched.items():
    errs = list(validator.iter_errors(j))
    if errs:
        bad.append((name, errs[0].message[:120]))
    st = j.get("status")
    it = j.get("intent")
    mn = j.get("main")
    if not (isinstance(st, str) and st and isinstance(it, str) and it and isinstance(mn, str) and mn):
        bad.append((name, "empty status/intent/main"))
report(not bad and len(fetched) == len(checks) + 3, "openapi_askresult_schema_all_sampled",
       f"valid={len(fetched)-len(bad)}/{len(fetched)} bad={bad[:3]}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
sys.exit(1 if fail_count else 0)
PY
PY_RC=$?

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

if [[ -z "$EXTERNAL_BASE" ]]; then
  if python3 - "$PORT" <<'PY'
import socket, sys
p = int(sys.argv[1])
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(("127.0.0.1", p))
    sys.exit(0)
except OSError:
    sys.exit(1)
finally:
    s.close()
PY
  then
    PORT_OK=1
    echo "PASS cleanup_port_released port=$PORT"
  else
    PORT_OK=0
    echo "FAIL cleanup_port_released port=$PORT still bound"
  fi
fi

P_COUNT=0
F_COUNT=1
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
fi
if [[ "$PORT_OK" -ne 1 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi
if [[ "$PY_RC" -ne 0 && "$F_COUNT" -eq 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
