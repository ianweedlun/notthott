#!/usr/bin/env bash
# Verify contract for #236 + #238: /zones level-range browse column/bfilter
# + /api/v1/zones/{id} level_range.conflicts + OpenAPI schema parity.
#
# Exits 0 only when every criterion passes; one
# `PASS|FAIL <criterion> <measured> <threshold>` line per criterion.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(git -C "$SCRIPT_DIR/.." rev-parse --show-toplevel)"
CLIENT_DB="${CLIENT_DB:-/home/ian/notthott-data/wowf-1.60.1.71619.sqlite}"
WORLD_DB="${WORLD_DB:-/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite}"
ORACLE_DB="${ORACLE_DB:-/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite}"
VENV_PY="${VENV_PY:-$(command -v python3)}"
if ! "$VENV_PY" -c "import pytest, yaml, jsonschema" 2>/dev/null; then
  if [[ -x "/home/ian/projects/notthott/toolkit/.venv/bin/python" ]]; then
    VENV_PY="/home/ian/projects/notthott/toolkit/.venv/bin/python"
  fi
fi
IMP_BIN="${IMP_BIN:-/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable}"
if [[ ! -x "$IMP_BIN" ]]; then
  IMP_BIN="/home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-zones-levels-conflicts.XXXXXX)"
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

PYTHONPATH="$REPO_ROOT/toolkit" "$VENV_PY" -m notthott serve \
  --db "$CLIENT_DB" --world-db "$WORLD_DB" --oracle "$ORACLE_DB" \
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

# C1, C2, C3: live HTTP, OpenAPI schema, and density checks
PYTHONPATH="$REPO_ROOT/toolkit:$REPO_ROOT/toolkit/scripts" "$VENV_PY" - "$PORT" "$REPO_ROOT" <<'PY' || OVERALL=1
import json
import sys
import urllib.error
import urllib.request
from pathlib import Path

from density_budget import measure_html
import yaml
from jsonschema import validate

port = int(sys.argv[1])
repo = Path(sys.argv[2])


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


# C1: /zones browse + bfilters
c1_ok = True
c1_notes = []
st, body = get("/zones")
if st != 200:
    c1_ok = False
    c1_notes.append(f"/zones={st}")
for needle in (
    '<form class="bfilters" method="get" action="/zones">',
    'name="q"',
    'name="level_range"',
    'class="bdet">Levels ',
):
    if needle not in body:
        c1_ok = False
        c1_notes.append(f"missing {needle}")

st_red, body_red = get("/zones?q=Redridge&level_range=11-20")
if st_red != 200 or 'href="/zones/44"' not in body_red or '[Redridge Mountains]' not in body_red:
    c1_ok = False
    c1_notes.append("Redridge 11-20 filter failed")

st_bad, _ = get("/zones?level_range=bogus")
if st_bad != 400:
    c1_ok = False
    c1_notes.append(f"bad level_range={st_bad}")

print(f"{'PASS' if c1_ok else 'FAIL'} C1 zones_bfilters_and_levels {'ok' if c1_ok else ','.join(c1_notes)} 200+400+bfilters")

# C2: /api/v1/zones/1 level_range.conflicts + OpenAPI conformance
c2_ok = True
c2_notes = []
st_api, body_api = get("/api/v1/zones/1")
if st_api != 200:
    c2_ok = False
    c2_notes.append(f"/api/v1/zones/1={st_api}")
else:
    rec = json.loads(body_api)
    conflicts = (rec.get("level_range") or {}).get("conflicts") or []
    if len(conflicts) != 3:
        c2_ok = False
        c2_notes.append(f"conflicts_len={len(conflicts)}")
    spec_yaml = yaml.safe_load((repo / "toolkit" / "openapi.yaml").read_text("utf-8"))
    spec_json = json.loads((repo / "toolkit" / "notthott" / "data" / "openapi.json").read_text("utf-8"))
    sys.path.insert(0, str(repo / "toolkit" / "tests"))
    from test_openapi_contract import validate_schema
    validate_schema(rec, "ZoneRecord", spec_yaml["components"]["schemas"])
    validate_schema(rec, "ZoneRecord", spec_json["components"]["schemas"])

print(f"{'PASS' if c2_ok else 'FAIL'} C2 zone_level_range_conflicts {'conflicts=3+schema_valid' if c2_ok else ','.join(c2_notes)} conflicts=3+schema_valid")

# C3: /zones density budget (<=800 reading, <=600 map_label_words)
m = measure_html(body)
c3_ok = m["reading"] <= 800 and m["map_label_words"] <= 600
print(f"{'PASS' if c3_ok else 'FAIL'} C3 zones_density reading={m['reading']},map_label_words={m['map_label_words']} <=800,<=600")

if not (c1_ok and c2_ok and c3_ok):
    sys.exit(1)
PY

# C4: impeccable detect at 1440x900 and 390x844
mkdir -p /tmp/imp-tmp
C4_OK=1
for vp in 1440x900 390x844; do
  if ! TMPDIR=/tmp/imp-tmp "$IMP_BIN" detect "http://127.0.0.1:${PORT}/zones" --viewport "$vp" >/dev/null 2>&1; then
    C4_OK=0
    echo "FAIL C4 impeccable_${vp} rc=nonzero clean"
  else
    echo "PASS C4 impeccable_${vp} rc=0 clean"
  fi
done
[[ "$C4_OK" -eq 1 ]] || OVERALL=1

# C5: unit tests + git diff --check
if "$VENV_PY" -m pytest "$REPO_ROOT/toolkit/tests/test_zone_levels.py" "$REPO_ROOT/toolkit/tests/test_openapi_contract.py" -q >/dev/null 2>&1 \
   && git -C "$REPO_ROOT" diff --check >/dev/null 2>&1; then
  echo "PASS C5 tests_and_diff_check green clean"
else
  echo "FAIL C5 tests_and_diff_check failed clean"
  OVERALL=1
fi

exit "$OVERALL"
