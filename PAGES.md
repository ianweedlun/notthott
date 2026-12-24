# PAGES.md — Page-type census and ranked roadmap

Status: research brief only (no code changed, `PLAN.md` not edited). Date: 2026-12-22.
Measured against the pinned private data on disk:

- Client export: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (156,950,528 bytes; 1,165 tables; 623 with ≥1 row, 542 empty).
- World layer: `/home/ian/notthott-data/world-questie-5a68449a377a.sqlite` (`world:questie`, commit `5a68449a377a079b5266ded5ce8bcc132586de17`, target build `1.60.1.69893`; 4,244 quests / 10,119 NPCs / 6,645 objects / 14,889 items / 4,803 relations; 0 skipped).
- Demand inputs: `toolkit/validation/ask-eval-02.csv` (93 rows), `ask-eval-03.csv` (9), `ask-eval-04.csv` (14), `QA-UX-ROUND-01..04.md`, `docs/evidence/QUEST-SLICE-BRIEF.md`, `PLAN.md`, `docs/evidence/ASK-ENGINE-SPIKE-SPEC.md`.
- Every number below was counted from those two SQLite files (or the named CSV/MD), not copied from the task card or from prior reports. Where a task-card number differs, the measured number is used and noted.

> **Note on the word "padlocked":** no occurrence of that term exists in the repo or in the two databases. This census reads it as *every populated table in the pinned export*: all 1,165 tables were row-counted and inspected; 147 populated tables have both an ID column and a name/title/description column (Appendix A). The remaining 476 populated tables are join/config/asset tables without a label column.

---

## 0. Answer in one paragraph

The site can honestly return **five entity kinds today or in flight** — items, spells (live), quests, NPCs, objects (cards filed, quest part 1 landed in code per `PLAN.md` §15). The data supports **three more page types next**: **zones** (99/100 world zone IDs resolve in client `AreaTable`; 3,260 quests, 7,520 NPCs, 4,896 objects already carry zone IDs and every quest/NPC/object page must currently print a raw `zone 10`), **item sets** (545 named sets; 237/541 have every member name resolvable; 304 have item IDs in `Item` but no member name in either layer), and **dungeons/encounters** (403 named encounters across 50 maps, 49/50 maps resolve, 272/403 boss names match a world NPC name). **Wave 3** is factions (253 names, but only 25 factions linked from items and no world link), skills/professions (154 names; 130 link to 7,854 spell-ability rows), mounts (144 names, mixed residue), and area POIs (372, fold into zones). **Achievements are not shippable**: 493 named rows exist but nothing in the live-content layers references them and the table carries modern-statistics shape — *client residue, unverified*. Loot tables, vendor inventories, typed quest rewards, character/armory data, and interactive maps have **no honest data**, so they are on the explicit "will NOT have" list.

---

## 1. Method and terms

**Layers** follow `PLAN.md` §5: `client` = pinned client export; `world` = QuestieDB Forever import; `derived` = computed by us from named inputs (reverse lookups, counts, name matching); `api` is not wired.

**Named vs unnamed**: for a string field, `""` is an empty-but-present value; `NULL` is missing. "Named" below means a non-whitespace name/title/display value is present. For joined rows, "named" means the member's name resolves in at least one named layer (`client:ItemSparse.Display_lang` or `world:items.name`) — not that a name was guessed.

**Status vocabulary**:

- **live** — page and API already exist in `toolkit/notthott/server.py`.
- **carded** — Wave-1 acceptance criteria exist in `docs/evidence/QUEST-SLICE-BRIEF.md` and a board card is filed.
- **grounded** — every core field is backed by a measured layer/src, with a join to live content, and honest missing states are known.
- **client residue — unverified** — rows exist in the client export only; nothing in the world layer or a verified live-content record references them, and we have no live server/API oracle. This is a warning, not a deletion: the 1.60.1 client is a modern-format client whose `ItemSparse.ExpansionID` is `0` for 25,282 of 25,300 rows (the other 18 are `-3`), so "retail-shaped" does not by itself prove dead. A table is **verified** when (a) the live 1.60.1.71542 client UI exposes the surface, or (b) a world-layer item/quest/NPC/object or another verified record references its IDs, or (c) an official 1.60.1 oracle contains it. None of (a)–(c) exists in this spike for the flagged tables.

---

## 2. Entity-table scan

### 2.1 Scan result

| Scope | Count |
| --- | ---: |
| Tables in pinned client export | 1,165 |
| Populated (≥1 row) | 623 |
| Empty | 542 |
| Populated tables with an ID + a name/title/description column | 147 |
| Populated tables without a label column (join/config/asset metadata) | 476 |

The full 147-row entity-bearing scan (table, row count, ID column, label columns) is Appendix A. Reproduce with `sqlite_master` + `PRAGMA table_info` + `SELECT count(*)`; the working scan CSV stayed in this task's scratch workspace and was not committed.

### 2.2 Known named tables, measured

Client export (all counts measured on `wowf-1.60.1.71542.sqlite`):

| Table | Rows | ID col | Name/label col | Named / unnamed | What it is | Status for pages |
| --- | ---: | --- | --- | --- | --- | --- |
| `SpellName` | 33,191 | `ID` | `Name_lang` | 33,178 / 13 | spell names | **live** (with `Spell` 33,188; 3 name-only rows, 0 spells without a name) |
| `Spell` | 33,188 | `ID` | *(no name)* — `NameSubtext_lang`, `Description_lang`, `AuraDescription_lang` | — | spell text; 18,371 rows have a non-empty description (14,817 empty) | **live** |
| `Item` | 32,080 | `ID` | *(no name)* | — | item anchors/class/enums/icon | **live** backing |
| `ItemSparse` | 25,300 | `ID` | `Display_lang` | 25,300 / 0 | item name/level/quality/required level/description (4,979 non-empty descriptions) | **live** backing |
| `ItemSearchName` | 12,013 | `ID` | `Display_lang` | 12,013 / 0 | modern search-name subset; all 12,013 are also in `ItemSparse` | support table, not a page |
| `GameObjects` | 1,526 | `ID` | `Name_lang` | 1,421 / 105 | client object anchors/names | **carded** Wave 1 (world `objects` 6,645 is primary) |
| `AreaTable` | 1,421 | `ID` | `ZoneName` (internal), `AreaName_lang` (localized) | 1,421 / 0 | zones/subzones | **Wave 2** candidate |
| `ItemSet` | 545 | `ID` | `Name_lang` | 545 / 0 | item sets | **Wave 2** candidate |
| `Achievement` | 493 | `ID` | `Title_lang`, `Description_lang` | 493 / 0 | achievements/statistics | **client residue — unverified** |
| `DungeonEncounter` | 403 | `ID` | `Name_lang` | 403 / 0 | instance encounters/bosses | **Wave 2** candidate |
| `AreaPOI` | 372 | `ID` | `Name_lang`, `Description_lang` | 372 / 0 (150 have a description) | named locations | Wave 3 / attach to zones |
| `SpellCategory` | 270 | `ID` | `Name_lang` | 270 / 0 | spell categories | facet, not a page |
| `Faction` | 253 | `ID` | `Name_lang`, `Description_lang` | 253 / 0 (59 have a description) | factions | Wave 3 candidate |
| `Creature` | 190 | `ID` | `Name_lang`, `NameAlt_lang`, `Title_lang` | 190 / 0 | client creature anchors (137 are `CreatureType` 12 = beasts/pets) | not a page (world `npcs` is the NPC page) |
| `SkillLine` | 154 | `ID` | `DisplayName_lang` | 154 / 0 | skills/professions/specs/pet skills | Wave 3 candidate |
| `Mount` | 144 | `ID` | `Name_lang`, `Description_lang` | 144 / 0 | mounts | **client residue — unverified** (mixed; see §2.3) |
| `TaxiNodes` | 101 | `ID` | `Name_lang` | 101 / 0 | taxi nodes | not a page |
| `Map` | 81 | `ID` | `MapName_lang` | 81 / 0 | maps/instances (43 dungeon, 15 raid, 5 type 3, 18 type 0) | dungeon/zone backing |
| `CharTitles` | 41 | `ID` | `Name_lang`, `Name1_lang` | 41 / 0 | player titles | **client residue — unverified**, not a page |
| `QuestSort` | 39 | `ID` | `SortName_lang` | 39 / 0 | quest-sort pseudo-zones (class/profession/seasonal) | zone variant |
| `ChrClasses` | 9 | `ID` | `Name_lang` | 9 / 0 | 9 vanilla classes | not a page yet |
| `ChrRaces` | 58 | `ID` | `Name_lang` | 58 / 0 | 8 vanilla + many modern races (Dracthyr, Earthen, Haranir…) | **client residue — unverified** |
| `Talent` | 432 | `ID` | `Description_lang` | 0 / 432 (all descriptions empty) | talent rows (ClassID 0 for all; `SpellID` has 1 distinct value, 0 resolve; `SpellRank_0..6` resolve 518 distinct spell names) | **client residue — unverified**, not a page |
| `TalentTab` | 27 | `ID` | `Name_lang` | 27 / 0 | 3 tabs × 9 `ClassMask` values | backing for talents only |
| `SkillLineAbility` | 7,854 | `ID` | — | — | skill → spell links (7,390 distinct spells; 6,269 resolve `SpellName`; 130 skill lines) | join table |
| `ItemEffect` | 12,727 | `ID` | — | — | item → spell links (7,118 distinct `SpellID` resolve `SpellName`; 1,162 distinct item IDs resolve `Item`) | join table |
| `Criteria` / `CriteriaTree` | 3,413 / 6,799 | `ID` | `Description_lang` (tree) | 6,799 / 0 | achievement criteria | backing for unverified achievements |

World layer (measured on `world-questie-5a68449a377a.sqlite`; card numbers matched):

| Table | Rows | ID | Name/zone fields | Named / unnamed | Notes |
| --- | ---: | --- | --- | --- | --- |
| `quests` | 4,244 | `id` | `title` | 4,244 / 0 | zone: 3,260 positive (91 distinct), 983 negative (29 distinct `QuestSort`), 1 NULL; `objective_text`/`description` NULL for 592 |
| `npcs` | 10,119 | `id` | `name`, `zone`, `level`, `spawns` | 10,118 / 1 | zone 0 for 2,599; spawns NULL for 2,599 |
| `objects` | 6,645 | `id` | `name`, `zone`, `spawns`, `quest_ids` | 6,565 / 80 | zone 0 for 1,749; spawns NULL for 1,749 |
| `items` | 14,889 | `id` | `name`, `quest_ids` | 14,889 / 0 | 2,138 rows have non-empty `quest_ids`; 14,874 in client `Item`, 14,207 in `ItemSparse` |
| `quest_relations` | 4,803 | — | `quest_id`, `relation_type`, `related_quest_id` | — | spans 3,000 quests; 7 relation types |

**Item-name coverage fact that matters for set pages:** client `Item` has 32,080 IDs; 6,780 lack an `ItemSparse` row (no client name). Of those, 667 get a name from world `items`; **6,113 `Item` IDs have no name in either layer**. Also, `ItemSet` members resolve in `Item` for 3,141/3,141 slots, but only 1,185 slots resolve in `ItemSparse` and 741 in world `items`.

### 2.3 Doubtful tables — "client residue — unverified"

Flagged because they are client-only and have no verified live-content cross-reference in the spike:

| Table | Rows | Why doubtful | What would verify it |
| --- | ---: | --- | --- |
| `Achievement` (+ `Achievement_Category`, `Criteria`, `CriteriaTree`) | 493 (56 categories, 3,413 criteria, 6,799 tree rows) | No world-layer or item/quest/spell reference; 493/493 `Instance_ID` non-zero; 493 categories resolve to 53 categories; 491/493 `Criteria_tree` resolve; titles are vanilla-era battleground/statistics rows (e.g. "Deaths from Drek'Thar", "Darkspear Islands flags captured") but nothing proves this build's UI exposes achievements | live client UI at 1.60.1.71542; an official 1.60.1 API/DB oracle; owner confirmation from the live game |
| `Mount` | 144 | Names are a mix of vanilla-like ("Brown Horse", 139/144 `SourceSpellID` resolve `SpellName`) and modern-looking IDs/names (IDs 3128–3169: "Green Druid Moose Mount", "Spectral Wolf Pack"); no world link | live UI / source-item or vendor record in the live game; `SourceSpellID` to a verified spell only proves the spell row exists, not that the mount is obtainable |
| `ChrRaces` | 58 | Only 8 vanilla races; 50 modern race/creature rows (Dracthyr, Earthen, Haranir, skyriding drakes) | same as above; or restrict to `ID` 1–8 with a provenance caveat |
| `Talent` / `TalentTab` | 432 / 27 | All 432 descriptions empty; `ClassID` 0 for all; `SpellID` unresolved; only `SpellRank_0..6` resolve 518 spell names — table looks retained by the modern client | live talent UI / official 1.60.1 talent data |
| `CharTitles` | 41 | Player titles; no reference from quests/NPCs/items in our layers | live UI / achievement or quest reward links |
| `Transmog*`, `Covenant`, `RenownRewards`, `LFGDungeons`, `BattlePetSpecies`, `GroupFinder*`, `ManifestInterfaceData`, `Ui*` tables | see Appendix A | Retail/UI infrastructure shape; no content-page demand | live UI only; not candidates |

Everything else in Appendix A that is not named here is either a live-data backing table (item/spell/world) or a numeric/config table with no page surface.

---

## 3. Candidate page types

URL shapes extend the existing plural-noun pattern (`/items/{id}`, `/spells/{id}`, `/quests/{id}`, `/npcs/{id}`, `/objects/{id}`; JSON under `/api/v1/...`). Proposed shapes are suggestions for the cards, not existing routes.

| Page type | URL shape (proposed) | Entities | Layers | Core fields available | Core fields not available | Named vs unnamed | Join evidence | Roadmap |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **Item** | `/items/{id}` | 32,080 `Item`; 25,300 `ItemSparse` | client + derived | name, quality, item level, required level, class/subclass (decoded via 17 `ItemClass` / 100 `ItemSubClass`), inventory type, sell/buy price, icon FDID, description (4,979 non-empty), item→spell links (`ItemEffect`: 7,118 spell refs across 1,162 items) | stats/sockets formulas, drop source, vendor, quest reward typing; 6,780 `Item` rows have no `ItemSparse` (667 recover a name from world `items`; 6,113 have none) | 25,300 named / 0 empty in `ItemSparse`; 6,780 `Item` IDs lack `ItemSparse`, and 6,113 `Item` IDs have no name in either layer | `ItemEffect.ID`/`SpellID`; `ItemSet` slots; `ItemSparse.StartQuestID` (560 distinct IDs, 206 in world `quests`) | **live** |
| **Spell** | `/spells/{id}` | 33,188 `Spell`; 33,191 `SpellName` | client | name, subtext, description (18,371 non-empty), aura description | cast time, cooldown, range, school, icon (no spell-icon column/table in this export) | 33,178 named / 13 empty in `SpellName` | `SkillLineAbility.Spell` (7,390 spells), `ItemEffect.SpellID`, `Mount.SourceSpellID` | **live** |
| **Quest** | `/quests/{id}` | 4,244 world; 6,715 `QuestV2` client IDs (3,535 matched, 709 world-only, 3,180 client-only) | world + client + derived | title, level, `zone_id`/`zone_kind`, objective/description (592 NULL), givers/finishers, related quests (4,803 rows/7 types), linked items (untyped), `in_client_questv2` | typed rewards, structured objectives, zone name (raw ID in v1 per brief) | 4,244 / 0 (world); client-only IDs have no world name | giver/finisher → `npcs`/`objects`/`items`; 0 dangling refs; zone → `AreaTable` 3,260/3,260 positive IDs + `QuestSort` 983/983 negative | **carded** Wave 1 (`t_b09212cf`; part 1 landed) |
| **NPC** | `/npcs/{id}` | 10,119 world; 190 `Creature` (86 matched, 104 client-only) | world + client + derived | name, `client_name`, `name_conflict`, level, zone, spawn summary (point count + zone IDs), gives/finishes quests | loot, vendor inventory, faction/reputation, quest flags beyond reverse lookups, coordinates/map | 10,118 / 1 empty; 10,033 world-only; 1 name conflict (7559) | reverse `quests.giver_npcs`/`finisher_npcs`; `Creature.Name_lang` 86 matches | **carded** Wave 1 (`t_3f2f36ef`, gated) |
| **Object** | `/objects/{id}` | 6,645 world; 1,526 `GameObjects` (642 matched, 884 client-only) | world + client + derived | name, `client_name`, `name_conflict`, zone, spawn summary, linked quests (role starts/ends) | loot/pickpocket, coordinates, icon, respawn timers | 6,565 / 80 empty; 6,003 world-only; 1 conflict (165558) | reverse `objects.quest_ids` vs quest-side `starts[1]`/`ends[1]` (0 mismatch); `GameObjects.Name_lang` 642 matches | **carded** Wave 1 |
| **Zone / area** | `/zones/{id}` (plus QuestSort variant) | 1,421 `AreaTable`; 99/100 positive world zone IDs resolve; 91 quest, 77 NPC, 74 object distinct zone IDs; 1,321 areas have no world content | client + world (content lists) + derived | `AreaName_lang` (localized), internal `ZoneName`, parent/children via `ParentAreaID` (no orphan parents), `ContinentID` (75 distinct; 68 resolve `Map`), `ExplorationLevel` (706 > 0), `FactionGroupMask`; content lists: 3,260 quests / 7,520 NPCs / 4,896 objects | map geometry, coordinates, travel/path data, POI completeness (only 177 `AreaPOI` rows have `AreaID>0`) | 1,421 / 0 named; 80 top-level + 19 subzones referenced by world data | 91/91 quest positive zone IDs resolve; 76/77 NPC zone IDs (missing 1585); 73/74 object zone IDs (missing 1585); 29 negative quest zones resolve `QuestSort` (983 quests) | **Wave 2 (first)**; existing gated card `t_3d898332` |
| **Item set** | `/item-sets/{id}` | 545 `ItemSet`; 541 have item slots (4 have none); 3,141 total slots | client `ItemSet` + client `ItemSparse`/`Item` + world `items` (names) + derived | set name, member item IDs, member names, required skill/rank (`RequiredSkill`, `RequiredSkillRank`), 1,185/3,141 slots have client names, 741/3,141 world names | set bonus text (not stored as text in `ItemSet`; only `SetFlags`), member stats; 304/541 sets have **no** member name in either layer | 545/545 sets named; 237/541 sets fully nameable (106 in both name layers, 107 `ItemSparse`-only, 24 world-only; 0 partial); 304 sets have zero named members | slots → `Item` 3,141/3,141; `ItemSparse.ItemSet` references only 213 sets; `ItemSparse.ItemSet` ↔ `ItemSet.ID` resolves 213/213; world item name lookup is a derived union | **Wave 2** (partial by data) |
| **Dungeon / encounter** | `/dungeons/{mapId}` (or `/instances/{mapId}`) | 81 `Map`; 403 `DungeonEncounter`; 50 distinct encounter `MapID`s; 49/50 resolve `Map` (3002 missing); map 0 = "Eastern Kingdoms" | client + derived (+ world NPC name match) | `MapName_lang`, `InstanceType` (43 dungeon, 15 raid, 5 type 3, 18 type 0), encounter list (403 named), boss→NPC name match 272/403 | loot tables, level ranges, descriptions, player counts, difficulty semantics (363/403 are `DifficultyID` 0), coordinates | 403/403 named | `DungeonEncounter.MapID` → `Map.ID` 49/50; `DungeonEncounter.Name_lang` matches a world `npcs.name` for 272/403; includes custom Forever instances (Scarlet Enclave, Karazhan Crypts, Nightmare Grove, Hyjal Summit, The Shaper's Terrace, …) | **Wave 2 (third)** |
| **Faction** | `/factions/{id}` | 253 `Faction` | client only + derived | name, description (59 non-empty), `ReputationIndex` (74 > 0 = reputation factions), parent faction (24), `ReputationBase`/`ReputationMax`, `FactionTemplate` memberships (454 rows, 210 factions), 25 factions referenced by `ItemSparse.MinFactionID` (521 rows) | quest reputation rewards (client `QuestFactionReward` is 2 difficulty-keyed rows, not quest-keyed; world layer has no faction field); NPC affiliations; cross-faction relations beyond `FactionTemplate` | 253/253 named; 12 internal PLAYER/Creature/Monster rows | `ItemSparse.MinFactionID` → 521 rows / 25 factions; `FactionTemplate.Faction` → 210 distinct; 1 `Achievement.Faction`; 0 `DungeonEncounter.Faction` resolve | **Wave 3** |
| **Skill / profession** | `/skills/{id}` | 154 `SkillLine`; 130 have `SkillLineAbility` rows; 7,854 ability rows; 7,390 distinct spells (6,269 resolve `SpellName`) | client + derived | name, display/horde names, category (0/6/7/8/9/10/11/12), spell list with ranks | trainers, recipes, profession leveling paths, world links; `TradeSkillItem` has only `ID`/`ItemLevel` (3,260 rows) and no skill link | 154/154 named; 24 skill lines have no ability rows | `SkillLineAbility.SkillLine` → 130/154 skill lines; `Skill` → `SpellName` 6,269 distinct | **Wave 3** |
| **Mount** | `/mounts/{id}` | 144 `Mount` | client only | name, description, `SourceSpellID` (139/144 resolve `SpellName`), `SourceTypeEnum` | source item/vendor, faction, drop; live-availability in 1.60.1 | 144/144 named | `SourceSpellID` → `SpellName` 139/144 (presence only; not obtainability) | **Wave 3 only after verification**; currently **client residue — unverified** |
| **Area POI** | `/pois/{id}` or attach to `/zones/{id}` | 372 `AreaPOI` | client + derived | name, description (150 non-empty), position (`Pos_0..2`), `AreaID` (177 rows > 0; 111 distinct resolve `AreaTable`; 79 zero; 116 negative), flags/type | area linkage for the 79 zero and 116 negative rows; no screenshots/maps | 372/372 named | `AreaPOI.AreaID` → `AreaTable` 111 distinct | Wave 3; attach to zones, not a standalone front door |
| **Achievement** | `/achievements/{id}` | 493 `Achievement`; 56 categories; 3,413 `Criteria`; 6,799 `CriteriaTree` | client only | title, description, points, category (493/493 resolve 53 categories), criteria tree (491/493 resolve) | live-availability in 1.60.1; world link; completion data; achievement→reward item (491/493 `Faction` non-zero does not resolve to `Faction`) | 493/493 named | none to world/items/quests/NPCs | **will NOT have** until verified (client residue — unverified) |
| **Class / race / talent** | `/classes/{id}` … | 9 `ChrClasses`; 58 `ChrRaces`; 27 `TalentTab`; 432 `Talent` | client only | class names (9); talent tab names (27) and `ClassMask` (9 masks); `SpellRank_0..6` resolve 518 spell names | talent descriptions (0/432 non-empty), `ClassID` (all 0), `SpellID` (unresolved), race list is mostly modern residue | classes 9/9 named; races 58/58 named but mostly unverified; talents 0/432 described | `SkillLine` overlaps specs ("Frost", "Fire", "Arms"…) but no class FK | **will NOT have** for now (client residue — unverified; no measured demand) |
| **Spell category** | not a page | 270 `SpellCategory` | client | name, `MaxCharges`, `ChargeRecoveryTime`; 60 categories used by 1,237 `ItemEffect` rows | nothing page-worthy | 270/270 named | `ItemEffect.SpellCategoryID` → 60 distinct resolving categories | facet only; **will NOT have** a page |
| **Taxi node** | not a page | 101 `TaxiNodes`, 328 `TaxiPath` | client | name, position, `ContinentID` (0: 51, 1: 47, 30: 2, 2991: 1), 90 nodes have a path | NPC/flight-master linkage, map | 101/101 named | `TaxiPath.From/ToTaxiNode` → 90/101 nodes | not a page; **will NOT have** |
| **Creature (client)** | not a separate page | 190 `Creature` | client | name, classification, type/family; 86 match world `npcs`; 104 client-only; 137 are type 12 (beasts/pets) | everything else | 190/190 named | `Creature.ID` ∩ world `npcs.id` = 86 | **will NOT have** a separate page; used as `client_name` on NPC pages |
| **Player title** | not a page | 41 `CharTitles` | client only | name pattern | source/reward linkage | 41/41 named | none | **will NOT have** (client residue — unverified, no demand) |

**Join-evidence highlights (the answers to "does X join Y?"):**

- **AreaTable ↔ world zone IDs**: 91/91 distinct positive quest zone IDs resolve; 76/77 NPC zone IDs resolve; 73/74 object zone IDs resolve; the one unresolvable ID in both is **1585**. Negative quest zones: 983 quests / 29 distinct IDs, all 29 resolve `QuestSort` (e.g. −81 Warrior 72 quests, −61 Warlock 94, −365 Ahn'Qiraj War 76). 80 world-referenced areas are top-level (`ParentAreaID = 0`), 19 are subzones; 1,321 of 1,421 `AreaTable` rows have no world content in this import.
- **ItemSet ↔ Item**: 541/541 sets with slots resolve all slot IDs in `Item` (3,141 slots); 213 sets are referenced by `ItemSparse.ItemSet` (1,401 `ItemSparse` rows, `ItemSparse.ItemSet` refs resolve 213/213); 237 sets can name every member via `ItemSparse` ∪ world `items`; **304 sets (56% of 541) have named-members = 0** (their slots exist in `Item` but not in `ItemSparse` or world `items`). 4 sets have no slots.
- **Item ↔ quest**: `ItemSparse.StartQuestID` has 560 distinct non-zero IDs; 206 resolve in world `quests`. World `items.quest_ids` is untyped (merges rewards/related/starters) — already documented in `docs/evidence/QUEST-SLICE-BRIEF.md` §1.4.
- **Item ↔ spell**: `ItemEffect` 12,727 rows, 1,162 distinct `ID`s resolve `Item.ID` (only those are item-keyed; the rest are effects IDs), 7,118 spell refs resolve `SpellName`, 1,237 rows / 60 categories link `SpellCategory`.
- **Faction ↔ anything**: 253 factions; `ItemSparse.MinFactionID` links 521 item rows to 25 factions; `FactionTemplate` covers 210; `Achievement.Faction` resolves only 1; `DungeonEncounter.Faction` resolves 0; zero world-layer references. `QuestFactionReward` has 2 rows keyed by difficulty/index, not quest ID — no quest↔faction join.
- **DungeonEncounter ↔ ?**: 49/50 `MapID`s resolve in `Map` (3002 has no `Map` row); 272/403 encounter names equal a world `npcs.name` (derived name match — show as flagged link, not identity); no world instance/quest link.
- **SkillLine ↔ Spell**: `SkillLineAbility` covers 130 of 154 skill lines; 26 spell refs (7,854 rows) → 6,269 distinct resolving spells. No trainer/recipe/world link.
- **AreaPOI ↔ AreaTable**: 111 distinct `AreaID`s resolve; 116 negative `AreaID`s and 79 zeros are unlinked.
- **Achievement ↔ ?**: no join to world items/quests/NPCs; criteria tree resolves 491/493; categories resolve 493/493.

---

## 4. Demand signal

### 4.1 Measured demand inputs

**Ask eval** (`toolkit/validation/ask-eval-0*.csv`, measured row counts; the docs' "90-query" set is 93 CSV rows):

| File | Rows | Intents (rows) | Entity kinds | Statuses |
| --- | ---: | --- | --- | --- |
| `ask-eval-02.csv` | 93 | `item.fact` 56, `spell.fact` 20, `compare.items` 16, `compare.spells` 1 | item 72, spell 21 | answered 67, partial 8, not_found 9, ambiguous 8, clarify 1 |
| `ask-eval-03.csv` | 9 | `item.fact` 7, `spell.fact` 2 | item 7, spell 2 | not_found 9 (GREEN-1 miss recovery; 7/9 rows carry `expected_suggestion_ids`) |
| `ask-eval-04.csv` | 14 | `rank.items` 7, `compare.spells` 6, `compare.items` 1 | item 7, spell 7 | answered 6, partial 1, not_found 2, ambiguous 1, clarify 4 |

Total: **116 eval rows, all item or spell**. Not one row asks about a quest, NPC, object, zone, item set, dungeon, faction, skill, mount, or achievement. The eval is therefore a **measured demand floor, not a census**: it tells us items/spells are the only intents the engine was built to answer, not that other intents are unwanted. `docs/evidence/ASK-ENGINE-SPIKE-SPEC.md` defines the current intent set as `item.fact`, `spell.fact`, `compare.items`, `compare.spells`, `rank.items`, plus follow-ups and miss recovery; it explicitly defers NPC/quest and stat-weighted "best" until a metric exists in data.

**QA persona tasks**:

- `docs/evidence/QA-UX-ROUND-01.md` / `-02.md`: veteran Wowhead power-user; task "I type an item name, I get the item, everything I need is on that page"; item-centric (Thunderfury, item 25, spell 87 as a secondary check).
- `docs/evidence/QA-UX-ROUND-03.md` / `-04.md`: June Hensley, 71; task "look up Thunderfury by name and tell me what the page says about it", zero WoW internals. Item-only.
- No QA round has asked a quest/NPC/object/zone/set/faction task yet. Round 04's open items are landing offset (RED-A), residual raw numbers (RED-6b), and ask-miss dead end (owned by another card). "Sources" and "Spells" are plain text until destinations exist (WHITE-1 accepted).
- The quest-slice brief records the real UX debt that zones will fix: v1 shows raw `zone_id` (e.g. "zone 10") and `zone_name_not_resolved` everywhere (QUEST-SLICE-BRIEF §1.3, §4, §5, §7).

**Wowhead Classic category check** (external, measured by HTTP status on 2026-12-22 with a browser UA — this is a category-parity signal, not our traffic):

| URL | Status | Category |
| --- | --- | --- |
| `/classic/items` | 200 | items |
| `/classic/spells` | 200 | spells |
| `/classic/quests` | 200 | quests |
| `/classic/npcs` | 200 | NPCs |
| `/classic/objects` | 200 | objects |
| `/classic/zones` | 200 | zones |
| `/classic/item-sets` | 200 | item sets |
| `/classic/factions` | 200 | factions |
| `/classic/achievements` | 200 | achievements |
| `/classic/professions` | 200 | professions |
| `/classic/skills` | 200 | skills |
| `/classic/dungeons` | 404 | no top-level DB category |
| `/classic/raids` | 404 | no top-level DB category |
| `/classic/mounts` | 404 | no top-level DB category |

Wowhead Classic's database hub names items, NPCs, quests, and zones in its opening sentence and has 200-status categories for item sets, factions, achievements, professions, and skills. Dungeons/raids/mounts are not top-level DB categories there (they are reached via zones/items/spells), which lowers the demand prior for standalone dungeon/mount pages.

### 4.2 Demand score by candidate page type

Scores are HIGH/MED/LOW with reasons; no fabricated percentages.

| Page type | Demand | Reason |
| --- | --- | --- |
| Items | **HIGH** | 56 `item.fact` + 16 `compare.items` + 7 `rank.items` eval rows; all 4 QA rounds use item lookup as the core task; Wowhead 200. Already live. |
| Spells | **HIGH** | 20 `spell.fact` + 1 `compare.spells` (run 02) + 6 `compare.spells` (run 04) + 2 miss rows; QA spells secondary; Wowhead 200. Already live. |
| Quests | **HIGH** | Wowhead 200 and one of the four hub categories; owner cut a quest slice with full acceptance criteria; not yet measured in our ask eval or QA. |
| NPCs | **MED** | Wowhead 200; 10,119 world entities and linked from quests/objects; but no direct ask-eval/QA query yet and 1 empty name. |
| Objects | **LOW** (MED as link target) | Wowhead 200; 6,645 world entities but 80 unnamed and mostly reached via quest giver/finisher links; no direct eval/QA demand; Wave 1 card exists because the quest slice needs link targets, not because users asked for object lookups. |
| Zones | **HIGH** | Directly removes the raw-`zone 10` jargon on every quest/NPC/object page (round-03/04 UX theme); Wowhead 200; all three world tables reference zone IDs; 1,321 of 1,421 areas have no world content, so only 100 IDs warrant pages. |
| Item sets | **MED** | Wowhead 200; classic gear-set lookups are a recognized reference need; item-focused eval shows users ask item facts/compares but no set rows exist yet; only 237/541 sets are fully nameable (304 have no named members). |
| Dungeons / encounters | **MED** | 403 named encounters across 49 resolved maps and 272 boss↔NPC name matches give real content; but Wowhead Classic has no `/dungeons` or `/raids` DB category (404) and we have zero eval/QA demand. |
| Factions | **LOW** | Wowhead 200, but only 25 factions are linked from items (521 rows), 12/253 are internal templates, 59 have descriptions, no quest/NPC link; zero measured demand. |
| Skills / professions | **LOW** | Wowhead 200 for both `/professions` and `/skills`, and 130 skill lines link 7,854 ability rows; but no trainer/recipe/world links, 24 lines have no abilities, and zero measured demand. |
| Mounts | **LOW** | Wowhead has no `/classic/mounts` category (404); 144 rows are mixed with modern-looking entries; no item/vendor link; no measured demand. |
| Area POIs | **LOW** | No Wowhead top-level category; 111 linked area IDs; best as a section on zone pages. |
| Achievements | **LOW** (and unverified) | Wowhead `/classic/achievements` returns 200, but our 493 rows are client-only, follow modern statistics shape, and have no world link; shipping would violate the provenance-first rule until verified. |
| Classes / races / talents | **LOW** | Classic players do use class/talent references (Wowhead has a talent calculator), but our `Talent` rows have 0 descriptions, ClassID 0, and unresolved `SpellID`; `ChrRaces` is mostly modern residue. Not shippable from this export without verification. |
| Spell categories / taxi nodes / player titles / client `Creature` | **LOW** | Facets or duplicates of an existing page; no independent demand; `Creature` is 190 rows mostly pets and 86 overlap world NPCs. |

**Cross-cutting demand reading**: every measured demand stream (116 ask-eval rows, 4 QA rounds, the demo's own item/spell-only UI) points at **items and spells**; the owner's quest/NPC/object slice is a **product decision**, not measured traffic. That is fine, but the roadmap should not pretend quests are HIGH by measurement. The honest claim is: items/spells HIGH by measurement; quests HIGH by category norm + owner priority (unmeasured); zones HIGH by UX debt + joins; item sets/dungeons MED by category norm + data; everything else LOW/unmeasured.

---

## 5. Ranked roadmap

### Wave 1 — now (pages exist or cards are filed)

| Page type | State |
| --- | --- |
| Items | live |
| Spells | live |
| Quests | carded `t_b09212cf` (part 1 landed in code per `PLAN.md` §15); API/HTML per `docs/evidence/QUEST-SLICE-BRIEF.md` §7–§9 |
| NPCs | carded `t_3f2f36ef` (gated on quest part 1) |
| Objects | carded `t_3f2f36ef` (same card) |

No new page type should be cut before these land; the world loader/provenance envelope they establish is the dependency for every Wave 2 page.

### Wave 2 — next, after data backing

1. **Zones** (`t_3d898332` already exists, gated on the quest slice). Ship `/zones/{id}` for the 99 resolvable positive world zone IDs + a documented treatment of the 29 `QuestSort` negative IDs. Show name, parent/children, continent (where `ContinentID` resolves in `Map`), exploration level, and reverse-listed quests/NPCs/objects with counts. **No map, no coordinates** (brief §10). This is the smallest, highest-value Wave 2 page and fixes "zone 10" on three existing page types.
2. **Item sets** (one card). Show `/item-sets/{id}` for the 541 sets with slots; **237 are fully nameable** via `ItemSparse.Display_lang` ∪ world `items.name` — ship those as available. For the **304 sets with named-members = 0** (including Tier 1 sets 201–218, whose items are in `Item` and world `items` only for some slots), either render the member list as IDs with an explicit "member names not available in this export" state, or hold them out of the page index until an owner decision (§7 #1). Do not guess names; `ItemSet` has no bonus text, so no bonus section.
3. **Dungeons / encounters** (one card, after zones so `Map`/zone naming is settled). Show `/dungeons/{mapId}` for the 49 `Map` rows that have encounters (plus honest handling for the 50th `MapID` 3002 with no `Map` row and for map 0 "Eastern Kingdoms"/13 "Test Dungeon" — decide whether those are pages at all). Show map name, instance type, encounter list; link bosses to NPC pages only where the name match is exact (272/403), flagged as a derived name match, not an identity claim. Include the custom Forever maps (Scarlet Enclave, Karazhan Crypts, Nightmare Grove, Hyjal Summit, The Shaper's Terrace, etc.) with client provenance; do not label them "retail" or "vanilla" without an oracle.

### Wave 3 — later

| Page type | Why later | What would promote it |
| --- | --- | --- |
| Factions | 253 named but only 25 linked from items; no quest/NPC link; 12 internal rows | a world/quest reputation link or measured demand; otherwise show as a small field on item pages ("requires faction: X") rather than full pages |
| Skills / professions | 130/154 lines link 7,854 ability rows, but no trainer/recipe/world link; no measured demand | a recipe/trainer data source or measured demand |
| Mounts | 144 rows, mixed modern-looking entries; no item/vendor source | verification of live availability (owner/live UI) + source item link |
| Area POIs | 372 rows, 111 linked areas, 79 zero/116 negative; no top-level demand | fold into zone pages as a "named locations" list once zones ship |
| Classes / races / talents | only class names (9) and talent tabs (27) are solid; talent text/links are residue | a verified 1.60.1 talent/class source; then consider a class page, not a talent calculator yet |

### Will NOT have (explicit)

| Not having | Reason |
| --- | --- |
| **Achievements** | `client residue — unverified`: 493 rows exist but no live-content/world reference; 493/493 `Instance_ID` non-zero; titles are battleground/statistics rows; no criteria-completion data; no oracle proves the 1.60.1 game exposes them. Revisit only if a live UI/API or owner confirms. |
| **Loot / drops / drop rates** | No loot tables in either the client export or the world layer. The only `*Loot*` tables are retail `ItemDisenchantLoot` / `ItemSalvageLoot` stubs; there is no `CreatureLoot`, no per-NPC drop table. Showing drops would require inventing data. |
| **Vendor inventories / prices** | No vendor-inventory table; `PerksVendor*`/`CollectableSourceVendor*` are modern systems, not 1.60.1 vendor data; world layer has no vendor rows. |
| **Typed quest rewards & structured objectives** | Client has no quest-ID-keyed reward table; world `items.quest_ids` merges reward/related/start item types (`docs/evidence/QUEST-SLICE-BRIEF.md` §1.4); structured objectives/rewards are a separate world-import card per the brief, not a page type. |
| **Character / armory / builds / talents calculator** | No character, account, or per-player data exists in either layer; out of scope for the read-only reference product. |
| **PvP leaderboards / server status / realm pages** | No live server or telemetry source; out of scope. |
| **Interactive map, coordinates, route planner, spawn markers** | Explicit non-goal in `docs/evidence/QUEST-SLICE-BRIEF.md` §10; no map geometry layer; art/asset policy keeps maps out of repo/build; spawns are text summaries only. |
| **Guides, comments, screenshots, user uploads, annotations** | `PLAN.md` launch wedge: no freeform guides/comments/bulk downloads at launch; annotations have no contributor agreement yet. |
| **Achievements-like retail infrastructure pages** (Covenant, Renown, Transmog sets, Group Finder, Battle Pets, Housing/neighborhood tables) | `client residue — unverified` and no 1.60.1 demand; excluded from the census candidates. |
| **Bulk / export / download pages** | Deliberately 404 (`/api/v1/export`, `/bulk`, `/assets`); `PLAN.md` no-bulk rule. |
| **Separate Creature, Taxi node, Spell category, Player title pages** | Duplicate/partial data with no independent demand: `Creature` 190 rows (86 overlap world NPCs), `TaxiNodes` 101 with no NPC link, `SpellCategory` is a facet of 60 used categories, `CharTitles` is residue. |

---

## 6. Method — how a page type enters the roadmap, and how we notice missed demand

### 6.1 Entry rule (all three must hold)

A page type is added to the roadmap only when:

1. **It exists in the pinned build with a nameable ID.** There is a real ID space (client table ID, world entity ID, or a composite key with a stated reason). Examples that pass: `AreaTable.ID`, `ItemSet.ID`, world `quests.id`. Examples that fail: `Achievement` (no live linkage; not verified), `Creature` (only 190 rows, mostly pets), inferred character pages (no IDs).
2. **At least its core fields can be shown with per-field provenance, and every unavailable core field can render an honest missing state.** This is the existing envelope (`kind/id/build/hotfix/layers/availability/fields/missing/provenance/gaps`) and the empty-vs-missing rule. A page that would need a guessed name, a synthesized bonus, or a silent fallback fails: e.g. the 304 unnamed-member `ItemSet` rows must either be explicitly partial/ID-only or held; `Achievement` fails because no live field can be shown honestly; `Talent` fails because descriptions are all empty.
3. **Users ask for it.** Demand evidence is either measured (ask-eval rows, QA persona tasks, search/ask miss telemetry) or an explicit owner priority plus category norm (e.g. quests, zones). We do not add a page just because a table exists. When evidence is only category norm, the brief says so.

The three are deliberately independent: `Achievement` has rows but fails (1)/(3); `ItemSet` passes (1) and (2) for 237 sets and fails (2) for 304; `Zones` passes all three (join evidence + UX debt + Wowhead 200).

### 6.2 How we would notice missed demand

**Current reality:** the server deliberately **does not log query strings** — `server.py` emits structured JSONL access logs with the path and status only (`_log_access`; comment at the request-handling path: "suppress the default combined log so request bodies/query strings never reach the log"). `/api/v1/ask` is stateless and has no click/answer telemetry. **Therefore search-log miss analysis is not possible today from existing logs.** Any plan that says "watch the search logs" is unimplementable until we add a privacy-safe counter.

Probes to add (in priority order):

1. **Ask NOT_FOUND suggestions as a demand probe.** The miss-recovery work already returns bounded tappable suggestions for item/spell misses (`ask.py` `_suggestions`, `_kind_suggestion`, `_suggestion_records`; 7 of 9 `ask-eval-03` rows pin `expected_suggestion_ids`). Once quest/NPC/object (and later zone/set) kinds are wired into the ask resolver, a NOT_FOUND response should offer up to 3 suggestions **of the candidate kinds** and mark them as suggestions, never answers. The eval already has the column (`expected_suggestion_ids`) to pin expected suggestions; every future page type gets eval rows first (owner rule: extend eval, never loosen existing expectations). This turns "the user asked for something we don't have" into a visible, testable list rather than a dead end.
2. **Aggregate miss counter (needs owner sign-off).** Add a privacy-safe server-side counter of **zero-result** query signatures: e.g. store a normalized term only when it is a single token/ID-like string and the search returned `total = 0`, or store only a salted hash + length + count; never link it to an IP, session, or the JSONL access log. A weekly report of the top miss signatures becomes the demand backlog. This intentionally changes the "query strings never reach the log" rule, so it is an **open decision** (§7 #7), not a silent code change.
3. **Ask-eval expansion.** Add rows for the next candidate intents before implementation: e.g. "what zone is quest 5 in?", "what's in the Deadmines?", "what items are in Arcanist Regalia?", "which faction sells this?" — some will be `not_found`/`clarify` initially; the expected status is the baseline. This is the same eval-first rule used for spell compare and item ranks.
4. **QA persona tasks.** The next QA round should include at least one non-item core task (e.g. June looks up a zone or a quest by name and says what zone/level it is) so the roadmap's demand signal is not 100% items forever. Record pass/fail with the same click-count and plain-language rules.
5. **Search/ask cross-check in the validation harness.** Run the 116-row eval against candidate kinds after each world-layer import; any previously `not_found` row that becomes answerable shows up as an intentional change, and any new `not_found` is explicit.
6. **Corrections channel as a miss signal.** The existing `POST /corrections` only accepts field-level proposals for known kinds; a "missing page/entity" kind would be a new write surface and is **out of scope** for this brief — noted as a future option only if the owner wants community demand intake.

---

## 7. Open decisions (owner)

1. **ItemSet partial policy.** Ship all 545 sets with the 304 unnamed-member sets rendering item IDs + an explicit "member names not available in this export" state, or index only the 237 fully nameable sets (and leave the rest 404/not-found)? Recommendation: ship the 237 fully nameable sets first; for the other 304, list IDs only if the page is reachable from an item link; never guess names.
2. **`QuestSort` negative zone IDs.** Present the 29 negative IDs (983 quests) as `/zones/sort/{id}` / a separate "quest sort" label, fold them into `/zones/{id}` with a visible `kind: quest_sort`, or keep them raw until a later card? Recommendation: fold them into the zone namespace with a distinct label (`QuestSort`, 29 values, all resolve) — they are not geographic areas but users see them as zone-like categories (Warrior, Warlock, Seasonal, Blacksmithing…).
3. **Zone name precedence.** Use `AreaTable.AreaName_lang` (localized, all 1,421 non-empty) as the displayed name and `ZoneName` as the internal/canonical name; show both in provenance. Confirm, or prefer `ZoneName` in the title with `AreaName_lang` as a subtitle.
4. **Dungeon map scope.** Include all 49 resolved maps with encounters (including custom Forever maps like Scarlet Enclave, Karazhan Crypts, Nightmare Grove, Hyjal Summit, The Shaper's Terrace) or only a "vanilla-era" subset? Recommendation: include all 49 with client provenance; do not editorialize about era without an oracle. Also decide whether `Map 0` ("Eastern Kingdoms") and `Map 13` ("Test Dungeon") are pages or excluded test rows, and how to handle the missing `Map` row for `MapID 3002`.
5. **Boss ↔ NPC name match.** Expose the exact-name match (272/403 encounters equal a world `npcs.name`) as a flagged derived link, or omit the link until an ID join exists? Recommendation: show it with a `derived_name_match` caveat, never as an identity claim.
6. **Achievement / Mount verification.** Are these `client residue — unverified` tables actually live in 1.60.1.71542? If the owner has the live client, the only verification is opening the UI; otherwise keep them out. Should Mount (144 rows, 139 source spells) be promoted to Wave 3 after verification?
7. **Miss-query telemetry.** Given the deliberate path-only logging (`server.py`), does the owner approve an aggregate, privacy-safe zero-result miss counter (normalized term/salted hash, no IP/session, outside the JSONL access log)? Without it, "notice missed demand" relies only on eval/QA/suggestions.
8. **Ask scope for NPC/quest/object.** `docs/evidence/QUEST-SLICE-BRIEF.md` §1.8 explicitly excludes ask changes from the world slice. Confirm that extending `ask.py` to quest/NPC/object intents is a separate card after the page slice (and that the eval gets new rows first).

---

## 8. Smallest first slice (one card proof)

**Zones v1.1**, keyed off the existing gated card `t_3d898332`, is the smallest card that proves the Wave-2 pattern end-to-end (client name → world reverse joins → honest missing states):

- Add `/zones/{id}` + `/api/v1/zones/{id}` for **zone 12 (Elwynn Forest)**, **10 (Duskwood)**, **44 (Redridge Mountains)**, **331 (Ashenvale)**, plus one `QuestSort` case (**−81, Warrior**), with source `client:AreaTable.AreaName_lang` (build `1.60.1.71542`) and the world block (`world:questie`, `1.60.1.69893`, pin mismatch visible).
- Checkable acceptance: zone 12 returns 200 and shows "Elwynn Forest" with **36 quests / 178 NPCs / 87 objects** linked to their detail routes; zone 10 shows **76 / 120 / 53**; zone 44 shows **36 / 117 / 58**; zone 331 shows **74 / 221 / 116** (all counts measured above). Unknown ID `999999` → 404 `zone_not_found`; ID `1585` (referenced by world NPCs/objects but absent from `AreaTable`) renders an explicit `area_not_in_client_table` state rather than a 404 or a guessed name. The page states that zone names come from the client `AreaTable` while quests/NPCs/objects come from the QuestieDB import at `1.60.1.69893`, shows both builds, and contains no map element, coordinate pair, or route line. No ask-engine or item/spell change.

(An acceptable alternate proof is **ItemSet** for set 1 "The Gladiator" (all 6 members in `ItemSparse`), 41 "Dal'Rend's Arms", 201 "Arcanist Regalia" (8 members nameable only via world `items`), and 1667 "Feralheart Raiment" — the four cases prove the union-name lookup and the 304-set gap. Zones is the recommendation because it fixes an existing visible debt on three page types.)

---

## Appendix A — every populated client table with an ID and a label column (147)

Derived from `sqlite_master` + `PRAGMA table_info` + `count(*)` on `wowf-1.60.1.71542.sqlite` (2026-12-22). "Label" = columns whose names contain `Name`/`Title`/`Text`/`Description`/`Display` or similar (first two shown; `…` = more exist). Tables with no ID or no label column are in the scanned 476 and omitted here; the world-layer tables are in §2.2.

| Table | Rows | ID col | Label column(s) |
| --- | ---: | --- | --- |
| ManifestInterfaceData | 134,284 | ID | FileName |
| WMOAreaTable | 52,737 | ID | AreaName_lang, NameSetID |
| SpellName | 33,191 | ID | Name_lang |
| Spell | 33,188 | ID | NameSubtext_lang, Description_lang |
| ItemSparse | 25,300 | ID | Description_lang, Display_lang … |
| UiTextureAtlasElement | 20,817 | ID | Name |
| UiTextureAtlasMember | 20,685 | ID | CommittedName |
| ItemSearchName | 12,013 | ID | Display_lang |
| ChrCustomizationChoice | 10,449 | ID | Name_lang |
| SpellVisualKitModelAttach | 9,160 | ID | SpellVisualEffectNameID |
| CriteriaTree | 6,799 | ID | Description_lang |
| GameObjectDisplayInfo | 3,282 | ID | OverrideNameScale |
| BarberShopStyle | 2,824 | ID | DisplayName_lang, Description_lang |
| NameGen | 2,737 | ID | Name, NameType |
| SpellItemEnchantment | 2,220 | ID | Name_lang, HordeName_lang |
| SoundEmitters | 1,790 | ID | Name |
| GameObjects | 1,526 | ID | Name_lang |
| AreaTable | 1,421 | ID | ZoneName, AreaName_lang |
| EmotesTextData | 1,350 | ID | Text_lang |
| CreatureModelData | 1,199 | ID | OverrideNameScale |
| ChrCustomizationOption | 1,173 | ID | Name_lang |
| SpellVisualMissile | 744 | ID | SpellVisualEffectNameID |
| NamesReserved | 703 | ID | Name |
| TraitDefinition | 665 | ID | OverrideName_lang |
| UiWidgetVisualization | 648 | ID | Name |
| ItemSet | 545 | ID | Name_lang |
| UiWidgetVisTypeDataReq | 515 | ID | Name |
| Achievement | 493 | ID | Description_lang, Title_lang |
| Talent | 432 | ID | Description_lang |
| DungeonEncounter | 403 | ID | Name_lang |
| UiCamera | 380 | ID | Name |
| AreaPOI | 372 | ID | Name_lang, Description_lang |
| GlobalColor | 337 | ID | LuaConstantName |
| SpellCategory | 270 | ID | Name_lang |
| NamesProfanity | 267 | ID | Name |
| EmotesText | 255 | ID | Name |
| Faction | 253 | ID | Name_lang, Description_lang |
| Cfg_Regions | 249 | ID | Name_lang |
| SpellFocusObject | 246 | ID | Name_lang |
| BannedAddons | 243 | ID | Name |
| TradeSkillCategory | 216 | ID | Name_lang, HordeName_lang |
| BroadcastText | 205 | ID | Text_lang |
| Creature | 190 | ID | Name_lang, NameAlt_lang … |
| ZoneMusic | 165 | ID | SetName |
| SkillLine | 154 | ID | DisplayName_lang, Description_lang … |
| SceneScriptText | 147 | ID | Name |
| Mount | 144 | ID | Name_lang, Description_lang |
| BattlePetSpecies | 122 | ID | Description_lang |
| GroupFinderActivity | 116 | ID | FullName_lang, ShortName_lang |
| TaxiNodes | 101 | ID | Name_lang |
| Cfg_Categories | 100 | ID | Name_lang |
| ItemSubClass | 100 | ID | DisplayName_lang, VerboseName_lang |
| ItemNameDescription | 93 | ID | Description_lang |
| Map | 81 | ID | MapName_lang |
| ScreenEffect | 80 | ID | Name |
| ChrCustomization | 76 | ID | Name_lang |
| LFGDungeons | 76 | ID | Name_lang, Description_lang |
| GameTips | 72 | ID | Text_lang |
| SpellMissileMotion | 70 | ID | Name |
| ChrCustomizationCategory | 62 | ID | CategoryName_lang |
| SpellRange | 61 | ID | DisplayName_lang, DisplayNameShort_lang |
| UiMap | 60 | ID | Name_lang |
| ChrRaces | 58 | ID | Name_lang, Name_female_lang … |
| LiquidType | 57 | ID | Name |
| Achievement_Category | 56 | ID | Name_lang |
| ZoneIntroMusicTable | 54 | ID | Name |
| ItemLimitCategory | 53 | ID | Name_lang |
| TransmogOutfitEntry | 51 | ID | Name_lang |
| PaperDollItemFrame | 48 | ID | ItemButtonName |
| TransmogOutfitSlotOption | 42 | ID | Name_lang |
| CharTitles | 41 | ID | Name_lang, Name1_lang |
| ChrRaceRacialAbility | 40 | ID | Name_lang, Description_lang |
| QuestSort | 39 | ID | SortName_lang |
| SpellMechanic | 36 | ID | StateName_lang |
| ItemRangedDisplayInfo | 32 | ID | MissileSpellVisualEffectNameID |
| SpellShapeshiftForm | 32 | ID | Name_lang |
| TransmogSituation | 30 | ID | Name_lang |
| SceneScriptGlobalText | 29 | ID | Name |
| TotemCategory | 29 | ID | Name_lang |
| LightSkybox | 28 | ID | Name |
| CreatureFamily | 27 | ID | Name_lang |
| TalentTab | 27 | ID | Name_lang, Description_lang |
| AuctionHouse | 24 | ID | Name_lang |
| BankTab | 24 | ID | TabNameEditBoxHeader |
| ItemBagFamily | 24 | ID | Name_lang |
| ZoneLight | 24 | ID | Name |
| Holidays | 23 | ID | HolidayNameID |
| LockType | 23 | ID | Name_lang, ResourceName_lang … |
| Difficulty | 22 | ID | Name_lang |
| RenownRewards | 22 | ID | Name_lang, Description_lang |
| RolodexType | 21 | ID | Description_lang |
| AreaPOIState | 20 | ID | Description_lang |
| ChatChannels | 20 | ID | Name_lang |
| SpellSpecialUnitEffect | 20 | ID | SpellVisualEffectNameID |
| TerrainTypeSounds | 20 | ID | Name |
| SpellFlyout | 19 | ID | Name_lang, Description_lang |
| AnimKitBoneSet | 18 | ID | Name |
| HolidayDescriptions | 17 | ID | Description_lang |
| ItemClass | 17 | ID | ClassName_lang |
| HolidayNames | 16 | ID | Name_lang |
| Languages | 16 | ID | Name_lang |
| ServerMessages | 15 | ID | Text_lang |
| TransmogOutfitSlotInfo | 15 | ID | InventorySlotName |
| CreatureType | 13 | ID | Name_lang |
| Locale | 12 | ID | Name_lang |
| PVPScoreboardColumnHeader | 12 | ID | Name_lang |
| PVPStat | 12 | ID | Description_lang |
| ScreenLocation | 12 | ID | Name |
| SpellDiminish | 12 | ID | Name_lang |
| SpellDispelType | 11 | ID | Name_lang, InternalName |
| TraitCost | 11 | ID | InternalName |
| TransmogSituationTrigger | 11 | ID | Name_lang, Description_lang |
| ChrSpecialization | 10 | ID | Name_lang, FemaleName_lang … |
| UiCameraType | 10 | ID | Name |
| BattlemasterList | 9 | ID | Name_lang |
| Cfg_DatacenterLocality | 9 | ID | Name_lang |
| ChrClasses | 9 | ID | Name_lang, Name_male_lang … |
| CurrencyTypes | 9 | ID | Name_lang, Description_lang |
| SceneScriptPackage | 9 | ID | Name |
| SkillLineCategory | 9 | ID | Name_lang |
| TransmogSet | 9 | ID | Name_lang, ItemNameDescriptionID |
| ItemPetFood | 8 | ID | Name_lang |
| PetLoyalty | 8 | ID | Name_lang |
| GroupFinderActivityGrp | 7 | ID | Name_lang |
| QuestInfo | 7 | ID | InfoName_lang |
| Resistances | 7 | ID | Name_lang |
| AvailableSuperDistrict | 6 | ID | DisplayName_lang, Description_lang |
| CurrencyCategory | 6 | ID | Name_lang |
| PageTextMaterial | 6 | ID | Name |
| PowerType | 6 | ID | NameGlobalStringTag |
| Exhaustion | 5 | ID | Name_lang |
| GroupFinderCategory | 5 | ID | Name_lang, Description_lang |
| FactionGroup | 4 | ID | InternalName, Name_lang |
| SpellOverrideName | 4 | ID | OverrideName_lang |
| ItemSubClassMask | 3 | ID | Name_lang |
| QuestLine | 3 | ID | Name_lang, Description_lang |
| AreaConditionalData | 2 | ID | AreaName_lang |
| Covenant | 2 | ID | Name_lang, Description_lang |
| NamesReservedLocale | 2 | ID | Name |
| TransmogSetGroup | 2 | ID | Name_lang |
| Vignette | 2 | ID | Name_lang |
| CharStartKit | 1 | ID | ZoneName_lang |
| DestructibleModelData | 1 | ID | State0NameSet, State1NameSet … |
| FriendshipReputation | 1 | ID | Description_lang |
| SpellScript | 1 | ID | Name |
| UICinematicIntroInfo | 1 | ID | Title_lang |
| VirtualAttachment | 1 | ID | Name |

---

*End of brief. No code, schema, OpenAPI, eval CSV, or `PLAN.md` line was changed. Next step is the owner decisions in §7, then the zone card.*
