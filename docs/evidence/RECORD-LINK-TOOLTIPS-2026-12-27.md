# Record Detail Entity Links Hover Tooltips (`data-notthott` + `/embed/tooltips.js`)

Date: 2026-12-27
Base commit: `59eb49621f9b2e4d7c48ce6f59f23a4c2e0771c79688f38691f8bfc63e256069`
Branch: `feat/record-link-tooltips`

## Summary

Added house hover tooltips (`data-notthott="<kind>:<id>"` and a single deferred `<script src="/embed/tooltips.js" defer></script>`) to record detail pages (`DetailPage`) inside `head/internal/surfaces/records/`:

- Verified `/embed/tooltips.js` `KINDS` supports all 5 record kinds: `item`, `spell`, `quest`, `npc`, `object` (`#notthott-tip` / `.notthott-tip[role="tooltip"]`).
- Added pure helper `dataNotthottForHref(href string) string` and `recordDisplayName(name string) string` in `head/internal/surfaces/records/records.go`.
- Added `detailRecordLink` and `<script src="/embed/tooltips.js" defer></script>` in `DetailPage` (`head/internal/surfaces/records/records.templ`), plus `data-notthott` on `ChainQuestChecklistSection` quest links (`records.templ`) and sibling detail section templates (`record_sections.templ`, `quest_chain_steps.templ`, `w7_rewards_npc_quests.templ`) and their regenerated `*_templ.go` files.
- Preserved `[Name]` brackets, link classes, `href`s, browse templates (`BrowsePage` has 0 `/embed/tooltips.js` scripts), and provenance `<details>` drawers.

## Verification

- `go test -count=1 ./...` — exit 0 (all packages pass; 0 pre-existing `*_test.go` modified).
- `go test -v -run 'TestRecordDetail.*Tooltips' ./internal/surfaces/records/...` — 2/2 PASS.
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_record_link_tooltips.sh` (pre-fix prod) — exit 1, `pass_count=10 fail_count=13`.
- `PORT=19009 bash scripts/verify_record_link_tooltips.sh` — exit 0, `pass_count=25 fail_count=0` (`/npcs/197` covered=18, `/quests/5` covered=15, `/objects/31` covered=3, `/spells/116` covered=6, Playwright hover + Escape verified at 1440x900 and 390x844).
- `PORT=19062 bash scripts/verify_record_link_tooltips.sh` — exit 0, `pass_count=25 fail_count=0`.
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:19010 --json` — `ok: true`, `breaches: []` (all 13 rows ok).
- `impeccable detect` on `/npcs/197` and `/quests/5` — `[]` (0 non-advisory findings).
