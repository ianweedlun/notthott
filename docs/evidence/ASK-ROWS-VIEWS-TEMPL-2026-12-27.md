# ASK-ROWS-VIEWS-TEMPL-2026-12-27 — Convert Ask rows-table views to typed `templ` components

- **Date:** 2026-12-27
- **Base:** `438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706`
- **Branch:** `feat/ask-rows-views-templ`
- **Backup ref:** `backup/rowsviews-candidate`

## Summary

Converted the Ask rows-table views (`item_sources`, `vendors_sold_by`, `trainers_taught_by`) from legacy string-built `ViewHTML` (`@templ.Raw`) to typed `templ` components in `head/internal/surfaces/ask/rows_views.templ` (with pure Go view-model helpers in `head/internal/surfaces/ask/rows_views_helpers.go`):

- `ItemSourcesView` (`data-rows-view="item_sources"`) mirrors `renderItemSourcesView`: honest empty-availability message, `Designed drop sources (world:polestar)` and `Player-recorded samples (world:eglink)` section labels as `<h3>` (no skipped heading level after `AnswerHeading`'s `<h2>`), Source/Type/Chance and Source/Chance/Windows tables, truncation capnote with `/api/v1/items/<id>` JSON link, and gaps line.
- `VendorsSoldByView` (`data-rows-view="vendors_sold_by"`) renders the `NPC`/`Name`/`Stack`/`Record` table mirroring `renderRowsTable`, one `<tr data-rows-view-row="1">` per `v.Rows` element in order; the name cell links `/npcs/<npc_id>` when the API row's `href` is empty (never an empty href).
- `TrainersTaughtByView` (`data-rows-view="trainers_taught_by"`) renders the `NPC`/`Name` table, one `<tr data-rows-view-row="1">` per `v.Rows` element in order, house bracket links from the row `href`.
- `convertedPresentation(vm)` in `head/internal/surfaces/ask/answer_template_helpers.go` now returns `true` for the three `View.Kind`s and the `item_sources` / `vendors_sold_by` / `trainers_taught_by` intents, closing the `rawViewAllowed(vm)` bypass (`rawViewAllowed` itself untouched).
- `AskResult` in `head/internal/surfaces/ask/ask.templ` routes the three view kinds to the new components.
- Legacy `renderRowsTable` / `renderItemSourcesView` in `head/internal/surfaces/ask/ask_view_html.go` remain untouched (0 diff).
- Zero `@templ.Raw` in `rows_views.templ`.

## Verified live queries

- `item_sources`: `where does item 10338 drop?` (3 designed rows)
- `vendors_sold_by`: `who sells item 85?` (1 row)
- `trainers_taught_by`: `who teaches spell 116?` (2 rows)

## Verification

- `gofmt -l`: clean
- `cd head && go build ./... && go vet ./internal/surfaces/ask/...`: exit 0
- `cd head && go test -count=1 ./...`: exit 0 (all pre-existing tests unmodified; 6 new tests in `rows_views_template_test.go` pass)
- `templ generate` (v0.3.1118) targeted to `ask.templ` + `rows_views.templ`: reproducible byte-identical; sibling `_templ.go` 0 diff
- `bash scripts/verify_rows_views_templ.sh` on `PORT=19021` and `PORT=19132`: both `SUMMARY pass_count=40 fail_count=0` (exit 0)
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_rows_views_templ.sh` (pre-fix prod): `SUMMARY pass_count=23 fail_count=13` (exit 1, no traceback)
- OpenAPI `AskResult` validation: `3/3` valid
- API `view` JSON parity vs `:8123`: identical for all 3 queries
- `density_budget.py`: `breaches: []` across all 13 rows
- `impeccable detect`: `prod_non_advisory=0`, `candidate_non_advisory=0`, `cand_line_length_findings=0` (3 queries x 2 viewports)
- `toolkit/tests/test_doc_lint.py`: exit 0
