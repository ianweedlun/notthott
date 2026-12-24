# SOURCE-LANDSCAPE-2026-12-23 — candidate community / server-core data sources for the client-impossible gaps

**Status:** research report (docs only — this file is the only file written; no code, importer, schema, card, FEATURES/PLAN edit or push).
**Date:** 2026-12-23 (probes run 2026-12-24T02:22–02:55 UTC) · **Task:** `t_cb369ecb` (owner-approved 2026-12-23, "find more sources to trust and vet") · **Author:** fry (discovery scout)
**Base:** `origin/main` `7500b17` (branch `research/source-landscape-t_cb369ecb`).
**Method:** read-only probes — GitHub API (authenticated `gh`) for repo/release/tree/raw-file metadata, `wago.tools` HTTP + `llms.txt` + `robots.txt`, raw `LICENSE`/README/`Defaults.lua` reads, and local read-only inspection of the held `forever.json.gz` artifact, `annot-foreverdb-c739c0ab.sqlite`, and the `wowf-1.60.1.71619.sqlite` / `classicera-1.15.9.71313.sqlite` exports. Every count below was measured this session unless marked *cited*. No archive/DB dump was downloaded; no data file was written into git; no Battle.net login; no Wowhead page text/comments (ToS — never a source).
**Client-capability rule (PLAN.md §19):** this report makes **no new "the client cannot" claims**. Client statements below are export-scope observations on the pinned 1.60.1.71619 SQLite export (or the held 1.15.9.71313 Era export where named); install-wide CASC/DBDefs checks were not run.
**Ranking filter (owner directive, 2026-12-23):** rank by **(1) commit/tag pinnability, (2) active maintenance with known cadence, (3) license, (4) provenance quality**. A static one-off dump ranks below a supported repo dataset even when richer. A source failing the trust bar (license-clean · pinnable · cadence known · provenance stated · independent enough to cross-check · THIRD_PARTY-NOTICES entry feasible) gets an honest reject.

---

## 0. Answer in one paragraph

**The server-core world DBs are the right next source class, and VMaNGOS is the pick.** VMaNGOS's world database is a GPL-2.0, moving-tag release (`db_latest`) whose current asset embeds its commit (`a69907e`) and carries a GitHub sha256; it is rebuilt on every SQL push to `development` and ships both MySQL and **SQLite** dumps (42.5 MB). Its schema provably contains the exact rules/fields the client lacks: `creature_template` with the tameable bit in `static_flags1` (VMaNGOS core `IsTameable()` = `type == BEAST && pet_family != 0 && static_flags1 & 0x10`; a 2024 migration literally adds the missing TAMEABLE bit to two entries), full `pet_levelstats`, `npc_vendor`, `npc_trainer`, and `spell_template`. cMaNGOS classic-db is the near-twin (GPL-3.0, same 1.12 era, same tables, `type_flags & 0x1` rule) — valuable only as a gap/cross-check, not as a second layer by default. TrinityCore and AzerothCore have no vanilla branch (TC master = 12.1.7, 3.3.5a, 4.4.2; AC = WotLK 3.3.5a) → reject. **ForeverDB's own upstream repo is also a substantive source in its own right**: our pinned artifact (commit `c739c0ab`) is 34 imported of **160 data tables**, leaving **126 excluded tables** in the same pinned file that touch SP1 (`petstats` 26), SP2 (`gevent` 99 / `nevent` 342), SP4 (`talent` 432 / `ttab` 27 / `spell` 33,176) and vendor depth (`vend` 3,826 / `fvend` 350 / `nsvc` 3,457); upstream is GPL-3.0 data, built twice daily on Actions, and documents its collection. Crucially, the **`src` per-entity source bitmask is already in our held SQLite** (importer captured `src_mask`/`src_badge` plus `src._names`), contrary to a stale line in HELD-DATA-FEASIBILITY §1.4 — but it is **entity-membership only, never per-field**, so the v1.5 field-provenance revisit trigger is **not** satisfied. In the addon ecosystem, **AllTheThings** is the one strong new dataset (MIT repo, active `[Forever]` commits, weekly per-commit DB releases with sha256 manifests) but its `AllTheThings-DB` repo publishes **no LICENSE** → needs-spike; GatherMate2_Data and HandyNotes_WoWForever/SilverDragon have Forever datasets but also no LICENSE → blocked; InFlight (MIT) is already the upstream of our `ftime` numbers and at the same commit; pfQuest is archived; AtlasLootClassic is stale 1.14.4; the rest publish no dataset or are retail/WotLK-only. wago.tools exposes 23 `wowf` builds incl. `1.60.1.71619` with CSV endpoints explicitly allowed by robots/llms.txt but publishes **no terms/license** → cross-check only. BlizzTrack (build metadata only), AoWoW (no license, WotLK 3.3.5, no dump), and collection/rarity addons (no dataset) → reject. Also measured: the **16 rank-0 talent spell ids absent from 71619 and from foreverdb's `spell` are all present in the held Classic Era 1.15.9.71313 `SpellName`** — a zero-download SP4 lead.

### Summary table (source × domains × verdict)

| Source | Domains | Pin / cadence (observed) | License | Verdict |
| --- | --- | --- | --- | --- |
| **VMaNGOS world DB** | world (npc/quest/object/spawn), pets (tameable + `pet_levelstats`), vendors/trainers, items/stats, spells | `db_latest` @ `a69907e` (2026-12-23); rebuilt on every `.sql` push; asset sha256 in release | GPL-2.0 (core); DB snapshot same repo | **ADOPT** (primary core; selected tables; own layer `world:vmangos`) |
| **cMaNGOS classic-db** | same world tables, 1.12.1/1.12.2/1.12.3 | `latest` @ `1324a15` (2026-12-23); workflow_dispatch release; asset sha256 | GPL-3.0 + `COPYRIGHT.md` (Blizzard content) | **NEEDS-SPIKE** (secondary; only if VMaNGOS gap; otherwise near-duplicate) |
| **TrinityCore** | modern (12.1.7), 3.3.5a, 4.4.2 | active core, no vanilla branch; `TrinityCoreDatabases` last push 2020 | GPL-2.0 | **REJECT** (no 1.12-era DB) |
| **AzerothCore** | WotLK 3.3.5a | active core | GPL-2.0 | **REJECT** (no 1.12-era DB) |
| **foreverdb upstream** (`foreverfraddons/forever-db`) | world + client + recordings annotation; 126 excluded tables; per-entity `src` badge | `v2026.12.22.302` = `c739c0ab` (held); latest `v2026.12.24.315`; twice-daily builds | GPL-3.0 data; components CC BY-SA 4.0 / MIT / GPL-2.0+ | **ADOPT** (refresh pin; targeted excluded tables; expose `src_badge`; not per-field) |
| **wago.tools DB2 CSV** | client DB2 per build (cross-check) | build-tied (23 `wowf` builds: 71619 … 70245); continuous | **no ToS/license** (robots allows `/api/` + `/db2/*/csv`) | **NEEDS-SPIKE** (cross-check only; not a layer) |
| **BlizzTrack** | build/CDN metadata only | API manifests; historical | no terms (404) | **REJECT** (no game data) |
| **AoWoW** (`azerothcore/aowow`, `TrinityCore/aowow`) | 3.3.5 viewer/DB builder; no dumps | active forks; no release | none (404) | **REJECT** (WotLK, no license, no dump, Wowhead-derived engine) |
| **AllTheThings + AllTheThings-DB** | collections, quests, vendors, drops, Forever DB | `AllTheThings` `a75e8062` (2026-12-24); `db-2026-W51` (2026-12-16) weekly per-commit zips + sha256 | repo MIT; **DB repo no LICENSE** | **NEEDS-SPIKE** (data-license gap before import) |
| **GatherMate2_Data** | herb/ore node locations (`forever/` 259 KB + 138 KB) | `v43.0` (2026-12-12); weekly-ish | **none** | **NEEDS-SPIKE** (blocked on license; small) |
| **HandyNotes_WoWForever / SilverDragon** | rares, treasures, flight masters, spirit healers | `v7` (2026-12-08) / `v2026.44` (2026-12-08) | **none** (both) | **REJECT until licensed** (SD copies `sync.files` from HandyNotes) |
| **InFlight** | flight-time constants (`Defaults.lua`) | tag `12.1.005` = `38c6a71` (2026-12-03) | MIT | **ADOPT** (provenance pin; already upstream of `ftime`, no new layer) |
| **Skillet** | recipes (code + `SkillUpForever` plugin) | v5.74 (2026-12-22) | GPL-3.0 (code) | **REJECT as dataset** (no standalone export; cjber layer covers profession tables) |
| **AuctionDB / GlassHouse** | AH prices | active releases | GPL-3.0 / none | **REJECT** (no published aggregate dataset) |
| **AtlasLootClassic** (Hoizame) | loot/vendor/recipe/item-set Lua tables | last push 2024-06-05; v3.2.0 (2023) | GPL-2.0 | **REJECT** (1.14.4 era, stale; core DBs cover vendor/recipe) |
| **pfQuest** | quest/NPC database | **archived** 2025-08-25; MIT | MIT | **REJECT** (archived, not Forever; already in foreverdb lineage) |
| **PetTracker / Talented / RareTracker / MobMap / Carbonite / FlightMap** | — | no publishable dataset / no license / gone | mixed | **REJECT** (no dataset; see §4) |
| **Rarity / RareTracker** | collection/rarity | no dataset (per-user records) | GPL-2.0 / — | **REJECT** (no export) |
| **Competitor sites** (forever.warcraftdb.com, metaforge.app) | mixed | live sites | none stated | **REJECT** (competitor-derived, no license; not a source) |
| **Held Classic Era 1.15.9.71313 export** | spell names (SP4), diff baseline | already held (not a new source) | private client export | **NOTE** — 16/16 missing rank-0 ids present in `SpellName` |

### Top 3 actions

1. **Run the SP1 tameable probe on the pinned VMaNGOS dump.** Pull `db-sqlite-a69907e.zip` (sha256 `aa9e63a6…e053`) into a private dir, verify the digest, and measure `creature_template` where `type = 1 AND family <> 0 AND static_flags1 & 0x10` plus `pet_levelstats` coverage; compare against EG Link's 506 family beasts / 23 families, client `CreatureFamily` 27 rows (19 with `PetFoodMask>0`), and the 13 rare-family overlap held today. AC: one coverage table, no data committed, layer labelled `world:vmangos`.
2. **Close or narrow SP4 without a download.** Read the 16 rank-0 ids from the held `classicera-1.15.9.71313` `SpellName` (all 16 present this session) and then probe VMaNGOS `spell_template` for the same ids; decide whether cross-build names are acceptable labelled `client 1.15.9.71313` vs waiting for a 71619-era source.
3. **Treat the ForeverDB upstream as the next layer refresh, not a new trust problem.** Re-pin from `.302` to current upstream (`.315`) only when a refresh is scheduled; import a named subset of the 126 excluded tables for the open spikes (`gevent`/`nevent` → SP2; `vend`/`fvend`/`nsvc`/`nspell` → vendor/trainer depth; `talent`/`ttab` filtered → SP4 check; `petstats` → SP1), and surface the already-imported `src_badge` as "sources listing this entity" — **not** as field provenance.

---

## 1. Priority question — server-core world DBs

The card asked which core's DB release pins to the Forever era (1.12-like content on a 1.60.1 client), license, access, pin, and drift. Measured:

### 1.1 Core-by-core

| Core | Era fit | Pin + artifact (measured 2026-12-24) | License | Access / cadence | Gap tables in schema | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| **VMaNGOS** (`vmangos/core`, default `development`) | Closest available: "Progressive Vanilla Core aimed at all versions from 1.2 to 1.12"; supports clients 1.12.1.5875, 1.11.2, …, 1.5.1 | Release `db_latest` published **2026-12-23T06:34:28Z**, tag commit `a69907e30d4ebf12b1c7096e3c2e0a2c7a0d5de5`. Assets: `db-a69907e.zip` 30,533,494 B sha256 `5147469c…4d8e4`; **`db-sqlite-a69907e.zip` 42,535,434 B sha256 `aa9e63a61e32afe3021a8af196a707e7db6f437d42bb4300cb4fb924feb1e053`** | GPL-2.0 (core; DB snapshot same repo) | GitHub release; workflow `development-db-dump.yaml` runs on push to `development` touching `**/*.sql`; commits daily (10 latest 2026-12-17…2026-12-23). **`db_latest` is a moving tag** — pin = commit + asset sha256, never tag | `creature_template` (`type`, `family`/`pet_family`, `static_flags1` bit 0x10 TAMEABLE), `pet_levelstats` (`creature_entry`, `level`, `hp/mana/armor/str/agi/sta/inte/spi`), `npc_vendor` + `npc_vendor_template` (`entry,item,maxcount,incrtime`), `npc_trainer` + `npc_trainer_template` (`entry,spell,spellcost,reqskill,reqskillvalue,reqlevel`), `spell_template`, `creature_loot_template`, `gameobject_loot_template`, `quest_template`, `creature`, `gameobject` (all read by upstream `tools/import_base.py` `TABLES`) | **ADOPT** (primary; selected tables only; own layer) |
| **cMaNGOS** (`cmangos/classic-db`, `master`) | 1.12.1 (5875), 1.12.2 (6005), 1.12.3 (6141) | Release `latest` published **2026-12-23T06:04:48Z**, tag tip commit `1324a15657c2c49120c1d8309a9bd6a952de0cb9`. Assets: `classic-all-db.zip` 21,015,216 sha256 `7e515ecd…`; `classic-world-db.zip` 20,544,849 sha256 `65c74969…`; **`classic-sqlite-db.zip` 38,243,150 sha256 `5239ac7c…`**; `classic-db-mysql-server.zip` 332,742,565 sha256 `46c8f950…` | GPL-3.0 (`LICENSE.md`); `COPYRIGHT.md`: Blizzard content is Blizzard's, project claims non-commercial fair use | GitHub release built by `build-release.yml` (**`workflow_dispatch` only — no cron**; comment says external scheduling); repo commits active (2026-12-10…2026-12-22); `Full_DB/ClassicDB_1_12_1_z2815.sql.gz` 12,959,882 B + `Updates/` | Same table family (`creature_template.type_flags` bit 0x1; `Creature.h` `isTameable()` = `CreatureType == BEAST && Family != 0 && HasFlag(TAMEABLE)`; `type_flags` column confirmed by `sql/archive/0.12/2008_10_31_01_mangos_creature_template.sql` rename `flag1 → type_flags`) | **NEEDS-SPIKE** (secondary; near-duplicate — see §1.2) |
| **TrinityCore** (`TrinityCore/TrinityCore`, `master`) | None: master = 12.1.7.71586; branches 3.3.5a.12340 and cata classic 4.4.2.60895 | No vanilla branch; `TrinityCoreDatabases` last push 2020-01-22 (TDB archives) | GPL-2.0 | Active core (pushed 2026-12-23); no 1.12 DB artifact | Would carry WotLK/modern `creature_template`, not 1.12 IDs | **REJECT** (era mismatch) |
| **AzerothCore** (`azerothcore/azerothcore-wotlk`, `master`) | None: WotLK 3.3.5a only | Active core (pushed 2026-12-23); no vanilla DB release; separate `aowow` repo below | GPL-2.0 | active | WotLK schema | **REJECT** (era mismatch) |

**Pin discipline:** both MaNGOS releases use **moving tags** (`db_latest`, `latest`) whose release assets embed the source commit (VMaNGOS `db-a69907e.zip`) or are built at a tagged commit (cMaNGOS `latest` tip `1324a15`). GitHub's release API now reports an asset `digest` (`sha256:…`) for every asset above — record **commit + asset sha256**, not the tag name, as the pin.

### 1.2 Forever-specific drift and what the core DBs add beyond held foreverdb

- **Lineage is already proven by upstream itself.** `forever.json.gz` `meta.sourceList` names `vmangos/core` (`ref 89a0aef`, release `db_latest`, GPL-2.0-or-later) and `cmangos/classic-db` (`ref 9f8848e`, GPL-3.0) as merged sources; `tools/import_base.py` is the MaNGOS dump reader. So vendor stock, trainer joins, loot, NPC/quest names and `petstats` are **not** new content if imported through foreverdb.
- **What is actually new in a direct VMaNGOS layer** (not read by `import_base.py`, which reads only `entry,name,subname,minlevel,maxlevel,rank,lootid,vendortemplateid,faction,npcflags,trainertype,trainerclass,trainerspell,trainertemplateid` from `creature_template`):
  1. **Tameable flags** — `creature_template.type` / `family` / `static_flags1`; core rule `IsTameable() = type == CREATURE_TYPE_BEAST && pet_family != 0 && static_flags1 & CREATURE_STATIC_FLAG_TAMEABLE (0x10)` (`src/game/Objects/CreatureDefines.h` L310–313). Evidence the bit is maintained: `sql/migrations/20240405094032_world.sql` — "Missing CREATURE_STATIC_FLAG_TAMEABLE. UPDATE `creature_template` SET `static_flags1`=(`static_flags1` | 0x00000010) WHERE `entry` IN (11369, 11367)". **No tameable field exists anywhere in held stores today** (client `Creature.CreatureFamily` is 0 on all 190 rows; EG Link has family on 506 beasts only).
  2. **Full `pet_levelstats`** — upstream imports it into `petstats` (artifact has **26 creature keys**, each up to 60 levels); the core dump holds the full table (counts unmeasured this run — probe).
  3. **`spell_template`** — upstream reads it only to name trainer spells with `build <= 5875`; the full table is a candidate for the 16 rank-0 talent ids and other 1.12-era spell names (see §6 SP4).
  4. **Raw `item_template`** — upstream uses it for loot/price; its stat columns (`stat_type*` / `stat_value*`, damage fields) are a candidate cross-check for SP6's 69 `ItemSparse` stat indices (unmeasured).
- **Drift (must be labelled, not hidden):** generic **1.12.1 server truth**, not Forever observation. Forever added/replaced content (Hyjal, new crafts, new items/spells/quests, changing recipes) that a 1.12 DB lacks; conversely a 1.12 DB contains Classic content Forever removed (`qnoclient` 782 quests in the artifact the newest client doesn't know). Item/spell numeric values can differ from the 1.60.1 client. It enters as **its own layer** (`world:vmangos`), cross-checking addon observations (EG Link, cjber, SPF, foreverdb recordings), **never replacing** the client tier 0 or the live-server observation layers. Layer-level provenance only (`source=vmangos core`, commit, asset sha256, target era 1.12.1); no per-field source.
- **Redundancy check:** in the held artifact `src`, VMaNGOS and cMaNGOS cover almost the same entities — item 17,707 vs 17,718, npc 10,381 vs 10,384, obj 9,368 vs 10,743, quest 4,433 vs 4,245. Buying a second GPL layer for near-identical content is not worth it until a measured VMaNGOS-only gap exists → cMaNGOS **needs-spike**, not adopt.
- **Access caution:** the VMaNGOS `db-sqlite` asset is the fastest path (a direct SQLite dump), but it is still a **bulk data download** and must stay in the private data dir (never in git). This report did not download it.

---

## 2. ForeverDB upstream repo (`foreverfraddons/forever-db`) — added candidate

The operator added the upstream repo of the layer we already hold. Surveyed as a source in its own right:

### 2.1 Identity, pin, license, cadence

- Repo `foreverfraddons/forever-db` (created 2026-11-15; pushed 2026-12-24T00:53; default `main`; 397 blobs in the pinned tree). The project behind the CurseForge **ForeverDB** addon (project 1807282), not `foreverdb.net`, not Polestar.
- **Held pin:** commit `c739c0abd6a98f0e31c386e0c980b3390ca6abd8` = tag `v2026.12.22.302`; artifact `forever.json.gz` sha256 `939f51a1…efee`, `meta.hash=0c26da723291724e`, `meta.build=2026-12-22`, target client `1.60.1.71542`; 160 data tables + `meta`/`loc`/`src` (163 top-level keys); importer stored 34.
- **Upstream moved on:** latest tags observed `v2026.12.24.315` = `fad5f783…`, `v2026.12.23.314` = `aa12582c…` (multiple tags per day). Any refresh must pin a new tag/commit + artifact sha, re-run the validation gates.
- **License:** data as a whole **GPL-3.0** (`LICENSE-DATA.txt`, `ForeverDB/LICENSE-GPL.txt`); Drop Tables component **CC BY-SA 4.0**; MIT components (AllTheThings, pfQuest, InFlight); VMaNGOS GPL-2.0-or-later used under GPLv3; cMaNGOS GPL-3.0; QuestieDB GPL-3.0 (historic caveat); Kovarel "used with permission" **excluded by us** (`kovrep` 41). GitHub's license API reports `NOASSERTION` because of the multiple component files — the repo's own `LICENSE-DATA.txt` is the controlling statement. Existing `THIRD_PARTY-NOTICES.md` entry covers the layer and its attribution string; extending the import keeps the same notice feasible.
- **Cadence:** TRUST.md/README: database rebuilt from scratch **twice a day (07:17 and 19:17 UTC)** and whenever new recordings arrive; commits/tags `vYYYY.MM.DD.N` only when `meta.hash` changes; uploads CurseForge and refreshes the `latest` release (`forever.json.gz`, report, slices). `tools/` includes `import_base.py`, `import_addons.py`, `import_spells.py`, `import_client.py`, `merge.py`, `build.py`, `comb.py`, `slice.py`, `sqldump.py`, `luatable.py`, `navmesh/`; `tests/run_tests.py` (261 checks), Lua collector suites; TRUST.md describes review rounds and a December 2026 audit. **Active, documented, pinnable — best-in-class cadence on the board.**

### 2.2 How recordings are collected (trust assessment)

- `ForeverDB_Collector` (hand-written Lua in the same CurseForge package) records game data only (loot counts, skinning, money, vendor rows, NPC services, quest givers/enders/rewards, names/levels/ranks, map spots, flight times); README: "Game data only — never a character or account name, other players, chat or settings." Recording is on by default with a first-login consent prompt and `/dbc off`; install check compares build 1.60.1.
- The sync tool uploads SavedVariables batches to `collected/dbc-<account>-e<batch>.lua`; in-game relay travels under a random collector id, never a name, and duplicates are high-water-marked to one recording.
- Other players' recordings **never enter directly**: `tools/comb.py` checkup every 30 minutes rejects wrong shape/size, impossible values, IDs not in the game and duplicates; unusual values wait for a **second different player**, renames only from maintainer accounts; junk senders blocked. What was kept/held/removed is in `COMB.md` per build. Maintainer's own recordings and Drop Tables (their own checks) go in directly.
- **Assessment:** strong for an annotation layer (consent, curation, second-player rule, published test suite), but it remains **third-party self-reported observation**; layer label should keep "recorded in game; merged with client + server DBs; source not recorded per field". No website scraped except Kovarel with permission (and we exclude Kovarel).

### 2.3 The 126 excluded tables

`annot-foreverdb-c739c0ab.sqlite` has 34 imported data tables + `import_meta`; the same pinned `forever.json.gz` holds **160 data tables**, so **126 are held-but-unimported**. Appendix A lists all 126 with row counts, upstream README descriptions (blank = README has no row) and open-spike tags. Headline clusters:

- **Pets (SP1):** `petstats` 26 (MaNGOS `pet_levelstats`; already described as hunter-pet/warlock-demon stats; not tameable flags).
- **Events (SP2):** `gevent` 99 (event descriptions), `nevent` 342 (NPC → events), `hol` 23 (client holiday duplicate).
- **Talents/spells (SP4):** `talent` 432, `ttab` 27, `spell` 33,176 (client extracts; **`spell` contains none of the 16 rank-0 ids** — measured), `seff` 4,008, `ieff` 9,049, `ctree` 6,799, `crit` 3,413, `ctun` 104, `ctype` 930.
- **Vendor/trainer/service depth (R1):** `vend` 3,826 items → vendor lists (README: capped at 30 vendors/item; up to 18,651 links per feasibility report *cited*), `vendx` 28, `avend` 136, `fvend` 350 food/drink flags, `nsvc` 3,457 service letters from npcflag, `nspell` 3,861 creature spell lists, `train` 3, `tset` 9.
- **World/quest depth:** `npc` 15,113, `obj` 12,563, `quest` 6,356, `qx` 6,147, `qe` 6,105, `qg` 5,734, `qflag` 4,991, `qrw` 4,236, `rew` 3,305, `qgreet` 260, `qsp` 181, `qwk` 145, `qsrc` 64, `qgone` 55, `qreplaced` 17, `qmiss` 32, `qinfo` 411, `qnoclient` 782, `start` 718, `nfac` 7,452, `gofocus` 2,805, `sfocus` 246, `sobj` 436, `sfobj` 137, `sfitem` 18, `gofish` 33 (likely more client/world duplicates than new data).
- **Spawns/maps/terrain:** `spz` 16,548, `spw` 15,878, `spwz` 15,112, `spm` 8,713, `ihz` 977, `zbord` 58, `abord` 833, `agrid` 6, `tgrid` 6, `wmo` 1,081, `zsub` 43, `umap` 60, `umaa` 61, `mside` 59, `idg` 6, `walls` 2, `zcross` 2, `zcrossDel` 1, `zbordEd` 1, `spfar` 67, `resp` 89, `dng` 239, `ind` 502, `treasure` 213, `floors` 0, `ptl` 0, `links` 0.
- **Loot/economy:** `odrop` 3,788, `idrop` 2,766, `world` 3,136, `gold` 3,134, `skin` 60, `kxp` 1,462, `dis` 1, `ahprice` 28, `ahsales` 17, `ahhouse` 28, `fish` 0, `gift` 8.
- **Recipes/crafting:** `slagone` 1,121, `slaold` 4, `deskill` 13, `sobj` 436, `sfitem` 18, `enc` 18, `dstat` 29.
- **Rares (duplicate of separate layer):** `rarenpc` 414, `rare` 5 — `rare-annotation-c739c0ab.sqlite` is already imported/served.
- **Metadata/quality:** `gaps` 172, `nyi` 504, `note` 6, `secret` 0, `sbuild` 1, `kovrep` 41 (excluded by us), `itemx` 0, `osummon` 0, `links` 0.
- **Excluded but valuable next imports:** `gevent`/`nevent` (SP2), `petstats` (SP1), `vendx`/`fvend`/`nsvc`/`nspell` (vendor/service depth), `talent`/`ttab` (SP4 cross-check). (Only the tables named above are proposed for a next import; Appendix A is the complete list of all 126.)

### 2.4 `src` provenance — can per-row attribution be recovered?

- **What upstream says:** README L85: `ForeverDB_Full` has "uncapped drop/vendor/reward lists, every world and map position, and `src` (which source has each entry)"; README L243: "`src` (which sources have each entry, bit k = k-th source)"; `tools/merge.py` L21/127/250 builds it as `out["src"][t][e] = mask` and stores `_names`. So `src` is a **per-entity membership bitmask** — which sources have *an entry* for that item/npc/object/quest — **not** a per-field source.
- **Measured in the held pinned artifact (`forever.json.gz`, sha `939f51a1…`):** `src` keys = `_names`, `item`, `npc`, `obj`, `quest`. `_names` = 12 bits: `0 clientloc, 1 spells, 2 client, 3 questie, 4 att, 5 vmangos, 6 cmangos, 7 pfquest, 8 legacy, 9 spf, 10 terrain, 11 inflight`. Rows carrying a mask: **item 32,349 / npc 15,937 / obj 12,142 / quest 6,432** (every row). Top mask decodes: item 5,843 = `spells+client+questie+att+vmangos+cmangos+pfquest`; 4,975 = `client` only; npc 8,553 = `questie+vmangos+cmangos+pfquest`; 5,147 = `questie` only; obj 5,291 = `questie+vmangos+cmangos+pfquest`; quest 3,388 = `questie+att+vmangos+cmangos+pfquest`. Per-source presence: VMaNGOS item 17,707 / npc 10,381 / obj 9,368 / quest 4,433; cMaNGOS 17,718 / 10,384 / 10,743 / 4,245; ATT 15,142 / 1,784 / 263 / 5,230; questie npc 15,669; pfQuest npc 10,385.
- **Is it imported?** **Yes — contrary to HELD-DATA-FEASIBILITY §1.4 ("not imported").** `toolkit/notthott/annot_foreverdb.py` defines `SRC_ENTITY_KINDS = ("item","npc","obj","quest")`, reads `src._names`, stores `src_names_json` in `import_meta`, and populates `src_mask`, `src_entity`, `src_masks_json`, `src_badge` on every row. Measured on `annot-foreverdb-c739c0ab.sqlite`: `src_badge` non-null on `vp` 615/615, `vlim` 296/296, `drop` 11,334/11,334, `trainer` 506/506, `iprice` 17,618/17,618, `recipe` 990/2,255; blank on `ftime`/`legacy` (keys are not item/npc/obj/quest ids). Sample: `vp` row 10118 → `client,questie,att,vmangos,cmangos,pfquest`; `trainer` 10086 → `questie,vmangos,cmangos,pfquest`; `recipe` 10001 → `spells,client,questie,att,vmangos,cmangos,pfquest`. (Only keys that match an entity id in the four maps get a badge; `recipe` keyed by spell id mostly doesn't.)
- **Does it recover per-row source attribution?** **Partly.** Per-row (entity-level) source *membership* is recoverable — it is already in our SQLite and can be shown as a provenance chip ("sources listing this entity: …") and used to measure agreement/lineage. **Per-field attribution is not recoverable** from the artifact: it cannot say whether the name came from the client, the level from QuestieDB or the spot from a recording. Upstream `merge.py` resolves fields by a fixed priority (REPORT.md: `clientloc, spells, client, questie, att, vmangos, cmangos, pfquest, legacy, spf, terrain, inflight` — "Forever sources win any field they have; otherwise the most common value wins") and `build.py` layers recordings on top; it does not record which source won each field.
- **Recorded revisit trigger (operator):** "If per-row sources are recoverable, that satisfies the recorded revisit trigger for moving annotation facts into oracle synthesis (v1.5, owner-gated)." **Verdict: not satisfied for field-level synthesis** — the evidence supports entity-level source transparency (`src_badge`), not field-level `*_src` provenance in oracle v1.5. A v1.5 move would still need a rule that treats merged values as "annotation layer, source not recorded per field", plus `REPORT.md` conflict counts (e.g. `item.name` 1,769 disagreements, `item.subclass` 1,742, `item.classes` 1,249, `item.reqLevel` 973, `npc.minLv` 642, `npc.maxLv` 629, `quest.minLevel` 290, `npc.name` 33; 231,978 drop rates compared across 2+ sources with 6,776 differing >3×) as confidence evidence rather than per-record attribution.

### 2.5 Verdict

**ADOPT (refresh layer; not new trust):** the upstream is pinned, GPL-3.0-licensed, documented, tested and twice-daily. Recommended next uses: (a) re-pin when a refresh is scheduled and record new tag/commit/artifact sha; (b) import a named subset of the 126 excluded tables (Appendix A) rather than all; (c) surface `src_badge` as entity-level "sources listing this entry" in provenance UI; (d) keep the provenance note "source not recorded per field" and do **not** claim field-level source until upstream changes.

---

## 3. Other candidates

### 3.1 wago.tools per-build DBC extracts — NEEDS-SPIKE (cross-check only)

- **What it holds:** build inventory and DB2/DBC tables per build + CASC files/maps. `/api/builds` (fetched this session) lists **23 `wowf` versions: 1.60.1.71619, 71542, 71427, 71346, 71309, 71139, 71091, 71037, 70959, 70938, 70888, 70862, 70840, 70790, 70755, 70753, 70707, 70685, 70658, 70634, 70630, 70532, 70245**. It is **selective, not complete**: `1.60.1.69977` and `1.60.1.70399` are absent from `wowf`.
- **Access:** `/api/builds`, `/api/builds/{product}/latest`; CSV `https://wago.tools/db2/{table}/csv?build=1.60.1.71619` (probe returned header `ID,Name_lang` and rows; `?build` requires the full dotted version). `llms.txt` documents `/apis/`, `/api/files?format=csv|json`, `/api/casc/{fdid}`, `/api/info/{fdid}`, `/api/maps`. **`robots.txt` explicitly allows `/api/` and `/db2/*/csv`, disallows HTML `/db2` browsing/diff pages**; llms.txt: "AI agents should use API routes and CSV downloads instead of crawling web pages."
- **License/ToS:** `/terms`, `/terms-of-service`, `/legal`, `/privacy`, `/license` all returned no usable terms (404 in probe); site publishes no attribution/license statement. So a **THIRD_PARTY-NOTICES entry is not feasible as-is**; data are Blizzard client exports (same rights status as our own client export).
- **Pinnability/cadence:** build-tied (`version` + build/product/CDN config hashes + detection timestamps); no commit/tag/release; continuous (71619 2026-12-22, 71542 2026-12-18, 71346 2026-12-09).
- **Provenance/conflict:** exact client DBC export, not a Wowhead derivation → ideal independent cross-check of our 71619 SQLite export (same build ⇒ same rows; watch full-table vs filtered/processed semantics). It is not hotfix-aware beyond what the client DBC holds.
- **Verdict: NEEDS-SPIKE** — restrict to an ad-hoc build-matched cross-check (e.g. one table count/hash comparison) and seek terms; never redistribute CSVs; not a layer.

### 3.2 BlizzTrack — REJECT (metadata only)

`/docs` exposes manifest/summary APIs (`/api/summary`, `/api/manifest/{tact}/bgdl|cdns|seqn|versions`); sample `/api/summary` returns seqn/created_at/changes with product/seqn/flags/name/refs only. No game-data endpoints, no auth documented, `/terms` `/privacy` `/license` 404. It is a build/CDN metadata tracker (complements the login-free build-watch recipe), **cannot supply any of the open gaps** → reject as a data source.

### 3.3 AoWoW database dumps — REJECT

`github.com/azerothcore/aowow` and `github.com/TrinityCore/aowow` (default `master`, pushed 2026-12-19 / 2026-12-22) are **database viewers/builders**, not published dumps: trees hold code/setup SQL, no release, no `.sql.gz`/`.zip`/`.db` dump, and **no license** (`license: null` in the GitHub API; raw `LICENSE` 404). README says 3.3.5 build 12340, built from a world DB + client MPQs; one README says "not meant to be used for commercial puposes" [sic], the other credits "the JS-Engine of Wowhead". WotLK era, unlicensed, Wowhead-derived engine → reject.

### 3.4 Collection/rarity addon datasets — REJECT

- **Rarity** (`WowRarity/Rarity`, GPL-2.0): addon code only; local attempt tracking, imports Wowhead statistics, no CSV/JSON/SQL artifact.
- **SilverDragon** (`kemayo/wow-silverdragon`, no license) and **RareTracker** forks: bundled Lua rare lists/scanners, no standalone dataset; SilverDragon's Forever data `sync.files` copies `../HandyNotes_WoWForever` (`constants.lua`, `zones/*`), so it is not an independent source either.
- **Verdict:** no published dataset → reject; the only publishable Forever rare data found is `HandyNotes_WoWForever` (no LICENSE, §4).

### 3.5 Competitor sites — REJECT

`forever.warcraftdb.com`, `metaforge.app/wow-forever` and similar are live competitor databases (search results observed); no published dataset/license, derived from mixed sources. Same class as Wowhead page text → never a source.

### 3.6 Held Classic Era export (note, not a new source)

The already-held `classicera-1.15.9.71313.sqlite` (build 1.15.9.71313) is **not** a new source but changes SP4 options: **all 16** rank-0 talent ids absent from 71619 (`12165, 12300, 12303, 13733, 14911, 16041, 16857, 16952, 17864, 18213, 18220, 18748, 19386, 19491, 20234, 20911`) are present in Era `SpellName` (measured this session; 16/16). The same ids are absent from 71619 `Spell`/`SpellName`/`SpellEffect`/`SpellMisc` and from foreverdb's `spell` (0/16). Cross-build naming is a decision (§9 #7).

---

## 4. Addon ecosystem survey (owner directive, 2026-12-23)

"Look at more addons; SPF and Polestar cover a lot of gaps." The bar is **publishable dataset**, not in-game utility — an addon with no exportable dataset is a reject. Ranking filter applied (pin > active > license > provenance). Probes: GitHub API repo metadata/trees/tags/releases/raw README/defaults; no archives >2 MB downloaded.

### 4.1 New addon candidates

| Addon (repo) | Domains | Dataset availability / path | Pin & cadence | Forever (1.60.1)? | License | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| **AllTheThings** `ATTWoWAddon/AllTheThings` + `AllTheThings-DB` | collections, quests, vendors, drops, item sets, achievements; Forever DB | ATT repo has `db/` modules and `.contrib/.db/forever/.config/.wago/*.1.60.1.71619.csv` (config pins build 71619). `AllTheThings-DB` README: weekly per-commit `db-<oid>-<commit>.zip` + `.sha256` manifest for 8 game versions; release `db-2026-W51` (2026-12-16, assets ≈29.08 MB + checksums, tag `706309c8`) | ATT `master` `a75e8062` 2026-12-24 with `[Forever]` commits daily; DB weekly | **Yes** — explicit `[Forever]` commits and Forever DB build; uses wago CSVs for client tables | repo **MIT** (`LICENSE`, "Copyright (c) 2026 AllTheThings WoW Addon"); **`AllTheThings-DB` has no LICENSE file** | **NEEDS-SPIKE** (strong dataset; confirm data license first) |
| **GatherMate2_Data** `Nevcairiel/GatherMate2_Data` | herb/ore node locations (`forever/HerbalismData.lua` 259,126 B; `forever/MiningData.lua` 137,511 B; Lua `[zone][10-digit coord]=node`) | Dataset published in repo; release `v43.0` 2026-12-12 (1.10 MB zip + `release.json`) | tag `v43.0`=`a4a6effe`; weekly-ish (v41 2026-03, v42 2026-11, v43 2026-12) | **Yes** — dedicated `forever/` dir; README has generic data format | **None** (GitHub license null) | **NEEDS-SPIKE** (blocked on license; small; cross-check `gnode` 152) |
| **HandyNotes_WoWForever** `kemayo/wow-handynotes-forever` (+ **SilverDragon** `kemayo/wow-silverdragon`) | rares, treasures, flight masters, spirit healers, zone pins | Lua `zones/*.lua`, `shared/{flightmaster,spirithealers,travel,dungeonentrances,...}.lua`; release `v7` (2026-12-08, 131 KB); SD `Data/Forever/` and `sync.files` saying "Files copied from ../HandyNotes_WoWForever by bin/syncdata.sh" | tags `v7` 2026-12-08; v6 12-04; v5 11-22; SD v2026.44 12-08 | **Yes** (forever-specific) | **None** (both repos) | **REJECT until licensed** (single upstream; overlaps `rare-annotation` 414; needs license before import) |
| **InFlight** `LudiusMaximus/InFlight` | flight times (Lua `Defaults.lua` built-in times) | `Defaults.lua` in repo; no releases; total repo 839 KB | tag `12.1.005` = `38c6a71`; last push 2026-12-03 — **matches foreverdb sourceList `inflight ref 38c6a71`** | Yes (Classic Era + Forever times per upstream LICENSE-DATA) | **MIT** | **ADOPT** as provenance pin for `ftime` lineage (no new layer; already mirrored) |
| **Skillet** | tradeskill UI + `SkillUpForever` plugin | code-only; recipes come from plugins (AckisRecipeList etc.); no standalone export | v5.74 2026-12-22; active 2026-12-21 | Yes plugin | GPL-3.0 | **REJECT as dataset** (cjber skillup layer already holds profession tables) |
| **AuctionDB** (`GPL-3.0`) + **GlassHouse** (none) | AH prices | no published aggregate; prices in user SavedVariables; no export path | active | Yes ruleset | GPL-3.0 / none | **REJECT** (no dataset) |
| **AtlasLootClassic** `Hoizame/AtlasLootClassic` | loot/vendor price/recipe/item-set Lua tables (`Data/VendorPrice.lua` 38 KB, `Recipe.lua` 136 KB, `Profession.lua` 256 KB, `ItemSet.lua` 175 KB) | embedded Lua in repo, `AtlasLootClassic_Data/`; no standalone export | last push **2024-06-05**; v3.2.0 2023-10-22; TOC 11404 (1.14.4) | **No** (1.14.4 Classic; not 1.12/Forever) | GPL-2.0 | **REJECT** (stale/era mismatch; core DBs cover vendor/recipes) |
| **pfQuest** `shagu/pfQuest` | quest/NPC database | embedded Lua `db/<locale>/...`; repo 121 MB | **archived**, last push 2025-08-25; MIT | No (Era; no Forever) | MIT | **REJECT** (archived; already used via foreverdb lineage) |
| **Atlas / AtlasQuest** (Cabro/Atlas etc.) | 1.12 dungeon/vendor data | Lua, last commits 2018 / unlicensed | stale | 1.12 yes but ancient | none | **REJECT** (unlicensed, stale) |
| **PetTracker** (`Jaliborc/PetTracker` retail; old `PetTracker/PetTracker` 2020, no license) | pet battles/upgrades | none — retail pet battle UI; no tameable dataset | — | No | mixed/none | **REJECT** for SP1 (no tameable dataset) |
| **Talented** (`Lethay/TalentedClassic` etc.) | talent UI | code only; talent data from client DBC | — | No | none | **REJECT** (no data pack) |
| **RareTracker** family | rare tracking | code only / modern content | archived | No | — | **REJECT** (no dataset) |
| **MobMap / Carbonite** | mob/quest DB | no public repo (Tenderfeel/MobMap is FFXIV; Carbonite closed) | — | — | — | **REJECT / N/A** |
| **FlightMap** (`TrangOul/FlightMap`) | flight times `FlightMapTimes.lua` 9 KB, `Defaults.lua` 46 KB | embedded constants; no release | unmaintained since 2023, no license | No | none | **REJECT** (unlicensed/unmaintained; InFlight is the live lineage) |
| **Rarity** | collection/rarity | no dataset | GPL-2.0 | — | GPL-2.0 | **REJECT** (no export) |

### 4.2 Already represented in held stores — upstream status (no re-inventory)

| Held layer | Upstream | Current upstream status (probed) | Does a direct pin add anything? |
| --- | --- | --- | --- |
| `world:questie` (commit `5a68449`) | `Questie/QuestieDB` | release **v1.1.16** 2026-12-22 incl. `QuestieDB-1.1.16-Forever.zip` 8,454,874 B; repo pushed 2026-12-23; GitHub license NOASSERTION (own LICENSE.md caveat already in our notices) | Newer Forever asset exists; re-pin on cadence would refresh world layer — already our pattern |
| `world:polestar` (`data-v2026.12.1`) | `Polestar-Guides/polestar` | app releases `v0.5.1` 2026-12-21 (78.5 MB), v0.5.0.3 12-16; data release `data-v2026.12.1` remains the package pin (2026-12-09); repo pushed 2026-12-24 | Check for a newer `data-v*` tag when re-pinning; app releases are not the data package |
| `world:eglink` (`36695d33`) | `JIVESCORP/eg-link-output-wowf` | pinned in THIRD_PARTY-NOTICES; CC BY 4.0 | — |
| SPF clone (`434a450`) | `cjber/shortest-path-forever` | GPL-3.0; pushed 2026-12-23; no dataset-only release; clone already held | Re-pull commit when re-pinning |
| `annot:cjber` (`feecf5ed`, `109698d4`) | `cjber/skillup-forever`, `cjber/tweaks-forever` | GPL-3.0; pushed 2026-12-24 / 2026-12-23; active | Pinned commits already current within ~1 day |
| `annot:foreverdb-addon` (`c739c0ab`) | `foreverfraddons/forever-db` | §2 above; latest `v2026.12.24.315` | Yes — excluded tables + `src_badge` + refresh |
| `community:foreverdb` rare | same upstream (`rarenpc` 414) | in artifact/excluded | Already represented; no separate pin needed |
| (upstream component) LegacyForever | `cjber/legacy-forever` | GPL-3.0; active 2026-12-23; release v2.5.37 2026-12-16 (11.4 MB zip) | Already in foreverdb; direct pin possible if SP3 needs release-only data |
| (upstream component) Drop Tables | `valcheffnet/DropTables` | data CC BY-SA 4.0; repo NOASSERTION; pushed 2026-12-24; release v0.7.2 2026-11-29 | Already in foreverdb `drop`/`seen`/`gold`; direct pin would be provenance-only |

---

## 5. Trust-bar ranking (owner filter: pin > active > license > provenance)

| Rank | Source | 1. Pinnability | 2. Maintenance / cadence | 3. License | 4. Provenance | Verdict |
| ---: | --- | --- | --- | --- | --- | --- |
| 1 | **VMaNGOS world DB** | commit `a69907e` + asset sha256 (moving tag) | `development` commits daily; dump rebuilt on SQL push | GPL-2.0 | layer-level server truth (1.12.1) | **ADOPT** |
| 2 | **foreverdb upstream** | tag/commit + artifact sha (`c739c0ab`/`939f51a1…`; latest `.315`) | twice daily + on recordings; tagged; tests | GPL-3.0 data (+ component licences) | mixed layer + per-entity `src` badge; no per-field | **ADOPT** |
| 3 | **cMaNGOS classic-db** | tag tip commit `1324a15` + asset sha256 | repo commits active; release `workflow_dispatch` only | GPL-3.0 (+ Blizzard content notice) | layer-level server truth (1.12.x) | **NEEDS-SPIKE** (secondary) |
| 4 | **InFlight** | tag `12.1.005` = `38c6a71` | last push 2026-12-03; occasional | MIT | layer-level built-in times | **ADOPT** (provenance pin only) |
| 5 | **AllTheThings (+DB)** | commit + weekly release tag + per-file sha256 | daily `[Forever]` commits; weekly DB | MIT repo / **no DB license** | layer-level + documented parse | **NEEDS-SPIKE** (license) |
| 6 | **GatherMate2_Data** | tag `v43.0` + release zip | monthly-ish | **none** | layer-level | **NEEDS-SPIKE** (license) |
| 7 | **wago.tools** | build version + config hashes | continuous (23 `wowf` builds) | **none/ToS absent** | exact client DB2 export | **NEEDS-SPIKE** (cross-check only) |
| 8 | **HandyNotes_WoWForever / SilverDragon** | tag `v7` / `v2026.44` | weekly-ish | **none** | layer-level; SD copies HN | **REJECT until licensed** |
| — | Skillet, AuctionDB, AtlasLootClassic, pfQuest, PetTracker, Talented, RareTracker, FlightMap, Rarity, MobMap/Carbonite | — | — | — | — | **REJECT** (no dataset / stale / archived / no license) |
| — | TrinityCore, AzerothCore | — | — | GPL-2.0 | — | **REJECT** (no 1.12 era) |
| — | BlizzTrack, AoWoW, competitor sites | — | — | no terms / none | — | **REJECT** |
| — | Wowhead page text/comments | — | — | ToS | — | **NEVER** (not evaluated) |

**Honest rejects:** wago.tools fails license/terms; AllTheThings-DB and the three Forever addons fail license; BlizzTrack/AoWoW/collection addons fail dataset availability; TC/AC fail era fit. These are findings, not gaps to paper over.

---

## 6. Cross-map to open spikes SP1–SP6 (HELD-DATA-FEASIBILITY §5)

| Spike (row) | Candidate that could close/contribute | What it supplies (measured / evidence) | What remains unknown / needed |
| --- | --- | --- | --- |
| **SP1 — Pets** (R2) | **VMaNGOS `creature_template` + `pet_levelstats`** (primary; cMaNGOS twin) + held EG Link family (506 beasts / 23 families) + client `CreatureFamily` 27 (19 `PetFoodMask>0`) | Tameable rule is explicit and maintained (`type==BEAST && family!=0 && static_flags1&0x10`; migration adds missing bit to 11369/11367). `pet_levelstats` = hp/mana/armor/str/agi/sta/inte/spi by level. Artifact `petstats` 26 keys from MaNGOS. Client `Creature.CreatureFamily` 0 on all 190 rows | Count of tameable entries in VMaNGOS vs competitor 583 / 65 rares / 19 families; family-bonus text (not in core DB; needs spell descriptions); whether cMaNGOS adds any tameables VMaNGOS misses |
| **SP2 — Events** (R4) | **foreverdb excluded `gevent` 99 / `nevent` 342** (already in pinned artifact) + client `Holidays` 23 / `TimeEventData` 40 (`HolidayXTimeEvent` 0) | Server game-event descriptions and NPC→event mappings; upstream core DB `game_event`/`game_event_creature` is the source lineage | Same as SP2: date decoding of `Holidays` packed fields; mapping 23 client holidays ↔ 99 server events; `/events` scope decision (client calendar vs server events vs both) |
| **SP3 — Legacy calculator** (R10) | No external candidate; **foreverdb `legacy`/`lcrit`/`explore` already imported**; upstream refresh tag `.315` if `legacy` changed | 44 zones / 609 anchors / 130 rewards / 308 instance areas *cited from feasibility*; all six `legacy` keys held | Semantic mapping to `/legacy` surface; upstream diff of `legacy` between `.302` and `.315` (probe if refresh) |
| **SP4 — Talent calculator** (R12) | **VMaNGOS/cMaNGOS `spell_template`** (candidate, unmeasured) · **held Classic Era 1.15.9.71313 `SpellName`** (all 16 rank-0 ids present, measured) · foreverdb excluded `talent` 432 / `ttab` 27 / `spell` 33,176 (client extracts) | 16 rank-0 ids absent from 71619 `Spell`/`SpellName`/`SpellEffect`/`SpellMisc` **and** from foreverdb `spell` (0/16); present in Era 1.15.9 `SpellName` 16/16. `world:blizzardapi` 70399 holds 652 talent details / 36 trees (347 spell-id overlap *cited*) | Probe `spell_template` for those 16 ids; owner rule on cross-build names; remaining 839 missing rank ids still need resolution; descriptions still absent client-side |
| **SP5 — Buffs & nerfs** (R16) | **None** — core DBs are generic 1.12, carry no Forever hotfix deltas; keep `diff_exports.py` + PTR/internal path | No new evidence | Unchanged: extend diff to `SpellEffect`/`SpellMisc`, numeric-delta rule |
| **SP6 — Item stats** (R19) | **VMaNGOS/cMaNGOS `item_template`** stat/damage columns (candidate cross-check, unmeasured) · wago.tools build-71619 CSV cross-check (needs-spike, no license) | `ItemSparse` at 71619: 8,577 rows nonzero `StatPercentEditor_0`, 69 distinct stat indices, `StatModifier_bonusAmount` absent (cited from feasibility; not re-measured) | Probe `item_template` stat_type/stat_value coverage for the 69 indices; confirm enum map/formula; 1.12 values drift from Forever (label mismatch) |
| **(R1) Vendor/trainer depth** | foreverdb excluded `vend` 3,826 / `fvend` 350 / `nsvc` 3,457 / `nspell` 3,861 · core `npc_vendor`/`npc_trainer` (already upstream of `vp`/`vlim`/`trainer`) | Already imported depth: `vp` 615 NPCs / 9,207 entries, `vlim` 296, `trainer` 506, `tspell` 1,882 | `vend` 18,651 links *cited*, `fvend`, `nsvc` letters, `nspell` are unimported; `vend`/`fvend`/`nsvc` import would deepen `/vendors` and `/trainers` |

---

## 7. Conflict potential vs held layers (measured)

1. **ForeverDB's own merge already used these sources.** `REPORT.md` priority order: `clientloc, spells, client, questie, att, vmangos, cmangos, pfquest, legacy, spf, terrain, inflight`; "Forever sources win any field they have; otherwise the most common value wins." Entries per source (REPORT.md): vmangos npc 10,381 / obj 9,368 / item 17,707 / quest 4,433; cmangos 10,384 / 10,743 / 17,718 / 4,245; att 1,784 / 263 / 15,142 / 5,230; questie 15,669 / 7,573 / 24,456 / 6,150. **Consequence: importing VMaNGOS/cMaNGOS directly is a cross-check of the merge, not an independent observation** — do not count "core DB agrees with foreverdb" as two independent confirmations. True independence is three lineages: client tier 0; live Forever observations (EG Link, cjber, SPF, foreverdb recordings, rare annotations); generic 1.12 server truth (core DBs).
2. **Upstream conflicts are already measured** (REPORT.md): `item.name` 1,769; `item.subclass` 1,742; `item.classes` 1,249; `item.reqLevel` 973; `npc.minLv` 642; `npc.maxLv` 629; `item.class` 593; `item.ilvl` 561; `item.skillRank` 461; `item.races` 297; `quest.minLevel` 290; `item.quality` 286; `npc.name` 33; `npc.rank` 18; drop rates compared 231,978, differing >3× 6,776. Examples show the pattern: client/first Forever source wins (`Notched Shortsword` vs QuestieDB's "…of Nature Protection").
3. **Where a direct VMaNGOS layer will conflict:** 1.12 server names/levels vs Forever client values (client wins); vendor stock (`npc_vendor`) vs EG Link 68 vendors / 1,062 stock and foreverdb `vp` 615 NPCs (EG is observed Forever; core is generic 1.12); trainer joins vs cjber/EG; item stats vs 71619 `ItemSparse`; `spell_template` vs client spell text. Rule: **never silently prefer**; layer-labelled rows + conflict ledger like oracle v1.4.
4. **`src_badge` conflict value:** it can tell whether an entity is present in VMaNGOS/cMaNGOS/ATT at all (e.g. 17,707 items in VMaNGOS; 3,801? — item 32,349 total, 5,224 Forever-only per REPORT.md). It is useful for explaining "why the value differs" but cannot attribute fields.
5. **Build/date mismatches:** core DBs are 1.12-era (no 1.60.1 build pin); ATT config pins 1.60.1.71619; our client export is 71619; foreverdb artifact targets 71542; wago has 71619 and 71542 but not 70399/69977. Every layer chip must show its own target/pin.

---

## 8. Out of scope

- No code, importer, schema, oracle rules, OpenAPI, eval, card, PLAN/FEATURES edit; no push. One file written.
- No bulk download / DB dump import / addon archive download; no data files in git; counts, IDs, table/column names, hashes, URLs only. No sample values quoted beyond upstream public metadata/README text (no confidential or player data).
- No Battle.net login; no Wowhead text/comments; no ToS-crawling; no install-wide CASC/DBDefs client re-measurement (PLAN §19); no competitor re-crawl.
- No legal re-argument: owner risk acceptances stand; annotations stay outside git; Kovarel remains excluded; Blizzard-content rights are unchanged by any source here.
- Doesn't re-inventory the 8 held stores (HELD-DATA-FEASIBILITY §1); doesn't measure the 126 excluded tables' contents beyond counts/README; doesn't audit every addon on CurseForge/GitHub (only the named candidates + additions found in probing). Addon survey is included in this run (§4); no "not covered" gap remains for the named list.

---

## 9. Open decisions (owner must rule)

1. **Adopt VMaNGOS as `world:vmangos`?** Selected tables only (`creature_template` flags + `pet_levelstats` + `item_template` stats + `spell_template` sparse + optional `npc_vendor`/`npc_trainer` cross-check), GPL-2.0 notice entry, private SQLite, layer label "generic 1.12.1 server truth". If yes, cut the SP1 probe card (§10).
2. **cMaNGOS second layer — add or skip?** Near-twin coverage; only worth it if the SP1 probe shows a VMaNGOS gap or if a second lineage is wanted for conflict measurement.
3. **AllTheThings data license.** `AllTheThings` repo is MIT; `AllTheThings-DB` publishes no LICENSE. Confirm with the project (or accept MIT-repo scope) before importing the weekly DB; otherwise it stays a reference/cross-check only.
4. **ForeverDB refresh scope:** keep `.302`, or re-pin `.315` and import which excluded tables? Proposed: `gevent`/`nevent` (SP2), `petstats` (SP1), `vend`/`fvend`/`nsvc`/`nspell` (R1), `talent`/`ttab` (SP4 check) — not the huge client-dup tables (`spell`/`item`/`npc`/`obj`/`quest`/`spw*`).
5. **`src_badge` display / v1.5 revisit:** entity-level "sources listing this entry" is available now; per-field source is not. Rule whether entity-level badge satisfies the revisit trigger (my reading: **no** for field-level v1.5 synthesis) and whether to show the badge on detail pages/provenance drawers.
6. **wago.tools:** pursue written terms/attribution or keep it to a one-off build-71619 cross-check without redistribution; it currently has no ToS/license.
7. **SP4 cross-build names:** accept the held Era 1.15.9.71313 `SpellName` for the 16 rank-0 ids (labelled cross-build) or wait for a 71619-era source; also whether to probe VMaNGOS `spell_template` first.
8. **Rare/node addons:** ask GatherMate2_Data / HandyNotes_WoWForever authors to add a license (or drop) — both are active Forever datasets currently unlicensed.
9. **Addon refresh cadence:** QuestieDB v1.1.16 (12-22), SPF/cjber/Polestar upstream active — confirm re-pin cadence for held layers (monthly per EG notice / on change).

---

## 10. Smallest first slice (one card proof)

**SP1 tameable probe from the pinned VMaNGOS SQLite dump — one card, one private table set.**
- Download (private data dir, not git) `https://github.com/vmangos/core/releases/download/db_latest/db-sqlite-a69907e.zip`; verify sha256 `aa9e63a61e32afe3021a8af196a707e7db6f437d42bb4300cb4fb924feb1e053` and record commit `a69907e30d4ebf12b1c7096e3c2e0a2c7a0d5de5`; build a private `world-vmangos-a69907e.sqlite` containing only the named tables.
- AC: `creature_template` count where `type=1 AND family<>0 AND static_flags1 & 0x10` (tameable candidates) with per-family breakdown; `pet_levelstats` creature count × level range; compare against EG Link (506 family beasts / 23 families), client `CreatureFamily` 27 (19 `PetFoodMask>0`), and the 13 rare-family overlap; report the drift list (1.12 entries absent from 71619 / Forever-only pets); all counts only, no data in repo; no surface/code change.
- Runner-up (zero download): a read-only SP4 probe that names the 16 rank-0 ids from the held Era 1.15.9.71313 export and compares them to 71619 and foreverdb `spell` — 16/16 present in Era is already measured here, so the card would settle the cross-build label decision rather than discover data.

---

## Appendix A — the 126 excluded ForeverDB tables (pinned artifact `forever.json.gz`, sha `939f51a1…`)

`Touches` tags open spikes/areas: SP1 pets, SP2 events, SP4 talents/spells, SP6 items; W = world/quests, V = vendors/trainers/services, T = travel. Blank description = upstream README has no row for that table (raw key only; semantics not assumed). Counts are `len(payload[table])` from the pinned artifact; imported tables (34) are not listed here.

| Table | Rows | Touches | What it holds (upstream README; blank = no row) |
| --- | ---: | --- | --- |
| `spell` | 33176 | SP4 | `{spell: {n, r = rank, d = description, ad = aura text, cast ms, dur ms (-1 until cancelled), rng = {min, max} yd, cost, pct = % base mana, ptype (0 mana, 1 rage, 3 energy), cd ms, |
| `item` | 32349 | SP6 | name, quality, reqLevel, itemLevel, class, subclass, inventoryType, icon, allowableClass, requiredSkill, requiredSkillRank, allowableRaces, minFaction, minReputation (reputation ne |
| `iinfo` | 19470 | SP6 | `{item: [bonding, stack size, max count, bag slots, weapon speed ms, item set, lock, starts quest, bag family, PvP rank, description, material, time limit]}` from the newest Foreve |
| `spz` | 16548 |  |  |
| `spw` | 15878 |  | spawn world coordinates per map. Convert in game with `C_Map.GetMapPosFromWorldPos` |
| `npc` | 15113 |  | name, sub, minLv, maxLv, rank |
| `spwz` | 15112 |  |  |
| `obj` | 12563 |  | name |
| `ieff` | 9049 | SP6 |  |
| `spm` | 8713 |  | map spots (uiMap, 0-1000): Forever positions for things without world coordinates + recordings |
| `nfac` | 7452 |  | NPC friendly to: "A", "H" or "AH" |
| `ctree` | 6799 |  |  |
| `quest` | 6356 | W | title, level, minLevel |
| `qx` | 6147 | W | quest details from QuestieDB, per quest: 1 races mask, 2 classes mask, 3 preQuestSingle, 4 preQuestGroup, 5 exclusiveTo, 6 breadcrumbFor, 7 nextInChain, 8 creature objectives, 9 ob |
| `qe` | 6105 | W | quest enders (same keys as `qg`) |
| `qg` | 5734 | W |  |
| `qflag` | 4991 | W | `{quest: letters}` b breadcrumb, x part of an exclusive group (`qx[5]` lists the others), u unobtainable (marked never implemented in fixes.json, a `<UNUSED>` / `<NYI>` / `<TEST>`  |
| `qrw` | 4236 | W | quest rewards in detail (MaNGOS dumps): [quest] = {money in copper, full XP (classic formula from RewMoneyMaxLevel, before the grey-quest penalty), {choice items}, {fixed items}} |
| `seff` | 4008 |  |  |
| `nspell` | 3861 | V | `{npc: {spell: [when, repeat min s, repeat max s]}}` what a creature casts, from the server databases (VMaNGOS `creature_spells` + its AI scripts, else cMaNGOS `creature_spell_list |
| `vend` | 3826 | V | per item: vendor ids |
| `odrop` | 3788 |  |  |
| `nsvc` | 3457 | V | `{npc: "letters"}` what an NPC does, from the server databases' npcflag: `v` vendor, `r` repairs, `i` innkeeper, `t` trainer, `b` banker, `a` auctioneer, `s` stable master, `f` fli |
| `crit` | 3413 |  |  |
| `rew` | 3305 | W | quest rewards |
| `world` | 3136 |  | world drops (minimum level) |
| `gold` | 3134 |  | `{npc: [average copper per kill, smallest pile, largest pile, kills]}` (Drop Tables) |
| `mtree` | 2900 |  |  |
| `gofocus` | 2805 |  |  |
| `idrop` | 2766 |  |  |
| `kxp` | 1462 |  |  |
| `area` | 1421 |  | zones: name, continent, parent, exploration level, faction mask, flags |
| `slagone` | 1121 |  |  |
| `wmo` | 1081 |  |  |
| `ihz` | 977 |  | `{"c<npc>" / "o<object>": [[continent, x, y, z, players], ...]}` where players stood - and how high - to talk to, loot or use it (EverArrow r62 records it, ForeverDB_Collector pass |
| `ctype` | 930 |  |  |
| `abord` | 833 |  | the same for every sub-zone (towns, camps, ...), plus `z` = its zone (ForeverDB_Full) |
| `chestLock` | 830 |  | `{object: lock id}` which lock a chest has (Full; old name `golock`) |
| `golock` | 830 |  |  |
| `qnoclient` | 782 |  | `{quest: 1}` quests in the database the newest Forever client doesn't know (QuestV2) - mostly Classic quests Forever removed; kept, only listed |
| `start` | 718 | W | item starts a quest |
| `iset` | 545 |  | `{set: {n, items = {item, ...}, bonus = {{pieces, spell}, ...}, skill, skillRank}}` item sets with their bonuses (ItemSet / ItemSetSpell); the bonus text is `spell[bonus spell].d` |
| `nyi` | 504 |  | `{"i<item>" / "q<quest>": 1}` never implemented in WoW Forever (AllTheThings), e.g. the Beta Event's Molten Core look-alikes (Earthshaker 288900, Band of Sulfuras 288929, the "Endl |
| `ind` | 502 |  | npcs / objects that live inside a dungeon: ["c123"] = {areaId, ...} (route to its `dng` entrance) |
| `ach` | 493 |  |  |
| `sobj` | 436 |  | `{spell: [gameobject, ...]}` objects a spell puts down (campfires, camp features, ovens ...), from the client's SpellEffect (Full) |
| `talent` | 432 | SP4 |  |
| `rarenpc` | 414 |  | rares you can fight (NPCs friendly to only one side - guards, officers - are left out): `{npc: {r = 2 rare elite / 4 rare, lv = {min, max}, z = {uiMap: spawns}, n = sightings recor |
| `qinfo` | 411 | W |  |
| `fvend` | 350 | V | `{npc: "f" / "d" / "fd"}` sells food / drink (`spf.Food` / `spf.Drink` items), every vendor - `vend` is capped at 30 vendors per item |
| `nevent` | 342 | SP2 |  |
| `qgreet` | 260 | W | `{"c<npc>" / "o<object>": greeting}` the text above a quest giver's quest list (recorded in game, then MaNGOS) (ForeverDB_Full) |
| `sfocus` | 246 |  |  |
| `dng` | 239 |  | dungeon entrances (QuestieDB): [areaId] = {name, parentArea, {uiMap, x, y, ...}} (also under alternative area ids) |
| `treasure` | 213 |  | `{object: {lp = lockpicking skill (0 = none), z = {uiMap: spawns}, i = {items}}}` lootable objects with a known spot that aren't gathering nodes, quest givers / objectives, craftin |
| `qsp` | 181 | W | quest objective areas players made progress in (Questicus recordings): [quest] = {[uiMap] = {x, y, ...}} |
| `gaps` | 172 |  | `{"q<quest>" / "c<npc>" / "o<object>": letters}` what the database still lacks - quests: g giver, e ender, s a giver's spot, t an ender's spot, x details (`qx`), n title; quest giv |
| `qwk` | 145 | W | how long quests really take (active time while working on them, averaged over everyone's runs, Questicus): [quest] = {seconds, runs} |
| `sfobj` | 137 |  |  |
| `avend` | 136 | V |  |
| `bpet` | 122 |  | `{species: [creature, summon spell, icon, pet type, flags, source type]}` battle pet species (BattlePetSpecies.db2) - [1] is the companion's creature, not an item; `bpitem = {speci |
| `bpitem` | 111 |  |  |
| `ctun` | 104 |  |  |
| `taxi` | 101 | T | flight masters: name, continent, x, y, z, flags, Horde/Alliance mount |
| `gevent` | 99 | SP2 |  |
| `resp` | 89 | T |  |
| `rfac` | 75 |  | `{faction: name}` the factions you can have reputation with (newest client) |
| `rfaci` | 75 |  | `{faction: [side "a" / "h" / "b", parent faction, description]}` (Faction.db2; side = which races have the bar) |
| `spfar` | 67 |  | `{"c<npc>" / "o<object>": [[continent, x, y, ...], ...]}` spawn points 250+ yd from every spawn the server databases have on that map (when they have 5+ there and there are no more |
| `qsrc` | 64 | W | what players looted right before a quest objective counted up (Questicus recordings): [quest] = {"o645516", ...} |
| `umaa` | 61 |  |  |
| `skin` | 60 |  | `{item: {npc, chance per 10000, npc, chance, ...}}` (flat like drop) what skinning a mob gives (Drop Tables, 3+ skinned corpses) |
| `umap` | 60 |  |  |
| `mside` | 59 |  | `{mailbox id (spf.Mailboxes .id): "a" / "h" / ""}` whose ground a mailbox stands on: the zone's faction (zone borders), in a contested zone the innkeepers / bankers / flight master |
| `zbord` | 58 |  | `{zone areaID: {c = continent mapID, ui = uiMapID, n = map chunks, w = {{x, y, x, y, ...}, ...} world-yard loops (outlines and holes), m = the same loops on the zone's map, 0-1000} |
| `qgone` | 55 | W | `{quest: 1}` quests confirmed deleted from WoW Forever and removed from every quest table: the client doesn't know them, no Forever source (QuestieDB Forever, AllTheThings Forever, |
| `glock` | 53 |  |  |
| `lockpicking` | 53 |  | `{object: Lockpicking skill needed}` every chest / lockbox you can pick and the skill it needs (Forever client locks; opened in game wins). Same data as the old name `oskill`, kept |
| `oskill` | 53 |  |  |
| `lockpick` | 49 |  |  |
| `lockpickingByLock` | 49 |  | `{lock id: Lockpicking skill}` every lock the client says Lockpicking opens (Full; old name `lockpick`) |
| `zsub` | 43 |  |  |
| `kovrep` | 41 |  | `{faction: {standing: [items]}}` reputation rewards by standing as [Kovarel](https://kovarel.com/wow-forever/factions) lists them (Full). Kovarel also fills `vend` (a quartermaster |
| `spf` | 34 | T | Shortest Path Forever travel data (TaxiNodes, TaxiPaths, Docks, Routes, Portals, Teleports, Entrances, trainers, Food, Drink, TownAreas, Zones, Walks) |
| `gofish` | 33 |  |  |
| `qmiss` | 32 | W |  |
| `dstat` | 29 |  |  |
| `ahhouse` | 28 |  |  |
| `ahprice` | 28 |  |  |
| `vendx` | 28 | V |  |
| `ttab` | 27 | SP4 |  |
| `petstats` | 26 | SP1 | `{creature: {level: [hp, mana, armor, str, agi, sta, int, spi]}}` warlock demons' and hunter pets' stats by level (MaNGOS pet_levelstats) |
| `hol` | 23 | SP2 | holidays: name, looping, region, priority, filter, flags, durations, dates |
| `toy` | 22 |  | `{item: 1}` the client's toy list (Toy.db2), when the client has one |
| `fcost` | 19 | T |  |
| `enc` | 18 |  |  |
| `sfitem` | 18 |  | `{spell focus: [item, ...]}` items that put down a crafting spot: Campfire Kits → Cooking Fire (4), Iron Oven → Iron Oven (2257) |
| `ahsales` | 17 |  |  |
| `qreplaced` | 17 | W | `{old quest: new quest}` older versions the game replaced (no quest details while a quest with the same title has them, and never met in game): left out of `quest` / `qg` / `qe` /  |
| `trn` | 15 |  |  |
| `deskill` | 13 |  | `{up to item level: enchanting skill}` skill needed to disenchant (Classic Era rule) |
| `tset` | 9 |  |  |
| `gift` | 8 |  |  |
| `agrid` | 6 |  | `{continent: {o, c, z = {row: "zoneID*count,..."}}}` which zone each 33-yard map chunk belongs to (world X = o - (row + 0.5) * c, Y = o - (col + 0.5) * c), for point-in-zone lookup |
| `idg` | 6 |  | `{instance: {at: {room: {landmark: n}}, go: {"Room A>Room B": n}, door: {room: n}}}` a dungeon's rooms as players learned them (EverArrow r83 records them - inside instances the ga |
| `note` | 6 |  | short hand-written tips for npcs / objects (from `fixes.json`): ["c257001"] = "Stands in a murloc hut..." |
| `tgrid` | 6 |  | `{continent mapID: {o = 17066.67, c = 16.667, t = {row: "type*count,..."}}}` ground you can't simply walk over, from the WoW Forever client's own terrain (ADT heights + liquid), on |
| `rare` | 5 |  |  |
| `rdisc` | 4 |  | `{standing: % off}` reputation discount at a faction's vendors / trainers, standing 4 Friendly, 5 Honored, 6 Revered, 7 Exalted: WoW Forever follows Classic Era, 10% from Honored o |
| `slaold` | 4 |  | `{old spell: Forever's spell}` old recipes Forever replaced with its own of the same name (the old one can't be learned, AcquireMethod 3) - e.g. Basic Campfire 818 → 1229737; the o |
| `train` | 3 |  |  |
| `iflight` | 2 | T |  |
| `walls` | 2 | T |  |
| `zcross` | 2 | T | `{continent: {"zoneA-zoneB": {x, y, ...}}}` world points where players really walked from one zone into the next (Questicus records them; points within 40 yards merged, most walked |
| `dis` | 1 |  | `{item: {n = times disenchanted, r = [[result, chance x10000, average amount x100], ...]}}` disenchanting seen in game (DBCollector, combed) - use before `dloot` |
| `fpath` | 1 | T |  |
| `sbuild` | 1 |  |  |
| `zbordEd` | 1 | T |  |
| `zcrossDel` | 1 | T |  |
| `fish` | 0 |  |  |
| `floors` | 0 |  |  |
| `itemx` | 0 |  |  |
| `links` | 0 |  |  |
| `osummon` | 0 |  |  |
| `ptl` | 0 |  | patrol paths of moving mobs, recorded in game with Questicus `/qc patrol` (the longest recording wins): ["c123"] = {[uiMap] = {x, y, ...} in walking order} |
| `secret` | 0 |  | `{"o<object>" / "c<npc>" / "q<quest>" / "i<item>": text}` hidden objects and secret chains, entered by hand in `fixes.json` with the source of each |

---

## Appendix B — pins, URLs and probe notes

- **VMaNGOS:** repo `github.com/vmangos/core` (default `development`, GPL-2.0, pushed 2026-12-23T19:44Z); release `db_latest` 2026-12-23T06:34:28Z → commit `a69907e30d4ebf12b1c7096e3c2e0a2c7a0d5de5`; `db-a69907e.zip` 30,533,494 B `sha256:5147469c4536cbb58f6e7551fac43502b7e5feb153d2ea1679e0a953585cd8e4`; `db-sqlite-a69907e.zip` 42,535,434 B `sha256:aa9e63a61e32afe3021a8af196a707e7db6f437d42bb4300cb4fb924feb1e053`; workflow `.github/workflows/development-db-dump.yaml` (push on `**/*.sql`); README client list 1.12.1.5875 → 1.5.1; core `src/game/Objects/CreatureDefines.h` L310–313; `sql/migrations/20240405094032_world.sql`.
- **cMaNGOS:** repo `github.com/cmangos/classic-db` (master, GPL-3.0, pushed 2026-12-23T06:04Z); release `latest` 2026-12-23T06:04:48Z tag tip `1324a15657c2c49120c1d8309a9bd6a952de0cb9`; assets `classic-all-db.zip` 21,015,216 B `sha256:7e515ecd0f38c2261d79b28771853062b4575670c7c0cddbad1a9b09fddbde3a`, `classic-world-db.zip` 20,544,849 B `sha256:65c74969184ddb65753060476e57ba1c7e1d150ae9816ea8f0b2f27f2fb85fee`, `classic-sqlite-db.zip` 38,243,150 B `sha256:5239ac7cba446b0b6fbebe9458362062414cb3b57b1d267a16ccb7ee30efcfb9`; tags `v1.12.1` 2023-10-09, `v1.12` 2022-04-29; `Full_DB/ClassicDB_1_12_1_z2815.sql.gz` 12,959,882 B; `src/game/Entities/Creature.h` L205–207; `CreatureDefines.h` L284.
- **TrinityCore:** `github.com/TrinityCore/TrinityCore` master description "12.1.7.71586, 3.3.5 = 3.3.5a.12340, cata classic = 4.4.2.60895"; `TrinityCoreDatabases` pushed 2020-01-22. **AzerothCore:** `github.com/azerothcore/azerothcore-wotlk` (WotLK).
- **foreverdb upstream:** `github.com/foreverfraddons/forever-db` (created 2026-11-15, pushed 2026-12-24T00:53Z, default main); held commit `c739c0ab…` tag `v2026.12.22.302`, artifact `forever.json.gz` sha256 `939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee`, `meta.hash` `0c26da723291724e`, build `2026-12-22`, target `1.60.1.71542`, 163 top-level keys (160 data tables), 34 imported; latest tag `v2026.12.24.315` = `fad5f78348066f228d4c8a9119c3568157a3aead`; `src._names` 12 bits (see §2.4); `tools/merge.py` L21/127/250; `tools/import_base.py` `TABLES` L31–38; `REPORT.md` disagreement table; `TRUST.md`; `LICENSE-DATA.txt`.
- **Held annot sqlite checks:** `annot-foreverdb-c739c0ab.sqlite` tables 35 (34 data + import_meta); `src_badge` populated counts: vp 615/615, vlim 296/296, drop 11,334/11,334, trainer 506/506, iprice 17,618/17,618, recipe 990/2,255, ftime 927/0, legacy 6/0.
- **Talent probe:** `wowf-1.60.1.71619.sqlite` `Talent` 432 rows × `SpellRank_0..8`; 839 distinct rank ids missing from `SpellName`, 16 rank-0 missing (`[12165, 12300, 12303, 13733, 14911, 16041, 16857, 16952, 17864, 18213, 18220, 18748, 19386, 19491, 20234, 20911]`); 0 present in `Spell`/`SpellName`/`SpellEffect`/`SpellMisc`; 0 present in foreverdb `spell`; 16/16 present in `classicera-1.15.9.71313.sqlite` `SpellName`.
- **Pet probe:** foreverdb `petstats` 26 keys (`1, 329, 416, 417, 510, 575, 1860, 1863, 2070, 3450, 3939, 4196, 4661, 5058, 5766, 6250, 6412, 8477, 8996, 10928, 10979, 11614, 12922, 14385, 15214, 17252`), each ≤60 levels of `[hp, mana, armor, str, agi, sta, int, spi]`.
- **wago.tools probe (2026-12-24):** `GET https://wago.tools/api/builds` → 23 `wowf` versions listed in §3.1; `GET /db2/SpellName/csv?build=1.60.1.71619` → header `ID,Name_lang` + rows; `robots.txt` allows `/api/` and `/db2/*/csv`; `llms.txt` documents `/apis/`, `/api/builds`, `/api/files`, `/api/casc/{fdid}`, `/api/info/{fdid}`, `/api/maps`; `/terms` etc. absent.
- **BlizzTrack probe:** `/docs` + `/api/summary` response shows seqn/created_at/changes/refs only; `/terms`/`/privacy`/`/license`/`/tos` 404.
- **Addon probes:** `ATTWoWAddon/AllTheThings` MIT, `master` `a75e8062` 2026-12-24, `.contrib/.db/forever/.config/.wago/*.1.60.1.71619.csv` present; `AllTheThings-DB` tag `db-2026-W51`=`706309c8`, release 2026-12-16 (~29.08 MB zip + sha256), no license; `Nevcairiel/GatherMate2_Data` license null, `forever/{HerbalismData,MiningData}.lua` sizes 259,126/137,511, v43.0 `a4a6effe` 2026-12-12; `kemayo/wow-handynotes-forever` license null, v7 `9ff97708` 2026-12-08; `kemayo/wow-silverdragon` license null, `Data/Forever/sync.files` copies HandyNotes; `LudiusMaximus/InFlight` MIT, tag `12.1.005`=`38c6a71a`; `Hoizame/AtlasLootClassic` GPL-2.0, pushed 2024-06-05; `shagu/pfQuest` MIT archived, pushed 2025-08-25; `cjber/legacy-forever` GPL-3.0 pushed 2026-12-23 v2.5.37; `valcheffnet/DropTables` pushed 2026-12-24, license NOASSERTION (data CC BY-SA 4.0 per upstream notices); `Questie/QuestieDB` v1.1.16 2026-12-22.

## Appendix C — corrections/notes for prior docs (not edited here)

1. **HELD-DATA-FEASIBILITY §1.4 / §1.5:** says the `src` bitmask "exists in the artifact … and is not imported" / "No per-field or per-row source". Measured today: the importer **does** import it (`src_mask`, `src_entity`, `src_masks_json`, `src_badge`, and `src_names_json` in `import_meta`), and rows keyed by item/npc/obj/quest ids carry the entity-level badge (counts in §2.4). It remains **not per-field** — that half is correct. `THIRD_PARTY-NOTICES.md` already describes the per-entity source badge accurately; only the feasibility report's "not imported" wording is stale.
2. **`foreverdb` upstream moved since the held pin:** held `.302` (`c739c0ab`, 2026-12-22, target 71542); latest observed `.315` (`fad5f783`, 2026-12-24). A refresh needs a new artifact sha + re-import gates; counts here describe `.302` only.
3. **SP4 starting evidence in HELD-DATA-FEASIBILITY §5** lists "core DB spell tables vs the 70399 API"; add the **measured** third option: held `classicera-1.15.9.71313` has names for all 16 rank-0 ids while 71619 and foreverdb `spell` have 0/16.
4. **Rare-data duplicates:** `rare-annotation-c739c0ab.sqlite` (414 rares) is sourced from the same upstream `rarenpc`; SilverDragon's Forever list copies HandyNotes_WoWForever — not independent lineages.
5. **Attribution feasibility:** VMaNGOS/cMaNGOS notices are already implied by foreverdb's attribution chain (they are named components), but a direct layer needs its own `THIRD_PARTY-NOTICES.md` entry with the GPL text/licence, pin, asset sha and the "Blizzard content not covered" caveat; AllTheThings-DB and the three Forever addons cannot get an entry until a license exists.

*End of report. One file written; no code, schema, OpenAPI, eval, FEATURES, PLAN or data file changed; no push.*
