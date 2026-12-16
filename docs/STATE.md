# STATE — the execution snapshot (the tender's need-to-knows)

> **2026-12-15, owner ruling
> `2026-12-15-owner-proxy-ruling.md`:** decision points that do not
> require the owner route to the **standing owner-proxy** — verify routing,
> merge bless/hold, in-lane sequencing, in-card scope cuts, registered
> failures. Recorded per ruling in the card thread; precedent-setting ones
> land in `docs/decisions/`. Non-delegable: founding intent, credentials,
> serving infra, crew/model budget, matters of taste and design.
> Owner amendment same day: **a proxy validation IS the merge
> authorization** — validated changes squash-merge under the repo's normal
> discipline; owner decisions are for taste and design. Mechanics (seats,
> dispatch, merge plumbing) are out of tree: `~/hermes-setup/decisions/`.

> **2026-12-15 (~18:20–18:30 EST), owner ruling
> `2026-12-15-determinism-artifact-boundary-ruling.md`:** determinism binds at
> the artifact boundary — render output is a pure function of (data, design
> version); the data layer and the design layer iterate independently.
> "Deterministic" was being conflated with "self-contained" (single-file
> pages with inlined styles — 11.8 KB/style block, ~60% of every page,
> ~400 MB duplicated corpus-wide); that conflation is named and refused.
> Design assets externalize with content hashes and swap without re-render;
> gates gain size/duplication budgets; design iterates on the fixture, the
> corpus render is a ship event. The in-flight deploy renders were KILLED by
> owner order (~18:30 EST) — they rendered the superseded implementation.
> All site/design cards were paused and recut under this ruling; NPC/vendor
> data-layer WIP (six commits, `wave3-npc-vendor-pages`) is preserved and
> resumes under the recut. **The recut has landed its head (below) — the
> tender cron is RESUMED** (resumed 2026-12-15 ~19:10 EST with the
> `site-css-externalize` branch staged).
>
> **2026-12-15 (~19:30 EST), recut head STAGED (t_1c9fba8c, branch
> `site-css-externalize`):** the design
> system is externalized — one `/css/site.css` written by the render, one
> content-hashed `<link>` per page (`?v=` = the asset's sha256 prefix,
> repeated on the count line as `css_sha256=`), zero inline `<style>`
> blocks on any page kind, and the size/duplication gate
> (`testing/size_gate.py`, CI) holds per-kind page-size budgets and the
> >4 KB cross-page rule and asserts the strict server answers `text/css`.
> Measured (fixture A/B, main's renderer vs this branch): item pages
> 17,146 → 5,393 bytes avg, fixture tree −60%. Honest correction to the
> ruling's ~400 MB figure: only shell pages (item, prove-it, search,
> landing, character) carried the inline block — spell (32,184 pages) and
> quest pages had bare heads — so the projected real-corpus delta is
> ≈ −230 MB (~28% of ~810 MB), not half. The design layer now iterates on
> the fixture; the corpus render is a ship event (deploy t_7f06ed32).
> Sequence after this card: perf t_c21e5c7b → deploy v1 → the page cards.
>
> **2026-12-15 (~21:15 EST), render perf STAGED (t_c21e5c7b, branch
> `render-perf-parallel`):** the multi-hour render is dead. Profile-first
> verdict: the cost was never I/O and never the serial loop — the renderer
> re-parsed the compile-time comment JSON (templates + the 331 KB cast)
> through the hand-rolled parser on EVERY page (gdb sampling: 10/10
> samples inside `comments::Parser`; sys ≈ 0.04% of wall). Fix one: the
> constant parse is cached once per process (`OnceLock`, same values and
> errors) — fixture A/B 42.18 s → 0.55 s, byte-identical. Fix two: the
> item/spell/quest page loops render on std scoped threads (no new
> dependency; per-worker read connections since rusqlite is not Sync;
> deterministic counter/icon-set merge). Full real corpus (build
> 1.60.1.71427, 57,651 pages): ~3 s wall, twice, byte-identical between
> runs — against ~7.3 h extrapolated for the old serial binary (measured
> 0.454 s/page on the same path). Gates: fixture goldens zero-diff,
> double-render `diff -rq` clean, real-model gate green on the full
> corpus, page/design/precedence/integration green.
> Sequence from here unchanged: deploy v1 → the page cards.

> **2026-12-15, owner ruling `2026-12-15-retire-cmangos-world-db-ruling.md`:**
> CMaNGOS data is retired as a source for our world data. There is no owner
> re-stage of the server world DB — that ask does not exist and must not be
> raised. The world DB is ours, derived from the client-data oracle; build
> bumps are routine (note the version, update the DB).

**This file is the live state; the manual (the cron prompt) is not.** Whoever
lands work updates the matching lines here *in the same change* — a merged PR
updates its lane, a cut card adds itself, a wave opening flips the wave line.
The tender corrects drift when it verifies (claims are claims). CAPABILITIES.md
owns which capabilities exist; `docs/roadmap-2026-12-14.md` owns the order;
this file owns *right now*.

**As of:** 2026-12-15 19:51 EST — the Boot-Key discrepancy is RESOLVED and
LANDED (#596, squash `f62f142f59`, 17:39 EST): the discovery seat's reconciliation
(t_c01d9399) named `9de118…` as the encoding EKey the assembler's column
bug (`BC = build["encoding"]…`) wrote into the `.build.info` Build Key
slot; t_fe88c335's fix gives `cdn_assembler.py` `build_key_of()` (Build
Key = MD5 of `build-config.txt`, cross-checked against the versions row,
named refusals + self-test plant 21), corrects the committed
wrong-provenance prose, and repaired the host stores in place
(forge/census/watcher gates green, quoted in the PR).

**Earlier — 17:25 EST:** client-source rulings + CAS-wall close-out
LANDED (docs PR): client data is **Blizzard source only** — the CDN assembly
AND the Battle.net installed client both qualify, mechanism by least
resistance (`docs/decisions/2026-12-15-blizzard-source-ruling.md`, amending
the 2026-12-14 CDN-only mechanism constraint; content/provenance ruling
stands); the "331 GB client size" figure is struck as made-up — the recorded
number is 99 GB (owner's installed client); the large Wow.exe variant + BLTE
blob are dropped from disk (pins prove provenance;
`cdn_assembler.py wow-exe` refetches bytes on demand).
Earlier — the #591 repair MERGED on main: #593 (squash
1b820a6a56, 15:00 EST), review round 1 APPROVED (t_71e4dd28 run 321) before
merge, tender re-verified at the exact head fc7796dadb (all six gates green on
a detached checkout, hands-on copy-contract probe — the source keeps its
`.wdb` files after `--stamp`, `--verify` byte-identical, duplicate refused
`capture-exists`; CI contract+importer success) and squash-pinned there. WDB
miner parser scope MERGED earlier (#591, squash
85fe129a54, 14:45 EST): tender-verified at the exact head 7a3b2995bd before
merge (plant gate 15/15 die-by-name on self-test AND plain run, no_model_gate
green at 95 files, CI contract+importer success on update-merge head
6a3df0981b22) and squash-pinned there.
Search-parser fix MERGED earlier (#587, squash
1714aa0b03); tender verified
main's advance to 5f475018ff. Wave 3's opener is **MERGED**: #584 (squash 73db8e0af0)
landed the 71427 oracle-derived world DB (t_dd6d2d18, verifier-verified
t_c3d5fdf4 PASS); #582 (squash be2159059a) merged the unpack round-2
documented negative with the discovery seat's five audit-prose corrections (t_8d1e1b41,
t_5856c5ba); #583 (squash 4bc13f6f0a) merged the client-build ledger.
The live-deploy implementation precondition is met — t_7f06ed32 executes
after the in-flight chain (see its lane). Avatars **MERGED**: PR #585 squash
5f475018ff landed 13:12 EST (merge card t_ff1d80ff) — verifier-verified
765381f215 + the two t_f5381cb3 fix commits (00c07ec80d reader override +
re-baked goldens, 06e04636c no-model allowlist), the discovery seat's bless t_1140de6b
GREEN. The branch was BEHIND and the ruleset enforces strict up-to-date,
so it was updated (fc4ab41a, both checks green on the new head) per the
merge recipe, then squashed. Busts ship live with the t_7f06ed32
rebuild + swap. The search-parser zero-state chain is CLOSED: t_6b713127
fixed (t_47c353c8, id chips survive the fallback); the verifier's re-verify
t_f1378616 FAILed the PR only on merge-conflict + missing exact-head CI —
the tender updated the branch onto main (merge 150da14b5b, both local
gates green on the merged tree), CI contract+importer went SUCCESS on
that exact head, and PR #587 squash-merged as 1714aa0b03 (14:00 EST).
The t_7f06ed32 rebuild + swap now has no unmerged prerequisite. The WDB
miner's parser scope (t_79ba32fe) MERGED (#591, squash 85fe129a54) but
broken: the merge bypassed review round 315's requested changes, so the
stamper **moved** live cache files (not copied) and `--out`'s help lied
about the layout. REPAIRED on main by t_71e4dd28 (#593, squash 1b820a6a56, 15:00 EST; review
round 1 APPROVED before the merge): `shutil.copy2`,
truthful `--out` help, and the missing stamper gate
(`testing/wdb_harvest_gate.py`, 4 cases — `stamp-moves-source` fails on
85fe129a54, passes on the fix).
The deterministic Cache/WDB parser
(`data/importer/scripts/wdb_parse.py`, quest v12 / creature v4 /
gameobject v4 ported from the pinned polestar clone), its plant gate
(`testing/wdb_parse_gate.py`, 15 cases, every planted defect dies by
name), the capture stamper
(`data/importer/scripts/wdb_harvest.py`) and the harvest procedure
(`docs/wdb-harvest.md`) are on main; the runtime-cache capture tier is
documented in `docs/data-precedence.md` and answers NOTHING until the
first real flush passes the decode-validation gate against the
oracle-derived world DB — the client never reached login (t_8fca9135
CAS wall), so no capture exists. Standing,
still true: acceptance residual t_e78915d4 CLOSED (~09:50 EST, owner
say-it-out-loud PASS on the item-25 tier-1 receipt; t_8710b7b5 closed
superseded); addon-repo pin MERGED (#579); the 1.12.1 durability extract
is retired as a value source
(`2026-12-15-retire-1121-durability-extract-ruling.md`), its replacement
coming from the oracle-derived world DB.

**Authority order (avoid double-entry):** the board is authoritative for
card status — this file's lane table is *narrative*, corrected when the
tender verifies. CAPABILITIES.md owns which capabilities exist (main:
**6 of 10 shipped** with this PR's ask & chat flip — item, spell & recipe,
quest, search, ask & chat, character state view); the roadmap owns
order; this file owns *right now*. A fact recorded here must not also be
edited in a second place; the second place cites this one.

## Current wave

**Wave 3 — world DB + deployment (opened 2026-12-15 per
`2026-12-15-retire-cmangos-world-db-ruling.md`; opener #584 MERGED). Wave
2 — the trust surface — CLOSED, exit met (see As-of).** Wave 0 and Wave 1 closed 2026-12-14:
Wave 0's exits (#550 oracle spike 6566636015, addon v1 #542, /ask/ #546+
#549) and Wave 1's (assembler promotion #559 squash b8ab3eea10, client-
tables re-pin #560 squash 0e3c94bc04). Wave 1 = the corpus is our own
extraction at 1.60.1.71427; `docs/source-register.md` MERGED (#555,
squash 45413bd35d, 20:05 EST) with the precedence-gate register check.
Wave 2 = trust surface batch; implementation fully merged: #561 (squash
8e27351358, 21:40 EST) + residual #564 (squash e072ace7e0: /search/ script
order, Prove-It ladder focus, ask filter support in `site/ask/engine.py`,
design_gate/two-render/ci wiring) + t_d7b36279. Its exit is the acceptance
residual t_e78915d4 — the only unmet item is the owner's say-it-out-loud
record on one receipt (item 100 Max durability 25); every technical item
(design_gate ship bar, axe/table-wrap fixes, ask_eval filter probes,
committed two-render check) is in main. #562 (b4c4487d) landed the
item-gate fixture baseline + contract allowlist fix; page/item gates
63/22 plants green. #570 (4645a91ea3) merged the reproducible wow-exe
fetch + pins (self-test 15/15 incl. plants 13–15); #571 (36846fc9fa)
recorded the unpack blocker. #568/#569 merged (7007c80b5d / 16808298a6):
the max-durability fit and the 263-key committed base, verifier-verified
(t_848822b5). t_b2c44c01 is running (discovery) on the ruling's replacement of
the stale 1.12.1 tier-2 extract. Live deploy of #561/#564 is gated on the
71427 read model — see t_7f06ed32.

## Live lanes

| lane | card(s) | state |
|---|---|---|
| Client oracle | t_d2c8a3db | **DONE** — PR #550 merged (squash 6566636015); ruling recorded at `docs/decisions/2026-12-14-client-oracle-cdn-extraction-ruling.md`. Follow-ups MERGED: re-pin t_5a93f6c6 (#560, squash 0e3c94bc04, 21:14 EST) + assembler promotion t_ba433b23 (#559, squash b8ab3eea10, 20:51 EST). Reproducible wow-exe fetch + pins MERGED — t_a67e4186 (#570, squash 4645a91ea3, self-test 15/15 incl. plants 13–15). Unpack-blocker record MERGED — t_19b800d7 (#571, squash 36846fc9fa). |
| Oracle children (promoted) | t_d051900b icons MERGED — PR #552; t_285e5ffe census 0–1 MERGED — PR #553; t_8167cd8b armory MERGED — PR #554; t_57153d52 source register MERGED — PR #555; t_11d9a75a Moonbrook MERGED — #561/#562; t_8710b7b5 trust surface IMPLEMENTATION MERGED — #561; acceptance residual split: t_e78915d4 blocked (owner say-it-out-loud + QA proof), t_d7b36279 MERGED — #564 (squash e072ace7e0: design_gate, two_render, ask filter support, /search/ order, Prove-It focus); t_f48de72b avatars MERGED — PR #585 (squash 5f475018ff, 13:12 EST) | auto-promoted when t_d2c8a3db completed |
| Addon v1 | t_1c717f17 / PR #542 | **MERGED** (squash 535b0a4a, 17:18 EST) after rework t_c17e99b5 — discovery re-verify t_f013ff35 GREEN (57/57 captures, 63 gate plants die, schema-99 refuses by name) + QA browser proof t_9fde4015 GREEN. Deployed to :8765 17:28 EST (model of record `518744a2…`, double render byte-identical, all gates green, `/character/` 200 with `data-origin="visitor"` stamps). A redundant second re-verify (t_8b14b6ce, spawned by a parallel run) was still in flight at merge; its verdict is moot but its evidence lands on the card. |
| Ask engine | t_4a8213a7 (card 4) **MERGED** — PR #549 (squash b234b763a4, 18:25 EST): question gate + no-model gate + CI wiring + CAPABILITIES flip (6/10 shipped); discovery verify t_4ff57f03 GREEN. Ask cards 1–4 all merged (#538/#540/#546/#549); t_2f163c7d (card 3) **MERGED** (#546, squash 802ee2afbe, 18:03 EST) — discovery verify t_d6970ebd GREEN (10/10); branch was BEHIND main so main was merged via throwaway worktree and the merged tree re-verified locally (all gates + cargo + smoke) before push; deployed to :8765 18:04 EST (double render byte-identical, model of record `518744a2…`, serve unit restarted for the new route) | cards 1–3 merged (#538, #540, #546) |
| Market | PR #545 merged | first snapshot pinned (104,290 entries); next cards wait for Wave 2 freshness display |
| Live deploy | t_7f06ed32 | **UNBLOCKED — all prerequisites merged** — #584 (73db8e0af0)
landed the 71427 oracle-derived world DB (verifier t_c3d5fdf4); ordering: search fix MERGED (#587, squash 1714aa0b03, verifier
t_f1378616 verdict remediated by the update-branch recipe) →
rebuild + swap from the 71427 read model (SkillLine re-point per the
deploy-recipe note). Was: 71346 read model (meta built_at
2026-12-14T15:30:03Z, source sha 152a0987…), no 71427 world DB; live :8765 serves the 71346 read model with 71427 client icons and zero #561 markers (/prove-it/ 404). Do not rebuild from 71346 (drops the 71427 client chips). Owner ruling `2026-12-15-retire-cmangos-world-db-ruling.md`: CMaNGOS data retired — no re-stage exists or will be requested; the world DB is ours, derived from the client-data oracle (build bumps are routine: note the version, update the DB). Unblock path: carded as **t_dd6d2d18** (the then-discovery seat, cut 2026-12-15 ~10:30 EST) — build the 71427 oracle-derived world DB, rebuild the read model; the deploy itself stays this card's work. |
| Avatars | t_f48de72b → PR #585 | **MERGED** — squash 5f475018ff,
13:12 EST (t_ff1d80ff). the verifier's six-gate GREEN at 765381f215 (t_3aab477b);
fix commits t_f5381cb3 (reader override + re-baked goldens + no-model
allowlist); the discovery seat's bless t_1140de6b GREEN. Branch updated to fc4ab41a
(CI green on the new head) before the squash — BEHIND is semantic
under the strict-up-to-date ruleset. Goes live at the t_7f06ed32
rebuild + swap. |
| Addon repo | t_94a1e758 | **PIN MERGED** — remote `ianweedlun/notthott-addon` live: `main` = fdd213907, tag `v0.25.0` (4e1ac0af → fdd2139), ls-remote hash-verified 2026-12-15 ~10:30 EST from the owner's folder `~/projects/notthott-addon` (the earlier "pushed" claim was false — repo was empty until the tender re-pushed; see the card comment). Pin PR #579 squash-merged → **main 09960b9f06**, CI green on the squash. Sole open item: apply `addon/AGENTS.md.amendment` → `addon/AGENTS.md` (protected write, owner-present session). t_a8b5a937 dispatchable. |
| Max durability | t_b4fbeeb2 / t_2379a6a7 | **MERGED** — #568 (7007c80b5d) fit/validate + #569 (16808298a6) 263-key committed base, verifier verified t_848822b5. t_2379a6a7 resolved by owner call (a) 2026-12-15 (server-received accepted; binary tiebreaker closed by the ratified ruling + the unpack lane). Card archived — the platform refuses `complete` on triage, so it was archived (restorable) after owner call (a) resolved it. |
| Tier-2 extract replacement | t_b2c44c01 | **DONE — finding** (discovery, 02:52 EST): no current public tier-2 `item_template.MaxDurability` extract exists. ForeverCore datapackage (producerCommit 4e1cd841c94d41348635d7c67a7280c8ad9960c5) lists no item_template resource; the only full DB with it is cmangos 1.12.1 z2815 (commit 28ef6259c782928b08a8dc9cacf6bc02e64f2b29, 2024-01-17, GPL-3.0, 17,718 rows). No rebrand, no tier move, no repo change (scratch workspace; verified by the tender). Blocked on the owner staging the server item_template — or a current full DB including it — for the ruling's replacement to land. Receipt note MERGED — t_eb1c8247 (#575, squash 8be4d63b53, 04:36 EST); verifier verify t_044e6cef PASS (29/29 item plants, 63/63 page plants, real model 8159/8159 answered cells noted, old model refused by name; superseded/unlisted/missing registry refused by name). Owner ruling `2026-12-15-retire-cmangos-world-db-ruling.md` retires CMaNGOS as a source — the replacement comes from our own world DB derived from the client-data oracle (computed/derived-tier receipts); t_b2c44c01's gate is implementation, no longer owner staging. |

## Next cardable (in wave order — cut only when the wave opens)

0. **Shippable now:** — none. #575 MERGED (t_eb1c8247 closed). Wave 2's
   exit condition is MET: the acceptance residual t_e78915d4 closed
   2026-12-15 (owner say-it-out-loud PASS on the item-25 tier-1 receipt,
   retargeted by ruling; t_8710b7b5 closed as superseded with it).
1. **Wave 2 acceptance:** t_e78915d4 — **CLOSED** (see As-of).
2. **Wave 3 (opens when wave 2 exits):** market pages (freshness first);
   character & professions view (addon + armory); NPC & vendor pages —
   **world DB: our own 71427 DB derived from the client-data oracle**
   (owner ruling `2026-12-15-retire-cmangos-world-db-ruling.md`; no owner
   action). Quest pages shipped (#540, verified t_406baba0).
3. **Wave 4:** DE yield dataset from addon loot logs BEFORE any AH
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
- #506 merge gate closed: 789b0845db is an ancestor of main, contract+
  importer green on it, and the serve battery passes (root 200, `/item/`
  404, `/item/25/` 200, search 63,210 entries / 0 null urls).
- #575 merge gate closed: squash 8be4d63b53 on main (2026-12-15 04:36
  EST), CI contract+importer green on head 2bda9a7e7c, verifier verify
  t_044e6cef PASS. The shared main tree's uncommitted partial
  (testing/item_page_gate.py:1013 SyntaxError, no
  durability-source-registry.json) is NOT in the PR and is not merged —
  clear before any in-tree gate; it is not the merged content.
- Deploy recipe note: the SkillLine path above is the pinned 71346 one;
  after the 71427 read model lands, re-point to
  `.../1.60.1.71427/SkillLine.csv` (supplied by the client-data oracle
  store — no re-stage; `2026-12-15-retire-cmangos-world-db-ruling.md`).
- Client-build ledger (t_8db675c5): every live `--watch` appends the
  observation (no-bump included) to
  `testing/fixtures/client-build/versions-wowf-ledger.jsonl`;
  offline `--check` validates it and flags `pin-stale` (exit 10) when
  the newest observed build is ahead of the recording — a WoW-side bump
  is red by name in CI without network, and the re-pin card reads the
  chronology for the spot-regression range.
- Notthott CDN facts (live-probed 2026-12-14): versions endpoint
  `us.version.battle.net/v2/products/wowf/versions` (unauthenticated);
  BuildConfig for 71427 carries `patch` + `patch-index`, **no `hotfix`
  key** — DB2 hotfix records are server-side at login, not on the CDN; the
  watcher should treat a `hotfix` key appearing as a first-class event.
- Owner rulings standing: client data is **Blizzard source only** (CDN or
  installed client both qualify — 2026-12-15 amendment,
  `docs/decisions/2026-12-15-blizzard-source-ruling.md`; the 331 GB size
  figure is struck as made-up, the installed client is 99 GB);
  Wowhead citations dropped entirely; notthott.bot domain — owner handles.
  Client data is the oracle when it is the same build and stale data is being
  replaced — do not insist on a server/same-build attestation the brief does not
  require; receipts name the actual oracle
  (`docs/decisions/2026-12-15-client-data-oracle-and-receipts-ruling.md`).
- Implementation routes to the implementer seat; refuted completions are recorded as experiment data.
- external-resources gate: `data:` favicons are inline, not off-page — allow
  non-network `data:` URIs; B15's invariant is "nothing reaches off-page," and
  the gate over-enforced by flagging `data:` (see
  `docs/decisions/2026-12-15-client-data-oracle-and-receipts-ruling.md`).
- PR #564 (residual/trust-surface) at d726d2813a: spell page inline favicon
  (889cdaa027), fixture baseline regenerated for 5c19ed8357 (a3ac0bb9e4),
  item gate allows inline data: favicons (c6e559bdc9), no-model allowlist
  for the design gate's test-only playwright (d726d2813a). Item gate plain
  and self-test green (22 plants). Verify card t_8ad45bd9 running for the verifier;
  CI contract pending / importer green at last check.
  the discovery seat = discovery + verification; the verifier seat = verification; the QA seat = visitor
  proofs. Verification is never the implementer.
- Bootable store, offline wall measured (t_8fca9135, 2026-12-15 ~14:30 EST):
  the ERROR #134 retail-schema crash is the client resolving its product
  ONLINE as retail; with every :443 connect blackholed (LD_PRELOAD connect()
  hook, sources in the t_8fca9135 workspace `evidence/`), Wow.exe 71427 boots
  OFFLINE against the CDN-assembled wowf store — UI renders, language dialog
  up — but CAS init then refuses: "The CAS system was unable to initialize:
  Unable to retrieve CAS from build info file. No active install info found",
  alongside the failed versions fetch (`us.version.battle.net/v2/products/
  versions`, HTTP 406 on the non-hooked retry); OK = clean exit, no dump.
  Both .build.info shapes (minimal 6-col Battle.net-style and full 14-col
  with Install Key/IM Size/CDN Path/Hosts/Servers/Tags) hit the same wall,
  so the missing piece is service-side install info, not the build-info file.
  Named successor lever (owner-approved in chat): Battle.net lab install as
  the known-good reference/diff source — lab scaffolding only; the CDN-only
  mechanism constraint is since lifted by the 2026-12-15 Blizzard-source
  amendment (`docs/decisions/2026-12-15-blizzard-source-ruling.md`).
  16 client minidumps + .txt companions (sha256 manifest)
  handed to the unpack lane (t_8d1e1b41) in the t_8fca9135 workspace
  `dumps/`; hook sources, boot scripts, and dialog screenshots pinned in
  `evidence/`. Game data from Blizzard sources per the ruling; attribution
  © Blizzard + Forever modifications.
- Client-material layout settled (owner, 2026-12-15): oracle store stays
  at `/home/ian/notthott/wow-client` (committed manifest path); study
  PEs/loader/core moved to `~/notthott-lab/wowf/1.60.1.71427/{exe,dumps}`
  with `pins.json` (hash-verified on placement); `~/notthott-lab/wowf/
  LAYOUT.md` is the map. Scratch is never a home — it prunes after 24 h.
  Owner install is the update mechanism; Blizzard-source ruling:
  `docs/decisions/2026-12-15-blizzard-source-ruling.md`.
- CAS-wall lane CLOSED as a documented negative (t_ef694a83 close-out,
  2026-12-15 ~17:15 ET, owner directive — a bootable lab store is no longer
  needed; findings are real deliverables): `product.db`/`.product.db` are
  plaintext protobuf with a byte-identical round-trip codec
  (`synth_product_db.py` + `synth_codec.py`, `~/notthott-lab/`); boot26/27
  REFUTED local-artifact synthesis — the client never opens local Battle.net
  artifacts, "active install info" validates against the live
  `us.version.battle.net/v2/products/wowf/versions` row, where build 71427
  IS the current row; the client is https-only for versions (the :80 stub
  route is dead); boot28's retail contamination is quarantined
  (`wowf-syn/Data-retail-contam-boot28`). If the lane ever revives, Install
  Key provenance (`8ba5205b…`, synthesized) is the top suspect; the Boot Key
  discrepancy (`9de118…` assembled store vs `8ef148…` CDN + owner install)
  is RESOLVED — the assembler column bug, fixed by #596 (fold at the top of
  this file). Full evidence pinned in the
  t_ef694a83 workspace `evidence/` and `~/notthott-lab/` — referenced, not
  duplicated.
