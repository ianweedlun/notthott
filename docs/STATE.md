# STATE — the live execution snapshot (the tender's need-to-knows)

**This file is the live state; the manual (the cron prompt) is not.** Whoever lands work updates the matching lines here *in the same change* — a merged PR updates its lane, a cut card adds itself, a wave opening flips the wave line. The tender corrects drift when it verifies (claims are claims). CAPABILITIES.md owns which capabilities exist; `docs/decisions/archive/roadmap-2026-12-14.md` owns the order; this file owns *right now*. Landed/historical narrative lives in `docs/HISTORY.md` (append-only) — no fact is recorded in both places. The board is authoritative for card status; this file's lane table is *narrative*, corrected when the tender verifies.

## Standing owner rulings (one line each; the decision doc owns the full text)

- **Determinism binds at the artifact boundary** — render output is a pure function of (data, design version); design assets externalize with content hashes; gates gain size/duplication budgets; the corpus render is a ship event. `decisions/2026-12-15-determinism-artifact-boundary-ruling.md`
- **CMaNGOS retired as a world-data source** — the world DB is ours, derived from the client-data oracle; build bumps are routine (note the version, update the DB); no owner re-stage exists or may be raised. `docs/decisions/archive/2026-12-15-retire-cmangos-world-db-ruling.md`
- **Client data is Blizzard source only** — CDN assembly and the installed Battle.net client both qualify; installed client = 99 GB (the 331 GB figure is struck as made-up). `decisions/2026-12-15-blizzard-source-ruling.md`
- **Client data is the oracle** for same-build stale replacement; receipts name the actual oracle; `data:` favicons are inline, not off-page. `decisions/2026-12-15-client-data-oracle-and-receipts-ruling.md`
- **The 1.12.1 durability extract is retired** as a value source; the replacement comes from the oracle-derived world DB. `docs/decisions/archive/2026-12-15-retire-1121-durability-extract-ruling.md`
- **Standing pre-approvals** — consult before any owner ask: `decisions/2026-12-14-standing-owner-authority.md`. Wowhead citations dropped entirely; notthott.bot domain — owner handles.
- **Standing owner-proxy** — decisions that do not require the owner route to the owner-proxy (verify routing, merge bless/hold, in-lane sequencing, in-card scope cuts, registered failures); a proxy validation IS the merge authorization; non-delegable: founding intent, credentials, serving infra, crew/model budget, taste & design. `decisions/2026-12-15-owner-proxy-ruling.md`

## As of 2026-12-15 ~19:51 EST

Boot-Key discrepancy RESOLVED and landed (#596, squash `f62f142f59`). The in-flight deploy renders were KILLED by owner order (~18:30 EST) — they rendered the superseded implementation. Site/design cards were paused and recut under the determinism ruling; NPC/vendor data-layer WIP (six commits, `wave3-npc-vendor-pages`) is preserved and resumes under the recut. The recut head landed (**#601**, t_1c9fba8c `site-css-externalize`): the design system is externalized (one `/css/site.css` written by the render, content-hashed `<link>` per page, zero inline `<style>`) with the size/duplication gate; the tender cron is RESUMED (resumed 2026-12-15 ~19:10 EST). Next: perf t_c21e5c7b → deploy v1 → the page cards.

## Current wave

**Wave 3 — world DB + deployment** (opened 2026-12-15 per the retire-CMaNGOS ruling; opener #584 MERGED). Wave 2 CLOSED — exit met (acceptance residual t_e78915d4 closed 2026-12-15). Waves 0–1 closed 2026-12-14 — see `HISTORY.md`.

## Live lanes

| lane | card(s) | state |
|---|---|---|
| Live deploy | t_7f06ed32 | **UNBLOCKED — all prerequisites merged** (#584 landed the 71427 oracle-derived world DB, verifier t_c3d5fdf4). Rebuild + swap from the 71427 read model (SkillLine re-point to `.../1.60.1.71427/SkillLine.csv`); do NOT rebuild from 71346 (drops the 71427 client chips). Busts (avatars) ship live with this swap. |
| Tier-2 extract replacement | t_b2c44c01 | Finding done (no public tier-2 MaxDurability extract; detail in `HISTORY.md`). The retire-CMaNGOS ruling moved the gate to implementation — the replacement is our own oracle-derived world DB, no owner staging. |
| Addon repo | t_94a1e758 | PIN MERGED (#579). Sole open item: apply `addon/AGENTS.md.amendment` → `addon/AGENTS.md` (protected write, owner-present session). t_a8b5a937 dispatchable. |

## Next cardable (in wave order — cut only when the wave opens)

0. **Shippable now:** none. Wave 2's exit condition is MET.
2. **Wave 3:** market pages (freshness first); character & professions view (addon + armory); NPC & vendor pages — world DB: our own 71427 DB derived from the client-data oracle (no owner action). Quest pages shipped (#540, verified t_406baba0).
3. **Wave 4:** DE yield dataset from addon loot logs BEFORE any AH calculator (no Disenchant table in the client — measured Dec 8); /timeline (needs two censuses); Moonbrook/avatars (needs forge models; armour-texture wall named on t_f48de72b).

## Standing gates and how work enters

- `main` protection: squash-only, required checks (contract, importer), strict up-to-date. Merge recipe: update-branch → verify green on the new head → squash with `--match-head-commit`. A CLEAN read can go BEHIND between read and merge.
- **Deploy recipe (the :8765 ship):** render from the model of record (`wow-sync/databases/recipes/wow-forever-db/wow_read.db`, hash-assert vs the shipping card's sha) with `--professions-map` REQUIRED (the pinned SkillLine export; re-point to `.../1.60.1.71427/` once the 71427 read model lands — a hollow join is a gate-caught defect, not a deploy option) → double render → `diff -rq` byte-identical → page/item/precedence gates + check_capabilities → atomic swap of `site/dist` (old tree preserved as `dist.pre<pr>-<time>`) → curl battery.
- Client-build ledger (t_8db675c5): live `--watch` appends to `testing/fixtures/client-build/versions-wowf-ledger.jsonl`; offline `--check` flags `pin-stale` (exit 10) when the observed build is ahead of the recording.
- CDN facts (live-probed 2026-12-14): versions endpoint `us.version.battle.net/v2/products/wowf/versions` (unauthenticated); BuildConfig 71427 carries `patch` + `patch-index`, **no `hotfix` key** — a `hotfix` key appearing is a first-class watcher event.
- Size/duplication gate (`testing/size_gate.py`, in CI): holds per-kind page-size budgets and the >4 KB cross-page rule; the strict server answers `text/css` for the externalized `/css/site.css`.
- Client-material layout (owner, 2026-12-15): oracle store at `/home/ian/notthott/wow-client` (committed manifest path); study material at `~/notthott-lab/wowf/1.60.1.71427/` with `pins.json`; `~/notthott-lab/wowf/LAYOUT.md` is the map. Scratch is never a home — it prunes after 24 h.
- Seats: implementation routes to the implementer seat; verification is never the implementer; the QA seat does visitor proofs; refuted completions are recorded as experiment data.
