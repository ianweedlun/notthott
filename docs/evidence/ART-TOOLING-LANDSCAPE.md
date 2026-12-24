# ART / 3D tooling landscape — WoW: Forever 1.60.1.71542

**Date accessed:** 2026-12-22 (local, EST). Build: `wowf` **1.60.1.71542**, enUS, install `_forever_`.
**Scope:** reading ART/3D (BLP, M2, WMO) from this install; per-tool verdicts for opening our build, headless/scripted use, and license constraints. Research only — no implementation, no vendoring, no asset copies.
**Method:** GitHub REST API (license, pushed_at, stars, releases), READMEs/release notes/changelogs opened 2026-12-22, plus local checks of `cascette-rs`, the repo's Forge run, and installed binaries. Every claim carries a URL or a local file/path. Prior context: `docs/evidence/TOOLS-LANDSCAPE.md`, `docs/evidence/ART-PIPELINE-SWEEP.md`, `docs/evidence/MAP-ART-DISCOVERY.md`.
**License rule applied:** read licenses per file, not per repo; a tool's code license does not govern its data outputs; never fork AGPL/GPL code into our AGPL toolkit — using output/schema as a reference oracle is fine.

---

## 0. Bottom line

1. **`wow.export` is the only mainstream tool in this survey with explicit `wowf` support and batch M2/WMO → GLTF/GLB export.** 0.2.20 (2026-11-02) added Forever; 0.2.21 (2026-11-06) fixed CDN fallback for local builds for `wowf` and `wow_anniversary`. It is an Electron GUI with no documented CLI: **GUI, not pipeline**. [0.2.21 notes](https://github.com/Kruithne/wow.export/releases/tag/0.2.21) · [0.2.20 changelog](https://github.com/Kruithne/wow.export/blob/main/CHANGELOG.md) · [repo](https://github.com/Kruithne/wow.export)
2. **`hated-wow-mcp` is the current headless/scripted path that explicitly targets `wowf` / `_forever_` / Interface 16001.** It exports M2 → glTF with animations and WMO → OBJ+MTL with PNG textures, one model per MCP call; MIT; vendored `wow.export` 0.2.19, which predates the 0.2.20 `wowf` fix — verify on 71542. [README](https://github.com/RdyGaming/hated-wow-mcp) · [THIRD_PARTY](https://github.com/RdyGaming/hated-wow-mcp/blob/main/THIRD_PARTY.md)
3. **`parp-tools` v0.7.1 is the best current inspect/CLI oracle for Forever 1.60.1.69876**: `MD21` M2, `GFID`/`MODI` WMO, DB2 via WoWDBDefs, `wowviewer-inspect` and headless capture; no GLTF export; **no LICENSE file** — reference/oracle only, cannot vendor. [README](https://github.com/akspa0/parp-tools)
4. **`wow.tools.local` (WTL) is the local wow.tools variant**: MIT, .NET, 0.10.0 (2026-11-29), supports Forever hotfixes, model rendering via WebWowViewerCpp, M2/WMO file links, DB2 extraction/diffs; 4–5 GB RAM; GUI web app with CLI args; no batch model export. [README](https://github.com/Marlamin/wow.tools.local) · [0.10.0 release](https://github.com/Marlamin/wow.tools.local/releases/tag/0.10.0)
5. **Blender-side tools are editing/interchange, not batch GLTF exporters.** Elune M2 (Blender 5.0; M2 256–274 including chunked MD21; M2 only; no public source/license found) and WBS (Blender 3.4; 3.3.5/7.3; GPL-3.0-or-later; last commit Feb 2023; M2 export unstable) are the two current/relevant options. WMVx and the original WoW Model Viewer are FBX/OBJ viewers. [Elune docs](https://elune-m2.github.io/documentation.html) · [WBS README](https://gitlab.com/skarnproject/blender-wow-studio/-/blob/master/README.md) · [WBS LICENSE](https://gitlab.com/skarnproject/blender-wow-studio/-/blob/master/LICENSE) · [WMVx](https://github.com/Frostshake/WMVx) · [original WMV](https://github.com/wowmodelviewer/wowmodelviewer)
6. **Libraries can parse M2/WMO but none ships a GLTF exporter.** `warcraft-rs`/`wow-m2` (Apache-2.0 OR MIT, Rust; suite 1.12.1–5.4.8, `wow-m2` crate claims 1.12.1–11.x with 25 chunks) and `pywowlib` (MIT, Python; M2/WMO through 9.0.0; CASC read-only from 8.3.5) are the embeddable options. [warcraft-rs README](https://raw.githubusercontent.com/wowemulation-dev/warcraft-rs/main/README.md) · [wow-m2](https://docs.rs/crate/wow-m2/0.7.0/source/README.md) · [pywowlib](https://raw.githubusercontent.com/wowdev/pywowlib/master/README.md)
7. **`cascette-rs`/`cascette-py` (Apache-2.0 OR MIT) are CASC/CDN only; they contain no M2/WMO decoder.** Use them for extraction/indexing, not 3D. `nicextract` is our BLP-only extractor. [cascette-rs README](https://github.com/wowemulation-dev/cascette-rs) · [cascette-py](https://github.com/wowemulation-dev/cascette-py) · local `cascette-rs` grep
8. **No surveyed tool batch-exports WMO → GLTF with doodads.** wow.export's changelog says WMO→glTF "does not support doodads"; its viewer does include doodads. Verify current behavior. For WMO doodads, expect viewer/OBJ or Blender. [0.1.57 changelog](https://github.com/Kruithne/wow.export/blob/main/CHANGELOG.md)

---

## 1. Build reality and format map

- **What 1.60.1.71542 is:** a retail-code client (Blizzard product type `camelot`, Interface 16001) with a 1.12-era ruleset, installed as `_forever_`. This is why tools that read "Retail" and tools that read "Classic" are not the same question; Forever is its own product/index. [hated-wow-mcp README](https://github.com/RdyGaming/hated-wow-mcp) · [parp-tools support matrix](https://github.com/akspa0/parp-tools)
- **M2 containers:** `MD20` is the unchunked pre-Legion container. From Legion 7.0.1.20740, files may be chunked with an `MD21` wrapper; the `MD21` payload is a pre-Legion `MD20` file, and offsets inside it are relative to the chunk, not the file. Chunked files reference skins/textures/animations by FileDataID (`SFID`, `TXID`, `AFID`, `PFID`, `SKID`, `BFID`). [wowdev.wiki/M2](https://wowdev.wiki/M2) · [wow-m2 chunks](https://docs.rs/wow-m2/latest/wow_m2/chunks/infrastructure)
- **M2 version numbers:** empirically 256 Classic, 260 TBC, 264 WotLK, 272 Cata/MoP, 272–274 Legion+; chunked `MD21` is the Legion+ form. [wow-m2 CHANGELOG](https://github.com/wowemulation-dev/warcraft-rs/blob/main/CHANGELOG.md) · [Elune version table](https://elune-m2.github.io/documentation.html)
- **WMO:** root file plus group files (`*_000.wmo`, etc.); modern Forever data uses `GFID`/`MODI` per parp-tools. WMO root conversion is supported in some tools, group conversion is often pending. [parp-tools](https://github.com/akspa0/parp-tools) · [warcraft-rs conversion results](https://warcraft-rs.readthedocs.io/en/latest/convert-testing-results.html)
- **Our install:** `Data/{config,data,ecache,indices,wowf}` is a CASC storage. We have **not** enumerated the `.m2`/`.wmo` set or counted `MD20` vs `MD21` in 71542. That is the first proof step, not an assumption.
- **Evidence cluster is not 71542.** Public work uses 1.60.1.69876 (maf2414 GLTF gallery), 1.60.1.69977 (WMVx FBX notes), and 1.60.1.70532/70338 (wago.tools build-diff note). Product support claims may cover the build, but a build-pin check on 71542 is still required. [maf2414](https://maf2414.github.io/wow-forever-talents/models-findings.md) · [WMVx/gist](https://gist.github.com/psykzz/1daf01c36528a3b2a0430ffb0d7f1d17) · [TOOLS-LANDSCAPE map-art note](docs/evidence/MAP-ART-DISCOVERY.md)
- **Local truth:** no `wow.export`, `wbs`, `blender`, or `cascette` binary on PATH; `cascette-rs` is present at `/home/ian/notthott-external/cascette-rs` with CASC/install plumbing but **no M2/WMO decoder** (grep); Forge 0.2.0 has no model/mesh stage (`forge --help` has no model command); `nicextract` is our BLP-only extractor. [docs/evidence/ART-PIPELINE-SWEEP.md](docs/evidence/ART-PIPELINE-SWEEP.md) §3–§4

---

## 2. Tool records

### 2.1 CASC / file-access tools (no 3D decoding)

| Tool | Reads | Build / install | License (per file) | Maintenance | Headless / scripted | Verdict for 71542 |
|---|---|---|---|---|---|---|
| **cascette-rs** | NGDP/TACT/CDN + local CASC (IDX/KMT/archives), BLTE; key mgmt, install/verify/repair, Ribbit. **No DB2, no M2/WMO decoder.** | Local CASC and CDN; Rust 1.98+; CLI/library; Apache-2.0 OR MIT. v0.3.0 (2026-12-19). | Apache-2.0 + MIT (repo); per-file check. | Active; ★24; pushed 2026-12-19. | Yes — CLI/library, headless. | **Use for CASC listing/extraction**, not 3D. [README](https://github.com/wowemulation-dev/cascette-rs) |
| **cascette-py** | Same NGDP/CASC domain in Python. | Python; Apache-2.0. ★9; pushed 2026-12-19. | Apache-2.0. | Younger; check parity. | Yes — Python. | Prototype only; cascette-rs is the stronger reader. [repo](https://github.com/wowemulation-dev/cascette-py) |
| **CASCExplorer** | CASC browsing/extraction via CascLib; no model decode. | Windows GUI, C#/CascLib; prebuilt binaries; VS 2017+ to build. Last release 1.0.240 pre-release (2025-11-10). | **No LICENSE file** (GitHub API: none) → no license granted; do not vendor. | 448 ★; pushed 2025-11-10; stale-ish. | GUI; no documented CLI. | **Reference only** for CASC browsing; not 3D, no license. [repo](https://github.com/WoW-Tools/CASCExplorer) · [releases](https://github.com/WoW-Tools/CASCExplorer/releases) |
| **casc-modern** | CASC browser/extractor (CascLib/Tauri), D2R-focused; `casc` CLI with `info/list/extract/extract-all/cat`. | Tauri/Rust; Windows-style desktop; CLI available. | CascLib MIT; app license not checked. | Current (2025/26). | Yes — `casc` CLI. | **Headless CASC extraction only**; not 3D. [README](https://raw.githubusercontent.com/TrayHard/casc-modern/main/README.md) |
| **CascView** | CASC browse/extract, BLP view; reference implementation. | Windows freeware; no source/license found. | Freeware; no license/source. | Reference only. | GUI/CLI launcher, no scripted API. | **Reference only**; not 3D. [zezula.net](http://zezula.net/en/casc/main.html) |
| **wow.tools.local (WTL)** | Local CASC via TACTSharp, DB2 via DBCD, M2/WMO via WoWFormatLib, BLP via BLPSharp, model render via WebWowViewerCpp; file links (M2 textures, WMO doodads), file history, build diffs, hotfixes/DBCache, WDB caches. | .NET self-contained exe; GUI web app at `localhost:5000`; 4–5 GB RAM; CLI args (`-wowFolder`, `-wowProduct`, etc.). 0.10.0 (2026-11-29); 69 releases. | MIT. | Active; ★224; pushed 2026-12-22/23; 0.10.0 2026-11-29. | Semi: CLI args for folder/product, but web UI; no batch model export. | **Use for local data/build/hotfix truth and model preview**, not batch 3D. [README](https://raw.githubusercontent.com/Marlamin/wow.tools.local/main/README.md) · [release](https://github.com/Marlamin/wow.tools.local/releases/tag/0.10.0) |
| **wow.tools** | Former build/DB2 site; retired May 2025. | Dead site. | Site terms, no license. | Retired. | No. | **Do not plan around it.** [TOOLS-LANDSCAPE](docs/evidence/TOOLS-LANDSCAPE.md) |
| **wago.tools** | Web build matrix + DB2 browser/CSV exports; shows `wowf` 1.60.1.71542. | Web only; no local variant found. | Site terms; no bulk dataset license. | Live. | Web UI/CSV exports, one table at a time. | **Reference/oracle for builds/CSV**, not 3D; no bulk reuse. [TOOLS-LANDSCAPE](docs/evidence/TOOLS-LANDSCAPE.md) |
| **nicextract** (ours) | CASC BLP2 → PNG by FileDataID (icons/maps sidecars). **BLP-only.** | Our extractor; CLI/library; not in repo. | Ours; internal. | Current for icons/maps. | Yes, but only BLP. | **No 3D**; extend only with a real M2/WMO reader. [Task context] |

### 2.2 3D readers / exporters

| Tool | Reads (M2/WMO) | Export | Build fit | Install | License (per file) | Maintenance | Headless / scripted | Verdict |
|---|---|---|---|---|---|---|---|---|
| **wow.export** | CASC local/CDN, MPQ legacy, BLP, M2, WMO (doodads in viewer), ADT/WDT, DB2, fonts/sound/video. | OBJ, GLTF/GLB, BLP/PNG, maps, DB2 CSV; M2 with armature/animations; WMO glTF (changelog: no doodads). | 0.2.20 added Forever; 0.2.21 fixed `wowf`/`wow_anniversary` CDN fallback; supports Retail/Classic. Evidence on 1.60.1.69876 (maf2414) and 0.2.19 (addons). 71542 not explicitly tested here. | Windows/macOS/Linux Electron; download from kruithne.net; GUI; 56 releases. | MIT (repo; `M2Exporter.js` header MIT). | Active; ★619; pushed 2026-11-06; 0.2.21 2026-11-06. | **No documented CLI**; GUI only. Headless only via third-party port (hated-wow-mcp, 0.2.19 code). | **Use** for batch GLTF/GLB and model viewing; **manual/GUI**, not pipeline. [repo](https://github.com/Kruithne/wow.export) · [0.2.21](https://github.com/Kruithne/wow.export/releases/tag/0.2.21) |
| **hated-wow-mcp** | Local CASC for Retail/Classic/Classic Era/Forever; `wowf`/`_forever_`, Interface 16001; M2/WMO/BLP/DB2/listfile/TACTKeys. | M2 → glTF with animations; WMO → OBJ+MTL; terrain OBJ; PNG textures; creature export with skin/gear (limits: some armor meshes, hair/face, player characters). | Explicit Forever/`wowf`/16001; not build-pinned to 71542 in docs; vendored wow.export 0.2.19 (pre-0.2.20 `wowf` fix) — verify. | Node 20+, `npx`; stdio MCP server; headless; first run ~250 MB; local install detection. | MIT; includes wow.export 0.2.19 MIT code with license file. | Created 2026-08-11; ★36; 2 releases; pushed 2026-12-21; young/single-maintainer risk. | **Yes** — MCP/CLI (`npx hated-wow-mcp --list`, `sync all`); one model per call; scriptable loop. | **Use** for headless/scripted M2→glTF and WMO→OBJ on our build; **not** batch WMO→GLTF; verify 71542. [README](https://github.com/RdyGaming/hated-wow-mcp) · [THIRD_PARTY](https://github.com/RdyGaming/hated-wow-mcp/blob/main/THIRD_PARTY.md) |
| **parp-tools** | MPQ/disk CASC; M2/MDX, BLP, WMO, ADT, WDT, LIT, PM4. Forever 1.60.1.69876 (`wow_classic_beta`, 12.0-based) stable v0.6.0; `MD21` M2, `GFID`/`MODI` WMO, DB2 via WoWDBDefs, DAT v26. | Inspect/dump JSON; PM4/terrain export JSON/OBJ/Zarr; **no M2/WMO→GLTF**. | 1.60.1.69876 (not 71542); later formats out of scope; WMO admission fail-safe, portal occlusion quarantined. | .NET 10 SDK + PowerShell 7, or Python 3.12+; desktop viewer or CLI; 29 releases; v0.7.1. | **No LICENSE file** (GitHub API: none) → no license granted; do not vendor. | 7 ★; created 2025-03-12; pushed 2026-12-18; young/active spec-driven. | **Yes** — `wowviewer-inspect` (inspect/dump), `wowviewer-converter`, `wowviewer-harvest`, `capture` headless/golden frames; not a batch GLTF exporter. | **Use as inspect/oracle** for 71542 parse truth; not delivery; no license. [repo](https://github.com/akspa0/parp-tools) |
| **Elune M2** | M2 256–257, 260–263, 264, 265–272, 272–274 chunked MD21; skin/skel/anim/phys. **No WMO; no CASC** (needs extracted files). | M2 import/export; physics/skel/anim; no GLTF/GLB, no OBJ/FBX direct (Blender can export). | Classic → current retail; M2 only. 1.60 version range plausible (272–274) but no build-pin claim. | Blender 5.0+; Blender extension; GUI; zip install. | **No public LICENSE/source found** (docs site only) → no license granted; do not vendor. | Docs current; no GitHub repo found; unknown bus factor. | GUI; possible undocumented `bpy` scripting, not a CLI batch tool. | **Reference only** for modern M2 parsing/interchange; no WMO/GLTF; no license. [docs](https://elune-m2.github.io/documentation.html) |
| **WBS (WoW Blender Studio)** | M2/WMO/ADT in Blender; 3.3.5 and 7.3 (7.3 not stable); M2 export unstable for animated/static. | Blender import/export; no direct GLTF/GLB (Blender can export). | WotLK-era; **not 1.60.1**; 7.3 is Legion-era but not current Forever; no CASC. | Blender 3.4; `build.py` or precompiled; GUI. | GPL-3.0-or-later (root LICENSE). | Last commit 2023-02-10; stale; 5 branches/5 tags. | GUI; undocumented background scripting; not a CLI batch tool. | **Do not use** for 1.60.1.71542; historical/WotLK reference only; GPL constraints if code adapted. [README](https://gitlab.com/skarnproject/blender-wow-studio/-/blob/master/README.md) · [LICENSE](https://gitlab.com/skarnproject/blender-wow-studio/-/blob/master/LICENSE) |
| **WMVx** | M2/WMO viewer for Vanilla–TWW 11.x, classic/retail; client detection; 3D export FBX; image export basic. | FBX (3D), image (basic); no GLTF/GLB. | TWW 11.x + classic/retail; 1.60.1.69977 used via WMVx v0.5.2 (gist); 71542 not documented. Forever likely retail profile; verify. | CMake/vcpkg, C++/OpenGL, 64-bit; GUI; 17 releases. | GPL-3.0 (`LICENSE.md`). | 161 ★; pushed 2026-07-19; active-ish but stale vs 12.x. | GUI; no documented CLI; FBX manual. | **Use** for FBX/viewing of classic-era/Forever-beta if needed; not GLTF; GPL; verify 71542. [repo](https://github.com/Frostshake/WMVx) · [gist](https://gist.github.com/psykzz/1daf01c36528a3b2a0430ffb0d7f1d17) |
| **Original WoW Model Viewer** | M2 (MD21/MD20), WMO/buildings/textures; Unity renderer; M2 FileDataID/Creature Display ID/Model ID. | OBJ export; FBX export optional (not in 1.0 installer; needs FBX SDK; `-fbxcomponent` headless flag); no GLTF/GLB. | Retail/Classic; 1.0; MD21/MD20; 71542 not documented. | Windows installer/Unity; GUI; GPL-3.0. | GPL-3.0. | 88 ★; pushed 2026-10-28; active-ish; v1.0. | Partial: `-fbxcomponent` headless flag; otherwise GUI. | **FBX/OBJ viewer**; not GLTF; GPL; use only if FBX needed. [releases](https://github.com/wowmodelviewer/wowmodelviewer/releases) · [changelog](https://github.com/wowmodelviewer/wowmodelviewer/blob/develop/CHANGELOG.md) |
| **warcraft-rs** | MPQ, DBC, BLP, M2, WMO, ADT/WDT/WDL; suite 1.12.1–5.4.8; M2 25/25 chunks; WMO root convert, group conversion pending. | `m2 info/convert`, `wmo convert` (root only), `mpq/blp` operations; **no GLTF/GLB**. | 1.12.1–5.4.8 (MoP); 1.60 outside suite support; `wow-m2` crate claims 1.12.1–11.x; inconsistency. No CASC, so needs extracted files. | Rust/cargo; prebuilt Linux/macOS/Windows; CLI; v0.8.0 (2026-11-30). | Apache-2.0 OR MIT (dual). | 75 ★; pushed 2026-12-22; active. | **Yes** — CLI; batch via shell loop; no GLTF. | **Use as library/CLI for M2/WMO parse/convert on extracted files**; not turnkey for 1.60; not GLTF. [README](https://raw.githubusercontent.com/wowemulation-dev/warcraft-rs/main/README.md) · [conversion results](https://warcraft-rs.readthedocs.io/en/latest/convert-testing-results.html) |
| **wow-m2** (crate) | M2 1.12.1–11.x; MD20/MD21; 25 chunks; skin/anim/skel/phys; conversion/validation/coordinate transforms. | Library only; no CLI/export; no GLTF. | 1.12.1–11.x; 1.60 likely within; no CASC. | Rust/cargo; library; 0.7.0. | MIT OR Apache-2.0. | Part of warcraft-rs workspace; active. | Embed in custom pipeline; no CLI. | **Best parser library** for modern M2 if building our own exporter; not turnkey; Apache/MIT allows vendoring with attribution. [docs.rs](https://docs.rs/crate/wow-m2/0.7.0/source/README.md) |
| **pywowlib** | M2/Skin/Anim/Skel/Phys/Bone, WMO, ADT/WDT/WDL, MPQ, CASC (read-only via pyCASCLib from 8.3.5), BLP, DBC/DB2 (read/write planned). | Read/write M2/WMO; **no GLTF/GLB**. | M2 3.3.5a–9.0.0; WMO through 9.0.0; CASC from 7.3.5/8.3.5/9.0; 1.60 not claimed; Shadowlands caveats. | Python 3.5+; MIT; library/scripts. | MIT. | 50 ★; pushed 2026-07-05; support chart stale. | **Yes** — Python library/scripts; no batch GLTF. | **Use for classic-era/9.x M2/WMO read/write**; not for 1.60 without verification; MIT; no GLTF. [README](https://raw.githubusercontent.com/wowdev/pywowlib/master/README.md) |
| **WoWbject Importer** | Requires wow.export outputs (OBJ + raw M2/WMO + metadata); imports M2 into Blender with shaders/UV animation; WMO support added. | Blender import; no raw CASC/M2 parsing; no GLTF/GLB direct. | Works with wow.export outputs; not 1.60-specific. | Blender addon; requires wow.export configured (shared textures off, UV2 on, metadata on); GUI. | GPL-3.0. | 34 ★; created 2021; 3 releases; older. | GUI; no CLI. | **Optional Blender material/UV helper** if using wow.export; not a reader; GPL. [repo](https://github.com/ThatAsherGuy/WoWbjectImporter) |
| **Blender-WMO import/export scripts** | WMO in Blender 2.79; archived; deprecated in favor of WBS. | WMO import/export; no GLTF/GLB direct. | 2.79 only; obsolete; no 1.60. | Blender 2.79; GUI. | GPL-3.0. | Archived; deprecated. | GUI; no CLI. | **Ignore**; superseded by WBS. [repo](https://github.com/WowDevTools/Blender-WMO-import-export-scripts) |

### 2.3 Name/era checks: "WoW-Editor" and "Marla"

- **"WoW-Editor" (EmuZONE/WOW-Editor-Unity / WoWEdit Unity):** a Unity recreation of Blizzard's environment editor, currently supporting **8.2 / 1.13.2**; it is an editor, not a batch exporter, and has no 1.60.1 claim. [repo](https://github.com/EmuZONE/WOW-Editor-Unity) — do not confuse it with WBS.
- **"Marla importer":** no standalone GitHub/GitLab project named *Marla* for WoW M2/WMO was found in 2026-12-22 searches. The name matches **Marlamin** (Martin Benjamins), co-author of `wow.export`; his Blender addon imports M2/WMO **produced by wow.export**, not raw CASC/M2. [WoWbject](https://github.com/ThatAsherGuy/WoWbjectImporter) · [wow.export](https://github.com/Kruithne/wow.export). If the requester meant a separate "Marla" importer, that remains an open question; do not record it as a tool until identified.

### 2.4 Arbitrary-CASC vs extracted-files (the practical split)

- **Reads local/arbitrary CASC directly:** cascette-rs/py (local CASC + CDN), wow.tools.local (local CASC via TACTSharp), parp-tools (local CASC + CDN fill), wow.export (local CASC or CDN; MPQ legacy). These can enumerate by FileDataID/name without a prior extraction step, but only cascette-rs/py and WTL/parp are CASC-centric tools; wow.export is a full app.
- **Needs extracted files on disk:** warcraft-rs, wow-m2 (library), pywowlib (CASC read-only only via pyCASCLib for 7.3.5+/8.3.5/9.0), Elune M2, WBS, WMVx/original WMV (client install), WoWbject (wow.export outputs), and hated-wow-mcp's exporter path (it reads local CASC for discovery, but the model export is a separate headless path).
- **Implication:** for a 71542 batch, a CASC-centric reader (cascette-rs/WTL/parp/wow.export) avoids an extraction step; a library-based pipeline (wow-m2/warcraft-rs/pywowlib) needs a CASC extraction/indexing step first. That is the main architectural fork.

---

## 3. 3D capability matrix (quick answer)

Legend: ✅ = documented/read; ◐ = partial/caveat; ❓ = unverified; — = not supported.

| Tool | MD20 | MD21 chunked | WMO root | WMO doodads/groups | Batch GLTF/GLB | OBJ/FBX | Headless/CLI | Build evidence | Verdict |
|---|---|---|---|---|---|---|---|---|---|
| wow.export | ✅ | ✅ | ✅ | Viewer ✅ / GLTF ◐ (changelog: no doodads) | ✅ M2/WMO OBJ/GLTF/GLB | OBJ ✅ / FBX — | ❌ GUI only (headless via hated-wow-mcp 0.2.19) | `wowf` 0.2.20/0.2.21; 69876 GLTF gallery | **Use for batch GLTF/GLB + viewing; GUI** |
| hated-wow-mcp | ✅ (via wow.export 0.2.19) | ✅ | ✅ | ❓ (WMO→OBJ; doodads not documented) | ❌ one per call (M2→glTF) | OBJ ✅ (WMO/terrain) / FBX — | ✅ MCP/CLI | `wowf`/16001 explicit; 71542 verify | **Use headless for M2→glTF, WMO→OBJ** |
| parp-tools | ✅ (1.12.1 core) | ✅ (Forever 69876) | ✅ (`GFID`/`MODI`) | ◐ (PM4/doodad analysis; not export) | ❌ | OBJ ✅ (PM4/terrain) / FBX — | ✅ CLI inspect/capture | 69876 stable v0.6.0 | **Inspect/oracle only; no license** |
| Elune M2 | ✅ (256–272) | ✅ (272–274) | — | — | ❌ (M2 export only) | M2 only; Blender can export | ❌ GUI (undocumented `bpy`) | Version table 256–274; no build pin | **Reference only; closed/no license** |
| WBS | ✅ (3.3.5/7.3) | ◐ (7.3 maybe) | ✅ | ◐ | ❌ (Blender export) | Via Blender | ❌ GUI | 3.3.5/7.3; 2023 | **No for 1.60; GPL; stale** |
| WMVx | ✅ (1.12–11.x) | ✅ (modern) | ✅ viewer | ◐ | ❌ | FBX ✅ / image basic | ❌ GUI | 69977 via v0.5.2 | **FBX/viewer; GPL; verify 71542** |
| Original WMV | ✅ (MD21/MD20) | ✅ | ✅ viewer | ◐ | ❌ | OBJ ✅ / FBX optional | ◐ partial `-fbxcomponent` | Retail/Classic; 1.0 | **FBX/OBJ viewer; GPL** |
| warcraft-rs | ✅ | ✅ (25 chunks) | ✅ root convert | ◐ group pending | ❌ | Convert only | ✅ CLI | 1.12.1–5.4.8 | **Library/CLI parse/convert; Apache/MIT** |
| wow-m2 | ✅ | ✅ (25 chunks) | — | — | ❌ | — | Embed only | 1.12.1–11.x | **Parser library; Apache/MIT** |
| pywowlib | ✅ (3.3.5a–9.0) | ◐ (code; 9.x limit) | ✅ through 9.0 | ◐ | ❌ | Read/write M2/WMO | ✅ Python | 3.3.5a–9.0.0 | **Classic/9.x library; MIT** |
| WBS/Blender addons | ✅ (3.3.5/7.3) | ◐ | ✅ | ◐ | ❌ (Blender export) | Via Blender | ❌ GUI | 3.3.5/7.3 | **No for 1.60; GPL/stale** |

**Key gaps:**
- **Batch GLTF/GLB:** only `wow.export` (GUI) is documented as a batch M2/WMO → GLTF/GLB exporter. `hated-wow-mcp` is one-model-at-a-time; `parp-tools` and libraries do not export GLTF.
- **WMO doodads in GLTF:** not demonstrated; wow.export's own changelog says WMO→glTF does not support doodads. Use OBJ/Blender if doodads matter.
- **M2→GLB:** `wow.export` is the only batch GLB path in this survey; `hated-wow-mcp` produces glTF (not necessarily GLB).

---

## 4. Known working / known failing on Forever-classic builds

**Known working (with build evidence):**
- **`wow.export` 0.2.20/0.2.21:** explicit Forever/`wowf` support; 0.2.21 fixed CDN fallback for local `wowf`/`wow_anniversary`. [release notes](https://github.com/Kruithne/wow.export/releases/tag/0.2.21)
- **maf2414 model gallery:** build 1.60.1.69876, 231 textured GLB previews validated with glTF Validator 2.0.0-dev.3.10; its own pipeline (DBCD from CASC, inventory/dependencies scripts) uses wow.export 0.2.19 as the M2/SKIN structure reference. [models-findings](https://maf2414.github.io/wow-forever-talents/models-findings.md)
- **parp-tools v0.6.0/v0.7.1:** Forever 1.60.1.69876 stable (`MD21` M2, `GFID`/`MODI` WMO, DB2 via WoWDBDefs); `wowviewer-inspect` and headless capture. [README](https://github.com/akspa0/parp-tools)
- **WMVx v0.5.2:** used on 1.60.1.69977 to export individual FBX models; WMVx supports TWW 11.x/classic/retail. [gist](https://gist.github.com/psykzz/1daf01c36528a3b2a0430ffb0d7f1d17) · [repo](https://github.com/Frostshake/WMVx)
- **hated-wow-mcp:** explicit `wowf`/`_forever_`/Interface 16001; headless M2→glTF and WMO→OBJ; first-run sync. [README](https://github.com/RdyGaming/hated-wow-mcp)
- **Addon ecosystem:** MyMapHistory used wow.export 0.2.19 on Forever beta 1.60.1 for map textures (one file fetched by FileDataID from CDN); DandyMap uses wow.export + wow.tools.local for Forever 1.60.1. [CurseForge](https://curseforge.com/wow/addons/mymaphistory) · [warperia](https://warperia.com/addon-forever/dandymap)

**Known failing / not fit:**
- **WBS:** 3.3.5/7.3 only; M2 export unstable for animated/static; last commit 2023-02-10; not 1.60.1. [README](https://gitlab.com/skarnproject/blender-wow-studio/-/blob/master/README.md)
- **Blender-WMO import/export scripts:** Blender 2.79 only; archived; deprecated in favor of WBS. [repo](https://github.com/WowDevTools/Blender-WMO-import-export-scripts)
- **warcraft-rs suite:** documented 1.12.1–5.4.8; no CASC; 1.60 outside suite support (the separate `wow-m2` crate claims 11.x). [README](https://raw.githubusercontent.com/wowemulation-dev/warcraft-rs/main/README.md)
- **pywowlib:** support chart ends at 9.0.0; 1.60 not claimed; Shadowlands caveats. [README](https://raw.githubusercontent.com/wowdev/pywowlib/master/README.md)
- **cascette-rs/py:** CASC/CDN only; no M2/WMO decoder. [README](https://github.com/wowemulation-dev/cascette-rs)
- **CASCExplorer / casc-modern / CascView:** CASC browse/extract only; no 3D decode. [CASCExplorer](https://github.com/WoW-Tools/CASCExplorer) · [casc-modern](https://raw.githubusercontent.com/TrayHard/casc-modern/main/README.md) · [CascView](http://zezula.net/en/casc/main.html)
- **wow.tools:** retired May 2025. **wago.tools:** web DB2/CSV only, no 3D. [TOOLS-LANDSCAPE](docs/evidence/TOOLS-LANDSCAPE.md)
- **nicextract:** BLP-only. [Task context]

**Unknown / build-pin unverified:**
- 71542 specifically for every tool above; public evidence is 69876/69977/70532.
- WTL model viewer on 71542 (Forever hotfix support is documented; 3D viewer compatibility is not).
- Elune M2 on 1.60 (version range covers 272–274, but no build-pin claim; closed source).
- WMVx/original WMV on 71542 (69977 evidence).
- hated-wow-mcp's vendored wow.export 0.2.19 vs 0.2.20 `wowf` CDN fix.
- WMO doodads in GLTF export (changelog says no; current build not re-verified).

---

## 5. License map and constraints for notthott

| License | Tools in this survey | Use as separate tool | Vendor/adapt code? | Attribution / share-alike |
|---|---|---|---|---|
| MIT | wow.export, hated-wow-mcp, WTL, pywowlib | Yes | Yes, with copyright/permission notice | MIT notice; no share-alike |
| Apache-2.0 OR MIT | cascette-rs, cascette-py, warcraft-rs, wow-m2 | Yes | Yes, with NOTICE/attribution; Apache terms include patent grant | Apache-2.0 notice/NOTICE; no share-alike |
| GPL-3.0 | WMVx, original WoW Model Viewer, WoWbject, Blender-WMO scripts | Yes (run separately) | Only as part of an AGPL-3.0 combined work with full compliance; **task rule: do not fork into our toolkit** | GPL-3.0 copyleft; combined work must be GPL-3.0-compatible; AGPL-3.0 is compatible with GPL-3.0 |
| GPL-3.0-or-later | WBS | Yes (run separately) | Same as above; choose GPL-3.0 or later for combined work | Copyleft; AGPL-3.0 compatible |
| No license file | CascExplorer, parp-tools, WoWFormatLib (used by WTL) | Yes, externally | **No** — no license granted; treat as all rights reserved | None; ask author for permission |
| Closed / no public source | Elune M2 (docs site only) | Yes, if purchased/installed | **No** | None; commercial/closed terms unknown |
| AGPL-3.0 | notthott toolkit (our code) | — | — | Our license; GPL-3.0-compatible; GPL-2.0-only is not |

**Per-file cautions:**
- Repo-level licenses are a starting point, not proof for every file. Examples: `wow.export`'s `M2Exporter.js` carries an MIT header; WBS's root is GPL-3.0-or-later; WMVx's root is GPL-3.0. Vendoring requires a per-file scan (headers, `LICENSE`, `NOTICE`, third-party bundles).
- `hated-wow-mcp` explicitly vendors wow.export 0.2.19 under MIT and ships a license file; that is the cleanest provenance for the model code.
- Tool licenses do **not** cover Blizzard client data. M2/WMO/GLB outputs are derived from client assets; our art/takedown policy and owner rules govern them. `ART-AND-TAKEDOWN-POLICY.md` currently excludes models/textures from the operational cap and leaves 3D/derived binary formats as an open owner decision.
- Never fork AGPL/GPL code into our AGPL toolkit. Use tools as separate processes, consume outputs, and use schema/format docs as reference oracles. If we need the code, prefer MIT/Apache-2.0 components (wow.export, hated-wow-mcp, warcraft-rs/wow-m2, pywowlib, WTL) with attribution, after a per-file license scan.

---

## 6. Open decisions (owner must rule)

1. **Fund 3D at all?** Current operational policy excludes models/textures; `ART-AND-TAKEDOWN-POLICY.md` leaves derived M2→GLB/WMO geometry as an open owner decision. Without that, no 3D sidecar is justified.
2. **Headless pipeline vs manual GUI:** build around `hated-wow-mcp`/ported `wow.export` code, or use `wow.export` GUI manually for a one-off proof? The latter is cheaper; the former is repeatable.
3. **Which exporter to standardize on:** `wow.export` 0.2.21 (mature, MIT, GUI), `hated-wow-mcp` (MIT, headless, young, vendored 0.2.19), or a custom pipeline over `wow-m2`/`warcraft-rs` (Apache/MIT, library-level)?
4. **Use `parp-tools` as an oracle despite no license?** It is the best 1.60.1.69876 inspect/CLI reference; using it externally is fine, but it cannot be vendored or depended on for delivery.
5. **Use Elune M2 (closed/no license) as reference only?** It is the best modern M2 version table/interchange reference, but it cannot be vendored and has no WMO/GLTF.
6. **Batch GLTF vs GLB; textures; WMO doodads/group files:** decide output format and whether WMO doodads are in scope. Current evidence says no tool batch-exports WMO doodads to GLTF.
7. **Build-pin proof:** confirm 71542 before any card; re-run on the next build pin per `references/data-baselines.md`.
8. **License/vendoring:** per-file scan for any MIT/Apache code we might vendor; attribution/NOTICE text; no GPL/AGPL forks.

---

## 7. Smallest first slice (one card)

**"71542 M2/WMO open + export proof"** — one card, 1–2 days, proof not pipeline.

1. **Enumerate format mix:** use `cascette-rs` (or `parp-tools wowviewer-inspect`) to list `.m2`/`.wmo` in the local CASC and classify headers as `MD20` vs `MD21`; pick 2 M2 (one creature, one item) and 1 WMO root plus its group, ideally one with doodads.
2. **Export with wow.export 0.2.21 (GUI):** M2 → GLB/GLTF with textures/animations; WMO → GLTF/OBJ. Record doodad behavior.
3. **Export the same files with hated-wow-mcp headless:** `wow_model_export`; record success/failure, output formats, texture counts.
4. **Inspect with parp-tools:** `wowviewer-inspect m2/wmo` dumps; compare node/vertex/texture/animation counts and report mismatches.
5. **Validate:** Khronos glTF Validator on every GLTF/GLB; record pass/fail, file sizes, build/M2 version, tool versions, and exact errors.
6. **Decision gate:** if both `wow.export` and `hated-wow-mcp` open 71542 and produce validator-clean M2→GLB and WMO→OBJ/GLTF, the 3D card can be scoped around them; if not, record the blocker and defer. If MD21 count is ~0, legacy-only tools may suffice; if WMO doodads are missing, restrict scope or use Blender.

**Success criteria:** at least one M2→GLB and one WMO→OBJ/GLTF from 71542 with clean validator output and resolvable textures; exact build/M2 version and tool versions recorded; known limitations documented. **Out of scope:** implementation, asset pack, legal opinion, DB2 work, map compositing.

---

## 8. Sources (grouped)

**wow.export / headless ports**
- https://github.com/Kruithne/wow.export · https://github.com/Kruithne/wow.export/releases/tag/0.2.21 · https://github.com/Kruithne/wow.export/blob/main/CHANGELOG.md · https://github.com/Kruithne/wow.export/blob/main/src/js/3D/exporters/M2Exporter.js
- https://github.com/RdyGaming/hated-wow-mcp · .../blob/main/THIRD_PARTY.md · https://github.com/Marlamin/wow.export (archived fork)

**Forever build-pin evidence**
- https://maf2414.github.io/wow-forever-talents/models-findings.md
- https://gist.github.com/psykzz/1daf01c36528a3b2a0430ffb0d7f1d17
- https://curseforge.com/wow/addons/mymaphistory · https://warperia.com/addon-forever/dandymap

**parp-tools / WTL / CASC**
- https://github.com/akspa0/parp-tools
- https://github.com/Marlamin/wow.tools.local · .../releases/tag/0.10.0 · .../blob/main/CHANGELOG.md
- https://github.com/wowemulation-dev/cascette-rs · https://github.com/wowemulation-dev/cascette-py
- https://github.com/WoW-Tools/CASCExplorer · https://raw.githubusercontent.com/TrayHard/casc-modern/main/README.md · http://zezula.net/en/casc/main.html
- https://github.com/Marlamin/wow.tools.local (WTL dependencies: TACTSharp, DBCD, WoWFormatLib, WebWowViewerCpp, BLPSharp)

**Blender / viewers**
- https://elune-m2.github.io/documentation.html
- https://gitlab.com/skarnproject/blender-wow-studio/-/blob/master/README.md · .../LICENSE
- https://github.com/Frostshake/WMVx · https://github.com/wowmodelviewer/wowmodelviewer · .../blob/develop/CHANGELOG.md
- https://github.com/ThatAsherGuy/WoWbjectImporter · https://github.com/WowDevTools/Blender-WMO-import-export-scripts

**Libraries / formats**
- https://raw.githubusercontent.com/wowemulation-dev/warcraft-rs/main/README.md · https://warcraft-rs.readthedocs.io/en/latest/convert-testing-results.html · https://docs.rs/crate/wow-m2/0.7.0/source/README.md · https://raw.githubusercontent.com/wowdev/pywowlib/master/README.md
- https://wowdev.wiki/M2 · https://docs.rs/wow-m2/latest/wow_m2/chunks/infrastructure

**Repo-local**
- `docs/evidence/TOOLS-LANDSCAPE.md` · `docs/evidence/ART-PIPELINE-SWEEP.md` · `docs/evidence/MAP-ART-DISCOVERY.md` · `ART-AND-TAKEDOWN-POLICY.md` · `/home/ian/notthott-external/cascette-rs` (no M2/WMO decoder)

---

*Method note: re-check licenses, pushed_at, and build-pin evidence on the day a card is cut; this file records 2026-12-22 observations. Do not edit `PLAN.md` or `docs/evidence/TOOLS-LANDSCAPE.md` from this note.*