#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-ask-wave2.XXXXXX)"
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

# C1: Live HTTP /api/v1/ask + /ask SSR checks for named_rank + item.sources
PORT="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
RATE_JSON='{"default":10000,"search":10000,"ask":10000}'
EXTRA_ARGS=()
[[ -f "$WORLD_DB" ]] && EXTRA_ARGS+=(--world "$WORLD_DB")
[[ -f "$ORACLE_DB" ]] && EXTRA_ARGS+=(--oracle "$ORACLE_DB")

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit.jsonl" \
  --log "$TMPDIR_WORK/access.log" >/dev/null 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 60); do
  if curl -sf "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

"$VENV_PY" - "$PORT" <<'PY' || OVERALL=1
import json, sys, urllib.parse, urllib.request

port = int(sys.argv[1])
def get_json(path: str) -> dict:
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=15) as r:
        return json.loads(r.read().decode("utf-8"))

def get_text(path: str) -> str:
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=15) as r:
        return r.read().decode("utf-8")

r2 = get_json("/api/v1/ask?q=" + urllib.parse.quote("Frostbolt R2"))
ds2 = get_json("/api/v1/ask?q=" + urllib.parse.quote("divine shield rank 2"))
hs3 = get_json("/api/v1/ask?q=" + urllib.parse.quote("What does Holy Strike rank 3 do?"))
miss = get_json("/api/v1/ask?q=" + urllib.parse.quote("What does Frostbolt rank 99 do?"))
d14047 = get_json("/api/v1/ask?q=" + urllib.parse.quote("where does item 14047 drop?"))
d19019 = get_json("/api/v1/ask?q=" + urllib.parse.quote("where does item 19019 drop?"))
ssr = get_text("/ask?q=" + urllib.parse.quote("where does item 14047 drop?"))

c14047 = (d14047.get("view") or {}).get("counts") or {}
ok = (
    r2.get("status") == "answered"
    and r2.get("intent") == "spell.fact"
    and "spell · 205" in (r2.get("trace") or [])
    and ds2.get("status") == "answered"
    and "spell · 1020" in (ds2.get("trace") or [])
    and hs3.get("status") == "answered"
    and "spell · 1866" in (hs3.get("trace") or [])
    and miss.get("status") == "not_found"
    and miss.get("reason") == "spell_not_found"
    and d14047.get("intent") == "item.sources"
    and d14047.get("status") == "partial"
    and c14047.get("designed") == 750
    and c14047.get("recorded_rows") == 69
    and d19019.get("intent") == "item.sources"
    and d19019.get("status") == "partial"
    and d19019.get("reason") == "drop_sources_not_recorded"
    and "not a claim" in (d19019.get("body") or "").lower()
    and "world:polestar" in " ".join(d14047.get("trace") or [])
    and "world:eglink" in " ".join(d14047.get("trace") or [])
    and "/items/14047#sources" in ssr
)
print(
    f"{'PASS' if ok else 'FAIL'} C1 "
    f"r2={r2.get('status')}/205,ds2=1020,hs3=1866,miss={miss.get('status')},"
    f"14047={c14047.get('designed')}/{c14047.get('recorded_rows')},"
    f"19019={d19019.get('reason')} "
    f"answered/205/1020/1866/not_found/750/69/drop_sources_not_recorded"
)
if not ok:
    sys.exit(1)
PY

# C2: Eval CSVs (ask-eval-02 + §7 drop-in 09/10/11)
# Rebased onto main after #200 (t_59d3cb41): ask-eval-02 now carries 6 extra
# item_set/diff rows (105 -> 120); #207 added 2 more rows to 10-view; the
# vendor/trainer re-integration (t_124fac14) adds 9 rows (120 -> 129). The
# total is 186. #200's item_set rows
# expect the world layer ABSENT (missing=members), so ask-eval-02 runs with the
# oracle layer only (--world-db would flip those rows partial->answered); that
# is #200's own gate environment (scripts/verify_ask_intents.sh). 09/10/11 need
# the world layer and keep both.
TOTAL_EVAL=0
TOTAL_FAIL=0
for f in ask-eval-02.csv ask-eval-09-facts.csv ask-eval-10-view.csv ask-eval-11-rare.csv; do
  OUT_JSON="$TMPDIR_WORK/$f.json"
  LAYER_ARGS=(--oracle-db "$ORACLE_DB")
  if [[ "$f" != "ask-eval-02.csv" ]]; then
    LAYER_ARGS=(--world-db "$WORLD_DB" "${LAYER_ARGS[@]}")
  fi
  if ! PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" "$REPO_ROOT/toolkit/validation/run_ask_eval.py" \
    --db "$CLIENT_DB" "${LAYER_ARGS[@]}" \
    --no-search-baseline --template "$REPO_ROOT/toolkit/validation/$f" \
    --out "$OUT_JSON" >"$TMPDIR_WORK/$f.log" 2>&1; then
    TOTAL_FAIL=$((TOTAL_FAIL + 1))
  fi
  COUNTS="$("$VENV_PY" -c "import json,sys; d=json.load(open(sys.argv[1])); print(d['passed'], d['failed'])" "$OUT_JSON")"
  P="${COUNTS%% *}"
  FL="${COUNTS##* }"
  TOTAL_EVAL=$((TOTAL_EVAL + P))
  TOTAL_FAIL=$((TOTAL_FAIL + FL))
done
if [[ "$TOTAL_FAIL" -eq 0 && "$TOTAL_EVAL" -eq 186 ]]; then
  echo "PASS C2 eval_passed=${TOTAL_EVAL}/186,failed=0 186/186,failed=0"
else
  echo "FAIL C2 eval_passed=${TOTAL_EVAL}/186,failed=${TOTAL_FAIL} 186/186,failed=0"
  OVERALL=1
fi

# C3: Focused unit tests
C3_LOG="$TMPDIR_WORK/focused.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest tests/test_ask_wave2.py tests/test_ask.py tests/test_ask_view_envelope.py tests/test_density_budget.py) >"$C3_LOG" 2>&1; then
  RAN_C3="$(grep -E '^Ran [0-9]+ tests' "$C3_LOG" | tail -n 1 || echo 'Ran ? tests')"
  echo "PASS C3 ${RAN_C3} exit0"
else
  RAN_C3="$(grep -E '^Ran [0-9]+ tests' "$C3_LOG" | tail -n 1 || echo 'Ran ? tests')"
  echo "FAIL C3 ${RAN_C3} exit0"
  tail -n 30 "$C3_LOG" >&2
  OVERALL=1
fi

# C4: Full unit test suite
C4_LOG="$TMPDIR_WORK/unittest.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest discover -s tests) >"$C4_LOG" 2>&1; then
  RAN_C4="$(grep -E '^Ran [0-9]+ tests' "$C4_LOG" | tail -n 1 || echo 'Ran ? tests')"
  echo "PASS C4 ${RAN_C4} exit0"
else
  RAN_C4="$(grep -E '^Ran [0-9]+ tests' "$C4_LOG" | tail -n 1 || echo 'Ran ? tests')"
  echo "FAIL C4 ${RAN_C4} exit0"
  tail -n 30 "$C4_LOG" >&2
  OVERALL=1
fi

exit "$OVERALL"
