# QA-UX-ROUND-37 — adversarial QA re-attack on /zones/{id} level ranges + API parity (Z2 land)

Date: 2026-12-24. New dated report; historical QA reports are dated evidence records and were not edited.
Card `t_28734a04`, parent Z2 land+deploy `t_9ecbc90f` (wave PR #235, squash `1ada8162`).
Skills loaded: `notthott`, `adversarial-ux-test`, `impeccable`.
Player-voice attack, then the mandatory pragmatism filter in §10. Findings-only; fixes routed as child issues (§9).

## 0. Deploy-SHA gate (hard gate #1, first action — and re-read at close)

```
$ /home/ian/notthott-serve/check-sha.sh 1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
deployed_sha   1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
target_sha     1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
manifest_code  1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Full 64-hex, exit 0. **Re-read at close, after all probes: still MATCH, no drift** — every
finding below is pinned to exactly this code+data state.

**Data provenance recorded for this round:** build `1.60.1.71619`, build key
`2544a6cbf19971cf97258bcc87b3285c`, locale `enUS`, hotfix `applied` (DBCache sha256
`0f6e676bdbc1…`), exported `2026-12-23T16:05:06Z`, tool `forever-db v0.2.0`,
oracle **rules v1.4** (`generated_at 2026-12-23T00:00:00+00:00`, served manifest and
oracle DB `oracle_meta` agree), data release v2026.12.3. A served rules-v1.3 DB with
Z2 code would be a RED; it is not the case here.

## 1. Oracle layer read directly (build-pinned cross-check)

Read `/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite` read-only and compared to
both the page and the API:

| area | oracle `min–max` | method | API `level_range` | page line | match |
|---|---|---|---|---|---|
| 12 Elwynn Forest | 1–10 | anchor_wiki | 1–10 | "Levels 1–10 · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)" | ✓ |
| 16593 | 3–12 | anchor_client | 3–12 | client AreaTable.ExplorationLevel min/max over subzones (build 1.60.1.71542) | ✓ |
| 1519 | 18–60 | derived_quest_levels (p15–p85, n=94) | 18–60 | "derived — 94 quests in this zone (p15–p85)" | ✓ |
| 19 Zul'Gurub | 40–40 | derived_client_exploration (min–max, n=1) | 40 | "Level 40 · derived — client ExplorationLevel across 1 subarea (min–max, n=1)" | ✓ |
| 21 Kul Tiras | absent | — | null + gap `zone_level_not_derivable` | honest not-derivable line | ✓ |
| 44 Redridge | 15–25 | anchor_wiki | 15–25 | "Levels 15–25" | ✓ |

Coverage counters: `zone_levels_rows 826`, `zone_levels_areas_covered "826/1421"`,
`zone_levels_not_derivable 595`, `zone_levels_world_content_covered "131/131"` — the page's
"826 of 1,421 areas have a derived range" figures read straight from these counters.
Ledger by method: 2 anchor_client, 40 anchor_wiki, 706 derived_client_exploration,
12 derived_npc_levels, 66 derived_quest_levels (sum 826 ✓).
Provenance pins in the drawer verified against the DB: zone 1/12 rows carry
`retrieved_at 2026-12-22`, `source_commit 109698d4c5ec…`, `source_build 1.60.1.71542`;
the drawer prints "rules v1.4 · … · live served build 1.60.1.71619 **(build gap)** ·
retrieved … · commit 109698d4c5ec" — the build-gap pin is honest and matches
source_build ≠ served build. Zone 1519 (no source_build, derived row) prints no
source-build pin and no build-gap pin — correct, nothing invented.

## 2. Page ↔ API parity sweep (class probe, 5 methods × 2 samples + honest states)

18 zone ids probed live (page + `/api/v1/zones/{id}` each): all 5 methods ×2
(12, 44, 16591, 16593, 19, 24, 209, 491, 1519, 9, 1377, 3429, 16985, 17847), honest
not-derivable ×4 (21, 2, 13, 26), out-of-client ×1 (1585), edges (below).

- **14/14 available zones: page line min–max == API `level_range.min/max`** across all
  five methods, singular/plural rendering ("Level 40" / "Levels 18–60"), formula detail
  (p15–p85 / p20–p80 / min–max / anchor) rendered per method. Zero mismatches.
- API `level_range` object carries exactly the 14 required OpenAPI `ZoneLevelRange`
  fields (`additionalProperties: false` honored), `status: "available"`,
  `rules_version: "1.4"`.
- Honest states 21/2/13/26: page renders "No level range can be derived for this zone —
  it has no client exploration level, quests or NPCs (826 of 1,421 areas have a derived
  range; rules v1.4, live build 1.60.1.71619)." — coverage counts + pins present, no fake
  range. API for 21: `availability: partial`, `missing: [uimap_id, level_range]`,
  `gaps: [no_uimap_assignment, zone_level_not_derivable]` — empty ≠ missing distinguished.

**Hard-coded-claim corpus check** (the not-derivable line hard-codes "no … quests or
NPCs"): world layer has quests in 126 distinct zones and NPCs in 80 — **0** of the quest
zones and **0** of the in-client NPC zones lack an oracle row. The only NPC-bearing zones
without an oracle row are 1585/10073/10074, which are absent from the client AreaTable
and take the `area_not_in_client_table` path (no level block rendered at all). The
hard-coded claim holds corpus-wide on this build.

Corpus fact worth keeping: **every AreaTable area with a UiMapAssignment has an oracle
row** (join = 0 misses), so `not_derivable` is currently reachable only on the no_uimap
path; the ok-state not-derivable branch is defensive-only today.

## 3. Edge / malformed probes

| input | page | API | note |
|---|---|---|---|
| 999999 | 404 | 404 | consistent |
| `abc` | 400 | 400 | consistent |
| 26-digit number | 400 | 400 | out-of-sqlite-range guard fires on both |
| NUL in path (`12%00`) | 400 (frontier) | 400 | rejected upstream |
| `-1` | 200 quest_sort state ("Epic" sort category, honest prose) | 400 invalid_id | documented: OpenAPI `zoneId minimum: 1`; page's quest_sort handling is the pre-existing 1585-class precedent |
| `0` | 200 `area_not_in_client_table` explicit state | 400 invalid_id | same documented split |
| `12/` (trailing slash) | 200 zone 12 | 200 | tolerated, no dup content penalty observed |
| 1585 (in world, not in client) | 200 explicit `area_not_in_client_table` state | 404 with structured `not_available` record (`zone_not_found`) | documented divergence: OpenAPI "Unknown IDs return HTTP 404 with an explicit not_available record"; the page's 200-explicit-state is its own precedent. Not a Z2 defect; noted as observation |

No injection surface found: `_esc(..., quote=True)` on every interpolated value; zone
names with apostrophes (15 in AreaTable, e.g. Zul'Gurub) render `&#x27;`-escaped in
the level-range path; raw `'` appears only in element text and inside double-quoted
attributes, both safe. Oracle attribution/label/conflict values contain 0 HTML-special
chars on this build.

## 4. Conflicts rendering (provenance drawer)

Zone 1 (Dun Morogh): oracle `oracle_conflicts kind='zone_level'` has exactly 3 rows
(client 5–11, quest 5–33, NPC 5–15) — drawer prints "Conflicts (3)" with all three,
en-dash normalized, build tags per row. Zone 1519: 2 conflict rows in DB — drawer
prints "Conflicts (2)" (client 10–10, NPC 15–50). Layer-label mapping correct.
**Gap**: these conflict rows are page-only — the API `level_range` object does not
carry them (contract-documented omission, `ZoneLevelRange.additionalProperties: false`,
no `conflicts` key in openapi.yaml). Filed as YELLOW-1.

## 5. Ask-surface parity (player-voice)

- `/ask?q=what+level+is+Redridge+Mountains` → status `not_found`, intent **`item.fact`**,
  reason `item_not_found`, "No item or spell matched … Reported, not guessed." — honest,
  but the intent router files a *zone* question under item.fact; no zone-level ask intent
  exists even though the oracle now has the data. Filed as GREEN-2.
- `/ask?q=what+level+should+I+be+for+Stranglethorn+Vale` → intent `dungeon.level`,
  reason `dungeon_not_found`, "No such dungeon: Stranglethorn Vale" — honest and correct
  (STV is not a dungeon).
- `/ask "what level should I be for Uldaman?"` gate row unchanged (157/157, in density §7).

## 6. Detector + density + mobile + click-through

- **Impeccable detector 4.13.20 (detect, live URLs): 0 findings on /zones/44 and
  /zones/12 at 1440x900 AND 390x844** (4 scans, all exit 0). Harness note: detector
  needs `TMPDIR=/tmp` on this box — under the scratch TMPDIR Chrome cannot create its
  profile SingletonLock (probe-side artifact, not a site issue).
- **Density: `toolkit/scripts/density_budget.py --base https://notthott.weedlun.me`
  (budget file at the deployed sha — checkout == origin/main == `1ada8162`, verified):
  exit 0, 0 breaches, 11/11 gated routes exact.** `/zones/44`: reading 567/800,
  map labels 541/600 (the ruled 600 cap), dom 1108. Observation (no ticket): the
  budget file's `/zones/44` `now` record says reading 1002 — a stale S0-era record;
  the *gate* (800/600) is what binds and it passes with margin. Successor rounds
  re-measure, don't trust that `now`.
- **Mobile 390×844** (real Chromium, `mobile=False` fixed-width override):
  `documentElement.scrollWidth == clientWidth` (375), zero page-level horizontal
  overflow; the wide `.zone-pin-table` sits inside its contained scroll wrapper
  (92 elements past viewport right, all inside the scroll container — page does not
  scroll sideways). Zone-level line renders fully at 390.
- **Click-through**: /zones/44 → real DOM `.click()` on a quest link →
  `/quests/19` (Tharil'zun) renders → `history.back()` → /zones/44. PASS.
- **Broken images: 0** on /zones/44 (all `img.complete && naturalWidth>0`).
- **Link sweep**: 170 unique internal `a[href]` collected from 6 walked zone pages
  (44, 12, 21, 2, 1585, 16591) → all reachable. First pass showed 122 "failures" —
  all HTTP 429 from my own 8-thread burst against the site's rate limiter
  (harness artifact, `references/live-probing.md` class); sequential re-run at
  2.5–6 s spacing: 170/170 → 200. **Zero dead internal links.**

## 7. Player-voice pass (persona: twenty-year Wowhead veteran, six tabs open)

Grudging good: the level line is the first thing on the page and it reads like a
player line — "Levels 15–25 · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)".
The "Every range here is derived — the client export stores at most one exploration
level per area" note pre-answers the pedant in me. The build-gap pin ("live served
build … (build gap)") is exactly the honesty I want. Drawer's "Conflicts (3)" showing
quest-derived 5–33 vs wiki 1–10 for Dun Morogh is genuinely interesting provenance.

The gripe: I keep six tabs open and the tab I actually want — the **/zones browse
list** — still shows zero level information. 1,421 rows of names and I have to click
into each one to learn Redridge is 15–25. The data is eight rows away in the oracle.
Also, typing "what level is Redridge Mountains" into the omnibar gets me "No item or
spell matched" — right honesty, wrong vocabulary; I asked about a zone.

## 8. Pragmatism filter

- **RED: none.** Every done-when criterion passed first-hand.
- **YELLOW-1** — page-only conflicts (see §4/§9).
- **WHITE (discarded, no tickets):** page/API status split on 1585/-1/0 (documented
  contract divergence, deliberate on both sides); stale `/zones/44` `now` density
  record (gate semantics unaffected); detector TMPDIR quirk (probe-side); rate limiter
  making QA sweeps slower (working as intended, arguably a feature).
- **GREEN-1 / GREEN-2** — filed below.

## 9. Findings → routed child issues

1. **GREEN-1 (enhancement):** /zones browse list carries no level-range column/filter
   although `oracle_zone_levels` covers 826/1,421 areas (131/131 world-content zones).
   → child issue, `enhancement`.
2. **GREEN-2 (enhancement):** ask engine has no zone-level intent — "what level is
   Redridge Mountains" routes to `item.fact` and answers `item_not_found`; data exists
   at rules v1.4. Deterministic intent row + eval rows, no LLM. → child issue,
   `enhancement`.
3. **YELLOW-1 (enhancement):** `oracle_conflicts kind='zone_level'` rows render in the
   page provenance drawer but are absent from `/api/v1/zones/{id}` `level_range`
   (contract-documented omission); API consumers cannot see layer disagreement the
   page shows. → child issue, `enhancement` (contract amendment, not a code bug).

## 10. Checks run (count)

1. deploy-SHA gate (start + close, both MATCH) · 2. manifest provenance read ·
3. oracle DB direct read + 6-zone cross-check · 4. ledger/coverage counter verification ·
5. page↔API parity ×18 ids (14 available + 4 honest states) · 6. OpenAPI required-field
check on `level_range` · 7. hard-coded-claim corpus check (126 quest zones / 80 NPC
zones / uimap join) · 8. edge probes ×8 (400/404/NUL/quest_sort/trailing slash) ·
9. conflicts drawer vs DB ×2 zones · 10. escaping sweep (15 apostrophe names + oracle
strings) · 11. ask probes ×2 · 12. detector ×4 scans (2 pages × 2 widths) · 13. density
full run 11 routes · 14. mobile 390 overflow + contained-scroll verification ·
15. click-through + back · 16. broken-image check · 17. link sweep 170 links ·
18. budget-file-vs-deployed-sha verification.

## 11. Verdict

**GREEN.** Level-range values match page ↔ API ↔ oracle v1.4 on every probed zone; honest
empty states verified corpus-wide; detector 0×4; density 11/11 exact; links 170/170;
escaping clean. No REDs. The FEATURES §5A flip precondition (GREEN per GOAL.md) is met
by this round's evidence — the flip decision itself belongs to the routed decision lane.
