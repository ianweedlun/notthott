#!/usr/bin/env bash
# Real read-only PostgreSQL samples and cross-origin Chromium hovers.
# EXTERNAL_BASE skips the Go preview and uses the given origin for GETs only.
set -euo pipefail
cd "$(dirname "$0")/.."
export PGOPTIONS='-c default_transaction_read_only=on' PYTHONDONTWRITEBYTECODE=1
exec "${PLAYWRIGHT_PYTHON:-/usr/bin/python3}" - <<'PY'
import json
import os
import re
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
from contextlib import ExitStack
from html import escape
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from urllib.parse import urlsplit
from urllib.request import urlopen

HOME = Path.home()
PROD = 'http://127.0.0.1:8123'
CHROME = os.environ.get('CHROME_BIN', str(HOME / '.cache/ms-playwright/chromium-1260/chrome-linux64/chrome'))
IMPECCABLE = os.environ.get('IMPECCABLE', str(HOME / '.hermes/skills/creative/impeccable/scripts/impeccable'))
NOTE = 'Client formula values on the spell page'
GENERIC = 'Some fields are not available in this build.'
FIELDS = ('subtext', 'description', 'aura_description')
KINDS = {'item', 'spell', 'quest', 'npc', 'object', 'item-set', 'dungeon', 'zone', 'faction'}
TOKENS = re.compile(r'\$[0-9]*[A-Za-z]+[0-9A-Za-z]*|\$[?{<>\[\]]|%\$|\\\$[0-9]')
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


def ports():
    selected = []
    with ExitStack() as stack:
        for key, default in [('PORT', '19290'), ('PORT2', '19291')]:
            value = os.environ.get(key, default)
            if not re.fullmatch(r'[0-9]+', value):
                raise ValueError(f'{key}: expected a decimal port')
            port = int(value)
            if not 1024 <= port <= 65535 or port == 8123 or port in selected:
                raise ValueError(f'{key}: expected distinct ports in 1024..65535, excluding 8123')
            sock = stack.enter_context(socket.socket())
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            try:
                sock.bind(('127.0.0.1', port))
            except OSError as exc:
                raise ValueError(f'{key}: port {port} unavailable: {exc}') from exc
            selected.append(port)
    return selected


def samples(dsn):
    def sql(query):
        return subprocess.check_output(['psql', '-XAtw', dsn, '-v', 'ON_ERROR_STOP=1', '-c', query],
                                       text=True, timeout=60).strip()
    assert sql('SHOW transaction_read_only') == 'on', 'read-only DSN required'
    # Use winning fields, prefer both special token formats, and require a
    # nonempty description with no dollar signs in any rendered field for controls.
    raw = sql(r'''
        WITH text_fields AS (
          SELECT entity_id::int AS id, property, value_json #>> '{}' AS txt
          FROM v_field_provenance
          WHERE kind = 'spell' AND property IN ('description', 'aura_description', 'subtext')
        ), spell AS (
          SELECT id,
            bool_or(property != 'subtext' AND txt ~ '[$][0-9]*[A-Za-z]+[0-9A-Za-z]*') AS formula,
            bool_or(property != 'subtext' AND txt LIKE '%$d%') AS duration,
            bool_or(property != 'subtext' AND txt ~ '[$][0-9]+s[0-9]+') AS reference,
            bool_or(txt LIKE '%$%') AS dollar,
            max(txt) FILTER (WHERE property = 'description') AS description
          FROM text_fields GROUP BY id
        ), token AS (
          SELECT id FROM spell WHERE formula
          ORDER BY (id = 21992) DESC, (reference AND id != 21992) DESC, duration DESC, id LIMIT 12
        ), plain AS (
          SELECT id FROM spell WHERE NOT dollar AND btrim(description) <> ''
            AND description !~ '[[:cntrl:]]|  '
          ORDER BY id LIMIT 5
        )
        SELECT json_build_object('token', (SELECT array_agg(id ORDER BY id != 21992, id) FROM token),
                                 'plain', (SELECT array_agg(id ORDER BY id) FROM plain));
    ''')
    token, plain = (json.loads(raw)[key] for key in ('token', 'plain'))
    assert len(token) >= 12 and token[0] == 21992 and len(plain) == 5
    assert len(set(token + plain)) == len(token) + len(plain)
    print(f'SQL token={token} plain={plain}', flush=True)
    return token, plain


def start_preview(stack, work, port, dsn):
    binary = str(work / 'notthott')
    subprocess.run(['go', 'build', '-o', binary, './cmd/notthott'], cwd='head', check=True,
                   env={**os.environ, 'TMPDIR': str(work)}, timeout=180)
    log = stack.enter_context((work / 'preview.log').open('w+'))
    proc = subprocess.Popen([binary, 'serve', '--dsn', dsn, '--addr', f'127.0.0.1:{port}',
                             '--icons-dir', os.environ.get('ICONS_DIR', '/home/ian/notthott-icons'),
                             '--map-art-dir', os.environ.get('MAP_ART_DIR', '/home/ian/notthott-maps/zone/art'),
                             '--models-dir', os.environ.get('MODELS_DIR', '/home/ian/notthott-artifacts/models-71542')],
                            stdout=log, stderr=subprocess.STDOUT,
                            env={**os.environ, 'NOTTHOTT_CODE_SOURCE': 'preview'})

    def stop():
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()

    stack.callback(stop)
    base = f'http://127.0.0.1:{port}'
    for _ in range(50):
        if proc.poll() is not None:
            break
        try:
            with urlopen(base + '/health', timeout=1) as response:
                if response.status == 200 and proc.poll() is None:
                    return base
        except OSError:
            pass
        time.sleep(.2)
    raise RuntimeError('preview failed to become ready; check the DSN and serve flags')


def start_static(stack, port, base, ids, fixtures):
    links = [('spell', 'spells', n) for n in ids + fixtures] + [('item-set', 'item-sets', 1)]
    url = escape(base, quote=True)
    body = ('<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width">'
            '<link rel="icon" href="data:,"><title>External tooltip verification</title>'
            f'<script src="{url}/embed/tooltips.js" defer></script>' + ''.join(
                f'<p><a href="{url}/{plural}/{n}" data-notthott="{kind}:{n}">{kind}:{n}</a></p>'
                for kind, plural, n in links)).encode()

    class Page(BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path != '/external.html':
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header('Content-Type', 'text/html; charset=utf-8')
            self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *_):
            pass

    server = stack.enter_context(HTTPServer(('127.0.0.1', port), Page))
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    stack.callback(thread.join)
    stack.callback(server.shutdown)
    return f'http://127.0.0.1:{port}/external.html'


def hover(page, key):
    anchor = page.locator(f'a[data-notthott="{key}"]')
    page.mouse.move(1, 1)
    anchor.evaluate("node => node.scrollIntoView({block:'center'})")
    page.wait_for_timeout(250)  # scrolling dismisses the tooltip
    box = anchor.bounding_box()
    assert box, key
    page.mouse.move(box['x'] + box['width'] / 2, box['y'] + box['height'] / 2)
    tip = page.locator('#notthott-tip')
    tip.wait_for(state='visible')
    assert tip.locator('.nt-kind').text_content() == key.replace(':', ' · '), key
    return tip


def layout(tip):
    left, right, font = tip.evaluate('''root => {
      const {left, right} = root.getBoundingClientRect();
      const sizes = [...root.querySelectorAll('*')].filter(e => e.getClientRects().length &&
        getComputedStyle(e).visibility === 'visible' && [...e.childNodes].some(n =>
          n.nodeType === 3 && n.textContent.trim())).map(e => parseFloat(getComputedStyle(e).fontSize));
      return [left, right, sizes.length ? Math.min(...sizes) : 0];
    }''')
    assert left >= 0 and right <= 391 and font >= 12, (left, right, font)


def spell(page, n, rec, plain):
    tip = hover(page, f'spell:{n}')
    fields = rec['fields']
    name = tip.locator('.nt-name').inner_text()
    assert name and name != 'Not available in this build' and name == fields['name'], name
    text = tip.inner_text()
    facts = tip.locator('.nt-fact').all_text_contents()
    notes = tip.locator('.nt-missing').all_text_contents()
    matches = tip.evaluate(r'el => el.innerText.match(/\$[0-9]*[a-zA-Z]+[0-9a-zA-Z]*/g) || []')
    if n == 21992 and '$s2' in text:
        print('PRE_FIX_SIGNATURE spell:21992 rendered $s2 in tooltip innerText', flush=True)
    assert not matches, f'raw tokens in tooltip innerText: {matches}'
    assert len(notes) == len(set(notes)), notes
    has_formula = any(TOKENS.search(fields.get(key) or '') for key in FIELDS)
    assert notes == ([NOTE] if has_formula else []) + ([GENERIC] if rec.get('missing') else []), notes
    if n == 21992:
        assert NOTE in notes and not any('$s2' in fact for fact in facts)
    expected = [fields[key] for key in FIELDS if fields.get(key)]
    if plain:
        assert not has_formula and fields.get('description') and fields['description'] in text
        assert facts == expected, 'clean spell facts changed or reordered'
        print(f'  {n}: exact API description in innerText; exact API facts in order', flush=True)
    else:
        assert has_formula, 'SQL formula sample does not match API'
        print(f'  {n}: {len(facts)} visible fact lines; notes={notes!r}', flush=True)
        if n in (21992, 17, 324):
            print(f'  {n} rendered facts: {facts!r}', flush=True)
    layout(tip)


def item_set(page, base):
    tip = hover(page, 'item-set:1')
    assert tip.locator('.nt-name').inner_text() == 'The Gladiator'
    link = tip.locator('.nt-prov a')
    assert link.get_attribute('href') == base + '/item-sets/1'
    assert link.inner_text().startswith('Data: Notthott · WoW: Forever ')
    layout(tip)


def docs(page, base):
    response = page.goto(base + '/embed')
    assert response.status == 200 and 'notthott.example' not in response.text()
    keys = page.locator('a[data-notthott]').evaluate_all("els => els.map(el => el.dataset.notthott.split(':')[0])")
    assert len(keys) == 9 and set(keys) == KINDS, keys
    assert page.evaluate('document.documentElement.scrollWidth <= innerWidth'), 'mobile horizontal overflow'
    sys.path.insert(0, 'toolkit/scripts')
    from density_budget import check_counts, measure_html
    budget = Path(os.environ.get('DENSITY_BUDGET', '/home/ian/notthott-serve/deploy/toolkit/density-budget.json'))
    if not budget.is_file():
        budget = Path('toolkit/density-budget.json')
    gate = next((r for r in json.loads(budget.read_text())['routes'] if r['route'] == '/embed'),
                {'route': '/embed', 'max_reading': 800, 'max_map_label_words': 0, 'max_dom': None})
    counts = measure_html(response.text())
    assert not check_counts(gate, counts), counts
    print(f'  /embed density {counts}', flush=True)


def launch(pw):
    from playwright.sync_api import Error
    try:
        return pw.chromium.launch(executable_path=CHROME, args=['--no-sandbox'])
    except Error as exc:
        if 'quota' not in str(exc).lower():
            raise
        print('  Chromium /tmp quota exceeded; retrying with ext4 TMPDIR', flush=True)
        return pw.chromium.launch(executable_path=CHROME, args=['--no-sandbox'],
                                  env={**os.environ, 'TMPDIR': str(HOME / '.cache')})


def browser_checks(base, external, token, plain, records, fixtures):
    from playwright.sync_api import sync_playwright
    # Node's Playwright driver also needs TMPDIR at startup.
    os.environ['TMPDIR'] = '/tmp'
    with sync_playwright() as pw, launch(pw) as browser:
        with browser.new_page(viewport={'width': 390, 'height': 844}) as page:
            page.set_default_timeout(5000)
            errors = []
            page.on('console', lambda msg: errors.append(msg.text) if msg.type == 'error' else None)
            page.on('pageerror', lambda err: errors.append(str(err)))
            assert page.goto(external).status == 200
            assert page.evaluate('location.origin') != base
            for n in token + plain:
                check(f'cross-origin spell:{n}', spell, page, n, records[n], n in plain)
            check('cross-origin item-set:1 and attribution', item_set, page, base)
            for n, (rec, facts, notes) in fixtures.items():
                def fixture(n, rec, facts, notes):
                    page.route(f'{base}/api/v1/spells/{n}', lambda route: route.fulfill(json=rec,
                               headers={'access-control-allow-origin': '*'}))
                    tip = hover(page, f'spell:{n}')
                    assert tip.locator('.nt-fact').all_text_contents() == facts
                    assert tip.locator('.nt-missing').all_text_contents() == notes
                check(f'client text control {n}', fixture, n, rec, facts, notes)

            def console():
                assert not errors, errors
                print('  browser console/page errors=0', flush=True)
            check('cross-origin browser console', console)
        with browser.new_page(viewport={'width': 390, 'height': 844}, java_script_enabled=False) as page:
            check('/embed mobile HTML, JS-off overflow and density', docs, page, base)
        with browser.new_page(viewport={'width': 390, 'height': 844}) as page:
            check('/embed mobile HTML, overflow and density', docs, page, base)


def detector(base, viewport):
    def scan(url):
        result = subprocess.run([IMPECCABLE, 'detect', url + '/embed', '--json', '--viewport', viewport],
                                capture_output=True, text=True, timeout=90)
        assert result.returncode in (0, 2), result.stderr or result.stdout
        findings = json.loads(result.stdout)
        return {(f['antipattern'], f['selector']) for f in findings}
    before, after = scan(PROD), scan(base)
    print(f'  detector {viewport}: prod={sorted(before)} candidate={sorted(after)}', flush=True)
    assert not after - before, sorted(after - before)


def main():
    port, port2 = ports()
    dsn = os.environ.get('DSN') or 'dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql'
    if 'options=' not in dsn:
        if dsn.startswith(('postgresql://', 'postgres://')):
            dsn += ('&' if '?' in dsn else '?') + 'options=-c%20default_transaction_read_only%3Don'
        else:
            dsn += " options='-c default_transaction_read_only=on'"
    token, plain = samples(dsn)
    external_base = os.environ.get('EXTERNAL_BASE', '').rstrip('/')
    with ExitStack() as stack:
        if external_base:
            parsed = urlsplit(external_base)
            assert parsed.scheme in ('http', 'https') and parsed.hostname and not any(
                (parsed.path, parsed.query, parsed.fragment, parsed.username, parsed.password)), 'EXTERNAL_BASE must be an HTTP(S) origin'
            base = external_base
        else:
            work = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix='verify-embed-formulas.', dir=HOME / '.cache')))
            base = start_preview(stack, work, port, dsn)
        records = {}
        for n in token + plain:
            with urlopen(f'{base}/api/v1/spells/{n}', timeout=10) as response:
                records[n] = json.load(response)
        # Synthetic controls never hit PostgreSQL or the preview API. Exercise
        # the shipped JS with all three fields, incomplete tails and both notes.
        fixtures = {} if external_base else {
            99999991: ({'fields': {'name': 'Formula controls', 'subtext': 'Rank $s2',
                        'description': 'Costs 5 silver. Costs $5. Does $s1 and $x1. Lasts $d. Scales by $27648s1%. Deals ${2.5*3}. Unfinished tail',
                        'aura_description': 'Only $s2.'}, 'missing': ['example']},
                       ['Costs 5 silver. Costs $5.'], [NOTE, GENERIC]),
            99999992: ({'fields': {'name': 'Plain controls', 'subtext': 'Rank 2',
                        'description': 'Costs 5 silver', 'aura_description': 'Costs $5'}},
                       ['Rank 2', 'Costs 5 silver', 'Costs $5'], []),
        }
        external = start_static(stack, port2, base, token + plain, list(fixtures))
        check('Playwright probe completed', browser_checks, base, external, token, plain, records, fixtures)
        if not external_base:
            for viewport in ('1440x900', '390x844'):
                check(f'Impeccable {viewport}', detector, base, viewport)


def interrupted(signum, _):
    raise SystemExit(128 + signum)


signal.signal(signal.SIGTERM, interrupted)
check('verification run completed', main)
print(f'SUMMARY pass_count={passes} fail_count={failures}', flush=True)
sys.exit(bool(failures))
PY
