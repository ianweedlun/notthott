# Notthott

Notthott is a provenance-first, open-source (AGPL-3.0-only) reference for WoW:
Forever — items, spells, quests, NPCs, dungeons, item sets, zones, travel, and
more, each field shown with its build, source, and layer — plus a deterministic
Ask interface (`/ask` and `/api/v1/ask`) that answers from that data with an
inspectable trace rather than generating freeform text. Any value it cannot
source is reported as missing rather than filled in.

Live reference instance: `https://notthott.weedlun.me` (also served at
`https://notthott.bot`). Free, keyless JSON API documented at `/api/v1/openapi.json`.

## Disclaimer

Notthott is an independent, non-commercial fan project. It is not affiliated with, endorsed by, or sponsored by Blizzard Entertainment, Inc., Wowhead, or Thottbot. World of Warcraft and Blizzard Entertainment are trademarks or registered trademarks of Blizzard Entertainment, Inc. in the U.S. and/or other countries. Game data and other marks are the property of their respective owners. Values are shown with per-record build/locale/hotfix/source provenance; missing data is reported as missing.

## Licensing and data boundary

- **Code:** AGPL-3.0-only (see `LICENSE`). If you host a modified version for
  others to use over a network, you must make its source available to those users.
- **Blizzard client data:** display-only, and **not in git**. Operators supply
  their own client export; no Blizzard data is committed to this repository and
  there is no bulk export or asset pack. Public-hosting and launch decisions rest
  with the owner (see `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`).
- **World and community data layers** (quests, NPCs, positions, flight times,
  etc.): sourced from upstream community projects outside git — each with an
  explicit layer label, pinned upstream commit, and license recorded in
  `THIRD_PARTY-NOTICES.md` (for example QuestieDB, Polestar, and MIT-licensed
  InFlight for measured flight durations in the `world:inflight` layer). Some
  upstream datasets carry restrictive or unlicensed historical contributions and
  are never redistributed from this repo.

## Architecture

Production serving is **Go + PostgreSQL** (`head/`). The Python `toolkit/`
SQLite server is legacy only (kept for SQLite exports and validation schemas);
it is **not** the production server.

## Running your own instance (build + PostgreSQL)

Prerequisites: Go `1.27.1` (matching `head/go.mod`) and PostgreSQL 18 (`psql`,
`pg_dump`/`pg_restore`, `createdb`, `pg_trgm`).

1. Build the Go server binary:

   ```sh
   (cd head && go mod verify && GOFLAGS=-mod=readonly go build -o ../bin/notthott-go ./cmd/notthott)
   ```

2. Load a fresh, empty PostgreSQL database from operator-owned inputs (never point
   loaders at a live or non-empty database — they drop and recreate core tables):

   ```sh
   ./bin/notthott-go oracle2load --dsn "<pg_dsn>" --from "<path/to/staging.sqlite>"
   ```

   Or run the full cookbook load (`notthott-go oracle build`) from your own client
   SQLite export and upstream world-layer directories. Full exact flags, safety
   warnings, icon/map-art sidecar flags, and backup procedures are in
   [docs/evidence/SELF-HOST.md](docs/evidence/SELF-HOST.md) — built-in defaults
   point to maintainer paths under `/home/ian/...` and **must be overridden**
   with your own paths.

3. Optional community sidecar layer — InFlight measured flight durations
   (`MIT`, into separate `flight_durations` tables without changing `statements`):

   ```sh
   (cd head && go build -o ../bin/inflightload ./cmd/inflightload)
   ./bin/inflightload -dsn "<pg_dsn>" -input "<InFlight Defaults.lua>" -license "<InFlight LICENSE>" -sqlite "<client-export.sqlite>"
   ```

4. Verify content hash and start the server:

   ```sh
   ./bin/notthott-go reprohash --dsn "<pg_dsn>"
   ./bin/notthott-go serve --addr 127.0.0.1:8123 --dsn "<pg_dsn>" --icons-dir "<icons-dir>" --map-art-dir "<map-art-dir>"
   ```

## Tests and CI provenance gates

- Hermetic Go tests and build checks: `(cd head && go build ./... && go vet ./... && go test ./...)`.
- CI's required `test` job starts a `postgres:18` service, loads a synthetic
  provenance fixture, applies the D1 materialized provenance migration, and runs
  `head/cmd/dbverify` to assert SQL provenance invariants (winner/rank selection,
  `statement_count` consistency, zero provenance-less rows), deterministic
  `reprohash`, and DB↔HTTP agreement against a running test server. To run those
  same DB checks against a local PostgreSQL database:

  ```sh
  (cd head && go run ./cmd/dbverify -dsn "<pg_dsn>" -expected-reprohash "<expected-reprohash-hex>")
  ```

- Live PG integration tests read `NOTTHOTT_DSN` and are read-only when run with a
  read-only PostgreSQL role/session. Never point tests or migrations at a live
  production database with write access.

## Repository layout

- `head/` — production Go server, surfaces, Ask engine, oracle PostgreSQL loader
  (`cmd/oracle2load`), sidecar loaders (`cmd/inflightload`), and provenance CI
  checker (`cmd/dbverify`).
- `head/internal/oracle2/schema.sql` — canonical PostgreSQL DDL (embedded in the
  binary; applies automatically in loaders on fresh databases).
- `toolkit/` — legacy Python CLI/SDK, OpenAPI validation schema, and validation
  harness (see `toolkit/README.md`).
- `PLAN.md` — plan of record and build pins.
- `DESIGN.md` — site design language and house interaction conventions.
- `FEATURES.md` — parity matrix and roadmap against ForeverDB (`§4` is the sole
  parity tracker).
- `THIRD_PARTY-NOTICES.md` — upstream sources and licensing notices.

## Honest limits

- **Pinned build:** data is pinned to Forever build `1.60.1.71619`, enUS,
  single-locale. Other builds and locales are not covered.
- **Operator-supplied data:** databases and client art live outside git and are
  not redistributed; operators supply their own inputs.
- **Honest gaps over estimates:** fields without held evidence are marked missing
  or `not recorded` (and estimates are explicitly labelled as estimates) rather
  than invented.
