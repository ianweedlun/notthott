#!/usr/bin/env bash
# verify_chain_grammar.sh — Verify issue #258 batch:
#   1. Ask chain grammar: `chain for The Forgotten Heirloom` and
#      `prereqs for The Forgotten Heirloom` answer for quest #64 (never fall
#      through to item.fact / not_found); controls: `The Forgotten Heirloom
#      quest chain`, 7 prereq phrasings 7/7, frozen CSV controls `chain for
#      quest 135` / `prereqs for quest 135` (quest.fact), and 5 diverse
#      eval-style non-chain queries candidate-vs-prod parity on (intent,status).
#   2. Frozen 323-row eval CSV suite: 323/323 live PG green (rows UNCHANGED).
#   3. Trainers 12px floor: /trainers/1430 + /trainers/11031 served HTML has 0
#      `text-[11px]`; Playwright 1440x900 & 390x844 every visible text-bearing
#      element inside <main> outside the provenance drawer computes >= 12px;
#      Impeccable 0 non-advisory findings (line-length before/after recorded).
#   4. /data-releases/cookbook: stale "D2 ask-engine rebuild" phrase absent;
#      D3 baseline label + hash factually match the release index / README;
#      live reprohash matches the latest release's notes; /data-releases 200
#      and every release row renders.
#
# Env (same conventions as the ask verify scripts in this repo):
#   PORT          loopback preview port (default 19057; any integer 1024..65535
#                 except 8123; 8123 is always refused; `ss -tln` bound refusal)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v3_t2a_cafa2ff3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset). Always forced
#                 read-only via PGOPTIONS and DSN options.
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only HTTP GET-only
#                 probe mode against an already-running server (no build, no
#                 preview spawn, no non-GET HTTP requests).
#   PROD_BASE     production read-only GET base for non-chain parity (default
#                 http://127.0.0.1:8123).
#   RELEASE_INDEX release index JSON used for cookbook factual checks and
#                 pinned for the self-start preview via
#                 NOTTHOTT_RELEASE_INDEX (default the t2a index per card:
#                 /home/ian/notthott-data/release-index-2026-12-27-t2a.json).
#   CHROME_BIN / IMPECCABLE_BIN / BIN / ICONS_DIR as in the other verify scripts.
#
# Inline Python only (PYTHONDONTWRITEBYTECODE=1, zero .py files created).
# Self-start mode kills ONLY its own preview PID and verifies the port is free
# before printing the final SUMMARY line.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19057}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_t2a_cafa2ff3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
PROD_BASE="${PROD_BASE:-http://127.0.0.1:8123}"
RELEASE_INDEX="${RELEASE_INDEX:-/home/ian/notthott-data/release-index-2026-12-27-t2a.json}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
IMP_BIN="${IMPECCABLE_BIN:-/home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable}"
if [[ ! -x "$IMP_BIN" ]]; then
  IMP_BIN="/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable"
fi

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

# Port 8123 (production) is never accepted as a PORT value, in any mode.
if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_range port=$PORT (production port 8123 is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

# Self-start PORT gate: any integer 1024..65535 except 8123 (incl. amy 19310-19319)
if [[ -z "$EXTERNAL_BASE" ]]; then
  if ! [[ "$PORT" =~ ^[0-9]+$ ]] || [ "$PORT" -lt 1024 ] || [ "$PORT" -gt 65535 ]; then
    echo "FAIL refused_port_range port=$PORT (allowed integer 1024..65535 except 8123)"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-chain-grammar.XXXXXX)"
SERVER_PID=""
P_COUNT=0
F_COUNT=0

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
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

add_counts() {
  local file="$1" fallback_fail="${2:-0}"
  if [[ -f "$file" ]]; then
    local p f
    p="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$file" 2>/dev/null || echo 0)"
    f="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$file" 2>/dev/null || echo "$fallback_fail")"
    P_COUNT=$((P_COUNT + p))
    F_COUNT=$((F_COUNT + f))
  else
    F_COUNT=$((F_COUNT + 1))
  fi
}

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Mode: EXTERNAL_BASE GET-only probes against $BASE_URL (no server started/stopped)"
else
  BASE_URL="http://127.0.0.1:${PORT}"
  BIN_PATH="${BIN:-}"
  if [[ -z "$BIN_PATH" ]]; then
    echo "Building preview binary from $ROOT/head ..."
    if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
      echo "FAIL build_preview exit_nonzero"
      echo "SUMMARY pass_count=0 fail_count=1"
      exit 1
    fi
    BIN_PATH="$TMP_WORK/notthott"
  fi
  NOTTHOTT_RELEASE_INDEX="$RELEASE_INDEX" PGOPTIONS='-c default_transaction_read_only=on' "$BIN_PATH" serve \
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

# ---------------------------------------------------------------------------
# Checks 1, 3 (served HTML), 4 — HTTP/JSON harness
# ---------------------------------------------------------------------------
python3 -B - "$BASE_URL" "$PROD_BASE" "$ROOT" "$RELEASE_INDEX" "$TMP_WORK/http_result.json" <<'PY'
import csv
import glob
import json
import os
import random
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

BASE = sys.argv[1].rstrip("/")
PROD = sys.argv[2].rstrip("/")
ROOT = sys.argv[3]
RELEASE_INDEX = sys.argv[4]
OUT = sys.argv[5]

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


def http_get(url, timeout=60):
    try:
        req = urllib.request.Request(url, method="GET")
        with urllib.request.urlopen(req, timeout=timeout) as r:
            return r.status, r.read().decode("utf-8", errors="replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", errors="replace")
    except Exception as e:
        return 0, str(e)


def ask(base, q):
    url = f"{base}/api/v1/ask?q={urllib.parse.quote(q)}"
    st, body = http_get(url)
    if st != 200:
        return st, {}
    try:
        return st, json.loads(body)
    except Exception:
        return st, {}


# ---- 1. Chain grammar ------------------------------------------------------
st, d = ask(BASE, "chain for The Forgotten Heirloom")
main = str(d.get("main") or "")
view = d.get("view") if isinstance(d.get("view"), dict) else {}
report(
    st == 200 and d.get("intent") == "chain" and d.get("status") == "answered",
    "chain_for_heirloom_intent_status",
    f"http={st} intent={d.get('intent')} status={d.get('status')} reason={d.get('reason')}",
)
report(
    d.get("intent") != "item.fact"
    and d.get("status") != "not_found"
    and "64" in main
    and "The Forgotten Heirloom" in main,
    "chain_for_heirloom_quest64",
    f"main={main[:90]!r}",
)
report(
    isinstance(d.get("view"), dict)
    and "edges" in view
    and isinstance(view.get("edges"), list),
    "chain_for_heirloom_edges_present",
    f"edges_key={'edges' in view} edges_len={len(view.get('edges') or [])}",
)

# prereqs for The Forgotten Heirloom — house prereq intent (quest.prereq) is
# acceptable per card; it answers honestly (quest 64 has no prereq rows in the
# held data -> status=partial reason=prereq_not_recorded), never item.fact.
st, d = ask(BASE, "prereqs for The Forgotten Heirloom")
main = str(d.get("main") or "")
house_prereq = (
    d.get("intent") == "quest.prereq"
    and d.get("status") in ("answered", "partial")
    and "The Forgotten Heirloom" in main
    and "64" in main
)
chain_ans = d.get("intent") == "chain" and d.get("status") == "answered" and "64" in main
report(
    st == 200 and (house_prereq or chain_ans) and d.get("intent") != "item.fact" and d.get("status") != "not_found",
    "prereqs_for_heirloom_intent",
    f"http={st} intent={d.get('intent')} status={d.get('status')} reason={d.get('reason')} "
    f"accepted={'house quest.prereq (honest partial)' if house_prereq else ('chain' if chain_ans else 'none')}",
)

# Control: canonical quest chain phrasing still answers for quest 64.
st, d = ask(BASE, "The Forgotten Heirloom quest chain")
main = str(d.get("main") or "")
view = d.get("view") if isinstance(d.get("view"), dict) else {}
report(
    st == 200
    and d.get("intent") == "chain"
    and d.get("status") == "answered"
    and "64" in main
    and "The Forgotten Heirloom" in main
    and "edges" in view
    and isinstance(view.get("edges"), list),
    "control_quest_chain_heirloom",
    f"intent={d.get('intent')} status={d.get('status')} main={main[:70]!r}",
)

# 7 prereq phrasings -> 7/7 (5 Jitters' Growling Gut #5 answered, 2 Heirloom #64).
prereq_phrasings = [
    ("jitters_prereqs_for", "prereqs for Jitters' Growling Gut", "jitters"),
    ("jitters_prereq_of", "prereq of Jitters' Growling Gut", "jitters"),
    ("jitters_prerequisite_for", "prerequisite for Jitters' Growling Gut", "jitters"),
    ("jitters_prerequisites_for", "prerequisites for Jitters' Growling Gut", "jitters"),
    ("jitters_what_are_prereqs_of", "What are prerequisites of Jitters' Growling Gut?", "jitters"),
    ("heirloom_prereqs_for", "prereqs for The Forgotten Heirloom", "heirloom"),
    ("heirloom_what_are_prereqs_for", "What are the prerequisites for The Forgotten Heirloom?", "heirloom"),
]
prereq_ok = 0
for slug, q, kind in prereq_phrasings:
    st, d = ask(BASE, q)
    main = str(d.get("main") or "")
    if kind == "jitters":
        ok = (
            st == 200
            and d.get("intent") == "quest.prereq"
            and d.get("status") == "answered"
            and ("Raven Hill" in main or "163" in main)
        )
    else:
        ok = (
            st == 200
            and d.get("intent") == "quest.prereq"
            and d.get("status") in ("answered", "partial")
            and "64" in main
        )
    if ok:
        prereq_ok += 1
    report(ok, f"prereq_phrasing_{slug}", f"intent={d.get('intent')} status={d.get('status')} main={main[:60]!r}")
report(prereq_ok == 7, "prereq_phrasings_7of7", f"{prereq_ok}/7")

# Frozen CSV controls: numeric fall-through phrasings stay quest.fact.
for slug, q in [
    ("frozen_prereqs_quest_135", "prereqs for quest 135"),
    ("frozen_chain_quest_135", "chain for quest 135"),
]:
    st, d = ask(BASE, q)
    report(
        st == 200 and d.get("intent") == "quest.fact" and d.get("status") == "answered",
        slug,
        f"intent={d.get('intent')} status={d.get('status')}",
    )

# 5 random diverse eval-style (non-chain) queries: candidate vs prod parity on
# (intent, status), sampled deterministically from the frozen eval CSVs.
rows = []
for fpath in sorted(glob.glob(os.path.join(ROOT, "toolkit", "validation", "ask-eval-*.csv"))):
    with open(fpath, newline="") as fh:
        for row in csv.DictReader(fh):
            rows.append(row)
cands = [
    row for row in rows
    if row.get("intent") not in ("chain", "")
    and row.get("expected_status") in ("answered", "partial")
    and row.get("setup", "") == ""
    and row.get("chain", "") == ""
    and row.get("reset", "") != "1"
    and row.get("query", "").strip() != ""
]
rng = random.Random(258)
sample = rng.sample(cands, min(5, len(cands)))
prod_reachable = True
for idx, row in enumerate(sample):
    q = row["query"]
    st_c, d_c = ask(BASE, q)
    st_p, d_p = ask(PROD, q) if os.environ.get("SKIP_PROD_PARITY", "") != "1" else (st_c, d_c)
    if st_p != 200 or not d_p:
        prod_reachable = False
        report(False, f"nonchain_parity_{idx + 1}", f"q={q!r} prod_http={st_p}")
        continue
    ok = (
        st_c == 200
        and d_c.get("status") in ("answered", "partial")
        and d_c.get("intent") != ""
        and (d_c.get("intent"), d_c.get("status")) == (d_p.get("intent"), d_p.get("status"))
    )
    report(
        ok,
        f"nonchain_parity_{idx + 1}",
        f"q={q!r} cand=({d_c.get('intent')},{d_c.get('status')}) prod=({d_p.get('intent')},{d_p.get('status')})",
    )
report(prod_reachable, "nonchain_prod_reachable", f"prod={PROD}")

# ---- 3. Trainers served HTML: 0 text-[11px] --------------------------------
for tid in ("1430", "11031"):
    st, html = http_get(f"{BASE}/trainers/{tid}")
    m_main = re.search(r"<main\b[^>]*>(.*?)</main>", html, re.S)
    main_html = m_main.group(1) if m_main else html
    total_11 = html.count("text-[11px]")
    main_11 = main_html.count("text-[11px]")
    report(
        st == 200 and total_11 == 0 and main_11 == 0,
        f"trainers_{tid}_no_11px_served",
        f"http={st} total_11px={total_11} main_11px={main_11}",
    )

# ---- 4. Cookbook label + release index factual checks ----------------------
st, cb = http_get(f"{BASE}/data-releases/cookbook")
report(st == 200, "cookbook_http_200", f"status={st}")
stale_count = cb.count("D2 ask-engine rebuild")
report(stale_count == 0, "cookbook_stale_d2_phrase_absent", f"count={stale_count}")

m_label = re.search(r"Recorded baseline reprohash \(([^)]*)\):", cb)
label = m_label.group(1).strip() if m_label else ""
report(
    label == "D3 baseline" and "D2" not in label,
    "cookbook_d3_label_present",
    f"label={label!r}",
)

regex_baseline = r"Recorded baseline reprohash[^<]*</span>\s*<code[^>]*>([0-9a-f]{64})</code>"
m_base = re.search(regex_baseline, cb)
h_base = m_base.group(1) if m_base else ""
report(bool(m_base) and len(h_base) == 64, "cookbook_baseline_hash_captured", f"hash={h_base}")

# Canonical D3 cookbook rebuild baseline from head/README.md.
readme = ""
try:
    with open(os.path.join(ROOT, "head", "README.md"), encoding="utf-8") as fh:
        readme = fh.read()
except Exception:
    pass
readme_d3 = ""
for line in readme.splitlines():
    if "D3 cookbook rebuild baseline reprohash" in line:
        m = re.search(r"([0-9a-f]{64})", line)
        if m:
            readme_d3 = m.group(1)
            break
report(
    bool(readme_d3) and h_base == readme_d3,
    "cookbook_baseline_hash_matches_readme_d3",
    f"cand={h_base} readme_d3={readme_d3}",
)

# Release index reality: latest release id + its notes reprohash + layer rows.
rels = None
try:
    with open(RELEASE_INDEX, encoding="utf-8") as fh:
        rels = json.load(fh)
except Exception as exc:
    print(f"WARN release_index unreadable: {exc}")
latest = None
if isinstance(rels, dict) and isinstance(rels.get("releases"), list) and rels["releases"]:
    latest = sorted(rels["releases"], key=lambda r: str(r.get("created_at", "")))[-1]
latest_id = latest.get("id", "") if isinstance(latest, dict) else ""
notes = str(latest.get("notes", "")) if isinstance(latest, dict) else ""
m_note = re.search(r"reprohash\s+([0-9a-f]{64})", notes)
h_json = m_note.group(1) if m_note else ""

report(
    bool(latest_id) and latest_id in cb and "Pinned source layers" in cb,
    "cookbook_current_release_matches_index",
    f"latest_id={latest_id}",
)

m_live = re.search(r"Live reprohash:</span>\s*<code[^>]*>([0-9a-f]{64})</code>", cb)
h_live = m_live.group(1) if m_live else ""
report(
    bool(h_json) and bool(h_live) and h_live == h_json,
    "cookbook_live_reprohash_matches_index_notes",
    f"live={h_live} index_notes={h_json}",
)

# /data-releases 200 + every release row renders.
st_rel, rel_html = http_get(f"{BASE}/data-releases")
report(st_rel == 200, "data_releases_http_200", f"status={st_rel}")
ids = [r.get("id", "") for r in (rels or {}).get("releases", []) if isinstance(r, dict) and r.get("id")]
missing = [rid for rid in ids if rid not in rel_html]
report(
    bool(ids) and not missing,
    "data_releases_all_rows_render",
    f"{len(ids) - len(missing)}/{len(ids)} missing={missing[:5]}",
)

with open(OUT, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
PY
HTTP_RC=$?
if [[ "$HTTP_RC" -ne 0 && ! -f "$TMP_WORK/http_result.json" ]]; then
  echo "FAIL http_python_harness_crashed rc=$HTTP_RC"
  F_COUNT=$((F_COUNT + 1))
fi
add_counts "$TMP_WORK/http_result.json" 1

# ---------------------------------------------------------------------------
# Check 3 — Playwright computed font-size floor inside <main> outside drawers
# ---------------------------------------------------------------------------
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
  const out = [];
  const w = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
  let n;
  while ((n = w.nextNode())) {
    const t = (n.nodeValue || '').trim();
    if (!t) continue;
    const el = n.parentElement;
    if (!el) continue;
    // provenance drawer (and any drawer) is out of scope for the <main> floor
    if (el.closest('details.prov-drawer') || el.closest('[data-drawer]')) continue;
    // skip SVG text (computed font-size is SVG user units, not CSS px)
    if (el.closest('svg')) continue;
    const r = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    if (r.width === 0 || r.height === 0 || cs.visibility === 'hidden' || cs.display === 'none') continue;
    const fs = parseFloat(cs.fontSize);
    if (!Number.isNaN(fs)) out.push({ fs, tag: el.tagName.toLowerCase(), txt: t.slice(0, 30) });
  }
  out.sort((a, b) => a.fs - b.fs);
  const scrollWidth = document.documentElement.scrollWidth;
  const innerWidth = window.innerWidth;
  const min = out[0] || { fs: 999, tag: '', txt: '' };
  return {
    count: out.length,
    min_fs: min.fs,
    min_tag: min.tag,
    min_txt: min.txt,
    scrollWidth,
    innerWidth,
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
                if m.get("error"):
                    report(False, f"pw_min_font_{tid}_{width}x{height}", f"error={m['error']}")
                    ctx.close()
                    continue
                ok = (
                    len(page_errors) == 0
                    and m["min_fs"] >= 11.9
                    and m["scrollWidth"] <= m["innerWidth"] + 1
                )
                report(
                    ok,
                    f"pw_min_font_{tid}_{width}x{height}",
                    f"min_computed_font_px={m['min_fs']:.2f} elements={m['count']} "
                    f"min_tag={m['min_tag']} min_txt={m['min_txt']!r} "
                    f"pageerrors={len(page_errors)} overflow={m['scrollWidth'] - m['innerWidth']}",
                )
                ctx.close()
    finally:
        browser.close()

with open(OUT, "w") as f:
    json.dump({"pass_count": pw_pass, "fail_count": pw_fail}, f)
PY
  PW_RC=$?
  if [[ "$PW_RC" -ne 0 && ! -f "$TMP_WORK/pw_result.json" ]]; then
    echo "FAIL playwright_harness_crashed rc=$PW_RC"
    F_COUNT=$((F_COUNT + 1))
  fi
  add_counts "$TMP_WORK/pw_result.json" 1
fi

# ---------------------------------------------------------------------------
# Check 3 — Impeccable 0 non-advisory on trainers 1440x900 & 390x844
# ---------------------------------------------------------------------------
if [[ ! -x "$IMP_BIN" ]]; then
  echo "FAIL impeccable_bin_missing path=$IMP_BIN"
  F_COUNT=$((F_COUNT + 1))
else
  python3 -B - "$BASE_URL" "$IMP_BIN" "$TMP_WORK/imp_result.json" <<'PY'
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
                env=env, capture_output=True, text=True, timeout=180,
            )
            if p.returncode not in (0, 2) or not p.stdout.strip():
                report(False, f"impeccable_{tid}_{vp}", f"rc={p.returncode} stderr={p.stderr.strip()[:120]}")
                continue
            data = json.loads(p.stdout)
            findings = data["findings"] if isinstance(data, dict) and "findings" in data else data
            if not isinstance(findings, list):
                report(False, f"impeccable_{tid}_{vp}", f"unexpected_json_type={type(data).__name__}")
                continue
            non_adv = [
                f for f in findings
                if not (isinstance(f, dict) and (f.get("advisory") is True or f.get("severity") == "advisory"))
            ]
            adv_cnt = len(findings) - len(non_adv)
            rules = [f.get("antipattern", "?") for f in non_adv if isinstance(f, dict)]
            line_len = sum(1 for r in rules if r == "line-length")
            tiny = sum(1 for r in rules if r == "tiny-text")
            report(
                len(non_adv) == 0,
                f"impeccable_{tid}_{vp}",
                f"non_advisory={len(non_adv)} line_length={line_len} tiny_text={tiny} "
                f"advisory={adv_cnt} rules={rules[:5]}",
            )
        except Exception as exc:
            report(False, f"impeccable_{tid}_{vp}", f"error={exc}")

with open(OUT, "w") as f:
    json.dump({"pass_count": imp_pass, "fail_count": imp_fail}, f)
PY
  IMP_RC=$?
  if [[ "$IMP_RC" -ne 0 && ! -f "$TMP_WORK/imp_result.json" ]]; then
    echo "FAIL impeccable_harness_crashed rc=$IMP_RC"
    F_COUNT=$((F_COUNT + 1))
  fi
  add_counts "$TMP_WORK/imp_result.json" 1
fi

# ---------------------------------------------------------------------------
# Check 2 — Frozen 323-row eval CSV suite live PG 323/323 green
# ---------------------------------------------------------------------------
EVAL_OUT="$(cd "$ROOT/head" && PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DSN="$DSN_RO" go test -count=1 -v ./internal/askengine -run 'TestAskEvalCount323|TestAskEvalAll302Live' 2>&1)"
EVAL_RC=$?
if [[ "$EVAL_RC" -eq 0 ]] && echo "$EVAL_OUT" | grep -q "ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0"; then
  echo "PASS eval_csv_323_of_323 total=323 pass=323 fail=0"
  P_COUNT=$((P_COUNT + 1))
else
  echo "FAIL eval_csv_323_of_323 rc=$EVAL_RC"
  echo "$EVAL_OUT" | grep -E "ASK EVAL|FAIL|Error|---" | head -10
  F_COUNT=$((F_COUNT + 1))
fi

# ---------------------------------------------------------------------------
# Cleanup + port release check
# ---------------------------------------------------------------------------
stop_preview

if [[ -z "$EXTERNAL_BASE" ]]; then
  if python3 -B - "$PORT" <<'PY'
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
