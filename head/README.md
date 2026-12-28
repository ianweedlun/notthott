# Notthott Head (Go + PostgreSQL)

Go HTTP head (`net/http` pattern routing behind `platform.Route` + `templ` + `pgx`) and PostgreSQL Wikibase-statement data core.

## Package Layout

```text
head/
  cmd/
    notthott/                 # server binary: aggregates surface Routes() via platform.NewRouter
    oracle2load/              # CLI: staging SQLite -> PG via internal/oracle2
    reprohash/                # CLI: deterministic SHA-256 content-hash over PG statements/qualifiers/entities
  internal/
    platform/                 # config, pgx pool, HTTP kernel (Route, NewRouter, HealthHandler)
    render/                   # shared HTML render kit (stub in R1; S1 builds it)
    oracle2/                  # canonical DDL (schema.sql), v_field_provenance queries, SQLite->PG loader, reprohash
    askengine/                # pure deterministic intent matchers (stub in R1)
    semtest/                  # semantic contract test harness (stub in R1)
    pipeline/                 # importers, one package each (questie, cjber, polestar, eglink, blizzardapi, foreverdb, client, oracle)
    surfaces/
      debug/                  # GET /debug/fields surface + co-located fields.templ / fields_templ.go
```

## Libraries Adopted

- **PostgreSQL driver/pool:** `github.com/jackc/pgx/v5` (`v5.13.0`, `pgxpool` + `pgx.CopyFrom`)
- **HTML components:** `github.com/a-h/templ` (`v0.3.1118`, CLI pinned via `go.mod` `tool` directive)
- **HTML semantic tests:** `github.com/PuerkitoBio/goquery` (`v1.14.0`)
- **SQLite bridge reader:** `modernc.org/sqlite` (`v1.64.0`, pure-Go read-only reader for staging SQLite)
- **HTTP routing:** `github.com/go-chi/chi/v5` (`v5.5.0`, MIT) behind `platform.Route` with `chi/middleware` (`RequestID`, `Recoverer`, `Logger`, `Compress`), `/static/*` self-hosted asset serving, and `/api/v1` router mounting
- **Lua importers:** `github.com/yuin/gopher-lua` (`v1.1.2`, MIT) in a restricted-stdlib VM (no `os`/`io`/`debug`/`package`) for `questie` (two-phase `LoadString` + corrections) and `cjber` (`local _, ns = ...`)
- **CLI:** `github.com/urfave/cli/v3` (`v3.16.3`, MIT) in `cmd/notthott` (16 subcommands: `serve` [default], `world-import`, `import-polestar`, `import-eglink`, `import-cjber`, `import-foreverdb`, `import-blizzardapi`, `oracle`, `oracle2load`, `reprohash`, `manifest`, `item`, `spell`, `ask`, `search`, `gaps`)
- **Blizzard API importer:** stdlib `net/http` with OAuth2 `client_credentials`, 10 rps rate limit, 429/5xx retry/backoff, and `static-forever-us` guard probe
- **Frontend styling & interactivity:** Tailwind CSS `v4.3.5` (MIT, standalone CLI at build time) + daisyUI `5.8.3` (MIT, vendored prebuilt CSS in `assets/daisyui/`) + htmx `2.0.11` (0BSD, vendored at `static/htmx.min.js`). See `THIRD-PARTY-PINS.md` for SHA-256 pins.

## Cookbook: Pinned Sources → Go Importers → PostgreSQL → Reprohash → Server

Pipeline (fully Go, straight-to-PG via `pgx.CopyFrom`, zero SQLite staging):

```text
pinned sources ─▶ Go importers (internal/pipeline/*) ─▶ Go oracle synthesis ─▶ PostgreSQL ─▶ reprohash / head server
```

### 0. Create a fresh PostgreSQL database

Local PostgreSQL 18 uses role `notthott` (peer auth mapped from `ian` → `notthott`):

```bash
createdb -U notthott oracle_v2_dev
```

### 1. Build & load straight to PostgreSQL from pinned sources (Go cookbook)

```bash
cd head
go run ./cmd/notthott oracle build \
  --client /home/ian/notthott-data/wowf-1.60.1.71619.sqlite \
  --questie-dir /home/ian/notthott-data/questiedb-clean-5a68449a377a \
  --polestar-dir /home/ian/notthott-external/polestar-2026.12.1/forever-db \
  --eglink-dir /home/ian/notthott-external/eglink \
  --cjber-dir /home/ian/notthott-external/cjber \
  --rare-artifact /home/ian/notthott-external/forever.json.gz \
  --target-build 1.60.1.71619 \
  --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql"
```

Individual layer importers can also write straight to PostgreSQL:
- `go run ./cmd/notthott world-import --dsn ...`
- `go run ./cmd/notthott import-polestar --dsn ...`
- `go run ./cmd/notthott import-eglink --dsn ...`
- `go run ./cmd/notthott import-cjber --dsn ...`
- `go run ./cmd/notthott import-foreverdb --dsn ...`
- `go run ./cmd/notthott import-blizzardapi --cache-dir ... --dsn ...`

Legacy staging-SQLite load (`cmd/oracle2load` or `notthott oracle2load`) remains available for held `oracle-v1.4-2026-12-23.sqlite`:

```bash
cd head
go run ./cmd/oracle2load \
  --from /home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite \
  --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql"
```

D3 cookbook rebuild expected counts (historical pre-Batch-1 rebuild baseline; current served production DB carries 28 kinds — D3 below had 21 kinds incl. the D2 ask-support kinds):
- `entities`: `171192` (`spell`: 33200, `item`: 32104, `item_detail`: 25305, `npc_rare`: 15829, `npc`: 15817, `object`: 14716, `npc_spawn`: 10631, `object_spawn`: 7677, `quest`: 6362, `quest_relation`: 3320, `item_source`: 2379, `zone`: 1460, `trainer_service`: 703, `item_set`: 545, `taxi_path`: 328, `reputation`: 253, `faction`: 253, `taxi_node`: 101, `zone_level`: 93, `vendor`: 68, `dungeon`: 48)
- `statements`: `713466`
- `qualifiers`: `5560`
- `target_build`: `1.60.1.71619`

(Legacy held `oracle-v1.4-2026-12-23.sqlite` counts: `69212` entities, `380319` statements, `5560` qualifiers.)

### 3. Verify reproducibility (`reprohash`)

`cmd/reprohash` computes a deterministic SHA-256 content-hash over `statements` (ordered by `guid`), `qualifiers` (ordered by `guid, qualifier`), and `entities` (ordered by `kind, id`). Rebuilding two fresh databases from the same pinned sources must produce the exact same `reprohash`:

```bash
cd head
go run ./cmd/reprohash \
  --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql"
```

#### Expected reprohash

- **Live production data pin (current served production DB `oracle_v3_f1_b777b9da`, release `v2026.12.11`):** `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332` (matches `/home/ian/notthott-serve/canon-reprohash` used by `deploy.sh`'s data-half gate; live PostgreSQL counts: `870,588` / `870588` statements, `172,585` / `172585` entities, `5,681` / `5681` qualifiers, 28 kinds; supersedes historical Batch-1 `02a730c3…` / `v2026.12.6`). Self-hosters: these exact pins/counts apply to the current pinned production snapshot; rebuilding default pre-Batch-1 cookbook sources yields the historical D3 rebuild baseline below unless all current inputs are included.
- **D3 cookbook rebuild baseline reprohash (2026-12-25, historical pre-Batch-1 baseline — not the current production DB pin; see live production data pin above):** `f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10`
- **Baseline comparison:** Historical pre-Batch-1 D3 rebuild baseline (`f3d30488…`, `713,466` statements, 21 kinds) vs superseded Batch-1 (`02a730c3…`, release `v2026.12.6`, `863,001` statements) vs current live production pin (`b777b9da…`, `oracle_v3_f1_b777b9da`, release `v2026.12.11`, `870,588` statements, `172,585` entities, `5,681` qualifiers, 28 kinds).
- *Dated note (2026-12-27, Batch-2..4 breadth+talent promotions):* supersedes the Batch-1 baseline. Four additive promotions, all from the same pinned `wowf-1.60.1.71619.sqlite` export (retrieved-at `2026-12-26T20:30:00Z`), each with two identical scratch rebuilds and a dated canon-reprohash re-baseline + release-index entry: **Batch-2** (`v2026.12.7`, `9632d939…`) adds `talent` (432) + `talent_tab` (27) kinds; **Batch-2b** (`v2026.12.8`, `cafa2ff3…`) adds `talent_tab.class_name` (27); **Batch-3** (`v2026.12.9`, `2dbf92d8…`) adds `mount` (144) + `title` (41) + `holiday` (23) kinds (+1,614 statements); **Batch-4** (`v2026.12.10`, `d9a43fe5…`) adds `talent.description` (432, honest empties) + `talent.icon_fdid` (416 resolved via the measured SpellMisc join; 304 distinct FDIDs, all in the icon sidecar; 16 honest empties for unheld spells). Served DB now `oracle_v3_t4a_d9a43fe5`: statements `869,579`, entities `172,500`, qualifiers `5,681`, **26 kinds** (was 21). Strict all-row eval stays 323/323 green on the promoted DB.

- *Dated note (2026-12-25, D3 RED-3/RED-4 typed-view rebuild):* supersedes `6616b591a676a53e56917f65495a319be3a0df52f268d5143c02a0e9021e40b1`. Adds 5,630 client zone-placement statements to the `zone` kind from the same pinned `wowf-1.60.1.71619.sqlite` (UiMapAssignment region boxes `region_0`/`region_1`/`region_3`/`region_4` for 1,066 mapped areas = 4,264, `parent_uimap_id` 1,066, and continent UiMap frame `continent_uimap_id`/`continent_uimap_name`/`continent_region_0/1/3/4` on the 50 top-level zones per continent = 300) so map/route views project world coordinates onto UiMap percent without opening SQLite at runtime. Statements `713,466` (`+5,630`), entities unchanged `171,192`, qualifiers unchanged `5,560`, kinds unchanged 20. Partial-cookbook `oracle_test` hash is now `a3866204fa991b1973b15976980c1529e4166b2167225e75b51cf1e5c7fc481e`. Two fresh rebuilds produce the identical hash. The serve-side `canon-reprohash` pin file consumed by `deploy.sh`'s data-half gate moves to this value.
- *Dated note (2026-12-25, D2 ask-engine PG data source rebuild):* `6616b591a676a53e56917f65495a319be3a0df52f268d5143c02a0e9021e40b1`
- *Dated note (2026-12-25, D2 RED-2 rebuild):* supersedes `d8610a9d4e556fa19f8f5aab9dc305cfa25058cf745a4f65e2c76c0fbdaa4439`. Adds the ask-support statement kinds the Go cookbook now rebuilds from the same pinned sources: `npc_spawn` 10,631 (questie zone-percent points, polestar fill) + `object_spawn` 7,677, `npc_rare` 15,829 (`community:foreverdb` rarenpc status, commit `c739c0ab`, artifact `forever.json.gz`), `quest_relation` 3,320 (questie static relations, 6,451 edges), `item_detail` 25,305 (client ItemSparse description + Item class/subclass), `taxi_node` 101 + `taxi_path` 328 (client TaxiNodes/TaxiPath/TaxiPathNode geometry), `trainer_service` 703 spells (EG Link trainers.json services), full `item_source` rollup (`designed`/`recorded`/`recorded_base_sources` per item, 2,379 items), `npc.level` for 13,418 NPCs (Q→P→client→E), and `zone.zone_name` 1,421. Statements `707,836` (`+133,556`), entities `171,192` (`+66,153`), qualifiers unchanged `5,560`. Two fresh rebuilds produce the identical hash. `head/README.md` command now passes `--rare-artifact`.
- *Dated note (2026-12-25, D1 provenance/JSONB rebuild):* `d8610a9d4e556fa19f8f5aab9dc305cfa25058cf745a4f65e2c76c0fbdaa4439`
- *Dated note (2026-12-25, D1 RED-1/RED-5 rebuild):* supersedes `32c12b4c5dfab0533e597772db5b9f8036b9afe02a341cdb367f4d281d3e2530` (`105,039` entities / `573,612` statements / `5,560` qualifiers). Same entities, qualifiers and kind counts; statements `574,280`: +634 conflict-winner base statements (the chosen side of every conflict ledger row: npc.level 360, item_source.chance 121, zone_level.level_range 93, quest.giver_npcs 24, object.quest_links 23, quest.finisher_npcs 13) and +34 client ItemSparse statements from the pinned `wowf-1.60.1.71619.sqlite` export (5 items only in 71619). Statements now carry the importer layer (world:questie / world:polestar / world:eglink / annot:cjber) and its pinned build (1.60.1.69893 / 1.60.1.71346 / 1.60.1.71542 / 1.60.1.71542) instead of client/1.60.1.71619; array/object values are stored as JSONB arrays/objects rather than JSON strings. Two fresh rebuilds produce the identical hash.
- *Dated note (2026-12-24, S5b-STACK):* adds D7(a) statement kinds (`spell`, `item_set`, `zone`, `faction`, `reputation`, `vendor`, `dungeon`) via the Go cookbook (`105,039` entities / `573,612` statements / `5,560` qualifiers).
- *Dated note (2026-12-24, S2-FIX):* supersedes the pre-`icon_id` canonical baseline (`348,239` statements / `64,273` entities / `5d6c24660eac80265c73a6cacb403c246a895634a5e6bce5f66f316150e5b874`), adding `32,080` non-null `items.icon_id` statements (`+4,939` icon-only item entities) with `layer = 'client'` and `source = icon_src`.
- *Dated note (2026-12-24, R1-FIX):* spike baseline `4816a379…` is superseded by the canonical conflict mapping.

- **S4-C data path (decision, 2026-12-24):** `/diff` and `/data-releases` read the held diff artifact read-only (`/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite` via `modernc.org/sqlite`, env `NOTTHOTT_DIFF_DB`) and the release index JSON (`/home/ian/notthott-data/release-index-2026-12-23.json`, env `NOTTHOTT_RELEASE_INDEX`) as a pinned display layer — no diff is recomputed from PostgreSQL; unattached artifacts serve an explicit 503, never fake completeness; `/corrections` reads the append-only audit log (`corrections.jsonl`, env `NOTTHOTT_AUDIT_LOG`).

- **D2 ask runtime data source (2026-12-25, Q1 RED-2):** the ask engine reads PostgreSQL only (`head/internal/askengine/pg_layers.go`); the held SQLite exports (`oracle-v1.4-2026-12-23.sqlite`, `world-questie-5a68449a377a-v2.sqlite`, `rare-annotation-c739c0ab.sqlite`, `wowf-1.60.1.71542.sqlite`) are no longer opened at runtime and the pinned client export `wowf-1.60.1.71619.sqlite` is a **build-time input only** — `/proc/<go pid>/fd` shows no SQLite fds (`scripts/verify_d2_ask_pg.sh` probes it after exercising every ask intent). `/api/v1/ask` envelopes carry `build` (`version`, `build_key` from the pinned release index, `source: statement-model`), `provenance` (`"layer (build)"` strings) and `layers` (`{layer, build, source}`), and `/ask` appends a `layers · …` trace line. The canonical reprohash is pinned via the serve-side `canon-reprohash` file consumed by `deploy.sh`'s data-half gate (current live production pin `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` for Batch-1 release `v2026.12.6`; pre-Batch-1 D3 rebuild baseline was `f3d30488ec06a3cc1fb3e2c4db43767b257b8130c12b0653d3d5243344e1ae10`).

- *Dated recipe note (2026-12-28, community item-stat recipe sidecar `item_stats`):* `cmd/itemstatsload` loads the community-verified TrinityCore item-stat formula from the pinned client SQLite export into a build-time sidecar table `public.item_stats` (`PRIMARY KEY (item_id, stat_type_id)`, index `(stat_type_id, value_int)`), outside `statements` / `field_provenance_mat` (same sidecar precedent as InFlight `flight_durations`), so canonical `reprohash` is unchanged. Unlike `inflightload` the `-sqlite` path is **required** (no hardcoded default) and opened read-only; like `inflightload` it **applies by default** in one atomic `CREATE TABLE IF NOT EXISTS` + `TRUNCATE` + `CopyFrom` transaction (`-dsn` defaults from `NOTTHOTT_DSN`/`DATABASE_URL`; pass `-dry-run` to compute and print counts without writing). Run from `head/`:
  ```bash
  cd head
  go run ./cmd/itemstatsload -sqlite <path-to-wowf-1.60.1.71619.sqlite> -dsn "dbname=<db> user=notthott host=/var/run/postgresql"
  ```
  Recipe sources (pinned commit `57d1ed6b48f46e29de409f64950ed4bc61f63a4f`): `ItemEnchantmentMgr.cpp` `GetRandomPropertyPoints` (`https://github.com/TrinityCore/TrinityCore/blob/57d1ed6b48f46e29de409f64950ed4bc61f63a4f/src/server/game/Entities/Item/ItemEnchantmentMgr.cpp`) for inventory-slot `propIndex` (wand subclass 19 on `RANGEDRIGHT` uses 3, else 0) and `RandPropPoints` quality columns (`GoodF_*` for quality 2, `SuperiorF_*` for 3/7, `EpicF_*` for 4/5/6; poor/common quality 0/1 skip); `Item.cpp` `GetItemStatValue` `value = float(StatPercentEditor) * float(randPropPoints) * 0.0001` rounded half-away-from-zero (`math.Round`); stat enum `ItemModType` (`https://github.com/TrinityCore/TrinityCore/blob/57d1ed6b48f46e29de409f64950ed4bc61f63a4f/src/server/game/Entities/Item/ItemTemplate.h`). Rows keep both `value_int` and `value_unrounded` (`REAL`) plus `stat_percent_editor`, `rand_prop_points`, and per-slot `source_field` (`ItemSparse.StatPercentEditor_<i>`) for transparent rounding provenance (`source_build = '1.60.1.71619'`, `source_table = 'ItemSparse+RandPropPoints'`). Skip rules: only `bonusStat < 0` (`-1` sentinel) is padding (`bonusStat = 0` is `ITEM_MOD_MANA` and is preserved); skip `StatPercentEditor <= 0`, rounded `value_int < 1`, poor/common quality, missing `RandPropPoints` row / non-scaling slot, and any item with nonzero `ItemSquishEraID` / `PlayerLevelToItemLevelCurveID` / `ItemLevelOffsetCurveID` (never guess curve scaling); duplicate stat types on one item keep the lowest slot index for PK uniqueness. Measured on `wowf-1.60.1.71619.sqlite`: `items_with_stats=8659`, `stat_rows=24630`, `skipped_unscored=50` (items with nonzero stat slot pairs yielding 0 positive integer stat rows). Consumers: `stat` / `stat_min` filters on `/items` HTML and `/api/v1/items` (curated case-insensitive tokens; canonical `crit` = `ItemModType` 32 `ITEM_MOD_CRIT_RATING`, with `crit_melee` 19 and `crit_spell` 21 available; HTTP 400 on invalid token or `stat_min` without `stat`; HTTP 503 `item_stats sidecar not loaded` when `stat` is requested while the sidecar table is absent). Live loader reruns into the same DB produce identical row count and sorted content MD5.

### 4. Run the head server

```bash
cd head
go run ./cmd/notthott \
  --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql" \
  --addr 127.0.0.1:8124
```

Endpoints:
- `GET /health` / `GET /healthz` — JSON DB connectivity check (`{"db":"ok","status":"ok"}`)
- `GET /debug/fields?kind=quest&id=5` — renders `v_field_provenance` rows as minimal HTML via `templ`

### 5. Development & tests

Regenerate `templ` components and rebuild `static/app.css` after editing `.templ` or `assets/app.css`:

```bash
cd head
make generate   # runs `go tool templ generate` + `$TAILWIND_BIN -i assets/app.css -o static/app.css --minify`
```

**Tailwind v4 + daisyUI 5 CSS build recipe (for S1–S4):**
- Input `assets/app.css` imports Tailwind (`@import "tailwindcss";`), vendored daisyUI CSS files (`assets/daisyui/base/*.css`, `theme/{light,dark}.css`, `components/<name>.css` — listed explicitly, no globs, no `@plugin "daisyui"`), and the `@theme inline { --color-*: var(--color-*); }` block required for Tailwind to emit `bg-base-*` / `text-primary` utility classes, plus the `[data-theme="notthott"]` token overrides.
- The 109 MB Tailwind standalone CLI binary is NOT committed to git; `$TAILWIND_BIN` defaults to `/home/ian/notthott-data/third-party-pins/tailwindcss-4.3.5/tailwindcss-linux-x64` (sha256 in `THIRD-PARTY-PINS.md`).
- Generated `static/app.css` IS committed so `go build` / `go test` work with zero Node or Tailwind CLI dependency at runtime/CI.

Run offline unit tests (no PostgreSQL required):

```bash
cd head
go build ./...
go vet ./...
go test -v ./...
```

Run including live PostgreSQL integration tests:

```bash
cd head
NOTTHOTT_DSN="dbname=oracle_v2_dev user=notthott host=/var/run/postgresql" go test -v ./...
```
