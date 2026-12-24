# HELD-DATA-FEASIBILITY-2026-12-23 — held-data + client-table feasibility map for every FEATURES wait-for-data row

**Status:** research report (docs only — this file is the only file written; no code, no oracle rules, no page, no card, no FEATURES/PLAN/ORACLE edit, no push).
**Date:** 2026-12-23 · **Task:** `t_c4a1688d` (owner-approved 2026-12-23) · **Author:** fry (discovery scout)
**Base:** `origin/main` `a9d32c7` (branch `docs/held-data-feasibility-t_c4a1688d`; FEATURES.md unchanged from `d0b7d66`).
**Live state checked 2026-12-23** (`https://notthott.weedlun.me` + running process args): build `1.60.1.71619` (key `2544a6cb…`), oracle **rules 1.3** served (`oracle-v1.3-2026-12-23.sqlite`), `/vendors` 200, `/trainers` 200, `/pets` `/travel` `/mounts` `/events` 404, `/api/v1/zones/44` has no level field.
**Method:** read-only `sqlite3` (`mode=ro` URI) on every store in `/home/ian/notthott-data/*.sqlite`, read-only parse of the pinned `forever.json.gz` artifact for its excluded tables, and read of the pinned SPF clone + repo docs. Every count below was re-measured this session unless explicitly marked *cited*. No world-layer text values are quoted — IDs, table/column names, counts, hashes and pins only.
**Client-capability rule (PLAN.md §19):** statements here about the client are **export-scope observations** on the pinned 1.60.1.71619 SQLite export (`1,161` DB2 tables, not an install-wide CASC/DBDefs check). Where a prior ledger row exists it is cited (`CLIENT-COVERAGE.md`, `CLIENT-DISCOVERY-2.md`); no "the client cannot" claim is made beyond that scope.

---

## 0. Answer in one paragraph

**Of 19 canonical wait-for-data rows** (21 `wait-for-data` verdict occurrences in `FEATURES.md` §2/§4/§5; vendors/trainers already flipped to Delivered at `origin/main` leaves 18 open topics): **7 are closable from held data, 6 need one spike, 5 are genuinely missing** — plus **1 topic (vendors/trainers) already delivered**, with a much deeper held layer still unused. The big pattern the card predicted is real and wider than expected: the pinned `annot:foreverdb-addon` store and its source artifact already hold travel times (`ftime` 927 / `ftimeEst` 254 / `tcost` 313), trainer/profession tables (`trainer` 506 / `tspell` 1,882 / `recipe` 2,255 / `skt` 2,505 / `sla` 6,265), vendor depth (`vp` 615 NPCs / 9,207 price entries / 1,754 items; `vlim` 296 / 1,038; `vend` 3,826 items / 18,651 links), Legacy (`legacy` 6 keys → 44 zones / 609 anchors / 130 rewards / 308 instance areas), and more — and `oracle-v1.4` already synthesises **826 zone level ranges** that live does not yet serve. Client-side, `Mount` 144, `CharTitles` 41, `Holidays` 23 (with dates/durations), `ChrRaces` 58, Item class 0 (2,484 rows), `SkillLine` 154 / `SkillLineAbility` 7,861, `TaxiNodes` 101 / `TaxiPath` 328 / `TaxiPathNode` 10,965, and a real talent tree structure (`Talent` 432 × `TalentTab` 27) are all in the pinned 71619 export. What is genuinely missing: an honest BiS/stat-weight metric, underground/cave map floors (export has **zero** layer>0 map tiles), and editorial-only surfaces (camping, lore, macros).

**Counts:**

| Verdict | Canonical rows | Rows |
| --- | ---: | --- |
| **closable-from-held** | **7** | Mounts · Titles · Consumables · Races · Travel (flight network+times) · Zone level ranges · Professions/skills |
| **needs-one-spike** | **6** | Pets · Events · Legacy · Class/talent calculator · Buffs & nerfs · Item stats/advanced filters |
| **genuinely-missing** | **5** | Camping · Lore · Macros · Gear planner/stat weights · Underground/cave maps |
| **already delivered (stale §2 lines)** | **1** | Vendors / trainers (+ spirit healers sub-item) |

---

## 1. Held-store inventory (`/home/ian/notthott-data/`, read-only)

The card's "8 held stores (`held_drops`, `held_vendors`, …)" maps to **8 current layer stores**: the 7 importer-backed layer SQLites + the pinned client export. (`held_drops` is a code module reading `oracle_item_sources`; `held_vendors` / `held_trainers` / `held_zone_levels` are not module names — those surfaces read `oracle_vendors`+`oracle_vendor_stock`, `oracle_trainers`+`oracle_trainer_services`+`oracle_trainer_annotations`, and `oracle_zone_levels` in the oracle store.)

### 1.1 The 8 current layer stores

| # | Store (file) | Layer | Pin (build / commit / key / locale / retrieved) | Tables · rows | Domain covered | Consumed by oracle v1.4 / live? |
| ---: | --- | --- | --- | --- | --- | --- |
| 1 | `wowf-1.60.1.71619.sqlite` | client tier 0 | build `1.60.1.71619`, build_key `2544a6cbf19971cf97258bcc87b3285c`, enUS, `dbcache_status=applied`, dbcache sha `0f6e676b…`, defs wowdbdefs `3a7954cf…`, exported `2026-12-23T16:05:06Z`, source `cdn` | **1,165 tables** (1,161 DB2 + `_meta`/`_tables`/`_columns`/`_hotfixes`), 623 non-empty, 2,126,634 rows | items, spells, areas/maps, taxi network, creature/family, holidays, talents, skills, item effects/stats, maps | served directly (`--db`); oracle v1.4 was built on 71542 (gap noted) |
| 2 | `world-questie-5a68449a377a-v2.sqlite` | `world:questie` | commit `5a68449a377a079b5266ded5ce8bcc132586de17`, target build `1.60.1.69893`, retrieved `2026-12-22T19:22:47Z` | 10 tables (9 non-empty), 45,795 rows | quests 4,244 / npcs 10,119 (7,958 spawn JSON) / objects 6,645 / items 14,889 / quest_relations 6,451 / quest_rewards 2,978 | yes (`--world-db`, oracle input) |
| 3 | `world-polestar-2026.12.1.sqlite` | `world:polestar` | release `data-v2026.12.1`, commit `ca47a794…`, target `1.60.1.71346`, retrieved `2026-12-22T19:07:35Z` | 16 tables (15 non-empty), 230,821 rows | quests 6,065, typed objectives 6,114, steps 2,345, prereqs 4,684, npcs 15,310 (`rank` 4=319, 2=187), objects 10,917, spawns 99,745, item_source 38,105 | yes (oracle input; no live flag) |
| 4 | `world-eglink-36695d33.sqlite` | `world:eglink` | source_version `36695d33`, commit `36695d3301cdd49d4787ae2cca20547ae95e7a7e`, target `1.60.1.71542`, retrieved `2026-12-22T19:08:52Z`, CC BY 4.0 | 13 tables, 26,711 rows | quests 5,378, quest_scan 6,557, **creature_details 6,398 (family on 506 beasts, 23 families)**, object_details 6,212, npcs 701, **flights 483 rows (source index reports 518) / flight_masters 35**, trainers 15, vendors 68, loot_sources 545 | yes (live `--eglink-db`, oracle input) |
| 5 | `annot-cjber-2026-12-22.sqlite` | `annot:cjber` | skillup commit `feecf5ed…`, tweaks commit `109698d4…`, source_build `1.60.1.71542`, retrieved `2026-12-22T00:00:00Z` | 15 tables, 5,132 rows | class_trainers 222, class_spells 1,202, trainer_fees 439, trainer_sets 51, trainer_ranks 31, trainer_levels 22, trainer_abilities 17, recipe_trainer_sets 439, **zone_levels 42**, dungeon_entrances 25/pins 42, thresholds 2,524 | yes (`--annot-db`, oracle input) |
| 6 | `annot-foreverdb-c739c0ab.sqlite` | `annot:foreverdb-addon` | commit `c739c0abd6a98f0e31c386e0c980b3390ca6abd8`, tag `v2026.12.22.302`, data_hash `0c26da723291724e`, meta build `2026-12-22`, target `1.60.1.71542`, artifact sha256 `939f51a1…`, retrieved `2026-12-22T19:46:03Z` | 35 tables, 82,588 rows (34 imported data tables + `import_meta`) | **the held depth layer**: `drop` 11,334/`seen` 3,921/`seenr` 1,885, `iprice` 17,618, **`vp` 615 / `vlim` 296**, `trainer` 506 / `tspell` 1,882 / `prank` 21 / `ptrn` 238, **`recipe` 2,255 / `skt` 2,505 / `sla` 6,265 / `smake` 3,553 / `rmade` 2,242 / `gnode` 152**, **`ftime` 927 / `ftimeEst` 254 / `tcost` 313**, **`legacy` 6 / `lcrit` 6 / `explore` 44**, `qrep` 3,670, `nrep` 1,415, `krep` 626, `qtext` 6,089 (annotation-only), `idis` 12,112 / `dloot` 37 / `drule` 54, `rprice` 1,517, rep* tables | **imported but NOT consumed** (not an oracle v1.4 input; no server flag; no per-field source) |
| 7 | `rare-annotation-c739c0ab.sqlite` | `community:foreverdb` | source commit `c739c0ab…`, target `1.60.1.71619`, retrieved `2026-12-23T15:33:02Z`; manifest `artifact_build` 1.60.1.71542 | 3 tables, 16,258 rows | `rare_npc` 414, `npc_rare_status` 15,829 (listed 414 / not_listed 15,415) | yes — `npcs.rare_status` in oracle (`rare_source community:foreverdb`); zone-map `rares` layer live |
| 8 | `world-blizzardapi-static-1.60.1_70399-forever-us.sqlite` | `world:blizzardapi` | namespace `static-forever-us` → `static-1.60.1_70399-forever-us`, build **`1.60.1_70399`**, retrieved `2026-12-22T21:13:46Z`, 38 calls / 995 cache hits | 3 tables, 2,074 rows (1,032 entity bodies) | indexes+details: achievement 177, item-set 164, talent 653 (652 details w/ rank descriptions + spell name/id), talent-tree 37 (36 details w/ `talent_nodes`), playable-class 1 | **not wired** (`oracle_meta`: api present, serves no field in rules v1) |

### 1.2 Oracle v1.4 (synthesis store, rules 1.4)

`oracle-v1.4-2026-12-23.sqlite` — 13 tables, **119,219 rows**, `rules_version=1.4`, `generated_at=2026-12-23T00:00:00+00:00`, built from 6 inputs listed in `oracle_meta.inputs_json`: client **71542** (sha `102cabc0…`), world:questie v2 (`5a68449a…`), world:polestar 2026.12.1 (`ca47a794…`), world:eglink `36695d33`, annot:cjber (`annot-cjber-2026-12-22.sqlite`), world:blizzardapi static 70399 — **not** annot:foreverdb-addon.

| Table | Rows (v1.4) | Notes |
| --- | ---: | --- |
| `oracle_item_sources` | 39,177 | Polestar 38,105 + EG loot 545 + … (measured in HELD-DATA-PARITY-BRIEF: 39177) |
| `oracle_vendors` | 68 | EG Link sparse sample |
| `oracle_vendor_stock` | 1,062 | EG Link |
| `oracle_trainers` | 423 | EG 15 + cjber union 417 (overlap handled) |
| `oracle_trainer_services` | 867 | EG |
| `oracle_trainer_annotations` | 2,207 | cjber derived |
| **`oracle_zone_levels`** | **826** | **new in 1.4** (1.3 had 42): `tier` anchor 42 / tier1 73 / tier2 711; derivation `derived_client_exploration` 706, `derived_quest_aggregation` 66, `wiki_fact` 40, `derived_npc_aggregation` 12, `extracted_client` 2; `oracle_meta`: 595 not derivable, 131/131 world-content areas covered |
| `oracle_conflicts` | 5,560 | 1.3: 5,381 (+179 zone-level conflicts) |
| `items` / `npcs` / `objects` / `quests` | 32,104 / 15,829 / 14,716 / 6,362 | synthesis rows |

**What live serves:** `oracle-v1.3-2026-12-23.sqlite` (rules 1.3; `oracle_zone_levels` 42 rows; conflicts 5,381). **Oracle v1.4 is built on disk but not served** — verified from the running process args and `/api/v1/manifest` (`oracle.rules_version = "1.3"`).

### 1.3 Other private SQLite (pins, diffs, superseded)

| File | What / pin | Tables · rows |
| --- | --- | --- |
| `wowf-1.60.1.71542.sqlite` | previous client pin: build `1.60.1.71542`, key `8974db19…`, exported `2026-12-22T01:34:11Z`, `source=local` | 1,165 · 2,180,218 |
| `classicera-1.15.9.71313.sqlite` | Classic Era export: product `wow_classic_era`, build `1.15.9.71313`, key `e9ece7b8…`, enUS, exported `2026-12-22T19:19:18Z` (967 ok) | 971 · 900,052 |
| `diff-forever-1601-71619-vs-era-1159.sqlite` | live Diff store (71542→71619 vs Era 71313); kinds item/npc/object/quest/spell | 5 · 78,891 |
| `diff-forever-1601-vs-era-1159.sqlite` | previous diff (71542-era) | 5 · 78,878 |
| `oracle-v1-2026-12-22.sqlite` / `oracle-v1-2026-12-23.sqlite` | rules v1 (6 tables) | 6 · 74,009 / 74,014 |
| `oracle-v1.3-2026-12-23.sqlite` | rules 1.3, **live-served** | 13 · 118,256 |
| `oracle-v1.4-2026-12-23.sqlite` | rules 1.4, **not served** | 13 · 119,219 |
| `world-questie-5a68449a377a.sqlite` | questie v1 (no corrections; superseded by v2) | 7 · 40,704 |
| `repin-71542/base/…`, `repin-71619/…`, `agent-verify-71619…/` | base/hotfix/first-party-union pin artifacts (see `docs/evidence/BUILD-REPIN-71542-TO-71619.md`) | — |

### 1.4 Held external sources (pinned, outside `*.sqlite`)

1. **`/home/ian/notthott-external/forever.json.gz`** — 25,634,393 B, sha256 `939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee`, tag `v2026.12.22.302` / commit `c739c0ab…`, data_hash `0c26da723291724e`, target build `1.60.1.71542`. **160 data tables**; the importer stored **34**. The **126 excluded tables** are still held in this pinned file (same sha as verified at import). Relevant excluded tables measured from the artifact (counts only):

   | Excluded table | Rows / shape | What it is (README, read-only) |
   | --- | ---: | --- |
   | `vend` | 3,826 items → vendor-id lists (**18,651 links**) | per item: vendor ids (capped 30 vendors/item; includes VMaNGOS/cMaNGOS + recordings) |
   | `vendx` | 28 | player-observed vendor counts |
   | `fvend` | 350 (`f` 98 / `d` 74 / `fd` 178) | every food/drink vendor |
   | `avend` | 136 | vendor list (unmeasured meaning in this report) |
   | `nsvc` | 3,457 NPCs (`v` 1,068, `r` 338, `q` 2,525, `t` 580, `i` 52, `f` 67, `b` 32, `s` 46, `a` 34) | NPC service letters from server npcflag |
   | `nevent` / `gevent` | 342 NPCs / 99 events (string descriptions) | creatures spawning only during a game event; event descriptions |
   | `hol` | 23 | client holiday rows (duplicate of client `Holidays`, not imported) |
   | `petstats` | 26 creatures × up to 60 levels | hunter-pet / warlock-demon stats by level (MaNGOS pet_levelstats) |
   | `rarenpc` | 414 (r 4→285, r 2→129; lv 414, i 398, z 365) | rares (duplicate of `rare-annotation` 414) |
   | `spf` | 34 keys | SPF travel payload: `TaxiNodes` 67, `TaxiPaths` 288, `Docks` 57, `Routes` 29, `Portals` 7, `Teleports` 13, `Entrances` 27, `TownAreas` 60, `Mailboxes` 59, `ClassTrainers` 286, `ProfessionTrainers` 294, `WeaponMasters` 8, `Food` 294, `Drink` 95, `Battlemasters` 24, `Hops` 2, `Walks` 3 … |
   | `taxi` / `fcost` / `fpath` | 101 / 19 / 1 | client taxi duplicate / flight costs / 1 path blob |
   | `talent` / `ttab` | 432 / 27 | client talent-tree extracts (rank lists, prereqs, tab class mask) |
   | `ach` / `crit` / `ctree` | 493 / 3,413 / 6,799 | client achievement extracts (duplicates of client export) |
   | `bpet` / `bpitem` | 122 / 111 | battle-pet species & teaching items (client duplicate + item map) |
   | `dstat` | 29 | dungeon run statistics (median clears/loot; not a wait-for-data row) |
   | `train` | 3 classes | class ability lists |
   | `nspell` | 3,861 NPCs | creature spell lists (server-derived) |

2. **Shortest Path Forever clone** `/home/ian/notthott-external/shortest-path-forever` @ `434a4508503ae8d49587453a237e3ba6a469925c` (2026-12-22), `Data/` 18 Lua files, 7.0 MB: `Taxi.lua` (67 nodes / 288 directed paths, 266/288 measured per *cited* `docs/evidence/QUEST-GUIDANCE-SOURCES.md`), `Routes.lua` (13: 8 boat, 5 zeppelin, period/stops/frames), `Transports.lua` (16: 14 lift, 2 tram, 32 docks), `Teleports.lua` 13, `Portals.lua` 27 entrances / 7 portals / 2 hops, `Services.lua`, `TownAreas.lua` 60, `Zones.lua` 47, walking/road tables. GPL-3.0-or-later derived data; **no sqlite import exists yet**.
3. **WoWDBDefs** `/home/ian/notthott-external/WoWDBDefs` (defs commit `3a7954cf…` per 71619 export; `8121761` per Era diff), **QuestieDB addon TOC** (69893-pinned, 18 MB, in the install), **DBCache** files (`DBCache-71619-firstparty-2026-12-23.bin`, `repin-71619/DBCache-71619.bin`).
4. **`THIRD_PARTY-NOTICES.md`** already carries `annot:foreverdb-addon` (lines 168+), SPF/Polestar/cjber/EG Link notices. Kovarel tables are excluded (`kovrep` 41 + Kovarel gap-fills) — do not import them.

### 1.5 Wiring / provenance state (measured)

- Live process args: `--db wowf-1.60.1.71619 --world-db world-questie-v2 --oracle oracle-v1.3-2026-12-23 --eglink-db world-eglink --annot-db annot-cjber --diff-db diff-forever-1601-71619-vs-era-1159`. **No flag or reader for `annot-foreverdb`, `world:blizzardapi`, SPF, or oracle v1.4.**
- Oracle v1.4 `inputs_json` lists 6 stores — **annotation-layer `annot-foreverdb-c739c0ab.sqlite` is not among them**. So every "held" fact in §1.1 row 6 is imported and pinned but has **zero serving path** today; a slice must either add it as an oracle input (rules bump + precedence rows) or read it in a page/API module with an explicit layer label.
- `annot:foreverdb-addon` provenance: **layer-level only** (`source`, `source_commit`, `data_hash`, `build`, `target_build`, `retrieved_at`; `src` bitmask exists in the artifact for `item`/`npc`/`obj`/`quest` only and is not imported). No per-field or per-row source. Display rule: label the layer + "source not recorded per field"; never render 0-value slots without mapping (`iprice` 0 = unknown; `drop` chance 0 = rate unknown).
- Build gap is content, not a bug: annot:foreverdb targets `1.60.1.71542`, EG Link/cjber `1.60.1.71542`, Polestar `1.60.1.71346`, blizzardapi `1.60.1_70399`, served client `1.60.1.71619`, oracle client input `1.60.1.71542`. Every surface shows the per-layer target build.

---

## 2. Client-table inventory (pinned 1.60.1.71619 export)

**Pin:** `wowf-1.60.1.71619.sqlite` · build `1.60.1.71619` · key `2544a6cbf19971cf97258bcc87b3285c` · enUS · `dbcache_status=applied` · dbcache sha `0f6e676b…` · defs wowdbdefs `3a7954cf…` · exported `2026-12-23T16:05:06Z` · **1,165 tables** (1,161 DB2; 623 non-empty; 2,126,634 rows). Columns are 71619; Era counts are from `classicera-1.15.9.71313.sqlite`.

### 2.1 Tables relevant to the open rows (measured)

| Row class | Table | Rows 71619 → 71542 → Era | Key columns / measured facts (sample IDs) |
| --- | --- | --- | --- |
| Travel | `TaxiNodes` | **101** → 101 → 87 | 101 named, 99 positioned, 4 continents; Flags: 1025×34, 1026×33, 1024×22, 1027×9, 1152×1, 0×2; sample IDs 1..10 |
| Travel | `TaxiPath` | **328** → 328 → 294 | 314 node-resolved rows → **313 distinct resolved `(from,to)` pairs** (315 distinct pairs if dangling rows included); 286 `Cost>0`; sample `(6,2,4,110)`, `(7,4,2,110)` |
| Travel | `TaxiPathNode` | **10,965** → 10,965 → 9,582 | 327 distinct `PathID`; all `PathID` and `ContinentID` resolve (ledger L135) |
| Travel | `Path` / `PathNode` | 13 / 99 → same 71542 → 10 / 48 | 13 Paths (Type 5×12, Type 2×1); 8 distinct PathIDs in PathNode (IDs 37975…67293); **not** nameable from client — no link to transports/routes |
| Travel | `TransportAnimation` | 1,016 → same → 641 | 49 distinct `TransportID`; **no names, routes, or times**; `TransportRotation` 0, `TransportPhysics` 0 |
| Pets | `Creature` | **190** → 190 → 1 | 190 named; `CreatureFamily` **0 on all 190**; `Classification` 0 on all; `CreatureType` 12×137, 7×24, 1×15, 0×8, 10×5, 8×1; 86 scoped NPC ids (CLIENT-COVERAGE L117/L156) |
| Pets | `CreatureDifficulty` | 190 → 190 → 1 | 170 MinLevel>0 / 169 MaxLevel>0; 86 scoped (L156) |
| Pets | `CreatureFamily` | **27** → 27 → 26 | 27 named; `PetFoodMask>0` 19; `PetTalentType>0` 1; `SkillLine_0` 27 / `SkillLine_1` 20 → 26 distinct SkillLines; 653 `SkillLineAbility` rows join `SkillLine_0` (sample family IDs 1..11) |
| Mounts | `Mount` | **144** → 144 → 0 | 144 named; `SourceSpellID` nonzero 144; resolves `SpellName` 139/144; `MountTypeID` 454×29, 456…; `MountXDisplay` 219; `MountType` 30; `MountCapability` 27 |
| Titles | `CharTitles` | **41** → 41 → 0 | 41 named in both name columns; Flags 0×13, 4×28 |
| Achievements | `Achievement` / `Achievement_Category` / `Criteria` / `CriteriaTree` | 493 / 56 / 3,413 / 6,799 → same → 34 / – / – / 360 | 493 titled, 394 described, 53 categories; no world/quest reference (L170) |
| Events | `Holidays` | **23** → 23 → 10 | 23 rows all with `Date_0` nonzero, 9 with `Date_1`, 21 with `Duration_0`; Region 0×22, 1×1; `HolidayNameID` resolves `HolidayNames` 18/23; `HolidayNames` 16; `HolidayDescriptions` 17 |
| Events | `TimeEventData` | **40** → 40 → 0 | 4 distinct `TimeEventID` (3081×11, 3213×5, 3256×12, 3275×12); `Timestamp` 1767225600…1796857200 (only 4 events); `HolidayXTimeEvent` **0 rows** |
| Talents | `Talent` | **432** → 432 → 432 | 432/432 have TabID/TierID/ColumnIndex; 27 tabs; TierID 0–6, Column 0–3; **all 432 have ≥1 rank spell**; ranks used: 0 (432, 416 resolve SpellName), 1 (347, 44 resolve), 2 (252, 26), 3 (164, 15), 4 (162, 17), ranks 5–8 empty; **1,357 distinct rank spell IDs, only 518 resolve `SpellName`**; 16 rank-0 ids absent from `Spell`/`SpellName`/`SpellEffect` (12165, 12300, 13733, 14911, …); `PrereqTalent_0>0` on 65 rows (39 with `PrereqRank_0>0`); `Description_lang` 0 non-empty; `ClassID` 1 distinct value 0; `SpellID` 1 distinct, 0 resolve |
| Talents | `TalentTab` | **27** → 27 → 27 | 27 named; `ClassMask` nonzero on all 27 (9 classes × 3 tabs); `Description_lang` 0 non-empty; OrderIndex 0–2 |
| Classes/races | `ChrClasses` / `ChrRaces` / `ChrRaceRacialAbility` / `CharBaseInfo` | 9 / 58 / 40 / 56 → same | 9 classes named; 58 races (58 named; 34 lore descriptions per L169); 40 racial abilities; 56 class×race pairs |
| Professions | `SkillLine` | **154** → 154 → 129 | 154 named, 56 described (L164) |
| Professions | `SkillLineAbility` | **7,861** → 7,854 → 6,143 | 130 distinct skills; 7,861/7,861 skill resolve; 6,740 rows resolve `SpellName`; TrivialHigh/Low nonzero 2,547 each; AcquireMethod nonzero 868; skill 164: 527 rows / 526 spells; top skills 165 (617), 164 (527), 197 (486), 2851 (352), 202 (295) |
| Professions | `SpellReagents` / `TradeSkillCategory` / `TradeSkillItem` / `Profession` | 3,337 / 216 / 3,260 / 12 → 71542 same → 2,305 / 0 / 2,227 / – | 9,697 reagent refs; 216 named categories across 28 SkillLines; `TradeSkillItem` has only ID+ItemLevel (no link); `Profession` 12 rows |
| Item stats/effects | `ItemSparse` | **25,305** → 25,300 → 24,442 | 104 columns; `StatModifier_bonusStat_0 = -1` on 16,729; `>0` on 8,574; `=0` 2; **8,577 rows with nonzero `StatPercentEditor_0`**, 8,714 with any slot; 69 distinct nonzero stat indices (top: 7×3,269, 5×1,314, 4×1,303, 3×1,068, 6×609, 45×241, 38×109, 41×101, 51×63…); **no `StatModifier_bonusAmount` column in the export** though WoWDBDefs defines it; item 19019: indices [3,7,51,55] values [2174,3478,3478,3913] |
| Item effects | `ItemEffect` / `ItemXItemEffect` | 12,727 / 12,714 → same | 9,050 distinct items carry effects; 12,512 effect rows resolve `SpellName`; 7,120 distinct spells resolve; uses `SpellID`, `TriggerType`, `Charges`, cooldowns |
| Consumables | `Item` / `ItemClass` / `ItemSubClass` | 32,080 / 17 / 100 → same | class 0 rows 2,484 (1,993 with `ItemSparse`); class-0 subclass split: 8→1,531, 5→341, 6→213, 1→111, 2→85, 4→68, 0→55, 14→40, 7→27, 3→9, 15→4; other big classes 4→15,209, 12→4,103, 2→3,874, 9→2,981, 15→2,313 |
| Underground maps | `UiMapArt` / `UiMapArtTile` / `UiMapArtStyleLayer` / `WorldMapOverlayTile` | 144 / 1,672 / 6 / 1,739 → same → 998 tiles Era | 2 art styles (1×140, 4×4); **UiMapArtTile LayerIndex=0 for 1,672/1,672**; WorldMapOverlayTile LayerIndex=0 for 1,739/1,739; UiMapArtStyleLayer 6 rows, only style 107 has LayerIndex 1 — with **0 tiles**; style 107 layer 0 also has 0 tiles in the tile table |
| Vendors/trainers | `CollectableSourceVendor` / `CollectableSourceVendorSparse` | 4,431 / 3,568 → same | modern collectable/housing: 0/3,568 items in scope, items 135,684–275,539 (L131/L133/L175) — **exclude**; there is **no** client vendor-stock or trainer-service table (`trainer`/`recipe` name search hits only `RecipeProgressionGroupEntry` 0 rows) |

### 2.2 Ledger rows cited (client-capability)

- `CLIENT-COVERAGE.md` **L135** flights (**client-can**: 101 nodes / 328 paths / 314 resolved / 10,965 path nodes; 14 dangling `TaxiPath` rows); **L164** skills/professions (**client-can**: 130 skills, 6,269 spells link, 2,547 trivial ranges, 3,337 reagent spells); **L158** items (stat allocation 5,009/14,207 scoped, 8,704 client-wide; `ItemEffect`/`ItemXItemEffect`); **L165** mounts (**client-only catalogue, unverified residue**); **L169** talents (**client residue — unverified**: 0 descriptions, 432 talents, 416 rank-0 resolve); **L170** achievements (**client-only residue**); **L172** titles (**client-only residue**); **L175** vendor/collectable (**exclude, modern housing**); **L117/L156** `Creature` 190 rows, 86 scoped names (client-cannot for NPC pages); **L131** no NPC spawn table; **L133/L203** item sources **confirmed client gap** (no `CreatureLoot`/`GameObjectLoot`).
- `CLIENT-DISCOVERY-2.md` **L357 / L405 / L407**: item stats, flights, POIs are **unverified at install scope** (export-only numbers); **L380** quest title ledger; **L423–L434** install-wide addon path.
- PLAN.md **§19** (L542–L563): export census is a hypothesis about the client; install-wide checks (CASC/DBDefs/Lua) not run for this report.

### 2.3 Measured 71542→71619 deltas relevant to the rows

`ItemSparse` 25,300→**25,305** (+5); `SkillLineAbility` 7,854→**7,861** (+7); `Spell` 33,188→33,197 (+9); `SpellEffect` 44,526→**44,570** (+44); `SpellName` 33,191→33,200 (+9); `ItemEffect`/`ItemXItemEffect` unchanged (12,727 / 12,714); `Taxi*`, `Creature`, `CreatureFamily`, `Mount`, `CharTitles`, `Holidays`, `TimeEventData`, `Talent`, `TalentTab`, `SkillLine`, `TradeSkillCategory`, `UiMapArtTile`, `Path`, `PathNode` **unchanged in count**. 71542→71619 `SpellEffect`: 65 `EffectBasePointsF` changes, 2 `EffectAura` changes, 44 new rows → **66 changed spell ids**.

---

## 3. Per-row verdict map

### 3.1 Every `wait-for-data` line in `FEATURES.md` (origin/main `a9d32c7`)

21 row occurrences + the §4 vocabulary line L326 (not a row). `139/381/401` are already flipped to Delivered at `origin/main` and no longer read `wait-for-data`; §2.1/§2.3 still do.

| Line | § | Topic | Canonical row | Disposition |
| ---: | --- | --- | --- | --- |
| 129 | 2.1 | `/vendors` | R1 Vendors/trainers | **already delivered** — stale line (§4 L339 / §5A L381 flipped) |
| 130 | 2.1 | `/trainers` | R1 | **already delivered** — stale line |
| 132 | 2.1 | `/pets` | R2 Pets | needs-one-spike |
| 133 | 2.1 | `/mounts,/events,/titles,/consumables,/camping,/races,/lore,/legacy,/macros` | R3–R11 bundle | split verdicts (below) |
| 134 | 2.1 | `/classes`, talent calculator, guides/tier lists | R12 Talent calculator | needs-one-spike (talent); classes client-held |
| 135 | 2.1 | `/gear,/bis,/upgrades,/resistance-gear` | R13 Gear planner | genuinely-missing |
| 136 | 2.1 | `/travel` | R14 Travel | closable-from-held |
| 228 | 2.3 | boats/zeppelins/airships + flight paths/times | R14 Travel | closable-from-held (+ SPF import sub-step) |
| 229 | 2.3 | underground/cave maps | R15 Underground maps | genuinely-missing |
| 230 | 2.3 | vendors/spirit healers/rares via Questie | R1 | **vendors/trainers delivered**; rares layer live (414); spirit healers held in Polestar subname (13) + spawns — small slice |
| 251 | 2.4 | gear advice / talents / GroupFinder | R12/R13 + skip | talents spike; gear missing; GroupFinder skip |
| 341 | 4 | Pets / mounts / events / titles / consumables | R2–R6 bundle | pets/events spike; mounts/titles/consumables closable |
| 347 | 4 | Buffs & nerfs | R16 Buffs & nerfs | needs-one-spike |
| 376 | 5A | Zone level ranges | R17 Zone level ranges | closable-from-held (oracle v1.4 built, not served) |
| 380 | 5A | Professions / skills | R18 Professions/skills | closable-from-held |
| 383 | 5A | Mounts / pets / events / titles / consumables | R2–R6 bundle | same as L341 |
| 385 | 5A | Item stats / advanced filters | R19 Item stats | needs-one-spike (filters live; stats need verification) |
| 399 | 5B | Travel route | R14 | closable-from-held |
| 424 | 5D | Travel planner (web) | R14 | closable-from-held |
| 425 | 5D | Class/talent calculator | R12 | needs-one-spike |
| 426 | 5D | Gear planner / stat weights | R13 | genuinely-missing (owner call) |

### 3.2 Canonical verdict table (19 rows)

Verdict vocabulary: **CLOSABLE-FROM-HELD** = data held, exact store/table + counts named, a slice can ship without discovery; **NEEDS-ONE-SPIKE** = data partly held, one bounded measurement/verification spike required first; **GENUINELY-MISSING** = no honest source in our layers (gap statement keeps, sharpened); **DELIVERED** = already closed.

| # | Canonical row | Occ lines | Verdict | Held evidence (store/table + measured counts) | Notes / honest limits |
| ---: | --- | --- | --- | --- | --- |
| R1 | **Vendors / trainers** (+ spirit healers sub-item) | 129, 130, 230 (§4 L339, §5A L381, §5B L401 delivered) | **DELIVERED** (stale §2 lines) | Live `/vendors` 200 `/trainers` 200 (QA-39/41, SHA `ab0feff`, PR #178). Oracle v1.4: `oracle_vendors` 68, `oracle_vendor_stock` 1,062, `oracle_trainers` 423, `oracle_trainer_services` 867, `oracle_trainer_annotations` 2,207. **Unused depth in annot-foreverdb**: `vp` 615 NPCs / 9,207 entries / 1,754 items; `vlim` 296 / 1,038 / 341; `vend` 3,826 items / 18,651 links (artifact, excluded); `fvend` 350; `nsvc` 3,457 (`v` 1,068, `t` 580, `f` 67, `r` 338, `i` 52, `s` 46); `trainer` 506 (types 0×224, 2×258, 3×15, 1×8, None×1) / `tspell` 1,882 / `ptrn` 238 / `prank` 21. Spirit-healer sub-item: Polestar `npc.subname` matches a spirit-healer pattern on **13** NPCs | Stale §2.1/§2.3 lines should be reconciled; depth-v2 slice optional (below); annot:foreverdb is layer-level provenance only, server-derived + recorded mixed |
| R2 | **Pets** (tameable beasts, rares, families, bonuses) | 132, 341, 383 | **NEEDS-ONE-SPIKE** | `world:eglink.creature_details` 6,398 rows: **family present on 506** (type 1: 483 + 23 other-type rows: type 3×17, 8×4, 6×1, 12×1), **23 distinct families**; client `CreatureFamily` 27 rows (19 named families with `PetFoodMask>0`, 27 `SkillLine_0`, 20 `SkillLine_1` → 653 `SkillLineAbility` rows across 26 lines); client `Creature` 190 rows with **family 0 on all 190**; `rare-annotation.rare_npc` 414 (13 intersect the 506 family beasts); artifact `petstats` 26 creatures × up to 60 levels | Competitor counts 583 tameable / 65 rares / 19 families not matched; **no tameable flag** in any held table; family-bonus text not verified. Spike (S): coverage + tameable rule + bonus mapping |
| R3 | **Mounts** | 133, 341, 383 | **CLOSABLE-FROM-HELD** | Client `Mount` **144** rows (144 named; 144 `SourceSpellID` nonzero; 139 resolve `SpellName`), `MountType` 30, `MountXDisplay` 219, `MountCapability` 27; identical count at 71542; Era 0 | No acquisition/source text (`Description_lang`/`SourceText_lang` empty, L165); list + source spell only; lifts the "residue unverified" caveat at 71619 |
| R4 | **Events** | 133, 341, 383 | **NEEDS-ONE-SPIKE** | Client `Holidays` **23** (23 with `Date_0`, 9 with `Date_1`, 21 with `Duration_0`; Region 0×22, 1×1; `HolidayNameID` resolves 18/23), `HolidayNames` 16, `HolidayDescriptions` 17, `TimeEventData` 40 rows / 4 `TimeEventID`s, `HolidayXTimeEvent` 0. Artifact (excluded): `gevent` 99 descriptions, `nevent` 342 NPC→event | Dates are packed calendar fields needing decode; only 16 names for 23 holidays; 4 server events vs 99 gevent descriptions — spike (S) defines what `/events` is and decodes dates |
| R5 | **Titles** | 133, 341, 383 | **CLOSABLE-FROM-HELD** | Client `CharTitles` **41** rows, 41/41 named in both columns, Flags 0×13 / 4×28; identical 71542; Era 0 | List only — no unlock source/condition link in client |
| R6 | **Consumables** | 133, 341, 383 | **CLOSABLE-FROM-HELD** | Client `Item` class 0 **2,484** rows (1,993 in `ItemSparse`); `ItemClass` 17 / `ItemSubClass` 100; class-0 subclasses 8→1,531, 5→341, 6→213, 1→111, 2→85, 4→68, 0→55, 14→40, 7→27, 3→9, 15→4; `ItemEffect` 12,727 / `ItemXItemEffect` 12,714 → 9,050 items, 12,512 rows → 7,120 spells resolve `SpellName` | Subclass labels come from `ItemSubClass` (client); effect text needs spell tooltip resolution (already a separate row); no drop/price claim |
| R7 | **Camping** | 133, 341 | **GENUINELY-MISSING** | No held table or layer maps to "camping"; nearest is `rare_npc` 414 + spawns (rare-camping is a guide, not a dataset) | Keep skip; sharpened gap: no structured source; editorial only |
| R8 | **Races** | 133, 383 | **CLOSABLE-FROM-HELD** | Client `ChrRaces` **58** (58 named; 34 lore descriptions), `ChrRaceRacialAbility` 40, `CharBaseInfo` 56 class×race pairs (playable selector), `ChrClasses` 9 | Class/race pages data held; the "race pages" are straightforward client data; lore prose is editorial (see R9) |
| R9 | **Lore** | 133 | **GENUINELY-MISSING** | Only client `ChrRaces.LoreDescription_lang` (34/58) exists; ForeverDB `/lore` is editorial/long-form | Keep skip; sharpened gap: editorial, no structured source; client lore snippets only as race-page blurb if ever wanted |
| R10 | **Legacy** | 133, 341 | **NEEDS-ONE-SPIKE** | **annot-foreverdb (imported)**: `legacy` 6 keys → `zones` 44 / **609 anchors** (549 explore, 60 instance), `completion` 44 (areas 572, dungeons 31, raids 1, reputations 7, taxis 65), `rewards` 130 (all true), `instanceAreas` 308, `feeds` 46; `lcrit` 6 key groups (dungeonWings 31, taxiNodes 12, reputations 7, criteria 2, compoundInstances 1, questInstances 1); `explore` 44 | Data IS held (FEATURES "Legacy data not in our layers" is stale), but the 65-challenges / 21-perks calculator semantics are not mapped; spike (S) maps the held structure to `/legacy`; annot:foreverdb not wired |
| R11 | **Macros** | 133 | **GENUINELY-MISSING** | No held data; player-written macros are not reference data | Keep skip; sharpened gap: editorial/class-guide content only |
| R12 | **Class / talent calculator** | 134, 251, 425 | **NEEDS-ONE-SPIKE** | Client `Talent` **432** / `TalentTab` **27**: tabs 27 all with nonzero `ClassMask` (9 classes × 3), `TierID` 0–6, `ColumnIndex` 0–3, all 432 have rank spells, **65 rows with `PrereqTalent_0>0`** (39 with rank), but **1,357 distinct rank spell ids resolve only 518 `SpellName`** (rank0 416/432; 16 rank-0 ids absent from `Spell`/`SpellName`/`SpellEffect`); 0 descriptions; `ClassID` 0. `world:blizzardapi` static (build 1.60.1_70399): **652 talent details** (556 with spell name; 495 distinct spell ids) + **36 talent-tree details** (27 spec + 9 class; `talent_nodes` with locked_by/ranks), 347/1,357 spell-id overlap with client rank spells; build 70399 is 4 builds behind 71619 | Spike (M): reconcile client tree/rank ids with the 70399 API names/trees or state the residue; no verified calculator until then. Class/race data itself is client-held (R8) |
| R13 | **Gear planner / stat weights** (`/gear`, `/bis`, `/upgrades`, `/resistance-gear`) | 135, 251, 426 | **GENUINELY-MISSING** | Held: `ItemSparse` 25,305 / items; raw stat pairs (see R19); no sim; ForeverDB's per-spec weights are their own derived data (licence unverified); ask spec forbids stat-weighted "best" without a metric | Keep gap; owner call. Slice-able part (item stat display/filters) is R19 |
| R14 | **Travel** (`/travel`, flight paths + boats/zeppelins/tram + routes/times) | 136, 228, 399, 424 | **CLOSABLE-FROM-HELD** | Client `TaxiNodes` 101 / `TaxiPath` 328 (314 resolved rows → 313 distinct resolved pairs) / `TaxiPathNode` 10,965 — **`route` ask already live** (ask.py `_route_answer`, QA-19 PASS). Times in **annot-foreverdb sqlite**: `ftime` 927 whole-trip keys (all resolve TaxiNodes; covers 278/313 resolved pairs; 38–946 s, median 331), `ftimeEst` 254 (combined with ftime covers 288/313; 57–1133 s, median 559), `tcost` 313 keys (313/315 all-row pairs); EG Link `flights` 483 (77 with seconds) / `flight_masters` 35. Multi-modal: **SPF clone** (`Data/`: `Taxi.lua` 67 nodes/288 paths 266/288 measured *cited*; `Routes.lua` 13 = 8 boat/5 zeppelin; `Transports.lua` 16 = 14 lift/2 tram; `Teleports.lua` 13; `Portals.lua` 27/7/2) + artifact `spf` payload (Docks 57, Routes 29, TaxiNodes 67, TaxiPaths 288, Portals 7, Teleports 13, Entrances 27); client `TransportAnimation` 1,016/49 transports (no names/routes/times), `Path` 13/`PathNode` 99 (8 paths, unlinked) | Flight times: annotation layer, layer-level provenance (measured by Questicus/InFlight + SPF estimates); `ftimeEst` is estimate not measurement — must be labelled. Boats/zeppelins/tram need SPF Lua import (held, not sqlite) — a slice/import step (M per `docs/evidence/QUEST-GUIDANCE-SOURCES.md`); no walking router (skip) |
| R15 | **Underground / cave maps** | 229 | **GENUINELY-MISSING** | Client `UiMapArtTile` **1,672/1,672 LayerIndex=0**; `WorldMapOverlayTile` 1,739/1,739 LayerIndex=0; `UiMapArtStyleLayer` 6 rows, only style 107 has LayerIndex 1 with **0 tiles**; `UiMapArt` 144 rows in 2 styles (1, 4) | Export-scope observation; install-wide CASC/art not enumerated (PLAN §19). Keep skip for v0; a CASC art spike could only confirm, not supply held data |
| R16 | **Buffs & nerfs** | 347 | **NEEDS-ONE-SPIKE** | Held: 71542 and 71619 exports + PTR 1.60.2.71567 artifacts (`/home/ian/wowf-ptr-1.60.2/upgrade-diff-02-*`), `diff_exports.py`; live-to-live SpellEffect delta measured: **66 changed spell ids** (65 `EffectBasePointsF`, 2 `EffectAura`, 44 new effect rows) 71542→71619; current `diff_forever` store is kind-level only (5 kinds; spell fields base_level/name/rank/spell_level — no effect values; 6,838 changed spell rows vs Era) | Spike (S–M): extend diff to `SpellEffect`/`SpellMisc` numeric fields, define a reproducible numeric-delta rule (no Blizzard prose parsing), PTR stays internal-only per the 2026-12-23 PTR ruling (FEATURES §8 #3; PLAN.md live-vs-PTR policy); no verdict words until rule is explicit |
| R17 | **Zone level ranges** | 376 | **CLOSABLE-FROM-HELD** | `oracle-v1.4` `oracle_zone_levels` **826 rows** (anchor 42: wiki 40 + client 2; tier1 73; tier2 711; derivations: client_exploration 706, quest_aggregation 66, npc_aggregation 12; 595 not derivable; 131/131 world-content areas covered; per-row `method`/`formula`/`sample_n`/`attribution`). **Live serves oracle v1.3 (42 rows) and `/api/v1/zones/44` has no level field** | Slice = serve v1.4 + add `level_range` to `/zones/{id}` and `/api/v1/zones/{id}`; D4=B ruling says flip L376 after surface lands; derivation is `derived`, never a client-stored band (PLAN §19 caveat kept) |
| R18 | **Professions / skills** | 380 | **CLOSABLE-FROM-HELD** | Client `SkillLine` **154**, `SkillLineAbility` **7,861** (130 lines, 6,740 resolve `SpellName`, trivial hi/lo 2,547/2,547, AcquireMethod 868), `SpellReagents` 3,337 / 9,697 refs, `TradeSkillCategory` 216, `Profession` 12, `TradeSkillItem` 3,260 (no link). **annot-foreverdb sqlite**: `recipe` **2,255** (2,237 `m` resolve ItemSparse; 415 with trainers; all 2,255 with reagents; skill line 164: **445** recipes), `skt` 2,505 (skill 164: **507**), `sla` 6,265 (skill 164: **520**), `smake` 3,553, `rmade` 2,242, `gnode` 152, `prank` 21, `ptrn` 238, `trainer` 506 (profession type 2: 258) | Recipe/trainer tables are layer-level provenance (client + server + recordings); wire via oracle rules bump or direct annotation surface |
| R19 | **Item stats / advanced filters** | 385 | **NEEDS-ONE-SPIKE** | Basic filters **live** (QA-17/23/27). Client `ItemSparse` 25,305: 8,577 rows with nonzero `StatPercentEditor_0` (8,714 any slot), 8,574 `bonusStat_0>0`, 16,729 `-1`; **69 distinct stat indices**; `StatModifier_bonusAmount` **absent** from export columns (WoWDBDefs defines it); `ItemEffect` 12,727 / `ItemXItemEffect` 12,714 → 9,050 items / 7,120 spells | FEATURES's "stat pairs present on 25,298 items" is misleading (only ~8.6k carry a stat index); spike (S–M): map the 69 enum indices + display value formula against known items/WoWDBDefs, keep raw until verified |

### 3.3 Bundle rows L133 / L341 / L383 (sub-surface verdicts)

| Sub-surface | Verdict | Evidence |
| --- | --- | --- |
| Mounts | closable-from-held | `Mount` 144 |
| Events | needs-one-spike | `Holidays` 23 + `TimeEventData` 40 / 4 ids; artifact `gevent` 99 |
| Titles | closable-from-held | `CharTitles` 41 |
| Consumables | closable-from-held | Item class 0 2,484; `ItemEffect` 9,050 items |
| Camping | genuinely-missing | no table/layer |
| Races | closable-from-held | `ChrRaces` 58 / `ChrRaceRacialAbility` 40 |
| Lore | genuinely-missing | editorial |
| Legacy | needs-one-spike | `annot-foreverdb.legacy` 44 zones / 609 anchors / 130 rewards / 308 instance areas |
| Macros | genuinely-missing | editorial |

### 3.4 Summary count (restated)

- **FEATURES.md `wait-for-data` verdict occurrences** at `origin/main`: 21 rows + 1 vocabulary line; 3 vendor/trainer rows already flipped to Delivered.
- **Canonical rows:** 19 (R1–R19) = **1 delivered (stale lines)** + **18 open**: **7 closable-from-held** (R3 mounts, R5 titles, R6 consumables, R8 races, R14 travel, R17 zone level ranges, R18 professions) · **6 needs-one-spike** (R2 pets, R4 events, R10 legacy, R12 talent calculator, R16 buffs & nerfs, R19 item stats) · **5 genuinely-missing** (R7 camping, R9 lore, R11 macros, R13 gear planner/stat weights, R15 underground/cave maps).

---

## 4. Slice proposals — closable-from-held rows (priority order)

Each is one surface, bender-sized, with checkable acceptance. Do **not** cut cards here; the orchestrator triages. "Slice 0" for R14/R17/R18/R19 is the shared wiring decision (see §9 #1): annot:foreverdb is not an oracle input and live serves oracle v1.3, so slices that read annotation tables need either an oracle rules bump (v1.5) or a direct read-only annotation connection with explicit layer labels.

**S1 — Zone level ranges on `/zones/{id}` + API (R17; no new data; smallest proof).**
- Serve `oracle-v1.4` (deploy the rebuilt store — currently live runs `oracle-v1.3`), add an additive `level_range` object to `/api/v1/zones/{zoneId}` (`min`, `max`, `tier`, `method`, `derivation`, `label`, `sample_n`, `attribution`, `rules_version`) and one header line on `/zones/{id}` ("15–25 · derived · method · attribution" with the closed provenance drawer). Honest `not_available` for the 595 / 1,421 areas (`oracle_meta`: 595 not derivable) — never padded.
- AC: `/zones/44` shows "15–25" with `derived` + method label and a drawer row carrying `derivation`; `/api/v1/zones/44` has `level_range`; an area in the 595 yields explicit not-available; OpenAPI updated; 390px/JS-off; tests for the 42 anchors + 1 tier1 + 1 tier2 + 1 not-available sample; QA round checks label honesty; then flip L376.
- Touch: `zones_surface.py`/routes, `oracle` deploy, `openapi.yaml`, tests, FEATURES flip after QA. Size: S–M.

**S2 — Flight times on the live `route` ask (R14 part 1; `route` intent already exists).**
- Bring `ftime`/`ftimeEst`/`tcost` (annot-foreverdb 927/254/313) into the `route` answer per leg and total, labelled `measured` (ftime, covers 278/313 resolved pairs) vs `estimated` (ftimeEst, combined 288/313) with counts and the annotation layer pin; keep existing cost/length/SVG/table unchanged; explicit gap when a path has neither. Eval-first: add eval rows before the switch.
- AC: `/api/v1/ask?q=…` route answer gains `time_seconds` + `time_basis` (`measured`/`estimated`/`missing`) for a covered pair (e.g. a pair in `ftime`) and `estimated` for a pair only in `ftimeEst`; a pair with neither keeps the current answer + explicit gap; no LLM; 390px/JS-off untouched; eval rows pass; QA-19 regression clean.
- Note: this needs the annotation layer readable by the answer path (oracle v1.5 table or direct annot conn) — pair with §9 #1. Size: S–M.

**S3 — `/travel` planner page v1 (R14 part 2).**
- One SSR page/API: pick origin/destination (client `TaxiNodes` 101), render the BFS flight route (reuse ask route logic) with cost, measured/estimated time, per-leg table + SVG; separate honest "boats/zeppelins/tram: not yet imported" note or, if the SPF import slice lands first, multi-modal rows labelled `modelled (SPF 434a450)`. No walking ETA claim.
- AC: `/travel` 200; `?from=&to=` resolves node names/IDs; unknown place → 400/404 explicit; table fallback with JS off; labels show layer pins (`client 71619`, `annot:foreverdb-addon 71542`, `SPF 434a450` if used). Size: M.

**S4 — Consumables browse (R6; client-only).**
- `/consumables` (and `/api/v1/consumables`) listing Item class 0 (2,484 rows; 1,993 with `ItemSparse`) with subclass filter (subclass IDs + labels from `ItemSubClass`), quality/level filters reused, and a detail/effect block from `ItemEffect`/`ItemXItemEffect` (9,050 items; resolved spells 7,120) with unresolved effects shown `not_available`; provenance label `client 1.60.1.71619`.
- AC: count matches SQL exactly on first page/caps; subclass filter URL-addressable; `ItemXItemEffect` rows with non-resolving spell render an honest gap; 390/JS-off; tests compare counts to SQL. Size: S–M.

**S5 — Mounts list (R3; client-only).**
- `/mounts` + `/mounts/{id}` (or one list with source-spell link): 144 rows, name, `MountType` ID, `SourceSpellID` → `SpellName` for 139/144 (5 unresolved shown as gap), `MountXDisplay` count; provenance `client 1.60.1.71619`; honest note "no acquisition/source text in client".
- AC: list count 144; a known ID page resolves source spell; the 5 unresolved source spells render `not_resolved`; no invented "where to get" claims. Size: S.

**S6 — Titles list (R5; client-only).**
- `/titles` list: 41 rows, both name columns, Flags; provenance `client 1.60.1.71619`; note "list only; unlock conditions not in the client".
- AC: count 41; unknown ID 404; no unlock claim. Size: XS–S.

**S7 — Races pages (R8; client-only).**
- `/races` index + `/races/{id}`: `ChrRaces` 58 (playable subset via `CharBaseInfo` 56 pairs), `ChrRaceRacialAbility` 40 rows (spell link), class list `ChrClasses` 9; provenance chips; lore description only where present (34/58, marked client text).
- AC: playable-race list matches the distinct race IDs in `CharBaseInfo`; racial abilities link to live `/spells/{id}`; the 24 races without lore description render honest `not_available`, not blank. Size: S.

**S8 — (not a wait-for-data unblock) Vendors/trainers depth v2 (R1; annot-foreverdb already imported).**
- If the owner wants parity depth on the delivered `/vendors` + `/trainers`: bring `vp` (615 NPCs / 9,207 entries / 1,754 items) + `vlim` (296 / 1,038) + `vend`/`fvend`/`nsvc` (artifact-import slice) + `trainer` 506 / `tspell` 1,882 / `ptrn` 238 into a layer-2 section/drawer labelled `annot:foreverdb-addon (server-derived + recorded, source not recorded per field)` — never merged into the EG/cjber tiers (D3=A). AC: a vendor with only `vp` rows shows them under the annotation heading with counts; EG count unchanged; sample price conflict shown, not silently preferred. Size: M.

---

## 5. Spike proposals — needs-one-spike rows

| Spike | Row | Question / deliverable | Starting evidence | Est. effort |
| --- | --- | --- | --- | --- |
| **SP1 — Pets** | R2 | Can a `/pets` v1 ship from held data? Measure: `world:eglink.creature_details` family>0 = 506 beasts / 23 families; client `CreatureFamily` 27 (19 with `PetFoodMask>0`) + 653 `SkillLineAbility` rows across 26 family skill lines; rare overlap 13/414; artifact `petstats` 26. Deliverable: tameable-rule proposal, family-bonus text source check (Spell descriptions), coverage vs 583/65/19, honest gap copy | Measured above; no tameable flag; `Creature.CreatureFamily` all 0 | S (0.5–1 day) |
| **SP2 — Events** | R4 | Decode client `Holidays` (23 rows with `Date_0..` packed fields + `Duration_0..`) and decide: `/events` = client holiday calendar vs server game events (artifact `gevent` 99 descriptions / `nevent` 342) vs both as separate sections. `TimeEventData` has 40 rows / 4 ids; `HolidayXTimeEvent` 0. Deliverable: date-decoding method + name/description coverage (16/17) + event mapping | Measured above | S |
| **SP3 — Legacy calculator** | R10 | Map annot-foreverdb `legacy` (44 zones / 609 anchors [549 explore, 60 instance] / completion areas 572 / dungeons 31 / raids 1 / reps 7 / taxis 65 / rewards 130 / instanceAreas 308 / feeds 46) + `lcrit` (6 groups) + `explore` 44 to a `/legacy` surface; reconcile against the competitor's 65 challenges / 21 perks; decide display (list/checklist/calculator) and layer labels | All counts in sqlite already; layer not wired to oracle | S |
| **SP4 — Talent calculator** | R12 | Reconcile client `Talent` 432 / `TalentTab` 27 (27 tabs with ClassMask; tier 0–6; col 0–3; 65 prereq rows; 1,357 rank spell ids only 518 resolve `SpellName`, 16 rank-0 missing) with `world:blizzardapi` static build 70399 (652 talent details w/ names, 36 trees w/ `talent_nodes`, 347 spell-id overlap). Deliverable: source-of-truth decision + rank-spell resolution plan (residue vs API names), description source, effort line for a calculator | Measured above; both stores held; 4-build gap (70399→71619) | M |
| **SP5 — Buffs & nerfs** | R16 | Extend the diff to `SpellEffect`/`SpellMisc` numeric fields (71542→71619 already has 65 basepoint + 2 aura changes over 66 spell ids; PTR 71567 diff held but internal-only per PLAN ruling) and define a reproducible numeric-delta classification (e.g. effect value sign + magnitude buckets, never prose). Deliverable: rule table, sample rows, naming (delta vs verdict), label copy | `diff_exports.py` exists; current diff store lacks effect fields | S–M |
| **SP6 — Item stats** | R19 | Verify the 69 stat enum indices (`StatModifier_bonusStat_i`) and the display-value formula for `StatPercentEditor_i` (8,577 rows nonzero; `StatModifier_bonusAmount` absent from the export columns although WoWDBDefs defines it); test against known items (e.g. 19019 indices [3,7,51,55] values [2174,3478,3478,3913]) and a low-level item; decide show-raw vs computed. Deliverable: enum map + formula + coverage table, or an explicit "raw only" ruling | Measured above; WoWDBDefs at `3a7954cf…` | S–M |

---

## 6. Genuinely-missing rows — sharpened gap statements

| Row | What ForeverDB has | What held evidence shows | Sharpened gap statement for the row |
| --- | --- | --- | --- |
| R7 Camping | `/camping` page ("camping skills" in FEATURES's typed description) | No held table/layer maps to it; nearest structured data is `rare_npc` 414 + spawns (rare hunting is a guide, not a dataset) | **No honest structured source.** Editorial/guide content only; leave out unless an owner-briefed dataset (e.g. rare-camping respawn/sighting data) is defined |
| R9 Lore | `/lore` editorial/lore pages | Only client `ChrRaces.LoreDescription_lang` 34/58 rows | **Editorial; not a reference dataset.** Client race blurb is the only held text; no lore pages |
| R11 Macros | `/macros` class macro library | No held data; player-authored macros are not game data | **Editorial/player-generated.** Out of scope (same class as guides) |
| R13 Gear planner / stat weights | `/gear`, `/bis`, `/upgrades`, `/resistance-gear` with per-spec stat weights and "include speculative items" | Held items + raw stat pairs (R19); no sim, no verified scaling; competitor weights are their own derived data with unverified licence | **No honest metric exists in our layers.** A per-spec weight/BiS planner would require an owner-accepted, published metric with provenance; the honest part (item stat display/filters) is R19 and one-spike away |
| R15 Underground / cave maps | `/maps` floors / cave maps (OpenMap: "client art floors if present") | Client export has **0** layer>0 map tiles (1,672 `UiMapArtTile` all LayerIndex 0; 1,739 overlay tiles layer 0; only a stray style-107 layer-1 entry with 0 tiles) | **Not in the pinned export's tile tables.** Export-scope observation (install-wide CASC art not enumerated, PLAN §19); stay skipped in v0; only a CASC/art spike could reopen it |

---

## 7. Skip rows — confirm or challenge

**Confirmed skips (no change):** accounts/social/community (L148, L354); companion addon + uploader (L144, L356); DPS sim → logs/replay/rankings/leaderboards (L141, L357); armory/live/journal (L142, L358); LFG/guild tools/recruit (L143, L359); news/guides/blue tracker/finds (L140, L360, §2.2 L208); minimap (L231-part); drawing/party (L231); addon (L232); recorder/community guides (L253); §5E not-building list (L435–L448) except the row noted below; bulk export/asset packs, gold-farm/bot/RMT, comments/forums, paid API/ads/AH, map drawing/party sync/nameplates.

**Challenged / narrowed skips:**
1. **"Achievements / verified talents / mounts pages (now)" (L448, §5E)** — *challenge (partial)*: `Mount` 144 and `CharTitles` 41 are measured in the pinned **1.60.1.71619** export, identical to 71542, with `Mount.SourceSpellID` 139/144 resolving — they are no longer "residue unverified"; mounts/titles pages are closable-from-held (S5/S6). **Keep skip** for `Achievement` 493 (titles 493 / descriptions 394, 53 categories; no world/quest reference; client-only residue) and for verified talents (R12 spike).
2. **§2.1 L133 `/mounts,/titles,/consumables,/races,/legacy` (`skip/wait-for-data`)** — *challenge*: these five sub-surfaces are now held (mounts 144, titles 41, consumables 2,484 class-0 items / 9,050 with effects, races 58, legacy 44 zones / 609 anchors); `/camping`, `/lore`, `/macros` confirm skip/missing.
3. **§2.1 L134 "skip/wait-for-data for talent calc until data verifies"** — *partly challenge the premise*: the client DOES carry tree coordinates, tab class masks and 65 prereq edges (`Talent` 432 / `TalentTab` 27); the blocker is rank-spell name resolution (518/1,357) and missing descriptions, not "no tree/edges". Verdict stays needs-one-spike (SP4).
4. **§2.3 L229 underground/cave maps (`wait-for-data / skip`)** — *confirm skip* (measured: 0 layer>0 tiles).
5. **§2.4 L251 gear advice / talents / GroupFinder (`skip/wait-for-data`)** — GroupFinder confirm skip; gear advice genuinely-missing (R13); talents spike (R12).
6. **§2.1 L132 `/pets` ("wait-for-data / fold into NPC search")** — *narrow*: fold-in remains viable; partial family data exists (EG Link 506/23 families), so it is a spike, not a hard block.

---

## 8. FEATURES.md claims to reconcile (measured corrections; FEATURES not edited here)

1. **§2.1 L129/130 and §2.3 L230 still say `wait-for-data` for vendors/trainers** while §4 L339 / §5A L381 / §5B L401 are Delivered (live 200). Reconcile the §2 lines (or note they are teardown snapshots).
2. **§5A L383 "Mount/title rows unverified for 1.60.1"** — measured on the pinned 1.60.1.71619 export: `Mount` 144, `CharTitles` 41, unchanged from 71542; 139/144 `SourceSpellID` resolve `SpellName`. They are tier-0 client rows at the served build; the honest limit is "no acquisition/source text", not "unverified".
3. **§2.1 L133 / §4 L341 "Legacy data not in our layers"** — false now: `annot-foreverdb` (imported, sqlite) has `legacy` 6 keys (44 zones / 609 anchors / 130 rewards / 308 instance areas / 46 feeds), `lcrit` 6 groups, `explore` 44. Not wired to a surface, but held.
4. **§5A L385 "stat pairs present on 25,298 items"** — misleading; at 71619: 8,577 rows have a nonzero `StatPercentEditor_0` (8,714 any slot), 8,574 have `StatModifier_bonusStat_0>0`; 16,729 rows carry `-1`; 69 distinct stat indices; `StatModifier_bonusAmount` is absent from export columns (WoWDBDefs defines it).
5. **§5D L425 "Held `Talent` 432 / `TalentTab` 27 but 0 descriptions, `ClassID` 0, `SpellID` unresolved"** — incomplete: `ClassID` is 0 but `TalentTab.ClassMask` is nonzero on all 27 tabs; `SpellRank_0..4` carry 432/347/252/164/162 rank spells (1,357 distinct, 518 resolve `SpellName`); 65 rows carry `PrereqTalent_0`; 16 rank-0 ids are absent from the export entirely. 0 descriptions is correct.
6. **§5A L376 zone levels "Pending: cjber Tweaks … or derive"** — superseded by D4=B + oracle v1.4 `oracle_zone_levels` 826 rows (built 2026-12-23, rules 1.4); live still serves v1.3 (42 rows) and no surface; row flips after the surface ships.
7. **§2.3 L228/L230 "client taxi tables + SPF/EG Link when spiked"** — SPF was spiked (`t_730fafaf`, `docs/evidence/QUEST-GUIDANCE-SOURCES.md`), clone + artifact `spf` payload held; annot-foreverdb `ftime`/`ftimeEst`/`tcost` already imported; only the `world:spf` sqlite import does not exist.
8. **§2.1 L132 `/pets` and §2.1 L133 `mounts/events/titles/consumables/races/lore/legacy/macros`** — the bundle mixes 5 held/closable sub-surfaces with 3 editorial skips; a single verdict line hides that.
9. **§4 L339 / L381 "no client vendor/trainer table in the export"** — accurate as export census (no `trainer`/vendor-stock table; `CollectableSourceVendor*` is modern housing, 0 scoped item overlap). The held vendor/trainer depth is in `annot-foreverdb` (`vp`/`vlim`/`vend`/`trainer`/`tspell`), not the client.

---

## 9. Open decisions (owner must rule)

1. **Promote `annot:foreverdb-addon` to a consumed layer?** It is imported (35 tables) and pinned, but not an oracle v1.4 input and has no server flag. Options: (a) add it as an oracle input under new precedence rows (rules v1.5) for vp/vlim/vend/nsvc/trainer/profession/ftime/legacy; (b) serve it direct in page/API modules with an explicit layer chip; (c) leave it unused. It has layer-level provenance only — no per-field source — so the precedence/tie-break and display label must be ruled.
2. **Travel time source and labels:** annot:foreverdb `ftime` (measured, 278/315 direct) + `ftimeEst` (estimate, 288/315 combined) vs SPF `Data/Taxi.lua` (266/288 measured) — which is primary for `/travel`? Is `ftimeEst` shown as "estimated" or withheld? Do boats/zeppelins/tram ship from the SPF Lua import (GPL-3.0-or-later derived data; modelled periods) with a `modelled` label?
3. **Client-residue policy for the 1.60.1.71619-measured tables:** approve mounting list/pages (`Mount` 144, `CharTitles` 41, `ChrRaces` 58, Item class 0 2,484) as tier-0 client surfaces (lifting the "achievements/mounts/titles now" skip for mounts/titles/races/consumables), while keeping achievements skip and talents spike?
4. **Talent source of truth:** client `Talent` 432 (rank ids 518/1,357 resolve, no descriptions) vs `world:blizzardapi` static 70399 (652 talent details w/ names, 36 tree details) — accept 70399 names/trees with a visible 4-build gap label, or keep talents skipped until a 71619-name source exists?
5. **Legacy surface scope:** is `/legacy` a list of LegacyForever zones/anchors/rewards (44 / 609 / 130 held) or the competitor's 65-challenges / 21-perks calculator? (SP3 needs the answer to map.)
6. **`/events` definition:** client holiday calendar (23 holidays, packed dates decoded) vs server game events (`gevent` 99 / `nevent` 342) vs both as separate sections?
7. **Gear planner / BiS:** confirm **genuinely-missing** (no honest metric; keep the no-stat-weighted-"best" rule). Any future planner needs an owner-accepted published metric — not ForeverDB's weights.
8. **Underground/cave maps:** confirm skip (0 layer>0 tiles in the export) or budget a CASC/art spike.
9. **Deploy oracle v1.4** (currently live serves v1.3; 826 zone-level rows built at 14:24) and pair it with the zone-level surface slice; confirm the FEATURES L376 flip follows the shipped surface + QA.
10. **Slice order** for the closable set: proposed S1 zone levels → S2 route times → S4 consumables → S5/S6 mounts/titles → S7 races → S3 `/travel` → S18 professions (professions needs the annotation wiring decision, so it may move after §9 #1).

---

## 10. Out of scope

- No code, oracle rules, page, API, OpenAPI, eval CSV, importer, schema or test change; no FEATURES/PLAN/ORACLE edit; no kanban cards (orchestrator triages); no push.
- Read-only on every private store; no data files, no `forever.json` rows, no client/world text values committed — counts, IDs, table/column names, hashes only.
- No install-wide CASC / DBDefs / Lua client re-measurement (PLAN §19): all client statements are export-scope on `wowf-1.60.1.71619.sqlite`; prior ledger rows are cited where they exist.
- No competitor re-crawl; competitor counts (583 pets, 65 rares, 19 families, 1,105 vendors, 35 endpoints, 65 challenges/21 perks) are quoted from FEATURES.md as 2026-12-22 observations, not re-verified.
- No legal re-argument: owner risk acceptances stand; annotations stay outside git; Kovarel excluded; annotations remain layer-level provenance.
- No measurement of dungeon run stats, drop-rate re-derivation, quest text, or the remaining 120+ excluded artifact tables not named in §1.4.

---

## 11. Smallest first slice (one card proof)

**Serve the already-built zone level ranges: `oracle-v1.4` `oracle_zone_levels` 826 rows on `/zones/{id}` + `/api/v1/zones/{id}`.** It needs **no new import, no new source, no spike**: the derivation and labels were built at 12:58–14:24 today, live only needs to switch from `oracle-v1.3` to `oracle-v1.4` and add one additive field/header line with the closed provenance drawer (method/derivation/tier/sample_n/attribution), an honest `not_available` for the 595 underivable areas, and a test+QA pass; then L376 flips. If the owner prefers a travel proof first, **S2 (flight times on the existing `route` ask)** is the runner-up but needs the annotation-layer wiring decision (§9 #1) before it can read `ftime`.

---

## Appendix A — measurement notes (reproducible)

- All store counts: `sqlite3.connect("file:<path>?mode=ro", uri=True)`; table list `sqlite_master`; row counts `SELECT count(*)`.
- Client counts on `wowf-1.60.1.71619.sqlite`: `Taxi*`, `Creature*`, `Mount*`, `CharTitles`, `Holidays*`, `TimeEventData`, `Talent*`, `SkillLine*`, `TradeSkill*`, `SpellReagents`, `Item*`, `UiMapArt*`, `WorldMapOverlayTile`, `Path*`, `TransportAnimation`, `Chr*`; Era comparison on `classicera-1.15.9.71313.sqlite` by same table names.
- annot-foreverdb: `ftime` keys parsed as `from>to`, resolved against client `TaxiNodes`/`TaxiPath`; `vp`/`vlim` parsed as `entity_key` (NPC) → JSON item map; `recipe`/`skt`/`sla` parsed JSON for skill line 164; `legacy` JSON walked (zones anchors by `kind`; completion totals; reward/instanceArea/feed boolean counts).
- Excluded artifact tables read directly from `/home/ian/notthott-external/forever.json.gz` (sha256 re-verified this session = `939f51a1…`): `vend`, `vendx`, `fvend`, `avend`, `nsvc`, `nevent`, `gevent`, `hol`, `petstats`, `rarenpc`, `spf`, `taxi`, `fcost`, `fpath`, `talent`, `ttab`, `ach`, `bpet`, `bpitem`, `dstat`, `train`, `nspell`.
- Live diffs: 71542 vs 71619 `SpellEffect` joined on `ID` (65 `EffectBasePointsF` / 2 `EffectAura` / 44 new rows → 66 spell ids); diff store kind summary read from `diff_kind_summary`.
- Oracle v1.4: `oracle_meta` (`rules_version`, `inputs_json`, `meta_counters_json`, `conflict_counts_json`) + per-table counts; live process args read from `ps`; live API read via `curl /api/v1/manifest` and `/api/v1/zones/44`.

## Appendix B — pins quoted in this report

- Client 71619: `wowf-1.60.1.71619.sqlite` · build `1.60.1.71619` · key `2544a6cbf19971cf97258bcc87b3285c` · enUS · dbcache sha `0f6e676b…` · exported `2026-12-23T16:05:06Z`.
- Client 71542: build `1.60.1.71542` · key `8974db196b2e67b4609f41ce1a88f552` · exported `2026-12-22T01:34:11Z` · sha256 `102cabc0…`.
- Era: `classicera-1.15.9.71313.sqlite` · build `1.15.9.71313` · key `e9ece7b8…` · exported `2026-12-22T19:19:18Z`.
- `annot-foreverdb-c739c0ab.sqlite`: commit `c739c0ab…` · tag `v2026.12.22.302` · data_hash `0c26da72…` · `forever.json.gz` sha256 `939f51a1…` · target `1.60.1.71542` · retrieved `2026-12-22T19:46:03Z`.
- SPF: `cjber/shortest-path-forever@434a4508503ae8d49587453a237e3ba6a469925c` (2026-12-22) · `Data/` 18 Lua files.
- Oracle v1.4: rules `1.4` · generated `2026-12-23T00:00:00+00:00` · inputs: client 71542, questie v2, polestar 2026.12.1, eglink 36695d33, annot:cjber, blizzardapi static 70399.
- Live 2026-12-23: manifest build `1.60.1.71619`, oracle rules `1.3`, `/vendors` 200, `/trainers` 200, `/pets` `/travel` `/mounts` `/events` 404.

*End of report. No code, schema, OpenAPI, eval CSV, FEATURES.md, PLAN.md or data file was changed; one file written.*
