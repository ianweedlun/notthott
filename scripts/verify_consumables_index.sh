#!/usr/bin/env bash
# verify_consumables_index.sh — Verify the /consumables index over served items (item class 0).
#
# Env:
#   PORT          loopback preview port (default 19035; any free loopback port in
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
# and checks the /consumables index:
#   - HTTP 200; rendered total equals SQL count of class-0 items
#     (public.statements kind='item_detail' property='class_id' value '0', source
#     client:Item.ClassID, joined to entities.kind='item');
#   - page 1 <= 50 rows; every /items/<id> link carries data-notthott="item:<id>";
#     every rendered /icons/<id>.png GET 200; exactly one tooltips.js script;
#     0 <th> with "_" outside <details>; JS-off pagination; page=2 returns different rows;
#     page=999 is the honest out-of-range state (mirrors /items?page=999: HTTP 404 with
#     "Out of range", 0 item rows); page=abc/0/-1 and bad filter params -> HTTP 400
#     (mirrors /items);
#   - accuracy: 10 sampled rendered IDs exist in SQL as class 0; a full pagination sweep
#     collects every page and asserts 0 class-0 items are missing from the pages;
#   - Playwright at 1440x900 + 390x844: 0 pageerrors, no horizontal overflow, hover on the
#     first a[data-notthott^="item:"] shows #notthott-tip with a 200 /api/v1/items fetch,
#     Escape hides it; screenshots written to a mktemp dir, printed, and deleted.
# Trap-kills its preview PID and confirms the port is free. Inline python only
# (PYTHONDONTWRITEBYTECODE=1, no .py files created). Prints PASS|FAIL lines then
# SUMMARY pass_count=N fail_count=M; exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19035}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-consumables-index.XXXXXX)"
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

  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT_NUM}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s --max-time 20 -o /dev/null -w '%{http_code}' "$BASE_URL/consumables" 2>/dev/null || true)"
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
python3 - "$BASE_URL" "$DSN_RO" "$COUNTS_FILE" <<'PY' || PY_RC=$?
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

VOID_TAGS = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr"}

# The class source the consumables store uses: client Item.ClassID statements
# (kind='item_detail', property='class_id', value 0 = Consumable) joined to the
# served item entities. No duplicate class_id statements exist in the store.
CLASS_COUNT_SQL = (
    "SELECT count(*) FROM public.statements s "
    "JOIN public.entities e ON e.kind = 'item' AND e.id = s.entity_id "
    "WHERE s.kind = 'item_detail' AND s.property = 'class_id' "
    "AND (s.value_json #>> '{}') = '0'"
)
CLASS_VIEW_COUNT_SQL = (
    "SELECT count(*) FROM public.v_field_provenance v "
    "JOIN public.entities e ON e.kind = 'item' AND e.id = v.entity_id "
    "WHERE v.kind = 'item_detail' AND v.property = 'class_id' "
    "AND (v.value_json #>> '{}') = '0'"
)


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


def fetch(path, timeout=30):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, r.read().decode("utf-8", errors="replace")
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


class ConsumablesParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.in_main = False
        self.main_depth = 0
        self.details_depth = 0
        self.main_item_links = []      # (href, data-notthott) inside <main>
        self.all_item_links = []       # (href, data-notthott) anywhere
        self.icons = []                # img src=/icons/<digits>.png
        self.tooltip_scripts = 0
        self.th_total = 0
        self.th_underscore_outside = []
        self._in_th = False
        self._th_text = []
        self._th_details_depth = 0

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
        if tag == "img":
            src = am.get("src", "")
            if re.match(r"^/icons/[0-9]+\.png$", src):
                self.icons.append(src)
        if tag == "th":
            self.th_total += 1
            self._in_th = True
            self._th_text = []
            self._th_details_depth = self.details_depth
        if tag == "a":
            href = am.get("href", "")
            dn = am.get("data-notthott")
            if href.startswith("/items/"):
                self.all_item_links.append((href, dn))
                if self.in_main:
                    self.main_item_links.append((href, dn))

    def handle_endtag(self, tag):
        if tag == "details" and self.details_depth > 0:
            self.details_depth -= 1
        if tag == "th" and self._in_th:
            text = "".join(self._th_text)
            if self._th_details_depth == 0 and "_" in text:
                self.th_underscore_outside.append(text.strip())
            self._in_th = False
        if self.in_main and tag not in VOID_TAGS:
            self.main_depth -= 1
            if self.main_depth <= 0:
                self.in_main = False

    def handle_data(self, data):
        if self._in_th:
            self._th_text.append(data)


def parse_page(html):
    p = ConsumablesParser()
    p.feed(html)
    return p


def main_html_of(html):
    m = re.search(r"<main[^>]*>(.*?)</main>", html, re.DOTALL)
    return m.group(1) if m else ""


def rendered_total(html):
    m = re.search(r"Showing\s*<strong>([^<]+)</strong>\s*of\s*<strong>([^<]+)</strong>\s*results", main_html_of(html))
    if not m:
        return None, None, None
    n = m.group(2).strip().replace(",", "")
    if not n.isdigit():
        return None, None, None
    return int(n), m.group(1).strip(), m.group(2).strip()


def item_ids(parser):
    out = []
    for href, _dn in parser.main_item_links:
        m = re.match(r"^/items/([0-9]+)$", href)
        if m:
            out.append(m.group(1))
    return out


# --- 1. /consumables page 1 -------------------------------------------------
code1, html1 = fetch("/consumables")
report(code1 == 200, "fetch_consumables_200", f"status={code1}")
p1 = parse_page(html1) if code1 == 200 else None
has_main = p1 is not None and "<main" in html1 and "</main>" in html1
report(has_main, "html_main_present", f"code={code1}")

sql_total = None
try:
    sql_total = int(sql_scalar(CLASS_COUNT_SQL))
    view_total = int(sql_scalar(CLASS_VIEW_COUNT_SQL))
    report(sql_total == view_total and sql_total > 0, "sql_class0_count_positive_and_view_agrees",
           f"statements={sql_total} view={view_total}")
except Exception as exc:
    report(False, "sql_class0_count_positive_and_view_agrees", f"err={exc}")
    sql_total = None

if has_main:
    total, rng, raw_total = rendered_total(html1)
    report(total is not None and sql_total is not None and total == sql_total,
           "total_matches_sql", f"rendered={raw_total} sql={sql_total} range={rng}")

    ids1 = item_ids(p1)
    report(0 < len(ids1) <= 50, "page1_rows_le_50", f"rows={len(ids1)}")

    mismatched = []
    for href, dn in p1.main_item_links:
        m = re.match(r"^/items/([0-9]+)$", href)
        if not m:
            mismatched.append((href, dn))
            continue
        expected = "item:" + m.group(1)
        if dn != expected:
            mismatched.append((href, dn, expected))
    report(len(p1.main_item_links) > 0 and len(mismatched) == 0, "item_links_data_notthott",
           f"links={len(p1.main_item_links)} mismatched={mismatched[:3]}")

    icon_urls = sorted(set(p1.icons))
    bad_icons = []
    for u in icon_urls:
        ic, _body = fetch(u)
        if ic != 200:
            bad_icons.append((u, ic))
    report(len(icon_urls) > 0 and len(bad_icons) == 0, "rendered_icons_200",
           f"checked={len(icon_urls)} bad={bad_icons[:3]}")

    report(p1.tooltip_scripts == 1, "tooltips_script_once", f"count={p1.tooltip_scripts}")

    report(len(p1.th_underscore_outside) == 0, "th_no_underscore_outside_details",
           f"th_total={p1.th_total} offenders={p1.th_underscore_outside[:3]}")
else:
    for nm in [
        "total_matches_sql",
        "page1_rows_le_50",
        "item_links_data_notthott",
        "rendered_icons_200",
        "tooltips_script_once",
        "th_no_underscore_outside_details",
    ]:
        report(False, nm, "skipped_no_consumables_page")

# --- 2. pagination ----------------------------------------------------------
code2, html2 = fetch("/consumables?page=2")
p2 = parse_page(html2) if code2 == 200 else None
ids2 = item_ids(p2) if p2 is not None else []
ids1_set = set(item_ids(p1)) if p1 is not None else set()
report(code2 == 200 and len(ids2) > 0 and set(ids2) != ids1_set and not (set(ids2) & ids1_set),
       "pagination_page2_different_rows",
       f"status={code2} page2_rows={len(ids2)} overlap={len(set(ids2) & ids1_set)}")

# /items?page=999 on prod returns HTTP 404 with the honest out-of-range page
# ("Out of range — requested page 999 is beyond the last page N"); /consumables
# mirrors that exact behavior instead of fabricating rows or claiming zero results.
code999, html999 = fetch("/consumables?page=999")
p999 = parse_page(html999) if code999 != 0 else None
report(code999 == 404 and p999 is not None and len(p999.all_item_links) == 0 and "Out of range" in html999,
       "out_of_range_page_999_honest",
       f"status={code999} item_links={len(p999.all_item_links) if p999 is not None else 'n/a'} "
       f"out_of_range={'Out of range' in html999}")

# Invalid params mirror /items' 400-on-invalid behavior (measured on prod:
# /items?page=abc, page=0, page=-1, page_size=abc, quality=abc all return 400).
bad_pages = {}
for raw in ("abc", "0", "-1"):
    c, _b = fetch(f"/consumables?page={raw}")
    bad_pages[raw] = c
report(all(c == 400 for c in bad_pages.values()), "invalid_page_params_400",
       f"statuses={bad_pages}")

bad_filters = {}
for qs in ("page_size=0", "page_size=101", "page_size=abc", "quality=abc", "slot=abc", "level_min=abc", "level_min=-1", "level_max=abc"):
    c, _b = fetch("/consumables?" + qs)
    bad_filters[qs] = c
report(all(c == 400 for c in bad_filters.values()), "invalid_filter_params_400",
       f"statuses={bad_filters}")

# --- 3. accuracy + full pagination sweep ------------------------------------
if has_main and sql_total is not None:
    sample = item_ids(p1)[:10]
    bad_sample = []
    for eid in sample:
        q = (
            "SELECT count(*) FROM public.statements s "
            "JOIN public.entities e ON e.kind = 'item' AND e.id = s.entity_id "
            "WHERE s.kind = 'item_detail' AND s.property = 'class_id' "
            "AND (s.value_json #>> '{}') = '0' AND s.entity_id = '" + eid + "'"
        )
        try:
            n = int(sql_scalar(q))
        except Exception as exc:
            n = -1
            bad_sample.append((eid, str(exc)[:80]))
            continue
        if n < 1:
            bad_sample.append((eid, n))
    report(len(sample) == 10 and len(bad_sample) == 0, "sample_10_ids_class0_in_sql",
           f"sampled={sample} bad={bad_sample}")
else:
    report(False, "sample_10_ids_class0_in_sql", "skipped_no_consumables_page")

if has_main and sql_total is not None:
    page_size = 50
    last_page = max(1, (sql_total + page_size - 1) // page_size)
    collected = list(item_ids(p1))
    sweep_bad = []
    if last_page > 60:
        sweep_bad.append(f"last_page={last_page} exceeds sweep cap 60")
    else:
        for pg in range(2, last_page + 1):
            c, h = fetch(f"/consumables?page={pg}")
            if c != 200:
                sweep_bad.append((pg, c))
                continue
            pp = parse_page(h)
            collected.extend(item_ids(pp))
    uniq = set(collected)
    dups = len(collected) - len(uniq)
    not_on_pages = sql_total - len(uniq)
    report(len(sweep_bad) == 0 and dups == 0 and not_on_pages == 0,
           "full_sweep_all_class0_on_pages",
           f"pages={last_page} collected={len(collected)} unique={len(uniq)} dups={dups} "
           f"sql_total={sql_total} not_on_any_page={not_on_pages} bad_pages={sweep_bad[:3]}")
else:
    report(False, "full_sweep_all_class0_on_pages", "skipped_no_consumables_page")

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

if [[ "$PY_RC" != "0" ]]; then
  echo "FAIL python_probe_rc=$PY_RC"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 1
fi

# --- 4. Playwright: hover tooltip, overflow, pageerrors, screenshots ---------
PW_RC=0
TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$COUNTS_FILE" <<'PY' || PW_RC=$?
import json
import shutil
import sys
import tempfile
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
shot_dir = tempfile.mkdtemp(prefix="verify-consumables-shots.")
try:
    with sync_playwright() as p:
        browser = p.chromium.launch(
            executable_path="/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome",
            headless=True,
        )
        try:
            page = browser.new_page(viewport={"width": 1440, "height": 900})
            page_errors = []
            tooltip_js_statuses = []
            item_api_statuses = []
            page.on("pageerror", lambda err: page_errors.append(str(err)))
            page.on(
                "response",
                lambda resp: tooltip_js_statuses.append(resp.status)
                if "/embed/tooltips.js" in resp.url
                else None,
            )
            page.on(
                "response",
                lambda resp: item_api_statuses.append(resp.status)
                if "/api/v1/items/" in resp.url
                else None,
            )
            page.goto(f"{BASE}/consumables", wait_until="networkidle", timeout=30000)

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

            links = page.locator('main a[data-notthott^="item:"]')
            link_count = links.count()
            report(link_count >= 1, "pw_item_notthott_links_present", f"count={link_count}")

            if link_count > 0:
                first = links.first
                anchor_text = (first.text_content() or "").strip()
                try:
                    # tooltips.js hides on window scroll; scroll first, settle,
                    # then move the mouse onto the link.
                    first.evaluate("el => el.scrollIntoView({block: 'center'})")
                    page.wait_for_timeout(250)
                    box = first.bounding_box()
                    page.mouse.move(1, 1)
                    page.mouse.move(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2)
                    tip = page.locator(TIP_SELECTOR)
                    tip.wait_for(state="visible", timeout=5000)
                    tip_text = " ".join(tip.inner_text().split())
                    api_ok = len(item_api_statuses) >= 1 and all(200 <= s < 300 for s in item_api_statuses)
                    report(
                        len(tip_text) >= 4 and api_ok and "not_available" not in tip_text.lower() and "not available" not in tip_text.lower(),
                        "pw_hover_tooltip_visible_fetch_200",
                        f"anchor={anchor_text} api={item_api_statuses} snippet={tip_text[:100]!r}",
                    )
                except Exception as exc:
                    report(False, "pw_hover_tooltip_visible_fetch_200", f"anchor={anchor_text} err={exc}")

                page.keyboard.press("Escape")
                try:
                    page.locator(TIP_SELECTOR).wait_for(state="hidden", timeout=2000)
                    report(True, "pw_escape_hides_tooltip", f"selector={TIP_SELECTOR}")
                except Exception as exc:
                    report(False, "pw_escape_hides_tooltip", f"err={exc}")
            else:
                report(False, "pw_hover_tooltip_visible_fetch_200", "no main a[data-notthott^='item:'] found")
                report(False, "pw_escape_hides_tooltip", "skipped_no_link")

            desk_shot = f"{shot_dir}/consumables-1440x900.png"
            page.screenshot(path=desk_shot, full_page=False)

            mob = browser.new_page(viewport={"width": 390, "height": 844})
            mob_errors = []
            mob.on("pageerror", lambda err: mob_errors.append(str(err)))
            mob.goto(f"{BASE}/consumables", wait_until="networkidle", timeout=30000)
            dims_mob = mob.evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
            report(
                dims_mob["sw"] <= dims_mob["iw"] + 1,
                "pw_mobile_390x844_no_overflow",
                f"scrollWidth={dims_mob['sw']} innerWidth={dims_mob['iw']}",
            )
            mob_shot = f"{shot_dir}/consumables-390x844.png"
            mob.screenshot(path=mob_shot, full_page=False)
            mob.close()

            report(len(page_errors) == 0 and len(mob_errors) == 0, "pw_zero_pageerrors",
                   f"desktop={page_errors[:3]} mobile={mob_errors[:3]}")
            page.close()
        finally:
            browser.close()
finally:
    print(f"SHOT dir={shot_dir} files=consumables-1440x900.png,consumables-390x844.png (deleted after capture)")
    shutil.rmtree(shot_dir, ignore_errors=True)

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

if [[ "$PW_RC" != "0" ]]; then
  echo "FAIL playwright_probe_rc=$PW_RC"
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
