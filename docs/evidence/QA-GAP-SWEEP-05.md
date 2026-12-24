# QA GAP SWEEP 05 — matrix diff vs sweep 04 + item-sets player-question parity after the diff/data-releases deploy (t_efe9af1d)

Date: 2026-12-23. Standing gap-sweep round 05 (PLAN §17/§18 standing convention), released by the diff/data-releases land card `t_b57d1279`, running alongside QA-UX-ROUND-36 (`t_647c352c`) which attacks the new `/diff` + `/data-releases` surfaces. Sweeps 01–04 and 07 untouched; this is a new dated report. Loaded `notthott`, `adversarial-ux-test`, `impeccable` (audit lens).

**Numbering note (disclosed, not hidden):** sweep reports 05 and 06 were never written — the sequence jumped 04 → 07 (`git log --all -- 'QA-GAP-SWEEP-0*.md'` ends at `a08cb4a` sweep 07, then `75b426f` sweep 04). This card is the round the board labeled 05 and uses `docs/evidence/QA-GAP-SWEEP-04.md` as its named baseline (same choice sweep 07 made, for the same reason).

## 1. Deploy-SHA gate (first action; re-read at close)

Gate at start and at close-of-measurement on `36e8903` — identical, printed verbatim (`/home/ian/notthott-serve/check-sha.sh`, no card sha pinned → target `origin/main` at that time):

```
deployed_sha   36e8903d5b03c28741da4f6aa8944c5645f485507b4a121e9de39c04445f145d
target_sha     36e8903d5b03c28741da4f6aa8944c5645f485507b4a121e9de39c04445f145d
manifest_code  36e8903d5b03c28741da4f6aa8944c5645f485507b4a121e9de39c04445f145d
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

**Deployed sha vs the card's prediction (disclosed):** the parent handoff (`t_b57d1279`) said this sweep would read deployed `ab0feffe…a451`; by sweep start `deploy.commit` had already moved to `36e8903` = origin/main head. `git diff --stat ab0feffe…36e8903` = `docs/evidence/QA-UX-ROUND-39.md` + `docs/evidence/QA-UX-ROUND-41.md` only (2 files, 383 insertions, docs-only PR #179) — `toolkit/` and every served asset byte-identical to the code this sweep was carded against. Start and close-of-measurement gates both MATCH on `36e8903`.

**Mid-run deploy move (disclosed, not hidden):** while this report was being written, the orchestrator landed and deployed PR #180 — `994e8ca` "Flip FEATURES.md §4 L339 + §5A L381 + §5B L401 to Delivered (vendors/trainers)". `git diff --stat 36e8903…994e8ca` = **`FEATURES.md` only** (1 file, 3 insertions, 3 deletions) — `toolkit/` and every served asset byte-identical (FEATURES.md is not a served page). Gate re-run on the successor head, printed verbatim:

```
deployed_sha   994e8ca47cf88507ca2ecd78c1f3f5382146d5b85a5113749b7301b079695a0c
target_sha     994e8ca47cf88507ca2ecd78c1f3f5382146d5b85a5113749b7301b079695a0c
manifest_code  994e8ca47cf88507ca2ecd78c1f3f5382146d5b85a5113749b7301b079695a0c
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Per the sweep-07 precedent the successor head got its own re-measurement: the probe was re-run on `994e8ca` (`probe_raw_successor.json`) — **byte-identical output** to the `36e8903` run (sha256 `acf0c937686091d8adba37808bcd6cd5b8b9d37af48a84b8af3ef305754eceae` for both; the probe is deterministic and records no code sha), i.e. **0 status flips, 0 evidence diffs** vs sweep 04's raw baseline and vs this round's own `36e8903` run; the parity-pass dead end reproduces on `994e8ca` (`GET /api/v1/ask?q=…set 201…` → `intent=area`, `reason=area_zone_not_found`, "No such zone"); GAP-SWEEP-04-YELLOW-1's fix reproduces (`dungeon.level`, `status=answered`, "Level 41–51, 5 players"); detector re-run on the ask answer page at both widths on `994e8ca`: 0 findings. The FEATURES.md rows this report cites are unchanged at `994e8ca` in both position and content (§4 item-sets row line 336; §5A query row line 377). Measurements below were taken at `36e8903` and re-verified on `994e8ca` where quoted; no deploy was performed by QA.

Data provenance on the deployed sha: build **1.60.1.71619**, key **2544a6cbf19971cf97258bcc87b3285c**, locale enUS, hotfix `applied` (`dbcache_sha256 0f6e676bdbc1…`), **Exported 2026-12-23T16:05:06Z** (stated on every page banner and in ask payloads; the manifest's `export` block itself carries null counters — same as sweep 07 observed), forever-db v0.2.0, **oracle rules v1.3** (`/api/v1/manifest` `oracle.rules_version`), **Data release v2026.12.1** (page banner). Build pin re-verified inside the parity pass (ask answer page banner: `Code 36e8903`).

## 2. Probe + matrix diff vs sweep 04

`toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3 --json` run **FIRST**, before any hand check. Exit 1 (expected while any cell is MISSING). Raw JSON retained: task workspace `probe_raw.json` (`36e8903`) and `probe_raw_successor.json` (`994e8ca`, post-#180 re-run — identical matrix).

**Baseline used: `docs/evidence/QA-GAP-SWEEP-04.md`** (66 OK / 32 N-A / 2 MISSING at `5c17b8d`). Sweep 04's raw probe JSON survives as a kanban attachment on its card (`t_eb423d8e/probe_raw.json`), so this diff is **cell-by-cell against raw data**, not against summary counts. Both matrices share identical `kinds` (10) and `surfaces` (10) axes.

Matrix (10 kinds × 10 surfaces = 100 cells): **66 OK, 32 N-A, 2 MISSING** — identical counts to sweep 04.

**Per-cell diff vs sweep 04 raw JSON: 0 status flips, 0 evidence-string diffs across all 100 cells.** The two MISSING cells are unchanged:

| Cell | Sweep 04 (`5c17b8d`) | Sweep 05 (`36e8903`) | Note |
|---|---|---|---|
| item.media_model | MISSING | MISSING | unchanged — PARTIAL depth gap carried under docs/evidence/MODEL-VIEWER-BRIEF.md / `t_413a6b35`, not re-filed |
| npc.media_model | MISSING | MISSING | unchanged — same as above |
| every other cell (98) | identical OK / N-A | identical OK / N-A | full raw-JSON diff: 0 status changes, 0 evidence changes |

**Flip accounting: 0 OK→MISSING (0 regressions), 0 MISSING→OK. Zero cell flips in either direction — an explicit, legitimate zero-flip result.**

**Expected flip candidates added no kind×surface cell (card item 2, stated explicitly).** The deploy batch cards `t_a979eda4` (implementation) + `t_b57d1279` (land+deploy, PR #178) shipped `/diff`, `/data-releases`, `/api/v1/diff*` and `/api/v1/data-releases*` — **meta-surfaces**, in exactly the way `/coverage` is: a cross-kind report about the data, not a per-kind record surface. Forcing them into the 10×10 kind×surface matrix would be a category error; no MISSING→OK flip exists to verify against a fix card, and none is claimed. (The same batch also re-integrated vendors/trainers routes — surfaces over existing npc kinds, also no new cell.) `/coverage` remains a meta-surface outside the matrix; its own tally (`/api/v1/coverage`) reads **68 ok / 32 n-a / 0 missing** under the *kind-level* `media_model` definition vs the probe's 66/32/2 under the 3-record-sample definition — the same **stated 2-definition diff** (FEATURES.md §5C) sweep 07 recorded, not a matrix flip.

### Meta-surface liveness (deploy-batch due diligence; deep QA is round 36's lane)

| Check | Result on `36e8903` |
|---|---|
| `/diff` | 200 |
| `/data-releases` | 200 |
| `/api/v1/diff` envelope provenance | `policy live_vs_era`, diff id `diff-forever-1601-71619-vs-era-1159`, schema 1; **live** `1.60.1.71619` / key `2544a6cb…` / enUS / cdn / dbcache applied; **era** `1.15.9.71313` / key `e9ece7b8…` / enUS — both sides labeled |
| `/api/v1/diff/item` (valid kind) | 200 |
| `/api/v1/diff/notarealkind` (unknown kind) | **400** `{"error":"unknown_kind","kinds":["item","npc","object","quest","spell"]}` — honest |
| `/api/v1/data-releases/v9999.99.9` (unknown release) | **404** |

All five match the land card's claims. (`?policy=live_vs_ptr` / D1 PTR non-reachability is round 36's contract and is not re-attacked here.)

### Hand spot-checks of probe OK cells (7 cells, live build `36e8903`)

| Cell | Hand evidence | Probe evidence |
|---|---|---|
| item.browse | `/items` exactly 50 `href="/items/\d+"` | 50 record links on /items |
| dungeon.browse | `/dungeons` exactly 48 `href="/dungeons/\d+"` | 48 record links on /dungeons |
| item_set.browse | `/item-sets` exactly 545 `href="/item-sets/\d+"` | 545 record links on /item-sets |
| reputation.browse | `/reputation` exactly 50 `href="/factions/\d+"` | 50 record links on /reputation |
| npc.media_map | `/npcs/246` 18 map-markup hits | map markup on /npcs/246 |
| spell.search_tab | `/search?q=thunderfury` data-kind spell hits present | tab/data-kind for spell on /search |
| ask API build pin | `/api/v1/ask` answers carry build 1.60.1.71619 / key 2544a6cb… | (provenance cross-check) |

All 7 match the probe's OK verdicts — no false-positive OK cells in the sample.

## 3. Parity pass — `/item-sets` (unannounced, real browser, live build `36e8903`)

Surface chosen because QA-UX-ROUND-36 attacks `/diff` + `/data-releases` and does not touch item-sets; recent rounds covered vendors (39) and trainers (41); sweep 07 covered reputation. Player question taken verbatim from the FEATURES.md §5A **query row** (line 377): ***"what is in set 201 and what are the bonuses?"*** — typed into the hero omnibar with real per-char keydown/input events as a user types it.

**Sequence (2 interactions, budget spent):**

1. Typing → hero dropdown: `ASK | "what is in set 201 and what are the bonuses?" | answer ↵ | No matches in this build. | View all search results →`. "No matches in this build." is **accurate** (the full question string matches no record name); question queries correctly get the ASK affordance. **Interaction 1:** Enter on the ASK row → `/ask?q=what%20is%20in%20set%20201%20and%20what%20are%20the%20bonuses%3F` answers **"No such zone / No area in the pinned export matches 'set 201 and what are the bonuses'. Reported, not guessed."** `GET /api/v1/ask?q=…` → `intent=area`, `status=not_found`, `reason=area_zone_not_found`, `main="No such zone"`. The answer page's only set-related affordance is the global nav `Sets` link.
2. **Interaction 2:** nav `Sets` → `/item-sets` 200: "545 item sets in this export", rows are name-labeled ("The Gladiator (6 member items)", …) with **no IDs shown** and **no index-local filter** (the only inputs on the page are the global omnibar; the `/reputation` hub has a "Search factions" filter — `/item-sets` has no equivalent). A player holding the ID "set 201" has no on-page path to it. **Budget spent, question unanswered.**

**The question IS answerable on this site:** `/item-sets/201` → **"Arcanist Regalia"** — "an item set with 8 member items", members table (Arcanist Belt/Bindings/Crown/Boots/Gloves/Leggings/Mantle/Robes, each linked to `/items/{id}`), **Set bonuses: (3) Set: Increase Spell Dam 18 · (5) Set: Increased Spell Penetration 10 · (8) Set: Subtlety**, provenance drawer, banner `Code 36e8903` / Exported 2026-12-23T16:05:06Z / Data release v2026.12.1. Screenshots: `shot-ask-set201-deadend.png`, `shot-item-sets-201-answer.png` (task attachments).

Code cause: `toolkit/notthott/ask.py:1464` — "what's in X" is an **explicit area-intent cue**, so the set question is claimed by the area parser before any set consideration could happen; ask.py has **no item_set/set intent** (intents live on this sha: `area`, `chain`, `compare.items`, `compare.spells`, `dungeon.level`, `item.fact`, `map_locate`, `npc.rare`, `rank.items`, `unknown`).

**Player-voice rant (character):** *"Twenty years of typing set numbers into search bars. Set 201 is Arcanist Regalia — the mage tier 1 set, one of the most-looked-up sets in the whole game — and your ask engine tells me 'NO SUCH ZONE'. I asked about a set, not a zone. The answer's sitting right there on /item-sets/201 with all three bonus thresholds rendered and every piece linked; the engine just doesn't know sets exist when you ask about them. And the Sets index shows no IDs and takes no ID filter, so I can't even brute-force it without already knowing the name — which is the one thing I don't have, that's why I'm asking."*

### Pragmatism filter (break character)

- **RED: none.** Nothing claimed-live is broken: FEATURES.md §4's item-sets row ("exists (live)" — set pages, bonuses with thresholds, search kind `item_set`) is true and re-verified this round; the ask answer is honest, build-pinned, and non-misleading in content. The §5A query row's "Delivered" verdict was delivered by the **record pages** (QA-UX-ROUND-14 tested `/sets` pages + 200-sweep, not the ask path) — the surface answers the question; the *ask engine* was never claimed to.
- **GAP-SWEEP-05-YELLOW-1 (new): no item_set intent in ask; the §5A item-sets query row misroutes to the area intent.** Repro: hero omnibar → type *"what is in set 201 and what are the bonuses?"* → Enter on ASK → nav Sets (interaction 2). Expected: a path to the set record or a set-aware answer in ≤2 interactions. Actual: "No such zone" (`intent=area`, `area_zone_not_found`), then an index with no ID affordance. The kind-misroute ("No such zone" for a set question) is mildly misleading about which question was heard, though honest about the miss. Same class as GAP-SWEEP-04-YELLOW-1 (dungeon, adjudicated fix-in-code `t_fbb7da02`) and GAP-SWEEP-07-YELLOW-1 (reputation, adjudicated carried) — a **distinct intent**, not a re-file of either. Classified **GAP-YELLOW (missing depth vs the competitor parity note — Wowhead answers "set 201" in one search), not GAP-RED**: no claimed-live surface fails, the miss is reported honestly, and the full answer exists one URL away. Filed for triage only (this round files no cards).
- **WHITE (grumble, discarded):** `/item-sets` index rows show member counts but no IDs, and the index has no filter input while `/reputation` has one — index-affordance inconsistency; cosmetic list-depth.
- **GREEN (idea, no ticket):** a contextual "Browse item sets →" affordance on not-found answers whose query contains set-ish words, and/or accepting `set <id|name>` in ask routing to the set record, would turn this honest dead end into a 1-click answer — same shape as the dungeon.level fix that already worked for Uldaman.

## 4. Standing YELLOW live states on the deployed sha `36e8903`

| Standing item | Live state on `36e8903` | Evidence |
|---|---|---|
| GAP-SWEEP-04-YELLOW-1 (ask dungeon-level dead end) | **FIXED (re-measured this round, per the card's superseding NOTE)** | `GET /api/v1/ask?q=what%20level%20is%20Uldaman` → `intent=dungeon.level`, `status=answered`, **"Level 41–51, 5 players"**; fix chain `t_fbb7da02` → land `t_62e35d1b` (PR #167 `4ea9b0e`), QA-UX-ROUND-35 GREEN re-attack, re-landed on main by #167 after the #156 revert; live on `36e8903`. **Not re-filed as unfixed.** |
| GAP-SWEEP-07-YELLOW-1 (no ask intent for the §5A reputation query row) | **Unchanged, carried per its triage (feature-lane decision)** | `GET /api/v1/ask?q=which%20faction%20and%20what%20rewards%3F` → `intent=item.fact`, `status=not_found`, "No match in build 1.60.1.71619" — same honest dead end sweep 07 recorded; ask.py still has no reputation/faction intent on this sha. Not re-filed. |
| GAP-SWEEP-03-YELLOW-1 (`text-overflow` at 390) | **Still fixed** | Detector 390×844 runs on this round's 5 pages: 0 findings (no `text-overflow`, no `body-text-viewport-edge`); fix `t_946d8b5a` landed long since |
| GAP-SWEEP-02-YELLOW-1 (check-sha.sh short-sha tooling) | **Still open (tooling, not a site defect)** | Full 64-hex invocations used throughout this round; not re-filed |
| `media_model` PARTIAL (2 MISSING cells) | **Unchanged, carried** | Probe `item.media_model` / `npc.media_model` MISSING on `36e8903`, identical evidence to sweep 04; stage-2 depth gap under docs/evidence/MODEL-VIEWER-BRIEF.md / `t_413a6b35`. Not re-filed. |

No standing YELLOW was converted into a "fixed" claim without a measured answer on `36e8903`.

## 5. Detector baseline diff

`impeccable detect --json` (TMPDIR `/tmp/imp-tmp`, launcher executable) at **1440×900** and **390×844** on the 5 pages this round touched — `/ask?q=what%20is%20in%20set%20201…`, `/item-sets`, `/item-sets/201`, `/diff`, `/data-releases` (the last two = this deploy's new meta-surfaces) — **10 page×viewport runs on `36e8903`**.

- **10/10 runs exit 0 with `[]` (zero findings)** — including `/diff` and `/data-releases` at both widths, the first detector baseline recorded for those two pages. Plus **2 successor re-runs** on the ask answer page at both widths on `994e8ca` (post-#180): 0 findings — **12/12 clean total**.
- No `flat-type-hierarchy` advisory on any of these pages (the known `/items/…` page-class advisory does not reproduce here); the standing 2026-12-22 390 footer advisory (`body-text-viewport-edge`) does not reproduce on these routes.

## 6. Verdict

**PASS** — deploy-SHA gate MATCH at start and close-of-measurement (deployed = target = manifest `36e8903d5b03c28741da4f6aa8944c5645f485507b4a121e9de39c04445f145d`; the card's predicted `ab0feffe` had been superseded docs-only by #179 before sweep start — served bytes identical). Mid-run the orchestrator landed + deployed docs-only PR #180 (`994e8ca`, FEATURES.md only) — re-gated MATCH, probe re-run zero flips, parity dead end and Uldaman fix reproduce, detector clean; disclosed in §1, measurements name `36e8903` with successor re-verification on `994e8ca`. Build 1.60.1.71619, key `2544a6cb…`, exported 2026-12-23T16:05:06Z, oracle rules v1.3, data release v2026.12.1. Probe run first: matrix **66 OK / 32 N-A / 2 MISSING**, **zero cell flips, zero evidence diffs** vs the sweep-04 raw baseline — an explicit zero-flip result; the deploy batch's `/diff` + `/data-releases` are meta-surfaces outside the kind×surface matrix (stated, not forced in), and their liveness + provenance + honest 400/404 behavior checks all pass on `36e8903`. 7 hand spot-checks match the probe. Parity pass on `/item-sets` (§5A query row): **1 new GAP-YELLOW** (`GAP-SWEEP-05-YELLOW-1`, no item_set ask intent — "set 201" question misroutes to `area` → "No such zone"; full answer exists on `/item-sets/201` Arcanist Regalia). Standing states re-measured: GAP-SWEEP-04-YELLOW-1 **FIXED** ("Level 41–51, 5 players"), GAP-SWEEP-07-YELLOW-1 unchanged/carried, 03-Y1 still fixed, 02-Y1 tooling still open, `media_model` PARTIAL unchanged. Detector: 12/12 clean, first clean baseline for `/diff` + `/data-releases`.

Findings this round: **0 RED, 0 GAP-RED, 1 GAP-YELLOW** (`GAP-SWEEP-05-YELLOW-1`). Standing gaps carried, not re-filed: `media_model` PARTIAL (`t_413a6b35`), reputation ask intent (GAP-SWEEP-07-YELLOW-1, feature lane), ask-short-sha tooling (check-sha.sh).

---

## Triage

_Placeholder — adjudicated by the orchestrator (appended later). Earlier sweeps' verdicts are dated evidence records and were not edited._

### Orchestrator triage — 2026-12-23 (appended; placeholder left as-is)

**PASS verdict accepted; zero cell flips stands** (orchestrator card `t_24ab4e6a`, adjudicated at deployed sha `994e8ca…` successor per §1 disclosure). Findings adjudicated:

- **GAP-SWEEP-05-YELLOW-1 (no `item_set` ask intent; "set 201" question misroutes to area/"No such zone") — adjudicated FIX-IN-CODE, carded (not silently dropped):** bender ask-intent extension card `t_59d3cb41`, cut together with QA-UX-ROUND-36's GAP-YELLOW-2 (what-changed→/diff routing) because both extend the same ask intent dispatch + eval files — one owner for the lane, no hotspot. Binding verifier `t_8acbde84` (amy). Same adjudication class as GAP-SWEEP-04-YELLOW-1 (fixed, `t_fbb7da02` → PR #167): a distinct intent, not a re-file of 04-Y1/07-Y1. Any FEATURES §4/§5A flip waits for that card's GREEN QA signing.
- Standing carries re-affirmed as recorded: 04-Y1 FIXED live, 07-Y1 carried (feature lane), 03-Y1 still fixed, 02-Y1 tooling open, `media_model` PARTIAL carded (`t_413a6b35`).
- This report + the QA-UX-ROUND-36 report and its triage footer land via docs land card `t_1b3d4f74`.
