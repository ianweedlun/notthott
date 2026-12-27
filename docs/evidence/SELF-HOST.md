# Notthott self-host runbook

Private/local read-only slice. This is not a public deployment guide. Launch
decisions rest with the owner; see
[OWNER-RISK-ACCEPTANCE-LAUNCH.md](OWNER-RISK-ACCEPTANCE-LAUNCH.md)
(`docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`).

Data boundary: the operator must supply their own licensed/permissioned data.
Code and schema (`AGPL-3.0-only`) can be self-hosted; data is separate. Never
distribute Blizzard client exports, bulk dumps, asset packs, or audit logs
containing submitted corrections.

## Architecture and data boundary

- **Production head:** Go + PostgreSQL (`head/cmd/notthott`, built as
  `notthott-go`).
- **Legacy slice:** the Python `toolkit/` SQLite server is preserved in
  [Appendix A](#appendix-a--legacy-pythonsqlite-toolkit-slice-not-the-production-server)
  only for legacy SQLite exports; it is **not** the production server.
- **Data outside git:** PostgreSQL databases and sidecar assets live outside
  the git repository. Operators supply their own pinned client export SQLite
  and pinned world-layer source packages (`QuestieDB`, `Polestar`, `EG Link`,
  `CJBEr`, `ForeverDB` `forever.json.gz`, and optional zone level anchors JSON).
  Never bulk-scrape external sites or commit game data/art to git.

## Prerequisites

- **Go toolchain:** Go `1.27.1` or newer (matching `head/go.mod`).
- **PostgreSQL:** PostgreSQL server with `psql`, `pg_dump`, `pg_restore`,
  `createdb`, and the `pg_trgm` extension available.
- **Utilities:** `curl`, a POSIX shell, and optionally `jq` for JSON inspection.
- **Operator-owned instance:** all build, database, and service commands below
  target the operator's own PostgreSQL instance and host.

## Step 1 — Build the Go binary (`notthott-go`)

From the repository root, verify Go module checksums and build `notthott-go`
from `head/cmd/notthott`:

```sh
mkdir -p bin
(cd head && go mod verify && GOFLAGS=-mod=readonly go build -o ../bin/notthott-go ./cmd/notthott)
./bin/notthott-go --help
```

## Step 2 — Create a fresh PostgreSQL database and schema safety

Create a dedicated PostgreSQL role and a **fresh, empty** database on your own
PostgreSQL server (run as a PostgreSQL administrator):

```sql
CREATE USER notthott WITH PASSWORD '<strong-password>';
CREATE DATABASE notthott_oracle OWNER notthott;
```

Example PostgreSQL DSNs:

- **TCP (loopback):** `dbname=notthott_oracle user=notthott host=127.0.0.1 port=5432 sslmode=disable`
  (keep passwords in `~/.pgpass` with `chmod 600 ~/.pgpass` rather than shell commands).
- **Unix socket:** `dbname=notthott_oracle user=notthott host=/var/run/postgresql`
  (uses local peer/ident or `.pgpass` authentication without TCP).

### Schema DDL and `DROP TABLE` safety warning

The canonical PostgreSQL DDL is `head/internal/oracle2/schema.sql`, embedded
into the Go binary via `head/internal/oracle2/schema.go` (`//go:embed schema.sql`,
`oracle2.SchemaSQL`).

- **Exact code behavior:** both `notthott-go oracle build`
  (`oracle2.LoadStatements` in `head/internal/oracle2/loader.go`) and
  `notthott-go oracle2load` (`oracle2.LoadFromSQLite` in
  `head/internal/oracle2/loader.go`) **apply `SchemaSQL` automatically** on the
  target PostgreSQL database and then `TRUNCATE` and bulk-load tables. You do not
  need to run `schema.sql` manually before `oracle build` or `oracle2load`.
- **CRITICAL WARNING:** `head/internal/oracle2/schema.sql` begins with:
  `DROP TABLE IF EXISTS statements, qualifiers, references_, entities CASCADE;`
  **NEVER** apply `head/internal/oracle2/schema.sql` manually to a non-empty or
  production database, and **NEVER** point `notthott-go oracle build` or
  `notthott-go oracle2load` at a live or non-empty database — it unconditionally
  drops and recreates those tables, wiping all existing data. Always target a
  **fresh empty database** (or a **new database name** for each build/upgrade).

## Step 3 — Populate and synthesize with Go cookbook (`oracle build` / `oracle2load`)

**Override maintainer defaults:** built-in flag defaults in `notthott-go`
(`--client`, `--questie-dir`, `--polestar-dir`, `--eglink-dir`, `--cjber-dir`,
`--rare-artifact`, `--zone-anchors`, and `serve --icons-dir`) point to
maintainer paths under `/home/ian/...`. Self-hosters **MUST** override these
flags with their own local paths.

Run `notthott-go oracle build` against your fresh empty PostgreSQL database:

```sh
./bin/notthott-go oracle build \
  --dsn "<pg_dsn>" \
  --client "<path/to/client-export.sqlite>" \
  --questie-dir "<path/to/questiedb>" \
  --polestar-dir "<path/to/polestar-forever-db>" \
  --eglink-dir "<path/to/eglink>" \
  --cjber-dir "<path/to/cjber>" \
  --rare-artifact "<path/to/forever.json.gz>" \
  --target-build "1.60.1.71619" \
  --retrieved-at "2026-12-26T00:00:00Z" \
  --zone-anchors "<path/to/zone-level-anchors.json>"
```

If you are loading a prebuilt staging SQLite database into PostgreSQL instead
of running the full cookbook, use `notthott-go oracle2load`:

```sh
./bin/notthott-go oracle2load \
  --dsn "<pg_dsn>" \
  --from "<path/to/staging.sqlite>"
```

**Mixed-build rule:** `--target-build` and every source input layer must match
the pinned build; record the build, upstream commit, and `--retrieved-at`
timestamp for each layer.

## Step 4 — Verify provenance hash and manifest before serving

Compute the deterministic PostgreSQL content hash (`reprohash` over
`statements`, `qualifiers`, and `entities`) and inspect the canonical manifest:

```sh
./bin/notthott-go reprohash --dsn "<pg_dsn>"
./bin/notthott-go manifest --dsn "<pg_dsn>"
```

`reprohash` is deterministic for identical inputs, rules, and target build.
Pin your expected `reprohash` after a reviewed build (or compare against a
release's published `reprohash` when all inputs and build pins match) before
switching traffic:

```sh
set -eu
expected_hash="$(tr -d '[:space:]' < /etc/notthott/expected.reprohash)"
actual_hash="$(./bin/notthott-go reprohash --dsn "<pg_dsn>" | grep -oE '[0-9a-f]{64}' | head -n 1)"
test -n "$actual_hash"
test "$actual_hash" = "$expected_hash"
```

## Step 5 — Run the Go HTTP server (`serve`)

Start the Go HTTP head bound to loopback behind a TLS-terminating reverse proxy
(such as Caddy or nginx):

```sh
./bin/notthott-go serve \
  --dsn "<pg_dsn>" \
  --addr "127.0.0.1:8124" \
  --icons-dir "<path/to/icons>" \
  --map-art-dir "<path/to/map-art>" \
  --models-dir "<path/to/models>"
```

Exact flag and sidecar directory behavior (verified against `head/cmd/notthott/main.go`):

- `--addr`: defaults to `:8124`. Set `--addr "127.0.0.1:8124"` (or another
  loopback port) when terminating TLS at a reverse proxy.
- `--icons-dir`: defaults to maintainer path `/home/ian/notthott-icons`;
  operators must pass their own directory. Missing or unreadable icon files
  return `404` on `/icons/{file}` and do **not** prevent startup.
- `--map-art-dir`: optional (`""` by default). If omitted or missing files,
  `/map-art/{file}` returns `404` and does **not** prevent startup.
- `--models-dir`: optional (`""` by default). If omitted, model sidecars are
  unwired and startup succeeds. **If `--models-dir` is passed**, `models.SetDir`
  reads `<dir>/manifest.json` at startup and **fails startup** if
  `manifest.json` is missing or invalid.
- `notthott-go serve` has **no** `--reprohash` flag; verify provenance hash
  beforehand with `notthott-go reprohash` and inspect the served `/api/v1/manifest`.

Smoke-check the running server on loopback:

```sh
curl -fsS "http://127.0.0.1:8124/api/v1/manifest"
curl -fsS -o /dev/null -w "%{http_code}\n" "http://127.0.0.1:8124/api/v1/openapi.json"
```

Both endpoints must return HTTP `200` (`manifest` includes `code.sha` and
`release` metadata).

## Step 6 — systemd unit template (optional)

Adjust paths, user, and DSN for your host. If a password or environment
override (`NOTTHOTT_DSN`) is needed, place it in `/etc/notthott/notthott.env`
with `chmod 600` rather than putting credentials in the unit file:

```ini
[Unit]
Description=Notthott Go PostgreSQL head
After=network.target postgresql.service

[Service]
Type=simple
User=notthott
EnvironmentFile=-/etc/notthott/notthott.env
ExecStart=/srv/notthott/bin/notthott-go serve --dsn "dbname=notthott_oracle user=notthott host=/var/run/postgresql" --addr 127.0.0.1:8124 --icons-dir /srv/notthott/icons
Restart=on-failure
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
```

## Backups, upgrades, rollback, and re-pin cadence

### Backup and restore verification

`pg_dump` is read-only and safe to run against your PostgreSQL database:

```sh
pg_dump --format=custom --file "/var/backups/notthott/notthott_oracle-$(date -u +%Y%m%dT%H%M%SZ).dump" "<pg_dsn>"
```

Verify backups by restoring into a **new, separate** PostgreSQL database — never
restore over the live database:

```sh
createdb -O notthott notthott_oracle_restore_test
pg_restore --dbname="dbname=notthott_oracle_restore_test user=notthott host=/var/run/postgresql" "/var/backups/notthott/notthott_oracle-YYYYMMDDTHHMMSSZ.dump"
```

### Upgrade flow (new database per build)

1. Build the new `notthott-go` binary to a versioned path (for example,
   `/srv/notthott/bin/notthott-go.<sha>`).
2. Create a **new** PostgreSQL database (for example,
   `notthott_oracle_<build>_<tag>`) — never run `oracle build` or `schema.sql`
   against the live database.
3. Run `notthott-go oracle build` (or `notthott-go oracle2load`) against the
   new database.
4. Run `notthott-go reprohash` and `notthott-go manifest` on the new database
   and confirm they match your expected pins.
5. Update your systemd unit or drop-in `--dsn` and binary path on your host,
   then reload and restart your service:

```sh
sudo systemctl daemon-reload
sudo systemctl restart notthott-go
curl -fsS "http://127.0.0.1:8124/api/v1/manifest"
```

### Rollback

Keep the previous PostgreSQL database and binary intact until the new release is
verified. To roll back, point your systemd unit or drop-in `--dsn` and
`ExecStart` back to the previous retained database and binary, run
`sudo systemctl daemon-reload && sudo systemctl restart notthott-go`, and
re-verify `GET /api/v1/manifest`.

### Build re-pin cadence

When `build-watch` detects a new Forever client build, re-pin inputs and rebuild
within one week per `GOAL.md`.

## Security and legal hygiene

- Keep PostgreSQL DSN credentials out of git and shell history (`chmod 600` on
  `/etc/notthott/notthott.env` and `~/.pgpass`).
- Bind `--addr` to `127.0.0.1` behind a TLS-terminating reverse proxy.
- The read API is credential-free with `GET`/`HEAD` CORS enabled by default;
  operators are responsible for access/rights decisions before exposing it
  publicly. There are zero external ads or trackers by design.

## Appendix A — Legacy Python/SQLite toolkit slice (not the production server)

This appendix preserves the legacy Python `toolkit/` SQLite slice documentation.
It runs against a local SQLite export and is **not** the production Go +
PostgreSQL server documented above.

### A.1 Prerequisites

- Python 3.10+ (standard library at runtime; test extras optional).
- A local `forever-db` SQLite export with `_meta`, `Item`, `ItemSparse`,
  `Spell`, `SpellName`, and `_hotfixes` (the last may be empty/absent for a
  build-only export).
- Read access to the export. The toolkit opens it read-only; never point it at
  a writable working copy you intend to keep as the source of truth.
- `curl` and a shell for smoke checks. Optional `jq` for manifest comparisons.
- No runtime dependencies, no bulk/export command, no asset serving.

Data boundary: the operator must have their own licensed/permissioned data.
Do not distribute the export, a bulk dump, or an audit log containing submitted
corrections. Code/schema can be self-hosted; data is separate.

### A.2 Install in a clean environment

```sh
cd /path/to/notthott
python3 -m venv .venv
. .venv/bin/activate
python -m pip install -e ./toolkit
notthott --help
```

For a repeatable packaging check:

```sh
bash scripts/smoke_install.sh
```

That script builds a clean venv, installs the toolkit, runs the console script,
starts `notthott serve`, checks item/spell/manifest/search, and verifies
`/api/v1/export` and `/api/v1/assets/...` return 404.

### A.3 Configuration

| Setting | Flag | Default | Notes |
|---|---|---|---|
| Database path | `--db` | required | Read-only SQLite export |
| Bind host | `--host` | `127.0.0.1` | Keep localhost unless intentionally exposed |
| Bind port | `--port` | `8000` | Pick a free port |
| Audit path | `--audit` | `corrections.jsonl` | Append-only JSONL corrections/reviews |
| Access log | `--log` | stderr | JSONL: ts/method/path/status/latency_ms/client |
| Secondary source | `--secondary-db` | none | Optional read-only second export for stale/conflict checks |
| Per-route rate limits | `--rate-limits` | shipped defaults | Optional JSON object (`route: requests per 60 s`), e.g. `{"search": 100000}`. Load-test/ops override only; the shipped per-IP defaults stay the default and are the documented ceiling. |

Bind example:

```sh
notthott serve \
  --db /var/lib/notthott/export.sqlite \
  --host 127.0.0.1 --port 8000 \
  --audit /var/lib/notthott/corrections.jsonl \
  --log /var/lib/notthott/access.jsonl
```

Do not expose `0.0.0.0` directly without a trusted reverse proxy, TLS, and a
decision about the public API rights basis. The read API is single-record only;
there is still no bulk/export/asset route.

The DB path must contain the expected tables. If it cannot be opened, API
requests return `503 {"error":"unavailable"}` rather than partial data.

### A.4 Start/stop/restart

Foreground:

```sh
notthott serve --db /var/lib/notthott/export.sqlite --audit /var/lib/notthott/corrections.jsonl
```

Ctrl-C stops it cleanly (`serve_forever` handles `KeyboardInterrupt`).

systemd example (adjust paths/user):

```ini
[Unit]
Description=Notthott read-only slice
After=network.target

[Service]
User=notthott
WorkingDirectory=/opt/notthott
ExecStart=/opt/notthott/.venv/bin/notthott serve --db /var/lib/notthott/export.sqlite --audit /var/lib/notthott/corrections.jsonl --log /var/lib/notthott/access.jsonl
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now notthott
sudo systemctl status notthott
sudo systemctl stop notthott
sudo systemctl restart notthott
```

Check the port/log before declaring healthy:

```sh
curl -fsS http://127.0.0.1:8000/api/v1/manifest
curl -fsS http://127.0.0.1:8000/api/v1/items/25
```

### A.5 Audit log: backup, rotate, restore

`corrections.jsonl` is append-only. Never edit or rewrite prior entries.

Backup:

```sh
ts=$(date -u +%Y%m%dT%H%M%SZ)
cp /var/lib/notthott/corrections.jsonl "/var/backups/notthott/corrections-$ts.jsonl"
sha256sum "/var/backups/notthott/corrections-$ts.jsonl" > "/var/backups/notthott/corrections-$ts.jsonl.sha256"
```

Rotate (start a new file, keep the old one archived):

```sh
ts=$(date -u +%Y%m%dT%H%M%SZ)
mv /var/lib/notthott/corrections.jsonl "/var/backups/notthott/corrections-$ts.jsonl"
# recreate/append continues in a new corrections.jsonl; the server opens by path per write
sha256sum "/var/backups/notthott/corrections-$ts.jsonl" > "/var/backups/notthott/corrections-$ts.jsonl.sha256"
```

Validate the JSONL before archiving:

```sh
while IFS= read -r line; do printf '%s' "$line" | jq -e . >/dev/null || exit 1; done < /var/backups/notthott/corrections-$ts.jsonl
```

Restore: stop the service, replace the audit path with the verified backup,
start, and confirm the review queue shows the expected entries. Retention is an
operator/legal decision; do not delete audit entries that are under review or
needed for an incident.

Access logs (`access.jsonl`) are operational, not the correction record. Use
the same backup/rotate pattern if policy requires them, and keep them free of
query strings, response bodies, and record data (the server logs path only).

### A.6 Rebuild/upgrade via manifest comparison

Pin the build/locale/hotfix/DBCache hash before comparing.

```sh
notthott manifest --db new-export.sqlite --summary new-summary.json > new-manifest.json
notthott manifest --db old-export.sqlite > old-manifest.json
```

Compare the canonical counters explicitly:

```sh
jq '.build, .hotfix, .tables, .export, .gaps' new-manifest.json
jq '.build, .hotfix, .tables, .export, .gaps' old-manifest.json
```

What to check:

- `build.version` / `build_key` / `locale` / `hotfix.status` / `hotfix.dbcache_sha256`.
- `tables.data_rows`, `meta_rows`, `hotfix_rows`, `ok`, `failed`.
- `hotfix.entries` and `entries_total` (upserts/deletes/reverts/ignored).
- `export.skipped_rows`, `missing_keys`, `client_keys_added`, `runtime_s`,
  `storage_bytes`; `export.note` when no summary was supplied.
- `gaps.total` and counts by status; any new gap ID is a finding, not noise.

Report changed counts and gaps explicitly. Keep the old export until the new
one is validated and the manifest diff is reviewed. Rollback = point at the old
export/backup and restart; do not mutate the old export in place.

Packaging upgrade:

```sh
python -m pip install -e "./toolkit[test]"
cd toolkit && python -m unittest discover -s tests -v
bash scripts/smoke_install.sh
```

Then restart the service and re-run the manifest comparison against the previous
release. If the DB changed, the manifest diff is the upgrade record.

### A.7 Optional FTS5 sidecar

Build a derived trigram index and point the server at it:

```sh
notthott search-index --db export.sqlite --out index.sqlite
notthott serve --db export.sqlite --fts-db index.sqlite ...
```

The index is derived data: back up the export, not a hand-maintained index, and
rebuild the index after restoring the export or after any export change. If the
sidecar is missing/unreadable, search returns `503` instead of falling back to
stale results. The default LIKE path remains available when `--fts-db` is omitted.

### A.8 Secondary source / stale-conflict checks

Optional:

```sh
notthott serve --db primary.sqlite --secondary-db secondary.sqlite ...
```

The secondary export is read-only and must be licensed/permissioned for the
comparison. The server marks records `conflicting` when field values differ or
`stale` when build/locale/hotfix differ, keeps client values primary, and
surfaces the secondary values for review. It never invents a value or silently
picks a winner. Search and manifest remain primary-source unless explicitly
extended.

### A.9 Uptime and incident notes

This is a single-node local slice; no SLA is implied. Track and alert on:

- Availability: `/api/v1/manifest` returns 200; alert after 3 consecutive failures or any 5xx burst.
- Latency: p95 detail/search; investigate sustained p95 above the local budget.
  The 200-request/10-concurrency run measured 451 ms p95. The 25-concurrency/
  300 s capacity run (raised rate limits) measured 1,312 ms p95 overall, with
  `/api/v1/manifest` at 1,339 ms p95 because it counts every table per request.
  With the shipped per-IP limits, 25 concurrent clients from one IP get 429 by
  design (~3.05 req/s aggregate sustained), so that run is not a capacity
  number. Set the budget per deployment; see `PHASE5-MEASUREMENTS-02.md`.
- Errors: 5xx rate, 429 rate, and 503 cases (DB/index unavailable). A 503 is a health signal, not a silent fallback.
- Corrections: open count, age of oldest open correction, review lag, and audit write failures.
- Data boundary: backup/restore drill results, audit log integrity, and any unexpected export/asset route (must be 404).

Incident roles: operator (self-host/restore), reviewer (correction queue), owner (launch/legal/rights). Severity: SEV1 data unavailable or a data-boundary leak; SEV2 degradation or search index 503; SEV3 correction backlog/operational issue.

Rollback: stop the service, point `--db` at the previous export/backup (keep the old export), restart, and verify `/api/v1/manifest` and one known detail record. The audit log is append-only; do not rewrite it. Backups should be encrypted at rest and access-restricted; correction text is sensitive even though the access log contains path only.

Known gaps: single node, no TLS/reverse proxy configured here, no uptime history, no production-scale load test, spell 87 remains an export defect, the validation slice is 64 entities, and hotfix entries have no DBCache replay. Record actual incident/uptime data separately; this section is a plan, not a measurement.

### A.10 Troubleshooting

- `503 unavailable`: DB path wrong/unreadable, or the export lacks tables. Fix
  the path/permissions; do not run with a partial DB.
- `404` on `/api/v1/export`, `/api/v1/bulk`, `/api/v1/assets/*`: expected; these
  routes do not exist by design.
- `400` on search: missing/blank `q`, non-integer `limit`, or `limit` outside
  1..20. The cap is 20; `limit=21` is rejected, not truncated.
- `429 rate_limited`: per-route sliding window exceeded; honor `Retry-After`.
- `notthott item ...` exits `3` for `not_available`, `2` for DB/usage errors,
  `0` on success. `notthott serve --help` exits `0`.

### A.11 Public launch

The legal-gate structure (G1–G8) was removed by owner decision on 2026-12-22;
see `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`. Launch decisions rest with the owner.
This runbook does not grant rights or clear a public deployment.

### A.12 Free API + embeddable tooltips (v0)

The read API is public and credential-free: no API key, no cookies, no
analytics. CORS allows `GET`/`HEAD` only. The machine-readable contract is
served at `/api/v1/openapi.json` (generated from `toolkit/openapi.yaml`; after
editing the YAML, regenerate with
`python toolkit/scripts/generate_openapi_json.py` — the contract tests fail
if the generated JSON drifts).

Embed tooltips on any page by loading the script and marking links with a
`data-notthott="kind:id"` attribute (five live kinds: `item`, `spell`,
`quest`, `npc`, `object`):

```html
<script src="https://notthott.example/embed/tooltips.js" defer></script>
<a href="https://notthott.example/items/19019" data-notthott="item:19019">Thunderfury</a>
<a href="https://notthott.example/spells/1" data-notthott="spell:1">A spell</a>
<a href="https://notthott.example/quests/9001" data-notthott="quest:9001">A quest</a>
<a href="https://notthott.example/npcs/111" data-notthott="npc:111">An NPC</a>
<a href="https://notthott.example/objects/555" data-notthott="object:555">An object</a>
```

On hover/focus (first tap on touch screens) the script fetches that record's
JSON (`GET /api/v1/<kind>s/<id>`) from the same origin that served
`tooltips.js`, credentials omitted, and renders the name (quality-coloured
for items, from the record's own `quality_id`), key facts, and the
attribution line linked to the record page:
`Data: Notthott · WoW: Forever 1.60.1.71542`. An unknown ID renders an
explicit "Not available in this build" tooltip. Self-hosters keep the shipped
per-route rate limits; the script caches per page load and makes no other
requests. Docs page: `/embed`.
