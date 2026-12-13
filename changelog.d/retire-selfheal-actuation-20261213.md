### Removed

- **The self-heal actuation layer.** `testing/stale_card_reaper.py`,
  `testing/autonomy_runner.py` and `testing/worktree_sweep.py` are deleted,
  each an unlocked writer on shared state: the reaper wrote the board DB by
  direct SQL and defaulted to the stale pre-boards `~/.hermes/kanban.db`; the
  runner redeployed the live site, resumed crons and closed cards with no lock
  shared with the deploy tick; the sweep's `--apply` deleted worktrees with no
  lock shared with the dispatcher's workspace lifecycle. All three were named
  top risks by the blind coupling audit of 2026-12-13.

### Changed

- **The signed set is amended in the same change**: the reaper/runner CI
  self-test steps, the reaper gate lane (dated ratchet citation), the PINNED
  rows, the `stale_card_reaper.patch` adaptation, and the manifest digests for
  `gates.py`, `trust_root.py`, `cases.json`, `signed_set_check.py` and
  `ci.yml`. Docs that taught the cron fleet as procedure (`branching.md`,
  `serving.md`, `data.md`, `PROTOCOL.md`, `PLAN.md`, `CURB.md`, `SWEEP.md`,
  `CLOSED-LOOP.md`) carry scheduler/retirement notes pointing at the
  one-clock doctrine.
- **Replaced by the platform**: `hermes kanban reclaim` / `archive` for card
  cleanup; `hermes kanban gc` / `repair` and the dispatcher's
  `workspace_cleanup_*` events for workspaces. Detection stays
  (`queue_watchdog.py`, `census.py`); a finding becomes a card.
