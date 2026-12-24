# World-layer spike v2: QuestieDB Forever corrections + typed quest fields

Date: 2026-12-22. Answers docs/evidence/QUEST-SLICE-BRIEF.md §11 items 2 and 3
(owner-approved separate card; v1 ships raw tables with visible gaps).
Importer-only: no server, UI, ask, sketch, or validation changes. The v1
database and the current server continue to work against the v2 file
(smoke-checked: quest detail and search respond; all v1 columns/tables
are preserved).

This report quotes only IDs and counts from the world layer, never
world-layer values (names, objective text, coordinates).

## Source pin (unchanged from v1)

| | |
| --- | --- |
| Source | QuestieDB, <https://github.com/Questie/QuestieDB> |
| Clone (outside the repo) | `/home/ian/notthott-data/questiedb-clean-5a68449a377a` (fresh clean clone at the pin) |
| Full commit SHA | `5a68449a377a079b5266ded5ce8bcc132586de17` |
| Retrieved at | `2026-12-22T19:22:47.003299+00:00` |
| `target_build` (every row) | `1.60.1.69893` |
| Output DB | `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (10.4 MB, private, never in git) |
| v1 DB | `/home/ian/notthott-data/world-questie-5a68449a377a.sqlite` — untouched (never overwritten; the importer now refuses the v1 default path) |

The clone was fetched before the import: upstream `HEAD` is still the v1
commit, so the pin and `target_build` are unchanged (no new commit to
record). Our client export remains the later `1.60.1.71542`; the build
gap is recorded on every row as in v1, never silently adjusted.

**Clean-checkout hardening (new in v2):** the importer refuses to stamp a
commit SHA when the QuestieDB checkout is dirty (`git status
--porcelain` non-empty), instead of labelling edited data with an
unchanged commit. This run recorded `source_worktree_clean=true` in the
report JSON and in `import_meta`. A non-git source directory (synthetic
fixtures) cannot be checked and is recorded as such.

## What was applied

Static correction layers in upstream order, applied to entities present
in the raw `data/Forever` tables: inherited legacy baseline (Era window)
— within it the generated sets (`classicQuestReputationFixes`,
`itemStartFixes`, loadOrder 2) **before** the authored `classic*Fixes`
(loadOrder 11; `register.lua`: `band = generated and 1 or 10`, so hand
fixes win) → generated
delta-base → generated traces (entity + relation) → authored Forever
fixes. Correction semantics mirror upstream `tablePatch`: plain
replacement, `_add`/`_remove` merges (flat lists deduped in order;
grouped fields `startedBy`/`finishedBy`/`objectives` merged per group;
spawn/waypoint maps merged per zone; `triggerEnd` atomic), the
item-start layer's `noOverwrites` option, and `0` as the explicit
"no quest" sentinel on single-ID fields (no relation row is produced).
`[key] = nil` in a correction literal is a no-op (Lua: the key never
enters the table); `{}` is the delete. An empty `reputationReward`
table is therefore stored as NULL, not `'[]'`.
Dotted enum constants (`zoneIDs.*`, `raceIDs.*`, `factionIDs.*`,
`sortKeys.*`, flags, professions, icons, phases, waypoint presets) are
resolved from the checkout's own `src/corrections/enum` tables; `l10n(...)`
is the identity on the enUS string, as upstream compat does. Enum
resolution failures skip only that entry and are recorded.

Per-layer counts (`seen` = entries parsed in the static provider;
`applied` = entity present in raw base; `changed` = entry value actually
differed after application; `absent` = entity ID not in the raw tables,
counted and **not** materialised as a new row — see Limits):

| Layer (provider) | Entity | Seen | Applied | Changed | Absent | Parse errors |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| legacy `classicQuestReputationFixes:Load` | quests | 4,254 | 4,242 | 3,706 | 12 | 0 |
| legacy `itemStartFixes:LoadAutomaticQuestStarts` (no-overwrites) | items | 452 | 202 | 202 | 250 | 0 |
| legacy `classicQuestFixes:Load` | quests | 1,844 | 1,831 | 1,798 | 13 | 0 |
| legacy `classicNPCFixes:Load` | npcs | 985 | 982 | 964 | 3 | 0 |
| legacy `classicItemFixes:Load` | items | 405 | 395 | 391 | 10 | 0 |
| legacy `classicObjectFixes:Load` | objects | 139 | 118 | 114 | 21 | 0 |
| generated `foreverBaseNpc:Load` | npcs | 5,839 | 407 | 407 | 5,432 | 0 |
| generated `foreverBaseObject:Load` | objects | 636 | 4 | 4 | 632 | 0 |
| generated `foreverBaseQuest:Load` | quests | 1,738 | 60 | 60 | 1,678 | 0 |
| generated `foreverBaseItem:Load` | items | 11,099 | 2,021 | 2,021 | 9,078 | 0 |
| traces `foreverQuestTraces:Load` | quests | 5,063 | 3,278 | 1,548 | 1,785 | 0 |
| traces `foreverNpcTraces:Load` | npcs | 9,037 | 6,659 | 160 | 2,378 | 0 |
| traces `foreverItemTraces:Load` | items | 9,848 | 7,337 | 1,653 | 2,511 | 0 |
| traces `foreverObjectTraces:Load` | objects | 1,517 | 840 | 2 | 677 | 0 |
| traces `foreverQuestRelationTraces:Load` | quests | 216 | 57 | 57 | 159 | 0 |
| authored `foreverQuestFixes:Load` | quests | 1,953 | 351 | 276 | 1,602 | 0 |
| authored `foreverNPCFixes:Load` | npcs | 665 | 134 | 118 | 531 | 0 |
| authored `foreverObjectFixes:Load` | objects | 206 | 24 | 23 | 182 | 0 |
| authored `foreverItemFixes:Load` | items | 316 | 86 | 84 | 230 | 0 |

Totals per entity (all layers): quests 9,819 entries applied / 7,445 row
changes / 5,249 absent-ID entries; npcs 8,182 / 1,649 / 8,344; objects
986 / 143 / 1,512; items 10,041 / 4,351 / 12,079. Zero parse errors and
zero skipped rows in the final run. (An early run silently truncated the
authored quest layer at a `--[[ ]]` block comment; the parser now skips
block comments properly — guarded by a synthetic-fixture test — and the
counts above are from the corrected run. Authored quest `seen` 1,953 vs
1,954 entry-shaped lines in the file: the difference is one entry inside
a block comment.)

Skipped, by design and recorded in `import_meta`/`corrections` report:

- **Dynamic providers** (faction/character-dependent; no single
  faction-neutral value exists to materialise): legacy
  `LoadFactionFixes` (quest/npc/object/item), authored `LoadDynamic`
  (quest/npc/object/item), and `foreverQuestDynamicTraces:LoadDynamic`.
- **Absent entities**: correction entries whose ID is not in the raw
  `data/Forever` tables (counts above). Mostly generated delta-base and
  trace rows for Forever-new entities; v2 does not invent rows from
  partial delta records (see Limits).

`import_meta` carries a `corrections_applied` summary row plus one
`corrections_applied:<file>:<function>` row per layer with the counts
above, and a `source_worktree_clean` row.

## Typed quest fields (new in v2; raw columns kept)

Schema keys were read from the data files (`itemKeys`, `questKeys`) to
name these correctly; the card's shorthand (`rewards`, `startItem`/
`requiredItem`) corresponds to the item-side keys `questRewards`,
`relatedQuests`, `startQuest`, and the quest-side keys `objectives`,
`objectivesText`, `reputationReward`, `sourceItemId`,
`requiredSourceItems`.

New typed link tables replacing the merged-only view (the merged
`items.quest_ids` column is retained for v1 readers):

| Table | Source key | Rows | Distinct items | Distinct quests |
| --- | --- | ---: | ---: | ---: |
| `quest_rewards` | item `questRewards` | 2,978 | 2,139 | 1,819 |
| `related_quests_items` | item `relatedQuests` | 238 | 201 | 183 |
| `start_items` | item `startQuest` | 206 | 206 | 206 |

New quest columns (raw JSON/values post-correction; all v1 columns kept):

| Column | Source key | Non-NULL quests |
| --- | --- | ---: |
| `objectives_text_lines` | quest `objectivesText` (structured entries) | 3,654 |
| `objectives` | quest `objectives` (raw structured field) | 2,613 |
| `reputation_reward` | quest `reputationReward` | 2,644 |
| `source_item_id` | quest `sourceItemId` (0 stored as NULL) | 1,025 |
| `required_source_items` | quest `requiredSourceItems` | 115 |

`reputation_reward` non-NULL is genuinely 2,644: 1,599 quests have an
empty corrected table there, and those are stored as NULL (upstream
reads `{}` as removed), not as `'[]'` — so `IS NOT NULL` means a reward
exists. No quest stores `'[]'` in this column.

## Delta vs v1

Entity counts are unchanged (corrections modify rows, they do not add
or remove entities): quests 4,244; npcs 10,119; objects 6,645; items
14,889. Coverage vs the client export is therefore identical to v1
(quests 3,535 matched / 709 world-only / 3,180 client-only; items
14,874 / 15 / 17,206; npc/object client tables remain thin supplements
as in v1 §Coverage).

Rows differing from v1 on v1 columns (measured by joining the two
databases on ID):

| Table | Rows differing | Per-column differing counts |
| --- | --- | --- |
| quests | 727 | title 42, level 40, zone 67, objective_text 379, description 447, starts 152, ends 46, giver_npcs 133, finisher_npcs 45 |
| npcs | 835 | name 19, zone 400, spawns 794, level 32 |
| objects | 139 | name 6, zone 44, spawns 115, quest_ids 27 |
| items | 2,077 | name 1,658, quest_ids 423 |

`quest_relations`: 4,803 → 6,451 rows. Corrections populate four
relation types that were empty in the raw import (`breadcrumb` 220,
`breadcrumb_for` 215, `available_until_completed` 20,
`available_starting_with` 6) and grow `next_in_chain` (1,431 → 1,931)
and `exclusive_to` (632 → 1,157), among others. `in_group_with` is 202
(raw 204): the four relations a `[key] = nil` literal used to drop
(quests 558↔4822 and 915↔925, both directions) are present again.

**The 592 null-`objective_text` quests: 0 were filled by corrections.**
Measured join: none of the 592 v1-null quest IDs has objective text in
v2 (no static layer assigns `objectivesText` to them; the gaps are in
the corrected upstream data too, not only the raw tables). In the other
direction, 56 quests that had objective text in v1 have NULL in v2 —
corrections explicitly clear their `objectivesText`, and v2 honours the
clear rather than keeping the raw value. Net null count: 592 → 648.
Consumers must not describe v2 as "objectives completed"; the honest
statement is that corrections were applied everywhere they assign text,
and these 648 remain without any upstream objectives text.

## Limits / deferred to v3

- **No new entities from corrections.** Generated delta-base and trace
  providers contain tens of thousands of entries for IDs absent from
  the raw `data/Forever` tables (per-layer `absent` counts above;
  e.g. generated items 9,078 of 11,099). Upstream folds these into
  missing records during generation, but the delta rows are partial
  (they were authored against an effective baseline this importer does
  not carry), so v2 counts them and creates no rows. Entity counts
  therefore stay at the raw-table counts.
- **Dynamic layers skipped** (listed above): faction-split starters/
  finishers/reputation remain at their static values; a faction-neutral
  world layer cannot represent both branches honestly.
- **Objective-first hints ignored**: module-level
  `QuestieCorrections.*ObjectiveFirst` flags in the Lua files are
  consumer ordering hints, not entity data; not stored.
- **Parser subset**: literals, dotted enum constants, `l10n(...)`,
  unary/binary `+`/`-` over numbers/constants, line and block comments.
  Anything else fails that one entry (recorded in `skipped_rows`); the
  real run had none. `\ddd` escapes decode as bytes then strict UTF-8
  (invalid sequences skip the entry rather than garbling it); current
  upstream data contains none that failed.
- Build pin gap (69893 data vs 71542 client), raw zone IDs, and the
  historical licensing caveat are unchanged from v1 and are not
  addressed here. Zone-name resolution remains the separate §11.1 call.

## Re-run instructions

```sh
cd /home/ian/projects/notthott/toolkit
.venv/bin/python -m notthott world-import \
  --source-dir /home/ian/notthott-external/questiedb \
  --client-db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite
# -> /home/ian/notthott-data/world-questie-<short-sha>-v2.sqlite
# (refuses a dirty QuestieDB checkout; refuses the v1 default path)
.venv/bin/python -m unittest tests.test_world_questie -v
```

## Verification

- `tests/test_world_questie.py`: 9 synthetic-fixture tests pass (no real
  QuestieDB values in tests); covers correction ordering, the
  generated-before-authored legacy provider order, `[key] = nil` as a
  no-op (vs `{}` as the delete, with an empty `reputationReward` stored
  as NULL), `_add` merges,
  the `0` sentinel, no-overwrites item starts, enum/arithmetic/`l10n`
  resolution, block comments, `\ddd` UTF-8 decoding, dirty-worktree
  refusal, v1-overwrite refusal, typed links, and provenance on every
  table including the new ones.
- Full `.venv` suite green at this commit (verified in a clean detached
  worktree of the commit; the shared checkout carries sibling cards'
  uncommitted edits, so its count differs).
- Real import cross-checked: entity counts equal raw entry counts;
  per-layer `seen` counts match independent line/entry counts of the
  provider files; v1↔v2 join measured every delta number above;
  provenance columns are single-valued on every table.
- Not verified: correctness of QuestieDB's correction data itself;
  upstream Derived Passes (e.g. required-races inference) that run
  outside the static providers; any display/server consumption of the
  new typed tables (explicitly out of scope — v1 readers keep using the
  merged columns, which are unchanged in meaning).
