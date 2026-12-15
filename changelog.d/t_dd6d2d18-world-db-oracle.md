### Added

- **The world DB is now ours, derived from the client-data oracle.** Per the
  owner ruling `docs/decisions/2026-12-15-retire-cmangos-world-db-ruling.md`
  (#580), `data/importer/scripts/wow_world_db_build.py` produces
  `wow_forever.db` from the pinned `wowf 1.60.1.71427` forge extraction
  (`wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/`,
  per-table sha256 verified against its `source.json`). The retired CMaNGOS
  KB and the wago.tools value corpus are gone: `items` (19,377 client-named
  rows), `db2_spells` (32,184), `db2_skill_lines` (154), `db2_item_sets`
  (545), `recipes` (2,307) and `recipe_reagents` (7,956) are all derived from
  our own extraction, each row stamped `source=client-oracle@1.60.1.71427`
  and `build=1.60.1.71427`, with `meta` receipts naming every oracle pin. The
  spell-family nine, previously pinned by reference at 71346, are re-pinned
  from the 71427 extraction (ItemSet's 71427 bytes are sha-identical to
  71346's, so the re-pin is provenance-honest). The read model rebuilds from
  this DB and stamps `build = 1.60.1.71427`, which is what unblocks the live
  deploy (t_7f06ed32).

### Changed

- `npcs`, `quests`, and `item_sources` are now empty tables: the client holds
  no world NPC roster, no quest-template rows, and no drop/vendor/spawn table,
  so these tier-2 fields render as named absences rather than CMaNGOS values.
  Quests keep flowing from the separately-pinned polestar merge + client quest
  caches, and quest-only drops from the pinned polestar overlay — neither is
  CMaNGOS. Item stats amounts, damage, armor and DPS stay NULL (the client
  carries stat slots but not the amounts; the amount curves are not exported).
  `item.max_durability` keeps the stale tier-2 extract with the #575
  replacement-pending note, unchanged.

- `data/importer/scripts/wow_corpus_build.py` is superseded by the new world-DB
  builder (it produced the same nine tables from wago.tools at 71346); the new
  producer reads the oracle store directly and folds the corpus derivation in.
