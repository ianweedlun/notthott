# Deep spike: EG Link output (`eg-link-output-wowf`)

**Task:** `t_8c949926` — stage-2 deep spike for shortlist #2 in `docs/evidence/TOOLS-LANDSCAPE.md`
(commit `c3f8844`). **Date accessed:** 2026-12-22 (UTC). **Research only** — no
application code, no importer, no data committed; `docs/evidence/TOOLS-LANDSCAPE.md` and
`PLAN.md` untouched.

This report quotes **IDs, counts and field names** from our private layers
(`wowf-1.60.1.71542.sqlite`, `world-questie-…-v2.sqlite`, Polestar prototype
sqlite) and never their names/titles/objective texts/coordinates. Values quoted
from EG Link output are public CC BY 4.0 data and are marked as such.

---

## 0. Pin, artifact, access date

| | |
| --- | --- |
| Repository | <https://github.com/JIVESCORP/eg-link-output-wowf> (public) |
| Owner | `JIVESCORP` (org; 1 public repo, created 2023-11-21; installer signed "JIVES CORP.", the company behind [efficient.games](https://efficient.games)) |
| Commit pinned | **`36695d3301cdd49d4787ae2cca20547ae95e7a7e`** — "Data to 2026-12-22: 758 datasets, 38 sources", authored `2026-12-22T11:27:59Z` (GitHub API, seen 2026-12-22) |
| Tags / releases | **none** (`/releases` empty, seen 2026-12-22). Pin the commit SHA, not `main`. |
| Subtree read | `data/wowf/1.60.1.71542/` at that commit: **27 JSON files, 26,941,203 bytes (~26 MB)**; plus `data/index.json` (80,956 B), `README.md` (5,907 B), `DATASETS.md` (52,530 B), `LICENSE` (18,659 B) |
| Manifest | sorted `name bytes sha256` over the 27 files → sha256 **`b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc`** |
| `schemaVersion` | `1` (in `index.json` and every file's `meta`) |
| Whole repo | GitHub API `size` 338,362 KB (~330 MB); 26 `wowf` builds (1.60.1.70205…71542) and 13 `wow_classic_beta` builds; 758 datasets in the commit message |
| Licence (repository) | **CC BY 4.0** (`LICENSE` = CC BY 4.0 legal text; GitHub API `cc-by-4.0`; `index.json` `"license": "CC BY 4.0"`) |
| Local pin copy | scratch only: `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_8c949926/pin/` (not committed) |
| Our comparison layers | client export `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (`dbcache_status=applied`, 1,161 tables, 172,532 `_hotfixes`, `exported_at 2026-12-22T01:34:11Z`); world v2 `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite`; Polestar prototype `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_36ea6598/polestar-proto.sqlite` |

**Pin finding.** The processing job commits daily (~11:27Z) and **replaces the
same build's files in place** — there is no per-day folder. An unpinned fetch
can change within a day; the pin string is the full commit SHA
`36695d3301cdd49d4787ae2cca20547ae95e7a7e` plus the manifest hash above.

---

## 1. What exactly does it give? (measured at the pin)

`data/index.json` → `products.wowf["1.60.1.71542"]`: **27 datasets**, every one
`lastCollectedOn: 2026-12-22`, `sources` 1–9. Counts below re-read from each
file, not from the README. "Kind" is from `README.md` / `DATASETS.md` §"The
cache datasets" and the file's `meta`:

| Dataset | records | sources (players) | cacheFiles | collectedOn (first–last) | Kind |
| --- | ---: | ---: | ---: | --- | --- |
| `quests.enUS` | 5,378 | 7 | 181 | 12-18–12-22 | client **cache of server answers** |
| `creature_details.enUS` | 6,398 | 7 | 181 | 12-18–12-22 | cache of server answers |
| `object_details.enUS` | 6,212 | 7 | 181 | 12-18–12-22 | cache of server answers |
| `item_hotfixes.enUS` | 10,740 | 7 | 153 | 12-18–12-22 | cache (DBCache `ItemSparse`) |
| `broadcast_text.enUS` | 360 | 7 | 153 | 12-18–12-22 | cache (DBCache `BroadcastText`) |
| `hotfixes.enUS` | 27,748 | 7 | 153 | 12-18–12-22 | cache (DBCache spell/trait/curve/`PlayerCondition` + item names) |
| `quest_scan` | 6,557 (5,309 described + 1,248 noData) | 6 | — | 12-19–12-22 | addon asks server about quests |
| `creatures` | 2,058 | 6 | — | 12-18–12-22 | addon gameplay + combat log |
| `npcs` | 701 (310 npcs + 49 objects + 327 approached + 15 hidden) | 6 | — | 12-19–12-22 | addon gameplay |
| `loot` | 796 (545 sources + 174 kills + 77 rolls) | 6 | — | 12-19–12-22 | addon gameplay |
| `encounters` | 41 | 4 | — | 12-18–12-22 | combat log |
| `flights` | 518 (35 masters + 483 routes) | 6 | — | 12-19–12-22 | addon gameplay |
| `turn_ins` | 153 (102 + 51 Legacy) | 6 | — | 12-19–12-22 | addon gameplay |
| `objectives` | 98 (92 quests + 5 completed + 1 failed) | 6 | — | 12-19–12-22 | addon gameplay |
| `quest_prerequisites` | 1,450 | 9 | — | 12-19–12-22 | derived from accepted/done order |
| `item_uses` | 16 | 6 | — | 12-19–12-22 | addon gameplay |
| `durability` | 496 | 6 | — | 12-19–12-22 | server-reported value seen by player |
| `game_rules` | 72 | 6 | — | 12-19–12-22 | read from players' games |
| `character_stats` | 27 keys | 6 | — | 12-19–12-22 | character-pane readings |
| `texts.enUS` | 427 (250 quests + 24 greeting + 151 gossip + 2 books) | 6 | — | 12-19–12-22 | UI text read from players' games |
| `talent_scan.enUS` | 3,929 entries | 2 | — | 12-22 only | tooltip reads |
| `stat_scan.enUS` | 104 items | 1 | — | 12-22 only | tooltip reads |
| `tooltip_scan.enUS` | 1,863 items | 1 | — | 12-22 only | tooltip reads |
| `rank_scan.enUS` | 7 readings | 2 | — | 12-22 only | tooltip/description reads |
| `trainers` | 15 | 6 | — | 12-19–12-22 | addon gameplay |
| `vendors` | 68 | 6 | — | 12-19–12-22 | addon gameplay |
| `probes` | 1 | 5 | — | 12-19–12-22 | test counts |

(Two datasets present in older builds — `barber`, `hunter_pets` — are **not**
in 71542.)

**Structure.** Each file is `{meta, …records}`; `meta` carries `dataset`,
`product`, `clientBuild`, `schemaVersion`, `sources`, `collectedOn{first,last}`,
`license`, `attribution`; cache files add `cacheFiles` / `cachesLeftOut` (0 for
all six); per-language files add `locale`. Per-record `sources` (number of
players' files that contributed) is on every record. There are **no JSON
Schema files** and no per-record date except `lastSeen` on `npcs` 310/310,
`npcs.objects` 49/49, `trainers` 15/15, `vendors` 68/68 (distribution
2026-12-18…22).

**Size of the non-question-mark files** (bytes): `quests.enUS` 5,767,373;
`hotfixes.enUS` 5,227,655; `quest_prerequisites` 3,230,182;
`creature_details.enUS` 2,876,365; `object_details.enUS` 2,369,232;
`talent_scan.enUS` 1,524,228; `item_hotfixes.enUS` 1,157,088; the other 20 are
≤ 804 KB. Full manifest table in §12.

**Landscape counts confirmed.** All counts in `docs/evidence/TOOLS-LANDSCAPE.md` row B
(5,378 / 6,557 / 27,748 / 10,740 / 6,398 / 6,212 / 1,450 / 518 / 3,929 / 1,863
/ 427) match the files at the pin exactly; every dataset's sub-collections sum
to its `records`.

---

## 2. Licence / attribution / pin

- **Licence file:** `LICENSE` (18,659 B) is the unmodified Creative Commons
  Attribution 4.0 International legal text. `data/index.json` and every file's
  `meta` say `"license": "CC BY 4.0"` and carry the same attribution string.
- **Exact attribution string (verbatim from `data/index.json` and every
  `meta.attribution`):**
  `Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.`
  README adds: *"Say so if you changed the data."*
- **What the licence covers (README "Game content"):** "The license above
  covers Efficient Games' own contribution: the selection, structure,
  compilation and player-contributed observations. It grants no rights in
  Blizzard's content." — i.e. same factual caveat as `PLAN.md` §7; record once,
  not re-argued.
- **Compatibility:** CC BY 4.0 data under our AGPL-3.0 code is attribution-only
  (no share-alike). It can be stored in a private SQLite outside git; do **not**
  vendor data files into the repo (house rule: no Blizzard data in git). No
  copyleft obligation like Polestar's GPL-3.0 database.
- **Attribution to add** (`THIRD_PARTY-NOTICES.md`, one section): repo URL,
  commit `36695d33…` (2026-12-22), build `1.60.1.71542`, the exact string
  above, and a note that we modified/reformatted (per "say so if you changed").
- **Pin string:** `JIVESCORP/eg-link-output-wowf@36695d3301cdd49d4787ae2cca20547ae95e7a7e`
  (`data/wowf/1.60.1.71542/`, manifest sha256 `b839a133…`).
- **Files committed?** No. Raw JSON and any SQLite stay outside the repo, as
  with QuestieDB.

---

## 3. Era / format fit with `1.60.1.71542`, measured against our export

The dataset is **built for our exact build** (`wowf` `1.60.1.71542`, the only
build the folder targets), so per-build drift is **zero at the pin**. The
tables below are whole-population joins (strictly more than the ≥100-ID sample
asked; no sampling was needed):

### 3.1 `quests.enUS` and `quest_scan`

| | EG | our `QuestV2` | shared | EG-only | local-only |
| --- | ---: | ---: | ---: | ---: | ---: |
| quest IDs | 5,378 | 6,715 | 5,239 | 139 | 1,476 |
| `quest_scan` | 5,309 described + 1,248 noData = 6,557 | — | all 6,557 ∈ `QuestV2` | 158 `QuestV2` IDs never scanned | — |

- `quests.enUS` and `quest_scan.described` are not the same set: **174** EG
  quests are in neither `described` nor `noData` (35 of those are in `QuestV2`,
  139 are not). `quest_scan.described` ⊂ `QuestV2` exactly (0 exceptions).
- Field presence among the 5,378: `title` 5,378 · `level`/`minLevel`/`flags`/
  `questType`/`raceMask`/`rewards` 5,378 · `description` 4,948 ·
  `objectivesText` 4,945 (92%) · `objectives[]` 3,972 · `zoneAreaId` 4,197 ·
  `categoryId` 1,123 · `nextQuestId` 1,828 · `startItemId` 1,313 ·
  `questInfoId` 1,128 · `itemDrops` 195 · `flagsEx` 195 · `timeLimitSeconds`
  37 · `completionText` 18 · `conditionalDescriptions` 42 ·
  `treasurePickerIds` 166. Objective types: item 4,274 · monster 1,094 ·
  criteriaTree 149 · talkTo 119 · gameObject 101 · areaTrigger 30 ·
  areaTriggerEnter 21 · unidentified 161.
- `sources`: 1 player 1,024 · 2 → 1,931 · 3 → 1,289 · 4 → 580 · 5 → 330 ·
  6 → 202 · 7 → 22 (81% of records seen by ≥2 players).
- **Against world v2 (4,244 quests): 3,365 shared; 2,013 EG quests are not in
  v2.** On shared IDs: title same 3,363 / differ 2; level same 3,350 / differ
  15. `objective_text`: both non-empty 3,111 → **3,039 equal after normalising
  `$B`/CRLF (97.7%)**, 72 differ; EG text only 2; v2 text only 3.
- **The 648 null-`objective_text` quests in v2: EG does *not* cover them.**
  251 of the 648 are in `quests.enUS`; `objectivesText` present for **2**;
  `objectives[]` present for 126 (either 127); 397 are absent entirely. The
  648 text gap stays ~521 after EG.
- **Samples asked:** quest **5** and **45** are both present and `described`.
  EG public values: quest 5 — title "Jitters' Growling Gut", level 20,
  minLevel 17, `objectivesText` "Speak with Chef Grual.", a 2-sentence
  `description`, `nextQuestId` 93, `zoneAreaId` 10, rep tier 2,
  `xpDifficulty` 2, `xpMultiplier` 1.0; quest 45 — "Discover Rolf's Fate",
  level 10, minLevel 7, `objectivesText` "Search the murloc village for Rolf,
  or signs of his death.", `nextQuestId` 71, `zoneAreaId` 12, rep tier 3,
  `xpDifficulty` 3. Our `QuestV2` has only `(ID, UniqueBitFlag,
  UiQuestDetailsThemeID)` for both (5 → 60, 45 → 11) — no title/text; the
  world v2 row has title, level and objective text that both agree with EG for
  these two (counted, not quoted).
- **Rewards.** `rewards` on all 5,378 (xpDifficulty 0–8, xpMultiplier,
  money/spellId/items/choices/reputation/currencies as available).
  `xpDifficulty` is the `QuestXP` column index: 42/72 `turn_ins` xp
  observations equal `QuestXP[quest.level][xpDifficulty] × xpMultiplier`
  exactly; the other 30 differ (most often +5; 12 of 30) — **xp is derived, not
  observed**. `rewards.money` is present for 1,702 quests; it equals a
  `QuestMoneyReward` column for that level in 1,044 (61%, usually the same-level
  column 5, not `xpDifficulty`) and matches no column for 658 (server-side
  value); on `turn_ins`, 103 money observations → 35 non-zero, **all 35 equal
  `rewards.money`** (68 zero → field omitted). So `money` is observed; `xp` is
  a client-table derivation. 27 quests have a level outside `QuestXP`.

### 3.2 `item_hotfixes.enUS` — item 19019

`items[itemId]`: `status` valid **7,977** · invalid **2,375** · removed
**388**; `name`/`description` for valid; `pushId` (e.g. 38 → 113016; −1 for a
server answer); `sources` (7 for 8,813 of 10,740).

- Against our `ItemSparse` (25,300 rows after hotfixes): **7,976 of 10,740 IDs
  exist** (7,974 valid + 2 invalid). For the 7,974 valid rows **name and
  description are identical 7,974/7,974 (100%, zero differences)**.
- 3 valid EG rows are not in our `ItemSparse`: 278917, 278973, 286014 (all
  present in our `Item` 32,080). Two have an older `revert` push in our cache;
  one is absent from it — i.e. **newer server pushes our local DBCache does not
  contain**. All 2,375 invalid IDs are in `Item`; 388 removed IDs are in
  neither `Item` nor `ItemSparse` (server says they do not exist).
- Against our `_hotfixes` (ItemSparse: 54,779 entries, 8,858 distinct record
  IDs, 7,974 upserts + 3 deletes): EG's 7,977 valid IDs are **exactly** our
  applied set (7,977/7,977, status agree 7,977, disagree 0); the 2,763
  invalid/removed IDs are the ones our applier ignores or reverts.
- **item 19019** ("Thunderfury, Blessed Blade of the Windseeker" in our
  `ItemSparse`/`ItemSearchName`/`Item`, description empty) is **not** in EG
  `item_hotfixes` and not in `hotfixes.items` — correct: `item_hotfixes` is
  only items the server *sent, removed or withheld*, not the 25,300 client
  rows. No conflict; EG adds nothing for 19019.

### 3.3 `hotfixes.enUS` — spell 21992, and is it our DBCache diff?

Structure: `tables["<8-hex hash>"].rows[recordId] = [versions]` (`pushId`,
`status` valid/removed/invalid/not_public, `data` hex for valid, `sources`),
plus `items[itemId]` (ItemSparse name/description only) and `meta`.

- **62 tables**, **17,008 rows**, **17,028 versions** (+ 10,740 `items` =
  27,748 records). Version statuses: valid 14,312 · removed 1,669 · invalid
  975 · not_public 72. 20 rows carry two versions. `sources`: 16,877 versions
  seen by all 7 players, 17,019/17,028 ≥2.
- **All 62 table hash keys equal our `_tables.table_hash` for the same name**
  (62/62; e.g. `Spell` → E111669E, `SpellEffect` → F04238A5, `SpellName` →
  46C66698, `PlayerCondition` → B94C2807, `Curve` → 4BD9DF7A,
  `TraitDefinition` → B292AC80). Same DBCache stream, same table identity.
- **Against our local 172,532 `_hotfixes` entries** (97,835 distinct
  (table,record) pairs over 259 tables): in these 62 tables we have 16,928
  records; **status agrees 16,864; "disagree" 64 are all (EG `not_public` vs
  our `ignored`)** — i.e. no real conflict. **Our rows in these 62 tables: 0
  missing from EG. EG rows we do not have: 80** (newer pushes, e.g. six
  `SpellEffect` rows push 115214 and the three valid items above).
- Presence check on our post-hotfix tables: `SpellEffect` 1,807 valid present /
  6 absent, 77 removed all absent, 9 invalid absent; `Spell` 1,927 / 3;
  `SpellName` 1,927 / 3; `SpellMisc` 2,385 / 3; `Curve` 824 / 0; `CurvePoint`
  1,778 / 0; `PlayerCondition` 44 / 0; `TraitDefinition` 31 / 0 — consistent
  with our applied state.
- **Answer to the question:** it is **not** "the DBCache-applied build-only
  diff". It is the same DBCache source, filtered to 62 whitelisted tables, with
  **per-row newest-version selection across 7 players' caches** and a `sources`
  count per version (readers are told to apply a version only when 2 players
  agree). Our local layer applies 172,532 entries across **259** tables and
  covers a **superset** (16,928/16,928 of EG's overlap, plus 197 tables EG does
  not publish: `QuestV2`, `CreatureDifficulty`, `TaxiPathNode`, `Item`,
  `ItemSearchName`, spawn tables, etc.). Use EG here **to verify and to learn
  of 80 newer rows**, not as a replacement.
- **spell 21992** ("Thunderfury", client `SpellName`/`Spell` + 3 `SpellEffect`
  rows in our export) has **no record in EG `hotfixes`** (no row in any of the
  62 tables) and is not in `talent_scan`, `tooltip_scan`, `stat_scan`,
  `durability` — it is a non-hotfixed base row, so EG has nothing for it and
  nothing conflicts.

### 3.4 `creature_details.enUS` — NPC 288

- EG 6,398 · our `Creature` 190 · our `CreatureDifficulty` 190. **Shared 86**
  (EG-only 6,312, local-only 104). On the 86: **name 86/86, type 86/86,
  classification 86/86, displays (ID set) 86/86** identical; `title` present
  on only 2 of the 86 and equal on both.
- Fields present across 6,398: `name`/`type`/`classification`/`displays`/
  `flags`/`hpMultiplier`/`energyMultiplier`/`unitClass`/`creatureDifficultyId`/
  `sources` 6,398 · `movementInfoId` 5,980 · `title` 1,681 · `questItems`
  1,444 · `family` 506 · `questCurrencies` 82 · `cursor` 32 ·
  `proxyCreatureIds` 31 · `otherNames` 2.
- **NPC 288** (EG public value): `name` "Jitters", type 7, classification 0,
  displays `[4325]` (prob 1.0), `hpMultiplier` 1.02, `energyMultiplier` 1.0,
  `movementInfoId` 1693, `creatureDifficultyId` 288, `unitClass` 1,
  flags `[134217728,0,0]`, `sources` 1. Our `Creature` and
  `CreatureDifficulty` have **no row for 288** — this is a pure gap-fill, not
  a comparison.
- Against world v2 `npcs` (10,119): shared 5,018 (names equal 5,013/5,018),
  **EG-only 1,380**. Against Polestar `npc` (15,310): shared 6,291, EG-only
  107.

### 3.5 `object_details.enUS` — object 2739

- EG 6,212 · local `GameObjects` 1,526 · **shared 0** (0/6,212). This is not
  a disagreement: our client `GameObjects` table holds 1,526 rows of which
  1,521 are `TypeID` 5 and whose `Name_lang` values look like signpost/sub-zone
  labels (e.g. a handful of Elwynn-area names) — it contains **no gameplay
  objects**. So object names/types are a gap our export cannot supply or
  cross-check (inference: this looks like the client table has only the
  signpost subset; either way there is nothing to join on).
- **Object 2739 is in neither** file (nor in local `GameObjects`) — nothing to
  compare.
- Against world v2 `objects` (6,645): shared **1,831** (names equal
  1,826/1,831); **EG-only 4,381**, of which 4,115 have IDs > 100,000 (median
  650,568 — modern/Forever content v2 lacks); v2-only 4,814. Against Polestar
  `object` (10,917): shared 3,298, EG-only 2,914.
- Fields: `data` (35 numbers), `displayId`, `name` (6,201 — 11 have none),
  `questItems` 342, `size`, `type`, `sources` (1 → 2,136; 2 → 1,677; 3 →
  1,045; 4 → 570; 5 → 514; 6 → 83; 7 → 187; ≥2 for 66%).

### 3.6 `flights`

- `masters`: 35; **all 35 `node` IDs exist in `TaxiNodes` (101)**; 66
  `TaxiNodes` have no master recorded.
- `routes`: 483 keys `"<from>><to>"`. **159 are direct pairs that exist in
  `TaxiPath`** (315 distinct pairs / 328 rows; `TaxiPath` not covered: 156);
  **324 are multi-hop routes** (`hops` > 2 intermediate stops) that `TaxiPath`
  cannot express. Costs are per standing (`costs[4]` etc.) plus `seconds`
  histograms and `arrivals` — no client table has flight times. `TaxiPath.Cost`
  equals EG's standing-4 cost in only 8/159 cases, so the client cost column is
  not a validation oracle for prices. No conflict; fills travel-time/cost gaps.

### 3.7 Addon-recorded sets — coverage and sample sizes

- `npcs.json` npcs 310 (309 in `creature_details`, 242 in v2), objects 49 (49
  in `object_details`, 22 in v2), approached 327 (327 in `object_details`),
  hidden 15.
- `trainers` 15 (15/15 in `creature_details`, 12/15 in v2; sources 1–2).
- `vendors` 68 (68/68 in `creature_details`, 55/68 in v2; sources 1–2).
- `loot`: 545 sources (npc 470, object 65, item 10), 174 kills, 77 rolls;
  **471/545 sources have <10 windows** (max 97) → `chance` is rough; the
  counts are published to judge it.
- `quest_prerequisites` 1,450: `before` length min 0, **median 85.5, max 986**
  (1,115 have ≥20); `members` 2–6 (537 have 2). Against Polestar's `all`
  prerequisites on the 102 quests present in both, EG's `before` **contains
  them in 65/102 (misses 37)**. Usable at best as a weak hint; **not a
  prerequisite oracle**. (The documented example — quest 1489 needing 880 —
  does hold.)
- `texts.enUS`: 427 (250 quests, all in `quests.enUS`; greeting 24, gossip
  151, books 2); `meta.withheld` all zero.
- `objectives` 92 quests (positions + gains), `turn_ins` 102, `item_uses` 16,
  `durability` 496 (all 496 in `ItemSparse`), `game_rules` 72 (`levelCap` 60
  from 6 players, standings 7 ranges, questDifficulty 21, trivialRange 21,
  professionCaps 12, renown 2, teleports 4, starts 0, rewardSpells 2),
  `character_stats` 27 keys, `broadcast_text` 360 (116 of 360 IDs exist in our
  `BroadcastText` 205), `creatures` 2,058, `encounters` 41, `probes` 1.
- Scan datasets are single/double-player: `talent_scan` 3,929 (sources 2),
  `stat_scan` 104 (1), `tooltip_scan` 1,863 (1), `rank_scan` 7 (2).

### 3.8 Per-build drift

The repo holds **26 `wowf` builds**; at `1.60.1.71542` EG is at our exact
build → drift 0. Counts are **not monotonic** across builds (a build's data is
only what players recorded on it): `quests.enUS` 5,442 (71346) → 5,250
(71427) → 5,378 (71542); `creature_details` 7,673 → 6,288 → 6,398;
`object_details` 6,753 → 5,650 → 6,212; `item_hotfixes` 11,733 → 10,804 →
10,740; `npcs` 1,533 → 698 → 701. So cross-build counts are a player-sample
effect, not a patch diff. Within 71542 nothing changes per build; only the
daily in-place rewrite changes it.

---

## 4. Liveness

- Latest commit **2026-12-22T11:27:59Z**; commits every day 2026-12-13…22
  (10/10 daily), message "Data to 2026-12-22: 758 datasets, 38 sources".
- 5★, 0 forks, 0 open issues, not archived; created 2026-09-26.
- Contributors: `efficient-games-mining-output[bot]` 88 commits and
  `JoshIves` 23 (last 100: 83 bot / 17 human). One human account + automation;
  the data commit is the bot's. Single-maintainer bus factor.
- No releases/tags; only CI is `.github/workflows/docs-check.yml` (docs check),
  no schema/data tests. Repo carries `.claude/release-gate.off`.
- "Alive" here means **seen committing 2026-12-22**, nothing more.

---

## 5. Closed / private data needed?

**To consume: nothing.** Public raw JSON over HTTPS; no keys, no account, no
game install, no private maps. **To produce** it needs the Windows EG Link app
(0.18.4, 2026-11-28) + a WoW Forever install + an Efficient Games account —
out of scope for us. Our local install is what gives the 172,532-entry DBCache
comparison in §3.3.

---

## 6. Toolchain + effort

Python stdlib `json` only; 27 files / 26.9 MB; reading + hashing all 27 took
~1 s. No sidecar binary, no schema validator available (no JSON Schema files —
field documentation is `DATASETS.md` prose). Import cost is one table-load
loop; it plugs straight into the existing Python/SQLite toolkit. Time to first
useful result: minutes.

---

## 7. Field-level provenance story (and what we'd add)

What exists:

- **Package/file level:** repo commit (date), `clientBuild`, `product`,
  `schemaVersion`, `locale` (per-language files), `meta.sources` (how many
  players' saved files), `meta.collectedOn{first,last}` (UTC days),
  `meta.cacheFiles`/`cachesLeftOut` (cache datasets), `meta.withheld`.
- **Record level:** `sources` (number of players' files) on every record;
  `lastSeen` (day) on `npcs`/`trainers`/`vendors`; `hotfixes` has per-version
  `pushId`, `status`, `sources`; `quest_scan` has `factions`/`noDataFactions`
  and disagreement counters (`pushable`, `frequency`, `repeatable`);
  `character_stats` keeps counts per value; `rank_scan` keeps readings apart.
- **Absent:** no per-row date on the six cache datasets; no per-field source
  (i.e. which of the inputs produced each value); no confidence field; no
  schema file; no way to tell "never seen" from "seen and empty" — DATASETS.md
  says *"A field with nothing to say is left out, never `null`"*, so an absent
  field is missing, and an explicit `""` would be empty (in practice none).
- **Combination rules rule out per-field provenance** by design: counts add
  up, "facts take the newest value" (majority on ties) — a fact has no single
  contributing observation stored.

What we would add on import (columns on every row / table):
`source='world:eglink'`, `source_commit='36695d33…'`, `target_build='1.60.1.71542'`,
`locale` (where applicable), `collected_on_first`, `collected_on_last`,
per-row `sources` (already there), `eg_status` for hotfix/item rows,
`derived` flag for `rewards.xp` (not for `money`), rendered as **"EG Link
(player-recorded / server cache), N players, collected 12-18…12-22, build
1.60.1.71542, CC BY 4.0"** — never as a bare fact; missing stays missing,
empty stays empty. Never silently replace `client:` or `world:questie` values.

---

## 8. Which gaps it fills, with confidence

| Gap | EG coverage | Confidence | Verdict |
| --- | --- | --- | --- |
| Quest text/objectives/rewards | `quests.enUS` 5,378 (4,945 `objectivesText`, 3,972 typed `objectives`, 5,378 `rewards`); 5,239 of our QuestV2 IDs; **3,039/3,111 objective texts equal QuestieDB**; 139 IDs not in QuestV2; 2,013 not in world v2; 1,380 (creature) / 4,381 (object) IDs not in v2 | High for text (cache of server answers + 97.7% agreement + 81% seen by ≥2 players) | **Consume (annotation layer)**; **does not fix the 648 nulls (covers 2)** |
| `objective_text` 648 nulls | 251 present; 2 `objectivesText`; 126 typed `objectives[]`; 127 either; 521 still empty | — | No text fill; typed objectives overlap Polestar (466) |
| Creature details | 6,398 names/types/displays/titles; 86 shared with client `Creature` (190) all agree; 1,380 not in v2 | High (cache) — but only 86 client-checkable | **Consume** |
| Object details | 6,212; 4,381 not in v2 (mostly IDs >100k); 0 client rows to check | Medium-high (cache; no client independent check) | **Consume** |
| Flights | 35 masters (all in TaxiNodes) + 483 routes (159 direct + 324 multi-hop), times/costs observed | Medium (sources 1–2 per route) | **Consume (sparse)** |
| Trainers / vendors / npcs | 15 / 68 / 310+49+327 | Low coverage, tiny sample (sources 1–2) | Optional sparse annotations; label counts |
| Loot | 545 sources, 174 kills, 77 rolls; 471/545 <10 windows | Rough chances, counts visible | Optional; show windows/kills |
| `hotfixes.enUS` / `item_hotfixes.enUS` | 62 tables / 17,008 rows / 10,740 items; matches our 172,532-entry local layer on 16,864/16,864 overlap (+64 `not_public` we ignore); adds **80 newer rows** | Very high | **Reference/verification only** — our local layer is the superset |
| `quest_prerequisites` | 1,450; median 85.5 `before`; misses 37/102 Polestar `all` edges | Low | **Do not import as prerequisites** |
| durability, game_rules, character_stats, texts, objectives, turn_ins | 496 / 72 / 27 / 427 / 92 / 102 | Medium-low, small | Revisit when `sources` grows |
| talent/stat/tooltip/rank scans | 3,929 / 104 / 1,863 / 7 (1–2 players) | Low | Ignore for now |

---

## 9. Risks

- **Crowd-recorded is an annotation layer, never an oracle.** Only 1–9
  players' files back every dataset (7 for the cache sets, 9 for
  prerequisites); in the four big cache sets 12–37% of records come from a
  single player (57% of `broadcast_text`). A single player's client cache can
  contain a bad/outdated row.
- **`quest_prerequisites` is systematically inflated** (median 85.5 entries
  per quest, 986 max; 37/102 misses) — the exact "low-data noise" the dataset's
  own docs admit. Do not let it reach a "requires" UI field.
- **Per-build drift is zero at our pin** but the repo rewrites the same build's
  folder daily and has no releases: unpinned consumption drifts within 24 h.
  Pin SHA + manifest hash.
- **Text conflicts exist** (72 objective-text, 2 title, 15 level differences
  among shared quests; 5 name differences in 5,018 creatures / 1,831 objects) —
  show, do not silently pick.
- **Client `GameObjects` anomaly**: 1,526 rows, 1,521 `TypeID` 5, no ID
  overlap with 6,212 EG objects — object data cannot be validated against the
  client export until that table is understood (separate investigation).
- **`rewards.xp` is derived** from `QuestXP` (fails 30/72 observed turn-ins by
  small margins) — label derived or don't render.
- **CC BY 4.0 + Blizzard caveat**: attribution required ("say so if you
  changed"); Blizzard content (names, quest text) stays Blizzard's — same
  factual caveat as `PLAN.md` §7, recorded once. No share-alike; compatible
  with AGPL-3.0.
- **Consent/ToS (efficient.games/eg-link, seen 2026-12-22):** free app, data
  uploaded from players who created an account; "Your uploads become a
  permanent part of the published data, so they can't be deleted"; account
  deletion removes uploaded files but keeps the derived game data. The app also
  uploads combat logs (player first/last names, guilds) unless switched off —
  not in this repo's datasets, but it means the upload pipeline handles PII.
  README/personal-data section: no personal data in the repo, contributions
  stripped of account/character/machine details before leaving the player's
  computer, only aggregates published; `texts` withholds any text naming a
  player. **For a site that only consumes the published CC BY repo this is
  fine for our purposes; no per-observer consent exists to rely on beyond the
  publish.**
- **Bus factor:** one human + one bot; no releases, no schema files, no data
  tests; single org (`JIVESCORP`, 1 public repo). If it stops, the pinned
  commit is still a frozen usable snapshot.
- **A third party already treats EG Link as annotation, not truth**: Forever
  Guide's FAQ (guide.wow4ever.se, seen via search 2026-12-22) says EG Link
  rows are "shown until ... confirmed ... never counted as confirmation" —
  see also our own recommendation.

---

## 10. Comparison with Polestar `forever-db` (task `t_36ea6598`, `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`)

Both are candidate annotation layers; the verdicts are the same shape (**pinned
import, never silently override `world:questie`**), but the content differs:

| | Polestar `forever-db` 2026.12.1 (`ca47a794…`, build **71346**) | EG Link @ `36695d33…` (build **71542**) |
| --- | --- | --- |
| Build | 71346 (one behind) | **71542 = exact** |
| Licence | GPL-3.0 database + CC BY 4.0 own layer | CC BY 4.0 |
| Package | JSONL + JSON Schema + `datapackage.json` + corrections ledger | prose `DATASETS.md`, no schema, no corrections ledger |
| Quests | 6,065 | 5,378 (5,092 shared; EG-only 286, Pol-only 973) |
| Quest text | **none** (typed objectives only) | `objectivesText` 4,945, `description` 4,948 |
| Typed objectives | 6,114 rows; 466 of our 648 nulls | `objectives[]` on 3,972; 126 of the 648; **2,351/2,939 equal sets** on shared quests; of the 588 that differ, 96 are kind-name only and 492 differ in target/count (EG often lists an extra objective Polestar lacks) |
| 648 null-objective-text | 0 text, 466 typed | 2 text, 126 typed → **either 467/648, neither 181** |
| Rewards | xp/money per quest | xp derived; money observed (matches 35/35 turn-ins) |
| NPC / object / item | 15,310 / 10,917 / 26,039 | `creature_details` 6,398 (6,291 shared with Pol), `object_details` 6,212 (3,298 shared), `item_hotfixes` valid 7,977 (7,588 shared) |
| Spawns, item sources, mechanics/steps, travel | 99,745 spawns, 38,105 item sources, 3,290 mechanics, 2,345 steps | none of these (has `flights` 483 routes, `loot` 545 sources, positions in `npcs`/`objectives`) |
| Hotfixes | none | 62 tables / 17,008 rows (matches our DBCache) |
| Provenance | package-level + per-correction source; no per-row source | per-record `sources` + per-version `pushId`/`status`; no per-row date |
| Pin risk | release tag, stable | daily in-place rewrite, no releases |

**Conflicts where both overlap** (measured against the `prototype` sqlite):
quests 5,092 shared — implicit; `xp` differs EG-vs-Pol on 1,416 of the 4,421
shared quests where both have a value (3,005 equal; EG's matches QuestXP by
construction, Pol's is partly rounded);
money differs in 1,031 (Pol missing money); objective sets differ on 588 quests
(kind naming and missing/extra objective rows); `quest_prerequisites`: EG's
`before` contains Pol's `all` prerequisites on only 65/102. For the 648 nulls,
EG gives 2 texts and Pol 466 typed sets — **they are complementary, not
substitutes**: Polestar supplies structure (typed objectives, spawns, item
sources), EG supplies the server's quest text/rewards and build-exact caches.
Neither fixes the 648 objective-text gap (467/648 covered by either, 181 by
neither).

---

## 11. Verdict

**Consume as an annotation layer** (`world:eglink`, pinned import, labelled on
`ask`/pages, **never silently overriding the client layer or `world:questie`**),
scoped to: `quests.enUS` (+ `quest_scan` for described/noData flags),
`creature_details.enUS`, `object_details.enUS`, `flights`; and the sparse addon
sets only with `sources`/counts shown. **Reference/verification only** for
`hotfixes.enUS` and `item_hotfixes.enUS` (same DBCache source; our local
172,532-entry layer is the superset; EG adds 80 newer rows). **Ignore**
`quest_prerequisites` as a prerequisite source. **Ignore for now** the
single-player scan datasets.

**Smallest first step (one card):** fetch the 27 files at commit
`36695d3301cdd49d4787ae2cca20547ae95e7a7e`, verify the manifest sha256
`b839a133…` and the `index.json` counts (27/27), import into a private
`world:eglink-36695d33.sqlite` outside git with provenance columns, re-run the
by-ID diff, and add the `THIRD_PARTY-NOTICES.md` section. Acceptance evidence
(is pre-computed here and must reproduce): 5,378 quests / 5,239 shared with
`QuestV2`; 3,039 of 3,111 shared objective texts equal; 648 nulls → 251
present, 2 texts, 126 typed; 7,974/7,974 item names+descriptions equal; 86/86
creature fields equal, 288 absent locally; 0 local `GameObjects` rows
comparable; 35/35 flight masters in `TaxiNodes`; 16,864 hotfix rows agree + 64
`not_public` + 80 EG-only. No server/page changes in that card.

**What evidence would change the verdict:**
- `sources` rising (e.g. ≥20 players) and `quests.enUS` reaching the 648 nulls
  → objective text could become a primary text source.
- EG publishing a JSON Schema / per-field provenance or a corrections ledger.
- Our `GameObjects` table resolved (currently 1,526 signpost-like rows) →
  object_details becomes client-checkable.
- A Polestar release at 71542 (would change the relative value vs Polestar,
  not EG's).
- Licence/attribution change or removal, or the repo going private.
- Quest text conflicts climbing materially above the 72/3,111 seen here.

---

## Out of scope (explicitly not done here)

- No application code, importer, schema, server, UI, ask-engine, validation or
  test changes; no `world:eglink` DB created in `/home/ian/notthott-data`; no
  data committed.
- Did not edit `docs/evidence/TOOLS-LANDSCAPE.md` or `PLAN.md`; did not evaluate the EG Link
  app/addon internals, the `wow_classic_beta` product folder, combat-log /
  encounter data, or the other 25 `wowf` builds as data.
- Did not resolve why local `GameObjects` holds only 1,526 signpost-like rows.
- Did not design the UI treatment of conflicts; no private world-layer values
  quoted.

## Open decisions (owner must rule)

1. **Conflict policy** where EG and `world:questie` disagree on shared IDs
   (72 objective texts, 2 titles, 15 levels): show both with layer chips
   (recommended), prefer one, or hide the disagreement?
2. **Rendering of EG rows:** "EG Link, N players, collected 12-18…12-22, build
   1.60.1.71542, CC BY 4.0" on every page/field — approve the string and where
   it appears (provenance panel + footer).
3. **Do we store EG text in the private world DB or as a separate layer file?**
   (No Blizzard data in git either way.)
4. **Pin cadence:** re-pin every daily commit, only on a build change, or
   monthly; who owns the re-diff and the drift alarm?
5. **Sparse sets:** import trainers/vendors/npcs/loot now (labelled with
   `sources` and window counts) or wait for a `sources ≥ N` gate?
6. **`rewards.xp`:** show as derived (`QuestXP` × multiplier) or omit; money is
   observed and can be shown as the quest's turn-in money.
7. **`GameObjects` anomaly:** cut a separate card to investigate the 1,526-row
   local table (definition/table mapping), since it blocks object
   cross-validation.

---

## Smallest first slice (one card)

Fetch the 27 files at `36695d33…` into a private scratch dir; assert manifest
sha256 `b839a133…` and 27/27 index-vs-file counts; import into a private
`world:eglink` SQLite (outside git) with `source_commit`, `target_build`
1.60.1.71542, `locale`, `collected_on_first/last`, per-row `sources`; run the
by-ID diff against the 71542 export and world v2; add the
`THIRD_PARTY-NOTICES.md` paragraph. Checkable acceptance: 5,378 quests / 5,239
in `QuestV2`; 3,039 of 3,111 shared objective texts equal; 648 nulls → 251
present, 2 with text, 126 typed; 7,974/7,974 item names+descriptions equal;
86/86 creature fields equal and 288 absent locally; 0 local `GameObjects`
comparable; 35/35 flight masters in `TaxiNodes`; 16,864 hotfix rows agree, 64
`not_public`, 80 EG-only. No page/server change in that card.

---

## 12. Reproducibility notes (scratch only, not committed)

- Pin copy + scripts in
  `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_8c949926/`:
  `pin/` (27 files + index/README/DATASETS/LICENSE), `measure.py` →
  `measure.json` + `measure.out`, `extra.py`, `compare_polestar.py`,
  `tree.json`/`commits.json`/`releases.json`/`repo.json` (API responses).
- Fetch: `raw.githubusercontent.com/JIVESCORP/eg-link-output-wowf/36695d33…/data/wowf/1.60.1.71542/<file>`
  and compare `os.path.getsize` to the tree API (`git/trees/36695d33…?recursive=0`).
- Sources (all seen 2026-12-22 UTC): repo + API
  (<https://api.github.com/repos/JIVESCORP/eg-link-output-wowf>, commits,
  releases, contributors), files at the commit, <https://efficient.games/eg-link>,
  <https://guide.wow4ever.se/en/contribute/faq> (third-party handling of EG
  Link, found via search), <https://github.com/Polestar-Guides/polestar>
  (comparison only, via `t_36ea6598`'s prototype sqlite).
- File manifest at the pin (name, bytes, sha256 prefix):

| file | bytes | sha256 |
| --- | ---: | --- |
| broadcast_text.enUS.json | 93,870 | b6764e16f185b388 |
| character_stats.json | 147,827 | 5f704b3f09d2e833 |
| creature_details.enUS.json | 2,876,365 | b32223af2c89b0b2 |
| creatures.json | 789,796 | 4645072c04bd7064 |
| durability.json | 24,078 | 37aafa019e4b3b9d |
| encounters.json | 17,902 | 401e223137f57051 |
| flights.json | 72,946 | f672056981d6091d |
| game_rules.json | 18,744 | 2561c95325fe053c |
| hotfixes.enUS.json | 5,227,655 | 19c43bcfc56e8590 |
| item_hotfixes.enUS.json | 1,157,088 | 4f36988f6dd3c7f8 |
| item_uses.json | 6,923 | b2c5583c52fe7714 |
| loot.json | 453,815 | c6accbe3a1e408d2 |
| npcs.json | 437,032 | 5bf19679f651ffb3 |
| object_details.enUS.json | 2,369,232 | 13b81d431b23210b |
| objectives.json | 65,128 | c813c6c67fec0670 |
| probes.json | 706 | 35c58faf4bf80945 |
| quest_prerequisites.json | 3,230,182 | 20e8917e4ca102f3 |
| quest_scan.json | 804,505 | 653ae4dcd9285a17 |
| quests.enUS.json | 5,767,373 | 61171002891a6abe |
| rank_scan.enUS.json | 160,736 | 0be7c56046d0365b |
| stat_scan.enUS.json | 66,073 | 02f81f897c2a7c88 |
| talent_scan.enUS.json | 1,524,228 | 40c56d5d7726e0fa |
| texts.enUS.json | 323,714 | bdb80af6130681b9 |
| tooltip_scan.enUS.json | 804,428 | 270dafd5da3bc189 |
| trainers.json | 227,089 | 48c6216102a0e0d7 |
| turn_ins.json | 62,463 | 1cdb76a3250789ad |
| vendors.json | 211,305 | a0527c5d178eb3ca |
| **total** | **26,941,203** | manifest `b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc` |
