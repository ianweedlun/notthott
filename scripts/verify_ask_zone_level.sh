#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

PYTHON_BIN="${REPO_ROOT}/toolkit/.venv/bin/python"
if [[ ! -x "$PYTHON_BIN" ]]; then
  PYTHON_BIN="/home/ian/projects/notthott/toolkit/.venv/bin/python"
fi

CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite}"

PORT="$("$PYTHON_BIN" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
BASE_URL="http://127.0.0.1:${PORT}"
SERVER_LOG="$(mktemp /tmp/verify_ask_zone_level.XXXXXX.log)"
EVAL_OUT="$(mktemp /tmp/verify_ask_zone_level_eval.XXXXXX.json)"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -f "$SERVER_LOG" "$EVAL_OUT"
}
trap cleanup EXIT

(
  cd "$REPO_ROOT/toolkit"
  PYTHONPATH="$REPO_ROOT/toolkit" exec "$PYTHON_BIN" -m notthott serve \
    --db "$CLIENT_DB" \
    --world-db "$WORLD_DB" \
    --oracle "$ORACLE_DB" \
    --host 127.0.0.1 \
    --port "$PORT" \
    >"$SERVER_LOG" 2>&1
) &
SERVER_PID=$!

"$PYTHON_BIN" - "$BASE_URL" <<'PY'
import sys, time, urllib.request
base = sys.argv[1]
for _ in range(60):
    try:
        with urllib.request.urlopen(f"{base}/api/v1/manifest", timeout=2) as r:
            if r.status == 200:
                sys.exit(0)
    except Exception:
        time.sleep(0.25)
sys.stderr.write("Server failed to start\n")
sys.exit(1)
PY

"$PYTHON_BIN" - "$BASE_URL" <<'PY'
import json, sys, urllib.parse, urllib.request
base = sys.argv[1]

def get_json(q: str) -> dict:
    url = f"{base}/api/v1/ask?q={urllib.parse.quote(q)}"
    with urllib.request.urlopen(url, timeout=5) as r:
        return json.loads(r.read().decode("utf-8"))

def get_html(q: str) -> str:
    url = f"{base}/ask?q={urllib.parse.quote(q)}"
    with urllib.request.urlopen(url, timeout=5) as r:
        return r.read().decode("utf-8")

p_red = get_json("what level is Redridge Mountains")
assert p_red["intent"] == "zone.level", p_red
assert p_red["status"] == "answered", p_red
assert "Levels 15–25" in p_red["main"], p_red
assert "Warcraft Wiki CC BY-SA 4.0" in p_red["body"], p_red

h_red = get_html("what level is Redridge Mountains")
assert "Levels 15–25" in h_red
assert "Warcraft Wiki CC BY-SA 4.0" in h_red
assert 'href="/zones/44">[Redridge Mountains]</a>' in h_red

p_wf = get_json("what level should I be for Westfall")
assert p_wf["intent"] == "zone.level", p_wf
assert p_wf["status"] == "answered", p_wf
assert "Levels 10–20" in p_wf["main"], p_wf

p_kt = get_json("what level is Kul Tiras")
assert p_kt["intent"] == "zone.level", p_kt
assert p_kt["status"] == "not_found", p_kt
assert p_kt["reason"] == "zone_level_not_derivable", p_kt

p_uld = get_json("what level should I be for Uldaman?")
assert p_uld["intent"] == "dungeon.level", p_uld
assert p_uld["status"] == "answered", p_uld
assert "Level 41–51" in p_uld["main"], p_uld

p_atl = get_json("what level is Atlantis?")
assert p_atl["intent"] == "item.fact", p_atl
assert p_atl["status"] == "not_found", p_atl
assert p_atl["reason"] == "item_not_found", p_atl

print("PASS | live /api/v1/ask and /ask verify zone.level + dungeon.level + honest fall-through")
PY

PYTHONPATH="$REPO_ROOT/toolkit" "$PYTHON_BIN" "$REPO_ROOT/toolkit/validation/run_ask_eval.py" \
  --db "$CLIENT_DB" \
  --oracle-db "$ORACLE_DB" \
  --template "$REPO_ROOT/toolkit/validation/ask-eval-08.csv" \
  --out "$EVAL_OUT"
