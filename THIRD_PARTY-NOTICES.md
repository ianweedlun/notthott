# Third-party notices

## QuestieDB (Questie) — world-layer data source

The private `world` layer (see `WORLD-LAYER-SPIKE.md`) is imported from the
Forever flavor of [QuestieDB](https://github.com/Questie/QuestieDB),
a project of the Questie team. No QuestieDB files are vendored into this
repository and no QuestieDB database is committed to git: the
importer reads an external checkout and writes a private SQLite database
outside the repo. Short sample values taken from that import — quest, NPC and
object names and objective texts, with IDs, levels, zone IDs, quest-giver and
finisher links and spawn summaries, used as acceptance fixtures and as QA
probe evidence — are quoted in project documents, including
`QUEST-SLICE-BRIEF.md` and `QA-UX-ROUND-05.md` (and earlier reports where a
probe needed them), and one quest title appears in a
`toolkit/notthott/server.py` docstring. Those are sampling for tests, QA and
provenance, not a redistribution of the dataset, and this notice does not
claim a complete list of every quoted value.

- Source repository: <https://github.com/Questie/QuestieDB>
- Commit imported for this spike:
  `5a68449a377a079b5266ded5ce8bcc132586de17` ("chore(release): bump version to 1.1.16")
- Data read: `data/Forever` (`foreverQuestDB.lua`, `foreverNpcDB.lua`,
  `foreverObjectDB.lua`, `foreverItemDB.lua`) at that commit; the v2 import
  (corrections + typed links) additionally reads `src/corrections/Forever/**`
  and the enum tables, at the same commit.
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
values committed to this repository are the short quoted samples noted above
(acceptance fixtures and QA probe evidence in project documents, and the same
samples in git history); anything derived from QuestieDB by a consumer must be
obtained from QuestieDB under its own terms (see the `LICENSE.md` and
`PROVENANCE.md` at the pinned commit above).
