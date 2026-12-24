#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-ask-spell-cost.XXXXXX)"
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

# C1: Client capability measurement on pinned 1.60.1.71619 DB
"$VENV_PY" - "$CLIENT_DB" <<'PY' || OVERALL=1
import sqlite3, sys
sys.path.insert(0, "toolkit")
from notthott import schema

db_path = sys.argv[1]
con = sqlite3.connect(db_path)
sp_rows = con.execute("SELECT COUNT(*) FROM SpellPower").fetchone()[0]
sp_spells = con.execute("SELECT COUNT(DISTINCT SpellID) FROM SpellPower").fetchone()[0]
pt_rows = con.execute("SELECT COUNT(*) FROM PowerType").fetchone()[0]
con.close()

sconn = schema.connect(db_path)
rec116 = schema.spell(sconn, 116)
sconn.close()
cost116 = rec116["fields"].get("power_cost")
prov116 = rec116["provenance"].get("power_cost") or {}
ok = (
    sp_rows >= 3500
    and sp_spells >= 3400
    and pt_rows >= 6
    and cost116 == "25 Mana"
    and prov116.get("source") == "client:SpellPower"
    and prov116.get("build") == "1.60.1.71619"
    and prov116.get("locale") == "enUS"
)
print(
    f"{'PASS' if ok else 'FAIL'} C1 "
    f"SpellPower={sp_rows}/{sp_spells}_spells,PowerType={pt_rows},spell116={cost116!r} "
    f">=3500/>=3400,>=6,'25 Mana'"
)
if not ok:
    sys.exit(1)
PY

# C2: ask-eval-02.csv (99 rows: 93 existing + 6 new spell-cost rows)
C2_JSON="$TMPDIR_WORK/eval02.json"
if PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" "$REPO_ROOT/toolkit/validation/run_ask_eval.py" \
  --db "$CLIENT_DB" \
  --template "$REPO_ROOT/toolkit/validation/ask-eval-02.csv" \
  --no-search-baseline \
  --out "$C2_JSON" >"$TMPDIR_WORK/eval02.log" 2>&1; then
  C2_COUNTS="$("$VENV_PY" -c "import json,sys; d=json.load(open(sys.argv[1])); print(f\"{d['passed']}/{d['passed']+d['failed']}\")" "$C2_JSON")"
  echo "PASS C2 eval02=${C2_COUNTS},failed=0 99/99,failed=0"
else
  echo "FAIL C2 eval02_failed 99/99,failed=0"
  tail -n 20 "$TMPDIR_WORK/eval02.log" >&2
  OVERALL=1
fi

# C3: Live HTTP /api/v1/ask + /api/v1/spells/116 provenance & answer check
PORT="$("$VENV_PY" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
RATE_JSON='{"default":10000,"search":10000,"ask":10000}'
EXTRA_ARGS=()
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

frost = get_json("/api/v1/ask?q=" + urllib.parse.quote("What is the mana cost of Frostbolt?"))
s116_ask = get_json("/api/v1/ask?q=" + urllib.parse.quote("What is the mana cost of spell 116?"))
agate = get_json("/api/v1/ask?q=" + urllib.parse.quote("What is the mana cost of Conjure Mana Agate?"))
s116_rec = get_json("/api/v1/spells/116")

c0 = (frost.get("candidates") or [{}])[0]
prov = (s116_rec.get("provenance") or {}).get("power_cost") or {}
ok = (
    frost.get("intent") == "spell.fact"
    and frost.get("status") == "ambiguous"
    and c0.get("id") == 116
    and c0.get("power_cost") == "25 Mana"
    and s116_ask.get("status") == "answered"
    and s116_ask.get("main") == "Power cost 25 Mana"
    and "field · power_cost ← client:SpellPower" in (s116_ask.get("trace") or [])
    and agate.get("intent") == "spell.fact"
    and agate.get("status") == "answered"
    and agate.get("main") == "Power cost 530 Mana"
    and s116_rec["fields"].get("power_cost") == "25 Mana"
    and prov.get("build") == "1.60.1.71619"
    and prov.get("locale") == "enUS"
)
print(
    f"{'PASS' if ok else 'FAIL'} C3 "
    f"frostbolt={frost.get('intent')}/{frost.get('status')}/c0={c0.get('id')},"
    f"s116={s116_ask.get('main')!r},agate={agate.get('main')!r},build={prov.get('build')} "
    f"spell.fact/ambiguous/116,'Power cost 25 Mana','Power cost 530 Mana',1.60.1.71619"
)
if not ok:
    sys.exit(1)
PY

# C4: Full unit test suite
C4_LOG="$TMPDIR_WORK/unittest.log"
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest discover -s tests) >"$C4_LOG" 2>&1; then
  RAN_LINE="$(grep -E '^Ran [0-9]+ tests' "$C4_LOG" | tail -n 1 || echo 'Ran ? tests')"
  echo "PASS C4 ${RAN_LINE} exit0"
else
  RAN_LINE="$(grep -E '^Ran [0-9]+ tests' "$C4_LOG" | tail -n 1 || echo 'Ran ? tests')"
  echo "FAIL C4 ${RAN_LINE} exit0"
  tail -n 30 "$C4_LOG" >&2
  OVERALL=1
fi

exit "$OVERALL"
