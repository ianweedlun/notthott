# COMPARABLE-SITES-RESEARCH — how comparable data-reference sites organise code and databases

**Status:** research report (not an implementation, not a decision brief, no scope decision).
**Date:** 2026-12-23 (EST). **Base:** `main` @ `90ec2f0b84710e9c55282cc3d03f8b5dbd34e005c650521cbe502eab8dce9aef`.
**Owner steer (2026-12-23):** "let's research how similar websites structure their codebases and let's do this well", generalised in place to a seven-category survey with ≥4 non-WoW analogues.
**Method:** every count and every structural claim below was read from a real file at a pinned commit. Our own numbers come from shell commands on `90ec2f0`; every candidate's metadata, default-branch head, recursive tree and cited paths were re-verified with `gh api` on 2026-12-23 (see §7.1). No project, path or fact is inferred from memory.
**Tags used throughout:** **[E]** = observed (command output / quoted file at a named sha); **[J]** = judgment or inference by this report.

> Scope note: this report informs the routing/data-store/deploy decision. Whether to restructure `server.py` or the serving-store wiring is **OWNER-ONLY scope** (PLAN.md §17 delegation); nothing here makes that decision.

---

## 1. Ground truth — Notthott as of `90ec2f0` (measured)

### 1.1 Code inventory (`toolkit/notthott/*.py`, 23 files, 30,407 lines, 1,359,075 bytes)

| file | lines | bytes |
|---|---:|---:|
| `server.py` | 9,899 | 485,727 |
| `ask.py` | 4,218 | 175,104 |
| `schema.py` | 2,882 | 130,130 |
| `oracle.py` | 2,408 | 106,750 |
| `zone_map.py` | 1,949 | 87,595 |
| `world_questie.py` / `annot_cjber.py` / `quest_guide.py` / `world_eglink.py` | 1,496 / 1,326 / 838 / 814 | 59,058 / 52,340 / 36,529 / 35,978 |
| `rare_annotation.py` / `annot_foreverdb.py` / `world_polestar.py` / `diff_exports.py` | 792 / 599 / 566 / 558 | 33,433 / 22,079 / 23,072 / 25,745 |
| `cli.py` / `coverage.py` / `world_blizzardapi.py` / `fts.py` / `search_merge.py` | 552 / 431 / 385 / 197 / 166 | 21,991 / 20,160 / 15,972 / 7,938 / 7,410 |
| `manifest.py` / `sources.py` / `gaps.py` / `__init__.py` / `__main__.py` | 164 / 136 / 20 / 6 / 5 | 6,325 / 5,001 / 467 / 189 / 82 |

- Defs/classes: **793** across the package (`^\s*(def |class )`), of which **231 in `server.py`** (142 top-level + 89 methods); `ask.py` 139, `schema.py` 74, `oracle.py` 61. The card body quoted 228 for `server.py`; with the same pattern at `90ec2f0` the count is 231 — the card figure did not reproduce (likely an older revision). **[E]**
- `toolkit/openapi.yaml` is 3,132 lines / 115,873 B with **22 paths**; `toolkit/notthott/data/openapi.json` is 5,232 lines / 162,808 B (the server serves the JSON at `/api/v1/openapi.json`, `server.py:8608`). **[E]**

### 1.2 Routing and dispatch

- `SliceHandler(BaseHTTPRequestHandler)` at `server.py:8222`; `_handle_get` spans **lines 8597–9759 (1,163 lines)**, `do_GET` is at **line 9761** (matches the card); `do_HEAD` 9768, `do_POST` 9777, `do_OPTIONS` 9784. **[E]**
- Inside `_handle_get` there are **38 path-dispatch tests** (`if path ==`, `if path.startswith`, `re.fullmatch`), of which 4 are error/catch-all guards (`/api/v1/` 503/404 branches) → **34 route-producing branches** in one function. They cover page + API pairs for items/spells, quests, NPCs/objects, dungeons, zones, item-sets, factions, plus `/`, `/search`, `/ask`, `/api/v1/search`, `/api/v1/ask`, `/api/v1/manifest`, `/api/v1/coverage`, `/api/v1/reputation`, corrections + admin review, and static/sidecar routes (`/icons/<id>.png`, `/map-art/<id>.(png|webp)`, `/model-files/…`, `/vendor/…`, `/embed`, `/embed/tooltips.js`, OpenAPI JSON). **[E]**
- A page handler and its API handler are two separate branches (e.g. `/items/` or `/spells/` at 9361 vs `/api/v1/items/` or `/api/v1/spells/` at 9279; `/quests/` 9520 vs `/api/v1/quests/` 9290). **[E]**
- Route registration is central: no registry/table, no decorator, no per-surface module. Every new surface touches `server.py` (and typically `schema.py`, a template helper, `openapi.yaml`, `data/openapi.json`, `coverage.py`, tests). **[E]**

### 1.3 Data/sidecar wiring (`cli.py` flags → `make_server`)

Measured flags in `cli.py` (11 store/sidecar options; exact names):

| flag | line | note |
|---|---:|---|
| `--oracle` (dest `oracle_db`) | 69 | the card wrote `--oracle-db`; the real flag is `--oracle` |
| `--secondary-db` | 66 | second read-only export |
| `--fts-db` | 67 | FTS5 sidecar |
| `--world-db` | 68 | QuestieDB world layer |
| `--icons-dir` | 70 | icon PNG sidecar |
| `--models-dir` | 71 | model sidecar (default `/home/ian/notthott-artifacts/models-71542`) |
| `--polestar-db` | 72 | env `NOTTHOTT_POLESTAR_DB` |
| `--eglink-db` | 73 | env `NOTTHOTT_EGLINK_DB` |
| `--annot-db` | 74 | env `NOTTHOTT_ANNOT_DB` |
| `--map-art-dir` | 75 | zone map art sidecar |
| `--client-db` | 106, 221, 270 | used by other subcommands (e.g. `ask`, `oracle`, export paths); **not** a `make_server` parameter |

`make_server` (`server.py:9804–9860`) takes **11 store/dir paths** (`db_path`, `secondary_db`, `fts_db`, `world_db`, `oracle_db`, `polestar_db`, `eglink_db`, `annot_db`, plus dirs `icons_dir`, `models_dir`, `map_art_dir`) and stamps them as class attributes on a dynamically-created `SliceHandler`. Each is then opened ad hoc inside handlers (`self.world_db`, `self.oracle_db`, …); there is no store interface, role registry, or startup validation that the wired set matches a manifest. **[E]**

### 1.4 Private store inventory — `/home/ian/notthott-data/*.sqlite` (17 files, outside git)

Measured 2026-12-23 22:0x UTC. The card said 18 files / 1.2M–150M; **17 files** exist now (1.06 MB – 155.16 MB). **[E]**

| file (basename) | MB | tables | role / pin (from its own meta table) |
|---|---:|---:|---|
| `wowf-1.60.1.71619.sqlite` | 155.16 | 1,165 | live client export; `_meta`: build 1.60.1.71619, key `2544a6cbf19971cf97258bcc87b3285c`, source `cdn`, exported 2026-12-23T16:05:06Z, dbcache `applied`, sha256 `0f6e676b…`, defs_generated_at 2026-11-21 |
| `wowf-1.60.1.71542.sqlite` | 156.95 | 1,165 | prior client export; build 1.60.1.71542, key `8974db19…`, source `local`, exported 2026-12-22T01:34:11Z, dbcache `applied`, tool v0.2.0, defs embedded |
| `classicera-1.15.9.71313.sqlite` | 81.26 | 971 | Classic Era export; product `wow_classic_era`, key `e9ece7b8…`, source `cdn`, exported 2026-12-22T19:19:18Z |
| `oracle-v1.4-2026-12-23.sqlite` | 27.55 | 13 | current Oracle; `oracle_meta.rules_version=1.4`; tables include `oracle_conflicts`, `oracle_item_sources`, `oracle_vendors`, `oracle_vendor_stock`, `oracle_trainers*`, `oracle_zone_levels` |
| `oracle-v1.3-2026-12-23.sqlite` | 27.20 | 13 | prior rules generation (`rules_version=1.3`) |
| `oracle-v1-2026-12-23.sqlite` | 22.56 | 6 | rules v1 rebuild |
| `oracle-v1-2026-12-22.sqlite` | 21.61 | 6 | rules v1 |
| `world-polestar-2026.12.1.sqlite` | 39.20 | 16 | Polestar world layer |
| `world-eglink-36695d33.sqlite` | 24.86 | 13 | EG Link world layer; `import_meta`: source_commit `36695d33…`, target_build 1.60.1.71542 |
| `world-questie-5a68449a377a-v2.sqlite` | 10.45 | 10 | QuestieDB v2 layer |
| `world-questie-5a68449a377a.sqlite` | 8.86 | 7 | QuestieDB v1 layer |
| `world-blizzardapi-static-1.60.1_70399-forever-us.sqlite` | 3.31 | 3 | Battle.net API layer, build 1.60.1.70399 |
| `annot-foreverdb-c739c0ab.sqlite` | 50.79 | 35 | ForeverDB community annotation layer |
| `annot-cjber-2026-12-22.sqlite` | 1.20 | 15 | CJBer annotation layer; `import_meta`: source_commit `feecf5ed…`, source_build 1.60.1.71542 |
| `rare-annotation-c739c0ab.sqlite` | 1.06 | 3 | rare-spawn annotation layer |
| `diff-forever-1601-71619-vs-era-1159.sqlite` | 16.53 | 5 | cross-product diff |
| `diff-forever-1601-vs-era-1159.sqlite` | 16.53 | 5 | cross-product diff (prior) |

Two facts that matter for the design question: **[E]**
1. Only the three client exports carry a `_meta` table (key/value); the Oracle carries `oracle_meta` (key/value + `rules_version` + `inputs_json` + `chosen_counts_json` + `conflict_counts_json`); the world/annot layers carry `import_meta` with a **different column shape** (`key, value, source, source_version, source_commit, target_build, retrieved_at`). Every layer is pinned — but in four different conventions, and the server reads only the client export's `_meta` systematically (`schema.meta`).
2. Four Oracle generations exist side by side (v1 ×2, v1.3, v1.4) plus two diff snapshots and two QuestieDB versions in the same directory; nothing in the filenames or paths prevents wiring a stale generation, and the server has no startup check that `oracle_db` rules version matches the deployed code.

### 1.5 How provenance and build pins are served

- `manifest.py` `build_manifest()` (lines 78–164) is the canonical served manifest: `code` (`resolve_code_sha`: `NOTTHOTT_CODE_SHA` env or `git rev-parse HEAD`; explicit `unknown` on failure), `build` (`version`, `build_key`, `locale`, `source`), `hotfix` (`status`, `dbcache_sha256`, per-action `entries`, `entries_total`), `tool` (`forever-db` version, `defs_origin`, `defs_wowdbdefs_commit`, `defs_sha256`), `export`, `tables`, `layers` map (`client/api/world/derived`, plus `oracle` when wired), `gaps` counts. **[E]**
- `schema.py`: `LAYERS = ("client","api","world","derived")`, `AVAILABILITY = ("available","partial","not_available","stale","conflicting")` (lines 15–16); `_base()` stamps build/hotfix/exported_at/layers on every record; `_prov()` stamps layer/source/build/locale/tool per field; per-entity read models (`item`, `spell`, `quest`, `npc`, `object`, `dungeon`, `item_set`, plus `oracle_*` variants). **[E]**
- `ORACLE.md` is the Oracle spec: rules live in `oracle.py` as `ORACLE_RULES_VERSION = "1.4"`; every change bumps the version and appends to `ORACLE.md` §History (v1 → v1.1 API tier 0 → v1.2 spell tooltips → v1.3 held-data → v1.4 zone levels). Outputs: synthesised rows with per-field `*_src`, `oracle_conflicts` ledger, `oracle_meta` (rules version, input pins + sha256, per-field chosen/conflict counts). Same inputs + same rules = byte-identical logical output. **[E]**
- Honest-empty semantics: `schema._clean`, `_not_found`, `_is_placeholder_text` and per-layer `status` tokens; ORACLE history records the placeholder-text presentation guard. **[E]**

### 1.6 Release and deploy chain

- `scripts/land.sh`: takes `<topic> <sha>...`, fetches `origin/main`, creates a throwaway worktree, cherry-picks each SHA (`--empty=drop`), pushes `HEAD:refs/heads/land/<topic>`, opens/refreshes a PR, polls CI (`POLL_SECS=15`, `POLL_MAX=40`) until `CLEAN` with checks, squash-merges, deletes the branch, prints the merge SHA and the next command `deploy.sh <MERGED>`. On conflict it aborts the cherry-pick and pushes nothing. **[E]**
- `/home/ian/notthott-serve/deploy.sh`: `git checkout --detach <SHA>` in the dedicated deploy worktree, writes `deploy.commit`, `systemctl --user restart notthott-serve.service`, waits up to 30 s for `/api/v1/manifest`, then smoke-checks 7 routes + the world block in `/api/v1/quests/5` + a LAN-IP leak check. **[E]**
- `/home/ian/notthott-serve/check-sha.sh`: compares `deploy.commit` against a target SHA (default `origin/main`) and the live `https://notthott.weedlun.me` HTTP 200 + `/api/v1/manifest` `code.sha`; prints `verdict MATCH|MISMATCH|UNKNOWN`. Current `deploy.commit` = `90ec2f0b…` (main HEAD). **[E]**

### 1.7 The architectural problem, in one measured sentence

> **At `90ec2f0`, one 1,163-line `_handle_get` if-chain holds 34 page/API route branches over 11 store/dir paths stamped onto the handler from 11 `cli.py` flags, while the 17 private SQLite files it can point at pin themselves in four incompatible meta conventions and the Oracle derived store already exists as the one-voice layer — so every new surface edits the same function, every new source adds another flag, and no startup check proves which generation is wired.** **[E for each clause]**

---

## 2. The comparable set — verified repos and what was read

All 17 repos were re-verified with `gh api repos/<full_name>` and `gh api repos/<full_name>/commits/<branch>` on 2026-12-23; **the default-branch head equalled the sha read for every repo (0 drift)**. Every cited path was checked against the recursive tree at that sha; the only missing path was `data/schemas` in `osrsbox-db`, which is a git submodule (`osrsbox/schemas`) — not a defect. No extra repos were added from search: four `gh api -X GET search/repositories` queries (`wow database site language:php`, `game data reference website open source`, `final fantasy xiv database site`, `path of exile database site`) returned no relevant, verifiable successor; the operator-verified candidate list is the survey.

| # | full_name | cat | default branch | sha read (full) | lang | license (GitHub SPDX) | ★ |
|---|---|---|---|---:|---|---|---:|
| 1 | `PokeAPI/pokeapi` | 1 | master | `acf7a9d3a061c6865648e8dc6ce970ae664962fc` | Python | BSD-3-Clause | 5,528 |
| 2 | `PokeAPI/pokeapi.co` | 1 | master | `6df83eb90d42a796cdbfb1e765ba000c8c499fa6` | Astro | BSD-3-Clause | 159 |
| 3 | `osrsbox/osrsbox-db` | 2 | master | `dae12e3400add0c71465f07a334f9d8f86bebce8` | Python | GPL-3.0 | 245 |
| 4 | `osrsbox/osrsbox-api` | 2 | master | `460b1f516e9c0dd608e73562ec3b6253987797b9` | HTML | GPL-3.0 | 45 |
| 5 | `mtgjson/mtgjson` | 3 | master | `525c3deb1c8fd692fb339fc47c49851f9efd1aba` | Python | MIT | 488 |
| 6 | `open5e/open5e-api` | 4 | **staging** | `50dbe59810ddfeed79b74ee8b434f57202f09ef5` | Python | NOASSERTION (Modified MIT) | 224 |
| 7 | `open5e/open5e` | 4 | **staging** | `f50eda074ca0a8b1ea0b23169b75fb1fe33a3ef1` | TypeScript | NOASSERTION (Modified MIT) | 462 |
| 8 | `odota/core` | 5 | master | `9f81d563749e9d185e80127a6759bc84c3c46f7e` | TypeScript | MIT | 1,646 |
| 9 | `odota/web` | 5 | master | `59a2b3dfa330e241e0dad989c99df8989c306d33` | TypeScript | MIT | 1,197 |
| 10 | `CommunityDragon/cdragon-rs` | 6 | master | `45e4db9c9748e316b5b94d3c1f31a587cb9fa210` | Rust | **null at repo API; crates say `MIT OR Apache-2.0`** | 12 |
| 11 | `CommunityDragon/HexDocs` | 6 | master | `cc074b89d7d99767b02e00b2b52ea38205a92322` | (Markdown) | NOASSERTION (README: CC-BY-SA-4.0) | 8 |
| 12 | `wowdev/WoWDBDefs` | 6 | master | `38c829a272f245032b887da6efa12bd7ef9d4173` | C# | NOASSERTION (split: CC BY-SA 4.0 data / BSD-3-Clause code) | 349 |
| 13 | `wowemulation-dev/cascette-rs` | 6 | main | `5ee61938494e0f7781e2f09e7b70b9d43db503af` | Rust | **Apache-2.0** (not "no-license") | 24 |
| 14 | `wowemulation-dev/cascette-py` | 6 | main | `5dcb29b7e08072198f7febeb40e334332a5cc8d1` | Python | Apache-2.0 | 9 |
| 15 | `Sarjuuk/aowow` | 7 | master | `a7b131aa11def362217974aa9ae32e2d7c2306eb` | PHP | null (README: non-commercial) | 233 |
| 16 | `mangostools/aowow` | 7 | develop | `24e1fac367a6485e97bd85ccf62c1919ac242bae` | PHP | NOASSERTION (file headers: GPL v3) | 26 |
| 17 | `xivapi/xivapi.com` | 7 | master | `6dc0842073ada6e2066f8cf44d6e10a47a6e842e` | PHP | MIT (LICENSE) — `composer.json` says `proprietary` | 154 |

Coverage: **all seven categories** (1–7), with **11 non-WoW repos** in categories 1–5 (+ cdragon-rs/HexDocs in category 6) and 3 WoW-domain repos in category 7.

### 2.1 Category 1 — Game-data reference API + versioned source data: `PokeAPI/pokeapi`, `PokeAPI/pokeapi.co`

Paths read (`acf7a9d3`): `data/v2/build.py`, `data/v2/utils/helpers.py`, `data/v2/utils/media.py`, `pokemon_v2/urls.py`, `pokemon_v2/api.py`, `pokemon_v2/models.py`, `pokemon_v2/serializers.py`, `config/settings.py`, `Makefile`, `.github/workflows/release.yml`, `.gitmodules`, `openapi.yml`; `pokeapi.co@6df83eb9`: `astro.config.mjs`, `src/utils/openapi-schema.mjs`, `src/content/docs/v2/index.mdx`, `package.json`, `LICENSE.rst`.

- **Pipeline = source data in git → one build script wipes and rewrites the DB.** `data/v2/build.py` docstring: *"Each time the build script is run it will iterate over each table in the database, wipe it and rewrite each row using the data found in data/v2/csv."* `data/v2/csv/` holds **188 files**; the whole `data/v2/` tree is 195 entries. **[E]**
- **Route registration = central DRF router, 50 registrations.** `pokemon_v2/urls.py`: `router = PokeAPIRouter()` then **50** `router.register(r"…", …Resource)` lines; `urlpatterns` = `path("api/v2/meta/", PokeapiMetaView.as_view())`, `path("api/v2/", include(router.urls))`, one `re_path` for encounters. A new entity touches model + serializer + viewset + one register line + serializer file (`models.py`, `serializers.py`, `api.py` — 222 model classes, 238 serializer classes, 61 viewsets per the tree/sizes). **[E]**
- **Data store = one Postgres DB + Redis cache.** `config/settings.py:107–117` defines a single `default` database `pokeapi_co_db`; `CACHES` uses `django_redis`. **[E]**
- **Build pin surfaced by API.** `pokemon_v2/api.py:1162–1193` `PokeapiMetaView` shells `git rev-parse HEAD`, `git log -1 --format=%ct`, `git tag --points-at HEAD` and returns `deploy_date`, `hash`, `tag` at `/api/v2/meta/`. **[E]**
- **Release = dump DB + publish as a rolling prerelease.** `.github/workflows/release.yml` dumps PG (`pokeapi.pgdump`) and generates SQLite (`db.sqlite3`), then publishes both under `tag_name: master-branch` (and draft semver tags). **[E]**
- **Assets are git submodules + a remote manifest.** `.gitmodules` pins `data/v2/sprites` → `PokeAPI/sprites` and `data/v2/cries` → `PokeAPI/cries`; `data/v2/utils/media.py` defaults to `raw.githubusercontent.com/PokeAPI/sprites/master/sprites/` and a `sprites/manifest.json.gz`. **[E]**
- **Docs site (`pokeapi.co`) consumes the API schema un-pinned at build time.** `astro.config.mjs:105` fetches `https://raw.githubusercontent.com/PokeAPI/pokeapi/master/openapi.yml` (branch `master`, not a tag/sha); response examples are fetched live at build. **[E]**
- License: BSD-3-Clause code; README carries Nintendo trademark notice; sprites/cries are Pokémon Company IP (CC0 per `PokeAPI/sprites` LICENCE.txt per the child survey). **[E]**

### 2.2 Category 2 — Client-data extraction → per-entity builders → schemas: `osrsbox/osrsbox-db`, `osrsbox/osrsbox-api`

Paths read (`dae12e34`): `builders/items/builder.py`, `builders/monsters/build_monster.py`, `scripts/update/{1_project,2_cache,3_data,4_builders_test,5_builders_run,6_update}.sh`, `scripts/update/update_json_files.py`, `.gitmodules`, `README.md`; `osrsbox-api@460b1f51`: `eve/settings.py`, `eve/run.py`, `eve/scripts/mongo_insert_osrsbox.py`, `update.sh`, `nginx/conf.d/app.conf`.

- **Pipeline is a numbered sequence of scripts, not a framework.** `scripts/update/` has 6 ordered steps (`1_project.sh` … `6_update.sh`) plus `update_json_files.py`. `5_builders_run.sh`: `rm $odb/docs/items-json/*` → `cd builders/items; python3 builder.py --export=True`, then monsters. **[E]**
- **Per-entity builders own validation and export.** `builders/items/builder.py` loads `schema-items.json` from the **submodule** `data/schemas` (`osrsbox/schemas`), validates/parses, and calls `export_item_to_json()` when `--export` is set. `.gitmodules` also pins `osrs-cache` and `osrs-flatcache` (`abextm`). **[E]**
- **Serving = static files in the repo under `docs/`** ("Static JSON API"): `items-complete.json`, `items-json/` (20K+ files), `monsters-json/` (2.5K+), summary files, served at `https://www.osrsbox.com/osrsbox-db/` — bulk single-entity JSON is the serving layer. **[E]**
- **REST API is a separate thin app over the same data**: `osrsbox-api` is Python-Eve (Flask) with a central `DOMAIN` resource registry in `eve/settings.py`, one MongoDB, and an nginx cache; `update.sh` re-seeds Mongo from the PyPI package. **[E per child survey; files verified to exist]**
- License: GPL-3.0 code; README records wiki-sourced content under CC BY-NC-SA 3.0. **[E]**

### 2.3 Category 3 — Documented versioned data-product pipeline: `mtgjson/mtgjson`

Paths read (`525c3deb`): `docs/contributing.md`, `docs/pipeline-core.md`, `docs/pipeline-context.md`, `docs/assembly-output.md`, `docs/models.md`, `docs/global-cache.md`, `docs/documentation.md`, `docs/subprocess-isolation.md`, `mtgjson5/__main__.py`, `mtgjson5/mtgjson_config.py`, `mtgjson5/pipeline/validation.py`, `mtgjson5/utils.py`, `mtgjson5/models/schemas.py`, `mtgjson5/consts/outputs.py`, `mtgjson5/build/writer.py`, `pyproject.toml`.

- **The repo documents where a change goes, with a file count per change.** `docs/contributing.md:39–56`: a new external data source touches 5 places (`providers/{name}/provider.py`, `data/cache.py`, `data/context.py`, a stage module under `pipeline/stages/` + `pipeline/core.py`); a new card field touches 3–4 (`pipeline/expressions.py` if vectorised, a stage function, `models/cards.py`, optional `models/submodels.py`); an output-format change touches `build/assemble.py`, `build/serializers.py`, `models/base.py`. **[E]**
- **No HTTP router — the product is the build CLI plus static files.** `mtgjson5/arg_parser.py` defines flags and `__main__.py` `dispatcher()` orchestrates: GlobalCache load → PipelineContext → stage transforms → assembly → exports/prices subprocesses → compress → hashes → `generate_build_manifest()` → optional S3 upload. **[E per child survey + docs/pipeline-core.md]**
- **Nine stage modules under `mtgjson5/pipeline/stages/`** (`explode.py`, `basic_fields.py`, `legalities.py`, `identifiers.py`, `relationships.py`, `derived.py`, `signatures.py`, `metadata.py`, `output.py`) coordinated by `core.py` (`docs/pipeline-core.md:4–54`). **[E]**
- **Derived store = GlobalCache (Polars LazyFrames, disk cache) + parquet intermediates; outputs are versioned JSON/SQLite/CSV/Parquet/DBs.**
- **Version is data:** `mtgjson5/mtgjson_config.py:63–72` builds `mtgjson_version` from `[MTGJSON] version` + `+YYYYMMDD` (fallback `5.X.X+date`) and sets `output_path = …/mtgjson_build_{version}`; docs record the public namespace `https://mtgjson.com/api/v5`. **[E]**
- **Per-file sidecars and a build manifest carry content hashes** (`FILENAME.sha256`; `BuildManifest.json` with `size_bytes`, `sha256`, `content_sha256`, `content_changed_on`) so clients poll `Meta.json` and fetch only changed files; daily full rebuild; upload via S3 handler with `CacheControl`. **[E per child survey; `utils.py` path verified]**
- License: MIT. **[E]**

### 2.4 Category 4 — Wiki/reference site + versioned API + cache: `open5e/open5e-api`, `open5e/open5e`

Paths read (`50dbe598`, default branch `staging`): `server/urls.py`, `api_v2/urls.py`, `server/settings.py`, `api_v2/models/document.py`, `api_v2/management/commands/import.py`, `docs/v2/data.md`, `api/{urls,views,serializers,models}`, `api_v2/views/*`; `open5e@f50eda07`: `nuxt.config.ts`, `app/composables/api.ts`, `app/composables/useFindOne.ts`, `app/pages/monsters/index.vue`, `package.json`.

- **Versioned namespaces are separate Django apps mounted centrally.** `server/urls.py` imports `api.urls` (v1), `api_v2.urls` (v2), `search.urls` and does `urlpatterns += v1_urls.urlpatterns; += v2_urls.urlpatterns; += search_urls.urlpatterns`; legacy unversioned `(monsters|spells)/…` 301-redirects to `/v1/…`; `/schema/` is drf-spectacular and `/health` is a dedicated view. **[E]**
- **Routers per app.** `api_v2/urls.py` has **33** `router.register(...)` calls (items, magicitems, documents, creatures, spells, classes, …) then `path('v2/', include(router.urls))` and `path('v2/enums/', views.get_enums)`. **[E]**
- **One serving DB (SQLite WAL) + a file-based response cache directory.** `server/settings.py:137–160`: `default` = `sqlite3` at `BASE_DIR/db.sqlite3` with WAL pragmas; `CACHES.default` = `django.core.cache.backends.filebased.FileBasedCache` at `BASE_DIR/api-cache`. **[E]**
- **Source of truth = versioned JSON fixtures in the repo.** `data/` has `raw_sources` (41 entries), `v1` (88), `v2` (241); `api_v2/management/commands/import.py` loads fixtures recursively (`glob.glob(options['dir'] + '/**/*.json', recursive=True)`) via Django serializers; `docs/v2/data.md` documents the `License.json` / `Publisher.json` / `Document.json` hierarchy. **[E]**
- **Front end is Nuxt 4 SSR consuming the API live.** `app/composables/api.ts` centralises `API_ENDPOINTS`; `nuxt.config.ts` sets runtime config; pages are file-based; per child survey SSR uses vue-query dehydrate/hydrate. Default branch for both repos is `staging` (not `main`). **[E]**
- License: Modified MIT (GitHub NOASSERTION) — excludes bundled images (CC BY-NC 4.0) and third-party SRD/OGL text; per-document licenses modelled in `data/v2/License.json` (`cc-by-40`, `ogl-10a`, `cc0`). **[E per child survey; LICENSE.md verified present]**

### 2.5 Category 5 — Service-separated data platform: `odota/core`, `odota/web`

Paths read (`9f81d563`): `config.ts`, `ecosystem.config.js`, `index.ts`, `package.json`, `svc/api/api.ts`, `svc/api/spec.ts`, `svc/api/requests/playerParams.ts`, `svc/web.ts`, `svc/parser.ts`, `svc/retriever.ts`, `svc/store/db.ts`, `svc/util/registry.ts`, `sql/create_tables.sql`, `dev/deploy.sh`, `dev/backend.sh`; `odota/web@59a2b3df`: `package.json`, `vite.config.ts`, `index.html`, `src/index.tsx`, `src/components/App/App.tsx`, `src/actions/action.ts`.

- **Services are separate processes chosen by role.** `ecosystem.config.js` lists ~20 PM2 apps (`web`, `retriever`, `parser`, `inserter`, `fullhistory`, `mmr`, `counts`, `cosmetics`, `scanner`, …); `index.ts` imports `./svc/${ROLE}.ts`; `svc/` holds 128 blobs, `svc/api/` 55. **[E]**
- **Routes are registered by iterating a declarative spec.** `svc/api/api.ts` imports `spec from "./spec.ts"` and lines 88–90 do `Object.keys(spec.paths).forEach(path => Object.keys(spec.paths[path]).forEach(verb => { const { route, func } = spec.paths[path][verb]; … }))`. `svc/api/spec.ts` is 89,051 bytes; every entry carries `route` (string) and `func` (handler) and the spec object doubles as the OpenAPI document. `svc/web.ts` mounts `app.use("/api", api)`. **[E]**
- **Store is heterogeneous by design and env-selected.** `config.ts:30–35` defaults: `POSTGRES_URL`, `READONLY_POSTGRES_URL`, `REDIS_URL`, `CLICKHOUSE_URL`; `ARCHIVE_S3_*` buckets for blobs; DDL in `sql/create_tables.sql`. No Cassandra in the current tree. **[E]**
- **UI is a client-rendered React/Vite SPA** (`odota/web`): `index.html` empty `#root` + `<noscript>Enable JavaScript to run this app.`; `vite.config.ts`; routes declared in `App.tsx`; API host via `VITE_API_HOST` (default `https://api.opendota.com`). No SSR parity. **[E per child survey + files verified]**
- Deploy: GitHub Actions builds/tests via docker compose and pushes `odota/core:latest`/`odota/retriever:latest`; `dev/deploy.sh` recreates GCE instances. **[E per child survey]**
- License: MIT both. **[E]**

### 2.6 Category 6 — Versioned client-asset exports / schema-as-data / patch pinning

**`wowdev/WoWDBDefs`** (`38c829a2`, C#, NOASSERTION, 349★, 1,815 blobs) — paths read: `README.md`, `LICENSE.md`, `manifest.json`, `meta/README.md`, `definitions/Spell.dbd`, `code/Python/dbd.py`.
- Schema as data: **1,351 files** under `definitions/*.dbd`; `Spell.dbd` starts with `COLUMNS` (typed columns incl. `int<SpellMisc::ID> MiscID` foreign keys), then `BUILD …` lines and `LAYOUT <hash>` blocks. `Spell.dbd` contains the line `BUILD 1.60.1.69876, …, 1.60.1.71542, 1.60.1.71619` and `BUILD 1.60.2.71347, 1.60.2.71567` — our pinned builds are literally in the schema file. **[E]**
- Version pinning lives in the schema data (exact builds or `min-max` ranges) and in `manifest.json` (tableName → tableHash → db2FileDataID/dbcFileDataID); `meta/` has 191 flag files and 172 enum files mapped via `extra/mapping.dbdm` with optional `(BUILD …)` conditions. **[E]**
- `README.md`: definitions for *"all World of Warcraft builds between 7.3.5.26654 and current"*; `code/Python/dbd.py` parses the format (`.columns[]`, `.definitions[]`, `.builds[]`, `.layouts[]`). **[E]**
- License split: data (definitions, schlumpf, analytics) CC BY-SA 4.0; code (code, exedumper) BSD-3-Clause. **[E]**

**`wowemulation-dev/cascette-rs`** (`5ee61938`, Rust, Apache-2.0, 24★, 627 blobs) — paths read: `README.md`, `Cargo.toml`, `docs/src/products.md`, `docs/src/README.md`, plus crate listing.
- A 13-crate workspace (`cascette-agent`, `-cache`, `-client-storage`, `-containerless`, `-crypto`, `-formats`, `-import`, `-installation`, `-maintenance`, `-metadata`, `-proto`, `-protocol`, `-ribbit`). **[E]**
- **Product/build namespace discipline is documented as data**: `docs/src/products.md` tables product codes → family → subfolder; row `wowf | World of Warcraft: Forever | _forever_ | Uses retail Wow.exe client`, alongside `wow_classic_era` (`_classic_era_`), `wow`, etc.; all WoW codes share CDN path `tpr/wow`. NGDP/TACT/CASC formats split into separate crates; build info fetched from Blizzard CDN endpoints at runtime. **[E]**
- `cascette-py` (`5dcb29b7`, Apache-2.0, 9★): `cascette_tools/{core,formats,database,commands,crypto,proto}` — same domain split in Python. **[E from tree]**

**`CommunityDragon/cdragon-rs`** (`45e4db9c`, Rust, repo API license null, 12★, 70 blobs) — paths read: `Cargo.toml`, `cdragon-cdn/src/lib.rs`, `cdragon/src/main.rs`, `cdragon-binviewer/README.md`, `cdragon-binviewer/src/settings.rs`.
- Root `Cargo.toml` lists 9 workspace members (`cdragon`, `cdragon-cdn`, `cdragon-prop`, `cdragon-rman`, `cdragon-rst`, `cdragon-utils`, `cdragon-wad`, `cdragon-binviewer`, `cdragon-binviewer-tools`); every crate declares `license = "MIT OR Apache-2.0"` (repo API shows none). **[E]**
- No data tree in the repo: tooling fetches Riot CDN releases and operates on local data; `cdragon-binviewer/README.md`: *"The app needs access to: bin files themselves; an `entries.db` file, generated by `cdragon-binviewer-tools`; (optional) exported image files"* — explicit generated sidecar index + separate asset dir, online at `raw.communitydragon.org/binviewer/`. **[E]**
- `CommunityDragon/HexDocs` (`cc074b89`, archived, 8★): markdown-only docs tree whose folder paths mirror site URLs (`lol/riotapi/…`); README states CC-BY-SA-4.0 excluding Riot IP; GitHub reports NOASSERTION. **[E per child survey; README verified]**

### 2.7 Category 7 — Direct WoW-domain analogues

**`Sarjuuk/aowow`** (`a7b131aa`, PHP, repo license null, 233★, 3,682 blobs) — paths read: `index.php`, `.htaccess`, `includes/kernel.php`, `includes/database.php`, `includes/cfg.class.php`, `includes/defines.php`, `includes/locale.class.php`, `endpoints/item/item.php`, `endpoints/items/items.php`, `includes/dbtypes/item.class.php`, `setup/setup.php`, `setup/sql/01-db_structure.sql`, `setup/sql/02-db_initial_data.sql`.
- **One file per endpoint, grouped by surface directory.** `endpoints/` has **96** surface dirs (`account`, `admin`, `item`, `items`, `quest`, `quests`, `npc`, `zone`, `search`, `comment`, …) with one PHP file per page (`endpoints/item/item.php`) plus variants (`item_xml.php`, `item_json.php`). Dispatch is a single require in `index.php:79–83`: `if (file_exists('endpoints/'.$pageCall.'/'.$file.'.php') && $pageCall != $file) { require_once …; $class = …Response; }`, chosen by query-string key and a mod map (`json`→`Json`, `xml`→`Xml`, `rss`→`Rss`, default→`Base`). **[E]**
- **Named DB connections per role, including per-realm characters**: `includes/kernel.php` loads `config/config.php` (`DB_AOWOW`, `DB_WORLD`, `DB_AUTH`, `DB_CHARACTERS.$realm`); `includes/database.php` wraps them (`Characters(int $realmId)`, `Auth()`, `World()`, `Aowow()`); config is itself DB-backed (`Cfg::load()` reads a `::config` table). **[E per child survey; `kernel.php`/`database.php` downloaded]**
- **Schema is timestamped SQL migrations + a build/version row**: `setup/sql/01-db_structure.sql` (`aowow_dbversion(date, part, sql, build)`), `setup/sql/updates/<unixtime>_<nn>.sql`, applied by `setup/tools/clisetup/update.us.php`; build pinned in `includes/defines.php` (`WOW_BUILD 12340`). **[E per child survey]**
- **No API/SSR parity abstraction**: HTML `TemplateResponse`, JSON `JsonResponse`, XML `TextResponse` are separate hand-written endpoint files. **[E]**
- License: none on GitHub; README says not for commercial use. **[E]**

**`mangostools/aowow`** (`24e1fac3`, PHP, NOASSERTION, 26★, 12,244 blobs — naive baseline) — paths read: `index.php`, `item.php`, `ajax.php`, `configs/config.php.in`, `includes/db.php`, `includes/kernel.php`, `includes/allitems.php`, `includes/allquests.php`, `LICENSE.mdown`, `sql/aowow.sql`.
- Flat root PHP pages (`item.php`, `items.php`, `spell.php`, `quest.php`, `faction.php`, `ajax.php`, …) with `index.php` a `switch ($razdel)` over query string that `include`s them; `item.php` requires 7 `includes/all*.php` helper files and runs SQL inline (`drop('?_creature_loot_template', …)`, `FROM ?_aowow_factiontemplate …`). No per-surface module boundary, no routing table, no schema versions. **[E]**
- One config file with three DBs (`world`, `realmd`, `aowow`) and a single 6.9 MB SQL dump (`sql/aowow.sql`). **[E]**
- License: GPL v3 headers in files; GitHub NOASSERTION. **[E]**

**`xivapi/xivapi.com`** (`6dc08420`, PHP/Symfony, MIT, 154★, 1,525 blobs) — paths read: `config/routes.yaml`, `config/routes/annotations.yaml`, `config/packages/{routing,doctrine,twig,framework}.yaml`, `src/Controller/{XivGameContentController,SearchController,TooltipsController}.php`, `src/Service/SaintCoinach/SaintCoinach.php`, `src/Service/Content/GameData.php`, `src/Command/GameData/{ProductionDeploymentCommand,SaintCoinachDownloadCommand,SaintCoinachJsonCacheCommand,SaintCoinachRedisCommand,UpdatePatchCommand}.php`, `src/Service/GamePatch/Patch.php`, `templates/base.html.twig`, `composer.json`, `LICENSE`.
- **Route registration = Symfony annotation routing over 16 controllers.** `config/routes/annotations.yaml`: `controllers: resource: ../../src/Controller/ type: annotation`; `config/routes.yaml` is empty/commented. `XivGameContentController` declares `@Route("/{contentName}/{contentId}")` etc.; adding a content type is mostly a controller method plus a Redis `content` entry (`GameData::validate` checks the `content` list). **[E]**
- **Closest single-analogue pipeline: SaintCoinach → JSON cache → Redis → API.** `SaintCoinachRedisCommand` writes `xiv_<content>_<id>`, `ids_<content>`, `connections_<target>`, `schema_<content>` with `REDIS_DURATION = 60*60*24*365*10` (10-year TTL, line 29); `ProductionDeploymentCommand` copies only allowed prefixes (`xiv`, `xiv2`, `xiv_korean`, `xiv_chinese`, `ids`, …, `schema`) into `RedisConstants::PROD` (lines 57–88); `GameData::one()` reads `Redis::Cache()->get("xiv_{$contentName}_{$contentId}")` and `schema()` reads `schema_{$contentName}`; search uses Elasticsearch. **[E]**
- **Build pin = the extracted SaintCoinach version directory + a `patchlist.json`**; `SaintCoinach::download()` resolves the latest release and writes `Definitions/*.json` + `game.ver` into `data/SaintCoinach.Cmd/ex.json`. **[E per child survey]**
- **SSR ≠ game-data parity**: Twig templates serve the small human pages (home/docs/account/search), while the game-data surface is JSON-only; static assets live under `public/` (`cj`, `c`, `img-misc`, `ui`). **[E per child survey + template/composer verified]**
- License note: `LICENSE` is MIT, `composer.json` says `"license": "proprietary"` — a repository inconsistency worth recording, not resolving. **[E]**

---

## 3. Comparison matrix

Cells are terse; the evidence is §2 (paths + §2 sha) and the recurrence analysis in §4. "not observable" means the repo did not expose the fact in what was read.

### 3.1 Columns (0) category, (a) routing/module boundary, (b) route registration, (c) data-source organisation, (d) schema/definition management, (e) build/version pinning & namespace separation

| Row (cat) | (a) where a new surface goes / files touched | (b) how a handler is registered | (c) data-source organisation | (d) schema/definition management | (e) build/version pinning + namespaces |
|---|---|---|---|---|---|
| **PokeAPI/pokeapi** (1) | 1 Django app; new entity = CSV + model + build fn + serializer + viewset + router line + migration (~6 files, 3 large monolith files) | central DRF `DefaultRouter`: 50 `router.register` lines; `include(router.urls)` at `/api/v2/` | one Postgres `pokeapi_co_db` + Redis cache; 188 CSV source files → `build_all()` wipes+rewrites | Django models + committed migrations; OpenAPI generated from annotations into checked-in `openapi.yml` | `/api/v2/meta/` returns git hash/tag/deploy_date; semver tags + rolling `master-branch` prerelease |
| **PokeAPI/pokeapi.co** (1) | Astro docs site: content pages + OpenAPI-driven resource sections | static build; no API server | build-time fetch of `pokeapi/master/openapi.yml` + live examples | inherits API repo schema (un-pinned branch) | **unpinned** (`master` raw URL) |
| **osrsbox/osrsbox-db** (2) | per-entity builder dir `builders/{items,monsters}/`; add a builder dir + 6-step script entry | no router (file/JSON dataset); builders export JSON per entity | private cache dumps (submodules) → builders → `docs/*-json/*.json` static files; no DB | Cerberus schemas in external `osrsbox/schemas` submodule | package semver; no data-release tags observed; README says "updated after every weekly game update" |
| **osrsbox/osrsbox-api** (2) | Eve `DOMAIN` resource dict in `eve/settings.py` (central registry, declarative) | Eve/F flask central `DOMAIN` registry + resource filters; one Mongo DB | separate thin API over same data; MongoDB seeded from package; nginx cache | schemas reused from `osrsbox/schemas` | inherits osrsbox package version; unpinned dependency |
| **mtgjson/mtgjson** (3) | documented 3–5 file touch set (provider / stage / model / output) — `docs/contributing.md` | no HTTP router — CLI `arg_parser.py` + `dispatcher()` wiring per stage | GlobalCache of 30+ provider LazyFrames → parquet intermediates → JSON/SQLite/CSV/Parquet/DBs | Pydantic v2 models → polars schema; `pipeline/validation.py` stage-boundary validation; golden fixtures | version `[MTGJSON] version + YYYYMMDD`; `mtgjson_build_<ver>`; `/api/v5` CDN namespace; `BuildManifest` content hashes |
| **open5e/open5e-api** (4) | per-version Django app (`api`, `api_v2`, `search`); new entity = model + serializer + viewset + one `router.register` | DRF routers per app mounted in `server/urls.py`; 33 registers in `api_v2`; `/v1/` vs `/v2/` prefixes; legacy 301 | single SQLite DB (WAL) loaded from versioned JSON fixtures (`data/v1`, `data/v2`, `raw_sources`); file cache `api-cache` | Django models + `api_v2/migrations` (114 files); drf-spectacular `/schema/` | `v1` vs `v2` app namespace; `/health` + build info; staging default branch; release workflow |
| **open5e/open5e** (4) | Nuxt file-based pages/composables in `app/` | Nuxt file-based routing; consumes `API_ENDPOINTS` | no local data — live API via runtime `API_URL` | OpenAPI-derived TS types (child survey) | runtime config; same staging branch |
| **odota/core** (5) | one service file/dir per role (`svc/<role>.ts`, `svc/api/**`); new endpoint = `spec.ts` + `responses/*` (+ optional `requests/*`) | `svc/api/api.ts` iterates `spec.paths` and registers Express routes from each `{route, func}` | env-selected Postgres (read replica) + Redis + ClickHouse + S3 archive; DDL `sql/create_tables.sql` | response schemas live in `spec.ts` OpenAPI object; `sql/migrations.sql` | match schema/version + patch id from `dotaconstants`; no single build pin endpoint observable |
| **odota/web** (5) | React page dirs + `App.tsx` routes + Redux action | React Router declarations | no data — calls `VITE_API_HOST` API | inherits API types | CI publishes `release` branch |
| **cdragon-rs** (6) | one crate per format/concern (9 workspace members); new format = new crate | CLI subcommands (`cmd_*.rs`, clap) + library; binviewer static site, no API router | no data in repo; tooling fetches Riot CDN into local data; `CDRAGON_DATA` points at a separate Data repo | format definitions in code (`cdragon-prop` etc.); `entries.db` sidecar index | release/build fetched dynamically from Riot endpoints; per-crate `MIT OR Apache-2.0` |
| **HexDocs** (6) | markdown dir mirrors URL path | static docs, archived | none | markdown front matter | no tags/versioned dirs |
| **WoWDBDefs** (6) | one `.dbd` per DB2 (1,351 files) + `meta/{flags,enums}` | none (data repo; parsers in `code/`) | none — schema data only; `manifest.json` maps hash→name→FDID | **schema-as-data**: `COLUMNS`/`LAYOUT`/`BUILD` per table; meta mapping with build conditions | exact build lists/ranges inside each `.dbd` (incl. 1.60.1.71619); license split data/code |
| **cascette-rs / -py** (6) | one crate/module per NGDP concern; docs tree | CLI/library; no site | product/build discovery via Blizzard CDN; no bundled data | format parsers in code; product table documented as data | product families/tags/folders documented (`wowf` → `_forever_`, `wow_classic_era` → `_classic_era_`) |
| **Sarjuuk/aowow** (7) | `endpoints/<surface>/<page>.php` (96 surface dirs) + `includes/dbtypes/<entity>.class.php` | one file per endpoint; `index.php` requires file by query-string pageCall + response-mod map | multiple named DB connections: `DB_AOWOW`, `DB_WORLD`, `DB_AUTH`, `DB_CHARACTERS.<realm>`; DB-backed config | SQL migration files + `aowow_dbversion` row; 27 entity type classes | `WOW_BUILD` define (12340); locale columns/enum; no runtime build-pin API observed |
| **mangostools/aowow** (7) | flat root PHP page + `includes/all*.php` | `index.php` switch includes page; no registry | three MySQL DBs (world/realmd/aowow) configured in one file; one SQL dump | one 6.9 MB dump + index files; no versioning | none observed |
| **xivapi/xivapi.com** (7) | Symfony controller (16) + command; new content type = controller method + Redis `content` entry | annotation routing (`routes/annotations.yaml` → `src/Controller/`) | SaintCoinach CSVs → JSON cache → Redis (prefixed keys) → API; Elasticsearch for search; MySQL for app entities | Doctrine entities/migrations for app; game schema stored in Redis as `schema_<content>` | SaintCoinach version dir + `patchlist.json`; keys prefixed `xiv_`, `xiv2_`, …; prod copy of allowed prefixes |
| **US (notthott)** | one `_handle_get` if-chain; new surface = edit 1,163-line function (+ `schema.py`, template, `openapi.yaml/json`, tests) | central inline `if path` chain (38 tests → 34 routes) | 17 private SQLite files; server wires up to 11 store/dir paths from 11 CLI flags; Oracle v1.4 is a derived store, but 8+ other DBs are read ad hoc per handler | `schema.py` per-entity read models; `ORACLE.md` rules version 1.4; 4 incompatible meta-table conventions across DBs | client `_meta` (build/key/locale/source/dbcache); served manifest `code.sha`; 4 oracle generations + 2 diff snapshots co-located with no startup check |

### 3.2 Columns (f) SSR / JS-off + API parity, (g) asset sidecars, (h) data release / re-pin deploy, (i) license + learn / not-copy

| Row (cat) | (f) SSR / JS-off + API parity | (g) asset sidecars | (h) release / re-pin deploy | (i) license; learn vs don't copy |
|---|---|---|---|---|
| **PokeAPI/pokeapi** (1) | consumption-only JSON API; docs static in sibling repo (no SSR UI in repo) | sprites/cries submodules + remote manifest URL | `release.yml` dumps PG + SQLite → `master-branch` prerelease; prod re-pin by restoring pgdump | BSD-3-Clause code; Pokémon names/art are TPC IP — learn router/build/release shape, don't copy names/assets |
| **PokeAPI/pokeapi.co** (1) | static Astro docs (SSG) | docs assets | Pages workflow (`workflow_dispatch`) | BSD-3-Clause (LICENSE.rst; package.json says MIT — inconsistency) |
| **osrsbox/osrsbox-db** (2) | docs fixtures are static JSON (static API); no SSR app | PNG images + per-item JSON under `docs/` | manual script run then commit/PyPI publish; no tags | GPL-3.0 code; wiki content CC BY-NC-SA 3.0 — non-commercial share-alike caveat |
| **osrsbox/osrsbox-api** (2) | JSON REST only (Eve/Swagger) | nginx cache | rebuild Docker, re-seed Mongo from package, clear cache | GPL-3.0; data inherits db caveats |
| **mtgjson/mtgjson** (3) | no UI; types/docs generated from models (`--generate-types`, `--generate-docs`) | per-file `.sha256` sidecars + gzip/xz/bz2 siblings + `types/` | daily rebuild → S3 upload (`Prunable`, `max-age=86400`), `Meta.json`/`BuildManifest.json` | MIT code; card text/names are WotC IP; affiliate strings in constants — don't copy |
| **open5e/open5e-api** (4) | API JSON; `/schema/` OpenAPI UI; SSR handled by separate Nuxt app | `static/` assets in API repo; images in frontend | staging→main, GHCR images, `quicksetup` rebuild, `/health` hashes, release workflow | Modified MIT (excludes images + SRD/OGL); images CC BY-NC 4.0; per-document license model |
| **open5e/open5e** (4) | **Nuxt 4 SSR** (vue-query dehydrate/hydrate), consumes v2 API live | bundled images (CC BY-NC 4.0) | CI release/deploy workflows (child survey); no data copy | same Modified MIT + NC images |
| **odota/core** (5) | **no SSR** — API only | blob archive buckets (S3), static constants | GH Actions build/push `odota/core:latest`; `dev/deploy.sh` recreates GCE instances | MIT; learn declarative spec + service split |
| **odota/web** (5) | **CSR SPA** (`<noscript>Enable JavaScript`), no JS-off parity | public assets via Vite | CI force-pushes `release` branch | MIT |
| **cdragon-rs** (6) | binviewer is CSR WASM only | `entries.db` sidecar index + bins + optional images; URL-configurable bases | crates.io publishes + static Trunk build; no data release in repo | repo null; crates `MIT OR Apache-2.0` (verify per crate) |
| **HexDocs** (6) | static markdown docs | none | archived 2020 | CC-BY-SA-4.0 excluding Riot IP |
| **WoWDBDefs** (6) | none (data repo) | `manifest.json` tableHash→FDID mapping | definitions updated per build in git; consumers pin commits | data CC BY-SA 4.0, code BSD-3-Clause |
| **cascette-rs / -py** (6) | none | install/asset caches on disk | NGDP/TACT client fetches build files; no published data | Apache-2.0 (verified); learn product/build namespace table |
| **Sarjuuk/aowow** (7) | HTML pages from PHP templates hand-paired with JSON/XML endpoints (no shared serializer observed) | `static/images` (2,677 files), tool-filegen generators | SQL update scripts + filegen tools; no build-pin endpoint observed | no license (README non-commercial) — principles only, no code copy |
| **mangostools/aowow** (7) | PHP/Smarty HTML pages; no JSON parity observed | `images/icons` (11,673 files), maps, templates | manual SQL dump import | NOASSERTION / GPL v3 headers — no code copy |
| **xivapi/xivapi.com** (7) | Twig for a small page set; game data JSON-only (no parity) | `public/` static image dirs; no icon sidecar dir | `GameData` deploy command copies Redis prefixes to prod; patch list update | MIT LICENSE but composer says proprietary — treat as unresolved; do not copy |
| **US (notthott)** | **SSR pages + API for every surface** (hand-paired branches); deterministic, JS-off content | icons (`--icons-dir`), models (`--models-dir`), map art (`--map-art-dir`) — all same-origin, manifest-gated | `land.sh` (squash PR) → `deploy.sh <sha>` → `check-sha.sh` MATCH; deploy.commit pinned | our code own; no Blizzard data in git; private DBs outside git |

---

## 4. Cross-domain recurrence — transferable patterns vs domain-specific accidents

### 4.1 Patterns that recur in **≥3 unrelated domains** (transferable)

1. **Declarative resource/route registry instead of a hand-grown dispatch chain.** PokeAPI (DRF `DefaultRouter`, 50 `router.register` — `pokemon_v2/urls.py@acf7a9d3`), open5e-api (DRF routers per version app, 33 registers — `api_v2/urls.py@50dbe598`), odota/core (`api.ts:88–90` loops `spec.paths` — `svc/api/api.ts@9f81d563`), osrsbox-api (Eve `DOMAIN` registry). **Four unrelated domains** (Pokémon, D&D, Dota 2, OSRS). Counter-examples (aowow one-file-per-endpoint, PokeAPI's monolith model/serializer files, our if-chain) show the pattern is not automatic — it is a deliberate boundary choice.
2. **Offline build → one derived serving store → thin runtime.** PokeAPI (CSV → `build_all()` → Postgres/SQLite dump), osrsbox-db (cache → builders → static JSON files), mtgjson (providers → GlobalCache → parquet → JSON/SQLite), open5e-api (JSON fixtures → SQLite via management command), xivapi (SaintCoinach → Redis prod prefix), odota/core (ingest services → Postgres/ClickHouse/Redis). **Six domains.** The invariant is that the runtime is not where sources are merged; merging happens in a named, re-runnable build step.
3. **Build/version pin is data exposed by a manifest or meta endpoint, not a constant in code.** PokeAPI `/api/v2/meta/` (`hash`/`tag`/`deploy_date`), mtgjson `Meta.json`/`BuildManifest.json` (`content_sha256`), WoWDBDefs `BUILD` lines + `manifest.json`, xivapi version directory + `patchlist.json`, open5e `/health`/build info, cascette product/build docs. **Six domains.** Our `manifest.py` already implements the same idea; the survey shows the missing part is *per-layer* pin consistency, not a manifest concept.
4. **One module/stage per entity or concern, with an explicit, documented "where does a change go" map.** PokeAPI `data/v2/build.py` `_build_*` + viewsets; osrsbox `builders/{items,monsters}/`; mtgjson nine `pipeline/stages/*.py` + `docs/contributing.md`; open5e `api_v2/management/commands/*`; aowow `includes/dbtypes/*.class.php`; xivapi `Command/GameData/*`. **Five domains.** File counts are small and enumerable (3–6 files for a change), and the docs say which files.
5. **Schema/definition managed centrally with validation, and API spec generated from it.** PokeAPI (models → `manage.py spectacular` → `openapi.yml`), open5e (`drf_spectacular` `/schema/`), odota (`spec.ts` doubles as OpenAPI), WoWDBDefs (`.dbd` schema data), mtgjson (Pydantic → polars schema + golden fixtures), osrsbox (Cerberus schemas shared via submodule). **Six domains.** The spec is never hand-maintained twice.
6. **Static/derived assets live in their own sidecar with a manifest, outside the main store, and are never bulk-packed.** PokeAPI sprites/cries submodules + remote manifest; osrsbox static `docs/` JSON + images; cdragon binviewer `entries.db` + bins + optional images with configurable base URLs; xivapi Redis content + static `public/` dirs. **Four domains.** Our sidecar flags (`--icons-dir`, `--models-dir`, `--map-art-dir`) match this pattern; the survey offers no argument to merge them into the store.
7. **Release identity = immutable artifact hash, deployed by pinning, verified by reading the pin back.** mtgjson build manifest (sha256 + content_sha256); PokeAPI pgdump release + Docker image tags; open5e GHCR images + build info; odota image `odota/core:latest` + deploy script; our `land.sh` → `deploy.sh <sha>` → `check-sha.sh`. **Four domains.** Ours is already the strictest (three-way check: deploy.commit, manifest code.sha, origin/main).

### 4.2 Domain-specific accidents (not transferable)

- **Per-realm character DB connections** (Sarjuuk `DB_CHARACTERS.<realm>`, `DB_AUTH`) — WoW private-server server topology; no analogue in a read-only reference site.
- **Multiple DB engines (Postgres + ClickHouse + Redis + S3) in one service** (odota) — a match-ingestion write path; our site is read-only and single-writer.
- **"No build data in repo, fetch CDN at runtime"** (cdragon-rs, cascette) — extraction tooling; our serving site must serve pinned snapshots, not fetch at request time.
- **Single-DB design with no provenance columns** (PokeAPI, open5e, aowow) — works because their field level has one authority; our provenance-first requirement is stricter and needs the Oracle's `*_src`/conflicts ledger. Do not copy their "one row = one truth" schema.
- **S3 bucket / CDN upload specifics** (mtgjson, odota) — hosting choice; we deploy a local worktree.

---

## 5. Design principles (7), each cited and mapped to our hard constraints

Each principle states the evidence (matrix cell + path@sha), the mapping to Notthott's standing constraints, and a one-line recommendation (§6 expands the consequences).

**P1 — Replace the central if-chain with a route registry and per-surface handler modules; keep the page/API pair as two views over one handler result.**
Evidence: matrix (a)/(b) for PokeAPI `pokemon_v2/urls.py@acf7a9d3` (50 `router.register`), open5e-api `api_v2/urls.py@50dbe598` (33 registers), odota/core `svc/api/api.ts:88–90@9f81d563` (loop over `spec.paths`), osrsbox-api Eve `DOMAIN` registry. Recurrence: 4 unrelated domains (§4.1-1).
Mapping: determinism — a registry is a static table; rendering stays deterministic; SSR/JS-off parity and density/QA gates run on the same handler outputs as the API, so byte-identical control routes are checkable; commit-by-explicit-path is unaffected.
Constraint guard: the registry must not become a second source of truth beside `openapi.yaml` — make the registry the source and generate the OpenAPI document from it (P5).

**P2 — Build a derived serving snapshot offline (one voice per field), and make the runtime read one store per role through a named interface, not N ad-hoc paths.**
Evidence: matrix (c) for PokeAPI, osrsbox-db, mtgjson, open5e-api, xivapi, odota (§4.1-2). Notably xivapi's `ProductionDeploymentCommand` copies only whitelisted prefixes into the prod Redis namespace (`xiv@6dc0842`, lines 57–88) — a build-time gate between staging data and the served store. Our `ORACLE.md` already defines the derived store with `*_src` provenance, `oracle_meta`, `oracle_conflicts` (rules v1.4, `oracle.py:47`); `oracle-v1.4-2026-12-23.sqlite` exists alongside four other generations.
Mapping: provenance-first — one synthesised value per field with `*_src` and a conflicts ledger is exactly the Oracle contract; no fake completeness and empty-vs-missing remain in `schema.py` (`_clean`, `_is_placeholder_text`, availability tokens); build namespaces never mixed — a startup store-role check must reject wiring two client exports or a stale oracle generation; private DBs stay outside git.
Constraint guard: this principle does **not** say "merge the 17 sqlite files into one". Raw layers stay untouched and re-runnable (ORACLE.md); the derived store is built, the runtime reads roles.

**P3 — Make every layer's build pin machine-readable under one convention, and serve it in the manifest.**
Evidence: our own §1.4 finding (four meta conventions: `_meta`, `oracle_meta`, `import_meta` with different column shapes) vs PokeAPI `/api/v2/meta/` (`pokemon_v2/api.py:1162–1193@acf7a9d3`), mtgjson `BuildManifest`/`Meta.json`, WoWDBDefs `BUILD` + `manifest.json`, xivapi `patchlist.json`/version dir, open5e `/health` build info, WoWDBDefs `Spell.dbd` carrying `1.60.1.71619`.
Mapping: provenance-first (build/locale/hotfix/source on every displayed value); build namespaces never mixed; client-capability claims measured (PLAN §19) — the manifest must say *which* client build/defs version informed every claim; `check-sha.sh` MATCH already reads `manifest.code.sha`.
Constraint guard: no new field may be reported as present when the layer lacks it — keep `available/partial/not_available/stale/conflicting` and the honest `unknown` code block.

**P4 — Keep the offline pipeline staged per entity, documented as "where a change goes", and deterministic by rules version.**
Evidence: matrix (a)/(d) — mtgjson `docs/contributing.md:39–56@525c3deb` and `docs/pipeline-core.md` (9 stage modules); osrsbox `builders/{items,monsters}` + `scripts/update/1..6`; PokeAPI `data/v2/build.py` + 188 CSVs; open5e `api_v2/management/commands/import.py`; aowow `includes/dbtypes/`; xivapi `Command/GameData/`.
Mapping: deterministic rendering (no LLM/freeform in answer path) — the build rules are code with a version (`ORACLE_RULES_VERSION`), same inputs + same rules = same output; offline generation keeps rendering deterministic; provenance-first — every build step records its source pin.
Constraint guard: we cannot copy the "source data committed in git" half of the pattern (no Blizzard data in git, no bulk export) — adopt the *pipeline shape* and pinned-input manifest, not the checked-in data.

**P5 — Manage schema/definitions centrally and generate the API spec from the same declaration.**
Evidence: PokeAPI `openapi.yml` generated from annotations; open5e `/schema/` via drf-spectacular; odota `spec.ts` is both route table and OpenAPI; WoWDBDefs `.dbd` schema-as-data; mtgjson Pydantic→polars schema + golden fixtures; osrsbox shared Cerberus schemas.
Mapping: our `toolkit/openapi.yaml` (22 paths) and `data/openapi.json` are currently hand-maintained alongside 34 branches — the survey's evidence is that the double-maintenance is the drift risk. Determinism/QA: generating the spec from the registry lets the QA gates check spec ↔ routes on the deployed sha.
Constraint guard: keep the checked-in `openapi.json` for the stdlib server (no runtime YAML parser), regenerate it in the build step like `toolkit/scripts/generate_openapi_json.py` already does.

**P6 — Asset sidecars stay separate, manifest-gated, and are never merged into the data store or packed.**
Evidence: PokeAPI sprites/cries submodules + manifest URL (`data/v2/utils/media.py@acf7a9d3`), cdragon binviewer `entries.db` + bins + optional images (`cdragon-binviewer/README.md@45e4db9c`), xivapi `public/` static dirs, osrsbox static `docs/`.
Mapping: no asset pack; sidecars served same-origin read-only and manifest-gated (our `--icons-dir`, `--models-dir`, `--map-art-dir`); display-only client art; private DBs outside git. Reject the osrsbox/PokeAPI choice of committing bulk assets to the repo.
Constraint guard: missing sidecar file → honest 404/absent, never a fabricated placeholder (consistent with our empty-vs-missing rules).

**P7 — Release identity is an immutable commit + data pin, deployed by pinning and verified by reading the pin back; QA gates run on the deployed sha.**
Evidence: matrix (h) — mtgjson `BuildManifest.json` content hashes + daily S3; PokeAPI `release.yml` pgdump + `master-branch` prerelease; open5e `/health` + GHCR; our `land.sh` → `deploy.sh <sha>` → `check-sha.sh` (three-way check, current `deploy.commit` = `90ec2f0b…`).
Mapping: commit by explicit path, no push, squash-merge PR + deploy + `check-sha.sh` MATCH, density/QA gates on the deployed sha. Evidence endorses keeping this chain unchanged; it is stricter than any surveyed repo.
Constraint guard: one improvement supported by P3 — `check-sha.sh` currently verifies code sha and site HTTP; a manifest that also names the wired data-pin set would make "is the deployed site serving the build we think?" answerable for data too (report-only proposal, §6).

---

## 6. "Adopt / reject / defer" shortlist

No code changes, no cards. **[E]** = evidence-backed; **[J]** = judgment.

| # | Principle | Verdict | Consequence if adopted | Basis |
|---|---|---|---|---|
| P1 | Route registry + per-surface handler modules | **Adopt** | `server.py`: replace the 38-test `if path` chain with a static route table (`surface, method, matcher, handler, api_path, openapi_key`); move handler bodies into per-surface modules (`handlers/items.py`, `quests.py`, `npcs_objects.py`, `dungeons.py`, `zones.py`, `item_sets.py`, `factions.py`, `search.py`, `ask.py`, `corrections.py`, `assets.py`) that return data and reuse the shared page shell (`_html_page`, `_banner_html`). A new surface = one route row + one handler module (+ spec regeneration). Keep control routes byte-identical as the acceptance gate. | [E] 4-domain recurrence (§4.1-1) + our §1.2 measurement; [J] the module cut (by existing surface pairs) |
| P2 | One derived serving store per role via a store abstraction | **Adopt (shape), Defer (physical merge)** | `server.py`/DB layer: replace the 8 ad-hoc `self.<name>_db` attributes and 3 sidecar dirs with a `ServingStore` role map (role → path + expected meta pin + rules_version) validated at startup and reported in `/api/v1/manifest` `layers`; keep CLI flags as inputs to that map (env fallbacks preserved) so `deploy.sh`/unit files don't change. **Defer** collapsing the remaining 8 DBs into the Oracle sqlite: Oracle v1.4 covers quests/npcs/objects/items (+ held-data tables) only; zones/dungeons/factions/item-sets/annot/diff/fts/secondary have no synthesised equivalent yet. | [E] 6-domain build-then-serve + xivapi prod-prefix gate + our Oracle design; [J] the deferral boundary is scope |
| P3 | One machine-readable pin convention per layer, surfaced in manifest | **Adopt** | DB layer: a single pin record (build/key/locale/source/hotfix/commit/rules_version/retrieved_at) for every layer; the four current meta shapes (`_meta`, `oracle_meta`, `import_meta`, none) normalised by a read adapter at startup (no rewrite of raw layers needed for first slice); manifest gains a `stores` block naming each wired layer + pin. `check-sha.sh` stays the gate; a report-only data-pin check can be added later. | [E] our §1.4 measurements + PokeAPI/mtgjson/xivapi/WoWDBDefs recurrence; [J] adapter vs re-writing layer meta |
| P4 | Staged per-entity pipeline, documented change map, rules-versioned | **Adopt (already largely true)** | Keep `schema.py` per-entity read models + `oracle.py` rules version as the "where a change goes" map; add a short `docs/`/`ORACLE.md`-adjacent change map only if a card asks (not this report). No code consequence now beyond not regressing it. **Reject** the "commit the source data" half (conflicts with no Blizzard data in git/no bulk export). | [E] mtgjson contributing doc + osrsbox builders + our ORACLE history; [J] rejecting the data-in-git half |
| P5 | Generate API spec from the route declaration | **Adopt** | `openapi.yaml` stays the authored/declared spec or is generated from the registry — pick one source; `data/openapi.json` regenerated from it in the build step (existing `toolkit/scripts/generate_openapi_json.py`); QA check: every registry route appears in the spec and every spec path resolves to a registry route (fails the same way a missing route does today). | [E] PokeAPI/open5e/odota single-source spec; [J] keeping YAML authored and JSON generated vs fully generated |
| P6 | Separate manifest-gated asset sidecars; no asset pack | **Adopt (keep current)** | No change to `--icons-dir`/`--models-dir`/`--map-art-dir` semantics; if touched, fold their "present / absent / manifest-missing" status into the manifest `stores` block. | [E] PokeAPI/cdragon/xivapi sidecar pattern; our existing flags |
| P7 | Immutable sha deploy + read-back verification + gates on deployed sha | **Adopt (keep current)** | No change to `land.sh`/`deploy.sh`/`check-sha.sh`; add the data-pin set to the manifest (P3) so `check-sha.sh` can optionally compare it. | [E] mtgjson/PokeAPI/open5e release-then-pin; our stricter chain |
| R1 | Framework/template transplant (Django/DRF, Symfony, Nuxt, React) | **Reject** | Our server is stdlib `ThreadingHTTPServer` by convention; borrow the registry/spec pattern, not the stack. Symfony's annotation routing (xivapi) has the same "magic" criticism as our if-chain without a table; Nuxt SSR (open5e) and React SPA (odota/web) are both heavier than needed for JS-off parity. | [E] stacks observed; [J] fit for a stdlib, single-process, read-only site |
| R2 | One physical sqlite as the only store, provenance columns dropped | **Reject** | Provenance-first and the Oracle conflicts ledger require layer-named `*_src` + `oracle_conflicts`; PokeAPI/open5e/aowow's one-row-one-truth schema cannot express conflicts or `missing` vs `empty`. | [E] their schema shapes + our ORACLE.md; [J] the conflict requirement is binding for us |
| R3 | Bulk source data / assets committed to git | **Reject** | Conflicts with notthott's no-bulk-export / no-Blizzard-data-in-git / private-DB-outside-git constraints; PokeAPI CSV-in-git and osrsbox `docs/`-as-API are legal/scale choices for their data, not ours. | [E] repo contents; house constraint |
| D1 | Single Oracle sqlite absorbing every surface (zones, dungeons, factions, item-sets, annotations, diff, FTS) | **Defer** | Revisit only when Oracle rules cover those surfaces (next rules bump is owner-only); until then the store abstraction (P2) reads roles. | [E] oracle-v1.4 table list (13 tables: quests/npcs/objects/items + held-data); [J] |
| D2 | Rewriting the 17 DBs' meta tables into one schema | **Defer** | A startup read-adapter gives the same serving guarantee without touching raw layers (raw layers stay untouched per ORACLE.md). | [J] cost/risk vs benefit |

---

## 7. Evidence register, limits, and what this report is not

### 7.1 Verification performed (2026-12-23)

- `gh api repos/<full_name>` × 17 → branch, sha, language, license, stars (table §2); `gh api repos/<full_name>/commits/<branch>` → head sha; **head == sha read for all 17 (0 drift)**.
- `gh api repos/<full_name>/git/trees/<sha>?recursive=1` × 17 (none truncated) → every cited path existence-checked (1 expected miss: submodule `data/schemas`).
- Our numbers: `wc -c -l toolkit/notthott/*.py`; `grep -E '^\s*(def |class )'`; Python scan of the `_handle_get` span (lines 8597–9759) for dispatch tests; `grep` of `cli.py` flags; read-only `sqlite3` inspection of the 17 DBs' table lists and meta tables; reads of `manifest.py`, `schema.py`, `ORACLE.md`, `oracle.py:47`, `scripts/land.sh`, `/home/ian/notthott-serve/{deploy.sh,check-sha.sh,deploy.commit}`.
- Key files downloaded at the pinned sha and inspected directly: PokeAPI `urls.py`, `build.py` head, `settings.py`, `api.py` meta view, `release.yml`; pokeapi.co `astro.config.mjs`; mtgjson `contributing.md`, `pipeline-core.md`, `mtgjson_config.py`; osrsbox `5_builders_run.sh`, `builder.py`, README; open5e `server/urls.py`, `api_v2/urls.py`, `settings.py`, `import.py`; odota `api.ts`, `spec.ts`, `config.ts`, `ecosystem.config.js`; WoWDBDefs `README.md`, `meta/README.md`, `manifest.json`, `definitions/Spell.dbd`, `code/Python/dbd.py`; cascette `README.md`, `Cargo.toml`, `docs/src/products.md`; aowow `index.php`, `.htaccess`, `kernel.php`, `database.php`, `cfg.class.php`, `item.php`, `README.md`; mangostools `index.php`, `item.php`, `config.php.in`, `includes/db.php`, `includes/kernel.php`; xivapi `annotations.yaml`, `routes.yaml`, `XivGameContentController.php`, `ProductionDeploymentCommand.php`, `SaintCoinachRedisCommand.php`, `GameData.php`, `composer.json`.

### 7.2 Discrepancies found against the card body / operator notes

| item | card / note says | measured |
|---|---|---|
| private DB count | 18 files | **17** `*.sqlite` at 2026-12-23 22:08 UTC (155.16 MB max) |
| `server.py` defs/classes | 228 | **231** (`^\s*(def |class )` at `90ec2f0`); 142 top-level + 89 methods |
| oracle CLI flag | `--oracle-db` | flag is **`--oracle`**, `dest="oracle_db"` (`cli.py:69`) |
| `cascette-rs` license | "no-license" | **Apache-2.0** per `gh api` (README shows Apache-2.0/MIT badges; `LICENSE-APACHE` + `LICENSE-MIT` present) |
| `open5e` default branch | (unspecified) | **`staging`** for both `open5e-api` and `open5e` |
| `cdragon-rs` license | (unspecified) | repo API `null`; workspace `Cargo.toml` crates declare `MIT OR Apache-2.0`; no root LICENSE file |
| `xivapi` license | MIT | LICENSE is MIT but `composer.json` says `proprietary` — unresolved, treat as MIT-with-caveat |
| `PokeAPI/pokeapi.co` license | BSD-3 | GitHub + `LICENSE.rst` BSD-3; `package.json` says MIT — repo inconsistency |
| "15 cards serialized behind it" | card body | **not re-measured here** (board-level fact from the sibling SERVER-HOTSPOT brief; this report measures only the code shape) |

### 7.3 What is evidence vs judgment

- **[E]** Everything in §1 (our architecture, measured), §2 (repo metadata, paths, quotes, structure), §3 (matrix cells traced to §2), §4.1 recurrence counts, §7.1–7.2.
- **[J]** The seven principles' *recommendations* (§5), the adopt/reject/defer verdicts and slices (§6), the claim that a registry is cheaper than a chain for *us*, the assumption that a startup adapter can normalise four meta conventions without rewriting raw layers, and the deferral boundary for a physical merge. These are this report's analysis, not observed facts.
- **Not asserted:** that any surveyed site is "correct" or "better"; that our deploy chain needs changing; that Oracle should own zones/dungeons next; that any scope change is approved.

### 7.4 Out of scope

- No code edits, no cards, no push, no implementation of any pattern (including the route registry or store adapter).
- No change to `PLAN.md`/`FEATURES`/`ORACLE`/`GOAL`/`DECISIONS-LOG`/briefs/historical QA reports.
- No physical merge of the private DBs, no meta-table rewrite, no asset-pack proposal.
- No vendor/framework selection; no licence determination beyond recording what GitHub and the files say.
- No market/usage statistics; stars are recorded as a popularity signal only, not quality evidence.

### 7.5 Open decisions (owner-only; this report does not decide them)

1. **Scope of a server decomposition** — whether to replace the `_handle_get` if-chain with a route registry + per-surface handler modules (and whether that workstream is approved at all). This is the scope decision PLAN.md §17 reserves to the owner; §6 recommends "adopt P1" as the informed default.
2. **Whether the serving store becomes Oracle-primary** — whether the runtime should read Oracle for all synthesised surfaces and fan out to sidecar roles for the rest (P2/D1), or keep today's per-surface ad-hoc wiring.
3. **Pin convention authority** — whether the one pin convention lives in a normalised store manifest (read-adapter) or in each layer's meta table, and who owns bumping rules versions (owner-only, per §17).
4. **Whether `check-sha.sh` / manifest should carry data-pin verification** in addition to code sha.

### 7.6 Smallest first slice (one card could deliver)

**A read-only route-and-store inventory script plus a checked-in `SERVING-STORES.md`/manifest snippet — no behaviour change.**
- Derive a table of every route branch in `_handle_get` (line, method, path pattern, page/API pair, handler, store attributes it touches) and every wired store flag → DB file → meta-pin/rules version.
- Prove on `90ec2f0` that control routes are enumerable (count = 34 route branches, 11 store/dir paths) and that the three `meta` conventions can be surfaced through one normalised record.
- Acceptance: script runs read-only in CI; output is diffable; no route behaviour changes; QA gates unchanged.
- This yields the exact "before" table a later decomposition card needs to assert byte-identity against, without touching `server.py` yet.

---

## Appendix A — Source paths read (abbreviated by repo)

| repo@sha | evidence paths read (selection) |
|---|---|
| `PokeAPI/pokeapi@acf7a9d3` | `data/v2/build.py`, `data/v2/utils/media.py`, `data/v2/csv/` (188), `pokemon_v2/urls.py` (50 registers), `pokemon_v2/api.py` (meta view 1162–1193), `pokemon_v2/models.py`, `pokemon_v2/serializers.py`, `config/settings.py` (107–117), `.github/workflows/release.yml`, `.gitmodules`, `openapi.yml` |
| `PokeAPI/pokeapi.co@6df83eb9` | `astro.config.mjs` (line 105 unpinned schema URL), `src/utils/openapi-schema.mjs`, `package.json`, `LICENSE.rst` |
| `osrsbox/osrsbox-db@dae12e34` | `builders/items/builder.py`, `builders/monsters/build_monster.py`, `scripts/update/1..6*.sh`, `scripts/update/update_json_files.py`, `.gitmodules`, `README.md` |
| `osrsbox/osrsbox-api@460b1f51` | `eve/settings.py` (DOMAIN), `eve/run.py`, `eve/scripts/mongo_insert_osrsbox.py`, `update.sh`, `nginx/conf.d/app.conf` |
| `mtgjson/mtgjson@525c3deb` | `docs/contributing.md` (39–56), `docs/pipeline-core.md`, `docs/pipeline-context.md`, `docs/global-cache.md`, `docs/models.md`, `docs/assembly-output.md`, `mtgjson5/mtgjson_config.py` (63–72), `mtgjson5/pipeline/validation.py`, `mtgjson5/models/schemas.py`, `mtgjson5/utils.py` |
| `open5e/open5e-api@50dbe598` | `server/urls.py`, `api_v2/urls.py` (33 registers), `server/settings.py` (137–160), `api_v2/management/commands/import.py`, `api_v2/models/document.py`, `docs/v2/data.md`, `data/` (raw_sources 41, v1 88, v2 241) |
| `open5e/open5e@f50eda07` | `nuxt.config.ts`, `app/composables/api.ts`, `app/composables/useFindOne.ts`, `app/pages/monsters/index.vue`, `package.json` |
| `odota/core@9f81d563` | `config.ts` (30–35), `ecosystem.config.js`, `index.ts`, `svc/api/api.ts` (88–90), `svc/api/spec.ts`, `svc/web.ts`, `sql/create_tables.sql`, `dev/deploy.sh`, `dev/backend.sh` |
| `odota/web@59a2b3df` | `package.json`, `vite.config.ts`, `index.html`, `src/index.tsx`, `src/components/App/App.tsx` |
| `CommunityDragon/cdragon-rs@45e4db9c` | `Cargo.toml` (9 members), `cdragon-cdn/src/lib.rs`, `cdragon/src/main.rs`, `cdragon-binviewer/README.md`, `cdragon-binviewer/src/settings.rs` |
| `CommunityDragon/HexDocs@cc074b89` | `README.md`, `LICENSE.md`, `lol/index.md` |
| `wowdev/WoWDBDefs@38c829a2` | `README.md`, `LICENSE.md`, `manifest.json`, `meta/README.md`, `definitions/Spell.dbd` (1,351 definitions), `code/Python/dbd.py` |
| `wowemulation-dev/cascette-rs@5ee61938` | `README.md`, `Cargo.toml`, `docs/src/products.md` (wowf row), `docs/src/README.md`, crate dirs (13) |
| `wowemulation-dev/cascette-py@5dcb29b7` | tree only: `cascette_tools/{core,formats,database,commands,crypto,proto}` |
| `Sarjuuk/aowow@a7b131aa` | `index.php` (79–83), `.htaccess`, `includes/kernel.php`, `includes/database.php`, `includes/cfg.class.php`, `includes/defines.php`, `includes/locale.class.php`, `endpoints/item/item.php`, `endpoints/item/item_xml.php`, `endpoints/items/items.php`, `includes/dbtypes/item.class.php`, `setup/setup.php`, `setup/sql/01-db_structure.sql`, `setup/sql/02-db_initial_data.sql` |
| `mangostools/aowow@24e1fac3` | `index.php`, `item.php`, `ajax.php`, `configs/config.php.in`, `includes/db.php`, `includes/kernel.php`, `includes/allitems.php`, `includes/allquests.php`, `sql/aowow.sql`, `LICENSE.mdown` |
| `xivapi/xivapi.com@6dc08420` | `config/routes.yaml`, `config/routes/annotations.yaml`, `config/packages/*.yaml`, `src/Controller/XivGameContentController.php`, `SearchController.php`, `TooltipsController.php`, `src/Service/SaintCoinach/SaintCoinach.php`, `src/Service/Content/GameData.php`, `src/Command/GameData/{ProductionDeploymentCommand,SaintCoinachDownloadCommand,SaintCoinachJsonCacheCommand,SaintCoinachRedisCommand,UpdatePatchCommand}.php`, `src/Service/GamePatch/Patch.php`, `templates/base.html.twig`, `composer.json`, `LICENSE` |
| **notthott@90ec2f0** | `toolkit/notthott/{server,schema,cli,manifest,oracle}.py`, `toolkit/openapi.yaml`, `toolkit/notthott/data/openapi.json`, `ORACLE.md`, `scripts/land.sh`, `/home/ian/notthott-serve/{deploy.sh,check-sha.sh,deploy.commit}`, `/home/ian/notthott-data/*.sqlite` (read-only inspection only) |

## Appendix B — Commands that produced the ground-truth numbers

```bash
# code inventory and counts (repo at 90ec2f0)
wc -c -l toolkit/notthott/*.py
grep -E '^\s*(def |class )' toolkit/notthott/*.py | wc -l
grep -c -E '^(def |class )' toolkit/notthott/server.py
grep -n -E 'def _handle_get|def do_GET' toolkit/notthott/server.py
grep -n -e '--world-db' -e '--oracle' -e '--client-db' -e '--fts-db' -e '--annot-db' toolkit/notthott/cli.py
wc -l -c toolkit/openapi.yaml toolkit/notthott/data/openapi.json
# private stores (read-only)
ls -la /home/ian/notthott-data/*.sqlite | awk '{print $5, $9}' | sort -n
python3 -c "import sqlite3,glob,os; ..."   # table counts + _meta/oracle_meta/import_meta keys only
# GitHub verification (17 repos)
gh api repos/<full_name>
gh api repos/<full_name>/commits/<default_branch> --jq .sha
gh api repos/<full_name>/git/trees/<sha>?recursive=1
```

*End of report. Research only — no code, cards, or push; deliverable committed by explicit path on `research/comparable-sites-t_93fdcacc`.*
