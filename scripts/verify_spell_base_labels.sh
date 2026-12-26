#!/usr/bin/env bash
# verify_spell_base_labels.sh — Verify friendly labels and unit-bearing values
# for the six spell base-fact fields on SSR /spells/<id> pages while keeping raw
# numeric fields in /api/v1/spells/<id> and raw provenance <details> untouched.
#
# Env:
#   PORT  loopback preview port (default 18381; port 8123 is refused)
#   DSN   PostgreSQL DSN (default served DB read-only target:
#         dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#         also honors NOTTHOTT_DSN when DSN is unset)
#
# Self-starts a read-only preview on 127.0.0.1:$PORT (PGOPTIONS and DSN options
# both set default_transaction_read_only=on), checks HTML via inline python
# html.parser (never committed as .py) and /api/v1 JSON via json.loads, kills
# the preview via trap, verifies the port is free, and prints SUMMARY.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18381}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_8123 (production port is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-spell-base-labels.XXXXXX)"
SERVER_PID=""
PORT_OK=0
P_COUNT=0
F_COUNT=1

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

BASE_URL="http://127.0.0.1:${PORT}"
READY=0
for _ in $(seq 1 150); do
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/spells/116" 2>/dev/null || true)"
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

POS_CD_LINE="$(PGOPTIONS='-c default_transaction_read_only=on' psql -X -q -At -F '|' "$DSN_RO" \
  -c "SET default_transaction_read_only = on; SELECT entity_id, value_json::text FROM v_field_provenance WHERE kind='spell' AND property='cooldown_ms' AND value_json::text::bigint > 0 ORDER BY entity_id LIMIT 1" 2>/dev/null | tail -1)"
POS_CD_ID="$(echo "$POS_CD_LINE" | cut -d'|' -f1 | tr -d '[:space:]')"
POS_CD_MS="$(echo "$POS_CD_LINE" | cut -d'|' -f2 | tr -d '[:space:]')"
if [[ -z "$POS_CD_ID" || -z "$POS_CD_MS" ]]; then
  echo "FAIL positive_cooldown_sql_lookup"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi

python3 - "$BASE_URL" "$POS_CD_ID" "$POS_CD_MS" "$TMP_WORK/result.json" <<'PY'
import json
import sys
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
POS_CD_ID = sys.argv[2]
POS_CD_MS = int(sys.argv[3])
RESULT_FILE = sys.argv[4]

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))

def fetch(path):
    with urllib.request.urlopen(BASE + path, timeout=30) as r:
        return r.status, r.read().decode("utf-8")

class Node:
    def __init__(self, tag, attrs=None):
        self.tag = tag
        self.attrs = dict(attrs or [])
        self.children = []
        self.texts = []
    def text(self, skip_details=False):
        if skip_details and self.tag == "details":
            return ""
        parts = list(self.texts)
        for c in self.children:
            parts.append(c.text(skip_details=skip_details))
        return " ".join(" ".join(parts).split())
    def walk(self):
        yield self
        for c in self.children:
            yield from c.walk()

class TreeParser(HTMLParser):
    VOID = {"br","img","input","meta","link","hr","area","base","col","embed","source","track","wbr"}
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.root = Node("root")
        self.stack = [self.root]
    def handle_starttag(self, tag, attrs):
        n = Node(tag, attrs)
        self.stack[-1].children.append(n)
        if tag not in self.VOID:
            self.stack.append(n)
    def handle_startendtag(self, tag, attrs):
        self.stack[-1].children.append(Node(tag, attrs))
    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, 0, -1):
            if self.stack[i].tag == tag:
                del self.stack[i:]
                break
    def handle_data(self, data):
        self.stack[-1].texts.append(data)

def field_row(html, prop):
    p = TreeParser()
    p.feed(html)
    p.close()
    for n in p.root.walk():
        if n.tag == "tr" and n.attrs.get("data-field") == prop:
            ths = [c for c in n.children if c.tag == "th"]
            tds = [c for c in n.children if c.tag == "td"]
            details = [c for c in n.walk() if c.tag == "details"]
            label = ths[0].text(skip_details=True) if ths else ""
            val = tds[0].text(skip_details=True) if tds else ""
            drawer = " ".join(d.text() for d in details)
            return label, val, drawer
    return None

def is_num(v):
    return isinstance(v, (int, float)) and not isinstance(v, bool)

html_expect = {
    "/spells/116": {
        "cast_time_ms": ("Cast time", "1.5 sec (1500 ms)"),
        "cooldown_ms": ("Cooldown", "No cooldown"),
        "duration_ms": ("Duration", "5 sec (5000 ms)"),
        "gcd_ms": ("Global cooldown", "1.5 sec (1500 ms)"),
        "range_min_yards": ("Min range", "0 yd"),
        "range_max_yards": ("Max range", "30 yd"),
    },
    "/spells/205": {
        "cast_time_ms": ("Cast time", "1.8 sec (1800 ms)"),
        "duration_ms": ("Duration", "6 sec (6000 ms)"),
    },
}
for path, props in html_expect.items():
    code, html = fetch(path)
    for prop, (want_lbl, want_val) in props.items():
        row = field_row(html, prop)
        ok = (code == 200 and row is not None and row[0] == want_lbl
              and row[1] == want_val and "empty — present, no text" not in row[1])
        report(ok, f"html_row {path} {prop}",
               f"row={row[:2] if row else None}")

code, html116 = fetch("/spells/116")
ct_drawer = field_row(html116, "cast_time_ms")
cd_drawer = field_row(html116, "cooldown_ms")
report(code == 200 and ct_drawer is not None and "client:SpellCastTimes.Base" in ct_drawer[2]
       and "1500" in ct_drawer[2], "provenance_drawer_cast_source", ct_drawer[2][:120] if ct_drawer else "missing")
report(code == 200 and cd_drawer is not None and "client:SpellCooldowns.RecoveryTime" in cd_drawer[2]
       and "raw: 0" in cd_drawer[2], "provenance_drawer_cooldown_source", cd_drawer[2][:120] if cd_drawer else "missing")

code, body = fetch("/api/v1/spells/116")
data = json.loads(body)
f116 = data.get("fields", {})
report(code == 200 and is_num(f116.get("cast_time_ms")) and f116["cast_time_ms"] == 1500,
       "api_raw_numeric_cast_time_ms_116", repr(f116.get("cast_time_ms")))
report(code == 200 and is_num(f116.get("cooldown_ms")) and f116["cooldown_ms"] == 0,
       "api_raw_numeric_cooldown_ms_116", repr(f116.get("cooldown_ms")))
report(code == 200 and is_num(f116.get("range_max_yards")) and f116["range_max_yards"] == 30,
       "api_raw_numeric_range_max_yards_116", repr(f116.get("range_max_yards")))

pos_path = f"/spells/{POS_CD_ID}"
code, pos_html = fetch(pos_path)
sec = POS_CD_MS / 1000.0
sec_str = f"{sec:g}"
want_pos_cd = f"{sec_str} sec ({POS_CD_MS} ms)"
pos_row = field_row(pos_html, "cooldown_ms")
report(code == 200 and pos_row is not None and pos_row[0] == "Cooldown" and pos_row[1] == want_pos_cd,
       f"html_positive_cooldown_{POS_CD_ID}", f"want={want_pos_cd!r} row={pos_row[:2] if pos_row else None}")

code, pos_api = fetch(f"/api/v1/spells/{POS_CD_ID}")
pos_data = json.loads(pos_api)
pos_val = pos_data.get("fields", {}).get("cooldown_ms")
report(code == 200 and is_num(pos_val) and pos_val == POS_CD_MS,
       f"api_raw_numeric_positive_cooldown_{POS_CD_ID}", repr(pos_val))

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
elif [[ "$PY_RC" -ne 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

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
  echo "FAIL cleanup_port_released port=$PORT still bound"
fi

if [[ "$PORT_OK" -ne 1 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
