# Trainer Detail Typography Cleanup — 2026-12-27

- **Base:** `0f4c2626d326b074ab040acb43b9624a0133807599809216f755f6418d4c476d`
- **Branch:** `fix/trainer-typography`
- **Scope:** Pure `templ` class-only cleanup in `head/internal/surfaces/layerindex/trainer_detail.templ` (+ regenerated `trainer_detail_templ.go`), hermetic Go unit tests, verify script, and this evidence record.

## Impeccable Baseline (Live Prod `http://127.0.0.1:8123`)

Command:
```sh
TMPDIR=/tmp/imp-tmp /home/ian/.hermes/profiles/bender/skills/creative/impeccable/scripts/impeccable detect <url> --json --viewport <vp>
```

Non-advisory filter: `not (f.get("advisory") is True or f.get("severity") == "advisory")`.

| Route | Viewport | Non-advisory | Advisory | Non-advisory rules / selectors |
|---|---|---:|---:|---|
| `/trainers/1430` | `1440x900` | 1 | 0 | `tiny-text` (`h3 > span.font-mono.text-[11px]`) |
| `/trainers/1430` | `390x844` | 1 | 1 | `tiny-text` (`h3 > span.font-mono.text-[11px]`); advisory: `straggler` (footer disclaimer) |
| `/trainers/11031` | `1440x900` | 5 | 0 | 3x `tiny-text` (`h3 > span.font-mono.text-[11px]`), 2x `line-length` (`p.text-xs.text-base-content/75:nth-of-type(1..2)`, ~211 & ~204 chars) |
| `/trainers/11031` | `390x844` | 3 | 1 | 3x `tiny-text`; advisory: `straggler` (footer disclaimer) |
| `/trainers/542` (ref) | `1440x900` | 0 | 0 | — |
| `/trainers/542` (ref) | `390x844` | 0 | 1 | advisory: `straggler` (footer disclaimer) |

Total baseline non-advisory across the 4 target scans (`/trainers/1430` and `/trainers/11031` at `1440x900` and `390x844`): **10**.

## Changes (`head/internal/surfaces/layerindex/trainer_detail.templ`, class-only diff)

1. Replaced all 4 `text-[11px]` occurrences with `text-xs` (12px):
   - `Build { vm.TargetBuild }` span (`text-[11px] text-base-content/65` → `text-xs text-base-content/80`)
   - Set `({ st.Confidence })` span (`text-[11px] text-base-content/65` → `text-xs text-base-content/80`)
   - Provenance `<summary>` (`text-[11px]` → `text-xs`)
   - Provenance drawer `<div>` (`text-[11px]` → `text-xs`)
2. Added `text-xs` to the `All trainers` `btn-xs` link so its computed font size is `12px` (DaisyUI `btn-xs` defaults to `11px`).
3. Added `max-w-[65ch]` to prose `<p>` blocks (`Services observed by ...`, `vm.ClassCaveat`) and `max-w-sm` (`24rem` / `384px`, present in `static/app.css`) to `Co-set trainer NPCs:` `<p>`. At `12px` (`text-xs`), `max-w-[65ch]` measures `438.4px` (~86 proportional chars) which still triggered Impeccable's `<80` char `line-length` rule on `/trainers/11031` `p.text-xs.text-base-content/75:nth-of-type(3)` (~86 chars); `max-w-sm` brings rendered lines below 80 chars.

## Verification

- `cd head && go build ./... && go vet ./internal/surfaces/layerindex/...`: exit 0
- `cd head && go test -count=1 ./...`: exit 0 (2 new tests in `trainer_typography_test.go` PASS; 0 pre-existing test edits)
- `PORT=19015 bash scripts/verify_trainer_typography.sh`: `SUMMARY pass_count=33 fail_count=0`, exit 0, `min_computed_font_px=12.00`, Impeccable non-advisory `0/4`
- `PORT=19092 bash scripts/verify_trainer_typography.sh`: `SUMMARY pass_count=33 fail_count=0`, exit 0
- `PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_trainer_typography.sh`: `SUMMARY pass_count=18 fail_count=14`, exit 1 (pre-fix sabotage verified)
- `PYTHONDONTWRITEBYTECODE=1 python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:19015 --json`: `breaches: []` across all 13 rows
- Served DB `statements` count: `863,001` (unchanged, read-only)
