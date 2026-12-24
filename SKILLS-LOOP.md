# SKILLS-LOOP.md — skill audit and routing (2026-12-22)

Research question: which installed skills are we **not** using, and which should we be using **more**?
Grounded on the local inventory (`~/.hermes/skills` + 5 worker profiles), the kanban board DB
(`~/.hermes/kanban/boards/notthott/kanban.db`, 144 cards), and repo docs on `origin/main` (`6edfb3f`).

## 0. Measured state (2026-12-22)

- 154 skills in the default profile; each worker profile carried 144–148. Missing from every worker
  profile before this audit: `phase-closure`, `kanban-background-work`, `wow-data-product`,
  `wow-research`, `credit-triage` (+ `sdlc-review` missing in orchestrator). **Installed to all five
  worker profiles this session.**
- Kanban card `skills=` forcing: of 144 created events, **122 carried no skills**, 13 `["notthott"]`,
  5 `["notthott-qa"]`, 4 `["impeccable", …]` (new UX chains). Skill loading is almost never forced.
- Repo-doc references to skills: `sketch` 30, `adversarial-ux-test` 6, `wow-research` 4,
  `wow-data-product` 3, `impeccable` 3. Everything else in the catalog is unwired.
- Practical in-use set today = `notthott`, `notthott-qa`, `sketch`, `adversarial-ux-test`, `impeccable`.
  That is ~5 of ~35 skills that are genuinely relevant to this project.

## 1. Use NOW — the gap is costing us today

| Skill | Evidence it is needed | Trigger / how it is used |
| --- | --- | --- |
| `agent-merge-conflict-arbiter` | installed everywhere, zero references; PR #34 (`server.py` conflict), #37, #39 (`openapi.yaml`/tests unions) each resolved ad hoc | `land.sh` exit 1 → spawn a neutral arbiter subagent with both diffs + both intents; neither original worker self-adjudicates |
| `kanban-background-work` | our work is 7-card chains; the skill (outcomes not activity, 3–5 task sets, acceptance + stop conditions) was default-only | orchestrator card-cutting, every fan-out (now installed) |
| `phase-closure` | waves close every few hours (QA-11 triage, dungeons, item sets, UX plan) with no closure checklist | orchestrator at each wave close: inventory → verify → update `PLAN.md` / `UX-BEAT-PLAN.md` → land |
| `dynamic-workflow` | installed everywhere, unused; fan-out waves ahead (browse filters ×5 kinds, ask eval rows, map pins) | plan-in-code fan-out when a task splits >10 units; adversarial verification pass |
| `grill-me` | UX plan P1/P2 and launch/hosting decisions are un-grilled | adversarial plan interview before cutting P1 cards and before any public-launch move |
| `one-three-one-rule` + `decision-questionnaire` | owner-decision cards exist (`t_3ac513aa` used 1-3-1 once); FEATURES §8 still holds owner rulings | mandated format for every owner-decision brief; questionnaire when the decision is not answerable in chat |
| `wow-data-product` + `wow-research` | the project's own domain skills (provenance model, build-pinned KB) — default-only, never loaded by workers | installed to all five workers; cite in fry briefs and amy verifies |
| `rest-graphql-debug` | QA rounds test the live JSON API + OpenAPI (status, schema, auth, CORS) | dwight API gate step; amy contract checks |
| `python-debugpy` | server.py is ~4k lines; tracebacks debugged by print loops | live pdb/debugpy on failing server tests instead of print roulette |
| `hermes-agent-skill-authoring` | we hand-edited 7 SKILL.md files this week | load before any skill edit so frontmatter/structure rules are followed |

## 2. Use SOON — wire when the lane starts

| Skill | Lane | Use |
| --- | --- | --- |
| `concept-diagrams`, `archify` | UX P1.3 | prototype the ask `chain` prereq DAG and map pin legend before building |
| `pr-lens` | landings (amy/orchestrator) | animated diff/data-flow SVG in big PR descriptions (dungeons #39, oracle wiring) |
| `code-wiki` | docs | architecture wiki + Mermaid for `toolkit/` (no architecture doc today) |
| `ast-grep` | refactors | structural sweeps across `server.py`/templates/tests instead of regex sed |
| `design-md` | DESIGN.md | validate/export our DESIGN.md token spec on changes |
| `live-dashboard` | FEATURES §6 lane C | public coverage/gap dashboard (manifest + DB counts); internal QA/board dashboard |
| `watchers` | ops | build watcher (`t_aeda4c65`) + competitor change watcher (ForeverDB/Wowhead pages, watermark dedup, cron) |
| `domain-intel` | launch | NAME-CLEARANCE.md trail; `notthott.bot` DNS/TLS check |
| `publish-site` | hosting decision | versioned deploys + preview + rollback once the owner picks a host |
| `scrapling`, `parallel-cli` | competitor research | Wowhead Forever pages 403 plain curl; scrapling for bot-walled pages, parallel-cli for deep research |
| `simple-english` | UX P2.4 (grandma round) | ASD-STE100 pass on ask copy, empty states, error copy |
| `qmd` | evidence search | find prior QA/audit evidence across docs, reports and worktrees |
| `web-pentest` (authorized, own site only) | launch readiness | headers/CORS/input handling pass before public launch |
| `setup-wizard-generator` | docs/evidence/SELF-HOST.md | bash wizard for self-hosters |
| `credit-triage` | ops | when credits drain: attribute the burn, stop it (now installed in workers) |

## 3. Deliberately skip (so "not using" is a decision, not an oversight)

`hermes-computer-use`, `wine-battlenet-wow-install`, `wow-addon-install` (local client setup, done),
`hermes-model-roster` (no model change), `sdlc-review` (we don't use the kanban `review` lane — our loop
uses separate QA + triage cards; adopt `kanban_request_review` for amy first if that changes),
`kanban-video-orchestrator`, `memento-flashcards`, all finance/mlops/media/gaming/finance skills.

## 4. How this sticks

1. **Force the skill on the card:** `skills=[...]` at `kanban_create` — `notthott` everywhere;
   `+notthott-qa` on QA rounds; `+impeccable` on UI cards; `+wow-data-product,+wow-research` on briefs
   and verifies; `+agent-merge-conflict-arbiter` on any conflict-resolution card; `+dynamic-workflow` on
   fan-out cards.
2. **Routing table in the `notthott` skill** (all copies) so a worker reaches for the right skill without
   being told each time.
3. **Wave-close check (phase-closure):** confirm the lane's skills were actually loaded/used; if a skill
   was needed and not used, add its trigger to this table.
4. **Install parity:** worker profiles must carry every relevant skill — missing ones were copied from the
   default profile 2026-12-22 (full bundle dirs, not stubs; verify with `scripts/VERSION` or a reference
   file present).
