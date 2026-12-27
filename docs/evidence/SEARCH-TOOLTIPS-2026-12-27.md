# Search Result Links: House Hover Tooltips (`data-notthott` + `/embed/tooltips.js`)

Date: 2026-12-27
Base: `12abf3507794bb69170275761bc91679a840681e763cb2391c0f14630363af4a`
Branch: `feat/search-tooltips`

## Summary

Added house hover tooltips (`data-notthott="<kind>:<id>"` and `<script src="/embed/tooltips.js" defer></script>`) to `/search` result record links:

1. **Supported kinds only (`item`, `spell`, `quest`, `npc`, `object`):** Verified from live `GET /embed/tooltips.js` (`KINDS = { item: 'items', spell: 'spells', quest: 'quests', npc: 'npcs', object: 'objects' }`). `searchRecordLink` in `head/internal/surfaces/search/search.templ` attaches `data-notthott="<kind>:<id>"` only when `tooltipSpecFromHref(href)` matches `/items/<id>`, `/spells/<id>`, `/quests/<id>`, `/npcs/<id>`, or `/objects/<id>`. Unsupported kinds (`faction`, `zone`, `dungeon`, `vendor`, etc.) render via `render.RecordLink` with no `data-notthott` attribute.
2. **Single outer-page script tag, HTMX-safe:** `<script src="/embed/tooltips.js" defer></script>` is emitted once inside `SearchPage` and never inside the `SearchResults` HTMX partial. `/embed/tooltips.js` uses `document`-level event delegation (`delegated: true` for `mouseover`, `mouseout`, `focusin`, `focusout`, `click`, `keydown`), so HTMX swaps into `#search-results` work without re-binding or duplicating `<script>` tags.
3. **No double tooltips:** Pre-existing search links had no `title=` attributes (`grep title= head/internal/surfaces/search/` returned 0 matches).
4. **Tooltip DOM & Escape behavior:** `/embed/tooltips.js` renders `#notthott-tip` (`div.notthott-tip[role="tooltip"]`) and hides it on `Escape` (`hide()` sets `tip.hidden = true`).

## Verification

- **Hermetic unit tests (`head/internal/surfaces/search/search_tooltip_test.go`):**
  - `TestTooltipSpecFromHref`: all 14 cases pass.
  - `TestSearchTooltipsFullPageAndHTMXPartial`: verifies all 5 supported kinds receive matching `data-notthott`, unsupported kinds (`/factions/72`, `/zones/1519`, `/dungeons/34`) do not, full page has exactly 1 `<script src="/embed/tooltips.js" defer></script>`, and both `HX-Request: true` and direct `SearchResults` partial renders contain 0 `<script>` tags.
- **Pre-fix sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123`):**
  - `bash scripts/verify_search_tooltips.sh` exited `1` with `pass_count=5 fail_count=8` (0 `data-notthott` links and 0 tooltip script tags on prod).
- **Post-fix live preview runs (`PORT=19001` and `PORT=19022`):**
  - Both exited `0` with `pass_count=13 fail_count=0`, `/search?q=frostbolt` (50/50 covered) and `/search?q=Stormwind` (43/43 covered), 5/5 SQL `public.v_field_provenance` cross-checks passed, Playwright hover on `#notthott-tip` visible with non-empty text and hidden on `Escape`, 0 pageerrors, 0 horizontal overflow at `1440x900` and `390x844`, and preview ports released cleanly.
- **Density budget & Impeccable:**
  - `toolkit/scripts/density_budget.py`: `breaches: []`, `ok: true` across all 13 rows.
  - `impeccable detect` on `/search?q=frostbolt` and `/search?q=Stormwind` at `1440x900` and `390x844`: 0 new non-advisory findings vs live prod (`1` pre-existing `line-length` warning at `1440x900` on `p.text-sm.text-base-content/75`, `0` non-advisory at `390x844`).
