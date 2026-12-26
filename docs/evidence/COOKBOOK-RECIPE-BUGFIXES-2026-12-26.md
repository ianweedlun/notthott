# Cookbook recipe bugfixes (non-rule) — 2026-12-26

- **Date:** 2026-12-26
- **Base:** `6d5bac938d41f9a99d26c86cd13a7c5042e195eea41c30ed4a135ee5ef9fa891` (`origin/main`)
- **Branch:** `feat/cookbook-bugfixes-1` (one commit; local backup ref `refs/backup/cookbook-bugfixes-1`)
- **Origin audit:** `/home/ian/notthott-artifacts/COOKBOOK-DB-VALIDATION-2026-12-26.md` (dwight `t_58f98a7e`): 44 Wowhead Firecrawl pages, 12 ForeverDB HTML GETs, 111 field tuples compared — 88 MATCH, 9 IMPORTER_VALUE_BUG, 8 LAYER_RANK_ISSUE, 2 UNHELD_IN_DB, 4 SEPARATE_KIND_UNMERGED.

## Scope and deployment gate

These are **pure Go, non-rule importer/cookbook bugfixes**. No precedence ladder, `ORACLE.md`, `ORACLE_RULES_VERSION`, `held_layers.go`, anchor rule, percentile formula, or candidate-selection rule is changed.

**Each fix changes `statements` emitted by cookbook → it takes effect on a live database ONLY after a cookbook rebuild + new database + reprohash promotion. Rebuild, rules-version changes, and DB promotion are owner-gated and were NOT performed here.** No production database was written, no cookbook was rebuilt into prod DBs, and nothing was deployed, pushed, or merged.

## Fixes landed

### 1. `CreatureDifficulty` joined by row `ID` instead of `CreatureID`
- **Location:** `head/internal/pipeline/client/client.go:335` (only SQL read of `CreatureDifficulty` in `client/`).
- **Root cause:** query selected `ID, MinLevel, MaxLevel FROM CreatureDifficulty` and stored `d.CreatureDiff[id]` keyed by DB2 row `ID`, attaching NPC difficulty level ranges to wrong creature entity IDs.
- **WoWDBDefs evidence:** `/home/ian/notthott-external/WoWDBDefs/definitions/CreatureDifficulty.dbd`, `LAYOUT 2A5DE105` block (lines 307–320 in the local working tree; line 310 `BUILD 1.60.2.71347, 1.60.2.71567`, line 311 `1.60.1.69876` … `1.60.1.71542` — `1.60.1.71619` itself is not explicitly enumerated on line 311, but the pinned export `_meta` records `defs_wowdbdefs_commit = 3a7954cfb8ee4f1132c83cd1859753294ee8964b` whose `LAYOUT 2A5DE105` `1.60.1` block covers `1.60.1.69876`–`1.60.1.71037` with the identical schema layout matching the SQLite export columns `ID, MinLevel, MaxLevel, Field_9_0_1_35522_003Min/Max, FactionTemplateID, ContentTuningID, Flags_0..8, CreatureID`, i.e. no `ExpansionID` column): `$noninline,id$ID<32>` marks `ID` as the row primary key and `$noninline,relation$CreatureID<32>` marks `CreatureID` as the foreign key to `Creature` (`int<Creature::ID>`).
- **Measured on `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` (`mode=ro`):** 190 rows, 190 distinct `CreatureID`, **104 rows where `ID != CreatureID`** (83 of which have non-zero `MinLevel`/`MaxLevel`; e.g. `ID=95520, CreatureID=95216, [1,90]` and `ID=136011, CreatureID=130357, [110,110]`).
- **Fix:** `SELECT CreatureID, MinLevel, MaxLevel FROM CreatureDifficulty ORDER BY ID`, scanning `CreatureID` into `id` for `d.CreatureDiff[id]`; `Valid` and `!= 0` guards unchanged.
- **Test:** `client_test.go` `TestLoadCreatureDifficultyKeyedByCreatureID` (hermetic temp SQLite via existing `modernc.org/sqlite` driver).

### 2. Synthetic `"0 <PowerType>"` `power_cost` strings
- **Location:** `head/internal/pipeline/spell/spell.go` `loadPowerCosts` (removed former lines 183–185 `if len(rowParts) == 0` fallback; `Load` assigns `r.PowerCost` at lines 307–312 from `powerCosts` entries).
- **Root cause:** when a `SpellPower` row had zero values across `ManaCost`, `PowerCostPct`, `ManaPerSecond`, and `PowerPctPerSecond`, `loadPowerCosts` synthesized `"0 <PowerType>"` (e.g. `"0 Rage"` on spell 22426, where Wowhead reports `Cost None` and ForeverDB shows a costless page).
- **Measured:** **532** zero-cost strings in the built data (`"0 Rage"` 319, `"0 Energy"` 179, plus `"0 Mana"` etc.).
- **Fix:** remove the zero-fallback so `rowParts` stays empty for an all-zero `SpellPower` row. Non-zero `rowParts` formatting and `partsBySpell` append order are byte-identical. `loadPowerCosts` already only writes `out[sid]` when `len(parts) > 0`, so zero-only spells are absent from the map and `""` values can never occur; downstream emission (`spell.go:352` `if r.PowerCost != nil`) therefore never emits an empty-string `power_cost` statement.
- **Test:** `spell_power_cost_test.go` `TestLoadPowerCostsSkipsAllZeroRows`.

### 3. Numeric `quest` conflict values stringified
- **Locations:** `head/internal/pipeline/oracle/oracle.go:396`, `:399` (quest `level`: `*pq.Level`, `*eq.Level`), `:425`, `:428` (quest `zone`: `*pq.ZoneArea`, `*eq.ZoneAreaID`), `:693` (quest `money`: `*pq.MoneyCopper`).
- **Root cause:** passing `fmt.Sprint(*ptr)` into `addConflict(..., otherVal any)` made `CanonJSON(otherVal)` encode a JSON string (`"33"`) while base `addBase` stores a JSON number (`33`).
- **Measured:** **269** stringified conflicts in the built ledger (`money` 146, `zone` 97, `level` 26).
- **Fix:** pass the typed dereferenced `*int64` values directly (all five fields verified `*int64` in `polestar.QuestRow` and `eglink.QuestRow`). The `Q -> P -> E` quest `level` and `zone` ladders (`oracle.go:378–390` etc.) are untouched. The `zone_level` conflict at `oracle.go:1614` (`"%d-%d"` string) and string title/name conflicts are intentionally unchanged because their base values are strings.
- **Test:** `oracle_cookbook_fixes_test.go` `TestNumericConflictValuesAreJSONNumbers` (also checks negative `money` `-1500000` and unmarshal-into-string failure).

### 4. `zone_level` base statement skipped when zero conflicts
- **Location:** `head/internal/pipeline/oracle/oracle.go:1600–1614` inside `addZoneLevelConflicts` (`b.addBaseLayer("zone_level", ...)` now at line 1605).
- **Root cause:** `if len(conflicts) == 0 { continue }` preceded `b.addBaseLayer(...)`, so only areas with ≥1 disagreeing candidate got a `zone_level` base statement — contradicting the adjacent comment ("The chosen range is the winning zone_level statement; the losing candidate layers are conflict rows").
- **Measured:** **93** emitted `zone_level` base entities (those with ≥1 conflict) vs ~826 areas with a chosen range in v1.4 whose conflict-free bases were unemitted in PG.
- **Fix:** moved the exact `addBaseLayer("zone_level", aid, "level_range", fmt.Sprintf("%d-%d", chosenMin, chosenMax), chosenLayer, "oracle:zone_levels."+chosenLayer)` call (with its error return) and its comment above `if len(conflicts) == 0 { continue }`, so `continue` now guards only the conflict loop. Candidate selection, `chosenLayer`/`chosenMin`/`chosenMax`, and conflict rows are unchanged; conflict count is unchanged.
- **Test:** `oracle_cookbook_fixes_test.go` `TestZoneLevelBaseEmittedWithoutConflicts` (area 1: base `10-20` GUID `:1`, source `oracle:zone_levels.anchor_client` + 1 `:c1` conflict; area 2: base `"15-25"` + 0 conflicts).

## Pre-existing test expectations

**None modified.** All pre-existing tests pass unchanged; new tests live in `head/internal/pipeline/client/client_test.go`, `head/internal/pipeline/spell/spell_power_cost_test.go`, and `head/internal/pipeline/oracle/oracle_cookbook_fixes_test.go`.

## Owner-only decisions deliberately NOT made here

1. **`quest.level` precedence `Q -> P` (Polestar ahead of E) in `ORACLE.md` v1** — external sample showed 6 wrong Q/P winners vs E; candidate `E → Q → P` matched 7/7 sampled pool checks (pool-expansion validation running separately). Ladder in `oracle.go:378–390` left exact.
2. **`npc.level` Q-first ladder** — 360 disputed rows, 4/4 external sample wrong; proposed client/`CreatureDifficulty`-corrected + P/E/Q order candidate pending sample expansion (`chooseNPCLevel` in `held_layers.go` untouched).
3. **`zone` v1.4 `anchor_wiki` classic bands** — Westfall `10–20` vs Forever `9–18` and Barrens `10–25` vs Forever `10–33` (`anchor_wiki` is owner-ruled Tier 0 in v1.4).
4. **`zone` v1.4 `derived_client_exploration` bands on Dungeon/Raid `AreaTable` maps** — area `16018` (`Map.InstanceType=2`, map 2832) and `16362` (`Map.InstanceType=1`, map 2806); v1.4 spec keys on `AreaTable` subtree without instance exclusion.
5. **`zone_level` `derived_quest_levels` p15–p85 clipping** — Deadmines (area 1581) clipped to `18-21` vs `15-25` (frozen O3 percentile constant).
6. **`item_rewards` Polestar source JSONL gaps** — missing Forever items `270030` (quest 1013) and `247824` (quest 91736), and wrong counts on quest 9332: source-data gap in Polestar `quest_reward.jsonl` (kind tags verified 100% correct).
7. **`item_detail` `description`/`class_id` not merged into API v1 `item.fields`** — surface/API merge scope outside this cookbook-only change.
