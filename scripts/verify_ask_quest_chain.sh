#!/usr/bin/env bash
# Build a loopback preview, check Ask alias parity, and run the live PG eval.
# DSN is a PostgreSQL keyword/value connection string (default: prod F1).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19270}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
DSN_RO="$DSN options='-c default_transaction_read_only=on'"
export PGOPTIONS='-c default_transaction_read_only=on'

refuse() {
  echo "FAIL $1"
  echo 'SUMMARY pass_count=0 fail_count=1'
  exit 1
}

[[ "$PORT" =~ ^[1-9][0-9]{3,4}$ ]] && (( PORT >= 1024 && PORT <= 65535 && PORT != 8123 )) || refuse 'invalid or production port'
[[ "$DSN" != postgres://* && "$DSN" != postgresql://* ]] || refuse 'DSN must use keyword/value syntax'
listeners="$(ss -H -tln "sport = :$PORT")" || refuse 'could not inspect listening ports'
[[ -z "$listeners" ]] || refuse "port already in use: $PORT"

TMP_WORK="$(mktemp -d "${TMPDIR:-/tmp}/verify-ask-quest-chain.XXXXXX")" || refuse 'mktemp failed'
SERVER_PID=''
cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_WORK"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

(cd "$ROOT/head" && go build -o "$TMP_WORK/notthott" ./cmd/notthott) || refuse 'preview build failed'
"$TMP_WORK/notthott" serve --dsn "$DSN_RO" --addr "127.0.0.1:$PORT" \
  --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$TMP_WORK/server.log" 2>&1 &
SERVER_PID=$!
BASE_URL="http://127.0.0.1:$PORT"
READY=0
for _ in $(seq 1 150); do
  kill -0 "$SERVER_PID" 2>/dev/null || break
  if curl --fail --silent --max-time 1 --output /dev/null "$BASE_URL/ask"; then
    READY=1
    break
  fi
  sleep 0.2
done
[[ "$READY" == 1 ]] || refuse 'preview did not become ready'

python3 - "$BASE_URL" <<'PY' >"$TMP_WORK/checks.log"
from html import unescape
import json
import sys
from urllib.parse import urlencode
from urllib.request import urlopen

base = sys.argv[1]
heirloom = 'The Forgotten Heirloom'


def get(path, query):
    with urlopen(f'{base}{path}?{urlencode({"q": query})}', timeout=10) as response:
        assert response.status == 200, (query, response.status)
        return response.read().decode()


def answer(query, status='answered', intent='chain'):
    result = json.loads(get('/api/v1/ask', query))
    assert (result['status'], result['intent']) == (status, intent), (
        query, result['status'], result['intent']
    )
    return result['main']


def parity(prefix, name, bare_prefix):
    main = answer(f'{prefix} {name}')
    assert name in main and main == answer(f'{bare_prefix} {name}'), (name, main)


def html_chain():
    query = f'quest chain for {heirloom}'
    main = answer(query)
    html = unescape(get('/ask', query))
    assert main == f'Quest chain for {heirloom} (#64)', main
    assert main in html and 'not_found' not in html, 'chain answer missing in HTML'


checks = [
    ('heirloom_for', lambda: parity('quest chain for', heirloom, 'chain for')),
    ('heirloom_case', lambda: parity('Quest chain for', heirloom, 'chain for')),
    ('heirloom_of', lambda: parity('quest chain of', heirloom, 'chain of')),
    ('fargodeep', lambda: parity('quest chain for', 'The Fargodeep Mine', 'chain for')),
    ('threat_within', lambda: parity('quest chain for', 'A Threat Within', 'chain for')),
    ('frozen_numeric', lambda: answer('chain for quest 135', intent='quest.fact')),
    ('prereqs_control', lambda: answer(f'prereqs for {heirloom}', 'partial', 'quest.prereq')),
    ('html_and_json', html_chain),
]
for label, check in checks:
    try:
        check()
    except Exception as exc:
        print(f'FAIL {label}: {exc}')
    else:
        print(f'PASS {label}')
PY

EVAL_LOG="$TMP_WORK/eval.log"
if (cd "$ROOT/head" && NOTTHOTT_DSN="$DSN_RO" go test -count=1 -v \
      -run '^TestAskEvalAll302Live$' ./internal/askengine/) >"$EVAL_LOG" 2>&1 &&
    grep -q 'total=\([0-9]\+\) pass=\1 fail=0$' "$EVAL_LOG" && ! grep -q -- '--- SKIP' "$EVAL_LOG"; then
  echo 'PASS live_eval_365 (0 skips)' >>"$TMP_WORK/checks.log"
else
  echo 'FAIL live_eval_365' >>"$TMP_WORK/checks.log"
fi
cat "$EVAL_LOG" "$TMP_WORK/checks.log"
pass_count=$(grep -c '^PASS ' "$TMP_WORK/checks.log" || true)
fail_count=$(grep -c '^FAIL ' "$TMP_WORK/checks.log" || true)
echo "SUMMARY pass_count=$pass_count fail_count=$fail_count"
(( fail_count == 0 ))
