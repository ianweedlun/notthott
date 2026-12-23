# @daveondev (Dave on Dev) — WoW: Forever forensics: Verified Findings Log

Audit date: 2026-12-22 · Channel: `@daveondev` · Scope: his *World of Warcraft: Forever* data-mining body of work.
Method: `video-claim-audit` (transcript ingest → claim table → independent reproduction → adversarial verification).
Raw artifacts: `/home/ian/notthott-data/daveondev/` (catalog, 39 transcripts + metadata, comments, frames, reproduction raw outputs).

**Status tags.** `confirmed` = stated explicitly and the transcript/frame supports it · `inferred` = strongly implied, never stated · `unconfirmed` = no evidence found. Evidence medium is given per row: **[T]** transcript, **[F]** on-screen frame, **[DB]** local client database reproduction, **[C]** community/comment, **[R]** independent reproduction.

**Channel inventory.** 41 uploads: 24 on `/videos`, 17 on `/streams`, no Shorts tab. 39 have transcripts. Two `/videos` uploads are members-only (titles/dates/short descriptions recovered from public page JSON; no captions):
- `xPt_yJrQuY8` "I hate how Blizzard balances stuff - WoW Forever" — 2026-12-18, 22:21
- `_NBBjOmTAZA` "Launch Plans + Item Stat Stuff - WoW Forever" — 2026-11-03, 23:19

---

## 1. Headline answers

**Q1 — Does he use AI/LLM tooling?** **Strong circumstantial evidence that he Vibe-codes with Claude Code; no on-screen proof inside the method videos; authorship of the toolchain unverified.**
- On screen **[F]**: a real custom toolchain — three wago.tools SQLite snapshots (`store.db`), a Python tooltip renderer titled **`render.py`**, an in-game add-on **`Witness 0.7.0`**, and a bespoke **"Items graph"** web app with joins, filters, graph canvas and sealed-guess dashboards.
- In his own words, on a 2026-12-06 stream `n0eD1hg2ys4` **[T]**: "I will fully admit that… I do a bunch of game dev… a lot of the times I'm just vibe coding" [15:29–15:43]; "I personally use Claude code like for a lot of different things" [17:01]. Speaker attribution is from transcript structure (the VTT carries no speaker labels; the adjacent [16:30] ">> … Claude is great" line is the guest, Colin). → **inferred** attribution, high confidence.
- Community **[C]**, comments on the method video `MLmo2iVyJ1M` (2026-11-23): "seems like claude- or copilot-built .html/custom js?" (@indigorune), "Thank you Claude, very cool" (@Rek_321), "he was keeping the AI on the d-low. Cool to see Claude being used" (@Anolaana), "It shouldn't matter that he used Claude to do it" (@devon9075), "bit torn that you vibe coded all the gui/analysis for this" (@TeHzoAr), "amazing how ai helps to build beautiful and complex interfaces" (@alexedev). → **unconfirmed as fact**, but a consistent viewer consensus about the 2026-10-30 timeline visualizations.
- Negative evidence **[T]**: word-boundary sweep over the 7 core method videos → **0** hits for AI, LLM, GPT, ChatGPT, Claude, Gemini, Copilot, Cursor; 76 hits across 18 videos total, mostly banter. No third-party coverage (Wowhead, PC Gamer, Destructoid) mentions AI coding, Python, GitHub or a database.
- **What would settle it:** a frame with an editor/terminal/chat (none in 25:13 of the priority video), published code, or his own statement in a method video. Until then the card reads: *custom toolchain confirmed; authorship unverified; Claude Code use self-described on stream.*

**Q2 — Does the sequential-ID cutoff method hold?** **Yes for structure, with a hard ceiling.** **[DB][R]**
- Sequential allocation and block structure reproduce: Forever 1.60.1 has 32,080 `Item` rows (he says "32,000 roughly" [11:34]; on-screen 32,011 [F]).
- The hidden-item mechanism reproduces exactly: same-build 1.60.1 with-vs-without DBCache → `ItemSparse` **+5,893 rows, −0**, arriving in consecutive-ID runs (raid block 273,884–273,951); `SpellName` +622 / −0. Withheld items are **absent rows**, revealed when the server serves them — not obfuscated-name rows.
- ID-jump obfuscation reproduces structurally: huge empty `ItemSparse` gaps (74,610 / 98,550 / 122,270 / 158,329 / 134,110 wide) with shared endpoints across `Item` and `ItemSparse`. His "obfuscation started November 2024" starts from a `Camelot` binding string, and — his own caveat — "this cutoff, right? It's not perfect" [16:03].
- **Not testable locally:** dating the cutoffs (needs the Retail builds and the Era 1.14.4.51001 / SoD 1.15.9.68808 snapshots he used — a Classic Era 1.15.9.71313 export is now held in `/home/ian/notthott-data`, a different Era build), his 770→200→189 funnel (needs his unpublished item–spell link map), and replaying his 384 sealed guesses (the pre-raid snapshot is unpublished, though his docked dashboard prints the seal time 2026-12-10 06:40).
- Independent cross-check **[C]**: Marlamin (Wago Tools) comments on the video that his own FileDataID analysis of the beta client puts the Retail branch-off "around January 2025", consistent in order of magnitude.

**Q3 — Did his pre-launch guesses hold up?** **Largely yes on the fields he graded, overstated in the headline.** **[F]**
- His own settled dashboard (19:30): body slot 380/380 the same; weapon/armor type 335/335; spell effect 65 of 265 (200 not guessed); spell-watch slot 171/171, set 114/114, set effect 430 of 514 with **18 differing** and 66 not guessed; summary "75 graded lines the same · 18 differ · 0 guessed but not in the build".
- The differences are named on screen: e.g. Wildstalker Armor – Raiments of Conviction – Grovekeeper Eclipse, sealed guess "(3) Set: Reduces the cooldown of your Aimed Shot and Multi-Shot abilities by 1 sec." vs raid build "(3) Set: +14 Attack Power."
- Spoken claim at [19:12–19:28] is scoped to fields he guessed and concedes "a couple exceptions" — but 18 set-effect lines is more than a couple. Print the caveat next to the claim.

---

## 2. Claim log — hidden items & the pipeline (`9WsGp_T9rKQ`, 2026-12-15, 25:13; title "discovering hidden items in WoW Forever")

| # | Claim | Timestamp | Verbatim quote | Medium | Status | Notes |
|---|---|---|---|---|---|---|
| A1 | Data is pulled from wago.tools; he used no community tools | [03:27], [04:17], [04:19], [04:50] | [03:27] "wago.tools, which is a website that you" · [04:17] "I didn't use any of the community tools. I really just tried to stick with just Wago.tools and work from there." | T | confirmed | Community tool named and rejected: "some community projects like WowDBDefs" [03:57] |
| A2 | He took a live client snapshot, plus SoD and Era builds | [04:36]–[04:38] | [04:36] "clean snapshot of the game. I decided to" / [04:37] "take a live client snapshot. I was doing" | T | confirmed | Three `store.db` snapshots shown on screen [F, 05:30]: Forever 1.60.1.71309 (+hotfix 2026-12-05, 1,800,929 live rows), SoD 1.15.9.68808 (855,306), Era 1.14.4.51001 (725,948) |
| A3 | Data is modelled as a relational database on top of wago.tools | [04:33], [05:28] | [04:33] "modeling of the database." / [05:28] "into this database model on top." | T+F | confirmed | Chapter title "database model and data stack" [04:33] |
| A4 | He built his own tooltip renderer | [05:49]–[06:04] | [05:49] "build my own tooltip renderer. So I can" / [05:52] "build a tooltip and decode all the" / [06:03] "I think it's really close, almost one to" | T+F | confirmed | On screen [F, 05:52]: "Tooltip renderer  **render.py** · Krol'dok Warplate Chest (275005)" — a Python script title bar |
| A5 | He built an add-on to scrape data out of the game as a cross-check | [06:07]–[06:18] | [06:07] "an add-on to be able to scrape certain" / [06:13] "making one that could pull the server to" / [06:18] "the tooltip from the raw data." | T+F | confirmed | On screen [F, 06:08]: **Witness 0.7.0**, "run 20261205_162547, build 1.60.1.71309, items read 1,992 / from server 1,622 / from cache 370" |
| A6 | A graph view shows relationships between tables; the link map was the slow step | [06:30]–[06:53], [07:36]–[07:44] | [06:32] "now, this is like a graph editor view." / [07:36] "The the link map step took a long time" / [15:17] "manually refining the link maps" | T+F | confirmed | On screen [F, 06:32/06:50/16:55]: "Items graph" web app, tabs overview / context tables / all columns / tooltip / readings / fit / full map; table nodes ItemSparse, SkillLine, Lock, ItemXItemEffect, ItemEffect |
| A7 | Items are only partially present — a "body" spread across tables; the "head" is withheld | [07:15]–[07:34], [12:18]–[12:22] | [07:15] "they have this kind of like body that's" / [07:17] "spread out across all these tables," / [07:28] "maybe the rest of the body is there and" | T | confirmed | See A8 for the table name; **[R]** shows the withheld head is an absent `ItemSparse` row, not an obfuscated one |
| A8 | The withheld table is **ItemSparse** — spoken as "item sparse", printed on screen | [08:35]–[08:44], [10:24] | [08:35] "the name and something called the item sparse" / [08:44] "back. So the item sparse table we don't" / [10:24] "are actually on the item sparse table," | T+F | confirmed | On screen [F, 12:03]: "25,637 with a head — has an ItemSparse row" / "6,374 withheld — item row, no ItemSparse row". **Correction:** an earlier draft claimed the name was never spoken — wrong; the two-word form is spoken twice. |
| A9 | Sets, set membership and set effects are not obfuscated | [14:16]–[14:19] | [14:16] "That's something that is also not" / [14:17] "obfuscated for some reason. That is very" / [14:19] "clearly in the body." | T | confirmed | |
| A10 | Sequential IDs isolate brand-new spells above the last SoD-shipped ID range | [13:10]–[13:37] | [13:10] "because of the sequential IDs, I can" / [13:32] "Forever. It's above the ID range that" / [13:37] "So it's totally brand new. This has to" | T | confirmed | Mechanism **[DB]** reproduces (see §5) |
| A11 | Counts: ~32,000 items ≈ 18,000 Era + ~7,000 SoD + just over 7,000 Forever | [11:34], [11:43]–[11:53] | [11:34] "there's 32,000 items in WoW Forever roughly" / [11:43] "like 18,000 roughly from, you know, the" / [11:49] "added roughly about 7,000 items and then" | T+F | confirmed | On screen [F, 11:36, 12:03]: 32,011 total; 17,904 / 7,056 / 7,051 (55.9% / 22.0% / 22.0%); 25,637 with head / 6,374 withheld. Local `Item` table: 32,080 **[DB]** |
| A12 | Funnel: 5,000 → ~3,000 equippable → ~770 withheld with a unique spell → ~200 new spells → ~189 spell-equippable | [11:57]–[14:03] | [11:57] "If you reduce down the 5,000" / [12:04] "3,000." / [12:15] "we're down to like about 770 items that" / [13:19] "And there's about 200 of those." / [13:58] "There's about 189" | T | confirmed **spoken, not frame-verifiable** | The 12:03 frame shows the 6,374 pool the 770 is filtered from, not the 770 itself. Depends on his unpublished link map → untestable locally |
| A13 | 171 new spells revealed; 29 more "either coming, haven't been found yet, or still need to be revealed" | [19:53]–[19:58] | [19:53] "watching those new spells, 171 were" / [19:58] "there's 29 more that are either coming," | T+F | confirmed | On screen [F, 19:05+]: "The spell watch list — 200 sealed · 171 revealed" |
| A14 | 384 revealed items scored against sealed pre-raid guesses; "every single one … all true and accurate" | [19:06]–[19:28] | [19:12] "Every single one where I guessed an" / [19:23] "that we looked over in the body, all of" / [19:24] "those were true and accurate." / [19:26] "There were a couple exceptions, but" | T+F | **confirmed as spoken / overstated vs his own dashboard** | Settled dashboard [F, 19:30]: 75 graded lines the same · **18 differ** · 0 guessed-not-in-build; 380 slot / 335 weapon-armor-type / 430 of 514 set effect; large "not guessed" buckets (spell effect 200 of 265 not guessed). Do not print "every guess was accurate" without the 18-differ caveat |
| A15 | Seal timestamp: guesses sealed 2026-12-10 06:40 from snapshot 1.60.1.71309 + hotfix 2026-12-05; truth 1.60.1.71346 + hotfix 2026-12-10 | on screen only | [F, 19:05] "guesses sealed 2026-12-10 06:40 … truth 1.60.1.71346 + hotfix 2026-12-10" | F | confirmed | This is what makes his accuracy claim auditable — a dated seal |
| A16 | Chapter "Wrapping up, final thoughts, and no more datamining please" | [20:10] chapter label | "Wrapping up, final thoughts, and no more datamining please" | metadata | inferred (chapter text, not speech) | Do not cite as him saying he quit |

## 3. Claim log — timeline & ID-cutoff method (`MLmo2iVyJ1M`, 2026-10-30, 26:45; "how they made WoW Forever")

| # | Claim | Timestamp | Verbatim quote | Medium | Status | Notes |
|---|---|---|---|---|---|---|
| B1 | "I grabbed all of it from wago.tools" | [00:21] | "grabbed all of it from wago.tools." | T | confirmed | Description says the same |
| B2 | IDs are allocated sequentially; a build's ship date "locks" an ID range to that date | [01:53]–[02:27], [03:24]–[03:33] | [01:53] "actually sequential. Like there's IDs" / [03:28] "We can use that as like a cutoff point" / [03:31] "where anything below that number had to" / [03:33] "have existed before that date of" | T | confirmed | Uses Retail, Classic Era and SoD builds for known ship dates; on-screen builds table [F, 03:30] includes `wowf … 1.60.1.71427 2026-12-11`, `wow_classic_era 1.15.9.71313 2026-12-05`, `wowdev2 1.60.1.70888 2026-11-12` |
| B3 | A bindings file with the code word "Camelot" dates the project to November 2024 | [12:03]–[12:08] | [12:03] "interesting cuz it has bindings Camelot" / [12:08] "in November 2024, which is pretty early." | T | confirmed | Distinct from the "Camelot" leak mention in Ep.1 `bkc6irWuAiA` [11:38] — do not merge |
| B4 | Blizzard started an "ID jump" that leaves huge empty blocks | [13:29]–[14:07] | [13:29] "introduce this like ID jump. So while up" / [13:40] "artificially jump the numbers up from" / [14:07] "has started November 2024." | T | confirmed structurally **[DB]**; start date untestable-local | Gaps up to 122,270 wide reproduced in local 1.60.x data |
| B5 | "This cutoff … is not perfect" | [16:03] | "this cutoff, right? It's not perfect." | T | confirmed | His own caveat; immediately preceded by [16:01] "Which is crazy. But still, it's kind of" |
| B6 | He proposes working backwards from cutoffs using zone/music production lead times | [16:09]–[18:10] | [16:11] "build backwards from the cutoff date if" / [16:42] "phases of making a zone and put like a" / [16:47] "maybe weeks or sprints." / [17:32] "music takes a long time to make" | T | confirmed, speculative | Grounded in "talks about how they make zones" [16:54–16:59]; an idea, not a finished result |
| B7 | Some maps are orphaned — e.g. map 3104 "nothing to see here" | local DB check | — | DB | confirmed **[R]** | Map 3104 exists in 1.60.1 (both variants) and 1.60.2; MapType 1, InstanceType 0, zero AreaTable children. His "ocean like only EK and Kalimdor" claim is PARTIAL: OceanLiquidTypeID 1250 is shared with six maps, not two |
| B8 | Same-shape successor items: "Key to the City" (withheld) → "Key to the Kingdom"; "Shard of the Scale" → "Bark of the Scale" | local DB check | — | DB | confirmed **[R]** | ItemSparse: 12382 "Key to the City" (ilvl 1) vs 228166 "Key to the Kingdom" (ilvl 70 epic); 17064 "Shard of the Scale" (ilvl 68) vs 278476 "Bark of the Scale" (ilvl 72) |

## 4. Claim log — seed brief claims checked against transcripts

| Seed claim | Video | Timestamp | Quote | Status |
|---|---|---|---|---|
| Capstone talents moved to rows 16 / 21 | `sJTG8QIpMNE` (2026-10-22) | [02:11]–[02:40] | [02:11] "the 21-point rows. On row 16, you can" / [02:14] "see that six of the old capstones have" / [02:31] "Five more capstones have moved also down" | confirmed (6 old + 5 more; "13 capstones have stayed" [02:40]) |
| Scaling compression | `sJTG8QIpMNE` | [09:35]–[09:49] | [09:35] "vertical compression" / [09:40] "compression of spells and talents." | confirmed |
| Hidden gear layer; "earned power" vs borrowed power | `sJTG8QIpMNE` | [11:27]–[12:00], [12:21]–[16:22] | [11:54] "represents earned progress. Maybe it's" / [11:57] "earned power." / [16:19] "that whole gear layer is currently" / [16:22] "hidden." | confirmed |
| Post-launch legacy points | `d1iPwc65eDk` (2026-12-05) | [03:30]–[03:45], [05:41] | [03:30] "in WoW Forever is like the legacy" / [03:45] "10 or 11 legacy points really quickly." | confirmed |
| Stamina / damage tuning (~20% damage amp) | `d1iPwc65eDk` | [08:32]–[10:19] | [08:32] "recent change with the stamina and the" / [08:48] "I think it's like 20%" / [10:11] "a little bit of an overreaction for" | confirmed |
| Blizzard leadership shift (Holly / "Ion") | `d1iPwc65eDk` | [14:40]–[20:25] | [14:40] "also the Ian stuff, the stuff with Ian" / [14:42] "and Holly. Um" / [16:30] "to where we are today. Holly won." | confirmed as spoken: **transcript says "Ian" 8+ times, never "Ion"**; referent **inferred** Ion Hazzikostas (caption homophone; role context: retail director moved into the Classic/Forever sphere — [17:10] "Ian on the other hand has been on retail", [19:52] "Ian's been on the other side" — while Holly moves out [16:57] "she's swapping out to a different"). Print "Ian" as verbatim + "Ion" as inferred referent |
| Tease of an item-obfuscation deep dive post-Dec 9 | `d1iPwc65eDk` | [21:38]–[22:08] | [21:45] "obfuscation right now of the items. And" / [22:07] "this is going to be another video I want" | confirmed (published 2026-12-15 as `9WsGp_T9rKQ`) |
| Ep.9 Horizontal Progression | `OrgKdWQhAKU` (2026-08-25) | [00:15]–[02:27] | [00:15] "especially in terms of like horizontal" / [00:17] "progression." | confirmed — commentary episode, not a method episode |
| Ep.1 Follow The Money | `bkc6irWuAiA` (2026-07-19) | [02:30], [11:38], [34:20] | [02:30] "an approved budget and a timeline and a" / [34:20] "um and sequential." | partial — "sequential" is about a content pipeline model, not IDs; no wago.tools, no ID dating in this episode |
| Ep.2 Who's on the Bus? | `lQw6z4RWfGc` (2026-07-28) | [00:58], [07:04] | [00:58] "we have this billing code. We have a" | unconfirmed as method content — "billing code"/"coding" only, no tooling or method claim |

## 5. Independent reproduction (`dwight/reproduction.md`, local DBs, read-only)

DBs: `A` = Forever 1.60.1.71542 (`dbcache_status=applied`), `B` = same build without DBCache (baseline), `C` = 1.60.2.71567 PTR.

| Claim | Test run | Verdict |
|---|---|---|
| ~32,000 items | `Item` count = 32,080, max ID 294,110 | HOLD (matches on-screen 32,011 / spoken 32,000) |
| Withheld "head" is the ItemSparse row, returned when the server reveals it | A vs B, same build: `ItemSparse` 19,407 → 25,300 (+5,893, −0); `SpellName` +622/−0; new IDs in consecutive runs incl. raid block 273,884–273,951 | HOLD — mechanism directly observed |
| Sequential-ID cutoff dating | Block structure reproduced; Retail, Era 1.14.4.51001 and SoD 1.15.9.68808 snapshots not held locally (a Classic Era 1.15.9.71313 export is held in `/home/ian/notthott-data`, not the 1.14.4.51001 build he used) | PARTIAL / untestable-local |
| ID-jump obfuscation | Top `ItemSparse` gaps 74,610 / 98,550 / 122,270 / 158,329 / 134,110, shared endpoints across `Item` and `ItemSparse` | HOLD (structure); "Nov 2024" untestable-local |
| Orphaned map 3104 | MapType 1, InstanceType 0, 0 AreaTable children in all three builds | HOLD; ocean-map-sharing count wrong (6 others, not 2) |
| Key to the City / Key to the Kingdom; Shard/Bark of the Scale | ItemSparse 12382 vs 228166 (ilvl 70 epic); 17064 vs 278476 (ilvl 72) | HOLD |
| Placeholder / "hidden" items as mechanism | "NOT USED" 1 (269,326), "UNUSED" 1 (215,434), "deprecated" 424, [DNT] items 8, [DNT] spells 708 | Placeholders are legacy junk; the real withholding is row absence |
| 770 / 200 / 189 funnel; 384-item accuracy replay | Needs his item–spell link map and pre-raid sealed snapshot | untestable-local |

## 6. AI/LLM evidence ledger

**Transcript sweep** (word-boundary regex, `fry/ai_sweep.py` → `ai_sweep.json`, counts re-checked): 76 hits / 18 videos total, of which **0** AI-term hits in the 7 core videos (`9WsGp_T9rKQ`, `MLmo2iVyJ1M`, `sJTG8QIpMNE`, `d1iPwc65eDk`, `bkc6irWuAiA`, `lQw6z4RWfGc`, `OrgKdWQhAKU`). "code" hits are "billing code"; "sheets" hit is "character sheet".

| Evidence | Source | Date | What it says | Weight |
|---|---|---|---|---|
| Custom toolchain on screen | `9WsGp_T9rKQ` frames 05:30, 05:52, 06:08, 06:32, 06:50 | 2026-12-15 | store.db snapshots, `render.py`, Witness 0.7.0, Items graph app | confirmed — real code exists; authorship not visible |
| "I'm just vibe coding" | `n0eD1hg2ys4` [15:29]–[15:43] | 2026-12-06 (stream) | Dave admits vibe coding in game dev, then asks the guest | confirmed Dave speaking; does not name a model |
| "I personally use Claude code like for a lot of different things" | `n0eD1hg2ys4` [17:01]–[17:03] | 2026-12-06 (stream) | Unmarked turn, immediately after Dave's own admission and before his question to Colin | **inferred** Dave (transcript has no speaker labels) |
| ">> Yeah, Claude is Claude's great" | `n0eD1hg2ys4` [16:30] | 2026-12-06 | `>>` marks the guest (Colin) | not Dave |
| Claude/GPT as a joke about AI-named characters reaching 60 | `zB92cp6Xaus` [03:18]–[03:20] | 2026-09-28 | `>>` speaker, not Dave | none |
| "anyone's stance is on AI coding or AI supported like code gen" | `bWX3508G5kE` [52:32] | 2026-12-07 | Dave, generic industry commentary | low / not a disclosure |
| Viewer consensus that the 10/30 visualizers were Claude-assisted | `MLmo2iVyJ1M` comments, 2026-11-23 | C | "claude- or copilot-built .html/custom js?", "Thank you Claude, very cool", "keeping the AI on the d-low", "vibe coded all the gui/analysis", "It shouldn't matter that he used Claude to do it" | unconfirmed community attribution |
| No editor, terminal, or chat window in 17+6 sampled frames of the priority video | frames | 2026-12-22 | — | negative evidence only |

**Verdict.** The honest sentence: *Dave runs a custom toolchain (wago.tools snapshots → SQLite → Python renderer → in-game add-on → web graph app) that he says he built himself, on camera he never discusses AI assistance in a method video, but on a Dec 6 stream he calls himself a vibe coder and says he uses Claude Code, and his comment section took the 10/30 timeline tool for Claude work without correction. Authorship: unverified.*

## 7. Community cross-check

- **r/classicwow thread "Class Changes During the WoW Forever Beta, and When (via Dave on Dev)" — NOT LOCATED.** `reddit.py doctor` → `oauth_credentials: False`, anonymous feed 404; search endpoints 429→404; direct www/old/api.reddit 403 Cloudflare; r.jina.ai 403; Pullpush Cloudflare challenge; exact-title web searches returned nothing. Attempt log: `fry/reddit.md` / `fry/reddit.json`. Needs Reddit OAuth app credentials or a human permalink. Not used as evidence anywhere in this file.
- **Comment pulls complete** for all 7 seed videos (60 / 446 / 99 / 932 / 199 / 143 / 105) plus `n0eD1hg2ys4` (2). Pinned comments: only uploader Discord links and long opinion comments — **nothing pinned discloses his method or tools**.
- **Tool thread** is in `MLmo2iVyJ1M` comments (21 hits): viewers ask what built the visualizers; several assert Claude/copilot; @DaBomb970 and @TickerSymbolYOU ask for the tool to be released; @Marlamin (Wago Tools) describes his own FileDataID analysis and puts the Retail branch-off "around January 2025".
- **Public artifacts confirming his workflow:** `MLmo2iVyJ1M` description ("I grabbed all of it from waggo.tools"); `AnMjXINqzNc` "please fix! (BUG) old talents purchasable on live" (2026-12-06) — hidden talent nodes purchasable via `C_Traits.PurchaseRank`, covered by Wowhead news 384119, PC Gamer, Destructoid, and a Blizzard 2026-12-15 hotfix refunding points. None mentions AI coding, Python, GitHub or a database.
- **r/wowforever** thread 1yf0zl9 "Hidden Talents. shoutout @DaveOnDev": an add-on author says they had been suppressing the same hidden talents in their planner and re-enabled them after Dave's video. Community self-report; unconfirmed as insider status.
- **Members-only uploads** (`xPt_yJrQuY8`, `_NBBjOmTAZA`): title, publish date and short description recovered from the public watch-page JSON; no chapters or captions exposed.

## 8. Corrections made during verification

1. "ItemSparse is never spoken" → **wrong**; spoken as "item sparse" at [08:44] and [10:24], printed on screen at 12:03.
2. "Every guessed field was accurate" → **downgraded**; settled dashboard shows 18 set-effect lines differ, and many rows were "not guessed".
3. "305 of 380 the same" at 19:05 → an **animation transient**; settled state is 380/380 slot, 335/335 type, 430/514 set effect with 18 differ.
4. "Ian" → transcript-verbatim; **referent inferred** Ion Hazzikostas (auto-caption homophone).
5. "76 hits across 18 other videos" → 76 hits across 18 videos, 0 in the core seven.
6. Quote audit: 204 quote fragments script-checked → 196 exact, 8 fails all benign splices/metadata labels; **zero fabricated quotes**.

## 9. Open questions

1. r/classicwow thread — needs Reddit API credentials or a permalink.
2. Speaker labels for `n0eD1hg2ys4` [15:29]–[17:06] — settle with audio/diarization or a human listen; currently structural inference.
3. Whether the visualizer/timeline tool was Claude Code, a chat model, or hand-written — published code or an editor frame would settle it.
4. Local reproduction needs the Retail builds and the Era 1.14.4.51001 / SoD 1.15.9.68808 snapshots he used to date the ID-cutoff blocks (the held Classic Era export is 1.15.9.71313, `CLASSIC-ERA-EXPORT.md`); the 770/200/189 funnel needs his unpublished item–spell link map.
5. Chapters/captions for the two members-only uploads.
6. Whether the 1.60.2 PTR ItemSparse window (raid block 273,884–273,951) matches what the "truth" build 1.60.1.71346 showed on his dashboard — build ID mismatch: his truth snapshot is 1.60.1.71346, our local PTR is 1.60.2.71567.

## 10. Reproduce this

- Transcripts + cleaned text + metadata: `/home/ian/notthott-data/daveondev/{raw,clean,metadata,metadata.json,catalog.json,links.json}`
- Sweep: `fry/ai_sweep.py` → `fry/ai_sweep.json`
- Drafts: `fry/method-draft.md`, `fry/findings-draft.md`, `fry/community-draft.md`
- Reproduction + verification: `dwight/reproduction.md`, `dwight/verification.md`, `dwight/raw/`
- Frames: `/home/ian/notthott-data/daveondev/video/frames/` (17) and `dwight/raw/frame_*.png` (settled dashboard 19:30)
