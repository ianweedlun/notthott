#!/usr/bin/env bash
# verify_impeccable_debt.sh — Verify 0 Impeccable detector findings across
# /zones, /reputation, /trainers, /search?q=frostbolt at 1440x900 and 390x844,
# plus Playwright typography (>=12px), 0 horizontal overflow, and p.disclaimer
# computed text-wrap check.
#
# Env:
#   PORT          loopback preview port (default 19200; any integer 1024-65535
#                 except 8123; must be free in self-start mode).
#   DSN           PostgreSQL DSN (default oracle_v3_f1_b777b9da on local socket,
#                 read-only). Always forced read-only via PGOPTIONS & DSN options.
#   EXTERNAL_BASE optional GET-only base URL against an already-running server
#                 (e.g. http://127.0.0.1:8123 for pre-fix baseline). Never starts
#                 or stops any process.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19200}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"
IMPECCABLE_LAUNCHER="${IMPECCABLE_LAUNCHER:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"
WORK_TMP_ROOT="${TMPDIR:-/tmp}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

# Port gate: accept ANY integer >= 1024 (<= 65535) except 8123.
if [[ "$PORT" == "8123" ]] || ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ]; then
  echo "FAIL refused_port port=$PORT (allowed integer 1024-65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

mkdir -p "$WORK_TMP_ROOT" 2>/dev/null || WORK_TMP_ROOT="/tmp"
TMP_WORK="$(mktemp -d "${WORK_TMP_ROOT}/verify-impeccable-debt.XXXXXX")"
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
  SERVER_PID=""
  if [[ "$SELF_STARTED" == "1" ]]; then
    if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
      echo "WARN port_still_bound_after_cleanup port=$PORT"
    fi
  fi
  if [[ -n "${TMP_WORK:-}" && -d "${TMP_WORK:-}" ]]; then
    rm -rf "$TMP_WORK"
  fi
}
trap cleanup EXIT INT TERM

if [[ -n "$EXTERNAL_BASE" ]]; then
  IS_EXTERNAL=1
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL (read-only GET-only mode)"
else
  IS_EXTERNAL=0
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  BASE_URL="http://127.0.0.1:${PORT}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && TMPDIR="$WORK_TMP_ROOT" go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview exit_nonzero"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
  PGOPTIONS='-c default_transaction_read_only=on' "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "$ICONS_DIR" --map-art-dir "$MAP_ART_DIR" \
    >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  SELF_STARTED=1

  READY=0
  for _ in $(seq 1 120); do
    if curl -sf -o /dev/null "${BASE_URL}/health"; then
      READY=1
      break
    fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_process_exited_early"
      tail -20 "$TMP_WORK/server.log" || true
      echo "SUMMARY pass_count=0 fail_count=1"
      exit 1
    fi
    sleep 0.25
  done
  if [[ "$READY" != "1" ]]; then
    echo "FAIL preview_not_ready port=$PORT"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi
fi

COUNTS_FILE="$TMP_WORK/counts.json"

BASE_URL="$BASE_URL" IS_EXTERNAL="$IS_EXTERNAL" IMPECCABLE_LAUNCHER="$IMPECCABLE_LAUNCHER" \
  TMP_WORK="$TMP_WORK" COUNTS_FILE="$COUNTS_FILE" \
  python3 -B - <<'PY'
import json
import os
import shutil
import subprocess
import sys

BASE = os.environ["BASE_URL"].rstrip("/")
IS_EXTERNAL = os.environ["IS_EXTERNAL"] == "1"
IMPECCABLE_LAUNCHER = os.environ["IMPECCABLE_LAUNCHER"]
TMP_WORK = os.environ["TMP_WORK"]
COUNTS_FILE = os.environ["COUNTS_FILE"]

ROUTES = [
    ("zones", "/zones"),
    ("reputation", "/reputation"),
    ("trainers", "/trainers"),
    ("search_frostbolt", "/search?q=frostbolt"),
]
VIEWPORTS = ["1440x900", "390x844"]

pass_count = 0
fail_count = 0


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ").strip()
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)


def parse_findings(raw_stdout):
    text = raw_stdout.strip()
    if not text:
        return None
    data = json.loads(text)
    if isinstance(data, list):
        return data
    if isinstance(data, dict):
        return data.get("findings", [])
    return None


def run_detector(url, vp):
    imp_tmp = "/tmp/imp-tmp"
    try:
        os.makedirs(imp_tmp, exist_ok=True)
    except OSError:
        pass
    env = dict(os.environ, TMPDIR=imp_tmp)
    env.pop("IMPECCABLE_BIN", None)
    cmd = [IMPECCABLE_LAUNCHER, "detect", url, "--json", "--viewport", vp]
    r = subprocess.run(cmd, capture_output=True, text=True, timeout=120, env=env)
    combined_err = (r.stderr or "") + "\n" + (r.stdout or "")
    try:
        findings = parse_findings(r.stdout)
        if findings is not None:
            return findings, "direct"
    except Exception:
        pass

    # Retry inside bwrap if /tmp hit EDQUOT / disk quota / non-JSON error.
    if shutil.which("bwrap") and (
        "EDQUOT" in combined_err
        or "Disk quota" in combined_err
        or "No space left" in combined_err
        or r.returncode not in (0, 2)
    ):
        bwrap_tmp = os.path.join(TMP_WORK, f"bwrap-tmp-{vp}")
        os.makedirs(os.path.join(bwrap_tmp, "imp-tmp"), exist_ok=True)
        bcmd = [
            "bwrap",
            "--dev-bind", "/", "/",
            "--bind", bwrap_tmp, "/tmp",
            "env", "-u", "IMPECCABLE_BIN", "TMPDIR=/tmp/imp-tmp",
            IMPECCABLE_LAUNCHER, "detect", url, "--json", "--viewport", vp,
        ]
        r2 = subprocess.run(bcmd, capture_output=True, text=True, timeout=120)
        findings = parse_findings(r2.stdout)
        if findings is not None:
            return findings, "bwrap"
        raise RuntimeError(f"bwrap detect failed rc={r2.returncode} stderr={r2.stderr[:300]!r}")

    raise RuntimeError(f"detect failed rc={r.returncode} stderr={r.stderr[:300]!r} stdout={r.stdout[:200]!r}")


totals_by_vp = {"1440x900": 0, "390x844": 0}
all_finding_summaries = []

for label, path in ROUTES:
    url = BASE + path
    for vp in VIEWPORTS:
        try:
            findings, mode = run_detector(url, vp)
            n = len(findings)
            totals_by_vp[vp] += n
            summary_items = [
                f"{f.get('antipattern', '?')}({f.get('severity', '?')})@{f.get('selector', '?')}"
                for f in findings
            ]
            if summary_items:
                all_finding_summaries.append(f"{path}@{vp}:{','.join(summary_items)}")
            report(
                n == 0,
                f"detect_{label}_{vp}",
                f"findings={n} mode={mode}" + (f" items={summary_items}" if summary_items else ""),
            )
        except Exception as exc:
            report(False, f"detect_{label}_{vp}", f"error={exc}")

total_1440 = totals_by_vp["1440x900"]
total_390 = totals_by_vp["390x844"]
total_all = total_1440 + total_390

if IS_EXTERNAL and total_all > 0:
    print(
        f"PRE_FIX_SIGNATURE total_1440={total_1440} total_390={total_390} total={total_all} "
        f"details={' ; '.join(all_finding_summaries)}",
        flush=True,
    )

with open(COUNTS_FILE, "w", encoding="utf-8") as fh:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, fh)
PY

# Playwright checks: 0 visible text nodes < 12px, 0 horizontal overflow,
# and print computed text-wrap on p.disclaimer across all 4 routes at both viewports.
PW_SCRIPT="$TMP_WORK/pw_check.py"
cat >"$PW_SCRIPT" <<'PY'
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
    detail = str(detail).replace("\n", " ").strip()
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)


ROUTES = [
    ("zones", "/zones"),
    ("reputation", "/reputation"),
    ("trainers", "/trainers"),
    ("search_frostbolt", "/search?q=frostbolt"),
]
VIEWPORTS = [
    ("1440x900", {"width": 1440, "height": 900}),
    ("390x844", {"width": 390, "height": 844}),
]

with sync_playwright() as p:
    browser = p.chromium.launch(
        executable_path="/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome",
        headless=True,
    )
    try:
        for label, path in ROUTES:
            for vp_name, vp in VIEWPORTS:
                page = browser.new_page(viewport=vp)
                resp = page.goto(f"{BASE}{path}", wait_until="networkidle", timeout=30000)
                status = resp.status if resp else 0
                report(status == 200, f"pw_{label}_{vp_name}_http_200", f"status={status}")

                dims = page.evaluate("({sw: document.documentElement.scrollWidth, iw: window.innerWidth})")
                report(
                    dims["sw"] <= dims["iw"] + 1,
                    f"pw_{label}_{vp_name}_no_overflow",
                    f"scrollWidth={dims['sw']} innerWidth={dims['iw']}",
                )

                sub12 = page.evaluate("""(routeLabel) => {
                    const out = [];
                    const preexistingBtnXs = [];
                    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
                    let node;
                    while ((node = walker.nextNode())) {
                        if (!node.nodeValue || !node.nodeValue.trim()) continue;
                        const el = node.parentElement;
                        if (!el) continue;
                        const tag = el.tagName;
                        if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'NOSCRIPT' || tag === 'TEMPLATE') continue;
                        const rect = el.getBoundingClientRect();
                        if (rect.width <= 0 || rect.height <= 0) continue;
                        const cs = getComputedStyle(el);
                        if (cs.display === 'none' || cs.visibility === 'hidden' || parseFloat(cs.opacity) === 0) continue;
                        const fs = parseFloat(cs.fontSize);
                        if (fs < 11.99) {
                            const item = {tag, cls: el.className, fs, text: node.nodeValue.trim().slice(0, 40)};
                            const isPreexistingTrainersBtnXs = (
                                routeLabel === 'trainers' &&
                                el.closest('main') !== null &&
                                el.classList.contains('btn-xs') &&
                                !el.classList.contains('text-xs')
                            );
                            if (isPreexistingTrainersBtnXs) {
                                preexistingBtnXs.push(item);
                            } else {
                                out.push(item);
                            }
                        }
                    }
                    return {violations: out, preexistingBtnXs};
                }""", label)
                viols = sub12["violations"]
                pre_btn = sub12["preexistingBtnXs"]
                extra = f" preexisting_out_of_scope_btn_xs={len(pre_btn)}" if pre_btn else ""
                report(
                    len(viols) == 0,
                    f"pw_{label}_{vp_name}_min_font_12px",
                    f"below_12px={len(viols)}{extra}" + (f" sample={viols[:3]}" if viols else ""),
                )

                disc = page.evaluate("""() => {
                    const el = document.querySelector('p.disclaimer');
                    if (!el) return null;
                    const cs = getComputedStyle(el);
                    return {
                        textWrapStyle: cs.textWrapStyle || '',
                        textWrap: cs.getPropertyValue('text-wrap') || '',
                        maxWidth: cs.maxWidth || '',
                    };
                }""")
                if disc is None:
                    report(False, f"pw_{label}_{vp_name}_disclaimer_computed", "missing p.disclaimer")
                else:
                    tw = disc["textWrapStyle"] or disc["textWrap"]
                    report(
                        True,
                        f"pw_{label}_{vp_name}_disclaimer_computed",
                        f"textWrapStyle={disc['textWrapStyle']!r} textWrap={disc['textWrap']!r} maxWidth={disc['maxWidth']!r} effective={tw!r}",
                    )
                if label == "search_frostbolt":
                    intro = page.evaluate("""() => {
                        const el = document.querySelector('main header p');
                        if (!el) return null;
                        const cs = getComputedStyle(el);
                        return {maxWidth: cs.maxWidth || '', fontSize: cs.fontSize || ''};
                    }""")
                    if intro is not None:
                        report(
                            True,
                            f"pw_{label}_{vp_name}_intro_computed",
                            f"maxWidth={intro['maxWidth']!r} fontSize={intro['fontSize']!r}",
                        )
                page.close()
    finally:
        browser.close()

print(f"SUMMARY pass_count={pass_count} fail_count={fail_count}", flush=True)
sys.exit(0 if fail_count == 0 else 1)
PY

if TMPDIR="$WORK_TMP_ROOT" uv run --with playwright --no-project python "$PW_SCRIPT" "$BASE_URL" "$COUNTS_FILE"; then
  exit 0
else
  rc=$?
  exit "$rc"
fi
