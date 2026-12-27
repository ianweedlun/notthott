# Evidence: Shared Footer Straggler + `/search` Intro Line-Length Impeccable Debt

- **Date:** 2026-12-27
- **Branch:** `fix/impeccable-footer-search-debt`
- **Base commit:** `88b445962e6f689e3082cb4c3b18043d623475c80c00c8367b7249bbbac666df`
- **Scope (CSS-only, zero visible text changes):**
  - `head/internal/render/shell.templ` + generated `head/internal/render/shell_templ.go`: added inline `style="text-wrap:pretty;"` on `<p class="disclaimer leading-relaxed max-w-prose mx-auto">{ FooterDisclaimer }</p>`.
  - `head/internal/surfaces/search/search.templ` + generated `head/internal/surfaces/search/search_templ.go`: added inline `style="max-width:62ch;"` on `<p class="text-sm text-base-content/75">`.
  - `scripts/verify_impeccable_debt.sh`: live Impeccable detector + Playwright verification script.
  - No `*_test.go`, `render.go`, `app.css`, `density-budget.json`, `main.go`, or OpenAPI files touched.

## Before / After Impeccable Detector Findings (8 runs)

Measured via `scripts/verify_impeccable_debt.sh` using `impeccable detect <URL> --json --viewport <vp>` (`TMPDIR=/tmp/imp-tmp`).

- **Before (`EXTERNAL_BASE=http://127.0.0.1:8123`, pre-fix prod, read-only GET):** exit `1`, `SUMMARY pass_count=38 fail_count=4`, `PRE_FIX_SIGNATURE total_1440=5 total_390=0 total=5`.
- **After (`PORT=19201`, candidate preview against read-only `oracle_v3_f1_b777b9da`):** exit `0`, `SUMMARY pass_count=42 fail_count=0`, `total_1440=0 total_390=0 total=0`.

| Route | Viewport | Before findings | Before details | After findings |
| --- | --- | ---: | --- | ---: |
| `/zones` | `1440x900` | 1 | `straggler(advisory)@p.disclaimer.leading-relaxed` | 0 |
| `/zones` | `390x844` | 0 | — | 0 |
| `/reputation` | `1440x900` | 1 | `straggler(advisory)@p.disclaimer.leading-relaxed` | 0 |
| `/reputation` | `390x844` | 0 | — | 0 |
| `/trainers` | `1440x900` | 1 | `straggler(advisory)@p.disclaimer.leading-relaxed` | 0 |
| `/trainers` | `390x844` | 0 | — | 0 |
| `/search?q=frostbolt` | `1440x900` | 2 | `line-length(warning)@p.text-sm.text-base-content\/75`, `straggler(advisory)@p.disclaimer.leading-relaxed` | 0 |
| `/search?q=frostbolt` | `390x844` | 0 | — | 0 |
| **Total** | **1440 + 390** | **5 (5 + 0)** | **4 footer stragglers + 1 search line-length** | **0 (0 + 0)** |

## Computed Styles & Layout (Playwright Chromium)

Measured at both `1440x900` and `390x844` across all 4 routes:

- **`p.disclaimer` computed `text-wrap`:**
  - Before (`:8123`): `textWrapStyle='auto'`, `textWrap='wrap'`, `maxWidth='438.369px'`
  - After (`:19201`): `textWrapStyle='pretty'`, `textWrap='pretty'`, `maxWidth='438.369px'`
- **`/search?q=frostbolt` intro `<p>` (`main header p`) computed `max-width`:**
  - Before (`:8123`): `maxWidth='none'`, `fontSize='14px'`
  - After (`:19201`): `maxWidth='487.826px'`, `fontSize='14px'`
- **Horizontal overflow:** `0` across all 8 route/viewport pairs (`scrollWidth == innerWidth`: `1440 == 1440` and `390 == 390`).
- **12px typography floor:** `0` visible text nodes `< 12px` on `/zones`, `/reputation`, `/search?q=frostbolt` (both viewports), and `0` in shared `nav`/`footer` and body copy on `/trainers`. Note: `/trainers` (`head/internal/surfaces/layerindex/layerindex.templ`, outside this card's file allowlist) has 2 pre-existing `.btn-xs` controls without `text-xs` (`Filter` button and `Next ›` pager link, `11px`); left untouched per allowlist and logged transparently by `verify_impeccable_debt.sh` (`preexisting_out_of_scope_btn_xs=2`).

## Density Equality (`toolkit/scripts/density_budget.py` `measure_html`)

Visible text is unchanged; full-page HTML reading word counts match identically before (`http://127.0.0.1:8123`) vs after (`http://127.0.0.1:19202`):

| Route | Before `reading` | After `reading` | Before `dom` | After `dom` | `hidden_in_closed_details` | `closed_details` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `/search?q=frostbolt` | 462 | 462 | 529 | 529 | 67 | 4 |
| `/zones` | 793 | 793 | 860 | 860 | 67 | 4 |

## Verification Commands & Exit Codes

- `cd head && /home/ian/go/bin/templ generate` — exit `0` (`updates=2`: `shell_templ.go`, `search_templ.go`)
- `cd head && go build ./... && go vet ./... && go test ./internal/render/... ./internal/surfaces/search/...` — exit `0` (all tests PASS; `TestSearchSurfaceLivePG` skipped without `NOTTHOTT_DSN`)
- `cd head && go test ./...` — exit `0` (all packages PASS)
- `PORT=19201 bash scripts/verify_impeccable_debt.sh` — exit `0` (`SUMMARY pass_count=42 fail_count=0`)
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_impeccable_debt.sh` — exit `1` (`PRE_FIX_SIGNATURE total_1440=5 total_390=0 total=5`, `SUMMARY pass_count=38 fail_count=4`)
- Port gate checks: `PORT=8123` → exit `2`, `PORT=80` → exit `2`
- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py'` — exit `0`
- `git diff --check` — exit `0`
