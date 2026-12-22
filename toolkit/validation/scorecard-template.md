# Phase 5 scorecard template

Fill from actual runs. Do not invent numbers. `TBD` means not measured.

| Metric | Target | Actual | Status | Evidence |
|---|---|---|---|---|
| Entities validated | 50–100 | TBD | TBD | validation-report.json |
| Entity pass rate | 100% for launch candidates | TBD | TBD | report status_counts |
| Mismatch count | 0 unexplained | TBD | TBD | mismatches.csv |
| Provenance coverage | 100% of checked fields | TBD | TBD | report provenance_coverage |
| Detail latency p95 | TBD (set per route) | TBD | TBD | benchmark.json |
| Search latency p95 | TBD (capped ≤20) | TBD | TBD | benchmark.json |
| Load error rate | 0% | TBD | TBD | loadtest.json |
| Search cap violations | 0 | TBD | TBD | loadtest.json search_counts_within_cap |
| `/api/v1/export` negative check | 404 | TBD | TBD | loadtest.json |
| 429/`Retry-After` verified | yes | TBD | TBD | contract/load logs |
| Self-host time (clean install → serving) | TBD | TBD | TBD | runbook/CI smoke |
| Backup/restore time | TBD | TBD | TBD | runbook drill |
| Rebuild/upgrade manifest diff | explicit changed counts/gaps | TBD | TBD | manifest comparison |
| Correction turnaround (open → reviewed) | TBD | TBD | TBD | audit log sample |
| Uptime / incident note | TBD | TBD | TBD | monitoring/incident log |
| Known gaps | explicit, non-hidden | TBD | TBD | gap registry + scorecard notes |
| Rights matrix re-check | complete before publish | TBD | TBD | LEGAL-GATE / matrix |
| Separate owner go-ahead | recorded | TBD | TBD | launch record |

**Bottom line:** this template is a measurement instrument, not a launch
authorization. Public launch remains NO-GO until the rights matrix is re-checked
and a separate explicit owner go-ahead is recorded.
