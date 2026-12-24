# CLIENT-DISCOVERY-2.md — install-wide discovery, quest-relationship evidence first

Status: **research brief only** (docs only; no code, no schema/OpenAPI/eval change, no edit to
`CLIENT-COVERAGE.md` or any other committed doc).
Date: 2026-12-22. Card: `t_50e2cf47`. Owner directive: *"run more discovery on the client data.
Research everything that can be pulled from it. People have been data mining WoW for decades now."*

## Build / source pins (every count below is tied to one of these)

| Pin | Value | Use |
| --- | --- | --- |
| Client build | `1.60.1.71542`, key `8974db196b2e67b4609f41ce1a88f552`, enUS, `dbcache_status=applied` | `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/.build.info` |
| Client export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`, 156,950,528 B, 1,165 tables (1,161 DB2 + 4 exporter metadata), `exported_at=2026-12-22T01:34:11Z`, tool `v0.2.0` | THE export scope. `CLIENT-COVERAGE.md` measured this file only. |
| ID scope | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite`: 4,244 quests, 10,119 NPCs, 6,645 objects, 14,889 items; `quest_relations` 6,451 rows | ID scopes only; every row carries `source_commit=5a68449a377a079b5266ded5ce8bcc132586de17`, `target_build=1.60.1.69893` |
| Addon metadata | `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns/QuestieDB/QuestieDB_Forever.toc`, 18 MB, 135,419 lines, 129,285 metadata keys, commit `5a68449a377a…`, build time `2023-11-14T22:13:20Z`, addon v1.1.16 | The install-wide, client-DB2-independent evidence source. Its data target is `1.60.1.69893` (the world import stamps the same pin). |
| Build DB schema | `/home/ian/notthott-external/WoWDBDefs`, master pin `8121761`, 1,351 `definitions/*.dbd`, `manifest.json` 1,351 entries | Which DB2s the build defines; build-block grep per table |

**Read this first:** the addon TOC and the world layer are pinned to **1.60.1.69893**; the client
export is **1.60.1.71542**. That 69893→71542 gap is real and is recorded on every count below.
The exact match between the addon edges and `quest_relations` is proof of shared provenance
(same commit), **not** proof of live 71542 fidelity.

---

## 0. Headline

1. **`CLIENT-COVERAGE.md`'s "quest prerequisites are client-cannot" is an export-scope (client
   DB2) verdict, not an install-wide one.** The local install carries a baked QuestieDB metadata
   store at `_forever_/Interface/AddOns/QuestieDB/QuestieDB_Forever.toc`. It holds **6,150 quest
   IDs** (6,147 scalar rows + 3 legacy array rows), **all 4,244 scoped quests**, names and
   required levels for all 4,244, a zone/sort for all 4,244, and prerequisite/chain fields for
   thousands: `preQuestSingle` on 2,176 scoped quests, `nextQuestInChain` on 1,931,
   `exclusiveTo` on 381, `breadcrumbs` on 161, `startedBy` on 4,144, `finishedBy` on 4,168.
2. **The existing 6,451-row `quest_relations` is exactly the scoped-source projection of those
   addon edges.** All 11 relation types match row-for-row (pre_quest_single 2,438, next_in_chain
   1,931, exclusive_to 1,157, breadcrumb 220, breadcrumb_for 215, in_group_with 202,
   pre_quest_group 178, child_quest 43, parent_quest 41, available_until_completed 20,
   available_starting_with 6; sum 6,451). The world layer is a source-scoped projection of the
   same commit `5a68449a377a`, not an independent extraction.
3. **So the honest verdict is split:** prerequisites/chain are **client-cannot from client DB2s**
   (0/4,244 in every quest-keyed client table) but **install-pullable from a third-party addon
   baked store** (GPLv3, 69893-pinned). They are not Blizzard client data. The ask-graphics
   `chain` view's QuestieDB dependency is therefore an addon-data dependency, not a client-DB2
   gap — and the 6,451 scoped edges are already complete for the 4,244 scoped quests.
4. **The export is complete for 1.60.1.71542 DB2s.** All 1,161 export tables have a 71542 DBD
   block; the 190 `manifest.json` entries not in the export are **other builds** (181 other-build,
   7 twelve-two, 2 1.60.2), and **none** has a 1.60.1.71542 block. No 71542 DB2 is missing.
   DBC/CSV file-level inventory was not run (the export is DB2-only; no CASC reader in this pass).
5. **NPC/object names re-test the same pattern:** client DB2 has 86/10,119 NPC names and
   642/6,645 object names; the addon baked store has 10,103/10,119 and 4,948/6,645. The install
   carries the content; the client DB2 does not.
6. **Recommended next cards:** (a) an addon baked-TOC extractor (CBOR/chunked TOC → normalized
   quest/NPC/object tables, 69893 pin, GPLv3 attribution); (b) a chain v1 schema card that uses
   the scoped-source 6,451 plus explicit outside-scope edges, with directed vs unordered handling
   and the 69893→71542 caveat; (c) a verification card for 69893→71542 drift on a sample.

---

## 1. What was read, and how

### 1.1 Install inventory (`/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft`)

| Path | What is there | Size / count | Relevance |
| --- | --- | --- | --- |
| `.build.info` | build `1.60.1.71542`, product `wowf`, key `8974db19…`, enUS | 697 B | build pin |
| `Data/data/data.000`–`data.015` | 16 CASC data shards, each 1,073,741,824 B (1 GiB) | ~16 GiB | client data container; not listed file-by-file in this pass |
| `Data/data/*.idx` (16) and `Data/wowf/*.idx` (16) | CASC/index shards | 1,245,184 B and 131,072 B each | indexing; not parsed |
| `_forever_/Cache/ADB/enUS/DBCache.bin` (+ `.tmp` files) | hotfix/DBCache | present | export reports `dbcache_status=applied` |
| `_forever_/Interface/AddOns/Questie` | Lua addon | 9.4 MB | consumes the baked metadata store |
| `_forever_/Interface/AddOns/QuestieDB` | Lua + six large generated TOCs (`_Forever` 18 MB, `_Mists` 55 MB, `_Cata` 46 MB, `_Wrath` 29 MB, `_TBC` 21 MB, `_Vanilla` 13 MB) | 192 MB total | **the baked metadata store** |
| `_forever_/Interface/AddOns/QuestieTrace` | Lua addon | 736 KB | quest trace/log UI |
| loose `.dbd` / `.dbc` / `.db2` / `.zip` / `.sqlite` anywhere under the install | — | **0 found** | no loose DB2/DBC/CSV/addon zip |
| loose FrameXML | — | not found under `Interface/` (only `AddOns`); client UI is in the CASC/EXE | not enumerated |

`find` for `*.dbd`, `DBCache*`, `*.db`, `*.sqlite`, `*.dbc`, `*.db2`, `*.zip`, `*.tar*`, `*.7z`
under the install returned only the DBCache temp files and the addon Lua/TOC/art files. There is
no loose client DB2, DBC, CSV or addon archive in the install tree.

### 1.2 How the counts were produced

- **Export tables/rows:** read-only `sqlite_master` + `count(*)` on
  `wowf-1.60.1.71542.sqlite` (1,165 tables: 1,161 DB2 + `_meta`/`_tables`/`_columns`/`_hotfixes`).
- **Build DB2 set:** diff `WoWDBDefs/manifest.json` (1,351 `tableName`/tableHash/FileDataID
  entries) against the export's 1,161 data tables; then a per-table `.dbd` BUILD-line grep for
  `1.60.1.71542` to classify the 190 differences. The parser and this grep are the whole
  enumeration; no CASC reader was needed for the DB2 schema set.
- **Addon TOC:** `QuestieDB_Forever.toc` is a metadata store, not a Lua data file. Keys are
  `## X-<Entity>-<id>-<fieldIndex>: <base64>`, with chunked values marked `~N~` and split into
  `…-<fieldIndex>-1..N`; scalar rows are `…-<id>-S`. Values are base64 → (zlib for chunked
  headers/IDs) → CBOR. The field index→name map is the addon's own `src/meta/questMeta.lua`
  (36 fields: 1 name, 2 startedBy, 3 finishedBy, 4 requiredLevel, 5 questLevel, 6 requiredRaces,
  7 requiredClasses, 8 objectivesText, 9 triggerEnd, 10 objectives, 11 sourceItemId,
  12 preQuestGroup, 13 preQuestSingle, 14 childQuests, 15 inGroupWith, 16 exclusiveTo,
  17 zoneOrSort, 18 requiredSkill, 19 requiredMinRep, 20 requiredMaxRep, 21 requiredSourceItems,
  22 nextQuestInChain, 23 questFlags, 24 specialFlags, 25 parentQuest, 26 reputationReward,
  27 breadcrumbForQuestId, 28 breadcrumbs, 29 extraObjectives, 30 requiredSpell,
  31 requiredSpecialization, 32 requiredMaxLevel, 33 availableUntilCompleted,
  34 availableStartingWith, 35 requiredRanks, 36 disabledByQuest). Presence of a table field is
  the scalar row's `p` bitmask (`1 << (fieldIndex-1)`); scalar fields are direct row keys.
- **ID scopes:** exact numeric joins to `world-questie…v2.sqlite` (`quests.id`, `npcs.id`,
  `objects.id`); no fuzzy matching. Counts are measured; no sampling/extrapolation.

### 1.3 Limits of this pass

- No CASC file-level listing (no cascette reader in this pass); DBC/CSV asset/string files were
  not enumerated. The export is DB2-only by construction.
- The addon TOC is a community snapshot (commit `5a68449a377a`, 2023-11-14, data target
  1.60.1.69893), not a live 71542 read. Counts are exact for that artifact; live 71542 drift is
  a verification item, not measured here.
- The addon's NPC/object/Item entities were inspected only for entity/name counts and the quest
  fields listed. Their full field schemas (spawns, loot, positions) were **not** exhaustively
  read, so spawn/loot re-tests are marked unverified rather than confirmed impossible.
- No world-layer text, client strings, or art values are quoted in this doc. IDs and counts only.

---

## 2. What the install contains beyond the export

### 2.1 Is the export a subset of the build's DB2 set?

| Set | Tables | Notes |
| --- | ---: | --- |
| `wowf-1.60.1.71542.sqlite` data tables | 1,161 | all have a 71542 `.dbd` block and matching layout/hash/FileDataID (per `docs/evidence/DEEP-SPIKE-WOWDBDEFS.md`) |
| `WoWDBDefs/manifest.json` entries | 1,351 | 1,161 match the export by name; **0 export tables are absent from the manifest** |
| manifest entries not in the export | 190 | **all are other builds**: 181 `other build`, 7 `12.2 only`, 2 `1.60.2 only`; **0** have a `1.60.1.71542` block |
| 71542 DB2s in manifest with an export row | 1,161 / 1,161 | the export is the complete 71542 DB2 set, not a subset with missing tables |

Examples of the 190 other-build entries (not 71542 tables): `Achievement_Criteria`,
`AreaAssignment`, `AreaGroup`, `CraftingItem`, `CreatureSpellData`, `DungeonMap`,
`GameObjectsClient`, `GlobalTable_PlayerCondition`, `Hotfix`, `Item-sparse`,
`ItemUpgrade`, `Package`, `QuestClassificationCondition` (12.2.0.71269 block),
`Treasure`, `UiMapPOI`, `WorldMapArea`, `WorldMapContinent`, plus 181 other-build entries.
They are schema for other branches/builds; they were not read for rows.

**Conclusion:** for build `1.60.1.71542` the export has every DB2 the pinned DBDefs manifest
defines. The "beyond our export" content is not a missing 71542 DB2; it is (a) the addon's baked
metadata store and (b) DBC/CSV/assets, which are outside the DB2 export and were not enumerated.

### 2.2 DBC / CSV

The export contains DB2 tables only; there are no DBC/CSV tables in it and no DBC/CSV table is
used by the Oracle. A file-level CASC inventory (what `.dbc`/`.csv`/assets exist in `data.000`–`015`)
was not run — that needs a CASC reader (the `cascette-rs` spike `t_69dfe8f9` is the existing
vehicle). This is a named gap, not a claim that the build has no DBC/CSV files.

### 2.3 The addon metadata store (the real "beyond the export" content)

`QuestieDB_Forever.toc` is a generated metadata store (18 MB, 135,419 lines, 129,285 keys), not a
Lua data file:

- `X-Quest-IDS` = **6,150** quest IDs (20 zlib chunks); scalar rows = **6,147 dicts + 3 legacy
  array rows** (IDs 7741, 97252, 97266). 5,366 IDs are in `QuestV2`; **4,244 IDs are in the
  4,244 scoped quests** (all of them).
- `X-Npc-*` / `X-Object-*` blocks: 13,811 NPC scalar rows (10,103 in the 10,119 NPC scope,
  16 scope-only NPCs) and 5,798 object scalar rows (4,948 in the 6,645 object scope,
  1,697 scope-only objects). Names: 13,751/13,811 NPC rows and 5,797/5,798 object rows.
- Nine non-English `X-l10n-<lang>-Quest/Item/Npc/Object` blocks (ruRU, deDE, zhCN, frFR, koKR,
  esES, esMX, ptBR, zhTW); there is no `enUS` block — base strings live in the scalar rows
  (field 1 name; field 8 objectives text is a table field with its own keys).
- The other branch TOCs (`_Mists` 55 MB, `_Cata` 46 MB, `_Wrath` 29 MB, `_TBC` 21 MB,
  `_Vanilla` 13 MB) are present but were not parsed; the Forever TOC is the live-build addon.

---

## 3. Quest-relationship evidence hunt (every candidate source)

### 3.1 Client DB2 candidates (export scope)

| Source | Rows / schema | Can yield a prerequisite/chain signal? | Coverage vs 6,715 `QuestV2` / 4,244 scoped | Verdict (client DB2) |
| --- | --- | --- | --- | --- |
| `QuestV2` | 6,715; only `ID, UniqueBitFlag, UiQuestDetailsThemeID` | No content/link columns | 3,535 scoped have a row; 709 scoped absent; 3,180 client-only | IDs only |
| `QuestLineXQuest` | 22 rows / 22 quests; `QuestLineID, QuestID, OrderIndex, Flags` | Quest-line membership, not prereq; all 22 are client-only, **0 scoped** | 0 / 4,244 | client-cannot for scoped prereq |
| `QuestInfo` | 7 rows; `InfoName_lang, Type, Modifiers, Profession` | No quest key; unjoinable | 0 / 4,244 | client-cannot |
| `QuestLine` | 3 rows; names/descriptions | No quest key | 0 / 4,244 (client-only) | client-cannot |
| `PlayerCondition` | 2,038 rows; `PrevQuestID_0` 161 non-zero (105 distinct; 8 scoped distinct), `_1` 42/1, `_2` 67/2, `_3` 0; `CurrQuestID_*`/`CurrentCompletedQuestID_*` 0; `QuestKillID` 3/0 scoped | Generic condition graph; can yield a few indirect IDs, not any/all/breadcrumb prerequisites | 8 scoped IDs in one field; 0 usable quest-keyed prereq | client-cannot (indirect only) |
| `QuestPOIBlob` / `QuestPOIPoint` | 57 blobs / 22 quests; 121 points; all 22 client-only, 0 scoped | POI/objective metadata for 22 client-only quests | 0 / 4,244; 22 / 6,715 | client-cannot for scoped |
| `QuestObjective` | present, **0 rows** | No objectives | 0 / 4,244 | client-cannot |
| `QuestV2CliTask` | **0 rows** | No client tasks | 0 / 4,244 | client-cannot |
| `QuestHub` / `QuestDrivenScenario` / `QuestXGroupActivity` / `QuestPackageItem` / `QuestXUIQuestDetailsTheme` / `QuestXUiWidgetSet` | **0 rows** (all present except the last two, also 0) | No hub/scenario/group links | 0 / 4,244 | client-cannot |
| `CampaignXQuestLine` | **no such table** in the export | — | — | absent |
| `QuestLabel` | 2 rows | Labels, not links | 0 / 4,244 | client-cannot |
| `QuestFeedbackEffect` | 256 rows | Feedback effects, not links | 0 / 4,244 | client-cannot |
| `QuestSort` | 39 rows; named negative-zone buckets | Zone sort resolution only | 39 IDs; 28 scoped negative zones resolve | client-can (zone bucket) |
| `QuestXP` / `QuestMoneyReward` | 100 rows each, `ID` 1..100, `Difficulty_0..9`, no `QuestID` | Level-index tables, not quest-keyed; 92 numeric ID collisions | 0 usable / 4,244 | client-cannot (per-quest XP/money) |
| `QuestFactionReward` | 2 rows, `ID` 1..2 difficulty tiers | Not quest-keyed | 0 / 4,244 | client-cannot |
| `Hotfix` / `_hotfixes` | 94,580 / 172,532 rows | Hotfix application metadata; no quest-link columns inspected | — | not evidence for links (applied state only) |
| `BroadcastText` / `Gossip` / text tables | `BroadcastText` 205 (153 `Text_lang`); `Gossip` not a quest-keyed table in the export | Strings, no quest key | 0 / 4,244 | client-cannot |
| Build manifest (`.build.info`) | 71542 / wowf / enUS | No content | — | pin only |

**Client DB2 result:** no quest-keyed prerequisite, chain, reward, text, or objective column exists
for the scoped quests. This part of `CLIENT-COVERAGE.md` is confirmed at export scope.

### 3.2 The addon baked metadata store (install-wide)

The same 36-field quest entity, decoded from `QuestieDB_Forever.toc`. Entity counts are
"quests carrying the field"; edges are ID items (directed, as stored). "Scoped" = the 4,244
world-questie quests.

| Field | Scoped entities | All entities | Edges (all) | Notes |
| --- | ---: | ---: | ---: | --- |
| 1 name | 4,244 / 4,244 | 6,147 / 6,147 | — | base string in scalar row; 9 non-en l10n blocks |
| 2 startedBy | 4,144 | 6,001 | — | questgiver 3-array structure (NPC/object/item IDs) |
| 3 finishedBy | 4,168 | 6,032 | — | questgiver structure |
| 4 requiredLevel | 4,244 | 6,147 | — | scalar |
| 5 questLevel | 4,243 | 6,144 | — | scalar |
| 6 requiredRaces | 2,857 | 4,028 | — | bitmask |
| 7 requiredClasses | 847 | 1,182 | — | bitmask |
| 8 objectivesText | 3,596 | 5,388 | — | table, localized string array |
| 9 triggerEnd | 113 | 165 | — | table |
| 10 objectives | 2,612 | 3,924 | — | table (typed objectives) |
| 11 sourceItemId | 1,025 | 1,360 | — | scalar item ID |
| 12 preQuestGroup | 74 | 122 | 291 | ID array |
| 13 preQuestSingle | 2,176 | 3,065 | 3,971 | ID array |
| 14 childQuests | 28 | 30 | 45 | ID array |
| 15 inGroupWith | 109 | 109 | 202 | ID array; unordered dedup 101 |
| 16 exclusiveTo | 381 | 716 | 3,006 | ID array; unordered dedup 1,538 |
| 17 zoneOrSort | 4,244 | 6,132 | — | scalar area/QuestSort ID |
| 18 requiredSkill | 139 | 238 | 476 | pair |
| 19 requiredMinRep | 278 | 346 | 692 | pair |
| 20 requiredMaxRep | 41 | 45 | 90 | pair |
| 21 requiredSourceItems | 108 | 135 | 231 | ID array |
| 22 nextQuestInChain | 1,931 | 2,459 | 2,459 | scalar ID |
| 23 questFlags | 3,034 | 3,040 | — | bitmask |
| 24 specialFlags | 910 | 960 | — | bitmask |
| 25 parentQuest | 41 | 43 | 43 | scalar ID |
| 26 reputationReward | 2,644 | 3,657 | 16,128 | reputation pairs |
| 27 breadcrumbForQuestId | 215 | 232 | 232 | scalar ID |
| 28 breadcrumbs | 161 | 174 | 233 | ID array |
| 29 extraObjectives | 92 | 120 | 484 | hidden-objective rows |
| 30 requiredSpell | 0 scoped measured / 104 all | 104 | — | scalar; scoped count measured 0 (possible separate-key/encoding nuance) |
| 31 requiredSpecialization | 22 | 22 | — | scalar |
| 32 requiredMaxLevel | 42 | 62 | — | scalar |
| 33 availableUntilCompleted | 20 | 27 | 27 | scalar ID |
| 34 availableStartingWith | 6 | 10 | 10 | scalar ID |
| 35 requiredRanks | 1 | 1 | 4 | pairs |
| 36 disabledByQuest | 18 | 19 | 19 | scalar ID |

The addon store therefore covers quest **title, level, required level, zone/sort, races/classes,
text/objectives, typed objectives, source item, prerequisites, chain, exclusivity/group,
breadcrumbs, availability, givers/finishers, reputation rewards, extra objectives, and several
requirements** for the scoped set. It has **no item/choice/money/XP reward fields** and no spawn
coordinates in the quest entity.

### 3.3 FrameXML / Lua / client APIs

- No loose FrameXML was found under `Interface/` (only `AddOns`); the client's quest UI code is
  inside the CASC/EXE and was not enumerated. **Inference:** the client quest log/chain UI calls
  `C_QuestLog`/`GetQuestInfo`-style APIs; those APIs read client data, but no client table stores
  quest-to-quest prerequisite edges (see 3.1). The addon Lua (`Questie`, `QuestieTrace`) reads the
  baked TOC directly; it is not a client DB2 source and does not change the client-DB2 verdict.
- `BroadcastText`/gossip strings are unkeyed to quests; no quest-link strings were found in the
  tables inspected. A full string scan was not run.

### 3.4 Hotfix / DBCache / build manifest

- `_forever_/Cache/ADB/enUS/DBCache.bin` is present; the export reports `dbcache_status=applied`.
  `_hotfixes` 172,532 rows and `Hotfix` 94,580 rows are application metadata; no per-field
  attribution or quest-link evidence was extracted. The export's content is hotfix-applied for
  71542; the addon is a separate 69893-pinned snapshot.
- `.build.info` pins 71542/wowf/enUS. The addon's TOC header pins commit `5a68449a377a` and
  build time 2023-11-14; the world import stamps `target_build=1.60.1.69893`. There is no
  Forever-specific client DB2 table beyond the standard 20 quest-like tables listed above; the
  Forever-specific content lives in the addon, not in a client DB2.

---

## 4. Measured joins and reconciliation

### 4.1 ID universe

- Addon quest IDs: **6,150**; dict scalar rows 6,147 + 3 legacy array rows.
- In `QuestV2` (6,715): **5,366**. In the 4,244 scoped quests: **4,244 (all)**.
- 709 scoped quests absent from `QuestV2`; 3,180 `QuestV2` IDs client-only; the addon covers all
  4,244 scoped quests even where `QuestV2` does not.

### 4.2 Scoped coverage by addon field (4,244 denominator)

The full 36-field table is in §3.2. Headline scoped counts: name 4,244; requiredLevel 4,244;
questLevel 4,243; zoneOrSort 4,244; requiredRaces 2,857; requiredClasses 847;
startedBy 4,144; finishedBy 4,168; sourceItemId 1,025; objectivesText 3,596; objectives 2,612;
preQuestGroup 74; preQuestSingle 2,176; childQuests 28; inGroupWith 109; exclusiveTo 381;
nextQuestInChain 1,931; parentQuest 41; breadcrumbForQuestId 215; breadcrumbs 161;
extraObjectives 92; reputationReward 2,644; requiredSkill 139; requiredMinRep 278;
requiredMaxRep 41; requiredSourceItems 108; requiredSpecialization 22; requiredMaxLevel 42;
availableUntilCompleted 20; availableStartingWith 6; disabledByQuest 18; questFlags 3,034;
specialFlags 910.

### 4.3 Edge reconciliation: addon edges vs `quest_relations` (6,451)

| Relation | Addon edges (all 6,150) | Addon edges with source in 4,244 scoped | `quest_relations` rows | Match |
| --- | ---: | ---: | ---: | --- |
| pre_quest_single (13) | 3,971 | **2,438** | 2,438 | exact |
| next_in_chain (22) | 2,459 | **1,931** | 1,931 | exact |
| exclusive_to (16) | 3,006 | **1,157** | 1,157 | exact |
| breadcrumb (28) | 233 | **220** | 220 | exact |
| breadcrumb_for (27) | 232 | **215** | 215 | exact |
| in_group_with (15) | 202 | **202** | 202 | exact |
| pre_quest_group (12) | 291 | **178** | 178 | exact |
| child_quest (14) | 45 | **43** | 43 | exact |
| parent_quest (25) | 43 | **41** | 41 | exact |
| available_until_completed (33) | 27 | **20** | 20 | exact |
| available_starting_with (34) | 10 | **6** | 6 | exact |
| **total (11 reconciled types)** | **10,519** | **6,451** | **6,451** | exact |

`quest_relations` has 6,451 rows, all `source=world:questie`, all
`source_commit=5a68449a377a…`, all `target_build=1.60.1.69893`. The scoped-source addon edge
counts are identical for every type. The 4,068 addon edges outside the scoped source
(10,519 − 6,451) are the additional outside-scope context. A 12th addon field,
`disabledByQuest` (36), has 19 edges / 18 scoped but no `quest_relations` type, so it is
excluded from this reconciliation; including it, the 12 fields total 10,538 edges, 6,469
scoped and 4,069 outside scope. (Directed edges; `exclusive_to` unordered dedup is 1,538 and
`in_group_with` is 101, so unordered pair counts are lower.)

### 4.4 What a v1 chain layer could honestly show

- **For the 4,244 scoped quests:** the existing 6,451 edges are the complete scoped-source
  projection of the addon data. There is no missing scoped prerequisite/chain row to add; the
  world layer already carries them (as `quest_relations`).
- **Across the addon's 6,150 quests:** 10,519 directed chain/relation edges across the 11
  reconciled relation fields (10,538 including `disabledByQuest`), including 4,068 edges
  (4,069 including disabled) whose source is outside the 4,244 scope. A chain view that can
  show client-only/other-build quests could use those, with an explicit scope label.
- **Requirements (not chain edges):** `preQuestSingle`/Group are prerequisites; `requiredSkill`,
  rep, source-item, specialization, max-level and spell fields are separate requirement edges
  (476/692/90/231/… rows across all entities). A v1 chain layer should keep prerequisite/chain
  and requirement edges as distinct relation kinds, not merge them.
- **Dedup/semantics:** `exclusiveTo` and `inGroupWith` are symmetric in intent; store both
  directed rows and an unordered-pair key, or the chain view will double-count. `parentQuest`,
  `nextQuestInChain`, `availableUntilCompleted`, `availableStartingWith`, `disabledByQuest` and
  `breadcrumbForQuestId` are scalar single links; `preQuestGroup`, `preQuestSingle`,
  `childQuests`, `inGroupWith`, `exclusiveTo`, `breadcrumbs`, `requiredSourceItems` are arrays.
- **Pin caveat:** all of this is 69893-pinned addon data, not a 71542 client read. The exact
  match to `quest_relations` proves the world layer's provenance; it does not prove the client
  71542 has the same relations. A live/sample verification is required before the UI labels the
  data "current for 71542".

---

## 5. Beyond quests: other client-cannot verdicts re-tested

| Field / capability | Client DB2 (export) | Addon baked store (install) | Verdict after install-wide re-test |
| --- | --- | --- | --- |
| NPC name | `Creature` 86/10,119 scoped (0.85%) | 13,811 addon NPC scalar rows; 10,103/10,119 in scope; 13,751/13,811 rows named (in-scope name count not separately measured) | **install-pullable (addon, 69893)**; client DB2 remains 0.85% |
| Object name | `GameObjects` 642/6,645 scoped (9.66%) | 5,798 addon object scalar rows; 4,948/6,645 in scope; 5,797/5,798 rows named (in-scope name count not separately measured) | **install-pullable (addon, 69893)**; client DB2 remains 9.66% |
| Quest giver (NPC/object) | 0/4,244; only `ItemSparse.StartQuestID` item-start 206/4,244 (4.85%) | `startedBy` on 4,144/4,244 scoped quests (6,001/6,150 all); questgiver 3-array structure | **install-pullable (addon)** for entity coverage; NPC/object ID-array extraction is the next pipeline step |
| Quest finisher | 0/4,244 | `finishedBy` on 4,168/4,244 scoped (6,032/6,150 all) | **install-pullable (addon)**; ID-array extraction next |
| Source item | `StartQuestID` is a start, not a source item; 206/4,244 | `sourceItemId` on 1,025/4,244 scoped (1,360/6,150 all) | **install-pullable (addon)** for source-item field; client StartQuestID is a different (start) concept |
| Quest text / objective prose | 0/4,244; `QuestObjective` 0 rows | `objectivesText` 3,596/4,244 scoped; `objectives` 2,612; `extraObjectives` 92 | **install-pullable (addon)** for prose/typed objectives; client DB2 remains 0 |
| Reputation rewards | `QuestFactionReward` 2 rows, not quest-keyed; 0/4,244 | `reputationReward` on 2,644/4,244 scoped; 16,128 edges all | **install-pullable (addon)** for reputation rewards |
| Item / choice rewards | 0/4,244; no quest-keyed reward table | No item/choice reward field in the 36-field quest schema | **client-cannot — confirmed install-wide** (no addon path found) |
| Money rewards | 0/4,244; `QuestMoneyReward` 100 level-index rows | No money reward field | **client-cannot — confirmed install-wide** |
| XP (per quest) | 0/4,244; `QuestXP` 100 level-index rows | No per-quest XP field | **client-cannot — confirmed install-wide** |
| Required skill / rep / rank / specialization / spell | 0/4,244; no quest-keyed requirement columns | `requiredSkill` 139, `requiredMinRep` 278, `requiredMaxRep` 41, `requiredSourceItems` 108, `requiredSpecialization` 22, `requiredMaxLevel` 42, `requiredSpell` 104 all / 0 scoped measured, `requiredRanks` 1 | **install-pullable (addon)** for the fields present; `requiredSpell` scoped count needs a schema recheck (104 all, 0 scoped measured) |
| NPC spawn | 0/10,119; no client spawn table | Not inspected (Npc entity full schema not read) | **unverified at install scope** (client DB2 gap confirmed; addon spawn fields not checked) |
| Object spawn/position | 642/6,645 have client rows/positions (9.66%) | Not inspected (Object entity full schema not read) | **partial (client, 9.66%); addon unverified** |
| Item name | 14,207/14,889 scoped `ItemSparse` (95.4%) | Item entity not inspected for names | **unverified at install scope** (client measurement stands; addon not re-tested) |
| Item stats / icon / spell icon / flights / zone POIs / item sources | `CLIENT-COVERAGE` export-only numbers (e.g. item stats 5,009/14,207; spell icon 32,914/33,188; flights 101/328/10,965; POI 177/372 linked; item sources 0/14,889) | Not inspected | **unverified at install scope** — not restated as install-wide verdicts |

Community-tool-readable candidates not settled by this pass:

- The 190 manifest entries absent from the export are **other builds** (181 other/7 12.2/2
  1.60.2), so they are not readable as 71542 tables; community tools reading them would be
  reading a different build. They are not a 71542 gap.
- DBC/CSV/assets and CASC file-level contents were not enumerated; a community tool reading
  those files is not settled here.
- The addon TOC itself is readable by Questie/QuestieTrace (it is the store they consume), so
  any datum in it is "community-tool readable" by construction; it is not client-DB2-settled.

---

## 6. Client-capability ledger (install-wide re-test)

Legend: `client-can` = client DB2 supplies the field for the stated scope at the stated coverage;
`partial` = some rows, quantified gap; `client-cannot` = no client DB2 path; `install-pullable
(addon)` = not client DB2, but present in the local addon baked store (69893 pin, GPLv3);
`unverified at install scope` = the old verdict was export-only and this pass did not re-test it.

| Field / capability | Verdict | Evidence (table.column or file, counts) | Checked surface | Build pin | Date |
| --- | --- | --- | --- | --- | --- |
| Quest title | client-cannot (DB2) + install-pullable (addon) | `QuestV2` has no title column (3 cols); addon field 1 on 6,147/6,147 rows, 4,244/4,244 scoped | Export schema + addon TOC CBOR | client 71542; addon 69893 | 2026-12-22 |
| Quest level | client-cannot (DB2) + install-pullable (addon) | `QuestV2` no level column; addon field 5 on 6,144/6,147, 4,243/4,244 scoped | same | same | 2026-12-22 |
| Required level | client-cannot (DB2) + install-pullable (addon) | addon field 4 on 6,147/6,147, 4,244/4,244 scoped | same | same | 2026-12-22 |
| Quest zone | client-cannot (DB2 scoped) + install-pullable (addon) | `QuestPOIBlob` 57/22 client-only, 0 scoped; addon field 17 on 6,132/6,147, 4,244/4,244 scoped | export + TOC | same | 2026-12-22 |
| Quest side / races / classes | client-cannot (DB2) + install-pullable (addon) | `QuestInfo` 7 unjoinable; addon fields 6/7 on 4,028/2,857 and 1,182/847 all (scoped 2,857/847) | export + TOC | same | 2026-12-22 |
| Quest text / objective prose | client-cannot (DB2) + install-pullable (addon) | `QuestObjective` 0 rows; addon field 8 on 5,388/6,147, 3,596/4,244 scoped; field 10 on 3,924/2,612; field 29 on 120/92 | export + TOC | same | 2026-12-22 |
| Typed objectives | client-cannot (DB2) + install-pullable (addon) | `QuestObjective` 0; addon field 10 entities 3,924/2,612, field 29 120/92 | export + TOC | same | 2026-12-22 |
| Prerequisites (single/group) | client-cannot (DB2) + install-pullable (addon) | `QuestLineXQuest` 22 client-only/0 scoped; `PlayerCondition` 8 scoped IDs; addon fields 13/12 on 3,065/2,176 and 122/74 entities, edges 3,971/291, source-scoped 2,438/178 | export + TOC + `quest_relations` reconciliation | same | 2026-12-22 |
| Next / child chain | client-cannot (DB2) + install-pullable (addon) | `QuestLineXQuest` 22/0 scoped; addon field 22 on 2,459/1,931 (edges 2,459), field 14 30/28 (45 edges), field 25 43/41 | export + TOC + reconciliation | same | 2026-12-22 |
| Exclusive / group | client-cannot (DB2) + install-pullable (addon) | addon field 16 716/381 entities, 3,006 edges (unordered dedup 1,538), source-scoped 1,157; field 15 109/109, 202 edges (dedup 101) | export + TOC + reconciliation | same | 2026-12-22 |
| Breadcrumbs | client-cannot (DB2) + install-pullable (addon) | addon field 28 174/161 entities, 233 edges, source-scoped 220; field 27 232/215, 232 edges, source-scoped 215 | export + TOC + reconciliation | same | 2026-12-22 |
| Availability flags | client-cannot (DB2) + install-pullable (addon) | addon fields 33/34/36: 27/20, 10/6, 19/18 entities; edges equal to entity counts; source-scoped 20/6/18 | export + TOC | same | 2026-12-22 |
| Giver (NPC/object) | client-cannot (DB2, except item-start 206/4,244) + install-pullable (addon) | `ItemSparse.StartQuestID` 206 distinct/211 rows in scope (4.85%); no NPC/object giver column; addon field 2 on 6,001/4,144 scoped | export + TOC | same | 2026-12-22 |
| Finisher | client-cannot (DB2) + install-pullable (addon) | no finisher column; addon field 3 on 6,032/4,168 scoped | export + TOC | same | 2026-12-22 |
| Source item | partial (client, start-only 206/4,244) + install-pullable (addon) | `ItemSparse.StartQuestID` is a start, not a source item; addon field 11 on 1,360/1,025 scoped | export + TOC | same | 2026-12-22 |
| Item / choice rewards | client-cannot — confirmed install-wide | no quest-keyed reward table; addon schema has no item/choice reward field | export schema + addon field map | 71542 / 69893 | 2026-12-22 |
| Reputation rewards | client-cannot (DB2, 2-row tier table) + install-pullable (addon) | `QuestFactionReward` 2 rows `ID` 1..2, no `QuestID`; addon field 26 on 3,657/2,644 scoped, 16,128 edges | export + TOC | same | 2026-12-22 |
| Money rewards | client-cannot — confirmed install-wide | `QuestMoneyReward` 100 level-index rows, no `QuestID`; addon schema has no money field | export schema + addon field map | same | 2026-12-22 |
| XP (per quest) | client-cannot — confirmed install-wide | `QuestXP` 100 level-index rows, no `QuestID`; addon schema has no per-quest XP field | export schema + addon field map | same | 2026-12-22 |
| Required skill / rep / rank / specialization / spell | client-cannot (DB2) + install-pullable (addon, partial) | addon fields 18/19/20/21/31/32/35: 238/139 scoped, 346/278, 45/41, 135/108, 22/22, 62/42, 1/1; field 30 104 all / 0 scoped measured | export + TOC | same | 2026-12-22 |
| NPC name | client-cannot (DB2 86/10,119) + install-pullable (addon) | `Creature` 190 rows/86 scoped; addon NPC 13,811 scalar rows, 10,103/10,119 in scope, 13,751/13,811 named (in-scope name count not separately measured) | export + TOC | same | 2026-12-22 |
| Object name | partial (DB2 642/6,645) + install-pullable (addon) | `GameObjects` 1,526 rows/642 scoped; addon object 5,798 scalar rows, 4,948/6,645 in scope, 5,797/5,798 named (in-scope name count not separately measured) | export + TOC | same | 2026-12-22 |
| NPC spawn | unverified at install scope (client DB2 0/10,119) | no client spawn table; addon Npc full schema not read | export schema only | 71542 | 2026-12-22 |
| Object spawn / position | partial (client 642/6,645 positions) + addon unverified | `GameObjects.Pos_0..2` 642 scoped non-zero; addon Object full schema not read | export + TOC (partial) | 71542 | 2026-12-22 |
| Item name | unverified at install scope (export 14,207/14,889) | `ItemSparse.Display_lang` 14,207/14,889 scoped; addon Item entity not inspected | export only | 71542 | 2026-12-22 |
| Item stat allocation / icon | unverified at install scope (export 5,009/14,207 stats; 14,184/14,207 icons) | `ItemSparse` stat columns; `Item.IconFileDataID`; addon Item not inspected | export only | 71542 | 2026-12-22 |
| Spell icon | unverified at install scope (export 32,914/33,188 spells) | `SpellMisc.SpellIconFileDataID`; addon not inspected | export only | 71542 | 2026-12-22 |
| Flights / taxi | unverified at install scope (export 101 nodes/328 paths/10,965 nodes) | `TaxiNodes`/`TaxiPath`/`TaxiPathNode`; addon not inspected | export only | 71542 | 2026-12-22 |
| Zone POIs | unverified at install scope (export 177/372 rows linked to 111 areas) | `AreaPOI` 372 rows, 177 `AreaID>0` resolving; addon not inspected | export only | 71542 | 2026-12-22 |
| Item sources / drops | unverified at install scope (export 0/14,889; no loot table) | no creature/gameobject loot table; addon Item/loot fields not inspected | export schema only | 71542 | 2026-12-22 |

The ledger deliberately does **not** restate `CLIENT-COVERAGE.md` export-only "client-cannot"
rows for NPC/object names, giver/finisher, text/objectives, reputation rewards, requirements or
quest title/level/zone: the install-wide addon check found a path. It also does not restate
un-re-tested export-only rows (item name/stats, spell icon, flights, POIs, spawns, item sources);
they are marked `unverified at install scope`.

---

## 7. Verdict (a/b/c) and recommended next steps

| Finding | Verdict | Exact next step |
| --- | --- | --- |
| Quest prerequisites/chain exist in the install (addon TOC), not in client DB2 | **(b) pullable with more extraction work** — data is present and parsed here; a product extractor is the work | Data-pipeline card: read `QuestieDB_Forever.toc` (base64→zlib→CBOR, `~N~` chunks, `p` bitmask, 36-field map) into normalized `quest`, `quest_relation`, `quest_giver` tables; pin `source_commit=5a68449a377a`, `target_build=1.60.1.69893`, `client_build=1.60.1.71542`; GPLv3 attribution; 3 legacy rows handled |
| The 6,451 `quest_relations` are the scoped-source projection of the addon | **(a) already available / reconciled** — no new scoped rows needed | Chain v1 schema card: keep 6,451 as the scoped baseline; add `relation_kind`, directed/unordered key, `source`, `source_commit`, `target_build`, `client_build`, `confidence`; label outside-scope 803 edges separately; do not claim 71542 fidelity |
| Addon covers 6,150 quests / 10,103 NPCs / 4,948 objects vs 4,244 / 10,119 / 6,645 scopes | **(b)** | Same extractor card; include NPC/object name and questgiver fields; resolve IDs to world scopes; report coverage per entity |
| Client DB2 has no 71542 DB2 missing (1,161/1,161) | **(a) confirmed** | No re-export card for DB2 completeness. If file-level DBC/CSV completeness is required, open a CASC inventory card using cascette-rs (`t_69dfe8f9` lineage) |
| Item/choice/money/XP rewards: no addon field, no client path | **(c) client-cannot confirmed install-wide** | Keep world/other-layer ownership; do not promise client sourcing. If a product need appears, source it from the established world layer, not the client |
| NPC/object spawns, item sources, item name/stats, spell icon, flights, POIs | **unverified at install scope** | Verification card: inspect addon `Npc`/`Object`/`Item` entity fields for spawn/position/loot/name/stat/icon; if absent, record c with the field list; if present, promote to b with counts |
| 69893 addon data vs 71542 client | **verification gap** | Verification card: sample N quests/relations on the live 71542 client or an updated addon build; measure drift; update the pin/caveat or re-bake |

**Recommended next cards (names, not created here):**

1. `data-pipeline: QuestieDB baked TOC extractor` — normalized quest/relation/giver/NPC/object
   tables from `QuestieDB_Forever.toc`, with pin/license/coverage manifest and the 3 legacy rows.
2. `ask-graphics: chain v1 schema + scoped-source reconciliation` — 6,451 baseline, 803
   outside-scope edges, directed vs unordered keys, relation-kind separation, 69893/71542 labels.
3. `verification: 69893→71542 addon drift sample` — live/updated-addon sample, drift report,
   and a decision on re-baking vs labelling.
4. `discovery: CASC/DBC/CSV file-level inventory` — only if the owner wants file-level
   completeness beyond DB2; cascette-rs is the existing tool path.

---

## 8. Data-boundary and licensing notes

- The addon metadata store is **third-party QuestieDB data** (GPLv3; the addon ships
  `gpl-3.0.md`), not Blizzard client data. Its TOC includes localized strings; this doc quotes
  none — IDs and counts only. Any product reuse needs license/attribution review and must not
  redistribute the raw store as if it were client data.
- The client DB2s remain subject to the existing Notthott data-boundary/EULA/fan-site rules.
  This brief adds no new extraction of client strings/art and no asset work.
- The 190 other-build manifest entries were used for schema classification only (BUILD-line
  grep), never for rows; no DBC/CSV/assets were read.
- All counts are from read-only queries; no repo code, schema, oracle rule, or existing doc was
  modified. The deliverable is this file only.

---

## 9. Reproduction notes

- Export census: `sqlite_master` (1,165 tables) + `count(*)`; `_meta` build/key/dbcache fields.
- DB2 set: `manifest.json` (1,351) minus export data tables (1,161) = 190; per-table `.dbd`
  BUILD-line grep for `1.60.1.71542` classifies them (0 with 71542).
- Addon TOC: parse `## X-<Entity>-<id>-<field>` lines; chunked `~N~` values concatenate their
  `-1..N` base64 parts; base64 → zlib (chunked/IDs) → CBOR; scalar row `…-S` carries the `p`
  bitmask and scalar fields; table fields use `p` bit `1 << (fieldIndex-1)` and a separate
  `…-<field>` key. Field indices are the addon's `questMeta.lua` map (reproduced in §1.2).
- Reconciliation: for each relation field, count edges with source in the 4,244 scoped IDs and
  compare to `quest_relations` rows by `relation_type`; all 11 types match exactly.
- The scratch parsers used here were not committed (docs-only card). The next extractor card
  should own its own parser and tests, including the 3 legacy array rows and chunked keys.
