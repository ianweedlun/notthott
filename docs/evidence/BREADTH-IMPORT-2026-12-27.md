# Breadth mega-import — `mount`, `title`, `holiday` statement kinds

Date: 2026-12-27 · Card: `t_b7828481` · Branch: `feat/breadth-import` ·
Base: `85ecff0377fb4c5141331f4c4ec89b67d7ed5450e9fd1c5318e9295205af3081`
(verified = deployed prod: `/home/ian/notthott-serve/deploy` HEAD is that commit).

## Owner ruling (scope decision, 2026-12-27)

Owner: **"Years? WoW Forever has been out for months. We gotta catch up."**

Breadth catch-up of held-but-unwired surfaces is in scope. `HELD-DATA-FEASIBILITY-2026-12-23.md`
§8 measured the held client tables: **mounts 144**, **titles 41**, **consumables 2,484**
(already served via the #376 surface — no import needed), **events/holidays 23**.
This card imports the three remaining kinds (`mount`, `title`, `holiday`) as canonical
statements; their **surfaces ship as follow-up cards** (`/mounts`, `/titles`, `/events`).
This ruling is recorded here (this card does not edit `DECISIONS-LOG.md`).

## Source schema facts (pinned client export, read-only)

Pinned export: `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, opened with
`mode=ro` (never for write). Build `1.60.1.71619`.

| Table | Rows | Columns measured (full `PRAGMA table_info`) | Facts observed in this build |
|---|---|---|---|
| `Mount` | 144 | `Name_lang, SourceText_lang, Description_lang, ID, MountTypeID, Flags, SourceTypeEnum, SourceSpellID, PlayerConditionID, MountFlyRideHeight, UiModelSceneID, MountSpecialRiderAnimKitID, MountSpecialSpellVisualKitID` | `Name_lang` populated on **144/144**; `SourceText_lang` empty on 144/144; `Description_lang` empty on 144/144; `SourceSpellID` non-zero on 144/144, resolves `SpellName` **139/144**; `MountTypeID` non-zero 144; `Flags` 0×85 / non-zero 59; `SourceTypeEnum` −1×142, 2×1, 8×1 (non-zero 144); `PlayerConditionID` non-zero 6; `UiModelSceneID` non-zero 144 (4×138, 44×6); `MountSpecialRiderAnimKitID` non-zero 1 (37708); `MountFlyRideHeight` 0×144; `MountSpecialSpellVisualKitID` 0×144 |
| `SpellName` | 33,200 | `ID, Name_lang` | 5 `Mount.SourceSpellID` values have no `SpellName` row: 1290805, 1292482, 1309246, 1309248, 1309250 (mounts 2971, 2978, 3112, 3113, 3114) |
| `CharTitles` | 41 | `ID, Name_lang, Name1_lang, Mask_ID, Flags` | `Name_lang` populated 41/41 (raw `%s` character-name placeholder preserved; e.g. ID 144 `Bloodsail Admiral %s`); `Name1_lang` populated 41/41 and identical to `Name_lang` on 40/41 (differs on ID 1312: `[DNT] Test %s` vs `DNT Test %s`); `Mask_ID` non-zero 41/41 (1..40 plus 111); `Flags` 0×13, 4×28. **No `AssignedByQuestID` or other quest/unlock column exists in this build** |
| `Holidays` | 23 | `ID, Region, Looping, HolidayNameID, HolidayDescriptionID, Priority, CalendarFilterType, Flags, Duration_0..9, Date_0..25, CalendarFlags_0..9, TextureFileDataID_0..2` | `HolidayNameID` resolves `HolidayNames` **18/23**; 5 rows have `HolidayNameID = 0`: IDs 1, 161, 281, 1879, 1896 (honest empties); `Region` non-zero 1 (ID 62 = 1); `Looping` non-zero 3 (1840–1842); `HolidayDescriptionID` non-zero 19; `Priority` non-zero 12; `CalendarFilterType` non-zero 21 (0×2); `Flags` 0×3 / 1×18 / 3×2; `Duration_0` non-zero 21 (0 on IDs 1, 181); `Duration_1` non-zero 3 (336 on 1840–1842); `Duration_2..9` 0×23; `Date_0` non-zero 23/23, `Date_1..19` sparse non-zero (9,9,8,8,8,8,8,8,7,7,7,6,6,6,6,5,5,1,1), `Date_20..25` 0×23; `CalendarFlags_0` non-zero 18 (all value 3), `CalendarFlags_1..9` 0×23; `TextureFileDataID_0` non-zero 13, `_1` 11, `_2` 11. All indexed non-zero runs are contiguous from index 0 (verified for every row, no gaps) |
| `HolidayNames` | 16 | `ID, Name_lang` | source of holiday names (18/23 joined); 5 unresolved holidays stay honest empty |
| `HolidayDescriptions` | 17 | `ID, Description_lang` | 19/23 `Holidays.HolidayDescriptionID` rows join; the description **text is not imported** by this card (only the id is emitted; see follow-ups) |

### Grounding correction (measured vs card brief)

The card brief said `Mount.Name_lang` was EMPTY on samples and that titles carried an
`AssignedByQuestID`-style aux column. Measured on the pinned export, **neither is true**:
- `Mount.Name_lang` is populated on all 144 rows; it is `SourceText_lang` and
  `Description_lang` that are empty on all 144. On the 139 rows whose `SourceSpellID`
  resolves `SpellName`, `Name_lang` equals `SpellName.Name_lang` on every row (0 diffs);
  the 5 unresolved mounts still carry a raw `Mount.Name_lang` (`Translocation`,
  `Swift Hyjal Stag`, `[PH] Purple Prideclaw`, `[PH] Brown Prideclaw`,
  `[PH] White Blue Prideclaw`). Per the card's explicit name rule the display `name`
  stays `SpellName` of `SourceSpellID` (5 honest empties, matching the §S5 surface plan
  "139/144, 5 unresolved shown as gap"); the raw `Mount.Name_lang` is additionally
  emitted as `name_lang` so the 5 authored names are not lost.
- `CharTitles` has no `AssignedByQuestID` column in this build; the schema is
  `(ID, Name_lang, Name1_lang, Mask_ID, Flags)`. The emitted aux columns are
  `mask_id`, `flags` and `name_alt` (the differing `Name1_lang`).

## Import rules chosen

New pure-Go importer package `head/internal/pipeline/breadthimport/`
(`BuildMountStatements`, `BuildTitleStatements`, `BuildHolidayStatements`), mirroring
`talentimport` (#377/#382). Wired additively into
`head/internal/pipeline/oracle/kind_b.go` as three `RegisterKind` entries
(`mount`, `title`, `holiday`) beside the existing `zone`/`faction`/`reputation`/
`talent_tab`/`talent` registrations — same file, same `resolveClientDBForB(ctx)` +
`ctx.TargetBuild()` pattern, no existing lines changed.

Statement conventions (identical to `talentimport`): `layer = client`,
`rank = normal`, `target_build = 1.60.1.71619`, `source = client:<Table>.<Column>`
(or the join source for a resolved name), `source_commit` and `retrieved_at` NULL.
GUID form `<kind>:<id>:<property>:1`; entities are created from statements by the
loader (`SELECT DISTINCT kind, entity_id`).

Empty-vs-missing (house convention): a NULL client value leaves the property absent
(missing); a present empty text is emitted as `""` (explicit no-text); optional numeric
properties are emitted only where non-zero (except the documented `duration` / `flags`
minimums, which are emitted for every row including explicit `0`).

### `mount` (entity per `Mount.ID`, 144)

| property | value | source | emitted |
|---|---|---|---|
| `name` | `SpellName.Name_lang` of `SourceSpellID` (honest `""` when missing) | `client:SpellName.Name_lang` | 144 (5 `""`) |
| `name_lang` | raw `Mount.Name_lang` | `client:Mount.Name_lang` | 144 |
| `source_spell_id` | `SourceSpellID` | `client:Mount.SourceSpellID` | 144 |
| `mount_type_id` | `MountTypeID` | `client:Mount.MountTypeID` | 144 |
| `flags` | `Flags` | `client:Mount.Flags` | 144 |
| `source_text` | raw `SourceText_lang` (explicit `""` on all 144) | `client:Mount.SourceText_lang` | 144 |
| `description` | raw `Description_lang` (explicit `""` on all 144) | `client:Mount.Description_lang` | 144 |
| `source_type_enum` | `SourceTypeEnum` | `client:Mount.SourceTypeEnum` | only non-zero (144) |
| `player_condition_id` | `PlayerConditionID` | `client:Mount.PlayerConditionID` | only non-zero (6) |
| `ui_model_scene_id` | `UiModelSceneID` | `client:Mount.UiModelSceneID` | only non-zero (144) |
| `mount_special_rider_anim_kit_id` | `MountSpecialRiderAnimKitID` | `client:Mount.MountSpecialRiderAnimKitID` | only non-zero (1) |

`MountFlyRideHeight` (REAL) and `MountSpecialSpellVisualKitID` are 0 on every row and
are not emitted. Mount statement total = **1303**.

### `title` (entity per `CharTitles.ID`, 41)

| property | value | source | emitted |
|---|---|---|---|
| `name` | raw `Name_lang` (with `%s` preserved verbatim, never decoded/substituted) | `client:CharTitles.Name_lang` | 41 |
| `name_alt` | raw `Name1_lang`, only where it differs from `Name_lang` | `client:CharTitles.Name1_lang` | 1 (ID 1312) |
| `mask_id` | `Mask_ID` | `client:CharTitles.Mask_ID` | only non-zero (41) |
| `flags` | `Flags` | `client:CharTitles.Flags` | only non-zero (28) |

Title statement total = **111**.

### `holiday` (entity per `Holidays.ID`, 23)

| property | value | source | emitted |
|---|---|---|---|
| `name` | `HolidayNames.Name_lang` of `HolidayNameID` (honest `""` 5 rows) | `client:HolidayNames.Name_lang` when resolved; `client:Holidays.HolidayNameID` when unresolved | 23 (5 `""`) |
| `duration` | `Duration_0` | `client:Holidays.Duration_0` | 23 (explicit 0 on IDs 1, 181) |
| `flags` | `Flags` | `client:Holidays.Flags` | 23 (explicit 0 on 3 rows) |
| `region` | `Region` | `client:Holidays.Region` | only non-zero (1) |
| `looping` | `Looping` | `client:Holidays.Looping` | only non-zero (3) |
| `holiday_name_id` | `HolidayNameID` | `client:Holidays.HolidayNameID` | only non-zero (18) |
| `holiday_description_id` | `HolidayDescriptionID` | `client:Holidays.HolidayDescriptionID` | only non-zero (19) |
| `priority` | `Priority` | `client:Holidays.Priority` | only non-zero (12) |
| `calendar_filter_type` | `CalendarFilterType` | `client:Holidays.CalendarFilterType` | only non-zero (21) |
| `duration_1`..`duration_9` | `Duration_N` | `client:Holidays.Duration_N` | only non-zero (only `duration_1`: 3) |
| `dates` | JSON array of non-zero `Date_0..25` in index order (contiguous from 0) | `client:Holidays.Date_0..25` | when any non-zero (23) |
| `calendar_flags` | JSON array of non-zero `CalendarFlags_0..9` in index order | `client:Holidays.CalendarFlags_0..9` | when any non-zero (18) |
| `texture_file_data_ids` | JSON array of non-zero `TextureFileDataID_0..2` in index order | `client:Holidays.TextureFileDataID_0..2` | when any non-zero (13) |

Holiday statement total = **200**.

**Name-resolution rules:** mount display name = `SpellName.Name_lang` of `SourceSpellID`
(honest `""` when `SpellName` has no row — 5 mounts); holiday display name =
`HolidayNames.Name_lang` of `HolidayNameID` (honest `""` when `HolidayNameID` is 0 or has
no row — 5 holidays); title name = raw `CharTitles.Name_lang` (`%s` kept raw; the surface
decides rendering). No name is ever invented or borrowed.

**Statement totals:** mount 1303 + title 111 + holiday 200 = **1614**, entities
144 + 41 + 23 = **208**.

## Implementation (changed files)

- `head/internal/pipeline/breadthimport/breadthimport.go` — new importer package
  (`BuildMountStatements`, `BuildTitleStatements`, `BuildHolidayStatements`,
  `Options{ClientDB, TargetBuild}`).
- `head/internal/pipeline/breadthimport/breadthimport_test.go` — hermetic fixture test
  (in-`t.TempDir()` SQLite with `SpellName`/`Mount`/`CharTitles`/`Holidays`/`HolidayNames`)
  + pinned-export test (skips if the pinned SQLite is absent), read-only.
- `head/internal/pipeline/oracle/kind_b.go` — additive wiring only: one import line and
  three `RegisterKind("mount"|"title"|"holiday", …)` entries (no existing logic changed).
- `scripts/verify_breadth_import.sh` — new verifier (`100755`).
- `docs/evidence/BREADTH-IMPORT-2026-12-27.md` — this record (only new `.md`).

No `talentimport/` internals, `surfaces/`, `apiv1/`, `askengine/`, `openapi.json`,
`toolkit/` or `.py` files were touched; no pre-existing `*_test.go` was edited.

## Scratch rebuild + verification

Scratch databases created for this card (left in place, never prod/rollback):
- `oracle_mega_fef4e24e` — breadth build (rebuilt ×2 + twice more through the verify
  script determinism gate).
- `oracle_mega_base_5616e603` — one base-only build (commit `85ecff0`, no breadth code)
  to measure the attributable delta.
Prod was only ever queried read-only (`PGOPTIONS='-c default_transaction_read_only=on'`):
live prod DB `oracle_v3_t2a_cafa2ff3` (the DSN served on :8123), plus the older prod pin
`oracle_v2_b1_prod_02a730c3` spot-checked for the breadth shape.

Command (CLI built from this worktree):

```sh
./notthott oracle build --dsn "dbname=oracle_mega_fef4e24e user=notthott host=/var/run/postgresql" \
  --retrieved-at "2026-12-26T20:30:00Z"
```

Two full rebuilds into the fresh scratch DB (each truncates + reloads all statements,
qualifiers, entities):

| run | wall time | statements | qualifiers | entities | reprohash (after `ANALYZE;`) |
|---|---|---|---|---|---|
| rebuild 1 | 52.00 s | 868731 | 5681 | 172500 | `2dbf92d8d2237cc4b713a91a934989b76ef1800e3cfb1b673be07d902fec7c12` |
| rebuild 2 | 50.99 s | 868731 | 5681 | 172500 | `2dbf92d8d2237cc4b713a91a934989b76ef1800e3cfb1b673be07d902fec7c12` |

Deterministic: two rebuilds → identical reprohash (`ANALYZE;` run before each reprohash;
reprohash computed read-only with `PGOPTIONS='-c default_transaction_read_only=on'`).
The verify script's own two-rebuild gate reproduced the same hash on both `PORT` runs.

Import counts on the scratch DB:

- entities: `mount` = **144**, `title` = **41**, `holiday` = **23** (equal the SQLite
  source counts; no reconciliation needed).
- statements: `mount` = **1303** (`name` 144, `name_lang` 144, `source_spell_id` 144,
  `mount_type_id` 144, `flags` 144, `source_text` 144, `description` 144,
  `source_type_enum` 144, `ui_model_scene_id` 144, `player_condition_id` 6,
  `mount_special_rider_anim_kit_id` 1); `title` = **111** (`name` 41, `mask_id` 41,
  `flags` 28, `name_alt` 1); `holiday` = **200** (`name` 23, `duration` 23, `flags` 23,
  `dates` 23, `calendar_flags` 18, `texture_file_data_ids` 13, `calendar_filter_type` 21,
  `holiday_description_id` 19, `holiday_name_id` 18, `priority` 12, `duration_1` 3,
  `looping` 3, `region` 1). Total new statements = **1614**.
- provenance: all 1614 rows `layer=client`, `rank=normal`,
  `target_build=1.60.1.71619`, non-null non-empty `source`.
- honest empties: `mount.name` **5** (`SourceSpellID` has no `SpellName` row:
  2971, 2978, 3112, 3113, 3114), `holiday.name` **5** (`HolidayNameID = 0`:
  1, 161, 281, 1879, 1896). No other name empties; title names 41/41 present.
- delta vs base-only build (`oracle_mega_base_5616e603`: 867117 statements /
  172292 entities / 5681 qualifiers, reprohash `cafa2ff3e7054142158db6d58bf1d60862759bf91cefb5618701eed7843c6da5`):
  statements 867117 → **868731 (+1614)** exactly (1303 + 111 + 200), entities
  172292 → **172500 (+208 = 144 + 41 + 23)**, qualifiers unchanged 5681.
- every non-breadth row is identical between base and breadth DBs: non-breadth
  statements 867117 rows with md5 `6f4a38f61215c525627a14f6a638630d`, non-breadth
  entities 172292 rows with md5 `f5eca0ef4dc78145c8d06841240b4d7d` (both identical).
- live prod read-only spot (`oracle_v3_t2a_cafa2ff3`, DSN served on :8123): 867117
  statements / 172292 entities / 5681 qualifiers — identical to the base-only build
  (talent 432 / talent_tab 27 included), with **0** mount / title / holiday entities
  and **0** statements (pre-fix signature). Delta live prod → scratch is therefore
  exactly statements **+1614** (1303 + 111 + 200) and entities **+208** (144 + 41 + 23).
  The older prod pin `oracle_v2_b1_prod_02a730c3` (863001 / 171833 / 5681) also holds
  0 mount/title/holiday kinds; it predates the base's own talent import (#377/#382).

## Eval suite (323 rows) on scratch, read-only

`NOTTHOTT_DSN="dbname=oracle_mega_fef4e24e user=notthott host=/var/run/postgresql"
PGOPTIONS='-c default_transaction_read_only=on' go test -count=1 ./...` → **exit 0**
(43 `ok` packages, 0 FAIL). Ask eval log lines:
`ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0`;
`ASK EVAL KINDS_C LIVE PG: overall_pass=323/323 kinds_c_pass=19/19`;
offline routing `matched=300/300 (across all 323 CSV rows)`. No pre-existing test or
eval CSV was edited.

## Verify script

`scripts/verify_breadth_import.sh` (`100755`, no `.py` files — inline Python only):
`PORT` gate accepts any integer 1024..65535 except 8123 and refuses an already-bound
port per `ss -tln`; no HTTP server is needed or started. `DSN` (default the scratch DB
above, also honors `SCRATCH_DSN` / `NOTTHOTT_DSN`) is always read-only (`PGOPTIONS` env
+ DSN `options`, never `SET`). It runs `ANALYZE;` + reprohash, then an inline-Python
cross-check against the pinned SQLite (read-only): entity/statement counts
(144/41/23; 1303/111/200/1614), per-property counts, provenance (layer=client,
rank=normal, target_build=1.60.1.71619, source non-null), exact all-row cross-check of
every emitted property vs the raw SQLite columns (Mount+SpellName, CharTitles,
Holidays+HolidayNames) and a deterministic 20-entity sample **per kind**
(mounts/titles/holidays, every emitted property), plus the empty-name rollups
(mount 5, holiday 5, `name_alt` 1, `name_lang` 144). The two-rebuild reprohash
determinism gate runs when the target DB name starts with `oracle_mega_*` (`SKIP_REBUILD=1`
skips it); any other DB name is refused for rebuild. Determinism note is in the script
header (pinned read-only sources, deterministic loader, `ANALYZE;` before each
reprohash).

Observed runs:

- `PORT=19055 bash scripts/verify_breadth_import.sh` → exit 0, **19 PASS / 0 FAIL /
  0 SKIP**, rebuild hashes identical `2dbf92d8…`.
- `PORT=19302 bash scripts/verify_breadth_import.sh` → exit 0, **19 PASS / 0 FAIL /
  0 SKIP**, rebuild hashes identical `2dbf92d8…`.
- Refusal check: `PORT=8123 bash scripts/verify_breadth_import.sh` → exit 2
  (`refused_port_range`). Ports free after runs (no server started).

## Surface follow-up hook

The three kinds are now link-ready statement sets; surfaces are follow-up cards:

- **`/mounts`** — 144 mounts: display `name` from `SpellName` (`name_lang` raw fallback
  for the 5 unresolved — honest gap), `mount_type_id`, `source_spell_id` (spell link),
  `flags`, `ui_model_scene_id`, `player_condition_id`, `source_type_enum`,
  `source_text`/`description` as explicit empty ("no acquisition/source text in client").
- **`/titles`** — 41 titles: raw `name` with `%s` rendered by the house personalization
  rule (never invented values), `mask_id`, `flags`, `name_alt` (1 row).
- **`/events`** — 23 holidays: `name` (18 resolved / 5 honest gaps), `duration`,
  `flags`, `priority`, `calendar_filter_type`, `region`, `looping`, `dates` (packed
  client calendar fields needing decode in the surface spike), `calendar_flags`,
  `texture_file_data_ids`, `holiday_name_id`/`holiday_description_id` (descriptions
  available in `HolidayDescriptions`, 19/23 resolve, not imported here).

All three cards: per-field provenance drawer (layer `client`, source
`client:<Table>.<Column>`, build `1.60.1.71619`), honest empty states, `[Name]` bracket
links, JSON link, registration in search/APIV1 kinds, eval rows added (never loosened).
