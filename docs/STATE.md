# STATE — the execution snapshot (the tender's need-to-knows)

**This file is the live state; the manual (the cron prompt) is not.** Whoever
lands work updates the matching lines here *in the same change* — a merged PR
updates its lane, a cut card adds itself, a wave opening flips the wave line.
The tender corrects drift when it verifies (claims are claims). CAPABILITIES.md
owns which capabilities exist; `docs/roadmap-2026-12-14.md` owns the order;
this file owns *right now*.

**As of:** 2026-12-14 20:06 EST — Wave 0 exit met (#550, 6566636015; ask
card 4 #549, b234b763a4). Wave 1 in flight: #554 armory census merged
(squash 7b24028f, 20:00 EST) and #555 source register merged (squash
45413bd35d, 20:05 EST); re-pin t_5a93f6c6 + assembler t_ba433b23 ready.

**Authority order (avoid double-entry):** the board is authoritative for
card status — this file's lane table is *narrative*, corrected when the
tender verifies. CAPABILITIES.md owns which capabilities exist (main:
**6 of 10 shipped** with this PR's ask & chat flip — item, spell & recipe,
quest, search, ask & chat, character state view); the roadmap owns
order; this file owns *right now*. A fact recorded here must not also be
edited in a second place; the second place cites this one.

## Current wave

**Wave 1 — the corpus is our own extraction.** Wave 0 closed 2026-12-14
with all three exits done: oracle spike verdict (#550, merged as
6566636015 — forge census at 1.60.1.71427 in-tree, 35 tables exported,
wago reconciliation 17/26 byte-identical, 9 diffs all TACT-encrypted
rows), addon v1 green (#542, `/character/` visitor-reachable), /ask/ live
(#546 + #549, deployed to :8765; search.json 63,210 entries, zero null
urls, re-verified 18:26 EST). Wave 1 = re-point the client-oracle
consumers from the wago pins to `client-tables/1.60.1.71427` (carded:
t_5a93f6c6, ready) with the CDN store assembler promoted to a committed,
gated tool alongside it (t_ba433b23, ready). `docs/source-register.md`
is MERGED (#555, squash 45413bd35d, 20:05 EST); the precedence-gate
register check rides in that batch (comment 135 on t_d2c8a3db was the spec).

## Live lanes

| lane | card(s) | state |
|---|---|---|
| Client oracle | t_d2c8a3db | **DONE** — PR #550 merged (squash 6566636015); ruling recorded at `docs/decisions/2026-12-14-client-oracle-cdn-extraction-ruling.md`. Follow-ups carded: consumer re-pin t_5a93f6c6, assembler promotion t_ba433b23 (both ready). |
| Oracle children (promoted) | t_d051900b icons MERGED — PR #552; t_285e5ffe census 0–1 MERGED — PR #553; t_8167cd8b armory MERGED — PR #554; t_57153d52 source register MERGED — PR #555; running: t_11d9a75a Moonbrook; ready: t_8710b7b5 trust surface, t_f48de72b avatars, t_ba433b23 assembler | auto-promoted when t_d2c8a3db completed; the dispatcher admits them as the seat frees |
| Addon v1 | t_1c717f17 / PR #542 | **MERGED** (squash 535b0a4a, 17:18 EST) after rework t_c17e99b5 — fry re-verify t_f013ff35 GREEN (57/57 captures, 63 gate plants die, schema-99 refuses by name) + dwight browser proof t_9fde4015 GREEN. Deployed to :8765 17:28 EST (model of record `518744a2…`, double render byte-identical, all gates green, `/character/` 200 with `data-origin="visitor"` stamps). A redundant second re-verify (t_8b14b6ce, spawned by a parallel run) was still in flight at merge; its verdict is moot but its evidence lands on the card. |
| Ask engine | t_4a8213a7 (card 4) **MERGED** — PR #549 (squash b234b763a4, 18:25 EST): question gate + no-model gate + CI wiring + CAPABILITIES flip (6/10 shipped); fry verify t_4ff57f03 GREEN. Ask cards 1–4 all merged (#538/#540/#546/#549); t_2f163c7d (card 3) **MERGED** (#546, squash 802ee2afbe, 18:03 EST) — fry verify t_d6970ebd GREEN (10/10); branch was BEHIND main so main was merged via throwaway worktree and the merged tree re-verified locally (all gates + cargo + smoke) before push; deployed to :8765 18:04 EST (double render byte-identical, model of record `518744a2…`, serve unit restarted for the new route) | cards 1–3 merged (#538, #540, #546) |
| Market | PR #545 merged | first snapshot pinned (104,290 entries); next cards wait for Wave 2 freshness display |
| Addon repo | t_94a1e758 | **BLOCKED on owner remote writes** — local repo fdd213907 / tag v0.25.0 (240 checks, 0 failures) + notthott pin dac67751ae ready; owner must create `ianweedlun/notthott-addon`, push, and merge dac67751ae; t_a8b5a937 waits for the import proof |

## Next cardable (in wave order — cut only when the wave opens)

1. **Wave 1:** corpus re-pin t_5a93f6c6 from own extraction at 71427
   (supersedes wago ETL of 71346) and assembler promotion t_ba433b23
   (ready) — the precedence gate grows the register check inside that batch.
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
