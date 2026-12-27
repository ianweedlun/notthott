#!/usr/bin/env bash
# Verify the shared GitHub footer link against the pre-fix production footer (GET only).
# PORT defaults to 19400; CDP_PORT defaults to the next usable port.
# DSN defaults to the production read-only session; TMPDIR should be short and on ext4.
# Requires uv with Playwright/Chromium, psql, and the Impeccable launcher (IMPECCABLE override).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work=''
pid=''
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
      echo "FAIL occupied port $port" >&2
      return 2
    fi
  fi
  echo "FAIL refused port $1 (allowed integer 1024..65535 except 8123)" >&2
  return 2
}
PORT=$(check_port "${PORT:-19400}")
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
export IMPECCABLE="${IMPECCABLE:-$HOME/.hermes/skills/creative/impeccable/scripts/impeccable}"
export NOTTHOTT_TALENT_BG_DIR="${TALENT_BG_DIR:-/home/ian/notthott-artifacts/talent-tree-bg-71542}"
mkdir -p "$TMPDIR"
work=$(mktemp -d "$TMPDIR/footer-github.XXXXXX")
(cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott)
base="http://127.0.0.1:$PORT"
"$work/notthott" serve --dsn "$DSN" --addr "127.0.0.1:$PORT" \
  --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$work/server.log" 2>&1 &
pid=$!
for ((i = 0; i < 150; i++)); do
  kill -0 "$pid" 2>/dev/null || break
  if [[ "$(curl --noproxy '*' -s --max-time 1 -o /dev/null -w '%{http_code}' "$base/healthz" || true)" == 200 ]]; then
    break
  fi
  sleep 0.2
done
if (( i == 150 )) || ! kill -0 "$pid" 2>/dev/null; then
  echo "FAIL preview did not start on port $PORT" >&2
  tail -20 "$work/server.log" >&2
  exit 1
fi

rc=0
uv run --with playwright --no-project python -B -u - "$ROOT" "$base" "$CDP_PORT" "$work" <<'PY' || rc=$?
import json
import os
import subprocess
import sys
from html.parser import HTMLParser
from http.client import HTTPConnection
from pathlib import Path
from urllib.parse import urlsplit

root, base, cdp_port, work = sys.argv[1:]
sys.path.insert(0, str(Path(root) / 'toolkit/scripts'))
from density_budget import check_counts, load_budget, measure_html
from playwright.sync_api import sync_playwright

prod = 'http://127.0.0.1:8123'
github = 'https://github.com/ianweedlun/notthott'
selector = f'footer a[href="{github}"]'
routes = ('/', '/items/25', '/spells/116', '/talents/druid', '/maps', '/rares',
          '/trainers', '/search?q=frostbolt')
passed = failed = 0


def report(ok, detail):
    global passed, failed
    print(f'{"PASS" if ok else "FAIL"} {detail}')
    passed += bool(ok)
    failed += not ok


def get(server, path):
    conn = HTTPConnection(urlsplit(server).netloc, timeout=15)
    try:
        conn.request('GET', path)
        response = conn.getresponse()
        return response.status, response.read().decode('utf-8')
    finally:
        conn.close()


class Footer(HTMLParser):
    def __init__(self, html):
        super().__init__()
        self.in_footer = False
        self.anchor = None
        self.links = []
        self.feed(html)
        self.close()

    def handle_starttag(self, tag, attrs):
        if tag == 'footer':
            self.in_footer = True
        if self.in_footer and tag == 'a':
            self.anchor = dict(attrs)
            self.text = []

    def handle_data(self, data):
        if self.anchor is not None:
            self.text.append(data)

    def handle_endtag(self, tag):
        if tag == 'a' and self.anchor is not None:
            if self.anchor.get('href') is not None:
                self.links.append((self.anchor['href'], ''.join(self.text).strip(),
                                   set((self.anchor.get('rel') or '').split())))
            self.anchor = None
        if tag == 'footer':
            self.in_footer = False

    @property
    def hrefs(self):
        return {href for href, _, _ in self.links}


def http_checks():
    for path in routes:
        before_code, before_html = get(prod, path)
        after_code, after_html = get(base, path)
        before, after = Footer(before_html).hrefs, Footer(after_html)
        added, removed = after.hrefs - before, before - after.hrefs
        matches = [(text, rel) for href, text, rel in after.links if href == github]
        anchor_ok = (len(matches) == 1 and matches[0][0] == 'GitHub'
                     and {'noopener', 'noreferrer'} <= matches[0][1])
        report(before_code == after_code == 200 and bool(before) and anchor_ok
               and added == {github} and not removed,
               f'footer {path}: HTTP={before_code}->{after_code} hrefs={len(before)}->{len(after.hrefs)} '
               f'added={sorted(added)} removed={sorted(removed)} anchors={len(matches)} text_rel_ok={anchor_ok}')
        if path == '/':
            home = after_html
            internal = sorted(href for href in after.hrefs if href.startswith('/'))
            print(f'Home pre-fix footer hrefs: {sorted(before)}')
    codes = {href: get(base, href)[0] for href in internal}
    report(bool(codes) and all(code == 200 for code in codes.values()), f'internal footer HTTP: {codes}')
    response = subprocess.run(['curl', '-sS', '--max-time', '20', '-o', '/dev/null',
                               '-w', '%{http_code}', '-A', 'Mozilla/5.0', github],
                              check=True, capture_output=True, text=True)
    report(response.stdout == '200', f'GitHub HTTP: {response.stdout}')
    budget = load_budget(Path(root) / 'toolkit/density-budget.json')
    entry, = (row for row in budget if row['route'] == '/')
    counts = measure_html(home)
    breaches = check_counts(entry, counts)
    report(not breaches, f'density / reading={counts["reading"]}/{entry["max_reading"]} breaches={len(breaches)} {breaches}')


def visit(page, server):
    response = page.goto(server + '/', wait_until='load', timeout=20000)
    if response is None or response.status != 200 or response.request.redirected_from:
        raise ValueError(f'expected direct browser HTTP 200: {server}/')
    page.evaluate('document.fonts.ready.then(() => true)')


def findings(page, server):
    visit(page, server)
    result = subprocess.run([os.environ['IMPECCABLE'], 'detect', '--json', '--no-advisory',
                             '--cdp', cdp_port, '--target', server + '/'],
                            capture_output=True, text=True, timeout=90)
    if result.returncode not in (0, 2):
        raise RuntimeError(f'detector failed ({result.returncode}): {result.stderr.strip()}')
    data = json.loads(result.stdout)
    if not isinstance(data, list):
        raise ValueError('expected a detector findings list')
    return {(row['antipattern'], row.get('selector') or '') for row in data}


def browser_checks():
    with sync_playwright() as pw:
        context = pw.chromium.launch_persistent_context(
            Path(work) / 'chromium', channel='chromium',
            args=[f'--remote-debugging-port={cdp_port}', '--remote-debugging-address=127.0.0.1'],
            is_mobile=False, service_workers='block',
        )
        try:
            context.route('**/*', lambda route: route.continue_() if route.request.method == 'GET' else route.abort())
            page = context.pages[0]
            for width, height in ((1440, 900), (390, 844)):
                page.set_viewport_size({'width': width, 'height': height})
                before = findings(page, prod)
                after = findings(page, base)
                report(not after - before, f'Impeccable {width}x{height}: '
                       f'prod={sorted(before)} preview={sorted(after)} new={sorted(after - before)}')
                link = page.locator(selector)
                font = link.evaluate('(a) => parseFloat(getComputedStyle(a).fontSize)', timeout=5000) if link.count() == 1 else 0
                inner, actual_height, scroll = page.evaluate('() => [innerWidth, innerHeight, document.documentElement.scrollWidth]')
                report(font >= 12 and (inner, actual_height) == (width, height)
                       and (width != 390 or scroll <= width),
                       f'layout {width}x{height}: font={font}px viewport={inner}x{actual_height} scrollWidth={scroll}px')
        finally:
            context.close()
        with pw.chromium.launch(channel='chromium') as browser:
            page = browser.new_page(java_script_enabled=False, viewport={'width': 390, 'height': 844})
            visit(page, base)
            link = page.locator(selector)
            report(link.count() == 1 and link.is_visible() and link.inner_text() == 'GitHub', 'GitHub footer works with JS off')


for checks in (http_checks, browser_checks):
    try:
        checks()
    except Exception as exc:
        report(False, f'{checks.__name__}: {exc}')
print(f'SUMMARY pass_count={passed} fail_count={failed}')
Path(work, 'reported').touch()
sys.exit(1 if failed else 0)
PY
if [[ -f "$work/reported" ]]; then reported=1; fi
exit "$rc"
