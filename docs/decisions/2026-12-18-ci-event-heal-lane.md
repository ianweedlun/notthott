# CI event-heal lane

**Status:** project rule. Source: recorded owner decision, 2026-12-18
("pipeline fixes need to continue in this session; cards need a healthy
pipeline").

## The rule

The merge lane requires real CI at the PR head (the exact-head gate,
`e55b19f145`). GitHub's event routing for this repo can drop push and
pull_request events while run execution stays healthy — observed
2026-12-18: pushes after 19:04Z created zero workflow runs, `gh run rerun`
executed immediately at the original head, other repositories ran
normally. An event drop strands every open PR: no runs, no check-runs, no
merge.

The bridge is mechanical, not manual:

1. **`ci.yml` carries a `workflow_dispatch` trigger.** Dispatch creates
   runs through the API — the same path rerun uses — independent of the
   flapping webhook routing.
2. **`testing/ci_event_heal.py`** (deterministic, no model; self-tested)
   sweeps every open PR head and origin/main once per timer tick: a
   same-repo head with zero check-runs at its sha, whose own head commit
   is older than ten minutes, gets `gh workflow run ci.yml --ref <branch>`.
   Fresh pushes
   wait out the lag; healthy heads and fork PRs are skipped; a missing
   dispatch trigger refuses by name (`no-dispatch-trigger`).
3. **A systemd user timer** (10-minute cadence; install is a **host-side
   step that happens after this PR merges** — the units ship in-tree under
   `testing/systemd/`, and until `systemctl --user enable --now
   notthott-ci-heal.timer` runs on the host the timer is absent, exactly
   like the deploy lane's units before their install; mirroring the deploy
   lane's pattern) wakes the sweep. The timer only supplies the wake; the
   script compares state and exits silently when nothing needs healing.

## Honesty properties

- A dispatched run is real CI at the exact head: the check-runs carry
  the head sha, so the exact-head gate passes on genuine evidence.
- The heal never fires within the normal event-delay window — it is a
  bridge for dropped events, not a replacement for event delivery.
- `gh run rerun` of an existing run at a PR head is the same class of
  evidence and needs no heal; the heal covers heads with no runs at all.
