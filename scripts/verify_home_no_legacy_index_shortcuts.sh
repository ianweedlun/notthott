#!/usr/bin/env bash
# Verify homepage deduplication against GET-only production and a local preview.
# PORT defaults to 19470; CDP_PORT defaults to the next port (or previous at 65535).
# Optional overrides: DSN (libpq conninfo), CHROME_BIN, IMPECCABLE, SCREENSHOT.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
fail() {
  printf 'FAIL %s\nSUMMARY pass_count=0 fail_count=1\n' "$*" >&2
  exit 1
}
valid_port() {
  [[ "$1" =~ ^[0-9]{1,5}$ ]] && (( 10#$1 >= 1024 && 10#$1 <= 65535 && 10#$1 != 8123 ))
}
PORT="${PORT:-19470}"
valid_port "$PORT" || fail "refused_port port=$PORT"
PORT=$((10#$PORT))
NEXT_PORT=$(( PORT == 65535 || PORT == 8122 ? PORT - 1 : PORT + 1 ))
CDP_PORT="${CDP_PORT:-$NEXT_PORT}"
valid_port "$CDP_PORT" || fail "refused_cdp_port port=$CDP_PORT"
CDP_PORT=$((10#$CDP_PORT))
[[ "$PORT" != "$CDP_PORT" ]] || fail "preview and CDP ports must differ"
for port in "$PORT" "$CDP_PORT"; do
  listeners=$(ss -H -tln "sport = :$port") || fail "port_probe port=$port"
  [[ -z "$listeners" ]] || fail "port_already_in_use port=$port"
done

export PGOPTIONS='-c default_transaction_read_only=on'
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
DSN_RO="$DSN options='$PGOPTIONS'"
export TMPDIR="${VERIFY_TMPDIR:-$HOME/.cache}"
[[ "$(findmnt -no FSTYPE -T "$TMPDIR")" == ext4 ]] || fail "use an ext4 VERIFY_TMPDIR"
WORK=$(mktemp -d "$TMPDIR/verify-home.XXXXXX") || fail "mktemp"
SERVER_PID=''
cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf -- "$WORK"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

(cd "$ROOT/head" && go build -o "$WORK/notthott" ./cmd/notthott) || fail "build_preview"
NOTTHOTT_TALENT_BG_DIR="${TALENT_BG_DIR:-$HOME/notthott-artifacts/talent-tree-bg-71542}" \
  "$WORK/notthott" serve --dsn "$DSN_RO" --addr "127.0.0.1:$PORT" \
  --icons-dir "${ICONS_DIR:-$HOME/notthott-icons}" >"$WORK/server.log" 2>&1 &
SERVER_PID=$!
BASE="http://127.0.0.1:$PORT"
ready=false
for _ in $(seq 1 100); do
  kill -0 "$SERVER_PID" 2>/dev/null || break
  if [[ "$(curl -sS --max-time 2 -o /dev/null -w '%{http_code}' "$BASE/" 2>/dev/null)" == 200 ]]; then
    ready=true
    break
  fi
  sleep 0.2
done
if [[ "$ready" != true ]]; then
  tail -20 "$WORK/server.log" >&2
  fail "preview_not_ready"
fi

export PYTHONPATH="$ROOT/toolkit/scripts"
export CHROME_BIN="${CHROME_BIN:-$HOME/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
export IMPECCABLE="${IMPECCABLE:-$HOME/.hermes/skills/creative/impeccable/scripts/impeccable}"
/usr/bin/python3 -B - "$BASE" "$ROOT/toolkit/density-budget.json" "$CDP_PORT" "$WORK" <<'PY'
import json
import os
import re
import subprocess
import sys
from collections import Counter
from pathlib import Path
from urllib.request import build_opener, HTTPRedirectHandler

base, budget_file, cdp_port, work = sys.argv[1:]
prod = 'http://127.0.0.1:8123'
hrefs = ('/quests', '/spells', '/items', '/npcs', '/objects', '/zones', '/item-sets', '/dungeons')
passed = failed = 0


def report(ok, detail):
    global passed, failed
    print(f'{"PASS" if ok else "FAIL"} {detail}', flush=True)
    passed += bool(ok)
    failed += not ok


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def get(url):
    with build_opener(NoRedirect()).open(url, timeout=15) as response:
        if response.status != 200:
            raise ValueError(f'{url}: HTTP {response.status}')
        return response.read().decode('utf-8')


def static_checks():
    before, after = get(prod + '/'), get(base + '/')
    old, new = (BeautifulSoup(body, 'html.parser') for body in (before, after))
    for selector in ('details.legacy-kinds', '.kindcard'):
        count = len(new.select(selector))
        report(count == 0, f'{selector} count={count}')
    report('Index shortcuts' not in after, f'raw shortcut label count={after.count("Index shortcuts")}')
    for href in hrefs:
        selector = f'main a[href="{href}"]'
        counts = len(old.select(selector)), len(new.select(selector))
        report(counts == (2, 1), f'{href} main href count {counts[0]} -> {counts[1]}')
        try:
            get(base + href)
            report(True, f'GET {href} HTTP 200')
        except Exception as exc:
            report(False, f'GET {href}: {exc}')
    groups = new.select('main .intent-group')
    heading = new.select_one('main .kinds h2')
    report(len(groups) >= 3 and heading and heading.get_text(strip=True) == 'Browse the reference',
           f'Browse the reference groups={len(groups)}')
    cards = new.select('.intent-card')
    card_hrefs = Counter(card.get('href') for card in cards)
    duplicates = {href: n for href, n in card_hrefs.items() if n > 1}
    report(cards and all(card_hrefs) and not duplicates,
           f'intent cards={len(cards)} duplicate hrefs={duplicates}')
    entry, = [e for e in load_budget(budget_file) if e['route'] == '/']
    old_counts, new_counts = measure_html(before), measure_html(after)
    breaches = check_counts(entry, new_counts)
    report(not breaches, f'full-page Method M prod={old_counts} preview={new_counts} '
                         f'max_reading={entry["max_reading"]} breaches={breaches}')


def detector(page, url):
    expect_200(page.goto(url))
    page.evaluate('document.fonts.ready.then(() => true)')
    result = subprocess.run([os.environ['IMPECCABLE'], 'detect', '--json', '--cdp', cdp_port,
                             '--target', url], capture_output=True, text=True, timeout=90)
    if result.returncode not in (0, 2):
        raise RuntimeError(f'Impeccable exit {result.returncode}: {result.stderr.strip()}')
    rows = json.loads(result.stdout)
    if not isinstance(rows, list):
        raise ValueError('expected an Impeccable findings array')
    identities = lambda rows: {(r['antipattern'], r.get('selector') or '') for r in rows}
    primary = [r for r in rows if r.get('severity') != 'advisory']
    advisory = [r for r in rows if r.get('severity') == 'advisory']
    return identities(primary), identities(advisory)


def expect_200(response):
    if not response or response.status != 200 or response.request.redirected_from:
        raise ValueError(f'expected direct browser HTTP 200: {response}')


def browser_checks():
    with sync_playwright() as pw:
        with pw.chromium.launch_persistent_context(
            Path(work) / 'chrome', executable_path=os.environ['CHROME_BIN'],
            args=['--no-sandbox', f'--remote-debugging-port={cdp_port}',
                  '--remote-debugging-address=127.0.0.1'], is_mobile=False, service_workers='block',
        ) as context:
            context.route('**/*', lambda route: route.continue_() if route.request.method == 'GET' else route.abort())
            page = context.pages[0]
            page.set_default_timeout(10000)
            errors = []
            page.on('pageerror', lambda error: errors.append(str(error)))
            for width, height in ((1440, 900), (390, 844)):
                viewport = f'{width}x{height}'
                page.set_viewport_size(dict(width=width, height=height))
                try:
                    before, before_advisory = detector(page, prod + '/')
                    after, after_advisory = detector(page, base + '/')
                    new = after - before
                    new_advisory = after_advisory - before_advisory
                    report(not (new or new_advisory), f'{viewport} Impeccable primary {len(before)} -> {len(after)} '
                                    f'new={sorted(new)}; advisory {len(before_advisory)} -> {len(after_advisory)} '
                                    f'new_advisory={sorted(new_advisory)}')
                except Exception as exc:
                    report(False, f'{viewport} detector: {exc}')

                errors.clear()
                expect_200(page.goto(base + '/'))
                main = page.locator('main')
                report(page.locator('details.legacy-kinds, .kindcard').count() == 0
                       and 'Index shortcuts' not in main.inner_text(), f'{viewport} no legacy shortcut DOM/text')
                minimum, scroll, inner = page.evaluate('''() => [Math.min(...Array.from(
                    document.querySelectorAll('main, main *')).filter(el => el.checkVisibility() &&
                    !el.closest('details:not([open])')).map(el => parseFloat(getComputedStyle(el).fontSize))),
                    document.documentElement.scrollWidth, innerWidth]''')
                report(12 <= minimum < float('inf') and scroll <= inner == width,
                       f'{viewport} visible main min font={minimum}px document/viewport={scroll}/{inner}')
                report(not errors, f'{viewport} home pageerrors={errors}')
                if width == 1440 and os.environ.get('SCREENSHOT'):
                    page.screenshot(path=os.environ['SCREENSHOT'], full_page=True)

                form = main.locator('form.omni[action="/search"]')
                form.locator('input[name="q"]').fill('Frostbolt')
                with page.expect_navigation() as nav:
                    form.locator('button[type="submit"]').click()
                expect_200(nav.value)
                results = page.locator('#search-results a[href^="/spells/"]', has_text=re.compile('Frostbolt', re.I))
                report(page.url == base + '/search?q=Frostbolt' and results.count() > 0,
                       f'{viewport} Frostbolt search HTTP 200 spell links={results.count()}')
                page.go_back()
                with page.expect_navigation() as nav:
                    main.locator('.intent-card[href="/quests"]').click()
                expect_200(nav.value)
                report(page.url == base + '/quests', f'{viewport} Quests card HTTP 200')
                page.go_back()

        with pw.chromium.launch(executable_path=os.environ['CHROME_BIN'], args=['--no-sandbox']) as browser:
            page = browser.new_page(java_script_enabled=False)
            expect_200(page.goto(base + '/'))
            main = page.locator('main')
            report(main.locator('form.omni[action="/search"] input[name="q"]').is_visible()
                   and main.get_by_role('heading', name='Browse the reference').is_visible()
                   and all(main.locator(f'a.intent-card[href="{href}"]').is_visible() for href in hrefs)
                   and 'Index shortcuts' not in main.inner_text(), 'JS-off home search and browse links visible')


try:
    from bs4 import BeautifulSoup
    from density_budget import check_counts, load_budget, measure_html
    from playwright.sync_api import sync_playwright
    static_checks()
    browser_checks()
except Exception as exc:
    report(False, f'verifier error: {exc}')
finally:
    print(f'SUMMARY pass_count={passed} fail_count={failed}')
sys.exit(bool(failed))
PY
