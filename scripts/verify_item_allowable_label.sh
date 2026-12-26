#!/usr/bin/env bash
# verify_item_allowable_label.sh — Verify clean client-mask display label for
# item.allowable_class on SSR item record pages while keeping raw numeric
# fields.allowable_class, provenance drawer, and OpenAPI item schema intact.
#
# Env:
#   PORT  loopback preview port (default 18361; port 8123 is refused)
#   DSN   PostgreSQL DSN (default served DB read-only target:
#         dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#         also honors NOTTHOTT_DSN when DSN is unset)
#
# Self-starts a read-only preview on 127.0.0.1:$PORT (PGOPTIONS and DSN options
# both set default_transaction_read_only=on), checks HTML via inline python
# html.parser and /api/v1 JSON + OpenAPI schema via jsonschema (no committed .py),
# kills the preview, verifies the port is free, and prints SUMMARY.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18361}"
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

TMP_WORK="$(mktemp -d /tmp/verify-item-allow-label.XXXXXX)"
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
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/items/7508" 2>/dev/null || true)"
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

MASK5_ID="$(PGOPTIONS='-c default_transaction_read_only=on' psql -X -q -At "$DSN_RO" \
  -c "SET default_transaction_read_only = on; SELECT entity_id FROM v_field_provenance WHERE property='allowable_class' AND kind='item' AND value_json='5'::jsonb LIMIT 1" 2>/dev/null | tail -1 | tr -d '[:space:]')"
if [[ -z "$MASK5_ID" ]]; then
  MASK5_ID="209047"
fi

python3 - "$BASE_URL" "$ROOT" "$MASK5_ID" "$TMP_WORK/result.json" <<'PY'
import json
import sys
import urllib.request
from html.parser import HTMLParser

import jsonschema

BASE = sys.argv[1].rstrip("/")
ROOT = sys.argv[2]
MASK5_ID = sys.argv[3]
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
    def text(self):
        raw = "".join(self.texts) + " " + " ".join(c.text() for c in self.children)
        return " ".join(raw.split())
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

def allowable_row(html):
    p = TreeParser()
    p.feed(html)
    p.close()
    for n in p.root.walk():
        if n.tag == "tr" and n.attrs.get("data-field") == "allowable_class":
            ths = [c for c in n.children if c.tag == "th"]
            tds = [c for c in n.children if c.tag == "td"]
            details = [c for c in n.walk() if c.tag == "details"]
            return (ths[0].text() if ths else "",
                    tds[0].text() if tds else "",
                    details[0].text() if details else "")
    return None

ALL_NINE = "Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid"
LABEL = "Allowed classes (client mask)"

html_cases = [
    ("/items/7508", "128", "Mage"),
    ("/items/22011", "-1", "Unrestricted (client mask)"),
    ("/items/2589", "32767", ALL_NINE),
    (f"/items/{MASK5_ID}", "5", "Warrior, Hunter"),
]
for path, raw, want in html_cases:
    code, html = fetch(path)
    row = allowable_row(html)
    ok = (code == 200 and row is not None and row[0] == LABEL and row[1] == want
          and row[1] != raw and "empty — present, no text" not in row[1])
    report(ok, f"html_label {path}",
           f"th={row[0]!r} val={row[1]!r}" if row else f"code={code} row_missing")

for path in ("/items/7508", "/items/22011"):
    _, html = fetch(path)
    row = allowable_row(html)
    drawer = row[2] if row else ""
    report("client" in drawer and "client:ItemSparse.AllowableClass" in drawer,
           f"prov_drawer_source {path}", drawer[:140])

for item_id, raw_num in ((7508, 128), (22011, -1)):
    code, body = fetch(f"/api/v1/items/{item_id}")
    data = json.loads(body)
    report(code == 200 and data.get("fields", {}).get("allowable_class") == raw_num
           and isinstance(data["fields"]["allowable_class"], int),
           f"api_raw_allowable_class {item_id}",
           f"val={data.get('fields', {}).get('allowable_class')!r}")

spec = json.load(open(f"{ROOT}/head/internal/surfaces/apiv1/openapi.json"))
schema = {
    "$ref": "#/components/schemas/ItemRecord",
    "components": spec["components"],
}
_, body7508 = fetch("/api/v1/items/7508")
try:
    jsonschema.Draft202012Validator(schema).validate(json.loads(body7508))
    report(True, "openapi_item_record_schema_valid", "/api/v1/items/7508 validates ItemRecord")
except Exception as e:
    report(False, "openapi_item_record_schema_valid", f"{type(e).__name__}: {e}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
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
