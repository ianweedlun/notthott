### Changed

- **The client oracle's tier-1 pins move from the wago.tools cache to this
  repository's own forge extraction (t_5a93f6c6).**
  `data/importer/client-oracle/manifest.json` now pins the 26 oracle tables
  to `wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/`
  via that extraction's `source.json`, and records the wago pins under
  `cross_check.wago` (26, hash-verified) with the reconcile summary
  (17 byte-identical, 9 wago-only divergences, 0 changed rows, 0 ours-only).
  The spell-family nine stay by reference at the recipes corpus' own
  `1.60.1.71346` build. `data/importer/scripts/client_oracle_fetch.py` gains
  `--verify-pins`, which re-hashes every pin and fails by name on a tier-1
  pin that leaves `client-tables/<build>/` or a cross-check pin that drifts.
  The renderer's client-table stamps now quote
  `client-tables/<build>/<Table>` instead of `client-oracle/...`, so no
  rendered stamp carries a wago sha. `testing/precedence_gate.py` retargets
  its client-stamp rules and plants to the extraction; the
  `client-tables/<build>/` source is the accepted shape.
  Row counts differ from wago only in the 9 TACT-encrypted tables
  (e.g. ItemSparse 19,377 ours vs 19,466 wago, 89 wago-only rows, 0
  changed, 0 ours-only), each named in the committed reconcile.
  `docs/data-precedence.md` and the oracle ruling record the end state:
  tier 1 is the extraction, wago stays the hash-verified cross-check tier,
  and wago is not deleted.
