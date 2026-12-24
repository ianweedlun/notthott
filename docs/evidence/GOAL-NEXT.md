# Notthott — Next Session Goal (2026-12-23+): beat foreverdb.net

> **Superseded 2026-12-23:** the standing goal now lives in `GOAL.md` ("match foreverdb.net, then
> beat it"). Kept for history; its first-moves list is carried by `PLAN.md` §18.

## Goal

Beat foreverdb.net: make Notthott the trustworthy, map-first, ask-with-graphics WoW: Forever reference.
Finish the in-flight data/verification wave, then land the first visible wedge features: typed world data
live, maps v0, and one ask-with-graphics view — each behind provenance, eval rows and QA sign-off.

## Read first

`PLAN.md` §16 (session handoff 2026-12-22), `GOAL.md`, `PAGES.md`, `docs/evidence/TOOLS-LANDSCAPE.md`,
`docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`, `docs/evidence/QA-UX-ROUND-05.md`, `FEATURES.md` (when landed, card `t_4d21c9c8`),
skill `notthott` (conventions + ops), skills `wow-research` and `wow-data-product` for research/product rules.

Anchors: repo `/home/ian/projects/notthott`; live demo `https://notthott.weedlun.me` → `:8123`
(deploy: `/home/ian/notthott-serve/deploy.sh <merged SHA>`; owner ruling: a merge is not landed until it is deployed: after merge run /home/ian/notthott-serve/deploy.sh <origin/main>, then /home/ian/notthott-serve/check-sha.sh must print verdict MATCH); private data `/home/ian/notthott-data/`
(client export `wowf-1.60.1.71542.sqlite`, `world-questie-5a68449a377a.sqlite` v1,
`world-questie-5a68449a377a-v2.sqlite` v2, `world-polestar-2026.12.1.sqlite` after `t_888fc35f`);
icons sidecar `:8125`; map sidecar target `/home/ian/notthott-maps/`; local Wine client
`/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft` (`_forever_`, 1.60.1.71542,
Questie/QuestieDB addons installed). Board: `notthott` (fry briefs · bender implements · amy binding
verifies · dwight QA · default ops/orchestrator · orchestrator pushes PRs).

## Done when

Status 2026-12-22 evening (see `PLAN.md` §18 for the current roadmap — it supersedes this draft list):

1. All queued amy verifications closed — **done** (quest slice, world v2 import, NOTICE check 4).
2. Typed world data live — **done** (`#26` wiring + ops deploy; QA-07 fixes `#33`); the Oracle
   synthesis replaced it on the live pages (`#34`), QA round 10 refused with 5 REDs — fix chain in
   flight.
3. `world:polestar` imported, verified, wired — **done** (import + Oracle v1; polestar is an Oracle
   input layer).
4. Maps v0 — **done** (`#31`, `/zones/{id}` live).
5. Ask with graphics v1 (`area` intent) — **built**; QA sign-off on the deployed demo still owed.
6. `FEATURES.md` landed; owner picked **all six** next features (`PLAN.md` §17) — **done**.
7. Board clean, `origin/main` == deployed (`check-sha` MATCH), `PLAN.md` updated — **done**.

## Constraints (carry-overs, do not relax)

- Deterministic only; no LLM/freeform answer generation — ask views are typed payloads rendered by
  templates, eval-first (add rows, never loosen existing expectations; supersessions justified + cited).
- Provenance-first: layer labels, honest empty-vs-missing, conflicts shown not hidden, never silently
  override one layer with another.
- Owner risk acceptances (`OWNER-RISK-*.md`) are recorded — do not re-argue; no legal-gate language.
- No bulk export / asset pack / Blizzard data or art in git; art and map tiles display-only outside repo
  (icon-sidecar pattern).
- Mixed-build rule: Forever 1.60.1 live vs 1.60.2 PTR separate; pin every layer (build, commit,
  retrieved_at, tool).
- GitHub: push via PR only (`main-gate`: PR + squash + required `test`); `gh` needs
  `export GH_CONFIG_DIR=/home/ian/.config/gh`; deploy via `deploy.sh <merged SHA>` after verify.
  Owner ruling: a merge is not landed until it is deployed: after merge run /home/ian/notthott-serve/deploy.sh <origin/main>, then /home/ian/notthott-serve/check-sha.sh must print verdict MATCH.

## Open owner decisions

None blocking: the five polestar conflict-wiring questions drafted here were ruled in `PLAN.md` §17
(synthesis not option menus; reputation = v2 multi-faction primary; objectives = typed structure +
text fallback; CC BY 4.0 own layer included; re-pin every data release) and the precedence table is
`ORACLE.md` rules v1. Reconcile `FEATURES.md` §8 only if a new question comes up.

## First moves (current queue — `PLAN.md` §18)

1. Fix QA-10 REDs on the Oracle pages/API → land + deploy → QA round 11; the QA triage card keeps
   the loop closed.
2. Rebase + verify + land the two dangling surfaces that are already built and tested: dungeons
   (`cd49f4f`), then item sets (`dead0e65`) — each gets its own QA round on the live URL.
3. Breadth on held data: reputation pages, spell effect breakdown, search filters, `locate`/`chain`
   ask intents with graphics, coverage dashboard.
4. Open beat: Diff page + data-release page on the pinned Forever-vs-Era diff.
