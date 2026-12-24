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

TMPDIR_WORK="$(mktemp -d /tmp/verify-ask46-capnote.XXXXXX)"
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

# Start probe server on ephemeral port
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

# C1, C2, C3, C4 (live HTTP parity + openapi.json sha)
"$VENV_PY" - "$PORT" "$REPO_ROOT" <<'PY' || OVERALL=1
import hashlib, json, re, sys, urllib.parse, urllib.request
from pathlib import Path

port = int(sys.argv[1])
repo_root = Path(sys.argv[2])

def get_json(path: str) -> dict:
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=15) as r:
        return json.loads(r.read().decode("utf-8"))

def get_text(path: str) -> str:
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=15) as r:
        return r.read().decode("utf-8")

# C1: truncated item.sources card (item 2589) page<->API parity
api_2589 = get_json("/api/v1/ask?q=" + urllib.parse.quote("where does item 2589 drop?"))
ssr_2589 = get_text("/ask?q=" + urllib.parse.quote("where does item 2589 drop?"))
v2589 = api_2589.get("view") or {}
cap_2589 = v2589.get("cap")
tot_2589 = v2589.get("total_matching")
trunc_2589 = v2589.get("truncated")
expected_capnote = (
    f'<div class="capnote">Showing first {cap_2589} of {tot_2589:,} — '
    f'full list in <a href="/api/v1/items/2589">JSON (/api/v1/items/2589)</a>.</div>'
)
c1_ok = bool(
    api_2589.get("intent") == "item.sources"
    and trunc_2589 is True
    and isinstance(cap_2589, int)
    and isinstance(tot_2589, int)
    and expected_capnote in ssr_2589
)
print(
    f"{'PASS' if c1_ok else 'FAIL'} C1 "
    f"trunc={trunc_2589},cap={cap_2589},total={tot_2589},capnote_present={expected_capnote in ssr_2589} "
    f"trunc=True,capnote_exact_parity"
)

# C2: non-truncated combined-zero card (item 19019) renders NO capnote
api_19019 = get_json("/api/v1/ask?q=" + urllib.parse.quote("where does item 19019 drop?"))
ssr_19019 = get_text("/ask?q=" + urllib.parse.quote("where does item 19019 drop?"))
v19019 = api_19019.get("view") or {}
trunc_19019 = v19019.get("truncated")
has_capnote_19019 = ('class="capnote"' in ssr_19019) or ("Showing first" in ssr_19019)
c2_ok = bool(trunc_19019 is False and not has_capnote_19019)
print(
    f"{'PASS' if c2_ok else 'FAIL'} C2 "
    f"trunc={trunc_19019},capnote_present={has_capnote_19019} "
    f"trunc=False,capnote_present=False"
)

# C3: sister-surface disclosure style (/items/2589 capnote wording)
item_2589_html = get_text("/items/2589")
sister_match = re.search(r"Showing first \d+ of [\d,]+ — full list in <a href=\"/api/v1/items/2589\">JSON \(/api/v1/items/2589\)</a>\.", item_2589_html)
c3_ok = bool(sister_match and expected_capnote in ssr_2589)
print(
    f"{'PASS' if c3_ok else 'FAIL'} C3 "
    f"sister_pattern={bool(sister_match)},ask_capnote_class={'class=\"capnote\"' in ssr_2589} "
    f"sister_pattern=True,ask_capnote_class=True"
)

# C4: openapi.json byte-identical to recorded sha 7c89177d (info.version 0.6.1)
oa_bytes = (repo_root / "toolkit" / "notthott" / "data" / "openapi.json").read_bytes()
oa_sha = hashlib.sha256(oa_bytes).hexdigest()
oa_info = json.loads(oa_bytes.decode("utf-8")).get("info") or {}
c4_ok = bool(oa_sha.startswith("7c89177d") and oa_info.get("version") == "0.6.1")
print(
    f"{'PASS' if c4_ok else 'FAIL'} C4 "
    f"sha={oa_sha[:8]},version={oa_info.get('version')} "
    f"sha=7c89177d,version=0.6.1"
)

if not (c1_ok and c2_ok and c3_ok and c4_ok):
    sys.exit(1)
PY

# C5: ask-eval-10-view.csv extended + full unittest suite
EVAL_OUT="$TMPDIR_WORK/ask-eval-10-view.json"
EVAL_LOG="$TMPDIR_WORK/ask-eval-10-view.log"
EVAL_OK=1
if ! PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" "$REPO_ROOT/toolkit/validation/run_ask_eval.py" \
  --db "$CLIENT_DB" --world-db "$WORLD_DB" --oracle-db "$ORACLE_DB" \
  --no-search-baseline --template "$REPO_ROOT/toolkit/validation/ask-eval-10-view.csv" \
  --out "$EVAL_OUT" >"$EVAL_LOG" 2>&1; then
  EVAL_OK=0
fi
EVAL_COUNTS="$("$VENV_PY" -c "import json,sys; d=json.load(open(sys.argv[1])); print(d['passed'], d['failed'])" "$EVAL_OUT")"
EVAL_P="${EVAL_COUNTS%% *}"
EVAL_F="${EVAL_COUNTS##* }"

UNIT_LOG="$TMPDIR_WORK/unittest.log"
UNIT_OK=1
if ! (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest tests/test_ask_wave2.py tests/test_ask.py tests/test_ask_view_envelope.py tests/test_openapi_contract.py tests/test_density_budget.py) >"$UNIT_LOG" 2>&1; then
  UNIT_OK=0
  tail -n 30 "$UNIT_LOG" >&2
fi
RAN_UNIT="$(grep -E '^Ran [0-9]+ tests' "$UNIT_LOG" | tail -n 1 || echo 'Ran ? tests')"

if [[ "$EVAL_OK" -eq 1 && "$EVAL_F" -eq 0 && "$EVAL_P" -ge 24 && "$UNIT_OK" -eq 1 ]]; then
  echo "PASS C5 eval=${EVAL_P}/${EVAL_P},failed=${EVAL_F},${RAN_UNIT} eval>=24,failed=0,unittest=OK"
else
  echo "FAIL C5 eval=${EVAL_P},failed=${EVAL_F},${RAN_UNIT} eval>=24,failed=0,unittest=OK"
  OVERALL=1
fi

# C6: scope check — only allowed files touched
CHANGED_FILES="$(git -C "$REPO_ROOT" diff --name-only origin/main...HEAD)"
if [[ -z "$CHANGED_FILES" ]]; then
  CHANGED_FILES="$(git -C "$REPO_ROOT" status --porcelain | awk '{print $2}')"
fi
BAD_FILES="$("$VENV_PY" - "$CHANGED_FILES" <<'PY'
import sys
allowed = {
    "toolkit/notthott/server.py",
    "toolkit/tests/test_ask_wave2.py",
    "toolkit/validation/ask-eval-10-view.csv",
    "scripts/verify_ask46_capnote.sh",
}
files = [f.strip() for f in sys.argv[1].splitlines() if f.strip()]
bad = [f for f in files if f not in allowed]
print(",".join(bad))
PY
)"
FILE_COUNT="$(printf '%s\n' "$CHANGED_FILES" | grep -c . || true)"
if [[ -z "$BAD_FILES" && "$FILE_COUNT" -ge 1 ]]; then
  echo "PASS C6 files=${FILE_COUNT},out_of_scope=none out_of_scope=none"
else
  echo "FAIL C6 files=${FILE_COUNT},out_of_scope=${BAD_FILES:-empty} out_of_scope=none"
  OVERALL=1
fi

exit "$OVERALL"
