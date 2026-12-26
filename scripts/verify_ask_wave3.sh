#!/usr/bin/env bash
# verify_ask_wave3.sh — Verify Ask Wave 3A Batch-1 PG field answers (spell
# cast_time_ms / range / cooldown_ms / duration_ms / gcd_ms and item
# allowable_class class-mask usability), the "How many levels is X?" level-chain
# variant, /ask density-budget clearance (official CLI, budget file read-only),
# OpenAPI AskResult conformance, Impeccable detector checks, and headless
# Chromium tooltip/hover/Escape + overflow checks on a live read-only preview.
#
# SAFETY: LOCAL PREVIEW ONLY. Never touches port 8123, never deploys or pushes,
# never writes to PostgreSQL. All preview DB sessions run read-only enforced
# BOTH via DSN options='-c default_transaction_read_only=on' AND PGOPTIONS.
#
# Env:
#   PORT             loopback preview port (default 18351; 8123 refused)
#   DSN              PostgreSQL DSN (default:
#                    dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql;
#                    also honors NOTTHOTT_DSN when DSN is unset)
#   BIN              optional prebuilt notthott binary (skips `go build`);
#                    pointing BIN at a pre-fix build makes assertions fail.
#   SKIP_IMPECCABLE  set to 1 to skip browser-based Impeccable + tooltip checks
#                    (default 0).
#
# Self-starts a read-only preview on 127.0.0.1:$PORT, runs checks, kills it, and
# verifies the port is released BEFORE printing the final SUMMARY line.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-18351}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql}}"
SKIP_IMPECCABLE="${SKIP_IMPECCABLE:-0}"

if [[ "$PORT" == "8123" ]]; then
  echo "FAIL refused_port_8123 (production port is never used by this script)"
  echo "SUMMARY pass_count=0 fail_count=1"
  exit 2
fi

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-ask-wave3.XXXXXX)"
SERVER_PID=""
PORT_OK=0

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

PGOPTIONS='-c default_transaction_read_only=on' "$BIN_PATH" serve --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
SERVER_PID=$!

BASE_URL="http://127.0.0.1:${PORT}"
READY=0
for _ in $(seq 1 150); do
  CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/ask" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$ROOT" "$TMP_WORK/result.json" "$SKIP_IMPECCABLE" "$TMP_WORK" <<'PY'
import glob
import json
import os
import re
import shutil
import subprocess
import sys
import urllib.parse
import urllib.request
from html.parser import HTMLParser

import jsonschema

BASE = sys.argv[1].rstrip("/")
ROOT = sys.argv[2]
RESULT_FILE = sys.argv[3]
SKIP_IMP = sys.argv[4] == "1"
TMP_WORK = sys.argv[5]

pass_count = 0
fail_count = 0

def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if len(detail) > 240:
        detail = detail[:240] + "..."
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""))
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""))
    sys.stdout.flush()

def http_get(path, timeout=60):
    req = urllib.request.Request(BASE + path)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return resp.status, resp.read().decode("utf-8", errors="replace")

def ask_json(q):
    _, txt = http_get("/api/v1/ask?q=" + urllib.parse.quote(q))
    return json.loads(txt)

def ask_html(q):
    return http_get("/ask?q=" + urllib.parse.quote(q))[1]

class PageAudit(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.cur_a = None
        self.links = []
        self.script_srcs = []
        self.headings = []
    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if tag == "a":
            self.cur_a = [d, ""]
        if tag == "script" and d.get("src"):
            self.script_srcs.append(d["src"])
        if tag in ("h1", "h2", "h3", "h4", "h5", "h6"):
            self.headings.append(int(tag[1:]))
    def handle_endtag(self, tag):
        if tag == "a" and self.cur_a is not None:
            self.links.append((self.cur_a[0], self.cur_a[1]))
            self.cur_a = None
    def handle_data(self, data):
        if self.cur_a is not None:
            self.cur_a[1] += data

def audit(h):
    p = PageAudit()
    p.feed(h)
    probs = []
    for attrs, txt in p.links:
        dn = attrs.get("data-notthott")
        if dn:
            kind = dn.split(":")[0]
            if kind not in ("item", "spell", "quest", "npc", "object"):
                probs.append(f"bad dn {dn}")
            if not (txt.startswith("[") and txt.endswith("]")) or txt.startswith("[[") or txt.endswith("]]"):
                probs.append(f"bad bracket {txt!r} on {attrs.get('href')}")
    skips = [i for i in range(1, len(p.headings)) if p.headings[i] - p.headings[i - 1] > 1]
    if skips or (p.headings and p.headings[0] != 1):
        probs.append(f"heading order {p.headings}")
    return p, probs

def html_main(h):
    m = re.findall(r'<div class="text-base font-medium">([^<]+)</div>', h)
    return m[0] if m else ""

# (name, query, status, intent, entity_id_substr_or_None, html_main_substr, html_link_triplet_or_None, extra_pred)
cases = [
    ("possessive_cast_time", "What is Frostbolt's cast time?", "answered", "spell.fact", "spell · 116",
     "Frostbolt (Rank 1) — Cast time: 1.5 sec (1500 ms)", ("/spells/116", "spell:116", "[Frostbolt]"), None),
    ("of_cast_time", "What is the cast time of Frostbolt?", "answered", "spell.fact", "spell · 116",
     "Cast time: 1.5 sec", ("/spells/116", "spell:116", "[Frostbolt]"), None),
    ("range_of", "What is the range of Frostbolt?", "answered", "spell.fact", "spell · 116",
     "Range: 0–30 yd", ("/spells/116", "spell:116", "[Frostbolt]"), None),
    ("cooldown_of", "What is the cooldown of Frostbolt?", "answered", "spell.fact", "spell · 116",
     "Cooldown: none", ("/spells/116", "spell:116", "[Frostbolt]"), None),
    ("duration_last", "How long does Frostbolt last?", "answered", "spell.fact", "spell · 116",
     "Duration: 5 sec", ("/spells/116", "spell:116", "[Frostbolt]"), None),
    ("gcd_of", "What is Frostbolt's GCD?", "answered", "spell.fact", "spell · 116",
     "1.5 sec", ("/spells/116", "spell:116", "[Frostbolt]"), None),
    ("rank2_cast_time", "What is Frostbolt rank 2's cast time?", "answered", "spell.fact", "spell · 205",
     "1.8 sec", ("/spells/205", "spell:205", "[Frostbolt]"), None),
    ("ley_orb_which_classes", "Which classes can use Ley Orb?", "answered", "item.fact", "item · 7508",
     "Ley Orb — Classes (client mask): Mage", ("/items/7508", "item:7508", "[Ley Orb]"),
     lambda j, m, b: "armor/skill proficiency rules are separate" in b and "Classes (client mask)" in m),
    ("ley_orb_what_classes", "What classes can use Ley Orb?", "answered", "item.fact", "item · 7508",
     "Mage", ("/items/7508", "item:7508", "[Ley Orb]"), None),
    ("ley_orb_which_equip", "Which classes can equip Ley Orb?", "answered", "item.fact", "item · 7508",
     "Mage", ("/items/7508", "item:7508", "[Ley Orb]"), None),
    ("ley_orb_what_equip", "What classes can equip Ley Orb?", "answered", "item.fact", "item · 7508",
     "Mage", ("/items/7508", "item:7508", "[Ley Orb]"), None),
    ("harpoon_mask5", "Which classes can use Gnarled Harpoon?", "answered", "item.fact", "item · 209047",
     "Classes (client mask): Warrior, Hunter", ("/items/209047", "item:209047", "[Gnarled Harpoon]"), None),
    ("robe_minus1", "Which classes can use Black Mageweave Robe?", "answered", "item.fact", "item · 10001",
     "No explicit class restriction (client mask)", ("/items/10001", "item:10001", "[Black Mageweave Robe]"),
     lambda j, m, b: "Client AllowableClass = -1 (all class bits)" in b),
    ("mage_ley_allowed", "Can a mage use Ley Orb?", "answered", "item.fact", "item · 7508",
     "Allowed by client class mask: Mage", ("/items/7508", "item:7508", "[Ley Orb]"), None),
    ("hunter_ley_blocked", "Can a hunter use Ley Orb?", "answered", "item.fact", "item · 7508",
     "Not allowed by client class mask: Hunter", ("/items/7508", "item:7508", "[Ley Orb]"), None),
    ("mage_girdle_blocked", "Can a mage use Knight-Captain's Chain Girdle?", "answered", "item.fact", "item · 16400",
     "Not allowed by client class mask: Mage", ("/items/16400", "item:16400", "[Knight-Captain's Chain Girdle]"),
     lambda j, m, b: "Hunter" in b),
    ("warlock_robe_minus1_allowed", "Can a warlock use Black Mageweave Robe?", "answered", "item.fact", "item · 10001",
     "Allowed by client class mask: no class restriction recorded", None, None),
    ("death_knight_unsupported", "Can a death knight use Ley Orb?", "clarify", "item.fact", None,
     "Death Knight is not a Forever client class", None,
     lambda j, m, b: j.get("reason") == "unsupported_class_for_forever"),
    ("unknown_item_not_found", "Which classes can use Zzznotarealitem9999?", "not_found", "item.fact", None,
     "", None, None),
    ("westfall_levels_variant", "How many levels is Westfall?", "answered", "zone.level", None,
     "Westfall: levels 9–18", ("/zones/40", "", ""), lambda j, m, b: j["main"] == "Westfall: levels 9–18"),
    ("deadmines_levels_variant", "How many levels is Deadmines?", "answered", "dungeon.level", "dungeon · 36",
     "Deadmines", None, None),
]

fetched = {}
schema_samples = []
for name, q, st, intent, trace_ent, hmain_sub, link3, extra in cases:
    try:
        j = ask_json(q)
        h = ask_html(q)
        p, probs = audit(h)
        hm = html_main(h)
        body_m = re.findall(r'<div class="text-sm text-base-content/80">([^<]+)</div>', h)
        hb = body_m[0] if body_m else j.get("body", "")
        ok = (j["status"] == st and j["intent"] == intent and not probs)
        if st == "answered" and j.get("reason"):
            ok = False
        if trace_ent is not None and trace_ent not in (j.get("trace") or []):
            ok = False
        if hmain_sub and hmain_sub not in hm:
            ok = False
        if st == "answered" and "$" in hm:
            ok = False
        if link3 is not None:
            href, dn, txt = link3
            if not any(a.get("href") == href and (dn == "" or a.get("data-notthott") == dn) and (txt == "" or t == txt) for a, t in p.links):
                ok = False
        if extra is not None and not extra(j, hm, hb):
            ok = False
        report(ok, f"case_{name}", f"st={j['status']} int={j['intent']} hm={hm!r} probs={probs[:2]}")
        fetched[name] = (j, h)
        schema_samples.append(j)
    except Exception as e:
        report(False, f"case_{name}", f"error={e}")

# Beastmaster's Bindings: live exact-name items 22011 (-1) and 226885 (4) disagree.
try:
    j = ask_json("Which classes can use Beastmaster's Bindings?")
    ok = j["status"] == "ambiguous" and j["intent"] == "item.fact" and len(j.get("candidates") or []) >= 2
    report(ok, "beastmaster_bindings_conflicting_masks_ambiguous", f"st={j['status']} ncand={len(j.get('candidates') or [])}")
    schema_samples.append(j)
except Exception as e:
    report(False, "beastmaster_bindings_conflicting_masks_ambiguous", f"error={e}")

# Frozen controls.
controls = [
    ("control_mana_cost_ambiguous", "What is the mana cost of Frostbolt?",
     lambda j: j["intent"] == "spell.fact" and j["status"] == "ambiguous" and j["candidates"][0]["id"] == 116),
    ("control_spell_2_dollar_main", "What does spell 2 do?",
     # Live base returns spell.fact not_found (verified identical on :8123);
     # hermetic $d / (unresolved: $d) contract stays pinned by apiv1 tests.
     lambda j: j["intent"] == "spell.fact" and j["status"] == "not_found"),
    ("control_level_range_uldaman", "level range for Uldaman",
     lambda j: j["intent"] == "dungeon.level" and j["status"] == "answered" and "dungeon · 70" in j.get("trace", [])),
]
for name, q, pred in controls:
    try:
        j = ask_json(q)
        report(bool(pred(j)), name, f"main={j.get('main')!r}")
        schema_samples.append(j)
    except Exception as e:
        report(False, name, f"error={e}")

# Shell / chip hrefs byte-identical, tooltips.js once, heading order.
_, home_h = http_get("/ask")
p_home, probs_home = audit(home_h)
want_hrefs = [
    "/ask?q=What+is+the+mana+cost+of+Frostbolt%3F",
    "/ask?q=How+much+gold+does+An+Earnest+Proposition+cost%3F",
    "/ask?q=What+are+the+rewards+for+Jitters%27+Growling+Gut%3F",
    "/ask?q=What+level+is+Westfall%3F",
    "/ask?q=What+quests+does+Marshal+McBride+give%3F",
    "/ask?q=Where+is+Jitters%3F",
]
report(all(home_h.count(f'href="{h}"') == 1 for h in want_hrefs) and home_h.count('<script src="/embed/tooltips.js" defer>') == 1 and not probs_home,
       "chips_href_byte_identical_and_tooltips_once", f"probs={probs_home}")
report(all(h.count('<script src="/embed/tooltips.js" defer>') == 1 for _, h in fetched.values() if h),
       "answer_pages_tooltips_js_exactly_once", "")

# OpenAPI AskResult schema on >= 11 sampled responses.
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
bad = []
for i, j in enumerate(schema_samples):
    errs = list(validator.iter_errors(j))
    if errs:
        bad.append((i, errs[0].message[:120]))
report(len(schema_samples) >= 11 and not bad, "openapi_askresult_schema_all_samples", f"valid={len(schema_samples)-len(bad)}/{len(schema_samples)} bad={bad[:2]}")

# Official density CLI (read-only budget file in worktree).
dp = subprocess.run(["python3", ROOT + "/toolkit/scripts/density_budget.py", "--base", BASE, "--json"],
                    cwd=ROOT, capture_output=True, text=True, timeout=120)
try:
    dj = json.loads(dp.stdout)
    report(dp.returncode == 0 and dj.get("breaches") == [] and len(dj.get("rows", [])) == 13 and all(r["status"] == "ok" for r in dj["rows"]),
           "density_cli_all_13_rows_ok_zero_breaches",
           f"rc={dp.returncode} breaches={len(dj.get('breaches', []))} readings={[(r['reading'], r['route']) for r in dj['rows'] if '/ask' in r['route']]}")
except Exception as e:
    report(False, "density_cli_all_13_rows_ok_zero_breaches", f"error={e} stderr={dp.stderr[:120]}")

if not SKIP_IMP:
    imp_bin = shutil.which("impeccable") or os.path.expanduser("~/.hermes/skills/creative/impeccable/scripts/impeccable")
    env = dict(os.environ, TMPDIR="/tmp/imp-tmp")
    os.makedirs("/tmp/imp-tmp", exist_ok=True)
    imp_pages = [
        "/ask?q=What+is+the+cast+time+of+Frostbolt%3F",
        "/ask?q=Which+classes+can+use+Ley+Orb%3F",
        "/ask?q=What+is+the+cooldown+of+Frostbolt%3F",
    ]
    for u in imp_pages:
        for vp in ("1440x900", "390x844"):
            try:
                p = subprocess.run([imp_bin, "detect", BASE + u, "--json", "--viewport", vp], env=env, capture_output=True, text=True, timeout=150)
                data = json.loads(p.stdout or "[]")
                nonadv = [f for f in data if not (isinstance(f, dict) and (f.get("advisory") is True or f.get("severity") == "advisory"))]
                tiny = [f for f in nonadv if f.get("antipattern") == "tiny-text"]
                report(len(nonadv) == 0 and len(tiny) == 0 and p.returncode == 0,
                       f"impeccable_wave3 {u} {vp}", f"rc={p.returncode} nonadv={len(nonadv)} tiny={len(tiny)}")
            except Exception as e:
                report(False, f"impeccable_wave3 {u} {vp}", f"error={e}")

    # Headless Chromium tooltip / Escape / horizontal overflow via Playwright (node).
    js_code = r'''
const { chromium } = require('playwright');
(async () => {
  const base = process.argv[2];
  const pages = JSON.parse(process.argv[3]);
  const browser = await chromium.launch({ headless: true });
  const out = [];
  for (const path of pages) {
    for (const vp of [{width:1440,height:900},{width:390,height:844}]) {
      const ctx = await browser.newContext({ viewport: vp });
      const page = await ctx.newPage();
      const errs = [];
      page.on('pageerror', e => errs.push(String(e)));
      await page.goto(base + path, { waitUntil: 'networkidle', timeout: 30000 });
      const sw = await page.evaluate(() => ({sw: document.documentElement.scrollWidth, iw: window.innerWidth}));
      const href = await page.evaluate(() => { const a = document.querySelector('a[data-notthott]'); return a ? a.getAttribute('href') : null; });
      let tipShown = false, tipHiddenAfterEsc = false;
      if (href) {
        const link = page.locator(`a[data-notthott][href="${href}"]`).first();
        await link.hover();
        await page.waitForTimeout(400);
        tipShown = await page.evaluate(() => { const t = document.querySelector('[role="tooltip"]'); return !!(t && !t.hidden); });
        await page.keyboard.press('Escape');
        await page.waitForTimeout(150);
        tipHiddenAfterEsc = await page.evaluate(() => { const t = document.querySelector('[role="tooltip"]'); return !!(t && t.hidden); });
      }
      out.push({path, vp: vp.width + 'x' + vp.height, ok: sw.sw <= sw.iw && tipShown && tipHiddenAfterEsc && errs.length === 0, sw: sw.sw, iw: sw.iw, tipShown, tipHiddenAfterEsc, pageerrors: errs.length});
      await ctx.close();
    }
  }
  await browser.close();
  console.log(JSON.stringify(out));
})().catch(e => { console.error(String(e)); process.exit(2); });
'''
    js_path = os.path.join(TMP_WORK, "wave3_tooltips.js")
    with open(js_path, "w") as f:
        f.write(js_code)
    node_env = dict(os.environ)
    # Locate a node_modules dir containing playwright (never installs anything).
    if "NODE_PATH" not in node_env:
        candidates = sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + \
                     glob.glob("/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules")
        for c in candidates:
            if os.path.isdir(os.path.join(c, "playwright")):
                node_env["NODE_PATH"] = c
                break
    try:
        np = subprocess.run(["node", js_path, BASE, json.dumps(imp_pages[:2])], env=node_env, capture_output=True, text=True, timeout=180)
        rows = json.loads(np.stdout.strip().splitlines()[-1]) if np.returncode == 0 else []
        report(np.returncode == 0 and len(rows) == 4 and all(r["ok"] for r in rows),
               "chromium_overflow_hover_tooltip_escape_no_pageerror",
               f"runs={len(rows)} details={rows[:2]} stderr={np.stderr[:80] if np.returncode else ''}")
    except Exception as e:
        report(False, "chromium_overflow_hover_tooltip_escape_no_pageerror", f"error={e}")

with open(RESULT_FILE, "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count}, f)
sys.exit(1 if fail_count else 0)
PY
PY_RC=$?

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
  PORT_OK=1
  echo "PASS cleanup_port_released port=$PORT"
else
  echo "FAIL cleanup_port_released port=$PORT still bound"
fi

P_COUNT=0
F_COUNT=1
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
fi
if [[ "$PORT_OK" -ne 1 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi
if [[ "$PY_RC" -ne 0 && "$F_COUNT" -eq 0 ]]; then
  F_COUNT=$((F_COUNT + 1))
fi

rm -rf "$TMP_WORK"
trap - EXIT INT TERM
echo "SUMMARY pass_count=${P_COUNT} fail_count=${F_COUNT}"
if [[ "$F_COUNT" -eq 0 ]]; then
  exit 0
fi
exit 1
