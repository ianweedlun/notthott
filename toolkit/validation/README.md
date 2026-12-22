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
- Writes a JSON report and a mismatch CSV. Exit codes: `0` clean or every
  non-match explicitly accepted, `1` unaccepted findings or unprovenanced
  matches, `2` usage/DB/acceptance error.
- `--accept kind:id:field=reason` explicitly accepts one known failing check
  (repeatable, non-empty reason required). The acceptance key and reason are in
  the report; the mismatch CSV carries the row with `status=accepted`. It never
  edits the expected CSV or the export. An unknown acceptance key is a usage
  error (exit 2), so a typo cannot silently clear a finding.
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

Source rules: one external source per check, recorded URL and retrieval time;
the harness rejects client-export sources and rows missing `url` or
`retrieved_at`; do not mix client DB2 and API layers silently; do not fill gaps
with guesses. A mismatch is a finding, not a reason to edit the export. The
report includes `expected_source_coverage` (rows by source and external-row
count) alongside export provenance coverage.

**Real runs 01–03 (2026-12-22).** `expected.run01.csv` has 97 rows for 64 entities
(33 items, 31 spells), using Wowhead WotLK for 88 rows and Warcraft Wiki for
9 name cross-checks. Run 01: 96 match / 1 mismatch, 97/97 export provenance,
97/97 external expected rows, exit `1` because spell 87 in the export is named
`Windwalk` while Wowhead/LineBr identify ID 87 as
`Automation Mechanic Immunity`. Run 02 re-runs the same slice with
`--accept "spell:87:name=<reason>"`: 96 match / 1 accepted / 0 unaccepted,
97/97 provenance, exit `0`. Both are historical: the acceptance was based on a
WotLK 3.3.5a vs WoW Forever 1.60.1 version mismatch in the expectation, not an
export defect. Run 03 re-exports from the local install/DBCache (8.56 s, same
manifest counters/build key; spell 87 `Windwalk` with 50%/25% effects) and uses
`expected.run03.csv`, which changes only that row to `Windwalk` /
`WoW Forever (wow-forever.gg)` with URL/retrieved_at. With no `--accept`, run 03
passes 97/97 match, 0 mismatch, 97/97 export provenance, 97/97 external expected
rows, 3 sources, exit `0`; the mismatch CSV is header-only. The original expected
CSV, `expected.run03.csv`, and the export preserve their roles: run 01/02 remain
historical, run 03 is the clean result. See `VALIDATION-RUN-03.md`,
`VALIDATION-RUN-01.md`, `VALIDATION-RUN-02.md`, `scorecard-run01.md`,
`scorecard-run02.md`, and `scorecard-run03.md`.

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

For a duration-based soak against a real `notthott serve` subprocess (separate
process, real port, real access log), use `--duration` instead of `--requests`:

```sh
python -m validation.loadtest \
  --db /path/to/export.sqlite \
  --duration 300 --concurrency 25 \
  --out loadtest-soak.json \
  --csv loadtest-soak.csv
```

The default mix is 25% each of `/api/v1/manifest`, `/api/v1/items/25`,
`/api/v1/spells/1`, and `/api/v1/search?q=Worn&limit=20`. Only those four read
routes are requested; `/api/v1/export`, `/api/v1/bulk`, and
`/api/v1/assets/icon.png` are never load traffic and are checked once afterwards
for a 404. Every 200 search response must report `count <= 20`.

Rate limits default to the shipped per-IP budgets (search 30, manifest 30,
item/spell detail 60, page 120 per 60 s). At 25 concurrent synthetic clients
from one IP those budgets are the binding constraint and 429s are expected; that
is a rate-limit result, not a server error. To measure DB/HTTP capacity instead,
pass an explicit override (recorded in the report):

```sh
python -m validation.loadtest \
  --db /path/to/export.sqlite --duration 300 --concurrency 25 \
  --rate-limits '{"page":100000,"search":100000,"item_detail":100000,"spell_detail":100000,"manifest":100000}' \
  --fail-on-429 --out loadtest-capacity.json
```

`--fail-on-429` makes any 429 a non-zero exit; without it, 429s are reported but
do not fail the run. See `PHASE5-MEASUREMENTS-02.md` for the recorded 25×300 s
runs and their limits.

## Phase 5 checklist and scorecard

- `FIELD-SOURCE-MATRIX.md` — field-level and coverage-level source matrix for
  run 04, including every field's source/URL pattern/retrieval time, build/locale
  applicability, and explicit exclusions (8 item-quality, 15 spell-subtext).
- `VALIDATION-RUN-04.md` / `scorecard-run04.md` — clean 100-entity / 210-check
  run with no `--accept`: 210/210 match, 100% provenance, 4 sources.
- `PHASE5-CHECKLIST.md` — validation, performance, packaging, observability,
  data-boundary, and launch gates; run 01/02 historical, run 03 clean 97/97,
  run 04 clean 100/210, and the live measurements are marked.
- `PHASE5-CLOSURE.md` — P0/P1/P2 evidence inventory, verification commands,
  findings accounting, and remaining/blocked launch gates.
- `scorecard-template.md` — provenance coverage, uptime, correction turnaround,
  self-host time, known gaps, and the explicit owner go-ahead field.
- `scorecard-run03.md` — clean 97/97 run 03, fresh re-export, no `--accept`;
  `scorecard-run01.md` and `scorecard-run02.md` remain historical.
- `PHASE5-MEASUREMENTS-01.md` — raw 429/redaction/correction/backup/upgrade/self-host
  measurements and their limits.

Run 04 is the current clean validation baseline: 100 entities, 210 checks,
210/210 match, 0 mismatch, 100% provenance, and no `--accept`; it adds item
`quality` (25/33) and spell `subtext` (52/67) with the field/source matrix. The
64-entity run 03 remains the earlier clean slice. Public launch remains NO-GO
until the rights matrix is re-checked and a separate explicit owner go-ahead is
recorded. This tooling does not change that.
