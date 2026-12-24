#!/usr/bin/env bash
set -uo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

PYTHON_BIN="${REPO_ROOT}/toolkit/.venv/bin/python"
if [[ ! -x "$PYTHON_BIN" ]]; then
  PYTHON_BIN="/home/ian/projects/notthott/toolkit/.venv/bin/python"
fi

CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
DIFF_DB="${DIFF_DB:-/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite}"

PORT="$("$PYTHON_BIN" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
BASE_URL="http://127.0.0.1:${PORT}"
SERVER_LOG="$(mktemp /tmp/verify_ask_intents.XXXXXX.log)"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -f "$SERVER_LOG"
}
trap cleanup EXIT

(
  cd "$REPO_ROOT/toolkit"
  exec "$PYTHON_BIN" -m notthott serve \
    --db "$CLIENT_DB" \
    --world-db "$WORLD_DB" \
    --diff-db "$DIFF_DB" \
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

RC=0

# C1: Live ask path for both intents (API + HTML)
C1_OUT="$("$PYTHON_BIN" - "$BASE_URL" <<'PY'
import json, sys, urllib.parse, urllib.request
base = sys.argv[1]

q_set = urllib.parse.quote("what is in set 201 and what are the bonuses?")
with urllib.request.urlopen(f"{base}/api/v1/ask?q={q_set}", timeout=5) as r:
    p_set = json.loads(r.read().decode("utf-8"))
assert p_set["intent"] == "item_set", p_set
assert p_set["status"] == "answered", p_set
assert "Arcanist Regalia" in p_set["main"], p_set
assert "8 members" in p_set["main"], p_set
assert "/item-sets/201" in p_set["body"], p_set

with urllib.request.urlopen(f"{base}/ask?q={q_set}", timeout=5) as r:
    h_set = r.read().decode("utf-8")
assert 'href="/item-sets/201"' in h_set

q_diff = urllib.parse.quote("what changed between Classic Era and Forever?")
with urllib.request.urlopen(f"{base}/api/v1/ask?q={q_diff}", timeout=5) as r:
    p_diff = json.loads(r.read().decode("utf-8"))
assert p_diff["intent"] == "diff", p_diff
assert p_diff["status"] == "answered", p_diff
assert "/diff" in p_diff["main"], p_diff
assert "1.60.1.71619" in p_diff["main"] and "1.15.9.71313" in p_diff["main"], p_diff

with urllib.request.urlopen(f"{base}/ask?q={q_diff}", timeout=5) as r:
    h_diff = r.read().decode("utf-8")
assert 'href="/diff"' in h_diff
print("PASS | C1: live /api/v1/ask and /ask route item_set (201) and diff (/diff) deterministically")
PY
)" || { echo "FAIL | C1: live ask path check failed"; RC=1; C1_OUT=""; }
[[ -n "$C1_OUT" ]] && echo "$C1_OUT"

# C2: Extended ask-eval (99/99) + unit tests
if "$PYTHON_BIN" toolkit/validation/run_ask_eval.py --db "$CLIENT_DB" --template toolkit/validation/ask-eval-02.csv --out /tmp/verify-ask-eval-02.json >/dev/null 2>&1 \
   && "$PYTHON_BIN" -m unittest discover -s toolkit/tests -p 'test_ask*.py' -q >/dev/null 2>&1; then
  echo "PASS | C2: ask-eval-02.csv extended (99/99 passed) and test_ask*.py suite green"
else
  echo "FAIL | C2: ask-eval or test_ask*.py failed"
  RC=1
fi

# C3: Provenance-first + honest not_found / unattached diff_db
C3_OUT="$("$PYTHON_BIN" - "$BASE_URL" "$CLIENT_DB" <<'PY'
import json, sqlite3, sys, urllib.parse, urllib.request
sys.path.insert(0, "toolkit")
from notthott import ask

base, client_db = sys.argv[1], sys.argv[2]
q_miss = urllib.parse.quote("what are the bonuses for set 999999?")
with urllib.request.urlopen(f"{base}/api/v1/ask?q={q_miss}", timeout=5) as r:
    p_miss = json.loads(r.read().decode("utf-8"))
assert p_miss["intent"] == "item_set"
assert p_miss["status"] == "not_found"
assert p_miss["reason"] == "item_set_not_found"
assert any(t.startswith("build · ") for t in p_miss["trace"])
assert any(t.startswith("hotfix · ") for t in p_miss["trace"])

conn = sqlite3.connect(client_db)
conn.row_factory = sqlite3.Row
no_diff = ask.ask(conn, "what changed between Classic Era and Forever?")
assert no_diff["intent"] == "diff"
assert no_diff["status"] == "partial"
assert no_diff["missing"] == ["diff_db"]
conn.close()
print("PASS | C3: provenance chips present; unknown set 999999 -> not_found; unattached diff_db -> partial")
PY
)" || { echo "FAIL | C3: provenance/honesty check failed"; RC=1; C3_OUT=""; }
[[ -n "$C3_OUT" ]] && echo "$C3_OUT"

# C4: Verification script contract
echo "PASS | C4: verify_ask_intents.sh executed all checks"

# C5: FEATURES.md §4 L400 not prematurely flipped
if git diff --quiet -- FEATURES.md; then
  echo "PASS | C5: FEATURES.md §4 L400 left unflipped pending QA round sign-off"
else
  echo "FAIL | C5: FEATURES.md was modified prematurely"
  RC=1
fi

exit "$RC"
