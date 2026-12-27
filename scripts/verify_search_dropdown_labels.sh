#!/usr/bin/env bash
# Read-only search dropdown gate. PORT defaults to 19250, CDP_PORT to PORT+1.
# DSN uses PostgreSQL keyword syntax. Use an ext4 TMPDIR for Chromium locks.
# PYTHON, IMPECCABLE and DEPLOY_DIR override the installed QA tool paths.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
port=${PORT:-19250}
python=${PYTHON:-/usr/bin/python3}
export IMPECCABLE=${IMPECCABLE:-$HOME/.hermes/skills/creative/impeccable/scripts/impeccable}
export DEPLOY_DIR=${DEPLOY_DIR:-/home/ian/notthott-serve/deploy}
export PYTHONDONTWRITEBYTECODE=1
export PGOPTIONS='-c default_transaction_read_only=on'
dsn=${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}
work=
pid=
checks_started=0
cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  if (( ! checks_started )); then echo 'SUMMARY pass_count=0 fail_count=1'; fi
}
trap cleanup EXIT
trap 'exit 1' INT TERM
fail() { echo "FAIL $*" >&2; exit 1; }
valid_port() { [[ $1 =~ ^[0-9]{1,5}$ ]] && (( 10#$1 >= 1024 && 10#$1 <= 65535 && 10#$1 != 8123 )); }
valid_port "$port" || fail "invalid PORT=$port"
port=$((10#$port))
cdp=${CDP_PORT:-$((port+1))}
valid_port "$cdp" || fail "invalid CDP_PORT=$cdp (set it explicitly if PORT is 65535)"
cdp=$((10#$cdp))
(( port != cdp )) || fail 'PORT and CDP_PORT must differ'
[[ $dsn != postgres://* && $dsn != postgresql://* ]] || fail 'DSN must use keyword syntax'
"$python" - "$port" "$cdp" <<'PY'
import socket, sys
for port in map(int, sys.argv[1:]):
    with socket.socket() as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            sock.bind(('127.0.0.1', port))
        except OSError as err:
            sys.exit(f'FAIL port {port} unavailable: {err}')
PY
# Keep TMPDIR itself short: Chromium appends a Unix socket path to it.
export TMPDIR=${TMPDIR:-$HOME/.cache}
work=$(mktemp -d "$TMPDIR/search-dropdown.XXXXXX")
export PREVIEW_WORK="$work"
(cd "$root/head" && go build -o "$work/notthott" ./cmd/notthott)
# The explicit startup option is applied by pgx; PGOPTIONS also protects libpq.
"$work/notthott" serve --dsn "$dsn options='-c default_transaction_read_only=on'" \
  --addr "127.0.0.1:$port" --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
  >"$work/server.log" 2>&1 &
pid=$!
base="http://127.0.0.1:$port"
ready=0
for _ in {1..100}; do
  if ! kill -0 "$pid" 2>/dev/null; then break; fi
  if curl -fsS --max-time 2 "$base/search?q=frostbolt" -o /dev/null 2>/dev/null; then
    ready=1
    break
  fi
  sleep 0.2
done
if (( ! ready )); then
  tail -20 "$work/server.log" >&2
  fail 'preview did not become ready'
fi

checks_started=1
"$python" - "$base" "$cdp" <<'PY'
import json
import os
import re
import subprocess
import sys
import urllib.request
from html.parser import HTMLParser
from pathlib import Path

route = '/search?q=frostbolt'
candidate, cdp = sys.argv[1:]
prod = 'http://127.0.0.1:8123'
promoted = {
    'creature_family': 'Creature families', 'holiday': 'Holidays',
    'item_source': 'Item sources', 'mount': 'Mounts', 'npc_spawn': 'NPC spawns',
    'quest_relation': 'Quest relations', 'race': 'Races', 'reputation': 'Reputation',
    'talent': 'Talents', 'talent_tab': 'Talent tabs', 'taxi_node': 'Flight points',
    'title': 'Titles', 'trainer_service': 'Trainer services', 'zone_level': 'Zone levels',
}
passed = failed = 0


def check(ok, name, detail):
    global passed, failed
    passed += bool(ok)
    failed += not ok
    print(f'{"PASS" if ok else "FAIL"} {name}: {detail}', flush=True)


class SearchHTML(HTMLParser):
    def __init__(self, html):
        super().__init__()
        self.in_select = False
        self.in_cell = False
        self.badge = False
        self.option = None
        self.text = []
        self.options = []
        self.badges = []
        self.feed(html)
        self.close()

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == 'select':
            self.in_select = attrs.get('name') == 'kind'
        elif tag == 'option' and self.in_select:
            self.option = (attrs.get('value'), [])
        elif tag == 'td':
            self.in_cell, self.badge, self.text = True, False, []
        elif tag == 'span' and self.in_cell and 'badge-ghost' in attrs.get('class', '').split():
            self.badge = True

    def handle_data(self, data):
        if self.option is not None:
            self.option[1].append(data)
        if self.in_cell:
            self.text.append(data)

    def handle_endtag(self, tag):
        if tag == 'option' and self.option is not None:
            value, text = self.option
            self.options.append((value, ''.join(text).strip()))
            self.option = None
        elif tag == 'select':
            self.in_select = False
        elif tag == 'td' and self.in_cell:
            if self.badge:
                self.badges.append(''.join(self.text).strip())
            self.in_cell = False


def fetch(base):
    with urllib.request.urlopen(base + route, timeout=20) as response:
        return response.read().decode('utf-8')


def html_checks(preview, deployed):
    page, baseline = SearchHTML(preview), SearchHTML(deployed)
    keys = [key for key, _ in page.options]
    baseline_keys = [key for key, _ in baseline.options]
    opts, before = dict(page.options), dict(baseline.options)
    check(bool(page.badges) and all(t and '_' not in t for t in page.badges)
          and page.badges == baseline.badges, 'Kind badges',
          f'{len(page.badges)} cells, underscores={sum("_" in t for t in page.badges)}, '
          f'unchanged={(page.badges == baseline.badges)}')
    check(keys == baseline_keys and len(keys) == len(opts) and keys.count('') == 1
          and all(key is not None and (not key or re.fullmatch(r'[a-z][a-z0-9_]*', key)) for key in keys)
          and {'npc_spawn', 'taxi_node', 'item_set'} <= opts.keys(), 'Raw option values', keys)
    bad = [(k, t) for k, t in page.options if not t or '_' in t or t == k]
    check(not bad and len(opts) > 1, 'Option texts', f'invalid={bad}')
    for key, want in promoted.items():
        if key in opts:
            check(opts[key] == want, f'Label {key}', f'{before.get(key)!r} -> {opts[key]!r}; want {want!r}')


def density_checks(preview, deployed):
    deploy = Path(os.environ['DEPLOY_DIR'])
    sys.path.insert(0, str(deploy / 'toolkit/scripts'))
    from density_budget import check_counts, load_budget, measure_html
    budget = deploy / 'toolkit/density-budget.json'
    entries = [e for e in load_budget(budget) if e['route'] in ('/search', route)]
    counts, live = measure_html(preview), measure_html(deployed)
    breaches = [b for e in entries for b in check_counts(e, counts)]
    # With no route ceiling, compare the full-page counters to the live baseline.
    if not entries:
        breaches = [key for key in ('reading', 'dom') if counts[key] > live[key]]
    check(not breaches and counts['dom'] > 0, 'Density measure_html',
          f'budget={budget} pinned={bool(entries)} candidate={counts} deployed={live} breaches={breaches}')


def detector(base):
    result = subprocess.run([os.environ['IMPECCABLE'], 'detect', '--cdp', cdp,
                             '--target', base + route, '--json', '--no-advisory'],
                            capture_output=True, text=True, timeout=45)
    if result.returncode not in (0, 2):
        raise RuntimeError(f'Impeccable rc={result.returncode}: {result.stderr.strip()}')
    findings = json.loads(result.stdout)
    if not isinstance(findings, list) or bool(findings) != (result.returncode == 2):
        raise ValueError(f'Unexpected Impeccable output (rc={result.returncode}): {findings!r}')
    return {(f['antipattern'], f['selector']) for f in findings}


def browser_checks():
    from playwright.sync_api import sync_playwright
    profile = Path(os.environ['PREVIEW_WORK']) / 'chromium'
    with sync_playwright() as pw:
        with pw.chromium.launch_persistent_context(str(profile), headless=True, channel='chromium', args=[
            '--remote-debugging-address=127.0.0.1', f'--remote-debugging-port={cdp}',
        ]) as browser:
            page = browser.pages[0]
            for w, h in ((390, 844), (1440, 900)):
                size = f'{w}x{h}'
                page.set_viewport_size({'width': w, 'height': h})
                findings = []
                for base in (candidate, prod):
                    response = page.goto(base + route, wait_until='networkidle', timeout=20000)
                    if response is None or response.status != 200:
                        raise RuntimeError(f'Navigation failed: {base + route}')
                    findings.append(detector(base))
                new = findings[0] - findings[1]
                check(not new, f'Impeccable {size}',
                      f'candidate={len(findings[0])} prod={len(findings[1])} new={sorted(new)}')
        with pw.chromium.launch(headless=True, channel='chromium') as browser:
            for w, h in ((390, 844), (1440, 900)):
                size = f'{w}x{h}'
                page = browser.new_page(viewport={'width': w, 'height': h}, java_script_enabled=False)
                response = page.goto(candidate + route, timeout=20000)
                select = page.locator('select[name="kind"]')
                font = select.evaluate('(s) => parseFloat(getComputedStyle(s).fontSize)', timeout=5000)
                width, scroll = page.evaluate('() => [innerWidth, document.documentElement.scrollWidth]')
                check(response.status == 200 and font >= 12 and width == w and scroll == width,
                      f'Playwright JS-off {size}', f'font={font:g}px width={width}px scrollWidth={scroll}px')
                page.close()


try:
    preview, deployed = fetch(candidate), fetch(prod)
    html_checks(preview, deployed)
    density_checks(preview, deployed)
    browser_checks()
except Exception as err:
    check(False, 'verification error', str(err))
print(f'SUMMARY pass_count={passed} fail_count={failed}')
sys.exit(bool(failed))
PY
