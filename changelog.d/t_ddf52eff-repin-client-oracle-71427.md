### Changed

- **The client oracle re-pinned to `1.60.1.71427` — the live product's
  build (t_ddf52eff).** The pin had held at the KB's `1.60.1.71346` since
  t_1c332ad4; the re-pin decision was taken on a measured diff of all 26
  oracle tables re-fetched at 71427: 7 tables moved (Item, ItemSparse,
  ItemModifiedAppearance, QuestV2, Map, AreaTable, ItemSetSpell), including
  105 in-place `ItemSparse.RequiredLevel` changes (10→20 on 60
  `Craftsman's Writ` items, 10→35 on 45) where the live client now outranks
  the KB — the disagreement list is committed as
  `data/importer/client-oracle/re-pin-2026-12-14-71427.md`, and each field
  flip stays a per-field migration card. The spell-family nine stay pinned
  at the recipes corpus' own `1.60.1.71346` build, recorded by reference at
  their build. `client_oracle_fetch.py`'s `BUILD` moves to 71427;
  `client_build_watch.py`'s `PIN_BUILD` matches, so the version-service
  recording sits at the pin (`--check` reports `at the pin`, no triage
  asterisk) and `--watch` flags any further product movement by name.
  Byte-reproducibility re-verified: two independent 71427 downloads hash
  identical. `QuestPOI` re-probed at 71427: still absent (HTTP 400).
