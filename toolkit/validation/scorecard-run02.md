# Phase 5 scorecard — validation run 02 (2026-12-22)

> **Superseded by run 03.** The spell 87 acceptance was based on a WotLK 3.3.5a
> vs WoW Forever 1.60.1 version mismatch in the expectation, not an export defect.
> Run 03 corrects the expectation/source and passes 97/97 with no `--accept` on a
> fresh re-export. This file remains as historical run 02 evidence.

Date: 2026-12-22. Build: `wowf` `1.60.1.71542`, `enUS`, schema_version `2`.
Evidence: `VALIDATION-RUN-02.md`, `validation-report-run02.json`,
`mismatches-run02.csv`, `expected.run01.csv`, `PHASE5-MEASUREMENTS-01.md`,
`VALIDATION-RUN-01.md`, `RUN-LOG-real-export.md`.
`TBD` means not measured in this session.

| Metric | Target | Actual | Status | Evidence |
|---|---|---|---|---|
| Entities validated | 50–100 | 64 (33 items, 31 spells) | PASS (run 02) | report `entities`, `checks` |
| Entity/field pass rate | 100% for launch candidates | 96/97 raw match; 1 explicitly accepted known export defect; 0 unaccepted | CONDITIONAL — clean validation run with acceptance; dataset not clean until spell 87 is fixed/re-exported | report `status_counts`, `accepted`, `unaccepted_mismatches` |
| Mismatch count | 0 unexplained | 0 unaccepted; 1 accepted known defect (`spell:87:name`: export `Windwalk` vs expected `Automation Mechanic Immunity`) | PASS WITH ACCEPTED KNOWN DEFECT (not a data fix) | `mismatches-run02.csv`, run 02 log |
| Provenance coverage | 100% of checked fields | 97/97 export provenance (1.0); 97/97 external expected rows; 2 sources (Wowhead 88, Wiki 9) | PASS | report `provenance_coverage`, `expected_source_coverage` |
| Detail latency p95 | TBD (set per route) | item 0.082 ms; spell 0.045 ms | PASS (measured) | `RUN-LOG-real-export.md`, benchmark JSON |
| Search latency p95 | TBD (capped ≤20) | FTS5 0.218 ms; LIKE 6.367 ms (Worn) | PASS (measured) | benchmark JSON |
| Load error rate | 0% | 0/200 requests; p50 221.3 ms, p95 451.173 ms, max 484.011 ms | PASS (measured) | `RUN-LOG-real-export.md`, load JSON |
| Search cap violations | 0 | 0; `search_counts_max` 20 | PASS | load JSON |
| `/api/v1/export` negative check | 404 | 404 | PASS | load JSON |
| 429/`Retry-After` verified | yes | 30 × 200 then 429 on search; `Retry-After: 60` | PASS | `PHASE5-MEASUREMENTS-01.md` |
| Access-log redaction | no record/query data | secret query token absent; path only | PASS | `PHASE5-MEASUREMENTS-01.md` |
| Self-host time (clean install → serving) | TBD | 720.2 ms warm/synthetic; 928.5 ms no-cache install + 133.3 ms real-export readiness | PASS (local smoke); production TBD | `PHASE5-MEASUREMENTS-01.md` |
| Backup/restore time | TBD | 0.17 s copy; served copy manifest/item 25 byte-identical | PASS (drill) | `PHASE5-MEASUREMENTS-01.md` |
| Rebuild/upgrade manifest diff | explicit changed counts/gaps | build `...71542`→`...71543`, locale `enUS`→`enGB` detected; row count unchanged 2,007,670; fixture item 25 name changed | PASS (mechanism); real upgrade/rebuild TBD | `PHASE5-MEASUREMENTS-01.md` |
| Correction turnaround (open → reviewed) | TBD | 2.0 s local (deliberate 2.2 s delay; 1 s audit resolution); review `approved` | PASS (flow); production SLA TBD | `PHASE5-MEASUREMENTS-01.md` |
| Uptime / incident note | TBD | Plan prepared in `docs/evidence/SELF-HOST.md` §9; no uptime data (single session, localhost) | PLAN PREPARED / DATA TBD | `docs/evidence/SELF-HOST.md` §9; monitoring/incident log required |
| Known gaps | explicit, non-hidden | historical spell 87 acceptance (superseded by run 03); 64 curated entities; item name/level only; spell name only; 172,532 hotfix entries recorded but no DBCache replay; no uptime/prod SLA; upgrade fixture only; strict Blizzard-official API unavailable | OPEN | run 02 log, measurements, harness schema |
| Rights matrix re-check | complete before publish | re-checked 2026-12-22; unchanged; public launch NO-GO (G1–G8 open) | NO-GO | `LEGAL-GATE.md`, `notthott-legal-rights-matrix.md` |
| Separate owner go-ahead | recorded | not recorded | NO-GO | launch record required |

**Bottom line (historical):** run 02 was a clean validation execution with one
explicit acceptance — 96 matches, 1 accepted, 0 unaccepted, 97/97 provenance,
exit 0. That acceptance was based on a WotLK/Forever version mismatch in the
expectation, not an export defect. Run 03 corrects the expectation/source and
passes 97/97 with no `--accept` on a fresh re-export; see `scorecard-run03.md`.
The 64-entity slice is not 100, and public launch remains **NO-GO** until G1–G8
clear and a separate explicit owner go-ahead is recorded.