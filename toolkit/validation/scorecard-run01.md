# Phase 5 scorecard — validation run 01

> Historical: the spell 87 mismatch was a WotLK 3.3.5a vs WoW Forever 1.60.1
> version mismatch in the expectation, not an export defect. Run 03 is the clean
> 97/97, no-`--accept` result.

Date: 2026-12-22. Build: `wowf` `1.60.1.71542`, `enUS`, schema_version `2`.
Evidence: `VALIDATION-RUN-01.md`, `validation-report-run01.json`,
`mismatches-run01.csv`, `expected.run01.csv`.
Fill from actual runs; `TBD` means not measured.

| Metric | Target | Actual | Status | Evidence |
|---|---|---|---|---|
| Entities validated | 50–100 | 64 (33 items, 31 spells) | PASS (run 01) | report `entities`, `checks` |
| Entity/field pass rate | 100% for launch candidates | 96/97 field checks (98.97%); 1 entity has a name mismatch | BLOCKED (known defect) | report `status_counts`, mismatches |
| Mismatch count | 0 unexplained | 1, triaged: export 87 `Windwalk` vs expected `Automation Mechanic Immunity` | BLOCKED (known export defect) | `mismatches-run01.csv`, run log |
| Provenance coverage | 100% of checked fields | 97/97 export provenance (1.0); 97/97 external expected rows; 2 sources (Wowhead 88, Wiki 9) | PASS | report `provenance_coverage`, `expected_source_coverage` |
| Detail latency p95 | TBD (set per route) | item 0.082 ms; spell 0.045 ms | PASS (measured) | `RUN-LOG-real-export.md`, benchmark JSON |
| Search latency p95 | TBD (capped ≤20) | FTS5 0.218 ms; LIKE 6.367 ms (Worn) | PASS (measured) | benchmark JSON |
| Load error rate | 0% | 0/200 requests; p50 221.3 ms, p95 451.173 ms, max 484.011 ms | PASS (measured) | `RUN-LOG-real-export.md`, load JSON |
| Search cap violations | 0 | 0; `search_counts_max` 20 | PASS | load JSON |
| `/api/v1/export` negative check | 404 | 404 | PASS | load JSON |
| 429/`Retry-After` verified | yes | TBD (not in the 200-request load run; contract/negative tests are separate) | TBD | contract/load logs |
| Self-host time (clean install → serving) | TBD | clean-install smoke passes; timed self-host not measured | TBD | `scripts/smoke_install.sh`, CI smoke |
| Backup/restore time | TBD | not measured | TBD | runbook drill |
| Rebuild/upgrade manifest diff | explicit changed counts/gaps | not measured | TBD | manifest comparison |
| Correction turnaround (open → reviewed) | TBD | not measured | TBD | audit log sample |
| Uptime / incident note | TBD | not measured | TBD | monitoring/incident log |
| Known gaps | explicit, non-hidden | historical spell 87 WotLK/Forever version mismatch (corrected in run 03); 64 curated entities; item name/level only; spell name only; hotfix entries recorded (172,532) but no DBCache replay; no uptime/self-host/correction measurements; strict Blizzard-official API not available | OPEN | run log, harness schema |
| Rights matrix re-check | complete before publish | TBD / not re-checked in this run | NO-GO | legal matrix |
| Separate owner go-ahead | recorded | not recorded | NO-GO | launch record |

**Bottom line:** run 01 is a real validation execution with one known export
defect, not a clean 100% result. The harness is doing its job by exiting `1` and
reporting the mismatch. Do not call this set clean until spell 87 is fixed or
explicitly accepted and re-run. Public launch remains NO-GO until the rights
matrix is re-checked and a separate explicit owner go-ahead is recorded.