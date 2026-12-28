# Trainers in_place performance remediation — 2026-12-28

Remediates BACKLOG 7 (BACKLOG 6 slice 1 perf red). BLESS refused candidate
`261099ae` at p95 305 ms against the <100 ms target.

## Measured cause

The per-request PG winning-view query joined `public.v_field_provenance` for
zone names (`zn.kind='zone' AND zn.property='name'`):

- joined statement: **300.7 ms** (psql `\timing`, 502 rows; the view has no
  index on `entity_id`/`property`, so the join re-scanned 864,907 rows);
- winning labels+zones only (no zn join): **23.2 ms**;
- separate 30-id zone-name fetch: **3.6 ms**.

The page/API also opened the pinned sqlite export and ran the facets query
(~2 ms each); those were not the bottleneck.

## Fix (code commit `54e90da7d20328d96e3f66259e88881794d06996372bb47f87c597571e95b7fa`)

- `head/internal/oracle2/trainers_in_place.go`
  - removed the zn join from `trainersInPlacePGQuery`; the winning-view query
    now returns labels+zones only, and zone names come from the separate
    30-id `QueryZoneNamesFor` fetch (rows and facets both use that map, so
    provenance/labels are unchanged);
  - `QueryTrainersInPlacePG` memoized per build pin (PG build
    `1.60.1.71619` + export SHA) with single-flight cold compute and error
    invalidation;
  - `QueryZoneNamesFor` memoized per build pin + id set the same way.
- `head/internal/oracle2/trainers_in_place_cache_test.go` — unit tests for
  pin-keyed caching, refetch on a new pin, and error invalidation (a failed
  fetch evicts the entry so the next request retries instead of serving
  stale data).

## Parity / no-regression

- HTML and API bodies **byte-identical** to the refused candidate for 9 URL
  variants (first page, page 2/page_size 5, page_size 60, zone 1519, zone 40
  honest zero, zone unknown, zone 0, invalid zone 400, name+label; plus API
  page/zone/invalid variants). Status codes and bodies match.
- Full CI-mode `env -u NOTTHOTT_DSN -u DATABASE_URL -u DSN go test -count=1
  ./...` → exit 0 (hermetic, no live DSN).
- No rendered copy/classes/geometry changed; the HTML is byte-identical, so
  the density reading is unchanged (no budget edit).

## Live measurements (127.0.0.1:18123, same DSN/export, 200–500 req)

| route | conc | p50 | p95 | p99 | max |
| --- | --- | --- | --- | --- | --- |
| `/trainers/in_place` | 1 | 9.9 ms | 12.7 ms | 16.9 ms | 18.0 ms |
| `/trainers/in_place` | 5 | 18.3 ms | 26.8 ms | 29.7 ms | 30.8 ms |
| `/trainers/in_place` | 10 | 31.6 ms | 36.6 ms | 47.4 ms | 54.6 ms |
| `/trainers/in_place` | 20 | 64.7 ms | 82.8 ms | 101.6 ms | 108.3 ms |
| `/api/v1/trainers/in_place` | 10 | 30.8 ms | 35.6 ms | 45.5 ms | 48.6 ms |

Prior candidate under the same loader: ~305 ms per request (BLESS figure);
conc 10 measured 613 ms p95. Fixed: p95 12.7 ms sequential, 36.6 ms at
conc 10, 82.8 ms at conc 20.

## Cache contract

Per-process and keyed to the pinned build/export. A new build is deployed with
a process restart, which rebuilds the cache; a fetch error evicts the entry so
the next request retries rather than serving stale data. The returned maps are
read-only after construction; callers must not mutate them.