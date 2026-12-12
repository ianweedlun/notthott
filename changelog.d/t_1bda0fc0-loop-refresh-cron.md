### Fixed

- **The pulse artefact now stays fresh on `main`, by a job that is actually
  scheduled.** `wow-site/data/loop.json` is refused by
  `testing/site_gates.py`'s `pulse-page` case once it is 24 hours old, and when
  it aged past that bound the whole chat lane went red for every PR (#344
  was the human rebuild). The mechanism meant to prevent that —
  `~/.hermes/scripts/notthott-loop-refresh.sh` — ran in no cron job, committed
  into whatever branch the shared checkout happened to hold, and excused
  itself from opening a PR with a `UI_FENCE` claim that the owner ruling of
  2026-12-08 had already removed (#345). The unit is now tracked here:
  `loop_refresh.py` cuts a worktree from `origin/main`, rebuilds with
  `testing/loop_export.py`, refuses to push unless `pulse-page` is green at
  the new bytes, opens a `lane/repair-pulse-*` PR whose body passes
  `testing/pr_preflight.py`, and leaves the merge to the land tick;
  `notthott-loop-refresh.sh` is the in-tree source of the installed cron
  adapter, registered as `hermes cron` job `notthott loop refresh`.
  `test_loop_refresh.py` pins the regression: the shared checkout's branch and
  uncommitted work survive a full tick, and the pushed commit's parent is
  `origin/main`.
