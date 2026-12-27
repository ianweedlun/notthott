#!/usr/bin/env bash
# verify_vendor_field_labels.sh — Verify /vendors/{id} main Fields & provenance <th> labels are human-readable.
#
# Issue #370 (QA-UX-ROUND-78 RED): the vendor properties distinct_items, entries_count and
# last_seen rendered as raw snake_case <th> row labels outside <details> on /vendors/{id}.
#
# Env:
#   PORT          loopback preview port (default 19037; any free integer in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#   PROD_BASE     optional (default http://127.0.0.1:8123) — live prod base used only
#                 for the /vendors/66 data-field row-parity comparison in self-start mode.
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3 read-only,
# checks 12 vendor pages (/vendors/66 + 11 sampled from /api/v1/vendors rows) for 0
# snake_case <th> outside <details> and the 3 new human labels on every page, re-sweeps
# 7 non-vendor record pages for 0 snake_case <th> outside <details>, compares /vendors/66
# data-field row order against live prod, trap-kills its preview PID and confirms the
# port is free.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19037}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PROD_BASE="${PROD_BASE:-http://127.0.0.1:8123}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-vendor-field-labels.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0
PORT_NUM=""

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
  if [[ "$SELF_STARTED" == "1" ]]; then
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
      echo "WARN port_still_bound_after_cleanup port=$PORT"
    fi
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  MODE="external"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  if ! [[ "$PORT" =~ ^[0-9]+$ ]]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  PORT_NUM=$((10#$PORT))
  if [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  MODE="self-start"

  BASE_URL="http://127.0.0.1:${PORT_NUM}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  NOTTHOTT_MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    --map-art-dir "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/vendors/66" 2>/dev/null || true)"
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

COUNTS_FILE="$TMP_WORK/counts.json"

PY_RC=0
python3 - "$BASE_URL" "$DSN_RO" "$COUNTS_FILE" "$MODE" "${PROD_BASE%/}" <<'PY' || PY_RC=$?
import json
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
COUNTS_FILE = sys.argv[3]
MODE = sys.argv[4]
PROD_BASE = sys.argv[5].rstrip("/")

pass_count = 0
fail_count = 0

NEW_LABELS = ["Distinct items", "Entries", "Last seen"]

RECORD_PAGES = [
    ("items_16802", "/items/16802"),
    ("spells_116", "/spells/116"),
    ("quests_5", "/quests/5"),
    ("npcs_197", "/npcs/197"),
    ("objects_31", "/objects/31"),
    ("factions_72", "/factions/72"),
    ("zones_12", "/zones/12"),
]

VOID_TAGS = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"}


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


def fetch(path, base=None):
    url = (base or BASE) + path
    try:
        req = urllib.request.Request(url, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


class RecordHTMLParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_main = False
        self.main_depth = 0
        self.details_depth = 0
        self.th_texts = []      # <th> text outside <details> within <main>
        self._th_buf = None
        self.data_fields = []   # every <tr data-field="..."> attr value in document order

    def handle_starttag(self, tag, attrs):
        am = dict(attrs)
        if tag == "main" and not self.in_main:
            self.in_main = True
            self.main_depth = 1
        elif self.in_main and tag not in VOID_TAGS:
            self.main_depth += 1

        if tag == "details":
            self.details_depth += 1

        if tag == "th" and self.in_main and self.details_depth == 0:
            self._th_buf = []

        if tag == "tr" and "data-field" in am:
            self.data_fields.append(am.get("data-field", ""))

    def handle_data(self, data):
        if self._th_buf is not None:
            self._th_buf.append(data)

    def handle_endtag(self, tag):
        if tag == "th" and self._th_buf is not None:
            self.th_texts.append("".join(self._th_buf).strip())
            self._th_buf = None
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        if self.in_main and tag not in VOID_TAGS:
            self.main_depth -= 1
            if self.main_depth <= 0:
                self.in_main = False


# 1. Vendor pages: /vendors/66 + 11 sampled from /api/v1/vendors rows.
vids = ["66"]
api_code, api_body = fetch("/api/v1/vendors?page_size=100")
rows = []
if api_code == 200:
    try:
        rows = json.loads(api_body).get("rows", [])
    except Exception:
        rows = []
report(api_code == 200 and len(rows) >= 12, "api_vendors_list", f"status={api_code} rows={len(rows)}")
for r in rows:
    nid = str(r.get("npc_id", ""))
    if nid and nid != "66" and nid not in vids:
        vids.append(nid)
    if len(vids) >= 12:
        break

vendor66_fields = None
for vid in vids[:12]:
    code, html = fetch(f"/vendors/{vid}")
    if code != 200:
        report(False, f"vendor_{vid}_fetch", f"status={code}")
        continue
    report(True, f"vendor_{vid}_fetch", "status=200")
    p = RecordHTMLParser()
    p.feed(html)
    offenders = [t for t in p.th_texts if "_" in t]
    report(
        len(offenders) == 0,
        f"vendor_{vid}_no_snake_th_outside_details",
        f"th_outside_details={len(p.th_texts)} offenders={len(offenders)} sample={offenders[:15]}",
    )
    missing = [lbl for lbl in NEW_LABELS if lbl not in set(p.th_texts)]
    report(
        len(missing) == 0,
        f"vendor_{vid}_new_labels_present",
        f"missing={missing}",
    )
    if vid == "66":
        vendor66_fields = p.data_fields

# 2. Record-page class re-sweep (non-vendor kinds): 0 snake_case <th> outside <details>.
for slug, path in RECORD_PAGES:
    code, html = fetch(path)
    if code != 200:
        report(False, f"record_{slug}_fetch", f"status={code} path={path}")
        continue
    report(True, f"record_{slug}_fetch", "status=200")
    p = RecordHTMLParser()
    p.feed(html)
    offenders = [t for t in p.th_texts if "_" in t]
    report(
        len(offenders) == 0,
        f"record_{slug}_no_snake_th_outside_details",
        f"th_outside_details={len(p.th_texts)} offenders={len(offenders)} sample={offenders[:15]}",
    )

# 3. Regression parity: /vendors/66 <tr data-field> row list equals live prod (self-start only).
if MODE == "self-start":
    p_code, p_html = fetch("/vendors/66", base=PROD_BASE)
    if p_code != 200:
        report(False, "parity_vendor_66_data_field_rows_eq_prod", f"prod_status={p_code} prod={PROD_BASE}")
    else:
        pp = RecordHTMLParser()
        pp.feed(p_html)
        cand_fields = vendor66_fields or []
        report(
            len(cand_fields) > 0 and cand_fields == pp.data_fields,
            "parity_vendor_66_data_field_rows_eq_prod",
            f"candidate_rows={len(cand_fields)} prod_rows={len(pp.data_fields)} equal={cand_fields == pp.data_fields}",
        )
else:
    report(True, "parity_vendor_66_data_field_rows_eq_prod", "skipped_external_base_mode")

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

if [[ "$PY_RC" != "0" ]]; then
  echo "FAIL python_probe_rc=$PY_RC"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi

PASS_COUNT=0
FAIL_COUNT=0
if [[ -f "$COUNTS_FILE" ]]; then
  read -r PASS_COUNT FAIL_COUNT < <(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["pass_count"], d["fail_count"])' "$COUNTS_FILE")
fi

# Stop preview and verify the port is free before reporting (self-start mode only).
if [[ "$SELF_STARTED" == "1" ]]; then
  stop_preview
  PORT_BOUND=0
  for _ in $(seq 1 25); do
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
      PORT_BOUND=1
      sleep 0.2
    else
      PORT_BOUND=0
      break
    fi
  done
  if [[ "$PORT_BOUND" == "1" ]]; then
    FAIL_COUNT=$((FAIL_COUNT + 1))
    echo "FAIL port_free_after_preview port=$PORT"
  else
    PASS_COUNT=$((PASS_COUNT + 1))
    echo "PASS port_free_after_preview port=$PORT"
  fi
fi

echo "SUMMARY pass_count=${PASS_COUNT} fail_count=${FAIL_COUNT}"
if [[ "$FAIL_COUNT" == "0" ]]; then
  exit 0
fi
exit 1
