#!/usr/bin/env bash
# verify_zones_filter_labels.sh — Verify human-readable <option> labels on /zones
# filter dropdowns (state and continent) while keeping option value= strings,
# selected-state behavior, and query filter results 100% unchanged.
#
# Env:
#   PORT          loopback preview port (default 18405; port 8123 is refused).
#                 When run standalone the script binds 127.0.0.1:<PORT> only.
#   DSN           PostgreSQL DSN (default served DB:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always connected
#                 with default_transaction_read_only=on (PGOPTIONS + DSN options).
#   EXTERNAL_BASE if set (e.g. http://127.0.0.1:8123), run READ-ONLY HTTP GET
#                 probes against that base URL instead of building or starting
#                 a preview server. Never starts, restarts, or kills any server.
#
# Checks (inline python html.parser, PYTHONDONTWRITEBYTECODE=1, zero .py files):
# - Non-empty <option value> sets in state and continent selects equal the SQL
#   DISTINCT state and continent_id sets on kind='zone' (and empty "" Any option
#   is still present).
# - Continent value="0" label is "Eastern Kingdoms" (not none), value="1" is
#   "Kalimdor", value="33" is "Shadowfang Keep (map 33)".
# - No option text contains "Continent 0 (none)", raw no_uimap / quest_sort,
#   "<unused", or "Scott Test".
# - "<Name> (map <id>)" labels always carry the matching option value <id>.
# - /zones?continent=1 returns HTTP 200, marks value="1" selected, and its total
#   result count matches the SQL continent_id=1 count; /zones?state=no_uimap
#   likewise marks value="no_uimap" selected.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18405}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_8123 (production port is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

TMP_WORK=""
SERVER_PID=""
PORT_OK=1
P_COUNT=0
F_COUNT=1

port_is_free() {
  python3 - "$1" <<'PY'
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
}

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
  SERVER_PID=""
  if [[ -n "$TMP_WORK" && -d "$TMP_WORK" ]]; then
    rm -rf "$TMP_WORK"
  fi
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "EXTERNAL_BASE mode: read-only HTTP GET probes against $BASE_URL (no server start/kill)"
else
  if ! port_is_free "$PORT"; then
    echo "FAIL preview_port_busy port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  TMP_WORK="$(mktemp -d /tmp/verify-zones-filter-labels.XXXXXX)"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  BASE_URL="http://127.0.0.1:${PORT}"
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/zones" 2>/dev/null || true)"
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

SQL_RO=(psql -X -q -At "$DSN_RO" -v ON_ERROR_STOP=1)
STATE_VALUES="$(printf '%s\n' "SELECT DISTINCT value_json#>>'{}' FROM public.v_field_provenance WHERE kind='zone' AND property='state' ORDER BY 1;" | "${SQL_RO[@]}" 2>/dev/null)" || {
  echo "FAIL sql_state_values_query"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
}
CONT_VALUES="$(printf '%s\n' "SELECT DISTINCT (value_json#>>'{}') FROM public.v_field_provenance WHERE kind='zone' AND property='continent_id' ORDER BY 1;" | "${SQL_RO[@]}" 2>/dev/null)" || {
  echo "FAIL sql_continent_values_query"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
}
CONT_1_COUNT="$(printf '%s\n' "SELECT count(DISTINCT entity_id) FROM public.v_field_provenance WHERE kind='zone' AND property='continent_id' AND value_json#>>'{}' = '1';" | "${SQL_RO[@]}" 2>/dev/null | tail -1 | tr -d '[:space:]')" || CONT_1_COUNT=""

RESULT_FILE=""
if [[ -n "$TMP_WORK" ]]; then
  RESULT_FILE="$TMP_WORK/result.json"
else
  RESULT_FILE="$(mktemp /tmp/zones-filter-labels-result.XXXXXX.json)"
fi

python3 - "$BASE_URL" "$STATE_VALUES" "$CONT_VALUES" "$CONT_1_COUNT" "$RESULT_FILE" <<'PY'
import json
import re
import sys
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
SQL_STATES = set(sys.argv[2].splitlines()) if sys.argv[2].strip() else set()
SQL_CONTS = set(sys.argv[3].splitlines()) if sys.argv[3].strip() else set()
SQL_CONT_1_COUNT = int(sys.argv[4]) if sys.argv[4].isdigit() else None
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
    req = urllib.request.Request(BASE + path, method="GET")
    with urllib.request.urlopen(req, timeout=30) as r:
        return r.status, r.read().decode("utf-8")


class SelectParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.selects = {}
        self._cur_name = None
        self._cur_opt = None

    def handle_starttag(self, tag, attrs):
        if tag == "select":
            d = dict(attrs)
            self._cur_name = d.get("name")
            if self._cur_name:
                self.selects.setdefault(self._cur_name, [])
        elif tag == "option" and self._cur_name is not None:
            d = dict(attrs)
            self._cur_opt = {"attrs": d, "has_selected": "selected" in d, "text": ""}
            self.selects[self._cur_name].append(self._cur_opt)

    def handle_endtag(self, tag):
        if tag == "option":
            self._cur_opt = None
        elif tag == "select":
            self._cur_name = None
            self._cur_opt = None

    def handle_data(self, data):
        if self._cur_opt is not None:
            self._cur_opt["text"] += data


def parse_selects(html):
    p = SelectParser()
    p.feed(html)
    p.close()
    for name, opts in p.selects.items():
        for o in opts:
            o["text"] = " ".join(o["text"].split())
    return p.selects


code, html = fetch("/zones")
sels = parse_selects(html)
state_opts = sels.get("state", [])
cont_opts = sels.get("continent", [])
report(code == 200 and len(state_opts) > 0 and len(cont_opts) > 0,
       "zones_page_and_selects_present", f"status={code} states={len(state_opts)} conts={len(cont_opts)}")

state_values = {o["attrs"].get("value", "") for o in state_opts}
cont_values = {o["attrs"].get("value", "") for o in cont_opts}
report(state_values - {""} == SQL_STATES and "" in state_values,
       "state_option_values_match_sql", f"got={sorted(state_values - {''})} want={sorted(SQL_STATES)}")
report(cont_values - {""} == SQL_CONTS and "" in cont_values,
       "continent_option_values_match_sql",
       f"count={len(cont_values - {''})} want={len(SQL_CONTS)}")

all_opts = state_opts + cont_opts
report(all("Continent 0 (none)" not in o["text"] and "Continent 0" not in o["text"] for o in all_opts),
       "no_continent_0_none_label")
report(all(o["text"] not in ("no_uimap", "ok", "quest_sort") and "no_uimap" not in o["text"] and "quest_sort" not in o["text"] for o in state_opts),
       "no_raw_state_codes_in_labels", [o["text"] for o in state_opts])
report(all("<unused" not in o["text"] and "Scott Test" not in o["text"] for o in all_opts),
       "no_placeholder_names_in_labels")

cont_by_val = {o["attrs"].get("value"): o["text"] for o in cont_opts}
report(cont_by_val.get("0") == "Eastern Kingdoms", "continent_0_label", repr(cont_by_val.get("0")))
report(cont_by_val.get("1") == "Kalimdor", "continent_1_label", repr(cont_by_val.get("1")))
report(cont_by_val.get("33") == "Shadowfang Keep (map 33)", "continent_33_label", repr(cont_by_val.get("33")))

mismatch_ids = []
for o in cont_opts:
    m = re.match(r"^.* \(map (\d+)\)$", o["text"])
    if m and o["attrs"].get("value") != m.group(1):
        mismatch_ids.append((o["attrs"].get("value"), o["text"]))
report(not mismatch_ids, "map_label_ids_match_option_values", mismatch_ids)

# Filter selected state and query result parity
code_c1, html_c1 = fetch("/zones?continent=1")
sels_c1 = parse_selects(html_c1)
c1_opts = sels_c1.get("continent", [])
opt_1 = next((o for o in c1_opts if o["attrs"].get("value") == "1"), None)
m_tot = re.search(r"of\s*<strong>([\d,]+)</strong>\s*results", html_c1)
page_total = int(m_tot.group(1).replace(",", "")) if m_tot else None
report(code_c1 == 200 and opt_1 is not None and opt_1["has_selected"],
       "continent_1_selected_on_filter", f"status={code_c1} selected={opt_1['has_selected'] if opt_1 else None}")
report(SQL_CONT_1_COUNT is not None and page_total == SQL_CONT_1_COUNT,
       "continent_1_result_count_matches_sql", f"page_total={page_total} sql={SQL_CONT_1_COUNT}")

code_ns, html_ns = fetch("/zones?state=no_uimap")
sels_ns = parse_selects(html_ns)
ns_opts = sels_ns.get("state", [])
opt_ns = next((o for o in ns_opts if o["attrs"].get("value") == "no_uimap"), None)
report(code_ns == 200 and opt_ns is not None and opt_ns["has_selected"],
       "state_no_uimap_selected_on_filter", f"status={code_ns} selected={opt_ns['has_selected'] if opt_ns else None}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_RC=$?

if [[ -f "$RESULT_FILE" ]]; then
  P_COUNT="$(PYTHONDONTWRITEBYTECODE=1 python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$RESULT_FILE" 2>/dev/null || echo 0)"
  F_COUNT="$(PYTHONDONTWRITEBYTECODE=1 python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$RESULT_FILE" 2>/dev/null || echo 1)"
  if [[ -z "$TMP_WORK" ]]; then
    rm -f "$RESULT_FILE"
  fi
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

if [[ -z "$EXTERNAL_BASE" ]]; then
  if port_is_free "$PORT"; then
    PORT_OK=1
    echo "PASS cleanup_port_released port=$PORT"
  else
    PORT_OK=0
    echo "FAIL cleanup_port_released port=$PORT still bound"
    F_COUNT=$((F_COUNT + 1))
  fi
fi

if [[ -n "$TMP_WORK" && -d "$TMP_WORK" ]]; then
  rm -rf "$TMP_WORK"
fi
trap - EXIT INT TERM

echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
