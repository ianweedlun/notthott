# COOKBOOK-BATCH1-FIELDS-2026-12-26 — item.allowable_class + spell base facts (additive, staging-only)

Date: 2026-12-26
Base commit: `2fabb808efaddc7c06774e1f88d49c806453b4370b4c7b38eea50d7f8950085c`
Branch: `feat/cookbook-batch1-fields` (worktree `/tmp/wt-cookbook-b1`)
`RulesVersion` stays `"1.5.1"` (verified in `head/internal/pipeline/oracle/oracle.go` and embedded in `zone.level_range` JSON). Zero `.py` files, zero `toolkit/` edits, zero changes to existing property values or precedence rules, zero changes under `askengine/`, `surfaces/`, or `head/cmd/`. No push, no deploy, no production DB writes.

## Grounded inputs & pins

- Client export: `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` (product `wowf`, build `1.60.1.71619`, `enUS`; `dbcache_status=applied`, `dbcache_sha256=0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11` per P3 audit `t_525178cf`).
- Recipe reference: `docs/evidence/RULES-V151-COOKBOOK-2026-12-26.md` (reproduced prod reprohash `84888808a69503dc2f8a27ec1e976bcdcd7a146b2c5d820338095d3f8179ff12` on baseline with fixed `--retrieved-at`).
- Fixed `--retrieved-at 2026-12-26T20:30:00Z` on all three builds (baseline, `cand1`, `cand2`).

## Exact schema / code changes

- `item.allowable_class` on `item` kind only (never `item_detail`; no `allowable_classes` name array): loaded by a separate `SELECT ID, AllowableClass FROM ItemSparse WHERE AllowableClass IS NOT NULL` query in `head/internal/pipeline/client/allowable_class.go` into `Data.ItemAllowableClass map[int64]int64` (the existing 9-column `ItemSparse` SELECT in `client.go` is untouched). Stored as raw signed integer (`-1` stays `-1`, never `4294967295` or `0`). Decoding is left to consumers via `recipes.DecodeClassMask(uint32(int32(mask)), classesByID)` over the 9 Forever `ChrClasses` rows `{1:Warrior, 2:Paladin, 3:Hunter, 4:Rogue, 5:Priest, 7:Shaman, 8:Mage, 9:Warlock, 11:Druid}` (bit 5 = class ID 6 produces no label). Fixture `ItemSparse` tables lacking the `AllowableClass` column are handled via a `PRAGMA table_info` guard returning an empty map.
- Spell base facts on `spell` kind only, populated onto existing `SpellRow` entries from `data.Rows` (`Spell` ∪ `SpellName`) in `Load` and emitted in `Synthesize` — zero new spell entity IDs. Loader in `head/internal/pipeline/spell/base_facts.go`:
  - `SpellMisc` rows filtered strictly to `DifficultyID = 0` (33,065 rows / 33,065 distinct `SpellID`s, so no fan-out). Lookup tables joined by `CastingTimeIndex = SpellCastTimes.ID`, `RangeIndex = SpellRange.ID`, `DurationIndex = SpellDuration.ID`, only when the index is non-zero AND the lookup row exists.
  - `SpellCooldowns` joined on `SpellID` with `DifficultyID = 0` (4,590 rows / 4,590 distinct `SpellID`s). Uses `RecoveryTime` and `StartRecoveryTime`, never `CategoryRecoveryTime`.
  - `range_min_yards` and `range_max_yards` are two separate properties (`RangeMin_0` / `RangeMax_0`); `5-30` ranges stay distinct (e.g. tested 5..30 case in unit tests). All 71619 `RangeMin_0`/`RangeMax_0` values are whole numbers and encode as JSON integers (`0`, `30`).

### Exact property → source strings (all `layer = 'client'`, `target_build = '1.60.1.71619'`, `rank = 'normal'`)

| Kind | Property | Source string |
| --- | --- | --- |
| `item` | `allowable_class` | `client:ItemSparse.AllowableClass` |
| `spell` | `cast_time_ms` | `client:SpellCastTimes.Base` |
| `spell` | `range_min_yards` | `client:SpellRange.RangeMin_0` |
| `spell` | `range_max_yards` | `client:SpellRange.RangeMax_0` |
| `spell` | `duration_ms` | `client:SpellDuration.Duration` |
| `spell` | `cooldown_ms` | `client:SpellCooldowns.RecoveryTime` |
| `spell` | `gcd_ms` | `client:SpellCooldowns.StartRecoveryTime` |

## Zero / missing rules (inspected on local 71619 export)

- `cast_time_ms`: omitted ONLY when `CastingTimeIndex = 0` (3 rows at `DifficultyID = 0`) or the `SpellCastTimes` row is missing (0 rows). Emitted `0` (25,123 spells) is a REAL client instant-cast value where `CastingTimeIndex != 0` points to a `SpellCastTimes` row whose `Base = 0` (e.g. row ID 1); it is never an invented 0 for an absent cast-time row. Total `cast_time_ms` = `33,065 - 3 = 33,062`.
- `range_min_yards` / `range_max_yards`: omitted when `RangeIndex = 0` (10 rows at `DifficultyID = 0`) or `SpellRange` row missing. Total each = `33,065 - 10 = 33,055`.
- `duration_ms`: omitted when `DurationIndex = 0` (17,445 rows at `DifficultyID = 0`) or `SpellDuration` row missing. Total = `33,065 - 17,445 = 15,620`. Explicit `Duration = 0` rule: **emit the client `SpellDuration.Duration` value verbatim** whenever `DurationIndex != 0` and the `SpellDuration` row exists. In this export exactly **3** rows (`SpellID` 408, 400009, 1324474, all pointing at `SpellDuration` ID 187 with `Duration = 0`, `MaxDuration = 5000`) emit `duration_ms = 0`; verified `count(duration_ms = 0) = 3` in PG.
- `cooldown_ms` / `gcd_ms`: emitted whenever a `SpellCooldowns` row with `DifficultyID = 0` exists for that `SpellID` (4,590 rows). `RecoveryTime = 0` is a real client value ("no spell-specific cooldown") and is emitted as `0` (3,969 spells); only omitted when NO `DifficultyID = 0` `SpellCooldowns` row exists.

## Hermetic gates & partial-build hash

- `gofmt -l` on touched `.go` files: empty.
- `go vet ./internal/pipeline/spell/ ./internal/pipeline/client/ ./internal/pipeline/oracle/`: exit 0.
- `cd head && go test -count=1 ./...`: exit 0 (all packages `ok`, remaining packages `[no test files]`). New tests are hermetic (`t.TempDir()` SQLite fixtures via `modernc.org/sqlite`), requiring neither PG nor `/home/ian/notthott-data`:
  - `head/internal/pipeline/client/allowable_class_test.go` — raw `-1`/`32767`/mask values via `Load`, `recipes.DecodeClassMask` exact names (`-1` and `32767` → 9 Forever classes; `1024` → `["Druid"]`; `5` → `["Warrior","Hunter"]`; `32` bit for absent ID 6 → `[]`), optional-column compatibility.
  - `head/internal/pipeline/spell/base_facts_test.go` — 116/205 exact values, `DifficultyID=0` preference over `DifficultyID=186` on SpellMisc and SpellCooldowns, zero-index/missing-row omission, `Duration=0` verbatim, cooldown-only row with `RecoveryTime=0`, `CategoryRecoveryTime` never used, orphan SpellMisc/cooldown rows never create entities, minimal fixture compatibility.
  - `head/internal/pipeline/oracle/oracle_batch1_test.go` — `RulesVersion == "1.5.1"`, `layerForSource` → `client`, raw `-1` `value_json`, exact source string and target build.
- `TestBuildToPGCanonicalReprohash` on a fresh temp DB (`oracle_v2_b1_s5tmp`, dropped afterwards) with `S5_VERIFY_DSN`:
  - Updated `wantHash` = `d69628cfd741964ae567780c699a2422eecc39870bfd61a416c979c0ffb0ccd7` (verified PASS on a second fresh DB). Statements `541,684 -> 566,989` (`+25,305` `allowable_class` only), entities `138,088`, qualifiers `5,681`. Narrow edit to `wantHash` + comment only; no other assertion touched.
- `toolkit` `python3 -m unittest discover -s tests -p test_doc_lint.py -v`: 9 tests OK.

## Staging builds (all fixed `--retrieved-at 2026-12-26T20:30:00Z`)

Commands (baseline binary built from `git archive 2fabb808…` in `/tmp/b1-base-src`, candidate binary from `/tmp/wt-cookbook-b1`; identical source flags on all three):

```bash
oracle build \
  --dsn "dbname=<DB> user=notthott host=/var/run/postgresql" \
  --client /home/ian/notthott-data/wowf-1.60.1.71619.sqlite \
  --questie-dir /home/ian/notthott-data/questiedb-clean-5a68449a377a \
  --polestar-dir /home/ian/notthott-external/polestar-2026.12.1/forever-db \
  --eglink-dir /home/ian/notthott-external/eglink \
  --cjber-dir /home/ian/notthott-external/cjber \
  --rare-artifact /home/ian/notthott-external/forever.json.gz \
  --target-build 1.60.1.71619 \
  --retrieved-at 2026-12-26T20:30:00Z
```

| DB | Code | Statements | Entities | Qualifiers | `go run ./cmd/reprohash` |
| --- | --- | --- | --- | --- | --- |
| `oracle_v2_b1_base` (dropped after checks) | `2fabb808` | 713,724 | 171,833 | 5,681 | `84888808a69503dc2f8a27ec1e976bcdcd7a146b2c5d820338095d3f8179ff12` |
| `oracle_v2_b1_cand1` (LEFT ALIVE for amy's BLESS) | candidate | 863,001 | 171,833 | 5,681 | `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` |
| `oracle_v2_b1_cand2` (dropped after checks) | candidate | 863,001 | 171,833 | 5,681 | `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` |

- `staging_reprohash` = `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` (`cand1 == cand2`, byte-identical).
- Baseline `reprohash` = prod pin `84888808a69503dc2f8a27ec1e976bcdcd7a146b2c5d820338095d3f8179ff12` and baseline/prod statement symmetric difference on `(kind, entity_id, property, value_json, rank, layer, source)` = **0 / 0**.

## Pure-additivity & live prod cross-check results

- `entities`: baseline 171,833 == `cand1` 171,833; `SELECT kind, id` symmetric difference (`EXCEPT` both directions) = **0** (entities table PK is `(kind, id)`, no guid column).
- Pre-existing `statements` (all properties outside the 7 new names): 713,724 rows in both baseline and `cand1`; symmetric difference on `(kind, entity_id, property, value_json, rank, layer, source)` = **0 / 0**, and even including `target_build, source_commit, retrieved_at` = **0 / 0**. Removed statement `guid`s = **0**; added statement `guid`s = **149,277** (all with property in the 7-name set, `layer = 'client'`, `target_build = '1.60.1.71619'`).
- `qualifiers`: total 5,681 in baseline and `cand1`; symmetric difference on `(guid, qualifier, value_json)` = **0 / 0**. Qualifiers attached to any of the 7 new properties: **0**.
- New statement counts by property (also exact `kind` breakdown — `allowable_class` only on `item`, the other six only on `spell`):
  - `allowable_class`: **25,305**
  - `cast_time_ms`: **33,062**
  - `range_min_yards`: **33,055**
  - `range_max_yards`: **33,055**
  - `duration_ms`: **15,620**
  - `cooldown_ms`: **4,590**
  - `gcd_ms`: **4,590**
  - Sum = 149,277 = `863,001 - 713,724`.
- Live prod cross-check (read-only on `oracle_v2_v151_84888808`): prod pre-existing statements missing from `cand1` (`NOT EXISTS` on `kind, entity_id, property, value_json, rank, layer`) = **0** (also **0** including `source`). Prod `statements` count still **713,724** at end of card.
- `DSN="dbname=oracle_v2_b1_cand1 ..." bash scripts/verify_cookbook_batch1_fields.sh` → exit 0 (`PASS`):
  - Items: `22011` `allowable_class = -1`, `2589` = `32767`, `25` = `-1` (raw signed JSON integers).
  - Spells: `116` (`cast_time_ms=1500`, `range_min_yards=0`, `range_max_yards=30`, `duration_ms=5000`, `cooldown_ms=0`, `gcd_ms=1500`); `205` (`1800`, `0`, `30`, `6000`, `0`, `1500`).
  - Class-restricted SQL example verified by bit-position decode to exact name (plus item `7508` with `allowable_class = 128` → bit 7 → class ID 8 `Mage`; item `209047` with `5` → `Warrior, Hunter` covered by Go unit test decode on mask 5).
  - `RulesVersion == "1.5.1"` constant grep and `level_range` `rules_version` check pass; all 7 properties have `layer = 'client'`, `target_build = '1.60.1.71619'`, `rank = 'normal'`, and exact source strings above.
