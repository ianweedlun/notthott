#!/usr/bin/env bash
# Verify SSR discovery, density and responsive styling on a read-only preview.
# PORT defaults to 19240; Chromium CDP uses the next port unless CDP_PORT is set.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work=
pid=
reported=0
# Called by the EXIT trap below.
# shellcheck disable=SC2329
cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  if (( ! reported )); then echo 'SUMMARY pass_count=0 fail_count=1'; fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

check_port() {
  if [[ "$1" =~ ^0*([0-9]{1,5})$ ]]; then
    local port=$((10#${BASH_REMATCH[1]})) listeners
    if (( port >= 1024 && port <= 65535 && port != 8123 )); then
      listeners=$(ss -H -tln "sport = :$port") || return 1
      if [[ -z "$listeners" ]]; then printf '%s\n' "$port"; return; fi
      echo "FAIL port $port already in use" >&2
      return 2
    fi
  fi
  echo "FAIL refused port $1 (allowed integer 1024–65535 except 8123)" >&2
  return 2
}
PORT=$(check_port "${PORT:-19240}")
# Skip the prod port and wrap at the end of the TCP port range.
next=$((PORT + 1))
if (( next == 8123 )); then next=8124; fi
if (( next > 65535 )); then next=1024; fi
CDP_PORT=$(check_port "${CDP_PORT:-$next}")
if (( CDP_PORT == PORT )); then echo 'FAIL CDP and preview ports must differ' >&2; exit 2; fi

export PGOPTIONS='-c default_transaction_read_only=on'
DEFAULT_DSN="dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='$PGOPTIONS'"
DSN="${DSN:-$DEFAULT_DSN}"
if [[ "$(psql -XAt -w -d "$DSN" -c 'SHOW transaction_read_only')" != on ]]; then
  echo 'FAIL preview database session is not confirmed read-only' >&2
  exit 1
fi

export TMPDIR="${TMPDIR:-$HOME/.cache/notthott}"
mkdir -p "$TMPDIR"
work=$(mktemp -d "$TMPDIR/verify-nav-maps-rares.XXXXXX")
(cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott)
NOTTHOTT_CODE_SOURCE=preview "$work/notthott" serve --dsn "$DSN" --addr "127.0.0.1:$PORT" >"$work/server.log" 2>&1 &
pid=$!
for ((i = 0; i < 150; i++)); do
  kill -0 "$pid" 2>/dev/null || break
  if [[ "$(curl --noproxy '*' -s --max-time 1 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/healthz" || true)" == 200 ]] && kill -0 "$pid" 2>/dev/null; then
    break
  fi
  sleep 0.2
done
if (( i == 150 )) || ! kill -0 "$pid" 2>/dev/null; then
  echo "FAIL preview did not start on port $PORT" >&2
  tail -20 "$work/server.log" >&2
  exit 1
fi

export IMPECCABLE_LAUNCHER="${IMPECCABLE_LAUNCHER:-$HOME/.hermes/skills/creative/impeccable/scripts/impeccable}"
rc=0
uv run --with playwright --no-project python -B -u - "$ROOT" "$PORT" "$CDP_PORT" "$work" >"$work/check.log" 2>&1 <<'PY' || rc=$?
import json
import os
import subprocess
import sys
import xml.etree.ElementTree as ET
from collections import Counter
from html.parser import HTMLParser
from http.client import HTTPConnection
from pathlib import Path
from urllib.parse import urlparse

from playwright.sync_api import sync_playwright

root, port, cdp_port, work = sys.argv[1:]
sys.path.insert(0, str(Path(root) / 'toolkit/scripts'))
from density_budget import check_counts, load_budget, measure_html

base = f'http://127.0.0.1:{port}'
prod = 'http://127.0.0.1:8123'
routes = ('/maps', '/rares')
passed = failed = 0


def report(ok, detail):
    global passed, failed
    passed += bool(ok)
    failed += not ok
    print(f'{"PASS" if ok else "FAIL"} {detail}')


def get(path, server=base):
    conn = HTTPConnection(urlparse(server).netloc, timeout=20)
    try:
        conn.request('GET', path)
        response = conn.getresponse()
        report(response.status == 200, f'GET {server}{path}: HTTP {response.status}')
        return response.read().decode('utf-8') if response.status == 200 else ''
    finally:
        conn.close()


class Links(HTMLParser):
    def __init__(self):
        super().__init__()
        self.hrefs = Counter()

    def handle_starttag(self, tag, attrs):
        if tag == 'a':
            self.hrefs[dict(attrs).get('href')] += 1


def sitemap_paths(xml):
    ns = '{http://www.sitemaps.org/schemas/sitemap/0.9}'
    # These fixed loopback endpoints serve UTF-8. Reject DTDs before parsing
    # so unneeded entity definitions cannot reach ElementTree.
    if '<!DOCTYPE' in xml:
        raise ValueError('unexpected sitemap DTD')
    parsed = ET.fromstring(xml)
    if parsed.tag != ns + 'urlset':
        raise ValueError('expected a sitemap urlset')
    return [urlparse(loc.text or '').path for loc in parsed.findall(f'{ns}url/{ns}loc')]


def http_checks():
    budget = Path('/home/ian/notthott-serve/deploy/toolkit/density-budget.json')
    if not budget.is_file():
        budget = Path(root) / 'toolkit/density-budget.json'
    rows = load_budget(budget)
    for path in ('/', '/sitemap'):
        html = get(path)
        links = Links()
        links.feed(html)
        links.close()
        counts = {target: links.hrefs[target] for target in routes}
        report(all(counts.values()), f'{path} SSR anchor counts: {counts}')
        density = measure_html(html)
        pinned = [row for row in rows if row['route'] == path]
        limits = [{key: value for key, value in row.items() if key.startswith('max_')} for row in pinned]
        breaches = [breach for row in pinned for breach in check_counts(row, density)]
        report(bool(html) and (bool(pinned) or path == '/sitemap') and not breaches,
               f'DENSITY {path} {density} limits={limits or "no pinned row"} breaches={breaches} budget={budget}')
    xml = '/sitemap-pages.xml'
    before = sitemap_paths(get(xml, prod))
    after = sitemap_paths(get(xml))
    report(all(after.count(path) == 1 for path in routes) and len(after) == len(set(after)),
           f'{xml} paths prod={len(before)} preview={len(after)} added={sorted(set(after) - set(before))} removed={sorted(set(before) - set(after))}')
    # Exact same-origin hrefs share a destination even if rendered multiple times.
    for path in routes:
        get(path)


def visit(page, url):
    response = page.goto(url, wait_until='load', timeout=20000)
    if response is None or response.status != 200 or response.request.redirected_from:
        raise ValueError(f'expected direct browser HTTP 200: {url}')
    page.evaluate('document.fonts.ready.then(() => true)')


def findings(page, server):
    visit(page, server + '/')
    result = subprocess.run([os.environ['IMPECCABLE_LAUNCHER'], 'detect', '--json', '--cdp', cdp_port],
                            capture_output=True, text=True, timeout=90)
    if result.returncode not in (0, 2):
        raise RuntimeError(f'detector failed ({result.returncode}): {result.stderr.strip()}')
    data = json.loads(result.stdout)
    if not isinstance(data, list):
        raise ValueError('expected a detector findings list')
    return {(row['antipattern'], row.get('selector') or '') for row in data}


def mobile(page, path):
    visit(page, base + path)
    scopes = page.locator('[data-nav-menu="database"]')
    if not scopes.count():
        raise ValueError('Database nav missing')
    for scope in scopes.all():
        scope.evaluate('(details) => { details.open = true; }')
    selectors = ['[data-nav-menu="database"]'] + (['main .sitemap-group'] if path == '/sitemap' else [])
    links = page.locator(', '.join(f'{scope} a[href="{route}"]' for scope in selectors for route in routes))
    sizes = links.evaluate_all('(links) => links.map(a => [a.getAttribute("href"), getComputedStyle(a).fontSize])')
    sizes_by_href = Counter(href for href, _ in sizes)
    report(all(sizes_by_href[route] >= len(selectors) for route in routes) and all(px == '12px' for _, px in sizes),
           f'390x844 {path} nav/sitemap computed sizes={sizes}')
    widths = page.evaluate('''() => ({viewport: innerWidth, document: document.documentElement.scrollWidth,
                                     groups: [...document.querySelectorAll('[data-nav-menu="database"] .navdrop, main .sitemap-group')]
                                       .map(el => [el.clientWidth, el.scrollWidth])})''')
    report(widths['viewport'] == 390 and widths['document'] == 390
           and all(scroll <= client for client, scroll in widths['groups']),
           f'390x844 {path} horizontal overflow widths={widths}')


def browser_checks():
    with sync_playwright() as pw:
        context = pw.chromium.launch_persistent_context(
            Path(work) / 'chromium', channel='chromium',
            args=[f'--remote-debugging-port={cdp_port}', '--remote-debugging-address=127.0.0.1'],
            viewport={'width': 1440, 'height': 900}, is_mobile=False, service_workers='block',
        )
        try:
            context.route('**/*', lambda route: route.continue_() if route.request.method == 'GET' else route.abort())
            page = context.pages[0]
            for width, height in ((1440, 900), (390, 844)):
                page.set_viewport_size({'width': width, 'height': height})
                before = findings(page, prod)
                after = findings(page, base)
                added = sorted(after - before)
                report(not added, f'Impeccable {width}x{height}: prod={sorted(before)} preview={sorted(after)} new={added}')
            for path in ('/', '/sitemap'):
                mobile(page, path)
        finally:
            context.close()


try:
    http_checks()
    if not failed:
        browser_checks()
except Exception as exc:
    report(False, f'{type(exc).__name__}: {exc}')
print(f'SUMMARY pass_count={passed} fail_count={failed}')
sys.exit(1 if failed else 0)
PY
cat "$work/check.log"
if grep -q '^SUMMARY ' "$work/check.log"; then reported=1; fi
exit "$rc"
