```
QA ROUND 35 — re-attack QA-34 RED-1/YELLOW-2/YELLOW-3 + GAP-SWEEP-04-YELLOW-1
deployed_sha   4ea9b0edfffc843a338316c8e67d442e87b59a196003b24502d9b1769559045e   (deploy.commit)
target_sha     4ea9b0edfffc843a338316c8e67d442e87b59a196003b24502d9b1769559045e   (parent t_62e35d1b / PR #167)
manifest_code  4ea9b0edfffc843a338316c8e67d442e87b59a196003b24502d9b1769559045e
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

# QA-UX-ROUND-35 — re-attack the QA-34 REFUSED chain + GAP-SWEEP-04-YELLOW-1

Date: 2026-12-23. Card `t_102211b2`. Player-voice, keyboard-first, evidence-based. Gate chain:
`t_0d876984` (amy BLESS `f0f14a02`) → `t_62e35d1b` (land+deploy, PR #167) → this card.

**Data provenance** (from `/api/v1/manifest` + the on-page build banner, re-read at close): build
`1.60.1.71619`, build key `2544a6cbf19971cf97258bcc87b3285c`, locale `enUS`, source `cdn`;
hotfix `applied`, DBCache sha256 `0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11`;
exported `2026-12-23T16:05:06Z`; tool `forever-db v0.2.0`; code `4ea9b0e`; tables 1,161 ok / 0 failed,
2,126,634 all rows; oracle rules v1 generated `2026-12-22T21:13:46.943492+00:00`.
The manifest `export` block honestly reports `"note": "not provided; pass --summary with export counters"` —
no export counters are invented here. Every number below was read from this exact build.

## 0. Verdict

**GREEN — 0 RED, 0 YELLOW, 0 GAP-RED, 0 GAP-YELLOW.** All four re-attacked findings are fixed on the
deployed sha, the ruled density gate exits 0, the 100-cell gap matrix has zero flips, the unannounced
player-question parity pass answers in one interaction, and the detector is clean across 26 runs.
The QA-34 REFUSED chain (RED-1 / YELLOW-2 / YELLOW-3) and GAP-SWEEP-04-YELLOW-1 are closed out by this round.

Findings re-attacked, all PASS:

| # | Prior finding | Verdict | Evidence |
|---|---|---|---|
| RED-1 | rare-pin carpet blows map-label cap 6×, "93 rare NPCs" contradicts ask | **FIXED** | §3, `shot_zone44_rares.png`, `density.json` |
| YELLOW-2 | `/coverage` matrix headers wrap mid-word at 1440 | **FIXED** | §4, `shot_coverage_1440.png` / `_390.png` |
| YELLOW-3 | "rare mobs in Elwynn" gets no Ask affordance, dead-ends NPC 0-of-0 | **FIXED** | §5, `shot_rare_omnibar.png`, `shot_rare_ask_answer.png` |
| SWEEP-04 YELLOW-1 | Uldaman question parses as zone ambiguity; disambiguation misroutes to unrelated `/ask` query | **FIXED** | §6, `shot_uldaman_answer.png`, `shot_naxxramas_ambiguous.png` |

## 1. Deploy-SHA gate (first action, hard gate #1)

Ran with the **full 64-hex sha** from the parent handoff (card rule, not a short sha). Re-ran at close:
both runs print `verdict MATCH`, `deployed_sha == target_sha == manifest_code == 4ea9b0ed…`.
`origin/main` at open and at close = `4ea9b0e` (PR #167 squash merge), so no drift appeared mid-run.
`/home/ian/notthott-serve/deploy.commit` re-read at close: `4ea9b0ed…`. QA did not run `deploy.sh`.

Note: the shared checkout `/home/ian/projects/notthott` is on stale local `main` (`5c17b8dc`), which is
**not** the deployed code. All toolkit runs and the density budget in this round were executed from a
clean worktree at the deployed sha (`qa/round-35` @ `4ea9b0ed…`), so the budget rows and scripts match
the live site. Running `density_budget.py` from the stale local main would have graded the pre-fix budget.

## 2. Coverage gate step 2 — probe first, matrix diff (hard gate #3)

`python3 toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3 --json`
(exit 1 is the expected signal while cells are MISSING; raw JSON retained as `probe_raw.json`).

Matrix: **66 OK / 32 N-A / 2 MISSING = 100 cells** (10 kinds × 10 surfaces).

| Cell | Sweep 03 | Sweep 04 / QA-34 | Round 35 | Note |
|---|---|---|---|---|
| `item.media_model` | MISSING | MISSING | MISSING | unchanged |
| `npc.media_model` | MISSING | MISSING | MISSING | unchanged |

**Zero cell flips in either direction** (0 OK→MISSING regressions, 0 MISSING→OK). The 2 standing MISSING
are the 3-record-sample `media_model` cells carried as PARTIAL depth under `docs/evidence/MODEL-VIEWER-BRIEF.md`
(card `t_413a6b35`, status done; slice chain cut from its §10 owner rulings). They have a fix card on the
board, so they are **not** GAP-RED and are cited, not re-filed (per the coverage gate's "never re-file a
finding already carded" rule). The `/coverage` kind-level dashboard calls those two cells `ok` with the
definition difference stated on-page — verified again below (100/100 page↔API cells), no contradiction.

The deployed fix chain touched `zone_map.py`, `coverage.py`, `ask.py`, `server.py`, `schema.py` and
`density-budget.json`; none of them adds a kind×surface cell, consistent with the observed zero flips.

## 3. RED-1 re-attack (was the REFUSED gate) — **FIXED**

### 3.1 Ruled density gate: exit 0

`python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:8123 --budget toolkit/density-budget.json --json`
→ **exit 0, `ok: true`, `breaches: []`**, 9/9 routes `status: ok` (raw JSON: `density.json`).

| Route | reading | gate | map_label_words | gate | status |
|---|---:|---:|---:|---:|---|
| `/models/coverage` | 527 | ≤1500 | 0 | 0 | ok |
| `/zones/44` | 505 | ≤800 | **541** | **≤600** | **ok** |
| `/quests/5` | 471 | ≤471 | 0 | 0 | ok |
| `/npcs/2671` | 279 | ≤279 | 0 | 0 | ok |
| `/items/19019` | 296 | ≤328 | 0 | 0 | ok |
| `/items/733` | 253 | ≤301 | 0 | 0 | ok |
| `/ask?q=…Worn Shortsword?` | 142 | ≤142 | 0 | 0 | ok |
| `/ask?q=…Uldaman?` | 141 | ≤142 | 0 | 0 | ok |
| `/` | 219 | ≤219 | 0 | 0 | ok |

The `/`, `/ask`, `/npcs/2671` regression rows carry the dated 2026-12-23 re-baseline amendment in
`toolkit/density-budget.json` (citing QA-UX-ROUND-34's causes: +1 "Coverage" nav word, +17 Rare Slice 3
chip). **No fresh breach on those rows** — no NEW finding there. `/zones/44`'s baseline `now` is still
482 map-label words (pre-fix measurement); the live 541 is within the ruled 600 cap.

Method M note: `map_label_words` is the import of `density_budget.measure_html` in my probe, i.e. all
text data nodes inside `<svg>` including `<title>` hover tooltips — the same counter as the gate. My
earlier naive `<text>`/aria-label regex gave 120 words; that was a different (floor) counter and is
discarded. Ruled value 541/600 stands.

### 3.2 Pin count == listed-rares count; count line == ask engine

Read from the served HTML and the live `/api/v1/ask` on the same sha (`probe_results.json`, 30/30 checks).

| Zone / filter | chip | computed count line | rare pins | map words | ask engine `listed` |
|---|---|---|---:|---:|---:|
| `/zones/44?pins=rares` | `8 listed / 8 drawn / 0 no-spawn` | `8 pins — 8 rare NPCs` | 8 (`data-pin-layer="rares"`) | 59 | 8 (`rare mobs in Redridge Mountains`) |
| `/zones/12?pins=rares` | `5 listed / 5 drawn / 0 no-spawn` | `5 pins — 5 rare NPCs` | 5 | 41 | 5 (`rare mobs in Elwynn Forest`) |
| `/zones/44` (default) | `Quest givers 15` | `43 pins — 15 quest givers · 14 quest enders · 8 rare NPCs · 4 vendors · 1 flight master · 1 innkeeper` | 8 of 43 | 541 | 8 |
| `/zones/12` (default) | `Quest givers 17` | `43 pins — 17 quest givers · 16 quest enders · 5 rare NPCs · 3 vendors · 1 flight master · 1 innkeeper` | 5 of 43 | 575 | 5 |

One pin per NPC (not 91 spawn pins for 8 rares); count line says "8 rare NPCs" / "5 rare NPCs", not
"93 rare NPCs"; chip listed/drawn matches the ask engine's `listed` view field for the same filter.
The QA-34 self-contradiction is gone. Visual confirmation (`shot_zone44_rares.png`): exactly **8 distinct,
well-separated "R" chips** on a legible Redridge map, no stacked clumps — the "carpet" is gone.

**Observation (not a defect):** default `/zones/12` sits at 575/600 map-label words, 25 words of headroom.
Within the ruled cap, so no ticket, but a future map change on that zone has almost no budget left.

## 4. YELLOW-2 re-attack — **FIXED**

`/coverage` matrix headers at 1440×900 and 390×844, real browser (`browser_checks.json` for overflow):

- All 12 matrix `<th>` carry computed `white-space: nowrap`; height is a single line at both widths
  (39px @1440, 31px @390 vs line-height 20.925px), `scrollWidth == clientWidth` on every header.
- No "Recor ds" / "Na v" / "dungeo n" / "reputati on" mid-word breaks. Visible header text is intact
  (`Kind`, `Records`, `Nav`, `Search API`, `Search tab`, `Browse page`, `Record page`, `Record API`,
  `Media: icon`, `Media: map`, `Media: model`, `Media: tooltip`).
- impeccable detector clean at both widths (§8).
- The matrix is now a horizontal scroll container (scrollbar visible in `shot_coverage_1440.png`);
  the last column is reached by scrolling, not by wrapping. That is the intended trade for `nowrap`
  and is not the defect YELLOW-2 named. `documentElement.scrollWidth` stays 375 ≤ 390 at 390×844,
  so the wide table is a contained scroller, not body overflow.

## 5. YELLOW-3 re-attack — **FIXED**

Real per-key `keyDown`/`keyUp` events into the shared-header minibar (`.miniwrap input`), then a full
`keyDown`+`char`+`keyUp` Enter sequence (per `references/qa-harness-pitfalls.md`):

- Typing `rare mobs in Elwynn` → pill flips to **ASK**, `aria-expanded=true`, dropdown contains a
  `.ask-row`: `ASK / "rare mobs in Elwynn" / answer ↵`, `href=/ask?q=rare%20mobs%20in%20Elwynn`.
- Enter → `https://notthott.weedlun.me/ask?q=rare%20mobs%20in%20Elwynn` → **"5 listed rare NPCs in
  Elwynn Forest"**, `5 listed / 5 drawn / 0 no-spawn`, with provenance
  `community:foreverdb · commit c739c0ab · build 1.60.1.71619`, "annotation, not client data",
  and the "curated list is not exhaustive" honesty line. **One interaction, no dead end.**
- Code cause verified: `server.py`'s `isQuestion(q)` now includes
  `/\brare\s+(?:mobs|creatures|monsters|npcs?)\b/i`, so rare noun-phrases get both the Ask row and
  `go()` routing to `/ask`. The old "NPC tab 0 of 0" dead end is unreachable from this query.
- Screenshot: `shot_rare_omnibar.png` (dropdown), `shot_rare_ask_answer.png` (answer).

I am not re-arguing the owner-ruled `/search` interim redirect (QA-34 §8); this check is about the
Ask affordance and honest Enter routing, both of which now hold.

## 6. GAP-SWEEP-04-YELLOW-1 re-attack — **FIXED**

### 6.1 The player's question is answered, with provenance

Hero omnibar → type `what level should I be for Uldaman?` → Ask row → `/ask?q=what%20level…Uldaman%3F`
(1 interaction): **"Level 41–51, 5 players"**, body "Uldaman (GroupFinderActivity, build 1.60.1.71619)",
with a "Where this came from" disclosure carrying 9 trace chips
(`field · min_level ← client:GroupFinderActivity.MinLevel`, `max_level_suggestion`, `max_players`,
`group_finder_activities`, `build · 1.60.1.71619`, `hotfix · applied`) plus `build.build_key`,
`hotfix.dbcache_sha256` and `exported_at` on the API response. Build banner on the page shows
`Code 4ea9b0e`, `Exported 2026-12-23T16:05:06Z`. Screenshot `shot_uldaman_answer.png`.

`ask.py` now has a `dungeon.level` intent (lines 2042–2166, dispatched at 4124–4129) resolving
`GroupFinderActivity` via `schema.dungeon_level_record`. Deterministic, no LLM.

### 6.2 Disambiguation links route to records

`what level should I be for Naxxramas?` → `Ambiguous dungeon: Naxxramas` /
`reason=dungeon_ambiguous`, candidates `533;2921`, and the two suggestion links are
**`/dungeons/533`** and **`/dungeons/2921`** — i.e. records. **Zero `/ask?q=` links** on either the
Naxxramas or Uldaman answer page. The sweep-04 misroute to
`/ask?q=What quests are in zone 1337?` ("0 quests in Uldaman", a different question) is gone.
Screenshot `shot_naxxramas_ambiguous.png`.

### 6.3 Extended ask eval rows verified live

All **8/8** `toolkit/validation/ask-eval-08.csv` rows executed against the live `/api/v1/ask`,
asserting intent, status, expected value, reason and candidate ids (`probe_results.json`):

| Query | Expected | Live |
|---|---|---|
| what level should I be for Uldaman? | answered, 41 | `Level 41–51, 5 players` ✓ |
| what level is Uldaman? | answered, 51 | ✓ |
| level range for Uldaman | answered, 5 | ✓ |
| what level should I be for the Deadmines? | answered, 17 | `Level 17–26, 5 players` ✓ |
| what level is dungeon 70? | answered, 41 | ✓ |
| what level should I be for Naxxramas? | ambiguous, 533;2921 | `dungeon_ambiguous`, ids 533;2921 ✓ |
| what level should I be for Atlantis? | not_found | `dungeon_not_found`, `No such dungeon: Atlantis` ✓ |
| what level is Blackfathom Deeps? | partial, 32 | `Up to level 32` (partial, honest) ✓ |

Three separate provenance assertions on the Uldaman answers also pass. No loosening of existing
expectations: eval-08 is additive (02–07 untouched, 8 regression ask queries in §9 still pass).

## 7. Coverage gate step 3 — unannounced player-question parity pass

Surface chosen because the fix chain did **not** touch it: **spells**. Query row from `FEATURES.md` §5A
(line 384): *"what does spell 21992 actually do?"* (spell tooltip resolution / effect breakdown),
typed into the hero omnibar as a user types it.

**1 interaction, not a dead end:** Ask row → `/ask?q=what%20does%20spell%2021992%20actually%20do%3F`
→ the full Thunderfury tooltip ("Blasts your enemy with lightning, dealing 300 Nature damage… jumping
to additional nearby enemies…"), with the unwired tokens explicitly labelled
`(unresolved: $x1, $27648s1, $d)` rather than silently invented. That is exactly the honest
"reported, not guessed" behaviour the product promises.

The remaining depth gap (resolving `$x1`, `$27648s1`, `$d`) is **already carded** in `FEATURES.md` §4
("Spell tooltip resolution | rendered tooltips | … | **parity needed**") and §5A line 384 ("Beat
opportunity / parity needed"); §4 also records QA-24 PASS on the template-variables panel. Per the
coverage gate, cite the card, do not re-file. **0 GAP-RED, 0 GAP-YELLOW this pass.**

## 8. Coverage gate step 4 — detector baseline diff

impeccable detector **4.13.20**, `TMPDIR=/tmp/imp-tmp`, JSON mode, `--viewport 1440x900` and
`390x844`, on the 13 pages this round touched (`detector.jsonl`):

**26 runs (13 pages × 2 viewports), every run exit 0, `[]` — 0 findings total.**
Pages: `/`, `/coverage`, `/models/coverage`, `/zones/44`, `/zones/12`, `/npcs/61`, `/npcs/2671`,
`/items/19019`, `/items/17`, `/npcs/1`, `/quests/5`, `/dungeons/70`, `/ask?q=…Uldaman?`.

Diff vs round-34 baseline (20 runs / 10 pages, all clean): **+6 page×viewport runs, 0 new findings,
0 advisories**; the 390 `footer > div` `body-text-viewport-edge` advisory stays absent; `/coverage` and
`/models/coverage` remain clean at both widths. No straggler / flat-type-hierarchy advisories.
YELLOW-2's mid-word wrap was detector-invisible by construction, so the real-browser check in §4 is
the evidence for that fix, not the detector.

## 9. Standing regressions (round-34 shape)

- **Ask engine, 8 queries** (`regressions.json`): `chain` "After Jitters' Growling Gut";
  `map_locate` "Jitters in Duskwood"; `route_flight` "Flight from Stormwind, Elwynn to Ironforge,
  Dun Morogh"; `route_flight` not_found "No such flight place: Nowhereville"; `item.fact` "Item level 2";
  `spell.fact` Windwalk; `npc.rare` honest zero "0 listed rare NPCs in Orgrimmar"; new
  `dungeon.level` not_found "No such dungeon: Atlantis". All match their documented behaviour.
- **Link sweep** (`link_sweep.json`): 178 unique internal `a[href]` targets collected from 12 walked
  pages, status-checked. All **178 return 200** after the rate window reset (see owned limitation).
- **`/coverage` page↔API parity**: 100/100 kind×surface cells identical to `GET /api/v1/coverage`'s
  `matrix`; `counts` column matches all 10 kinds (item 32,080 · spell 33,197 · quest 6,362 ·
  npc 15,829 · object 14,716 · zone 1,421 · dungeon 47 · item_set 545 · faction 253 · reputation 253).
  The 2 stated `media_model` definition diffs are unchanged (kind-level vs 3-record sample).
- **Console**: `Page.addScriptToEvaluateOnNewDocument` error hook on 7 pages, `window.__qaerrs` empty
  everywhere — **0 JS errors / 0 unhandled rejections**.
- **Mobile overflow**: `documentElement.scrollWidth` 375 ≤ 390 on all 7 checked pages; 1440 runs
  1425–1440 ≤ 1440. The `TABLE.cov-table` / `TABLE.zone-pin-table` rects that exceed `innerWidth`
  are inside contained horizontal scrollers, not body overflow — consistent with detector clean.
- **Footer + nav**: "Not affiliated with, endorsed by, or sponsored by Blizzard Entertainment, Inc."
  and `class="top"` nav present on `/`, `/coverage`, `/zones/44`, `/npcs/2671`, `/dungeons/70`,
  `/ask?q=…Uldaman?`.
- **Keyboard**: per-char `keyDown`/`keyUp`, real `Enter` via `keyDown`+`char`+`keyUp`; viewport
  re-applied after every navigation (per harness pitfalls).

### Owned limitation / probe artifact (not a defect)

The first link-sweep pass returned **429** on 61/178 targets and the gentle serial pass on 18/178.
Cause: `server.py`'s `RateLimiter` is a documented per-client-IP, per-route 60s sliding window
(`DEFAULT_RATE_LIMITS["page"] = 120`), and my own bulk probing from `127.0.0.1` (26 detector runs,
2 link sweeps, ~100 HTTP assertions) exhausted the page bucket. `toolkit/notthott/data/openapi.json`
documents both `429: Per-route rate limit exceeded` and the `Retry-After` header; the server sends
`Retry-After` and an honest "Too many requests. Retry shortly." page. After the 60s window reset,
all 18 re-fetched targets returned 200 (and all 178 overall). This is a **harness artifact of QA
volume**, not a product defect; no ticket. (`references/live-probing.md`: batch attach/404 sweeps
can trip loop guards as false positives — keep going.)

## 10. Triage (pragmatism filter — MANDATORY)

| Class | Count | Items |
|---|---:|---|
| **RED** (any user hits it) | **0** | — |
| **YELLOW** (valid but niche) | **0** | — |
| **GAP-RED** (claimed-live surface missing) | **0** | — |
| **GAP-YELLOW** (missing depth vs parity note) | **0** | — |
| **GREEN** (idea worth stealing) | **0** | — |
| **WHITE** (grumbling, discarded) | 2 | see below |

WHITE, discarded, no tickets:
1. The `/coverage` matrix needs horizontal scrolling at 1440×900 to reach the last two media columns.
   That is the deliberate cost of `white-space:nowrap` (the YELLOW-2 fix), with a visible scrollbar;
   a competent user scrolls. Not a defect.
2. `/zones/12` default sitting at 575/600 map-label words feels tight. Within the ruled cap; a
   near-cap measurement is an observation, not a breach. Documented in §3.2.

Standing gaps **cited, not re-filed**: `item.media_model` / `npc.media_model` PARTIAL →
`docs/evidence/MODEL-VIEWER-BRIEF.md` / `t_413a6b35`; dungeon depth → `t_8ad85a71` (FEATURES.md §4); spell tooltip
token resolution → FEATURES.md §4 "Spell tooltip resolution / parity needed" and §5A line 384.
No fix cards created (nothing to fix), no FEATURES.md flips invented — density and `npc.rare` have no
§4/§5 row of their own; the §5C dashboard flip criteria are triage-lane business (`t_91343044`), not
mine to sign here.

**Checks run:** 2 deploy-SHA gate runs (open + close) + 1 gap probe (100 cells, cell-level diff) +
1 density gate (9 routes, exit 0) + 30/30 deterministic HTTP assertions + 8/8 eval-08 rows +
3 provenance assertions + 8 regression ask queries + 100/100 coverage parity cells + 178 link targets
+ 26 detector runs + 7-page console/overflow sweep + 6 interactive browser passes + 8 screenshots.

**Evidence retained as card attachments:** `density.json`, `probe_raw.json`, `probe_results.json`,
`probe_stdout.txt`, `regressions.json`, `link_sweep.json`, `detector.jsonl`, `browser_checks.json`,
`gapprobe.json`, and 8 `shot_*.png` screenshots.

## 11. Verdict

**GREEN.** The blocking REFUSED gate of QA-34 is cleared: the ruled density gate exits 0 on the
deployed build `4ea9b0ed…`, the rare-pin carpet is gone (8 pins / 8 listed on zone 44, 5 / 5 on
zone 12), the count line agrees with the ask engine, `/coverage` headers no longer wrap mid-word,
"rare mobs in Elwynn" reaches its answer in one keystroke-plus-Enter, and the Uldaman dungeon question
is answered "Level 41–51, 5 players" with provenance while disambiguation now points at dungeon
records. Coverage gate: zero matrix flips, parity pass answered in one interaction, detector baseline
clean at 26 runs. No new findings against this sha; the successor head owes a fresh pass.

---

## 12. Triage (orchestrator)

_Adjudicated by the orchestrator (`t_91343044`, 2026-12-23). Loop card for QA-UX-ROUND-35._

**Verdict recorded: GREEN — accepted.** Deploy-SHA gate MATCH at open and close with the full 64-hex
sha `4ea9b0edfffc843a338316c8e67d442e87b59a196003b24502d9b1769559045e` (deploy.commit = target_sha
= manifest_code; site build 1.60.1.71619, key `2544a6cb…`, enUS, exported 2026-12-23T16:05:06Z).
0 RED / 0 YELLOW / 0 GAP-RED / 0 GAP-YELLOW; all four re-attacks FIXED (RED-1, YELLOW-2,
YELLOW-3, GAP-SWEEP-04-YELLOW-1); ruled density gate exit 0; coverage matrix zero flips; parity
pass answered in 1 interaction; impeccable detector 26 runs / 0 findings. Per PLAN §18
("sign-off GREEN → verdict comment, complete, no new cards"): the QA-34 REFUSED chain is closed
out, no rollback and no re-deploy, and **no new fix/land/QA cards are cut** — the successor lanes
(QA-UX-ROUND-36 + gap sweep 05, QA-UX-ROUND-37 + sweep 06) are already on the board for the
Diff/data-release wedge, so the feedback loop does not end empty.

### Flip candidates (FEATURES.md §5C dashboard, criteria per QA-34 card body `t_9102da28`)

The QA-34 triage (`docs/evidence/QA-GAP-SWEEP-04.md` §Triage) deferred the §5C "Coverage + gap dashboard" row
flip "to a GREEN round even though the dashboard parity itself passed (100/100 cells, 2
`media_model` definition diffs stated on-page)". QA-UX-ROUND-35 is that GREEN round. Criteria
(PLAN.md §4 measuring stick: live, QA-signed on the deployed SHA, API agrees with the page; flip
with URL + deploy SHA) re-verified this cycle:

| Criterion | Measured (QA-UX-ROUND-35, sha `4ea9b0ed…`) | Holds |
|---|---|---|
| Live + URL | `/coverage` + `/api/v1/coverage` at https://notthott.weedlun.me/coverage, 200; build 1.60.1.71619 + `retrieved_at` stated on-page | yes |
| QA-signed on deployed SHA | this GREEN verdict on `4ea9b0ed…`; detector clean on `/coverage` + `/models/coverage` at 1440×900 and 390×844 | yes |
| API agrees with page | 100/100 kind×surface cells identical to `GET /api/v1/coverage` `matrix`; `counts` column matches all 10 kinds | yes |
| Honest limits | build + `retrieved_at` shown; 2 `media_model` definition diffs (kind-level vs 3-record sample) stated on-page | yes |

**Flip executed:** FEATURES.md §5C "Coverage + gap dashboard" Verdict `Beat` → `exists (live)`,
with URL + deploy sha `4ea9b0ed…` + QA-UX-ROUND-35 name + counts/limits recorded in the row.
Lands as a docs PR together with this report + footer via `scripts/land.sh`, then deployed.

**Fix card named for the flip (card-body rule "every flip must name its fix card"):** `t_8a086b41`
(bender, "Coverage + gap dashboard v1: /coverage page + /api/v1/coverage from live deployment
state") made the surface live. The QA-35 chain that cleared the QA-34 REFUSED gate and made it
QA-signed: `t_2b82be9a` (rare-pin carpet / /coverage header wrap / omnibar rare-query Ask) +
`t_fbb7da02` (dungeon-level ask intent), verified `t_0d876984` (amy BLESS `f0f14a02`), landed +
deployed `t_62e35d1b` (PR #167). YELLOW-2's header `nowrap` (`t_2b82be9a`) is the
/coverage-specific fix.

**Zero coverage-matrix flips:** 66 OK / 32 N-A / 2 MISSING = 100 cells, no MISSING→OK change vs
sweep 04, so no matrix flip has a fix-card claim to make. The 2 standing MISSING
`item.media_model` / `npc.media_model` remain carried as PARTIAL under `t_413a6b35` — cited, not
re-filed.

**No flips invented (recorded, per card body):** density (PAGE-DENSITY-BRIEF §8 ruled 600-word
map-label cap; RED-1 fixed, gate exit 0) and `npc.rare` ask intent have **no FEATURES.md §4/§5 row
of their own** — there is nothing to flip for them. The §5A line-384 spell-tooltip token gap and
the FEATURES.md §4 "Dungeons / raids … parity needed on depth" (`t_8ad85a71`) gap are cited, not
re-filed.

**Deploy gate at triage time:** no open `land/*` PRs, no running land card; check-sha MATCH.
