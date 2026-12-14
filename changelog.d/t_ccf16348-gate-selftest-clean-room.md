### Fixed

- **A gate self-test can no longer be flipped by leftover state — its
  plants are clean-roomed.** Observed during the #539 merge: a batched
  `page_gate.py --self-test` run died mid-plant, and the interrupted
  run's residue flipped the next run's verdict (a false red — the cheap
  version of the expensive failure). Three mechanisms closed in
  `testing/page_gate.py` and `testing/item_page_gate.py`:
  (1) the `--from-self-test` subprocesses no longer read a shared fixed
  scratch path — each self-test run builds its fixture in a root unique
  to the run and names it in the environment, so two runs (or a dead
  run's orphans) can never share or reuse a tree, and a killed run can
  only leave an unreferenced scratch dir;
  (2) the item gate's goldens plant no longer writes the committed
  `site/golden/` — the subprocess verifies against the run's own scratch
  copy, so an interrupted plant leaves zero residue in the working tree
  (the cross-gate flip is dead: a tampered-golden residue made the plain
  `page_gate.py` verdict a false red);
  (3) every self-test runs its baseline green BEFORE any plant and
  refuses by name — `stale-plant-residue` — if the freshly rendered tree
  is already red, instead of misreporting a verdict about leftover state
  as a verdict about its own plants; the plant/verify cycle is
  idempotent (restore-before-plant and restore-after, plus a `finally`
  that restores every mutated surface and removes the run's root).
  Reproduced and verified: SIGKILL mid-plant at three points in the run
  leaves the working tree untouched and the immediate re-run green;
  concurrent same-gate self-tests (which died 3/3 in the shared-path
  race) now both pass; interleaved item/page self-tests pass; a
  pre-planted fixture is refused by name, never misreported.
