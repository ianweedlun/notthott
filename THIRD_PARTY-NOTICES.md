# Third-party notices

## QuestieDB (Questie) — world-layer data source

The private `world` layer (see `WORLD-LAYER-SPIKE.md`) is imported from the
Forever flavor of [QuestieDB](https://github.com/Questie/QuestieDB),
a project of the Questie team. No QuestieDB files are vendored into this
repository and no QuestieDB database is committed to git: the
importer reads an external checkout and writes a private SQLite database
outside the repo. Short sample values taken from that import — quest, NPC and
object names and objective texts, with record facts such as IDs, levels, zone
IDs, links between records (quest givers, finishers, chains and objective
targets), spawn coordinates and spawn summaries — are quoted in project
documents (briefs, spikes and QA reports) as examples, fixtures and evidence,
including `QUEST-SLICE-BRIEF.md`, `QA-UX-ROUND-05.md`,
`MAPS-AND-GRAPHICS-BRIEF.md` and `MAP-ART-SPIKE.md`, and one quest title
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
  `1.60.1.71542`; both are recorded as-is (see `WORLD-LAYER-SPIKE.md`).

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
