# NOTICE

Third-party artefacts this repository reads, and what may be said about
them. Code licences live in each package (`vendor/MANIFEST.json` + the
package's own `NOTICE`/licence files); this file covers the **data** the
project renders and the limits on it.

## The repository

- `LICENSE` — GNU Affero General Public License v3.0 or later. `data/` and
  `site/render/` declare AGPL-3.0-or-later.
- `wow_forever.db` and the read model built from it are this repository's
  own build (`data/importer/scripts/wow_world_db_build.py`,
  `data/importer/scripts/wow_read_build.py`), derived from the pinned
  1.60.1.71427 client-tables export. They carry no third-party code.

## NPC roster, spawn points and npc-kind drops — Polestar forever-db

Source: `polestar` forever-db, version `2026.11.2` (client build
`1.60.1.70888`, datapackage producer commit
`4e1cd841c94d41348635d7c67a7280c8ad9960c5`), shipped in the polestar
repository (https://github.com/fitzforge/polestar).

- `data/npc.jsonl`, `data/spawn.jsonl`, `data/item_source.jsonl` are
  **GPL-3.0-only** (the dataset's own `LICENSE` and `datapackage.json`).
  The dataset's own layer — `mechanic`/`step`/`note`, schemas, corrections
  and this documentation — is **CC BY 4.0**.
- The dataset's `NOTICE.md` credits its sources: **EG Link**
  (https://github.com/JIVESCORP/eg-link-output-wowf, data from Efficient
  Games, https://efficient.games, **CC BY 4.0**), **CMaNGOS classic-db**
  (GPL-3.0), **VMaNGOS** values through pfQuest and **ForeverTDB**
  (GPL-2.0), **QuestieDB** (credited per its maintainer), **pfQuest**
  (MIT), and the World of Warcraft: Forever client tables.
- The project's planned data file
  `wow-sync/databases/polestar/data/forever/npc-vendors.json` is a derived
  reduction of those three tables plus the EG Link vendor snapshot below.
  It is sha-pinned at build; a byte that disagrees with the declaration
  refuses the build rather than rendering.

The dataset's own words are limited to names, titles and the quest
objective lines its corrections carry. **Those are © Blizzard
Entertainment** and are not covered by GPL-3.0 or CC BY 4.0 for the
dataset's authors. Nothing in this notice grants a licence to game text,
game assets or the client.

## Vendor stock — EG Link vendors snapshot

Source: `wow-sync/databases/eg-link-output-wowf`,
commit `cc1a3c7a35079b9d1b5e4fdbbd742d7fbaad036a` (2026-12-14), build
`1.60.1.71346`, 8 sources, collected 2026-12-09..14.

- `data/wowf/1.60.1.71346/vendors.json` is **CC BY 4.0**. The file's own
  `meta` records: "Data from Efficient Games
  (https://efficient.games), licensed under CC BY 4.0."
- The project's data file reduces this snapshot to the 177 vendor NPCs /
  2,731 entries it carries at that build, with per-standing prices,
  barter, cost items and limited-stock flags exactly as recorded. A
  standing the snapshot did not observe is a named absence, never `0c`.

## Vendored code and tools

`vendor/MANIFEST.json` is the pin-and-licence record for every vendored
package and clone this tree reads or runs. Each entry names its upstream,
revision, licence and files; `testing/vendor_gate.py` refuses an unpinned
or unallowed-licence entry by name. The cookbooks under `docs/cookbooks/`
credit the upstream tools they run; those tools are cloned at a pinned
commit, not vendored.

## No game assets

No game assets (models, textures, audio, DBC/DB2/CASC extracts) are
committed. Client data is host-local and never lands in version control.