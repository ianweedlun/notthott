#!/usr/bin/env bash
# EXTERNAL_BASE uses HTTP GET only, without starting a preview or querying SQL.
# PORT defaults to 19310. CDP_PORT optionally overrides the adjacent detector port.
set -euo pipefail
fail() { printf 'FAIL %s\nSUMMARY pass_count=0 fail_count=1\n' "$1"; exit "${2:-1}"; }
valid_port() {
  [[ "$1" =~ ^[0-9]{1,5}$ ]] && (( 10#$1 >= 1024 && 10#$1 <= 65535 && 10#$1 != 8123 ))
}
free_port() {
  local listeners
  listeners=$(ss -H -tln "sport = :$1") || fail "cannot inspect port $1" 2
  [[ -z "$listeners" ]] || fail "port_already_in_use port=$1" 2
}
cd "$(dirname "${BASH_SOURCE[0]}")/.."
export EXTERNAL_BASE=${EXTERNAL_BASE:-} PYTHONDONTWRITEBYTECODE=1
if [[ -z "$EXTERNAL_BASE" ]]; then
  PORT=${PORT:-19310}
  valid_port "$PORT" || fail "refused_port port=$PORT" 2
  PORT=$((10#$PORT))
  free_port "$PORT"
  if [[ -z ${CDP_PORT:-} ]]; then
    if (( PORT % 10 == 9 || PORT == 65535 || PORT == 8122 )); then CDP_PORT=$((PORT - 1)); else CDP_PORT=$((PORT + 1)); fi
  fi
  valid_port "$CDP_PORT" || fail "refused_cdp_port port=$CDP_PORT" 2
  CDP_PORT=$((10#$CDP_PORT))
  [[ "$PORT" != "$CDP_PORT" ]] || fail 'preview and CDP ports must differ' 2
  free_port "$CDP_PORT"
  export PGOPTIONS='-c default_transaction_read_only=on'
  export DSN=${DSN:-"dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'"}
  [[ $(psql "$DSN" -XAt -v ON_ERROR_STOP=1 -c 'SHOW default_transaction_read_only') == on ]] || fail 'database is not confirmed read-only'
  export BASE_URL="http://127.0.0.1:$PORT" CDP_PORT
  export CHROME_BIN=${CHROME_BIN:-$HOME/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}
  export IMPECCABLE=${IMPECCABLE:-$HOME/.hermes/skills/creative/impeccable/scripts/impeccable}
  export NOTTHOTT_TALENT_BG_DIR=${TALENT_BG_DIR:-/home/ian/notthott-artifacts/talent-tree-bg-71542}
  # Keep the ext4 temp path short for Chrome's Unix socket.
  TMPDIR=$(mktemp -d "${XDG_CACHE_HOME:-$HOME/.cache}/qsml.XXXXXX") || fail 'mktemp failed'
  export TMPDIR
  pid=
  cleanup() {
    if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
    rm -rf -- "$TMPDIR"
  }
  trap cleanup EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  (cd head && go build -o "$TMPDIR/notthott" ./cmd/notthott) || fail 'build_preview'
  "$TMPDIR/notthott" serve --dsn "$DSN" --addr "127.0.0.1:$PORT" \
    --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMPDIR/server.log" 2>&1 &
  pid=$!
  ready=0
  for _ in {1..100}; do
    kill -0 "$pid" 2>/dev/null || break
    if curl -fsS --max-time 2 "$BASE_URL/healthz" >/dev/null 2>&1; then ready=1; break; fi
    sleep .2
  done
  [[ "$ready" = 1 ]] || fail 'preview did not become ready'
else
  export BASE_URL=${EXTERNAL_BASE%/}
fi

/usr/bin/python3 - <<'PY'
import json
import os
import re
import subprocess
import sys
from urllib.request import HTTPRedirectHandler, build_opener

BASE = os.environ['BASE_URL']
EXTERNAL = bool(os.environ['EXTERNAL_BASE'])
SAMPLES = {5: (288, 272), 65: (234, 266), 11: (963, 963), 84: (246, 247)}
STEPS = 'section[data-section="quest-steps"]'
MAP = 'a[data-step-map-link]'
NPC = re.compile(r'/npcs/[0-9]+')
ANCHOR = '#npc-locations'
LOCATION = 'section[data-section="locations"]'
passes = 0


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


http = build_opener(NoRedirect())


def require(ok, detail):
    if not ok:
        raise ValueError(detail)


def passed(detail):
    global passes
    passes += 1
    print('PASS', detail, flush=True)


def get(path):
    from bs4 import BeautifulSoup

    with http.open(BASE + path, timeout=15) as response:
        require(response.status == 200, f'{path}: HTTP {response.status}')
        raw = response.read().decode('utf-8')
    return BeautifulSoup(raw, 'html.parser'), raw


def check_sql():
    sql = """
      SELECT entity_id, property, value_json::jsonb FROM statements
      WHERE kind='quest' AND entity_id IN ('5','65','11','84')
      AND (property IN ('givers','finishers') OR (property='zone' AND entity_id IN ('11','84')));
    """
    result = subprocess.check_output(['psql', os.environ['DSN'], '-XAt', '-v', 'ON_ERROR_STOP=1', '-c', sql], text=True)
    rows = {}
    for line in result.splitlines():
        qid, prop, value = line.split('|', 2)
        rows.setdefault((int(qid), prop), []).append(json.loads(value))
    for qid, (giver, finisher) in SAMPLES.items():
        for prop, npc in [('givers', giver), ('finishers', finisher)]:
            require(rows.get((qid, prop)) == [[{'kind': 'npc', 'id': npc}]], f'SQL: unexpected {qid} {prop}')
    require(all(rows.get((qid, 'zone')) == [12] for qid in (11, 84)), 'SQL: unexpected sample zones')
    passed('SQL giver/finisher samples match; quests 11 and 84 have zone 12')


def check_html():
    names, targets = set(), set()
    count = 0
    for qid, pair in SAMPLES.items():
        doc, _ = get(f'/quests/{qid}')
        sections = doc.select(STEPS)
        require(len(sections) == 1, f'quest {qid}: expected one quest-steps section')
        section = sections[0]
        observed, expected = section.select(MAP), []
        require(not any(re.search(r'\[[^\]]*Show on map[^\]]*\]', a.get_text()) for a in section.select('a')),
                f'quest {qid}: map label inside name brackets')
        for step, npc in zip(('pickup', 'turnin'), pair):
            rows = section.select(f'li[data-step="{step}"]')
            require(len(rows) == 1, f'quest {qid}: expected one {step} row')
            links = [a for a in rows[0].select('a:not([data-step-map-link])') if NPC.fullmatch(a.get('href', ''))]
            require(f'/npcs/{npc}' in [a['href'] for a in links], f'quest {qid}: missing {step} NPC {npc}')
            for name in links:
                href = name['href']
                names.add(href)
                if qid == 5 and step == 'pickup' and href == '/npcs/288':
                    require(name.get_text() == '[Jitters]', 'quest 5: Jitters name link changed')
                if observed or not EXTERNAL:
                    link = name.find_next_sibling()
                    require(link is not None and link.name == 'a' and link.has_attr('data-step-map-link') and
                            link.get('href') == href + ANCHOR and link.get_text() == 'Show on map',
                            f'quest {qid}: missing exact map sibling for {step} {href}')
                    expected.append(link)
                    targets.add(href)
        require(list(map(id, observed)) == list(map(id, expected)), f'quest {qid}: unexpected map links')
        count += len(observed)
        passed(f'/quests/{qid} HTTP 200 maps={len(observed)} pickup={pair[0]} turnin={pair[1]}')
    for path in ('/items/25', '/objects/31'):
        doc, _ = get(path)
        require(not doc.select(ANCHOR), f'{path}: NPC ID leaked')
        require(path != '/objects/31' or len(doc.select(LOCATION)) == 1, f'{path}: shared Locations section missing')
        passed(f'{path} HTTP 200 npc-locations IDs=0')
    if EXTERNAL and count == 0:
        for path in sorted(names):
            get(path)
        npc, _ = get('/npcs/288')
        require(len(npc.select(LOCATION)) == 1 and not npc.select(ANCHOR), 'not the pre-fix NPC signature')
        print('PRE_FIX_SIGNATURE: quest map links=0 (including /quests/5); /npcs/288 has Locations but no #npc-locations')
        raise ValueError('fixed signature absent')
    require(targets == names and '/npcs/288' in targets, 'candidate has missing map targets')
    for path in sorted(targets):
        doc, _ = get(path)
        ids = doc.select(ANCHOR)
        require(len(ids) == 1 and ids[0].name == 'section' and ids[0].get('data-section') == 'locations',
                f'{path}: expected exactly one #npc-locations on the Locations section')
        passed(f'{path} HTTP 200 unique Locations anchor')
    print(f'NPC_TARGETS_HTTP_200={len(targets)}')


def findings(url, page):
    require(page.goto(url, wait_until='networkidle').status == 200, f'detector: {url} not HTTP 200')
    result = subprocess.run([os.environ['IMPECCABLE'], 'detect', '--cdp', os.environ['CDP_PORT'], '--target', url, '--json'],
                            capture_output=True, text=True, timeout=90)
    require(result.returncode in (0, 2), f'detector rc={result.returncode}: {result.stderr.strip()}')
    data = json.loads(result.stdout)
    require(isinstance(data, list), 'detector did not return a finding list')
    return {(f['antipattern'], f.get('selector') or '') for f in data}


def check_browser():
    from playwright.sync_api import sync_playwright

    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.environ['CHROME_BIN'], args=[
            '--no-sandbox', '--remote-debugging-address=127.0.0.1', f'--remote-debugging-port={os.environ["CDP_PORT"]}',
        ])
        try:
            for width, height in ((1440, 900), (390, 844)):
                viewport = dict(width=width, height=height)
                for js in (True, False):
                    page = browser.new_page(viewport=viewport, is_mobile=False, java_script_enabled=js)
                    require(page.goto(BASE + '/npcs/288').status == 200, 'NPC navigation failed')
                    target = page.locator(LOCATION + ANCHOR)
                    below = target.evaluate('(el) => el.getBoundingClientRect().top >= innerHeight')
                    require(page.goto(BASE + '/quests/5').status == 200, 'quest navigation failed')
                    page.evaluate('document.fonts.ready')
                    links = page.locator(f'{STEPS} {MAP}')
                    require(links.count() == 2, 'quest 5: expected 2 browser map links')
                    metrics = links.evaluate_all('''ls => ls.map(a => ({
                        font: parseFloat(getComputedStyle(a).fontSize),
                        gap: a.getBoundingClientRect().left - a.previousElementSibling.getBoundingClientRect().right
                    }))''')
                    overflow = page.evaluate('document.documentElement.scrollWidth - innerWidth')
                    require(overflow == 0 and all(m['font'] >= 12 and m['gap'] > 0 for m in metrics),
                            f'{viewport} sizing: overflow={overflow}, links={metrics}')
                    links.first.click()
                    page.wait_for_url(BASE + '/npcs/288' + ANCHOR)
                    require(page.locator(ANCHOR).count() == 1, 'clicked target not unique')
                    target.wait_for()
                    top, scroll = target.evaluate('(el) => [el.getBoundingClientRect().top, scrollY]')
                    require(abs(top) < height and (not below or scroll > 0), f'anchor not in view: top={top} scrollY={scroll}')
                    passed(f'Chromium {width}x{height} JS={js} belowFold={below} scrollY={scroll} top={top} overflow={overflow} links={metrics}')
                    page.close()
                page = browser.new_page(viewport=viewport, is_mobile=False)
                page.route('**/*', lambda route: route.continue_() if route.request.method == 'GET' else route.abort())
                prod = findings('http://127.0.0.1:8123/quests/5', page)
                candidate = findings(BASE + '/quests/5', page)
                require(candidate == prod, f'{width}x{height}: new={sorted(candidate-prod)} removed={sorted(prod-candidate)}')
                passed(f'Impeccable {width}x{height} prod={sorted(prod)} candidate={sorted(candidate)} new=0')
                page.close()
        finally:
            browser.close()


try:
    if not EXTERNAL:
        check_sql()
    check_html()
    if not EXTERNAL:
        check_browser()
        sys.path.insert(0, 'toolkit/scripts')
        from density_budget import measure_html
        _, html = get('/quests/5')
        print('CANDIDATE_DENSITY', json.dumps(measure_html(html), sort_keys=True))
except Exception as exc:
    print(f'FAIL {exc}\nSUMMARY pass_count={passes} fail_count=1')
    sys.exit(1)
print(f'SUMMARY pass_count={passes} fail_count=0')
PY
