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
  differences alone). Emitted only when P base was emitted and ID sets differ:
  `addConflict("quest", qid, "prereq", polestar.Layer, questie.Layer, qVal)` → conflict `layer`
  `world:questie`, `conflict_with_layer` qualifier `"world:polestar"`.
- Note on expected pool size: fry's **77** set differences are the **shared both-nonempty** intersection
  (both P prereq and Q positive pre edges present). Our rule compares Q's positive set on **every**
  quest with a P base prereq, which also includes the **1,217 P-only** quests where Q has zero positive
  pre edges (conflict `value_json` = `[]` for those). Hence measured total conflicts = `1,294`
  (`77 + 1,217`), of which the shared-both-nonempty subset is 77.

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
- `go vet ./internal/pipeline/eglink/ ./internal/pipeline/oracle/`: exit 0.
- `go test -count=1 ./...`: exit 0 — **39 packages ok, 0 FAIL** (4 additional packages `[no test files]`).
- `python3 -m unittest discover -s tests -p test_doc_lint.py`: 9 tests OK; `python3 scripts/doc_lint.py`: exit 0.
- Existing oracle test assertions edited for version bump (1 line):
  - `head/internal/pipeline/oracle/rules_v15_test.go:355` —
    `if p.obj.RulesVersion != "1.5" ...` → `if p.obj.RulesVersion != "1.5.1" ...`
    (asserts `zone.LevelRange.RulesVersion` equals `RulesVersion`). No other existing test assertions
    changed (fixture input `"rules_version":"1.5"` at line 215 tests anchor-file loading, not the constant).

## Disposable self-test measured results (dropped after recording)

Both disposable DBs `oracle_v2_v151_selftest` and `oracle_v2_v151_selftest2` built with fixed
`--retrieved-at "2026-12-26T19:00:00Z"` and all other flags default:

- `reprohash` (observed self-test value on both DBs, **identical**):
  `916b801ccc02162848fd195004717d5acf469bf5214dd9a56f81f9cb35d8d194`
  (`statements` 714,941; `qualifiers` 6,898; `entities` 171,833).
  **Production reprohash pin placeholder:** `<RECOMPUTE_ON_MERGED_COMMIT>` — do NOT pin production to
  this self-test hash; the orchestrator recomputes `reprohash` on the merged `main` commit after PR
  merge at promotion time. Never edit `canon-reprohash` or release-index JSON from this recipe.

SQL checks on `oracle_v2_v151_selftest`:

| Check | Measured result |
| --- | --- |
| `npc.subname` winner `15078` | `"Fishing Extravaganza Prizes"`, `layer = world:eglink` |
| `npc.subname` winner `251364` | `"Weapon Merchant"`, `layer = world:eglink` |
| `npc.subname` winner `272633` | `"Elder Farseer"`, `layer = world:eglink` |
| `npc.subname` winner `264508` | `"Messenger of the Wild King"`, `layer = world:eglink` |
| `npc.subname` winners by layer (base `:1` rows) | `world:eglink` **1,681**, `world:polestar` **1,716** (total **3,397**; 0 blank `""` values) |
| `npc.subname` conflict rows | **41** (all `layer = world:polestar`, `conflict_with_layer = "world:eglink"` — clean layer strings matching `npc.name` conflicts which carry `world:eglink`/`world:polestar`/`client`) |
| Orphan conflict rows (conflict `:cN` guid lacking `qualifiers` row) | **0** (both all-property and subname/prereq-only) |
| `quest.prereq` winner count / non-`world:polestar` winners | **3,412** winners, all `world:polestar`; non-P winners **0** (winner unchanged) |
| `quest.prereq` conflict rows | **1,294** (all `layer = world:questie`; = 77 shared-both-nonempty set diffs + 1,217 P-only quests with empty `[]` Q value) |
| `quest.prereq` conflicts containing negative `quest` IDs | **0** (checked both `value_json::text` and per-element `(e->>'quest')::bigint < 0`) |
| Quest `11` `prereq` base (`quest:11:prereq:1`) | `layer=world:polestar`, `[{"mode": "any", "quest": 76, "breadcrumb": false}, {"mode": "all", "quest": 239, "breadcrumb": true}]` |
| Quest `11` `prereq` conflict (`quest:11:prereq:c1`) | `layer=world:questie`, `[{"mode": "pre_quest_single", "quest": 76, "breadcrumb": false}]` (239 is a `breadcrumb`-flagged P prereq and `breadcrumb` kind in Q) |
| Global duplicate `guid` groups | **0** |
| v1.5 intact: `quest 8266` `level` winner | `60` (`layer = world:eglink`) |
| v1.5 intact: `zone 40` `level_range` winner | `min = 9`, `max = 18`, `rules_version = "1.5.1"` |
| `zone` vs `zone_level` `level_range` winners & endpoint mismatches | **734** vs **734** winners (equal), **0** endpoint mismatches (comparing unquoted string to `min-max`) |
| Exact `"0 Rage"` `power_cost` count | **0** |
| Total `statements` / `entities` / `qualifiers` | **714,941** / **171,833** / **6,898** (`+1,340` statements vs live `713,601` = `+5` net new EG subname bases + `41` subname conflicts + `1,294` prereq conflicts) |

Statement accounting: live prod `713,601` + `5` net new `subname` base rows (`3,397` vs prior `3,392`) +
`41` `npc.subname` conflicts + `1,294` `quest.prereq` conflicts = `714,941` exactly.

## Live prod isolation & cleanup verification

- Read-only checks after both self-test builds: `oracle_v2_v15_afcce807` = **713,601** statements,
  `oracle_v2_2b1030a5` = **713,466** statements — both untouched.
- Only `oracle_v2_v151_selftest` and `oracle_v2_v151_selftest2` were dropped after recording; temp
  binary `/tmp/notthott-v151-selftest` deleted. No `deploy.sh`, no service edits, no `canon-reprohash` or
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
