# Map art discovery — what map/interior imagery exists for the 31 no-UiMap + 16 not-in-AreaTable areas, and can Forge help?

**Status:** research deliverable (docs only). No repo code changed, no art in git, no downloads.
**Date:** 2026-12-22 · **Author:** fry · **Card:** `t_573ad86e` (root, independent of `t_50e2cf47`)
**Sibling cross-reference:** `t_50e2cf47` (general client-data sweep, quests first) — this card does not duplicate it; it is map-imagery only and cites it where the sweep already established a fact.

---

## 0. Bottom line

1. **The 31 `no_uimap` ids are instanced dungeon/instance areas.** All 31 have an `AreaTable` row; **none** has a `UiMap` or `UiMapAssignment` row, and the client's 60-map `UiMap` set contains **no dungeon/instance map at all** (types: 1×1, 2×4, 3×51, 6×4 — the four type-6 are battlegrounds).
2. **21 of the 31 have a `Map` row** (22 rows; area 717 has two maps/screens). Those rows point at 22 `LoadingScreens`, all **narrow 4:3** screens with FileDataIDs in 131818–131886. **0 of the 22 extract from the local CASC** (`key not found in local storage`). The other 10 ids have no `Map` row at all.
3. **17 of the 31 have `WMOAreaTable` + `WMOMinimapTexture` rows**: 837 WMO rows, 64,296 texture rows, 24 distinct WMOIDs, **1,305 distinct FileDataIDs**. Samples extract and are **floor-plan/structure modules** (128×256 and 256×256 DXT1), but the block extents are tiny (0–6 blocks) and reuse is heavy (up to 123 rows per FileDataID) — a **texture library, not a zone plan**.
4. **3 ids have neither** a `Map` row nor any WMO row: they have no map imagery source at all.
5. **The 16 not-in-AreaTable ids have zero rows in every client map/area table** (`AreaTable`, `Map`, `WMOAreaTable`, `WMOMinimapTexture`, `AreaPOI`, …). They exist only in the community world layer as NPC/object spawn zones: 1585 has 79 NPC / 21 object records, 10022/10025/10027 have 20+ NPCs each, the rest ≤3 or a single object; **none has a quest**.
6. **Forge adds manifests, not geometry.** `forge data maps art` emits 44 dungeon/raid loading-screen entries (9 wide + 35 narrow, build 1.60.1.70532 via wago.tools); `forge data maps overlays` emits 45 world-zone paintings (572 overlays / 972 tiles, build 1.60.1.70338). Its `data/forever` model is world-only (60 zones keyed by UiMap id, `instances.json` empty); **none of the 60 is an instanced area** — the single numeric hit, key 1417, is the UiMap **Arathi Highlands**, not `AreaTable` 1417 (SunkenTemple). The grid stage now runs (`forge build --until data` reaches it once `data/forever` is present) and emits per-zone `area`/`nav`/`walls` grids — world ADT terrain, not instanced floors — so it **cannot** render a plan view for these 31.
7. **Q5 verdict:** for all 31 and all 16, the honest locate fallback is **schematic grid + table-only**, with explicit states — no art sidecar entries. For the 17 ids with WMO tiles, an optional "structure tiles available (N FileDataIDs)" information line is defensible; composing them into a plan view is a separate, unproven feasibility spike (see §9).
8. **DBDefs:** 36 map/area-ish schemas are absent from this build (not in the client's 1,161-table list and not in our export); the eight map-art-relevant ones fail `forge gamedata export` with `fileDataID … is not in the wowf … root`. Our export and Forge's table list are identical (1,161 data tables; ours adds only `_meta`/`_tables`/`_columns`/`_hotfixes`).

---

## 1. Scope, pins, and boundaries

| Layer | Pin |
| --- | --- |
| Client | `wowf` **1.60.1.71542**, `enUS`, `_forever_`, read-only Wine install `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft`; `.build.info` build key `8974db196b2e67b4609f41ce1a88f552` |
| Client export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (1,165 tables: 1,161 data + `_meta`/`_tables`/`_columns`/`_hotfixes`; `dbcache_status=applied`, `dbcache_sha256 5408a3ff…`, built 2026-12-22T01:34:11Z, defs commit `3a7954cfb8ee4f1132c83cd1859753294ee8964b`) |
| World layer | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (QuestieDB `5a68449a377a…`, target 1.60.1.69893) |
| Forge | `/home/ian/notthott-external/polestar` @ `c2aa758c307089675fc74a975ee6a5be452cca43`; binary `forge 0.2.0 (c2aa758c3)`; WoWDBDefs @ `8121761b42268d411e6bc2a3c9294e0c93c609e3` |
| Extraction | `/home/ian/notthott-icons/nicextract` (BLP2→PNG, prints `BLP2 enc=… WxH`) |
| Prior evidence | `docs/evidence/MAPS-V1-SPIKE.md`, `docs/evidence/MAP-ART-SPIKE.md`, `docs/evidence/FORGE-RUN-SPIKE.md`, `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md` (read, not edited) |

**Boundaries (from the card):** sidecar-only, no asset packs/downloads, no art in git. IDs and counts only — no quoted client text; art stays outside the repo. This card writes one markdown file and reads private dirs read-only.

**What this card is not:** it does not re-measure the 60 UiMap arts (`MAPS-V1-SPIKE`/card `t_b6f33d48` did), does not duplicate the quest sweep, and does not edit gate docs.

---

## 2. Method

All measurements are on the pinned build above; export queries were read-only (`sqlite3 … mode=ro`). Counts are rows/`count(distinct …)`, not `wc -l`.

1. **Export census of map/area tables** — every table in the export matching map/area/UiMap/art/terrain, plus a diff of the 1,351 DBDefs `.dbd` schemas against the export's 1,165 tables (293 map-ish; 36 absent).
2. **Per-id matrix** for the 31 and the 16: `AreaTable` presence, `Map` rows (`AreaTableID` join), `LoadingScreens` FDIDs, `WMOAreaTable`/`WMOMinimapTexture` counts and distinct FileDataIDs, `AreaPOI` counts.
3. **CASC extraction** with `nicextract` for every FileDataID the 31 reference through `Map→LoadingScreens` (22) and a sample of `WMOMinimapTexture` FDIDs (3 across the highest-count areas). A control FDID (132759, 64×64) and a UiMap tile (271420, 256×256) and a WMO tile (216516, 128×256; 444818, 256×256) were extracted successfully to prove the extractor/install path.
4. **Forge**: `forge doctor`, `forge gamedata list --defs`, `forge data maps art|overlays`, `forge data build` (reused prior output), `forge build --until data` (grid stage), and `forge gamedata export --table` for the eight named map/POI tables.
5. **World-layer content** for the 16: QuestieDB v2 `npcs.spawns`/`objects.spawns` JSON keys (the `zone` column is 0 for these ids; the spawns key is the zone).

Scripts and outputs live in the card workspace (`analyze1.py`…`analyze4.py`, `matrix.py`, `wmo.py`, `out*.txt`, `forge-out/`, `casc-out/`). They are scratch, not deliverable.

---

## 3. Source inventory — what exists in the build, and what it holds for the 47

| Source (table) | Key | What it holds | Client rows | For the 31 / 16 | Extractable? | Format / resolution |
| --- | --- | --- | ---: | --- | --- | --- |
| `UiMap` / `UiMapXMapArt` / `UiMapArtTile` / `UiMapArtStyleLayer` | `UiMapID` → `UiMapArtID` → tiles (`RowIndex`,`ColIndex`,`FileDataID`) | The 60 world/city/BG map arts (style 1: 1002×668 from 256² tiles; style 4: 512² single tile) | 60 / 60 / 1,672 / 6 | **0 of 31, 0 of 16** | n/a (none keyed) | 256² tiles; 1002×668 canvas (style 1), 512² (style 4) |
| `WorldMapOverlay` / `WorldMapOverlayTile` | `UiMapID` + patch offsets/`FileDataID` | Explored-area paintings composited onto the 60 arts | 1,081 / 1,739 (580 / 1,714 attach to the 60 arts; 15 maps have none) | **0** | n/a | 256² patch tiles, raw offsets |
| `Map` | `MapID`; `AreaTableID` (only **29 of 81** populated) | Instance/world map records; `LoadingScreenID`, `InstanceType`, `MapType`, `Directory` | 81 (63 `InstanceType!=0`; 29 `AreaTableID!=0`) | **22 rows / 21 ids** for the 31 | metadata only | n/a |
| `LoadingScreens` | `LoadingScreenID` | Loading-screen FileDataIDs (narrow/wide/main/logo) | 62 rows, **60 distinct nonzero FDIDs** | **22 rows / 21 ids**; all narrow-only, FDIDs 131818–131886 | **0 / 22 extract** (all `key not found`) | would be 4:3 in a square texture |
| `WMOAreaTable` | `WMOID`, `AreaTableID` | World-model objects per area | 52,737 | **837 rows / 17 ids** | metadata | n/a |
| `WMOMinimapTexture` | `WMOID` + `GroupNum`/`BlockX`/`BlockY` → `FileDataID` | Per-WMO minimap/floor-plan texture modules | 97,172 | **64,296 rows / 1,305 FDIDs / 24 WMOIDs / 17 ids** | **yes** (3 samples verified) | 128×256 and 256×256 DXT1 |
| `AreaTable` | `ID` | Zone/area records, parent chain, flags | 1,421 (max ID 17,853) | **31 present, 16 absent** | n/a | n/a |
| `AreaPOI` | `AreaID` | Named points of interest | 372 | **0 rows for all 47** | n/a | n/a |
| `AltMinimap` / `AltMinimapFiledata` / `AltMinimapWMO` | `ID`/`MapID` | Alternate minimaps | 0 / 0 / 0 | 0 | n/a | n/a |
| `MapLoadingScreen` / `MapCelestialBody` / `NeighborhoodMap` / `MapChallengeMode` | `MapID` | Loading-screen/map-challenge/celestial records | 0 / 0 / 0 / 0 | 0 | n/a | n/a |
| `WorldMapArea` / `WorldMapContinent` / `WorldMapTransforms` / `DungeonMap` / `DungeonMapChunk` / `UiMapPOI` / `AreaAssignment` / `AreaGroup` | — | Map-area geometry, dungeon floors, UiMap POIs, area assignments | **not in this build** (see §8.4) | 0 | n/a | n/a |

**Notes that shape the verdict**

- `UiMapArtTile` has 1,672 rows but only **687** are referenced by the 60 arts; the other 985 rows serve **84 unreferenced `UiMapArt` entries** (144 `UiMapArt` rows = 60 referenced + 84 unreferenced). They are not reachable by any of the 47 ids.
- `Map.AreaTableID` is populated for only **29 of 81** rows; **52 instance maps have 0**, including 33/36/47/129/189/209/289/329 (Shadowfang, Deadmines, Razorfen Kraul, Razorfen Downs, Monastery, TanarisInstance, SchoolofNecromancy, Stratholme). So a naive `Map.AreaTableID` join misses ids that do have a named map (§4).
- The 16 ids have **zero rows** in every client map/area table, including `AreaPOI` and `WMOAreaTable`. They are not "areas with no art"; they are absent from the client's area/mapping data as far as this export shows.

---

## 4. The 31 `no_uimap` ids — measured matrix

`MapRows` = rows in `Map` with `AreaTableID = id` (22 rows for 21 ids; 717 has two: maps 34/35 → screens 194/23). `LS` = loading screen id → narrow FileDataID → extractable. `WMO` = `WMOAreaTable` rows → distinct `WMOMinimapTexture` FileDataIDs.

| id | Map rows | LS (id → FDID → extract?) | WMO rows | distinct FDIDs | group |
| ---: | ---: | --- | ---: | ---: | --- |
| 25 | 0 | — | 46 | 60 | wmo-only |
| 209 | 0 | — | 77 | 72 | wmo-only |
| 491 | 0 | — | 10 | 2 | wmo-only |
| 717 | 2 | 194 → 131870 → no; 23 → 131838 → no | 0 | 0 | map-only |
| 718 | 1 | 143 → 131882 → no | 17 | 19 | both |
| 719 | 1 | 196 → 131823 → no | 18 | 16 | both |
| 721 | 1 | 193 → 131841 → no | 28 | 29 | both |
| 722 | 0 | — | 21 | 70 | wmo-only |
| 796 | 0 | — | 0 | 0 | neither |
| 1176 | 0 | — | 0 | 0 | neither |
| 1337 | 1 | 144 → 131876 → no | 0 | 0 | map-only |
| 1417 | 0 | — | 0 | 0 | neither |
| 1477 | 1 | 191 → 131872 → no | 197 | 163 | both |
| 1581 | 0 | — | 104 | 78 | wmo-only |
| 1583 | 1 | 189 → 131825 → no | 0 | 0 | map-only |
| 1584 | 1 | 103 → 131824 → no | 0 | 0 | map-only |
| 1977 | 1 | 161 → 131886 → no | 0 | 0 | map-only |
| 2017 | 0 | — | 88 | 174 | wmo-only |
| 2057 | 0 | — | 21 | 21 | wmo-only |
| 2100 | 1 | 81 → 131850 → no | 34 | 35 | both |
| 2159 | 1 | 61 → 131863 → no | 6 | 4 | both |
| 2257 | 1 | 205 → 131834 → no | 0 | 0 | map-only |
| 2437 | 1 | 195 → 131862 → no | 0 | 0 | map-only |
| 2557 | 1 | 82 → 131835 → no | 23 | 253 | both |
| 2677 | 1 | 141 → 131827 → no | 25 | 29 | both |
| 2717 | 1 | 192 → 131851 → no | 0 | 0 | map-only |
| 2917 | 1 | 182 → 131843 → no | 0 | 0 | map-only |
| 2918 | 1 | 181 → 131831 → no | 0 | 0 | map-only |
| 3428 | 1 | 185 → 131819 → no | 47 | 126 | both |
| 3429 | 1 | 184 → 131818 → no | 0 | 0 | map-only |
| 3456 | 1 | 197 → 131854 → no | 75 | 154 | both |

**Groups:** both 10 · map-only 11 · wmo-only 7 · neither 3 (total 31).
**Ids with a `Map` row:** 21 (22 rows). **Ids with any WMO row:** 17. **Ids with an extractable loading screen:** 0.

**Two keyed-join anomalies found (both are client-data facts, not tooling bugs):**

- **1417 vs 1477:** `AreaTable` 1417 = `SunkenTemple`; `AreaTable` 1477 = `TheTempleOfAtalHakkar`. `Map` 109 (`Directory` `SunkenTemple`) is keyed to **1477**. So 1417 has no keyed map, and the map whose directory reads "Sunken Temple" is attached to a different area record. This card does not resolve which is correct; it records the mismatch so the implementer does not "fix" it silently.
- **717 has two maps/screens** (34 `StormwindJail` → 194, 35 `StormwindPrison` → 23), both narrow and both non-extractable. Any per-area join must be one-to-many and must not drop a screen.

**WMO texture shape (why it is not a plan):** block extents per area are small (0–5 in X, 0–6 in Y; e.g. 1477 `BlockX 0–1`, `BlockY 0–1`; 2557 `0–5`/`0–6`; 722 `0–3`/`0–4`), with up to 123 rows sharing one FileDataID. That is a per-structure texture library, not a contiguous zone grid. Compositing it would produce a mosaic of reused modules, not a readable floor plan.

---

## 5. The 16 not-in-AreaTable ids

These are the 16 ids in the 114 record-zone set that have no `AreaTable` row (the card's "16"; the raw 10007–10032 range contains 26 ids, but only these 16 appear in the world record-zone union).

| id | quests (world) | NPC spawn records | object spawn records | client rows in any map/area table |
| ---: | ---: | ---: | ---: | --- |
| 1585 | 0 | 79 | 21 | 0 |
| 10007 | 0 | 0 | 1 | 0 |
| 10011 | 0 | 0 | 1 | 0 |
| 10012 | 0 | 0 | 2 | 0 |
| 10020 | 0 | 0 | 1 | 0 |
| 10022 | 0 | 23 | 8 | 0 |
| 10023 | 0 | 6 | 0 | 0 |
| 10024 | 0 | 3 | 0 | 0 |
| 10025 | 0 | 21 | 5 | 0 |
| 10026 | 0 | 3 | 0 | 0 |
| 10027 | 0 | 24 | 1 | 0 |
| 10030 | 0 | 0 | 1 | 0 |
| 10032 | 0 | 0 | 1 | 0 |
| 10073 | 0 | 1 | 1 | 0 |
| 10074 | 0 | 3 | 0 | 0 |
| 10089 | 0 | 0 | 1 | 0 |

**Data-model note:** for these ids the world layer's `npcs.zone`/`objects.zone` column is **0**; the zone lives in the `spawns` JSON key. Any consumer that joins on the `zone` column will silently drop them. This is a world-layer modelling fact, not a client gap.

**Substantive reading:** these are not 16 lost maps. They are 16 ids with little or no content, no area record, and no map record. 1585 is the only substantial one (79 NPC / 21 object records — a guard/police-style set, not a quest hub); 10022/10025/10027 are 20+ NPCs; everything else is ≤3 or a single object. None has a quest. The right UI state is the existing `area_not_in_client_table` / table-only, not a blank map.

**Cross-layer discrepancy to flag (not fix here):** the world layer keys content to ids the client export has no `AreaTable` row for. That is a data-quality question for `t_50e2cf47`/a data card, not a map-art question.

---

## 6. Keying and collisions — how the join actually works

- **AreaID ≠ UiMapID ≠ MapID.** The same integer can be all three:
  - **1417:** `AreaTable` = SunkenTemple; `UiMap` 1417 = Arathi Highlands (parent 1415, type 3); `UiMapXMapArt` 1417 → art 2147. One number, three unrelated things.
  - **2159:** `AreaTable` = OnyxiasLair; no `UiMap` row; no `Map` row; `UiMapArt` 2159 exists as an art entry (HighlightFileDataID 137093, style 1) but is not a map and carries no area link.
- **`Map.AreaTableID` is sparse** (29/81). For instanced maps it is often 0, so the keyed join under-counts. The 8 named unkeyed maps (33/36/47/129/189/209/289/329) correspond by `Directory` to ids 209/1581/491/722/796/1176/2057/2017 — a name-based inference, **not** a keyed join, and this card does not promote it to one.
- **`UiMapArtTile` is not a map index:** 1,672 rows, 687 referenced by the 60 arts, 84 unreferenced arts behind the rest. Joining raw tile rows to areas will produce false matches; join through `UiMapXMapArt` only.
- **`WMOMinimapTexture` is keyed by WMO, not area.** The area join is `WMOAreaTable(WMOID) → AreaTableID`; a direct `FileDataID`/WMOID guess will mis-assign.

---

## 7. What is absent — measured, not assumed

| Claim | Evidence |
| --- | --- |
- **No dungeon/instance UiMap exists in this build** | `UiMap` 60 rows: types 1×1, 2×4, 3×51, 6×4 (four type-6 battlegrounds). No type for a dungeon/instance. |
| No loading-screen imagery is extractable for the 31 | 22/22 `Map→LoadingScreens` FDIDs (131818–131886) fail `key not found in local storage`. Across all 60 distinct LoadingScreens FDIDs: 8 extract (7950679, 7963775–7963782, 8423398), 52 fail (38 key-not-found, 7 not-in-root, 7 bad-magic raw). None of the 8 belongs to a 31-id map. |
| No `AreaPOI` data for any of the 47 | `AreaPOI` 372 rows, 0 with those `AreaID`s. |
| No `WorldMapArea`/`WorldMapContinent`/`WorldMapTransforms`/`DungeonMap`/`DungeonMapChunk`/`UiMapPOI`/`AreaAssignment`/`AreaGroup` in this build | Absent from Forge's client table list (1,161) and from our export; `forge gamedata export --table …` fails with `fileDataID … is not in the wowf 1.60.1.71542 root` (§8.4). |
| The 16 ids are absent from client mapping data | 0 rows in `AreaTable`, `Map`, `WMOAreaTable`, `WMOMinimapTexture`, `AreaPOI`, `ZoneMusic`, `AreaGroupMember`, etc. |
| Instanced floors are not in the walking grid | The grid stage builds from world ADT terrain (`grid/tiles/<map>/<zone>_<tile>.{area,nav,walls}.gz`); instanced floors have no ADT. Not enumerated in the partial run (§8.5). |

**Install-wide note (PLAN.md §19):** this is an install-wide check, not an export census: the client's own table list (`forge gamedata list`, 1,161) equals our export's 1,161 data tables, and the eight map/POI tables are absent from the client root (FDID-not-in-root errors). A census of the export alone would have been a hypothesis; the client list + export failures are the measurement.

---

## 8. Can Forge help?

### 8.1 `forge doctor`

- Client found: `wowf 1.60.1.71542 <- Forge reads this one (the Forever client)`, `ok Forever client … opens`.
- `ok Forever's quest data …/_forever_/Interface/AddOns/QuestieDB` — **the card's premise that AddOns is empty is stale**; QuestieDB v1.1.16 with `QuestieDB_Forever.toc` (Interface 16001) is installed.
- `note Leffe's saved walks not found` and `ok walking grid … forge build builds it from the client`; `forge build cannot run yet` only because table definitions are missing from the checkout's `data/sources/wowdbdefs` (fixed here by symlinking the WoWDBDefs checkout; external, not committed).

### 8.2 `forge gamedata list` / export vs our export

- `forge gamedata list --defs …` = **1,161 tables**; our export = **1,161 data tables** (`_meta`/`_tables`/`_columns`/`_hotfixes` aside). **0 Forge-only, 0 ours-only** among data tables. Forge exports nothing we lack.
- The eight named map/POI tables **do not exist in the client root**; each export fails in ~0.2 s with `fileDataID <n> is not in the wowf 1.60.1.71542 root` (WorldMapArea 1374382, WorldMapContinent 1343594, WorldMapTransforms 1310630, DungeonMap 1347271, DungeonMapChunk 1294215, UiMapPOI 1445708, AreaAssignment 1121442, AreaGroup 1093405).
- Control exports succeed: `Map` 77 rows (our export 81 — a 4-row difference not explained here; flag, don't ignore), `LoadingScreens` 55 (ours 62), `WorldMapOverlay` 1,081, `UiMapArt` 144, `UiMapXMapArt` 60, `WMOAreaTable` 52,737, `WMOMinimapTexture` 97,172. The `LoadingScreens`/`Map` count differences are the wago.tools build (1.60.1.70532/70338) vs the installed 1.60.1.71542, not a Forge defect.

### 8.3 `forge data maps` — what it emits (manifests only)

| Command | Output | Measured | Build/source |
| --- | --- | --- | --- |
| `forge data maps art` | `Dungeons/ArtFiles.lua` | **44 entries** = 9 wide (16:9) + 35 narrow (4:3); 43 distinct `LoadingScreenID` (maps 533/2921 share 197); 9 wide FDIDs + 35 narrow | 1.60.1.70532 via wago.tools |
| `forge data maps overlays` | `UI/ZoneArtOverlays.lua` | **45 map arts**, 572 overlay rows, 972 distinct tiles, all 256²; zero instanced entries | 1.60.1.70338 via wago.tools |

- `ArtFiles.lua` keyed by `MapID`: 18 of its map ids key to the 31 via `Map.AreaTableID` (717, 718, 719, 1337, 721, 1477, 1583, 1584, 2159, 1977, 2100, 2437, 2717, 2557, 2677, 3429, 3428, 3456). It also contains 8 unkeyed named maps (33/36/47/129/189/209/289/329) that correspond by directory to ids 209/1581/491/722/796/1176/2057/2017 — again inference, not a keyed join.
- **None of the 44 narrow FDIDs (1318xx) extracts** from the local CASC; the 9 wide FDIDs are mostly `not in root`/bad-magic except a few (7963775/6/7/9/81/82 extract). So Forge's manifest is a better index than our `Map` table for "which screen belongs to which map", but it does not make the imagery available.
- `ZoneArtOverlays.lua` is world-only: 45 zone/BG paintings, no instanced entries. It would help the 60-UiMap side, not these 47.

### 8.4 DBDefs check — map/area tables in the build vs our export

WoWDBDefs `definitions/` has **1,351 `.dbd`**; 293 match map/area/UI/world/art keywords; **36 are absent from our export**. The export and Forge's client list agree (1,161), so absence is a property of this build, not just our exporter. Map-art-relevant absent schemas:

`WorldMapArea`, `WorldMapContinent`, `WorldMapTransforms`, `DungeonMap`, `DungeonMapChunk`, `UiMapPOI`, `AreaAssignment`, `AreaGroup`, `AreaPOISortedWorldState`, `LFGDungeonExpansion`, `TrophyInstance`, `WorldSafeLocs`, `WorldState`, `WorldStateUI`, `UiTextureAtlasElementOverride`, `LivingWorldObjectTemplateModel`.

The remaining 20 are char/camera/audio/mount/scheduled-state schemas (e.g. `CharHairTextures`, `CameraShakes`, `ScheduledWorldState*`, `Tabard*Textures`, `Startup_Strings`, `RacialMounts`, `ItemToMountSpell`) — not map art.

**No skipped table in our export carries a map-art key that we then fail to use**: the map-art keys live in `UiMap*`/`WorldMapOverlay*`/`WMOMinimapTexture`, all present and all exported. The absent `WorldMapArea`/`DungeonMap` schemas would have added map-area/dungeon-floor geometry, but they are not in this build's client root (FDID-not-in-root), so their absence is a build fact, not an exporter gap.

### 8.5 `forge data build` and the grid

- `forge data build` (reused from the prior spike, re-run into `forge-out/data-forever`): 34.6 MiB — 6,249 quests, 15,927 NPCs, 10,986 objects, 26,909 items, **60 zones** (keyed by UiMap id), 53/59 map frames (era/forever), 75 factions, **`instances.json` empty**. **None of the 60 is an instanced area**; the only numeric overlap with the 47 is key 1417, which is the UiMap Arathi Highlands, not `AreaTable` 1417 (SunkenTemple).
- `forge build --until data` initially aborted before the grid (`data/forever/map-frames.json not found`). With the built data symlinked to `polestar/data/forever`, the **grid stage runs**: `grid: wowf 1.60.1.71542`, `Eastern Kingdoms (0): 736 tiles`, **736 tiles / 31,790,891 walkable surfaces / 5,471,647 falls / 75,371 nodes / 437,039 regions in 284.2 s**, then `Kalimdor (1): 988 tiles` started. Output: `grid/tiles/<map>/<zone>_<tile>.{area,nav,walls}.gz` — per-tile walkable/navmesh/wall grids (2,702 files in the partial EK tree, 427 MB at last check).
- **What this is:** world terrain geometry (ADT-derived), usable to render a derived plan-view/schematic for **world zones**. **What it is not:** instanced floor geometry — dungeons have no ADT, so the 31 cannot come from the grid. The full multi-zone run was still in progress when this doc was written; the structural conclusion does not depend on completing it.

### 8.6 Forge verdict for this card

- **Useful:** as an independent index/manifest (44 dungeon loading-screen entries; 45 world-zone overlay paintings) and as a cross-check on table coverage (1,161 = ours; the 8 named tables absent from the client).
- **Not useful for the 47:** no geometry for instanced areas, no new tables, no extractable imagery for the 31's loading screens, and its `data/forever` model is world-only.
- **Keep Forge external and pinned** (GPL-3.0-only); do not vendor code and do not replace our exporter. The grid stage is a candidate tool for **world-zone** schematics, not for these 31.

---

## 9. Q5 recommendation — locate no-art behaviour, per group

Use the existing explicit states (`no_uimap`, `area_not_in_client_table`) from `MAPS-V1-SPIKE` §1.2; never a blank/empty map.

| Group | Ids | What exists | Recommended locate no-art behaviour | Next card? |
| --- | --- | --- | --- | --- |
| **A — WMO structure tiles** | 17 (10 `both` + 7 `wmo-only`: 25, 209, 491, 718, 719, 721, 722, 1477, 1581, 2017, 2057, 2100, 2159, 2557, 2677, 3428, 3456) | 837 WMO rows / 64,296 texture rows / 1,305 FDIDs; floor-plan modules 128×256 & 256×256; block extents 0–5, heavy reuse | **Schematic grid + table-only.** Optional info line: "structure tiles available: N FileDataIDs (not composed)". Do **not** ship a composed map. | Optional 1-day feasibility spike only if the owner wants a plan view: composite 1477 / 2017 / 2557 (largest FDID counts) and judge readability; if the mosaic is not readable, stop. Not a assumed-value card. |
| **B — Map row, screen absent** | 11 map-only (717, 1337, 1583, 1584, 1977, 2257, 2437, 2717, 2917, 2918, 3429) | A `Map` row + 1–2 narrow loading-screen refs; **0 extractable** | **Schematic grid + table-only**; do not fetch or proxy. | No |
| **C — neither** | 3 (796, 1176, 1417) | No map, no WMO, no POI | **Schematic grid + table-only**, explicit "no map data in this build". | No |
| **D — not in AreaTable** | 16 (1585, 10007, 10011, 10012, 10020, 10022, 10023, 10024, 10025, 10026, 10027, 10030, 10032, 10073, 10074, 10089) | Zero client map/area rows; world-layer NPC/object spawns only (1585 79/21; 10022/10025/10027 20+ NPCs; rest ≤3 or 1 object) | **Table-only** + `area_not_in_client_table`; do not invent a map. Flag the world-layer-only content as a data-quality item. | Separate data-quality card (not map art) |

**Summary for the owner:** none of the 47 can get a real map from this build. 17 have structure tiles that are a texture library, not a plan; 11 have a loading-screen reference that is not in the CASC; 3 have nothing; 16 have no client area record at all. The locate fallback should be schematic + table everywhere, with the group differences carried as metadata/prose ("structure tiles available" vs "no map data"), not as different visuals.

**Would change the verdict:** (a) a CASC/key check showing the 1318xx screens are present under another build/locale (then re-test extraction); (b) a compositing spike showing the WMO tiles read as a plan; (c) a build pin where `WorldMapArea`/`DungeonMap` exist (they do not here).

---

## 10. Boundaries, risk, and what I did not do

- `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md` §2's 2026-12-22 extension covers **any artwork we can pull from the client data**, display-only, from a sidecar outside the repo, never committed, no downloads/asset packs, paused/removed on takedown. **This card applies as-is:** it extracts nothing into the repo, writes no art files, and changes no gate. If a future card composites the 17 ids' WMO tiles into a sidecar, that remains within §2's scope (client artwork, display-only, sidecar outside repo) but adds a **derived composite** asset class — note it for the owner; do not edit the gate doc.
- **New risk noted, not accepted:** none beyond the existing scope. The main operational risk is treating a texture library as a map (misleading users); the recommendation above avoids that by not composing.
- Not done here: no art extraction into the repo, no downloads, no asset pack, no repo code changes, no gate-doc edits, no commits to the shared checkout. The only repo change is this markdown file, committed by explicit path in the card workspace.
- The Forge grid run wrote outside the repo (`forge-out/`, 304 MB+ at the time of writing) and a symlink in the external Polestar checkout (`polestar/data/forever`). Neither is in git.

---

## 11. Reproduction (card workspace)

```
# export census / matrix (read-only)
python3 analyze1.py      # DBDefs vs export, curated table census
python3 analyze2.py      # 47-id AreaTable/Map/POI/WMO presence
python3 analyze4.py      # 114-set, 16-id world content, 1417/2159 collisions, LS join
python3 matrix.py        # per-id matrix + 16-id content + UiMap collisions
python3 wmo.py           # WMO block extents + ArtFiles keying

# extraction (outside repo)
nicextract <install> casc-out/lsall <60 loading-screen FDIDs>     # 8 BLP2 / 52 fail
nicextract <install> casc-out/t3 271420 216516 444818              # controls + WMO samples

# Forge
forge gamedata list --defs /home/ian/notthott-external/WoWDBDefs
forge data maps art | forge data maps overlays      # -> forge-out/ArtFiles.lua, ZoneArtOverlays.lua
forge data build --root <polestar> --out forge-out/data-forever --defs <WoWDBDefs> --forever-tables client
forge build --until data --out forge-out/build2 --checkout <polestar> --root <polestar>
```

**Count ledger (pinned 1.60.1.71542):** `UiMap` 60 · `UiMapXMapArt` 60 · `UiMapArt` 144 (60 + 84 unreferenced) · `UiMapArtTile` 1,672 (687 referenced) · `UiMapAssignment` 61 (54 with `AreaID>0`) · `WorldMapOverlay` 1,081 (580 on the 60) · `WorldMapOverlayTile` 1,739 (1,714) · `AreaTable` 1,421 · `AreaPOI` 372 · `Map` 81 (29 keyed, 63 instanced) · `LoadingScreens` 62 (60 distinct FDIDs; 22 rows/21 ids for the 31) · `WMOAreaTable` 52,737 · `WMOMinimapTexture` 97,172 · for the 31: 837 WMO rows / 64,296 texture rows / 1,305 FDIDs / 17 ids · for the 16: 0 client rows, world content 79/21 (1585), 23/8 (10022), 21/5 (10025), 24/1 (10027), 6/0 (10023), 3/0 (10024, 10026, 10074), 1/1 (10073), ≤2 object-only (the rest).

**Limits:** the 16-id content counts come from the community world layer (QuestieDB v2), not the client; the 8 unkeyed named-map→id correspondences are directory-based inferences; the grid run was partial when this doc was written; the 4-row `Map` difference between Forge's export and ours was not explained. None of these gaps changes the Q5 verdict, but they are named so the next worker does not inherit them as facts.