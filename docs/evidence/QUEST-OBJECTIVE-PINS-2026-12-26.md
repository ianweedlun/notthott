# Quest Map Kill-Objective Spawn Pins — Page & API Parity (2026-12-26)

Card: `t_662dd9d8` (Kanban board `notthott`, implementer `bender`).
Base: `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391` (`origin/main` at worktree cut).
Branch: `feat/quest-objective-pins` in worktree `/tmp/wt-quest-obj-pins` (one local commit, never pushed).

## Community-feedback rationale (measured receipts)

Topic: Blizzard WoW forum thread `2195404` — "What's going on over at wowhead?" (2025-11-05):
`https://us.forums.blizzard.com/en/wow/t/whats-going-on-over-at-wowhead/2195404`

Source read locally from `/home/ian/notthott-artifacts/research-raw/bliz-2195404.json` (robots-compliant public Discourse `.json`, 20 posts in `post_stream.posts`; like counts read from `actions_summary` entry `id == 2`):

- `post_number == 5` — **31 likes** (`actions_summary: [{"id": 2, "count": 31}]`, post `id` `28122846`, `post_url` `/t/whats-going-on-over-at-wowhead/2195404/5`):
  - Exact permalink: `https://us.forums.blizzard.com/en/wow/t/whats-going-on-over-at-wowhead/2195404/5`
  - Text: *"Personally I mainly use WoWhead to reference specific quests. Quest comments are great for pointing out cave entrances or clearly up oddly worded quests."*
- `post_number == 7` — **28 likes** (`actions_summary: [{"id": 2, "count": 28}]`, post `id` `28122907`, `post_url` `/t/whats-going-on-over-at-wowhead/2195404/7`):
  - Exact permalink: `https://us.forums.blizzard.com/en/wow/t/whats-going-on-over-at-wowhead/2195404/7`
  - Text: *"Wowhead is useful for looking up quests, especially older ones, and seeing all the comments and notes people have posted explaining things..."*

The top-liked praise for quest reference is location notes (cave entrances, where targets are). Before this change, quest maps plotted only `G` (pickup) and `T` (turn-in) NPC pins. On `/quests/12` ("The People's Militia") the held `typed_objectives` are `kill` targets `504` (`Defias Trapper`, count 15) and `95` (`Defias Smuggler`, count 15) with verified `world:questie` `npc_spawn` points on area `40` (`Westfall`, `uimap_id` `1436`), yet neither target was plotted. Plotting verified `world:questie` kill-target spawn pins supplies that "where to go" signal from pinned, layered coordinates instead of unversioned folklore.

## What changed (strict allowlist)

1. `head/internal/surfaces/records/record_maps.go` — **only** `buildQuestLocations` body:
   - Decodes `byProp["typed_objectives"]` via existing `decodeJSONArray` (same decode path as `questNPCRefs`), retaining only `kind == "kill"` with non-nil `target > 0` (never decoding `count`, which may be `null`); deduplicates `objectiveIDs` preserving first appearance order.
   - Early return now `len(givers) == 0 && len(finishers) == 0 && len(objectiveIDs) == 0`, so quests with no giver/finisher IDs but with plottable kill targets get a `Quest locations` map.
   - `ids` passed to `QueryStatementsByKinds` is deduplicated `givers` + `finishers` + `objectiveIDs` (in that order).
   - Existing `addRole(givers, true)` and `addRole(finishers, false)` are unchanged; a separate loop adds pure objective NPCs into each area bucket at `pts[0]` (first verified point of that NPC in that area) without setting `e.g` or `e.t`. At most one pin per `(npcID, areaID)`; shared giver/finisher + objective NPCs keep their G/T role.
   - G/T color and suffix branch is byte-identical (`#c792ea` / `(G, T)`, `#5eb98a` / `(T)`, `#e8c15a` / `(G)`). Pure objectives (`!e.g && !e.t`) get `color = "#8fb3e8"` (DESIGN spell-blue token) and `roleSuffix = " (O)"`, using the exact same `Label` format string and `PinLinks` construction (`Suffix: " (O)"`, `Href: "/npcs/<id>"`, name via `lookupEntityName`).
   - `m.Legend` stays `"G pickup · T turn-in"`, appending `" · O kill objective"` only when the map contains at least one pure objective pin (`hasObjectivePin`). Non-objective maps keep the exact legacy legend string. `m.Note` remains `pinCountPhrase(len(m.Pins))` + `" · world:questie"`.
   - `Unplotted` is intentionally left scoped to givers/finishers only in this slice (minimizes change surface; pure objectives with zero verified points are simply not plotted, and objectives with points are never listed as unplotted).
2. `head/internal/surfaces/apiv1/section_fields.go` — **only** `attachSectionQuestMapPins` and its comments:
   - Mirrors `objectiveIDs` decode from `rows` where `r.Property == "typed_objectives"` (`sectionDecodeArray`), `kind == "kill"` and `target > 0`, first-appearance dedup.
   - Early return includes `len(objectiveIDs) == 0` while still assigning `fields["map_pins"] = pinsOut` (non-nil empty slice, serialized as `[]`, never `null`). Existing `sq == nil` behavior is preserved verbatim (returns without setting `map_pins` for non-empty candidates).
   - `ids` deduplicates givers + finishers + objectives for `SectionStatements`; `addRole(givers)`, `addRole(finishers)`, `addRole(objectiveIDs)` populate `byNPC`/`order` per area with `pts[0]` from `sectionVerifiedPoints` (unchanged filter: `world:questie` layer, `0..100` zone %, `Map > 0`).
   - Role precedence: `role := "objective"`, then `"finisher"` if `finishSet[nid]`, then `"giver"` if `giverSet[nid]` — identical to prior API G/T precedence (`"giver"` when giver, `"finisher"` when finisher-only) with `"objective"` only for pure kill targets. Mirror comment updated to mention kill-objective targets.
3. `head/internal/surfaces/apiv1/openapi.json` — targeted 2-line JSON replacement inside `map_pins` only:
   - `description` updated to `"Quest giver, finisher and kill-objective map pins from verified world:questie npc_spawn zone-% points (one per NPC per zone, matching the plotted HTML map pins; giver/finisher role takes precedence for shared NPCs)."`
   - `items.properties.role.enum` now `["giver", "finisher", "objective"]`.
   - Recursive `json.loads` diff vs base confirmed ONLY two leaf paths change, both under `components.schemas.RecordBase.properties.fields.properties.map_pins` (`description` and `items.properties.role.enum`). `paths` is byte-equal (30 paths). `toolkit/` OpenAPI specs untouched.
4. New unit tests (zero pre-existing `*_test.go` edits, zero `.templ` / `_templ.go` edits):
   - `head/internal/surfaces/records/quest_objective_pins_test.go` (2 tests).
   - `head/internal/surfaces/apiv1/quest_objective_map_pins_test.go` (2 tests, calling `validateSchema` against embedded `openapi.json`).

## How existing `RecordMapFigure` renders pins, links and legend (no template edit needed)

Verified in `head/internal/surfaces/records/record_sections.templ` (lines 9–68) and generated `record_sections_templ.go`:

- `QuestLocationsSection` (`record_sections.templ:129`) renders `<section data-section="quest-locations" aria-label="Quest locations">` with `<h2 ...>Quest locations</h2>` and loops `q.Maps` into `@RecordMapFigure(m)`, then renders `q.Unplotted` under `No verified world:questie point for:`.
- `RecordMapFigure` emits `<figure class="record-map space-y-2">`, a map container `<div class="rounded-box overflow-hidden border border-neutral bg-[#181c20]">` holding an `<svg>` (map art `<img>` + `viewBox` when `m.HasArt`, otherwise schematic `viewBox="0 0 100 100"` grid).
- `recordMapPins` loops `m.Pins`: for pins with `Href` (all quest map pins, including objectives) it renders `<a href={p.Href} aria-label={p.Label}><circle data-pin="1" cx=... cy=... r=... fill={p.Color} fill-opacity="0.9" .../></a>`. Objective pins therefore render `<a href="/npcs/<id>" aria-label="(O) Name (x, y)">` with `<circle ... fill="#8fb3e8">`.
- `<figcaption>` renders the zone `render.RecordLink`, `m.Note`, build tag, `m.Legend` inside `<div class="text-base-content/65">{ m.Legend }</div>` (on the dark card background), and `m.PinLinks` as `<span>` items wrapping `@render.RecordLink(pl.Href, pl.Name, pl.Quality)` plus `<span class="text-xs text-base-content/70">{ pl.Suffix }</span>` (`(O)`).
- `render.RecordLink` (`internal/render/components_templ.go`) renders `<a class="link link-hover font-medium..." href="...">[Name]</a>` (house bracket link; no `data-notthott` attribute). O links and G/T links go through the exact same `RecordLink` call and receive identical attributes and bracket formatting (no `[[` double brackets; `data-notthott` is absent on both G/T and O links equally). `PinLinks` are `<div class="flex flex-wrap ...">` chips, not `<tr>` rows — there are no `<tr>` pin rows for quest maps.

## Verification evidence (measured on base 048b42ba + this change)

Environment: served DB `oracle_v2_b1_prod_02a730c3` accessed read-only only (`PGOPTIONS='-c default_transaction_read_only=on'` and DSN `options='-c default_transaction_read_only=on'`). Preview ports strictly `18401` (within `18401`–`18403`); all preview servers killed and temp binaries removed; `ss -tln` confirmed `18401`–`18403` free afterwards. Production `:8123` received HTTP `GET` requests only (never restarted, never written).

1. Go build, vet, unit tests:
   - `gofmt -l` clean on all touched `.go` files.
   - `cd head && go build ./...` exit 0; `go vet ./internal/surfaces/records/... ./internal/surfaces/apiv1/...` exit 0.
   - `go test -count=1 ./...` exit 0 across all packages — pre-existing `record_maps_test.go` (`TestQuestLocations*`), `section_fields_test.go` (`TestSectionParityQuestMapPins` = 2 G/T pins on fixture quest 5) all pass unmodified.
   - New tests `-v -run 'ObjectivePin|QuestObjective|ObjectiveMapPin'`: 4 top-level tests PASS (`TestQuestObjectivePinVMStylingRolesAndKinds`, `TestQuestObjectivePinOnlyObjectivesAndLegacyLegend`, `TestQuestObjectiveMapPinsRolesAndSchema`, `TestQuestObjectiveMapPinsObjectiveOnlyAndNilQuerier`).
   - Live PG read-only `go test -count=1 ./internal/surfaces/records/...` with `NOTTHOTT_DSN` exit 0.
2. Shipped `scripts/verify_quest_objective_pins.sh` (mode `100755`, inline Python heredoc with `PYTHONDONTWRITEBYTECODE=1`, SQL via `psql` read-only, trap cleanup + port-free bind check):
   - Candidate preview on `127.0.0.1:18401`: exit **0**, `SUMMARY pass_count=33 fail_count=0`, port `18401` released afterwards. Checks include:
     - `/api/v1/quests/12` objective pins for NPC `504` `(30.93, 33.09)` and NPC `95` `(40.8, 40.87)` both in SQL `world:questie` area `40` point sets with `uimap_id == 1436` (zone 40 `uimap_id` from SQL), plus Gryan Stoutmantle (`npc_id` `234`) `giver` pin `(56.33, 47.52)` preserved.
     - 21 SQL-selected kill-objective quests (deterministic `entity_id::bigint` order 15 base + 3 G/T-overlap quests `590, 1324, 1447` + 3 no-giver/finisher quests `242, 462, 5101` with spawns): every API `map_pins` entry's role is `giver`/`finisher`/`objective`, every `objective` pin belongs to that quest's pure kill-target set (never item/object targets), every `(x_pct, y_pct)` matches a SQL `world:questie` point on an area with matching `uimap_id`, and G/T pins with spawns are all still present with correct roles.
     - HTML cross-check on 5 quests: objective NPC `/npcs/<id>` links and `(O)` links present in `section[data-section="quest-locations"]` and `#8fb3e8` markers rendered. `/quests/12` raw HTML `#8fb3e8` count `3` (exact string occurrence count on the page; includes 2 objective circles + 1 pre-existing style/theme occurrence — 2 objective circles `fill="#8fb3e8"` confirmed via unit test and parser). `no_giver_finisher` quests `242`, `462` render the map section with objective pins. `/quests/93` item target `2251` never plotted as `objective`.
     - Served `/api/v1/openapi.json` equals candidate worktree file JSON; `paths` byte-equal to base (30 paths, 0 changed); `role` enum `['giver', 'finisher', 'objective']`; `jsonschema` `QuestRecord` validation `20/20` valid (`openapi_valid=20/20`).
   - Pre-fix production probe (`PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_quest_objective_pins.sh`, GET-only): exit **1**, `SUMMARY pass_count=26 fail_count=7` (`pre_fix_live_fail_count = 7`). Failing checks pre-fix: `quest12_objective_pins_504_95_sql_match`, `quest12_html_blue_pins_links_legend`, `no_giver_finisher_quest_plotted_242`, `no_giver_finisher_quest_plotted_462`, `html_objective_pin_links_crosscheck`, `served_openapi_equals_candidate_worktree`, `openapi_role_enum_includes_objective`.
3. Density & Impeccable against preview `http://127.0.0.1:18401`:
   - Official `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:18401 --budget /tmp/wt-quest-obj-pins/toolkit/density-budget.json --json` exit **0**: 13/13 rows `status == "ok"`, `breaches: []`, `ok: true` (`density_breaches: 0`).
   - Method M reading words via `density_budget.measure_html` (before on live `:8123` vs after on preview `18401`):
     - `/quests/12`: `427` -> `437` (both `< 800`; +10 words from `(O)` pin links and legend).
     - `/quests/5`: `348` -> `348` (`< 800`, unchanged).
   - Impeccable `/home/ian/.impeccable/bin/0.1.56/impeccable detect --json` with `TMPDIR=/tmp/imp-tmp` on preview `/quests/12`:
     - `1440x900`: `0` findings total, `0` non-advisory (exit 0).
     - `390x844`: `1` finding, severity `advisory` (`straggler` — pre-existing footer/last-line wrap advisory), `0` non-advisory (exit 0).
4. Repo hygiene and invariants:
   - Served DB `statements` count after tests: **863,001** (unchanged).
   - `git diff --check 048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391..HEAD` exit 0; changed paths strictly inside allowlist; zero pre-existing `*_test.go` diffs; zero `.py` files added or edited; zero `toolkit/` or `openapi.yaml` diffs; `references/doc-lint-manifest.json` / `doc-lint-manifest.json` untouched.
   - `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v` exit 0 (`Ran 9 tests ... OK`).
   - `bash /home/ian/notthott-serve/check-sha.sh 048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391` -> `verdict        MATCH` (exit 0; `deploy.commit` `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391`).
   - Never pushed, no PR, no merge, no deploy.
