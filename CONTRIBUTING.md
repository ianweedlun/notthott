# CONTRIBUTING.md — Notthott contributor guide

Notthott is a self-hostable World of Warcraft Forever (`wowf`) reference site, JSON API (`/api/v1`), and deterministic Ask service built from pinned client and world data in PostgreSQL. Its HTTP head, statement pipeline, and tests are Go/PostgreSQL in `head/` (the retired Python `toolkit/` package and `python-legacy` CI job have been removed). Repo code is licensed under **AGPL-3.0** (`LICENSE`); third-party data licenses and pins are listed in `THIRD_PARTY-NOTICES.md` and served on `/developers`.

## Documentation policy

- Exactly **7 `.md` files** exist in git: `AGENTS.md`, `CONTRIBUTING.md`, three legal/notice files (`THIRD_PARTY-NOTICES.md`, `ART-AND-TAKEDOWN-POLICY.md`, `NAME-CLEARANCE.md`), and the two `.github/ISSUE_TEMPLATE/*.md` templates (`LICENSE` is non-markdown).
- Do **not** add any other markdown files to the repository — no `docs/` evidence files, package READMEs, validation logs, manifests, or roadmap files. The doc-lint script, test, and manifest were removed; verification evidence belongs in PR descriptions and run metadata.

## Repository layout

- `head/` — Go module `github.com/ianweedlun/notthott/head`:
  - `cmd/notthott/` — main server binary (`serve` plus direct-to-PostgreSQL importers such as `world-import`, `import-polestar`, `import-eglink`, `import-cjber`).
  - `cmd/oracle2load/` — loads a staging SQLite oracle into PostgreSQL (`--from <sqlite> --dsn <pg>`).
  - `cmd/dbverify/` — schema/provenance invariants, reprohash, and DB-to-HTTP agreement checks (used by CI).
  - `cmd/reprohash/`, `cmd/inflightload/`, `cmd/itemsetdiffgen/`, `cmd/itemstatsload/` — sidecar and reproducibility helpers.
  - `internal/oracle2/` — PostgreSQL schema (`schema.sql`), migrations (`migrations/*.sql`), queries, and search. `internal/pipeline/oracle/` — oracle cookbook/rules builder (`RulesVersion` in `oracle.go`).
  - `internal/askengine/` — deterministic Ask parser/evaluator/renderers (no LLM in answer path); `eval_all_test.go` runs the live PostgreSQL eval suite.
  - `internal/render/` — global page shell, navigation/footer (`nav.go`), shared UI components; `internal/surfaces/` — page handlers, templ templates, and `apiv1` JSON API (`apiv1/openapi.json`); `internal/gatekit/` — test harness for live server/browser checks; `static/` — embedded `app.css` and JS assets.
- `head/internal/askengine/testdata/eval/` and `head/internal/surfaces/apiv1/testdata/` — live eval CSV and comparison fixtures owned by Go tests. `scripts/` holds the live truth probe (`qa_truth_probe.py` + `qa-ground-truth-v1.json`), `browser_probe.py` (invoked by Go `gatekit`), and `watch_build.py` (15-minute build-watch cron).
- `scripts/` — CI helper scripts (`run_unittest_parallel.py`, `smoke_install.sh`, `ci_change_gate.sh`). Legacy `scripts/verify_*.sh` scripts are historical — CI rejects newly added ones; write Go tests instead.
- `.github/workflows/ci.yml` — CI pipeline (`test` and `head` Go/PostgreSQL jobs).

## Prerequisites

- **Go `1.27.1`** (from `head/go.mod`); templ runs through Go tooling (`go tool templ` — version `v0.3.1118` from `go.mod`).
- **PostgreSQL 18** with `psql` client for schema and `dbverify` checks. Local PostgreSQL access is configured through `NOTTHOTT_DSN` (or `--dsn` / `DATABASE_URL`).
- **Python `>=3.10`** (CI uses `3.12`) and **LuaJIT** (`luajit` — installed in CI because an importer reads Lua tables).

## Build and run locally

```bash
cd head
go mod verify
go tool templ generate
go build -o bin/notthott ./cmd/notthott
```

Run the server (`go run ./cmd/notthott serve --help` or the built binary for current flags):

```bash
./bin/notthott serve \
  --dsn "postgres://notthott@127.0.0.1:5432/notthott?sslmode=disable" \
  --addr "127.0.0.1:8124" \
  --icons-dir ""
```

`serve` flags (verified in `head/cmd/notthott/main.go`):

- `--dsn` (or `NOTTHOTT_DSN` / `DATABASE_URL`) — required PostgreSQL connection string.
- `--addr` — listen address, default `:8124` (production uses `127.0.0.1:8123` or `:8123` per systemd unit).
- `--icons-dir` — directory of `<icon_id>.png` client icon PNGs served at `/icons/<fdid>.png` (default `/home/ian/notthott-icons`; pass `""` to disable icon serving). `IconsHandler` checks `os.Stat` per request, returns `image/png` with 7-day cache headers when a PNG file exists, and returns 404 when absent.
- `--map-art-dir` — zone map art directory (`zone/art/<id>.png`) served under `/map-art/` (optional, default `""`).
- `--models-dir` — directory containing `manifest.json` and exported 3D model sidecars served under `/model-files/` (optional, default `""`).

Only reference icon FDIDs in page `<img>` tags when the corresponding `<fdid>.png` exists in `--icons-dir`, so rows never emit broken-image requests (icons absent from the sidecar should render a clean non-`data-icon-state` slot span or no icon).

## Database setup and data loading

Apply schema and migrations to a fresh PostgreSQL database (`$NOTTHOTT_DSN`):

```bash
psql "$NOTTHOTT_DSN" -v ON_ERROR_STOP=1 -q -f head/internal/oracle2/schema.sql
psql "$NOTTHOTT_DSN" -v ON_ERROR_STOP=1 -q -f head/internal/oracle2/migrations/001_field_provenance_mat.sql
psql "$NOTTHOTT_DSN" -v ON_ERROR_STOP=1 -q -f head/internal/oracle2/migrations/002_flight_durations.sql
```

(`002_flight_durations.sql` is pure idempotent `IF NOT EXISTS` DDL and safe to run repeatedly.)

Load data through one of the real pipeline entry points:

- Staged oracle SQLite into PostgreSQL: `cd head && go run ./cmd/oracle2load --from <oracle-staging.sqlite> --dsn "$NOTTHOTT_DSN"`.
- Direct Go importers on `notthott` binary: `./bin/notthott world-import`, `import-polestar`, `import-eglink`, `import-cjber` (run `<subcommand> --help` for source directory, commit pin, and `--dry-run` flags).
- Pinned client and world exports are loaded into PostgreSQL via the Go `notthott` import and `oracle2load` commands under `head/cmd/notthott`. The legacy SQLite-based Python `toolkit/` package and its unit tests are retired.
- Quick CI fixture smoke without a client install: apply `head/cmd/dbverify/testdata/ci_provenance_fixture.sql` on top of schema + migration `001` in a test database and run `go run ./cmd/dbverify -dsn "$NOTTHOTT_DSN" -fixture` (exact expected reprohash and base-URL check commands are in the `test` job of `.github/workflows/ci.yml`).

## PostgreSQL statement model (Wikidata and Wikibase)

Wikidata's data model is Wikibase; Oracle v2 (`head/internal/oracle2/schema.sql`, embedded `SchemaSQL`) adapts it to PostgreSQL (relational entity/statement/qualifier/reference tables + JSONB + ranks + layers). Rulings: provenance lives in the DB, conflicts are rank/layer data, **one value per statement**, the renderer never assembles provenance.

**Safety:** `schema.sql` starts with `DROP ... CASCADE` — fresh/staging DBs only, never a loaded one. Agents: PostgreSQL `SELECT`-only (prod `oracle_v3_gqfill_f882c777`, `notthott_ro`, `NOTTHOTT_DSN="$(cat /home/ian/notthott-serve/agent-ro-dsn)"`); never writer DSN or DDL/DML on prod.

| Wikibase concept | PostgreSQL |
| --- | --- |
| Entity (item) | `entities(kind, id)` |
| Statement | `statements` (one value per row) |
| Qualifier | `qualifiers(guid, qualifier, value_json)` |
| Reference | `references_(guid, ref_url, ref_note)` |

### Core tables

- `entities` PK `(kind, id)`: registry. `kind` is a domain string (many kinds, not just the four browse tables); `id` is `TEXT`, negative IDs exist (`zone` `-1`) — compare as text/`CASE`, don't assume `entity_id::int` casts.
- `statements` PK `guid` (`<kind>:<id>:<property>:<n>` base, `:c<n>` conflict, e.g. `item:10057:name:1`). Subject `(kind, entity_id)`; `property` is a text field name (`name`, `positions`), not numeric `P...` IDs. `value_json JSONB NOT NULL` holds one canonical JSON value — scalar, array, or object (`positions` is an array of objects; layers can even disagree on shape, see below). `rank TEXT NOT NULL DEFAULT 'normal'` CHECK (rank IN ('preferred','normal','deprecated')) (prod currently only `normal`). `layer` is the source layer (`client`, `world:questie`, `annot:*`, `derived*`, ...; may contain colons — never split `guid` naively). Provenance: `source`, `source_commit`, `target_build` (per-layer pin), `retrieved_at`. Indexes: `idx_stmt_ent (kind, entity_id, property)`; partial trigram GIN `idx_stmt_name_trgm` on `(value_json #>> '{}') WHERE property IN ('name','title')` (`pg_trgm` created by `schema.sql`).
- `qualifiers` PK `(guid, qualifier)`: prod's only key is `conflict_with_layer` on `:cN` statements, `value_json` = competing layer as JSON string (e.g. `"world:questie"`).
- `references_` PK `(guid, ref_url, ref_note)`: reference analog in DDL, currently empty in prod — attribution/build pins live on `statements` columns.

### Winner resolution and derived projections

One field `(kind, entity_id, property)` can have many statements. The winner is **`ORDER BY rank DESC, guid ASC`** (`rank` compared as text: `preferred` > `normal` > `deprecated`; ties break on `guid`, not a layer-priority table — `client` does **not** always win. For equal-rank `:1` vs `:c1` pairs `'1' < 'c'`, so the `:1` statement sorts first; other suffixes could order differently).

- `field_provenance_mat` PK `(kind, entity_id, property)`, index `idx_field_provenance_mat_prop_kind (property, kind)`: one row per field with winning `value_json`, `rank`, `layer`, `source`, `target_build`, plus `statement_count` and `all_statements` (`<rank>:<layer>=<json> | ...` via window `string_agg` with no aggregate `ORDER BY` — segment order not guaranteed; take the winner from the row columns, never parse `all_statements`).
- `v_field_provenance`: pass-through view over `field_provenance_mat` with historical column names/order/types (Go: `oracle2.QueryFieldProvenance`).
- `entity_positions` PK `(kind, entity_id, pos_idx)`, index `idx_entity_positions_uimap_kind_ent (ui_map, kind, entity_id)`: one row per element of the winning `positions` array (JSONB or JSON-encoded string array, migration `001`), with `ui_map`, `x`/`y` (`map_x`/`x`, `map_y`/`y`), `pos_json`. Use for map queries instead of expanding `v_field_provenance` per request.

### Loading, materialization, and integrity

Every loader that writes `statements` (`LoadStatements`, `UpsertLayerStatements`, `LoadFromSQLite` in `loader.go`) calls `materializeFieldProvenance` **in the same transaction before `tx.Commit`**, running migration `001`'s body (between `BEGIN;`/`COMMIT;` via `materializeFieldProvenanceBody`) to drop/recreate `field_provenance_mat`, `entity_positions`, and `v_field_provenance` from current `statements` (repeatable; `field_provenance_mat_test.go` asserts this). `LoadStatements` applies `SchemaSQL`, truncates core tables, bulk-loads (`pgx.CopyFrom`), populates `entities` (`SELECT DISTINCT kind, entity_id FROM statements`), materializes. `UpsertLayerStatements` replaces one layer (`DELETE ... WHERE layer = $1` + insert; `entities` via `ON CONFLICT DO NOTHING`, unreferenced rows kept) and materializes. Manual DML on `statements` outside these loaders leaves the derived tables stale — never on a running DB.

`cmd/dbverify` checks provenance invariants, view/mat `EXCEPT` parity (= 0), `statement_count` parity vs `GROUP BY statements`, winner (`rank DESC, guid ASC`) parity, and reprohash (`-expected-reprohash`); DB-to-HTTP/`-fixture` are optional CI checks.

Sidecars (outside reprohash): `flight_durations`/`flight_duration_sources` (migration `002`/`head/cmd/inflightload`, idempotent `IF NOT EXISTS`, not in `schema.sql`) and `item_stats` (`head/cmd/itemstatsload` from pinned DB2 `StatPercentEditor` x `RandPropPoints`, `idx_item_stats_type_val`; absent unless loaded). Neither touches core/provenance tables.

### Reprohash

Canonical `reprohash` is lowercase hex **SHA-256** (`ComputeReproHash`, `head/internal/oracle2/queries.go`) — not the stale `md5(...)` in `schema.sql`'s trailing comment. Inputs in order: (1) `statements ORDER BY guid` as `S\0<guid>\0<kind>\0<entity_id>\0<property>\0<value_json::text>\0<rank>\0<layer>\0<COALESCE(source,'')>\0<COALESCE(source_commit,'')>\0<COALESCE(target_build,'')>\0<COALESCE(retrieved_at,'')>\n` (11 NUL-separated fields); (2) `qualifiers ORDER BY guid, qualifier`: `Q\0<guid>\0<qualifier>\0<COALESCE(value_json::text,'')>\n`; (3) `entities ORDER BY kind, id`: `E\0<kind>\0<id>\n`. Only those tables feed the hash (materialization/sidecars never change it); `retrieved_at` **is** hashed (`LoadStatements`/`UpsertLayerStatements` pass it through; `LoadFromSQLite` sets `NULL`). Prod pin: `AGENTS.md`, `/home/ian/notthott-serve/canon-reprohash`:

```bash
export NOTTHOTT_DSN="$(cat /home/ian/notthott-serve/agent-ro-dsn)"
cd head && go run ./cmd/reprohash -dsn "$NOTTHOTT_DSN"
cd head && go run ./cmd/notthott reprohash --dsn "$NOTTHOTT_DSN"
cd head && go run ./cmd/dbverify -dsn "$NOTTHOTT_DSN"   # add -expected-reprohash <64hex> to pin; -fixture is CI-fixture-only
```

### Reading examples (read-only)

Winning values + provenance for one entity:

```sql
SELECT property, value_json, layer, source, target_build, statement_count
FROM v_field_provenance
WHERE kind = 'item' AND entity_id = '2589'
ORDER BY property;
```

All statements + conflict qualifiers for a conflicted field (layers can disagree on JSON shape):

```sql
SELECT s.guid, s.rank, s.layer, s.value_json, q.qualifier, q.value_json AS qualifier_value
FROM statements s
LEFT JOIN qualifiers q USING (guid)
WHERE s.kind = 'quest' AND s.entity_id = '2' AND s.property = 'reputation_rewards'
ORDER BY s.rank DESC, s.guid ASC;
```

Conflict evidence for one field:

```sql
SELECT entity_id, property, statement_count, all_statements
FROM v_field_provenance
WHERE kind = 'item' AND entity_id = '10057' AND property = 'name';
```

JSONB idioms: `value_json #>> '{}'` gives unquoted scalar text (`value_json::text` keeps JSON quotes/spacing); `value_json -> 'key'` / `->> 'key'` extract nested JSON/text from objects. Name search matching the trigram index expression (one row per matching statement, so duplicates across layers are expected):

```sql
SELECT entity_id, value_json #>> '{}' AS name
FROM statements
WHERE property = 'name' AND (value_json #>> '{}') ILIKE '%Frostbolt%'
ORDER BY entity_id
LIMIT 10;
```

Map positions from the materialized index:

```sql
SELECT kind, entity_id, pos_idx, ui_map, x, y
FROM entity_positions
WHERE ui_map = 1458
ORDER BY kind, entity_id, pos_idx
LIMIT 5;
```

## Testing

### Go (canonical checks before pushing `head/` changes)

```bash
cd head
go tool templ generate
git diff --exit-code          # commit generated *_templ.go files so this stays clean
go build ./...
go vet ./...
env -u NOTTHOTT_DSN go test ./... -count=1
```

The hermetic suite passes without `NOTTHOTT_DSN` (package count grows — never hardcode it). Live-only tests skip when `NOTTHOTT_DSN` is unset.

### Live gates (with `NOTTHOTT_DSN` pointing at a loaded PostgreSQL DB)

```bash
# Live deterministic Ask evaluation (current suite: 442 rows, must pass 100% with 0 skips)
cd head && NOTTHOTT_DSN="<pg-dsn>" go test ./internal/askengine -run '^TestAskEvalAll302Live$' -count=1 -v

# Live truth gate (run from repo root; 9 checks)
python3 scripts/qa_truth_probe.py --base http://127.0.0.1:8123 --expect-sha <full64-code-sha>
```

Never loosen existing Ask eval expectations to make a run pass. Never write to a production PostgreSQL database (`SELECT` only; live tests use `NOTTHOTT_DSN="$(cat /home/ian/notthott-serve/agent-ro-dsn)"`).

### Live truth probe

```bash
python3 scripts/qa_truth_probe.py --base https://notthott.bot --expect-sha "$(cat /home/ian/notthott-serve/deploy.commit)"   # expect total=9 passed=9 failed=0
```


## Pull requests and merging

- Repo uses **SHA-256 Git object format** — full SHAs are **64 hex characters**.
- `main` is protected by GitHub ruleset `main-gate`: merge via **pull request with `test` and `head` status checks green, squash merge only** (`test` also locks the 7-markdown allowlist and htmx browse `hx-swap` guard).
- Branch from `origin/main` in a dedicated worktree (`git worktree add -b <branch> ../<dir> origin/main` or `/home/ian/notthott-wt/<name>`). Commit explicit paths (`git add <files>`) — never `git add -A` on a dirty tree and never commit `sketches/`.
- Never push directly to `main` or force-push. Enable auto-merge only if you do not need non-required checks to finish first; otherwise wait for all three checks to report `SUCCESS` and then merge with `gh pr merge <n> --squash --delete-branch`.
- PR descriptions state **what changed** (files/packages), **what was verified** (exact test commands and pass counts), and link any external evidence files (screenshots, reports stored outside the repo) rather than adding markdown report files.

## Production deployment and verification

In this repository's deployment environment, production runs on user units `notthott-nginx.service` (Nginx on `:8123` forwarding FastCGI to `/home/ian/notthott-nginx/run/notthott-go.sock`) and `notthott-go.service` (Go binary on that Unix socket via its `--addr unix:` drop-in — never set `--addr` to a TCP port). The deploy worktree is `/home/ian/notthott-serve/deploy` (orchestrators also follow the `notthott-land-deploy` skill cutover runbook, which checks DB `reprohash` before swapping). Build the slim **`./cmd/notthott-serve`** binary — never `./cmd/notthott` (the full CLI links SQLite and is not what prod runs). One cutover per merge batch after merge — never merge or restart while a live QA review is in progress. Offline-only PRs (only `cmd/<offline-tool>` / `internal/<pg...>` packages never imported by `notthott-serve`) do **not** need a binary swap — run `check-sha.sh "$(cat "$SERVE/deploy.commit")"` with the explicit target arg:

```bash
SERVE=/home/ian/notthott-serve
SHA=$(git -C /home/ian/projects/notthott rev-parse origin/main)
BK="$SERVE/backups/manual-$(date -u +%Y%m%dT%H%M%SZ)"; mkdir -p "$BK"
cp -p "$SERVE/go-bin/notthott-go" "$BK/notthott-go.prev"
cp -p "$SERVE/deploy.commit" "$BK/deploy.commit.prev"
cp -p "$SERVE/deploy.env" "$BK/deploy.env.prev"
cp -p "$SERVE/canon-reprohash" "$BK/canon-reprohash.prev"
git -C "$SERVE/deploy" fetch --quiet origin
git -C "$SERVE/deploy" checkout --quiet --detach "$SHA"
(cd "$SERVE/deploy/head" && go mod verify && GOFLAGS=-mod=readonly go build -ldflags="-s -w" -o "$SERVE/go-bin/notthott-go.next" ./cmd/notthott-serve)
! go version -m "$SERVE/go-bin/notthott-go.next" | grep -q 'modernc.org/sqlite'
# Preflight: live reprohash on prod DSN == canon-reprohash pin BEFORE swapping
PID=$(systemctl --user show notthott-go.service -p MainPID --value)
DSN=$(tr '\0' '\n' < /proc/$PID/cmdline | grep -A1 '^--dsn$' | tail -1)
"$SERVE/go-bin/notthott-go.next" reprohash --dsn "$DSN"
sed -i "s/^NOTTHOTT_CODE_SHA=.*/NOTTHOTT_CODE_SHA=$SHA/" "$SERVE/deploy.env"
install -m 0755 "$SERVE/go-bin/notthott-go.next" "$SERVE/go-bin/notthott-go"
sha256sum "$SERVE/go-bin/notthott-go" | awk '{print $1}' > "$SERVE/go-bin/notthott-go.sha256"
printf '%s\n' "$SHA" > "$SERVE/deploy.commit"
systemctl --user restart notthott-go.service
curl --retry 40 --retry-connrefused --retry-all-errors --retry-delay 1 -sf -o /dev/null http://127.0.0.1:8123/api/v1/manifest
bash /home/ian/notthott-serve/check-sha.sh "$SHA"        # must print "verdict MATCH"
TMPDIR=/home/ian/notthott-backups/go-tmp python3 scripts/qa_truth_probe.py \
  --base https://notthott.bot --expect-sha "$SHA"  # must print passed=9 failed=0
```

Update only the `NOTTHOTT_CODE_SHA` line in `deploy.env` — systemd stacks multiple `EnvironmentFile=` drop-ins (later files own `NOTTHOTT_RELEASE_INDEX` and sidecar settings). If `check-sha.sh` or truth probe fails, restore `notthott-go.prev` (with `install -m 0755`, never overwrite in place), `deploy.commit.prev`, `deploy.env.prev`, `canon-reprohash.prev` from `$BK`, restart `notthott-go.service`, and verify with `check-sha.sh "$OLD_SHA"`. Never push or merge direct to `main`. After merge, run `git fetch origin` and check `git log origin/main..main` before any local `main` sync so commits pushed mid-merge are never discarded.

## Self-host

A self-hosted Notthott instance needs four things outside git: a PostgreSQL 18 database loaded with statement-model data, the compiled `notthott` Go binary, optional icon/map/model sidecar directories on disk, and a reverse proxy (optional) in front of the HTTP port.

1. Build from a clean checkout (`cd head && go tool templ generate && go build -o notthott ./cmd/notthott`).
2. Create an empty PostgreSQL 18 database and apply schema + migrations (`Database setup and data loading` above), then load oracle/world data via `oracle2load` or the `notthott` import subcommands. Verify with `go run ./cmd/dbverify -dsn "<pg-dsn>"` (fixture flags in CI are for the synthetic CI fixture only — omit `-fixture` and `-expected-reprohash` on real data unless you computed the expected hash yourself).
3. Run under systemd or a process supervisor with `Restart=always`, passing explicit flags. Example production-style unit command:
   ```ini
   ExecStart=/opt/notthott/notthott serve --dsn postgresql:///notthott --addr 127.0.0.1:8123 --icons-dir /srv/notthott-icons --map-art-dir /srv/notthott-maps/zone/art --models-dir /srv/notthott-models
   ```
   In systemd drop-in overrides, the last `ExecStart=` line wins. Pass `--icons-dir ""`, `--map-art-dir ""`, or `--models-dir ""` to run without a sidecar; UI templates already handle missing icon maps (never emit broken `<img>` URLs to non-existent sidecar files).
4. Client icons in `icons-dir` are named `<icon_fdid>.png` and decoded from local WoW CASC (`BLP` to `PNG`) outside the repo; art files are never committed into git (see `ART-AND-TAKEDOWN-POLICY.md` for asset policy). Icons are private display-only client art served by the same Go process (`IconsHandler`), so no separate static icon server is needed.
5. Verify health and identity after starting: `GET /api/v1/manifest` reports `code.sha` (deployed commit), `build.version` (`1.60.1.71619` for the current pinned client), and `layers`; `python3 scripts/qa_truth_probe.py --base http://127.0.0.1:8123 --expect-sha <full64-sha>` runs the public truth gate.

## Legal, licenses, and data attribution

- Repo source code is licensed under the **GNU Affero General Public License v3 (`LICENSE`)**.
- Third-party data and tool licenses are in `THIRD_PARTY-NOTICES.md` and displayed on `/developers`. QuestieDB, ForeverDB, and other source attributions must remain visible on `/developers` and in data provenance `<details>` drawers — never strip them.
- Blizzard game names, client strings, and extracted icon/map/model art remain Blizzard Entertainment's property; art sidecars are not redistributed in this repository (`ART-AND-TAKEDOWN-POLICY.md`).
