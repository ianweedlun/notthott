#!/usr/bin/env bash
# verify_releases_baseline.sh — Verify /data-releases/cookbook canonical reprohash pin comparison,
# mismatch accuracy control, >=12px badge font floor, negative copy audit, and density budget.
#
# Env:
#   PORT            loopback preview port (default 19180; any free integer 1024..65535 except 8123)
#   DSN             PostgreSQL DSN (default: oracle_v3_f1_b777b9da read-only)
#   CANON_PIN_FILE  canonical reprohash pin file (default: /home/ian/notthott-serve/canon-reprohash)
#   EXTERNAL_BASE   optional e.g. http://127.0.0.1:8123 — read-only GET-only probe mode

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19180}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}}"
CANON_PIN_FILE="${CANON_PIN_FILE:-/home/ian/notthott-serve/canon-reprohash}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_ROOT="${TMPDIR:-/tmp}"
mkdir -p "$TMP_ROOT"
TMP_WORK="$(mktemp -d "${TMP_ROOT%/}/verify-releases-baseline.XXXXXX")"
SERVER_PID=""
ALT_PID=""
P_COUNT=0
F_COUNT=1

stop_pid() {
  local pid="$1"
  if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    for _ in $(seq 1 25); do
      kill -0 "$pid" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
}

cleanup() {
  stop_pid "$SERVER_PID"
  stop_pid "$ALT_PID"
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

port_is_free() {
  local p="$1"
  python3 - "$p" <<'PY'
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

wait_ready() {
  local url="$1"
  local pid="$2"
  local logf="$3"
  for _ in $(seq 1 150); do
    local code
    code="$(curl -s -o /dev/null -w '%{http_code}' "$url" 2>/dev/null || true)"
    if [[ "$code" == "200" ]]; then
      return 0
    fi
    if ! kill -0 "$pid" 2>/dev/null; then
      echo "FAIL server_process_exited_early url=$url"
      tail -20 "$logf" || true
      return 1
    fi
    sleep 0.2
  done
  echo "FAIL server_ready_timeout url=$url"
  tail -20 "$logf" || true
  return 1
}

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
  python3 - "$BASE_URL" "$CANON_PIN_FILE" "$TMP_WORK/result.json" <<'PY'
import json
import os
import re
import sys
import urllib.request

BASE = sys.argv[1].rstrip("/")
CANON_PIN_FILE = sys.argv[2]
RESULT_FILE = sys.argv[3]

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

def strip_details(html):
    no_details = re.sub(r"<details\b[^>]*>.*?</details>", "", html, flags=re.S | re.I)
    return re.sub(r"<[^>]+>", " ", no_details)

try:
    with urllib.request.urlopen(f"{BASE}/data-releases/cookbook", timeout=15) as resp:
        status = resp.status
        html = resp.read().decode("utf-8", errors="replace")
except Exception as exc:
    report(False, "external_cookbook_http_200", f"err={exc}")
    with open(RESULT_FILE, "w", encoding="utf-8") as f:
        json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
    sys.exit(0)

report(status == 200, "external_cookbook_http_200", f"status={status}")
visible = strip_details(html)

pre_fix_needle = "baseline needs a dated re-baseline ruling"
if pre_fix_needle in visible:
    print(f'PRE_FIX_SIGNATURE found_on={BASE}/data-releases/cookbook text="{pre_fix_needle}"')
    report(False, "external_no_false_d3_mismatch", "pre-fix signature present on external target")
else:
    print(f"NOTE external target has 0 occurrences of '{pre_fix_needle}' (fix appears deployed)")
    report(True, "external_no_false_d3_mismatch", "hits=0")
    canon = ""
    if os.path.isfile(CANON_PIN_FILE):
        canon = open(CANON_PIN_FILE, encoding="utf-8").read().strip()
    report(bool(canon) and canon in visible, "external_canon_pin_present", f"pin={canon[:12]}")
    report("matches canonical reprohash pin" in visible, "external_positive_match_label")
    report("badge-xs" not in html, "external_no_badge_xs")

with open(RESULT_FILE, "w", encoding="utf-8") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
else
  # Port gate: accept any integer 1024..65535 except 8123
  if ! [[ "$PORT" =~ ^[0-9]+$ ]]; then
    echo "FAIL refused_port_range port=$PORT (must be integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  PORT_NUM=$((10#$PORT))
  if [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024-65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  if ! port_is_free "$PORT_NUM"; then
    echo "FAIL port_already_in_use port=$PORT_NUM"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi

  ALT_PORT=$((PORT_NUM + 1))
  if [ "$ALT_PORT" -eq 8123 ]; then
    ALT_PORT=$((PORT_NUM + 2))
  fi
  if [ "$ALT_PORT" -gt 65535 ] || ! port_is_free "$ALT_PORT"; then
    echo "FAIL alt_port_unavailable port=$ALT_PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi

  BASE_URL="http://127.0.0.1:${PORT_NUM}"
  ALT_URL="http://127.0.0.1:${ALT_PORT}"

  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  # 1. Start primary preview with canonical pin file
  PGOPTIONS='-c default_transaction_read_only=on' \
    NOTTHOTT_CANON_REPROHASH_FILE="$CANON_PIN_FILE" \
    "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  if ! wait_ready "$BASE_URL/data-releases/cookbook" "$SERVER_PID" "$TMP_WORK/server.log"; then
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  # 2. Start mismatch accuracy-control preview on ALT_PORT with a different valid 64-hex pin
  ALT_PIN="1111111111111111111111111111111111111111111111111111111111111111"
  printf '%s\n' "$ALT_PIN" > "$TMP_WORK/alt-canon-reprohash"
  PGOPTIONS='-c default_transaction_read_only=on' \
    NOTTHOTT_CANON_REPROHASH_FILE="$TMP_WORK/alt-canon-reprohash" \
    "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${ALT_PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/alt_server.log" 2>&1 &
  ALT_PID=$!

  if ! wait_ready "$ALT_URL/data-releases/cookbook" "$ALT_PID" "$TMP_WORK/alt_server.log"; then
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  # 3. HTML / copy / accuracy-control / density checks
  python3 - "$BASE_URL" "$ALT_URL" "$CANON_PIN_FILE" "$ALT_PIN" "$ROOT" "$TMP_WORK/result.json" <<'PY'
import json
import os
import re
import sys
import urllib.request

BASE = sys.argv[1].rstrip("/")
ALT_BASE = sys.argv[2].rstrip("/")
CANON_PIN_FILE = sys.argv[3]
ALT_PIN = sys.argv[4]
ROOT = sys.argv[5]
RESULT_FILE = sys.argv[6]

sys.path.insert(0, os.path.join(ROOT, "toolkit", "scripts"))
import density_budget  # noqa: E402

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

def http_get(url):
    with urllib.request.urlopen(url, timeout=20) as resp:
        return resp.status, resp.read().decode("utf-8", errors="replace")

def strip_details_text(html):
    no_details = re.sub(r"<details\b[^>]*>.*?</details>", "", html, flags=re.S | re.I)
    return re.sub(r"<[^>]+>", " ", no_details)

# Primary preview checks
canon_pin = ""
if os.path.isfile(CANON_PIN_FILE):
    canon_pin = open(CANON_PIN_FILE, encoding="utf-8").read().strip()
report(bool(re.fullmatch(r"[0-9a-f]{64}", canon_pin)), "canon_pin_file_valid_hex64", f"pin={canon_pin}")

status, html = http_get(f"{BASE}/data-releases/cookbook")
report(status == 200, "cookbook_http_200", f"status={status}")
visible = strip_details_text(html)

report("Canonical reprohash pin:" in visible, "cookbook_canonical_pin_label_present")
report(bool(canon_pin) and canon_pin in visible, "cookbook_canonical_pin_hash_present", f"pin={canon_pin[:12]}")

m_live = re.search(r"Live reprohash:</span>\s*<code[^>]*>([0-9a-f]{64})</code>", html)
live_hash = m_live.group(1) if m_live else ""
report(bool(live_hash) and live_hash == canon_pin, "cookbook_live_hash_equals_canon_pin", f"live={live_hash[:12]} pin={canon_pin[:12]}")

report("matches canonical reprohash pin" in visible, "cookbook_positive_match_label_present")
report("differs — baseline needs a dated re-baseline ruling" not in visible, "cookbook_no_old_differs_warning")
report("baseline needs a dated re-baseline ruling" not in visible, "cookbook_no_rebaseline_ruling_outside_details")
report("(D3 baseline)" not in visible, "cookbook_no_d3_baseline_label_outside_details")
report("f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10" not in visible, "cookbook_no_d3_hash_outside_details")

# Negative copy / DOM audit outside <details>
for phrase in ("statement model", "held layer", "v_field_provenance", "winning statement"):
    hits = visible.lower().count(phrase)
    report(hits == 0, f"negative_copy_absent_{phrase.replace(' ', '_')}", f"hits={hits}")

badge_xs_hits = html.count("badge-xs")
report(badge_xs_hits == 0, "cookbook_no_badge_xs", f"hits={badge_xs_hits}")

# Accuracy control: mismatch preview on ALT_BASE
alt_status, alt_html = http_get(f"{ALT_BASE}/data-releases/cookbook")
alt_visible = strip_details_text(alt_html)
report(alt_status == 200, "mismatch_control_http_200", f"status={alt_status}")
report(ALT_PIN in alt_visible, "mismatch_control_alt_pin_rendered", f"alt_pin={ALT_PIN[:12]}")
report("differs from canonical reprohash pin" in alt_visible, "mismatch_control_shows_mismatch_label")
report("matches canonical reprohash pin" not in alt_visible, "mismatch_control_hides_match_label")
report("badge-xs" not in alt_html, "mismatch_control_no_badge_xs")

# Density measurement vs deployed budget file (fallback repo copy)
budget_path = "/home/ian/notthott-serve/deploy/toolkit/density-budget.json"
if not os.path.isfile(budget_path):
    budget_path = os.path.join(ROOT, "toolkit", "density-budget.json")
with open(budget_path, encoding="utf-8") as bf:
    budget_doc = json.load(bf)
reading_cap = int(budget_doc.get("reading_max", 800))
counts = density_budget.measure_html(html)
reading = int(counts.get("reading", 0))
dom_words = int(counts.get("dom", 0))
hidden_words = int(counts.get("hidden", 0))
closed_details = int(counts.get("closed_details", 0))
report(
    reading <= reading_cap,
    "cookbook_density_measure_html",
    f"reading={reading} cap={reading_cap} dom={dom_words} hidden={hidden_words} closed_details={closed_details} budget={budget_path}",
)

with open(RESULT_FILE, "w", encoding="utf-8") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY

  # 4. Playwright computed font-size >= 12px and 0 horizontal overflow at 1440x900 and 390x844
  CHROME_BIN="${CHROME_BIN:-}"
  if [[ -z "$CHROME_BIN" ]]; then
    CHROME_BIN="$(ls -d /home/ian/.cache/ms-playwright/chromium-*/chrome-linux64/chrome 2>/dev/null | sort -V | tail -n 1 || true)"
  fi
  if [[ -z "$CHROME_BIN" || ! -x "$CHROME_BIN" ]]; then
    echo "FAIL playwright_chrome_missing path=$CHROME_BIN"
    python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); d["fail_count"]+=1; json.dump(d, open(sys.argv[1],"w"))' "$TMP_WORK/result.json"
  else
    TMPDIR="$TMP_ROOT" uv run --with playwright --no-project python - "$BASE_URL" "$CHROME_BIN" "$TMP_WORK/result.json" <<'PY'
import json
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
CHROME_BIN = sys.argv[2]
RESULT_FILE = sys.argv[3]

with open(RESULT_FILE, encoding="utf-8") as f:
    res = json.load(f)

def report(ok, name, detail=""):
    detail = str(detail).replace("\n", " ")
    if ok:
        res["pass_count"] += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        res["fail_count"] += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=CHROME_BIN, headless=True)
    for vw, vh in ((1440, 900), (390, 844)):
        page = browser.new_page(viewport={"width": vw, "height": vh})
        page.goto(f"{BASE}/data-releases/cookbook", wait_until="networkidle", timeout=20000)
        metrics = page.evaluate("""() => {
            const overflow = document.documentElement.scrollWidth - document.documentElement.clientWidth;
            const els = Array.from(document.querySelectorAll('section.card .badge, section.card span, section.card code, .badge'));
            const sizes = els.map(el => ({
                text: (el.textContent || '').trim().slice(0, 40),
                cls: el.className || '',
                fontSize: parseFloat(getComputedStyle(el).fontSize || '0')
            })).filter(x => x.text.length > 0);
            const minSize = sizes.length ? Math.min(...sizes.map(x => x.fontSize)) : 0;
            const below12 = sizes.filter(x => x.fontSize < 12.0);
            return { overflow, count: sizes.length, minSize, below12 };
        }""")
        report(
            metrics["overflow"] <= 0,
            f"playwright_no_overflow_{vw}x{vh}",
            f"overflow_px={metrics['overflow']}",
        )
        report(
            metrics["count"] > 0 and len(metrics["below12"]) == 0,
            f"playwright_font_floor_12px_{vw}x{vh}",
            f"checked={metrics['count']} min_px={metrics['minSize']:.2f} below12={metrics['below12']}",
        )
        page.close()
    browser.close()

with open(RESULT_FILE, "w", encoding="utf-8") as f:
    json.dump(res, f)
PY
  fi

  stop_pid "$SERVER_PID"
  SERVER_PID=""
  stop_pid "$ALT_PID"
  ALT_PID=""

  if port_is_free "$PORT_NUM" && port_is_free "$ALT_PORT"; then
    echo "PASS cleanup_ports_released ports=${PORT_NUM},${ALT_PORT}"
  else
    echo "FAIL cleanup_ports_released ports=${PORT_NUM},${ALT_PORT}"
    python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); d["fail_count"]+=1; json.dump(d, open(sys.argv[1],"w"))' "$TMP_WORK/result.json"
  fi
fi

if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
