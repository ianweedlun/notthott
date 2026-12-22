# Phase 5 measurements — local self-host load (25 concurrent, 300 s)

Private spike, 2026-12-22. This is a **local load test on one machine**, not a
production uptime/SLA claim. It measures the read-only vertical slice against a
real `forever-db` export on localhost, with a single synthetic client IP. It says
nothing about production availability, incident history, network/TLS paths, or
multi-client traffic.

Scope: clean-venv packaging smoke, full test suite, and two 300 s /
25-concurrency read-only soaks against
`/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite` (wowf `1.60.1.71542`, `enUS`,
DBCache `applied`). One run uses the shipped per-IP rate limits; one uses an
explicit harness override so the latency/throughput numbers are not dominated by
429s. Both records the override and the shipped defaults in the JSON report.

## Inputs and pins

| Item | Value |
|---|---|
| Export | `/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite` |
| Size / sha256 | 156,950,528 bytes / `102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42` |
| Build / locale / DBCache | `1.60.1.71542` / `enUS` / `applied` (`5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`) |
| Repo commit | base `007ac5c` (measurement harness carried over from `d77d1cc`); this commit |
| Python | 3.14.8 (measurement venv, `uv venv` + `uv pip install -e ./toolkit[test]`) |
| Machine | 16 vCPU / 22 GB RAM, Linux, localhost |
| Server | `notthott serve` subprocess, `ThreadingHTTPServer`, single process, `127.0.0.1` |
| Search backend | default LIKE (no `--fts-db`); FTS5 is a separate optional sidecar |
| Rate limits | shipped defaults vs explicit 100,000-per-route override (see below) |

The export is opened read-only by the toolkit (`mode=ro`). Each soak computes
sha256 before and after and records `read_only_unchanged`; the raw reports are
the evidence.

## Method

### 1. Clean-venv packaging smoke

```sh
cd /home/ian/projects/notthott
bash scripts/smoke_install.sh
```

The script builds a fresh venv (or uses `uv`), installs the toolkit, runs
`notthott --help` / `serve --help`, builds a synthetic DB, checks manifest/item/
spell/search, starts the real server, and asserts 404 for `/api/v1/export` and
`/api/v1/assets/icon.png` plus 400 for `limit=21`. Result: `packaging smoke ok`.

### 2. Test suite

```sh
cd toolkit
uv pip install -e "./toolkit[test]"   # clean venv
python -m unittest discover -s tests
```

Result: `Ran 93 tests ... OK` (includes the new soak-harness test). The suite
covers the read-only/cap/404 contracts and the CLI.

### 3. Read-only soak harness

`validation/loadtest.py::run_soak` (new) differences from the old fixed-count
`run_load`:

- **Separate server process**: runs the installed `notthott serve` CLI on a
  localhost port, so the client does not share the server's process/GIL.
- **Duration-based**: runs until the deadline with `concurrency` worker threads;
  the mix is a deterministic low-discrepancy schedule (golden-ratio stride), so
  the route mix stays interleaved instead of collapsing onto one route.
- **Route mix** (default, 25% each): `/api/v1/manifest`,
  `/api/v1/items/25`, `/api/v1/spells/1`, `/api/v1/search?q=Worn&limit=20`.
  Only these four read routes are requested.
- **No bulk behavior**: `/api/v1/export`, `/api/v1/bulk`, and
  `/api/v1/assets/icon.png` are never load traffic. They are requested once
  after the run and must all be 404 (`forbidden_requests_made: 0` for load
  traffic; the three negative checks are recorded per path).
- **Cap assertion**: every 200 search response's `count` is parsed; any count
  > 20 is a `search_cap_violations` failure.
- **Read-only proof**: sha256 of the export before/after the run must match.
- **Two limit modes**:
  - *Capacity*: `--rate-limits` overrides all five read routes to 100,000 per
    60 s and `--fail-on-429` is set. This measures DB/HTTP capacity; the
    override is explicit and recorded, and is not the shipped configuration.
  - *Default limits*: no override, so the shipped per-IP budgets apply
    (search 30, manifest 30, item/spell detail 60, page 120 per 60 s). This
    documents the per-IP ceiling at 25 concurrent synthetic clients from one
    IP; 429s there are by-design rate limiting, not server errors.
- **Stats**: p50/p95/max/mean overall and for 200-only responses, per route;
  full status counts; errors (non-200/non-429), server errors (5xx), 429 count,
  error rate; max search count; per-path 404 checks; per-request CSV.

The harness is in-process-testable: `test_soak_short_duration_is_read_only_and_capped`
runs a 2 s / 4 concurrency soak against the synthetic fixture and asserts the
same invariants.

## Results

Both runs: 25 concurrent, 300 s target, real `notthott serve` subprocess, real
export, read-only (sha256 unchanged), search cap 20, `/api/v1/export`,
`/api/v1/bulk`, `/api/v1/assets/icon.png` all 404 after the run, 0 load requests
to forbidden paths.

### A. Capacity — raised rate limits (harness override), 25 conc, 300 s

Command: `--duration 300 --concurrency 25 --rate-limits '{all five read routes: 100000}' --fail-on-429`.

| Metric | Value |
|---|---|
| Requests completed | 8,294 |
| Actual duration | 300.622 s |
| Throughput | 27.590 req/s |
| Status | 200: 8,294; 429: 0; 5xx: 0 |
| Errors (non-200/non-429) | 0 |
| Search cap | max count 20, 0 violations |
| Forbidden paths | export 404, bulk 404, assets 404 |
| Export sha256 before/after | unchanged (`read_only_unchanged: true`) |
| Exit code | 0 |

Latency (all responses, all 200):

| Metric | p50 | p95 | max | mean |
|---|---|---|---|---|
| Overall | 791.375 ms | 1,312.539 ms | 1,439.419 ms | 905.358 ms |

Per route:

| Route | Requests | p50 | p95 | max |
|---|---|---|---|---|
| `item_detail` (`/api/v1/items/25`) | 2,065 | 776.347 ms | 808.582 ms | 876.339 ms |
| `spell_detail` (`/api/v1/spells/1`) | 2,073 | 765.134 ms | 798.642 ms | 851.873 ms |
| `search` (`/api/v1/search?q=Worn&limit=20`) | 2,073 | 801.421 ms | 835.105 ms | 878.888 ms |
| `manifest` (`/api/v1/manifest`) | 2,083 | 1,290.896 ms | 1,339.510 ms | 1,439.419 ms |

Repeat check: an earlier run with the same config (before the CSV timestamp
column) produced 8,121 requests, p50 808.993 ms, p95 1,342.294 ms — within
~2% on throughput and p50, so the 25-concurrency result is stable, not a
single-run artifact.

### B. Default shipped rate limits — 25 conc, 300 s

Command: same without `--rate-limits` / `--fail-on-429`. Shipped budgets:
search 30, manifest 30, item/spell detail 60, page 120 per 60 s per client IP.

| Metric | Value |
|---|---|
| Requests completed | 922,813 |
| Actual duration | 301.027 s |
| Throughput | 3,065.546 req/s (almost all 429) |
| Status | 200: 916; 429: 921,897; 5xx: 0 |
| Errors (non-200/non-429) | 0 |
| Search cap | max count 20, 0 violations |
| Forbidden paths | export 404, bulk 404, assets 404 |
| Export sha256 before/after | unchanged |
| Exit code | 0 (429 is not a failure without `--fail-on-429`) |

Latency, all responses: p50 2.416 ms, p95 3.208 ms, max 5,120.016 ms, mean
8.129 ms. Latency of the 916 × 200 responses only: p50 137.252 ms, p95
1,601.482 ms, max 3,313.148 ms, mean 448.398 ms (those 200s queue behind the
429 flood; this is not a clean capacity measurement).

Per route:

| Route | Requests | 200 | 429 | p50 (all) | p95 (all) | max (all) |
|---|---|---|---|---|---|---|
| `item_detail` | 229,779 | 306 | 229,473 | 2.417 ms | 3.213 ms | 3,313.148 ms |
| `spell_detail` | 230,704 | 304 | 230,400 | 2.415 ms | 3.211 ms | 3,074.458 ms |
| `search` | 230,703 | 153 | 230,550 | 2.417 ms | 3.205 ms | 5,120.016 ms |
| `manifest` | 231,627 | 153 | 231,474 | 2.415 ms | 3.205 ms | 3,105.663 ms |

Budget reconciliation: over 300 s the sliding 60 s windows allow roughly
5 × the per-60 s budget per route — 300 item/spell, 150 search/manifest.
Observed 200s: 306 / 304 / 153 / 153. The excess is window-boundary/sliding
effect, not a broken limiter. In other words, the default configuration's
sustained 200 rate is exactly its per-IP budget (~3.05 req/s aggregate), and
every request beyond that budget is a 429 by design.

### Reading the two datasets together

- Capacity (A) is the DB/HTTP dataset: 27 req/s at 25 concurrent, with ~0.8 s
  p50 for item/spell/search and ~1.3 s for manifest. Single-request
  measurements on the same export are far lower (item 0.082 ms, spell 0.045 ms,
  LIKE search 6.110 ms p50 — `RUN-LOG-real-export.md`), so 25-way concurrency
  is past the local knee: throughput is below the earlier 10-concurrency run
  (p50 221 ms, ~45 req/s implied) while per-request latency is ~4× higher.
  The server does not scale linearly at this concurrency on this box.
- `manifest` is the outlier because `build_manifest` runs a `COUNT` on every
  non-internal table (~1,161 tables, ~2M rows) on every request. It is rate-limited
  to 30/60 s, but it is not a cheap health endpoint; a cached manifest or a
  lighter health route would be a follow-up, not measured here.
- Default limits (B) are a rate-limit dataset, not a capacity dataset. The
  server returns ~3,065 429/s (cheap path) while sustaining only the per-IP
  budgets; the 200s are throttled to ~3.05 req/s aggregate and inherit queueing
  behind the 429 flood. 429s are the limiter working as designed, not
  unavailability.
- Neither run is an SLA: localhost, one client IP, one box, fresh process per
  run, warm OS cache, LIKE only, one build, no TLS/proxy/monitoring.

## What these numbers do and do not mean

- They are **local load** results: localhost, one machine, one client IP, fresh
  server process per run, OS page cache warm from previous runs, no TLS, no
  reverse proxy, no load balancer, no production monitoring.
- The 25 synthetic clients all share one client IP, and the rate limiter keys on
  client IP + route. The default-limits run therefore measures the **per-IP
  budget**, not 25 independent clients. A real multi-client deployment needs
  per-client addressing/proxy configuration before those defaults mean the same
  thing.
- The capacity run's raised limits are a harness override, not a recommendation
  to ship 100,000 requests/route/60 s. It isolates DB/HTTP cost from rate
  limiting.
- Uptime/availability %, incident history, sustained multi-day behavior, cold
  start after reboot, data growth, and correction throughput are not measured.
  The prior single-session measurements (PHASE5-MEASUREMENTS-01) remain
  separate and are not an SLA.
- No production SLA number is invented or implied. Any budget must be set per
  deployment from these local results plus production data.

## Reproducibility

Raw artifacts in `toolkit/validation/raw/`:

- `loadtest-25x300-capacity.json` / `.csv` — raised limits, `--fail-on-429`,
  8,294 per-request rows with `t_offset_s`.
- `loadtest-25x300-default-limits.json` — shipped defaults, full aggregates
  (922,813 requests: 916 × 200, 921,897 × 429). Its per-request CSV is 20 MB
  / 922k rows and is deliberately not committed; the JSON carries the same
  per-route/status/latency aggregates, and the capacity CSV carries per-request
  rows for the clean run. The default JSON predates the optional CSV timestamp
  column; its aggregates are unaffected by that change.

Re-run the capacity soak:

```sh
cd /home/ian/projects/notthott/toolkit
python -m validation.loadtest \
  --db /tmp/reexport-spell87/wowf-1.60.1.71542.sqlite \
  --duration 300 --concurrency 25 \
  --rate-limits '{"page":100000,"search":100000,"item_detail":100000,"spell_detail":100000,"manifest":100000}' \
  --fail-on-429 \
  --out /tmp/loadtest-capacity.json --csv /tmp/loadtest-capacity.csv
```

Re-run the default-limits soak (same command without `--rate-limits` /
`--fail-on-429`, different output paths). Exit codes: `0` when there are no
unexpected errors, the search cap holds, and all forbidden paths are 404
(and no 429 when `--fail-on-429` is set); `1` otherwise.

## Limits and blockers

- Single node, localhost, no TLS/proxy, no uptime history, no production-scale
  or multi-client load.
- One export/build (`1.60.1.71542`/`enUS`); no cross-build or data-growth run.
- Default LIKE backend; FTS5 sidecar not part of these two runs (its microbench
  is in `RUN-LOG-real-export.md`).
- 429s in the default run are the per-IP limiter, not availability failures.
- If a required dependency or deployment were unavailable, the blocker and the
  measurement that would close it would be recorded here instead of an invented
  number; none was encountered for this local run.

## Artifacts

- `toolkit/validation/raw/loadtest-25x300-capacity.{json,csv}`
- `toolkit/validation/raw/loadtest-25x300-default-limits.{json,csv}`
- `toolkit/validation/loadtest.py` (soak harness + tests)
- `toolkit/notthott/server.py` / `cli.py` (`--rate-limits` override)