# Dungeon Boss Links House Hover Tooltips (2026-12-27)

## Summary

Added house embed hover/focus tooltips (`data-notthott="npc:<id>"` + `<script src="/embed/tooltips.js" defer></script>`) to matched boss NPC links on `/dungeons/{id}` detail pages. Unmatched encounters remain plain text with no `data-notthott` attribute and no NPC link, preserving the `derived_name_match` disclaimer and `<h2 id="encounters-heading">` structure.

## Changes

- `head/internal/surfaces/dungeons/dungeons.go`: Added `BossNPCID string` to `EncounterVM` and populated it (alongside `Href`) only when `e.BossNPC != nil && e.BossNPC.ID > 0`.
- `head/internal/surfaces/dungeons/dungeons.templ`: Rendered matched encounter boss links with `data-notthott={ "npc:" + e.BossNPCID }` (no native `title=` attribute) and added `<script src="/embed/tooltips.js" defer></script>` once on `DetailPage`.
- `head/internal/surfaces/dungeons/dungeons_templ.go`: Regenerated with `templ generate` (`v0.3.1118`, verified byte-identical on re-run).
- `head/internal/surfaces/dungeons/dungeon_boss_tooltip_test.go`: Added hermetic unit tests `TestDungeonBossLinksTooltipAttrsAndScript` and `TestDungeonEmptyEncountersStillLoadsTooltipScriptOnce`.
- `scripts/verify_dungeon_boss_tooltips.sh`: Added live/preview verification script checking `/embed/tooltips.js`, 4 dungeons (`36`, `129`, `109`, `209`) against API + SQL `v_field_provenance`, Playwright hover/focus/Escape on `#notthott-tip.notthott-tip[role='tooltip']`, and `390x844` mobile overflow.

## Verification

- `cd head && go test -count=1 ./...`: exit 0 (all packages pass; `internal/surfaces/dungeons` 21 tests pass).
- Pre-fix live prod sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_dungeon_boss_tooltips.sh`): exit 1 (`SUMMARY pass_count=15 fail_count=12`).
- Preview verification (`PORT=18905` and `PORT=18942`): both exit 0 (`SUMMARY pass_count=27 fail_count=0`), including Playwright hover (`#notthott-tip.notthott-tip[role='tooltip']`), `Escape` hide, `.focus()` tooltip, and `390x844` overflow (`scrollWidth=390 innerWidth=390`).
- `density_budget.py --base http://127.0.0.1:18906 --json`: `breaches: []`, `ok: true` across all 13 routes.
- `impeccable detect --no-advisory`: 0 new non-advisory findings on `/dungeons/36` (11 vs 11 prod at `1440x900`, 0 at `390x844`) and `/dungeons/109` (12 vs 12 prod at `1440x900`, 0 at `390x844`).
