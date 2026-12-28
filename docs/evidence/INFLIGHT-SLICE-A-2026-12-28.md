# InFlight Slice A (data + `/api/v1/travel/flights`) — 2026-12-28 evidence record

Task: Kanban `t_97d2242f` (local-only chain card; no push/PR/merge/deploy).
Branch: `feat/inflight-slice-a-t_97d2242f`; base `origin/main` = `2dba4d2af404d60aaecb419fc0a9e17f31d1f04c1fa3a79452ee3d75e6c14098` (re-checked at report time: unchanged).

## Upstream pin & license

- Project: `LudiusMaximus/InFlight`, URL <https://github.com/LudiusMaximus/InFlight>, commit `38c6a71a612f9dc0b0fa756f985bc518f21d36e4`, layer label `world:inflight`.
- `Defaults.lua` sha256 `5ca83a5650f13aca1643ece94e955e641c485833ca3d6d01056b1015320ce8dd` (480,453 B); `LICENSE` sha256 `e5f058cf153f069d5b93e3742b8b9ea1013e0ba4a5248bc60414b954699ed4e3` (MIT, Copyright (c) 2009-2024 TotalPackage, 2022 Deranjata, 2025-2026 LudiusMaximus).
- Node names cross-referenced against client DB2 `TaxiNodes` in `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` (`Name_lang` column, opened read-only `mode=ro`, 101 rows; identical `TaxiNodes` 101 rows also checked in 71542 sqlite) and held PG `field_provenance_mat` (`kind='taxi_node' AND property='node_name'`, PK-indexed `entity_id = ANY($1::text[])` lookup for only the referenced node IDs).
- Attribution + verbatim MIT notice appended to `THIRD_PARTY-NOTICES.md`; `python3 scripts/doc_lint.py` exit 0. The Lua source file is NOT committed to git; `inflightload` verifies input sha256 and refuses mismatches without explicit `-allow-unpinned` (verified with a mutated copy: exit 1, sha mismatch error, zero DB writes).

## Pair parsing, Forever overlay & collision/dedup accounting (measured)

InFlight `ApplyEraTable` applies per faction (`Horde` / `Alliance`) with `defaultsFaction[src][dest] = flightTime`. For Forever (`WOW_PROJECT_CAMELOT`), `ApplyEraTable(global_classic)` runs first, then `ApplyEraTable(global_forever)` overwrites matching `(src,dest)` keys per faction.

- `global_classic` numeric pairs: Horde 459 pairs / 31 source nodes; Alliance 423 pairs / 32 source nodes → **882 raw faction pairs** (matches card's ~882 figure). 2 cross-faction shared `(src,dst)` keys have differing faction times: `(79,80)` Horde 443 vs Alliance 364, and `(80,79)` Horde 452 vs Alliance 366. Classic union = **880** distinct `(src,dst)`.
- `global_forever` numeric pairs: Horde 32 pairs / 18 source nodes; Alliance 39 pairs / 21 source nodes → **71 raw faction pairs**. Within each faction, 13 entries overwrite existing classic `(src,dest)` keys (all 13/13 change value per faction → 26 faction overwrites total, all 26 change seconds) and 32-13=19 (Horde) / 39-13=26 (Alliance) = 45 entries are new faction keys. Post-overlay per-faction totals: Horde 478, Alliance 449.
- Final cross-faction collapse to PK `(from_node, to_node)`: **924 distinct `(src,dst)` pairs** (`478 + 449 - 3 shared = 924`). 3 cross-faction shared keys: `(79,80)` (443 vs 364 → min **364**), `(80,79)` (452 vs 366 → min **366**), `(559,3242)` (37 vs 37 tie → **37**). Choice: **`min` seconds across factions** (matches reference `gen_transit.py` `inflight()` rule `durations[key] = min(seconds, durations.get(key, seconds))` and is independent of Go map iteration order). Here `min` also equals Alliance value for all 3 keys.
- Intra-section duplicate numeric `(src,dst)` keys: **0** in both real sections (parser dedups by `min` deterministically and counts collisions; unit-tested on synthetic fixture with a duplicate).
- Non-TaxiNode string-keyed gossip entries skipped: 2 named sub-tables `["Nighthaven"]` (one Horde, one Alliance, 2 skipped `string_source_tables`) containing 2 string destination entries (`["Thunder Bluff"] = 543` and `["Rut'theran Village"] = 152` → 2 skipped `string_duration_entries`). `["name"] = "..."` labels are also ignored (metadata labels, not durations). These have no numeric TaxiNode source key and are absent from `gen_transit.py`'s numeric-line parser too.

## Name join & skipped pairs (accuracy gate)

- Unique node IDs referenced by the 924 pairs: **65**. Resolved in client `TaxiNodes.Name_lang`: **65/65** (incl. Forever node IDs 3203 Rog'mar, 3242 Tainted Foothills, 3276 Farholde Keep, 559 Summit of Eternity). Resolved in PG `taxi_node` `node_name`: **65/65**. Exact-string client-vs-PG name disagreements: **0** (`name_disagreements_count: 0`, `[]`).
- Every loaded pair has non-empty `from_name` and `to_name` (client `TaxiNodes.Name_lang` preferred; PG fallback implemented; names agree 100% so fallback unused on this pin).
- `loaded_pairs`: **924** (100% of 924 post-merge pairs; target ≥95% met).
- `skipped_pairs`: **0**.
- Skipped `(from,to)` keys list: `[]`.
- `estimated` column: `false` on all 924 rows (`estimated_rows: 0`); **zero** SPF geometric 32 yd/s estimates imported.

## Sidecar idempotency & canon reprohash proof (scratch DB only, prod never written)

Scratch DB: `oracle_flight_test_97d2242f`, restored from `pg_dump -Fc` of prod `oracle_v3_f1_b777b9da` into a fresh `createdb` DB (`pg_restore --no-owner --no-privileges`). Left running and loaded for Amy/orchestrator verification:

- `staging_dsn`: `postgres://notthott@/oracle_flight_test_97d2242f?host=/var/run/postgresql`
- Migration path: `head/internal/oracle2/migrations/002_flight_durations.sql` (pure idempotent `CREATE TABLE IF NOT EXISTS` / `CREATE INDEX IF NOT EXISTS` DDL, executed inside one `pgx` transaction by `inflightload`; also safe via `psql -1 -f`).
- Loader writes only `flight_durations` (`TRUNCATE` + `tx.CopyFrom` inside the same single transaction as migration) and `flight_duration_sources` (`ON CONFLICT (layer) DO UPDATE` with `loaded_at` omitted from update so first-insert timestamp is stable).
- Two consecutive `go run ./cmd/inflightload` runs: full `SELECT * ... ORDER BY` dumps of BOTH `flight_durations` and `flight_duration_sources` (all columns including `loaded_at`) compared with `cmp` → byte-identical. Row count 924 both times.
- `oracle2.ComputeReproHash` (`go run ./cmd/reprohash -dsn <scratch>`) BEFORE migration/load:
  `{"reprohash":"b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332","statements":870588,"qualifiers":5681,"entities":172585}`
- AFTER migration + two loader runs:
  `{"reprohash":"b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332","statements":870588,"qualifiers":5681,"entities":172585}`
- `reprohash_before_after` = `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332` (unchanged, statements count 870588 unchanged; `statements`/`field_provenance_mat` never written).

## Exact commands orchestrator runs on prod at land time

From repo root at the landed sha (two commands; step 2 applies the same migration idempotently in its single transaction too, so re-running step 1 or step 2 is safe):

1. `psql -X -v ON_ERROR_STOP=1 -1 -d oracle_v3_f1_b777b9da -f head/internal/oracle2/migrations/002_flight_durations.sql`
2. `cd head && go run ./cmd/inflightload -dsn "postgres://notthott@/oracle_v3_f1_b777b9da?host=/var/run/postgresql"`

Post-step check: `go run ./cmd/reprohash -dsn "postgres://notthott@/oracle_v3_f1_b777b9da?host=/var/run/postgresql"` must still print `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332` with `statements: 870588` and `SELECT count(*) FROM flight_durations` = 924.

## API contract & OpenAPI notes

- `GET /api/v1/travel/flights` reuses server `pgxpool` via `platform.PoolFromContext(ctx)` (no per-request pool; `WithFlightTravelStore` test hook for hermetic unit tests).
- Both `from` & `to` hit: leg object (`seconds`, `duration_label`, `estimated:false`, `layer:"world:inflight"`, `source:"InFlight"`, `source_commit`, `license:"MIT"`, plain `from_name`/`to_name`, plus `from_url`/`to_url` → `/travel/nodes/<id>`; all 65 distinct node URLs verified HTTP 200 on live preview, zero 404 links).
- Both `from` & `to` miss: HTTP 200 `count:0`, `total:0`, `status:"not_found"`, `reason:"no_measured_flight_time"`, `legs:[]`.
- `?from=` / `?to=` list queries: `limit` default 50 max 200, `offset` default 0, `count` (page length) and `total` (matching rows) both returned, deterministic `ORDER BY from_node, to_node`.
- Non-numeric, negative, zero, fractional, or int-overflow `from`/`to`, and invalid `limit`/`offset` → HTTP 400 `{"error":"invalid_param","detail":...}`.
- Unmigrated / unloaded sidecar (checked via `to_regclass` and `42P01` handling in `oracle2.QueryFlightDurations`) → HTTP 200 `available:false` with `reason` and `legs:[]`, never a 500.
- OpenAPI: `/api/v1/travel/flights` + `FlightDurationLeg` + `FlightDurationsResponse` added to served `head/internal/surfaces/apiv1/openapi.json` via programmatic spec update serialized with canonical `json.dumps(spec, indent=2, ensure_ascii=False) + "\n"` (not hand-edited text), matching PR #468 (`c5f80f6`) precedent for served-only routes. `toolkit/openapi.yaml` intentionally untouched (served spec carries `/api/v1/compare`, `/api/v1/items/compare`, `/api/v1/trainers/in_place` that toolkit yaml omits; editing toolkit yaml would also break `verify_ask46_capnote.sh` `7c89177d` pin). Ran canonical `cd toolkit && /usr/bin/python3 scripts/generate_openapi_json.py` and verified `git diff --exit-code -- toolkit/` → zero drift (CI generator drift check and sha pin both pass). Updated exact surface pins in `apiv1_contract_test.go` (`want` list +1) and `quest_steps_chain_test.go` (`len(spec["paths"])` 33→34) — the two files named by house CI path gates and touched by PR #468.

## Gate outputs (real runs)

- `cd head && go build ./...` → exit 0.
- Hermetic full suite: `cd head && go test -count=1 -p 4 ./...` → exit 0 (0 FAIL lines).
- Live PG tests against scratch DB (`NOTTHOTT_DSN=postgres://notthott@/oracle_flight_test_97d2242f?host=/var/run/postgresql`):
  - `go test ./internal/surfaces/apiv1/` → `ok` 28.464s (includes `TestFlightTravelAPILivePG`).
  - `go test ./internal/oracle2/ -run TestFlightDurations` → `TestFlightDurationsLivePG` PASS (creates + drops isolated `flight_q_test_<ns>` scratch DBs, verifies `available:false` pre-migration and pre-metadata, double-migration idempotency, exact/from/to/limit queries) and `TestFlightDurationsMigrationSQLIsSidecarOnly` PASS.
- Preview server on `127.0.0.1:18531` against scratch DB:
  - Live HTTP `jsonschema` Draft 2020-12 validation against served `/api/v1/openapi.json` (`FlightDurationsResponse` for 200s, `Error` for 400): 6/6 valid.
  - 200-request latency sample across exact hit, exact miss, `from` list, `to` list, and unfiltered list (after 20-request warmup): `n=200 p50=0.955 ms p95=1.469 ms max=1.826 ms`, all 200 statuses. `perf_p95_ms` = **1.469 ms** (< 100 ms target).
  - `PORT=18532 DSN="dbname=oracle_flight_test_97d2242f user=notthott host=/var/run/postgresql" EXTERNAL_BASE="http://127.0.0.1:18531" bash scripts/verify_openapi_align.sh` → `SUMMARY pass_count=10 fail_count=0`.
- `python3 scripts/doc_lint.py` → exit 0.

## Allowlist accounting

Committed files are all card allowlisted or explicitly mandated by card acceptance criteria / house CI gates:
- Allowlisted new/migrated files: `002_flight_durations.sql`, `inflightload/main.go`, `oracle2/flight_durations.go` (+ test), `apiv1.go` (1-line route hunk), `apiv1/flight_travel_api.go` (+ test), served `apiv1/openapi.json`, `THIRD_PARTY-NOTICES.md`.
- Directly mandated companions: `inflightload/main_test.go` (card requires Go unit tests on parser fixtures), `docs/evidence/INFLIGHT-SLICE-A-2026-12-28.md` (card requires evidence doc under `docs/evidence/` with skipped pairs list), `apiv1_contract_test.go` and `quest_steps_chain_test.go` (exact 1-line surface pins required for `apiv1` test gate to pass with 34th OpenAPI path, per house CI path gates and PR #468 precedent).
- Forbidden paths (`statements` SQL writes, `AGENTS.md`, `DECISIONS-LOG.md`, `askengine/*`, `ask_api.go`, `records.go`, `oracle2/schema.sql`, `oracle2/loader.go`, `.github/workflows/ci.yml`, `head/cmd/dbverify/`): zero diffs.
