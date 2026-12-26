#!/usr/bin/env bash
# verify_og_meta.sh — Verify OpenGraph / description meta tags on SSR pages.
#
# Env:
#   PORT  loopback preview port (default 18395; port 8123 is refused)
#   DSN   PostgreSQL DSN (default served DB read-only target:
#         dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#         also honors NOTTHOTT_DSN when DSN is unset)
#
# Self-starts a read-only preview on 127.0.0.1:$PORT (PGOPTIONS and DSN options
# both set default_transaction_read_only=on), checks rendered <head> meta tags
# via inline python html.parser (no .py file committed or written), cross-checks
# item descriptions against live SQL fields and /api/v1 JSON fields, checks
# special-character title escaping round-trip and negative-ID 404 behavior,
# kills the preview via trap, verifies the port is free, and prints SUMMARY.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18395}"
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

TMP_WORK="$(mktemp -d /tmp/verify-og-meta.XXXXXX)"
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
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/items/19019" 2>/dev/null || true)"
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

PSQL_RO=(psql -X -q -At "$DSN_RO")
export PGOPTIONS='-c default_transaction_read_only=on'
SQL_ITEM_LEVEL="$("${PSQL_RO[@]}" -c "SELECT value_json::text FROM v_field_provenance WHERE kind='item' AND entity_id='19019' AND property='item_level' LIMIT 1" 2>/dev/null | tail -1 | tr -d '[:space:]')"
AMP_ROW="$("${PSQL_RO[@]}" -c "SELECT entity_id FROM v_field_provenance WHERE kind='item' AND property='name' AND value_json::text LIKE '%&%' ORDER BY entity_id LIMIT 1" 2>/dev/null | tail -1 | tr -d '[:space:]')"
APOS_ROW="$("${PSQL_RO[@]}" -c "SELECT entity_id FROM v_field_provenance WHERE kind='item' AND property='name' AND position(chr(39) in value_json::text) > 0 ORDER BY entity_id LIMIT 1" 2>/dev/null | tail -1 | tr -d '[:space:]')"
unset PGOPTIONS

python3 - "$BASE_URL" "$SQL_ITEM_LEVEL" "$AMP_ROW" "$APOS_ROW" "$TMP_WORK/result.json" <<'PY'
import html
import json
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
SQL_ITEM_LEVEL = sys.argv[2]
AMP_ID = sys.argv[3]
APOS_ID = sys.argv[4]
RESULT_FILE = sys.argv[5]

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
    try:
        with urllib.request.urlopen(BASE + path, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")

class HeadParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.in_head = False
        self.in_title = False
        self.title_parts = []
        self.metas = []
        self.script_srcs = []
        self.raw_metas = []
        self._tag_re_src = None
    def handle_starttag(self, tag, attrs):
        if tag == "head":
            self.in_head = True
        elif tag == "title" and self.in_head:
            self.in_title = True
        elif tag == "meta" and self.in_head:
            self.metas.append(dict(attrs))
        elif tag == "script" and self.in_head:
            d = dict(attrs)
            if "src" in d:
                self.script_srcs.append(d["src"])
    def handle_endtag(self, tag):
        if tag == "head":
            self.in_head = False
        elif tag == "title":
            self.in_title = False
    def handle_data(self, data):
        if self.in_title:
            self.title_parts.append(data)
    def title(self):
        return "".join(self.title_parts).strip()
    def meta_values(self, key, val):
        out = []
        for m in self.metas:
            if m.get(key) == val:
                out.append(m.get("content", ""))
        return out

def parse_head(raw):
    p = HeadParser()
    p.feed(raw)
    p.close()
    return p

pages = [
    "/items/19019", "/spells/116", "/quests/5", "/npcs/288",
    "/item-sets/1577", "/", "/zones/40", "/ask",
]
record_pages = ["/items/19019", "/spells/116", "/quests/5", "/npcs/288", "/item-sets/1577"]

descs = {}
for path in pages:
    code, body = fetch(path)
    p = parse_head(body)
    d1 = p.meta_values("name", "description")
    t = p.meta_values("property", "og:title")
    d2 = p.meta_values("property", "og:description")
    ty = p.meta_values("property", "og:type")
    sn = p.meta_values("property", "og:site_name")
    im = p.meta_values("property", "og:image")
    ok = (code == 200 and len(d1) == 1 and len(t) == 1 and len(d2) == 1
          and len(ty) == 1 and ty[0] == "website" and len(sn) == 1 and sn[0] == "Notthott"
          and len(im) == 0 and d1[0] and len(d1[0]) <= 240)
    report(ok, f"meta_counts_and_content {path}",
           f"code={code} d={len(d1)} t={len(t)} od={len(d2)} type={ty} img={len(im)}")
    report(len(t) == 1 and t[0] == p.title(), f"og_title_matches_title {path}",
           f"title={p.title()!r} og={t[0] if t else None!r}")
    if path in record_pages and d1 and d2:
        report(d1[0] == d2[0] and bool(d1[0]) and len(d1[0]) <= 240
               and "$" not in d1[0] and "{" not in d1[0] and "[{" not in d1[0],
               f"record_description_clean {path}", repr(d1[0]))
        if path in ("/items/19019", "/spells/116", "/quests/5", "/npcs/288", "/item-sets/1577"):
            print(f"SAMPLE_DESC {path} {d1[0]}")
            descs[path] = d1[0]

code, body19019 = fetch("/items/19019")
p19019 = parse_head(body19019)
og_d19019 = p19019.meta_values("property", "og:description")[0]
og_t19019 = p19019.meta_values("property", "og:title")[0]
report(og_t19019 == "Thunderfury, Blessed Blade of the Windseeker — Notthott",
       "item_19019_og_title_exact", repr(og_t19019))
report("Item level" in og_d19019 and SQL_ITEM_LEVEL != "" and SQL_ITEM_LEVEL in og_d19019,
       "item_19019_sql_item_level_in_desc", f"sql_item_level={SQL_ITEM_LEVEL!r} desc={og_d19019!r}")

_, api_item_body = fetch("/api/v1/items/19019")
api_item = json.loads(api_item_body).get("fields", {})
api_il = str(api_item.get("item_level", ""))
report(bool(api_il) and api_il in og_d19019, "item_19019_api_item_level_grounded",
       f"api_item_level={api_il!r}")

code_s, body116 = fetch("/spells/116")
p116 = parse_head(body116)
og_d116 = p116.meta_values("property", "og:description")[0]
og_t116 = p116.meta_values("property", "og:title")[0]
report(og_t116 == "Frostbolt — Notthott", "spell_116_og_title_exact", repr(og_t116))
_, api_spell_body = fetch("/api/v1/spells/116")
api_spell = json.loads(api_spell_body).get("fields", {})
sp_cost = api_spell.get("power_cost")
report(isinstance(sp_cost, str) and sp_cost in og_d116 and og_d116 != og_d19019,
       "spell_116_api_power_cost_and_distinct_desc", f"power_cost={sp_cost!r} desc={og_d116!r}")

for label, item_id, needle in [("ampersand", AMP_ID, "&"), ("apostrophe", APOS_ID, "'")]:
    if not item_id:
        report(False, f"special_char_sql_lookup_{label}")
        continue
    code, body = fetch(f"/items/{item_id}")
    code_api, api_body = fetch(f"/api/v1/items/{item_id}")
    api_name = json.loads(api_body).get("name") if code_api == 200 else None
    if api_name is None and code_api == 200:
        # API may nest name in fields
        api_name = json.loads(api_body).get("fields", {}).get("name")
    p = parse_head(body)
    ogt = p.meta_values("property", "og:title")
    ogd = p.meta_values("property", "og:description")
    expected_title = f"{api_name} — Notthott" if api_name else p.title()
    ok = (code == 200 and needle in (api_name or "") and len(ogt) == 1
          and ogt[0] == p.title() and p.title() == expected_title and needle in ogt[0]
          and len(ogd) == 1 and "&amp;" in body)
    report(ok, f"special_char_roundtrip_{label}_{item_id}",
           f"name={api_name!r} og_title={ogt[0] if ogt else None!r}")

for neg_path in ["/items/99999999", "/zones/99999999"]:
    code, body = fetch(neg_path)
    p = parse_head(body)
    d = p.meta_values("name", "description")
    t = p.meta_values("property", "og:title")
    report(code == 404 and len(d) == 1 and bool(d[0]) and len(t) == 1 and bool(t[0]),
           f"negative_id_404_meta {neg_path}", f"code={code} title={t[0] if t else None!r}")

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
