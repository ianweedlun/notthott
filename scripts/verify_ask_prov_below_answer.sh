#!/usr/bin/env bash
# Self-start a loopback preview. DSN is a PostgreSQL keyword/value string.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19450}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}}"
MAP_ART_DIR="${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}"
export PGOPTIONS='-c default_transaction_read_only=on'

refuse() {
  printf 'FAIL %s\nSUMMARY pass_count=0 fail_count=1\n' "$1"
  exit 1
}
[[ "$PORT" =~ ^[1-9][0-9]{3,4}$ ]] && (( PORT >= 1024 && PORT <= 65535 && PORT != 8123 )) || refuse 'invalid or production port'
[[ "$DSN" != *://* ]] || refuse 'DSN must use keyword/value syntax'
listeners="$(ss -H -tln "sport = :$PORT")" || refuse 'could not inspect listening ports'
[[ -z "$listeners" ]] || refuse "port already in use: $PORT"
work="$(mktemp -d)" || refuse 'mktemp failed'
pid=''
cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
(cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott) || refuse 'preview build failed'
"$work/notthott" serve --dsn "$DSN options='-c default_transaction_read_only=on'" \
  --addr "127.0.0.1:$PORT" --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
  --map-art-dir "$MAP_ART_DIR" >"$work/server.log" 2>&1 &
pid=$!
url="http://127.0.0.1:$PORT"
ready=0
for _ in $(seq 1 150); do
  kill -0 "$pid" 2>/dev/null || break
  if curl -fsS --max-time 1 -o /dev/null "$url/ask" 2>/dev/null; then
    ready=1
    break
  fi
  sleep 0.2
done
[[ "$ready" == 1 ]] || refuse 'preview did not become ready'

# Use the existing Playwright install; allow NODE_PATH overrides for other hosts.
if ! node -e 'require.resolve("playwright")' 2>/dev/null; then
  for path in "$HOME"/.npm/_npx/*/node_modules; do
    if [[ -d "$path/playwright" ]]; then
      export NODE_PATH="$path${NODE_PATH:+:$NODE_PATH}"
      break
    fi
  done
fi

set +e
python3 - "$url" <<'PY' | tee "$work/http.log"
from html.parser import HTMLParser
import re
import sys
from urllib.parse import urlencode
from urllib.request import urlopen

base = sys.argv[1]
label = 'Where this came from'
queries = [
    'who teaches Frostbolt rank 1',
    'What level is Westfall?',
    'mana cost of Frostbolt',
    "What are the rewards for Jitters' Growling Gut?",
    'flights from Stormwind',
    'What quests does Marshal McBride give?',
    'How much gold does An Earnest Proposition cost?',
    'Where is Jitters?',
    'What level is Duskwood?',
    'flights from Ironforge',
]


class AnswerPage(HTMLParser):
    def __init__(self):
        super().__init__()
        self.stack = []
        self.nodes = []

    def handle_starttag(self, tag, attrs):
        node = {'tag': tag, 'attrs': dict(attrs), 'start': self.getpos(),
                'parents': tuple(p['start'] for p in self.stack), 'text': []}
        self.nodes.append(node)
        if tag not in 'area base br col embed hr img input link meta param source track wbr'.split():
            self.stack.append(node)

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)
        self.handle_endtag(tag)

    def handle_endtag(self, tag):
        for i in range(len(self.stack) - 1, -1, -1):
            if self.stack[i]['tag'] == tag:
                self.stack[i]['end'] = self.getpos()
                del self.stack[i:]
                break

    def handle_data(self, data):
        for node in self.stack:
            if node['tag'] in ('section', 'summary', 'details'):
                node['text'].append(data)


def verify(query):
    url = base + '/ask?' + urlencode({'q': query})
    with urlopen(url, timeout=30) as resp:
        assert resp.status == 200 and resp.geturl() == url, (resp.status, resp.geturl())
        raw = resp.read().decode()
    page = AnswerPage()
    page.feed(raw)
    page.close()
    cards = [n for n in page.nodes if n['tag'] == 'section' and 'data-ask-status' in n['attrs']]
    assert len(cards) == 1, f'answer cards={len(cards)}'
    card, = cards
    assert card['attrs']['data-ask-status'] not in ('error', 'not_found'), card['attrs']
    details = [n for n in page.nodes if n['tag'] == 'details']
    inside = [n for n in page.nodes if card['start'] in n['parents']]
    assert not any(n['tag'] == 'details' and label in ''.join(n['text']) for n in inside), 'provenance details inside answer card'
    assert not any(n['tag'] == 'details' and 'prov-drawer' in n['attrs'].get('class', '').split() for n in inside), 'prov-drawer details inside answer card'
    assert not any('ask-prov-footer' in n['attrs'].get('class', '').split() for n in inside), 'provenance footer inside answer card'
    assert label not in ''.join(card['text']), 'provenance text inside answer card'
    summaries = [n for n in page.nodes if n['tag'] == 'summary' and ''.join(n['text']).strip() == label]
    assert len(summaries) == 1, f'provenance summaries={len(summaries)}'
    provenance, = [n for n in details if n['start'] in summaries[0]['parents']]
    footer, = [n for n in page.nodes if n['tag'] == 'footer']
    result, = [n for n in page.nodes if n['attrs'].get('id') == 'ask-result']
    assert result['start'] in provenance['parents'], 'disclosure outside swap target'
    assert card['end'] < provenance['start'] < provenance['end'] < footer['start'], 'wrong page order'
    assert 'open' not in provenance['attrs'], 'disclosure initially open'
    lines = raw.splitlines(keepends=True)
    def offset(pos):
        return sum(map(len, lines[:pos[0] - 1])) + pos[1]
    assert re.search(r'layers:|build:', raw[offset(provenance['start']):offset(provenance['end'])])
    assert label in raw
    return card['attrs']['data-ask-status']


for query in queries:
    try:
        status = verify(query)
        print(f'PASS HTTP {query}: 200 {status}; one collapsed disclosure after card and before footer')
    except Exception as exc:
        print(f'FAIL HTTP {query}: {type(exc).__name__}: {exc}')
PY
http_rc=${PIPESTATUS[0]}
node - "$url" <<'JS' | tee "$work/browser.log"
const assert = require('node:assert/strict');
const { chromium } = require('playwright');
const base = process.argv[2];
const label = 'Where this came from';
const queries = ['What level is Westfall?', "What are the rewards for Jitters' Growling Gut?", 'flights from Stormwind'];
const second = 'mana cost of Frostbolt';

async function placement(page) {
  const card = page.locator('#ask-result section[data-ask-status]');
  assert.equal(await card.count(), 1);
  assert.equal(await card.locator('details').filter({ hasText: label }).count(), 0, 'provenance details inside answer card');
  assert.equal(await card.locator('details.prov-drawer').count(), 0, 'prov-drawer details inside answer card');
  assert.equal(await card.locator('.ask-prov-footer').count(), 0, 'provenance footer inside answer card');
  assert.ok(!(await card.textContent()).includes(label), 'provenance text inside answer card');
  const details = page.locator("details:has-text('Where this came from')");
  const summary = page.getByText(label, { exact: true });
  assert.equal(await details.count(), 1);
  assert.equal(await summary.count(), 1);
  assert.ok(await summary.isVisible());
  assert.ok(await details.evaluate(d => {
    const card = document.querySelector('#ask-result section[data-ask-status]');
    const footer = document.querySelector('footer');
    return d.closest('#ask-result') && !card.contains(d) &&
      (card.compareDocumentPosition(d) & Node.DOCUMENT_POSITION_FOLLOWING) &&
      (d.compareDocumentPosition(footer) & Node.DOCUMENT_POSITION_FOLLOWING);
  }));
  return details;
}

async function minFont(scope) {
  return scope.evaluate(root => {
    const sizes = [parseFloat(getComputedStyle(root).fontSize)];
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let text; (text = walker.nextNode());) {
      const el = text.parentElement;
      if (!text.data.trim() || el.closest('script,style,template') ||
          getComputedStyle(el).visibility !== 'visible') continue;
      const range = document.createRange();
      range.selectNodeContents(text);
      if (Array.from(range.getClientRects()).some(r => r.width && r.height)) {
        sizes.push(parseFloat(getComputedStyle(el).fontSize));
      }
    }
    return Math.min(...sizes);
  });
}

async function verify(page, query, width) {
  const params = new URLSearchParams({ q: query });
  const resp = await page.goto(`${base}/ask?${params}`);
  assert.equal(resp.status(), 200);
  const mainSize = await minFont(page.locator('main'));
  assert.ok(mainSize >= 12, `main min font ${mainSize}px`);
  const details = await placement(page);
  assert.equal(await details.getAttribute('open'), null);
  await details.locator('summary').click();
  assert.ok(await details.evaluate(d => d.open));
  assert.match(await details.innerText(), /layers:|build:/);
  const detailSize = await minFont(details);
  assert.ok(detailSize >= 12, `open details min font ${detailSize}px`);
  const scrollWidth = () => page.evaluate(() => document.documentElement.scrollWidth);
  assert.ok(await scrollWidth() <= width, 'horizontal overflow with open disclosure');

  await page.waitForFunction(() => !!window.htmx);
  const card = page.locator('#ask-result section[data-ask-status]');
  const oldCard = await card.elementHandle();
  const oldIntent = await card.getAttribute('data-ask-intent');
  const form = page.locator('form[hx-target="#ask-result"]');
  await form.getByRole('searchbox').fill(second);
  const [swap] = await Promise.all([
    page.waitForResponse(r => r.request().headers()['hx-request'] === 'true' &&
      new URL(r.url()).pathname === '/ask' && new URL(r.url()).searchParams.get('q') === second),
    form.getByRole('button', { name: 'Ask', exact: true }).click(),
  ]);
  assert.equal(swap.status(), 200);
  assert.ok(!(await swap.text()).includes('<html'), 'HTMX returned a full document');
  await page.waitForFunction(el => !el.isConnected, oldCard);
  assert.notEqual(await card.getAttribute('data-ask-intent'), oldIntent);
  const swapped = await placement(page);
  assert.equal(await swapped.getAttribute('open'), null);
  assert.ok(await scrollWidth() <= width, 'horizontal overflow after swap');
  return `main ${mainSize}px, open details ${detailSize}px; HTMX 200, one collapsed disclosure, width ${await scrollWidth()}px`;
}

(async () => {
  const browser = await chromium.launch();
  try {
    for (const [width, height] of [[1440, 900], [390, 844]]) {
      for (const query of queries) {
        const page = await browser.newPage({ viewport: { width, height }, isMobile: false });
        page.setDefaultTimeout(10000);
        try {
          console.log(`PASS browser ${width}x${height} ${query}: ${await verify(page, query, width)}`);
        } catch (err) {
          console.log(`FAIL browser ${width}x${height} ${query}: ${err.message}`);
        } finally {
          await page.close();
        }
      }
    }
  } finally {
    await browser.close();
  }
})().catch(err => { console.log(`FAIL browser startup/run: ${err.message}`); process.exitCode = 1; });
JS
browser_rc=${PIPESTATUS[0]}
set -e
pass=$(awk '/^PASS / {n++} END {print n+0}' "$work/http.log" "$work/browser.log")
fail=$(awk '/^FAIL / {n++} END {print n+0}' "$work/http.log" "$work/browser.log")
if (( fail == 0 && (http_rc != 0 || browser_rc != 0 || pass != 16) )); then
  echo 'FAIL verifier did not complete all checks'
  fail=1
fi
printf 'SUMMARY pass_count=%s fail_count=%s\n' "$pass" "$fail"
(( fail == 0 ))
