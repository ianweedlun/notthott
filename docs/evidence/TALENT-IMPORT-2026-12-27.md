# T1 — talent data import (`talent` + `talent_tab` statement kinds)

Date: 2026-12-27 · Card: `t_f82419b3` · Branch: `feat/talent-import` · Base: `1c090995930789d3756af7878c7471a15139f2e4403ae0a11ed389502379dec3`

## Owner ruling (scope decision, 2026-12-27)

Owner picked the **full talent calculator** (option 1) and confirmed **ForeverDB has a talent
calculator** (`https://foreverdb.net/classes?go=talents` — React SPA, per-class talent sections,
client-rendered). This wave = parity-needed on the player journey; our beat = JS-off-complete
SSR + per-field provenance + house tooltips + shareable builds.

This ruling is recorded here and appended to `DECISIONS-LOG.md` at land time by the
orchestrator (this card does not edit `DECISIONS-LOG.md`).

## Source schema facts (pinned client export, read-only)

Pinned export: `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, opened with
`mode=ro` (never for write). Build `1.60.1.71619`.

| Table | Rows | Columns used | Facts observed in this build |
|---|---|---|---|
| `Talent` | 432 | `ID, TierID, Flags, ColumnIndex, TabID, ClassID, SpecID, SpellID, OverridesSpellID, RequiredSpellID, CategoryMask_0/1, SpellRank_0..8, PrereqTalent_0..2, PrereqRank_0..2` | `ClassID` = 0 on all 432; `SpecID` = 0 on all 432; `SpellID` = 0 on all 432; `SpellRank_0` non-zero on all 432; rank counts per talent 1/2/3/4/5 = 85/95/88/2/162; `Flags` ∈ {0 (355), 1 (77)}; `TierID` 0..6; `ColumnIndex` 0..3; `RequiredSpellID` non-zero on 1 row (761 → 339); `OverridesSpellID` non-zero on 0 rows; `CategoryMask_0/1` non-zero on 0 rows; `PrereqTalent_N` non-zero on 65 rows (all single-prereq, at `N=0`, 39 with `PrereqRank>0`, 26 with `PrereqRank=0`); 2 rows (826, 1262) carry `PrereqRank_0=4` with `PrereqTalent_0=0`; `Description_lang` empty on all 432 |
| `TalentTab` | 27 | `ID, Name_lang, BackgroundFile, Description_lang, OrderIndex, ClassMask, SpellIconID` | 9 classes × 3 trees; `Name_lang`, `BackgroundFile`, `ClassMask`, `SpellIconID` non-empty/non-zero on all 27; `OrderIndex` ∈ {0,1,2}; `Description_lang` empty on all 27; `RoleMask` = 0; `MasterySpellID_0/1` = 0 |
| `ChrClasses` | 9 | `ID, Name_lang` (plus `ClassColorR/G/B` for later UI use) | `1 Warrior, 2 Paladin, 3 Hunter, 4 Rogue, 5 Priest, 7 Shaman, 8 Mage, 9 Warlock, 11 Druid`; every `TalentTab.ClassMask` matches exactly one class via `1 << (ChrClasses.ID - 1)` |
| `SpellName` | 33,200 | `ID, Name_lang` | 16 talents' `SpellRank_0` has no `SpellName` row |

Class mask ↔ class map (the client resolves talent class membership through
`TalentTab.ClassMask` + `ChrClasses`, since `Talent.ClassID` is 0 on every row):
`1 → 1 Warrior`, `2 → 2 Paladin`, `4 → 3 Hunter`, `8 → 4 Rogue`, `16 → 5 Priest`,
`64 → 7 Shaman`, `128 → 8 Mage`, `256 → 9 Warlock`, `1024 → 11 Druid`.

## Import rules chosen

New pure-Go importer package `head/internal/pipeline/talentimport/`
(`BuildTabStatements`, `BuildStatements`), wired into the cookbook as two additive
`RegisterKind` entries in `head/internal/pipeline/oracle/kind_b.go` (same pattern as
`zone` / `faction` / `reputation`).

Statement conventions (mirroring the other client-layer kinds): `layer = client`,
`rank = normal`, `target_build = 1.60.1.71619`, `source = client:<Table>.<Column>`
(or `client:TalentTab.ClassMask` for the resolved mask), `source_commit` and
`retrieved_at` NULL. GUID form `<kind>:<id>:<property>:1`; entities are created from
statements by the loader (`INSERT INTO entities ... SELECT DISTINCT kind, entity_id`).

Empty-vs-missing (house convention): a NULL client value leaves the property absent
(missing); a present empty text is emitted as `""` (explicit no-text); optional numeric
properties are emitted only where non-zero.

### `talent_tab` (entity per `TalentTab.ID`, 27)

| property | value | source | emitted |
|---|---|---|---|
| `name` | `Name_lang` | `client:TalentTab.Name_lang` | present (27) |
| `class_mask` | `ClassMask` | `client:TalentTab.ClassMask` | present (27) |
| `order_index` | `OrderIndex` | `client:TalentTab.OrderIndex` | present (27) |
| `spell_icon_id` | `SpellIconID` | `client:TalentTab.SpellIconID` | present (27) |
| `background_file` | `BackgroundFile` | `client:TalentTab.BackgroundFile` | present (27) |
| `description` | `Description_lang` | `client:TalentTab.Description_lang` | only where non-empty (0 in this build) |

### `talent` (entity per `Talent.ID`, 432)

| property | value | source | emitted |
|---|---|---|---|
| `tab_id` | `TabID` | `client:Talent.TabID` | 432 |
| `tier` | `TierID` | `client:Talent.TierID` | 432 |
| `column_index` | `ColumnIndex` | `client:Talent.ColumnIndex` | 432 |
| `flags` | `Flags` | `client:Talent.Flags` | 432 |
| `class_id` | `ClassID` (as authored; 0 on all rows) | `client:Talent.ClassID` | 432 |
| `class_mask_resolved` | `TalentTab.ClassMask` of the talent's `TabID` | `client:TalentTab.ClassMask` | 432 (tab always present) |
| `spell_ranks` | JSON array of non-zero `SpellRank_0..8` in rank order | `client:Talent.SpellRank_0..8` | 432 |
| `spell_id` | base rank spell = first non-zero `SpellRank_N` | `client:Talent.SpellRank_0` | 432 (see rule below) |
| `required_spell_id` | `RequiredSpellID` | `client:Talent.RequiredSpellID` | only where non-zero (1) |
| `prereq_talents` | JSON array of `{"talent_id","rank"}` | `client:Talent.PrereqTalent_0..2+PrereqRank_0..2` | only when a `PrereqTalent_N` is non-zero (65) |
| `category_mask_0` / `category_mask_1` | `CategoryMask_0/1` | `client:Talent.CategoryMask_0/1` | only where non-zero (0 / 0) |
| `overrides_spell_id` | `OverridesSpellID` | `client:Talent.OverridesSpellID` | only where non-zero (0) |
| `name` | `SpellName.Name_lang` of the base rank spell | `client:SpellName.Name_lang` | 432 (may be `""`, see rule) |

**Name resolution rule:** the base rank spell is the first non-zero `SpellRank_N`
(`N = 0..8`). In build `1.60.1.71619` `SpellRank_0` is non-zero on all 432 rows, so the
base rank spell is `SpellRank_0`. `name = SpellName.Name_lang` for that spell id. If
`SpellName` has no row for that spell id, the statement is emitted with the empty string
`""` — honest empty, never invented, never borrowed from a higher rank. 16 talents have
an empty name in this build: 134, 141, 144, 202, 413, 562, 800, 1022, 1101, 1121, 1162,
1241, 1325, 1351, 1431, 1443 (three of them carry a name on a higher rank; those names
are deliberately not used). 416 talents carry a non-empty name.

**`spell_id` (base) rule:** base rank spell = first non-zero `SpellRank_N` (equals
`SpellRank_0` for every row here). The raw `Talent.SpellID` column is 0 on all 432 rows
and therefore cannot be the base-spell pin; it is not emitted.

**Prereq JSON shape:** `[{"talent_id": <Talent.ID>, "rank": <PrereqRank_N>}]`, built in
`N = 0..2` order for each non-zero `PrereqTalent_N` with its `PrereqRank_N` (rank `0`
means "learned at any rank", as authored). A `PrereqRank_N` with no `PrereqTalent_N` is
ignored (rows 826, 1262). When no `PrereqTalent_N` is non-zero the `prereq_talents`
statement is absent (missing), not an empty array. Example serialized values as stored
in PG (JSONB): talent 32 → `[{"rank": 0, "talent_id": 29}]`; talent 36 →
`[{"rank": 2, "talent_id": 33}]`.

## Implementation (changed files)

- `head/internal/pipeline/talentimport/talentimport.go` — new importer package
  (`BuildTabStatements`, `BuildStatements`, `Options{ClientDB, TargetBuild}`).
- `head/internal/pipeline/talentimport/talentimport_test.go` — hermetic fixture test
  (in-`t.TempDir()` SQLite with `TalentTab`/`Talent`/`SpellName`) + pinned-export test
  (skips if the pinned SQLite is absent), read-only.
- `head/internal/pipeline/oracle/kind_b.go` — additive wiring only: one import line and
  two `RegisterKind("talent_tab", …)` / `RegisterKind("talent", …)` entries (mirrors the
  existing `zone`/`faction`/`reputation` registrations; no existing logic changed).
- `scripts/verify_talent_import.sh` — new verifier (`100755`).
- `docs/evidence/TALENT-IMPORT-2026-12-27.md` — this record (only new `.md`).

## Scratch rebuild + verification

Scratch database (created for this card, left in place, never prod/rollback):
`oracle_talent_t1_4d2512e1` on the local PG server (`user=notthott host=/var/run/postgresql`).
Prod `oracle_v2_b1_prod_02a730c3` was only ever queried read-only.

Command (CLI built from this worktree):

```sh
./notthott oracle build --dsn "dbname=oracle_talent_t1_4d2512e1 user=notthott host=/var/run/postgresql" \
  --retrieved-at "2026-12-26T20:30:00Z"
```

Two full rebuilds into the same scratch DB (each truncates + reloads all statements,
qualifiers, entities):

| run | wall time | statements | qualifiers | entities | reprohash (after `ANALYZE;`) |
|---|---|---|---|---|---|
| rebuild 1 | 55.84 s | 867090 | 5681 | 172292 | `9632d93947a8511461035fa9acded8f5d174defd136636d271f1b3b1ee30685e` |
| rebuild 2 | 53.69 s | 867090 | 5681 | 172292 | `9632d93947a8511461035fa9acded8f5d174defd136636d271f1b3b1ee30685e` |

Deterministic: two rebuilds → identical reprohash (`ANALYZE;` run before each reprohash,
reprohash computed read-only with `PGOPTIONS='-c default_transaction_read_only=on'`).

Import counts on the scratch DB:

- entities: `talent` = **432**, `talent_tab` = **27** (both equal the SQLite source counts,
  432 and 27 — no reconciliation needed).
- statements: `talent_tab` = **135** (`name` 27, `class_mask` 27, `order_index` 27,
  `spell_icon_id` 27, `background_file` 27, `description` 0); `talent` = **3954**
  (`tab_id` 432, `tier` 432, `column_index` 432, `flags` 432, `class_id` 432,
  `class_mask_resolved` 432, `spell_ranks` 432, `spell_id` 432, `name` 432,
  `required_spell_id` 1, `prereq_talents` 65; `category_mask_0/1` 0,
  `overrides_spell_id` 0). Total new statements = **4089**.
- provenance: all 4089 rows `layer=client`, `rank=normal`, `target_build=1.60.1.71619`,
  non-null `source`.
- delta vs prod pin (`oracle-b1-pg-2026-12-26.json`: 863001 statements / 171833 entities /
  5681 qualifiers): statements 863001 → **867090 (+4089)**, entities 171833 → **172292
  (+459 = 432 + 27)**, qualifiers 5681 → 5681 (unchanged). Every pre-existing kind's
  statement count is identical between prod and scratch; non-talent statements,
  qualifiers and non-talent entities are byte-identical (md5 of ordered rows matches on
  both DBs: statements `58914e953ceb80182d713f20228e4ab7`, qualifiers
  `97d1f2c6be2c6b322562ea4870d46883`, entities `457cb321da1dbfbe6b76d74dbcce0129`).

## Eval suite (323 rows) on scratch, read-only

`NOTTHOTT_DSN="dbname=oracle_talent_t1_4d2512e1 user=notthott host=/var/run/postgresql"
PGOPTIONS='-c default_transaction_read_only=on' go test -count=1 ./...` → **exit 0**
(40 packages ok). Ask eval log line:
`ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0`; offline routing
`matched=300/300 (across all 323 CSV rows)`. No pre-existing test or eval CSV was edited.

## Verify script

`scripts/verify_talent_import.sh` (`100755`): `PORT` gate accepts any integer
1024..65535 except 8123 and refuses an already-bound port per `ss -tln`; no HTTP server
is needed or started (the port gate proves the universal rule only). `DSN` (default the
scratch DB above, also honors `SCRATCH_DSN` / `NOTTHOTT_DSN`) is always read-only
(`PGOPTIONS` env + DSN `options`, never `SET`). It runs `ANALYZE;` + reprohash, then an
inline-Python cross-check against the pinned SQLite (read-only): entity/statement counts,
per-property statement counts, provenance, all-27 tab values, all-432 talent field values,
a deterministic 20-talent sample (prereq + spell-rank statements vs raw `Talent` rows),
and the empty-name / spell-rank-element / prereq / required-spell rollup. The two-rebuild
reprohash determinism gate runs when the target DB name starts with `oracle_talent_t1_`
(`SKIP_REBUILD=1` skips it); any other DB name is refused for rebuild.

Observed runs:

- `PORT=19033 bash scripts/verify_talent_import.sh` → exit 0, 15 PASS / 0 FAIL / 0 SKIP,
  rebuild hashes identical `9632d939…`.
- `PORT=19192 bash scripts/verify_talent_import.sh` → exit 0, 15 PASS / 0 FAIL / 0 SKIP.
- Refusal checks: `PORT=8123` → exit 2 (`refused_port_range`); bound `PORT=19034` → exit 2
  (`port_already_in_use`).

## T2 / T3 plan hook

- **T2 (surface):** class → three-tree talent calculator page rendered server-side (JS-off
  complete) from the new statements: tabs by `order_index`, talents on a tier × column grid
  (`tier` 0..6 top-down, `column_index` 0..3), rank pips from `spell_ranks`, prerequisite
  links from `prereq_talents` (rank 0 = any rank), class badge from `class_mask_resolved`
  mapped through `ChrClasses`, per-field provenance drawer (layer `client`, source
  `client:Talent.*` / `client:TalentTab.*` / `client:SpellName.Name_lang`, build
  `1.60.1.71619`), honest empty names for the 16 unnamed talents, house tooltips
  (`data-notthott="spell:<id>"`) on spell names and `[Name]` bracket links, JSON link.
- **T3 (calculator + registration):** register `talent`/`talent_tab` in search/APIV1
  kinds, shareable build payload (deterministic encoding of talent → rank), remaining
  point budget math, and eval rows for class/tree queries (added, never loosened).
