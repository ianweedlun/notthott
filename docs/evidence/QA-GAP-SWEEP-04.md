# QA GAP SWEEP 04 — matrix diff vs sweep 03 + dungeons parity pass + YELLOW-1 recheck (t_eb423d8e)

Date: 2026-12-23. Standing gap sweep round 04 (PLAN.md §18). Sweeps 01–03 untouched; this is a new dated report. Runs alongside QA round 34 (t_2347bc2c), which attacked the stranded-batch surfaces directly.

## 1. Deploy-SHA gate

```
$ /home/ian/notthott-serve/check-sha.sh 5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217
deployed_sha   5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217
target_sha     5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217
manifest_code  5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Deployed build: code 5c17b8d (head of origin/main; PRs #146/#147/#148/#149 fix batch on top of the sweep-03 build e1774ff3), build **1.60.1.71619**, key **2544a6cbf19971cf97258bcc87b3285c**, hotfix applied (DBCache sha256 `0f6e676b…` per record API), **exported 2026-12-23T16:05:06Z**, forever-db v0.2.0. Build pin re-verified in record API responses during this sweep (`"build": {"version": "1.60.1.71619", "build_key": "2544a6cb…"}` on `/api/v1/dungeons/531` and `/api/v1/items/6292`).

## 2. Probe + matrix diff vs sweep 03

`toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3` run FIRST, before any hand check. Raw JSON retained: task workspace `probe_raw.json`. Exit 1 (expected while any cell is MISSING).

Matrix (10 kinds × 10 surfaces = 100 cells): **66 OK, 32 N-A, 2 MISSING** — identical counts to sweep 03.

Diff vs sweep 03 baseline (66 OK / 32 N-A / 2 MISSING) — cell-by-cell:

| Cell | Sweep 03 | Sweep 04 | Note |
|---|---|---|---|
| item.media_model | MISSING | MISSING | unchanged — PARTIAL depth gap carried under docs/evidence/MODEL-VIEWER-BRIEF.md (`t_413a6b35`), not re-filed |
| npc.media_model | MISSING | MISSING | unchanged — same as above |

**Zero cell flips in either direction.** Additionally, a full cell-level diff against QA round 34's probe raw JSON (same deployed sha 5c17b8d, run ~1h earlier) shows **zero status changes across all 100 cells**, and the OK-cell evidence strings match sweep 03's reported values (e.g. `dungeon.browse` "48 record links on /dungeons", `item_set.browse` "545 record links on /item-sets").

**Flip accounting: 0 OK→MISSING (0 regressions), 0 MISSING→OK — there are no MISSING→OK flips to verify against fix cards, and none is claimed.** The fix batch PRs #146–#149 touched existing surfaces (coverage dashboard, density distills, ask rare intent, 390 wrap fix), and none of them adds a kind×surface cell — consistent with the observed zero flips.

**Meta-surface note (card item 2):** the new `/coverage` dashboard (PR #149) is a **meta-surface** — a report about the matrix itself — and is deliberately **not** a kind×surface cell; forcing it into the 10×10 matrix would be a category error. Its live page↔API parity (100/100 cells, 2 stated `media_model` definition diffs) was verified by QA round 34 on this same sha and is not re-verified here.

### Hand spot-checks of probe OK cells (7 cells, live build)

| Cell | Hand evidence |
|---|---|
| item.record_api | `/api/v1/items/6292` 200 JSON, name "10 Pound Mud Snapper", build 1.60.1.71619 |
| item.media_icon | `/items/6292` renders `<img src="/icons/133919.png">` |
| item/spell.media_tooltip | `ttcard` markup present ×17 on `/items/6292` and ×17 on `/spells/23490` |
| npc.media_map | `/npcs/246` carries 40 svg/pin map markup hits |
| spell.search_tab | `/search?q=thunderfury` renders 46 tab/data-kind markup hits |
| object.browse | `/objects` renders exactly 50 `href="/objects/{id}"` record links |
| reputation.browse | `/reputation` renders exactly 50 `href="/factions/{id}"` record links |

All 7 match the probe's OK verdicts — no false-positive OK cells found in the sample.

## 3. Parity pass — dungeons (real browser, live build, unannounced)

Surface chosen because QA round 34 did not touch it (round 34 covered /coverage, density distills, /zones/44, /npcs/2671, omnibar rare queries; sweep 03 covered item-sets). Player question, typed into the hero omnibar as a user would: ***"what level should I be for Uldaman?"***

**Sequence (2 interactions, budget spent):**

1. Typing the question → minibar dropdown shows an **Ask affordance** ("ASK / "what level should I be for Uldaman" / answer ↵") plus "No matches in this build. View all search results →". The "No matches" line is **accurate, not a defect** — the full question string matches no record name (the API returns 0 rows for it), and question queries correctly get the ASK affordance. Clicking ASK = interaction 1 → `/ask?q=what%20level%20should%20I%20be%20for%20Uldaman`.
2. The ask answer is **"Ambiguous zone: this area — The zone name matches more than one area: Uldaman (zone 1337), Uldaman (zone 1517). Use a zone ID; no zone was picked."** with links "zone 1337 — Uldaman" and "zone 1517 — Uldaman". Honest (says exactly what blocked), but it parsed a **dungeon** question as a **zone** question. Clicking the suggested "zone 1337" link = interaction 2 → it navigates not to the zone record but to **another ask query**, `/ask?q=What%20quests%20are%20in%20zone%201337%3F`, which answers **"0 quests in Uldaman in the world layer."** — a different question, and not the player's.

**The player's question is answerable on this site and was not answered in 2 interactions:** `/dungeons/70` (Uldaman) carries **"Level range 41–51 · Group size 5 players"** (from GroupFinderActivity per FEATURES.md §4), and the bare-name omnibar search surfaces `DUNGEON Uldaman #70` in its dropdown. The ask engine has no dungeon-level intent (`toolkit/notthott/ask.py` has no dungeon intent; the level-range logic at ask.py:1968 is item-band logic), so a dungeon question routes into zone ambiguity and the disambiguation affordance burns interaction 2 on an unrelated query.

### Findings

- **GAP-SWEEP-04-YELLOW-1** (new): ask-engine dungeon-question dead end — "what level should I be for {dungeon}" parses as a zone-level question; for dungeon names that collide with zone names (Uldaman is both zone 1337/1517 and dungeon 70) the answer is an honest ambiguity message whose suggested zone links route to `/ask?q=What quests are in zone {id}?` instead of the zone or dungeon record. Repro: hero omnibar → type the question → click ASK → click "zone 1337 — Uldaman". Expected: a path to the dungeon record (which holds Level range 41–51) or at minimum a zone-record link. Actual: second ask answer ("0 quests in Uldaman") unrelated to the question. Classified **YELLOW, not GAP-RED**: the ASK affordance appears, the answer is honest and non-misleading, the data exists one browse click away (`Dungeons` nav → Uldaman), and the broad "dungeons: what's in X, what level, how many players" parity gap is **already carded** — FEATURES.md §4 "Dungeons / raids … parity needed on depth (carded `t_8ad85a71`)". Same class as QA round 34's YELLOW-3 (omnibar question-type dead end), but a distinct intent; filed for triage, not silently merged into either card.
- **Not re-filed (cite, not re-file):** dungeon level-range/group-size data depth — carded `t_8ad85a71` (FEATURES.md §4: live on 44/48 dungeon pages, honest gaps on 4); `media_model` PARTIAL — carried under `t_413a6b35`; template-grade bonus-label grumble class — carded under FEATURES.md §4 spell-tooltip resolution.

WHITE (grumble, not filed): the `/dungeons` index lists only encounter count + MapID per row while each record holds level range — one muted span per row would save players a click; cosmetic list-depth, not a defect.

## 4. Detector baseline diff + GAP-SWEEP-03-YELLOW-1 recheck (card item 4)

`impeccable detect --json` (TMPDIR under /tmp, launcher executable) at **1440×900** and **390×844** on the pages this round touched: `/models/coverage`, `/dungeons`, `/dungeons/70` — 6 page×viewport runs.

- **All 6 runs exit 0 — CLEAN.** `/models/coverage` at 390×844 returns `[]` (zero findings).
- **GAP-SWEEP-03-YELLOW-1 recheck: PASS.** The unbreakable source-pin sha256 span that overflowed by 354px and clipped mid-hash at 390 (sweep 03) no longer trips `text-overflow` on the deployed build (5c17b8d carries the wrap fix via the #146–#149 batch; fix card `t_946d8b5a`). Consistent with QA round 34's detector run (20/20 clean) — re-verified independently here.

## 5. Verdict

**PASS** — gate MATCH (deployed = target = `5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217`, build 1.60.1.71619, key 2544a6cb…, exported 2026-12-23T16:05:06Z). Probe run first: matrix **66 OK / 32 N-A / 2 MISSING**, **zero cell flips** in either direction vs sweep 03 and zero cell-level changes vs round 34's probe on the same sha — 0 regressions; no MISSING→OK flips, so no fix-card verification claims; `/coverage` noted as a meta-surface outside the kind×surface matrix. 7 hand spot-checks of OK cells all match the probe. Parity pass on dungeons: 1 new **YELLOW** (GAP-SWEEP-04-YELLOW-1, ask-engine dungeon-question dead end via zone-ambiguity misroute; dungeon level data exists on `/dungeons/70`, broad depth gap already carded `t_8ad85a71`). Detector: clean 6/6 page×viewport runs; **GAP-SWEEP-03-YELLOW-1 verified fixed** on the deployed build.

Findings this round: **0 RED, 0 GAP-RED, 1 YELLOW** (GAP-SWEEP-04-YELLOW-1). Standing gaps carried, not re-filed: `media_model` PARTIAL (`t_413a6b35`), dungeon depth (`t_8ad85a71`).

---

## Triage

_Adjudicated by the orchestrator (t_9102da28, 2026-12-23)._

**Verdict recorded: PASS — accepted.** Gate MATCH, zero cell flips vs sweep 03 and zero cell-level changes vs round-34's probe on the same sha (5c17b8d), so **no MISSING→OK flip claims existed to verify** and no fix card is named for flips. GAP-SWEEP-03-YELLOW-1 fix verified on the deployed build — fix card t_946d8b5a is confirmed landed and closed out by this round.

**GAP-SWEEP-04-YELLOW-1 (ask-engine dungeon-question dead end) — adjudicated: fix in code.** Not accepted as-is: the question is answerable from site data one intent away, and the disambiguation suggestion actively misroutes to an unrelated 0-result query. Carded as a small eval-first ask slice: **t_fbb7da02** (bender — dungeon-level intent + suggestion routing to records; t_8ad85a71 dungeons-pages card already DONE, not re-filed). It lands together with the QA-34 fix card **t_2b82be9a** (RED-1 rare-pin carpet, YELLOW-2 /coverage header wrap, YELLOW-3 omnibar rare-query dead end) via land+deploy card **t_62e35d1b**, and is re-attacked in **QA-UX-ROUND-35 (t_102211b2)**.

**Cross-round note.** QA-UX-ROUND-34 (same sha) came back REFUSED on RED-1; its adjudication and fix chain live on the round-34 card, not here. The /coverage dashboard's FEATURES.md §5C flip criteria are NOT exercised this cycle — the round-34 verdict is REFUSED, so flips are deferred to a GREEN round even though the dashboard parity itself passed (100/100 cells, 2 media_model definition diffs stated on-page). Density and npc.rare have no FEATURES.md §4/§5 row of their own — noted here rather than inventing flips. The QA-34 stale-baseline breaches (+1 `/`, +1 `/ask`, +17 `/npcs/2671`) were re-baselined by dated amendment (2026-12-23) in `toolkit/density-budget.json` and docs/evidence/PAGE-DENSITY-BRIEF.md §4.1, citing QA-UX-ROUND-34's causes — the gate itself is unchanged.

No RED findings — no rollback, no re-deploy. Deploy gate at triage time: no open `land/*` PRs, no running land card.
