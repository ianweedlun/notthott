# ASK-REPUTATION-TEMPL-2026-12-27 — Convert Ask `reputation` view to typed `templ` component

- **Date:** 2026-12-27
- **Base:** `68a1bc51c90b315e5e2e695300bdf3532ccdd5743307e13937c2ad801df2412c`
- **Branch:** `feat/ask-reputation-templ`
- **Backup ref:** `backup/n6-rep-candidate`

## Summary

Converted the Ask `reputation` view (`View.Kind == "reputation"`, `Intent == "reputation"`) from legacy string-built `ViewHTML` (`@templ.Raw`) to a typed `templ` component `ReputationAnswerView` in `head/internal/surfaces/ask/answer_reputation.templ` (with pure Go view-model helpers in `head/internal/surfaces/ask/answer_reputation_helpers.go`).

- `convertedPresentation(vm)` in `head/internal/surfaces/ask/answer_template_helpers.go` now returns `true` for `View.Kind == "reputation"` and `Intent == "reputation"`, closing the `rawViewAllowed(vm)` bypass.
- `AskResult` in `head/internal/surfaces/ask/ask.templ` routes `vm.Resp.View != nil && vm.Resp.View.Kind == "reputation"` to `@ReputationAnswerView(vm.Resp.View)`.
- Legacy `renderReputationView` in `head/internal/surfaces/ask/ask_view_html.go` remains untouched (0 diff) so `TestAskSurfaceReputationCapnoteAndCandidatesOffline` continues to pass unmodified.
- Zero `@templ.Raw` in `answer_reputation.templ`.

## Verification

- `cd head && go build ./... && go vet ./internal/surfaces/ask/...`: exit 0
- `cd head && go test -count=1 ./...`: exit 0 (all pre-existing tests pass unmodified; 9 targeted tests in `-run 'Reputation|Converted|Template|Capnote'` pass)
- `bash scripts/verify_reputation_view_templ.sh` on `PORT=19011` and `PORT=19072`: both `SUMMARY pass_count=35 fail_count=0` (exit 0)
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_reputation_view_templ.sh` (pre-fix prod): `SUMMARY pass_count=23 fail_count=10` (exit 1)
- OpenAPI `AskResult` validation: `2/2` valid (`Stormwind reputation`, `Orgrimmar reputation`)
- API `view` JSON parity vs `:8123`: identical
- `density_budget.py`: `breaches: []` across all 13 rows
- `impeccable detect --no-advisory`: `prod_non_advisory=0`, `candidate_non_advisory=0`
- `toolkit/tests/test_doc_lint.py`: exit 0
