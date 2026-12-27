#!/usr/bin/env bash
# Real Chromium verification of the talent hover against Dwight's HTML mock.
# PORT defaults to 19420. Optional: DSN, CHROME_BIN, ICONS_DIR, TALENT_BG_DIR,
# MOCK_HTML, SCREENSHOT (use a separate output path for independent runs).
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
port="${PORT:-19420}"
export PGOPTIONS='-c default_transaction_read_only=on'
export CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
export MOCK_HTML="${MOCK_HTML:-/home/ian/notthott-artifacts/mockups-hover-clean-2026-12-27/talent-mock.html}"
export SCREENSHOT="${SCREENSHOT:-/home/ian/notthott-artifacts/talent-hover-dwight-polish-candidate.png}"

pid= work= reported=0
cleanup() {
  local rc=$?
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  if (( rc != 0 && ! reported )); then
    echo 'SUMMARY pass_count=0 fail_count=1'
  fi
}
trap cleanup EXIT
trap 'exit 1' INT TERM

if [[ ! "$port" =~ ^0*([0-9]{1,5})$ ]]; then
  echo "FAIL invalid port: $port"
  exit 2
fi
port=$((10#${BASH_REMATCH[1]}))
if (( port < 1024 || port > 65535 || port == 8123 )); then
  echo "FAIL refused port: $port"
  exit 2
fi
listeners=$(ss -H -tln "sport = :$port")
if [[ -n "$listeners" ]]; then
  echo "FAIL occupied port: $port"
  exit 2
fi

dsn="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
if [[ "$dsn" != *options=* ]]; then
  dsn="$dsn options='-c default_transaction_read_only=on'"
fi
if [[ "$(psql "$dsn" -XAt -c 'SHOW default_transaction_read_only')" != on ]]; then
  echo 'FAIL preview database session is not read-only'
  exit 1
fi
# Use a short ext4 path for Chromium's profile socket, not quota-limited /tmp.
work=$(mktemp -d "$HOME/.cache/ttl.XXXXXX")
export TMPDIR="$work" GOTMPDIR="$work" BASE_URL="http://127.0.0.1:$port"
(cd "$root/head" && go build -o "$work/notthott" ./cmd/notthott)
NOTTHOTT_TALENT_BG_DIR="${TALENT_BG_DIR:-/home/ian/notthott-artifacts/talent-tree-bg-71542}" \
  "$work/notthott" serve --dsn "$dsn" --addr "127.0.0.1:$port" \
  --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$work/server.log" 2>&1 &
pid=$!
ready=0
for _ in $(seq 1 150); do
  kill -0 "$pid" 2>/dev/null || break
  if curl -fsS --max-time 2 "$BASE_URL/talents" -o /dev/null 2>/dev/null; then
    ready=1
    break
  fi
  sleep 0.2
done
if (( ! ready )) || ! kill -0 "$pid" 2>/dev/null; then
  echo 'FAIL preview not ready'
  tail -20 "$work/server.log"
  exit 1
fi

rc=0
/usr/bin/python3 - <<'PY' || rc=$?
import json
import os
import re
from contextlib import contextmanager
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

base = os.environ['BASE_URL']
selector = 'article.talent-cell[data-talent-id]'
metrics = '''el => {
    const s = getComputedStyle(el), name = getComputedStyle(el.querySelector('.tt-name'));
    return {backgroundImage: s.backgroundImage, borderColor: s.borderColor,
        borderRadius: s.borderRadius, padding: s.padding, nameFontSize: name.fontSize,
        nameColor: name.color};
}'''
passed = failed = 0


@contextmanager
def check(label):
    global passed, failed
    try:
        yield
    except Exception as error:
        failed += 1
        print(f'FAIL {label}: {error}')
    else:
        passed += 1
        print(f'PASS {label}')


def inspect(page, cell, expected_rank=0):
    page.mouse.move(1, 1)
    cell.evaluate("el => el.scrollIntoView({block: 'center', inline: 'center'})")
    page.evaluate('() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))')
    box = cell.bounding_box()
    page.mouse.move(box['x'] + box['width'] / 2, box['y'] + box['height'] / 2)
    tip = page.locator('#talent-tooltip')
    expect(tip).to_be_visible()
    name = cell.locator('.tcell-name').inner_text().strip().removeprefix('[').removesuffix(']')
    expect(tip.locator('.tt-name')).to_have_text(name)
    expect(tip.locator('.tt-rank')).to_have_text(re.compile(rf'^Rank {expected_rank}/\d+$'))
    desc = tip.locator('.tt-desc')
    expect(desc).to_have_attribute('data-ready', '1')
    text = tip.inner_text()
    assert desc.inner_text().strip() and '$' not in desc.inner_text(), text
    assert tip.locator('.tt-prov, [data-tip-prov]').count() == 0, text
    assert not re.search(r'(source|build|client)\s*:|Description \(', text, re.I), text
    assert tip.locator('.tt-dlbl').count() == 0, text
    link = tip.locator('a.tt-spell')
    expect(link).to_be_visible()
    label = link.inner_text()
    assert re.fullmatch(r'\[[^\]]+\]', label) and label == f'[{name}]', text
    href = link.get_attribute('href')
    assert href and re.fullmatch(r'/spells/\d+', href), href
    status = page.request.get(base + href, max_redirects=0).status
    assert status == 200, (href, status)
    fonts = tip.evaluate('''el => [el, ...el.querySelectorAll('*')]
        .filter(node => node.getClientRects().length && node.innerText.trim())
        .map(node => parseFloat(getComputedStyle(node).fontSize))''')
    assert fonts and min(fonts) >= 12, fonts
    rect, view = tip.bounding_box(), page.viewport_size
    assert 0 <= rect['x'] and rect['x'] + rect['width'] <= view['width'], (view, rect)
    assert 0 <= rect['y'] and rect['y'] + rect['height'] <= view['height'], (view, rect)
    assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), view
    return text


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ['CHROME_BIN'], args=['--no-sandbox'])
    mock = browser.new_page(viewport={'width': 1440, 'height': 900})
    mock.goto(Path(os.environ['MOCK_HTML']).resolve(strict=True).as_uri())
    mock_style = mock.locator('#talent-tooltip').evaluate(metrics)
    mock.close()
    errors = []
    samples = []
    for width, height in ((1440, 900), (390, 844)):
        page = browser.new_page(viewport={'width': width, 'height': height}, is_mobile=False)
        page.set_default_timeout(5000)
        page.on('pageerror', lambda error: errors.append(str(error)))
        for cls in ('druid', 'mage'):
            with check(f'{width}x{height} {cls} route'):
                url = f'{base}/talents/{cls}'
                assert page.goto(url).status == 200 and page.url == url
                cells = page.locator(selector)
                assert cells.count() >= 6
            for i in range(6):
                with check(f'{width}x{height} {cls} hover {i + 1}'):
                    text = inspect(page, cells.nth(i))
                    if width == 1440 and i == 0:
                        samples.append(text)
            if cls == 'druid':
                with check(f'{width}x{height} rank 1 hover and Dwight style match'):
                    cell = cells.first
                    cell.locator('.ticon-wrap').click()
                    expect(page.locator('[data-total-spent]')).to_have_text('1')
                    inspect(page, cell, expected_rank=1)
                    candidate = page.locator('#talent-tooltip').evaluate(metrics)
                    print(f'STYLE {width}x{height} {json.dumps({"candidate": candidate, "mock": mock_style})}')
                    assert candidate == mock_style, 'computed tooltip styles differ from Dwight mock'
                    if width == 1440:
                        page.screenshot(path=os.environ['SCREENSHOT'])
                        print(f'SCREENSHOT {os.environ["SCREENSHOT"]}')
        page.close()
    with check('two full tooltip samples and no page errors'):
        assert len(samples) == 2 and not errors, (len(samples), errors)
    for i, text in enumerate(samples, 1):
        print(f'SAMPLE {i}\n{text}')
    browser.close()

print(f'SUMMARY pass_count={passed} fail_count={failed}')
raise SystemExit(10 if failed else 0)
PY
if (( rc == 10 )); then
  reported=1
  exit 1
fi
exit "$rc"
