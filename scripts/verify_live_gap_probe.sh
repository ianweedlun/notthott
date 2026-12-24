#!/usr/bin/env bash
# verify_live_gap_probe.sh — Verify live_gap_probe.py strips house [Name] brackets (#241).
#
# Prints one PASS|FAIL line per criterion:
#   C1: toolkit/tests/test_live_gap_probe.py passes (including #241 regression row)
#   C2: live_gap_probe.py against live site reports dungeon.search_api=OK and dungeon.search_tab=OK
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
BASE_URL="${BASE_URL:-https://notthott.weedlun.me}"
VENV_PY="${VENV_PY:-/home/ian/projects/notthott/toolkit/.venv/bin/python}"
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$REPO_ROOT/toolkit/.venv/bin/python"
fi
if [[ ! -x "$VENV_PY" ]]; then
  VENV_PY="$(command -v python3)"
fi

TMPDIR_WORK="$(mktemp -d /tmp/verify-live-gap-probe.XXXXXX)"
cleanup() {
  rm -rf "$TMPDIR_WORK"
}
trap cleanup EXIT

OVERALL=0

# C1: Unit + regression tests
if (cd "$REPO_ROOT/toolkit" && "$VENV_PY" -m unittest tests/test_live_gap_probe.py >"$TMPDIR_WORK/c1.log" 2>&1); then
  C1_COUNT="$(grep -E '^Ran [0-9]+ tests' "$TMPDIR_WORK/c1.log" | awk '{print $2}')"
  echo "PASS C1 tests_passed=${C1_COUNT}/${C1_COUNT} all_pass"
else
  echo "FAIL C1 live_gap_probe_tests_failed all_pass"
  cat "$TMPDIR_WORK/c1.log" >&2
  OVERALL=1
fi

# C2: Live probe check for dungeon.search_api and dungeon.search_tab
"$VENV_PY" "$REPO_ROOT/toolkit/scripts/live_gap_probe.py" \
  --base-url "$BASE_URL" --sample 3 --json >"$TMPDIR_WORK/probe.json" || true

"$VENV_PY" - "$TMPDIR_WORK/probe.json" <<'PY' || OVERALL=1
import json
import sys

with open(sys.argv[1], encoding="utf-8") as fh:
    report = json.load(fh)

dungeon = report["matrix"]["dungeon"]
api_status = dungeon["search_api"]["status"]
tab_status = dungeon["search_tab"]["status"]
assert api_status == "OK", f"dungeon.search_api={api_status}: {dungeon['search_api']}"
assert tab_status == "OK", f"dungeon.search_tab={tab_status}: {dungeon['search_tab']}"
assert "dungeon.search_api" not in report["missing"], "dungeon.search_api in missing"
assert "dungeon.search_tab" not in report["missing"], "dungeon.search_tab in missing"
print("PASS C2 dungeon.search_api=OK,dungeon.search_tab=OK live_probe_dungeon_search")
PY

exit "$OVERALL"
