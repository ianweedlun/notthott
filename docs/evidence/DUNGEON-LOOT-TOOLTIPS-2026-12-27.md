# Dungeon Detail Loot & Record-Link Hover Tooltips (2026-12-27)

## Summary

Extended house embed hover/focus tooltips (`data-notthott="<kind>:<id>"`) on `/dungeons/{id}` detail pages to all supported record links inside `<main>` outside `<details>`, adding `data-notthott="item:<id>"` on loot item links and `data-notthott="npc:<id>"` on loot boss source links. The existing single `<script src="/embed/tooltips.js" defer></script>` on `DetailPage`, `derived_name_match` disclaimer, `<h2 id="encounters-heading">` structure, and all link hrefs/texts remain unchanged.

## Changes

- `head/internal/surfaces/dungeons/dungeons.templ`: Emitted `data-notthott={ "item:" + row.ItemID }` on loot item links (guarded on `row.ItemID != ""`) and `data-notthott={ fmt.Sprintf("npc:%d", row.BossNPCID) }` on loot boss source links (guarded on `row.BossNPCID > 0`), without native `title=` attributes or duplicate `<script src="/embed/tooltips.js">` tags.
- `head/internal/surfaces/dungeons/dungeons_templ.go`: Regenerated with `templ generate` (`v0.3.1118`, verified byte-identical on re-run).
- `head/internal/surfaces/dungeons/dungeon_loot_tooltips_test.go`: Added hermetic unit tests `TestDungeonLootLinksTooltipAttrsAndScript` and `TestDungeonLootEmptyGuardNoEmptyDataNotthott`.
- `scripts/verify_dungeon_loot_tooltips.sh`: Added live/preview verification script checking `/embed/tooltips.js`, dungeons `36`, `109`, `129` (`<main>` outside `<details>` record-link coverage, link-list equality vs live prod, zero empty/mismatched `data-notthott`), 10-pair SQL `public.v_field_provenance` cross-check, Playwright loot item & boss hover/Escape (`#notthott-tip`), and `1440x900`/`390x844` overflow.
- `docs/evidence/DUNGEON-LOOT-TOOLTIPS-2026-12-27.md`: This evidence record.

## Verification

- `cd head && go test -count=1 ./...`: exit 0 (all packages pass; `TestDungeonLootLinksTooltipAttrsAndScript` and `TestDungeonLootEmptyGuardNoEmptyDataNotthott` PASS).
- Pre-fix live prod sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_dungeon_loot_tooltips.sh`): exit 1 (`SUMMARY pass_count=13 fail_count=5`, reporting 50 missing attributes on `/dungeons/36` and 48 on `/dungeons/129`).
- Preview verification (`PORT=19013` and `PORT=19082`): both exit 0 (`SUMMARY pass_count=21 fail_count=0`), covering 57/57 supported `<main>` links on `/dungeons/36`, 0 `href_kind_mismatches`, `script_tag_count=1`, `link_list_equal_prod=true`, `item_hover_ok=true`, and `boss_hover_ok=true`.
- `density_budget.py --base http://127.0.0.1:19013 --json`: exit 0 (`breaches: []` across all 13 rows).
- `impeccable detect`: 0 new non-advisory findings on `/dungeons/36` vs live prod (`11` vs `11` at `1440x900`, `0` vs `0` at `390x844`).
