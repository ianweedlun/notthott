### Fixed

- Carry-forward no longer false-drifts on a legitimate update-branch merge.
  The PR-owned file list is the PR's commits since the merge base with
  mainline, not the merge base with the new head, so mainline-only files no
  longer count as PR-owned. The carried head must also be a pure update-branch
  merge — exactly two parents, first the verified head, second an ancestor of
  origin/main — so a post-verify commit, a new file, an unrelated edit, or a
  merge with a non-mainline second parent resets to `verify/pending` instead
  of being auto-merged unverified. Regression cases in
  `testing/auto_merge.py --self-test` cover a clean main-only update (forward),
  a changed PR-owned blob (drift), and harness D heads (new file, unrelated
  edit, non-mainline merge) that the merge-base fix alone would forward.