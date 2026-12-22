# Notthott — New Session Goal

## Project goal (all sessions)

Make Notthott reproducible and shippable without pretending completeness. It is a provenance-first Forever reference product, not a perfect Wowhead replacement. The public layer is free, noncommercial, and display-only; code/community annotations can be open; Blizzard data/art are not open-licensed or redistributed without review/permission.

## Current state (2026-12-21)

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
  Original 20 tests plus contract/negative/validation/data-boundary/FTS5 tests pass (58 total);
  clean-install smoke passes and exercises the sidecar. The real 1.60.1.71542 export was
  regenerated and benchmarked/load-tested: search p50 6.110 ms (LIKE) → 0.184 ms (FTS5),
  load p50 237.5 → 221.3 ms, 0 errors. Remaining is the official-source 50–100 entity validation
  run and launch evidence, not more scaffolding.

Commits: `ca92c12` (hotfix results), `6226de8` (toolkit spike), `69c54d1` (phase 3 legal gate), `23f945d` (phase 4 spec + item 25 fix), `3a20578` (local slice + audit), `0570bee` (record local slice commit in GOAL.md), `54d54a6` (complete P0/P1/P2: API contract, hardening, validation tooling), `e86d88c` (optional FTS5 sidecar + real-export benchmark/load evidence).

Remaining: run the 50–100 entity validation against a real, permissioned export with
official-source expectations (the harness is tested on a synthetic 60-entity fixture);
update the scorecard; re-check the rights matrix; and keep public launch behind the separate
explicit owner go-ahead. P0/P1/P2 scaffolding and the real-export benchmark/load evidence
are complete.

## Use this in a new session

**This session's objective:** Execute phase 5 validation/launch preparation. The P0/P1/P2
phase 4 backlog and tooling are complete; the remaining work is the real 50–100 entity
validation run against a permissioned export with official-source expectations, benchmark/load
evidence, the scorecard, rights re-check, and the separate owner go-ahead gate. One phase per
session unless the user asks for more; finish each phase by updating `PLAN.md`/`GOAL.md` and
committing. Public launch remains NO-GO without that explicit go-ahead.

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

### Phase 5 — Validation/launch plan (tooling complete; run pending)

1. Plan validation of 50–100 known entities against official sources; measure provenance
   coverage, uptime, correction turnaround, and self-host; announce known gaps; parity
   scorecard later, not a launch excuse.
2. Output: validation/launch checklist and scorecard template; update `PLAN.md`; commit.

Implemented 2026-12-21: `toolkit/validation/harness.py` (50–100 entities, provenance coverage,
mismatch CSV/JSON, exit 0/1/2), `benchmark.py` (detail/capped search, query plans, index
recommendations, optional `--fts-db` comparison), `loadtest.py` (read-only routes, cap ≤20,
`/api/v1/export` 404 negative check, optional `--fts-db`), `expected.template.csv`,
`PHASE5-CHECKLIST.md`, and `scorecard-template.md`. Added `notthott/fts.py` + `search-index`
CLI + `serve --fts-db` (trigram FTS5 sidecar, read-only export, 503 on a bad index).
Real-export evidence: 1.60.1.71542, 156,938,240 bytes; LIKE search p50 6.110 ms → FTS5 0.184 ms;
load p50 237.5 → 221.3 ms with 0 errors; see `toolkit/validation/RUN-LOG-real-export.md`.

Remaining: run the harness on a real permissioned export with 50–100 filled official-source
rows (the harness is tested on a synthetic 60-entity fixture); fill the scorecard; re-check the
rights matrix; then await the separate explicit owner go-ahead. Do not publish data/art/API
before that.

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