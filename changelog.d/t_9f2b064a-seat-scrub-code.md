### Changed

- **Seat-name scrub extended to the code, fixtures and vendor manifest.**
  The docs scrub (#605) covered `docs/` and root prose only; a cold grep
  found 24 persona-name hits still in the public tree outside it —
  comments, docstrings and one manifest `about` string across
  `data/notthott-data/src/lib.rs`, `testing/` (the gates, the fixture
  builder, the vendored-engine probe fixture and `vendor_isolated_proof`)
  and `vendor/MANIFEST.json`. All 24 renamed mechanically under the same
  glossary (the discovery seat / the verifier); card ids, commit shas and
  timestamps untouched — evidence, not innards. No hit was
  gate-asserted (none lives in asserted fixture data, only in adjacent
  commentary), so the scrub exemption list gains nothing.
  `vendor/MANIFEST.json` prose is gate-owned but not pinned — the pins
  hash the vendored files, and `vendor_gate.py` runs green (plain +
  self-test). (Card t_9f2b064a.)
