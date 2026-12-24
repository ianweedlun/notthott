# CLIENT-COVERAGE.md — what the 1.60.1.71542 client export can (and cannot) provide

Status: **research brief only** (no code, no oracle rule change, no world-layer values in this file).
Date: 2026-12-22. Card: `t_b95976f5`. Owner directive: *"I want the client data at the top of the
food chain for the oracle always. We need to discover everything client data can provide."*

Measured against the pinned export **`/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`**
(156,950,528 B; build `1.60.1.71542`, key `8974db19…`, enUS, `dbcache_status=applied`).
World layers were used **only as ID scopes** (`world-questie-5a68449a377a-v2.sqlite`: 4,244 quests,
10,119 NPCs, 6,645 objects, 14,889 items); only aggregate counts appear here.

---

## 0. Answer in one paragraph

The client export is an excellent source for **items, spells, zones/areas, map/art metadata, flights,
item sets, skills/professions, factions, dungeons/maps, POIs and client-local catalogues** — and a
**near-total gap for every quest-content field the Oracle currently assigns to world layers**.
The decisive evidence: `QuestV2` (6,715 rows) has only three columns — `ID`, `UniqueBitFlag`,
`UiQuestDetailsThemeID` — and **no title, level, zone, text, giver, reward, prerequisite or objective
column exists in any populated quest-keyed client table**; `QuestObjective` is present but **0 rows**.
`QuestPOIBlob` has 57 rows / 22 quests, all client-only (0 of the 4,244 scoped quests). What the
client *can* add that rules v1 do not yet use: **spell icons** (`SpellMisc.SpellIconFileDataID`,
32,914 spells), **item stat allocation** (`ItemSparse.StatModifier_bonusStat_i` +
`StatPercentEditor_i`, 5,009/14,207 scoped items), **item-set bonus spells/text**
(`ItemSetSpell`, 1,516 rows / 544 sets), **profession recipe thresholds and reagents**
(`SkillLineAbility`, 7,854 rows; `SpellReagents`, 3,337 spells / 9,697 refs), **taxi geometry**
(101 nodes / 328 paths / 10,965 path nodes), **map art metadata** (`UiMap` 60, `UiMapArtTile` 1,672,
`WorldMapOverlay` 1,081), and **client object names + positions** for 642/6,645 scoped objects
(9.66%). Client tier 0 already wins for item basics (95.4% row coverage), spell text/names (100%),
zone names (100%), flights (314/328 node-resolved paths) and AreaPOI (177/372 rows linked to 111
areas). **No ORACLE rules-v1 field currently assigned to QuestieDB v2 / Polestar / EG Link has
enough client coverage to move to tier 0**; all such gaps are quantified in §2.

---

## 1. Method

### 1.1 Tables scanned and populated filter

- `sqlite_master` lists **1,165 tables**: **1,161 DB2 data tables** (the export's `_tables` has
  1,161 rows, all `status='ok'`; `_columns` has 9,394 rows) plus **4 exporter-metadata tables**
  (`_meta` 16, `_tables` 1,161, `_columns` 9,394, `_hotfixes` 172,532). `Hotfixes` (94,580 rows) is
  one of the 1,161 DB2 tables. `_meta`: `build_version=1.60.1.71542`, `source=local`,
  `dbcache_status=applied`, `locale=enUS`.
- **Populated filter:** `SELECT count(*) > 0` per table → **623 populated, 542 empty**. All 623
  populated tables were enumerated by row count and column list; every claim below is tied to
  `table.column` and is reproducible with the SQL pattern in Appendix B.
- **Hotfix layers:** `_hotfixes` = 172,532 rows (46,826 upsert, 13,315 delete, 37,493 revert, 74,898
  ignored); `Hotfixes` = 94,580 rows. The export states hotfixes are already applied; no per-field
  hotfix attribution was attempted.

### 1.2 Label detection

- **147 entity tables** (an `ID` column plus a label-ish column: names matching
  `Name|Title|Text|Description|Display|Label|Verb|SortName` or equivalent, e.g. `ZoneName`,
  `ClassName_lang`) — the same list as `PAGES.md` Appendix A, reproduced verbatim in Appendix A.
  The remaining **476 populated tables** are join/config/asset/formula tables without a label column.
- **"Has a value"** for strings: `trim(coalesce(col,'')) <> ''` (non-empty after trim). In the
  checked entity tables the label columns are `NULL`-free (empty is the blank string `''`), so
  `empty` and `missing` stay distinct: blank string = present-but-empty; absent row = missing.
  Counts are given as `named / total`; where a `NULL` count was measured it is 0.
- **"Has a value" for numbers/flags:** counts are `<> 0` and the remainder `= 0` (the export stores
  0, not NULL). A 0 can be a meaningful enum value (`OverallQualityID=0`, `RequiredLevel=0` =
  no requirement, `InventoryType=0` = non-equippable) — so §2 gives both non-zero and total counts
  rather than pretending 0 is absent.
- **IDs / join keys:** exact equality on the numeric IDs (`QuestV2.ID`, `Item.ID`, `Spell.ID`,
  `Creature.ID`, `GameObjects.ID`, `AreaTable.ID`, `TaxiNodes.ID`, …). DB2 relations are by ID only
  (no SQLite foreign keys). No fuzzy/name matching was used for any coverage number.

### 1.3 Scopes (counts only; no world values quoted)

| Scope | Count | Used for |
| --- | ---: | --- |
| `world:questie v2` quests | 4,244 | quest field coverage |
| `world:questie v2` NPCs | 10,119 | NPC name/level/spawn coverage |
| `world:questie v2` objects | 6,645 | object name/spawn coverage |
| `world:questie v2` items | 14,889 | item field coverage |
| Client `QuestV2` IDs | 6,715 (3,535 in scope; 709 scoped quests absent; 3,180 client-only) | client quest-ID census |
| Client `Item` / `ItemSparse` IDs | 32,080 / 25,300 (14,874 / 14,207 in scope) | item universe |
| Client `AreaTable` IDs | 1,421 | zone name resolution |
| Client `QuestSort` IDs | 39 | negative-zone (sort) resolution |

Zone resolution measured on the v2 scope: **3,261 scoped quests positive (90 distinct IDs, 90/90
resolve `AreaTable`), 983 negative (28 distinct IDs, 28/28 resolve `QuestSort` by `abs(id)`), 0
NULL/0**; NPC zones 80 distinct positive (77 resolve); object zones 78 distinct positive (75
resolve). (`PAGES.md`'s earlier scan quoted 91/29 distinct on the pre-v2 layer; the measured v2
numbers above are used here.)

### 1.4 Reproduction

Appendix B lists the exact SQL patterns; the working scripts and raw JSON counts stayed in the
task workspace and were not committed. **No world-layer values (names, text or IDs) are printed in
this report** — only counts.

---

## 2. Per ORACLE field — client audit (rules v1)

Verdict vocabulary: **client-can** (client supplies the field for the stated scope at the stated
coverage), **partial** (client supplies some rows; a quantified gap remains), **client-cannot**
(no table.column or 0/N coverage; gap evidence given). Scope is the §1.3 scope unless stated.

| ORACLE field (rules v1) | Client table.column tested | Rows-with-value / rows-in-scope | Verdict | Gap / join evidence |
| --- | --- | ---: | --- | --- |
| **Item name** | `ItemSparse.Display_lang` (fallback `ItemSearchName.Display_lang` is a strict subset: 12,013, 0 outside `ItemSparse`) | 14,207 / 14,207 matched (14,207 / 14,889 = **95.4%** of scope); 25,300/25,300 client-wide | **partial — client-primary holds** | 682 scoped items have no `ItemSparse` row (4.6%): 667 have an `Item` row but no name in any client table name column; 15 have no `Item` row either. Confirms the ORACLE "667" note. |
| **Item quality** | `ItemSparse.OverallQualityID` | 14,207 / 14,207 rows have an integer; non-zero 13,077; zero 1,130 | **client-can** | `0` is a stored enum, not missing; distribution 0:1,567 (client-wide), 1:9,264, 2:7,013, 3:4,942, 4:2,435, 5:61, 6:14, 7:4. In scope 13,077 non-zero (92.0%). |
| **Item level** | `ItemSparse.ItemLevel` | 14,207 / 14,207 (non-zero; range 1–100 client-wide) | **client-can** | — |
| **Item req level** | `ItemSparse.RequiredLevel` | 8,157 / 14,207 non-zero; 6,050 = 0 (no requirement) | **client-can** | 0 is an explicit no-requirement value. |
| **Item slot** | `ItemSparse.InventoryType` | 8,846 / 14,207 non-zero; 5,361 = 0 (non-equippable) | **client-can** | — |
| **Item price** | `ItemSparse.SellPrice`, `ItemSparse.BuyPrice` | SellPrice non-zero 11,015 / 14,207; BuyPrice non-zero 11,148 / 14,207 | **client-can** | BuyPrice = 0 on 3,059 rows (no vendor buy price stored). |
| **Item icon** | `Item.IconFileDataID` | 14,184 / 14,207 matched (99.8%); 14,851 / 14,874 scoped `Item` rows | **client-can** | 23 scoped `Item` rows have icon 0. FileDataID only; icon policy/sidecar is separate. |
| **Spell name** | `SpellName.Name_lang` | 33,178 / 33,191 client-wide; all 33,188 `Spell` IDs join `SpellName` | **client-can** | 13 blank names; 3 `SpellName`-only rows. |
| **Spell text** | `Spell.Description_lang`, `Spell.AuraDescription_lang` | Description 18,371 / 33,188 non-empty; AuraDescription 8,233 / 33,188 | **client-can** | 14,817 empty descriptions (present-but-empty). |
| **Spell subtext** | `Spell.NameSubtext_lang` | 4,786 / 33,188 non-empty | **client-can** | 28,402 empty. |
| **Zone name** | `AreaTable.AreaName_lang`, `AreaTable.ZoneName` | 1,421 / 1,421 both non-empty; 90/90 positive + 28/28 negative scoped zone IDs resolve | **client-can** | 0 unresolved in the v2 scope. Parent links: 1,229 non-zero, 1,229 resolve. |
| **NPC name** | `Creature.Name_lang` | **86 / 10,119** scoped NPCs matched (0.85%): 86/86 named; client table has 190 rows (104 client-only) | **client-cannot (partial 0.85%)** | 10,033 scoped NPCs have no `Creature` row; no other client table carries NPC names. `Creature.NameAlt_lang` 0/190; `Title_lang` 3/190. |
| **Object name** | `GameObjects.Name_lang` | **642 / 6,645** scoped objects matched (9.66%): 642/642 named; client table has 1,526 rows (884 client-only) | **partial (9.66%) — not enough for tier 0** | 6,003 scoped objects have no `GameObjects` row; 104 blank names client-wide (1,421/1,526 named). |
| **Quest title** | `QuestV2` schema is `ID, UniqueBitFlag, UiQuestDetailsThemeID` only; `QuestV2CliTask.QuestTitle_lang` is in an **empty** table (0 rows); `QuestLine.Name_lang` 3 rows (all client-only quests) | **0 / 4,244** scoped quests | **client-cannot** | No title column in any populated quest-keyed table. 709 scoped quests are absent from `QuestV2`; 3,180 `QuestV2` IDs are client-only. |
| **Quest level** | same search as title | **0 / 4,244** scoped quests | **client-cannot** | `QuestV2` has no level column; no populated table maps quest ID → level. `QuestXP`/`QuestMoneyReward` IDs are 1..100 level indices, not quest IDs (§2.1). |
| **Quest zone** | same search; `QuestPOIBlob.MapID`/`UiMapID` (57 rows, 22 quests) | **0 / 4,244** scoped quests (0 of the 22 blob quests are in scope) | **client-cannot** | Client can name a zone by ID, but stores no quest→zone mapping. Only 22 client-only quests have `QuestPOIBlob` maps. |
| **Quest side / races / classes / min_level / type** | `QuestV2` has no columns; `QuestInfo` 7 rows (`InfoName_lang`, `Type`, `Modifiers`, `Profession`) has **no quest link** (`QuestV2` has no quest-info ID; no join table) | **0 / 4,244** | **client-cannot** | `QuestInfo` only provides 7 unjoinable category names; no side/race/class/min-level columns anywhere. |
| **Quest text (description, objective text)** | `QuestObjective` exists with `Description_lang, Type, Amount, ObjectID, OrderIndex` but has **0 rows**; `QuestV2CliTask` **0 rows**; `QuestLine.Description_lang` 0/3 non-empty; `BroadcastText` 153/205 non-empty `Text_lang` but no quest key; `MailTemplate.Body_lang` 114/114, `GameTips.Text_lang` 72/72, `EmotesTextData.Text_lang` 1,334/1,350 — none quest-keyed; `LoreText` 0 rows; `PageText` table **absent** | **0 / 4,244** | **client-cannot** | Zero populated quest-keyed text columns; no table.column to join. |
| **Typed objectives (targets / counts)** | `QuestObjective` **0 rows**; `QuestPOIBlob` 57 rows / 22 distinct `QuestID` (34 with `ObjectiveIndex >= 0`: 23 at `-1`, 9 at 0, 2 at 1, 23 at 32); `QuestPOIPoint` 121/121 resolve a blob | **0 / 4,244** scoped quests; 22 client-only quests covered (0.33% of `QuestV2` 6,715) | **client-cannot** | All 22 blob quest IDs are in `QuestV2`, none in the 4,244 scope; 34/57 blobs carry an objective index. |
| **Prerequisites** | No quest-keyed prerequisite table. `QuestLineXQuest` 22 rows / 22 quests (all in `QuestV2`, 0 in scope); `PlayerCondition` 2,038 rows: `PrevQuestID_0` 161 non-zero rows (105 distinct IDs; only 8 distinct scoped), `_1` 42 rows / 1 scoped distinct, `_2` 67 / 2, `_3` 0; `CurrQuestID_*` and `CurrentCompletedQuestID_*` 0; `QuestKillID` 3 rows / 0 scoped | **0 / 4,244** | **client-cannot** | `PlayerCondition` is a generic condition graph (not keyed by quest) and references only 8 scoped quest IDs in one field; cannot represent any/all/breadcrumb prerequisites. |
| **Giver / finisher** | `ItemSparse.StartQuestID` (only client table.column that ties a giver to a quest) | **206 distinct quests / 211 rows** in scope (**4.85%** of 4,244); 560 distinct / 567 rows client-wide; 470 distinct in `QuestV2` | **partial (item-start only, 4.85%)** | No NPC or object giver/finisher column exists (`Creature`, `GameObjects` carry no quest fields); no finisher column anywhere. Client can be a tier-0 **source-item check** for 206 quests only. |
| **Item / choice rewards** | No quest-keyed reward table; `ItemSparse.StartQuestID` is a start, not a reward; `ItemEffect`/`ItemXItemEffect` are item use/equip spells | **0 / 4,244** | **client-cannot** | No table.column maps quest ID → item/choice reward. |
| **Reputation rewards** | `QuestFactionReward` 2 rows (`ID` 1..2, `Difficulty_0..9`; no `QuestID` column); `Faction` 253 rows carries faction metadata only | **0 / 4,244** | **client-cannot** | Table is a 2-row difficulty/tier table, not quest-keyed. |
| **Money** | `QuestMoneyReward` 100 rows, `ID` 1..100, `Difficulty_0..9` (`Difficulty_1..7` = 100 non-zero rows each; `Difficulty_0/8/9` = 0); no `QuestID` column; values rise with `ID` like a level table | **0 / 4,244** | **client-cannot** | 100 rows for 4,244 quests; ID range 1..100 is a **quest-level index**. 92 of those IDs numerically collide with scoped quest IDs — an ID-space hazard, not a join. |
| **XP** | `QuestXP` 100 rows, same shape (`ID` 1..100; `Difficulty_1..7` 100 non-zero each; `Difficulty_0/8/9` 0); no `QuestID`. Related curves: `LevelExperience` 123 rows (`Level` 1..123, `Experience` 123/123 non-zero), `ContentTuning` 104 rows (`XpMultQuest` 104/104 non-zero) | **0 / 4,244** | **client-cannot (per-quest XP)** | Per-quest XP is absent; only level/difficulty tables exist. `LevelExperience` goes to level 123 — modern residue, not verified as 1.60.1 live. |
| **Spawns — NPC** | `Creature` has no position columns; `CreatureDifficulty` (190 rows; 86 matched) has levels, no positions; no spawn table. `CollectableSourceVendorSparse` has `CreatureID` + `VendorPosition_0..2` but is a modern collectable/housing vendor table (items 135,684–275,539; **0** items in world item scope; 110/174 distinct creatures overlap) | **0 / 10,119** | **client-cannot** | No client table maps NPC ID → spawn coordinates. `CollectableSourceVendorSparse` 2,021 rows / 110 scoped creatures is vendor-position data for a modern collection system, not spawns. |
| **Spawns — object** | `GameObjects.Pos_0..2` (plus `Rot_0..3`, `Scale`, `TypeID`, `DisplayID`) | **642 / 6,645** scoped objects have a client row, **642** have non-zero position (**9.66%**); 1,524/1,526 client-wide non-zero (2 rows at 0,0,0) | **partial (9.66%)** | 6,003 scoped objects have no row. Client-only 884 rows not in scope. |
| **Item sources (drops / holders)** | No loot table (`ItemDisenchantLoot` 54 rows, `ItemSalvageLoot` 527 rows are disenchant/salvage stubs; no CreatureLoot/GameObjectLoot). `CollectableSourceVendorSparse` 3,568 rows / 1,181 distinct `VendorItemID` has **0** overlap with scoped items (207 distinct resolve `ItemSparse`; IDs 135,684–275,539) | **0 / 14,889** | **client-cannot** | No client drop table; the only vendor-like table is modern collection/housing (`CollectableSourceInfo` 1,283 rows, all `SourceTypeEnum=3`). |
| **Mechanics / steps (prose)** | No quest prose/step table; `QuestObjective` 0 rows; `QuestPOIBlob` 0 scoped quests; `Spell.Description_lang` 18,371 spells is spell prose, not quest steps | **0 / 4,244** | **client-cannot** | Same gap as quest text. |
| **Flights** | `TaxiNodes` 101/101 named; `Pos_0..1` non-zero 99/101; `ContinentID` resolves `Map` 101/101. `TaxiPath` 328 rows: 314/328 have both `FromTaxiNode`/`ToTaxiNode` resolving; 286 `Cost` non-zero. `TaxiPathNode` 10,965 rows: all 10,965 `PathID` resolve; all 10,965 `ContinentID` resolve `Map`; 327 distinct paths; `Loc_0..2` geometry; 35 `Flags` non-zero, 29 `Delay` non-zero | **101 nodes / 328 paths (314 fully node-resolved) / 10,965 path nodes** | **client-can** | 14 `TaxiPath` rows have a dangling node reference; 1 of 328 paths unused by `TaxiPathNode`. EG's 64 flight nodes all resolve `TaxiNodes` (64/64). |
| **Zone POIs** | `AreaPOI` 372/372 named; `Description_lang` 150/372 non-empty; `Pos_0..2` non-zero 372/372; `AreaID > 0` 177 rows / 111 distinct IDs and **177/177 resolve** `AreaTable`; `AreaID = 0` 79; `AreaID < 0` 116; `ContinentID` resolves `Map` 372/372; `Importance` non-zero 63; `AreaPOIState` 20 rows, 20/20 link, 17 descriptions non-empty | **177 / 372 rows AreaID-linked (47.6%), 111 distinct areas** | **client-can (with stated partial linkage)** | 195 rows (79 zero + 116 negative `AreaID`) do not resolve `AreaTable`; still named/positioned. `PAGES.md`'s 111 linked AreaIDs reproduced. |

### 2.1 Lookup traps (recorded so no card joins them by accident)

- **`QuestXP` / `QuestMoneyReward`** are keyed by quest-level index (`ID` 1..100), not quest IDs.
  92 of those values coincide numerically with scoped quest IDs (range overlap) — a join would
  produce 92 plausible-looking wrong rows.
- **`QuestFactionReward`** has `ID` 1..2 only (difficulty/tier table) — not quest-keyed.
- **`CollectableSourceVendorSparse.CreatureID`** overlaps 110 scoped NPC IDs, but its
  `VendorItemID`s are modern (0 scoped item overlap). Do not treat this as a vanilla vendor source.

---

## 3. Per entity kind — client census

Counts are client-wide unless "scoped" is stated; label counts are named/total.

| Entity kind | Client tables (rows; key columns) | Client coverage / joins | Verdict |
| --- | --- | --- | --- |
| **Quests** | `QuestV2` 6,715 (ID, UniqueBitFlag, UiQuestDetailsThemeID); `QuestInfo` 7 (7 named); `QuestLine` 3 (3 named); `QuestLineXQuest` 22; `QuestPOIBlob` 57; `QuestPOIPoint` 121; `QuestSort` 39 (39 named); `QuestLabel` 2; `QuestFeedbackEffect` 256; `QuestXP` 100; `QuestMoneyReward` 100; `QuestFactionReward` 2; `QuestObjective` **0**; `QuestV2CliTask` **0**; `QuestHub` **0**; `QuestDrivenScenario` **0**; `QuestXGroupActivity` **0** | 3,535/4,244 scoped quests have a `QuestV2` row; 709 absent; 3,180 client-only IDs. No per-quest content columns. `QuestPOIBlob` covers 22 client-only quests. | **IDs only; content client-cannot** |
| **NPCs** | `Creature` 190 (190 named; 3 titled; 86 scoped); `CreatureDifficulty` 190 (170 `MinLevel>0`, 169 `MaxLevel>0`; 86 scoped; 82/86 exact level match to scoped NPC level); `CreatureXDisplayInfo` 287 (89 scoped); `CreatureDisplayInfo` 14,238; `CreatureDisplayInfoOption` 87,928; `CreatureDisplayInfoExtra` 8,995; `CreatureLabel` 1,725; `CreatureFamily` 27; `CreatureType` 13; `CreatureSoundData` 625 | 86/10,119 names (0.85%); 86 levels; no positions; 104 client-only creatures | **client-cannot for NPC pages** (fragment only) |
| **Objects** | `GameObjects` 1,526 (1,421 named, 1,524 positioned, type 5:1,521 / 48:3 / 38:2); `GameObjectDisplayInfo` 3,282; `GameObjectLabel` 1 | 642/6,645 matched (9.66%) with name + position; 884 client-only; 6,003 scoped absent | **partial (9.66%)** |
| **Items** | `Item` 32,080 (icon non-zero 30,462); `ItemSparse` 25,300 (names 25,300; desc 4,979; 14,207 scoped); `ItemSearchName` 12,013 (all in `ItemSparse`); `ItemEffect` 12,727; `ItemXItemEffect` 12,714 (9,050 distinct items; 12,690/12,713 resolve; 12,514 effect rows resolve `SpellName`; 7,282 distinct spells); `ItemSet` 545; `ItemSetSpell` 1,516; `ItemClass` 17; `ItemSubClass` 100; `ItemNameDescription` 93 (441 `ItemSparse` rows resolve); `ItemLimitCategory` 53 (32 named); `ItemExtendedCost` 1,102; `ItemBonus*`; `ItemDamage*` 100 each; `ItemArmorTotal/Shield/Quality` 100 each; `ItemPriceBase` 1,300; `ItemDisplayInfo` 42,698; `ItemModifiedAppearance` 16,917; `ItemAppearance` 9,128 | 14,207/14,889 scoped items named (95.4%); 667 scoped have `Item` but no `ItemSparse`; 15 have neither; 682 no `ItemSparse`; 4,990 scoped rows have slot-0 stat pair, **5,009** any slot, 8,704 client-wide; 6,780 `Item` IDs lack `ItemSparse` | **client-can (item fields) + new stats/effects/name-descriptions** |
| **Spells** | `SpellName` 33,191 (33,178 named); `Spell` 33,188 (desc 18,371; subtext 4,786; aura 8,233); `SpellMisc` 33,167 (33,056 distinct spells; icon non-zero 33,025 rows / **32,914 distinct spells**; school mask non-zero 33,105; cast index resolved 33,053; range 33,046; duration 15,612); `SpellEffect` 44,526 (33,174 spells; 33,171 resolve `Spell`); `SpellCategories` 11,080 (11,071 spells); `SpellLevels` 13,195; `SpellCooldowns` 4,589 (4,588 spells; recovery non-zero 624; category 1,853); `SpellAuraOptions` 12,761; `SpellTargetRestrictions` 4,658; `SpellClassOptions` 6,126; `SpellCastingRequirements` 3,324 (min faction 2; required areas 310); `SpellReagents` 3,337 (9,697 reagent refs; 9,696 resolve `Item`; 740 distinct items); `SpellTotems` 1,124; `SpellShapeshift` 3,459; `SpellXSpellVisual` 21,238; `SpellItemEnchantment` 2,220 (2,219 named); `SpellCategory` 270; `SpellRange` 61; `SpellCastTimes` 73; `SpellDuration` 137; `SpellDispelType` 11; `SpellMechanic` 36; `SpellFocusObject` 246 | All 33,188 `Spell` IDs join `SpellName`; 3 name-only rows; icon 99.2% of `Spell` IDs; reagents resolve to `Item` IDs 9,696/9,697 refs | **client-can (rich spell pages, zero world)** |
| **Zones / areas** | `AreaTable` 1,421 (both name cols 1,421; parent 1,229 all resolve; exploration level >0 706; continent 75 distinct, 1,389 resolve `Map`; faction group mask 71); `WMOAreaTable` 52,737 (7,751 named); `AreaGroupMember` 668 (all resolve `AreaID`); `AreaTrigger` 333 (333 positioned, 333/333 `ContinentID` resolve `Map`, radius 288, non-zero shape 45); `AreaTriggerActionSet` 246; `QuestSort` 39 | 90/90 positive + 28/28 negative scoped zone IDs resolve; NPC zone 77/80; object zone 75/78 | **client-can** |
| **Item sets** | `ItemSet` 545 (all named; 541 with ≥1 slot; 3,141 slots, all resolve `Item`, 1,185 resolve `ItemSparse`; PAGES measured 237 fully nameable via client+world); `ItemSetSpell` 1,516 rows / 544 distinct sets / 806 distinct spells; 1,507 rows resolve a spell with non-empty `Spell.Description_lang`; all thresholds >0 (6 distinct) | 544/545 sets have bonus-spell rows; bonus text available as client spell descriptions for 1,507/1,516 rows | **client-can (incl. bonus spells — new)** |
| **Dungeons / encounters** | `Map` 81 (81 named; description non-empty **6**; instance type 43 dungeon / 15 raid / 5 type 3 / 18 type 0; `AreaTableID` resolves 29/81); `DungeonEncounter` 403 (403 named; 50 distinct `MapID`; 49 resolve, 401/403 rows; `Faction` resolve 0; icon 0); `MapDifficulty` 146 (142 resolve `Map`; reset non-zero 60; max players 128; message 21 named); `LFGDungeons` 76 (76 named; 76 resolve `Map`; `MinGear` 0); `GroupFinderActivity` 116 (116 named; 116 resolve `Map`; `AreaID` 0 resolve; min/max level 115) | 1 map ID (3002) has no `Map` row; 14 encounter rows on it; 6 maps have descriptions; 363/403 encounters `DifficultyID=0` per PAGES | **client-can (names/encounters/map metadata)** |
| **Factions** | `Faction` 253 (253 named; 59 described; `ReputationIndex>0` 74; `ParentFactionID` non-zero 24); `FactionTemplate` 454 (453 resolve `Faction`); `FactionGroup` 4 | `ItemSparse.MinFactionID` 521 rows / 25 distinct, all resolve `Faction` | **client-can** |
| **Skills / professions** | `SkillLine` 154 (154 named; 56 described); `SkillLineAbility` 7,854 (130 distinct skills; 7,854/7,854 skill resolve; 6,733 rows / 6,269 distinct spells resolve `SpellName` out of 7,390 distinct; `MinSkillLineRank` 1..150; trivial high/low non-zero **2,547** each; `AcquireMethod` non-zero 861; `TradeSkillCategoryID` non-zero 2,570; `NumSkillUps` 6,797 = 1); `SkillLineCategory` 9; `SkillRaceClassInfo` 186 (186 skill resolve; `MinLevel>0` 10); `TradeSkillCategory` 216 (216 named; 216 skill resolve; 194 parent resolve); `TradeSkillItem` 3,260 (**ID, ItemLevel only — no item/skill link**); `Profession` 12 (12 skill resolve); `SpellReagents` 3,337 spells | 130/154 skill lines have ability rows; 6,269 spells link through skills; 2,547 rows carry trivial rank ranges; reagent items resolve 9,696/9,697 refs | **client-can (skills/recipes/reagents — new detail)** |
| **Mounts** | `Mount` 144 (144 named; `Description_lang` 0; `SourceText_lang` 0; `SourceSpellID` resolves 139/144); `MountXDisplay` 219; `MountType` 30; `MountCapability` 27; `MountTypeXCapability` 31 | no world link; **client residue — unverified** per PAGES | **client-only catalogue (unverified)** |
| **POIs** | `AreaPOI` 372 (372 named; 150 described; 177 `AreaID>0` / 111 distinct resolve; 79 zero; 116 negative; 372 positioned; 372 `ContinentID` resolve `Map`); `AreaPOIState` 20 (20/20 link; 17 described); `VehiclePOIType` 1 | 177/372 rows linked to 111 areas; 195 unlinked | **client-can (partial linkage)** |
| **Taxi / flights** | `TaxiNodes` 101 (101 named; 99 positioned; 101/101 `ContinentID` resolve `Map`; `MountCreatureID` non-zero 92, resolve `Creature` 0); `TaxiPath` 328 (314 both nodes resolve; 286 cost non-zero); `TaxiPathNode` 10,965 (all `PathID` resolve; all `ContinentID` resolve `Map`; 327 distinct paths); `LoadingScreenTaxiSplines` 18 | EG 64 flight nodes resolve `TaxiNodes` 64/64 | **client-can** |
| **Map art / maps** | `Map` 81; `UiMap` 60 (60 named); `UiMapArt` 144; `UiMapArtTile` 1,672 (all resolve `UiMapArt`); `UiMapXMapArt` 60; `UiMapAssignment` 61 (61/61 resolve `UiMap` and `Map`; 54 resolve `AreaID`); `UiMapArtStyleLayer` 6; `WorldMapOverlay` 1,081 (1,081 `AreaID_0` resolve; 69/16/3 on slots 1/2/3); `WorldMapOverlayTile` 1,739 (all resolve overlay) | full metadata joins; tile file IDs only (assets not extracted) | **client-can (metadata)** |
| **Talents / classes** | `Talent` 432 (descriptions 0; `SpellID` 1 distinct / 0 resolve; `SpellRank_0` 416 distinct resolve); `TalentTab` 27 (27 named; descriptions 0; 432 talents resolve a tab); `NumTalentsAtLevel` 80; `ChrClasses` 9 (9 named); `ChrRaces` 58 (58 named; lore desc 34; faction 58 non-zero, 52 resolve); `ChrRaceRacialAbility` 40 (40 named); `ChrSpecialization` 10 (10 named); `ChrClassesXPowerTypes` 15; `CharBaseInfo` 56 | class names usable; talents are **client residue — unverified** (empty descriptions, `ClassID` 0 per PAGES) | **classes client-can; talents residue** |
| **Achievements** | `Achievement` 493 (493 titled; 394 described; 493 `Instance_ID` non-zero; 493 resolve category; 491 resolve criteria tree; 1 reward item, resolves); `Achievement_Category` 56 (56 named); `Criteria` 3,413 (3,252 `Asset` non-zero); `CriteriaTree` 6,799 (5,661 described) | no scoped live-content reference; **client residue — unverified** | **client-only residue** |
| **Transports** | `TransportAnimation` 1,016 rows / 49 distinct `TransportID` (positions + `SequenceID`, `TimeIndex`) | no world link; client-only | **client-can (catalogue)** |
| **Titles** | `CharTitles` 41 (41 named in both name columns) | no scoped reference; residue | **client-only residue** |
| **Prose / text tables** | `BroadcastText` 205 (153 `Text_lang`, 89 `Text1_lang`); `MailTemplate` 114 (114 body); `GameTips` 72 (72 text; `Max_level>0` 72); `EmotesTextData` 1,350 (1,334 text); `GlobalStrings` 27,404; `LoreText` 0; `PageText` absent; `QuestV2CliTask` 0 | none keyed to quests/NPCs/items | **client-only flavour; not entity-linked** |
| **Formula / curve tables** | `LevelExperience` 123 (Level 1..123, Experience 123/123 non-zero); `PlayerExpectedStat` 1,107; `ExpectedStat` 133; `RandPropPoints` 300; `ItemPriceBase` 1,300; `ItemDamage*` 7×100 + `ItemDamageAmmo` 1,000; `ItemArmorTotal/Shield/Quality` 100 each; `DurabilityCosts` 100 | modern-shaped (levels to 123); no world join | **client-only formula data — residue caution** |
| **Vendor/collectable (modern)** | `CollectableSourceVendor` 4,431; `CollectableSourceVendorSparse` 3,568 (174 creatures; 1,181 items; 49 areas; 2,021 rows on 110 scoped creatures; 0 scoped item overlap); `CollectableSourceInfo` 1,283 (all `SourceTypeEnum=3`, item-appearance/housing descriptions) | 0/3,568 rows point to scoped items; modern IDs 135,684–275,539 | **exclude (modern housing system)** |

---

## 4. Client-first audit of ORACLE.md rules v1

**Result: zero full promotions.** Every field currently assigned to QuestieDB v2, Polestar or EG
Link has a measured first-party gap; five fields already at client (item basics, spell, zone,
flights, zone POIs) are confirmed at the coverage stated. Partial client holds are flagged so the
Oracle can use them as tier-0 **checks/fills** without changing precedence.

| Field | Rules v1 primary | Measured client coverage | Audit verdict |
| --- | --- | ---: | --- |
| Item name/quality/level/req level/slot/price/icon | **client** (+ world name fill) | 14,207/14,889 (95.4%) have `ItemSparse`; icons 14,184/14,207; 667 name-fill items confirmed | **Keep client primary; gap for 682 scoped items (4.6%) justified** |
| Spell name/text/subtext | **client** | 100% names (33,178/33,188 spells), desc 55.3%, subtext 14.4% | **Keep; no gap. Add icon from `SpellMisc` as new field** |
| Zone name | **client** | 1,421/1,421 names; 90/90 + 28/28 scoped zone IDs resolve | **Keep; no gap** |
| NPC / object name | QuestieDB v2 | NPC 86/10,119 (0.85%); object 642/6,645 (9.66%) | **Confirmed client gap; keep world primary** |
| Quest title / level / zone | QuestieDB v2 | 0/4,244 (0%) — `QuestV2` has no such columns | **Confirmed client gap** |
| Quest side / races / classes / min_level / type | Polestar | 0/4,244; `QuestInfo` 7 unjoinable rows | **Confirmed client gap** |
| Quest text | EG Link | 0/4,244; `QuestObjective` 0 rows; no quest-keyed text | **Confirmed client gap** |
| Typed objectives | Polestar | 0/4,244; `QuestPOIBlob` 57 rows / 22 client-only quests | **Confirmed client gap** |
| Prerequisites | Polestar | 0/4,244; `QuestLineXQuest` 22 client-only links; PlayerCondition 8 scoped refs, unkeyed | **Confirmed client gap** |
| Giver / finisher | QuestieDB v2 | item-start 206/4,244 (4.85%); NPC/object giver 0; finisher 0 | **Partial: client tier-0 check for item-start only; otherwise gap** |
| Item / choice rewards | Polestar | 0/4,244 | **Confirmed client gap** |
| Reputation rewards | QuestieDB v2 | 0/4,244; 2-row level/tier table | **Confirmed client gap** |
| Money | EG Link | 0/4,244; `QuestMoneyReward` 100 level-index rows | **Confirmed client gap** |
| XP | omitted | 0/4,244; `QuestXP` 100 level-index rows | **Confirmed client gap (keep omitted)** |
| Spawns (NPC / object) | QuestieDB v2 (+Polestar fallback) | NPC 0/10,119; object 642/6,645 (9.66%) positions | **NPC gap confirmed; object partial only** |
| Item sources (drops / holders) | Polestar | 0/14,889; no loot table | **Confirmed client gap** |
| Mechanics / steps (prose) | Polestar | 0/4,244 | **Confirmed client gap** |
| Flights | **client** | 101 nodes; 328 paths (314 node-resolved); 10,965 path nodes | **Keep; note 14 dangling path rows** |
| Zone POIs | **client** | 372 named/positioned; 177/372 rows map to 111 areas (47.6%) | **Keep; linked subset is 47.6%, rest is world/absent** |

**Fields not in rules v1 that the client can supply (new tier-0 candidates for a rules v2
discussion — not applied here):** spell icon/cast/range/duration/school/cooldown/categories
(`SpellMisc` + families); item stat type + budget share (`ItemSparse.StatModifier_bonusStat_i` /
`StatPercentEditor_i`); item-set bonus spells/text (`ItemSetSpell`); item name descriptions
(`ItemNameDescription`); item→spell effects (`ItemEffect`/`ItemXItemEffect`); profession rank
ranges and reagents (`SkillLineAbility`, `SpellReagents`); map descriptions (6 maps); map/art
coverage metadata (`UiMap*`, `WorldMapOverlay`); NPC level for 86 scoped NPCs (`CreatureDifficulty`,
82/86 agree); object coordinates for 642 scoped objects (`GameObjects`).

---

## 5. "Everything the client can give" — ranked client-only catalogue (zero world layers)

Ranked by (a) joins are complete, (b) the entity kind already has demand/roadmap status, (c) data
is not obviously modern residue. "Client-only" means shippable with zero world-layer rows; world
layers can later add more, but nothing here needs them.

1. **Zones / areas** — `AreaTable` 1,421 names + 1,229 parent links + 706 exploration levels +
   75 continents; `WMOAreaTable` 7,751 named; `AreaGroupMember` 668; `AreaTrigger` 333 positions;
   `QuestSort` 39 named negative-zone buckets.
2. **Spells (rich pages)** — 33,188 spells: names 33,178; descriptions 18,371; aura text 8,233;
   subtext 4,786; **icons 32,914 distinct spells** via `SpellMisc.SpellIconFileDataID`; cast index
   33,053; range 33,046; duration 15,612; school 33,105; categories 11,071; levels 13,195;
   cooldowns 4,588; target rules 4,657; class options 6,126; aura options 12,759; requirements
   3,324; **reagents 3,337 spells / 9,697 refs**; totems 1,124; shapeshift 3,459.
3. **Items (detailed)** — 25,300 named `ItemSparse` rows (14,207 scoped); descriptions 4,979;
   **stat type + budget share 8,704 client / 5,009 scoped**; name descriptions 441 rows;
   `ItemEffect` → 7,282 distinct spells across 9,050 items; required skill 2,135; min faction
   521 rows / 25 factions; limit category 246 resolve; prices; icons 30,462 `Item` rows.
4. **Item sets** — 545 names; 3,141 slots (all resolve `Item`); **bonus spell links 1,516 rows /
   544 sets / 806 spells**, 1,507 with client spell description (set bonus text candidate).
5. **Flights / taxi network** — 101 named nodes (99 positioned), 328 paths (314 node-resolved,
   286 costed), 10,965 path nodes (all resolve path + map, 327 distinct paths) with 3-D geometry,
   flags and delays.
6. **Map / art metadata** — `Map` 81 named (6 described); `UiMap` 60; `UiMapArt` 144;
   `UiMapArtTile` 1,672; `UiMapXMapArt` 60; `UiMapAssignment` 61 (all resolve `UiMap`+`Map`);
   `WorldMapOverlay` 1,081 (`AreaID_0` resolves 1,081); `WorldMapOverlayTile` 1,739.
7. **Skills / professions** — 154 skill names; 7,854 ability rows across 130 skills (6,269
   distinct spells resolve); 2,547 rows with trivial rank ranges; 2,570 trade-skill category rows;
   216 `TradeSkillCategory` names; 186 `SkillRaceClassInfo`; 12 `Profession`; 3,337 recipe spells
   with reagents (9,696/9,697 refs resolve item IDs).
8. **Dungeons / maps** — 81 map names; 403 named encounters across 49 resolved maps; 146
   `MapDifficulty` (142 map-resolved; 60 reset intervals, 128 max-player values); 76 `LFGDungeons`;
   116 `GroupFinderActivity`; 9 `BattlemasterList`.
9. **Factions** — 253 names, 59 descriptions, 74 reputation factions, 24 parent links; 454
   `FactionTemplate` (453 resolve); 4 `FactionGroup`.
10. **Area POIs** — 372 named, 150 described, 372 positioned; 177 rows → 111 resolved areas;
    20 `AreaPOIState` (17 described).
11. **Classes / races** — 9 class names; 58 race names (34 lore descriptions, 52 resolve factions);
    40 racial abilities; 10 specializations; 432 talents with 416 resolvable rank-0 spells
    (descriptions empty — residue caution).
12. **Objects (client fragment)** — 1,526 named objects, 1,524 positioned, type/display IDs;
    642 of these in the scoped world object set.
13. **NPCs (client fragment)** — 190 named creatures, 190 level rows, 287 display links,
    14,238 display models; 86 in the scoped NPC set.
14. **Mounts** — 144 names, 139 source-spell links (residue caution).
15. **Titles / achievements / texts** — `CharTitles` 41; `Achievement` 493 titles / 394
    descriptions + 3,413 criteria / 6,799 tree rows; `BroadcastText` 205; `MailTemplate` 114;
    `GameTips` 72; `EmotesTextData` 1,350; `GlobalStrings` 27,404.
16. **Transports / formula tables** — `TransportAnimation` 1,016 rows / 49 transports;
    `LevelExperience` 123; `PlayerExpectedStat` 1,107; `ExpectedStat` 133; `RandPropPoints` 300;
    `ItemPriceBase` 1,300; damage/armor formula tables (100 rows each; `ItemDamageAmmo` 1,000).

---

## 6. Limits, what was not checked, follow-ups

- **Counts only**; no world-layer names, text, or IDs are reproduced. Scopes are world:questie v2
  ID sets; client-only IDs are counted separately. Rows-with-value are measured by SQL; no
  sampling/extrapolation.
- **Not checked / not claimed:** semantic correctness of modern-shaped client rows (the 1.60.1
  export carries modern-format tables: `Achievement`, `Mount`, `ChrRaces`, `Talent`,
  `LevelExperience` to level 123, `ItemSetSpell` thresholds, `CollectableSource*`); in-game UI
  verification; Blizzard API coverage (separate card `t_1623400a`); assets/icons/rendering;
  localization beyond enUS; per-field hotfix attribution; world-layer quality or conflicts;
  row-level content inspection of the 476 non-entity populated tables (scanned by column and
  keyword only).
- **Known anomalies carried forward:** `GameObjects` is the placed subset (t_10bfed2c;
  `docs/evidence/GAMEOBJECTS-ANOMALY.md`: DBD layout matches exactly, 1,526 rows, EG `object_details` is the
  complementary server-side population — not an export error); 652 placeholder-named fields in
  247 tables (WoWDBDefs spike) could hide unnamed world-relevant columns; `SpellCastTimes`
  (73 rows) resolves 33,053 spells but has no `SpellID` column of its own (indexed via
  `SpellMisc.CastingTimeIndex`); 14 `TaxiPath` rows have dangling nodes; 1 `MapID` has no `Map`
  row; 15 scoped items are absent from `Item`; `ItemSparse` quality 0 on 1,567 client rows;
  195 `AreaPOI` rows have non-resolving `AreaID`.
- **Follow-ups:** (1) verify client-residue tables against the live 1.60.1.71542 UI; (2) inspect
  the 652 placeholder fields in `_columns` for extra world-relevant columns;
  (3) verify item-stat encoding (stat type + `StatPercentEditor` budget share) against known items
  before rendering any computed stat; (4) verify `ItemSetSpell` thresholds/bonus text in client;
  (5) decide whether to add client-only fields to Oracle rules v2; (6) re-run this census against
  the PTR `1.60.2.71567` export to see if quest columns appear (none expected per schema).

---

## 7. Out of scope (what this brief explicitly does not do)

- No code, no schema/OpenAPI/eval changes, and **no edit to `PLAN.md`, `ORACLE.md`, `PAGES.md`**
  or any other file beyond this report.
- No rules-v2 bump or oracle field-table edit (that is a follow-up decision, §8).
- No data import, no extraction of world values, no asset/icon extraction, no legal/licence
  analysis, no Blizzard-API audit.
- No claim that modern-shaped client rows are live in 1.60.1 (that requires live UI/oracle
  verification; flagged as residue where relevant).
- No page design or roadmap rework.

## 8. Open decisions (owner)

1. **Rules v2 fields:** add the new client-only fields (spell icon/cast/range/duration/reagents,
   item stat allocation, `ItemSetSpell` bonuses, `SkillLineAbility` thresholds) to the Oracle field
   table, or keep them page-only features outside the Oracle?
2. **Client-residue policy:** confirm that `Achievement`, `Mount`, `ChrRaces` modern rows,
   `Talent`, `LevelExperience` and `CollectableSourceVendor*` remain "client residue — unverified"
   (excluded from pages) until verified in the live client.
3. **Item-start giver split:** should "Giver / finisher" be split so the client's
   `ItemSparse.StartQuestID` (206/4,244) can be tier 0 for "started by item", while NPC/object
   giver and finisher stay world-tier?
4. **Object coordinates:** expose `GameObjects` positions for 642/6,645 scoped objects with an
   explicit 9.66% coverage caveat, or withhold until spawn coverage is uniform? Same question for
   the 86 scoped `CreatureDifficulty` NPC levels (0.85%).
5. **Item stats without inventing values:** display raw stat type + budget share only, or withhold
   until a documented client formula is validated?
6. **Coverage in provenance:** should the page drawer print the measured client coverage %
   alongside world-layer sources (e.g. "client 0/4,244 for quest text")?

## 9. Smallest first slice (one card proof)

**Spell enrichment from the client alone (zero world layers)** — add client-only fields to the
live spell page/API for one spell (`SpellMisc.SpellIconFileDataID`, cast time via
`SpellMisc.CastingTimeIndex` → `SpellCastTimes`, range via `SpellRange`, duration via
`SpellDuration`, school mask, and reagents via `SpellReagents` + `ItemSparse`/`Item`). Checkable
acceptance: for a chosen live spell, the response carries icon FileDataID, cast/range/duration
indices with labels, and reagent item names/IDs from the client; corpus check reports 32,914/33,188
spells with non-zero icon and 3,337 spells with reagent rows; missing states stay explicit
(`empty` vs `missing`); no world-layer row is read. This proves the client-first enrichment
pattern without touching the Oracle or any world field.

---

## Appendix A — 147 entity tables in the pinned client export (from PAGES.md Appendix A, same DB)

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

## Appendix B — SQL reproduction patterns

All counts in this report come from the pinned export with these patterns (run in `sqlite3` or
Python `sqlite3`; world scope IDs loaded as a temporary table):

```sql
-- populated filter / census
SELECT name FROM sqlite_master WHERE type='table';
PRAGMA table_info('ItemSparse');
SELECT count(*) FROM ItemSparse;

-- named / empty / NULL (empty vs missing)
SELECT count(*) FILTER (WHERE trim(coalesce(Name_lang,'')) <> ''),
       count(*) FILTER (WHERE Name_lang IS NULL),
       count(*)
FROM SpellName;

-- join-coverage (example: ItemSparse in scope)
ATTACH '/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite' AS w;
SELECT count(*) FROM ItemSparse WHERE ID IN (SELECT id FROM w.items);

-- quest gap: schema of QuestV2 and empty intent tables
PRAGMA table_info('QuestV2');          -- ID, UniqueBitFlag, UiQuestDetailsThemeID
SELECT count(*) FROM QuestObjective;   -- 0
SELECT count(*) FROM QuestV2CliTask;   -- 0

-- level-index hazard (do NOT join on ID)
SELECT min(ID), max(ID), count(*) FROM QuestXP;          -- 1..100
SELECT count(*) FROM QuestMoneyReward WHERE Difficulty_1 <> 0;

-- flights
SELECT count(*) FROM TaxiPath p
WHERE NOT EXISTS (SELECT 1 FROM TaxiNodes a WHERE a.ID=p.FromTaxiNode)
   OR NOT EXISTS (SELECT 1 FROM TaxiNodes b WHERE b.ID=p.ToTaxiNode); -- 14

-- item stats (bonusStat + budget share)
SELECT count(*) FROM ItemSparse
WHERE (StatModifier_bonusStat_0 > 0 AND StatPercentEditor_0 <> 0); -- 8,567 client-wide

-- area POI linkage
SELECT count(*) FROM AreaPOI WHERE AreaID > 0 AND AreaID NOT IN (SELECT ID FROM AreaTable); -- 0
SELECT count(*) FROM AreaPOI WHERE AreaID = 0;   -- 79
SELECT count(*) FROM AreaPOI WHERE AreaID < 0;   -- 116
```

*End of brief. No code, schema, OpenAPI, eval CSV, or `PLAN.md`/`ORACLE.md`/`PAGES.md` line was
changed.*
