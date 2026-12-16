### Added

- **The data-sync drift gate and the build-bump runbook.** A client-data
  sync used to be pin-and-refuse but manual: a new build meant
  hand-editing known pins with no machine check that everything moved
  together. `testing/data_sync_gate.py` (card t_506b2001) now compares the
  store's `source.json` — quoted in-tree by the committed pin record
  `data/importer/client-oracle/manifest.json` — against every downstream
  reference and fails naming each stale spot: the world-DB `BUILD`
  constant, the assembler's `--build` default, the per-build census files
  (`files-<build>.json`, `manifest-keys-<build>.json`,
  `census-<full-build>.json`), the wago cross-check gate's ItemSparse/Item
  row-count pins, every count-shaped literal in `testing/`, the counts in
  `docs/client-data-index.md` (its own rule, enforced the moment the doc
  lands), and the build strings in `data/AGENTS.md`, `docs/STATE.md`
  live-state lines and `docs/wdb-harvest.md`. On a host with the staged
  store the gate also proves the committed record mirrors `source.json`
  (by-reference tables exempt by their own build field); in CI the
  committed record is the truth. Fourteen planted defects die by name in
  `--self-test`; the gate is wired into CI beside the build watcher.
  `docs/data-sync.md` is the contributor-facing build-bump runbook — the
  whole chain from the watcher's `build-bump` flag to the green gate,
  with host-local staging marked `[STAGED]`.
