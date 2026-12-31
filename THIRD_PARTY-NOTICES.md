# Third-party notices

## QuestieDB (Questie) — world-layer data source

The private `world` layer (see `docs/evidence/WORLD-LAYER-SPIKE.md`) is imported from the
Forever flavor of [QuestieDB](https://github.com/Questie/QuestieDB),
a project of the Questie team. No QuestieDB files are vendored into this
repository and no QuestieDB database is committed to git: the
importer reads an external checkout and writes a private SQLite database
outside the repo. Short sample values taken from that import — quest, NPC and
object names and objective texts, with record facts such as IDs, levels, zone
IDs, links between records (quest givers, finishers, chains and objective
targets), spawn coordinates and spawn summaries — are quoted in project
documents (briefs, spikes and QA reports) as examples, fixtures and evidence,
including `docs/evidence/QUEST-SLICE-BRIEF.md`, `docs/evidence/QA-UX-ROUND-05.md`,
`docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md` and `docs/evidence/MAP-ART-SPIKE.md`, and one quest title
appears in a `toolkit/notthott/server.py` docstring. Those are sampling for
tests, QA and provenance, not a redistribution of the dataset, and this notice
does not claim a complete list of every quoted value.

- Source repository: <https://github.com/Questie/QuestieDB>
- Commit imported for this spike:
  `5a68449a377a079b5266ded5ce8bcc132586de17` ("chore(release): bump version to 1.1.16")
- Data read: `data/Forever` (`foreverQuestDB.lua`, `foreverNpcDB.lua`,
  `foreverObjectDB.lua`, `foreverItemDB.lua`) at that commit; the v2 import
  (corrections + typed links) additionally reads the static correction layers
  under `src/corrections/Forever/**` (the dynamic-provider file
  `traces/foreverQuestDynamicTraces.lua` is not read) and the enum tables
  under `src/corrections/enum/`, at the same commit.
- QuestieDB documents its Forever DBC target as build `1.60.1.69893`
  (UI source `1.60.1.69913`). Our client export is the later build
  `1.60.1.71542`; both are recorded as-is (see `docs/evidence/WORLD-LAYER-SPIKE.md`).

### Licensing status (per QuestieDB's own `LICENSE.md` / `PROVENANCE.md`)

- QuestieDB's initial data, schema, and corrections were imported from
  [Questie](https://github.com/Questie/Questie) at commit
  `454b9d072965ee8f1a881429260fcf1fac8d60f7` (recorded in QuestieDB's
  `PROVENANCE.md`).
- The following contributors have agreed to license their individual
  contributions under the GNU GPLv3 (QuestieDB `LICENSE.md` consent list):
  Muehe, Logon, TheCrux/BreakBB, Drejjmit, Cheeq, TechoHunter, Yttrium.
  Contributions submitted to QuestieDB after 2026-10-21 are counted by the
  project as GPLv3 consent.
- **Historic contributors are unlicensed.** QuestieDB states that the
  historic Questie/QuestieDB corpus never had a proper license, that consent
  from all historic contributors is unlikely to be gathered, and that when
  in doubt the content is to be considered "all rights reserved". The
  GPLv3 consent list above does **not** cover those historic contributions.
- The Questie name and logo are not covered by any of the above and are not
  used here beyond this factual attribution.

This project therefore keeps the private world-layer database outside git
and does not redistribute QuestieDB's dataset. The only QuestieDB-derived
values committed to this repository are short quoted samples of the kind
described above and aggregate counts about the import (and the same in git
history); anything derived from QuestieDB by a consumer must be obtained from
QuestieDB under its own terms (see the `LICENSE.md` and `PROVENANCE.md` at the
pinned commit above).

## EG Link output (Efficient Games) — annotation-layer data source

The private `world:eglink` layer is imported from the EG Link output
snapshot published by JIVES CORP / Efficient Games at
<https://github.com/JIVESCORP/eg-link-output-wowf>. No EG Link files are
vendored into this repository and no EG Link database is committed to git:
the importer (`toolkit/notthott/world_eglink.py`) reads an external
snapshot directory and writes a private SQLite database outside the repo
(`/home/ian/notthott-data/world-eglink-36695d33.sqlite`).

- Source repository: <https://github.com/JIVESCORP/eg-link-output-wowf>
- Commit pinned: `36695d3301cdd49d4787ae2cca20547ae95e7a7e`
  ("Data to 2026-12-22: 758 datasets, 38 sources", 2026-12-22; the source
  rewrites the same build folder daily, so the commit SHA — never HEAD —
  is the pin; re-pin only on build change or monthly)
- Data read: `data/wowf/1.60.1.71542/` (27 JSON files, manifest sha256
  `b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc`) plus
  `data/index.json`, at that commit. Imported: `quests.enUS`,
  `quest_scan`, `creature_details.enUS`, `object_details.enUS`, `flights`,
  and the sparse addon sets `trainers`, `vendors`, `npcs`, `loot`.
  `hotfixes.enUS` / `item_hotfixes.enUS` are reference-only (not imported)
  and `quest_prerequisites` is ignored.
- Licence: **CC BY 4.0**. Attribution string (verbatim from the source):
  `Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.`
  Per the source README ("Say so if you changed the data"): we changed the
  data by reformatting it — JSON records are re-encoded into typed SQLite
  tables with provenance columns added, and no values are altered.
- The licence covers Efficient Games' own contribution (selection,
  structure, compilation and player-contributed observations); it grants
  no rights in Blizzard's content.

EG Link data is a crowd-recorded annotation layer, never an oracle: rows
carry per-record `sources` counts (how many players' files contributed)
and dataset collection dates, and are labelled as such wherever shown.
Missing values stay missing; `world:eglink` never silently overrides the
client layer or `world:questie`.

## Polestar `forever-db` — world-layer data source (`world:polestar`)

The private `world:polestar` layer is imported from the Polestar
`forever-db` data package ("Polestar quest data for World of Warcraft:
Forever") of [Polestar-Guides/polestar](https://github.com/Polestar-Guides/polestar).
No Polestar package files are vendored into this repository and no Polestar
database is committed to git: the importer
(`toolkit/notthott/world_polestar.py`) reads an external copy of the pinned
release package and writes a private SQLite database outside the repo
(`/home/ian/notthott-data/world-polestar-2026.12.1.sqlite`). The package is
consumed as a separate layer (`world:polestar`); it does not replace the
Questie world layer above.

- Source repository: <https://github.com/Polestar-Guides/polestar>
- Pin: release tag **`data-v2026.12.1`** = commit
  `ca47a79499df17026c035db02f5f7e173740856e` (release published 2026-12-09;
  package version `2026.12.1`, `schemaVersion` 1, `clientBuild`
  `1.60.1.71346`). The release zip `forever-db-2026.12.1.zip` and
  `SHA256SUMS` were verified against the release, and all 15
  `datapackage.json` sha256/size entries verify against the package files.
  Do not pin the `next` branch, whose corrections drift between releases.
- Data read: the 15 JSONL tables `data/{quest, quest_start, quest_end,
  quest_objective, quest_prereq, quest_reward, npc, object, spawn, item,
  item_source, ui_map, mechanic, step, note}.jsonl`, validated against the
  bundled JSON Schemas (`schema/*.schema.json`) at import time.
- Our client export is the later build `1.60.1.71542`; both builds are
  recorded as-is (Polestar rows carry `target_build='1.60.1.71346'`).

### Licensing status (per Polestar's own `forever-db/LICENSE`,
`forever-db/LICENSE-CC-BY-4.0.txt`, `forever-db/datapackage.json`,
`forever-db/NOTICE.md`)

- **GPL-3.0-only** (`forever-db/LICENSE`): the core database tables
  `quest`, `quest_start`, `quest_end`, `quest_objective`, `quest_prereq`,
  `quest_reward`, `npc`, `object`, `spawn`, `item`, `item_source` and
  `ui_map`.
- **CC BY 4.0** (`forever-db/LICENSE-CC-BY-4.0.txt`): Polestar's own layer —
  `mechanic`, `step` and `note`, the schemas, the corrections' notes and
  sources, and the docs.
- **The game's own words are excluded from both licences.** Per Polestar's
  NOTICE/README, the game's own text is limited to names, titles and the
  quest objective lines the corrections carry; that text is Blizzard
  Entertainment's and neither licence covers it.
- **Upstream credit chain** that must be preserved if the package or a
  derivative is redistributed (per Polestar's `NOTICE.md`): EG Link output
  (CC BY 4.0), CMaNGOS classic-db (GPL-3.0), VMaNGOS values through pfQuest
  and Factoruide (GPL-2.0-or-later), ForeverTDB (GPL-2.0), QuestieDB
  (GPL-3.0 per maintainer; historic corpus caveat), client tables, pfQuest
  (MIT, licence text carried in NOTICE).

### Attribution strings

- Core tables: *"Core data from Polestar `forever-db` 2026.12.1 (client build
  1.60.1.71346), © Polestar Guides, licensed GPL-3.0-only. Source:
  https://github.com/Polestar-Guides/polestar/tree/data-v2026.12.1/forever-db
  (accessed 2026-12-22). Names, titles and quest objective lines are Blizzard
  Entertainment's and are not covered by this licence."*
- Own layer: *"Mechanics, steps, notes and schemas from Polestar
  `forever-db` 2026.12.1 by Polestar Guides, licensed CC BY 4.0
  (https://creativecommons.org/licenses/by/4.0/). Source:
  https://github.com/Polestar-Guides/polestar/tree/data-v2026.12.1/forever-db
  (accessed 2026-12-22). Changes: none."*

This project therefore keeps the private `world:polestar` database outside
git and redistributes no Polestar dataset: the only Polestar-derived values
committed to this repository are the synthetic miniature fixture rows under
`toolkit/tests/fixtures/polestar-tiny/` (hand-written test data, not package
data). Anything derived from Polestar `forever-db` by a consumer must be
obtained from Polestar under its own terms above.

## foreverfraddons/forever-db (ForeverDB addon) — annotation-layer data source (`annot:foreverdb-addon`, legacy layer key)

The private `annot:foreverdb-addon` layer is imported from the merged
ForeverDB database of [foreverfraddons/forever-db](https://github.com/foreverfraddons/forever-db)
(the project behind the CurseForge **ForeverDB** addon, project 1807282;
not `foreverdb.net` and not the Polestar `forever-db` package above).
The layer key `annot:foreverdb-addon` is a legacy name kept for row-key
stability; it is **not** an attribution to `ForeverDB.net` (which explicitly
disclaims affiliation with the addon). Required display attribution:

> **Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)**

The Go importer exposes this string as `foreverdb.SourceAttribution`
(`head/internal/pipeline/foreverdb/foreverdb.go`) so any future surface uses
the truthful attribution. No
ForeverDB files are vendored into this repository and no ForeverDB
database is committed to git: the importer
(`toolkit/notthott/annot_foreverdb.py`, CLI `import-foreverdb`) reads an
external `forever.json.gz` artifact and writes a private SQLite database
outside the repo (`/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite`).
It is an annotation layer, never an oracle; source not recorded per field
(the artifact records only a per-entity source badge for `item`/`npc`/
`obj`/`quest`, never which source supplied a given field), and it never
replaces the client export (tier 0) or `world:questie`.

- Source repository / pin: `foreverfraddons/forever-db@c739c0abd6a98f0e31c386e0c980b3390ca6abd8`
  (release tag `v2026.12.22.302`; the rolling `latest` release is *not*
  the pin). Artifact `forever.json.gz` sha256
  `939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee`;
  in-artifact `meta.hash = 0c26da723291724e`, `meta.build = 2026-12-22`,
  `meta.schema = 1`; target client build `1.60.1.71542`
  (`sbuild.build`/`legacy.build`).
- Data read: the named delta subset only — `drop`+`seen`+`seenr`,
  `iprice`+`vp`+`vlim`+`rprice`, `idis`+`dloot`+`drule`,
  `trainer`+`tspell`+`prank`+`ptrn`,
  `recipe`+`skt`+`sla`+`smake`+`rmade`+`gnode`,
  `ftime`+`ftimeEst`+`tcost`, `legacy`+`lcrit`+`explore`,
  `qrep`+`nrep`+`krep`+`rep*` (reputation tables), and `qtext` stored as
  a text annotation only, never as primary text. Rows are stored verbatim
  (`entity_key` + `value_json`) with provenance columns added; no values
  are altered and no field semantics are invented for the artifact's
  positional arrays. The client-extract duplicate tables
  (`crit`/`ctree`/`area`/`taxi`/`iset`/`bpet`/`toy`/`spell` …) are not
  imported into this layer.

### Licensing status (per the source repo's `LICENSE-DATA.txt` and component licence files)

- **GPL-3.0**: the merged ForeverDB data as a whole (licence texts in
  `ForeverDB/LICENSE-GPL.txt` and `LICENSE-DATA.txt` in the source repo).
  CC BY-SA 4.0 is listed by Creative Commons as one-way compatible with
  GPLv3 (not with AGPLv3), so this data file's licence stays GPL-3.0,
  separate from this site's own code licence; the data is not relicensed
  as “AGPL-3.0 only”.
- **CC BY-SA 4.0**: the Drop Tables component (loot counts, money,
  skinning, kill spots; including Blackthornes Farmer MIT, EG Link
  CC BY 4.0 and Everloot CC BY-SA 4.0 elements). Attribution string
  (verbatim from the source): “Drop Tables contributors,
  https://github.com/valcheffnet/DropTables”.
- **MIT**: AllTheThings, pfQuest and InFlight components.
- Other named upstream components in the merged data: QuestieDB (GPL-3.0),
  VMaNGOS (GPL-2.0-or-later, used under GPLv3) / cMaNGOS classic-db
  (GPL-3.0), LegacyForever / Shortest Path Forever (GPL-3.0-or-later),
  and in-game recordings merged by the project under its GPL-3.0.
- **Kovarel note (excluded)**: the source's Kovarel reputation reference
  is “used with Kovarel's permission (December 2026)” — permission given
  to that project, not to us, with no scope text published. This import
  therefore **excludes the Kovarel tables entirely** (`kovrep` and any
  other `kov*` table) by default; `kxp`, `gold` and `skin` are likewise
  excluded from this layer.
- Client tables/terrain/texts and other game facts are Blizzard
  Entertainment's and are not covered by any of the above licences.

Display attribution: *“Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)”*.
Full attribution string for this layer: *“Data from foreverfraddons/forever-db
(@ c739c0abd6a98f0e31c386e0c980b3390ca6abd8,
release v2026.12.22.302, data hash 0c26da723291724e, build 2026-12-22,
target client build 1.60.1.71542); merged data GPL-3.0, Drop Tables
component CC BY-SA 4.0 (‘Drop Tables contributors,
https://github.com/valcheffnet/DropTables’), AllTheThings/pfQuest/
InFlight components MIT; Kovarel tables excluded. Changes: reformatted
into SQLite verbatim per-key JSON with provenance columns; subset only;
no values altered. Annotation layer, never an oracle; source not
recorded per field. Game names/texts are Blizzard Entertainment's.”*

This project therefore keeps the private `annot:foreverdb-addon`
database outside git and redistributes no ForeverDB dataset; anything
derived from it by a consumer must be obtained from the source above
under its own terms.

## cjber addon cluster (`cjber/skillup-forever`, `cjber/tweaks-forever`) — annotation-layer data source (`annot:cjber`)

The private `annot:cjber` layer is imported from the generated
`Data/*.lua` tables of
[cjber/skillup-forever](https://github.com/cjber/skillup-forever) and
[cjber/tweaks-forever](https://github.com/cjber/tweaks-forever), pinned
in `docs/evidence/DEEP-SPIKE-CJBER-ADDON-DATA.md` (Appendix A). No cjber files are
vendored into this repository and no cjber database is committed to
git: the importer (`toolkit/notthott/annot_cjber.py`, CLI
`import-cjber`) reads the two external clones, verifies each imported
file's sha256 against the spike's Appendix A pins, validates the rows
against the pinned client export (build `1.60.1.71542`), and writes a
private SQLite database outside the repo
(`/home/ian/notthott-data/annot-cjber-<date>.sqlite`). It is an
annotation layer, never an oracle, and never replaces a tier-0 client
value; disagreements are shown with both provenances.

- Source repositories / pins:
  `cjber/skillup-forever@feecf5ed6a482a13654ef7246588465832d4ce9a`
  (`Data/Thresholds.lua` sha256
  `dc230d431df67c52c93f2ab01da487c03db7dfb6a754e36d36d383233c0d21d4`,
  `Data/Trainer.lua` sha256
  `f358c3d8e6d93abdf037458516cf76e492d5911ea6fab42c5f190344d36d2cb0`)
  and
  `cjber/tweaks-forever@109698d4c5ecee59986edc5d12827778ea29ffdb`
  (`Data/ClassSpells.lua` sha256
  `470b039e1c97294b74c1ba5b478a80e48737968574aa3fe33ef52c36eb9ce9ec`,
  `Data/ZoneLevels.lua` sha256
  `f34c748d1efe57c9c7082b923ba6d9b06ea2961f62fe4a7777272b4de46f5c95`,
  `Data/DungeonEntrances.lua` sha256
  `382f53efe4fb6faf0b02303c9375f9d36d27ec434f80a3b6390562f1b052d76e`);
  all target client build `1.60.1.71542`.
- Data read: only the five layers the spike (§9) verdicts consume —
  SkillUp `Thresholds` (2,524 rows; yellow/grey are client extracts,
  `orange_source` labels derived vs client orange per row), SkillUp
  `Trainer` (trainer sets/fees/ranks/rank quests/levels/abilities),
  Tweaks `ClassSpells` (1,202 spells, 222 trainer NPCs; `PetFamilies`
  in the same file is excluded), Tweaks `ZoneLevels` (42 rows), and
  Tweaks `DungeonEntrances` (25 entrances, 38 curated zone rows,
  42 pins over 22 maps). `Recipes`/`Vendor`/`Tools`/`Sources`/
  `RecipeScout*`/`ForeverQuests`/`Overlays`/`CampBenefits`/
  `DungeonMapArt` (and Legacy/Explore, whose path depends on the
  owner/ForeverDB decision) are not imported.
- **GPL-3.0-or-later**: the cjber addon repositories and their
  generated tables (each repo's `LICENSE` is the full GNU GPL v3 text;
  the TOCs declare `GPL-3.0-or-later`). This project's own code is
  AGPL-3.0; GPLv3/AGPLv3 §13 permit combining the two, but no cjber
  generator code is copied — the importer re-implements the Lua-table
  load and the client joins itself.
- **GPL-3.0 (CMaNGOS classic-db, labelled server-derived facts)**:
  SkillUp `Trainer` fees/sets/ranks/quests derive from CMaNGOS
  classic-db `22b51464f1625f6ef6275771de1f5466c6f5d19e`
  (`npc_trainer`/`quest_template`, Classic 1.12 server data with
  SkillUp's Forever adjustments), and Tweaks `ClassSpells` fees/levels
  from CMaNGOS classic-db
  `ec4f596146be6467ea93c57397858e329e2db852`. These rows are stored
  with `derivation = server_classicdb` and a low-confidence label;
  only their spell IDs / skill lines are client-verified at import.
- **LGPL-2.1 (LibPeriodicTable)**: present upstream only as an input
  to SkillUp's excluded `VendorPrices` seller list (pinned
  `130c6a9f73671f4ba80d17caa95f2f4cf3dbf81c` in the spike); no
  LibPeriodicTable-derived table is imported into this layer.
- **Warcraft Wiki CC BY-SA 4.0 (facts only)**: the 40 original-game
  `ZoneLevels` ranges (attribution string stored per row:
  “Warcraft Wiki CC BY-SA 4.0 (facts only) —
  https://warcraft.wiki.gg/wiki/Zones_by_level_(original)”). The 2
  Forever-zone ranges (2521, 2548) are client-derived
  (`AreaTable.ExplorationLevel` min/max) and labelled as such.
- Client-derived values (threshold bands, dungeon projections, spell
  and skill-line IDs) remain Blizzard Entertainment game data and are
  not covered by any of the above licences.

Attribution string for this layer: *“Data from cjber SkillUp Forever
(cjber/skillup-forever @ feecf5ed6a482a13654ef7246588465832d4ce9a) and
Tweaks Forever (cjber/tweaks-forever @
109698d4c5ecee59986edc5d12827778ea29ffdb), target build 1.60.1.71542;
generated tables GPL-3.0-or-later; trainer/class fees labelled
server-derived facts from CMaNGOS classic-db (GPL-3.0, pins
22b51464 / ec4f5961); 40 zone ranges Warcraft Wiki CC BY-SA 4.0
(facts only). Changes: reformatted into typed SQLite tables with
per-row provenance (source_name, source_commit, source_build,
retrieved_at, derivation, confidence, label); five layers only;
annotation layer, never an oracle. Game names/texts are Blizzard
Entertainment's.”*

This project therefore keeps the private `annot:cjber` database
outside git and redistributes no cjber dataset; anything derived
from it by a consumer must be obtained from the sources above
under their own terms.
## WoWDBDefs (`wowdev/WoWDBDefs`) — schema definitions, validation only

The pinned WoWDBDefs checkout is consumed as the schema source of
truth for validation and metadata (not as a data layer): the
exporter (`forever-db`) already embeds a generated definitions
snapshot at export time (recorded in each export's `_meta` as
`defs_wowdbdefs_commit` / `defs_generated_at` / `defs_sha256`), and
`toolkit/validation/check_defs_coverage.py` parses the pinned
`.dbd` files to check an export's `_tables`/`_columns` coverage
(tables with a defined layout, columns matched, renamed columns,
FK additions/differences, missing FK targets, `no_definition`
rows). No definitions data is vendored into this repository; the
pinned checkout lives outside the repo
(`/home/ian/notthott-external/WoWDBDefs`).

- Source repository / pin: `wowdev/WoWDBDefs@8121761b42268d411e6bc2a3c9294e0c93c609e3`
  (2026-12-19, "Update SpellCastTimes.dbd"; `manifest.json` sha256
  `212f048090155e4370e93038d084d9bd6da1315c6ae6e34c6615c20d6ed589ba`).
- **CC BY-SA 4.0** (the repo's "Data License"): the `definitions/`
  subfolder — and, conservatively, `meta/` and `manifest.json`,
  which `LICENSE.md` does not name explicitly. Derived definitions
  or schema metadata shared outside this repo must stay under
  CC BY-SA 4.0 (or a Creative Commons compatible licence such as
  GPLv3; AGPL-3.0 is *not* CC-listed as compatible) with attribution
  and an indication of changes — never relicensed as AGPL-only.
- **BSD-3-Clause** (the repo's "Code License"): the `code/` and
  `exedumper/` subfolders. This project's parser is its own
  stdlib implementation mirroring the format; no upstream code is
  copied.

Attribution string: *“Definitions from WoWDBDefs contributors,
https://github.com/wowdev/WoWDBDefs @
8121761b42268d411e6bc2a3c9294e0c93c609e3, CC BY-SA 4.0. Changes:
parsed for validation/coverage comparison only; not redistributed
in this repository.”*

## three.js 0.160.0 — model viewer (vendored same-origin)

The model viewer on item/NPC pages uses three.js 0.160.0, vendored
same-origin under `toolkit/notthott/vendor/` (`three.module.min.js`,
`addons/loaders/GLTFLoader.js`, `addons/utils/BufferGeometryUtils.js`)
and served at `/vendor/`. Vendoring keeps QA hermetic/offline instead of
depending on a CDN at view time.

- Source: <https://github.com/mrdoob/three.js> release 0.160.0 (npm `three@0.160.0`)
- Licence: **MIT** (Copyright © 2010-2023 three.js authors); the full text
  is carried verbatim at `toolkit/notthott/vendor/THREE-LICENSE.txt`.
- File sha256 (2026-12-23): `three.module.min.js`
  `3e690ac7d180b0aadf0891bea39eec643e29e2d3e75c99b18689518665f69ba6`;
  `GLTFLoader.js`
  `d073b438e6a07e1359741dd5d6c76c953420cc0d4fd84eb1bdde94315540e6a3`;
  `BufferGeometryUtils.js`
  `9be041e96308775d00e2695cc607645b9a9b64fd7c0e759dd8f7c00a8d92becb`.
- No code modified; the addons' bare `three` imports resolve through the
  page import map to the vendored same-origin build.

## `bnema.dev/forever-db` v0.2.0 — component dependency (client-file/DB2 reads only)

Owner ruling 2026-12-25 (D8=a): kept as a Go module dependency for client-file/DB2
reads only — never imported into serving surfaces (`head/internal/surfaces/*`),
never copied into git.

- Source: <https://bnema.dev/forever-db> v0.2.0
- Code licence: **AGPL-3.0-or-later**. NOTICE: the module's source code is
  licensed under the GNU Affero General Public License v3.0 or later; the
  licence text is at <https://www.gnu.org/licenses/agpl-3.0.html>.
- Embedded definitions: **CC BY-SA 4.0** (unmodified, kept as its own layer);
  attribution: bnema.dev/forever-db contributors,
  <https://creativecommons.org/licenses/by-sa/4.0/>.
- Current use: not yet imported by the landed tree (`head/go.mod` requires no
  `bnema.dev/forever-db`; `head/internal/pipeline/client` reads the held client
  export SQLite read-only via `modernc.org/sqlite`). If adopted for
  client-file/DB2 reads, this notice governs and the module must never be
  imported into serving surfaces.

## InFlight flight durations — `world:inflight` sidecar layer

Measured flight-duration defaults (`Defaults.lua`) from the InFlight addon,
loaded into the `flight_durations` PostgreSQL sidecar table and served read-only
at `GET /api/v1/travel/flights` under layer label `world:inflight`.

- Project: `LudiusMaximus/InFlight`
- Source: <https://github.com/LudiusMaximus/InFlight>
- Pinned commit: `38c6a71a612f9dc0b0fa756f985bc518f21d36e4` (pinned input held
  locally outside git; recorded 2026-12-28).
- Input pins: `Defaults.lua` sha256
  `5ca83a5650f13aca1643ece94e955e641c485833ca3d6d01056b1015320ce8dd`
  (480,453 bytes); `LICENSE` sha256
  `e5f058cf153f069d5b93e3742b8b9ea1013e0ba4a5248bc60414b954699ed4e3`.
- License: **MIT**. Copyright notice and permission notice reproduced verbatim
  from the pinned `LICENSE`:

```text
MIT License

Copyright (c) 2009-2024 TotalPackage, 2022 Deranjata, 2025-2026 LudiusMaximus

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

- Scope and semantics: numeric `(TaxiNode, TaxiNode)` durations only. For
  Forever (`WOW_PROJECT_CAMELOT`) InFlight applies `global_classic` first and
  then overwrites per faction from `global_forever` (`ApplyEraTable`). Shared
  cross-faction `(from_node, to_node)` pairs are collapsed by `min` seconds.
  Named gossip string-keyed entries (e.g. `["Nighthaven"]`) are skipped. Only
  real InFlight durations are imported (`estimated = false` on every row); no
  geometric flight-time estimates are imported. The Lua source file and addon
  code are not committed to git; `head/cmd/inflightload` reads the pinned local
  file, verifies its sha256, and writes only the sidecar tables.

## CMaNGOS classic-db — interior NPC spawn positions

Interior dungeon NPC spawn positions projected from CMaNGOS classic-db
`creature` spawn positions onto client-extracted floor maps.

- Source repository: <https://github.com/cmangos/classic-db>
- Commit imported: `c68b2b7a3a97381fc28310549fcd1949fffc32a9`
- Data read: `creature` spawn positions (`map`, `position_x`, `position_y`,
  `position_z` — note SQLite columns `x, y, z`) for dungeon maps, projected
  to map percentages inside our lossless Source Vault (`source_records`) and
  Wikidata Assertion Ledger (`statement_assertions`) with canonical
  projection as additive `npc_spawn` `interior_points` statements (never
  overwriting `world:questie` or `world:polestar` rows).
- License: GNU General Public License v3.0 (`GPL-3.0`, repository `LICENSE`
  at that commit — compatible with AGPL-3.0 distribution with attribution).
- Attribution: Map NPC spawn positions: data from CMaNGOS classic-db (https://github.com/cmangos/classic-db, GPL-3.0), commit c68b2b7a3a97381fc28310549fcd1949fffc32a9.

## pfQuest — classic interior map coordinate bounds

- Source repository: <https://github.com/shagu/pfQuest>
- Commit imported: `104f35678ca39ab1fb78b655f815cc7016f5e0c8`
- Data read: `toolbox/client-data.sql` `WorldMapArea_vanilla` /
  `WorldMapArea_turtle` rows (`x_min`, `y_min`, `x_max`, `y_max` world
  bounds per `mapID`) used only to project CMaNGOS world spawn coordinates
  onto map-percentage coordinates for client-extracted floor maps. No map
  images, textures, or prose copied from `pfQuest`.
- License: **MIT**. Full verbatim license text from the pinned `LICENSE`:

```text
MIT License

Copyright (c) 2017-2021 Eric Mauser (Shagu)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## WhatItDrops — WoW: Forever NPC loot tables

- Source repository: <https://github.com/SokratisV/WhatItDrops>
- Commit imported: `c57f44bf9a47983972a80bf13f4d543580f7940d`
- Data read: the `_Forever.toc`-loaded Vanilla loot partitions
  (`WhatItDrops_*_Vanilla.lua`) and `WhatItDrops/Data/Forever/` data tables —
  NPC-specific drop entries only (generic world-drop tail excluded from
  canonical NPC loot projection, retained only in lossless raw vault
  archive), layered alongside and never overwriting client DB2 or existing
  `annot:foreverfraddons` statements.
- License: GNU General Public License v3.0 (`GPL-3.0`), incorporating
  upstream CC BY-SA 4.0 and MIT notices preserved verbatim below.
- Upstream `LICENSE-DATA.txt` notice, reproduced verbatim in full:

```text
WoW: Forever data in WhatItDrops: credits and licences
========================================================

The WoW: Forever loot data (WhatItDrops_*/WhatItDrops_*_Vanilla.lua and WhatItDrops/Data/Forever/)
is the CMaNGOS classic-db (https://github.com/cmangos/classic-db, GNU GPL v3) resolved into drop
chances, with the following laid over it. WhatItDrops as a whole is distributed under the GNU GPL v3.

1. Drop Tables (https://github.com/valcheffnet/DropTables): kill, loot and skinning counts recorded
   by players on WoW: Forever. Data under CC BY-SA 4.0 (https://creativecommons.org/licenses/by-sa/4.0/).
   Credit: "Forever Drop Tables contributors, https://github.com/valcheffnet/DropTables".
   Changed by WhatItDrops: the counts were turned into drop chances per kill (lootable/kills x
   drops/opened) for creatures with at least 20 opened corpses (skinning: 10 skinned corpses), and
   merged with the CMaNGOS chances as described in tools/forever_overlay.py.
   CC BY-SA 4.0 material may be adapted under the GNU GPL v3 (Creative Commons' compatible-licence
   list); the Drop Tables data itself stays under CC BY-SA 4.0.

   The Drop Tables data includes counts imported from these sources, whose notices follow:

   - Blackthornes Farmer, harvested on the WoW Forever beta (https://github.com/Blackthornes/Blackthornes_Farmer/blob/43bc5ee7dada13896b358b33e6533182c36dbff0/Data/Data_Harvested.lua), MIT
     Copyright (c) 2026 Blackthornes
     MIT License

     Copyright (c) 2026 Blackthornes

     Permission is hereby granted, free of charge, to any person obtaining a copy
     of this software and associated documentation files (the "Software"), to deal
     in the Software without restriction, including without limitation the rights
     to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
     copies of the Software, and to permit persons to whom the Software is
     furnished to do so, subject to the following conditions:

     The above copyright notice and this permission notice shall be included in all
     copies or substantial portions of the Software.

     THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
     IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
     FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
     AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
     LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
     OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
     SOFTWARE.

   - EG Link output, recorded by players on WoW Forever (https://github.com/JIVESCORP/eg-link-output-wowf/tree/ced12408f51b219f3a26536b97b88e49bf97fe59/data/wowf), CC BY 4.0
     Efficient Games, https://efficient.games
     Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0
     (https://creativecommons.org/licenses/by/4.0/). Drop Tables changed it: only corpses looted solo and
     corpses skinned without the Bountiful Harvest perk on the live servers, without quest items and items
     the server doesn't show, summed over the builds and turned into Drop Tables counts.

   - Everloot's public corpus, recorded by players on WoW Forever (https://everloot.app/database), CC BY-SA 4.0
     Everloot contributors, https://everloot.app
     Data from Everloot (https://everloot.app), CC BY-SA 4.0. Drop Tables changed it: only the loot and
     skinning windows of creatures, without quest items, counted per install and turned into Drop Tables
     counts, with names, levels and places from the NPC sightings.

2. ForeverDB (https://github.com/foreverfraddons/forever-db), GNU GPL v3: the names of items and
   creatures only WoW: Forever has, the item objectives of Forever's quests and which faction
   each quest is for, the names of objects in each client language, and the list of items and
   quests Forever never implemented (build 2026-12-26).

3. LibForeverLoot (https://github.com/Danpiel/LibForeverLoot, build 1.60.1.71619), MIT licence, copyright (c) 2026
   Danpiel: the bosses of WoW: Forever's dungeons and raids and what players saw them drop.
   Its counts come from these sources:
   - Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0
     (https://creativecommons.org/licenses/by/4.0/): EG Link output for WoW Forever
     (https://github.com/JIVESCORP/eg-link-output-wowf).
   - The players of the guild Chain Reaction (https://cr.danpiel.net), MIT licence.
   Changed by WhatItDrops: used only for drops the sources above give no chance for, and merged with
   the Drop Tables counts as described in tools/forever_bosses.py. Drops LibForeverLoot lists without
   a chance are used only where ForeverDB or Drop Tables lists them too.

   MIT License (LibForeverLoot, Copyright (c) 2026 Danpiel; and AllTheThings, Copyright (c) 2026
   AllTheThings WoW Addon, https://github.com/ATTWoWAddon/AllTheThings, whose boss loot lists reach
   this data through ForeverDB and LibForeverLoot)

   Permission is hereby granted, free of charge, to any person obtaining a copy of this software and
   associated documentation files (the "Software"), to deal in the Software without restriction,
   including without limitation the rights to use, copy, modify, merge, publish, distribute,
   sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is
   furnished to do so, subject to the following conditions:

   The above copyright notice and this permission notice shall be included in all copies or
   substantial portions of the Software.

   THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT
   NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
   NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM,
   DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT
   OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
World of Warcraft and related names are trademarks of Blizzard Entertainment. WhatItDrops is not
affiliated with Blizzard Entertainment or with any of the projects above.
```

## ForeverDB.net quest item drop rates via dondata

Quest-item drop rates measured on WoW Forever by ForeverDB players
(minimum 20 corpses per reported NPC, up to 3 NPCs per item — chances
stored per 10,000 and sample counts kept as qualifiers). Origin family is
grouped under `foreverdb` in our provenance ledger so repackaged copies
are never double-counted as independent corroboration.

- Wrapper source repository: <https://github.com/WoW-Forever-Addons/dondata>
  at commit `a80770af74df65d792ba428e3476adfd2f9839db` (MIT code; data
  GPL-3.0).
- Upstream origin repository: <https://github.com/foreverfraddons/forever-db> /
  `https://foreverdb.net` (`Data/QuestRates.lua` — GPL v3 with ForeverDB
  GPL-3.0 §7(b) additional attribution term).
- License: GPL-3.0 with the ForeverDB GPL-3.0 §7(b) additional attribution
  term. Required verbatim attribution: "Data from ForeverDB.net (https://foreverdb.net)".
- Verbatim dondata header credit lines:

```text
(No NOTICE file found in dondata tree; verbatim required credit string from Quest_Rates.lua lines 1-3 is retained: `"Data from ForeverDB.net (https://foreverdb.net)"` and `"Data: ForeverDB.net (https://foreverdb.net), build 1.60.1.71619. Reuse requires this credit: see NOTICE.txt (GPL-3.0 section 7(b))."`)
```

## OneForAll - Forever — Camping object and crafting-station data (limited scope)

- Source repository: <https://github.com/smoergi/OneForAll_Forever>
- Commit imported: `6d12ea17559a5cc282dda002a30846e5e505c62a`
- Data read: **ONLY** `OneForAll/ExtraData.lua` (`CAMPING_PROFESSIONS` 38
  camp object records across 12 professions) and
  `OneForAll/Data/ProfessionTools.lua` (`RECIPE_STATION` recipe-to-station
  mapping). Explicit scope note: OneForAll's loot chance tables, quest
  chain tables, maps/art, and other datasets are **not** imported; only
  these narrow Camping/station tables are ingested. Font and other
  OneForAll assets are not redistributed in this repository.
- License: `GPL-3.0-or-later` (`Copyright (C) 2026 Smoergi` — see
  `OneForAll/README.txt` License section: "either version 3 of the License,
  or (at your option) any later version").
- Upstream ProfessionDB / LibProfessionDB notice covering the
  recipe-station derivation, reproduced verbatim in full:

```text
OneForAll includes a reduced data extract derived from ProfessionDB / LibProfessionDB for WoW Forever.
Only the Merchant's Favor recipes used by OneForAll are included.

MIT License

Copyright (c) 2026 Pimptasty

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
