#!/usr/bin/env bash
# Verify the candidate using loopback only for previews and GET-only prod probes.
set -euo pipefail
cd "$(dirname "$0")/.."
export PORT="${PORT-19210}" PORT2="${PORT2-19211}"
export PGOPTIONS='-c default_transaction_read_only=on' PYTHONDONTWRITEBYTECODE=1
DSN=${DSN:-"dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'"}
PYTHON=${PLAYWRIGHT_PYTHON:-/usr/bin/python3}
export CHROME_BIN=${CHROME_BIN:-$HOME/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}
export IMPECCABLE=${IMPECCABLE:-$HOME/.hermes/skills/creative/impeccable/scripts/impeccable}
export DENSITY_BUDGET=${DENSITY_BUDGET:-/home/ian/notthott-serve/deploy/toolkit/density-budget.json}
fail() { printf 'FAIL %s\nSUMMARY pass_count=0 fail_count=1\n' "$1" >&2; exit 1; }
ports=$(python3 - <<'PY'
import os, re, socket
ports = []
for key in ('PORT', 'PORT2'):
    raw = os.environ[key]
    if not re.fullmatch(r'[0-9]+', raw):
        raise SystemExit(f'{key}: expected a decimal port')
    port = int(raw.lstrip('0') or '0')
    if not 1024 <= port <= 65535 or port == 8123 or port in ports:
        raise SystemExit(f'{key}: expected distinct ports in 1024..65535, excluding 8123')
    with socket.socket() as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            sock.bind(('127.0.0.1', port))
        except OSError as exc:
            raise SystemExit(f'{key}: port {port} unavailable: {exc}')
    ports.append(port)
print(*ports)
PY
) || fail 'port validation'
read -r PORT PORT2 <<< "$ports"
[[ $(psql -XAt -w "$DSN" -c 'SHOW default_transaction_read_only') == on ]] || fail 'read-only DSN required'
work=$(mktemp -d "${XDG_CACHE_HOME:-$HOME/.cache}/verify-embed-kinds.XXXXXX") || fail 'create scratch directory'
pids=()
cleanup() {
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  for pid in "${pids[@]}"; do wait "$pid" 2>/dev/null || true; done
  rm -r -- "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
(cd head && TMPDIR="$work" go build -o "$work/notthott" ./cmd/notthott) || fail 'build preview'
"$work/notthott" serve --dsn "$DSN" --addr "127.0.0.1:$PORT" \
  --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
  --map-art-dir "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" \
  --models-dir "${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}" >"$work/preview.log" 2>&1 &
pids+=("$!")
export BASE="http://127.0.0.1:$PORT" EXTERNAL="http://127.0.0.1:$PORT2/external.html"
export EXAMPLES='item:items:19019 spell:spells:21992 quest:quests:5 npc:npcs:3 object:objects:31 item-set:item-sets:1 dungeon:dungeons:36 zone:zones:145 faction:factions:1'
python3 - >"$work/external.log" 2>&1 <<'PY' &
import os
from http.server import BaseHTTPRequestHandler, HTTPServer

base = os.environ['BASE']
links = [value.split(':') for value in os.environ['EXAMPLES'].split()]
links.append(('dungeon', 'dungeons', '99999999'))
body = ('<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width">'
        '<link rel="icon" href="data:,"><title>External tooltip verification</title>'
        f'<script src="{base}/embed/tooltips.js" defer></script>' + ''.join(
            f'<p><a href="{base}/{plural}/{id}" data-notthott="{kind}:{id}">{kind}:{id}</a></p>'
            for kind, plural, id in links)).encode()

class Page(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != '/external.html':
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header('Content-Type', 'text/html; charset=utf-8')
        self.end_headers()
        self.wfile.write(body)

HTTPServer(('127.0.0.1', int(os.environ['PORT2'])), Page).serve_forever()
PY
pids+=("$!")
for url in "$BASE/health" "$EXTERNAL"; do
  ready=0
  for _ in {1..50}; do
    if curl --max-time 2 -fsS "$url" >/dev/null 2>&1; then ready=1; break; fi
    sleep .2
  done
  if [[ $ready == 0 ]]; then
    python3 -c 'import sys; from pathlib import Path; print(*(Path(p).read_text()[-4000:] for p in sys.argv[1:]))' "$work/preview.log" "$work/external.log"
    fail "server startup: $url"
  fi
done

export EMBED_VERIFY_WORK="$work"
"$PYTHON" - <<'PY' || exit 1
import concurrent.futures
import json
import os
from pathlib import Path
import subprocess
import sys
from urllib.parse import urldefrag

passes = failures = 0

def check(label, fn, *args):
    global passes, failures
    try:
        fn(*args)
    except Exception as exc:
        failures += 1
        print(f'FAIL {label}: {type(exc).__name__}: {exc}', flush=True)
    else:
        passes += 1
        print(f'PASS {label}', flush=True)

sys.path.insert(0, 'toolkit/scripts')
base, external = os.environ['BASE'], os.environ['EXTERNAL']
prod = 'http://127.0.0.1:8123/embed'
examples = [value.split(':') for value in os.environ['EXAMPLES'].split()]
unavailable = 'Not available in this build'

# Count only visible elements with direct text (not inherited container text).
font_min = '''root => Math.min(...[root,...root.querySelectorAll('*')].filter(e =>
    e.getClientRects().length && getComputedStyle(e).visibility === 'visible' &&
    [...e.childNodes].some(n => n.nodeType === 3 && n.textContent.trim())
).map(e => parseFloat(getComputedStyle(e).fontSize)))'''

def font(locator):
    size = locator.evaluate(font_min)
    assert size is not None and size >= 12, f'minimum visible font: {size}px'
    return size

def hover(page, key):
    anchor = page.locator(f'a[data-notthott="{key}"]')
    assert anchor.count() == 1, f'{key}: expected one anchor'
    page.mouse.move(1, 1)
    anchor.evaluate("node => node.scrollIntoView({block:'center'})")
    # Scroll dismisses the tooltip; finish the scroll before firing mouseover.
    page.wait_for_timeout(250)
    anchor.hover()
    tip = page.locator('#notthott-tip')
    tip.wait_for(state='visible')
    assert tip.is_visible(), key
    return tip

def record(page, kind, plural, id, viewport):
    key = f'{kind}:{id}'
    tip = hover(page, key)
    name = tip.locator('.nt-name').inner_text().strip()
    assert name and name != unavailable and name != f'{kind} {id}', (key, name)
    href = tip.locator('.nt-prov a').evaluate('(a) => a.href')
    assert href == f'{base}/{plural}/{id}', (key, href)
    assert page.request.get(href, max_redirects=0).status == 200, href
    facts = tip.locator('.nt-fact').all_inner_texts()
    missing = tip.locator('.nt-missing').all_inner_texts()
    assert any(f.strip() for f in facts) or missing == ['Some fields are not available in this build.'] or (key == 'spell:21992' and missing == ['Client formula values on the spell page']), key
    size = font(tip)
    box = tip.bounding_box()
    assert box['x'] >= 0 and box['x'] + box['width'] <= viewport, (key, box)
    print(f'  {key} {name!r} href=200 min_font={size}px facts={facts!r} missing={missing!r}')

def escape(page):
    page.keyboard.press('Escape')
    assert not page.locator('#notthott-tip').is_visible(), 'Escape left tip visible'

def unknown(page):
    path = '/api/v1/dungeons/99999999'
    with page.expect_response(lambda r: r.url == base + path) as response:
        tip = hover(page, 'dungeon:99999999')
    assert response.value.status == 404
    assert tip.locator('.nt-name').inner_text() == unavailable
    assert tip.locator('.nt-fact').all_inner_texts() == ['No dungeon record with ID 99999999 in this build.']

def page_contract(page, response):
    assert response.status == 200
    html = response.text()
    assert 'https://notthott.bot/embed/tooltips.js' in html and 'notthott.example' not in html
    assert page.locator('tbody > tr').count() == 9

def verify_links(page):
    from urllib.request import urlopen
    from urllib.error import HTTPError
    def status(url):
        try:
            with urlopen(url, timeout=30) as resp:
                return resp.status
        except HTTPError as exc:
            return exc.code
    links = sorted({urldefrag(url)[0] for url in page.locator('a[href]').evaluate_all('(links) => links.map(a => a.href)')})
    with concurrent.futures.ThreadPoolExecutor(max_workers=6) as pool:
        bad = [(url, code) for url, code in zip(links, pool.map(status, links)) if code != 200]
    assert not bad, bad
    print(f'  {len(links)} unique hrefs GET 200')

def density(html):
    from density_budget import check_counts, measure_html
    path = Path(os.environ['DENSITY_BUDGET'])
    if not path.is_file():
        path = Path('toolkit/density-budget.json')
    budget = json.loads(path.read_text())
    gate = next((row for row in budget['routes'] if row['route'] == '/embed'), None)
    source = f'{path} /embed row'
    if gate is None:
        # Use the universal cap described by the budget and pinned by the
        # existing TestEmbedDocsPageSemanticJSAndDensity; do not add a JSON row.
        gate = {'route': '/embed', 'max_reading': 800, 'max_map_label_words': 0, 'max_dom': None}
        source = f'{path} universal cap (no /embed row)'
    counts = measure_html(html)
    print(f'  {source}: measured={counts} limits={gate}')
    breaches = check_counts(gate, counts)
    assert not breaches, breaches

def detector(viewport):
    def scan(url):
        result = subprocess.run([os.environ['IMPECCABLE'], 'detect', '--viewport', viewport, '--json', url],
                                capture_output=True, text=True, timeout=90)
        assert result.returncode in (0, 2), result.stderr or result.stdout
        findings = json.loads(result.stdout)
        return {(f['antipattern'], f['selector']) for f in findings}
    before, after = scan(prod), scan(base + '/embed')
    print(f'  {viewport} baseline={sorted(before)} candidate={sorted(after)}')
    assert not after - before, sorted(after - before)

def browser_checks():
    from playwright.sync_api import Error, sync_playwright
    # Prefer the requested browser temp location; ext4 is the fallback on
    # hosts where /tmp cannot create Chromium's profile/lock files.
    os.environ['TMPDIR'] = '/tmp'
    for temp in ('/tmp', os.environ['EMBED_VERIFY_WORK']):
        os.environ['TMPDIR'] = temp
        with sync_playwright() as pw:
            try:
                browser = pw.chromium.launch(executable_path=os.environ['CHROME_BIN'], args=['--no-sandbox'])
            except Error as exc:
                if temp != '/tmp':
                    raise
                print(f'  Chromium /tmp launch failed, retrying on ext4: {exc}')
                continue
            with browser:
                for width, height in ((1440, 900), (390, 844)):
                    viewport = f'{width}x{height}'
                    with browser.new_page(viewport={'width': width, 'height': height}) as page:
                        errors = []
                        page.on('console', lambda msg: errors.append(msg.text) if msg.type == 'error' else None)
                        page.on('pageerror', lambda err: errors.append(str(err)))
                        assert page.goto(external).status == 200
                        for example in examples:
                            check(f'external {viewport} {example[0]}', record, page, *example, width)
                        check(f'external {viewport} console/page errors', lambda: assert_empty(errors))
                        check(f'external {viewport} Escape', escape, page)
                        check(f'external {viewport} missing dungeon', unknown, page)
                    with browser.new_page(viewport={'width': width, 'height': height}) as page:
                        response = page.goto(base + '/embed')
                        check(f'/embed {viewport} HTML contract', page_contract, page, response)
                        check(f'/embed {viewport} font floor', font, page.locator('body'))
                        if width == 390:
                            check('/embed mobile overflow', assert_empty, page.evaluate('''() =>
                                document.documentElement.scrollWidth > innerWidth ? [document.documentElement.scrollWidth] : []'''))
                        else:
                            check('/embed GET links', verify_links, page)
                            check('/embed density', density, response.text())
                        for example in examples:
                            check(f'/embed {viewport} {example[0]}', record, page, *example, width)
            return

def assert_empty(items):
    assert not items, items

check('Playwright probe completed', browser_checks)
for viewport in ('1440x900', '390x844'):
    check(f'Impeccable {viewport}', detector, viewport)
print(f'SUMMARY pass_count={passes} fail_count={failures}', flush=True)
sys.exit(bool(failures))
PY
