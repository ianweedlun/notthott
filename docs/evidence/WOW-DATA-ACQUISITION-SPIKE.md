# WOW-DATA-ACQUISITION-SPIKE — Spell 71542: install-free pipeline + Raidbots DBCache delta

**Status:** spike complete (data-only, private). Doc-only; no server changes, no export edits, no data committed.
**Date:** 2026-12-23 (UTC).
**Build under study:** `1.60.1.71542` (`wowf`, enUS), BuildConfig `8974db196b2e67b4609f41ce1a88f552`, CDNConfig `923911cd4be5bfb5bda70fb7d1faef6d`.
**Definitions:** WoWDBDefs commit `3a7954cfb8ee4f1132c83cd1859753294ee8964b`, 1,161 tables.
**Pinned export:** `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` — `Spell` = 33,188 rows, `dbcache_status=applied`, `dbcache_sha256 5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`.
**Local DBCache:** `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Cache/ADB/enUS/DBCache.bin` — 11,194,886 B, sha256 `5408a3ff…`, 172,569 entries, 97,871 distinct record keys, 7,080 pushes, header build 71542 / v9.
**Raidbots DBCache (fetched for this spike):** 23,572,638 B, sha256 `c6a1e743bd7f56c4257090295c48f82225c1dd0262171817f2db9549c7e600a3`, 381,605 entries, 98,774 distinct record keys, 7,104 pushes, header build 71542 / v9.

## 0. Headline

1. **The install-free pipeline's hotfix mechanics are proven.** replaying `Spell` through the pinned forever-db engine applies the local DBCache deterministically (1,926 upserts / 88 deletes / 11 reverts / **0 errors**) and applies the hotfix layer deterministically; every difference from the pin traces to a base-source defect documented in §3.
2. **The CDN base is not faithful for `Spell` at 71542.** the 71542 CDN `Spell.db2` (FDID 1140089, 1,909,898 B, sha256 `c75bb20fb5d065233b428744a34a4ec8bc0a0fa85564e3243679d36a96c8cf5a`) is a `WOWSTATIC_1_60_1_70399`-stamped blob with **32,566** rows — 622 IDs fewer than the pin and 623 rows fewer than the wago.tools CSV (33,189; the set difference is 622 because one CDN ID is absent from the CSV). Replaying the local DBCache onto it yields 32,614 rows: **574 pin IDs are absent**, 0 value diffs.
3. **The wago.tools CSV is not a byte-exact base either.** it has the right 33,189 IDs, but (a) it normalizes CRLF→LF, producing 2,067 value diffs against the pin that are line endings only, and (b) it retains 3 IDs the pin lacks (`308853`, `464808`, `464847`) that **no DBCache entry touches**. CSV base + local DBCache → 33,191 rows.
4. **The Raidbots build-71542 DBCache is verified and is a genuine enrichment, not a superset.** hash/size/entry counts match the report exactly. Whole-cache delta: **97,710 shared records, 1,064 only-there, 161 only-local, 61 differing payloads, +26 pushes / +2 pushes**. For `Spell` specifically: 2,087 → 4,226 entries, 2,025 → 2,058 winning records, **33 only-there, 0 differing**, +7 pushes; replay adds **8 previously absent spell IDs** (`1337177`, `1337178`, `1337215`, `1337225`, `1337226`, `1337371`, `1337373`, `1337374`) with 0 value diffs.
5. **Verdict: augment, do not replace.** Keep the local DBCache as authority when present; use Raidbots 71542 as a pinned fallback/upgrade behind a diff gate. It is not a superset (161 records only-local, 61 differing payloads) and its verification status is not published per file. The 61 diffs are 47 post-index newer pushes, 9 unverifiable (record absent from the 71542 index), and 5 same-push status conflicts in `BroadcastText`.

**The step-2 "zero diffs" target was not met exactly, and that is the spike's main finding:** no install-free base available today reproduces the pinned export byte-exactly for `Spell`. The replay engine is sound; the bases are not. §3 gives the residuals and the decision needed.

---

## 1. Method and toolchain

- **Replay engine:** `forever-db` v0.2.0 (`bnema.dev/forever-db`), used unmodified for its own pipeline: `cdn.Open` (CASC/BLTE), `dataset.Load` (WDC5 decode + TACT keys), `hotfix.Parse`/`hotfix.Apply` (v9 XFTH: 44-byte header, 32-byte entries, winner per record = last by `(Push, file order)`; status 1 replaces, 2 deletes, 3 reverts). Two scoped commands were added in a scratch copy of the tool source (`cmd/spellreplay`, `cmd/csvreplay`) to load a single table; they call the same packages and schema writer as the stock exporter. The stock CLI has no single-table flag and `--cdn` only exports the latest build.
- **Bases:** (a) CDN 71542 built directly from its published BuildConfig/CDNConfig because `/v2/products/wowf/versions` no longer lists 71542 (only 71619); configs are MD5-verified by the tool. (b) wago.tools `/db2/Spell/csv?build=1.60.1.71542` (pre-hotfix build file). (c) wago.tools CASC FDID 1140089 (same size/row count/stamp as the CDN blob but a different sha256: `991304c6…` vs `c75bb20f…`; both decode to 32,566 rows).
- **Throwaway rule:** every replay wrote a new sqlite in the spike scratch dir (`replay_local.sqlite`, `replay_raidbots.sqlite`, `replay_csv_local.sqlite`, `base_only.sqlite`, `base_71619.sqlite`). The pinned export was opened read-only and never modified. All throwaway DBs were deleted after the spike; this doc is standalone.
- **Data handling:** no Blizzard data was committed. The doc carries counts, IDs, URLs and hashes only.

---

## 2. Step 1 — wago.tools endpoint verification (exact URLs + sizes)

| # | Endpoint (GET) | Bytes | sha256 | Verified content |
|---|---|---:|---|---|
| 1 | `https://wago.tools/db2/Spell/csv?build=1.60.1.71542` | 2,291,201 | `6838107a915053b4c1595f7b4ba83ab92efe9170ee106b83cfa39a0d2ce0e731` | CSV, header `ID,NameSubtext_lang,Description_lang,AuraDescription_lang`; **33,189 data rows, 33,189 unique IDs**, min 1 / max 1,336,678 |
| 2 | `https://wago.tools/api/casc/1140089?download&version=1.60.1.71542` | 1,909,898 | `991304c6e9a5b23d4bead8f8c0b93e8ce5dcd509b267ef25c15f595aa104e544` | WDC5, filename `spell.db2`, build stamp **`WOWSTATIC_1_60_1_70399`**; decodes to **32,566** Spell rows |
| 3 | `https://wago.tools/db2/hotfixes/csv?build=1.60.1.71542` | 3,311,613 | `d00dca926402a469cb6d96772eeb43dfc2d498cb5fbc7c9ce0676f44feba114d` | index only, header `ID,Tablename,Object_ID,Flags,PushID`; **94,580 records**, 369 distinct tables, `SPELL` 2,809, 1,585 distinct pushes spanning **112,414–115,155**. Values are not included, per the task. |
| 4 | `https://wago.tools/api/info/1140089` | — | — | JSON; `wowf` latest for this FDID is **1.60.1.70630** (md5 `5509b6af7264997cd763a70f5c871a63`), **not** the bytes served for 71542 — “latest” is not build-precise. |
| 5 | `https://us.version.battle.net/v2/products/wowf/versions` | 752 | — | Plain pipe table; **only 71619** is listed (BuildConfig `2544a6cb…`, CDNConfig `3a7c581f…`). 71542 is no longer published here. |

**Findings from step 1**

- The report's “versions endpoint returns 71542 with BuildConfig 8974db19…” is **stale**: the live table returns only 71619. 71542 was reached by constructing the build from its published hashes and letting the tool MD5-verify the configs.
- The CASC fetch and the CDN fetch for FDID 1140089 at 71542 return **70399-stamped blobs with 32,566 rows**, not the 33,189-row table the CSV exposes. The CASC blob (sha `991304c6…`) differs from the CDN blob (sha `c75bb20f…`) despite identical size/row count/stamp, so wago.tools' own CASC and CSV endpoints disagree about the same FDID/build.
- The hotfix index is a **record index, not values**, and its push window ends at 115,155 — 54 pushes below the 115,209 push that explains most of the 61-record delta, and far below the 17,056,203 push in the Raidbots cache. It can corroborate *which* records a push touched, not *what* the new value is.

---

## 3. Step 2 — base + local DBCache replay vs the pinned export

### 3.1 Results

| Base | Base rows | Local DBCache replay | Final rows |
|---|---:|---|---:|
| CDN 71542 `Spell.db2` (sha `c75bb20f…`) | 32,566 | upserts 1,926 / deletes 88 / reverts 11 / errors 0 | **32,614** |
| wago.tools Spell CSV (33,189 IDs) | 33,189 | upserts 1,926 / deletes 88 / reverts 11 / errors 0 | **33,191** |
| **Pinned export** | — | — | **33,188** |

### 3.2 Diffs vs the pin

| Comparison | Only in replay | Only in pin | Value diffs |
|---|---:|---:|---:|
| CDN replay vs pin | 0 | **574** | 0 |
| CSV replay vs pin | **3** (`308853`, `464808`, `464847`) | 0 | **2,067** (all CRLF↔LF) |
| Raidbots replay vs CDN replay | **8** (`1337177`, `1337178`, `1337215`, `1337225`, `1337226`, `1337371`, `1337373`, `1337374`) | 0 | 0 |
| Raidbots replay vs pin | 8 | 574 | 0 |

### 3.3 Why zero was not reached

- **CDN base:** the 71542 CDN `Spell.db2` is a 70399-stamped 32,566-row blob. The local DBCache adds 48 net IDs (32,614 − 32,566) but cannot recover the 574 pin IDs that are not in the base and are not in either DBCache. The pin therefore was **not** built from this blob. The 8 IDs the Raidbots cache adds are among the missing set; the other ~566 remain missing with either cache.
- **CSV base:** the ID set is the pin's plus 3 rows (`308853`, `464808`, `464847`). None of those 3 has any entry in either DBCache (0 entries each), so the hotfix layer cannot remove them — the pin's base must have lacked them. Separately, 2,067 string values differ only by `\r\n` vs `\n`: the CSV normalizes line endings, so it is not a byte-faithful base for multiline text.
- **Pin consistency flag (inference, tagged):** the pin contains 574 IDs absent from the 71542 CDN blob and unreachable via either DBCache; 620 of the 622 CSV-only IDs are among the pin's set. Either the pin's base is a different 71542 `Spell.db2` (~33,189 rows, CRLF) or the export merged another source. **This must be settled before the pin is used as a golden**, because step 2's whole point was to reproduce it.

**Conclusion for step 2:** the replay engine is correct and deterministic (identical upserts/deletes/reverts on both bases, 0 errors, same 2,025 Spell winners in the local cache), but the available install-free bases are defective for `Spell` at 71542: the CDN/DB2 base is 622 rows short, and the CSV base is line-ending-normalized and 3 rows short of the pin's deletion set. Zero diffs require a verified 71542 `Spell.db2` (33,189 rows, CRLF) or acceptance of the CSV with documented normalization.

---

## 4. Step 3 — Raidbots build-71542 DBCache: receipt, delta, replay

### 4.1 Receipt (verified)

- URL: `https://storage.googleapis.com/raidbots-static/wow/71542/enUS/DBCache.bin`
- 23,572,638 B; sha256 `c6a1e743bd7f56c4257090295c48f82225c1dd0262171817f2db9549c7e600a3` — **exact match to the report**.
- Header: `XFTH`, v9, build **71542**; 381,605 entries; 98,774 distinct record keys; 7,104 distinct pushes; max push 17,069,085.
- Local for contrast: 11,194,886 B, sha256 `5408a3ff…`, 172,569 entries, 97,871 keys, 7,080 pushes, max push 17,069,085.

### 4.2 Cache-level delta (record key = table hash + record ID; winner = last by push/order)

| Metric | Local | Raidbots | Delta |
|---|---:|---:|---:|
| Entries | 172,569 | 381,605 | +209,036 |
| Distinct record keys | 97,871 | 98,774 | +903 |
| Shared keys | 97,710 | — | — |
| Only in Raidbots | — | 1,064 | — |
| Only in local | 161 | — | — |
| Differing winner payloads (shared) | — | — | **61** |
| Pushes | 7,080 | 7,104 | +24 |
| Pushes only in Raidbots / only local | — | — | **26 / 2** |

The report's ~61 / ~1,064 / ~161 / ~26 are **confirmed** (the 2 local-only pushes are also confirmed). The 61 sit in 10 tables: `CooldownSetSpell` 28, `SpellMisc` 11, `ItemSparse` 5, `BroadcastText` 5, `Item` 4, `ItemSearchName` 4, `PlayerCondition` 1, `SpellEffect` 1, `CooldownSetLinkedSpell` 1, `SpellCooldowns` 1. **None is in `Spell`.**

### 4.3 Spell-scoped delta and replay

| Spell metric | Local | Raidbots |
|---|---:|---:|
| Entries | 2,087 | 4,226 |
| Winning records | 2,025 | 2,058 |
| Only in Raidbots / only local | — | **33 / 0** |
| Differing payloads | — | **0** |
| Pushes | 225 | 232 (+7) |

Replay on the same CDN base (so the base cannot explain the difference):

| Replay | Final rows | vs local replay |
|---|---:|---|
| CDN base + local DBCache | 32,614 | — |
| CDN base + Raidbots DBCache | 32,622 | **+8 IDs, 0 value diffs, 0 only-local** |

All 33 only-there Spell records are status-1 upserts: 8 name IDs absent from the CDN base (the row-count gain) and 25 name IDs already present (value refreshes, no row-count change). The Raidbots cache therefore **adds 8 previously absent spell IDs** to `Spell` and changes **no** existing `Spell` value.

### 4.4 Should the Raidbots cache replace/augment the local DBCache?

**Augment, not replace** (recommended):
- It is a strict enrichment for `Spell` (+33 records, +7 pushes, 0 payload conflicts) and adds 8 real spell IDs that the local cache and the CDN base lack.
- But it is **not a superset**: 161 keys only-local, 61 differing payloads across 10 tables, and 1,064 records only-there overall. Replacing would silently drop 161 local records and override 61 payloads with third-party values whose verification status is unpublished.
- It is a **third-party snapshot**, not a per-realm client capture, and “may include pushes newer than the build_id”. It must be pinned by sha256 + build + entry count and diffed on every use.

---

## 5. Step 4 — Cross-checking 3 sample diffs against wago.tools hotfix-aware pages

Method: the index (`/db2/hotfixes/csv?build=1.60.1.71542`) carries `Tablename/Object_ID/PushID` but no values, and covers pushes 112,414–115,155 only. Classification rules:
- **newer-hotfix (index-confirmed):** the record is in the index and the Raidbots push is ≤ 115,155 and listed for it.
- **newer-hotfix (post-index):** the record is in the index under an older push, but Raidbots carries a push > 115,155 that the index does not cover.
- **unverifiable:** the record is absent from the 71542 index entirely.
- **cache-status conflict:** both caches cite the same push but disagree on status (data vs invalid/revert).

Of the 61 differing records: **47 post-index newer-hotfix, 9 unverifiable, 5 cache-status conflict** (all 5 `BroadcastText`, same push, local status 1 vs Raidbots status 3).

| Sample | Local | Raidbots | Index evidence | Classification |
|---|---|---|---|---|
| `CooldownSetSpell` 199646 | push 113539, status 1 | push **115209**, status 1 | index row 42090 → push 113539 only; 115209 not in index | newer-hotfix (post-index) |
| `Item` 278987 | push 114977, status **3** (revert) | push **17056203**, status 1 (data) | index row 93606 → push 114977 only | newer-hotfix (post-index; un-revert) |
| `BroadcastText` 329658 | push 112864, status 1 | push 112864, status **3** (invalid) | index rows 2231/33026 → push 112864 | **cache-status conflict** (same push) |

Interpretation: the large majority of the 61 is Raidbots carrying pushes **newer than the 71542 index snapshot** (115,209 and 17,056,203), not corruption. The 9 unverifiable records are simply not in the build index. The 5 `BroadcastText` rows are a genuine same-push status disagreement between the two caches — the only category that warrants a direct look before adopting Raidbots wholesale.

---

## 6. Step 5 — Recommendation and upgrade-drift policy

### 6.1 Hotfix source

1. **Local DBCache remains authority when present** (it is the client capture for our build/realm, sha-pinned).
2. **Raidbots 71542 is a pinned fallback/upgrade**, adopted only through the diff gate below; never as a silent swap.
3. **Never mix namespaces:** the Raidbots `forever` alias is build 71619 (18,548,297 B, sha `e868ff18…`) and must not be used for 71542 data.
4. **Pin every cache** by sha256 + build + entry count + distinct-key count, and record the provenance line next to every exported table (build/locale/hotfix source).

### 6.2 Upgrade-drift policy when a new build lands

1. **Pin and verify:** fetch the new build's DBCache, assert sha256/size/build/entry counts against the published manifest; record what is *not* verified (per-file verification status).
2. **Diff the caches** (table+ID keys, winners by push/order): report entries, distinct keys, shared/only-there/only-local/differing, and push deltas (only-there/only-local pushes). Expect the numbers to grow with build age; treat unexplained status conflicts as blockers.
3. **Replay a canary set** (`Spell`, plus 2–3 high-churn tables such as `Item`, `SpellMisc`, `BroadcastText`) through the new cache on a fixed base and diff against the pinned export. Accept only if every diff is explained by a new push and no canary value regresses.
4. **Re-check the base source first.** The 71542 CDN `Spell.db2` is a 70399-stamped 32,566-row blob while the CSV and pin imply ~33,189. Before any build-scale rollout, validate CDN vs CASC vs CSV row counts/hashes per table; a base that is short by hundreds of rows will masquerade as a hotfix delta.
5. **Gate the swap:** replace the local cache only if the diff shows the Raidbots file is a strict superset for the canary tables and the status-conflict class is empty or explicitly accepted; otherwise augment (use Raidbots entries only where local has none, and log every override).
6. **Keep the old cache** for one build and retain the diff report; historical validation reports are dated evidence and are never edited to change a verdict.

### 6.3 Open decisions (owner)

1. **Base source:** which 71542 `Spell.db2` is authoritative — CDN blob (32,566), wago CSV (33,189, CRLF-normalized), or the client capture. The pin's 574-ID gap must be resolved before the pin is a golden.
2. **Adoption level:** fallback/upgrade (recommended) vs sole authority for the Raidbots cache.
3. **CSV as base:** whether to tolerate CRLF normalization + 3 undeleted rows, or require a full DB2 base.
4. **Verification status:** whether to require a verified (not unverified) Raidbots file before adoption; the per-file status is not published.

---

## 7. Reproduction

Scratch paths (all outside git, all throwaway DBs deleted after the spike):

- Tool source scratch copy: `/home/ian/wowf-ptr-1.60.2/src/forever-db` with `cmd/spellreplay` (CDN or raw WDC5 + DBCache → sqlite) and `cmd/csvreplay` (CSV base + DBCache → sqlite). Built with `GOFLAGS=-mod=mod go build -o /tmp/spellreplay ./cmd/spellreplay`.
- Fetched inputs: `spell_wago.csv` (2,291,201 B), `spell.db2` (CASC, 1,909,898 B), `spell_71619.db2` (1,910,498 B), `dbcache_raidbots_71542.bin` (23,572,638 B), `hotfixes_index.csv` (3,311,613 B).
- Key commands:
  - `/tmp/spellreplay -build-config 8974db196b2e67b4609f41ce1a88f552 -cdn-config 923911cd4be5bfb5bda70fb7d1faef6d -hotfixes <local DBCache> -out replay_local.sqlite`
  - `/tmp/spellreplay -build-config 8974db196b2e67b4609f41ce1a88f552 -cdn-config 923911cd4be5bfb5bda70fb7d1faef6d -hotfixes dbcache_raidbots_71542.bin -out replay_raidbots.sqlite`
  - `/tmp/csvreplay -csv spell_wago.csv -hotfixes <local DBCache> -out replay_csv_local.sqlite -wdc5 spell.db2`
  - `/tmp/spellreplay -raw spell.db2 -out base_only.sqlite` (CDN blob sanity: 32,566 rows)
- The v9 parser used for the cache-level delta reads the 44-byte header and 32-byte entries exactly as `pkg/hotfix/reader.go` (magic/region/push/unique/table_hash/record_id/size/status/data), keys records by `(table_hash, record_id)`, and takes the winner by `(Push, file order)` with statuses 1/2/3 eligible.

**Walkback:** the throwaway sqlite files (`replay_local.sqlite`, `replay_raidbots.sqlite`, `replay_csv_local.sqlite`, `base_only.sqlite`, `base_71619.sqlite`, `client_replay.sqlite`) were deleted; the pinned export was never modified; no data was committed; the doc is standalone.

---

## 8. Out of scope

- Implementing the pipeline in-repo, committing code/data, or any server/export change.
- Bulk Blizzard data in git; redistribution of extracted data (separate owner decision).
- Tables other than `Spell` for the replay (the cache-level delta covers all tables, but only `Spell` was replayed).
- Other builds/products (71619 was fetched only as a cross-check), PTR/beta, legal advice.
- The removed legal-gate structure is not re-litigated here.

---

## 9. Evidence log

- wago.tools: `/db2/Spell/csv?build=1.60.1.71542` (2,291,201 B, sha `6838107a…`), `/api/casc/1140089?download&version=1.60.1.71542` (1,909,898 B, sha `991304c6…`, stamp 70399, 32,566 rows), `/db2/hotfixes/csv?build=1.60.1.71542` (3,311,613 B, sha `d00dca92…`, 94,580 records), `/api/info/1140089` (wowf latest 70630, md5 `5509b6af…`), `/v2/products/wowf/versions` (71619 only).
- CDN: FDID 1140089 at 71542 via BuildConfig `8974db19…` / CDNConfig `923911cd…` → 1,909,898 B, sha `c75bb20f…`, 32,566 rows, stamp `WOWSTATIC_1_60_1_70399`. 71619 CASC blob: 1,910,498 B, sha `5cc3787f…`, 32,576 rows.
- Raidbots: `/wow/71542/enUS/DBCache.bin` → 23,572,638 B, sha `c6a1e743…`, v9, 381,605 entries, 98,774 keys, 7,104 pushes.
- Local DBCache: 11,194,886 B, sha `5408a3ff…`, 172,569 entries, 97,871 keys, 7,080 pushes.
- Pinned export: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`, `Spell` 33,188, `dbcache_status=applied`, `dbcache_sha256 5408a3ff…`.
- Engine: `forever-db` v0.2.0, defs commit `3a7954cfb8ee4f1132c83cd1859753294ee8964b`, 1,161 tables, embedded defs origin.
- Replay stats (both bases, local cache): 1,926 upserts / 88 deletes / 11 reverts / 0 errors; Raidbots cache on the CDN base: 1,959 upserts / 88 deletes / 11 reverts / 0 errors.