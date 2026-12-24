# QA-UX-ROUND-04 — Grandma re-attack on the round-03 fixes (sketches + server)

- **Round:** 04 (re-verification of round-03 REDs; owner direction: polish until "a grandma could use it")
- **Date:** 2026-12-22, ~12:15–12:35 EST
- **Reviewer:** adversarial UX probe, skill `adversarial-ux-test`; **same persona as round 03**
- **Persona:** **June Hensley, 71**, retired school secretary. WhatsApp, phone calls, newspaper crossword. No shortcuts, no bookmarks, no devtools, no patience. One task: **"look up Thunderfury by name and tell me what the page says about it."** Give-up line: *"if I can't figure it out in 10 seconds I'm going back to my notebook."*
- **Core task under test:** find the item by name only and understand what the page says about it — zero prior knowledge of the site or WoW internals.
- **Targets tested (all live):** sketches `004-dark-ask-omnibar`, `005-item-detail`, `006-spell-detail`, `007-search-results`, `008-ask-history`, `009-corrections` at `http://127.0.0.1:8130/` (static server started by me — it was down); built-in server `http://127.0.0.1:8123` (process running since 12:01, serving 3d9a0bd + 56c02e6; `/items/19019`, `/items/4977`, `/items/999999`, `/search?q=robes|thunderfury|thunderfurry`); API `/api/v1/*`; icon sidecar `:8125`.
- **Build under test:** 1.60.1.71542, enUS, hotfixes applied, exported 2026-12-22T01:34:11Z. Round-03 fixes: `3d9a0bd` (server badge green), `56c02e6` (honest totals, decoded enums, 24px links), sketches (untracked, mtimes 11:38–11:41).
- **Method:** real Chromium via CDP at real viewports (1440×900 and 390×844, `mobile=False` so `innerWidth` is 390; viewport re-applied after every navigation), per-key `Input.dispatchKeyEvent` typing, real Enter (`keyDown`+`char`+`keyUp`), real mouse clicks at `elementFromPoint`-proven coordinates (never synthetic `.click()`), `Input.dispatchMouseEvent` hover for row/tooltip states, computed-style + DOM geometry inspection, WCAG contrast computed two ways (declarative token math and Pillow pixel-sampling of the rendered screenshot), `curl`/HTTP ground truth for server pages and link targets. 42 screenshots in `/home/ian/.hermes/cache/scratch/qa4-*.png`; probe data in the workspace (`/home/ian/.hermes/kanban/boards/notthott/workspaces/t_314efa2c/`).
- **Nothing of mine was committed.** This report is the only file I wrote in the repo.

---

## Per-RED verdict table (round-03 REDs, my own probes)

| Round-03 RED | Verdict | One-line evidence | Evidence path |
|---|---|---|---|
| **RED-1** header `#mq` + ASK pill dead on 005/006 | **DEAD** | On 005 and 006 real typing shows live dropdown rows; real Enter navigates to the record; pill flips SEARCH↔ASK; real pill click submits (→ 007 results for a search, → 008 for a question) | `qa4-04-005-mq-typing-dropdown.png`, `qa4-05-005-mq-ask-pill.png`, `qa4-06-006-mq-typing-dropdown.png` |
| **RED-2** Rare `#0070dd` / Epic `#a335ee` fail AA on dark | **DEAD** | New tokens `#3d8fe8` / `#b06ae8`: token math 5.43/5.24 on `#14161a`, 5.22/5.03 on `#181a1f`, 5.78/5.58 on `#0d0e11`; pixel-sampled rows 5.71–6.12 (Rare) and 5.76–5.79 (Epic), hover 5.22/5.09, tooltip 5.29–5.58 — all ≥ 4.5 | `qa4-07/08/09-007-robes-*.png`, `contrast_qa4.json`, `robes_*.json` |
| **RED-3** nav/breadcrumb links are `href="#"` | **DEAD** | **0** `href="#"` (or `javascript:`) anchors across 004–008; nav Items→007, Ask→008 live (real clicks tested); Spells/Sources plain `<span>`; 005 crumb Items real link (38×30) → 007; 007 Home real link (41×30) → 004; all 14 resolved targets return HTTP 200 | `red3_anchors.json`, `qa4-04/05/06-*` |
| **RED-4** 390px overflow + text-on-text collisions | **DEAD** | No horizontal overflow at 390: 004 scrollWidth 390 = clientWidth 390; 005/007 scrollWidth 375 = clientWidth 375 (15px scrollbar, *not* overflow); overflow elements 0; visible-text collision count **0** on 004/005/007 (and 006/008) | `red45.json`, `red4_390_visible.json`, `qa4-11-*-phone390.png`, `qa4-12-005-phone390-geo.png` |
| **RED-5** visible text below 11px (10.5px) | **DEAD** | Smallest computed font size on 005/006/007 is **11px**; zero 10.5px elements (5/8/9 elements under 12px respectively, all ≥ 11) | `red45.json` |
| **RED-6** jargon placement (plain first, provenance behind disclosure; no raw enums / `limit=20` / `client:ItemSparse` in reading path) | **NOT DEAD (partially fixed)** | Big items fixed (header chip→Details drawer closed; `client:ItemSparse` chips behind row-click disclosure; `limit=20` token gone; Class/Subclass/Quality decoded; 008 API panel behind closed *How this works*). Residual: **005 grid still prints `Inventory type 13`, `Material 1`, `Icon file ID 135349`**; **006 Template-variables table still shows `client:SpellEffect`** in the default view; hero/footer still print `build 1.60.1.71542 · hotfixes applied`; 007 typo empty state still says `shorter stem — ranking is exact name → …` | `qa4-20-005-scrolltop-desktop.png`, `qa4-20-006-scrolltop-desktop.png`, `qa4-22-007-typo-empty.png`, `red6_text.json` |

**New this round:** 1 RED (record-page landing scroll hides the heading on phones / breadcrumb everywhere), 1 re-opened residual RED (RED-6), 1 YELLOW catch-all (dark-mode server badge + sub-24 controls + micro-jargon), 0 GREEN.

---

## Step 3 — The rant (in character, after the fixes)

> **June Hensley's second look at "Notthott"**
>
> My grandson left the page open for me again and said "Gran, they fixed it."
>
> **Well, they did fix it.** I'll give them that. The little box at the top of the sword page — the one that sat there like a brick last time — now **works**. I typed "thunderfury" in it and a list dropped down, and when I pressed Enter it took me where I wanted to go. The green pill even changes to "ASK" when I write a question, and pressing that works too. And the menus! I clicked "Items" and it went to the items. I clicked "Home" on the results page and it took me home. Nothing on the page just sits there any more. The results page says "Reported from the pinned export, not guessed" and "7 matching records … this is the complete match set" — that's a sentence, not "limit=20". Good. The "Class" row says **Weapon** now and "Subclass" says **Sword**, where it used to say 2 and 7. Thank you.
>
> **And my phone is a different phone.** No more dragging the page sideways like a bus ticket. The names don't sit on top of the numbers any more. The sword's writing is all in one column and I can read it. Whoever did that has a grandmother too.
>
> **But here's what happened when I tapped the sword.** I'm on the list on my phone, I tap *Thunderfury, Blessed Blade of the Windseeker*, and the sword's page opens — **halfway down**. The big orange name and the little picture have gone up *underneath* the top bar. What I see at the top is the middle of the description and a grey box that says "item · 19019". I had to push the page back up to see what I'd tapped. Same on the spell. And the breadcrumb — "Items › Weapon › Thunderfury" — I never see it unless I scroll up myself; the top bar is sitting on it. It's like the page jumps over the title on the way in.
>
> **The small typing is still there, just moved.** Under the table: *"Inventory type 13"*. *"Material 1"*. *"Icon file ID 135349"*. 13 what? One what? I know what a sword is; I don't know what "13" is. They turned "Class 2" into "Weapon" — why not turn the 13 into a word too? The spell page has a table called "Template variables" with orange chips that say *"client:SpellEffect"* on every line. And on the sword card, under "Requires Level 60", there's still *"Pinned export · build 1.60.1.71542 · hotfixes applied"* in little grey letters. I've learned to skip it, but it's still the first thing my eye lands on after the numbers.
>
> **And "How this works" is behind a little arrow now**, which is much better — I didn't open it and I didn't need to.
>
> **VERDICT:** *"Better. The box searches, the menus go somewhere, my phone doesn't slide sideways, and the page talks English about my sword. But when I tap the sword on my phone the page opens with the sword's name hidden under the top bar, and a few of those mystery numbers are still in the table. I'm not ringing my grandson this time — I'm just cross about the top bar."*

---

## Step 4 — Pragmatism filter (character off)

| # | Finding | Verdict | Why |
|---|---|---|---|
| A | Record pages auto-scroll on `?id` load; at ≤720px the 119px sticky header covers the hero title/icon, and at every width the breadcrumb is scrolled behind the nav | **RED** | Any phone user tapping a search result lands with the record's name hidden under the header — the one thing she opened the page to read. Breadcrumb ("where am I") is invisible on arrival at desktop too. Deterministic on 005 and 006. |
| B | Round-03 RED-6 not fully dead: raw `Inventory type 13 / Material 1 / Icon file ID 135349`; visible `client:SpellEffect`; visible tooltip-footer build/hotfix line; "shorter stem / ranking" in typo state | **RED (residual of RED-6, re-opened)** | Same defect class the round-03 ticket described; the remaining raw numbers sit in the primary field grid and the spell table, not behind a disclosure. |
| C | Server badge loses contrast in `prefers-color-scheme: dark` (2.65:1) | **YELLOW** | Real WCAG AA miss, but only on the dark-scheme rendering of the explicitly-labelled read-only server slice; light scheme is fixed (5.34:1). |
| D | Interactive controls still under 24px tall (not links): SEARCH pill 70×20, Details 80×22, `#mq` 207×23, 008 "Run the three examples" 157×18 | **YELLOW** | Link targets claimed fixed — and they are. These are buttons/inputs, 1–6px short; mouse-fine, touch-marginal. |
| E | 007 typo empty state still uses `shorter stem` / `ranking is exact number → exact name` (checklist 4b micro-jargon) | **YELLOW** | Only on the mistype path; recovery chips are there. Folded into the YELLOW catch-all. |
| F | Server item page still prints raw `Inventory type 13 / Material 1 / Icon file ID 135349` and the 32-char build hash banner | **YELLOW** | Known round-03 YELLOW #8, unchanged; server page is a labelled slice. Note carried forward. |
| G | 008 still shows "single-turn" tag + "deterministic · no LLM" in footer/composer | **WHITE** | Outside the main reading path and the API/CLI panel is now correctly hidden. |
| H | "Sources"/"Spells" are plain text beside live Items/Ask links; 390px header wraps "Sources" to its own row | **WHITE** | Deliberate (no destination yet) and looks fine; not a dead control. |
| I | "?" placeholder tiles still read as broken images | **WHITE** | Round-03 WHITE-1, owner-approved glyph; unchanged. |
| J | Ask-miss is still a dead end (no suggestions/links) | **Status only — owned by another card** | Re-verified; not filed here. |

---

## Step 4b — Re-verification in detail (probe results)

**Gate / starting state.** `sketches/` untracked, mtimes 11:38–11:41; static server on `:8130` started by me; `:8123` listening (PID 5935, started 12:01:32, i.e. after `3d9a0bd` 11:39 and `56c02e6` 11:40). At the start of my pass HEAD was `02858e5` (`56c02e6` is its parent); during the pass another worker committed `ed88068` and left modified files (`cli.py`, `schema.py`, `server.py`, `openapi.yaml`, two tests) — none mine, none touched. The running server still reflects the round-03 fixes; my probes of `:8123` were against that process.

**Core task, 1440×900 (zero prior knowledge, click count).** Home → click the search box → real keys `thunderfury` → 7 rows (first: Thunderfury, Blessed Blade of the Windseeker #19019) → real click row → `005-item-detail/index.html?id=19019`. **2 clicks**, under the 5-click rule. Read aloud: *"Thunderfury, Blessed Blade of the Windseeker — Weapon · Sword · Legendary — Item Level 80 — Requires Level 60."* Screenshot `qa4-01/02/03`. Header `#mq` on 005/006 and nav links now work (RED-1/RED-3 below).

**Core task, 390×844 (the phone path).** Home → tap search box (231×43) → keys `thunderfury` → 7 rows, first row 134px tall, tappable → tap → lands on `005?id=19019` at **scrollY 150** with the h1 at y 78–122 **under the 119px sticky header** (`elementFromPoint(h1 centre)` = `DIV.nav-inner`). See RED-A. Everything after the hidden header is readable (Name field repeats the name). Screenshots `qa4-24-004-phone-typed.png`, `qa4-24-004-phone-landed-005.png`.

**RED-1 (005 and 006 header box + ASK pill).** On 005: click `#mq` (439,26; 207.6×23) → typed `thunder` → dropdown shown, **8 rows** (Thunderbrew's Boot Flask #744 → Thunder Clap #6343) + "View all search results →"; real Enter → `005-item-detail/index.html?id=744`, h1 "Thunderbrew's Boot Flask". Typed `thunderfury` → 7 rows, first **#19019**; Enter → `005-item-detail/index.html?id=19019`. Typed `what is thunderfury?` → pill text **ASK**, class `mpill ask`, 0 rows (ask mask row); real click pill (590.8,26; 45×20) → `008-ask-history/index.html?q=what%20is%20thunderfury%3F`. Typed `thunderfury`, pill **SEARCH**; real click (578,26; 70×20) → `007-search-results/index.html?q=thunderfury`, 7 results. On 006: identical (8 rows for `thunder`; Enter → 005?id=744; ASK pill → 008?q=…). Screenshots `qa4-04/05/06`.

**RED-2 (Rare/Epic contrast).** Tokens changed in 004/005/006/007/008/009 (`QUAL`, `QUAL_COLORS`, CSS vars): Rare `#3d8fe8`, Epic `#b06ae8`. Declarative: Rare 5.43 (`#14161a`) / 5.22 (`#181a1f`) / 5.78 (`#0d0e11`); Epic 5.24 / 5.03 / 5.58 (old tokens 3.76/3.62/4.01 and 3.71/3.57/3.95 — confirmed dead). Pixel-sampled `007?q=robes`: Rare rows 5.71, 5.77, 5.88, 5.96, 5.99, 6.12; Epic rows 5.79, 5.78, 5.76 (surface ≈ rgb(21,22,26)); hovered row on `#181a1f` (24,26,31): Rare 5.22, Epic 5.09; hover tooltip epic name rgb(176,106,232) on gradient (13,14,17)–(19,21,25): **5.29–5.58**. Every measured pair ≥ 4.5. `contrast_qa4.json`, screenshots `qa4-07/08/09`.

**RED-3 (dead links).** Anchors collected on 004–008 after render: total 2 / 4 / 3 / 10 / 1; **deadHrefs 0** on every page. Nav: 004 `A:Items → ../007-search-results/index.html`, `SPAN:Spells` (`.nolink`), `A:Ask → ../008-ask-history/index.html`, `SPAN:Sources`; 005 breadcrumb `A:Items` (38×30 box, real click at scroll top hit `A` → `007-search-results/index.html`), `Weapon` and record name plain text; 006 `Spells` and name plain (no crumb link); 007 `Home` (41×30, real click → `004-dark-ask-omnibar/index.html`), `Search` and `“thunderfury”` plain; 008 `Items` live, `Ask` current page plain. Real clicks: 004 nav Items → 007; 007 nav Ask → 008. All 14 unique resolved hrefs return **HTTP 200**. `red3_anchors.json`.

**RED-4 (390px).** `mobile=False, 390×844`: 004 innerWidth 390 / clientWidth 390 / scrollWidth **390**, collisions 0, overflowing elements 0. 005 inner 390 / client 375 / scrollWidth **375**, collisions 0, overflow 0. 007 inner 390 / client 375 / scrollWidth **375**, collisions 0, overflow 0. 006 and 008 also 375/375 with 0 collisions/overflow. **Honest note on the card's wording "scrollWidth == 390":** 005/007 report 375 because a 15px classic vertical scrollbar takes layout width (`clientWidth` 375); `scrollWidth == clientWidth` and no element's right edge exceeds `innerWidth`. My first (more naive) collision scan flagged hidden-drawer text and line-box edges; the refined visible-only text-node range scan (skip `display:none`/clipped ancestors, `elementFromPoint` hit test, 22/34/49 text rects) reports **0** collisions. Screenshots `qa4-11-004/005/007-phone390.png`, `qa4-12-005-phone390-geo.png`.

**RED-5 (font sizes).** Computed-size histograms at 1440: 005 `{11:2, 11.5:3, 12:14, 12.5:2, 13:13, 13.5:10, 14.5:1, 15:10, 15.5:1}`; 006 `{11:5, 11.5:3, 12:15, 12.5:1, 13:15, 13.5:5, 14.5:8, 15:2, 15.5:1}`; 007 `{11:1, 11.5:8, 12:10, 12.5:8, 13:6, 13.5:10, 14.5:7, 16:2, 17:1}`. Smallest is **11px** on all three (005 `SEARCH` pill + tt-prov; 006 pill + tt-prov + `client:SpellEffect`; 007 `DEPRECATED`). No 10.5px. `red45.json`.

**RED-6 (jargon placement) — fixed vs residual.**
- *Fixed:* header build chip is now a `Details` button (aria-expanded false); the drawer measures **0px high**, `max-height:0`, `overflow:hidden` → hidden (body `innerText` still includes it because it isn't `display:none` — do not mistake that for visibility). 005's 9 `.prov` chip blocks are `display:none` until a field row is clicked; the `client:ItemSparse.*` tokens are not in the default view. 007 cap note: capped `Showing 20 of 89 matching records — at most 20 are shown per search…` (no `limit=`); uncapped `7 matching records in the export — this is the complete match set, not the first page of a longer list.` Class → `Weapon`, Subclass → `Sword`, Quality → `Legendary`; CTA caption → "A person reviews it first — nothing on this page changes on its own."; the chip row is labelled `Demo records:`; 008's `GET /api/v1/ask…`/`session_mode` panel is inside `<details>` (open:false) "single-turn How this works — each question stands on its own"; 009's "How this works" is closed.
- *Residual (visible, default view, 1440):* 005 field grid rows `Inventory type → 13`, `Icon file ID → 135349`, `Material → 1` (screenshot `qa4-20-005-scrolltop-desktop.png`); 006 Template variables table rows show `client:SpellEffect` ×3 (screenshot `qa4-20-006-scrolltop-desktop.png`); 005/006 tooltip card footer `Pinned export · build 1.60.1.71542 · hotfixes applied` and page footers `build 1.60.1.71542 · enUS · hotfixes applied` (005/006/007); 007 typo state `Check spelling, or try a shorter stem — ranking is exact number → exact name → names starting with it → names containing it` (`qa4-22-007-typo-empty.png`, `red6_text.json`).
- **Verdict: NOT DEAD** — the headline complaints are fixed, the placement rule is not yet fully applied.

---

## Step 4c — YELLOW batch spot-check

| Claim | Result | Evidence |
|---|---|---|
| Server badge green ≥ 4.5:1 | **PASS in light** — declared `#146c2e` on `rgba(20,108,46,.133)` over white = **5.34:1**; rendered badge bg pixel `(224,235,227)` (the exact composite), glyph pixels near `#146c2e` (88 px within ±25), deepest glyph pixels 5.05–6.98:1. **FAIL in `prefers-color-scheme: dark`** — page declares `color-scheme: light dark` but has no dark palette; canvas (18,18,18), badge bg (18,29,21), glyph (20,108,46) = **2.65:1** (declared 2.63) | `qa4-23-server-item-light.png`, `qa4-23-server-item-dark.png`, `contrast_qa4.json`, `server_item.json` |
| 24×24 link targets | **PASS for links** — 005 crumb `Items` 38×30; 007 `Home` 41×30; server result links 952×35; server item `Search` 59×34, `JSON` 47×34; 005/006 footer demo links ≥ 28px tall. **Residual controls** <24: `SEARCH` pill 70×20, `Details` 80×22, `#mq` 207×23 (005/006); `Details` 84×22 (007/008); `Run the three examples →` 157×18 (008) | `red45.json`, `server_item.json`, browser target census |
| Search-field select/clear | **PASS** — clicking `#q` with `?q=thunderfury` selects the whole value (`selectionStart 0, selectionEnd 11`); typing `worn` **replaces** → `?q=worn`, 20 results. Clear `×` is 28×28, visible only with a query; real click → value `""`, URL drops `?q`, focus returns to `#q`, clear hides | browser probe 12:26, `qa4-11-007-phone390.png` |
| Enter submits on 008 | **PASS** — real Enter in `#q` → **1 turn**, "AMBIGUOUS item.fact … 3 possible matches", three linked candidates (#19019, #289294, #17802) | `qa4-18-008-after-enter.png` |
| 006 placeholder count | **PASS** — headline `Spell · 3 shown of 5 template variables found · subtext empty`; lists all five distinct placeholders `$s2 $s1 $x1 $27648s1 $d` | `qa4-20-006-scrolltop-desktop.png` |
| Server `/search` honest total + decoded enums | **PASS** — `q=robes`: `Showing 20 of 89 matching records (cap 20). Refine…` (89 = API total); `q=thunderfury`: `7 results — the complete match set.`; `q=thunderfurry`: `No matches.`; `/items/19019`: `Quality Legendary (5)`, `Class Weapon (2)`, `Subclass Sword (7)`; `/items/4977`: `Required level 0 (no minimum level)`; `/items/999999`: `Not available — No item record with ID 999999.` | `curl`, `qa4-16-server-search-desktop.png`, `qa4-16-server-item-desktop.png` |
| Ask-miss dead end | **STILL OPEN — owned by another card (not filed)** — 004 `how do I get Thunderfury?` → "No match in build 1.60.1.71542 … Reported, not guessed." trace chips `query/build/hotfix/reason · no matching item`, **zero links/suggestions**; 008 via `?q=` shows the same NOT FOUND turn with zero links | `qa4-19-004-ask-miss.png` |
| 005/006/007/008/009 dev panels | **PASS** — 005/006 drawer `max-height:0`; 008 API panel inside closed `<details>` (`open:false`, no `GET /api`/`session_mode` in the visible first screen); 009 "How this works" closed | `qa4-17-008-load-desktop.png`, browser `details.open` |

---

## Step 5 — Tickets (max 10; RED + GREEN full tickets, YELLOW one catch-all)

### RED-A — Record pages open scrolled: on a phone the item/spell name is hidden under the sticky header; the breadcrumb is hidden on arrival at every width
> *"I tapped the sword and it opened halfway down — the sword's name had gone up under the top bar. I had to push the page back up to see what I'd opened."*

- **What:** `005` and `006` call `document.querySelector('.hero').scrollIntoView({ block: 'start' })` on every load that has an `?id` param (`005-item-detail/index.html:497`, `006-spell-detail/index.html:493`) with `.hero { scroll-margin-top: 64px }` (`005:71`, `006:70`). The sticky nav is **53px** at 1440px but **119px** at ≤720px (the mobile header wraps to three rows). So:
  - At **390×844**, real tap from `004` → `005?id=19019`: `scrollY 150`, nav 119px, **h1 y 78–122**, `elementFromPoint(h1 centre)` = `DIV.nav-inner` → the tooltip icon + name are under the header. Real tap from `007?q=thunderfury` → `006?id=21992`: `scrollY 119`, **h1 y 78–101**, hit = `DIV.nav-inner`. Same for 007 → 005 (`scrollY 150`).
  - At **1440×900**: hero lands at y 64 (below the 53px nav, h1 visible), but the breadcrumb is scrolled behind the nav: 005 crumb y 14–44, 006 crumb y 24–44, `crumbVisible:false` on both (005 deep link `scrollY 75`; 006 via real click `scrollY 65`).
- **Why it matters:** the phone path is the persona's path; the first thing she sees after tapping a result is a page with no heading, just the middle of the description. The breadcrumb ("Items › Weapon › Thunderfury") — the only "where am I / how do I go back" affordance in the page body — is never visible on arrival at any width.
- **Evidence:** `qa4-15-006-phone-via-click.png`, `qa4-15-005-phone-via-click.png`, `qa4-24-004-phone-landed-005.png`, `qa4-14-005-desktop-landing.png`, `qa4-14-006-desktop-landing.png`, `landing_geo.json` (005 desktop `scrollY 75, crumbY 14, navH 53`; 005 phone `scrollY 150, h1 y 78–122, hit DIV.nav-inner`; 006 phone `scrollY 119, h1 y 78–101, hit DIV.nav-inner`; 004→005 phone confirmed `scrollY 150, navH 119`).
- **Fix:** make the landing offset match the sticky header at each breakpoint — under the existing `@media (max-width: 720px)` set `.hero { scroll-margin-top: 132px }` (119 + breathing room) and at desktop leave the hero where it clears the nav **without** scrolling the crumb off (either `scroll-margin-top: 64px` plus scroll the page to `.crumb`, or simply don't auto-scroll on first load — the page is short). Add a probe: after a real tap from `007`, `getBoundingClientRect().top >= nav.bottom` for `h1` at 390 and 1440, and `crumb.bottom > nav.bottom`.

### RED-6b — Round-03 RED-6 residual: raw IDs and `client:SpellEffect` still in the primary reading path; provenance line still in the card
> *"Inventory type 13. Is that a phone number too? And what's a 'SpellEffect'?"*

- **What (visible with no interaction, at 1440×900 unless noted):**
  1. **005 field grid** prints `Inventory type → 13`, `Icon file ID → 135349`, `Material → 1` — raw codes with no words, directly under rows that now correctly decode `Weapon`, `Sword`, `Legendary`. Same three values on the server item page (`/items/19019`).
  2. **006 Template variables** table prints a `client:SpellEffect` chip on all three default visible rows (`$s1`, `$s2`, `$x1`) — the same provenance-token class that was hidden on 005; the table is a default-visible panel, not behind a disclosure.
  3. **Hero tooltip card footer** on 005 and 006 still prints `Pinned export · build 1.60.1.71542 · hotfixes applied`; page footers on 005/006/007 print `build 1.60.1.71542 · enUS · hotfixes applied` (the header chip is now behind `Details`, good — this line is not).
  4. **007 typo empty state** still says `Check spelling, or try a shorter stem — ranking is exact number → exact name → names starting with it → names containing it` ("stem"/"ranking" are developer words on the recovery screen a mistyping grandma sees).
- **Already dead (re-verified):** header build chip → `Details` disclosure (drawer 0px/max-height 0); 005 per-row `client:ItemSparse.*` chips behind row click (9 `.prov` blocks display:none); `limit=20` token removed (capped: "Showing 20 of 89… at most 20 are shown per search"; uncapped: "7 matching records… complete match set"); Class/Subclass/Quality decoded; CTA caption plain; `Demo records:` label; 008 `GET /api…`/`session_mode` inside closed `How this works` details; 009 `How this works` closed.
- **Evidence:** `qa4-20-005-scrolltop-desktop.png`, `qa4-20-006-scrolltop-desktop.png`, `qa4-22-007-typo-empty.png`, `red6_text.json` (visible text census), `server_item.json` fields list.
- **Fix:** decode or drop the 3 remaining numeric fields from the primary grid (`inventory_type` / `material` / `icon_id` — decode Inventory type to "One-Hand" etc., move Material and Icon file ID into the row disclosure); move the 006 source chip into the row's provenance disclosure (or hide it behind click like 005); move the tooltip-footer build/hotfix line into the `Details` drawer (it is already there); rewrite the 007 typo copy in plain words ("Try fewer letters — the search matches numbers first, then exact names, then names starting with what you typed, then names containing it").

### YELLOW — catch-all ("small stuff that a mouse user won't notice; a dark-mode or phone user will")
1. **Server badge fails AA in dark mode (new):** `#146c2e` on `rgba(20,108,46,.133)` over the dark canvas (18,18,18) = **2.65:1** (declared 2.63), vs 5.34:1 in light. Cause: the server page declares `color-scheme: light dark` but only styles a light composite (`body` bg transparent, body text white). Fix: give the badge a dark-scheme variant (e.g. `@media (prefers-color-scheme: dark) { .good { color:#4cc27a; background:#4cc27a22 } }` or pin `color-scheme: light` on the slice). Evidence `qa4-23-server-item-dark.png`, `qa4-23-server-item-light.png`, `contrast_qa4.json`.
2. **Residual sub-24px interactive controls (not links):** 005/006 `SEARCH` pill 70×20, `Details` chip 80×22, `#mq` input 207×23; 007/008 `Details` 84×22; 008 `Run the three examples →` 157×18. (Link targets are fixed: 005 crumb 38×30, 007 Home 41×30, server links 35 tall, Search 59×34, JSON 47×34.) Add vertical padding to lift the pills/buttons/input to ≥24px. Evidence `red45.json` targets block.
3. **007 typo empty state micro-jargon** (see RED-6b #4) — plain copy.
4. **Server item page still a raw-ish field dump:** `Inventory type 13 / Material 1 / Icon file ID 135349`, 32-char build hash banner, `forever-db v0.2.0` (round-03 YELLOW #8, unchanged). Low stakes (labelled slice) but it is the shareable URL shape.
5. **008 micro-labels:** `single-turn` tag in the summary and `deterministic · no LLM` under the composer remain; the API/CLI panel itself is correctly hidden.

### WHITE (no ticket)
- **WHITE-1 — "Sources" and "Spells" as plain text** beside live Items/Ask: deliberate until destinations exist; reads a little odd to a power user, invisible to the persona. Accepted.
- **WHITE-2 — 390px header wraps "Sources" onto its own line** (Items/Spells/Ask first row, Sources second). No overlap, no overflow; fine.
- **WHITE-3 — "?" placeholder tiles still read as broken images** (carried WHITE-1 from round 03, owner-approved glyph).
- **WHITE-4 — "I want it to work like my notebook."** Discarded, per the filter.

### GREEN
- None new this round. (The round-03 GREEN-1 "Ask miss suggestions" is still open and owned elsewhere; re-verified as a dead end, status only.)

---

## Verdict line

Five of the six round-03 REDs are **verifiably dead in a real browser** — the header search and ASK pill work on both record pages, the Rare/Epic colours clear 4.5:1 as rendered on every dark surface, there is not one `href="#"` left across 004–008, the 390px layout no longer scrolls sideways or collides, and the 11px floor holds. What stands between this and "a grandma could use it": **the record page now opens scrolled past its own heading on a phone and past its breadcrumb everywhere (RED-A)**, and **RED-6 is only two-thirds done — three raw numbers and a `client:SpellEffect` chip are still in the reading path (RED-6b)**. The core task is 2 clicks and the words are right; fix the landing offset and finish moving the meta layer behind `Details`, and June stays out of her notebook.

---

## Compliance / artifacts

- **Read-only for code:** the only repo file written is this report (`docs/evidence/QA-UX-ROUND-04.md`); **nothing staged, nothing committed**. I started the sketch static server on `:8130` (`python3 -m http.server 8130 --directory /home/ian/projects/notthott/sketches`, left running); `:8123` and `:8125` were left as found.
- **Repo state note:** at the start of this pass HEAD was `02858e5` (`56c02e6` + the plan commit; `sketches/` untracked). Mid-pass another worker committed `ed88068` and left uncommitted modifications to `toolkit/notthott/{cli,schema,server}.py`, `openapi.yaml`, `test_openapi_contract.py`, plus untracked `test_quest_slice.py`. I did not touch any of them; the probes above hit the `:8123` process started at 12:01 and the sketches at their 11:38–11:41 mtimes.
- **Screenshots (42):** `/home/ian/.hermes/cache/scratch/qa4-*.png`. Key: `qa4-15-006-phone-via-click.png` / `qa4-15-005-phone-via-click.png` / `qa4-24-004-phone-landed-005.png` (RED-A: title under header), `qa4-20-005-scrolltop-desktop.png` / `qa4-20-006-scrolltop-desktop.png` (RED-6b residual), `qa4-07/08/09-007-robes-*.png` (contrast), `qa4-04/05/06-*` (RED-1), `qa4-11-*-phone390.png` (no overflow), `qa4-23-server-item-light/dark.png` (badge), `qa4-16-server-*.png`, `qa4-17-008-load-desktop.png`, `qa4-18-008-after-enter.png`, `qa4-19-004-ask-miss.png`, `qa4-22-007-typo-empty.png`.
- **Probe data (workspace `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_314efa2c/`):** `red3_anchors.json`, `red45.json`, `red4_390_visible.json`, `red6_text.json`, `landing_geo.json`, `robes_boxes.json`, `robes_normal.json`, `robes_hover_rare.json`, `robes_hover_epic.json`, `server_item.json`, `contrast_qa4.json`, `metrics.js`, `pixel_contrast.py`.
- **Tooling note (not a defect):** `document.title` still shows the harness's horse-emoji prefix; the served `<title>` elements are clean (`Notthott — Item detail …`), per the known harness pitfall. Also note `document.body.innerText` includes the `Details` drawer's text even when closed (drawer is `max-height:0; overflow:hidden`), so visibility claims here come from geometry/`elementFromPoint`/screenshots, not `innerText`.
