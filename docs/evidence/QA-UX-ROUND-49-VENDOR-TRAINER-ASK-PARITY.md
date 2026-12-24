# QA-UX-ROUND-49 — vendor/trainer ask parity re-attack (t_97b49926, dwight)

2026-12-24 · adversarial QA re-attack of the QA-48 RED fixes (wave PR #235) on the deployed sha.
Work item: ianweedlun/notthott#222.

```
QA ROUND 49 — vendor/trainer ask parity re-attack
deployed_sha   1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
target_sha     1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
manifest_code  1ada81627a33f0e6125558058d56cecdbd42521ae8164726f696bb6e3c69e20c
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH  (check-sha.sh run at round start 17:11 EST and re-run at close — MATCH both)
```

**Round verdict: GREEN** — 0 RED, 0 new YELLOW. All QA-48 REDs verified closed live,
first-hand, against the deployed sha. No new defects filed.

---

## RED-1 CLOSED — not_found on vendor/trainer paths echoes the actual term

- Live probes (paced, https://notthott.weedlun.me @ `1ada8162`):
  - `who sells Zzyths Renderpod?` → `not_found` / `item_not_found`,
    body echoes `matched "who sells Zzyths Renderpod?"`; SSR `/ask` echoes
    `matched &quot;who sells Zzyths Renderpod?&quot;`. `matched ""` absent in both. PASS.
  - `who teaches Frobnicate rank 2?` and `who teaches Divine Shield rank 99?` →
    `not_found` / `spell_not_found`, term echoed API + SSR. PASS.
- Controls unchanged (generic paths): `what does asdfghjkl do?` → `spell.fact` not_found
  with term echoed (API + SSR); `where is the entrance to Deadmines?` → `map_locate`
  not_found echoing "No location found: entrance to Deadmines". PASS.
- Code forensics at the deployed sha: both former `""` call sites now pass `query`
  (`cdc20a1`); all three `_ask_not_found_view` call sites at `1ada8162` pass `query`
  (`server.py:8275/:8325/:8405`). `git grep spell_rank_not_found <sha> -- toolkit` = 0 hits.

## RED-2 CLOSED — omnibar copy lists vendors and trainers; example chips live

- Home + `/search` idle copy (live, both pages):
  "Search covers items, spells, quests, NPCs, **vendors, trainers**, and objects by name
  or ID, or ask a question. Answers cite the build row they came from — reported, not guessed."
- Example chips (JS-off SSR, `data-q` markers): `/` → `who sells coarse thread?` +
  `who teaches Frostbolt rank 1?` (+ `thunderfury`, `worn shortsword`);
  `/search` → `Tharynn Bouden` + `Brother Wilhelm`; `/ask` → same two question chips.
  Chip label text present in SSR payload (JS-off visible). PASS.
- Home density trim (f5e5cdc) verified: the 2 old chips
  ("what is the item level of Thunderfury?", "compare Worn Shortsword and Worn Wooden
  Shield") are ABSENT from `/`; the /ask page still carries the compare chip (unchanged
  by the ruling, which scoped the trim to `_home_html`). Consistent with t_c61abc67.

## Eval rows — still exact, no loosened expectations

- `git diff 1a3e661..1ada816 -- toolkit/validation/` = `ask-eval-02.csv` **+8/−0**
  (8 reputation-intent rows added by the wave). Zero deletions, zero modified expectations.
- Card-spec ask probes re-run first-hand live, all PASS:
  coarse thread → 6 vendors, exact name set incl. Tharynn Bouden #66; Divine Shield R2 →
  spell 1020 "Rank 2" + Brother Wilhelm (#927); Frostbolt R1 → spell 116, 2 trainers
  (#3047, #4568), R2 → spell 205 with rank-correct costs (90c vs 180c, standing "Honored",
  provenance `client:GlobalStrings.FACTION_STANDING_LABEL6`); rank 99 → `spell_not_found`;
  Thunderfury honest `partial`/`sold_by_not_recorded` (127g 67s 77c from client ItemSparse)
  and `ambiguous` with 8 candidates incl. #19019; `/ask` SSR carries answer text JS-off;
  `/vendors/66` 200.

## QA-48 YELLOW-1 CLOSED — gap-probe matrix now carries vendor/trainer rows

- `toolkit/scripts/live_gap_probe.py @ 1ada8162` gained `vendor`/`trainer` kinds plus
  `ask`/`ask_not_found` surfaces (harness commit `3578694`).
- Live run against the deployed site: **vendor 8/12 OK, trainer 8/12 OK, zero MISSING** —
  nav/srch-api/srch-tab/browse/record/rec-api/ask/ask-404 all OK
  (vendor ask "who sells Coarse Thread? -> #66"; trainer ask "who teaches Holy Light
  rank 2? -> #927"; both ask_not_found cells echo the probe term).
- Remaining matrix MISSING cells: `item.media_model`, `npc.media_model` — the same 2 known
  carded template facets from QA-48, not re-filed.
- 4 further cells reported MISSING by the probe (`dungeon.search_api`, `dungeon.search_tab`,
  `faction.search_tab`, `reputation.search_tab`) are **probe-pressure artifacts, disproven
  first-hand paced**: `/api/v1/search?q=Deadmines` returns `dungeon 36 Deadmines`;
  `/search?q=Deadmines` SSR carries `data-f="dungeon"`; `/search?q=Stormwind` carries
  `data-f="dungeon"/"faction"/"reputation"`. The probe's own evidence strings show
  `status 429` for the faction/reputation cells — my concurrent burst traffic tripped the
  live gateway rate limiter mid-sweep. Process observation below; not a site defect.

## QA-48 YELLOW-2 RESOLVED — search API rows now carry `path`

- `/api/v1/search?q=Tharynn` rows now carry `path` (`npc 66 → /npcs/66`,
  `vendor 66 → /vendors/66`); the vendor path resolves 200 live. API-only consumers no
  longer re-derive record URLs. (Carried by the #230/#235 waves; no action needed. The
  triage backlog note can be closed.)

## Gates

- **Deploy-SHA gate**: MATCH at start and at close (header above). Site build
  1.60.1.71619 (key 2544a6cb).
- **Density** (full rendered page, `density_budget.py measure_html`, budget file
  `toolkit/density-budget.json` from the deployed sha): `/` reading **232 ≤ 235** (dom 232);
  `/ask?q=what is the item level of Worn Shortsword?` 158 ≤ 158; `/ask?q=what level should
  I be for Uldaman?` 157 ≤ 157; `/vendors/66` 665 ≤ 665 (per the dated 2026-12-24
  re-baseline ruling t_3a4311a8); `/trainers/542` 219 ≤ 219. **0 breaches** across all
  5 measured routes.
- **impeccable detector**: 6 runs (/, /search, /ask × 1440×900 + 390×844) against the live
  site — **0 findings in all 6** (QA-48's `/ask` line-length baseline straggler no longer
  triggers).
- **Route walk**: 16/16 routes 200 (/, /search, /ask, /items, /spells, /quests, /npcs,
  /objects, /zones, /dungeons, /vendors, /trainers, /reputation, /vendors/66,
  /trainers/927, /trainers/542).

## Process observations (not defects)

1. **The live gateway rate-limits aggressively (429) and burst probing produces degraded
   evidence.** An initial unpaced probe batch (≈20 requests in ~2 min) produced one FAIL
   that paced re-verification disproves 6-for-6 (chips present on all three pages, byte
   sizes stable across repeats). Likewise the gap probe reported 4 false MISSING cells
   under the same pressure. Every finding above was verified with ≥1.2 s pacing and 429
   backoff; future rounds against this gateway should pace from the first request, not
   after the first 429.
2. One gap-probe cell (`dungeon.search_api`) reported "200, 0 results" rather than 429
   during the burst window. A paced first-hand probe shows results present. Unreproduced
   under pacing; if it recurs paced, escalate then — not filed as a defect on one
   unreproduced, self-inflicted-load observation.

**Probes this round**: ~60 paced HTTP/API probes (2 full probe-script passes), 1 gap-probe
sweep + 5 targeted disprovals, 5 density measurements, 6 detector runs, 16-route walk,
2 check-sha runs, 3 git-forensics passes. Zero code edits, zero pushes, zero git history
writes.

**Player voice, one line**: it finally talks back like Thottbot did — miss my question and
it repeats my question back to me, misspelled frogs and all. Six tabs closed. Nothing left
to curse at this round; I checked twice.
