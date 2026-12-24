# SERVED-DATA-BRIEF — one durable, versioned home for everything the site serves

- **Date:** 2026-12-22
- **Owner directive (interactive session, 2026-12-22):** "any data the site would need to serve — let's NOT rebuild our artifacts over and over."
- **Anchor:** product `wowf`, build **1.60.1.71542**, build_key `8974db196b2e67b4609f41ce1a88f552`, locale **enUS**, hotfix **applied** (DBCache sha256 `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`), local install `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft`. Live servers: `:8123` (site + icons + map art) and `:8125` (icon sidecar for external sketches), public `https://notthott.weedlun.me`. Code at `f11f6dc` (`origin/main`).
- **Scope of this document:** docs only. No code changes, no file moves, no deletes, no writes to `/home/ian/notthott-artifacts/README.md`, no cards. The artifact directories were read-only for this pass.
- **Verdict:** the live site has **five wired SQLite layers and two display sidecar roots**, but **no index, no per-artifact pin, and no build-once rule**. Everything the site serves is re-derivable by a card that happens to run the right builder; `deploy.sh`, `heal.sh` and the build watcher never rebuild anything, so the current risk is not the deploy path — it is cards, and the one README that currently invites re-extraction. The fix is cheap and non-destructive: **one append-only index over the existing roots**, written by the card that builds each artifact, with a build-once rule and a check-sha-style detector as a follow-up card. Nothing needs to move for the first slice.

---

## 1. Method and evidence

Measured on 2026-12-22 from the live host (not from card claims):

- Live process command lines from `/proc/<pid>/cmdline` for the `:8123` and `:8125` servers, plus `~/.config/systemd/user/notthott-serve.service` and its drop-ins (`icons-dir.conf`, `map-art-dir.conf`) — the effective serve flags live in the **base unit + two drop-ins**, not in `deploy.sh`.
- `/api/v1/manifest` over HTTP (code sha, build, hotfix counts, tool/defs, table totals, `layers`, oracle rules version, gaps).
- Per-file sizes and counts with `du`/`ls`; per-DB `_meta` or `import_meta` rows opened read-only; sidecar manifests parsed as JSON (keys, counts, per-file hashes, paths resolved on disk).
- `deploy.sh`, `heal.sh`, `check-sha.sh`, `scripts/watch_build.py`, `deploy/scripts/smoke_install.sh`, `deploy/scripts/land.sh` read in full; `toolkit/notthott/cli.py` and the builder modules (`oracle.py`, `world_questie.py`, `world_eglink.py`, `annot_cjber.py`, `world_polestar.py`, `annot_foreverdb.py`, `world_blizzardapi.py`) read for their commands and defaults.
- Card bodies read from the board for the cards that built or consume each artifact (icon scale-out, map sidecar, 3D spike/viewer, layer imports, acquisition spike).

**Not verified here (deliberately):** no rebuild, conversion, export, restart or move was run; no deploy was attempted; no card was created. Counts such as "4,742 icons present / 39 failed", "60 zones / 0 of 47 no-art", and "4,986 oracle conflicts" are **as recorded in the manifests/cards named inline**, not re-derived by this brief. The two 3D exports were not re-validated.

---

## 2. Inventory

### 2.1 What the live site actually reads from disk

The `:8123` process command line (measured) is:

```
python3 -m notthott serve
  --db      /home/ian/notthott-data/wowf-1.60.1.71542.sqlite
  --world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite
  --oracle  /home/ian/notthott-data/oracle-v1-2026-12-22.sqlite
  --icons-dir /home/ian/notthott-icons
  --map-art-dir /home/ian/notthott-maps
  --eglink-db /home/ian/notthott-data/world-eglink-36695d33.sqlite
  --annot-db /home/ian/notthott-data/annot-cjber-2026-12-22.sqlite
  --host 0.0.0.0 --port 8123
```

The `:8125` process serves `/home/ian/notthott-icons` directly (same root as `:8123`'s `--icons-dir`), with `Access-Control-Allow-Origin: *` for `file://` sketches. Both roots are therefore **one directory, two processes**.

Served surfaces and the files behind them:

| Surface | Root read | Notes |
|---|---|---|
| `/` and all pages/API | the five DBs below (opened per request, read-only) | `/api/v1/manifest` reports `client`, `world`, `derived`, `oracle` available; `api` **not wired** |
| `/icons/<fileDataID>.png` | `/home/ian/notthott-icons/<id>.png` | per-request sha256 ETag, `immutable` cache; only numeric `.png` matches, so subdirs are not served |
| `/map-art/<id>.png\|webp` | `/home/ian/notthott-maps/zone/art/<id>.{webp,png}` then `zone/art-full/<id>.png` then `<id>.png` | path order is the current stretch risk (see F5) |
| `/models/*` | — | **404**; the 3D viewer card has not shipped |
| `/api/v1/export` | — | 404 by design (no bulk endpoint) |

No other static root is wired: `--fts-db`, `--polestar-db`, `--secondary-db` and `--audit` are **not** on the command line. Corrections therefore default to `corrections.jsonl` in the deploy worktree's `toolkit/` cwd — runtime state outside the durable roots (not an artifact; it is an audit log).

### 2.2 SQLite layers in `/home/ian/notthott-data/`

Wired to the live site (subtotal **215.1 MB** of 416 MB of files in that directory):

| id | File (bytes) | Tables | Pin / source (from `_meta` or `import_meta`) | Builder | Re-derived today? |
|---|---|---|---|---|---|
| ART-0001 | `wowf-1.60.1.71542.sqlite` — **156,950,528** | 1,161 data + `_meta`/`_tables`/`_columns`/`_hotfixes` (2,007,670 data rows, 172,532 hotfix rows) | `wowf` 1.60.1.71542, build_key `8974db19…`, enUS, `dbcache_status=applied`, `dbcache_sha256 5408a3ff…`, defs commit `3a7954cf…` (sha `b1599503…`, generated 2026-11-21T15:04:31Z), exported 2026-12-22T01:34:11Z, forever-db v0.2.0 | `forever-db` export from the pinned install (build-only + hotfixes) | **No.** It is the tier-0 source. `watch_build.py` only reads `_meta.build_version`; deploy/heal never rebuild it |
| ART-0002 | `world-questie-5a68449a377a-v2.sqlite` — **10,448,896** | 10 + `import_meta` | `world:questie`, commit `5a68449a377a079b5266ded5ce8bcc132586de17`, **target_build 1.60.1.69893** (≠ product build; recorded gap), retrieved 2026-12-22T19:22:47Z, `source_worktree_clean=true`, corrections applied | `toolkit/notthott/world_questie.py` (`notthott world-import`, v2 corrections) | **No.** Importer exists and was run by its card; deploy/heal do not invoke it. Re-run only on a QuestieDB commit change or owner ruling |
| ART-0003 | `oracle-v1-2026-12-22.sqlite` — **21,606,400** | 6 + `oracle_meta` | **rules_version 1**, generated 2026-12-22T21:13:46Z, `conflict_total 4986`, Blizzard-API note present | `toolkit/notthott/oracle.py` (`oracle build`) | **No.** Built by card `t_909b7f42`. Derived: it also read layers that are **not wired** (see F6), so its row must name all inputs |
| ART-0004 | `world-eglink-36695d33.sqlite` — **24,858,624** | 13 + `import_meta` | `world:eglink`, commit `36695d3301cdd49d4787ae2cca20547ae95e7a7e`, target_build **1.60.1.71542**, retrieved 2026-12-22T19:08:52Z | `world_eglink` importer | **No** |
| ART-0005 | `annot-cjber-2026-12-22.sqlite` — **1,196,032** | 15 + `import_meta` | `annot:cjber`, source `cjber/skillup-forever` commit `feecf5ed6a482a13654ef7246588465832d4ce9a`, classicdb commit `22b51464f1625f6ef6275771de1f5466c6f5d19e`, source_build 1.60.1.71542, retrieved 2026-12-22T00:00:00Z | cjber importer | **No** |

Not wired — **must not be served until re-pinned** (same directory, 200.9 MB of files):

| id | File (bytes) | Pin / source | Why it is not served |
|---|---|---|---|
| ART-0006 | `world-polestar-2026.12.1.sqlite` — **39,198,720** | `world:polestar`, release `data-v2026.12.1`, commit `ca47a79499df17026c035db02f5f7e173740856e`, **target_build 1.60.1.71346**, retrieved 19:07:35Z | Different build pin (71346); no `--polestar-db` on the unit |
| ART-0007 | `annot-foreverdb-c739c0ab.sqlite` — **50,786,304** | `annot:foreverdb-addon`, commit `c739c0abd6a98f0e31c386e0c980b3390ca6abd8`, data hash `0c26da723291724e`, build date 2026-12-22, target 1.60.1.71542 | Annotation layer, not wired by design |
| ART-0008 | `world-blizzardapi-static-1.60.1_70399-forever-us.sqlite` — **3,313,664** | namespace build **1.60.1_70399** (≠ 71542), 38 API calls / 995 cache hits, counts 176/163/652/36 | **Pin mismatch trap**: the API pilot namespace is pinned to an older build. Wiring it blind would serve stale fields under a 71542 label |
| ART-0009 | `diff-forever-1601-vs-era-1159.sqlite` — **16,527,360** | diff-v0-1, Forever 1.60.1.71542 vs Classic Era 1.15.9.71313 | Different branch/build; comparison artifact, not served |
| ART-0010 | `classicera-1.15.9.71313.sqlite` — **81,264,640** | Classic Era 1.15.9.71313 | Different build namespace; must never be mixed with the wowf export |
| ART-0011 | `world-questie-5a68449a377a.sqlite` — **8,859,648** | `world:questie`, same commit, **pre-corrections v1** | Superseded by ART-0002 (v2); keep only as a rollback reference |

Non-DB state in the same directory (not artifacts, not served): `blizzardapi-cache/` (1,032 files, 6.2 MB — HTTP cache for the API pilot, regenerable), `questiedb-clean-5a68449a377a/` (474 MB — clean source working copy), `build-watch.json`, pilot JSON/ERR files, `blizzardapi-crosscheck.*`.

### 2.3 Display sidecar roots (outside the repo, display-only)

| id | Root | Contents | Size | Pin / builder | Served by | Re-derived today? |
|---|---|---|---|---|---|---|
| ART-0012 | `/home/ian/notthott-icons/` | 4,743 PNGs at root (4,742 in the manifest + 1 neutral placeholder), `manifest.json` **==** `icons-map.json` (byte-identical), `build_sidecar.py`, `nicextract` (4.9 MB), `blp/` (6 source BLPs), `backup-pre-scaleout-2026-12-22/` (6 old PNGs + manifest) | 34.3 MB of files (~44 MB on disk) | build 1.60.1.71542, enUS; FDID sets from the client export; per-FDID sha256/bytes/encoding; 4,742 present, 39 failed/absent, 104 achievement manifest-only, 4,781 extracted union incl. appearances | `:8123` `--icons-dir` and `:8125` (same root) | Builder is **re-runnable** (`build_sidecar.py`, `--skip-extract` to skip extraction). Not invoked by deploy/heal. Build-once: only on pin or FDID-set change |
| ART-0013 | `/home/ian/notthott-maps/` | `zone/art/` 60 PNG + 60 WebP (cropped 1002×668 / 512×512 layers), `zone/art-full/` 60 full-canvas PNG, `zone/proof/*` (~15 MB of proofs), `manifest.json` (60 zones, each with PNG **and** WebP sha256+bytes, full-canvas path, tile FDIDs), `extract_cardA.py`, `probe_maps_v1.py`, `backup-pre-cardA-2026-12-22/` (original 8 PNGs + manifest) | 161 MB total (`zone/` 153 MB: art 73 MB, art-full 65 MB, proofs ~15 MB) | build 1.60.1.71542, enUS, local CASC via `nicextract`; manifest schema 1, `display_only: true` | `:8123` `--map-art-dir` | Extraction is re-runnable (`extract_cardA.py`); WebP conversion is a one-off pending in card `t_108c426c` (will add `/map-art/manifest.json` + serve WebP primary). 47 ids (31 `no_uimap` + 16 `area_not_in_client_table`) have no extractable art — 0/47, recorded final for this pin by that card |
| ART-0014 | `/home/ian/notthott-models/` | `manifest.json` (2 models: FDID 202316 M2→GLB 109,852 B; FDID 113750 WMO→GLTF 6,496 + 150,656 + 3 LOD PNGs), `202316.glb`, `113750.gltf`, `113750.bin`, 3 LOD PNGs | 1.2 MB | build 1.60.1.71542; hated-wow-mcp 0.10.1 / wow.export 0.2.19; validator 0 errors | **Not served** (`/models/*` 404). Owner amendment: register under `notthott-artifacts/models-71542/`, reuse the spike exports, no re-export | Spike exports exist; a re-export is possible via hated-wow-mcp but is now **gated** by the owner amendment |
| ART-0015 | `/home/ian/notthott-artifacts/forge-71542/` | Forge 0.2.0 extraction: `build3/` (~1,007 MB), `data-forever/` (35 MB), logs | 1.1 GB | build 1.60.1.71542; Forge 0.2.0 @ `c2aa758c3`, WoWDBDefs @ `8121761b` | **Not served** (spike artifact) | The root README currently says "**Regenerate:** re-run the extraction" — the one place build-once is contradicted (F7) |

`/home/ian/notthott-models-raw/` (2.9 MB) holds the pre-export source batches (`prop-elevatorcar`, `wmo-gianttotem-gltf`, `wmo-obj-check`) — inputs to ART-0014, not served.

### 2.4 Adjacent stores (context, not served)

`/home/ian/notthott-external/` 4.7 GB (toolchains: `polestar`, `cascette-rs`, `WoWDBDefs`, `questiedb`, `cjber`, `eglink`, `forever-db-clone`, `forge-spike`, `shortest-path-forever`); `/home/ian/notthott-backups/` 16 MB (config/Kanban snapshots); `/home/ian/qa-artifacts/` 25 MB (QA evidence); `/home/ian/notthott-design/` 3.4 MB (design assets); `/home/ian/notthott-serve/backups/` 32 KB (unit backups); the deploy worktree `/home/ian/notthott-serve/deploy` (code checkout, no data).

### 2.5 Re-derivation matrix — who builds what, and who rebuilds it

| Artifact | Builder (tool + version) | Who ran it | Rebuild trigger today | Invoked by deploy/heal/watch? |
|---|---|---|---|---|
| ART-0001 client export | forever-db v0.2.0 + embedded defs | export card | build-pin change / DBCache change | **No** — `watch_build.py` reads `_meta` only |
| ART-0002 world v2 | `world_questie.py` | import card `t_99d0bf36` | QuestieDB commit change | **No** |
| ART-0003 oracle | `oracle.py` rules 1 | card `t_909b7f42` | rules bump **or any input layer change** | **No** |
| ART-0004 eglink | eglink importer | import card | source commit change | **No** |
| ART-0005 cjber | cjber importer | import card | source commit/classicdb change | **No** |
| ART-0012 icons | `build_sidecar.py` + `nicextract` | scale-out card `t_2e324668` | pin change or FDID-set change — **but the script is re-runnable** | **No** |
| ART-0013 maps | `extract_cardA.py` + `nicextract` | map card `t_b6f33d48` | pin change; WebP conversion is a separate one-off (pending `t_108c426c`) | **No** |
| ART-0014 models | hated-wow-mcp 0.10.1 / wow.export 0.2.19 | 3D spike `t_ebe1cc91` | owner-gated now (reuse, no re-export) | **No** |
| ART-0015 forge | Forge 0.2.0 `data build` | MAP-ART-DISCOVERY card | README says "re-run the extraction" — **no gate** | **No** |

`deploy.sh` does: checkout the pinned SHA in the deploy worktree, write `deploy.commit`, restart `notthott-serve`, then HTTP smoke (manifest, `/quests/5`, `/`, `/api/v1/npcs/3`, `/api/v1/objects/31`, search) plus a check that `/quests/5` has a `world` block and that `/` does not contain `10.0.1.104`. **It never checks that a DB or sidecar exists, is the pinned build, or matches its manifest.** `heal.sh` does HTTP health on `:8123`/`:8125` plus deploy-drift detection. Neither rebuilds.

### 2.6 Findings

- **F1 — Seven roots, one index missing.** Five DBs + two sidecar roots are live; each root has its own manifest in a different shape (`manifest.json` = `icons-map.json` byte-identical, maps manifest is an extraction index with tile FDIDs, models manifest is per-model, forge has a README table). No shared schema, no owner of the index.
- **F2 — The deploy path cannot see the artifacts.** `deploy.sh` smoke is HTTP-only; a missing map sidecar would still pass (schematic fallback) and a swapped DB would not be caught unless a page happened to differ. The effective paths live in systemd drop-ins, which `deploy.sh` does not read.
- **F3 — Build-once is only a convention today.** Every builder is re-runnable. The icons script can re-extract 4,742 icons; the maps extractor can re-run; the forge README explicitly invites re-running. Nothing prevents a card from "refreshing" an artifact that already exists.
- **F4 — The map sidecar has a served-manifest gap.** The extraction manifest has PNG/WebP hashes for all 60 zones, but the server has **no** `/map-art/manifest.json` route and `/api/v1/manifest` does not list sidecars, so a consumer cannot verify what it is being served. The pending card will add the served manifest; today the served and indexed manifests are not the same artifact.
- **F5 — Path-order/stretch risk is a serving behavior, not an artifact problem.** `_map_art_file` prefers cropped `zone/art/<id>.png` (1002×668) before `zone/art-full/<id>.png` (1024×768) while the page sizing assumes the full canvas — the ~2.2% stretch the map card is fixing. This is why the store must record **which variant a root serves**, not just which files exist.
- **F6 — Derived layers have non-wired inputs.** The oracle (ART-0003) was built with conflict counts showing `world:polestar`, `world:questie` and `world:eglink` contributions, but only `world:questie` and `world:eglink` are wired. A derived artifact's re-pin trigger must include **any input**, not only its own builder; otherwise a re-import of polestar would leave the oracle looking current while its inputs moved.
- **F7 — Two build-once violations are already visible.** (a) `/home/ian/notthott-artifacts/README.md` says "Regenerate: re-run the extraction per docs/evidence/MAP-ART-DISCOVERY.md" for a 1.1 GB spike artifact. (b) The icons root contains `backup-pre-scaleout-2026-12-22/` (6 old PNGs + manifest) and the maps root contains `backup-pre-cardA-2026-12-22/` (8 old PNGs + manifest) **inside served roots** — not served today because the routes are numeric-PNG and `/map-art/<id>`, but they are stale duplicates a future path mistake could serve.
- **F8 — The icons manifest bakes a serving URL.** `manifest.json` `serving.url` is `http://10.0.1.104:8125/<fileDataID>.png` — the LAN IP, not a stable identity. If the interface changes, the manifest lies about serving. Identity should be the root + path, with the URL optional.
- **F9 — Multiple build pins share one data directory.** 1.60.1.71542 (client, eglink, cjber, models, forge), 1.60.1.69893 (world v2), 1.60.1.71346 (polestar), 1.60.1_70399 (Blizzard API namespace), 1.15.9.71313 (Classic Era + era diff). The "build namespaces never mix" rule needs a per-row pin and a check, not a convention.
- **F10 — The 3D sidecar is unowned on disk.** `/home/ian/notthott-models/` holds the first-slice exports and a per-model manifest, but it is neither in the artifacts README nor registered by a card; the owner amendment points at `notthott-artifacts/models-71542/`. That is an open action for card `t_125af438`, not something this brief should move.

---

## 3. Store spec

### 3.1 Principles

1. **One index, many roots.** The index lives at `/home/ian/notthott-artifacts/README.md` (the owner's chosen top-level index). Roots stay where the running servers and unit drop-ins already point; moving a root is a separate, verified migration card. The index declares every root by absolute path.
2. **No row, no serve.** A file under a registered root is served only if a row covers it at the current pin. Unregistered files under a root are a finding (F7/F10), not a silent exemption.
3. **The building card writes the row.** Not a central rebuilder, not a deploy script, not a later tidy-up. The row is written in the same run that builds or registers the artifact, before anything consumes it.
4. **Provenance per row, not per directory.** Build pin, source commit/namespace, builder + tool version, sha256, bytes, created, re-pin trigger. A path alone is not provenance.
5. **Classes make rebuild rules mechanical.** `source` (tier-0/imported), `derived` (synthesized/diffed — rebuilds when any input changes), `sidecar` (display-only client art — rebuilds on pin/selector change), `cache`/`work` (regenerable, never served, never indexed as an artifact).

### 3.2 Target layout (documented; no moves in this brief)

```
/home/ian/notthott-artifacts/          # index root + heavy regenerable artifacts
  README.md                            # THE INDEX (append-only rows ART-0001…)
  models-71542/                        # 3D viewer sidecar (owner amendment target)
  forge-71542/                         # spike extraction (retained, not served)
/home/ian/notthott-data/               # layer roots: client/ world/ annot/ derived/ unwired/ cache/
  wowf-1.60.1.71542.sqlite             # (today: directly in the root)
  world-questie-…-v2.sqlite
  world-eglink-….sqlite
  annot-cjber-….sqlite
  oracle-v1-….sqlite
  world-polestar-…, annot-foreverdb-…, world-blizzardapi-…, diff-…, classicera-…, world-questie v1
/home/ian/notthott-icons/              # served root (unchanged)
/home/ian/notthott-maps/               # served root (unchanged)
/home/ian/notthott-models/             # current 3D root (move candidate, not now)
```

Current → canonical mapping (for the migration card, if the owner wants it):

| Current | Canonical | Move? |
|---|---|---|
| `/home/ian/notthott-data/*.sqlite` (flat) | `client/`, `world/`, `annot/`, `derived/`, `unwired/` | Optional; needs unit drop-in + smoke |
| `/home/ian/notthott-models/` | `notthott-artifacts/models-71542/` | Owner amendment says register there; moving the served root is `t_125af438`'s call |
| Backups inside served roots | outside the root (e.g. `notthott-backups/`) | Yes — safety rail (F7) |
| `blizzardapi-cache/`, `questiedb-clean/`, `forge-71542/build3/` | `cache/` / not indexed | No move required; mark non-artifacts |

Constraint: the running servers open these paths per request. Any move is a deploy (unit drop-in + restart + smoke + `check-sha.sh`), never a card-local `mv`.

### 3.3 The manifest: `/home/ian/notthott-artifacts/README.md`

**Format.** One markdown table with a fixed header, plus a short provenance block per row group. Columns (order fixed so a checker can parse):

```
| id | class | artifact | root/path | pin | builder / method | sha256 | bytes | created (UTC) | re-pin trigger | served by | status |
```

- `id`: `ART-0001`, monotonic, never reused or renumbered.
- `class`: `source` | `derived` | `sidecar` | `cache` | `work` (only `source`/`derived`/`sidecar` may be served).
- `pin`: build + the source identity that matters — `wowf 1.60.1.71542 / build_key 8974db19…`, or `world:questie @ 5a68449a… / target 1.60.1.69893`, or `namespace 1.60.1_70399`.
- `builder / method`: tool + version + the command/module, e.g. `forever-db v0.2.0 export (install + DBCache 5408a3ff…)` or `build_sidecar.py + nicextract (BLP2→PNG)`.
- `sha256` / `bytes`: of the **served file(s)**. For multi-file artifacts (maps, models), give the manifest file's sha256 and the per-file hashes live in that manifest; the row names it.
- `created (UTC)`: when the current row was written; a rebuild updates the row (new sha/bytes/created) rather than appending a duplicate.
- `re-pin trigger`: one of `build-pin change`, `layer re-import (<source identity>)`, `rules-version bump (<input layers>)`, `explicit owner ruling`.
- `served by`: `:8123 /icons/`, `:8123 /map-art/`, `:8125`, or `not served`.
- `status`: `current` | `superseded` | `stale` | `quarantined`. A row is `current` only if its sha matches the file and its pin matches the live build (or it is explicitly marked non-live).

**Example rows (proposed content; not written by this brief):**

```
| ART-0001 | source | wowf client export | /home/ian/notthott-data/wowf-1.60.1.71542.sqlite | wowf 1.60.1.71542 / build_key 8974db19… / enUS / dbcache applied 5408a3ff… | forever-db v0.2.0 export (defs 3a7954cf…, b1599503…) | <sha256> | 156,950,528 | 2026-12-22T01:34:11Z | build-pin change; DBCache change | :8123 --db | current |
| ART-0002 | source | world:questie v2 | /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite | world:questie @ 5a68449a… / target 1.60.1.69893 | world_questie.py world-import (v2 corrections) | <sha256> | 10,448,896 | 2026-12-22T19:22:47Z | layer re-import (QuestieDB commit) | :8123 --world-db | current |
| ART-0003 | derived | oracle rules v1 | /home/ian/notthott-data/oracle-v1-2026-12-22.sqlite | rules 1 / inputs: client 71542, world:questie 69893, world:eglink 71542, world:polestar 71346 | oracle.py build (rules 1) | <sha256> | 21,606,400 | 2026-12-22T21:13:46Z | rules-version bump OR any input re-import | :8123 --oracle | current |
| ART-0012 | sidecar | icon sidecar 4,742 PNGs | /home/ian/notthott-icons/ | wowf 1.60.1.71542 / enUS / FDID set from client export | build_sidecar.py + nicextract | <sha256 of manifest.json> | 34.3 MB (files) | 2026-12-22T21:53:59Z | build-pin change or FDID-set change | :8123 --icons-dir; :8125 | current |
```

**Provenance block (required for `source`/`derived` rows):** source type (client export / Git commit / API namespace / release tag), commit or hash, target build, retrieved_at, and the input list for `derived` rows (artifact id + pin per input). This is the field-level provenance the house rules require, compressed to one row.

**Who writes, and how it stays honest.** The producing card appends its row in the same run. A consumer that finds no row for what it needs stops and writes one (or asks the owner) rather than building a parallel copy. Corrections add a new row with `corrects: ART-xxxx` and a reason; a legitimate in-place rebuild updates the existing row's sha/bytes/created and leaves a one-line note. The index is append-only in spirit: no silent edits that hide a rebuild.

**Non-artifacts.** Caches, working copies, logs, the access log, `corrections.jsonl`, and backups are not rows. If a file under a root is not a row and not a declared non-artifact, it is an `unregistered` finding.

### 3.4 What a row must let a checker do

Given the index, a read-only checker can answer, without reading code: does every served root exist; does every row's sha match; does every `current` row's pin equal the live `/api/v1/manifest` build (or is marked non-live); is any file under a served root unregistered; and is any `derived` row stale because an input moved. That is the whole stale-artifact detector, and it is a candidate card, not implemented here.

---

## 4. Build-once rule

### 4.1 Rebuild triggers — exactly these

1. **Build-pin change** — the client build, a layer's target build, or an API namespace build moves.
2. **Layer re-import** — the source commit/release/tag/namespace for that layer changes (QuestieDB commit, eglink commit, cjber/classicdb commit, Polestar release, ForeverDB release + data hash, API namespace).
3. **Rules-version bump or any input change (derived only)** — oracle/diff rebuild when their rules version changes **or any named input artifact is re-imported/re-pinned**.
4. **Selector-set change (sidecars only)** — the FDID or UiMap set the sidecar covers changes (new items/spells, new maps), not merely "the data changed".
5. **Explicit owner ruling** — recorded with scope and date.

### 4.2 Never a trigger

- A card, QA run, deploy, heal, watchdog, or "refresh" that is not one of the above.
- A missing page/asset that falls back to schematic/placeholder — that is a bug to fix, not a rebuild.
- Re-exporting a model the spike already produced (owner amendment: reuse; re-export only if the file is missing or fails validation, and record why).
- Re-converting a sidecar variant that already exists (PNG→WebP once; the manifest is the record).

### 4.3 Card-body wording (paste into any card that touches served data or art)

> **ARTIFACT RULE (build once, consume everywhere).** Before extracting, exporting, converting, or rebuilding anything the site serves, read `/home/ian/notthott-artifacts/README.md`. If a row covers what you need at the current pin, consume that artifact and cite its id — do not re-derive it. Re-derive only when (a) the build pin changed, (b) the layer was re-imported (source commit/release/namespace moved), (c) a derived artifact's rules version or any named input changed, or (d) the owner rules otherwise — and state which. If no row exists, write one (id, class, path, pin, builder+version, sha256, bytes, created, re-pin trigger, served by, status) before using it. Never write an artifact into a card workspace or the repo. Export only the specific asset a card needs; never a bulk sweep. If you consume an artifact and the row is missing or stale, say so in the report instead of quietly rebuilding it.

### 4.4 Skill line (for `notthott` SKILL.md, after the build-namespaces bullet)

> - **Served artifacts are build-once per pin.** One index row each in `/home/ian/notthott-artifacts/README.md`, written by the card that builds the artifact, consumed by id. Rebuild triggers: build-pin change, layer re-import, rules-version bump (derived, and only when a named input changes), or explicit owner ruling. Never re-extract/re-export/re-convert what a row covers; never put artifacts in card workspaces or git; never let a deploy/heal/watch step rebuild anything.

### 4.5 Enforcement points (proposed, cheap)

- **Card template:** the 4.3 block is the default body header for any card whose deliverables include data/art.
- **Skill:** 4.4 is load-bearing for every profile, not just fry.
- **Deploy preflight:** `deploy.sh` calls a read-only `artifacts check` before restarting and fails closed on `missing`/`hash_mismatch`/`pin_drift` for `current` rows; `heal.sh` reports artifact findings alongside health. This closes F2 without a new service.
- **Serving:** `/api/v1/manifest` gains an `artifacts` section read from the index (no per-request hashing; generated/cached), so a consumer can see roots, pins, and which rows are current.

---

## 5. Safety rails to keep (and one new candidate)

Keep, unchanged:

- **No Blizzard data/art in git.** Sidecars live outside the repo and are display-only. The index and this brief carry paths, pins, counts and hashes — no world-layer text values, no client data quoted.
- **Spike DBs stay private.** `*.sqlite`/`*.db` are gitignored; spike workspaces are not artifact homes.
- **Provenance block per row** (build/locale/hotfix/source/tool/retrieved_at), and `empty` ≠ `missing` in any served surface.
- **Display-only posture** for client art; no asset pack, no download affordance, no bulk endpoint.

New candidate (not implemented): **stale-artifact detector** — a read-only `artifacts check` that is the artifact analog of `check-sha.sh`: parse the index, hash each row's file (or size+mtime for huge files, with an explicit `--deep` for sha), compare pins to `/api/v1/manifest`, flag unregistered files under registered roots (allowlisting non-artifacts), and flag `derived` rows whose inputs moved. Exit 1 on any finding; paste-ready header (`artifacts N, ok N, missing N, hash_mismatch N, pin_drift N, unregistered N, stale N`) plus per-row lines. Run pre-deploy and in QA; never per request. It should also warn on duplicate manifest names (F1) and baked serving URLs (F8).

---

## 6. Recommended card split and the smallest first slice

From the findings, in dependency order (no cards created here):

1. **ARTIFACT-INDEX-R1 — write the index.** Append rows ART-0001…ART-0015 (or 0001…0013 now) to `/home/ian/notthott-artifacts/README.md` with the 3.3 grammar; record the 39 missing icons, 0/47 no-art maps, 4,986 oracle conflicts, and the non-live pins. No code, no moves, no service changes. Acceptance: every row re-hashes; duplicate icon manifest names and the baked LAN URL are recorded as findings (F1/F8), not "fixed" by editing the manifests.
2. **SERVED-MANIFEST-R1 — expose the index.** Add an `artifacts` section to `/api/v1/manifest` (read-only, cached) and, if the owner prefers static routes, `/map-art/manifest.json` + `/icons/manifest.json` generated from the same rows. Verify with `curl` that a row's pin matches the live build and that a missing file reports `missing` rather than 500.
3. **BUILD-ONCE-ENFORCEMENT — close F2/F3.** Add `notthott artifacts check` + deploy preflight (fail closed on current-row mismatches), wire the pending registrations that the owner amendments already require (maps `t_108c426c`, models `t_125af438`) so rows exist before the served manifest ships, and land the 4.3/4.4 wording in the card template and skill.
4. **STALE-ARTIFACT-CHECK — the detector.** Candidate card: the 5. checker, pre-deploy + QA, with the duplicate-manifest and baked-URL warnings.
5. **LAYOUT-MIGRATION (optional, later).** Consolidate `notthott-data` subdirs, move 3D to `notthott-artifacts/models-71542`, move backups out of served roots — each a deploy with before/after smoke and `check-sha.sh` MATCH. Only if the owner wants one directory; the index-over-roots design in 3.2 works without it.

**Smallest first slice:** card 1 only — index rows for the five wired DBs (ART-0001…0005) plus the icon sidecar, map manifest, 3D exports and forge extraction, with the exact 3.3 columns and the recorded exceptions. Zero code, zero moves, zero service changes; it can be verified by re-hashing ART-0001 and by grepping `deploy.sh`/`heal.sh` for any build call (there is none). Card 2 is the first code slice and should not start until the rows exist.

---

## 7. Open decisions (owner must rule)

- **D1 — Index vs single directory.** Recommendation: index over fixed roots (no moves for the first slice). A single directory is a later migration card with a deploy per root.
- **D2 — Where derived artifacts live.** Recommendation: `notthott-data/derived/` for oracle/diff, keeping the oracle's current path until a migration card; or move now if the owner prefers one tree. This changes ART-0003's path and the unit drop-in.
- **D3 — How sidecar manifests are exposed.** Recommendation: `artifacts` inside `/api/v1/manifest` (one read path, no new static routes), with `/map-art/manifest.json` only if the map card needs a static file for clients. This overlaps `t_108c426c` step 2 and must be coordinated, not duplicated.
- **D4 — 3D root.** Owner amendment says register at `notthott-artifacts/models-71542/`; whether the **served** root moves there or stays `/home/ian/notthott-models/` with a manifest pointer is `t_125af438`'s call, but the index must name the actual served path.
- **D5 — Non-artifacts.** Recommendation: caches/working copies/backups are explicitly non-artifacts (no rows), and the detector allowlists them. If the owner wants them indexed for capacity, that is a different schema.
- **D6 — Backups.** Recommendation: backups leave served roots entirely (F7). If they must stay, they need `status: quarantined` and a detector exclusion, and the numeric-PNG route must never reach them.

### 7.1 Rulings — 2026-12-22 (owner, interactive clarify session; supersedes "must rule" framing above)

- **D1 — RULED: index over fixed roots.** No file moves in the first slice; a single-tree layout is a later migration card with a deploy per root.
- **D2 — RULED: `notthott-data/derived/` convention going forward.** The existing oracle keeps its current path until a migration card; new derived DBs (e.g. future diff/oracle rebuilds) land under `derived/`.
- **D3 — RULED (adopted): `artifacts` block inside `/api/v1/manifest`** — one read path, no new static routes; `/map-art/manifest.json` only if the map card needs a static file for clients. Coordinate with t_108c426c step 2, do not duplicate.
- **D4 — RULED (adopted): the 3D served root is t_125af438's call**; the index must name the ACTUAL served path (registration stays at `notthott-artifacts/models-71542/` per the owner amendment).
- **D5 — RULED (adopted): caches, working copies, and backups are non-artifacts** — no index rows; the detector allowlists them.
- **D6 — RULED (adopted): backups leave served roots entirely.**

Sequencing ruling (interactive session): ARTIFACT-INDEX-R1 (zero code, zero moves — write the ART-0001…0013 rows into the store index per the brief's 12-column grammar) is cut now with a gated verify; SERVED-MANIFEST-R1, BUILD-ONCE-ENFORCEMENT, and STALE-ARTIFACT-CHECK are cut by the R1 verify's completion per the brief §6 order; LAYOUT-MIGRATION stays optional/deferred.

---

## 8. Out of scope

- No code changes, no service/unit edits, no deploys, no restarts.
- No file moves, renames, conversions, deletions, or re-extractions; artifact dirs read-only.
- No writes to `/home/ian/notthott-artifacts/README.md`, `PLAN.md`, `ORACLE.md`, or any other doc.
- No cards created; the split in 6 is a proposal.
- No legal re-analysis; display-only and no-asset-pack rails are restated, not re-litigated.
- No re-validation of the 3D exports, the 47 no-art ids, or the 39 missing icons; those are cited as recorded.

---

## 9. Evidence appendix (measurements, 2026-12-22)

- `:8123` cmdline and `:8125` cmdline from `/proc/<pid>/cmdline`; unit files `~/.config/systemd/user/notthott-serve.service` + `drop-ins/icons-dir.conf` + `drop-ins/map-art-dir.conf`.
- `/api/v1/manifest`: code `f11f6dc…`, build `1.60.1.71542` / `8974db19…`, hotfix `applied` with `entries_total 172,532` (delete 13,315 / ignored 74,898 / revert 37,493 / upsert 46,826), tool `forever-db v0.2.0`, defs commit `3a7954cf…` / sha `b1599503…`, tables `ok 1,161`, `data_rows 2,007,670`, `hotfix_rows 172,532`, `all_rows 2,180,218`, `layers {client, world, derived, oracle}`, `api: not_wired`, oracle `rules_version 1`, gaps `13 total / 6 open / 1 tool-limitation / 6 accepted`.
- DB sizes/pins: as in 2.2 (read-only `_meta`/`import_meta` queries). Wired subtotal 215.1 MB; directory file total 416 MB; `du` of the directory 877 MB (includes working copies).
- Icons: 4,743 root PNGs, manifest 4,742 entries, 39 failed/absent, 104 achievement manifest-only, `manifest.json` == `icons-map.json` (`cmp`), root 34.3 MB of files; backup dir 6 PNGs + manifest; `blp/` 6 BLPs.
- Maps: 60 zones, all with PNG and WebP sha256+bytes and full-canvas paths; `zone/art` 73 MB, `zone/art-full` 65 MB, proofs ~15 MB, root 161 MB; backup dir 7.7 MB.
- Models: `202316.glb` 109,852 B; `113750.gltf` 6,496 B + `.bin` 150,656 B + 3 LOD PNGs (362,152 / 359,068 / 166,094); root 1.2 MB; `notthott-models-raw` 2.9 MB; `/models/<id>.glb` returns 404.
- Forge: `build3` ~1,007 MB, `data-forever` 35 MB, logs ~22 KB; root 1.1 GB.
- `deploy.sh`, `heal.sh`, `check-sha.sh`, `scripts/watch_build.py`, `deploy/scripts/smoke_install.sh`, `deploy/scripts/land.sh` read; `toolkit/notthott/cli.py` + builder modules read for commands/defaults.
- Card bodies read: `t_2e324668` (icons), `t_108c426c` + amendment (maps/registration/build-once), `t_125af438` + amendment (models/registration/no re-export), `t_909b7f42` (oracle build/deploy), `t_99d0bf36` (world v2 verify), `t_888fc35f`, `t_3b9955c6`, `t_9b093f18`, `t_928cd903` (layer imports), `t_ebe1cc91`/`t_67a9420f` (spikes).