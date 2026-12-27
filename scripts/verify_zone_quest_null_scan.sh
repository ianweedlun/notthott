#!/usr/bin/env bash
# #420: live SSR/SQL roster parity, unchanged zone API, and browser non-regression.
# PORT defaults to 19280. CDP_PORT defaults to the adjacent port for Chromium.
# DSN is a libpq connection string/URI; force the session read-only.
# EXTERNAL_BASE uses HTTP GET only (no DB, build, preview or browser).
set -euo pipefail

pid='' work='' reported=''
# Invoked by the EXIT trap.
# shellcheck disable=SC2329
cleanup() {
  local rc=$?
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  if [[ -z "$reported" ]]; then echo 'SUMMARY pass_count=0 fail_count=1'; fi
  return "$rc"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
py=${PYTHON_BIN:-/usr/bin/python3}
external=${EXTERNAL_BASE:-}
prod=http://127.0.0.1:8123
export PGOPTIONS='-c default_transaction_read_only=on'

port_number() {
  [[ $1 =~ ^0*([1-9][0-9]{0,4})$ ]] || return 1
  local port=${BASH_REMATCH[1]}
  (( port >= 1024 && port <= 65535 && port != 8123 )) || return 1
  printf '%s\n' "$port"
}
unoccupied() {
  local sockets
  sockets=$(ss -H -ltn "sport = :$1") || return 1
  [[ -z "$sockets" ]]
}
port=$(port_number "${PORT:-19280}") || { echo 'FAIL invalid PORT'; exit 2; }
base=${external%/}
if [[ -z "$external" ]]; then
  unoccupied "$port" || { echo "FAIL occupied port $port"; exit 2; }
  adjacent=$(( port + 1 ))
  if (( adjacent == 8123 || adjacent > 65535 )); then adjacent=$(( port - 1 )); fi
  cdp=$(port_number "${CDP_PORT:-$adjacent}") || { echo 'FAIL invalid CDP_PORT'; exit 2; }
  if [[ $cdp == "$port" ]] || ! unoccupied "$cdp"; then
    echo "FAIL occupied CDP port $cdp"
    exit 2
  fi
  dsn=${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}
  # Append/replace the startup option rather than allowing a DSN to override PGOPTIONS.
  dsn=$("$py" - "$dsn" <<'PY'
import sys
from urllib.parse import unquote, urlsplit, urlunsplit

dsn = sys.argv[1]
if dsn.startswith(('postgres://', 'postgresql://')):
    url = urlsplit(dsn)
    params = [p for p in url.query.split('&') if p and unquote(p.split('=', 1)[0]) != 'options']
    params.append('options=-c%20default_transaction_read_only%3Don')
    print(urlunsplit(url._replace(query='&'.join(params))))
else:
    print(dsn + " options='-c default_transaction_read_only=on'")
PY
  )
  scratch=${TMPDIR:-$HOME/.cache/notthott}
  mkdir -p "$scratch"
  work=$(mktemp -d "$scratch/zone-quest-check.XXXXXX")
  (cd "$root/head" && TMPDIR="$scratch" go build -o "$work/notthott" ./cmd/notthott)
  base="http://127.0.0.1:$port"
  "$work/notthott" serve --dsn "$dsn" --addr "127.0.0.1:$port" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" \
    --map-art-dir "${MAP_ART_DIR:-/home/ian/notthott-maps/zone/art}" \
    --models-dir "${MODELS_DIR:-/home/ian/notthott-artifacts/models-71542}" >"$work/server.log" 2>&1 &
  pid=$!
  ready=
  for _ in {1..120}; do
    kill -0 "$pid" 2>/dev/null || break
    if curl -fsS --max-time 1 -o /dev/null "$base/health" 2>/dev/null; then ready=yes; break; fi
    sleep .25
  done
  [[ $ready ]] || { echo 'FAIL preview not ready'; exit 1; }
fi

rc=0
"$py" -B - "$base" "$prod" "$external" "${dsn:-}" "${cdp:-}" <<'PY' || rc=$?
import json
import os
import re
import subprocess
import sys
from collections import Counter
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import HTTPRedirectHandler, build_opener

BASE, PROD, EXTERNAL, DSN, CDP = sys.argv[1:]
ZONES = {'15': 'Dustwallow Marsh', '616': 'Mount Hyjal', '3217': 'The Maul'}
ERROR = re.compile(r'scan |cannot scan|SQLSTATE|internal server error', re.I)
passed = failed = 0


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


http = build_opener(NoRedirect())


def check(ok, label):
    global passed, failed
    passed += bool(ok)
    failed += not ok
    print(f'{"PASS" if ok else "FAIL"} {label}', flush=True)


def get(path, base=BASE):
    try:
        with http.open(base + path, timeout=30) as response:
            return response.status, response.read()
    except HTTPError as exc:
        with exc:
            return exc.code, exc.read()


def html(body):
    root = BeautifulSoup(body, 'html.parser')
    for tag in root(['script', 'style', 'template', 'noscript']):
        tag.decompose()
    return root


def sql(query):
    return subprocess.check_output(['psql', '-XAtq', '-v', 'ON_ERROR_STOP=1', '-d', DSN, '-c', query],
                                   text=True, timeout=30).strip()


def roster_sql():
    # Test the original nullable expression (including JSON null, not just missing joins).
    return json.loads(sql("""
WITH quests AS (
  SELECT q.value_json #>> '{}' AS zone_id, q.entity_id AS quest_id,
         COALESCE(t.value_json #>> '{}', '') AS title,
         lv.value_json #>> '{}' AS level
  FROM public.v_field_provenance q
  LEFT JOIN public.v_field_provenance t
    ON t.kind = 'quest' AND t.entity_id = q.entity_id AND t.property = 'title'
  LEFT JOIN public.v_field_provenance lv
    ON lv.kind = 'quest' AND lv.entity_id = q.entity_id AND lv.property = 'level'
  WHERE q.kind = 'quest' AND q.property = 'zone'
), affected AS (SELECT zone_id FROM quests WHERE level IS NULL)
SELECT json_build_object(
  'affected_count', (SELECT count(DISTINCT zone_id) FROM affected),
  'affected_ids', (SELECT json_agg(DISTINCT zone_id) FROM affected),
  'rows', (SELECT json_agg(q) FROM quests q WHERE q.zone_id IN (SELECT zone_id FROM affected)
                                               OR q.zone_id IN ('15','616','3217')));
"""))


def zone(id_, expected=None):
    path = f'/zones/{id_}'
    status, body = get(path)
    root = html(body)
    text = root.get_text(' ', strip=True)
    errors = ERROR.findall(text)
    title = root.select_one('main h1')
    named = id_ not in ZONES or (title and ZONES[id_] in title.get_text(' ', strip=True))
    check(status == 200 and not errors and named, f'{path} HTTP={status} error_strings={len(errors)} name_ok={bool(named)}')
    if status != 200 or expected is None:
        return
    actual = []
    for item in root.select('section[aria-label="Quests in this zone"] > ul > li'):
        link = item.select_one('a[href^="/quests/"]')
        level = item.find('span', recursive=False)
        actual.append((link['href'] if link else '', link.get_text() if link else '',
                       level.get_text(strip=True) if level else None))
    want = []
    for row in expected:
        id, title, raw = row['quest_id'], row['title'], row['level']
        level = f'level {int(raw)}' if raw is not None and re.fullmatch(r'[+-]?[0-9]+', raw.strip()) else None
        want.append((f'/quests/{id}', '[' + (title or f'Quest {id}') + ']', level))
    nulls = sum(row['level'] is None for row in expected)
    check(bool(want) and len(actual) == len(want) and Counter(actual) == Counter(want),
          f'{path} HTML={len(actual)} SQL={len(want)} NULL_levels={nulls} names_and_levels_match={Counter(actual) == Counter(want)}')
    # The checklist is capped independently; verify displayed NULL levels there are blank.
    null_ids = {row['quest_id'] for row in expected if row['level'] is None}
    checklist = root.select('tr[data-checklist-quest]')
    cells = [tr.select('td')[2].get_text(strip=True) for tr in checklist if tr['data-checklist-quest'] in null_ids]
    check(not any(cells) and (len(checklist) < len(want) or len(cells) == nulls),
          f'{path} rendered NULL checklist cells={cells!r}; roster missing level span=None')


def api():
    for id_ in ZONES:
        path = f'/api/v1/zones/{id_}'
        status, body = get(path)
        baseline_status, baseline = get(path, PROD)
        if status != 200 or baseline_status != 200:
            check(False, f'{path} HTTP={status} prod_HTTP={baseline_status}')
            continue
        actual, expected = json.loads(body), json.loads(baseline)
        exact = actual == expected
        if isinstance(actual, dict) and isinstance(expected, dict):
            timestamps = (actual.get('exported_at'), expected.get('exported_at'))
            if not exact and all(isinstance(t, str) for t in timestamps) and timestamps[0] != timestamps[1]:
                del actual['exported_at'], expected['exported_at']
        check(isinstance(actual, dict) and bool(actual) and actual == expected,
              f'{path} HTTP=200 both; exact_JSON_equal={exact}; equal_excluding_exported_at={actual == expected}')


def browse():
    for path in ('/zones?q=elwynn', '/search', '/maps'):
        status, _ = get(path)
        check(status == 200, f'{path} HTTP={status}')
    status, body = get('/zones')
    links = list(dict.fromkeys(a['href'] for a in html(body).select('main a[href]')
                               if re.fullmatch(r'/zones/[0-9]+', a['href'])))[:30]
    check(status == 200 and len(links) == 30, f'/zones HTTP={status} sample={len(links)}')
    results = [(path, get(path)[0]) for path in links]
    bad = [row for row in results if row[1] != 200]
    check(len(results) == 30 and not bad, f'browse checked={len(results)} non_200={bad}')


def detector(url):
    skill = Path.home() / '.hermes'
    relative = 'skills/creative/impeccable/scripts/impeccable'
    default = next((p for p in (skill / relative, skill / 'profiles/bender' / relative) if p.is_file()), None)
    executable = os.getenv('IMPECCABLE_BIN') or default
    if not executable:
        raise RuntimeError('set IMPECCABLE_BIN to the Impeccable launcher')
    result = subprocess.run([executable, 'detect', '--json', '--no-advisory', '--cdp', CDP, '--target', url],
                            capture_output=True, text=True, timeout=60)
    if result.returncode not in (0, 2):
        raise RuntimeError(f'Impeccable exit {result.returncode}: {result.stderr[:300]}')
    data = json.loads(result.stdout)
    findings = data['findings'] if isinstance(data, dict) else data
    return {(f['antipattern'], f['selector']) for f in findings}


def browser_checks():
    from playwright.sync_api import sync_playwright
    # Chromium adds a socket suffix to its temp/profile paths; keep the root short.
    os.environ['TMPDIR'] = os.getenv('CHROME_TMPDIR') or os.getenv('TMPDIR') or str(Path.home() / '.cache')
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM', pw.chromium.executable_path),
                                     args=['--no-sandbox', '--remote-debugging-address=127.0.0.1', f'--remote-debugging-port={CDP}'])
        try:
            for w, h in ((1440, 900), (390, 844)):
                with browser.new_context(viewport={'width': w, 'height': h}, is_mobile=False, service_workers='block') as context:
                    context.route('**/*', lambda r: r.continue_() if r.request.method == 'GET' else r.abort())
                    page = context.new_page()
                    for id_ in ('15', '616'):
                        response = page.goto(f'{BASE}/zones/{id_}', wait_until='load')
                        data = page.evaluate('''() => {
                          const sizes = [...document.querySelectorAll('main, main *')]
                            .filter(e => !e.closest('details, option, script, style, template, noscript')
                                      && e.checkVisibility({opacityProperty:true, visibilityProperty:true})
                                      && e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().height > 0)
                            .map(e => parseFloat(getComputedStyle(e).fontSize));
                          return {min: Math.min(...sizes), below: sizes.filter(n => n < 12).length,
                                  overflow: document.documentElement.scrollWidth - innerWidth};
                        }''')
                        check(response.status == 200 and data['min'] is not None and data['below'] == 0 and data['overflow'] == 0,
                              f'/zones/{id_} {w}x{h} is_mobile=False {data}')
                    keys = []
                    for url in (f'{PROD}/zones/12', f'{BASE}/zones/15'):
                        response = page.goto(url, wait_until='load')
                        if response.status != 200:
                            raise RuntimeError(f'detector target {url}: HTTP {response.status}')
                        keys.append(detector(url))
                    new = keys[1] - keys[0]
                    check(not new, f'Impeccable {w}x{h} zone12={len(keys[0])} zone15={len(keys[1])} new={sorted(new)}')
        finally:
            browser.close()


def run():
    if EXTERNAL:
        status, body = get('/zones/15')
        if status == 500 and 'cannot scan null' in html(body).get_text(' ').lower():
            print('PRE_FIX_SIGNATURE /zones/15 status=500 cannot scan NULL')
            check(False, 'external pre-fix zone quest scan')
            return
        for id_ in ZONES:
            zone(id_)
    else:
        readonly = sql('SHOW default_transaction_read_only') == 'on'
        check(readonly, 'PostgreSQL session read-only')
        if not readonly:
            return
        result = roster_sql()
        affected = set(result['affected_ids'] or [])
        count = result['affected_count']
        check(bool(affected) and count == len(affected) and set(ZONES) <= affected,
              f'count(DISTINCT zone_id)={count} NULL_quest_levels={sum(r["level"] is None for r in result["rows"])}')
        # Check the whole discovered set, which includes any deterministic 60-zone subset.
        for id_ in sorted(set(ZONES) | affected, key=int):
            zone(id_, [r for r in result['rows'] if r['zone_id'] == id_])
    api()
    browse()
    if not EXTERNAL:
        browser_checks()


try:
    from bs4 import BeautifulSoup

    run()
except Exception as exc:
    check(False, f'verifier error: {exc}')
print(f'SUMMARY pass_count={passed} fail_count={failed}')
sys.exit(1 if failed else 0)
PY
# The harness prints its own summary, including on assertion failures.
reported=yes
exit "$rc"
