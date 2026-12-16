### Added

- **The world DB's `npcs` table now carries the client's own small Creature
  roster (owner catch 2026-12-15: "the client holds no NPC roster" was an
  overstatement — it holds a small one).** `wow_world_db_build.py`
  populates `npcs` from the pinned oracle's `Creature.csv` (179 rows at
  71427: pets, critters, specials) — id, name, title, classification,
  creature type/family, display ids — sorted, hash-verified against
  `source.json` like every other table, with a `Creature` pin in the
  build's provenance receipts. The retired KB's column shape is kept
  (min/max level, elite, zone, friendly_to, faction stay NULL — the
  client cannot answer them, honest absences), and the full world roster
  + spawns/drops/vendors remain named tier-2 absences. The read model
  surfaces all 179 (`r_npcs`, `npcs_fts`), so the wave-3 NPC page WIP has
  real rows to render.