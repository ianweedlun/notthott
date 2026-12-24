# BUILD-REPIN-71542-TO-71619 — wowf re-pin assessment

**Status:** complete (assessment only; no deploy, no live-server change, no cards created)
**Date:** 2026-12-23 (UTC)
**Owner profile:** fry
**Rules observed:** docs only; no Blizzard data in git; counts-only (no world-layer text); heavy exports outside the workspace and git; `wow-dev`/`wow-art` procedures loaded; no live server or deploy touched; no cards created.

**Bottom line:** 71619 is a real build four days newer than the pinned 71542, and the as-shipped item-model/icon blast radius is **zero** between the two full exports (0 item-model pairs, 0 items, 0 mesh FDIDs, 0 icon FDIDs). But the 71619 DBCache is a third-party snapshot with a 173-row `BroadcastText` removal and 149 ignored `BroadcastText` entries, and the install-free CDN/local base is a `WOWSTATIC_1_60_1_70399`-stamped partial base ~620 `Spell` rows short. Re-pinning is cheap (~28 s warm, ~158 MB full export) but should be **gated, not automatic**. Recommendation: stay at 71542 for live serving until the DBCache/base-source gate in §8 passes, then re-pin with the §9 acceptance criteria. The named 71542 export is **not** base-only (it is base + local DBCache); the rebuilt base-only export is the partial 70399-stamp base. The controlled comparison is full-vs-full: 1,911,929 → 1,911,878 game rows (−51 net; 348 removed / 297 added / 150 changed).

---

## 1. Pins, provenance, and the two-source cross-check

### 1.1 Live build and pin labels

| Artifact | Build | Locale | Layer | Source / sha256 | Retrieved | Tool |
|---|---|---|---|---|---|---|
| Live 71619 (versions endpoint) | 1.60.1.71619 (71619) | enUS | — | `https://us.version.battle.net/v2/products/wowf/versions`, 752 B, sha256 `737c609731c7f60e28ee173b2fa141bb8eea5c4237fd3f34feac90ff12776ae6` | 2026-12-23 | curl |
| Live 71619 (wago cross-check) | 1.60.1.71619, created 2026-12-22 22:01:07 | enUS | — | `https://wago.tools/api/builds`, 23 `wowf` builds | 2026-12-23 | curl |
| Pin A — full 71542 (named file) | 1.60.1.71542 | enUS | base + local DBCache (sha `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`) | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`, 156,950,528 B, sha256 `102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42`; `_meta`: `source=local`, `dbcache_status=applied`, 1,161 tables, exported 2026-12-22T01:34:11Z | export 2026-12-22; assessment 2026-12-23 | forever-db v0.2.0 (at export time); sqlite3 3.53.4 |
| Base-only 71542 (rebuilt) | 1.60.1.71542 | enUS | base (empty 44-byte DBCache header, 0 entries; sha `4ae7ee51fae073ba3e1b19e278802971636c4c42994772affebe1bc4e4f60307`) | `/home/ian/notthott-data/repin-71542/base/wowf-1.60.1.71542.sqlite`, 147,800,064 B, sha256 `d76c137578be313313621b1ac957eca8b98637807e6e85cae6945adc9b22b0e3`; `_meta`: `source=local`, `dbcache_status=applied` with 0 ops, 1,161 tables | 2026-12-23 | forever-db v0.2.0 |
| Base 71619 (CDN) | 1.60.1.71619 | enUS | base (`dbcache_status=missing`) | `/home/ian/notthott-data/repin-71619/base/wowf-1.60.1.71619-cdn.sqlite`, 147,988,480 B, sha256 `383b67f8506dace56be86f36da2963cb0c28aa4f6678d4599b9c5bb056cb4197`; `_meta`: `source=cdn`, `build_key=2544a6cbf19971cf97258bcc87b3285c`, 1,161 tables | 2026-12-23 | forever-db v0.2.0 |
| Full 71619 (CDN base + Raidbots DBCache) | 1.60.1.71619 | enUS | base + Raidbots DBCache (sha `e868ff18ac4a18f05fea366e01ce046a4778e62b4412f27c0c342b035add764b`) | `/home/ian/notthott-data/repin-71619/hotfix/wowf-1.60.1.71619-cdn.sqlite`, 159,449,088 B, sha256 `0442192396e495e1c41a140e241d8f3c7d759662130ebd1caa0c329ff26a6849`; `_meta`: `source=cdn`, `dbcache_status=applied`, 1,161 tables | 2026-12-23 | forever-db v0.2.0 |

Build configs (from the versions endpoint / wago / local `.build.info`):

- 71619: `BuildConfig=2544a6cbf19971cf97258bcc87b3285c`, `CDNConfig=3a7c581f9d4f0c94f5a827e378f3dfc1`, `ProductConfig=0d21f2f209a32c57f8c9b838cb35fd0a`, created 2026-12-22 22:01:07 UTC.
- 71542: `BuildConfig=8974db196b2e67b4609f41ce1a88f552`, `ProductConfig=0d21f2f209a32c57f8c9b838cb35fd0a`; `CDNConfig` disputed — see §2. The versions endpoint no longer lists 71542 (only 71619); 71542 was reconstructed from its published BuildConfig/CDNConfig (spike `docs/evidence/WOW-DATA-ACQUISITION-SPIKE.md`).

### 1.2 Two-source cross-check

- `us.version.battle.net/v2/products/wowf/versions` returns only 71619 for all regions (us/eu/cn/kr/tw), with the BuildConfig/CDNConfig/ProductConfig above; response 752 B, sha256 `737c6097…`.
- `wago.tools/api/builds` returns 23 `wowf` builds. 71619 is newest (created 2026-12-22 22:01:07) with the same BuildConfig/CDNConfig/ProductConfig; 71542 is next (created 2026-12-18 00:58:07) with BuildConfig `8974db19…` and ProductConfig `0d21f2f2…`, but CDNConfig `8044126c…` (the disagreement in §2).
- The two sources agree on 71619's identity and on 71542's BuildConfig/ProductConfig. They disagree only on 71542's CDNConfig. The versions endpoint is not a source for 71542 anymore (it no longer lists the build), so 71542's key comes from wago + the local install's `.build.info` + the spike's reconstruction.
- wago's `wow` (retail) product 12.1.7.71586 (created 2026-12-18 22:52:02) carries CDNConfig `923911cd4be5bfb5bda70fb7d1faef6d` — the same value the 71542 Forever client's `.build.info` records. This is supporting evidence that `923911cd…` is the live CDN config for this build era, not a stale Forever-only value.

### 1.3 DBCache receipts

| Cache | Build | Bytes | sha256 | Entries | Distinct keys | Pushes | Max push |
|---|---|---:|---|---:|---:|---:|---:|
| Local client 71542 | 71542 | 11,194,886 | `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf` | 172,569 | 97,871 | 7,080 | 17,069,085 |
| Raidbots 71542 | 71542 | 23,572,638 | `c6a1e743bd7f56c4257090295c48f82225c1dd0262171817f2db9549c7e600a3` | 381,605 | 98,774 | 7,104 | 17,069,085 |
| Raidbots 71619 (`forever` alias) | 71619 | 18,548,297 | `e868ff18ac4a18f05fea366e01ce046a4778e62b4412f27c0c342b035add764b` | 225,383 | 98,824 | 7,131 | 17,069,085 |

All are v9 (`XFTH`) DBCaches. The 71619 file was fetched from `https://storage.googleapis.com/raidbots-static/wow/71619/enUS/DBCache.bin` (last-modified 2026-12-23 02:27:21 UTC, 18,548,297 B, etag `e763e95fbc6734e2ee7b88af02173e11`); its sha matches the skill's `forever` alias prefix `e868ff18…`. The local 71542 file is the client capture at `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Cache/ADB/enUS/DBCache.bin`.

The 71619 cache is **not** a superset of the 71542 caches: it has 225,383 entries vs 172,569 local / 381,605 Raidbots-71542, 98,824 keys vs 97,871 / 98,774, and 7,131 pushes vs 7,080 / 7,104. Its max push (17,069,085) is the same as the others, i.e., all carry pushes far beyond the build numbers; a DBCache is a snapshot of pushes, not a build-faithful delta. This is why the replay is gated, not automatic.

### 1.4 wago.tools cross-check receipts

| Endpoint | Build | Bytes | sha256 | Records / rows |
|---|---|---:|---|---|
| `/db2/Spell/csv` | 1.60.1.71542 | 2,291,201 | `6838107a915053b4c1595f7b4ba83ab92efe9170ee106b83cfa39a0d2ce0e731` | 33,189 data rows, 33,189 unique IDs |
| `/db2/Spell/csv` | 1.60.1.71619 | 2,292,636 | `2ccd88f537d952fa57a03c1d4d6e629b6aaacc219e4c63db63aeda40514b676d` | 33,199 data rows, 33,199 unique IDs |
| `/db2/hotfixes/csv` | 1.60.1.71619 | 3,522,186 | `2cc308384ec51fc41bea3d3d2f2079427e73bcdc4d19f349f601362041a612c7` | 100,390 records, 371 tables, 1,664 pushes, push range 112,414–115,252 |
| `/db2/hotfixes/csv` | 1.60.1.71542 | 3,311,613 | `d00dca926402a469cb6d96772eeb43dfc2d498cb5fbc7c9ce0676f44feba114d` | 94,580 records, 369 tables (spike) |

The 71619 hotfix index is a **record index, not values** (columns `ID,Tablename,Object_ID,Flags,PushID`); it covers pushes only to 115,252, far below the DBCaches' max push 17,069,085. It can corroborate which records a push touched, not what the new value is. The export's `Hotfixes` table mirrors these indices exactly (94,580 for 71542; 100,390 for 71619).

---

## 2. CDNConfig disagreement for 71542 — resolution

**Question:** the `wow-dev` skill records `CDNConfig=923911cd4be5bfb5bda70fb7d1faef6d` for 71542; wago.tools reports `8044126c1a45ef3846d8090a08feecb0`. BuildConfig and ProductConfig agree. Which is right?

**Evidence:**

1. **Local client of record:** `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/.build.info` has a `wowf` row with `Build Key=8974db196b2e67b4609f41ce1a88f552`, `CDN Key=923911cd4be5bfb5bda70fb7d1faef6d`, `Version=1.60.1.71542`, `Product=wowf`, region `us`. The client's own build/CDN keys are 8974db19… / 923911cd….
2. **wago only:** the `8044126c…` value appears in exactly one wago build entry — `wowf` 1.60.1.71542 — and in no other product/build in `/api/builds` (23 `wowf` + 5 other products scanned). It is not present in the local install's `.build.info`.
3. **Same data object for the sampled file:** fetching FDID 1140089 (`Spell.db2`) with `BuildConfig=8974db19…` and either `CDNConfig=923911cd…` or `CDNConfig=8044126c…` returns the same **1,909,898 B, sha256 `c75bb20fb5d065233b428744a34a4ec8bc0a0fa85564e3243679d36a96c8cf5a`, 32,566 rows, stamp `WOWSTATIC_1_60_1_70399`**. An all-zero CDNConfig returns HTTP 403, so the tool does use the config to locate the build; both valid configs resolve to the same object for this FDID.
4. **Cross-product corroboration:** wago's retail `wow` 12.1.7.71586 (created 2026-12-18 22:52:02, the same day as 71542) uses CDNConfig `923911cd…`.

**Resolution:** `923911cd4be5bfb5bda70fb7d1faef6d` is the canonical CDNConfig for 71542 — it is the client's own `.build.info` CDN key and it is shared by the contemporary retail `wow` 71586 build. `8044126c1a45ef3846d8090a08feecb0` is a wago-only outlier/alias for the same build; for the sampled FDID it resolves to the same 1,909,898 B / `c75bb20f…` / 32,566-row object, so it is not a different data payload at that key. Do **not** re-pin 71542 to `8044126c…`. Record it as a wago-side alias/stale record with the evidence above.

**Residual caveat:** the equivalence was demonstrated on one FDID (1140089) and at the data-file key level; the CDN config files/keyrings were not diffed byte-for-byte, and a second FDID (1140090) is not in the CASC root for this build. If a future FDID shows a size/sha/row difference between the two configs, treat `8044126c…` as a genuine variant and re-resolve before use. This is a metadata disagreement, not a reason to block the re-pin; the data object sampled is identical.

---

## 3. The named 71542 export is not base-only — label correction and the base-source gap

### 3.1 What the file actually is

The task labels `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` as “base layer only”. Its own `_meta` contradicts that:

- `build_key=8974db196b2e67b4609f41ce1a88f552`, `build_version=1.60.1.71542`, `locale=enUS`, `source=local`
- `dbcache_sha256=5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`, `dbcache_status=applied`
- `tables_ok=1161`, `tables_failed=0`, exported 2026-12-22T01:34:11Z

Measured table counts in that file: `Spell` 33,188; `Item` 32,080; `ItemModifiedAppearance` 16,917; `ItemSparse` 25,300; `ItemSearchName` 12,013; `ModelFileData` 121,134; `CreatureModelData` 1,199. It is **base + local DBCache (full)**, not base-only.

A base-only rebuild was made from the same local install with a 44-byte DBCache header containing zero entries (`/home/ian/notthott-data/repin-71542/empty-dbcache.bin`, sha `4ae7ee51…`): 147,800,064 B, 1,161 tables, 0 upserts/deletes/reverts, and `Spell` 32,566 / `Item` 32,013 / `ItemSparse` 19,407 / `ItemModifiedAppearance` 16,914 / `ModelFileData` 121,134 / `CreatureModelData` 1,199. That file is genuinely base-only — but it is the **partial 70399-stamped base**, not the full base behind the pin.

### 3.2 The 70399-stamp / base-source gap

The CDN and local DB2 blobs are stamped `WOWSTATIC_1_60_1_70399` and are hundreds of rows short of the wago CSV for the same build:

| Table | Base-only 71542 export | Full 71542 export (pin) | wago 71542 CSV | DBCache/full-export base (`_tables.base_rows`) | Gap (full base − base-only) |
|---|---:|---:|---:|---:|---:|
| Spell | 32,566 | 33,188 | 33,189 | 33,186 | +620 |
| Item | 32,013 | 32,080 | — | 32,080 | +67 |
| ItemSparse | 19,407 | 25,300 | — | 19,470 | +63 |
| ItemModifiedAppearance | 16,914 | 16,917 | — | 16,917 | +3 |
| ModelFileData | 121,134 | 121,134 | — | 121,134 | 0 |

For 71619 the same pattern holds: base-only CDN 32,576 / 32,013 / 19,407 / 16,914 / 121,134 vs full-export `_tables.base_rows` 33,196 / 32,080 / 19,470 / 16,917 / 121,134 (gaps +620 / +67 / +63 / +3 / 0).

The DBCache is therefore **load-bearing**: it supplies the rows that the 70399-stamped blob lacks (or the full base has and the blob does not). The tool's per-table `base_rows` for the full exports is 620 / 67 / 63 / 3 higher than the standalone base export for `Spell` / `Item` / `ItemSparse` / `ItemModifiedAppearance`; the tool does not label which DBCache entries are “base-filling” versus hotfix. What is measured is the final full export and the replay op counts (§4.3).

**Spell arithmetic closure (the canary):**

- 71542: wago CSV 33,189 − 3 base-source IDs (`308853`, `464808`, `464847`, present in the CSV but absent from the CDN/local DB2 and with no DBCache entry) + 2 DBCache-added IDs (`1336600`, `1336640`) = **33,188** pin.
- 71619: wago CSV 33,199 − same 3 IDs + 1 DBCache-added ID (`1337545`, not in the wago CSV) = **33,197** full export.
- True build delta in the wago CSVs: 33,199 − 33,189 = **+10 IDs** (`1336600`, `1336640`, `1337177`, `1337178`, `1337215`, `1337225`, `1337226`, `1337371`, `1337373`, `1337374`). Two of those (`1336600`, `1336640`) are already in the 71542 pin via the local DBCache; the other eight are new to 71619. The full 71619 export adds those eight plus `1337545` = **+9 net** over the pin (33,197 − 33,188), with 0 changed IDs and 0 removals.
- The 3 base-source IDs are unrecoverable via either DBCache (spike finding, re-confirmed: they are in both wago CSVs, absent from both full exports, and have no DBCache entry). They are the residue of the 70399-stamp/base-source gap, not build drift.

This is the spike’s “pin was not built from the CDN blob” finding, now quantified across the re-pin: the pin’s Spell base is a fuller 33,186-row source, the base-only export is the 32,566-row 70399-stamped blob, and the DBCache supplies the 620-row difference (net +2 after deletes/reverts).

---

## 4. Re-pin pipeline execution for 71619

### 4.1 Pin keylessly

- GET `https://us.version.battle.net/v2/products/wowf/versions` → only 71619, BuildConfig `2544a6cb…`, CDNConfig `3a7c581f…`, ProductConfig `0d21f2f2…`, 752 B, sha256 `737c6097…`.
- GET `https://wago.tools/api/builds` → 23 `wowf` builds; 71619 newest (2026-12-22 22:01:07), 71542 next (2026-12-18 00:58:07). Both sources agree on 71619's keys.
- The export's own `_meta` records `build_key=2544a6cbf19971cf97258bcc87b3285c`, `build_version=1.60.1.71619`, `source=cdn`, so the produced file is pinned to the live build, not a default.

### 4.2 Export CDN base

Command (warm CDN cache): `forever-db export --cdn --out /home/ian/notthott-data/repin-71619/base`
Result: 16.76 s, 1,161 tables ok / 0 absent / 0 no_definition / 0 failed, 147,988,480 B, sha256 `383b67f8…`, `_meta` `source=cdn`, `dbcache_status=missing`, `build_key=2544a6cb…`.

Key counts: `Spell` 32,576; `Item` 32,013; `ItemModifiedAppearance` 16,914; `ItemSparse` 19,407; `ItemDisplayInfo` 42,697; `ModelFileData` 121,134; `CreatureModelData` 1,199; `CreatureDisplayInfo` 14,230; `AreaTable` 1,421.

### 4.3 Replay the pinned DBCache (local first / Raidbots 71619 fallback)

- **Local first:** the only local DBCache is the 71542 client capture (`5408a3ff…`, build 71542). It is not applicable to 71619 and was not mixed in. The `forever` alias on Raidbots is the 71619 cache (`e868ff18…`, build 71619) — used as the pinned fallback with sha256.
- Command: `forever-db export --cdn --hotfixes /home/ian/notthott-data/repin-71619/DBCache-71619.bin --out /home/ian/notthott-data/repin-71619/hotfix`
- Result: 11.17 s, 1,161 tables ok, **46,961 upserts / 13,412 deletes / 37,642 reverts / 0 errors**, 159,449,088 B, sha256 `04421923…`, `_meta` `source=cdn`, `dbcache_sha256=e868ff18…`, `dbcache_status=applied`.
- The 71542 pin's local DBCache replay (for contrast) is 46,826 / 13,315 / 37,493 / 0 errors (from `_tables`), i.e., the two caches are similar in applied-winner scale despite very different entry counts (172,569 vs 225,383).
- The 71619 DBCache contains 58,128 status-1 ignored + 48,570 status-3 ignored entries in `_hotfixes` (plus 46,961 upserts, 37,642 reverts, 13,412 deletes, 13,412 status-2 ignored, 7,185 status-4 ignored). The “ignored” volume is a snapshot/cache-status characteristic, not game data; it is why the DBCache must be diff-gated before adoption.

### 4.4 wago.tools hotfix-aware cross-check

- 71619 hotfix index: 3,522,186 B, 100,390 records / 371 tables / 1,664 pushes / 112,414–115,252 (sha `2cc30838…`). It exists, so a hotfix layer is published for 71619 — but it is an index, not values, and stops at push 115,252, while the DBCache goes to 17,069,085.
- 71619 `Spell` CSV: 33,199 rows (sha `2ccd88f5…`); 71542: 33,189 (sha `6838107a…`). The full 71619 export's `Spell` is 33,197 = CSV − 3 base-source IDs + `1337545`; the pin's is 33,188 = CSV − 3 + `1336600`/`1336640`. This is the hotfix-aware cross-check: the differences are explained by the 3-ID base-source gap and the DBCache additions, not by silent base swaps.
- The export's `Hotfixes` table (100,390 rows for 71619, 94,580 for 71542) mirrors the wago indices; the `_hotfixes` table mirrors the DBCache entries (with duplicates; see §5.3).

---

## 5. Diff results

Method: `diff_tables.py` (in `/home/ian/notthott-data/repin-71619/`) compares every non-`_meta` table by full row. For each table: `rows_a`, `rows_b`, `removed_only_a` (rows in A not in B), `added_only_b` (rows in B not in A), and `changed_ids` (IDs present on both sides whose full row differs, when the table has a single integer PK). A changed row appears as one removed + one added; `rows_b − rows_a = added − removed` must hold. Full CSVs: `diff-pin71542-hotfix71619.csv` (sha `1ec7f622…`) and `diff-base71542-base71619.csv` (sha `a7949a32…`).

There are two diffs, and they answer different questions:

- **Base-to-base** (rebuilt 71542 base vs 71619 CDN base): build-only signal, but both sides are the partial 70399-stamped base. Secondary.
- **Full-vs-full** (named 71542 pin vs 71619 full export): the controlled as-shipped comparison. Primary — this is the task's literal “71619 export vs the 71542 export” pairing, with the 71542 side's actual layer (base + local DBCache) documented.

### 5.1 Base-to-base: rebuilt 71542 base → 71619 CDN base

| Scope | Tables | Rows A | Rows B | Removed | Added | Changed | Net |
|---|---:|---:|---:|---:|---:|---:|---:|
| All 1,164 tables | 1,164 | 1,991,540 | 1,997,457 | 334 | 6,251 | 278 | +5,917 |
| Game data (1,161 tables, excl. `Hotfixes`/`_hotfixes`/`_tables`) | 1,161 | 1,895,799 | 1,895,906 | 297 | 404 | 278 | **+107** |
| Metadata `Hotfixes` (wago index) | 1 | 94,580 | 100,390 | 0 | 5,810 | 0 | +5,810 |
| Metadata `_hotfixes` (DBCache entries) | 1 | 0 | 0 | 0 | 0 | — | 0 |
| Metadata `_tables` (per-table stats) | 1 | 1,161 | 1,161 | 37 | 37 | — | 0 |

Reconciliation: **1,164/1,164** tables satisfy `rows_b − rows_a = added − removed`. Top game tables:

| Table | Rows A | Rows B | Removed | Added | Changed |
|---|---:|---:|---:|---:|---:|
| SpellEffect | 43,642 | 43,662 | 125 | 145 | 125 |
| Spell | 32,566 | 32,576 | 3 | 13 | 3 |
| SpellMisc | 32,547 | 32,557 | 87 | 97 | 87 |
| SpellName | 32,569 | 32,579 | 2 | 12 | 2 |
| SpellAuraOptions | 12,717 | 12,708 | 13 | 4 | 0 |
| SpellLevels | 13,100 | 13,108 | 0 | 8 | 0 |
| ItemModifiedAppearance | 16,914 | 16,914 | 2 | 2 | 2 |
| ItemAppearance | 9,127 | 9,128 | 0 | 1 | 0 |
| ItemDisplayInfo | 42,697 | 42,698 | 0 | 1 | 0 |
| CreatureDisplayInfo | 14,230 | 14,231 | 0 | 1 | 0 |
| ItemSparse | 19,407 | 19,407 | 2 | 2 | 2 |
| ItemSearchName | 6,727 | 6,727 | 0 | 0 | 0 |
| Item / ModelFileData / CreatureModelData / AreaTable | — | — | 0 | 0 | 0 |

`Spell` IDs: 0 removals; +10 new IDs (`1336600`, `1336640`, `1337177`, `1337178`, `1337215`, `1337225`, `1337226`, `1337371`, `1337373`, `1337374`); 3 value changes (`15822`, `16538`, `24360` — the `$o2`/`$o3` text substitutions). The item-model FDID set at base level: 122,768 pairs / 16,866 items / 4,844 FDIDs → 122,768 / 16,866 / 4,843; 2 pairs swapped (items `250101`, `278202`: FDID `4897665` → `7956172`), 1 FDID lost (`4897665`), 0 net new FDIDs (`7956172` already present), 0 item-count change.

### 5.2 Full-vs-full: named 71542 pin → 71619 full export

| Scope | Tables | Rows A | Rows B | Removed | Added | Changed | Net |
|---|---:|---:|---:|---:|---:|---:|---:|
| All 1,164 tables | 1,164 | 2,180,202 | 2,238,739 | 922 | 105,363 | 150 | +58,537 |
| Game data (1,161 tables, excl. metadata) | 1,161 | 1,911,929 | 1,911,878 | 348 | 297 | 150 | **−51** |
| Metadata `Hotfixes` (wago index) | 1 | 94,580 | 100,390 | 0 | 5,810 | 0 | +5,810 |
| Metadata `_hotfixes` (DBCache entries) | 1 | 172,532 | 225,310 | 518 | 99,200 | — | +52,778 (dupes) |
| Metadata `_tables` (per-table stats) | 1 | 1,161 | 1,161 | 56 | 56 | — | 0 |

Reconciliation: **1,163/1,164**. The single exception is `_hotfixes`, a duplicate-laden DBCache entry log (172,532 rows vs 109,073 distinct `table|record|push|status|action`; 225,310 vs 207,755 for 71619). Its row-count delta does not equal the distinct-row delta; it is metadata, not game data. All 1,161 game tables reconcile.

Top game tables:

| Table | Rows A | Rows B | Removed | Added | Changed |
|---|---:|---:|---:|---:|---:|
| BroadcastText | 205 | 34 | 173 | 2 | 0 |
| SpellEffect | 44,526 | 44,570 | 82 | 126 | 82 |
| SpellMisc | 33,167 | 33,176 | 22 | 31 | 22 |
| CooldownSetSpell | 606 | 607 | 28 | 29 | 28 |
| ItemSparse | 25,300 | 25,305 | 4 | 9 | 4 |
| Spell | 33,188 | 33,197 | 0 | 9 | 0 |
| SpellName | 33,191 | 33,200 | 0 | 9 | 0 |
| ItemSearchName | 12,013 | 12,017 | 0 | 4 | 0 |
| SpellCooldowns | 4,589 | 4,591 | 4 | 6 | 4 |
| CooldownSetLinkedSpell | 1,903 | 1,904 | 3 | 4 | 3 |
| ItemEffect | 12,727 | 12,727 | 2 | 2 | 2 |
| ConversationLine | 642 | 642 | 1 | 1 | 1 |
| SpellItemEnchantment | 2,220 | 2,220 | 1 | 1 | 1 |
| SpellCategories | 11,080 | 11,084 | 4 | 8 | 3 |
| PlayerCondition | 2,038 | 2,041 | 0 | 3 | 0 |
| SpellInterrupts | 10,257 | 10,260 | 0 | 3 | 0 |
| GlobalStrings | 27,404 | 27,406 | 0 | 2 | 0 |

`Spell` IDs: 0 removals, 0 changed, +9 new (eight build-new: `1337177`, `1337178`, `1337215`, `1337225`, `1337226`, `1337371`, `1337373`, `1337374`; plus DBCache-only `1337545`). `BroadcastText` 205 → 34 is the largest negative delta: the 71619 DBCache has 135 reverts + 75 ignored + 74 ignored + 22 upserts for `BroadcastText`, leaving 34 rows; the 71542 local DBCache had 193 upserts + 82 reverts, leaving 205. This is a DBCache-layer effect, not a build-content removal — it must be gated/verified before adoption.

### 5.3 Why the two diffs differ (arithmetic closure)

- Game rows, full-vs-full: 1,911,929 → 1,911,878 = −51 (297 added − 348 removed; 150 changed IDs).
- Game rows, base-to-base: 1,895,799 → 1,895,906 = +107 (404 added − 297 removed; 278 changed IDs).
- The DBCache layer adds 1,911,929 − 1,895,799 = **16,130** game rows to the 71542 base and 1,911,878 − 1,895,906 = **15,972** to the 71619 base. The layer-to-layer net difference is 15,972 − 16,130 = **−158**; +107 (build) − 158 (layer difference) = **−51**. The arithmetic closes.
- The DBCache layers are not identical in effect: the 71619 cache removes 173 `BroadcastText` rows (and many other ignores/reverts) that the 71542 local cache did not, while adding 297 game rows net vs 348 removed. This is why the full-vs-full net is −51 even though the build-only base delta is +107.
- Metadata growth is separate: `Hotfixes` +5,810 (wago index 71542→71619), `_hotfixes` +52,778 nominal / +98,682 distinct-ish (DBCache entry log; duplicates), `_tables` 0/56 row churn (per-table stats).

---

## 6. Blast radius for in-flight work

### 6.1 Item-model FDID chain

Documented chain: `ItemModifiedAppearance` → `ItemAppearance` (on `ItemAppearanceID`) → `ItemDisplayInfo` (on `ItemDisplayInfoID`) → `ModelFileData` (on `ModelResourcesID_0`/`_1`) → `FileDataID`.

Measured on the named 71542 pin: **122,786 item→FDID pairs, 16,869 distinct items, 4,844 distinct mesh FDIDs**, 954 distinct `ModelResourcesID`, 8,593 distinct `ItemDisplayInfo`, 8,597 distinct `ItemAppearance`.

**The `t_413a6b35` comment’s “7,144 items / 4,839 FDIDs” is not reproducible with that chain.** 4,839 is 5 FDIDs below the measured 4,844; 7,144 matches no slice I tried. Nearby measured slices: 11,021 items with exactly one `ModelResourcesID`; 52 items with exactly one FDID; 16,817 items with 2+ FDIDs; 16,869 with any. If the owner intended a filtered slice (e.g., single-model items), the card must name the filter; the blast-radius numbers below use the measured 16,869 / 4,844 and are the defensible ones. This is a comment error to correct, not a blocker for the re-pin.

| Export | Item→FDID pairs | Distinct items | Distinct FDIDs | FDID-only vs pin | Pair-only vs pin |
|---|---:|---:|---:|---:|---:|
| 71542 pin (full) | 122,786 | 16,869 | 4,844 | — | — |
| 71542 base-only | 122,768 | 16,866 | 4,844 | ±1 vs pin (4897665 base-only ↔ 7956162 pin) | +20 / −2 |
| 71619 CDN base | 122,768 | 16,866 | 4,843 | −1 vs pin (7956162 pin-only) | 0 / +2 |
| 71619 full (CDN + DBCache) | 122,786 | 16,869 | 4,844 | 0 | 0 / +18 |

- **As-shipped 71542 pin → 71619 full: 0 pairs, 0 items, 0 FDIDs change, appear, or disappear.** The item-model set is byte-for-byte the same at the pair level. The DBCache supplies the same 3 items / 1 FDID that the 71542 local cache had; the 71619 CDN base alone is missing them (18 pairs / 3 items / 1 FDID), which is a base-composition effect, not a build change.
- **Base-to-base 71542 → 71619:** 2 item FDID swaps (`250101` and `278202`: `4897665` → `7956172`), 1 FDID lost (`4897665`), 0 net new FDIDs (`7956172` already present elsewhere), 0 item-count change (16,866 both). These are the only model-FDID changes in the build-only diff; the full-vs-full diff has none.
- The 3 items present in the 71542 pin but absent from the 71619 CDN base are restored by the 71619 DBCache; they are not lost at the as-shipped layer.

### 6.2 Icon sidecar (4,539 icons)

The sidecar manifest (`/home/ian/notthott-icons/manifest.json`) counts: item distinct FDID 3,436; item-appearance 1,304; spell 2,490; item+spell union **4,539**; extracted union incl. appearance 4,781; 242 appearance-only beyond the item+spell union. The export measurements include FDID 0 as a sentinel, giving +1 per category (3,437 / 1,305 / 2,491 / 4,540 / 4,782). Excluding FDID 0 reproduces the manifest exactly.

| Set | 71542 pin | 71619 full | Pin → full change | 71619 CDN base | Base → full change |
|---|---:|---:|---:|---:|---:|
| Item icons | 3,437 (3,436 valid) | 3,437 (3,436) | **0** | 3,423 | +14 |
| Item-appearance icons | 1,305 (1,304) | 1,305 (1,304) | **0** | 1,305 | 0 |
| Spell icons | 2,491 (2,490) | 2,491 (2,490) | **0** | 2,410 | +81 |
| Item+spell union | 4,540 (4,539) | 4,540 (4,539) | **0** | 4,461 | +79 (16 overlap) |
| Incl. appearance | 4,782 (4,781) | 4,782 (4,781) | **0** | 4,705 | +77 |

**The 4,539-icon sidecar is not affected at the as-shipped layer: 0 FDIDs change, appear, or disappear** across item, item-appearance, spell, union, and incl-appearance sets. The 71619 CDN base alone is missing 79 union FDIDs (14 item / 81 spell, 16 overlap) that the DBCache restores; base71542 and base71619 icon sets are identical (0 differences). If the sidecar is served from the full 71619 export, no re-extraction is needed; if it is served from the base-only 71619 export, 79 icons would be missing until the DBCache is applied.

### 6.3 Tables the site renders (core / item / icon / spell)

Full-vs-full (pin → 71619 full), the core tables the 3D/icon/item work depends on are unchanged:

| Table | Rows A | Rows B | Removed | Added | Changed |
|---|---:|---:|---:|---:|---:|
| Item | 32,080 | 32,080 | 0 | 0 | 0 |
| ItemModifiedAppearance | 16,917 | 16,917 | 0 | 0 | 0 |
| ItemAppearance | 9,128 | 9,128 | 0 | 0 | 0 |
| ItemDisplayInfo | 42,698 | 42,698 | 0 | 0 | 0 |
| ModelFileData | 121,134 | 121,134 | 0 | 0 | — |
| CreatureModelData | 1,199 | 1,199 | 0 | 0 | 0 |
| CreatureDisplayInfo | 14,238 | 14,238 | 0 | 0 | 0 |
| Creature | 190 | 190 | 0 | 0 | 0 |
| AreaTable | 1,421 | 1,421 | 0 | 0 | 0 |
| ItemSparse | 25,300 | 25,305 | 4 | 9 | 4 |
| ItemSearchName | 12,013 | 12,017 | 0 | 4 | 0 |
| Spell | 33,188 | 33,197 | 0 | 9 | 0 |
| SpellMisc | 33,167 | 33,176 | 22 | 31 | 22 |
| SpellEffect | 44,526 | 44,570 | 82 | 126 | 82 |
| BroadcastText | 205 | 34 | 173 | 2 | 0 |

Base-to-base, the same core item tables are near-identical: `Item` 32,013 → 32,013 (0), `ModelFileData` 121,134 → 121,134 (0), `CreatureModelData` 1,199 → 1,199 (0), `AreaTable` 1,421 → 1,421 (0); `ItemModifiedAppearance` 16,914 → 16,914 (2 removed / 2 added / 2 changed), `ItemAppearance` 9,127 → 9,128 (+1), `ItemDisplayInfo` 42,697 → 42,698 (+1), `CreatureDisplayInfo` 14,230 → 14,231 (+1), `ItemSparse` 19,407 → 19,407 (2/2/2), `ItemSearchName` 6,727 → 6,727 (0).

### 6.4 World-layer re-import / remap risk (counts only)

The DB2 export contains no map/WMO world meshes and no world-layer text. The wago 71619 hotfix index includes spawn-related records (`SPAWNPATHNODE` 10,256; `SPAWNOBJECT` 3,719; `SPAWNLOC` 3,167; plus `NAMESPROFANITY` 6,862 / `NAMESRESERVED` 6,198), and the DBCache replay touches item/spell/name tables heavily. If the site serves world spawns/NPC placement, a separate world-layer re-import/remap validation is required; this assessment did not measure the world layer (counts-only rule). The DB2 diff alone does not establish that the world layer is unchanged. Treat world-layer re-import/remap as an open risk, not a pass.

---

## 7. Measured re-pin cost

| Metric | 71542 base-only | 71619 CDN base | 71619 full (base + DBCache) |
|---|---:|---:|---:|
| Export wall time (warm cache) | 8.75 s | 16.76 s | 11.17 s |
| SQLite size | 147,800,064 B | 147,988,480 B | 159,449,088 B |
| sha256 | `d76c1375…` | `383b67f8…` | `04421923…` |
| Tables ok / failed | 1,161 / 0 | 1,161 / 0 | 1,161 / 0 |
| Hotfix ops | 0 / 0 / 0 / 0 | — (missing) | 46,961 / 13,412 / 37,642 / 0 |
| Named pin for contrast | — | — | 156,950,528 B, sha `102cabc0…` |

- Full 71619 export (base + replay) ≈ 28 s warm cache; cold-cache download not measured. The 71619 full export is 11,460,608 B larger than its CDN base; the named 71542 pin is 9,150,464 B larger than its base-only rebuild.
- Tables to re-import: all 1,161 are re-exported; the site’s served layers must be refreshed. The full-vs-full diff shows 10 tables with `changed_ids > 0` (150 changed rows total); the core item/icon tables are 0/0. The largest content effects are `Spell` (+9), `SpellEffect` (+44 net), `SpellMisc` (+9), `BroadcastText` (−171), `ItemSparse` (+5), `ItemSearchName` (+4), `CooldownSetSpell` (+1), `SpellCooldowns` (+2), `CooldownSetLinkedSpell` (+1).
- DBCache replay cost: 18,548,297 B input, 225,383 entries / 98,824 keys / 7,131 pushes, 46,961 upserts / 13,412 deletes / 37,642 reverts / 0 errors; 11.17 s export. The wago index fetch is 3,522,186 B / 100,390 records.
- World-layer re-import/remap risk: not measured from DB2 (no world meshes/text in the export). The 71619 index includes spawn tables; if the site serves spawns, budget a separate world-layer validation. No remap is required by the DB2 diff itself.

---

## 8. Recommendation

**Re-pin now vs stay at 71542 until X:** stay at 71542 for live serving until the 71619 DBCache/base-source gate passes; then re-pin with the §9 criteria. Re-pinning itself is cheap (~28 s warm, ~158 MB, 1,161 tables, 0 failed tables), so cost is not the blocker — data fidelity and the third-party DBCache are.

Gate X (all must pass before a live re-pin):

1. **DBCache diff gate:** explain/accept the `BroadcastText` 173-row removal (135 reverts + 149 ignored entries in the 71619 DBCache) and the 149 ignored `BroadcastText` entries against the wago 71619 index or a verified cache; confirm no other table has a large ignore/revert cluster that the 71542 local cache did not have. If the 71619 DBCache cannot be verified, use it only as a pinned fallback/upgrade behind a per-table diff gate, not as a wholesale replacement.
2. **Base-source resolution:** either obtain a full 71619 CASC/DB2 base that is not 70399-stamped (the current CDN/local base is ~620 `Spell` rows short and ~67 `Item` / ~63 `ItemSparse` / ~3 `ItemModifiedAppearance` short), or explicitly accept the DBCache-filled full export as the golden with the 3 unrecoverable `Spell` IDs (`308853`, `464808`, `464847`) documented as absent by design. Do not promote the base-only 71619 export to golden: it is missing ~620 `Spell` rows and 79 icon FDIDs.
3. **Blast-radius re-check on the gated export:** re-run the item-model chain and icon union; current full-vs-full is 0/0/0 for pairs/items/FDIDs and 0 icon FDIDs. Any non-zero result must be listed with cause before switch.
4. **World-layer validation (if the site serves spawns):** separate re-import/remap check; the DB2 export does not cover it.

If the owner needs 71619 data sooner: re-pin to the **full** 71619 export (159,449,088 B, sha `04421923…`), label it “provisional — DBCache-gated”, keep the 71542 pin read-only, and do not serve the base-only 71619 export as authoritative. The item-model/icon blast radius is 0 either way, so in-flight 3D/icon work is not blocked by this re-pin.

---

## 9. Acceptance criteria for a future re-pin card

1. **Pin label:** `build=1.60.1.71619 locale=enUS layer=base+hotfix source=<URL>@<sha256> retrieved=2026-12-23 tool=forever-db v0.2.0`; DBCache `sha256=e868ff18ac4a18f05fea366e01ce046a4778e62b4412f27c0c342b035add764b`, build 71619, 225,383 entries / 98,824 keys / 7,131 pushes; base and full export sizes/hashes recorded.
2. **Export integrity:** 1,161 tables ok, 0 failed/absent/no_definition; base and full wall times recorded; `_meta` `build_key=2544a6cb…`, `source=cdn`, `dbcache_status=applied`; no silent base swap.
3. **wago hotfix-aware cross-check:** 71619 `Spell` CSV 33,199 rows sha `2ccd88f5…`; full export 33,197 = CSV − 3 base-source IDs + `1337545`; 71542 pin 33,188 = CSV 33,189 − 3 + `1336600`/`1336640`; arithmetic closes; the 3 IDs are explicitly documented as unrecoverable via DBCache.
4. **Diff table:** every table with `rows_a`, `rows_b`, `removed`, `added`, `changed`; `rows_b − rows_a = added − removed` for 100% of game tables; any metadata exception (e.g., `_hotfixes` duplicates) named and excluded with reason.
5. **Blast radius:** item-model pairs/items/FDIDs and icon union counted on both exports; FDID-level diff with IDs; acceptance = 0 changes at the as-shipped layer, or every non-zero listed with cause and gate decision. Correct the `t_413a6b35` 7,144/4,839 comment to the measured 16,869/4,844 or name the intended filter.
6. **CDNConfig:** canonical `923911cd4be5bfb5bda70fb7d1faef6d` documented with the local `.build.info` + retail `wow` 71586 corroboration; wago `8044126c…` recorded as an outlier/alias with the 1140089 equivalence evidence; no silent pick.
7. **House rules:** no Blizzard data in git; counts-only, no world-layer text; heavy exports outside the workspace/git; commit by explicit path; no live-server/deploy change; previous pin kept read-only for rollback.
8. **Rollback:** restore the 71542 full export (sha `102cabc0…`) and local DBCache (`5408a3ff…`) in ≤ the measured export time; world-layer rollback/remap procedure recorded if spawns are served.

---

## 10. Out of scope

- Implementing the pipeline, deploying, or changing the live server/site; no cards created.
- World-layer extraction/text/remap execution (counts/risk only; no world-layer text).
- Art extraction/M2/WMO work (that is `wow-art`; this card is DB2/data).
- PTR/beta 1.60.2.71567 and other products (separate namespaces).
- Legal advice / owner risk decisions; the removed legal-gate structure is not re-litigated.
- Resolving the 71542 base-source gap beyond measurement/recommendation (obtaining a full CASC base is a separate task).

---

## 11. Open decisions (owner)

1. **DBCache adoption level:** Raidbots 71619 as pinned fallback/upgrade behind a diff gate (recommended) vs sole authority. Its verification status is unpublished; it carries ignored/revert entries and pushes newer than the build.
2. **Base source:** accept the DBCache-filled full export as golden with the 3-ID/70399-stamp gap documented, or obtain a full 71619 CASC/DB2 base.
3. **`BroadcastText` 173-row removal:** accept as a cache-status effect or reject/replay with a verified cache.
4. **Canonical 71542 CDNConfig:** `923911cd…` (client of record) vs wago `8044126c…` (outlier/alias). This assessment recommends `923911cd…` with the alias recorded.
5. **Item-model count:** use the measured 16,869 items / 4,844 FDIDs, or specify the filter behind the comment’s 7,144 / 4,839.
6. **World-layer scope:** whether the site serves spawns/placement, which determines whether a world-layer re-import/remap card is required.

---

## 12. Smallest first slice

One table end-to-end on 71619 with the Raidbots DBCache, then the two tables that carry the risk:

1. **`Spell`:** CDN base 32,576 → DBCache replay → 33,197; cross-check wago CSV 33,199 − 3 base-source IDs + `1337545`; diff vs pin: +9 IDs, 0 changed, 0 removed. If this closes, the pipeline and the base-source arithmetic are proven.
2. **`ItemSparse`:** base 19,407 → full 25,305 (+5,898; DBCache ops 7,979 upserts / 1 delete / 833 reverts); cross-check the 71542 pin 25,300 and the item-search behavior. This is the largest item-table delta and the main re-import candidate.
3. **`BroadcastText`:** base 12 → full 34; explain the 173-row pin→full removal (135 reverts + 149 ignored) against the wago index/verified cache before any adoption. This is the gate for the DBCache, not a build change.
4. Only if 1–3 pass: scale to all 1,161 tables and re-run the item-model/icon blast radius (expected 0/0/0 at the as-shipped layer).

---

## 13. Verdict + evidence

**Verdict.** 71619 is a genuine build four days newer than 71542, but the re-pin is a **data-fidelity gate, not a routine bump**. At the as-shipped layer the item-model and icon blast radius is **zero**: 122,786 item→FDID pairs / 16,869 items / 4,844 mesh FDIDs are identical between the 71542 pin and the 71619 full export, and the 4,539-icon sidecar has 0 FDID changes. The build-only base diff is small but not clean: +107 net game rows (297 removed / 404 added / 278 changed) on the partial 70399-stamped bases, with 2 item FDID swaps (`250101`/`278202`: `4897665` → `7956172`) and 3 `Spell` text changes. The full-vs-full diff is −51 net game rows (348 removed / 297 added / 150 changed), driven mostly by the 71619 DBCache’s 173-row `BroadcastText` removal and 149 ignored entries. Re-pinning costs ~28 s warm and ~158 MB, but the DBCache is a third-party, non-per-realm snapshot with pushes to 17,069,085 and an unpublished verification status; the CDN/local base is 70399-stamped and ~620 `Spell` rows short, with 3 IDs unrecoverable via either DBCache. **Recommendation: stay at 71542 for live serving until gate X in §8 passes; if 71619 data is needed sooner, re-pin to the full 71619 export labelled provisional/DBCache-gated, keep 71542 read-only, and do not promote the base-only export.** The named 71542 export is not base-only (it is base + local DBCache); the rebuilt base-only export is the partial 70399-stamp base. The controlled comparison is full-vs-full.

**Evidence index (all paths outside git):**

- Pins/live: `/home/ian/notthott-data/build-pin-2026-12-23.json`; versions endpoint 752 B sha `737c6097…`; wago `/api/builds` 23 `wowf` builds; local `.build.info` Build Key 8974db19… / CDN Key 923911cd… / 1.60.1.71542.
- Exports: named pin `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` 156,950,528 B sha `102cabc0…`; base-only 71542 `/home/ian/notthott-data/repin-71542/base/wowf-1.60.1.71542.sqlite` 147,800,064 B sha `d76c1375…`; 71619 base `/home/ian/notthott-data/repin-71619/base/wowf-1.60.1.71619-cdn.sqlite` 147,988,480 B sha `383b67f8…`; 71619 full `/home/ian/notthott-data/repin-71619/hotfix/wowf-1.60.1.71619-cdn.sqlite` 159,449,088 B sha `04421923…`.
- DBCaches: local 71542 11,194,886 B sha `5408a3ff…` (172,569/97,871/7,080); Raidbots 71542 23,572,638 B sha `c6a1e743…` (381,605/98,774/7,104); Raidbots 71619 18,548,297 B sha `e868ff18…` (225,383/98,824/7,131).
- wago: `Spell` CSVs 71542 2,291,201 B sha `6838107a…` / 33,189 rows; 71619 2,292,636 B sha `2ccd88f5…` / 33,199 rows; hotfix index 71619 3,522,186 B sha `2cc30838…` / 100,390 records; 71542 index 3,311,613 B sha `d00dca92…` / 94,580 records.
- Diffs: `/home/ian/notthott-data/repin-71619/diff-pin71542-hotfix71619.csv` (sha `1ec7f622…`, 1,164 tables, 1,163/1,164 reconciliation, `_hotfixes` duplicate exception) and `diff-base71542-base71619.csv` (sha `a7949a32…`, 1,164/1,164 reconciliation); generator `diff_tables.py`.
- Repro: export logs `/home/ian/notthott-data/repin-71619/export-base.log` (16.76 s) and `export-hotfix.log` (11.17 s), `/home/ian/notthott-data/repin-71542/export-base.log` (8.75 s); DBCache parses and the 1140089 config fetch in `/tmp` (throwaway); the spike doc `docs/evidence/WOW-DATA-ACQUISITION-SPIKE.md` for the 71542 base-source/CASC history.
- Label correction evidence: the named export’s `_meta` (`source=local`, `dbcache_sha256=5408a3ff…`, `dbcache_status=applied`) vs the rebuilt base-only `_meta` (`dbcache_sha256=4ae7ee51…`, 0 ops) and table counts (Spell 33,188 vs 32,566; Item 32,080 vs 32,013; ItemSparse 25,300 vs 19,407).

**Artifact note:** the heavy exports and diff CSVs live in `/home/ian/notthott-data/repin-71542/` and `/home/ian/notthott-data/repin-71619/`, not in the workspace and not in git. This document is the only git-tracked deliverable (committed by explicit path).