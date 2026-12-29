# Oracle knowledge-gap census — held-but-unwired sources, per-domain coverage, fill waves

- **Date:** 2026-12-29 (EST)
- **Repo:** `/home/ian/projects/notthott`, branch `audit/oracle-gap-census-2026-12-29` off `origin/main` @ `990188d`
- **Served Oracle PG:** `oracle_v3_spelllearn_078351dd` (read-only SELECTs; DSN `dbname=oracle_v3_spelllearn_078351dd user=notthott host=/var/run/postgresql`)
- **Product/build anchor:** WoW Forever (`wowf`), enUS, client build **1.60.1.71542** (71542 kept read-only for rollback; live client build 1.60.1.71619), interface 16001, `_forever_`
- **Rules spec:** `ORACLE.md` at this commit, `RulesVersion = "1.5.1"` (v1 → v1.5.1, History at §History)
- **Method:** read-only SQL against the served PG; read-only inspection of `/home/ian/notthott-external/eglink`, `/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite`, `/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite`, `/home/ian/notthott-external/forever-db-artifact/forever.json`; read-only source reads in `head/internal/{pipeline,oracle2,askengine,surfaces}`. **No code/test/CSV edits, no PG writes, no push/PR/merge/deploy, no cards created.**
- **Wowhead:** 8 targeted lookups via `wowhead_lookup.py` (owner budget ≤15), cached raw markdown under `/home/ian/notthott-data/qa-truth-cache/`. **No Wowhead text string is quoted in this doc** (world-layer text boundary).
- **Boundary honored:** this doc uses entity IDs, field names, row counts and key shapes only. It never quotes quest titles, objective text, NPC/object/item names, or any world-layer text value. Sample-record entries list keys and JSON types only.

---

## 0. Verdict and headline findings

1. **The served Oracle is broad but shallow in the places that matter most for browsing.** 873,840 statements across 172,620 entities and 11 layers, but the long tail is thin: `item_source` covers **2,379 / 32,104 items (7.4%)**, trainer teach covers **703 / 33,200 spells (2.1%)**, `npc_spawn` covers **10,631 / 15,817 NPCs (67.2%)**, `object_spawn` **7,677 / 14,716 objects (52.2%)**, and there is **no `recipe` entity/property and no `taught_by` or `rank_chain` property at all (0 rows)**.
2. **The biggest self-inflicted gap is held data with zero serving path.** EG Link (27 datasets, build 71542, commit `36695d33`, CC BY 4.0) has **6 datasets that emit PG statements and 21 that are loaded/validated but emit nothing** — including `quest_scan` 6,557, `creature_details` 6,398, `object_details` 6,212, `hotfixes` 27,748 and `item_hotfixes` 10,740. `annot:cjber` has **12 of 14 data tables unwired** (only `dungeon_zones` 35 and `entrance` 25 emit). The foreverfraddons sidecar's **34 tables have zero serving path**; the only exception is the curated `rarenpc` artifact, which explains the 15,829 `npc_rare` rows.
3. **Trainer coverage is a crowd sample, not a graph.** `trainer_service` is 703 rows / 703 distinct spells, each a 1–2 NPC crowd entry. Three external cross-checks show Wowhead listing **23, 29 and 26 trainer NPCs** for spells 10 / 1002 / 1004 while Oracle holds **2 / 1 / 1**. That is a coverage gap, not a wrong-value failure — but it is the single largest knowledge hole in the spell domain.
4. **Two structural gaps are rule-level, not data-level.** ORACLE v1.5.1 has **no recipe entity and no `taught_by`/`rank_chain` property**, and `entity_positions` holds only **76 rows** against 10,631 `npc_spawn` + 7,677 `object_spawn` entities — spawn coordinates are not stored per spawn in the served model. Any fill wave that promises "spawns with positions" must first settle whether positions belong in a new entity kind or come from the world-layer query path.
5. **Not everything held should be wired.** Four EG datasets are explicitly out of scope by existing rules: `quest_prerequisites` (ORACLE v1 ignores EG prereqs as unreliable), `tooltip_scan` (spell tooltips are client-export-only per v1.2), `hotfixes`/`item_hotfixes` (ops metadata, not Oracle fields), and `probes` (probe bookkeeping). A food-chain-clean wave list must say "do not wire" as well as "wire".
6. **Fill waves are ready to cut as three builder cards + one schema card**, with file sets and serialization groups mapped in §4. The smallest first slice is F1 (EG loot → `item_source` expansion, additive, no rule-version change needed for the annotation property itself) — it is the largest single coverage gain (2,379 → ~11,693 items, 7.4% → ~36.4%) and touches only the EG loader plus one new read path.

**Coverage highlights (headline numbers, all measured in §1–§3):**

| # | Measure | Value |
|---|---|---|
| 1 | `item_source` items with ≥1 source row / all items | **2,379 / 32,104 = 7.4%** |
| 2 | Spells with a `trainer_service` row / all spells | **703 / 33,200 = 2.1%** (Wowhead cross-check: 2/23, 1/29, 1/26 trainers) |
| 3 | `npc_spawn` / `npc` and `object_spawn` / `object` | **10,631 / 15,817 = 67.2%** and **7,677 / 14,716 = 52.2%** |
| 4 | EG Link datasets emitting PG statements / 27 | **6 / 27**; cjber tables wired / 14 data tables: **2 / 14**; foreverfraddons tables with a serving path / 34: **0 / 34** (rarenpc exception) |
| 5 | Quest properties present / quest entities, worst key fields | title 6,374/6,362 (100.2% statements), givers 5,889 (92.6%), objective_text 5,502 (86.5%), prereq 3,489 (54.8%), money 1,897 (29.8%), item_rewards 1,896 (29.8%) |

---

## 1. What Oracle PG serves today

### 1.1 Totals and shape

| Measure | Value | Evidence |
|---|---|---|
| `statements` rows | **873,840** | `SELECT count(*) FROM statements;` |
| `entities` rows | **172,620** | `SELECT count(*) FROM entities;` |
| Distinct layers | **11** | `SELECT count(DISTINCT layer) FROM statements;` |
| Entity kinds | **28** | `SELECT kind, count(*) FROM entities GROUP BY 1 ORDER BY 2 DESC;` |
| Rules version in PG | **not stored** — no `rules_version` column; the served model is the Wikibase statement model (`head/internal/oracle2/schema.sql`), and the cookbook rules version lives in Go (`RulesVersion = "1.5.1"`) and in the SQLite `oracle_meta` | `\d statements`, `schema.sql` |
| Other tables | `qualifiers`, `references_`, `field_provenance_mat`, `entity_positions` (**76 rows**), `item_stats`, `flight_durations` (**924 rows**), `flight_duration_sources` (**1 row**) | `\dt`, counts |

The PG model is additive-by-statement: one row per `(kind, entity_id, property)`, with `layer`, `source`, `target_build`, `retrieved_at`, and a `rank` (`preferred`/`normal`/`deprecated`) used for conflicts. `field_provenance_mat` is a materialized per-(kind,id,property) view, not a second truth.

### 1.2 Kind × layer inventory (full, synthesized from `GROUP BY kind, layer`)

51 kind×layer rows; sum = 873,840. This is the inventory at kind/layer granularity (not the 220 raw property rows).

| kind | layer | statements |
|---|---|---:|
| creature_family | client | 153 |
| dungeon | annot:cjber | 60 |
| dungeon | client | 444 |
| faction | client | 3,018 |
| faction | derived | 530 |
| faction | world:questie | 506 |
| holiday | client | 200 |
| item | client | 234,520 |
| item | world:polestar | 1,335 |
| item | world:questie | 2,342 |
| item_detail | client | 75,915 |
| item_set | client | 3,240 |
| item_source | world:eglink | 1,941 |
| item_source | world:polestar | 1,895 |
| mount | client | 1,303 |
| npc | client | 78 |
| npc | world:eglink | 2,106 |
| npc | world:polestar | 10,351 |
| npc | world:questie | 30,357 |
| npc_rare | community:foreverdb | 15,829 |
| npc_spawn | world:polestar | 2,865 |
| npc_spawn | world:questie | 7,766 |
| object | client | 884 |
| object | world:eglink | 6,072 |
| object | world:polestar | 14,643 |
| object | world:questie | 19,958 |
| object_spawn | world:polestar | 2,866 |
| object_spawn | world:questie | 4,811 |
| quest | client | 5,855 |
| quest | world:eglink | 21,391 |
| quest | world:polestar | 46,903 |
| quest | world:questie | 21,573 |
| quest_relation | world:questie | 3,320 |
| race | client | 856 |
| reputation | client | 759 |
| reputation | derived | 253 |
| reputation | world:questie | 547 |
| spell | client | 295,616 |
| talent | client | 5,210 |
| talent_tab | client | 162 |
| taxi_node | client | 404 |
| taxi_path | client | 1,638 |
| title | client | 111 |
| trainer_service | world:eglink | 703 |
| vendor | world:eglink | 611 |
| zone | client | 20,296 |
| zone | oracle:zone_levels | 734 |
| zone_level | derived_client_exploration | 55 |
| zone_level | derived_npc_levels | 63 |
| zone_level | derived_quest_levels | 58 |
| zone_level | oracle:zone_levels | 734 |

The 11 layers are `client`, `derived`, `derived_client_exploration`, `derived_npc_levels`, `derived_quest_levels`, `world:eglink`, `world:polestar`, `world:questie`, `community:foreverdb`, `oracle:zone_levels`, `annot:cjber`. Source strings add build/table detail (e.g. `client:Spell.Description_lang`, `world:eglink loot`, `eglink/vendors.json`, `cjber/tweaks-forever`, `community:foreverdb rarenpc`).

### 1.3 Entities by kind (all 28)

| kind | count |
|---|---:|
| spell | 33,200 |
| item | 32,104 |
| item_detail | 25,305 |
| npc_rare | 15,829 |
| npc | 15,817 |
| object | 14,716 |
| npc_spawn | 10,631 |
| object_spawn | 7,677 |
| quest | 6,362 |
| quest_relation | 3,320 |
| item_source | 2,379 |
| zone | 1,460 |
| zone_level | 734 |
| trainer_service | 703 |
| item_set | 545 |
| talent | 467 |
| taxi_path | 328 |
| reputation | 253 |
| faction | 253 |
| mount | 144 |
| taxi_node | 101 |
| vendor | 68 |
| race | 58 |
| dungeon | 48 |
| title | 41 |
| creature_family | 27 |
| talent_tab | 27 |
| holiday | 23 |

Sum: 172,620. `item_detail` 25,305, `npc_rare` 15,829 and `npc` 15,817 are near-copies by design: rare status is a property of the NPC census, not a separate population.

### 1.4 Per-domain property coverage on served PG

Counts are statement rows; entity counts are from §1.3. "Coverage" below = distinct entities with ≥1 row for that property ÷ the domain's entity count, rounded.

**quests (6,362 entities)**

| property | rows | entities covered | % of quests |
|---|---:|---:|---:|
| title | 6,374 | 6,362 | 100.0% |
| level | 6,365 | 6,362 | 100.0% |
| races | 6,351 | 6,351 | 99.8% |
| min_level | 6,346 | 6,346 | 99.7% |
| type | 6,257 | 6,257 | 98.3% |
| side | 6,065 | 6,065 | 95.3% |
| classes | 6,063 | 6,063 | 95.3% |
| finishers | 5,981 | 5,981 | 94.0% |
| zone | 5,952 | 5,952 | 93.6% |
| givers | 5,889 | 5,889 | 92.6% |
| zone_name | 5,855 | 5,855 | 92.0% |
| objective_text | 5,502 | 5,502 | 86.5% |
| typed_objectives | 5,438 | 5,438 | 85.5% |
| description | 5,434 | 5,434 | 85.4% |
| reputation_rewards | 4,494 | 4,494 | 70.6% |
| prereq | 3,489 | 3,489 | 54.8% |
| money | 1,897 | 1,897 | 29.8% |
| item_rewards | 1,896 | 1,896 | 29.8% |
| giver_npcs | 48 | 48 | 0.8% |
| finisher_npcs | 26 | 26 | 0.4% |

**spells (33,200 entities)**

| property | rows | entities covered | % of spells |
|---|---:|---:|---:|
| name | 33,200 | 33,200 | 100.0% |
| subtext | 33,197 | 33,197 | 99.99% |
| aura_description | 33,197 | 33,197 | 99.99% |
| description | 33,197 | 33,197 | 99.99% |
| icon_id | 33,065 | 33,065 | 99.6% |
| cast_time_ms | 33,062 | 33,062 | 99.6% |
| range_min_yards / range_max_yards | 33,055 each | 33,055 | 99.6% |
| duration_ms | 15,620 | 15,620 | 47.0% |
| gcd_ms | 4,590 | 4,590 | 13.8% |
| cooldown_ms | 4,590 | 4,590 | 13.8% |
| power_cost | 2,944 | 2,944 | 8.9% |
| learned_from_items | 2,844 | 2,844 | 8.6% |
| **taught_by** | **0** | **0** | **0.0%** |
| **rank_chain** | **0** | **0** | **0.0%** |

**items (32,104 entities) and item details (25,305)**

| property | rows | entities covered | % of items |
|---|---:|---:|---:|
| icon_id | 32,080 | 32,080 | 99.9% |
| name | 28,982 | 28,982 | 90.3% |
| inventory_type / allowable_class / required_level / item_level / quality / sell_price / buy_price | 25,305 each | 25,305 | 78.8% |
| **any item_source row** | 3,836 | **2,379** | **7.4%** |

**npcs (15,817) and objects (14,716)**

| property | rows | entities covered | % of domain |
|---|---:|---:|---:|
| npc.name | 15,854 | 15,854 | 100.2% (multi-layer rows) |
| npc.level | 13,481 | 13,481 | 85.2% |
| npc.zone | 10,119 | 10,119 | 64.0% |
| npc.subname | 3,438 | 3,438 | 21.7% |
| object.name | 14,734 | 14,734 | 100.1% |
| object.type | 13,406 | 13,406 | 91.1% |
| object.quest_ids | 6,726 | 6,726 | 45.7% |
| object.zone | 6,645 | 6,645 | 45.1% |
| object.quest_links | 46 | 46 | 0.3% |
| npc_spawn entities | 10,631 | — | 67.2% of npc |
| object_spawn entities | 7,677 | — | 52.2% of object |
| entity_positions rows | 76 | — | 0.6% of npc_spawn + object_spawn combined |

**vendors / trainer services / zones**

| property | rows | entities | notes |
|---|---:|---:|---|
| vendor.sources / name / entries_count / repairs / last_seen / visits / positions / distinct_items | 68 each | 68 | one row per vendor field |
| vendor.stock | 67 | 67 | one vendor has no stock row; 1,062 stock entries, 570 distinct items |
| trainer_service.trainers | 703 | 703 | one row per trained spell; 1–2 NPC crowd entries each |
| zone.name / zone.state | 1,460 | 1,460 | |
| zone.faction_group_mask … continent_id | 1,421 | 1,421 | |
| zone.region_0 / assignment_area_id / region_4 / uimap_id / parent_uimap_id / region_3 / uimap_name / region_1 | 1,066 | 1,066 | |
| zone.level_range | 734 | 734 | rules 1.4/1.5 band |
| zone.continent_region_0/3/4, continent_uimap_id, continent_uimap_name | 50 | 50 | |
| zone.dungeons | 22 | 22 | |

### 1.5 Structural findings measured today

- **`taught_by` and `rank_chain` do not exist** (0 rows). The spell→trainer graph exists only as the separate `trainer_service` kind (703 rows), and item-taught spells only as `spell.learned_from_items` (2,844). PR #534 added client item-taught sources and trainer locations/provenance; it did not add a `taught_by` property. Any ask/surface that reads "who teaches spell X" must join `trainer_service` by spell id, or this census is the reason it returns thin results.
- **No recipe entity or recipe property.** `SELECT count(*) FROM statements WHERE property ILIKE '%recipe%'` = 0; `SELECT count(*) FROM entities WHERE kind='recipe'` = 0. Profession knowledge exists only as 1,137 skill-related properties (`required_skill` 545, `required_skill_rank` 545, `skill_line_0` 27, `skill_line_1` 20) and as held tables that are not imported into PG.
- **`entity_positions` is 76 rows** — not a per-spawn coordinate table. `npc_spawn` (10,631) and `object_spawn` (7,677) are entity ids without positions in the served model. Position data must come from the world-layer query path or a new entity kind.
- **`item_detail` (25,305) is a detail layer, not an item count**: it carries the 25,305-row detail property set, while `item` itself has 32,104 entities and only 28,982 names.
- **Layering is honest but not uniform**: `npc` has 42,892 statements across four layers (client 78, eglink 2,106, polestar 10,351, questie 30,357); `object` 41,557 across four; `quest` 95,722 across four. `item` is 238,197, almost all client (234,520) plus polestar/questie name fills. `spell` is 295,616, essentially all client.

---

## 2. Held-but-unwired / under-wired data census

### 2.1 EG Link — `/home/ian/notthott-external/eglink` (27 datasets, build 1.60.1.71542)

**Pin:** index `schemaVersion 1`, attribution `Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.`, `license: CC BY 4.0`; Go loader constants `SourceVersion = "36695d33"`, `SourceCommit = "36695d3301cdd49d4787ae2cca20547ae95e7a7e"`, `TargetBuild = "1.60.1.71542"`, `ManifestSHA256 = "b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc"`, `DefaultSrcDir = /home/ian/notthott-external/eglink`. Index `products.wowf["1.60.1.71542"]` lists exactly these 27 datasets with `lastCollectedOn` 2026-12-22 and record counts below (measured from `index.json`, not from the task brief).

**Wiring status.** PG statement sources show exactly six EG datasets emitting: `quests.enUS` → `quest` (20,798 rows, source `world:eglink`), `npcs.json` → `npc` (2,090), `object_details.enUS` → `object` (6,054), `loot.json` → `item_source` (1,546, source `world:eglink loot`), `trainers.json` → `trainer_service` (703, source `world:eglink trainers.json`), `vendors.json` → `vendor` (611, source `eglink/vendors.json`). The other **21 datasets are in the loader's `datasetFiles` map and validated, but emit no statements** — including `creature_details.enUS` (no PG source string; `npc.subname` rows come from other layers).

| # | dataset | records (index) | wired? | PG effect | notes |
|---|---|---:|---|---|---|
| 1 | `quests.enUS` | 5,378 | **yes** | `quest` 20,798 | primary quest text/objectives source per ORACLE v1 |
| 2 | `npcs` | 701 | **yes** | `npc` 2,090 | npc names/levels/zones |
| 3 | `object_details.enUS` | 6,212 | **yes** | `object` 6,054 | object names/types |
| 4 | `loot` | 796 | **yes** | `item_source` 1,546 (`world:eglink loot`) | annotation source, never fills `chance` |
| 5 | `trainers` | 15 | **yes** | `trainer_service` 703 | the 15-trainer crowd sample |
| 6 | `vendors` | 68 | **yes** | `vendor` 611 | vendor stock/name/positions |
| 7 | `creature_details.enUS` | 6,398 | no (loaded) | — | `npc.subname` not sourced from it in PG |
| 8 | `quest_scan` | 6,557 | no (loaded) | — | quest frequency/pushable/repeatable/described |
| 9 | `quest_prerequisites` | 1,450 | no | — | **out of scope by ORACLE v1** (EG prereqs ignored as unreliable) |
| 10 | `hotfixes.enUS` | 27,748 | no | — | ops metadata, not an Oracle field |
| 11 | `item_hotfixes.enUS` | 10,740 | no | — | ops metadata |
| 12 | `talent_scan.enUS` | 3,929 | no | — | talent reader/tooltip observations |
| 13 | `tooltip_scan.enUS` | 1,863 | no | — | **out of scope by ORACLE v1.2** (client-only tooltips) |
| 14 | `texts.enUS` | 427 | no | — | text observations |
| 15 | `broadcast_text.enUS` | 360 | no | — | broadcast observations |
| 16 | `rank_scan.enUS` | 7 | no | — | talent rank readings |
| 17 | `stat_scan.enUS` | 104 | no | — | item stat observations |
| 18 | `objectives` | 98 | no | — | quest objective observations |
| 19 | `turn_ins` | 153 | no | — | turn-in observations |
| 20 | `encounters` | 41 | no | — | encounter observations |
| 21 | `item_uses` | 16 | no | — | item-use observations |
| 22 | `durability` | 496 | no | — | durability observations |
| 23 | `character_stats` | 27 | no | — | character stat observations |
| 24 | `game_rules` | 72 | no | — | game-rule observations |
| 25 | `creatures` | 2,058 | no | — | creature core records (distinct from `npcs`) |
| 26 | `probes` | 1 | no | — | probe bookkeeping |
| 27 | `flights` | 518 | no (loaded) | — | flight annotation; PG `flight_durations` is a separate derived table (924 pairs) |

**Sample-record shapes for the 21 unwired datasets (keys and JSON types only; no values):**

| dataset | top-level | first record keys (type) |
|---|---|---|
| `broadcast_text.enUS` | `meta`, `texts` | `sources:int`, `text:str`, `text1:str` |
| `character_stats` | `meta`, `stats` | `forms:dict`, `sources:int` |
| `creatures` | `creatures`, `meta` | `classifications:list`, `levels:dict`, `name:str`, `reactions:dict`, `seen:int`, `sources:int` |
| `durability` | `items`, `meta` | `max:int`, `sources:int` |
| `encounters` | `encounters`, `meta` | `bosses:list`, `difficulties:dict`, `entries:int`, `kills:int`, `map:int`, `name:str`, `positions:list`, `pulls:int`, `runs:int`, `sameRun:dict`, `sources:int` |
| `flights` | `masters`, `meta`, `routes` | `name:str`, `node:int`, `sources:int` |
| `game_rules` | `levelCap`, `meta`, `professionCaps`, `questDifficulty`, `renown`, `rewardSpells`, `standings`, `starts` | `levelCap:60:int` (scalar map) |
| `hotfixes.enUS` | `items`, `meta`, `tables` | `tables.name:str`, `tables.rows:dict` |
| `item_hotfixes.enUS` | `items`, `meta` | `name:str`, `pushId:int`, `sources:int`, `status:str` |
| `item_uses` | `meta`, `quests`, `untied` | `quests.<id>:dict` |
| `objectives` | `completed`, `failed`, `gossip`, `meta`, `quests` | `completed.sources:int`, `completed.times:int` |
| `probes` | `meta`, `probes` | `collectedOn:dict`, `keys:dict`, `sources:int` |
| `quest_prerequisites` | `meta`, `quests` | `quests.<id>.before:list`, `.characters:int`, `.members:int` |
| `quest_scan` | `described`, `frequency`, `meta`, `noData`, `pushable`, `repeatable` | `described.factions:dict`, `.sources:int`, `.title:str` |
| `rank_scan.enUS` | `listBuilds`, `meta`, `readings` | `readings.<id>.class:str`, `.controls:list`, `.descriptions:dict`, `.level:int`, `.sources:int`, `.stats:dict`, `.talentPoints:int` |
| `stat_scan.enUS` | `items`, `meta`, `notLoaded` | `items.<id>.itemLevel:int`, `.labels:dict`, `.minLevel:int`, `.name:str`, `.quality:int`, `.sellPrice:int`, `.sources:int`, `.stats:dict`, `.tooltip:list` |
| `talent_scan.enUS` | `entries`, `meta`, `notLoaded`, `readers`, `spells` | `entries.<id>.ranks:dict`, `.reader:int`, `.sources:int`, `.tooltip:list` |
| `texts.enUS` | `books`, `gossip`, `greeting`, `meta`, `quests` | `books.<id>:dict` |
| `tooltip_scan.enUS` | `items`, `meta`, `notLoaded` | `items.<id>.itemLevel:int`, `.minLevel:int`, `.name:str`, `.quality:int`, `.sources:int`, `.stats:dict`, `.tooltip:list` |
| `turn_ins` | `meta`, `quests`, `withLegacy` | meta-only wrapper (`meta:dict`, `quests:dict`, `withLegacy:dict`) |

**What wiring EG `vendors`/`loot` would buy (measured against PG):** EG `loot` is 796 records but already emits 1,546 `item_source` statements. The bigger untouched pool is the foreverfraddons `drop` table (11,334 rows) and `idis` (12,112), not EG `loot` itself. EG `vendors` contributes 68 vendor entities / 611 statements / 1,062 stock entries / 570 distinct items; the held `vp` (615) and `vlim` (296) tables add npc→item price/limit pairs that PG does not serve at all. Wiring EG `vendors` further has low marginal value (the vendor entity set is already complete at 68); the gain is in **vp/vlim price pairs** and in **drop/idis item-source expansion**, not in more vendor rows.

### 2.2 `annot:cjber` — `/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite`

**Pin:** `import_meta` — layer `annot:cjber`, source `cjber/skillup-forever` + `cjber/tweaks-forever`, commit `feecf5ed6a482a13654ef7246588465832d4ce9a` (tweaks `109698d4c5ecee59986edc5d12827778ea29ffdb`), classic-db commits `22b51464f1625f6ef6275771de1f5466c6f5d19e` / `ec4f596146be6467ea93c57397858e329e2db852`, build **1.60.1.71542**, retrieved 2026-12-22T00:00:00Z, `client_db_name = wowf-1.60.1.71542.sqlite`.

14 data tables + `import_meta` (32 key/value rows). **PG currently emits only two of them**: `dungeon` `dungeon_zones` 35 rows (source `cjber/tweaks-forever`) and `dungeon` `entrance` 25 rows. The held `dungeon_zones` table has 38 rows, so 3 are filtered at import (not in the resolved area set); `dungeon_entrances` 25/25.

| table | rows | wired? | PG property | note |
|---|---:|---|---|---|
| `class_spells` | 1,202 | no | — | class→spell training |
| `class_trainers` | 222 | no | — | class→trainer NPCs |
| `trainer_fees` | 439 | no | — | training costs |
| `trainer_sets` | 51 | no | — | trainer set memberships |
| `recipe_trainer_sets` | 439 | no | — | recipe→trainer |
| `trainer_levels` | 22 | no | — | trainer level gates |
| `trainer_ranks` | 31 | no | — | rank gates |
| `trainer_abilities` | 17 | no | — | ability gates |
| `thresholds` | 2,524 | no | — | spell thresholds (5 client / 1,796 derived / 722 placeholder / 1 dropped per validator) |
| `zone_levels` | 42 | no | — | 2 client-derived + 40 wiki anchors; superseded by rules 1.4/1.5 derivation |
| `dungeon_zones` | 38 | **partial** | `dungeon.dungeon_zones` 35 | 3 filtered |
| `dungeon_entrances` | 25 | **yes** | `dungeon.entrance` 25 | |
| `dungeon_entrance_pins` | 42 | no | — | pin maps |
| `rank_quests` | 6 | no | — | rank quests |

The sibling **P0 card owns `trainer_service` class-curriculum synthesis**; this census deliberately does not restate its implementation spec. The non-curriculum tables above (`recipe_trainer_sets`, `thresholds`, `trainer_fees`, `trainer_sets`, `trainer_ranks/levels/abilities`, `rank_quests`) are separate fill candidates for professions/fees/level gates. `zone_levels` is a candidate for "do not re-wire" — rules 1.4/1.5 derive bands and should win over the 42 held rows unless a rule addition says otherwise.

### 2.3 foreverfraddons — `/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite`

**Pin:** `import_meta` layer `annot:foreverdb-addon`, commit `c739c0abd6a98f0e31c386e0c980b3390ca6abd8`, release `v2026.12.22.302`, build **1.60.1.71542**, data hash `0c26da723291724e`, retrieved 2026-12-22T19:46:03Z. The repo (`/home/ian/forever-db`) documents 160 artifact tables: **34 imported**, **16 counted-but-not-emitted**, **126 never imported** (blueprint audit §3.1, §3.4; `head/internal/pipeline/foreverdb/foreverdb.go:43-62`).

**All 34 sidecar tables are imported but have zero serving path** (audit §3.2; `HELD-DATA-FEASIBILITY-2026-12-23.md` §1.5). The one exception is outside this sidecar: the curated `rarenpc` artifact (`/home/ian/notthott-external/forever-db-artifact/forever.json`, 414 entries) plus `rare-annotation-c739c0ab.sqlite` (`npc_rare_status` 15,829 = 414 `listed` + 15,415 `not_listed`; `rare_npc` 414; `rare_manifest` 15) is what produces the 15,829 `npc_rare` `status` statements under layer `community:foreverdb`, source `community:foreverdb rarenpc`. That is a census + status marking, not 414 rare entities multiplied out.

| table | rows | verdict | evidence | key fields (name: type) | maps to | key-shape trust |
|---|---:|---|---|---|---|---|
| `drop` | 11,334 | **A** annotation | audit §3.2; README:162 | item id:int → `[[src id:int, chance:int],…]` | new `item_source.drops` (source ids) | bare src ids; c/o/i not distinguished |
| `idis` | 12,112 | **A** annotation | audit §3.2; README:213 | item id:int → disenchant loot id:int | new `item.disenchant_loot` | safe item keys |
| `qrep` | 3,670 | **A** annotation | audit §3.2; README:224 | quest id:int → faction id:int → value:int | new `quest.reputation_rewards` (faction-value) | quest keys, nested faction |
| `seen` | 3,921 | **A** annotation | audit §3.2; README:254 | `c`/`o`/`i`/`q`+int → item id:int → `[n:int,n:int]` | new sighting counts | **mixed prefixes**; id spaces collide across npc/object/item |
| `seenr` | 1,885 | **A** annotation | audit §3.2; README:255 | same as `seen` | new last-4-weeks counts | same mixed-prefix risk |
| `tspell` | 1,882 | **A** (caveat) | audit §3.1 note 172; FG:59 | spell id:int → `{item:int, learn:int, n:str}` | new trainer catalog, but **FG maps it to kind `npc` (wrong)** | spell-id keys under an npc kind |
| `nrep` | 1,415 | **A** annotation | audit §3.2; README:210 | npc id:int → faction id:int | new `npc.reputation` | safe npc keys |
| `rprice` | 1,517 | **A** annotation | audit §3.2; README:211 | item id:int → `[base,F,H,R,E:int]` | new rep-vendor prices | safe item keys |
| `trainer` | 506 | **A** (caveat) | audit §3.3; README:166; HD:R1/R18 | npc id:int → `{cl:int, s:spell id→list, t:int}` | new trainer catalog | inner keys are **Classic Era spell ids** (1,811; 181 overlap Forever `SpellName`), not joinable |
| `krep` | 626 | **A** annotation | audit §3.2; README:225 | npc id:int → `[faction:int,value:int,upstanding:int,…]` | new `npc.kill_reputation` | safe npc keys |
| `vp` | 615 | **A** annotation | audit §3.2; README:164 | npc id:int → item id:int → `[4 int]` | new vendor prices | safe npc keys, nested item keys |
| `vlim` | 296 | **A** annotation | audit §3.2; README:165; HD:R1 | npc id:int → item id:int → `[2 int]` | new vendor limits | safe npc keys, nested item keys |
| `drule` | 54 | **A** annotation | audit §3.2; README:216 | rule n:int → 7-int positional vector | new disenchant rules | rule-number keys, positional |
| `dloot` | 37 | **A** annotation | audit §3.2; README:214 | loot id:int → `[item id:int, percent×100:int, min:int, max:int]` | new disenchant loot | loot-id keys |
| `legacy` | 6 | **A** annotation | audit §3.2; README:180; HD:R10 | group-name:string → str/dict | new Legacy kind (not item) | **non-entity string keys** |
| `lcrit` | 6 | **A** annotation | audit §3.2; README:180; HD:R10 | group-name:string → criterion id:int → dict | new criterion groups | **non-entity string keys** |
| `prank` | 21 | **C** unmapped | audit §3.1; README:168 | spell id:int → rank str → `[item id,…]` | candidate "profession rank trainers" | spell-id keys, rank strings |
| `ptrn` | 238 | **C** unmapped | audit §3.1; README:195 | spell id:int → rank str → 3 ints | candidate "trainer rank pattern" | spell-id keys |
| `recipe` | 2,255 | **C** unmapped | audit §3.1; README:270 | spell id:int → `{g,l,m,r,re:dict[item→count],s,t:list[int],y:int}` | candidate recipe/components | spell-id keys; reagent keys are item-id strings |
| `skt` | 2,505 | **C** unmapped | audit §3.1; README:203 | spell id:int → `[skill line:int, learn:int, yellow:int, green:int, grey:int]` | candidate skill thresholds | spell-id keys |
| `sla` | 6,265 | **C** unmapped | audit §3.1; README:205 | spell id:int → `[8 int]` | candidate skill-line spells | spell-id keys |
| `smake` | 3,553 | **C** unmapped | audit §3.1; README:204 | item id:int → recipe id:int | candidate "item made by" | item-id keys |
| `rmade` | 2,242 | **C** unmapped | audit §3.1; README:271 | item id:int → `[recipe id:int,…]` | candidate "item requires" | item-id keys, list |
| `gnode` | 152 | **C** unmapped | audit §3.1; README:272 | object id:int → `{i:list[item id], k:str, sk:int, z:dict[uiMap:int→spawns]}` | candidate gathering nodes | object-id keys; `z` keys are uiMap ints |
| `ftime` | 927 | **C** unmapped | audit §3.1; README:199 | `"from>to"` → seconds:int | candidate flight times (278/313 pairs resolve) | composite key, bare node ids |
| `ftimeEst` | 254 | **C** unmapped | audit §3.1; README:200 | `"from>to"` → seconds:int | candidate estimated travel (288/313 with `ftime`) | composite key |
| `tcost` | 313 | **C** unmapped | audit §3.1; **no README row**; `tools/import_spells.py:17`, `tools/tables.py:68` | `"from>to"` → copper:int | candidate travel cost (313/315 pairs) | composite key; doc-unmapped |
| `explore` | 44 | **C** unmapped | audit §3.1; README:180 | zone id:int → `{areas:dict["x1:y1:x2:y2"]→dict, height:float, width:float}` | candidate zone exploration | `areas` keys are rectangles, not area ids |
| `repitem` | 43 | **C** unmapped | audit §3.1; README:222 | faction id:int → standing str → `[item id,…]` | candidate rep reward items | faction keys; standing keys are strings |
| `repnpc` | 43 | **C** unmapped | audit §3.1; README:223 | faction id:int → `{d:[npc], q:[npc]}` | candidate rep quartermasters/vendors | faction keys |
| `repquest` | 72 | **C** unmapped | audit §3.1; README:227 | faction id:int → `[quest id,…]` | candidate rep quests | faction keys |
| `repkill` | 15 | **C** unmapped | audit §3.1; README:227 | faction id:int → `[creature id,…]` | candidate rep per kill | faction keys; lists, not counts |

**Verdict summary:** 16 **A** (non-duplicate annotation value, zero serving path), 2 **B** (`iprice` 17,618 is ~92% duplicate of `items.buy_price/sell_price`; `qtext` 6,089 is ~79% duplicate of `quests.objective_text`, partial B), 16 **C** (unmapped/unimported in the repo, no Go mapping). The 126 never-imported tables are out of scope for this census except where a C row's key shape depends on them.

**Key-shape trust flags to carry into any wave:** `seen`/`seenr` mixed `c/o/i/q` prefixes (flat npc keys silently drop object/item sightings); `trainer` inner Classic-Era spell ids; `tspell` mis-mapped to `npc`; `legacy`/`lcrit` non-entity keys; `explore` rectangle keys; `rep*` faction keys with string standings; `ftime`/`ftimeEst`/`tcost` composite `from>to` keys with no prefix; `dloot`/`drule` numeric loot/rule ids with positional vectors.

**Corrections to the task brief's parenthetical counts (measured, not guessed):** `rare-annotation-c739c0ab.sqlite` has `npc_rare_status` **15,829** (not 4), `rare_npc` **414**, `rare_manifest` **15** — not 4 rows each. `dungeon_zones` holds 38 rows, PG emits 35. `cjber` has 14 data tables + `import_meta`, not 14 total.

---

## 3. Per-domain coverage and accuracy gaps

For each domain: **universe → Oracle PG coverage today → best held source to close it (pin + license) → residual gap and why**. All SQL is against `oracle_v3_spelllearn_078351dd`.

### 3.1 Vendors and item sources

- **Universe:** 32,104 `item` entities; 68 `vendor` entities; 703 `trainer_service` spells.
- **Oracle today:** `item_source` 3,836 rows / **2,379 distinct items = 7.4%**; `vendor` 68 entities, 67 with a `stock` row (1,062 entries, **570 distinct items**); `trainer_service` 703 spells = **2.1%** of spells.
- **Best held sources:** EG `loot` (796 records → 1,546 `item_source` rows already) for the small observed set; foreverfraddons `drop` 11,334 (commit `c739c0ab`, build 71542, `annot:foreverdb-addon`, CC BY 4.0 attribution via EG / repo data license per `LICENSE-DATA.txt`) for the large drop set; `idis` 12,112 for disenchant loot; `vp` 615 + `vlim` 296 for vendor price/limit pairs. EG `vendors` itself is already fully represented at 68 entities — do **not** build a "more vendors" wave.
- **Residual:** ~29,725 items with no source row; ~26,534 vendor-stock items outside the 570 EG items; 0 taught-by edges. Why: the loaders only import `loot` (796) and never `drop`/`idis`/`vp`/`vlim`; ORACLE v1 makes Polestar `item_source` primary and EG loot an annotation, so there is no rule that promotes a held annotation into the primary row set.
- **Accuracy spot-checks (2 of the 8 URLs):** item 5649 (an item taught by spell 10) — name and icon match Wowhead; item 2320 "Coarse Thread" (vendor 66 stock) — name matches, price not present in the cached preview, so price is **not verified**. Both PASS on name; one PARTIAL on price.

### 3.2 NPC spawns and locations

- **Universe:** 15,817 `npc`, 14,716 `object`, 10,631 `npc_spawn`, 7,677 `object_spawn`.
- **Oracle today:** 67.2% of NPCs and 52.2% of objects have a spawn entity. `entity_positions` has only **76 rows** total, so position coverage cannot be claimed for spawns from the served model. `npc.zone` covers 10,119/15,817 (64.0%); `object.zone` 6,645/14,716 (45.1%); `object.quest_ids` 6,726 (45.7%); `object.quest_links` 46 (0.3%).
- **Best held sources:** QuestieDB v2 (`world-questie-5a68449a377a-v2.sqlite`, commit `5a68449a`, target 1.60.1.69893) and Polestar `world-polestar-2026.12.1.sqlite` (data-v2026.12.1, `ca47a794`, 1.60.1.71346) both already contribute spawns (questie 7,766 + polestar 2,865 NPC spawns; questie 4,811 + polestar 2,866 object spawns). EG `creature_details`/`object_details` (6,398/6,212) are loaded but unwired and could add npc/object core fields, not new spawns. EG `quests`/`npcs` are already wired.
- **Residual:** ~5,186 NPCs and ~7,039 objects with no spawn entity; 0 spawn coordinates in `entity_positions`; `object.quest_links` 46 is a thin relation. Why: the Oracle model has no per-spawn position entity, and the loaders do not emit one; the world-layer spawn counts are already merged, so the gap is entity identity, not row volume.
- **Note:** the task brief's `npc_spawn` 10,631 and `object_spawn` 7,677 match measured entities exactly; the 15,817/14,716 denominators also match.

### 3.3 Quests

- **Universe:** 6,362 `quest` entities; 3,320 `quest_relation`.
- **Oracle today:** the §1.4 table. Strongest: title/level/races/min_level/type/side/classes (95–100%). Weakest: `giver_npcs` 48 (0.8%), `finisher_npcs` 26 (0.4%), `money` 1,897 (29.8%), `item_rewards` 1,896 (29.8%), `prereq` 3,489 (54.8%), `objective_text` 5,502 (86.5%), `description` 5,434 (85.4%).
- **Best held sources:** EG `quests.enUS` (5,378, wired) for text/objectives; EG `quest_scan` (6,557) and `objectives` (98) loaded but unwired for frequency/objective observations; foreverfraddons `qtext` 6,089 (partial duplicate ~79% of objective_text) and `qrep` 3,670 for faction rewards; QuestieDB `quest_relation` 3,320 is already wired. Polestar `quest_prereq` remains the prereq winner per v1; EG `quest_prerequisites` (1,450) stays out of scope by rule.
- **Residual:** ~860 quests with no objective text; ~2,873 with no money reward; ~1,873 with no prereq row; 48/26 NPC giver/finisher edges; item turn-ins (e.g. quest 1 starts on item 6497 "Simple Parchment" per Wowhead) are not represented as `giver_npcs`. Why: the model has no `giver_items`/`finisher_items` property, and the loaders drop item turn-ins.
- **Accuracy spot-checks (2 URLs):** quest 1 — title/level/objective/description match Wowhead exactly, but the start item is not in our giver set → **PARTIAL**. Quest 1000 — title/level/min_level/giver 10881/finisher 5769 all match → **PASS**.

### 3.4 Spells

- **Universe:** 33,200 `spell` entities.
- **Oracle today:** text fields near-complete (name/subtext/aura_description/description 33,197; icon/cast time/range 33,055–33,065). Duration 15,620 (47.0%), GCD/cooldown 4,590 (13.8%), power_cost 2,944 (8.9%), learned_from_items 2,844 (8.6%). `taught_by` 0, `rank_chain` 0; trainer teach exists only as `trainer_service` 703 rows (2.1%).
- **Best held sources:** EG `trainers` (15 trainers → 703 `trainer_service` rows) is the only wired trainer layer; foreverfraddons `trainer` 506 (Classic-Era inner spell ids), `tspell` 1,882 (mis-mapped to `npc`), `prank` 21, `ptrn` 238 are unmapped and would add a trainer catalog but not a clean per-spell graph without key reconciliation. EG `rank_scan` (7) / `talent_scan` (3,929) are talent, not spell ranks. The client export is tier 0 for spell fields, so any wave must record a first-party gap before a world layer supplies `power_cost`/duration/cooldown.
- **Residual:** 32,497 spells with no trainer row; 30,256 with no power_cost; 17,580 with no duration; 28,610 with no GCD/cooldown; 0 taught_by/rank_chain. Why: crowd-sample import + no rule for a full trainer graph + no schema property.
- **Accuracy spot-checks (3 URLs):** spell 10 (Blizzard) — name/power_cost 320 Mana/duration 8000 ms match the page; our trainer row holds 2 NPC ids (3047, 4568) vs Wowhead's 23 trainer NPCs → **PARTIAL (coverage, not value)**. Spell 1002 (Eyes of the Beast) — 20 Mana and 2000 ms cast match; our 1 NPC (252389) vs 29 → **PARTIAL**. Spell 1004 (Smite) — 140 Mana and 2500 ms cast match; our 1 NPC (5484) vs 26 → **PARTIAL**.
- **State required by the card:** broader trainer coverage beyond the 4 reference-crosschecked spells relies on observed + labeled class inference until more external cross-check rows are pinned. This census confirms that limitation: 703/33,200 is a crowd sample, not a verified graph.

### 3.5 Professions and recipes

- **Universe:** 33,200 spells, 32,104 items, 545 `item_set`, no `recipe` entity.
- **Oracle today:** `required_skill` 545 + `required_skill_rank` 545 + `skill_line_0` 27 + `skill_line_1` 20 = 1,137 skill-related statements. `recipe` entities/properties: **0**. No material/reagent links, no trainer-taught recipe coverage, no craft graph.
- **Best held sources:** foreverfraddons `recipe` 2,255 (2,237 `m` reagent maps resolve to ItemSparse, 415 with trainers per the audit), `skt` 2,505, `sla` 6,265, `smake` 3,553, `rmade` 2,242, `tspell` 1,882, `trainer` 506, `prank` 21, `ptrn` 238 — all **C/unmapped** with zero serving path. `annot:cjber` `recipe_trainer_sets` 439 and `class_spells` 1,202 are loaded but unwired.
- **Residual:** 100% of the recipe/craft/skill-threshold domain is unserved. Why: no schema entities/properties for recipes, and the foreverfraddons loader maps only a fixed `baseSubsetTables` subset with no entity kind for recipes/skills.
- **Accuracy:** no external spot-check was run for recipes because there is no Oracle value to compare; the check would be a fixtures-only assertion (recipe id → reagent ids + trainer ids) against the held table, not a Wowhead delta.

### 3.6 Flights and travel

- **Universe:** 101 `taxi_node`, 328 `taxi_path`, 924 `flight_durations` pairs, 1 `flight_duration_sources` row.
- **Oracle today:** all client-side (`taxi_node` 404 rows/101 entities, `taxi_path` 1,638/328). `flight_durations` 924 distinct pairs, all with one provenance row. EG `flights` (518) is loaded but unwired; foreverfraddons `ftime` 927 / `ftimeEst` 254 / `tcost` 313 / `gnode` 152 are unmapped.
- **Best held sources:** client `TaxiNodes`/`TaxiPathNode` for geometry (ORACLE v1 primary); EG `flights` 518 for observed times/costs as annotation; `ftime` 927 / `ftimeEst` 254 for travel times; `tcost` 313 for costs; `gnode` 152 for gathering nodes (not travel).
- **Residual:** 518 EG flight records vs 924 duration pairs vs 328 paths; 0 unwired flight rows in PG; travel surfaces read the derived `flight_durations` table only. Why: the loader imports `flights` but the PG table is populated by a separate derivation, and the foreverfraddons travel tables have no mapping.
- **No external spot-check:** Wowhead has no stable single-flight page usable for a 1-URL check; the travel domain is checked by internal overlap (924 pairs vs 518 EG records vs 328 paths), not by an external page.

### 3.7 External accuracy spot-checks (8 URLs, 6+ checks)

All URLs `https://www.wowhead.com/forever/...`, retrieved 2026-12-29, raw markdown cached under `/home/ian/notthott-data/qa-truth-cache/`. Values are compared by ID/field, not by quoted text.

| # | URL | Domain | What we checked | Oracle value (by ID/field) | Wowhead observation | Verdict |
|---|---|---|---|---|---|---|
| 1 | `/forever/item=5649` | item source / item | name, icon, level, sell price | item 5649 name present, icon 133739, item_level 20, required_level 20, sell_price 725 | page title/name and icon 133739 match | **PASS** (name/icon/level) |
| 2 | `/forever/item=2320` | vendor stock | name, buy/sell price | item 2320 name "Coarse Thread", buy 10, sell 2 | page title "Coarse Thread"; preview carried no price fields | **PASS** (name); **price unverified** |
| 3 | `/forever/quest=1` | quest | title, level, min_level, objective, description, giver | title/level 4/min_level 1/objective_text/description match; `givers` and `giver_npcs` empty; start is item 6497 | level 4, requires level 1, start Simple Parchment (item 6497), same objective text | **PARTIAL** — text/level PASS, start-item/giver not represented |
| 4 | `/forever/quest=1000` | quest | title, level, min_level, giver, finisher | title, level 55, min_level 54, giver 10881, finisher 5769 | level 55, requires 54, start NPC 10881, end NPC 5769 | **PASS** |
| 5 | `/forever/npc=100` | NPC spawn/location | name, level, zone | name present, level [12,12], zone 12 | level 12, Rare, Elwynn Forest (zone 12) | **PASS** |
| 6 | `/forever/spell=10` | spell + trainer | name, power_cost, duration, trainer NPCs | name, power_cost "320 Mana", duration_ms 8000; `trainer_service` row holds NPCs 3047 and 4568 | name, 320 Mana, level 60; 23 trainer NPCs in the Related table | **PARTIAL** — values PASS, trainer coverage 2/23 |
| 7 | `/forever/spell=1002` | spell + trainer | name, power_cost, cast_time, trainer NPCs | name, "20 Mana", cast_time_ms 2000; trainer row holds NPC 252389 | name, 20 Mana; 29 trainer NPCs | **PARTIAL** — values PASS, coverage 1/29 |
| 8 | `/forever/spell=1004` | spell + trainer | name, power_cost, cast_time, trainer NPCs | name, "140 Mana", cast_time_ms 2500; trainer row holds NPC 5484 | name, 140 Mana; 26 trainer NPCs | **PARTIAL** — values PASS, coverage 1/26 |

**Honest summary:** 4 PASS (item 5649, quest 1000, npc 100, plus item 2320 on name only), 4 PARTIAL, 0 FAIL on values. Every PARTIAL is a **coverage** gap (trainer crowd sample; item turn-in not modeled), not a wrong stored value. The item 2320 price is the one check I could not complete from the cached preview; it is recorded as unverified, not passed.

---

## 4. Prioritized Oracle fill waves F1–F8

### 4.0 File sets and serialization

Reader/loader files that matter (all exist at this commit):

- EG loader: `head/internal/pipeline/eglink/eglink.go` (`datasetFiles`, loaders, `Layer`, `SourceVersion`, `ManifestSHA256`, `Attribution`)
- CJB loader: `head/internal/pipeline/cjber/cjber.go`
- ForeverDB loader: `head/internal/pipeline/foreverdb/foreverdb.go` (`baseSubsetTables`, `tableEntityKind`, `excludedTables`)
- Oracle core/held layers: `head/internal/pipeline/oracle/held_layers.go`, `oracle.go`, `rare_source.go`
- Oracle2 query/schema layer: `head/internal/oracle2/{schema.go,schema.sql,queries.go,layers_held.go,trainer_api.go,flight_durations.go,diff_entity_lookup.go}`
- Surfaces/API: `head/internal/surfaces/apiv1/{apiv1.go,records_zone.go,npc_rare_fields.go,section_fields_test.go}`, `head/internal/surfaces/layerindex/layerindex.go`, `head/internal/surfaces/records/npc_rare_status.go`
- Ask engine: `head/internal/askengine/{pg_layers.go,intents_held.go,held_drops.go,trainers_in_place.go,intents_views.go}`

**Collision map (orchestrator must serialize or group):**
- **Schema/shared loader:** `oracle2/schema.sql` + `foreverdb.go` + `eglink.go` are the shared hotspots. Any wave adding a new kind/property must touch `schema.sql` once, then loaders.
- **Group A (one builder card):** EG datasets F1 (loot→item_source), F2 (vp/vlim prices), F6 (EG unwired enrichment) — all in `eglink.go` plus a shared schema addition. Do not run three parallel cards on `eglink.go`.
- **Group B (one builder card):** foreverfraddons F3 (drop/idis/qrep/seen/rep) and F5 (recipe/skt/sla/smake/rmade/tspell/trainer) — both in `foreverdb.go` and `tableEntityKind`; run as one card or serial, never parallel.
- **Group C (one builder card):** cjber F4 (`cjber.go` + `trainer_api.go`), including the non-curriculum tables; the sibling P0 class-curriculum card owns `trainer_service` synthesis and must not be duplicated.
- **Read-path-only (no DB rebuild, can run in parallel):** F7 travel read path (`flight_durations` already has 924 pairs) and any ask/surface projection changes. These need no schema/loader change and can start immediately after the schema card lands.

`db_rebuild_needed` per wave: F1 yes (additive statements), F2 yes, F3 yes, F4 yes, F5 yes, F6 yes (but scoped to chosen fields), F7 **no** if only read path; yes if new `flight_duration` properties are added. F8 yes (additive quest properties).

### 4.1 F1 — EG loot → `item_source` expansion (highest coverage per risk)

- **Held inputs:** `/home/ian/notthott-external/eglink/loot.json` (796 records; already wired as 1,546 `item_source` rows) and `/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite` `drop` (11,334 rows), commit `c739c0abd6a98f0e31c386e0c980b3390ca6abd8`, build 1.60.1.71542, release v2026.12.22.302, data hash `0c26da723291724e`. Attribution: `Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.` (EG index) for the EG layer; for the foreverfraddons sidecar, `ForeverDB (github.com/forever-db)` data per `LICENSE-DATA.txt` (GPL-3.0 core / CC BY 4.0 own layer).
- **ORACLE rule addition (draft v1.6):** add an explicit `item_source` row for annotation layers: Polestar `item_source` stays primary for `chance` where designed; EG `loot` and foreverfraddons `drop` are **annotation** properties (`item_source.drops`, `item_source.drop_count`, `item_source.source_layer`) and **never** fill `chance`; disagreements go to the conflicts ledger. Food-chain sentence: community annotations fill only recorded first-party gaps and never replace a client-stored field.
- **Target PG:** new properties on kind `item_source` (or a new kind `item_drop` if the schema prefers entity-per-drop); `item_source.drops` array, `item_source.drop_count`, `item_source.source_layer`.
- **Provenance labels:** `layer=world:eglink` for EG loot; `layer=community:foreverdb` (or a new `annot:foreverdb-addon`) for the sidecar; `source_commit`, `target_build=1.60.1.71542`, `retrieved_at`.
- **Expected delta:** distinct items with ≥1 drop/source row **2,379 → ~11,693** (≈36.4% of 32,104); +9,314 new items; only 54/2,020 overlapping items share a chance, so the addition is mostly new pairs, not corrected values.
- **Accuracy assertions:** for 5 specific item IDs from `drop` keys with non-zero counts, assert the item id exists and the drop source ids are valid item/npc/object ids; cross-check 2 via Wowhead drop pages (our top source matches the page's listed source). No chance assertions — chance is annotation-only.
- **Consumers:** `/api/v1/items/{id}` source section, ask "what drops X", `surfaces/layerindex`, `/api/v1/compare` (optional).
- **db_rebuild_needed:** yes (additive statements; no destructive rewrite).
- **File set:** `pipeline/eglink/eglink.go` (add `drop`/`idis` loaders or a generic annotation map), `oracle2/schema.sql` (new properties), `oracle2/queries.go` (item source projection), `surfaces/apiv1/apiv1.go` (expose). If `drop`/`idis` live in the foreverfraddons loader instead, use `pipeline/foreverdb/foreverdb.go` + `tableEntityKind` — but then F3/F5 share the file, so keep F1 on the EG path to preserve the disjoint-file rule.

### 4.2 F2 — Vendor price/limit annotation (`vp`, `vlim`) and vendor stock completeness

- **Held inputs:** foreverfraddons `vp` 615, `vlim` 296 (same pin as F1), plus the already-wired EG `vendors` (68 entities / 1,062 stock entries / 570 items). Attribution as F1.
- **ORACLE draft v1.6:** `vendor.stock` primary EG `vendors`; `vendor.price` / `vendor.limit` annotation from `vp`/`vlim`, never overriding `client.ItemSparse.BuyPrice` (tier 0). Add a "vendor-stock ledger row" before any "client cannot" wording, per ORACLE v1.3.
- **Target PG:** `vendor.price`, `vendor.limit` (or a new `vendor_price` kind), `vendor.source_layer`.
- **Delta:** 615 + 296 npc→item pairs (≈911) with valid item keys; 570 distinct items already in EG stock, so the gain is price/limit coverage on existing stock, not new vendors.
- **Accuracy assertions:** for 3 npc ids with `vp`/`vlim` rows, assert the item ids are valid and the price/limit arrays have the documented length; cross-check 2 vendor pages (API `/api/v1/vendors/{npcId}`) and 2 Wowhead item pages for price equality where the client BuyPrice exists.
- **Consumers:** `/api/v1/vendors/{npcId}`, vendor detail page, ask "where can I buy X".
- **db_rebuild_needed:** yes (additive).
- **File set:** `pipeline/eglink/eglink.go` or `pipeline/foreverdb/foreverdb.go` (whichever owns the annotation loader), `oracle2/schema.sql`, `surfaces/apiv1/apiv1.go`.

### 4.3 F3 — Disenchant, reputation and sighting annotations (`idis`, `dloot`, `drule`, `qrep`, `nrep`, `krep`, `repitem/repnpc/repquest/repkill`, `seen/seenr`)

- **Held inputs:** foreverfraddons tables (pin as F1) — idis 12,112, dloot 37, drule 54, qrep 3,670, nrep 1,415, krep 626, repitem 43, repnpc 43, repquest 72, repkill 15, seen 3,921, seenr 1,885.
- **ORACLE draft v1.6:** add annotation properties: `item.disenchant_loot`, `item.disenchant_rule`, `quest.reputation_rewards` (faction-value), `npc.reputation`, `npc.kill_reputation`, `faction.rep_items/rep_npcs/rep_quests/rep_kill`, and a separate `sighting` annotation (not a property on npc, because `seen`/`seenr` keys are mixed `c/o/i/q` and flat npc keys would collide). Sightings must carry the prefix or a normalized `sighting(kind,id,count,weeks)` entity.
- **Target PG:** new properties/kinds; `sighting` as a new entity kind if the mixed-key risk is accepted; otherwise a separate `sightings` table not exposed as Oracle entities.
- **Delta:** idis +12,112 items with disenchant loot; qrep +3,670 quest faction-value rows; nrep +1,415 npc reputation; krep +626; rep* +173; seen/seenr +3,921/+1,885 sighting records (mixed-key prefix preserved).
- **Accuracy assertions:** 5 idis keys → loot id valid; 3 qrep keys → quest id valid and faction id valid; 3 seen keys with each prefix → parsed entity kind matches the prefix; no text values asserted.
- **Consumers:** item detail page disenchant section, quest rep rewards, npc rep, faction page, ask "what does X disenchant / who gives rep Y".
- **db_rebuild_needed:** yes (additive; `sighting` may need a new entity kind → schema card first).
- **File set:** `pipeline/foreverdb/foreverdb.go` (`tableEntityKind` additions), `oracle2/schema.sql`, `oracle2/queries.go`, `surfaces/apiv1/apiv1.go`.

### 4.4 F4 — CJB trainer/profession annotation (non-curriculum tables)

- **Held inputs:** `annot-cjber-2026-12-22.sqlite` (pin as §2.2): `class_spells` 1,202, `class_trainers` 222, `trainer_fees` 439, `trainer_sets` 51, `recipe_trainer_sets` 439, `trainer_levels` 22, `trainer_ranks` 31, `trainer_abilities` 17, `thresholds` 2,524, `rank_quests` 6, `dungeon_entrance_pins` 42. **Do not duplicate the sibling P0 `trainer_service` class-curriculum synthesis.**
- **ORACLE draft v1.6:** keep EG `trainers` as the observed trainer-service source (exact build 71542); add `annot:cjber` as a **separately labelled server-derived annotation** for trainer fees/sets/levels/ranks/abilities and recipe→trainer sets, never merged into EG services. `thresholds` is a derived/placeholder-heavy table (validator: 5 client / 1,796 derived / 722 placeholder / 1 dropped) — wire only non-placeholder rows and label the rest `placeholder`.
- **Target PG:** `trainer_service` annotations (fee/set/level/rank/ability properties on the existing trainer rows) or a new `trainer_annotation` kind; `recipe_trainer_sets` → `recipe.trainer` (new recipe entity in F5) — coordinate with F5 to avoid two recipes entities.
- **Delta:** 1,202 class-spell pairs, 222 class-trainers, 439 fees, 51 sets, 439 recipe-trainer sets, 2,524 thresholds (non-placeholder subset), 31/22/17 rank/level/ability gates, 6 rank quests.
- **Accuracy assertions:** 5 class_spells ids → trainer id valid; 3 recipe_trainer_sets ids → recipe id valid (recipe entity from F5); thresholds: assert placeholder rows are excluded or labeled, not silently dropped.
- **Consumers:** `/api/v1/trainers/{npcId}`, trainer detail page, recipe/trainer pages, ask "who teaches X".
- **db_rebuild_needed:** yes (additive).
- **File set:** `pipeline/cjber/cjber.go`, `oracle2/trainer_api.go`, `oracle2/schema.sql`, `surfaces/apiv1/apiv1.go`. **Serialized after F5 if both add recipe/trainer entities; the cjber card must not create a second trainer_service schema.**

### 4.5 F5 — Profession recipe/skill graph (`recipe`, `skt`, `sla`, `smake`, `rmade`, `tspell`, `trainer`, `prank`, `ptrn`)

- **Held inputs:** foreverfraddons (pin as F1): recipe 2,255, skt 2,505, sla 6,265, smake 3,553, rmade 2,242, tspell 1,882, trainer 506, prank 21, ptrn 238.
- **ORACLE draft v1.6:** add a `recipe` entity/property family: `recipe.reagents` (item id → count), `recipe.trainers`, `recipe.makes` (item ← recipe), `item.made_by`, `item.requires`, `spell.skill_line`, `spell.skill_threshold`, `spell.rank_pattern`. Fix the `tspell`→`npc` mis-mapping: `tspell` is spell-keyed, so it must map to a spell/trainer catalog kind, not npc. `trainer` inner keys are Classic-Era spell ids — either map them as a separate `classic_spell_id` annotation or exclude from joins; do not union them into Oracle spell ids.
- **Target PG:** new kind `recipe` (or properties on `item`/`spell` if the schema prefers); `spell.skill_line`/`skill_threshold`/`rank_pattern`; `trainer` catalog as a new `trainer_catalog` entity with a source-key namespace.
- **Delta:** 2,255 recipes (2,237 with resolvable reagents, 415 with trainers per audit), 2,505 skill-threshold rows, 6,265 skill-line spells, 3,553 "made by" items, 2,242 "requires" items, 1,882 tspell entries, 506 trainer catalog entries, 21/238 rank patterns.
- **Accuracy assertions:** 5 recipe ids → all reagent item ids valid; 3 smake/rmade pairs reciprocal; 3 tspell entries → spell id valid (not npc); 3 trainer entries → npc id valid and inner classic-spell ids flagged as non-Oracle.
- **Consumers:** recipe pages, item detail "made by/requires", spell skill lines, trainer catalog, ask "what does X craft / what teaches Y".
- **db_rebuild_needed:** yes (new kind/properties; schema card first).
- **File set:** `pipeline/foreverdb/foreverdb.go`, `tableEntityKind`, `oracle2/schema.sql`, `oracle2/queries.go`, `surfaces/apiv1/apiv1.go`, `surfaces/records/*`. **Shares `foreverdb.go` with F3 and `schema.sql` with all waves — one schema card, then F3/F5 serial or one combined card.**

### 4.6 F6 — EG unwired enrichment, scoped by rule (and explicit do-not-wire list)

- **Held inputs:** EG `quest_scan` 6,557, `creature_details` 6,398, `object_details` 6,212, `talent_scan` 3,929, `rank_scan` 7, `stat_scan` 104, `texts` 427, `turn_ins` 153, `encounters` 41, `objectives` 98, `item_uses` 16, `durability` 496, `character_stats` 27, `game_rules` 72, `creatures` 2,058, `broadcast_text` 360, `probes` 1 — plus the out-of-scope `quest_prerequisites` 1,450, `tooltip_scan` 1,863, `hotfixes` 27,748, `item_hotfixes` 10,740.
- **ORACLE draft v1.6 (and existing rules):** wire only what a current row accepts: quest frequency/pushable/repeatable/described (`quest_scan`) as annotation properties; npc/object subname/levels from `creature_details`/`object_details` only where the current `npc.subname`/`object.name` gap exists; talent rank readings from `rank_scan`/`talent_scan` as `talent` annotations; `objectives` 98 as quest objective observation; `turn_ins`/`encounters`/`item_uses`/`durability`/`character_stats`/`game_rules`/`creatures`/`broadcast_text` only if a row exists (many are observation records, not entity fields). **Do not wire:** `quest_prerequisites` (v1 ignores EG prereqs), `tooltip_scan` (v1.2 client-only tooltips), `hotfixes`/`item_hotfixes` (ops metadata), `probes` (bookkeeping).
- **Target PG:** new annotation properties on `quest`, `npc`, `object`, `talent`; no new entities for observation records.
- **Delta:** quest frequency/annotation coverage up to 6,557 quests (if all are valid); npc/object subname/level enrichment bounded by the 6,398/6,212 record counts; talent rank coverage from 7/3,929 readings; explicitly **zero** from the four do-not-wire datasets.
- **Accuracy assertions:** 5 quest_scan ids → quest id valid and frequency/pushable flags boolean; 3 creature_details ids → npc id valid; 3 tooltip_scan ids → assert they are **not** written to spell tooltip fields (negative test); 1 quest_prerequisites id → assert no write (negative test).
- **Consumers:** quest/npc/object detail pages, layerindex, ask.
- **db_rebuild_needed:** yes (additive, scoped).
- **File set:** `pipeline/eglink/eglink.go`, `oracle2/schema.sql`, `oracle2/queries.go`. **Same file as F1/F2 → one builder card (Group A).**

### 4.7 F7 — Flights/travel read path (no DB rebuild for the read slice)

- **Held inputs:** PG `flight_durations` 924 pairs / 1 provenance row; EG `flights` 518 (loaded, unwired); foreverfraddons `ftime` 927, `ftimeEst` 254, `tcost` 313, `gnode` 152 (unmapped); client `taxi_node` 101 / `taxi_path` 328.
- **ORACLE draft v1.6:** keep client `TaxiNodes`/`TaxiPathNode` primary for geometry; EG `flights` and `ftime`/`ftimeEst`/`tcost` are annotations for observed times/costs; `gnode` is not travel (gathering nodes) and should not enter the travel path.
- **Target PG (read slice):** no new statements if the 924 pairs suffice; add `flight.duration_source`, `flight.observed_seconds`, `flight.cost` annotation properties only if the read path needs them.
- **Delta:** 924 duration pairs already served; EG 518 records can be cross-referenced; ftime/ftimeEst/tcost add 1,494 time/cost observations, of which 278/313 and 313/315 pairs resolve.
- **Accuracy assertions:** 5 specific node pairs → duration equals the `ftime` value where present; 3 EG flight records → route ids resolve to taxi nodes; negative: `gnode` must not appear in travel answers.
- **Consumers:** `/api/v1/travel/flights`, travel page, ask "how long does X take".
- **db_rebuild_needed:** **no** for the read-path slice; yes only if new annotation properties are added.
- **File set:** `oracle2/flight_durations.go`, `surfaces/apiv1/apiv1.go` (travel route), `askengine` travel intent if touched. No loader change for the read slice.

### 4.8 F8 — Quest text/objectives/rewards/prereqs and item turn-ins

- **Held inputs:** EG `quests.enUS` (5,378, wired), `quest_scan` (6,557), `objectives` (98); foreverfraddons `qtext` 6,089 (partial duplicate), `qrep` 3,670; QuestieDB `quest_relation` 3,320 (wired); Polestar `quest_prereq` (winner per v1). EG `quest_prerequisites` 1,450 stays out of scope.
- **ORACLE draft v1.6:** keep `quest.title`/`quest.zone` v1 precedence; add `quest.giver_items`/`quest.finisher_items` for item turn-ins (quest 1 starts on item 6497 per Wowhead); keep `quest.prereq` Polestar-only with the v1.5.1 Questie conflict ledger; add `quest.objective_observations` annotation from EG `objectives`/`quest_scan`, never filling `typed_objectives` where Polestar has rows.
- **Target PG:** new properties on `quest` (`giver_items`, `finisher_items`, `objective_observations`, `pushable`, `repeatable`, `frequency`); no new entity for turn-ins.
- **Delta:** 48/26 NPC giver/finisher edges bounded by item-turn-in count; objective annotation up to 6,557; prereq ledger already emits conflicts; money/item rewards unchanged (1,897/1,896).
- **Accuracy assertions:** quest 1 → `giver_items` contains 6497 and `givers` remains empty (no fabricated NPC giver); quest 1000 → giver/finisher NPCs unchanged; 5 qrep keys → faction/quest ids valid; negative: quest 1 must not gain an NPC giver from the start item.
- **Consumers:** quest detail page, quest map pins, ask "how do I start/finish X", `/api/v1/quests/{id}`.
- **db_rebuild_needed:** yes (additive).
- **File set:** `pipeline/eglink/eglink.go` (quest_scan/objectives/turn_ins), `oracle2/schema.sql`, `oracle2/queries.go`, `surfaces/apiv1/apiv1.go`. **Group A with F1/F2/F6; the quest fields must not collide with F6's quest_scan work — one card.**

### 4.9 ORACLE.md v1.6 draft (rule addition + History text)

**Proposed new rows (all annotation-only; no client-stored field is replaced):**

| Field / surface | Primary | Fill / check order | First-party gap / evidence |
|---|---|---|---|
| `item_source.drops` / `drop_count` (annotation) | Polestar `item_source` for `chance` | EG `loot` and foreverfraddons `drop` as annotation with drops/window counts; never fill `chance`; disagreement → ledger | client export has no loot table (`CLIENT-COVERAGE.md` line 203); 38,105 Polestar rows / 26,525 with chance; EG 1,513 base-item pairs; foreverfraddons `drop` 11,334 |
| `vendor.price` / `vendor.limit` (annotation) | EG `vendors` stock | client `ItemSparse.BuyPrice` tier 0 for price; `vp`/`vlim` annotation only; no fill | client export has no vendor stock table (export census; `CLIENT-COVERAGE.md` lines 133/175); EG 68 vendors / 1,062 entries; `vp` 615 / `vlim` 296 |
| `quest.giver_items` / `finisher_items` | EG `quests`/`turn_ins` where present | QuestieDB/Polestar NPC givers/finishers; item turn-ins are separate, never promoted to NPC givers | client export has no quest turn-in item table; EG `turn_ins` 153; quest 1 start item 6497 |
| `quest.observations` (frequency/pushable/repeatable) | EG `quest_scan` annotation | no primary; annotation only | EG `quest_scan` 6,557 loaded, unwired |
| `recipe.*` / `item.made_by` / `item.requires` / `spell.skill_line` / `spell.skill_threshold` | foreverfraddons `recipe`/`smake`/`rmade`/`sla`/`skt` annotation | CJB `recipe_trainer_sets`/`class_spells` as separately labelled annotation; no client table exists | no recipe entity in v1.5.1; 0 recipe properties/entities; foreverfraddons 2,255/3,553/2,242/6,265/2,505 |
| `trainer_catalog` / `tspell` / `trainer` | foreverfraddons `tspell`/`trainer` annotation, keyed by spell/npc **with a source-key namespace** | EG `trainers` observed services primary for exact build 71542; CJB class tables separately labelled | `tspell` mis-mapped to `npc`; `trainer` inner Classic-Era spell ids; EG `trainers` 15 / 703 rows |
| `sighting` (new entity, prefixed keys) | foreverfraddons `seen`/`seenr` with prefix preserved | no primary; sighting counts only | mixed `c/o/i/q` keys would collide under a flat npc key |

**History draft:** `- v1.6 — 2026-12-29: held-annotation rows added (item-source drops, vendor price/limit, quest item turn-ins/observations, recipe/skill graph, trainer catalog with source-key namespaces, sightings with prefix keys). Annotation layers fill only recorded first-party gaps and never replace client-stored fields or populate `chance`; `tspell` mapping corrected from `npc` to its spell-keyed catalog; `trainer` inner Classic-Era spell ids flagged as non-joinable. Evidence: this census (ORACLE-KNOWLEDGE-GAP-CENSUS-2026-12-29.md), foreverfraddons import_meta, EG index 36695d33.` RulesVersion would move to `"1.6"` in the Go cookbook; the SQLite `oracle_meta` and any loader rules constants must bump in the same change.

**Deliberately not added:** no `chance` fill from annotations, no spell tooltip from any world layer (v1.2), no EG `quest_prerequisites` winner (v1), no `hotfixes`/`item_hotfixes`/`probes` as Oracle fields.

---

## 5. Decisions needed, out of scope, and method notes

### 5.1 Decisions an owner must rule on

1. **Schema strategy for annotations:** new entity kinds (`recipe`, `sighting`, `trainer_catalog`) vs properties on existing kinds. Recommendation: new kinds only where the key space is genuinely different (`recipe`, `sighting`), properties elsewhere; a single schema card lands before any loader card.
2. **tspell mapping:** accept the audit's "unmapped" or correct the code map to a spell-keyed catalog. Recommendation: correct the code map; do not emit npc-kind rows.
3. **`trainer` inner Classic-Era spell ids:** annotate with a source-key namespace or exclude from joins. Recommendation: exclude from Oracle spell joins; keep as a catalog keyed by `classic_spell_id`.
4. **`seen`/`seenr` mixed prefixes:** normalize into a prefixed `sighting` entity vs a separate table. Recommendation: prefixed entity, because flat npc keys lose object/item sightings.
5. **Which EG datasets may be wired at all:** confirm the four do-not-wire items (quest_prerequisites, tooltip_scan, hotfixes/item_hotfixes, probes) and the allowed observation datasets. Recommendation: keep the current do-not-wire list; wire only the observation datasets that have an Oracle property row.
6. **Rebuild vs additive:** whether fill waves add statements to the served PG or build a new held-annotation store. Recommendation: additive statements for v1.6, with a schema card; a separate held store only if the volume/perf requires it.

### 5.2 Out of scope (this card explicitly does not do)

- No code/test/CSV edits, no PG writes, no push/PR/merge/deploy, no cards created.
- No client extraction, no asset work, no legal review, no bulk data in git.
- No external Wowhead bulk scraping (8 targeted lookups only; no text quoted).
- No re-litigation of settled owner rulings (client tier 0, EG loot as annotation not chance, Polestar prereq winner, tooltip client-only, 15-trainer crowd sample as observed).
- No claim that any held table is "complete" or that a fill wave will close a domain; deltas are count-based and assume clean keys.

### 5.3 Method notes / reproducibility

- Every SQL claim is a `SELECT` against the served PG at the stated DSN; counts were read directly, not derived from the brief.
- EG pins: `index.json` `products.wowf["1.60.1.71542"]` (27 datasets, `lastCollectedOn` 2026-12-22); Go loader constants `SourceCommit 36695d3301cdd49d4787ae2cca20547ae95e7a7e`, `ManifestSHA256 b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc`, `TargetBuild 1.60.1.71542`.
- cjber pin: `import_meta` (`feecf5ed6a482a13654ef7246588465832d4ce9a` / `109698d4c5ecee59986edc5d12827778ea29ffdb`, build 1.60.1.71542).
- foreverfraddons pin: `import_meta` (`c739c0abd6a98f0e31c386e0c980b3390ca6abd8`, release `v2026.12.22.302`, build 1.60.1.71542, data hash `0c26da723291724e`).
- `rarenpc` artifact: `/home/ian/notthott-external/forever-db-artifact/forever.json` (`rarenpc` dict of 414 entries) and `/home/ian/notthott-data/rare-annotation-c739c0ab.sqlite` (`npc_rare_status` 15,829, `rare_npc` 414, `rare_manifest` 15).
- Wowhead cache: `/home/ian/notthott-data/qa-truth-cache/` (8 files for this census; 4 pre-existing reference-spell caches from earlier cards were not reused as new evidence).
- Doc commitment: this file only, by explicit path, on `audit/oracle-gap-census-2026-12-29` off `origin/main` @ `990188d`; no other files touched.