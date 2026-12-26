# RULES-V151-COOKBOOK-2026-12-26 — Oracle rules v1.5.1 recipe, self-test & promotion notes

Date: 2026-12-26
Owner ruling (2026-12-26, verbatim): **"Approve rules follow up"** (in direct reply to the proposal for
`npc.subname` `EG creature_details.title → Polestar` + ledger and prereq conflict-ledger logging).
Decider: owner. Recorded in `DECISIONS-LOG.md` (2026-12-26 entry) and `ORACLE.md`
(`## Field precedence table — subname & prereq ledger, rules v1.5.1`).
Implementation base commit: `b1fc96f19d098ed27692047296b3231db4869be8ece031af3e96015eda25caa0`.

## Rules home, pins & version

- **Rules home:** Go package `head/internal/pipeline/oracle` (`RulesVersion = "1.5.1"`, bumped from
  `"1.5"`). `zone.LevelRange.RulesVersion` therefore serializes `"1.5.1"` in `zone` `level_range` JSON.
  Zero Python files touched; legacy `toolkit/` untouched.
- **Target build pin:** `oracle.DefaultTargetBuild = "1.60.1.71619"` (CLI default).

## Exact v1.5.1 rules

### 1. `npc.subname` — `EG creature_details.title → Polestar subname` + conflict ledger
- `eglink.CreatureRow` adds `Title *string` loaded from `creature_details.enUS.json` `"title"` key
  (plain text without `<>` brackets; `eglink` standalone `ToStatements` unchanged and emits no
  `npc` `subname` rows — canonical `BuildToPG` synthesis in `oracle.go` is the sole writer).
- Winner: non-blank EG `Title` (`strings.TrimSpace(*Title) != ""`, value emitted via `rstrip`) on
  `world:eglink` (`addBase("npc", nid, "subname", rstrip(*ec.Title), eglink.Layer)`); else non-blank
  Polestar `Subname` on `world:polestar`. Blank `""` `subname` bases are never emitted.
- Conflict ledger: when both EG `title` and Polestar `subname` are non-blank and
  `rstrip(*ec.Title) != rstrip(*pn.Subname)`, emit
  `addConflict("npc", nid, "subname", eglink.Layer, polestar.Layer, rstrip(*pn.Subname))`:
  conflict statement `layer` = `world:polestar`, `value_json` = Polestar loser string, and
  `conflict_with_layer` qualifier = `"world:eglink"` (identical layer convention to `npc.name`
  conflicts). Since EG wins whenever non-blank, any logged `subname` conflict has EG winner and P loser.

### 2. `quest.prereq` — Polestar winner UNCHANGED + Questie conflict ledger
- Base winner unchanged: Polestar `quest_prereq` only (`polestar.Layer`, sorted `pr.Pre`, unchanged
  `prereqOut` `{breadcrumb, mode, quest}` shape). EG prereqs remain ignored; Questie is never used as
  base or fill. When `pPrereqs[qid]` is empty: no base row and no conflict row.
- Questie comparison edges read from **already-loaded** `qData.QuestRelations` in `BuildToPG`
  (`questie/` package untouched). Relation kinds: **`pre_quest_single` and `pre_quest_group`** only
  (`breadcrumb` and all other kinds excluded).
- **Negative/non-positive IDs excluded:** `rel.Related <= 0` filtered out — excludes the `-4962` /
  `-4963` encoding artifacts in `pre_quest_group` found by fry `t_791e441b` and any `0` IDs; none are
  ever written to conflict values.
- Dedupe and order: deduped by quest ID preferring `pre_quest_single` when an ID appears in both
  kinds; sorted by ID ascending. Conflict `value_json` is a JSON array of `prereqOut` objects with
  `Breadcrumb: false`, `Quest: id`, and **`Mode` = exact Questie relation kind string**
  (`"pre_quest_single"` or `"pre_quest_group"` — deliberately NOT Polestar's `"any"`/`"all"`
  vocabulary, so `mode` is self-describing and non-inventive).
- Comparison: ID sets of Q positive pre IDs vs P `pr.Pre` IDs (ignores `mode`/`breadcrumb` flag
  differences alone). Emitted only when all three hold: P base prereqs are non-empty (`len(prs) > 0`),
  Q's positive pre-ID set is **non-empty** (`len(qSet) > 0` after `id <= 0` filtering), and the two ID
  sets differ: `addConflict("quest", qid, "prereq", polestar.Layer, questie.Layer, qVal)` → conflict
  `layer` `world:questie`, `conflict_with_layer` qualifier `"world:polestar"`.
- **Q-empty is missing, not conflicting:** when Q has no positive pre edges — including quests whose
  only raw Q relation rows have `id <= 0` (filtered out to zero positive IDs) — `qSet` is empty and
  **no conflict row is emitted** (absent positive set, never an empty `[]` conflict value). The earlier
  `5b879cf3` build emitted **1,294** prereq conflicts (`77` shared-both-nonempty set diffs + `1,217`
  P-only quests with empty `[]` Q value); adding the non-empty Q guard removes all `1,217` empty-`[]`
  rows, leaving exactly the **77** shared-both-nonempty set differences (verified: **0** `[]` values).

## Reproduction commands

Base: `b1fc96f19d098ed27692047296b3231db4869be8ece031af3e96015eda25caa0`.

```bash
cd /tmp/wt-rules-v151/head
gofmt -l <changed .go files>            # empty
go vet ./internal/pipeline/eglink/ ./internal/pipeline/oracle/
go test -count=1 ./...
(cd ../toolkit && python3 -m unittest discover -s tests -p test_doc_lint.py)
go build -o /tmp/notthott-v151-selftest ./cmd/notthott

psql -X "dbname=postgres host=/var/run/postgresql user=notthott" -c "DROP DATABASE IF EXISTS oracle_v2_v151_selftest"
psql -X "dbname=postgres host=/var/run/postgresql user=notthott" -c "DROP DATABASE IF EXISTS oracle_v2_v151_selftest2"
createdb -h /var/run/postgresql -U notthott oracle_v2_v151_selftest
createdb -h /var/run/postgresql -U notthott oracle_v2_v151_selftest2
/tmp/notthott-v151-selftest oracle build --dsn "dbname=oracle_v2_v151_selftest user=notthott host=/var/run/postgresql" --retrieved-at "2026-12-26T19:00:00Z"
/tmp/notthott-v151-selftest oracle build --dsn "dbname=oracle_v2_v151_selftest2 user=notthott host=/var/run/postgresql" --retrieved-at "2026-12-26T19:00:00Z"
/tmp/notthott-v151-selftest reprohash --dsn "dbname=oracle_v2_v151_selftest user=notthott host=/var/run/postgresql"
/tmp/notthott-v151-selftest reprohash --dsn "dbname=oracle_v2_v151_selftest2 user=notthott host=/var/run/postgresql"
```

## Hermetic gate results (measured on worktree)

- `gofmt -l` on changed `.go` files: empty (exit 0).
- `go vet ./internal/pipeline/oracle/...`: exit 0.
- `go test -count=1 ./internal/pipeline/oracle/...`: PASS (`ok`).
- `go test -count=1 ./...`: exit 0 — **39 packages ok, 0 FAIL** (4 additional packages `[no test files]`).
- `python3 -m unittest discover -s tests -p test_doc_lint.py`: 9 tests OK; `python3 scripts/doc_lint.py`: exit 0.
- Existing oracle test assertions edited for version bump (1 line):
  - `head/internal/pipeline/oracle/rules_v15_test.go:355` —
    `if p.obj.RulesVersion != "1.5" ...` → `if p.obj.RulesVersion != "1.5.1" ...`
    (asserts `zone.LevelRange.RulesVersion` equals `RulesVersion`). No other existing test assertions
    changed (fixture input `"rules_version":"1.5"` at line 215 tests anchor-file loading, not the constant).
- Non-empty Q guard regression tests added in `rules_v151_test.go` (`TestQuestPrereqV151`): P non-empty +
  Q `nil`/empty slice → 1 P base, 0 conflicts; P non-empty + Q only non-positive IDs (`-4962`, `-4963`, `0`)
  → 1 P base, 0 conflicts; existing subtests assert equal ID sets → 0 conflicts and P `{76,239}` vs Q `{76}`
  → 1 conflict carrying non-empty `[{quest:76, mode:pre_quest_single}]` with base layer `world:polestar`.

## Disposable self-test measured results (guard-fix candidate, dropped after recording)

Both disposable DBs `oracle_v2_v151_guard_test` and `oracle_v2_v151_guard_test2` were built with the
guard-fix binary `/tmp/notthott-v151-guard` and fixed `--retrieved-at "2026-12-26T19:00:00Z"`:

- `reprohash` (identical on both DBs):
  `84888808a69503dc2f8a27ec1e976bcdcd7a146b2c5d820338095d3f8179ff12`
  (`statements` **713,724**; `qualifiers` **5,681**; `entities` **171,833**).
  **Production reprohash pin placeholder:** `<RECOMPUTE_ON_MERGED_COMMIT>` — do NOT pin production to
  this self-test hash; the orchestrator recomputes `reprohash` on the merged `main` commit after PR
  merge at promotion time. Never edit `canon-reprohash` or release-index JSON from this recipe.

SQL checks on `oracle_v2_v151_guard_test`:

| Check | Measured result |
| --- | --- |
| `npc.subname` winners on 4 targets | `15078` `"Fishing Extravaganza Prizes"`, `251364` `"Weapon Merchant"`, `272633` `"Elder Farseer"`, `264508` `"Messenger of the Wild King"` — all `layer = world:eglink` |
| `npc.subname` conflict rows | **41** |
| `quest.prereq` conflict rows | **77** (all with non-empty Q positive ID sets; `value_json = '[]'::jsonb` count **0**; `jsonb_array_length(value_json) = 0` count **0**; count equal to base `quest` ID set **0**) |
| Quest `5` `prereq` (`v_field_provenance`) | `statement_count = 1` (base `layer = world:polestar`); `0` `quest:5:prereq:c*` conflict rows |
| Orphan conflict rows (conflict `:cN` guid lacking `conflict_with_layer` qualifier) | **0** |
| Global duplicate `guid` groups | **0** |
| `zone 40` `level_range` winner | `min = 9`, `max = 18`, `rules_version = "1.5.1"` |
| Total `statements` / `qualifiers` / `entities` | **713,724** / **5,681** / **171,833** |

Statement accounting: prior `5b879cf3` self-test had `714,941` statements and `6,898` qualifiers; removing
the `1,217` empty-`[]` prereq conflicts and their `1,217` `conflict_with_layer` qualifiers gives
`714,941 - 1,217 = 713,724` statements and `6,898 - 1,217 = 5,681` qualifiers (exact match; also equal to
prod `713,601` + `5` net new EG `subname` bases + `41` `subname` conflicts + `77` `prereq` conflicts).

## Historical `5b879cf3` pre-guard self-test baseline (superseded counts above)

The initial `5b879cf3` self-test (DBs `oracle_v2_v151_selftest`/`_selftest2`, since dropped) measured
`reprohash = 916b801ccc02162848fd195004717d5acf469bf5214dd9a56f81f9cb35d8d194`, `statements` 714,941,
`qualifiers` 6,898, `entities` 171,833, `quest.prereq` conflict rows **1,294** (77 shared set diffs +
1,217 empty `[]` rows for Q-empty quests), `subname` conflicts 41, and 0 orphan conflicts / 0 duplicate GUIDs.

## Live prod isolation & cleanup verification

- Read-only checks after the guard-fix self-test builds: `oracle_v2_v15_afcce807` = **713,601** statements,
  `oracle_v2_2b1030a5` = **713,466** statements — both untouched.
- Only `oracle_v2_v151_guard_test` and `oracle_v2_v151_guard_test2` were dropped after recording; temp
  binary `/tmp/notthott-v151-guard` deleted. No `deploy.sh`, no service edits, no `canon-reprohash` or
  release-index edits.

## Rollback note

- Code/rules rollback: revert the single v1.5.1 commit (restores `RulesVersion = "1.5"`, P-only
  `subname` default, and P-only `prereq` emission without prereq conflict rows). `eglink.CreatureRow.Title`
  is additive and harmless to revert.
- Data/ops rollback (orchestrator-only): production rollback is a pointer/service rollback to the
  pre-promotion pinned database (`oracle_v2_v15_afcce807`, rules `1.5`, 713,601 statements) and prior
  code/reprohash pin — never drop or rebuild the previous prod DB in place. `ORACLE.md` History and
  `DECISIONS-LOG.md` entries remain as immutable historical records (a subsequent owner ruling records
  any overturn; overturn status: owner may overturn).
