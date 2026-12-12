#!/bin/bash
# repin-race-attack.sh — the differential probe for the repin/lander race
# (t_52952a2e), kept as a fixture so the attack is re-runnable after any
# change to testing/land.py.
#
# It holds the REAL root-owned repin lock exclusively — the same LOCK_EX the
# repin wrapper holds for its whole verify-then-write run — then drives
# land_one's merge path on two trees:
#
#   - the tree this script lives in (fixed: expects a named skip, no merge)
#   - an origin/main worktree (pre-fix: expects the merge to be created —
#     the race, verbatim)
#
# Exit 0 when both halves show their expected shape, 1 otherwise. The probe
# never calls the network and never touches a real PR: FakeApi/FakeMerger are
# land.py's own self-test fixtures.
set -u
cd "$(dirname "$0")/../../.."   # repository root (testing/fixtures/land/)

WORKTREE=.worktrees/repin-race-attack
RC=0

# The real root-owned repin lock, resolved from the constant in the tree this
# fixture ships with (never hand-written here).
REPIN_LOCK=$(python3 -c "import sys; sys.path.insert(0, 'testing'); import land; print(land.REPIN_LOCK)") || exit 1

# Hold LOCK_EX on the real lock file the way the repin wrapper does for its
# whole run, while the fixed tree's merge path is driven.
flock -x "$REPIN_LOCK" sleep 30 &
HOLDER=$!

# The merge-path driver. OLD takes no guard arguments because origin/main's
# land_one has no serialization seam; NEW pins the guard to land.REPIN_LOCK.
DRIVER_OLD='
import sys, io; sys.path.insert(0, "testing")
import land
api = land.FakeApi(land._pulls(7), {7: [land._view()]})
m = land.FakeMerger()
buf = io.StringIO()
lane = land.Lane(out=buf, err=io.StringIO())
rc = land.land_one(api, 7, None, None, land.Options(wait_seconds=0,
             poll_seconds=0), lane, merge=m,
             preflight=lambda pr, gh, root: [])
print("MERGED" if m.calls else "NOT-MERGED", "|",
      buf.getvalue().strip().replace(chr(10), " | "))
'
DRIVER_NEW='
import sys, io; sys.path.insert(0, "testing")
import land
api = land.FakeApi(land._pulls(7), {7: [land._view()]})
m = land.FakeMerger()
buf = io.StringIO()
lane = land.Lane(out=buf, err=io.StringIO())
rc = land.land_one(api, 7, None, None, land.Options(wait_seconds=0,
             poll_seconds=0), lane, merge=m,
             preflight=lambda pr, gh, root: [],
             gate=lambda root: (True, "gate open"),
             repin_lock=land.REPIN_LOCK)
print("MERGED" if m.calls else "NOT-MERGED", "|",
      buf.getvalue().strip().replace(chr(10), " | "))
'

echo "--- this tree (expects the named skip):"
OUT_NEW=$(python3 -c "exec('''$DRIVER_NEW''')" 2>&1) || RC=1
echo "$OUT_NEW"
case "$OUT_NEW" in
  NOT-MERGED*owner\ repin\ holds*) : ;;
  *) echo "FIXED-SHAPE-MISSING"; RC=1 ;;
esac
kill "$HOLDER" 2>/dev/null
wait "$HOLDER" 2>/dev/null

echo "--- origin/main worktree (expects the unguarded merge):"
git worktree add --detach --quiet "$WORKTREE" origin/main || RC=1
OUT_OLD=$(cd "$WORKTREE" && python3 -c "exec('''$DRIVER_OLD''')" 2>&1) || RC=1
echo "$OUT_OLD"
case "$OUT_OLD" in
  MERGED*landed\ #7*) : ;;
  *) echo "RACE-SHAPE-MISSING (origin/main may already carry the fix)"; RC=1 ;;
esac
git worktree remove --force "$WORKTREE"

exit "$RC"
