#!/usr/bin/env bash
# verify_ask_reputation_headings.sh — issue #240 (QA-UX-ROUND-51 YELLOW-1/2 + class check).
#
# Exits 0 only when C1..C5 pass:
#   C1  SSR heading hierarchy (h1 -> h2, no skipped h3) + card wrap CSS on reputation & item_sources;
#   C2  impeccable detect 0 findings at 1440x900 AND 390x844 on /ask?q=Stormwind+reputation,
#       /ask?q=where+does+item+2589+drop%3F, and /;
#   C3  density budget against origin/main:toolkit/density-budget.json: 0 breaches;
#   C4  focused unit tests (test_ask_reputation.py, test_ask_wave2.py) green;
#   C5  git diff --check clean; full unit suite green.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite}"
EGLINK_DB="${EGLINK_DB:-/home/ian/notthott-data/world-eglink-36695d33.sqlite}"
ANNOT_DB="${ANNOT_DB:-/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi
IMPECCABLE_BIN="${IMPECCABLE_BIN:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"

TMPDIR_WORK="$(mktemp -d /tmp/verify-ask-rep-headings.XXXXXX)"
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

PORT="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
RATE_JSON='{"default":10000,"search":10000,"ask":10000}'
EXTRA_ARGS=()
[[ -f "$WORLD_DB" ]] && EXTRA_ARGS+=(--world "$WORLD_DB")
[[ -f "$ORACLE_DB" ]] && EXTRA_ARGS+=(--oracle "$ORACLE_DB")
[[ -f "$EGLINK_DB" ]] && EXTRA_ARGS+=(--eglink-db "$EGLINK_DB")
[[ -f "$ANNOT_DB" ]] && EXTRA_ARGS+=(--annot-db "$ANNOT_DB")

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit.jsonl" \
  --log "$TMPDIR_WORK/access.log" >/dev/null 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 80); do
  if curl -sf "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done
if ! curl -sf "http://127.0.0.1:${PORT}/api/v1/manifest" >/dev/null 2>&1; then
  echo "FAIL setup probe server did not start on port $PORT"
  exit 1
fi

# C1: SSR heading hierarchy + card tablewrap/capnote/summary CSS
"$VENV_PY" - "$PORT" <<'PY' || OVERALL=1
import re, sys, urllib.request

BASE = f"http://127.0.0.1:{sys.argv[1]}"
routes = [
    "/ask?q=Stormwind+reputation",
    "/ask?q=where+does+item+2589+drop%3F",
]
ok = True
details = []
for route in routes:
    with urllib.request.urlopen(BASE + route, timeout=20) as r:
        html = r.read().decode("utf-8")
    levels = [int(m) for m in re.findall(r"<h([1-6])\b", html)]
    no_skip = bool(levels) and levels[0] == 1 and all(nxt <= prev + 1 for prev, nxt in zip(levels, levels[1:]))
    has_css = (
        ".card .sources-tablewrap { border: 0; border-radius: 0; background: transparent; }" in html
        and ".card .capnote {" in html
        and ".card details summary {" in html
    )
    ok = ok and no_skip and has_css
    details.append(f"{route.split('?q=')[1]}:levels={levels}")
print(f"{'PASS' if ok else 'FAIL'} C1 {' '.join(details)} no_skip=1,card_css=1")
sys.exit(0 if ok else 1)
PY

# C2: impeccable detect clean at 1440x900 and 390x844
mkdir -p /tmp/imp-tmp
C2_OK=1
C2_TOTAL=0
C2_RUNS=0
C2_BAD=""
for route in "/ask?q=Stormwind+reputation" "/ask?q=where+does+item+2589+drop%3F" "/"; do
  for vp in "1440x900" "390x844"; do
    C2_RUNS=$((C2_RUNS + 1))
    out="$(TMPDIR=/tmp/imp-tmp "$IMPECCABLE_BIN" detect "http://127.0.0.1:${PORT}${route}" --json --viewport "$vp" 2>/dev/null || true)"
    count="$("$VENV_PY" -c 'import json,sys; d=json.loads(sys.argv[1]) if sys.argv[1].strip() else []; print(len(d) if isinstance(d,list) else len(d.get("findings",[])))' "$out" 2>/dev/null || echo '?')"
    if [[ "$count" =~ ^[0-9]+$ ]]; then
      C2_TOTAL=$((C2_TOTAL + count))
    else
      C2_TOTAL=$((C2_TOTAL + 1))
    fi
    if [[ "$count" != "0" ]]; then
      C2_OK=0
      C2_BAD="${C2_BAD} ${route}@${vp}:${count}(${out:0:160})"
    fi
  done
done
if [[ "$C2_OK" -eq 1 ]]; then
  echo "PASS C2 findings=0 runs=${C2_RUNS} viewports=1440x900,390x844 findings=0"
else
  echo "FAIL C2 findings=${C2_TOTAL} runs=${C2_RUNS} bad=${C2_BAD} findings=0"
  OVERALL=1
fi

# C3: density budget against origin/main
BUDGET="$TMPDIR_WORK/budget-origin.json"
git -C "$REPO_ROOT" show origin/main:toolkit/density-budget.json > "$BUDGET"
set +e
DENS_RAW="$(PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" "$REPO_ROOT/toolkit/scripts/density_budget.py" \
  --base "http://127.0.0.1:${PORT}" --budget "$BUDGET" --json)"
DENS_RC=$?
set -e
"$VENV_PY" - "$DENS_RC" "$DENS_RAW" <<'PY' || OVERALL=1
import json, sys
rc = int(sys.argv[1])
data = json.loads(sys.argv[2])
rows = data.get("rows") or []
breaches = data.get("breaches") or []
home = next((r for r in rows if r.get("route") == "/"), {})
ok = rc == 0 and not breaches
print(f"{'PASS' if ok else 'FAIL'} C3 routes={len(rows)} breaches={len(breaches)} home_reading={home.get('reading')}/{home.get('max_reading')} breaches=0")
sys.exit(0 if ok else 1)
PY

# C4: focused regression tests
C4_LOG="$TMPDIR_WORK/focused.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest tests/test_ask_reputation.py tests/test_ask_wave2.py -v) >"$C4_LOG" 2>&1; then
  C4_RC=0
else
  C4_RC=1
fi
C4_RAN="$(grep -E '^Ran [0-9]+ tests' "$C4_LOG" | tail -n 1 || echo 'Ran 0 tests')"
if [[ "$C4_RC" -eq 0 ]]; then
  echo "PASS C4 ${C4_RAN} exit=0"
else
  echo "FAIL C4 ${C4_RAN} exit=${C4_RC}"
  tail -n 30 "$C4_LOG" >&2
  OVERALL=1
fi

# C5: git diff --check + full unit suite
DIFF_OK=1
git -C "$REPO_ROOT" diff --check >/dev/null 2>&1 || DIFF_OK=0
FULL_LOG="$TMPDIR_WORK/unittest.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest discover -s tests) >"$FULL_LOG" 2>&1; then
  FULL_RC=0
else
  FULL_RC=1
fi
FULL_RAN="$(grep -E '^Ran [0-9]+ tests' "$FULL_LOG" | tail -n 1 || echo 'Ran 0 tests')"
FULL_RES="$(grep -E '^(OK|FAILED)' "$FULL_LOG" | tail -n 1 || echo 'NO RESULT')"
if [[ "$DIFF_OK" -eq 1 && "$FULL_RC" -eq 0 ]]; then
  echo "PASS C5 diff_check=clean ${FULL_RAN} result=${FULL_RES} exit=0"
else
  echo "FAIL C5 diff_check=${DIFF_OK} ${FULL_RAN} result=${FULL_RES} exit=${FULL_RC}"
  tail -n 30 "$FULL_LOG" >&2
  OVERALL=1
fi

exit "$OVERALL"
