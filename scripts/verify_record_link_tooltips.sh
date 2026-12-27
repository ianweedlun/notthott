#!/usr/bin/env bash
# verify_record_link_tooltips.sh — Verify house hover tooltips (data-notthott + /embed/tooltips.js) on record detail pages.
#
# Env:
#   PORT          loopback preview port (default 19009; any free loopback port in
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
# checks /npcs/197, /quests/5, /objects/31, /spells/116 for data-notthott on supported record
# links (item, spell, quest, npc, object), single <script src="/embed/tooltips.js" defer>,
# 0 tooltip script on /quests browse, SQL v_field_provenance cross-check (6 distinct IDs),
# and Playwright real-browser hover + Escape + horizontal overflow at 1440x900 and 390x844.
# Trap-kills its preview PID and confirms the port is free. Inline python only
# (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL lines then
# SUMMARY pass_count=N fail_count=M.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19009}"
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

TMP_WORK="$(mktemp -d /tmp/verify-record-link-tooltips.XXXXXX)"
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
  SELF_START="0"
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  SELF_START="1"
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

python3 - "$BASE_URL" "$DSN_RO" "$TMP_WORK" "$SELF_START" <<'PY'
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
TMP_WORK = sys.argv[3]
SELF_START = sys.argv[4] == "1"
RESULT_FILE = os.path.join(TMP_WORK, "result.json")

SUPPORTED_PREFIXES = ("item", "spell", "quest", "npc", "object")
PLURAL_TO_KIND = {
    "items": "item",
    "spells": "spell",
    "quests": "quest",
    "npcs": "npc",
    "objects": "object",
}
SUPPORTED_HREF_RE = re.compile(r"^/(items|spells|quests|npcs|objects)/([0-9]+)$")
VALID_DN_RE = re.compile(r"^(item|spell|quest|npc|object):[0-9]+$")
TOOLTIP_SELECTOR = "#notthott-tip"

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


def fetch(base, path):
    try:
        req = urllib.request.Request(base.rstrip("/") + path, method="GET")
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
        self.tooltip_scripts = 0
        self.main_outside_details_anchors = []
        self.outside_details_dn_anchors = []
        self._in_a = False
        self._a_href = ""
        self._a_dn = None
        self._a_in_main = False
        self._a_in_details = False
        self._a_text_parts = []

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
            self._in_a = True
            self._a_href = attr_map.get("href", "")
            self._a_dn = attr_map.get("data-notthott")
            self._a_in_main = self.main_depth > 0
            self._a_in_details = self.details_depth > 0
            self._a_text_parts = []

    def handle_data(self, data):
        if self._in_a:
            self._a_text_parts.append(data)

    def handle_endtag(self, tag):
        if tag == "a" and self._in_a:
            text = " ".join("".join(self._a_text_parts).split())
            if not self._a_in_details:
                if self._a_dn is not None:
                    self.outside_details_dn_anchors.append((self._a_href, self._a_dn))
                if self._a_in_main:
                    self.main_outside_details_anchors.append((self._a_href, self._a_dn, text))
            self._in_a = False
        elif tag == "main" and self.main_depth > 0:
            self.main_depth -= 1
        elif tag == "details" and self.details_depth > 0:
            self.details_depth -= 1


print(f"INFO SUPPORTED_PREFIXES={list(SUPPORTED_PREFIXES)} TOOLTIP_SELECTOR={TOOLTIP_SELECTOR}")

# 1. Fetch /embed/tooltips.js
js_code, js_body = fetch(BASE, "/embed/tooltips.js")
report(js_code == 200 and len(js_body) > 1000, "embed_tooltips_js_200",
       f"code={js_code} len={len(js_body)}")

# 2. Check detail pages: /npcs/197, /quests/5, /objects/31, /spells/116
targets = [
    ("/npcs/197", 12, "npc197"),
    ("/quests/5", 10, "quest5"),
    ("/objects/31", 1, "object31"),
    ("/spells/116", 0, "spell116"),
]
sampled_pairs = []
seen_pairs = set()

for path, min_covered, slug in targets:
    code, html = fetch(BASE, path)
    parser = PageParser()
    parser.feed(html)

    covered = 0
    misses = []
    matched_texts = []
    for href, dn, text in parser.main_outside_details_anchors:
        m = SUPPORTED_HREF_RE.match(href)
        if m:
            kind = PLURAL_TO_KIND[m.group(1)]
            eid = m.group(2)
            want = f"{kind}:{eid}"
            if dn == want:
                covered += 1
                matched_texts.append((href, text))
                if (kind, eid) not in seen_pairs:
                    seen_pairs.add((kind, eid))
                    sampled_pairs.append((kind, eid))
            else:
                misses.append((href, dn, want))

    bad_dn = []
    for href, dn in parser.outside_details_dn_anchors:
        if not VALID_DN_RE.match(dn):
            bad_dn.append((href, dn, "invalid_format"))
            continue
        m = SUPPORTED_HREF_RE.match(href)
        if not m or f"{PLURAL_TO_KIND[m.group(1)]}:{m.group(2)}" != dn:
            bad_dn.append((href, dn, "href_mismatch"))

    report(code == 200 and parser.tooltip_scripts == 1,
           f"detail_single_tooltips_script_{slug}",
           f"path={path} code={code} script_count={parser.tooltip_scripts}")
    report(code == 200 and len(misses) == 0 and covered >= min_covered,
           f"detail_main_links_covered_{slug}",
           f"path={path} covered={covered} min={min_covered} miss_count={len(misses)} misses={misses[:5]}")
    report(not bad_dn, f"detail_no_mismatched_data_notthott_{slug}",
           f"path={path} bad={bad_dn[:5]}")

    if SELF_START and path in ("/npcs/197", "/quests/5"):
        p_code, p_html = fetch("http://127.0.0.1:8123", path)
        p_parser = PageParser()
        p_parser.feed(p_html)
        prod_texts = [
            (href, text)
            for (href, _dn, text) in p_parser.main_outside_details_anchors
            if SUPPORTED_HREF_RE.match(href)
        ]
        cand_texts = [
            (href, text)
            for (href, _dn, text) in parser.main_outside_details_anchors
            if SUPPORTED_HREF_RE.match(href)
        ]
        report(p_code == 200 and prod_texts == cand_texts,
               f"link_texts_equal_prod_{slug}",
               f"prod_n={len(prod_texts)} cand_n={len(cand_texts)}")

# 3. Browse page /quests must have 0 /embed/tooltips.js script tags
b_code, b_html = fetch(BASE, "/quests")
b_parser = PageParser()
b_parser.feed(b_html)
report(b_code == 200 and b_parser.tooltip_scripts == 0,
       "browse_quests_zero_tooltips_script",
       f"code={b_code} script_count={b_parser.tooltip_scripts}")

# 4. SQL cross-check: 6 distinct numeric IDs in public.v_field_provenance
sample6 = sampled_pairs[:6]
sql_ok_n = 0
sql_errs = []
for kind, eid in sample6:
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

report(len(sample6) == 6 and sql_ok_n == 6, "sql_v_field_provenance_sample6",
       f"matched={sql_ok_n}/{len(sample6)} errs={sql_errs[:2]}")

# 5. Playwright real-browser hover + Escape + overflow check at 1440x900 and 390x844
pw_script = r"""
import json, os, sys
from playwright.sync_api import sync_playwright

base = sys.argv[1]
tmp_work = sys.argv[2]
chrome = "/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome"
pages = ["/quests/5", "/npcs/197"]
out = {"ok": False, "errors": [], "pages": {}}

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=chrome, headless=True)
    try:
        for path in pages:
            pinfo = {"overflow": {}, "script_status": None, "link_count": 0,
                     "hover_visible": False, "hover_text": "", "escape_hidden": False,
                     "screenshot": "", "has_name_or_desc": False}
            for vp_name, w, h in [("desktop", 1440, 900), ("mobile", 390, 844)]:
                page = browser.new_page(viewport={"width": w, "height": h})
                page_errors = []
                page.on("pageerror", lambda err: page_errors.append(str(err)))
                def on_resp(resp):
                    if resp.url.endswith("/embed/tooltips.js"):
                        pinfo["script_status"] = resp.status
                page.on("response", on_resp)
                page.goto(base + path, wait_until="networkidle", timeout=30000)
                dims = page.evaluate("() => ({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
                pinfo["overflow"][vp_name] = dims
                if vp_name == "desktop":
                    body_txt = page.locator("main").inner_text()
                    pinfo["has_name_or_desc"] = ("Name" in body_txt) or ("Title" in body_txt)
                    links = page.locator("main a[data-notthott]")
                    cnt = links.count()
                    target = None
                    outside_cnt = 0
                    for idx in range(cnt):
                        cand = links.nth(idx)
                        ok_vis = cand.evaluate("el => el.closest('details') === null && el.offsetParent !== null")
                        if ok_vis:
                            outside_cnt += 1
                            if target is None:
                                target = cand
                    pinfo["link_count"] = outside_cnt
                    if target is not None:
                        target.scroll_into_view_if_needed()
                        target.hover()
                        tip = page.locator("#notthott-tip")
                        try:
                            tip.wait_for(state="visible", timeout=3000)
                            pinfo["hover_visible"] = tip.is_visible()
                            pinfo["hover_text"] = tip.inner_text().strip()
                            shot = os.path.join(tmp_work, path.strip("/").replace("/", "_") + "_hover.png")
                            page.screenshot(path=shot)
                            pinfo["screenshot"] = shot
                        except Exception as e:
                            out["errors"].append(f"{path} hover_wait: {e}")
                        page.keyboard.press("Escape")
                        page.wait_for_timeout(150)
                        pinfo["escape_hidden"] = not tip.is_visible()
                if page_errors:
                    out["errors"].extend([f"{path} {vp_name}: {e}" for e in page_errors])
                page.close()
            out["pages"][path] = pinfo
        out["ok"] = True
    finally:
        browser.close()

print(json.dumps(out))
"""

pw_env = dict(os.environ, TMPDIR="/tmp", PYTHONDONTWRITEBYTECODE="1")
pw_res = subprocess.run(
    ["uv", "run", "--with", "playwright", "--no-project", "python", "-c", pw_script, BASE, TMP_WORK],
    env=pw_env, capture_output=True, text=True, timeout=120,
)
if pw_res.returncode != 0:
    report(False, "playwright_browser_hover", f"rc={pw_res.returncode} stderr={pw_res.stderr.strip()[:250]}")
else:
    try:
        pw = json.loads(pw_res.stdout.strip().splitlines()[-1])
    except Exception as e:
        pw = {"ok": False, "errors": [f"json_parse: {e} stdout={pw_res.stdout[:200]}"], "pages": {}}
    report(pw.get("ok") and not pw.get("errors"), "playwright_zero_pageerrors",
           f"errors={pw.get('errors')}")
    for path, slug in [("/quests/5", "quest5"), ("/npcs/197", "npc197")]:
        pinfo = pw.get("pages", {}).get(path, {})
        ov_d = pinfo.get("overflow", {}).get("desktop", {})
        ov_m = pinfo.get("overflow", {}).get("mobile", {})
        ov_ok = (
            ov_d.get("sw", 9999) <= ov_d.get("iw", 0) + 1
            and ov_m.get("sw", 9999) <= ov_m.get("iw", 0) + 1
        )
        report(ov_ok, f"playwright_no_horizontal_overflow_{slug}",
               f"desktop={ov_d} mobile={ov_m}")
        report(pinfo.get("script_status") == 200, f"playwright_tooltips_js_status_200_{slug}",
               f"status={pinfo.get('script_status')}")
        tip_txt = pinfo.get("hover_text", "")
        tip_ok = (
            pinfo.get("link_count", 0) >= 10
            and pinfo.get("hover_visible") is True
            and len(tip_txt) >= 4
            and "404" not in tip_txt
            and "not_available" not in tip_txt
            and pinfo.get("escape_hidden") is True
        )
        report(tip_ok, f"playwright_hover_tooltip_and_escape_{slug}",
               f"links={pinfo.get('link_count')} visible={pinfo.get('hover_visible')} esc_hidden={pinfo.get('escape_hidden')} text_len={len(tip_txt)} shot={pinfo.get('screenshot')} sample={tip_txt[:80]!r}")
        if path == "/npcs/197":
            report(pinfo.get("has_name_or_desc") is True, "npc197_record_rows_intact",
                   f"has_name_or_desc={pinfo.get('has_name_or_desc')}")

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
