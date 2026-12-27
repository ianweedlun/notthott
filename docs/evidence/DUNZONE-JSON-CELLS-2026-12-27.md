# DUNZONE-JSON-CELLS-2026-12-27 — formatted structured Value cells (dungeons + zones half, issue #371)

**Base (deployed prod, verified `check-sha.sh` → `MATCH`):** `946b490ca7fa28dcf326dfd159343b6a04862a25f5626d60a7b994cb31fd1e18`
**Branch:** `fix/dunzone-json-cells` · **Backup ref:** `backup/dzjson-candidate`
**Scope:** `head/internal/surfaces/dungeons/` + `head/internal/surfaces/zones/` class-check only; item-sets half is a concurrent chain, untouched.

## Root cause

`dungeons.go` `formatFieldValue(r)` fell back to `oracle2.DecodeJSONString(r.ValueJSON)`, which returns the raw JSON text for non-string JSON values (arrays/objects). The Value `<td>` rendered that text visibly outside `<details>`. `zones.go` has the same `formatFieldValue` pattern, so all six named zone pages were probed before touching anything.

The row's provenance drawer (`render.ProvenanceDrawer`) already renders `row.ValueJSON` inside `<details class="prov-drawer">…<code>raw: …</code>`, so raw truth stays in the drawer without any template change.

## Rules chosen (dungeons.go `formatStructuredField`, typed `encoding/json` parse once)

| Property | Typed parse | Visible Value cell (outside `<details>`) |
|---|---|---|
| `encounters` | `[]oracle2.DungeonEncounter` | `N encounters · M with boss NPC links` (`M` = entries with non-nil `boss_npc`) |
| `group_finder_activities` | `[]oracle2.DungeonActivity` | `N group-finder activities` |
| `dungeon_zones` | `[]int64` | `N dungeon zone(s)` |
| `entrance` | `oracle2.DungeonEntrance` | `(x%, y%) on UiMap N` |

`dungeon_zones` and `entrance` were raw-JSON cells found by the full-`<main>` sweep on the same 8 dungeon pages; both were fixed in the same pass so zero raw-JSON Value cells remain outside `<details>` on the swept pages. Scalars are untouched (same `DecodeJSONString` path, 0 diff outside these four structured props). Malformed/absent JSON falls through to the previous decode path (no regression).

- `dungeons_templ_unchanged`: **true** (`dungeons.templ` / `dungeons_templ.go` untouched — the summary string is returned from `formatFieldValue`).
- `zones_templ_unchanged`: **true**.
- `raw_in_drawer`: **true** (verified for `encounters` and `group_finder_activities` in each row's `<details>` drawer by the verify script and the hermetic Go test).

## Dungeon before/after (10 card pages, prod `:8123` read-only probes)

Pre-fix: 8 of 10 pages carry the Fields table (13 and 0 are honest 404 "Dungeon not available" pages on prod and candidate). Each of the 8 had 4 raw-JSON Value cells outside `<details>`: `encounters`, `group_finder_activities`, `dungeon_zones`, `entrance` (32 raw cells total; the card's ≥20 pre-fix failure bar was met with `fail_count=56`). After fix: 0 raw-JSON Value cells outside `<details>` across all 10 pages.

| Dungeon | encounters `N` | `M` with `boss_npc` | group-finder activities |
|---|---:|---:|---:|
| 36 | 8 | 7 | 1 |
| 109 | 24 | 1 | 2 |
| 249 | 1 | 1 | 2 |
| 349 | 8 | 8 | 1 |
| 531 | 9 | 5 | 2 |
| 209 | 8 | 7 | 1 |
| 13 | 404 (no field table) | — | — |
| 409 | 11 | 1 | 2 |
| 0 | 404 (no field table) | — | — |
| 189 | 7 | 4 | 4 |

The verify script asserts rendered summary counts equal `/api/v1/dungeons/{id}` `fields` counts for every 200 page, and that `/api/v1/dungeons/{id}` `fields` are deep-equal to prod. API response bodies are unchanged (`0` diff in `apiv1/` and `openapi.json`).

## Zones class-check (measure first, before/after)

Probed `/zones/12`, `/zones/40`, `/zones/409`, `/zones/17`, `/zones/38`, `/zones/16591` on prod `:8123`: every Value cell outside `<details>` contains no raw JSON fragment (`{"`, `": "`, or leading `[`). `level_range` (734 zone statements in DB) is already formatted by `formatFieldValue` via `parseLR`; the 22 zone `dungeons` structured statements are not on these six probed pages. Per the card, zones render no leaking structured cells on live: `zones_leaks: []`, `zones.go` is **0 diff**, `zones.templ`/`zones_templ.go` are **0 diff**.

| Zone | Before raw-JSON Value cells | After raw-JSON Value cells |
|---|---:|---:|
| 12 | 0 | 0 |
| 40 | 0 | 0 |
| 409 | 0 | 0 |
| 17 | 0 | 0 |
| 38 | 0 | 0 |
| 16591 | 0 | 0 |

Zone map parity: `/static/zonemap.js` script count, `zone-pin` / `zone-spawn-pin` / `rare-spawn-pin` / `rare-spawn-pins` counts and `data-pin-kind` counts equal prod on default and `?rare=1` for all six zones (`verify_dunzone_json_cells.sh`).

## Verification evidence

- `scripts/verify_dunzone_json_cells.sh` (new, `100755`, inline Python `html.parser`, `PYTHONDONTWRITEBYTECODE=1`, no `.py` files):
  - `PORT=19041` → exit 0, `SUMMARY pass_count=107 fail_count=0`, `PORT_FREE port=19041`
  - `PORT=19232` → exit 0, `SUMMARY pass_count=107 fail_count=0`, `PORT_FREE port=19232`
  - `EXTERNAL_BASE=http://127.0.0.1:8123` (pre-fix prod) → exit 1, `SUMMARY pass_count=51 fail_count=56` (≥20 required)
  - `PORT=8123` → refused (exit 2, `refused_port_range`)
- `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"` → `MATCH`
- `gofmt` clean on changed Go files (pre-existing `dungeons_detail_depth_test.go` was already unformatted at base and is untouched); `go build ./...` 0; `go vet ./internal/surfaces/dungeons/... ./internal/surfaces/zones/...` 0
- `go test -count=1 ./...` exit 0; new `TestDungeonStructuredFieldsRenderSummariesAndRawInDrawer` and `TestDungeonStructuredFieldEmptyArraysSummarize` PASS (`-v`)
- DB read-only `SELECT count(*) FROM public.statements` → `863001`
- Density CLI (`toolkit/scripts/density_budget.py --base http://127.0.0.1:19042 --json`): `breaches: []`, exit 0
- Reading-word deltas (Method M, candidate preview vs prod, same DB/map-art sidecars):
  - `/dungeons/36`: reading 645 → 556 (−89), DOM 896 → 807
  - `/dungeons/109`: reading 643 → 503 (−140), DOM 962 → 822
  - `/dungeons/249`: reading 500 → 475 (−25), DOM 714 → 689
  - `/dungeons/349`: reading 603 → 505 (−98), DOM 887 → 789
  - `/dungeons/531`: reading 676 → 579 (−97), DOM 949 → 852
  - `/dungeons/209`: reading 676 → 579 (−97), DOM 935 → 838
  - `/dungeons/409`: reading 476 → 401 (−75), DOM 740 → 665
  - `/dungeons/189`: reading 590 → 484 (−106), DOM 836 → 730
  - `/zones/12`: reading 728 → 728 (0), DOM 3242 → 3242; `/zones/40`: 667 → 667 (0) — zone HTML identical to prod with map-art sidecar
- Impeccable detector, candidate vs prod (1440×900 and 390×844):
  - `/dungeons/36`: 1440 non-advisory 11 vs 11 (`undersized-ui-text` ×11 both); 390 non-advisory 0 vs 0
  - `/dungeons/109`: 1440 non-advisory 12 vs 12 (`undersized-ui-text` ×12 both); 390 non-advisory 0 vs 0
  - `/zones/12`: 1440 non-advisory 0 vs 0; 390 non-advisory 0 vs 0
  - New non-advisory findings: **0**. No `line-length` findings existed on prod or candidate at these viewports (the only non-advisory rule present is the pre-existing `undersized-ui-text`, unchanged).
- Pre-existing `*_test.go` edits: **0**. `.py` files added: **0**. `git diff --check` clean.
- Changed files:
  - `head/internal/surfaces/dungeons/dungeons.go` (+42 lines; import + `formatFieldValue` structured branch + `formatStructuredField` typed helpers)
  - `head/internal/surfaces/dungeons/json_cell_test.go` (new)
  - `scripts/verify_dunzone_json_cells.sh` (new, mode 100755)
  - `docs/evidence/DUNZONE-JSON-CELLS-2026-12-27.md` (new)
