# Faction Quest Links House Hover Tooltips (2026-12-27)

## Summary

Added house embed hover/focus tooltips (`data-notthott="<kind>:<id>"` + `<script src="/embed/tooltips.js" defer></script>`) to supported record links on `/factions/{id}` detail pages (`FactionPage`). Quest links (`/quests/<id>`) and item links (`/items/<id>`) inside `<main>` carry `data-notthott="quest:<id>"` and `data-notthott="item:<id>"` without native `title=` attributes, while unsupported links (`/factions/<id>`, `/reputation`) carry no `data-notthott` attribute. `/embed/tooltips.js` uses event delegation on `document` (`delegated: true`), so HTMX partials (`OverviewResults`, `OutOfRangeResults`) remain free of `<script>` tags.

## Changes

- `head/internal/surfaces/reputation/reputation.go`: Added pure helper `tooltipSpecFromHref(href string) string` mapping the 5 supported record href prefixes (`/quests/`, `/items/`, `/npcs/`, `/spells/`, `/objects/`) with numeric IDs to `<kind>:<id>`, returning `""` for all other hrefs.
- `head/internal/surfaces/reputation/reputation.templ`: Added `tooltipRecordLink(href, name)` for quest and item links on `FactionPage`, and added `<script src="/embed/tooltips.js" defer></script>` once on `FactionPage` (never in HTMX partials).
- `head/internal/surfaces/reputation/reputation_templ.go`: Regenerated with `templ generate` (`v0.3.1118`, verified byte-identical on re-run).
- `head/internal/surfaces/reputation/faction_tooltip_test.go`: Added hermetic unit tests `TestFactionPageTooltipAttrsAndScript`, `TestFactionHTMXPartialsHaveNoTooltipScript`, and `TestTooltipSpecFromHref`.
- `scripts/verify_faction_tooltips.sh`: Added live/preview verification script checking `/embed/tooltips.js`, `/factions/72` (700 quest links) and `/factions/47` (690 quest links), SQL `public.v_field_provenance` cross-check on 5 sampled IDs, Playwright hover/`Escape` on `#notthott-tip.notthott-tip[role='tooltip']`, and `1440x900` + `390x844` overflow checks.

## Verification

- `cd head && go test -count=1 ./...`: exit 0 (all packages pass; `internal/surfaces/reputation` 7/7 tests pass).
- Pre-fix live prod sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_faction_tooltips.sh`): exit 1 (`SUMMARY pass_count=6 fail_count=11`).
- Preview verification (`PORT=19005` and `PORT=19042`): both exit 0 (`SUMMARY pass_count=17 fail_count=0`), including Playwright hover (`#notthott-tip.notthott-tip[role='tooltip']`), `Escape` hide, and `1440x900` + `390x844` zero overflow.
- `density_budget.py --base http://127.0.0.1:19006 --json`: `breaches: []`, `ok: true` across all 13 routes.
- `impeccable detect --no-advisory`: 0 new non-advisory findings on `/factions/72` (676 vs 676 prod at `1440x900`, 0 vs 0 at `390x844`) and `/factions/47` (672 vs 672 prod at `1440x900`, 0 vs 0 at `390x844`).
