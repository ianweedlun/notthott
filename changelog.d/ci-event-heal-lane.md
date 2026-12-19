### Added

- **The CI event-heal lane: a head that lands without runs gets CI fired
  at it, deterministically** (owner order 2026-12-18: "cards need a healthy
  pipeline"). `ci.yml` gains a `workflow_dispatch` trigger;
  `testing/ci_event_heal.py` (self-tested, no model in the loop) sweeps
  open PR heads and origin/main and dispatches CI at any same-repo head
  with zero check-runs older than a ten-minute lag — fresh pushes wait
  out normal event delay, healthy heads and fork PRs skip, a missing
  dispatch trigger refuses by name. The dispatch path is the same API
  route `gh run rerun` uses, so a healed run is real CI at the exact head
  and passes the exact-head gate on genuine evidence. A systemd user
  timer (10-minute wake, mirroring the deploy lane) drives the sweep.
  Context: 2026-12-18's event-routing degradation — pushes created zero
  workflow runs while reruns executed immediately and other repositories
  ran normally, stranding PRs whose heads had no check-runs.
