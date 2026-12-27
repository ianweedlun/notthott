#!/usr/bin/env bash
# verify_search_tooltips.sh — Verify house hover tooltips (data-notthott + /embed/tooltips.js) on /search.
#
# Env:
#   PORT          loopback preview port (default 19001; any free loopback port in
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
# checks /search?q=frostbolt and /search?q=Stormwind for data-notthott on supported record
# links, single <script src="/embed/tooltips.js" defer>, SQL v_field_provenance cross-check,
# and Playwright real-browser hover + Escape + horizontal overflow at 1440x900 and 390x844.
# Trap-kills its preview PID and confirms the port is free. Inline python only
# (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL lines then
# SUMMARY pass_count=N fail_count=M.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19001}"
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

TMP_WORK="$(mktemp -d /tmp/verify-search-tooltips.XXXXXX)"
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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/embed/tooltips.js" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK/result.json" <<'PY'
import os
import re
import subprocess
import sys
import json
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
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


def fetch(path):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


class PageParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.main_depth = 0
        self.details_depth = 0
        self.main_anchors = []
        self.all_dn_anchors = []
        self.tooltip_scripts = 0

    def handle_starttag(self, tag, attrs):
        attr_map = dict(attrs)
        if tag == "main":
            self.main_depth += 1
        elif tag == "details":
            self.details_depth += 1
        elif tag == "script":
            if attr_map.get("src") == "/embed/tooltips.js":
                self.tooltip_scripts += 1
        elif tag == "a":
            href = attr_map.get("href", "")
            dn = attr_map.get("data-notthott")
            if dn is not None:
                self.all_dn_anchors.append((href, dn))
            if self.main_depth > 0:
                self.main_anchors.append((href, dn, self.details_depth > 0))

    def handle_endtag(self, tag):
        if tag == "main" and self.main_depth > 0:
            self.main_depth -= 1
        elif tag == "details" and self.details_depth > 0:
            self.details_depth -= 1


PLURAL_TO_KIND = {
    "npcs": "npc",
    "quests": "quest",
    "objects": "object",
    "spells": "spell",
    "items": "item",
}
SUPPORTED_HREF_RE = re.compile(r"^/(npcs|quests|objects|spells|items)/(\d+)$")
VALID_DN_RE = re.compile(r"^(item|spell|quest|npc|object):[0-9]+$")

# 1. Fetch /embed/tooltips.js
js_code, js_body = fetch("/embed/tooltips.js")
report(js_code == 200 and len(js_body) > 1000, "embed_tooltips_js_200",
       f"code={js_code} len={len(js_body)}")

# 2. Check /search?q=frostbolt and /search?q=Stormwind
targets = ["/search?q=frostbolt", "/search?q=Stormwind"]
sampled_pairs = []
seen_pairs = set()

for idx, path in enumerate(targets):
    code, html = fetch(path)
    parser = PageParser()
    parser.feed(html)

    expected_specs = []
    actual_specs = []
    mismatches = []
    for href, dn, _in_details in parser.main_anchors:
        m = SUPPORTED_HREF_RE.match(href)
        if m:
            want = f"{PLURAL_TO_KIND[m.group(1)]}:{m.group(2)}"
            expected_specs.append(want)
            if dn is not None:
                actual_specs.append(dn)
            if dn != want:
                mismatches.append((href, dn, want))
            else:
                pair = (PLURAL_TO_KIND[m.group(1)], m.group(2))
                if pair not in seen_pairs:
                    seen_pairs.add(pair)
                    sampled_pairs.append(pair)

    bad_dn = [(h, dn) for (h, dn) in parser.all_dn_anchors if not VALID_DN_RE.match(dn)]
    set_equal = (set(expected_specs) == set(actual_specs)) and (len(expected_specs) == len(actual_specs))

    report(code == 200 and len(expected_specs) > 0 and not mismatches and set_equal,
           f"html_main_links_data_notthott_{idx}",
           f"path={path} code={code} supported={len(expected_specs)} covered={len(actual_specs)} mismatches={mismatches[:3]}")
    report(not bad_dn, f"html_no_unsupported_data_notthott_{idx}",
           f"path={path} bad={bad_dn[:3]}")
    report(parser.tooltip_scripts == 1, f"html_single_tooltips_script_{idx}",
           f"path={path} script_count={parser.tooltip_scripts}")

    if path == "/search?q=frostbolt":
        report(len(actual_specs) >= 10, "frostbolt_min_10_data_notthott_links",
               f"count={len(actual_specs)}")

# 3. SQL cross-check: 5 distinct numeric IDs in public.v_field_provenance
sample5 = sampled_pairs[:5]
sql_ok_n = 0
sql_errs = []
for kind, eid in sample5:
    q = f"SELECT count(*) FROM public.v_field_provenance WHERE kind='{kind}' AND entity_id='{eid}';"
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", q],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=30,
    )
    if r.returncode == 0 and r.stdout.strip().isdigit() and int(r.stdout.strip()) >= 1:
        sql_ok_n += 1
    else:
        sql_errs.append((kind, eid, r.returncode, r.stdout.strip(), r.stderr.strip()[:120]))

report(len(sample5) == 5 and sql_ok_n == 5, "sql_v_field_provenance_sample5",
       f"matched={sql_ok_n}/{len(sample5)} errs={sql_errs[:2]}")

# 4. Playwright real-browser hover + Escape + overflow check at 1440x900 and 390x844
pw_script = r"""
import json, sys
from playwright.sync_api import sync_playwright

base = sys.argv[1]
url = base + "/search?q=frostbolt"
chrome = "/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"
out = {"ok": False, "errors": [], "overflow": {}, "script_status": None,
       "link_count": 0, "hover_visible": False, "hover_text": "",
       "escape_hidden": False}

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=chrome, headless=True)
    try:
        for vp_name, w, h in [("desktop", 1440, 900), ("mobile", 390, 844)]:
            page = browser.new_page(viewport={"width": w, "height": h})
            page_errors = []
            page.on("pageerror", lambda err: page_errors.append(str(err)))
            def on_resp(resp):
                if resp.url.endswith("/embed/tooltips.js"):
                    out["script_status"] = resp.status
            page.on("response", on_resp)
            page.goto(url, wait_until="networkidle", timeout=30000)
            dims = page.evaluate("() => ({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
            out["overflow"][vp_name] = dims
            if vp_name == "desktop":
                links = page.locator("main a[data-notthott]")
                out["link_count"] = links.count()
                if out["link_count"] > 0:
                    first = links.first
                    first.scroll_into_view_if_needed()
                    first.hover()
                    tip = page.locator("#notthott-tip")
                    try:
                        tip.wait_for(state="visible", timeout=3000)
                        out["hover_visible"] = tip.is_visible()
                        out["hover_text"] = tip.inner_text().strip()
                    except Exception as e:
                        out["errors"].append(f"hover_wait: {e}")
                    page.keyboard.press("Escape")
                    page.wait_for_timeout(150)
                    out["escape_hidden"] = not tip.is_visible()
            if page_errors:
                out["errors"].extend(page_errors)
            page.close()
        out["ok"] = True
    finally:
        browser.close()

print(json.dumps(out))
"""

pw_env = dict(os.environ, TMPDIR="/tmp", PYTHONDONTWRITEBYTECODE="1")
pw_res = subprocess.run(
    ["uv", "run", "--with", "playwright", "--no-project", "python", "-c", pw_script, BASE],
    env=pw_env, capture_output=True, text=True, timeout=120,
)
if pw_res.returncode != 0:
    report(False, "playwright_browser_hover", f"rc={pw_res.returncode} stderr={pw_res.stderr.strip()[:250]}")
else:
    try:
        pw = json.loads(pw_res.stdout.strip().splitlines()[-1])
    except Exception as e:
        pw = {"ok": False, "errors": [f"json_parse: {e} stdout={pw_res.stdout[:200]}"]}
    ov_d = pw.get("overflow", {}).get("desktop", {})
    ov_m = pw.get("overflow", {}).get("mobile", {})
    ov_ok = (
        ov_d.get("sw", 9999) <= ov_d.get("iw", 0) + 1
        and ov_m.get("sw", 9999) <= ov_m.get("iw", 0) + 1
    )
    report(pw.get("ok") and not pw.get("errors"), "playwright_zero_pageerrors",
           f"errors={pw.get('errors')}")
    report(ov_ok, "playwright_no_horizontal_overflow",
           f"desktop={ov_d} mobile={ov_m}")
    report(pw.get("script_status") == 200, "playwright_tooltips_js_status_200",
           f"status={pw.get('script_status')}")
    tip_txt = pw.get("hover_text", "")
    tip_ok = (
        pw.get("link_count", 0) >= 10
        and pw.get("hover_visible") is True
        and len(tip_txt) >= 4
        and "404" not in tip_txt
        and "not_available" not in tip_txt
        and pw.get("escape_hidden") is True
    )
    report(tip_ok, "playwright_hover_tooltip_and_escape",
           f"links={pw.get('link_count')} visible={pw.get('hover_visible')} esc_hidden={pw.get('escape_hidden')} text_len={len(tip_txt)} sample={tip_txt[:80]!r}")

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
