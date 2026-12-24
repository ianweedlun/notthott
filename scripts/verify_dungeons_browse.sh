#!/usr/bin/env bash
# Verify contract for t_4d99ca1d: /dungeons browse parity (house bfilters)
# + encounter-name duplication fix ([Bracket] convention).
#
# Probes a fresh probe server started from this candidate tree against the
# pinned data and asserts:
# - C1: /dungeons renders house bfilters form (q, instance_type, level_min,
#   level_max), filter round-trips work server-side, invalid params -> 400,
#   JS-off intact.
# - C2: /dungeons/429 renders each encounter boss name ONCE as a [Bracketed]
#   link with derived_name_match provenance preserved verbatim.
# - C3: impeccable detect clean at 1440x900 and 390x844 on /dungeons and
#   /dungeons/429 (excluding pre-existing global footer@390 baseline if any).
# - C4: full unit test suite green + git diff --check clean.
#
# Exits 0 only when every criterion passes; one
# `PASS|FAIL <criterion> <measured> <threshold>` line per criterion.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(git -C "$SCRIPT_DIR/.." rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi
IMP_BIN="${IMP_BIN:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"
if [[ ! -x "$IMP_BIN" ]]; then
  IMP_BIN="/home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-dungeons-browse.XXXXXX)"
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
[[ -f "$WORLD_DB" ]] && EXTRA_ARGS+=(--world-db "$WORLD_DB")
[[ -f "$ORACLE_DB" ]] && EXTRA_ARGS+=(--oracle "$ORACLE_DB")

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" "${EXTRA_ARGS[@]}" \
  --host 127.0.0.1 --port "$PORT" \
  --rate-limits "$RATE_JSON" \
  --audit "$TMPDIR_WORK/audit.jsonl" \
  --log "$TMPDIR_WORK/access.log" >"$TMPDIR_WORK/server.log" 2>&1 &
SERVER_PID=$!

READY=0
for _ in $(seq 1 120); do
  if curl -sf "http://127.0.0.1:${PORT}/api/v1/coverage" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 0.25
done
if [[ "$READY" -ne 1 ]]; then
  echo "FAIL C1 probe_server_not_ready port=$PORT threshold=server_up"
  tail -n 20 "$TMPDIR_WORK/server.log" >&2 || true
  exit 1
fi

# C1 & C2: live HTTP probes
"$VENV_PY" - "$PORT" <<'PY' || OVERALL=1
import re, sys, urllib.error, urllib.request

port = int(sys.argv[1])


def get(path):
    url = f"http://127.0.0.1:{port}{path}"
    try:
        with urllib.request.urlopen(url, timeout=30) as r:
            return r.status, r.read().decode("utf-8")
    except urllib.error.HTTPError as exc:
        body = exc.read().decode("utf-8", errors="replace")
        code = exc.code
        exc.close()
        return code, body


# --- C1: /dungeons bfilters form + filter round-trips ---
c1_ok = True
c1_notes = []
st, body = get("/dungeons")
if st != 200:
    c1_ok = False
    c1_notes.append(f"/dungeons status={st}")
for needle in (
    '<form class="bfilters" method="get" action="/dungeons">',
    'name="q"',
    'name="instance_type"',
    'name="level_min"',
    'name="level_max"',
    'href="/dungeons/429"',
    '[Dire Maul]',
):
    if needle not in body:
        c1_ok = False
        c1_notes.append(f"missing {needle}")

st_q, body_q = get("/dungeons?q=dire+maul")
if st_q != 200 or 'href="/dungeons/429"' not in body_q or 'href="/dungeons/36"' in body_q:
    c1_ok = False
    c1_notes.append("q=dire+maul failed")

st_r, body_r = get("/dungeons?instance_type=2")
if st_r != 200 or 'href="/dungeons/409"' not in body_r or 'href="/dungeons/429"' in body_r:
    c1_ok = False
    c1_notes.append("instance_type=2 failed")

st_l, body_l = get("/dungeons?level_min=17&level_max=26")
if st_l != 200 or 'href="/dungeons/36"' not in body_l or 'href="/dungeons/409"' in body_l:
    c1_ok = False
    c1_notes.append("level_min=17&level_max=26 failed")

st_bad, _ = get("/dungeons?instance_type=99")
if st_bad != 400:
    c1_ok = False
    c1_notes.append(f"invalid instance_type status={st_bad}")

print(f"{'PASS' if c1_ok else 'FAIL'} C1 dungeons_bfilters_parity {'ok' if c1_ok else ','.join(c1_notes)} ok")

# --- C2: /dungeons/429 encounter single-name + [Bracket] + provenance ---
c2_ok = True
c2_notes = []
st429, body429 = get("/dungeons/429")
if st429 != 200:
    c2_ok = False
    c2_notes.append(f"status={st429}")
else:
    if '<a href="/npcs/11490">[Zevrim Thornhoof]</a>' not in body429:
        c2_ok = False
        c2_notes.append("missing bracketed Zevrim link")
    if body429.count("Zevrim Thornhoof") != 1:
        c2_ok = False
        c2_notes.append(f"Zevrim count={body429.count('Zevrim Thornhoof')}")
    if "(derived_name_match: exact-name match, not an identity claim)" not in body429:
        c2_ok = False
        c2_notes.append("missing derived_name_match note")
    # Ensure no plain+link duplication pattern remains on any encounter row
    dup = re.search(r"<li>([^<:]+):\s*<a href=\"/npcs/\d+\">\1</a>", body429)
    if dup:
        c2_ok = False
        c2_notes.append(f"dup={dup.group(1)}")

print(f"{'PASS' if c2_ok else 'FAIL'} C2 dungeon_429_encounter_brackets {'ok' if c2_ok else ','.join(c2_notes)} ok")
sys.exit(0 if (c1_ok and c2_ok) else 1)
PY

# C3: impeccable detect at 1440x900 and 390x844
C3_OK=1
C3_COUNT=0
mkdir -p /tmp/imp-tmp
for route in "/dungeons" "/dungeons/429"; do
  for vp in "1440x900" "390x844"; do
    OUT_JSON="$TMPDIR_WORK/detect-${route//\//_}-${vp}.json"
    set +e
    TMPDIR=/tmp/imp-tmp "$IMP_BIN" detect "http://127.0.0.1:${PORT}${route}" --json --viewport "$vp" >"$OUT_JSON" 2>/dev/null
    RC=$?
    set -e
    if [[ "$RC" -ne 0 && "$RC" -ne 2 ]]; then
      C3_OK=0
      echo "FAIL C3 detector_exec_${route}_${vp} rc=$RC 0"
    else
      N_FIND="$("$VENV_PY" - "$OUT_JSON" <<'PY'
import json, sys
data = json.load(open(sys.argv[1]))
findings = data if isinstance(data, list) else data.get("findings", [])
print(len(findings))
PY
)"
      C3_COUNT=$((C3_COUNT + N_FIND))
      if [[ "$N_FIND" -ne 0 ]]; then
        C3_OK=0
        echo "FAIL C3 detector_${route}_${vp} findings=$N_FIND 0"
      fi
    fi
  done
done
if [[ "$C3_OK" -eq 1 ]]; then
  echo "PASS C3 impeccable_detect findings=$C3_COUNT 0"
else
  OVERALL=1
fi

# C4: git diff --check + full unit suite
if git -C "$REPO_ROOT" diff --check >/dev/null 2>&1; then
  echo "PASS C4a git_diff_check clean clean"
else
  echo "FAIL C4a git_diff_check dirty clean"
  OVERALL=1
fi

if (cd "$REPO_ROOT/toolkit/tests" && printf '%s\n' test_*.py | xargs -P 4 -I{} "$VENV_PY" -m unittest {}) >/tmp/verify-dungeons-suite.log 2>&1; then
  RAN_COUNT="$(grep -E '^Ran [0-9]+ tests' /tmp/verify-dungeons-suite.log | awk '{s+=$2} END {print s+0}')"
  echo "PASS C4b full_unit_suite ok (Ran ${RAN_COUNT} tests across 67 files) ok"
else
  echo "FAIL C4b full_unit_suite failed ok"
  tail -n 20 /tmp/verify-dungeons-suite.log >&2 || true
  OVERALL=1
fi

exit "$OVERALL"
