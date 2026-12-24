# MODEL-VIEWER-BRIEF — 3D model viewer for item + NPC pages

**Date:** 2026-12-23 (owner feedback: "item and npc pages are still missing 3d models")
**Task:** `t_413a6b35` · **Owner:** fry · **Type:** docs-only brief (no cards, no code, no assets)
**Build pinned:** `wowf` 1.60.1.71542 (enUS), build key `8974db196b2e67b4609f41ce1a88f552`
**Status:** scoping brief. The spike (`t_ebe1cc91`) proved the pipeline; no viewer card was ever cut.
**Estimate:** 7–12 person-days across 4 slices (spike §8.3), plus per-asset export time.
**Deliverable of this file:** `docs/evidence/MODEL-VIEWER-BRIEF.md` at the repo root. Nothing else is written.

---

## 1. Verdict

The owner's feedback is correct and reproducible: `/items/733` and `/npcs/1` return 200 with **0**
occurrences of `viewer|model-viewer|gltf`, and `/models/202316` / `/model-files/202316.glb` return
**404**. There is no model viewer, no model route, and no model asset on the live site. The spike's
two assets live outside the repo in `/home/ian/notthott-artifacts/models-71542/` (109,852 B GLB +
a 1,044,466 B WMO set), and the spike card itself says a three.js viewer card is justified
(M2→GLB and WMO→GLTF only, no download affordance per owner ruling 4, est. 7–12 person-days).

The data to feed a viewer is real and larger than the spike's two samples: on the 71542 base export,
**8,891 items → 4,877 distinct mesh FDIDs** resolve through the corrected display chain, and
**190/190** client creature records resolve to a model FDID (1,071 real creature FDIDs). The honest
remainder is large: **23,189 of 32,080 Item rows** have no resolvable model in this export, and
**8,306 Item rows have no display-info row at all**. That remainder is *not* yet proven to be
client-absent — it is export-absent, and per PLAN.md §19 it needs an install-wide check before the
word "cannot" is used.

**Recommendation:** cut four landable slices as scoped below, in order. Slice 1 starts with two
real item/creature exports (item 19019 → FDID 148234; creature 2671 → FDID 126061) and two
negative controls (item 733, NPC 1), not the spike's prop/WMO pair. The spike's 202316/113750
assets stay in the store as pipeline fixtures but are not item/creature content.

**What would change this verdict:** a re-pin to 1.60.1.71619 that changes the FDID set, or an
install-wide check that shows a material share of the 23,189 actually has models the export lacks.
Both are recorded, not assumed.

---

## 2. What exists today (measured 2026-12-23, live `:8123`)

### 2.1 Site state

| Check | Result |
|---|---|
| `grep -cEi 'viewer\|model-viewer\|gltf'` on `/items/733` | **0** |
| same on `/npcs/1` | **0** |
| `GET /models/202316` | **404** (48,109 B SPA fallback) |
| `GET /model-files/202316.glb` | **404** |
| `GET /model-files/113750.gltf` | **404** |
| `/items/733` body | 53,354 B; `model` occurrences 0; `display` occurrences are CSS only |
| `/npcs/1` body | 53,511 B; `model` occurrences 0 |

The store `/home/ian/notthott-artifacts/models-71542/` holds only the spike pair:

```
202316.glb    109,852 B   (M2 prop, elevatorcar, validator 0 errors)
113750.gltf    6,496 B    (WMO gianttotem, geometry complete, LOD1-only material)
113750.bin   150,656 B
113750-lod1/2/3.png        (362,152 / 359,068 / 166,094 B)
manifest.json   4,738 B    (build 1.60.1.71542; per-asset hashes; triangle caveat)
README.md       1,231 B
```

**Doc/state mismatch to carry into the build:** `models-71542/README.md` claims the toolkit serves
`/model-files/<name>` and `/models/<fileDataID>` viewer pages. Both 404 today. The README describes
the intended contract, not a built route. The brief must not treat it as implemented; Slice 2 is
what creates those routes.

The spike manifest itself records the triangle correction: `113750` has **12,669 indices / 4,223
triangles** (mode 4, index count ÷ 3). The spike doc's "12,669 triangles" label is wrong; the
manifest's `triangles: 4223` is the correct convention. Any viewer/copy must say triangles, not
indices, and must not reuse the spike's 12,669 figure as a triangle count.

### 2.2 Spike evidence (docs/evidence/WOW-3D-SPIKE.md, 2026-12-22)

| Path | Result on 71542 | Consequence for this brief |
|---|---|---|
| M2 → GLB | works; 109,052 B first run, 109,852 B re-run; validator 0 errors + 3 benign advisories; embedded PNG | default item/creature format |
| M2 → GLB with `animations: true` | 1 animation with **0 channels** (empty clip) | export `animations: false`; viewer is static |
| WMO → GLTF | works; 9 primitives / 12,669 indices = 4,223 triangles; validator 0 errors; **all primitives use one LOD1 material**; no doodads | usable as blockout/world pane, not hero materials |
| WMO → OBJ | **broken**: exactly 1/3 of every render batch (4,223/12,669; 422/1,266), 0 `usemtl`, no MTL on one export | **do not use**; standardize on GLTF |
| `splitGroups: true` | splits the same broken mesh; does not fix it | not a repair |
| Tools | `hated-wow-mcp` 0.10.1, vendored `wow.export` 0.2.19, `@gltf-transform/cli validate` | pin all three in the manifest |

Owner rulings (2026-12-22, recorded in `ART-AND-TAKEDOWN-POLICY.md` §1–2, commit 4915f14):
3D is in scope of art acceptance; derived binaries permitted; full WMO spatial data may be held
(glTF is lossy for collision semantics); **streaming = display, no download button / no zip / no
bulk endpoint**. This brief does not re-argue those rulings.

### 2.3 Data: the corrected chain and the true denominators

**Provenance label (operator-provided, 2026-12-23):**

```
build=1.60.1.71542 locale=enUS layer=base
source=wowf-1.60.1.71542.sqlite@sha256:102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42
retrieved=2026-12-22 tool=sqlite3 (joins: ItemModifiedAppearance→ItemAppearance→ItemDisplayInfo→ModelFileData.ModelResourcesID)
```

No hotfix DBCache replay is recorded for this export file, so **every number below is base layer
only**. Table-by-table rows: `Item 32080`, `ItemModifiedAppearance 16917`, `ItemAppearance 9128`,
`ItemDisplayInfo 42698`, `ModelFileData 121134`, `CreatureModelData 1199`. The DB sha256 was
re-computed on 2026-12-23 and matches the label.

**Correct chain (re-run and confirmed):**

```
ItemModifiedAppearance (16,917 rows)
  → ItemAppearance.ID              (9,128 rows)
  → ItemDisplayInfo.ID             (42,698 rows)
  → ItemDisplayInfo.ModelResourcesID_0 / _1
  → ModelFileData.ModelResourcesID   <-- the key (not FileDataID)
  → ModelFileData.FileDataID
```

| Join | Result (71542 base) |
|---|---|
| `ItemModifiedAppearance` → `ItemAppearance` → `ItemDisplayInfo` | 16,895 distinct ItemIDs reach a display info; **16,802** exist in `Item` |
| `ItemDisplayInfo.ModelResourcesID_0` → `ModelFileData.ModelResourcesID` | 42,611 rows |
| `…ModelResourcesID_1` → `ModelFileData.ModelResourcesID` | 42,680 rows (`_1` is nonzero on only 2,097 rows) |
| Full chain (appearance path) | **7,144 distinct items → 4,839 distinct mesh FDIDs** (42,332 LOD0 rows) |
| Direct `Item → ItemDisplayInfo → ModelFileData` (nonzero resource only) | 2,279 items → 1,958 FDIDs |
| **Union of both paths** | **8,891 items → 4,877 FDIDs** |
| `Item` rows with no display-info row at all | **8,306** |
| `Item` rows with a display info but no resolvable model | **14,883** |
| `Item` rows resolving a model | **8,891** (27.7% of 32,080) |
| `Item` rows with no resolvable model | **23,189** (72.3%) |

**Cardinality per `ModelResourcesID` (all nonzero MRs in `ModelFileData`):**

| FDIDs per MR | MRs |
|---|---|
| 1 | 70,987 |
| 2 | 1,234 |
| 3+ | 1,521 |
| total | 73,742 |

**Correction to the operator note:** the headline chain numbers reproduce exactly (7,144 / 4,839 /
42,332 / 16,895 / 42,611 / 42,680). The per-MR sub-count does **not**: the reproducible query gives
**1,521** MRs with 3+ FDIDs, not 28, and **2,755** multi-FDID MRs (1,234 + 1,521), not 1,266.
The brief uses the reproducible numbers and the query in §12; any reader must get the same values
or the export has changed.

**Creature control group:**

| Check | Result (71542 base) |
|---|---|
| `CreatureModelData` rows | 1,199 |
| distinct nonzero `FileDataID` | **1,071** |
| distinct values including the `FileDataID = 0` sentinel | 1,072 |
| `CreatureModelData` rows with `FileDataID = 0` | 2 |
| `Creature` rows | 190 (IDs 2671–276331 — a sparse stub, not the full NPC roster) |
| `Creature` rows with a `CreatureDisplayInfo` | 190/190 |
| `Creature` rows resolving through `CreatureDisplayInfo → CreatureModelData → ModelFileData` | **190/190** |
| `CreatureDisplayInfo` rows | 14,238 (most have no `CreatureModelData` row) |

So the operator's "1,072 creatures" is a **model-side** count: 1,071 real creature FDIDs plus one
zero sentinel. It is not a roster count. The export's `Creature` table names only 190 of them. The
brief scopes exports by FDID (1,071) and reports roster coverage (190) separately.

**Two live-page fixtures, measured:**

| Fixture | Fact | Viewer consequence |
|---|---|---|
| `/items/733` "Westfall Stew" | in `Item` and `ItemSparse`; **0** `ItemDisplayInfo` rows | no model in this export; honest no-model state |
| `/npcs/1` "Waypoint (Only GM can see it)" | **not** in the client `Creature` table (0 rows); world-layer/oracle record | not in this client build; distinct wording from "no model" |
| `/items/19019` (client export name Thunderfury) | `ItemDisplayInfo` 30606, `ModelResourcesID_0` 16555 → `ModelFileData.FileDataID` **148234**, LOD0, flags 0 | positive first-slice item |
| `/npcs/2671` "Mechanical Squirrel" (client `Creature`) | `CreatureDisplayInfo` 7937 → `CreatureModelData.FileDataID` **126061**, LOD0, flags 0 | positive first-slice creature |

**Trap the pipeline must encode:** a naive `ModelResourcesID = 0` join returns 5 FDIDs for item 19019
(5,569,152 / 5,916,032 / 6,022,679 / 6,648,661 / 6,655,655) — all from the zero sentinel, not from
the item's model. The manifest's base-row rule must exclude `ModelResourcesID = 0` and pick one
LOD0 row per resource, never stack LODs.

**Build drift (operator, 2026-12-23):** live `wowf` is **1.60.1.71619** (BuildConfig
`2544a6cbf19971cf97258bcc87b3285c`, CDN config `3a7c581f9d4f0c94f5a827e378f3dfc1`, product config
`0d21f2f209a32c57f8c9b838cb35fd0a`; version-source response sha256
`737c609731c7f60e28ee173b2fa141bb8eea5c4237fd3f34feac90ff12776ae6`, created 2026-12-22 22:01 UTC).
71542 is one build behind. **Every number in this brief is 71542-pinned and must be re-measured if
the project re-pins.** Record: `/home/ian/notthott-data/build-pin-2026-12-23.json` (status
`DRIFT`). A separate re-pin assessment card is in flight; this brief does not block on it. Note also
the recorded 71542 CDN-config disagreement (wow-dev skill `923911cd…` vs wago.tools
`8044126c…`) — record, do not silently pick.

**PLAN.md §19 discipline:** a "no model in this client build" claim from this export is a
*hypothesis*, not proof. The export is 1,165 tables; the install-wide check (all DB2/DBC tables,
DBDefs, CASC listing, client Lua/XML where relevant) is required before a client-cannot verdict.
Field-level verdicts live in `CLIENT-DISCOVERY-2.md`; export-only rows stay marked
"unverified at install scope". The coverage page must show that label on every export-only count.

---

## 3. Design decisions settled by this brief

1. **Routes:** viewer UI is inline on `/items/{id}` and `/npcs/{id}` below the fold (no new record
   route). Model bytes are served same-origin at `/model-files/<name>` from a manifest allowlist.
   A read-only `/models/coverage` page carries Slice 4. `/models/{fdid}` is not a public route in
   v1 (the spike's README suggested it; the inline section is the smaller surface).
2. **Asset store:** `/home/ian/notthott-artifacts/models-71542/` is the durable root (never a card
   workspace, never the repo). One `manifest.json` per build pin; asset bytes never in git.
3. **Manifest statuses:** `exported`, `no-model-in-client`, `export-failed` are the task's vocabulary.
   Add `no-model-in-export` for the interim export-only state, and define that `no-model-in-client`
   is written only after the install-wide check with a `CLIENT-DISCOVERY-2.md` ledger row citation.
   Without that check the manifest must say `no-model-in-export` / `install_scope: unverified`.
4. **Base-row rule:** one row per `(ModelResourcesID, slot)` — the lowest `FileDataID` with
   `LodCount = 0`; if none, the lowest `FileDataID`; never stack LODs; never use the zero sentinel.
5. **Viewer stack:** three.js 0.160.0 + GLTFLoader, vendored same-origin (no CDN) so QA/detector
   runs hermetic and offline; MIT notice added to `THIRD_PARTY-NOTICES.md` by the implementation
   card. Static export (`animations: false`); the viewer is a rotate/zoom panes, not an animation
   player.
6. **No-model wording:** `no model in this client build` when the record exists in the client export
   but has no model; `not in this client build` when the record itself is absent from the client
   export (world-layer-only). Both carry the manifest counts and link to `/models/coverage`. Never an
   empty box, never a broken canvas.
7. **No download:** no `Content-Disposition: attachment`, no zip/bulk endpoint, no download button;
   the same-origin fetch is display only (owner ruling 4).
8. **Coverage surface:** a new read-only `/models/coverage` page, not a `FEATURES.md` edit (that
   file is on the don't-edit list). Counts are generated from the manifest + the live join, never
   hardcoded.

---

## 4. Slice 1 — asset pipeline (headless batch export)

**Goal:** produce a bounded, honestly manifested set of item and creature models from the real
export, into the durable store, with a regeneration command and a size budget — before any viewer
code depends on a file.

**Bounded first set (defined by count and by the client table join):**

| Set | Count | Selection rule |
|---|---|---|
| Item meshes | **1,000 FDIDs** | deterministic: distinct `FileDataID` from the full chain ordered by `(ModelResourcesID, FileDataID)`, `LodCount = 0`, `ModelResourcesID <> 0`, limit 1,000; manifests also list the items that map to each |
| Creature meshes | **500 FDIDs** | deterministic: distinct `CreatureModelData.FileDataID` ordered by `FileDataID`, `<> 0`, limit 500 |
| Positive fixtures | 2 | item 19019 → FDID 148234; creature 2671 → FDID 126061 (must be in the sets if the deterministic rule includes them; otherwise added explicitly) |
| Negative controls | 2 | item 733 (0 display rows), NPC 1 (0 `Creature` rows) — must **not** export; must render the honest state |
| Universe (for Slice 4, not this slice) | 4,877 item FDIDs + 1,071 creature FDIDs | measured union above |

The first set is 1,500 meshes — ~20% of the item universe by FDID (1,000/4,877) and ~47% of the
creature FDID inventory (500/1,071) — not a 110-item toy. It is still bounded so the pipeline can be validated, costed and
rolled back before a 5,948-mesh sweep.

**Export method (reuse the spike, do not re-derive the tool):**

```
export WOW_INSTALL_PATH="/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft"
npx -y hated-wow-mcp            # MCP 0.10.1 / wow.export 0.2.19
wow_model_export {model: <fdid>, outputDir: <batch>/<fdid>, format: "glb", animations: false}
npx -y @gltf-transform/cli validate <fdid>.glb
```

For WMO sources (structures/passives, not the first item/creature set) use `format: "gltf"` only;
never OBJ. Per-asset wall time measured ~9.6 s (M2) / ~9.6 s (WMO) including ~1.5 s MCP startup;
1,500 assets is roughly 4–5 h single-worker, so the card must state the worker count and a
parallelism test (the MCP is a long-running server; batch per worker, measure before promising a
wall-clock).

**Output:** `/home/ian/notthott-artifacts/models-71542/` (durable store, outside git, outside any
card workspace). Files named by FDID (`148234.glb`, plus `148234.json` sidecar only if the tool
emits one). Never a bulk zip, never a workspace copy.

**Manifest (`manifest.json`, schema `notthott-model-manifest/1`):**

```json
{
  "schema": "notthott-model-manifest/1",
  "build": "1.60.1.71542", "build_key": "8974db196b2e67b4609f41ce1a88f552",
  "locale": "enUS", "layer": "base",
  "source_db": "wowf-1.60.1.71542.sqlite",
  "source_sha256": "102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42",
  "tools": {"hated-wow-mcp": "0.10.1", "wow-export": "0.2.19",
            "validator": "@gltf-transform/cli <version>"},
  "base_row_rule": "lowest FileDataID with LodCount=0 per (ModelResourcesID, slot); never stack LODs; exclude ModelResourcesID=0",
  "assets": [{
    "fdid": 148234, "kind": "m2", "format": "glb", "file": "148234.glb",
    "source_path": "<client path>", "status": "exported",
    "entities": [{"table": "ItemModifiedAppearance", "item_id": 19019,
                  "item_display_info_id": 30606, "model_resources_id": 16555}],
    "files": [{"name": "148234.glb", "role": "model", "bytes": 0, "sha256": "..."}],
    "bytes": 0, "triangles": 0, "indices": 0, "materials": 0, "textures": 0, "meshes": 0,
    "validation": {"tool": "@gltf-transform/cli validate", "errors": 0, "warnings": [],
                   "date": "2026-12-23"},
    "exported_at": "2026-12-23T00:00:00Z", "notes": ""
  }],
  "counts": {"requested": 1500, "exported": 0, "no-model-in-client": 0,
             "no-model-in-export": 0, "export-failed": 0},
  "size_budget": {"per_asset_max_bytes": 52428800, "batch_max_bytes": 4294967296,
                  "measured_store_bytes": 1154318},
  "regenerate": "<command>"
}
```

Per-asset status is exactly one of `exported | no-model-in-client | no-model-in-export |
export-failed`; `counts` sums to `requested`. `no-model-in-client` requires an install-wide check
and a `CLIENT-DISCOVERY-2.md` ledger citation; otherwise the status is `no-model-in-export` with
`install_scope: "unverified"`.

**Size budget:** per-asset hard cap **50 MB**; per-batch cap **4 GB**; the store's measured current
size is **1,154,318 B** for the two spike assets (109,852 + 1,044,466). The manifest records actual
bytes; if a batch hits either cap the run stops and reports `export-failed`/`too-large` per asset —
never silently truncate. Average size is unknown until the first 50 assets; the card must publish
the measured mean/median/p95 before scaling to 1,500. A 1,000-mesh sweep at the spike's ~10 s/asset
is ~2.8 h export (spike §8.3), plus validation; that is compute cost, not person-days.

**"Servable" is not proven yet (operator caveat, carried):** FDID→CASC existence is unverified for
the 4,877 item FDIDs / 1,071 creature FDIDs. The `hated-wow-mcp` file index is **interface-only**
unless synced with `sync game-data -- --full`. Slice 1 must verify a deterministic sample (e.g.
20 FDIDs across size/quality/LOD strata) against the installed CASC and record the result in the
manifest (`casc_check: {sample, found, missing, method, build}`). A sample miss is a pipeline blocker,
not a per-asset note.

**Acceptance criteria (Slice 1):**

1. `manifest.json` exists in the durable store with the schema above, `build`, `source_sha256`,
   `tools`, `base_row_rule`, per-asset `status`, `bytes`, `sha256`, validation counts, and a
   regeneration command; `counts` sums to `requested`.
2. Every `exported` asset passes `@gltf-transform/cli validate` with **0 errors**; warnings are
   listed per asset and triaged (none may be an error-equivalent: missing texture slot, out-of-range
   index, invalid accessor).
3. The first-set deterministic rule is reproducible by a command and yields exactly 1,000 item /
   500 creature FDIDs (or reports the smaller available universe with the reason).
4. The 20-FDID CASC sample is checked and recorded; `found`/`missing` counts and method are in the
   manifest. Missing files are `export-failed`/`no-model-in-export`, never silently skipped.
5. No asset bytes are in git: `git ls-files` contains no `.glb/.gltf/.bin/.png` model artifact, and
   the manifest is metadata-only.
6. Re-running the regeneration command on an unchanged pin reuses existing valid files (build-once
   rule) and only re-exports missing/failed assets, recording why.
7. Negative controls 733/1 produce no asset rows and a manifest count entry of 0 exported for them.

**Out of scope for Slice 1:** bulk sweep beyond the bounded set, WMO→OBJ, animation export,
player/race models, BLP/atlas, collision/portal serving, any zip/download endpoint.

---

## 5. Slice 2 — serving (model sidecar, caching, CI validation)

**Goal:** serve the manifest-listed files same-origin with immutable caching, strong validators,
and CI gating, mirroring the icon sidecar at `:8125` / `references/icon-sidecar.md`.

**Implementation shape (mirrors `--icons-dir` → `/icons/`):**

- Add `--models-dir <path>` to the toolkit serve (default
  `/home/ian/notthott-artifacts/models-71542`), read-only, no directory listing, no path traversal.
- Serve `/model-files/<name>` only when a current manifest row covers the exact name and pin
  ("no row, no serve"). Unknown FDID/file → 404 with the honest no-model page, not an empty 200.
- Content-Type: `model/gltf-binary` for `.glb`, `model/gltf+json` for `.gltf`,
  `model/gltf-binary` buffer for an embedded GLB, `image/png` for textures; never
  `application/octet-stream` for a model the browser must instantiate.
- Caching: filenames carry the content hash or FDID+sha prefix →
  `Cache-Control: public, max-age=31536000, immutable`; `ETag` = strong `"<sha256>"`; honor
  `If-None-Match` → `304` with no body; `Last-Modified` only as a fallback.
- No `Content-Disposition: attachment`; no range/seek feature beyond what the browser needs for
  streaming; no zip/bulk endpoint; no download affordance in the UI.
- Streaming is display (owner ruling 4): same-origin per-model fetch only; no cross-origin upload,
  no bulk distribution.

**CI validation:** a sample from the manifest (the two spike fixtures + at least 20 exported
assets, stratified by kind/size) is validated in CI with `@gltf-transform/cli validate`; any error
fails the build. The sample list is generated from the manifest, not hardcoded. A separate check
asserts every manifest `exported` file exists, its sha256 matches, and no unregistered file is
served.

**Acceptance criteria (Slice 2):**

1. `GET /model-files/148234.glb` → 200, `Content-Type: model/gltf-binary`, `Cache-Control: …immutable`,
   `ETag` equal to the manifest sha256; repeat request with `If-None-Match` → `304` and 0 bytes.
2. `/model-files/..%2f..%2fetc/passwd` and any non-manifest name → 404; no directory listing.
3. Unknown FDID viewer route → the honest no-model page (200 for the page, 404 for the asset), never
   an empty canvas.
4. CI run validates the sample and fails on a deliberately corrupted GLB (positive control).
5. No `Content-Disposition: attachment`, no zip/bulk route, no download control in the UI.
6. The toolkit's `/api/v1/assets/*` boundary still 404s (models are static sidecar, not toolkit API).

**Out of scope for Slice 2:** a separate origin, CDN, signed URLs, resumable downloads, transform
proxying, or serving models through `/api/v1/assets/*`.

---

## 6. Slice 3 — viewer UI on `/items/{id}` and `/npcs/{id}`

**Goal:** a three.js viewer that loads below the fold, is keyboard-operable, respects reduced motion,
and shows an honest, non-empty state for every record — including every record with no model.

**Placement and chrome:** a dedicated section after the record's provenance/details, before the
footer. It uses the site's locked dark tokens (`--bg #0d0e11`, `--panel #14161a`, `--accent #5eb98a`,
`--amber #c9a86a`, `--line #23262c`, radius 12px, mono labels). No new palette, no gradients,
no emoji. The canvas is labelled with the record name and FDID; a server-rendered text table
(name, FDID, build, source path, triangles, materials, textures, status, manifest count) sits
immediately below/inside the section and is the no-JS fallback.

**Behavior:**

- three.js 0.160.0 + GLTFLoader, vendored same-origin; single canvas per section; one render loop
  that stops when idle and resumes on interaction (or a single static render when
  `prefers-reduced-motion: reduce`).
- Lazy-load: `IntersectionObserver` on the section; fetch the GLTF only when it enters the viewport
  (and only after the manifest has confirmed the FDID). No model bytes in the initial HTML; no
  bulk/list prefetch. The text table renders immediately.
- Camera: orbit/rotate + zoom, constrained polar angle and zoom range; reset control; pointer and
  keyboard both supported.
- Keyboard: canvas focusable (`tabindex="0"`, `role="img"` with an aria-label, or
  `role="application"` only if the interaction model demands it); arrow keys rotate, `+`/`-` zoom,
  `R` reset, `Escape` releases/blurs; visible `:focus-visible` ring; all actions also available via
  buttons for touch/mouse.
- Reduced motion: no auto-rotate, no continuous idle animation; a single static first frame at a
  fixed azimuth; explicit user gesture may rotate. Never animate on page load.
- Loading: skeleton/panel with progress byte count, not a blank box; error state with the manifest
  status and a retry that re-fetches the same immutable URL (cache-safe); abort on section
  unmount.
- No-model states (server-rendered, JS-independent):
  - record in client export, no model: **“No model in this client build”** + manifest counts
    (e.g. “0 of 1,500 exported in this slice; 8,891 of 32,080 Item rows resolve a model”) +
    link to `/models/coverage`.
  - record absent from client export (world-layer-only): **“Not in this client build”** + the same
    counts, never “no model” as if the record were missing a model.
  - manifest says `no-model-in-export`: wording “No model in this client export — install-wide check
    pending”, with the ledger requirement stated once.
  - never an empty canvas, never a broken-image icon, never a silent fallback to a different model.
- Accessibility: canvas has text alternative; all controls keyboard-operable; contrast passes the
  site tokens; the text table is reachable without the canvas; no keyboard trap.

**Performance budget:** initial page load unchanged (no model bytes before viewport entry); first
model frame < 1.5 s on the 109,852 B prop on the QA machine; parse/compile < 1 s; sustained frame
≤ 16.6 ms at 1440×900 and 390×844 on integrated graphics; canvas memory bounded (one scene, no
per-frame allocations in the render path).

**Impeccable gate (must pass at 1440 and 390):** measured baseline 2026-12-23 is **0 findings** on
both `/items/733` and `/npcs/1` at `1440x900` and `390x844`, with:

```
TMPDIR=/tmp ~/.hermes/skills/creative/impeccable/scripts/impeccable detect <url> --json --viewport 1440x900
```

(and `390x844`). Exit 0 = clean; any finding is triaged in the report with a reason, and new
viewer UI must add zero findings at both widths. The known global 390 issue (`body-text-viewport-edge`
on `footer > div` at ≤480px) is a pre-existing baseline on other pages; the implementation card
must check it on these two routes and either fix the one-line padding or record the carry with a
reason. (The detector returned 0 here, so the new section is the risk, not the footer.)

**Acceptance criteria (Slice 3):**

1. `/items/19019` and `/npcs/2671` render the model in the canvas; the asset loads from
   `/model-files/…`; the text table shows the manifest facts (FDID, build, triangles, materials,
   textures, status).
2. `/items/733` and `/npcs/1` show the honest no-model / not-in-client-build state with manifest
   counts and a coverage link; no canvas, no empty box, no broken asset request.
3. Keyboard-only pass: Tab to the canvas, arrow keys rotate, +/- zoom, R reset, Escape blurs;
   focus ring visible; everything reachable without a mouse.
4. `prefers-reduced-motion: reduce` → static first frame, no auto-rotation; with motion allowed, no
   page-load auto-rotation either (explicit interaction only).
5. Lazy-load: network panel shows zero model requests before the section intersects; one request per
   model after; no list prefetch.
6. Impeccable detector: 0 findings at 1440×900 and 390×844 on both routes (or each finding
   triaged and recorded); no new horizontal overflow at 390.
7. No download affordance, no `Content-Disposition: attachment`, no bulk endpoint reachable from
   the UI.
8. Reduced-JS/no-JS: the text table and the honest state render without JS.

**Out of scope for Slice 3:** creature animations, a dressing room, terrain, multi-model
comparisons, model upload/import, screenshots/renders as deliverables, or a separate `/models/{fdid}`
page in v1.

---

## 7. Slice 4 — coverage page (measured counts, no hardcoded numbers)

**Goal:** a read-only `/models/coverage` page (or, if the owner later approves, a `FEATURES.md` §4
row — but that file is don't-edit for this card, so the page is the v1 surface) stating how many of
N items / N creatures resolve to a display model and how many are genuinely absent, measured, not
assumed, and citing PLAN.md §19.

**Measure-first step (mandatory, before any coverage quote):** run the join against the real export,
print the table rows and the join results, and only then quote a coverage number. The baseline below
is that measurement (71542 base, no DBCache replay). Any new export/build must re-run it; a number
quoted without the run is invalid.

**Baseline table (71542 base, measured 2026-12-23):**

| Metric | Items | Creatures |
|---|---|---|
| Rows in the export's base table | 32,080 (`Item`) | 190 (`Creature`; sparse stub) |
| With a display-info row (direct or appearance chain) | 23,774 | 190 |
| With no display-info row | 8,306 | 0 |
| Resolving a model FDID (union of paths) | 8,891 | 190 |
| Not resolving a model in this export | 23,189 | 0 |
| Distinct mesh FDIDs | 4,877 (appearance 4,839 + direct adds 38) | 1,071 real (+1 zero sentinel) |
| Export status in this brief | `no-model-in-export` / `unverified at install scope` | same |

**Genuinely absent vs not-yet-known:** the page must split three states, not two:
`exported`, `no model in this client export` (record exists, no model row/path), and
`not in this client export` (record absent — world-layer-only, e.g. NPC 1). Only the first two can
show “no model in this client build”; the third shows “not in this client build”. A
`no-model-in-client` status is allowed only after the install-wide check and a ledger citation; until
then every export-only count carries `unverified at install scope`.

**PLAN.md §19 citation:** the page cites the rule, the checked surfaces (DB2/DBC tables, DBDefs,
CASC listing, client Lua/XML where relevant), the build pin, and the ledger row/“no row yet” for
each client-cannot claim. A census of the export is labeled a hypothesis about the client, never
proof of a gap. `empty` (blank string) and `missing` (no row/absent from export) render differently.

**Acceptance criteria (Slice 4):**

1. `/models/coverage` renders the baseline table with the 71542 label, provenance sha256, and the
   “base layer, no DBCache replay” note; every number is generated from the manifest + the live join
   or the documented query, not typed into the template.
2. The measure-first script is committed/run in CI (or a documented command) and its output matches
   the page on the current export; a mismatch fails the check.
3. The page distinguishes `exported` / `no-model-in-export` / `not-in-client-export` and shows the
   install-scope label on every export-only count.
4. It cites PLAN.md §19 and `CLIENT-DISCOVERY-2.md` (or states “no ledger row yet”) for each
   client-cannot claim.
5. No world-layer text values (NPC/quest/faction names, descriptions) appear; IDs, roles, counts and
   schema facts only; fixtures use synthetic labels.
6. No asset bytes in the page or its data; only counts, IDs, hashes and paths.

**Out of scope for Slice 4:** a full client-wide capability census (that is the separate re-pin /
ledger work), per-item model pages, a model browser with thumbnails, or any write to `FEATURES.md`.

---

## 8. Must-include rules (binding on the implementation card)

**8.1 Don't-edit list — all other docs.** Only `docs/evidence/MODEL-VIEWER-BRIEF.md` is written by this card.
Every other file is read-only, including but not limited to:
`ART-AND-TAKEDOWN-POLICY.md`, `PLAN.md`, `GOAL.md`, `DESIGN.md`, `FEATURES.md`, `docs/evidence/WOW-3D-SPIKE.md`,
`docs/evidence/SERVED-DATA-BRIEF.md`, `docs/evidence/ART-PIPELINE-SWEEP.md`, `docs/evidence/ART-TOOLING-LANDSCAPE.md`, `CLIENT-COVERAGE.md`,
`CLIENT-DISCOVERY-2.md`, `docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md`, `docs/evidence/REPUTATION-PAGES-BRIEF.md`,
`docs/evidence/SEARCH-FILTERS-BRIEF.md`, `docs/evidence/SPELL-TOOLTIP-BRIEF.md`, `docs/evidence/ASK-GRAPHICS-BRIEF.md`, `QA-UX-ROUND-*.md`,
`VALIDATION-RUN-*.md`, `scorecard-run*.md`, `BOARD-HYGIENE-*.md`, `OWNER-RISK-*.md`, all
`references/*`, `toolkit/**`, `toolkit/openapi.yaml`, tests, configs, `.github/**`, and any dated
evidence record. Corrections go to `POST /corrections` (form-encoded, appended to
`corrections.jsonl`) or to a **new dated** record — never an edit to a historical report. If a
verdict changes, write a new dated record; do not rewrite the old one.

**8.2 Counts-only rule for world-layer text.** No extracted world-layer text values (NPC/quest/
faction names, descriptions, zone text) are quoted in this brief, in code, tests, fixtures or the
coverage page. Records are identified by ID and role; example labels are synthetic. Every number is
a count, a schema fact, or a structural fact from the pinned sources. Client-export names may appear
only where the page itself displays them, and fixtures still use synthetic labels.

**8.3 No asset bytes in git.** Models live only in
`/home/ian/notthott-artifacts/models-71542/` (durable store). The repo gets this brief and, at most,
generated manifest metadata (IDs, statuses, counts, sizes, sha256, pin) — never `.glb/.gltf/.bin/
.png` model bytes. CI check: `git ls-files` must contain no model-artifact extension; `.gitignore`
keeps them out; the manifest is generated, not hand-edited, and carries the pin.

**8.4 Measure first.** The coverage number is invalid until the ItemDisplayInfo/creature-display
join is run against the real export and the true denominator is printed. The baseline in §7 is that
run; re-run on any new export/build/pin before quoting a new number.

**8.5 No cards, docs only.** This card creates no kanban cards and ships no code. The implementation
card(s) owned by the next profile own the code, the server flag, the CI check, and the manifest
writes; this brief only scopes them.

---

## 9. Explicitly NOT in scope

- **Creature animations** (no track-bearing M2 animation export was verified; `animations: true`
  produced an empty 0-channel clip; the viewer is static).
- **Dressing room** (no transmog/appearance assembly; `ItemModifiedAppearance` is used only as a
  display-model lookup key, never as a wardrobe).
- **Terrain** (no WMO/terrain mesh serving; WMO→GLTF is at most a side pane/blockout, and WMO→OBJ
  is rejected).
- Also out: player/race models and hair/face; BLP/texture extraction and atlas; bulk export or an
  asset pack; any zip/download/bulk endpoint; WMO collision/portal serving (the JSON sidecar holds
  spatial data; glTF is lossy; no current page needs it); fixing the WMO→OBJ writer; animation
  authoring; license/vendor decisions beyond recording MIT notices.

---

## 10. Open decisions (owner must rule)

1. **First-set size:** 1,000 item + 500 creature FDIDs (recommended) vs a larger first batch. The
   estimate assumes the recommended split; a 5,948-mesh single pass would add export/verify time and
   store budget, not necessarily person-days.
   RULED 2026-12-23 (owner): the recommended option above — 1,000 item + 500 creature FDIDs, deterministic
   rules per §4.
2. **three.js delivery:** vendored same-origin (recommended; hermetic QA/offline) vs pinned CDN.
   Vendoring adds a `THIRD_PARTY-NOTICES.md` entry and a static vendor path.
   RULED 2026-12-23 (owner): the recommended option above — vendored same-origin, no CDN; MIT notice added
   to `THIRD_PARTY-NOTICES.md` by the implementation card.
3. **`no-model-in-client` timing:** whether the UI may show the task's exact string before the
   install-wide check. Recommendation: no — use `no-model-in-export` / “install-wide check pending”
   until a `CLIENT-DISCOVERY-2.md` row exists.
   RULED 2026-12-23 (owner): the recommended option above — `no-model-in-export` / "install-wide check
   pending" until a `CLIENT-DISCOVERY-2.md` ledger row exists; never `no-model-in-client` before the
   install-wide check.
4. **Build re-pin:** re-measure the FDID set on 1.60.1.71619 before Slice 1 exports, or start on
   71542 and treat 71619 as a separate re-pin card. The brief is 71542-pinned either way.
   RULED 2026-12-23 (owner): stay 71542-pinned; 1.60.1.71619 is the separate re-pin card (`t_dc67811b`)
   — do not re-measure or block the 3D slices on it.
5. **WMO role:** allow WMO→GLTF as a side pane/blockout (recommended, texture-simplified and
   doodad-free, clearly labelled) or exclude WMO from the viewer entirely until material mapping
   lands.
   RULED 2026-12-23 (owner): the recommended option above — WMO→GLTF allowed as a labelled side
   pane/blockout (texture-simplified, doodad-free, clearly labelled).
6. **390 footer edge:** fix the pre-existing `body-text-viewport-edge` in Slice 3 or carry it with a
   recorded reason (the detector is 0 on the two target routes today).
   RULED 2026-12-23 (owner): fix the pre-existing `body-text-viewport-edge` in Slice 3; do not carry it.

---

## 11. Smallest first slice (one card's worth)

One page pair, two real models, two negative controls, one manifest, one sidecar route:

1. Export item 19019 → FDID **148234** (M2→GLB, animations false) and creature 2671 → FDID
   **126061** (M2→GLB, animations false); validate both; write manifest rows
   (`exported`, sha256, bytes, triangles/materials/textures, pin, tools).
2. Add `--models-dir`; serve `/model-files/148234.glb` and `/model-files/126061.glb` with immutable
   cache/ETag; 404 for non-manifest names; confirm `/api/v1/assets/*` still 404s.
3. Inline the viewer on `/items/19019` and `/npcs/2671`: lazy canvas, keyboard rotate/zoom, reduced
   motion static frame, text table, no download affordance.
4. `/items/733` and `/npcs/1` render the honest states: 733 = “No model in this client build”
   (0 display rows); NPC 1 = “Not in this client build” (0 `Creature` rows), both with counts and a
   coverage link.
5. `/models/coverage` shows the baseline table and the measure-first command output.
6. Verify: both models load; validator 0 errors; detector 0 findings at 1440/390 on all four
   routes; keyboard pass; no-JS text fallback; no asset bytes in git.

That proves pipeline → manifest → serve → viewer → honest empty state → coverage before any batch
scale-up. If this slice passes, Slice 1 expands to the full bounded set; if it fails, the failure
is in the pipeline or the manifest, not in the viewer's UI.

---

## 12. Evidence appendix (reproduction)

**Provenance / drift record:** `/home/ian/notthott-data/build-pin-2026-12-23.json` (live 71619 vs
pinned 71542; status `DRIFT`; export sha256 `102cabc0…`).

**Measure-first queries (sqlite3, read-only, 71542 base):**

```sql
-- table census
select 'Item', count(*) from Item
union all select 'ItemModifiedAppearance', count(*) from ItemModifiedAppearance
union all select 'ItemAppearance', count(*) from ItemAppearance
union all select 'ItemDisplayInfo', count(*) from ItemDisplayInfo
union all select 'ModelFileData', count(*) from ModelFileData
union all select 'CreatureModelData', count(*) from CreatureModelData
union all select 'Creature', count(*) from Creature
union all select 'CreatureDisplayInfo', count(*) from CreatureDisplayInfo;

-- items reaching a display info (appearance chain)
select count(distinct ima.ItemID) from ItemModifiedAppearance ima
join ItemAppearance ia on ia.ID = ima.ItemAppearanceID
join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID;

-- full chain, distinct items and FDIDs (exclude the zero sentinel)
select count(distinct ima.ItemID) items, count(distinct m.FileDataID) fdids
from ItemModifiedAppearance ima
join ItemAppearance ia on ia.ID = ima.ItemAppearanceID
join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID
join ModelFileData m on m.ModelResourcesID in (d.ModelResourcesID_0, d.ModelResourcesID_1)
where m.ModelResourcesID <> 0;

-- LOD0 rows in the full chain
select count(*) from ItemModifiedAppearance ima
join ItemAppearance ia on ia.ID = ima.ItemAppearanceID
join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID
join ModelFileData m on m.ModelResourcesID in (d.ModelResourcesID_0, d.ModelResourcesID_1)
where m.ModelResourcesID <> 0 and m.LodCount = 0;

-- cardinality per ModelResourcesID (nonzero)
select c, count(*) from (
  select ModelResourcesID, count(distinct FileDataID) c
  from ModelFileData where ModelResourcesID <> 0 group by ModelResourcesID)
group by c order by c;

-- fixture: item 19019 base row
select m.FileDataID, m.LodCount, m.Flags, d.ID did, d.ModelResourcesID_0
from ItemModifiedAppearance ima
join ItemAppearance ia on ia.ID = ima.ItemAppearanceID
join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID
join ModelFileData m on m.ModelResourcesID = d.ModelResourcesID_0
where ima.ItemID = 19019 and m.LodCount = 0 and m.ModelResourcesID <> 0;

-- fixture: creature 2671
select cmd.FileDataID, m.LodCount, m.Flags
from Creature c
join CreatureDisplayInfo d on d.ID = c.DisplayID_0
join CreatureModelData cmd on cmd.ID = d.ModelID
left join ModelFileData m on m.FileDataID = cmd.FileDataID
where c.ID = 2671;

-- negative controls
select (select count(*) from ItemDisplayInfo where ID = 733) as item733_display_rows,
       (select count(*) from Creature where ID = 1) as npc1_rows;
```

**Site/asset checks:**

```bash
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8123/models/202316          # 404
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8123/model-files/202316.glb # 404
grep -cEi 'viewer|model-viewer|gltf' <(curl -s http://127.0.0.1:8123/items/733)       # 0
grep -cEi 'viewer|model-viewer|gltf' <(curl -s http://127.0.0.1:8123/npcs/1)          # 0
sha256sum /home/ian/notthott-data/wowf-1.60.1.71542.sqlite                            # 102cabc0…
```

**Impeccable baseline (2026-12-23):** `/items/733` and `/npcs/1` → 0 findings at
`1440x900` and `390x844` (JSON `[]`), command:

```bash
TMPDIR=/tmp ~/.hermes/skills/creative/impeccable/scripts/impeccable detect \
  http://127.0.0.1:8123/items/733 --json --viewport 1440x900
```

**Spike reproduction:** `docs/evidence/WOW-3D-SPIKE.md` §11; the two store assets and their manifest are the
fixtures. Do not reuse 202316/113750 as item/creature content.

---

## 13. Verdict + evidence (this card)

**Verdict:** cut the four slices as scoped; do not cut a single 7–12-day viewer card. The spike
proved M2→GLB and WMO→GLTF; the data supports 8,891 items / 4,877 FDIDs and 190/190 client
creatures; the live site has no viewer and the two owner-named pages are honest negative controls.
The first slice is two real exports (148234, 126061) plus two negative controls (733, NPC 1), and
the measure-first numbers above are the coverage baseline, not a guess.

**Evidence:**

- Live: `/items/733` and `/npcs/1` 200 with 0 viewer/gltf occurrences; `/models/202316` and
  `/model-files/*` 404; store has only the 2 spike assets; README's route claim is not built.
- Spike: M2→GLB 109,852 B validator-clean 9.6 s; WMO→GLTF 12,669 indices / 4,223 triangles,
  LOD1-only, no doodads; WMO→OBJ defective 1/3 + 0 `usemtl`; tools pinned.
- Data: provenance sha256 `102cabc0…`; table counts; 7,144/4,839 (appearance), 2,279/1,958
  (direct), union 8,891/4,877; 8,306 no-display rows; 190/190 creatures; 1,071 real creature
  FDIDs; per-MR cardinality 70,987/1,234/1,521; 0-sentinel trap demonstrated; fixtures 148234 and
  126061; negative controls 0/0.
- Drift: live 71619 vs pinned 71542; record file; every number labeled 71542 base.
- QA: impeccable 0 findings on both routes at both widths; no asset bytes in git (to be enforced
  by CI); no cards created.

**Residual risks:** export-only verdicts are not client-capability proofs (PLAN §19); the 71619
re-pin may move the FDID set; WMO texture fidelity is blockout-only; the first-set size is a
recommendation, not an owner ruling. None blocks the first slice; all are recorded in §10.
