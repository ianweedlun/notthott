# TRAVEL-SURFACE — /travel and /travel/nodes/{id} (2026-12-27)

Dated evidence record for Kanban task `t_d175aa7c`. Local-only candidate commit on
branch `feat/travel-surface`, built on exact base
`2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267`.
Never pushed, merged or deployed; prod `:8123` and `notthott-go.service` untouched.

## 1. Held data and measured SQL counts

Database: `oracle_v3_f1_b777b9da`, accessed read-only via
`PGOPTIONS='-c default_transaction_read_only=on'` and DSN
`options='-c default_transaction_read_only=on'`. Build metadata comes from
`oracle2.QueryBuildMeta` (SQL `SELECT COALESCE(MAX(target_build), ''), COUNT(*) FROM public.statements`);
measured `MAX(target_build)` = `1.60.1.71619`.

Layer and sources for every taxi statement (`public.statements`):

- layer: `client`
- `taxi_node` sources: `client:TaxiNodes.Name_lang` (`node_name`), `client:TaxiNodes.ContinentID` (`continent_id`), `client:TaxiNodes.Pos_0` (`x`), `client:TaxiNodes.Pos_1` (`y`)
- `taxi_path` sources: `client:TaxiPath.FromTaxiNode` (`from_node`), `client:TaxiPath.ToTaxiNode` (`to_node`), `client:TaxiPath.Cost` (`cost`), `client:TaxiPathNode` (`points`, `path_points`)

Measured counts:

| Query | Result |
| --- | --- |
| `SELECT count(DISTINCT entity_id) FROM public.v_field_provenance WHERE kind='taxi_node'` (and `public.entities WHERE kind='taxi_node'`) | 101 |
| `node_name` / `continent_id` / `x` / `y` winning rows for `taxi_node` | 101 / 101 / 101 / 101 |
| `continent_id` breakdown (`0`, `1`, `30`, `2991`) | 51, 47, 2, 1 |
| `taxi_path` entity count (`public.entities` and distinct `entity_id` on `cost`) | 328 |
| `taxi_path` property winning rows (`from_node`, `to_node`, `cost`, `path_points`, `points`) | 328, 328, 328, 327, 327 |
| `taxi_path` row missing `points` / `path_points` | `entity_id = '472'` (`from_node=0`, `to_node=24`) |
| `cost` range and zero-cost count (`property='cost'`) | min `0`, max `1030` copper; `42` rows have `cost = 0` |
| `max(statement_count)` on `taxi_node` / `taxi_path` | `1` (no multi-statement conflicts; all drawers are single-statement) |

### Endpoint 0 sentinel and parallel paths (measured, not assumed)

`taxi_node` entity IDs range `1` to `3361`; there is NO `taxi_node` row with
`entity_id = '0'`. In `taxi_path`:

- `14` paths have `from_node = 0` (path `472` is `0 -> 24`; `13` paths are `0 -> 0`).
- `13` paths have `to_node = 0` (exactly the `0 -> 0` set; `0` paths have `to_node = 0` with `from_node <> 0`).
- Only real node affected is node `24`, which receives path `472` from endpoint `0`.
- Handling: endpoint `0` is rendered as plain text `Node 0 (no flight point record)` and is NEVER linked to `/travel/nodes/0`. This keeps every emitted `<a href>` resolving HTTP 200. The browse drawer's Data sources note states this explicitly.
- Parallel directed paths exist: `(from_node=84, to_node=85)` has 2 `taxi_path` entities (`494` and `10552`, both `cost=0`, 17 waypoints). Outgoing/incoming columns and route tables count directed `taxi_path` rows per endpoint (labelled `Outgoing` / `Incoming` on browse and `Outgoing flight routes (N)` / `Incoming flight routes (N)` on detail), so a parallel pair counts 2 route rows and outgoing count equals the number of rendered outgoing route rows.

## 2. Continent naming evidence (verified from held rows; no guessed names)

Continent labels are resolved ONLY where held rows name the continent; any other
`continent_id` falls back to the honest string `Continent ID <n>` (`continentDisplayName`).

| `continent_id` | Rendered continent name | Held SQL proof (read-only on `public.v_field_provenance`) |
| --- | --- | --- |
| `0` | `Eastern Kingdoms` | Query A returned `0 \| Eastern Kingdoms \| 26` — 26 `zone` rows with `continent_id = 0` carry `continent_uimap_name = "Eastern Kingdoms"`. |
| `1` | `Kalimdor` | Query A returned `1 \| Kalimdor \| 23` — 23 `zone` rows with `continent_id = 1` carry `continent_uimap_name = "Kalimdor"`. |
| `2991` | `Zephras Isle` | Query A returned `2991 \| Zephras Isle \| 1` — `zone` row with `continent_id = 2991` carries `continent_uimap_name = "Zephras Isle"`. |
| `30` | `Alterac Valley` | Query B returned `2597 \| 30 \| 1459 \| Alterac Valley` — held `zone` row `entity_id = '2597'` has `continent_id = 30`, `uimap_id = 1459`, `uimap_name = "Alterac Valley"` (`continent_uimap_name` is NULL for continent 30, so `uimap_name` of the map's own zone row is used; also corroborated by client DB2 `Map.ID=30, MapName_lang='Alterac Valley'` and `zoneMapNameByID[30]` in `head/internal/surfaces/zones/zones_filter_labels.go`). |

Query A (cited verbatim):

```sql
WITH z AS (
  SELECT entity_id,
         max(value_json::text) FILTER (WHERE property='continent_id')::int AS continent_id,
         max(value_json#>>'{}') FILTER (WHERE property='continent_uimap_name') AS continent_uimap_name
  FROM public.v_field_provenance WHERE kind='zone' GROUP BY entity_id
)
SELECT continent_id, continent_uimap_name, count(*) AS zone_rows
FROM z WHERE continent_uimap_name IS NOT NULL AND continent_id IN (0,1,30,2991)
GROUP BY 1,2 ORDER BY 1;
```

Query B (cited verbatim):

```sql
WITH z AS (
  SELECT entity_id,
         max(value_json::text) FILTER (WHERE property='continent_id')::int AS continent_id,
         max(value_json#>>'{}') FILTER (WHERE property='uimap_id') AS uimap_id,
         max(value_json#>>'{}') FILTER (WHERE property='uimap_name') AS uimap_name
  FROM public.v_field_provenance WHERE kind='zone' GROUP BY entity_id
)
SELECT entity_id, continent_id, uimap_id, uimap_name FROM z WHERE entity_id='2597';
```

Which IDs lack a held name: NONE of the 4 held `taxi_node` continent IDs lack a held name —
all four (`0`, `1`, `30`, `2991`) resolved from held `zone` rows above. The `Continent ID <n>`
fallback is still implemented and unit-tested for any future/unknown `continent_id`.
All 4 values are also the exact options in the `continent` `<select>` (built from
observed distinct `taxi_node.continent_id` values — never an empty or invented facet).

## 3. Cost semantics

- `cost` is a client copper integer (`client:TaxiPath.Cost`). The held data records 42 paths with `cost = 0`; semantics for zero cost (quest/scripted transport vs free service) are not separately stated in held statements, so `0` renders plainly and exactly as `0 copper` — never labelled "free".
- Non-zero costs render human gold/silver/copper parts PLUS the exact raw copper integer in parentheses, e.g. `110` -> `1 silver 10 copper (110 copper)`, `1234` -> `12 silver 34 copper (1234 copper)`. Costs under 100 render `<n> copper`. Exact copper is also carried in `data-cost-copper` on each route row and `.route-cost` cell.
- On `/travel`, `Min–max copper` shows the exact raw integer lowest–highest outgoing `cost` (`mn–mx`, `mn copper` when equal, `—` when no outgoing path). Verified per row against SQL in the browser DOM oracle (`verify_travel.sh` gate b).

## 4. SVG schematic projection method (JS-off complete)

On `/travel/nodes/{id}` (`projectOutgoingPolylines`):

- Plots held `points` `(x, y)` coordinates of every outgoing `taxi_path` row that has a non-empty valid `points` array. No map art, terrain or external tiles are drawn.
- Fixed `viewBox="0 0 720 360"`, inner padding `24` user units (`innerW = 672`, `innerH = 312`).
- Uniform scale `s = min(innerW/spanX, innerH/spanY)` preserves aspect ratio; screen x = `offX + (x - minX)*s`, screen y = `offY + (maxY - y)*s` (Y inverted so client north `+y` points up on screen). Centered via `offX`/`offY` letterbox offsets, so all coordinates stay inside `[0, 720] x [0, 360]`.
- Division-by-zero / identical-point guard: any axis span `< 1.0` (`svgMinSpan`) is replaced with `1.0`. Non-finite (`NaN`/`Inf`) coordinates are skipped; a path with no finite points is omitted. Unit test `TestSVGProjectionAndDegeneratePoints` exercises an identical-point path and asserts all `points` pairs are finite and inside the viewBox.
- Accessibility and honest labelling: `<svg role="img" aria-labelledby="path-plot-title path-plot-desc">` with `<title>` and `<desc>`, adjacent `<p id="path-plot-note">` explaining it is schematic client waypoint geometry (north up, uniformly scaled, not map art), and the adjacent accessible `Outgoing flight routes` `<table>` listing the same routes with exact destinations, costs and waypoint counts. If a node has no outgoing waypoint geometry, no empty `<svg>` is emitted — an honest `.empty-plot` message renders instead.

## 5. Provenance and house UX-copy compliance

- Per-field drawers use `render.ProvenanceDrawer` unmodified on node field rows (`node_name`, `continent_id`, `x`, `y`) and on the `cost` field row of every route table row. `render/` was not touched.
- All `<details class="prov-drawer">` render closed (no `open` attribute) with `layer`, `source`, `build`, `client` and `1.60.1.71619` inside, and `text-xs` (>= 12px computed font size) on summary and body.
- `/travel` carries a closed `<details class="prov-drawer text-xs">` Data sources disclosure with layer/build/source strings and the endpoint-0 note.
- Zero occurrences of `statement model`, `held layer`, `v_field_provenance`, `winning statement`, `Provenance-first` or `tweaks-forever` outside `<details>` (verified in both `travel_test.go` and `scripts/verify_travel.sh`).

## 6. Gate outputs (real, captured on this worktree)

### Go build / vet / package tests and full suite

```
$ cd <worktree>/head && go build ./... && go vet ./... && go test ./internal/surfaces/travel/...
ok  	github.com/ianweedlun/notthott/head/internal/surfaces/travel	(cached)
GATE_RC=0
```

All 12 package unit tests passed (`go test -v` showed 12 `--- PASS` lines, 0 failures), including:
nil-pool 503 fallback, filter/pagination/overflow conventions, 400/404 validation, parallel paths,
endpoint-0 non-linking, SVG projection bounds and identical-point fallback, closed drawers,
no jargon outside `<details>`, exact cost formatting and Method M density <= 800.

Full suite `go test ./...` (log captured during this run): `EXIT=0`, `49` package `ok` lines,
`0` `FAIL` lines.

### `main.go` diff vs base

Only the two permitted line insertions (`git diff` added lines, tabs shown as `	`):

```text
+	"github.com/ianweedlun/notthott/head/internal/surfaces/travel"
+						travel.Routes(),
```

### `scripts/verify_travel.sh` — `PORT=19121` (exit 0)

```
Building preview binary from /home/ian/.hermes/kanban/boards/notthott/workspaces/t_d175aa7c/repo/head ...
PASS travel_browse_status status=200
PASS a_totals_match_sql flight_points=101/101 paths=328/328
PASS b_row_accuracy_sql_oracle_13_nodes_4_continents sampled=13 cids=[0, 1, 30, 2991] browse_bad=[] detail_bad=[]
PASS b_negative_id_controls_400_404 abc=400 999999=404
PASS b_nonexistent_q_honest_empty_no_dead_links status=200 rows=0 dead_links=[]
PASS b_continent_select_real_values_filter bad=[]
PASS b_page_validation_400_and_overflow_404 {'/travel?page=abc': 400, '/travel?page=0': 400, '/travel?page=-1': 400, '/travel?page=9999': 404}
PASS c_no_jargon_outside_details_and_closed_prov_drawers pages=4 jargon_bad=[] drawer_bad=[]
PASS d_all_anchors_200_and_last_page_link checked_hrefs=214 bad=[] last_href=/travel?page=3 last_ok=True
PASS f_density_method_m_within_house_800_reading_cap travel_reading=527 mounts_reading=430 budget_routes=13 budget=/home/ian/notthott-serve/deploy/toolkit/density-budget.json detail={'reading': 527, 'map_label_words': 0, 'hidden_in_closed_details': 103, 'dom': 630, 'closed_details': 5}
PASS e_playwright_12px_floor_zero_overflow_and_js_off font_fails=[] js_off_rows=50 js_off_poly=13 js_off_routes=26 detail=/travel/nodes/25
PASS e_impeccable_clean_both_viewports findings=[]
SUMMARY pass_count=12 fail_count=0
```

- Density comparison: `/travel` page 1 Method M `reading = 527` words (`map_label_words = 0`) vs `/mounts` page 1 `reading = 430` words; universal house reading cap 800 is not breached. Budget file `/home/ian/notthott-serve/deploy/toolkit/density-budget.json` was read only and never edited.
- Impeccable: `0` non-advisory findings on `/travel` and `/travel/nodes/25` at both `1440x900` and `390x844`. The only raw detector entry is 1 advisory (`severity: advisory`, `advisory: true`, `antipattern: straggler`) on the shared site-wide footer disclaimer `p.disclaimer.leading-relaxed` (`"Inc."` wrap inside `render.Shell` footer, identical across all house pages); advisory findings are excluded per house convention (`scripts/verify_nav_ux.sh`). All counts here are reported transparently.
- JS-off Playwright: `/travel` renders 50 `.travel-row` rows and `/travel/nodes/25` renders 13 `<polyline>` elements and 26 route rows with `java_script_enabled=False`.
- 12px font floor checked over all rendered text nodes (excluding only `script`/`style`/`noscript`/`svg` non-CSS-px user units) AND over `details.prov-drawer > summary` both with drawers closed and after opening all drawers; 0 horizontal overflow at `1440x900` and `390x844`.

### Pre-fix `EXTERNAL_BASE` probe (GET-only against `:8123`, exit 1)

```
Using EXTERNAL_BASE=http://127.0.0.1:8123 in GET-only mode (no preview started)
FAIL travel_browse_status status=404 expected=200
PRE_FIX_SIGNATURE /travel returned HTTP 404 on EXTERNAL_BASE=http://127.0.0.1:8123 (expected 200; /travel missing on pre-fix server)
FAIL PRE_FIX_SIGNATURE_travel_missing http=404
SUMMARY pass_count=0 fail_count=2
```

Exit code was `1` (`rc_ext_prefix=1`). No preview, browser or non-GET request was made.

### Port gate checks (real outputs)

- `PORT=80`: `FAIL refused_port port=80 ...` / `SUMMARY pass_count=0 fail_count=1`, exit `2`.
- `PORT=8123`: `FAIL refused_port port=8123 ...` / `SUMMARY pass_count=0 fail_count=1`, exit `2`.
- `PORT=19123` with an active listener bound on `127.0.0.1:19123`:
  `FAIL port_already_in_use port=19123` / `SUMMARY pass_count=0 fail_count=1`, exit `2`.

### Doc-lint and diff hygiene

```
$ cd <worktree>/toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py'
.........
----------------------------------------------------------------------
Ran 9 tests in 0.447s

OK
```

`git diff --check` and `git diff --check 2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267` exit 0.

## 7. File allowlist compliance

Files added/changed relative to base:

- `head/internal/surfaces/travel/travel.go` (new)
- `head/internal/surfaces/travel/travel.templ` (new)
- `head/internal/surfaces/travel/travel_templ.go` (new, generated from `head/` via `/home/ian/go/bin/templ generate -f internal/surfaces/travel/travel.templ`)
- `head/internal/surfaces/travel/travel_test.go` (new, hermetic fake `Querier` tests — no DB or external files needed)
- `head/cmd/notthott/main.go` (exact 1 import line + 1 `travel.Routes(),` line only)
- `scripts/verify_travel.sh` (new, chmod +x)
- `docs/evidence/TRAVEL-SURFACE-2026-12-27.md` (new, this record)

`go.mod`, `render/`, `home/`, `apiv1/`, `openapi*`, `toolkit/density-budget.json` and budget-dict
test literals are untouched.
