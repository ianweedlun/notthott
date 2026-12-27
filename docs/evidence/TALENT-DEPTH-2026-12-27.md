# TALENT-DEPTH-2026-12-27 — Talent Order + Highest Trainable Ranks on `/talents/{class}`

- **Date:** 2026-12-27
- **Task:** `t_c5f07a0d` (implementer: `bender`)
- **Branch:** `feat/talent-depth` (backup ref: `backup/talent-depth-candidate`)
- **Base (`origin/main`):** `88b445962e6f689e3082cb4c3b18043d623475c80c00c8367b7249bbbac666df` (includes `#401` `PrereqRank` fix and `scripts/verify_talent_prereq.sh`)
- **Data source:** Read-only PostgreSQL `oracle_v3_f1_b777b9da` (`PGOPTIONS='-c default_transaction_read_only=on'`)

## Summary of changes

Added two additive, JS-off-complete SSR panels below the three talent trees on `/talents/{class}` via a single `@TalentDepthPanel(vm)` call in `head/internal/surfaces/talents/talents.templ`:

1. **Talent Order (`data-talent-order="v1"`):**
   - Computed server-side in `buildTalentOrder` (`head/internal/surfaces/talents/talents_depth.go`) from the validated `plannerModel.ranks` produced after `#401` prerequisite and tier validation (`model.evaluate(pairs)`), never from raw unvalidated `?b=` query parameters.
   - Emits one `<li data-order-step>` per spent point inside `<ol data-talent-order-list>`, capped at `plannerTotalCap` (51).
   - **Level formula:** reuses the on-page `level − 9` convention (`plannerFirstPointLevel = 10`, `talentPointLevel(i) = 10 + (i - 1)`, so point 1 → Level 10 and point 51 → Level 60).
   - **Ordering rule:** simulates spending 1 point at a time from an empty `plannerModel` using `sim.canAdd` toward target ranks, choosing the next legal candidate by deterministic tie-break: `tier ASC → tree order ASC → numeric talent ID ASC`. Because every step passes `canAdd` from empty state, every 1..N prefix state satisfies `stateValid()` by construction, and multi-rank talents emit ranks `1..k` in order.
   - **Empty build:** renders `"No points allocated yet — choose talents above to generate a talent order."` with 0 order rows.

2. **Highest Trainable Ranks (`data-trainable-ranks="v1"`):**
   - Implemented via optional interface `TrainableRanksQuerier` (keeping existing `Querier` and all pre-existing `*_test.go` files untouched) and `poolQuerier.ClassTrainableRanks` (`talents_depth.go`).
   - **SQL definition (measured against `public.v_field_provenance`):** expands `kind = 'trainer_service' AND property = 'trainers'` JSON arrays joined to class trainer NPCs (`kind = 'npc' AND property = 'subname' AND (value_json #>> '{}') = '<ClassName> Trainer'`). Per distinct `spell_id` (`ts.entity_id`), picks the highest row ordered by `train_level DESC, (rank_text <> '') DESC, rank_text DESC, npc_id ASC`. Output rows are sorted by `train_level DESC, LOWER(spell_name) ASC, numeric spell_id ASC`.
   - **Measured per-class distinct `spell_id` counts in `oracle_v3_f1_b777b9da`:**
     - Druid: 0 (honest empty state)
     - Hunter: 124
     - Mage: 161
     - Paladin: 147
     - Priest: 164
     - Rogue: 5
     - Shaman: 0 (honest empty state)
     - Warlock: 0 (honest empty state)
     - Warrior: 0 (honest empty state)
   - Every row renders a bracketed `[Spell Name]` link to `/spells/{spell_id}` (`data-notthott="spell:{spell_id}"`), highest train level, and `rank_text`.
   - Provenance stays inside closed `<details class="prov-drawer">` drawers; no provenance-brag copy appears outside `<details>`.

3. **Deferred follow-up — Era `Changed levels` badges:**
   - Probed `head/internal` for `SpellLevels` / `BaseLevel`: those tables exist only in the external diff SQLite artifact (`NOTTHOTT_DIFF_PATH`, read in `oracle2/surfaces_c.go`), not in PostgreSQL `v_field_provenance`. Per scope rules (no ad-hoc SQLite opens inside `talents`, no `main.go`/flag edits), `Changed levels` badges are omitted in this slice and tracked as a deferred follow-up.

## Generated templ files

- `/home/ian/go/bin/templ generate -path ./internal/surfaces/talents` regenerated `head/internal/surfaces/talents/talents_templ.go` and generated `head/internal/surfaces/talents/talents_depth_templ.go`.

## Verification evidence

### Sabotage proof (pre-wiring failure)
Before inserting `@TalentDepthPanel(vm)` into `talents.templ`, running `NOTTHOTT_DSN= go test -v -count=1 -run TestTalentDepthSSR ./internal/surfaces/talents/...` failed:
- `TestTalentDepthSSRPanelsAndEmptyStates/druid_seeded_build_renders_talent_order_and_honest_trainable_empty_state`: `data-talent-order panel count = 0, want 1`
- `TestTalentDepthSSRPanelsAndEmptyStates/empty_build_renders_honest_empty_state_and_0_order_rows`: `data-talent-order panel count = 0, want 1`
- `TestTalentDepthSSRPanelsAndEmptyStates/mage_renders_highest_trainable_ranks_sorted_with_bracket_links_and_clean_copy`: `mage talent order rows = 0, want 7`, `mage trainable ranks rows = 0, want 3`

### Go build, vet, and unit tests (hermetic, no DB)
- `cd head && go build ./... && go vet ./...` → exit 0
- `NOTTHOTT_DSN= go test -v -count=1 ./internal/surfaces/talents/...` → PASS (all pre-existing tests including `#401` prereq tests + new `talents_depth_test.go`, ZERO edits to pre-existing `*_test.go`)
- `NOTTHOTT_DSN= go test ./...` → all packages PASS

### Live verify script (`scripts/verify_talent_depth.sh`)
`PORT=19191 bash scripts/verify_talent_depth.sh` → exit 0 (`SUMMARY pass_count=13 fail_count=0`):
- Discovered all 9 class slugs from `/talents`
- Talent Order parity on 3 seeded legal builds:
  - `/talents/druid?b=761:1,762:4,921:2,763:1`: 8/8 rows, levels `[10..17]`
  - `/talents/mage?b=74:2,76:3,75:2`: 7/7 rows, levels `[10..16]`
  - `/talents/warrior?b=124:3,127:2,126:2`: 7/7 rows, levels `[10..16]`
- Prereq-illegal `/talents/druid?b=921:1`: planner notice present, 0 order rows
- Highest Trainable Ranks SQL `COUNT(DISTINCT spell_id)` parity across all 9 classes + top-3 `(level, rank_text)` SQL spot-checks matched
- 15 sampled `/spells/{id}` links across classes returned HTTP 200 (0 failures)
- JS-off Playwright (`java_script_enabled=False`) at `1440x900` and `390x844` on `/talents/druid?b=761:1,762:4,921:2,763:1` and `/talents/mage?b=74:2,76:3,75:2`: panels present, 0 visible text nodes `< 12px`, 0 horizontal overflow
- Density `measure_html` on `/talents/druid?b=761:1,762:4,921:2,763:1`: `reading=808`, `hidden=6426`, `dom=7234`, `closed_details=53` (no `/talents/{class}` row in `density-budget.json`)

### `impeccable` detector baseline vs candidate
- `1440x900`: baseline (`:8123/talents/druid`) = 0 findings, candidate (`:19192/talents/druid?b=761:1,762:4,921:2,763:1`) = 0 findings (`new=0`)
- `390x844`: baseline (`:8123/talents/druid`) = 0 findings, candidate (`:19192/talents/druid?b=761:1,762:4,921:2,763:1`) = 0 findings (`new=0`)
