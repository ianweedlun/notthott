# BUILD-REPIN-GATE-2026-12-23 — Gate X validation (71619 DBCache diff gate + base-source resolution + blast-radius recheck)

**Status:** complete (gate VALIDATION only — no re-pin, no deploy, no live-server change, no cards created, no edits to `docs/evidence/BUILD-REPIN-71542-TO-71619.md`)
**Date:** 2026-12-23 (UTC)
**Owner profile:** fry
**Gate under test:** `docs/evidence/BUILD-REPIN-71542-TO-71619.md` §8, items 1–3 (landed as b7b32a2 / PR #124)
**Method ruling applied (owner, 2026-12-23):** the wago.tools 71619 hotfix INDEX (`/db2/hotfixes/csv?build=1.60.1.71619` — 100,390 records, 371 tables, columns `ID/Tablename/Object_ID/Flags/PushID`) is the touched-record reference; the Raidbots 71619 DBCache (`e868ff18…`, 225,383 entries) is validated against it; the 71542 **local** client cache (`5408a3ff…`, 172,569 entries) is the control for new clusters. Anything the index cannot explain is flagged **EXPLICIT**, named per record, and marked for owner acceptance — never waved through. The index covers pushes only to 115,252 and carries no values: it validates *what was touched*, not the values. When the local client later patches to 71619 and logs in, the first-party capture supersedes this as the authority (ORACLE tier-0); Raidbots stays pinned fallback.
**Rules observed:** docs only; counts-only (no world-layer text); no Blizzard data in git; heavy exports/parsing outside the repo and outside git; commit by explicit path; no merge, no push; previous 71542 pin left read-only for rollback.

---

## Bottom line

**Gate X overall: PASS, with one open owner sign-off (the EXPLICIT register) — not an unconditional green, and not a FAIL.**

| Gate item | Verdict | One-line evidence |
|---|---|---|
| 1. DBCache diff gate | **EXPLAINABLE** for `BroadcastText` + **no new large cluster** vs the 71542 local; **28,352 EXPLICIT operations** (56,287 entries) across 29 tables enumerated per record for owner acceptance | `BroadcastText`: 157/157 distinct (record, push) operations are exact matches in the wago index (306 entries, all exact; 149 duplicate pairs). Sweep vs the local cache: 53/55 large-cluster tables have comparable operation counts; the only material gap is `CreatureImmunities` (171 vs 43, 160/171 outside the index range). The 28,352 EXPLICIT operations are dominated by 10 tables the 371-table index does not cover at all (28,220 operations, 99.5%) plus 132 across 19 other tables — index-coverage gaps, flagged per record, not waved through. |
| 2. Base-source resolution | **RESOLVED BY ACCEPTANCE** (option 2; base-only rejected) | No full 71619 CASC/DB2 base is obtainable through the keyless paths: the CDN base export and the wago.tools CASC blob for FDID 1140089 (1,910,498 B) are both `WOWSTATIC_1_60_1_70399`-stamped. Recommend accepting the DBCache-filled full export (sha `04421923…`) as golden with Spell IDs `308853`, `464808`, `464847` documented absent-by-design (present in both wago CSVs, absent from all four exports, zero DBCache entries). Base-only is ~620 `Spell` / ~67 `Item` / ~63 `ItemSparse` / ~3 `ItemModifiedAppearance` short and missing 79 union icon FDIDs. |
| 3. Blast-radius re-check | **PASS** | Full-vs-full re-run: 0 item-model pairs / 0 items / 0 mesh FDIDs / 0 icon FDIDs. Chain = 7,144 items → 4,839 FDIDs / 45,001 rows on both exports; icon sets 3,436 / 1,304 / 2,490 / union 4,539 / incl-appearance 4,781, identical. `7,144/4,839` is reproducible; `16,869/4,844` is the same query **without** the `ModelResourcesID <> 0` filter (9,725 sentinel-only items, 5 sentinel FDIDs), also identical on both exports. |

The re-pin itself remains cheap (~28 s warm, ~158 MB full export, 1,161 tables, 0 failed). The gate is about data fidelity: the as-shipped 71619 full export is fit for a **gated** adoption, with the EXPLICIT register in §2.6 recorded and signed off by the owner, and with the residues in §2.7 / §3.4.

---

## 0. Build pin and provenance frame

```
product=wowf  build=1.60.1.71619 (71619)  locale=enUS  install=_forever_  interface=16001 (WOW_PROJECT_CAMELOT=18)
BuildConfig=2544a6cbf19971cf97258bcc87b3285c  CDNConfig=3a7c581f9d4f0c94f5a827e378f3dfc1  ProductConfig=0d21f2f209a32c57f8c9b838cb35fd0a
build=1.60.1.71542 (71542)  locale=enUS  install=_forever_  interface=16001
BuildConfig=8974db196b2e67b4609f41ce1a88f552  CDNConfig=923911cd4be5bfb5bda70fb7d1faef6d (client of record; wago `8044126c…` recorded as outlier/alias per report §2)
```

Both builds are modern retail-derived (`camelot`), **not** the 1.12 protocol. No PTR/beta (`wow_classic_beta` 1.60.2.71567) or other product is mixed in.

This run re-hashed every input and reproduced every count from the artifacts; nothing below is taken on trust from the report. Report §1–§9 were read first and were not edited.

---

## 1. Inputs, method, reproduction

### 1.1 Artifacts used (all hashes recomputed in this run)

| Artifact | Path | Size | sha256 |
|---|---|---:|---|
| Named 71542 pin (base + local DBCache) | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` | 156,950,528 B | `102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42` |
| Base-only 71542 (44-byte empty DBCache) | `/home/ian/notthott-data/repin-71542/base/wowf-1.60.1.71542.sqlite` | 147,800,064 B | `d76c137578be313313621b1ac957eca8b98637807e6e85cae6945adc9b22b0e3` |
| Base-only 71619 (CDN) | `/home/ian/notthott-data/repin-71619/base/wowf-1.60.1.71619-cdn.sqlite` | 147,988,480 B | `383b67f8506dace56be86f36da2963cb0c28aa4f6678d4599b9c5bb056cb4197` |
| Full 71619 (CDN base + Raidbots DBCache) | `/home/ian/notthott-data/repin-71619/hotfix/wowf-1.60.1.71619-cdn.sqlite` | 159,449,088 B | `0442192396e495e1c41a140e241d8f3c7d759662130ebd1caa0c329ff26a6849` |
| DBCache 71619 (Raidbots `forever` alias) | `/home/ian/notthott-data/repin-71619/DBCache-71619.bin` | 18,548,297 B | `e868ff18ac4a18f05fea366e01ce046a4778e62b4412f27c0c342b035add764b` |
| DBCache 71542 (local client capture) | `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Cache/ADB/enUS/DBCache.bin` | 11,194,886 B | `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf` |
| DBCache 71542 (Raidbots, fetched this run) | `/home/ian/notthott-data/repin-71542/DBCache-71542-raidbots.bin` | 23,572,638 B | `c6a1e743bd7f56c4257090295c48f82225c1dd0262171817f2db9549c7e600a3` |
| wago 71619 hotfix index | `/tmp/hotfixes_71619.csv` | 3,522,186 B | `2cc308384ec51fc41bea3d3d2f2079427e73bcdc4d19f349f601362041a612c7` |
| wago 71619 `Spell` CSV | `/tmp/spell_1.60.1.71619.csv` | 2,292,636 B | `2ccd88f537d952fa57a03c1d4d6e629b6aaacc219e4c63db63aeda40514b676d` |
| wago 71542 `Spell` CSV | `/tmp/spell_1.60.1.71542.csv` | 2,291,201 B | `6838107a915053b4c1595f7b4ba83ab92efe9170ee106b83cfa39a0d2ce0e731` |
| wago.tools CASC blob FDID 1140089 @71619 (fetched this run) | `/tmp/spell71619b.bin` | 1,910,498 B | not pinned in report; `WDC5`, stamp `WOWSTATIC_1_60_1_70399` |

The 71542 Raidbots fetch: HTTP 200, last-modified 2026-12-22 20:38:49 UTC, etag `8b5621e9fd20ab38bad78699e18bcbfb`, size/sha match report §1.3 (`c6a1e743…`, 381,605 entries).

### 1.2 Method (owner ruling)

- **Reference:** the wago 71619 hotfix index — 100,390 data rows, 371 tables, 83,272 distinct `(Tablename, Object_ID)` pairs, pushes 112,414–115,252. It is a record/push index, not values and not status.
- **Unit of analysis:** the DBCache is counted at three levels, because the file is duplicate-heavy:
  - **entry** — one physical entry in the file (225,383 for 71619);
  - **distinct operation** — one `(table, record_id, push)` triple (110,315);
  - **distinct record** — one `(table, record_id)` (98,824).
  109,429 triples carry more than one entry (109,305 ×2, 83 ×48, 24 ×46, 17 ×47, 886 ×1); the typical cache entry is a duplicate of its triple. The index validates the **operation** (record + push), so the triple level is the primary unit; entry-level counts are reported for reconciliation with the export's `_hotfixes` log.
- **Classification of every 71619 operation:**
  - `EXPLAINED_EXACT` — the index has the same `(table, record, push)`;
  - `EXPLAINED_RECORD` — the index has the record but not this push (6 entries / 5 triples);
  - `OUTSIDE_INDEX_RANGE` — push > 115,252, beyond the index's published coverage;
  - `NO_PUSH_ATTRIBUTION` — push `0xFFFFFFFF` sentinel;
  - `NOT_IN_INDEX` — push ≤ 115,252 and the record is not in the index at all → **EXPLICIT**.
- **Control:** the 71542 local client DBCache (`5408a3ff…`, 172,569 entries) for the "did the 71542 build have this cluster?" sweep. The 71542 Raidbots cache (`c6a1e743…`, 381,605 entries) is retained as secondary corroboration only; under the owner's ruling the local capture is the control.
- **What the index cannot do:** validate values, validate status (revert vs ignore), or cover pushes > 115,252 / tables absent from its 371. Those residues are explicit, not inferred.
- **Authority hierarchy:** this run is tier-1 (third-party index + Raidbots snapshot). When the local client patches to 71619 and logs in, the first-party capture is ORACLE tier-0 and supersedes it; Raidbots remains pinned fallback.

### 1.3 Reproduction (read-only)

```
python3 dbcache_stats.py <DBCache.bin> <export.sqlite> <out.json>     # per-table status/entry counts
python3 gatex_item1_full.py                                          # cache inventory + BroadcastText + 78-entry cluster set
python3 gatex_item1b.py                                             # per-table wago-index coverage (entry level)
python3 gatex_item1_index.py                                         # owner-ruling classification + EXPLICIT register CSV
python3 gatex_item3_chain.py                                         # chain variants (filtered / sentinel-inclusive)
python3 gatex_item3_icons.py                                         # icon sets + full-vs-full set diffs
```

The two exports are opened with `sqlite3 ... ?mode=ro`; no export was modified. The EXPLICIT per-record register is written outside git to `/home/ian/notthott-data/repin-71619/gatex-explicit-records.csv` (56,287 entry-level rows; the triple-level set is 28,352).

---

## 2. Gate item 1 — DBCache diff gate (owner-ruling method)

### 2.1 What the caches contain, at three levels

| Cache | Build | Entries | Distinct operations (table, record, push) | Distinct records | Distinct pushes | Max real push | Sentinel-push entries |
|---|---|---:|---:|---:|---:|---:|---:|
| Raidbots 71619 (`e868ff18…`) | 71619 | 225,383 | 110,315 | 98,824 | 7,131 | 17,069,085 | 5,899 |
| Local client 71542 (`5408a3ff…`) | 71542 | 172,569 | — | 97,871 | 7,080 | 17,069,085 | 63,794 |
| Raidbots 71542 (`c6a1e743…`) | 71542 | 381,605 | — | 98,774 | 7,104 | 17,069,085 | 161,664 |

Status totals (entries by status byte): 71619 `{1: 105,126, 2: 26,824, 3: 86,248, 4: 7,185}`; 71542 local `{1: 52,442, 2: 13,415, 3: 87,115, 4: 19,597}`; 71542 Raidbots `{1: 105,210, 2: 26,770, 3: 86,676, 4: 162,949}`.

**Duplicate-entry finding:** 109,429 of the 110,315 distinct operations carry more than one physical entry (109,305 ×2, 83 ×48, 24 ×46, 17 ×47); 886 carry exactly one. The 225,383-entry file is therefore ~2.04× the 110,315-operation set, not a 1.13× expansion. The export's `_hotfixes` log (225,310 rows) mirrors the entry-level duplicates; the report's note about duplicates is confirmed, and the 73-entry gap is the unmapped `C842493A` hash (§2.7).

### 2.2 Classification of the 71619 DBCache against the wago index

**Entry level (225,383):**

| Classification | Entries | Share |
|---|---:|---:|
| `EXPLAINED_EXACT` | 92,684 | 41.1% |
| `EXPLAINED_RECORD` | 6 | 0.003% |
| `OUTSIDE_INDEX_RANGE` (push > 115,252) | 70,507 | 31.3% |
| `NO_PUSH_ATTRIBUTION` (sentinel) | 5,899 | 2.6% |
| `NOT_IN_INDEX` → **EXPLICIT** | 56,287 | 25.0% |
| **Total** | **225,383** | 100% |

**Operation level (110,315 distinct triples):**

| Classification | Triples | Share |
|---|---:|---:|
| `EXPLAINED_EXACT` | 46,566 | 42.2% |
| `EXPLAINED_RECORD` | 5 | 0.005% |
| `OUTSIDE_INDEX_RANGE` | 35,262 | 31.9% |
| `NO_PUSH_ATTRIBUTION` | 130 | 0.1% |
| `NOT_IN_INDEX` → **EXPLICIT** | 28,352 | 25.7% |
| **Total** | **110,315** | 100% |

The two levels differ only by duplicate entries; the classification logic is identical. `EXPLAINED_EXACT + EXPLAINED_RECORD` = 92,690 entries / 46,571 triples are touched by an index row; `OUTSIDE_INDEX_RANGE` + `NO_PUSH_ATTRIBUTION` = 76,406 / 35,392 are outside the index's push coverage by construction; `NOT_IN_INDEX` = 56,287 / 28,352 are the EXPLICIT register.

### 2.3 `BroadcastText` — 173-row removal, index-validated

**Entry-level counts (raw DBCache, cross-checked to the export's `_hotfixes`/`_tables`):**

| Status / action | 71619 Raidbots | 71542 local | 71542 Raidbots |
|---|---|---:|---:|
| status 1 — upsert | 22 | 193 | 150 |
| status 1 — ignored | 74 | 0 | 0 |
| status 3 — revert | 135 | 82 | 159 |
| status 3 — ignored | 75 | 0 | 0 |
| **Entries** | **306** | **275** | **309** |
| **Distinct operations (record, push)** | **157** | 275 | 159 |
| **Distinct records** | **157** | 275 | 159 |

The 71619 `_hotfixes` rows for `BroadcastText` are exactly 22 upsert / 135 revert / 75 ignored (status 3) / 74 ignored (status 1); the export's `_tables` row is `base_rows=12, upserts=22, deletes=0, reverts=135`. The 71542 pin is `base_rows=12, upserts=193, deletes=0, reverts=82`, with 193 status-1 and 82 status-3 `_hotfixes` rows.

**Index validation (the owner's test — do the pushes actually touch those records?):**

- wago 71619 index: **207** `BROADCASTTEXT` rows, **176** distinct `(Object_ID, PushID)` pairs, 165 distinct `Object_ID`s, 21 pushes, range **112708–115139** — the same push range as the DBCache entries.
- DBCache `BroadcastText`: **157 distinct (record, push) operations**, all **157/157 exact matches** in the index. Zero operations outside the index.
- 306 entries collapse to 157 operations: 149 operations carry two entries (72 with status 3+3, 58 with 1+3, 19 with 1+1), 8 carry one. The duplicates are cache entries, not additional operations.
- 8 index rows correspond to operations with no DBCache entry (index-only records).

So every revert/ignore/upsert operation the 71619 cache performs on `BroadcastText` is an index-exact touched record. The 173-row removal is explained at the operation level: the cache carries 22 `BroadcastText` upserts vs 193 in the 71542 local cache, and the 135 reverts / 149 ignores are status entries on those 157 touched operations.

**Why the row count moves (arithmetic closure):**

- 71542 pin: base 12 + 193 upserts = **205** rows; the 82 reverts restore values and do not add or remove rows.
- 71619 full: base 12 + 22 upserts = **34** rows; the 135 reverts / 149 ignores are status entries on the 157 touched operations and do not add rows.
- Full-vs-full diff: 205 → 34 = **173 removed / 2 added / 0 changed**. The two caches share 20 `BroadcastText` upserts; the 71542 local cache has 173 upserts the 71619 cache lacks, and the 71619 cache has 2 new ones (20 + 173 = 193; 20 + 2 = 22).
- 157 touched operations − 34 present rows = 123 operations that are revert/ignore-only and absent from the 70399-stamped base.

**Verdict for `BroadcastText`: EXPLAINABLE.** Operation-level index corroboration is 157/157 exact; the row delta is fully accounted for by 193 → 22 upserts (171) plus 2 new upserts, with the base 12 unchanged on both sides. The remaining caveat is evidentiary, not arithmetic: the index validates that the records/pushes were touched, not the values or the correctness of each revert/ignore.

### 2.4 Sweep of all tables: revert/ignore clusters vs the 71542 local cache

**Rule:** a large cluster = ≥100 distinct operations with status 1 or 3 in the 71619 cache. **55 tables** qualify at operation level (**78** if counted by physical entries — the difference is the duplicate-entry effect, not a data difference).

**Control:** the 71542 local client cache. At operation level the local cache's i+r counts are comparable to 71619 for 53/55 tables; the two exceptions are `CreatureImmunities` (171 vs 43, with 160/171 operations outside the index range) and `SpellPower` (101 vs 99, effectively equal). The 25 "new clusters" seen at entry level in the earlier pass were an artifact of counting duplicate entries: the 71619 file carries ~2 entries per operation, the local capture does not. At operation level there is **no new large cluster**.

**Full 55-table sweep** (operation-level; EXACT/RECORD/NOT_IN_INDEX/OUTSIDE/SENTINEL are distinct operations):

| # | Table | 71619 i+r ops | 71619 i+r entries | 71542 local i+r | local <100 | EXACT | RECORD | NOT_IN_INDEX | OUTSIDE | SENTINEL |
|---:|---|---:|---:|---:|:---:|---:|---:|---:|---:|---:|
| 1 | TransmogHoliday | 10,641 | 21,211 | 10,632 |  | 0 | 0 | 4,806 | 5,836 | 0 |
| 2 | ModifiedCraftingItem | 10,641 | 21,211 | 10,632 |  | 0 | 0 | 4,806 | 5,836 | 0 |
| 3 | TradeSkillItem | 10,640 | 21,209 | 10,631 |  | 0 | 0 | 4,805 | 5,836 | 0 |
| 4 | ItemSearchName | 10,638 | 21,205 | 10,629 |  | 0 | 0 | 4,803 | 5,836 | 0 |
| 5 | ItemSparse | 10,633 | 21,195 | 54,674 |  | 0 | 0 | 4,801 | 5,836 | 0 |
| 6 | Item | 10,633 | 21,195 | 10,625 |  | 4,800 | 1 | 0 | 5,836 | 0 |
| 7 | CreatureDifficulty | 2,851 | 5,470 | 2,640 |  | 2,854 | 0 | 0 | 0 | 0 |
| 8 | SpellMisc | 2,442 | 4,878 | 2,457 |  | 2,460 | 0 | 1 | 0 | 0 |
| 9 | SpellName | 2,020 | 4,019 | 1,979 |  | 0 | 0 | 2,116 | 13 | 0 |
| 10 | Spell | 2,020 | 4,019 | 1,979 |  | 2,115 | 0 | 1 | 13 | 0 |
| 11 | SpellEffect | 1,960 | 3,862 | 1,818 |  | 1,995 | 0 | 34 | 15 | 0 |
| 12 | CurvePoint | 1,804 | 3,608 | 1,807 |  | 1,957 | 0 | 0 | 0 | 0 |
| 13 | QuestV2CliTask | 1,583 | 3,163 | 1,582 |  | 0 | 0 | 1,583 | 0 | 0 |
| 14 | QuestV2 | 1,564 | 3,125 | 1,563 |  | 1,564 | 0 | 0 | 0 | 0 |
| 15 | PlayerExpectedStat | 1,107 | 2,214 | 1,107 |  | 1,107 | 0 | 0 | 0 | 0 |
| 16 | QuestPOIPoint | 1,008 | 2,016 | 1,008 |  | 1,493 | 0 | 0 | 0 | 0 |
| 17 | Curve | 824 | 1,648 | 825 |  | 832 | 0 | 0 | 0 | 0 |
| 18 | NamesReserved | 703 | 1,406 | 703 |  | 4,007 | 0 | 0 | 0 | 0 |
| 19 | LightDataGlobalVolumeFog | 654 | 1,308 | 654 |  | 749 | 0 | 0 | 0 | 0 |
| 20 | SpellActionBarPref | 630 | 1,260 | 630 |  | 637 | 0 | 0 | 0 | 0 |
| 21 | SpellScript | 550 | 1,089 | 544 |  | 570 | 1 | 1 | 2 | 0 |
| 22 | Creature | 468 | 932 | 469 |  | 469 | 0 | 0 | 0 | 0 |
| 23 | CooldownSetSpell | 435 | 831 | 396 |  | 455 | 0 | 0 | 0 | 0 |
| 24 | CreatureDifficultyTreasure | 418 | 830 | 418 |  | 490 | 0 | 0 | 0 | 0 |
| 25 | SoundKitEntry | 361 | 722 | 361 |  | 1,079 | 0 | 0 | 0 | 0 |
| 26 | QuestPOIBlob | 348 | 696 | 348 |  | 422 | 0 | 0 | 0 | 0 |
| 27 | ItemAppearance | 330 | 660 | 330 |  | 344 | 0 | 0 | 0 | 0 |
| 28 | TaxiPathNode | 309 | 618 | 309 |  | 356 | 0 | 0 | 0 | 0 |
| 29 | SpellVisualKitEffect | 289 | 578 | 289 |  | 339 | 0 | 0 | 0 | 0 |
| 30 | ItemModifiedAppearance | 284 | 568 | 284 |  | 284 | 0 | 0 | 0 | 0 |
| 31 | LightData | 274 | 548 | 274 |  | 274 | 0 | 0 | 0 | 0 |
| 32 | NamesProfanity | 267 | 534 | 267 |  | 6,862 | 0 | 0 | 0 | 0 |
| 33 | PlayerCondition | 262 | 522 | 259 |  | 264 | 0 | 0 | 0 | 0 |
| 34 | SpellXSpellVisual | 232 | 464 | 226 |  | 256 | 0 | 0 | 0 | 0 |
| 35 | SpellReagents | 227 | 454 | 227 |  | 227 | 0 | 0 | 0 | 0 |
| 36 | GameObjects | 224 | 445 | 222 |  | 225 | 0 | 0 | 0 | 0 |
| 37 | SpellCategories | 213 | 426 | 204 |  | 233 | 0 | 0 | 0 | 0 |
| 38 | SpellVisualEvent | 213 | 426 | 213 |  | 232 | 0 | 0 | 0 | 0 |
| 39 | WMOAreaTable | 184 | 368 | 184 |  | 184 | 0 | 0 | 0 | 0 |
| 40 | SpellVisualKitModelAttach | 182 | 364 | 182 |  | 216 | 0 | 0 | 0 | 0 |
| 41 | CreatureImmunities | 171 | 342 | 43 | YES | 12 | 0 | 0 | 160 | 0 |
| 42 | GlobalStrings | 167 | 333 | 164 |  | 167 | 0 | 0 | 0 | 0 |
| 43 | **BroadcastText** | **157** | **306** | **275** |  | **157** | 0 | 0 | 0 | 0 |
| 44 | ItemDisplayInfo | 154 | 308 | 154 |  | 168 | 0 | 0 | 0 | 0 |
| 45 | ItemDisplayInfoMaterialRes | 151 | 302 | 151 |  | 167 | 0 | 0 | 0 | 0 |
| 46 | TraitNodeGroupXTraitNode | 141 | 282 | 141 |  | 301 | 0 | 0 | 0 | 0 |
| 47 | SpellVisualKit | 133 | 266 | 133 |  | 134 | 0 | 0 | 0 | 0 |
| 48 | SpellLevels | 125 | 250 | 117 |  | 129 | 0 | 0 | 0 | 0 |
| 49 | SpellAuraOptions | 114 | 228 | 110 |  | 282 | 0 | 0 | 11 | 0 |
| 50 | SpellClassOptions | 113 | 225 | 107 |  | 125 | 0 | 1 | 0 | 0 |
| 51 | SpellTargetRestrictions | 110 | 219 | 109 |  | 333 | 0 | 0 | 13 | 0 |
| 52 | SpellVisual | 104 | 208 | 104 |  | 104 | 0 | 0 | 0 | 0 |
| 53 | CriteriaTree | 103 | 206 | 103 |  | 115 | 0 | 0 | 0 | 0 |
| 54 | SpellPower | 101 | 202 | 99 | YES | 139 | 0 | 0 | 0 | 0 |
| 55 | ExpectedStat | 100 | 200 | 100 |  | 100 | 0 | 0 | 0 | 0 |

**Reading the sweep:**

- 43 of the 55 tables have **zero** EXPLICIT operations; their i+r volume is either exact or outside the index range by construction.
- 12 of the 55 carry EXPLICIT operations, totaling **27,758** (all operations, including a handful of status 2/4 entries in the big tables): the seven zero-index tables (`ModifiedCraftingItem` 4,806, `TransmogHoliday` 4,806, `TradeSkillItem` 4,805, `ItemSearchName` 4,803, `ItemSparse` 4,801, `SpellName` 2,116, `QuestV2CliTask` 1,583) plus `SpellEffect` 34, `SpellMisc` 1, `Spell` 1, `SpellScript` 1, `SpellClassOptions` 1. `WaypointSafeLocs` (77) sits outside the 55.
- 17 tables below the 100-operation threshold carry a further **594** EXPLICIT operations: `ItemModifiedAppearanceExtra` 284, `SpellPowerDifficulty` 139, `WaypointSafeLocs` 77, `UNKNOWN_C842493A` 37, `OccluderLocation` 14, `OccluderNode` 14, `SkillLineAbility` 7, `Lock` 5, `TactKeyLookup` 3, `TactKey` 3, `ItemBonusListWarforgeLevelDelta` 2, `ItemBonusListLevelDelta` 2, `Occluder` 2, `SpellScriptText` 2, `SpellItemEnchantment` 1, `SpellEquippedItems` 1, `SpellLabel` 1.
- **Total EXPLICIT register: 28,352 operations across 29 tables** (56,287 physical entries). 12 of the 55-table set contribute 27,758; the other 17 tables contribute 594.
- **Ten tables have zero rows in the 371-table index:** `TransmogHoliday`, `ModifiedCraftingItem`, `TradeSkillItem`, `ItemSearchName`, `ItemSparse`, `SpellName`, `QuestV2CliTask`, `WaypointSafeLocs`, `ItemModifiedAppearanceExtra`, `SpellPowerDifficulty`. Their EXPLICIT operations (28,220 of the 28,352) are a table-level index-coverage gap, not per-record anomalies; they are still flagged per record per the owner's rule.
- Beyond those ten index-absent tables, the remaining **132** operations are scattered across 19 tables: `UNKNOWN_C842493A` 37, `OccluderLocation`/`OccluderNode` 28, `SkillLineAbility` 7, `Lock` 5, `TactKey*` 6, `ItemBonusList*` 4, `SpellScriptText` 2, and single digits. These are record-level index gaps in tables the index otherwise covers.

**Verdict for the sweep:** no new large cluster vs the 71542 local cache at operation level; the explicit register is an index-coverage artifact concentrated in 10 index-absent tables (28,220 operations), with 132 scattered record-level gaps across 19 other tables. It is flagged EXPLICIT per record and marked for owner acceptance — not waved through.

### 2.5 The EXPLICIT register (per record, outside git)

Every `NOT_IN_INDEX` operation is named in:

- `/home/ian/notthott-data/repin-71619/gatex-explicit-records.csv` — 56,287 entry-level rows (`table_name, record_id, push_id, status, classification=NOT_IN_INDEX`), sorted by table/record/push.
- The operation-level set is 28,352 rows; the entry-level file is the same set expanded by the cache's duplicate entries.

The register is the owner-acceptance artifact. It contains counts/IDs only; no Blizzard data was added to git, and the heavy file stays outside the repo per house rules. The doc names every table and its count; the CSV names every record.

### 2.6 Residues and limitations recorded with the gate

1. **Index scope:** 371 tables / 100,390 rows / 83,272 distinct records / pushes 112,414–115,252 only; no values, no status. It validates what was touched, not what the value is or whether a revert is correct.
2. **Ten index-absent tables** (listed in §2.4) account for 27,758 of the 28,352 EXPLICIT operations; the remaining 594 are scattered record-level gaps.
3. **`UNKNOWN_C842493A`:** 73 entries (37 status 1, 36 status 3) under a table hash not in the 1,161-table defs snapshot — the entire 225,383 → 225,310 gap between the raw cache and the export's `_hotfixes` log. Name unresolved from the pinned artifacts; flagged for the re-pin card (defs snapshot may lag the build).
4. **Sentinel-push entries:** 5,899 in 71619 (130 operations), 63,794 in the 71542 local, 161,664 in the 71542 Raidbots — not attributable to any push.
5. **Duplicate entries:** 109,429 operations carry >1 physical entry; entry-level counts (225,383) exceed operation counts (110,315). Any consumer must pick one unit and say which.
6. **The 71542 local cache is a per-realm capture** (172,569 entries), not a superset of the 71542 Raidbots cache (381,605); it is a coverage-limited control, and its own push sentinel count (63,794) is high.
7. **DBCache verification status is unpublished** for the Raidbots files; they are third-party snapshots, not per-realm captures, and may include pushes newer than the build. The first-party capture, when the client patches to 71619, is ORACLE tier-0 and supersedes this run.
8. **The index cannot validate values**; a value-level verification remains open until the first-party capture (or another value-bearing source) is available.

### 2.7 Item 1 verdict

**EXPLAINABLE for `BroadcastText` (157/157 operations index-exact; 173-row removal closed by 193 → 22 upserts) and no new large cluster vs the 71542 local at operation level (53/55 tables comparable; `CreatureImmunities` 171 vs 43 is the only material gap and is 160/171 outside-index-range).**

**28,352 EXPLICIT operations (56,287 entries) across 29 tables are flagged, named per record in `gatex-explicit-records.csv`, and marked for owner acceptance** — dominated by 10 tables the 371-table index does not cover (28,220 operations), plus 132 scattered record-level gaps across 19 other tables. Per the owner's rule this is a required sign-off, not a reason to fail the gate: nothing was waved through, and every unexplained operation is enumerated.

---

## 3. Gate item 2 — Base-source resolution

### 3.1 What was attempted, and what the base actually is

| Source | Spell | Item | ItemSparse | ItemModifiedAppearance | Stamp |
|---|---:|---:|---:|---:|---|
| 71619 CDN base export | 32,576 | 32,013 | 19,407 | 16,914 | `WOWSTATIC_1_60_1_70399` |
| 71619 full export (base + DBCache) | 33,197 | 32,080 | 25,305 | 16,917 | — |
| wago 71619 `Spell` CSV | 33,199 | — | — | — | — |
| 71542 base-only export | 32,566 | 32,013 | 19,407 | 16,914 | `WOWSTATIC_1_60_1_70399` |
| 71542 pin (base + local DBCache) | 33,188 | 32,080 | 25,300 | 16,917 | — |

Gaps (full − base): `Spell` +621, `Item` +67, `ItemSparse` +63, `ItemModifiedAppearance` +3. The export's own `_tables.base_rows` for 71619 `Spell` is 33,196, i.e. the hotfix export's base layer carries 620 more `Spell` rows than the standalone CDN base export (32,576); the full export is that base plus one DBCache-added ID (`1337545`).

**Attempt to obtain a full 71619 CASC/DB2 base:** the wago.tools CASC endpoint was queried for FDID `1140089` (`Spell.db2`) at `1.60.1.71619`. The first attempt returned HTTP 525 (Cloudflare); a retry returned **1,910,498 B, `WDC5`, stamped `WOWSTATIC_1_60_1_70399`** — the same 70399 static build as the CDN base. So the keyless CASC route does not yield a 71619-native base either; the 70399 stamp is on both sides. (The report's 71542 fetch of the same FDID was 1,909,898 B / 32,566 rows / same stamp.)

**Conclusion for item 2, option A:** not achievable with the pinned keyless sources. There is no full 71619 CASC/DB2 base that is not 70399-stamped in hand, and none is obtainable through the CDN or the wago.tools CASC FDID endpoint as of 2026-12-23.

### 3.2 The three unrecoverable `Spell` IDs

| ID | wago 71542 CSV | wago 71619 CSV | 71542 base | 71542 pin | 71619 base | 71619 full | DBCache 71619 entries |
|---|---:|---:|---:|---:|---:|---:|---:|
| `308853` | yes | yes | no | no | no | no | 0 |
| `464808` | yes | yes | no | no | no | no | 0 |
| `464847` | yes | yes | no | no | no | no | 0 |

- All three are present in both wago CSVs (33,189 and 33,199 data rows respectively) and absent from every export layer, including the DBCache-filled full export.
- Zero DBCache entries exist for any of the three IDs under the `Spell` table hash (`E111669E`) in the 71619 cache.
- `1337545` (the one DBCache-added `Spell` ID in 71619) is in the full export, absent from the base, and absent from the wago 71619 CSV — as expected for a cache-only row.
- `1336600` / `1336640` are in the 71542 pin and the 71619 base/full, absent from the 71542 base.

**Arithmetic closure (the canary):**

- 71542: wago 33,189 − 3 base-source IDs + 2 DBCache-added IDs (`1336600`, `1336640`) = **33,188** (pin). ✓
- 71619: wago 33,199 − 3 base-source IDs + 1 DBCache-added ID (`1337545`) = **33,197** (full). ✓
- True build delta in the wago CSVs: 33,199 − 33,189 = **+10 IDs** (`1336600`, `1336640`, `1337177`, `1337178`, `1337215`, `1337225`, `1337226`, `1337371`, `1337373`, `1337374`). Two (`1336600`, `1336640`) are already in the 71542 pin via the local DBCache; the other eight are new to 71619. The full 71619 export adds those eight plus `1337545` = **+9 net** over the pin (33,197 − 33,188), with 0 changed IDs and 0 removals. ✓

The three IDs are the residue of the 70399-stamp / base-source gap, not build drift.

### 3.3 Other gaps and the 79-icon FDID difference

- `Item` 32,013 → 32,080 (+67); `ItemSparse` 19,407 → 25,305 (+63); `ItemModifiedAppearance` 16,914 → 16,917 (+3); `AreaTable` 1,404 → 1,421 (+17). `ModelFileData` 121,134 and `CreatureModelData` 1,199 are unchanged.
- Icon union (re-derived from each export, see §4.2): base-only 4,460 vs full 4,539 = **79** union FDIDs missing from the base (14 item / 81 spell, 16 overlap). Base 71542 and base 71619 are identical at 4,460, so this is base composition, not build drift.
- The 71619 full export's `Spell` base layer (`_tables.base_rows` 33,196) is 620 rows above the standalone CDN base export (32,576); the full adds `1337545` (33,197). The 3 IDs are in neither.

### 3.4 Recommendation (option 2, explicitly)

**Accept the DBCache-filled full 71619 export (sha `04421923…`, 159,449,088 B) as the golden 71619 source**, with these recorded in the re-pin card and the pin label:

1. `build=1.60.1.71619 locale=enUS layer=base+hotfix(DBCache e868ff18…) source=<wago/CDN base + Raidbots DBCache>@04421923… retrieved=2026-12-23 tool=forever-db v0.2.0`.
2. `Spell` = 33,197 = wago 33,199 − 3 base-source IDs (`308853`, `464808`, `464847`) + `1337545`; the three IDs are **absent-by-design** (no DBCache entry, absent from both 70399-stamped base layers). Any consumer that needs those IDs must treat them as a documented source gap, not a regression.
3. Base-only 71619 export is **never** promoted to golden: it is missing ~620 `Spell`, ~67 `Item`, ~63 `ItemSparse`, ~3 `ItemModifiedAppearance` rows and 79 union icon FDIDs.
4. The 70399 stamp is recorded as a base-source limitation, not as a build fingerprint of 71619.
5. The 73-entry `C842493A` residue, the 5,899 sentinel-push entries, and the 28,352-operation EXPLICIT register are recorded with the counts in §2.6/§2.7.

**Item 2 verdict: RESOLVED BY ACCEPTANCE (option 2).** Option A (obtain a full non-70399 base) was attempted and is not available through the pinned keyless sources; option B is recommended and is arithmetically closed.

---

## 4. Gate item 3 — Blast-radius re-check on the gated export

### 4.1 Item-model chain (full-vs-full)

Chain (unchanged from the brief/report): `ItemModifiedAppearance → ItemAppearance.ID → ItemDisplayInfo.ID → ItemDisplayInfo.ModelResourcesID_0/_1 → ModelFileData.ModelResourcesID → ModelFileData.FileDataID`, excluding `ModelResourcesID = 0`.

| Export | Items | Mesh FDIDs | Rows |
|---|---:|---:|---:|
| 71542 pin (102cabc0…) | 7,144 | 4,839 | 45,001 |
| 71619 full (04421923…) | 7,144 | 4,839 | 45,001 |

**Set-level diff (not just counts):** FDID set — 0 only-in-pin, 0 only-in-71619, 4,839 common. Item set — 0 / 0 / 7,144 common.

**Base-only composition effect (not a build change):** 71542 base → 71619 base gives 7,141 items / 4,838 FDIDs (both bases), while the pin → 71619 full gives 7,144 / 4,839. The DBCache restores the 3 items / 1 FDID that the CDN base lacks; the as-shipped layer is unchanged.

### 4.2 Icon union (full-vs-full)

Derivations exactly as `build_sidecar.py`: `Item.IconFileDataID`, `ItemAppearance.DefaultIconFileDataID`, `SpellMisc.SpellIconFileDataID` (all `<> 0`).

| Set | 71542 pin | 71619 full | only-pin | only-71619 | common |
|---|---:|---:|---:|---:|---:|
| Item icons | 3,436 | 3,436 | 0 | 0 | 3,436 |
| Item-appearance icons | 1,304 | 1,304 | 0 | 0 | 1,304 |
| Spell icons | 2,490 | 2,490 | 0 | 0 | 2,490 |
| Item+spell union | 4,539 | 4,539 | 0 | 0 | 4,539 |
| Incl. item-appearance | 4,781 | 4,781 | 0 | 0 | 4,781 |

**Base-only:** both bases give 3,422 / 1,304 / 2,409 / union 4,460 / incl-appearance 4,704 — identical to each other, and 79 union FDIDs below the full exports (the DBCache restores them).

### 4.3 Resolving 7,144/4,839 vs 16,869/4,844 (report §9.5 / t_413a6b35)

Both numbers are the **same query**; they differ by one predicate.

| Query | 71542 pin | 71619 full |
|---|---:|---:|
| With `where m.ModelResourcesID <> 0` (brief's documented chain) | **7,144 items / 4,839 FDIDs** | **7,144 / 4,839** |
| Without the zero-sentinel filter | **16,869 / 4,844** | **16,869 / 4,844** |

- The unfiltered variant adds **9,725 items** whose only `ModelResourcesID` is the zero sentinel and **5 FDIDs** reached through that sentinel (the brief's trap: item 19019 returns 5 sentinel FDIDs under a naive `ModelResourcesID = 0` join).
- The filtered variant's per-item FDID buckets sum to exactly 7,144 (4,630 items with 1 FDID, 1,263 with 2, 2 with 3, 3 with 4, 1 with 16, 63 with 18, 1,158 with 31, 16 with 32, 7 with 33, 1 with 36).
- `ItemModifiedAppearance → ItemAppearance → ItemDisplayInfo` alone yields 16,895 distinct items on both exports; 26 of those have no `ModelFileData` row at all, and the remaining 16,869 include the 9,725 sentinel-only items.
- **Resolution:** `7,144 / 4,839` is the correct mesh count (zero sentinel excluded, as the brief's base-row rule requires). `16,869 / 4,844` is the same measurement with the sentinel included — a definitional artifact, not a competing measurement and not evidence that the brief's number is wrong. The t_413a6b35 comment's 7,144/4,839 is correct as the mesh count and is reproducible on both exports; the report §6.1 statement that it "matches no slice I tried" is itself an artifact of an unfiltered query and should be read as corrected here.
- The brief's own provenance caveat still stands: the 71542 file is the named pin (base + local DBCache), so the brief's "base layer only" label is imprecise; the layer does not change the result, because the 71619 full export produces identical counts.

### 4.4 Item 3 verdict

**PASS.** The gated export's item-model and icon blast radius is zero full-vs-full: 0 pairs / 0 items / 0 mesh FDIDs / 0 icon FDIDs. The only non-zero numbers are base-composition effects (79 icon FDIDs, 1 mesh FDID, 3 items), which the DBCache restores and which are not build changes. The 7,144/4,839 vs 16,869/4,844 question is resolved as a filter difference, documented above.

---

## 5. Overall Gate X verdict and adoption conditions

**Overall: PASS with one open owner sign-off** — the EXPLICIT register in §2.5/§2.7. The three gate items are answered: item 1 EXPLAINABLE for `BroadcastText` with no new large cluster and a complete per-record EXPLICIT register; item 2 RESOLVED BY ACCEPTANCE of the full export with the 3 IDs absent-by-design; item 3 PASS at zero blast radius.

Adoption conditions for any re-pin card (these are constraints, not gate failures):

- **C1 — Golden source:** the DBCache-filled full 71619 export (`04421923…`) only; never the base-only export.
- **C2 — Documented gaps:** `Spell` 33,197 with `308853` / `464808` / `464847` absent-by-design; the 70399 base-stamp limitation; the 73-entry `C842493A` residue; 5,899 sentinel-push entries; 76,406 entries beyond the wago index push range.
- **C3 — EXPLICIT register sign-off:** the 28,352 operations / 56,287 entries in `/home/ian/notthott-data/repin-71619/gatex-explicit-records.csv` are accepted as index-coverage gaps (10 index-absent tables + 594 scattered record-level gaps) or rejected individually; nothing in the register is treated as validated until the owner rules.
- **C4 — Label:** "provisional — DBCache-gated" until the DBCache's verification status is published or a verified 71619 cache is substituted; keep the 71542 pin read-only for rollback. When the local client patches to 71619 and logs in, the first-party capture is ORACLE tier-0 and supersedes this tier-1 validation; Raidbots remains pinned fallback.
- **C5 — Definition discipline:** any consumer of the item-model numbers must state whether the zero sentinel is excluded (7,144 / 4,839) or included (16,869 / 4,844); the mesh count is the filtered one.

What would flip this to FAIL: a non-zero full-vs-full item-model or icon diff; an unexplained ≥100 operation cluster absent from the 71542 local; a full non-70399 71619 base that contradicts the 3-ID closure; a consumer requiring the 3 Spell IDs with no documented source gap; or an EXPLICIT operation that cannot be attributed to an index-coverage gap and is rejected by the owner. None of the first four occurred; the fifth is the open sign-off.

---

## 6. Out of scope

- No re-pin execution, no deploy, no live-server or site change, no card creation, no edits to `docs/evidence/BUILD-REPIN-71542-TO-71619.md` (dated evidence record).
- No world-layer extraction/text/remap (not measured; the DB2 export contains no world meshes/text). This record is counts-only and carries no world-layer text.
- No art extraction/M2/WMO work (`wow-art` owns that).
- No PTR/beta or other products; no legal advice; the removed legal-gate structure is not re-litigated.
- No resolution of the 71542 base-source gap beyond measurement/recommendation (obtaining a full CASC base remains a separate task if the owner wants one).
- No value-level verification of the DBCache (the index is not a values oracle); that waits for the first-party capture or another value-bearing source.

---

## 7. Provenance labels (wow-dev §3)

```
build=1.60.1.71619 locale=enUS layer=base+hotfix(DBCache e868ff18ac4a18f05fea366e01ce046a4778e62b4412f27c0c342b035add764b)
source=https://wago.tools/db2/hotfixes/csv?build=1.60.1.71619@2cc308384ec51fc41bea3d3d2f2079427e73bcdc4d19f349f601362041a612c7
  + https://storage.googleapis.com/raidbots-static/wow/71619/enUS/DBCache.bin@e868ff18ac4a18f05fea366e01ce046a4778e62b4412f27c0c342b035add764b
retrieved=2026-12-23 tool=forever-db v0.2.0 (export) + python3 v9 XFTH reader (forever-db pkg/hotfix/reader.go layout) + sqlite3 3.53

build=1.60.1.71542 locale=enUS layer=base (empty 44-byte DBCache) source=/home/ian/notthott-data/repin-71542/base/wowf-1.60.1.71542.sqlite@d76c137578be313313621b1ac957eca8b98637807e6e85cae6945adc9b22b0e3 retrieved=2026-12-23 tool=forever-db v0.2.0

build=1.60.1.71542 locale=enUS layer=base+local DBCache(5408a3ff…) source=/home/ian/notthott-data/wowf-1.60.1.71542.sqlite@102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42 retrieved=2026-12-22 (export) / 2026-12-23 (validation) tool=forever-db v0.2.0 + sqlite3

build=1.60.1.71542 locale=enUS layer=hotfix(DBCache c6a1e743…, Raidbots 71542) source=https://storage.googleapis.com/raidbots-static/wow/71542/enUS/DBCache.bin@c6a1e743bd7f56c4257090295c48f82225c1dd0262171817f2db9549c7e600a3 retrieved=2026-12-23 tool=python3 v9 XFTH reader

build=1.60.1.71619 locale=enUS layer=hotfix-index source=https://wago.tools/db2/hotfixes/csv?build=1.60.1.71619@2cc308384ec51fc41bea3d3d2f2079427e73bcdc4d19f349f601362041a612c7 retrieved=2026-12-23 tool=csv
build=1.60.1.71619 locale=enUS layer=base(source) source=https://wago.tools/db2/Spell/csv?build=1.60.1.71619@2ccd88f537d952fa57a03c1d4d6e629b6aaacc219e4c63db63aeda40514b676d retrieved=2026-12-23 tool=csv
build=1.60.1.71542 locale=enUS layer=base(source) source=https://wago.tools/db2/Spell/csv?build=1.60.1.71542@6838107a915053b4c1595f7b4ba83ab92efe9170ee106b83cfa39a0d2ce0e731 retrieved=2026-12-23 tool=csv
build=1.60.1.71619 locale=enUS layer=base(CASC blob) source=https://wago.tools/api/casc/1140089?download&version=1.60.1.71619@1910498B, WDC5, stamp WOWSTATIC_1_60_1_70399 retrieved=2026-12-23 tool=curl
```

Every numeric claim above carries one of these labels or is a direct count from a named artifact in §1.1.

---

## 8. Evidence index (paths outside git)

- Exports: named pin `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`; base-only 71542 `/home/ian/notthott-data/repin-71542/base/wowf-1.60.1.71542.sqlite`; 71619 base `/home/ian/notthott-data/repin-71619/base/wowf-1.60.1.71619-cdn.sqlite`; 71619 full `/home/ian/notthott-data/repin-71619/hotfix/wowf-1.60.1.71619-cdn.sqlite`.
- Caches: `/home/ian/notthott-data/repin-71619/DBCache-71619.bin`; local 71542 `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Cache/ADB/enUS/DBCache.bin`; 71542 Raidbots `/home/ian/notthott-data/repin-71542/DBCache-71542-raidbots.bin` (fetched this run).
- wago: `/tmp/hotfixes_71619.csv` (100,390 rows, sha `2cc30838…`), `/tmp/spell_1.60.1.71619.csv` (33,199, sha `2ccd88f5…`), `/tmp/spell_1.60.1.71542.csv` (33,189, sha `6838107a…`), `/tmp/spell71619b.bin` (1,910,498 B, WDC5, 70399 stamp).
- EXPLICIT register: `/home/ian/notthott-data/repin-71619/gatex-explicit-records.csv` (56,287 entry-level rows), `gatex-item1-classification.json`.
- Parsers/analysis (task scratch, not git): `dbcache_stats.py`, `gatex_item1_full.py`, `gatex_item1b.py`, `gatex_item1_index.py`, `gatex_item3_chain.py`, `gatex_item3_icons.py`; outputs `71619.json`, `71542.json`, `71542-rb.json`, `item3_summary.json`.
- Report (not edited): `/home/ian/.hermes/kanban/boards/notthott/attachments/t_dc67811b/BUILD-REPIN-71542-TO-71619.md` (394 lines), §1–§9 read first.
- Sidecar derivation reference: `/home/ian/notthott-icons/build_sidecar.py`; manifest counts cross-checked (3,436 / 1,304 / 2,490 / 4,539 / 4,781).

---

## 9. Corrections and handoffs

1. **Report §6.1 / §9.5 (t_413a6b35 comment):** the statement that 7,144/4,839 "matches no slice" is corrected by this run — 7,144/4,839 is reproducible with the documented chain when `ModelResourcesID <> 0` is applied, and 16,869/4,844 is the same query without that filter. The t_413a6b35 comment is correct as the mesh count; no brief change is required for the count. The filter should be stated wherever the number is quoted.
2. **Report §2.4 residue:** the export's `_hotfixes` log has 225,310 rows vs 225,383 raw cache entries; the 73-entry difference is the unmapped `C842493A` hash, not random loss. Worth recording on the re-pin card so the next validator does not re-discover it.
3. **Report §1.3 cache inventory:** confirmed exactly (entries / keys / pushes) for all three caches; the 71542 Raidbots file was re-fetched and re-hashed this run (`c6a1e743…`, 23,572,638 B, etag `8b5621e9…`).
4. **Owner-ruling correction to the earlier cluster sweep:** the earlier "25 new clusters vs the local cache" was an entry-level artifact of the 71619 file's duplicate entries (~2 per operation). At operation level, 53/55 large-cluster tables are comparable to the local cache; only `CreatureImmunities` (171 vs 43) is materially different, and 160/171 of its operations are outside the index range. The 55-table sweep and the 28,352-operation EXPLICIT register supersede the entry-level cluster list.
5. **Suggested card comment on t_dc67811b** (owner of the report): Gate X validation is complete in `docs/evidence/BUILD-REPIN-GATE-2026-12-23.md`; §6.1's "7,144 matches no slice" is corrected by the zero-sentinel filter finding; the 73-entry `C842493A` residue and the 5,899 sentinel pushes are new measurements for the re-pin card; and the owner-ruling EXPLICIT register (28,352 operations / 56,287 entries) is at `/home/ian/notthott-data/repin-71619/gatex-explicit-records.csv` for sign-off. No changes to the report itself.