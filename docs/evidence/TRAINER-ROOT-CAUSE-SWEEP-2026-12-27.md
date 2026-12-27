# Trainer root-cause sweep: held-source census and verification

- **Card:** `t_6a5bd863` — "BUG: Trainers missing from 'Who teaches Frostbolt Rank 1'?"
- **Owner report / standing rule:** missing Frostbolt trainers versus Wowhead; solve the disease, not spell `116` specifically.
- **Author / date:** bender, 2026-12-27 (measurements 20:04–20:10 UTC).
- **Scope:** read-only held-source census and candidate verification. No CSV edits, PG writes, push, PR, or deploy.
- **Worktree:** `/home/ian/notthott/.worktrees/t_6a5bd863`; §10 identifies the tested base.
- **No Blizzard data embedded:** this doc records counts, schemas, table/column names and ID-set relationships only. No spell/NPC names, no row payloads, no bulk exports, no asset packs.

---

## 1. Method and provenance discipline

- **SQLite:** every `.sqlite`/`.sqlite3`/`.db` file under `/home/ian/notthott-data` opened read-only via `file:<abs path>?mode=ro` (Python 3.14.9 built-in `sqlite3` module, lib SQLite 3.53.1). No writes, no exports, no vacuums, no temp tables persisted. All 26 files enumerated; 25 are valid databases, 1 is a zero-byte placeholder.
- **PostgreSQL:** production DSN in use by `:8123`, opened with `options='-c default_transaction_read_only=on'`:

  ```
  dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql
  options='-c default_transaction_read_only=on'
  ```

  Database `oracle_v3_f1_b777b9da` (postmaster start 2026-12-24 19:23:52 EST), role `notthott`. Only `SELECT` statements were issued; no DDL/DML; no `statements` writes.
- **Provenance pin per value:** file path + SHA-256 + byte size (section 4); PG: database, `target_build`, `layer`, `source`, and row counts (section 3). Measurement time: **2026-12-27T20:04Z–20:10Z**.
- **Tools:** Python 3.14.9 (`sqlite3` module, lib SQLite 3.53.1), psql 18.7 (Ubuntu), sqlite3 CLI 3.53.4 (not required; Python module used for all file scans).
- **What this doc does not claim:** it does not run the Ask/API disease sweep, does not assert resolver expectations, and does not edit any product file. The census is a measurement of holdings, not a fix.

---

## 2. Baseline as reported (comment 3583) — as reported, not re-run here

The following numbers are quoted from comment 3583 (bender, 2026-12-27) — the prior attempt's baseline. **They are reported as-is; this census pass did not re-run the live `:8123` Ask probes**, so they are not re-measured or endorsed as current.

Reported sample-selection rule: SQLite `SELECT DISTINCT Spell FROM SkillLineAbility WHERE ClassMask <> 0 ORDER BY Spell`; join those IDs to PG `spell/name`; partition by presence of `trainer_service/trainers`; sort each partition by unique global case-insensitive name first, then numeric `entity_id`; take 40 per partition.

| Probe class (80 spells each unless noted) | answered | not_found | ambiguous | Ask↔SQL mismatches | Ask↔API mismatches | trainer links |
|---|---|---|---|---|---|---|
| Plain name (`who teaches <name>`) | 17 | 33 | 30 | 23 | 23 | 21 |
| Same, plus `rank 1` phrasing | 4 | 70 | 6 | 36 (incl. 6 among the 10 sampled records actually labeled Rank 1) | — | 8 |
| Explicit ID (`who teaches spell <id>`) | 40 | 40 | — | 0 | 0 | 53 |

- Plain-name and `rank 1` partitions sum to 80 each (17+33+30; 4+70+6). Only 24 of the positive side had unique plain names (letters, spaces, hyphens).
- `API↔SQL` was reported as **zero mismatches throughout**; the explicit-ID row carries zero Ask↔SQL and zero Ask↔API mismatches.
- These are exploratory comparisons. The rank probe above used the sampled spell's ID, which is not necessarily the requested rank. The exact-rank oracle and the confirmed resolver cause are in §10.

### Exact resolver expectations — forthcoming

The per-card oracle tiers are **not measured in this census pass** and are not asserted here. They are the gate the implementation must demonstrate:

- **Tier 1 (strict set equality):** ≥40 SQL-positive + ≥40 SQL-negative spells from the same deterministic `SkillLineAbility WHERE ClassMask <> 0` rule; probe `who teaches spell <id>` on preview and `/api/v1/spells/{id}` and read-only SQL; assert `Ask_npc_id_set == SQL_npc_id_set == API_taught_by_npc_id_set` on all ≥80 spells with **0 mismatches**.
- **Tier 2 (unique plain names + `rank 1`):** zero false/wrong-rank answers; the exact-rank baseline of **3** drops to **0** on the same probes. For a uniquely resolved rank, match both the SQL rank record ID and its trainer set. On an unresolved or ambiguous rank, do not return trainers.
- **Tier 3 (reverse + API parity):** ≥15 trainer NPCs' `trainer.spells_taught_by` must not contradict SQL `trainers` rows; `/api/v1/spells/{id}` `taught_by` must equal the SQL `trainer_service` NPC set on all Tier-1 spells (**0 mismatches**).

These expectations are "forthcoming" until the fix and its verify script produce the before/after counts. No gate is claimed by this census.

### What this census re-measured independently (source side)

The source-side counts below were re-measured now and agree with the comment: **703 PG `trainer_service` statements / 867 service entries / 15 NPC ids / 703 distinct spells**; **423 `world:eglink` NPC `name` statements**; **`annot-foreverdb.trainer` 1,811 distinct `s` keys with 181 overlapping Forever `SpellName` and 1,806 overlapping held Classic Era `SpellName`**; **`annot-cjber.trainer_abilities` 17 prerequisite rows across 17 NPCs and 7 distinct spell ids, with none equal to 116/133/168**. The Ask-probe baseline numbers above were not re-run.

---

## 3. PostgreSQL read-only census

### 3.1 `statements` inventory

| Metric | Value |
|---|---|
| Rows | 870,588 |
| Distinct `kind` | 28 |
| Distinct `property` | 174 |
| Distinct `layer` | 11 |
| Columns | `guid, kind, entity_id, property, value_json, rank, layer, source, source_commit, target_build, retrieved_at` |
| PK / indexes | `statements_pkey (guid)`; `idx_stmt_ent (kind, entity_id, property)`; trigram GIN on `value_json #>> '{}'` for `name`/`title` |

Layer totals: `client` 647,410; `world:questie` 91,180; `world:polestar` 80,858; `world:eglink` 32,824; `community:foreverdb` 15,829; `oracle:zone_levels` 1,468; `derived` 783; `derived_npc_levels` 63; `annot:cjber` 60; `derived_quest_levels` 58; `derived_client_exploration` 55.

Kind totals (28): `spell` 292,772; `item` 238,197; `quest` 95,722; `item_detail` 75,915; `npc` 42,892; `object` 41,557; `zone` 21,030; `npc_rare` 15,829; `npc_spawn` 10,631; `object_spawn` 7,677; `talent` 4,802; `faction` 4,054; `item_source` 3,836; `quest_relation` 3,320; `item_set` 3,240; `taxi_path` 1,638; `reputation` 1,559; `mount` 1,303; `zone_level` 910; `race` 856; `trainer_service` 703; `vendor` 611; `dungeon` 504; `taxi_node` 404; `holiday` 200; `talent_tab` 162; `creature_family` 153; `title` 111.

### 3.2 Teaching-relevant inventory (the decisive query)

```
SELECT kind, property, layer, count(*)
FROM statements
WHERE value_json::text LIKE '%"npc_id"%' AND value_json::text LIKE '%"spell_id"%'
GROUP BY 1,2,3;
```

Result: **exactly one group** — `trainer_service | trainers | world:eglink | 703`.

Companion counts: 703 statements contain an `npc_id` key and 703 contain a `spell_id` key — the same 703 rows. **There is no second PG property holding NPC→spell pairs**, and no `trainer_service` row outside `layer='world:eglink'` (0 rows).

### 3.3 `trainer_service` detail

| Metric | Value |
|---|---|
| Statements / distinct `entity_id` / distinct `value_json` | 703 / 703 / 703 |
| Service entries (jsonb array elements) | 867 |
| Distinct `npc_id` inside entries | 15 |
| Distinct `spell_id` inside entries | 703 |
| Entry-length distribution | 539 statements × 1 entry; 164 statements × 2 entries |
| Rows with `npc_id=0` or `spell_id=0` | 0 |
| All rows: `source` | `world:eglink trainers.json` |
| All rows: `target_build` | `1.60.1.71542` |
| All rows: `layer` | `world:eglink` |
| All rows: `source_commit` / `retrieved_at` | NULL / NULL |
| All rows: `rank` | `normal` |

Referential integrity against PG spell/npc name statements: **867/867 pairs** have a `spell` + `name` statement and **867/867** have an `npc` + `name` statement (across layers). PG client spell-name entities: **33,200** distinct `entity_id` (`kind='spell'`, `property='name'`, `layer='client'`).

### 3.4 The 423 vs 15 ID-namespace caveat (precision finding)

- PG `world:eglink` `npc` + `name` statements: **423 statements / 423 distinct entities**.
- The 15 trainer `npc_id` values in `trainer_service` are **not** among those 423: overlap = **0**. Each of the 15 has exactly one `npc` + `name` statement, in `world:questie` (12 ids) or `world:polestar` (3 ids).
- `oracle-v1.4.oracle_trainers` has 423 rows; 15 have `eg_present=1` and those 15 ids are **exactly** the 15 eglink trainer ids; 408 have `eg_present=0`. The `oracle_trainers` id set is disjoint from the 423 PG `world:eglink` name entities.
- Consequence: the two "423" figures are counts that coincide numerically but are **different populations** (PG eglink name entities vs the oracle trainer roster). The 15 trainers are the intersection of the eglink `trainers` table and `oracle_trainers.eg_present=1`. Any doc line that says "423 trainer-tagged NPC names" must carry this qualification; the count alone does not establish trainer tagging.

### 3.5 PG provenance pins

- DB `oracle_v3_f1_b777b9da`, read-only transaction; no writes.
- `trainer_service` rows: `source='world:eglink trainers.json'`, `target_build='1.60.1.71542'`, `layer='world:eglink'`, `rank='normal'`, no `source_commit`/`retrieved_at`.
- The export named by `source` is held as `/home/ian/notthott-data/world-eglink-36695d33.sqlite` (SHA-256 `86714c7971699f729e9b8528fc17bcf10ab2c9de1748b8c49f488e016acdaf87`, 24,858,624 bytes).

---

## 4. SQLite holdings census (all 26 files under `/home/ian/notthott-data`)

Enumerated recursively; every readable file opened `mode=ro`. "Candidate tables" lists only tables relevant to NPC→spell, spell identity, or trainer annotations; the 1,165-table client exports contain many unrelated DB2 tables, which are not listed.

| # | File | Bytes | SHA-256 | Tables | Candidate tables (rows) | Disposition |
|---|---|---|---|---|---|---|
| 1 | `./agent-verify-71619-20261223T1440/current.sqlite` | 147,992,576 | `1346a2580b59effd92116f8800f8a1e8fce4e294d850eeee281ad8bfb0842a5d` | 1,165 | `Creature`=190, `SkillLine`=154, `SkillLineAbility`=7,854, `Spell`=32,576, `SpellName`=32,579 | Verification snapshot; byte-identical to `wowf-1.60.1.71619.sqlite` (same SHA-256) — duplicate, not independent. |
| 2 | `./agent-verify-71619-20261223T1440/wowf-1.60.1.71619.sqlite` | 147,992,576 | `1346a2580b59effd92116f8800f8a1e8fce4e294d850eeee281ad8bfb0842a5d` | 1,165 | same as row 1 | duplicate of row 1 / `wowf-1.60.1.71619.sqlite`. |
| 3 | `./annot-cjber-2026-12-22.sqlite` | 1,196,032 | `7dba40fe4ea4c9365ecaceeb736e90db81977a46d74edff258d4be63c3004e32` | 15 | `class_spells`=1,202, `class_trainers`=222, `rank_quests`=6, `recipe_trainer_sets`=439, `trainer_abilities`=17, `trainer_fees`=439, `trainer_levels`=22, `trainer_ranks`=31, `trainer_sets`=51 | CJBERR annotation layer; class/trainer index, set membership and prerequisite rows only. |
| 4 | `./annot-foreverdb-c739c0ab.sqlite` | 50,786,304 | `42908f31a43a667c1329b166b221a230946dc6ef0fefc434d82cb02d1d951ea1` | 35 | `trainer`=506 | ForeverDB annotation ledger; `trainer.s` keys are Classic Era spell IDs, not Forever IDs. |
| 5 | `./classicera-1.15.9.71313.sqlite` | 81,264,640 | `5b30a7a688b51c736455f7c8b2cdf99ec10eb20f5330ce0209c0f158ff3fd595` | 971 | `Creature`=1, `SkillLine`=129, `SkillLineAbility`=6,143, `Spell`=31,249, `SpellName`=31,249 | Classic Era client export (1.15.9.71313); `SkillLineAbility` is class-skill mapping, not NPC. |
| 6 | `./diff-forever-1601-71619-vs-era-1159.sqlite` | 16,531,456 | `7d53ae4b232cc9a618a70383c94dbceacb98bd481ee17495010a1942c38cb220` | 5 | — | Derived diff artifact (build vs era comparison); 5 summary tables, no mapping tables. |
| 7 | `./diff-forever-1601-vs-era-1159.sqlite` | 16,527,360 | `8c2fbbbb74e160f6cb9012b97ca0e39caceffda11dd1f8a043a6a03a2b2000a5` | 5 | — | Derived diff artifact; 5 summary tables, no mapping tables. |
| 8 | `./oracle-v1-2026-12-22.sqlite` | 21,606,400 | `8110a2ae29ea8c26903a589c376e77f6861b7d1d0423f330bacf446f6bfeaad4` | 6 | `items`=32,104, `npcs`=15,829, `quests`=6,362 | Oracle v1 snapshot; no trainer mapping tables. |
| 9 | `./oracle-v1-2026-12-23.sqlite` | 22,560,768 | `27b1e43708d1a0c964e5d8727f83c7bb236a6992f9ef76a4e0f6e09eeaf0f7b1` | 6 | `items`=32,104, `npcs`=15,829, `quests`=6,362 | Oracle v1 snapshot; no trainer mapping tables. |
| 10 | `./oracle-v1.3-2026-12-23.sqlite` | 27,197,440 | `ba1ea638c9af66f522ce0723b7e0f4b359063ae56d3b6022d25e15a0b425e23f` | 13 | `items`=32,104, `npcs`=15,829, `oracle_trainer_annotations`=2,207, `oracle_trainer_services`=867, `oracle_trainers`=423, `quests`=6,362 | Derived trainer snapshot from the same eglink export (867 pairs identical to PG) — not independent. |
| 11 | `./oracle-v1.4-2026-12-23.sqlite` | 27,549,696 | `d5fc48ca5e13cecee23f2457b14ffe52eba533c471947e1c9b383f5ca00f9e9b` | 13 | same as row 10 | same derived snapshot; not independent. |
| 12 | `./rare-annotation-c739c0ab.sqlite` | 1,064,960 | `9ec746e54701b4f896eb1a2775e4b717ed601baecb6b6a3bc2840a446a5b1e45` | 3 | `npc_rare_status`=15,829, `rare_npc`=414 | Rare NPC annotation ledger; rare status, not spell teaching. |
| 13 | `./repin-71542/base/current.sqlite` | 147,800,064 | `d76c137578be313313621b1ac957eca8b98637807e6e85cae6945adc9b22b0e3` | 1,165 | `Creature`=190, `SkillLine`=154, `SkillLineAbility`=7,854, `Spell`=32,566, `SpellName`=32,569 | 71542 base export; byte-identical to `repin-71542/base/wowf-1.60.1.71542.sqlite` (same SHA-256) — duplicate pair. Content differs from `wowf-1.60.1.71542.sqlite` (32,566/32,569 vs 33,188/33,191 spells); do not merge counts. |
| 14 | `./repin-71542/base/wowf-1.60.1.71542.sqlite` | 147,800,064 | `d76c137578be313313621b1ac957eca8b98637807e6e85cae6945adc9b22b0e3` | 1,165 | same as row 13 | duplicate of row 13. |
| 15 | `./repin-71542/wowf-1.60.1.71542.sqlite` | 0 | — (zero-byte) | — | — | **Unusable placeholder** — 0 bytes; no schema, no counts; excluded from every census number. |
| 16 | `./repin-71619/base/wowf-1.60.1.71619-cdn.sqlite` | 147,988,480 | `383b67f8506dace56be86f36da2963cb0c28aa4f6678d4599b9c5bb056cb4197` | 1,165 | `Creature`=190, `SkillLine`=154, `SkillLineAbility`=7,854, `Spell`=32,576, `SpellName`=32,579 | 71619 CDN base export; unique SHA-256. 32,576/32,579 spells — distinct from the 71619 hotfix export (33,197/33,200) and from `wowf-1.60.1.71619.sqlite`; do not merge counts. |
| 17 | `./repin-71619/firstparty-union/backup-served-raidbots-04421923.sqlite` | 159,449,088 | `0442192396e495e1c41a140e241d8f3c7d759662130ebd1caa0c329ff26a6849` | 1,165 | `Creature`=190, `SkillLine`=154, `SkillLineAbility`=7,861, `Spell`=33,197, `SpellName`=33,200 | Union backup of the served 71619 CDN export; byte-identical to `repin-71619/hotfix/…` (same SHA-256) — duplicate. |
| 18 | `./repin-71619/firstparty-union/hotfix/wowf-1.60.1.71619-cdn.sqlite` | 155,160,576 | `88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad` | 1,165 | `Creature`=190, `SkillLine`=154, `SkillLineAbility`=7,861, `Spell`=33,197, `SpellName`=33,200 | 71619 hotfix-layer export; byte-identical to `wowf-1.60.1.71619.sqlite` (same SHA-256) — duplicate. |
| 19 | `./repin-71619/hotfix/wowf-1.60.1.71619-cdn.sqlite` | 159,449,088 | `0442192396e495e1c41a140e241d8f3c7d759662130ebd1caa0c329ff26a6849` | 1,165 | same as row 17 | 71619 hotfix-layer export; byte-identical to the union backup above (same SHA-256) — duplicate. |
| 20 | `./world-blizzardapi-static-1.60.1_70399-forever-us.sqlite` | 3,313,664 | `1ccddb34898009e6297f8b3060ea6f06f6851a651c00b894b4dbfc5221bb1e32` | 3 | — (see §5 row 22) | Blizzard static API response archive (talent/achievement/item-set/talent-tree/playable-class); no spell/trainer endpoints. |
| 21 | `./world-eglink-36695d33.sqlite` | 24,858,624 | `86714c7971699f729e9b8528fc17bcf10ab2c9de1748b8c49f488e016acdaf87` | 13 | `npcs`=701, `quests`=5,378, `trainers`=15 | EG Link world export; **validated direct teaching source** (`trainers`: 15 NPCs / 867 entries). |
| 22 | `./world-polestar-2026.12.1.sqlite` | 39,198,720 | `8543e89a9130b8b2356f2719be3cf7f7b48d481957d01474529d97890f96cb48` | 16 | `item_source`=38,105, `npc`=15,310 | Polestar world export; NPC identity/placement and item sources only. |
| 23 | `./world-questie-5a68449a377a-v2.sqlite` | 10,448,896 | `83b2e2972a6b231718542bae6362798f1c469d9825b068b60a2b2eabfc2a52ed` | 10 | `items`=14,889, `npcs`=10,119, `quest_relations`=6,451, `quests`=4,244 | Questie world export; NPC identity/placement, quests, items. |
| 24 | `./world-questie-5a68449a377a.sqlite` | 8,859,648 | `d5bdf23defdf64dfed5bd6ef036c125b6ea42768c9eafed99237f0223eac8696` | 7 | `items`=14,889, `npcs`=10,119, `quest_relations`=4,803, `quests`=4,244 | Questie world export (v1); same NPC/quest counts, smaller relation table. |
| 25 | `./wowf-1.60.1.71542.sqlite` | 156,950,528 | `102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42` | 1,165 | `Creature`=190, `SkillLine`=154, `SkillLineAbility`=7,854, `Spell`=33,188, `SpellName`=33,191 | 71542 client DB export (base, no hotfix replay); `SkillLineAbility` is class-skill mapping, not NPC. |
| 26 | `./wowf-1.60.1.71619.sqlite` | 155,160,576 | `88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad` | 1,165 | `Creature`=190, `SkillLine`=154, `SkillLineAbility`=7,861, `Spell`=33,197, `SpellName`=33,200 | 71619 client DB export (live build pin); `SkillLineAbility` is class-skill mapping, not NPC. |

**Totals:** 26 files → 25 readable SQLite databases + 1 zero-byte placeholder. Duplicate SHA-256 groups: rows 1/2 (identical), 13/14 (identical), 17/19 (identical), 18/26 (identical). These duplicates add no evidence; they are pinned so a later re-run can detect drift.

---

## 5. Candidate table — every candidate source and disposition

Rows are source/table level. "NPC→spell truth" is the disposition question: does this candidate actually assert that a specific NPC teaches a specific spell?

| # | Candidate (file @ table) | Rows | What it actually maps | NPC→spell truth? | Disposition |
|---|---|---|---|---|---|
| 1 | PG `statements` @ `trainer_service/trainers` (`world:eglink`) | 703 statements / 867 entries / 15 npc / 703 spells | NPC id → spell id with rank text, level, skill rank, cost | **YES — direct, the only held direct source** | **IN USE** as the trainer source. Scope is 15 NPCs / 703 spells; any UI/Ask copy must disclose "recorded" scope and not claim a complete roster. |
| 2 | `world-eglink-36695d33.sqlite` @ `trainers` | 15 rows / 867 entries / 703 spells | Same eglink export materialized (per-NPC `services_json`) | YES, but duplicate of row 1 | **Not independent.** 867 (npc,spell) pairs identical to PG; use one source (PG) and cite the file as its origin. |
| 3 | `oracle-v1.3-2026-12-23.sqlite` / `oracle-v1.4-2026-12-23.sqlite` @ `oracle_trainer_services` | 867 rows / 15 npc / 703 spells | Derived snapshot of the same eglink services | YES, but duplicate of row 1 | **Not independent.** 867 pairs identical to PG and to row 2; zero-only differences. Do not count as a second source. |
| 4 | same @ `oracle_trainers` | 423 rows (15 `eg_present=1`, 408 `=0`) | NPC roster with names/player sources; `eg_present` flags eglink linkage; `services_count` is a count, not a spell list | NO (roster) | **Roster/index only.** The 15 `eg_present=1` ids equal the eglink trainer ids; the 423 id set is disjoint from PG's 423 eglink name entities. |
| 5 | same @ `oracle_trainer_annotations` | 2,207 rows, 8 kinds | `class_spell` 1,202; `recipe_trainer_set` 439; `trainer_fee` 439; `trainer_set` 51; `trainer_rank` 31; `trainer_level` 22; `trainer_ability` 17; `rank_quest` 6 | Mostly NO; `trainer_ability` is prerequisite-only | **Annotation ledger, not teaching.** Only the 17 `trainer_ability` rows touch NPC→spell ids, and they are prerequisites (see row 7). |
| 6 | `annot-cjber-2026-12-22.sqlite` @ `trainer_abilities` | 17 rows / 17 distinct npc / 7 distinct `required_spell_id` | NPC → required spell id for skill-up (prerequisite), not a taught spell | **NO — prerequisites** | **DO NOT import as taught spells.** 0 rows for 116/133/168; 0 of the 15 eglink trainer ids appear here. |
| 7 | same @ `class_trainers` | 222 rows / 222 distinct npc | NPC → class/trainer index (`trainer_index`); no spell column | NO (index only) | **Roster/index.** 7 of the 15 eglink trainer ids appear; it cannot supply spell lists. |
| 8 | same @ `trainer_sets` | 51 sets / 216 distinct npc | Trainer set → npc ids; no spell ids | NO (set membership) | **Set membership only.** 21 of 222 `class_trainers` ids and 17 of 17 `trainer_abilities` ids appear in the 216. |
| 9 | same @ `recipe_trainer_sets` / `trainer_fees` | 439 each | spell/set and spell/fee; no npc column | NO (spell-side metadata) | **Spell metadata only.** Cannot name a trainer. |
| 10 | same @ `trainer_levels` / `trainer_ranks` / `rank_quests` | 22 / 31 / 6 | spell/skill level, rank cap, rank quest; no npc | NO (skill metadata) | **Skill metadata only.** |
| 11 | same @ `class_spells` | 1,202 rows / 1,202 distinct spell | class → spell; no npc column | NO (class-skill) | **Class-skill mapping only.** |
| 12 | `annot-foreverdb-c739c0ab.sqlite` @ `trainer` | 506 rows / 1,811 distinct `s` keys | NPC annotation with `s` map keys; `t` is trainer type | **NO direct Forever mapping** | **DO NOT import `s` as spell ids.** 1,811 keys: 181 overlap Forever `SpellName`, 1,806 overlap held Classic Era `SpellName` → they are Classic Era IDs. |
| 13 | same @ `tspell` / `repnpc` / `repitem` / `repquest` | 1,882 / 43 / 43 / 72 | ForeverDB ledger rows; no NPC→spell mapping | NO | **Ledger only.** |
| 14 | 1,165-table client exports (`wowf-1.60.1.71542`, `wowf-1.60.1.71619`, `repin-71542/base/*`, `repin-71619/base/*`, `repin-71619/firstparty-union/*`, `agent-verify-*`) @ `SkillLineAbility` | 7,861 (71619 hotfix/union exports) / 7,854 (71542 exports and the 71619 CDN base export) / 6,143 (Classic Era) | Spell → skill line / class mask / rank; no npc column | **NO — class-skill mapping** | **Not teaching.** 71619 hotfix/union: 7,391 distinct spells; 2,803 rows with `ClassMask<>0` across 2,790 spells; spell 116 = `SkillLine` 6, `ClassMask` 128, `MinSkillLineRank` 1; 46 spells have >1 skill line. |
| 15 | same exports @ `Spell` / `SpellName` | 33,197 / 33,200 (71619); 33,188 / 33,191 (71542); 31,249 / 31,249 (Classic Era) | Spell identity and display names | NO (identity only) | **Name/ID resolution only.** No NPC column. |
| 16 | same exports @ `Creature` | 190 (71542/71619/repin) / 1 (Classic Era) | Creature identity/display | NO | **Identity only.** |
| 17 | `world-polestar-2026.12.1.sqlite` @ `npc` | 15,310 | NPC identity, level/faction/rank, placement | NO | **Roster/identity only.** |
| 18 | `world-polestar…` @ `item_source`; `world-questie-*` @ `items`/`quest_relations`/`quests` | 38,105; 14,889 / 6,451 or 4,803 / 4,244 | Item sources, quest relations, quests | NO | **Other domain data; no NPC→spell.** |
| 19 | `world-questie-5a68449a377a*.sqlite` @ `npcs` | 10,119 each | NPC identity/zone/spawns/level | NO | **Roster/identity only.** |
| 20 | `oracle-v1-2026-12-22/23.sqlite` @ `npcs` | 15,829 | NPC identity/spawns/rare status | NO | **Roster/identity only.** |
| 21 | `world-eglink-36695d33.sqlite` @ `npcs` | 701 | NPC occurrences by `kind` (`approached` 327, `npcs` 310, `objects` 49, `hidden` 15) | NO | **NPC occurrence roster.** All 15 trainer ids are present here. |
| 22 | `world-blizzardapi-static-1.60.1_70399-forever-us.sqlite` @ `entities`/`api_responses` | 1,032 each | Blizzard static API responses: `talent` 653, `achievement` 177, `item-set` 164, `talent-tree` 37, `playable-class` 1 | NO | **API response archive; 0 spell/trainer endpoints.** |
| 23 | `diff-forever-1601-71619-vs-era-1159.sqlite` / `diff-forever-1601-vs-era-1159.sqlite` (5 tables each) | `diff_entity` 77,620 / 77,607; `diff_field_status` 38; `diff_kind_summary` 20; `diff_meta` 37; `diff_table` 1,176 | Build-vs-era diff summaries | NO | **Derived comparison artifacts.** |
| 24 | Zero-byte `./repin-71542/wowf-1.60.1.71542.sqlite` | 0 | — | — | **Unusable placeholder; excluded.** |

**Census conclusion from the table:** exactly one candidate asserts direct NPC→spell teaching — PG `trainer_service/trainers/world:eglink` (rows 1–3 are the same 867 pairs). Every other candidate is a roster, class-skill mapping, prerequisite ledger, set/fee metadata, API archive, diff artifact, or duplicate.

---

## 6. Cross-source integrity and the `s`-key finding

### 6.1 The 867 pairs are one source in three places

Set equality over `(npc_id, spell_id)` strings:

| Source | Pairs | Only in PG | Only here | Equal to PG? |
|---|---|---|---|---|
| PG `trainer_service` (jsonb entries) | 867 | — | — | baseline |
| `world-eglink…sqlite @ trainers.services_json` | 867 | 0 | 0 | **yes** |
| `oracle-v1.4…sqlite @ oracle_trainer_services` | 867 | 0 | 0 | **yes** |

So the sqlite `trainers` table and `oracle_trainer_services` are derived snapshots of the same export. They cannot be summed or counted as additional coverage.

### 6.2 `annot-foreverdb.trainer` `s` keys are Classic Era IDs

- 506 `trainer` rows; 1,811 distinct `s` keys (all numeric).
- Overlap with held 71619 `SpellName` IDs: **181**.
- Overlap with held Classic Era `SpellName` IDs: **1,806**.
- Reading: `s` is a Classic Era spell-id map. Mapping those keys onto Forever spell IDs would fabricate links; the 181 overlap is insufficient and not a valid Foreign-Key proof.

### 6.3 CJBERR coverage vs the 15 eglink trainers

- `class_trainers`: 222 distinct npc ids; `trainer_sets`: 216 distinct npc ids; `trainer_abilities`: 17 distinct npc ids.
- Eglink trainers (15) ∩ `class_trainers`: **7**; ∩ `trainer_abilities`: **0**.
- So the CJBERR annotation layer has a broader 222-NPC roster and 51 trainer sets, but no taught-spell lists and **no prerequisite row for any of the 15 eglink trainers** — it cannot fill Frostbolt's missing trainers.

### 6.4 `SkillLineAbility` is not an NPC table

- 71619 hotfix/union exports: 7,861 rows, 7,391 distinct spells; 2,803 rows with `ClassMask<>0` across 2,790 distinct spells; 46 spells map to >1 skill line. The 71619 CDN base export has 7,854 rows; 71542 exports have 7,854; the Classic Era export has 6,143.
- Spell 116 (the card's subject) appears once: `ID=69, SkillLine=6, ClassMask=128, MinSkillLineRank=1` — Mage/Frost class skill, not a trainer assignment.
- The table has no npc column; using it as "who teaches" would be a category error.

---

## 7. Why the gaps existed — and what is closable from holdings

**Why they existed.** The only held direct teaching record is the eglink `trainers.json` slice: 15 NPCs, 703 spells, 867 service entries (build 1.60.1.71542). It is a partial slice, not a full trainer roster. The 423-name `world:eglink` NPC layer and the 423-row oracle trainer roster are different populations; neither adds taught-spell pairs for the 15. The CJBERR layer covers 222 NPCs/51 sets but only 17 prerequisite rows (none for the 15). The ForeverDB `s` map is Classic Era IDs. Client DBs have `SkillLineAbility` (class skill) and no `TrainerSpells` table. Therefore a spell with 0 or 2 recorded services is a **source-coverage** fact, not evidence that no trainer exists in the world.

**What is closable from current holdings (without fabrication):**

1. Scope disclosure computed at runtime from `trainer_service` counts (distinct NPCs / distinct spells), never hardcoded `15`/`703`.
2. One shared trainer-source query so forward (`who teaches spell`) and reverse (`what does trainer NPC teach`) cannot disagree; keep `status`/`intent`/`reason` enum values unchanged.
3. Honest `not_found`/headline distinction: a resolved spell with zero recorded trainers must not print "No such spell"; genuine unknown spells keep that text.
4. Reverse/API parity checks on the same 867-pair source.

**What is not closable from holdings:** any new NPC→spell pair beyond the 867. Missing Frostbolt trainers cannot be restored by importing `s`, `SkillLineAbility`, `class_trainers`, or `trainer_abilities`; those would be fabricated or prerequisite-as-taught errors. A new held source (or an approved import with its own provenance) would be required.

---

## 8. Reproduction commands (all read-only)

```bash
# PG census (read-only transaction enforced by the DSN option)
export NOTTHOTT_DSN="dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'"
psql "$NOTTHOTT_DSN" -c "select count(*), count(distinct kind), count(distinct property), count(distinct layer) from statements;"
psql "$NOTTHOTT_DSN" -c "select kind, property, layer, count(*) from statements
  where value_json::text like '%\"npc_id\"%' and value_json::text like '%\"spell_id\"%'
  group by 1,2,3;"
psql "$NOTTHOTT_DSN" -c "select count(*), count(distinct entity_id), count(distinct value_json::text)
  from statements where kind='trainer_service';"
psql "$NOTTHOTT_DSN" -c "select count(*), count(distinct e->>'npc_id'), count(distinct e->>'spell_id')
  from statements st, jsonb_array_elements(st.value_json) e where st.kind='trainer_service';"
psql "$NOTTHOTT_DSN" -c "select count(*) from statements
  where kind='npc' and property='name' and layer='world:eglink';"
```

```python
# SQLite census: list tables and counts, read-only
import sqlite3, os
con = sqlite3.connect('file:/home/ian/notthott-data/world-eglink-36695d33.sqlite?mode=ro', uri=True)
print(con.execute("select count(*) from trainers").fetchone()[0])
print(con.execute("select count(*) from npcs").fetchone()[0])
# per-file SHA-256 and table count
import hashlib
for root, _, fs in os.walk('/home/ian/notthott-data'):
    for f in fs:
        if f.endswith(('.sqlite', '.sqlite3', '.db')):
            p = os.path.join(root, f)
            h = hashlib.sha256(open(p, 'rb').read()).hexdigest()
            print(p, os.path.getsize(p), h)
```

The doc's numbers were produced by these queries plus the per-file table enumeration in §4; no row payloads were copied.

---

## 9. Limitations / non-claims

- Point-in-time snapshot (2026-12-27T20:04–20:10Z). File hashes are pins for this run; later re-runs must re-hash.
- The 26-file enumeration includes verification/union/base duplicates; they are listed with dispositions so they are not double-counted. The zero-byte file is excluded from all counts.
- No Ask/API probes were run in this pass, so the §2 baseline is "as reported", not current. Exact resolver expectations (§2) are forthcoming and unasserted.
- No product, CSV, OpenAPI, schema, or DB writes; no commit; the worktree is clean at `04beb30e56c5bdb1de8b776eb5312ac8faa0f63b27c2a6db12438dff969cd31e`.
- Section 2 is the prior baseline, not the exact-rank oracle measured in §10.

## 10. Implementation and verification

The held-source census above predates the code changes. Direct queries on live
`:8123` and the fetched base locate the rank defect more precisely: the trainer
handler already calls the shared rank resolver indirectly, but `nameFragment`
can discard the leading words before ` of ` before that lookup. Frostbolt rank
1 and rank 2 already resolve to distinct IDs. A named-rank query whose full
name is changed by that generic normalization can miss a known spell.

Build pin for these probes: `wowf` `1.60.1.71619`, `enUS`, `_forever_`,
interface `16001`. The client SQLite input is §4 row 26; the older held
`world:eglink` service layer retains its `1.60.1.71542` target label (§3.5).
After rebasing, the exact pre-fix baseline was rerun from a clean archive of
`44b15e0fdccb576826b0563fe706f0558ceef6f11b60c3dd5a9c2d25b612fa3b` on port
19412. The rebased candidate used port 19411. Both used the same read-only SQL
oracle. Live GETs on :8123 reproduced the same baseline counts.

| Probe | Baseline answered / not found / ambiguous | Candidate answered / not found / ambiguous | Baseline → candidate mismatches |
|---|---:|---:|---:|
| 80 explicit IDs (40 with services, 40 without) | 40 / 40 / 0 | 40 / 40 / 0 | 0 → 0 (Ask / SQL / spell API) |
| 66 distinct plain names | 17 / 25 / 24 | 17 / 25 / 24 | 15 → 15 strict resolution deviations; no wrong trainer answers |
| Same 66 names with `rank 1` | 3 / 58 / 5 | 5 / 56 / 5 | 3 → 0 exact-rank deviations; no fabricated trainer answers |

Six of the 66 rank queries had exactly one SQL Rank 1 record. The three
baseline misses included names with `of`. Plain-name deviations include
intentional ambiguity from superseded names and existing name normalization;
this change leaves plain-name behavior intact. The fake-store rank test was
red at ranks 1/2/3 before the fix and green afterward (rank 3 is ambiguous
when two exact rows exist; an absent rank remains not found).

`PORT=19411 bash scripts/verify_trainer_disease_sweep.sh` exited 0:
`SUMMARY pass_count=346 fail_count=0`, 15/15 reverse checks, 10/10 trainer
detail pages, and `total=361 pass=361 fail=0` with no live Ask eval skips.
The three additional eval rows are inherited from the rebased main; the
candidate does not change any frozen CSV or eval code.
The verifier checked the SQL trainer provenance and NPC link targets. With
JS off, Ask rows and scope and the trainer detail rows rendered at 1440×900
and 390×844; computed trainer-cell and link font sizes were at least 12px.
Impeccable had 0 findings for both the answered and known-miss Ask pages at
both sizes. All 13 deployed Method M budget fixtures passed unchanged; the
answered and known-miss routes have no fixture. Their full-page reading counts
were 170 and 173 respectively (baseline 151 and 146); no threshold was invented.
The targeted hermetic Go tests, `go build ./...`, `go vet ./...`,
`go test -count=1 ./...`, and all nine doc-lint tests also exited 0.

Known spells with zero held services still have `not_found` / `trainers.taught_by`
/ `trainer_not_found`. The response now gives the known spell ID and measured
scope instead of “No such spell,” which remains for `spell_not_found` only.
No existing Go test literals, frozen CSVs, or OpenAPI definitions were changed.

`engine.go:trainerTaughtByAnswer` now tries exact ranked names before generic
name cleanup, with explicit spell-ID and non-rank behavior unchanged. Forward,
reverse and scope readers share the same trainer service SQL source; the spell
API and trainer detail page already matched that source and were not edited.
