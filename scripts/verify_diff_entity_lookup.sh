#!/usr/bin/env bash
# verify_diff_entity_lookup.sh — Verify per-entity diff lookup on /diff and /api/v1/diff/{kind}?id=.
#
# Env:
#   PORT               loopback preview port (default 18601; any free loopback port in
#                      1024..65535 except 8123; port 8123 production is always refused)
#   DSN                PostgreSQL DSN (default:
#                      dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                      also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                      via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   NOTTHOTT_DIFF_PATH Diff SQLite artifact path (default:
#                      /home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite)
#   EXTERNAL_BASE      optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                      mode against an already-running server (no build, no preview spawn,
#                      no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                      production :8123 (GET only; production is never restarted or written).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18601}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
NOTTHOTT_DIFF_PATH="${NOTTHOTT_DIFF_PATH:-/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite}"
NOTTHOTT_DIFF_POLICY="${NOTTHOTT_DIFF_POLICY:-live_vs_era}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export NOTTHOTT_DIFF_PATH
export NOTTHOTT_DIFF_POLICY
export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_range port=$PORT (production port 8123 is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-diff-entity-lookup.XXXXXX)"
SERVER_PID=""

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
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  PORT_NUM=$((PORT))
  if ! [[ "$PORT_NUM" =~ ^[0-9]+$ ]] || [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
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

  PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DIFF_PATH="$NOTTHOTT_DIFF_PATH" \
    "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/api/v1/diff" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$NOTTHOTT_DIFF_PATH" <<'PY'
import json
import sqlite3
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

import jsonschema

BASE = sys.argv[1].rstrip("/")
DIFF_DB = sys.argv[2]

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


def fetch(url):
    try:
        req = urllib.request.Request(url, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


class DiffFormParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_bfilters = False
        self.form_depth = 0
        self.id_inputs = []
        self.current_select = None
        self.selects = {}

    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        if tag == "form" and "bfilters" in (attr.get("class") or "").split():
            self.in_bfilters = True
            self.form_depth = 1
        elif self.in_bfilters and tag == "form":
            self.form_depth += 1
        elif self.in_bfilters:
            if tag == "input" and attr.get("name") == "id":
                self.id_inputs.append(attr)
            elif tag == "select":
                name = attr.get("name", "")
                self.current_select = name
                self.selects.setdefault(name, [])
            elif tag == "option" and self.current_select is not None:
                self.selects[self.current_select].append(attr.get("value", ""))

    def handle_endtag(self, tag):
        if self.in_bfilters:
            if tag == "form":
                self.form_depth -= 1
                if self.form_depth <= 0:
                    self.in_bfilters = False
            elif tag == "select":
                self.current_select = None


# Open SQLite artifact read-only as independent ground-truth oracle.
conn = sqlite3.connect(f"file:{DIFF_DB}?mode=ro", uri=True)
cur = conn.cursor()

# Pick changed item (prefer 40 or 10047 if present in verdict=changed).
c_list, raw_list = fetch(BASE + "/api/v1/diff/item?verdict=changed&page_size=5")
list_data = json.loads(raw_list) if c_list == 200 else {}
list_rows = list_data.get("rows") or []
changed_item_id = None
for candidate in ("40", "10047"):
    row = cur.execute(
        "SELECT entity_id, verdict, changed_fields_json FROM diff_entity WHERE kind='item' AND entity_id=? LIMIT 1",
        (candidate,),
    ).fetchone()
    if row and row[1] == "changed":
        changed_item_id = candidate
        break
if not changed_item_id and list_rows:
    changed_item_id = list_rows[0]["entity_id"]

only_live_row = cur.execute(
    "SELECT entity_id, changed_fields_json FROM diff_entity WHERE kind='item' AND verdict='only_live' ORDER BY rowid LIMIT 1"
).fetchone()
only_live_item_id = only_live_row[0] if only_live_row else None
expected_ol_fields = sorted(json.loads(only_live_row[1]).keys()) if only_live_row else []

spell_changed_row = cur.execute(
    "SELECT entity_id, changed_fields_json FROM diff_entity WHERE kind='spell' AND verdict='changed' ORDER BY rowid LIMIT 1"
).fetchone()
changed_spell_id = spell_changed_row[0] if spell_changed_row else None

# 1. API lookup for changed item
sql_item = cur.execute(
    "SELECT entity_id, verdict, changed_fields_json FROM diff_entity WHERE kind='item' AND entity_id=? ORDER BY rowid LIMIT 1",
    (changed_item_id,),
).fetchone()
expected_item_fields = sorted(json.loads(sql_item[2]).keys()) if sql_item else []

c_item, raw_item = fetch(BASE + f"/api/v1/diff/item?id={changed_item_id}")
item_json = json.loads(raw_item) if c_item == 200 else {}
base_keys = sorted(list_data.keys()) if list_data else []
item_keys = sorted(item_json.keys()) if item_json else []
rows_item = item_json.get("rows") or []
report(
    c_item == 200
    and item_json.get("total") == 1
    and item_json.get("page") == 1
    and len(rows_item) == 1
    and rows_item[0].get("kind") == "item"
    and rows_item[0].get("entity_id") == changed_item_id
    and rows_item[0].get("verdict") == sql_item[1]
    and rows_item[0].get("changed_fields") == expected_item_fields
    and len(expected_item_fields) > 0
    and item_keys == base_keys,
    "api_item_id_lookup",
    f"status={c_item} id={changed_item_id} total={item_json.get('total')} fields={rows_item[0].get('changed_fields') if rows_item else None}",
)

# 2. API lookup for changed spell
if changed_spell_id:
    expected_spell_fields = sorted(json.loads(spell_changed_row[1]).keys())
    c_spell, raw_spell = fetch(BASE + f"/api/v1/diff/spell?id={changed_spell_id}")
    spell_json = json.loads(raw_spell) if c_spell == 200 else {}
    srows = spell_json.get("rows") or []
    report(
        c_spell == 200
        and spell_json.get("total") == 1
        and len(srows) == 1
        and srows[0].get("kind") == "spell"
        and srows[0].get("entity_id") == changed_spell_id
        and srows[0].get("changed_fields") == expected_spell_fields,
        "api_spell_id_lookup",
        f"status={c_spell} id={changed_spell_id} total={spell_json.get('total')}",
    )
else:
    report(False, "api_spell_id_lookup", "no changed spell in artifact")

# 3. Verdict conflict & match rules
c_conf, raw_conf = fetch(BASE + f"/api/v1/diff/item?id={changed_item_id}&verdict=only_live")
conf_json = json.loads(raw_conf) if c_conf == 200 else {}
report(
    c_conf == 200 and conf_json.get("total") == 0 and conf_json.get("rows") == [],
    "api_verdict_conflict_empty",
    f"status={c_conf} total={conf_json.get('total')}",
)

if only_live_item_id:
    c_ol, raw_ol = fetch(BASE + f"/api/v1/diff/item?id={only_live_item_id}&verdict=only_live")
    ol_json = json.loads(raw_ol) if c_ol == 200 else {}
    ol_rows = ol_json.get("rows") or []
    report(
        c_ol == 200
        and ol_json.get("total") == 1
        and len(ol_rows) == 1
        and ol_rows[0].get("entity_id") == only_live_item_id
        and ol_rows[0].get("changed_fields") == expected_ol_fields,
        "api_only_live_match",
        f"status={c_ol} id={only_live_item_id} total={ol_json.get('total')}",
    )
else:
    report(False, "api_only_live_match", "no only_live item in artifact")

# 4. Missing ID returns 200 total=0 rows=[]
absent = cur.execute("SELECT 1 FROM diff_entity WHERE kind='item' AND entity_id='999999999'").fetchone()
c_miss, raw_miss = fetch(BASE + "/api/v1/diff/item?id=999999999")
miss_json = json.loads(raw_miss) if c_miss == 200 else {}
report(
    absent is None and c_miss == 200 and miss_json.get("total") == 0 and miss_json.get("rows") == [],
    "api_missing_id_200_empty",
    f"status={c_miss} total={miss_json.get('total')}",
)

# 5. Invalid IDs return 400 invalid_id
for bad in ("abc", "-5", "0", "01"):
    c_bad, raw_bad = fetch(BASE + f"/api/v1/diff/item?id={bad}")
    bad_json = json.loads(raw_bad) if c_bad == 400 else {}
    report(
        c_bad == 400 and bad_json.get("error") == "invalid_id",
        f"api_invalid_id_{bad}",
        f"status={c_bad} error={bad_json.get('error')}",
    )

# 6. Regression without id vs live :8123 & page_not_found
c_reg_prev, raw_reg_prev = fetch(BASE + "/api/v1/diff/item?verdict=changed&page=2&page_size=50")
c_reg_prod, raw_reg_prod = fetch("http://127.0.0.1:8123/api/v1/diff/item?verdict=changed&page=2&page_size=50")
report(
    c_reg_prev == 200 and c_reg_prod == 200 and json.loads(raw_reg_prev) == json.loads(raw_reg_prod),
    "api_no_id_regression_parity",
    f"prev={c_reg_prev} prod={c_reg_prod}",
)

c_pnf, raw_pnf = fetch(BASE + "/api/v1/diff/item?verdict=changed&page=99999")
pnf_json = json.loads(raw_pnf) if c_pnf == 404 else {}
report(
    c_pnf == 404 and pnf_json.get("error") == "page_not_found",
    "api_no_id_page_not_found",
    f"status={c_pnf} error={pnf_json.get('error')}",
)

# 7. OpenAPI validation
c_oa, raw_oa = fetch(BASE + "/api/v1/openapi.json")
oa_doc = json.loads(raw_oa) if c_oa == 200 else {}
diff_kind_params = ((oa_doc.get("paths") or {}).get("/api/v1/diff/{kind}") or {}).get("get", {}).get("parameters") or []
id_params = [p for p in diff_kind_params if p.get("name") == "id"]
has_id_param = len(id_params) == 1 and id_params[0].get("in") == "query" and id_params[0].get("required") is False

oa_valid_200 = False
oa_valid_400 = False
if c_oa == 200 and oa_doc:
    resolver = jsonschema.RefResolver.from_schema(oa_doc)
    s200 = {"$ref": "#/components/schemas/DiffKindRows"}
    s400 = {"$ref": "#/components/schemas/Error"}
    try:
        jsonschema.validate(instance=item_json, schema=s200, resolver=resolver)
        oa_valid_200 = True
    except Exception:
        oa_valid_200 = False
    c_b400, raw_b400 = fetch(BASE + "/api/v1/diff/item?id=abc")
    try:
        if c_b400 == 400:
            jsonschema.validate(instance=json.loads(raw_b400), schema=s400, resolver=resolver)
            oa_valid_400 = True
    except Exception:
        oa_valid_400 = False

report(has_id_param and oa_valid_200 and oa_valid_400, "openapi_schema_and_param",
       f"has_id_param={has_id_param} v200={oa_valid_200} v400={oa_valid_400}")

# 8. HTML /diff?kind=item&id=<changed_item_id>
c_h1, html_h1 = fetch(BASE + f"/diff?kind=item&id={changed_item_id}")
p1 = DiffFormParser()
p1.feed(html_h1)
id_val_ok = any(inp.get("value") == changed_item_id for inp in p1.id_inputs)
fields_present = all(f in html_h1 for f in expected_item_fields)
no_full_pager = "Page 1 of 1" in html_h1 and "Page 1 of 623" not in html_h1 and "Showing <strong>1–1</strong> of <strong>1</strong>" in html_h1
report(
    c_h1 == 200 and id_val_ok and (f">{changed_item_id}<" in html_h1 or changed_item_id in html_h1) and fields_present and no_full_pager,
    "html_diff_kind_id_lookup",
    f"status={c_h1} id_val_ok={id_val_ok} fields_present={fields_present} no_full_pager={no_full_pager}",
)

# 9. HTML /diff default (no id) preserves bfilters options + adds id input
c_h0, html_h0 = fetch(BASE + "/diff")
p0 = DiffFormParser()
p0.feed(html_h0)
want_kinds = ["", "item", "spell", "quest", "npc", "object"]
want_verdicts = ["all", "only_live", "only_era", "changed", "unchanged"]
report(
    c_h0 == 200
    and len(p0.id_inputs) == 1
    and p0.selects.get("kind") == want_kinds
    and p0.selects.get("verdict") == want_verdicts,
    "html_diff_default_bfilters",
    f"status={c_h0} id_inputs={len(p0.id_inputs)} kinds={p0.selects.get('kind')} verdicts={p0.selects.get('verdict')}",
)

# 10. HTML /diff?id=<changed_item_id> (empty kind -> cross-kind lookup)
c_hx, html_hx = fetch(BASE + f"/diff?id={changed_item_id}")
fields_x = all(f in html_hx for f in expected_item_fields)
report(
    c_hx == 200 and "Items" in html_hx and fields_x and f"Entity ID {changed_item_id} lookup" in html_hx,
    "html_diff_cross_kind_id_lookup",
    f"status={c_hx} fields_present={fields_x}",
)

# 11. HTML invalid id returns 400
c_hbad, html_hbad = fetch(BASE + "/diff?kind=item&id=abc")
report(
    c_hbad == 400 and "invalid_id" in html_hbad,
    "html_diff_invalid_id_400",
    f"status={c_hbad}",
)

conn.close()
print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}")
sys.exit(0 if fail_count == 0 else 1)
PY
SCRIPT_EXIT=$?
exit $SCRIPT_EXIT
