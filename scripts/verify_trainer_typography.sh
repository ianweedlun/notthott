#!/usr/bin/env bash
# verify_trainer_typography.sh — Verify trainer detail typography cleanup
# (zero text-[11px] in <main>, computed font-size >= 12px, max-w-[65ch] prose width,
# Impeccable 0 non-advisory findings at 1440x900 & 390x844, #355 tooltips preserved)
# on /trainers/1430 and /trainers/11031.
#
# Env:
#   PORT          loopback preview port (default 19015; any free loopback port in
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
# Inline python only (PYTHONDONTWRITEBYTECODE=1, no .py files created).

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19015}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
IMP_BIN="${IMPECCABLE_BIN:-/home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable}"
if [[ ! -x "$IMP_BIN" ]]; then
  IMP_BIN="/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable"
fi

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

TMP_WORK="$(mktemp -d /tmp/verify-trainer-typography.XXXXXX)"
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

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/trainers/1430" 2>/dev/null || true)"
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

# 1. HTTP HTML checks on /trainers/1430 and /trainers/11031
python3 - "$BASE_URL" "$TMP_WORK/http_result.json" <<'PY'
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


for tid in ("1430", "11031"):
    path = f"/trainers/{tid}"
    code, html = fetch(path)
    report(code == 200, f"http_200_trainers_{tid}", f"code={code}")
    if code != 200:
        continue

    m_main = re.search(r"<main\b[^>]*>(.*?)</main>", html, re.S)
    main_html = m_main.group(1) if m_main else html
    cnt_11 = main_html.count("text-[11px]")
    report(cnt_11 == 0, f"no_11px_class_main_trainers_{tid}", f"count={cnt_11}")

    has_prov = "Where this came from" in main_html
    report(has_prov, f"provenance_summary_present_trainers_{tid}", f"present={has_prov}")

    script_cnt = html.count('src="/embed/tooltips.js"')
    report(script_cnt == 1, f"tooltips_script_once_trainers_{tid}", f"count={script_cnt}")

    dn_cnt = len(re.findall(r'data-notthott="(?:item|spell|quest|npc|object):\d+"', main_html))
    report(dn_cnt >= 8, f"data_notthott_min8_trainers_{tid}", f"count={dn_cnt}")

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

# 2. Playwright computed font-size & prose width checks at 1440x900 and 390x844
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
  const main = document.querySelector('main');
  if (!main) return { error: 'no main' };
  const fontSizes = [];
  const walkers = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
  let node;
  while ((node = walkers.nextNode())) {
    if (!node.nodeValue || !node.nodeValue.trim()) continue;
    const el = node.parentElement;
    if (!el) continue;
    const det = el.closest('details');
    if (det && !det.open) {
      const sum = el.closest('summary');
      if (!sum || sum.parentElement !== det) continue;
    }
    const rects = el.getClientRects();
    if (el.offsetParent === null && (!rects || rects.length === 0)) continue;
    const fs = parseFloat(getComputedStyle(el).fontSize);
    if (!Number.isNaN(fs)) fontSizes.push({ fs, tag: el.tagName.toLowerCase(), txt: node.nodeValue.trim().slice(0, 40) });
  }
  let summaryFs = null;
  const provSum = main.querySelector('details.prov-drawer > summary');
  if (provSum) summaryFs = parseFloat(getComputedStyle(provSum).fontSize);

  const pWidths = [];
  for (const p of main.querySelectorAll('p')) {
    const cls = p.getAttribute('class') || '';
    if (cls.includes('max-w-[65ch]') || cls.includes('max-w-sm')) {
      const r = p.getBoundingClientRect();
      if (r.width > 0) pWidths.push(r.width);
    }
  }
  const minItem = fontSizes.reduce((a, b) => (b.fs < a.fs ? b : a), { fs: 999, tag: '', txt: '' });
  return {
    min_fs: fontSizes.length ? minItem.fs : 0,
    min_tag: minItem.tag,
    min_txt: minItem.txt,
    summary_fs: summaryFs,
    max_p_width: pWidths.length ? Math.max(...pWidths) : 0,
    p_count_65ch: pWidths.length,
    scrollWidth: document.documentElement.scrollWidth,
    innerWidth: window.innerWidth,
  };
}"""

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=CHROME, headless=True)
    try:
        for tid in ("1430", "11031"):
            for width, height in [(1440, 900), (390, 844)]:
                ctx = browser.new_context(viewport={"width": width, "height": height})
                page = ctx.new_page()
                page_errors = []
                page.on("pageerror", lambda err: page_errors.append(str(err)))
                page.goto(f"{BASE}/trainers/{tid}", wait_until="networkidle", timeout=30000)
                m = page.evaluate(JS_METRICS)
                report(len(page_errors) == 0, f"pw_zero_pageerrors_{tid}_{width}x{height}", f"errors={page_errors[:3]}")
                report(m["scrollWidth"] <= m["innerWidth"] + 1, f"pw_no_overflow_{tid}_{width}x{height}", f"sw={m['scrollWidth']} iw={m['innerWidth']}")
                report(m["min_fs"] >= 11.9, f"pw_min_computed_font_{tid}_{width}x{height}", f"min_computed_font_px={m['min_fs']:.2f} tag={m['min_tag']} txt={m['min_txt']!r}")
                report(m["summary_fs"] is not None and m["summary_fs"] >= 11.9, f"pw_prov_summary_font_{tid}_{width}x{height}", f"summary_fs={m['summary_fs']}")
                if width == 1440:
                    report(m["max_p_width"] <= 700, f"pw_prose_65ch_width_{tid}_{width}x{height}", f"max_p_width={m['max_p_width']:.1f} count={m['p_count_65ch']}")
                ctx.close()
    finally:
        browser.close()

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

# 3. Impeccable detector on /trainers/1430 and /trainers/11031 at 1440x900 and 390x844
if [[ ! -x "$IMP_BIN" ]]; then
  echo "FAIL impeccable_bin_missing path=$IMP_BIN"
  F_COUNT=$((F_COUNT + 1))
else
  python3 - "$BASE_URL" "$IMP_BIN" "$TMP_WORK/imp_result.json" <<'PY'
import json
import os
import subprocess
import sys

BASE = sys.argv[1].rstrip("/")
IMP = sys.argv[2]
OUT = sys.argv[3]

imp_pass = 0
imp_fail = 0


def report(ok, name, detail=""):
    global imp_pass, imp_fail
    detail = str(detail).replace("\n", " ")
    if ok:
        imp_pass += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        imp_fail += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))


os.makedirs("/tmp/imp-tmp", exist_ok=True)
env = dict(os.environ, TMPDIR="/tmp/imp-tmp")

for tid in ("1430", "11031"):
    for vp in ("1440x900", "390x844"):
        url = f"{BASE}/trainers/{tid}"
        try:
            p = subprocess.run(
                [IMP, "detect", url, "--json", "--viewport", vp],
                env=env, capture_output=True, text=True, timeout=150,
            )
            if p.returncode not in (0, 2):
                report(False, f"impeccable_{tid}_{vp}", f"rc={p.returncode} stderr={p.stderr.strip()[:120]}")
                continue
            if not p.stdout.strip():
                report(False, f"impeccable_{tid}_{vp}", f"empty_stdout rc={p.returncode}")
                continue
            data = json.loads(p.stdout)
            if isinstance(data, dict) and "findings" in data:
                findings = data["findings"]
            elif isinstance(data, list):
                findings = data
            else:
                report(False, f"impeccable_{tid}_{vp}", f"unexpected_json_type={type(data).__name__}")
                continue
            non_adv = [
                f for f in findings
                if not (isinstance(f, dict) and (f.get("advisory") is True or f.get("severity") == "advisory"))
            ]
            adv_cnt = len(findings) - len(non_adv)
            rules = [f.get("antipattern", "?") for f in non_adv if isinstance(f, dict)]
            report(
                len(non_adv) == 0,
                f"impeccable_{tid}_{vp}",
                f"non_advisory={len(non_adv)} advisory={adv_cnt} rules={rules[:5]}",
            )
        except Exception as e:
            report(False, f"impeccable_{tid}_{vp}", f"error={e}")

with open(OUT, "w") as f:
    json.dump({"pass_count": imp_pass, "fail_count": imp_fail}, f)
PY
  IMP_RC=$?
  if [[ -f "$TMP_WORK/imp_result.json" ]]; then
    IMP_P="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/imp_result.json" 2>/dev/null || echo 0)"
    IMP_F="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/imp_result.json" 2>/dev/null || echo 1)"
    P_COUNT=$((P_COUNT + IMP_P))
    F_COUNT=$((F_COUNT + IMP_F))
  elif [[ "$IMP_RC" -ne 0 ]]; then
    echo "FAIL impeccable_harness_crashed rc=$IMP_RC"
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
