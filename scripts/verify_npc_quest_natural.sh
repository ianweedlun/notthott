#!/usr/bin/env bash
# Verify natural NPC quest routing against a loopback preview and read-only SQL.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19490}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
export PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=15000'

refuse() {
  printf 'FAIL %s\nSUMMARY pass_count=0 fail_count=1\n' "$1"
  exit 1
}
[[ "$PORT" =~ ^[1-9][0-9]{3,4}$ ]] && (( PORT >= 1024 && PORT <= 65535 && PORT != 8123 )) || refuse 'invalid or production port'
[[ "$DSN" != postgres://* && "$DSN" != postgresql://* ]] || refuse 'DSN must use keyword/value syntax'
listeners="$(ss -H -tln "sport = :$PORT")" || refuse 'could not inspect listening ports'
[[ -z "$listeners" ]] || refuse 'preview port already in use'
work="$(mktemp -d "${TMPDIR:-$HOME}/verify-npc-quest-natural.XXXXXX")" || refuse 'mktemp failed'
pid=''
cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Select eight positive NPCs (including the two named anchors and at least
# three with finishers) and two controls with neither relationship. The final
# counts check containment independently of how the sample was selected.
psql -XAt -v ON_ERROR_STOP=1 "$DSN options='$PGOPTIONS'" >"$work/oracle.json" 2>"$work/sql.log" <<'SQL' || refuse 'read-only SQL oracle failed'
WITH refs AS (
  SELECT DISTINCT ref->'id' AS npc_id, q.entity_id, q.property
  FROM public.v_field_provenance q
  CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN jsonb_typeof(q.value_json) = 'array' THEN q.value_json ELSE '[]'::jsonb END
  ) AS r(ref)
  WHERE q.kind = 'quest' AND q.property IN ('givers', 'finishers')
    AND ref->>'kind' = 'npc' AND jsonb_typeof(ref->'id') = 'number'
), counts AS (
  SELECT npc_id, count(*) FILTER (WHERE property = 'givers') AS givers,
         count(*) FILTER (WHERE property = 'finishers') AS finishers
  FROM refs GROUP BY npc_id
), names AS (
  SELECT min(CASE WHEN entity_id ~ '^[0-9]{1,10}$' THEN entity_id::bigint END) AS id,
         min(value_json #>> '{}') AS name
  FROM public.v_field_provenance
  WHERE kind = 'npc' AND property = 'name' AND entity_id ~ '^[0-9]{1,10}$'
    AND (value_json #>> '{}') ~ '^[A-Za-z][A-Za-z ]+$'
  GROUP BY lower(value_json #>> '{}') HAVING count(DISTINCT entity_id) = 1
), candidates AS (
  SELECT n.*, coalesce(c.givers, 0) AS givers, coalesce(c.finishers, 0) AS finishers
  FROM names n LEFT JOIN counts c ON c.npc_id = to_jsonb(n.id)
), sample AS (
  (SELECT id, name FROM candidates WHERE givers > 0
   ORDER BY (id IN (3047, 197)) DESC, (finishers > 0) DESC, id LIMIT 8)
  UNION ALL
  (SELECT id, name FROM candidates WHERE givers = 0 AND finishers = 0
   ORDER BY (id = 448) DESC, id LIMIT 2)
)
SELECT json_agg(row_to_json(result) ORDER BY result.id) FROM (
  SELECT s.id, s.name,
    (SELECT count(DISTINCT entity_id) FROM public.v_field_provenance
     WHERE kind = 'quest' AND property = 'givers'
       AND value_json @> jsonb_build_array(jsonb_build_object('id', s.id, 'kind', 'npc'))) AS givers,
    (SELECT count(DISTINCT entity_id) FROM public.v_field_provenance
     WHERE kind = 'quest' AND property = 'finishers'
       AND value_json @> jsonb_build_array(jsonb_build_object('id', s.id, 'kind', 'npc'))) AS finishers
  FROM sample s
) result;
SQL

(cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott) || refuse 'preview build failed'
"$work/notthott" serve --dsn "$DSN options='$PGOPTIONS'" --addr "127.0.0.1:$PORT" \
  --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$work/server.log" 2>&1 &
pid=$!
url="http://127.0.0.1:$PORT"
ready=0
for _ in $(seq 1 150); do
  kill -0 "$pid" 2>/dev/null || break
  if curl --fail --silent --max-time 1 --output /dev/null "$url/ask"; then
    ready=1
    break
  fi
  sleep 0.2
done
[[ "$ready" == 1 ]] || refuse 'preview did not become ready'
(cd "$ROOT/head" && go test -count=1 -run '^TestNPCQuestNatural' -v ./internal/askengine) || refuse 'Go routing or frozen collision tests failed'

python3 - "$url" "$work/oracle.json" "$ROOT/toolkit/validation" <<'PY'
import csv
import json
from pathlib import Path
import re
import sys
from urllib.parse import urlencode
from urllib.request import urlopen

base, oracle, validation = sys.argv[1:]
passed = failed = 0
intent = 'npc.quests_given'


def check(label, fn, *args):
    global passed, failed
    try:
        fn(*args)
    except (AssertionError, KeyError, ValueError, OSError) as exc:
        failed += 1
        print(f'FAIL {label}: {exc}')
    else:
        passed += 1
        print(f'PASS {label}')


def require(condition, detail):
    if not condition:
        raise AssertionError(detail)


def get(path):
    with urlopen(base + path, timeout=15) as response:
        require(response.status == 200, response.status)
        return response.read().decode()


def ask(query, status='answered', expected_intent=intent, reason=None):
    result = json.loads(get('/api/v1/ask?' + urlencode({'q': query})))
    actual = (result['status'], result['intent'])
    require(actual == (status, expected_intent), (query, actual, status, expected_intent))
    if reason is not None:
        require(result.get('reason') == reason, (query, result.get('reason'), reason))
    return result['main']


def accuracy(query, npc, mode):
    name, given, finished = (npc[k] for k in ('name', 'givers', 'finishers'))
    main = ask(query, 'answered' if given else 'partial', reason=None if given else 'npc_quests_none_recorded')
    require(main and 'No match in build' not in main, (query, main))
    if mode == 'given' and not given:
        return None
    pattern = (rf'{re.escape(name)} gives (\d+) (quest|quests)' if mode == 'given'
               else rf'{re.escape(name)}: (\d+) (quest turn-in|quest turn-ins)')
    match = re.fullmatch(pattern, main, re.IGNORECASE)
    expected = given if mode == 'given' else finished
    require(match and int(match[1]) == expected, (query, main, expected))
    require(match[2].endswith('s') == (expected != 1), (query, 'singular/plural', main))
    return int(match[1])


def html_accuracy(npc):
    page = get(f"/npcs/{npc['id']}")
    for group, key, noun, role in [('given', 'givers', 'quests given', 'giver'),
                                  ('finished', 'finishers', 'turn-in quests', 'finisher')]:
        section = re.search(rf'<div\b[^>]*data-npc-quests-group="{group}"[^>]*>(.*?)</div>', page, re.S)
        require(section, (npc['id'], group, 'missing HTML group'))
        total = npc[key]
        if total:
            match = re.search(rf'Showing (\d+) of (\d+) {noun}', section[1])
            links = set(re.findall(r'href="/quests/(\d+)"', section[1]))
            require(match and int(match[2]) == total and 0 < int(match[1]) == len(links) <= total,
                    (npc['id'], group, 'HTML count or links', total))
        else:
            require(f'No quests record this NPC as a quest {role}.' in section[1], (npc['id'], group, 'zero copy'))


npcs = json.loads(Path(oracle).read_text()) or []
positive = [npc for npc in npcs if npc['givers'] > 0]
negative = [npc for npc in npcs if npc['givers'] == npc['finishers'] == 0]


def sample_coverage():
    require(len(npcs) == len({npc['id'] for npc in npcs}) == 10, 'expected ten distinct SQL NPCs')
    require(len(positive) == 8 and len(negative) == 2, 'expected eight positive and two zero NPCs')
    require(sum(npc['finishers'] > 0 for npc in positive) >= 3, 'expected three turn-in-positive NPCs')
    require({197, 3047} <= {npc['id'] for npc in positive}, 'missing named anchors')


check('SQL sample coverage', sample_coverage)
forms = [
    ('what quests does {} start?', 'given'), ('what quest does {} starts!', 'given'),
    ('what quest does {} offer?', 'given'), ('what quests does {} offers.', 'given'),
    ('quests by {}', 'given'), ('quests {} gives', 'given'), ('quests {} offers', 'given'),
    ('what quests end at {}', 'finished'), ('what quest ends at {}?', 'finished'),
    ('quests to turn in to {}', 'finished'), ('quest turn in {}', 'finished'), ('quests {} ends', 'finished'),
]
for npc in npcs:
    name = npc['name']
    for form, mode in forms if npc['givers'] else (forms[0], forms[7]):
        query = form.format(name)
        check(query, accuracy, query, npc, mode)
    check(f"HTML/SQL parity NPC {npc['id']}", html_accuracy, npc)
    print(f"SQL_ORACLE id={npc['id']} givers={npc['givers']} finishers={npc['finishers']}")

archmage = next((npc for npc in positive if npc['id'] == 3047), None)
if archmage:
    check('Archmage has exactly one giver quest', require, archmage['givers'] == 1, archmage['givers'])
    for query in ('quests from Archmage Shymm', 'what quests does Archmage Shymm give'):
        check(query, accuracy, query, archmage, 'given')
for query in ('what quests does Qqzznonexistentqwerty start', 'what quests end at Qqzznonexistentqwerty'):
    check(query, ask, query, 'not_found', intent, 'npc_not_found')

# Live API check for a spread of stateless legacy expectations; the Go
# collision test above checked every existing CSV row, including session rows.
frozen = []
for path in sorted(Path(validation).glob('ask-eval-*.csv')):
    if path.name == 'ask-eval-18-npc-quests.csv':
        continue
    with path.open(newline='') as handle:
        frozen.extend(row for row in csv.DictReader(handle)
                      if row['query'] and row['intent'] and row['expected_status']
                      and not row.get('setup') and row.get('chain') != '1' and row.get('reset') != '1')
check('frozen sample has at least 40 stateless rows', require, len(frozen) >= 40, len(frozen))
if len(frozen) >= 40:
    for i in range(40):
        row = frozen[i * len(frozen) // 40]
        check('frozen: ' + row['query'], ask, row['query'], row['expected_status'], row['intent'])

print(f'SUMMARY pass_count={passed} fail_count={failed}')
sys.exit(bool(failed))
PY
