# World-layer spike: QuestieDB Forever import

Date: 2026-12-22. Decision (owner-approved, 2026-12-22): the `world` layer
comes from QuestieDB's Forever flavor. pfQuest is rejected (archived,
1.12-only data, breaks our build pin). This spike proves the import path
only — no public display, UI, server wiring, or ask-engine changes.

## Source pin (recorded honestly)

| | |
| --- | --- |
| Source | QuestieDB, <https://github.com/Questie/QuestieDB> |
| Clone (outside the repo) | `/home/ian/notthott-external/questiedb` |
| Full commit SHA | `5a68449a377a079b5266ded5ce8bcc132586de17` |
| Short SHA / output DB | `5a68449a377a` → `/home/ian/notthott-data/world-questie-5a68449a377a.sqlite` |
| Retrieved at | `2026-12-22T17:16:48.766287+00:00` |
| QuestieDB Forever DBC target (`target_build` on every row) | `1.60.1.69893` |
| QuestieDB researched UI source | `1.60.1.69913` |
| Our client export | `1.60.1.71542` (`/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`) |

**Pin mismatch:** QuestieDB's Forever data targets build `1.60.1.69893`;
our client export is the later `1.60.1.71542`. Same 1.60.1 line, different
build. The importer stamps `target_build='1.60.1.69893'` on every row and
does not silently adjust IDs or coordinates across the gap. Coverage below
is measured, not assumed.

Licensing: see `THIRD_PARTY-NOTICES.md`. QuestieDB files are never vendored
into this repo and the extracted SQLite stays private outside git
(`*.sqlite` is gitignored; the DB lives in `/home/ian/notthott-data/`).

## Importer

- Code: `toolkit/notthott/world_questie.py` (stdlib-only Lua table parser +
  SQLite writer). Field indices are read from each file's own `*Keys` block,
  not hard-coded.
- CLI: `notthott world-import` (`--source-dir`, `--out`, `--source-commit`,
  `--client-db`, `--retrieved-at`). Default output is
  `/home/ian/notthott-data/world-questie-<short-sha>.sqlite`; an existing
  output file is replaced.
- Parses `data/Forever/forever{Quest,Npc,Object,Item}DB.lua` at the pinned
  commit. Entries that fail to parse, or whose name is missing/not a string,
  are skipped, stored in `skipped_rows`, and printed in the report — no
  silent drops. Parser recovery resyncs at the next entry so one bad row
  cannot lose the rest of a file.
- **Corrections are not applied in this spike.** `src/corrections/Forever`
  (and the legacy/generated/trace layers QuestieDB folds in at runtime) are
  out of scope here; what was imported is the raw `data/Forever` tables.
  Applying corrections is follow-up work.

### Schema and field derivations

Every table carries provenance columns: `source='world:questie'`,
`source_commit` (full SHA above), `target_build='1.60.1.69893'`,
`retrieved_at`.

| Table | Columns (beyond provenance) | Derivation |
| --- | --- | --- |
| `quests` | `id, title, level, zone, objective_text, description, starts, ends, giver_npcs, finisher_npcs` | `title=name`; `level=questLevel` (fallback `requiredLevel`); `zone=zoneOrSort` raw int (>0 AreaTable ID, <0 QuestSort ID — not name-resolved); `objective_text` = joined `objectivesText`; `description` = `triggerEnd` text if present, else the same `objectivesText`; `starts`/`ends` = raw `startedBy`/`finishedBy` tables as JSON; `giver_npcs`/`finisher_npcs` = creature lists from those tables |
| `npcs` | `id, name, zone, spawns, level` | `zone=zoneID`; `spawns` = JSON object `{zoneID: [[x,y], …]}`; `level` = text range `min-max` (single value when min=max) |
| `objects` | `id, name, zone, spawns, quest_ids` | `zone=zoneID`; `quest_ids` = sorted union of `questStarts`/`questEnds` as JSON |
| `items` | `id, name, quest_ids` | `quest_ids` = sorted union of `questRewards`, `relatedQuests`, and `startQuest` (when present) as JSON |
| `quest_relations` | `quest_id, relation_type, related_quest_id` | From quest fields: `preQuestGroup→pre_quest_group` (110), `preQuestSingle→pre_quest_single` (2,341), `childQuests→child_quest` (43), `inGroupWith→in_group_with` (204), `exclusiveTo→exclusive_to` (632), `nextQuestInChain→next_in_chain` (1,431), `parentQuest→parent_quest` (42); breadcrumb/availability fields produced no rows at this commit |
| `skipped_rows`, `import_meta` | skip ledger / run metadata | Also provenance-stamped |

List-valued columns (`starts`, `ends`, `spawns`, `quest_ids`, `giver_npcs`,
`finisher_npcs`) are JSON text (`NULL` when the source field is `nil`).

## Results: imported vs skipped

Imported 2026-12-22 from commit `5a68449…` into
`/home/ian/notthott-data/world-questie-5a68449a377a.sqlite` (8.5 MB).

| Table | Imported rows | Raw `[id] =` entries in source file | Skipped |
| --- | --- | --- | --- |
| `quests` | 4,244 | 4,244 | 0 |
| `npcs` | 10,119 | 10,119 | 0 |
| `objects` | 6,645 | 6,645 | 0 |
| `items` | 14,889 | 14,889 | 0 |
| `quest_relations` | 4,803 | — (derived) | 0 |

Zero skips is a measured result, not an assumption: imported counts equal
the raw entry counts in each source file (`grep -c '^\[<id>\] ='`), and
`skipped_rows` is empty. The synthetic-fixture tests prove the skip path
(malformed entry + non-string name are reported and later entries still
import).

Completeness within the imported data (honest gaps, kept as `NULL`/empty):

- 592 quests have no `objectivesText` (`objective_text` is `NULL`).
- 527 quests have no creature giver; 296 have no creature finisher (they may
  start/end by object or item instead — see `starts`/`ends` JSON).
- 2,599 NPCs have no spawns and zone `0`; 1,749 objects have no spawns.

## Coverage vs client export `wowf-1.60.1.71542.sqlite`

Note: the task card quoted 6,635 client `QuestV2` rows; the export on disk
actually measures **6,715 distinct `QuestV2.ID` rows**. The measured number
is used below.

| World table | Client table | World rows | Client rows | Matched | World-only | Client-only |
| --- | --- | --- | --- | --- | --- | --- |
| `quests` | `QuestV2` | 4,244 | 6,715 | 3,535 | 709 | 3,180 |
| `npcs` | `Creature` | 10,119 | 190 | 86 | 10,033 | 104 |
| `objects` | `GameObjects` | 6,645 | 1,526 | 642 | 6,003 | 884 |
| `items` | `Item` | 14,889 | 32,080 | 14,874 | 15 | 17,206 |

Reading the cross-checks honestly:

- Quests: 3,535 of 4,244 world quest IDs exist in the client export; 709
  world quest IDs are not in this client build's `QuestV2`, and 3,180 client
  quests have no world row. Given the 69893→71542 pin gap, neither side is
  treated as wrong — but no consumer may assume ID parity across builds.
- `Creature`/`GameObjects` in a DBC-style export are thin supplements
  (190 / 1,526 rows), so most world NPCs/objects being "world-only" there is
  expected and says little about validity; the client cross-check is still
  recorded because it is what the export contains.
- Items overlap almost completely (14,874 of 14,889 world items in `Item`).

## Known limits

- **Incomplete objectives for Forever-new content.** QuestieDB's own docs
  (`docs/forever.md`) state the adopted Forever set "is not complete new
  Forever content" and that the generated delta-base "does not supply
  complete objectives, restrictions or other gameplay behavior". The 592
  quests with no objective text above are the visible edge of that.
- **Raw tables only.** Corrections (`src/corrections/Forever`, incl.
  generated delta-base and trace layers) are not applied; values are the
  raw `data/Forever` tables at the pinned commit.
- **Build pin gap** (69893 data vs 71542 client) as above; spawns/zone IDs
  are imported as-is with no coordinate conversion re-applied.
- Zone is a raw ID (AreaTable or negative QuestSort), not a resolved zone
  name; resolving names against our export is follow-up work.
- Historically-licensed-unclear corpus: see `THIRD_PARTY-NOTICES.md`. The
  private DB must not be published or committed.

## Re-run instructions

```sh
# 1. External clone (never inside the repo):
git clone https://github.com/Questie/QuestieDB.git /home/ian/notthott-external/questiedb
cd /home/ian/notthott-external/questiedb && git rev-parse HEAD   # record full SHA

# 2. Import (writes the private SQLite; prints the JSON coverage report):
cd /home/ian/projects/notthott/toolkit
.venv/bin/python -m notthott world-import \
  --source-dir /home/ian/notthott-external/questiedb \
  --client-db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite
# -> /home/ian/notthott-data/world-questie-<short-sha>.sqlite

# 3. Tests (synthetic fixture only; no real QuestieDB data in tests):
.venv/bin/python -m unittest tests.test_world_questie -v
```

## Verification

- `tests/test_world_questie.py`: 5 synthetic round-trip/skip/coverage/CLI
  tests pass; no real data in tests.
- Full suite (`.venv` python with test extras): 159 tests, OK, none skipped.
- Real import cross-checked: imported counts == raw entry counts per file;
  provenance columns verified distinct-stamped on every table.
- Not verified: correctness of QuestieDB's data itself, corrections
  application, zone-name resolution, or any display/server integration
  (all out of scope for this spike).
