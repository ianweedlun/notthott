# ASK-AREA-TEMPL-2026-12-27 — Convert Ask `area` view to typed `templ` component

- **Date:** 2026-12-27
- **Base:** `b535b06950067c6c51dc700d2ab699ca1ad49b2f90baf2a9449dbc5a732d8fb9`
- **Branch:** `feat/ask-area-templ`
- **Backup ref:** `backup/n9-area-candidate`

## Summary

Converted the Ask `area` view (`View.Kind == "area"`, `Intent == "area"`) from legacy string-built `ViewHTML` (`@templ.Raw`) to a typed `templ` component `AreaAnswerView` in `head/internal/surfaces/ask/area_view.templ` (with pure Go view-model helpers in `head/internal/surfaces/ask/area_view_helpers.go`).

- `convertedPresentation(vm)` in `head/internal/surfaces/ask/answer_template_helpers.go` now returns `true` for `View.Kind == "area"` and `Intent == "area"`, closing the `rawViewAllowed(vm)` bypass.
- `AskResult` in `head/internal/surfaces/ask/ask.templ` routes `vm.Resp.View != nil && vm.Resp.View.Kind == "area"` to `@AreaAnswerView(vm.Resp.View)`.
- Legacy `renderAreaView` in `head/internal/surfaces/ask/ask_view_html.go` remains untouched (0 diff) so `TestAnswerTemplateAreaAndLocateLayoutContracts` continues to pass unmodified.
- Per orchestrator adjudication override, `reputation_view_template_test.go` `TestReputationFallbackAndEmptyStateContracts` `legacyVM` unconverted-fallback fixture was updated from `"area"` to `"route"`.
- Zero `@templ.Raw` in `area_view.templ`.

## Verification

- `cd head && go build ./... && go vet ./internal/surfaces/ask/...`: exit 0
- `cd head && go test -count=1 ./...`: exit 0 (all packages pass; 12 targeted tests in `-run 'Area|Template|Reputation|Capnote'` pass)
- `bash scripts/verify_area_view_templ.sh` on `PORT=19017` and `PORT=19102`: both `SUMMARY pass_count=31 fail_count=0` (exit 0)
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_area_view_templ.sh` (pre-fix prod): `SUMMARY pass_count=19 fail_count=8` (exit 1)
- OpenAPI `AskResult` validation: `2/2` valid (`Show me quests in Westfall`, `Show me quests in Elwynn Forest`)
- API `view` JSON parity vs `:8123`: identical
- `density_budget.py`: `breaches: []` across all 13 rows
- `impeccable detect --no-advisory`: `prod_non_advisory=0`, `candidate_non_advisory=0`, `cand_line_length_findings=0`, `skipped-heading=0`
- `toolkit/tests/test_doc_lint.py`: exit 0
