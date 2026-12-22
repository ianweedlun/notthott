# Phase 5 validation/launch tooling

Read-only, data-boundary-respecting tools for the 50–100 entity validation,
benchmark, and load-test work. They never modify the export and never expose a
bulk/export/asset path.

## Expected-vs-actual harness

`validation/harness.py` reads a long-format expected CSV and compares each row
with the canonical local export:

```
kind,id,field,expected,source,url,retrieved_at
item,25,name,Worn Shortsword,Blizzard client DB2,https://...,2026-12-21T...
```

- 50–100 distinct entities by default (`--min-entities` / `--max-entities`).
- Checks every expected field; reports `match`, `mismatch`, or
  `match_without_provenance`.
- Provenance coverage counts fields whose provenance status is `available`.
- Writes a JSON report and a mismatch CSV. Exit codes: `0` clean, `1` mismatches
  or unprovenanced matches, `2` usage/DB error.
- The export is opened read-only. The template is `expected.template.csv`; fill
  it from official sources before running. Do not run placeholders as data.

```sh
cd toolkit
python -m validation.harness \
  --db /path/to/export.sqlite \
  --expected expected.filled.csv \
  --out validation-report.json \
  --mismatches mismatches.csv
```

Source rules: one official source per check, recorded URL and retrieval time;
do not mix client DB2 and API layers silently; do not fill gaps with guesses.
A mismatch is a finding, not a reason to edit the export.

## Benchmark

`validation/benchmark.py` measures item/spell detail and capped search
latency. It prints query plans and index recommendations, but never writes to
the export.

```sh
python -m validation.benchmark \
  --db /path/to/export.sqlite \
  --iterations 50 \
  --item-id 25 --spell-id 1 --search-term Worn \
  --out benchmark.json
```

The capped search stays at `LIMIT 20`. If the plans show full scans, create the
suggested indexes on a copy or a permissioned export; do not add a bulk/export
endpoint to chase latency.

The default leading-wildcard path is replaced by an optional FTS5 trigram sidecar
when `--fts-db` is supplied (or when the server is started with `serve --fts-db`):

```sh
python -m notthott search-index --db /path/to/export.sqlite --out /path/to/index.sqlite
python -m validation.benchmark \
  --db /path/to/export.sqlite --fts-db /path/to/index.sqlite \
  --iterations 50 --out benchmark-fts.json
```

The sidecar is derived data (`id`/`name` only) and must be rebuilt when the export
changes. On the real 1.60.1.71542 export, `Worn` search went from 6.110 ms p50
(LIKE) to 0.184 ms p50 (FTS5); see `RUN-LOG-real-export.md`. Without the sidecar,
behavior is unchanged.

## Load test

`validation/loadtest.py` hammers the read-only routes (manifest, item detail,
spell detail, capped search) with concurrency, asserts every search result stays
within the 20 cap, and checks `/api/v1/export` still returns 404.

```sh
python -m validation.loadtest \
  --db /path/to/export.sqlite \
  --requests 100 --concurrency 10 \
  --out loadtest.json
```

It never requests `/api/v1/export`, `/api/v1/bulk`, or `/api/v1/assets/*` as
load traffic; the export path is a single negative check that must be 404.

## Phase 5 checklist and scorecard

- `PHASE5-CHECKLIST.md` — validation, performance, packaging, observability,
  data-boundary, and launch gates.
- `scorecard-template.md` — provenance coverage, uptime, correction turnaround,
  self-host time, known gaps, and the explicit owner go-ahead field.

Public launch remains NO-GO until the rights matrix is re-checked and a separate
explicit owner go-ahead is recorded. This tooling does not change that.
