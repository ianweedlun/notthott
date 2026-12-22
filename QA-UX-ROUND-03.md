# QA-UX-ROUND-03 — Adversarial UX grandma round (technophobe lens)

- **Round:** 03 (owner direction: polish until "a grandma could use it")
- **Date:** 2026-12-22, ~11:20–11:55 EST
- **Reviewer:** adversarial UX probe, skill `adversarial-ux-test` **default persona** (round 01/02 were the Wowhead power-user; this round is the hostile technophobe the skill defines).
- **Persona:** **June Hensley, 71**, retired school secretary. Her phone is WhatsApp, a phone call, and a newspaper crossword. No keyboard shortcuts, no bookmarks bar, no devtools, no patience. Eyes: reading glasses + magnifier for small print. One task: **"my friend Marge told me about a sword called Thunderfury — look it up and tell me what the page says about it."** Give-up line: *"if I can't figure it out in 10 seconds I'm going back to my notebook."*
- **Core task under test:** find the item a friend named, by name only, with **zero prior knowledge of the site or of WoW internals**, and understand what the page says about it.
- **Targets tested (all live):** sketches `004-dark-ask-omnibar`, `005-item-detail`, `006-spell-detail`, `007-search-results`, `008-ask-history`, `009-corrections` (served at `http://127.0.0.1:8130/`); built-in server `http://127.0.0.1:8123/{,search?q=thunderfurry,search?q=thunderfury,items/19019,items/940,items/999999,search}`; API `/api/v1/*`; icon sidecar `:8125`. Desktop 1440×900 **and** phone 390×844 (she uses a phone; see RED-4).
- **Build under test:** 1.60.1.71542, enUS, hotfixes applied, exported 2026-12-22T01:34:11Z. Code head `d923ab4` (`git status`: only `?? sketches/` untracked; **nothing of mine staged or committed**).
- **Gate (checked before a single finding):** parents `t_ad2ef773` (round-02 report), `t_4da1608b` (N1 glyph + N2 candidate links), plus the two superseded duplicates, are all **done**. I re-verified both REDs with my own probes before judging anything — see "Gate re-verification" below. I did not test a surface that was being rewritten.
- **Method:** real Chromium via CDP at real viewports (the harness default is 780×380 and its synthetic `.click()` misses handlers — everything here is real mouse coordinates and real key events), per-key `Input.dispatchKeyEvent` sequences for typing/Enter, computed-style + DOM geometry inspection, WCAG contrast computed two independent ways (declarative: colour compositing up the ancestor chain; as-rendered: pixel sampling of the actual screenshot via Pillow), `performance.getEntriesByType('resource')` for request counting, `curl` for ground truth. Scripts in the workspace: `metrics.js`, `pixel_contrast.py`. 32 screenshots under `/home/ian/.hermes/cache/scratch/qa3-/`.

---

## Gate re-verification (both round-02 REDs, my own probes, before any persona judgment)

**N1 — result-row icons/glyph (fixed).**
- `004` dropdown for `q=sword`: 8 rows, **8/8 carry the "?" glyph**, exactly **1** `<img>` (135349.png, `naturalWidth 64`); network to `:8125` = `icons-map.json` + `135349.png` **only** (round-02 measured 13 requests / 12 × 404).
- `007` `?q=sword`: **20 rows, 20/20 with "?" glyph**, 1 `<img>`, same two `:8125` requests. No 404 storm. **Died: confirmed.**
- Honest note carried forward: the glyph is a deliberate owner-approved placeholder (no bulk extraction), but see WHITE-1 for how it reads to a lay user.

**N2 — ambiguous ask candidates clickable (fixed).**
- `004`, real typing `what is the item level of Thunderfury?` + real Enter → card "3 possible matches" with **3 `<a class="row cand">`** in engine order, hrefs `../005-item-detail/index.html?id=19019|289294|17802`, DEPRECATED last and labelled.
- `008`, real typing + **Ask button click** (the grandma path) → 1 turn, AMBIGUOUS card, same 3 linked candidates. **Died: confirmed.**

---

## Step 3 — The rant (in character)

> **June Hensley's review of "Notthott"**
>
> My grandson found me this site. He said "Gran, type the name in the box." So I did.
>
> **Would I use it again?** Yes, and I'm as surprised as you are. Two clicks and Thunderfury was on my screen — I clicked the box, I typed the name, and there was a row with the sword's name on it, so I clicked that. And then you actually *tell me what it is* — "Weapon · Sword · Legendary", "Item Level 80", "Requires Level 60". That's it, that's all I wanted. Marge said it was a legendary sword you need to be level 60 for, and the page says exactly that in words I can read. Nobody had to explain it to me.
>
> **The good, and I'll say it once:** the big writing is big and the words I need are the ones that are big. The sword's name, what it is, the level. That's the page, and it's the first half-inch of it. Whoever did that had a grandmother in mind. The empty state is honest too — I typed "thunderfurry" wrong and it said *"No match for thunderfurry… 0 results — reported, not guessed"* instead of pretending. I like being told the truth.
>
> **Now the ugly, and there are three big ones.**
>
> **One: I typed in the wrong box and the page ignored me.** After I'd read about the sword I wanted to look up the thing Marge mentioned next, so I clicked the little search bar at the top of the page — the one that says "Search, or ask…", the same one from the first page. I typed. Nothing. Not a flicker, not a word, not an error, nothing. I clicked the green "ASK" button beside it. Nothing. I sat there pressing Enter. Nothing. Girls of my generation press things twice and then phone someone. That is the end of the session: **a search box that doesn't search is worse than no search box at all.**
>
> **Two: those menus.** "Items. Spells. Ask. Sources." — four perfectly ordinary words, right where a menu belongs. I clicked **Items**. The page sat there like a lump. I clicked "Home" over the little word "Search" on the results page. Nothing. I don't know what "my machine" is doing, I only know that on every other website in my life, clicking "Items" takes you to the items. Half of the page's furniture is painted on.
>
> **Three: I can't read it on my phone.** I don't sit at a desk, dear. On my phone the sword page has the numbers running straight into a column of grey gibberish that's cut off the side of the screen — "Legendary" and "cl…". The list of results does the same: the names sit *on top of* the numbers. I can drag the page sideways like a bus ticket, but I shouldn't have to, and I can't read it anyway. And up at the top on the first page, "Sources" has slid off the edge entirely.
>
> **And then there's the writing underneath everything.** I'll be fair: somebody has clearly gone out of their way so you know where every number came from, and my grandson says that's the whole point of the site. But I can't read it, and it's everywhere:
>
> - Up in the corner, always: *"Forever · 1.60.1.71542 · enUS · hotfixes applied"*. I don't know what any of those four things are. I don't know what a "hotfix" is. Is it broken? Is it fixed? Is my phone at risk?
> - On the sword page: *"client DB2 · build 1.60.1.71542 · hotfixes applied · icon: client art (display-only)"*, *"source live API"*, *"exported 2026-12-22T01:34:11Z"*, and a column of *"client:ItemSparse.ItemLevel"* on every single line. That last one is what's printed next to the number 80. It's typing, not English.
> - *"Class 2"*, *"Subclass 7"*, *"Inventory type 13"*, *"Material 1"*, *"Icon file ID 135349"*. There's a line right at the top that helpfully says "Weapon · Sword · Legendary" — so why am I looking at a 2 and a 7 further down with no words beside them?
> - A row of naked numbers at the bottom: *"19019  25  17 · partial"* with no label at all. Are those phone numbers? My washing machine settings? I have no idea what I'm supposed to do with that.
> - The results page says *"7 of limit=20 rows used"*. "limit=20" is not a sentence, it's a car part.
> - When I asked it in my own words — *"how do I get Thunderfury?"* — it said "No match", and then a little green chip said *reason · item_not_found*. That's the computer talking to itself. And it didn't even offer to try anything else. Dead end, and off I go to the notebook.
> - On the "Ask history" page the first thing on the screen is a brown box telling me about "GET /api/v1/ask?q=…", "--session session.json" and "session_mode: stateless". I don't know what a session is and I don't know why I'd want one.
>
> **Small print, because my eyes are the thing that really lets me down.** The very small grey writing — the labels beside the values, the little grey chips on the right of every row — is about as tall as a grain of rice on my screen. I got my magnifier out for "client:ItemSparse.ItemLevel". If the writing is too small to read, it doesn't matter how true it is.
>
> **VERDICT:** *"The bit I actually came for is lovely and I found it in two clicks — but the menu doesn't go anywhere, the search box at the top is dead as a doornail, and my phone shows me a plate of overlapping grey typing. I'd ring my grandson and ask him to look it up for me."*

---

## Step 4 — Pragmatism filter (character off; this is the product call)

| # | Complaint | Verdict | Why |
|---|---|---|---|
| 1 | Header search box + ASK pill on record pages accept input and do nothing | **RED** | A 35-year-old busy user hits this too. A visible, labelled search control that silently does nothing reads as "the site is broken" — worse than not having it. In the persona's core path (look up the *next* thing). |
| 2 | Nav menu (`Items/Spells/Ask/Sources`) and breadcrumbs are `href="#"` on every page | **RED** | Same class as #1; the most conventional affordance on the page is decorative. Any user clicks it. |
| 3 | Rare `#0070dd` 3.76:1 and Epic `#a335ee` 3.71:1 item names on dark surfaces | **RED** | Genuine accessibility failure (WCAG 2.1 AA needs 4.5:1 for 14.5px text), measured two ways, on the *primary content* of the results list — 14 of 20 rows on `q=robes`, 7 of 20 on `q=sword`. This is the real defect behind the recurring "vision contrast" nit. |
| 4 | No responsive layout: 390px overflows and collides | **RED** | Every phone user. The persona is phone-only. Caveat stated honestly: the design language is desktop-first and the owner may rule mobile out of scope — if so this drops to YELLOW, but the collision (text on text) is a defect either way. |
| 5 | Text at 10.5px, below the site's own 11px floor | **RED** | Objective: `site-design.md` says "Functional text floor is 11px … meta/mono labels stay ≥ 11px"; 12 elements on 005 and 20 on 007 measure 10.5px. Accessibility (size) is an automatic RED per the skill. |
| 6 | Dev jargon in the primary reading path (whole census below) | **RED** | Terminology is the #1 blocker for this persona and the card explicitly asks whether "provenance/hotfix/build" are comprehensible at this level. Answer: **no — not in the reading path.** The fix is placement, not deletion (provenance is the product). |
| 7 | Green "AVAILABLE" badge 4.24:1 (server item page) | **YELLOW** | Real WCAG AA miss but narrow (4.24 vs 4.5) and low-stakes; folded into the YELLOW catch-all with the exact pair and a fix. |
| 8 | Interactive targets under 24×24 (breadcrumbs 15px tall; server result links 22px) | **YELLOW** | Mouse-fine, touch-marginal (WCAG 2.5.8 AA). |
| 9 | Results field doesn't clear/select the old query when you click it | **YELLOW** | Real friction (typing appends → "thunderfuryworn shortsword" → 0 results) but recoverable, and there is a "Clear search" link on the empty state. |
| 10 | Server pages are a raw DB dump (`class_id 2`, build-banner hash) | **YELLOW** | It is an explicitly-labelled read-only vertical slice, not the product page — but it is the one surface that links/share out of the API, so if a friend ever sends that link, the persona is lost. |
| 11 | Ask miss card is a dead end (no suggestions) while 007's empty state *has* them | **GREEN** | The pattern already exists one page over; stealing it is cheap. |
| 12 | Add a plain-language one-sentence summary at the top of a record | **GREEN** | "A legendary sword. Item level 80. Requires level 60." — the engine already has every field. This is the persona's whole task in one line. |
| 13 | Sketch home has no visible Search button (the dropdown just appears) | **GREEN** | The server page has one; a non-technical user may type and then wait for a button that was never there. |
| 14 | The "?" placeholder icon tiles look like broken images | **WHITE** | Owner-approved honest glyph vs. asset-pack decision; not a defect. Noted only. |
| 15 | "Requires Level 0", "3 template variables" vs 5 placeholders, `/search` ignoring the real total | **YELLOW** | Carried from round 02; `3 vs 5` re-verified this round. Not persona-blocking. |
| 16 | "I want it like my notebook / the internet is too complicated" | **WHITE** | Persona noise, discarded. |

The contrast hint in the card was right, but mis-diagnosed: the *dark palette is fine* — the lowest pair anywhere on the dark pages is 5.77:1 (005/006/007/008/009 all pass). **The two failures are the two quality colours themselves** (Rare/Epic), and the narrower misses are the server's green badge and small type. Details in RED-2/RED-5 and YELLOW.

---

## Step 4b — the checklist the card asked for

**First-glance comprehension of the home page (004, 1440×900).** Big serif headline *"Don't search. Ask."* — contradictory to a lay reader standing in front of a box labelled "Search, or ask a question…", but the box is unmistakable and the example chips ("thunderfury", "worn shortsword", two questions) tell her what to type. She found the box in **under 10 seconds** and typed. She could not tell me what "ASK / SEARCH" pills meant, and the first thing in her eyeline on the far left is "Forever · 1.60.1.71542 · enUS · hotfixes applied". Nav = dead (RED-3). **Pass on the core affordance, fail on the furniture.**

**Core task end-to-end, zero prior knowledge, click count.**
- Sketch home → item page: **2 clicks** (1: the input, 2: the top result row) → `005-item-detail/index.html?id=19019`, name read aloud correctly. Screenshot `15-004-mouse-only-core-task.png`. **Under the 5-click rule.**
- Server home → item page: **3 clicks** (input, "Search" button, first result) → `/items/19019`. Screenshot `03-…`, `04-…`. Also under the rule.
- Ask path (home, question in her own words): `what is thunderfury?` → ASK pill flips, Enter → **3 clickable candidates** (N2 holds). `thunderfury` alone stays in SEARCH mode and shows 7 rows — sane.
- The dead end: `how do I get Thunderfury?` → "No match … reason · item_not_found", nothing tappable. Her friend's phrasing is the most likely phrasing and it's a wall (GREEN-1).

**Empty states.** All honest, none of them dead-looking:
- 004 typo: "No match for “thunderfurry” in build 1.60.1.71542 — 0 results · reported, not guessed." + `All 0 / Items 0 / Spells 0` tabs (`16-…`).
- 007 typo: same sentence + "Check spelling, or try a shorter stem — **ranking is exact ID → exact name → prefix → substring**" + chips ("thunder", "worn", "19019", "Clear search") — good recovery, but "stem"/"ranking" is developer talk and the row above it leaks engine trace chips (`checked · Item`, `ItemSparse`, `SpellName`) (`17-…`).
- Server typo: "No matches." — clean, no suggestion (`18-…`). Server `/items/999999`: "Not available. No item record with ID 999999." (`19-…`). Server `/search` with no query: the form again (`20-…`). All fine for the persona.

**Terminology — the card's explicit question.** Jargon occurrences in *visible* text (`metrics.js` census, case-insensitive, per page): 004 home — hotfix×5, build×2, export×2, deterministic×2, "LLM"×1; 005 item — hotfix×9, build×4, export×3, locale, DB2, oracle, subclass×2, "inventory type", "icon file id", "source live API", "client art", "pinned export", trace; 007 results — hotfix×7, export×4, build×2, "limit="×1, "rows used", deprecated, deterministic×2, "reported, not guessed"; 008 history — build×4, hotfix×5, export×2, stateless×2, session_mode, deterministic×3, LLM×3, provenance; 009 corrections — `corrections.jsonl`, "append-only", "audit log", "no-op", "export not modified", "read path / write path". **Verdict: at this level they are noise — every one of them is real and defensible, and none of them belongs in front of a first-time reader.** The honest move is a plain-language first line with the real thing one click behind it ("Where this came from"). See RED-6.

**Accessibility spot-check.**
- *Contrast:* all dark-surface body/meta pairs pass AA (lowest measured 5.77:1 — the `SEARCH`/`ASK` pills); **Rare 3.76:1 and Epic 3.71:1 fail** (RED-2, computed from `site-design.md`'s own tokens against `#14161a`/`#181a1f`/`#0d0e11` **and** confirmed by pixel-sampling the rendered pixels: epic row 3.71:1, epic hero 3.78:1); server "AVAILABLE" badge `#1a7f37` on `rgba(26,127,55,.133)`/white = **4.24:1** (YELLOW-1).
- *Size:* 005 — 12 text elements at **10.5px**, 12 at 11px, 5 at 12px; 27 elements under 12px, 55 under 14px. 007 — 20 elements at 10.5px (the per-row "item/spell" kind labels), 23 at 11.5px. 006 — 22 at 11px. 008/009 — floor 11–12px. Server pages — 16px base, nothing under 12px (the server is *easier* to read than the showpiece). The 10.5px set breaches the site's own documented 11px floor (RED-5).
- *Targets:* smaller than 24×24 (WCAG 2.5.8 AA): breadcrumb links "Items" (32×15) and "Weapon" (48×15) on 005, "Home" (35×15) on 007; server result links 22px tall ×7, server item page "Search" 46×22 and "JSON" 34×22. The 005/006 header input itself measures **232×15** (YELLOW-2).
- *Text-on-text collisions at 390px:* 005 field values run into the clipped provenance column ("Legendary" + "cl…"); 007 result names overlap the `#19019` chips; horizontal scroll required (scrollWidth 454–576 vs 390) (RED-4).

---

## Step 5 — Tickets (10 max; RED + GREEN get tickets, YELLOW is one catch-all)

### RED-1 — Record pages: the header search box and ASK pill are dead (005, 006)
> *"I typed in the little box at the top and it just sat there. I pressed the green ASK button. Nothing. So I shut the lid."*
- **What:** on `005-item-detail` and `006-spell-detail` the header renders the omnibar (`input#mq`, placeholder "Search, or ask…", **232×15**) and the green `ASK` pill (`span.mpill`, `cursor:auto`). Typing fires no result: per-key `keyDown/char/keyUp` typing → **0 DOM growth, 0 preview rows** after 3s; real Enter → **URL unchanged, no error**; clicking the ASK pill → **URL unchanged**. Same page's live counterpart on `004`/`007` (ids `q`) works, so it is a dead copy of a live component, not a design choice.
- **Why it's the worst finding of the round:** the only search box in the eyeline of anyone who has just landed on a record page, and it silently does nothing. The persona's next action after reading is always "look up the other one".
- **Evidence:** `28-005-header-search-typing.png`, `29-005-item-header-search.png`, `29-006-spell-header-search.png`, `31-005-dead-search-box-evidence.png`; measured: `inputs=1 box=232x15 id=mq | typing -> preview rows: 0 | Enter -> url changed: False`.
- **Fix (pick one, do it deliberately):** wire `#mq` to the same omnibar code path as 004/007 (dropdown + Enter + `/` focus), **or** remove the input and the ASK pill from 005/006 entirely. Never ship a control that looks live and isn't.

### RED-2 — Rare and Epic item names fail WCAG AA on every dark surface
> *"The blue ones and the purple ones I have to squint at. The orange ones are fine."*
- **What:** `#0070dd` (Rare) = **3.76:1**, `#a335ee` (Epic) = **3.71:1** against the panel `#14161a` — below the 4.5:1 AA floor for 14.5px result rows. Failing on `#181a1f` (3.62 / 3.57) and `#0d0e11` (4.01 / 3.95) too. These are the two **most common** qualities in the game: on `q=robes`, **14 of 20 rows** are Rare/Epic; on `q=sword`, 7 of 20. Same tokens paint the item-page hero name (15.5px).
- **Two independent measurements:** (a) computed from the palette in `site-design.md` against the documented surfaces; (b) pixel-sampling the rendered screenshot — epic results row `rgb(163,53,238)` on `(20,22,26)` = **3.71:1**, epic hero on `(18,20,24)` = **3.78:1**. Poor/Common/Uncommon/Legendary/spell-blue all pass (6.4–19.3).
- **Evidence:** `11-007-desktop-thunderfury.png`, `32-007-epic-rare-colours.png`, `33-005-epic-hero.png`; table in the report run (`pixel_contrast.py`).
- **Fix:** keep the Wowhead quality grammar (owner-approved), but give the dark theme AA-safe lightness variants of those two hues and update the token table in `site-design.md` (owner-visible design change). Measured candidates: Rare `#3d8fe8` = 5.43:1 (or `#4a9de8` = 6.28:1); Epic `#b06ae8` = 5.24:1 (or `#bb7ae8` = 6.09:1). One token each; nothing else changes.

### RED-3 — Every nav item and breadcrumb is a dead link
> *"I clicked 'Items'. I clicked 'Home'. The page just sat there."*
- **What:** `href="#"`, no handler, on `004` (Items/Spells/Ask/Sources — clicking "Items" moved the URL to `…#` and changed nothing), `005` (Items, Weapon), `006` (Spells), `007` (Items, Spells, Ask, Sources, **Home**), `008` (all four). The breadcrumb "Items › Weapon › Thunderfury…" is the top-left anchor of the item page and two of its three parts go nowhere.
- **Evidence:** `28…31` screenshots; measured per page: dead links 2 (005), 5 (007), 4 (008), 1 (006); live links on 005 are only the three sample chips (19019 / 25 / 17).
- **Fix:** until those destinations exist, render them as plain text (not links), or point them at something real (Items→`007`, Ask→`008`). A painted-on menu teaches a non-technical user that nothing on the site works.

### RED-4 — No responsive layout: the page collides and overflows at phone width
> *"On my phone the numbers run into a column of grey typing that's sliced off the side, and the names sit on top of each other. 'Sources' has gone right off the edge."*
- **What at a 390×844 layout viewport:** `document.scrollWidth` **476** on the item page and **454** on the results/home pages (viewport 390 → horizontal scroll required on all three). Specific collisions: 005 field values are right-aligned into the provenance-chip column, which is clipped off-screen (`Legendary` + `cl…`; chips reach x=576); 007 result names (`span.n`) reach x=455–558 and overlap the `#id` chips; 004's nav **"Sources"** sits at x=454 (off-screen) and the `/` hint is clipped. No `@media` breakpoint exists in any sketch.
- **Evidence:** `08-004-phone390.png`, `09-005-phone390.png`, `10-007-phone390.png`, `07-sketch-home-phone390.png`; measured overflow elements 2 / 10 / 4.
- **Fix:** one breakpoint (~640–720px): stack the field grid (label above value, provenance chip below or hidden behind a "Where this came from" toggle), let result rows wrap, and collapse the header (drop the build chip, put the nav behind a menu). Scope caveat for the owner: if mobile is explicitly out of scope for the demo, this is YELLOW — but the text-on-text collision happens before any judgement call.

### RED-5 — Text below the site's own 11px floor (10.5px)
> *"Where's my magnifier. That grey writing is a grain of rice."*
- **What:** 10.5px computed: 005 — 12 elements (`build`, `locale`, `hotfixes applied`, `exported`, `record available`, `source live API` labels in the hero metadata block); 007 — 20 elements (the per-row `item`/`spell` kind label in every result). `site-design.md`: "Functional text floor is 11px. Meta/mono labels stay ≥ 11px."
- **Why it matters here:** the offending strings are the meta layer the persona most needs to be able to *skip*, and at 10.5px it's the smallest type on the page while carrying the most jargon.
- **Evidence:** computed-style census on 005/006/007 (`metrics.js`): histograms with `"10.5": 12` (005) and `"10.5": 20` (007).
- **Fix:** raise to 11px minimum (12px for anything with words rather than IDs) — a token/utility change; run `npx impeccable detect` after (the floor is one of its rules).

### RED-6 — Dev jargon sits in the primary reading path (placement, not deletion)
> *"I don't know what a hotfix is. Is it broken? Is it fixed? Is my phone at risk?"*
- **What** (the persona's must-decode list, worst first): the always-on header chip `Forever · 1.60.1.71542 · enUS · hotfixes applied` (004/005/007/…); `007`'s "in build 1.60.1.71542 · enUS · hotfixes applied — reported, not guessed" and "7 of **limit=20** rows used — this is the complete match set in the export, not a page of a larger list"; `005`'s per-row `client:ItemSparse.ItemLevel` chips, `source live API`, `client art (display-only)`, and the CTA caption "Goes to a human review queue. Oracle fields are never overwritten silently."; the raw enums `Class 2 / Subclass 7 / Inventory type 13 / Material 1 / Icon file ID 135349` printed under a header that already decodes two of them; the unlabelled chip row `19019 25 17 · partial` (a `div.switcher` with no heading — the persona read them as phone numbers); the ask-miss trace chip `reason · item_not_found`; `008`'s first-screen panel (`GET /api/v1/ask?q=…`, `--session session.json`, `session_mode: stateless`) and `009`'s `log corrections.jsonl · mode append-only` / "no-op" / `read path · write path read-only (blocked)`.
- **The honest fix (this is why the site exists, so don't delete it):** one plain-language line first, provenance one interaction behind it. Concretely: (a) replace the header build chip with a quiet "Details" that opens the metadata drawer (the drawer already exists on 004); (b) put "Where this came from" disclosure headers on the field-grid source column and default it collapsed at narrow widths; (c) translate the enums the API can already name (Class/Subclass → "Weapon · Sword" is *already* computed on the same page — print the words, keep the numbers in the expanded provenance); (d) drop the raw `limit=20` token from the sentence and keep it in the trace; (e) drop the raw reason enum from the ask miss chip. Evidence: census table in Step 4b; screenshots `05/11/21/22/12/13`.
- **Explicit answer to the card's question:** *"provenance" (never printed as a word on a record page, but its machinery is), "hotfix", "build", "export", "locale" are all noise at this level; "reported, not guessed" is the one honesty phrase already written in plain English — the rest should imitate it.*

### YELLOW — catch-all (one ticket: "small stuff that a mouse user won't notice; a phone user will")
1. **Contrast (narrow miss):** server `/items/19019` green "AVAILABLE" badge — `#1a7f37` on `rgba(26,127,55,.133)` over white = **4.24:1** (AA needs 4.5:1 at 13.6px). One darker green (`#146c2e` ≈ 5.2:1) fixes it. This is the **only** sub-4.5 pair found outside RED-2.
2. **Targets under 24×24 (WCAG 2.5.8 AA):** 005 breadcrumb "Items" 32×15, "Weapon" 48×15; 007 "Home" 35×15; server result links 22px tall (×7), server item "Search" 46×22 and "JSON" 34×22; 005/006 header input 232×15. Give links vertical padding (≥24px hit box).
3. **Search field doesn't clear itself:** on 007 (`?q=thunderfury`) clicking the field puts the caret at the end (selection `[11,11]`) and typing appends — "thunderfuryworn shortsword" → 0 results. There is no "×" clear control inside the field (only a "Clear search" link once you've already got 0 results). Add select-all-on-focus or an × button.
4. **008 composer needs the button:** real Enter in the ask box does not submit (`Ask ↵` button does; verified 1 turn / 3 candidate links). Persona-safe but inconsistent with 004/007, where Enter submits. Make Enter submit.
5. **008/009 developer panels above the content:** `008` leads with the single-turn/CLI/`session_mode` panel and `009` with `log corrections.jsonl`. Move behind a "How this works" disclosure.
6. **`006` template-variable claim (re-verified, still open from round 02):** page says "3 template variables" over a description string containing **5** distinct placeholders (`$s1`, `$s2`, `$x1`, `$27648s1`, `$d`); the 3 rows shown read "not resolved in this view". Either count all distinct placeholders or say "3 shown of 5 found".
7. **Server `/search` page still prints "7 result(s), cap 20."** while the API knows the real total (`capped`/`total` exist); it is the same lie round 02 filed. For this persona "cap" is meaningless either way — prefer "showing 20 of 423".
8. **Server pages are a raw DB dump:** `class_id 2 / subclass_id 7 / quality_id 5`, a "Build banner" with a 32-char hash and `forever-db v0.2.0`. It's a labelled read-only slice, but it is the shareable/quotable URL shape; if a friend sends it, the persona is lost in five seconds.
9. **`Requires Level 0`** on items 4977/6802/6829/281289 (round-02 finding, **not re-verified this round** — listed so it isn't lost).
10. **`Deprecated` wording in the results list:** the third Thunderfury carries a bold `DEPRECATED` inside its name and a plain-English footnote only in the ask card. The results page itself never says what it means; one quiet "superseded" tooltip would do (persona read it as part of the item's name).

### WHITE (no ticket)
- **WHITE-1 — the "?" icon tiles.** The owner-approved honest placeholder painted where an icon isn't known. To the persona it reads as a *broken image* ("why is there an empty box next to every name?"). Not a defect — a deliberate provenance decision — but if a cheap first-glance fix is ever wanted, an *unfilled* neutral slot with no glyph reads less like breakage than a "?" does. Recorded, not filed.
- **WHITE-2 — the 320px tooltip hero card is small on a big screen** and the item name wraps mid-name ("Thunderfury, Blessed Blade of / the Windseeker"). Persona didn't care; the words are all there.
- **WHITE-3 — "Don't search. Ask." contradicts the box labelled "Search, or ask…"** for about two seconds. Persona resolved it instantly by typing. Kept as-is (it's the brand line).
- **WHITE-4 — "I want it to work like my notebook."** Discarded, per the filter.

---

## Verdict line

The core task is genuinely grandma-viable — **2 clicks on the sketch, 3 on the server, name and level readable in plain words** — and the two round-02 REDs are truly dead. What stands between it and "a grandma could use it" is not the content: it's **a dead search box and a painted-on menu (RED-1/RED-3)**, **two quality colours that fail contrast on the exact rows she must scan (RED-2 — the real finding behind the recurring vision nit)**, **a phone layout that collides (RED-4)**, and **a meta layer written for the people who built the site rather than the person reading it (RED-5/RED-6)**. Fix those five and the persona's notebook stays in the drawer.

---

## Compliance / artifacts

- **Read-only:** the only file written in the repo area is this report. `git status` shows only the pre-existing `?? sketches/`; **nothing staged, nothing committed** (HEAD still `d923ab4`). No server code, no process touched; the three demo servers (`:8123`, `:8125`, `:8130`) were left running as found.
- **Screenshots (32):** `/home/ian/.hermes/cache/scratch/qa3-/` — key ones: `09-005-phone390.png` (collision), `10-007-phone390.png` (name/id overlap), `31-005-dead-search-box-evidence.png` (dead box), `32-007-epic-rare-colours.png` / `33-005-epic-hero.png` (contrast), `11-007-desktop-thunderfury.png`, `05-sketch-item-desktop.png`, `16-…`/`17-…` (empty states), `15-004-mouse-only-core-task.png` (2-click path).
- **Scripts:** workspace `metrics.js` (font/contrast/target census), `pixel_contrast.py` (as-rendered pixel contrast), `boxes.json`/`boxes2.json` (frozen geometry).
