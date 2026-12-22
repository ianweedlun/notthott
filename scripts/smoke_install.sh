#!/usr/bin/env bash
# Clean-env packaging smoke: install the toolkit, run the console script and
# serve, then exercise the real API and the forbidden-route 404s.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TOOLKIT="$ROOT/toolkit"
VENV="${1:-${TMPDIR:-/tmp}/notthott-smoke-venv}"
DB="$(mktemp -t notthott-smoke-XXXX.sqlite)"
AUDIT="$(mktemp -t notthott-smoke-XXXX.jsonl)"
LOG="$(mktemp -t notthott-smoke-XXXX.log)"
FTS="$(mktemp -t notthott-fts-XXXX.sqlite)"
PORT="${NOTTHOTT_SMOKE_PORT:-8765}"
PID=""

cleanup() {
  if [[ -n "$PID" ]]; then kill "$PID" 2>/dev/null || true; wait "$PID" 2>/dev/null || true; fi
  rm -f "$DB" "$AUDIT" "$LOG" "$FTS" "$FTS.tmp"
}
trap cleanup EXIT

if python3 -m venv "$VENV" >/dev/null 2>&1; then
  PY="$VENV/bin/python"
  "$VENV/bin/pip" install -q "$TOOLKIT"
elif command -v uv >/dev/null 2>&1; then
  uv venv "$VENV" --python /usr/bin/python3 >/dev/null
  uv pip install --python "$VENV/bin/python" -q -e "$TOOLKIT"
  PY="$VENV/bin/python"
else
  echo "smoke: need python3 -m venv or uv" >&2
  exit 1
fi

"$VENV/bin/notthott" --help >/dev/null
"$VENV/bin/notthott" serve --help | grep -q -- "--db"
"$VENV/bin/notthott" serve --help | grep -q -- "--log"
"$VENV/bin/notthott" serve --help | grep -q -- "--secondary-db"
"$VENV/bin/notthott" serve --help | grep -q -- "--fts-db"

PYTHONPATH="$TOOLKIT:$TOOLKIT/tests" "$PY" -c "from test_notthott import make_db; make_db('$DB')"

"$VENV/bin/notthott" manifest --db "$DB" > "$LOG"
"$VENV/bin/notthott" item --db "$DB" 25 >> "$LOG"
"$VENV/bin/notthott" spell --db "$DB" 1 >> "$LOG"
grep -q 'Worn Shortsword' "$LOG"
grep -q 'Word of Recall (OLD)' "$LOG"

"$VENV/bin/notthott" search-index --db "$DB" --out "$FTS" >> "$LOG"
grep -q '"items"' "$LOG"
grep -q '"spells"' "$LOG"

"$VENV/bin/notthott" serve --db "$DB" --host 127.0.0.1 --port "$PORT" --audit "$AUDIT" --log "$LOG" --fts-db "$FTS" >> "$LOG" 2>&1 &
PID=$!

for _ in $(seq 1 100); do
  if curl -fsS "http://127.0.0.1:$PORT/api/v1/manifest" >/dev/null 2>&1; then break; fi
  sleep 0.1
done

curl -fsS "http://127.0.0.1:$PORT/api/v1/items/25" | grep -q 'Worn Shortsword'
curl -fsS "http://127.0.0.1:$PORT/api/v1/spells/1" | grep -q 'Word of Recall (OLD)'
curl -fsS "http://127.0.0.1:$PORT/api/v1/search?q=Worn" | grep -q '"count"'
curl -fsS "http://127.0.0.1:$PORT/api/v1/search?q=Worn" | grep -q 'Worn Shortsword'

status=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/api/v1/export")
test "$status" = "404"
status=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/api/v1/assets/icon.png")
test "$status" = "404"
status=$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/api/v1/search?q=Worn&limit=21")
test "$status" = "400"

echo "packaging smoke ok: console script, serve, manifest, item/spell, search cap, 404s"
