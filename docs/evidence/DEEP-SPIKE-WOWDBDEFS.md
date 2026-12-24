# Deep spike: WoWDBDefs — DB2 definitions for our 1,161 tables at 1.60.1.71542

**Task:** `t_bf9ea66d` — stage-2 deep spike for shortlist #6 in `docs/evidence/TOOLS-LANDSCAPE.md`
(commit `c3f8844`). **Date accessed:** 2026-12-22 (UTC). **Research only** — no
application code, no importer, no data committed; `docs/evidence/TOOLS-LANDSCAPE.md` and
`PLAN.md` untouched.

**Headline.** Coverage is effectively total: **1,161 / 1,161 tables (100.0%)**
have a current WoWDBDefs definition whose layout hash equals our export's
layout hash, and every one of those layout blocks explicitly lists
`BUILD 1.60.1.71542`. **9,394 / 9,394 SQL columns (100.0%)** have a matching
DBD field at the same ordinal; **9,388 / 9,394 (99.94%)** match the current
definition on name/kind/bits/id/relation/ref. The remaining 4
tables differ only because our export was built from a stale embedded snapshot
(2026-11-21, commit `3a7954c…`): 4 columns renamed and 2 foreign-key targets
added upstream since. The `SpellCastTimes no_definition` in our PTR diff is
exactly that snapshot lag, **not** an upstream gap — current master has
`LAYOUT A8FAAB20 / BUILD 1.60.2.71567` (restored real column names 16 minutes
after the build merge). WoWDBDefs merges a new Forever build **~2.5 minutes**
after it appears on Blizzard's CDN (median; 42 merges since 2026-09-16, 39 by
`QartemisT`, 3 by `Marlamin`). Verdict: **consume** for validation and schema
metadata (it is already the source of our export's column names via
`forever-db`); the only real work is pinning, attribution, refreshing the
snapshot per build, and deciding which extra metadata (locstrings, comments,
FK graph, enum/flag labels) to expose.

This report quotes **IDs, counts and field names** from our private layers
(`wowf-1.60.1.71542.sqlite` and the PTR probe export) and never row values.

---

## 0. Pin, artifact, access date

| | |
| --- | --- |
| Repository | <https://github.com/wowdev/WoWDBDefs> (public) |
| Commit read | **`8121761b42268d411e6bc2a3c9294e0c93c609e3`** — “Update SpellCastTimes.dbd”, Marlamin, `2026-12-19T01:05:22Z` (`2026-12-19 02:05:22 +0100`). `master` HEAD at access. |
| Manifest pin | `manifest.json` at that commit: 1,351 entries, 150,374 B, sha256 `212f048090155e4370e93038d084d9bd6da1315c6ae6e34c6615c20d6ed589ba` |
| Repo metadata (GitHub API, seen 2026-12-22 19:00Z) | ★349, forks 128, open issues 8, pushed_at `2026-12-19T01:05:42Z`, default branch `master`, 3,650 commits, working tree ≈ 28.5 MB (`definitions` 26 MB, `meta` 1.6 MB, `code` 572 KB, `manifest.json` 148 KB); clone 92 MB incl. `.git` |
| Definitions observed | **1,351** `definitions/*.dbd` files, **191,024** lines; **1,161** of them are our tables; `manifest.json` lists **1,351** entries |
| Other content | `meta/` (1.6 MB): `mapping.dbdm` (615 lines), 172 `.dbde` enum files (11,029 lines), 191 `.dbdf` flag files (2,849 lines); `code/` (C#, Python, Lua, `wowdbdefs.sublime-syntax`); `exedumper/`; `analytics/`; `schlumpf/` |
| Local pin copy | `/home/ian/notthott-external/WoWDBDefs` @ `8121761` (outside the repo, not committed) |
| Our comparison layer | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`: 1,161 data tables (`_tables` all `ok`), 9,394 `_columns` rows, 1,161 + 4 meta tables, 156,950,528 B; `_meta`: `build_version=1.60.1.71542`, `build_key=8974db196b2e67b4609f41ce1a88f552`, `source=local`, `dbcache_status=applied`, `exported_at=2026-12-22T01:34:11Z`, `tool_version=v0.2.0`, `defs_origin=embedded`, `defs_wowdbdefs_commit=3a7954cfb8ee4f1132c83cd1859753294ee8964b`, `defs_generated_at=2026-11-21T15:04:31Z`, `defs_sha256=b1599503477195004b00481ba8e77a0a1f9ae150adce6e9e659885c24d94eef1` |
| Embedded snapshot | `/home/ian/wowf-ptr-1.60.2/src/forever-db/pkg/defs/data/forever.json.gz` (81,382 B): 1,161 tables, **1 layout per table**, `builds=["1.60.1.71037"]`, sha256 `ba5104a0745144964fc9eddb57e5890da7ac7b82e494885732641e768f14e961` |
| PTR probe layer | `/home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite`: 1,161 catalog rows (1,160 `ok` + `SpellCastTimes no_definition`), 9,391 `_columns`; same defs pin; `build_key=9014e1bae2db2fbab584501f1ad5e600`, `exported_at=2026-12-22T14:09:43Z` |

**Pin finding.** Pin the **full commit SHA** (`8121761…`) and the manifest
sha256, not `master` and not a tag. The repo tags every merge-style build
(`202612180101`, `202612190105`, …) but those are timestamps, not semver.

---

## 1. What exactly does it give? (measured at the pin)

- **Per table, a `.dbd` file** (`definitions/<TableName>.dbd`): a `COLUMNS`
  block declaring each column once (`int` / `float` / `string` / `locstring`,
  optional FK `<ForeignTable::ForeignColumn>`, optional `// comment`, optional
  `?` unverified marker), followed by version **blocks** separated by blank
  lines. Each block carries one or more `LAYOUT` hashes, one or more `BUILD`
  lines (single builds, lists, or ranges), an optional `COMMENT`, and the
  ordered field list with annotations `$id$`, `$relation$`, `$noninline$`,
  sizes `<8|16|32|64>` (`u` prefix = unsigned) and arrays `[N]`.
- **`manifest.json`**: one entry per known DB2 (`tableHash`, optional
  `tableName`, `db2FileDataID`/`dbcFileDataID`). Our 1,161 tables: name present
  1,161/1,161, `tableHash` equals our `_tables.table_hash` 1,161/1,161,
  `db2FileDataID` equals our `_tables.fdid` 1,161/1,161. The other 190 manifest
  entries are tables not in our Forever client (e.g. `Achievement_Criteria`,
  `AreaGroup`, `AnimationNames`).
- **`meta/`** (a second, separate metadata format — see `meta/README.md`):
  `mapping.dbdm` links `Table::Column` to an enum, flag set, or colour; the
  enum/flag files define labels with optional comments and per-build overrides.
  **615 mapping lines**, of which **580 match columns in our 1,161 tables**
  (518 distinct columns, **259 tables**): 287 `ENUM` lines, 249 `FLAGS`, 44
  `COLOR`; 536 named references, all 536 with an existing `.dbde`/`.dbdf` file;
  71 conditional mappings (e.g. `Item::SubclassID` by `Item::ClassID=0..20`),
  188 array-indexed refs (`ItemBonus::Value[0]`, …).
- **Language/format**: plain text, human-readable, parser code in C#/Python/Lua
  (BSD-3-Clause). Builds cover 7.3.5.26654+ per README; Forever versions seen
  in `definitions/QuestV2.dbd` and `SpellCastTimes.dbd` include
  `1.60.1.69876 … 1.60.1.71542` and `1.60.2.71347`, `1.60.2.71567`.
- **Pinned scope**: the repo is the canonical schema source; it carries no
  row data, no client files, no secrets.

---

## 2. Licence / attribution / pin

**Exact file:** `LICENSE.md` at repo root (read at `8121761`). It splits:

- **CC BY-SA 4.0** (`LICENSE.md` §“Data License”): subfolders `.devcontainer`,
  `.github`, `analytics`, **`definitions`**, `schlumpf`.
- **BSD-3-Clause** (`LICENSE.md` §“Code License”): subfolders `code`,
  `exedumper`.
- GitHub API reports `license: Other / NOASSERTION` because the file is a
  custom composite — not a reason to doubt `LICENSE.md`.
- **Ambiguity to record:** `LICENSE.md` enumerates subfolders only; `meta/`,
  `manifest.json`, `README.md`, `UPDATING.md` are **not explicitly named**.
  Conservative reading: `meta/` and `manifest.json` are the repo's “Data”
  (same CC BY-SA 4.0); do not ship them under BSD/AGPL. Flag as an open
  decision if we ever redistribute them.

**Obligations for us** (factual summary, not legal advice):

- `definitions/*.dbd` and any derived definitions/schema metadata are
  **Adapted Material** under CC BY-SA 4.0. If we share them (repo file,
  public schema endpoint, exported SQLite), the adapted definitions data must
  stay under **CC BY-SA 4.0** (or a CC-listed compatible license: BY-SA 4.0+,
  or **GPLv3** — Creative Commons' definitive list, accessed 2026-12-22,
  <https://creativecommons.org/compatible-licenses/>; **AGPL-3.0 is not on
  that list**). Do **not** relicense the definitions snapshot as AGPL-only.
- Keep the schema data as a **separately-licensed data artefact** with its own
  notice (exactly how `forever-db` does it: its README line 119 and
  `pkg/defs/data/README.md` say the snapshot is CC BY-SA 4.0 while its code
  is AGPL; `forever-db defs show --json` emits
  `attribution: {definitions: "WoWDBDefs contributors", license: "CC-BY-SA-4.0",
  source: "https://github.com/wowdev/WoWDBDefs"}`).
- **Attribution to add** (`THIRD_PARTY-NOTICES.md`, currently has QuestieDB
  only; add a WoWDBDefs section once): creator “WoWDBDefs contributors”, repo
  URL, license link, disclaimer reference, pin commit `8121761…` (2026-12-19),
  and a note that we convert/derive definitions (indicate changes). The same
  credit + license link belongs in provenance output (our `_meta` currently
  records `defs_wowdbdefs_commit`, `defs_origin`, `defs_generated_at`,
  `defs_sha256` — no attribution line; `manifest.py` likewise has no notice
  field).
- **Can files be committed?** `definitions/` is public CC BY-SA data (not
  Blizzard data), so vendoring a pinned DBD snapshot is legally coherent with
  attribution — but house rule says no bulk data in git and the repo is AGPL;
  prefer keeping the checkout external and fetching at build time, or commit
  only a small derived schema JSON with the CC BY-SA notice. That is an owner
  decision (see §Open decisions).
- **BSD-3 code** (`code/Python`, `code/C#`): if we adapt their parser, keep
  copyright notice + license text; we do not need it — our parser is small
  and the Go exporter already implements the format.

**Pin string:** `wowdev/WoWDBDefs@8121761b42268d411e6bc2a3c9294e0c93c609e3`
(2026-12-19; manifest sha256 `212f0480…`). The export that produced our current
sqlite is pinned to `3a7954cfb8ee4f1132c83cd1859753294ee8964b` (2026-11-20,
“Merge 12.1.7.71087”), snapshot generated 2026-11-21.

---

## 3. Era / format fit with `1.60.1.71542` — measured coverage

Method: a Python parser mirroring `forever-db/pkg/dbd/dbd.go` (`Parse`,
`Select`, `definition`) and `internal/schema/schema.go` (`Columns`), run over
all 1,161 tables; compared to `_tables` (`layout_hash`, `table_hash`, `fdid`)
and `_columns` (all 9,394 rows). `Select()` semantics: **layout hash first**
(any block), then build-range fallback (`pkg/dbd/dbd.go:233`). Files parsed in
**0.47 s** (1,161 `.dbd` files). Raw results in the task workspace
(`master_coverage.json`); commands in §Sources.

### 3.1 Tables and columns (current master `8121761`, target `1.60.1.71542`)

| Measure | Result |
| --- | ---: |
| Tables with a `.dbd` file of the same name | **1,161 / 1,161 (100.0%)** |
| Tables whose export `layout_hash` is in a `LAYOUT` line | **1,161 / 1,161 (100.0%)** |
| …matched by `layout` (not build fallback) | 1,161 (all) |
| …whose layout block explicitly lists `BUILD 1.60.1.71542` | **1,161 / 1,161 (100.0%)** |
| `manifest.json` name + tableHash + FileDataID match | 1,161 / 1,161 each |
| SQL columns with a DBD field at the same ordinal | **9,394 / 9,394 (100.0%)** |
| Tables exact on name/kind/bits/id/relation/ref | **1,157 / 1,161 (99.66%)** |
| SQL columns exact on all metadata | **9,388 / 9,394 (99.94%)** |

**The only differences vs current master** (because our export's embedded
snapshot is from 2026-11-20 and upstream has since refined names/targets):

| Table | Our column (`_columns`) | Current master | Note |
| --- | --- | --- | --- |
| `PlayerExpectedStat` | `Field_1_60_1_69876_006` | `BaseItemLevel` | upstream rename, commit `dde11d3` 2026-12-02 (Shauren, PR #280) |
| `SkillLineAbility` | `Field_5_5_4_67090_014_0`, `_1` | `CharacterPoints_0`, `CharacterPoints_1` | upstream rename |
| `SuperDistrictSetCollection` | `Field_1_60_1_69876_001` | `UnlockFlags` | upstream rename |
| `TerrainType` | `FootstepSprayRun`, `FootstepSprayWalk` have `ref_table=NULL` | `ref_table=SpellVisualEffectName`, `ref_column=ID` | upstream relation added |

Against the **embedded snapshot that actually produced the export**, all
9,394 columns across all 1,161 tables match exactly (verified table-by-table
against `pkg/defs/data/forever.json.gz`; 0 mismatches). So the export is
internally complete; the 6-column drift is only “snapshot vs today's master”.

### 3.2 PTR build `1.60.2.71567` against current master

Same parser over the PTR probe's 1,161 catalog rows / layout hashes:
**1,161 / 1,161** have a `.dbd`, **1,161 / 1,161** layout hashes are in a
`LAYOUT` line, and **1,161 / 1,161** blocks explicitly list `BUILD 1.60.2.71567`.
`SpellCastTimes` layout `A8FAAB20` resolves to fields
`$noninline,id$ID<32>, Base<32>, PerLevel<32>, Minimum<32>` (the 1.60.1.71542
export had 3 columns `ID, Base, Minimum`; `PerLevel` was absent there). The
only reason our PTR export missed it is the stale snapshot (§4).

### 3.3 Structure of the 9,394 covered columns (current master)

| Dimension | Measured |
| --- | ---: |
| DBD fields in the 1,161 selected blocks | **8,001** |
| SQL columns after array expansion | **9,394** |
| Scalar fields | 7,580 |
| Array fields → expanded SQL columns | **421 fields → 1,814 SQL columns** in **210 tables**; lengths 2–38 (top: 3×127, 2×124, 4×61; longest `LiquidType.Float[38]`) |
| `id` fields | 1,161 (one per table; all 1,161 have `is_id=1`; synthetic ID never needed) |
| `noninline` fields | 1,125 (of which `relation`: 263) |
| relation (`$relation$`) fields | 447 (447 SQL columns in 447 tables) |
| FK columns with `ref_table`/`ref_column` | **2,787 (29.7% of 9,394)** across **886 tables**; 2,406 are plain FKs (`is_relation=0`), 66 relation-annotated columns have no FK target in the DBD |
| distinct FK target tables | **483**, of which **14 are not in our export**: `FileData, AreaGroup, WorldSafeLocs, WorldState, SoundEntries, ObjectEffectPackage, GarrFollItemSet, HelmetGeosetVisData, ObjectEffectGroup, Package, SkillTiers, SoundKitName, SpellIcon, TrophyType` |
| nominal widths (fields) | int signed 4,890 (8/16/32/64 = 345/155/4,388/2), uint 1,480 (8/16/32/64 = 561/404/505/10), float 1,106, string/locstring 525; widths span 8/16/32/64 = 906/559/5,999/12 |
| strings in selected blocks | **419 `locstring` fields** (251 tables) + 106 plain `string` fields = 535 SQL `kind='string'` columns |
| fields with a comment | **555** in **287 of 1,161** selected blocks (6.9% of 8,001) |
| placeholder names `Field_x_x_x_xxxxx_nnn` | **652 fields in 247 tables** (8.1% of selected fields); 3,047 column declarations marked `?` across the 1,161 files |
| block-level `COMMENT` lines | 11 files; `//` comments appear in **325 / 1,351** files overall |

### 3.4 Biggest gaps / mismatches (what the definitions do *not* give us)

1. **Snapshot staleness is the only real mismatch today.** The exporter's
   embedded snapshot is built for one build (`builds=["1.60.1.71037"]`) and
   keeps **one layout per table** (`generate.go:229`;
   `Builds: []string{in.Version}` at `generate.go:136`). Layouts happen to be
   identical for 1,160 tables between 71037 and 71542, so the 71542 export is
   complete; 3 renamed columns + 1 FK table lag today's definitions, and the
   PTR build's one new layout breaks. Re-generating against the current build
   closes this.
2. **Localized strings are flattened and untagged.** 419 `locstring` fields in
   251 tables become one SQLite TEXT column each (`Name_lang`,
   `Display_lang`, …) holding the export locale (`enUS`; `_meta.locale`).
   `_columns.kind` is `string` for both locstring and plain string, so schema
   metadata cannot tell a localized field from a plain one without re-reading
   the DBD; there is no other-locale column in the export.
3. **Packed fields are decoded but not representable in metadata.** DBD
   declares nominal sizes only (8/16/32/64); the actual per-field bit width is
   in the WDC5 file header (`pkg/wdc5/header.go:140`, `fieldStruct.bits`) and
   the decoder masks to it (`pkg/wdc5/dense.go:277-298`). `_columns.bits` stores
   the nominal DBD width (0 for strings), not the per-build packed width. Bit
   packing works end-to-end (all 1,161 tables decode; `skipped_rows` only for
   encrypted sections), but a schema page must not claim `bits` means “bits
   actually stored in 71542”.
4. **Comments are stripped and never exported.** `dbd.go:57` `stripComment`
   removes `// …` before parsing; `dbd.go:132` ignores `COMMENT` lines. The
   comments are genuinely useful schema prose — e.g. `ActionBarGroupEntry.Type`
   “0 = InventorySlotID, 1 = SpellID”, `ActionBarGroupEntry.Action`
   “Depending on Type: 0: ???, 1: Spell::ID”, `AnimaCable.Flags`
   “&1: use 6 instead of 1 positions per node”, `Achievement.LegacyAfterTimeEvent`
   “category changes clientside to Legacy (15234) after this TimeEvent is
   passed”. 555 such fields across 287 tables are currently invisible.
5. **`meta/` enums/flags/colours are unused.** 615 mappings; 580 hit our
   columns (518 distinct columns / 259 tables), with 536 named refs backed by
   172 enum + 191 flag files (13,878 value lines). 71 mappings are conditional
   on another column's value and 188 are array-indexed. This is the largest
   untouched metadata value: e.g. labels for `Flags` bitfields and `Enum`
   columns that today render as bare integers.
6. **Placeholder / unverified names.** 652 selected fields in 247 tables are
   still `Field_<ver>_<idx>` placeholders (top: `AnimaCable` 33,
   `AnimaMaterial` 28, `LightDataGlobalVolumeFog` 28, `LightParams` 23,
   `WaterfallData` 19); 3,047 column declarations are marked `?`. Any schema
   UI must mark these as *unverified/placeholder*, not present them as truth.
7. **Relations resolved only at column level.** The exporter records
   `ref_table`/`ref_column` (2,787 columns) and `is_relation` (447), and
   decodes non-inline relations from the relationship section
   (`pkg/wdc5/dense.go:319-350`); 14 FK targets are not in our export and 66
   relation columns have no target table in the DBD. No join graph is exposed
   in our toolkit today (`diff_upgrade.py:89-98` and
   `verify_upgrade_diff.py:55-60` use only `_columns.is_id`).
8. **`manifest.json` vs client.** 190 manifest tables are not in our export;
   not a coverage gap, but a filter when building table lists.

---

## 4. The known gap: `SpellCastTimes` `no_definition` on PTR `1.60.2.71567`

**Is there a DBD with that build?** **Yes — now.** On current master
`definitions/SpellCastTimes.dbd` begins:

```
COLUMNS
int ID
int Base
int PerLevel
int Minimum

LAYOUT A8FAAB20
BUILD 1.60.2.71567
$noninline,id$ID<32>
Base<32>
PerLevel<32>
Minimum<32>
```

**Exact cause and timeline** (all times UTC):

| When | Event |
| --- | --- |
| 2026-11-20 23:27 | WoWDBDefs `3a7954c…` (“Merge 12.1.7.71087”) — the commit our `forever-db` binary embedded |
| 2026-11-21 15:04 | embedded snapshot generated from a local 1.60.1.71037 client: `builds=["1.60.1.71037"]`, 1,161 tables, **1 layout each** |
| 2026-12-19 00:47:04 | Blizzard CDN publishes PTR build `1.60.2.71567` (`wow_classic_beta`); its `wowf`/`SpellCastTimes` file header carries a **new layout hash `A8FAAB20`** |
| 2026-12-19 00:49:47 | `3a665b4` “Merge 1.60.2.71567” (QartemisT) adds `LAYOUT A8FAAB20 / BUILD 1.60.2.71567` with placeholder columns `Field_1_60_2_71567_000..002?` |
| 2026-12-19 01:05:22 | `8121761` “Update SpellCastTimes.dbd” (Marlamin, **15m35s later**) replaces the placeholders with `Base, PerLevel, Minimum` |
| 2026-12-22 14:09:43 | our PTR `--cdn` probe export runs with the **embedded** snapshot (commit `3a7954c…`): `SpellCastTimes` row in `_tables` = `no_definition`, error `layout A8FAAB20 not in the definitions snapshot`, `layout_hash=A8FAAB20`; table not materialised |

So the failure is a **four-week-old pinned snapshot** that stores only the
layout matched at its generation build. `Select()` checks layout hashes first
(any block) and only then build ranges, but `A8FAAB20` existed nowhere in the
snapshot. It is **not** a claim that 1.60.2 removed cast times, and it is not
an upstream gap: upstream had the layout at 00:49Z (and fixed names at 01:05Z),
**three days before** our PTR export. Row `SpellCastTimes` layout hash in the
PTR file was still read correctly (`_tables.layout_hash=A8FAAB20`), so the
table was requested and skipped rather than written empty — the exporter's
documented behaviour (`pkg/dataset/table.go:66-73`).

**Why a plain `defs update` with our live client may not fix a PTR export:**
`forever-db defs update --dir <install>` calls `install.Detect(dir)` and
`casc.Open(inst)`, generating layouts from the **installed client's** build
(`cmd/defs.go:69-92`, `pkg/defs/generate.go:85-136`). We have a live
`1.60.1.71542` install (`/home/ian/Games/battlenet/drive_c/Program Files (x86)/
World of Warcraft`, confirmed build key `8974db19…`), not a 1.60.2.71567 PTR
install. Generating a snapshot for the PTR branch therefore needs a PTR
client install, a hand-built snapshot, or a small change to read layouts
straight from the downloaded DBDs/CDN files. That is a tool limitation to
record, not a definition gap.

---

## 5. Maintenance, liveness, update lag

- **Liveness (seen 2026-12-22 19:00Z):** last commit `8121761` at
  `2026-12-19T01:05:22Z`; `pushed_at 2026-12-19T01:05:42Z`; 3,650 commits;
  ★349, 128 forks, 8 open issues. CI: `.github/workflows/validate.yml` runs
  `DBDefsValidator` on every push/PR (`dotnet run --project …/DBDefsValidator`
  against `definitions/`), plus `dump_and_merge.yml`, `release_defs.yml`,
  `dbdefslib_deploy.yml`. Contributors (GitHub API): Marlamin 1,834,
  QartemisT 932, bloerwald 443, barncastle 101, Dorovon 57, Shauren 45, …
  **Bus factor for Forever: 2** (QartemisT and Marlamin authored all 42
  `Merge 1.60.x` commits; Marlamin also owns `meta/` updates).
- **Update cadence for Forever builds:** **42** “Merge 1.60.x” commits to
  `definitions/` between 2026-09-16 and 2026-12-19 (all Forever history;
  months: Sep 8, Oct 17, Nov 11, Dec 6). Median gap between merges: **45.0 h**
  (all 1.60 branches), **45.4 h** for 1.60.1; longest gap 221.7 h. Recent:
  71542 Dec 18, 71347 (PTR) Dec 15, 71427 Dec 14, 71346 Dec 9, 71309 Dec 5.
  The last 14 merges are all QartemisT except three Marlamin manual merges
  (70938, 70959 and misc).
- **Average lag after a new build:** measured against Blizzard CDN creation
  timestamps from `https://wago.tools/api/builds` (product `wowf` for live,
  `wow_classic_beta` for the 1.60.2 PTR; `created_at` field, accessed
  2026-12-22). All 22 `wowf` builds and all 21 1.60.x `wow_classic_beta`
  builds have a matching `Merge <version>` commit. **Median lag = 2.4 min
  (live) / 2.6 min (PTR); QartemisT merges range 1.3–3.2 min.**
  Two Marlamin manual exceptions: `1.60.1.70938` 7h12m and `1.60.1.70959`
  3h55m. One reused version (`1.60.1.70245` live on Oct 13) had already been
  defined 7 days earlier for PTR. Examples: 71542 created `2026-12-18
  00:58:07` → merged `01:01:13` (3.1 min); 71567 created `2026-12-19
  00:47:04` → merged `00:49:47` (2.7 min). **Caveat:** merge time is when the
  build line/block lands; placeholder names can be refined later
  (`SpellCastTimes` +15m35s; several 12.x/older fields weeks later), and the
  user-visible “average” assumes a new layout does not require pattern
  reverse-engineering (UPDATING.md warns major-format changes can stall).
- **Auto-update per build:** yes, `forever-db defs update --dir <install>
  [--fresh] [--offline]` downloads the WoWDBDefs master tarball
  (`https://codeload.github.com/wowdev/WoWDBDefs/tar.gz/refs/heads/master`,
  `pkg/sources/sources.go:37`) and TACTKeys into `$XDG_CACHE_HOME/forever-db`,
  validates/extracts `manifest.json` + `definitions/*.dbd` only
  (`sources.go:327-360`), reads the installed client, writes
  `<data dir>/defs.json.gz` which overrides the embedded snapshot, and merges
  with the previous snapshot by default (`README.md:53-55`; `cmd/defs.go:57-128`;
  `pkg/defs/defs.go:41-42,329`). `forever-db defs show --json` prints origin,
  builds, commit, generation time, table/layout/key counts and the attribution
  object. **Integration point: build-watch card `t_aeda4c65`** (status ready)
  should, on a new live build alert, run `defs update --dir <install>` then
  re-export; the exporter already surfaces `no_definition` in `_tables` and
  suggests it. Limitations: needs the local install of that build (so PTR needs
  a PTR install or a tool change as in §4), needs network for `defs update`
  (not for export), and `--offline` uses only the cached tarball.

---

## 6. How `forever-db` / our exporter consumes them today (cite)

Our export's named columns come from the embedded snapshot inside the
`forever-db` binary (`/home/ian/go/bin/forever-db`, `v0.2.0`; source checkout
`/home/ian/wowf-ptr-1.60.2/src/forever-db`, AGPL-3.0-or-later):

- **Parse:** `pkg/dbd/dbd.go:57` (`stripComment`), `Parse` → `COLUMNS` map +
  blocks; `:233` `Select(layout, version)` matches **layout hash first**, then
  build range; `:253` `definition()` maps `int/float/locstring/string` to
  `db2.Kind` (`locstring` → `KindString`), sets `IDColumn`, keeps
  `RefTable/RefColumn`, `Relation`, `NonInline`, `Array`, `Bits`.
- **Snapshot generation:** `pkg/defs/generate.go:85` `Generate` reads each
  DB2's WDC5 header layout hash, calls `file.Select(layout, version)`
  (`:217`), stores exactly one layout per table (`:229`) and
  `Builds: [in.Version]` (`:136`), recording
  `Source.WoWDBDefsCommit` (`:216`). `decoded` volume: 1,161 tables.
- **Export schema:** `internal/schema/schema.go:58` `Columns(def)` turns each
  field into SQL columns (`Name_0…` arrays, synthetic `ID` only when the DBD
  has no id field); `internal/schema/schema.go:156` defines `_columns`
  (`table_name, column_name, ordinal, dbd_name, array_index, kind, bits,
  is_id, is_relation, ref_table, ref_column`); `internal/export/writer.go:128-189`
  writes it. `_tables` records `table_hash`, `layout_hash`,
  `matched_by='layout'`, `status`, `error`, row/hotfix counts
  (`pkg/dataset/dataset.go`, `pkg/dataset/table.go:66-73`).
- **Lookup at export:** `internal/export/export.go:156` calls
  `defs.Effective(opts.OutDir)` (local override `defs.json.gz` else embedded);
  `pkg/dataset/table.go:66-73` marks `no_definition` if the layout hash is not
  in the snapshot.
- **Update path:** `pkg/sources/sources.go:37,91,229,327` downloads/caches the
  master tarball with ETag and commit id, extracts only `manifest.json` and
  top-level `definitions/*.dbd`; `cmd/defs.go:57-128` implements `defs update`
  and the merge; `cmd/export.go` wires `--cdn`/local export; `README.md:53-64,
  114-119` documents the commands, `_meta` keys, and the CC BY-SA 4.0
  snapshot licence; `pkg/defs/data/README.md` states
  `forever.json.gz` is CC BY-SA 4.0 and how to regenerate it.
- **What our toolkit reads today:** only `_meta` (`schema.py`, `manifest.py`)
  and `_columns.is_id` in the validation harness (`toolkit/validation/
  diff_upgrade.py:89-98`, `verify_upgrade_diff.py:55-60`). Nothing exposes
  `ref_table/ref_column`, comments, locstring flags or `meta/` labels.

---

## 7. Closed/private data needed?

- WoWDBDefs itself: **public GitHub**, no key, no login, no paid source;
  `codeload` tarball + raw files are fine (no scraping/ToS issue; it is the
  project's own repo).
- `defs update`: network to GitHub codeload + TACTKeys (`wowdev/TACTKeys`),
  **and a local client install** to regenerate layouts. We have the live
  `1.60.1.71542` install (`.build.info` Version `1.60.1.71542`, build key
  `8974db19…`) and the private export sqlite; we do **not** have a
  `1.60.2.71567` client install (the PTR export is `--cdn` only).
- Validation/schema-metadata parsing against our export: fully offline (DBD
  checkout + sqlite; 0.47 s for 1,161 files).
- Our export `_meta` already carries the pins (`defs_wowdbdefs_commit`,
  `defs_origin`, `defs_generated_at`, `defs_sha256`); no closed data beyond
  what is already local.

---

## 8. Toolchain + effort to consume

- **Format/runtime:** plain text `.dbd`; Python 3 stdlib parser ≈ 150–200
  lines (our measurement parser parses all 1,161 files in **0.47 s**;
  1,351 files still <1 s). No dependency, no sidecar service.
- **Size:** definitions 26 MB (1,351 files, 191,024 lines), `meta/` 1.6 MB,
  manifest 148 KB. Clone 92 MB incl. `.git`; a sparse checkout of
  `definitions/` + `manifest.json` (+ `meta/` if used) is enough.
- **Fits our toolkit** (Python/SQLite): schema metadata can be produced as a
  derived sidecar table or JSON, or validated in `toolkit/validation/`.
  Re-exporting data already uses the `forever-db` Go binary (no new binary).
- **Time to first useful result:** minutes (checkout at pin + 0.5 s parse +
  compare to `_tables`/`_columns`).

---

## 9. Field-level provenance story

WoWDBDefs is **schema-level**, not row/field-value provenance. What it can
attach to each column:

- source definition commit (`8121761…`), applicability (layout hash or build
  range), `matched_by` (`layout` vs `build`), original `dbd_name` /
  `array_index` / nominal `kind` / `bits` / `id` / `relation` / `ref_table` /
  `ref_column`, verified vs `?` / `Field_…` placeholder, optional comment,
  optional enum/flag/colour mapping with labels and conditional context.

What we must add ourselves: **build + locale + hotfix state** (in `_meta` and
per-export manifest, already there), retrieval time, freshness of the snapshot,
and a user-facing status. Under Notthott's empty-vs-missing rules:

- a placeholder/`?` column must render as “definition unverified” (explicit
  metadata gap), not as a confident name;
- a `no_definition` table must render as **missing definition for layout
  `XXXXXXXX` at commit `…`** (as `_tables.error` already does), never as
  “table empty”;
- a `ref_table` whose target is absent from our export (14 targets) must
  render “join target not exported/missing”, not silently hide the link;
- an enum/flag label absent from `meta/` is missing metadata, not value 0.

---

## 10. Risks

- **Maintenance / abandonment:** healthy on 2026-12-22 (last push 3 days
  before access; nightly/daily automation; CI validator), but Forever-specific
  coverage is carried by **two people** (QartemisT 39/42, Marlamin 3/42 since
  2026-09-16). A new expansion/format change can stall the dumper (UPDATING.md
  documents the pattern-break failure mode); placeholder fields persist
  (652 in 247 of our tables). Mitigation: keep the snapshot/commit pinned,
  auto-check coverage per export, and treat `no_definition` as a dated gap
  record rather than a data claim.
- **Build-pin drift:** the real failure mode we already hit — an embedded
  snapshot tied to 71037 silently leaves a 71567 layout undefined. Always
  record `defs_wowdbdefs_commit` / `defs_generated_at` / `defs_sha256` and
  re-run coverage after every build.
- **Licence:** CC BY-SA 4.0 share-alike applies to the definitions data and
  derived schema metadata. Keep them separately licensed (CC BY-SA 4.0) with
  attribution and change notice; AGPL-3.0 is **not** a CC-listed compatible
  license for the adapted data (BY-SA 4.0+/GPLv3 are; the adaptation can stay
  under BY-SA 4.0). `meta/` and `manifest.json` are not enumerated in
  `LICENSE.md` — treat as Data, and note the ambiguity before redistributing
  them. Blizzard-text caveat is unchanged (definitions are community schema,
  not Blizzard content); do not imply endorsement.
- **Data quality:** unverified names (`?`/`Field_…`), 14 FK targets absent
  from our export, 66 relation columns without a target, nominal vs packed
  bits. Rendering them as truth would violate provenance-first rules.
- **PTR gap:** `defs update` reads the installed client; a PTR-only build
  has no generation path today. Do not assume “update fixes PTR” without a
  PTR install or a tool change.

---

## 11. Verdict + smallest first step

**Verdict: consume** — not as a new data layer, but as the **schema source of
truth** for validation and exposed metadata. It is already consumed at export
time by `forever-db`; the next value is:

1. Keep it pinned and refresh the snapshot per build as part of the
   build-upgrade runbook (trigger from build-watch `t_aeda4c65`:
   `forever-db defs update --dir <install>` → re-export → check `_tables`
   has 0 `no_definition`).
2. Expose a small **schema metadata** surface derived from `_columns` + the
   pinned DBD + `meta/`: column list with kind/bits/`ref_table`, locstring
   flag, comments, enum/flag labels, and explicit `unverified`/`placeholder`
   /`missing` states. Publish it with a CC BY-SA 4.0 notice and attribution;
   keep our code AGPL-3.0.
3. Add WoWDBDefs to `THIRD_PARTY-NOTICES.md` and to provenance output
   (`_meta` commit already exists; add attribution/license string like
   `forever-db defs show`).
4. Validation: on every export, compare the snapshot/export table + column
   metadata against the pinned DBD (detect stale snapshot, renamed columns,
   missing FK targets, `no_definition`).

**Smallest first step (one card):** write `toolkit/validation/
check_defs_coverage.py` (~150 lines, stdlib) that parses
`wowdev/WoWDBDefs@8121761` (`definitions/` + `manifest.json`) and reads an
export's `_tables`/`_columns`, then prints/records: 1,161/1,161 tables with a
defined layout, 9,394/9,394 columns, exact matches, renamed columns, missing
FK targets and `no_definition` rows. Run it on
`wowf-1.60.1.71542.sqlite` (expected: 100% coverage, 4 renames, 2 FK
additions) and on the PTR probe (expected: report `SpellCastTimes` as the
snapshot-lag gap that current master defines). Also add the WoWDBDefs
attribution block to `THIRD_PARTY-NOTICES.md` in the same card. The
`defs update` + PTR re-export proof can be the next card, because it needs a
decision about the PTR install/tool path.

**What would change the verdict:** (a) the live branch regularly leaves
tables `no_definition` for more than a day despite `defs update` (then
definitions lag makes it a broken dependency, not a schema source); (b)
maintainers stop covering Forever (no 1.60.x merge within ~a week of a build)
or the repo becomes unmaintained; (c) licence/attribution of `meta/` turns out
restrictive for public redistribution; (d) the exporter stops shipping a
snapshot or changes the `_columns` contract.

---

## 12. Out of scope

- No importer/checker code, no schema-API implementation, no changes to
  `docs/evidence/TOOLS-LANDSCAPE.md`/`PLAN.md`, no data or DBD files committed.
- No evaluation of Polestar Forge's `dbd.rs` (separate spike #4), no
  `code/Python` or C# parser adoption, no C# DBDefsValidator run.
- No PTR client install, no `forever-db defs update` run, no re-export; those
  belong to follow-up cards.
- No other expansions than Forever 1.60.x; no legal opinion beyond the
  licence facts recorded in §2.

## 13. Open decisions (owner / follow-up)

1. **Commit vs fetch the definitions:** vendor a pinned `definitions/` +
   `manifest.json` snapshot in-repo (CC BY-SA 4.0 data with notice), or keep
   the checkout external and fetch at build time / only commit a small derived
   schema JSON? (House rule favours external; open decision.)
2. **Which metadata to expose publicly:** `_columns` only, or also comments
   (555 fields), locstring flags (419 fields), and `meta/` enum/flag labels
   (518 columns / 259 tables). Product UX vs 1.6 MB extra data and share-alike
   notice.
3. **Placeholder policy:** show `Field_x_x_x_xxxxx_nnn` names with an
   “unverified” badge, hide them, or fall back to ordinal names.
4. **PTR definitions path:** obtain a 1.60.2 PTR client install, allow
   `defs update` to generate from the CDN export cache, or accept PTR-only
   `no_definition` rows as dated gaps.
5. **Attribution placement:** `THIRD_PARTY-NOTICES.md` only, or also in the
   public site footer/API `schema` provenance (required when schema metadata
   is shared).

---

## Sources & reproducibility (accessed 2026-12-22, ~19:00 UTC)

- Repo: <https://github.com/wowdev/WoWDBDefs>; clone at
  `/home/ian/notthott-external/WoWDBDefs`, `git rev-parse HEAD` =
  `8121761b42268d411e6bc2a3c9294e0c93c609e3`; `LICENSE.md`, `README.md`,
  `UPDATING.md`, `meta/README.md`, `manifest.json` read there.
- GitHub API: `https://api.github.com/repos/wowdev/WoWDBDefs`,
  `/contributors`, `/commits?per_page=1` (2026-12-22).
- Build timestamps: `https://wago.tools/api/builds` (2026-12-22; products
  `wowf` / `wow_classic_beta`, field `created_at`).
- CC compatible-license list: <https://creativecommons.org/compatible-licenses/>
  (2026-12-22).
- Exporter source: `/home/ian/wowf-ptr-1.60.2/src/forever-db` (`pkg/dbd/dbd.go`,
  `pkg/defs/{defs,generate}.go`, `pkg/sources/sources.go`, `internal/schema/
  schema.go`, `internal/export/{export,writer}.go`, `pkg/dataset/table.go`,
  `pkg/wdc5/{header,dense}.go`, `cmd/{defs,export}.go`, `README.md`,
  `pkg/defs/data/README.md`, `NOTICE`).
- Measurements: workspace
  `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_bf9ea66d/`
  (`measure.py`, `master_coverage.json`, `builds.json`); run
  `python3 …/measure.py` (reads both sqlite exports and the DBD checkout;
  private, not committed). Coverage numbers in §3 come from that run; PTR
  numbers from the same parser over
  `/home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite`.
- Our prior evidence: `toolkit/validation/UPGRADE-DIFF-02-PTR.md` §
  “`SpellCastTimes` is gone” (2026-12-22), `toolkit/validation/VALIDATION-RUN-03.md`
  (local install path), `toolkit/validation/diff_upgrade.py`,
  `toolkit/validation/verify_upgrade_diff.py`.
