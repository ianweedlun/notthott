### Added

- **The premise gate must be proven to have run at the verified head.** A
  startup-failed workflow suite creates zero check runs, so `gh pr checks`
  omits it — from #635 onward the premise gate startup-failed on every
  `pull_request_target` event (98 runs, zero jobs) while every cold verify
  receipt truthfully read "CI green". `testing/premise_run_gate.py` reads the
  Actions runs API for the premise workflow at the head and refuses
  `premise-startup-failure`, `premise-target-blocked` (the head re-declares
  `pull_request_target`), `premise-run-missing` (no run on a tree that
  carries the handoff), `premise-run-pending`, and
  `premise-run-not-success`; an unreadable runs API is `runs-api-failed`,
  never an absent run. Absence is tolerated only for heads that predate the
  handoff, and the tolerance is printed into the receipt with its reason.
  The receipt names the premise run id + event + conclusion instead of "CI
  green". CI runs the 23 planted defects; the live read is part of the cold
  verify (`python3 testing/premise_run_gate.py --head <sha>`).
