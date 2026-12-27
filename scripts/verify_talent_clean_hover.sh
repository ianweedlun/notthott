#!/usr/bin/env bash
# Real Chromium checks of the local preview. MODE=prefixed probes production
# with GET only and exits 1 with PRE_FIX_SIGNATURE if it sees the old tooltip.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19350}"
export MODE="${MODE:-candidate}"
export CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
export PGOPTIONS='-c default_transaction_read_only=on'

server_pid=
work=
finish() {
  local rc=$?
  if [[ -n "$server_pid" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  if (( rc != 0 && rc != 10 )); then
    echo 'FAIL verifier did not finish'
    echo 'SUMMARY pass_count=0 fail_count=1'
  fi
  if (( rc == 10 )); then rc=1; fi
  exit "$rc"
}
trap finish EXIT
trap 'exit 1' INT TERM

if [[ ! "$PORT" =~ ^0*([0-9]{1,5})$ ]]; then
  echo "FAIL invalid port: $PORT"
  exit 2
fi
PORT=$((10#${BASH_REMATCH[1]}))
if (( PORT < 1024 || PORT > 65535 || PORT == 8123 )); then
  echo "FAIL refused port: $PORT"
  exit 2
fi

# Short ext4 path: Chromium appends a Unix socket to its profile path.
work=$(mktemp -d "$HOME/.cache/th.XXXXXX")
export TMPDIR="$work" GOTMPDIR="$work"
case "$MODE" in
  candidate)
    listeners=$(ss -H -tln "sport = :$PORT")
    if [[ -n "$listeners" ]]; then
      echo "FAIL occupied port: $PORT"
      exit 2
    fi
    DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
    if [[ "$DSN" != *options=* ]]; then
      DSN="$DSN options='-c default_transaction_read_only=on'"
    fi
    if [[ "$(psql "$DSN" -XAt -c 'SHOW default_transaction_read_only')" != on ]]; then
      echo 'FAIL preview database session is not read-only'
      exit 1
    fi
    (cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott)
    export BASE_URL="http://127.0.0.1:$PORT"
    NOTTHOTT_TALENT_BG_DIR="${TALENT_BG_DIR:-/home/ian/notthott-artifacts/talent-tree-bg-71542}" \
      "$work/notthott" serve --dsn "$DSN" --addr "127.0.0.1:$PORT" \
      --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$work/server.log" 2>&1 &
    server_pid=$!
    ready=0
    for _ in $(seq 1 150); do
      kill -0 "$server_pid" 2>/dev/null || break
      if curl -fsS --max-time 2 "$BASE_URL/talents" -o /dev/null 2>/dev/null; then
        ready=1
        break
      fi
      sleep 0.2
    done
    if [[ "$ready" != 1 ]] || ! kill -0 "$server_pid" 2>/dev/null; then
      echo 'FAIL preview not ready'
      tail -20 "$work/server.log"
      exit 1
    fi
    ;;
  prefixed) export BASE_URL='http://127.0.0.1:8123' ;;
  *) echo "FAIL unknown MODE: $MODE"; exit 2 ;;
esac

/usr/bin/python3 - <<'PY'
import json
import os
import re
import sys
from contextlib import contextmanager

from playwright.sync_api import expect, sync_playwright

base = os.environ['BASE_URL']
cell_selector = 'article.talent-cell[data-talent-id]'
prov_selector = '#talent-tooltip .tt-prov, #talent-tooltip [data-tip-prov]'
prov_text = re.compile(r'source\s*:|build\s*:|client:[a-z]|world:[a-z]|statement model|layer:', re.I)
formula = re.compile(r'\$(?:[a-z0-9]|/\d)', re.I)
passes = failures = 0


@contextmanager
def check(name):
    global passes, failures
    try:
        yield
    except Exception as error:
        failures += 1
        print(f'FAIL {name}: {error}')
    else:
        passes += 1
        print(f'PASS {name}')


def load(page, path):
    response = page.goto(base + path, wait_until='load')
    assert response.status == 200 and page.url == base + path, (response.status, page.url)


def hover(page, cell):
    page.mouse.move(1, 1)
    cell.evaluate("el => el.scrollIntoView({block: 'center', inline: 'center'})")
    page.evaluate('() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))')
    box = cell.bounding_box()
    page.mouse.move(box['x'] + box['width'] / 2, box['y'] + box['height'] / 2)
    tip = page.locator('#talent-tooltip')
    expect(tip).to_be_visible()
    expect(tip.locator('.tt-name')).to_have_text(cell.locator('.tcell-name').inner_text().strip().strip('[]'))
    return tip


def inspect(page, cell):
    tip = hover(page, cell)
    desc = tip.locator('.tt-desc')
    expect(desc).to_have_attribute('data-ready', '1')
    text = tip.inner_text()
    assert not tip.evaluate('el => el.hidden'), 'tooltip is hidden'
    assert page.locator(prov_selector).count() == 0, 'tooltip contains a provenance element'
    assert not prov_text.search(text), text
    assert tip.locator('.tt-name').inner_text() in text and re.search(r'\bRank \d+/\d+\b', text), text
    assert desc.inner_text().strip() and not formula.search(desc.inner_text()), text
    link = tip.locator('a.tt-spell[href^="/spells/"]')
    expect(link).to_be_visible()
    assert re.match(r'^\[[^\]]+\]', link.inner_text()), text
    fonts = tip.evaluate('''el => Array.from(el.children)
        .filter(node => node.getClientRects().length && node.innerText.trim())
        .map(node => parseFloat(getComputedStyle(node).fontSize))''')
    assert fonts and min(fonts) >= 12, fonts
    rect = tip.bounding_box()
    view = page.viewport_size
    assert 0 <= rect['x'] <= rect['x'] + rect['width'] <= view['width'], (view, rect)
    assert 0 <= rect['y'] <= rect['y'] + rect['height'] <= view['height'], (view, rect)
    return text, link.get_attribute('href')


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ['CHROME_BIN'], args=['--no-sandbox'])
    page = browser.new_page(viewport={'width': 1440, 'height': 900}, service_workers='block')
    page.set_default_timeout(5000)
    errors = []
    page.on('pageerror', lambda error: errors.append(str(error)))
    if os.environ['MODE'] == 'prefixed':
        page.route('**/*', lambda route: route.continue_() if route.request.method == 'GET' else route.abort())
        load(page, '/talents/druid')
        tip = hover(page, page.locator(cell_selector).first)
        expect(tip.locator('.tt-desc')).to_have_attribute('data-ready', '1')
        assert not errors, errors
        if page.locator(prov_selector).count() and re.search(r'Source\s*:', tip.inner_text(), re.I):
            print('PRE_FIX_SIGNATURE: production still renders a Source: provenance row')
            print('SUMMARY pass_count=0 fail_count=1')
            sys.exit(10)
        with check('no pre-fix signature'):
            assert page.locator(prov_selector).count() == 0 and not prov_text.search(tip.inner_text())
    else:
        routes = ('/talents/druid', '/talents/mage', '/talents/warrior', '/talents/druid?b=762:5')
        hrefs = set()
        samples = []
        for width, height in ((1440, 900), (390, 844)):
            page.set_viewport_size({'width': width, 'height': height})
            for path in routes:
                count = 0
                with check(f'{width}x{height} {path}'):
                    load(page, path)
                    assert page.locator(prov_selector).count() == 0
                    if '?b=' in path:
                        expect(page.locator('[data-total-spent]')).to_have_text('5')
                    cells = page.locator(cell_selector)
                    assert cells.count() >= 8
                    for index in range(8):
                        text, href = inspect(page, cells.nth(index))
                        hrefs.add(href)
                        count += 1
                        if len(samples) < 2 and text not in samples:
                            samples.append(text)
                print(f'HOVERS {width}x{height} {path} count={count}')
        with check('seeded talent and add/hover/remove allocation'):
            cell = page.locator(f'{cell_selector}[data-talent-id="762"]')
            text, href = inspect(page, cell)
            hrefs.add(href)
            assert 'Rank 5/' in text, text
            load(page, '/talents/druid')
            points = page.locator('[data-total-spent]')
            expect(points).to_have_text('0')
            icon = cell.locator('.ticon-wrap')
            icon.click()
            expect(points).to_have_text('1')
            text, href = inspect(page, cell)
            hrefs.add(href)
            assert 'Rank 1/' in text, text
            icon.click(button='right')
            expect(points).to_have_text('0')
            expect(cell).to_have_attribute('data-rank', '0')
            print('POINTS 0 -> 1 (Rank 1 hover) -> 0')
        for href in sorted(hrefs):
            with check(f'GET {href} -> 200'):
                response = page.request.get(base + href, max_redirects=0)
                assert response.status == 200, response.status
        with check('no Playwright page errors'):
            assert not errors, errors
        for index, text in enumerate(samples, 1):
            print(f'SAMPLE {index}: {json.dumps(text, ensure_ascii=False)}')
    browser.close()

print(f'SUMMARY pass_count={passes} fail_count={failures}')
sys.exit(10 if failures else 0)
PY
