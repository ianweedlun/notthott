#!/usr/bin/env bash
# verify_render_typography.sh — Verify shared chrome typography floor (text-[11px] -> text-xs, 12px)
# in head/internal/render/shell.templ (header omnibar submit + build chip) and
# head/internal/render/components.templ (global provenance drawer summary, conflict badge, body).
#
# Env:
#   PORT          loopback preview port (default 19027; any free integer in 1024..65535
#                 except 8123; production port 8123 is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#   RENDER_TYPOGRAPHY_SHOT_DIR optional directory for the header/drawer screenshots;
#                 when unset a mktemp dir is created and removed on exit.
#
# Checks:
#   1. Static, 6 pages (/, /items/16802, /quests/5, /zones/12, /trainers/1430,
#      /ask?q=What+is+the+mana+cost+of+Frostbolt%3F): HTTP 200, literal text-[11px]
#      absent from the shared chrome (<nav aria-label="Primary"> header and every
#      <details class="prov-drawer"> render.ProvenanceDrawer block), build-chip
#      <summary> present, SEARCH button text present. The shared chrome slice owns
#      head/internal/render/ only; pre-existing text-[11px] in surface packages
#      (records/zones/home/itemsets/search/reputation/dungeons) is owned by other
#      cards and is reported as INFO residual count, not failed here.
#   2. Playwright (1440x900 + 390x844) on /items/16802 and /zones/12: 0 pageerrors,
#      no horizontal overflow, computed font floor >= 11.9px for the shared chrome in
#      the page header (nav min, omnibar button.mode-pill, build-chip summary) and the
#      shared render.ProvenanceDrawer component inside <main> (all drawer summaries and
#      open drawer bodies/badges). Open a provenance <details> drawer via click on
#      /items/16802: drawer summary, drawer body and conflict badge (fixture /items/10057
#      when /items/16802 carries no conflict badge) computed fontSize >= 11.9px;
#      screenshots header + open drawer.
#   3. SUMMARY pass_count=<p> fail_count=<f>, exit 0 iff 0.
#
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19027}"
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

TMP_WORK="$(mktemp -d /tmp/verify-render-typography.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0

if [[ -n "${RENDER_TYPOGRAPHY_SHOT_DIR:-}" ]]; then
  SHOT_DIR="$RENDER_TYPOGRAPHY_SHOT_DIR"
  mkdir -p "$SHOT_DIR"
  AUTO_SHOT_DIR=0
else
  SHOT_DIR="$(mktemp -d /tmp/verify-render-typography-shots.XXXXXX)"
  AUTO_SHOT_DIR=1
fi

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
  if [[ "$SELF_STARTED" == "1" ]]; then
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
      echo "WARN port_still_bound_after_cleanup port=$PORT"
    fi
  fi
  if [[ "$AUTO_SHOT_DIR" == "1" ]]; then
    rm -rf "$SHOT_DIR"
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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/items/16802" 2>/dev/null || true)"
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

# 1. Static HTML checks on 6 pages.
python3 - "$BASE_URL" "$TMP_WORK/http_result.json" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

BASE = sys.argv[1].rstrip("/")
OUT = sys.argv[2]

PAGES = [
    ("/", "home"),
    ("/items/16802", "item_16802"),
    ("/quests/5", "quest_5"),
    ("/zones/12", "zone_12"),
    ("/trainers/1430", "trainer_1430"),
    ("/ask?q=What+is+the+mana+cost+of+Frostbolt%3F", "ask_frostbolt"),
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


def fetch(path):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, r.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


for path, slug in PAGES:
    code, body = fetch(path)
    report(code == 200, f"http_200_{slug}", f"path={path} code={code}")

    # Shared chrome scope: the page header nav (shell.templ) + every global
    # provenance drawer block rendered by render.ProvenanceDrawer (components.templ).
    nav_match = re.search(r'<nav\b[^>]*aria-label="Primary"[^>]*>(.*?)</nav>', body, re.S)
    nav_html = nav_match.group(1) if nav_match else ""
    header_cnt_11 = nav_html.count("text-[11px]")
    report(
        nav_match is not None and header_cnt_11 == 0,
        f"no_11px_header_{slug}",
        f"path={path} nav_found={nav_match is not None} count={header_cnt_11}",
    )

    drawer_blocks = re.findall(r'<details\b[^>]*class="[^"]*\bprov-drawer\b[^"]*"[^>]*>.*?</details>', body, re.S)
    drawer_cnt_11 = sum(b.count("text-[11px]") for b in drawer_blocks)
    report(
        drawer_cnt_11 == 0,
        f"no_11px_prov_drawer_{slug}",
        f"path={path} blocks={len(drawer_blocks)} count={drawer_cnt_11}",
    )

    whole_cnt_11 = body.count("text-[11px]")
    if whole_cnt_11 != 0:
        print(
            f"INFO residual_11px_outside_shared_chrome_{slug} path={path} count={whole_cnt_11} "
            "(owned by surface packages, not this slice)"
        )

    has_build_chip = re.search(r"<summary\b[^>]*\bbuild-chip\b[^>]*>", body) is not None
    report(has_build_chip, f"build_chip_summary_present_{slug}", f"path={path} present={has_build_chip}")
    has_search_btn = re.search(r"<button\b[^>]*\bmode-pill\b[^>]*>\s*SEARCH\s*</button>", body) is not None
    report(has_search_btn, f"search_button_text_present_{slug}", f"path={path} present={has_search_btn}")

with open(OUT, "w") as f:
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

# 2. Playwright computed font floor + overflow + drawer check + screenshots at 1440x900 & 390x844.
if [[ ! -x "$CHROME_BIN" ]]; then
  echo "FAIL playwright_chrome_missing path=$CHROME_BIN"
  F_COUNT=$((F_COUNT + 1))
else
  TMPDIR=/tmp uv run --with playwright --no-project python - "$BASE_URL" "$CHROME_BIN" "$SHOT_DIR" "$TMP_WORK/pw_result.json" <<'PY'
import json
import os
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
CHROME = sys.argv[2]
SHOT_DIR = sys.argv[3]
OUT = sys.argv[4]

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


JS_METRICS = """() => {
  function visibleTextEls(root) {
    const out = [];
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    let node;
    while ((node = walker.nextNode())) {
      if (!node.nodeValue || !node.nodeValue.trim()) continue;
      const el = node.parentElement;
      if (!el) continue;
      if (el.closest('script,style,noscript')) continue;
      const det = el.closest('details');
      if (det && !det.open) {
        const sum = el.closest('summary');
        if (!sum || sum.parentElement !== det) continue;
      }
      const rects = el.getClientRects();
      if (el.offsetParent === null && (!rects || rects.length === 0)) continue;
      const fs = parseFloat(getComputedStyle(el).fontSize);
      if (!Number.isNaN(fs)) out.push({ fs, tag: el.tagName.toLowerCase(), cls: (el.className || '').toString().slice(0, 60), txt: node.nodeValue.trim().slice(0, 40) });
    }
    return out;
  }
  const minOf = (els) => els.length ? els.reduce((a, b) => (b.fs < a.fs ? b : a)) : null;
  const nav = document.querySelector('nav[aria-label="Primary"]') || document.querySelector('header') || document.querySelector('nav');
  const main = document.querySelector('main');
  const navEls = nav ? visibleTextEls(nav) : [];
  const mainEls = main ? visibleTextEls(main) : [];
  const navMin = minOf(navEls);
  const mainMin = minOf(mainEls);
  const fsOf = (el) => el ? parseFloat(getComputedStyle(el).fontSize) : null;
  const omnibar = document.querySelector('button.mode-pill');
  const buildChip = document.querySelector('summary.build-chip');
  const provDrawers = Array.from(document.querySelectorAll('details.prov-drawer'));
  let provMin = null;
  for (const det of provDrawers) {
    const sum = det.querySelector(':scope > summary');
    const body = det.querySelector(':scope > div');
    const badge = det.querySelector(':scope > summary .badge-warning');
    const els = [sum, badge, det.open ? body : null];
    for (const el of els) {
      if (!el) continue;
      const fs = fsOf(el);
      if (fs !== null && !Number.isNaN(fs) && (provMin === null || fs < provMin)) provMin = fs;
    }
  }
  return {
    nav_min: navMin ? navMin.fs : 0,
    nav_min_detail: navMin,
    main_min: mainMin ? mainMin.fs : 0,
    main_min_detail: mainMin,
    prov_drawer_count: provDrawers.length,
    prov_drawer_min: provMin,
    omnibar_fs: fsOf(omnibar),
    build_chip_fs: fsOf(buildChip),
    conflict_badge_count: document.querySelectorAll('details.prov-drawer .badge-warning').length,
    scrollWidth: document.documentElement.scrollWidth,
    innerWidth: window.innerWidth,
  };
}"""

JS_DRAWER_OPEN = """() => {
  const det = document.querySelector('details.prov-drawer[open]');
  if (!det) return { error: 'no open prov-drawer' };
  const sum = det.querySelector(':scope > summary');
  const body = det.querySelector(':scope > div');
  const badge = det.querySelector('.badge-warning');
  const fsOf = (el) => el ? parseFloat(getComputedStyle(el).fontSize) : null;
  return {
    summary_fs: fsOf(sum),
    body_fs: fsOf(body),
    badge_fs: fsOf(badge),
    badge_text: badge ? (badge.textContent || '').trim() : null,
  };
}"""

JS_BADGE_FIXTURE = """() => {
  const det = document.querySelector('details.prov-drawer[open]');
  if (!det) return { error: 'no open prov-drawer' };
  const badge = det.querySelector('.badge-warning');
  if (!badge) return { error: 'no conflict badge in open drawer' };
  const sum = det.querySelector(':scope > summary');
  const body = det.querySelector(':scope > div');
  const fsOf = (el) => el ? parseFloat(getComputedStyle(el).fontSize) : null;
  return {
    summary_fs: fsOf(sum),
    body_fs: fsOf(body),
    badge_fs: fsOf(badge),
    badge_text: (badge.textContent || '').trim(),
  };
}"""

drawer_min_seen = []
conflict_min_seen = []

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=CHROME, headless=True)
    try:
        for path, slug in (("/items/16802", "item_16802"), ("/zones/12", "zone_12")):
            for width, height in [(1440, 900), (390, 844)]:
                ctx = browser.new_context(viewport={"width": width, "height": height})
                page = ctx.new_page()
                page_errors = []
                page.on("pageerror", lambda err: page_errors.append(str(err)))
                try:
                    page.goto(BASE + path, wait_until="networkidle", timeout=30000)
                    m = page.evaluate(JS_METRICS)
                    tag = f"{slug}_{width}x{height}"
                    report(len(page_errors) == 0, f"pw_zero_pageerrors_{tag}", f"errors={page_errors[:3]}")
                    report(m["scrollWidth"] <= m["innerWidth"] + 1, f"pw_no_overflow_{tag}", f"sw={m['scrollWidth']} iw={m['innerWidth']}")
                    report(
                        m["prov_drawer_count"] > 0 and m["prov_drawer_min"] is not None and m["prov_drawer_min"] >= 11.9,
                        f"pw_main_prov_drawer_min_font_{tag}",
                        f"drawers={m['prov_drawer_count']} min_px={m['prov_drawer_min']}",
                    )
                    if m["main_min"] < 11.9:
                        print(
                            f"INFO main_raw_min_font_{tag} min_px={m['main_min']:.2f} "
                            f"detail={json.dumps(m['main_min_detail'])} (surface-owned residual text-[11px], not this slice)"
                        )
                    report(
                        m["nav_min"] >= 11.9,
                        f"pw_header_min_font_{tag}",
                        f"min_px={m['nav_min']:.2f} detail={json.dumps(m['nav_min_detail'])}",
                    )
                    report(
                        m["omnibar_fs"] is not None and m["omnibar_fs"] >= 11.9,
                        f"pw_omnibar_button_font_{tag}",
                        f"font_px={m['omnibar_fs']}",
                    )
                    report(
                        m["build_chip_fs"] is not None and m["build_chip_fs"] >= 11.9,
                        f"pw_build_chip_font_{tag}",
                        f"font_px={m['build_chip_fs']}",
                    )
                    # Header screenshot at both widths.
                    shot_header = os.path.join(SHOT_DIR, f"header-{slug}-{width}x{height}.png")
                    page.locator('nav[aria-label="Primary"]').first.screenshot(path=shot_header)
                    report(os.path.isfile(shot_header) and os.path.getsize(shot_header) > 500, f"pw_screenshot_header_{tag}", f"path={shot_header} bytes={os.path.getsize(shot_header) if os.path.isfile(shot_header) else 0}")

                    if slug == "item_16802":
                        # Open the first provenance drawer via click and measure summary/body.
                        first_sum = page.locator("details.prov-drawer > summary").first
                        if first_sum.count() > 0:
                            first_sum.click()
                            page.wait_for_timeout(150)
                            d = page.evaluate(JS_DRAWER_OPEN)
                            report(
                                d.get("summary_fs") is not None and d.get("summary_fs") >= 11.9,
                                f"pw_drawer_summary_font_{width}x{height}",
                                f"font_px={d.get('summary_fs')}",
                            )
                            report(
                                d.get("body_fs") is not None and d.get("body_fs") >= 11.9,
                                f"pw_drawer_body_font_{width}x{height}",
                                f"font_px={d.get('body_fs')}",
                            )
                            for v in (d.get("summary_fs"), d.get("body_fs")):
                                if v is not None:
                                    drawer_min_seen.append(v)
                            shot_drawer = os.path.join(SHOT_DIR, f"drawer-open-item_16802-{width}x{height}.png")
                            page.locator("details.prov-drawer[open]").first.screenshot(path=shot_drawer)
                            report(
                                os.path.isfile(shot_drawer) and os.path.getsize(shot_drawer) > 500,
                                f"pw_screenshot_drawer_{width}x{height}",
                                f"path={shot_drawer} bytes={os.path.getsize(shot_drawer) if os.path.isfile(shot_drawer) else 0}",
                            )
                            # Close drawer again.
                            first_sum.click()
                            page.wait_for_timeout(100)
                        else:
                            for nm in ("pw_drawer_summary_font", "pw_drawer_body_font", "pw_screenshot_drawer"):
                                report(False, f"{nm}_{width}x{height}", "no details.prov-drawer on page")

                    # Conflict badge fixture: /items/16802 has none, so open /items/10057's conflicted drawer.
                    if m.get("conflict_badge_count", 0) == 0 and slug == "item_16802":
                        page.goto(BASE + "/items/10057", wait_until="networkidle", timeout=30000)
                        conflict_det = page.locator("details.prov-drawer:has(.badge-warning)").first
                        if conflict_det.count() > 0:
                            conflict_det.locator(":scope > summary").click()
                            page.wait_for_timeout(150)
                            cb = page.evaluate(JS_BADGE_FIXTURE)
                            report(
                                cb.get("badge_fs") is not None and cb.get("badge_fs") >= 11.9,
                                f"pw_conflict_badge_font_{width}x{height}",
                                f"font_px={cb.get('badge_fs')} text={cb.get('badge_text')!r}",
                            )
                            if cb.get("badge_fs") is not None:
                                conflict_min_seen.append(cb["badge_fs"])
                            for v in (cb.get("summary_fs"), cb.get("body_fs")):
                                if v is not None:
                                    drawer_min_seen.append(v)
                        else:
                            report(False, f"pw_conflict_badge_font_{width}x{height}", "no conflicted prov-drawer on /items/10057")
                except Exception as exc:
                    report(False, f"pw_exception_{slug}_{width}x{height}", f"err={str(exc)[:200]}")
                finally:
                    ctx.close()
    finally:
        browser.close()

if drawer_min_seen:
    print(f"INFO drawer_min_font_px={min(drawer_min_seen):.2f}")
if conflict_min_seen:
    print(f"INFO conflict_badge_min_font_px={min(conflict_min_seen):.2f}")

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

if [[ "$AUTO_SHOT_DIR" == "1" ]]; then
  rm -rf "$SHOT_DIR"
fi
rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
