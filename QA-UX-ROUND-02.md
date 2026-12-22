# QA-UX-ROUND-02 — Adversarial UX re-attack, power-user lens

- **Round:** 02 (re-attack on the fixed surface)
- **Date:** 2026-12-22, ~11:05–11:20 EST
- **Reviewer:** player-voice UX probe (the veteran-player persona from round 01, first person — no third-party character)
- **Persona:** me. 38, playing since 2005, Thottbot → Wowhead for two decades, guild master / raid leader / theorycrafter. Wowhead muscle memory: type fast, expect sub-100 ms search, keyboard not mouse, read item tooltips sideways, right-click everything, 6 tabs open.
- **Core task under test (unchanged):** "I type an item name, I get the item, everything I need is on that page, and I trust it enough that I don't double-check Wowhead."
- **Targets tested (all live):** sketches `004-dark-ask-omnibar`, `005-item-detail`, `006-spell-detail`, `007-search-results`, `008-ask-history`, `009-corrections` (served at `http://127.0.0.1:8130/`); built-in server `http://127.0.0.1:8123/{,search?q=sword,search?q=thunderfury,items/19019,spells/87}`; JSON API `/api/v1/*`; icon sidecar `:8125`.
- **Build under test:** **1.60.1.71542**, enUS, hotfixes applied, exported 2026-12-22T01:34:11Z. Code head `7f37d39` (`git status`: only `sketches/` untracked; nothing of mine staged or committed).
- **T5 gate (checked before starting, as instructed):** card `t_e5acbc1f` is **done** and carries an orchestrator **BLESSED** comment (#2227) — bare-ID questions answer, ambiguity returns named candidates, headline readable, eval 93/93, suite 133/OK. Gate passed; testing proceeded.
- **Method:** real browser session (Chromium via CDP) at **1440×900**; real keystrokes (`Input.insertText` + `Input.dispatchKeyEvent` for Enter/ArrowDown/Tab/Backspace — the harness's default viewport is 780×380 and its synthetic `.click()` misses handlers, so all navigation here is real key/mouse input); computed-style and DOM inspection; `performance.getEntriesByType('resource')` for request counting; `curl` + Python for API shape and ground truth; screenshots under `/home/ian/.hermes/cache/scratch/qa2-/`. Repo untouched except this file.

---

## Step 3 — The rant (second pass)

Alright. Same six pages, half a day later, and I'll say the thing I didn't expect to say in round two: it mostly works now.

I typed "thunderfury" without touching the mouse and hit Enter. I landed on Thunderfury, Blessed Blade of the Windseeker — the *real* one, #19019, legendary orange, icon on the left, `?id=19019` in the bar. ArrowDown put a selection bar on the top row before I pressed it. Tab from the box walked straight into the list. Middle-click threw item #2035 into a new tab while the results list stayed put. I switched to item 25 and the URL changed, so Back went back. I opened 19019 in one tab and 25 in another and read them side by side, which is literally all I ever wanted from this thing. Two tabs, one item each. That's the move. That's always been the move. It's there now.

The colours stopped lying. Worn Shortsword is white, because it's Common, because the data says `quality_id 1` — the page and its own Quality row finally agree. Spell pages are spell-blue. The banner says "source live API" and means it: I deep-linked item 4977, a record that isn't even in the sketch's sample set, and it fetched it live and rendered it green. Item 17 still shows me its gaps in amber instead of guessing. That note is still the best thing on the site.

And the plumbing complaints are dead: one query is **one** API call now (I watched `performance.getEntriesByType('resource')` — one `/api/v1/search`, that's it; round 01 it was twenty-two). The results page states the truth about the cap: "Showing **20** of **423** matching records"; the small query says "7 of limit=20 rows used — this is the complete match set". The ask box answered "what is the item level of **19019**" — bare ID, no word "item" — with "Item level 80" and a trace chip that links to the record. And the spell answer headline is a goddamn sentence now: "Windwalk — Attack speed increased by 50%, Movement speed increased by 25%", instead of the stack trace from round 01.

So what's still wrong? Two things, one of them new and loud.

First: **the icons.** Not the hiding bug — that's dead, the tiles paint. But look at any query that isn't one of your six demo records. I searched "sword": twenty rows, and **one** of them has an icon. Nineteen are blank grey squares. The console 404s twelve icon requests, because the sidecar only holds six PNGs in the whole world. So "icons visible everywhere" is true of the seven-row thunderfury demo and false of *every real search a player would type*. That's not a Wowhead replacement, that's a wall of empty slots with a frustrating little one-in-twenty tease. Either extract the icons the search actually references, or give me an honest "no icon" glyph — but do not hand me a blank tile and call it a fallback, because a blank tile reads as broken, and "broken" is the word I use right before I leave.

Second, and this is the one that made me swear: **the ambiguous answer still won't take me anywhere.** I asked the homepage's own example question — "what is the item level of Thunderfury?" — and got a beautiful, readable card: three candidates with names, item levels, quality, and the DEPRECATED clone demoted to the end and labelled. Genuinely good. And then I tried to click one. Nothing. They're not links. Three chips of text with `#19019` inside them and not one of them is an `<a>`. The engine hands the page a `candidates` array — kind, id, name, item_level, quality_id, quality, deprecated — and the page ignores it. Meanwhile the *compare* answer links both of its records just fine, so I know you know how. This is the exact failure I filed in round 01: the answer to my question is one click away and you made it a typing exercise. "Which ID is the good Thunderfury" was the homework; now I can read which one it probably is and I still have to retype it.

Everything else left over is small and I'll list it: "Requires Level 0" still prints on four items I found in one search; the record grid still shows `Class 2 / Subclass 7 / Inventory type 13 / Material 1` right under a header that already decoded two of those into "Weapon · Sword"; the spell page still says "3 template variables" over a string with five distinct placeholders in it; and the plain server search page still says "20 result(s), cap 20." while the API now knows there are 423.

**Verdict (one line):** "It's a real reference site now — I can navigate, quote, and two-tab it — and it still can't take me from 'here are three Thunderfuries' to 'here's the one you want' without me typing the number myself."

---

## Step 4 — Verdict on every round-01 RED (died / alive, with evidence)

Each entry names the round-01 repro I re-ran and what happened.

### R1 — "There is no path from search to a record, anywhere" → **DIED**
Re-ran: (a) type "thunderfury" in the 004 omnibar with real keystrokes, Enter; (b) ArrowDown then Enter; (c) Tab from the input; (d) middle-click a row; (e) the same on 007.
- 004 dropdown: 7/7 rows are `<a>` with real hrefs (`../005-item-detail/index.html?id=19019`, `…?id=289294`, `…?id=17802`, `../006-spell-detail/index.html?id=21992`, `…27648`, `…468156`, `…468157`).
- Enter from the omnibar → `http://127.0.0.1:8130/005-item-detail/index.html?id=19019` (screenshot `005-00-item19019-from-enter.png`).
- ArrowDown → `.row.sel` lands on the top row (visible selection bar); Enter opens it (`004-02-arrowdown-selection.png`).
- Tab from the input → `document.activeElement` = `A.row` with href `…id=1727` (a real link, focus reaches the list).
- **Middle-click** on a 004 dropdown row and on a 007 result row → **new page target opened** at `005-item-detail/index.html?id=19019` / `…?id=2035` (verified via `Target.getTargets`, 4→5 pages). This is the six-tab move; it works.
- 007: Enter from the input → `005-item-detail/index.html?id=19019`.
- Answer trace chips: `item · 19019` is an `<a href="../005-item-detail/index.html?id=19019">` in 004's card and `spell · 87` is an `<a>` in 008's card.
- The old "humble server page is the only clickable thing" contrast is gone: the showpiece pages link now.

### R2 — "Result-row icons are fetched, then hidden by a CSS/JS interaction bug" → **mechanism DIED, coverage ALIVE (new finding N1)**
Re-ran: computed styles on every row plus `naturalWidth`.
- 004 dropdown: 7/7 rows `ric display:block`, `<img>` present, `src` = `:8125/<fdid>.png`, `naturalWidth 64`, tile 20×20. Zero hidden. `display:''` bug is dead.
- 007 `q=thunderfury`: 7 rows, 7 icon `<img>`s, all painting (3 item FDIDs + spell 136018 ×4). The round-01 "spells are empty broken boxes" complaint is dead — the search payload's `icon_id` maps every Thunderfury spell.
- 007 `q=sword`: **1 of 20** rows paints an icon. The other 19 are the neutral `.ric` tile (20×20, `linear-gradient` + 1px border, no `<img>`), because the img was removed by `img.onerror` after a **404**. The sidecar holds exactly **6 PNGs** (`132759, 135274, 135349, 135863, 136018, 136235`); `curl` confirms `135327/135321/135350/135317/135328/135351/132938/136243/132109/132223 → 404`. Twelve 404s on one "sword" query. Screenshot `007-01-sword-results.png` shows the wall of blank tiles.
- Verdict: the specific bug (icons fetched then hidden) is fixed; the *user-facing* claim "icons visible everywhere" is false for every query outside the six extracted FDIDs. Filed as **N1 (RED)**.

### R3 — "Quality colour grammar lies on the record page" → **DIED**
Re-ran: load item 25, read computed colour of the hero name, compare with its Quality row and the API.
- Item 25: hero name `rgb(255,255,255)` (Common white), Quality row **Common**, fully consistent with `curl /api/v1/items/25` (`quality_id 1`). Item 19019 stays `rgb(255,128,0)` (legendary). Item 4977 (live deep link) renders `rgb(30,255,0)` (uncommon) — matches the API.
- 006 spell hero name `rgb(143,179,232)` — the same spell-blue the lists use.
- Evidence: `005-01b-item25-switched.png`, `006-01-spell87.png`, `005-03-deeplink-4977-requires0.png`.

### R4 — "The demo records contradict the pinned export; 006 makes zero network calls" → **DIED**
- Item 25 now reads **Common / inventory type 21** (was snapshot "Poor / 13"); item 17 renders its 5 missing fields as "not in export" with the amber note; both banner **`source live API`**.
- 006 fetches: `spell 87` renders from the live API (`source live API`), and `?id=1` (Word of Recall (OLD)) renders "0 template variables · subtext empty / empty — present, no text" live.
- Deep link outside the pinned samples — 005 `?id=4977` — triggered a live fetch and rendered (proof the snapshot is now only a fallback).
- Evidence: `005-01b-item25-switched.png`, `005-04-item17-partial.png`, `005-03-deeplink-4977-requires0.png`, `006-02-spell1-empty.png`.

### R5 — "Ask answers are unreadable" → **DIED (headline)**, and
### R6 — "ambiguity: three bare IDs, no names, no links, DEPRECATED as a peer" → **readability DIED, links ALIVE (new finding N2)**
- Headline: `Tell me about spell 87.` → **"Windwalk — Attack speed increased by 50%, Movement speed increased by 25%"** (was `Subtext (empty); Description … $s1% …`). Screenshot `008-01-spell87-headline.png`.
- Bare ID: `what is the item level of 19019` (no word "item") → **"Item level 80"**, body "Thunderfury, Blessed Blade of the Windseeker — item 19019.", trace `item · 19019` **is a link**. Screenshot `004-05-bare-id-answer.png`.
- Ambiguity: `what is the item level of Thunderfury?` → "3 possible matches" with every candidate named, item-levelled, quality-named, and the DEPRECATED record **last and labelled** ("…DEPRECATED (#17802, item level 80, quality legendary, DEPRECATED)… DEPRECATED records are superseded rows and are listed last"). Readable. Screenshot `008-04-fullpage.png`.
- **But the candidates are not clickable.** `document.querySelectorAll('#card a').length === 0` in 004; in 008 the three `candidate · …` chips are `<span>`s and `turn a` = `[]`. The engine returns a structured `candidates[]` array (`kind,id,name,item_level,quality_id,quality,deprecated`) that neither sketch consumes. Contrast: the **compare** answer *does* link both records (`…?id=25`, `…?id=2362`), so the mechanism exists and simply wasn't wired to the ambiguity branch. Filed as **N2 (RED)**.
- Repro: 004 type the homepage example question → Enter; 008 ask the same. Screenshots `004-04-ambiguity-answer-card.png`, `008-03-ambiguity-full.png`.

### R7 — "Records don't have URLs" → **DIED**
- `005?id=25` and `005?id=17` and `006?id=1` load correctly as deep links; the switcher is three real `<a href="index.html?id=…">`; clicking 25 changed the URL and pushed a history entry; `history.back()` returned to `?id=19019` with the page re-rendered (screenshot `005-02-back-to-19019.png`); middle-click on a row opens a second record in a second tab. Back is alive.

### R8 — "One query costs 22 requests and the site rate-limits itself" → **DIED**
- 007 `q=sword` (20 rows): **1** request to `:8123` (`/api/v1/search?q=sword&limit=20`) — was 1 search + 10 detail reads. 007 `q=thunderfury` (7 rows): **1** API request + 3 icon images. 004 dropdown: **1** API request.
- Honest totals landed: capped query reads "Showing **20** of **423** matching records — the API caps at `limit=20` per query"; uncapped query reads "**7** of `limit=20` rows used — this is the complete match set in the export, not a page of a larger list" (screenshot `007-05-thunderfury-complete-set.png`).
- Colours and icons render in the same pass as the rows — no pop-in, and a rate-limited detail read can no longer strip a row's colour (detail reads are hover-only, cached).
- Caveat (not a defect): a query still issues one static image request per distinct icon FDID to `:8125`; that's the sidecar, not the API, and it does not count against the detail budget.

---

## Step 5 — New findings (triaged)

### N1 — RED — "Icons visible everywhere" is true of the demo set only; real searches paint blank tiles
- **Evidence:** `q=sword` → 1/20 rows with an `<img>`; 19 neutral tiles; 12 icon 404s to `:8125` in one query; sidecar contains 6 PNGs total. Screenshot `007-01-sword-results.png`. (Round 01's T7 blessing flagged "only 1 visible icon on 007" as probably a selector artifact — it was not.)
- **Why RED:** the loudest Wowhead-muscle-memory signal (recognise it by its icon) fails on every query a real player types, and a blank tile reads as a broken image, not as "art not extracted".
- **Fix:** extract the FDIDs the search results actually reference (the pin export knows `icon_id` for every item and spell) into the sidecar, and give unmapped entities a deliberate glyph (question-mark/silhouette tile) instead of an empty box; suppress the console 404 noise at the same time.

### N2 — RED — Ambiguous candidates are readable but still unclickable (the round-01 "homework assignment" survives)
- **Evidence:** 004 `#card a` = `[]`; 008 `turn a` = `[]` for the ambiguous turn; the API's `candidates[]` array is unused by both clients; the compare answer proves the link pattern already exists. Screenshots `004-04-ambiguity-answer-card.png`, `008-03-ambiguity-full.png`.
- **Why RED:** the product's whole promise is "one glance, one click, no second tab". The engine did its half (names, ilvl, quality, DEPRECATED demotion) and the UI throws the clickability away.
- **Fix:** render `candidates[]` as rows (name + item level + quality + `#id`, DEPRECATED labelled) linking to `005/006 ?id=`; reuse the compare-answer trace-chip link code. Optional: Enter/ArrowDown to pick a candidate from the keyboard.

### N3 — YELLOW — the built-in server search page ignores the new `total`/`capped`
- `curl /search?q=sword` renders "**20 result(s), cap 20.**" while `/api/v1/search?q=sword` reports `total: 423, capped: true` and the 007 sketch page correctly says "Showing 20 of 423". The plain page is now the *less* honest surface. Consistency nit, low priority (the sketches are the product).

### N4 — YELLOW — 006 still undercounts template variables and prints raw placeholders
- `006?id=21992` header says "**3** template variables" over a description containing **5** distinct placeholders (`$s1 $s2 $x1 $d $27648s1`); the sentence still shows `$s1%` with the resolved value two rows below (round-01 YELLOW/T8). `spell 1` correctly says 0.

### N5 — YELLOW — `Requires Level 0` still printed literally
- Items 4977, 6802, 6829, 281289 (found inside one `q=sword` result set) all render "Requires Level 0" on `005?id=4977` (screenshot `005-03-deeplink-4977-requires0.png`). 0 means "no requirement"; print "—" or omit the line.

### N6 — YELLOW — half-decoded vocabulary unchanged on the record grid
- `005` grid still shows `Class 2 / Subclass 7 / Inventory type 13 / Material 1` while the header above says "Weapon · Sword · Legendary" and the 007 tooltip says "Weapon · Sword · Rare". Two decoders, one vocabulary; the grid is the one the theorycrafter reads.

### N7 — YELLOW — absent *dimensions* still unannounced
- `005?id=19019` and `006?id=87` contain no "stats / damage / speed / armor / cast time / cooldown / range / school" note and no "not carried in this export" line — while item 17's per-field gap note remains exemplary. The page says `record available` / `Missing: —` and quietly omits the entire reason an item page exists.

### N8 — YELLOW — `009`'s "write path · read-only (blocked)" is still browser-CORS, not a server rule
- Page still prints "write path · read-only (blocked)". Unchanged from round 01: `POST /corrections` returns 200 from curl (HTML responses carry no CORS headers; `/api/v1/*` does), and `toolkit/notthott/server.py` has **no auth path** for the correction endpoints (`grep -n "auth\|Authorization"` → nothing; rate limit `correction: 5`). Not re-probed with a write this round, to avoid mutating the review queue — flagging as still open, evidence from round 01 + current source read.

### N9 — GREEN — keyboard resolution for ambiguity
- The omnibar already has ArrowDown/Enter selection; the ambiguous card has ordered candidates. ArrowDown from the answer card to walk candidates and Enter to open is the same muscle memory, and it's the cheapest possible fix for N2's keyboard half.

### N10 — GREEN — one enum vocabulary everywhere
- The 007 hover tooltip decodes `class_id`/`subclass_id`/quality into "Weapon · Sword · Rare". Reusing that decoder in the record grid, the ask body and the server detail page would kill N6 and the round-01 "honesty applied per-surface" complaint in one move (and the `$s1`-style join work from T8 rides on the same pass).

### WHITE — noise, discarded (recorded so round 03 doesn't re-file them)
- **"🐴 in the tab title."** Round 01's YELLOW was a **probe artifact**: the sketch files contain no emoji (`grep` for the UTF-8 bytes = 0 matches on all nine files), the served HTML `<title>` is clean (`<title>Notthott — Item detail …`), and the 🐴 appears only inside the harness's browser session (`document.title` reads `"🐴 Notthott — …"` for the *page* while the served bytes are clean). Not a product defect — close it. (No favicon is still true: zero `rel="icon"` references, `/favicon.ico` is a 404 — cosmetic.)
- **"The omnibar is below the fold."** Round 01 already discarded this; it reproduces only in the harness's default 780×380 viewport. Same for my first screenshots before I overrode to 1440×900.
- **"The unstyled server pages look broken next to the sketches."** By design — they're the plain vertical slice, and they remain the honest contrast case.
- **Stale code comments in 004/007** ("the export server has no `/api/v1/ask` route yet", "canned answers — FALLBACK ONLY") are now wrong: the live ask route answers and the canned set is dead weight. No user impact; worth a one-line cleanup when someone is next in the file.

---

## Step 6 — Round-01 YELLOW catch-all: status sweep

| Round-01 YELLOW item | Status now | Evidence |
|---|---|---|
| Stale hover tooltip after re-render | **FIXED** | Hovered a 007 row (tooltip up: "Sword of Decay · Weapon · Sword · Rare · Item Level 28 · Requires Level 23"), re-typed the query → rows 0, tooltip hidden. `007-02`, `007-03` |
| Half-decoded vocabulary (`Class 2 / Subclass 7 / …`) | **ALIVE** | `005` grid, N6 |
| `Requires Level 0` printed | **ALIVE** | `005?id=4977`, N5 |
| Missing dimensions silent (no stats / cast time) | **ALIVE** | `005?id=19019`, `006?id=87` have no gap note for stats/dimensions, N7 |
| No total / no paging | **FIXED** (sketches/API) / **ALIVE** (server page) | 007 "Showing 20 of 423"; `/search?q=sword` still "20 result(s), cap 20.", N3 |
| Ask can't take a bare ID | **FIXED** | `what is the item level of 19019` → "Item level 80" + linked trace |
| `009` "read-only (blocked)" framing / no auth | **ALIVE** | Page copy unchanged; server has no auth path, N8 |
| `Quality ID: 1 vs 1` in the compare answer | **FIXED** | Compare now reads "Quality: common (1) vs common (1)" and links both records |
| 🐴 in the tab title | **NOT A DEFECT** (harness artifact — see WHITE) | served bytes/`<title>` clean |
| No favicon | **ALIVE** (cosmetic) | 0 `rel="icon"` refs |
| `008`'s engine-quote panel above the log | **ALIVE but improved** | Now product copy ("This route has no session memory") + the CLI escape hatch; still occupies the prime slot above T1 (`008-05-three-turns.png`) |

**Also verified while I was in there (not complaints):** 008's multi-turn rhythm holds with three turns stacked (T1–T3, T-numbers, per-turn time/latency, build stamps, counters "3 questions / 3 answered / 0 not found", internal scroll container 1690/745). 007's empty state ("No match for 'swordx' … 0 results · reported, not guessed") and its question-hint ("That reads like a **question** — the home omnibar answers these deterministically … This page shows **search** results only") both fire correctly. 009's live value read ("Read live from build 1.60.1.71542 just now. A proposal matching this value is rejected as a no-op.") and its "THIS NEVER HAPPENS" promise copy are intact.

---

## Appendix — measured facts

| Probe | Result |
|---|---|
| 004 omnibar, real typing "thunderfury" | dropdown 7 rows, all `<a>`; `ric display:block`, `img naturalWidth 64`, 20×20 tile, 0 hidden |
| 004 Enter (top row) / ArrowDown+Enter / Tab | → `005-item-detail/index.html?id=19019`; `.row.sel` on row 1; `document.activeElement` = `A.row` |
| 004 / 007 middle-click on a row | new page target at `005-item-detail/index.html?id=19019` / `?id=2035` (Target count 4→5) |
| 004 ask `what is the item level of 19019` | `answered` → "Item level 80", trace `item · 19019` linked to `?id=19019` |
| 004/008 ask `what is the item level of Thunderfury?` | `ambiguous` → 3 named candidates, DEPRECATED last/labelled, **0 links in the card** |
| 008 ask `Tell me about spell 87.` | headline "Windwalk — Attack speed increased by 50%, Movement speed increased by 25%"; chip `spell · 87` linked |
| 008 ask `compare Worn Shortsword and Worn Wooden Shield` | "Quality: common (1) vs common (1)", both records linked (`?id=25`, `?id=2362`) |
| 005 item 25 / 19019 / 4977 / 17 | hero `rgb(255,255,255)` / `rgb(255,128,0)` / `rgb(30,255,0)` / partial+amber note; banners all `source live API`; Quality Common / Legendary / — / not in export; inventory 21 / 13 / — / — |
| 006 spell 87 / 21992 / 1 | hero `rgb(143,179,232)`, live; 21992 header "3 template variables" vs 5 distinct placeholders; spell 1 "0 template variables", empty-vs-missing copy intact |
| 007 `q=sword` | 20 rows, **1** API request, 13 icon requests (12 → 404), 1 `<img>` rendered, cap copy "Showing 20 of 423" |
| 007 `q=thunderfury` | 7 rows, **1** API request, 7 icon `<img>`s, complete-set copy "7 of limit=20 rows used" |
| 004 dropdown query | **1** API request (`/api/v1/search?q=thunderfury&limit=8`) + 3 icon images |
| `/api/v1/search?q=thunderfury` | `count 7, total 7, capped false`; rows carry `quality_id`+`icon_id`; order 19019, 289294, 17802(DEPRECATED), spells 21992/27648/468156/468157 |
| `/api/v1/search?q=sword` | `count 20, total 423, capped true` |
| `/api/v1/ask?q=…` | `answered` for bare-ID and spell questions; `ambiguous` returns `candidates[]` with `name/item_level/quality/quality_id/deprecated` |
| Icon sidecar `:8125` | 6 PNGs total; `135349/136018/135274/135863/136235/132759 → 200`; `135327/135321/135350/135317/135328/135351/132938/136243/132109/132223 → 404` |
| Server pages | `/search` rows link correctly but the count line says "20 result(s), cap 20." (ignores `total`); `/items/19019` and `/spells/87` render fields + provenance, no styling (by design) |
| Console/network | Every page rendered its expected DOM (no partial renders). Observed network noise: 12 icon 404s on one `q=sword`, plus 009's deliberate `/corrections` probe. No JS exception surfaced in any probe. |
| Harness caveats worth recording | Default viewport 780×380 (clicks below y=380 silently miss → always re-apply `Emulation.setDeviceMetricsOverride` after navigation); the 🐴 tab-title prefix is injected by the harness, not the product; synthetic `rawKeyDown`-only Enter does not trigger implicit form submission — use `keyDown`+`char` (008's composer works fine with a real Enter). |

**Screenshots** (all under `/home/ian/.hermes/cache/scratch/qa2-/`): `004-00-initial`, `004-01b-dropdown-icons-1440` (7/7 icons visible), `004-02-arrowdown-selection`, `004-04-ambiguity-answer-card` (unlinked candidates), `004-05-bare-id-answer`, `005-00-item19019-from-enter`, `005-01b-item25-switched` (white Common), `005-02-back-to-19019`, `005-03-deeplink-4977-requires0` (Requires Level 0), `005-04-item17-partial`, `006-01-spell87`, `006-02-spell1-empty`, `007-01-sword-results` (19 blank tiles), `007-02-hover-tooltip`, `007-03-stale-tooltip-after-rerender` (fixed), `007-04-question-hint`, `007-05-thunderfury-complete-set`, `008-01-spell87-headline`, `008-02-ambiguity-008`, `008-03-ambiguity-full`, `008-04-fullpage`, `008-05-three-turns`, `009-01-corrections`, `server-01-search-sword`, `server-02-item-19019`, `server-03-spell-87`.

**Read-only compliance:** no code, sketch, test or server process was modified; the only file written is this report; nothing staged or committed (`git status` shows only the pre-existing untracked `sketches/`). The two demo servers (`:8123`, `:8125`) and the static sketch server (`:8130`) were left running as found.
