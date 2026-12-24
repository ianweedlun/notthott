# Classic Era client export — `wow_classic_era` 1.15.9.71313 (private, pinned, build-only)

Acquired 2026-12-22 for the planned live-vs-Era Diff ("New in Forever").
This is a **private** export: the SQLite file lives outside the repo under
`/home/ian/notthott-data/` and is not committed. This report records counts
and manifest metadata only — no client data values.

## Build found

| Field | Value |
|---|---|
| CDN product | `wow_classic_era` (verified; `wow_classic` is a different product, currently 5.5.4) |
| Version | `1.15.9.71313` (BuildId `71313`) |
| Build key (BuildConfig) | `e9ece7b81caa1e36953fda756d341de7` |
| CDNConfig | `923911cd4be5bfb5bda70fb7d1faef6d` |
| ProductConfig | `c9934edfc8f217a2e01c47e4deae8454` |
| Versions manifest | `https://us.version.battle.net/v2/products/wow_classic_era/versions`, seqn `4204295` (us/eu/cn/kr/tw rows identical) |
| Locale | `enUS` |
| Retrieved | 2026-12-22T19:17:51Z (first fetch); re-checked 2026-12-22T19:19:42Z — seqn and row unchanged |

## Method

Neither predecessor produced a usable source: the build-watcher card
(`t_aeda4c65`) and the cascette-rs spike (`t_69dfe8f9`) are both still
`ready`, with no runs. So this used the same forever-db CDN export path as
`scripts/spike-cdn-export.sh`, with the same private patched-copy approach
as the PTR spike (`/home/ian/wowf-ptr-1.60.2/`):

- Stock forever-db v0.2.0 is hardcoded to product `wowf` in its CLI, its
  `_meta.product`, its output filename, and its definitions snapshot. The
  PTR-spike copy already added `--product/--region/--build-config` CDN
  pinning; the Era copy additionally (a) generates a definitions snapshot
  from the pinned CDN build (`defs update --cdn`), (b) records the real
  product in `_meta.product`, and (c) names the output
  `classicera-<version>.sqlite`.
- Definitions generation was required, not optional: the embedded snapshot
  carries only wowf `1.60.1.71037` layouts, which cannot be assumed for Era
  `1.15.9.x` tables. The generated snapshot (`builds: [1.15.9.71313]`,
  WoWDBDefs commit `8121761b42268d411e6bc2a3c9294e0c93c609e3`, TACTKeys
  sha256 `5b1beaa8da6158113580c3c510e9da623708f6b0fd6911fb7cc85e3e0a62a0fc`,
  generated 2026-12-22T19:19:02Z) is kept privately with the tool workdir.
- Tool: `forever-db v0.2.0+eraspike1` (private patched copy of v0.2.0 at
  `/home/ian/classicera-export/src/forever-db-era`,
  binary `/home/ian/classicera-export/bin/forever-db-era`, isolated cache
  under `/home/ian/classicera-export/cache/`).
- Commands (pinned by BuildConfig, so the run is reproducible):
  `defs update --cdn --fresh --product wow_classic_era --region us --build-config e9ece7b81caa1e36953fda756d341de7`,
  then `export --cdn --product wow_classic_era --region us --build-config e9ece7b81caa1e36953fda756d341de7`.
  No hotfix file is applied on the CDN path.

## Export manifest (`_meta`)

| Key | Value |
|---|---|
| `product` | `wow_classic_era` |
| `build_version` | `1.15.9.71313` |
| `build_key` | `e9ece7b81caa1e36953fda756d341de7` |
| `locale` | `enUS` |
| `source` | `cdn` |
| `dbcache_status` | `missing` (**build-only, no hotfixes**) |
| `tool_version` | `v0.2.0+eraspike1` |
| `schema_version` | `2` |
| `defs_origin` | `local` |
| `defs_wowdbdefs_commit` | `8121761b42268d411e6bc2a3c9294e0c93c609e3` |
| `defs_generated_at` | `2026-12-22T19:19:02Z` |
| `defs_sha256` | `46d9cd74b0d12761aafca26a2fcaa03bbdb1a0514237644eb9b2ce413ec11568` |
| `exported_at` | `2026-12-22T19:19:18Z` |
| `tables_ok` / `tables_failed` | `967` / `0` |

Export file: `/home/ian/notthott-data/classicera-1.15.9.71313.sqlite`,
81,264,640 bytes, sha256
`5b30a7a688b51c736455f7c8b2cdf99ec10eb20f5330ce0209c0f158ff3fd595`.
`PRAGMA integrity_check` = `ok`. Definitions generation took ~13 s
(2026-12-22T19:18:52Z–19:19:05Z); the export itself took 5.95 s
(tool-reported; ~6 s wall).

## Counts

- `_tables`: 968 listed — **967 ok, 1 no_definition, 0 failed**.
  The one `no_definition` is `GarrTalent` (layout `691B34C2` not in the
  WoWDBDefs snapshot); it is listed in `_tables` but has no table in the DB.
  That is a definitions-gap finding, not a claim that Era lacks the table.
- Base rows across ok tables (`SUM(base_rows)`): **890,863**.
- Hotfix layer: **0 upserts, 0 deletes, 0 reverts, 0 errors**;
  `_hotfixes` table has 0 rows.
- Encrypted rows skipped: **6 rows, 1 missing key** (2 each in
  `UiTextureAtlas`, `UiTextureAtlasElement`, `UiTextureAtlasMember`).
  10 client keys were added during the export. Note the generated
  snapshot itself recorded 0 keys (header reads needed none); the export's
  client-key capture is what covered the encrypted sections.
- Definitions generation detail: 967 tables generated with layouts,
  307 WoWDBDefs-manifest tables absent from the Era root, 1 without a
  definition (`GarrTalent`), 0 failed.
- The DB additionally holds `_columns` with 8,205 rows (schema metadata,
  not a content table), so a raw table scan excluding
  `_meta/_hotfixes/_tables` reports 968 tables / 899,068 rows =
  890,863 content rows + 8,205 `_columns` rows.

Target-table sanity (`COUNT(*)` verified equal to `_tables.base_rows`
minus skipped rows for each):

| Table | Rows | Columns | vs build-only CDN live `1.60.1.71542` baseline |
|---|---:|---:|---|
| `ItemSparse` | 24,442 | 142 | 19,407 rows / 104 cols (Era side is larger on both axes) |
| `SpellName` | 31,249 | 2 | 32,569 rows / 2 cols (identical columns) |
| `QuestV2` | 4,807 | 2 (`ID`, `UniqueBitFlag`) | 6,635 rows / 3 cols (live adds `UiQuestDetailsThemeID`) |
| `Item` | 24,973 | 40 | — |
| `Spell` | 31,249 | 4 | — |

All three required tables exist with plausible counts and readable
schemas. (QuestV2-vs-world-v2 comparison was explicitly not required.)

Toolkit readability: `toolkit/validation/diff_exports.py` run Era-vs-Era
is clean (968 tables incl. `_columns`, 0 differences, 0 problems — the
tool opens the export normally). Run Era-vs-live-CDN-baseline it also
opens both and produces counts (473 count differences, 385 row
differences, 158 problems = 143 column-count mismatches + 15 tables
present only on the Era side). Relative to that baseline the Era export
has 953 tables in common (775 with identical column lists, 178 with
differing columns), 15 Era-only tables, and 209 live-only tables.

## Caveats

- **Build-only.** `dbcache_status=missing`: no hotfix layer was applied
  (the CDN path has no `DBCache.bin`). Do not claim hotfix-aware, and do
  not diff this against the hotfix-applied local live export
  (`wowf-1.60.1.71542.sqlite`, `dbcache_status=applied`) — that boundary
  fabricates large deltas. The like-for-like comparator is the build-only
  CDN baseline `wowf-1.60.1.71542-cdn.sqlite` (`dbcache_status=missing`).
- **Locale:** `enUS` only, as exported.
- **Schema drift is real and must be handled by the Diff tooling:**
  178 of 953 common tables have differing column lists between Era
  1.15.9 and live 1.60.1. `diff_exports.py` compares `SELECT *` by
  position, so for same-arity-but-differing columns its EXCEPT results
  are positional, not semantic. A future Diff needs column-aware,
  keyed comparison (the `diff_upgrade.py` family), not raw
  `diff_exports.py` output, for cross-branch claims.
- `GarrTalent` is missing-by-definitions-gap (see above); 6 encrypted
  rows were skipped (see above). Everything else exported `ok`.
- Pinned, not floating: the export was pinned by BuildConfig
  `e9ece7b81caa1e36953fda756d341de7`; if Blizzard republishes Era, this
  file stays `1.15.9.71313` until a new pinned acquisition replaces it.

## Next use

The Diff: build-only live `1.60.1.71542` vs this Era `1.15.9.71313`
export, for "New in Forever" — with the column-aware caveat above and
the build-only-vs-build-only rule.
