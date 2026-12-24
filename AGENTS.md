# AGENTS.md — Notthott agent conventions

Canonical conventions for any agent working in this repo. **Read this file first, every session.** Deeper context: `GOAL.md` (goal + done-when), `PLAN.md` §16 handoff / §17 delegation rulings / §18 roadmap / §19 client-capability rules, `FEATURES.md` §2.1 + §4 parity matrix, `ORACLE.md`, `references/` (site-design, verify-contract, data-baselines, icon-sidecar, doc-lint). Decisions are recorded in files (DECISIONS-LOG.md, PLAN.md §17) — never re-argued from chat.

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

- Every fix ships `scripts/verify_<topic>.sh` probing the exact failure live (see `references/verify-contract.md`); a regression test must fail on pre-fix code (sabotage-run).
- Provenance/density/schema-risky surfaces additionally get a binding verifier session on the exact sha before land.
- Density: measure the FULL rendered page (`scripts/density_budget.py` `measure_html`) against the budget file from the deployed sha, never a stale checkout; breaches from landed features get a dated re-baseline ruling, never silent edits.
- Never report green/merged/MATCH without live evidence of that exact state.

## House UI conventions (audited by the standing HOUSE-CONFORMANCE-SWEEP)

- **Linked record names render `[Name]`** (in-game bracket style) everywhere a link appears; a linked name never renders twice; provenance notes stay outside the brackets; UI labels are not records.
- **Browse pages carry the house `bfilters` form** (search + kind-appropriate selects wired to real data — never a facet with nothing behind it); record pages carry the hero, provenance drawer, honest empty states, JSON link.
- **Client text decodes at render:** `$b`/`$B` = line break, escape-first; personalization escapes never get invented values; the provenance drawer keeps the raw string.
- Density budget, `impeccable` detector clean at 1440×900 and 390×844, and JS-off rendering are gates on every UI change.
- **Bug → lesson pipeline:** every fix closes three loops — the fix + verify script, the class-check (grep/probe the pattern everywhere), and the rule (skill/`references/site-design.md` updated same session). Consistency drift is audited by HOUSE-CONFORMANCE-SWEEP, standing per fix batch.
