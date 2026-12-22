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
  provenance, correction intake/audit, review queue). Item 25 empty-vs-NULL fix;
  20 tests pass; remaining P1/P2 backlog.

Commits: `ca92c12` (hotfix results), `6226de8` (toolkit spike), `69c54d1` (phase 3 legal gate), `23f945d` (phase 4 spec + item 25 fix), `3a20578` (local slice + audit).

Remaining: P1/P2 build backlog, then the phase 5 validate/launch plan. Phase 4 spec + first local slice complete 2026-12-21; 20 tests pass.

## Use this in a new session

**This session's objective:** Drive `PLAN.md` from the phase 4 build backlog (P1/P2) and
then phase 5. The phase 3 legal gate is complete and the phase 4 spec/first local slice
are done; the legal gate is not a blocker for private work, and public launch needs a
separate explicit go-ahead. One phase per session unless the user asks for more; finish
each phase by updating `PLAN.md`/`GOAL.md` and committing.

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

### Phase 5 — Validation/launch plan (after phase 4)

1. Plan validation of 50–100 known entities against official sources; measure provenance
   coverage, uptime, correction turnaround, and self-host; announce known gaps; parity
   scorecard later, not a launch excuse.
2. Output: validation/launch checklist and scorecard template; update `PLAN.md`; commit.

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