# Notthott — Goal: match foreverdb.net, then beat it (2026-12-23)

## Goal

Match foreverdb.net on the baseline bar — a player coming from ForeverDB must find a real,
trustworthy Forever database here — then beat it on the five wedges it structurally cannot match.
**Match is the floor, not the win:** we do not win by out-breadthing them (FEATURES.md §2.1/§4 —
they have vendors, gear/BiS planner, sim, logs, armory, years of head start on surfaces we hold no
honest data for).

**One-line version:** make Notthott the trustworthy, map-first, ask-with-graphics WoW: Forever
reference — everything ForeverDB offers that our data supports, done honestly, plus the things
they can't copy.

**Trustworthy claim — restored (2026-12-23):** the wedge-3 "trustworthy" claim cancelled by
QA-36's provenance RED-1 (stale oracle pin) is restored. Release v2026.12.2 re-pinned the oracle
the unit actually serves, and QA-UX-ROUND-42 went **GREEN** on deployed sha
`2bfacc135a818673d91ce7338b3dc6d28e2eb9aa3dca4092133da388ba9c42ba` — release pin hash-true on
disk and in the effective `ExecStart`, rules_version 1.3 across oracle DB→index→manifest, full
wedge-3 sweep passed (page↔API↔SQL parity exact, gate MATCH open+close). Report:
`QA-UX-ROUND-42.md`.

## Match — the baseline bar (FEATURES.md §2.1)

A surface counts as matched only when it is **live, QA-signed on the deployed SHA, and the API
agrees with the page**; only then is its FEATURES.md §4 parity-matrix row flipped, with URL +
deploy SHA recorded. Surfaces we hold no honest data for stay `wait-for-data` and say so — never
faked, stubbed, or Classic-silent-mixed to close a row. That last rule is the standing attack on
ForeverDB (unmarked Speculation: Classic data) and we do not copy it.

## Beat — the five wedges (PLAN.md §18)

1. **Provenance-first synthesis** — one value per field, conflicts only in the drawer, conflicts
   ledger. They label everything inline and merge to a single truth; we show where every value
   came from.
2. **Deterministic ask answers with graphics** (`area`, `locate`, `chain`) — they have none.
3. **Open, pinned, reproducible Diff + data-release page** — theirs is closed and curated.
4. **Free open API + embeds + AGPL self-host** — theirs is $5.99/mo, keyed, watermarked.
5. **Map-first record pages** — zones + layer-tagged pins, SSR, JS-off fallback, deep URLs.

## Done when

1. Every FEATURES.md §4 parity row we can honestly close is closed (live + QA-signed on the
   deployed SHA + API parity), and every remaining row names its specific data gap explicitly.
2. All five wedges are live and QA-signed on the deployed SHA — the measuring stick is
   `check-sha.sh` verdict MATCH plus the QA round report, not a board status.
3. Cadence kept: each new Forever build is re-pinned and the Diff/data-release page updated within
   one week of the build-watch wake (re-pin pre-authorized per PLAN.md §17).
4. Trust holds under attack: every QA round on a wedge surface is GREEN with zero
   provenance-defect REDs. One false provenance sentence (the QA-10 class of defect: a wrong build
   pin on 802 quests, an API failing its own published schema) cancels the "trustworthy" claim
   until fixed and re-verified.

## Sequence

`PLAN.md` §18 is the roadmap and supersedes any draft list here: A — make the Oracle trustworthy
(QA-10 REDs) → B — land the built-but-dangling surfaces (dungeons, item sets) → C — breadth on
held data, each surface gated on its own QA round → D — the open beat (Diff + data-release page).
Standing gap sweeps (QA-GAP-SWEEP-01 convention) run after each fix batch deploys.

## Read first

`PLAN.md` §16 (handoff), §17 (rulings), §18 (roadmap), `FEATURES.md` §2.1 (baseline bar + their
verified weaknesses) and §4 (parity matrix), `ORACLE.md`, `UX-BEAT-PLAN.md`, skill `notthott`
(conventions + ops). Anchors: repo `/home/ian/projects/notthott`; live demo
`https://notthott.weedlun.me` → `:8123` (deploy: `/home/ian/notthott-serve/deploy.sh <SHA>`, then
`check-sha.sh` must print MATCH); private data `/home/ian/notthott-data/`; board `notthott`
(fry briefs · bender implements · amy verifies · dwight QA · orchestrator lands).

## Constraints (carry-overs, do not relax)

- Deterministic only; no LLM/freeform answer generation — ask views are typed payloads rendered by
  templates, eval-first (add rows, never loosen existing expectations; supersessions justified + cited).
- Provenance-first: layer labels, honest empty-vs-missing, conflicts shown not hidden, never
  silently override one layer with another.
- Owner risk acceptances (`OWNER-RISK-*.md`) are recorded — do not re-argue; no legal-gate language.
- No bulk export / asset pack / Blizzard data or art in git; art and map tiles display-only
  outside the repo (icon-sidecar pattern).
- Mixed-build rule: Forever 1.60.1 live vs PTR vs Classic Era are separate namespaces; pin every
  layer (build, commit, retrieved_at, tool).
- Client-capability claims are measured, never assumed (PLAN.md §19; ledger:
  `CLIENT-COVERAGE.md` + `CLIENT-DISCOVERY-2.md`).
- GitHub: push via PR only (`main`-gate: PR + squash + required `test`); `gh` needs
  `export GH_CONFIG_DIR=/home/ian/.config/gh`; a merge is not landed until deployed and
  `check-sha.sh` prints MATCH.
