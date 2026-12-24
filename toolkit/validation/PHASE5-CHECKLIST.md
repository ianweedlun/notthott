# Phase 5 validation/launch checklist

Status: validation run 02 executed with one explicit acceptance (spell 87). Launch decisions rest with the owner; the legal-gate structure was removed by owner decision on 2026-12-22 (`docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`).

## 1. Scope and evidence

- [x] Pin build (`1.60.1.71542`), locale (`enUS`), hotfix/DBCache state, and tool version: export has 1,161 tables plus `_hotfixes` (172,532 entries); DBCache status `applied` (SHA `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`); expected rows timestamped `2026-12-22T01:04:17Z`.
- [x] Select 50–100 entities: run 03 used 64 (33 items, 31 spells) with a recorded selection rule (non-placeholder gear/consumables/spells; excludes placeholders and spell 128 whose Wowhead page 404s); run 04 expands to 100 (33 items, 67 spells) by adding 36 new ranked spells.
- [x] Capture an official source per check: source name, URL/quote, retrieved_at in `expected.run01.csv` (97 rows); harness rejects client-export sources and missing `url`/`retrieved_at`.
- [x] Do not mix layers silently: Wowhead (WotLK) 88 rows, Warcraft Wiki 9 name cross-checks, LineBr 3.3.5a used only for spell-87 triage. Wiki is current retail and was not used for item levels.
- [x] Fill `expected.template.csv` from sources: `expected.run01.csv` (97 rows, no placeholders).

## 2. Validation harness

- [x] Run `python -m validation.harness` against the read-only export.
- [x] Confirm 50–100 entities and the expected check count: run 03 was 64 entities / 97 checks; run 04 is 100 entities / 210 checks (33 item names + 33 item levels + 25 item qualities; 67 spell names + 52 spell subtexts).
- [x] Review every mismatch: run 01/02 spell 87 `Windwalk` vs `Automation Mechanic Immunity` was a WotLK 3.3.5a vs WoW Forever 1.60.1 version mismatch in the expectation, not an export defect; corrected in run 03. No other mismatches.
- [x] Confirm provenance coverage is reported per check and in the scorecard: run 03 was 97/97 export provenance, 2 sources / 97 external rows; run 04 is 210/210 export provenance, 4 sources / 210 external rows; `scorecard-run03.md` and `scorecard-run04.md`.
- [x] Re-run after acceptance: run 02 exits `0` with 96 match / 1 accepted (`spell:87:name`) / 0 unaccepted. The report carries the acceptance reason and the mismatch CSV carries the row (`status=accepted`); the expected CSV and export were not edited.
- [x] Exit codes: `0` all non-matches explicitly accepted, `1` unaccepted findings, `2` usage/DB/acceptance error. Run 01 exited `1` before acceptance; run 02 exits `0` with acceptance; run 03 exits `0` with no `--accept` (97/97); run 04 exits `0` with no `--accept` (100/210); `2` covered by harness tests (missing URL, client-export source, unknown acceptance, bad reason, and the new quality mapping test).

### Run 03 — clean 97/97, no `--accept` (prior baseline, 2026-12-22)

- [x] Fresh re-export from the local install/DBCache: 8.56 s, 1,161 tables, 2,007,670 data rows, 172,532 hotfix entries, same build key/locale/DBCache SHA; spell 87 `Windwalk` with 50%/25% effects. Byte size +12,288 vs the prior file (layout difference; full binary diff TBD).
- [x] Correct only the expectation/source: `expected.run03.csv` row `spell,87,name` → `Windwalk`, `WoW Forever (wow-forever.gg)`, with URL/retrieved_at. The export was not edited.
- [x] Run harness with no `--accept`: 97/97 match, 0 mismatch, 97/97 provenance, 3 sources (Wowhead 87, Wiki 9, WoW Forever 1), exit `0`; mismatch CSV header only.
- [x] Record run 01/02 as historical: their spell 87 triage was a WotLK/Forever version mismatch in the expectation, not an export defect.
- [x] Fill `scorecard-run03.md`; update the closure/PLAN/GOAL/README. Run 02's acceptance is superseded.

### Run 04 — clean 100/210, no `--accept` (2026-12-22)

- [x] Expand entities: 64 → 100 (33 items, 67 spells) by adding 36 new ranked spells; keep the original 33 items and 31 spells.
- [x] Add fields: item `quality` for 25/33 items (wow-forever.gg quick facts); spell `subtext` for 52/67 spells (ranked/summon); item `name`/`item_level` and spell `name` remain complete. Document the 8 item-quality and 15 spell-subtext exclusions in `FIELD-SOURCE-MATRIX.md`.
- [x] Run harness with no `--accept`: 210/210 match, 0 mismatch, 210/210 provenance, 4 sources (Wowhead 87, Wiki 9, WoW Forever item pages 26, class ability lists 88), exit `0`; mismatch CSV header only.
- [x] Correct one expectation error found on the way: item 44 quality `Common` → `Poor` (wow-forever.gg page and export agree); the export was not edited.
- [x] Fill `scorecard-run04.md`, `FIELD-SOURCE-MATRIX.md`, and update closure/PLAN/GOAL/README. Run 03 remains the prior clean 64/97 baseline.

## 3. Performance and load

Real-export evidence is in `RUN-LOG-real-export.md` (1.60.1.71542, 156,938,240 bytes; LIKE search p50 6.110 ms → FTS5 trigram 0.184 ms; 200-request/10-concurrency load p50 237.5 → 221.3 ms, 0 errors, search cap 20, `/api/v1/export` 404). Live measurements are in `PHASE5-MEASUREMENTS-01.md`; run 03 (clean 97/97, no `--accept`) is in `VALIDATION-RUN-03.md` and `scorecard-run03.md`; run 04 (clean 100/210, no `--accept`) is in `VALIDATION-RUN-04.md` / `scorecard-run04.md` / `FIELD-SOURCE-MATRIX.md`; run 02 is historical.

- [x] Benchmark detail/search on the real export (or a permissioned copy); record p50/p95/max. Item 0.082 ms, spell 0.045 ms; FTS5 search 0.218 ms vs LIKE 6.367 ms (Worn).
- [x] Review query plans; add suggested indexes only on a copy/permissioned export. Plain indexes do not help leading-wildcard `LIKE`; use the optional FTS5 trigram sidecar (`search-index` + `serve --fts-db`).
- [x] Run the load test; confirm all search counts ≤ 20 and zero unexpected errors: 0/200 errors, p50 221.3 ms, p95 451.173 ms, max 484.011 ms, cap 20, `/api/v1/export` 404.
- [x] Sustained 25×300 s runs (capacity with raised limits; shipped defaults): see `PHASE5-MEASUREMENTS-02.md`. Capacity: 8,294 × 200, 0 errors/429, p50 791 ms, p95 1,313 ms, 27.59 req/s. Defaults: 922,813 requests, 921,897 × 429, 916 × 200, matching the per-60 s per-IP budgets. Local load only, not an SLA.
- [x] Confirm `/api/v1/export` and bulk/asset paths still return 404 during the load test.
- [x] Record latency/error results in the scorecard; no bulk behavior introduced.
- [x] Verify per-route rate limit: fresh server, 30 × 200 then 429 with `Retry-After: 60` on `/api/v1/search`.
- [x] Verify access-log redaction: secret query token absent; path `/api/v1/search` present.
- [x] Correction intake → review: 200/200, audit shows `approved`; local turnaround 2.0 s with a deliberate 2.2 s delay (1 s audit resolution), not an SLA.
- [x] Backup/restore drill: 0.17 s copy; served copy manifest and item 25 byte-identical.
- [x] Rebuild/upgrade comparison: fixture changes build `...71542`→`...71543` and locale `enUS`→`enGB`; manifest diff flags both; row count unchanged; item 25 content diff visible in the record. Fresh re-export: 8.56 s, same manifest counters/build key, spell 87 `Windwalk`; byte size +12,288 and full binary diff TBD. Real upgrade dry-run done 2026-12-22 on build-only exports (`1.60.1.71542` CDN → `1.60.2.71567` PTR CDN, different build key): 1,160 common tables, 142 changed, +11,707 / −95,958 / ~1,538 rows (2,511 cells), hotfixes 94,580 → 0, `SpellCastTimes` absent from the new export (`no_definition`), independent SQL recount matches, and the derived PTR harness run is 643/643 at exit 0 — see `UPGRADE-DIFF-02-PTR.md` and `VALIDATION-RUN-PTR-1.60.2.md`.

## 4. Packaging and self-host

- [x] Clean install: `uv venv` + `uv pip install -e ./toolkit`; `notthott` console script runs; manifest/item/spell/search/FTS smoke passes.
- [x] `notthott serve --help` exits 0; CLI exit codes verified: `serve --bogus` 2, `item 999999` 3, missing DB 2, normal item 0.
- [x] DB path, bind host/port, audit path, log path, and secondary source are explicit in `docs/evidence/SELF-HOST.md` and `notthott serve --help`.
- [x] Backup/restore tested (0.17 s; byte-identical manifest/item); audit rotation procedure documented in `docs/evidence/SELF-HOST.md`.
- [x] Rebuild/upgrade: manifest comparison demonstrated on a fixture (build/locale changed; row counts compared; record diff shown). Real upgrade dry-run done 2026-12-22 (build-only `1.60.1.71542` → PTR `1.60.2.71567`): 1,161 → 1,160 data tables, −84,323 data rows reconciled by arithmetic, item/spell content intact — see `UPGRADE-DIFF-02-PTR.md`.
- [x] Self-host time recorded: 720.2 ms warm/synthetic; 928.5 ms no-cache install + 133.3 ms real-export readiness. Production TBD.
- [ ] Clean-env packaging smoke in CI on every push (`.github/workflows/ci.yml` already runs `scripts/smoke_install.sh`); confirm on the next CI run.

## 5. Observability and data boundary

- [x] Structured access logs include status/latency/path; no query strings, record data, or bodies (verified with a secret token).
- [x] Per-route rate limits active; 429 and `Retry-After` verified.
- [x] 400/404/503 contracts match the OpenAPI document (contract tests pass with test extras).
- [x] No bulk/export/asset endpoints; no SQLite/audit files committed; client art outside repo/build/source; data-boundary CI check passes.
- [x] Data-boundary check runs in CI and locally (`tests/test_data_boundary.py`, skipped only when test extras are absent).

## 6. Launch readiness

- [x] Rights re-check 2026-12-22: unchanged; no public-display right found (reference: `PLAN.md` §7; the gate structure was removed by owner decision, `docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`).
- [x] Correction turnaround and audit review process measured locally (open → approved, 2.0 s with deliberate delay); production SLA and audit rotation drill remain TBD.
- [x] Uptime/incident plan and known-gaps list prepared (`docs/evidence/SELF-HOST.md` §9); uptime/incident data not measured (TBD).

**Launch readiness:** Run 04 is clean 100/210 with no `--accept` against a fresh re-export: 210/210 match, 0 mismatch, 210/210 provenance, 4 sources. The 100-entity target is met, but item quality is 25/33 and spell subtext 52/67 with the rest explicitly excluded. Launch decisions rest with the owner. Run 01/02/03 are historical/superseded baselines.

## 7. Closure

- [x] Inventory P0/P1/P2 and verify claims; account for every finding; record remaining/blocked gates: `PHASE5-CLOSURE.md`.
- [x] Full suite 67/67 with test extras; focused P0/P1/data-boundary suite 27/27; clean-env packaging smoke; CLI 0/2/3; harness run 01 exit 1 / run 02 exit 0 with acceptance / run 03 exit 0 with no `--accept` / run 04 exit 0 with no `--accept`.
- [x] Legal-gate structure removed by owner decision 2026-12-22; launch decisions rest with the owner (`docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md`).