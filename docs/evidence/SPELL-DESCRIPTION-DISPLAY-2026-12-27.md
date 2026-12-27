# Spell `description` Main-Row Token-Free Display (2026-12-27)

- **Base:** `9b959762db76c84788bf03228cf24e0f2a4121644716bda5da4b3a201066223e` (`origin/main`)
- **Branch:** `fix/spell-desc-display`
- **Backup ref:** `backup/spell-desc-candidate`

## Problem

On deployed production, `<tr data-field="description">` on spell detail pages (e.g. `/spells/116` Frostbolt) rendered raw WoW client formula and variable tokens (`${$m2$*$<frostdamage>}`, `$s1%`, `$d`, `$o1`, `$?$a...[...]`) directly in the main-row `<td>` outside `<details class="prov-drawer">`.

## Change

1. Added `formatSpellDescriptionDisplay(s string) string` and package-level `reSpell*` regexps in `head/internal/surfaces/records/records.go`:
   - Decodes `$b`/`$B` line breaks via `render.DecodeClientText` and normalizes whitespace.
   - Returns `"Client tooltip template with conditional expressions (variable values not computed; full template in provenance)"` when `$?`, `$[`, or `$]` is present.
   - Replaces `${...}` brace expressions with `[value]`, `$d%` and `$d` (word-boundary) with `[duration]`, `$<name>%`/`$<name>` and `$<...>` with `[value]`, and falls back to `"Client tooltip template (raw formula tokens in provenance)"` if any `$` remains.
   - Never computes, estimates, or invents numeric values.
2. Routed `prop == "description"` when `kind == "spell"` through `formatSpellDescriptionDisplay(s)` in `formatRow` (`ClientText: true`), leaving `aura_description`, `formatAuraDisplay`, `propertyLabels`, and non-spell `description`/`objective_text` unchanged.
3. Added unit tests in `head/internal/surfaces/records/spell_desc_display_test.go` and live/preview verification script `scripts/verify_spell_desc_display.sh`.

## Verification

- `cd head && go build ./... && go vet ./internal/surfaces/records/... && go test -count=1 ./...` -> exit 0 (all packages pass; 0 pre-existing test edits).
- Pre-fix live prod sabotage: `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_spell_desc_display.sh` -> exit 1 (`pass_count=44 fail_count=9`).
- Candidate preview verification:
  - `PORT=18903 bash scripts/verify_spell_desc_display.sh` -> exit 0 (`pass_count=61 fail_count=0`, port released).
  - `PORT=18932 bash scripts/verify_spell_desc_display.sh` -> exit 0 (`pass_count=61 fail_count=0`, port released).
  - All 8 sampled `$`-containing spells (`116`, `133`, `139`, `172`, `348`, `585`, `1006`, `451714`) render zero `$` outside `<details>`, preserve exact SQL raw string inside `<details class="prov-drawer">` `<code>`, match prod `/api/v1/spells/<id>` `fields` JSON, and validate `8/8` against OpenAPI `SpellRecord`.
  - Quest `/quests/5` `description` and `/spells/116` `aura_description` unchanged.
- `density_budget.py` on preview `:18904`: `breaches: []`, all 13 rows `ok`.
- `impeccable detect` on `/spells/116` and `/spells/1006` at `1440x900` and `390x844`: `0` non-advisory findings.
- `og:description` on `/spells/116`: `25 Mana · Rank 1 · Cast time: 1.5 sec (1500 ms) · Cooldown: No cooldown · Build 1.60.1.71619 · Notthott WoW: Forever`.
