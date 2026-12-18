### Added

- **Reset PRs heal themselves back into the merge lane** (`ci/heal-behind-lane`).
  After every push to main, the `carry-forward-on-main` job now sweeps open
  PRs carrying no `verify/pass` and runs `update-branch` on each
  (`testing/auto_merge.py heal-behind`, R10 in the PR labelling policy) —
  the manual "Update branch" click that used to restart a stranded PR's
  verify loop is gone. The sweep's only operation is the update-branch REST
  call: no arming, no labels, nothing merges; the healed PR still waits for
  a cold verify at the new head. It skips a PR whose head commit is younger
  than a 45-minute settle window (a worker may be mid-merge), and never
  touches `verify/pass` holders (the carry pass owns those), forks, drafts,
  held/superseded PRs, or `release/*` branches. A conflicting update-branch
  is logged and left for a person — resolution stays implementer-card work.
