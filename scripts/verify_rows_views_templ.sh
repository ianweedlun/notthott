#!/usr/bin/env bash
# verify_rows_views_templ.sh — Verify Ask rows-table views (item_sources,
# vendors_sold_by, trainers_taught_by) render via typed templ components
# (ItemSourcesView / VendorsSoldByView / TrainersTaughtByView with
# data-rows-view="<kind>" markers, tr[data-rows-view-row="1"] parity with
# API view.rows, ordered row links, heading order, OpenAPI + API JSON parity,
# Playwright 1440x900 and 390x844).
#
# Env:
#   PORT          loopback preview port (default 19021; any free loopback port in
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
PORT="${PORT:-19021}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-rows-templ.XXXXXX)"
SERVER_PID=""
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
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

IS_EXTERNAL=0
if [[ -n "$EXTERNAL_BASE" ]]; then
  IS_EXTERNAL=1
  BASE_URL="${EXTERNAL_BASE%/}"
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
    echo "FAIL port_already_in_use port=$PORT_NUM"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi

  BASE_URL="http://127.0.0.1:${PORT_NUM}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/api/v1/ask?q=who+teaches+spell+116%3F" 2>/dev/null || true)"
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
    echo "FAIL server_ready_timeout port=$PORT_NUM"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

PASS_COUNT=0
FAIL_COUNT=0

PY_OUT="$(python3 - "$BASE_URL" "$IS_EXTERNAL" <<'PY'
import html.parser
import json
import sys
import urllib.error
import urllib.parse
import urllib.request
import jsonschema

BASE = sys.argv[1].rstrip("/")
IS_EXTERNAL = sys.argv[2] == "1"
PROD_BASE = "http://127.0.0.1:8123"
QUERIES = [
    {"query": "where does item 10338 drop?", "kind": "item_sources", "intent": "item.sources"},
    {"query": "who sells item 85?", "kind": "vendors_sold_by", "intent": "vendors.sold_by"},
    {"query": "who teaches spell 116?", "kind": "trainers_taught_by", "intent": "trainers.taught_by"},
]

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

class AskRowsHTMLParser(html.parser.HTMLParser):
    def __init__(self):
        super().__init__()
        self.details_depth = 0
        self.rows_view_markers = []
        self.headings = []
        self._in_h = None
        self._h_buf = []
        self.outside_ths = []
        self._in_th = False
        self._th_buf = []
        self.outside_text_chunks = []
        self.row_first_hrefs = []
        self._in_marked_row = False
        self._marked_row_href = None
        self.prov_drawers = []
        self._in_details_summary = False
        self._summary_buf = []
        self._cur_details_open = False

    def handle_starttag(self, tag, attrs):
        attr_map = dict(attrs)
        if tag == "details":
            self._cur_details_open = "open" in attr_map
            self.details_depth += 1
        elif tag == "summary" and self.details_depth > 0:
            self._in_details_summary = True
            self._summary_buf = []

        marker = attr_map.get("data-rows-view")
        if tag == "div" and marker:
            self.rows_view_markers.append(marker)

        if tag in ("h1", "h2", "h3"):
            self._in_h = tag
            self._h_buf = []
        if tag == "th" and self.details_depth == 0:
            self._in_th = True
            self._th_buf = []
        if tag == "tr" and self.details_depth == 0 and attr_map.get("data-rows-view-row") == "1":
            self._in_marked_row = True
            self._marked_row_href = None
        if tag == "a" and self._in_marked_row and self._marked_row_href is None:
            href = attr_map.get("href", "")
            if href:
                self._marked_row_href = href

    def handle_endtag(self, tag):
        if tag == "summary" and self._in_details_summary:
            txt = "".join(self._summary_buf).strip()
            if "Where this came from" in txt:
                self.prov_drawers.append({"open": self._cur_details_open})
            self._in_details_summary = False
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        if tag == self._in_h:
            self.headings.append((tag, "".join(self._h_buf).strip()))
            self._in_h = None
        if tag == "th" and self._in_th:
            self.outside_ths.append("".join(self._th_buf).strip())
            self._in_th = False
        if tag == "tr" and self._in_marked_row:
            self.row_first_hrefs.append(self._marked_row_href or "")
            self._in_marked_row = False

    def handle_data(self, data):
        if self._in_details_summary:
            self._summary_buf.append(data)
        if self._in_h:
            self._h_buf.append(data)
        if self._in_th:
            self._th_buf.append(data)
        if self.details_depth == 0:
            self.outside_text_chunks.append(data)

def expected_row_hrefs(kind, rows):
    out = []
    for r in rows:
        if not isinstance(r, dict):
            out.append("")
            continue
        if kind == "item_sources":
            sk = str(r.get("source_kind") or "")
            try:
                sid = int(r.get("source_id") or 0)
            except Exception:
                sid = 0
            if sid > 0 and sk == "npc":
                out.append(f"/npcs/{sid}")
            elif sid > 0 and sk == "object":
                out.append(f"/objects/{sid}")
            else:
                out.append("")
            continue
        href = str(r.get("href") or "").strip()
        if not href:
            try:
                npc_id = int(r.get("npc_id") or 0)
            except Exception:
                npc_id = 0
            if npc_id > 0:
                href = f"/npcs/{npc_id}"
        out.append(href)
    return out

# Load OpenAPI schema
st, oa_body = fetch(BASE + "/api/v1/openapi.json")
oa_doc = None
resolver = None
ask_schema = None
if st == 200:
    try:
        oa_doc = json.loads(oa_body)
        ask_schema = oa_doc.get("components", {}).get("schemas", {}).get("AskResult")
        resolver = jsonschema.RefResolver.from_schema(oa_doc)
    except Exception:
        oa_doc = None
report(oa_doc is not None and ask_schema is not None, "openapi_loaded", f"status={st}")

for idx, spec in enumerate(QUERIES, 1):
    q = spec["query"]
    kind = spec["kind"]
    qp = urllib.parse.quote(q)
    st_api, api_body = fetch(f"{BASE}/api/v1/ask?q={qp}")
    api_json = None
    if st_api == 200:
        try:
            api_json = json.loads(api_body)
        except Exception:
            api_json = None
    view_obj = (api_json or {}).get("view") or {}
    api_rows = view_obj.get("rows") or []
    ok_api = (
        st_api == 200
        and api_json is not None
        and api_json.get("intent") == spec["intent"]
        and isinstance(api_json.get("view"), dict)
        and view_obj.get("kind") == kind
        and len(api_rows) > 0
    )
    report(ok_api, f"q{idx}_api_{kind}", f"q={q!r} status={st_api} kind={view_obj.get('kind')} rows={len(api_rows)}")

    if ask_schema is not None and api_json is not None:
        try:
            jsonschema.validate(instance=api_json, schema=ask_schema, resolver=resolver)
            report(True, f"q{idx}_openapi_valid")
        except Exception as e:
            report(False, f"q{idx}_openapi_valid", str(e)[:160])
    else:
        report(False, f"q{idx}_openapi_valid", "missing schema or api_json")

    if not IS_EXTERNAL and api_json is not None:
        pst, pbody = fetch(f"{PROD_BASE}/api/v1/ask?q={qp}")
        prod_view = None
        if pst == 200:
            try:
                prod_view = json.loads(pbody).get("view")
            except Exception:
                prod_view = None
        report(pst == 200 and prod_view == view_obj, f"q{idx}_api_view_equal_prod", f"prod_status={pst}")

    st_html, html_body = fetch(f"{BASE}/ask?q={qp}")
    report(st_html == 200, f"q{idx}_html_200", f"status={st_html}")
    p = AskRowsHTMLParser()
    try:
        p.feed(html_body)
    except Exception as e:
        report(False, f"q{idx}_html_parse", str(e)[:160])

    marker_count = sum(1 for m in p.rows_view_markers if m == kind)
    report(marker_count == 1, f"q{idx}_rows_view_root_marker", f"kind={kind} count={marker_count}")

    bad_ths = [t for t in p.outside_ths if "_" in t]
    report(len(bad_ths) == 0, f"q{idx}_th_no_underscore", f"bad_ths={bad_ths}")

    expected_hrefs = expected_row_hrefs(kind, api_rows)
    report(len(p.row_first_hrefs) == len(api_rows) and len(api_rows) > 0, f"q{idx}_row_parity",
           f"tr={len(p.row_first_hrefs)} api={len(api_rows)}")
    report(p.row_first_hrefs == expected_hrefs, f"q{idx}_row_hrefs",
           f"matched={sum(1 for a, b in zip(p.row_first_hrefs, expected_hrefs) if a == b)}/{len(expected_hrefs)}")

    levels = {"h1": 1, "h2": 2, "h3": 3}
    max_level = 0
    skip = None
    for tag, txt in p.headings:
        lvl = levels.get(tag, 0)
        if lvl and lvl > max_level + 1:
            skip = f"{tag}:{txt}"
            break
        if lvl > max_level:
            max_level = lvl
    report(skip is None and max_level >= 2, f"q{idx}_heading_order",
           f"skip={skip} headings={[t for t, _ in p.headings]}")

    report(len(p.prov_drawers) >= 1 and not p.prov_drawers[0]["open"], f"q{idx}_provenance_closed",
           f"drawers={p.prov_drawers}")

print(f"PY_SUMMARY pass={pass_count} fail={fail_count}")
PY
)"
echo "$PY_OUT" | sed '/^PY_SUMMARY /d'
PY_PASS="$(echo "$PY_OUT" | awk -F'[ =]' '/^PY_SUMMARY /{print $3}')"
PY_FAIL="$(echo "$PY_OUT" | awk -F'[ =]' '/^PY_SUMMARY /{print $5}')"
PASS_COUNT=$((PASS_COUNT + ${PY_PASS:-0}))
FAIL_COUNT=$((FAIL_COUNT + ${PY_FAIL:-1}))

# Playwright check at 1440x900 and 390x844
PW_OUT="$(TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$TMP_WORK" <<'PY'
import sys
import urllib.parse
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
OUT_DIR = sys.argv[2]
URL = f"{BASE}/ask?q=" + urllib.parse.quote("where does item 10338 drop?")
CHROME = "/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=CHROME, headless=True)
    for w, h in [(1440, 900), (390, 844)]:
        page = browser.new_page(viewport={"width": w, "height": h})
        errors = []
        page.on("pageerror", lambda err: errors.append(str(err)))
        page.goto(URL, wait_until="networkidle", timeout=30000)
        report(len(errors) == 0, f"pw_{w}x{h}_no_pageerror", f"errors={errors}")
        dims = page.evaluate("() => ({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
        report(dims["sw"] <= dims["iw"] + 1, f"pw_{w}x{h}_no_overflow", f"sw={dims['sw']} iw={dims['iw']}")
        root_loc = page.locator('div[data-rows-view="item_sources"]')
        vis = root_loc.count() == 1 and root_loc.first.is_visible()
        report(vis, f"pw_{w}x{h}_rows_root_visible", f"count={root_loc.count()}")
        fit = page.evaluate("""() => {
            const root = document.querySelector('div[data-rows-view="item_sources"]');
            if (!root) return {ok: false, tables: 0, bad: 0, badWraps: 0};
            const tables = Array.from(root.querySelectorAll('table'));
            const bad = tables.filter(t => t.getBoundingClientRect().right > window.innerWidth + 1);
            const wraps = Array.from(root.querySelectorAll('.sources-tablewrap'));
            const badWraps = wraps.filter(wr => wr.scrollWidth > wr.clientWidth + 1);
            return {ok: tables.length >= 1 && bad.length === 0 && badWraps.length === 0,
                    tables: tables.length, bad: bad.length, badWraps: badWraps.length};
        }""")
        report(bool(fit.get("ok")), f"pw_{w}x{h}_table_fits", str(fit))
        page.screenshot(path=f"{OUT_DIR}/rows_{w}x{h}.png")
        page.close()
    browser.close()

print(f"PW_SUMMARY pass={pass_count} fail={fail_count}")
PY
)"
echo "$PW_OUT" | sed '/^PW_SUMMARY /d'
PW_PASS="$(echo "$PW_OUT" | awk -F'[ =]' '/^PW_SUMMARY /{print $3}')"
PW_FAIL="$(echo "$PW_OUT" | awk -F'[ =]' '/^PW_SUMMARY /{print $5}')"
PASS_COUNT=$((PASS_COUNT + ${PW_PASS:-0}))
FAIL_COUNT=$((FAIL_COUNT + ${PW_FAIL:-1}))

if [[ "$IS_EXTERNAL" == "0" ]]; then
  stop_preview
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT_NUM}$"; then
    echo "FAIL preview_port_not_free port=$PORT_NUM"
    FAIL_COUNT=$((FAIL_COUNT + 1))
  else
    echo "PASS preview_port_free port=$PORT_NUM"
    PASS_COUNT=$((PASS_COUNT + 1))
  fi
fi

echo "SUMMARY pass_count=$PASS_COUNT fail_count=$FAIL_COUNT"
if [[ "$FAIL_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
