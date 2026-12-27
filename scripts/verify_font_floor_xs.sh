#!/usr/bin/env bash
# Check the rendered 12px floor. EXTERNAL_BASE uses a GET-only three-route probe;
# otherwise build and serve this checkout on PORT with read-only PostgreSQL.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
port=${PORT:-19230}
base=${EXTERNAL_BASE:-}
external=0
pid=
work=
reported=0
cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  if [[ "$reported" == 0 ]]; then echo 'SUMMARY pass_count=0 fail_count=1'; fi
}
trap cleanup EXIT
trap 'exit 1' INT TERM
fail() { echo "FAIL $*" >&2; exit 1; }

if ! port=$(python3 - "$port" <<'PY'
import re
import sys

raw = sys.argv[1]
if not re.fullmatch(r'[0-9]+', raw):
    sys.exit(1)
port = int(raw.lstrip('0') or '0')
if not 1024 <= port <= 65535 or port == 8123:
    sys.exit(1)
print(port)
PY
); then
  fail 'refused_port (allowed integer 1024-65535 except 8123)'
fi
tmp_root=${TMPDIR:-$HOME/.cache/notthott}
# The fallback mounts a fresh ext4-backed /tmp; keep the probe itself outside it.
case "$(realpath -m "$tmp_root")" in
  /tmp|/tmp/*) tmp_root="$HOME/.cache/notthott" ;;
esac
mkdir -p "$tmp_root"
work=$(mktemp -d "$tmp_root/verify-font-floor.XXXXXX")
if [[ -n "$base" ]]; then
  external=1
else
  listeners=$(ss -H -tln "sport = :$port")
  [[ -z "$listeners" ]] || fail "port_already_in_use port=$port"
  base="http://127.0.0.1:$port"
  export PGOPTIONS='-c default_transaction_read_only=on'
  dsn=${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}
  dsn=$(python3 - "$dsn" <<'PY'
import sys
from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

dsn = sys.argv[1]
options = '-c default_transaction_read_only=on'
if dsn.startswith(('postgres://', 'postgresql://')):
    url = urlsplit(dsn)
    params = [(k, v) for k, v in parse_qsl(url.query, keep_blank_values=True) if k != 'options']
    dsn = urlunsplit(url._replace(query=urlencode(params + [('options', options)])))
else:
    dsn += f" options='{options}'"
print(dsn)
PY
)
  (cd "$root/head" && go build -o "$work/notthott" ./cmd/notthott)
  "$work/notthott" serve --dsn "$dsn" --addr "127.0.0.1:$port" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    --map-art-dir "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" \
    >"$work/server.log" 2>&1 &
  pid=$!
  ready=0
  for _ in {1..120}; do
    if curl -fsS --max-time 1 -o /dev/null "$base/health" 2>/dev/null; then ready=1; break; fi
    kill -0 "$pid" 2>/dev/null || break
    sleep .25
  done
  if [[ "$ready" != 1 ]]; then
    tail -20 "$work/server.log" >&2
    fail "preview_not_ready port=$port"
  fi
fi

cat >"$work/probe.py" <<'PY'
import json
import os
import re
import sys
from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright

BASE, EXTERNAL = sys.argv[1].rstrip('/'), sys.argv[2] == '1'
PROD = 'http://127.0.0.1:8123'
VIEWS = ((1440, 900), (390, 844))
SMOKE = ('/dungeons', '/dungeons/36', '/consumables')
INDEXES = {
    '/dungeons': '/dungeons', '/consumables': '/items', '/corrections': None,
    '/diff': None, '/events': '/events', '/vendors': '/vendors',
    '/trainers': '/trainers', '/mounts': '/mounts', '/reputation': '/factions',
    '/titles': '/titles', '/zones': '/zones', '/data-releases': '/data-releases',
}
SCAN = '''() => {
    const visible = [...document.querySelectorAll('main *')].filter(el => {
        if (el.closest('details, option, script, style, template, noscript') ||
            !el.getClientRects().length || !el.checkVisibility({opacityProperty: true, visibilityProperty: true})) return false;
        const rect = el.getBoundingClientRect();
        return rect.width > 0 && rect.height > 0;
    });
    const measured = visible.map(el => [el, parseFloat(getComputedStyle(el).fontSize)]);
    return {
        min: Math.min(...measured.map(([, px]) => px)),
        below: measured.filter(([, px]) => px < 12).map(([el, px]) => ({
            px, tag: el.localName, classes: el.getAttribute('class'),
            name: el.getAttribute('name'), text: el.textContent.trim().slice(0, 50),
        })),
    };
}'''
CONTROLS = ('main form.bfilters input[name="q"]', 'main form.bfilters select[name="type"]',
            'main form.bfilters button[type="submit"]')
passed = failed = at_eleven = 0


def report(ok, detail):
    global passed, failed
    passed += bool(ok)
    failed += not ok
    print(f'{"PASS" if ok else "FAIL"} {detail}', flush=True)


def visit(page, base, path):
    response = page.goto(base + path, wait_until='load', timeout=30000)
    if not response or response.status != 200 or response.request.redirected_from:
        raise ValueError(f'{path} expected direct HTTP 200; got {response.status if response else "no response"}')
    page.locator('main').wait_for(state='visible', timeout=5000)


def details(page, prefix):
    record_id = r'v\d+(?:\.\d+)+' if prefix == '/data-releases' else r'\d+'
    for href in page.locator('main a[href]').evaluate_all('(links) => links.map(a => a.href)'):
        url = urlsplit(href)
        if url.netloc == urlsplit(BASE).netloc and re.fullmatch(re.escape(prefix) + '/' + record_id, url.path):
            return url.path
    raise ValueError(f'no {prefix}/<id> record link found on {page.url}')


def heights(page):
    return [page.locator(selector).evaluate('(el) => el.getBoundingClientRect().height', timeout=5000)
            for selector in CONTROLS]


def check(page, path, viewport, before):
    global at_eleven
    try:
        visit(page, BASE, path)
        data = page.evaluate(SCAN)
        below = data['below']
        eleven = sum(el['px'] == 11 for el in below)
        at_eleven += eleven
        report(data['min'] is not None and not below,
               f'{viewport} {path} HTTP=200 min_px={data["min"]} below_12px={len(below)} at_11px={eleven}'
               + (f' elements={json.dumps(below)}' if below else ''))
        if path == '/dungeons':
            after = heights(page)
            delta = [a - b for a, b in zip(after, before)] if before is not None else None
            report(min(after) >= 24 and (delta is None or all(0 <= d <= 2 for d in delta)),
                   f'{viewport} {path} heights_px={after} pre_fix_px={before} delta_px={delta} selectors={CONTROLS}')
        return True
    except Exception as exc:
        report(False, f'{viewport} {path} {exc}')
        return False


os.environ['TMPDIR'] = '/tmp'
with sync_playwright() as pw:
    browser = pw.chromium.launch(
        executable_path=os.environ.get('CHROMIUM', '/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome'),
        args=['--no-sandbox'],
    )
    routes = list(SMOKE if EXTERNAL else (*INDEXES, '/dungeons/36', '/trainers/542', '/diff?mode=build', '/diff/item'))
    for width, height in VIEWS:
        viewport = f'{width}x{height}'
        context = browser.new_context(viewport={'width': width, 'height': height},
                                      is_mobile=False, service_workers='block')
        context.route('**/*', lambda route: route.continue_() if route.request.method == 'GET' else route.abort())
        page = context.new_page()
        before = None
        if not EXTERNAL:
            try:
                visit(page, PROD, '/dungeons')
                before = heights(page)
            except Exception as exc:
                report(False, f'{viewport} pre-fix /dungeons heights unavailable: {exc}')
        discover = not EXTERNAL and width == VIEWS[0][0]
        for path in routes:
            if check(page, path, viewport, before) and discover and INDEXES.get(path):
                try:
                    detail = details(page, INDEXES[path])
                    if detail not in routes:
                        routes.append(detail)
                except ValueError as exc:
                    report(False, str(exc))
        context.close()
    browser.close()

if not EXTERNAL:
    report(len(routes) >= 24, f'distinct_routes={len(routes)} required=24')
if EXTERNAL and at_eleven:
    print(f'PRE_FIX_SIGNATURE at_11px={at_eleven}')
print(f'SUMMARY pass_count={passed} fail_count={failed}')
sys.exit(1 if failed else 0)
PY

# Keep the environment outside /tmp so the browser fallback can remount it.
uv venv "$work/venv" --quiet
uv pip install --python "$work/venv/bin/python" playwright --quiet
python="$work/venv/bin/python"
if "$python" "$work/probe.py" "$base" "$external" >"$work/probe.log" 2>&1; then
  rc=0
else
  rc=$?
  if grep -qiE 'EDQUOT|Disk quota|No space left' "$work/probe.log"; then
    mkdir "$work/chrome-tmp"
    rc=0
    bwrap --dev-bind / / --bind "$work/chrome-tmp" /tmp \
      env TMPDIR=/tmp "$python" "$work/probe.py" "$base" "$external" >"$work/probe.log" 2>&1 || rc=$?
  fi
fi
cat "$work/probe.log"
if grep -q '^SUMMARY ' "$work/probe.log"; then reported=1; fi
exit "$rc"
