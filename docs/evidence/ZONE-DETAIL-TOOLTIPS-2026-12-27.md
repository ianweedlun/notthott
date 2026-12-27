# Zone Detail Record Links House Hover Tooltips (2026-12-27)

## Summary

Added house embed hover/focus tooltips (`data-notthott="<kind>:<id>"` + `<script src="/embed/tooltips.js" defer></script>`) to all supported record links (`npc`, `quest`, `object`, `spell`, `item`) on `/zones/{id}` detail pages (`DetailPage` and its map/roster/checklist sub-templates). Non-record and unsupported links (`/dungeons/...`, `/vendors/...`, `/zones/...`, `/`, `/dungeons`, `/api/v1/zones/...`) remain without `data-notthott`, and HTMX browse partials (`BrowseResults`, `OutOfRangeResults`) remain without any `<script>` tag.

`/embed/tooltips.js` uses event delegation on `document` (`delegated: true`, `mouseover`/`mouseout`/`focusin`/`focusout`/`click`/`keydown`), renders `#notthott-tip.notthott-tip[role='tooltip']`, and hides on `Escape`.

## Changes

- `head/internal/surfaces/zones/zones.templ`: Added pure helpers `zoneDisplayName` and `zoneNotthottAttrs` plus local `zoneRecordLink` template; attached `data-notthott="<kind>:<id>"` to all supported record links in `zoneSpawnPins`, `zoneServicePins`, `zoneRarePins`, `zoneRareSection`, `zoneServiceSection`, `zoneQuestChecklist`, `zoneSpawnControls`, `zonePins`, and `DetailPage` (quests, NPCs, objects); added `<script src="/embed/tooltips.js" defer></script>` once on `DetailPage` while leaving `<script src="/static/zonemap.js" defer></script>` intact.
- `head/internal/surfaces/zones/zones_templ.go`: Regenerated with `templ generate` (`v0.3.1118`, verified byte-reproducible `8a4ebae624b17642a40b6d9417db8366f0ed9ae17ddc16abb85ac7c7fcfc3e85`).
- `head/internal/surfaces/zones/zone_detail_tooltips_test.go`: Added hermetic unit tests `TestZoneNotthottAttrsHelper`, `TestZoneDetailRecordLinksHouseTooltips`, and `TestZoneBrowseHTMXPartialsHaveNoTooltipScript`.
- `scripts/verify_zone_tooltips.sh`: Added live/preview verification script checking `/embed/tooltips.js` HTTP 200, `/zones/12` and `/zones/40` `<main>` link coverage, SQL `public.v_field_provenance` cross-check on 5 sampled IDs, Playwright hover/`Escape` on `#notthott-tip.notthott-tip[role='tooltip']`, `>= 100` links on `/zones/12`, `0` pageerrors, and `1440x900` + `390x844` overflow checks.

## Verification

- `cd head && go build ./... && go vet ./internal/surfaces/zones/... && go test -count=1 ./...`: exit 0 (all packages pass; `internal/surfaces/zones` 23 tests pass including 3 new tests).
- Pre-fix live prod sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_zone_tooltips.sh`): exit 1 (`SUMMARY pass_count=8 fail_count=9`), with `check-sha.sh` confirming `verdict MATCH` on `1fd7430a402424ef82c1b09e8e116908e92fa02156250f01828660d778cd27d3`.
- Preview verification (`PORT=19007` and `PORT=19052`): both exit 0 (`SUMMARY pass_count=17 fail_count=0`), covering 566 supported links on `/zones/12` (346 unique `data-notthott` values) and 460 supported links on `/zones/40` (253 unique `data-notthott` values), Playwright hover on `[Applejack Still]`, `Escape` hide, and `1440x900` / `390x844` zero overflow.
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:19008 --json`: `"breaches": []`, `"ok": true` across all 13 routes.
- `impeccable detect --no-advisory`: 0 non-advisory findings on `/zones/12` and `/zones/40` at both `1440x900` and `390x844` (matching live prod baseline of 0 non-advisory findings).
