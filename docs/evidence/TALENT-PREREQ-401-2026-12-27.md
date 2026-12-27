# TALENT-PREREQ-401 — PrereqRank 0-based index fix (issue #401 / QA-80 RED-2)

- **Date:** 2026-12-27
- **Author:** `bender` (Kanban `t_87ef4356`)
- **Base SHA:** `2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267`
- **Branch:** `fix/talent-prereq-401` (ONE local commit; never pushed, merged, or deployed)
- **Issue:** #401 — talent planner treats DBC `Talent.PreqRank` (`prereq_talents` JSON `rank`) as a point count when it is a 0-based rank index (`required_points = PrereqRank + 1`).

## 1. Contract decision (one explicit rule per attribute, zero ambiguity)

DBC `Talent.PreqRank` is a **0-based rank index** into the prerequisite spell's ranks, so required spent **points** = `PrereqRank + 1`. Two DOM attributes carry different but explicitly named/documented semantics so neither breaks existing SQL-statement parity probes:

| Surface / field | Unit / meaning | Conversion site |
|---|---|---|
| `PrereqRef.Rank` (Go struct) | Raw DBC `PrereqRank` (0-based index) as unmarshaled from `prereq_talents` — data rows are **not** mutated at load | `PrereqRef` doc comment |
| Cell `data-prereq` JSON `rank` | Raw DBC 0-based index (`{"id":N,"rank":R}` unchanged) — preserves statement parity | `prereqAttrJSON` doc comment |
| JS `prereqsMet(t)` / `stateValid()` / `canRemove(t)` | Reads raw `p.rank` from `data-prereq` and compares against **`num(p.rank, 0) + 1` required points** | `head/static/talents.js` (`prereqsMet`; `canRemove` calls `stateValid` → `prereqsMet`) |
| Go `plannerModel.prereqsMet` (used by `canAdd`, `removePoint`/`stateValid`, `evaluate`) | Compares spent points directly: `m.ranks[p.TalentID] < p.Rank + 1` rejects | `talents.go` |
| `prereqText` | Renders `p.Rank + 1` points with pluralization (`1 point` vs `N points`; never `0 points`) | `talents.go` |
| `ArrowVM.ReqRank` and arrow `data-req-rank` | **Required POINTS** (`p.Rank + 1`, always ≥ 1) | `buildArrowVMs` (`ReqRank: p.Rank + 1`) |
| Arrow `data-met` (Go SSR and JS) | Compares spent points directly to required points (`rankOf(from) >= data-req-rank`) | Go `buildTreeVM` sets `ArrowVM.Met` + `MetAttr()` in `ArrowEl`; JS `render()` uses `num(data-req-rank, 1)` |

**Why `data-prereq` keeps raw `rank`:** two existing verifiers outside this card's file allowlist — `scripts/verify_talent_ui_parity.sh` (lines 406–412) and `scripts/verify_talent_calculator.sh` (lines 394–400) — assert `data-prereq` pairs equal the raw SQL `prereq_talents` statement JSON. Keeping `data-prereq` as the faithful raw statement projection preserves that gate and raw-data honesty; issue #401 fix routing item 1 explicitly allows documenting the index-vs-points contract on JSON `rank` so both sides convert identically. `data-req-rank` carries required points so `data-met` needs no shift on either side.

**Go SSR ↔ browser JS `data-met` parity:**
- Go `buildTreeVM` computes `a.Met = plan.Ranks[a.FromID] >= a.ReqRank` (`ReqRank = PrereqRank + 1`) and `ArrowEl` emits `data-met={ a.MetAttr() }` (`"1"` or `"0"`). Fresh pages (`plan.Ranks` all 0) therefore emit `data-met="0"` on **every** arrow (no longer hardcoded-0 vs JS-disagreement, and legal spent SSR builds light the right arrows even with JS off).
- `talents.js` `initPanel` calls `render()` once on initialization and after every add/remove/reset. Its `render()` computes `rankOf(from) >= num(a.getAttribute("data-req-rank"), 1)`. Since JS `rankOf` reads the same ranks SSR rendered into `data-rank` (and `other` from `data-other-build`), initial post-JS `data-met` is identical to Go SSR `data-met`, and both apply the exact same required-points comparison after every interaction.
- `PlannerPanel` (single-tree) and `ClassPlannerPanel` (class page) share `ArrowEl`, `buildTreeVM` arrows, and the same `talents.js` `initPanel` code path — no second prereq comparison exists (grep verified across `head/internal/surfaces/talents/` and `head/static/`).

## 2. SQL sanity proof (prod read-only)

Command (read-only enforced via `options='-c default_transaction_read_only=on'`):

```
psql "dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'" -X -P pager=off -c "
WITH prereq AS (
  SELECT s.entity_id AS talent_id, p->>'rank' AS prank, (p->>'talent_id') AS prereq_id
  FROM public.statements s, jsonb_array_elements(s.value_json::jsonb) p
  WHERE s.kind='talent' AND s.property='prereq_talents' AND s.value_json::jsonb <> '[]'::jsonb
), maxr AS (
  SELECT entity_id AS talent_id, jsonb_array_length(value_json::jsonb) AS max_rank
  FROM public.statements WHERE kind='talent' AND property='spell_ranks'
)
SELECT pr.prank::int AS prereq_rank_index,
       COUNT(*) AS pairs,
       COUNT(*) FILTER (WHERE pr.prank::int = m.max_rank - 1) AS eq_max_minus_1,
       COUNT(*) FILTER (WHERE pr.prank::int = m.max_rank) AS eq_max
FROM prereq pr JOIN maxr m ON m.talent_id = pr.prereq_id
GROUP BY pr.prank ORDER BY pr.prank;"
```

Output:

```
prereq_rank_index | pairs | eq_max_minus_1 | eq_max
-------------------+-------+----------------+--------
                 0 |    26 |             26 |      0
                 1 |     4 |              4 |      0
                 2 |    12 |             12 |      0
                 4 |    23 |             23 |      0
(4 rows)

 total_pairs | eq_max_minus_1
-------------+----------------
          65 |             65
(1 row)
```

**65/65 (100%)** prereq pairs satisfy `PrereqRank == prereq_max_rank - 1`; **0/65** satisfy `PrereqRank == prereq_max_rank`. Specific rows re-verified in SQL: Overgrowth `921` → Nature's Grasp `761` (`rank: 0`, prereq max rank 1 → 1 required point, both tier 0); Arcane Power `87` → Arcane Instability `421` (`rank: 2`, prereq max rank 3 → 3 required points).

## 3. Go unit tests

New hermetic (stub querier, offline-safe, no `/home/ian/notthott-external/*` dependency) file `head/internal/surfaces/talents/talents_prereq_test.go`:

| Test | Coverage |
|---|---|
| `TestPrereqZeroBasedOvergrowthSpendAndRemoval` | `921` blocked at `761`=0 (`prereqsMet`, `canAdd`, `evaluate` drops `921:1` with `dropped=1`); allowed once `761`=1; `removePoint("761")` on `(761:1,921:1)` returns `false` and leaves ranks `(1,1)` (house no-strand rule); removing `921` then `761` succeeds to `(0,0)` |
| `TestPrereqZeroBasedArcanePowerNeedsThreePoints` | `87` prereq `{421, Rank: 2}`: `prereqsMet` and `canAdd` false at `421` ranks 0, 1, **2**; true at rank **3** |
| `TestPrereqTextPointsAndPluralization` | `Rank:0` → `Requires 1 point in [Nature's Grasp]`; `Rank:2` → `Requires 3 points in [Arcane Instability]` |
| `TestSSRPrereqBuildValidationDruid` | `/talents/druid?b=921:1` SSR `article[data-talent-id="921"]` `data-rank="0"` + `[data-planner-notice]` present; `/talents/druid?b=761:1,921:1` keeps both `data-rank="1"`, no notice, arrow `761→921` `data-req-rank="1"` and SSR `data-met="1"` |
| `TestMageFreshSSRArrowMetStates` | Fresh `/talents/mage` SSR: 0 `.talent-arrow[data-met="1"]`; `85→77`, `86→421`, `29→32`, `72→71` all `data-met="0"` and `data-req-rank="1"`; every arrow `data-req-rank` non-empty and non-`"0"` |

### Pre-existing planner/copy test assertions updated (ONLY buggy 0-based assumptions; nothing loosened)

All edits in `head/internal/surfaces/talents/*_test.go`; unrelated assertions untouched (`data-prereq` `{"id":33,"rank":2}` assertion in `planner_test.go` was **kept unchanged** because `data-prereq` retains raw index semantics).

| File / test | Before | After | Reason |
|---|---|---|---|
| `talents_test.go` / `TestTreePageRendersTalentsGrid` (cell 32, prereq `Rank:0`) | `pre != "Requires 0 points in [Improved Fireball]"` | `pre != "Requires 1 point in [Improved Fireball]"` | DBC `rank:0` requires 1 point; grammar singular `point` |
| `talents_test.go` / `TestTreePageRendersTalentsGrid` (cell 36, prereq `Rank:2`) | `pre != "Requires 2 points in [(name not available)]"` | `pre != "Requires 3 points in [(name not available)]"` | DBC `rank:2` requires 3 points |
| `planner_test.go` / `TestPlannerPrereqGatingAndDependents` (fixture prereq `33` `Rank:2` → 3 required points) | Allowed `36` once `33` reached rank 2 (after removing one point from `25` → total 29, `m.add(33)` → 30); blocked `removePoint("33")` expecting `rank33 == 2`; final `rank36=0, rank33=1` after removing 36 and one point from 33 | After removing `25` and one point from `31` (total 28, needed to stay under 31 tree cap with `33:3` + `36:1`), asserts `prereqsMet(36)` **false** at `33` rank 2 and **true** at rank 3; after adding `36` (total 31) blocks `removePoint("33")` and asserts `rank33 == 3`; after removing `36` then one point from `33`, asserts `rank36=0, rank33=2` | `Rank:2` index requires 3 points (not 2); stronger boundary check added at rank 2 |
| `planner_test.go` / `TestServerBuildValidation` subtest `prereq-locked talent ignored until prereq met` | Only tested `33` at rank 1 locked and `legal = "...31:3...,33:2,36:1"` expecting `36` rank 1, 31 spent | Added intermediate case `...31:2...,33:2,36:1` asserting `36` `data-rank="0"` **and** notice present; changed `legal` to `"...31:2...,33:3,36:1"` still asserting `36` `data-rank="1"`, no notice, 31 tree spent | `33` at rank 2 is now known insufficient (needs 3); `legal` build spends 3 in `33` and compensates `31:2` to stay at exact 31-point tree cap (same 31-cap assertion preserved) |
| `planner_test.go` comment on `fireBuild33One` | `prerequisite needs 33 at rank 2` | `prerequisite has DBC PrereqRank index 2 (needs 3 points in 33)` | Comment accuracy (fixture string unchanged) |

## 4. Sabotage run (pre-fix code must fail the new tests)

Setup (scratch worktree detached at exact base, NEVER the shared mirror; new test file copied in without touching pre-fix `talents.go` / `talents.templ` / `talents_templ.go` / `talents.js`):

```
git -C /home/ian/.hermes/kanban/boards/notthott/workspaces/t_87ef4356/wt worktree add --detach \
  /home/ian/.hermes/kanban/boards/notthott/workspaces/t_87ef4356/sabwt \
  2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267
cp wt/head/internal/surfaces/talents/talents_prereq_test.go sabwt/head/internal/surfaces/talents/
cd sabwt/head && PGOPTIONS='-c default_transaction_read_only=on' \
  go test ./internal/surfaces/talents/ \
  -run 'TestPrereqZeroBased|TestPrereqTextPoints|TestSSRPrereqBuildValidationDruid|TestMageFreshSSRArrowMetStates' -v
```

Pre-fix result: **exit 1 (FAIL)** — all 5 new tests failed on `2d32b23d` code. Failure lines (`sabotage_pre.log`):

```
    talents_prereq_test.go:42: prereqsMet(921) true with Nature's Grasp 761 at 0 points
--- FAIL: TestPrereqZeroBasedOvergrowthSpendAndRemoval (0.00s)
    talents_prereq_test.go:88: prereqsMet(87) true with Arcane Instability at 2 points, want false (needs 3)
    talents_prereq_test.go:93: canAdd(87) true with Arcane Instability at 2 points, want false
--- FAIL: TestPrereqZeroBasedArcanePowerNeedsThreePoints (0.00s)
    talents_prereq_test.go:105: prereqText rank index 0 = "Requires 0 points in [Nature's Grasp]", want "Requires 1 point in [Nature's Grasp]"
    talents_prereq_test.go:109: prereqText rank index 2 = "Requires 2 points in [Arcane Instability]", want "Requires 3 points in [Arcane Instability]"
--- FAIL: TestPrereqTextPointsAndPluralization (0.00s)
    talents_prereq_test.go:124: 921 data-rank = "1", want 0 (prereq-illegal ?b=921:1 must drop 921)
    talents_prereq_test.go:130: missing planner notice for prereq-illegal ?b=921:1
    talents_prereq_test.go:151: 761->921 data-req-rank = "0", want 1 point
    talents_prereq_test.go:154: 761->921 SSR data-met = "0", want 1 when prereq 761 has 1 point
--- FAIL: TestSSRPrereqBuildValidationDruid (0.00s)
    --- FAIL: TestSSRPrereqBuildValidationDruid/illegal_921_without_761_dropped_with_notice (0.00s)
    --- FAIL: TestSSRPrereqBuildValidationDruid/legal_761_plus_921_both_kept (0.00s)
    talents_prereq_test.go:203: arrow 85->77 data-req-rank = "0", want 1 (>=1 point required)
    talents_prereq_test.go:203: arrow 86->421 data-req-rank = "0", want 1 (>=1 point required)
    talents_prereq_test.go:203: arrow 29->32 data-req-rank = "0", want 1 (>=1 point required)
    talents_prereq_test.go:203: arrow 72->71 data-req-rank = "0", want 1 (>=1 point required)
    talents_prereq_test.go:209: prereq arrow has data-req-rank="0", want >= 1 (x4)
--- FAIL: TestMageFreshSSRArrowMetStates (0.00s)
FAIL	github.com/ianweedlun/notthott/head/internal/surfaces/talents	0.011s
```

Post-fix result on the same command in the candidate worktree: **exit 0** — all 5 tests `--- PASS` (`ok ... 0.026s`). Scratch sabotage worktree removed via `git worktree remove --force` after the run.

## 5. Live verify script — `scripts/verify_talent_prereq.sh`

Executable script (env `PORT` default `19160`, `DSN` default `dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql` forced read-only via `PGOPTIONS` and `options='-c default_transaction_read_only=on'`). Optional `EXTERNAL_BASE` runs GET-only mode with no preview spawned. Trap kills only its own preview PID (and its own temporary Chrome CDP process inside the Python block). Port gate accepts any integer `1024..65535` except `8123`.

Port-gate probes (all verified before the live run):
- `PORT=8123`, `PORT=80`, `PORT=999`, `PORT=abc` → each printed `FAIL refused_port ...` + `SUMMARY pass_count=0 fail_count=1`, exit `2`.
- Occupied port (`PORT=19162` with a Python listener bound on `127.0.0.1:19162`) → `FAIL port_already_in_use port=19162`, exit `2`.

Live run required by card: `PORT=19161 bash scripts/verify_talent_prereq.sh` → **exit 0**, verbatim output (`verify-19161.log`):

```
Building preview binary from .../wt/head ...
PASS sql_prereq_rank_eq_maxrank_minus_1 (65|65 pairs)
PASS ssr_illegal_921_dropped_with_notice (data-rank=0 notices=1)
PASS ssr_legal_761_921_kept (761=1 921=1)
PASS ssr_mage_fresh_arrows_unmet_and_req_positive (data-met=1 count=0, data-req-rank=0 count=0)
PASS js_click_prereq_blocks_overgrowth (pair 761,921 after Overgrowth click=(0,0))
PASS js_click_prereq_then_dependent_allowed (pair 761,921=(1,1))
PASS js_rightclick_prereq_removal_blocked_no_strand (before=(1,1) after=(1,1), house no-strand rule)
PASS js_mage_zero_met_arrows_at_load (count=0)
PASS js_mage_arrow_flips_met_on_prereq_spend (85 arrow 0 -> 1, rank85=1)
PASS computed_font_floor_12px_and_clean_page (below12 1440=0 390=0 overflow390=0 pageerrors=0)
PASS impeccable_detector_clean (viewport=1440x900 findings=0 inner=[1440, 900] ...)
PASS impeccable_detector_clean (viewport=390x844 findings=0 inner=[390, 844] ...)
SUMMARY pass_count=12 fail_count=0
```

Notes on browser environment:
- **House removal behavior measured & asserted:** right-clicking `761` from `?b=761:1,921:1` is **blocked** by the no-strand rule (`canRemove` → `stateValid` → `prereqsMet`), leaving `(761, 921) == ('1', '1')` (never stranded `('0', '1')`).
- **Chromium Mage arrow flip:** on fresh `/talents/mage` the 4 target prereqs (`85` tier 2, `86` tier 4, `29` tier 2, `72` tier 4) sit above tier 0, so the script spends 10 legal tier-0 Arcane points first (unlocking tier 2), then 1 point in `85` (Arcane Resilience) → `85` rank `1` and arrow `85→77` flips `data-met` `"0"` → `"1"`.
- **`/tmp` quota & impeccable launch environment:** `/tmp` is a tmpfs mounted with `usrquota` and was at/over user quota during this session (`EDQUOT: disk quota exceeded` on Go link and Chrome profile writes). `GOTMPDIR` and Chromium profile `TMPDIR` were placed on the ext4 home filesystem inside the script's temp dir and cleaned on exit. Impeccable's self-launched browser also failed `SingletonLock` symlink creation (`Permission denied`) when sandboxed; running the detector with `--cdp` against our own `--no-sandbox` Chromium (with exact viewport verified via `window.innerWidth/innerHeight` = `[1440,900]` and `[390,844]`) and `--no-advisory` (copy-straggler advisory notes on existing copy suppressed) returned rc 0 and JSON `[]` at both viewports. Raw detector JSON retained at `~/.cache/talent-prereq-401-detector/imp-1440x900.json` and `imp-390x844.json`.
- After all runs: `ss -tln` confirmed **no listeners remaining** on `19160`–`19169`; `:8123` was never restarted or touched.

## 6. Build, vet, test, doc-lint, whitespace gates

All run inside the isolated worktree (`head/` module root for Go and templ; `GOTMPDIR` on ext4 home fs, `PGOPTIONS='-c default_transaction_read_only=on'`):

| Gate | Result |
|---|---|
| `cd head && /home/ian/go/bin/templ generate` | exit 0; only `talents_templ.go` updated (`FileName: internal/surfaces/...`, generated from `head/`) |
| `cd head && go build ./...` | exit 0 (`BUILD_OK`) |
| `cd head && go vet ./...` | exit 0 (`VET_OK`) |
| `cd head && go test ./internal/surfaces/talents/...` | exit 0 (`ok ...talents`) |
| `cd head && go test ./...` | **exit 0** — 48 packages `ok`, 0 `FAIL` lines (`go-test-all.log`) |
| `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py'` | exit 0 (`Ran 9 tests in 0.184s`, `OK`) |
| `git diff --check 2d32b23d...HEAD` | exit 0 |

## 7. Out-of-scope notes for orchestrator / follow-up (NOT edited — outside file allowlist)

Two older scripts outside the card allowlist hardcoded the buggy raw-rank semantics and will report prereq mismatches on fixed code (they are **not** part of gate 5):
1. `scripts/verify_talents_surface.sh:684` builds `expected_text` as `Requires {raw rank} points in [...]` (will expect `0 points` / `2 points` instead of `1 point` / `3 points`). Note its sibling `data-prereq` raw SQL parity assertions in `verify_talents_surface.sh`, `verify_talent_ui_parity.sh`, and `verify_talent_calculator.sh` all still pass because `data-prereq` stays raw.
2. `scripts/verify_talent_calculator.sh:632-637` clicks `33` once (to rank 2) and expects `36` addable — `36` in that live data carries `PrereqRank=2` so `36` now correctly unlocks at `33` rank 3 (also line 683-684 `verify_talents_surface.sh` copy).

Recommend a small follow-up card to update those two verifiers' prereq text/rank expectations to `PrereqRank + 1` (outside this card's allowlist).

**House rule lesson (DBC semantics):** client DBC `PrereqRank` (and `prereq_talents[].rank`) is always a **0-based rank index**, never a point count — point-count comparisons, removal guards, arrow thresholds, and player-facing `Requires` copy must all convert with `+1` exactly once per boundary and label whether an attribute carries raw index or required points.
