#!/usr/bin/env bash
# notthott-loop-refresh.sh — the hourly cron adapter for the pulse artefact.
#
# In-tree source of `~/.hermes/scripts/notthott-loop-refresh.sh`. It exists
# because `hermes cron create --script` takes a bare filename relative to
# `~/.hermes/scripts/` and rejects an absolute path, so the cron job runs the
# installed copy while this directory holds the source — the #418 resolution
# applied to this job: a rebuilt host installs from here instead of
# rediscovering why the wrapper exists:
#
#     install -m 0755 wow-sync/schedule/notthott-loop-refresh.sh ~/.hermes/scripts/
#
# The header this file replaces (issue #345, card t_1bda0fc0) claimed the job
# "deliberately does NOT open a PR" because `testing/merge_pr.py UI_FENCE`
# fenced `wow-site/`. That fence was removed by owner ruling 2026-12-08
# (`merge_pr.py:740`, "no fences"), and the stale claim was itself
# load-bearing: believing it, the old script committed to whatever branch the
# shared checkout held, the rebuild never reached main, and the job was
# registered in no cron at all. The runner now cuts a worktree from
# origin/main, rebuilds with `testing/loop_export.py`, gates with
# `site_gates.py --only pulse-page`, and lands every drift as a
# `lane/repair-pulse-*` PR for `testing/land.py` to merge when the required
# checks are green.
#
# Which code runs: exactly `origin/main`'s, in a worktree of its own — the
# shape `notthott-land.sh` established ("the lander must use the exact, clean
# origin/main tree … not the shared checkout, which workers leave on arbitrary
# branches"). A cron tick must not inherit the shared checkout's branch (that
# is #345) and must not depend on the deploy checkout's pin (it serves what is
# deployed, not what is trunk). A fetch failure, an uncuttable worktree, or a
# runner missing from origin/main names itself and exits 2 — cannot operate.
#
# Exit codes are the runner's, and they keep their meanings (the #418 lesson:
# a job doing its job must not page): 0 quiet tick or PR opened, 1 a named
# refusal (export, verify, gate, preflight, push, kill switch), 2 cannot
# operate (no repo, no fetch, no gh). The scheduler records any non-zero as a
# failed job and `testing/loop_watchdog.py` reads that as `job-failed` — so
# every non-zero here is a reason to look, and nothing on the healthy path
# raises one.
#
# Cadence belongs to `loop_refresh.py --if-due-hours 18` against the 24-hour
# bound `testing/site_gates.py`'s `pulse-page` case enforces; the hourly wake
# is free. Register the job with:
#
#     hermes cron create "7 * * * *" --name "notthott loop refresh" \
#         --script notthott-loop-refresh.sh --no-agent --deliver local \
#         --catch-up on
set -uo pipefail
REPO="${NOTTHOTT_REPO:-$HOME/notthott}"
if [ ! -e "$REPO/.git" ]; then
    echo "loop-refresh: cannot operate — no git repo at $REPO" >&2
    exit 2
fi
if ! git -C "$REPO" fetch --quiet origin; then
    echo "loop-refresh: cannot operate — could not fetch origin; no PR opened" >&2
    exit 2
fi
SCRATCH_ROOT="${LOOP_REFRESH_SCRATCH:-$HOME/.hermes/cache/scratch}"
mkdir -p "$SCRATCH_ROOT" 2>/dev/null || SCRATCH_ROOT="${TMPDIR:-/tmp}"
ROOT_TMP="$(mktemp -d "$SCRATCH_ROOT/notthott-loop-refresh-adapter.XXXXXX")" || exit 2
CHECKOUT="$ROOT_TMP/tree"
cleanup() {
    git -C "$REPO" worktree remove --force "$CHECKOUT" >/dev/null 2>&1 || true
    rmdir "$ROOT_TMP" 2>/dev/null || true
}
trap cleanup EXIT
if ! git -C "$REPO" worktree add --quiet --detach "$CHECKOUT" origin/main; then
    echo "loop-refresh: cannot operate — could not cut an origin/main worktree" >&2
    exit 2
fi
RUNNER="$CHECKOUT/wow-sync/schedule/loop_refresh.py"
if [ ! -f "$RUNNER" ]; then
    echo "loop-refresh: cannot operate — no runner on origin/main" >&2
    exit 2
fi
python3 "$RUNNER" --repo "$REPO" "$@"
