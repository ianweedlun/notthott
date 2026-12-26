# Spell base-fact friendly labels & values (2026-12-26)

## Scope

SSR-only presentation of the six Batch-1 spell base-fact properties on `/spells/<id>` in `head/internal/surfaces/records/`:

| Property | Visible label | Display format | Example (`116` / `205`) |
| --- | --- | --- | --- |
| `cast_time_ms` | Cast time | `<sec> sec (<ms> ms)` | `1.5 sec (1500 ms)` / `1.8 sec (1800 ms)` |
| `duration_ms` | Duration | `<sec> sec (<ms> ms)` | `5 sec (5000 ms)` / `6 sec (6000 ms)` |
| `cooldown_ms` | Cooldown | `No cooldown` when `0`; `<sec> sec (<ms> ms)` when `> 0`; `<ms> ms` when negative | `No cooldown` |
| `gcd_ms` | Global cooldown | `<sec> sec (<ms> ms)` | `1.5 sec (1500 ms)` |
| `range_min_yards` | Min range | `<trimmed> yd` | `0 yd` |
| `range_max_yards` | Max range | `<trimmed> yd` | `30 yd` |

- Pure formatter: `head/internal/surfaces/records/spell_base_labels.go` (`formatSpellBaseFact`). Parse failure (`strconv.ParseFloat(strings.TrimSpace(raw), 64)` error, NaN, or Inf) returns `ok=false` and falls through to generic present rendering.
- `records.go` change is strictly six narrow `case` branches guarded by `kind == "spell"` emitting `makeField(prop, lbl, txt, "present", false, nil)`. `data-field="<prop>"` and provenance `<details>` (reading `ProvRow`/`Statements` raw) are unchanged.
- API raw numeric `fields` come from `head/internal/surfaces/apiv1/` reading `ValueJSON` directly (`decodeFieldValue`), not from `buildDetailViewModel`; no API mapper guard was needed and `apiv1/` is untouched.
- Positive-cooldown live sample found via read-only SQL: spell `10059` (`cooldown_ms = 60000` → `60 sec (60000 ms)`).

## Base and verification

Base: `03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc` (exact `origin/main` at cut).

Measured results on the candidate tree (all preview servers bound to `127.0.0.1` on ports `18381`/`18382` only, `PGOPTIONS='-c default_transaction_read_only=on'` against `oracle_v2_b1_prod_02a730c3`, never touching `:8123`):

- `gofmt -l` on touched Go files: clean (empty output).
- `cd head && go vet ./internal/surfaces/records/...`: exit `0`.
- `go test -count=1 -v -run 'SpellBase|BaseLabels' ./internal/surfaces/records/...`: `TestSpellBaseLabelsFormat` PASS, `TestSpellBaseLabelsDetailViewModelAndHTML` PASS (2 tests, 0 failures).
- `go test -count=1 ./internal/surfaces/records/...`: exit `0`.
- `cd head && go test -count=1 ./...`: exit `0` (bare-runner hermetic; no PG or `/home/ian/notthott-data` dependency added).
- `PORT=18381 DSN="dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql" bash scripts/verify_spell_base_labels.sh`:
  `SUMMARY pass_count=15 fail_count=0`, script exit `0`, port `18381` verified released.
  - `/spells/116` rows: `Cast time` / `1.5 sec (1500 ms)`, `Cooldown` / `No cooldown`, `Duration` / `5 sec (5000 ms)`, `Global cooldown` / `1.5 sec (1500 ms)`, `Min range` / `0 yd`, `Max range` / `30 yd` (no `empty — present, no text` placeholder).
  - `/spells/205` rows: `Cast time` / `1.8 sec (1800 ms)`, `Duration` / `6 sec (6000 ms)`.
  - Provenance drawers still contain `client:SpellCastTimes.Base` (`raw: 1500`) and `client:SpellCooldowns.RecoveryTime` (`raw: 0`).
  - `/api/v1/spells/116` raw JSON numeric `fields.cast_time_ms == 1500`, `fields.cooldown_ms == 0`, `fields.range_max_yards == 30` (all JSON numbers, not strings).
  - Spell `10059` HTML `cooldown_ms` = `60 sec (60000 ms)` and `/api/v1/spells/10059` raw `fields.cooldown_ms` numeric `60000`.
- Density (`python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:18382 --budget /tmp/wt-spell-base-labels/toolkit/density-budget.json --json`):
  13 budget rows all `status == "ok"`, `breaches: []`. `density_budget.measure_html` reading words: `/spells/116` = `262` (`dom` 444), `/spells/205` = `264` (`dom` 446) — both `< 800`.
- Impeccable (`TMPDIR=/tmp/imp-tmp .../impeccable detect http://127.0.0.1:18382/spells/116 --viewport ... --json`):
  - `1440x900`: 0 findings (0 non-advisory).
  - `390x844`: 0 non-advisory; 1 pre-existing advisory `straggler` (`antipattern: straggler`).
- W3B `item` `allowable_class` handling and all pre-existing `*_test.go` files untouched; records package tests (including W3B tests) pass unmodified.
