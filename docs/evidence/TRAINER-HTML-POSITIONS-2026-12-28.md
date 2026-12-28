# Trainer HTML Positions/zones gate: measured base state and live gate

Task: `t_c02747df` (bender). Date: 2026-12-28.
Branch: `fix/trainer-html-positions` (worktree
`/home/ian/.hermes/kanban/boards/notthott/workspaces/t_c02747df/wt`).
Base: `123f49d1b451277340d34dbaa16b927a16af73c68afd54e46b0265f460ff07d3`
(`origin/main`; re-read at cut time, no drift).
Candidate: this commit; pinned at `backup/trainer-html-positions-candidate`.
Local commit only — no push, PR, merge, deploy, or `:8123` writes.

## Pre-flight finding (measured, not assumed)

At base `123f49d` the `/trainers/{id}` template already renders the Recorded
positions block. `buildTrainerDetailVM` iterates `rec["positions"]` — the same
key `/api/v1/trainers/{id}` exposes under `recorded.positions` — and the block
sits after the `RecordedEmpty` branch closes, so an empty services list does not
hide it. Live preview at base (read-only DSN), `/trainers/1430`:

```
Recorded positionsUiMap #1429 · Zone #12 · (0.4429, 0.6600)...
```

`/api/v1/trainers/1430` returns:

```json
{"ui_map":1429,"zone_id":12,"zone_name":null,"map_x":0.4429,"map_y":0.66,...}
```

So the reported "no Position rows" was not reproducible at base; the template
and loop were not the blocker. (The earlier `t_040988c8` gate measured 10/10
sampled trainers at base.) The change therefore extracts the inline mapping into
a pure helper with identical output and adds the regression gate; it does not
claim a page-rendering change the base does not have.

## Files changed (exact set)

- `head/internal/surfaces/layerindex/trainer_detail.go` — the positions loop now
  calls `trainerPositionRow(p)`; the helper is the only new logic:
  positive `zone_id` → `Zone #<id>`, optional non-empty `zone_name` appended
  only when the id is present, `nil`/`0` → `—`, missing coords/ui_map → `—`.
  Output for the held data is identical (before/after below).
- `head/internal/surfaces/layerindex/trainer_positions_html_gate_test.go` (new)
  — hermetic `TestTrainerPositionRowMapping` (7 cases) and live
  `TestTrainerPositionsHTMLGate`.
- `docs/evidence/TRAINER-HTML-POSITIONS-2026-12-28.md` (this file).

No template/generated file, `oracle2/`, `apiv1/`, `openapi.*`, `scripts/`,
CSV, `AGENTS.md`, or other test changed.

## New live gate (candidate, read-only DSN)

```
$ go test -count=1 -v -run '^TestTrainerPositionsHTMLGate$' ./internal/surfaces/layerindex
--- PASS: TestTrainerPositionsHTMLGate (2.91s)
sampled 10 trainers with positions from the held trainer layer
html /trainers/927: Position rows render with zones (1 positions)
... (10/10 lines, including /trainers/1430)
SUMMARY trainers=10 html_renderers=10 pages_with_positions_block=10 vendor_mapped_ui_maps=20
```

The gate samples 10 real trainers with positions from the same held
`oracle_trainers.positions_json` source `QueryTrainerRecordCore` reads, asserts
each page shows `Zone #<id>` for every non-null API `zone_id` (and 1430 →
`zone_id 12` / `Zone #12`), cross-checks each ui_map against the vendor
provenance layer, and skips cleanly without a DSN.

Sabotage-run (helper label changed to `ZoneX %d`, uncommitted, then reverted):

```
--- FAIL: TestTrainerPositionsHTMLGate (3.39s)
trainer 927 position 0: API zone_id 12 but /trainers/927 HTML lacks "Zone #12"
... (all 10 trainers, both 5484 rows)
trainer positions HTML gate: only 0 of 10 sampled trainers rendered Position rows
  with a non-null zone_id (need >= 2); sampled ids=[927 1430 2492 3047 4568 4732 4773 5484 5957 5958]
trainer 1430 HTML lacks "Zone #12" for the API zone_id 12
SUMMARY trainers=10 html_renderers=0 pages_with_positions_block=10 vendor_mapped_ui_maps=20
```

After reverting the sabotage, the gate passes 10/10.

## Before/after HTML

Base `123f49d` / candidate block for 1430 (identical):

```
Recorded positionsUiMap #1429 · Zone #12 · (0.4429, 0.6600)...
```

The ten sampled blocks were diffed base-vs-candidate: `diff` exit 0, no output
(10 lines each). Rendered zones: 927/1430/4732 → 12, 2492/4568 → 1497,
3047/5957 → 1638, 4773 → 85, 5484 → 1519 (two rows), 5958 → 1637.

## Gates

- `go build ./... && go vet ./...` exit 0.
- Hermetic CI mode (`env -u NOTTHOTT_DSN -u DATABASE_URL -u DSN go test -count=1 ./...`) exit 0; the live test skips.
- Live full suite (`NOTTHOTT_DSN=...` + read-only `PGOPTIONS`) exit 0.
- `go test -count=1 -v -run '^TestTrainerPositionsHTMLGate$'` → `--- PASS` (not SKIP).
- Doc-lint: `Ran 9 tests ... OK`.
- `git diff --check` exit 0; `git diff <base>..HEAD --name-only` == the three files above; one commit above base; clean `git status --porcelain`.