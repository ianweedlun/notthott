# QA-UX-ROUND-34 — stranded-batch surfaces at 5c17b8d (coverage dashboard, density S1–S3, npc.rare ask, YELLOW-1 fix)

Date: 2026-12-23. Card t_2347bc2c. Attacked the four PRs landed since sweep 03 (#146 YELLOW-1 wrap fix, #147 Density S1–S3, #148 Rare Slice 4 npc.rare ask, #149 /coverage dashboard) plus regressions. Player-voice, evidence-based.

## 0. Verdict

**REFUSED — 1 RED, 3 YELLOW.** Four of the five card items PASS cleanly (coverage dashboard parity, npc.rare ask eval 6/6, YELLOW-1 fix, regressions). The density S1–S3 item fails its own ruled gate: `toolkit/scripts/density_budget.py` **exits 1 against the deployed build** — the zone map-label cap (brief §8 ruling 2, cap 600) is blown 6× by Rare Slice 2's spawn-pin tooltips (3,580 words on `/zones/44`), and the same pins make the Redridge map visually unreadable (91 "R" chips for 8 listed rares, screenshot evidence). The regression-row breaches (+1/+1/+17) are stale-baseline noise from later-ruled features, triaged YELLOW.

Findings:

- **RED-1** — Rare Slice 2 pin layer carpets zone maps: ruled map-label cap breached 6×, count line contradicts the ask engine on the same build.
- **YELLOW-1** — density regression rows breach on stale baselines (+1 `/`, +1 `/ask` from the new "Coverage" nav word; +17 `/npcs/2671` from the Rare Slice 3 chip). Needs an owner re-baseline ruling, not a code fix.
- **YELLOW-2** — `/coverage` table headers wrap mid-word at 1440×900 ("Recor ds", "Na v", "dungeo n", "reputati on").
- **YELLOW-3** — omnibar parity gap: "rare mobs in Elwynn" gets no Ask affordance in the minibar dropdown and dead-ends on an NPC search tab with 0 of 0, while the ask engine answers it 5/5/0 one route away.

## 1. Deploy-SHA gate

First run used the card's short sha (`5c17b8d`) and reported MISMATCH — the script compares the target string literally against the 64-hex deploy pin, so a short sha always mismatches. Re-ran with the full sha resolved from the repo (`git rev-parse 5c17b8d^{commit}`); that is the header below. Harness quirk, not drift. (Suggest the gate script prefix-match short shas.)

```
$ /home/ian/notthott-serve/check-sha.sh 5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217
deployed_sha   5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217
target_sha     5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217
manifest_code  5c17b8dc52b8f7e83dfd723085052ce61be8ca7a47ad07c74681a98e90b8a217
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance (from `/api/v1/manifest` and build banner): build 1.60.1.71619, locale enUS, hotfix applied (DBCache `0f6e676bdbc1…`), exported 2026-12-23T16:05:06Z, tool forever-db v0.2.0, code 5c17b8d. Every number below was read from this build.

## 2. Probe first (coverage gate step 2)

`toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3` (raw JSON retained as task workspace `probe_raw.json`): matrix **66 OK / 32 N-A / 2 MISSING** — identical to sweep 03, zero cell flips in either direction. The 2 MISSING are the standing `item.media_model` / `npc.media_model` cells (probe samples 3 records; only the §11 slice fixtures carry model sections — PARTIAL under MODEL-VIEWER-BRIEF, not re-filed).

## 3. Card item 1 — /coverage dashboard (new): **PASS** (with YELLOW-2)

- **Page ↔ API parity: exact.** Parsed the page's kind×surface table (10 kinds × 10 surfaces = 100 cells) and compared cell-by-cell against `GET /api/v1/coverage` (`matrix`): **100/100 identical**. Records column matches API `counts` on all 10 kinds (item 32,080 · spell 33,197 · quest 6,362 · npc 15,829 · object 14,716 · zone 1,421 · dungeon 47 · item_set 545 · faction 253 · reputation 253).
- **Matrix vs probe:** page and probe disagree on **exactly the 2 known cells** (item/npc `media_model`: probe 3-record sample = MISSING, dashboard kind-level = ok, API evidence "at least one record of the kind has an exported model in the sidecar manifest"). The page states the definition difference verbatim in its definitions block: *"Media: model — Item/NPC records only: … Kind-level availability, not a 3-record sample."* Requirement met. No other cell differs.
- **Provenance:** build banner (1.60.1.71619 · key 2544a6cb… · Code 5c17b8d · enUS · hotfix applied · exported 2026-12-23T16:05:06Z) plus per-table lines "Build 1.60.1.71619 · locale enUS · retrieved 2026-12-23T17:15:54+00:00 · code 5c17b8d" repeated on matrix, gaps and serving-layer tables.
- **Counter definitions:** the gaps-registry counters (total 13 / open 6 / tool_limitation 1 / accepted 6) each carry a definition, including the honest warning "a counter is only meaningful under its definition — if a definition changes, the number is not comparable to earlier readings." Missing/unavailable states defined in the intro ("missing is never dressed up as empty; n-a means the facet does not apply to that kind here").
- **JS-off readable:** all six tables are server-rendered HTML; the full matrix, n-a reasons, counters, gap registry and serving layers are readable with scripts stripped (verified by DOM text extraction, no JS).
- **Detector:** clean at both widths (see §7).
- **YELLOW-2** (new): at 1440×900 the matrix column headers break mid-word — "Recor ds", "Na v", "dungeo n", "reputati on" (screenshot). Cosmetic, detector-invisible; a `white-space:nowrap` on `th` or min column width fixes it.

## 4. Card item 2 — Density S1–S3: **PARTIAL — S1/S2-shape/S3/S4 PASS on their own acceptance, but the ruled density gate FAILS on the deployed build (RED-1, YELLOW-1)**

`python3 toolkit/scripts/density_budget.py --base https://notthott.weedlun.me --json` (raw JSON retained as `density.json`): **exit 1, 4 breaching rows**:

| Route | reading | gate | map labels | gate | status | breach cause |
|---|---:|---:|---:|---:|---|---|
| `/models/coverage` | 527 | ≤1500 | 0 | 0 | ok | — (S1 hard gate PASSES; above the 250–450 target band, within the ruled gate) |
| `/zones/44` | 505 | ≤800 | **3,580** | **≤600** | **BREACH** | RED-1 (map labels) |
| `/quests/5` | 471 | ≤471 | 0 | 0 | ok | byte-identical to baseline (471/462/933) |
| `/npcs/2671` | 279 | ≤262 | 0 | 0 | **BREACH** | YELLOW-1 (+17 = Rare Slice 3 chip + rare-status row) |
| `/items/19019` | 296 | ≤328 | 0 | 0 | ok | S3 distill −32 (target band ~250–280: 296 within gate) |
| `/items/733` | 253 | ≤301 | 0 | 0 | ok | S3 distill −48 |
| `/ask` answer card | 142 | ≤141 | 0 | 0 | **BREACH** | YELLOW-1 (+1 = "Coverage" nav word) |
| `/` | 219 | ≤218 | 0 | 0 | **BREACH** | YELLOW-1 (+1 = same) |

### RED-1 — zone map-label cap breached 6×; 91 rare pins for 8 rares

- Method M counts every SVG text node on `/zones/44` as map labels: **3,580 words vs the §8-ruled cap of 600** (baseline 482, taken at code 0599567 before Rare Slice 2 existed). The cap's own purpose — "so a future map change cannot silently add prose" — is exactly what happened: #136 landed after the S0 baseline and the budget was never re-measured.
- Where the words are: the SVG holds 128 pins, each with a `<title>`/`aria-label` hover tooltip. 93 are rare-spawn pins with ~28-word attributions: *"Squiddic — rare NPC at 27.05%, 48.64% (approx; rare (ForeverDB rarenpc, commit c739c0ab; annotation, not client data) · community:foreverdb · build 1.60.1.71619 …)"*. Pin multiplicity: **Squiddic ×31, Ribchaser ×15, Chatter ×14, Rohh the Silent ×12, Snarlflare ×12, Kazon ×4, Seeker Aqualon ×3** (+2) — 91 spawn pins for the 8 distinct rare NPCs the ask engine lists (`584;616;947;14269;14270;14271;14272;14273`). A screen reader hears the same 28-word label 31 times.
- Visual: the Redridge map is carpeted with overlapping pink "R" chips in stacked clumps (screenshot in task evidence) — a player who knows Redridge has a handful of rares cannot read territory from this.
- **Self-contradiction on the same build:** the S2 computed count line says *"128 pins — 93 rare NPCs · 15 quest givers · …"* while `/ask?q=rare mobs in Redridge Mountains` on the same sha says **8 listed / 8 drawn**. "93 rare NPCs" counts spawn pins, not NPCs; on a provenance-first site a number that contradicts the ask engine's measured count is worse than the visual noise.
- Expected: per-NPC pin aggregation (or per-cluster), shortened pin titles, count line wording that distinguishes spawn pins from listed NPCs ("8 listed rare NPCs · 93 spawn pins"), and a re-measured map-label cap. Until then `density_budget.py` exits 1 and the S2 hard gate cannot be signed.

### S2 shape (independent of RED-1): PASS

`/zones/44` and `/zones/12`: exactly **one** `<details>` ("Full pin table and map provenance"), computed count line (128 = 93+15+14+4+1+1 ✓; Elwynn 57 = 19+17+16+3+1+1 ✓), table row count matches (129 `<tr>` incl. header), reading 1,002 → 505 (≤800 gate ✓).

### S3 record grid: PASS

- Grid rows are label · value only on all checked record pages (`/items/19019`, `/items/733`, `/items/17`, `/npcs/432`, `/npcs/2671`, `/npcs/1`); Source/Build/Locale moved into the disclosure (verified per-field rows "Field · Value · Source · Status · Build · Locale" incl. the non-available rows).
- Status stays: amber semantics intact — item 17 is the genuine amber fixture (missing `ItemSparse` row): PARTIAL badge, "Some fields are not in this export — see below.", disclosure rows carry `client:ItemSparse.Display_lang not_available` etc. with the failing table named. `/npcs/2671` keeps its PARTIAL badge (`zone_name` honest "Zone names are not resolved in this release").
- AVAILABLE badge rail: `_detail_badge` suppresses the normal-state badge on detail pages — 0 AVAILABLE badges on all six record pages; non-normal badges still render. (S3 conflict resolution with Rare Slice 3 held: see below.)

### S3 ↔ Rare Slice 3 conflict resolution: PASS — but the card's example is wrong

The card names `/npcs/432 Hogger` as the rare-NPC fixture. On this build **432 is "Shadowhide Brute"** (name from the oracle layer; client Creature row disclosed as absent) and it is **not in the rarenpc list** — no rare chip. The check passes on genuinely rare pages: `/npcs/61` Thuros Lightfingers, `/npcs/584` Kazon, `/npcs/2671` all render both the rare chip ("Rare status listed — ForeverDB rarenpc (c739c0ab), annotation, not client data · source community:foreverdb · build 1.60.1.71619") AND the grid/badge behaviour above. Card erratum, not a site defect.

### S4 ask card: PASS

`/ask?q=what is the item level of Worn Shortsword?`: exactly one `<details>` ("Where this came from"), trace chips + session note inside it, answer/echo outside; Method M reading 142 (hidden 30). The +1 vs the 141 baseline is the shared nav word, not the card (YELLOW-1). Engine untouched — see §5.

## 5. Card item 3 — npc.rare ask intent (eval-07 live): **PASS 6/6**

All six `toolkit/validation/ask-eval-07.csv` rows executed against the live ask API (`/api/v1/ask`), asserting status, reason, view kind/zone, exact rare-ID lists, listed/drawn/no-spawn and provenance:

| Query | Expected | Live |
|---|---|---|
| rare mobs in Elwynn | answered, zone 12, ids 61;79;99;100;472, 5/5/0 | PASS |
| rare mobs in Redridge Mountains | answered, zone 44, ids 584;616;947;14269–14273, 8/8/0 | PASS |
| rare mobs in Orgrimmar | answered, zone 1637, 0/0/0 honest zero | PASS |
| rare mobs in Atlantis | not_found, area_zone_not_found | PASS |
| rare mobs | clarify, rare_zone_required | PASS |
| rare mobs in Elwynn at level 99 | clarify, area_level_out_of_range | PASS |

- Drawn/no-spawn counts are proper view fields (`listed`/`drawn`/`no_spawn`) matching the oracle expectations; per-row provenance carries `community:foreverdb` + commit c739c0ab + target build.
- Honest zero state is exemplary: *"0 rare NPCs listed in the ForeverDB 414 for this zone; this is a count of the annotation, not a claim that no rare NPCs exist."* Provenance chip `community:foreverdb` renders on the HTML answer page (Elwynn and Orgrimmar both checked; counts line "5 listed / 5 drawn / 0 no-spawn" / "0 listed / 0 drawn / 0 no-spawn").
- This is the best surface on the site right now. The gap is that the omnibar doesn't lead to it (YELLOW-3).

## 6. Card item 4 — GAP-SWEEP-03-YELLOW-1 fix: **PASS**

`/models/coverage` at 390×844: `p.muted.coverage-firstline` now has `overflow-wrap: anywhere`; computed scan finds **zero elements whose right edge exceeds the viewport** (`documentElement.scrollWidth 375 ≤ 390`); detector clean at 390 and 1440. The sha256 pin renders wrapped, no clipping.

## 7. Detector baseline (coverage gate step 4)

impeccable detector 4.13.20, `TMPDIR=/tmp/imp-tmp`, JSON mode. **20 runs (10 pages × 2 viewports), every run exit 0 / `[]` (0 findings)**: `/`, `/coverage`, `/models/coverage`, `/zones/44`, `/npcs/61`, `/npcs/2671`, `/items/19019`, `/items/17`, `/npcs/1`, `/quests/5` at 1440×900 and 390×844. Zero findings on all runs — including `/coverage` and `/models/coverage` (YELLOW-1 from sweep 03 is gone). The footer 390 `body-text-viewport-edge` advisory stays absent. YELLOW-2 (mid-word header wrap) is detector-invisible.

## 8. Card item 5 — regressions: **PASS**

- **Omnibar**: typing in the header minibar shows the live dropdown; question queries offer the Ask affordance ("Ask — 'what is the item level of Worn Shortsword?' answer ↵"). The rare-intent query gets no Ask affordance and dead-ends — YELLOW-3 below.
- **Search tabs**: Enter on "rare mobs in Elwynn" lands on `/search?q=Elwynn&kind=npc` (the Slice-1 interim redirect, deliberate per the Rare Slice 4 commit: "/ask no longer redirects (intent resolves); /search keeps the Slice 1 interim redirect"). Tab counts render ("All 20 of 21 · Items 3 · Spells 7 · Quests 0 · NPCs 0 of 0 · Objects 5 · Zones 5").
- **Chain / locate / route (live ask API)**: "what's after quest 5" → answered, intent chain, "After Jitters' Growling Gut"; "where is Jitters" → answered, map_locate, "Jitters in Duskwood"; "how do I get from Stormwind to Ironforge" → answered, route_flight; "how do I get from Stormwind to Nowhereville" → not_found, "No such flight place". All PASS.
- **Footer disclaimer**: present on every checked page ("Not affiliated with, endorsed by, or sponsored by Blizzard Entertainment, Inc. …").
- **Record pages**: `/quests/5` Method M byte-count-identical to baseline (471/462/933); `/items/19019` intact (name, Legendary (5), 3D section lazy-loads `model-files/148234.glb` with the works-without-JS table); `/npcs/1` honest "Not in this client build" empty state unchanged.
- **YELLOW-3** (new, omnibar parity): the minibar dropdown for "rare mobs in Elwynn" shows only "No matches in this build." + "View all search results →" — no Ask affordance — while question-shaped queries get one. Enter → NPC search tab, **NPCs 0 of 0**, no rare link on the page. A player typing the exact query this card ships must already know to go to /ask and retype. The ask engine answers it in one hop with 5/5/0. Fix worth stealing (GREEN): extend the minibar Ask affordance to `npc.rare` noun-phrase queries ("Ask: rare mobs in Elwynn → 5 listed rares ↵"), or teach the dropdown's miss row the ask intents. The /search interim redirect itself is owner-ruled; I'm not re-arguing it.

## 9. Triage summary (pragmatism filter)

| # | Finding | Class | Where |
|---|---|---|---|
| RED-1 | Zone map rare-pin carpet: map-label cap 600 blown (3,580), 91 pins/8 rares, "93 rare NPCs" count line contradicts the ask engine's 8 | **RED** | `/zones/44` (+ `/zones/12` 19 pins/5 rares), sha 5c17b8d, build 1.60.1.71619 key 2544a6cb |
| YELLOW-1 | Density regression baselines stale: +1 `/` and `/ask` (nav word "Coverage"), +17 `/npcs/2671` (Rare Slice 3 chip) — causes identified, no distill regression; needs dated re-baseline ruling | YELLOW | density_budget.py exit 1, 3 rows |
| YELLOW-2 | `/coverage` matrix headers wrap mid-word at 1440 ("Recor ds", "Na v") | YELLOW | `/coverage` |
| YELLOW-3 | Omnibar rare-query dead end: no Ask affordance, NPC tab 0 of 0, while /ask answers 5/5/0 | YELLOW | minibar + `/search?q=Elwynn&kind=npc` |

WHITE (discarded, not filed): the minibar submits question-shaped text to /search from the header bar while the hero bar's copy says "ask a question" — the dropdown's Ask affordance mostly papers over this; the 404 favicon on every page; card's `/npcs/432 Hogger` example (erratum, §4).

Checks run this round: 1 gate + 1 probe (100 cells) + 1 density run (8 routes) + 3-way matrix diff (100×3) + 6/6 eval-07 rows + 4 regression ask queries + 20 detector runs + DOM/DOM-text checks on 14 routes + 2 interactive browser passes. Evidence retained in the task workspace: `probe_raw.json`, `density.json`.
