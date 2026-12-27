#!/usr/bin/env bash
# verify_surface_typography.sh — Verify the 12px typography floor for the
# surface-owned remnants of text-[11px] -> text-xs (dungeons/zones/home):
#   - head/internal/surfaces/dungeons/dungeons.templ (DUNGEON browse badge, Build chip, no statement)
#   - head/internal/surfaces/home/home.templ         (hero SEARCH submit button)
#   - head/internal/surfaces/zones/zones.templ       (ZONE browse badge, Build chip, no statement)
# Shared render/ chrome was lifted separately (#369) and is not owned by this slice.
#
# Env:
#   PORT          loopback preview port (default 19029; any free integer in 1024..65535
#                 except 8123; production port 8123 is always refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced read-only
#                 via PGOPTIONS='-c default_transaction_read_only=on' and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only probe
#                 mode against an already-running server (no build, no preview spawn,
#                 no non-GET HTTP requests). Intended for pre-fix sabotage runs against
#                 production :8123 (GET only; production is never restarted or written).
#   PROD_BASE     read-only GET baseline for the home <main> innerText comparison
#                 (default http://127.0.0.1:8123).
#   SURFACE_TYPOGRAPHY_SHOT_DIR optional directory to keep the open-drawer / home-hero
#                 screenshots; when unset a mktemp dir is created and removed on exit.
#
# Checks on {BASE} (identical in self-start preview mode and EXTERNAL_BASE mode):
#   1. Static: literal text-[11px] absent from rendered HTML on / (home; pre-fix 1),
#      /dungeons/36 (pre-fix 1: Build chip; the DUNGEON badge is browse-only),
#      /zones/12 (pre-fix 2: Build chip + no statement), /dungeons browse (pre-fix 48
#      DUNGEON badges) and /zones browse (pre-fix 50 ZONE badges). Structure intact:
#      home SEARCH button, dungeons DUNGEON badge + Build chip, zones ZONE badge +
#      Build chip + no statement cell.
#   2. Playwright at 1440x900 + 390x844 on /, /dungeons/36, /zones/12, /dungeons,
#      /zones: 0 pageerrors; scrollWidth <= innerWidth + 1; computed fontSize of the
#      home hero SEARCH button, dungeons DUNGEON badge + Build chip (+ no statement
#      where present), zones ZONE badge + Build chip + no statement span >= 11.9px
#      (records min px; expected 12.0). Opens a /zones/12 provenance drawer (click
#      <summary>): drawer body text and the no statement cell >= 11.9px. Screenshots
#      the open drawer + home hero at both widths to a mktemp dir (or
#      SURFACE_TYPOGRAPHY_SHOT_DIR), checks they are non-trivial.
#   3. Home trust regression (self-start mode): home <main> innerText candidate
#      preview vs PROD_BASE identical (class swap only changes CSS, never text).
#   4. SUMMARY pass_count=<p> fail_count=<f>, exit 0 iff 0. Pre-fix sabotage:
#      EXTERNAL_BASE=http://127.0.0.1:8123 fails with fail_count >= 4.
#
# Self-start mode builds ./cmd/notthott into a mktemp dir outside the worktree, serves
# on 127.0.0.1:$PORT against oracle_v2_b1_prod_02a730c3 read-only, trap-kills its
# preview PID and confirms the port is free. Inline python only
# (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19029}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PROD_BASE="${PROD_BASE:-http://127.0.0.1:8123}"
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

TMP_WORK="$(mktemp -d /tmp/verify-surface-typography.XXXXXX)"
SERVER_PID=""
SELF_STARTED=0

if [[ -n "${SURFACE_TYPOGRAPHY_SHOT_DIR:-}" ]]; then
  SHOT_DIR="$SURFACE_TYPOGRAPHY_SHOT_DIR"
  mkdir -p "$SHOT_DIR"
  AUTO_SHOT_DIR=0
else
  SHOT_DIR="$(mktemp -d /tmp/verify-surface-typography-shots.XXXXXX)"
  AUTO_SHOT_DIR=1
fi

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
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/" 2>/dev/null || true)"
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

# 1. Static HTML checks.
python3 - "$BASE_URL" "$TMP_WORK/static_result.json" <<'PY'
import json
import re
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/")
OUT = sys.argv[2]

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


# (path, slug, extra structure checks)
PAGES = [
    (
        "/",
        "home",
        [
            ("search_button_present", lambda b: re.search(r'<button\b[^>]*\bmode-pill\b[^>]*>\s*SEARCH\s*</button>', b) is not None),
        ],
    ),
    (
        "/dungeons/36",
        "dungeon_36",
        [
            ("build_chip_present", lambda b: re.search(r'<span class="font-mono[^"]*">Build </span>', b) is not None or re.search(r'<span class="font-mono[^"]*">Build\s', b) is not None),
            ("dungeon_title_present", lambda b: "Deadmines" in b),
        ],
    ),
    (
        "/zones/12",
        "zone_12",
        [
            ("build_chip_present", lambda b: re.search(r'<span class="font-mono[^"]*">Build </span>', b) is not None or re.search(r'<span class="font-mono[^"]*">Build\s', b) is not None),
            ("no_statement_cell_present", lambda b: re.search(r'<span class="font-mono[^"]*">no statement</span>', b) is not None),
        ],
    ),
    (
        "/dungeons",
        "dungeons_browse",
        [
            ("dungeon_badge_present", lambda b: re.search(r'<span class="badge[^"]*">DUNGEON</span>', b) is not None),
        ],
    ),
    (
        "/zones",
        "zones_browse",
        [
            ("zone_badge_present", lambda b: re.search(r'<span class="badge[^"]*">ZONE</span>', b) is not None),
        ],
    ),
]

for path, slug, struct_checks in PAGES:
    code, body = fetch(path)
    report(code == 200, f"http_200_{slug}", f"path={path} code={code}")
    cnt = body.count("text-[11px]")
    report(cnt == 0, f"no_11px_{slug}", f"path={path} count={cnt} want=0")
    for cname, fn in struct_checks:
        try:
            ok = bool(fn(body))
        except Exception as exc:
            ok = False
            print(f"INFO struct_check_error {cname} {exc}")
        report(ok, f"structure_{cname}_{slug}", f"path={path} present={ok}")

with open(OUT, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY
STATIC_RC=$?

P_COUNT=0
F_COUNT=0
if [[ -f "$TMP_WORK/static_result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/static_result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/static_result.json" 2>/dev/null || echo 1)"
elif [[ "$STATIC_RC" -ne 0 ]]; then
  echo "FAIL static_python_harness_crashed rc=$STATIC_RC"
  F_COUNT=$((F_COUNT + 1))
fi

# 2 + 3. Playwright computed font floor, overflow, drawer open, screenshots, and the
# home <main> innerText regression vs PROD_BASE.
if [[ ! -x "$CHROME_BIN" ]]; then
  echo "FAIL playwright_chrome_missing path=$CHROME_BIN"
  F_COUNT=$((F_COUNT + 1))
else
  TMPDIR=/tmp uv run --with playwright --no-project python - \
    "$BASE_URL" "$PROD_BASE" "$CHROME_BIN" "$SHOT_DIR" "$TMP_WORK/pw_result.json" <<'PY'
import json
import os
import sys
from playwright.sync_api import sync_playwright

BASE = sys.argv[1].rstrip("/")
PROD = sys.argv[2].rstrip("/")
CHROME = sys.argv[3]
SHOT_DIR = sys.argv[4]
OUT = sys.argv[5]

FLOOR = 11.9

pw_pass = 0
pw_fail = 0
min_seen = []


def report(ok, name, detail=""):
    global pw_pass, pw_fail
    detail = str(detail).replace("\n", " ")
    if ok:
        pw_pass += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        pw_fail += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


JS_SURFACE_FONTS = """() => {
  const fsOf = (el) => el ? parseFloat(getComputedStyle(el).fontSize) : null;
  const visible = (el) => {
    if (!el) return false;
    const rects = el.getClientRects();
    return el.offsetParent !== null || (rects && rects.length > 0);
  };
  const all = (sel) => Array.from(document.querySelectorAll(sel));
  const main = document.querySelector('main') || document;
  const pickByText = (els, re) => els.filter(el => re.test((el.textContent || '').trim()));
  const measure = (els, re) => {
    const hits = pickByText(els, re).filter(visible);
    if (!hits.length) return null;
    let best = null;
    for (const el of hits) {
      const fs = fsOf(el);
      if (fs === null || Number.isNaN(fs)) continue;
      const rec = { fs, tag: el.tagName.toLowerCase(), cls: (el.className || '').toString().slice(0, 90), txt: (el.textContent || '').trim().slice(0, 40) };
      if (!best || fs < best.fs) best = rec;
    }
    return best;
  };
  const out = {};
  out.search_hero = measure(all('main button.mode-pill, main button[type="submit"]'), /^SEARCH$/);
  out.dungeon_badge = measure(all('main .badge, main span'), /^DUNGEON$/);
  out.dungeon_badge_any = measure(all('.badge'), /^DUNGEON$/);
  out.zone_badge = measure(all('main .badge, main span'), /^ZONE$/);
  out.build_chip = measure(all('main span'), /^Build\\s/);
  out.no_statement = measure(all('main span'), /^no statement$/);
  out.scrollWidth = document.documentElement.scrollWidth;
  out.innerWidth = window.innerWidth;
  return out;
}"""

JS_DRAWER_OPEN = """() => {
  const det = document.querySelector('main details.prov-drawer[open]') || document.querySelector('details.prov-drawer[open]');
  if (!det) return { error: 'no open prov-drawer' };
  const sum = det.querySelector(':scope > summary');
  const body = det.querySelector(':scope > div');
  const fsOf = (el) => el ? parseFloat(getComputedStyle(el).fontSize) : null;
  const nst = Array.from(document.querySelectorAll('main span, main td span')).find(el => (el.textContent || '').trim() === 'no statement' && (el.offsetParent !== null || el.getClientRects().length > 0));
  const nstAny = Array.from(document.querySelectorAll('span')).find(el => (el.textContent || '').trim() === 'no statement' && (el.offsetParent !== null || el.getClientRects().length > 0));
  return {
    summary_fs: fsOf(sum),
    body_fs: fsOf(body),
    body_text: body ? (body.innerText || '').trim().slice(0, 120) : '',
    no_statement_fs: fsOf(nst || nstAny),
  };
}"""

PAGE_SPECS = [
    (
        "/",
        "home",
        [
            ("search_hero", "home_search_button"),
        ],
    ),
    (
        "/dungeons/36",
        "dungeon_36",
        [
            ("build_chip", "dungeon_build_chip"),
            ("dungeon_badge", "dungeon_badge"),
            ("no_statement", "dungeon_no_statement"),
        ],
    ),
    (
        "/zones/12",
        "zone_12",
        [
            ("build_chip", "zone_build_chip"),
            ("no_statement", "zone_no_statement"),
        ],
    ),
    (
        "/dungeons",
        "dungeons_browse",
        [
            ("dungeon_badge", "dungeons_browse_badge"),
        ],
    ),
    (
        "/zones",
        "zones_browse",
        [
            ("zone_badge", "zones_browse_badge"),
        ],
    ),
]


def norm_ws(text):
    return " ".join((text or "").split())


with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=CHROME, headless=True)
    try:
        for path, slug, font_checks in PAGE_SPECS:
            for width, height in [(1440, 900), (390, 844)]:
                ctx = browser.new_context(viewport={"width": width, "height": height})
                page = ctx.new_page()
                page_errors = []
                page.on("pageerror", lambda err: page_errors.append(str(err)))
                tag = f"{slug}_{width}x{height}"
                try:
                    page.goto(BASE + path, wait_until="networkidle", timeout=30000)
                    m = page.evaluate(JS_SURFACE_FONTS)
                    report(len(page_errors) == 0, f"pw_zero_pageerrors_{tag}", f"errors={page_errors[:3]}")
                    report(
                        m["scrollWidth"] <= m["innerWidth"] + 1,
                        f"pw_no_overflow_{tag}",
                        f"sw={m['scrollWidth']} iw={m['innerWidth']}",
                    )
                    for key, label in font_checks:
                        rec = m.get(key)
                        if rec is None:
                            if slug == "dungeons_browse" and key == "dungeon_badge":
                                rec = m.get("dungeon_badge_any")
                            if rec is None:
                                if key in ("dungeon_badge", "no_statement"):
                                    print(f"INFO pw_font_absent_{label}_{tag} (not present on this page)")
                                else:
                                    report(False, f"pw_font_{label}_{tag}", "element missing")
                                continue
                        min_seen.append({"check": label, "vp": f"{width}x{height}", "px": rec["fs"], "txt": rec["txt"]})
                        report(
                            rec["fs"] >= FLOOR,
                            f"pw_font_{label}_{tag}",
                            f"font_px={rec['fs']} txt={rec['txt']!r} cls={rec['cls']!r}",
                        )

                    if slug == "home":
                        hero = page.locator(".wrap-home").first if page.locator(".wrap-home").count() > 0 else page.locator("main").first
                        shot_home = os.path.join(SHOT_DIR, f"home-hero-{width}x{height}.png")
                        hero.screenshot(path=shot_home)
                        ok_shot = os.path.isfile(shot_home) and os.path.getsize(shot_home) > 500
                        report(ok_shot, f"pw_screenshot_home_hero_{tag}", f"path={shot_home} bytes={os.path.getsize(shot_home) if os.path.isfile(shot_home) else 0}")

                    if slug == "zone_12":
                        prov = page.locator("main details.prov-drawer > summary")
                        if prov.count() > 0:
                            prov.first.click()
                            page.wait_for_timeout(150)
                            d = page.evaluate(JS_DRAWER_OPEN)
                            for dkey, dlabel in (
                                ("summary_fs", "pw_zone_drawer_summary_font"),
                                ("body_fs", "pw_zone_drawer_body_font"),
                                ("no_statement_fs", "pw_zone_drawer_no_statement_cell_font"),
                            ):
                                val = d.get(dkey)
                                if val is not None:
                                    min_seen.append({"check": dlabel, "vp": f"{width}x{height}", "px": val, "txt": "drawer"})
                                report(
                                    val is not None and val >= FLOOR,
                                    f"{dlabel}_{tag}",
                                    f"font_px={val} body_text={d.get('body_text', '')[:60]!r}",
                                )
                            det = page.locator("main details.prov-drawer[open]").first
                            shot_drawer = os.path.join(SHOT_DIR, f"zones12-drawer-open-{width}x{height}.png")
                            det.screenshot(path=shot_drawer)
                            report(
                                os.path.isfile(shot_drawer) and os.path.getsize(shot_drawer) > 500,
                                f"pw_screenshot_zone12_drawer_{tag}",
                                f"path={shot_drawer} bytes={os.path.getsize(shot_drawer) if os.path.isfile(shot_drawer) else 0}",
                            )
                            prov.first.click()
                            page.wait_for_timeout(100)
                        else:
                            report(False, f"pw_zone12_prov_drawer_present_{tag}", "no main details.prov-drawer > summary")
                except Exception as exc:
                    report(False, f"pw_exception_{tag}", f"err={str(exc)[:200]}")
                finally:
                    ctx.close()

        # 3. Home trust regression: <main> innerText candidate preview vs PROD_BASE.
        if BASE == PROD:
            print(f"INFO home_main_innertext_compare skipped (BASE == PROD == {BASE}; EXTERNAL_BASE probe mode)")
        else:
            try:
                texts = {}
                for label, url in (("candidate", BASE), ("prod", PROD)):
                    ctx = browser.new_context(viewport={"width": 1440, "height": 900})
                    page = ctx.new_page()
                    page.goto(url + "/", wait_until="networkidle", timeout=30000)
                    texts[label] = norm_ws(page.evaluate("() => { const m = document.querySelector('main'); return m ? m.innerText : null; }"))
                    ctx.close()
                cand, prod = texts["candidate"], texts["prod"]
                if cand is None or prod is None:
                    report(False, "home_main_innertext_vs_prod", f"main_missing candidate={cand is not None} prod={prod is not None}")
                else:
                    same = cand == prod
                    detail = f"candidate_len={len(cand)} prod_len={len(prod)}"
                    if not same:
                        for i in range(min(len(cand), len(prod))):
                            if cand[i] != prod[i]:
                                detail += f" first_diff_at={i} candidate={cand[max(0, i-40):i+60]!r} prod={prod[max(0, i-40):i+60]!r}"
                                break
                    report(same, "home_main_innertext_vs_prod", detail)
            except Exception as exc:
                report(False, "home_main_innertext_vs_prod", f"err={str(exc)[:240]}")
    finally:
        browser.close()

if min_seen:
    worst = min(min_seen, key=lambda r: r["px"])
    print(f"INFO min_surface_font_px={worst['px']:.2f} check={worst['check']} vp={worst['vp']} txt={worst['txt']!r}")
else:
    print("INFO min_surface_font_px=none (no surface elements measured)")

with open(OUT, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pw_pass, "fail_count": pw_fail}, fh)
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

if [[ "$SELF_STARTED" == "1" ]]; then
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
