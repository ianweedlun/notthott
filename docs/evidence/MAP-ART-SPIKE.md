# Map Art + Projection Spike — zone PNGs from local CASC, world→pixel proof

**Status:** feasibility spike (no product code, nothing wired into `server.py`).
Written 2026-12-22. Parent brief: `docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md` (commit `155e9cb`).
**Deliverable of this card:** this file only. All extracted art and proof renders live
**outside the repo** under `/home/ian/notthott-maps/` (display-only client art, never committed).

## Pins

| Layer | Pin |
| --- | --- |
| client export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (wowf 1.60.1.71542, enUS) |
| world layer v2 | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (QuestieDB `5a68449a377a…`, target 1.60.1.69893) |
| local CASC | `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft` (wowf 1.60.1.71542) |
| extractor | `/home/ian/notthott-icons/nicextract <installDir> <outDir> <fdid>…` (BLP2→PNG, same tool as the icon sidecar) |

Corrections carried from the brief (verified again here): NPC 288 *Jitters* is
**Duskwood (zone 10)**, spawn `{"10": [[18.38, 56.37]]}` in **zone-percent**, not Westfall
and not world yards. QuestieDB `spawns` are zone-% keyed by AreaTable ID; world-yard
points are client tables (`TaxiNodes`, `AreaPOI`, `QuestPOIPoint`) projected below.

## 1. Art extracted (outside the repo)

FileDataIDs come straight from the export — no listfile/wago needed:
`UiMapXMapArt.UiMapID → UiMapArtID`, tiles from `UiMapArtTile (UiMapArtID, RowIndex,
ColIndex, FileDataID)`, patches from `WorldMapOverlay + WorldMapOverlayTile`.

Commands actually run:

```
/home/ian/notthott-icons/nicextract "<installDir>" /tmp/spike-work/tiles <fdid>…
# per zone: stitch 256px tiles at (ColIndex*256, RowIndex*256) → 1024×768 canvas, save PNG
# overlays: stitch patch tiles, crop to WorldMapOverlay.(TextureWidth,TextureHeight),
#           paste at (OffsetX, OffsetY) — raw, in 1002×668 layer space (see §2)
```

Produced under `/home/ian/notthott-maps/zone/art/` (+ `manifest.json` at the sidecar
root: per-zone `uimap`, `uimapart`, `area_id`, `region[0..5]`, tile FDIDs with
row/col, canvas size, sha256, byte size, overlay count; `build 1.60.1.71542`,
`display_only: true`):

| UiMap | Zone | Type | Art ID | Tiles | Canvas | PNG bytes | Overlays |
| ---: | --- | ---: | ---: | ---: | --- | ---: | ---: |
| 1436 | Westfall | 3 | 2165 | 12×256² | 1024×768 | 1,150,385 | 14 |
| 1453 | Stormwind City | 3 | 2146 | 12×256² | 1024×768 | 1,077,353 | 0 |
| 1433 | Redridge Mountains | 3 | 2121 | 12×256² | 1024×768 | 1,086,850 | 11 |
| 1431 | Duskwood | 3 | 2152 | 12×256² | 1024×768 | 1,136,258 | 13 |
| 1429 | Elwynn Forest | 3 | 2153 | 12×256² | 1024×768 | ~944 KB | (in DB) |
| 1415 | Eastern Kingdoms (continent) | 2 | 2140 | 12×256² | 1024×768 | ~1.1 MB | 0 |
| 1459 | Alterac Valley (BG, type 6) | 6 | 2186 | 12×256² | 1024×768 | 1,150,024 | 3 |
| 1463 | Eastern Kingdoms (system) | 2 | — | 1×512² (FDID 8033753) | 512×512 | 341 KB | 0 |

85 tile FDIDs extracted and decoded this session (84 × 256² + 1 × 512²), all BLP2 → PNG,
zero failures. The parent brief's probe additionally verified **687/687** base-tile FDIDs
and **1,714/1,714** overlay-tile FDIDs decode with the same tool.

**Dungeon:** there is nothing to extract — the 60 UiMaps are types 1 (×1), 2 (×4),
3 (×51 zones/cities), 6 (×4 battlegrounds: Alterac Valley, Warsong Gulch, Arathi
Basin, Darkspear Islands). No instance/dungeon UiMap exists in this export; Alterac
Valley (1459) above is the closest stand-in.

## 2. The transform (proven)

### 2.1 World yards → UiMap percent (rotated frame)

`UiMapAssignment` columns: `Region_0..2` = min (x, y, z), `Region_3..5` = max (x, y, z);
`UiMin_0/1`, `UiMax_0/1` = the sub-rect of the UiMap's own 0..1 space this row covers.

```
mapX% = (Region_4 − worldY) / (Region_4 − Region_1) × 100     # Region_4=maxY, Region_1=minY
mapY% = (Region_3 − worldX) / (Region_3 − Region_0) × 100     # Region_3=maxX, Region_0=minX
```

i.e. map-X runs on world-Y (inverted), map-Y on world-X (inverted) — a naive x→x
projection misplaces everything. **z is unused:** all 61 assignment rows have
`Region_2 = −1e6, Region_5 = +1e6` (expected; horizontal projection only).

**Multi-region rows:** only UiMap **947 (Azeroth)** has two rows (`OrderIndex` 0/1,
both `AreaID=0`), each with a non-trivial `UiMin/UiMax` sub-rect (0: x 0.040–0.408,
y 0.086–0.923; 1: x 0.550–0.897, y 0.099–0.869). Handling: pick the row whose Region
box contains the world point, compute local % with the formula above, then
`% = UiMin + local% × (UiMax − UiMin)`. All other 59 UiMaps have a single row with
`UiMin=(0,0), UiMax=(1,1)`, so the plain formula applies.

### 2.2 Percent → canvas pixel (the 1002×668 question, resolved)

Style-1 layer is declared **1002×668** (`UiMapArtStyleLayer`, tile 256², grid 4×3),
but stitched tiles give a **1024×768** canvas. Measured on every extracted zone:
the last non-black pixel is at **row 667, col 1001** — the right 22 columns and
bottom 100 rows are pure black padding. So the layer is a **top-left 1002×668 crop**
of the tile canvas. Two candidate pin mappings were tested head-to-head on the
actual PNGs (proof renders in §2.4):

- **A:** `px = (%/100) × 1024×768` (percent of the full canvas)
- **B:** `px = (%/100) × 1002×668` (percent of the layer, top-left crop) ← **correct**

B is proven three independent ways:

1. **Structure:** black padding ends exactly at 1002×668 on all 7 style-1 arts
   checked (1415, 1429, 1431, 1433, 1436, 1453, 1459). Under A, pins at y > 87 %
   would land in black padding — and they do (see Stormwind, below).
2. **Overlay geometry (DB):** `MAX(OffsetX+TextureWidth)=1002`, `MAX(OffsetY+TextureHeight)=669`,
   `MAX(HitRectRight)=995`, `MAX(HitRectBottom)=665` over all 1,081 overlays — overlay
   space *is* the 1002×668 layer. Pasting patches raw at `(OffsetX, OffsetY)` onto the
   canvas produces continuous roads/lakes/town art (Redridge Lake Everstill, Westfall
   farm roads, Duskwood roads all join up seamlessly). The A-consistent alternative
   (scale patches/offsets by 1024/1002 × 768/668) stretches art 15 % vertically,
   overflows patches past the bottom edge, and produces black spill — wrong.
3. **Landmarks on base art (no overlays involved):** on the Eastern Kingdoms continent
   (1415), B pins for TaxiNodes 2/6/4 sit on the landmass at the right coasts/heights,
   while A puts Sentinel Hill in the sea south of the continent. In Stormwind City,
   Questie pins under B sit in their correct districts (Master Mathias Shaw in Old
   Town, Morgan Pestle in the Trade District, Maginor Dumas in the Mage Quarter);
   under A every pin shifts ~13 % of height south and one lands in the black padding
   below the map (`proof-stormwind-questie.png`).

**Production rule:** stitch tiles → crop canvas to **1002×668** (drop padding) →
paste overlays raw at their offsets (crop each patch to `TextureWidth×TextureHeight`) →
pins at `(pct_x/100 × 1002, pct_y/100 × 668)` in that same pixel space.

### 2.3 Worked examples (world → % → px)

**Client world point — TaxiNode 4 "Sentinel Hill, Westfall"** on UiMap 1436
(Region minX −11733.33, minY −483.33, maxX −9400.00, maxY 3016.67), world
(−10628.89, 1036.68):

```
mapX% = (3016.67 − 1036.68) / (3016.67 − (−483.33)) × 100 = 1980.0/3500.0 × 100 = 56.57 %
mapY% = (−9400.00 − (−10628.89)) / (−9400.00 − (−11733.33)) × 100 = 1228.89/2333.33 × 100 = 52.67 %
px = (0.5657×1002, 0.5267×668) = (567, 352)
```

On the composited Westfall art that pixel sits immediately SE of the "SENTINEL HILL"
label and tower icon; AreaPOI 15 "Sentinel Hill" projects to (56.8 %, 47.3 %) → (569, 316),
just north of it — the two independent client sources bracket the label within ~36 px
(~3.6 % of layer height), consistent with label-vs-pin placement, not a frame error.

**Client world point — AreaPOI 3 "Darkshire"** on UiMap 1431 (Region minX −11516.67,
minY −1866.67, maxX −9716.67, maxY 833.33), world (−10564.70, −1170.65):
`mapX% = (833.33+1170.65)/2700×100 = 74.22 %`, `mapY% = (−9716.67+10564.70)/1800×100 = 47.11 %`
→ px **(744, 315)**, on the Darkshire label/road junction in the composited art.
Questie Chef Grual (NPC 272) at zone-% (73.75, 43.48) → (739, 290) is ~25 px north —
the known ~1–2 pp Questie-vs-client town offset.

**Questie zone-% point — NPC 288 Jitters** (Duskwood): (18.38 %, 56.37 %) is already in
map-% form; px = (184, 377). On the composited Duskwood art that is the western road
south of the Raven Hill village drawing — terrain-sensible, no town label there (base+
overlay art has no Jitters marker; the pin source is approximate Questie data, labelled so).

**One anomaly, recorded honestly:** TaxiNode 2 ("Stormwind, Elwynn") projects on
UiMap 1453 to (71.6 %, 72.3 %) → B px (718, 483), which is the Trade District canal
east edge, ~100 px north of the printed "VALLEY OF HEROES" label (label sits at
~88 % of layer height). B is nonetheless correct for this map (Questie district pins
prove it, §2.2.3); the taxi node's world position evidently is not the griffon-rookery
spot the label denotes, or the label is drawn well south of its point. Do not use
TaxiNode 2 as a city-map anchor. Related correction to the brief: its continent
examples "(26.2, 77.6) / (32.3, 65.1)" for TaxiNodes 2/6 on UiMap 1415 do **not**
reproduce from the 1415 assignment row — the rotated formula gives
**(44.09 %, 69.46 %)** and **(48.74 %, 52.37 %)**, and those B-pixels land on the
continent landmass correctly (`proof-1415-base.png`). The brief's numbers appear to
come from a different frame (possibly a 947 sub-rect); don't use them for 1415.

### 2.4 Proof renders (outside repo, not committed)

Under `/home/ian/notthott-maps/zone/`:

- `proof-westfall-final.png` — 1002×668 Westfall composite (base + 14 raw overlays),
  Taxi4/POI15/POI12 client pins on Sentinel Hill/Moonbrook labels, and NPC 114
  Harvest Watcher Questie spawns (orange) clustering on the western/central farmland
  and Gold Coast Quarry fields — none in the sea.
- `proof-duskwood-final.png` — Duskwood composite, POI3 Darkshire pin on the label,
  Jitters + Chef Grual Questie pins.
- `proof-stormwind-questie.png` — A-vs-B decider for the city map (see §2.2.3).
- `proof-1433-overlay-raw.png` / `proof-1436-overlay-raw.png` / `proof-1431-overlay-raw.png`
  — full-canvas composites with A (red) vs B (cyan) candidate pins.
- `proof-*-overlay-scaled.png` — the rejected scaled-overlay variant (vertical stretch,
  bottom overflow), kept as negative evidence.

Visual findings: base tiles alone are parchment + mountains/rivers + neighbour-zone
labels (e.g. "DUSKWOOD" on Westfall's east edge, "BURNING STEPPES" on Redridge's top);
towns, farms, lakes and local labels ("SENTINEL HILL", "LAKESHIRE", "MOONBROOK", "JANGOLODE MINE") arrive only with the overlay patches, and with raw
paste they align seamlessly with base roads/rivers. Stormwind City has no overlays —
its full district detail is in the base tiles.

## 3. Coverage (measured on the 71542 export)

- **UiMaps:** 60 rows. **60/60** have a `UiMapXMapArt` row **and** a `UiMapAssignment`
  (61 assignment rows total; 947 has 2). No UiMap lacks art or an assignment.
- **Tiles:** the 60 arts use **687** `UiMapArtTile` rows — 57 arts × 12 tiles (4×3 grid
  of 256², style 1, layer 1002×668) + 3 arts × 1 tile (512², style 4: UiMaps 1463,
  1464, 2665). All 687 FDIDs decode from the local CASC (brief probe; 85 re-verified here).
- **Overlays:** 580 `WorldMapOverlay` rows attach to the 60 arts. **15 maps have none**
  (947, 1414, 1415, 1453–1458 all six cities, 1460, 1461, 1464, 2524, 2665) — for those,
  base art alone is the full map (verified for Stormwind City and the continent).
- **Assignments with `AreaID=0`:** 7 rows — 947 ×2, 1414, 1415, 1463, 1464, 2665
  (the continent/root/system maps). The other 54 rows resolve to a real `AreaTable` zone.
- **Westfall (zone 40 / UiMap 1436) spawn projection:** all Questie zone-% points are
  inside 0–100 by construction — measured 1,426 NPC points + 1,287 object points keyed
  `40`, 0 outside. NPC 114 (Harvest Watcher, 35 points) forms farmland clusters in
  seven 10 %-cells: (30,50)×7, (40,30)×8, (50,20)×7, (50,30)×7, (30,40)×3, (40,50)×2,
  (40,20)×1 — matching the farm/quarry drawings on the art. Client world points
  projecting inside the 1436 Region rect: TaxiNode 4 (56.6, 52.7), POI 15 Sentinel Hill
  (56.8, 47.3), POI 12 Moonbrook (43.0, 69.3), POI 950 Maclure Vineyards (84.2, 23.5),
  POI 951 Stonefield Farm (75.4, 21.5), POI 1029 Westbrook Garrison (67.1, 9.2), plus
  POI 7 Goldshire (84.4, 3.4) and POI 14 Raven Hill (77.3, 58.0) — the last two belong
  to neighbouring zones but fall inside Westfall's Region box where boxes overlap at
  borders, so **box containment alone must not assign a point to a zone**; use
  `AreaID`/spawn-key resolution first, projection second.

## 4. What remains hard

- **City maps:** Stormwind proves B, but the TaxiNode-2/Valley-label offset (§2.3) is
  unexplained; other cities (1454–1458) were not landmark-tested. City UiMaps also
  compete with their parent zone map (Stormwind 1453 inside Elwynn 1429 inside EK 1415)
  — pin→map selection must prefer the most specific UiMap whose assignment contains
  the point/zone, per the brief's resolution rules.
- **Continent/root duplication:** 947 (two sub-rect rows), 1414/1415, and system maps
  1463/1464 (512² style 4) all depict the same continents. Pick one canonical chartlink
  per view (1415/1414 recommended); 947's sub-rect math is specified in §2.1 but unproven
  against art.
- **No dungeon/instance maps** exist in this export's UiMap set (§1) — dungeon floor
  art would need a different source (WDT minimap textures, out of scope here).
- **Overlay compositing at scale:** raw paste is proven on Westfall/Redridge/Duskwood
  (38 overlays). The other ~542 overlays are assumed identical in kind but untested;
  draw order among overlapping patches and any alpha/blend quirks could surface.
  Patches also carry baked-in text (town + neighbour labels) that may duplicate our
  own SVG labels — v0 should either ship the composite as-is (labels included) or
  base-only with our own labels, per-zone by looking, not by rule.
- **Tile geometry edge cases:** style-4 arts (512² single tile, no padding) vs style-1
  (256² tiles + black padding crop) need a per-style branch; `UiMapArtTile` also holds
  rows for 84 arts no UiMap references — ignore them (compose only via `UiMapXMapArt`).
- **Precision honesty:** Questie % pins are ±1–2 pp vs client points in towns (and the
  flight master can sit ~10 pp from its town centre). Pins must keep their
  `precision` labelling; the transform being exact doesn't make the source exact.

## 5. Recommendation for v0

**Static cropped PNG per zone + server-side SVG pin overlay. No tile pyramid.**
A zone map is one fixed 1002×668 raster (base + raw overlays composited once, at
extraction time, into the sidecar); pins are server-rendered SVG circles in the same
1002×668 viewBox. There is no zoom level at which a pyramid pays for itself at this
art resolution, and the brief's no-JS baseline (img + inline SVG + table) covers it.

- Sidecar: `/home/ian/notthott-maps/zone/<uimapId>.png` cropped to 1002×668
  (or the 512² master for style-4 maps), `manifest.json` as produced here;
  WebP copy optional (measure size; PNG masters here are 0.34–1.15 MB).
- Serving (future card, not this spike): same-origin `--map-art-dir` → `/map-art/`,
  mirroring `--icons-dir`; caption `art: client 1.60.1.71542 (display-only)`.
- Smallest v0 remains the brief's Redridge card (UiMap 1433, 30 pins) — art sidecar
  entry already produced by this spike's pipeline (`zone/art/1433.png` + manifest row);
  projection for its flight master: TaxiNode 5 → (25.34 %, 58.99 %) → px (254, 394),
  south shore of Lake Everstill on the composite, with POI 10 Lakeshire at
  (23.96 %, 45.08 %) → (240, 301) on the town's north-shore label.

## Appendix — files produced by this spike (all outside the repo)

```
/home/ian/notthott-maps/manifest.json          (8 zones, sha256 + tile FDIDs + regions)
/home/ian/notthott-maps/zone/art/{1415,1429,1431,1433,1436,1453,1459,1463}.png
/home/ian/notthott-maps/zone/proof-*.png        (A/B deciders, composites, final proofs — §2.4)
```

Tile PNGs and scratch scripts were kept under `/tmp/spike-work/` (extracted BLP→PNG
tiles for the 8 zones + overlay patches for 1431/1433/1436, not part of the sidecar).
No repo code was changed; nothing here is committed except this file.
