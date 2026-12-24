# QA-UX-ROUND-48 — vendor/trainer ask parity re-attack (t_1df59081, dwight)

2026-12-24 · adversarial QA round on the §17 OPTION A re-integration (PR #212).

```
QA ROUND 48 — vendor/trainer ask parity (re-attack)
deployed_sha   2ce4576792938d4dd7e0ae35455dd6bbddc7c1e84d26ef8a21f20fc5555be5cc
target_sha     2ce4576792938d4dd7e0ae35455dd6bbddc7c1e84d26ef8a21f20fc5555be5cc  (card t_1df59081 / PR #212)
manifest_code  2ce4576792938d4dd7e0ae35455dd6bbddc7c1e84d26ef8a21f20fc5555be5cc
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c, enUS, hotfix applied
               dbcache 0f6e676b…; 1161 tables ok / 2,013,483 data rows; oracle rules v1.3)
live_http      200 https://notthott.weedlun.me
verdict        MATCH  (check-sha.sh exit 0; origin/main tip == 2ce4576, no newer deploy)
```

**Round verdict: RED** — 2 RED, 2 YELLOW, 0 GAP. The ask parity engine itself is solid
(all card-spec answer probes PASS first-hand); both REDs are regressions/omissions in the
copy and coverage layer that shipped around it.

---

## PASS — card-spec answer probes (all verified first-hand via `/api/v1/ask` + SSR)

| probe | expected (card) | actual | verdict |
| --- | --- | --- | --- |
| `who sells coarse thread?` | `vendors.sold_by`, 6 vendors, provenance world:eglink + client:ItemSparse.BuyPrice | answered; 6/6 exact (Tharynn Bouden #66, Edna Mullby #1286, Daniel Bartlett #4561, Millie Gregorian #4577, Fillius Fizzlespinner #5100, Jase Farlane #12941); trace chips `world:eglink · build 1.60.1.71542` + `client · ItemSparse.BuyPrice · 10c · build 1.60.1.71619`; per-row faction standing decoded (`client:GlobalStrings.FACTION_STANDING_LABEL5/6`) | PASS |
| `who teaches Divine Shield rank 2?` | Brother Wilhelm #927 (spell 1020) | answered `trainers.taught_by`; spell 1020 subtext "Rank 2"; 1 recorded trainer #927 + honest cjber annotation tier labelled "server-derived, low confidence" | PASS |
| `where do I train Frostbolt rank 1?` | 2 recorded trainers #3047, #4568 (OPTION A(b) corrected row) | answered; Archmage Shymm #3047 + Anastasia Hartwell #4568, spell 116 "Rank 1" | PASS |
| `where do I train Frostbolt rank 2?` | spell 205 | answered; spell 205 "Rank 2", same 2 trainers, rank-correct costs (180c vs 90c) | PASS |
| unknown rank (`Divine Shield rank 99?`) | `not_found` / `spell_not_found`; `spell_rank_not_found` vocabulary GONE | `not_found`, reason `spell_not_found`; `git grep spell_rank_not_found 2ce45767` = only DECISIONS-LOG.md (the ruling record), zero in code | PASS |
| item 19019 | honest partial | `partial` / `sold_by_not_recorded`: "No recorded vendor for Thunderfury…(#19019)… client ItemSparse BuyPrice is 127g 67s 77c" | PASS |
| Thunderfury full name | ambiguous | `ambiguous`, 8 candidates with id/ilvl/quality, Thunderfury #19019 among them | PASS |
| `Zzyths Renderpod` | not_found | `not_found` / `item_not_found` — but see RED-1 (empty term echo) | PASS with defect |
| `/search?q=Tharynn` | vendor kind row → `/vendors/66`, SSR href with JS off | SSR contains `/vendors/66` (1×); API returns both `npc 66` and `vendor 66` rows | PASS |
| JS-off readability, touched pages | SSR answer text present | `/ask` answered page SSR: "Tharynn Bouden" ×2, `vendors.sold_by`, 8× `world:eglink`; trainer page SSR: both trainer names; `/vendors/66` SSR: `<title>Tharynn Bouden — Notthott</title>` + stock row; ambiguous candidates in SSR | PASS |
| /vendors + /vendors/66 | live | both 200 | PASS |

## Coverage gate (third hard gate)

1. **Deploy-SHA gate**: MATCH (header above). 2. **`toolkit/scripts/live_gap_probe.py`
   --base-url https://notthott.weedlun.me**: kind×surface matrix identical to previous
   sweep; 2 MISSING cells both known carded template facets (`item.media_model`,
   `npc.media_model`) — not re-filed. **But the matrix has no vendor/trainer rows at all**
   → YELLOW-1. 3. **Unannounced parity pass, surface not touched by this card
   (dungeons)**: omnibar → type `where is the entrance to Deadmines?` → ASK row appears →
   answer "No location found: entrance to Deadmines / No place matches… Reported, not
   guessed; no map drawn." Dead end in 2 interactions, but the dungeon "where?" row is
   carded `t_8ad85a71` (FEATURES.md L379, parity-needed) — cited, not re-filed. Note: this
   path **echoes the term** correctly, isolating RED-1 to the two new views. 4. **Detector
   baseline diff**: 6 runs (3 touched pages × 1440x900 + 390x844), 1 finding — `div.a-body`
   line-length warning on answered `/ask` at 1440×900 = the pre-triaged baseline straggler
   per this card's guardrails, not a ticket. All other runs 0 findings (including 390,
   where the old footer `body-text-viewport-edge` baseline no longer triggers).

---

## RED-1 — not_found answers on the new vendor/trainer paths echo an empty term: `matched ""`

- **URL**: `https://notthott.weedlun.me/ask?q=who%20sells%20Zzyths%20Renderpod%3F` and
  `https://notthott.weedlun.me/ask?q=who%20teaches%20Divine%20Shield%20rank%2099%3F` (deployed `2ce45767`, build key `2544a6cb`)
- **Repro (exact curl)**:
  `curl -s 'https://notthott.weedlun.me/api/v1/ask?q=who%20sells%20Zzyths%20Renderpod%3F'`
  → `status=not_found`, `reason=item_not_found`,
  `body = 'No item or spell matched "" in build 1.60.1.71619. Reported, not guessed.'`
  Same for reason `spell_not_found` (`who teaches Divine Shield rank 99?`,
  `who teaches Frobnicate rank 2?`).
- **Expected**: the asked term echoed, as every other not_found path does — e.g. control
  `what does asdfghjkl do?` → `matched "what does asdfghjkl do?"` (same sha, same build),
  and QA-GAP-SWEEP-07 (older sha) recorded `matched "which faction and what rewards?"`.
  The partial view on this same sha even echoes the name correctly.
- **Actual**: `matched ""` — the term the player typed is erased from the honest-miss copy.
- **Root cause (pinned, not guessed)**: `toolkit/notthott/server.py:8040` (vendor
  `sold_by` view) and `:8090` (trainer `taught_by` view) call
  `_ask_not_found_view(result, "", build, hotfix)` with a literal empty string; the
  generic path at `:8164` passes `query` correctly. `_ask_not_found_view`
  (`server.py:6406`) interpolates its `query` arg into the body.
- **Why RED**: violates the provenance-first/honest-copy convention — the "Reported, not
  guessed" answer cannot report what was asked — and it is a regression introduced by this
  PR's views (prior shas echoed the term). Class count: both not_found reasons across the
  two new intents (`vendors.sold_by` → item_not_found, `trainers.taught_by` →
  spell_not_found); every not_found answer on these intents is affected, all other
  intents verified unaffected (control probe).

## RED-2 — omnibar copy does not list the vendor (or trainer) kind; card surface 3 criterion not met

- **URL**: `https://notthott.weedlun.me/` (home hero) and `https://notthott.weedlun.me/search` (idle text), deployed `2ce45767`
- **Repro (exact curl)**:
  `curl -s https://notthott.weedlun.me/search | grep -o 'Search covers[^<]*'`
  → "Search covers items, spells, quests, NPCs, objects, zones, factions, and dungeons —
  quests, NPCs, and objects come from the QuestieDB world layer."
  `curl -s https://notthott.weedlun.me/ | grep -o 'Search covers[^<]*'`
  → "Search covers items, spells, quests, NPCs, and objects by name or ID, or ask a
  question. Answers cite the build row they came from — reported, not guessed."
  Example chips on home (`thunderfury`, `worn shortsword`, 2 fact/compare questions) and
  `/ask` (3 fact/compare questions) contain **no vendor/trainer example**.
- **Expected**: card surface 3 — "omnibar copy lists vendor kind on home hero + search
  idle text". Vendor (and trainer) kind is now live and searchable (verified PASS above).
- **Actual**: neither copy string mentions vendors or trainers; `git show 2ce45767 --
  toolkit/notthott/server.py` contains no change to the copy strings at `server.py:2704`
  and `:5913` — the copy update in the card spec never shipped in PR #212. (The only
  vendor additions to the omnibar-adjacent JS are the `vendor: 'vendors'` ROUTES entry
  and search-kind plumbing — invisible to a reader.)
- **Why RED**: a ruled criterion of this card is demonstrably not met on the deployed
  sha, and the stale copy actively misinforms: a user reading the idle text is told
  vendors aren't searchable the round they became searchable. Discovery gap, not grumbling.

## YELLOW-1 — live_gap_probe.py has no vendor/trainer rows in the kind×surface matrix

`toolkit/scripts/live_gap_probe.py` (at `2ce45767`) sweeps 10 kinds (item…reputation);
`vendor` and `trainer` — live surfaces with hub + record pages — are absent, so the
coverage sweep cannot catch a future regression on exactly the kinds this wave shipped.
Harness gap, not a site defect. Suggest adding `vendor` (nav/srch-api/srch-tab/browse/
record/rec-api/m-tip) and `trainer` rows in the next harness card.

## YELLOW-2 — search API response omits `url`/`href` on result rows

`GET /api/v1/search?q=Tharynn` rows carry `kind/id/name` but no `url`/`href` field
(printed `None` for both keys); the SSR page and JS `ROUTES` map derive the href
client/server-side. API-only consumers must re-derive record URLs per kind. Niche
(README-documented kind→prefix mapping exists?), valid improvement, not user-facing on
the site. No competitor-parity violation established — flagging for triage, not a defect.

---

**Probes this round**: 15 HTTP/API probes + 6 detector runs + 1 browser omnibar flow +
2 repo code-forensics passes. Zero code edits, zero pushes, zero git history writes.

**Player voice, one line**: six tabs of muscle memory and the engine finally answers
"who sells coarse thread?" like Thottbot used to — then on the very next miss it tells
me `matched ""`, like the site is embarrassed to repeat my question back to me. Say the
name. That's the whole product promise: reported, not guessed.
