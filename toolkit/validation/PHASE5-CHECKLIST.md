# Phase 5 validation/launch checklist

Status: template. Public launch is **NO-GO** until the rights matrix is
re-checked and a separate explicit owner go-ahead is recorded.

## 1. Scope and evidence

- [ ] Pin build (`1.60.1.71542`), locale (`enUS`), hotfix/DBCache state, and tool version.
- [ ] Select 50–100 entities (items/spells) across common/uncommon cases; record the selection rule.
- [ ] Capture an official source per check: source name, URL/quote, retrieved_at.
- [ ] Do not mix client DB2, API, and world layers silently; label each row.
- [ ] Fill `expected.template.csv` from official sources; no placeholder values in a real run.

## 2. Validation harness

- [ ] Run `python -m validation.harness` against the read-only export.
- [ ] Confirm 50–100 entities and the expected check count.
- [ ] Review every mismatch; triage as data error, source error, schema gap, or real conflict.
- [ ] Confirm provenance coverage is reported per check and in the scorecard.
- [ ] Re-run after fixes; keep the report and mismatch CSV as evidence.
- [ ] Exit codes: `0` clean, `1` findings, `2` usage/DB error.

## 3. Performance and load

- [ ] Benchmark detail/search on the real export (or a permissioned copy); record p50/p95/max.
- [ ] Review query plans; add suggested indexes only on a copy/permissioned export.
- [ ] Run the load test; confirm all search counts ≤ 20 and zero unexpected errors.
- [ ] Confirm `/api/v1/export` and bulk/asset paths still return 404 during the load test.
- [ ] Record latency/error results in the scorecard; no bulk behavior introduced.

## 4. Packaging and self-host

- [ ] Clean install: `pip install` the toolkit, run the `notthott` console script.
- [ ] `notthott serve --help` exits 0; start/stop/restart documented.
- [ ] DB path, bind host/port, audit path, log path, and secondary source are explicit.
- [ ] Backup/rotate audit procedure tested; restore tested.
- [ ] Rebuild/upgrade: new manifest vs previous manifest; changed counts/gaps reported explicitly.
- [ ] Self-host time recorded in the scorecard.

## 5. Observability and data boundary

- [ ] Structured access logs include status/latency/path; no query strings, record data, or bodies.
- [ ] Per-route rate limits active; 429 and `Retry-After` verified.
- [ ] 400/404/503 contracts match the OpenAPI document.
- [ ] No bulk/export/asset endpoints; no SQLite/audit files committed; no client-art serving.
- [ ] Data-boundary CI check passes.

## 6. Launch gates

- [ ] Re-check the rights matrix for data, art, API, and name/domain before any public publish.
- [ ] Correction turnaround and audit review process measured (open → reviewed).
- [ ] Uptime/incident plan and known-gaps list prepared.
- [ ] Separate explicit owner go-ahead recorded in this checklist or the launch record.
- [ ] Only after the go-ahead: publish data/art/API under the cleared rights basis.

**Owner go-ahead:** ____________________  Date: __________  Scope: __________
