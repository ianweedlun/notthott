# Real-export run log — 1.60.1.71542

Generated 2026-12-22 on the local install, with the local `DBCache.bin`
(`dbcache_status=applied`). This log records aggregate latency and counts only;
it does not publish record data or the export.

## Export used

- `forever-db export --dir <local WoW install> --out /tmp/nt-real-export --force`
- build: `wowf` / `1.60.1.71542`
- DBCache: `applied`, sha256 `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`
- tables: 1,161 ok / 0 failed; 32,080 `Item`, 25,300 `ItemSparse`,
  33,188 `Spell`, 33,191 `SpellName`
- export size: 156,938,240 bytes

## Capped search: LIKE vs optional FTS5 trigram

`notthott validation.benchmark --db <export> [--fts-db <sidecar>] --iterations 30`.

| path | query | p50 | p95 | max | results |
|---|---|---|---|---|---|
| default LIKE | `Worn` | 6.110 ms | 6.367 ms | 6.726 ms | 20/20, cap respected |
| FTS5 trigram sidecar | `Worn` | 0.184 ms | 0.218 ms | 0.529 ms | 20/20, cap respected |

FTS sidecar: 25,300 item names + 33,191 spell names, 8,122,368 bytes. It is
derived data and must be rebuilt when the export changes.

Detail endpoints are unchanged: item 25 p50 0.062 ms (max 9.677 ms on the first
cold read), spell 1 p50 0.037 ms (max 0.085 ms).

## Load test (200 requests, 10 concurrency, mixed detail/search/manifest)

| backend | p50 | p95 | max | errors | search cap | forbidden export |
|---|---|---|---|---|---|---|
| default LIKE | 237.500 ms | 449.000 ms | 523.000 ms | 0 | 20 max | 404 |
| FTS5 trigram | 221.300 ms | 451.173 ms | 484.011 ms | 0 | 20 max | 404 |

The overall load p50 improves ~16 ms, but the load mix is dominated by per-request
SQLite opens and detail/manifest traffic, not the one-fifth search share, so the
p95 difference is within noise. The search-only benchmark is where FTS pays off
(~33x on this export).

## Not proven by this log

- This is not the 50–100 entity official-source validation. The harness is tested
  on a synthetic 60-entity fixture; a real expected CSV still needs 50–100 entities
  with source/URL/retrieved_at per checked field and a mismatch report.
- No public launch, rights clearance, or owner go-ahead is implied.
