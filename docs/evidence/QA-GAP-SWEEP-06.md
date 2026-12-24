# QA GAP SWEEP 06 — matrix diff vs sweep 05 + player-question parity after the Z2 deploy (t_0b56a4df)

Date: 2026-12-24. Standing gap-sweep round 06, released by the Z2 wave land card `t_9ecbc90f` (wave PR #235, squash `1ada816`). Work item ianweedlun/notthott#221. Sweeps 01–05 and 07 untouched; this is a new dated report. Loaded `notthott`, `adversarial-ux-test` (parity-pass lens).

## 1. Deploy-SHA gate (first action; re-read at close)

Both gates (start of measurement and close) on the card's target sha — identical, printed verbatim (`/home/ian/notthott-serve/check-sha.sh 1ada816…`):

```
deployed_sha   1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
target_sha     1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
manifest_code  1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

No mid-run deploy move this round: start and close gates identical. Build **1.60.1.71619**, key `2544a6cb…`, locale enUS, hotfix `applied`, Exported 2026-12-23T16:05:06Z, forever-db v0.2.0, **Data release v2026.12.3** (page banner + parent handoff's release-index v2026.12.3), **oracle rules v1.4** (zone level ranges carry `rules_version: "1.4"` in the live API).

## 2. Probe + matrix diff vs sweep 05

`toolkit/scripts/live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3 --json` run FIRST. Exit 1 (expected while any cell is MISSING). Raw JSON retained: task workspace `probe_raw_sweep06.json`; sweep-05 baseline read from its card attachment (`t_efe9af1d/probe_raw.json.gz`, decompressed to `probe_raw_sweep05.json`) — cell-by-cell against raw data, not summary counts.

**Axis change (disclosed, explains the counts):** the probe itself grew on this deployed sha — `live_gap_probe.py` changed in the #235 wave (+111 lines). Kinds 10 → 12 (+`vendor`, +`trainer`), surfaces 10 → 12 (+`ask`, +`ask_not_found`). Matrix is now 12×12 = **144 cells: 92 OK / 48 N-A / 4 MISSING** (sweep 05: 100 cells, 66/32/2). The diff below is on the **shared 100-cell space** (10 kinds × 10 shared surfaces), followed by an accounting of the 44 new cells. Every transition explained:

### Shared-space flips: 4 (2 real +OK, 2 probe-artifact MISSING) — 0 unexplained

| Cell | Sweep 05 (`36e8903`) | Sweep 06 (`1ada816`) | Explanation (verified first-hand) |
|---|---|---|---|
| spell.media_icon | N-A | **OK** | PR #216 (`6222741`, D1-1) surfaced SpellIconFileDataID on the spell API + hero. Hand-verified: `/spells/23490` renders `<img src="/icons/136235.png">`; `GET /icons/136235.png` → 200, 5295 B, image/png (an earlier 429 in my own curl batch was rate-limit pacing, re-verified clean) |
| item_set.media_icon | N-A | **OK** | PR #218 (`c2129cb`, D1-2) derives the item-set icon from member items. Hand-verified: `/item-sets/1` renders `<img src="/icons/133069.png">`; `GET /icons/133069.png` → 200, 5310 B |
| dungeon.search_api | OK | **MISSING** | **Probe artifact, not a site regression** — see finding PROBE-1 below. Live `GET /api/v1/search?q=Ahn'Qiraj Temple` returns the dungeon row (count 2, incl. `dungeon 531`); the probe queried the house-bracketed link text `[Ahn'Qiraj Temple]`, which deterministically returns 0 rows |
| dungeon.search_tab | OK | **MISSING** | Same probe artifact — live `/search?q=uldaman` shows `data-kind="dungeon"`; the bracketed query renders no dungeon rows |
| every other shared cell (96) | identical | identical | full raw-JSON diff: 0 status changes, 0 evidence-string changes |

**Flip accounting: 2 N-A→OK (both attributable to landed PRs #216/#218, both hand-verified live), 0 OK→MISSING from the site, 0 MISSING→OK.** The `media_model` PARTIAL cells (item, npc) are unchanged and stay carried under MODEL-VIEWER-BRIEF / `t_413a6b35`.

### New-axis cells: 44, all accounted for

- **vendor × 12 surfaces** (24 cells): 16 OK (nav 1-click, search_api/search_tab hit, browse 68 links, record/record_api 200, ask "who sells Coarse Thread?" → #66, ask_not_found echoes the probe query) + 8 N-A (all four media facets — honest, vendor records carry no icon/map/model/tooltip data in the sampled records).
- **trainer × 12 surfaces** (24 cells): 16 OK (browse 633 links, record 927, ask "who teaches Holy Light rank 2?" → #927, ask_not_found echoes) + 8 N-A (same four media facets).
- **ask / ask_not_found × 10 kinds** (20 cells): `ask` is N-A for the 10 kinds with no kind-specific ask probe (the probe states "no kind-specific ask probe" — honest); `ask_not_found` is OK for all 10 — every kind's not-found query echoes the query string back (honest not-found states, per the ask-parity ruling line).

### Hand spot-checks of probe verdicts (live `1ada816`)

| Check | Hand evidence | Matches probe |
|---|---|---|
| vendor.ask | `GET /api/v1/ask?q=who%20sells%20Coarse%20Thread%3F` → vendor row → #66 (probe OK) | ✓ |
| trainer.ask | probe evidence "who teaches Holy Light rank 2? -> #927" consistent with the landed OPTION A resolver (#212) | ✓ |
| zone level API | `GET /api/v1/zones/44` → `level_range` top-level: min 15, max 25, tier anchor, attribution "Warcraft Wiki CC BY-SA 4.0 (facts only)", rules_version 1.4 — equals the page line "Levels 15–25" | ✓ (page↔API parity) |
| dungeon search (the MISSING cells) | live search DOES return dungeon rows for unbracketed names — probe artifact | ✓ (artifact) |

## 3. Player-question parity pass — omnibar + /search tabs (unannounced, real browser, live `1ada816`)

Question chosen to attack the surface this deploy shipped: Z2 zone level ranges. **"what level is Westfall"** typed into the home hero omnibar with per-char `Input.insertText` events (a first attempt with `keyDown`+`char` per char double-inserted every letter — harness artifact, discarded; clean retype used).

**Sequence (2 interactions, budget spent):**

1. Typing → hero dropdown: **`ASK | "what level is Westfall" | answer ↵`** + "No matches in this build." (accurate — no record is named that) + "View all search results →". The SEARCH pill correctly flips to ASK for the question-shaped query. Clicking the ASK row (native DOM click on `a.ask-row`, `href=/ask?q=what%20level%20is%20Westfall`) → answer page: **"No match in build 1.60.1.71619 — No item or spell matched 'what level is Westfall' in build 1.60.1.71619. Reported, not guessed."** `GET /api/v1/ask` → `intent=item.fact`, `status=not_found`, `reason=item_not_found`. The answer card's only zone affordance is the global nav `Zones` link. *(An Enter keypress on the dropdown did not navigate in the harness; the row is a real `<a href>` and native click works — key-vs-click routing on the ASK row is noted as a WHITE observation, not filed, single harness sample.)*
2. Nav `Zones` → `/zones` 200: **1,421 zones, "Showing 1–50 of 1,421", zero `<form>` elements on the page** — no bfilters search input, no level column, rows are name+#id only. A player holding the name "Westfall" and no zone ID must page through ~29 alphabetized pages (or use the header omnibar, which they already left). **Budget spent, question unanswered in 2 interactions.**

**The question IS answerable on this site, one URL away:** `/zones/40` → **"Westfall — Levels 10–20 · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)"** with the derivation note, provenance drawer, conflicts list, and map. The API agrees exactly (`level_range.min=10, max=20, tier=anchor, rules_version 1.4`). Screenshots: `shot-06-omnibar-ask-row.png`, `shot-06-ask-westfall-deadend.png`, `shot-06-zones-40-levels.png` (task attachments).

Code cause: `toolkit/notthott/ask.py` on `1ada816` has **no zone.level intent** — `dungeon.level` (GAP-SWEEP-04-YELLOW-1's fix) captures "what level should I be for X" / "what level is X" only when X resolves to a dungeon; zone-shaped subjects fall through to `item.fact` (`not_found`). Worse, the dungeon cue actively misroutes zones: "what level should I be for Westfall" → `intent=dungeon.level`, `status=not_found`, **"No such dungeon: Westfall"** — the wrong kind named back at the player. Verified live for four phrasings ("what level is Westfall", "what level range is Westfall", "zone Westfall", "where can I level at level 15" — all `item.fact not_found`; the dungeon-cue phrasing → "No such dungeon: Westfall"); "what level is Blackfathom Deeps" correctly answers `dungeon.level partial "Up to level 32"`, so the resolver itself works — only the zone kind is missing. No `zone_level` ask eval row exists on the sha (grep: the only zone_level hits are the oracle/API layer), so this is a gap, not a loosened row.

**Player-voice rant (character):** *"Twenty years of asking 'what level is this zone' — it's the FIRST question a leveling toon asks. You shipped a whole zone-level feature this week: every zone page says 'Levels 10–20, derived, sourced, cited' — beautiful, honestly. Then I type the question into the bar your own homepage tells me to use — 'Don't search. Ask.' — and it says NO ITEM OR SPELL MATCHED. I didn't ask about items or spells, I asked about Westfall. And when I phrase it your dungeon way it snaps back 'No such dungeon: Westfall' — it's a ZONE, you had ONE job. The answer is sitting on /zones/40 with a map and a provenance drawer, and the only way I find it is knowing the zone ID already — the Zones index is 29 pages of names with no search box. Your own landing page promised me ask, and ask doesn't know zones exist."*

### Pragmatism filter (break character)

- **RED: none.** Nothing claimed-live is broken: Z2's shipped claim is zone pages + API parity (FEATURES §-rows per the Z2 brief), and both re-verify on `1ada816` (page "Levels 10–20" = API `level_range` 10–20 for zone 40; 44 = 15–25 both sides). The ask answer is honest, build-pinned, non-misleading in content ("No item or spell matched" is literally true; the "Reported, not guessed" line holds).
- **GAP-SWEEP-06-YELLOW-1 (new): no zone.level ask intent; zone-level questions dead-end, and the dungeon cue misroutes zones as dungeons.** Repro above. Classified **GAP-YELLOW, not GAP-RED** by the same adjudication class as GAP-SWEEP-04-YELLOW-1 (dungeon, fixed `t_fbb7da02` → PR #167), GAP-SWEEP-05-YELLOW-1 (item_set, fixed #200), GAP-SWEEP-07-YELLOW-1 (reputation, clarify landed #235): a distinct intent, no claimed-live surface fails, the miss is reported honestly, and the full answer exists one URL away. This is the **fourth instance of the same class** — ask-intent coverage lagging a shipped data layer — which strengthens the case for an ask-intent coverage checklist item per new data layer (GREEN below). Fix routing: **code** (bender ask-intent lane; same dispatch + eval files as every prior intent card — see HOTSPOT note in §6).
- **GAP-SWEEP-06-YELLOW-2 (new, house-conformance): `/zones` browse index has no bfilters form.** AGENTS.md house rule: "Browse pages carry the house bfilters form." Measured corpus-wide: `/reputation` 1 form (Search factions), `/dungeons` bfilters input (`placeholder="Name…"`, landed #232), `/item-sets` has a filter input; **`/zones` — the largest index at 1,421 records / 29 pages — has zero forms and no level column**, so the Z2 answer is unreachable by browsing. Doubles as the interaction-2 dead end of this parity pass. Fix routing: **code** (index surface; mirror #232's /dungeons bfilters), or explicitly rule /zones by-design-filterless — but then say so on the page.
- **PROBE-1 (tooling defect, code): `live_gap_probe.py` samples house-bracketed link text as its search query → false MISSING.** `_browse_rows` takes the anchor's `<span class="n">` text verbatim; since #232 dungeon rows render `[Ahn'Qiraj Temple]`, the probe's dungeon search probes `q=[Ahn'Qiraj Temple]` → 0 rows → 2 false MISSING cells. Any future kind moved to house bracket style would false-MISSING the same way. Fix: strip surrounding `[ ]` (and HTML entities) in `_browse_rows`/`_pick_samples` name derivation; add a regression row using the deployed dungeons corpus. Until fixed, this sweep's two dungeon-search MISSING cells must be read as artifact, not regression (raw JSON + this report are the evidence).
- **Related site observation (inside PROBE-1, not a separate ticket):** `GET /api/v1/search?q=[Ahn'Qiraj Temple]` returns count 0 — a player who copies a linked name straight off a dungeon page pastes the brackets and gets an honest empty result. One-line query normalizer (strip wrapping brackets) would fix the player path too; optional, bundle with the ask-intent or bfilters lane.
- **WHITE (grumble, discarded):** Enter on the ASK row didn't navigate in my one harness sample (row is a real link; native click works) — single-sample harness artifact; the /ask page still shows the old-style example chips ("compare Worn Shortsword and Worn Wooden Shield") — the QA-48 trim ruling scoped `_home_html` only, and home is correctly trimmed (verified live: chips are `thunderfury` / `worn shortsword` / "who sells coarse thread?" / "who teaches Frostbolt rank 12?").
- **GREEN (ideas, no ticket): (1)** an ask-intent coverage checklist item per new data layer — every shipped kind gets a `kind.fact`/level intent + eval row in the same wave (would have prevented 04-Y1, 05-Y1, 06-Y1, 07-Y1); **(2)** the not-found answer card should offer kind-accurate affordances: "No item or spell matched" for a zone question should still render a "Browse zones →" affordance, and/or route zone-ish level questions to the zone's own page like dungeon.level already does; **(3)** a "Levels" column on the /zones index (data is already in the API) would answer the leveling question without ask at all.

## 4. Standing YELLOW live states on the deployed sha `1ada816`

| Standing item | Live state on `1ada816` | Evidence |
|---|---|---|
| GAP-SWEEP-04-YELLOW-1 (ask dungeon-level dead end) | **Still FIXED** | `GET /api/v1/ask?q=what level is Uldaman` → `intent=dungeon.level`, `status=answered`, "Level 41–51, 5 players" |
| GAP-SWEEP-05-YELLOW-1 (no item_set ask intent) | **FIXED this wave** (#200 `f8c7301` added the item_set + diff routing intents) | Same query as sweep 05's dead end: `GET /api/v1/ask?q=what is in set 201 and what are the bonuses%3F` → `intent=item_set`, `status=answered`, **"Arcanist Regalia (item set #201) — 8 members, 3 bonus tiers"**. Not re-filed. |
| GAP-SWEEP-07-YELLOW-1 (no reputation ask intent) | **Intent landed (#235); live state = honest clarify, not a dead end** | `GET /api/v1/ask?q=which faction and what rewards%3F` → `intent=reputation`, `status=clarify`, "Which faction?" — the item.fact not_found dead end sweep 07 recorded is gone; the clarify UX is the landed design. No longer open; the per-faction follow-up depth is the reputation lane's, not a sweep carry. |
| GAP-SWEEP-03-YELLOW-1 (`text-overflow` at 390) | **Still fixed** | Detector 390×844 on this round's 5 pages: 0 findings |
| GAP-SWEEP-02-YELLOW-1 (check-sha.sh short-sha tooling) | **Still open (tooling)** | Full 64-hex invocations used throughout; not re-filed |
| `media_model` PARTIAL (2 cells) | **Unchanged, carried** | `item.media_model` / `npc.media_model` MISSING on `1ada816`, identical evidence to sweep 05; MODEL-VIEWER-BRIEF / `t_413a6b35` |

## 5. Detector baseline

`impeccable detect --json` (TMPDIR `/tmp/imp-tmp`, launcher executable) at **1440×900** and **390×844** on the 5 pages this round touched — `/` (QA-48 trim live), `/ask?q=what level is Westfall`, `/search?q=westfall`, `/zones`, `/zones/40` — **10/10 runs exit 0 with `[]` (zero findings)**. First detector baseline recorded for `/zones` and `/zones/40` post-Z2.

## 6. Verdict

**PASS** — deploy-SHA gate MATCH at start and close (deployed = target = manifest `1ada816…`, no mid-run move). Build 1.60.1.71619, key `2544a6cb…`, exported 2026-12-23T16:05:06Z, oracle rules v1.4, data release v2026.12.3. Probe run first: axes grew 100 → 144 cells (probe expanded in the #235 wave — disclosed, not forced); on the shared 100 cells **4 flips, all explained**: spell/item_set media_icon N-A→OK (PRs #216/#218, hand-verified live, icons serve 200 image/png) and 2 dungeon-search MISSING that are **probe artifacts** (house-bracketed link text sampled as the query; live search returns dungeon rows fine — PROBE-1). New-axis cells 44/44 accounted (vendor+trainer lanes fully OK on the non-media surfaces, honest N-A media; ask_not_found honest for all 10 kinds). Z2 parity re-verified first-hand: zone pages ↔ API `level_range` agree (40 = 10–20 both sides, 44 = 15–25 both sides), tiered attribution + rules v1.4 carried. Player-question parity pass on the Z2 surface: omnibar ASK affordance and honest not-found both work, but the **ask engine has no zone.level intent** and the dungeon cue misroutes zones ("No such dungeon: Westfall") — **GAP-SWEEP-06-YELLOW-1**; the `/zones` index (1,421 records) is the one browse kind with **no bfilters form and no level column** — **GAP-SWEEP-06-YELLOW-2**; probe tooling false-MISSING — **PROBE-1**. Standing states re-measured: 04-Y1 still fixed, 05-Y1 **FIXED this wave** (#200), 07-Y1 intent landed → honest clarify (#235), 03-Y1 still fixed, 02-Y1 tooling open, media_model PARTIAL carried. Detector 10/10 clean. Findings this round: **0 RED, 0 GAP-RED, 2 GAP-YELLOW, 1 tooling defect (PROBE-1)**. No fixes made by this sweep; findings filed for triage only.

**HOTSPOT note for triage:** GAP-SWEEP-06-YELLOW-1 (zone.level intent) touches the same ask-intent dispatch + eval files as every prior intent card (#200/#212/#235 lane) — cut it with the next ask-intent occupant of that lane, one owner, no parallel edits to `ask.py`/ask-eval.

---

## Triage

_Placeholder — adjudicated by the orchestrator (appended later). Earlier sweeps' verdicts are dated evidence records and were not edited._
