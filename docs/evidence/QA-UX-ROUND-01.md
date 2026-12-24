# QA-UX-ROUND-01 — Adversarial UX review, power-user lens

- **Round:** 01
- **Date:** 2026-12-22
- **Reviewer:** player-voice UX probe (the veteran-player persona, first person — no third-party character)
- **Persona:** me. 38, playing since 2005, Thottbot → Wowhead for two decades, guild master / raid leader / theorycrafter. Wowhead muscle memory: type fast, expect sub-100 ms search, keyboard not mouse, read item tooltips sideways, right-click everything, 6 tabs open, private-server-era item DB in my head. Zero patience for slow search, wrong ordering, missing icons, pages that don't answer in one glance, and anything that makes me open a second tab to verify.
- **Core task under test:** "I type an item name, I get the item, everything I need is on that page, and I trust it enough that I don't double-check Wowhead."
- **Targets tested (all live):** sketches `004-dark-ask-omnibar`, `005-item-detail`, `006-spell-detail`, `007-search-results`, `008-ask-history`, `009-corrections`; built-in server `http://10.0.1.104:8123/{,search?q=thunderfury,items/19019,spells/87}`; the JSON API `/api/v1/{search,items,spells,ask,manifest}` at 127.0.0.1 and 10.0.1.104. Icon sidecar `:8125`.
- **Skipped:** nothing — all six sketch dirs existed and were exercised. (001–003, the earlier home-page variants, are superseded and were not re-tested; `compare.html` ignored.)
- **Mid-review race (read this before acting on the API findings):** a sibling card landed `76898d0 "Carry quality_id and icon_id on search hits"` at 10:30 local while this review was running, and the auto-served code now returns `quality_id`/`icon_id` on `/api/v1/search` rows. Every API shape/timing measurement below was re-checked after that commit unless noted; findings that changed status because of it are marked inline (T2, R8/T7). Nothing in the *sketches* moved — the client-side findings (dead-end rows, hidden icons, snapshot drift, waterfall) are all still true of the tree as it stands.
- **Method:** real browser session (Chromium via CDP), real keystrokes (`/`, typing, Enter, ArrowDown), click-path counting, computed-style and DOM inspection, `performance.getEntriesByType('resource')` for request counting, curl + Python for API timing/shape, sqlite read-only against the pinned export for ground truth. Screenshots for every finding under `/home/ian/.hermes/cache/scratch/qa-/`. Repo untouched except this file. Build under test: **1.60.1.71542**, enUS, hotfixes applied, exported 2026-12-22T01:34:11Z.

---

## Step 3 — The rant

So I opened this thing expecting a Wowhead replacement, and the first thing I notice is I can't get to a goddamn item. I type "thunderfury" — fast, fifteen years of muscle memory — the dropdown animates open in about half a second (fine, that's local, whatever), seven rows, orange name, orange name, orange "DEPRECATED", four blue spells. Looks *sharp*, honestly. Better than Wowhead's ad-choked mess. And then I hit Enter.

Nothing.

Not "wrong page", not "loading" — *nothing*. The dropdown closes. The input still says thunderfury. I'm on the same page. So I aim at the row with the mouse and click the row, like a *civilian*, and: nothing. Rows hover, rows highlight, the cursor is a little hand, and clicking them does absolutely nothing. There is no path from the search box to the item page. Anywhere. The omnibar dropdown is a cul-de-sac, and the search-results page is *also* a cul-de-sac — twenty rows, all of them little hand cursors, none of them links, and my middle-click — my number one move, opening six items into six tabs — opens nothing, because they're not links. It's a DIV. I right-clicked it out of habit and got "Save image as…" on a broken 20-pixel icon.

*The icons.* Oh, the icons. That's the thing that made me actually say something out loud. Every row has an empty slot where the icon should be, and if you look in devtools the images are *there* — fetched, 200, 6 KB, `naturalWidth: 64` — and painted nowhere, because some CSS rule says `display: none` and the JS sets `display: ''`, which politely deletes its own override and hands the element back to the rule that hides it. So the fix is one word long and nobody looked at the actual screen. And the spells don't even have a map — three of four Thunderfury spells get a *broken empty box* if you force the icons visible, which I did, and screenshotted, because "we wired icons" deserves receipts.

Then the colour. I click through to the item page and Worn Shortsword — a grey, level-2, quality-nothing starter sword — is rendered in **legendary orange**. Orange means legendary. It has meant legendary since 2005. Orange is the reason I open the page. The Quality row three inches below says "Poor" — which is also wrong, the export says `quality_id: 1`, that's Common, and this page's own colour table says so — while the big name says "this is a legendary". Two wrong quality signals on one page, in opposite directions, on a record that is one of the *three demo records you chose to show me*.

And while I'm there: the page says "record **available**", "Missing: —", and then hands me Nine Whole Fields, four of which are raw enum integers — `Class 2`, `Subclass 7`, `Inventory type 13`, `Material 1` — even though the line *three inches above* already decoded 2 and 7 into "Weapon · Sword". So you know how to decode it, you just didn't, on the row I'm looking at. Where are the stats? Where is damage, speed, armor, strength, the entire reason an item page exists? "No fake completeness" — I love that, I tattooed it on my heart — but this page reads as complete while quietly omitting the only thing I came for, and it doesn't say one word about that. For item 17 it says beautifully, in amber, "these fields have no ItemSparse row, we show the gap instead of guessing". Do that for stats too. Say "stats aren't carried in this export". Don't just not have them and call the record available.

The ask box is where my patience actually ran out. The home page literally suggests "what is the item level of Thunderfury?" as an example. I click it. It answers: *"3 possible matches — Ambiguous name; candidates: #17802, #19019, #289294."* Three bare IDs. No names. Not one of them clickable. And #17802 is the one that says DEPRECATED in its own name — why is the deprecated record even one of my three answers? So to get the item level of Thunderfury I now have to go look up three IDs by hand, in the exact second tab you swore I wouldn't need, and the answer is "which ID is the good Thunderfury", which you already knew because you put 19019 first in the dropdown. That's not disambiguation, that's a homework assignment. Also "what is the item level of 19019" — the phrasing a person in an ID-keyed database actually types — gets "No item or spell matched 'what is the item level of 19019'", which you have to admit reads like a load-bearing joke. "of item 19019" works. Because of the word "item". Seriously.

And I asked for spell 87 and the *headline* of the answer was: "Subtext (empty); Description Attack speed increased by `$s1%` Movement speed increased by `$s2%`; Aura description Attack speed increased by `$s1%` Movement speed increased by `$s2%`". That's the *heading*. Internal field names, the word "(empty)", raw `$s1` placeholders, and the same sentence twice. You have the data — the panel directly under it says `$s1 = 50% — attack speed`, `$s2 = 25% — movement speed`, sourced and everything. So one block tells me the actual numbers and the headline above it tells me "Attack speed increased by dollar-s-one percent". A theorycrafter cannot read that. Wowhead, for all its garishness, gives me the sentence with the numbers *in* it.

Let me be fair, because there's real stuff here. `007-search-results` is genuinely good and it does the things I want: it puts the ID on every row, it ranks exactly the way I'd rank (little `worn` → 25, 36, 37, 876 before the "Firesworn"/"Timeworn" substring junk — that's correct and it's *better* than most tools), it puts ilvl and required-level on every line so I don't click to find out, it counts the tabs, and it literally writes "7 of limit=20 rows used — this is the complete match set" and *then*, when the list is actually capped, switches to "The API caps at limit=20 per query — 20 rows shown, and the engine does not report a total beyond the cap. If what you want isn't here, refine the query". That is honest in a way that made me put my coffee down. It also updates the URL with `?q=`, so I can paste a search into Discord. That's the one page here I would bookmark.

`009-corrections` is the other one. It reads the live current value, refuses my no-op with "No change: the export already holds 80 for Item level — a no-op proposal is rejected by the form and by the server", and it tells me flat out what does *not* happen ("THIS NEVER HAPPENS: the export row is edited in place / an oracle value changes without a review entry"). That's the tone I want from a reference site I'm supposed to trust instead of Wowhead's comment section. `008-ask-history` is close behind: every turn carries its own latency, the intent, the build, the field-level trace. When I deliberately unplugged nothing and it failed once, it printed "Export API unreachable — no answer shown rather than guessed" instead of inventing an answer. Good. That's what honest looks like, and the chips being monospace provenance instead of social proof is the right call — I *want* those chips, and I'll fight anyone who calls them clutter.

But the plumbing isn't there. It doesn't follow me. Nothing in this product follows me. No link from a result to a record, no link from an answer to its subject, no keyboard: ArrowDown does nothing, Tab never reaches a row, Enter closes the box, and the record switcher is two `span`s in the footer that don't change the URL — so I can't open item 19019 and item 25 side by side in two tabs, which is *the* way I play this game. I compared Thunderfury to Worn Shortsword by clicking, scrolling up, reading, scrolling down, clicking, scrolling up. That's my whole session. On Wowhead that's two middle-clicks.

Seventy percent of the visual design here is better than Wowhead and I mean that. But you built a reference site where the reference doesn't link to the reference, the icons are invisible, the legendary colour is on a grey sword, and the one example question on the front page ends in three unclickable ID numbers. A Wowhead power user isn't a technophobe you have to coddle. We're the easiest user you will ever have — *give us the link, the keyboard, and the number, and keep your hands off the tooltip.* You built the tooltip right. You just never plugged it into anything.

**Verdict (one line):** "It looks like the site I want to abandon Wowhead for, and it behaves like a brochure — nothing on it goes anywhere, half the pixels are lying, and I still had to open a second tab."

---

## Step 4 — The pragmatism filter

Out of the rant voice, into the product chair. Every raw complaint above, triaged: RED = any competent user hits it. YELLOW = real but low priority. WHITE = persona noise. GREEN = good idea hidden in the complaint.

### RED — real UX bugs (fix)

**R1. There is no path from search to a record, anywhere in the mockups.**
- Evidence: `004` rows are `<div class="row">`, `tabIndex=-1`, `cursor:pointer`, no click handler, no `href` anywhere in the file (grep: only `.tab`, `.ex`, `#buildBtn` get listeners). Clicked the first row: URL unchanged, dropdown still open (`qa-004-02`). Enter in the omnibar runs `drop.classList.remove('show')` and nothing else. Same for `007` (`qa-007-03`). Answer-card trace chips ("item · 19019") are bare `<span>`s — `document.querySelectorAll('.turn a').length === 0` on `008`.
- Why RED: this is the ONE core task under test and it is impossible. It also means the whole set of mockups cannot be demoed end-to-end without the plain server pages, whose *unstyled* rows are the only clickable things in the product (`qa-server-01`).
- Note the irony worth keeping: the humble server page at `/search?q=thunderfury` links every row correctly and says "7 result(s), cap 20." The showpiece page is the broken one.

**R2. Result-row icons are fetched, then hidden by a CSS/JS interaction bug.**
- Evidence: computed `display: none` with `naturalWidth: 64` on every item row in both `004` and `007` (`qa-004-06-icons-are-hidden-display-none`, `qa-007-07-icons-hidden`). Cause: `setRowIcon()` does `img.style.display = ''` on load, which clears the inline override and lets `.row .ric { display: none }` win again. Forcing `display:block` makes the icons appear — proof they were always there (`qa-004-07-icons-forced-visible`, `qa-007-08-icons-forced-visible`). And in that forced state the 3 non-mapped spells render **empty broken boxes**, because `SPELL_ICONS` is a 3-entry hardcoded map and the `icons-map.json` fetch from the sidecar fails: `http://10.0.1.104:8125` is `SimpleHTTP` and sends **no `Access-Control-Allow-Origin`**, so the JSON fetch is blocked cross-origin while `<img>` loads are not (`qa-004-06`, verified headers).
- Why RED: "missing icons" is the single loudest Wowhead-muscle-memory violation, it is user-visible on every list in the product, and the fix is three lines plus one CORS header.

**R3. Quality colour grammar lies on the record page.**
- Evidence: `.ttcard h1 { color: var(--legendary) }` — hardcoded. Item 25 (Worn Shortsword) renders its name `rgb(255,128,0)` (legendary orange) while its own Quality row says "Poor" (`qa-005-04`). The page's `QUAL` table is otherwise correct and unused for the hero name. Related: `006` renders spell hero names plain white while `004`/`007` correctly use spell-blue `rgb(143,179,232)` for spell names in lists (measured, both).
- Why RED: for a Wowhead user, item colour *is* item quality — it's the first signal read, pre-attentively. Wrong colour = don't trust the page.

**R4. The demo records on `005`/`006` contradict the pinned export.**
- Evidence: `005`'s embedded snapshot for item 25 says `quality_id: 0` and `inventory_type: 13`; the live API says `quality_id: 1` (Common) and `inventory_type: 21`. Only item 19019 is ever merged from the live API (`005` line 270 — single fetch), so 25 and 17 render purely from hand-typed snapshots. `006` performs **zero** network calls (no `fetch` in the file at all).
- Why RED: it violates the repo's own first rule (provenance-first, "ground every mock in the real API", no fake completeness) and it is exactly the kind of drift that makes a reviewer approve a number the database doesn't have. Also: the `site-design.md` spec explicitly requires attempt-live-with-snapshot-fallback; `006` doesn't attempt.

**R5+R6. Ask answers are unreadable and go nowhere.**
- Evidence: `008` turn T2 headline = `Subtext (empty); Description Attack speed increased by $s1% Movement speed increased by $s2%; Aura description Attack speed increased by $s1% Movement speed increased by $s2%` (`qa-008-04`) — internal field names, the literal token `(empty)`, unresolved placeholders, one sentence printed twice, four trace chips' worth of internals promoted into the h2. The engine's own `main` for description questions is the same concatenation.
- Ambiguity path: the home page's own example question ends at "3 possible matches — candidates: #17802, #19019, #289294" — no names, no ilvl, no links, and the DEPRECATED record (`17802`, `required_level: 100`) offered as a peer of the real one (`qa-004-03`, `qa-004-04`).
- Why RED: the "answer in one glance" bar fails twice — the headline is machine output, and every candidate stub requires a second tab to resolve, which is the exact behaviour this product exists to eliminate.

**R7. Records don't have URLs.**
- Evidence: `005`/`006` switcher is `<span data-id="19019">` etc. inside `.switcher` — not links, not buttons, `tabIndex` untouched, and `location.href` is unchanged after switching to 25 and to 17 (`qa-005-03`, `qa-005-04`, `qa-006-03`). No history entries, so browser Back is dead too.
- Why RED: no deep link (can't paste a record into guild Discord), no middle-click → new tab, no keyboard, no back. A 6-tab power user lives on exactly these. `007` gets this right (`?q=` in the URL) which proves the intent exists — it just isn't applied to records.

**R8. One query costs 22 requests, and the site rate-limits itself.**
- Evidence: on `007`, one "sword" query (20 rows) issues **1** `/search` + **10** `/api/v1/items/{id}` + **11** icon fetches = 22 requests, because the sketch client re-fetches each detail to learn `quality_id`/`icon_id` even though `/api/v1/search` now returns both (see the mid-review note below). Server limits: `search 30/min`, `item_detail 60/min` per IP. A burst of detail reads returned `429 {"error":"rate_limited","retry_after":33}` at request **37**.
- Why RED: normal use (a couple of searches plus hover tooltips, which also fetch details) exhausts the detail budget in under a minute and the client silently degrades (`if (!resp.ok) continue`) — colours/icons start vanishing with no explanation, which reads as "the site is broken/lying" at exactly the moment a user is comparing items.
- **This is now a client-only fix:** the server side landed during this review (`76898d0 Carry quality_id and icon_id on search hits` — `/api/v1/search` rows now carry `{"kind","id","name","quality_id","icon_id"}`, verified live: item 19019 → `quality_id 5, icon_id 135349`, spell 21992 → `icon_id 136018`). The sketch clients still do the per-row detail waterfall, so collapsing it is a one-line change in each list renderer, plus folding the quality/icon colouring into the same pass instead of an async follow-up (which is also what makes the colours "pop in late").

### YELLOW — valid, low priority (one catch-all ticket)

- **Stale hover tooltip.** Hover a row, then change the query so the rows are replaced: the tooltip stays on screen. Verified `.tt.show` / `display:block` with `document.querySelectorAll('.row').length === 0` (`qa-007-04`). Hides on mouseleave/scroll, but not on re-render.
- **Half-decoded vocabulary.** Header decodes `class 2` → "Weapon", `subclass 7` → "Sword", then the grid shows `Class 2 / Subclass 7 / Inventory type 13 / Material 1`; on item 25 the header degrades to "Weapon · subclass 4 · Poor" while still knowing it's a Worn Shortsword. Honest but inconsistent — the honesty is applied per-surface, not per-vocabulary.
- **`Requires Level 0`** printed on several items (and `Requires Level 100` on a DEPRECATED record) — 0 means "no requirement"; printing it reads as a bug.
- **Whole missing dimensions are silent.** No stats (damage/speed/armor/attributes) on item pages, no cast time/cooldown/range/school on spell pages, and — unlike item 17's excellent amber gap note — nothing says "not carried in this export". The record still says `available` / `Missing: —`.
- **No total, no paging.** `MAX_RESULTS = 20`; `limit=50` → `400 limit_exceeds_max`; no `offset`/cursor/`total` field in the response. 282 items contain "sword" in ItemSparse (90 items and 102 spells contain "thunder") — a veteran searching "sword" gets 20 rows and no way to see the rest except re-typing. The page copy admits the cap, which is the right move, but the capability gap is real.
- **Ask can't take a bare ID.** `what is the item level of 19019` → `not_found`, body `No item or spell matched "what is the item level of 19019"` (it treats the whole sentence as a name). `...of item 19019?` → `answered`. In an ID-keyed database, IDs are how the heaviest users talk.
- **`009`'s "write path · read-only (blocked)" is a browser artefact, not a server rule.** `POST /corrections` from curl returns 200 and writes the correction; HTML responses carry no CORS headers (`/api/v1/*` does), so the mockup's deliberate JSON preflight probe is blocked and the page falls back. Accurate for the demo, but "blocked" overstates it — and the endpoint has no auth on the LAN.
- **`Quality ID: 1 vs 1`** in the compare answer (`008` T3) — raw enum where `005`/`006` already have a quality-name table.
- **Tab title** is `🐴 Notthott — …` on all six pages; the horse emoji is in the tab strip, the bookmark and the history entry. There's no favicon.
- **`008`'s top panel** is developer copy in the prime slot ("Each question is a fresh request to `GET /api/v1/ask?q=…`", plus a quoted engine string). Honest, but it belongs under the log, not above it.

### WHITE — persona noise (no action, no ticket)

- **"The hero headline and 84px of padding push the omnibar below the fold."** True only in a 380px-tall window (I hit it in the harness before resizing); at any real viewport the bar is on screen 1. Layout taste, not a defect.
- **"The provenance chips are clutter, nobody reads `client:ItemSparse.ItemLevel`."** Wrong, and I'll say so as the reviewer: the chips are the product's spine, the reason to trust this over Wowhead's comment section. Keep them exactly as they are. This is the instinct that should get filtered out, and the fact that I had it is a good sign the filter is doing work.
- **"I don't want a search box explaining itself."** The one-line "Or do search — the bar below does both, and always tells you where the answer came from" is fine. Not noise.
- **"Wrong-language/inconsistency across the three home variants"** — 001–003 are superseded; irrelevant.
- **"The empty-states are too wordy."** `008`'s empty state and `009`'s "What happens next" explain *what the product will not do*, which is the single most trust-building copy in the product for this audience. Not noise.

### GREEN — good ideas hidden in the complaints

**G1. Spell pages already hold the answer to the sentence they refuse to write.** `006` renders "Attack speed increased by `$s1%`" in the description and `$s1 = 50% — attack speed` two rows below. Inline the scalar (`Attack speed increased by 50%`) with the placeholder chip on hover/click for the "never silently resolve" guarantee. Same for `$d` and cross-spell refs (`$27648s1`) — which, note, the template panel currently ignores: spell 21992's text contains **5** distinct placeholders (`$s1 $s2 $x1 $d $27648s1`) while the header says "3 template variables".

**G2. Power-user wins this product is uniquely able to do:** item → its effect spell (Thunderfury 19019 ↔ spell 21992 are one concept split across two records and nothing links them); side-by-side compare of two records (the theorycrafter's loop, currently impossible without tabs); "copy provenance as JSON" on any field row (paste the trace into guild notes/Discord — the chips are already the right shape for it).

### Honesty features: respect or noise?

Judged as the power user, not the persona. **Respected**, with one exception:

- `not in export` + the amber "why there's no ItemSparse row" note (item 17) — **respected, and it's the best thing on the site.** It converts "this site is missing something" into "this dataset doesn't have it, here's the layer" in one look.
- `empty — present, no text` vs missing (spell 1) — **respected.** The panel that says "'Word of Recall (OLD)': the field exists, the client stores \"\", compare item 17 where fields are genuinely absent" is exactly the distinction a data-curious user wants and nobody else bothers to make.
- `reported, not guessed` / `Export API unreachable — no answer shown rather than guessed` — **respected.** It's the difference between a tool and a liar.
- `7 of limit=20 rows used — this is the complete match set` vs the capped-copy variant — **respected, and rare.** Most sites lie here.
- **The exception:** unresolved placeholders presented as the *answer*. Where the site has the resolved value on the same page (`006`, spell 87) or in the same response, the honesty stance costs the user a mental join and reads as unfinished, not as careful. Rule of thumb from this test: *honesty is respected when it is complete and local; it is resented when it makes the user finish the join.*

---

## Step 5 — Tickets (RED + GREEN, max 10) + one YELLOW catch-all

Label: `ux-review`. All quotes are the reviewer's, verbatim.

### T1 — RED — Make the core loop actually navigate (rows, chips, Enter, keyboard)
> *"I type the item name, I hit Enter, and the site does... nothing. Twenty rows with little hand cursors and not one of them is a link."*
- **Issue:** no result row in `004` or `007` is clickable or linkable; Enter only closes the dropdown; answer/trace chips aren't links; rows aren't focusable. The product's one core task is impossible in every mockup, while the plain server page does it correctly.
- **Fix:** render rows as real `<a href="/items/19019">` (middle-click/⌘-click/right-click then work for free); `Enter` = open the active row (top row by default), `ArrowUp/Down` moves a visible selection, `⌘/Ctrl+Enter` opens a new tab; make `item · 19019` trace chips link to the record; make the hover tooltip reachable by keyboard (Tab or `k`).
- **Evidence:** `qa-004-02-after-enter-nothing`, `qa-007-03-row-click-deadend`, `qa-server-01` (the contrast case), grep: no navigation handler in either file.

### T2 — RED — Icons: stop hiding them, and give spells a map
> *"The icons are in the DOM, loaded, 64 pixels wide, and painted absolutely nowhere. And when I force them on, three of the four spells are empty boxes."*
- **Issue:** `setRowIcon()` sets `img.style.display = ''`, which deletes the inline override and lets `.row .ric { display:none }` win — every icon in `004`/`007` is invisible. Spell icons rely on a 3-entry hardcoded map because `fetch(icons-map.json)` from the sidecar fails: `:8125` is `SimpleHTTP` and sends no `Access-Control-Allow-Origin`.
- **Fix:** default `.ric` to visible and hide only on error (`img.onerror = () => img.remove()`), never on load; add `Access-Control-Allow-Origin: *` to the icon sidecar; source spell FDIDs from the search response's `icon_id` (now returned for spells too — spell 21992 → 136018), keeping `icons-map.json` as fallback, with a neutral fallback tile instead of an empty box for unmapped entities.
- **Evidence:** `qa-004-06-icons-are-hidden-display-none`, `qa-004-07-icons-forced-visible`, `qa-007-07-icons-hidden`, `qa-007-08-icons-forced-visible`; `curl -D` on `:8125/icons-map.json` (200, no ACAO).

### T3 — RED — Item/spell name colour must come from `quality_id`, not a hardcoded stylesheet rule
> *"A grey level-2 starter sword is rendered in legendary orange. Orange has meant legendary since 2005."*
- **Issue:** `.ttcard h1 { color: var(--legendary) }` on `005` — every item name is legendary orange; item 25's own Quality row disagrees. `006`'s spell hero name is plain white while lists correctly use spell-blue.
- **Fix:** apply the `QUAL[quality_id][1]` colour (and spell-blue for spells) to the hero `<h1>`, falling back to muted for unknown/partial records. Delete the `--legendary` default.
- **Evidence:** `qa-005-04-item-25`, computed `rgb(255,128,0)`; `qa-007-02`, measured spell-blue `rgb(143,179,232)` in lists.

### T4 — RED — The demo records must agree with the pinned export (and `006` must call the API)
> *"'Ground every mock in the real API' — meanwhile item 25 says Poor and inventory 13 while your own database says Common and 21, and the spell page has never made a network request in its life."*
- **Issue:** `005` merges live data for 19019 only; 25 and 17 render from hand-written snapshots whose values have already drifted from the export. `006` does no fetching at all (contradicting `site-design.md`'s attempt-live-with-snapshot-fallback rule).
- **Fix:** fetch every switcher record live (25, 17, 21992, 87, 1) and keep snapshots strictly as a fallback, with a visible `live`/`snapshot` marker per record (the banner already has the vocabulary); regenerate the snapshots from the API rather than typing them; add the same live/freshness marker to `006`.
- **Evidence:** API vs snapshot diff for item 25 (`quality_id 1→0`, `inventory_type 21→13`); `005` lines 175–188 vs 270–275; `grep fetch 006` → none.

### T5 — RED — Ask answers: readable headline, clickable candidates, no dead-end ambiguity
> *"The headline of the answer was 'Subtext (empty); Description Attack speed increased by dollar-s-one percent…; Aura description…' — that's not an answer, that's a stack trace. And when you can't answer, you hand me three ID numbers and no names."*
- **Issue:** for multi-field questions the engine's `main` is a concatenation of internal field names, the literal `(empty)`, unresolved placeholders and duplicated text, promoted into the h2 (`008` T2). The ambiguity answer lists bare IDs, unlinked, including a DEPRECATED record, and the home page's own example question lands there.
- **Fix:** one-line claim as the headline (`Windwalk — attack speed +50%, movement speed +25%`) with the per-field provenance below; render candidates as name + ilvl + quality + `#id` rows that link to the record and demote/exclude DEPRECATED candidates; make `q=` accept bare IDs (`what is the item level of 19019`).
- **Evidence:** `qa-008-04-turns` (T2 headline), `qa-004-03`/`qa-004-04` (example question → unlinked ID list), `curl` on `/api/v1/ask` for the ID-without-"item" miss.

### T6 — RED — Records need URLs
> *"Two tabs, side by side, that's how I play this game. Here I can't even bookmark one item."*
- **Issue:** the `005`/`006` switcher is `<span>`s in the footer; switching never touches `location`, so no deep link, no new tab, no Back, no keyboard (`007` already does this right with `?q=`).
- **Fix:** real links/`?id=` (or `#19019`) per record, with the switcher keyboard-reachable and anchored so a mid-page switch lands back on the tooltip hero; keep Back working.
- **Evidence:** `location.href` unchanged after switching to 25/17 (`qa-005-03`, `qa-005-04`, `qa-006-02`); `qa-007-02` shows `?q=thunderfury` working.

### T7 — RED — Collapse the per-row detail waterfall in the list renderers
> *"Twenty-two requests to draw one list, and then the site rate-limits itself out of its own colours."*
- **Issue:** `/api/v1/search` now returns `quality_id` and `icon_id` (commit `76898d0`, live), but `004`/`007` still fetch `/api/v1/items/{id}` per item row and then each icon on top — 1 + 10 + 11 = 22 requests for one 20-row query. `item_detail` is capped at 60/min/IP; a burst hit `429 retry_after:33` at request 37, and on failure the client silently skips the colour/icon (`if (!resp.ok) continue`), so the list quietly degrades.
- **Fix:** render quality colour and icon straight from the search response (drop the async `colorRows()` pass that makes colours pop in late); keep the detail fetch for hover tooltips only; add `total`/`capped` to the search response so the page can state the true result count; reconsider the detail cap now that a query no longer needs N detail reads.
- **Evidence:** measured request counts via `performance.getEntriesByType('resource')`; live `/api/v1/search` body showing `quality_id`/`icon_id`; `DEFAULT_RATE_LIMITS` (search 30, item_detail 60); observed 429.

### T8 — GREEN — Spell pages: inline the resolved scalars, and count every placeholder
> *"The number I want is printed two rows under the sentence that refuses to contain it."*
- **Issue:** descriptions keep `$s1`/`$s2` while the template panel holds `50% — attack speed`; the panel also undercounts (spell 21992's text has 5 distinct placeholders including `$d` and `$27648s1`; the header says "3 template variables").
- **Fix:** render the substituted sentence with a provenance affordance (superscript/`ⓘ` per value, chip on hover) so "never silently resolve" is preserved without making the user do the join; parse every `$…` token and show duration (`$d`) and cross-spell refs (`$27648s1`) as rows, linked to the referenced spell.
- **Evidence:** `qa-006-01-spell-21992`, `qa-006-02-spell-87`, placeholder census via Python over `/api/v1/spells/21992`.

### T9 — GREEN — The theorycrafter layer: relations, compare, copyable provenance
> *"Thunderfury the item and Thunderfury the spell are the same thing wearing two hats, and nothing on this site admits that."*
- **Issue:** an item and its effect spell are separate unlinked records; comparing two records requires two tabs and two scrolls; the provenance chips can't be copied out.
- **Fix:** add "effect spell / related records" links on the item page (19019 → 21992) and back; a "compare with…" action that puts two records side by side in one URL; a "copy provenance" button (JSON/plain) on each field row and on each answer trace.
- **Evidence:** `qa-005-01` (no relation line), `qa-008-04` (chips are inert), the switcher friction in T6.

### T10 — YELLOW (catch-all) — Everything noted but not ticketed
Stale hover tooltip after re-render; half-decoded enums (`Class 2 / Subclass 7 / Inventory type 13 / Material 1` beside a decoded "Weapon · Sword"); `Requires Level 0` displayed literally; no completeness note for absent *dimensions* (item stats, spell cast time/cooldown/range/school) even though item 17's per-field gap note is exemplary; no `total`/paging beyond the hard 20 cap; the ask engine rejects bare IDs and its miss copy echoes the entire question as if it were a name; `009`'s "write path · read-only (blocked)" describes browser CORS rather than a server-side block (`POST /corrections` returns 200 from curl; endpoint has no auth); `Quality ID: 1 vs 1` in the compare answer; `🐴` in the tab title with no favicon; `008`'s engine-quote panel sitting above the log instead of under it.

---

## Step 6 — Power-user lens: where the Wowhead muscle memory breaks

| Behaviour I do without thinking | Wowhead | Notthott today | Verdict |
|---|---|---|---|
| Type a name, hit Enter, land on the item | Enter → top result | dropdown closes, nothing happens (T1) | **broken — the one that matters** |
| Middle-click a result into a new tab | every row is a link | rows are DIVs (T1) | broken |
| ArrowDown / Tab through results | selection cursor + Enter | no selection, rows unfocusable (T1) | broken |
| Read quality off the name colour | colour = quality, always | hero name hardcoded legendary orange (T3); item 25 mislabelled "Poor" (T4) | broken |
| Recognise the item by its icon | icon on every row | icons present but `display:none`; spells often unmapped (T2) | broken |
| Read the tooltip for stats | damage/speed/armor/stats in the tooltip | 9 fields, 4 of them raw enums, no stats, and no note saying so (YELLOW) | missing data, honestly reportable |
| Two tabs, one item each | trivially | no URL per record (T6) | broken |
| Trust the number without checking | comments + tooltips, verify everything | provenance chip per value (T8/aesthetics) | **better than Wowhead — the reason to switch** |
| Know whether you got everything | total count + pages | honest "cap 20" copy, no total, no pages | honest but capped |

**Search ordering:** correct and, in one case, better than my expectation — `worn` returns 25, 36, 37, 876 (prefixes) before "Firesworn"/"Shadowsworn"/"Timeworn" (substrings); exact IDs first; DEPRECATED demoted within its tier. Nothing to fix. The *presentation* of near-duplicates is the gap: three items with byte-identical names where the only differentiator (ilvl 80/45/80, required 60/1/100) is in the small line, and the deprecated one is offered as an ask candidate.

**Tooltip density:** the in-game-look tooltip is the best-executed idea in the product — warm metallic border, quality colour, `Item Level` / `Requires Level`, and the provenance footer. Two gripes: it's mouse-only (no keyboard path), and it can outlive the row it belongs to (stale after re-render). It is also never used where it would help most — hovering a *linked mention* elsewhere (there are no linked mentions, because nothing links).

**Load feel:** the API is not the problem. `/api/v1/search` median **24 ms**, item detail **10.5 ms**, ask **10.3 ms**, 20-row payload 2.8 KB, and the local server is `ThreadingHTTPServer` — 12 concurrent reads all returned 200 in ~200 ms. The perceived slowness is entirely client-side: the omnibar feels ~500 ms behind my typing (150 ms debounce + detail-fetch waterfall before colours/icons appear — hence the "colour pops in late" effect), and each search costs 22 round trips. Fix the waterfall (T7) and the bar feels instant.

**Keyboard flow (the honest summary):** `/` focuses the bar (works, and it doesn't type the slash — nice), Escape closes (works). That's the entire keyboard story. No `ArrowUp/Down`, no Enter-to-open, no focusable rows, no shortcuts, no `?` cheat-sheet, no way to reach a record, a candidate, a tooltip or a switcher without the mouse. For a Wowhead user this is the single most jarring difference in the product, and the cheapest to fix.

**Honesty features, final verdict:** respect. The chips, the "not in export" amber note, the empty-vs-missing distinction, "reported, not guessed", and the honest cap copy are what make this site *credible* to exactly the audience that distrusts everything. Keep them, defend them, and finish the join where the site already holds both halves (T8). The failure mode to avoid is honesty as an excuse: a raw `$s1` headline and a nine-field "available" record without stats are not caution, they're unfinished work wearing caution's clothes.

---

## Appendix — measured facts (for the next round)

| Probe | Result |
|---|---|
| `/api/v1/search?q=thunderfury&limit=8` | 200, 766 B, 21 ms, 7 rows, order: 19019, 289294, 17802(DEPRECATED), spells 21992/27648/468156/468157. Rows were `{kind,id,name}` at review start; as of `76898d0` (landed 10:30 local, mid-review) they carry `{kind,id,name,quality_id,icon_id}` |
| `/api/v1/search?q=sword&limit=20` | 200, 2.8 KB, 24 ms median (n=20) |
| `/api/v1/search` with `limit=50` | `400 limit_exceeds_max` (MAX_RESULTS=20, no offset/total) |
| `/api/v1/items/19019` | 200, 3.4 KB, 10.5 ms median (n=20) |
| `/api/v1/ask?q=…` | 200, ~10.3 ms median (n=10); `not_found`/`ambiguous`/`partial`/`answered` all HTTP 200 |
| `/api/v1/items/999999999` | 404 with a full record body (`availability: not_available`) |
| `/api/v1/items/0`, `/abc` | 400 `invalid_id`; `/api/v1/item/19019` (singular) → 404 `not_found` |
| `/api/v1/search` no query | 400 `query_required` |
| Rate limits (per IP) | page 120, search 30, ask 30, item_detail 60, spell_detail 60, manifest 30, correction 5, admin 10 → first 429 observed at request 37 of a detail burst (`retry_after: 33`) |
| Concurrency | 12 parallel item reads: 12×200, ~200 ms each |
| Response headers | `Server: BaseHTTP/0.6`, `Access-Control-Allow-Origin: *` on `/api/v1/*` only; no `ETag`, `Cache-Control` or compression; HTML responses (`/`, `/search`, `/items/*`, `/corrections`) carry no CORS headers |
| Icon sidecar `:8125` | `135349.png` 200/6.3 KB, `icons-map.json` 200/2.1 KB, `SimpleHTTP/0.6`, **no ACAO** → cross-origin JSON fetch blocked, `<img>` loads fine |
| Ground truth (pinned export, read-only) | ItemSparse `like '%sword%'` = **282** items; `like '%thunder%'` = **90** items; SpellName `like '%thunder%'` = **102** spells |
| Browser console | clean on all six sketch pages (no JS errors, no `console.error`); two failed fetches observed: `007 → :8125/icons-map.json` (CORS, above) and `009 → :8123/corrections` (deliberate CORS preflight probe, self-documented) |
| Transient | On one `008` first-load after a viewport change, three example asks returned "Export API unreachable / Failed to fetch" while identical requests succeeded from the same page seconds later. **Not reproducible** (clean reload: 3/3 answered, 200s). Recorded for completeness only — if it recurs, suspect the harness's tab/viewport switching, not the server. The honest error rendering itself was correct: no answer shown rather than a guess. |

**Screenshots** (all under `/home/ian/.hermes/cache/scratch/qa-/`): `004-01-dropdown-no-icons`, `004-02-after-enter-nothing`, `004-03-ask-mode-dropdown`, `004-04-ask-answer`, `004-05-tab-order`, `004-06-icons-are-hidden-display-none`, `004-07-icons-forced-visible`, `005-01-item-19019`, `005-02-provenance-expanded`, `005-03-item-17-partial`, `005-04-item-25`, `006-01-spell-21992`, `006-02-spell-87`, `006-03-spell-1-empty`, `007-01-initial`, `007-02-results`, `007-03-row-click-deadend`, `007-04-no-results`, `007-05-truncated-false-completeness`, `007-06-spells-tab`, `007-07-icons-hidden`, `007-08-icons-forced-visible`, `008-01-ask-history`, `008-02-three-turns`, `008-03-live-ask`, `008-04-turns`, `008-05-bottom`, `009-01-corrections`, `009-02-noop-rejected`, `server-01-search`, `server-02-item`, `server-03-spell`.

**Read-only compliance:** no code, sketch, test or server process was modified; both servers (`:8123`, `:8125`) left running; nothing staged or committed; this report is the only file written in the repo.
