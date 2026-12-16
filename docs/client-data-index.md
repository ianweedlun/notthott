# Client-data index — what the oracle can and cannot answer

**Source of truth:** the pinned forge extraction at
`wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/`
(see `source.json` for per-table sha256 + row counts; `defs_commit` /
`forge_commit` name the extraction tooling). **Regenerate the counts from
`source.json`, never from this file** — this index is the map, the store is
the territory. Build: 1.60.1.71427.

## What the client data CAN populate (tier-1: client-held, reproducible)

| Exported table | Rows (71427) | Feeds |
|---|---|---|
| `Item` / `ItemSparse` | 31,984 / **19,377 named** | the item corpus (named-only filter: a page needs a name), item classes/subclasses, armor/damage profiles |
| `ItemAppearance` / `ItemModifiedAppearance` | 9,110 / 16,898 | item icons + transmog lookups |
| `ItemSet` / `ItemSetSpell` | 545 / 1,516 | set bonuses, set pages |
| `ItemClass` / `ItemSubClass` / `ItemArmor*` / `ItemDamage*` | small ref tables | item stat derivation, durability math inputs |
| `DurabilityQuality` / `DurabilityCosts` | 18 / 100 | **max-durability derivation** (the retired-CMaNGOS replacement) |
| `Spell` / `SpellName` / `SpellEffect` / `SpellReagents` / `SpellCooldowns` / `SpellFocusObject` | 32,197 / 32,197 / 43,150 / 3,299 / 4,515 / 244 | spell pages; recipes via SkillLineAbility × SpellEffect(=24) × SpellReagents |
| `SkillLine` / `SkillLineAbility` | 154 / 7,846 | professions, tradeskill pages, recipe→skill joins |
| `TotemCategory` | 28 | reagent validation (recipes needing totem items) |
| `Recipe`-derived | **2,307** (+ reagent rows) | the recipe corpus — parity with the retired CMaNGOS snapshot |
| `Creature` | **179** | a real but SMALL NPC roster — pets, critters, specials with names/titles/classification/display IDs (owner catch 2026-12-15: this table exists; "no NPC roster" was an overstatement). Full world roster is NOT here |
| `QuestV2` / `QuestXP` / `QuestFactionReward` / `QuestPOIBlob` / `QuestPOIPoint` | 6,619 / 100 / 2 / 57 / 121 | quest metadata: XP, rewards factions, map POIs — joined with quest text from the pinned polestar overlay + client quest caches |
| `Map` | 75 | zone/map pages, POI coordinates |
| `AreaTable` | 1,375 | zones/subzones, area names |
| icons/ (BLP→PNG cache) | — | the item/NPC icon pipeline (forge→BLP→PNG, `--check` gate) |

## What the client data CANNOT answer (tier-2: named absences, never guessed)

- **World NPC roster beyond the 179** — creature templates, levels, health,
  damage: server-side. (CMaNGOS's 10,118 came from emulator work, not the client.)
- **Spawns, drops, vendor stock/lists, quest-giver bindings** — server-side
  by nature; a client file never contained them.
- **NPC/quest coverage beyond what a session encounters** — the runtime
  Cache/WDB captures (`docs/wdb-harvest.md`) fill only what a play session
  touched, and per
  `2026-12-15-lab-only-rea-and-reproducible-sources-ruling.md` they are a
  **private validation tier**: they check the oracle, they never publish.
- **Server prices, economies, population data** — market snapshots come
  from the capture job (`data/market/`, `Stamp::Api`), not the client.

## Closing tier-2 gaps (the only two doctrine-legal levers)

1. Runtime captures — validation/coverage confidence only (see above).
2. Vendored community datasets, cross-validated against the oracle per the
   fit + independent validation doctrine, rendered as computed-tier
   receipts — never the source of record.

## Rule for any future "can the client answer X?" question

Check `source.json` of the pinned store first (this file second), and fix
this index in the same change when the answer is new. An absence renders
as a **named refusal** with its tier — it never becomes a guessed value.
