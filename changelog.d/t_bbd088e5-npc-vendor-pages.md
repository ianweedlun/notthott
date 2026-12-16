### Added

- **NPC pages: `/npc/<id>/` — who is this, where do they stand, what do they
  drop, what do they sell, and at what price?** CAPABILITIES row 4 flips to
  `shipped`. The read model gains the `npcs` group (schema version 3): the
  roster, spawn points and npc-kind drops join the pinned polestar
  `forever-db` dataset (npc 15,310 / spawn 100,258 / npc-kind drops 36,838
  at `2026.11.2`), every row read hash-verified against the dataset's own
  `datapackage.json` declarations and stamped `Stamp::Overlay` (tier
  **server**, the same provenance class as the item page's quest-drop
  cells). Vendor stock joins the reduced EG Link vendor cache
  (`eg_quest_inputs.py --vendors` → `npc-vendors.json`, declared sha,
  build `1.60.1.71346`, 177 vendor NPCs (176 with entries) / 2,731
  entries / 1,951 costed), stamped
  `Stamp::Snapshot` (tier **snapshot**). A NULL cost renders as the named
  absence, never `0c`; an npc with no stock, no spawns or no drops says so
  by name.
- **Search rejoins the day its pages ship:** `/npc/<id>/` pages feed
  suggest and search (`SuggestKind::Npc`), so the ~15,310 roster names are
  reachable from the search box.
- Quest links join `r_quests` by giver/taker name or id, with the
  ambiguity note printed only when a name did the matching — several NPCs
  share a name, and the page says so.

### Changed

- The field matrix (`docs/data-precedence.md`) carries the npc rows:
  identity/spawns/drops are server tier from the oracle-derived world DB's
  own overlay (the 2026-12-15 CMaNGOS-retirement ruling — the old TDB-dump
  citations on `npc.spawn`/`npc.repair` are dead and re-honestly-tiered);
  vendor cells are snapshot tier. The KB's `npcs` table stays an empty named
  absence (#584); the KB answers only where the overlay is silent.
- Source register row 4 lands its verdict: the world DB is ours, derived
  from the pinned 71427 client oracle (#584); the owner-staged framing is
  retired.
