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
    pipeline/                 # importers, one package each (stub in R1)
    surfaces/
      debug/                  # GET /debug/fields surface + co-located fields.templ / fields_templ.go
```

## Libraries Adopted

- **PostgreSQL driver/pool:** `github.com/jackc/pgx/v5` (`v5.13.0`, `pgxpool` + `pgx.CopyFrom`)
- **HTML components:** `github.com/a-h/templ` (`v0.3.1118`, CLI pinned via `go.mod` `tool` directive)
- **HTML semantic tests:** `github.com/PuerkitoBio/goquery` (`v1.14.0`)
- **SQLite bridge reader:** `modernc.org/sqlite` (`v1.64.0`, pure-Go read-only reader for staging SQLite)
- **HTTP routing:** `github.com/go-chi/chi/v5` (`v5.5.0`, MIT) behind `platform.Route` with `chi/middleware` (`RequestID`, `Recoverer`, `Logger`, `Compress`), `/static/*` self-hosted asset serving, and `/api/v1` router mounting
- **Frontend styling & interactivity:** Tailwind CSS `v4.3.5` (MIT, standalone CLI at build time) + daisyUI `5.8.3` (MIT, vendored prebuilt CSS in `assets/daisyui/`) + htmx `2.0.11` (0BSD, vendored at `static/htmx.min.js`). See `THIRD-PARTY-PINS.md` for SHA-256 pins.

## Cookbook: Pinned Sources → Staging SQLite → PostgreSQL → Reprohash → Server

Pipeline:

```text
pinned sources ─▶ importers / oracle build ─▶ staging SQLite ─▶ oracle2load ─▶ PostgreSQL ─▶ reprohash / head server
```

### 0. Rebuild staging SQLite from pinned sources (from `ORACLE.md`)

To rebuild the staging SQLite (`oracle-<rulesver>-<date>.sqlite`) from the pinned raw source databases in `/home/ian/notthott-data/`:

```bash
notthott oracle build \
  --client /home/ian/notthott-data/wowf-1.60.1.71542.sqlite \
  --questie /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite \
  --polestar /home/ian/notthott-data/world-polestar-2026.12.1.sqlite \
  --eglink /home/ian/notthott-data/world-eglink-36695d33.sqlite \
  --out /home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite
```

Same pinned inputs + same `ORACLE_RULES_VERSION` (`1.4`) produce a logically identical staging SQLite.

### 1. Create a fresh PostgreSQL database

Local PostgreSQL 18 uses role `notthott` (peer auth mapped from `ian` → `notthott`):

```bash
createdb -U notthott oracle_v2_dev
```

### 2. Load staging SQLite into PostgreSQL

`cmd/oracle2load` calls `internal/oracle2` (which embeds `schema.sql`), applies the canonical DDL (`entities`, `statements`, `qualifiers`, `references_`, `v_field_provenance`), reads the staging SQLite read-only (`?mode=ro`), and bulk-loads via `pgx.CopyFrom`:

- Base statements: `<kind>:<id>:<property>:1` with `value_json` = canonical JSON value, `layer = 'client'`, `source = <col>_src`, `rank = 'normal'`, `target_build` from `oracle_meta`.
- Conflict statements (`oracle_conflicts`): `<kind>:<id>:<property>:c<N>` (numbered per property) with `value_json = other_value` (canonical JSON), `layer = other_layer`, `rank = 'normal'`, `source/source_commit/retrieved_at = NULL`, `target_build` from `oracle_meta`, plus qualifier `conflict_with_layer = chosen_layer` (JSON string).

```bash
cd head
go run ./cmd/oracle2load \
  --from /home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite \
  --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql"
```

Expected counts for held `oracle-v1.4-2026-12-23.sqlite`:
- `entities`: `69212`
- `statements`: `380319`
- `qualifiers`: `5560`
- `target_build`: `1.60.1.71619`

### 3. Verify reproducibility (`reprohash`)

`cmd/reprohash` computes a deterministic SHA-256 content-hash over `statements` (ordered by `guid`), `qualifiers` (ordered by `guid, qualifier`), and `entities` (ordered by `kind, id`). Rebuilding two fresh databases from the same staging SQLite must produce the exact same `reprohash`:

```bash
cd head
go run ./cmd/reprohash \
  --dsn "dbname=oracle_v2_dev user=notthott host=/var/run/postgresql"
```

#### Expected reprohash

- **Canonical reprohash (held `oracle-v1.4-2026-12-23.sqlite`, including `items.icon_id`):** `de3a7a622dd493e60e0b3f18b6f91bdce5681f955a6d6da5e2c0b6355d132630`
- *Dated note (2026-12-24, S2-FIX):* supersedes the pre-`icon_id` canonical baseline (`348,239` statements / `64,273` entities / `5d6c24660eac80265c73a6cacb403c246a895634a5e6bce5f66f316150e5b874`), adding `32,080` non-null `items.icon_id` statements (`+4,939` icon-only item entities) with `layer = 'client'` and `source = icon_src`.
- *Dated note (2026-12-24, R1-FIX):* spike baseline `4816a379…` is superseded by the canonical conflict mapping.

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
