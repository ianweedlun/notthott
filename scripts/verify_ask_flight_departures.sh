#!/usr/bin/env bash
# Self-start a loopback preview. DSN is a PostgreSQL keyword/value string.
# BASE is the frozen pre-change git revision (default: the implementation base).
# BUDGET_FILE is the unmodified deployed Method M budget manifest.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19380}"
BASE="${BASE:-04beb30e56c5bdb1de8b776eb5312ac8faa0f63b27c2a6db12438dff969cd31e}"
BUDGET_FILE="${BUDGET_FILE:-/home/ian/notthott-serve/deploy/toolkit/density-budget.json}"
DSN="${DSN:-${NOTTHOTT_DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}}"
export PGOPTIONS='-c default_transaction_read_only=on'

refuse() {
  printf 'FAIL %s\nSUMMARY pass_count=0 fail_count=1\n' "$1"
  exit 1
}
[[ "$PORT" =~ ^[1-9][0-9]{3,4}$ ]] && (( PORT >= 1024 && PORT <= 65535 && PORT != 8123 )) || refuse 'invalid or production port'
[[ "$DSN" != *://* ]] || refuse 'DSN must use keyword/value syntax'
listeners="$(ss -H -tln "sport = :$PORT")" || refuse 'could not inspect listening ports'
[[ -z "$listeners" ]] || refuse "port already in use: $PORT"
DSN_RO="$DSN options='-c default_transaction_read_only=on'"
TMP_WORK="$(mktemp -d)" || refuse 'mktemp failed'
pid=''
cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
(cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott) || refuse 'preview build failed'
"$TMP_WORK/notthott" serve --dsn "$DSN_RO" --addr "127.0.0.1:$PORT" \
  --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
pid=$!
url="http://127.0.0.1:$PORT"
ready=0
for _ in $(seq 1 150); do
  kill -0 "$pid" 2>/dev/null || break
  if curl --fail --silent --max-time 1 --output /dev/null "$url/healthz"; then
    ready=1
    break
  fi
  sleep 0.2
done
[[ "$ready" == 1 ]] || refuse 'preview did not become ready'

cd "$ROOT"
DSN_RO="$DSN_RO" PYTHONDONTWRITEBYTECODE=1 python3 - "$url" "$BASE" "$BUDGET_FILE" "$ROOT/toolkit/scripts" <<'PY'
import csv
from html import unescape
from html.parser import HTMLParser
import io
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from urllib.parse import urlencode, urlsplit
from urllib.request import urlopen

url, base, budget_file, toolkit_scripts = sys.argv[1:]
sys.path.insert(0, toolkit_scripts)
import density_budget

prod = 'http://127.0.0.1:8123'
intent = 'flight.departures'
fixture = 'toolkit/validation/ask-eval-16-flight-departures.csv'
matcher = re.compile(r'^(?:where can (?:i|we) fly from|flights from|flight paths from)\s+(.+?)\??$', re.I)
pass_count = fail_count = 0


def check(label, probe, *args):
    global pass_count, fail_count
    try:
        print(f'PASS {label}: {probe(*args)}')
        pass_count += 1
    except Exception as exc:
        print(f'FAIL {label}: {type(exc).__name__}: {exc}')
        fail_count += 1


def git(*args):
    return subprocess.check_output(['git', *args], text=True)


def csv_collision():
    files = git('ls-tree', '-r', '--name-only', base, '--', 'toolkit/validation').splitlines()
    files = [p for p in files if re.fullmatch(r'toolkit/validation/ask-eval-.*\.csv', p)]
    assert files and fixture not in files, (base, files)
    queries = []
    for path in files:
        queries.extend(row['query'] for row in csv.DictReader(io.StringIO(git('show', f'{base}:{path}'))))
    collisions = [q for q in queries if matcher.fullmatch(q.strip())]
    assert queries and not collisions, collisions
    return f'{len(files)} BASE CSVs, {len(queries)} rows, {len(collisions)} collisions'


def get(path, query=None, server=url):
    suffix = '' if query is None else '?' + urlencode({'q': query})
    with urlopen(server + path + suffix, timeout=30) as resp:
        assert resp.status == 200 and resp.geturl() == server + path + suffix, (path, resp.status, resp.geturl())
        return resp.read().decode()


def sql(statement, **variables):
    cmd = ['psql', os.environ['DSN_RO'], '-XAt', '-v', 'ON_ERROR_STOP=1']
    for key, value in variables.items():
        cmd += ['-v', f'{key}={value}']
    return subprocess.run(cmd, input=statement, text=True, check=True, stdout=subprocess.PIPE, timeout=30).stdout.strip()


class NodeLinks(HTMLParser):
    def __init__(self, html):
        super().__init__()
        self.links = []
        self.active = None
        self.feed(html)

    def handle_starttag(self, tag, attrs):
        href = dict(attrs).get('href', '')
        if tag == 'a' and href.startswith('/travel/nodes/'):
            self.active = [href, '']

    def handle_data(self, text):
        if self.active is not None:
            self.active[1] += text

    def handle_endtag(self, tag):
        if tag == 'a' and self.active is not None:
            self.links.append(self.active)
            self.active = None


def check_links(html):
    links = NodeLinks(html).links
    for href, text in links:
        assert re.fullmatch(r'/travel/nodes/\d+', href) and re.fullmatch(r'\[.+\]', text.strip()), (href, text)
        get(href)
    return len(links)


def departures(query):
    place = matcher.fullmatch(query)[1]
    j = json.loads(get('/api/v1/ask', query))
    assert (j['intent'], j['status']) == (intent, 'answered'), (j['intent'], j['status'], j['main'])
    # Contract: "N outgoing routes from Name (flight point ID): Name; Name."
    summary = re.fullmatch(r'(\d+) outgoing routes from (.+?) \(flight point (\d+)\): (.+)\.', j['main'])
    assert summary, j['main']
    count, name, node = summary.groups()[:3]
    assert f'taxi_node · {node}' in j['trace'], j['trace']

    # These probes are unambiguous exact short names. Resolve independently of
    # the candidate output so reporting the wrong origin cannot pass parity.
    origin = sql("""
SELECT json_build_array(entity_id, value_json #>> '{}')
FROM public.v_field_provenance
WHERE kind = 'taxi_node' AND property = 'node_name'
  AND lower(split_part(value_json #>> '{}', ',', 1)) = lower(:'place');
""", place=place)
    assert json.loads(origin) == [node, name], (origin, node, name)
    expected = json.loads(sql("""
SELECT json_build_object('count', count(*), 'rows', json_agg(json_build_object(
  'path_id', f.entity_id::bigint, 'destination_id', (t.value_json #>> '{}')::bigint,
  'destination', n.value_json #>> '{}', 'cost_copper', (c.value_json #>> '{}')::bigint
) ORDER BY f.entity_id::bigint))
FROM public.v_field_provenance f
LEFT JOIN public.v_field_provenance t ON t.kind = 'taxi_path' AND t.entity_id = f.entity_id AND t.property = 'to_node'
LEFT JOIN public.v_field_provenance n ON n.kind = 'taxi_node' AND n.entity_id = t.value_json #>> '{}' AND n.property = 'node_name'
LEFT JOIN public.v_field_provenance c ON c.kind = 'taxi_path' AND c.entity_id = f.entity_id AND c.property = 'cost'
WHERE f.kind = 'taxi_path' AND f.property = 'from_node' AND f.value_json #>> '{}' = :'node';
""", node=node))
    assert int(count) == expected['count'] and j['view'] is None, (count, expected['count'], j['view'])
    names = [r['destination'] or 'Destination not recorded' for r in expected['rows']]
    assert len(set(names) - {'Destination not recorded'}) >= 3, names
    assert summary[4] == '; '.join(sorted(names)), j['main']
    raw_html = get('/ask', query)
    assert 'data-ask-intent="flight.departures"' in raw_html and j['main'] in unescape(raw_html), query
    assert 'Where this came from' in raw_html and 'layers: client' in raw_html and j['layers'], query
    links = check_links(raw_html)
    travel = get('/travel/nodes/' + node)
    assert f'data-outgoing-count="{count}"' in travel, (node, count)
    return f'SQL/trace node={node}, SQL/JSON/travel count={count}, JSON/HTML names={len(set(names))}, links={links}'


def control(query, want):
    for server in (prod, url):
        j = json.loads(get('/api/v1/ask', query, server))
        assert (j['intent'], j['status']) == want, (server, j['intent'], j['status'])
    return '/'.join(want) + ' matches prod'


def missing():
    query = 'flights from ZxqwertyNoPlace999'
    j = json.loads(get('/api/v1/ask', query))
    assert (j['intent'], j['status'], j['reason']) == (intent, 'not_found', 'route_place_not_found'), j
    assert j['main'] == 'No matching flight point is recorded.' and not j['view'] and not j['suggestions'], j
    assert j['main'] in unescape(get('/ask', query)), j['main']
    return j['main']


def ambiguous():
    query = 'flights from Transport'
    j = json.loads(get('/api/v1/ask', query))
    assert (j['intent'], j['status'], j['reason']) == (intent, 'ambiguous', 'route_place_ambiguous'), j
    html = get('/ask', query)
    assert len(j['candidates']) > 1 and not j['view'], j
    assert check_links(html) == len(j['candidates'])
    assert '/taxi/' not in html, 'legacy taxi href on a candidate'
    return f"{len(j['candidates'])} candidates; no guessed departures"


def deployed_ask_density():
    entries = [e for e in density_budget.load_budget(budget_file) if urlsplit(e['route']).path == '/ask']
    expected = {
        '/ask?' + urlencode({'q': 'what is the item level of Worn Shortsword?'}),
        '/ask?' + urlencode({'q': 'what level should I be for Uldaman?'}),
    }
    assert expected <= {e['route'] for e in entries}, 'missing deployed Ask fixtures'
    result = density_budget.evaluate(url, entries)
    density_budget.print_table(result)
    assert not result['breaches'], result['breaches']
    return f"{len(result['rows'])} deployed Ask fixtures; breaches=0"


def departure_density(query, status, ceiling):
    html = get('/ask', query)
    assert re.search(fr'<[^>]+(?=[^>]*data-ask-intent="{intent}")(?=[^>]*data-ask-status="{status}")[^>]*>', html), query
    counts = density_budget.measure_html(html)
    breaches = density_budget.check_counts({'route': query, 'max_reading': ceiling}, counts)
    assert not breaches, breaches
    return f"Method M Reading={counts['reading']}/{ceiling}; breaches=0"


check('frozen CSV collision audit', csv_collision)
with Path(fixture).open(newline='') as f:
    queries = [r['query'] for r in csv.DictReader(f)]
for query in dict.fromkeys(queries + ['flights from Stormwind', 'where can I fly from Stormwind',
                                       'flight paths from Ironforge', 'flights from Thunder Bluff']):
    check(query, departures, query)
for query, want in [
    ('how do I get from Stormwind to Ironforge', ('route_flight', 'answered')),
    ('how much is the flight from Stormwind to Ironforge', ('route_flight', 'answered')),
    ('where is Stormwind', ('map_locate', 'ambiguous')),
    ('prereqs for The Forgotten Heirloom', ('quest.prereq', 'partial')),
    ('chain for quest 135', ('quest.fact', 'answered')),
]:
    check(query, control, query, want)
check('missing flight point', missing)
check('ambiguous flight point', ambiguous)
check('density: deployed Ask fixtures', deployed_ask_density)
for query, status, ceiling in [
    ('flights from Stormwind', 'answered', 165),
    ('flights from Orgrimmar', 'answered', 165),
    ('flights from Ironforge', 'answered', 180),
    ('flights from Thunder Bluff', 'answered', 180),
    ('flights from Transport', 'ambiguous', 175),
    ('flights from ZxqwertyNoPlace999', 'not_found', 145),
]:
    check('density: ' + query, departure_density, query, status, ceiling)
print(f'SUMMARY pass_count={pass_count} fail_count={fail_count}')
sys.exit(bool(fail_count))
PY
