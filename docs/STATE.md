# STATE — the execution snapshot (the tender's need-to-knows)

**This file is the live state; the manual (the cron prompt) is not.** Whoever
lands work updates the matching lines here *in the same change* — a merged PR
updates its lane, a cut card adds itself, a wave opening flips the wave line.
The tender corrects drift when it verifies (claims are claims). CAPABILITIES.md
owns which capabilities exist; `docs/roadmap-2026-12-14.md` owns the order;
this file owns *right now*.

**As of:** 2026-12-14 18:12 EST — /ask/ is LIVE (PR #546 merged + deployed
to :8765); card 4's gates are in independent verification (PR #549).

**Authority order (avoid double-entry):** the board is authoritative for
card status — this file's lane table is *narrative*, corrected when the
tender verifies. CAPABILITIES.md owns which capabilities exist (main:
**6 of 10 shipped** with this PR's ask & chat flip — item, spell & recipe,
quest, search, ask & chat, character state view); the roadmap owns
order; this file owns *right now*. A fact recorded here must not also be
edited in a second place; the second place cites this one.

## Current wave

**Wave 0 — close what is flying.** Exit = the oracle spike verdict + addon
v1 green (**done**: #542 merged, `/character/` visitor-reachable) + /ask/
visitor-reachable (**done**: #546 merged as 802ee2afbe, deployed to :8765,
`/ask/?q=…` 200 with byte-identical repeats; search.json 63,210 entries,
zero null urls).

## Live lanes

| lane | card(s) | state |
|---|---|---|
| Client oracle | t_d2c8a3db | PRs #543/#544 merged; blocked→running on the forge-vs-CDN-store spike (owner ruled: CDN is the source, no installer; live build 71427 probed) |
| Oracle children (gated) | t_d051900b icons, t_11d9a75a Moonbrook, t_f48de72b avatars, t_8167cd8b armory census, t_285e5ffe census 0–1, t_8710b7b5 trust surface | todo, auto-promote when t_d2c8a3db completes |
| Addon v1 | t_1c717f17 / PR #542 | **MERGED** (squash 535b0a4a, 17:18 EST) after rework t_c17e99b5 — fry re-verify t_f013ff35 GREEN (57/57 captures, 63 gate plants die, schema-99 refuses by name) + dwight browser proof t_9fde4015 GREEN. Deployed to :8765 17:28 EST (model of record `518744a2…`, double render byte-identical, all gates green, `/character/` 200 with `data-origin="visitor"` stamps). A redundant second re-verify (t_8b14b6ce, spawned by a parallel run) was still in flight at merge; its verdict is moot but its evidence lands on the card. |
| Ask engine | t_4a8213a7 (card 4) PR #549 open (question gate + no-model gate + CI + CAPABILITIES flip), verify card t_4ff57f03 with fry; t_2f163c7d (card 3) **MERGED** (#546, squash 802ee2afbe, 18:03 EST) — fry verify t_d6970ebd GREEN (10/10); branch was BEHIND main so main was merged via throwaway worktree and the merged tree re-verified locally (all gates + cargo + smoke) before push; deployed to :8765 18:04 EST (double render byte-identical, model of record `518744a2…`, serve unit restarted for the new route) | cards 1–3 merged (#538, #540, #546) |
| Market | PR #545 merged | first snapshot pinned (104,290 entries); next cards wait for Wave 2 freshness display |

## Next cardable (in wave order — cut only when the wave opens)

1. **Wave 1:** corpus re-pin from own extraction at 71427 (supersedes wago
   ETL of 71346); `docs/source-register.md` (comment 135 on t_d2c8a3db is
   the spec); precedence gate grows the register check.
2. **Wave 2 (with the re-pin):** the trust surface batch is already carded
   (t_8710b7b5); parity register + search chips ride inside it.
3. **Wave 3:** quest pages (corpus ready); market pages (freshness first);
   character & professions view (addon + armory); NPC & vendor pages —
   **owner input: server world DB re-stage**.
4. **Wave 4:** DE yield dataset from addon loot logs BEFORE any AH
   calculator (no Disenchant table in the client — measured Dec 8);
   timeline (needs two censuses); Moonbrook/avatars (needs forge models;
   armour-texture wall named on t_f48de72b).

## Known gates and standing facts

- `main` protection: squash-only, required checks (contract, importer),
  strict up-to-date. Merge recipe: update-branch → verify green on the new
  head → squash with `--match-head-commit`. A CLEAN read can go BEHIND
  between read and merge; the API's refusal text doesn't say so.
- **Deploy recipe (the :8765 ship, updated for #542):** render from the
  model of record (`wow-sync/databases/recipes/wow-forever-db/wow_read.db`,
  hash-assert against the sha in the shipping card's evidence) with
  **`--professions-map` REQUIRED** — the pinned SkillLine export at
  `wow-sync/databases/recipes/wago-cache/1.60.1.71346/SkillLine.csv`.
  Without it `professions.json` renders `{}` and `page_gate`'s supplied-tree
  visitor check fails by design (`profJoined=False`) — a hollow join is a
  gate-caught defect, not a deploy option. Then: double render →
  `diff -rq` byte-identical → page/item/precedence gates + check_capabilities
  on the supplied tree → atomic swap of `site/dist` (old tree preserved as
  `dist.pre<pr>-<time>`) → curl battery. No unit restart needed: the strict
  handler opens files per request.
- Notthott CDN facts (live-probed 2026-12-14): versions endpoint
  `us.version.battle.net/v2/products/wowf/versions` (unauthenticated);
  BuildConfig for 71427 carries `patch` + `patch-index`, **no `hotfix`
  key** — DB2 hotfix records are server-side at login, not on the CDN; the
  watcher should treat a `hotfix` key appearing as a first-class event.
- Owner rulings standing: CDN is the client-data source (no installer);
  Wowhead citations dropped entirely; notthott.bot domain — owner handles.
- bender seat: not for implementation (three refuted completions).
  fry = discovery + verification; amy = verification; dwight = visitor
  proofs. Verification is never the implementer.
