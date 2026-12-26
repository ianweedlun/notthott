# RULES-V15-COOKBOOK-2026-12-26 — Oracle rules v1.5 recipe & operations record

Date: 2026-12-26
Owner ruling (2026-12-26, verbatim): **"I approve recommended defaults after pool check"**
Decider: owner. Recorded in `DECISIONS-LOG.md` (2026-12-26 entry) and `ORACLE.md`
(`## Field precedence table — level & zone recipes, rules v1.5`).

## Rules home, pins & version

- **Rules home:** Go package `head/internal/pipeline/oracle` (`oracle.go`, `RulesVersion = "1.5"`).
  Legacy Python `toolkit/notthott/oracle.py` (`ORACLE_RULES_VERSION`) is superseded for the Go-served
  cookbook (not edited; zero Python files touched by v1.5).
- **Target build pin:** `oracle.DefaultTargetBuild = "1.60.1.71619"` (CLI flag `--target-build`,
  default `1.60.1.71619`).
- **Cookbook CLI flags on `oracle build`:** `--dsn` (PostgreSQL DSN), `--target-build` (default
  `1.60.1.71619`), `--retrieved-at` (RFC3339 UTC timestamp), `--client`, `--questie-dir`,
  `--polestar-dir`, `--eglink-dir`, `--cjber-dir`, `--rare-artifact`, and additive
  `--zone-anchors` (default `oracle.DefaultZoneAnchorsPath`).

## Exact v1.5 rules

### 1. `quest.level` — `E (>0) → Q → P`
- Candidates in precedence order:
  1. **E** (`world:eglink`): present only when row present and `Level != nil && *Level > 0`.
     `E <= 0` is an absent sentinel (quest `91736` E=`"0"` vs Wowhead `"??"`).
  2. **Q** (`world:questie`): `hasQ && qq.Level != nil`.
  3. **P** (`world:polestar`): `hasP && pq.Level != nil`.
- Winner = first present candidate; emitted via `addBase("quest", qid, "level", val, layer)`
  (`layerForSource` maps `eglink.Layer` → `world:eglink`, `questie.Layer` → `world:questie`,
  `polestar.Layer` → `world:polestar`, with each layer's pinned target build).
- Symmetric typed conflict rows for every other present layer whose value differs from the winner:
  `addConflict("quest", qid, "level", winnerLayer, loserLayer, *loserLevelPtr)` (raw `int64` JSON
  numbers, GUIDs `quest:<id>:level:c1`, `:c2`, … with `conflict_with_layer` qualifiers naming the
  winning layer). No conflict on equal values, absent values, or `E <= 0` sentinel.
- **Unchanged:** `quest.title` (`Q → P → E`) and `quest.zone` (`Q → P → E`, `0` = missing).

### 2. `npc.level` — targeted point-vs-span demotion
1. **Point-vs-span demotion first:** if `len(pRange) == 2 && pRange[0] < pRange[1] && len(qRange) == 2 && qRange[0] == qRange[1]`, return `pRange, polestar.Layer` (`world:polestar`).
2. Otherwise unchanged fallback: **Q** (`len(qRange) == 2`) → **P** (`len(pRange) == 2`) → **client**
   `CreatureDifficulty` (`cdiff[nid]` keyed by `CreatureID` per PR #312) → **E** (`len(eRange) == 2`).
- Symmetric Q-vs-P conflict logging: when Q and P both have 2-element ranges and differ, the loser
  (`pRange` when Q wins, `qRange` when P wins) is emitted via `addConflict` as a `[]int64` typed JSON
  array with `conflict_with_layer` qualifier naming the winner layer.

### 3. Unified v1.5 zone `level_range` (single derivation loop in `oracle.go`)
- **O3 percentiles & tie-breaks frozen unchanged:** `derived_client_exploration` `p10–p90` (`n >= 3`),
  `derived_quest_levels` `p15–p85` (`n >= 5`), `derived_npc_levels` `p20–p80` (`n >= 5`), low-`n`
  raw `min–max` fallback, tier-1 over tier-2 and existing tie-breaks (`E > Q > N`, largest `n` on
  tier 2), subtree aggregation over `AreaTable.ParentAreaID`.
- **(a) Open-world-only exploration:** `derived_client_exploration` candidate added only when
  `client.Data.AreaMapInstanceType[aid] == 0` (`Map.InstanceType` of `AreaTable.ContinentID`).
  `AreaMapInstanceType` is populated by `client.Load` via `SELECT a.ID, COALESCE(m.InstanceType, -1)
  FROM AreaTable a LEFT JOIN Map m ON m.ID = a.ContinentID ORDER BY a.ID` — `-1` for missing `Map`
  row / NULL `InstanceType`, and `-1` is NOT open-world (excluded). Dungeons (`1`), raids (`2`), PvP
  (`3`) are also excluded from exploration candidate and fall back to quest/NPC derived candidates
  or emit no band. Example: raid area `16018` (`InstanceType=2`, 0 quests, 0 NPCs, only stray
  exploration levels) emits no `level_range` row.
- **(b) `anchor_forever` input layer (highest anchor tier):**
  `anchor_forever > anchor_client > anchor_wiki > derived candidates`.
  - Default path constant: `DefaultZoneAnchorsPath =
    "/home/ian/notthott-data/zone-level-anchors-forever-2026-12-26.json"`. Used when
    `Options.ZoneAnchorsPath == ""` or `--zone-anchors` is omitted. The JSON file itself lives
    **outside git** in `/home/ian/notthott-data/` and is read read-only.
  - JSON schema:
    ```json
    {"rules_version":"1.5","retrieved_date":"2026-12-26","anchors":[{"area_id":40,"min":9,"max":18,"source_url":"https://www.wowhead.com/forever/zone=40","attribution":"..."}]}
    ```
  - Loader behavior: missing file (`os.IsNotExist`) → empty map (graceful, keeps hermetic tests/CI
    independent); malformed JSON, `area_id <= 0`, `min <= 0`, or `max < min` → error (fail loud).
  - No area IDs hardcoded in Go code. `anchor_forever` rows get `method="anchor_forever"`,
    `tier="anchor"`, `formula="anchor"`, `derivation="reference_fact"`,
    `label="forever_reference_anchor"`, `sample_n=0`, and `attribution = attribution + " — " +
    sourceURL`.
- **(c) Single writer emits BOTH kinds from identical chosen endpoints:**
  - `zone` `level_range`: `zone.LevelRange` struct (all 11 JSON keys present: `min`, `max`,
    `method`, `derivation`, `label`, `tier`, `formula`, `sample_n`, `attribution`, `source_build`,
    `rules_version`), `source_build = b.targetBuild` (`1.60.1.71619`), `rules_version = "1.5"`.
  - `zone_level` `level_range`: compact string `fmt.Sprintf("%d-%d", chosenMin, chosenMax)`.
  - Both bases use `layer="oracle:zone_levels"` and `src="oracle:zone_levels."+chosenMethod`, and
    both are emitted before the conflict guard so conflict-free areas get both rows.
  - Conflicts: emitted ONLY on `zone_level.level_range` (`"min-max"` string values matching base
    type); `zone.level_range` conflicts are NOT emitted (`zone` conflicts stay empty).
  - `head/internal/pipeline/zone/zone.go` no longer queries `DefaultOracleV14` /
    `oracle_zone_levels` SQLite or emits `level_range` (`Options.OracleV14DB` and `DefaultOracleV14`
    retained as deprecated compatibility symbols). HTML (`surfaces_b.go`), API
    `/api/v1/zones/{id}`, and `askengine` therefore read identical endpoints.

## Evidence & expected count impacts

- **Evidence reports (outside git, absolute paths):**
  - `/home/ian/notthott-artifacts/LEVEL-POOL-VALIDATION-2026-12-26.md` — `quest.level`: `E→Q→P`
    **13/13** vs live `Q→P→E` **3/13** (`E→P→Q` 10/13). `npc.level`: **4/8** vs live **2/8** (Q
    degenerate points 0/5 exact, Q non-points 2/3) on a modest purposive `8/360` NPC sample.
  - `/home/ian/notthott-artifacts/COOKBOOK-DB-VALIDATION-2026-12-26.md` (`t_58f98a7e`) — Westfall
    `40` Forever ref `9-18` vs classic wiki `10-20`; Barrens `17` Forever ref `10-33` vs `10-25`;
    raid `16018` has no Wowhead `Level:` row vs derived `37-60`.
- **Expected count impacts:**
  - `quest.level`: changes only **19 / 6,359** quest level winners vs `Q→P→E` ladder. Verified flips:
    `8266`→60, `1484`→33, `620`→50, `86615`→41, `421`→11, `2741`→47; `6983` stays Q=60 (E absent);
    `91736` skips E=`0`.
  - `npc.level`: flips targeted degenerate Questie point cases with non-point Polestar spans (e.g.
    `1252` → `[8,12]` on `world:polestar`), plus symmetric P-winner Q-loser conflict rows.
  - `zone` / `zone_level` `level_range`: legacy 748-row Python v1.4 SQLite `zone` set is replaced by
    one unified area set shared identically by `zone` and `zone_level`. Instances with only stray
    exploration bands (like raid `16018`) lose their band, open-world exploration bands are
    unchanged in formula, and `anchor_forever` anchors override classic wiki/client anchors where
    present (initial file: `40` → `9-18`, `17` → `10-33`).
  - Statement/entity/reprohash totals change deterministically; new build requires `reprohash`
    re-baseline before production promotion.

## Staging rebuild & reproducibility commands (exact)

Run from `head/` module root of the landed checkout (never against live prod DB `oracle_v2_2b1030a5`):

```bash
# 1. Create a fresh staging PG database
NEWDB=oracle_v2_v15_staging_20261226
createdb "$NEWDB" -U notthott -h /var/run/postgresql

# 2. Build with fixed retrieved-at (target build defaults to --target-build = DefaultTargetBuild = 1.60.1.71619;
#    zone anchors default to --zone-anchors = DefaultZoneAnchorsPath =
#    /home/ian/notthott-data/zone-level-anchors-forever-2026-12-26.json)
go run ./cmd/notthott oracle build \
  --dsn "dbname=${NEWDB} user=notthott host=/var/run/postgresql" \
  --retrieved-at "2026-12-26T18:00:00Z"

# 3. Compute deterministic reprohash (JSON {"reprohash": "<64-hex>", ...})
go run ./cmd/notthott reprohash \
  --dsn "dbname=${NEWDB} user=notthott host=/var/run/postgresql"

# 4. Second fresh DB with identical args to prove byte-identical reprohash under fixed retrieved-at
createdb "${NEWDB}_b" -U notthott -h /var/run/postgresql
go run ./cmd/notthott oracle build \
  --dsn "dbname=${NEWDB}_b user=notthott host=/var/run/postgresql" \
  --retrieved-at "2026-12-26T18:00:00Z"
go run ./cmd/notthott reprohash \
  --dsn "dbname=${NEWDB}_b user=notthott host=/var/run/postgresql"
```

Promotion (performed by the authorized orchestrator/land lane after merge & review, never by the
implementer): point `notthott-go.service` DSN at the verified new PG database (re-baselined
`reprohash` recorded), restart service via normal `deploy.sh <full-sha>` flow, and verify live
`check-sha.sh` MATCH plus `/api/v1/zones/40` showing `min=9, max=18, method=anchor_forever`.

## Measured self-test on disposable databases (2026-12-26, pre-commit)

Built binary (`go build -o /tmp/notthott-v15-selftest ./cmd/notthott`) into TWO fresh disposable PG
databases (`oracle_v2_v15_selftest` and `oracle_v2_v15_selftest2`) with default flags and fixed
`--retrieved-at "2026-12-26T18:00:00Z"`; both dropped after measurement, prod DB
`oracle_v2_2b1030a5` untouched (713,466 statements verified read-only).

- Both `oracle build` exited 0 (`rules_version: "1.5"`, `target_build: "1.60.1.71619"`), and both
  CLI `reprohash` calls returned the identical 64-hex hash:
  `afcce80782b73a31a895a1a23890012ee0b2795ca5ca2799bb5f3c50a2954d58`.
- Counts on both builds: `statements` = **713,601** (vs prod 713,466), `entities` = **171,833**,
  `qualifiers` = **5,563**.
- `quest.level` winners: `8266`=60, `6983`=60, `1484`=33, `620`=50, `86615`=41, `421`=11, `2741`=47
  (all expected values match; `6983` had E=60 present on this full export so layer is `world:eglink`
  rather than Q — value unchanged); `91736` winner = **1** on `world:polestar` (E=`0` skipped, `!= 0`).
- `npc.level` winners: `1252` = `[8,12]` on `world:polestar` (Q `[8,8]` emitted as `:c1` conflict);
  `2174` = `[14,15]` on `world:questie` with `[14,16]` conflict on `world:polestar` — matches the pool
  report's explicit prediction that Q's non-point `[14,15]` is kept and `2174` is the rule's known
  Q-non-point loss (the card brief's parenthetical expected P for 2174; measured rule behavior and
  pool report agree on Q `[14,15]`). Q non-point examples staying on Q: NPC `3` `[24,25]`, NPC `6`
  `[1,2]`, NPC `30` `[5,6]` on `world:questie`.
- Exact `"0 Rage"` / `"0 Energy"` `power_cost` values: **0** (substring matches only matched values
  like `"10 Rage"`, `"20 Rage"`, `"60 Energy"`). String-typed / non-number `quest.level` conflict
  rows: **0** (`jsonb_typeof(value_json) = 'number'` for all).
- Zone unification: `zone` `level_range` winners = **734** (`0` `zone` conflicts), `zone_level`
  `level_range` winners = **734** (`176` `zone_level` conflicts, all string-typed `"min-max"`), and
  cross-kind endpoint **mismatch count = 0** (0 areas present in only one kind). Zone `40` =
  `{min:9, max:18, method:"anchor_forever", rules_version:"1.5"}`, zone `17` =
  `{min:10, max:33, method:"anchor_forever"}`, raid `16018` has **0** `zone.level_range` rows.
