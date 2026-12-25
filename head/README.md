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

Expected counts (canonical Go cookbook, 11+2 kinds):
- `entities`: `105039` (`spell`: 33200, `item`: 32104, `npc`: 15816, `object`: 14716, `quest`: 6362, `zone`: 1460, `item_set`: 545, `faction`: 253, `reputation`: 253, `item_source`: 121, `zone_level`: 93, `vendor`: 68, `dungeon`: 48)
- `statements`: `574280`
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

- **Canonical reprohash (D1 provenance/JSONB rebuild, 2026-12-25):** `d8610a9d4e556fa19f8f5aab9dc305cfa25058cf745a4f65e2c76c0fbdaa4439`
- *Dated note (2026-12-25, D1 RED-1/RED-5 rebuild):* supersedes `32c12b4c5dfab0533e597772db5b9f8036b9afe02a341cdb367f4d281d3e2530` (`105,039` entities / `573,612` statements / `5,560` qualifiers). Same entities, qualifiers and kind counts; statements `574,280`: +634 conflict-winner base statements (the chosen side of every conflict ledger row: npc.level 360, item_source.chance 121, zone_level.level_range 93, quest.giver_npcs 24, object.quest_links 23, quest.finisher_npcs 13) and +34 client ItemSparse statements from the pinned `wowf-1.60.1.71619.sqlite` export (5 items only in 71619). Statements now carry the importer layer (world:questie / world:polestar / world:eglink / annot:cjber) and its pinned build (1.60.1.69893 / 1.60.1.71346 / 1.60.1.71542 / 1.60.1.71542) instead of client/1.60.1.71619; array/object values are stored as JSONB arrays/objects rather than JSON strings. Two fresh rebuilds produce the identical hash.
- *Dated note (2026-12-24, S5b-STACK):* adds D7(a) statement kinds (`spell`, `item_set`, `zone`, `faction`, `reputation`, `vendor`, `dungeon`) via the Go cookbook (`105,039` entities / `573,612` statements / `5,560` qualifiers).
- *Dated note (2026-12-24, S2-FIX):* supersedes the pre-`icon_id` canonical baseline (`348,239` statements / `64,273` entities / `5d6c24660eac80265c73a6cacb403c246a895634a5e6bce5f66f316150e5b874`), adding `32,080` non-null `items.icon_id` statements (`+4,939` icon-only item entities) with `layer = 'client'` and `source = icon_src`.
- *Dated note (2026-12-24, R1-FIX):* spike baseline `4816a379…` is superseded by the canonical conflict mapping.

- **S4-C data path (decision, 2026-12-24):** `/diff` and `/data-releases` read the held diff artifact read-only (`/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite` via `modernc.org/sqlite`, env `NOTTHOTT_DIFF_DB`) and the release index JSON (`/home/ian/notthott-data/release-index-2026-12-23.json`, env `NOTTHOTT_RELEASE_INDEX`) as a pinned display layer — no diff is recomputed from PostgreSQL; unattached artifacts serve an explicit 503, never fake completeness; `/corrections` reads the append-only audit log (`corrections.jsonl`, env `NOTTHOTT_AUDIT_LOG`).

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
