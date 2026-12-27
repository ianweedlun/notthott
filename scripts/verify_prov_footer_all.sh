#!/usr/bin/env bash
# Preview uses a read-only DB session; deployed baseline is GET-only on :8123.
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
port=${PORT:-19440}
export PGOPTIONS='-c default_transaction_read_only=on'
export DSN=${DSN:-'dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql'}
export CHROME_BIN=${CHROME_BIN:-$HOME/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}
export SCREENSHOT=${SCREENSHOT:-$HOME/notthott-artifacts/prov-footer-talent-clean.png}
server=
work=
finish() {
  local rc=$?
  if [[ -n "$server" ]]; then
    kill "$server" 2>/dev/null || true
    wait "$server" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  exit "$rc"
}
trap finish EXIT
trap 'exit 1' INT TERM
fail() {
  printf 'FAIL %s\nSUMMARY pass_count=0 fail_count=1\n' "$1"
  exit 1
}
[[ "$port" =~ ^[0-9]{1,5}$ ]] || fail 'invalid port'
port=$((10#$port))
(( port >= 1024 && port <= 65535 && port != 8123 )) || fail 'unsafe preview port'
listeners=$(ss -H -tln "sport = :$port") || fail 'listener check failed'
[[ -z "$listeners" ]] || fail 'preview port occupied'
if [[ "$DSN" == postgres://* || "$DSN" == postgresql://* ]]; then
  fail 'use a libpq keyword DSN for the read-only preview'
fi
[[ "$DSN" == *options=* ]] || DSN="$DSN options='-c default_transaction_read_only=on'"
[[ $(psql "$DSN" -XAt -c 'SHOW default_transaction_read_only') == on ]] || fail 'database session is not read-only'
work=$(mktemp -d "$HOME/.cache/pf.XXXXXX") || fail 'cannot make ext4 work directory'
export TMPDIR="$work" GOTMPDIR="$work" BASE_URL="http://127.0.0.1:$port"
(cd "$root/head" && go build -o "$work/notthott" ./cmd/notthott) || fail 'preview build failed'
NOTTHOTT_TALENT_BG_DIR="${TALENT_BG_DIR:-$HOME/notthott-artifacts/talent-tree-bg-71542}" \
  "$work/notthott" serve --dsn "$DSN" --addr "127.0.0.1:$port" \
  --icons-dir "${ICONS_DIR:-$HOME/notthott-icons}" >"$work/server.log" 2>&1 &
server=$!
ready=0
for _ in $(seq 1 150); do
  kill -0 "$server" 2>/dev/null || break
  if curl -fsS --max-time 2 "$BASE_URL/items/25" -o /dev/null 2>/dev/null; then
    ready=1
    break
  fi
  sleep 0.2
done
if [[ "$ready" != 1 ]] || ! kill -0 "$server" 2>/dev/null; then
  tail -20 "$work/server.log"
  fail 'preview not ready'
fi

/usr/bin/python3 - <<'PY'
import json
import os
import re
from contextlib import contextmanager
from pathlib import Path
from urllib.request import urlopen

from bs4 import BeautifulSoup
from playwright.sync_api import expect, sync_playwright

base = os.environ['BASE_URL']
prod = 'http://127.0.0.1:8123'
drawer = 'details.prov-drawer'
opening = '<details class="prov-drawer text-xs">'
raw_routes = set('/items/25 /spells/116 /quests/5 /npcs/3047 /zones/12 /rares/100 /dungeons/109 /races/1'.split())
api_routes = '/api/v1/items/25 /api/v1/spells/116 /api/v1/quests/5 /api/v1/npcs/3047'.split()
routes = '''/items/25 /items/10057 /spells/116 /quests/5 /npcs/3047 /npcs/100
/zones/12 /zones/15 /maps /talents/warrior /talents/mage /talents/druid /travel
/rares/100 /rares /trainers/927 /mounts/6 /pets/1 /races/1 /dungeons/109
/item-sets/1576 /events/1 /titles/1017 /reputation /factions/469'''.split()
passes = failures = 0


@contextmanager
def check(name):
    global passes, failures
    try:
        yield
    except Exception as error:
        failures += 1
        print(f'FAIL {name}: {error}', flush=True)
    else:
        passes += 1
        print(f'PASS {name}', flush=True)


def fetch(origin, route):
    with urlopen(origin + route, timeout=25) as response:
        assert response.status == 200 and response.url == origin + route, (response.status, response.url)
        return response.read().decode('utf-8')


def values(doc):
    sets = {key: set() for key in ('raw', 'build', 'layer', 'source')}
    for tag in doc.select(drawer):
        sets['raw'].update(node.get_text() for node in tag.select('code'))
        for node in tag.select('span'):
            if node.find(recursive=False):
                continue
            text = node.get_text(strip=True)
            if text.endswith(':') and text[:-1] in ('build', 'layer', 'source'):
                value = node.parent.get_text().partition(':')[2].strip()
                if value:
                    sets[text[:-1]].add(value)
            for key in ('build', 'layer', 'source'):
                if text.startswith(key + '='):
                    sets[key].add(text.partition('=')[2].strip())
    return sets


for route in routes:
    with check(f'ssr {route}'):
        old = BeautifulSoup(fetch(prod, route), 'html.parser')
        html = fetch(base, route)
        new = BeautifulSoup(html, 'html.parser')
        assert new.select_one('main') and new.select_one('footer'), 'missing page shell'
        assert not new.select(f'main {drawer}, main .tcell-drawer'), 'inline provenance'
        assert not [th for th in new.select('main th') if th.get_text(strip=True).lower() == 'provenance'], 'provenance column'
        old_count = len(old.select(drawer))
        footer = new.select('footer ' + drawer)
        assert len(new.select(drawer)) == len(footer) == int(bool(old_count)), (old_count, len(footer))
        if footer:
            assert opening in html and not footer[0].has_attr('open'), 'expected exact closed opening tag'
            assert footer[0].select_one(':scope > summary').get_text(strip=True) == 'Provenance'
            assert footer[0].select_one(':scope > div[data-page-prov-footer]') and not footer[0].select('details')
        if route.startswith('/talents/'):
            assert not new.select('article.talent-cell details'), 'talent cell details remain'
        print(f'ROUTE {route} prod={old_count} main=0 footer={len(footer)}')
        if route in raw_routes:
            before, after = values(old), values(new)
            assert before['raw'] and before['layer'], 'production evidence missing'
            for key in before:
                assert before[key] <= after[key], f'{key}: {len(before[key] - after[key])} baseline values missing'
            print('SETS', route, ' '.join(f'{key}={len(before[key])}/{len(after[key])}' for key in before))


def provenance_fields(obj):
    if isinstance(obj, dict):
        return {key: value for key, value in obj.items() if key in ('fields', 'provenance')}
    return {}


for route in api_routes:
    with check(f'api {route}'):
        before = provenance_fields(json.loads(fetch(prod, route)))
        after = provenance_fields(json.loads(fetch(base, route)))
        assert before and before == after, 'top-level API provenance is missing or changed'


with check('chromium run'), sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ['CHROME_BIN'], headless=True)
    for width, height in ((1440, 900), (390, 844)):
        context = browser.new_context(viewport={'width': width, 'height': height}, is_mobile=False)
        page = context.new_page()
        page.set_default_timeout(6000)
        for route in '/items/25 /spells/116 /quests/5 /zones/12 /talents/warrior /travel'.split():
            with check(f'open/footer {width}x{height} {route}'):
                assert page.goto(base + route, wait_until='domcontentloaded').status == 200
                expect(page.locator('main ' + drawer)).to_have_count(0)
                box = page.locator('footer ' + drawer)
                summary = box.locator('summary')
                expect(box).to_have_count(1)
                assert box.get_attribute('open') is None
                summary.click()
                assert box.evaluate('(d) => d.open')
                assert box.locator('details').count() == 0
                text = box.inner_text().lower()
                assert 'layer' in text and ('source' in text or 'build' in text), 'missing layer and source/build evidence'
                sizes = box.evaluate('''d => {
                    const sizes = [], nodes = document.createTreeWalker(d, NodeFilter.SHOW_TEXT);
                    while (nodes.nextNode()) {
                        const n = nodes.currentNode, el = n.parentElement;
                        if (n.textContent.trim() && el.checkVisibility({checkVisibilityCSS:true}))
                            sizes.push(parseFloat(getComputedStyle(el).fontSize));
                    }
                    return sizes;
                }''')
                assert sizes and min(sizes) >= 12, f'minimum font: {min(sizes, default=0)}px'
                assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), 'opened drawer causes horizontal overflow'
                summary.click()
                assert not box.evaluate('(d) => d.open')
                assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), 'closed page has horizontal overflow'
        for route in ('/talents/warrior', '/talents/mage'):
            with check(f'talent main copy {width} {route}'):
                assert page.goto(base + route, wait_until='domcontentloaded').status == 200
                text = page.locator('main').inner_text()
                assert not re.search(r'\bprovenance\b|TalentTab\.', text, re.I)
        with check(f'talent allocate and hover {width}'):
            assert page.goto(base + '/talents/warrior', wait_until='load').status == 200
            cells = page.locator('article.talent-cell[data-tier="0"]:has(img.talent-icon)')
            assert cells.count() >= 3, 'need three eligible talent icons'
            for i in range(3):
                cell = cells.nth(i)
                before = int(cell.get_attribute('data-rank'))
                cell.locator('img.talent-icon').click()
                expect(cell).to_have_attribute('data-rank', str(before + 1))
            expect(page.locator('article details[open], .tcell-drawer, footer ' + drawer + '[open]')).to_have_count(0)
            icon = cells.nth(2).locator('img.talent-icon')
            icon.evaluate("el => el.scrollIntoView({block:'center'})")
            page.wait_for_timeout(250)
            page.mouse.move(1, 1)
            rect = icon.bounding_box()
            page.mouse.move(rect['x'] + rect['width']/2, rect['y'] + rect['height']/2)
            tooltip = page.locator('#talent-tooltip')
            expect(tooltip).to_be_visible()
            expect(tooltip.locator('.tt-prov, [data-tip-prov]')).to_have_count(0)
            assert not re.search(r'\bprovenance\b|TalentTab\.', tooltip.inner_text(), re.I)
            if width == 1440:
                dest = Path(os.environ['SCREENSHOT'])
                dest.parent.mkdir(parents=True, exist_ok=True)
                page.screenshot(path=str(dest))
        context.close()
    browser.close()

print(f'SUMMARY pass_count={passes} fail_count={failures}')
raise SystemExit(bool(failures))
PY
