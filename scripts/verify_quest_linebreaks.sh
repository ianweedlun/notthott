#!/usr/bin/env bash
# verify_quest_linebreaks.sh — Verify quest $b/$B line-break decode (#225).
#
# Prints one PASS|FAIL line per criterion:
#   C1: tests/test_quest_slice.py + tests/test_quest_guide.py pass
#   C2: /quests/610 and /quests/529 render <br> breaks with 0 literal $b/$B in
#       Details prose; /api/v1/quests/610 keeps raw $b$b verbatim; /quests/54
#       renders $n/$c personalization escapes verbatim-visible
#   C3: density_budget.py exits 0 against the temporary server
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-quest-linebreaks.XXXXXX)"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

OVERALL=0

# C1: Unit tests
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest tests/test_quest_slice.py tests/test_quest_guide.py >"$TMPDIR_WORK/c1.log" 2>&1); then
  C1_COUNT="$(grep -E '^Ran [0-9]+ tests' "$TMPDIR_WORK/c1.log" | awk '{print $2}')"
  echo "PASS C1 tests_passed=${C1_COUNT}/${C1_COUNT} all_pass"
else
  echo "FAIL C1 quest_tests_failed all_pass"
  cat "$TMPDIR_WORK/c1.log" >&2
  OVERALL=1
fi

# C2 & C3: Live HTTP check on temporary server
PORT="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
RATE_JSON='{"default":10000,"search":10000,"ask":10000}'
EXTRA_ARGS=()
[[ -f "$ORACLE_DB" ]] && EXTRA_ARGS+=(--oracle "$ORACLE_DB")
[[ -f /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite ]] && EXTRA_ARGS+=(--world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite)
[[ -f /home/ian/notthott-data/world-eglink-36695d33.sqlite ]] && EXTRA_ARGS+=(--eglink-db /home/ian/notthott-data/world-eglink-36695d33.sqlite)

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" \
  "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit.jsonl" \
  --log "$TMPDIR_WORK/access.log" >/dev/null 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 40); do
  if curl -fsS "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

if ! curl -fsS "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
  echo "FAIL C2 server_failed_to_start live_quest_decode"
  echo "FAIL C3 density_skipped exit_0"
  exit 1
fi

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" - "$PORT" <<'PY' || OVERALL=1
import json
import sys
import urllib.request

port = sys.argv[1]
base = f"http://127.0.0.1:{port}"

def fetch(path):
    with urllib.request.urlopen(base + path, timeout=10) as r:
        return r.read().decode("utf-8")

# 1. /quests/610 renders <br><br> in Completion text, no literal $b/$B in Details prose
q610_html = fetch("/quests/610")
details_610 = q610_html.split("<details><summary>Where this came from</summary>")[0]
assert "<br><br>It wasn't really his fault" in details_610, "missing <br><br> in /quests/610"
assert "$b" not in details_610 and "$B" not in details_610, "literal $b/$B in /quests/610 Details"

# 2. /api/v1/quests/610 keeps raw $b$b intact
q610_api = json.loads(fetch("/api/v1/quests/610"))
assert "$b$b" in (q610_api["fields"].get("description") or ""), "raw $b$b missing in /api/v1/quests/610"

# 3. /quests/529 decodes $b$b in Objective text
q529_html = fetch("/quests/529")
details_529 = q529_html.split("<details><summary>Where this came from</summary>")[0]
assert "<br><br>Retrieve a shipment" in details_529, "missing <br><br> in /quests/529 objective"
assert "$b" not in details_529 and "$B" not in details_529, "literal $b/$B in /quests/529 Details"

# 4. /quests/54 renders $n and $c personalization escapes verbatim-visible
q54_html = fetch("/quests/54")
details_54 = q54_html.split("<details><summary>Where this came from</summary>")[0]
assert "$n" in details_54 and "$c" in details_54, "personalization escapes missing on /quests/54"

print("PASS C2 q610_br=ok,raw_api=ok,q529_obj=ok,q54_pers=ok live_quest_decode")
PY

if PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" "$REPO_ROOT/toolkit/scripts/density_budget.py" \
  --base "http://127.0.0.1:${PORT}" \
  --budget "$REPO_ROOT/toolkit/density-budget.json" >"$TMPDIR_WORK/c3.log" 2>&1; then
  echo "PASS C3 density_budget=ok exit_0"
else
  echo "FAIL C3 density_budget_failed exit_0"
  cat "$TMPDIR_WORK/c3.log" >&2
  OVERALL=1
fi

exit "$OVERALL"
