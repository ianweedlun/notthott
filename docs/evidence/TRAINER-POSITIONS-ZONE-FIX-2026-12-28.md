# Trainer API: populate held `zone_id` on trainer positions

Date: 2026-12-28
Branch: `fix/trainer-position-zones`
Base: `77e6eb550bfeb25bfd03f04766cf15f175583b9702b46a2ac487e0d939de4272` (`origin/main`)
Candidate code: this commit (`metadata.candidate_sha`); the code-only commit
`484b1045857be576ce5ac73bb86cfd613a4f6d2c6e0f588a56eb16140c59cdf1` is
code-identical to the code here apart from this evidence file.
Status: implemented and gated locally. No push, no PR, no merge, no deploy (per card).
Served baseline for "before": the live `:8123` process (`77e6eb5`, GET-only checks).

## Root cause (measured)

`head/internal/oracle2/trainer_api.go` `formatPositions` (lines 1103–1129) emitted
`"zone_id": nil` for every EG trainer position with the comment "needs the client
world DB". Live `/api/v1/trainers/1430` returned
`{"ui_map": 1429, "zone_id": null, ...}` while `/api/v1/vendors/66` returned the
same `ui_map: 1429` with `zone_id: 12` (the vendor `positions` field in
`v_field_provenance` carries `zone_id`).

## Pre-flight answers (read-only, done before coding)

1. **In-scope SQL handle: yes.** `QueryTrainerRecordCore`
   (`head/internal/oracle2/trainer_api.go:307`) opens the held export itself —
   `db, err := OpenHeldOracle()` (`head/internal/oracle2/layers_held.go:19`,
   `sql.Open("sqlite", "file:"+path+"?mode=ro")`) — and `db` is in scope at the
   `positions` call (~line 406). No signature change and no second DB layer were
   needed, so the card's STOP condition did not apply. The held handle is
   SQLite, so the mapping statement uses `?` binding (pgx `$1`/`ANY` syntax would
   not parse): one statement parameterized by the distinct ui_map ids parsed from
   the record, with `rows.Close()`/`rows.Err()` — not one query per position and
   no interpolated identifiers.
2. **Vendor position mapping source.** `head/internal/pipeline/vendor/vendor.go:192-197`
   enriches each vendor position with `client.UIMapToArea[uiMap]` (the client
   `UiMapAssignment`/`AreaTable` mapping). The held export carries the same
   mapping in `oracle_zone_levels(ui_map_id, area_id)`. Verified equal for **all
   22 distinct ui_maps** appearing in trainer/vendor positions (1412→215,
   1417→45, 1418→3, 1420→85, 1422→28, 1423→139, 1427→51, 1428→46, 1429→12,
   1431→10, 1433→44, 1434→33, 1435→8, 1450→493, 1452→618, 1453→1519,
   1454→1637, 1455→1537, 1456→1638, 1458→1497, 2521→16593, 2548→16591); the
   held-only and client-only ui_map sets are identical.
3. **NPC location zone is a different source.** `/api/v1/npcs/{id}` resolves the
   entity's own `npcs.zone` (e.g. 927 → 12) — a per-NPC value, not a per-position
   mapping — so it is deliberately not used here. A trainer can have positions in
   more than one area (trainer 5484 has two positions, both ui_map 1453 → 1519),
   so the per-position `ui_map` mapping is the correct one.
4. **`formatPositions` body 1099–1129 is byte-identical.** `git diff
   77e6eb5..<candidate> -- head/internal/oracle2/trainer_api.go` is exactly one
   line (the `positions` value); the helper's `zone_id: nil` logic is untouched
   and the hermetic test asserts it still returns nil zones.
5. **Reference implementation corroborates the mapping.** The Python trainer
   surface (`toolkit/notthott/trainers_surface.py:173` `_format_positions`)
   already resolves `uiMap` → area through
   `vendors_surface._resolve_uimap_zones(client_conn, ui_maps)` and emits
   `zone_id`/`zone_name`; the Go path now matches that behavior on the held
   export. No toolkit/Python file was changed (outside this card's 5-file
   allowlist), and `python3 -m unittest tests.test_held_trainers` still passes
   (2/2).

## Change (one commit, 5 files)

- `head/internal/oracle2/trainer_api.go` — one line:
  `"positions": formatPositionsWithZones(positionsRaw.String, db)`
- `head/internal/oracle2/trainer_positions.go` (new) —
  - `formatPositionsWithZones(raw string, db *sql.DB) []map[string]any`: calls
    `formatPositions(raw)` for the base maps, collects the distinct positive
    `ui_map` ids (`positionUIMaps`), resolves them with
    `loadTrainerPositionZones(db, uiMaps)` (one parameterized statement), and
    enriches via `formatPositionsWithZonesMap`. A nil/unreadable db keeps the
    pre-fix null zones (never `0`, never guessed) instead of failing the record;
    the live gate asserts the mapping loads on the pinned export so this cannot
    pass silently.
  - `loadTrainerPositionZones(db *sql.DB, uiMaps []int64) (map[int64]int64, error)`:
    builds `IN (?, ...)` placeholders only from the passed ids and reads
    `SELECT ui_map_id, area_id FROM oracle_zone_levels WHERE ui_map_id IN (...) AND area_id > 0`
    (the held `ui_map` → area mapping vendor positions use; only positive ids
    are kept, so no `0` can enter), closes rows, checks `rows.Err()`.
  - `formatPositionsWithZonesMap(base []map[string]any, zones map[int64]int64)`
    and `positionUIMap`: pure enrichment; `formatPositions` emits `ui_map` as
    `*int64`, so the mapper handles that type (and a plain int64).
- `head/internal/oracle2/trainer_positions_test.go` (new) — hermetic
  `TestFormatPositionsWithZonesMap`: mapped positions get the mapped int64,
  unmapped `ui_map` keeps nil (never 0), missing `ui_map` keeps nil,
  `zone_name` untouched, all other fields equal `formatPositions`, serialized
  `zone_id` is `12` not `0`, nil/empty mapping keeps nil, and `formatPositions`
  itself still returns nil zones.
- `head/internal/oracle2/trainer_api_zone_gate_test.go` (new) — live
  `TestTrainerPositionsZoneGate` (`gatekit.ReadOnlyPool` + `gatekit.StartServer`
  + `GetJSON`/`GetHTML`, skips cleanly when no DSN). One parameterized
  read-only held query samples up to 10 trainers with non-empty positions
  (`LIMIT ?`). For each sampled trainer it asserts: positions array exists;
  every position has a `zone_id` key; non-null `zone_id` is numeric and > 0;
  non-null equals an independent `ui_map` → zone mapping; ≥ 5 non-null positions
  across the sample; and records whether `/trainers/{id}` renders zones.
- `docs/evidence/TRAINER-POSITIONS-ZONE-FIX-2026-12-28.md` (new, this file).

## Before / after (`zone_id`, 10 trainers / 11 positions)

Before = live `:8123` at base `77e6eb5` (pre-fix). After = candidate preview
(this commit, and the gate log below). Expected = independent mapping
(Postgres vendor positions cross-checked against a direct held
`oracle_zone_levels` read).

| trainer | ui_map | before (`77e6eb5`) | after (candidate) | expected | mismatch |
|---|---|---|---|---|---|
| 927 | 1429 | null | 12 | 12 | 0 |
| 1430 | 1429 | null | 12 | 12 | 0 |
| 2492 | 1458 | null | 1497 | 1497 | 0 |
| 3047 | 1456 | null | 1638 | 1638 | 0 |
| 4568 | 1458 | null | 1497 | 1497 | 0 |
| 4732 | 1429 | null | 12 | 12 | 0 |
| 4773 | 1420 | null | 85 | 85 | 0 |
| 5484 | 1453 | null | 1519 | 1519 | 0 |
| 5484 (2nd position) | 1453 | null | 1519 | 1519 | 0 |
| 5957 | 1456 | null | 1638 | 1638 | 0 |
| 5958 | 1454 | null | 1637 | 1637 | 0 |

Non-null count: **11 / 11** sampled positions (requirement: ≥ 5). Mismatches:
**0** across all sampled positions.

## HTML observation (`/trainers/{id}`, no `layerindex` edit)

Candidate (this commit): `/trainers/927`, `/trainers/1430`, `/trainers/2492` each
render `1 "Zone #" mention` (the existing layerindex view model reads
`positions[].zone_id` and prints `Zone #N`).
Pre-fix base `:8123`: the same three routes render **0** mentions. No
`layerindex` or template change was made or needed.

## Live schema conformance

`/usr/bin/python3` one-off with `jsonschema` 4.19.2 validating
`/api/v1/trainers/{npcId}` 200 against
`head/internal/surfaces/apiv1/openapi.json` (inlined local `$ref`s), on the
candidate preview (this commit):

```
PASS http://127.0.0.1:18080/api/v1/trainers/1430 (positions=[(1429, 12)])
PASS http://127.0.0.1:18080/api/v1/trainers/927 (positions=[(1429, 12)])
PASS http://127.0.0.1:18080/api/v1/trainers/2492 (positions=[(1458, 1497)])
EXIT=0
```

The pre-fix base `:8123` also passes the same check
(`positions=[(1429, null)]` etc.): the published `TrainerRecord` schema does not
constrain the `recorded` object, so this change is additive inside it and keeps
every required top-level key (`recorded`, `class_trainer`, `trainer_sets`,
`annotations`, `layers`, `attribution`, `kind: "trainer"`). Recorded so the
verifier does not read the PASS as a new assertion about positions.

## Gates run (exact commands and results)

- `cd head && go build ./... && go vet ./...` → exit 0 (BUILD_OK / VET_OK).
- CI mode: `env -u NOTTHOTT_DSN -u DATABASE_URL -u DSN go test -count=1 ./...`
  → **EXIT=0**, 52 packages `ok`, no `FAIL` lines.
- Doc lint: `cd toolkit && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest tests.test_doc_lint`
  → `OK` (9 tests).
- Live gate:
  `NOTTHOTT_DSN='<read-only DSN per card; value not reproduced>'
   go test -count=1 -v -run '^TestTrainerPositionsZoneGate$' ./internal/oracle2`
  → **exit 0, `--- PASS: TestTrainerPositionsZoneGate (2.81s)`**:
  ```
  sampled 10 trainers with positions from /home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite
  TABLE trainer=927 positions=1 non_null=1 1429->12
  TABLE trainer=1430 positions=1 non_null=1 1429->12
  TABLE trainer=2492 positions=1 non_null=1 1458->1497
  TABLE trainer=3047 positions=1 non_null=1 1456->1638
  TABLE trainer=4568 positions=1 non_null=1 1458->1497
  TABLE trainer=4732 positions=1 non_null=1 1429->12
  TABLE trainer=4773 positions=1 non_null=1 1420->85
  TABLE trainer=5484 positions=2 non_null=2 1453->1519 1453->1519
  TABLE trainer=5957 positions=1 non_null=1 1456->1638
  TABLE trainer=5958 positions=1 non_null=1 1454->1637
  SUMMARY trainers=10 positions=11 non_null_zone_id=11 vendors_mapped_ui_maps=20 held_mapped_ui_maps=54
  --- PASS: TestTrainerPositionsZoneGate (2.81s)
  ```

  Full log (`go test -v` output, 29 lines):
  ```
  === RUN   TestTrainerPositionsZoneGate
      trainer_api_zone_gate_test.go:153: sampled 10 trainers with positions from /home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite
      trainer_api_zone_gate_test.go:244: TABLE trainer=927 positions=1 non_null=1 1429->12
      trainer_api_zone_gate_test.go:246: trainer 927: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/927: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=1430 positions=1 non_null=1 1429->12
      trainer_api_zone_gate_test.go:246: trainer 1430: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/1430: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=2492 positions=1 non_null=1 1458->1497
      trainer_api_zone_gate_test.go:246: trainer 2492: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/2492: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=3047 positions=1 non_null=1 1456->1638
      trainer_api_zone_gate_test.go:246: trainer 3047: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/3047: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=4568 positions=1 non_null=1 1458->1497
      trainer_api_zone_gate_test.go:246: trainer 4568: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/4568: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=4732 positions=1 non_null=1 1429->12
      trainer_api_zone_gate_test.go:246: trainer 4732: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/4732: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=4773 positions=1 non_null=1 1420->85
      trainer_api_zone_gate_test.go:246: trainer 4773: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/4773: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=5484 positions=2 non_null=2 1453->1519 1453->1519
      trainer_api_zone_gate_test.go:246: trainer 5484: 2/2 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/5484: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=5957 positions=1 non_null=1 1456->1638
      trainer_api_zone_gate_test.go:246: trainer 5957: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/5957: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:244: TABLE trainer=5958 positions=1 non_null=1 1454->1637
      trainer_api_zone_gate_test.go:246: trainer 5958: 1/1 positions mapped with matching zone_id
      trainer_api_zone_gate_test.go:257: html /trainers/5958: Position rows render with zones (1 "Zone #" mentions)
      trainer_api_zone_gate_test.go:274: SUMMARY trainers=10 positions=11 non_null_zone_id=11 vendors_mapped_ui_maps=20 held_mapped_ui_maps=54
  --- PASS: TestTrainerPositionsZoneGate (2.81s)
  PASS
  ok  	github.com/ianweedlun/notthott/head/internal/oracle2	2.814s
  ```
- `go test -count=1 -run 'Trainer' ./internal/oracle2/...` with DSN → `ok`
  (2.754s); without DSN (hermetic, gate skips) → `ok` (0.024s).
- **Sabotage-run (test bites):** pre-fix `origin/main` worktree + the new gate
  test → **exit 1, `--- FAIL`**, with 11×
  `trainer N position 0: ui_map <map> is mapped but zone_id is null` and
  `non-null zone_id across 11 sampled positions: 0, want >= 5`
  (`/home/ian/.hermes/profiles/bender/cache/scratch/sabotage_prefix.log`).
  The same gate on the candidate passes, so the failure is the fix absence, not
  the test/environment.

## Notes / deliberate deviations

- The card asked for the independent mapping to be computed "via `pool`".
  PostgreSQL has no ui_map/area table (checked `information_schema.tables` for
  `ui_map|area|map`), so the gate uses `pool` for the **vendor position layer**
  (68 vendor records carry `zone_id` per position, built at load time from the
  client `UiMapAssignment`) as independent source 1, and a direct read-only read
  of held `oracle_zone_levels` as source 2, cross-checking every ui_map present
  in both (`vendor_mapped_ui_maps=20`, `held_mapped_ui_maps=54`; disagreement
  would fail the test). `pool` is still used for source 1; no sampled position
  relies on a single source.
- The gate test is `package oracle2_test`, not `oracle2`: `gatekit` →
  `semtest` → `render` → `oracle2` would be an import cycle for an in-package
  test. The hermetic mapping test stays in `package oracle2`.
- The gate test duplicates `layers_held.go`'s default held path
  (`/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite`) when
  `NOTTHOTT_HELD_SQLITE` is unset; when it is set, the preview inherits it and
  both sides use the same file.
- Held `oracle_zone_levels` has 826 rows / 54 ui_maps; all 22 ui_maps in trainer
  and vendor positions are covered. A ui_map absent from a future held export
  leaves that position nil (empty ≠ missing) and the gate reports it as a
  failure rather than guessing.
- Not changed: `zone_name` stays null (the held export has no zone-name table;
  the card says leave it untouched unless already present), and no
  `layerindex`/template change was made.

## Safety

- No push/PR/merge/deploy. No writes to `:8123` (GET-only checks); no prod
  writes — all DB access was read-only (`default_transaction_read_only=on`,
  `statement_timeout=15000`); the DSN is not reproduced here.
- No orphan previews: the manual candidate preview on `:18080` was stopped after
  the schema check; `gatekit` cleans up its own preview group.
- Working tree clean after the commit; `git diff --check` exit 0.