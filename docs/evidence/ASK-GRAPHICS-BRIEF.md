# Ask-with-Graphics Brief — `locate` / `chain` / `route`

**Status:** Card A (ask view envelope) DONE — QA round 18 PASS on deployed 1788d26 (2026-12-22, docs/evidence/QA-UX-ROUND-18.md, PR #70). Card C (route) DONE — QA round 19 PASS on deployed a1e26b3 (2026-12-22, docs/evidence/QA-UX-ROUND-19.md, PR #75); 1 RED (RED-1: endpoint SVG labels font-size=44 map units → ~29px rendered at 1440, larger than the 28px h1 — one-constant fix, rides with the next ask-graphics card, Card B). Cards B (chain) DONE — QA round 28 re-attack PASS on deployed 166f23a (2026-12-23, docs/evidence/QA-UX-ROUND-28.md, report PR #100; chain shipped 70047d6/b1d68dd, PR #84) and D (locate) DONE — shipped 5451d57 (PR #92), QA-25 PASS-with-RED, REDs in the fix chain; carried REDs both closed: route 44px labels fixed 73301a7 (landed via PR #103, deployed 04d7c1c), #None trace chip fixed 0dac94f (PR #108) — QA round 31 re-attack PASS (2026-12-23, docs/evidence/QA-UX-ROUND-31.md); owner research cards t_50e2cf47 / t_573ad86e DONE (CLIENT-DISCOVERY-2.md, docs/evidence/MAP-ART-DISCOVERY.md).
**Date:** 2026-12-22
**Author:** fry (discovery scout)
**Deliverable:** this file at repo root (`docs/evidence/ASK-GRAPHICS-BRIEF.md`).
**Builds on:** `docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md` §2 (typed views) and §6 v2; `FEATURES.md` §6.3; the implemented `area` view in `toolkit/notthott/ask.py`; `toolkit/validation/run_ask_eval.py`.

**Pins / tree**

| | |
|---|---|
| Card anchor | deployed main `5c14ae9` (#42) |
| `origin/main` | `9ae753e` (#41 item-sets salvage) |
| Local clone HEAD | `0ae3dfa` (#39 dungeons salvage), an ancestor of `origin/main` |
| `ask.py` / `run_ask_eval.py` | byte-identical across `0ae3dfa` and `origin/main`; the only diff is `server.py` (+164 lines, dungeons) |
| Client export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (wowf 1.60.1.71542, enUS, hotfixes applied) |
| World layer | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (QuestieDB `5a68449a377a`, target 1.60.1.69893) |
| Map sidecar | `/home/ian/notthott-maps/` — base art in `zone/art/` for 1415, 1429, 1431, 1433, 1436, 1453, 1459, 1463; manifest build 1.60.1.71542, `display_only: true` |

This card does **not**: edit `server.py`, `openapi.yaml`, any eval CSV, or any existing doc; implement a view; start the server; run a browser or `impeccable`. It specifies what a implementing card must build and how that card will be accepted.

---

## 0. What was checked — and what this brief rests on

### 0.1 Eval suite (verified by reading the files)

- `ask-eval-02.csv` 93 rows, `ask-eval-03.csv` 9, `ask-eval-04.csv` 14 → **116 rows**, matching the card's "116".
- `ask-eval-05.csv` **31 rows**: 9 `area` rows plus 22 regression rows (`quest.fact` 10, `npc.fact` 4, `object.fact` 3, `item.fact` 2, `spell.fact` 1, `compare.items` 1, `unknown` 1) — the file the MAPS brief named for new rows, not an area-only file.
- All four are ASCII, no BOM, and **CRLF**: 94/10/15/32 CRLF line endings, 0 bare LF.
- `run_ask_eval.py` has **27 `FIELDNAMES`** and projects every row onto that list:
  `row = {name: (row.get(name) or "") for name in FIELDNAMES}`. A column not added to `FIELDNAMES` is **silently dropped** — the single most important harness gotcha for this card.
- `check_area` and `check_suggestions` are header-gated; an empty expectation means "none/null". New view checks must follow the same pattern so 02–04 keep their exact original checks.

### 0.2 Current engine behavior (read-only probes, client + world exports)

All six queries below return **no `view`**. Several return the wrong intent or the wrong entity. Ask engine v3 has an `area` intent and no `map_locate`/`route_flight`/`chain` intent; `_dispatch` order is rank → compare → world cues (`quest`/`npc`/`object`) → area → spell → item → item fallback, so a new view intent must be inserted before the world-cue and item branches.

| Query | Today: status / intent / reason | Today: entity | Today: view |
|---|---|---|---|
| `where is Jitters` | `not_found` / `item.fact` / `item_not_found` | — | none |
| `what do I kill for quest 9` | `answered` / `quest.fact` | quest 9 + objective text | none |
| `what chain leads to The Legend of Stalvan` | `answered` / `item.fact` | **item 934 “Stalvan's Reaper”** | none |
| `how do I get from Stormwind to Ironforge` | `not_found` / `item.fact` / `item_not_found` | — | none |
| `what's the giver of quest 5` | `answered` / `quest.fact` | quest 5 | none |
| `where is the flight master in Redridge` | `not_found` / `item.fact` / `item_not_found` | — | none |

This is the “before” state. The three new intents must preempt `quest.fact` and the item fallback, and the Stalvan question must not resolve to item 934.

### 0.3 Data anchors used to write the eval rows (re-verified this session)

| Fact | Measured value | Source |
|---|---|---|
| NPC 288 Jitters | zone 10; spawns `{"10": [[18.38, 56.37]]}` → Duskwood / UiMap 1431 | world `npcs` |
| NPC 272 Chef Grual | zone 10; `(73.75, 43.48)` | world `npcs` |
| NPC 233 Farmer Saldean | zone 40; `(56.04, 31.23)` → Westfall / 1436 | world `npcs` |
| NPC 114 Harvest Watcher | zone 40; **35 points** under key `"40"` | world `npcs` |
| NPC 823 Deputy Willem | zone 12; `(48.17, 42.94)` (quest 6 is in zone 9) | world `npcs` |
| NPC 265 Madame Eva / 267 Clerk Daltry | zone 10; `(75.79, 45.32)` / `(72.54, 46.87)` | world `npcs` |
| NPC 182 | **no row** in world `npcs` | world `npcs` |
| Quest 5 | level 20, zone 10, giver `[288]`, finisher `[272]`, `objectives` NULL; next → 93; breadcrumb → 163 (163: `breadcrumb_for` 5 and `next_in_chain` 5) | world `quests` / `quest_relations` |
| Quest 6 | “Bounty on Garrick Padfoot”, zone 9, giver/finisher 823, `objectives` `[null, null, [[182]]]` | world `quests` |
| Quest 9 | level 15, zone 40, giver/finisher 233, `objectives` `[[[114]]]`; **no relations** | world `quests` / `quest_relations` |
| Quest 66 | Stalvan, level 28, zone 10, giver 265 / finisher 267; next → 67; **no incoming prereq** | world `quests` / `quest_relations` |
| Stalvan walk | 13 IDs `[66,67,68,69,70,72,74,75,78,79,80,97,98]`, linear | `quest_relations` |
| Relations | 6,451 rows; 4,369 unique ordered pairs; **3,288 have an inverse** | `quest_relations` |
| Taxi | 101 nodes, 328 paths, 10,965 path nodes; path 13 = 2→6, 62 nodes, cost 50; path 12 = 6→2, 68 nodes, cost 50; Stormwind reaches **18/101**; Orgrimmar (23) unreachable; `Delay != 0` on 29/10,965; two-leg 2→4 (path 6) → 4→12 (path 250) | client `TaxiNodes/TaxiPath/TaxiPathNode` |
| UiMap/assignment | 10→1431, 40→1436, 44→1433; 1415 Eastern Kingdoms | client `UiMap/UiMapAssignment` |
| Taxi node 5 Lakeshire, Redridge | `(25.34, 58.99)` in Redridge bounds (re-projected with `world_to_uimap_pct`) | client `TaxiNodes` + `UiMapAssignment` |
| Quest 26 | zone **−263** (QuestSort id), “A Lesson to Learn” | world `quests` |
| Duskwood taxi | node 12 Darkshire is inside zone 10 (so “flight master in Duskwood” is *not* a zero layer) | client `TaxiNodes` + `UiMapAssignment` |

**Doc drift to reconcile in the implementing cards, not silently:**

1. MAPS §2.1 says `view.type`; the implemented area view uses `view.kind`. FEATURES §6.3 says `view: "area"`; the code is `kind: "area"`. New views should use `kind` and the doc wording should be corrected in a later doc card.
2. MAPS §2.1 proposes a 20-row list cap; the code uses `_MAX_AREA_ROWS = 50` and `MAX_PINS_SHOWN = 120`. This brief follows the code (50/120) unless the owner rules otherwise.

### 0.4 Limits of this evidence

- Docs-only card: no server start, no browser, no `impeccable` run, no implementation. The engine probes above are read-only Python calls against the private exports.
- The 20 rows below are proposals built on measured anchors. Exact candidate IDs for ambiguous rows must be regenerated by the implementer from the same exports; the brief marks which rows need that regeneration.
- No claim about behavior at the deployed `5c14ae9` itself; the code read is `0ae3dfa`/`origin/main`, where `ask.py` is identical.

---

## 1. The typed payload envelope (field-level shape only)

### 1.1 Rules

1. The only new top-level key is `view`. It is already plumbed: `_ask_view` passes `result.get("view")` through and `/api/v1/ask` returns it verbatim. No new top-level fields (`view_url`, `artifacts`, `map_url`, …). The view nests inside the existing `AskResult` (`query`, `status`, `intent`, `main`, `body`, `trace`, `candidates`, `suggestions`, `rank`, `session_mode`, `session_note`, `build`, `hotfix`, `exported_at`); no existing key is renamed or removed, and the view does not replace `main`/`body`/`trace`.
2. `view` is present only when `status ∈ {answered, partial}`. `not_found`, `ambiguous`, `clarify`, `error` → `view: null`. Suggestions stay suggestions and never become the answer.
3. `view.kind` is `area` (existing), `map`, `route`, or `chain`. Use `kind`, not MAPS §2.1's `type`, to match the implemented area view. Add `mode` only where a view has more than one mode: `route.flight` in v1; `map.locate` is the only map mode; `chain` has no mode.
4. Shared conventions from the area view: `rows` (flat objects), `total_matching` (total before cap), `cap`, `gaps` as `[{code, count}]` (not strings), per-row/per-layer `provenance`, and `suggestions`/`zone_candidates` only on misses/ambiguity. New views add `alt`, `provenance` (array of human strings), and `truncated` (bool). Adding those to `area` is additive; eval-05 must be rerun unchanged.
5. No field may carry a value the data does not have. No coordinates, IDs, counts, or times that are not in a pinned table or derived by a declared rule. Every display carries build/locale/hotfix and provider. Missing says `not in export` / `not recorded`; empty says `empty` — never collapse one into the other.
6. Determinism: same query → byte-identical `view` and card HTML. Sort layers/points by (kind, id, point index); chain layers by longest path then quest id; no timestamps or random IDs inside the view.

### 1.2 Shared fields

| Field | Type | Notes |
|---|---|---|
| `kind` | string | `area` \| `map` \| `route` \| `chain` |
| `alt` | string, ≤ 240 | graphic text alternative; also the SVG `aria-label` |
| `rows` | array of flat objects | the no-JS/accessible table or list; same data as the graphic |
| `total_matching` | int \| null | total before cap; null when unresolved or no data |
| `cap` | int | 50 row lists / 120 pins per layer / 200 chain nodes |
| `truncated` | bool | true if any collection was capped |
| `gaps` | `[{code, count}]` | explicit and countable; never a blank |
| `provenance` | `[string]` | provider + build/target build + precision per layer/row group |
| view-specific | — | below |

### 1.3 `locate` — `kind: "map"`, `mode: "locate"`

| Field | Shape |
|---|---|
| `zone` | `{area_id, name, uimap_id, parent_uimap_id}` (the `_area_zone_dict` plus `uimap_id`) |
| `focus` | `{entity: {kind, id}, label}` — the subject (`npc` \| `quest` \| `object` \| `zone`) |
| `projection` | `"uimap-percent"` (fixed; rotated frame, one shared helper) |
| `layers` | array of `{id, kind, label, entity, provenance, precision, points:[{x,y,precision,source}], shown, total, truncated}` |
| `rows` | one per pin: `{label, kind, id, zone, x, y, precision, source, points?}` |
| `alt` / `gaps` / `provenance` / `truncated` | as shared |

- `layer.kind` is `pins` (NPC/object spawns), `flight` (TaxiNodes), or `pois` (AreaPOI where present). A layer with zero data is still present, with `total: 0` and a gap — it is not omitted and not drawn.
- `x`/`y` are **zone percent 0–100**, never yards. Questie pins are `precision: "approx"`; client TaxiNodes/AreaPOI/QuestPOIPoint are `"client"`.
- Render by spawn key, not only the `zone` column (89 NPCs have a `zone` whose key is not in their spawn JSON). Subzone keys resolve through `ParentAreaID` → `UiMapAssignment`. A quest-sort zone (negative) or unknown area is `clarify`/`not_found` with `view: null`.
- Objective targets: decode `objectives` by exact kind position; only draw targets that resolve to an NPC with spawns. An unresolved target (e.g. NPC 182) gets `target_npc_missing`, no pin, and explicit copy — never an ID rendered as a record.
- Giver/finisher: `giver_npcs` / `finisher_npcs` → NPC spawns. A talk/turn-in quest with no kill objective says so; NULL `objectives` is not evidence of “no objectives in the game”.

### 1.4 `chain` — `kind: "chain"`

| Field | Shape |
|---|---|
| `focus_quest` | `{id, title, level, zone}` |
| `nodes` | `[{id, title, level, zone, col, row}]` (layered; longest path, ties by quest id) |
| `edges` | `[{from, to, relation, style}]` — `relation` ∈ `next_in_chain` \| `pre_quest_single` \| `breadcrumb` \| `breadcrumb_for`; `style` ∈ `solid` \| `dashed` |
| `has_cycle` | bool |
| `rows` | one per node: `{id, title, level, zone, next:[ids], prev:[ids], relations:[…]}` |
| `alt` / `gaps` / `provenance` / `truncated` | as shared |

Rules: solid = `next_in_chain` + `pre_quest_single` (oriented); dashed = `breadcrumb`/`breadcrumb_for`; `exclusive_to`/`in_group_with` are notes, not edges. **Deduplicate/orient mirrored pairs** — 3,288 of 4,369 ordered pairs have an inverse — or the graph draws a second edge and a false cycle. If a cycle remains after the declared policy, break the back-edge, render it dashed, set `has_cycle: true`, and name it in `gaps`. Relations are static QuestieDB semantics, not verified “requires”; no Polestar/EG merge in v1.

### 1.5 `route` — `kind: "route"`, `mode: "flight"`

| Field | Shape |
|---|---|
| `uimap` | `{id, name, art:{kind, key, width, height, build, provenance}}` (continent map, e.g. 1415 Eastern Kingdoms) |
| `from` / `to` | `{taxi_node, name, x, y}` (map percent) |
| `legs` | `[{path_id, from_node, to_node, cost, node_count, length_yards_3d, points:[[x,y],…]}]` |
| `rows` | one per leg: `{leg, from, to, path_id, cost, node_count, length_yards_3d}` |
| `alt` / `gaps` / `provenance` / `truncated` | as shared |

Rules: a route exists only when a directed edge path exists; ≤ 4 legs; project every `TaxiPathNode` world point with the shared helper. No flight time (`Delay != 0` on 29/10,965); `Cost` is currency, not time. Cross-continent or instance maps with no art → no route and an explicit reason. No “fastest”, “shortest”, or ETA. Orgrimmar unreachable from Stormwind is a no-route answer, never a drawn line.

### 1.6 Caps, gaps, versioning

- Pins 120/layer (`MAX_PINS_SHOWN`); row lists 50 (`_MAX_AREA_ROWS`); chain 200 nodes / 400 edges. On cap: `truncated: true`, `total_matching > cap`, and the UI says “showing X of Y”. Never silent truncation.
- Gaps are countable `{code, count}`. Known codes per view: `map_zone_not_found`, `map_no_spawn_points`, `map_target_npc_missing`, `map_quest_sort_zone`, `map_area_not_in_client_table`, `map_no_flight_master`, `route_no_path`, `route_place_not_found`, `route_missing_destination`, `route_cross_map`, `chain_no_relations`, `chain_no_prerequisites`, `chain_no_successors`, `chain_cycle`, `static_relation_layer_only`, plus the data gaps `quest_objectives_missing`, `objective_text_missing`, `giver_not_recorded`, `target_npc_missing`, `world_layer_unavailable`.
- No `schema` field in v1 (the area view has none). If Card A adds a version, it must be added to all four views, to the OpenAPI, and eval-05 rerun — decide there, not here.

---

## 2. Eval rows to append **before** implementation

### 2.1 Format and harness changes

- New file: `toolkit/validation/ask-eval-06.csv`. Do **not** edit 02–05. CRLF, ASCII, no BOM, `csv` quoting, `;`-separated lists, empty = none/null.
- 27 existing columns. Propose 13 new ones, added to `FIELDNAMES` **and** to a header-gated `check_view` block modeled on `check_area`:

`expected_view_kind`, `expected_view_mode`, `expected_view_zone_id`, `expected_view_uimap_id`, `expected_view_focus_kind`, `expected_view_focus_id`, `expected_view_pin_count`, `expected_view_path_id`, `expected_view_path_points`, `expected_view_node_count`, `expected_view_edge_count`, `expected_view_gap_codes`, `expected_view_truncated`.

- If any `expected_view_*` column is present, `expected_view_kind` empty asserts `view is None` (a miss). Otherwise the row is a normal non-view row.
- The check asserts kind, mode, zone/uimap, focus, counts, gap codes (ordered, like the area gap list), and `truncated`. It must not assert prose.
- Red-then-green: the new file must fail before implementation (record the red run, per-row failures), pass after; rerun 02–05 unchanged. Never loosen an existing expectation.
- Proposed row count: **20** — locate 8, route 6, chain 6. After 06 the suite is 167 rows across files (116 in 02–04 + 31 in 05 + 20 in 06).

### 2.2 The 20 rows

“Facts” are the fields the implementer must assert; `—` means no view/null or not applicable. Gap counts are in `gaps`.

**locate — 8 rows**

| # | Query | Intent | Status / reason | Focus | Expected view facts | Gaps |
|---|---|---|---|---|---|---|
| L1 | `where is Jitters` | `map_locate` | `answered` | npc 288 | zone 10, uimap 1431, 1 pin `(18.38, 56.37)`, `approx`, `world:questie` | — |
| L2 | `where is the giver of quest 6` | `map_locate` | `answered` | quest 6 | giver 823, 1 pin `(48.17, 42.94)`; quest zone 9, NPC spawn zone 12 → parent Elwynn 1429; 1 pin | — (copy must name both zones) |
| L3 | `what do I kill for quest 9` | `map_locate` | `answered` | quest 9 | giver 233 (1), target 114 (35); zone 40 / 1436; 36 pins | — |
| L4 | `what do I do for quest 5` | `map_locate` | `answered` | quest 5 | giver 288 (1), finisher 272 (1); zone 10 / 1431; 2 pins | `quest_objectives_missing=1` |
| L5 | `where is the flight master in Redridge` | `map_locate` | `answered` | zone 44 | taxi 5 `(25.34, 58.99)`, `client`; 1 pin | — |
| L6 | `what do I kill for quest 6` | `map_locate` | `answered` | quest 6 | giver/finisher 823 (1 pin `(48.17, 42.94)`); target 182 has no NPC row; 1 pin | `target_npc_missing=1` |
| L7 | `where is Stormwind` | `map_locate` | `ambiguous` | — | `view: null`; ≥2 candidates (e.g. NPC 1423 zone 12, NPC 68 zone 1519, taxi 2, city area) | — |
| L8 | `where is NPC 999999` | `map_locate` | `not_found` | — | `view: null`; no graphic; suggestions only if the resolver has any | — |

*Regenerate:* L7's exact candidate list from the world resolver; L1–L6 anchors above are measured.

**route — 6 rows**

| # | Query | Intent | Status / reason | From → to | Expected view facts | Gaps |
|---|---|---|---|---|---|---|
| R1 | `how do I get from Stormwind to Ironforge` | `route_flight` | `answered` | 2 → 6 | 1 leg path 13, 62 points, cost 50 | `flight_time_unavailable`, `cost_is_currency` |
| R2 | `flight path from Ironforge to Stormwind` | `route_flight` | `answered` | 6 → 2 | 1 leg path 12, 68 points, cost 50 | same |
| R3 | `how do I get from Stormwind to Darkshire` | `route_flight` | `answered` | 2 → 12 | 2 legs: 2→4 path 6, 4→12 path 250 | same |
| R4 | `how do I get from Stormwind to Orgrimmar` | `route_flight` | `not_found` | — | `view: null`; no line | `route_no_path` |
| R5 | `how do I get from Stormwind to Nowhereville` | `route_flight` | `not_found` | — | `view: null` | `route_place_not_found` |
| R6 | `how do I get from Stormwind` | `route_flight` | `clarify` | — | `view: null` | `route_missing_destination` |

*Regenerate:* R3's path IDs (6/250) from `TaxiPath`; R1/R2 from paths 13/12.

**chain — 6 rows**

| # | Query | Intent | Status / reason | Focus | Expected view facts | Gaps |
|---|---|---|---|---|---|---|
| C1 | `what chain leads to The Legend of Stalvan` | `chain` | `answered` | quest 66 | 13 nodes, 12 solid `next_in_chain` edges, `has_cycle: false`, 0 truncated | `static_relation_layer_only` |
| C2 | `what's after quest 5` | `chain` | `answered` | quest 5 | nodes 5, 93, 163; 5→93 solid `next_in_chain`; 5→163 dashed `breadcrumb`; immediate successors only (93→240 not included) | — |
| C3 | `what comes before quest 66` | `chain` | `answered` | quest 66 | 1 node, 0 edges | `chain_no_prerequisites=1` |
| C4 | `what chain leads to quest 93` | `chain` | `answered` | quest 93 | 2 nodes (5, 93), 1 solid edge | — |
| C5 | `what chain leads to Stalvan` | `chain` | `ambiguous` | — | `view: null`; candidates quest 66 + item 934 | — |
| C6 | `what chain leads to Nowhere` | `chain` | `not_found` | — | `view: null` | `quest_not_found` |

*Regenerate:* C1's 13 IDs/12 edges from `quest_relations`; C2's 163 relation (both `breadcrumb_for` and `next_in_chain` exist) by the declared edge policy.

**Red/green expectation:** all 20 should fail before implementation on intent and/or missing `view`; record the per-row red list, then green after. Rows L4/L6/C3 assert a gap, so they must not be “fixed” by dropping the gap.

### 2.3 Canonical CSV header and one example

Existing 27 columns in order, then the 13 new ones:

```
query,intent,entity_kind,entity_id,field,expected_status,expected_value,expected_missing,expected_empty_text,expected_event,expected_candidate_ids,expected_session_entity,setup,reset,chain,expected_reason,search_term,notes,expected_suggestion_ids,expected_area_zone_id,expected_area_count,expected_area_quest_ids,expected_area_level_min,expected_area_level_max,expected_area_suggestion_zone_ids,expected_area_gap_codes,expected_area_candidate_zone_ids,expected_view_kind,expected_view_mode,expected_view_zone_id,expected_view_uimap_id,expected_view_focus_kind,expected_view_focus_id,expected_view_pin_count,expected_view_path_id,expected_view_path_points,expected_view_node_count,expected_view_edge_count,expected_view_gap_codes,expected_view_truncated
```

Example (L1, CRLF; all unspecified cells empty; `notes` quoted because it contains a comma):

```
where is Jitters,map_locate,npc,288,,answered,,,,,,,,,,,,"SQL: SELECT spawns FROM npcs WHERE id=288; key 10 -> [[18.38,56.37]]; UiMapAssignment 10 -> 1431.",,,,,,,,,,map,locate,10,1431,npc,288,1,,,,,,0
```

(40 fields: 27 existing + 13 new. The line is LF here for readability; the CSV file on disk is CRLF. `notes` is quoted because it contains a comma. The implementer generates the row with `make_ask_eval06.py` from raw SQL — never by hand and never via `notthott.ask`.)

---

## 3. Render rules

### 3.1 SSR first, JS never required

- Server-render the figure, SVG, and table/list into the existing `/ask` card (`_ask_html` → a new `_ask_map_html` / `_ask_route_html` / `_ask_chain_html`, dispatched beside `_ask_area_html`). The answer data is in the HTML response; no client fetch for content.
- JS-off parity is an acceptance test: with JS disabled, the same figure/table/list and the same copy appear. Any later pan/zoom JS is enhancement only, and the static figure remains.
- Escape every data value (`html.escape`); no `innerHTML` from rows; no interpolation of raw query text into markup.

### 3.2 390px layout

- Figure width = viewport − padding; SVG `viewBox` scales; pins use `vector-effect: non-scaling-stroke`; labels hide under a pin threshold and appear in `rows`.
- ≤ 520px: a wide table becomes a stacked list (one `<li>`/definition row per `rows` entry) rather than a page-level horizontal scroll; the table remains at desktop. Chain ≤ 520px collapses to a vertical ordered list (same nodes/edges as text) — no horizontal scroll.
- Touch targets ≥ 24px; 11px functional floor (12px for sentence-like text); no hover-only information; visible focus ring; no page-level horizontal scroll at 390.
- Prose/headers follow the existing hierarchy; the map sits in a quiet panel with a mono provenance footer (DESIGN.md / `references/site-design.md`, not a new visual language).

### 3.3 Chips and provenance

- Each layer/row group carries a provider chip: `world:questie 5a68449a · target 1.60.1.69893 · approximate` or `client TaxiNodes 1.60.1.71542 · client precision`. Mono 12px, ≥ 24px height, same grammar as the existing `.t` trace chips.
- A layer with zero data renders a “none in table” chip, not a missing chip and not a populated one.
- Filter chips (where a view supports them) are plain GET links (`?layers=pins` / `?mode=flight`) with SSR re-render and counts; active state `aria-pressed`; no chip that does nothing.
- The response trace keeps build/hotfix; the “Where this came from” details list per-layer provenance. No bare “client”.

### 3.4 “No data → honest miss” contract

| Situation | Status / reason | View | Copy |
|---|---|---|---|
| Entity resolves, layer empty | `answered`/`partial` + gap code | present, layer `total: 0`, rows empty | “No spawn points in the world layer for this record.” |
| Entity resolves, one target missing | `answered`/`partial` + gap | present, pin drawn for what exists | “Target NPC 182 is not in the world layer; no pin drawn.” |
| Route has no directed path | `not_found` + `route_no_path` | null | “No taxi path from A to B in 1.60.1.71542; boats/zeppelins are not in the data yet.” |
| Place/quest unknown | `not_found` | null | Normal miss + suggestions, if any |
| Incomplete query (no destination) | `clarify` + `route_missing_destination` | null | Ask for the destination; do not guess |
| Ambiguous name | `ambiguous` | null | Candidates only; no map/graph |
| Quest-sort zone / invalid place | `clarify`/`not_found` | null | “A quest-sort category, not a place.” |

A miss never shows a graphic; a graphic never substitutes for a miss. “No data” is not a blank card and not a zero-state that looks like success.

### 3.5 What must never be shown

- Guessed, interpolated, or “estimated” coordinates; a straight line where no directed path exists; a route across continents/instance maps with no art.
- Unresolved IDs rendered as records or links (e.g. `/npcs/182` when NPC 182 is absent; `/npcs/999999`).
- Questie pins labelled client-exact; zone percent printed as yards; “exact” wording on `approx` data.
- Any zero-data layer drawn as populated; any capped collection without “showing X of Y”.
- Flight times, ETAs, “fastest”, “shortest path”, or a timetable (none exists in the client tables).
- The 947 root map with guessed sub-rects; dungeon/instance floor maps; seamless world map/minimap.
- Stale data without build/hotfix chips; a schematic grid presented as client art.
- “Complete/all spawns” claims when capped or when the layer is partial; any LLM/freeform text in a view.

### 3.6 Accessibility, caps, art fallback

- SVG: `role="img"` + `aria-label` = `alt`; pins that are links use `<a title>` and the table/list; shape/letter per layer (● giver, ◆ finisher, ▲ target, ✈ flight), never color alone.
- Table caption states “showing X of Y” when capped; the list is usable at 390.
- Art: sidecar-only, outside the repo, never committed. Missing art → schematic grid with caption `map art unavailable`; pins may remain on the grid only if the caption says “schematic — not client art”. Never a broken image, never a silent blank.
- Same query twice → identical `view` JSON and identical card HTML (deterministic ordering; no timestamps).

---

## 4. Test/acceptance checklist and recommended card split

### 4.1 Bender (engineering/design) — live URL, both widths

1. **Contract:** `/api/v1/ask?q=…` returns 200 with `view` per the envelope; `view: null` on every miss/ambiguous/clarify; `kind` enum valid; OpenAPI `AskResult.view` (oneOf map/route/chain/area/null) validates; no new top-level keys.
2. **Eval:** `ask-eval-06.csv` 20/20 green; 02–05 rerun unchanged and green (or the recorded 92/93 supersession); red run recorded before code. Command: `python toolkit/validation/run_ask_eval.py --db <client> --world-db <world> --template toolkit/validation/ask-eval-06.csv --out /tmp/ask-eval-06.json`.
3. **Determinism:** same query twice → identical `view` JSON and identical card HTML (no normalization of data).
4. **Caps:** synthetic 200-pin fixture (label it a fixture, not official validation) → 120 shown / 200 total / `truncated: true` + caption; no silent truncation.
5. **No-art:** run with `--map-art-dir` unset → 200, schematic caption, rows intact, no broken image.
6. **No-JS:** curl/browser with JS disabled → SVG/table/list/copy present; no JS-generated content; no content fetch.
7. **390/1440:** no `document.documentElement.scrollWidth > innerWidth`; 11px floor (12 sentence-like); tap targets ≥ 24px; focus visible; heading order; tables/lists fit.
8. **Impeccable gate:** `TMPDIR=/tmp/imp-tmp <impeccable> detect <live /ask URL> --json --viewport 1440x900` and `390x844`; exit 0 or every finding triaged. Known baseline on `b93354e`: `/ask` straggler advisory at 1440 and `body-text-viewport-edge` on `footer > div` at 390 — do not duplicate them; record counts and any new finding.
9. **A11y:** SVG `role="img"` + `aria-label`; table caption; list semantics; color not the only cue; keyboard Tab/Enter/Esc; screen-reader label matches `alt`.
10. **Escaping/security:** query with `<script>`, quotes, and IDs renders escaped; no `innerHTML` from data; no unresolved-ID links.
11. **Build/provenance:** response build/hotfix present and matching the export; Questie layers carry the target build; no stale build; no bare “client”.
12. **Performance:** SSR p50/p95/max on the real export for the 20 queries (or a representative 12); bounded work, no N+1; record numbers.
13. **Git:** no art/asset/bulk data in `git ls-files`; only intended files; explicit-path commit; `git show --stat HEAD` lists only those files.

### 4.2 QA (persona, live URL, 1440 and 390)

| # | Task | Pass looks like |
|---|---|---|
| Q1 | `where is Jitters` | Duskwood map, 1 pin at 18.38/56.37, “approximate”, links `/npcs/288`, row present |
| Q2 | `what do I kill for quest 9` | Westfall, giver 233 + 35 target pins (or cap note), 36 total, links `/quests/9` |
| Q3 | `what do I do for quest 5` | Duskwood, 2 pins, “no kill objective recorded” (not asserted “talk quest” as fact) |
| Q4 | `what do I kill for quest 6` | 1 pin (823), “NPC 182 not in the world layer”, no pin/link for 182 |
| Q5 | `where is the flight master in Redridge` | Redridge, node 5 at 25.34/58.99, client precision |
| Q6 | `where is Stormwind` | ambiguous, ≥2 candidates, no single map |
| Q7 | `where is NPC 999999` | not_found, no graphic, suggestions if any |
| Q8 | `how do I get from Stormwind to Ironforge` | route, 1 leg path 13, 62 points, cost 50, flight-time gap |
| Q9 | `how do I get from Stormwind to Darkshire` | route, 2 legs (paths 6/250), multi-leg line |
| Q10 | `how do I get from Stormwind to Orgrimmar` | no route, no line, reason mentions boats/zeppelins not in data |
| Q11 | `how do I get from Stormwind` | clarify for destination, no guess |
| Q12 | `what chain leads to The Legend of Stalvan` | chain, 13 nodes / 12 edges, no cycle, **not** item 934 |
| Q13 | `what comes before quest 66` | 1 node, 0 edges, “no prerequisite” gap |
| Q14 | `what chain leads to Stalvan` | ambiguous quest 66 vs item 934, no graphic |

At 390: repeat Q1–Q14; no horizontal scroll; list/table usable; pins tappable; no clipped provenance.

### 4.3 Recommended card split

**One card per view, plus a tiny shared-envelope prereq — not one mega-card.**

| Order | Card | Size | Proves | Depends on |
|---|---|---|---|---|
| A | View envelope + harness (OpenAPI `view`, 13 runner columns + header-gated check, SSR dispatch shell, caps/gaps helpers, null-view contract test) | S | The contract and harness before any view; `area` still green | — |
| B | `chain` view (6 rows) | S | Routing preemption, dedupe/orient mirrored pairs, SVG DAG, cycle-safe, 390 list, determinism | A |
| C | `route` view (6 rows) | M | Client taxi projection, multi-leg, continent art, honest no-route | A |
| D | `locate` view (8 rows) | L | World spawns + client projection + zone art, pin layers, 120 cap, unresolved-target gap | A, v0 map/sidecar |

Why this order: B is the smallest and needs no map art or client geometry; C adds client taxi geometry but no Questie pins; D combines world + client + art and the cap, so it is last and most likely to surface integration issues. Bundling all three would hide which data source or failure mode regressed. Do not start D until v0 map/sidecar is live (base art already exists for 1431/1433/1436/1429/1415; overlay composition is a separate spike — base-only is acceptable).

### 4.4 Smallest first slice

Card B with C1–C3 only: the 13-node Stalvan chain, the immediate-successors view for quest 5, and the zero-prereq no-data case for 66. That proves the envelope, routing preemption (and the item-934 guard), dedupe/orient, SVG DAG, table, 390 list, and determinism before any map or taxi work.

---

## 5. Data sources, limits, and honest gaps

- **locate:** Questie `npcs.spawns` (zone %, target 1.60.1.69893) and client `TaxiNodes`/`AreaPOI`/`QuestPOIPoint` (world, 1.60.1.71542) projected with the shared rotated frame. Questie is approximate; client pins are precise. 2,161/10,119 NPCs and 1,712/6,645 objects have no spawn rows; AreaPOI has only 177/372 with `AreaID > 0`; QuestPOIPoint covers 22 quests. Missing data is a layer/gap, never a guessed pin.
- **chain:** world `quest_relations` 6,451 rows / 11 types, target build 1.60.1.69893. Static layer only; relations are sparse for Forever-new quests and are not verified “requires”. Polestar `quest_prereq` (4,684 rows, mode all/any) is a possible second layer later, never merged silently.
- **route:** client `TaxiNodes` 101 / `TaxiPath` 328 / `TaxiPathNode` 10,965. Directed reachability is fragmented (Stormwind reaches 18/101; Orgrimmar unreachable); 14 `TaxiPath` rows reference missing nodes; 11 nodes have no path. No flight time (`Delay != 0` on 29/10,965), no timetable, no walk time, no boats/zeppelins/portals. `Cost` is currency.
- **Build gap:** Questie target 1.60.1.69893 vs client 1.60.1.71542. Keep both builds in every provenance chip; do not silently adjust. The 49 transformed zones' bounds match 71542 (no frame drift there); Forever-new zones are outside the conversion table.
- **Art:** base-only zone art is in the sidecar for the key maps; overlay composition is untested for all zones and is out of scope for these cards. A missing sidecar degrades to a schematic grid, never a broken image or a silent blank.

---

## 6. Owner decisions needed

| # | Decision | Recommendation | Blocking? |
|---|---|---|---|
| 1 | Envelope key: `kind` (implemented area) vs MAPS §2.1/FEATURES §6.3 `type` | Use `kind`; fix the doc wording in a later doc card | Yes, for Card A |
| 2 | May approximate Questie pins appear in ask answers at all? | Yes, with `precision: "approx"` + provenance, consistent with zone pages. Client-only would shrink locate sharply (Questie is the only spawn source for most NPCs) | Yes, for Card D |
| 3 | Stormwind → Orgrimmar: `not_found` (no path) vs `clarify` with alternatives | `not_found` + `route_no_path`; alternatives are a different query, and no line should be drawn | Yes, for Card C |
| 4 | Chain edge policy + mirrored-pair dedupe: solid next/pre, dashed breadcrumb, exclusive/in_group as notes; dedupe by unordered pair with `next_in_chain` forward | Adopt as written; it changes what “chain” means and prevents false cycles | Yes, for Card B |
| 5 | Locate art fallback: schematic grid in the answer vs omit the map and show only the pin table | Schematic grid + caption, consistent with v0; the data stays | Yes, for Card D |
| 6 | Eval file: new `ask-eval-06.csv` vs extend `05` | New 06 (05 is the area file; 02–04 are the 116); keeps red/green clean | No |

---

## 7. Out of scope (this card and these views)

- No LLM/freeform generation, no chat-style graphics, no chatbot box.
- No interactive pan/zoom, Leaflet, or third-party JS in these cards (v1 territory).
- No walk routes, walking time, boats/zeppelins/tram/lift timetables, portals, flight times/ETAs, “fastest/shortest” claims.
- No dungeon/instance floor maps, no 947 root map, no seamless world map, no minimap.
- No new data imports (Polestar/EG Link) in these cards; chain stays on the static Questie layer.
- No edits to `server.py`, `openapi.yaml`, eval CSVs, or existing docs from this card; implementing cards may edit the first three as their scope states.
- No client-art files, asset packs, bulk data, or downloads in git; sidecar-only, outside the repo.

---

## Appendix A — Measured anchors (fact → value → source)

The table in §0.3 is the working list. The three most load-bearing for the rows:

1. **Stalvan chain:** `next_in_chain` 66→67→…→98 gives 13 IDs and 12 edges; every pair also has a mirrored `pre_quest_single`, so a naive edge union yields 24 edges and a false cycle.
2. **Quest 9 targets:** `objectives` `[[[114]]]` → NPC 114 with 35 points in zone 40; giver/finisher 233 with 1 point. 36 pins total, under the 120 cap.
3. **Taxi reachability:** directed BFS from node 2 reaches 18 of 101 nodes; node 23 (Orgrimmar) is not among them; path 13 (2→6) has 62 nodes and path 12 (6→2) 68, both cost 50.

## Appendix B — Harness notes

- `run_ask_eval.py` projects rows onto `FIELDNAMES`; add the 13 view columns there or they vanish.
- `check_area`/`check_suggestions` are header-gated; mirror that for `check_view`.
- Empty expectation = none/null; list columns are `;`-separated and ordered (as in `expected_area_quest_ids`).
- New expectations must be generated from raw SQL against the pinned exports (`make_ask_eval05.py` pattern), never from `notthott.ask` and never by editing an export.
- Keep CRLF (`\r\n`), ASCII, no BOM; run `file`/byte counts after writing.