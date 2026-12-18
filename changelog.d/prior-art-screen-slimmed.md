### Changed

- **The prior-art screen is slimmed to two rules** (owner ruling
  2026-12-18: *"My goal was to stop wheel reinvention, reach for vendoring
  and forking when its helpful. Not to handcuff us."*). Search-before-build
  stays (one line in the PR body, vendoring and forking are the preferred
  outcomes, not the exception). A licence check plus one register row is
  required only when a third-party artefact lands under `vendor/` or as
  ingested data; **a new Cargo dependency is no longer a gate event**.
  `testing/premise_check.py` no longer parses Cargo diffs for added
  dependencies (the parser and its regexes are gone); the vendor trigger,
  the row-naming rule (D2) and the multi-add rule are unchanged and
  re-planted in both directions. The WoWDBDefs CC BY-SA open question and
  the candidate register rows are preserved as receipts.
  `docs/decisions/2026-12-16-prior-art-licence-screen.md` is rewritten in
  place (same path, so every cross-reference resolves); the full 2026-12-16
  text is history in git.
