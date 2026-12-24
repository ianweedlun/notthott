# QA ROUND 09 — re-attack on QA-07 RED/YELLOW fixes (live URL via proxy)

```
QA ROUND 09 — re-attack QA-07 RED/YELLOW fixes (live typed world-layer pages via proxy)
deployed_sha   650981df1091c5d266a7d87da5483018fe90bf436fdddd1d814f630d155d967e        (deploy.commit)
target_sha     650981df1091c5d266a7d87da5483018fe90bf436fdddd1d814f630d155d967e        (card t_39dae0b6 / PR #33)
manifest_code  650981df1091c5d266a7d87da5483018fe90bf436fdddd1d814f630d155d967e
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

- **Round:** 09 — re-attack on t_2f87f8f2 (fixes approved as 659c23d, landed as 650981d by t_523fedae)
- **Date:** 2026-12-22, ~18:00–18:20 EST
- **Reviewer:** adversarial QA lead, skill `notthott-qa`; `origin/main` = `650981d` at round end
- **Target under test:** `https://notthott.weedlun.me` (openresty proxy → systemd `notthott-serve.service` :8123; `/quests/6` byte-identical proxy vs origin, sha256 `6cd5ca86…`)
- **Data provenance:** client export `1.60.1.71542`, build key `8974db196b2e67b4609f41ce1a88f552`, enUS; hotfix `applied` `dbcache_sha256 5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`; exported `2026-12-22T01:34:11Z` (per-record `exported_at`; manifest `export.exported_at` is null by design); tool `forever-db v0.2.0`; world layer `world:questie`, source commit `5a68449a377a079b5266ded5ce8bcc132586de17`, target build `1.60.1.69893`, retrieved `2026-12-22T19:22:47Z`, pin mismatch noted honestly.
- **Method:** live URL only; `curl` HTML/API fetches, real Chromium via CDP at 1440×900 and 390×844 (viewport re-applied after every navigation), DOM geometry + computed-style probes, reading-path text walker that skips closed `<details>` and hidden elements, console error/rejection hooks, screenshots. Artifacts: this workspace's `art/` (`probe.json`, `rewards_check.json`, `smoke.json`, `09_*.png`, fetched HTML/API snapshots).
- **Checks run:** 14 pages × 2 widths browser page-loads (28), 14 HTML + 14 API records, 10 reward-count page-loads, 5 regression surfaces × 2 widths, 68 visible Guide anchors measured.

---

## Gate

`/home/ian/notthott-serve/check-sha.sh 650981d…` exit 0 — **MATCH**; header above. `deploy.commit` = `650981d…`; `/api/v1/manifest` `code.sha` = `650981d…` (= short `650981d` shown in the header Details drawer, SSR + live); live HTTP 200. `origin/main` = `650981d`.

`/api/v1/manifest` `layers` now `{client: available, api: available, world: available, derived: available}` (world no longer `not_wired`).

---

## QA-07 RED re-attack (all named repro pages, 1440 and 390)

Pages checked in browser at both widths: quests 5, 6, 45, 2, 16, 247, 28, 8867, 9332, 349; npcs 3, 1; objects 2739, 38.

### RED-07-1 — `.pin-note` hidden from the default reading path — **DEAD / PASS**
- On all 14 pages × 2 widths: exactly one `<details>` (the "Where this came from" disclosure), **0 open**; `.pin-note` is inside that closed `<details>` (`inClosedDetails=true`), `checkVisibility({checkOpacity:true,checkVisibilityCSS:true}) === false`.
- Reading-path text walker finds **0** occurrences of "World layer: QuestieDB Forever targets build" on all pages; `.record-provenance` footer gone.
- The build pin is a `build pin` row inside the disclosure, and the header Details drawer still carries Build banner / Build key / Code. Evidence: `09_quests6_bottom_1440.png`, `09_npc1_spawns_missing_1440.png`, `probe.json` (`pins`, `detailsCount=1`, `openDetails=0`).

### RED-07-2 — no raw numeric IDs in the reading path — **PASS**
- Reading-path text (closed disclosures excluded) has **0** matches for `faction <N>`, `Item <N>`, `in zone <N>`, `zone page for zone <N>` on all 14 pages × 2 widths; HTML outside `<details>` matches **0** on all 14.
- Names resolved everywhere named in the card:
  - Reputation: quests 5 `Ironforge (faction ID 47)… Stormwind (faction ID 72)… Alliance (faction ID 469)`; 6 `Stormwind (faction ID 72): 75`; 45 `Stormwind (faction ID 72): 50`; 2 `Horde…Darkspear Trolls`; 16 none recorded; 247 `Horde (67)…Thunder Bluff (81)`; 28/8867 `Cenarion Circle (faction ID 609)`.
  - Source item: quest 2 `Sharptalon's Claw` (linked), quest 9332 `Flame of Darnassus` (linked) — API adds `source_item {id,name}`.
  - Required source items: quest 28 `Shrine Bauble`; quest 8867 the six named rockets/clusters — API adds `required_source_items_named`.
  - Spawns: npcs/3 `9 spawn points in Duskwood (ID 10)`; objects/2739 `1 spawn points in Teldrassil (ID 141)`; npcs/1 & objects/38 still honestly `not available — … records no spawn points.`
  - Guide: `zone page for Northshire Valley (ID 9)` / `Duskwood (ID 10)`; reputation names instead of `faction 72`.
- Retained `Name (ID N)` / `Name (faction ID N)` form is the fix-card's explicitly allowed explained pattern (QA-07 WHITE-1); no bare numeric IDs remain. API raw fields retained alongside the named fields (contract intact, e.g. `reputation_reward` + `reputation_reward_named`).

### RED-07-3 — rewards once, true caveat, Guide pointer + provenance — **DEAD / PASS**
- `/quests/6`: `Layered Tunic`, `Ensign Cloak`, `Tapered Pants` each appear **exactly 1×** in the reading path (1440 & 390); no `Linked items` row; no "does not distinguish" text anywhere; one typed `Rewards` block in Details with the true QuestieDB caveat.
- Guide & checklist `Rewards` is a pointer, not a re-list: `Rewards are listed once, in the Details section above. Reward items are typed links derived from QuestieDB (world:questie quest_rewards), not from the client export.`; **0** `×N` occurrences in reading path or guide.
- Same on quests 16 (`Shiny Red Apple` 1×), 9332 (5 rewards listed once), 8867 (`Lunar Festival Invitation` 1×; the six rocket names are only in Related quest items / Required source items, not rewards).
- Provenance: `guide.rewards` in HTML drawer and API = `layer world:questie · build 1.60.1.69893 · Reward items are typed links derived from QuestieDB…`; API `provenance.rewards.caveat` intact. (Quest 2 has no typed rewards: Details says `none recorded in the world layer`; guide shows the same pointer/caveat — true for the layer.)
- Evidence: `09_quests6_guide_1440.png`, `09_quests6_guide_390.png`, `rewards_check.json`.

### RED-07-4 — every Guide & checklist link ≥24px at 1440 and 390 — **PASS**
- Measured every visible `#guide a` across all 28 page-loads (68 anchors): **0** failures; minimum height **28.8px**, minimum width **50.7px**; computed `display: inline-flex; min-height: 24px; padding: 2px 4px`.
- Worst three (by size): `Jitters` **50.7×28.8** on `/quests/5` (both widths), `Tajarri` **51.6×28.8** on `/quests/28`, `Chef Grual` **85.4×28.8** on `/quests/5`. Largest guide links on quest 6: `Show on map` 105.8×28.8, `Brotherhood of Thieves` 174×28.8.
- Broader gate: all visible anchors on the 14 pages (including Details-grid links) are ≥24px in both dimensions — **0** failures at both widths. Evidence: `probe.json` (`guideAnchors`, `badGuide=[]`, `badAll=0`), `09_quests6_guide_390.png`.

---

## QA-07 YELLOW re-attack

| Item | Result | Evidence |
|---|---|---|
| YELLOW-07-1 manifest `layers.world` no longer `not_wired` | **PASS** | `/api/v1/manifest` → `layers {client: available, api: available, world: available, derived: available}`. (New residual inconsistency on `api` — see YELLOW-09-1 below.) |
| YELLOW-07-2 `breadcrumb` label map | **PASS** | `/quests/8867`: `Leads to: The Lunar Festival (ID 8870)` … `(ID 8875)`, then `Next in chain: Valadar Starsong`; `/quests/349`: `Parent quest: Stranglethorn Fever (ID 348)`. API relation types unchanged. Known pre-existing caveat: 3 other relation types (`breadcrumb_for`, `available_starting_with`, `available_until_completed`) still fall back to "Related quest" (not named in QA-07; noted, not a blocker). |
| YELLOW-07-3 spawns provenance build recorded | **PASS** | API `provenance.spawns.build = 1.60.1.69893` on npcs/3 and objects/2739; HTML drawer `spawns | derived: world:questie npcs.spawns JSON … · layer derived · build 1.60.1.69893 · status available`. |

---

## Regression smoke on untouched surfaces (1440 and 390)

| Surface | HTTP | Rendered | Console | Notes |
|---|---|---|---|---|
| `/` home | 200 | `Notthott — ask the Forever reference` / `Don't search. Ask.`, omnibar + suggestions | 0 errors | 0 overflow, min font 12, 0 bad anchors, both widths |
| `/search?q=Jitters` | 200 | `4 results`, Quests 2 of 2 (`Jitters' Growling Gut` #5, `Return to Jitters` #240), NPC 1, Item 1; links `/quests/5`, `/quests/240` | 0 errors | 0 overflow, 0 bad anchors, both widths; `09_smoke_search_q_Jitters_1440.png` |
| `/ask` | 200 | `Ask — Notthott`, form inputs present | 0 errors | 0 overflow, 0 bad anchors, both widths |
| `/zones/44` | 200 | `Redridge Mountains`, 5 quest links, map schematic + pin legend; `zone 44 — Notthott` | 0 errors | Page reaches scrollW==clientW (375 @390, 1425 @1440) and 0 bad anchors outside map pins. Pre-existing Maps v0 map layer: 32 tiny pin anchors (6.9px @1440 / 2.7px @390) and 40 clipped overflow elements @390; 0.2px SVG label text @1440. **Not touched by 650981d** (diff is 10 QA-07 files; no zones/embed diffs) → observation, not a regression. |
| `/embed` | 200 | `Embeddable tooltips`, code sample, kinds table | 0 errors | 0 overflow @1440, 1 overflow element @390 (code block/table in-page), 3/2 doc links 16px tall — pre-existing static doc styling, untouched; not a regression. |

Other gates unchanged on the 14 quest/NPC/object pages: 0 console errors, 0 horizontal overflow (`clientW == scrollW`, 1425/1425 and 375/375), min computed font **12px**, 0 absolute `href`/`src` URLs (14 pages + zones/44), proxy byte-identical (`/quests/6` sha256 `6cd5ca86…`).

---

## Tickets (against deployed `650981df1091c5d266a7d87da5483018fe90bf436fdddd1d814f630d155d967e`)

### YELLOW-09-1 — manifest `layers.api = "available"` vs record `layers.api = "not_wired"` (cross-surface disagreement)
- **Repro:** `curl -s https://notthott.weedlun.me/api/v1/manifest` → `layers.api = "available"`; `curl -s https://notthott.weedlun.me/api/v1/quests/5` (also `/npcs/3`, `/objects/2739`) → `layers.api = "not_wired"`.
- **Expected:** manifest and record `layers` agree on each key (QA-07 YELLOW-07-1's own suggested contract test: "manifest layers agree with a record's `layers`").
- **Actual:** the fix updated `manifest.build_manifest(api_available=True)` in the server (`server.py:3454`) but `schema.LAYER_STATUS` (`schema.py:18`) still emits `api: not_wired` on every record; the two surfaces now contradict each other on `api` (they agreed before the fix, both `not_wired`).
- **Severity:** YELLOW — provenance metadata, no reading-path impact; non-blocking. Pick one meaning for the `api` key (site API wiring vs upstream Blizzard-API data layer) and align both, or document the difference in `openapi.yaml`.
- **Evidence:** `art/api_quests_5.json`, `art/api_npcs_3.json`, `art/api_objects_2739.json`, live `/api/v1/manifest`.

### YELLOW-09-2 (out of scope / pre-existing, not a regression) — `/zones/44` map-pin anchors below 24px and `/embed` doc links 16px
- **Repro:** real Chromium at 1440 and 390: `/zones/44` has 32 visible pin anchors 6.9×6.9px @1440 and 2.7×2.7px @390 (map overlay from Maps v0, PR #31) plus 40 clipped overflow elements @390 (page scrollW still == clientW); `/embed` has 3/2 prose links 16px tall.
- **Note:** these files/surfaces are untouched by 650981d (10-file diff is quest/NPC/object manifest fixes + tests); no QA-07 gate covered them. Recorded for a future maps/embed QA round, not a blocker for this re-attack.

---

## Verdict line

**PASS — all four QA-07 REDs are dead on deployed `650981df1091c5d266a7d87da5483018fe90bf436fdddd1d814f630d155d967e` (gate MATCH):**
1. RED-07-1: `.pin-note` inside the closed "Where this came from" disclosure on all 14 pages × 2 widths, `checkVisibility=false`, absent from reading text.
2. RED-07-2: zero bare `faction N` / `Item N` / `in zone N` / `zone page for zone N` in the reading path (HTML + named API fields); only the allowed `Name (ID N)` explained pattern remains.
3. RED-07-3: one rewards block per quest page; no `Linked items` row / false caveat; Guide pointer + QuestieDB caveat; no `×1`; `guide.rewards` provenance carries build `1.60.1.69893` + caveat.
4. RED-07-4: every Guide & checklist link ≥24px at 1440 and 390 (68 anchors measured, min 28.8px tall / 50.7px wide; worst three named in the section above).
- YELLOW-07-1/2/3 all fixed; one new non-blocking YELLOW-09-1 (`layers.api` disagreement between manifest and records) and one out-of-scope observation (YELLOW-09-2). Regression smoke on home/search/ask/zones/embed passed (0 console errors, relative URLs, proxy byte-identical).
