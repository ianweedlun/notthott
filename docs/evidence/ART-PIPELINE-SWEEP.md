# Art Pipeline Sweep — every client art type: sources, extraction cost, serving plan, legal posture

**Status:** research deliverable (docs only). Written 2026-12-22 for card `t_acda6c8f`.
**Scope of this card:** one landscape doc that gates all per-type deep dives. It is not an
implementation, a brief for a build card, or a change to any sidecar, server, or plan doc.
**Commit policy:** this is the only file committed for this card, by explicit path. No
`server.py`, no sidecar writes, no code, no cards, no deploy.

**Pins**

| Layer | Pin |
| --- | --- |
| Client | `wowf` **1.60.1.71542**, `enUS`; Wine install root `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft` (`.build.info` at the root; the running version folder is `_forever_`); build key `8974db196b2e67b4609f41ce1a88f552` |
| Client export | `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` — 1,165 tables (1,161 data + `_meta`/`_tables`/`_columns`/`_hotfixes`), `dbcache_status=applied`, built 2026-12-22T01:34:11Z, defs commit `3a7954cfb8ee4f1132c83cd1859753294ee8964b` |
| Extractor | `/home/ian/notthott-icons/nicextract` (Go; reads CASC through `bnema.dev/forever-db/pkg/casc` and decodes BLP2 itself) |
| Sidecars | `/home/ian/notthott-icons` (5.2 MB, 6 icons, `icons-map.json`) and `/home/ian/notthott-maps` (161 MB, 60 maps, `manifest.json`, `extract_cardA.py`, `extract_full.log`) |
| Forge (external, pinned) | `forge 0.2.0 (c2aa758c3)`, `/home/ian/notthott-external/polestar`; WoWDBDefs @ `8121761b42268d411e6bc2a3c9294e0c93c609e3` |
| World layer (context only) | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (QuestieDB `5a68449a377a…`, target 1.60.1.69893) |

**Evidence tags.** `[measured]` = queried/observed on the pinned install or export in this
run. `[prior]` = carried from a named dated doc; not re-measured here. `[inference]` = my
interpretation, labeled as such.

---

## 0. Evidence base — what is already settled, and what this doc adds

This card explicitly starts from prior evidence and does not re-measure what has been
measured. The ledger below is the boundary; every number in this doc that is not
`[measured]` in §1–§7 comes from one of these records.

| Prior record | What it settles | What it does **not** settle |
| --- | --- | --- |
| `docs/evidence/MAPS-V1-SPIKE.md` (e81464f) | 60 `UiMap` rows; 60/60 have `UiMapXMapArt`; 1,421 `AreaTable`; 1,066 areas resolve to a UiMap via parent chain; 54 direct `UiMapAssignment` rows with `AreaID>0`; 114 record zones; 67 resolve to a UiMap; 31 `no_uimap`; 16 absent from `AreaTable`; top-20 zone table; at the time of that spike the sidecar held 8 PNGs | It measured an earlier sidecar state (8 PNGs), not the current 60-zone sidecar; it did not measure icon, model, loading-screen, or UI/texture cost |
| `docs/evidence/MAP-ART-SPIKE.md` | BLP2→PNG recipe; 256² tiles stitch to 1024×768, layer is a 1002×668 top-left crop (proven three ways); overlays paste raw at `(OffsetX, OffsetY)`; pins map to layer pixels; 687/687 base-tile and 1,714/1,714 overlay-tile FDIDs decode; 7 zones composited; 85 tiles extracted | It did not run the full 60-zone export, did not measure model/icon/loading-screen cost, and did not address 3D |
| `docs/evidence/MAP-ART-DISCOVERY.md` (attachment id 1076 on `t_573ad86e`, 30,235 bytes; commit `3439cd5` is **not present** in the shared checkout — `git show 3439cd5:…` fails with `invalid object name`) | The 31 `no_uimap` + 16 not-in-`AreaTable` ids = 47; 0 of 47 have extractable map art; 21 of 31 have a `Map` row (22 rows) and all 22 loading-screen FDIDs (131818–131886) fail with `key not found in local storage`; 17 of 31 have WMO texture rows (837 `WMOAreaTable` rows / 64,296 `WMOMinimapTexture` rows / 1,305 distinct FDIDs / 24 WMOIDs) that are a texture library, not a plan; the 16 have zero rows in every map/area table; Forge adds manifests, not geometry; count ledger | It did not cover icons, 3D models, UI textures, or serving/cache headers; its `Map` 77-row vs export 81-row difference is flagged, not resolved |
| `CLIENT-COVERAGE.md` | Client-table coverage for entities; `Item` 32,080 (icon non-zero 30,462); `SpellMisc` 33,167 (icon non-zero 33,025 / 32,914 distinct spells); `Map` 81; `UiMap` 60; `UiMapArt` 144; `UiMapArtTile` 1,672; `UiMapXMapArt` 60; `UiMapAssignment` 61; `WorldMapOverlay` 1,081; `WorldMapOverlayTile` 1,739; 1,161 data tables; 14,238 `CreatureDisplayInfo`; 493 `Achievement` | It is an entity-coverage census, not an extraction-cost/serving/legal analysis; two icon counts are off by one from direct distinct queries (see §2.2) |
| `references/icon-sidecar.md` | The working recipe: install root, `nicextract`, BLP2 header layout, FDID sources (`Item.IconFileDataID`, `SpellMisc.SpellIconFileDataID`), `:8125` serving and verification | It covers 6 icons and the recipe, not the full 4,539-FDID set, 3D, maps, or legal scope |
| `docs/evidence/FORGE-RUN-SPIKE.md` | Forge 0.2.0 reads this client (DBCache.bin build 71542, 172,569 entries), exports 1,161 tables equal to ours, builds `data/forever` (34.6 MiB; 26,909 items), and its `data maps art`/`overlays` are manifest emitters | It establishes that Forge is a data/manifest tool, not a mesh decoder; it does not test M2/WMO decoding (no such stage exists) |
| `docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md` | The v1 map UI contract and the brief's asset budget (WebP ≤400 KB) | The brief's budget is unmet by the current 191 KB max / 141 KB median WebP only in the sense that it was a target, not a measured ceiling; this doc records actuals |
| `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`, `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md`, `ART-AND-TAKEDOWN-POLICY.md` | Owner risk posture and the 2026-12-22 extension; the operational inclusion/takedown policy | They do not address derived composites, 3D meshes, font atlases, or serving cache headers (see §8) |

**What this doc adds:** a cross-type ledger (where each type lives, exact ID counts from our
export, extraction measured on this install, serving deltas per type, legal gaps, product
fit), a 3D feasibility section built from the export's schema and the toolchain audit, and
a verdict + card split so the next wave can be cut. It does not re-run the 60-map compositing
or the 6-icon sidecar; it measures an icon sample and queries the export.

**Provenance note.** `3439cd5` is absent from this checkout (the commit was never landed
here). `docs/evidence/MAP-ART-DISCOVERY.md` was read from the attachment on `t_573ad86e`. Nothing in this
doc edits that record or any other dated evidence record.

---

## 1. Pins, scope, and toolchain audit

### 1.1 What this card measures

For each of the six requested art types: (a) where it lives in CASC/DB2 (table + FileDataID
fields) and the count of in-scope IDs from our export, joined against sidecar manifests where
they exist; (b) extraction tool, output format, per-asset and total size estimate for the
in-scope set, and extraction runtime; (c) serving deltas to the existing sidecar pattern
(icons `:8125`, maps `:8125`/`:8123` target); (d) legal/boundary posture and anything new the
current acceptance does not cover; (e) product fit and a cost/benefit verdict.

### 1.2 What actually reads this install

| Tool | Status on this box | What it reads / writes | Evidence |
| --- | --- | --- | --- |
| `nicextract` (Go, forever-db `pkg/casc`) | Works; this is the pinned reader | CASC → BLP2 bytes → PNG; BLP2 encodings 1/2/3, DXT1/3/5, palette/raw; prints `BLP2 enc=… WxH` | 500-item sample extracted in 0.668 s (§2.3); 4 achievement FDIDs extracted; map pipeline extracted 1,659 FDIDs with 0 failures (`extract_full.log`) |
| Forge 0.2.0 (polestar) | Works for data/manifests; **no model/mesh stage** | Client DB2/DBC/hotfix → CSV/`data/forever` JSON; `forge data maps art|overlays` emit Lua manifests of FileDataIDs, not meshes | `forge --help` command list has no model command; `docs/evidence/FORGE-RUN-SPIKE.md`; `docs/evidence/MAP-ART-DISCOVERY.md` §8.3 |
| `wow.export` | **Not installed** (`which` → not found) | — | `which wow.export wbs forge` returned nothing for wow.export/wbs |
| `wbs` | **Not installed** | — | same |
| cascette-rs (Rust) | Present at `/home/ian/notthott-external/cascette-rs`; no M2/WMO decoder in the crates | CASC install/metadata/listfile plumbing; not a mesh reader | grep for M2/WMO readers found only install/download/metadata references |
| forever-db CLI | Exports tables only, not assets | DB2 → SQLite/CSV | `references/icon-sidecar.md` |

The install root is the **parent** directory that contains `.build.info`; `_forever_` is the
version folder. Passing `_forever_` to `nicextract` fails verbatim:

```
detect install: WoW Forever not found in
/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_:
open .../_forever_/.build.info: no such file or directory
```

The same tool then works with the parent root. This is a real operational gotcha for any
rerun, not a tool defect.

### 1.3 Export census

1,161 data tables in the export; Forge's client list is also 1,161 (0 Forge-only, 0
ours-only among data tables). The export adds only the four meta tables. Model/sound/UI
tables present include `ModelFileData`, `CreatureModelData`, `ComponentModelFileData`,
`ComponentTextureFileData`, `ItemDisplayInfo`, `ItemDisplayInfoModelMatRes`,
`ItemAppearance`, `ModelProperties`, `WMOAreaTable`, `WMOMinimapTexture`, `LoadingScreens`,
`UiTextureAtlasElement`, `UiTextureAtlasMember`, and the `Sound*`/`Voice*`/`ChrCustomizationVoice`
tables. Tables absent from this build include `WorldMapArea`, `WorldMapContinent`,
`WorldMapTransforms`, `DungeonMap`, `DungeonMapChunk`, `UiMapPOI`, `AreaAssignment`,
`AreaGroup` (per `docs/evidence/MAP-ART-DISCOVERY.md` §8.4 and the export/Forge agreement).

### 1.4 Extraction runtimes recorded here

| Operation | Runtime | Result |
| ---: | ---: | --- |
| 500 icon FDIDs (item+spell, 64×64) | 0.668 s real (0.496 u / 0.217 s) | 500 PNGs, 2.82 MB, 0 failures |
| 4 achievement `IconFileID` samples | <1 s (same process) | 4 PNGs, 4.4–6.7 KB, 0 failures |
| Full 60-map compositing pass (1,659 FDIDs, tiles + overlays) | ~4 min wall (file timestamps 19:53→19:57) | 60/60 OK, `FAILURES: {}` |

The full-map runtime is inferred from the log/artifact timestamps, not from a stopwatch in
the log; the icon and achievement numbers are direct measurements.

---

## 2. Type 1 — Item/spell/achievement icons

### 2.1 Where it lives (DB2/CASC) and counts

| Table | Key field | Rows | Non-zero | Distinct FDIDs | Notes |
| --- | --- | ---: | ---: | ---: | --- |
| `Item` | `IconFileDataID` | 32,080 | 30,462 | **3,436** | item icon; 23 scoped items have icon 0 (`CLIENT-COVERAGE.md`) |
| `ItemAppearance` | `DefaultIconFileDataID` | 9,128 | 9,123 | **1,304** | display-specific appearance icon; separate FDID space from `Item.IconFileDataID` |
| `SpellMisc` | `SpellIconFileDataID` | 33,167 | 33,025 | **2,490** | spell icon; `Spell` has 33,188 rows, so ~274 spell IDs have no icon |
| `SpellMisc` | `ActiveIconFileDataID` | — | — | **55** | active/overwriting icon variant |
| `Achievement` | `IconFileID` | 493 | 474 | **104** | column is named `IconFileID`, not `IconFileDataID`; sampled values are valid 64×64 BLP2 FDIDs |

CASC: these are BLP2 files, predominantly 64×64; observed encodings DXT1, DXT3, DXT5, and
palette/raw variants. The icon sidecar work verified BLP2 offsets (`version` is a uint32 at
offset 4; single-byte fields start at 8) and decodes DXT1/3/5, palette, and raw BGRA.

`[prior]` `CLIENT-COVERAGE.md` records 3,437 distinct item icons and 2,491 distinct spell
icons; direct `COUNT(DISTINCT …)` on this export returns **3,436** and **2,490**. The one-row
difference is treated as a NULL/zero handling difference; this doc uses the direct query and
flags the delta rather than silently picking one.

### 2.2 In-scope ID set and sidecar join

From our export, the in-scope icon FDIDs are:

- item + spell union: **4,539 distinct FDIDs** (1,387 overlap between item and spell icons);
- adding `ItemAppearance.DefaultIconFileDataID`: **4,781 distinct**;
- plus 55 `ActiveIconFileDataID` values (some may already be in the union; not unioned here
  to avoid inflating the count) and 104 `Achievement.IconFileID` values (a separate, much
  smaller set).

The live icon sidecar `/home/ian/notthott-icons` holds **6 icons** (3 item, 3 spell) with
`icons-map.json` (2,175 bytes), plus 6 BLP originals and the extractor; the directory is
5.2 MB. That is **6 / 4,539 ≈ 0.13%** of the item+spell union. The manifest is a sample
manifest, not a full set: it records `fileDataID`, `png`, `kind`, `entity_id`, `name`,
`blp_encoding`, `size`, plus build/locale/install/decoder/server metadata.

`[prior]` The sidecar work established that the brief-provided FDID for item 25 was wrong and
the DB is authoritative; item 23 does not exist in `Item`/`ItemSparse`. The same rule applies
here: counts come from the DB, not from a task brief.

### 2.3 Extraction (measured)

- **Tool:** `nicextract <installRoot> <outDir> <fdid>…`, BLP2→PNG, no install needed beyond
  the read-only CASC. It is the same binary used by the map pipeline.
- **Output:** one PNG per FDID, named `<fdid>.png`; 64×64 for the observed icon set.
- **Per-asset size (measured):** 500-FDID sample = 2.82 MB total, min 2,785 B, max 7,761 B,
  average ≈ 6 KB (2.8–7.8 KB). 4 achievement samples: 4,410–6,701 B.
- **Total estimate for the in-scope set:** 4,539 FDIDs × ≈5.64 KB ≈ **25.6 MB**; 4,781
  (including appearance icons) × ≈5.64 KB ≈ **27.0 MB**. These are linear extrapolations
  from the 500-sample mean, not a full extraction; the mean is stable across encodings
  (DXT1/3/5) in the sample.
- **Runtime:** 0.668 s for 500 → ≈1.34 ms/FDID → **≈6.1 s for 4,539**, ≈7.0 s for 4,781,
  including process startup. The full set is a few seconds of CPU; the cost is manifest
  generation and review, not extraction.
- **Failures:** 0 in the 500 sample and 0 in the 4 achievement samples. The map pipeline's
  1,659-FDID run also reported 0 failures. No BLP decode failures were observed for icons.

### 2.4 Serving — extend the existing `:8125` sidecar

Current pattern (verified live): `python3 -m http.server`/`serve.py` rooted at
`/home/ian/notthott-icons`, bound `0.0.0.0:8125`, with `Access-Control-Allow-Origin: *` on
every response. Files are named by FileDataID (`135349.png`), so an entity maps to an icon by
FDID. Observed headers: `HTTP/1.0 200`, `Server: SimpleHTTP/0.6 Python/3.14.8`,
`Content-type: image/png`, `Content-Length`, `Last-Modified`, `Access-Control-Allow-Origin: *`
— **no `Cache-Control`, no `ETag`, HTTP/1.0**.

What changes per type:

- **Path/namespace:** unchanged — `/{fileDataID}.png` under the same root. Item, spell, and
  appearance icons share one FDID namespace; no prefix change is needed. Achievement icons
  use the same FDID namespace even though the DB column is `IconFileID`, so they can live in
  the same tree with a manifest section.
- **Manifest:** promote `icons-map.json` from a 6-entry sample to a full manifest with
  `schema`, `build`, `locale`, `source`, `decoder`, `counts` (item/spell/appearance/achievement),
  per-FDID `{fdid, png, kind, entity_id, blp_encoding, width, height, bytes, sha256}`, and an
  explicit `missing` policy (see below). Keep the manifest outside the repo and version it by
  build pin.
- **Cache:** add HTTP/1.1, `Cache-Control: public, max-age=31536000, immutable` for
  `*.png` (FDID-named files are stable within a build pin), `ETag` + `If-None-Match`/`304`,
  and a short `max-age=60` (or `no-cache`) for the manifest so a new build pin invalidates
  without a deploy. The current stdlib server sends none of this; a static server (nginx/
  Caddy/openresty) or a small handler should own the headers.
- **Missing icon states:** 23 `Item` rows have icon 0 and ~274 spell IDs lack an icon. Serve a
  typed 404 or a generated neutral placeholder (not client art) and let the page render a
  text/initial fallback; never a blank `<img>` and never a fetch of a wrong FDID. The manifest
  should carry an `icon_missing` list so the server/UI can distinguish "zero in client" from
  "not yet extracted".
- **No downloads/asset pack:** serve images for page display only; no ZIP, no bulk endpoint,
  no download button. The manifest is metadata, not an asset pack.

### 2.5 Legal posture (type-specific)

Icons are the oldest and narrowest use case: selected client artwork, display-only, served
from a sidecar outside the repo, never committed, no downloads/asset pack, paused/removed on
takedown. This is squarely inside `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md` §2 and
`docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md` §2. The only new item is the **full-scale manifest + cache
headers**, which is operational, not a new asset class; no new legal risk is created by
serving the same class of art at 4,539 FDIDs instead of 6, provided the sidecar stays outside
the repo and the asset list is recorded for audit. `[inference]` If the manifest ever ships
inside the repo or a build, that would cross the "no client art in code/build/source" line;
keep it outside.

### 2.6 Product fit and cost/benefit

- **Item tooltips:** live and already use icons (`Item.IconFileDataID`). Full-scale icons
  directly improve every item page/tooltip.
- **Spell pages:** live; currently the spell icon is not wired — `PAGES.md` line 120 says
  "icon (no spell-icon column/table in this export)", but `CLIENT-COVERAGE.md` and the DB
  show `SpellMisc.SpellIconFileDataID` (33,025 non-zero / 2,490 distinct). The DB is
  authoritative; the page should add the icon field. `[prior]` conflict, resolved by the DB.
- **Item sets:** bonus spells and slots exist; icons would flow through the same spell/item
  icon namespace.
- **Achievements:** 493 rows / 474 icons, but `PAGES.md` calls achievements **not shippable**
  (client residue, unverified, no live-content references). Including 104 achievement icons
  is therefore optional and should not gate the scale-out; it can be a manifest section only.
- **Cost/benefit:** low cost (seconds of extraction, ~26 MB, a manifest, cache headers) and
  high benefit (item tooltips + spell pages, the two highest-demand entity kinds). **Verdict:
  justified — scale-out is the highest-value/lowest-cost art card.**

---

## 3. Type 2 — Zone/dungeon maps + WMO floor plans

### 3.1 Where it lives (DB2/CASC) and counts

| Table | Key | Rows | In-scope use |
| --- | ---: | ---: | --- |
| `UiMap` | `UiMapID` | 60 | 60 maps: types 1×1, 2×4, 3×51 (zones/cities), 6×4 (battlegrounds). **No dungeon/instance type.** |
| `UiMapXMapArt` | `UiMapID` → `UiMapArtID` | 60 | 60/60 maps have art |
| `UiMapArt` | `UiMapArtID` | 144 | 60 referenced + 84 unreferenced (do not join raw) |
| `UiMapArtTile` | `UiMapArtID`, `RowIndex`, `ColIndex`, `LayerIndex`, `FileDataID` | 1,672 | 687 referenced by the 60 arts; 985 serve unreferenced arts |
| `UiMapAssignment` | `UiMapID`, `AreaID`, `Region_0..5`, `UiMin_0/1`, `UiMax_0/1` | 61 | 54 rows with `AreaID>0`; 61/61 resolve `UiMap`+`Map` |
| `UiMapArtStyleLayer` | `UiMapArtStyleID` | 6 | style 1 (1002×668 from 256² tiles) and style 4 (512² single tile) |
| `WorldMapOverlay` | `UiMapArtID`, `TextureWidth/Height`, `OffsetX/OffsetY`, hit rect, `AreaID_0..3` | 1,081 | 580 on the 60 arts; 15 maps have none |
| `WorldMapOverlayTile` | `WorldMapOverlayID`, row/col, `LayerIndex`, `FileDataID` | 1,739 | 1,714 attach to the 60 arts |
| `Map` | `MapID`, `AreaTableID`, `LoadingScreenID`, `InstanceType`, `MapType`, `Directory` | 81 | 29 with `AreaTableID`; 63 instanced; 1 map ID (3002) has no `Map` row per `PAGES.md` |
| `LoadingScreens` | `ID`, `NarrowScreenFileDataID`, `WideScreenFileDataID`, `WideScreen169FileDataID`, `MainImageFileDataID`, `LogoFileDataID` | 62 | 60 distinct non-zero FDIDs; 47 narrow, 15 main, 1 logo, **0 wide** |
| `WMOAreaTable` | `WMOID`, `AreaTableID`, `WMOGroupID` | 52,737 | world-model objects per area; 837 rows for the 31 ids |
| `WMOMinimapTexture` | `WMOID`, `GroupNum`, `BlockX`, `BlockY`, `FileDataID` | 97,172 | 53,520 distinct FDIDs, 3,102 WMOIDs (whole table); for the 31 ids: 64,296 rows / 1,305 FDIDs / 24 WMOIDs |

Keying traps (all `[prior]` from `docs/evidence/MAP-ART-DISCOVERY.md` §6, verified against the export schema):

- `AreaID` ≠ `UiMapID` ≠ `MapID`. Example: 1417 is `AreaTable` SunkenTemple but `UiMap`
  1417 is Arathi Highlands; 2159 is `AreaTable` OnyxiasLair with no `UiMap`/`Map` but an
  unreferenced `UiMapArt` entry (2159).
- `Map.AreaTableID` is sparse (29/81); 52 instanced maps have 0. A naive join misses named
  maps.
- `WMOMinimapTexture` is keyed by WMO, not area; the area join is
  `WMOAreaTable(WMOID) → AreaTableID`.
- `UiMapArtTile` is not a map index: 1,672 rows, only 687 referenced; join through
  `UiMapXMapArt` only.
- 717 has two maps/screens (34/35 → 194/23); any per-area join must be one-to-many.
- The 16 not-in-`AreaTable` ids have **0 rows** in `AreaTable`, `Map`, `WMOAreaTable`,
  `WMOMinimapTexture`, `AreaPOI`, and every other map/area table.

Dungeons/instanced areas: the client's 60-`UiMap` set has **no dungeon/instance map at all**
(types 1×1, 2×4, 3×51, 6×4). The 31 `no_uimap` ids are instanced dungeon/instance areas;
17 have WMO texture rows, 11 have a `Map` row + loading-screen ref, 3 have neither. The 16
have no client area record. This is the core product fact: **map art exists for 60
world/city/BG maps and for nothing instanced.**

### 3.2 Extraction (measured/prior, not re-run)

- **Recipe:** `nicextract` per FDID → 256² tiles stitched at `(ColIndex*256, RowIndex*256)`
  into a 1024×768 canvas → crop to the 1002×668 layer (top-left; right 22 cols / bottom 100
  rows are black padding) → paste each overlay patch raw at `(OffsetX, OffsetY)`, cropped to
  `TextureWidth×TextureHeight`, alpha-composited → pins at `(pct/100 × 1002, pct/100 × 668)`.
  This is the proven recipe from `docs/evidence/MAP-ART-SPIKE.md`; the 1002×668 layer was proven three ways
  (black padding boundary, overlay geometry max 1002×669, landmarks under the correct mapping).
- **Tile decode:** 687/687 base-tile FDIDs and 1,714/1,714 overlay-tile FDIDs decode with
  `nicextract` (`docs/evidence/MAP-ART-SPIKE.md`; brief probe). `[prior]`
- **Full sidecar run:** `extract_full.log` records `extract: 1659 fdids, 0 to fetch` and
  60/60 `OK`, `FAILURES: {}`; PNG 67.38 MB total (max 1,244 KB, avg 1,097 KB), WebP 8.69 MB
  (max ≈191 KB, avg 141 KB), 580 overlays, 57 style-1 + 3 style-4, manifest 60 zones.
  `[measured]` from the sidecar/manifest; the ~4-minute wall is from the 19:53→19:57
  artifact timestamps, not a logged stopwatch.
- **Loading screens:** 0/22 for the 31 ids (all narrow, FDIDs 131818–131886) fail with
  `key not found in local storage`. Across all 60 distinct LoadingScreens FDIDs: 8 extract
  (7950679, 7963775–7963782, 8423398), 52 fail (38 key-not-found, 7 not-in-root, 7
  bad-magic raw). None of the 8 belongs to a 31-id map. `[prior]` verbatim from
  `docs/evidence/MAP-ART-DISCOVERY.md` §7.
- **WMO textures:** 3 samples extract (128×256 and 256×256 DXT1 modules), but block extents
  per area are 0–5/0–6 with up to 123 rows sharing one FDID — a reused texture library, not
  a contiguous zone grid. Composing them would produce a mosaic, not a readable floor plan.
  `[prior]` `docs/evidence/MAP-ART-DISCOVERY.md` §4; not composed in this card.

### 3.3 Serving — extend the existing map sidecar (`:8125`/`:8123` target)

Current sidecar `/home/ian/notthott-maps` (161 MB):

- `zone/art/<uimap>.png` — cropped master, 1002×668 (style 1) or 512×512 (style 4);
- `zone/art/<uimap>.webp` — same pixels, q80, max ≈191 KB, median ≈141 KB per `README-CardA.txt`;
- `zone/art-full/<uimap>.png` — full 1024×768 (style 1) / 512² canvas;
- `manifest.json` — 60 zones with build pin, per-zone `file`/`sha256`/`bytes`, `webp_*`,
  `overlays_count`, `assignments`, `canvas`, `layer`, `tile_size`, `grid`;
- `extract_cardA.py` — re-runnable pipeline; `.tilecache/` deleted after the run.

The app server (`toolkit/notthott/server.py` `_map_art_file`) accepts, in order,
`zone/art/<id>.png`, `zone/<id>.png`, then `<id>.png` under `--map-art-dir`, and falls back
to the schematic. It will therefore pick the **cropped** PNG first. `README-CardA.txt` warns
that the old server sizing expects the full 1024×768 canvas, so the cropped PNG would be
stretched ~2.2%. That is a serving-plan defect to fix before wiring, not an extraction defect.

Serving plan per type:

- **Format:** serve WebP as the primary (`image/webp`, max ≈191 KB, median ≈141 KB) with a
  PNG fallback; or point `--map-art-dir` at `art-full/` and keep the full canvas, if the
  page's existing sizing is retained. Do not mix cropped and full canvases per zone without
  recording which one the URL serves. The manifest should carry `served_variant: cropped|
  full` per zone.
- **Cache:** immutable per build pin for the image files (content/sha256 in the manifest),
  `ETag`/`304`, and a short revalidation for the manifest. Same header policy as icons.
- **Manifest route:** a `/map-art/manifest.json` (or `/api/map-art`) served same-origin,
  outside the repo, with build pin, 60-zone list, per-zone FDIDs/sha256/bytes/overlays, and
  an explicit `no_art` list for the 31/16 ids. The page must render the existing explicit
  states (`no_uimap`, `area_not_in_client_table`, schematic fallback), never a blank map.
- **Per-type changes:** overlays are composited into the master, not served as separate
  tiles; there is no per-overlay HTTP surface. 31/16 ids get no sidecar entry — that is a
  data state, not a 404 for a missing optional image. No downloads/asset pack; the 161 MB
  sidecar stays outside the repo and outside any build.
- **Note:** the current 161 MB includes both cropped and full-canvas PNGs plus WebP. Serving
  only WebP (or only `art-full`) reduces the live payload; the sidecar disk footprint is not
  the served payload. Record which variant is canonical to avoid the 2.2% stretch.

### 3.4 Legal posture (type-specific)

World-map textures/tiles and composed zone maps are client artwork; the 2026-12-22 acceptance
extension covers "any artwork we can pull from the client data" on display-only, sidecar-
outside-repo, no-download/asset-pack terms. The new item here is **derived composites**:
stitched tiles plus composited overlays are a derived asset class, not a single original
BLP. `docs/evidence/MAP-ART-DISCOVERY.md` §10 already flags that a future composite "remains within §2's
scope … but adds a derived composite asset class — note it for the owner." That note is
carried forward: the owner should record that composited/derived maps are in scope, and the
audit asset list should include the composite recipe (tile FDIDs, offsets, crop) so a takedown
can identify every derived file. `[inference]` Serving a composited map is not a new legal
category in the acceptance text, but it is a new **operational** category for the asset list
and takedown record.

### 3.5 Product fit and cost/benefit

- **Zone pages:** Wave 2 first (`t_3d898332`), currently explicitly "No map, no coordinates"
  (`PAGES.md` §124/§236). Maps v1 is in flight (`t_b6f33d48`) and the sidecar now has 60/60
  composited zones. This is the biggest product win per byte: the top-20 zones by volume are
  mostly without art in the earlier spike, and the full 60-zone set removes that gap for
  world/city/BG maps.
- **Dungeon/encounter pages:** Wave 2 third, but there is **no instance art** — 0 of 31/16.
  The dungeon page must keep the schematic + table-only state; map art cannot be promised
  there.
- **Cost/benefit:** extraction is already done (60/60, 0 failures); the remaining cost is
  serving format/cache work, the cropped-vs-full canvas decision, and no-art states. Low
  incremental cost, high benefit for world maps. **Verdict: justified for the 60 world/city/
  BG maps; not justified for instanced floors.** The deep dive is "serve/optimize + no-art
  states," not "extract more maps" (there are none).

---

## 4. Type 3 — 3D models (M2 character/creature/item, WMO world models)

### 4.1 Where it lives (DB2/CASC) and counts

| Table | Key | Rows | Distinct / notes |
| --- | ---: | ---: | --- |
| `ModelFileData` | `FileDataID`, `LodCount`, `GeoBox_0..5`, `ModelResourcesID` | 121,134 | 121,134 distinct FDIDs; `LodCount` 0–7 |
| `CreatureModelData` | `ID`, `FileDataID`, `WalkSpeed`, `RunSpeed`, collision/size fields | 1,199 | 1,072 distinct `FileDataID` |
| `ComponentModelFileData` | `ID`, `GenderIndex`, `ClassID`, `RaceID`, `PositionIndex` | 50,271 | **no `FileDataID` column** — component slot mapping, not a mesh registry |
| `ComponentTextureFileData` | `ID`, `GenderIndex`, `ClassID`, `RaceID` | 14,475 | same shape; texture slot mapping |
| `ItemDisplayInfo` | `ID`, `ModelResourcesID_0/1`, `ModelMaterialResourcesID_0/1`, `GeosetGroup_0..5`, `ItemVisual` | 42,698 | 8,622 non-zero `ModelResourcesID_0`; model-resource IDs, not FileDataIDs |
| `ItemDisplayInfoModelMatRes` | `ItemDisplayInfoID`, `MaterialResourcesID`, `ModelIndex`, `TextureType` | 11,239 | 2,821 distinct `MaterialResourcesID` (14,653–1,149,455) |
| `ItemDisplayInfoMaterialRes` | `ItemDisplayInfoID`, `MaterialResourcesID`, `ComponentSection` | 55,811 | 10,659 distinct `MaterialResourcesID` (24,672–1,149,449); 24,518 distinct `ItemDisplayInfoID` |
| `ItemAppearance` | `ItemDisplayInfoID`, `DefaultIconFileDataID` | 9,128 | 9,119 resolve `ItemDisplayInfo` |
| `ModelProperties` | `ID`, `FileDataID` | 1,517 | 1,492 distinct FDIDs; 1,312 exist in `ModelFileData` |
| `WMOMinimapTexture` | `WMOID`, `FileDataID` | 97,172 | 53,520 distinct FDIDs / 3,102 WMOIDs — **minimap textures, not meshes** |
| `WMOAreaTable` | `WMOID`, `AreaTableID` | 52,737 | world-model objects per area; no mesh FileDataID |
| `CreatureDisplayInfo` | display info | 14,238 | display metadata, not a model file (per `CLIENT-COVERAGE.md`) |
| `NPCModelItemSlotDisplayInfo` | slot/display | 53,126 | NPC model item slots, not meshes |
| `UiModelScene` / `UiModelSceneActor` | UI model scenes | 308 / 1,019 | adjacent UI 3D, out of scope here |

**The item-model traceability problem (measured):** `ItemDisplayInfo` carries
`ModelResourcesID_0/1` and `ModelMaterialResourcesID_0/1`; two link tables carry
`MaterialResourcesID` — `ItemDisplayInfoModelMatRes` (11,239) and
`ItemDisplayInfoMaterialRes` (55,811). Neither resolves cleanly to the exported model
registry:

- `ItemDisplayInfoMaterialRes.MaterialResourcesID` → `ModelProperties.ID`: **0 rows**;
  → `ModelFileData.FileDataID`: **560 rows** (≈1.0% of 55,811);
- `ItemDisplayInfoModelMatRes.MaterialResourcesID` → `ModelProperties.ID`: **0 rows**;
  → `ModelFileData.FileDataID`: **46 rows** (≈0.4% of 11,239);
- `ItemAppearance` → `ItemDisplayInfo`: 9,119/9,128 rows, but that chain stops at an
  ItemDisplayInfo whose model/material IDs do not resolve to an exported mesh FileDataID.

So the export has the material-resource link tables, but they resolve only a small fraction
of rows: 560/55,811 (≈1.0%) and 46/11,239 (≈0.4%) reach a `ModelFileData.FileDataID`.
Chaining those through `ItemAppearance` yields a **110-item / 102-model** slice — one model
per item in that slice, `LodCount` 0–6 — while the other ~24,161 distinct
`ItemDisplayInfoID` in the larger table do not resolve. So a 100-item slice **is**
constructible, but only for this resolvable subset; the broader item catalog is not. This is
a measured gap, not a guess.

The creature path is traceable: `CreatureModelData.FileDataID` → `ModelFileData`
(1,072 distinct models). WMO world meshes are keyed by `WMOID`/area, not by an exported
mesh FileDataID; only their minimap textures (`WMOMinimapTexture.FileDataID`) are FDIDs.

### 4.2 Extraction and tooling — the honest failure/limitation

- `nicextract` is a **BLP2-only** decoder (it prints a BLP2 header and writes PNG). It has no
  M2/WMO parser. There is no installed `wow.export` or `wbs` (`which` → not found), and Forge
  has **no model/mesh command**: `forge --help` lists build/doctor/data/gamedata/guide/judge/
  nav/diag/record/sim/walks/writer/release/changelog/i18n/version; `forge data` covers
  build/sources/check/itemdb/questdb/names/subzones/talents/maps/newquests/escorts/trainers/
  classspells/dungeons/travel/codex/gear/professions/sim-inputs/pack/fetch. `forge data maps
  art` and `overlays` emit FileDataID manifests, not geometry. Forge reads the client's
  DB2/hotfix and builds `data/forever`, but it does not decode M2/WMO binaries into meshes.
- cascette-rs is present but its crates contain CASC install/metadata/listfile plumbing, not
  an M2/WMO reader (grep found no model decoder).
- **Therefore:** no M2/WMO extraction was attempted, no per-asset size was measured, and no
  runtime is claimed. The only honest record is the tooling limitation above. Any size figure
  for M2/WMO would be a guess and is deliberately absent. `docs/evidence/MAP-ART-DISCOVERY.md` and
  `docs/evidence/FORGE-RUN-SPIKE.md` likewise record no mesh decode.

### 4.3 Size/feasibility for a meaningful slice

Registry counts only:

- 121,134 `ModelFileData` entries (many are LOD/component/UI/creature variants; this is a
  registry, not a count of unique rendered meshes);
- 1,199 `CreatureModelData` records → 1,072 distinct creature models;
- 55,811 + 11,239 item material-resource rows, of which 560 (≈1.0%) and 46
  (≈0.4%) resolve to a `ModelFileData.FileDataID`; chained through `ItemAppearance` that is
  a **110-item / 102-model** slice (one model per item, `LodCount` 0–6). The rest of the
  item catalog is not resolvable; sizes for the 102 models remain unmeasured (no M2 reader);
- 97,172 WMO minimap texture rows / 53,520 FDIDs — texture assets, not meshes;
- 52,737 `WMOAreaTable` world-model object rows — placement metadata, not meshes.

A 100-item-model slice is **not constructible from the export**. From the CASC it would
require (a) a name-based index of `.m2`/`.wmo` entries, (b) an M2 parser that handles
1.60.1.71542, and (c) a texture/material resolver. None is installed. Mesh+texture size for
100 items is therefore **not measurable on this box**; the doc refuses to invent a number.
Viewer options if the owner ever wants 3D: three.js with a GLTF/GLB pipeline, with an M2→GLTF
converter (Blender or a dedicated importer) as the translation layer. Drift risk: converters
lag client format changes; 1.60.1.71542 is a live private build, so a converter pinned to an
older expansion may misread LOD/attachment/soft-reference semantics; WMO→GLTF is lossy for
collision/flags/portal semantics; texture parity and per-model build pinning are ongoing costs;
and serving binary meshes raises the "no downloads/asset pack" boundary (must be same-origin
streaming, no zip, no bulk endpoint). `[inference]` The drift risk is the dominant cost, not
the renderer.

**Verdict: not worth it now.** The numbers say the registry is large, a 110-item/102-model
slice is resolvable (but only ~1% of item displays), the tooling cannot read the install,
and there is no consumer page. A "not worth it now" verdict is the correct output; a one-day
feasibility spike (one M2 reader + CASC name index + the 102-model slice) is the only
defensible next step, and it should be a separate, owner-approved card — not part of this sweep.

### 4.4 Legal posture (type-specific)

3D meshes are the clearest gap between the broad acceptance and the operational policy:
`ART-AND-TAKEDOWN-POLICY.md` §1 says art is "limited to selected icons and screenshots …
**No textures, models, or broader asset packs**," while `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`
§2 (2026-12-22 extension) says "any artwork we can pull from the client data is allowed" and
supersedes the earlier icons/screenshots-only limit. The operational policy has not been
updated to the extension, and its sign-off/next-review fields are blank. Models also raise
two questions the acceptance text does not answer: (a) **derived binary formats** (M2/WMO →
GLB/GLTF) are a transformation, not a verbatim asset; (b) WMO world models may carry
collision/physics/portal geometry, which is spatial data beyond a visual. `[inference]` The
owner should rule explicitly on (a) and (b) before any 3D sidecar exists; until then, models
remain outside the operational inclusion policy even though the broad acceptance covers the
artwork. This doc does not re-litigate the removed legal gates; it records the factual gap.

### 4.5 Product fit and cost/benefit

No page currently uses 3D models. Item pages could show a model as a new visual, spell pages
could show effect visuals (`SpellVisualKitModelAttach` 9,160 rows exist as metadata), and UI
model scenes (`UiModelScene` 308) exist, but none is wired and there is no viewer. The cost
is high (reader + index + converter + drift management + serving/streaming policy) and the
near-term benefit is a new surface with no measured demand. **Verdict: not justified now;
defer. If the owner wants 3D, cut a one-day feasibility spike, not a build.**

---

## 5. Type 4 — Loading screens

### 5.1 Where it lives and counts

`LoadingScreens` (62 rows): `NarrowScreenFileDataID` non-zero 47, `WideScreenFileDataID`
0, `WideScreen169FileDataID` 0, `MainImageFileDataID` non-zero 15, `LogoFileDataID`
non-zero 1 → **60 distinct non-zero FDIDs**. This build has narrow + main + logo only; no
wide screens. `Map.LoadingScreenID` joins to `LoadingScreens.ID`; for the 31 `no_uimap` ids
there are 22 rows / 21 ids (717 has two: maps 34/35 → screens 194/23), all narrow, FDIDs
131818–131886. The 16 not-in-`AreaTable` ids have no `Map`/loading-screen rows.

`[prior]` Forge's `ArtFiles.lua` (from wago.tools 1.60.1.70532) has 44 entries = 9 wide
(16:9) + 35 narrow (4:3), 43 distinct `LoadingScreenID`; `ZoneArtOverlays.lua` has 45
world-zone paintings, 572 overlay rows, 972 tiles, zero instanced entries. Those are
manifest/index builds from a different build pin, not this install's assets.

### 5.2 Extraction — recorded failure

All 22/22 loading-screen FDIDs for the 31 ids fail with `key not found in local storage`.
Across all 60 distinct FDIDs: 8 extract, 52 fail (38 key-not-found, 7 not-in-root, 7
bad-magic raw). None of the 8 belongs to a 31-id map. `[prior]` `docs/evidence/MAP-ART-DISCOVERY.md` §7.
This is a build/asset-availability fact, not a tool bug: the same `nicextract` reads icons,
map tiles, and WMO modules from this install. The wide screens in Forge's manifest are mostly
`not in root`/bad-magic too, with a few extracting (7963775/6/7/9/81/82).

### 5.3 Serving

No sidecar entries are justified for the 31/16: there is no extractable art. Serve the
existing explicit "no loading-screen art in this build" state (or omit the element); do not
proxy/fetch the 1318xx IDs and do not invent a placeholder that looks like client art. If the
8 extractable FDIDs ever matter, they are metadata-level assets outside the 47-id scope and
would need a separate manifest; they are not a product surface today.

### 5.4 Legal and product fit

Loading screens are client artwork, inside the broad acceptance, but there is no entity page
that displays them (login surface only), and none is extractable for the 47 ids. **Verdict:
not justified — no card.** The only defensible output is the documented negative (0/22, with
the verbatim failure) so a future build pin can re-test rather than re-litigate.

---

## 6. Type 5 — UI/border/font textures

### 6.1 Where it lives and counts

`UiTextureAtlasElement` 20,817 rows; `UiTextureAtlasMember` 20,685 rows (ID/`CommittedName`).
These are atlas metadata, not FileDataID rows; the underlying BLP textures live in CASC and
would need an atlas-element → texture FDID resolver that this card did not build. Font glyphs
are font data, not BLP art; borders/UI backgrounds would be BLP like icons. No in-scope
FileDataID count is claimed here because the export tables expose atlas IDs, not the FDID
mapping, and no sidecar or extraction run covers UI atlases. `[prior]` `PAGES.md` lists the
two atlas tables; this doc does not invent a count.

### 6.2 Extraction/serving/legal/product

- **Extraction:** same BLP2→PNG path in principle, but atlas slicing/UV is a different job
  from 1:1 icons; no measurement was made, and no tool in the pinned chain slices atlases.
- **Serving:** if ever, atlases should be served as sliced regions or a packed atlas with a
  manifest, not as one file per UI element; font textures are not art and should stay in the
  font pipeline. Same sidecar-outside-repo/no-download rules.
- **Legal:** textures are within the broad acceptance but **explicitly excluded** by
  `ART-AND-TAKEDOWN-POLICY.md` §1 ("No textures, models, or broader asset packs"), so this is
  another operational-policy gap, not just a product one.
- **Product:** no entity page uses UI/border/font textures; the surface is UI polish, not
  entity data. **Verdict: not justified now; revisit only for a UI-polish spike, and only
  after the operational policy is updated.**

---

## 7. Type 6 — Sounds/voice (mention only, out of scope)

Present in the export: `SoundAmbience` 308, `SoundBus` 85, `SoundEmitters` 1,790,
`NPCSounds` 202, `CreatureSoundData` 625, `ParticulateSound` 6, `SoundEmitterPillPoints`
1,722, plus `SoundKit*`/`SoundEnvelope`/`SoundFilter`/`SoundOverride` families and
`VocalUISounds`/`VoiceOverPriority`/`ChrCustomizationVoice`. `ModelSound*`, `ModelSoundAnimEntry`,
`ModelSoundEntry`, `ModelSoundOverride`, `ModelSoundSettings`, and `ModelSoundTagEntry` are
0 rows. No extraction, serving, or legal analysis is done here: sounds/voice are explicitly
out of scope for this card, and the pinned toolchain chain documented here is BLP-only, so it
would not read sound archives anyway. **Verdict: out of scope — no card.**

---

## 8. Legal/boundary posture — what the acceptance covers and what it does not

This section states facts once; it does not re-argue the gates the owner removed.

| Document | What it says | Coverage for this sweep |
| --- | --- | --- |
| `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md` (2026-12-22) | Legal gates (G1–G8, the NO-GO launch verdicts, pre-launch checklist) removed by owner decision; factual legal research retained in `PLAN.md` §7 and `/home/ian/wow-kb/notthott-legal-rights-matrix.md` (re-checked 2026-12-22); no located document grants public-display rights over client-derived WoW data; enforcement activity against private-server projects, none against WoW data/fansite/wiki projects; standing rules: no bulk export/asset pack, data display-only, art outside repo/build/source under `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md`, community annotations never override oracles, no fake completeness. This is a business risk decision, not legal clearance. | The current acceptance posture. It covers display-only client art from a sidecar outside the repo, no downloads/asset packs, takedown/pause. |
| `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md` §2 (with the 2026-12-22 extension recorded in the launch doc) | "Any artwork we can pull from the client data is allowed to be used." All client-extracted artwork in scope on the same terms: display-only, served from a sidecar outside the repository (e.g. `/home/ian/notthott-maps`, `/home/ian/notthott-icons`; same-origin paths such as `/map-art/`, `/icons/`), never committed, never built into packages, no downloads or asset packs, paused/removed on takedown or change of terms. Attribution: © Blizzard; source; "not endorsed"; build/locale/hotfix context. No client art in code/build/source/package. | Broadest scope. Covers icons, maps, textures, models/renders as *artwork*, in principle. |
| `ART-AND-TAKEDOWN-POLICY.md` §1 | "Art is limited to selected icons and screenshots used illustratively… **No textures, models, or broader asset packs.**" New assets require owner approval before inclusion. §2 storage/serving; §3 takedown (2 business days ack, 24/48 h removal where feasible); §4 text-only fallback, re-check rights. | **Operational inclusion policy still caps at icons/screenshots and excludes textures/models.** This is the gap. |

**What the current acceptance does not cover / needs a ruling:**

1. **Operational policy not updated.** The 2026-12-22 broad extension supersedes the old
   icons/screenshots-only limit in the acceptance text, but `ART-AND-TAKEDOWN-POLICY.md` was
   not updated; its "No textures, models" sentence now conflicts with the extension. Owner
   decision: update the operational policy or keep the old cap. Until then, textures/models
   are outside the *operational* inclusion rule even if the broad acceptance covers them.
2. **3D meshes/derived binary formats.** M2/WMO → GLB/GLTF is a transformation, and WMO may
   carry collision/physics/portal geometry (spatial data beyond visuals). The acceptance text
   does not mention derived formats or collision geometry. `[inference]` Ruling needed before
   any 3D sidecar; this is the strongest "new" item in this sweep.
3. **Derived composites.** Stitched map tiles + composited overlays are derived assets.
   `docs/evidence/MAP-ART-DISCOVERY.md` §10 flags this; the owner should record that composited maps are in
   scope and add the recipe/asset list to the takedown/audit record.
4. **UI/font atlases.** Textures are excluded by the operational policy; font glyphs are not
   art. No ruling needed unless a UI-polish spike proceeds.
5. **"No downloads" implications.** For 3D/atlases, "no downloads" means no zip/bulk endpoint
   and no download button; a viewer must stream same-origin. For maps/icons, images are page
   display only. The acceptance does not define whether a same-origin GLB fetch counts as a
   download; `[inference]` it should be documented as streaming, not distribution.
6. **Sign-off/next review blank.** `docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md` has blank owner/counsel
   sign-off and next-review fields; the launch doc records the decision but not a new sign-off.
   Any scope expansion (3D/atlases) should carry a fresh owner sign-off line.
7. **Attribution per type.** The acceptance requires © Blizzard; source; "not endorsed"; and
   build/locale/hotfix context. Each sidecar manifest should carry this once, plus the asset
   list; the maps manifest already has build/locale/source/display_only/notice, and the icon
   manifest has install/build/locale/decoder/server. Full-scale manifests should add the
   attribution block and a per-kind count.

This doc does not edit any of these documents and does not re-litigate the removed gates. It
records that the broad acceptance is wider than the operational policy and that 3D/derived
formats are the main new questions.

---

## 9. Product fit matrix and cost/benefit

| Type | Pages/features that want it | Current status | Cost | Benefit | Verdict |
| --- | --- | --- | --- | --- | --- |
| Icons | Item tooltips (live), spell pages (live, icon unwired), item sets (bonus spells), achievements (not shippable) | 6/4,539 live; full export unbuilt | Seconds of extraction, ~26 MB, manifest + cache headers | High for the two highest-demand kinds; low risk | **Justified — scale out** |
| Maps + WMO | Zone pages (Wave 2, currently no map), maps v1 (in flight, 60/60 sidecar), dungeon pages (Wave 2 third, no instance art) | 60/60 composited; 31/16 no art by data | Already extracted; serving format/cache + canvas fix + no-art states | High for world/city/BG maps; zero for instanced | **Justified for 60 world maps; not for instanced** |
| 3D models | New surface; item pages could show models; no page uses them | No viewer; a 110-item/102-model slice is resolvable, the rest is not; sizes unmeasured | High: reader + CASC index + converter + drift + streaming policy | Unknown/new; no measured demand | **Not worth it now** (optional 1-day spike only) |
| Loading screens | Login surface only; no entity page | 0/22 extractable for the 47; 8/60 extract elsewhere | None (no art) | None today | **Not justified** |
| UI/border/font | UI polish, not entity pages | No atlas extraction/slicing; no sidecar | Medium if pursued (atlas resolver + slicing) | UI polish only | **Not justified now** |
| Sounds/voice | Out of scope | Metadata only | — | — | **Out of scope** |

`[prior]` `PAGES.md` ranks zones Wave 2 first, dungeons Wave 2 third, and says the site has
five entity kinds today/in flight (items, spells, quests, NPCs, objects) plus three more page
types next (zones, item sets, dungeons). It also says interactive maps/coordinates/route
planning are explicit non-goals and that art/asset policy keeps maps out of repo/build. This
sweep does not change that roadmap; it adds the art-availability constraint: map art exists
for 60 world maps and not for instanced areas, so a zone map and a dungeon map are different
products.

---

## 10. Verdicts per type and proposed card split

### 10.1 Verdict per type

1. **Icons — justified, scale out.** 4,539 distinct item+spell FDIDs (4,781 with appearance
   icons), ~26 MB, ~6 s extraction, 0 failures in sample; 6/4,539 live. Highest value/lowest
   cost. Include achievement icons only as an optional manifest section (achievement pages
   are not shippable).
2. **Maps + WMO floor plans — justified for the 60 world/city/BG maps; not for instanced.**
   60/60 composited, 0 failures, 67.38 MB PNG / 8.69 MB WebP, 580 overlays; 31/16 have no
   art by data (0/47 extractable). The remaining work is serving/optimization and explicit
   no-art states, not more extraction. WMO tiles are a texture library, not a plan; do not
   compose a fake floor plan.
3. **3D models — not worth it now.** 121,134 model registry entries, 1,199 creature records
   (1,072 distinct), a resolvable 110-item/102-model slice, no M2/WMO reader is
   installed, Forge has no model stage, and no page consumes 3D. A one-day feasibility spike
   (reader + name index + the 102-model slice) is the only defensible next step, owner-approved.
4. **Loading screens — not justified.** 0/22 extractable for the 47 (verbatim `key not found
   in local storage`); 8/60 extract elsewhere but none belongs to the 47. No product surface.
5. **UI/border/font textures — not justified now.** Atlas metadata exists (20,817/20,685)
   but no FDID mapping/slicing was measured, no page uses it, and the operational policy
   excludes textures. Revisit only for a UI-polish spike after a policy ruling.
6. **Sounds/voice — out of scope.** Mention only; no extraction/serving/legal work.

### 10.2 Proposed card split (for the orchestrator to cut the next wave)

- **Card A — Icon sidecar scale-out (justified).** Extract all 4,539 item+spell FDIDs (and
  the 1,304 appearance icons only if the manifest includes them), 0 failures; build a full
  manifest with build pin, counts, per-FDID sha256/bytes/encoding; serve `:8125` with
  HTTP/1.1 + immutable Cache-Control + ETag/304; add missing-icon states (23 items, ~274
  spells) and a generated neutral placeholder (not client art); keep everything outside the
  repo; no downloads/asset pack. Acceptance: 4,539/4,539 extracted or explicitly listed as
  missing; manifest hashes verified; total ≈26 MB (or ≈27 MB with appearance); 0 art in
  `git status`; re-runnable outside the repo. Achievement icons: optional, gated on whether
  achievement pages ever ship.
- **Card B — Map sidecar serve/optimize + no-art states (justified).** Choose canonical
  variant (WebP primary, or `art-full` + sizing fix) and fix the cropped-vs-full 2.2%
  stretch; add `/map-art/manifest.json` with 60 zones, sha256/bytes/overlays/served_variant,
  and the 31/16 `no_art` list; add immutable cache/ETag; verify 60/60 and 0 regressions; keep
  the explicit `no_uimap`/`area_not_in_client_table`/schematic states. Acceptance: 60/60
  manifest entries; max WebP ≈191 KB; no cropped/full mismatch in production; 31/16 render
  explicit states, never blank; no new extraction (there is none to do); no art in git.
- **Card C — 3D feasibility spike (optional, not now).** Only if the owner wants 3D: one M2
  reader + CASC name index + the 102-model slice, with a written drift/legal note (derived
  GLB, possible collision geometry, streaming not downloads). Not a build card; success =
  a measured per-model size and a readable sample, not a shipped viewer.
- **No card — loading screens.** 0/22; the negative result is the deliverable. If a future
  build pin changes this, re-test with `nicextract` and update the dated record.
- **No card — UI/border/font textures.** No surface; policy gap first. A UI-polish spike is
  the only path, and it needs the operational-policy ruling.
- **No card — sounds/voice.** Out of scope by the card's own instruction.
- **Admin/legal card (if the owner wants it).** Update `ART-AND-TAKEDOWN-POLICY.md` to the
  2026-12-22 extension, fill sign-off/next-review, and record the derived-composite/3D
  rulings. This is an owner decision, not an engineering build, and it must not be smuggled
  into Card A/B as a code change.

**Decisions the split depends on (owner):** (a) operational policy update (textures/models
cap vs broad extension); (b) whether 3D is funded at all (Card C); (c) map canonical variant
(WebP vs full canvas) and whether the server sizing fix is in Card B; (d) whether achievement
icons ship given achievements are not shippable. None of these should be decided by an
engineer in the implementation cards.

### 10.3 What would change these verdicts

- A build pin where the 1318xx loading screens extract, or where `WorldMapArea`/`DungeonMap`
  exist → re-test loading screens/instanced maps; the current negatives are build-pinned.
- An installed M2/WMO reader and a CASC name index → re-run the 110-item/102-model slice
  with real sizes; the "not practically traceable" finding is about this export/toolchain,
  not about WoW having no item models.
- A product decision to ship 3D or UI polish → converts the "not justified" rows into scoped
  cards after the legal ruling.
- A new export where `MaterialResourcesID` resolves to `ModelFileData` for most rows → item
  mesh traceability may become possible; re-query before assuming the 560/55,811 and 46/11,239
  resolution rates hold.

---

## 11. Reproduction and provenance

All commands read-only or measurement-only; nothing was written into the repo or a sidecar.

```bash
# export census (read-only)
sqlite3 /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  "SELECT COUNT(*) FROM Item; SELECT COUNT(*) FROM Item WHERE IconFileDataID<>0;
   SELECT COUNT(DISTINCT IconFileDataID) FROM Item WHERE IconFileDataID<>0;
   SELECT COUNT(*) FROM SpellMisc; SELECT COUNT(DISTINCT SpellIconFileDataID)
     FROM SpellMisc WHERE SpellIconFileDataID<>0;"

# icon sample (install root is the parent, not _forever_)
INSTALL="/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft"
OUT=/tmp/iconprobe500; rm -rf "$OUT"; mkdir -p "$OUT"
time /home/ian/notthott-icons/nicextract "$INSTALL" "$OUT" <500 fdids…>

# map sidecar facts (no re-extraction)
python3 - <<'PY'
import json
m=json.load(open('/home/ian/notthott-maps/manifest.json')); z=m['zones']
print(len(z), sum(v['bytes'] for v in z.values())/1e6, sum(v['webp_bytes'] for v in z.values())/1e6)
PY
tail -3 /home/ian/notthott-maps/extract_full.log   # 1659 fdids, 0 to fetch, FAILURES: {}
```

**Provenance:** `docs/evidence/MAP-ART-DISCOVERY.md` was read from the `t_573ad86e` attachment (id 1076);
commit `3439cd5` is not in this checkout. `docs/evidence/MAPS-V1-SPIKE.md` is at e81464f; `docs/evidence/MAP-ART-SPIKE.md`
and `CLIENT-COVERAGE.md` are on the current branch. Sidecar facts are from
`/home/ian/notthott-maps/manifest.json` (60 zones) and `/home/ian/notthott-icons/icons-map.json`
(6 icons). No dated evidence record was edited.

---

## 12. Open decisions (owner; not engineer choices)

1. Update `ART-AND-TAKEDOWN-POLICY.md` to the 2026-12-22 broad extension, or keep the
   icons/screenshots-only operational cap? This gates textures/models/atlases.
2. Fund a 3D feasibility spike (Card C) or stay deferred? If funded, define the slice —
   the export already yields 110 items / 102 models — and settle the derived-format/collision
   ruling.
3. Map canonical variant: WebP primary with the cropped/full canvas fix, or `art-full` only?
   Does Card B include the server sizing fix?
4. Ship achievement icons at all, given achievements are not shippable? Manifest-only is the
   default recommendation.
5. Record derived composites and (if 3D proceeds) derived GLB/collision geometry in the
   acceptance/asset-list/takedown documentation, with a fresh owner sign-off line.
