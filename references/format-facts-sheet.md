# WoW client art format facts sheet — Forever 1.60.1.71542 / 1.12-era content

Status: research facts sheet, no implementation. Build pin: **wowf 1.60.1.71542**, build config
`923911cd4be5bfb5bda70fb7d1faef6d`, product `wowf`, install `_forever_`, CASC in the shared
`Data` directory, no MPQs. The content ruleset is 1.12-era; the client is a modern retail-derived
build (interface `16001`, `WOW_PROJECT_CAMELOT = 18`, API roughly retail 12.1.5).

Every format claim below is tagged with the build/era it applies to. When a source and another
source disagree on a version number or a header size, the disagreement is noted — do not “fix” it
by guessing.

---

## 0. The build correction that changes everything

**Forever is not a 1.12 client.** It is a modern client carrying 1.12-era content. Evidence:

- wow.export 0.2.20 (2026-11-02) added support for World of Warcraft: Forever; 0.2.21 fixed CDN
  fallback for local `wowf` and `wow_anniversary` builds:
  https://github.com/Kruithne/wow.export/blob/main/CHANGELOG.md
- Meld issue #363 describes the Forever client as “a modern client: CASC storage in the shared
  `World of Warcraft\Data`, no MPQs, modern file formats.” It **downports** chunked M2s and modern
  WMO roots into the 1.12 layout as it reads them (`wow/m2modern.go`, `wow/wmomodern.go`), because
  its 1.12 parsers expect that layout. It also drops modern M2 particle emitters/ribbons (their
  records changed shape after 1.12), and notes DB2 tables (WDC3/WDC4) in place of DBCs:
  https://github.com/Coldensjo/Meld/issues/363
- The World-of-MapCraft Forever README says the CDN product is `wowf`, modern clients identify
  files by numeric FileDataID rather than name, ADTs are split (`_tex0`, `_obj0`, `_lod`) and name
  textures/models by FileDataID (MDID/MHID, MDDF/MODF flag 0x40), and the WDT MAID chunk lists
  tile files:
  https://raw.githubusercontent.com/iamcal/World-of-MapCraft/master/forever/README.md
- Forever is a retail-codebase game type `camelot` at interface 16001; its UI API is retail, not
  Classic:
  https://raw.githubusercontent.com/ericosg/wow-forever-addons/main/kb/research/forever-platform.md

Consequences:

1. **Do not assume 1.12 file layout for Forever assets.** 1.12 assumptions — MD20 only, no
   external `.skin`/`.bone`/`.anim`/`.phys`, WMO `MVER 17`, `MOTX` filenames, no UI atlas DB2 —
   are not reliable for Forever’s actual files. Pin per file by magic/version/chunks.
2. **No public documentation says Forever strips M2 chunks.** The documented behavior is the
   opposite: modern chunked M2s and modern WMO roots must be downported for 1.12 parsers. A file
   that looks “stripped” is more likely malformed or conversion output than a native Forever trait.
3. **Known conversion failure:** converting v256 M2s to MD21 and losing the sequence flag `0x20`
   makes the client treat in-body track arrays as external `.anim` data and dereference a raw file
   offset (`0x4a04`), crashing. Preserve `0x20` for in-body tracks or ship matching `.anim` files.
   See the WoW-Hybrid-gateway backlog: https://octowow.st/git/praxis/WoW-Hybrid-gateway/src/branch/main/docs/DEVELOPMENT_BACKLOG.md

---

## 1. M2 (models)

Authoritative: https://wowdev.wiki/M2 , https://wowdev.wiki/M2/.skin , https://wowdev.wiki/M2/.skel ,
https://wowdev.wiki/PHYS , https://wowdev.wiki/BONE , https://wowdev.wiki/MDX .
Empirical: https://github.com/samwhosung/wow-1121-client-internals/blob/main/docs/models.md ;
https://warcraft-rs.readthedocs.io/en/latest/formats/graphics/m2.html .

### 1.1 Container and magic

- **MD20** = inline pre-Legion M2. **MD21** = chunked wrapper from Legion 7.0.1.20740. The MD21
  payload is literally a pre-Legion MD20 file; all offsets inside it are relative to the MD21
  chunk start, not the file. Chunk names in M2 are **not** reversed (e.g. `AFID` stays `AFID`).
  If the first magic is `MD20`, legacy parsing works; if it is something else, look for `MD21`.
  https://wowdev.wiki/M2
- Detect by magic, not by version. The 1.12.1 validator requires magic `MD20`, version
  `256` or `257`, a `0x154`-byte header that fits, and every array descriptor inside the buffer
  (`offset <= size` and `offset + count*elem <= size`). The shipped 1.12.1 corpus is 10,196
  `.m2` files: 10,170 load (10,165 v256, 5 v257), 26 are 0-byte stubs, and none are rejected by
  that predicate. This is the practical acceptance suite for a legacy parser.
  https://github.com/samwhosung/wow-1121-client-internals/blob/main/docs/models.md
- Version table on wowdev is approximate: 256–257 Classic, 260–263 TBC, 264 WotLK, 265–272
  Cataclysm, 272–274 Legion/BfA/SL. warcraft-rs uses a different mapping (264 = `.skin`/`.anim`
  separation, 272 = extended animations, 273 = `.phys`, 274 = new texture types, 276 = bones).
  Version numbers are estimates; sniff chunks.
  https://wowdev.wiki/M2 ; https://warcraft-rs.readthedocs.io/en/latest/resources/version-support.html

### 1.2 External files: embedded vs split

- M2 does not contain everything. `.anim`, `.skin`, `.phys`, `.bone`, `.skel` may exist depending
  on client version.
- **`.skin`:** added in WotLK (3.3.5). One file per view/LOD, named `<model>00.skin` …
  `<model>03.skin`, plus `<model>_lod0.skin` etc. Vertices remain in the M2; the `.skin` selects
  subsets and batches. Pre-WotLK, skins are embedded in the M2 (the `skin_profiles`/views block).
  https://wowdev.wiki/M2/.skin
- **`.anim`:** external animation sequences; pre-WotLK animation data is embedded. From WotLK the
  client loads `<model><anim_id>-<sub_anim_id>.anim` when the sequence flags do not mark the data
  as in-body (`flags & 0x20` = in-body; no `0x20` and no `0x40` = external `.anim`).
  https://wowdev.wiki/M2
- **`.phys`:** Domino physics, added in Mists of Pandaria 5.0.1.15464. A pre-chunked M2 loads
  `<model>.phys`; a chunked M2 references a standalone `.phys` by `PFID` or embeds it in `PFDC`
  (payload byte-identical, padded to 16). All `.phys` versions 0–6 are read by modern importers.
  https://wowdev.wiki/PHYS
- **`.skel`:** 7.3+; replaces some M2 blocks and carries skeleton/attachment/bone animation data.
  **`.bone`:** Legion+ (`BFID`), face-pose transform data.
  https://wowdev.wiki/M2 ; https://wowdev.wiki/M2/.skel

### 1.3 Chunks in a chunked M2

File-reference chunks: `SFID` (skins), `AFID` (anims), `BFID` (bones), `PFID` (phys), `TXID`
(textures, BfA+), `SKID` (skeleton, 7.3+). Particle/render chunks include `PABC`, `PADC`, `PSBC`,
`PEDC`, `PCOL`, `PFDC` (physics), `TXAC`, `EDGF`, `NERF`, `DETL`, `RPID`, `GPID`, `DBOC`.
Animation chunks include `AFM2`/`AFSA`/`AFSB` in `.skel`-based models, plus `AFRA`/`DPIV`.
https://wowdev.wiki/M2

Without chunks, the M2 uses filename references: `<model>.phys`,
`<model><anim_id>-<sub_anim_id>.anim`, `<model>_<i>.bone`,
`<model><view>.skin` / `<model>_lod%d.skin`. Resolve these through the listfile when you need
FileDataIDs; do not assume the path is stable across 8.2+.

### 1.4 Empirical fixtures and conversion recipe

- warcraft-rs conversion test: 1.12.1 `DwarfMale.m2` (version 256, 2,124,656 bytes, 4 embedded
  skins, 138 bone anims, 34 attachment anims, 135 animations, 3 textures) converts to WotLK v264
  with external skins (1,259,407 bytes), preserving animation data. Use as a roundtrip fixture.
  https://warcraft-rs.readthedocs.io/en/latest/convert-testing-results.html
- Classic Era 1.13.7 uses chunked MD21 models with an `LDV1` chunk. A parser that assumes 14-byte
  LOD levels fails with “LDV1 chunk size 16 is not a multiple of LOD level size 14”; it was fixed
  to parse LDV1 as one 16-byte record. So 1.12-era content can arrive as chunked MD21 depending on
  the client build. https://github.com/wowemulation-dev/warcraft-rs/blob/main/CHANGELOG.md
- Parser robustness: optional particle/light/texture-animation chunks should degrade to empty
  lists with a warning, not abort the whole parse. A v256 Classic model with malformed cosmetic
  chunks should still load geometry, skin, and textures.
  https://github.com/wowemulation-dev/warcraft-rs/blob/main/CHANGELOG.md

**Recipe:**

1. Read the first 4 bytes. `MD20` → inline. `MD21` → read chunk size, seek to payload, parse the
   inner MD20 with offsets relative to the payload, then parse trailing chunks. Treat unknown
   chunks as skippable.
2. Resolve external references from `SFID/AFID/BFID/PFID/TXID/SKID` as FileDataIDs when present;
   otherwise build filename references and look them up in the listfile. Do not mix the two
   resolution paths.
3. For 1.12 output: write MD20 version 256/257, keep skins embedded, do not emit `.bone`/`.skel`,
   and keep sequence `0x20` flags for in-body tracks.
4. For modern output: write MD21 with `SFID/AFID/BFID/PFID/TXID` (and `SKID` if used), and either
   write the external `.skin`/`.anim`/`.phys`/`.bone` files as separate CASC entries or embed
   physics in `PFDC`. Validate by roundtrip, not just by successful parse.
5. Compare vertex count, bone count, animation count, texture count, submesh count, and a geometry
   hash between input and output.

---

## 2. WMO (world map objects)

Authoritative: https://wowdev.wiki/WMO , https://wowdev.wiki/WMO/v14 ,
https://wowdev.wiki/WMO/v17 , https://wowdev.wiki/WMO/Rendering .
Empirical: https://github.com/samwhosung/wow-1121-client-internals/blob/main/docs/models.md ;
https://github.com/samwhosung/benilla/blob/main/crates/benilla-assets/src/wmo.rs ;
TrinityCore `src/tools/vmap4_extractor/wmo.h`.

### 2.1 Root vs group, and chunk order

- Root: `World\wmo\path\WMOName.wmo`; groups: `WMOName_NNN.wmo`; hard max 512 groups per root.
  Root lists textures, materials, doodads (M2/MDX), group names/placement, portals, lights, fog,
  doodad sets. Group files hold the polygon soup for one unit.
  https://wowdev.wiki/WMO
- MVER is 17 throughout the shipped 1.12.1 corpus; modern WMO versions run up to 27. The 1.12.1
  corpus is 6,332 `.wmo` files: 820 roots + 5,373 groups, 139 zero-byte stubs, all load with the
  1.12 parser.
  https://github.com/samwhosung/wow-1121-client-internals/blob/main/docs/models.md
- Group file: one top-level `MOGP` with a 68-byte header; the MOGP header is `0x44` bytes, and
  geometry subchunks start at `MOGP.data + 0x44`. File chunks start at `0x58` (after `MVER` and
  the `MOGP` tag/size). Mandatory order: `MOGP`, `MOGX`, `MOPY`, `MPY2` (DF+), `MOVI`, `MOVT`,
  `MONR`, `MOTV`, `MOBA`, `MOQG` (DF+). Optional: `MOLR`, `MODR`, `MOBN`, `MOBR`, `MPBV`,
  `MPBP`, `MPBI`, `MPBG`, `MOCV`, `MLIQ`, `MORI`, `MORB`, `MOTV 2`, `MOCV 2`.
  https://wowdev.wiki/WMO
- Root `MOHD` is 64 bytes. Pre-8.1.0.27826 textures are filenames in `MOTX`; from 8.1.0.27826 the
  texture references in `MOMT` are FileDataIDs, with `MOTX` retained as a fallback. `MOMT` is
  64 bytes/material; `MOGI` 32 bytes/group; `MODS` 32 bytes/set; `MODD` 40 bytes/doodad.
  https://wowdev.wiki/WMO

### 2.2 Collision: where it actually lives

WMO collision is **not a separate mesh chunk**. It is face flags plus a BSP over the same
`MOVI/MOVT` triangles:

- `MOPY` is 2 bytes per triangle: `flags` + `material_id`. `material_id 0xFF` is the invisible
  collision mesh. wowdev flags:
  `0x01` unknown, `0x02` `F_NOCAMCOLLIDE`, `0x04` `F_DETAIL`, `0x08` `F_COLLISION`
  (turns off water ripple; ghost/collision triangles), `0x10` `F_HINT`, `0x20` `F_RENDER`,
  `0x40` `F_CULL_OBJECTS`/`F_WALL_SURFACE`, `0x80` `F_COLLIDE_HIT`.
  `isCollidable() = F_COLLISION || (F_RENDER && !F_DETAIL)`.
  https://wowdev.wiki/WMO
- `MPY2` (10.0.0.46181+) replaces `MOPY`: 4 bytes/triangle (`uint16 flags`, `uint16 materialId`).
  https://wowdev.wiki/WMO
- `MOBN` BSP nodes are 0x10 bytes: flags (0/1/2 axis, 4 leaf), two child indices, face count,
  first face index, plane distance. `MOBR` holds the face indices; `MOVI` holds triangle indices
  into `MOVT` vertices. That BSP plus the flagged triangles is the collision trimesh.
  https://wowdev.wiki/WMO ; https://warcraft-rs.readthedocs.io/en/latest/formats/graphics/wmo.html
- **Tool caveat:** some toolkits (e.g. TrinityCore’s `wmo.h`) use a shifted MOPY enum
  (`0x01 NOCAMCOLLIDE`, `0x02 DETAIL`, `0x04 NO_COLLISION`, `0x08 HINT`, `0x10 RENDER`,
  `0x20 COLLIDE_HIT`, `0x40 WALL_SURFACE`). That does not match wowdev’s bit positions. Verify
  flags with a known WMO before copying a third-party enum.

### 2.3 Portals: spatial occlusion, not collision

- `MOPV` portal vertices (12 bytes each), `MOPT` portal records (20 bytes: `startVertex`,
  `count`, `C4Plane`), max 128 portals per WMO, `MOPR` references (8 bytes each, roughly two per
  portal), and `MOGP.portalStart/portalCount`. Portals separate groups for interior/exterior
  selection and occlusion culling; they are usually quads but can have 10+ vertices.
  Portal #21 in `CavernsOfTime.wmo` from Build #5875 (WoW 1.12.1) has 10 vertices.
  https://wowdev.wiki/WMO
- Other spatial data: `MCVP` convex volume planes (transports), `MOVV/MOVB` visible-block
  vertices/list (occlusion culling), `MLIQ` liquid, `MOQG` query faces/ground types (DF+).
  WMO placement comes from ADT `MODF`/WDT `MODF`, not from the WMO root.
- Visual data: `MOTV` UVs, `MONR` normals, `MOCV` vertex colors/lighting, `MOLT` lights,
  `MOBA` render batches, `MOMT` materials, `MOSB` skybox, doodads `MODS/MODN/MODD`.

### 2.4 Conversion recipe

1. Parse root and every group separately; enforce `MOGP` subchunk order and sizes.
2. Resolve `MOTX` paths or `MOMT` FileDataIDs (pre- vs post-8.1.0.27826). Do not assume one.
3. Extract the collision trimesh from `MOPY`/MPY2 flags + `MOBN/MOBR/MOVI/MOVT`; extract portals
   from `MOPV/MOPT/MOPR`; extract `MCVP`/`MOVV/MOVB` if present.
4. Export collision and portals as **sidecars** (OBJ + metadata/JSON), not as glTF nodes, unless
   the target engine explicitly understands WMO portals.
5. Validate with a 1.12 parser and a modern parser: group count, triangle count, material IDs,
   portal count, BSP node count, and zero-byte stub handling.

---

## 3. BLP (textures)

Authoritative: https://wowdev.wiki/BLP . Empirical: https://warcraft-rs.readthedocs.io/en/latest/formats/graphics/blp.html .

- Versions: **BLP0** (Warcraft III ROC beta; external mips `.b00`–`.b15`), **BLP1** (Warcraft
  III; internal mips; JPEG/palettized), **BLP2** (WoW all versions; adds DXT and uncompressed
  BGRA). **There is no BLP3 in wowdev’s current documentation.** “BLP3” is not a WoW texture
  format; if a source claims it, treat it as unverified.
- BLP2 header: 148 bytes + 1024-byte extended region = `0x494` (1172) total, including the
  256-entry BGRX palette at `0x94`. Fields: magic `BLP2`, version 1, `ColorEncoding`
  (0 JPEG, 1 palettized, 2 DXT, 3 BGRA), `AlphaBitDepth` (0/1/4/8), `AlphaType`
  (0 DXT1, 1 DXT3, 7 DXT5), `HasMipmaps`, width/height, 16 mip offsets/sizes, palette. DXT1
  blocks are 8 bytes; DXT3/DXT5 are 16 bytes. Some low mip sizes are wrong; recompute from
  dimensions. Dimensions must be powers of two per axis (512×256 is valid; 512×200 is not).
  https://wowdev.wiki/BLP
- BLP1 has a different header layout; BLP0 uses external mip files. 1.12.1 sample data includes
  BLP1 textures (e.g. `FacialLowerHair00_00.blp`); 3.3.5a includes BLP2 (e.g. `HAIR00_00.BLP`).
  Sniff magic; do not assume the version from the patch number alone.
  https://warcraft-rs.readthedocs.io/en/latest/convert-testing-results.html
- Conversion: BLP1 RAW1/JPEG → PNG; BLP2 DXT1/3/5 → PNG; PNG → BLP1 RAW1/JPEG (JPEG strips
  alpha with a warning); PNG → BLP2 DXT1/3/5 (alpha depth selected automatically). Validate the
  mip chain, alpha, and dimensions.

---

## 4. UITextureAtlas / UI texture atlases

Authoritative: https://wowdev.wiki/DB/UITextureAtlas ,
https://wowdev.wiki/DB/UITextureAtlasMember ;
https://warcraft.wiki.gg/wiki/Structure_AtlasInfo ;
https://warcraft.wiki.gg/wiki/API_GetAtlasInfo .

- Schema: `UITextureAtlas(m_ID, filedata_id → FileDataComplete, height, width)`;
  `UITextureAtlasMember(m_ID, name, left/right/top/bottom, unk7/8, atlas_id)`. Modern builds also
  have `UITextureAtlasElement` and `UITextureAtlasElementSliceData`.
  https://wowdev.wiki/DB/UITextureAtlas ; https://wowdev.wiki/DB/UITextureAtlasMember
- History: schema documented at 7.0.3.21287; `C_Texture.GetAtlasInfo` introduced 8.1.0; 8.1.5
  changed it to return structured data; 10.2 added `rawSize` and `sliceData` (margins/slice
  mode). 1.12 has no atlas DB2 — its UI uses individual BLPs. Forever is a modern client and does
  ship `UiTextureAtlas`/`UiTextureAtlasMember`; build 1.60.1.70634 changed `UiTextureAtlas`,
  and 70790 exposes `UiTextureAtlasMember`. So atlas tables are client-version artifacts, not
  1.12 content.
  https://wowdev.wiki/DB/UITextureAtlas ;
  https://forever.rexas.tools/patchnotes/1.60.1.70634 ;
  https://guide.wow4ever.se/en/items
- Resolution: atlas name → `UiTextureAtlasMember` → `filedata_id` → sheet texture; UVs are pixel
  rectangles (`left/right/top/bottom`). `GetAtlasInfo` returns width/height, UVs, tiling, parent
  file/FileDataID, and slice data in modern builds. `FileDataComplete.db2` maps FDID→path but is
  not loaded by the game.

---

## 5. Listfile / FileDataID ecosystem

- FileDataID is a 32-bit ID. The CASC root maps FDID → content key → data; the listfile supplies
  names, not the ID itself.
- Before 8.2, file names were encoded as 64-bit hashes; you needed the classic TXT listfile.
  Since 8.2, name hashes are missing for most files and files are accessed by FileDataID; you need
  a CSV listfile containing both names and FDIDs.
  http://zezula.net/en/casc/main.html
- `wowdev/wow-listfile`:
  - `community-listfile.csv` (~2.2M entries, lowercase) and `community-listfile-withcapitals.csv`
    for convenience.
  - A **verified** listfile built from `meta/lookups.csv` (verified/official names only).
  - `listfile.txt` contains only verified/official historical names; it is not auto-updated and is
    not in releases. Do not use it for modern files.
  - From 8.2 onward, most filenames are unverifiable/placeholder (`unk`, `unknown`, `autogen`, or
    an FDID) and can change; treat community names as convenience, not stability guarantees.
  https://github.com/wowdev/wow-listfile
- TACT keys: `wowdev/TACTKeys` (`WoW.txt`) for encrypted files. cascLib/casc-lib/wow.tools/
  cascette handle build config, CDN config, TACT keys, and root/encoding/index parsing.
- Build database: `wago.tools` API (~1,900+ builds from 6.0.x onward, products include `wowf`),
  BlizzTrack for build spotting, and cascLib’s build list. **No standalone “cascDB” was found in
  web search**; if that is an internal or renamed database, its owner/source must be cited. The
  practical sources are Wago.tools + BlizzTrack + the CASC root itself.
- `FileDataComplete.db2` maps FDID→path for UI atlases/item data; it is a client DB2, not
  game-loaded. Resolution order: CASC root by FDID (authoritative for the build) → listfile for
  name (convenience) → never rely on the listfile for existence.

---

## 6. GLTF/GLB and other converters

- **wow.export** (Marlamin’s WoW Export Tools lineage, Kruithne/Marlamin): OBJ/GLTF/GLB.
  - 0.1.57 (2024-01-25): M2 glTF with armature; WMO glTF **without doodads**.
  - 0.1.58: all M2 animations in glTF (beta), GLB binary, manifest, raw `.skin`/`.skel`/`.bone`
    /`.anim` export, WMO LOD groups.
  - 0.2.20 (2026-11-02): Forever support. 0.2.21: CDN fallback for `wowf`/`wow_anniversary`.
  - Collision is exported as OBJ (M2/WMO collision); portal info is in WMO metadata, not glTF
    nodes. WMO glTF does not support doodads.
  https://github.com/Kruithne/wow.export/blob/main/CHANGELOG.md
- **WBS (WoW Blender Studio, Skarn project):** Blender add-on for M2/WMO import/export; it targets
  WotLK formats and is not a modern-format exporter. Marlamin used `SLFiledataConverter` to
  upconvert WBS’s WotLK output to Legion. Good for editing WotLK models, not for Forever modern
  assets without conversion.
  https://blog.marlam.in/the-tavern ;
  https://wowmodding.net/topic/1582-how-to-install-wow-blender-studio-addon
- **MultiConverter / Adspartan:** MD20→MD21 chunk conversion and Legion-chunk removal;
  `SLFiledataConverter` for WotLK→modern. Conversion must preserve sequence flags and external
  references; see the `0x4a04` crash note in section 0.
  https://raw.githubusercontent.com/MaxtorCoder/MultiConverter/master/MultiConverter.Lib/Converters/ModelConverter.cs
- **What glTF loses:** collision (sidecar OBJ), portals (metadata), WMO doodads (not supported),
  particle/ribbon emitters and some shader/render state (not glTF nodes), and any conversion that
  drops sequence flags. M2 glTF carries an armature and animations (all-animation beta), so M2
  animation state is preserved when exported; WMO has no animation. A converted MD21 that loses
  `0x20` can be misread as external `.anim` and crash.
- **GoWo:** no verifiable WoW glTF exporter named “GoWo” was found; search results are unrelated
  consumer/game sites. Do not put that name in a pipeline without a repository/source.

---

## 7. Spatial vs visual (quick classifier)

| Data | Class | Why |
|---|---|---|
| ADT `MCNK`, terrain/liquid | Spatial | Height/collision/liquid surface |
| WMO `MOPY` flags + `MOBN/MOBR/MOVI/MOVT` | Spatial/collision | Walkable/camera/render face selection and BSP |
| WMO `MOPV/MOPT/MOPR` | Spatial/occlusion | Portal planes separate groups for culling/interior, not walkable collision |
| WMO `MCVP` | Spatial | Convex volume for transports |
| WMO `MOVV/MOVB` | Spatial/occlusion | Visible block volumes |
| WMO `MLIQ`, `MOQG` | Spatial/liquid/query | Liquid and ground-type query faces |
| M2 collision box/sphere/vertices/normals | Spatial | Model bounding collision |
| M2 placement/attachment transforms | Spatial/anchoring | Where objects attach/place |
| WMO doodad placement `MODS/MODN/MODD` | Spatial/placement | Which M2, set, and position |
| BLP textures; M2 vertices/textures/batches/materials; `MOCV`; `MOLT`; `MOTV`; `MONR`; `MOBA`; `MOSB` | Visual | Rendering |
| listfile/FDID/`FileDataComplete`/`UITextureAtlas` | Mapping/identity | Names, IDs, UV rectangles — not geometry or pixels by themselves |

---

## 8. Build caveats and parser failure modes

1. **Pin by file magic, not content patch.** MD20 vs MD21; MVER 17 vs modern; BLP1 vs BLP2;
   WMO chunk tags are **reversed** in the file (`MVER` reads `REVM`), while M2 chunk tags are
   **forward** (`AFID` stays `AFID`). MD21 inner offsets are relative to the MD21 chunk; WMO
   `MOGP` header is `0x44`; `MPY2` replaces `MOPY` at 10.0.0.46181; `MOTX` gives way to FDIDs
   at 8.1.0.27826.
2. **1.12.1 corpus acceptance:** 10,196 M2 (10,170 load; 10,165 v256; 5 v257; 26 zero-byte
   stubs); 6,332 WMO (820 roots + 5,373 groups; 139 zero-byte stubs; MVER 17). Zero-byte stubs
   must be handled, not treated as parse errors.
3. **Classic Era 1.13.7 uses chunked MD21 + LDV1.** A modern parser must handle it; a 1.12
   parser drops particles/ribbons and may not understand modern chunks.
4. **Converter regression:** sequence flag `0x20` is the in-body marker. Writing `0` makes the
   client read in-body tracks as external `.anim` and crash at offset `0x4a04`. Add a fixture
   with and without `0x20`.
5. **M2 version numbers disagree across sources.** Use magic/chunks; treat version as a hint.
6. **MOPY enum drift:** wowdev’s bits and some toolkits’ shifted enums disagree. Verify with a
   known WMO.
7. **BLP header-size drift:** wowdev’s `0x494` total (148 + 1024) vs some sources’ 156-byte
   header. Use the magic and parse offsets/sizes; do not hardcode a header size without checking.
8. **No BLP3; no GoWo WoW exporter.** Both are premise corrections, not facts to encode.
9. **Forever has modern UI atlas DB2s.** Do not assume the 1.12 UI texture scheme for Forever.

---

## 9. Smallest first slice and verification plan

1. Pin `wowf 1.60.1.71542`; record `.build.info` and build config
   `923911cd4be5bfb5bda70fb7d1faef6d`; note product `wowf`, install `_forever_`, CASC `Data`.
2. Build a fixture set:
   - one 1.12.1 MD20 v256 with embedded skins;
   - one MD20 v257;
   - one MD21 with `SFID/AFID/BFID/PFID/TXID`;
   - one MD21 with `LDV1` (Classic Era);
   - one 0-byte stub;
   - one BLP1 and one BLP2 (DXT1/3/5);
   - one WMO v17 root/group with `MOTX` and portals;
   - one modern WMO root with FDIDs/`MPY2` if the extract contains one.
3. Parse each with warcraft-rs, pywowlib, and wow.export; compare counts and hashes. Test the
   0/11,239 item-model join against both `ModelFileDataID` and `FileDataID` keys, using the
   1,072 resolving CreatureModelData FDIDs as a control.
4. Decide whether Forever assets should be normalized to the 1.12 layout or kept modern and
   downported only for 1.12 consumers. Recommend: keep modern, downport at the boundary; do not
   rewrite the client’s own files.

---

## 10. Sources

- https://wowdev.wiki/M2
- https://wowdev.wiki/M2/.skin
- https://wowdev.wiki/M2/.skel
- https://wowdev.wiki/PHYS
- https://wowdev.wiki/BONE
- https://wowdev.wiki/WMO
- https://wowdev.wiki/WMO/v14
- https://wowdev.wiki/WMO/v17
- https://wowdev.wiki/WMO/Rendering
- https://wowdev.wiki/BLP
- https://wowdev.wiki/DB/UITextureAtlas
- https://wowdev.wiki/DB/UITextureAtlasMember
- https://warcraft.wiki.gg/wiki/Structure_AtlasInfo
- https://warcraft.wiki.gg/wiki/API_GetAtlasInfo
- https://github.com/samwhosung/wow-1121-client-internals/blob/main/docs/models.md
- https://github.com/samwhosung/benilla/blob/main/crates/benilla-assets/src/wmo.rs
- https://github.com/wowemulation-dev/warcraft-rs/blob/main/CHANGELOG.md
- https://warcraft-rs.readthedocs.io/en/latest/formats/graphics/m2.html
- https://warcraft-rs.readthedocs.io/en/latest/formats/graphics/wmo.html
- https://warcraft-rs.readthedocs.io/en/latest/convert-testing-results.html
- https://github.com/Kruithne/wow.export/blob/main/CHANGELOG.md
- https://github.com/Coldensjo/Meld/issues/363
- https://raw.githubusercontent.com/iamcal/World-of-MapCraft/master/forever/README.md
- https://raw.githubusercontent.com/ericosg/wow-forever-addons/main/kb/research/forever-platform.md
- https://github.com/wowdev/wow-listfile
- http://zezula.net/en/casc/main.html
- https://github.com/wowdev/TACTKeys
- https://github.com/Kruithne/wow.export/blob/main/CHANGELOG.md
- https://octowow.st/git/praxis/WoW-Hybrid-gateway/src/branch/main/docs/DEVELOPMENT_BACKLOG.md
- https://blog.marlam.in/the-tavern
- https://wowmodding.net/topic/1582-how-to-install-wow-blender-studio-addon
- https://raw.githubusercontent.com/MaxtorCoder/MultiConverter/master/MultiConverter.Lib/Converters/ModelConverter.cs
- https://forever.rexas.tools/patchnotes/1.60.1.70634
- https://guide.wow4ever.se/en/items
