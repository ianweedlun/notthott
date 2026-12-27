#!/usr/bin/env bash
# verify_itemset_json_cells.sh — Verify item-set Fields-table structured props
# ("bonuses", "members") render human summary Value cells instead of raw JSON,
# with the raw payload preserved inside the row's provenance drawer.
#
# Env:
#   PORT          loopback preview port (default 19039; any integer 1024..65535
#                 except 8123 — production port 8123 is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Pre-fix sabotage runs against production
#                 :8123 fail the per-cell checks (GET only; production is never
#                 restarted or written).
#   PROD_BASE     read-only GET-only production base for the API fields parity check
#                 (default http://127.0.0.1:8123).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3 read-only,
# and checks 10 item-set detail pages (201, 1577, 1576, 2081, 381, 348 + 4 sampled from
# SQL with non-empty bonuses). For every <tr data-field="bonuses|members"> row it asserts:
#   - the visible Value <td> (outside <details>) contains NO raw JSON (`{"`, `": "`)
#   - the Value <td> equals the summary computed from the API fields array
#     ("N members listed" [+ " · M named"] / "N set bonuses (first at M pieces)")
#   - the raw JSON for that property IS present inside that row's <details> drawer
# It also asserts all other Value <td> cells outside <details> carry 0 raw JSON
# fragments, icons/tooltips stay intact (member-item-icon count vs SQL icon_id,
# data-notthott item/spell counts vs API, tooltips.js script once), and the API
# `fields` payload is deep-equal to production. Inline python only
# (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL lines then
# SUMMARY pass_count=N fail_count=M; exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19039}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PROD_BASE="${PROD_BASE:-http://127.0.0.1:8123}"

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

TMP_WORK="$(mktemp -d /tmp/verify-itemset-json-cells.XXXXXX)"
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

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/item-sets/201" 2>/dev/null || true)"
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

PY_OUT="$(python3 - "$BASE_URL" "$PROD_BASE" "$DSN_RO" <<'PY'
import html.parser
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
PROD = sys.argv[2].rstrip("/")
DSN = sys.argv[3]

FIXED_SETS = ["201", "1577", "1576", "2081", "381", "348"]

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


def fetch_bytes(base, path):
    try:
        req = urllib.request.Request(base + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()
    except Exception as e:
        return 0, str(e).encode("utf-8", errors="replace")


def fetch(base, path):
    code, raw = fetch_bytes(base, path)
    return code, raw.decode("utf-8", errors="replace")


def fetch_json(base, path):
    code, raw = fetch_bytes(base, path)
    if code != 200:
        return code, None
    try:
        return code, json.loads(raw.decode("utf-8"))
    except Exception:
        return code, None


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


JSON_LEAD_RE = re.compile(r'^\[\s*[{"]')


def raw_json_fragment(text):
    s = text.strip()
    return ('{"' in s) or ('": "' in s) or bool(JSON_LEAD_RE.match(s))


class FieldsParser(html.parser.HTMLParser):
    """Tracks <main> and <details>; collects Fields-table rows, visible td text,
    drawer <code> text, icons, tooltips script and data-notthott attrs."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.main_depth = 0
        self.details_depth = 0
        self.in_tr = False
        self.tr_field = None
        self.td_idx = -1
        self.in_td = False
        self.td_buf = []
        self.cur_tds = []
        self.cur_codes = []
        self.rows = {}
        self.other_trs = []
        self.in_code = False
        self.code_buf = []
        self.member_icons = 0
        self.tooltips_scripts = 0
        self.notthott = []
        self.cur_a = None
        self.a_buf = []

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "main":
            self.main_depth += 1
            return
        if self.main_depth == 0:
            return
        if tag == "script":
            if a.get("src") == "/embed/tooltips.js" and "defer" in a:
                self.tooltips_scripts += 1
            return
        if tag == "details":
            self.details_depth += 1
            return
        if self.details_depth > 0:
            if tag == "code":
                self.in_code = True
                self.code_buf = []
            return
        if tag == "tr":
            self.in_tr = True
            self.tr_field = a.get("data-field")
            self.td_idx = -1
            self.cur_tds = []
            self.cur_codes = []
            return
        if tag == "td":
            self.in_td = True
            self.td_idx += 1
            self.td_buf = []
            return
        if tag == "img":
            if "member-item-icon" in a.get("class", "").split():
                self.member_icons += 1
            return
        if tag == "a":
            dn = a.get("data-notthott")
            if dn:
                self.cur_a = {"dn": dn, "href": a.get("href", ""), "text": ""}
                self.a_buf = []

    def handle_data(self, data):
        if self.main_depth == 0:
            return
        if self.details_depth > 0:
            if self.in_code:
                self.code_buf.append(data)
            return
        if self.in_td:
            self.td_buf.append(data)
        if self.cur_a is not None:
            self.a_buf.append(data)

    def handle_endtag(self, tag):
        if tag == "main" and self.main_depth > 0:
            self.main_depth -= 1
            return
        if self.main_depth == 0:
            return
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
            return
        if self.details_depth > 0:
            if tag == "code" and self.in_code:
                self.in_code = False
                self.cur_codes.append("".join(self.code_buf))
            return
        if tag == "td" and self.in_td:
            self.in_td = False
            self.cur_tds.append(" ".join("".join(self.td_buf).split()))
            return
        if tag == "tr" and self.in_tr:
            self.in_tr = False
            row = {"tds": self.cur_tds, "codes": self.cur_codes}
            if self.tr_field is not None:
                self.rows[self.tr_field] = row
            else:
                self.other_trs.append(row)
            self.tr_field = None
            self.cur_tds = []
            self.cur_codes = []
            return
        if tag == "a" and self.cur_a is not None:
            self.cur_a["text"] = "".join(self.a_buf).strip()
            self.notthott.append(self.cur_a)
            self.cur_a = None
            self.a_buf = []


def expected_members_summary(rows):
    rows = rows if isinstance(rows, list) else []
    named = sum(
        1 for m in rows
        if isinstance(m, dict) and isinstance(m.get("name"), str) and m.get("name") != ""
    )
    s = f"{len(rows)} members listed"
    if named != len(rows):
        s += f" · {named} named"
    return s


def expected_bonuses_summary(rows):
    rows = rows if isinstance(rows, list) else []
    thresholds = [
        b.get("threshold") for b in rows
        if isinstance(b, dict) and isinstance(b.get("threshold"), int)
        and not isinstance(b.get("threshold"), bool)
    ]
    s = f"{len(rows)} set bonuses"
    if thresholds:
        s += f" (first at {min(thresholds)} pieces)"
    return s


def drawer_has_json(row, expected_obj):
    for code_text in row.get("codes", []):
        try:
            if json.loads(code_text) == expected_obj:
                return True
        except Exception:
            continue
    return False


# --- 1. Select 10 item sets: 6 fixed + 4 sampled from SQL with non-empty bonuses ---
sample_raw = sql_rows(
    "WITH cand AS ("
    "  SELECT entity_id FROM public.v_field_provenance"
    "  WHERE kind='item_set' AND property='bonuses'"
    "    AND jsonb_typeof(value_json)='array'"
    "    AND jsonb_array_length(value_json) > 0"
    "    AND entity_id NOT IN ('201','1577','1576','2081','381','348')"
    "  ORDER BY entity_id LIMIT 4"
    ") "
    "SELECT json_build_object('id', entity_id)::text FROM cand"
)
sample_ids = [str(r["id"]) for r in sample_raw]
report(len(sample_ids) == 4, "sql_pick_4_bonus_sets", f"picked={sample_ids}")
test_sets = FIXED_SETS + sample_ids

# --- 2. Collect API views for all 10 sets, then SQL icon_id expectations ---
apis = {}
for sid in test_sets:
    code, api = fetch_json(BASE, f"/api/v1/item-sets/{sid}")
    report(code == 200 and isinstance(api, dict), f"set_{sid}_api_http_200", f"code={code}")
    apis[sid] = api if isinstance(api, dict) else {}

all_member_ids = set()
for sid in test_sets:
    fields = apis[sid].get("fields") or {}
    members = fields.get("members")
    if isinstance(members, list):
        for m in members:
            if isinstance(m, dict) and "id" in m:
                mid = str(m["id"])
                if mid.isdigit():
                    all_member_ids.add(mid)

sql_icon_map = {}
if all_member_ids:
    in_list = ",".join(f"'{mid}'" for mid in sorted(all_member_ids))
    for r in sql_rows(
        "SELECT json_build_object('entity_id', entity_id, 'val', value_json)::text "
        "FROM public.v_field_provenance "
        f"WHERE kind='item' AND property='icon_id' AND entity_id IN ({in_list})"
    ):
        eid = str(r["entity_id"])
        val = r["val"]
        if isinstance(val, int) and not isinstance(val, bool) and val > 0:
            sql_icon_map[eid] = val

# --- 3. Probe all 10 pages ---
for sid in test_sets:
    code, body = fetch(BASE, f"/item-sets/{sid}")
    report(code == 200, f"set_{sid}_http_200", f"code={code}")
    if code != 200:
        continue

    parser = FieldsParser()
    parser.feed(body)
    api = apis.get(sid) or {}
    fields = api.get("fields") or {}
    members = fields.get("members")
    bonuses = fields.get("bonuses")

    for prop in ("members", "bonuses"):
        api_val = fields.get(prop)
        row = parser.rows.get(prop)
        if row is None:
            if api_val is None:
                report(True, f"set_{sid}_{prop}_row_absent_when_api_null", "row absent, API value null")
            else:
                report(False, f"set_{sid}_{prop}_row_absent_when_api_null",
                       f"row absent but API fields[{prop}] present")
            continue

        tds = row["tds"]
        value_cell = tds[1] if len(tds) > 1 else ""

        if prop == "members":
            expected = expected_members_summary(api_val) if api_val is not None else ""
        else:
            expected = expected_bonuses_summary(api_val) if api_val is not None else ""

        raw_ok = ('{"' not in value_cell) and ('": "' not in value_cell)
        report(raw_ok, f"set_{sid}_{prop}_value_no_raw_json",
               f"cell={value_cell[:80]!r}")

        report(value_cell == expected, f"set_{sid}_{prop}_summary_matches_api",
               f"cell={value_cell!r} want={expected!r}")

        report(drawer_has_json(row, api_val), f"set_{sid}_{prop}_raw_json_in_drawer",
               f"codes={len(row['codes'])}")

    # Class-check: every other Value <td> outside <details> carries 0 raw JSON fragments.
    leaks = []
    for prop, row in parser.rows.items():
        if prop in ("bonuses", "members"):
            continue
        tds = row["tds"]
        for i, text in enumerate(tds):
            if i == 0:
                continue
            if raw_json_fragment(text):
                leaks.append((prop, i, text[:60]))
    for orow in parser.other_trs:
        for i, text in enumerate(orow["tds"]):
            if raw_json_fragment(text):
                leaks.append(("other", i, text[:60]))
    report(len(leaks) == 0, f"set_{sid}_no_other_value_cell_raw_json",
           f"leaks={leaks[:3]}")

    # Icons / tooltips intact.
    exp_spells = 0
    if isinstance(bonuses, list):
        for b in bonuses:
            if isinstance(b, dict) and isinstance(b.get("spells"), list):
                exp_spells += len(b["spells"])
    exp_items = len(members) if isinstance(members, list) else 0
    exp_icons = sum(
        1 for m in (members if isinstance(members, list) else [])
        if isinstance(m, dict) and sql_icon_map.get(str(m.get("id")), 0) > 0
    )
    item_dn = sum(1 for a in parser.notthott if a["dn"].startswith("item:"))
    spell_dn = sum(1 for a in parser.notthott if a["dn"].startswith("spell:"))
    report(parser.tooltips_scripts == 1, f"set_{sid}_tooltips_script_once",
           f"count={parser.tooltips_scripts}")
    report(parser.member_icons == exp_icons, f"set_{sid}_member_item_icon_count",
           f"rendered={parser.member_icons} expected={exp_icons}")
    report(item_dn == exp_items and spell_dn == exp_spells,
           f"set_{sid}_data_notthott_counts",
           f"item_dn={item_dn}/{exp_items} spell_dn={spell_dn}/{exp_spells}")

    # API fields candidate vs prod deep-equal (read-only GET to PROD).
    pcode, papi = fetch_json(PROD, f"/api/v1/item-sets/{sid}")
    prod_fields = papi.get("fields") if isinstance(papi, dict) else None
    report(pcode == 200 and isinstance(papi, dict) and fields == prod_fields,
           f"set_{sid}_api_fields_equal_prod",
           f"prod_code={pcode}")

print(f"RESULT pass_count={pass_count} fail_count={fail_count}")
PY
)"
PY_RC=$?
printf '%s\n' "$PY_OUT" | grep -v '^RESULT pass_count='
P_COUNT="$(printf '%s\n' "$PY_OUT" | sed -n 's/^RESULT pass_count=\([0-9][0-9]*\) fail_count=\([0-9][0-9]*\)$/\1/p' | tail -1)"
F_COUNT="$(printf '%s\n' "$PY_OUT" | sed -n 's/^RESULT pass_count=\([0-9][0-9]*\) fail_count=\([0-9][0-9]*\)$/\2/p' | tail -1)"
if [[ -z "$P_COUNT" || -z "$F_COUNT" ]]; then
  echo "FAIL python_harness_crashed rc=$PY_RC"
  P_COUNT=0
  F_COUNT=1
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
