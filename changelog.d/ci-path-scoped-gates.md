### Changed

- **CI gates are path-scoped** (owner order 2026-12-17): the `contract` and
  `importer` jobs still run on every PR (they are required checks), but the
  steps inside them now apply only to what the PR touches — `data/` gates
  run on `data/` changes, site/render gates on `site/` changes, the docs
  governance audit on markdown changes. A push to main, or any change under
  `testing/` or `.github/` (the gate machinery itself), still runs
  everything.
- **A PR with no `## Premises` block is `ok`**, not `premise/review`
  (owner amendment to the PR labelling policy, R9). It relies on nothing
  named, so the premise gate has nothing to re-check; the prior-art screen
  (new Cargo deps / vendored files must record their row) still applies.
