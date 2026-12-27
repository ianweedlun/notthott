# Dungeon Fields Property Human Labels, Status Badge Floor, and Value Grammar (2026-12-27)

- **Issue:** #381 (QA-UX-ROUND-79 RED — `<td>` label cells outside `<details>`)
- **Base SHA:** `c0ffda662878ca71f165d220c6e4f9d10afcd5536bda6fd7e2a15064bd6843ce` (deployed prod, `check-sha.sh` MATCH)
- **Branch:** `fix/dungeon-field-labels`
- **Scope:** `head/internal/surfaces/dungeons/` + new verifier script + this evidence record

## Root Cause

Dungeon detail pages render the Fields & provenance Property label in a
`<td class="font-mono">{ f.Label }</td>` cell (`dungeons.templ:385`), not a `<th>`, so the
#370 `<th>`-only sweeps missed it. `dungeonPropLabel` (`dungeons.go:524-543`) mapped only 8
properties and fell through `return prop`, leaking snake_case machine keys
(`dungeon_zones`, `group_finder_activities`, `instance_type_id`) and raw lowercase keys
(`encounters`, `entrance`) beside human labels on 47/48 served dungeons.

Two bundled defects in the same package: the Status cell badge used
`badge badge-xs badge-ghost font-mono` and computed 10px (below the house 12px functional
floor), and the structured Value summaries were ungrammatical
(`1 group-finder activities`, `N dungeon zone(s)`).

## Fix Summary

- `head/internal/surfaces/dungeons/dungeons.go`
  - `dungeonPropLabel`: added 5 missing cases covering the measured 13-property Fields
    union: `instance_type_id` -> `Instance type ID` (distinct from existing
    `instance_type` -> `Instance type`), `encounters` -> `Encounters`,
    `entrance` -> `Entrance`, `group_finder_activities` -> `Group-finder activities`,
    `dungeon_zones` -> `Dungeon zones`. Existing cases and the `return prop` default are
    unchanged.
  - New helper `pluralNoun(n int, singular, plural string) string`: returns the singular
    form iff `n == 1`, else plural (`0` takes plural).
  - `formatStructuredField`: `group_finder_activities` renders `%d group-finder %s`
    (`1 group-finder activity`, `2 group-finder activities`); `dungeon_zones` renders
    `%d dungeon %s` (`1 dungeon zone`, `2 dungeon zones`, `0 dungeon zones`) — the
    previous `"N dungeon zone(s)"` form is gone. `encounters` and `entrance` summaries
    are unchanged.
- `head/internal/surfaces/dungeons/dungeons.templ`: only line 387 changed — Status badge
  classes gain `text-xs` (`badge badge-xs badge-ghost font-mono text-xs`). The label cell
  keeps `font-mono`; the defect was the raw key text, not the style.
- `head/internal/surfaces/dungeons/dungeons_templ.go`: `templ generate -f
  internal/surfaces/dungeons/dungeons.templ` run from `head/` (only this file regenerated).
- `head/internal/surfaces/dungeons/dungeon_field_label_test.go` (NEW): hermetic tests for
  all 13 property labels (no `_`, no fallthrough, distinct `Instance type` vs
  `Instance type ID`), grammar cases for 0/1/2 activities and zones, rendered fixture
  asserting every label cell is human, every Status badge carries `text-xs`, and the
  rendered Value cell is `1 group-finder activity`.
- `head/internal/surfaces/dungeons/json_cell_test.go`: **orchestrator-authorized pin-literal
  update only** (4 exact-equality string literals; no loosening, renames, or deleted
  cases): line 47 `1 group-finder activities` -> `1 group-finder activity`; line 48
  `1 dungeon zone(s)` -> `1 dungeon zone`; line 98 `0 dungeon zone(s)` -> `0 dungeon zones`;
  line 99 `2 dungeon zone(s)` -> `2 dungeon zones`. Line 97 `0 group-finder activities`
  is unchanged.
- `scripts/verify_dungeon_field_labels.sh` (NEW, `100755`): self-start preview verifier
  (`PORT` gate any integer 1024..65535 except 8123 + `ss -tln` bound refusal; read-only
  `DSN`; `EXTERNAL_BASE` GET-only mode; trap-kills preview and verifies port free; inline
  Python only, `PYTHONDONTWRITEBYTECODE=1`, `html.parser` tracking `<main>`/`<details>`).
  Sweeps 15 dungeon pages (`36, 109, 229, 409, 48, 249, 33, 47, 70, 129, 209, 349, 230,
  90, 533`) covering all 13 Fields properties; checks first-column label cells for **both
  `<th>` and `<td>`** in `tr[data-field]` outside `<details>` contain 0 `_` and exactly
  match the expected human label; checks group-finder/dungeon-zone grammar incl. the live
  `1 group-finder activity` and `1 dungeon zone` cases; checks encounters/entrance
  summaries intact; checks API `fields` candidate vs prod deep-equal; Playwright measures
  the Status badge computed font size >= 12px on `/dungeons/36`.

## Label Map (measured 13-property union across all 48 dungeons, `v_field_provenance` kind='dungeon')

| property | before | after |
|---|---|---|
| `name` | Name | Name |
| `instance_type` | Instance type | Instance type |
| `instance_type_id` | `instance_type_id` | Instance type ID |
| `zone_id` | Zone ID | Zone ID |
| `zone_name` | Zone name | Zone name |
| `min_level` | Min level | Min level |
| `max_level_suggestion` | Max level suggestion | Max level suggestion |
| `max_players` | Max players | Max players |
| `encounter_count` | Encounter count | Encounter count |
| `encounters` | `encounters` | Encounters |
| `entrance` | `entrance` | Entrance |
| `group_finder_activities` | `group_finder_activities` | Group-finder activities |
| `dungeon_zones` | `dungeon_zones` | Dungeon zones |

Before-fix `<td>` label cells containing `_` across the 48 live dungeon pages:
`dungeon_zones` x35, `group_finder_activities` x44, `instance_type_id` x47 (47/48 pages;
dungeon `3002` has no snake_case row). Lowercase raw labels without underscores also
present: `encounters` x48, `entrance` x25. `<th>` label cells with `_`: 0.
After-fix sweep (candidate preview, all 48 pages, 504 `tr[data-field]` rows): 0 label
cells containing `_` (both `<th>` and `<td>`), 0 raw lowercase field keys; every page's
label column uses only the 13 human labels above.

## Complete 48-Dungeon Before/After Label Table (HTML first-column cells outside `<details>`)

| dungeon | rows | before label cells | after label cells |
|---|---|---|---|
| 33 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 34 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 36 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 43 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 47 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 48 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Name, Zone ID, Zone name |
| 70 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 90 | 10 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Name, Zone ID, Zone name |
| 109 | 12 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Min level, Name, Zone ID, Zone name |
| 129 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 189 | 9 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max players, Name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max players, Name |
| 209 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 229 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Name, Zone ID, Zone name |
| 230 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 249 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 289 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 309 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 329 | 11 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 349 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 389 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 409 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 429 | 12 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Name, Zone ID, Zone name |
| 469 | 13 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 509 | 12 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Min level, Name, Zone ID, Zone name |
| 531 | 12 | dungeon_zones, Encounter count, encounters, entrance, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Entrance, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Min level, Name, Zone ID, Zone name |
| 533 | 12 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 2720 | 5 | Encounter count, encounters, Instance type, instance_type_id, Name | Encounter count, Encounters, Instance type, Instance type ID, Name |
| 2784 | 10 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2789 | 10 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2791 | 9 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2804 | 9 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2832 | 10 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2856 | 10 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2875 | 12 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 2921 | 5 | Encounter count, encounters, Instance type, instance_type_id, Name | Encounter count, Encounters, Instance type, Instance type ID, Name |
| 2959 | 12 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 2970 | 11 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 2974 | 11 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name, Zone ID, Zone name |
| 2981 | 9 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2994 | 9 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2998 | 10 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 2999 | 10 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 3001 | 9 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 3002 | 2 | Encounter count, encounters | Encounter count, Encounters |
| 3039 | 9 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 3049 | 5 | Encounter count, encounters, Instance type, instance_type_id, Name | Encounter count, Encounters, Instance type, Instance type ID, Name |
| 3052 | 9 | Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |
| 3065 | 10 | dungeon_zones, Encounter count, encounters, group_finder_activities, Instance type, instance_type_id, Max level suggestion, Max players, Min level, Name | Dungeon zones, Encounter count, Encounters, Group-finder activities, Instance type, Instance type ID, Max level suggestion, Max players, Min level, Name |

## Grammar Rule and Measured Value Texts (48 dungeons)

Rule (`pluralNoun(n, singular, plural)` in `dungeons.go`): singular only when `n == 1`;
`0` and `>= 2` take the plural form.

| property | before | after |
|---|---|---|
| `group_finder_activities` | `1 group-finder activities` x33; `2 group-finder activities` x9; `3 …` x1; `4 …` x1 | `1 group-finder activity` x33; `2 group-finder activities` x9; `3 group-finder activities` x1; `4 group-finder activities` x1 |
| `dungeon_zones` | `1 dungeon zone(s)` x32; `2 dungeon zone(s)` x3 | `1 dungeon zone` x32; `2 dungeon zones` x3 |

## Status Badge Floor

`dungeons.templ:387` Status cell: `badge badge-xs badge-ghost font-mono` -> added
`text-xs`. Playwright computed `fontSize` on `/dungeons/36` Status badges: 10px (prod,
pre-fix) -> 12px (candidate, 11 badges, all 12px). Impeccable detector on `/dungeons/36`:
prod 1440x900 had 11 `undersized-ui-text` findings; candidate 1440x900 and 390x844 both
0 findings; prod 390x844 had 0.

## Follow-up (NOT touched — records package)

`/vendors/66` Fields `<th>` labels still include lowercase-but-underscore-free keys
`repairs`, `sources`, `visits` (beside `Distinct items`, `Entries`, `Last seen`, `Name`,
`Positions`, `Stock`). This is a records-package polish item (0 underscores, so the `<th>`
`_` gate passes); out of this card's `dungeons/` allowlist and left untouched.

## Verification Gates (exact candidate)

- `gofmt -l` on the changed/new Go files (`dungeons.go`, `dungeons_templ.go`,
  `dungeon_field_label_test.go`, `json_cell_test.go`): clean. Note: pre-existing
  `dungeons_detail_depth_test.go` is gofmt-dirty at base `c0ffda66` and left untouched
  (forbidden to edit pre-existing tests).
- `cd head && go build ./... && go vet ./internal/surfaces/dungeons/...`: exit 0.
- `cd head && go test -count=1 ./...`: exit 0 (all packages pass, incl. pre-existing
  `json_cell_test.go` with the authorized pin-literal updates).
- `cd head && go test -count=1 -v ./internal/surfaces/dungeons/ -run 'TestDungeonPropLabels|TestDungeonStructuredFieldPluralization|TestDungeonDetailFieldsRenderHumanLabelsAndBadgeFloor'`:
  all PASS.
- `PORT=19049 ./scripts/verify_dungeon_field_labels.sh`: exit 0, `SUMMARY pass_count=111
  fail_count=0`, port 19049 free after preview.
- `PORT=19272 ./scripts/verify_dungeon_field_labels.sh`: exit 0, `SUMMARY pass_count=111
  fail_count=0`, port 19272 free after preview.
- Pre-fix live prod sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123`): exit 1,
  `SUMMARY pass_count=51 fail_count=59`.
- `PORT=8123` refusal: exit 2 `refused_port_range`.
- All-48-dungeon preview sweep: 504 `tr[data-field]` rows, 0 `_` label cells after fix
  (before: 126 snake_case label cells across 47/48 pages).
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:19049 --budget
  toolkit/density-budget.json --json`: exit 0, `ok true`, `breaches []`, 13 rows (no
  dungeon route in the budget's 13 rows; no breach).
- `impeccable detect --no-advisory --json --viewport 1440x900|390x844` on `/dungeons/36`:
  candidate 0 findings at both widths vs prod 11 at 1440x900 / 0 at 390x844 -> 0 new
  non-advisory.
- Read-only SQL `SELECT count(*) FROM public.statements`: `863001` (matches base-era
  evidence; card text quoted `867090`, but the live `oracle_v2_b1_prod_02a730c3` read-only
  probe returns `863001` — no DB writes performed).
- `toolkit/tests/test_doc_lint.py`: 9 tests OK, exit 0.
- `git diff --check`: 0; `0` `.py` files; `0` unauthorized pre-existing `*_test.go` edits
  (only the 4 authorized `json_cell_test.go` literal lines).
- `/home/ian/notthott-serve/check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"`:
  `verdict MATCH` (`c0ffda662878ca71f165d220c6e4f9d10afcd5536bda6fd7e2a15064bd6843ce`).
