#!/usr/bin/env bash
# verify_whats_new.sh — Verify F3 /whats-new surface (held diff data, SQL-verifiable
# counts, live record links, diff deep dives, JS-off, floor, density, impeccable).
#
# Env:
#   PORT          loopback preview port (default 19079; universal integer gate
#                 1024..65535 except production 8123; refuses occupied port).
#   DSN           PostgreSQL DSN (default: dbname=oracle_v3_t4a_d9a43fe5 user=notthott
#                 host=/var/run/postgresql; honors NOTTHOTT_DSN). Read-only forced.
#   DIFF_DB       held diff sqlite path (default
#                 /home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite).
#   EXTERNAL_BASE optional e.g. http://127.0.0.1:8123 — read-only GET-only mode
#                 against an already-running server (no build, no preview spawn).
#                 Pre-fix prod (/whats-new = 404) fails cleanly non-zero with a
#                 SUMMARY pass_count fail_count line and never overwrites canonical
#                 evidence screenshots.
#   ICONS_DIR     icon sidecar dir for preview (default /home/ian/notthott-icons).
#   EVIDENCE_DIR  screenshot output dir (default
#                 /home/ian/notthott-artifacts/f3-whats-new-2026-12-27).
#   BUDGET_FILE   density budget file (default from deployed serve checkout
#                 /home/ian/notthott-serve/deploy/toolkit/density-budget.json).
#
# Inline python + inline node Playwright only (PYTHONDONTWRITEBYTECODE=1, zero .py
# files written). Prints PASS|FAIL lines then SUMMARY pass_count=N fail_count=M;
# exits 0 iff fail_count == 0.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PORT="${PORT:-19079}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_t4a_d9a43fe5 user=notthott host=/var/run/postgresql}}"
DIFF_DB="${DIFF_DB:-/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite}"
EXTERNAL_BASE="${EXTERNAL_BASE:-}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
EVIDENCE_DIR="${EVIDENCE_DIR:-/home/ian/notthott-artifacts/f3-whats-new-2026-12-27}"
BUDGET_FILE="${BUDGET_FILE:-/home/ian/notthott-serve/deploy/toolkit/density-budget.json}"
if [ ! -f "$BUDGET_FILE" ]; then
  BUDGET_FILE="$ROOT/toolkit/density-budget.json"
fi
DENSITY_SCRIPT="/home/ian/notthott-serve/deploy/toolkit/scripts/density_budget.py"
if [ ! -f "$DENSITY_SCRIPT" ]; then
  DENSITY_SCRIPT="$ROOT/toolkit/scripts/density_budget.py"
fi
IMPECCABLE_BIN="/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable"

export PGOPTIONS='-c default_transaction_read_only=on'
export PYTHONDONTWRITEBYTECODE=1

# Universal PORT gate: integer 1024..65535, production 8123 never allowed.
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

case "$DSN" in
  *"options="*) DSN_RO="$DSN" ;;
  *) DSN_RO="$DSN options='-c default_transaction_read_only=on'" ;;
esac

TMP_WORK="$(mktemp -d /tmp/verify-whats-new.XXXXXX)"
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

  PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DIFF_DB="$DIFF_DB" NOTTHOTT_DIFF_PATH="$DIFF_DB" \
    NOTTHOTT_DIFF_POLICY="${NOTTHOTT_DIFF_POLICY:-live_vs_era}" \
    NOTTHOTT_ICONS_DIR="$ICONS_DIR" \
    "$TMP_WORK/notthott" serve \
    --dsn "$DSN_RO" --addr "127.0.0.1:${PORT}" \
    --icons-dir "$ICONS_DIR" >"$TMP_WORK/server.log" 2>&1 &
  SERVER_PID=$!

  READY=0
  for _ in $(seq 1 150); do
    CODE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/health" 2>/dev/null || true)"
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

python3 - "$BASE_URL" "$DSN_RO" "$DIFF_DB" "$TMP_WORK" "$EVIDENCE_DIR" "$DENSITY_SCRIPT" "$BUDGET_FILE" "$IMPECCABLE_BIN" "$ROOT" <<'PY'
import html.parser
import importlib.util
import json
import os
import re
import shutil
import sqlite3
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request

BASE = sys.argv[1].rstrip("/")
DSN = sys.argv[2]
DIFF_DB = sys.argv[3]
TMP_WORK = sys.argv[4]
EVIDENCE_DIR = sys.argv[5]
DENSITY_SCRIPT = sys.argv[6]
BUDGET_FILE = sys.argv[7]
IMPECCABLE_BIN = sys.argv[8]
ROOT = sys.argv[9]

pass_count = 0
fail_count = 0
summary_extra = {}


def report(ok, name, detail=""):
    global pass_count, fail_count
    detail = str(detail).replace("\n", " ")
    if ok:
        pass_count += 1
        print(f"PASS {name}" + (f" {detail}" if detail else ""), flush=True)
    else:
        fail_count += 1
        print(f"FAIL {name}" + (f" {detail}" if detail else ""), flush=True)


def fetch_bytes(path):
    try:
        req = urllib.request.Request(BASE + path, method="GET")
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, dict(r.headers), r.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers or {}), e.read()
    except Exception as e:
        return 0, {}, str(e).encode("utf-8", "replace")


def fetch(path):
    code, hdrs, raw = fetch_bytes(path)
    return code, hdrs, raw.decode("utf-8", "replace")


def sql_rows(query):
    r = subprocess.run(
        ["psql", "-X", "-q", "-At", DSN, "-c", query],
        env=dict(os.environ, PGOPTIONS="-c default_transaction_read_only=on"),
        capture_output=True, text=True, timeout=120,
    )
    if r.returncode != 0:
        raise RuntimeError("psql failed: " + r.stderr[:400])
    return [json.loads(line) for line in r.stdout.splitlines() if line.strip()]


class H1Scan(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.in_h1 = False
        self.done = False
        self.parts = []

    def handle_starttag(self, tag, attrs):
        if tag == "h1" and not self.done:
            self.in_h1 = True

    def handle_endtag(self, tag):
        if tag == "h1" and self.in_h1:
            self.in_h1 = False
            self.done = True

    def handle_data(self, data):
        if self.in_h1 and not self.done:
            self.parts.append(data)


def page_h1(html_text):
    s = H1Scan()
    s.feed(html_text)
    return " ".join("".join(s.parts).split())


# Load Method M density helpers from budget script's module directory.
sys.path.insert(0, os.path.dirname(os.path.abspath(DENSITY_SCRIPT)))
import density_budget as dbmod

# ---- Diff sqlite SQL facts (read-only URI) ---------------------------------
con = sqlite3.connect(f"file:{os.path.abspath(DIFF_DB)}?mode=ro", uri=True)
summary = {}
for kind, verdict, cnt in con.execute("SELECT kind, verdict, count FROM diff_kind_summary"):
    summary[(kind, verdict)] = int(cnt)
entity_counts = {}
for kind, verdict, cnt in con.execute("SELECT kind, verdict, count(*) FROM diff_entity GROUP BY kind, verdict"):
    entity_counts[(kind, verdict)] = int(cnt)
kinds_meta_row = con.execute("SELECT value FROM diff_meta WHERE key='diff.kinds'").fetchone()
diff_kinds_meta = json.loads(kinds_meta_row[0]) if kinds_meta_row else []
con.close()

report(bool(summary)
       and all(summary.get(k, 0) == v for k, v in entity_counts.items())
       and all(entity_counts.get(k, 0) == cnt for k, cnt in summary.items()),
       "diff_summary_equals_entity_counts", f"rows={len(summary)} kinds={sorted(set(k for k,_ in summary))}")
expected_kinds = {"item", "npc", "object", "quest", "spell"}
report(set(diff_kinds_meta) == expected_kinds and set(k for k, _ in summary) == expected_kinds,
       "diff_covers_exact_held_kinds", "kinds=" + ",".join(sorted(expected_kinds)))

# ---- Page fetch & pre-fix gate ---------------------------------------------
code, _, html_text = fetch("/whats-new")
report(code == 200, "page_http_200", f"status={code}")

if code != 200:
    # Pre-fix fail path: assert a few structural gates as clean FAILs without browser hangs.
    for name in [
        "headline_counts_exact", "coverage_cells_exact", "sampled_rows_10_resolve_live_and_sql",
        "diff_deep_dive_links_200", "open_api_links_200", "honest_empty_zero_kinds",
        "js_off_sections_complete", "layout_12px_floor_and_overflow", "density_budget_gate",
        "impeccable_0_non_advisory_1440_and_390", "screenshots_captured",
    ]:
        report(False, name, f"skipped_pre_fix_signature page_status={code}")
    print(f"PRE_FIX_SIGNATURE whats_new_status={code} expected_pre_fix=404", flush=True)
else:
    # Byte-level determinism across two GETs.
    c1, _, h1 = fetch("/whats-new")
    c2, _, h2 = fetch("/whats-new")
    report(c1 == 200 and c2 == 200 and h1 == h2, "ssr_deterministic_byte_identical", f"bytes={len(h1)}")

    # ---- Open API cross-checks --------------------------------------------
    acode, _, ajson = fetch("/api/v1/diff")
    api_diff = json.loads(ajson) if acode == 200 else {}
    api_kinds = {k["kind"]: k for k in api_diff.get("kinds", [])}
    item_api = api_kinds.get("item", {})
    item_sql = {v: summary.get(("item", v), 0) for v in ("only_live", "only_era", "changed")}
    report(acode == 200 and item_api.get("only_live") == item_sql["only_live"]
           and item_api.get("only_era") == item_sql["only_era"]
           and item_api.get("changed") == item_sql["changed"],
           "api_v1_diff_agrees_with_sqlite", f"item={item_sql}")

    # ---- Playwright DOM extraction, floor, JS-off, interactions, shots ----
    os.makedirs(os.path.join(TMP_WORK, "shots"), exist_ok=True)
    exp_path = os.path.join(TMP_WORK, "expected.json")
    with open(exp_path, "w") as f:
        json.dump({"item_sql": item_sql}, f)

    js_code = r"""
const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const base = process.argv[2];
  const shotDir = process.argv[3];
  const out = {};
  const browser = await chromium.launch({ headless: true, args: ['--no-sandbox'] });

  for (const vp of [{width:1440,height:900},{width:390,height:844}]) {
    const ctx = await browser.newContext({ viewport: vp });
    const p = await ctx.newPage();
    const pageErrors = [], badResponses = [];
    p.on('pageerror', e => pageErrors.push(String(e)));
    p.on('response', r => { if (r.status() >= 400) badResponses.push(r.status() + ':' + r.url()); });
    const resp = await p.goto(base + '/whats-new', { waitUntil: 'networkidle', timeout: 30000 });
    out['status_' + vp.width] = resp.status();

    if (vp.width === 1440) {
      out.dom = await p.evaluate(() => {
        const headlines = {};
        for (const el of document.querySelectorAll('[data-headline-verdict]')) {
          headlines[el.getAttribute('data-headline-verdict')] = {
            count: parseInt(el.getAttribute('data-count'), 10),
            text: (el.querySelector('[data-stat-value]') || {}).innerText || ''
          };
        }
        const coverage = {};
        for (const tr of document.querySelectorAll('tr[data-coverage-kind]')) {
          const row = {};
          for (const td of tr.querySelectorAll('td[data-cell-verdict]')) {
            row[td.getAttribute('data-cell-verdict')] = parseInt(td.getAttribute('data-cell-count'), 10);
          }
          coverage[tr.getAttribute('data-coverage-kind')] = row;
        }
        const rows = sec => Array.from(document.querySelectorAll(`[data-section="${sec}"] li.wn-entity`)).map(li => {
          const links = Array.from(li.querySelectorAll('a'));
          const recA = links.find(a => /^\[.*\]$/.test(a.innerText.trim()) && /^\/(items|spells|quests|npcs|objects)\//.test(a.getAttribute('href') || ''));
          const dA = li.querySelector('a.wn-diff-link');
          return {
            kind: li.getAttribute('data-kind'), id: li.getAttribute('data-entity-id'),
            verdict: li.getAttribute('data-verdict'),
            href: recA ? recA.getAttribute('href') : '',
            linkText: recA ? recA.innerText.trim() : '',
            diffHref: dA ? dA.getAttribute('href') : ''
          };
        });
        const emptyKinds = Array.from(document.querySelectorAll('[data-section="changed"] [data-empty-kind]')).map(e => ({
          kind: e.getAttribute('data-empty-kind'), text: e.innerText.trim()
        }));
        const provDetails = document.querySelectorAll('details.wn-prov');
        // Visible text nodes outside closed drawers for snake_case label class check.
        const walker = document.createTreeWalker(document.querySelector('main'), NodeFilter.SHOW_TEXT);
        const underscoreTexts = [];
        let n;
        while ((n = walker.nextNode())) {
          if (n.parentElement && n.parentElement.closest('details')) continue;
          const t = n.textContent.trim();
          if (t.includes('_')) underscoreTexts.push(t);
        }
        const thBad = Array.from(document.querySelectorAll('th')).map(e=>e.innerText).filter(t=>t.includes('_'));
        const tdFirstBad = Array.from(document.querySelectorAll('tbody tr')).map(tr => tr.querySelector('td')).filter(Boolean).map(td=>td.innerText).filter(t=>t.includes('_'));
        const diffLinks = Array.from(document.querySelectorAll('a.wn-diff-link')).map(a => a.getAttribute('href'));
        const apiLinks = Array.from(document.querySelectorAll('a[href^="/api/v1/diff"]')).map(a => a.getAttribute('href'));
        const iconImgs = Array.from(document.querySelectorAll('main img'));
        return {
          headlines, coverage, newRows: rows('new'), changedRows: rows('changed'), emptyKinds,
          provTotal: provDetails.length, provOpen: document.querySelectorAll('details[open]').length,
          provNested: document.querySelectorAll('details details').length,
          allCountsMatch: document.querySelector('[data-whats-new]').getAttribute('data-all-counts-match'),
          sectionsPresent: ['new-finds','changed','kind-coverage','build-changelog','buffs-nerfs'].every(id => !!document.getElementById(id)),
          bfiltersPresent: !!document.querySelector('form.bfilters select[name="kind"]'),
          filterOptionKinds: Array.from(document.querySelectorAll('form.bfilters select[name="kind"] option')).map(o => o.value).filter(Boolean).sort(),
          underscoreTexts, thBad, tdFirstBad, diffLinks, apiLinks,
          zamimg: document.documentElement.outerHTML.includes('zamimg'),
          iconImgCount: iconImgs.length
        };
      });
      out.shots_1440_ok = false;
      await p.screenshot({ path: shotDir + '/ours_whats_new_viewport_1440x900.png' });
      await p.screenshot({ path: shotDir + '/ours_whats_new_full_1440x900.png', fullPage: true });
      out.shots_1440_ok = fs.existsSync(shotDir + '/ours_whats_new_full_1440x900.png');

      // Interaction: open first provenance drawer, check SQL visible, close it.
      await p.locator('details.wn-prov summary').first().click();
      out.drawer_opens = await p.evaluate(() => {
        const d = document.querySelector('details.wn-prov');
        return d.open && d.innerText.includes('diff_kind_summary');
      });
      await p.locator('details.wn-prov summary').first().click();

      // Anchor nav interaction.
      await p.locator('nav[aria-label="What\'s new sections"] a[href="#new-finds"]').click();
      out.anchor_nav_ok = p.url().endsWith('#new-finds');

      // bfilters native GET form submission interaction.
      await p.selectOption('form.bfilters select[name="kind"]', 'spell');
      await Promise.all([
        p.waitForNavigation({ waitUntil: 'load' }),
        p.click('form.bfilters button[type="submit"]')
      ]);
      out.filter_form_ok = await p.evaluate(() => {
        const blocks = document.querySelectorAll('[data-section="new"]');
        return location.search.includes('kind=spell') && blocks.length === 1 && blocks[0].getAttribute('data-kind') === 'spell';
      });
    }

    // Computed floor + overflow on /whats-new and /whats-new?kind=spell.
    for (const route of ['/whats-new', '/whats-new?kind=spell']) {
      await p.goto(base + route, { waitUntil: 'networkidle' });
      const m = await p.evaluate(() => {
        const main = document.querySelector('main');
        let min = 999; const bad = [];
        for (const el of main.querySelectorAll('*')) {
          const st = getComputedStyle(el);
          if (st.display === 'none' || st.visibility === 'hidden') continue;
          if (el.getClientRects().length === 0) continue;
          if (!Array.from(el.childNodes).some(x => x.nodeType === 3 && x.textContent.trim())) continue;
          const fs = parseFloat(st.fontSize);
          if (fs < min) min = fs;
          if (fs < 12) bad.push(el.tagName + '.' + String(el.className).slice(0,30) + '=' + fs);
        }
        return { min, bad: bad.slice(0,4), totalBad: bad.length, sw: document.documentElement.scrollWidth, iw: window.innerWidth };
      });
      out[`layout${route.replace(/\W+/g,'_')}_${vp.width}`] = { ...m, pageErrors: pageErrors.length, badResponses: badResponses.slice() };
    }
    // Canonical screenshots depict the default unfiltered /whats-new view.
    await p.goto(base + '/whats-new', { waitUntil: 'networkidle' });
    await p.screenshot({ path: shotDir + `/ours_whats_new_viewport_${vp.width}x${vp.height}.png` });
    await p.screenshot({ path: shotDir + `/ours_whats_new_full_${vp.width}x${vp.height}.png`, fullPage: true });
    await ctx.close();
  }

  // JS-off complete context (javaScriptEnabled: false).
  const jctx = await browser.newContext({ javaScriptEnabled: false, viewport: {width:1440,height:900} });
  const jp = await jctx.newPage();
  await jp.goto(base + '/whats-new', { waitUntil: 'load' });
  out.jsoff = await jp.evaluate(() => ({
    sections: ['new-finds','changed','kind-coverage','build-changelog','buffs-nerfs'].every(id => {
      const e = document.getElementById(id); return e && e.getClientRects().length > 0;
    }),
    newRows: document.querySelectorAll('[data-section="new"] li.wn-entity').length,
    diffLinks: document.querySelectorAll('a.wn-diff-link').length
  }));
  await jp.locator('details.wn-prov summary').first().click();
  out.jsoff.nativeDetailsOpens = await jp.evaluate(() => document.querySelector('details.wn-prov').open);
  await jctx.close();

  await browser.close();
  console.log(JSON.stringify(out));
})().catch(e => { console.error(String(e && e.stack || e)); process.exit(2); });
"""
    js_path = os.path.join(TMP_WORK, "pw_whats_new.js")
    with open(js_path, "w") as f:
        f.write(js_code)

    node_env = dict(os.environ, PYTHONDONTWRITEBYTECODE="1")
    import glob
    for c in sorted(glob.glob("/home/ian/.npm/_npx/*/node_modules")) + ["/home/ian/.hermes/hermes-agent/.build/webapp-workspace/node_modules"]:
        if os.path.isdir(os.path.join(c, "playwright")):
            cur = node_env.get("NODE_PATH") or ""
            node_env["NODE_PATH"] = c + ((":" + cur) if cur else "")
            break

    pw = None
    try:
        np = subprocess.run(["node", js_path, BASE, os.path.join(TMP_WORK, "shots")],
                            env=node_env, capture_output=True, text=True, timeout=300)
        if np.returncode == 0 and np.stdout.strip():
            pw = json.loads(np.stdout.strip().splitlines()[-1])
        else:
            report(False, "playwright_run", f"rc={np.returncode} stderr={np.stderr[-300:]}")
    except Exception as e:
        report(False, "playwright_run", f"err={e}")

    if pw is not None:
        dom = pw.get("dom", {})
        # 1. Headline counts exact vs sqlite diff_kind_summary + diff_entity.
        exp_h = {
            "only_live": summary.get(("item", "only_live"), 0),
            "only_era": summary.get(("item", "only_era"), 0),
            "changed": summary.get(("item", "changed"), 0),
        }
        ok_h = all(dom.get("headlines", {}).get(v, {}).get("count") == n and
                   dom.get("headlines", {}).get(v, {}).get("text") == f"{n:,}" and
                   entity_counts.get(("item", v)) == n
                   for v, n in exp_h.items())
        report(ok_h, "headline_counts_exact", f"expected={exp_h} got={dom.get('headlines')}")
        summary_extra["headline_counts"] = exp_h

        # 2. Coverage table 25 cells exact vs sqlite.
        mism = []
        cell_ok = 0
        cov = dom.get("coverage", {})
        for kind in sorted(expected_kinds):
            row = cov.get(kind, {})
            for v in ("only_live", "only_era", "changed", "unchanged"):
                want = summary.get((kind, v), 0)
                got = row.get(v)
                if want == got:
                    cell_ok += 1
                else:
                    mism.append(f"{kind}.{v}:{got}!={want}")
            t_want = sum(summary.get((kind, v), 0) for v in ("only_live", "only_era", "changed", "unchanged"))
            if row.get("total") == t_want:
                cell_ok += 1
            else:
                mism.append(f"{kind}.total:{row.get('total')}!={t_want}")
        report(cell_ok == 25 and not mism and dom.get("allCountsMatch") == "true",
               "coverage_cells_exact", f"matched={cell_ok}/25 mismatches={mism[:4]}")

        # 3. API row parity with first-N rendered rows per kind/verdict.
        con2 = sqlite3.connect(f"file:{os.path.abspath(DIFF_DB)}?mode=ro", uri=True)
        api_order_ok = True
        for kind in sorted(expected_kinds):
            for verdict, size in (("only_live", 6), ("changed", 4)):
                sqlite_ids = [r[0] for r in con2.execute(
                    "SELECT entity_id FROM diff_entity WHERE kind=? AND verdict=? ORDER BY rowid LIMIT ?",
                    (kind, verdict, size))]
                dom_rows = dom.get("newRows" if verdict == "only_live" else "changedRows", [])
                dom_ids = [r["id"] for r in dom_rows if r["kind"] == kind]
                ac, _, aj = fetch(f"/api/v1/diff/{kind}?verdict={verdict}&page_size={size}")
                api_ids = [r["entity_id"] for r in json.loads(aj).get("rows", [])] if ac == 200 else []
                if dom_ids != sqlite_ids or api_ids != sqlite_ids:
                    api_order_ok = False
        con2.close()
        report(api_order_ok, "first_n_order_matches_sqlite_and_api", "rowid order == page rows == /api/v1/diff/{kind} page 1")

        # 4. 10 sampled rows resolve live HTTP 200 + matching <h1> + PG SQL name.
        new_named = [r for r in dom.get("newRows", []) if r["href"] and r["linkText"].startswith("[")]
        chg_named = [r for r in dom.get("changedRows", []) if r["href"] and r["linkText"].startswith("[")]

        def pick(rows, kind, verdict):
            return next((r for r in rows if r["kind"] == kind and r["verdict"] == verdict), None)

        chosen = []
        for kind, verdict in [("item", "only_live"), ("item", "only_live"), ("spell", "only_live"), ("spell", "only_live"),
                              ("quest", "only_live"), ("npc", "only_live"), ("object", "only_live")]:
            pool = [r for r in new_named if r["kind"] == kind and r["verdict"] == verdict and r not in chosen]
            if pool:
                chosen.append(pool[0])
        for kind in ("item", "spell", "quest"):
            pool = [r for r in chg_named if r["kind"] == kind and r not in chosen]
            if pool:
                chosen.append(pool[0])
        for r in new_named + chg_named:
            if len(chosen) >= 10:
                break
            if r not in chosen:
                chosen.append(r)
        chosen = chosen[:10]

        resolved = 0
        resolve_detail = []
        for r in chosen:
            want_name = r["linkText"][1:-1]
            rcode, _, rhtml = fetch(r["href"])
            h1_text = page_h1(rhtml) if rcode == 200 else ""
            prop = "title" if r["kind"] == "quest" else "name"
            q = ("SELECT json_build_object('v', value_json #>> '{}')::text FROM public.v_field_provenance "
                 f"WHERE kind='{r['kind']}' AND entity_id='{r['id']}' AND property='{prop}' LIMIT 1")
            try:
                sql_rows_res = sql_rows(q)
            except Exception:
                sql_rows_res = []
            sql_name = sql_rows_res[0]["v"] if sql_rows_res else None
            ok = rcode == 200 and h1_text == want_name and sql_name == want_name
            if ok:
                resolved += 1
            resolve_detail.append(f"{r['kind']}/{r['id']}:{ok}(http={rcode},h1_match={h1_text == want_name},sql_match={sql_name == want_name})")
        report(len(chosen) == 10 and resolved == 10, "sampled_rows_10_resolve_live_and_sql",
               f"resolved={resolved}/10 " + "; ".join(resolve_detail[:4]))
        summary_extra["sampled_resolved"] = f"{resolved}/{len(chosen)}"
        summary_extra["sampled_kinds"] = sorted(set(r["kind"] for r in chosen))

        # 5. Diff deep-dive links and open API links 200.
        diff_hrefs = sorted(set(dom.get("diffLinks", []) + ["/diff?mode=build", "/diff?kind=spell&verdict=changed"]))
        diff_ok = sum(1 for h in diff_hrefs if fetch(h)[0] == 200)
        report(len(diff_hrefs) >= 12 and diff_ok == len(diff_hrefs), "diff_deep_dive_links_200",
               f"ok={diff_ok}/{len(diff_hrefs)} e.g. {diff_hrefs[:2]}")
        api_hrefs = sorted(set(dom.get("apiLinks", [])))
        api_ok = sum(1 for h in api_hrefs if fetch(h)[0] == 200)
        report(len(api_hrefs) >= 3 and api_ok == len(api_hrefs), "open_api_links_200", f"ok={api_ok}/{len(api_hrefs)}")

        # 6. Honest empty blocks for kinds whose SQL changed count is 0.
        exp_empty = sorted(k for k in expected_kinds if summary.get((k, "changed"), 0) == 0)
        got_empty = sorted(e["kind"] for e in dom.get("emptyKinds", []))
        empty_text_ok = all(e["text"].startswith("0 changed") for e in dom.get("emptyKinds", []))
        report(exp_empty == got_empty and empty_text_ok, "honest_empty_zero_kinds",
               f"expected_zero_changed={exp_empty} got={got_empty}")

        # 7. Sections, provenance drawers, bfilters & labels.
        report(dom.get("sectionsPresent") and dom.get("bfiltersPresent")
               and set(dom.get("filterOptionKinds", [])) == expected_kinds,
               "sections_and_bfilters_complete", f"kinds_options={dom.get('filterOptionKinds')}")
        report(dom.get("provTotal", 0) >= 12 and dom.get("provOpen") == 0 and dom.get("provNested") == 0
               and pw.get("drawer_opens") is True,
               "provenance_drawers_closed_and_interactive",
               f"total={dom.get('provTotal')} open_by_default={dom.get('provOpen')} nested={dom.get('provNested')}")
        report(pw.get("anchor_nav_ok") is True and pw.get("filter_form_ok") is True,
               "browser_anchor_and_filter_form_interaction",
               f"anchor={pw.get('anchor_nav_ok')} filter_form={pw.get('filter_form_ok')}")
        report(not dom.get("underscoreTexts") and not dom.get("thBad") and not dom.get("tdFirstBad"),
               "human_labels_0_snake_case_outside_drawers",
               f"bad={ (dom.get('underscoreTexts') or [])[:3] }")
        report(dom.get("zamimg") is False, "no_zamimg_or_cdn_hotlink_text", "")

        # 8. Invalid kind HTTP contract + icon requests.
        bad_code = fetch("/whats-new?kind=bogus")[0]
        report(bad_code == 400, "invalid_kind_returns_400", f"status={bad_code}")

        # 9. Layout floor / overflow / network & pageerror clean.
        layout_keys = [k for k in pw.keys() if k.startswith("layout_whats_new_")]
        all_lay_ok = len(layout_keys) == 4
        lay_desc = []
        for k in sorted(layout_keys):
            m = pw[k]
            ok = m["min"] >= 12 and m["totalBad"] == 0 and m["sw"] <= m["iw"] + 1 and m["pageErrors"] == 0 and not m["badResponses"]
            all_lay_ok = all_lay_ok and ok
            lay_desc.append(f"{k}:min={m['min']},sw={m['sw']},iw={m['iw']},badResp={len(m['badResponses'])},pe={m['pageErrors']}")
        report(all_lay_ok, "layout_12px_floor_and_overflow", " | ".join(lay_desc[:2]))

        # 10. JS-off complete (sections, native details, rows, links).
        jo = pw.get("jsoff", {})
        report(bool(jo.get("sections")) and jo.get("newRows", 0) >= 25 and jo.get("diffLinks", 0) >= 10 and jo.get("nativeDetailsOpens") is True,
               "js_off_sections_complete", f"newRows={jo.get('newRows')} diffLinks={jo.get('diffLinks')} nativeDetails={jo.get('nativeDetailsOpens')}")

        # 11. Density: measure_html + check_counts against deployed budget file
        # universal 800-word guard cap for new /whats-new (plus ?kind=spell), and
        # density_budget.py CLI exit 0 on shared budget routes.
        budget_routes = {e["route"]: e for e in dbmod.load_budget(BUDGET_FILE)}
        guard = {"route": "/whats-new", "max_reading": 800, "max_map_label_words": 0, "max_dom": None}
        d_breaches = []
        for route in ("/whats-new", "/whats-new?kind=spell"):
            _, _, rh = fetch(route)
            counts = dbmod.measure_html(rh)
            br = dbmod.check_counts(guard, counts)
            d_breaches.extend(br)
            if route == "/whats-new":
                summary_extra["density_reading"] = counts["reading"]
                summary_extra["density_dom"] = counts["dom"]
        cli_r = subprocess.run([sys.executable, DENSITY_SCRIPT, "--base", BASE, "--budget", BUDGET_FILE,
                                "--route", "/diff", "--route", "/", "--route", "/data-releases", "--json"],
                               capture_output=True, text=True, timeout=120)
        report(not d_breaches and cli_r.returncode == 0, "density_budget_gate",
               f"whats_new_reading={summary_extra.get('density_reading')} cap=800 guard_breaches={len(d_breaches)} shared_routes_cli_rc={cli_r.returncode}")

        # 12. Impeccable non-advisory findings at 1440x900 and 390x844.
        imp_bad = {}
        for vp in ("1440x900", "390x844"):
            if os.path.isfile(IMPECCABLE_BIN):
                ir = subprocess.run([IMPECCABLE_BIN, "detect", BASE + "/whats-new", "--json", "--viewport", vp],
                                    env=dict(os.environ, TMPDIR="/tmp/imp-tmp"),
                                    capture_output=True, text=True, timeout=120)
                try:
                    findings = json.loads(ir.stdout or "[]")
                    non_adv = [f for f in findings if not f.get("advisory") and f.get("severity") != "advisory"]
                    imp_bad[vp] = len(non_adv)
                except Exception as e:
                    imp_bad[vp] = -1
            else:
                imp_bad[vp] = -2
        report(imp_bad.get("1440x900") == 0 and imp_bad.get("390x844") == 0,
               "impeccable_0_non_advisory_1440_and_390", json.dumps(imp_bad))
        summary_extra["impeccable_non_advisory"] = imp_bad

        # 13. Canonical evidence screenshots (only when page is 200).
        shot_dir = os.path.join(TMP_WORK, "shots")
        ev_ok = False
        if pw.get("shots_1440_ok"):
            os.makedirs(EVIDENCE_DIR, exist_ok=True)
            for fn in ("ours_whats_new_viewport_1440x900.png", "ours_whats_new_full_1440x900.png",
                       "ours_whats_new_viewport_390x844.png", "ours_whats_new_full_390x844.png"):
                src = os.path.join(shot_dir, fn)
                if os.path.isfile(src):
                    shutil.copyfile(src, os.path.join(EVIDENCE_DIR, fn))
            ev_ok = os.path.isfile(os.path.join(EVIDENCE_DIR, "ours_whats_new_viewport_1440x900.png"))
            # Side-by-side composite against benchmark reference (outside git).
            ref = "/home/ian/notthott-artifacts/parity-refs/fdb_whatsnew.png"
            try:
                from PIL import Image, ImageDraw
                if os.path.isfile(ref):
                    rim = Image.open(ref).convert("RGB")
                    oim = Image.open(os.path.join(EVIDENCE_DIR, "ours_whats_new_viewport_1440x900.png")).convert("RGB")
                    canvas = Image.new("RGB", (rim.width + oim.width, max(rim.height, oim.height) + 36), (20, 22, 26))
                    canvas.paste(rim, (0, 36))
                    canvas.paste(oim, (rim.width, 36))
                    dr = ImageDraw.Draw(canvas)
                    dr.text((16, 12), "ForeverDB What's new reference (fdb_whatsnew.png)", fill=(232, 233, 236))
                    dr.text((rim.width + 16, 12), "Notthott OUR /whats-new (data-verifiable)", fill=(94, 185, 138))
                    canvas.save(os.path.join(EVIDENCE_DIR, "side_by_side_whats_new_1440.png"))
            except Exception as e:
                print("INFO side_by_side_skipped " + str(e)[:120], flush=True)
        report(ev_ok, "screenshots_captured", EVIDENCE_DIR)

with open(os.path.join(TMP_WORK, "result.json"), "w") as f:
    json.dump({"pass_count": pass_count, "fail_count": fail_count, "extra": summary_extra}, f)
PY
PY_RC=$?
if [[ -f "$TMP_WORK/result.json" ]]; then
  P_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["pass_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 0)"
  F_COUNT="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["fail_count"])' "$TMP_WORK/result.json" 2>/dev/null || echo 1)"
  cp "$TMP_WORK/result.json" "${RESULT_JSON_OUT:-/tmp/verify_whats_new_last_result.json}" 2>/dev/null || true
elif [[ "$PY_RC" -ne 0 ]]; then
  echo "FAIL python_harness_crashed rc=$PY_RC"
  F_COUNT=$((F_COUNT + 1))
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
