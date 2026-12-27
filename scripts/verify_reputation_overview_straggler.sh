#!/usr/bin/env bash
# verify_reputation_overview_straggler.sh — Verify /reputation overview lead <p> carries data-rep-overview-pretty + text-wrap: pretty.
#
# Env:
#   PORT          loopback preview port (default 19019; any free loopback port in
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
# checks /reputation HTML + HX-Request + /factions/72 link, runs Playwright at 1440x900
# and 390x844 for overflow, computed textWrapStyle == "pretty", and <main> innerText
# parity with prod, trap-kills its preview PID and verifies the port is free.
# Inline python only (PYTHONDONTWRITEBYTECODE=1).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19019}"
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

TMP_WORK="$(mktemp -d /tmp/verify-rep-overview-straggler.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0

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
  if [[ "$SELF_STARTED" == "1" ]]; then
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
      echo "WARN port_still_bound_after_cleanup port=$PORT"
    fi
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  IS_EXTERNAL=1
  echo "Using EXTERNAL_BASE=$BASE_URL in read-only GET-only mode (no preview started)"
else
  IS_EXTERNAL=0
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
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/reputation" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$COUNTS_FILE" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.request
from html.parser import HTMLParser

BASE = sys.argv[1].rstrip("/")
COUNTS_FILE = sys.argv[2]

pass_count = 0
fail_count = 0

STYLE_PRETTY_RE = re.compile(r"text-wrap\s*:\s*pretty", re.IGNORECASE)


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


def fetch(path, headers=None):
    try:
        req = urllib.request.Request(BASE + path, method="GET", headers=headers or {})
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


class OverviewParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.pretty_elems = []
        self.tooltip_scripts = 0
        self.faction_links = []

    def handle_starttag(self, tag, attrs):
        am = dict(attrs)
        if "data-rep-overview-pretty" in am:
            self.pretty_elems.append((tag, am.get("data-rep-overview-pretty", ""), am.get("style", "")))
        if tag == "script" and am.get("src") == "/embed/tooltips.js":
            self.tooltip_scripts += 1
        if tag == "a":
            href = am.get("href", "")
            if re.fullmatch(r"/factions/\d+", href):
                self.faction_links.append(href)


c_rep, html_rep = fetch("/reputation")
report(c_rep == 200, "reputation_http_200", f"status={c_rep}")

first_faction_href = None
if c_rep == 200:
    p = OverviewParser()
    p.feed(html_rep)

    report(
        len(p.pretty_elems) >= 1,
        "reputation_pretty_marker_present",
        f"count={len(p.pretty_elems)}",
    )

    style_ok = len(p.pretty_elems) >= 1 and all(
        STYLE_PRETTY_RE.search(style.replace("  ", " ")) for _, _, style in p.pretty_elems
    )
    report(
        style_ok,
        "reputation_pretty_inline_style",
        f"elems={p.pretty_elems}",
    )

    report(
        p.tooltip_scripts == 0,
        "reputation_overview_tooltip_scripts_zero",
        f"count={p.tooltip_scripts}",
    )

    report(
        len(p.faction_links) >= 1,
        "reputation_overview_has_faction_links",
        f"count={len(p.faction_links)} first={p.faction_links[0] if p.faction_links else None}",
    )
    if p.faction_links:
        first_faction_href = p.faction_links[0]

c_hx, html_hx = fetch("/reputation", headers={"HX-Request": "true"})
report(c_hx == 200, "reputation_hx_http_200", f"status={c_hx}")
if c_hx == 200:
    p_hx = OverviewParser()
    p_hx.feed(html_hx)
    report(
        p_hx.tooltip_scripts == 0,
        "reputation_hx_tooltip_scripts_zero",
        f"count={p_hx.tooltip_scripts}",
    )

c_f72, _ = fetch("/factions/72")
report(c_f72 == 200, "faction_72_http_200", f"status={c_f72}")
if first_faction_href:
    c_f1, _ = fetch(first_faction_href)
    report(c_f1 == 200, "first_overview_faction_http_200", f"href={first_faction_href} status={c_f1}")

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$COUNTS_FILE" "$IS_EXTERNAL" <<'PY'
import json
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
COUNTS_FILE = sys.argv[2]
IS_EXTERNAL = sys.argv[3] == "1"

with open(COUNTS_FILE, "r", encoding="utf-8") as fh:
    counts = json.load(fh)

pass_count = counts["pass_count"]
fail_count = counts["fail_count"]


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


with sync_playwright() as p:
    browser = p.chromium.launch(
        executable_path="/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome",
        headless=True,
    )
    try:
        cand_main_text = None
        for vp_name, vp in (("desktop_1440x900", {"width": 1440, "height": 900}), ("mobile_390x844", {"width": 390, "height": 844})):
            page = browser.new_page(viewport=vp)
            page_errors = []
            page.on("pageerror", lambda err: page_errors.append(str(err)))
            resp = page.goto(f"{BASE}/reputation", wait_until="networkidle", timeout=30000)
            status = resp.status if resp else 0
            report(status == 200, f"pw_{vp_name}_http_200", f"status={status}")
            report(len(page_errors) == 0, f"pw_{vp_name}_zero_pageerrors", f"errors={page_errors}")

            dims = page.evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
            report(
                dims["sw"] <= dims["iw"] + 1,
                f"pw_{vp_name}_no_overflow",
                f"scrollWidth={dims['sw']} innerWidth={dims['iw']}",
            )

            styles = page.evaluate("""() => {
                const els = Array.from(document.querySelectorAll('[data-rep-overview-pretty]'));
                return els.map(el => {
                    const cs = getComputedStyle(el);
                    return {
                        textWrapStyle: cs.textWrapStyle || '',
                        textWrapProp: cs.getPropertyValue('text-wrap') || ''
                    };
                });
            }""")
            computed_ok = len(styles) >= 1 and all(
                s["textWrapStyle"] == "pretty" or "pretty" in s["textWrapProp"]
                for s in styles
            )
            observed = styles[0]["textWrapStyle"] or styles[0]["textWrapProp"] if styles else "none"
            report(
                computed_ok,
                f"pw_{vp_name}_computed_text_wrap_pretty",
                f"count={len(styles)} computed_text_wrap={observed}",
            )

            if vp_name == "desktop_1440x900":
                cand_main_text = page.evaluate("""() => {
                    const m = document.querySelector('main');
                    return m ? m.innerText.replace(/\\s+/g, ' ').trim() : '';
                }""")
            page.close()

        if not IS_EXTERNAL:
            prod_page = browser.new_page(viewport={"width": 1440, "height": 900})
            prod_resp = prod_page.goto("http://127.0.0.1:8123/reputation", wait_until="networkidle", timeout=30000)
            prod_status = prod_resp.status if prod_resp else 0
            prod_main_text = prod_page.evaluate("""() => {
                const m = document.querySelector('main');
                return m ? m.innerText.replace(/\\s+/g, ' ').trim() : '';
            }""")
            prod_page.close()
            same_text = (prod_status == 200 and bool(cand_main_text) and cand_main_text == prod_main_text)
            report(
                same_text,
                "pw_main_text_equal_prod",
                f"prod_status={prod_status} cand_len={len(cand_main_text or '')} prod_len={len(prod_main_text)}",
            )
    finally:
        browser.close()

print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}")
sys.exit(0 if fail_count == 0 else 1)
PY
