#!/usr/bin/env bash
# verify_dungeon_boss_tooltips.sh — Verify dungeon boss NPC links carry data-notthott + /embed/tooltips.js.
#
# Env:
#   PORT          loopback preview port (default 18905; any free loopback port in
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
# checks dungeons 36, 129, 109, 209 HTML + API + SQL NPC provenance, verifies
# /embed/tooltips.js HTTP 200, runs Playwright real hover/focus/Escape + 390x844
# overflow checks, trap-kills its preview PID and verifies the port is free.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18905}"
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

TMP_WORK="$(mktemp -d /tmp/verify-dungeon-boss-tooltips.XXXXXX)"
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
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/dungeons/36" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$DSN_RO" "$COUNTS_FILE" <<'PY'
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
COUNTS_FILE = sys.argv[3]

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


def sql_scalar(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=60,
    )
    if r.returncode != 0:
        raise RuntimeError(f"psql failed: {r.stderr[:400]}")
    return r.stdout.strip()


class DungeonHTMLParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_encounters = False
        self.encounters_depth = 0
        self.in_details = 0
        self.enc_npc_links = []      # (href, data_notthott) inside encounters section outside <details>
        self.all_notthott_links = [] # (href, data_notthott) anywhere on page
        self.tooltip_scripts = 0
        self.has_encounters_heading = False

    def handle_starttag(self, tag, attrs):
        attr_map = dict(attrs)
        if tag == "section" and attr_map.get("aria-labelledby") == "encounters-heading":
            self.in_encounters = True
            self.encounters_depth = 1
        elif self.in_encounters:
            if tag not in ("br", "hr", "img", "input", "meta", "link"):
                self.encounters_depth += 1

        if tag == "details":
            self.in_details += 1
        if tag == "h2" and attr_map.get("id") == "encounters-heading":
            self.has_encounters_heading = True
        if tag == "script" and attr_map.get("src") == "/embed/tooltips.js":
            self.tooltip_scripts += 1
        if tag == "a":
            href = attr_map.get("href", "")
            dn = attr_map.get("data-notthott")
            if dn is not None:
                self.all_notthott_links.append((href, dn))
            if self.in_encounters and self.in_details == 0 and re.fullmatch(r"/npcs/\d+", href):
                self.enc_npc_links.append((href, dn))

    def handle_endtag(self, tag):
        if tag == "details" and self.in_details > 0:
            self.in_details -= 1
        if self.in_encounters:
            if tag not in ("br", "hr", "img", "input", "meta", "link"):
                self.encounters_depth -= 1
                if self.encounters_depth <= 0:
                    self.in_encounters = False


# 1. Check /embed/tooltips.js
code_js, body_js = fetch("/embed/tooltips.js")
report(
    code_js == 200 and len(body_js) > 1000 and "data-notthott" in body_js,
    "embed_tooltips_js",
    f"status={code_js} len={len(body_js)}",
)

# 2. Check 4 dungeons: 36, 129, 109, 209
for did in (36, 129, 109, 209):
    c_html, html = fetch(f"/dungeons/{did}")
    c_api, raw_api = fetch(f"/api/v1/dungeons/{did}")
    if c_html != 200 or c_api != 200:
        report(False, f"dungeon_{did}_fetch", f"html={c_html} api={c_api}")
        continue

    api = json.loads(raw_api)
    enc_list = (api.get("fields") or {}).get("encounters") or []
    b_api = set()
    for item in enc_list:
        boss = item.get("boss_npc") if isinstance(item, dict) else None
        if isinstance(boss, dict) and boss.get("id") is not None:
            b_api.add(str(boss["id"]))

    # Cross-check SQL provenance for each NPC ID in B_api
    sql_ok = True
    bad_ids = []
    for nid in sorted(b_api):
        cnt = sql_scalar(
            f"SELECT count(*) FROM public.v_field_provenance WHERE kind='npc' AND entity_id='{nid}' AND property='name'"
        )
        if cnt != "1":
            sql_ok = False
            bad_ids.append((nid, cnt))
    report(sql_ok, f"dungeon_{did}_sql_npc_oracle", f"checked={len(b_api)} bad={bad_ids}")

    p = DungeonHTMLParser()
    p.feed(html)

    expected_specs = {f"npc:{nid}" for nid in b_api}
    actual_specs = {dn for _, dn in p.enc_npc_links if dn is not None}
    missing_attrs = [href for href, dn in p.enc_npc_links if dn is None]
    report(
        actual_specs == expected_specs and len(missing_attrs) == 0,
        f"dungeon_{did}_encounters_data_notthott",
        f"expected={len(expected_specs)} actual={len(actual_specs)} missing_attrs={len(missing_attrs)}",
    )

    malformed = [
        (href, dn) for href, dn in p.all_notthott_links
        if not re.fullmatch(r"npc:\d+", dn) or href != f"/npcs/{dn.split(':', 1)[1]}"
    ]
    report(
        len(malformed) == 0,
        f"dungeon_{did}_notthott_href_match",
        f"total={len(p.all_notthott_links)} malformed={malformed[:3]}",
    )

    report(
        p.has_encounters_heading and "derived_name_match" in html,
        f"dungeon_{did}_heading_and_disclaimer",
        f"heading={p.has_encounters_heading}",
    )

    report(
        p.tooltip_scripts == 1,
        f"dungeon_{did}_tooltip_script_once",
        f"count={p.tooltip_scripts}",
    )

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

# 3. Playwright real hover, focus, Escape, and 390x844 overflow check
TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$COUNTS_FILE" <<'PY'
import json
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
COUNTS_FILE = sys.argv[2]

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


TIP_SELECTOR = "#notthott-tip.notthott-tip[role='tooltip']"

with sync_playwright() as p:
    browser = p.chromium.launch(
        executable_path="/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome",
        headless=True,
    )
    try:
        page = browser.new_page(viewport={"width": 1440, "height": 900})
        page_errors = []
        page.on("pageerror", lambda err: page_errors.append(str(err)))
        page.goto(f"{BASE}/dungeons/36", wait_until="networkidle", timeout=30000)

        links = page.locator('section[aria-labelledby="encounters-heading"] a[data-notthott^="npc:"]')
        link_count = links.count()
        report(link_count >= 2, "pw_dungeon36_notthott_links_present", f"count={link_count}")

        if link_count >= 2:
            first = links.nth(0)
            boss_text = first.inner_text().strip()
            first.hover()
            tip = page.locator(TIP_SELECTOR)
            try:
                tip.wait_for(state="visible", timeout=3000)
                tip_text = " ".join(tip.inner_text().split())
                hover_ok = (
                    len(tip_text) >= 4
                    and "not_available" not in tip_text.lower()
                    and "404" not in tip_text
                )
                report(
                    hover_ok,
                    "pw_hover_tooltip_visible",
                    f"selector={TIP_SELECTOR} anchor={boss_text} snippet={tip_text[:100]!r}",
                )
            except Exception as exc:
                report(False, "pw_hover_tooltip_visible", f"selector={TIP_SELECTOR} err={exc}")

            page.keyboard.press("Escape")
            try:
                tip.wait_for(state="hidden", timeout=2000)
                report(True, "pw_escape_hides_tooltip", f"selector={TIP_SELECTOR}")
            except Exception as exc:
                report(False, "pw_escape_hides_tooltip", f"err={exc}")

            second = links.nth(1)
            boss2_text = second.inner_text().strip()
            second.focus()
            try:
                tip.wait_for(state="visible", timeout=3000)
                tip2_text = " ".join(tip.inner_text().split())
                focus_ok = (
                    len(tip2_text) >= 4
                    and "not_available" not in tip2_text.lower()
                    and "404" not in tip2_text
                )
                report(
                    focus_ok,
                    "pw_focus_tooltip_visible",
                    f"selector={TIP_SELECTOR} anchor={boss2_text} snippet={tip2_text[:100]!r}",
                )
            except Exception as exc:
                report(False, "pw_focus_tooltip_visible", f"err={exc}")
        else:
            report(False, "pw_hover_tooltip_visible", "no a[data-notthott^='npc:'] found")
            report(False, "pw_escape_hides_tooltip", "skipped_no_link")
            report(False, "pw_focus_tooltip_visible", "skipped_no_link")

        report(len(page_errors) == 0, "pw_zero_pageerrors", f"errors={page_errors}")

        # 390x844 mobile horizontal overflow check
        mob = browser.new_page(viewport={"width": 390, "height": 844})
        mob.goto(f"{BASE}/dungeons/36", wait_until="networkidle", timeout=30000)
        dims = mob.evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
        report(
            dims["sw"] <= dims["iw"] + 1,
            "pw_mobile_390x844_no_overflow",
            f"scrollWidth={dims['sw']} innerWidth={dims['iw']}",
        )
        mob.close()
        page.close()
    finally:
        browser.close()

print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}")
sys.exit(0 if fail_count == 0 else 1)
PY
