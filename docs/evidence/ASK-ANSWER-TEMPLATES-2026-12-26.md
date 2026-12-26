# Ask answer `templ` templates & visual house-conformance — 2026-12-26

Presentation-only conversion of `/ask` answer rendering to declarative `templ` components.
Base: `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391` (Wave 4 squash on `origin/main`).
JSON projection (`askengine`, `apiv1`, `openapi.json`) is untouched: candidate `/api/v1/ask` responses are equal to read-only live `:8123` responses.

## Architecture

- New `head/internal/surfaces/ask/answer_templates.templ` (generated `answer_templates_templ.go`) holds all typed answer components: `AnswerStatusBadge`, `AnswerHeading` (single `<h2>`), `HumanFactRows` (`<dl>` with `data-field` property attributes and human labels, zero `<th>`), `ProvenanceDisclosure` (collapsed `<details>` with `Where this came from` summary containing raw status/intent/reason chips, entity `#id` meta, fixed-layout wrapping `DetailFieldPairs` table, build/layers), and typed view components (`QuestRewardsView`, `QuestMoneyView`, `ZoneLevelView`, `NPCQuestsView`, `QuestPrereqView`, `ZoneNPCsView`).
- `answer_templates.templ` contains zero `@templ.Raw` calls. `@templ.Raw(vm.ViewHTML)` remains in `ask.templ` only on the legacy fallback branch, gated by `rawViewAllowed(vm)` so converted modes never render `ViewHTML` (verified by a `<script>raw-sentinel-xyz</script>` sentinel test).
- `answer_template_helpers.go` contains pure plain-text label/value/body-cleanup helpers only (no HTML tag strings). `fieldDisplayLabel` maps common keys (`power_cost` → `Power cost`, `cast_time_ms` → `Cast time`) and humanizes unknown `_` keys without underscores in labels. `cleanDisplayBody` strips `v_field_provenance`, `money = -200000 copper`, `(reason: ...)`, `Gaps:` and `Source:` provenance tails on HTML only.
- `ask.go` additively extends `AskViewModel` (`DetailFieldPairs`), extends `bespokeViewMode` with `quest_prereq` and `zone_npcs`, and populates `FieldPairs` / `DetailFieldPairs` via `partitionFieldPairs` (internal mode/flag keys and raw JSON values move into `<details>`). `handleAsk` status/JSON logic and `askengine` calls are unchanged.
- `ask_view_html.go` delegates the four Wave 1 bespoke HTML renderers (plus `renderQuestPrereqViewHTML` and `renderZoneNPCsViewHTML`) to `renderComponentHTML(ctx, cmp)` wrappers around the typed templ components, preserving all pinned substrings. It also applies narrow area/locate appearance adjustments and table-cell padding/fixed layout on the legacy entrance table and clean stacked lists on rare/locate.

## Mode coverage and raw bypass closure

Converted modes (rendered via typed templ blocks or clean `HumanFactRows` with `vm.ViewHTML = ""` and `rawViewAllowed == false`):

- View `Mode`: `quest_rewards`, `quest_money`, `zone_level`, `npc_quests`, `quest_prereq`, `zone_npcs`.
- `Kind == "dungeon_level"` with empty `Mode` (`dungeon.level` intent, e.g. Uldaman / Deadmines): `renderAskView` returns `""` and clean human `FieldPairs` render via `HumanFactRows` (`group_finder_activities` JSON moves to `<details>`), eliminating both the snake_case `<table>` header collision and duplicate `FieldPairs` dump.
- Field-only intents `spell.attr` and `item.class_mask` (`View == nil`): no `ViewHTML` is produced, clean scalar `FieldPairs` render via `HumanFactRows`, and `rawViewAllowed` blocks `ViewHTML` for their intent values (and for `quest.prereq` / `zone.npcs` / `dungeon.level`).

Legacy `ViewHTML` fallback is retained only for unconverted legacy views (map area/locate SVG builders, `chain`, `rare`, `route`, `item_sources`, `reputation`, `dungeon_bosses`, `dungeon_entrance`, etc.).

## Visual fixes verified on preview (`127.0.0.1:18398`, read-only PG)

- Removed top `answered` / `intent` / `reason` mono badge row, the duplicate non-heading `[Entity] (kind #id)` row above the headline, and the bottom build/layers footer from the primary reading path (all moved into the collapsed `Where this came from` disclosure). `AnswerStatusBadge` renders human labels (`Partial answer`, `Multiple matches`, etc.) only for non-`answered` statuses.
- `quest_money`: eglink cost rows carry `money_text` on `row_type: "quest"` rows rather than a separate `money` row. `questMoneyParts` deduplicates `money_text` from both row shapes into one `data-reward-money` line and derives `money_kind="cost"`, so `An Earnest Proposition` renders `data-reward-money data-money-kind="cost">Turn-in cost: 20 gold (200,000 copper)</div>` once in the view and never renders `No turn-in cost...` alongside a cost. Long matching-variant lists render first 8 and place remaining rows inside an inner `<details>` (`Show all N matching quests`) so all 34 links remain in HTML.
- `npc_quests`: keeps one-row-per-quest `[Title]` + right tabular `Level N` pattern with `text-xs` (no `text-[11px]`). Duplicate visible `Turn-in quests` list moves into a `<details>` below (links preserved in HTML). `Showing X of Y` captions render only when truncated.
- Candidates: compact flex rows (20px icon tile rendered only with positive `icon_id`, bracketed link with quality/spell color, `#id` in `text-xs`, muted rank/subtext, right-aligned tabular `PowerCost` / level stat) in `grid sm:grid-cols-2` with Show-all `<details>` preserved.
- Area: removed per-row `Source` column (`world:questie · build` towers) and multi-column `<table>` headers in favor of clean flex rows (title link + optional `from [Giver]` link left, `Level N` right) plus one muted `Sources:` caption. Area `ViewPayload` has no map layer/`UIMapID` (`areaZoneToView` sets no `UIMapID`), so there is no area map figure to order above the list. All 35 distinct quest `/quests/<id>` links are kept (variants share titles but have distinct IDs; `area_dedup_skipped_for_test_pin: false`).
- Locate (`map` view): map `<figure>` wrapped in a bordered rounded dark inset frame (SVG/img overlay coordinates unchanged), `Legend: pin = spawn (Spawn — approximate) · Marked target: [Name]` line above map, SVG `drop-shadow` halo filter (adds zero `<circle>` elements and keeps `<a class="locate-pin zone-pin" href="...">` byte-identical), and stacked `<ul>` coordinate/precision rows replacing the cramped 6-column pin table.

## Test pins preserved (zero edits to pre-existing `*_test.go`)

- `data-reward-money data-money-kind="cost">Turn-in cost: 20 gold (200,000 copper)</div>` exact substring.
- `<p class="text-xs font-mono text-base-content/60">` exact opening tag on all four bespoke view wrappers, with zero `<p class="text-[11px]`.
- `renderQuestRewardsViewHTML` output keeps `[Beastmaster&#39;s Bindings]` item tooltip link, `You receive`, `Choose one`, `× 3` count suffix and no fabricated `× 1`, `<a href="/factions/72">[Stormwind]</a>` without `data-notthott`, and no `<h3`.
- `renderNPCQuestsViewHTML` keeps `<a href="/quests/54" data-notthott="quest:54">[Charger&#39;s Training]</a>` and `Level 4`.
- `<a class="locate-pin zone-pin" href="/npcs/1213">` exact on locate SVG and exactly one `<circle>` in `renderMapView` output; `viewBox` pixel match unchanged.
- Wave 4 `[data-view-mode="quest_prereq"]` and `[data-view-mode="zone_npcs"] ul li a[href^="/npcs/"]` link counts/attributes and `strings.Contains` checks (`partial`, `prereq_not_recorded`, `>zone.npcs</span>`, `npc.rare`, `breadcrumb`) pass unmodified via disclosure chips and typed blocks.
- `TestAskFactHTMLAndJSONParityForQuestNPCObject` (`apiv1`) passes via `data-field` attributes on `HumanFactRows` rows (house property mapping convention).

## Measured gates

1. `go tool templ generate -f internal/surfaces/ask/ask.templ` and `-f .../answer_templates.templ` from `head/` (templ v0.3.1118 treats `-path` as a directory and `-f` as single file): re-run produces no content changes; only `ask_templ.go` and `answer_templates_templ.go` are generated/touched. `gofmt -l` empty on changed non-generated `.go`. `go build ./...` exit 0, `go vet ./internal/surfaces/ask/...` exit 0, `go test -count=1 ./...` exit 0 (`GO_TEST_ALL_EXIT=0`). New template tests `-run 'AnswerTemplate|AskTemplate|HumanFact|ProvenanceDisclosure'`: 6/6 top-level PASS.
2. Hermetic DOM tests assert outside `<details>`: no raw status/intent/reason badges, no `<th>` with `_`, no `["` / `[{` / `v_field_provenance` text, no `raw-sentinel-xyz` from `ViewHTML`, and `answer_templates.templ` / `answer_template_helpers.go` source checks pass. Cost contract test passes on both money-row and quest-row `money_text` shapes.
3. `bash scripts/verify_ask_templates.sh` self-start on port `18398`: exit `0`, `SUMMARY pass_count=18 fail_count=0 openapi_valid=20/20`, port `18398` verified released. Pre-fix read-only GET-only run against `EXTERNAL_BASE=http://127.0.0.1:8123` exited `1` (`pass_count=1 fail_count=14`), proving the gate bites on pre-change HTML.
   - JSON parity: `20/20` exact parsed-object equality with live `:8123` on the 20 shared pre-Wave-4 queries (script also handles `view.provenance` ordering-only normalization; live repeated GETs occasionally reorder that layer-name list). This run measured `exact_raw=20/20`.
   - OpenAPI `AskResult` `jsonschema` validation: `20/20` valid.
4. 28 after-screenshots (14 cases × widths 1440×1050 and 390×1500) saved to `/home/ian/notthott-artifacts/ask-templates-after/<label>-<width>.png` (all 28 exist, >15000 bytes, range ~99–126 KB). Playwright DOM checks on all 14 URLs at 390×844 and 1440×900 (28 runs) plus hover tooltip tests at both viewports (2 runs): `30/30 ok` — `scrollWidth <= innerWidth`, all visible `<table>` rects inside card with `scrollWidth <= clientWidth`, zero `<p class="text-[11px]">`, zero `<span class="text-[11px]">` inside card outside `<details>`, tooltip visible inside viewport and hidden by Escape.
5. Official density CLI `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:18398 --budget toolkit/density-budget.json --json`: exit `0`, `breaches: []`, all 13 rows `status: ok` (both `/ask` reading budgets below their max).
6. Impeccable `detect` (`TMPDIR=/tmp/imp-tmp`) on the 4 required URLs at `1440x900` and `390x844` (8 runs): `0` non-advisory findings and `0` `tiny-text` on all 8; only advisory `straggler` (advisory=true) on 390px. Additional spot checks on area, locate, npc quests and prereq pages at 390×844 likewise showed `0` non-advisory findings (only advisory `straggler`).
7. `doc-lint` unittest suite: 9 tests OK; `doc-lint-manifest.json` 0 diff.
