### Changed

- The item-page gate's committed baseline is now the fixture build it is
  compared against in CI (build 1.60.1.71139, 76 pages, pinned by
  `site/golden/model.json`) instead of the mixed real/fixture slice. CI builds
  the fixture and compares like-for-like; the real corpus is gated in full by
  `testing/real_model_gate.py` against the model of record, including the
  precedence tier rule pointed at the real render.

### Fixed

- PR #557's contract job no longer fails on item goldens: the gate compares
  the fixture build to the fixture baseline, so a fresh "Filler Item 100"
  matches instead of the committed real-model page.
- The real-model gate now runs the precedence tier rule on the real render
  (`NOTTHOTT_PRECEDENCE_GOLDEN`), not just on the fixture baseline, so the
  shipped tree's tier naming is gated where it ships.