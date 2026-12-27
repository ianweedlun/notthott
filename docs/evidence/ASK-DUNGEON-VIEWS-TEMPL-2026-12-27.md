# ASK-DUNGEON-VIEWS-TEMPL-2026-12-27 — Convert Ask dungeon views to typed `templ` components

- **Date:** 2026-12-27
- **Base:** `1c090995930789d3756af7878c7471a15139f2e4403ae0a11ed389502379dec3` (deployed prod — `check-sha.sh` MATCH)
- **Branch:** `feat/ask-dungeon-views-templ`
- **Backup ref:** `backup/dungviews-candidate`

## Summary

Converted the Ask dungeon views (`dungeon_bosses`, `dungeon_entrance`, `dungeon_overview`) from legacy string-built `ViewHTML` (`@templ.Raw`) to typed `templ` components in `head/internal/surfaces/ask/dungeon_views.templ` (with pure Go view-model helpers in `head/internal/surfaces/ask/dungeon_views_helpers.go`):

- `DungeonBossesView` (`data-dung-view="dungeon_bosses"`) mirrors `renderDungeonBossesView`: `<h3>Boss encounters</h3>` section label (no skipped heading level after `AnswerHeading`'s `<h2>`), the `Client DungeonEncounter names in client order.` caption, Encounter / Match / note columns, one `<tr data-dung-view-row="1">` per `v.Rows` element in order, plain `[Name]` bracket links (`<a href="/npcs/<npc_id>">[Name]</a>` — no `data-notthott`, matching the pre-existing `plainRecLink` test pin) only for derived matches with a well-formed `/npcs/<positive int>` href, the per-row match label, `Encounter source: …` provenance line, and the gaps line.
- `DungeonEntranceView` (`data-dung-view="dungeon_entrance"`) mirrors `renderDungeonEntranceView`: `<h3>Entrance location</h3>` section label, the `/map-art/<ui_map>.png` locate map with the overlay pin circle (art branch with `viewBox` from the decoded sidecar PNG; schematic grid branch with 10 `<line>` grid elements and honest caption when art is absent), the UiMap / X / Y / X % / Y % / Zone table with one `<tr data-dung-view-row="1">` per `v.Rows` element, `Entrance source: … (cjber/tweaks-forever); level/encounter facts from client build.` provenance line, and the gaps line.
- `DungeonOverviewView` (`data-dung-view="dungeon_overview"`) mirrors `renderDungeonOverviewView`: `<h3>Dungeon summary</h3>` section label, one `<li data-dung-view-row="1">` per `v.Rows` element carrying the overview stats (name, instance type, level range, encounter count, derived/unmatched boss counts, max players, zone, entrance UiMap coords), the `Summary fields above. Provenance pins: … (cjber/tweaks-forever for entrance).` sentence, and the gaps line.
- `convertedPresentation(vm)` in `head/internal/surfaces/ask/answer_template_helpers.go` now returns `true` for the three `View.Kind`s and the `dungeon.bosses` / `dungeon.entrance` / `dungeon.overview` intents, closing the `rawViewAllowed(vm)` bypass (`rawViewAllowed` itself untouched; `dungeon_level` handling untouched).
- `AskResult` in `head/internal/surfaces/ask/ask.templ` routes the three view kinds to the new components.
- Legacy `renderDungeonBossesView` / `renderDungeonEntranceView` / `renderDungeonOverviewView` in `head/internal/surfaces/ask/ask_view_html.go` remain untouched (0 diff).
- Zero `@templ.Raw` in `dungeon_views.templ`.

## Verified live queries

All three kinds are reachable live on the deployed build:

- `dungeon_bosses`: `Who are the bosses in Deadmines?` (intent `dungeon.bosses`, kind `dungeon_bosses`, 8 rows)
- `dungeon_entrance`: `Where is the entrance to Deadmines?` (intent `dungeon.entrance`, kind `dungeon_entrance`, 1 row, UiMap 1436, 38.2 / 77.5)
- `dungeon_overview`: `dungeon Deadmines` (intent `dungeon.overview`, kind `dungeon_overview`, 1 row)

(`Deadmines overview` / `Tell me about Deadmines` are not overview triggers; `dungeonOverviewPatterns` requires the `dungeon <name>` or `tell me about [the] dungeon <name>` phrasing.)

## OpenAPI note (pre-existing schema gap)

The served OpenAPI `AskDungeonView` schema (`toolkit/openapi.yaml`, generated `head/internal/surfaces/apiv1/openapi.json`) declares `kind` enum `["dungeon_level"]` only, so `dungeon_bosses` / `dungeon_entrance` / `dungeon_overview` responses fail strict `AskResult` anyOf validation on unmodified prod `:8123` as well (same documented gap as `scripts/verify_ask_wave4.sh` for `dungeon_entrance`). Those schema files are outside this card's allowlist and were not edited. The verify script validates every response against the full `AskResult` envelope via `AskDungeonView` with only `view.kind` substituted, and reports strict validity separately:

- `OPENAPI_STRICT strict_valid=0/3 envelope_valid=3/3` (identical API `view` JSON to prod `:8123`, so identical schema behavior)

## Verification

- `gofmt -l`: clean
- `cd head && go build ./... && go vet ./internal/surfaces/ask/...`: exit 0
- `cd head && go test -count=1 ./...`: exit 0 (all pre-existing tests unmodified; 5 new tests in `dungeon_views_template_test.go` pass)
- `templ generate` (v0.3.1118) targeted to `ask.templ` + `dungeon_views.templ`: reproducible byte-identical; sibling `_templ.go` 0 diff
- `bash scripts/verify_dungeon_views_templ.sh` on `PORT=19031` and `PORT=19182`: both `SUMMARY pass_count=45 fail_count=0` (exit 0), ports released
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_dungeon_views_templ.sh` (pre-fix prod): `SUMMARY pass_count=28 fail_count=13` (exit 1)
- OpenAPI `AskResult`: `0/3` strict (pre-existing `AskDungeonView` kind enum gap, identical on prod), `3/3` envelope
- API `view` JSON parity vs `:8123`: identical for all 3 queries
- Row parity: 8/8 `dungeon_bosses` tr rows with ordered first-`<a>` hrefs; 1/1 `dungeon_entrance` tr row; 1/1 `dungeon_overview` li row
- `density_budget.py --base http://127.0.0.1:19032`: `breaches: []` across all 13 rows (`status: ok`)
- `impeccable detect` (TMPDIR=/tmp/imp-tmp): `prod_non_advisory=0`, `candidate_non_advisory=0`, `cand_line_length_findings=0` (3 queries x 2 viewports; the preview must serve `--map-art-dir` so the entrance map image is not a 404 artifact)
- Playwright 1440x900 + 390x844 on all 3 queries: 0 page errors, `scrollWidth == innerWidth`; screenshots viewed then deleted
- DB `statements`: `863,001` (read-only `PGOPTIONS='-c default_transaction_read_only=on'`)
- `toolkit.tests.test_doc_lint`: 9 tests OK (exit 0)
- `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"`: `verdict MATCH`
