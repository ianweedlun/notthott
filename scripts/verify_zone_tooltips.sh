#!/usr/bin/env bash
# verify_zone_tooltips.sh — Verify /zones/{id} record links carry data-notthott + /embed/tooltips.js.
#
# Env:
#   PORT          loopback preview port (default 19007; any free loopback port in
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
# checks /zones/12 and /zones/40 HTML + /embed/tooltips.js HTTP 200 + SQL provenance
# cross-check on 5 sampled IDs, runs Playwright real hover/Escape + 1440x900 & 390x844
# overflow checks, trap-kills its preview PID and confirms the port is free.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19007}"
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

TMP_WORK="$(mktemp -d /tmp/verify-zone-tooltips.XXXXXX)"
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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/zones/12" 2>/dev/null || true)"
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

SUPPORTED_RE = re.compile(r"^/(npcs|quests|objects|spells|items)/(\d+)$")
KIND_MAP = {
    "npcs": "npc",
    "quests": "quest",
    "objects": "object",
    "spells": "spell",
    "items": "item",
}
VALID_ATTR_RE = re.compile(r"^(item|spell|quest|npc|object):[0-9]+$")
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


class ZoneHTMLParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_main = False
        self.main_depth = 0
        self.details_depth = 0
        self.main_supported_links = []  # (href, data_notthott, expected, details_depth)
        self.all_notthott_links = []    # (href, data_notthott)
        self.tooltip_scripts = 0

    def handle_starttag(self, tag, attrs):
        am = dict(attrs)
        if tag == "main" and not self.in_main:
            self.in_main = True
            self.main_depth = 1
        elif self.in_main and tag not in VOID_TAGS:
            self.main_depth += 1

        if tag == "details":
            self.details_depth += 1

        if tag == "script" and am.get("src") == "/embed/tooltips.js":
            self.tooltip_scripts += 1

        if tag == "a":
            href = am.get("href", "")
            dn = am.get("data-notthott")
            if dn is not None:
                self.all_notthott_links.append((href, dn))
            if self.in_main:
                m = SUPPORTED_RE.match(href)
                if m:
                    expected = f"{KIND_MAP[m.group(1)]}:{m.group(2)}"
                    self.main_supported_links.append((href, dn, expected, self.details_depth))

    def handle_endtag(self, tag):
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        if self.in_main and tag not in VOID_TAGS:
            self.main_depth -= 1
            if self.main_depth <= 0:
                self.in_main = False


# 1. Check /embed/tooltips.js
code_js, body_js = fetch("/embed/tooltips.js")
report(
    code_js == 200 and len(body_js) > 1000 and "data-notthott" in body_js,
    "embed_tooltips_js",
    f"status={code_js} len={len(body_js)}",
)

sampled_specs = []
seen_specs = set()

# 2. Check /zones/12 and /zones/40
for zid in (12, 40):
    c_html, html = fetch(f"/zones/{zid}")
    if c_html != 200:
        report(False, f"zone_{zid}_fetch", f"html={c_html}")
        continue
    report(True, f"zone_{zid}_fetch", "status=200")

    p = ZoneHTMLParser()
    p.feed(html)

    expected_set = {exp for _, _, exp, _ in p.main_supported_links}
    actual_set = {dn for _, dn, _, _ in p.main_supported_links if dn is not None}
    missing = [href for href, dn, _, _ in p.main_supported_links if dn is None]
    mismatched = [(href, dn, exp) for href, dn, exp, _ in p.main_supported_links if dn != exp]

    report(
        len(p.main_supported_links) > 0 and actual_set == expected_set and len(missing) == 0 and len(mismatched) == 0,
        f"zone_{zid}_main_links_data_notthott",
        f"supported={len(p.main_supported_links)} expected_set={len(expected_set)} actual_set={len(actual_set)} missing={len(missing)} mismatched={mismatched[:3]}",
    )

    invalid_attrs = [
        (href, dn) for href, dn in p.all_notthott_links
        if not VALID_ATTR_RE.match(dn or "")
    ]
    report(
        len(invalid_attrs) == 0,
        f"zone_{zid}_valid_notthott_kinds_only",
        f"total={len(p.all_notthott_links)} invalid={invalid_attrs[:3]}",
    )

    report(
        p.tooltip_scripts == 1,
        f"zone_{zid}_tooltip_script_once",
        f"count={p.tooltip_scripts}",
    )

    for _, dn, _, _ in p.main_supported_links:
        if dn and dn not in seen_specs and VALID_ATTR_RE.match(dn):
            seen_specs.add(dn)
            sampled_specs.append(dn)

# 3. Cross-check 5 distinct sampled IDs against SQL public.v_field_provenance
sample5 = sampled_specs[:5]
sql_ok = len(sample5) == 5
bad_sql = []
for spec in sample5:
    kind, eid = spec.split(":", 1)
    try:
        cnt = int(sql_scalar(
            f"SELECT count(*) FROM public.v_field_provenance WHERE kind='{kind}' AND entity_id='{eid}'"
        ))
        if cnt < 1:
            sql_ok = False
            bad_sql.append((spec, cnt))
    except Exception as exc:
        sql_ok = False
        bad_sql.append((spec, str(exc)))
report(
    sql_ok,
    "sql_provenance_sample_5",
    f"sampled={sample5} bad={bad_sql}",
)

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

# 4. Playwright real hover, Escape, and 1440x900 + 390x844 overflow checks on /zones/12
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
        tooltip_js_statuses = []
        page.on("pageerror", lambda err: page_errors.append(str(err)))
        page.on(
            "response",
            lambda resp: tooltip_js_statuses.append(resp.status)
            if "/embed/tooltips.js" in resp.url
            else None,
        )
        page.goto(f"{BASE}/zones/12", wait_until="networkidle", timeout=30000)

        report(
            len(tooltip_js_statuses) >= 1 and all(s == 200 for s in tooltip_js_statuses),
            "pw_tooltips_js_response_200",
            f"statuses={tooltip_js_statuses}",
        )

        dims_desk = page.evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
        report(
            dims_desk["sw"] <= dims_desk["iw"] + 1,
            "pw_desktop_1440x900_no_overflow",
            f"scrollWidth={dims_desk['sw']} innerWidth={dims_desk['iw']}",
        )

        links = page.locator("main a[data-notthott]")
        link_count = links.count()
        report(link_count >= 100, "pw_zone12_min_100_notthott_links", f"count={link_count}")

        if link_count > 0:
            hover_links = page.locator('main section[aria-label="Quests in this zone"] a[data-notthott]')
            first = hover_links.nth(0) if hover_links.count() > 0 else links.nth(0)
            anchor_text = (first.text_content() or first.get_attribute("aria-label") or "").strip()
            first.scroll_into_view_if_needed()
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
                    f"selector={TIP_SELECTOR} anchor={anchor_text} snippet={tip_text[:100]!r}",
                )
            except Exception as exc:
                report(False, "pw_hover_tooltip_visible", f"selector={TIP_SELECTOR} err={exc}")

            page.keyboard.press("Escape")
            try:
                tip.wait_for(state="hidden", timeout=2000)
                report(True, "pw_escape_hides_tooltip", f"selector={TIP_SELECTOR}")
            except Exception as exc:
                report(False, "pw_escape_hides_tooltip", f"err={exc}")
        else:
            report(False, "pw_hover_tooltip_visible", "no main a[data-notthott] found")
            report(False, "pw_escape_hides_tooltip", "skipped_no_link")

        report(len(page_errors) == 0, "pw_zero_pageerrors", f"errors={page_errors}")

        # 390x844 mobile horizontal overflow check
        mob = browser.new_page(viewport={"width": 390, "height": 844})
        mob.goto(f"{BASE}/zones/12", wait_until="networkidle", timeout=30000)
        dims_mob = mob.evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
        report(
            dims_mob["sw"] <= dims_mob["iw"] + 1,
            "pw_mobile_390x844_no_overflow",
            f"scrollWidth={dims_mob['sw']} innerWidth={dims_mob['iw']}",
        )
        mob.close()
        page.close()
    finally:
        browser.close()

print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}")
sys.exit(0 if fail_count == 0 else 1)
PY
