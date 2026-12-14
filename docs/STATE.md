# STATE — the execution snapshot (the tender's need-to-knows)

**This file is the live state; the manual (the cron prompt) is not.** Whoever
lands work updates the matching lines here *in the same change* — a merged PR
updates its lane, a cut card adds itself, a wave opening flips the wave line.
The tender corrects drift when it verifies (claims are claims). CAPABILITIES.md
owns which capabilities exist; `docs/roadmap-2026-12-14.md` owns the order;
this file owns *right now*.

**As of:** 2026-12-14 late (PR #547).

**Authority order (avoid double-entry):** the board is authoritative for
card status — this file's lane table is *narrative*, corrected when the
tender verifies. CAPABILITIES.md owns which capabilities exist (main:
**4 of 9 shipped** — item, spell & recipe, quest, search); the roadmap owns
order; this file owns *right now*. A fact recorded here must not also be
edited in a second place; the second place cites this one.

## Current wave

**Wave 0 — close what is flying.** Nothing new starts until these land or are
cut. Exit = the oracle spike verdict + addon v1 green + /ask/ visitor-reachable.

## Live lanes

| lane | card(s) | state |
|---|---|---|
| Client oracle | t_d2c8a3db | PRs #543/#544 merged; blocked→running on the forge-vs-CDN-store spike (owner ruled: CDN is the source, no installer; live build 71427 probed) |
| Oracle children (gated) | t_d051900b icons, t_11d9a75a Moonbrook, t_f48de72b avatars, t_8167cd8b armory census, t_285e5ffe census 0–1, t_8710b7b5 trust surface | todo, auto-promote when t_d2c8a3db completes |
| Addon v1 | t_1c717f17 / PR #542 | rework t_c17e99b5 running (fry NOT GREEN: 57-capture acceptance + export.schema validation; storage-lab evidence on card comment 138) |
| Ask engine | t_2f163c7d (card 3) running; t_4a8213a7 gated | cards 1–2 merged (#538, #540) |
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
