#!/usr/bin/env bash
# verify_talent_prereq.sh — Verify issue #401 (DBC PrereqRank 0-based index -> req points = rank+1).
#
# Env:
#   PORT          loopback preview port (default 19160; accepts ANY integer
#                 1024..65535 except 8123; refuses <1024, 8123, non-integers, and
#                 an occupied port when self-starting a preview).
#   DSN           PostgreSQL DSN (default prod oracle_v3_f1_b777b9da as user
#                 notthott over /var/run/postgresql). Always forced read-only
#                 via PGOPTIONS and DSN options='-c default_transaction_read_only=on'.
#   EXTERNAL_BASE optional read-only GET-only mode against an already-running
#                 server URL (no build, no preview spawn, no non-GET HTTP calls).
#   CHROME_BIN    Chromium binary for Playwright (default chromium-1260 path).
#   ICONS_DIR     icon sidecar dir (default /home/ian/notthott-icons).
#   TALENT_BG_DIR tree background sidecar dir (default
#                 /home/ian/notthott-artifacts/talent-tree-bg-71542).
#
# Prints PASS/FAIL lines then SUMMARY pass_count=N fail_count=M; exits 0 iff
# fail_count == 0. Trap kills ONLY the preview PID started by this script.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19160}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
TALENT_BG_DIR="${TALENT_BG_DIR:-/home/ian/notthott-artifacts/talent-tree-bg-71542}"
IMPECCABLE="${IMPECCABLE:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

# Universal port gate: integer >=1024 (<=65535), never 8123.
if ! [[ "$PORT" =~ ^[0-9]+$ ]]; then
  echo "FAIL refused_port port=$PORT reason=not_integer"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi
PORT_NUM=$((10#$PORT))
if [ "$PORT_NUM" -lt 1024 ] || [ "$PORT_NUM" -gt 65535 ] || [ "$PORT_NUM" -eq 8123 ]; then
  echo "FAIL refused_port port=$PORT reason=privileged_or_forbidden (allowed 1024..65535 except 8123)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

mkdir -p "${XDG_CACHE_HOME:-$HOME/.cache}"
TMP_WORK="$(mktemp -d "${XDG_CACHE_HOME:-$HOME/.cache}/verify-talent-prereq.XXXXXX")"
mkdir -p "$TMP_WORK/gotmp"
export GOTMPDIR="$TMP_WORK/gotmp"
SERVER_PID=""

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

P_COUNT=0
F_COUNT=0
report() {
  # report <ok:0|1> <name> [detail]
  if [ "$1" = "0" ]; then
    P_COUNT=$((P_COUNT + 1))
    echo "PASS $2${3:+ $3}"
  else
    F_COUNT=$((F_COUNT + 1))
    echo "FAIL $2${3:+ $3}"
  fi
}

if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Using EXTERNAL_BASE=$BASE_URL (read-only GET-only mode; no preview started)"
else
  if ss -tln 2>/dev/null | awk '{print $4}' | grep -qE "[:.]${PORT}$"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 2
  fi
  BASE_URL="http://127.0.0.1:${PORT}"
  echo "Building preview binary from $ROOT/head ..."
  if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
    echo "FAIL build_preview"
    echo "SUMMARY pass_count=0 fail_count=1"
    exit 1
  fi

  PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_TALENT_BG_DIR="$TALENT_BG_DIR" \
    "$TMP_WORK/notthott" serve --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" --icons-dir "$ICONS_DIR" \
    >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/talents" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then READY=1; break; fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_exited_early"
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

  # SQL proof: 65/65 prereq pairs satisfy PrereqRank == prereq max_rank - 1.
  SQL_OUT="$(psql "$DSN_RO" -X -At -c "
    WITH prereq AS (
      SELECT (p->>'talent_id') AS prereq_id, (p->>'rank')::int AS prank
      FROM public.statements s, jsonb_array_elements(s.value_json::jsonb) p
      WHERE s.kind='talent' AND s.property='prereq_talents' AND s.value_json::jsonb <> '[]'::jsonb
    ), maxr AS (
      SELECT entity_id, jsonb_array_length(value_json::jsonb) AS max_rank
      FROM public.statements WHERE kind='talent' AND property='spell_ranks'
    )
    SELECT COUNT(*), COUNT(*) FILTER (WHERE pr.prank = m.max_rank - 1)
    FROM prereq pr JOIN maxr m ON m.entity_id = pr.prereq_id;" 2>/dev/null || true)"
  if [[ "$SQL_OUT" == "65|65" ]]; then
    report 0 sql_prereq_rank_eq_maxrank_minus_1 "($SQL_OUT pairs)"
  else
    report 1 sql_prereq_rank_eq_maxrank_minus_1 "(got '$SQL_OUT', want 65|65)"
  fi
fi

# ---- SSR GET checks with Python html.parser ----
SSR_JSON="$TMP_WORK/ssr.json"
BASE_URL="$BASE_URL" SSR_JSON="$SSR_JSON" python3 - <<'PY'
import json, os, urllib.request
from html.parser import HTMLParser

base = os.environ["BASE_URL"]

class TalentParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.articles = {}
        self.arrows = []
        self.notice_count = 0
    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        cls = (a.get("class") or "").split()
        if tag == "article" and a.get("data-talent-id"):
            self.articles[a["data-talent-id"]] = a.get("data-rank")
        if "talent-arrow" in cls:
            self.arrows.append(a)
        if "data-planner-notice" in a:
            self.notice_count += 1

def fetch(path):
    with urllib.request.urlopen(base + path, timeout=20) as r:
        body = r.read().decode("utf-8")
    p = TalentParser()
    p.feed(body)
    return p, body

illegal, illegal_body = fetch("/talents/druid?b=921:1")
legal, _ = fetch("/talents/druid?b=761:1,921:1")
mage, _ = fetch("/talents/mage")
out = {
    "illegal_921_rank": illegal.articles.get("921"),
    "illegal_notice_count": illegal.notice_count,
    "legal_761_rank": legal.articles.get("761"),
    "legal_921_rank": legal.articles.get("921"),
    "mage_met_1": sum(1 for a in mage.arrows if a.get("data-met") == "1"),
    "mage_req_rank_0": sum(1 for a in mage.arrows if a.get("data-req-rank") == "0"),
}
with open(os.environ["SSR_JSON"], "w") as f:
    json.dump(out, f)
PY

if [[ -s "$SSR_JSON" ]]; then
  while IFS='=' read -r k v; do
    printf -v "$k" '%s' "$v"
  done < <(python3 -c "
import json
d = json.load(open('$SSR_JSON'))
print('SSR_921_BAD=' + str(d['illegal_921_rank']))
print('SSR_NOTICE_N=' + str(d['illegal_notice_count']))
print('SSR_761_OK=' + str(d['legal_761_rank']))
print('SSR_921_OK=' + str(d['legal_921_rank']))
print('MAGE_MET1=' + str(d['mage_met_1']))
print('MAGE_REQ0=' + str(d['mage_req_rank_0']))
")
  if [[ "$SSR_921_BAD" == "0" && "$SSR_NOTICE_N" -ge 1 ]]; then
    report 0 ssr_illegal_921_dropped_with_notice "(data-rank=$SSR_921_BAD notices=$SSR_NOTICE_N)"
  else
    report 1 ssr_illegal_921_dropped_with_notice "(data-rank=$SSR_921_BAD notices=$SSR_NOTICE_N)"
  fi
  if [[ "$SSR_761_OK" == "1" && "$SSR_921_OK" == "1" ]]; then
    report 0 ssr_legal_761_921_kept "(761=$SSR_761_OK 921=$SSR_921_OK)"
  else
    report 1 ssr_legal_761_921_kept "(761=$SSR_761_OK 921=$SSR_921_OK)"
  fi
  if [[ "$MAGE_MET1" -eq 0 && "$MAGE_REQ0" -eq 0 ]]; then
    report 0 ssr_mage_fresh_arrows_unmet_and_req_positive "(data-met=1 count=$MAGE_MET1, data-req-rank=0 count=$MAGE_REQ0)"
  else
    report 1 ssr_mage_fresh_arrows_unmet_and_req_positive "(data-met=1 count=$MAGE_MET1, data-req-rank=0 count=$MAGE_REQ0)"
  fi
else
  report 1 ssr_html_parser_probe "(no output JSON produced)"
fi

# ---- Real Chromium Playwright interaction + 12px floor + SSR/JS data-met parity ----
PW_OUT="$TMP_WORK/pw.json"
if /usr/bin/python3 -c 'import playwright' 2>/dev/null; then
  PW_RUNNER=(/usr/bin/python3 -)
elif command -v uv >/dev/null 2>&1; then
  PW_RUNNER=(uv run --with playwright python -)
else
  PW_RUNNER=()
fi

if [[ ${#PW_RUNNER[@]} -gt 0 ]]; then
  # /tmp tmpfs has usrquota and is currently over user quota; keep Chromium's
  # transient profile dir on the home ext4 filesystem (cleaned by trap).
  mkdir -p "$TMP_WORK/chrome-tmp"
  BASE_URL="$BASE_URL" CHROME_BIN="$CHROME_BIN" PW_OUT="$PW_OUT" TMPDIR="$TMP_WORK/chrome-tmp" "${PW_RUNNER[@]}" <<'PY'
import json, os
from playwright.sync_api import sync_playwright

base = os.environ["BASE_URL"]
chrome = os.environ["CHROME_BIN"]
res = {}

def rank(page, tid):
    return page.get_attribute(f'article[data-talent-id="{tid}"]', "data-rank")

with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=chrome, args=["--no-sandbox"])
    ctx = browser.new_context(viewport={"width": 1440, "height": 900})
    page = ctx.new_page()
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))

    # 1) Fresh druid: click Overgrowth without prereq -> stays 0; add 761 then 921 -> ('1','1').
    page.goto(base + "/talents/druid", wait_until="domcontentloaded")
    page.wait_for_selector('article[data-talent-id="921"]')
    page.locator('article[data-talent-id="921"] .ticon-wrap').click()
    page.mouse.move(2, 2)
    r_after_blocked = (rank(page, "761"), rank(page, "921"))
    page.locator('article[data-talent-id="761"] .ticon-wrap').click()
    page.mouse.move(2, 2)
    page.locator('article[data-talent-id="921"] .ticon-wrap').click()
    page.mouse.move(2, 2)
    r_after_prereq = (rank(page, "761"), rank(page, "921"))
    res["druid_click"] = {"after_overgrowth_only": list(r_after_blocked), "after_761_then_921": list(r_after_prereq)}

    # 2) From ?b=761:1,921:1 right-click 761 -> removal blocked by no-strand rule -> stays ('1','1').
    page.goto(base + "/talents/druid?b=761:1,921:1", wait_until="domcontentloaded")
    page.wait_for_selector('article[data-talent-id="761"]')
    before_rc = (rank(page, "761"), rank(page, "921"))
    page.locator('article[data-talent-id="761"] .ticon-wrap').click(button="right")
    page.mouse.move(2, 2)
    after_rc = (rank(page, "761"), rank(page, "921"))
    # JS recomputed arrow data-met on load must match Go SSR rule (prereq 761=1 >= req 1).
    arrow_met_pair = page.get_attribute('.talent-arrow[data-from="761"][data-to="921"]', "data-met")
    res["druid_rightclick"] = {"before": list(before_rc), "after": list(after_rc), "arrow_761_921_met": arrow_met_pair}

    # 3) Fresh mage: 0 met arrows at load; spend 5 Arcane tier-0 points then 1 in 85 -> 85->77 flips to 1.
    page.goto(base + "/talents/mage", wait_until="domcontentloaded")
    page.wait_for_selector('.talent-arrow[data-from="85"][data-to="77"]')
    met_at_load = page.locator('.talent-arrow[data-met="1"]').count()
    arrow85_before = page.get_attribute('.talent-arrow[data-from="85"][data-to="77"]', "data-met")
    # Spend points on tier-0 Arcane talents until 85 (tier 2) is unlocked (10 points below tier 2).
    tier0 = page.locator('article.talent-cell[data-tab-id="81"][data-tier="0"] .ticon-wrap')
    n_t0 = tier0.count()
    for i in range(40):
        spent_below = page.evaluate("""() => {
          return Array.from(document.querySelectorAll('article.talent-cell[data-tab-id="81"]'))
            .filter(e => parseInt(e.getAttribute('data-tier'),10) < 2)
            .reduce((s,e) => s + parseInt(e.getAttribute('data-rank')||'0',10), 0);
        }""")
        if spent_below >= 10:
            break
        tier0.nth(i % max(1, n_t0)).click()
        page.mouse.move(2, 2)
    page.locator('article[data-talent-id="85"] .ticon-wrap').click()
    page.mouse.move(2, 2)
    rank85_after = rank(page, "85")
    arrow85_after = page.get_attribute('.talent-arrow[data-from="85"][data-to="77"]', "data-met")
    res["mage_arrow"] = {"met_at_load": met_at_load, "arrow85_before": arrow85_before, "rank85_after": rank85_after, "arrow85_after": arrow85_after}

    # 4) 12px computed font floor on /talents/druid at 1440x900 and 390x844.
    res["fonts"] = {}
    for w, h in ((1440, 900), (390, 844)):
        page.set_viewport_size({"width": w, "height": h})
        page.goto(base + "/talents/druid", wait_until="domcontentloaded")
        bad = page.evaluate("""() => {
          const out = [];
          for (const el of document.querySelectorAll('main *')) {
            if (['SCRIPT','STYLE','NOSCRIPT'].includes(el.tagName)) continue;
            if (el.getClientRects().length === 0) continue;
            const px = parseFloat(getComputedStyle(el).fontSize);
            if (px < 12) out.push(el.tagName + ':' + px);
          }
          return out;
        }""")
        overflow = page.evaluate("() => document.documentElement.scrollWidth - window.innerWidth")
        res["fonts"][f"{w}x{h}"] = {"below_12px": len(bad), "sample": bad[:5], "overflow_x": overflow}
    res["pageerrors"] = errors
    browser.close()

with open(os.environ["PW_OUT"], "w") as f:
    json.dump(res, f)
PY

  if [[ -s "$PW_OUT" ]]; then
    while IFS='=' read -r k v; do
      printf -v "$k" '%s' "$v"
    done < <(python3 -c "
import json
d = json.load(open('$PW_OUT'))
dc = d['druid_click']
rc = d['druid_rightclick']
mg = d['mage_arrow']
print('PW_921_ONLY=' + ','.join(dc['after_overgrowth_only']))
print('PW_761_921=' + ','.join(dc['after_761_then_921']))
print('PW_RC_BEFORE=' + ','.join(rc['before']))
print('PW_RC_AFTER=' + ','.join(rc['after']))
print('PW_ARROW_PAIR_MET=' + str(rc['arrow_761_921_met']))
print('PW_MAGE_MET_LOAD=' + str(mg['met_at_load']))
print('PW_MAGE_85_BEFORE=' + str(mg['arrow85_before']))
print('PW_MAGE_85_RANK=' + str(mg['rank85_after']))
print('PW_MAGE_85_AFTER=' + str(mg['arrow85_after']))
print('PW_FONT_1440=' + str(d['fonts']['1440x900']['below_12px']))
print('PW_FONT_390=' + str(d['fonts']['390x844']['below_12px']))
print('PW_OVERFLOW_390=' + str(d['fonts']['390x844']['overflow_x']))
print('PW_ERRORS=' + str(len(d['pageerrors'])))
")
    if [[ "$PW_921_ONLY" == "0,0" ]]; then
      report 0 js_click_prereq_blocks_overgrowth "(pair 761,921 after Overgrowth click=($PW_921_ONLY))"
    else
      report 1 js_click_prereq_blocks_overgrowth "(pair 761,921 after Overgrowth click=($PW_921_ONLY))"
    fi
    if [[ "$PW_761_921" == "1,1" ]]; then
      report 0 js_click_prereq_then_dependent_allowed "(pair 761,921=($PW_761_921))"
    else
      report 1 js_click_prereq_then_dependent_allowed "(pair 761,921=($PW_761_921))"
    fi
    if [[ "$PW_RC_BEFORE" == "1,1" && "$PW_RC_AFTER" == "1,1" ]]; then
      report 0 js_rightclick_prereq_removal_blocked_no_strand "(before=($PW_RC_BEFORE) after=($PW_RC_AFTER), house no-strand rule)"
    else
      report 1 js_rightclick_prereq_removal_blocked_no_strand "(before=($PW_RC_BEFORE) after=($PW_RC_AFTER))"
    fi
    if [[ "$PW_MAGE_MET_LOAD" -eq 0 ]]; then
      report 0 js_mage_zero_met_arrows_at_load "(count=$PW_MAGE_MET_LOAD)"
    else
      report 1 js_mage_zero_met_arrows_at_load "(count=$PW_MAGE_MET_LOAD)"
    fi
    if [[ "$PW_MAGE_85_BEFORE" == "0" && "$PW_MAGE_85_RANK" == "1" && "$PW_MAGE_85_AFTER" == "1" ]]; then
      report 0 js_mage_arrow_flips_met_on_prereq_spend "(85 arrow $PW_MAGE_85_BEFORE -> $PW_MAGE_85_AFTER, rank85=$PW_MAGE_85_RANK)"
    else
      report 1 js_mage_arrow_flips_met_on_prereq_spend "(85 arrow $PW_MAGE_85_BEFORE -> $PW_MAGE_85_AFTER, rank85=$PW_MAGE_85_RANK)"
    fi
    if [[ "$PW_FONT_1440" -eq 0 && "$PW_FONT_390" -eq 0 && "$PW_OVERFLOW_390" -eq 0 && "$PW_ERRORS" -eq 0 ]]; then
      report 0 computed_font_floor_12px_and_clean_page "(below12 1440=$PW_FONT_1440 390=$PW_FONT_390 overflow390=$PW_OVERFLOW_390 pageerrors=$PW_ERRORS)"
    else
      report 1 computed_font_floor_12px_and_clean_page "(below12 1440=$PW_FONT_1440 390=$PW_FONT_390 overflow390=$PW_OVERFLOW_390 pageerrors=$PW_ERRORS)"
    fi
  else
    report 1 playwright_probe "(no JSON produced)"
  fi
else
  report 1 playwright_available "(neither /usr/bin/python3 playwright nor uv found)"
fi

# ---- impeccable detector at 1440x900 and 390x844 ----
# Use --cdp against our own Chromium (launched with --no-sandbox and an ext4
# user-data-dir/TMPDIR): impeccable's own sandboxed browser cannot create
# SingletonLock symlinks here, and /tmp tmpfs is over user quota. --cdp keeps
# exact viewport set by Playwright; --no-advisory suppresses copy-straggler notes.
IMP_KEEP="${XDG_CACHE_HOME:-$HOME/.cache}/talent-prereq-401-detector"
IMP_SUM_JSON="$TMP_WORK/imp-summary.json"
if [[ -x "$IMPECCABLE" && ${#PW_RUNNER[@]} -gt 0 ]]; then
  mkdir -p "$IMP_KEEP" "$IMP_KEEP/tmp"
  BASE_URL="$BASE_URL" CHROME_BIN="$CHROME_BIN" IMPECCABLE="$IMPECCABLE" \
    IMP_KEEP="$IMP_KEEP" IMP_SUM_JSON="$IMP_SUM_JSON" TMP_WORK="$TMP_WORK" TMPDIR="$TMP_WORK" \
    "${PW_RUNNER[@]}" <<'PY'
import json, os, shutil, subprocess, time
from playwright.sync_api import sync_playwright

base = os.environ["BASE_URL"]
chrome = os.environ["CHROME_BIN"]
imp = os.environ["IMPECCABLE"]
keep = os.environ["IMP_KEEP"]
ud = os.path.join(os.environ["TMP_WORK"], "imp-chrome-profile")
shutil.rmtree(ud, ignore_errors=True)
os.makedirs(ud, exist_ok=True)
proc = subprocess.Popen([
    chrome, "--headless", "--no-sandbox", "--disable-gpu",
    "--remote-debugging-port=0", f"--user-data-dir={ud}",
    "--window-size=1440,900", "about:blank",
], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
out = {}
try:
    port_file = os.path.join(ud, "DevToolsActivePort")
    port = None
    for _ in range(50):
        if os.path.exists(port_file):
            txt = open(port_file).read().splitlines()
            if txt and txt[0].strip():
                port = int(txt[0].strip())
                break
        time.sleep(0.1)
    if not port:
        raise RuntimeError("DevToolsActivePort not written")
    with sync_playwright() as pw:
        b = None
        for _ in range(20):
            try:
                b = pw.chromium.connect_over_cdp(f"http://127.0.0.1:{port}")
                break
            except Exception:
                time.sleep(0.25)
        page = b.contexts[0].pages[0]
        for w, h in ((1440, 900), (390, 844)):
            vp = f"{w}x{h}"
            page.set_viewport_size({"width": w, "height": h})
            page.goto(base + "/talents/druid", wait_until="networkidle")
            page.set_viewport_size({"width": w, "height": h})
            size = page.evaluate("() => [window.innerWidth, window.innerHeight]")
            r = subprocess.run(
                [imp, "detect", "--cdp", str(port), "--target", "/talents/druid", "--json", "--no-advisory"],
                capture_output=True, text=True, timeout=120,
            )
            findings = json.loads(r.stdout) if r.stdout.strip() else []
            with open(os.path.join(keep, f"imp-{vp}.json"), "w") as f:
                json.dump(findings, f, indent=2)
            out[vp] = {
                "rc": r.returncode, "count": len(findings),
                "inner": size, "stderr_tail": r.stderr.strip()[-240:],
            }
finally:
    proc.terminate()
    try:
        proc.wait(timeout=5)
    except Exception:
        proc.kill()
        proc.wait(timeout=5)

with open(os.environ["IMP_SUM_JSON"], "w") as f:
    json.dump(out, f)
PY

  if [[ -s "$IMP_SUM_JSON" ]]; then
    for VP in 1440x900 390x844; do
      IMP_LINE="$(python3 -c "
import json
d = json.load(open('$IMP_SUM_JSON')).get('$VP', {})
print(str(d.get('rc', 1)) + ' ' + str(d.get('count', -1)) + ' inner=' + str(d.get('inner')) + ' ' + d.get('stderr_tail', '')[:120].replace(chr(10), ' '))
")"
      set -- $IMP_LINE
      IMP_RC="$1"; IMP_N="$2"; shift 2
      if [[ "$IMP_RC" == "0" && "$IMP_N" == "0" ]]; then
        report 0 impeccable_detector_clean "(viewport=$VP findings=$IMP_N $*)"
      else
        report 1 impeccable_detector_clean "(viewport=$VP rc=$IMP_RC findings=$IMP_N $*)"
      fi
    done
  else
    report 1 impeccable_detector_probe "(no summary JSON produced)"
  fi
else
  report 1 impeccable_binary "(not executable or no Playwright runner: $IMPECCABLE)"
fi

echo "SUMMARY pass_count=$P_COUNT fail_count=$F_COUNT"
if [ "$F_COUNT" -eq 0 ]; then
  exit 0
fi
exit 1
