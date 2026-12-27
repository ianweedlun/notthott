# Talent planner: Unspent status (2026-12-27)

Base: `24623345f48d60b8d5adcbd87617a51332f05c5a4a6bc1720a8583dbd7970981` (fresh `origin/main`). Local candidate only; read-only PostgreSQL preview, no production service changes.

## Root cause and fix

- `talents.templ:262` (single tree) and `:294` (class) hardcoded `Available: 51`, including on seeded links. The help at `:278` and `:306` described the total cap as available points.
- `talents.js:530` wrote the current cap into the remaining-points element on initialization and every later render, despite having `totalAllSpent()` at `:526`.
- SSR now uses `max(0, plannerTotalCap - vm.TotalSpent)` in both panels. The existing Go `plannerTotalCap` (51 at the default level 60) also supplies the rendered denominator and `data-avail-cap`. Browser uses `Math.max(0, cap - ts)`; `availCap()` still computes `min(totalCap, max(0, level - 9))` and `data-avail-cap` still holds the cap, not the remaining points. Both panels retain `data-available-points` and `text-xs`.

## Tests and verification

- Existing tests and prerequisite/depth scripts: **0 lines edited**. Grep found no old label or value expectations in those files. No prerequisite rules changed.
- New `talents_unspent_test.go` drives the actual SSR handler with hermetic Mage fixtures on `/talents/mage` and `/talents/41`. Expected `(spent, cap, unspent)` tuples: `(0,51,51)`, `(29,51,22)`, `(51,51,0)`. The single-tree seed includes points from a sibling tree. A direct panel render with 52 spent verifies the display clamp beyond the HTTP validator's legal limit.
- Before the fix, `go test -count=1 -run '^TestPlannerSSRUnspent' ./internal/surfaces/talents` exited 1: both 29-point cases read `"51"` instead of `22`; both full builds and the direct overspend case read `"51"` instead of `0`. Fresh builds already had the right number but the wrong label.
- `templ generate` (v0.3.1118), `templ generate -check`, `go build ./...`, `go vet ./...`, `go test -count=1 ./internal/surfaces/talents/...` (`ok`, `0.051s`), and full `go test ./...` exited 0 from `head/`. `python3 toolkit/tests/test_doc_lint.py`: 9 tests, OK.
- `PORT=19261 bash scripts/verify_talent_prereq.sh`: `SUMMARY pass_count=12 fail_count=0`, exit 0. SQL matched 65/65 prerequisite rank pairs; legal and illegal SSR/JS behavior passed; fresh Druid Impeccable reported 0 findings at both widths. Long Chromium temp paths failed on the initial run; reran the unchanged script using short ext4 `XDG_CACHE_HOME=/home/ian/.cache`.
- `PORT=19262 bash scripts/verify_talent_unspent.sh`: `SUMMARY pass_count=16 fail_count=0`, exit 0. Port gate separately refused 8123, 1023, nonnumeric/oversized values, and occupied 19263 before starting a preview.

## Measured SSR and Chromium parity

| Route / five-point seed | Fresh SSR | Seeded SSR (JS off) | Seeded JS before interaction / after two animation frames | Fresh JS left-click / right-click | Seeded level 20 / 10 |
| --- | --- | --- | --- | --- | --- |
| `/talents/druid?b=762:5` (class) | 0/51, Unspent 51 | 5/51, Unspent 46 | 46 / 46 | 1/51, Unspent 50 / 0/51, Unspent 51 | 5/11, Unspent 6 / 5/1, Unspent 0 |
| `/talents/81?b=76:5` (single tree) | 0/51, Unspent 51 | 5/51, Unspent 46 | 46 / 46 | 1/51, Unspent 50 / 0/51, Unspent 51 | 5/11, Unspent 6 / 5/1, Unspent 0 |

Both routes at 1440×900 and 390×844: computed label/value `12px`/`12px`, horizontal overflow `0px`, no Chromium page errors. `/talents/druid?b=921:1` still rendered talent 921 with `data-rank="0"`. Level changes are browser-only; SSR starts at level 60.

Full-page Method M density (reading/DOM words, production GET baseline → preview): fresh Druid `758/7187 → 749/7178`, seeded Druid `785/7214 → 776/7205`, fresh and seeded Arcane `393/2607 → 384/2598`. The deployed budget at the base SHA has no matching talent route rows; all four pages went down by 9 words in both counters.

Seeded Impeccable comparison: both routes at both widths had one existing ranked-icon glow finding in production and preview, with identical rule, selector, and snippet (zero new findings). The existing glow is outside this label fix. After all checks, `ss -tln` showed no listeners in 19260–19269.
