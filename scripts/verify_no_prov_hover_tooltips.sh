#!/usr/bin/env bash
# Real Chromium hovers against a read-only candidate or a GET-only pre-fix origin.
# Set TMPDIR to a short path on ext4 for Go and Chromium temporary files.
set -euo pipefail
cd "$(dirname "$0")/.."
export PGOPTIONS='-c default_transaction_read_only=on' PYTHONDONTWRITEBYTECODE=1
exec "${PLAYWRIGHT_PYTHON:-/usr/bin/python3}" - <<'PY'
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
from html.parser import HTMLParser
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from urllib.request import urlopen

from playwright.sync_api import sync_playwright

PREVIEW_DSN = "dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'"
PROD = 'http://127.0.0.1:8123'
CHROME = os.environ.get('CHROME_BIN', str(Path.home() / '.cache/ms-playwright/chromium-1260/chrome-linux64/chrome'))
PLURALS = dict(item='items', spell='spells', npc='npcs', quest='quests', object='objects',
               dungeon='dungeons', zone='zones', faction='factions', **{'item-set': 'item-sets'})
PROVENANCE = re.compile(r'WoW: Forever|\b\d+\.\d+\.\d+\.\d+\b|Data: Notthott|\b(?:Layer|Source|Build):')
PREFIXED = ('item:25', 'spell:21992')
passes = failures = 0


def check(label, probe, *args):
    global passes, failures
    try:
        probe(*args)
    except Exception as exc:
        failures += 1
        print(f'FAIL {label}: {type(exc).__name__}: {exc}', flush=True)
    else:
        passes += 1
        print(f'PASS {label}', flush=True)


def select_ports():
    ports = []
    with ExitStack() as stack:
        for key, default in [('PORT', '19360'), ('PORT2', '19361')]:
            value = os.environ.get(key, default)
            if not re.fullmatch(r'[0-9]+', value):
                raise ValueError(f'{key}: expected a decimal port')
            port = int(value)
            if not 1024 <= port <= 65535 or port == 8123 or port in ports:
                raise ValueError(f'{key}: expected distinct ports in 1024..65535, excluding 8123')
            sock = stack.enter_context(socket.socket())
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            sock.bind(('127.0.0.1', port))
            ports.append(port)
    return ports


def stop_preview(process):
    process.terminate()
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait()


def start_preview(stack, port, base):
    dsn = os.environ.get('DSN') or PREVIEW_DSN
    read_only = subprocess.check_output(['psql', '-XAtw', dsn, '-c', 'SHOW transaction_read_only'],
                                        text=True, timeout=10).strip()
    assert read_only == 'on', 'preview DSN must be read-only'
    work = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix='verify-no-prov-')))
    binary = work / 'notthott'
    subprocess.run(['go', 'build', '-o', str(binary), './cmd/notthott'], cwd='head', check=True)
    log_path = work / 'preview.log'
    log = stack.enter_context(log_path.open('w'))
    process = subprocess.Popen([str(binary), 'serve', '--dsn', dsn, '--addr', f'127.0.0.1:{port}',
                                '--icons-dir', os.environ.get('ICONS_DIR', '/home/ian/notthott-icons'),
                                '--map-art-dir', os.environ.get('MAP_ART_DIR', '/home/ian/notthott-maps/zone/art'),
                                '--models-dir', os.environ.get('MODELS_DIR', '/home/ian/notthott-artifacts/models-71542')],
                               stdout=log, stderr=subprocess.STDOUT)
    stack.callback(stop_preview, process)
    deadline = time.monotonic() + 15
    while process.poll() is None and time.monotonic() < deadline:
        try:
            with urlopen(base + '/health', timeout=1) as response:
                if response.status == 200 and process.poll() is None:
                    return
        except OSError:
            pass
        time.sleep(.2)
    raise RuntimeError(f'preview not ready: {log_path.read_text()[-4000:]}')


def record_path(spec):
    kind, record_id = spec.split(':')
    return f'/{PLURALS[kind]}/{record_id}'


class Examples(HTMLParser):
    def __init__(self):
        super().__init__()
        self.specs = {'item:25', 'npc:288'}

    def handle_starttag(self, tag, attrs):
        if tag == 'a':
            spec = dict(attrs).get('data-notthott') or ''
            if re.fullmatch(r'[a-z-]+:[0-9]+', spec) and spec.split(':')[0] in PLURALS:
                self.specs.add(spec)


def examples_from_embed(base):
    examples = Examples()
    with urlopen(base + '/embed', timeout=10) as response:
        examples.feed(response.read().decode())
    assert {'spell:21992', 'quest:5', 'item-set:1'} <= examples.specs, examples.specs
    assert len(examples.specs) >= 10, examples.specs
    assert {spec.split(':')[0] for spec in examples.specs} == PLURALS.keys(), examples.specs
    return sorted(examples.specs)


def serve_examples(stack, port, base, specs):
    body = ('<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width">'
            '<link rel="icon" href="data:,"><title>External tooltip verification</title>'
            f'<script src="{escape(base, quote=True)}/embed/tooltips.js" defer></script>' + ''.join(
                f'<p><a data-notthott="{spec}" href="{escape(base, quote=True)}{record_path(spec)}">{spec}</a></p>'
                for spec in specs)).encode()

    class Page(BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path != '/external.html':
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header('Content-Type', 'text/html; charset=utf-8')
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *args):
            pass

    server = stack.enter_context(HTTPServer(('127.0.0.1', port), Page))
    thread = threading.Thread(target=server.serve_forever)
    thread.start()
    stack.callback(thread.join)
    stack.callback(server.shutdown)
    return f'http://127.0.0.1:{port}/external.html'


def goto(page, url):
    response = page.goto(url, wait_until='domcontentloaded')
    assert response and response.status == 200, url


def hover(page, anchor):
    tip = page.locator('#notthott-tip')
    page.mouse.move(1, 1)
    tip.wait_for(state='hidden')
    anchor.evaluate("el => el.scrollIntoView({block: 'center'})")
    # The tooltip hides on window scroll; let pending scroll events settle first.
    page.wait_for_timeout(250)
    box = anchor.bounding_box()
    assert box, 'record link has no visible box'
    page.mouse.move(1, 1)
    page.mouse.move(box['x'] + box['width'] / 2, box['y'] + box['height'] / 2)
    tip.wait_for(state='visible')
    assert tip.get_attribute('hidden') is None
    assert tip.locator('.nt-name').inner_text().strip()
    assert anchor.get_attribute('aria-describedby') == 'notthott-tip'
    return tip


def verify_candidate_tip(tip, spec, base, hrefs):
    text = tip.inner_text()
    assert not PROVENANCE.search(text), text
    if spec == 'spell:21992':
        assert '$' not in text, text
    link = tip.locator('.nt-prov a')
    assert link.inner_text() == 'Notthott', text
    href = link.get_attribute('href')
    assert href == base + record_path(spec), href
    hrefs.add(href)


def check_destination(href):
    with urlopen(href, timeout=10) as response:
        assert response.status == 200 and response.url == href, (response.status, response.url)


def assert_no_errors(errors):
    assert not errors, errors


def main():
    port, port2 = select_ports()
    mode = os.environ.get('MODE', 'candidate')
    if mode not in ('candidate', 'prefixed'):
        raise ValueError('MODE must be candidate or prefixed')
    prefixed = mode == 'prefixed'
    base = os.environ.get('EXTERNAL_BASE', PROD).rstrip('/') if prefixed else f'http://127.0.0.1:{port}'
    if prefixed and base == f'http://127.0.0.1:{port2}':
        raise ValueError('EXTERNAL_BASE must be a different origin from the static test page')
    with ExitStack() as stack:
        if not prefixed:
            start_preview(stack, port, base)
        specs = PREFIXED if prefixed else examples_from_embed(base)
        external = serve_examples(stack, port2, base, specs)
        playwright = stack.enter_context(sync_playwright())
        browser = playwright.chromium.launch(executable_path=CHROME, args=['--no-sandbox'])
        stack.callback(browser.close)
        hrefs = set()
        for width, height in ([(1440, 900)] if prefixed else [(1440, 900), (390, 844)]):
            page = browser.new_page(viewport={'width': width, 'height': height})
            errors = []
            page.set_default_timeout(7000)
            def console_error(message):
                if message.type != 'error':
                    return
                # The preview has no favicon. Ignore only Chromium's implicit
                # favicon 404, which is not a tooltip or page resource response.
                if (not prefixed and message.location.get('url') == base + '/favicon.ico'
                        and 'status of 404' in message.text):
                    return
                errors.append((message.location, message.text))

            page.on('console', console_error)
            page.on('response', lambda response: errors.append((response.url, response.status))
                    if response.status >= 400 else None)
            page.on('pageerror', lambda error: errors.append(str(error)))
            goto(page, external)

            def cross_origin(spec):
                tip = hover(page, page.locator(f'a[data-notthott="{spec}"]'))
                if prefixed:
                    text = tip.inner_text()
                    assert 'WoW: Forever' in text, text
                    print(f'PRE_FIX_SIGNATURE {spec}: {tip.locator(".nt-prov a").inner_text()}', flush=True)
                else:
                    verify_candidate_tip(tip, spec, base, hrefs)

            for spec in specs:
                check(f'{width}x{height} cross-origin {spec}', cross_origin, spec)
            if not prefixed:
                def own_site():
                    goto(page, base + '/search?q=frostbolt')
                    anchor = page.locator('a[data-notthott]:visible').first
                    spec = anchor.get_attribute('data-notthott')
                    tip = hover(page, anchor)
                    verify_candidate_tip(tip, spec, base, hrefs)
                    print(f'OWN_SITE {spec} tooltip={tip.inner_text()!r}', flush=True)

                check(f'{width}x{height} own-site record link', own_site)
            check(f'{width}x{height} no console/page errors', assert_no_errors, errors)
            page.close()
        for href in sorted(hrefs):
            check(f'HTTP 200 {href}', check_destination, href)
    if prefixed:
        # Exit 1 only for a reproduced old footer, not any setup/probe failure.
        return 2 if failures else 1
    return int(bool(failures))


def terminate(_signum, _frame):
    raise KeyboardInterrupt


signal.signal(signal.SIGTERM, terminate)
try:
    status = main()
except (Exception, KeyboardInterrupt) as exc:
    failures += 1
    print(f'FAIL {type(exc).__name__}: {exc}', flush=True)
    status = 2 if os.environ.get('MODE') == 'prefixed' else 1
print(f'SUMMARY pass_count={passes} fail_count={failures}', flush=True)
sys.exit(status)
PY
