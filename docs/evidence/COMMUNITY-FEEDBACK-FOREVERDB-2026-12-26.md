# Community feedback on ForeverDB (foreverdb.net) + WoW: Forever database expectations

Dated findings-only report · 2026-12-26 · profile `fry` · task `t_2c1bb3a3`
Owner question: *"Please research community feedback to both Wowhead and ForeverDB and then use that feedback to improve ours."*
**This leg = ForeverDB (`foreverdb.net`)**. The Wowhead leg is a sibling card; only direct ForeverDB-vs-Wowhead comparisons found inside ForeverDB discussions are included here.

No code, repo file, git ref, or database was modified. All Notthott observations are live GETs to `http://127.0.0.1:8123` (served commit `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391`, build `1.60.1.71619`, release `v2026.12.6`, seen in `/api/v1/manifest`) and read-only `psql` (`default_transaction_read_only=on`) on `oracle_v2_b1_prod_02a730c3`.

Raw evidence (search JSON, page extracts, robots/llms, Blizzard thread JSON, SQL outputs): `/home/ian/notthott-artifacts/fdb-raw/` (`INVENTORY.txt` lists 47 files; `robots.txt` sha256 `8a6f1a4f…`, `llms.txt` sha256 `d4477621…`).

---

## 1. Method & compliance accounting

### 1.1 Call counts (exact, as executed)

| Tool / channel | Count | Budget | Notes |
| --- | ---: | ---: | --- |
| `web_search` (Firecrawl search) | **16** | 16 | 16 queries, all logged in `search-01.json` … `search-16.json` |
| `web_extract` single-page calls | **14** | 14 | 13 returned content, 1 returned HTTP 403 (`extract-01.md` … `extract-14.md`, numbered by call) |
| ForeverDB plain GETs (UA `NotthottResearchBot/1.0 (+https://notthott.bot; targeted feedback research)`) | **5** | 5 (robots + llms + ≤3 HTML) | robots, llms, `/`, `/whats-new`, `/questions`; ≥1.6 s spacing; saved to disk before parsing |
| Other-domain plain GETs | **5** | 20 | 1× Reddit `.json` (403, then stopped plain GET on reddit.com) + 4× `us.forums.blizzard.com/en/wow/t/<id>.json` (all 200, ≥1.7 s spacing) |
| ForeverDB `/api/` requests | **0** | 0 | **ZERO** of any kind — no `/api/search`, no version probes, no `Allow`-listed `/api/*` path either |
| Firecrawl `crawl` / `batch_scrape` / `map` / multi-page | **0** | 0 | none attempted |
| CAPTCHA / challenge / login / proxy / IP rotation / DDG HTML | **0** | 0 | none attempted; Reddit 403 was accepted and no bypass tried |
| Local Notthott reads | — | — | plain GETs to `127.0.0.1:8123` + SELECT-only psql (read-only session) |

Plain GETs to `foreverdb.net` (all HTTP 200, all saved before parsing):

| # | URL | HTTP | Bytes |
| ---: | --- | ---: | ---: |
| 1 | `https://foreverdb.net/robots.txt` | 200 | 3,019 |
| 2 | `https://foreverdb.net/llms.txt` | 200 | 65,779 |
| 3 | `https://foreverdb.net/` | 200 | 105,591 |
| 4 | `https://foreverdb.net/whats-new` | 200 | 342,262 |
| 5 | `https://foreverdb.net/questions` | 200 | 96,453 |

Other-domain plain GETs: `reddit.com/r/wowforever/comments/1xhhfft/forever_db_api_access/.json` → **403** (bot-block page, 189,908 B; stop rule applied). Blizzard thread JSON (all 200): `2427526.json` 36,237 B; `2378698.json` 80,354 B; `2395223.json` 92,977 B; `2395223.json?page=7` 90,700 B. No `/en/wow/search*` / `search.json` / `.rss` was requested. Never fetched a file >1 MB or any addon bundle.

### 1.2 ForeverDB `robots.txt` — verbatim key lines (fetched 2026-12-26T22:03Z)

```
User-agent: *
Allow: /
Allow: /api/glossary
Allow: /api/saga
...
Allow: /api/discord/preview
Disallow: /api/
Disallow: /auth/
Disallow: /me$
Disallow: /me/
Disallow: /me?
Disallow: /admin
Disallow: /newsletter/manage
Disallow: /feed$
Sitemap: https://foreverdb.net/sitemap.xml
Sitemap: https://foreverdb.net/news-sitemap.xml
```

Also verbatim header comment: *"These rules are for web crawlers and search engines. They don't restrict apps, addons or tools: the ForeverDB API is at https://foreverdb.net/api/v1 with a paid subscription …"* and *"AI search and assistants: welcome, with the same rules. What the site is and how its data is labeled: /llms.txt"*. Sitemaps were **not** fetched; no `agent:instructions` block exists in this robots.txt.

### 1.3 `/llms.txt` guidance (quoted, key points)

- *"Data comes from the World of Warcraft: Forever beta game client (datamined; build 1.60.1.71619, extracted 2026-12-24), from Blizzard's own posts, and from what players' ForeverDB addons record in the game."*
- *"Anything that may not be live in Forever … is labeled "Speculation" on the page, with the reason."*
- *"Classic Era data is used only as a comparison baseline ("Changes vs Classic") … never presented as Forever data."*
- *"Cite pages by their URL; each page's title, first paragraph and structured data (JSON-LD) summarize it."*
- Self-reported coverage (not independently verified): 24,300 items, 32,257 spells, 5,606 quests, 1,108 vendors, 54 dungeons and raids, 545 item sets, 26 game builds compared, 35 endpoints; paid API $5.99/mo (10k req/day) and $14.99/mo (50k req/day).
- `/llms.txt` has no user-feedback section; its last line is *"Contact: corrections and questions"*.

### 1.4 Search ledger (16 queries → honest hit counts)

Hits = items returned by the backend (`limit=10`), including the site's own CurseForge/Wago/YouTube/Facebook/Bluesky properties and post translations of the same thread.

| # | Query | Hits | ForeverDB-relevant result notes |
| ---: | --- | ---: | --- |
| 1 | `"foreverdb"` | 10 | 10 = ForeverDB addon CurseForge file pages, 2 YouTube channel pages, 1 short. No community discussion thread. |
| 2 | `"foreverdb.net"` | 7 | 1 site home, 1 CurseForge, 1 Wago, bsky/instagram/YouTube promo, Firecrawl provider listing. No opinion thread. |
| 3 | `foreverdb wow` | 10 | 2 ForeverDB, plus other WoW Forever DBs (wowhead, warcraftdb, wago, forever-db by Fatedfr, wclbox, metaforge). |
| 4 | `foreverdb wowhead` | 10 | 10 Wowhead `forever*` pages; **no** ForeverDB-vs-Wowhead community comparison surfaced. |
| 5 | `"forever db" wow` | 7 | 1 ForeverDB-adjacent YouTube/short, 1 separate `forever-db` addon (Fatedfr), rest own channels/Facebook. |
| 6 | `site:reddit.com foreverdb` | 10 | **6 distinct relevant Reddit threads** (see §2): 1xhhfft, 1x4eft6, 1xl0g0e, 1xl05bk, 1ymiuc5, 1wiy3sl, plus 2 title-only hits (1wxntdp, 1wrbq4p). |
| 7 | `site:us.forums.blizzard.com foreverdb` | 10 | **3 relevant Blizzard threads**: 2427526, 2395223 (p.7), 2378698; 7 unrelated. |
| 8 | `foreverdb feedback` | 10 | 0 ForeverDB feedback threads (generic WoW Forever feedback + unrelated sites). |
| 9 | `site:reddit.com "foreverdb.net"` | 10 | 1xhhfft + translations, 1ymiuc5, 1ybsph9, plus 4 addon threads referencing foreverdb.net/using it (1y7px5s, 1yiqow4, 1yf9bti, 1xkyz8z, 1ypnk2x). |
| 10 | `foreverdb review` | 10 | 0 ForeverDB reviews (CurseForge/Wago own listings + generic WoW Forever reviews). |
| 11 | `foreverdb feature request` | 10 | 0 ForeverDB feature requests (Wago/CurseForge own pages, Blizzard/reddit generic feature threads). |
| 12 | `foreverdb missing` | 10 | 0 relevant (Cynthia song / ForeverMissed / generic). |
| 13 | `"foreverdb" classic` | **0** | zero results. |
| 14 | `"foreverdb" "wow forever"` | 9 | 1 site home, own addon listings, 1xhhfft, `forever-db` GitHub, Firecrawl provider page. |
| 15 | `site:reddit.com/r/wowforever "Forever DB"` | 10 | 1xhhfft, 1wxntdp, 1yie39m, 1y6ehen, 1ybsph9, 1xn9207, 1wgaia9, 1xoffff + translations. |
| 16 | `"Forever DB" site "night mode" OR "feedback" OR "suggestion" wow` | 6 | 1× zugzugdb thread (1wxntdp — **different project, zugzugdb.com**), 5 unrelated (YouTube/Facebook/Instagram). |

Note: queries 10–13 were near-zero yield; queries 6, 9, 14, 15 carried the discovery.

### 1.5 Page-extract ledger (`web_extract`, 14 calls)

| # | URL | Outcome |
| ---: | --- | --- |
| 1 | reddit r/wowforever `1xhhfft` (Forever DB API Access) | OK, 3,057 ch |
| 2 | reddit r/wowaddons `1x4eft6` (Forever DB Site, addon, Discord Bot, PC Companion) | OK, 1,380 ch |
| 3 | reddit r/classicwowplus `1xl0g0e` (Vellums in Forever DB) | OK, 171 ch — links **Wowhead**, not ForeverDB; excluded |
| 4 | reddit r/wowforever `1wxntdp` (2005-style WoW database) | OK, 4,641 ch — **zugzugdb.com**, adjacent only |
| 5 | reddit r/wowforever `1yie39m` (Is there a forever item database…) | **HTTP 403 `extraction_failed`**; snippet_only only |
| 6 | reddit r/classicwow `1xl05bk` (Vellums in Forever DB) | OK, 1,824 ch — discusses vellum item data, not the site; excluded |
| 7 | reddit r/wowforever `1ymiuc5` (PTR 1.60.2 datamine) | OK, 3,466 ch |
| 8 | reddit r/wowforever `1ybsph9` (Non-Warlock casters dead on arrival) | OK, 7,024 ch |
| 9 | curseforge.com/wow/addons/foreverdb | OK, 10,925 ch (addon description; comments not rendered) |
| 10 | reddit r/wowforever `1y6ehen` (Forever's Data Pokédex) | OK, 11,017 ch — adjacent |
| 11 | reddit r/wowforever `1wgaia9` (small portal/database azerotharchive) | OK, 1,620 ch — adjacent |
| 12 | reddit r/wowaddons `1yiqow4` (One More Thing) | OK, 5,268 ch — credits ForeverDB.net |
| 13 | reddit r/wowaddons `1yf9bti` (RecipeFinder) | OK, 5,530 ch — credits ForeverDB.net |
| 14 | reddit r/wowforever `1xn9207` (Forever Bestiary) | OK, 3,713 ch — adjacent |

Extraction caveat: Firecrawl returns a partial comment set for Reddit (no scores/timestamps rendered), so Reddit scores/dates are quoted only where a search snippet showed them (marked `snippet_only`). Blizzard thread JSON gave exact dates, views, likes and post counts.

---

## 2. Direct ForeverDB community feedback

### 2.1 Volume & reach (measured, then stated plainly)

**Direct public community discussion is small.** Across 16 searches and 14 page extracts I found **9 distinct community threads referencing ForeverDB / foreverdb.net**:

- **4 threads with opinionated evaluation of ForeverDB itself** — all on Reddit: r/wowaddons `1x4eft6`, r/wowforever `1xhhfft`, `1ymiuc5`, `1ybsph9`. No separate "ForeverDB review" thread, no "foreverdb feedback" thread, no "foreverdb feature request" thread, and **zero opinionated Blizzard-forum threads** were found.
- **3 Blizzard forum threads citing ForeverDB data** (2427526 on 2026-11-24; 2395223 thread created 2026-10-28, mention on page 7; 2378698 on 2026-10-10).
- **2 Reddit addon threads crediting ForeverDB.net as a data dependency** (r/wowaddons `1yiqow4`, `1yf9bti`).

Platforms: Reddit `r/wowforever` and `r/wowaddons`; `us.forums.blizzard.com/en/wow`. Everything else in search results was ForeverDB's own property (CurseForge addon listing 34.4K total downloads per Q1 snippet, Wago listing, YouTube/@WoWForeverDB, Facebook, Bluesky, Instagram) — **not** community feedback and excluded from counts. Deduplicated: `?tl=pt-br`, `?tl=cs`, `?tl=pt-pt` results are translations of `1xhhfft`, not distinct threads.

ForeverDB's own public Q&A surface is light: `/questions` shows **2** "Latest questions from players" (2026-11-09 and 2026-11-06) on the 2026-12-26 fetch.

### 2.2 Praise / what users like about ForeverDB (receipts)

**No fetched community comment explicitly praises ForeverDB product quality.** The measurable positive signal is *use and citation as a data source*, which matters but is not the same as praise:

| # | Theme | Receipt |
| ---: | --- | --- |
| P1 | Cited as authority for a missing-data claim (observed drop sources) | `us.forums.blizzard.com/en/wow/t/2427526` (2026-11-24; 6 posts, 985 views, 14 likes), p#1: *"ForeverDB reports no observed drop source, and ForeverChanges also lists its source as unknown."* |
| P2 | Used as a datamine source on Blizzard forums | `us.forums.blizzard.com/en/wow/t/2395223?page=7` (thread 2026-10-28; 143 posts, 4,313 views, 235 likes) — **snippet_only**: *"Foreverdb .net Hunters mark got buffed from 71 to 143 in the recent data mine…"* |
| P3 | Used as a sim/ranking source on Blizzard forums | `us.forums.blizzard.com/en/wow/t/2378698` (2026-10-10; 16 posts, 543 views, 12 likes), p#1: *"Came across a sim of every DPS spec at level 30 in the Forever beta, from Forever DB."* |
| P4 | Addon developers build on its data | r/wowaddons `1yf9bti` (RecipeFinder): *"Data from ForeverDB.net, QuestieDB and Classic, so some of it may be off."*; r/wowaddons `1yiqow4` (One More Thing): *"Data: the ForeverDB addon by Fatedfr, plus Data from ForeverDB.net via RecipeFinder by quaantax. Thank you both."* |
| P5 | Addon reach (own listing, not a quote) | CurseForge ForeverDB listing **snippet_only** (Q1): *"Total Downloads: 34.4K."*; Wago listing present |
| P6 | Site-published feedback loop (claims + credits; no external quote) | `/whats-new` (fetched): *"Thanks to the player who reported it."* (Dec 26, 2026 Uploader scroll fix); *"Thanks to riverjack of Olympus Deplorables for the feedback."*; *"Thanks to the developer who reported it."*; *"Thanks to Meyverick for the report."* |
| P7 | Scale of live install base (owner claim, not third-party) | r/wowforever `1xhhfft` comment by poster: *"my data is pretty up to date thanks to the over 2000+ addon installations and people that uploaded their logs."* |

*Inference (not stated by users):* P4–P5 indicate the permanent asset is the **addon + data feed**, not the website pages — the same developers the owner wants to attract as API/citation partners.

### 2.3 Complaints / bugs / feature requests (receipts)

| # | Complaint / request | Thread, date (if measured), verbatim quote | Measured engagement |
| ---: | --- | --- | --- |
| C1 | Skepticism: "AI slop", why a second Wowhead, why a companion app | r/wowaddons `1x4eft6` (fetched; date not exposed in extract): *"But I already have my AI database slop with wowhead's new owners, I don't need AI-head 2:: Electric Boogaloo."*; *"Why would anyone use this over existing tools/resources?"*; *"Why do you need a companion app? Simply to gather data for the database website you created?"* | comments only (scores not rendered) |
| C2 | AI-disclosure rule violation; poster's AI claim challenged | r/wowforever `1xhhfft` (snippet Q15: *"2mo ago"*, 0 upvotes, 9 comments — `snippet_only`): mod removal notice *"All code-based submissions must include an AI Disclosure."*; poster: *"Yes AI was involved like I can promise you 100% of addons that has come out in the last year or so."*; reply: *"A 100% of addons that came out in the last year? I myself released an addon within this timeframe…"* | 0↑ / 9 comments (snippet_only) |
| C3 | Datamine quality: holdover beta sets published as new ("garbage AI website parsing PTR data") | r/wowforever `1ymiuc5` (fetched): *"That's what happens when you have a garbage AI website parsing PTR data."* (replying to note that Molten Core level-1 sets are beta-event holdovers) | not measured |
| C4 | Datamine request: caster itemization | r/wowforever `1ymiuc5` (fetched): *"Can they datamine caster itemization changes next please"*; poster replies *"will run it daily so just keep an eye on the site (foreverdb.net)"* | not measured |
| C5 | Sims / rankings distrust | r/wowforever `1ybsph9` (fetched comments; the foreverdb.net ranking link is Q9 `snippet_only`): *"Slop posts about slop sims, absolute waste of time."*; *"this is what looks like an AI generated Reddit opinion based off an AI generated tier list with incorrect information."*; *"Casters are doing fine at 60."* | not measured |
| C6 | Sim methodology pushback (short fight, level 30 gate) | `us.forums.blizzard.com/en/wow/t/2378698` (2026-10-10): *"Level 30 is a poor indicator. A lot of classes and specs toolkit isn't even online yet."*; *"This is based on a 60 second fight?"* | 16 posts / 543 views / 12 likes |
| C7 | PTR-only items shown without lasting label (adjacent to C3) | r/classicwow `1xl05bk` (fetched): *"They were in by the first beta patch and are still labeled as PTR only. They might come but this isn't proof of anything."* | not measured |

**No feature request addressed to ForeverDB's website itself** was found other than C4. The complaints cluster on **trust in AI-assisted generation and simulated rankings**, not on missing pages.

### 2.4 Direct ForeverDB vs Wowhead comparisons (verbatim, receipts)

| Quote | Where | Note |
| --- | --- | --- |
| *"What was the end goal in making a second Wowhead? I fail to see how this version is any different or more importantly, why it's needed, especially because you've admitted it's been vibe coded."* | r/wowaddons `1x4eft6` (fetched) | community |
| *"It's more the addon, I combined all the addons I generally use into one, the site is just a by product."* … *"I like to think it has features WoWHead does not have but I might be wrong, I have not been on there for ages."* | r/wowaddons `1x4eft6` (fetched) | ForeverDB poster reply |
| *"What makes it different is it focuses on forever only and not the othe 20 versions of WoW that is out currently."* | r/wowforever `1xhhfft` (fetched) | ForeverDB poster |
| *"But I already have my AI database slop with wowhead's new owners…"* | r/wowaddons `1x4eft6` (fetched) | comparison of vendor quality, not features |

Queries `foreverdb wowhead` (Q4) and `foreverdb review` (Q10) returned **no** community-written side-by-side feature comparison. *Inference:* the Wowhead comparison in the community is currently about **trust/slop and "why does this exist"**, not a feature checklist.

---

## 3. Adjacent WoW: Forever database expectations (clearly labeled — NOT ForeverDB feedback)

These threads discuss *other* projects or general player needs. Included only because they say what Forever players want from a reference database. None of this is about `foreverdb.net`.

### 3.1 zugzugdb.com launch thread — r/wowforever `1wxntdp` (fetched; a **different** site)

This is the richest feedback thread found about any WoW Forever database. Verbatim:

| Ask / feedback | Quote |
| --- | --- |
| Fast, light, clean | *"No ads, no trackers, loads in under half a second, works on your phone."* (OP) |
| Dark mode / night mode | *"My only request, is can we get a nightmode version?"* → shipped; follow-up: *"great database, love the night mode. I would put the night/day button on top of the page…"* |
| Sortable columns + stats columns + filter box | *"any chance to be able to sort by columns when looking at armor for example? Or having other stats as columns as well?"* → OP: *"click any column header on the lists (iLvl, Armor, DPS…), click again to flip."* + *"There's a Stats column now too, and a Filter box that narrows the page as you type in place."* |
| Classic Era vs Forever side-by-side | shipped: *"Classic Era vs Forever: changed items now show the old Era tooltip right next to the Forever one"* |
| Item compare | shipped: *"Compare items: hit Compare on any item, pick another, see them side by side (with a score for your class if you set weights)"* |
| World map zoom/pan + fully explored zone maps | *"world you can zoom and pan?"*; *"when showing a map like the one for the barrens, show it as explored map? So you can see all points of interest?"* → OP: *"a zoomable world map and fully explored zone maps are next up"* |
| Quest chains / reputation pages / table export / comment voting | shipped in the same update list (extract-04) |

### 3.2 Other adjacent signals (fetched unless marked)

- **Filter by item stats** — r/wowforever `1yie39m`, **extraction_failed (HTTP 403), snippet_only**: *"For example I'd like to filter armor by +crit chance or +dodge or +strength etc. I tried searching online but couldn't find anything comprehensive."*
- **Reduce tab-outs to Wowhead; search NPCs by name/drop/quest** — r/wowforever `1xn9207` (Forever Bestiary): *"Want to reduce the number of tab-outs to Wowhead. You can search for creatures by name, by the items they drop, or by the quests they are associated with."*
- **"Where do I get this recipe / what drops it"** — r/wowaddons `1yf9bti` (RecipeFinder): *"Where to get each one: drops with chances, vendors with prices and reputation, quests and trainers."*
- **Collection/goal tracking, "what to do next"** — r/wowforever `1y6ehen` (Forever's Data): *"one place that shows what you have, what's still missing, and exactly where to go to fill the gaps"*.
- **Explicit verification status on uncertain data** — r/wowforever `1wgaia9` (azerotharchive): *"Data is still being verified (some Forever entries are marked UNVERIFIED)"*.
- **Alt / soulbound-on-pickup / gamepad questions** — r/wowaddons `1yiqow4`: *"If you could include whether it is soul bound or not on pickup that would be game changing too"*; *"How does it behave with the gamepad UI?"*.

Notthott scope note: BiS/talent/raid planners/sims asked for in §3 are **out of scope** here (owner rule: no BiS/DPS planners/sims, no faking data).

---

## 4. `community:foreverdb` held-data cross-check

### 4.1 What we hold (SQL, read-only, 2026-12-26)

Query (card SQL): `SELECT kind, property, count(*) FROM v_field_provenance WHERE layer='community:foreverdb' GROUP BY kind, property ORDER BY 3 DESC;`

```
 kind     | property | count
----------+----------+-------
 npc_rare | status   | 15829
(1 row)
```

Value split (`statements` table, same layer):

```
 kind     | property | value_json    | count
----------+----------+---------------+-------
 npc_rare | status   | "not_listed"  | 15415
 npc_rare | status   | "listed"      |   414
```

Provenance metadata (identical on all 15,829 rows):

```
layer=community:foreverdb | source=community:foreverdb rarenpc | source_commit=c739c0abd6a98f0e31c386e0c980b3390ca6abd8 | target_build=1.60.1.71619 | retrieved_at=2026-12-23T15:33:02Z | rank=normal
```

Local artifact named by `head/README.md`: `/home/ian/notthott-external/forever.json.gz` (25,634,393 B, on disk since 2026-12-22). Live `/api/v1/coverage` reports `entity_counts.npc_rare = 15829` and layer `community:foreverdb: 15829` within 863,001 statements / 171,833 entities. So we hold **one ForeverDB-derived field**: rare-NPC listing status for every oracle NPC (414 listed / 15,415 not listed; positive-only annotation, `not_listed` ≠ "not rare").

### 4.2 Is it surfaced on live Notthott? (HTTP-observed + code path)

| Surface | Status | Evidence (2026-12-26, live `127.0.0.1:8123`, sha `048b42ba`) |
| --- | --- | --- |
| **Ask `npc.rare`** (zone list) | **YES — live** | `GET /api/v1/ask?q=rare%20mobs%20in%20Elwynn%20Forest` → HTTP 200, `status=answered`, `intent=npc.rare`, `main="5 listed rare NPCs in Elwynn Forest"`, `body="5 drawn / 0 no-spawn. Source: community:foreverdb rarenpc … commit c739c0ab"`, rows link `/npcs/61`, `/npcs/79`, `/npcs/99`… Also `Where are rare NPCs in Westfall?` → `9 listed rare NPCs in Westfall`. Code: `head/internal/askengine/intents_views.go:2033` (`"rare_status": "listed"`), `engine.go:326`, `ask_wave4.go:87` (aliases), `projection.go:377`. |
| `/api/v1/coverage` | **YES** | `entity_counts.npc_rare=15829`, layers `community:foreverdb: 15829`. |
| **NPC record HTML** `/npcs/{id}` | **NO** | `GET /npcs/61` (Thuros Lightfingers, **listed**) → HTTP 200, 26,862 B; no "rare" string in page text; field grid shows ID/Name/Subname/Level/Zone/Locations/3D model only. `GET /npcs/100` (listed) and `/npcs/79` (listed) likewise. Code: `head/internal/surfaces/records/records.go` has no `rare` reference (the older Python `toolkit/notthott/server.py:3701` chip is not the serving path). |
| **NPC JSON** `/api/v1/npcs/{id}` | **NO (spec drift)** | `GET /api/v1/npcs/61` → fields keys `level, level_display, locations, locations_total, name, name_conflict, npc_quests, zone, zone_id, zone_name, zone_name_source`; no `rare_status`. Yet `head/internal/surfaces/apiv1/openapi.json:8160-8190` documents `rare_status/rare_src/rare_build/rare_commit/rare_evidence` on schema **`NpcRecord`**. |
| **Ask `npc.fact`** | **NO** | `is npc 61 rare` → `intent=npc.fact`, `main="Thuros Lightfingers — Level 11, Zone name Elwynn Forest"` (no rare line). Natural phrasing `what rare npcs are in Westfall` → `not_found` (`npc.fact`); only `rare mobs in …`, `Rare NPCs in …`, `Where are rare NPCs in …?` route to `npc.rare`. |
| **NPC browse** `/npcs` | **NO facet** | Filter form has `q`, `zone`, `level_min`, `level_max` only (no rare facet). |
| **Zone page / map** `/zones/12?pins=rares` | **NO pins** | HTTP 200, 189,221 B; "rare" matches only the quest title *Rare Books* and an inline JS regex — no rare pin/table rows for Elwynn's 5 listed rares. `openapi.json` accepts `pins=…,rares` at the param level (`openapi.json:335`) while its own description says *"no quest giver, flight master, AreaPOI, or rare spawn layer is served by this surface"*. |

### 4.3 Quick wins (zero scraping, no DB rebuild)

1. **Surface held `npc_rare.status` on `/npcs/{id}` + `/api/v1/npcs/{id}`** — data is already in Postgres (`statements`, layer `community:foreverdb`, 15,829 rows) and the OpenAPI `NpcRecord` schema already documents the fields. Add a `Rare status` row with the honest positive-only label (`listed` = curated ForeverDB rarenpc, commit `c739c0ab`, build `1.60.1.71619`; `not_listed` = absence from the 414, never "not rare"; `unknown` on build drift). **Code-only deploy.**
2. **Zone map rare pins** — `npc_spawn` (10,631) + `npc_rare` (15,829) held; openapi's `pins` param already names `rares`. Enable the layer with the counted `listed / drawn / no-spawn` disclosure used by Ask. **Code-only.**
3. **NPC browse rare facet** (`/npcs?rare=listed|not_listed`) + align natural phrasings (`what rare npcs are in X`, `is npc N rare`) with the existing `npc.rare` engine.
4. **Per-record Classic Era change block** from the already-served `/diff` data (`/diff` live: Items 6,668 new / 5,805 only-in-Era / 3,390 changed; field-level rows exist) — record pages currently only carry a generic `/diff` nav link.
5. **Public "recent corrections & data releases" timeline** from `corrections.jsonl` audit + `/data-releases` (release `v2026.12.6` live) — matches ForeverDB's `/whats-new` feedback loop, which repeatedly credits named reporters.

---

## 5. Prioritized transfer matrix for Notthott (11 rows)

Legend — Evidence strength: **Direct-strong** = fetched quote from a ForeverDB thread; **Direct-moderate** = direct citation/credit; **Adjacent-strong** = fetched quote in another Forever-tool thread; **Adjacent-weak** = `snippet_only`/single mention. Effort S ≤ 1 session, M = multi-file code, L = new data layer + UI.

| # | Theme / user ask | Evidence (direct vs adjacent, strength) | What Notthott already does / holds | Concrete improvement (held data or code-only; no scraping, no sims/BiS, no faking) | Effort | Surface |
| ---: | --- | --- | --- | --- | --- | --- |
| 1 | **Show held rare-NPC status on records, not just Ask** | Adjacent-strong (ForeverDB ships `/rares` + addon "rare creatures" map layer; zugzugdb map-demand §3.1); Direct: none (no user praised ForeverDB rares specifically) | Holds `community:foreverdb` `npc_rare.status` 15,829 (414 listed / 15,415 not listed); Ask `npc.rare` live; record/API/map omit it; OpenAPI `NpcRecord` already documents `rare_status` | Emit rare fields on `/api/v1/npcs/{id}` + `Rare status` row on `/npcs/{id}` with positive-only copy + provenance chip; fix openapi↔live drift | S–M | NPC record / API / Ask |
| 2 | **Zone map pin layers: rares (and held NPC/object spawns)** | Adjacent-strong (zugzugdb: *"world you can zoom and pan?"*, *"show it as explored map"*; ForeverDB maps advertise rares + dungeon entrances) | Holds `npc_rare` 15,829, `npc_spawn` 10,631, `object_spawn` 7,677; live zone map serves dungeon entrances + vendor positions only (`openapi.json` zone description) | Add `rares` pin layer (listed rares with spawn points, same counts as Ask) and later `npc_spawn`/`object_spawn` layers with per-layer provenance note; `?pins=rares` already accepted by param docs | M | Zone map |
| 3 | **Stat-aware item filtering + sortable columns** | Adjacent-strong (zugzugdb: sort by columns, *"other stats as columns as well?"* → shipped; `1yie39m` snippet_only: filter armor by +crit/+dodge/+strength); Direct: none | `/items` filters quality, slot, `level_min/max`, q; live item fields expose **no stat array** (items/19019 JSON: quality, ilvl, req level, slot, prices, allowable_class, icon) | **Do not fake**: first measure whether pinned client export carries item-stat tables; if yes, add a derived `item_stat` layer + facets (primary stat, +crit etc.) with provenance; if absent, say so on the page and close the ask | L (measure first: S) | Items browse / item |
| 4 | **"Changed vs Classic Era" on every record** | Adjacent-strong (zugzugdb shipped *"Classic Era vs Forever: changed items now show the old Era tooltip right next to the Forever one"*); ForeverDB advertises "Changes vs Classic" baseline | `/diff` live (policy `live_vs_era`; per-kind/per-field counts: Items 6,668 new, 5,805 only-in-Era, 3,390 changed; Spells 6,820 new / 6,838 changed); record pages only link `/diff` generically | Code-only: per-record "Changed vs Classic Era" block (old → new field values + verdict chip "New in Forever"/"Changed") linking to `/diff`; add "new in Forever" chip on live-only IDs | M | Item / spell / quest / NPC + Diff |
| 5 | **Provenance labelling of PTR / unconfirmed / holdover data** | Direct-strong (C3 *"garbage AI website parsing PTR data"*; C7 *"still labeled as PTR only"*; C1/C2 AI-disclosure distrust); Direct-moderate P1 (citation of *"no observed drop source"*) | Per-field provenance (layer, source, build, raw value), `not in export` vs empty, hotfix `not_recorded`, 5,681 conflicts in `/api/v1/coverage`, PTR/build pins in manifest | Keep the wedge; add explicit "PTR / not-yet-live" handling where layer builds disagree (`world:questie 1.60.1.69893` vs `client 1.60.1.71619`) and never let an old build's row read as live; publish the methodology note ("what we label and why") | S–M | Item / NPC / quest / feature |
| 6 | **"Where does it drop / who sells it" as a first-class empty state** | Direct-moderate (P1: player uses *"ForeverDB reports no observed drop source"* to report a missing pattern); Adjacent-strong (RecipeFinder: *"drops with chances, vendors with prices and reputation, quests and trainers"*) | `item_source` rollup 2,379 items; `vendors` 68 (sparse EG Link sample); item 19019 page: *"Sources — No item-source rows in held layers"*; Ask `who drops item 2589` → *"Drop sources for Linen Cloth: 751 designed, 5 recorded"* | Code-only: standardise the wording to **"no observed drop source recorded"** + "designed (client) vs recorded (player-observed)" split, link to `/vendors` and `/quests` where held, and attach a correction CTA to that state | S | Item / NPC / quest |
| 7 | **Find NPCs by what they drop / quests they give (reduce Wowhead tab-outs)** | Adjacent-strong (`1xn9207`: *"reduce the number of tab-outs to Wowhead … search for creatures by name, by the items they drop, or by the quests they are associated with"*; `1yie39m` couldn't find comprehensive DB) | `/npcs` filters zone + level only; NPC record has `npc_quests` (given/finished) and spawn `locations`; omnibar covers 7 kinds by name/ID; Ask has `item.sources`, `vendors.sold_by`, `npc.quests` | Add `/npcs` facets (rare, has-quests, vendor) and item-page "Dropped by" links where `item_source` has NPC rows; add Ask alias "who drops X" → link NPCs; add zone-NPC list question phrasing (currently `which npcs give quests in Elwynn Forest` → `clarify kind_ambiguous`) | M | NPC browse / item / Ask |
| 8 | **Open, attributed data for addon/tool authors** | Direct-moderate (P4: RecipeFinder *"Data from ForeverDB.net, QuestieDB and Classic"*, One More Thing credits ForeverDB.net; P5 34.4K downloads; P7 2,000+ installs claim) | `/api/v1/openapi.json` (v0.6.2, read-only, no key), `/embed` tooltip script (*"No API key, no cookies, no analytics"*), `/corrections` audit, `/data-releases`, 21 entity kinds in coverage | Code-only docs page "Data for addon/tool authors" (stable endpoints, entity id lists, per-field provenance JSON, build pin, attribution wording); ship fields OpenAPI already promises (rare_status) so integrators can rely on the spec | S | Feature / API |
| 9 | **Level-banded utility without sims** | Direct-strong (C6: *"Level 30 is a poor indicator…"*, *"This is based on a 60 second fight?"*; C5 sims distrust) + Alternative demand for level 60/BiS is explicitly out of Notthott scope | Level range filters on `/items`, `/quests`, `/npcs`; zone level ranges (734 `zone_level` statements); no sims/BiS | Do **not** build sims/BiS; add "Level N" quick presets and an Ask answer for "useful at level N" built only from rows that actually carry level ranges; add a short honesty note on why no simulated rankings exist (deterministic-only rule) | S | Items / quests / NPCs browse + Ask |
| 10 | **Fast, dark, no-ads/no-trackers experience** | Adjacent-strong (zugzugdb: *"No ads, no trackers, loads in under half a second, works on your phone"*; night-mode request shipped quickly) | Dark default palette (site-design); live home HTML loads only `/static/htmx.min.js` + one inline script and contains no analytics/ad strings (grep of `127.0.0.1:8123/` 2026-12-26); JS-off rendering + density gates; HTML 21–189 KB for browsed pages | Keep; make the promise explicit in home-page copy ("No ads. No trackers. Works without JavaScript.") only after re-checking scripts on the deployed sha | S | Home / feature |
| 11 | **Visible feedback loop: credit reporters, show recent data changes** | Direct-strong on ForeverDB's side (P6 `/whats-new`: *"Thanks to the player who reported it"*, *"Thanks to riverjack of Olympus Deplorables for the feedback"*, *"Thanks to the developer who reported it"*); zugzugdb credits reporters and ships within a day | `/corrections` (propose → human review → append-only audit), `/data-releases` (`v2026.12.6`), build-watch, `/diff` | Code-only: public "Recent corrections & data releases" timeline generated from `corrections.jsonl` + release index, naming proposers where present; link it from item/quest/NPC empty states ("missing something? propose a correction") | S–M | Feature / corrections |

### 5.1 Honest notes — what ForeverDB does better, and where our wedge wins

**ForeverDB is materially ahead for specific Forever audiences:**
- **In-game workflow**: single addon (0.92.x, CurseForge 34.4K downloads, 2,000+ installs per owner) + Windows/Linux Uploader, player-recorded drop chances, AH prices refreshed every 3h on tooltips, world map layers (rares/herbs/ore/trainers/dungeons), leveling/quest guide, quest pin handoff with Questie. Notthott is a reference site only (no addon, no uploader, no AH prices).
- **Breadth of guides/tools**: class guides, talents calculator, BiS per level, DPS simulator + rankings, raid planner, combat log replay, armory, guild tools, group finder, Discord bot, 35-endpoint paid API. Notthott deliberately carries none of the planner/sim surfaces.
- **Datamine news cadence**: `/whats-new` and news pages ship several times a week (Dec 20–26 entries) and respond to reporter feedback quickly; Notthott has `/diff` + build-watch but no news/analysis front page.
- **Server-side corrections/comment loop**: ForeverDB acknowledges corrections publicly ("Wrong or missing data", *"thanks to a player's correction"*); Notthott has the audited corrections queue but no public timeline.

**Where Notthott's wedge beats both:**
- **Per-field, build-pinned provenance** on every displayed value (layer, source, commit/build, raw statement) and explicit **empty vs missing** states; `/api/v1/coverage` exposes `conflicts=5,681` instead of hiding them.
- **Deterministic Ask** (typed views, no LLM) — directly answers the community's core complaint about AI-generated/sim data (C1–C5).
- **`/diff` Classic Era vs Forever** at field granularity already live — the exact feature zugzugdb users had to request and had shipped incrementally.
- **No paywall** on the read API / embed tooltips and an auditable corrections log.
- **Held data not yet surfaced**: 414 curated rare NPC flags + 10,631 NPC spawns + 7,677 object spawns, all code-only wins (rows 1–2).

### 5.2 Open decisions (with defaults; dwight §17 can rule)

1. **Rare status wording on records** — default: positive-only (`listed` = curated ForeverDB rarenpc annotation, commit `c739c0ab`, build `1.60.1.71619`; `not_listed` shown only in provenance drawer, never as "not rare"); alternative: hide `not_listed` entirely. *Unblocks rows 1–2.*
2. **Item stats layer** — default: run a read-only measurement of the pinned client export first; if no per-item stat rows exist, publish an explicit "stats not in held layers" note rather than a partial filter. *Unblocks row 3.*
3. **Public feedback timeline** — default: generated from existing `corrections.jsonl` (fields observed: `audit_id`, `kind`, `id`, `field`, `current`, `proposed`, `evidence`, `notes`, `status`, `submitter`, `timestamp`; 1 record today) + release index; credits use the `submitter` handle only when it is a human-provided public handle and the corrections form says so, otherwise counts-only. *Unblocks row 11.*

### 5.3 Smallest first slice (one card)

**Surface the held `npc_rare.status` everywhere it belongs** (code-only, no DB rebuild): add `rare_status`/`rare_src`/`rare_build`/`rare_commit` to `/api/v1/npcs/{id}` (matching the already-published OpenAPI `NpcRecord` schema), render a `Rare status` row on `/npcs/{id}` for listed NPCs (`/npcs/61` Thuros Lightfingers as the live fixture), add the `rare` option to `/npcs` browse filters, and verify `?pins=rares` on `/zones/12` renders the 5 Elwynn listed rares with the same counts as `GET /api/v1/ask?q=rare%20mobs%20in%20Elwynn%20Forest`. Acceptance: the three surfaces agree on **414** listed / **15,415** not listed and on Elwynn **5**, with provenance `community:foreverdb rarenpc commit c739c0ab build 1.60.1.71619`; JS-off rendering and density budget pass.

### 5.4 Out of scope of this report

- Wowhead community feedback (sibling card).
- Any code change, issue creation, branch/PR, DB write, or deploy.
- Any ForeverDB `/api/` call, crawl/batch/map fetch, login/anti-bot bypass, or data/layout copying from ForeverDB.
- Building sims, BiS, talent/raid planners, AH-price tooltips, addons, or server-status features.
- Treating the zugzugdb, azerotharchive, Forever Bestiary, Forever's Data or RecipeFinder feedback as ForeverDB feedback.
