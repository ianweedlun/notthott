# Phase 5 scorecard — validation run 03 (2026-12-22)

Build: `wowf` `1.60.1.71542`, `enUS`, schema_version `2`.
Evidence: `VALIDATION-RUN-03.md`, `validation-report-run03.json`,
`mismatches-run03.csv`, `expected.run03.csv`, `PHASE5-MEASUREMENTS-01.md`,
`VALIDATION-RUN-01.md`, `VALIDATION-RUN-02.md`, `RUN-LOG-real-export.md`.
Run 03 uses a fresh re-export from the local install/DBCache and no `--accept`.

| Metric | Target | Actual | Status | Evidence |
|---|---|---|---|---|
| Entities validated | 50–100 | 64 (33 items, 31 spells) | PASS (run 03) | report `entities`, `checks` |
| Entity/field pass rate | 100% for launch candidates | 97/97 match; 0 mismatch; 0 unaccepted | PASS — clean run | report `status_counts`, `mismatches` |
| Mismatch count | 0 unexplained | 0; mismatch CSV header only | PASS | `mismatches-run03.csv`, run 03 log |
| Provenance coverage | 100% of checked fields | 97/97 export provenance (1.0); 97/97 external rows; 3 sources (Wowhead 87, Wiki 9, WoW Forever 1) | PASS | report `provenance_coverage`, `expected_source_coverage` |
| Re-export reproducibility | Same build/hotfix/manifest counters; spell 87 correct | 8.56 s; 1,161 tables; 2,007,670 data rows; 172,532 hotfix entries; same build key/locale/DBCache SHA; spell 87 `Windwalk` with 50%/25% effects; byte size +12,288 vs prior file | PASS (re-export/key records); full binary diff TBD | re-export log, run 03 report, `forever-db` output |
| Detail latency p95 | TBD (set per route) | item 0.082 ms; spell 0.045 ms | PASS (measured) | `RUN-LOG-real-export.md`, benchmark JSON |
| Search latency p95 | TBD (capped ≤20) | FTS5 0.218 ms; LIKE 6.367 ms (Worn) | PASS (measured) | benchmark JSON |
| Load error rate | 0% | 0/200 requests; p50 221.3 ms, p95 451.173 ms, max 484.011 ms | PASS (measured) | `RUN-LOG-real-export.md`, load JSON |
| Search cap violations | 0 | 0; `search_counts_max` 20 | PASS | load JSON |
| `/api/v1/export` negative check | 404 | 404 | PASS | load JSON |
| 429/`Retry-After` verified | yes | 30 × 200 then 429 on search; `Retry-After: 60` | PASS | `PHASE5-MEASUREMENTS-01.md` |
| Access-log redaction | no record/query data | secret query token absent; path only | PASS | `PHASE5-MEASUREMENTS-01.md` |
| Self-host time (clean install → serving) | TBD | 720.2 ms warm/synthetic; 928.5 ms no-cache install + 133.3 ms real-export readiness | PASS (local smoke); production TBD | `PHASE5-MEASUREMENTS-01.md` |
| Backup/restore time | TBD | 0.17 s copy; served copy manifest/item 25 byte-identical | PASS (drill) | `PHASE5-MEASUREMENTS-01.md` |
| Rebuild/upgrade manifest diff | explicit changed counts/gaps | Fresh re-export: build/locale/hotfix/data rows identical; spell 87 key record verified; only file size differs | PASS (re-export); real upgrade from a new build TBD | `PHASE5-MEASUREMENTS-01.md`, re-export log |
| Correction turnaround (open → reviewed) | TBD | 2.0 s local (deliberate 2.2 s delay; 1 s audit resolution); review `approved` | PASS (flow); production SLA TBD | `PHASE5-MEASUREMENTS-01.md` |
| Uptime / incident note | TBD | Plan prepared in `docs/evidence/SELF-HOST.md` §9; no uptime data (single session, localhost) | PLAN PREPARED / DATA TBD | `docs/evidence/SELF-HOST.md` §9 |
| Known gaps | explicit, non-hidden | 64 curated entities; item name/level only; spell name only; no full binary re-export diff; no DBCache replay inside export; no uptime/prod SLA; strict Blizzard-official API unavailable | OPEN | run 03 log, measurements, harness schema |
| Rights matrix re-check | complete before publish | re-checked 2026-12-22; unchanged; public launch NO-GO (G1–G8 open) | NO-GO | `LEGAL-GATE.md`, rights matrix |
| Separate owner go-ahead | recorded | not recorded | NO-GO | launch record required |

**Bottom line:** run 03 is a clean 97/97 validation against a fresh re-export with
no acceptance: the spell 87 mismatch is resolved by correcting the expectation to
a Forever-specific source, not by editing the export. The 64-entity slice is clean;
the dataset is not 100 entities, and production uptime/SLA plus the separate owner
go-ahead/rights gates remain. Public launch stays **NO-GO**.