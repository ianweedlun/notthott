#!/usr/bin/env bash
# Verify deterministic Ask compare routing, live SQL names, schema and rendered tables.
# Requires PostgreSQL CLI, Python jsonschema, Node Playwright/Chromium and Impeccable.
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
PORT=${PORT:-19460}
DSN=${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}
export PGOPTIONS='-c default_transaction_read_only=on'
PROD_BASE=${PROD_BASE:-http://127.0.0.1:8123}
DENSITY_BUDGET=${DENSITY_BUDGET:-/home/ian/notthott-serve/deploy/toolkit/density-budget.json}
DETECTOR=${DETECTOR:-$HOME/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable}
export PROD_BASE DETECTOR
pass=0 fail=0 server='' work=''
cleanup() {
  local rc=$?
  if [[ -n "$server" ]]; then
    kill "$server" 2>/dev/null || true
    wait "$server" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  if (( rc != 0 && fail == 0 )); then fail=1; fi
  printf 'SUMMARY pass_count=%s fail_count=%s\n' "$pass" "$fail"
  if (( fail != 0 )); then exit 1; fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
check() {
  local label=$1
  shift
  if "$@"; then printf 'PASS %s\n' "$label"; pass=$((pass+1));
  else printf 'FAIL %s\n' "$label"; fail=$((fail+1)); fi
}
refuse() { printf 'FAIL %s\n' "$1" >&2; exit 1; }
if [[ ! "$PORT" =~ ^[1-9][0-9]{3,4}$ ]] || (( PORT < 1024 || PORT > 65535 || PORT == 8123 )); then
  refuse 'invalid or production port'
fi
[[ "$DSN" != *://* ]] || refuse 'DSN must use keyword/value syntax'
listeners=$(ss -H -tln "sport = :$PORT") || refuse 'could not inspect listening ports'
[[ -z "$listeners" ]] || refuse "port already in use: $PORT"
CDP_PORT=${CDP_PORT:-$((PORT+1))}
if [[ ! "$CDP_PORT" =~ ^[1-9][0-9]{3,4}$ ]] || (( CDP_PORT < 1024 || CDP_PORT > 65535 || CDP_PORT == 8123 || CDP_PORT == PORT )); then
  refuse 'invalid DevTools port'
fi
listeners=$(ss -H -tln "sport = :$CDP_PORT") || refuse 'could not inspect DevTools port'
[[ -z "$listeners" ]] || refuse "DevTools port already in use: $CDP_PORT"
export CDP_PORT
work=$(mktemp -d "${TMPDIR:-/tmp}/verify-compare.XXXXXX")
DSN_RO="$DSN options='-c default_transaction_read_only=on'"
export BASE="http://127.0.0.1:$PORT" WORK="$work"
(cd head && go build -o "$work/notthott" ./cmd/notthott) || refuse 'preview build failed'
serve_args=(--dsn "$DSN_RO" --addr "127.0.0.1:$PORT" --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}")
map_art=${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}
models=${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}
if [[ -d "$map_art" ]]; then serve_args+=(--map-art-dir "$map_art"); fi
if [[ -d "$models" ]]; then serve_args+=(--models-dir "$models"); fi
"$work/notthott" serve "${serve_args[@]}" > "$work/server.log" 2>&1 &
server=$!
ready() {
  for _ in {1..100}; do
    kill -0 "$server" 2>/dev/null || break
    if curl -fs --max-time 1 "$BASE/ask" -o /dev/null; then return 0; fi
    sleep .2
  done
  return 1
}
if ! ready; then tail -n 20 "$work/server.log" >&2; refuse 'preview did not become ready'; fi

live_eval() {
  local rc=0
  (cd head && NOTTHOTT_DSN="$DSN_RO" go test -count=1 -run '^TestAskEvalAll302Live$' -v ./internal/askengine/) > "$work/eval.log" 2>&1 || rc=$?
  tail -n 10 "$work/eval.log"
  (( rc == 0 )) && grep -q 'total=\([0-9]\+\) pass=\1 fail=0$' "$work/eval.log" && ! grep -q -- '--- SKIP' "$work/eval.log"
}
check live_eval_365 live_eval
check apiv1_tests bash -c 'cd head && NOTTHOTT_DSN= go test -count=1 ./internal/surfaces/apiv1/...'

[[ $(psql "$DSN_RO" -XAt -v ON_ERROR_STOP=1 -c 'SHOW transaction_read_only') == on ]] || refuse 'DB is not read-only'
psql "$DSN_RO" -XAt -v ON_ERROR_STOP=1 -c "
  SELECT json_agg(json_build_array(kind, entity_id, value_json))
  FROM public.v_field_provenance WHERE property='name' AND
    ((kind='zone' AND entity_id IN ('12','15')) OR (kind='item_set' AND entity_id IN ('1','121')))
" > "$work/names.json"

check live_json_sql_openapi python3 -B - <<'PY'
import json
import os
from pathlib import Path
import sys
from urllib.parse import urlencode
from urllib.request import urlopen

from jsonschema import Draft202012Validator

base = os.environ['BASE']
work = Path(os.environ['WORK'])
sys.path.insert(0, 'toolkit/scripts')
from density_budget import measure_html


def get(path, query=None):
    suffix = '?' + urlencode({'q': query}) if query else ''
    with urlopen(base + path + suffix, timeout=20) as response:
        assert response.status == 200
        return response.read().decode()


spec = json.loads(get('/api/v1/openapi.json'))
validator = Draft202012Validator({'$ref': '#/components/schemas/AskResult', 'components': spec['components']})


def answer(query, intent, status='answered'):
    result = json.loads(get('/api/v1/ask', query))
    validator.validate(result)
    assert (result['status'], result['intent']) == (status, intent), (query, result)
    print(f'{query}: {status} {intent} main={result["main"]!r}')
    return result


sql = {(kind, ident): name for kind, ident, name in json.loads((work / 'names.json').read_text())}
assert len(sql) == 4 and all(isinstance(n, str) and n.strip() for n in sql.values()), sql
fixtures = []
for kind, mode, route, ids, queries in [
    ('zone', 'zones', '/zones/', (12, 15), ['compare zone 12 and 15', 'compare zones 12 and 15']),
    ('item_set', 'sets', '/item-sets/', (1, 121), ['compare sets 1 and 121', 'compare item sets 1 and 121', 'compare set 1 and 121']),
]:
    names = [sql[kind, str(i)] for i in ids]
    links = [route + str(i) for i in ids]
    for query in queries:
        result = answer(query, 'compare.' + mode)
        assert all(name in result['main'] for name in names), result['main']
        view = result['view']
        assert (view['kind'], view['mode']) == ('compare_records', mode), view
        row, = [r for r in view['rows'] if r.get('is_entity_row')]
        for side, ident, name, link in zip(('left', 'right'), ids, names, links):
            assert (row[side + '_id'], row[side + '_name'], row[side + '_href']) == (ident, name, link), row
        print(f'  full-page density: {measure_html(get("/ask", query))}')
        fixtures.append([query, list(zip(links, names))])
for query, mode in [
    ('compare 14047 and 25', 'items'), ('compare spell 116 and 205', 'spells'),
    ('compare quest 5 and 6', 'quests'), ('compare npc 3047 and 4568', 'npcs'),
]:
    answer(query, 'compare.' + mode)
for query in ('compare zone 12 and spell 116', 'compare zone 12 and item 25', 'compare sets 1 and item 121'):
    result = json.loads(get('/api/v1/ask', query))
    validator.validate(result)
    assert result['status'] == 'clarify' and result['reason'] == 'mixed_entity_types_not_supported', result
    print(f'{query}: {result["status"]} {result["reason"]}')
answer('compare zone 99999999 and 88888888', 'compare.zones', 'not_found')
result = answer('compare zones The Great Sea and Dustwallow Marsh', 'compare.zones', 'ambiguous')
assert len(result['candidates']) > 1 and all(c['kind'] == 'zone' for c in result['candidates']), result
(work / 'fixtures.json').write_text(json.dumps(fixtures))
PY

check deployed_density_budget python3 -B toolkit/scripts/density_budget.py --base "$BASE" --budget "$DENSITY_BUDGET" --json
if [[ -z "${NODE_PATH:-}" ]]; then
  for path in "$HOME"/.npm/_npx/*/node_modules; do
    if [[ -d "$path/playwright" ]]; then export NODE_PATH="$path"; break; fi
  done
fi
check rendered_tables node - <<'JS'
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { chromium } = require('playwright');
(async () => {
  const fixtures = JSON.parse(fs.readFileSync(`${process.env.WORK}/fixtures.json`, 'utf8'));
  const browser = await chromium.launch({ args: ['--no-sandbox'] });
  try {
    for (const [width, height] of [[1440, 900], [390, 844]]) {
      for (const javaScriptEnabled of [false, true]) {
        const ctx = await browser.newContext({ viewport: {width, height}, isMobile: false, javaScriptEnabled });
        try {
          const page = await ctx.newPage();
          for (const [query, links] of fixtures) {
            const url = `${process.env.BASE}/ask?${new URLSearchParams({q: query})}`;
            assert.equal((await page.goto(url)).status(), 200);
            const table = page.locator('#ask-result table');
            assert.equal(await table.count(), 1, query);
            assert.ok(await table.isVisible(), query);
            for (const [href, name] of links) {
              assert.deepEqual(await table.locator(`a[href="${href}"]`).allTextContents(), [`[${name}]`]);
              assert.equal((await page.request.get(new URL(href, url).href)).status(), 200, href);
            }
            const minPx = await table.locator('th, td, td a, td span').evaluateAll(nodes =>
              Math.min(...nodes.map(node => parseFloat(getComputedStyle(node).fontSize))));
            const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
            assert.ok(minPx >= 12 && overflow === 0, `${query}: min=${minPx}px overflow=${overflow}px`);
            console.log(`${query}: ${width}x${height} JS=${javaScriptEnabled} min=${minPx}px overflow=${overflow}px`);
          }
        } finally { await ctx.close(); }
      }
    }
  } finally { await browser.close(); }
})().catch(err => { console.error(err); process.exitCode = 1; });
JS

check impeccable_no_new_findings node - <<'JS'
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const { chromium } = require('playwright');
const { BASE, PROD_BASE, CDP_PORT, DETECTOR, WORK, ...env } = process.env;
delete env.IMPECCABLE_BIN; // The launcher reserves this for its native engine.
async function findings(page, base, query) {
  const url = `${base}/ask?${new URLSearchParams({q: query})}`;
  assert.equal((await page.goto(url)).status(), 200);
  const p = spawnSync(DETECTOR, ['detect', '--cdp', CDP_PORT, '--target', url, '--json'],
                      { env, encoding: 'utf8', timeout: 60000 });
  assert.ok(p.status === 0 || p.status === 2, `${url}: ${p.error || p.stderr}`);
  const data = JSON.parse(p.stdout);
  const rows = Array.isArray(data) ? data : data.findings;
  const result = {primary: new Set(), advisory: new Set()};
  for (const f of rows) {
    result[f.advisory === true || f.severity === 'advisory' ? 'advisory' : 'primary'].add(
      JSON.stringify([f.rule || f.antipattern, f.selector, f.snippet]).replaceAll(url, '<target>').replaceAll(base, '<base>'));
  }
  return result;
}
(async () => {
  const fixtures = JSON.parse(fs.readFileSync(`${WORK}/fixtures.json`, 'utf8'));
  const browser = await chromium.launch({ args: ['--no-sandbox', '--remote-debugging-address=127.0.0.1', `--remote-debugging-port=${CDP_PORT}`] });
  const added = [];
  try {
    for (const [width, height] of [[1440, 900], [390, 844]]) {
      const page = await browser.newPage({ viewport: {width, height}, isMobile: false });
      try {
        for (const [query] of fixtures) {
          const before = await findings(page, PROD_BASE, query);
          const after = await findings(page, BASE, query);
          const newPrimary = [...after.primary].filter(f => !before.primary.has(f));
          const newAdvisory = [...after.advisory].filter(f => !before.advisory.has(f));
          added.push(...newPrimary.map(f => [query, `${width}x${height}`, f]));
          console.log(`${query}: ${width}x${height} primary prod=${before.primary.size} candidate=${after.primary.size} new=${newPrimary.length}; advisory prod=${before.advisory.size} candidate=${after.advisory.size} new=${newAdvisory.length}`);
        }
      } finally { await page.close(); }
    }
  } finally { await browser.close(); }
  assert.deepEqual(added, []);
})().catch(err => { console.error(err); process.exitCode = 1; });
JS

kill "$server"
wait "$server" 2>/dev/null || true
server=''
listeners=$(ss -H -tln "sport = :$PORT")
[[ -z "$listeners" ]] || refuse "preview port not released: $PORT"
listeners=$(ss -H -tln "sport = :$CDP_PORT")
[[ -z "$listeners" ]] || refuse "DevTools port not released: $CDP_PORT"
check port_released true
(( fail == 0 ))
