### Added

- **Exact-head CI enforcement** (owner order 2026-12-18, improvement pick
  #1): no PR can be called green unless every check-run's `head_sha` equals
  the PR head. A new required `exact-head` job in `ci.yml` reads the PR's
  `headRefOid` and its whole check-run rollup through the GitHub API and
  refuses `stale-head-check` (a run green on a parent/older sha, or a PR
  head that moved away from the checkout), `expected-run-missing` (a run the
  checked-out tree's workflows owe at that head does not exist — the
  `premise-run-missing` lie in machine form), `expected-scope-incomplete`
  (the tree dropped a required CI job), and `check-runs-api-failed` (an
  unreadable API is a refusal, never an absent run). PR #669's false
  "Verified" receipt backed by stale-head check-runs is the defect class.
  `testing/exact_head_gate.py` derives the expected check-run set from the
  checked-out tree's own workflow files, event- and action-aware, and takes
  the head from that same checkout, so the job is head-pinned by
  construction. It grades heads and existence, not conclusions; a SKIPPED
  but completed check-run is fine (the `rescan` / `carry-forward-on-main`
  patterns on PR #676), a non-existent one is not. The `--self-test` prints
  each named refusal for the 23 planted defects, including both gate plants.
  Ruling: `docs/decisions/2026-12-18-exact-head-ci-enforcement.md`.
