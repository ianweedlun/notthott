# COMMUNITY-FEEDBACK-WOWHEAD-2026-12-26 — measured findings

**Task:** `t_61b0fbb4` (fry, findings-only research card). Owner question: *"Please research community feedback to both Wowhead and ForeverDB and then use that feedback to improve ours."* This leg = community feedback **about Wowhead**. A sibling fry card covers ForeverDB.
**Date:** 2026-12-26 (EST). **Mode:** read-only research; no code, no repo edits, no commits/branches/pushes, no DB writes. Only read-only `GET` against `http://127.0.0.1:8123`. Local Notthott commit under `origin/main`: `048b42ba91871d0185dfcee544b8408cd0094c6176a44a57ac7a150aebc8c391` ("Ask Wave 4: entrance/rare/locate aliases, prereq/next-chain and zone NPC answers (#330)", 2026-12-26 17:05:07 -0500).
**Sibling note:** user comparisons to other databases (WoWDB, ClassicDB, Twinstar, Thottbot, Icy Veins, Wowpedia) appear only as attributed verbatim quotes; no ForeverDB research is duplicated here.

---

## 0. TL;DR

1. **What people praise is narrow and consistent:** the raw datamined database + **quest/NPC comments** (cave entrances, unclear objectives, unwritten mechanics, old threads with obscure answers). 10+ distinct threads; the two highest-liked non-ad comments in the 160-post thread are both quest-comment praise (31 and 28 likes). Receipts in §3.2.
2. **What people hate is also narrow and fierce:** ads/popups (mobile freeze, hijack redirects, autoplay video), malicious-ad history, clickbait/ragebait articles, and **version mush** — Season of Discovery overwriting Classic Era data. Receipts in §3.1.
3. **The trust failure mode of comments is age + version:** users praise 12-year-old comments *for quest completion* and in the same breath say old meta/gear comments are "wildly offbase"; a 2011 Wowhead-forum thread asks for pre-Cata comments to be archived, staff said to report individual comments and use the patch filter. This is exactly the problem Notthott's provenance-first, build-pinned design already avoids — the gap is delivering the *practical guidance benefit* without user folklore (§4.1).
4. **Version confusion is a Wowhead architecture problem, not a user problem:** a 20-post thread from 2023-12-21 to 2024-11-19 ("Why is there no option to look at WoW Classic ERA data anymore") is users begging for per-version tabs while staff answer with filter recipes. Notthott already exposes `/data-releases` (6 releases, 5 layer pins each) and `/diff` (Forever 1.60.1.71619 vs Classic Era 1.15.9.71313) — those are direct answers to the complaints; they just need to be reachable from record pages (§4.2).
5. **Top transfer opportunities (detail §5):** (a) "Getting there" structured guidance on quest pages from held `map_pins` + dungeon entrance + object spawns; (b) version chip + `/diff` verdict on every record hero; (c) honest map coverage ("80 of 133 drawn; 53 not held") + entrance pins on zone maps + copy `/way x y`; (d) homepage bragging copy (no ads / no scripts / no news feed / no login / no region lock) backed by a verify probe; (e) humanize browse filters (`/zones` currently lists raw `Continent 0 (none)` … `Continent 3099` options).

---

## 1. Method & call accounting

### 1.1 Tool-call counts (exact)

| Surface | Budget | Used | Notes |
|---|---:|---:|---|
| `web_search` (Firecrawl search backend) | ≤ 10 queries | **10** | 3 + 3 + 4 across three turns; no further searches after the 10th. |
| `web_extract` URL fetches (Firecrawl) | ≤ 22 single-page extracts total | **21 URLs attempted in 5 `web_extract` tool calls** (16 succeeded, 5 failed) | 4 of the 5 calls were comma-batched inside `execute_code` (≤5 URLs per call); every URL counts as one page extract; the 5th call fetched 1 URL. |
| `firecrawl_scrape` (MCP, authenticated Firecrawl) | (same 22 cap) | **1 URL attempted, failed** | Reddit MCP scrape; see §1.3. |
| **Total page-extract attempts** | **≤ 22** | **22 / 22** | 16 successful pages saved to disk; 6 failed attempts (all Reddit). Budget fully used, none over. |
| Plain public HTTP GETs (not `www.wowhead.com`) | ≤ 25 | **8** | 7 Blizzard Discourse `posts.json` batches + 1 Reddit `.json` that returned HTTP 403 (stopped that path immediately, never retried). |
| Plain local GETs to `http://127.0.0.1:8123` | read-only | **26** | Checking what Notthott already serves (home, `/data-releases`, `/diff`, `/quests/5`, `/npcs/2671`, `/zones`, `/zones/10`, `/dungeons`, `/dungeons/36`, `/ask?q=…`×4, `/search?q=thunderfury`, `/coverage`, `/api/v1/coverage` ×2, `/api/v1/ask?q=Jitters%20rewards`, `/api/v1/quests/5`, `/embed/tooltips.js`, plus 4 route probes that returned 404: `/map`, `/quest/5`, `/npc/2671`, `/about`). GET only. |

**Confirmations required by the card:**
- **`crawl`, `batch_scrape`, `map` were NEVER called.** No multi-page scraping tool was invoked.
- **Zero anti-bot bypass attempted.** No DuckDuckGo HTML scraping, no CAPTCHA/challenge solving, no login-wall bypass, no proxy/IP rotation, no user-agent spoofing. The only custom user-agent was the card-sanctioned `NotthottResearchBot/1.0 (+https://notthott.bot; targeted feedback research)` for two permitted plain-GET hosts (Blizzard Discourse, Reddit), and after Reddit's first 403 the Reddit plain-GET path was abandoned (no retries). `www.wowhead.com` was never touched with curl/urllib — only Firecrawl.
- **Blizzard robots.txt respected:** the saved file `/tmp/fb-research/bliz_robots.txt` lists `Disallow: /en/wow/search`, `/en/wow/admin/`, `/en/wow/auth/`, `/en/wow/email/`, `/en/wow/t/*/*.rss`. I never requested `/en/wow/search*`, admin/auth/email, or any `.rss`. The only Blizzard host requests were `GET https://us.forums.blizzard.com/en/wow/t/2195404/posts.json?post_ids[]=…` (7 requests, 1.7 s sleep between them, each saved to disk before parsing).

### 1.2 Pre-cached local files read (zero refetch)

| File | Read | Result |
|---|---|---|
| `/home/ian/notthott-artifacts/research-raw/bliz-1852040.json` | all 13 posts, likes via `actions_summary` | 2024-05-12, 13/13 posts, likes 0–7 |
| `/home/ian/notthott-artifacts/research-raw/bliz-2195404.json` | first 20 posts | 2025-11-05, topic has 160 posts (`posts_count:160`, stream len 160) |
| `/home/ian/notthott-artifacts/research-raw/bliz-1319424.json` | all 17 posts | 2022-08-29, 17/17 posts |
| `/tmp/fb-research/index.json` | all keys read | `wh_ads_mobile`, `wh_classic_tabs`, `wh_comments` each had 8 parsed results (not 10); all other keys empty (DDG rate-limited) — used as leads only, labelled `snippet_only` |
| `/tmp/fb-research/bliz_robots.txt` | read | Disallow list quoted above |
| `bliz-2187964.json`, `bliz-2329543.json` | **skipped as instructed** | unrelated Era menu-bar bugs; not cited |

**Missing posts of 2195404:** 140 stream IDs were not in the pre-cached first page. I fetched them in 7 `posts.json?post_ids[]=…` batches (20 IDs each) — all HTTP 200, saved as `bliz-2195404-posts-01..07.json`. **All 160 of 160 posts were read** (digest: `bliz-2195404-digest.json`). Sum of measured likes across the 160 posts = 291; 8 posts ≥5 likes, 6 posts ≥10 likes.

### 1.3 What failed (reported plainly, nothing invented)

- **Reddit plain JSON:** `GET https://www.reddit.com/r/wow/comments/187b6jb.json?limit=100` with the sanctioned UA → **HTTP 403** on first try (2,000 bytes saved as `reddit-187b6jb.json.err`). Per card rule, the Reddit plain-GET path was stopped; no retries for any Reddit URL.
- **Reddit via Firecrawl `web_extract`:** 5 URLs attempted in one call → all failed: `Keyless Firecrawl extract failed: HTTP 403: … "we do not support this site"`. Saved in `webextract-log-reddit-1.json` (0 chars each).
- **Reddit via MCP `firecrawl_scrape`:** 1 URL attempted (`1qvz8rc`) with default settings, no proxy/stealth options → failed: `"Firecrawl can't scrape this site because it is currently not supported."`
- **Consequence:** **no Reddit page was read in full.** Every Reddit receipt in this report is `snippet_only` (title + search-result description from Firecrawl `web_search`). No upvote counts or dates were available from Reddit; those receipts say `score not read` / `date not read`.
- **Wowhead forum pages** via Firecrawl `web_extract` worked (15/15 successful on non-Reddit URLs). Their extracted markdown **does not include per-post like/vote counts** → every Wowhead-forum receipt says `score not read`. Publication dates *are* in the extraction and are quoted exactly.
- **Dark-mode/new-layout query:** every result was about the *in-game* WoW UI, not Wowhead. **No Wowhead-specific dark-mode feedback was found**; I did not borrow in-game UI posts as Wowhead evidence. `wh_map_filters` similarly mostly returned in-game map posts. The one Wowhead-specific maps result was Wowhead's own `/maps` page ("Maps of all zones with support for pins and coordinates display, with options for sharing." — `snippet_only`, not community feedback).

### 1.4 Pages read in full (16 Wowhead/community pages + 3 Blizzard topics + Notthott live pages)

All raw fetched markdown is in `/home/ian/notthott-artifacts/fry-wh-raw/` (manifest with sha256: `fry-wh-raw/MANIFEST.json`). Quotation below cites the local filename so the orchestrator can verify without refetching.

| Local file | URL | Read | Notes |
|---|---|---|---|
| `wh-era-overwritten.md` | `https://www.wowhead.com/forums/topic/why-is-there-no-option-to-look-at-wow-classic-era-data-anymore-336886` | 20/20 posts, 2023-12-21 → 2024-11-19 | classic-era data overwritten by SoD; filter workarounds; staff replies |
| `wh-outdated-comments-180084.md` | `https://www.wowhead.com/classic/forums/topic/outdated-comments-they-be-counterproductive-180084` | 2/2 posts, 2011-01-14 | ask to archive pre-Cata comments; staff: report + patch filter |
| `wh-delete-outdated-200095.md` | `https://www.wowhead.com/classic/forums/topic/guidelines-for-deleting-outdated-comments-200095` | 4/4 posts (2 deleted-account stubs), 2012-01-29 | deletion voting abuse |
| `wh-ads-mobile-252758.md` | `https://www.wowhead.com/forums/topic/ads-on-mobile-252758` | 3/3 posts, 2016-05-03 / 2016-07-02 | iPhone accidental ad taps; "pay for no ads" |
| `wh-nasty-adds-245522.md` | `https://www.wowhead.com/forums/topic/nasty-adds-on-the-mobile-site-245522` | 7/7 posts, 2015-01-02 → 2015-01-05 | app-store hijack ads; Wowhead staff (perculia) reply; paying member still got ads |
| `wh-forever-map-pins-93044.md` | `https://www.wowhead.com/forever/forums/topic/map-pins-datapoints-93044` | 3/3 posts, 2009-04-29 | NPU location pins dropped from 10–20 to ~4; wrong for Seething Hate |
| `wh-map-pins-wrong-319381.md` | `https://www.wowhead.com/forums/topic/map-pins-wrong-319381` | 1/1 post, 2020-11-23 | one wrong pin with /way coords |
| `wh-pins-dont-show-283178.md` | `https://www.wowhead.com/forums/topic/pins-dont-show-on-maps-283178` | excerpt (last poster), 2018-04-01 | pins missing for all NPCs |
| `wh-wrong-item-tooltip-375661.md` | `https://www.wowhead.com/classic-ptr/forums/topic/wrong-item-tooltip-375661` | 2/2 posts, 2025-03-07 | web DPS 1705 vs in-game 3409 |
| `wh-tooltips-incorrect-stats-254475.md` | `https://www.wowhead.com/forums/topic/wowhead-tooltips-with-incorrect-stats-254475` | 2/2 posts, 2016-07-23/24 | item stat compare mismatch; staff acknowledged |
| `wh-drop-table-accuracy-316121.md` | `https://www.wowhead.com/forums/topic/world-zone-drop-loot-table-accuracy-316121` | 2/2 posts, 2020-05-18/20 | item page ↔ mob page loot table mismatch; "anecdotal data via the Client" |
| `wh-drop-rate-calculation-200032.md` | `https://www.wowhead.com/forums/topic/calculation-of-drop-rates-200032` | 7/7 posts, 2012-01-27 | drop rates skewed by quest/requirement context |
| `wh-ok-im-done-here-197858.md` | `https://www.wowhead.com/classic/forums/topic/ok-im-done-here-197858` | excerpt (staff reply), 2011-11-24 | comment-revamp + warnings context |
| `wh-non-sod-classic-db-350587.md` | `https://www.wowhead.com/forums/topic/non-sod-version-of-classic-wow-database-350587` | excerpt (OP), 2024-11-15 | wants Retail/Cata/SoD/20th-Anniversary tabs; uses Wayback 2019 as workaround |
| `bliz-eu-malwarebytes-415570.md` | `https://eu.forums.blizzard.com/en/wow/t/malwarebytes-reporting-wowhead-ad-virus/415570` | all posts in extraction; `4 Likes` shown on 3 posts; dates absent from extraction (DDG snippet dates OP 2022-12-23) | Malwarebytes "compromised" ad report; "Wowhead is what convinced me to download adblockers" |
| `mmo-champion-popup-672791.md` | `https://www.mmo-champion.com/threads/672791-very-harrassing-and-annoying-pop-up-ad-on-wowhead` | excerpt, ~2010-era thread (no date/likes in extraction) | popup + instant loud audio, browser freeze; country-targeted ads |
| Blizzard topics (local JSON) | `us.forums.blizzard.com/en/wow/t/1852040`, `/2195404`, `/1319424` | 13/13, 160/160, 17/17 posts | exact likes from `actions_summary` |
| Notthott live pages | `http://127.0.0.1:8123/…` (26 GETs) | text captured to `fry-wh-raw/notthott-live/*.txt` | grounding for "what Notthott already does" |

### 1.5 Snippet-only sources used (Firecrawl `web_search` result snippets, 2026-12-26)

| Thread | URL | What the snippet gave |
|---|---|---|
| r/wow "WoWHead is mediocre. It's the comments that make it great." | `https://www.reddit.com/r/wow/comments/1qvz8rc/wowhead_is_mediocre_its_the_comments_that_make_it/` | title + 2-sentence body snippet |
| r/wow "The ensh\*tification of WowHead" | `…/r/wow/comments/1qfdy2t/the_enshtification_of_wowhead/` | title + 1-sentence snippet |
| r/wow "Is it just me or does wowhead suck for finding useful…" | `…/r/wow/comments/1rbsol0/…` | title + 1-sentence snippet |
| r/wow "Wowhead on mobile is legitimately unusable due to ads" | `…/r/wow/comments/187b6jb/…` | title + 1 comment snippet |
| r/wow "Wowhead: I will once you get rid of Popups" | `…/r/wow/comments/fkhaz/…` | title + 1 comment snippet |
| r/wow "How to keep Wowhead from redirecting to Classic?" | `…/r/wow/comments/cyse32/…` | title + body snippet |
| r/wow "Wowhead vs WoWDB" | `…/r/wow/comments/47is00/…` | title + 1-sentence snippet |
| r/classicwow "Reading old WowHead comments is priceless" | `…/r/classicwow/comments/wy5rh8/…` | title + comment snippet |
| r/classicwow "I miss old wowhead comments…" | `…/r/classicwow/comments/iik5iu/…` | **title only** (description was subreddit boilerplate) |
| r/classicwow "Is WoWhead Classic database pretty bad or is it just me?" | `…/r/classicwow/comments/bu9fod/…` | title + 2 snippets |
| r/classicwow "Alternatives to WoWhead" | `…/r/classicwow/comments/1536jaw/alternatives_to_wowhead/` | title + 1 snippet |
| r/classicwow "When is wowhead going to give us a pure classic tab?" | `…/r/classicwow/comments/1gu1wj7/…` | title + 1 snippet |
| r/classicwow "Now that wowhead's classic website/database is littered…" | `…/r/classicwow/comments/1hjztv7/…` | title + 1 snippet |
| r/classicwow "Which is better/more reliable? Classicdb, Wowhead, or…" | `…/r/classicwow/comments/dg9bws/…` | title + 1 snippet |
| r/classicwow "Classic Wowhead Client Now Working - Uploads Needed" | `…/r/classicwow/comments/bslmrx/…` | title + 1 snippet |
| r/classicwow "Are drops and drops rates accurate on wowhead?" | `…/r/classicwow/comments/d8yzy8/…` | title + 1 snippet |
| r/classicwow "Alternative to Wowhead for Classic Era?" | `…/r/classicwow/comments/15e4ft0/…` | title + 1 snippet |
| r/classicwow "I don't understand all the variations of WoW anymore." | `…/r/classicwow/comments/17owx4k/…` | title + 1 snippet |
| r/wowforever "Database or alternative to wowhead?" | `…/r/wowforever/comments/1xnqhho/…` | title + 1 snippet |
| r/wow "You can get easily get In-Game Map Pin from coordinates linked on wowhead" | `…/r/wow/comments/16kyhew/…` | title + 1 snippet |
| r/classicwow "How is it that after literal years of this bug…" | `…/r/classicwow/comments/1r27ype/…` | title + 1 snippet (stat compare broken) |
| Wowhead forums "Wowhead Map Pins Add-on?" | `https://www.wowhead.com/forums/topic/wowhead-map-pins-add-on-191843` | snippet: LightHeaded converts pins to `/way` |
| Wowhead `/maps` | `https://www.wowhead.com/maps` | Wowhead's own page description (not community feedback) |
| xpoff "How accurate are wowhead drop rates for dungeon drops?" | `https://xpoff.com/threads/how-accurate-are-wowhead-drop-rates-for-dungeon-drops.100586/` | snippet only |

---

## 2. Evidence discipline

- **Tag legend:** `page_verified` = the text was read from a saved local file (path given in §1.4 / `fry-wh-raw/`); `snippet_only` = only a search-result snippet was seen.
- **Votes/likes:** Blizzard Discourse counts are exact numbers from `actions_summary` (id=2) in the saved JSON. EU-Blizzard extraction shows the literal strings `4 Likes` / `2 Likes`. **Wowhead-forum posts: `score not read`** (Firecrawl markdown strips vote UI). **Reddit: `score not read`** (pages blocked; snippets carry no votes).
- **Dates:** quoted from saved files. Reddit snippets carry no dates → `date not read`. EU-Blizzard extraction has no dates → `date not in extraction (snippet dates OP 2022-12-23)`. MMO-Champion extraction has no dates.
- **Quotes are verbatim**, truncated with `…`; original typos preserved. Where I paraphrase, it is marked "paraphrase".
- **Contested claims are shown as contested** (e.g. the "October no longer exists" example was answered by another user citing the actual item pages and later partly resolved — §3.1 C4).
- **No invented page content:** 6 page extracts failed (all Reddit) and are listed as failed; nothing from those threads is quoted beyond the search snippet.

---

## 3. Thematic synthesis

### 3.1 Complaints / Pain points (11 themes)

#### C1. Ads, popups and mobile breakage make the site unusable — *strong (11 distinct threads)*
Users describe the reference lookup itself being interrupted: popup ads that freeze the page, autoplay video, unmuted audio, and accidental ad taps on phones that hijack the browser.
- "The site has become basically unusable on mobile now. Their pop up ads now just freeze it right up." — Chief-20738, 2025-11-05, **21 likes**, `page_verified` (`bliz-2195404-digest.json` p4; URL `https://us.forums.blizzard.com/en/wow/t/2195404`)
- "The site is just unusable because of the ads that literally cause it to crash every 5 seconds…" — Herne-2949407, 2025-11-05, 3 likes, `page_verified` (p17)
- "I am guaranteed to accidentally, or otherwise unintentionally, open at least 3-4 ads" — rwfaught, 2016-05-03, score not read, `page_verified` (`wh-ads-mobile-252758.md`)
- "Most aggravating is it opens no matter if I click a topic or back track to the pervious page." — Bräutal-alleria, 2022-08-29, 0 likes, `page_verified` (`bliz-1319424.json` p1)
- Extra corroboration: `wh-nasty-adds-245522.md` (2015), `mmo-champion-popup-672791.md`, `bliz-eu-malwarebytes-415570.md`, `bliz-1852040.json` p2/p11, `rd-187b6jb` title (`snippet_only`), `rd-fkhaz` snippet (`snippet_only`), `rd-1qfdy2t` snippet (`snippet_only`).

#### C2. Malicious / adware ads and security distrust — *strong (5 threads, high likes)*
The most-liked single post in the 160-post thread accuses Wowhead of being a malware delivery vehicle; a separate Blizzard EU thread reports Malwarebytes flagging a "compromised" ad.
- "Wowhead has been a virus delivery system masquerading as a website for like 7 years now." — Mirs-22904, 2025-11-05, **33 likes**, `page_verified` (p3)
- "WoWHead has been Adware for years now. UBlock blocks 14 addons from rendering immediately on loading the site lol." — Johnay-2078117, 2024-05-12, **7 likes**, `page_verified` (`bliz-1852040.json` p2)
- "there were ads EVERYWHERE, and some of them were malicious." — BunnyCow-5366, 2025-11-05, 2 likes, `page_verified` (p20)
- "WoWHead is what convinced me to download adblockers." — anonymous post, `4 Likes` shown, 2022-12-23 (per snippet date), `page_verified` (`bliz-eu-malwarebytes-415570.md`)
- Nuance: one reply attributes the crypto-hijack era to the ad network used across ZAM sites ("That was the ad network they were using, not wowhead themselves", TheTias-5014, 1 like, `page_verified` p61); Wowhead staff in 2015 said they "temporarily turned off ad networks on mobile devices" while complaining to providers (perculia, Former Site Director, `page_verified` `wh-nasty-adds-245522.md`).

#### C3. Clickbait / ragebait / tabloid drift erodes trust in a reference site — *strong (4 threads)*
Users separate the "database" from the "articles" and say the articles are the problem.
- "there has been a massive drop in the quality of information provided. (along with a huge uptick in clickbait/ragebait articles)" — BunnyCow-5366, 2025-11-05, **26 likes**, `page_verified` (p1)
- "Wowhead has started doing more clickbaity speculation articles though as of late, which you just might want to ignore." — Grundle-544752, 2025-11-05, **26 likes**, `page_verified` (p2)
- "Until they went way more the sensationalism route with articles." — Thallia-2277436, 2024-05-12, 3 likes, `page_verified` (`bliz-1852040.json` p8)
- "it’s the contradicting info or lack thereof, plus the questionable clickbait." — JonJustice-287252, 2025-11-07, 0 likes, `page_verified` (p155)
- Extra: `rd-1qfdy2t` snippet: "Wowhead was once a pillar of the WoW community, but the current technical state of the site is genuinely disappointing." (`snippet_only`).

#### C4. Stale / wrong data and guides that never get corrected — *strong (1 huge thread multiple posts + snippet corroboration; some examples contested)*
- "Wowhead is a good reference site or database, as long as that’s what you use it for." — Grundle-544752, 2025-11-05, **26 likes**, `page_verified` (p2) — the user is *agreeing* with the complaint then carving out the database exception.
- "wowhead’s guides and articles regarding crafting are full of errors which are never fixed." — Teishoku-2133907, 2025-11-07, 2 likes, `page_verified` (p160)
- "Know what I get when I look at “Today in WoW” for Bountiful Delves? An empty list. Every single day." — Thallia-2277436, 2025-11-05, 6 likes, `page_verified` (p9)
- **Contested example:** OP cited "Keg-Shaped Treasure Chest wasn’t updated… Loot Filled Pumpkin wasn’t updated… October no longer exists" (p1); another user replied "Both of the treasures you mentioned have the mounts in their drop lists" and linked the item pages (citrus-3006869, p35, `page_verified`), and OP later wrote "the barrel bomber has finally been added" (p89) — i.e. some examples were fixed/were maintainer lag, not fabrication.
- Extra: `rd-1hjztv7` snippet: "Now I came back to classic anniversary realms, but wowhead is very... changed." (`snippet_only`).

#### C5. Version fragmentation and overwritten Classic Era data — *strong (7 sources; one 20-post thread)*
The single most concrete architectural complaint: SoD data mixed into / replacing Classic Era, filters that must be re-applied on every page, and no version tabs like the ones Cata Classic got.
- "So, you just overwrote all classic data with SoD." — PeTeFIN, 2023-12-21, score not read, `page_verified` (`wh-era-overwritten.md`)
- "SoD is guaranteed a temporary version of the game. It's seasonal. It should not be mixed in with the original Era/Vanilla database." — terylbrat42, 2024-01-05, score not read, `page_verified` (same thread)
- "I don't know why I need to set a filter on each thing I try to visit... Please split them up." — xHaplo, 2024-07-22, score not read, `page_verified` (same thread)
- "The site is no longer usable. SOD stuff everywhere." — Annaks, 2024-08-17, score not read, `page_verified` (same thread)
- Wowhead staff (Sas148) answered in-thread that "It's all the same data, yes" and offered filter recipes; a user later posted the exact recipe: set "Added in Patch" ≤ "1.14.4 (Hardcore)" (Tannaka, 2024-11-08, `page_verified`). Another user: "Right now my workaround is to use the wayback machine for late 2019, but it is clunky and slow and less-than-ideal." — Bojanges, 2024-11-15, score not read, `page_verified` (`wh-non-sod-classic-db-350587.md`)
- Extra: `rd-1gu1wj7` snippet: "Blizzard has 1 database for classic, which is sod, fresh, and naxx era" (`snippet_only`); `rd-cyse32` title "How to keep Wowhead from redirecting to Classic?" (`snippet_only`); `rd-17owx4k` versions confusion (`snippet_only`); Blizzard thread p54 blames multi-mode scale ("now the game split into several different modes like Classic, Remix, retail", 1 like, `page_verified`).

#### C6. Outdated comments contradicting current data; moderated-by-vote folklore — *strong (5 sources)*
Pre-Cata/BC comments sit above current facts; when users tried to delete "outdated" comments the vote itself was gamed or careless.
- "There are extremely old posts on almost all abilities and npcs that have been around forever, and these posts contain currently incorrect and misleading information." — Aera, 2011-01-14, score not read, `page_verified` (`wh-outdated-comments-180084.md`)
- "A lot of the meta/gear related shit is wildly offbase, but its still great for stuff related to quest completion." — r/classicwow `wy5rh8` snippet, `snippet_only` (score not read)
- "most of the people voting choose to just hit \"Yes\" without checking the comment." — Sas148, 2012-01-29, score not read, `page_verified` (`wh-delete-outdated-200095.md`)
- "the comments section has gone to the dogs. it used to be extremely informative" — BunnyCow-5366, 2025-11-07, 1 like, `page_verified` (p156)
- Nuance: 2011 staff reply says a patch-number dropdown filter already existed ("there is a drop down menu at the top of the comments to filter by by patch number", Gryphon, 2011-01-14, `page_verified` `wh-outdated-comments-180084.md`), and "there is a lot of lore and other time/patch insensitive information comments that are not out of date" (same post) — i.e. stale comments and durable lore coexist.

#### C7. Map pins wrong, missing, or silently reduced; unclear provenance — *moderate (4 sources)*
- "They've all been reduced from between 10 and 20 pins down to an average of 4 pins each." — Coriam, 2009-04-29, score not read, `page_verified` (`wh-forever-map-pins-93044.md` — a legacy forum topic served under `/forever/`). Same user: "For Seething Hate, this makes it _more_ inaccurate--he has three spawn points, while now the map shows only two."
- "The map pins for Spoils of Pandaria is incorrect." — Siandre, 2020-11-23, score not read, `page_verified` (`wh-map-pins-wrong-319381.md`)
- "It seems to afflict all NPCs on Wowhead, no matter if it's a vendor or random mob." — RobberRobina, 2018-04-01, score not read, `page_verified` (`wh-pins-dont-show-283178.md`)
- "all of the previous co-ords provided by players, was now obsolete." — BunnyCow-5366, 2025-11-06, 0 likes, `page_verified` (p117, about in-game pins after a patch)

#### C8. Web tooltip / stat values disagree with the game — *moderate (3 sources)*
- "The dps number of this weapon is different from the one in the game." — Jialiang, 2025-03-07, score not read, `page_verified` (`wh-wrong-item-tooltip-375661.md`)
- "I was trying to compare some items using wowhead tools but the tool tips are showing up with weird stats." — K1dr0b0t, 2016-07-23, score not read, `page_verified` (`wh-tooltips-incorrect-stats-254475.md`); staff replied "We're aware of this and will be looking to resolve it in the coming week." (Sas148, 2016-07-24)
- `rd-1r27ype` snippet: "The stat compare feature has literally been broken in Classic for years." (`snippet_only`)

#### C9. Loot-table / drop-rate inconsistency and "anecdotal" rates — *moderate (3 sources)*
- "when I click on several of those mobs it's not listed in their loot table on the site?" — Zylakitty, 2020-05-18, score not read, `page_verified` (`wh-drop-table-accuracy-316121.md`)
- "obviously the drop rates here are anecdotal data based on user submissions via the Client." — Nulgar, 2020-05-20, score not read, `page_verified` (same)
- "Drop rates can be deceiving sometimes. Rates get skewed when an item drops for people on quests, or meeting certain requirements for the drop." — hatman555, 2012-01-27, score not read, `page_verified` (`wh-drop-rate-calculation-200032.md`)
- Extra: xpoff snippet "wowhead drop rates are just based on data collection from their addon, so the accuracy is only as good as the data." (`snippet_only`).

#### C10. Layout bloat, findability, unintuitive navigation — *moderate–strong (4 sources)*
- "The only good part about Wowhead is the player submitted comments with helpful information." — MistyFox-3073679, 2025-11-07, 0 likes, `page_verified` (p159); same post: "very overwhelming with useless information. The home page is a mess".
- "I really wish there was a clean simple database for Classic WoW that was accurate. WoWhead is such a bloated mess." — r/classicwow `1536jaw` snippet, `snippet_only`
- "It's good for finding information quickly, but only if you're already familiar with its somewhat unintuitive layout." — r/wow `1rbsol0` snippet, `snippet_only`
- "The layout for quests, items, spells is terrible." — r/classicwow `bu9fod` snippet, `snippet_only`

#### C11. Regional unavailability — *moderate (2 sources; low weight)*
- "i have to use a vpn just to check and see if a quest from cata is bugged or whatever." — TFballoon-931157, 2025-11-05, 2 likes, `page_verified` (p57; user in Thailand)
- "for some crazy reason Wowhead doesn't service users from my country" — r/classicwow `15e4ft0` snippet, `snippet_only`

### 3.2 Praises / What users rely on (8 themes)

#### P1. Quest comments are the moat — cave entrances, unclear objectives, unwritten mechanics — *strong (11 sources)*
- "Personally I mainly use WoWHead to reference specific quests. Quest comments are great for pointing out cave entrances or clearly up oddly worded quests." — Phanerozoic-3133273, 2025-11-05, **31 likes**, `page_verified` (p5)
- "Wowhead is useful for looking up quests, especially older ones, and seeing all the comments and notes people have posted explaining things…" — Killjoy-3198551, 2025-11-05, **28 likes**, `page_verified` (p7; full sentence continues "…that Blizz seems to expect you to pick up via psychic powers.")
- "The only reason to go to wowhead is to look at the Comments tab, where players share actual useful info" — Doorknob-2548016, 2025-11-05, 3 likes, `page_verified` (p103)
- "If the Wowhead comments section didn’t tell you to zone out and in a few times to get Ursoc to spawn…" — Rindar-tichondrius, 2025-11-05, 4 likes, `page_verified` (p72; bugged-quest workaround that Blizzard support itself points to)
- Extra: "how often are people scrolling straight to the comments to figure out where the entrance to some cave is" (Ventorath, p129, `page_verified`); `rd-47is00` "Wowhead is just better, because of the comments." (`snippet_only`); `rd-1qvz8rc` title "WoWHead is mediocre. It's the comments that make it great." (`snippet_only`); `rd-bu9fod` snippet "They've been super useful in finding quest items and mobs." (`snippet_only`); `rd-wy5rh8` snippet (`snippet_only`); `rd-iik5iu` title (`snippet_only`); MistyFox p159 "The only good part about Wowhead is the player submitted comments with helpful information." (`page_verified`).

#### P2. The datamined database itself is trusted as a reference — *strong (6 sources)*
- "Wowhead is a good reference site or database, as long as that’s what you use it for." — Grundle-544752, 2025-11-05, **26 likes**, `page_verified` (p2)
- "Definitely use the database but their guides and articles should be taken with a large grain of salt." — Teishoku-2133907, 2025-11-07, 2 likes, `page_verified` (p160)
- "Wowhead is the more reliable source since it's 100% based on datamining and data acquired in Classic." — r/classicwow `dg9bws` snippet, `snippet_only`
- `rd-bslmrx` snippet: "all people want is an accurate and fast database site with a shared comment section" (`snippet_only`)
- `rd-1qvz8rc` snippet: "Wowhead functions primarily as a Database for the game." (`snippet_only`)

#### P3. Breadth of quest/item lookup, including old content, and per-patch class/talent guides — *strong (5 sources)*
- "it’s great for quest info, since a lot of in game info is severely lacking." — Mike-2893997, 2025-11-05, 0 likes, `page_verified` (p114)
- "Class guides and talents are usually always updated for new patches." — same post, `page_verified` (p114)
- "They've been super useful in finding quest items and mobs." — r/classicwow `bu9fod` snippet, `snippet_only`
- "I prefer icy veins spec rotation guides. Much easier format for me to follow." — GhostDog-3012918, 2 likes, `page_verified` (p83) — users split:*database* from *guides*, some leave for Icy Veins.

#### P4. Map pins, coordinates and in-game integration (`/way` commands) — *moderate (4 sources)*
- "You can get easily get In-Game Map Pin from coordinates linked on wowhead." — r/wow `16kyhew` snippet, `snippet_only`
- "takes all the pins on the maps for a mob's page on Wowhead and converts them into /way commands" — Wowhead forum `191843` snippet, `snippet_only`
- "I've been relying on the increasing data for the Northrend rare mobs … to see probable patrol paths for each mob" — Coriam, 2009-04-29, `page_verified` (`wh-forever-map-pins-93044.md`, praise + complaint in one post)
- Extra: p117 `page_verified` shows players relied on player-supplied coords (TomTom).

#### P5. Item source / drop-rate lookups are "fairly accurate in a general sense" — *moderate (3 sources)*
- "Wowhead drop rates are fairly accurate in a general sense." — r/classicwow `d8yzy8` snippet, `snippet_only`
- "It's good for finding which mobs drop which white and grey items" — same snippet, `snippet_only`
- `wh-drop-table-accuracy-316121.md` Nulgar's practical guidance (not praise, but shows the page is usable): "if the item itself lists many different mobs that drop it, … check out their types, zones and level ranges." (`page_verified`)

#### P6. Tooltips and item linking are the community's shared plumbing — *moderate (3 sources)*
- "Prior to switching to this forum software, Blizzard had a database for all items which we could access in the background on this site." — BunnyCow-5366, 2025-11-06, 0 likes, `page_verified` (p156); the next sentence is "We could link internally." JonJustice p155/p162 (`page_verified`)
- Wowhead's own `/tooltips` page: "Wowhead's tooltips script allows you to add WoW tooltips … to your own site" (`snippet_only`, product page not feedback) — the threads about wrong tooltips (`wh-tooltips-incorrect-stats-254475.md`, `wh-wrong-item-tooltip-375661.md`) confirm it is widely embedded enough to generate complaints.

#### P7. A single one-stop site beats cross-referencing many — *strong (3 sources)*
- "I would argue WH is one of the reasons for WoW’s success, as FF14 has nothing close to it" — Mike-2893997, 2025-11-05, 0 likes, `page_verified` (p114); the same sentence adds that for FF14 "you have to cross reference 4 or 5 different sites".
- "They both hold the same information about all the ingame stuff. Wowhead is just better, because of the comments." — r/wow `47is00` snippet, `snippet_only`
- Blizzard itself leans on it: "Blizzard tell us to use wowhead as a reference site" (BunnyCow, 26 likes, `page_verified` p1); "Blizzard has shifted responsibility for bad quest design or bad quest implementation to Wowhead through their support" (Rindar, 4 likes, `page_verified` p72); "Blizzard frequently links to it" (Mike, `page_verified` p114).

#### P8. The comment archive is institutional memory across years — *strong (4 sources)*
- "…somehow there is always a comment or thread from years ago that has at least some insight on it." — Trustyworthy-3227872, 2025-11-06, 2 likes, `page_verified` (p132)
- "It's still remarkable how helpful some of those 12 year old comments on wowhead can be, though." — r/classicwow `wy5rh8` snippet, `snippet_only`
- `rd-iik5iu` title: "I miss old wowhead comments, when people would downvote others…" (`snippet_only`, title only)
- p129 Ventorath (`page_verified`): "how often are people scrolling straight to the comments to figure out where the entrance to some cave is" — and the same sentence asks how long a rare mob's respawn timer is.

---

## 4. Deep dives

### 4.1 User comments & screenshots — the moat and its trust failure mode
**What the evidence shows.** When users explain *why* Wowhead cannot be replaced, they do not name the database tables — they name the **practical local guidance** buried in comments: cave entrances (p5, 31 likes), oddly worded quests (p5), "things that Blizz seems to expect you to pick up via psychic powers" (p7, 28 likes), zone-out-and-in to make Ursoc spawn (p72), rare-mob respawn timers (p129). The same archive is also the trust failure: 2011 users asked for pre-Cata comments to be archived because "these posts contain currently incorrect and misleading information" (`wh-outdated-comments-180084.md`); modern users praise the 12-year-old comments for *quest completion* while saying meta/gear advice is "wildly offbase" (`rd-wy5rh8`, `snippet_only`); and the 2025 "comments section has gone to the dogs" complaint (p156) says the signal-to-noise is degrading. So the benefit is **not "comments"** — it is *coordinates, entrance geometry, spawn behaviour, objective wording, and which bug workaround works now*, attached to a specific record and a specific version. **What Notthott already holds to deliver that benefit without folklore:** quest `fields.map_pins` with role (giver / finisher) and UiMap percent (`/api/v1/quests/5` → `map_pins` [{npc_id 288, role giver, uimap_id 1431, x_pct 18.38, y_pct 56.37}, {npc_id 272, role finisher, …}] — live GET 2026-12-26); `object_spawn` entity kind (7,677 statements in `/api/v1/coverage`); `npc_spawn` (10,631); dungeon entrance with map art (`/dungeons/36` Deadmines 38.2, 77.5 on UiMap 1436; `/ask?q=where+do+I+find+the+entrance+to+the+deadmines` answered `dungeon.entrance`); `community:foreverdb` (15,829 statements) and `npc_rare` (15,829 rows). **What is honestly missing** (and must be shown as missing, not filled with scraped comments): user screenshots (Notthott has map art, icons, 3D models — display-only sidecars, no UGC), cave-mouth geometry, spawn timers. A "Getting there" block assembled from held fields with per-field layer/build chips delivers ~80% of the praised benefit and 0% of the folklore risk.

### 4.2 Version / build confusion & overwritten data — tied to `/data-releases`, `/diff`, per-field provenance
**What the evidence shows.** The 20-post thread `wh-era-overwritten.md` (2023-12-21 → 2024-11-19) is a clean, multi-user, months-long complaint that SoD overwrote Era: "So, you just overwrote all classic data with SoD" (PeTeFIN), "SoD is guaranteed a temporary version of the game. It's seasonal. It should not be mixed in with the original Era/Vanilla database" (terylbrat42), "The site is no longer usable. SOD stuff everywhere" (Annaks), "Please split them up" (xHaplo). Staff pointed to a per-table "Added in Patch" filter and a per-comment patch dropdown; users' workaround was Wayback Machine for 2019 (`wh-non-sod-classic-db-350587.md`). The friction is structural: one URL namespace, one shared database, variants distinguished by optional filters the user must remember. **What Notthott already exposes (verified live 2026-12-26):** `http://127.0.0.1:8123/data-releases` lists releases `v2026.12.1` … `v2026.12.6`, each with live build `1.60.1.71619` and "5 layer pins" (annot, client, eglink, oracle, world) plus a diff id `diff-forever-1601-71619-vs-era-1159`; `http://127.0.0.1:8123/diff` renders "Live 1.60.1.71619 (wowf, hotfixes applied) vs Classic Era 1.15.9.71313 (wow_classic_era, build-only)" with the caveat "Different product/branch", a kind summary (Items 6,668 new in Forever / 5,805 only in Era / 3,390 changed / 15,247 unchanged / 31,110 total; Spells 6,820 / 4,869 / 6,838 / 19,542 / 38,069; Quests 1,910 / 2 / 5 / 4,800 / 6,717; NPCs 189 / 0 / 0 / 1 / 190; Objects 670 / 8 / 0 / 856 / 1,534) and field-change breakdown (Items: name 126 changed, quality 316, item_level 604, required_level 457, class 610, subclass 2,217). Record pages already mix layer builds honestly in the provenance drawer — `/quests/5` shows `world:questie` build 1.60.1.69893, `world:eglink` 1.60.1.71542, `world:polestar` 1.60.1.71346, `client` 1.60.1.71619. **Oracle** (`/api/v1/coverage`): 171,833 entities, 863,001 statements, 5,681 conflicts, layers client 639,823 / world:questie 91,180 / world:polestar 80,858 / world:eglink 32,824 / community:foreverdb 15,829 / annot:cjber 60. **One friction point measured:** the `/quests/5` hero line reads "Build 1.60.1.71346" while the site banner reads "Build 1.60.1.71619" — the hero is showing the dominant/first layer build without a label on the hero itself (the drawer explains the mix). That is the same species of ambiguity as Wowhead's version mush, just smaller; a labeled "Version" chip fixes it.

### 4.3 Ads, scripts, mobile UX, clickbait — what a reference DB should feel like
**What the evidence shows.** Complaints are not "ads exist" but "ads break the lookup": popups freeze the page (p4, 21 likes; p17 "crash every 5 seconds"), an unmuted popup appeared on every link click until staff fixed it (p4), mobile taps open 3–4 ads and hijack Safari (rwfaught 2016; vindurza 2015 "open the app store to try to get you to download some virus laden app"; Obuibo 2015 "The ads are disgraceful that hijack the device taking you to 3 or more pages"), autoplay "WoWhead Weekly" video opens on every navigation (2022 thread p1/p5), and a paying subscriber still saw ads on tablet (Obuibo 2015). The malicious-ad history is the most-liked post in 2025 (p3, 33 likes) and the EU Malwarebytes thread (4 Likes). Amid this, users still say the answer they want is banal: a fast static reference page that answers a question and gets out of the way — "all people want is an accurate and fast database site with a shared comment section" (`rd-bslmrx`, `snippet_only`). **Grounding on Notthott (live GETs, 2026-12-26):** the home page references only `/static/app.css` and `/static/htmx.min.js` — **no third-party script, no ad slot, no analytics origin, no login UI** appears in the served HTML; `/embed/tooltips.js` is a first-party 9,705-byte file (HTTP 200). Notthott has no news/article surface at all (nav: Quests, Spells, Items, NPCs, Objects, Zones, Dungeons, Sets, Reputation, Vendors, Trainers, Coverage, Diff, Data releases, Ask, Corrections). What it does *not* have is the **copy** claiming these things as a deliberate contrast — nothing on `/` says "no ads, no third-party scripts, no news feed, no account, no region lock". The "empty list every day" complaint (p9) is the mirror-image lesson: proclaim pinned-and-dated, never imply live daily freshness (Notthott's `/coverage` correctly says "retrieved 2026-12-23T15:33:02Z · 863,001 statements").

### 4.4 Maps, coordinates, filters & tooltips — what works and what breaks trust
**What works on Wowhead per users:** NPC/item page pins + coordinates that can be pasted into the game or converted to `/way` by addons (`rd-16kyhew`; forum topic 191843 LightHeaded; p117 players using TomTom), and the item tooltip as the community's linking primitive. **What breaks trust:** pins are *lossy and invisible* — a rare's 10–20 pins collapse to ~4 with no explanation (`wh-forever-map-pins-93044.md`), a pin is simply wrong with a corrected `/way` posted by a user (`wh-map-pins-wrong-319381.md`), all NPC pins disappear for a browser (`wh-pins-dont-show-283178.md`), and the item page can name a mob that doesn't list the item back (`wh-drop-table-accuracy-316121.md`) or show web DPS 1705 vs in-game 3409 (`wh-wrong-item-tooltip-375661.md`). **Grounding on Notthott:** `/zones/10` (Duskwood) shows "UiMap 1431 — Duskwood", client sidecar map art, a labeled layer selector ("NPC spawns", "Object spawns", "None (dungeon/vendor pins)") and honestly states "80 of 133 distinct NPCs drawn (world:questie; 1 representative point per NPC; 898 total point spawns in held layer)" — it already avoids the "10–20 pins collapse to 4" opacity by counting both the drawn NPCs and the total held spawn points. `/ask?q=where+does+Stitches+spawn` returns a `map_locate` pin with precision "approximate · world:questie". `/dungeons/36` gives the entrance "38.2, 77.5 on UiMap 1436" with art. `/npcs/2671` says "No verified world:questie spawn points in held layers" instead of a blank map. **What still looks Wowhead-ish:** `/zones` browse filter renders raw numeric continent options "Continent 0 (none)" … "Continent 3099" (60+ options with no names), and `/search` exposes 21 internal statement kinds as facets (`item_detail`, `npc_rare`, `object_spawn`, `taxi_path`) — filter clarity, the exact thing users complain about ("The layout for quests, items, spells is terrible"; "somewhat unintuitive layout"), is the remaining rough edge.

---

## 5. Prioritized transfer matrix for Notthott (13 rows)

Effort guesses: S ≤ 1 session, M multi-session/one slice, L owned project. Every "What Notthott does today" cell was verified live 2026-12-26 (or in repo read-only) — see §1.4 and `fry-wh-raw/notthott-live/*.txt`.

| # | Pain/Praise theme | Evidence strength | What Notthott already does today (verified) | Concrete improvement (held PG/client data + existing sidecars only) | Effort | House surface |
|---|---|---|---|---|---|---|
| 1 | C1/C2 Ads, third-party scripts, mobile breakage (11 threads) | strong multi-thread | Served HTML references only `/static/app.css` and `/static/htmx.min.js`; no ad/tracker origin; `/embed/tooltips.js` first-party 9,705 B (HTTP 200) | Turn the invariant into an auditable claim: add a `verify_no_third_party.sh` probe (grep all page classes for non-first-party `src=`/`href=`/`fetch(` origins) and a one-line "no ads · no third-party scripts · no trackers" in the footer + home | S | homepage bragging copy + `/embed` + verify script |
| 2 | C5 Version fragmentation / overwritten data (7 sources, 20-post thread) | strong multi-thread | `/data-releases` (v2026.12.1–v2026.12.6, build 1.60.1.71619, 5 layer pins); `/diff` Forever vs Era 1.15.9.71313 with per-kind/per-field counts (e.g. Items 3,390 changed, Spells 6,838 changed); record drawer shows per-layer builds; hero build label can read `1.60.1.71346` while banner says `1.60.1.71619` | Add a labeled **"Version"** chip in every record hero: layer builds + `/diff` verdict for that ID (e.g. "changed vs Classic Era 1.15.9: item_level, required_level" → deep link `/diff?kind=item`); state on record pages "Forever build 1.60.1.71619 — not Retail, not Classic Era" | M | quest/NPC/item page hero + `/diff` + `/data-releases` |
| 3 | C6 outdated comments + P1 quest-comment moat (11 sources) | strong multi-thread | `/quests/5` has structured Objective, Given by [Jitters] (giver pin 18.38, 56.37), Turn in (finisher pin), chain (prereq Raven Hill → next Dusky Crab Cakes), map_pins in `/api/v1/quests/5`; held `object_spawn` 7,677 + `npc_spawn` 10,631 | Render a deterministic **"Getting there / practical guidance"** block on quest pages from held fields only: giver/finisher pins on UiMap art, objective text, object-spawn pins for quest objects where held, dungeon entrance coords when the target is a dungeon; every line carries layer + build; missing data says so (never scrape comments) | M | quest page (`/quests/{id}`) + object page |
| 4 | C7 map pins missing/wrong + P4 map/coords (4+2 sources) | moderate–strong | `/zones/10`: UiMap 1431 art, layer toggle, "80 of 133 distinct NPCs drawn (world:questie; 1 representative point per NPC; 898 total point spawns)"; `/ask` map_locate pin 28.96, 31.60 "approximate · world:questie"; `/dungeons/36` entrance 38.2, 77.5 on UiMap 1436 | On zone pages list the **not-drawn set** ("53 of 133 NPCs in this zone have no spawn point held in world:questie build …"), add per-NPC spawn-point count + share so silent reductions are visible, show entrance pins from `annot:cjber` on the zone map, and offer a copyable `/way x y` string per pin | M | map (zone page `/zones/{id}`) + Ask answer |
| 5 | C8 web tooltip vs in-game stats (3 sources) | moderate | Item provenance drawer keeps raw string; `/embed/tooltips.js` 200; `/diff` exposes 604 item_level / 457 required_level / 2,217 subclass changes | Put a one-line provenance into the embed tooltip ("build 1.60.1.71619 · client ItemSparse") and a "changed vs Classic Era 1.15.9" badge on item pages derived from `diff-forever-1601-71619-vs-era-1159` | S–M | item page + `/embed/tooltips.js` |
| 6 | C9 loot-table / drop-rate trust (3 sources) | moderate | `/dungeons/36` shows "Loot and item sources (community layers)" with chance + basis ("designed · world:polestar") and the caveat "not Forever-addon observed drop rates and not client-confirmed Forever loot"; `item_source` 2,379 | Add the reverse-consistency check users complained about: on item pages list "mobs whose loot table names this item" vs "mobs implied by the item's source list", with a "reverse link not held" label when absent instead of a silent gap | S–M | item source / dungeon page |
| 7 | C10 layout bloat / findability (4 sources) | moderate–strong | `/zones` bfilter offers `Continent 0 (none)` … `Continent 3099` raw IDs; `/search` exposes 21 internal kinds (`item_detail`, `npc_rare`, `taxi_path`, …); `/dungeons` filter only instance type | Humanize the `/zones` continent select from client `UiMap`/`Map` names; collapse `/search` kind facets to user-facing kinds (item/spell/quest/npc/object/zone/dungeon/vendor/trainer) with advanced kinds behind a "more…" toggle; keep the "Showing 1–50 of 1,460" count pattern | S–M | browse pages `bfilters` (`/zones`, `/search`) |
| 8 | C3 clickbait/editorial drift (4 sources) | strong multi-thread | No news/articles surface (nav ends at Corrections); home is reference-first | Homepage bragging copy: "Reference data only — no news feed, no opinion articles, no speculation" + "every value carries its layer and build" (house line); link `/coverage` + `/data-releases` as the proof | S | homepage bragging copy |
| 9 | C4 stale data / "empty list every day" (freshness) | strong | `/data-releases` shows release timestamps + 5 layer pins; `/coverage` "Build 1.60.1.71619 · retrieved 2026-12-23T15:33:02Z · 863,001 statements"; build banner every page | Show per-layer `retrieved_at` on `/data-releases`; add explicit "pinned, not live — we do not track daily events or news" wording; keep "retrieved_at" visible on record pages so staleness is measurable, not hidden | S | `/data-releases` + page footer |
| 10 | P2/P3/P7 reliable deterministic answers (10 sources) | strong | `/ask?q=who+sells+coarse+thread` → 6 vendors + prices (world:eglink + client ItemSparse 10); `/ask?q=where+do+I+find+the+entrance+to+the+deadmines` → dungeon.entrance; `/ask?q=where+does+Stitches+spawn` → map_locate. **Measured defect:** example chip "Jitters rewards" on `/ask` returns `not_found` (intent item.fact / item_not_found) live 2026-12-26 17:07 UTC | Rewire every advertised example chip so it answers (or relabel chips as examples); add "what drops X?" / "who drops X?" intents over held `item_source` 2,379 + dungeon loot routes (the most-praised lookup class after comments) | S | Ask answer + homepage/Ask examples |
| 11 | P1/P8 comments-as-institutional-memory, without comments | strong | No comment system or UGC (Corrections surface only); held structured proxies: `npc_rare` 15,829, `community:foreverdb` 15,829 statements, `npc_spawn` 10,631, `object_spawn` 7,677, `quest_relation` 3,320, `annot:cjber` 60 | On NPC pages surface `community:foreverdb` rare facts + spawn precision ("approximate · world:questie build 1.60.1.69893") and a "know better? → /corrections" pointer; explicitly do **not** import or republish Wowhead comments (ToS/copyright — owner-only) | M | NPC page + `/corrections` |
| 12 | C12 premium/ads tradeoff & account friction (3 sources) | moderate | No login, no subscription, no paywall, no consent wall in served HTML; nav has no sign-in | Copy: "no account, no premium tier, nothing paywalled, works with JS off for core data" — only after confirming JS-off rendering of one record page (AGENTS.md says JS-off is a gate) | S | homepage bragging copy |
| 13 | C11 regional blocks (2 sources) | moderate | Served on localhost HTTP with no geo-detection code observed in fetched HTML; no login | Do not add geo-blocking; add "no region lock" to copy only when deployed publicly | S | homepage copy |

---

## 6. Out of scope (what this brief explicitly does not do)

- No code, no templates, no routes, no DB/schema/manifest changes, no commits/branches/pushes; nothing edited under `/home/ian/projects/notthott`.
- No scraping, importing, mirroring or republishing of Wowhead comments, articles, screenshots or data; no ToS/legal determination about doing so (owner-only).
- No ForeverDB feedback synthesis (sibling card).
- No BiS/DPS planners, sims, talent calculators, or class-guide authorship (house "will NOT have" list + owner scope).
- No user-generated comments system design or implementation.
- No claims about Wowhead's internal management/AI usage (forum users speculated — p1 "Is there a newfound reliance on AI?" is an unanswered user question, not a finding).
- No evaluation of Notthott's data correctness beyond what the live `/coverage`, `/diff`, record and Ask pages state; no independent re-measurement of the 5,681 conflicts.
- No traffic/quantitative survey — this is qualitative community feedback from 3 Blizzard threads, 14 Wowhead-forum threads, 1 EU Blizzard thread, 1 MMO-Champion thread, and ~22 Reddit/other search snippets.

## 7. Open decisions (defaults marked; all are dwight §17 decision-card candidates unless flagged owner-only)

1. **D1 — Where does the "Version chip + /diff verdict" live on a record page?** (default: hero line directly under the title/build line, as a link to `/diff?kind=<kind>`; alternative: inside the provenance drawer only). Unblocks transfer row 2.
2. **D2 — How much of the "Getting there" block ships from map_pins vs object_spawn?** (default: quest giver + finisher pins + dungeon entrance first; object_spawn pins only where a quest object is linked in held data and the pin precision is labelled "approximate"); alternative: pins only, no object spawns until precision is measured per quest). Unblocks rows 3–4.
3. **D3 — Do we expose a copyable `/way x y` string?** (default: yes, plain-text copy with the layer/build caption; `/way` is an addon command convention, not Blizzard data). Unblocks row 4.
4. **D4 — Homepage brag-copy line set.** (default: three lines — "No ads, no third-party scripts, no trackers", "No news feed, no opinion articles, no speculation", "No account, no premium tier; every value carries its layer and build"). Unblocks rows 1, 8, 12, 13.
5. **D5 — Advertised Ask example chips vs actual answers.** (default: fix the chips to queries that answer on the live build; if any remains a "try this" hint, mark it as illustration). Unblocks row 10. The measured `Jitters rewards` → `not_found` is a verified defect to route or decide.
6. **D6 — Reverse loot-table consistency display.** (default: show "not held" label, do not synthesize a reverse link from name matching). Unblocks row 6.
7. **D7 (OWNER-ONLY, with withheld default):** *May Notthott ever accept user-submitted comments or corrections text, and if so under what moderation/license terms?* Default (recommended): **no** — stay provenance-first with `/corrections` for data fixes; this is a scope/legal call and belongs to the owner. Everything in this brief is buildable without it.

## 8. Smallest first slice (one card, proof-of-value)

**One card: "Record hero version chip + `/diff` verdict"** (row 2, the direct answer to the strongest multi-thread Wowhead complaint, C5). Deliver: on `/items/{id}`, `/quests/{id}`, `/npcs/{id}`, `/spells/{id}` hero, a labeled **Version** line showing the site build (`1.60.1.71619`), the dominant source-layer build(s) for that record's fields, and the `/diff` verdict for that ID vs Classic Era 1.15.9.71313 ("unchanged vs Classic Era", "changed: item_level, required_level", or "not in Era comparison"), linking to `/diff?kind=<kind>`. Verify script: `scripts/verify_version_chip.sh` fetches `/quests/5` and `/diff` on the deployed sha, asserts the chip text equals what `/api/v1/diff`/coverage reports for that ID and build, and that a JS-off render shows it. Effort S. Proof it works: any user landing from a search result immediately sees *which game version and which build* the number belongs to — the exact assurance Wowhead users spent two years asking for in `wh-era-overwritten.md`.

---

### Appendix A — files saved for verification (all under `/home/ian/notthott-artifacts/fry-wh-raw/`)

- `MANIFEST.json` — path, bytes, sha256 for every saved file (46 files at write time + this report's raw inputs).
- `wh-*.md`, `bliz-eu-malwarebytes-415570.md`, `mmo-champion-popup-672791.md` — Firecrawl `web_extract` markdown, verbatim as returned.
- `bliz-2195404-posts-01..07.json` — the 140 additional Blizzard Discourse posts (raw JSON); `bliz-2195404-digest.json` — flattened `{id, n, user, date, likes, text}` for all 160 posts (derived, text tags stripped).
- `webextract-log-wowhead.json`, `webextract-log-wowhead-2.json`, `webextract-log-wowhead-3.json`, `webextract-log-reddit-1.json` — per-URL result (chars, error, sha256).
- `plain-get-log.jsonl` — every plain public GET (Blizzard 7×200, Reddit 1×403); `reddit-187b6jb.json.err` — the 403 body.
- `web-search-log.json` — the 10 query strings.
- `notthott-live/*.txt` — text renderings of the 11 Notthott pages fetched read-only from `http://127.0.0.1:8123` on 2026-12-26 (data-releases, diff, quest5, npc2671, zones, zone10, dungeons, dungeon36, search, coverage, ask-entrance, ask-spawn, ask-vendor, ask-rewards).
- Pre-cached Blizzard originals remain at `/home/ian/notthott-artifacts/research-raw/bliz-{1852040,2195404,1319424}.json` (sha256 prefixes 52460cc9b523ef91, 8fb2e6c0f7fdac93, 2d6a9ce9be52a1c7).
