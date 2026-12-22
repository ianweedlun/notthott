# Phase 5 validation/launch checklist

Status: validation run 02 executed with one explicit acceptance (spell 87). Public launch remains **NO-GO** until the rights matrix is re-checked (done, unchanged) and a separate explicit owner go-ahead is recorded.

## 1. Scope and evidence

- [x] Pin build (`1.60.1.71542`), locale (`enUS`), hotfix/DBCache state, and tool version: export has 1,161 tables plus `_hotfixes` (172,532 entries); DBCache status `applied` (SHA `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`); expected rows timestamped `2026-12-22T01:04:17Z`.
- [x] Select 50–100 entities: 64 (33 items, 31 spells) with a recorded selection rule (non-placeholder gear/consumables/spells; excludes placeholders and spell 128 whose Wowhead page 404s).
- [x] Capture an official source per check: source name, URL/quote, retrieved_at in `expected.run01.csv` (97 rows); harness rejects client-export sources and missing `url`/`retrieved_at`.
- [x] Do not mix layers silently: Wowhead (WotLK) 88 rows, Warcraft Wiki 9 name cross-checks, LineBr 3.3.5a used only for spell-87 triage. Wiki is current retail and was not used for item levels.
- [x] Fill `expected.template.csv` from sources: `expected.run01.csv` (97 rows, no placeholders).

## 2. Validation harness

- [x] Run `python -m validation.harness` against the read-only export.
- [x] Confirm 50–100 entities and the expected check count: 64 entities / 97 checks.
- [x] Review every mismatch: spell 87 `Windwalk` vs `Automation Mechanic Immunity`; triaged as export ID/name defect, not a source error; no other mismatches.
- [x] Confirm provenance coverage is reported per check and in the scorecard: 97/97 export provenance; `expected_source_coverage` 2 sources / 97 external rows; `scorecard-run02.md`.
- [x] Re-run after acceptance: run 02 exits `0` with 96 match / 1 accepted (`spell:87:name`) / 0 unaccepted. The report carries the acceptance reason and the mismatch CSV carries the row (`status=accepted`); the expected CSV and export were not edited.
- [x] Exit codes: `0` all non-matches explicitly accepted, `1` unaccepted findings, `2` usage/DB/acceptance error. Run 01 exited `1` before acceptance; run 02 exits `0` with acceptance; `2` covered by harness tests (missing URL, client-export source, unknown acceptance, bad reason).

## 3. Performance and load

Real-export evidence is in `RUN-LOG-real-export.md` (1.60.1.71542, 156,938,240 bytes; LIKE search p50 6.110 ms → FTS5 trigram 0.184 ms; 200-request/10-concurrency load p50 237.5 → 221.3 ms, 0 errors, search cap 20, `/api/v1/export` 404). Live measurements are in `PHASE5-MEASUREMENTS-01.md`; run 02 is in `VALIDATION-RUN-02.md` and `scorecard-run02.md`.

- [x] Benchmark detail/search on the real export (or a permissioned copy); record p50/p95/max. Item 0.082 ms, spell 0.045 ms; FTS5 search 0.218 ms vs LIKE 6.367 ms (Worn).
- [x] Review query plans; add suggested indexes only on a copy/permissioned export. Plain indexes do not help leading-wildcard `LIKE`; use the optional FTS5 trigram sidecar (`search-index` + `serve --fts-db`).
- [x] Run the load test; confirm all search counts ≤ 20 and zero unexpected errors: 0/200 errors, p50 221.3 ms, p95 451.173 ms, max 484.011 ms, cap 20, `/api/v1/export` 404.
- [x] Confirm `/api/v1/export` and bulk/asset paths still return 404 during the load test.
- [x] Record latency/error results in the scorecard; no bulk behavior introduced.
- [x] Verify per-route rate limit: fresh server, 30 × 200 then 429 with `Retry-After: 60` on `/api/v1/search`.
- [x] Verify access-log redaction: secret query token absent; path `/api/v1/search` present.
- [x] Correction intake → review: 200/200, audit shows `approved`; local turnaround 2.0 s with a deliberate 2.2 s delay (1 s audit resolution), not an SLA.
- [x] Backup/restore drill: 0.17 s copy; served copy manifest and item 25 byte-identical.
- [x] Rebuild/upgrade comparison: fixture changes build `...71542`→`...71543` and locale `enUS`→`enGB`; manifest diff flags both; row count unchanged; item 25 content diff visible in the record. Real re-export/rebuild TBD.

## 4. Packaging and self-host

- [x] Clean install: `uv venv` + `uv pip install -e ./toolkit`; `notthott` console script runs; manifest/item/spell/search/FTS smoke passes.
- [x] `notthott serve --help` exits 0; CLI exit codes verified: `serve --bogus` 2, `item 999999` 3, missing DB 2, normal item 0.
- [x] DB path, bind host/port, audit path, log path, and secondary source are explicit in `SELF-HOST.md` and `notthott serve --help`.
- [x] Backup/restore tested (0.17 s; byte-identical manifest/item); audit rotation procedure documented in `SELF-HOST.md`.
- [x] Rebuild/upgrade: manifest comparison demonstrated on a fixture (build/locale changed; row counts compared; record diff shown). Real upgrade from a new export TBD.
- [x] Self-host time recorded: 720.2 ms warm/synthetic; 928.5 ms no-cache install + 133.3 ms real-export readiness. Production TBD.
- [ ] Clean-env packaging smoke in CI on every push (`.github/workflows/ci.yml` already runs `scripts/smoke_install.sh`); confirm on the next CI run.

## 5. Observability and data boundary

- [x] Structured access logs include status/latency/path; no query strings, record data, or bodies (verified with a secret token).
- [x] Per-route rate limits active; 429 and `Retry-After` verified.
- [x] 400/404/503 contracts match the OpenAPI document (contract tests pass with test extras).
- [x] No bulk/export/asset endpoints; no SQLite/audit files committed; no client-art serving; data-boundary CI check passes.
- [x] Data-boundary check runs in CI and locally (`tests/test_data_boundary.py`, skipped only when test extras are absent).

## 6. Launch gates

- [x] Re-check the rights matrix for data, art, API, and name/domain before any public publish: re-checked 2026-12-22; unchanged; G1–G8 remain open; public launch NO-GO.
- [x] Correction turnaround and audit review process measured locally (open → approved, 2.0 s with deliberate delay); production SLA and audit rotation drill remain TBD.
- [x] Uptime/incident plan and known-gaps list prepared (`SELF-HOST.md` §9); uptime/incident data not measured (TBD).
- [ ] Separate explicit owner go-ahead recorded in this checklist or the launch record.
- [ ] Only after the go-ahead: publish data/art/API under the cleared rights basis.

**Owner go-ahead:** ____________________  Date: __________  Scope: __________

**Launch status:** NO-GO. Validation run 02 is clean with one accepted known export defect (spell 87); the dataset is not clean until that is fixed/re-exported or formally accepted by the data owner, and the rights gates G1–G8 plus the owner go-ahead remain open.

## 7. Closure

- [x] Inventory P0/P1/P2 and verify claims; account for every finding; record remaining/blocked gates: `PHASE5-CLOSURE.md`.
- [x] Full suite 66/66 with test extras; focused P0/P1/data-boundary suite 27/27; clean-env packaging smoke; CLI 0/2/3; harness run 01 exit 1 / run 02 exit 0 with acceptance.
- [ ] Owner go-ahead and rights G1–G8 remain separate; public launch NO-GO.