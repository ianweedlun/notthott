# Phase 5 scorecard — validation run 04 (2026-12-22)

Build: `wowf` `1.60.1.71542`, `enUS`, schema_version `2`.
Evidence: `VALIDATION-RUN-04.md`, `FIELD-SOURCE-MATRIX.md`,
`validation-report-run04.json`, `mismatches-run04.csv`, `expected.run04.csv`,
`VALIDATION-RUN-03.md`, `scorecard-run03.md`, `PHASE5-MEASUREMENTS-01.md`.
Run 04 uses a fresh re-export from the local install/DBCache and no `--accept`.

| Metric | Target | Actual | Status | Evidence |
|---|---|---|---|---|
| Entities validated | 50–100 | 100 (33 items, 67 spells) | PASS (run 04) | report `entities`, `checks` |
| Entity/field pass rate | 100% for launch candidates | 210/210 match; 0 mismatch; 0 unaccepted | PASS — clean run | report `status_counts`, `mismatches` |
| Mismatch count | 0 unexplained | 0; mismatch CSV header only | PASS | `mismatches-run04.csv`, run 04 log |
| Provenance coverage | 100% of checked fields | 210/210 export provenance (1.0); 210/210 external rows; 4 sources (Wowhead 87, Wiki 9, WoW Forever pages 26, class lists 88) | PASS | report `provenance_coverage`, `expected_source_coverage` |
| Field expansion | more fields per entity | item `quality` added for 25/33 items; spell `subtext` added for 52/67 spells; item `name`/`item_level` 33/33; spell `name` 67/67 | PASS (documented coverage) | `FIELD-SOURCE-MATRIX.md`, `expected.run04.csv` |
| Exclusions | explicit, non-hidden | 8 item-quality omissions (pages lack quick facts) and 15 spell-subtext omissions (non-ranked/non-summon) | PASS (documented) | `FIELD-SOURCE-MATRIX.md` |
| Re-export reproducibility | Same build/hotfix/manifest counters | 156,950,528 bytes; fresh re-export, manifest-equivalent; spell 87 `Windwalk` verified in run 03; full binary diff TBD | PASS (re-export/key records); full binary diff TBD | re-export log, run 03/04 reports |
| Detail latency p95 | TBD (set per route) | item 0.082 ms; spell 0.045 ms | PASS (measured) | `RUN-LOG-real-export.md`, benchmark JSON |
| Search latency p95 | TBD (capped ≤20) | FTS5 0.218 ms; LIKE 6.367 ms (Worn) | PASS (measured) | benchmark JSON |
| Load error rate | 0% | 0/200 requests; p50 221.3 ms, p95 451.173 ms, max 484.011 ms | PASS (measured) | `RUN-LOG-real-export.md`, load JSON |
| Search cap violations | 0 | 0; `search_counts_max` 20 | PASS | load JSON |
| `/api/v1/export` negative check | 404 | 404 | PASS | load JSON |
| 429/`Retry-After` verified | yes | 30 × 200 then 429 on search; `Retry-After: 60` | PASS | `PHASE5-MEASUREMENTS-01.md` |
| Access-log redaction | no record/query data | secret query token absent; path only | PASS | `PHASE5-MEASUREMENTS-01.md` |
| Self-host time (clean install → serving) | TBD | 720.2 ms warm/synthetic; 928.5 ms no-cache install + 133.3 ms real-export readiness | PASS (local smoke); production TBD | `PHASE5-MEASUREMENTS-01.md` |
| Backup/restore time | TBD | 0.17 s copy; served copy manifest/item 25 byte-identical | PASS (drill) | `PHASE5-MEASUREMENTS-01.md` |
| Rebuild/upgrade manifest diff | explicit changed counts/gaps | Fresh re-export: build/locale/hotfix/data rows identical; only file size differs | PASS (re-export); real upgrade from a new build TBD | `PHASE5-MEASUREMENTS-01.md`, re-export log |
| Correction turnaround (open → reviewed) | TBD | 2.0 s local (deliberate 2.2 s delay; 1 s audit resolution); review `approved` | PASS (flow); production SLA TBD | `PHASE5-MEASUREMENTS-01.md` |
| Uptime / incident note | TBD | Plan prepared in `docs/evidence/SELF-HOST.md` §9; no uptime data (single session, localhost) | PLAN PREPARED / DATA TBD | `docs/evidence/SELF-HOST.md` §9 |
| Known gaps | explicit, non-hidden | 100 curated entities; item quality 25/33; spell subtext 52/67; no full binary re-export diff; no DBCache replay inside export; no uptime/prod SLA; strict Blizzard-official API unavailable | OPEN | run 04 log, matrix, measurements, harness schema |
| Rights matrix re-check | complete before publish | re-checked 2026-12-22; unchanged; public launch NO-GO (G1–G8 open) | NO-GO | `LEGAL-GATE.md`, rights matrix |
| Separate owner go-ahead | recorded | not recorded | NO-GO | launch record required |

**Bottom line:** run 04 is a clean 100-entity / 210-check validation against a
fresh re-export with no acceptance: 210/210 match, 0 mismatch, 100% provenance,
and 100% external expected-source coverage across four sources. The expansion
adds item `quality` (25/33) and spell `subtext` (52/67) with a written
field/source matrix and explicit exclusion lists. It does not change the launch
position: rights G1–G8 remain open and the separate owner go-ahead is not
recorded. Public launch stays **NO-GO**.