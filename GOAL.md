# Notthott — New Session Goal

## Project goal (all sessions)

Make Notthott reproducible and shippable without pretending completeness. It is a provenance-first Forever reference product, not a perfect Wowhead replacement. The public layer is free, noncommercial, and display-only; code/community annotations can be open; Blizzard data/art are not open-licensed or redistributed without review/permission.

## Current state (2026-12-22)

Phases 0–4 are done:

- Durable plan/legal position and this session goal in the repo.
- Local install/DBCache hotfix spike for `wowf` `1.60.1.71542` (enUS): 46,826 upserts /
  13,315 deletes / 37,493 reverts / 0 errors; data rows 1,991,540 → 2,007,670 (+16,130);
  skipped rows 4,656 → 595 (4,061 recovered, 595 remain behind 2 keys). Manifest:
  `/home/ian/wow-kb/notthott-local-spike-manifest.md`.
- Schema/toolkit spike: `toolkit/` (canonical item/spell schema, 13-gap registry, manifest,
  CLI, OpenAPI stub, 13 passing tests); report
  `/home/ian/wow-kb/notthott-schema-toolkit-spike.md`.
- Legal/rights gate — complete 2026-12-21: matrix
  `/home/ian/wow-kb/notthott-legal-rights-matrix.md`, committed summary `LEGAL-GATE.md`;
  owner says it is not a blocker for private work; public launch is a separate go-ahead.
- Phase 4 vertical-slice spec + first local slice — complete 2026-12-21: `VERTICAL-SLICE.md`,
  `toolkit/notthott/server.py`, `notthott serve` (capped search, detail pages, banner,
  provenance, correction intake/audit, review queue). Item 25 empty-vs-NULL fix.
- P0/P1/P2 phase 4 backlog — complete 2026-12-21: OpenAPI surface/contract parity, negative
  and validation tests, self-host runbook, clean-install packaging smoke + CI, stale/conflict
  source-adapter seam, redacted access logs, per-route rate limits, data-boundary checks, and
  the 50–100 entity harness/benchmark/load tooling plus phase 5 checklist/scorecard templates.
  Original 20 tests plus contract/negative/validation/data-boundary/FTS5 tests pass (62 total);
  clean-install smoke passes and exercises the sidecar. The real 1.60.1.71542 export was
  regenerated and benchmarked/load-tested: search p50 6.110 ms (LIKE) → 0.184 ms (FTS5),
  load p50 237.5 → 221.3 ms, 0 errors.
- Validation run 01 (2026-12-22) executed against the real export with 97 sourced rows for
  64 entities (33 items, 31 spells): 96 match / 1 mismatch, 97/97 export provenance,
  97/97 external expected rows across 2 sources (Wowhead 88, Warcraft Wiki 9). The mismatch is
  spell 87: export `Windwalk` vs expected `Automation Mechanic Immunity`, triaged as an
  export ID/name defect, not a source error. Harness exit `1` was the correct finding.
  Run 02 re-ran the same slice with an explicit `--accept "spell:87:name=<reason>"`:
  96 match / 1 accepted / 0 unaccepted, 97/97 provenance, exit `0`. The acceptance is
  recorded in `validation-report-run02.json` and `mismatches-run02.csv`; the expected CSV
  and export were not edited. Spell 87 remains an export defect pending re-export or a
  named data-owner acceptance, so the dataset is not clean. Live measurements for
  429/redaction/correction turnaround/backup/restore/upgrade fixture/self-host time are
  in `toolkit/validation/PHASE5-MEASUREMENTS-01.md`; `scorecard-run02.md` is filled.
  The rights matrix was re-checked 2026-12-22 and is unchanged: public launch NO-GO
  (G1–G8 open). See `VALIDATION-RUN-01.md`, `VALIDATION-RUN-02.md`,
  `expected.run01.csv`, both reports, both mismatch CSVs, and both scorecards.

Commits: `ca92c12` (hotfix results), `6226de8` (toolkit spike), `69c54d1` (phase 3 legal gate), `23f945d` (phase 4 spec + item 25 fix), `3a20578` (local slice + audit), `0570bee` (record local slice commit in GOAL.md), `54d54a6` (complete P0/P1/P2: API contract, hardening, validation tooling), `e86d88c` (optional FTS5 sidecar + real-export benchmark/load evidence), `1b5ad48` (phase 5 run 02 acceptance, measurements, scorecard, docs), `56d9bbe` (record phase 5 commit in GOAL.md), `10859a0` (uptime/incident plan, self-host sections, scorecard status), `4458147` (phase 5 closure evidence inventory).

Remaining: fix/re-export spell 87 or record a named data-owner acceptance (the run 02
  acceptance is a run artifact, not a data fix); expand toward 100 entities and more fields;
  produce the uptime/incident plan (`SELF-HOST.md` §9; data still TBD) and production
  self-host/SLA numbers; do a real rebuild/upgrade from a new export; and keep public launch
  behind the separate explicit owner go-ahead. P0/P1/P2 tooling and closure are complete
  (`PHASE5-CLOSURE.md`, commit `4458147`); the remaining items are spell 87 fix/owner
  acceptance, 100-entity expansion, a real rebuild/upgrade, production uptime/SLA data,
  and the separate owner go-ahead.

## Use this in a new session

**This session's objective:** Execute phase 5 validation/launch preparation. P0/P1/P2 tooling, the real-export benchmark/load evidence, validation runs 01–02, the live measurements, and the filled scorecard are complete; the remaining work is to fix/re-export spell 87 or record a named data-owner acceptance, expand toward 100 entities and more fields, produce the uptime/incident plan (`SELF-HOST.md` §9; data TBD) and production self-host/SLA numbers, do a real rebuild/upgrade, re-check rights (done, unchanged), and await the separate owner go-ahead. One phase per session unless the user asks for more; finish each phase by updating `PLAN.md`/`GOAL.md` and committing. Public launch remains NO-GO without that explicit go-ahead.

### Phase 3 — Legal/rights gate (done)

1. Inventory asset types: client DB2/hotfix data, client art/icons, screenshots, API/news/
   patch notes, community annotations, code/schema, exported metadata.
2. Build an asset-by-asset rights matrix: source, terms version/date, permission/license
   status, display-only vs open, redistribution, derivative works, monetization,
   attribution/notices, revocability.
3. Record the Blizzard Legal FAQ position (personal, noncommercial, nontransferable display
   license; no open licensing, bulk redistribution, derivative works, or monetization) and
   Wowhead's official fansite status as context; keep Website Terms/EULA separate.
4. Mark what needs written permission or a separate policy; resolve name/domain/trademark,
   art/icon, API-distribution, and annotation/code license questions (MIT/Apache-2.0 and
   CC BY for annotations are proposals, not settled).
5. Output: `/home/ian/wow-kb/notthott-legal-rights-matrix.md`, updated `PLAN.md` open
   decisions, and an explicit go/no-go for phase 4. Do not publish data, art, or a dependent
   API while rights are unresolved.

### Phase 4 — Vertical-slice plan (spec complete)

1. Scope one build (`1.60.1.71542`, enUS) and the launch wedge: item/spell search + detail,
   build/locale/hotfix banner, field-level provenance, explicit
   `not available`/`stale`/`conflicting`, structured correction flow/audit log. No guides,
   comments, bulk data, or asset packs.
2. Reuse `toolkit/` and the gap registry; define core vs optional fields (fix item 25 being
   partial for an empty description), the API/CLI surface, rate limits/no bulk, self-host
   docs, and the correction/review workflow.
3. Output: vertical-slice spec, acceptance criteria, and implementation backlog; update
   `PLAN.md`; commit. No public deployment; public launch needs a separate explicit owner
   go-ahead.

### Phase 5 — Validation/launch plan (run 01 executed; clean re-run pending)

1. Plan validation of 50–100 known entities against official sources; measure provenance
   coverage, uptime, correction turnaround, and self-host; announce known gaps; parity
   scorecard later, not a launch excuse.
2. Output: validation/launch checklist and scorecard template; update `PLAN.md`; commit.

Implemented 2026-12-21: `toolkit/validation/harness.py` (50–100 entities, provenance coverage,
expected-source coverage, mismatch CSV/JSON, exit 0/1/2), `benchmark.py` (detail/capped search,
query plans, index recommendations, optional `--fts-db` comparison), `loadtest.py` (read-only
routes, cap ≤20, `/api/v1/export` 404 negative check, optional `--fts-db`), `expected.template.csv`,
`PHASE5-CHECKLIST.md`, and `scorecard-template.md`. Added `notthott/fts.py` + `search-index`
CLI + `serve --fts-db` (trigram FTS5 sidecar, read-only export, 503 on a bad index).
Real-export evidence: 1.60.1.71542, 156,938,240 bytes; LIKE search p50 6.110 ms → FTS5 0.184 ms;
load p50 237.5 → 221.3 ms with 0 errors; see `toolkit/validation/RUN-LOG-real-export.md`.
Validation run 01 (2026-12-22): `expected.run01.csv` (97 rows / 64 entities), report and
mismatch CSV, `VALIDATION-RUN-01.md`, and `scorecard-run01.md`; 96 match / 1 mismatch
(spell 87 export `Windwalk` vs expected `Automation Mechanic Immunity`, triaged as an export
ID/name defect), 97/97 export provenance, 97/97 external expected rows, exit `1` by design.

Remaining: fix/re-export spell 87 or explicitly accept it, re-run to `97/97` and exit `0`;
expand toward 100 entities and more fields; fill the scorecard; re-check the rights matrix;
then await the separate explicit owner go-ahead. Do not publish data/art/API before that.

**Done when:** each phase has its artifact, `PLAN.md`/`GOAL.md` are updated, work is
committed, and the next gate is explicit. If scope/version is unclear, stop and ask rather
than fake completeness.

## Do not redo the completed spikes

The install/DBCache and schema/toolkit spikes are complete. Use the existing exports/manifests
and proceed to the next phase; re-run only if the build, DBCache, or tool changes.

## Reference

Read `PLAN.md` for scope, spike results, phases, open decisions, and the legal position. Do
not treat “finish PLAN.md” as a single task: it is a living plan with open decisions, not a
one-session deliverable.

## Guardrails

No fake completeness; no bulk client data/asset packs; display-only by default; spike before
public site; community annotations never override oracles; stop and ask when scope/legal/
version is unclear; keep spike DBs private; public launch needs a separate explicit go-ahead.