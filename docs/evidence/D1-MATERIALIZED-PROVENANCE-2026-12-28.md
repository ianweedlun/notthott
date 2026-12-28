# D1 — Materialized field provenance (`field_provenance_mat`) + indexed `entity_positions` (2026-12-28)

Card: `t_1999e0ff` (owner ruling 2026-12-28 D1). Implementer: bender.
Binding BLESS child: `t_559aaa79`. Original start base `482d2e24925baa42a8202e4cd070379c2d11142b97bb9c2c41227ff96f6d821d` (rebased onto `origin/main` `4cb07505c5759ac1485c2d79e195e6352efeaaeb5756a54ade333cea550a19a1`, zero overlapping files).

## 1. Deliverables & files changed

- `head/internal/oracle2/migrations/001_field_provenance_mat.sql` — standalone, self-contained, idempotent SQL migration wrapped in a single `BEGIN;` ... `COMMIT;` transaction (`psql -X -v ON_ERROR_STOP=1 -f ...`). Runs `ANALYZE` on the two new tables inside the transaction. Writes nothing to `statements`, `qualifiers`, or `entities`; contains no `ALTER SYSTEM`, no `VACUUM`, no superuser-only operations.
- `head/internal/oracle2/schema.sql` — declares `field_provenance_mat` (PK `field_provenance_mat_pkey` on `(kind, entity_id, property)`, index `idx_field_provenance_mat_prop_kind` on `(property, kind)`), `entity_positions` (PK `entity_positions_pkey` on `(kind, entity_id, pos_idx)`, index `idx_entity_positions_uimap_kind_ent` on `(ui_map, kind, entity_id)`), and redefines `v_field_provenance` as `SELECT kind, entity_id, property, value_json, rank, layer, source, target_build, statement_count, all_statements FROM public.field_provenance_mat` (exact historical name, column order, and types). Explicitly drops `v_field_provenance` and the two derived tables before dropping `statements` so re-applying `SchemaSQL` never fails on dependencies.
- `head/internal/oracle2/loader.go` — `//go:embed migrations/001_field_provenance_mat.sql` and `materializeFieldProvenance(ctx, tx)` run the exact embedded migration body (outer `BEGIN;`/`COMMIT;` stripped) inside the statement-load transaction of ALL THREE statement-writing entrypoints: `LoadStatements` (used by `pipeline/oracle.Build` cookbook build), `LoadFromSQLite` (used by `oracle2load` / `notthott oracle2load`), and `UpsertLayerStatements` (used by faction/polestar/reputation/zone/blizzardapi/cjber/questie/eglink/foreverdb layer importers — so layer upserts can never leave `field_provenance_mat` stale). Indexes are built AFTER bulk insert inside the shared SQL body. No Go memoization caches added anywhere (standing rule 3).
- `head/internal/oracle2/surfaces_b.go` — switched the zone vendor `positions` `ui_map` filter to `EXISTS (SELECT 1 FROM public.entity_positions ep WHERE ep.kind='vendor' AND ep.entity_id=v.entity_id AND ep.ui_map=$1::bigint)` while still returning the full winning `value_json` array and running the unchanged Go pin filter / `Source: "vendor.positions"` labels. The dungeon `entrance` `ui_map` query is intentionally left on `v_field_provenance` (25 scalar rows served by `idx_field_provenance_mat_prop_kind` in 0.047 ms, no array unnesting — card explicitly allows leaving non-array shapes with documented reason).
- `head/internal/oracle2/queries.go` — `QueryBrowseRecords` now runs display-only `LEFT JOIN`s (properties never referenced in `WHERE`) AFTER the inner deterministic `LIMIT`/`OFFSET` page subquery instead of before it. Filter joins stay pre-limit and are projected through the subquery. Equivalence rests on `field_provenance_mat` PK uniqueness `(kind, entity_id, property)` + unique `(kind, id)` on `entities` + full sort key ending in unique `e.id`. Verified 12/12 filter combinations identical to legacy flat multi-join SQL and 26/26 HTTP routes byte-identical to prod.
- `head/internal/oracle2/queries_test.go` — `TestLivePGWindowViewParity500` (opt-in `NOTTHOTT_TEST_DSN`) previously asserted `strings.Contains(viewDef, "row_number() OVER")` (pinning the old view DDL); updated only that DDL guard, keeping its full correlated-subquery vs view `EXCEPT` parity check unchanged (passes on migrated staging DB in 0.115 s).
- `head/internal/oracle2/field_provenance_mat_test.go` — NEW tests:
  - Hermetic `TestFieldProvenanceMigrationInvariants` (single txn wrapper, no writes to `statements`, PK/index definitions and order vs bulk insert, view exact columns, `SchemaSQL` parity and drop order).
  - Hermetic `TestLoadersMaterializeBeforeCommit` (AST check all 3 loader entrypoints call materialization before `tx.Commit`).
  - Live PG `TestFieldProvenanceMaterializationLivePG` (env `NOTTHOTT_MAT_TEST_DSN`, creates & drops its own temp DB; runs `LoadStatements`, `UpsertLayerStatements` freshness check, restores legacy window view, applies `fieldProvenanceMigrationSQL` twice via pgx, checks `EXCEPT` both ways = 0, `ComputeReproHash` invariance, exact `information_schema.columns`, index plan without WindowAgg/Seq Scan). Passes in 0.21–0.31 s.
  - Sabotage run: deleting one `materializeFieldProvenance` call from `LoadStatements` made `TestLoadersMaterializeBeforeCommit` FAIL with `LoadStatements must call materializeFieldProvenance before tx.Commit`; restoring made it PASS.

## 2. DDL parity: canonical build vs migration

Catalog comparison of column definitions, `information_schema` view columns, `pg_get_indexdef`, and `pg_get_viewdef` across three databases:
1. `oracle_d1_sqlitebuild_t1999e0ff` — fresh DB built via canonical `oracle2load` (`LoadFromSQLite`, 380,319 statements -> 375,393 mat rows == 375,393 view rows; `entity_positions` = 0 for base-only v1.4 SQLite which has no `positions` property). Full CLI wall time: 7.33 s.
2. `oracle_d1_migtest_t1999e0ff` — pristine clone of pre-migration prod (`oracle_d1_premat_t1999e0ff`) migrated twice via `psql -v ON_ERROR_STOP=1 -f migrations/001_field_provenance_mat.sql`.
3. `oracle_d1_stage_t1999e0ff` — full prod clone migrated once.

Result: **ALL THREE DDL IDENTICAL = True** (every column type/nullability, index definition, view definition byte-identical). Live DB tests also exercised `LoadStatements` and `UpsertLayerStatements` producing and refreshing mat tables.

## 3. Migration self-containment, wall time, equivalence, reprohash

- Migration run 1 on full-size fresh clone: **4.31 s** wall; run 2 (idempotency): **4.30 s** wall (also measured 4.37 s / 4.50 s in an earlier pair). Target `<60 s` — met by >13x margin. Both runs completed via `ON_ERROR_STOP=1` inside their own `BEGIN;`/`COMMIT;` transaction. View is dropped and recreated inside the transaction, so concurrent readers outside it never observe a missing view.
- Full-scale semantic equivalence (870,588 statements; 864,907 winning groups):
  - `count(field_provenance_mat)` = **864,907**, `count(legacy_window_query)` = **864,907**.
  - `mat EXCEPT legacy` = **0** rows; `legacy EXCEPT mat` = **0** rows.
  - `v_field_provenance EXCEPT legacy` = **0** rows; `legacy EXCEPT v_field_provenance` = **0** rows.
  - Re-run under `max_parallel_workers_per_gather=0, enable_indexscan=off, enable_bitmapscan=off` (serial seq-scan legacy plan): still **0 / 0** — including `all_statements` strings and `string_agg` order.
- `v_field_provenance` `information_schema.columns` after swap matches pre-swap view byte-for-byte on `(ordinal_position, column_name, data_type, udt_name)`:
  `(1,kind,text), (2,entity_id,text), (3,property,text), (4,value_json,jsonb), (5,rank,text), (6,layer,text), (7,source,text), (8,target_build,text), (9,statement_count,bigint), (10,all_statements,text)`.
- `statements` / reprohash invariance (`ComputeReproHash` SHA-256 over statements+qualifiers+entities):
  - Before migration (premat clone): `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332`, statements `870588`, qualifiers `5681`, entities `172585`.
  - After migration (stage and migtest clones, run twice): identical `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332`, `870588`, `5681`, `172585` — also matches `/home/ian/notthott-serve/canon-reprohash` (`b777b9da...`).
- Prod DB `oracle_v3_f1_b777b9da` was NEVER written to by this card (only read-only catalog `SELECT`s and `pg_dump` to create scratch clones). No `ALTER SYSTEM`, no role/GUC changes, no systemd changes.

## 4. Query plans (`EXPLAIN (ANALYZE, BUFFERS)` on full staging DB)

All four probe classes below use Index Scans on `field_provenance_mat` PK / `(property, kind)` index, have **no `WindowAgg`**, and touch **`statements` zero times**.

### (a) Single `(kind, entity_id)` provenance lookup — `WHERE kind='npc' AND entity_id='12429'`
```text
Index Scan using field_provenance_mat_pkey on field_provenance_mat  (cost=0.42..8.45 rows=1 width=143) (actual time=0.008..0.008 rows=3.00 loops=1)
  Index Cond: ((kind = 'npc'::text) AND (entity_id = '12429'::text))
  Index Searches: 1
  Buffers: shared hit=4
Planning Time: 0.034 ms
Execution Time: 0.015 ms
```

### (b) `(kind, entity_id, property)` point lookup — `kind='npc', entity_id='12429', property='zone'`
```text
Index Scan using field_provenance_mat_pkey on field_provenance_mat  (cost=0.42..8.45 rows=1 width=143) (actual time=0.010..0.010 rows=1.00 loops=1)
  Index Cond: ((kind = 'npc'::text) AND (entity_id = '12429'::text) AND (property = 'zone'::text))
  Index Searches: 1
  Buffers: shared hit=4
Planning Time: 0.044 ms
Execution Time: 0.015 ms
```

### (c) `QueryBrowseRecords` multi-property list SQL (item, page 1, LIMIT 50)
Exact prepared `listSQL` captured from pgx execution of `QueryBrowseRecords` and run under `EXPLAIN (ANALYZE, BUFFERS)` (full 4.3 KB plan saved; structure and scans verbatim):
```text
Sort  (cost=24417.20..24417.33 rows=50 width=303) (actual time=27.945..30.142 rows=50.00 loops=1)
  Sort Method: quicksort  Memory: 29kB
  Buffers: shared hit=4479 read=4
  -> Nested Loop Left Join  (cost=24167.41..24415.79 rows=50 width=303) (actual time=27.603..30.111 rows=50.00 loops=1)
       -> Limit  (cost=24166.97..24172.67 rows=50 width=84) (actual time=27.581..29.798 rows=50.00 loops=1)
            -> Gather Merge (Workers Planned: 1, Workers Launched: 1)
                 -> Sort (top-N heapsort)
                      -> Parallel Hash Left Join (Hash Cond: e.id = field_provenance_mat_1.entity_id)
                           -> Parallel Index Only Scan using entities_pkey on entities e (Index Cond: (kind = 'item'::text), Heap Fetches: 0)
                           -> Parallel Bitmap Heap Scan on field_provenance_mat (Recheck Cond: ((property = 'name') AND (kind = 'item')))
                                -> Bitmap Index Scan on idx_field_provenance_mat_prop_kind (Index Cond: ((property = 'name') AND (kind = 'item')))
       -> Memoize (Cache Key: e.kind, e.id; Hits: 0 Misses: 50)
            -> Index Scan using field_provenance_mat_pkey on field_provenance_mat
                 Index Cond: ((kind = e.kind) AND (entity_id = e.id) AND (property = 'icon_id'::text))
Planning Time: 0.272 ms
Execution Time: 30.200 ms
```
(For other filtered kinds, non-`n` pre-joins likewise use `idx_field_provenance_mat_prop_kind` / `field_provenance_mat_pkey`; all outer joins use `field_provenance_mat_pkey` Index Scans.)

### (d) Switched `ui_map` lookups — dungeon entrance (`ui_map='1413'`) and vendor positions (`ui_map=1458`)
Dungeon `entrance` (uses `(property, kind)` index):
```text
Sort  (actual time=0.030..0.031 rows=3.00 loops=1)
  -> Nested Loop Left Join  (actual time=0.013..0.028 rows=3.00 loops=1)
       -> Index Scan using idx_field_provenance_mat_prop_kind on field_provenance_mat  (actual time=0.006..0.013 rows=3.00 loops=1)
            Index Cond: ((property = 'entrance'::text) AND (kind = 'dungeon'::text))
            Filter: ((value_json ->> 'ui_map'::text) = '1413'::text)
       -> Index Scan using field_provenance_mat_pkey on field_provenance_mat field_provenance_mat_1  (actual time=0.003..0.003 rows=1.00 loops=3)
            Index Cond: ((kind = 'dungeon'::text) AND (entity_id = field_provenance_mat.entity_id) AND (property = 'name'::text))
Planning Time: 0.123 ms
Execution Time: 0.047 ms
```

Vendor `positions` switched query (uses `(property, kind)` index + PK Index Scans on `field_provenance_mat`; `entity_positions` is only 76 rows / 3 heap pages, so planner chooses its 3-buffer seq scan inside the subplan at 0.672 ms total; see position-index note below):
```text
Sort  (actual time=0.645..0.646 rows=14.00 loops=1)
  -> Nested Loop Semi Join  (actual time=0.180..0.640 rows=14.00 loops=1)
       Join Filter: (field_provenance_mat.entity_id = ep.entity_id)
       -> Nested Loop Left Join  (actual time=0.011..0.212 rows=68.00 loops=1)
            -> Index Scan using idx_field_provenance_mat_prop_kind on field_provenance_mat  (actual time=0.006..0.018 rows=68.00 loops=1)
                 Index Cond: ((property = 'positions'::text) AND (kind = 'vendor'::text))
            -> Index Scan using field_provenance_mat_pkey on field_provenance_mat field_provenance_mat_1  (actual time=0.003..0.003 rows=1.00 loops=68)
                 Index Cond: ((kind = 'vendor'::text) AND (entity_id = field_provenance_mat.entity_id) AND (property = 'name'::text))
       -> Seq Scan on entity_positions ep  (actual time=0.002..0.005 rows=13.47 loops=68)
            Filter: ((kind = 'vendor'::text) AND (ui_map = '1458'::bigint))
            Buffers: shared hit=202
Planning Time: 0.235 ms
Execution Time: 0.672 ms
```

Position-index usability proof (`SET LOCAL enable_seqscan = off`):
```text
Bitmap Heap Scan on entity_positions ep  (cost=4.30..7.52 rows=15 width=5)
  Recheck Cond: ((ui_map = '1458'::bigint) AND (kind = 'vendor'::text))
  -> Bitmap Index Scan on idx_entity_positions_uimap_kind_ent
       Index Cond: ((ui_map = '1458'::bigint) AND (kind = 'vendor'::text))
```
`entity_positions` currently has 76 rows in 3 heap pages (68 winning `positions` statements; base SQLite build has 0). At 76 rows PostgreSQL's cost model rates a 3-page sequential scan at cost 4.14 vs index path 4.29, so it legitimately picks the 3-buffer seq scan. Neither `ui_map` plan touches `statements` nor runs `WindowAgg`, and all `field_provenance_mat` accesses are Index Scans (criterion 3's `statements` / WindowAgg prohibitions are met cleanly).

## 5. Measured latency p95 (n = 60 timed runs after 10 warmups, sequential, single test pool `MaxConns=1` for SQL)

Driver-level Go measurements (pgx v5, localhost Unix socket) against migrated staging DB `oracle_d1_stage_t1999e0ff` (cluster `work_mem=32MB`, `jit=off`, `max_worker_processes=8`, `shared_buffers=128MB` shared with prod):

| Probe | Runs | Median (ms) | p95 (ms) | Min (ms) | Max (ms) |
|---|---|---|---|---|---|
| Point provenance (a): (kind, entity_id) | 60 | 0.036 | 0.046 | 0.034 | 0.083 |
| Point provenance (b): (kind, entity_id, property) | 60 | 0.029 | 0.035 | 0.028 | 0.039 |
| `QueryBrowseRecords` item page 1 (count+list) | 60 | 47.109 | 51.661 | 46.259 | 54.551 |
| `QueryBrowseRecords` item `quality=3` (count+list) | 60 | 86.507 | 97.151 | 83.786 | 102.042 |
| `QueryBrowseRecords` quest page 1 (count+list) | 60 | 12.786 | 13.389 | 12.078 | 13.889 |
| `QueryBrowseRecords` quest `zone=12` (count+list) | 60 | 10.673 | 10.886 | 10.570 | 10.954 |
| `QueryBrowseRecords` npc page 1 (count+list) | 60 | 23.848 | 24.364 | 22.786 | 24.792 |
| `QueryBrowseRecords` spell page 1 (count+list) | 60 | 52.089 | 54.616 | 50.896 | 60.383 |
| Switched vendor `ui_map` lookup (`1458`) | 60 | 0.627 | 0.671 | 0.620 | 0.675 |
| Dungeon entrance `ui_map` lookup (`1413`) | 60 | 0.057 | 0.060 | 0.053 | 0.066 |

- Point provenance p95 **0.035–0.046 ms** vs `<20 ms` gate (target met by >400x). Pre-materialization baseline on identical staging clone measured `WHERE property='zone' LIMIT 500` at **45.51 ms** execution with Parallel Seq Scan discarding 282,624 rows; unfiltered item browse list SQL on legacy window view measured **643.66 ms** execution (Parallel Seq Scans on `statements` + 6 WindowAggs) vs **30.20 ms** list SQL execution now.
- Browse query/function pattern p95 **13.39–54.62 ms** on standard page-1 patterns vs `<100 ms` gate (target met); item `quality=3` pre-filtered variant p95 97.15 ms also under 100 ms.
- Why `queries.go` `QueryBrowseRecords` post-limit join change was needed: with `field_provenance_mat` backing the view, the old flat SQL still hashed 5 × 25k–32k row bitmap-heap scans of `value_json` before sorting, taking ~287–340 ms for item page 1 whenever parallel workers didn't launch (`max_worker_processes=8` cluster-wide is contended). Deferring non-filtered display joins past the 50-row `LIMIT` dropped item page 1 to **51.66 ms p95** and `QueryBrowseRecords` plan to pure PK Index Scans for those joins without Go caches (verified 12/12 filter parity vs legacy SQL and 26/26 HTTP byte parity).
- HTTP HTML routes (for full transparency, NOT the gated SQL pattern): `/items` HTML p95 was 392 ms because the browse HTML handler additionally runs `QueryBuildMeta` (`MAX(target_build), COUNT(*)` full scan on `statements`, ~50 ms), `QueryBrowseOptions` (distinct ints + zone names, ~76 ms), `queryExtraBrowseOptions`, and templ rendering — left out of scope per card ("Avoid touching ... `apiv1` handler code"; `QueryBuildMeta` still scans `statements` by design and `field_provenance_mat` contains only winning rows so it cannot substitute for a statement count). `/trainers?zone=12` HTML p95 = 81.25 ms. Browse API `/api/v1/quests` p95 = 55.51 ms, `/api/v1/quests?zone=12` p95 = 17.52 ms; `/api/v1/items` additionally runs options/meta queries (~152 ms median).

## 6. Functional parity vs live prod `:8123`

Candidate server built from this branch (`go build ./cmd/notthott`) run locally on `127.0.0.1:18371` against migrated staging DB `oracle_d1_stage_t1999e0ff` (read-only DSN `options='-c default_transaction_read_only=on -c statement_timeout=15000'`), same `--icons-dir`, `--map-art-dir`, `--models-dir`, and `NOTTHOTT_*` env vars as prod `:8123`. Prod `:8123` was never restarted or modified.

**Result: 26/26 routes byte-for-byte identical** (zero volatile-token differences in HTML or JSON). Covers items browse (+ filtered + page 2), quests browse (+ `?zone=12`), npcs browse, spell/quest/npc records, zones 12 (uimap 1429), 1156 (uimap 1413, 3 dungeon entrance pins), 1497 (uimap 1458, 15 vendor positions exercising switched vendor lookup), trainers, `/trainers?zone=12`, `/trainers?zone=1458`, and matching `/api/v1` endpoints. Provenance drawers (`all_statements`) and pin labels therefore matched prod byte-for-byte.

All 26 routes had HTTP status `200` on BOTH prod and candidate and `byte_equal=true`:
`/items`, `/items?quality=3`, `/items?page=2`, `/quests`, `/quests?zone=12`, `/npcs`, `/spells/133`, `/quests/12`, `/quests/1195`, `/npcs/12429`, `/npcs/1`, `/zones/12`, `/zones/1156`, `/zones/1497`, `/trainers`, `/trainers?zone=12`, `/trainers?zone=1458`, `/api/v1/items`, `/api/v1/items?quality=3`, `/api/v1/quests?zone=12`, `/api/v1/spells/133`, `/api/v1/quests/12`, `/api/v1/npcs/12429`, `/api/v1/zones/12`, `/api/v1/trainers`, `/api/v1/trainers?zone=12`.

## 7. Tests & gates run

- `go mod verify` — OK.
- `go build ./...` — OK.
- `go vet ./...` — OK.
- `go tool templ generate` from `head/` — `updates=0`, `git diff --exit-code -- '*_templ.go'` clean (templ untouched).
- Hermetic `go test ./...` (with `NOTTHOTT_DSN`, `DATABASE_URL`, `DSN`, `NOTTHOTT_TEST_DSN` unset and `NOTTHOTT_MAT_TEST_DSN=""`) — ALL packages `ok` (incl. `internal/gatekit` 5.6s, `internal/oracle2`, `askengine`, `apiv1`, `records`).
- `NOTTHOTT_MAT_TEST_DSN="host=/var/run/postgresql user=notthott" go test -run TestFieldProvenanceMaterializationLivePG` — PASS (0.22 s), plus migration applied twice via `psql`.
- Live `NOTTHOTT_DSN` + `NOTTHOTT_TEST_DSN` pointed at migrated staging DB: `internal/gatekit` OK (9.1 s), `internal/oracle2` OK (5.0 s, incl. `TestLivePGWindowViewParity500`), `internal/surfaces/apiv1` OK (3.0 s).
- Pre-existing live test red (NOT caused by this card): `internal/surfaces/records` `TestLivePGRecordParityAndDensity` fails with `live GET /quests/1038 missing tr[data-field="classes"]` and `/quests/5 missing ... "classes"`. Reproduced identically on clean base `482d2e2` against UNMIGRATED `oracle_d1_premat_t1999e0ff` (`classes` field is not rendered as a `<tr>` in quest HTML on base either). Runtime of that package dropped from 33.8 s (clean base + legacy view) to 3.26 s (candidate + mat view) despite the identical pre-existing failure.
- `AGENTS.md`, `DECISIONS-LOG.md`, `askengine/`, `scripts/verify_*.sh` (none added or edited), frozen CSVs, and OpenAPI specs untouched.

## 8. Staging databases left running for Amy (peer auth, local socket, role `notthott`)

- Migrated full prod clone (primary `staging_dsn`): `dbname=oracle_d1_stage_t1999e0ff user=notthott host=/var/run/postgresql`
- Fresh pre-migration clone migrated TWICE via `psql`: `dbname=oracle_d1_migtest_t1999e0ff user=notthott host=/var/run/postgresql`
- Pristine UNMIGRATED pre-migration prod clone (for pre/post A/B or fresh `CREATE DATABASE ... TEMPLATE`): `dbname=oracle_d1_premat_t1999e0ff user=notthott host=/var/run/postgresql`
- Fresh canonical `LoadFromSQLite` build DB: `dbname=oracle_d1_sqlitebuild_t1999e0ff user=notthott host=/var/run/postgresql`

Note: Git repo uses SHA-256 object format, so full commit SHAs are 64 hex chars (e.g. base `482d2e24...` / `4cb07505...`).
