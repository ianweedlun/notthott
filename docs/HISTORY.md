# HISTORY — the landed log (append-only)

> Everything merged, closed, or superseded, moved out of `STATE.md` on
> 2026-12-15 (STATE is live state only). New entries append at the bottom,
> oldest → newest within a lane/section. Seat names are role-neutral per the
> 2026-12-15 scrub. The full text of every ruling lives in
> `docs/decisions/`; this log cites, it never restates.

## 2026-12-14 — Wave 0 exits

- Oracle spike **#550** (squash `6566636015`); addon v1 **#542**; /ask/
  **#546** + **#549**.

## 2026-12-14 — Wave 1 exits: the corpus is our own extraction at 1.60.1.71427

- Assembler promotion **#559** (squash `b8ab3eea10`, 20:51 EST, card
  t_ba433b23); client-tables re-pin **#560** (squash `0e3c94bc04`, 21:14 EST,
  card t_5a93f6c6).
- Source register **#555** (squash `45413bd35d`, 20:05 EST) with the
  precedence-gate register check.

## 2026-12-14 → 15 — Wave 2: trust surface (CLOSED; exit met 2026-12-15)

- Implementation fully merged: **#561** (squash `8e27351358`, 21:40 EST) +
  residual **#564** (squash `e072ace7e0`: /search/ script order, Prove-It
  ladder focus, ask filter support in `site/ask/engine.py`, design_gate /
  two-render / CI wiring) + t_d7b36279.
- **#562** (`b4c4487d`) landed the item-gate fixture baseline + contract
  allowlist fix (page/item gates 63/22 plants green).
- **#570** (`4645a91ea3`) merged the reproducible wow-exe fetch + pins
  (self-test 15/15 incl. plants 13–15); **#571** (`36846fc9fa`) recorded the
  unpack blocker.
- Max durability: **#568** (`7007c80b5d`) fit/validate + **#569**
  (`16808298a6`) 263-key committed base, verifier-verified (t_848822b5).
  t_2379a6a7 resolved by owner call (a) 2026-12-15 (server-received
  accepted; binary tiebreaker closed by the ratified ruling + the unpack
  lane); card archived (the platform refuses `complete` on triage).
- Exit: acceptance residual t_e78915d4 CLOSED 2026-12-15 ~09:50 EST (owner
  say-it-out-loud PASS on the item-25 tier-1 receipt; t_8710b7b5 closed as
  superseded with it).
- Addon repo pin **#579** → main `09960b9f06` (remote `ianweedlun/notthott-addon`
  live: `main` = `fdd213907`, tag `v0.25.0` (`4e1ac0af` → `fdd2139`), ls-remote hash-verified
  2026-12-15 ~10:30 EST; the earlier "pushed" claim was false — the repo was
  empty until the tender re-pushed; see the card comment).

## Landed lanes (full rows from the pre-split STATE.md)

- **Client oracle** t_d2c8a3db: DONE — #550 (squash `6566636015`); ruling at
  `decisions/2026-12-14-client-oracle-cdn-extraction-ruling.md`. Follow-ups
  merged: re-pin t_5a93f6c6 (#560), assembler promotion t_ba433b23 (#559),
  reproducible wow-exe fetch + pins t_a67e4186 (#570), unpack-blocker record
  t_19b800d7 (#571).
- **Oracle children (auto-promoted when t_d2c8a3db completed):** icons
  t_d051900b #552; census 0–1 t_285e5ffe #553; armory t_8167cd8b #554;
  source register t_57153d52 #555; Moonbrook t_11d9a75a #561/#562;
  trust-surface implementation t_8710b7b5 #561; residual t_d7b36279 #564;
  avatars t_f48de72b #585.
- **Addon v1** t_1c717f17 / #542: MERGED (squash `535b0a4a`) after rework
  t_c17e99b5 — discovery re-verify t_f013ff35 GREEN (57/57 captures, 63 gate
  plants die, schema-99 refuses by name) + QA browser proof t_9fde4015 GREEN.
  Deployed :8765 17:28 EST (model of record `518744a2…`, double render
  byte-identical, all gates green, `/character/` 200 with
  `data-origin="visitor"` stamps). A redundant second re-verify (t_8b14b6ce,
  spawned by a parallel run) was still in flight at merge; its verdict is
  moot but its evidence lands on the card.
- **Ask engine** t_4a8213a7 (card 4) #549 (squash `b234b763a4`): question
  gate + no-model gate + CI wiring + CAPABILITIES flip (6/10 shipped);
  discovery verify t_4ff57f03 GREEN. Cards 1–3 merged (#538/#540/#546); card
  3 t_2f163c7d #546 (squash `802ee2afbe`) — discovery verify t_d6970ebd
  GREEN (10/10); branch was BEHIND main, so main was merged via throwaway
  worktree and the merged tree re-verified locally (all gates + cargo +
  smoke) before push; deployed :8765 18:04 EST (double render
  byte-identical, serve unit restarted for the new route).
- **Market** #545: first snapshot pinned (104,290 entries); later cards wait
  on Wave 3 freshness display.
- **Avatars** t_f48de72b → #585: MERGED (squash `5f475018ff`, 13:12 EST,
  merge card t_ff1d80ff) — verifier six-gate GREEN at `765381f215`
  (t_3aab477b); fix commits t_f5381cb3 (`00c07ec80d` reader override +
  re-baked goldens, `06e04636c` no-model allowlist); discovery bless
  t_1140de6b GREEN. Branch updated to `fc4ab41a` (CI green on the new head)
  before the squash — BEHIND is semantic under the strict-up-to-date
  ruleset.
- **Max durability** t_b4fbeeb2: MERGED via #568 + #569 (above).

## 2026-12-15 — the WDB / world-DB / search chain

- WDB miner parser scope t_79ba32fe MERGED **#591** (squash `85fe129a54`,
  14:45 EST), tender-verified at the exact head `7a3b2995bd` (plant gate
  15/15 die-by-name on self-test AND plain run, no_model_gate green at 95
  files, CI contract+importer success on update-merge head `6a3df0981b22`)
  — but merged broken: the merge bypassed review round 315's requested
  changes, so the stamper **moved** live cache files (not copied) and
  `--out`'s help lied about the layout.
- REPAIR **#593** (squash `1b820a6a56`, 15:00 EST; review round 1 APPROVED —
  t_71e4dd28 run 321 — before the merge): `shutil.copy2`, truthful `--out`
  help, and the missing stamper gate (`testing/wdb_harvest_gate.py`, 4
  cases — `stamp-moves-source` fails on `85fe129a54`, passes on the fix).
  Tender re-verified at the exact head `fc7796dadb`: all six gates green on
  a detached checkout, hands-on copy-contract probe (the source keeps its
  `.wdb` files after `--stamp`, `--verify` byte-identical, duplicate refused
  `capture-exists`), CI contract+importer success.
- Deterministic Cache/WDB parser on main: `data/importer/scripts/wdb_parse.py`
  (quest v12 / creature v4 / gameobject v4, ported from the pinned polestar
  clone), its plant gate `testing/wdb_parse_gate.py` (15 cases, every
  planted defect dies by name), the capture stamper
  `data/importer/scripts/wdb_harvest.py` and the procedure
  `docs/wdb-harvest.md`. The runtime-cache capture tier (documented in
  `docs/data-precedence.md`) answers NOTHING until the first real flush
  passes the decode-validation gate against the oracle-derived world DB —
  the client never reached login (t_8fca9135 CAS wall), so no capture
  exists.
- Tier-2 finding (t_b2c44c01, 02:52 EST): no current public tier-2
  `item_template.MaxDurability` extract exists. ForeverCore datapackage
  (producerCommit `4e1cd841c94d41348635d7c67a7280c8ad9960c5`) lists no
  item_template resource; the only full DB with it is cmangos 1.12.1 z2815
  (commit `28ef6259c782928b08a8dc9cacf6bc02e64f2b29`, 2024-01-17, GPL-3.0,
  17,718 rows). No rebrand, no tier move, no repo change (scratch workspace;
  verified by the tender). Superseded framing: the retire-CMaNGOS ruling
  makes the replacement our own oracle-derived world DB (computed/derived
  tier receipts); t_b2c44c01's gate is implementation, no longer owner
  staging.
- Receipt note **#575** (squash `8be4d63b53`, 04:36 EST, card t_eb1c8247)
  MERGED — verifier verify t_044e6cef PASS (29/29 item plants, 63/63 page
  plants, real model 8159/8159 answered cells noted, old model refused by
  name; superseded/unlisted/missing registry refused by name); CI
  contract+importer green on head `2bda9a7e7c`. Merge gate closed. (The
  shared main tree's uncommitted partial —
  `testing/item_page_gate.py:1013` SyntaxError, no
  `durability-source-registry.json` — was NOT in the PR and is not merged.)
- #506 merge gate closed: `789b0845db` is an ancestor of main,
  contract+importer green on it, and the serve battery passes (root 200,
  `/item/` 404, `/item/25/` 200, search 63,210 entries / 0 null urls).
- Search-parser chain CLOSED: t_6b713127 fixed (t_47c353c8 — id chips
  survive the fallback); the verifier's re-verify t_f1378616 FAILed the PR
  only on merge-conflict + missing exact-head CI; the tender updated the
  branch onto main (merge `150da14b5b`, both local gates green on the merged
  tree), CI contract+importer went SUCCESS on that exact head, and **#587**
  squash-merged as `1714aa0b03` (14:00 EST). t_7f06ed32 was left with no
  unmerged prerequisite.
- Wave 3 opener **#584** (squash `73db8e0af0`) landed the 71427
  oracle-derived world DB (t_dd6d2d18, verifier-verified t_c3d5fdf4 PASS);
  **#582** (squash `be2159059a`) merged the unpack round-2 documented
  negative with the discovery seat's five audit-prose corrections
  (t_8d1e1b41, t_5856c5ba); **#583** (squash `4bc13f6f0a`) merged the
  client-build ledger.
- The 71427 world DB supersedes the prior 71346 read model (meta `built_at`
  2026-12-14T15:30:03Z, source sha `152a0987…`) that served :8765 with the
  71427 client icons and zero #561 markers; do not rebuild from 71346 (drops
  the 71427 client chips).
- Boot-Key discrepancy RESOLVED — **#596** (squash `f62f142f59`, 17:39
  EST): the discovery seat's reconciliation (t_c01d9399) named `9de118…` as
  the encoding EKey the assembler's column bug (`BC = build["encoding"]…`)
  wrote into the `.build.info` Build Key slot; t_fe88c335's fix gives
  `cdn_assembler.py` `build_key_of()` (Build Key = MD5 of
  `build-config.txt`, cross-checked against the versions row, named
  refusals + self-test plant 21), corrects the committed wrong-provenance
  prose, and repaired the host stores in place (forge/census/watcher gates
  green, quoted in the PR).

## 2026-12-15 — client-source rulings + CAS-wall close-out

- Client-source rulings LANDED (docs PR): client data is **Blizzard source
  only** — the CDN assembly AND the Battle.net installed client both
  qualify, mechanism by least resistance
  (`decisions/2026-12-15-blizzard-source-ruling.md`, amending the
  2026-12-14 CDN-only mechanism constraint; content/provenance ruling
  stands); the "331 GB client size" figure is struck as made-up — the
  recorded number is 99 GB (owner's installed client); the large Wow.exe
  variant + BLTE blob are dropped from disk (pins prove provenance;
  `cdn_assembler.py wow-exe` refetches bytes on demand).
- Bootable store, offline wall measured (t_8fca9135, ~14:30 EST): the ERROR
  #134 retail-schema crash is the client resolving its product ONLINE as
  retail; with every :443 connect blackholed (LD_PRELOAD connect() hook,
  sources in the t_8fca9135 workspace `evidence/`), Wow.exe 71427 boots
  OFFLINE against the CDN-assembled wowf store — UI renders, language
  dialog up — but CAS init then refuses: "The CAS system was unable to
  initialize: Unable to retrieve CAS from build info file. No active
  install info found", alongside the failed versions fetch (HTTP 406 on the
  non-hooked retry); OK = clean exit, no dump. Both `.build.info` shapes
  (minimal 6-col Battle.net-style and full 14-col) hit the same wall, so
  the missing piece is service-side install info, not the build-info file.
  16 client minidumps + .txt companions (sha256 manifest) handed to the
  unpack lane (t_8d1e1b41) in the t_8fca9135 workspace `dumps/`; hook
  sources, boot scripts, and dialog screenshots pinned in `evidence/`. Game
  data from Blizzard sources per the ruling; attribution © Blizzard +
  Forever modifications.
- CAS-wall lane CLOSED as a documented negative (t_ef694a83 close-out, ~17:15
  ET, owner directive — a bootable lab store is no longer needed; findings
  are real deliverables): `product.db`/`.product.db` are plaintext protobuf
  with a byte-identical round-trip codec (`synth_product_db.py` +
  `synth_codec.py`, `~/notthott-lab/`); boot26/27 REFUTED local-artifact
  synthesis — the client never opens local Battle.net artifacts, "active
  install info" validates against the live
  `us.version.battle.net/v2/products/wowf/versions` row, where build 71427
  IS the current row; the client is https-only for versions (the :80 stub
  route is dead); boot28's retail contamination is quarantined
  (`wowf-syn/Data-retail-contam-boot28`). If the lane ever revives, Install
  Key provenance (`8ba5205b…`, synthesized) is the top suspect. Full
  evidence pinned in the t_ef694a83 workspace `evidence/` and
  `~/notthott-lab/` — referenced, not duplicated.
- PR #564 (residual/trust-surface) detail, at `d726d2813a`: spell page
  inline favicon (`889cdaa027`), fixture baseline regenerated for
  `5c19ed8357` (`a3ac0bb9e4`), item gate allows inline `data:` favicons
  (`c6e559bdc9`), no-model allowlist for the design gate's test-only
  playwright (`d726d2813a`). Item gate plain and self-test green (22
  plants). Verify card t_8ad45bd9 ran for the verifier.

## 2026-12-15 — determinism recut: design system externalized (site-css-externalize)

- **#601** (squash `fc6260f2b8`, t_1c9fba8c, recut head): the design system
  is externalized — one `/css/site.css` written by the render, one
  content-hashed `<link>` per page (`?v=` = the asset's sha256 prefix,
  repeated on the count line as `css_sha256=`), zero inline `<style>` blocks
  on any page kind, and the size/duplication gate (`testing/size_gate.py`,
  CI) holds per-kind page-size budgets and the >4 KB cross-page rule and
  asserts the strict server answers `text/css`. Measured (fixture A/B,
  main's renderer vs this branch): item pages 17,146 → 5,393 bytes avg,
  fixture tree −60%. Honest correction to the ruling's ~400 MB figure: only
  shell pages (item, prove-it, search, landing, character) carried the
  inline block — spell (32,184 pages) and quest pages had bare heads — so
  the projected real-corpus delta is ≈ −230 MB (~28% of ~810 MB), not half.
  Sequence after: perf t_c21e5c7b → deploy v1 → the page cards.
