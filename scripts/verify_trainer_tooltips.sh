#!/usr/bin/env bash
# verify_trainer_tooltips.sh — Verify house hover tooltips (data-notthott + /embed/tooltips.js)
# on /trainers/1430, /trainers/11031, and /trainers.
#
# Env:
#   PORT          loopback preview port (default 19003; any free loopback port in
#                 1024..65535 except 8123; port 8123 production is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT (1024..65535 except 8123) against oracle_v2_b1_prod_02a730c3 read-only,
# checks DOM <main> links, <script src="/embed/tooltips.js" defer> count, SQL provenance
# cross-check on 5 sampled IDs, and Playwright real-browser hover + Escape dismissal at
# 1440x900 and 390x844. Trap-kills preview PID and confirms port free afterwards.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19003}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"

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

TMP_WORK="$(mktemp -d /tmp/verify-trainer-tooltips.XXXXXX)"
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
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ] || [ "$PORT" -eq 8123 ]; then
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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/trainers/1430" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK/http_result.json" <<'PY'
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
RESULT_FILE = sys.argv[3]

SUPPORTED_HREF_RE = re.compile(r"^/(npcs|quests|objects|spells|items)/(\d+)$")
SUPPORTED_ATTR_RE = re.compile(r"^(item|spell|quest|npc|object):[0-9]+$")
SEG_TO_KIND = {
    "npcs": "npc",
    "quests": "quest",
    "objects": "object",
    "spells": "spell",
    "items": "item",
}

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
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


class PageParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.main_depth = 0
        self.details_depth = 0
        self.main_links = []
        self.all_dn_links = []
        self.tooltip_scripts = 0

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == "main":
            self.main_depth += 1
        elif tag == "details":
            self.details_depth += 1
        elif tag == "script":
            if d.get("src") == "/embed/tooltips.js":
                self.tooltip_scripts += 1
        elif tag == "a":
            href = d.get("href", "")
            dn = d.get("data-notthott")
            if dn is not None:
                self.all_dn_links.append((href, dn))
            if self.main_depth > 0:
                self.main_links.append((href, dn, self.details_depth > 0))

    def handle_endtag(self, tag):
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        elif tag == "main" and self.main_depth > 0:
            self.main_depth -= 1


js_code, js_body = fetch("/embed/tooltips.js")
report(
    js_code == 200 and len(js_body) > 1000,
    "embed_tooltips_js_fetch",
    f"code={js_code} len={len(js_body)}",
)

sampled_specs = []
seen_specs = set()

for path in ["/trainers/1430", "/trainers/11031", "/trainers"]:
    code, html = fetch(path)
    report(code == 200, f"http_200_{path.strip('/').replace('/', '_')}", f"code={code}")
    if code != 200:
        continue
    p = PageParser()
    p.feed(html)

    expected_specs = set()
    actual_matching_specs = set()
    mismatches = []
    for href, dn, _in_det in p.main_links:
        m = SUPPORTED_HREF_RE.match(href)
        if m:
            want = f"{SEG_TO_KIND[m.group(1)]}:{m.group(2)}"
            expected_specs.add(want)
            if dn == want:
                actual_matching_specs.add(dn)
                if dn not in seen_specs:
                    seen_specs.add(dn)
                    sampled_specs.append(dn)
            else:
                mismatches.append((href, dn, want))

    bad_attrs = [(h, dn) for h, dn in p.all_dn_links if not SUPPORTED_ATTR_RE.match(dn)]
    set_eq = expected_specs == actual_matching_specs and not mismatches and not bad_attrs
    if path == "/trainers/1430":
        min_ok = len(actual_matching_specs) >= 8
        report(
            set_eq and min_ok,
            "dom_main_links_trainers_1430",
            f"covered={len(actual_matching_specs)} expected={len(expected_specs)} mismatches={mismatches[:3]} bad_attrs={bad_attrs[:3]}",
        )
    else:
        report(
            set_eq,
            f"dom_main_links_{path.strip('/').replace('/', '_')}",
            f"covered={len(actual_matching_specs)} expected={len(expected_specs)} mismatches={mismatches[:3]} bad_attrs={bad_attrs[:3]}",
        )

    report(
        p.tooltip_scripts == 1,
        f"script_tag_once_{path.strip('/').replace('/', '_')}",
        f"count={p.tooltip_scripts}",
    )

# Sample 5 distinct IDs from data-notthott and verify in SQL public.v_field_provenance
sample5 = sampled_specs[:5]
sql_ok = 0
sql_errs = []
for spec in sample5:
    kind, eid = spec.split(":", 1)
    q = f"SELECT count(*) FROM public.v_field_provenance WHERE kind='{kind}' AND entity_id='{eid}';"
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", q],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=30,
    )
    if r.returncode != 0:
        sql_errs.append((spec, r.stderr.strip()[:120]))
    else:
        cnt = int(r.stdout.strip() or "0")
        if cnt >= 1:
            sql_ok += 1
        else:
            sql_errs.append((spec, f"count={cnt}"))

report(
    len(sample5) == 5 and sql_ok == 5 and not sql_errs,
    "sql_v_field_provenance_sample5",
    f"verified={sql_ok}/5 sample={sample5} errs={sql_errs[:3]}",
)

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
PY_HTTP_RC=$?
if [[ -f "$TMP_WORK/http_result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/http_result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/http_result.json" 2>/dev/null || echo 1)"
elif [[ "$PY_HTTP_RC" -ne 0 ]]; then
  echo "FAIL http_python_harness_crashed rc=$PY_HTTP_RC"
  F_COUNT=$((F_COUNT + 1))
fi

# Playwright real-browser hover verification on /trainers/1430 at 1440x900 and 390x844
if [[ ! -x "$CHROME_BIN" ]]; then
  echo "FAIL playwright_chrome_missing path=$CHROME_BIN"
  F_COUNT=$((F_COUNT + 1))
else
  TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$CHROME_BIN" "$TMP_WORK/pw_result.json" <<'PY'
import json
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
CHROME = sys.argv[2]
OUT = sys.argv[3]

pw_pass = 0
pw_fail = 0


def report(ok, name, detail=""):
    global pw_pass, pw_fail
    detail = str(detail).replace("\n", " ")
    if ok:
        pw_pass += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        pw_fail += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=CHROME, headless=True)
    try:
        for width, height in [(1440, 900), (390, 844)]:
            ctx = browser.new_context(viewport={"width": width, "height": height})
            page = ctx.new_page()
            page_errors = []
            js_statuses = []
            page.on("pageerror", lambda err: page_errors.append(str(err)))
            page.on("response", lambda resp: js_statuses.append(resp.status) if resp.url.endswith("/embed/tooltips.js") else None)

            page.goto(f"{BASE}/trainers/1430", wait_until="networkidle", timeout=30000)
            sw = page.evaluate("document.documentElement.scrollWidth")
            iw = page.evaluate("window.innerWidth")
            report(sw <= iw + 1, f"pw_viewport_{width}x{height}_no_overflow", f"scrollWidth={sw} innerWidth={iw}")
            report(200 in js_statuses, f"pw_tooltips_js_200_{width}x{height}", f"statuses={js_statuses}")

            links = page.locator("main a[data-notthott]")
            cnt = links.count()
            if width == 1440:
                report(cnt >= 8, "pw_min_data_notthott_links_1430", f"count={cnt}")
                if cnt > 0:
                    links.first.hover()
                    tip = page.locator("#notthott-tip")
                    try:
                        tip.wait_for(state="visible", timeout=3000)
                        txt = tip.inner_text().strip()
                        lower = txt.lower()
                        ok_tip = len(txt) >= 4 and "404" not in lower and "not_available" not in lower
                        report(ok_tip, "pw_hover_tooltip_visible_1430", f"text={txt[:80]!r}")
                    except Exception as e:
                        report(False, "pw_hover_tooltip_visible_1430", f"err={e}")
                    page.keyboard.press("Escape")
                    page.wait_for_timeout(150)
                    hidden_after_esc = not tip.is_visible()
                    report(hidden_after_esc, "pw_escape_hides_tooltip_1430", f"visible_after_esc={tip.is_visible()}")
                else:
                    report(False, "pw_hover_tooltip_visible_1430", "no main a[data-notthott] found")

            report(len(page_errors) == 0, f"pw_zero_pageerrors_{width}x{height}", f"errors={page_errors[:3]}")
            ctx.close()
    finally:
        browser.close()

with open(OUT, "w") as f:
    json.dump({"pass_count": pw_pass, "fail_count": pw_fail}, f)
PY
  PW_RC=$?
  if [[ -f "$TMP_WORK/pw_result.json" ]]; then
    PW_P="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/pw_result.json" 2>/dev/null || echo 0)"
    PW_F="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/pw_result.json" 2>/dev/null || echo 1)"
    P_COUNT=$((P_COUNT + PW_P))
    F_COUNT=$((F_COUNT + PW_F))
  elif [[ "$PW_RC" -ne 0 ]]; then
    echo "FAIL playwright_harness_crashed rc=$PW_RC"
    F_COUNT=$((F_COUNT + 1))
  fi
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
    P_COUNT=$((P_COUNT + 1))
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
