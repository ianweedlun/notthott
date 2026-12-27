# Reputation Overview Straggler Typography Polish (2026-12-27)

## Summary

Applied inline `style="text-wrap: pretty;"` and deterministic marker `data-rep-overview-pretty="1"` to the `/reputation` overview lead prose `<p>` element in `OverviewPage` (`head/internal/surfaces/reputation/reputation.templ`), preserving all visible text, link `href`s, `FactionPage`, and `reputation.go` unchanged.

## Changes

- `head/internal/surfaces/reputation/reputation.templ`: Added `style="text-wrap: pretty;"` and `data-rep-overview-pretty="1"` on the `OverviewPage` lead `<p class="rmeta text-xs text-base-content/75">` element. Zero diff to `FactionPage` or any text node.
- `head/internal/surfaces/reputation/reputation_templ.go`: Regenerated with `templ generate` (`v0.3.1118`, verified 0 diff on re-run and 0 diff on all sibling `*_templ.go`).
- `head/internal/surfaces/reputation/reputation_overview_typo_test.go`: Added hermetic unit tests `TestReputationOverviewLeadPrettyStyle`, `TestReputationOverviewTextContentUnchanged`, and `TestReputationOverviewHXPartialNoTooltipScript`.
- `scripts/verify_reputation_overview_straggler.sh`: Added live/preview verification script (`PORT` 1024..65535 except 8123; `EXTERNAL_BASE` read-only GET mode) checking `data-rep-overview-pretty="1"`, inline `text-wrap: pretty`, `HX-Request` partial tooltip script count, Playwright `1440x900` + `390x844` `getComputedStyle(el).textWrapStyle == "pretty"`, zero overflow, and `<main>` `innerText` parity with prod.

## Verification

- `cd head && go build ./... && go vet ./internal/surfaces/reputation/... && go test -count=1 ./...`: exit 0 (`TestReputationOverview*` 3/3 PASS; zero edits to pre-existing `*_test.go`).
- Pre-fix live prod sabotage run (`PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_reputation_overview_straggler.sh`): exit 1 (`SUMMARY pass_count=13 fail_count=4`).
- Preview verification (`PORT=19019` and `PORT=19112`): both exit 0 (`SUMMARY pass_count=18 fail_count=0`), `computed_text_wrap=pretty`, `<main>` `innerText` identical to prod (`2581` chars).
- `impeccable detect --no-advisory` on `/reputation`: prod `0` (`390x844`: 0, `1440x900`: 0) vs candidate `0` (`390x844`: 0, `1440x900`: 0); `cand_straggler_390 == 0` non-advisory (the only advisory `straggler` finding on `/reputation` @390x844 is on footer `p.disclaimer.leading-relaxed` in `render/shell.templ`, outside this card's scope).
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:19019 --budget toolkit/density-budget.json`: exit 0, 0 breaches across all 13 routes.
- Served DB `public.statements`: `863,001`.
