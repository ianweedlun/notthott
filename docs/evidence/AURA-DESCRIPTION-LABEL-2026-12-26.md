# Spell `aura_description` Human Label & Token-Free Main Row (2026-12-26)

- **Issue:** #343 (QA-75 RED-1)
- **Base SHA:** `28ba0d8794fe892e5bec7c64d9b6b940aeeeaa438133fbb9c051ca4aaf51e345`
- **Branch:** `fix/spell-aura-label`

## Root Cause
1. `propertyLabels` in `head/internal/surfaces/records/records.go` lacked `"aura_description"`, causing `labelForProperty` to fall back to the raw snake_case key `aura_description` in the `<th>` of `/spells/{id}`.
2. `formatRow` had no dedicated branch for `aura_description` and passed raw client template strings (e.g., `"Movement slowed by $w1%."` on `/spells/116`) directly into `f.Text`, while `render.ClientText` only splits `$b`/`$B` line breaks and does not resolve `$w1` tokens.

## Fix Summary
- Added `"aura_description": "Aura description"` to `propertyLabels` (covering 100% of `preferredPropOrder` across `item`, `quest`, `npc`, `object`, and `spell` with human labels).
- Added `formatAuraDisplay(s string) string` and a `case "aura_description":` branch in `formatRow` to render a token-free, truthful main-row value (`[value]` for simple variable tokens such as `$w1%` -> `[value]`, or an explicit non-computed notice for `$?`/`${` conditional expressions).
- Verified `render.ProvenanceDrawer` renders `raw: <code>{ row.ValueJSON }</code>` from `ProvRow` (`oracle2.FieldRow`) rather than `f.Text`, preserving the exact raw client template inside `<details class="prov-drawer">`.

## Verification Gates
- `go test -count=1 ./...` in `head/`: exit 0 (0 edits to pre-existing `*_test.go`).
- `head/internal/surfaces/records/aura_display_test.go`: `TestFormatAuraDisplay`, `TestPropertyLabelsCoverage` (all `preferredPropOrder` keys across 5 kinds), and `TestBuildDetailViewModelAuraDescriptionFormatRow` PASS.
- `scripts/verify_aura_label.sh` on `PORT=18701` and `PORT=18740` against read-only `oracle_v2_b1_prod_02a730c3` (`statements = 863,001`): `SUMMARY pass_count=34 fail_count=0` (5 spells: `116`, `1006`, `10159`, `10160`, `10161` + `/spells/116` `Cast time` / `Cooldown` regressions + raw `$w1` preserved in `<details>`).
- Pre-fix sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123`): `SUMMARY pass_count=18 fail_count=16` (exit 1).
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:18702 --json`: `breaches: []`, `ok: true` (all 13 rows).
- `impeccable detect` at `1440x900` and `390x844` on `/spells/116` and `/spells/1006`: 0 non-advisory findings (`total=0/0` at `1440x900`, `total=1/1` advisory-only at `390x844`).
- `toolkit/tests/test_doc_lint.py`: exit 0.
