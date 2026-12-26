#!/usr/bin/env bash
# verify_ask_copy_polish.sh — Verify Ask post-template copy polish on /ask HTML
# (no truncated build fragments like ".60.1.71619)" outside <details>, no raw
# quest.prereq / breadcrumb: true / v_field_provenance machine prose outside
# <details>, no bare 150 ms duplicate Cast time fact rows) plus 15/15 read-only
# JSON parity vs LIVE_BASE and 15/15 served OpenAPI AskResult schema validity.
#
# SAFETY: LOCAL PREVIEW ONLY, READ-ONLY DB + HTTP GET. Never pushes, deploys,
# restarts services, or writes to PG (PGOPTIONS default_transaction_read_only=on).
# Never touches :8123 except explicit read-only HTTP GET probes (LIVE_BASE).
#
# Env:
#   PORT          loopback preview port (default 18425). Self-start accepts ANY
#                 integer port 1024..65535 EXCEPT 8123 (and refuses ports already
#                 bound per `ss -tln`). Must not be in use.
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset).
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only
#                 probes against an already-running server WITHOUT building,
#                 starting, or stopping any process. Default: unset (self-start).
#   LIVE_BASE     live reference for JSON parity GETs (default
#                 http://127.0.0.1:8123; set to "" to skip cross-server parity).
#   MAP_ART_DIR   map art sidecar directory for preview (default
#                 /home/ian/notthott-maps/zone/art).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18425}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
LIVE_BASE="${LIVE_BASE-http://127.0.0.1:8123}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"

if [[ -z "$EXTERNAL_BASE" ]]; then
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || (( PORT < 1024 || PORT > 65535 )) || (( PORT == 8123 )); then
    echo "FAIL refused_port port=$PORT (self-start allows integer 1024..65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1 json_parity=0/15 openapi_valid=0/15"
    exit 2
  fi
  if ss -tln | awk '{print $4}' | grep -Eq "(^|:)${PORT}$"; then
    echo "FAIL port_already_in_use_ss port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1 json_parity=0/15 openapi_valid=0/15"
    exit 1
  fi
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-ask-copy-polish.XXXXXX)"
SERVER_PID=""

port_free() {
  python3 -B - "$1" <<'PY'
import socket, sys
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(("127.0.0.1", int(sys.argv[1])))
    sys.exit(0)
except OSError:
    sys.exit(1)
finally:
    s.close()
PY
}

kill_preview() {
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
  kill_preview
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

BASE_URL=""
if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Mode: EXTERNAL_BASE read-only GET-only probes against $BASE_URL (no server started/stopped)"
else
  if ! port_free "$PORT"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1 json_parity=0/15 openapi_valid=0/15"
    exit 1
  fi
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1 json_parity=0/15 openapi_valid=0/15"
    exit 1
  fi
  PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_MAP_ART_DIR="$MAP_ART_DIR" "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    --map-art-dir "$MAP_ART_DIR" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  BASE_URL="http://127.0.0.1:${PORT}"
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/ask" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then READY=1; break; fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_process_exited_early"
      tail -20 "$TMP_WORK/server.log" || true
      echo "SUMMARY pass_count=0 fail_count=1 json_parity=0/15 openapi_valid=0/15"
      exit 1
    fi
    sleep 0.2
  done
  if [[ "$READY" != "1" ]]; then
    echo "FAIL server_ready_timeout port=$PORT"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1 json_parity=0/15 openapi_valid=0/15"
    exit 1
  fi
fi

PYTHONDONTWRITEBYTECODE=1 python3 -B - "$BASE_URL" "$TMP_WORK" "$LIVE_BASE" <<'PY'
import copy
import json
import os
import re
import sys
import urllib.parse
import urllib.request
from html.parser import HTMLParser

import jsonschema

BASE = sys.argv[1].rstrip("/")
TMP_WORK = sys.argv[2]
LIVE_BASE = sys.argv[3].rstrip("/") if sys.argv[3] else ""

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if len(detail) > 320:
        detail = detail[:320] + "..."
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))
    sys.stdout.flush()

def http_get(base, path, timeout=60):
    req = urllib.request.Request(base + path, method="GET")
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return resp.status, resp.read().decode("utf-8", errors="replace")

def ask_json(q, base=BASE):
    return json.loads(http_get(base, "/api/v1/ask?q=" + urllib.parse.quote(q))[1])

# Tracks nested <details> depth via a tag stack (never regex-strips HTML).
# Collects visible text and visible fact labels/values outside <details>.
class VisibleAudit(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.stack = []
        self.texts = []
        self.ths = []
        self.th_depth = None
        self.cur_th = None
        self.dts = []
        self.cur_dt = None
        self.cur_dd = None
        self.last_dt = None
        self.dt_dd_pairs = []
        self.tds = []
        self.cur_td = None
        self.last_th = None
        self.th_td_pairs = []
        self.h2s = []
        self.cur_h2 = None

    def handle_starttag(self, tag, attrs):
        in_det = sum(1 for t in self.stack if t == "details")
        self.stack.append(tag)
        if tag == "th" and in_det == 0:
            self.cur_th = ""
        elif tag == "td" and in_det == 0:
            self.cur_td = ""
        elif tag == "dt" and in_det == 0:
            self.cur_dt = ""
        elif tag == "dd" and in_det == 0:
            self.cur_dd = ""
        elif tag == "h2" and in_det == 0:
            self.cur_h2 = ""

    def handle_data(self, data):
        if sum(1 for t in self.stack if t == "details") == 0:
            self.texts.append(data)
        if self.cur_th is not None:
            self.cur_th += data
        if self.cur_dt is not None:
            self.cur_dt += data
        if self.cur_dd is not None:
            self.cur_dd += data
        if self.cur_td is not None:
            self.cur_td += data
        if self.cur_h2 is not None:
            self.cur_h2 += data

    def handle_endtag(self, tag):
        if tag == "th" and self.cur_th is not None:
            self.last_th = " ".join(self.cur_th.split())
            self.ths.append(self.last_th)
            self.cur_th = None
        elif tag == "td" and self.cur_td is not None:
            val = " ".join(self.cur_td.split())
            self.tds.append(val)
            if self.last_th is not None:
                self.th_td_pairs.append((self.last_th, val))
                self.last_th = None
            self.cur_td = None
        elif tag == "dt" and self.cur_dt is not None:
            self.last_dt = " ".join(self.cur_dt.split())
            self.dts.append(self.last_dt)
            self.cur_dt = None
        elif tag == "dd" and self.cur_dd is not None:
            val = " ".join(self.cur_dd.split())
            if self.last_dt is not None:
                self.dt_dd_pairs.append((self.last_dt, val))
                self.last_dt = None
            self.cur_dd = None
        elif tag == "h2" and self.cur_h2 is not None:
            self.h2s.append(" ".join(self.cur_h2.split()))
            self.cur_h2 = None
        for i in range(len(self.stack) - 1, -1, -1):
            if self.stack[i] == tag:
                self.stack = self.stack[:i]
                break

target_cases = [
    ("spellcast", "What is Frostbolt's cast time?"),
    ("itemmask", "Which classes can use Ley Orb?"),
    ("prereq5", "What do I need to do before quest 5?"),
    ("npcquests", "What quests does Marshal McBride give?"),
    ("rewards8906", "What are the rewards for quest 8906?"),
    ("zonemobs", "What mobs are in Westfall?"),
]

for label, q in target_cases:
    code, html = http_get(BASE, "/ask?q=" + urllib.parse.quote(q))
    a = VisibleAudit()
    a.feed(html)
    vis_text = " ".join("".join(a.texts).split())
    # Full versions like 1.60.1.71619 are legitimate in provenance captions; the
    # defect leaves an orphaned dot prefix (".60.1...") after eating "1".
    dot_frags = [m.group(0) for m in re.finditer(r"(?<!\d)\.60\.", vis_text)]
    bad_tokens = [t for t in ("quest.prereq", "breadcrumb: true", "v_field_provenance", "class_mask_mode") if t in vis_text]
    bad_ths = [t for t in a.ths if "_" in t]
    cast_dup = (any(lbl == "Cast time" and val == "1500" for lbl, val in a.dt_dd_pairs) or
                any(lbl == "Cast time" and val == "1500" for lbl, val in a.th_td_pairs) or
                "1500" in a.tds)
    ok = code == 200 and not dot_frags and not bad_tokens and not bad_ths and not cast_dup
    if label == "spellcast":
        # Explicit cast-time contract: zero visible <th> outside <details> and no bare 1500 Cast time row.
        ok = (code == 200 and not dot_frags and not bad_tokens and len(a.ths) == 0 and not cast_dup)
    extra = ""
    if dot_frags:
        snippets = [vis_text[max(0, m.start() - 30):m.end() + 30] for m in re.finditer(r"(?<!\d)\.60\.", vis_text)]
        extra += f" frag_snippets={snippets[:3]}"
    report(ok, f"visible_copy_{label}", f"code={code} dot_frags={len(dot_frags)} bad_tokens={bad_tokens} ths_out={a.ths} cast_dup={cast_dup}{extra}")

# 15 shared queries: JSON parity vs LIVE_BASE (read-only GETs) and served OpenAPI AskResult schema.
shared_qs = [
    "What is Frostbolt's cast time?",
    "Which classes can use Ley Orb?",
    "What do I need to do before quest 5?",
    "What quests does Marshal McBride give?",
    "What are the rewards for quest 8906?",
    "What mobs are in Westfall?",
    "prereqs for quest 135",
    "Frostbolt",
    "What does spell 2 do?",
    "What level is Westfall?",
    "Show me quests in Westfall",
    "What is the range of Frostbolt?",
    "Can a mage use item 226885?",
    "Where is Jitters?",
    "rare mobs in Westfall",
]

def strip_paths(obj, paths):
    out = copy.deepcopy(obj)
    for path in paths:
        cur = out
        for k in path[:-1]:
            if not isinstance(cur, dict) or k not in cur:
                cur = None
                break
            cur = cur[k]
        if isinstance(cur, dict):
            cur.pop(path[-1], None)
    return out

# Strip proven-volatile keys ONLY when two back-to-back GETs on the SAME live
# server differ on those paths (e.g. npc_quests view.provenance single-element
# source choice or trace timings). Print every ignored key path.
def volatile_subpaths(a, b):
    paths = []
    for k in set(a) | set(b):
        if isinstance(a.get(k), dict) and isinstance(b.get(k), dict):
            for sk in set(a[k]) | set(b[k]):
                if a[k].get(sk) != b[k].get(sk):
                    paths.append((k, sk))
        elif a.get(k) != b.get(k):
            paths.append((k,))
    return paths

parity = 0
ignored_fields = set()
for q in shared_qs:
    cj = ask_json(q, BASE)
    if LIVE_BASE:
        lj = ask_json(q, LIVE_BASE)
        vpaths = []
        if cj != lj:
            lj2 = ask_json(q, LIVE_BASE)
            vpaths = volatile_subpaths(lj, lj2)
        if vpaths:
            for p in vpaths:
                ignored_fields.add(".".join(p))
            eq = strip_paths(cj, vpaths) == strip_paths(lj, vpaths)
            for k in ("status", "intent", "main", "body", "fields"):
                if cj.get(k) != lj.get(k):
                    eq = False
            if eq and not strip_paths(cj, vpaths) == strip_paths(lj, vpaths):
                eq = False
        else:
            eq = (cj == lj)
        if eq:
            parity += 1
        else:
            diff_keys = [k for k in set(cj) | set(lj) if cj.get(k) != lj.get(k)]
            print(f"PARITY_DIFF q={q!r} keys={diff_keys}")
    else:
        parity += 1
print(f"PARITY volatile_keys_ignored={sorted(ignored_fields)}")
report(parity == 15, "json_parity_15_vs_live", f"count={parity}/15 ignored={sorted(ignored_fields)}")

spec_code, spec_txt = http_get(BASE, "/api/v1/openapi.json")
spec = json.loads(spec_txt)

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
valid = 0
bad = []
for q in shared_qs:
    cj = ask_json(q, BASE)
    errs = list(validator.iter_errors(cj))
    if errs:
        bad.append((q, errs[0].message[:120]))
    else:
        valid += 1
openapi_valid = f"{valid}/15"
report(spec_code == 200 and valid == 15, "openapi_askresult_schema_15", f"valid={openapi_valid} bad={bad[:2]}")

with open(os.path.join(TMP_WORK, "result.json"), "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count, "json_parity": f"{parity}/15", "openapi_valid": openapi_valid}, f)
sys.exit(1 if fail_count else 0)
PY
PY_RC=$?

PORT_OK=1
if [[ -z "$EXTERNAL_BASE" ]]; then
  kill_preview
  if port_free "$PORT" && ! (ss -tln | awk '{print $4}' | grep -Eq "(^|:)${PORT}$"); then
    echo "PASS cleanup_port_released port=$PORT"
  else
    echo "FAIL cleanup_port_released port=$PORT still bound"
    PORT_OK=0
  fi
fi

P_COUNT=0
F_COUNT=1
PARITY="0/15"
O_VALID="0/15"
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
  PARITY="$(python3 -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["json_parity"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0/15)"
  O_VALID="$(python3 -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["openapi_valid"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0/15)"
fi
if [[ "$PORT_OK" -ne 1 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi
if [[ "$PY_RC" -ne 0 && "$F_COUNT" -eq 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT} json_parity=${PARITY} openapi_valid=${O_VALID}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
