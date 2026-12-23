# Methodology Breakdown — Dave on Dev's WoW: Forever data-mining pipeline

Reconstructed from his own words (transcripts) + what is visible on screen (frames) + our independent reproduction on local client databases. Sources: `9WsGp_T9rKQ` (2026-12-15, "discovering hidden items in WoW Forever"), `MLmo2iVyJ1M` (2026-10-30, "how they made WoW Forever"), `AnMjXINqzNc` (2026-12-06, hidden talent bug). Full claim citations in `FINDINGS.md`.

## 1. The pipeline at a glance

```
wago.tools builds list  ──►  pick build (e.g. wowf 1.60.1.71309)  ──►  export tables to SQLite  ──►  "store.db" snapshots
                                                                                                        │
     snapshot-forever (1.60.1.71309 + hotfix 2026-12-05,  614 tables, 1,800,929 rows)                    │
     snapshot-sod     (1.15.9.68808, 417 tables, 855,306 rows)                                          │
     snapshot-era     (1.14.4.51001, 352 tables, 725,948 rows)                                          ▼
                                                                                        relational model ("database model on top")
                                                                                          ├─ item→spell→effect link map (the slow step)
                                                                                          ├─ Python tooltip renderer  render.py
                                                                                          ├─ "Items graph" web app (joins, filters, graph canvas)
                                                                                          └─ sealed-guess dashboards (guess now, score vs later build)
                                                                                                        │
live game ──► in-game add-on "Witness 0.7.0" ──► server item requests (1,992 items: 1,622 server / 370 cache) ──► verify render vs game
```

## 2. Step by step, with what is shown vs only said

| # | Step | What he says (timestamp) | What is on screen (frame) | Manual / automated |
|---|---|---|---|---|
| 1 | Pull data from **wago.tools**, not a self-maintained dump, not community tools | "wago.tools, which is a website that you" [03:27]; "I didn't use any of the community tools" [04:17] | Builds table [03:30]: name / key / tag / build / date — `Forever · wowf · _forever_ · 1.60.1.71427 · 2026-12-11`, `Classic Era · 1.15.9.71313`, `Classic Beta · 1.60.1.71091`, `Dev 2 · 1.60.1.70888`, `Beta · 12.0.1.66220` | selection manual; export format and whether the pull is scripted is **not said** |
| 2 | Take **three snapshots**: live client, SoD build, Era build | "I decided to take a live client snapshot" [04:36–04:38] | Three `store.db` cards [05:30], each with build ID, table count, row count, hotfix overlay | manual; he calls it "a real clean snapshot of the game" |
| 3 | Build a **relational model** on top of the raw tables | "modeling of the database" [04:33]; "into this database model on top" [05:28] | "database model and data stack" chapter [04:33]; tables `form.db`, `form_prop`, `GlobalStrings` visible in the tooltip view [05:52] | **automated by his own code + manual reasoning** |
| 4 | **Link map** across tables — the dominant cost | "The link map step took a long time" [07:36]; "manually refining the link maps" [15:17] | "Items graph" table nodes: `ItemSparse` (same-ID join, 24,744 rows), `SkillLine`, `Lock`, `ItemXItemEffect`, `ItemEffect` → `Spell` [06:50, 16:55] | hybrid; the slowest, most manual part |
| 5 | **Tooltip renderer** — decode modifiers so raw rows read like in-game tooltips | "build my own tooltip renderer" [05:49]; "decode all the different like modifiers" [05:52] | "Tooltip renderer  **render.py** · Krol'dok Warplate Chest (275005)" [05:52]; inputs `form_prop`, `GlobalStrings`; "our render — snapshot-forever 1.60.1.71309 + hotfix 2026-12-05" [06:08] | automated (Python); validated by eye — "almost one to one" [06:03] |
| 6 | **Witness add-on** — scrape live game data from the server to verify the render | "an add-on to be able to scrape certain data out of the game" [06:07]; "pull the server … verify with the tooltip from the raw data" [06:13–06:18]; "trivial to make add-ons these days" [06:11] | **Witness 0.7.0** — run 20261205_162547, build 1.60.1.71309, items read 1,992 / from server 1,622 / from cache 370; item ID chips 275005, 275048, 275055, 275057 [06:08] | automated in-game; how it authenticates/installs is not shown |
| 7 | **Head/body model**: an item's body lives across many tables; **ItemSparse** is the withheld head | "they have this kind of like body that's spread out across all these tables" [07:15]; "the item sparse table we don't [have]" [08:44]; "the exact table that they're holding back" [08:35] | 12:03 bars: "25,637 with a head — has an ItemSparse row" / "6,374 withheld — item row, no ItemSparse row" | manual inference, confirmed by our DB diff |
| 8 | Use **sequential IDs** to isolate brand-new content | "because of the sequential IDs, I can also still go in and say … what's a spell that is actually brand new" [13:10–13:20]; "above the ID range that shipped the last stuff that was in SOD" [13:32–13:34] | 13:12 chart: every spell ID in `SpellName`, "counted in 240 ID ranges, coloured by where else the ID exists — in Era 16,922 · in SoD, not Era 9,458 · in neither 6,154" | automated query + manual reading |
| 9 | **Funnel** the withheld candidates down to a raid-tier sized set | 5,000 → ~3,000 equippable → ~770 withheld-with-unique-spell → ~200 new spells → ~189 spell-equippable [11:57–14:03] | Only the pool (6,374 withheld) is on screen; the 5,000 / 3,000 / 770 / 189 numbers are speech-only | requires the link map; not reproducible from static tables |
| 10 | **Seal guesses, then score them against a later build** | "I snapshotted … my guesses" [18:31]; "171 were revealed … 29 more" [19:53–19:58] | 19:05–19:30 dashboard: "guesses sealed 2026-12-10 06:40 from snapshot-forever 1.60.1.71309 + hotfix 2026-12-05 · truth 1.60.1.71346 + hotfix 2026-12-10"; 6,374 sealed · 384 revealed; summary "75 graded lines the same · 18 differ · 0 guessed but not in the build" | automated scoring over sealed data; exceptions named in the UI |
| 11 | (Timeline video) **Date ID blocks** by ship dates of known builds | "we can use retail and classic era and SOD builds for when certain IDs ship and it kind of gets locked to that date … a cutoff point where anything below that number had to have existed before that date of shipping" [03:21–03:33]; "it's not perfect" [16:03] | Builds table with dates [03:30] | manual reasoning over data |
| 12 | (Timeline video) **Obfuscation detection**: empty ID blocks = deliberate jumps | "they start to introduce this like ID jump … they leave these huge blocks empty … the obfuscation has started November 2024" [13:29–14:07] | none shown | manual, via data |
| 13 | (Timeline video) **Lead-time model**: zone and music production phases → weeks/sprints; work backwards from cutoffs | "what it takes to make a zone … put like a rough number … maybe weeks or sprints" [16:37–16:47]; "music takes a long time to make … mapped those against the cutoff dates for music" [17:32–18:10] | none shown | manual, speculative; grounded in public GDC-style talks [16:54–16:59] |
| 14 | (Talent bug video) In-game **API script** to prove availability | `AnMjXINqzNc` description: "Hidden talent nodes can be bought through the talent API script. Both can be bought with `C_Traits.PurchaseRank`" | none | automated in-game script/macro |

## 3. What is automated vs manual (his claims)

- **Automated (his code):** database export → SQLite snapshots; the link-map joins; the Python tooltip renderer (`render.py`); the in-game scraping add-on (`Witness 0.7.0`); the "Items graph" web app with filters, joins, graph canvas, sealed-guess scoring; the 13:12 ID-range classification chart.
- **Manual:** choosing builds and dates to compare; defining what "withheld" means; reading the link map to decide which items are "real" (matching raid-tier item shapes); annotating item names/sets; the lead-time estimates; the "guessing" that the sealed-guess dashboard scores.
- **Disclosed nowhere:** where the code is hosted, what language/writer produced it (only `render.py` is named on screen), whether the add-on is shared, the export scripts, how long the link map took in real hours, how the ~770 set was hand-curated.

## 4. Where the method is sound — and where it breaks

**Sound:**
- Item/spell IDs are allocated in contiguous runs; new content arrives in blocks. Confirmed locally: 1.60.2 adds 13 ItemSparse IDs in runs; the same-build DBCache diff adds 5,893 `ItemSparse` rows in consecutive ID runs (raid block 273,884–273,951), +622 `SpellName`, zero deletions.
- "Withheld head" means **absent `ItemSparse` row**, not an obfuscated name. Rows arrive when the server reveals them. Placeholder rows (`NOT USED` 269,326; `UNUSED` 215,434; 424 `deprecated`; 8 `[DNT]` items) are legacy junk, unrelated to withholding.
- ID jumps are real and structural: `ItemSparse` gaps of 74,610 / 98,550 / 122,270 / 158,329 / 134,110 with shared endpoints across `Item` and `ItemSparse`.
- Body tables (`Item`, `ItemEffect`, `ItemXItemEffect`, `SpellName`, set-membership tables) persist while `ItemSparse` is missing — which is the whole trick.

**Breaks / limits:**
1. **A cutoff is an upper bound, not a date.** "Anything below that ID had to exist before that ship date" is the only logically valid reading; he says so himself [16:03]. Block-end ≠ creation date; allocation may precede content lock by months.
2. **ID jumps break monotonicity.** After the jump, "below the cutoff" is meaningless across the seam; the jump itself needs an anchor (he uses a `Camelot` binding string dated November 2024).
3. **Allocation order ≠ design order.** Reused IDs, copied rows and Blizzard's internal ticket ordering break any per-ID inference.
4. **The funnel depends on his unpublished link map.** The 5,000 → 3,000 → 770 → 200 → 189 chain cannot be reproduced from static tables — it rests on hand-refined item↔spell joins and hand-typed item names.
5. **Accuracy claims need the seal.** His pre-raid guesses were sealed 2026-12-10 06:40; the dashboard is the only record. Spoken "every single one" is contradicted by 18 named set-effect mismatches in his own UI.
6. **Downloaded builds ≠ live server state.** `wago.tools` snapshots lag; the "truth" build he compares against (1.60.1.71346 + hotfix 2026-12-10) is newer than any locally held export (1.60.1.71542 / 1.60.2.71567).
7. **Community-build cross-checks would move faster than the hand link map** — Marlamin's comment notes FileDataIDs (file versions per build) as a cleaner chronology axis.

## 5. What our reproduction ran (local)

- DBs (read-only, `sqlite URI mode=ro`): `wowf-1.60.1.71542.sqlite` (dbcache applied), `wowf-ptr-1.60.2/baseline/wowf-1.60.1.71542-cdn.sqlite` (no DBCache), `wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite` (PTR).
- Counts/max IDs per table; contiguous-run and gap analysis on `ItemSparse` and `Item`; same-build A-vs-B diff; 1.60.1→1.60.2 diff; lookup of map 3104, `Key to the City`/`Key to the Kingdom`, `Shard of the Scale`/`Bark of the Scale`; placeholder-name census.
- Query text and raw outputs: `dwight/raw/{gap-analysis,diff-results,hidden-items,hotfix-diff}.txt`.
- Not runnable locally: the Retail, SoD 1.15.9.68808 and Era 1.14.4.51001 snapshots he used (a Classic Era 1.15.9.71313 export is now held in `/home/ian/notthott-data`, a different Era build — `CLASSIC-ERA-EXPORT.md`), his link map, his sealed pre-raid guess set, `GlobalStrings` name lookups for "Anexia"/"Hexcaliber".

## 6. Transferable to Notthott

- **Snapshot trio per build + hotfix overlay** is the right shape for a Forever data layer; keep build IDs and export dates in every artifact.
- **Head/body split** is a clean query primitive: items with `Item`-side rows and no `ItemSparse` row = withheld candidates; classify "brand new" by ID range above the last SoD block.
- **Sealed-guess workflow** (timestamped guess file → score against the next build; publish the diff UI) is directly reusable for our own pre-launch/prediction tooling and makes accuracy auditable.
- **In-game verification add-on** (`Witness`-style: server vs cache counts) is the cheapest check against snapshot lag.
- **Do not** rely on ID-ordering for chronology claims without stating it is a cutoff bound; anchor jumps separately.
- **Tooling pragmatics:** a Python renderer + one graph web app + three SQLite files is enough; the moat is the link map, not the stack.
