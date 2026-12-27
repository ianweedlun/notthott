#!/usr/bin/env bash
# verify_main_typography_floor.sh — Verify the 12px typography floor inside <main>
# across the 7 surface packages owned by issue #380 (records, itemsets, search,
# reputation, zones, consumables, home):
#   - 0 literal text-[11px] in served HTML on the 10 swept pages
#   - every visible text-bearing HTML element inside <main> (outside <details>)
#     computes fontSize >= 12px (Playwright getComputedStyle, visible text nodes
#     only — the QA-79 method) at 1440x900 AND 390x844. SVG <text> map pin glyphs
#     are excluded: their computed font-size is SVG user units scaled by the
#     viewBox, not a CSS px text style.
#   - header chrome (shared shell nav) + one opened provenance drawer >= 12px
#
# Pages (10): /items/16802, /spells/116, /quests/12, /npcs/61, /zones/12,
#   /item-sets/201, /consumables, /, /search?q=frostbolt, /reputation
#
# Env:
#   PORT          loopback preview port (default 19047; ANY free integer in
#                 1024..65535 except 8123; production port 8123 is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#   CHROME_BIN    Playwright Chromium binary (default chromium-1260).
#
# Checks on {BASE} (identical in self-start preview mode and EXTERNAL_BASE mode):
#   1. Static (10 pages): HTTP 200 and 0 literal text-[11px] in served HTML.
#   2. Playwright (10 pages x {1440x900, 390x844}): 0 pageerrors, no horizontal
#      overflow, every visible text-bearing element inside <main> outside <details>
#      computes >= 12px (reports per-page min), header nav visible text >= 12px.
#   3. Playwright drawer check on /items/16802 at both widths: open the first
#      provenance drawer (<details class="prov-drawer">) and measure its visible
#      text-bearing elements >= 12px.
#   4. SUMMARY pass_count=<p> fail_count=<f>, exit 0 iff 0. Pre-fix sabotage:
#      EXTERNAL_BASE=http://127.0.0.1:8123 fails deterministically (the issue's
#      surface pages measure 10-11px inside <main> and serve text-[11px]).
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT against oracle_v2_b1_prod_02a730c3 read-only, trap-kills its
# preview PID and confirms the port is free. Inline python only
# (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19047}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

if [[ -z "$EXTERNAL_BASE" && "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_range port=$PORT (production port 8123 is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-main-typography.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0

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

  MAP_ART_ARGS=()
  if [[ -d "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" ]]; then
    MAP_ART_ARGS+=(--map-art-dir "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}")
  fi
  MODELS_ARGS=()
  if [[ -d "${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}" ]]; then
    MODELS_ARGS+=(--models-dir "${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}")
  fi
  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    "${MAP_ART_ARGS[@]}" "${MODELS_ARGS[@]}" >"$TMP_WORK/server.log" 2>&1 &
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

# 1. Static HTML checks on the 10 swept pages.
python3 - "$BASE_URL" "$TMP_WORK/http_result.json" <<'PY'
import json
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
OUT = sys.argv[2]

PAGES = [
    ("/items/16802", "item_16802"),
    ("/spells/116", "spell_116"),
    ("/quests/12", "quest_12"),
    ("/npcs/61", "npc_61"),
    ("/zones/12", "zone_12"),
    ("/item-sets/201", "itemset_201"),
    ("/consumables", "consumables"),
    ("/", "home"),
    ("/search?q=frostbolt", "search_frostbolt"),
    ("/reputation", "reputation"),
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
    cnt_11 = body.count("text-[11px]")
    report(cnt_11 == 0, f"no_11px_html_{slug}", f"path={path} count={cnt_11}")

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

# 2. Playwright computed font floor on <main> (outside <details>), header chrome,
# overflow/pageerrors, and one opened provenance drawer at both widths.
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

PAGES = [
    ("/items/16802", "item_16802"),
    ("/spells/116", "spell_116"),
    ("/quests/12", "quest_12"),
    ("/npcs/61", "npc_61"),
    ("/zones/12", "zone_12"),
    ("/item-sets/201", "itemset_201"),
    ("/consumables", "consumables"),
    ("/", "home"),
    ("/search?q=frostbolt", "search_frostbolt"),
    ("/reputation", "reputation"),
]

FLOOR = 11.99  # 12px floor, small epsilon for subpixel computed values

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


# Visible text-bearing elements under a root; skip script/style/noscript and any
# element inside <details> (the card scopes the main floor check outside <details>).
JS_MAIN = """() => {
  const main = document.querySelector('main');
  if (!main) return {no_main: true};
  const els = [];
  const walker = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
  let node;
  while ((node = walker.nextNode())) {
    if (!node.nodeValue || !node.nodeValue.trim()) continue;
    const el = node.parentElement;
    if (!el) continue;
    if (!(el instanceof HTMLElement)) continue;
    if (el.closest('script,style,noscript')) continue;
    if (el.closest('details')) continue;
    const rects = el.getClientRects();
    if (el.offsetParent === null && (!rects || rects.length === 0)) continue;
    const fs = parseFloat(getComputedStyle(el).fontSize);
    if (Number.isNaN(fs)) continue;
    els.push({fs, tag: el.tagName.toLowerCase(), cls: (el.className || '').toString().slice(0, 80), txt: node.nodeValue.trim().slice(0, 40)});
  }
  const minOf = (a) => a.length ? a.reduce((x, y) => (y.fs < x.fs ? y : x)) : null;
  const nav = document.querySelector('nav[aria-label="Primary"]') || document.querySelector('header') || document.querySelector('nav');
  const navEls = [];
  if (nav) {
    const w = document.createTreeWalker(nav, NodeFilter.SHOW_TEXT);
    let n;
    while ((n = w.nextNode())) {
      if (!n.nodeValue || !n.nodeValue.trim()) continue;
      const el = n.parentElement;
      if (!el) continue;
      if (!(el instanceof HTMLElement)) continue;
      if (el.closest('script,style,noscript')) continue;
      const rects = el.getClientRects();
      if (el.offsetParent === null && (!rects || rects.length === 0)) continue;
      const fs = parseFloat(getComputedStyle(el).fontSize);
      if (Number.isNaN(fs)) continue;
      navEls.push({fs, tag: el.tagName.toLowerCase(), cls: (el.className || '').toString().slice(0, 80), txt: n.nodeValue.trim().slice(0, 40)});
    }
  }
  const mainMin = minOf(els);
  const navMin = minOf(navEls);
  const below = els.filter(e => e.fs < 11.99);
  return {
    no_main: false,
    main_count: els.length,
    main_min: mainMin ? mainMin.fs : 0,
    main_min_detail: mainMin,
    main_below: below.slice(0, 8),
    main_below_count: below.length,
    nav_found: !!nav,
    nav_count: navEls.length,
    nav_min: navMin ? navMin.fs : 0,
    nav_min_detail: navMin,
    scrollWidth: document.documentElement.scrollWidth,
    innerWidth: window.innerWidth,
  };
}"""

# Opened provenance drawer: judge visible text-bearing elements inside the open
# <details class="prov-drawer">, skipping nested closed <details> bodies.
JS_DRAWER = """() => {
  const det = document.querySelector('details.prov-drawer[open]');
  if (!det) return {missing: true};
  const els = [];
  const walker = document.createTreeWalker(det, NodeFilter.SHOW_TEXT);
  let node;
  while ((node = walker.nextNode())) {
    if (!node.nodeValue || !node.nodeValue.trim()) continue;
    const el = node.parentElement;
    if (!el) continue;
    if (!(el instanceof HTMLElement)) continue;
    if (el.closest('script,style,noscript')) continue;
    let skip = false;
    let cur = el;
    while (cur && cur !== det) {
      if (cur.tagName === 'DETAILS' && !cur.open) {
        const sum = el.closest('summary');
        if (!sum || sum.parentElement !== cur) { skip = true; break; }
      }
      cur = cur.parentElement;
    }
    if (skip) continue;
    const rects = el.getClientRects();
    if (el.offsetParent === null && (!rects || rects.length === 0)) continue;
    const fs = parseFloat(getComputedStyle(el).fontSize);
    if (Number.isNaN(fs)) continue;
    els.push({fs, tag: el.tagName.toLowerCase(), cls: (el.className || '').toString().slice(0, 80), txt: node.nodeValue.trim().slice(0, 40)});
  }
  const min = els.length ? els.reduce((x, y) => (y.fs < x.fs ? y : x)) : null;
  return {
    missing: false,
    count: els.length,
    min: min ? min.fs : 0,
    min_detail: min,
    below: els.filter(e => e.fs < 11.99).slice(0, 8),
  };
}"""

page_mins = []
drawer_mins = []

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=CHROME, headless=True)
    try:
        for width, height in [(1440, 900), (390, 844)]:
            for path, slug in PAGES:
                ctx = browser.new_context(viewport={"width": width, "height": height})
                page = ctx.new_page()
                page_errors = []
                page.on("pageerror", lambda err: page_errors.append(str(err)))
                tag = f"{slug}_{width}x{height}"
                try:
                    page.goto(BASE + path, wait_until="networkidle", timeout=30000)
                    m = page.evaluate(JS_MAIN)
                    if m.get("no_main"):
                        report(False, f"pw_main_found_{tag}", "no <main> element")
                        continue
                    report(len(page_errors) == 0, f"pw_zero_pageerrors_{tag}", f"errors={page_errors[:3]}")
                    report(
                        m["scrollWidth"] <= m["innerWidth"] + 1,
                        f"pw_no_overflow_{tag}",
                        f"sw={m['scrollWidth']} iw={m['innerWidth']}",
                    )
                    report(
                        m["main_count"] > 0 and m["main_min"] >= FLOOR,
                        f"pw_main_font_floor_{tag}",
                        f"min_px={m['main_min']:.2f} text_els={m['main_count']} "
                        f"below_12={m['main_below_count']} detail={json.dumps(m['main_min_detail'])} "
                        f"below={json.dumps(m['main_below'])}",
                    )
                    report(
                        m["nav_found"] and m["nav_count"] > 0 and m["nav_min"] >= FLOOR,
                        f"pw_header_font_floor_{tag}",
                        f"min_px={m['nav_min']:.2f} text_els={m['nav_count']} detail={json.dumps(m['nav_min_detail'])}",
                    )
                    page_mins.append(m["main_min"])

                    if slug == "item_16802":
                        first_sum = page.locator("details.prov-drawer > summary").first
                        if first_sum.count() > 0:
                            first_sum.click()
                            page.wait_for_timeout(150)
                            d = page.evaluate(JS_DRAWER)
                            report(
                                not d.get("missing") and d.get("count", 0) > 0 and d.get("min", 0) >= FLOOR,
                                f"pw_drawer_font_floor_{width}x{height}",
                                f"min_px={d.get('min', 0):.2f} text_els={d.get('count', 0)} "
                                f"detail={json.dumps(d.get('min_detail'))} below={json.dumps(d.get('below'))}",
                            )
                            drawer_mins.append(d.get("min", 0))
                            first_sum.click()
                            page.wait_for_timeout(100)
                        else:
                            report(False, f"pw_drawer_font_floor_{width}x{height}", "no details.prov-drawer > summary on /items/16802")
                except Exception as exc:
                    report(False, f"pw_exception_{tag}", f"err={str(exc)[:200]}")
                finally:
                    ctx.close()
    finally:
        browser.close()

if page_mins:
    print(f"INFO overall_main_min_px={min(page_mins):.2f} pages_measured={len(page_mins)}")
if drawer_mins:
    print(f"INFO overall_drawer_min_px={min(drawer_mins):.2f} drawers_measured={len(drawer_mins)}")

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
