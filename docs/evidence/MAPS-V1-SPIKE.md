# Maps v1 Spike — zone art coverage, pin-layer readiness, UI contract

**Status:** docs-only readiness spike (no server code changed). Written 2026-12-22
for card `t_0b5529ca`. Spec: `docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md` §3/§4/§6-v1.
Prior evidence carried in, not re-measured: `docs/evidence/MAP-ART-SPIKE.md` (extraction +
1002×668 layer proof) and the brief's Appendix A/D (687/687 base-tile and
1,714/1,714 overlay-tile FDIDs decode from the local CASC).

**Headline:** v0 already ships (SSR zone map, `?pins=` chips, schematic
fallback). Maps v1 is *not* blocked on pin data — every requested layer has a
live source covering all top-20 zones. It **is** blocked on art: only
**2 of the top-20 zones** (and 8 of 114 record zones) resolve to art actually
present in the sidecar, while the export proves art is *extractable* for all
60 UiMaps. One v0 defect must ride along with v1: flight-master zone
attribution by region-box projection overcounts badly.

## Pins used

| Layer | Pin |
| --- | --- |
| client export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (wowf 1.60.1.71542, enUS) |
| world layer v2 | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (QuestieDB `5a68449a377a…`, target 1.60.1.69893) |
| annot layer | `/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite` (`dungeon_entrance_pins`, 42 rows) |
| eglink layer | `/home/ian/notthott-data/world-eglink-36695d33.sqlite` (`vendors`, 68 rows) |
| art sidecar | `/home/ian/notthott-maps/` (read via `server._map_art_file`: `zone/art/<id>.png`, then `zone/<id>.png`, then `<id>.png`, under `--map-art-dir`) |
| probe (private, never in git) | `/home/ian/notthott-maps/probe_maps_v1.py` → `probe_maps_v1.json` (re-runnable; this doc's numbers come from it) |

Method notes: zone→UiMap resolution mirrors `zone_map.resolve_zone`
(parent-area chain, then `UiMapAssignment.AreaID`). "Zones with records" =
union of world `quests.zone > 0`, `npcs.spawns` keys, `objects.spawns` keys.
Volume ranking = quests in zone + distinct NPCs with a spawn keyed to the
zone + distinct objects with a spawn keyed to the zone (entity counts; point
counts are shown alongside so the ranking can be re-cut by points).

## 1. Zone art coverage

### 1.1 Extractable vs present — the gap is extraction, not data

| Quantity | Count |
| --- | ---: |
| `AreaTable` rows | 1,421 |
| Areas resolving to a UiMap (parent chain) | 1,066 |
| Direct `UiMapAssignment` rows with `AreaID > 0` | 54 |
| `UiMap` rows | 60 |
| UiMaps with a `UiMapXMapArt` row | 60/60 |
| UiMaps with a `UiMapAssignment` | 60/60 |
| **PNGs present in sidecar (`zone/art/`)** | **8** |
| Manifest rows (`manifest.json`, build-pinned 1.60.1.71542) | 8 |
| WebP copies in sidecar | 0 |

The 8 sidecar files are UiMaps 1415 (Eastern Kingdoms continent), 1429
Elwynn Forest, 1431 Duskwood, 1433 Redridge Mountains, 1436 Westfall, 1453
Stormwind City, 1459 Alterac Valley (BG), 1463 (EK system map, 512²). So
zone-visible art today covers **5 named zones** (Elwynn, Duskwood, Redridge,
Westfall, Stormwind City) plus continent/BG/system maps. PNG sizes:
341 KB–1.15 MB each (≈1.09 MB avg for the seven style-1 arts) — the brief's
v1 budget (WebP ≤ 400 KB) is unmet and unmeasured; no WebP exists yet.

### 1.2 Record zones vs art

| Quantity | Count |
| --- | ---: |
| Zones with records (union, >0) | 114 |
| — via `quests.zone > 0` | 90 |
| — via `npcs.spawns` keys | 87 |
| — via `objects.spawns` keys | 88 |
| Of the 114: resolve to a UiMap | 67 |
| Of the 114: sidecar art present for that UiMap | **8** |
| Of the 114: no UiMapAssignment (honest `no_uimap` state) | 31 |
| Of the 114: absent from `AreaTable` (`area_not_in_client_table`) | 16 |

The 8 record zones with art: 9 Northshire Valley and 24 Northshire Abbey
(both → Elwynn 1429 via parent), 10 Duskwood, 12 Elwynn Forest,
40 Westfall, 44 Redridge Mountains, 1519 Stormwind City,
2597 Alterac Valley. The 31 `no_uimap` zones (25, 209, 491, 717–722, 796,
1176, 1337, 1417, 1477, 1581, 1583, 1584, 1977, 2017, 2057, 2100, 2159, 2257,
2437, 2557, 2677, 2717, 2917, 2918, 3428, 3429, 3456) and the 16 not-in-
AreaTable zones (1585, 10007–10032 range, 10073, 10074, 10089) can never get
zone art from this export — v1 must keep their explicit states, not blanks.
Additionally 983 quests carry negative (QuestSort) zones and have no map
by definition.

### 1.3 Top 20 zones by volume — art and pins

`Q` quests · `NPCe/NPCp` distinct NPCs / points · `OBJe/OBJp` distinct
objects / points · `Vol` = Q+NPCe+OBJe · pin columns are **point counts**
under today's v0 collection rules (`flight` = v0 region-box projection,
see §2.3 before trusting it).

| # | Zone | Name | UiMap | Art | Q | NPCe | NPCp | OBJe | OBJp | Vol | Giver pins | Ender pins | Flight (v0) | Dungeon | POI | Innk. | Vend. |
| ---: | ---: | --- | ---: | :---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 17 | The Barrens | 1413 | — | 98 | 337 | 3,626 | 332 | 2,246 | 767 | 30 | 28 | 33 ⚠ | 3 | 0 | 3 | 0 |
| 2 | 1637 | Orgrimmar | 1454 | — | 85 | 233 | 341 | 435 | 937 | 753 | 20 | 16 | 1 | 1 | 0 | 1 | 9 |
| 3 | 1519 | Stormwind City | 1453 | **yes** | 77 | 295 | 399 | 271 | 892 | 643 | 34 | 29 | 3 ⚠ | 1 | 0 | 1 | 4 |
| 4 | 1537 | Ironforge | 1455 | — | 80 | 216 | 275 | 313 | 916 | 609 | 23 | 15 | 1 | 0 | 0 | 1 | 7 |
| 5 | 33 | Stranglethorn Vale | 1434 | — | 112 | 285 | 2,098 | 211 | 2,399 | 608 | 40 | 39 | 5 | 1 | 0 | 2 | 5 |
| 6 | 331 | Ashenvale | 1440 | — | 67 | 238 | 1,979 | 205 | 1,188 | 510 | 31 | 29 | 13 ⚠ | 1 | 0 | 2 | 0 |
| 7 | 139 | Eastern Plaguelands | 1423 | — | 109 | 177 | 2,095 | 144 | 1,452 | 430 | 23 | 25 | 13 ⚠ | 1 | 27 | 0 | 4 |
| 8 | 1497 | Undercity | 1458 | — | 27 | 216 | 325 | 177 | 713 | 420 | 14 | 11 | 1 | 0 | 0 | 1 | 15 |
| 9 | 357 | Feralas | 1444 | — | 78 | 184 | 1,739 | 154 | 612 | 416 | 22 | 24 | 14 ⚠ | 1 | 0 | 2 | 0 |
| 10 | 12 | Elwynn Forest | 1429 | **yes** | 36 | 210 | 1,819 | 163 | 1,300 | 409 | 17 | 16 | 3 ⚠ | 0 | 0 | 1 | 3 |
| 11 | 405 | Desolace | 1443 | — | 57 | 195 | 1,780 | 150 | 712 | 402 | 26 | 19 | 6 | 1 | 0 | 2 | 0 |
| 12 | 1 | Dun Morogh | 1426 | — | 31 | 190 | 1,546 | 178 | 997 | 399 | 18 | 18 | 18 ⚠ | 1 | 0 | 1 | 0 |
| 13 | 85 | Tirisfal Glades | 1420 | — | 35 | 198 | 1,874 | 151 | 913 | 384 | 13 | 14 | 7 | 1 | 0 | 1 | 0 |
| 14 | 267 | Hillsbrad Foothills | 1424 | — | 52 | 162 | 1,197 | 169 | 1,248 | 383 | 17 | 17 | 10 ⚠ | 0 | 0 | 2 | 0 |
| 15 | 15 | Dustwallow Marsh | 1445 | — | 54 | 185 | 2,775 | 142 | 433 | 381 | 21 | 18 | 9 | 1 | 0 | 1 | 0 |
| 16 | 11 | Wetlands | 1437 | — | 40 | 169 | 1,446 | 156 | 1,807 | 365 | 19 | 15 | 7 | 0 | 0 | 1 | 0 |
| 17 | 14 | Durotar | 1411 | — | 31 | 171 | 1,708 | 159 | 1,430 | 361 | 15 | 14 | 9 ⚠ | 0 | 0 | 1 | 0 |
| 18 | 148 | Darkshore | 1439 | — | 72 | 150 | 1,751 | 136 | 900 | 358 | 23 | 18 | 10 ⚠ | 0 | 0 | 1 | 0 |
| 19 | 1377 | Silithus | 1451 | — | 119 | 147 | 1,684 | 92 | 460 | 358 | 26 | 27 | 2 | 1 | 0 | 0 | 0 |
| 20 | 1638 | Thunder Bluff | 1456 | — | 35 | 152 | 186 | 161 | 593 | 348 | 14 | 12 | 2 ⚠ | 0 | 0 | 1 | 8 |

**Only 2 of 20 have art.** The other 18 render today's schematic grid, which
is honest but is not maps v1. Extraction cost is not the blocker: the brief
probe decoded all 687 base + 1,714 overlay FDIDs in seconds-to-minutes with
the existing `nicextract`; the art spike's stitch/crop/composite recipe is
proven on 7 zones. What remains is running that recipe for the other
52 UiMaps (overlay compositing beyond the 38 proven overlays is the known
unknown — see `docs/evidence/MAP-ART-SPIKE.md` §4).

## 2. Pin layers available today

### 2.1 Layer inventory (measured)

"Zones ≥1" = record zones (of the 114 in §1.2) with at least one pin under
the stated rule. Dungeon coverage is counted per distinct UiMap assigned.

| Layer | Backing table + rule | Rows | Zones ≥1 | Top-20 ≥1 | In v0 today? |
| --- | --- | ---: | ---: | ---: | :-: |
| Quest givers | world `quests.giver_npcs` → `npcs.spawns[zone]` (zone-%) | 4,244 quests | 57 | **20/20** | yes (`givers`) |
| Quest enders | world `quests.finisher_npcs` → `npcs.spawns[zone]` | 4,244 quests | 56 | **20/20** | **no — gap** |
| NPC spawns (all) | world `npcs.spawns` keyed by zone | 10,119 NPCs | 87 | **20/20** | no (per-record only via guide) |
| Object spawns (all) | world `objects.spawns` keyed by zone | 6,645 objects | 88 | **20/20** | no |
| Flight masters | client `TaxiNodes.Pos_0/Pos_1` projected via `UiMapAssignment.Region` | 101 nodes | 66 ⚠ | 20/20 ⚠ | yes (`flight-masters`) |
| Dungeon entrances | annot `dungeon_entrance_pins` by `ui_map_id` | 42 pins | 22 UiMaps | 12/20 | yes (`dungeon-entrances`) |
| Named POIs | client `AreaPOI WHERE AreaID>0` → projected | 177 rows | 111 | 1/20 | yes (`pois`) |
| Innkeepers | world `npcs` name ≈ "innkeeper" + `spawns[zone]` | 42 NPCs | 34 | 18/20 | yes (`services`, shared) |
| Vendors | eglink `vendors.positions_json` (`uiMap` match) | 68 rows | 20 UiMaps | 8/20 | yes (`services`, shared) |

Findings that shape v1 scope:

- **Enders are data-ready but unbuilt.** `finisher_npcs` mirrors givers
  almost exactly (20/20 top zones, 11–39 pins each) yet `zone_map.LAYER_IDS`
  has no enders layer — v0 shows givers only. v1 should add it (its own
  chip, own shape/letter, same approx provenance); the quest-guide parity
  check (giver ≠ finisher for talk quests, e.g. quest 5) depends on it.
- **All-NPC / all-object spawn layers are not zone-page layers.** At
  186–3,626 NPC points and 433–2,399 object points per top-20 zone they
  blow past the 120-pin map cap and would bury the curated layers. Their
  v1 home is the *per-record* mini-map (brief §6-v1: NPC/object pages),
  where one entity's points are bounded. Do not add them as zone chips.
- **Dungeon entrances are thin but real:** 42 pins over 22 UiMaps, 12/20
  top zones ≥1. The other 8 must render the existing explicit
  "no dungeon entrances recorded for this UiMap" note, never an empty chip.
- **POIs are mostly absent where it matters:** only Eastern Plaguelands
  (27) of the top 20 has any; globally 111 zones have ≥1 but the layer is
  legitimately empty for most famous zones. Keep the "none in table" state.
- Flight masters: data **exists** (101 `TaxiNodes`, 88 with a
  `"<place>, <zone>"` name suffix) — but attribution is the problem, next.

### 2.2 The flight-master defect (measured, must fix in v1)

v0 (`zone_map._flight_pins`) projects every `TaxiNodes` point through the
zone's `UiMapAssignment.Region` rectangle and keeps % in 0–100. Region
rectangles overlap and span both continents' coordinate ranges, so this is
**not** zone attribution:

- The Barrens (17) "collects" 33 nodes including Ironforge, Undercity,
  Southshore and Dun Baldar — Eastern Kingdoms nodes in a Kalimdor zone's
  rectangle; Dun Morogh (1) collects 18 including Cenarion Hold (Silithus)
  and Freewind Post (Thousand Needles). Elwynn (12) and Stormwind City
  (1519) collect the identical 3 nodes (Northshire Abbey, Stormwind,
  "Generic, World target").
- Adding the cheap continent filter (`TaxiNodes.ContinentID` ==
  `UiMapAssignment.MapID`) cuts the false positives but does not cure them:
  Barrens 33→14 (still includes Thunder Bluff), Dun Morogh 18→8, Darkshore
  10 (includes Moonglade/Nighthaven). A smallest-containing-rectangle
  single-owner rule also fails (it assigns Crossroads to Durotar).
  Rectangles are not polygons; no rectangle rule is honest zone membership.

v1 requirement (pick one, record the choice on the card): **(a)** keep
projection but filter by continent and label the layer honestly —
"TaxiNodes projecting inside this UiMap's region (client 1.60.1.71542)" —
or **(b)** assign by the node's `Name_lang` suffix resolved against
`AreaTable.AreaName_lang` (88/101 nodes parse; the 13 without a suffix —
transport/generic/quest-path nodes — are excluded and counted in a note).
Either way the acceptance check is a named-node assertion, e.g. Barrens
must not list Ironforge, and Stormwind City must not also appear on
Elwynn's map under (b). World-layer NPC names do not rescue this:
"gryphon" matches only 15 NPCs, mostly not flight masters.

## 3. UI contract for v1

Baseline is v0 as shipped in `toolkit/notthott/zone_map.py` +
`server.py` (`/zones/{id}`, `--map-art-dir` → `/map-art/{uimapId}.png`).
v1 is an enhancement layer on that baseline; nothing below may regress it.

### 3.1 Pan/zoom (new, JS-only enhancement)

- Own vanilla JS inline in the served page (brief §3.4: no Leaflet — one
  fixed-aspect raster, no tile pyramid, no CRS; ~3–5 KB target, same
  pattern as the existing omnibar/embed scripts). No external JS library,
  no new dependency, no vendored code.
- Mechanism: CSS `transform` on the figure frame (img + SVG overlay scale
  as one unit so pins never drift from art). Pointer drag; wheel and
  pinch zoom clamped 1×–4×; double-click/double-tap toggles; `+`/`−`/
  arrows/`Home` on the focused map control; `Escape` resets to 1×.
  `touch-action` is set **only on the map frame** (no page scroll trap);
  `aria-live="polite"` announces the zoom level (e.g. "Zoom 200%").
- Schematic fallback has **no zoom** (transform disabled, controls hidden)
  — a 0–100 grid gains nothing from pan/zoom and §3.1 of the brief already
  says interactivity is disabled without art.

### 3.2 Layer chips (JS-enhanced, SSR-canonical)

- The URL query remains the source of truth: `?pins=givers,enders,…`
  (absent = all, `pins=none` = none), parsed server-side exactly as today
  (`zone_map.parse_pin_selection`). Chips stay real links that work with
  JS off and re-render server-side.
- With JS on, intercepting a chip click to toggle without reload is
  allowed **only if** it writes the same `?pins=` URL (history entry) and
  the no-JS snapshot is unchanged. Chip counts must equal pins rendered
  for that layer; a zero-pin layer renders its explicit note
  ("no named POIs in client table"), not a dead chip that claims data.
- New `enders` chip joins the existing five (`givers`, `flight-masters`,
  `dungeon-entrances`, `services`, `pois`); layer order in the URL stays
  the canonical `LAYER_DEFS` order. Cap stays 120 drawn pins/layer with
  the "not all pins shown — table lists every pin" note.

### 3.3 Pin hover (reuse the tooltip grammar)

- Today pins carry `<title>name — kind at x%, y% (precision; source)</title>`
  inside SVG `<a>`/`<g>` with id `pin-<layer>-<id>-<point_index>`.
- v1 hover/focus/tap card reuses the embed tooltip grammar from
  `/embed/tooltips.js` (`.notthott-tip`): kind eyebrow (uppercase mono),
  record name, fact lines, and a provenance footer divided by a top border
  carrying the per-pin source string + build/attribution
  (`Data: Notthott · WoW: Forever 1.60.1.71542`). Unknown/missing record →
  explicit "Not available in this build" line, never invented data.
- Touch: first tap shows the card, second tap follows the pin link
  (embed precedent). `Escape` hides. Keyboard: pins remain focusable
  links (`:focus-visible` outline already styled); the card appears on
  focus, not hover alone.
- **No hover-only information:** every fact on the card (name, kind, %,
  precision, source) is already in the pin table below the map. The card
  is a convenience, the table is the record.

### 3.4 Deep links (URL + query, stable grammar)

- Existing: `/zones/{areaId}?pins=…`, fragment `#pin-<layer>-<id>-<idx>`
  auto-generated per pin (table rows carry `<id>-row`).
- New in v1: `?focus=<kind>-<id>` (e.g. `?focus=npc-288`,
  `?focus=object-3265`, `?focus=taxinode-5`) **composed with `pins=`**:
  `/zones/10?pins=givers,enders&focus=npc-288#pin-givers-288-0`.
  Server-side (works JS-off): the focused pin and its table row render
  with a highlight class; if the focused entity is in a layer not selected
  by `pins=`, the page says so in a note instead of silently dropping it.
  Unknown focus id → explicit "no pin for npc-<id> on this map" note, 200.
- With JS on: focus scrolls the pin into view and, if the map is zoomed,
  centres it; the hash still resolves without JS.
- Quest-guide links (`/zones/{zone}#quest-{id}`) must keep working — v1
  does not rename any existing anchor.

### 3.5 JS-off fallback = v0, byte-stable

- Strip/never-run JS: the served HTML is today's v0 output plus the new
  `enders` layer and the flight-attribution fix — same figure, chips,
  table, captions (`art: client 1.60.1.71542 (display-only)` /
  `map art unavailable — schematic grid`), provenance lines, caps.
- Acceptance: snapshot the HTML for a fixed zone set (44 Redridge with art,
  17 Barrens schematic-then-art, 1585 no-table, −263 quest-sort) with JS
  disabled; pin counts in HTML == chip counts == table rows shown.

### 3.6 Mobile 390px

- Figure is `width:100%` of the content column (viewport − padding), pins
  scale via the SVG `viewBox`; no horizontal page scroll (the pin table
  already lives in `.area-tablewrap { overflow-x:auto }`).
- Pin touch targets: today's SVG hit circle is r=30 layer-px → at 390px
  wide (≈358px content) that is ≈21px across — **below** the 24px floor in
  brief §3.3. v1 must raise the hit radius (or add a min-size hit shape)
  and QA must measure it, not eyeball it.
- Pan/zoom at 390: drag/pinch on the frame only; chips wrap (existing
  flex-wrap); labels stay in the table (on-map text is the single letter
  only); 11px text floor holds (captions are 12px today); focus outline
  2px mint as already styled. Design-detector gate (impeccable) at
  1440×900 and 390×844 before landing, per project convention.

### 3.7 Performance / art budget

- Serve WebP (q≈80) from the sidecar, PNG master retained; `<img>` keeps
  `width`/`height` + `loading="lazy"` + `decoding="async"` (already in v0).
- v1 acceptance measures the claim: every served zone WebP ≤ 400 KB
  (brief §6-v1) or the card records the measured sizes and the budget is
  explicitly re-cut — no silent pass. Today's PNGs (0.34–1.15 MB) would
  fail that budget as-is.

## 4. Effort split — three cards

Landing order matters: B and C both touch `server.py`/`zone_map.py`
(shared hotspot with in-flight cards) — run them sequentially, never in
parallel against the same checkout state. A is sidecar-only and parallel-safe.

### Card A — complete the art sidecar (no repo code)

Extract, crop (1002×668 style-1 / 512² style-4), overlay-composite, and
WebP-encode the remaining 52 UiMaps, **top-20 zones first** (18 missing:
1413, 1454, 1455, 1434, 1440, 1423, 1458, 1444, 1443, 1426, 1420, 1424,
1445, 1437, 1411, 1439, 1451, 1456), then the rest. Update
`manifest.json` (per-file sha256/bytes, build pin) in the sidecar only.
Acceptance: server candidate-path files exist for all 60 UiMaps; manifest
sha256 spot-checks pass; WebP sizes measured and reported against the
400 KB budget; visual spot-check of ≥3 newly composited zones (one
capital, one multi-overlay zone, one style-4) against overlay seams;
`git ls-files` shows no art in the repo.

### Card B — interactive zone map v1 (zone pages)

Vanilla-JS pan/zoom (§3.1), `?focus=` deep links (§3.4), hover/focus pin
cards in the tooltip grammar (§3.3), `enders` layer (§2.1), flight-layer
attribution fix (§2.2), pin hit-target ≥24px at 390 (§3.6). Acceptance:
JS-off HTML snapshot == v0 semantics (§3.5); `?pins=givers` renders only
givers, counts parity chip==map==table; deep link
`/zones/10?pins=givers,enders&focus=npc-288#pin-givers-288-0` highlights
pin+row JS-off and JS-on; keyboard-only zoom + `aria-live` announcement;
`Escape` resets; Barrens flight list contains no EK nodes (named-node
assertion per the §2.2 choice); 390px: no h-scroll, measured hit target
≥24px, pinch/drag without scroll trap; impeccable detector clean/triaged
at 1440 and 390; full toolkit suite green.

### Card C — per-record spawn mini-maps (NPC/object pages)

Reuse Card B's figure/pan-zoom at small size on `/npcs/{id}` and
`/objects/{id}` from `npcs.spawns`/`objects.spawns` (87/88 zone keys):
one map per spawn zone (or corrected note when spawns span UiMaps),
bounded points per record, explicit "no spawn points in the world layer"
state (2,161/10,119 NPCs and 1,712/6,645 objects have none), schematic
grid when the zone's art is absent. Acceptance: NPC 288 shows Duskwood
pin at 18.38/56.37 approx-labelled; NPC 114's 35 points render Westfall
clusters; a spawn-less NPC shows the explicit state; JS-off table parity;
390px checks as in B.

Deferred explicitly: ask `map_locate` views (brief §6-v2, eval-first),
continent/root 947 sub-rect maps, dungeon floor art (none exists in this
UiMap set), any Leaflet/tile-pyramid work.

## 5. Art-boundary note (changed since the brief)

Brief §4.4 flagged that zone art sat outside the then-written scope of
`docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md`. That has since changed: §2 of that note now
records the owner's 2026-12-22 broad extension — any client artwork,
including world-map textures/composed zone maps, display-only from a
sidecar outside the repo, never committed, no downloads/asset packs,
paused/removed on takedown. This spike records that change only; it does
not edit the legal/gate doc and adds no new gate. The operational
consequences for v1 are unchanged: sidecar outside git, manifest build pin
1.60.1.71542, caption `art: client 1.60.1.71542 (display-only)`, schematic
fallback when art is not served.

## 6. Risks carried into v1 (unchanged unless noted)

- **Flight attribution** (§2.2) — the one measured v0 defect above.
- **Overlay compositing at scale**: raw-paste proven on 38 overlays
  (Westfall/Redridge/Duskwood); draw order/alpha quirks on the other ~542
  overlays surface only when Card A looks at them. Bake-time per-zone
  visual check is part of Card A, not optional.
- **City/continent stacking**: Stormwind (1453) ⊂ Elwynn (1429) ⊂ EK
  (1415), plus duplicate system maps (1463/1464) and 947's two sub-rects.
  v1 serves one UiMap per zone page via the existing assignment chain;
  continent views stay out of v1.
- **Precision honesty**: Questie zone-% pins are approximate (±1–2pp in
  towns, ~10pp for some flight points vs town centres). Exact projection
  math does not make the source exact; `precision` labelling stays.
- **Hotspot**: Cards B/C edit `toolkit/notthott/server.py` and
  `zone_map.py` — the shared files other cards are landing against.
  Sequence them; commit by explicit path; first card to land re-bases the
  other's snapshot expectations.

## Appendix — reproduction

```
/home/ian/notthott-maps/probe_maps_v1.py   # read-only; writes probe_maps_v1.json
```

Tables: client `AreaTable` (1,421), `UiMapAssignment` (61 rows, 54 with
`AreaID>0`), `UiMap`/`UiMapXMapArt` (60/60), `TaxiNodes` (101),
`AreaPOI` (372; 177 with `AreaID>0`); world `quests` (4,244), `npcs`
(10,119; 7,958 with spawns), `objects` (6,645; 4,933 with spawns);
annot `dungeon_entrance_pins` (42); eglink `vendors` (68).
Serve path verified in `toolkit/notthott/server.py::_map_art_file` and
`toolkit/notthott/cli.py --map-art-dir`.
