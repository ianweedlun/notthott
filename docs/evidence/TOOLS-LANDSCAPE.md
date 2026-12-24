# Tools landscape: WoW/Forever data toolkits and datasets

**Task:** `t_08d0546f` — stage 1 landscape spike (inventory + shortlist).
**Date accessed:** 2026-12-22 (UTC). Every URL below was opened or queried on this date.
**Scope:** research only. No code, no data vendored, `PLAN.md` untouched.
**Deliverable:** this file only (stage 2 deep spikes are separate cards the orchestrator cuts).

## 1. Method and inclusion criteria

### Method

- **GitHub metadata** was read from the GitHub REST API on 2026-12-22: org/user repo listings for
  `Polestar-Guides`, `fitzforge`, `wowemulation-dev`, `wowdev`, `Questie`, `cmangos`, `vmangos`,
  `shagu`, `cjber`; repo search for `forever-db in:name,description`, `forge-gamedata`,
  `polestar wow forever`, `wow.export`, `WDBXEditor`, `libwow`, `EG-Link wow`,
  `Forever Leveling BiS`; and individual repo endpoints for the rest. Stars, `pushed_at`,
  default branch, archived flag and the API's licence field are recorded as seen on that date.
- **Licences** were verified from the repository's own `LICENSE` / `LICENSE.md` / `LICENSE-DATA.txt`
  file (or the GitHub API licence field when no licence file is committed) — not from memory.
  Where no licence file was found, the row says so.
- **READMEs / docs** were fetched raw at the default branch on 2026-12-22, plus:
  `wago.tools` current-versions table, `wow.tools` notice, `wowdev.wiki` main page,
  `foreverdb.net` home page, and two CurseForge addon pages.
- **Local truth** (baseline for "what we already have"): `PLAN.md` (§2–§5, §15),
  `docs/evidence/WORLD-LAYER-SPIKE.md`, `THIRD_PARTY-NOTICES.md`, `THIRD_PARTY-NOTICES.md`,
  `PLAN.md` commit `822917e` (tools research plan), stage-2 cards
  `t_69dfe8f9` (cascette-rs) and `t_730fafaf` (Polestar/SPF questing guidance).
- **Queries are recorded in prose above**; all counts, dates and licence strings in the tables below
  come from the fetched payloads. External text was treated as data, not instructions.

### What we care about (inclusion / scoring criteria)

1. **Era and format fit for WoW: Forever `1.60.1.71542`.** The live client is modern CASC + DB2
   (WDC) + BLTE, with `DBCache.bin` hotfixes and `ut`/WDB caches. Anything 1.12/MPQ-only, or
   WotLK 3.3.5a DBC, is a divergence that counts against fit even if the tool is famous.
   A dataset pinned to a *different 1.60.x build* is usable only with the pin shown (`1.60.1.69893`
   QuestieDB, `1.60.1.71346` Polestar `forever-db`, `1.60.1.71542` EG Link — exactly our build).
2. **Licence and AGPL-3.0 compatibility.** Our code licence is AGPL-3.0 (owner decision,
   `PLAN.md` §9). MIT / Apache-2.0 / BSD-3 / GPL-3.0(-or-later) code can be used in an AGPL-3.0
   project with attribution; GPL-2.0-**only** cannot; CC BY 4.0 data needs attribution; CC BY-SA 4.0
   has share-alike obligations on derivatives; "all rights reserved"/no-licence material cannot be
   vendored. BLIZZARD-DERIVED TEXT remains Blizzard's regardless of a community repo's licence
   (same factual caveat as `PLAN.md` §7 — recorded once, not re-argued).
3. **Liveness.** A project is "alive" only with a date: `pushed_at` and/or latest release seen
   2026-12-22. No date, no "alive" claim.
4. **Extract-vs-derive.** Does it give *extracted* client rows (auditable to a build) or *derived/
   merged/recorded* values (needs provenance and confidence)? Notthott prefers extracted-for-oracle,
   derived-for-annotation, and never silent mixing (`PLAN.md` §5).
5. **Provenance quality.** Can a value be traced to a build, locale, source and retrieval time?
   Field-level provenance is a Notthott requirement.
6. **Toolchain / effort.** Does it need Rust/C#/Windows GUI, closed data, keys, or a game install?
7. **What we already have, so we do not duplicate it:** `forever-db` v0.2.0 extraction
   (1,161 tables, 1,980,985 base rows; local hotfix export 8.87 s, 2,007,670 rows, 172,532
   `_hotfixes`), the QuestieDB `data/Forever` world-layer import (private sqlite:
   4,244 quests / 10,119 NPCs / 6,645 objects / 14,889 items / 4,803 relations; pinned
   `1.60.1.69893`), and the existing deep spike `t_730fafaf` for Polestar/SPF questing guidance.

## 2. Full inventory

Activity column format: `★N · pushed YYYY-MM-DD` (GitHub API, 2026-12-22), plus latest release when one
exists. "Era fit" is against `1.60.1.71542` unless stated.

### A. Toolkits and pipelines

| Name | URL | Licence | Formats / era fit | Activity (seen) | What it does | What it could give Notthott | Cost / risk |
| --- | --- | --- | --- | --- | --- | --- | --- |
| **cascette-rs** | https://github.com/wowemulation-dev/cascette-rs | Apache-2.0 (API; README badges Apache-2.0 + MIT) | NGDP/TACT/CDN + local CASC (IDX/KMT/archives), BLTE; WASM-compatible. **No DB2 decode.** Modern products incl. `wowf`. | ★24 · pushed 2026-12-19 · release v0.3.0 (2026-12-19) | Rust crates for NGDP/CASC binary formats, CDN client with failover, key management, caches, install/verify/repair, Ribbit server. | Build listing/watching from product version manifest; CDN download backend; local CASC reader. Not DB2. | Rust 1.98+ badge; "full installs against a live CDN are manual verification"; already has stage-2 card `t_69dfe8f9`. |
| **cascette-py** | https://github.com/wowemulation-dev/cascette-py | Apache-2.0 | Same NGDP/CASC domain in Python | ★9 · pushed 2026-12-19 | Python prototyping environment for NGDP/CASC analysis/verification. | Quick Python probes of CDN/build manifests without Rust. | Younger than cascette-rs; check parity with our exporter. |
| **warcraft-rs** | https://github.com/wowemulation-dev/warcraft-rs | Apache-2.0 (API; README badges Apache-2.0 + MIT) | MPQ, DBC, BLP, M2, WMO, ADT/WDT/WDL; **1.12.1–5.4.8 only** | ★75 · pushed 2026-12-22 · release v0.8.0 (2026-11-30) | Unified Rust CLI/library for WoW file formats, "1.12.1 through 5.4.8". | Possibly BLP→PNG or map/terrain later; **not** CASC or DB2 → poor fit for 1.60.1. | Era divergence; no CASC/DB2; would duplicate nothing we need now. |
| **Polestar Forge (Rust workspace)** | https://github.com/Polestar-Guides/polestar (`rust/`, `docs/FORGE.md`) | GPL-3.0-only (repo `LICENSE`; workspace `Cargo.toml`; Rust ≥ 1.87) | Local CASC (`forge-gamedata`: `casc.rs`, `blte.rs`, `db2.rs` WDC3/4/5, `dbd.rs`, `csv.rs`), `DBCache.bin` hotfixes, WDB caches, `wago.tools` CSVs; runtime WoWDBDefs. | ★443 (repo) · pushed 2026-12-22 · repo release v0.5.1 (2026-12-21) | `forge` CLI + 18 crates: `forge-gamedata` (client storage/tables), `forge-data` (KB/merge), `forge-world`, `forge-sim`, `forge-nav`, guide writer/judge, WASM build. | A second extraction path to cross-check `forever-db` v0.2.0: hotfix rows vs DB2, WDB cache export, table CSV, file-by-FileDataID, install completeness check. | GPL-3.0-only code under AGPL-3.0 project is compatible with attribution; needs WoWDBDefs checkout + client install; large workspace; Polestar/SPF questing angle is already `t_730fafaf`. |
| **Polestar `forever-db/` package** | https://github.com/Polestar-Guides/polestar/tree/next/forever-db | GPL-3.0 (database: `LICENSE`) + CC BY 4.0 (own layer: `LICENSE-CC-BY-4.0.txt`) | JSONL + JSON Schema 2020-12 + `datapackage.json` + `index.json`; `clientBuild 1.60.1.71346` (one build behind our 71542) | repo ★443 · pushed 2026-12-22 · package version `2026.12.1` | Open merged quest DB: 6,065 quest; 6,053 quest_start; 5,990 quest_end; 6,114 quest_objective; 4,684 quest_prereq; 6,058 quest_reward; 15,310 npc; 10,917 object; 99,745 spawn; 26,039 item; 38,105 item_source; 59 ui_map; 3,290 mechanic; 2,345 step; 0 note. Sources credited in `NOTICE.md` (EG Link, CMaNGOS, VMaNGOS via pfQuest, Factoruide, ForeverTDB, QuestieDB, pfQuest, client tables). | World/annotation layer with *coverage counters*, schema, hashes and a corrections ledger; candidate successor/augment to raw QuestieDB import. | Build pin 71346 vs 71542; GPL-3.0 data + Blizzard text caveat; files at repo root (not separate repo) — dodge the 663MB `forever-db-<v>.zip`/sqlite release if pinning. |
| **wow-listfile** | https://github.com/wowdev/wow-listfile | **No LICENSE file** in repo contents (GitHub API: none) | FileDataID → filename CSV; modern listfiles (community + verified) | ★221 · pushed 2026-12-21 | Community/verified filename listfiles for CASC FileDataIDs. | Maps FileDataIDs (e.g. non-DB2 client files, icons, `gametables`) to names for our extractor/icon sidecar. | Licence unclear for redistribution; listfile names are heuristic post-8.2; use as reference, don't vendor. |
| **WoWDBDefs** | https://github.com/wowdev/WoWDBDefs | Data **CC BY-SA 4.0**, code **BSD-3-Clause** (`LICENSE.md`) | DBD column/type definitions; `QuestV2.dbd` lists `1.60.1.69876` … `1.60.1.71542` and `1.60.2.71347`, `1.60.2.71567` (verified 2026-12-22) | ★349 · pushed 2026-12-19 | Machine-readable DB2 definitions + C#/Python parsers; manifest of table hashes/FileDataIDs. | The canonical table/column names/types behind any DB2 decoder; source of truth for build 71542 layouts and for finding definitions missing in our export (`SpellCastTimes` PTR `no_definition`). | CC BY-SA share-alike applies to derivative definition files; it is a schema source, not data. |
| **TACTSharp** | https://github.com/wowdev/TACTSharp | MIT | NGDP/TACT C# library | ★13 · pushed 2026-12-16 | C# TACT/NGDP library (wowdev org). | Cross-check / C# alternative to cascette-rs. | .NET toolchain; no DB2 focus. |
| **DBCD** | https://github.com/wowdev/DBCD | MIT | DBC/DB2 reader (C#) using DBD | ★60 · pushed 2026-12-16 | C# library for reading DBC/DB2 files. | Reference decoder logic; test oracle for our DB2 parsing. | C#; no extraction pipeline. |
| **CascLib** | https://github.com/ladislav-zezula/CascLib | MIT | Read-only CASC storage reader (modern WoW) | ★513 · pushed 2026-12-11 | Open-source CASC storage implementation, C/C++. | Battle-tested local CASC reader (also wrapped by `pyCASCLib` / pywowlib); fallback if cascette-rs/Forge fail on local `Data/`. | C library; still leaves DB2 decoding to us/DBD. |
| **StormLib** | https://github.com/ladislav-zezula/StormLib | MIT | MPQ archives only | ★674 · pushed 2026-11-18 | MPQ archive library. | None for 1.60.1 CASC. | Era mismatch (pre-CASC clients). |
| **wow.export** | https://github.com/Kruithne/wow.export | MIT | Client + CDN export, DB2 viewer, M2/WMO/BLP/maps/sound; "Retail and Classic" | ★618 · pushed 2026-11-06 | Electron desktop export toolkit (source repo; downloads from kruithne.net). | Manual exploration of models/maps/textures/DB2 by a human; not a pipeline. | GUI app; large JS codebase; Forever product support not verified; not suitable as a data backend. |
| **pywowlib** | https://github.com/wowdev/pywowlib | MIT | M2/WMO/ADT/BLP/MPQ; CASC via `pyCASCLib` (read-only); DBC/DB2 table says read/write "planned"; support chart from 3.3.5a to 9.0 | ★50 · pushed 2026-07-05 | Python library for reading/writing WoW formats. | Python CASC access via `pyCASCLib`; older WotLK-era formats. | No 1.60/Modern DB2 support shown; DBC/DB2 planned; low relevance. |
| **pyCASCLib** | https://github.com/wowdev/pyCASCLib | MIT | Cython bindings to CascLib | ★7 · pushed 2026-07-05 | Python bindings for CascLib. | A Python-only local CASC reader if needed. | Cython build; CascLib wrapper only, no DB2. |
| **WDBXEditor** | https://github.com/WowDevTools/WDBXEditor | **None** (GitHub API licence: none) | C# DBC/DB2 editor; last known work 2024 | ★294 · pushed 2024-05-29 | Communal editor for Blizzard client DB files. | Manual DB2 inspection/editing by a human. | **No licence → cannot vendor**; stale; Windows/.NET GUI. |
| **rilua** | https://github.com/wowemulation-dev/rilua | Apache-2.0 | Rust port of Lua 5.1.1 as in WoW client | ★49 · pushed 2026-12-16 | Zero-dependency Rust Lua 5.1.1. | Faster/robust Lua table parsing for QuestieDB/pfQuest/forever-db Lua exports. | We already parse with a stdlib Lua parser; marginal speed/robustness gain. |
| **TACTKeys** | https://github.com/wowdev/TACTKeys | None (GitHub API: none) | TACT encryption keys list | ★29 · pushed 2026-12-10 | Auto-synced list of TACT keys. | Only relevant if we fetch encrypted CDN files without a local install. | Licence none; key distribution is a sensitive area; we already extract from local install. |

### B. Datasets / sources for a world or annotation layer

| Name | URL | Licence | Formats / era fit | Activity (seen) | What it does | What it could give Notthott | Cost / risk |
| --- | --- | --- | --- | --- | --- | --- | --- |
| **EG Link output: WoW Forever** | https://github.com/JIVESCORP/eg-link-output-wowf | **CC BY 4.0** (`LICENSE`; `data/index.json` says same) | JSON per product/build/dataset; `wowf` **`1.60.1.71542`** = our exact build; 27 datasets at that build | ★5 · pushed 2026-12-22 (daily job; data `lastCollectedOn` per dataset) | Efficient Games' compiled data from the game and players' EG Link addon caches: `quests.enUS` (5,378), `quest_scan` (6,557), `hotfixes.enUS` (27,748), `item_hotfixes.enUS` (10,740), `creature_details.enUS` (6,398), `object_details.enUS` (6,212), `creatures` (2,058), `quest_prerequisites` (1,450), `flights` (518), `talent_scan.enUS` (3,929), `tooltip_scan.enUS` (1,863), `texts.enUS` (427), `quests` text/objectives/rewards, `trainers`/`vendors`/`loot`/`encounters`/`character_stats`/`game_rules`, etc. `data/index.json` carries counts + `lastCollectedOn` per build. | The most complete **build-matched** Forever text/quest/hotfix layer we've seen: fills what our client export lacks (quest text, objective text, hotfix rows, NPC/object details) with a clear CC BY 4.0 attribution. | Player-recorded (crowd-sourced) and server-answer data, not a client extract → confidence/provenance per row must stay visible; daily replacement → pin commit/date; CC BY attribution required; Blizzard text caveat. |
| **ForeverDB addon merged DB (`foreverfraddons/forever-db`)** | https://github.com/foreverfraddons/forever-db | `LICENSE-DATA.txt`: merged data **GPL-3.0**; Drop Tables part **CC BY-SA 4.0**; source components listed (QuestieDB GPL-3.0, VMaNGOS GPL-2.0+, cMaNGOS GPL-3.0, AllTheThings MIT, LegacyForever GPL-3.0+, Shortest Path Forever GPL-3.0+, pfQuest MIT, Drop Tables CC BY-SA 4.0) | Lua addon slices + `forever.json.gz` release; `manifest.json` build 2026-12-22 with 60+ tables (item 32,349; npc 15,113; obj 12,563; drop 11,334; iinfo 19,470; iprice 17,618; idis 12,112; qg 5,734; qe 6,105; qflag 4,991; qrep 3,670; crit 3,413; …) | ★1 · pushed 2026-12-22 (twice-daily builds; CurseForge project 1807282) | "Hive" merge of Forever client tables + QuestieDB Forever + AllTheThings + VMaNGOS/cMaNGOS/pfQuest + LegacyForever + SPF + Drop Tables + player recordings (combed/reviewed), with `fixes.json`, report/coverage, and an API addon. | A pre-merged, provenance-carrying (per-source) world layer covering far more tables than QuestieDB (loot sources, flight times, trainers, prices, crit/legacy, recipes) and a ready-made `src` source-of-truth column. | GPL-3.0 merged + CC BY-SA 4.0 component; 1★/new project, maintainer single point; recordings quality depends on combing; CurseForge addon packaging (Lua) not a clean dataset API; compare against Polestar `forever-db` carefully. |
| **QuestieDB** | https://github.com/Questie/QuestieDB | **NOASSERTION / disclaimer:** historic corpus "all rights reserved"; GPLv3 consent list covers 7 named contributors + post-2026-10-21 (see `LICENSE.md` and `THIRD_PARTY-NOTICES.md`) | Lua tables, `data/Forever` (quests/npcs/objects/items) + `src/corrections/Forever`; target `1.60.1.69893` | ★30 · pushed 2026-12-22 · release v1.1.16 (2026-12-22) | Forever quest DB + corrections + trace layers; imported already into our private world sqlite (4,244/10,119/6,645/14,889; 4,803 relations). | Already in hand as raw tables; **corrections** (v2 card `t_cd658307`) and future refreshes are its remaining value. | Licence caveat unchanged (do not redistribute); raw import misses generated delta-base/objective text; build 69893 vs 71542. |
| **Questie addon** | https://github.com/Questie/Questie | Same `LICENSE.md` family (NOASSERTION on API; historic contributors) | Lua addon for Classic flavors | ★1,194 · pushed 2026-12-22 | The quest helper addon (map pins, tracker, tooltips). | UI patterns and data corrections upstream of QuestieDB; not a data layer itself. | Licence uncertainty; addon code irrelevant to a website. |
| **QuestieTrace** | https://github.com/Questie/QuestieTrace | NOASSERTION (same project) | Records Classic sessions (Classic Era, TBC, Wrath, Cata, MoP; README does **not** list Forever) | ★15 · pushed 2026-12-22 | Records API returns/events to disk for replay/debug; PII filtered. | Concept for trace-derived corrections; not usable on Forever as documented. | Era not supported per README; no Forever mention. |
| **pfQuest** | https://github.com/shagu/pfQuest | MIT (`LICENSE`) | Vanilla 1.12 / TBC 2.4.3; data from VMaNGOS/CMaNGOS | ★265 · pushed 2025-08-25 | Questhelper/database addon. | 1.12/2.4.3 data only → rejected in `PLAN.md` §15 (would mix builds). | Era mismatch; already rejected; last activity 2025. |
| **VMaNGOS core** | https://github.com/vmangos/core | GPL-2.0 | 1.12.1 server world DB | ★985 · pushed 2026-12-17 | Classic server core + world database. | Very accurate 1.12 drops/vendors/quests/spawns as a *gap-fill only* source (Polestar/forever-db do this). | Era divergence (1.12); GPL-2.0-only code (data merged under GPL-3.0 elsewhere); not Forever. |
| **CMaNGOS classic-db** | https://github.com/cmangos/classic-db | GPL-3.0 (README; `COPYRIGHT.md` notes non-GPL copyrighted materials) | 1.12.1/1.12.2/1.12.3 content DB (SQL) | ★212 · pushed 2026-12-16 | Content database (creatures, quests, objects, loot, spawns). | 1.12 gap-fill source (already consumed via Polestar/forever-db); not Forever. | Era divergence; SQL schema tied to mangos-classic; GPL + Blizzard-content caveats. |
| **CMaNGOS mangos-classic** | https://github.com/cmangos/mangos-classic | GPL-2.0 | 1.12 server core | ★1,106 · pushed 2026-12-22 | Server emulation core. | None directly for a reference site (data lives in classic-db). | Era divergence; server code. |
| **Shortest Path Forever** | https://github.com/cjber/shortest-path-forever | GPL-3.0 (`LICENSE`) | Forever addon (Interface 16001; live `_forever_` / beta `_classic_beta_`) | ★17 · pushed 2026-12-22 · release `v1.60.1-beta.1` (2026-12-16); CurseForge page seen 2026-12-22 | Travel network: walks, flights + times, boats/zeppelins/timetables, lifts, tram, portals, dungeon entrances, trainers/services; needs QuestieDB; ticked ~exact data source for Polestar `forever-db` travel layer. | Travel times/network and trainer/instance locations for map/travel features; data embedded in Lua. | **Already covered by `t_730fafaf`** (do not duplicate); GPL-3.0; addon Lua format. |
| **Adventure Guide Forever** | https://github.com/cjber/adventure-guide-forever | GPL-3.0 | Forever addon; depends on QuestieDB; uses Shortest Path Forever | ★2 · pushed 2026-12-22; CurseForge 1711538 | Zone story/journeys/dungeon quest routing built on QuestieDB + SPF. | Curated zone-story/chapter ordering and journey definitions as an annotation layer. | Mostly derived from QuestieDB/SPF; no independent dataset; questing-guidance angle is `t_730fafaf`. |
| **Tweaks Forever** | https://github.com/cjber/tweaks-forever | GPL-3.0 | Forever addon; data generators in `tools/Data` from wago.tools, CMaNGOS classic-db, Warcraft Wiki | ★2 · pushed 2026-12-22; CurseForge "45.0K downloads, Dec 18 2026" | QoL addon; exposes `TweaksForever.API` with class trainer spells, trainers, dungeon entrances, junk marks, zone ranges, XP rate, rare alert, best quest reward; "Show nearby recipes" reads SkillUp. | Small, clean datasets: zone level ranges (from Warcraft Wiki), dungeon entrances, trainers, junk marks, class trainer spells, XP rate; shipped `Data/` Lua. | GPL-3.0; Lua/UI-coupled; datasets are small and partly derived; need extraction from addon. |
| **SkillUp Forever** | https://github.com/cjber/skillup-forever | GPL-3.0 | Forever addon (Interface 16001); Classic profession numbers + Forever recipes | ★4 · pushed 2026-12-22; CurseForge 1705762 | Profession levelling: skill-up chances, colour thresholds, costs, trainer visits, skill books/rank quests, shopping lists, crafted gear, buffs; catalogue read by Tweaks. | Profession/recipe/skill-up dataset with a documented route model (`docs/route.md`); supports profession/recipe pages. | GPL-3.0; derived "Classic numbers" need a Forever check; addon Lua data. |
| **Legacy Forever** | https://github.com/cjber/legacy-forever | GPL-3.0 | Forever addon (Interface 16001) | ★3 · pushed 2026-12-22 | Cleaned/curated Legacy challenges, exploration area outlines, criterion locations on the map. | Legacy lives in the world layer no client table holds. | GPL-3.0; small; addon Lua; tied to Legacy system UI. |
| **ForeverCore** | https://github.com/cjber/forever-core | GPL-3.0 | Forever addon library (Interface 16001) | ★1 · pushed 2026-12-22 | Shared addon library (tracker column, report window, logs, tabs, debug capture). | None — no dataset; only useful if we build a Forever addon. | Not a data source. |
| **Forever Leveling BiS (Timearc)** | https://www.curseforge.com/wow/addons/forever-leveling-bis · mirrors: https://github.com/andi-74/forever-leveling-bis (GPL-3.0), https://github.com/thunder426/ForeverLevelingBiS-API | Upstream CurseForge page shows **no licence**; mirror is GPL-3.0; API repo README-only (no licence) | Forever addon; stat weights/item scores per class/spec/level; API v8 | CurseForge page shows 1.19.0 (seen 2026-12-22); mirror pushed 2026-12-22; API repo pushed 2026-12-21 | Best-in-slot gear while levelling: quest/dungeon/craft/BoE/vendor/PvP items ranked per slot; `ForeverLevelingBiS_API` exposes gains/scores to other addons. | Could back a leveling-gear recommendation layer / "best item for slot" UI. | Derived recommendations, not facts; upstream licence unverified; data embedded in addon Lua; needs class/spec model; lower value than world data now. |
| **AllTheThings** | https://github.com/ATTWoWAddon/AllTheThings | MIT | Retail + Classic + **Forever** database inside the addon; Forever client tables via wago.tools exports | ★192 · pushed 2026-12-22 | Collection/account completion tracker; hand-curated Forever quests + client tables. | A curated Forever quest/vendor/drop layer (listed as a source in both `forever-db` packages); potential alternative source for client-table CSVs from wago.tools. | Huge addon; data embedded in Lua; MIT covers code/data per repo; Forever subset is not a standalone package. |
| **Drop Tables** | https://github.com/valcheffnet/DropTables | GitHub API: NOASSERTION; its own data stated as **CC BY-SA 4.0** by Polestar's `rust/NOTICE.md` and `forever-db/LICENSE-DATA.txt` | WoW Forever drop-addon data (player counts) | ★3 · pushed 2026-12-22 | Records drops from kills, shows drop chance; shares counts. | Crowd-sourced Forever drop rates (with sample sizes) for loot tables. | CC BY-SA share-alike; small/young; player-recorded, needs sample-size display; already a source in both merged DBs. |
| **OpenMap (mirror)** | https://github.com/fitzforge/wowforever-openmap | GitHub API: NOASSERTION; description says MIT (upstream jiforever, mirror) | Forever world-map addon files | ★7 · pushed 2026-10-16 | Seamless world map UI for Forever (mirror of jiforever's OpenMap v0.4.0-beta). | Map UI/asset patterns; not an annotation dataset. | Licence muddled (API NOASSERTION); stale-ish; UI addon. |
| **ForeverDB.net** | https://foreverdb.net/ | **No licence/API found** (page seen 2026-12-22; proprietary-style site) | Web reference for Forever: homepage claims 24,294 items, 32,248 spells, sets, guides, maps, logs, rankings, datamine news | Live 2026-12-22; news mentions build `1.60.1.71346` hotfixes | Full-featured fan database/armory/log site. | Competitive intelligence and a manual oracle; possible datamine news leads. | No reuse terms found; no API documented → assume all rights reserved; do not scrape. |
| **wago.tools** | https://wago.tools/ | Site (no repo/licence found on page seen 2026-12-22) | Current-build matrix + DB2 browser/CSV exports; shows `wowf` (`_forever_`) **1.60.1.71542** (found 2026-12-18) and `wow_classic_beta` 1.60.2.71567 (found 2026-12-19) | Live 2026-12-22 | Build/version listing and web DB2 exports. | Authoritative live/PTR build listing for the watcher; CSV table exports (used by Polestar/forever-db/tweaks) for tables/defs. | Site terms/API not verified; CSV export is one table at a time; no bulk dataset licence stated; treat as reference/tool. |
| **wow.tools** | https://www.wow.tools/ | Site (retired) | — | Notice: box retired **May 2025** | Former build/DB2 site; points to wow.tools.local offline or wago.tools. | Nothing live; wow.tools.local may hold offline tooling. | Dead site; don't plan around it. |
| **wowdev.wiki** | https://wowdev.wiki/ | Wiki (no single licence found on main page; docs are community-written) | Format documentation: CASC, BLTE, DB2 (WDC), DBC, WDB/ADB, hotfix docs | Live 2026-12-22 | Client-internals wiki; notes much content based on WotLK 3.3.5a / WoD 6.0.1. | Reference when implementing/verifying CASC/DB2/hotfix parsers; not a dataset. | No licence verified; docs can trail the newest format. |
| **Warcraft Wiki** | https://warcraft.wiki.gg/ | Wiki content licence **not verified in this pass** (site standard is CC BY-SA; footer was not in the extracted text) | 353,959 pages (homepage seen 2026-12-22); lore/quest/zone text, not structured data | Live 2026-12-22 | Community encyclopedia; used by Tweaks for zone level ranges. | Manual oracle for names/levels/quest text; human-curated zone level lists. | Unstructured prose; wiki licence (likely CC BY-SA) must be confirmed before reuse; not an API-first dataset. |
| **Wowhead** | https://www.wowhead.com/ | All rights reserved / ToS prohibits scraping (recorded in `PLAN.md` §7 research and `forever-db` README's own "not scraped" note) | Web pages + UI | — | Reference database | Manual validation oracle only (already used for expected rows in `VALIDATION-RUN-01.md`). | No bulk reuse; no scraping; cite only. |
| **AoWoW-style DB viewers** (e.g. https://github.com/mangostools/aowow, https://github.com/Sarjuuk/aowow) | both GitHub URLs | mangostools/aowow: NOASSERTION; Sarjuuk/aowow: none (API) | 1.12 / 2.4.3 / 3.3.5a server DB web viewers | mangostools ★26 pushed 2026-11-27; Sarjuuk ★233 pushed 2026-12-21 | PHP web front-ends for MaNGOS/TrinityCore databases. | UI patterns for a Wowhead-like site; no Forever data. | Era/data mismatch (1.12/2.4.3/3.3.5a); licence unclear. |
| **wowsims/forever** (adjacent, out of scope) | mentioned in `/home/ian/wow-kb/community-resources.md` (build 1.60.1.71542, commit 784897e, built 2026-12-19) | Not re-verified this pass | DPS simulation engine | 2026-12-19 (per prior KB note) | Forever WoWSims | Simulation/stat calibration later; not a data layer. | Out of scope for this card; leave to sim work. |

**Count:** 44 entries examined (17 toolkits/pipelines + 27 datasets/sites), every one included even
when rejected. `wowsims/forever` is listed as adjacent/out-of-scope; the rest are in scope or
explicitly rejected.

## 3. Shortlist for deep spikes (ranked by expected value to Notthott)

Ranked by how directly each closes a gap we can see in `PLAN.md` / `PAGES.md`
(missing quest text/objectives, hotfix/era mismatches, build watching, DB2 definitions),
not by fame. One stage-2 card each; slugs are the proposed filenames.

### 1. Polestar `forever-db` data package — `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`

**Why promising.** It is the only Forever dataset we have found that ships a clean JSONL
schema, JSON Schemas, `datapackage.json` with per-file sha256/licence, an `index.json` with
coverage counters, a changelog and a corrections ledger — all versioned in a repository with
6,065 quests, 15,310 NPCs, 10,917 objects, 99,745 spawns, 26,039 items, 38,105 item-source rows,
3,290 mechanics and 2,345 steps (package `2026.12.1`, `clientBuild 1.60.1.71346`). Our current
world layer is raw QuestieDB `data/Forever`: 4,244 quests / 10,119 NPCs / 6,645 objects /
14,889 items at `1.60.1.69893`, with 592 quests missing objective text and no typed objectives or
rewards. Even if we keep QuestieDB as the base, this package is a candidate second layer, a
replacement, and a schema/coverage benchmark. It also tells us how Polestar normalises
EG Link + CMaNGOS + VMaNGOS + ForeverTDB + QuestieDB + pfQuest. **Not the same question as
`t_730fafaf`** (that card covers Polestar/SPF questing-guidance sources): this spike is
specifically the data package's tables, licences, pin and import cost.
**Concrete question.** Can `forever-db` replace or augment our QuestieDB world layer for a
1.60.1.71542 site — exactly which tables/fields/joins would our quest/NPC/object pages gain, what
does the GPL-3.0 database vs CC BY 4.0 own layer split mean for redistribution, and what breaks at
the 71346→71542 pin gap?
**Out of scope here:** Forge's routing/simulator, the Polestar addon UI, and SPF travel data
(already `t_730fafaf`).

### 2. EG Link output (`eg-link-output-wowf`) — `docs/evidence/DEEP-SPIKE-EG-LINK.md`

**Why promising.** It is **built for our exact client build** (`wowf` `1.60.1.71542`, 27 datasets;
`data/index.json` lists per-dataset `lastCollectedOn`), and it has the fields our client export
does not: `quests.enUS` (5,378 records with text/levels/objectives/rewards), `quest_scan` (6,557),
`hotfixes.enUS` (27,748), `item_hotfixes.enUS` (10,740), `creature_details.enUS` (6,398),
`object_details.enUS` (6,212), `quest_prerequisites` (1,450), `flights` (518), `talent_scan.enUS`
(3,929), `tooltip_scan.enUS` (1,863), `texts.enUS` (427), `game_rules`, `durability`,
`character_stats`, `trainers`/`vendors`/`loot`/`encounters`. It is CC BY 4.0 with an explicit
attribution string. That is a direct path to quest text/objectives/rewards and hotfix-aware fields
at the pinned build — the exact gap `PLAN.md` §3 called out ("`QuestV2` is only 6,635 ID/flags
rows, not quest text/objectives").
**Concrete question.** Per dataset: is the data a server-answer/cache recording or a client extract,
how reproducible/verifiable is it against our client export at 71542, what is its field-level
provenance and stability, and which of our missing-field gaps (`objective_text`, quest description,
hotfixes, NPC/object text, drops) does it actually fill with acceptable confidence under
CC BY 4.0?
**Caution:** crowd-recorded content is an annotation layer, never an oracle; do not silently
replace client-derived rows.

### 3. ForeverDB addon merged DB (`foreverfraddons/forever-db`) — `docs/evidence/DEEP-SPIKE-FOREVERDB-ADDON.md`

**Why promising.** It is the broadest merged Forever database found — 60+ tables including
loot (`drop` 11,334), item info/display/price (`iinfo` 19,470; `iprice` 17,618; `idis` 12,112),
quest flags/givers/enders/rewards, creatures/objects, flight times, trainers, Legacy, crit,
professions (`qrep`, `nrep`, `kxp`…). It documents every source and licence in `LICENSE-DATA.txt`,
comb separate recordings in `comb.json`, has a `fixes.json` correction ledger, a `REPORT.md`
disagreement report, and builds twice daily (last build 2026-12-22). It is also the project behind
the CurseForge **ForeverDB** addon (project 1807282), so it is a different thing from the
`foreverdb.net` site.
**Concrete question.** Is this merged dataset usable as a second world/annotation layer or a
reference for gap-filling — what is its release artifact (`forever.json.gz`), how clean is the
`src` provenance per field, and do the GPL-3.0 merge + CC BY-SA 4.0 Drop Tables component impose
obligations we can accept (and how does it differ from Polestar `forever-db`)?
**Caution:** 1★ new project; single maintainer; merged licence is GPL-3.0 while components are
mixed; recordings are player-supplied.

### 4. Forge the tool (Polestar Rust workspace) — `DEEP-SPIKE-FORGE-TOOL.md`

**Why promising.** `forge-gamedata` is a from-public-docs implementation that reads the local
client's CASC (`casc.rs`, `blte.rs`), DB2 (`db2.rs`, WDC3/4/5), runtime WoWDBDefs (`dbd.rs`) and
`DBCache.bin` hotfix rows (`forge gamedata hotfix --table … --db2`), plus WDB caches
(`forge gamedata cache`) and arbitrary client files by FileDataID. It is a plausible second
extraction path / cross-check for our `forever-db` v0.2.0 path (which still lacks per-table
skipped/change reports and had 595 skipped rows after hotfixes), and could feed a "current build"
check. GPL-3.0-only code can be combined with our AGPL-3.0 with attribution.
**Concrete question.** Can `forge-gamedata` (or its binaries/crates) read our `1.60.1.71542` local
install and produce table CSVs/hotfix rows/WDB cache dumps that match or improve on
`forever-db` v0.2.0, with what exact licence/attribution cost and build effort (Rust 1.87, WoWDBDefs
checkout, client install)?
**Note:** `t_730fafaf` already covers the Polestar/SPF questing-guidance angle — do **not**
duplicate it; this spike asks only the toolkit/extraction question.

### 5. cascette-rs (stage-2 card `t_69dfe8f9` already exists) — `docs/evidence/DEEP-SPIKE-CASCETTE-RS.md`

**Why promising.** It is the most complete open NGDP/CASC implementation in Rust, Apache-2.0,
actively released (v0.3.0, 2026-12-19) and WASM-compatible. It targets the CDN side rather than
DB2 decoding, which is exactly what a build watcher needs (list `wowf` versions from the product
version manifest) and what the CDN export path could use. The existing card `t_69dfe8f9` already
asks the full question (crates, keys, local CASC/DBCache, concrete uses), so the orchestrator
should **release/retain that card rather than cut a duplicate**.
**Concrete question (as on `t_69dfe8f9`).** What can it list/fetch from the CDN without keys, can
it read the local `Data/` + `DBCache.bin`, and does it beat or complement our current
`forever-db` extraction and the future build watcher? (If the landscape ranks it below others, the
gated card's own body says to say so and stop.)

### 6. WoWDBDefs — `docs/evidence/DEEP-SPIKE-WOWDBDEFS.md`

**Why promising.** It is the canonical source of DB2 column names and versions, and its
`definitions/*.dbd` explicitly include `1.60.1.69876 … 1.60.1.71542` and
`1.60.2.71347/71567` (seen 2026-12-22 in `QuestV2.dbd`). Our export has 1,161 tables and
known definition gaps (`SpellCastTimes` `no_definition` in the PTR diff). Knowing exactly how
many of our tables have a 71542 definition, how DBD types map to our SQLite columns, and what
the CC BY-SA 4.0 data / BSD-3 code split means for shipping a schema, is a small, high-leverage
spike.
**Concrete question.** For build `1.60.1.71542`, which of our 1,161 tables (and which columns) are
covered by WoWDBDefs DBDs, where are the gaps/mismatches (including localized strings, packed
fields, relationships), and can our toolkit consume DBDs for column metadata and validation under
CC BY-SA 4.0?
**Cost note:** CC BY-SA share-alike on derivative definition data; keep DBD files as data with
attribution, don't relicense them as AGPL.

### 7. cjber addon data cluster (SkillUp / Tweaks / Legacy Forever) — `docs/evidence/DEEP-SPIKE-CJBER-ADDON-DATA.md`

**Why promising.** These are actively maintained GPL-3.0(-or-later) Forever addons whose `Data/`
tables cover gaps our world layer lacks: professions (SkillUp: recipes, colour thresholds,
skill-up model, trainer/rank routes), zone level ranges, trainers, dungeon entrances, junk marks,
XP rate, class trainer spells (Tweaks API), and Legacy challenge/criterion locations (Legacy
Forever). They are small, recent (all pushed 2026-12-22), and their licences are clean. SPF and
Adventure Guide Forever sit in the same cluster but their questing/guidance angle is already
`t_730fafaf` — this spike covers only the non-guidance datasets.
**Concrete question.** What exactly is in each `Data/` directory (fields/counts/build pin), how
was it generated (wago.tools, CMaNGOS, Warcraft Wiki, CMaNGOS classic-db), what is derived vs
extracted, and which tables are worth importing as an annotation layer for profession/trainer/
dungeon/zone pages (and which would need a Forever-specific re-check)?

## 4. Explicit not-worth-a-spike list (with reasons)

| Name | Why not a deep spike |
| --- | --- |
| **pfQuest** | Rejected in `PLAN.md` §15: 1.12/TBC data only, builds-mixing rule. MIT code does not cover its VMaNGOS/CMaNGOS-derived data. |
| **VMaNGOS / CMaNGOS classic-db / mangos-classic** | 1.12 server data; useful only as a gap-fill inside Polestar/ForeverDB merges, which we can evaluate via those packages. Not Forever. |
| **StormLib** | MPQ only; Forever is CASC. |
| **warcraft-rs** | MPQ/DBC/BLP/M2/WMO/ADT, explicitly 1.12.1–5.4.8; no CASC/DB2. Famous but wrong era for 1.60.1. |
| **wow.export** | Desktop GUI for asset/model/map extraction, not a scriptable tabular data backend; Forever product support unverified. Useful only as a human tool. |
| **WDBXEditor** | No licence file → cannot vendor; stale (2024-05); Windows GUI. |
| **pywowlib / pyCASCLib** | Older-era priority (3.3.5a+), DB2 read/write "planned"; pyCASCLib is only a wrapper around CascLib. Low value next to cascette-rs/Forge. |
| **wow.tools** | Retired May 2025 (site notice); wow.tools.local exists but is offline tooling we have not evaluated. |
| **ForeverDB.net** | No licence or API found; assume all rights reserved, no scraping. Manual reference only. |
| **Wowhead** | ToS prohibits scraping; used only as a manual oracle in validation runs. |
| **Warcraft Wiki** | Unstructured prose, licence not verified in this pass; not a dataset. Revisit only for a specific field if licence is confirmed. |
| **AoWoW-style viewers** | 1.12/2.4.3/3.3.5a server DB front-ends; no Forever data; unclear licences. |
| **QuestieDB (raw)** | Already imported (private sqlite, verified). Corrections layer is already carded as `t_cd658307`; no new landscape spike needed. |
| **QuestieTrace** | README lists Classic flavors, not Forever; session recorder, not a data layer. |
| **Shortest Path Forever / Adventure Guide Forever** | Questing-guidance/travel angle is the existing `t_730fafaf` deep spike; do not duplicate. |
| **OpenMap (mirror)** | Map UI/asset addon; no annotation dataset; licences muddled. |
| **AllTheThings** | Huge collection addon; its Forever client-table data comes from wago.tools and its curated layer is already a credited source inside both merged DBs. Consume via those, not directly. |
| **Drop Tables** | Small CC BY-SA 4.0 player-recorded drop table; already a component of both merged DBs; not worth a standalone spike. |
| **ForeverCore** | Addon library only; no data. |
| **Forever Leveling BiS** | Derived recommendations/stat weights, upstream licence unverified, embedded in addon Lua; lower value than world/quest/profession data. Revisit only if a gear-recommendation page is carded. |
| **TACTKeys / rilua** | Utility components (keys, Lua VM), not data/tool pipelines worth a standalone spike; use opportunistically if a parent spike needs them. |
| **wowsims/forever** | Simulation engine, out of scope for a data landscape; leave to sim/theorycraft work. |

## 5. Deep-spike template questions (answered per option in stage 2)

Each stage-2 card answers these explicitly; "not applicable" is a valid answer only when
explained. Cite URLs and dates seen (as in this file).

1. **What exactly does it give?** Tables/files, fields, row counts actually observed (with the
   commit/build/tag), not the README's claim. What is the licence/attribution/naming metadata in
   the artifact itself? What must be pinned (commit/tag/version/date)?
2. **Licence / attribution / pin.** Exact licence text and path (or "none found"), what it covers
   (code vs data vs own layer), compatibility with our AGPL-3.0 code and with the existing
   QuestieDB notice, required attribution text, whether files can be committed or must stay
   external, and what the pin string is (full commit SHA / release tag / build date).
3. **Era / format fit with `1.60.1.71542`.** Which build the artifact targets; measured
   agreement/conflicts against our local export (counts, matching IDs, sample fields); what the
   difference is (client extract vs server data vs merge vs recording); whether it needs a
   specific client build, locale (we launch enUS), or CASC/DB2 format version.
4. **Liveness.** Last commit/release and date seen (2026-12-22 baseline), recent activity pattern,
   open issues/PRs, maintainer count, bus factor, CI/tests if visible. Never write "alive" without
   a date.
5. **Closed/private data needed?** Does consuming it require keys, a paid/private source, a
   local game install, private navigation maps, or a licence permission from a person? State what
   we already have locally (client install, `DBCache.bin`, export sqlite) vs what is missing.
6. **Toolchain + effort to consume.** Language/runtime, build steps, size (repo, download,
   release asset), time to first useful result, and whether it plugs into the existing
   Python/SQLite toolkit or needs a sidecar binary/service.
7. **Field-level provenance story.** Can each value carry source/build/locale/retrieval
   time/confidence/status? Is provenance per row, per field, per table, or absent? What would we
   have to add ourselves, and how would it render under Notthott's empty-vs-missing rules?
8. **Risks.** Maintenance/abandonment, GPL/AGPL/CC attribution or share-alike obligations,
   "all rights reserved" or unclear-licence components, Blizzard-text caveat, ToS (no scraping),
   build-pin drift (e.g. 71346→71542), data quality (player recordings), privacy/recording
   consent.
9. **Verdict + smallest first step.** One of **consume** (import as a layer), **vendor-code**
   (embed/adapt code under its licence), or **ignore** (with reason), plus the single smallest
   proof step (e.g. "download package at pin, validate JSON Schema, diff 200 IDs against our
   client export, record conflicts") and what evidence would change the verdict.

---

*Method note for stage 2 workers: this file records what was seen on 2026-12-22; re-check dates
and licences on the day of the deep spike and record the new access date. Do not edit this file
or `PLAN.md` from a stage-2 card.*
