#!/usr/bin/env bash
# verify_spell_desc_display.sh — Verify spell description token-free main row,
# raw template preservation inside the provenance drawer, non-spell description
# non-regression, and API fields/OpenAPI parity.
#
# Env:
#   PORT          loopback preview port (default 18903; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18903}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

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

TMP_WORK="$(mktemp -d /tmp/verify-spell-desc.XXXXXX)"
SERVER_PID=""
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

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  IS_SELF_PREVIEW="0"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  IS_SELF_PREVIEW="1"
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

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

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
fi

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK/result.json" "$IS_SELF_PREVIEW" <<'PY'
import html.parser
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

try:
    import jsonschema
except ImportError:
    jsonschema = None

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
RESULT_FILE = sys.argv[3]
IS_SELF_PREVIEW = sys.argv[4] == "1"

SPELL_IDS = ["116", "133", "139", "172", "348", "585", "1006", "451714"]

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


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


class RecordTableParser(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.details_depth = 0
        self.in_prov_drawer = 0
        self.current_tr_field = None
        self.in_th = False
        self.in_td = False
        self.in_code = False
        self.th_buf = []
        self.td_outside_buf = []
        self.code_buf = []
        self.outside_ths = []
        self.rows = {}

    def handle_starttag(self, tag, attrs):
        attr_map = dict(attrs)
        if tag == "details":
            self.details_depth += 1
            cls = attr_map.get("class", "")
            if "prov-drawer" in cls.split() or self.in_prov_drawer > 0:
                self.in_prov_drawer += 1
        elif tag == "tr":
            df = attr_map.get("data-field")
            if df is not None:
                self.current_tr_field = df
                if df not in self.rows:
                    self.rows[df] = {"th": "", "td_outside": "", "drawer_codes": []}
        elif tag == "th":
            if self.details_depth == 0:
                self.in_th = True
                self.th_buf = []
        elif tag == "td":
            if self.current_tr_field is not None:
                self.in_td = True
                self.td_outside_buf = []
        elif tag == "code":
            if self.in_prov_drawer > 0 and self.current_tr_field is not None:
                self.in_code = True
                self.code_buf = []

    def handle_endtag(self, tag):
        if tag == "details":
            if self.in_prov_drawer > 0:
                self.in_prov_drawer -= 1
            if self.details_depth > 0:
                self.details_depth -= 1
        elif tag == "tr":
            self.current_tr_field = None
        elif tag == "th":
            if self.in_th:
                txt = " ".join("".join(self.th_buf).split())
                self.outside_ths.append(txt)
                if self.current_tr_field is not None:
                    self.rows[self.current_tr_field]["th"] = txt
                self.in_th = False
        elif tag == "td":
            if self.in_td and self.current_tr_field is not None:
                txt = " ".join("".join(self.td_outside_buf).split())
                if txt:
                    prev = self.rows[self.current_tr_field]["td_outside"]
                    self.rows[self.current_tr_field]["td_outside"] = (prev + " " + txt).strip() if prev else txt
                self.in_td = False
        elif tag == "code":
            if self.in_code and self.current_tr_field is not None:
                self.rows[self.current_tr_field]["drawer_codes"].append("".join(self.code_buf))
                self.in_code = False

    def handle_data(self, data):
        if self.in_th and self.details_depth == 0:
            self.th_buf.append(data)
        if self.in_td and self.details_depth == 0:
            self.td_outside_buf.append(data)
        if self.in_code and self.in_prov_drawer > 0:
            self.code_buf.append(data)


# 1. SQL ground truth for 8 token-containing spell descriptions
id_list = ",".join(f"'{sid}'" for sid in SPELL_IDS)
sql_data = sql_rows(
    "SELECT json_build_object('entity_id', entity_id, 'raw', value_json #>> '{}')::text "
    f"FROM public.statements WHERE kind='spell' AND property='description' AND layer='client' "
    f"AND entity_id IN ({id_list}) ORDER BY entity_id::int"
)
sql_by_id = {row["entity_id"]: row["raw"] for row in sql_data}
report(
    len(sql_by_id) == len(SPELL_IDS) and all("$" in sql_by_id[s] for s in SPELL_IDS),
    "sql_ground_truth_8_spell_descriptions",
    f"found={len(sql_by_id)}/{len(SPELL_IDS)}",
)

# 2. Fetch OpenAPI schema for SpellRecord validation
openapi_code, openapi_body = fetch(BASE + "/api/v1/openapi.json")
openapi_doc = None
spell_resolver = None
spell_schema = None
if openapi_code == 200:
    openapi_doc = json.loads(openapi_body)
    spell_schema = openapi_doc.get("components", {}).get("schemas", {}).get("SpellRecord")
    if jsonschema is not None and spell_schema is not None:
        spell_resolver = jsonschema.RefResolver.from_schema(openapi_doc)

# 3. Check HTML rendering and API for each of the 8 spells
spell_116_rows = None
for sid in SPELL_IDS:
    code, body = fetch(f"{BASE}/spells/{sid}")
    report(code == 200, f"http_200_spell_{sid}", f"code={code}")
    if code != 200:
        continue

    parser = RecordTableParser()
    parser.feed(body)
    parser.close()

    if sid == "116":
        spell_116_rows = parser.rows

    desc_row = parser.rows.get("description")
    report(desc_row is not None, f"has_description_row_spell_{sid}")
    if desc_row is None:
        continue

    report(
        desc_row["th"] == "Description" and "_" not in desc_row["th"],
        f"label_description_spell_{sid}",
        f"got={desc_row['th']!r}",
    )

    vis = " ".join(desc_row["td_outside"].split())
    report(
        bool(vis) and ("$" not in vis),
        f"main_row_token_free_spell_{sid}",
        f"visible={vis!r}",
    )

    if sid == "116":
        want_116 = (
            "Launches a bolt of frost at the enemy, causing [value] to [value] "
            "Frost damage and slowing movement speed by [value] for [duration]."
        )
        report(
            vis == want_116,
            "spell_116_exact_display_text",
            f"got={vis!r}",
        )

    sql_raw = sql_by_id.get(sid, "")
    drawer_codes = desc_row["drawer_codes"]
    raw_preserved = any(sql_raw in c for c in drawer_codes)
    report(
        raw_preserved,
        f"drawer_raw_preserved_spell_{sid}",
        f"sql_raw={sql_raw!r}",
    )

    # OpenAPI SpellRecord validation
    api_code, api_body = fetch(f"{BASE}/api/v1/spells/{sid}")
    if api_code == 200 and jsonschema is not None and spell_schema is not None:
        api_obj = json.loads(api_body)
        try:
            jsonschema.validate(instance=api_obj, schema=spell_schema, resolver=spell_resolver)
            report(True, f"openapi_spell_record_valid_{sid}")
        except Exception as exc:
            report(False, f"openapi_spell_record_valid_{sid}", str(exc))

        if IS_SELF_PREVIEW:
            prod_code, prod_body = fetch(f"http://127.0.0.1:8123/api/v1/spells/{sid}")
            if prod_code == 200:
                prod_obj = json.loads(prod_body)
                report(
                    api_obj.get("fields") == prod_obj.get("fields"),
                    f"api_fields_equal_prod_spell_{sid}",
                )
            else:
                report(False, f"api_fields_equal_prod_spell_{sid}", f"prod_code={prod_code}")
    else:
        report(False, f"openapi_spell_record_valid_{sid}", f"api_code={api_code}")

# 4. Non-spell description regression: /quests/5
q_code, q_body = fetch(f"{BASE}/quests/5")
report(q_code == 200, "http_200_quest_5", f"code={q_code}")
if q_code == 200:
    qp = RecordTableParser()
    qp.feed(q_body)
    qp.close()
    q_desc = qp.rows.get("description") or {}
    q_vis = q_desc.get("td_outside", "")
    report(
        q_desc.get("th") == "Description"
        and "I've been stuck hiding in this ghost town" in q_vis
        and "[value]" not in q_vis,
        "regression_quest_5_description_unchanged",
        f"visible={q_vis[:80]!r}",
    )

# 5. Aura description non-regression on /spells/116
if spell_116_rows is not None:
    aura = spell_116_rows.get("aura_description") or {}
    report(
        aura.get("th") == "Aura description" and aura.get("td_outside") == "Movement slowed by [value].",
        "regression_spell_116_aura_description",
        f"row={aura!r}",
    )
else:
    report(False, "regression_spell_116_aura_description", "no_116_rows")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
elif [[ "$PY_RC" -ne 0 ]]; then
  echo "FAIL python_harness_crashed rc=$PY_RC"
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
    echo "PASS cleanup_port_released port=$PORT"
  else
    echo "FAIL cleanup_port_released port=$PORT still bound"
    F_COUNT=$((F_COUNT + 1))
  fi
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
