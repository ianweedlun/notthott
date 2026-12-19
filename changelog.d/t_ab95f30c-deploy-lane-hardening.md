### Added

- `site/serve/deploy_bleeding_edge.py` — records a lane version and target
  class (`main` vs `pr-head`) in `served.json`; asserts the checked-out
  `HEAD` equals the resolved target before building; asserts the served
  stamp sha/lane/target before and after live verify. A mismatch refuses
  and rolls back to the previous tree/stamp.
  - `checkout` now refuses tracked changes **and** untracked inputs outside
    the lane-allowlist (operator changelog fragment and named host
    outputs/caches); allowed untracked paths do not block the lane.
- `testing/deploy_lane_gate.py` — self-test with fake `git`/`read_stamp`
  seams for the exact-head, dirty-checkout, stamp sha/lane/target, and
  missing-stamp paths.
- `ci.yml` — runs the deploy-lane helper self-test.
- `.github/workflows/heal-behind.yml` — every 15 minutes (plus manual
  dispatch), runs `testing/auto_merge.py heal-behind` to call
  `gh pr update-branch` on open, non-release, non-held PRs that fell
  behind main. It never arms, labels, or merges; the new head re-runs CI
  and the verify lane re-decides. Skips `verify/pass`, drafts, forks,
  held/superseded PRs, and `release/*` branches (owner word required).

### Changed

- `gates()` comment now records that `real_model_gate` carries
  `item_page_gate`, `page_gate` (with the report when present), and
  `precedence_gate`; market is separate and conditional.