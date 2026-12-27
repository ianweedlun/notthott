#!/usr/bin/env bash
# verify_dungeon_loot_tooltips.sh — Verify full record-link data-notthott coverage on dungeon detail pages.
#
# Env:
#   PORT          loopback preview port (default 19013; any free loopback port in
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
# checks dungeons 36, 109, 129 HTML (<main> outside <details>) + link-list preservation vs prod
# + SQL provenance on 10 distinct (kind, id) pairs + /embed/tooltips.js HTTP 200, runs
# Playwright real hover/Escape on a loot item link and a boss NPC link + 390x844 overflow checks,
# trap-kills its preview PID and verifies the port is free.
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19013}"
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

TMP_WORK="$(mktemp -d /tmp/verify-dungeon-loot-tooltips.XXXXXX)"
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

python3 - "$BASE_URL" "$DSN_RO" "$COUNTS_FILE" "$SELF_STARTED" <<'PY'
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
SELF_STARTED = sys.argv[4] == "1"

RECORD_HREF_RE = re.compile(r"^/(items|spells|quests|npcs|objects)/([0-9]+)$")
ATTR_VAL_RE = re.compile(r"^(item|spell|quest|npc|object):[0-9]+$")
VOID_TAGS = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"}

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
        req = urllib.request.Request(base + path, method="GET")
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


def expected_attr(href):
    m = RECORD_HREF_RE.fullmatch(href)
    if not m:
        return None
    kind = m.group(1).rstrip("s")
    return f"{kind}:{m.group(2)}"


class MainDetailsParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.main_depth = 0
        self.details_depth = 0
        self.in_a = False
        self.cur_a_href = ""
        self.cur_a_dn = None
        self.cur_a_in_main_no_details = False
        self.cur_a_text = []
        self.main_links = []      # (href, text_norm, data_notthott) at <details> depth 0 inside <main>
        self.all_notthott = []    # (href, data_notthott) anywhere on page
        self.tooltip_scripts = 0

    def handle_starttag(self, tag, attrs):
        attr_map = dict(attrs)
        is_void = tag in VOID_TAGS
        if tag == "main":
            self.main_depth += 1
        elif tag == "details":
            self.details_depth += 1
        elif tag == "script" and attr_map.get("src") == "/embed/tooltips.js":
            self.tooltip_scripts += 1
        elif tag == "a":
            href = attr_map.get("href", "")
            dn = attr_map.get("data-notthott")
            if dn is not None:
                self.all_notthott.append((href, dn))
            self.in_a = True
            self.cur_a_href = href
            self.cur_a_dn = dn
            self.cur_a_in_main_no_details = (self.main_depth > 0 and self.details_depth == 0)
            self.cur_a_text = []
        if is_void and tag == "main" and self.main_depth > 0:
            self.main_depth -= 1

    def handle_data(self, data):
        if self.in_a:
            self.cur_a_text.append(data)

    def handle_endtag(self, tag):
        if tag == "a" and self.in_a:
            if self.cur_a_in_main_no_details:
                txt = " ".join("".join(self.cur_a_text).split())
                self.main_links.append((self.cur_a_href, txt, self.cur_a_dn))
            self.in_a = False
        elif tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        elif tag == "main" and self.main_depth > 0:
            self.main_depth -= 1


# 1. Check /embed/tooltips.js
code_js, body_js = fetch(BASE, "/embed/tooltips.js")
report(
    code_js == 200 and len(body_js) > 1000 and "data-notthott" in body_js,
    "embed_tooltips_js",
    f"status={code_js} len={len(body_js)}",
)

sql_candidates = []  # ordered distinct (kind, id) from 36 and 129

# 2. Check 3 dungeon detail pages: 36, 109, 129
for did in (36, 109, 129):
    c_html, html = fetch(BASE, f"/dungeons/{did}")
    if c_html != 200:
        report(False, f"dungeon_{did}_fetch", f"html={c_html}")
        continue

    p = MainDetailsParser()
    p.feed(html)

    supported = []
    misses = []
    for href, txt, dn in p.main_links:
        exp = expected_attr(href)
        if exp is not None:
            supported.append((href, txt, dn, exp))
            if dn != exp:
                misses.append((href, txt, dn, exp))
            elif did in (36, 129):
                k, eid = exp.split(":", 1)
                pair = (k, eid)
                if pair not in sql_candidates:
                    sql_candidates.append(pair)

    report(
        len(misses) == 0,
        f"dungeon_{did}_main_record_links_covered",
        f"supported={len(supported)} misses={len(misses)} samples={misses[:5]}",
    )

    if did == 36:
        covered_d36 = sum(1 for _, _, dn, exp in supported if dn == exp)
        report(
            covered_d36 >= 40,
            "dungeon_36_covered_links_min_40",
            f"covered_links_d36={covered_d36}",
        )

    mismatches = []
    for href, dn in p.all_notthott:
        exp = expected_attr(href)
        if not ATTR_VAL_RE.fullmatch(dn) or exp is None or dn != exp:
            mismatches.append((href, dn, exp))
    report(
        len(mismatches) == 0,
        f"dungeon_{did}_href_kind_mismatches",
        f"total_attrs={len(p.all_notthott)} href_kind_mismatches={len(mismatches)} samples={mismatches[:5]}",
    )

    report(
        p.tooltip_scripts == 1,
        f"dungeon_{did}_tooltip_script_once",
        f"script_tag_count={p.tooltip_scripts}",
    )

    if SELF_STARTED:
        c_prod, html_prod = fetch("http://127.0.0.1:8123", f"/dungeons/{did}")
        if c_prod != 200:
            report(False, f"dungeon_{did}_link_list_equal_prod", f"prod_status={c_prod}")
        else:
            pp = MainDetailsParser()
            pp.feed(html_prod)
            cand_pairs = [(h, t) for h, t, _ in p.main_links]
            prod_pairs = [(h, t) for h, t, _ in pp.main_links]
            report(
                cand_pairs == prod_pairs,
                f"dungeon_{did}_link_list_equal_prod",
                f"cand={len(cand_pairs)} prod={len(prod_pairs)}",
            )

# 3. SQL cross-check on 10 distinct (kind, id) pairs from /dungeons/36 and /dungeons/129
sample_10 = sql_candidates[:10]
if len(sample_10) < 10:
    report(False, "sql_provenance_10_pairs", f"only_found={len(sample_10)} pairs={sample_10}")
else:
    bad_sql = []
    for k, eid in sample_10:
        cnt = sql_scalar(
            f"SELECT count(*) FROM public.v_field_provenance WHERE kind='{k}' AND entity_id='{eid}'"
        )
        if int(cnt or "0") < 1:
            bad_sql.append((k, eid, cnt))
    report(
        len(bad_sql) == 0,
        "sql_provenance_10_pairs",
        f"checked={len(sample_10)} bad={bad_sql}",
    )

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

# 4. Playwright real hover on loot item link & boss NPC link + Escape + 390x844 overflow check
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


TIP_SELECTOR = "#notthott-tip"

with sync_playwright() as p:
    browser = p.chromium.launch(
        executable_path="/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome",
        headless=True,
    )
    try:
        page = browser.new_page(viewport={"width": 1440, "height": 900})
        page_errors = []
        tooltip_responses = []
        page.on("pageerror", lambda err: page_errors.append(str(err)))
        page.on(
            "response",
            lambda res: tooltip_responses.append((res.url, res.status))
            if "/api/v1/" in res.url
            else None,
        )
        page.goto(f"{BASE}/dungeons/36", wait_until="networkidle", timeout=30000)

        dims_desk = page.evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
        report(
            dims_desk["sw"] <= dims_desk["iw"] + 1,
            "pw_desktop_1440x900_no_overflow",
            f"scrollWidth={dims_desk['sw']} innerWidth={dims_desk['iw']}",
        )

        # Find first visible main a[data-notthott^="item:"] outside <details>
        item_idx = page.evaluate("""() => {
            const links = Array.from(document.querySelectorAll('main a[data-notthott^="item:"]'));
            return links.findIndex(el => el.closest('details') === null && el.offsetParent !== null);
        }""")

        item_hover_ok = False
        if item_idx is not None and item_idx >= 0:
            item_link = page.locator('main a[data-notthott^="item:"]').nth(item_idx)
            item_text = item_link.inner_text().strip()
            item_attr = item_link.get_attribute("data-notthott") or ""
            resp_before = len(tooltip_responses)
            item_link.scroll_into_view_if_needed()
            item_link.hover()
            tip = page.locator(TIP_SELECTOR)
            try:
                tip.wait_for(state="visible", timeout=3000)
                tip_text = " ".join(tip.inner_text().split())
                new_resps = tooltip_responses[resp_before:]
                json_200 = any(st == 200 for _, st in new_resps)
                item_hover_ok = (
                    len(tip_text) >= 4
                    and "not_available" not in tip_text.lower()
                    and "404" not in tip_text
                    and json_200
                )
                report(
                    item_hover_ok,
                    "pw_item_hover_ok",
                    f"attr={item_attr} anchor={item_text!r} json_200={json_200} snippet={tip_text[:100]!r}",
                )
            except Exception as exc:
                report(False, "pw_item_hover_ok", f"attr={item_attr} err={exc}")

            page.keyboard.press("Escape")
            try:
                tip.wait_for(state="hidden", timeout=2000)
                report(True, "pw_escape_hides_item_tooltip", f"selector={TIP_SELECTOR}")
            except Exception as exc:
                report(False, "pw_escape_hides_item_tooltip", f"err={exc}")
        else:
            report(False, "pw_item_hover_ok", "no visible main a[data-notthott^='item:'] outside <details> found")
            report(False, "pw_escape_hides_item_tooltip", "skipped_no_item_link")

        # Regression: hover one boss NPC link
        boss_idx = page.evaluate("""() => {
            const links = Array.from(document.querySelectorAll('main a[data-notthott^="npc:"]'));
            return links.findIndex(el => el.closest('details') === null && el.offsetParent !== null);
        }""")
        boss_hover_ok = False
        if boss_idx is not None and boss_idx >= 0:
            boss_link = page.locator('main a[data-notthott^="npc:"]').nth(boss_idx)
            boss_text = boss_link.inner_text().strip()
            boss_attr = boss_link.get_attribute("data-notthott") or ""
            resp_before = len(tooltip_responses)
            boss_link.scroll_into_view_if_needed()
            boss_link.hover()
            tip = page.locator(TIP_SELECTOR)
            try:
                tip.wait_for(state="visible", timeout=3000)
                tip_text = " ".join(tip.inner_text().split())
                new_resps = tooltip_responses[resp_before:]
                json_200 = any(st == 200 for _, st in new_resps)
                boss_hover_ok = (
                    len(tip_text) >= 4
                    and "not_available" not in tip_text.lower()
                    and "404" not in tip_text
                    and json_200
                )
                report(
                    boss_hover_ok,
                    "pw_boss_hover_ok",
                    f"attr={boss_attr} anchor={boss_text!r} json_200={json_200} snippet={tip_text[:100]!r}",
                )
            except Exception as exc:
                report(False, "pw_boss_hover_ok", f"attr={boss_attr} err={exc}")
        else:
            report(False, "pw_boss_hover_ok", "no visible main a[data-notthott^='npc:'] found")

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
