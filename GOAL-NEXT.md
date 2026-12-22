# Notthott — Next Session Goal (2026-12-23+): beat foreverdb.net

## Goal

Beat foreverdb.net: make Notthott the trustworthy, map-first, ask-with-graphics WoW: Forever reference.
Finish the in-flight data/verification wave, then land the first visible wedge features: typed world data
live, maps v0, and one ask-with-graphics view — each behind provenance, eval rows and QA sign-off.

## Read first

`PLAN.md` §16 (session handoff 2026-12-22), `GOAL.md`, `PAGES.md`, `TOOLS-LANDSCAPE.md`,
`DEEP-SPIKE-POLESTAR-FOREVER-DB.md`, `QA-UX-ROUND-05.md`, `FEATURES.md` (when landed, card `t_4d21c9c8`),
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

1. All queued amy verifications closed with a recorded verdict + evidence: quest slice (`t_770e0dc6`),
   world v2 import (`t_99d0bf36`), NOTICE check 4 re-verify (`t_01cc470a`).
2. **Typed world data is live**: v2 wiring (`t_253fb08a`) merged, ops deploy (`t_368b2ea9`) done, QA-06
   (`t_9cca483c`) and QA-07 (`t_7b064947`) signed off; `:8123` serves typed rewards/objectives with
   provenance on quest pages.
3. **`world:polestar` imported** (`t_888fc35f`), verified, and wired (`t_2a1bd3d0`) per the owner rulings below.
4. **Maps v0**: maps brief (`t_bdde2d30`) + art/projection spike (`t_00336dc1`) landed; a zone page renders
   client zone-map art with correctly projected pins from world spawns, honest coordinates label, art in
   the sidecar outside the repo.
5. **Ask with graphics v1**: one deterministic view (`locate` or `area`) on an ask answer, eval rows added
   first, tests, and a QA sign-off on the deployed demo.
6. **`FEATURES.md`** (`t_4d21c9c8`) landed with the beat-foreverdb matrix; owner picked the next 6; cards
   cut for the top items.
7. Board clean: every ready/running card is done or blocked with a written owner question; `origin/main` ==
   local `main`; `PLAN.md` updated and committed.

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

## Open owner decisions (needed before polestar conflict wiring)

1. Conflict display on shared IDs: both values + layer chips (recommended) vs prefer one per field.
2. Reputation display source: our v2 multi-faction list vs Polestar per-row rewards (1,850 quests conflict).
3. Objectives: keep Questie text (648 honest nulls) + Polestar typed targets/counts for structure (recommended).
4. Attribution scope: include the CC BY 4.0 own layer (mechanics/steps/notes) in the `world:polestar` import
   now, or GPL core tables only.
5. Pin cadence: re-pin `world:polestar` every data release or only when `clientBuild` changes.

## First moves

1. `kanban_list` + `git fetch` — see what landed; drain amy verifications first.
2. When `t_253fb08a` promotes (v2 wiring), review + merge + trigger ops deploy → QA-07.
3. Collect `FEATURES.md` → present the next-6 to the owner → cut cards for the picks.
4. Maps brief → art/projection spike → build the v0 zone page map.
5. As each deep spike lands (EG Link `t_8c949926`, ForeverDB `t_d80e08b5`, WoWDBDefs `t_bf9ea66d`,
   cjber `t_419e7b04`, cascette-rs `t_69dfe8f9`, guidance `t_730fafaf`), cut import/consume cards when the
   verdict is "consume", and close the rest.
