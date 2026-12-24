# QA GAP SWEEP 07 — matrix diff vs sweep 04 + reputation player-question parity after the drop-sources deploy (t_536a87d4)

Date: 2026-12-23. Standing gap-sweep round 07 (PLAN.md §18), alongside QA-UX-ROUND-38 (t_ebbaf317) on the Parity Slice 1 (drop sources) deploy. Sweeps 01–06 untouched; this is a new dated report. Loaded `notthott`, `adversarial-ux-test`, `impeccable`.

## 1. Deploy-SHA gate (first action; re-read at close)

Header (live at close):

```
QA GAP SWEEP 07 — cross-surface absence sweep after the drop-sources deploy
deployed_sha   84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562  (deploy.commit)
target_sha     90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513  (card parent handoff t_672f2fd7 / PR #172)
manifest_code  84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200 https://notthott.weedlun.me
verdict        MATCH (start: 90a65359…; close: 84552bd4… — see drift note)
```

Gate at start, printed verbatim (`/home/ian/notthott-serve/check-sha.sh 90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513`):

```
deployed_sha   90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
target_sha     90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
manifest_code  90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Gate at close, printed verbatim (`/home/ian/notthott-serve/check-sha.sh 84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562`):

```
deployed_sha   84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
target_sha     84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
manifest_code  84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

**Mid-run deploy drift (disclosed, not hidden):** at 17:56:49 EST `deploy.commit` moved from the card's target `90a6535` to `84552bd4` (origin/main head, PR #173 "docs: record owner ruling Option A — §17 standing amendment"). `git diff --name-only 90a6535..84552bd4` = `DECISIONS-LOG.md`, `PLAN.md` (2 files, 22 insertions); `toolkit/` and every served asset are byte-identical. `deploy.sh` checks out the pinned SHA into the deploy worktree, so no served byte depends on those two docs. Re-running the gate on the card target at close gives `verdict MISMATCH — live site is behind/ahead of the target commit` (live `84552bd4` ≠ want `90a6535`), i.e. the *successor* head is live, not a stale build. Per `references/live-probing.md` the stamp was re-read at close and the successor head got its own fresh pass below: the probe, hand spot-checks, standing-YELLOW rechecks, parity pass, detector runs and link sweep were all re-executed on `84552bd4` with `verdict MATCH`; every finding in this report names `84552bd4` and build key `2544a6cbf19971cf97258bcc87b3285c`. No deploy was performed by QA.

Data provenance on the deployed sha: `/api/v1/manifest` → build `1.60.1.71619`, key `2544a6cbf19971cf97258bcc87b3285c`, locale `enUS`, hotfix `applied` (`dbcache_sha256 0f6e676bdbc15…`), `export.exported_at` not provided in the manifest; the served build banner and `/api/v1/ask` answers state **Exported 2026-12-23T16:05:06Z** (`exported_at` in the ask payload), forever-db v0.2.0. **Oracle `rules_version = "1.3"`** (`generated_at 2026-12-22T21:13:46.943492+00:00`) — code and v1.3 oracle moved together, per the land card `t_672f2fd7`. `/coverage` states `retrieved 2026-12-23T23:03:09+00:00 · code 84552bd`. Build pins re-verified in `/api/v1/ask` and `/api/v1/items/14047` responses during this sweep.

## 2. Probe + matrix diff vs the previous sweep

`toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3 --json` run **FIRST**, before any hand check. Raw JSON retained: task workspace `probe_raw.json` (start, `90a6535`) and `probe_raw_current.json` (close, `84552bd4`). Exit 1 (expected while any cell is MISSING). Re-run on the drifted head: **0 cell status diffs, 0 evidence-string diffs** across all 100 cells.

**Baseline used: `docs/evidence/QA-GAP-SWEEP-04.md`.** Reason: the card's first choice `QA-GAP-SWEEP-06.md` and fallback `docs/evidence/QA-GAP-SWEEP-05.md` are **not landed** — `ls QA-GAP-SWEEP-*.md` at `84552bd4` yields 01–04 only, `find /home/ian -name 'QA-GAP-SWEEP-0[56].md'` is empty, and `git log --all -- 'QA-GAP-SWEEP-0*.md'` ends at `75b426f qa-gap-sweep-04-report (#152)`. Sweep 04's own matrix (66 OK / 32 N-A / 2 MISSING at `5c17b8d`) is therefore the previous landed sweep report.

Matrix (10 kinds × 10 surfaces = 100 cells): **66 OK, 32 N-A, 2 MISSING** — identical counts and identical per-cell statuses/evidence to sweep 04.

| Cell | Sweep 04 (`5c17b8d`) | Sweep 07 (`84552bd4`) | Note |
|---|---|---|---|
| item.media_model | MISSING | MISSING | unchanged — PARTIAL depth gap carried under docs/evidence/MODEL-VIEWER-BRIEF.md / `t_413a6b35`, not re-filed |
| npc.media_model | MISSING | MISSING | unchanged — same as above |
| every other cell (98) | identical OK / N-A | identical OK / N-A | full cell-level diff: 0 status changes |

**Flip accounting: 0 OK→MISSING (0 regressions), 0 MISSING→OK, 0 N-A changes. Zero cell flips in either direction — an explicit zero-flip result.** No MISSING→OK flip exists to verify against a fix card; none is claimed. The batch's landed fixes are `t_e78212d8` (Slice 1 implementation, PR #172 squash) + `t_672f2fd7` (land+deploy, with the v1.3 oracle swap); neither added a kind×surface cell, which is exactly what the zero-flip matrix shows.

**Drop-sources is not a new kind×surface cell (card item 2, confirmed).** The new section lives on the **existing** `/items/{id}` record page: `/items/14047` 200, `id="sources"` ×1, "Showing first 100 of 750 — full list in JSON (/api/v1/items/14047)", `<details>` ×1 ("Where this came from"). The API adds a `drop_sources` **field on the existing** `/api/v1/items/14047` record endpoint: `availability=available` top-level, `drop_sources.availability=partial`, counts `{designed:750, designed_with_chance:744, recorded_rows:69, recorded_base_sources:66, recorded_items_with_samples:773}`, list lengths `designed 750 / recorded 69 / conflicts 63`, build `1.60.1.71619` key `2544a6cb…`. No new kind, no new surface column: both are depth on an already-OK cell (`item.record`, `item.record_api`).

**Meta-surface note:** `/coverage` (and `/api/v1/coverage`) is a **meta-surface** — a report about the matrix — and is deliberately **not** a kind×surface cell; forcing it into the 10×10 matrix would be a category error. Its own tally (`/api/v1/coverage`, 100 cells) is **68 ok / 32 n-a / 0 missing** with `missing: []` under the *kind-level* `media_model` definition: on-page definition text "Item/NPC records only: at least one record of the kind has an exported model in the sidecar manifest and renders the model section. **Kind-level availability, not a 3-record sample.**" The gap probe uses the 3-record sample and reports 2 MISSING `media_model` cells. That is the **stated 2-definition diff** (FEATURES.md §5C), **not** an OK→MISSING or MISSING→OK matrix flip; no fix card is claimed for it. `/api/v1/coverage` also states build `1.60.1.71619`, `dbcache_status applied`, code `84552bd` on `/coverage`.

### Hand spot-checks of probe OK cells (12 cells, live build `84552bd4`)

| Cell | Hand evidence | Probe evidence |
|---|---|---|
| item.browse | `/items` 50 `href="/items/\d+"` | 50 record links on /items |
| item.record | `/items/6292` 200, non-empty `<h1>` | /items/6292 200 with non-empty <h1> |
| item.media_icon | `/items/6292` 1 `<img src="/icons/…">` | icon markup on /items/6292 |
| item.media_tooltip | `/items/6292` 1 `ttcard` (script/style stripped) | tooltip markup on /items/6292 |
| spell.media_tooltip | `/spells/23490` 1 `ttcard` | tooltip markup on /spells/23490 |
| npc.media_map | `/npcs/246` 6 map-frame/record-map markup hits | map markup on /npcs/246 |
| object.browse | `/objects` 50 record links | 50 record links on /objects |
| reputation.browse | `/reputation` 50 record links | 50 record links on /reputation |
| item_set.browse | `/item-sets` 545 record links | 545 record links on /item-sets |
| dungeon.browse | `/dungeons` 48 record links | 48 record links on /dungeons |
| zone.media_map | `/zones/16610` 6 map markup hits | map markup on /zones/16610 |
| spell.search_tab | `/search?q=thunderfury` 5 `data-f/data-kind="spell"` hits | tab/data-kind for spell on /search |

All 12 match the probe's OK verdicts — **no false-positive OK cells** in the sample.

**Link sweep (walk link targets, not only ritual routes):** 11 walked pages → 382 unique internal `a[href]`. A first pass with 12 threads returned 93×200 and 289×429 — **self-inflicted rate-limiting, a harness artifact, not a product defect** (the public URL applies per-route limiting; `live_gap_probe.py` itself retries 429s). After cooldown, a single-threaded deterministic 30-path spread (10 walked pages, 0.4s pacing, 429 retry) returned **30/30 status 200**, 0 failures. The 289 429s are discarded as probe noise; no link-status finding is filed from them.

## 3. Parity pass — `/reputation` (unannounced, real browser, live build)

Surface chosen because QA-UX-ROUND-38 attacks `/items/{id}` #sources + the `drop_sources` API and does not touch reputation. Player question taken verbatim from the FEATURES.md §5A **query row** "**Reputation** — *\"which faction and what rewards?\"*" (line 382, "Parity needed (partial)"), typed into the hero omnibar with real per-char `keyDown`/`char`/`keyUp` events as a user types it. Build banner on the page: `1.60.1.71619 · Build key 2544a6cbf19971cf97258bcc87b3285c · Code 84552bd · locale enUS · hotfix applied · Exported 2026-12-23T16:05:06Z`.

**Sequence (2 interactions, budget spent):**

1. Typing → hero dropdown `omnibar-listbox-hero`: `ASK | “which faction and what rewards?” | answer ↵ | No matches in this build. | View all search results →`. "No matches in this build." is **accurate** (the full question string matches no record name); question queries correctly get the ASK affordance. **Interaction 1:** click the ASK row → `/ask?q=which%20faction%20and%20what%20rewards%3F`, answer "**No match in build 1.60.1.71619** / **No item or spell matched \"which faction and what rewards?\" in build 1.60.1.71619. Reported, not guessed.**" `GET /api/v1/ask?q=which%20faction%20and%20what%20rewards%3F` → 200 JSON `status=not_found`, `intent=item.fact`, `reason=item_not_found`, `main="No match in build 1.60.1.71619"`, `suggestions=[]`, build 1.60.1.71619 / key 2544a6cb… / `exported_at 2026-12-23T16:05:06Z`. The only reputation link on the answer page is the global nav `Reputation` (`/reputation`), not a contextual answer affordance.
2. **Interaction 2:** follow that nav link → `/reputation` 200, h1 "Reputation", "**Factions 253 / Quests 2,644**" and "253 factions in the client export; 2,644 quests carry a reputation-reward list in the Oracle synthesis." Drawer: "Reputation rewards: Oracle synthesis `quests.reputation_rewards`, chosen layer `world:questie` (build 1.60.1.69893), **rules version 1.3**". This is a browse/filter hub (Search factions, Parent faction ID, At least this many rep quests, Sort, Per page), not an answer to "which faction and what rewards?"; a player must still pick a faction and interpret rep-quest counts.

**Player-voice rant (character):** *"Twenty years of Wowhead muscle memory and I type one plain question about factions and the thing shrugs 'No item or spell matched'. It's got 253 factions and 2,644 reward quests sitting right there — one nav click away — but the bar pretends the question is an item lookup. Reported, not guessed my arse; report me the faction. Don't make me open a second tab to verify what your own hub knows."*

### Pragmatism filter (break character)

- **RED:** none. No claimed-live surface is broken; the answer is honest, non-misleading and build-pinned; the hub, `/factions/{id}` and `/api/v1/factions/{id}` all return 200 with data (`/api/v1/factions/1` → `availability=available`, `missing=[]`, `gaps=[]`, build 1.60.1.71619).
- **GAP-YELLOW-1 (new): `GAP-SWEEP-07-YELLOW-1` — no ask intent for the FEATURES.md §5A reputation query row.** Repro: hero omnibar → type *"which faction and what rewards?"* → click ASK → (interaction 2) nav Reputation. Expected: an ask intent or a contextual path that resolves the faction/reward question in ≤2 interactions. Actual: `intent=item.fact`, `reason=item_not_found`, honest "No match in build 1.60.1.71619" dead end, then a browse hub. Code-verified at `84552bd`: `git show 84552bd:toolkit/notthott/ask.py` has `npc.rare` (line 1729) and `dungeon.level` (line 2042, "GAP-SWEEP-04-YELLOW-1") but **no reputation/faction intent** (only `FactionGroupMask` column reads in zone queries). Same class as sweep 04's ask-engine dead end, distinct intent. Classified **GAP-YELLOW (missing depth vs the competitor parity note), not GAP-RED**: FEATURES.md §4 Reputation row reads "**live: hub + record + quest-page rep rendering (R1–R3 done); R4 spec-freeze pending**" and §5A "Parity needed (partial)" with honest limit "**No rewards-at-standing table**" — the ask engine never claimed this intent live. Not re-filing a carded §4 finding: the §4 row has no ask-intent card id; R4 is a spec-freeze, not an intent card. Filed for triage only (report-only round, no cards).
- **Not re-filed (cite, not re-file):** dungeon depth `t_8ad85a71`; `media_model` PARTIAL `t_413a6b35`; rewards-at-standing absence (FEATURES.md §5A honest limit); `item_not_found` honesty itself is a deliberate gap-registry entry (`status=accepted`).
- **WHITE (grumble, discarded):** "253 factions" hub index shows rep-quest counts but no reward names per row; cosmetic list-depth, one muted span per row would save a click. Zero WHITE items would be a signal; here grumbling is separated from the real intent gap.
- **GREEN (idea, no ticket):** a contextual "Browse reputation →" affordance rendered on `item.fact` not-found answers whose query contains faction/reward words would turn the honest dead end into a 1-click path to the hub. Feature idea, not a defect.

## 4. Standing YELLOW live states on the deployed sha (v1.3 oracle swap)

The land card swapped the :8123 `--oracle` unit to `oracle-v1.3-2026-12-23.sqlite`. Rare-layer and zone-level surfaces read that same DB, so they were re-measured for an **honest-unavailable regression**, not assumed healthy. Evidence below is on `84552bd4` (build key `2544a6cbf19971cf97258bcc87b3285c`):

| Standing item | Live state on deployed sha | Evidence |
|---|---|---|
| Oracle version | **v1.3 live** | `/api/v1/manifest` `oracle.rules_version="1.3"`; `/reputation` drawer "rules version 1.3"; served unit dropin points at `oracle-v1.3-2026-12-23.sqlite` |
| Rare-layer (sweep 01 GAP-YELLOW-3, rare slices 1–3) | **No honest-unavailable regression** | `/zones/12` "Rare (ForeverDB) **5 listed / 5 drawn / 0 no-spawn**" (43 pins: 5 rare NPCs); `/zones/44` "**8 listed / 8 drawn / 0 no-spawn**"; `/npcs/2671` "rarenpc annotation · layer community:foreverdb · build 1.60.1.71619 · status available"; `GET /api/v1/ask?q=rare mobs in Elwynn` → `intent=npc.rare`, `status=answered`, "5 listed rare NPCs in Elwynn Forest", provenance commit `c739c0ab`, "annotation, not client data" |
| Zone-level surfaces (FEATURES.md §5A Zones/area) | **No honest-unavailable regression** | `GET /api/v1/ask?q=what is zone 44 and what is in it?` → `intent=area`, "36 quests in Redridge Mountains", gaps `giver_not_recorded (4), side_not_recorded (36)`; `what can I do at 24 in Redridge?` → "11 quests … level 24 ±2"; `/zones/12`, `/zones/44` map markup present (6 hits each); `/api/v1/coverage` 68 ok / 32 n-a, `missing=[]` |
| GAP-SWEEP-04-YELLOW-1 (ask-engine dungeon-question dead end) | **FIXED on the deployed sha** | `GET /api/v1/ask?q=what level should I be for Uldaman?` → `intent=dungeon.level`, `status=answered`, "Level 41–51, 5 players"; `/dungeons/70` "Level range 41–51 · Group size 5 players". Fix card `t_fbb7da02` via land `t_62e35d1b`; QA-UX-ROUND-35 GREEN re-attack. `ask.py:2042` comments the origin |
| GAP-SWEEP-03-YELLOW-1 (`text-overflow` on `/models/coverage` at 390) | **Still fixed** | `impeccable detect /models/coverage --json --viewport 390x844` → `[]`, exit 0 |
| GAP-SWEEP-02-YELLOW-1 (tooling: `check-sha.sh` does not resolve abbreviated sha) | **Still open (tooling, not a site defect)** | This round `check-sha.sh 90a6535` → `verdict MISMATCH` on a literally-comparable string; full-sha invocation → MATCH. Unaffected by the v1.3 DB swap; workaround (full 64-hex) used throughout |
| `media_model` PARTIAL (2 MISSING cells) | **Unchanged, carried** | Probe `item.media_model` / `npc.media_model` MISSING on both `90a6535` and `84552bd4`; stage-2 depth gap under docs/evidence/MODEL-VIEWER-BRIEF.md / `t_413a6b35`. Driven by the client model sidecar, not the oracle DB — no v1.3-related change claimed |

No standing YELLOW was converted into a "fixed" claim without a measured answer on `84552bd4`; no honest-unavailable regression was found on the rare-layer or zone-level surfaces.

## 5. Detector baseline diff

`impeccable detect --json`, TMPDIR `/tmp/imp-tmp`, launcher executable, at **1440×900** and **390×844** on the 5 pages this round touched (`/reputation`, `/ask?q=which%20faction%20and%20what%20rewards%3F`, `/items/14047`, `/coverage`, `/zones/12`) = 10 page×viewport runs on `84552bd4`, plus a control `/items/6292` at 1440.

- **11/11 runs exit 0 (clean gate).** 9 runs returned `[]` (0 findings).
- **2 runs** (`/items/14047` at both widths) returned one `flat-type-hierarchy` **advisory** (`severity: advisory`, `advisory: true`, `selector: body`): "Role sizes: body 13.5px, h3 15px, h1 15.5px, h2 16px (largest adjacent step 1.11:1; target 1.25:1; weight separates headings from body text)". **Control** `/items/6292` (item record with no drop-sources section) returns the same advisory class (body 13.5px, h1 15.5px, h2 16px; 1.15:1) → page-class body typography, not introduced by Slice 1. Standing baseline 2026-12-22 on `b93354e` already carries a `flat-type-hierarchy` advisory (on `/spells/87` at 1440); sweep 04 was clean 6/6 on its own URLs. **Triaged: known advisory class, no new finding, no ticket** — advisory severity, exit 0, reproduced on a control page.
- No `body-text-viewport-edge` finding on any of the 5 pages at 390 (the standing 2026-12-22 390 footer advisory does not reproduce on these routes).
- A first attempt at detector re-runs got HTTP 429 error pages while the rate limiter was active; those runs were discarded and repeated after cooldown with pacing. Findings above are from the clean repeat.

## 6. Verdict

**PASS** — deploy-SHA gate MATCH (start on card target `90a6535978940a380ffa151c42e41f5d86e401354ba0bf07d94ff126d611a513`; mid-run docs-only drift to `84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562` re-gated MATCH and fully re-probed; build 1.60.1.71619, key `2544a6cbf19971cf97258bcc87b3285c`, exported 2026-12-23T16:05:06Z, oracle rules v1.3). Probe run first: **66 OK / 32 N-A / 2 MISSING** vs baseline `docs/evidence/QA-GAP-SWEEP-04.md`, **zero cell flips** in either direction (0 regressions, no MISSING→OK flip claims, no fix-card verification claims); drop-sources is a section/field on existing `/items/{id}` + `/api/v1/items/{id}`, so no new kind×surface cell; `/coverage` is a meta-surface outside the matrix and its 68/32 vs 66/32/2 tally is a stated definition diff, not a flip. 12 hand spot-checks match the probe; gentle link sweep 30/30 200 (the 289 429s were self-inflicted probe noise). Parity pass on `/reputation`: **1 new GAP-YELLOW** (`GAP-SWEEP-07-YELLOW-1`, no ask intent for the §5A reputation query row; dead end in ≤2 interactions, honest answer, hub + records live and working). Standing YELLOWs: v1.3 oracle live, **no** rare-layer/zone-level honest-unavailable regression, GAP-SWEEP-04-YELLOW-1 fixed on this sha, GAP-SWEEP-03-YELLOW-1 still fixed, GAP-SWEEP-02-YELLOW-1 tooling still open, `media_model` PARTIAL unchanged. Detector: 11/11 exit 0; 2 known `flat-type-hierarchy` advisories triaged with a control.

Findings this round: **0 RED, 0 GAP-RED, 1 GAP-YELLOW** (`GAP-SWEEP-07-YELLOW-1`). Standing gaps carried, not re-filed: `media_model` PARTIAL (`t_413a6b35`), dungeon depth (`t_8ad85a71`), rewards-at-standing absence (FEATURES.md §5A), ask-short-sha tooling `check-sha.sh`.

---

## Triage

_Placeholder — adjudicated by the orchestrator (appended later). Earlier sweeps' verdicts are dated evidence records and were not edited._

---

## Triage footer (orchestrator, 2026-12-23)

_Adjudicated by the orchestrator (`t_32882979`, 2026-12-23). The dated verdict above is unchanged;
this footer is append-only._

**Verdict recorded: PASS — accepted.** Deploy-SHA gate MATCH on the authoritative successor head
`84552bd41651041a76fde189409778452c635dc710a1cac7a68200f234738562` (build 1.60.1.71619, key 2544a6cb…,
enUS, exported 2026-12-23T16:05:06Z, oracle rules v1.3). The mid-run `90a6535`→`84552bd` move was
docs-only PR #173 cadence, not drift; the sweep was fully re-probed on the successor head with MATCH.

**Flip accounting (card-body rule "every MISSING→OK flip names its fix card"): ZERO flips** — 66 OK /
32 N-A / 2 MISSING vs baseline docs/evidence/QA-GAP-SWEEP-04.md, 0 OK→MISSING regressions, 0 MISSING→OK flips.
**Therefore there is no MISSING→OK flip to name a fix card for.** The batch candidates `t_e78212d8`
(Slice 1 impl) + `t_672f2fd7` (land+deploy, PR #172) added no kind×surface cell — drop sources is a
section/field on existing `/items/{id}` + API, and `/coverage` is a meta-surface outside the matrix,
both stated explicitly in the report rather than forced into a cell.

Adjudication of every finding:

- **GAP-SWEEP-07-YELLOW-1** (no ask intent for the FEATURES.md §5A reputation query row; dead end in
  ≤2 interactions on `/reputation`, honest not_found answer, hub + records live): **ACCEPTED AS
  NOT-A-FAILURE / carried, not a new defect.** The §5A line 382 "Reputation" row is already
  "Parity needed (partial)" with an un-ruled model-conflict owner question; an ask intent for it is a
  feature-lane decision, not a QA regression, and honesty is preserved (no invented mapping). No fix
  card cut for it; recorded here so it is not re-filed as a RED next round.
- **GAP-SWEEP-04-YELLOW-1**: FIXED on the deployed sha (dungeon.level intent), already carded
  `t_fbb7da02` / `t_62e35d1b`; QA-UX-ROUND-35 GREEN re-attack.
- **GAP-SWEEP-03-YELLOW-1**: still fixed (`t_946d8b5a` / `t_b0fbe287`).
- **GAP-SWEEP-02-YELLOW-1** (check-sha short-sha tooling): still open, tooling not a site defect —
  carried, full 64-hex workaround used throughout; not re-filed.
- **`media_model` PARTIAL (2 MISSING cells)**: unchanged, carried under `t_413a6b35` /
  docs/evidence/MODEL-VIEWER-BRIEF.md; not re-filed.
- **v1.3 oracle swap standing YELLOWs**: rare-layer + zone-level no honest-unavailable regression on
  the deployed sha; no fix cards needed.
- **Detector (2 flat-type-hierarchy advisories)**: known accepted advisory class triaged with the
  `/items/6292` control; no ticket.

**Verdict consequences:** 0 RED / 0 GAP-RED, so no rollback, no fix chain from this sweep. The
drop-sources REFUSED RED comes from the sibling QA-UX-ROUND-38 (`t_ebbaf317`), adjudicated in its
own §Triage footer and handled by fix card `t_1f3416a1` → land `t_d40ea4a5` → QA-UX-ROUND-40
(`t_f2d42295`) → triage (`t_a4f16ff8`). Deploy gate at triage time: check-sha MATCH, public URL 200.
