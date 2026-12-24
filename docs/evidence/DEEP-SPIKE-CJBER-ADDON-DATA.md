# Deep spike: cjber addon data cluster (SkillUp / Tweaks / Legacy Forever)

Date: 2026-12-22. Stage-2 deep spike for shortlist #7 in `docs/evidence/TOOLS-LANDSCAPE.md`
(commit `c3f8844`), task `t_419e7b04`. Research only — no application code
changed, no data committed, no generator re-run. This report quotes IDs, names
and counts needed for verification; it never copies bulk world-layer values.

**Scope check.** Three repositories only: `cjber/skillup-forever`,
`cjber/tweaks-forever`, `cjber/legacy-forever`. SPF and Adventure Guide Forever
are `t_730fafaf`; Forge and Polestar `forever-db` are out of scope (Polestar's
data package has no profession/trainer tables; the ForeverDB *addon* merged DB,
`t_d80e08b5`, is referenced only where it already consumes one of these). The
addons' UI/runtime behaviour, screenshots, locales and Lua code are not
datasets and are not evaluated here.

---

## 0. Pin, sources, access date

All three clones were made on **2026-12-22** (from ~18:50–19:05 UTC). GitHub
metadata was read from the REST API at 19:00 UTC on that date; wago.tools
`/api/builds` was read at 19:00 UTC. Every URL below was opened or queried on
2026-12-22. Retractions/updates after that time are not covered.

| | SkillUp Forever | Tweaks Forever | Legacy Forever |
|---|---|---|---|
| Repo | `https://github.com/cjber/skillup-forever` | `https://github.com/cjber/tweaks-forever` | `https://github.com/cjber/legacy-forever` |
| Created | 2026-09-21T09:56:41Z | 2026-09-22T17:16:46Z | 2026-09-21T10:43:27Z |
| `pushed_at` (API) | 2026-12-22T13:14:13Z | 2026-12-22T13:13:15Z | 2026-12-22T13:11:58Z |
| HEAD commit | **`feecf5ed6a482a13654ef7246588465832d4ce9a`** | **`109698d4c5ecee59986edc5d12827778ea29ffdb`** | **`d495526d20baaca1245e9b2036e1b453cc37e7c4`** |
| HEAD commit time | 2026-12-22T13:14:10Z | 2026-12-22T13:13:12Z | 2026-12-22T13:11:54Z |
| Last data commit | `a003ba2b` 2026-12-22T02:09:34Z (`data: profession data for Forever 1.60.1.71542`) | `bd5f705` 2026-12-22T01:53:14Z (`data: game data for Forever 1.60.1.71542`) | `0a8d3d7` 2026-12-22T01:53:19Z (`data: Legacy data for Forever 1.60.1.71542`) |
| Latest release tag | `v1.24.0` (2026-12-18T22:42:07Z) | `v2.10.0` (2026-12-18T08:29:56Z) | `v2.5.37` (2026-12-16T10:29:25Z) |
| TOC interface / X-License | `16001` / `GPL-3.0-or-later` | `16001` / `GPL-3.0-or-later` | `16001` / `GPL-3.0-or-later` |
| LICENSE file | 35,149 B, sha256 `3972dc97…b36986` | same bytes | same bytes |
| Stars / forks / open issues | 4 / 15 / 39 | 2 / 2 / 7 | 3 / 2 / 5 |
| Commits / contributors | 865; cjber 829, bots 31, others 4* | 723; cjber 688, bots 33, others 1 | 685; cjber 654, bots 28, others 3 |
| Repo size (API) | 152,042 KB; clone 170 MB | 72,965 KB; clone 92 MB | 246,080 KB; clone 318 MB |
| `Data/` size / files | 1,116,664 B / 7 Lua files | 334,166 B / 10 Lua files | 557,550 B / 4 Lua files |
| Data build pin (generated headers) | **1.60.1.71542**, snapshot `SOURCE_DATE 2026-12-21` | **1.60.1.71542** (exceptions below) | **1.60.1.71542**, snapshot 2026-12-21 |
| Clone path used | `/home/ian/notthott-external/cjber/skillup-forever` | `/home/ian/notthott-external/cjber/tweaks-forever` | `/home/ian/notthott-external/cjber/legacy-forever` |

\* Contributor counts are the API's top-10 list; commit counts by author from
`git shortlog -sne HEAD`: SkillUp `Cillian Berragan` 806 + 18 + 4 + 1,
`github-actions[bot]` 16, `dependabot[bot]` 15, `zazoMazzo` 2, three others 1
each, `merge-patrol[bot]` 1. Tweaks: Cillian 412+230+46, dependabot 19,
actions 14, `Mouchoir` 1, merge bot 1. Legacy: Cillian 349+299+4+2,
dependabot 15, actions 13, `Brainc3ll` 2, merge bot 1. There are two
`czjber`/`Cillian` identities (personal + nebula emails) and the repos are
three months old.

**Build pin cross-check (2026-12-22 19:00 UTC, `https://wago.tools/api/builds`).**
`wowf` newest = **1.60.1.71542**, created 2026-12-18 00:58:07 — the same build
as our local export `wowf-1.60.1.71542.sqlite`. The generators' shared
`tools/forever_tools/latest_build.py` reads the `wowf` product only (comment:
"`wow_classic_beta` also carries Classic betas"), which matters because
`wow_classic_beta` now lists **1.60.2.71567** (2026-12-19) and 1.60.2.71347
(2026-12-15) — a newer beta/PTR line these addons deliberately do not follow.
`wow_classic_era` newest at access = **1.15.9.71313** (2026-12-05).

Other moving pins observed in the generator sources:

| Repo | Pin | Value | Upstream date |
|---|---|---|---|
| SkillUp | `TEACH_BUILD` (Era teaching spells) | 1.15.9.71313 | newest Era build at access |
| SkillUp | `CLASSICDB_COMMIT` | `22b51464f1625f6ef6275771de1f5466c6f5d19e` | 2026-09-01 (waived by hand in AGENTS.md) |
| SkillUp | `TBCDB_COMMIT` (node locale names) | `479882c899387322c007bd34aa2c3adfb713785c` | 2026-11-30 |
| SkillUp | `PT_COMMIT` (LibPeriodicTable) | `130c6a9f73671f4ba80d17caa95f2f4cf3dbf81c` | 2020-05-18 (file unchanged) |
| Tweaks | `TEACH_BUILD` (Era) | 1.15.9.70003 | 2026-09-29 — **two Era builds behind 71313** |
| Tweaks | `CLASSICDB_COMMIT` | `ec4f596146be6467ea93c57397858e329e2db852` | 2026-09-22 |
| Tweaks | `SKILLUP_COMMIT` (RecipeScout) | `9b853b5ceefbe704e80d477d85ad06bee002a9e5` | 2026-12-15 — **278 recipes behind SkillUp HEAD** |
| Tweaks | `DungeonMapArt` build | 1.60.1.70790 | older than 71542 (date not recorded) |
| Legacy | `TERRAIN_BUILD` (Explore) | 1.60.1.71346 | 2026-12-09 — one build behind 71542 |

---

## 1. What exactly does it give? (measured from the cloned Data files)

Every `Data/*.lua` file loads as a WoW addon chunk: `local _, ns = ...` then
assigns plain Lua tables to `ns.*`; there are no CSV/JSON artefacts, no JSON
Schema, and no per-row provenance. I loaded each file with a stub namespace
under LuaJIT and counted the resulting tables (script in scratch, not in the
repo). The headers of every generated file name the build, source DB2s and
generator; counts in the headers match the measured table lengths unless noted.

### 1.1 SkillUp Forever (`Data/`, 7 files, 1,116,664 B)

| File | Lua tables (observed rows) | Fields / shape |
|---|---|---|
| `Thresholds.lua` (151,803 B) | `ns.Thresholds` **2,524** | `[spell] = {orange, yellow, green, grey}`; green = `floor((yellow+grey)/2)`. Header: `thresholds=2524; recipes=2515; omitted_reagents=9`. By profession (header): Blacksmithing 507, Leatherworking 593, Tailoring 472, Engineering 268, Enchanting 264, Alchemy 204, Cooking 132, First Aid 32, Mining 18, Herbalism 3, Fishing 3, Skinning 3, Poisons 26. |
| `Recipes.lua` (781,698 B) | `RecipeData` **2,515**; `RecipeScrolls` 1,806; `ScrollAbilities` 118; `RankBooks` 3; `ItemSellPrices` 2,005; `ItemGear` 2,005; `BuffItems` 334; `BuffEffects` 177; `RecipeNames` 13 profession maps; `ProfessionSkillLines` 13 | `RecipeData[spell] = { skillLine, reagents = {{itemID, quantity}…}, output = {itemID, quantity}|false, cooldown (s, optional) }`; `RecipeScrolls[spell] = {itemID, requiredSkill}`; `ItemGear[item] = {reqLevel, class, subclass, inventoryType, allowableClass, …}`; `BuffEffects` maps spell→effect ids; `RankBooks[skillLine] = {{rankSpell, learnSpell, item, skill, cost}…}`. Header: 8,426 reagent entries, 596 distinct reagents, 2,334 item outputs, 181 non-item outputs, 2,005 sell prices, 1,806 recipe scrolls, 3 rank books, 2,452 names, 7 missing names. |
| `Trainer.lua` (26,870 B) | `TrainerSets` **51** distinct NPC lists; `RecipeTrainerSets` 439; `TrainerFees` 439; `TrainerLevels` 22; `TrainerRanks` 12; `RankQuests` 3; `TrainerAbilities` 17; `TrainerInferred` 205 | `TrainerFees[recipe] = {fee_copper, required_base_skill}`; `TrainerSets[n] = {npcIDs}`; `RecipeTrainerSets[recipe] = setIndex`; `TrainerRanks[skillLine] = {{cap, fee, requiredSkill, requiredLevel}…}`; `RankQuests[skillLine]` = rank quest rows; `TrainerInferred[recipe] = classic_skill` (requirement the range rule moved). Header: 439 recipes, 3 conflicts resolved to the most common. |
| `Sources.lua` (56,331 B) | `ScrollDrops` 193; `WorldDrops` 198; `ProfessionTrainers` 12; `GatheredBy` 113; `LootedFrom` 96; `LimitedStock` 327; `NodeEntrySkills` 90; `NodeSkills` 9 locales | `ScrollDrops[item] = {{npc, chance%}…}`; `WorldDrops[item]=true`; `ProfessionTrainers[skillLine] = {{npc, {caps…}}…}`; `GatheredBy[item] = skillLine`; `LootedFrom[item] = true`; `LimitedStock[item] = {npc: stock}`; `NodeEntrySkills[gameObjectEntry] = {skillLine, requiredSkill}`; `NodeSkills[locale][name] = {skillLine, requiredSkill}`. Header: 193 named-drop scrolls, 198 world drops, 798 limited-vendor rows. |
| `Tools.lua` (68,799 B) | `RecipeTools` **935** | `[recipeSpell] = { {toolItemIDs…}, … }` (one list per required tool, cheapest first; any item in a list satisfies it). |
| `Vendor.lua` (15,428 B) | `VendorPrices` **261**; `VendorPatternSides` 214 | `[itemID] = copper per unit`; `[recipeItemID] = ""|"A"|"H"|"B"` (Alliance/Horde/both). |
| `Credits.lua` (15,735 B) | credits only | generated from `THIRD_PARTY.md`; not a dataset. |

Header build line: `Source: wago.tools DB2, wow_classic_beta 1.60.1.71542, 2026-12-21.`

### 1.2 Tweaks Forever (`Data/`, 10 files, 334,166 B)

| File | Lua tables (observed rows) | Fields / shape |
|---|---|---|
| `ClassSpells.lua` (69,382 B) | `ClassSpells` 9 classes / **1,202** spell rows / **222** trainer NPC ids; `PetFamilies` 19 families / **1,324** rank rows | `ClassSpells[CLASS] = { lines = {SkillLine ids}, spells = {{spell, level, fee_copper, skillLine[, needs?][, races?]}…}, trainers = {npc ids} }`; `PetFamilies[familyID] = { lines = {family, pet line}, spells = {{spell, petLevel, trainingCost}…} }`. Header: 46 spells absent from Forever client, 13 on no class line, 21 skill-rank-gated left out; 28 unused trainer templates dropped; 799 pet rows without rank/level dropped. |
| `ZoneLevels.lua` (2,070 B) | `ZoneRanges` **42** | `[uiMapID] = {minLevel, maxLevel}`; header says original zones take the published Warcraft Wiki range, Forever zones take min/max `AreaTable.ExplorationLevel` of subzones; 40 original + 2 Forever zones. |
| `DungeonEntrances.lua` (7,207 B) | `InstanceEntrances` **25**; `DungeonZones` 35; `RaidInstances` 6; `DungeonEntrances` 22 map pin lists | `InstanceEntrances[instanceMapID] = {map = uiMapID, x, y}`; `DungeonZones[instanceMapID] = {uiMapIDs…}`; `RaidInstances[mapID]=true`; `DungeonEntrances[uiMapID] = {{instances={…}, x, y[, area=areaID]}…}`. 35 instances curated in `ZONES`; complexes at Blackrock Mountain (area 25) and Gates of Ahn'Qiraj (area 3478); Map 44 skipped. |
| `DungeonMapArt.lua` (10,193 B) | `DungeonMapArt` 25 | instance map ID → floors `{title, pattern, separator, level}` for client world-map interior tile sheets (build 1.60.1.70790). Texture names, not coordinates. |
| `ForeverQuests.lua` (32,689 B) | `ForeverQuests` **1,910** ids | `[questID] = true` = `QuestV2` 1.60.1.71542 minus `QuestV2` 1.15.9.70003. |
| `Overlays.lua` (36,014 B) | `Overlays` **84** | `[uiMapArtID] = "layer,x,y,w,h,fileDataID,…;…"` decoded from `WorldMapOverlay`, `WorldMapOverlayTile`, `UiMapArt`, `UiMapArtStyleLayer` (all 71542). |
| `CampBenefits.lua` (8,239 B) | `CampBenefits` **10**; `CampBenefitEffects` 9 locales | `{auraSpellID, feature, description, seconds?, basePoints{…}}` extracted from Forever's Camp Benefits aura description template (Spell/SpellEffect/SpellMisc/SpellDuration). |
| `RecipeScoutPatterns.lua` (89,542 B) | `RecipeScoutPatterns` **1,806** recipes / 1,814 rows; `RecipeScoutReputations` 23; `RecipeScoutParentSkills` 13 | `[recipeSpell] = {{itemID, requiredSkillRank, requiredAbility, requiredLevel, minFactionID, minReputation+1}…}`; derived from SkillUp catalogue at `9b853b5` + `ItemEffect`/`ItemXItemEffect`/`ItemSparse`/`FactionTemplate`/`SkillLine` at 71542. |
| `RecipeScoutRecipes.lua` (76,681 B) | `RecipeScoutRecipes` **2,237**; `RecipeScoutTrainerSets` 51; `RecipeScoutTrainerAbilities` 17; `RecipeScoutNamedDrops` 193 | `[recipeSpell] = {skillLine, trainerSetID, trainerSkill, trainerLevel}` (0 when absent); a re-export of SkillUp `Recipes`/`Trainer`/`Sources` at the older pinned commit, filtered to recipes with a trainer set or scroll. |
| `Credits.lua` (2,149 B) | credits only | generated. |

Headers: all pinned to `1.60.1.71542` except `DungeonMapArt` (70790) and the
Era/SkillUp auxiliary pins listed in §0 (ClassSpells resolves teaching spells
through Era 1.15.9.70003).

### 1.3 Legacy Forever (`Data/`, 4 files, 557,550 B)

| File | Lua tables (observed rows) | Fields / shape |
|---|---|---|
| `Legacy.lua` (164,691 B) | `Data.build = "1.60.1.71542"`; `rewards` **130**; `feeds` **46** keys → **92** values; `zones` **44** UiMaps → **609** entries (`explore` 549, `instance` 60); `completion` **44**; `instanceAreas` **308** | `rewards[ach]=true` (reward-bearing Legacy challenges, both variants); `feeds[supportingAch] = {rewardAch…}`; `zones[uiMap] = {{x,y, achievement, criteria, kind, key?, instance?, raid?}…}` (589/609 entries have x/y, 20 are unpinned); `completion[uiMap] = {areas, taxis, dungeons, raids, legacy, reputations, tileWidth, tileHeight}` — 44 zones, 572 areas (all names from `AreaTable`), 65 taxi entries, 31 dungeon entries, 7 reputations, 1 raid, 1 legacy; `instanceAreas[areaID]=true` (308 all in `AreaTable`). |
| `Explore.lua` (325,749 B) | `Explore.build = "1.60.1.71346"`; `zones` **44**; areas **569**; rings **616**; u,v points **17,984** | Per zone: `width`, `height` (yards), `areas["x:y:w:h"] = {ring, …}`; each ring is a flat list of normalised u,v pairs traced from root ADT terrain files. Keys are the same `x:y:w:h` keys used by `Legacy.completion.areas`. |
| `ShadingMasks.lua` (65,311 B) | `ShadingMasks` **44** zones / **569** masks | Per zone key → `{x, y, w, h, "Interface\\AddOns\\LegacyForever\\media\\legacy-masks\\MaskNNN"}`; no build pin in the file; generated UI mask atlas references. |
| `Credits.lua` (1,799 B) | credits only | generated. |

Curated companion facts live in `tools/locations.json` (own work, not a shipped
Data table): 2 criteria, 1 compoundInstance, 1 questInstance, 7 reputations,
12 taxi nodes, 31 dungeonWings — all validated by `gen_legacy.py` against the
pinned build.

### 1.4 Is there a shared `Data/` package?

**No.** There is no shared data library: `forever-core` (out of scope here) is
UI/tooling. Each addon generates its own `Data/*.lua`. The only cross-addon
data copy is Tweaks' `RecipeScout*` tables, a re-export of SkillUp's
`Recipes`/`Trainer`/`Sources` at SkillUp commit `9b853b5` (2026-12-15),
currently **278 recipes behind** SkillUp HEAD (2,237 vs 2,515). Zone ranges,
dungeon entrances and class trainer spells exist only in Tweaks; profession
trainers/recipes/thresholds only in SkillUp; Legacy/Exploration only in Legacy.

---

## 2. Licence / attribution / pin

Read from the repositories at the commits above (seen 2026-12-22):

- **LICENSE** in all three repos is byte-identical: full GNU GPL v3 text,
  35,149 B, sha256 `3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986`.
  GitHub's API reports `GPL-3.0` (from that file); the TOC says
  `## X-License: GPL-3.0-or-later` and `THIRD_PARTY.md` starts "The addon
  itself is GPL-3.0-or-later (LICENSE)". Treat the project licence as
  **GPL-3.0-or-later**.
- **No separate data licence file exists** (no `LICENSE-DATA`, no data notice
  in the generated `Data/*.lua` headers). The generated tables are part of the
  addon repository and therefore fall under the repo's GPL-3.0-or-later as a
  compiled/derived work; but the factual inputs each table was built from keep
  their own status, documented in each repo's `THIRD_PARTY.md`:
  - **Blizzard game data** — everything generated from wago.tools DB2 (client
    tables, names, descriptions, terrain): "Blizzard Entertainment's game
    data", not relicensed by the project. The addon credits it but does not
    grant rights in it.
  - **CMaNGOS classic-db** (GPL-3.0) — SkillUp trainer fees, trainer sets,
    rank quests, scroll drops/looted-from/gathered-by, limited stock; Tweaks
    class trainer lists. **CMaNGOS tbc-db** (GPL-3.0) — localized node names.
    Pins are old-ish (2026-09-01 / 2026-09-22 / 2026-11-30) and are **1.12
    server data**, not Forever client data.
  - **LibPeriodicTable-3.1** (LGPL-2.1) — which reagents vendors sell (input
    to `VendorPrices`; the prices themselves are client `ItemSparse`).
  - **Warcraft Wiki** ("Zones by level (original)", CC BY-SA 4.0) — Tweaks
    `ZoneLevels.lua` original-zone ranges: "Facts cited from the wiki; no text
    copied" (script hard-codes 40 ranges). SkillUp also cites two Warcraft Wiki
    pages for the yield of two Forever nodes (facts only).
  - **Wowhead Forever tooltips** (objects 566779, 566786) — game-data facts for
    two Forever node skills, hand-added in `gen_sources.py`; no text copied.
  - **Own curation** — SkillUp `RETIRED`, `FOREVER_NODES`, `SEEN_REQUIREMENTS`,
    `TRAINER_REQUIREMENTS`; Tweaks `ZONES`, `COMPLEXES`, `PUBLISHED`; Legacy
    `locations.json`.

**What this means for us (factual, not legal advice).** Our code is AGPL-3.0;
the cjber addons are GPL-3.0-or-later; AGPLv3 §13 and GPLv3 §13 permit
combining the two, and the repo licence is one-way compatible with AGPL-3.0.
If we consume the **generated tables as data**, the concrete obligations are:

1. **Attribution in `THIRD_PARTY-NOTICES.md`**: cjber SkillUp/Tweaks/Legacy
   Forever, repo URLs, full commit SHAs, GPL-3.0-or-later, the specific tables
   imported; CMaNGOS classic-db (GPL-3.0, pinned commits) for
   trainer/drop/vendor facts; LibPeriodicTable (LGPL-2.1) if `VendorPrices`
   seller list is used; Warcraft Wiki (CC BY-SA 4.0, "facts only") for
   `ZoneLevels`; Wowhead tooltip links for the two Forever nodes; and the
   Blizzard game-data caveat (client-derived values remain Blizzard's and are
   display-only under the existing policy).
2. **Do not copy generator code** unless we accept GPL-3.0-or-later for that
   code. Re-implement the extraction/joins ourselves (the SQL/Lua logic is
   small) or import only the emitted tables.
3. **No silent override of the client layer.** Store these as a separate
   annotation layer with `source`, `source_commit`, `source_build`,
   `derivation` (`extracted_client` / `derived_client` / `server_classicdb` /
   `curated_wiki` / `hand_curated`) and `confidence`; never overwrite a
   tier-0 client value. Where an annotation conflicts with the client, show
   the client value with a conflict/correction note (the corrections path
   stays the only write path).
4. **No git-vendored bulk data.** Follow the existing rule: imports write the
   private SQLite outside the repo; the repo keeps only notices, code, and
   short fixtures. If any derived annotation were ever redistributed, the
   GPL-3.0-or-later source/attribution and Warcraft Wiki CC BY-SA attribution
   would need to travel with it.

**Pin string to record** (use all three parts; tags are not enough):

- SkillUp: `cjber/skillup-forever@feecf5ed6a482a13654ef7246588465832d4ce9a`,
  data header build `1.60.1.71542`, `SOURCE_DATE 2026-12-21`
  (`Thresholds.lua` sha256 `dc230d43…c0d21d4`).
- Tweaks: `cjber/tweaks-forever@109698d4c5ecee59986edc5d12827778ea29ffdb`,
  `1.60.1.71542` (`ClassSpells.lua` `470b039e…ce9ec`,
  `DungeonEntrances.lua` `382f53ef…d76e`, `ZoneLevels.lua` `f34c748d…5c95`).
- Legacy: `cjber/legacy-forever@d495526d20baaca1245e9b2036e1b453cc37e7c4`,
  `Legacy.lua` build `1.60.1.71542` sha256 `b17996f0…7a1c`;
  `Explore.lua` build `1.60.1.71346` sha256 `4e0189f8…1502`.

Full sha256 of all 21 Data files is in Appendix A.

---

## 3. Era / format fit with `1.60.1.71542` (measured agreement)

Method: loaded each Data file under LuaJIT into JSON (no code changed in the
clone) and compared against our local
`/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (1,165 tables, `_meta`
`build_version 1.60.1.71542`, `source local`, `dbcache_status applied`,
`exported_at 2026-12-22T01:34:11Z`) and, only where an NPC id is not a client
table, against the private v2 world layer
`world-questie-5a68449a377a-v2.sqlite` (`npcs` 10,119). Every check below
covers **all rows**, exceeding the required ≥30 by ID for each candidate
dataset. Our export is hotfix-applied (`DBCache applied`); wago CSVs are
build-only, which explains two differences called out below.

### 3.1 SkillUp Forever

| Dataset | Rows | Check | Result |
|---|---:|---|---|
| `Thresholds` (skill-up bands) | 2,524 | `SkillLineAbility` for that spell: `TrivialSkillLineRankLow` = yellow, `High` = grey; green formula | **yellow+grey 2,524/2,524 match; green 2,524/2,524.** `orange` breakdown vs `MinSkillLineRank`: **722 rows where both are the placeholder 1, only 5 rows where `orange > 1` equals client `MinSkillLineRank`, 1,796 rows where `orange > 1` is generator-derived (pattern `ItemSparse`/`ItemEffect` requirement or shifted stale Classic min), and 1 row where `orange = 1` while client Min is real (dropped)**. So yellow/grey are exact client extracts but almost all orange values are derived, not client facts. |
| | | Spell exists in our `SpellName` | 2,517/2,524; 7 unnamed: `2330, 11457, 7181, 17556, 6619, 2337, 3447` (client has no `SpellName`/`Spell` rows for 4 of them; matches the generator's `missing_names=7`). |
| `Recipes.RecipeData` | 2,515 | `SkillLineAbility.SkillLine`; `SpellReagents` reagent pairs; `SpellCooldowns` (max of Recovery/Category, base row); output item exists in `Item` | **skillLine 2,515/2,515; reagents 2,515/2,515 (0 mismatches); cooldown 16/16; outputs 2,334/2,334 in `Item`** (2,084 also in `ItemSparse`). 9 of the 2,524 threshold spells have no `RecipeData` row (header `omitted_reagents=9`). |
| `Tools.RecipeTools` | 935 | recompute `SpellTotems` + `TotemCategory` masks + `ItemSparse` category items from our export (same rule as `gen_tools.py`) | **268/935 exact; 667/935 differ only because our hotfix-applied export contains two tool items absent from the build-only wago CSV**: `281665` Twilight Forgehammer and `282550` Combat Tuning Wrench. Both are hotfix upserts in our export (`_hotfixes`: `Item`+`ItemSparse`, pushes 17058881 and 17059766). Excluding those two items, 935/935 match. |
| `Vendor.VendorPrices` | 261 | `ItemSparse.BuyPrice / VendorStackCount` | **261/261 match.** `VendorPatternSides` (214) comes from CMaNGOS `npc_vendor` + client `FactionTemplate`; not client-checkable. |
| `Trainer` (fees/sets/ranks) | 439 fee rows; 51 sets (216 distinct NPCs) | recipe IDs in `RecipeData` / `Thresholds`; trainer NPC IDs in world-layer `npcs`; ranks/quests/levels IDs | 435/439 fee rows are in `RecipeData`; **439/439 are in `Thresholds`** (the 4 without recipe rows: `11457, 7181, 2337, 3447` — all also lack `SpellName`); **216/216 trainer NPC IDs exist in the world layer**; 12 rank tables, 3 rank quests, 22 levels, 17 abilities. Fees/required skills/quest teaching are **CMaNGOS classic-db 1.12 server facts**, with SkillUp's Forever shift rule applied; **no client oracle exists** — treat as annotation, not client fact. |
| `Sources` | 8 tables | item IDs exist in our `Item`; node keys are gameobject entries | `LimitedStock` **327/327** items in `Item`; `GatheredBy` 113/113 in `Item`; `ScrollDrops` 192/193 items in `Item` (`15754` absent from `Item`); `WorldDrops` 198, `ProfessionTrainers` 12, `LootedFrom` 96, `NodeEntrySkills` 90, `NodeSkills` 9 locales are CMaNGOS / lock-derived and not fully client-checkable (drop chances and trainer caps are server data; node skills use client `Lock` plus two hand-checked Forever nodes). |
| Other `Recipes` tables | — | IDs exist in export | `RecipeScrolls` 1,806, `ScrollAbilities` 118, `ItemGear` 2,005, `ItemSellPrices` 2,005, `BuffItems` 334, `BuffEffects` 177, `RankBooks` 3 (header counts match). |

### 3.2 Tweaks Forever

| Dataset | Rows | Check | Result |
|---|---:|---|---|
| `ClassSpells` (class trainers) | 1,202 spells across 9 classes; 222 trainer NPC IDs | spell ID exists; `SkillLineAbility.SkillLine` matches; trainer ID in world-layer `npcs` | **1,202/1,202 spell IDs exist and 1,202/1,202 skill lines match**; **222/222 trainer NPC IDs exist in the world layer**. Fee, character level and "needs prior rank" come from **CMaNGOS classic-db `ec4f596`** (not client; `SpellLevels.BaseLevel` matches only 1,141/1,202 because it is a different field/source, not a conflict). |
| `PetFamilies` (same file) | 19 families; 1,324 rank rows | spell ID exists in export | **1,324/1,324 exist**; pure client extract (`CreatureFamily`/`SkillLineAbility`/`SpellLevels` 71542). |
| `ZoneLevels` | 42 | UiMap exists; compare original rows to the script's transcribed Warcraft Wiki table; compare Forever zones to `AreaTable.ExplorationLevel` min/max over subzones | **42/42 UiMap exist.** 40 original zones are hand-transcribed from Warcraft Wiki (the client carries no range: **0 of 51** `UiMap` zone rows have non-zero `ContentTuningID`), and all 40 match the script's `PUBLISHED` table. **2 Forever zones are client-derived and match exactly**: `2521` Zephras Isle 3–12, `2548` Riverglades 36–44. The 40 original ranges intentionally differ from raw exploration-level spans (e.g. Moonglade 55–60 vs a lone 15), so they are Wiki facts, not client facts. |
| `DungeonEntrances` | 35 instances; 25 entrance pins; 22 cluster map pins; 6 raids | recompute projection `Map.Corpse_0/1` on `CorpseMapID` through `UiMapAssignment` (`project()` in `gen_dungeons.py`) for every `InstanceEntrances` row | **25/25 projections match exactly** (rounded to 3 decimals); **22/22 cluster map keys are valid `UiMap` IDs**; 35 curated `DungeonZones` entries all valid (generator fails otherwise); 6 raid flags; Map 44 skipped. |
| `ForeverQuests` | 1,910 | ID exists in our `QuestV2` (6,715 rows); ID in world layer | **1,910/1,910 exist in `QuestV2`**; only 3/1,910 in the older world layer. The Era side of the subtraction (1.15.9.70003) was **not** re-checked (the Era export now in `/home/ian/notthott-data` is 1.15.9.71313, not 70003 — `docs/evidence/CLASSIC-ERA-EXPORT.md`); it is a derived ID-set heuristic (a Forever quest that reuses an Era ID would be missed). |
| `Overlays` | 84 | key is a `WorldMapOverlay.UiMapArtID` | **84/84 keys exist.** Values are decoded tile rectangles/fileDataIDs; not independently re-derived (pure client join). |
| `CampBenefits` | 10 | aura spell ID exists in `Spell` | **10/10 exist**; pure client extract. |
| `RecipeScoutPatterns` | 1,806 recipes / 1,814 rows | item exists; compare `RequiredSkillRank`, `RequiredAbility`, `RequiredLevel`, `MinFactionID`, `MinReputation+1` against `ItemSparse` | **1,813/1,814 rows match** (1,805/1,806 recipes fully). One conflict: spell `23787`, item `19442` — data `{300, 0, 0, 0, 0}` vs our export `{RequiredSkillRank 300, RequiredAbility 0, RequiredLevel 0, MinFactionID 529, MinReputation 5 → standing 6}`. Not a hotfix row; the pattern fell through from the SkillUp catalogue path and lost its faction requirement. |
| `RecipeScoutRecipes` | 2,237 | spell IDs exist; compare trainer sets to SkillUp HEAD | **2,237/2,237 spell IDs exist**; 51 trainer sets are byte-equal to SkillUp HEAD's `TrainerSets`; but the pinned SkillUp commit `9b853b5` (2026-12-15) is **278 recipes behind** SkillUp HEAD (2,237 vs 2,515) — stale duplicate. |
| `DungeonMapArt` | 25 | — | Client texture names from build 1.60.1.70790 (older than 71542); no table in our export to compare; not verified against installed client art. |

### 3.3 Legacy Forever

| Dataset | Rows | Check | Result |
|---|---:|---|---|
| `Legacy.zones` | 44 zones, 609 entries (549 explore, 60 instance) | zone key is `UiMap`; `achievement` in `Achievement`; `criteria` in `Criteria`; coordinates present | **44/44 zones are valid UiMap IDs; 609/609 achievement IDs and 609/609 criteria IDs exist**; 589/609 entries have x,y; 20 are unpinned (14 explore and 6 instance entries without x/y; 12 of the 20 still carry an area `key`; the generator states the unpinned count explicitly). |
| `Legacy.completion` | 44 zones, 572 area rows | area `name` in `AreaTable.AreaName_lang`; area `key` vs `Explore` keys | **572/572 names exist in `AreaTable`**; 570 keyed rows (2 keyless criteria rows), 569/570 keys match the 569 `Explore` area keys (1 extra completion key); plus 65 taxi entries, 31 dungeon entries, 7 reputations, 1 raid, 1 legacy. |
| `Legacy.rewards` / `feeds` | 130 rewards; 46 keys → 92 values | IDs in `Achievement` | **130/130 rewards exist; 46/46 feed keys and 92/92 feed values exist.** |
| `Legacy.instanceAreas` | 308 | IDs in `AreaTable` | **308/308 exist.** |
| `Explore` | 44 zones, 569 areas, 616 rings, 17,984 points | zone key is `UiMap`; area keys vs `Legacy.completion` | **44/44 zones valid; 569/569 area keys match `Legacy.completion`.** Generated from terrain files at **1.60.1.71346**, one build older than 71542; geometry not re-checkable against the DB2 export. |
| `ShadingMasks` | 44 zones, 569 masks | zone keys valid UiMap | 44/44 valid; no build header; derived UI mask atlas references. |

**Summary of real conflicts found across all 21 files:** 2 hotfix-added tool items
in our export vs wago build-only (SkillUp `Tools`, 667 recipe tool lists differ
solely by `281665`/`282550`); 1 stale pattern row (Tweaks `RecipeScoutPatterns`
spell `23787`/item `19442`, missing reputation 529/standing 6); 7 threshold
spells with no `SpellName` (client has no names for them); 1 scroll-drop item
`15754` absent from our `Item`; 4 trainer-fee recipe IDs without a
`RecipeData`/`SpellName` row (they are in `Thresholds`); 40 `ZoneLevels` rows
are Wiki facts (no client range exists, by design); 20/609 Legacy entries
unpinned (by design); `Explore` pinned one terrain build behind. Everything
else matched **all rows**, not just a sample.

---

## 4. Liveness (seen 2026-12-22)

- All three repos were pushed **2026-12-22T13:11–13:14Z**, the same day as this
  spike; data refresh commits landed 2026-12-22T01:53–02:09Z. Not stale.
- **Cadence:** daily `refresh-data.yml` (runs `latest_build.py`, regenerates
  when a new `wowf` build is listed, runs generators, specs and a
  `check_generated.py` byte-reproducibility gate, opens a PR); SkillUp also
  `bump_pins.py` for Era/classic-db/LibPeriodicTable/forever-db pins. Many
  "sync shared files from forever-core" commits (shared lints/tooling).
  Release cadence is frequent: SkillUp 1.24.0 on 12-18, Tweaks 2.10.0 on 12-18,
  Legacy 2.5.37 on 12-16. 865/723/685 commits in ~3 months is an automated,
  active development pattern, not a side project.
- **Bus factor: effectively 1.** Cillian Berragan (`cjber`) authored 829/865
  (95.8%), 688/723 (95.2%), 654/685 (95.5%) of commits; bots account for 31/33/28;
  the rest are one-off community PRs (2–4 commits). Stars are tiny (4/2/3) but
  forks 15/2/2; open issues 39/7/5. The repos are 3 months old (created
  2026-09-21/22). If the author stops, generated data freezes at 71542; the
  GPL licence permits continuation/forking, and the public generators mean a
  fork can refresh on its own.
- **Tests/CI visible:** `check_generated.py` (regenerate in scratch, byte
  compare, second regeneration for stability), LuaJIT specs (`tests/*_spec.lua`,
  `tests/data_spec.lua`), `check_refresh.py` regression guard for SkillUp data,
  `tests/sim` for the addon, gitleaks/luacheck/typecheck in CI. Data
  reproducibility is unusually well guarded for a fan addon.

---

## 5. Closed/private data needed

None for the data files: all 21 Data files are public in the repos. Re-running
the generators needs only public sources (wago.tools public CSV endpoints,
public CMaNGOS/tbc-db/LibPeriodicTable repos, public Warcraft Wiki facts) and
Python 3 stdlib; no keys, no paid sources, no local game install, no CASC
access. SkillUp's `--offline` path needs cached wago CSVs but we are importing
committed tables, not regenerating. Our side already has what verification
needs: the `1.60.1.71542` SQLite export and the v2 world layer for NPC ids.
For the one Era-side check (`ForeverQuests`, SkillUp `TEACH_BUILD`) the Era export
held locally is `1.15.9.71313` (`docs/evidence/CLASSIC-ERA-EXPORT.md`), not the `1.15.9.70003`
build that check used; that check is the only unverified external side.

---

## 6. Toolchain + effort to consume

- **Format read:** each `Data/*.lua` is loadable with
  `loadfile(path)(nil, ns)` under LuaJIT (already installed at
  `/usr/bin/luajit`) or parsed by a tiny Lua-table reader in Python. I loaded
  all 21 files in one command; no Lua addon runtime or WoW client needed.
  Tables are plain arrays/maps; mixed key types occur only in a few rows
  (e.g. ClassSpells rows with `needs`/`races`, map keys are stringified IDs).
- **Size to import:** SkillUp Key datasets ≈1.1 MB raw Lua → a few MB JSON
  and <1 MB in SQLite for the tables worth taking; Tweaks ≈0.33 MB; Legacy
  ≈0.56 MB (Explore is 0.33 MB of coordinate lists). Total data is tiny
  (excluding MCaNGOS sources); no sidecar binary/service needed.
- **Effort:** a one-off importer script (Python stdlib + sqlite3, or LuaJIT
  dump + Python) per addon; generator source is readable and documents every
  derivation. Re-running the upstream generators is optional and heavier
  (wago downloads, CMaNGOS dumps ~hundreds of MB for classic-db); we should
  import committed data and record the pin, not rebuild upstream.
- **Fits our toolkit:** yes — writes a private SQLite annotation DB next to
  the world layer, outside git; no change needed to the client export or the
  query server beyond a join/read API and provenance badge.

---

## 7. Field-level provenance story

**In the artifacts:** provenance is **per table/file**, not per row or per
field. Every generated file's header states the build, date and source DB2s
(and generator name); some headers carry explicit per-row source stats (e.g.
SkillUp `gen_thresholds.py` counters by orange source; `TrainerFees` names the
recipes whose requirement was inferred; `gen_sources.py` lists hand-checked
Forever nodes). There are no row-level source columns, no confidence, no
locale marker (values are enUS-only; localized names live in separate addon
`Locales/`, not Data). Legacy's curated facts are more explicit:
`tools/locations.json` has an `evidence` string per curated criterion/quest
fact, and `Legacy.lua` separates `zones` (client-derived coordinates) from the
curated pins that overrode geography; that is the only file-level check
trail.

**What we must add:** a wrapper table in our private annotation DB with
columns along these lines: `dataset`, `kind`, `id`, `key`, `value_json`,
`source_repo`, `source_commit`, `source_path`, `source_build`,
`source_date`, `derivation` (`extracted_client` | `derived_client` |
`derived_from_skillup` | `server_classicdb` | `wiki_fact` | `hand_curated`),
`confidence`, `retrieved_at`, and (for SkillUp thresholds) `orange_source`
(`client` | `placeholder` | `derived_pattern` | `shifted` | `dropped`).
Under Notthott's rules: missing = no row in client export; empty = row exists
with blank value; an annotation never turns `missing` into a client value.
The page should render e.g. "Skill-up: 225–240 (source: SkillUp Forever
@feecf5e, derived from 1.60.1.71542; orange derived — see note)" and keep
the client-tier-0 oracle unaffected. Any disagreement between annotation and
client is shown side-by-side with both provenances, never silently replaced.

---

## 8. Risks

- **Bus factor 1 + 3-month-old repos.** Single author accounts for ~96% of
  commits, with bots and automation doing the rest. If maintenance stops, data
  freezes at 71542; our import pin makes that a re-check trigger, not a break.
  The automated daily refresh and generated-data gates lower the risk of
  silently bad data while it is maintained.
- **Licence overlap and mixed inputs.** Generated files are GPL-3.0-or-later
  as part of the addon; no separate data licence exists. Several tables embed
  CMaNGOS classic-db (GPL-3.0, **1.12 server data**, 2026-09 pins that
  predate recent Forever changes) or LibPeriodicTable (LGPL-2.1) or Warcraft
  Wiki (CC BY-SA 4.0 facts). Attribution must name each input and pin; do not
  copy generator code without accepting GPL-3.0-or-later for it. Underlying
  names/descriptions from client DB2 remain Blizzard's game data — same
  display-only caveat as the rest of the site; no bulk data in git.
- **Derived vs extracted is table-dependent and sometimes row-dependent.**
  SkillUp thresholds' yellow/grey are exact client extracts, but **orange is
  almost entirely derived** (722 rows where both client Min and orange are the
  placeholder 1, 5 rows where orange > 1 equals client MinSkillLineRank, 1,796
  rows where orange > 1 is derived from the pattern requirement/shift, 1
  dropped row at 1).
  Tweaks ClassSpells spells/skill lines are client-verified, but fees/levels
  come from CMaNGOS 1.12. Treating the whole table as "client fact" would be
  wrong; source per field (or per row) is required.
- **CMaNGOS classic-db is Classic 1.12, not Forever.** Trainer fees, trainer
  sets, drop chances, limited stock, vendor sellers and class trainer fees are
  server-side facts the Forever client does not ship; SkillUp already had to
  patch them with hand waivers (`FOREVER_NODES`, `SEEN_REQUIREMENTS`,
  `TRAINER_REQUIREMENTS`, `FOREVER_TRAINER_CAPS_REMOVED`, issue #107/#722/#1148)
  — evidence that these tables need Forever-specific re-checks whenever used
  for decisions. Label them "Classic/CMaNGOS-derived, Forever-adjusted" and
  keep confidence low; never use them to contradict a client value.
- **Build/hotfix boundary.** Our export applies `DBCache` hotfixes; the
  generators pin wago build-only CSVs. We measured the effect (2 hotfix tool
  items → 667 tool lists differ; a third item is a stale pattern row not a
  hotfix). Any future diff of our import vs our export must use the same
  build-only vs hotfix discipline as the world-layer validation.
- **Hand-curated tables drift.** `ZoneLevels` (40 Wiki rows), `DungeonEntrances`
  (`ZONES` map), Legacy `locations.json` (54 facts) and SkillUp's node/retired
  lists are hand-maintained; they are validator-checked against the pinned
  build when generated, but a build bump can change IDs without changing the
  script. Record the source build with each row and re-run the generator's
  assertions at import time.
- **Stale copies/duplication.** Tweaks' `RecipeScout*` is an older SkillUp
  copy (278 recipes behind, one stale pattern row); ForeverDB already ingests
  Legacy Forever at this exact commit (`legacy d495526` in its
  `meta.sourceList`, per `docs/evidence/DEEP-SPIKE-FOREVERDB-ADDON.md`) — importing Legacy
  directly as well would duplicate a merged DB we may already consume.
- **Blizzard text/name caveat.** Recipe/spell/area names and descriptions in
  these files are Blizzard client strings; our existing display policy (no
  bulk export, no asset pack, provenance-first, public-display caveat) applies
  unchanged. Do not treat the GPL on the addon as granting rights in Blizzard
  text.

---

## 9. Verdict per dataset

Scale: **consume as annotation layer** (worth importing into the private
annotation DB for pages, with provenance and labels); **reference** (useful
to read / derive selectively, not a primary import); **ignore** (duplicate,
trivial client derivation, stale, or UI-only).

### SkillUp Forever

| Dataset | Verdict | Why / Forever-specific re-check |
|---|---|---|
| `Thresholds` (2,524 rows) | **Consume as annotation layer** — highest value | Only clean, build-pinned profession skill-up band source found; yellow/grey 100% vs our export. Re-check per build: orange is derived on 1,796/2,524 rows (client MinSkillLineRank > 1 agrees on only 5; 722 are the joint placeholder 1; 1 dropped); keep `orange_source` and never present derived orange as client. Attribution GPL-3.0-or-later; the client-derived values remain Blizzard game data. |
| `Trainer` fees / trainer sets / ranks / rank quests | **Consume as annotation layer (labelled server-derived)** | Fills a real gap: profession trainer NPC sets and fees are absent from client/QuestieDB. But fees/requirements are CMaNGOS classic-db 1.12 + SkillUp Forever adjustments; needs Forever-specific re-check (in-game confirmation), low confidence, display as annotation. 216/216 trainer NPC IDs exist in our world layer; 4/439 fee rows refer to recipes with no `SpellName`/`RecipeData` — skip or flag. |
| `Recipes` (RecipeData, scrolls, gear, buffs, rank books) | **Reference** (re-derive client fields from export) | Reagents/skillLine/outputs are exact client joins we can build from `SpellReagents`/`ItemSparse`/`SpellEffect`; the unique bits are `RecipeScrolls`/`RankBooks`/`BuffItems` annotations. Re-check whenever a build moves; 9 threshold spells omitted (no recipe row). |
| `Vendor` prices / pattern sides | **Reference** (prices are client-derived; sides CMaNGOS) | Prices 261/261 match `ItemSparse` and are trivial to derive; pattern sellers need CMaNGOS `npc_vendor` — only worth it if vendor pages are carded. |
| `Tools` (935 recipes) | **Ignore** (derive ourselves if needed) | Pure client derivation; the useful finding is the 2-hotfix-item divergence, not the table. |
| `Sources` (drops, vet stocks, nodes, trainers) | **Reference only** | Mostly CMaNGOS 1.12 loot/vendor data + two hand-checked Forever nodes; would need Forever re-check before any drop-chance UI; low priority vs skill-up/trainer data. |

### Tweaks Forever

| Dataset | Verdict | Why / Forever-specific re-check |
|---|---|---|
| `ClassSpells` (class trainers: 1,202 spells, 222 NPCs) | **Consume as annotation layer** | Fills a gap (no client trainer lists; neither QuestieDB nor AtlasLoot records class trainers). Spell IDs/skill lines 100% match our export; trainer NPC IDs 222/222 in world layer. Fees/levels/`needs` are CMaNGOS classic-db 2026-09-22 — label and re-check on Forever patches; 21 skill-rank-gated + 46 absent spells excluded. |
| `ZoneLevels` (42 rows) | **Consume as annotation layer** | Small, high-value for zone pages/maps; 2 Forever zones are client-derived and exact; 40 original ranges are Warcraft Wiki facts (CC BY-SA 4.0 attribution, facts only) because the client has no range. Re-check Forever-owned zones on new builds and new zones; mark originals "curated (Warcraft Wiki)" not client. |
| `DungeonEntrances` (35 instances / 25 pins / 22 maps) | **Consume as annotation layer** | 25/25 client projection matches; the curated zone choice (`ZONES`) is the value-add over a raw `Map.Corpse` projection. Re-check on builds adding/changing instances (corpse points shift); generator fails if a curated zone disappears. Also covers the group-finder "at the dungeon" need. |
| `PetFamilies` (19 families, 1,324 ranks) | **Reference** (client extract) | Exact client derivation; useful for hunter pet pages if carded, no annotation needed. |
| `RecipeScoutRecipes` / `RecipeScoutPatterns` | **Ignore** | Stale duplicate of SkillUp at 2026-12-15 (278 recipes behind); 1 pattern row misses a reputation requirement present in 1.60.1.71542 (`23787`/`19442`). Consume SkillUp HEAD instead. |
| `ForeverQuests` (1,910 ids) | **Ignore** | Pure `QuestV2` 71542 minus Era 70003; Era side not verifiable locally and subtraction is a heuristic. We can derive/check ourselves if a "Forever-added quests" flag is needed. |
| `Overlays` (84 arts) | **Ignore** | Pure client `WorldMapOverlay` join, derivable from our export; only for map rendering, not a page annotation. |
| `CampBenefits` (10 rows) | **Ignore** | Pure client Spell/SpellEffect extraction. |
| `DungeonMapArt` (25) | **Ignore** | Client UI texture paths at older build 70790; not a dataset (UI art). |

### Legacy Forever

| Dataset | Verdict | Why / Forever-specific re-check |
|---|---|---|
| `Legacy.lua` (challenges, criteria locations, completion, feeds, instance areas) | **Reference → consume only if building Legacy pages, via ForeverDB first** | Unique: Legacy lives in the world layer no client table holds; 609/609 achievement+criteria IDs, 44/44 UiMaps, 572 area names and 130 reward/92 feed achievements all verify against 1.60.1.71542. **But ForeverDB addon already ingests Legacy Forever at this exact commit (`legacy d495526`)** — do not import twice; use ForeverDB's `legacy`/`lcrit`/`explore` tables if that merge is adopted, or import `Legacy.lua` directly if not. 20/609 entries unpinned; curated `locations.json` facts are build-tied and must be re-checked on build changes. |
| `Explore.lua` (44 zones, 569 areas, 616 rings, 17,984 points) | **Reference; consume as outline annotation only if zone/exploration maps are carded** | Only source of exploration-area outlines; keys match Legacy areas 569/569. Terrain pin is **1.60.1.71346** (one behind 71542) — re-pin/re-generate at the current build before treating geometry as current. |
| `ShadingMasks.lua` (44 zones, 569 masks) | **Ignore** | UI mask atlas generated from Explore; no independent facts. |

**Cross-cutting recommendation.** Do not import the cluster wholesale. Take
the **five annotation layers** — SkillUp `Thresholds`, SkillUp `Trainer`
(labelled server-derived), Tweaks `ClassSpells` (labelled server-derived fees),
Tweaks `ZoneLevels`, Tweaks `DungeonEntrances` — into the private annotation
DB with per-row provenance and the exact commit/build pins above; use Legacy
through ForeverDB (or import `Legacy.lua` only when Legacy pages are carded);
treat the rest as reference. This is the minimum set that adds facts our client
export and world layer do not contain, and all five have rows verified against
`1.60.1.71542`.

---

## 10. Out of scope

- SPF (`shortest-path-forever`) and Adventure Guide Forever (already
  `t_730fafaf`); Forge and Polestar `forever-db`; Forge/Polestar code.
- The addons' Lua runtime, UI, screenshots, locales, changelogs, release
  processes, CurseForge pages (CurseForge download counts were not re-measured
  here; the landscape's "45.0K downloads" figure is not re-verified).
- Re-running upstream generators, fetching wago/CMaNGOS dumps, changing the
  client export, or generating map art.
- Any code change, import script, schema, API or page — this spike only
  recommends.
- Blizzard client data redistribution, art assets, icon extraction.

## 11. Open decisions (for an owner)

1. **Legacy path:** consume Legacy/Explore through the ForeverDB addon artifact
   (already includes `legacy d495526`) or import Legacy Forever directly? If
   ForeverDB is not adopted, is `Legacy.lua` in scope for a Legacy page?
2. **Server-derived facts:** do we display CMaNGOS-derived trainer fees,
   required skills, class-trainer fees/levels and drop chances at all (with a
   "server-classic/forever-adjusted, not client" label), or keep them out until
   an in-game confirmation exists? SkillUp's own model treats them as
   inference (`TrainerInferred`, `SEEN_REQUIREMENTS`).
3. **Derived orange thresholds:** show SkillUp's computed orange (with a
   derived-source label) or only the 5 rows where a real `orange > 1` equals
   client `MinSkillLineRank` (plus the 722 placeholder-1 rows)?
   (Recommendation: show derived with label; keep `orange_source`.)
4. **Warcraft Wiki attribution format** for the 40 zone ranges under CC BY-SA
   4.0 (facts-only) and whether annotation rows may live in git at all versus
   the private SQLite (current rule: no bulk data in git).
5. **Terrain lag:** accept `Explore.lua` at 71346 for a first proof, or require
   re-pinning to 71542 before any exploration-outline import?
6. **Annotation licence/notice wording** in `THIRD_PARTY-NOTICES.md` for
   GPL-3.0-or-later tables + CMaNGOS GPL-3.0 + LibPeriodicTable LGPL-2.1 +
   Warcraft Wiki CC BY-SA 4.0, and whether to record a per-dataset confidence
   scale in the annotation schema.

## 12. Smallest first slice (one card)

**Card: import SkillUp `Thresholds.lua` at `feecf5e` into the private
annotation DB and surface skill-up bands on recipe/profession pages.**

- Source pin: `cjber/skillup-forever@feecf5ed6a482a13654ef7246588465832d4ce9a`,
  `Data/Thresholds.lua` sha256 `dc230d43…c0d21d4`, build `1.60.1.71542`
  (`SOURCE_DATE 2026-12-21`), licence GPL-3.0-or-later + Blizzard client
  caveat.
- Deliverable: one private SQLite table keyed by recipe spell ID
  (`spell_id`, `orange`, `yellow`, `green`, `grey`, `orange_source`,
  `source_commit`, `source_build`, `retrieved_at`); an importer (Python
  stdlib + sqlite3) that loads the Lua file via LuaJIT; a validator asserting
  2,524 rows, `yellow/grey` equal to our 1.60.1.71542 `SkillLineAbility` for
  all 2,524, `green = floor((yellow+grey)/2)`, and reporting the 7 missing
  `SpellName`s; a read-only page/API field with a provenance badge and a
  "derived orange" note where `orange_source != client`; no client-layer
  override and no data committed to git.
- Exit check: validator output must show 2,524/2,524 yellow+grey matches and
  2,524/2,524 green; any future build change re-runs the validator and
  surfaces diffs before updating the annotation.

Next cards after this proof, in order: Tweaks `DungeonEntrances` (25 projection
matches, 22 map pins); Tweaks `ZoneLevels` (42 rows, attribute 40 Wiki rows);
SkillUp `Trainer` + Tweaks `ClassSpells` together as server-derived trainer
annotations (label + confidence); Legacy `Legacy.lua` only if Legacy pages are
carded and ForeverDB is not the chosen path.

---

## Appendix A — `Data/` file inventory and sha256 (2026-12-22 pins)

**SkillUp Forever @ `feecf5ed6a482a13654ef7246588465832d4ce9a`**

| File | Bytes | sha256 |
|---|---:|---|
| `Credits.lua` | 15,735 | `37b70e404882e0136a8926a93616093452f5344fefa4e39ab576c331bf6e5864` |
| `Recipes.lua` | 781,698 | `db9d4cf559dac1250a155fbdd233fa7191e2cc36317a9b89a0a95e81e01fb054` |
| `Sources.lua` | 56,331 | `a25c920ad22fc207017e2e254241f78106f3e0cb0c447c2050fef6dd26bd83ad` |
| `Thresholds.lua` | 151,803 | `dc230d431df67c52c93f2ab01da487c03db7dfb6a754e36d36d383233c0d21d4` |
| `Tools.lua` | 68,799 | `8d43985c9e63db4793985e8100cffd0551fa7b6e155cd8144067899c305583a3` |
| `Trainer.lua` | 26,870 | `f358c3d8e6d93abdf037458516cf76e492d5911ea6fab42c5f190344d36d2cb0` |
| `Vendor.lua` | 15,428 | `7297ed8f91db2ae911d8a836ee9c5520dc2177e48b5b938ad39d7bb9be0a0ce4` |

**Tweaks Forever @ `109698d4c5ecee59986edc5d12827778ea29ffdb`**

| File | Bytes | sha256 |
|---|---:|---|
| `CampBenefits.lua` | 8,239 | `507855658d7da0a97c5d82bf20ca5bf2c34e62b65e9d4c4d0d1a0e55997c7399` |
| `ClassSpells.lua` | 69,382 | `470b039e1c97294b74c1ba5b478a80e48737968574aa3fe33ef52c36eb9ce9ec` |
| `Credits.lua` | 2,149 | `d8b58dc97941939c43d667d1bee7cec9b8d5c476bf65607dddbe4b2386377160` |
| `DungeonEntrances.lua` | 7,207 | `382f53efe4fb6faf0b02303c9375f9d36d27ec434f80a3b6390562f1b052d76e` |
| `DungeonMapArt.lua` | 10,193 | `4a6d215ae735ba5ae4428aaa5eb8782f62d35746289f01e8be5bf834e72bd147` |
| `ForeverQuests.lua` | 32,689 | `a45668143ebe1148b56e8fa352939e784efa2f9cd1b2eab1c435ed2cb6f6acde` |
| `Overlays.lua` | 36,014 | `4dff8a50f98b3ec8b273f66b0b8afaa5179434983e898191d453981862a62725` |
| `RecipeScoutPatterns.lua` | 89,542 | `ff7c26a0709ccc9a9714359e5f7eab61555345cd40ca522b2d5fa4d193919854` |
| `RecipeScoutRecipes.lua` | 76,681 | `4af83d0c2e8a88d100504c7685fb1f2d06538969650b2b190972ef0645e75cb0` |
| `ZoneLevels.lua` | 2,070 | `f34c748d1efe57c9c7082b923ba6d9b06ea2961f62fe4a7777272b4de46f5c95` |

**Legacy Forever @ `d495526d20baaca1245e9b2036e1b453cc37e7c4`**

| File | Bytes | sha256 |
|---|---:|---|
| `Credits.lua` | 1,799 | `776f964c7701119f147acd995f5c588b4ee19259810557cfe9955d7eee53c099` |
| `Explore.lua` | 325,749 | `4e0189f83600b7e470458dae5f346e78d5232f2df33804555ead8e0f8541b502` |
| `Legacy.lua` | 164,691 | `b17996f05d349f30b5efb004e27a9ed1b725bb519308d14c92f1aa629d187a1c` |
| `ShadingMasks.lua` | 65,311 | `66a8cd20d017a1b27b9e1dc36c87b994968d6155b652763425da554ea6a1e7ad` |

## Appendix B — URLs and commands seen 2026-12-22

- Repos and metadata: <https://github.com/cjber/skillup-forever>,
  <https://github.com/cjber/tweaks-forever>,
  <https://github.com/cjber/legacy-forever>; API endpoints
  `https://api.github.com/repos/cjber/<repo>` and
  `/repos/cjber/<repo>/{contributors,releases}`, `/repos/cmangos/classic-db/commits/<sha>`,
  `/repos/cmangos/tbc-db/commits/<sha>`,
  `/repos/doadin/libperiodictable-3-1/commits/<sha>` (all 2026-12-22).
- Build catalogue: <https://wago.tools/api/builds> (`wowf` newest
  1.60.1.71542 created 2026-12-18 00:58:07; `wow_classic_beta` newest
  1.60.2.71567 created 2026-12-19 00:47:04; `wow_classic_era` newest
  1.15.9.71313 created 2026-12-05 01:31:05).
- Sources cited in the addon files: `https://wago.tools/db2/<Table>/csv?build=1.60.1.71542`;
  <https://warcraft.wiki.gg/wiki/Zones_by_level_(original)>;
  <https://warcraft.wiki.gg/wiki/Demonsage>;
  <https://warcraft.wiki.gg/wiki/Heavy_Thorium_Ore>;
  <https://nether.wowhead.com/forever/tooltip/object/566779>;
  <https://nether.wowhead.com/forever/tooltip/object/566786>;
  <https://github.com/cmangos/classic-db> (22b51464, ec4f596);
  <https://github.com/cmangos/tbc-db> (479882c);
  <https://github.com/doadin/libperiodictable-3-1> (130c6a9);
  <https://github.com/fitzforge/polestar> (`forever-db` only as reference pin).
- Verification artifacts (scratch, not committed):
  `/home/ian/.hermes/profiles/fry/cache/scratch/cjber/` — `lua_to_json.lua`,
  `verify.py`, `verify_out.json`, `json/{skillup,tweaks,legacy}-forever/*.json`.
  Local baselines: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`
  (`_meta`: source local, DBCache applied, exported 2026-12-22T01:34:11Z),
  `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite`.
