# WOW-3D-SPIKE — headless 3D export on wowf 1.60.1.71542

**Date:** 2026-12-22 (run 2026-12-22 ~22:0x EST / 2026-12-23 03:0x UTC)
**Author:** fry (docs spike, card `t_ebe1cc91`)
**Build pinned:** `wowf` 1.60.1.71542 (enUS), install
`/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_`
**Tool:** `hated-wow-mcp` 0.10.1 (npm latest, `npx -y`), vendoring **wow.export 0.2.19**
**Output location (private, outside git):** `/home/ian/notthott-models-spike/` — deleted at walkback
**Status:** complete. This doc is standalone; the exported models were deleted after measurement.

---

## 1. Verdict

**Headless 3D export works on 71542 — for M2→GLB and WMO→GLTF, not for WMO→OBJ.**

| Path | Result on 71542 | Evidence |
|---|---|---|
| M2 → GLB (one prop, no anims) | **Works.** 109,052 B single file, embedded PNG texture, glTF Validator: **0 errors**, 3 advisory warnings | §3 |
| M2 → GLB (with `animations: true`) | Works but writes **1 animation with 0 channels** (empty clip) | §3.4 |
| WMO → GLTF (gianttotem) | **Works, geometry complete** — 12,669 triangles = every render batch in the WMO; validator 0 errors; but **all 9 primitives use one LOD1 material**, doodads excluded | §4.3 |
| WMO → OBJ (gianttotem) | **Broken geometry** — 4,223 faces vs 12,669 recorded; exactly **1/3 of every render batch**; **0 `usemtl` lines**; MTL holds only LOD textures | §4.2 |
| WMO → OBJ (prisonguardtower) | **Broken geometry** — 422 faces vs 1,266 (exactly 1/3); **no MTL written at all** despite the tool's stdout claiming one | §4.4 |
| `splitGroups: true` | Splits the same broken mesh; **does not fix** the 1/3 face loss | §4.2.3 |

The 0.2.19-vs-0.2.20 caveat (skill §4 / pitfall) **did not block any of these paths in practice on 71542**. The glTF generator string still reports `hated-wow-mcp v0.2.19`, i.e. the vendored wow.export version, and both M2→GLB and WMO→GLTF ran cleanly. Treat 0.2.19 as working for these two formats on this pin; the untested surface (terrain, batch, WMO doodads in GLTF) remains unverified.

**A three.js viewer card is justified**, scoped to **M2→GLB and WMO→GLTF only**, with **no download affordance** (owner ruling 4). Estimated cost: **7–12 person-days** plus per-asset export time, assuming the viewer ships in the existing site app (that app is not in this checkout — see §8.3).

---

## 2. Environment, method, and one operational gotcha

- `wow_install_info` with no settings returned **"No World of Warcraft installation found."** The install exists at the Battle.net/Proton path above, but the MCP's auto-detection did not find it. Setting `WOW_INSTALL_PATH=/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft` (the **parent** of `_forever_`) made it report:

  ```
  1 installation(s):
    WoW Forever (Camelot)
      path: .../World of Warcraft/_forever_
      build:  1.60.1.71542
  ```

  **This is a missing step in the wow-art skill:** every run must set `WOW_INSTALL_PATH` to the install root, not rely on detection.

- `wow_data_status` (before starting): file index synced `2026-12-23T02:55:25.931Z` — 2,320,761 total known files, 178,542 interface files, 37,646 icons, **`mode: interface only`**. Atlas index is Retail-only (12.1.7.71586, 18,116 elements / 2,571 sheets); **"Atlas not built for: classic, vanilla, forever."** Model search nevertheless resolved `world/**` M2/WMO paths and FDIDs, so the interface-only mode did not block model export in this slice. It would block atlas-based workflows for forever.
- I drove the MCP over stdio (Python `mcp` SDK, `npx -y hated-wow-mcp`) with `WOW_INSTALL_PATH` set. Tool versions: MCP package **0.10.1**; vendored **wow.export 0.2.19** (confirmed in the package's `THIRD_PARTY.md` and in every glTF `asset.generator`: `hated-wow-mcp v0.2.19`).
- Validation: `@gltf-transform/cli validate` (Khronos glTF Validator under the hood) on every GLB/GLTF, plus a manual GLB/GLTF JSON parse (chunk layout, accessor/vertex counts, index ranges, image embedding, external URI check).
- The skill names "Khronos glTF Validator"; the CLI actually used was `@gltf-transform/cli validate`. Same validator, different wrapper — record which one a rerun uses.

---

## 3. Slice 1 — one non-humanoid prop (M2 → GLB)

### 3.1 What was exported

| Field | Value |
|---|---|
| Model | `world/kalimdor/mulgore/passivedoodads/thunderbluffelevator/elevatorcar.m2` |
| FileDataID | **202316** |
| Class | passivedoodad prop (not a creature, not a player race) |
| Request | `wow_model_export {model: 202316, outputDir: /home/ian/notthott-models-spike/prop-elevatorcar, format: "glb", animations: false}` |
| Tool / build | hated-wow-mcp 0.10.1 / wow.export 0.2.19 / wowf 1.60.1.71542 |
| Wall time | **9.6 s** end-to-end (incl. ~1.5 s MCP startup) |

### 3.2 Output files and sizes

```
prop-elevatorcar/world/kalimdor/mulgore/passivedoodads/thunderbluffelevator/elevatorcar.glb   109,052 B  sha256:17ea33db9070f1d1…
```

One self-contained GLB. The embedded texture is a 256×256 RGBA PNG (75,920 B inside the BIN chunk). No external URIs, no sidecar textures, no `.anim` files.

Structure (parsed from the GLB JSON chunk): 9 nodes, 3 meshes, 1 skin, 1 material, 1 texture, 1 image, 10 accessors, 1 buffer (105,454 B), 0 animations. Material `bm_thunder_roof_01` uses a baseColorTexture and `metallicFactor: 0`; `extras.wowBlend: 0`. The scene root is node 0 (`elevatorcar`) with children 1, 6, 7, 8; nodes 6–8 are the skinned geoset meshes.

### 3.3 Verification

- **glTF Validator (`@gltf-transform/cli validate`): No errors.** Three advisory warnings, all benign for a static viewer:
  - `NODE_SKINNED_MESH_NON_ROOT` at `/nodes/6`, `/7`, `/8` — the skinned meshes are not the root node, so parent transforms do not drive them. Expected for M2 geoset nodes; animation would need the skin root handled by the viewer.
  - `UNUSED_OBJECT` on `TEXCOORD_1` for all three meshes — UV1 is unused; the model carries one UV set.
- **Textures resolve:** the single image is embedded (bufferView), PNG signature/dimensions check out (256×256, bit depth 8, colour type 6 = RGBA). No missing texture slot: 1 material → 1 texture → 1 image, all referenced.
- **No missing slots:** every mesh primitive has POSITION/NORMAL/TEXCOORD_0 and a material; no primitive is material-less.

### 3.4 With `animations: true` (same model)

File: `prop-elevatorcar-anim/…/elevatorcar.glb`, **109,132 B** (80 B larger). Structure: 9 nodes, 3 meshes, 1 skin, **1 animation with 0 channels**, 1 texture, 1 material. The animation container exists but is empty — the exporter wrote a no-op clip for this asset. For a viewer, export `animations: false` and treat the result as static; do not assume animation export is functional until a track-bearing M2 is tested (out of scope here).

---

## 4. Slice 2 — one WMO (WMO → OBJ and WMO → GLTF)

Two WMO roots were exported: `gianttotem.wmo` (113750, a large structure with portals/doodads) and `prisonguardtower.wmo` (107097, a small single-group building). Both were exported as OBJ (default and `splitGroups: true`) and gianttotem also as GLTF, to separate a writer problem from a parser problem.

### 4.1 What the sidecar contains (both formats)

The tool writes a companion `.json` beside the mesh. For gianttotem it is a full WMO record:

- `counts`: material 10, group 2, portal 5, light 0, model 6, doodad 25, set 1, lod 4
- `portalVertices`: 20 vertices; `portalInfo`: 5 portals (startVertex/count/plane)
- `groups`: 2 (`Exterior01`, `Interior03`) with render batches. Face totals: Exterior01 = 18+120+144+1563+1251+489 = **3,585**; Interior03 = 2,730+147+6,207 = **9,084**; **total 12,669**
- `doodads`: 25 entries with offset/flags/position/rotation/scale/color
- `textures`: 10 entries — 7 original dungeon BLP FileDataIDs (`bm_thunder_roof_02`, `bm_thunder_logs_01`, `bm_thunder_ramp_01`, `bm_thunder_logcap_01`, `bm_thunder_ttmdesign_01`, `bm_thunder_wood_01`, `bm_thunder_ttmcow_01`) and 3 LOD textures (`gianttotem_000_lod1/2/3.png`, FDIDs 8490359–61)
- `groupIDs`, `fileDataIDs` (6), `wmoID` 779, `version` 17, bounding boxes, fog, flags

For prisonguardtower: `counts` material 7, group 1, portal 0, light 0, model 0, doodad 0, set 1, lod 0; one group `tower` with 7 render batches totalling **1,266** faces.

**This is the important nuance for owner ruling 3:** the WMO **sidecar** carries portals, doodad transforms, group IDs and texture FileDataIDs. The glTF mesh does not. If a future feature needs spatial data, the JSON is the carrier — not the viewer mesh (glTF is lossy for collision semantics, as the owner's caveat records).

### 4.2 WMO → OBJ (gianttotem, 113750)

**(a) Default export.** `gianttotem.obj` **785,161 B**, `gianttotem.mtl` **210 B**, 3 LOD PNGs (358,898 / 355,708 / 164,633 B), `gianttotem.json` 102,886 B. Wall 9.5 s.

- Header: `# Exported using hated-wow-mcp`, `o gianttotem`, `mtllib gianttotem.mtl`.
- **9 groups**: `Exterior010`–`Exterior015` and `Interior030`–`Interior032`. Per-group faces: 6, 40, 48, 521, 417, 163 and 910, 49, 2069 → **4,223** total.
- **0 `usemtl` lines.** The OBJ references an MTL but never assigns a material to a single face. A loader sees untextured geometry.
- MTL defines only `mat_gianttotem_000_lod1/2/3`, each mapping to one of the three LOD PNGs. The 7 original dungeon textures are not in the MTL.
- Vertex count 3,925; every face index is in range (max index 3,925 = vertex count, no out-of-range).

**The face loss is exact and systematic.** Each render batch contributes exactly one third of its recorded triangles:

| Batch (recorded faces) | OBJ faces (same batch) | Ratio |
|---|---|---|
| 18 | 6 | 1/3 |
| 120 | 40 | 1/3 |
| 144 | 48 | 1/3 |
| 1,563 | 521 | ≈1/3 |
| 1,251 | 417 | 1/3 |
| 489 | 163 | 1/3 |
| 2,730 | 910 | 1/3 |
| 147 | 49 | 1/3 |
| 6,207 | 2,069 | 1/3 |
| **12,669** | **4,223** | **1/3** |

This is not LOD selection (a LOD would not be exactly 1/3 of every batch, and the vertex counts are the full 3,925). It is a writer bug: two thirds of the triangles are dropped.

**(b) `splitGroups: true`.** Same WMO, same wall time (9.8 s). It wrote two OBJs — `gianttotem_Exterior01.obj` 288,263 B and `gianttotem_Interior03.obj` 487,490 B — with face counts 1,195 and 3,028 (sum 4,223, same total), the same MTL (210 B, LOD materials only), and still **0 `usemtl` lines**. `splitGroups` splits the mesh by root group; it does not restore triangles or materials.

**(c) WMO → GLTF (same WMO).** `gianttotem.gltf` 6,524 B + `gianttotem.bin` 150,656 B + the same 3 LOD PNGs. Wall 9.6 s.

- **Geometry is complete:** 9 meshes / 9 primitives, one per render batch. Index accessor counts are 18, 120, 144, 1,563, 1,251, 489, 2,730, 147, 6,207 — **summing to exactly 12,669**, matching the sidecar's render batches. Vertices 3,925.
- **Textures are wrong for hero use:** 3 materials, all LOD textures; **all 9 primitives use material 0** (`mat_gianttotem_000_lod1`); materials 1 and 2 are unused. The 7 original dungeon textures are not referenced at all. The mesh is shaded with a single 512² LOD1 texture.
- **No doodads:** 9 primitives = 9 render batches; the 25 doodads and 6 models exist only in the JSON sidecar. This matches the documented "no WMO doodads in GLTF" limitation.
- **Validator: No errors**, with 2 `UNUSED_OBJECT` warnings for `/materials/1` and `/materials/2`.

### 4.3 WMO → OBJ (prisonguardtower, 107097) — the small control

`prisonguardtower_tower.obj` **104,369 B**, `prisonguardtower.json` 28,478 B. Wall 9.5 s.

- The WMO records 1 group `tower` with 7 batches totalling **1,266** faces. The OBJ has **422** faces and 580 vertices — **exactly 1/3** again (422 × 3 = 1,266).
- **No MTL file exists.** The tool's stdout said "Also written: 1 OBJ, 1 MTL, 1 PLACEMENT, 1 META", but the output directory contains only the `.json` and the `.obj`. The MTL claim is false for this export.
- 0 `usemtl` lines (there is nothing to reference).
- This control rules out "gianttotem is special": the 1/3 loss and the missing MTL reproduce on a small single-group WMO with no LODs and no doodads.

### 4.4 What the WMO results mean

- **WMO → GLTF is geometrically usable** (all 12,669 triangles, validator-clean) but is **texture-simplified to one LOD1 material** and **excludes doodads**; for a viewer mesh it is acceptable as a blockout/first pass, not as a hero asset with correct materials.
- **WMO → OBJ is not usable as-is**: 1/3 triangles, no material assignments, and a missing MTL on at least one export. The `wow-art` skill's "WMO→OBJ ✅" and the landscape's "WMO→OBJ ✅ (WMO/terrain)" are wrong in practice.
- The JSON sidecar is the most complete WMO output (spatial data, doodad transforms, texture FDIDs) and should be the audit/takedown record for any WMO work.

---

## 5. The 0.2.19 vs 0.2.20 caveat — verification result

The skill says the MCP vendors wow.export 0.2.19, which predates the 0.2.20 `wowf` fix, and warns to verify on 71542 before trusting it.

**Verified:** the MCP package is 0.10.1 and its `THIRD_PARTY.md` names wow.export **0.2.19**; every glTF/GLB header says `hated-wow-mcp v0.2.19`. On the pinned 71542 install:

- M2 → GLB: worked, validator-clean, 9.6 s.
- WMO → GLTF: worked, geometry complete (12,669 triangles), validator-clean, 9.9 s.
- WMO → OBJ: ran, but produced the 1/3-triangle / no-`usemtl` defect described above — a writer defect, not a build-compatibility failure (the same WMO → GLTF path is complete).

Conclusion: **0.2.19 is not blocking these two formats on 71542.** The caveat should be downgraded from "verify before trusting" to "verified working for M2→GLB and WMO→GLTF; unverified for terrain/batch/doodads-in-GLTF". If a future path needs the 0.2.20 `wowf` fix, test it explicitly rather than assuming.

---

## 6. wow-art skill corrections (the first-test deliverable)

Each row is a place the installed `wow-art` SKILL.md / reference was wrong, missing, or incomplete on this run.

| # | Skill / reference says | What actually happened on 71542 | Correction |
|---|---|---|---|
| 1 | Prerequisites/procedure assume the MCP finds the install (`wow_install_info` should see it) | With no `WOW_INSTALL_PATH`, it returned "No World of Warcraft installation found" even though `_forever_` is present at the Battle.net/Proton path | Add: set `WOW_INSTALL_PATH` to the install **root** (parent of `_forever_`); document the Proton/Battle.net path pitfall |
| 2 | Tool-choice ref / landscape: "hated-wow-mcp produces glTF (not necessarily GLB)"; landscape matrix "M2→GLB: only wow.export" | `format: "glb"` works and emits a single self-contained GLB (109,052 B, embedded PNG, validator-clean) | Correct the record: MCP does GLB for M2; only WMO→GLB was not tested. The "only wow.export exports GLB" line is stale |
| 3 | Skill step 5 / landscape: "WMO→OBJ" is the documented path; matrix says WMO→OBJ ✅, doodads "not documented" | OBJ writes exactly 1/3 of every render batch's triangles (422/1,266; 4,223/12,669), has **0 `usemtl`**, and writes no MTL for prisonguardtower despite claiming it | Replace WMO→OBJ with **WMO→GLTF** as the default; if OBJ is required, treat it as broken until a writer fix; record the 1/3 reproduction |
| 4 | Tool schema: `splitGroups` = "one object per group" | It splits the same broken mesh by root group (1,195 + 3,028 = 4,223) and does not change the face ratio or add materials | Document that `splitGroups` is a partitioning flag, not a repair |
| 5 | Skill step 5: include animations by default; verify animations | `animations: true` produces 1 animation with **0 channels** (empty clip) for a track-free prop; file grows only 80 B | Note the empty-animation behavior; test a track-bearing M2 before claiming animation export; static export is the honest default for viewers |
| 6 | Skill pitfall: "no WMO doodads in GLTF" | True for the mesh (9 primitives = 9 batches), but the JSON sidecar carries **25 doodads** with full transforms and **5 portals** with vertices | Clarify: doodads/portals are absent from the glTF **mesh** but present in the sidecar; the sidecar is the spatial carrier (owner ruling 3) |
| 7 | Skill: WMO export is just "WMO→OBJ"; texture handling unstated | Both WMO outputs use only `gianttotem_000_lod1/2/3`; the GLTF uses **one** LOD1 material for all 9 primitives, leaving materials 1–2 unused; the 7 original dungeon textures are unused | Add a texture-fidelity check: compare exported materials/textures to the sidecar's material list; flag LOD-only substitution |
| 8 | Skill verification: "Khronos glTF Validator" | Run through `@gltf-transform/cli validate` (gltf-validator under the hood) | Name the actual CLI/entry point and record the wrapper version in the manifest |
| 9 | Skill: file index is "built" / full index assumed | `wow_data_status` reports `mode: interface only` and "Atlas not built for: … forever" (Retail-only atlas 12.1.7.71586). Model search still resolved `world/**` M2/WMO, but atlas workflows would not | Record index mode and atlas coverage per client; don't assume a full client index or a forever atlas |
| 10 | Skill step 5 expects "one M2, one WMO root with its group, and one BLP" | This slice tested M2 and WMO only; BLP was out of scope by the card | Scope the recipe per slice; the BLP leg is still unverified on 71542 |
| 11 | Skill records the vendored wow.export version but not the MCP version | MCP package is **0.10.1**; vendored wow.export is **0.2.19** | Pin both in the manifest (tool package + vendored engine); they change independently |

Also confirmed (not corrections): the known player hair/face gap was not exercised — no player/race model was exported, so the spike says nothing about it. The 1,072-FDID creature control group from the skill was not needed for a prop + WMO slice.

---

## 7. Owner rulings vs the committed policy (record, don't re-argue)

The owner ruled on 2026-12-22, before this spike:

1. 3D models are **in scope** of the art acceptance — display-only from the sidecar, same takedown terms.
2. Derived binary formats are **permitted** (M2→GLB is the same derived-asset class as the stitched-map ruling; recipe + complete file list belong in the takedown/audit record).
3. **FULL WMO including spatial data** may be extracted and held (collision, portal, flag data). Recorded caveat: glTF is lossy for collision semantics; if a future feature serves that data it needs its own encoding (sidecar OBJ or structured layer), not the viewer mesh. No current page needs it.
4. **Streaming = display**: same-origin per-model fetch is display, not distribution. **No download button, no zip/bulk endpoint.**

The committed policy already carries the rulings: commit **4915f14** (`docs: record owner 3D rulings …`, card `t_4d940c64`, PR #71) added a **"3D models — 2026-12-22 ruling"** block to `ART-AND-TAKEDOWN-POLICY.md` §1 covering all four points, and a **"Streaming boundary — 2026-12-22 (3D ruling)"** line to §2. This spike does not amend the policy. What it adds is measured consequence, not a rights claim:

- The policy permits extraction/holding and display-only streaming; it does not claim exporter fidelity. Measured: the WMO GLTF is geometry-complete but **texture-simplified** (all 9 primitives use one LOD1 material; the 7 original dungeon textures are unused), and the WMO OBJ is **defective** (exactly 1/3 of triangles, 0 `usemtl`, no MTL on one export). A viewer should therefore use the GLTF mesh and treat the JSON sidecar as the material/spatial record.
- The glTF-lossiness caveat is recorded once in the policy and again in §4.1. No current page needs spatial data, so this is a note for a future feature, not a blocker.
- No serving changes, no repo art, and no models were committed — only this doc.

(Note: the shared checkout's working-tree policy file was behind `origin/main` at spike time; the committed 4915f14 text is authoritative.)

---

## 8. Viewer card: justified, and what it would cost

### 8.1 Why yes

- M2→GLB is clean and cheap: 9.6 s per model, 109 KB for a small prop, validator-clean, textures embedded, no missing slots. A viewer can render it directly.
- WMO→GLTF is geometrically complete (12,669 triangles, validator-clean) and gives a world-model mesh; it is texture-simplified and doodad-free, so it fits a viewer's world-model pane, not a hero asset.
- The sidecar pattern already exists for icons/maps (outside-repo storage, FDID-named files, manifest, display-only). 3D is the same class with a different loader.
- Owner rulings 1–4 green-light display-only streaming with no download affordance; the only build question is whether the pipeline is reliable enough — it is, for these two formats.

### 8.2 What the card should be (smallest useful shape)

- A page/model detail route (e.g. `/models/{fileDataID}`) plus a model list, rendering a GLB/GLTF with three.js + GLTFLoader, orbit/zoom, loading/error/empty states, and a text fallback (name, FDID, build, source, triangle/texture counts).
- Same-origin per-model fetch only; **no download button, no zip, no bulk endpoint** (ruling 4). No serving changes beyond static hosting of the sidecar.
- Manifest: FDID → file (glb/gltf+bin), sha256, source path/build, tool versions, triangle/material/texture counts, and the JSON sidecar for WMO spatial data (if ever shown).
- QA: validator clean on every committed asset; visual check; responsive/a11y pass; performance budget (start with the 109 KB prop).

### 8.3 Cost estimate (person-days, order-of-magnitude)

Assumption: the viewer ships in the existing site app. **That app is not in this checkout** — `toolkit/` is the Python API/search engine and `notthott-serve/deploy/` is a docs mirror. Confirm the app location and its static-asset conventions before committing this estimate.

| Work | Estimate |
|---|---|
| Export/sidecar pipeline: batch M2→GLB + WMO→GLTF, FDID naming, sha256, manifest, storage outside repo, re-run/verify | 2–3 |
| Viewer page: three.js scene, loader, camera/controls, loading/error/empty, text fallback, responsive + a11y, no download affordance | 3–5 |
| Wiring: model list/detail routes, manifest ingestion, build-pin label | 1–2 |
| QA: validator on every asset, visual + a11y + performance, sidecar 404/route checks | 1–2 |
| **Total** | **7–12** |

Plus: per-asset export ~10 s (M2) / ~10 s (WMO) and storage; a 1,000-model sweep would be ~2.8 h of export, but this card should **not** bulk-export — select models per page. If the site app must be built from scratch, add app-shell/routing cost (not estimated; unknown). The WMO OBJ writer defect is **not** in this scope: standardize on GLTF and skip OBJ unless a fix lands.

### 8.4 Smallest first slice (one card's worth)

One page, one model: the elevator car (FDID 202316, 109,052 B GLB, validator-clean). Manifest entry, same-origin fetch, no download affordance, text fallback. Acceptance: asset loads in the viewer; validator clean; no download affordance anywhere on the route; sidecar serves 200 with the expected `model/gltf-binary` (or `model/gltf+json` for GLTF); toolkit asset route still 404s. That proves the pipeline and the policy surface before any batch.

---

## 9. Out of scope (this spike does not do)

- BLP/texture extraction and atlas work (the skill's third leg; unverified on 71542 here).
- Player/race models, hair/face, armor meshes — explicitly excluded by the card.
- Batch export or an asset pack; bulk sweeps; any zip/download endpoint.
- Serving changes, repo art, or committing any exported model.
- Fixing the WMO OBJ writer, or building a replacement exporter.
- Animation authoring or track-bearing M2 animation export testing.
- WMO collision/portal serving (the JSON sidecar holds the data; glTF is lossy; no current page needs it).
- License/vendor decisions beyond recording that hated-wow-mcp/wow.export are MIT and may be wrapped with notice.

## 10. Open decisions (owner)

1. **Standardize on WMO→GLTF and drop WMO→OBJ** until the writer is fixed? (Recommendation: yes for the viewer; keep OBJ only as a diagnostic.)
2. **Accept LOD1-only texturing for WMO viewer models**, or require a material/texture mapping fix before any WMO is shown? (Recommendation: fix before hero use; blockout is fine.)
3. **Policy amendment** to supersede the "3D open / not accepted" text with the four 2026-12-22 rulings, including the glTF-lossiness caveat and the no-download rule.
4. **Vendor/fork the exporter** (MIT, allowed with notice) or wait for an upstream fix to the OBJ writer and the empty-animation behavior? (Recommendation: wrap as-is for GLTF; do not vendor until a per-file scan and an upstream fix window.)

## 11. Reproduce

```
export WOW_INSTALL_PATH="/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft"
npx -y hated-wow-mcp            # MCP server; tools: wow_model_export, wow_model_search, wow_data_status

# prop (M2 -> GLB)
wow_model_export {model: 202316, outputDir: /home/ian/notthott-models-spike/prop-elevatorcar,
                  format: "glb", animations: false}

# WMO (WMO -> OBJ, then split, then GLTF)
wow_model_export {model: 113750, outputDir: .../wmo-gianttotem,       format: "obj"}
wow_model_export {model: 113750, outputDir: .../wmo-gianttotem-split, format: "obj", splitGroups: true}
wow_model_export {model: 113750, outputDir: .../wmo-gianttotem-gltf,  format: "gltf"}

# validate
npx -y @gltf-transform/cli validate <file.glb|file.gltf>
```

Counts/IDs live in this doc only. Exported models stayed in `/home/ian/notthott-models-spike/` (outside git) and were deleted at walkback. Commit: `docs/evidence/WOW-3D-SPIKE.md` by explicit path; no other repo files touched.