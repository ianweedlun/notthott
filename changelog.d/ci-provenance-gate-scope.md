### Changed

- **The data-sync drift gate is scoped to its own inputs.** The `what changed`
  step now emits a `pins` output, set by the committed pin record and its
  oracle artefacts (`data/importer/client-oracle/`), `data/AGENTS.md`, and the
  three docs whose build strings and counts the gate quotes
  (`docs/client-data-index.md`, `docs/data-sync.md`, `docs/wdb-harvest.md`).
  The drift gate step uses `pins` instead of the coarse `data` bucket. A design
  or content change under `data/` no longer has to prove data provenance; the
  gate still fires on every path that can invalidate what it reads — a build
  bump, a pin-record or quoted-doc change, a change to gate machinery
  (`testing/`, `.github/`) and every push to main.
- **The gate-scoping step's `$GITHUB_OUTPUT` writes are one grouped
  redirect**, clearing the pre-existing shellcheck SC2129 warning so
  `actionlint .github/workflows/ci.yml` is clean.
