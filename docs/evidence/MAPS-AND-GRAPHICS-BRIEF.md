# Maps + Graphics Brief — zone/quest maps and ask answers with typed visual views

**Status:** Research brief (no product code). Written 2026-12-22 for the phased ladder below.
**Owner direction (2026-12-22):** Notthott should show maps on zone pages and quest pages, and the ask engine should answer **with graphics**.
**Author:** fry (discovery scout). **Do not edit PLAN.md from this card.**
**Art risk note:** map art is display-only client art extracted to a sidecar outside the repo — see §4 and `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md` (scope extension flagged in §9).

## Pins used throughout

| Layer | Pin | Notes |
| --- | --- | --- |
| client export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` — `wowf` 1.60.1.71542, enUS, hotfixes applied | 1,165 tables (623 populated). All table counts below re-measured 2026-12-22. |
| world layer v2 | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` — QuestieDB commit `5a68449a377a…`, every row `target_build` 1.60.1.69893 | live on the demo server (`docs/evidence/WORLD-LAYER-SPIKE-V2.md`). Build gap 69893 → 71542 is recorded, never silently adjusted. |
| local CASC | `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft` — product `wowf`, version 1.60.1.71542, build 71542, locale enUS | extraction feasibility proven this session (§4, Appendix D). |
| meta doc | `PLAN.md`, `FEATURES.md`, `PAGES.md`, `docs/evidence/QUEST-SLICE-BRIEF.md`, `docs/evidence/WORLD-LAYER-SPIKE-V2.md`, `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`, `docs/evidence/TOOLS-LANDSCAPE.md`, `DESIGN.md` | named where a claim depends on them. |

---

## 0. What was actually checked — and three corrections to the seed

Everything in this brief was measured against the two SQLite exports, the local CASC, the QuestieDB checkout (`/home/ian/notthott-external/questiedb`), the Polestar checkout (`/home/ian/notthott-external/polestar`), and the named docs. Three statements in the card body / prior docs are wrong and change the design:

**Correction 1 — QuestieDB world-layer `spawns` are zone-percent, NOT world yards.**
`world-questie-…-v2` stores each NPC/object `spawns` as JSON keyed by AreaTable zone ID with `[x, y]` pairs in **0–100 zone-percent** form (e.g. NPC 288 *Jitters*: `{"10": [[18.38, 56.37]]}`). Measured: 7,958 NPC rows / 61,902 points across 87 zone keys; 4,933 object rows / 50,349 points across 88 zone keys; sampled values are all 0–100 (e.g. zone 12 X 20.7–91.6, Y 10.2–95.4). Keys join to `AreaTable` (19/19 in sample).
It is **Polestar's `spawn` table** (99,745 rows, world yards on client Map id, 0.5 yd; `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md` §tables) that is world-yard; its `ui_map` table (59 rows) converts world yards → map percent. So Questie pins need **no** UiMapAssignment projection; the projection is needed for client world points (TaxiNodes, AreaPOI, AreaTrigger, QuestPOIPoint) and to cross-check the Questie frame.

**Correction 2 — the export DOES contain a quest POI point table: `QuestPOIPoint` (121 rows).**
The card says "no QuestPOIBlobPoint table in the export". There is no table of that exact name, but `QuestPOIPoint` (`ID, X, Y, Z, QuestPOIBlobID`) exists with **121 rows**, and every one of the 57 `QuestPOIBlob` rows has points. They are **world coordinates** (e.g. `(-10636, 1180, 35)` inside the Westfall UiMap box), covering 22 quests and 5 UiMaps (blob QuestIDs 91564–96921). Those 22 quest IDs are **0/22 present** in the world layer's 4,244 quests (Forever-new content), so this is a small precise source for Forever-new records, not a replacement for Questie spawns. `AdventureMapPOI` is 0 rows.

**Correction 3 — map art FileDataIDs are already in the export; and the base tiles are not the whole map.**
`UiMapArtTile` has 1,672 rows (`RowIndex, ColIndex, LayerIndex, FileDataID, UiMapArtID`); the 60 `UiMapXMapArt` arts use **687 tiles**. `WorldMapOverlayTile` has 1,739 rows (1,714 distinct FileDataIDs). No listfile guess is needed. Verified by extracting from the local CASC with the existing icon extractor (`/home/ian/notthott-icons/nicextract`): **687/687 base-tile FDIDs and 1,714/1,714 overlay-tile FDIDs resolve and decode BLP2 → PNG** (base 256×256 DXT1/DXT5; overlays vary, e.g. 128×256, 256×64). Two consequences:
- A zone's base art is the parchment + mountains + **neighbouring-zone labels** (Redridge's base tiles show "BURNING STEPPES" at the top). Town/lake drawings and local labels ("LAKESHIRE", "Lake Everstill") are **WorldMapOverlay patches** (Redridge: 11 overlays / 44 overlay tiles) drawn at `OffsetX/OffsetY` over the base. The full classic look needs compositing; base-only is clean and usable with our own SVG labels.
- The 4×3 grid of 256-px tiles is **1024×768** while `UiMapArtStyleLayer` declares the layer **1002×668** (style 1). How 0–100 % maps onto the 1002×668 layer vs the 1024×768 tile canvas (and how overlay offsets scale) is **to verify** in the art spike.

Also corrected: the gated art-spike card (`t_00336dc1`) says "npc 288 Jitters in Westfall" — NPC 288 *Jitters* is in **Duskwood** (zone 10; Westfall is zone 40). And `UiMapAssignment` has **54** rows with `AreaID>0`, all resolving in `AreaTable` (including the Forever-new zones 16591/16593/16606/16651); 7 rows have `AreaID=0`.

**The frame (important):** WoW zone-map percent is **rotated** relative to world X/Y. From `data/Forever/conversion.json` in the QuestieDB checkout (`target_bounds.left = max world Y`, `right = min world Y`, `top = max world X`, `bottom = min world X`) and Polestar's `ui_map.schema.json` ("left: world y at the map's left edge (x=0%); top: world x at the map's top edge (y=0%)"):

```
mapX% = (Region_4 − worldY) / (Region_4 − Region_1) × 100      # Region_4=maxY, Region_1=minY
mapY% = (Region_3 − worldX) / (Region_3 − Region_0) × 100      # Region_3=maxX, Region_0=minX
```

(Region_0..2 = min world x,y,z; Region_3..5 = max x,y,z; z bounds are ±1e6 — horizontal only.) All **49** QuestieDB conversion `target_bounds` equal our 71542 `UiMapAssignment` bounds exactly (0 mismatches → no 69893→71542 frame drift for those 49). Spot checks: Duskwood Darkshire client AreaPOI projects to (74.2, 47.1) and the Questie town cluster is 72.5–77 / 45–50; Elwynn Goldshire client AreaPOI → (42.4, 66.6) and Questie Innkeeper Farley is (43.8, 65.8); Stormwind's flight master (TaxiNode 2) projects to (71.6, 72.3) = the Valley of Heroes on the extracted Stormwind art. Worked examples in Appendix B.

---

## 1. North star — map-first reference, deterministic graphics

**Every placed record gets a map; every ask answer can carry a typed visual view.**

1. **Map-first record pages.** A zone page leads with its zone map; a quest page carries the map of the quest's zone with the pins that quest cares about; NPC/object pages show their spawn map when they have spawns. Records that are not placed (items, spells, quest-sort categories) say "no map for this record" — an explicit state, not a blank box.
2. **Ask answers answer WITH graphics, deterministically.** The engine emits a **typed view payload** (`view`) alongside the existing `main`/`body`/`trace`; the server renders it with a template into server-side SVG/HTML. **No LLM or freeform generation anywhere** — a view is a function of rows and IDs; the same question yields byte-identical payloads (pins sorted by entity kind/id then point index; capped counts disclosed).
3. **Provenance on every graphic layer.** Each visual layer carries its own one-line provenance, rendered in the footer/hover and in the payload. Canonical strings:
   - `art: client 1.60.1.71542 (display-only)` — for every map raster from the sidecar;
   - `pins: world:questie 5a68449a (target 1.60.1.69893) — N spawn points, zone % (approximate)` — Questie pins;
   - `pins: client 1.60.1.71542 TaxiNodes/AreaPOI/QuestPOIPoint (world → UiMap frame)` — precise client points;
   - `chain: world:questie 5a68449a quest_relations — 11 relation types, static layer only`;
   - `route: client 1.60.1.71542 TaxiNodes/TaxiPath/TaxiPathNode`.
4. **Graphics never stand alone.** Every view has (a) an `alt` string and (b) a `table` of the same data. No-JS and screen readers get the table; the SVG is an enhancement rendered server-side.
5. **Honesty is a feature.** Missing spawn coverage says so ("no spawn points in the world layer for this record"); approximate Questie coordinates are labelled `precision: "approx"`; client-derived points are `precision: "client"`; a missing map art sidecar degrades to a schematic grid (§4), never a broken image.
6. **The design language holds.** Dark shell, mint accent, 11px floor, 390px-first layout, no glows; map frames sit in a quiet panel with a mono provenance footer — `DESIGN.md` / `site-design.md` govern, not a new visual language.

---

## 2. The view primitives (typed ask-answer views)

### 2.1 Envelope

`AskResult` (`toolkit/openapi.yaml`) gains one nullable property:

```json
"view": { "type": "map", "mode": "locate", "schema": 1, "...": "type-specific" }
```

- Engine (`ask.ask`) returns `response["view"]` (dict) or `None`; `server._ask_view` passes it through; `_ask_html` renders it with a template; `/api/v1/ask` returns it verbatim. OpenAPI: `AskResult.view: oneOf [AskMapView, AskAreaView, AskRouteView, AskChainView, null]`.
- Views are produced only on `status` ∈ {`answered`, `partial`}; `not_found` / `ambiguous` / `clarify` keep `view: null` (suggestions stay suggestions).
- Shared fields on every view: `schema` (1), `type`, `mode`, `alt` (string, ≤ 240 chars), `table` (array of flat rows — the no-JS/accessible equivalent), `provenance` (array of human strings), `gaps` (array of explicit gap strings), `truncated` (bool) + `shown` / `total` where a cap applies.
- **Caps:** any pin layer is capped (proposed 120 points; list rows capped at 20 with "20 of N shown — full list in table/API"); the cap and totals are in the payload. No silent truncation.

### 2.2 `locate` — pins on a zone map (`view.type = "map"`, `mode = "locate"`)

Answers "where is X / where are the spawns of Y / where do I turn this in".

**Example asks**
- "where is Jitters" → NPC 288, Duskwood (zone 10), 1 spawn point `[18.38, 56.37]` → Duskwood map (UiMap 1431), 1 pin.
- "what do I kill for quest 9" → quest 9 *The Killing Fields* (zone 40 Westfall, level 15, `objectives = [[[114]]]`) → target NPC 114 *Harvest Watcher*, 35 spawn points keyed 40 → Westfall map (UiMap 1436), 35 pins (with "35 spawn points, approximate").
- "what do I do for quest 5" → quest 5 *Jitters' Growling Gut* (zone 10, full objective text "Speak with Chef Grual.") is a **talk** quest: `objectives` is empty → two pins on Duskwood: giver 288 at (18.38, 56.37), finisher 272 at (73.75, 43.48). The answer says "not a kill objective" rather than inventing targets.
- "where is quest 6's giver" → 823 Deputy Willem, zone 9 (Northshire Valley) → resolve parent → Elwynn UiMap 1429, pin `[48.17, 42.94]`.

**Payload (shape)**

```json
"view": {
  "schema": 1, "type": "map", "mode": "locate",
  "uimap": {"id": 1431, "name": "Duskwood", "area_id": 10, "parent_uimap": 1415,
            "art": {"kind": "client_sidecar", "key": "1431",
                    "width": 1024, "height": 768, "build": "1.60.1.71542",
                    "provenance": "art: client 1.60.1.71542 (display-only)"}},
  "projection": "uimap-percent",
  "layers": [
    {"id": "npc:288", "kind": "pins", "label": "Jitters (NPC 288)",
     "entity": {"kind": "npc", "id": 288},
     "provenance": "pins: world:questie 5a68449a (target 1.60.1.69893) — 1 spawn point, zone % (approximate)",
     "points": [{"x": 18.38, "y": 56.37, "precision": "approx", "source": "zone_percent"}],
     "shown": 1, "total": 1, "truncated": false}
  ],
  "focus": {"entity": {"kind": "npc", "id": 288}},
  "alt": "Map of Duskwood with 1 pin: Jitters (NPC 288) at 18.4% across, 56.4% down.",
  "table": [{"label": "Jitters", "kind": "npc", "id": 288, "zone": 10, "x": 18.38, "y": 56.37,
             "points": 1, "precision": "approx", "source": "world:questie"}],
  "provenance": ["world:questie 5a68449a (target 1.60.1.69893)", "client:AreaTable/UiMap 1.60.1.71542"],
  "gaps": [], "truncated": false
}
```

**Data sources & resolution rules**
- Pin from Questie: `npcs.spawns` / `objects.spawns` (zone %); zone key = `AreaTable.ID`; **render by spawn key, not only the `zone` column** (89 NPCs have a `zone` field whose key is not in their spawn JSON — carried from `FEATURES.md` §6.1); subzone keys (e.g. 9 Northshire Valley) resolve to the parent zone's UiMap via `AreaTable.ParentAreaID`, then `UiMapAssignment.AreaID → UiMapID`.
- Quest givers/finishers: `quests.giver_npcs` / `finisher_npcs` (JSON id lists) → NPC spawns. Objective targets: the raw `objectives` field (2,613 quests non-null; tuple layout e.g. `[[[114]]]`, `[null, null, [[182]]]` — **exact kind-position decode to verify** against QuestieDB's object keys before implementing) → kill targets' NPC spawns.
- Precise client pins where available: `AreaPOI` (372 rows, world Pos; only 177 have `AreaID>0`), `QuestPOIPoint` (121 rows, world), `TaxiNodes` (101 world). Projected with the §0 frame → `precision: "client"`. Note: **0 AreaPOI rows have AreaID 44/12/10** — most zones have no AreaPOI pin layer; do not promise towns as a layer unless the data exists.
- Future: after `world:polestar` import (`t_888fc35f`), Polestar world-yard spawns + `ui_map` frames can add a layer chip `world:polestar` (99,745 spawns; 185 NPCs / 143 objects gain spawns) — never silently merged with Questie pins.

**Honest limits**
- Questie pin coordinates are Wowhead-derived zone-percent (2-decimal), **approximate**: town clusters match client AreaPOIs within ~1–2 pp (Duskwood Darkshire, Elwynn Goldshire), while a taxi node can sit 10–14 pp outside its town (Lakeshire: Questie town 21.9–28.4 / 44.5–49.0 vs taxi-node projection 25.3 / 59.0 — the flight master is outside the town). Label them "approximate"; never present them as world yards or in-game markers.
- Coverage gaps are rendered: NPCs with no spawn rows 2,161 of 10,119; objects 1,712 of 6,645; the 648 quests with no objective text; quest-sort zones (983 quests, 29 negative IDs) have no map.
- Multi-zone spawns: show every `(zone → UiMap)` layer in one view only if all map to the same UiMap; otherwise focus the requested zone and list other zones as text ("also spawns in zone 33 — open map").
- Zone 1585 (world NPCs/objects reference it; absent from AreaTable) → explicit `area_not_in_client_table` state (`QUEST-SLICE-BRIEF` precedent).

### 2.3 `area` — what is here (zone + level band)

**Example asks:** "what can I do at 24 in Redridge?", "what's in Redridge at 20–30?", "what quests are in Westfall?"

**Payload (shape)**: `view.type = "area"`

```json
{"schema": 1, "type": "area",
 "zone": {"area_id": 44, "name": "Redridge Mountains", "uimap_id": 1433},
 "level_band": {"min": 24, "max": 24, "requested": "24"},
 "histogram": {"unit": "quests", "bins": [{"label": "14-17", "count": 0}, "…"]},
 "rows": [{"id": 0, "title": "…", "level": 0, "giver": {"kind": "npc", "id": 0}, "objective_text": "…"}],
 "shown": 0, "total": 0,
 "provenance": ["world:questie 5a68449a (target 1.60.1.69893)", "client:AreaTable 1.60.1.71542"],
 "gaps": ["side/faction not in world v2", "objective_text missing for N of M"],
 "alt": "Redridge Mountains: N quests at level 24 in a 14–27 band.",
 "table": ["…"]}
```

**Graphic:** server-rendered SVG bar histogram (quests per level band) + the table/list; optional zone map with no pins (or giver pins) once map v0 lands.

**Data:** world v2 `quests` (4,244; zone 44 = 36 quests, levels 14–27, avg 19.6; zone 12 = 36, levels 1–11) + `AreaTable.AreaName_lang`; quest givers/finishers; objective text with the 648-null gap stated. **No side/faction column exists in world v2** — do not show "Alliance/Horde" until Polestar (`world:polestar`) supplies it. `AreaTable.ExplorationLevel` is **not** a zone level band (only 706 rows > 0; 0 for Elwynn/Redridge/Duskwood) — never use it as one. Overlap rule: quests whose `level` ∈ band (inclusive); unknown-level quests are reported as "N quests without a level" rather than dropped silently.

**Honest limits:** world layer is 4,244 quests at pin 69893 (client `QuestV2` 6,715 IDs, no text); 36 quests in Redridge ≠ every quest that touches Redridge; level bands are Questie levels, not client data.

### 2.4 `route` — a travel line (`view.type = "route"`, v1 = flight/taxi only)

**Example asks:** "how do I get from Stormwind to Ironforge", "flight path from Ironforge to Stormwind", "is there a taxi from Stormwind to Orgrimmar" (→ honest no-route answer).

**What the client tables give (measured):** `TaxiNodes` 101 (51 EK / 47 Kalimdor / 2 on map 30 / 1 on 2991); `TaxiPath` 328 directed edges (87 distinct from-nodes, 83 to-nodes; **14 rows reference TaxiNodes IDs that do not exist**); `TaxiPathNode` 10,965 nodes with world x/y/z (max 230 nodes per path); `Delay` is non-zero on **29 of 10,965** nodes only → **no flight duration in the client tables**; `Cost` is currency (path 13 SW→IF = 50, path 12 IF→SW = 50). Stormwind↔Ironforge is a direct pair: path 13 (2→6) 62 nodes, 7,757.3 yd 3-D; path 12 (6→2) 68 nodes, 6,310.3 yd. The directed graph is fragmented: directed reachability from Stormwind (node 2) = **18 of 101 nodes**; Orgrimmar (23) is **not reachable**; 11 nodes have no path at all; undirected components are 37 / 23 / 19 / 4 + 18 isolated nodes. So route answers must be honest: a taxi route is only claimed when an edge path exists.

**Payload (shape):**

```json
{"schema": 1, "type": "route", "mode": "flight",
 "uimap": {"id": 1415, "name": "Eastern Kingdoms", "art": {"kind": "client_sidecar", "key": "1415", "width": 1024, "height": 768, "build": "1.60.1.71542"}},
 "from": {"taxi_node": 2, "name": "Stormwind, Elwynn", "x": 26.2, "y": 77.6},
 "to":   {"taxi_node": 6, "name": "Ironforge, Dun Morogh", "x": 32.3, "y": 65.1},
 "legs": [{"path_id": 13, "from_node": 2, "to_node": 6, "cost": 50,
           "node_count": 62, "length_yards_3d": 7757.3,
           "points": [[26.2, 77.6], "… 62 projected points …"]}],
 "provenance": ["route: client:TaxiNodes/TaxiPath/TaxiPathNode 1.60.1.71542",
                "art: client 1.60.1.71542 (display-only)"],
 "gaps": ["flight time not in client tables (Delay non-zero on 29/10,965 TaxiPathNode rows)",
          "cost is currency (50), not time"],
 "alt": "Flight route on the Eastern Kingdoms map: Stormwind to Ironforge, 1 leg, 62 path points.",
 "table": [{"leg": 1, "from": "Stormwind, Elwynn", "to": "Ironforge, Dun Morogh", "path_id": 13, "cost": 50}],
 "truncated": false}
```

**Rendering rule:** project each `TaxiPathNode` world point into the view's UiMap with the §0 frame. A route whose nodes span one continent uses that continent's art (UiMap 1415 Eastern Kingdoms, 1414 Kalimdor — both 4×3 tile maps). Cross-continent routes (and routes touching instance maps with no art) → no route in v1; the answer states the taxi graph has no connecting path. The **Azeroth root map (UiMap 947)** has two assignments with non-trivial `UiMin/UiMax` sub-rects (`OrderIndex` 0 and 1; all other UiMaps are 0..1) and its art 2141 is 4×3 tiles — how world→947 sub-rects map is **to verify**; do not rely on 947 for v1.

**Honest limits:** taxi topology only; no timetable; no walk time; no portals; no boats/zeppelins (v3, §6). `TaxiNodes` includes non-playable nodes (e.g. "Programmer Isle"); route results should mark nodes that have no path. Taxi graph gaps vs a live client are **to verify** (could be Forever's network, could be export residue — the answer never claims completeness beyond the tables).

### 2.5 `chain` — quest prereq DAG as SVG (`view.type = "chain"`)

**Example asks:** "what chain leads to The Legend of Stalvan?", "what comes before quest 66?", "what's after quest 5?" → no chain in the data → explicit gap.

**Data:** world v2 `quest_relations` **6,447 rows, 11 types**: `pre_quest_single` 2,438; `next_in_chain` 1,931; `exclusive_to` 1,157; `breadcrumb` 220; `breadcrumb_for` 215; `in_group_with` 198; `pre_quest_group` 178; `child_quest` 43; `parent_quest` 41; `available_until_completed` 20; `available_starting_with` 6. Measured chain: *The Legend of Stalvan* (Duskwood, level 28) is a 13-quest `next_in_chain` walk from quest 66 (66→67→68→69→70→72→74→75→…). v1 uses `pre_quest_single` + `pre_quest_group` + `next_in_chain` as solid edges, `breadcrumb`/`breadcrumb_for` as dashed optional edges; excludes `exclusive_to`/`in_group_with` (shown as notes, not graph edges).

**Payload (shape):**

```json
{"schema": 1, "type": "chain",
 "focus_quest": {"id": 66, "title": "The Legend of Stalvan", "level": 28, "zone": 10},
 "nodes": [{"id": 66, "title": "The Legend of Stalvan", "level": 28, "zone": 10, "col": 0, "row": 0}],
 "edges": [{"from": 66, "to": 67, "relation": "next_in_chain", "style": "solid"}],
 "has_cycle": false, "truncated": false, "shown": 1, "total": 1,
 "provenance": ["chain: world:questie 5a68449a (target 1.60.1.69893) quest_relations"],
 "gaps": ["static QuestieDB relation layer only; dynamic faction-dependent layers are skipped in v2"],
 "alt": "Quest chain of 13 quests: …",
 "table": [{"id": 66, "title": "The Legend of Stalvan", "level": 28, "next": [67]}]}
```

**Layout & rendering:** layered DAG (longest-path layering; within a layer sort by quest ID → deterministic); server-rendered SVG; nodes are rounded rectangles with title (ellipsis) + level, linking to `/quests/{id}`; focus node highlighted; cycle-safe (if relations loop — possible in the raw data — break the back-edge, render it dashed and set `has_cycle: true`; unit-test with a synthetic fixture). 390px: horizontal scroll inside the figure **is not allowed** — collapse to a vertical ordered list (still SVG/HTML) below 520px; the table is always present.

**Honest limits:** relations are sparse and incomplete for Forever-new quests; dynamic providers were skipped in v2 (`docs/evidence/WORLD-LAYER-SPIKE-V2.md`); chain edges are not verified "requires" (QuestieDB `pre_quest_*` semantics). Polestar `quest_prereq` (4,684 rows, mode all/any) can become a second layer later, never merged silently.

---

## 3. Zone pages and quest pages

### 3.1 What sits on a zone page map (v0 → v1)

Target page `/zones/{areaId}` (the zone page card `t_3d898332` is a prerequisite; this brief only defines the map section added on top).

- **Figure:** the zone map (art from sidecar) with an SVG overlay in the art's pixel/viewBox space (pins are circles/letters drawn in pixels so they do not stretch with the image). Caption line: `art: client 1.60.1.71542 (display-only)` + per-layer pin provenance. Fallback caption when sidecar absent: `map art unavailable — schematic grid`.
- **Pin layers (v0, from data that exists):**
  - `givers` — quest givers for this zone's quests: for Redridge (44): 36 quests → 20 distinct givers, **15 with spawn points in zone 44** (15 points); 19 finishers, **14 with spawn points in zone 44** (14 points). Pins for the givers/finishers without spawns are **not drawn** and counted in a "5 givers have no spawn coordinates" note.
  - `flight-masters` — `TaxiNodes` inside the zone's world box (Redridge: node 5 "Lakeshire, Redridge" → (25.3, 59.0)).
  - `pois` — `AreaPOI` only where the row resolves to the zone (177 of 372 rows have `AreaID>0`; **none for Redridge/Duskwood/Elwynn** — the layer is absent there and the chip says "no named POIs in client table").
  - optional `quest-objectives` — kill targets reachable from `quests.objectives` of this zone's quests.
- **Filter chips (no JS):** plain links / checkboxes submitted with GET (`?pins=givers,flight`, multi-value) → SSR re-render. Chips display their counts: `Quest givers 15`, `Flight master 1`, `POIs 0 (none in table)`. Active chips are `aria-pressed`; no chip ever claims a layer with zero data.
- **Deep links:** `?focus=npc-288` (or `?pin=...`) highlights + anchors the pin; every pin is also a real link to its record (`/npcs/288`) and every table row links to the same anchor. Hashes/query are stable (entity kind + id).
- **Adjacent data:** the map section never hides the existing counts/reverse lists; the map is the hero of the page.

### 3.2 Quest page map section

`/quests/{id}` (live today; `_quest_html` in `toolkit/notthott/server.py`) gains a "Where" block:

- Zone resolution: `quests.zone` positive → `AreaTable` → `UiMapAssignment.AreaID` (or parent chain for subzones like 9 → 12 → 1429). Negative zones (29 QuestSort IDs, 983 quests) → **no map**, explicit "quest-sort category, not a place". Unknown zone 1585 → `area_not_in_client_table`.
- Pins: giver NPC(s) spawned in the zone; finisher NPC(s); kill targets decoded from `objectives` when decodable (quest 9 → Harvest Watcher 114 with 35 spawns; quest 6 → id 182, but **NPC 182 has no row in world `npcs`** → no pin, explicit "target NPC 182 is not in the world layer"). Tag each pin: `giver`, `finisher`, `target`, and its provenance.
- If the quest's giver/finisher has no spawn row in that zone → say so ("giver NPC 823 has no spawn coordinates in zone 9; 1 spawn point in zone 12" — NPC 823's spawn key is 12; the quest zone is the subzone 9).

### 3.3 Mobile 390px, SSR-first

- **SSR SVG/HTML, zero required JS.** The map is `<figure><img src="/map-art/…" width height alt><svg viewBox="0 0 1024 768" role="img" aria-label="…">…</svg></figure>`; the SVG is server-rendered; the table sits under it. JS-off parity is an acceptance test (snapshot HTML at 390 and 1440).
- 390px: figure width = viewport − padding; pins scale via viewBox (circles use `vector-effect: non-scaling-stroke`); labels are hidden under a pin threshold and shown in the table; touch targets for pin links ≥ 24px; no horizontal page scroll; no hover-only information.
- Accessibility: the SVG is `role="img"` with `aria-label` = `alt`; pins that are links use `<a><title>` + the table; keyboard focus visible (`outline`); color is not the only layer cue (shape: ● giver, ◆ finisher, ▲ target, ✈ flight master); text floor 11px.

### 3.4 Interactive pan/zoom later — recommendation: own vanilla JS (not Leaflet)

v1 adds an inline, dependency-free script (≈3–5 KB, same file pattern as the existing omnibar JS in `server.py`):

- CSS `transform` on a wrapper; pointer events for drag; wheel + pinch zoom (clamped 1×–4×); double-tap; `+`/`−`/arrows/Home when the map has keyboard focus; `aria-live` announcement of the zoom level.
- Deep-link state stays in the URL query (`?focus=…`), not JS-only state.
- Why not vendored **Leaflet (BSD-2)**: a zone map is **one fixed-aspect raster** (1024×768) — there is no slippy-tile pyramid, no CRS, no geographic layers; Leaflet costs ~145 KB JS+CSS plus `L.CRS.Simple` glue and a new third-party notice, and its marker APIs want DOM markers we already render as SVG. Revisit Leaflet only if we ship a seamless multi-zone world map with deep zoom (v3/v4). (World-of-MapCraft — the slippy-tile Forever site — has **no LICENSE file** and is method-reference only; do not copy its code.)
- If the map art is unavailable, interactivity is disabled (schematic fallback has no zoom).

---

## 4. Zone map art plan

### 4.1 Feasibility — verified this session (see Appendix D)

- **Everything needed is already resolvable from the export + local CASC.** 60/60 UiMaps have `UiMapXMapArt` + `UiMapAssignment`; the 60 arts use 687 `UiMapArtTile` rows; all **687 base-tile FileDataIDs** and all **1,714 distinct `WorldMapOverlayTile` FileDataIDs** resolved from the local CASC (build 1.60.1.71542, product `wowf`) and decoded to PNG with the existing `/home/ian/notthott-icons/nicextract` (no new decoder, no CASC install, no wago call needed). Scratch output: 94 MB base PNGs + 239 MB overlay PNGs in `/home/ian/.hermes/profiles/fry/cache/scratch/mapart-probe/` (throw-away).
- **Tile geometry:** `UiMapArtStyleID` 1 (53 of the 60 UiMap arts): layer 1002×668, tile 256×256, grid 4 cols × 3 rows = 1024×768 (measured: every zone art has 12 tiles, rows 0–2, cols 0–3). Style 4 (3 maps: Eastern Kingdoms 1463, Kalimdor 1464, Zephras Isle root 2665): 512×512 layer, 1 tile of 512×512.
- **Composition look (seen with vision):** base tiles stitch cleanly at RowIndex/ColIndex into a coherent map (Redridge, Elwynn, Duskwood, Stormwind, Burning Steppes checked). Base art = parchment + mountains/rivers + **neighbouring-zone labels**; town/landmark drawings and labels are overlay patches (`WorldMapOverlay` 1,081 rows; 1,073 have tiles; Redridge: 11 overlays / 44 tiles; e.g. overlay 364 "Lakeshire" = 430×218 patch at `OffsetX=0, OffsetY=187`, hit-rect 94–334 × 263–342; patch tiles 7939724–25). Sizes: stitched base PNG Redridge 928 KB, Stormwind 985 KB (1024×768).
- **Extraction cost:** one `nicextract` invocation per set (resolves all FDIDs, then decodes) did 687 tiles and 1,714 overlay tiles in a single pass each on this box (seconds to a couple of minutes; not a blocker).
- **To verify in the spike (`t_00336dc1`):** exact scale/crop between the 1024×768 tile canvas and the declared 1002×668 layer (pins are in % so they follow the layer; the raster may need a 1002×668 resize or the percentages drawn against 1024×768 — test with the Lakeshire overlay offset); overlay draw order & any opacity/blend; whether overlay compositing is clean for all 53 zones (some may be fine, some ugly).

### 4.2 Sidecar layout (outside the repo, never committed)

```
/home/ian/notthott-maps/            # owner-approved sidecar root (outside the repo)
  zone/<uimapId>.png                # 1024×768 composite (base, or base+overlays once verified)
  zone/<uimapId>.webp               # optional optimised copy (see performance)
  manifest.json                     # build-pinned, per-map provenance
  overlays/<uimapId>/<overlayId>.png  # only if overlay composition is adopted
```

`manifest.json` (schema 1):

```json
{
  "schema": 1,
  "product": "wowf", "build": "1.60.1.71542", "locale": "enUS",
  "source": "local CASC (read-only)", "extracted_at": "2026-12-22T…Z",
  "display_only": true,
  "notice": "Client artwork is Blizzard's; display-only under docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md; never in the repo; no downloads/asset packs.",
  "zones": {
    "1433": {
      "name": "Redridge Mountains", "uimap": 1433, "uimapart": 2121, "art_style": 1,
      "layer": [1002, 668], "canvas": [1024, 768], "grid": [4, 3],
      "tiles": [{"row": 0, "col": 0, "fdid": 7939730, "sha256": "…"}],
      "overlays": [{"overlay_id": 364, "fdid": [7939724, 7939725], "offset": [0, 187], "size": [430, 218]}],
      "file": "zone/1433.png", "sha256": "…", "bytes": 928069
    }
  }
}
```

- **Serving:** follow the icon pattern — the built-in server already serves `<icons_dir>/<fdid>.png` same-origin at `/icons/` via `--icons-dir` (`toolkit/notthott/server.py`). Add `--map-art-dir` → `/map-art/` (same-origin, read-only static, `Cache-Control` long + content hash in filename or query). If the flag is absent/missing file → schematic fallback (§4.4). The separate `:8125` icon sidecar stays for sketches only.
- **Build pin:** manifest records `wowf 1.60.1.71542` + product/locale + per-file sha256; the page caption prints `art: client 1.60.1.71542 (display-only)`. A rebuild with a newer client export gets a new manifest (no silent mixes).
- **Never committed:** `.gitignore`/CI check: no `*.png` under `/map-art` or `MAP-ART*` in git; sidecar is outside `/home/ian/projects/notthott`.
- **Sizes/perf:** 1024×768 PNG ≈ 0.93–0.99 MB per zone is fine for a local-hosted demo but heavy for a hosted site; convert to WebP (or AVIF) at q≈80 and keep PNG master — measure (estimate 150–350 KB WebP; **to verify**). `img` gets `width/height` (no CLS), `loading="lazy"` below the fold, `decoding="async"`.

### 4.3 Fallback if extraction/composition is ugly or blocked

1. **Base-art-only** (already clean): render base tiles only, draw our own SVG labels for pins/entities. Caption adds `base map art only — town detail patches not composited`.
2. **Schematic SVG (no art at all):** a `<svg viewBox="0 0 100 100">` grid frame labelled 0–100 % with the same pins/letters + the table; caption `schematic — map art unavailable (display-only client art not served)`. No fake geography, no silhouette invented. (The export holds **no zone boundary polygon**, so a "boundary silhouette" cannot be drawn honestly from current data — the schematic grid is the honest fallback.)
3. **No silent partial rendering:** if the sidecar manifest lacks the UiMap, the page says so in the figure caption.

### 4.4 Art boundary (material factual caveat, stated once)

`docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md` §2 currently scopes the accepted risk to **"selected icons/screenshots only; no textures, models, or broader asset packs."** Zone map art is a **client texture** and therefore outside the written scope as it stands. The owner's 2026-12-22 direction calls for maps "display-only under owner's recorded art-risk acceptance" — the brief recommends the owner **record a one-line scope extension** covering world-map textures (sidecar only, outside repo, display-only, no downloads/asset packs, pause on takedown) before art ships. This is a recording decision, not a legal gate; no re-litigation.

### 4.5 Reference implementations (method, not fork)

- **openmap-world/openmap** — MIT for code/tables (its `LICENSE` excludes Blizzard textures; `OpenMap/Media/Textures/Forever/NOTICE.md`). Forever addon, `Interface: 16001`; 256-px game art tiles; zone baking into 512-px tiles at 16 px/world unit on the world canvas 947 (`C_Map.GetMapRectOnMap(map, 947)`); `tools/map-art/import.py`, `tools/casc/casc.py`, `tools/uimap.py`. **Build pin 1.60.1.70245** (older than our 1.60.1.71542; overrides mention 70888/71346) → wago URLs/CSV ids from OpenMap are not a pin we can copy; our FileDataIDs come from our own 71542 export. Good reference for a future seamless world map; not needed for per-zone maps.
- **iamcal/World-of-MapCraft** — **no LICENSE file** (all rights reserved): read-only method reference. Forever tools read CASC (`Map.db2` FileDataID 1349477; WDT `MAID` 64×64 × 8 FileDataIDs → minimap 512×512 BLPs), pins to build 1.60.1.71346; tiles not committed (uploaded to their own CDN). Do not copy code.
- **HereBeDragons 2.0** — no LICENSE file (license UNVERIFIED); has explicit `WoWForever` `worldMapData` constants and `WORLD_MAP_ID = 947`; forward `x = left − width*x`, `y = top − height*y`. Same transform family as our §0 frame.
- **wago.tools** — `https://wago.tools/api/casc/<fdid>?download&version=1.60.1.71542` served FDIDs 7939730 / 8060547 / 8038833 at HTTP 200, 44,876 bytes, BLP2 (same size as our local file), and also at 1.60.1.70245; no FDID→path listfile endpoint was reachable (FDID paths **to verify / UNVERIFIED**). Not needed while the local CASC works.

---

## 5. Walking routes — what Leffe's maps legitimately add, and why zone/quest maps do not need them

**What exists (verified from Polestar's own docs/NOTICE, 2026-12-22):**
- **Leffe's navigation maps** are **private** (~1 GB `Nav` format 4 folder, never in a repo or release; only people Leffe grants access to). Polestar/Forge use them at build time **with permission**; what ships publicly are **derived numbers only** — `store-leffe-*` walk times / distances / zone per place (no geometry) and baked guide legs, credited "Leffe's navigation maps". The reader is ported under GPL-3.0-or-later. Geometry adds: walkable surfaces/floors/zone + entrance graph, jumps/drops as arcs, **walking line geometry and walking time/distance**; his graph has **no lift edges** (a separate `lifts.json` covers lifts). No public license for the maps themselves → **not redistributable, not usable as our source**.
- **Shortest Path Forever (SPF)** — `cjber/shortest-path-forever`, **GPL-3.0-or-later**; own baked network: 8-yard grid + HPA* + Detour polygons baked from a local Forever client via TrinityCore (63 `Nav/*.lua` files), `RoadCells/RoadEdges` (64-yard cells), `Walks.lua`/`Routes.lua`, plus flights/boats/zeppelins/lifts/tram/portals and modelled walking time. GPL-3.0 data/code — usable only with the licence obligations if we ever embed it.
- **Polestar/Forge own grid** — hybrid: Leffe's map when available, otherwise its own grid; ships derived `store-leffe-*` times, no geometry.

**What walking geometry legitimately adds to a map product:** a **walk line** (polyline from A to B through walkable terrain, portals, lifts, docks) and a **walking time/distance** ("about 6 min on foot"). That only makes sense for a **routed** view ("walk me from Sentinel Hill to Goldshire") and for travel ETAs — i.e. an ask `route` with `mode: "walk"` (v4), or annotated guide overlays ("walk this path"). It is **not** needed to draw pins, zones, quest markers, flight routes, or chains.

**Why zone/quest maps do NOT need them:**
1. Pin placement is absolute: Questie gives zone-percent `[x, y]`; client points project via `UiMapAssignment`. No pathfinding.
2. Quest objectives are sets of pins/givers/finishers, not a path.
3. Taxi route lines come from client `TaxiPathNode` world polylines (v1) — no nav mesh.
4. Leffe's maps are private/undistributable; our v0–v3 map ladder ships with zero dependency on them.
5. Walking geometry is a **router input with licence baggage** (GPL for SPF; private permission for Leffe); adopting it early would couple the map pipeline to a data source we cannot self-host.

**If v4 ever lands:** prefer Polestar's derived store (`store-leffe-*` times/distances — attribution "Leffe's navigation maps", derived only) or SPF's GPL-3.0 network with the notice; never redistribute geometry; never claim "fastest" without a disclosed source and sample.

---

## 6. Phased ladder

Each phase is a card (or two) with checkable acceptance criteria. Every phase keeps: **no JS needed for the baseline**, **art outside git**, **provenance lines**, **390px**, **new ask intents eval-first**.

### v0 — zone map + pins, static SSR

**Scope:** map section on `/zones/{areaId}` (prereq: zone page `t_3d898332`) for the art sidecar + Questie pins; quest page map section on `/quests/{id}`. No JS, no ask changes.
**Prereqs:** art spike `t_00336dc1` (checks the composition & the 1002×668 vs 1024×768 mapping); sidecar populated; zone page live.
**Acceptance criteria (checkable):**
- `/zones/44` returns 200 and contains an `<img>` for `/map-art/…1433…` with `alt` and a server-rendered `<svg>` with pins — exact counts measured: giver pins = 15 (of 20 distinct givers, 5 without spawns counted in the note), finisher pins = 14, flight-master pins = 1 (Lakeshire node 5 at 25.3 %, 59.0 %), total pins 30.
- The pin table has one row per pin (label, kind, id, x %, y %, precision, source); every pin links to its record.
- No client art file exists in `git ls-files`; sidecar manifest pinned `1.60.1.71542`; page caption contains `art: client 1.60.1.71542 (display-only)` and the pin provenance line with `world:questie 5a68449a` + `target 1.60.1.69893`.
- With the sidecar flag unset, the same route returns 200 with the **schematic grid fallback** and caption `map art unavailable`; test snapshot covers both states.
- JS disabled (HTTP fetch only): page has the img/svg/table (no JS-generated content).
- `/quests/5` map block: Duskwood map (UiMap 1431) with 2 pins (giver 288 at 18.38/56.37; finisher 272 at 73.75/43.48) and the text "not a kill objective"; `/quests/9` has 35 target pins (NPC 114, 35 points) + giver 233 (Farmer Saldean, 1 point) in Westfall (UiMap 1436); `/quests/26` (zone −263, a QuestSort id — "A Lesson to Learn") renders "no map: quest-sort category"; zone 1585 renders `area_not_in_client_table`.
- 390px no horizontal overflow; 11px floor; keyboard focus ring on pin links; visible `outline`.
- QA persona task: "find the quest giver X on the Redridge map and name them" passes.

### v1 — interactive map (pan/zoom, chips, deep links)

**Status: v1 DONE — Cards A+B+C all live** (Card B 2026-12-22, commit `c8ce4ab`, QA-UX-ROUND-20 **PASS**; **Card C 2026-12-22, QA-UX-ROUND-24 PASS on deployed `fb281de` at https://notthott.weedlun.me** — NPC/object page spawn mini-maps: pin counts match questie SQL incl. multi-zone corrected note on `/npcs/6740` and `/npcs/68`, honest no-spawn on `/npcs/1` + `/objects/654278`, 1 pin each on `/objects/31-33`, JS-off SSR table, CDP pan/zoom/keyboard, 390px no overflow with ~30px hit targets, detector clean 1440+390, regression routes 200 and v0 anchors intact). Remaining v1 scope: none (`docs/evidence/MAPS-V1-SPIKE.md` §4 satisfied).
**Scope:** inline vanilla JS pan/zoom, layer filter chips (`?pins=`), deep links (`?focus=`), NPC/object page spawn maps, WebP art.
**Acceptance criteria:**
- JS-off snapshot identical to v0 pins/table.
- Chips: `?pins=givers` renders only giver pins; `?pins=givers,flight` both; counts on chips equal pins rendered; zero-data layers render "none in table" not a chip that does nothing.
- Deep link `…?focus=npc-288#pin-npc-288` highlights the pin and the table row; keyboard: Tab reaches the map control; `+`/`-`/arrows change zoom; `aria-live` announces zoom; Escape resets.
- Art budget met: zone WebP ≤ 400 KB (measured; PNG kept as master), no layout shift (width/height present), map first paint within the me-page budget on the LAN demo (measured in browser_exec; record numbers in the card).
- NPC/object pages with spawns show a small map with their spawn pins; records without spawns show the explicit "no spawn points" state.
- 390px pinch/drag works; no page scroll trap (touch-action only on the map).

### v2 — ask views + eval rows (`map_locate`, `route_flight`, `chain`) (+ `area`)

**Ownership:** the `area` view is already carded in `FEATURES.md` §6.3; coordinate pending on it — either run `area` first or include it here as `view.type = "area"`.
**Eval-first rule:** write `toolkit/validation/ask-eval-05.csv` **before** code, with generated expectations from raw SQL (`make_ask_eval.py` pattern): `map_locate` (≥ 8 rows: "where is Jitters", "where is quest 6's giver", "what do I kill for quest 9", "what do I do for quest 5" talk-quest, unknown zone, quest-sort zone, NPC without spawns, ambiguous name), `route_flight` (≥ 6: SW→IF, IF→SW, node pair with multi-leg, Orgrimmar unreachable, unknown place, non-taxi wording clarify), `chain` (≥ 6: Stalvan, quest 66, quest 5 no-chain gap, cycle fixture is unit-test only, unknown quest, "all/any" phrasing clarify), plus ≤ 6 `area` rows if not already covered. **Never edit existing 116 rows** (93 + 9 + 14; the known 92/93 on run-02 is the recorded spell-compare supersession in `ASK-EVAL-RUN-04.md`).
**Acceptance criteria:**
- New rows fail before implementation (red run recorded), pass after (`run_ask_eval.py` exit 0 on the new file; existing files rerun unchanged).
- `/api/v1/ask?q=where+is+Jitters` returns 200 with `view.type = "map"`, `view.mode = "locate"`, `uimap.id = 1431`, 1 point `(18.38, 56.37)`, `precision = "approx"`, and the trace/provenance strings; OpenAPI `AskResult.view` validates (contract tests).
- `/api/v1/ask?q=how+do+I+get+from+Stormwind+to+Ironforge` returns `view.type = "route"`, 1 leg path 13, 62 projected points, cost 50, gap "flight time not in client tables"; "from Stormwind to Orgrimmar" returns `status` not_found/clarify with reason (no taxi route) and `view: null`.
- `/api/v1/ask?q=what+chain+leads+to+The+Legend+of+Stalvan` returns `view.type = "chain"` with the Stalvan walk nodes and edges; no cycles in the fixture; table present.
- `/ask?q=…` HTML renders each view server-side (SVG pins / SVG histogram / SVG polyline / SVG DAG) + its table + alt; **no LLM**; same query twice → byte-identical HTML payload; unit tests for determinism.
- 390px: chain view collapses to a vertical list (no horizontal scroll); route map fits; all tables present; contrast/11px checks pass.
- Caps: a layer with > 120 pins reports `shown`/`total` and "not all pins shown" line (test with a 35-point quest and a synthetic 200-point fixture).

### v3 — travel timetable (boats/zeppelins/tram/lift, flight times)

**Data reality:** client `TransportAnimation` (1,016 rows / 49 TransportIDs) has **positions/timing animation, not timetables**; `TaxiPathNode.Delay` is non-zero on 29/10,965 rows (no usable flight duration); taxi `Cost` is currency. Timetables/flight times must come from a **named layer**: SPF (GPL-3.0, derived) or EG Link `flights` (518 rows, CC BY 4.0, exact build 1.60.1.71542 — `docs/evidence/DEEP-SPIKE-EG-LINK.md`) or Polestar derived times — **wait-for-data**.
**Acceptance criteria (when data exists):** route view gains `mode: "mixed"` with boat/zeppelin/tram legs and a `source` provenance per leg; no ETA without a source; no "fastest" claim; multi-leg itinerary table; tests for missing timetable → honest "no schedule in data".

### v4 — walking routes + guide-route overlays (Polestar attribution)

**Scope:** optional `route` with `mode: "walk"` (walk line + walking time/distance) and guide overlays, sourced from Polestar's **derived** store (`store-leffe-*`, attributed "Leffe's navigation maps") or SPF with GPL-3.0 notices.
**Acceptance criteria:** rights/attribution text reviewed and recorded (THIRD_PARTY-NOTICES); derived-only (no geometry redistribution); walk line drawn on zone art with "walk time: source" chip and sample caveat; honest refusal for cross-map/instance paths; never used for v0–v3.

---

## 7. Risks and limits

| Risk / limit | What is true (measured) | Mitigation / rule |
| --- | --- | --- |
| **Art boundary** | Current recorded acceptance quotes "icons/screenshots only"; map art is a client texture; art lives in local CASC | Owner records a one-line scope extension (§9); sidecar outside repo; never committed; manifest `display_only`; pause on takedown; no downloads/asset packs; fallback schematic |
| **Coordinate honesty** | Questie `spawns` are zone % (Wowhead-derived, 2 decimals, approximate); town clusters within ~1–2 pp of client AreaPOI, taxi nodes can sit 10–14 pp from town; 89 NPC zone keys mismatch their spawn keys (FEATURES) | `precision: "approx"` on Questie pins, `precision: "client"` on TaxiNodes/AreaPOI/QuestPOIPoint; never print coordinates as yards; pin wording "zone map %, approximate"; tests for known anchors |
| **Rotated frame** | mapX uses world Y, mapY uses world X (inverted); a naive x→x projection silently misplaces every pin | One shared `world_to_uimap()` helper + unit tests: Duskwood Darkshire (74.2, 47.1), Elwynn Goldshire (42.4, 66.6), Stormwind taxi node (71.6, 72.3), Redridge taxi node (25.3, 59.0) |
| **Missing POI/spawn data** | 2,161/10,119 NPCs and 1,712/6,645 objects have no spawn rows; 648 quests lack objective text; `objectives` only 2,613 non-null; AreaPOI 177/372 have AreaID>0 (0 in Redridge/Duskwood/Elwynn); QuestPOIPoint only 22 quests; 14 TaxiPath rows ref missing nodes; 11 TaxiNodes have no path; 32 directed reachability components (SW reaches 18/101) | Every layer shows counts and explicit "none in table"; no invented pins; route answers exist only for connected nodes; "no spawn coordinates" states on quest/NPC/object pages |
| **Build gap** | QuestieDB target 1.60.1.69893 vs client 1.60.1.71542; conversion target bounds match 71542 for all 49 transformed zones (no drift there); Forever-new zones (2482/2521/2548/2652/2665) are outside the conversion table | Keep both builds in every provenance chip; re-measure bounds on any new client export; don't merge layers silently |
| **Performance** | Zone base PNG ≈ 0.93–0.99 MB (1024×768); sidecar 94 MB base + 239 MB overlays (PNG, unoptimised); 687 base tiles; SSR SVG is cheap | Convert to WebP (target ≤ 400 KB; measure), lazy-load, width/height, cache headers, manifest hashes; overlay composition optional |
| **Accessibility / keyboard** | SVG is invisible to screen readers unless labelled; color-only pin kinds fail; hover-only labels fail | `role="img"` + `aria-label` = alt; table equivalent; shape+letter per layer; focusable pin links with `outline`; zoom by keyboard in v1; 11px floor; 390px snapshots |
| **Eval-first for ask** | 116 eval rows exist today, all item/spell; ask changes must extend, never loosen | New `ask-eval-05.csv` written first with SQL-generated expectations; red run then green; existing files rerun unchanged |
| **Overlay composition unknown** | 1,714 overlay tile FDIDs decode, but exact offsets/scale vs 1002×668 layer and draw order are untested | Art spike (`t_00336dc1`) tests Lakeshire overlay on the Redridge base; ship base-only if composition is ugly |
| **Experimental artefact risk** | `UiMapArtTile` has 1,672 rows for 144 arts (only 687 used by the 60 UiMaps); style 4 has a 4th unused art | Only compose arts reachable through `UiMapXMapArt`; ignore the rest |
| **Third-party code** | OpenMap MIT (no Blizzard art); HBD license UNVERIFIED; World-of-MapCraft no LICENSE; SPF GPL-3.0; Leffe private | No code copies from MapCraft; no dependency on HBD; if SPF/Polestar data enters later, follow its licence/attribution (`THIRD_PARTY-NOTICES.md`) |

---

## 8. Out of scope (what this explicitly does NOT do)

- No LLM/freeform generation in any view; no chat-style graphics.
- No seamless stitched world map (OpenMap-style), no minimap, no in-game addon, no drawing/party features.
- No dungeon/cave/underground instance floor maps in v0–v2 (client `Map` 81 / instance maps exist, but the 60 UiMaps here are world zones/cities/continents; dungeon art is a separate spike).
- No zone boundary polygons or silhouettes (not in the export) — only art + pin layers, or the schematic grid.
- No walking router, no walk time, no boat/zeppelin/tram timetable, no portals in v0–v2.
- No new data import (Polestar `world:polestar` is a separate card `t_888fc35f`; EG Link is a separate spike).
- No client-art files in git, no asset pack, no bulk download, no mini-map tiles.
- No Leaflet or other third-party JS in v0/v1.
- No edits to `PLAN.md` from this card.

## 9. Open decisions (owner)

1. **Art scope extension:** record a one-line extension of `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md` to cover world-map textures (sidecar-only, display-only, outside repo, no downloads/asset packs). Required before any art ships; no re-litigation intended.
2. **v0 pin layers:** givers + finishers + flight masters + kill targets only (recommended; all have data), or also `AreaPOI` where present and `TaxiNodes` as a layer, or add Polestar spawns after import (`world:polestar` chip)?
3. **Overlay art:** ship base-only zone art (recommended v0; clean, already verified) or wait for full overlay composition (town/lake patches) if the spike shows it is clean?
4. **Zone level band source:** use Questie quest levels overlap (recommended, with "N quests without level") — confirm we never present `AreaTable.ExplorationLevel` as a zone range.
5. **Chain scope:** solid edges = `pre_quest_single` + `pre_quest_group` + `next_in_chain`; dashed = `breadcrumb`/`breadcrumb_for` — confirm, and whether Polestar `quest_prereq` later appears as a second layer.
6. **WebP conversion:** is a derived WebP copy of the sidecar PNG acceptable (still outside repo, display-only), or PNG only for v0?
7. **Sidecar serving:** same-origin `--map-art-dir` → `/map-art/` (recommended, mirrors `--icons-dir`) vs separate port like the sketch icon sidecar.
8. **Route honesty on missing taxi paths:** for "Stormwind to Orgrimmar" return `not_found` with a "no taxi route in client 1.60.1.71542 tables; boats/zeppelins not in data yet" reason (recommended) vs `clarify` with alternative nodes.
9. **`area` card sequencing:** run `FEATURES.md` §6.3 `area` first (it has no map dependency) or fold it into v2 with the map views?

## 10. Smallest first slice (one card)

**v0 card — "Redridge zone map with quest-giver pins, SSR, art from sidecar".**

- **Builds on:** `/zones/{areaId}` page (card `t_3d898332`) + the art/projection spike (`t_00336dc1`) + sidecar populated for one zone (UiMap 1433, 12 tiles → 1024×768 PNG in `/home/ian/notthott-maps/zone/1433.png` + manifest).
- **Deliverable:** a `map` section on `/zones/44`:
  - server-rendered `<figure>`: `<img src="/map-art/zone/1433.png" width="1024" height="768" alt="…">` + `<svg viewBox="0 0 1024 768">` pins;
  - **30 pins** on Redridge: 15 quest-giver pins (of 20 distinct givers; 5 without spawns counted in the note), 14 finisher pins, 1 flight-master pin (`TaxiNodes` 5 at (25.3, 59.0)); layer chips rendered as plain links `?pins=givers` / `?pins=flight` (SSR, no JS);
  - pin table (label, kind, id, x %, y %, precision, source) with links to `/npcs/{id}`;
  - caption + footer provenance: `art: client 1.60.1.71542 (display-only)` · `pins: world:questie 5a68449a (target 1.60.1.69893) — N spawn points, zone % (approximate)`;
  - schematic fallback when `--map-art-dir` is unset (`map art unavailable`);
  - unit tests (projection anchors, pin counts, fallback snapshot, no-art-in-git) + 390px/1440 snapshots.
- **Done when:** the acceptance criteria in §6 v0 (Redridge subset) pass; QA persona can find and name a quest giver on the map at 390px; no art file is in git; `PLAN.md` untouched.
- **Not in this card:** other zones (a follow-up loop fills the sidecar), quest page map block, JS interactivity, ask views.

---

## Appendix A — Data ledger (measured 2026-12-22)

**Client export `wowf-1.60.1.71542.sqlite`** (1,165 tables, 623 populated):

| Table | Rows | Notes |
| --- | ---: | --- |
| `UiMap` | 60 | types: 1 (Azeroth 947) ×1; 2 (continents 1414, 1415, 1463, 1464) ×4; 3 (zones/cities) ×51 (46 classic 1411–1458 + 5 Forever-new 2482, 2521, 2548, 2652, 2665); 6 (Alterac Valley, Warsong Gulch, Arathi Basin, Darkspear Islands) ×4 |
| `UiMapAssignment` | 61 | 60 UiMaps covered; 947 has 2 rows (`OrderIndex` 0/1 with `UiMin/UiMax` sub-rects) — the only rows with UiMin≠0/UiMax≠1; 54 rows `AreaID>0` (all resolve `AreaTable`), 7 `AreaID=0`; `Region_0..2` min xyz, `Region_3..5` max xyz (z = ±1e6) |
| `UiMapXMapArt` | 60 | 60/60 UiMaps mapped; 57 arts are 4×3 tiles (1024×768), 3 (1463, 1464, 2665) are 1×512×512 |
| `UiMapArt` | 144 | `UiMapArtStyleID` 1 ×140, 4 ×4 |
| `UiMapArtStyleLayer` | 6 | style 1: layer 1002×668, tile 256×256; style 4: 512×512, tile 512×512 |
| `UiMapArtTile` | 1,672 (143 arts) | 687 tiles used by the 60 UiMaps; 687/687 FDIDs decode from local CASC |
| `WorldMapOverlay` | 1,081 | 1,073 have tiles; e.g. Redridge art 2121: 11 overlays / 44 tiles; Lakeshire overlay 364 = 430×218 at Offset (0,187), hit-rect (94–334, 263–342) |
| `WorldMapOverlayTile` | 1,739 | 1,714 distinct FDIDs; 1,714/1,714 decode from local CASC |
| `AreaTable` | 1,421 | 1,421 named; `ExplorationLevel > 0` on 706 only (0 for Elwynn/Redridge/Duskwood — not a level band) |
| `AreaPOI` | 372 | 372 named; `AreaID>0` 177; by continent 0:120, 1:147, 30:73, 37:2, 529:25, 2997:5 |
| `AreaTrigger` | 333 | 206 on continents 0/1 |
| `Map` | 81 | 81 named |
| `TaxiNodes` | 101 | continents: 0:51, 1:47, 30:2, 2991:1 |
| `TaxiPath` | 328 | 87 distinct from, 83 distinct to; 14 rows ref nodes absent from TaxiNodes; 11 nodes have no path |
| `TaxiPathNode` | 10,965 | max 230 nodes/path; `Delay != 0` on 29 rows only; path 13 (SW→IF) 62 nodes / 7,757.3 yd, cost 50; path 12 (IF→SW) 68 nodes / 6,310.3 yd, cost 50 |
| `QuestPOIBlob` | 57 | 22 distinct quests (91564–96921), 5 UiMaps |
| `QuestPOIPoint` | 121 | 57/57 blobs have points; world coords |
| `TransportAnimation` | 1,016 | 49 TransportIDs; 813 non-zero-sequence rows; positions/animation, no timetable |
| `AdventureMapPOI` | 0 | — |

**World layer v2 `world-questie-5a68449a377a-v2.sqlite`** (all rows `target_build 1.60.1.69893`):

| Table | Rows | Notes |
| --- | ---: | --- |
| `quests` | 4,244 | 648 with NULL/empty `objective_text`; `objectives` non-null 2,613; zone 44: 36 quests, levels 14–27; zone 12: 36, 1–11 |
| `npcs` | 10,119 | 7,958 with `spawns` / 61,902 points / 87 keys; 81 distinct `zone` (77 resolve; 0, 1585, 10073, 10074 don't) |
| `objects` | 6,645 | 4,933 with `spawns` / 50,349 points / 88 keys |
| `quest_relations` | 6,447 | pre_quest_single 2,438; next_in_chain 1,931; exclusive_to 1,157; breadcrumb 220; breadcrumb_for 215; in_group_with 198; pre_quest_group 178; child_quest 43; parent_quest 41; available_until_completed 20; available_starting_with 6 |
| `quest_rewards` | 2,978 | 2,139 items / 1,819 quests |
| `related_quests_items` | 238 | — |
| `start_items` | 206 | — |

Zone spawn density: zone 44 → 123 NPC rows / 1,090 pts + 100 objects / 822 pts; zone 10 → 133 / 898 + 93 / 1,312; zone 12 → 210 / 1,819 + 163 / 1,300.
Redridge (44) givers/finishers: 36 quests → 20 distinct givers (15 with spawn keyed 44 → 15 points), 19 finishers (14 with spawns → 14 points).
Worked examples: NPC 288 *Jitters* zone 10 `{"10": [[18.38, 56.37]]}`; NPC 272 *Chef Grual* zone 10 `{"10": [[73.75, 43.48]]}`; NPC 823 *Deputy Willem* zone 12 `[48.17, 42.94]`; NPC 233 *Farmer Saldean* zone 40, 1 point; NPC 114 *Harvest Watcher* zone 40, 35 points; **NPC 182 has no row in world `npcs`** (quest 6's target id); quest 9 `objectives = [[[114]]]`; quest 6 `[[null, null, [[182]]]]`; quest 5 `objectives` empty, objective_text "Speak with Chef Grual."; quest 26 zone −263 (QuestSort); Stalvan `next_in_chain` walk from 66 = 13 quests (66, 67, 68, 69, 70, 72, 74, 75, …).

## Appendix B — World → UiMap frame, worked examples

```
mapX% = (Region_4 − worldY) / (Region_4 − Region_1) × 100
mapY% = (Region_3 − worldX) / (Region_3 − Region_0) × 100
```

| Point | UiMap | Region (minX, minY, maxX, maxY) | Result |
| --- | --- | --- | --- |
| TaxiNode 2 Stormwind (−8832.77, 478.62) | 1453 Stormwind City | (−9154.17, −14.58, −7995.83, 1722.92) | (71.6, 72.3) → Valley of Heroes on art 2146 (seen) |
| AreaPOI 3 Darkshire (−10564.70, −1170.65) | 1431 Duskwood | (−11516.67, −1866.67, −9716.67, 833.33) | (74.2, 47.1); Questie town cluster 72.5–77 / 45–50 |
| AreaPOI 7 Goldshire (−9480.09, 63.52) | 1429 Elwynn Forest | (−10254.17, −1935.42, −7939.58, 1535.42) | (42.4, 66.6); Questie Innkeeper Farley (43.8, 65.8) |
| TaxiNode 5 Lakeshire (−9429.10, −2231.40) | 1433 Redridge Mountains | (−10022.92, −3852.08, −8575.00, −1681.25) | (25.3, 59.0); Questie town 21.9–28.4 / 44.5–49.0 (taxi node outside town) |
| TaxiNode 2 Stormwind on continent | 1415 Eastern Kingdoms | (−16000.00, −19199.90, 16000.00, 7466.60) | (26.2, 77.6) |
| TaxiNode 6 Ironforge on continent | 1415 Eastern Kingdoms | same | (32.3, 65.1) |

Azeroth root 947: two `UiMapAssignment` rows (`OrderIndex` 0: UiMin (0.0399, 0.0855) → UiMax (0.4083, 0.9234), Region x −12800..12266.7, y −9600..6933.3; `OrderIndex` 1: UiMin (0.5505, 0.0994) → UiMax (0.8966, 0.8691), Region x −16000..6933.3, y −7466.7..8000). These two sub-rects and their region boxes do not match the continent UiMap boxes — world→947 mapping is **to verify** before any world-map view.

## Appendix C — External sources (checked 2026-12-22; details in the session's delegation log)

- **openmap-world/openmap** — MIT code/tables; LICENSE excludes Blizzard textures + `art/edits/`; Forever addon `Interface: 16001`; 256-px game tiles; zone bake 512-px tiles at 16 px/world unit on canvas 947 (`C_Map.GetMapRectOnMap(map, 947)`); wago pin `1.60.1.70245` (overrides 70888 / 71346); flights from Taxi* CSV; 23 boat / 10 zeppelin / 7 airship entries; tram/portals UNVERIFIED; 71542 UNVERIFIED in its files.
- **iamcal/World-of-MapCraft** — no LICENSE file (all rights reserved); Forever tools build from wowf 1.60.1.71346; Map.db2 FDID 1349477; WDT MAID 64×64×8 → minimap 512×512; tiles uploaded to `cdn.iamcal.com` (not committed).
- **nevcairiel/HereBeDragons** 2.0 — no LICENSE file (UNVERIFIED); `WoWForever` branch with `worldMapData` constants; `WORLD_MAP_ID = 947`; forward `x = left − width*x`, `y = top − height*y`.
- **wago.tools** — `/api/casc/7939730?download&version=1.60.1.71542` → 200, 44,876 bytes, BLP2 (also 8060547, 8038833, and at 1.60.1.70245); listfile/FDID→path endpoints not reachable → FDID paths UNVERIFIED.
- **Polestar-Guides/polestar** — `forever-db` data tables GPL-3.0-only (per `LICENSE`/`datapackage.json`), CC BY 4.0 only for Polestar's own layer (mechanic/step/note); game's own words excluded; `ui_map` schema 59 rows (left=world y at map left edge, etc.); `spawn` world yards (0.5 yd); no walking geometry in forever-db (see `docs/forge/nav.md`).
- **Shortest Path Forever** — GPL-3.0-or-later; own 8-yard grid + HPA* + Detour baked via TrinityCore; 63 Nav files; RoadCells/RoadEdges; Walks/Routes; walks + flights + boats + zeppelins + lifts + tram + portals; modelled walking time.
- **Leffe's navigation maps** — private (~1 GB, format 4 `Nav`), not in any repo/release; used with permission by Polestar/Forge; only derived `store-leffe-*` walk times/distances/zone ship, credited; no public licence.

## Appendix D — Extraction probe (this session, throw-away scratch)

- Tool: `/home/ian/notthott-icons/nicextract` (Go, `bnema.dev/forever-db/pkg/casc` + `pkg/install`, BLP2 → PNG), install: `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft`.
- Base art: all 687 distinct FDIDs used by the 60 `UiMapXMapArt` arts → **687/687 BLP2** decoded (256×256 DXT1/DXT5); 94 MB PNG.
- Overlays: all 1,714 distinct `WorldMapOverlayTile` FDIDs → **1,714/1,714 BLP2** decoded; 239 MB PNG.
- Stitched samples (4×3 tile grid → 1024×768 PNG): Redridge (art 2121) 928,069 bytes; Stormwind (2146) 985,137 bytes; Elwynn (2153), Duskwood (2152), Burning Steppes (2149) — all coherent and correctly ordered at `RowIndex/ColIndex`. Visual check: Stormwind art shows Harbor / Dwarven District / Cathedral Square / Old Town / Trade District / Mage Quarter / Valley of Heroes; Elwynn art shows the STORMWIND banner + Westfall/Duskwood/Burning Steppes labels; Duskwood art shows Elwynn/Stranglethorn labels; Redridge base art shows the "BURNING STEPPES" neighbour label with no lake/town (overlay patches carry Lakeshire/Lake Everstill — patch 7939724 shows the LAKESHIRE label); Burning Steppes art shows Searing Gorge/Elwynn/Redridge labels.
- Scratch path (not committed): `/home/ian/.hermes/profiles/fry/cache/scratch/mapart-probe/`.
