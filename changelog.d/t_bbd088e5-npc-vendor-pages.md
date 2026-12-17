### Added

- **NPC pages: `/npc/<id>/` — who is this, where do they stand, what do they
  drop, what do they sell, and at what price?** CAPABILITIES row 4 flips to
  `shipped`. The read model gains the `npcs` group (schema version 4): the
  roster, spawn points and npc-kind drops join the pinned polestar
  `forever-db` dataset (npc 15,310 / spawn 100,258 / npc-kind drops 36,838
  at `2026.11.2`), every row read hash-verified against the dataset's own
  `datapackage.json` declarations and stamped `Stamp::Overlay` (tier
  **server**, the same provenance class as the item page's quest-drop
  cells). Vendor stock joins the EG Link 1.60.1.71346 vendor snapshot
  (`wow-sync/databases/eg-link-output-wowf/data/wowf/1.60.1.71346/vendors.json`,
  declared sha, 177 vendor NPCs (176 with entries) / 2,731 entries /
  1,951 with a copper price / 2,113 per-standing price rows), stamped
  `Stamp::Snapshot` (tier **snapshot**). The file carries per-standing
  `costs` maps, `bartered`, `costItems`, `limited`/`stockMax` and explicit
  absence objects; the read model keeps each standing as its own row
  (`r_npc_vendor_price`, `r_npc_vendor_bartered`, `r_npc_vendor_cost_item`),
  so a standing with no recorded price is a named absence, never `0c`. An
  npc with no stock, no spawns or no drops says so by name.
- **Search rejoins the day its pages ship:** `/npc/<id>/` pages feed
  suggest and search (`SuggestKind::Npc`), so the ~15,310 roster names are
  reachable from the search box.
- Quest links join `r_quests` by giver/taker name or id, with the
  ambiguity note printed only when a name did the matching — several NPCs
  share a name, and the page says so.

### Changed

- The field matrix (`docs/data-precedence.md`) carries the npc rows:
  identity is server tier — the polestar overlay's roster for the 15,310
  shared ids and the repo's own 71427 world DB for the four world-only ids
  (61544, 121295, 130357, 262224); spawns and npc-kind drops are server
  tier from the polestar overlay's `spawn.jsonl` / `item_source.jsonl`
  (the world DB has no spawn or vendor table and 0 `item_sources` rows, so
  it answers none of those three); vendor cells are snapshot tier from the
  EG Link 1.60.1.71346 snapshot. The KB's `npcs` table stays an empty named
  absence (#584); the KB answers only where the overlay is silent.
- Source register row 4 lands its verdict: the world DB is ours, derived
  from the pinned 71427 client oracle (#584); the owner-staged framing is
  retired.
