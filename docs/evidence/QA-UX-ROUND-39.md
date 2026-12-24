# QA-UX-ROUND-39 — vendors surface on the re-integrated deployed tree (ab0feff)

```
QA ROUND 39 — vendors (page↔API parity, D5=B grounded standing decode, honest states, detector, density)
deployed_sha   ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451  (deploy.commit)
target_sha     ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451  (card t_c49b60cc / PR #178)
manifest_code  ab0feffef7a414264854713a1f365947c31067d94e0c080dbce40936fcaaa451
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: manifest `hotfix.status=applied`, `dbcache_sha256 0f6e676bdbc1…`,
`exported_at 2026-12-23T16:05:06Z`, locale enUS, tool forever-db v0.2.0. Vendors layer
`world:eglink` pinned 1.60.1.71542, stated on-page next to the served client build
1.60.1.71619 — the layer/served split is visible in the product, not just the API.

Context: the original vendors chain (18b258c6 refused, fix 9f3ef389 BLESSED t_d7d10bd5) was
absorbed into re-integrated commit 684185a (BLESS t_384cc9f0) and landed as PR #178 =
ab0feff. This round verifies BY CONTENT on the deployed tree — no landing work by QA.

## 1. Verify-by-content — BLESS probes re-measured on ab0feff

| probe | BLESS (9f3ef389) | this round (ab0feff) | parity |
| --- | --- | --- | --- |
| `/api/v1/vendors` total | 68 | 68 | ✓ |
| `counts.stock_entries` | 1,062 | 1,062 | ✓ |
| `counts.distinct_items` | 570 | 570 | ✓ |
| `counts.key5_matches` | 238/238 | 238/238 | ✓ |
| `counts.positions` / `maps` / `repair_vendors` / `empty_vendors` | — | 76 / 20 / 26 / 1 | measured |
| `/vendors/66` key-5 decode | Friendly: 10c | Friendly: 10c | ✓ |

Also: `counts` echoes all of the above; index page hero states
"68 vendors · 1,062 stock entries · 570 distinct items · 76 recorded positions on 20 maps ·
26 repair vendors" — page text matches API counts exactly.

## 2. Page↔API parity (D-parity, class-not-instance)

- `/vendors` (SSR): **68 vendor record links rendered** vs API `total=68` (API paginates
  50+18; page renders all 68). Index carries sparse-sample disclosure ("A sparse sample,
  not a complete vendor census"), EG attribution + CC BY 4.0, and the layer-build line.
- `/vendors/66` (Tharynn Bouden): **21 item links** vs API `stock` 21 entries; per-row
  "Client buy price / Recorded costs / Stack / Recorded by" table; `client_buy_price`
  spot-checks match API (Coarse Thread 10c, Weak Flux 1s, Copper Rod 1s 24c); "repairs no";
  NPC cross-link to `/npcs/66`, which carries a **"Vendor record"** link back to `/vendors/66`.
- `/vendors/214954` (Rix Xizzix — the 1 empty vendor, also a repair vendor): honest empty
  state — **"No stock entries recorded for this vendor in EG Link (0 items). This is not a
  claim the vendor sells nothing."** — plus "repairs yes" and a recorded position
  (0.2852/0.7575, UiMap 1434). Exemplary absence-honesty.
- `/items/2320` (Coarse Thread): **Sold-by section with 6 vendor links**
  (/vendors/66, 1286, 4561, 4577, 5100, 12941) vs API `sold_by.count=6`, `key5_matches
  238/238` echoed; sold_by rows carry `costs_decoded` with `provenance:
  client:GlobalStrings.FACTION_STANDING_LABEL5`.
- Subresource sweep on `/vendors/66`: 0 failed (≥400) resource loads.

## 3. D5=B grounded standing decode

`/vendors/66` states on-page: *"Standing keys decoded from client GlobalStrings
(4=Neutral, 5=Friendly, 6=Honored, 7=Revered); key 5 (Friendly) equals client
ItemSparse.BuyPrice on 238/238 vendor entries."* API per-entry `costs_decoded` carries
`standing`, `copper`, and the GlobalStrings provenance string; `price_key5_match: true` on
the sampled entries. Provenance block on the record API names all four layers with builds
(`name` oracle 1.60.1.71542, `stock` world:eglink 1.60.1.71542, `client_buy_price` and
`standing_decode` client 1.60.1.71619). **D5=B is grounded, measured 238/238, no raw
standing keys leak to the reading surface.**

## 4. Honest 503s — /diff and /data-releases

Both answer **503 with a real page** (full site chrome, build banner intact):

- `/diff`: "Diff unavailable — Diff not configured — no pinned diff artifact is attached to
  this server." `/api/v1/diff` JSON mirrors it: `"No pinned diff artifact is attached to
  this server."`
- `/data-releases`: "No data release recorded — No release metadata is attached to this
  server. Releases are minted by an operator at release creation; none is recorded here yet."

Judged on honesty, not absence: these say exactly what is missing, why, and who mints it.
No fake diff table, no invented release list. **PASS.** (Nav exposes both; a
first-time visitor is told the truth in one screen.)

## 5. Coverage gates

- **Gap probe** (`live_gap_probe.py --sample 3 --json`): 100-cell matrix
  **66 OK / 32 N-A / 2 MISSING** — byte-identical to sweep-07 / QA-38 / QA-40.
  The 2 MISSING are the known `item.media_model` / `npc.media_model` template-facet
  absences carded under `docs/evidence/MODEL-VIEWER-BRIEF.md` / `t_413a6b35`. **Zero flips, no GAP-RED,
  not re-filed.** Raw JSON kept at `gap_probe_39.json` (exit 1 expected while cells MISSING).
- **Detector** (impeccable, both widths): `/vendors` 1440×900 **0 findings**, 390×844
  **0 findings**; `/vendors/66` 1440×900 **0 findings**, 390×844 **0 findings**;
  `/items/2320` 1 advisory `flat-type-hierarchy` (body 13.5px / h1 15.5px / h2 16px) —
  same advisory family as the 2026-12-22 baseline (`/spells/87`), accepted baseline noise
  for record pages, triaged not ticketed.
- **Density budgets**: `toolkit/tests/test_density_budget.py` **9/9 passed** at ab0feff,
  including the `/vendors/66` row (reading=374 ≤ 374, hidden=155, dom=529, closed=1,
  gate=regression). Vendor/EG-Link tests: `test_held_vendors.py` + `test_world_eglink.py`
  **17 passed**.

## 6. Omnibar / player-question parity (unannounced pass)

- **Vendors question**: `who sells coarse thread?` through the omnibar → ask answers
  `not_found / item.fact` — "No item or spell matched… in build 1.60.1.71619" — **while the
  same build's `/items/2320` sold_by lists 6 vendors.** Vendor name search
  (`Tharynn`) returns kind `npc` → `/npcs/66` → "Vendor record" cross-link: reachable in
  2 hops, but no direct vendor result. `grep -ci vendor` over `ask.py`/`ask_surface.py`
  = 0/0 — vendor facts are simply unwired in ask, and no search kind exists. See YELLOW-1.
- **Untouched surface (zones)**: `what level is Westfall?` → honest
  `not_found` (zone-level phrasing not an ask pattern; search copy honestly lists only
  items/spells/quests/NPCs/objects). Positive control `which quests start in zone 40?` →
  **answered: "35 quests in Westfall"** with level bands. Name form `which quests start in
  Westfall?` → `ambiguous area_zone_ambiguous` naming both candidates
  (Westfall zone 40 / zone 206) and refusing to pick — honest, reported-not-guessed; the
  `main` line's fallback wording "Ambiguous zone: this area" is a cosmetic wart
  (`ask.py:1561` placeholder), body carries the real info. WHITE, discarded.
- Zone-depth parity gap is the already-carded `t_3d898332` — cited, not re-filed.

## 7. Findings (pragmatism filter)

**RED: none. (0)**

**YELLOW-1 — vendor facts invisible to ask + search (parity depth, not honesty).**
`who sells coarse thread?` dead-ends at "No item or spell matched" while the build does
have the answer (`/items/2320` sold_by, 6 vendors; `/vendors` index live). Ask engine has
zero vendor intent; search has no `vendor` kind (only npc → cross-link, 2 hops). The
omnibar copy never promises vendor coverage, so this is a depth gap vs Wowhead's
instant "Sold by" answer, not a lie. Repro on ab0feff: omnibar `who sells coarse
thread?` or `/api/v1/ask?q=who+sells+coarse+thread%3F` → `item_not_found`.
Follow-up card filed: vendor ask/search parity (child of this card).

**GREEN-1 — steal our own pattern.** The empty-vendor copy
("This is not a claim the vendor sells nothing") plus per-row "Recorded by N" is the
best absence-honesty on the site. Apply the same pattern to the trainers surface
(t_399a6219 round) verbatim.

**WHITE (discarded):** 120-req/60s page rate limit tripped during this round —
self-inflicted by double gap-probe sweeps from one IP; a real six-tab browsing session
sustains ~2 pages/sec before seeing it. `Ambiguous zone: this area` main-line wording
(above). `/vendors` renders all 68 rows on one page while the API paginates at 50 —
68 rows is fine; revisit if the vendor census grows.

## 8. Verdict

**PASS (GREEN).** 0 RED / 1 YELLOW / 1 GREEN / 3 WHITE. Deploy-SHA gate MATCH;
BLESS probes reproduced exactly on the re-integrated tree; all §6 vendors acceptance
criteria measured clean (parity, D5=B grounding 238/238, honest empty/vendor states,
EG attribution + layer-build labels, detector 0-0 on both vendors pages, density
budget regression gate green). The 503 surfaces judge as honest. Vendors surface is
**verified live by content** at ab0feff, build 1.60.1.71619.

FEATURES §4 line 339 ("Vendors / trainers … wait-for-data") — this round clears the
vendors half; the trainers half (t_399a6219) still gates the flip, per the card. Not
flipped here.

Check count this round: ~40 (gate, 6 table probes, 5 page↔API parity sweeps, 3 detector
runs ×2 widths, 9+17 tests, 100-cell gap probe, 4 omnibar/ask probes, subresource sweep).

— dwight, QA lead. 2026-12-23 (EST).
