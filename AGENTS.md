# AGENTS.md — Notthott agent conventions

Canonical conventions for any agent working in this repo. **Read this file first, every session.** Deeper context: `GOAL.md` (goal + done-when), `PLAN.md` §16 handoff / §17 delegation rulings / §18 roadmap / §19 client-capability rules, `FEATURES.md` §2.1 + §4 parity matrix, `ORACLE.md`, repo `references/` (`doc-lint.md`, `format-facts-sheet.md`) and `notthott` skill `references/` (`site-design.md`, `verify-contract.md`, `data-baselines.md`); dated evidence records in `docs/evidence/`. Decisions are recorded in files (DECISIONS-LOG.md, PLAN.md §17) — never re-argued from chat.

## Delivery pipeline (owner ruling 2026-12-24, DECISIONS-LOG `6f9aaec5`)

- **Small, self-contained items route issues-to-PR:** one GitHub issue (`.github/ISSUE_TEMPLATE/`) carries the detail; ONE implementation session; fix the class, not the symptom; PR body references the issue (`Fixes #N`); **reviewer = amy** (`gh pr review` — REQUEST_CHANGES ≡ REFUSE, APPROVE ≡ BLESS; decider ≠ verifier); merge on green `test`; deploy; close-the-loop comment on the issue.
- **Kanban stays a thin router:** multi-slice chains with file collisions, §17 ruling/co-sign chains, oracle/ops lands, dependency-gated serialization. Cards point at issues; detail lives in the issue.
- **No separate verify card** unless the surface is provenance/density/schema-risky. **No separate land card** unless landing has ops steps (unit flag swaps, DB pin moves) — otherwise the orchestrator deploys after merge in the lane sweep. Per-fix QA rounds are replaced by the standing sweeps (below).

## Always-on conventions

- **Provenance-first:** every displayed value carries build/locale/hotfix/source; missing data says so explicitly; empty ≠ missing is a distinct state. No fake completeness, ever.
- **Deterministic only:** no LLM/freeform generation in any answer path; ask views are typed payloads; eval rows are added, never loosened.
- **Build namespaces never mix:** pin every layer (build, commit, retrieved_at, tool); compare like with like; client-capability claims are measured install-wide (PLAN §19), never assumed from an export census.
- **No bulk export, no asset pack, no Blizzard data/art in git**; icon/model sidecars live outside the repo, display-only.
- **Commit by explicit path** (`git add <files>`) — the shared checkout is a read-only mirror; commit in a worktree or card workspace.
- **`main` is PR-gated:** PR + green `test` + squash only. Never force-push, never rewrite history. **A merge is not landed until deployed** (`deploy.sh <sha>`, then `check-sha.sh` prints MATCH — full 64-hex sha).
- **Owner rulings** (`DECISIONS-LOG.md`, `OWNER-RISK-*.md`) are recorded and never re-argued; no legal-gate language. §17 delegation: defaulted brief decisions are dwight-decided with amy co-signing binding-criterion changes; owner-only items (rules-version bumps, risk acceptances, scope, legal/ToS, overriding amy's verdicts) stay with the owner.

## Verification gates

- Every fix ships a Go gate test (`*_test.go` using `head/internal/gatekit` for live preview/SQL/browser checks; hermetic checks run in CI `go test`, live checks with `NOTTHOTT_DSN` set) probing the exact failure live. `scripts/verify_<topic>.sh` is only for shell/packaging/CI-script gates (PR CI rejects newly added `scripts/verify_*.sh`). A regression test must fail on pre-fix code (sabotage-run). See `notthott` skill `references/verify-contract.md`.
- Provenance/density/schema-risky surfaces additionally get a binding verifier session on the exact sha before land.
- Density: measure the FULL rendered page via Go `semtest.MeasureHTML` / `gatekit.AssertDensity` (or `scripts/density_budget.py` `measure_html` in shell gates) against the budget file, never a partial fragment; breaches from landed features get a dated re-baseline ruling, never silent edits.
- Never report green/merged/MATCH without live evidence of that exact state.

## House UI conventions (audited by the standing HOUSE-CONFORMANCE-SWEEP)

- **Linked record names render `[Name]`** (in-game bracket style) everywhere a link appears; a linked name never renders twice; provenance notes stay outside the brackets; UI labels are not records.
- **Browse pages carry the house `bfilters` form** (search + kind-appropriate selects wired to real data — never a facet with nothing behind it); record pages carry the hero, provenance drawer in page `<footer>`, honest empty states, JSON link.
- **Client text decodes at render:** `$b`/`$B` = line break, escape-first; personalization escapes never get invented values; the provenance drawer keeps the raw string.
- Density budget, `impeccable` detector clean at 1440×900 and 390×844, and JS-off rendering are gates on every UI change.
- **Bug → lesson pipeline:** every fix closes three loops — the fix + Go gate test (or shell script for shell gates), the class-check (grep/probe the pattern everywhere), and the rule (skill/`references/site-design.md` updated same session). Consistency drift is audited by HOUSE-CONFORMANCE-SWEEP, standing per fix batch.

## Technical invariants (code-level — check these before changing the touched systems)

- **Search tiering & fair-share caps:** multi-kind ranking lives in `MergeSearchHits` / `scoreHit` (`head/internal/oracle2/search.go`) with order exact ID > kind order > tier (exact name > prefix > substring/typo) > similarity DESC (deprecated demoted, ID ASC tiebreak); SQL candidate pre-limits in `SearchEntities` must stay above final `limit` (`fetchCap` >= 4x limit, min 100) and never hard-cap per kind at final `limit` before merging, or lower-ID substring matches crowd best-tier hits out.
- **Ask engine is deterministic:** extend the eval rows, never loosen existing expectations; no LLM/freeform generation anywhere in the answer path; supersessions justified + cited.
- **Zone-map pin layers draw ONE pin per entity** (clustered spawn points), never per spawn point; every computed count on a page must equal the ask/API count for the same query on the same build; the pin layer and the ask's drawn/listed counts read the same spawn source.
- **Build-watch is a single poller:** Hermes cron `notthott-build-watch` (default profile) every 15m via the shim → `scripts/watch_build.py --monitor` (stateless, TLS-only, fail-closed `BUILD-UNKNOWN`); never reintroduce a second poller or shared watermark; monitor output byte-stable when unchanged. On a wake, the GOAL.md re-pin clock starts (re-pin pre-authorized per PLAN §17 once Gate X passes; check DBDefs for the new BuildId).

## QA-RED adjudication

Read the QA report's fix routing before cutting the fix chain: a stale pinned data layer / release id / served-config flag is an **ops/data fix** (mint the next pin, amend index/manifest), NOT a bender code card — route: ops/data fix → land+deploy → QA re-attack on the deployed sha. A provenance-defect RED cancels the GOAL.md `trustworthy` claim until fixed and re-verified. Never edit an expected CSV to hide a mismatch: correct the expectation with a cited source or accept explicitly with `--accept` + reason.

## Evidence-record immutability

Dated reports (`QA-UX-ROUND-*.md`, `VALIDATION-RUN-*.md`, sweep reports, closure logs) are evidence records — never edited to change a verdict; a changed verdict gets a NEW dated record. Precision defects without fabrication: land the report as-is, note discrepancies in completion metadata + comments on consuming cards.

## Data-source acquisition bar (owner, 2026-12-23)

New data layers prefer git-pinnable, actively-supported, license-clean datasets (commit/tag-pinnable, known update cadence, live maintainer) over static one-off dumps. Every adopted source is pinned (build/commit/tag/retrieved_at + license in `THIRD_PARTY-NOTICES.md`) and enters as its OWN labeled layer that cross-checks existing layers — never silently replaces one. Survey upstreams of held layers before adopting new sources.
