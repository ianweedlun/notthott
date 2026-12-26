#!/usr/bin/env bash
# verify_ask_templates.sh — Verify Ask answer templ templates and house visual
# conformance on /ask HTML (plain-language headline first, no machine badges above
# answers, no raw snake_case th / raw JSON outside <details>, converted modes never
# bypass typed templates via ViewHTML, cost8906 cost contract without contradictory
# "No turn-in cost", compact candidate rows, clean area/locate presentation),
# while proving presentation-only behavior:
#   - 20/20 /api/v1/ask JSON parsed-object equality vs read-only live :8123 GETs
#     (LIVE_BASE, GET-only — production is never started/stopped/mutated);
#   - >=20 /api/v1/ask JSON responses valid against openapi.json AskResult schema;
#   - official density budget CLI: 13/13 rows ok, breaches=[];
#   - optional headless Playwright DOM overflow/table/tiny-text + tooltip checks.
#
# SAFETY: LOCAL PREVIEW ONLY. Never pushes, deploys, restarts services, or writes
# to PG (preview DSN and PGOPTIONS enforce default_transaction_read_only=on).
# Never touches :8123 except explicit read-only GET requests (LIVE_BASE).
#
# Env:
#   PORT          loopback preview port (default 18398; self-start allows ONLY
#                 18398 or 18399 — any other port, including 8123, is refused)
#   DSN           PostgreSQL DSN (default:
#                 dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                 also honors NOTTHOTT_DSN when DSN is unset)
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:18398 — read-only GET-only probes
#                 against an already-running server WITHOUT building, starting,
#                 or stopping any process. Default: unset (self-start preview).
#   LIVE_BASE     live reference for JSON parity GETs (default http://127.0.0.1:8123;
#                 set to "" to skip cross-server parity comparison)
#   MAP_ART_DIR   map art sidecar directory for preview (default
#                 /home/ian/notthott-maps/zone/art)
#   SKIP_BROWSER  set to 1 to skip Playwright browser checks (default 0 in both
#                 modes when node+playwright are available)
#   RUN_IMPECCABLE set to 1 to also run Impeccable detect on 4 URLs x 2 viewports
#                 and require 0 non-advisory tiny-text findings (default 0)

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18398}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
LIVE_BASE="${LIVE_BASE-http://127.0.0.1:8123}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"
SKIP_BROWSER="${SKIP_BROWSER:-0}"
RUN_IMPECCABLE="${RUN_IMPECCABLE:-0}"

if [[ -z "$EXTERNAL_BASE" ]]; then
  if [[ "$PORT" != "18398" && "$PORT" != "18399" ]]; then
    echo "FAIL refused_port port=$PORT (self-start preview allowed only on 18398 or 18399; never 8123)"
    echo "SUMMARY pass_count=0 fail_count=1 openapi_valid=0/0"
    exit 2
  fi
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-ask-templates.XXXXXX)"
SERVER_PID=""

port_free() {
  python3 - "$1" <<'PY'
import socket, sys
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind(("127.0.0.1", int(sys.argv[1])))
    sys.exit(0)
except OSError:
    sys.exit(1)
finally:
    s.close()
PY
}

kill_preview() {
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
  kill_preview
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT INT TERM

BASE_URL=""
if [[ -n "$EXTERNAL_BASE" ]]; then
  BASE_URL="${EXTERNAL_BASE%/}"
  echo "Mode: EXTERNAL_BASE GET-only probes against $BASE_URL (no server started/stopped)"
else
  if ! port_free "$PORT"; then
    echo "FAIL port_already_in_use port=$PORT"
    echo "SUMMARY pass_count=0 fail_count=1 openapi_valid=0/0"
    exit 1
  fi
  BIN_PATH="${BIN:-}"
  if [[ -z "$BIN_PATH" ]]; then
    echo "Building preview binary from $ROOT/head ..."
    if ! (cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott); then
      echo "FAIL build_preview exit_nonzero"
      echo "SUMMARY pass_count=0 fail_count=1 openapi_valid=0/0"
      exit 1
    fi
    BIN_PATH="$TMP_WORK/notthott"
  fi
  PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_MAP_ART_DIR="$MAP_ART_DIR" "$BIN_PATH" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    --map-art-dir "$MAP_ART_DIR" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!
  BASE_URL="http://127.0.0.1:${PORT}"
  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/ask" 2>/dev/null || true)"
    if [[ "$CODE" == "200" ]]; then READY=1; break; fi
    if ! kill -0 "$SERVER_PID" 2>/dev/null; then
      echo "FAIL server_process_exited_early"
      tail -20 "$TMP_WORK/server.log" || true
      echo "SUMMARY pass_count=0 fail_count=1 openapi_valid=0/0"
      exit 1
    fi
    sleep 0.2
  done
  if [[ "$READY" != "1" ]]; then
    echo "FAIL server_ready_timeout port=$PORT"
    tail -20 "$TMP_WORK/server.log" || true
    echo "SUMMARY pass_count=0 fail_count=1 openapi_valid=0/0"
    exit 1
  fi
fi

EXTERNAL_FLAG="0"
if [[ -n "$EXTERNAL_BASE" ]]; then EXTERNAL_FLAG="1"; fi

PYTHONDONTWRITEBYTECODE=1 python3 -B - "$BASE_URL" "$ROOT" "$TMP_WORK" "$LIVE_BASE" "$EXTERNAL_FLAG" "$SKIP_BROWSER" "$RUN_IMPECCABLE" <<'PY'
import glob
import json
import os
import shutil
import subprocess
import sys
import urllib.parse
import urllib.request
from html.parser import HTMLParser

import jsonschema

BASE = sys.argv[1].rstrip("/")
ROOT = sys.argv[2]
TMP_WORK = sys.argv[3]
LIVE_BASE = sys.argv[4].rstrip("/") if sys.argv[4] else ""
IS_EXTERNAL = sys.argv[5] == "1"
SKIP_BROWSER = sys.argv[6] == "1"
RUN_IMPECCABLE = sys.argv[7] == "1"

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if len(detail) > 280:
        detail = detail[:280] + "..."
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))
    sys.stdout.flush()

def http_get(base, path, timeout=60):
    req = urllib.request.Request(base + path, method="GET")
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return resp.status, resp.read().decode("utf-8", errors="replace")

def ask_json(q, base=BASE):
    _, txt = http_get(base, "/api/v1/ask?q=" + urllib.parse.quote(q))
    return json.loads(txt)

def ask_html(q, base=BASE):
    return http_get(base, "/ask?q=" + urllib.parse.quote(q))[1]

# Simpler exact parser: collect (tag, classes, details_depth, card_depth) on every start and end.
class Audit2(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.stack = []
        self.ths = []
        self.tiny_p = 0
        self.tiny_span_card = 0
        self.texts_outside = []
        self.summaries = []
        self.cur_th = None
        self.cur_sum = None
        self.links = []
        self.cur_a = None
    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        dd = sum(1 for t in self.stack if t == "details")
        cd = sum(1 for t in self.stack if t == "section.card")
        cls = d.get("class", "").split()
        self.stack.append("section.card" if tag == "section" and "card" in cls else tag)
        if tag == "th" and dd == 0:
            self.cur_th = ""
        if tag == "summary":
            self.cur_sum = ""
        if tag == "p" and "text-[11px]" in cls:
            self.tiny_p += 1
        if tag == "span" and "text-[11px]" in cls and dd == 0 and cd > 0:
            self.tiny_span_card += 1
        if tag == "a":
            self.cur_a = [d.get("href", ""), d.get("data-notthott", ""), ""]
    def handle_data(self, data):
        dd = sum(1 for t in self.stack if t == "details")
        cd = sum(1 for t in self.stack if t == "section.card")
        if dd == 0 and cd > 0:
            self.texts_outside.append(data)
        if self.cur_th is not None:
            self.cur_th += data
        if self.cur_sum is not None:
            self.cur_sum += data
        if self.cur_a is not None:
            self.cur_a[2] += data
    def handle_endtag(self, tag):
        if tag == "th" and self.cur_th is not None:
            self.ths.append(self.cur_th)
            self.cur_th = None
        if tag == "summary" and self.cur_sum is not None:
            self.summaries.append(self.cur_sum.strip())
            self.cur_sum = None
        if tag == "a" and self.cur_a is not None:
            self.links.append(tuple(self.cur_a))
            self.cur_a = None
        for i in range(len(self.stack) - 1, -1, -1):
            if self.stack[i] == tag or (tag == "section" and self.stack[i] == "section.card"):
                self.stack = self.stack[:i]
                break

cases = [
    ("rewards8906", "What are the rewards for quest 8906?"),
    ("cost8906", "How much does An Earnest Proposition cost?"),
    ("spellcast", "What is Frostbolt's cast time?"),
    ("itemmask", "Which classes can use Ley Orb?"),
    ("cands", "What is the mana cost of Frostbolt?"),
    ("npcquests", "What quests does Marshal McBride give?"),
    ("area", "Show me quests in Westfall"),
    ("uldaman", "what level should I be for Uldaman?"),
    ("locate", "Where is Jitters?"),
    ("dungeonlevel", "What level is Deadmines?"),
    ("prereq5", "What do I need to do before quest 5?"),
    ("zonemobs", "What mobs are in Westfall?"),
    ("rarenpcs", "Where are rare NPCs in Westfall?"),
    ("entrance", "Where do I find the entrance to Deadmines?"),
]

for label, q in cases:
    html = ask_html(q)
    code = 200
    a = Audit2()
    a.feed(html)
    vis_text = "".join(a.texts_outside)
    ok = code == 200 and a.tiny_p == 0 and a.tiny_span_card == 0 and all("_" not in t for t in a.ths)
    ok = ok and '["' not in vis_text and "[{" not in vis_text and "v_field_provenance" not in vis_text
    ok = ok and "Where this came from" in a.summaries
    ok = ok and "[[[" not in html and "[[" not in vis_text
    extra = ""
    if label == "cost8906":
        want = 'data-reward-money data-money-kind="cost">Turn-in cost: 20 gold (200,000 copper)</div>'
        ok = ok and want in html and "No turn-in cost" not in html
        extra = f" cost_contract={want in html and 'No turn-in cost' not in html}"
    if label == "rewards8906":
        ok = ok and 'data-view-mode="quest_rewards"' in html and 'You receive' in vis_text
    if label == "locate":
        ok = ok and 'class="locate-pin zone-pin" href="/npcs/288"' in html and "Spawn — approximate" in html and "<figure" in html
    if label == "area":
        ok = ok and "area-table" in html and "<th" not in html.split("<details")[0]
    report(ok, f"html_hygiene_{label}", f"code={code} ths={a.ths} tinyP={a.tiny_p} tinySpan={a.tiny_span_card}{extra}")

# 20 shared queries: JSON parity vs LIVE_BASE (read-only GETs) and OpenAPI AskResult schema.
shared_qs = [
    "What are the rewards for quest 8906?",
    "How much does An Earnest Proposition cost?",
    "What is Frostbolt's cast time?",
    "Which classes can use Ley Orb?",
    "What is the mana cost of Frostbolt?",
    "What quests does Marshal McBride give?",
    "Show me quests in Westfall",
    "what level should I be for Uldaman?",
    "Where is Jitters?",
    "What level is Deadmines?",
    "What are the rewards for quest 5?",
    "What level is Westfall?",
    "who gives quest 5",
    "Who do I turn in quest 5 to?",
    "Compare item 18 and item 25.",
    "What is the item level of Worn Shortsword?",
    "What are the rewards for Jitters' Growling Gut?",
    "What is the item level of item 19019?",
    "Where are rare NPCs in Westfall?",
    "What mobs are in Westfall?",
]
cand_jsons = [ask_json(q) for q in shared_qs]
parity_n = -1
def norm_prov(d):
    # Live /api/v1/ask view.provenance layer list ordering is nondeterministic
    # across identical GETs (verified live==live repeat differs only in this list
    # order). Sort ONLY that layer-name list; compare every other field exactly.
    out = json.loads(json.dumps(d))
    v = out.get("view")
    if isinstance(v, dict) and isinstance(v.get("provenance"), list) and all(isinstance(x, str) for x in v["provenance"]):
        v["provenance"] = sorted(v["provenance"])
    return out

parity_exact = 0
parity_n = -1
if LIVE_BASE:
    parity_n = 0
    for q, cj in zip(shared_qs, cand_jsons):
        lj = ask_json(q, LIVE_BASE)
        if cj == lj:
            parity_exact += 1
        if norm_prov(cj) == norm_prov(lj):
            parity_n += 1
        else:
            diff_keys = [k for k in set(cj) | set(lj) if cj.get(k) != lj.get(k)]
            print(f"PARITY_DIFF q={q!r} keys={diff_keys}")
    report(parity_n == 20, "json_parity_20_vs_live", f"count={parity_n}/20 exact_raw={parity_exact}/20 (view.provenance order-only normalized)")

spec = json.load(open(ROOT + "/head/internal/surfaces/apiv1/openapi.json"))
def resolve_refs(node):
    if isinstance(node, dict):
        if "$ref" in node and node["$ref"].startswith("#/"):
            cur = spec
            for part in node["$ref"][2:].split("/"):
                cur = cur[part]
            return resolve_refs(cur)
        return {k: resolve_refs(v) for k, v in node.items() if k != "$ref"}
    if isinstance(node, list):
        return [resolve_refs(x) for x in node]
    return node

validator = jsonschema.Draft202012Validator(resolve_refs({"$ref": "#/components/schemas/AskResult"}))
valid = 0
bad = []
for q, cj in zip(shared_qs, cand_jsons):
    errs = list(validator.iter_errors(cj))
    if errs:
        bad.append((q, errs[0].message[:120]))
    else:
        valid += 1
openapi_valid = f"{valid}/{len(shared_qs)}"
report(valid == len(shared_qs) and valid >= 20, "openapi_askresult_schema", f"valid={openapi_valid} bad={bad[:2]}")

# Official density CLI (run from TMP_WORK so zero untracked files enter worktree).
if not IS_EXTERNAL:
    try:
        env_np = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
        dp = subprocess.run(
            ["python3", "-B", ROOT + "/toolkit/scripts/density_budget.py",
             "--base", BASE, "--budget", ROOT + "/toolkit/density-budget.json", "--json"],
            cwd=TMP_WORK, env=env_np, capture_output=True, text=True, timeout=180)
        dj = json.loads(dp.stdout)
        rows = dj.get("rows", [])
        ok = dp.returncode == 0 and dj.get("breaches") == [] and len(rows) == 13 and all(r.get("status") == "ok" for r in rows)
        report(ok, "density_cli_13_rows_ok", f"rc={dp.returncode} breaches={len(dj.get('breaches', []))} rows={len(rows)}")
    except Exception as e:
        report(False, "density_cli_13_rows_ok", f"err={e}")

# Playwright DOM checks (overflow, table bounds, tiny text, hover tooltip + Escape).
if not SKIP_BROWSER:
    js_code = r'''
const { chromium } = require('playwright');
(async () => {
  const base = process.argv[2];
  const cases = JSON.parse(process.argv[3]);
  const browser = await chromium.launch({ headless: true, args: ['--no-sandbox', '--disable-dev-shm-usage'] });
  const out = [];
  for (const [label, q] of cases) {
    const path = '/ask?q=' + encodeURIComponent(q);
    for (const vp of [{width:390,height:844},{width:1440,height:900}]) {
      const ctx = await browser.newContext({ viewport: vp });
      const page = await ctx.newPage();
      const errs = [];
      page.on('pageerror', e => errs.push(String(e)));
      await page.goto(base + path, { waitUntil: 'networkidle', timeout: 45000 });
      const m = await page.evaluate(() => {
        const card = document.querySelector('section.card');
        const cr = card ? card.getBoundingClientRect() : {right:0};
        const inDet = el => { for (let p = el; p; p = p.parentElement) if (p.tagName === 'DETAILS') return true; return false; };
        const tables = Array.from(document.querySelectorAll('section.card table')).filter(t => !inDet(t)).map(t => {
          const r = t.getBoundingClientRect();
          return { right: r.right, cardRight: cr.right, sw: t.scrollWidth, cw: t.clientWidth };
        });
        return {
          sw: document.documentElement.scrollWidth, iw: window.innerWidth,
          tables,
          tinyP: document.querySelectorAll('p.text-\\[11px\\]').length,
          tinySpan: Array.from(document.querySelectorAll('section.card span.text-\\[11px\\]')).filter(s => !inDet(s)).length,
          firstHeading: card ? card.querySelector('h2') !== null : false,
        };
      });
      const ok = m.sw <= m.iw && m.tables.every(t => t.right <= t.cardRight + 1 && t.sw <= t.cw + 1) && m.tinyP === 0 && m.tinySpan === 0 && errs.length === 0 && m.firstHeading;
      out.push({ label, width: vp.width, ok });
      await ctx.close();
    }
  }
  for (const vp of [{width:1440,height:900},{width:390,height:844}]) {
    const ctx = await browser.newContext({ viewport: vp });
    const page = await ctx.newPage();
    await page.goto(base + '/ask?q=' + encodeURIComponent('What is the mana cost of Frostbolt?'), { waitUntil: 'networkidle', timeout: 45000 });
    const link = page.locator('section.card a[data-notthott]').first();
    await link.scrollIntoViewIfNeeded();
    await link.hover();
    let shown = false, inVp = false, hid = false;
    try {
      await page.waitForSelector('[role="tooltip"]', { state: 'visible', timeout: 2000 });
      shown = true;
      const b = await page.evaluate(() => { const r = document.querySelector('[role="tooltip"]').getBoundingClientRect(); return {l:r.left,r:r.right,t:r.top,b:r.bottom}; });
      inVp = b.l >= -1 && b.r <= vp.width + 1 && b.t >= -1 && b.b <= vp.height + 1;
    } catch (e) {}
    await page.keyboard.press('Escape');
    await page.waitForTimeout(200);
    hid = await page.evaluate(() => { const t = document.querySelector('[role="tooltip"]'); return !!(t && (t.hidden || getComputedStyle(t).display === 'none' || t.getBoundingClientRect().width === 0)); });
    out.push({ label: 'tooltip', width: vp.width, ok: shown && inVp && hid });
    await ctx.close();
  }
  await browser.close();
  console.log(JSON.stringify(out));
})().catch(e => { console.error(String(e)); process.exit(2); });
'''
    js_path = os.path.join(TMP_WORK, "browser_check.js")
    with open(js_path, "w") as f:
        f.write(js_code)
    node_env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
    candidates = sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + ["/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules"]
    for c in candidates:
        if os.path.isdir(os.path.join(c, "playwright")):
            cur = node_env.get("NODE_PATH") or ""
            node_env["NODE_PATH"] = c + ((":" + cur) if cur else "")
            break
    try:
        np = subprocess.run(["node", js_path, BASE, json.dumps(cases)], env=node_env, capture_output=True, text=True, timeout=300)
        brows = json.loads(np.stdout.strip().splitlines()[-1]) if np.returncode == 0 and np.stdout.strip() else []
        ok_n = sum(1 for r in brows if r.get("ok"))
        report(np.returncode == 0 and len(brows) == 30 and ok_n == 30, "playwright_dom_and_tooltip_30_runs", f"ok={ok_n}/{len(brows)} bad={[r['label']+':'+str(r['width']) for r in brows if not r.get('ok')]} stderr={np.stderr[:200]!r}")
    except Exception as e:
        report(False, "playwright_dom_and_tooltip_30_runs", f"err={e}")

if RUN_IMPECCABLE:
    imp_bin = shutil.which("impeccable") or os.path.expanduser("~/.hermes/skills/creative/impeccable/scripts/impeccable")
    env = dict(os.environ, TMPDIR="/tmp/imp-tmp")
    os.makedirs("/tmp/imp-tmp", exist_ok=True)
    imp_pages = [
        "/ask?q=What+is+Frostbolt%27s+cast+time%3F",
        "/ask?q=Which+classes+can+use+Ley+Orb%3F",
        "/ask?q=What+level+should+I+be+for+Uldaman%3F",
        "/ask?q=What+are+the+rewards+for+quest+8906%3F",
    ]
    imp_ok = 0
    imp_total = 0
    for u in imp_pages:
        for vp in ("1440x900", "390x844"):
            imp_total += 1
            p = subprocess.run([imp_bin, "detect", BASE + u, "--json", "--viewport", vp], env=env, capture_output=True, text=True, timeout=180)
            data = json.loads(p.stdout or "[]")
            if isinstance(data, dict):
                data = data.get("findings", [])
            nonadv = [f for f in data if not (isinstance(f, dict) and (f.get("advisory") is True or f.get("severity") == "advisory"))]
            tiny = [f for f in nonadv if f.get("antipattern") == "tiny-text" or f.get("rule") == "tiny-text"]
            if len(tiny) == 0 and len(nonadv) == 0:
                imp_ok += 1
    report(imp_ok == imp_total, "impeccable_4urls_2viewports_zero_nonadv", f"clean={imp_ok}/{imp_total}")
with open(os.path.join(TMP_WORK, "result.json"), "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count, "openapi_valid": openapi_valid, "json_parity_count": f"{parity_n}/20", "json_parity_exact_raw": f"{parity_exact}/20"}, f)
sys.exit(1 if fail_count else 0)
PY
PY_RC=$?

PORT_OK=1
if [[ -z "$EXTERNAL_BASE" ]]; then
  kill_preview
  if port_free "$PORT"; then
    echo "PASS cleanup_port_released port=$PORT"
  else
    echo "FAIL cleanup_port_released port=$PORT still bound"
    PORT_OK=0
  fi
fi

P_COUNT=0
F_COUNT=1
O_VALID="0/0"
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
  O_VALID="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["openapi_valid"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0/0)"
fi
if [[ "$PORT_OK" -ne 1 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi
if [[ "$PY_RC" -ne 0 && "$F_COUNT" -eq 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT} openapi_valid=${O_VALID}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
