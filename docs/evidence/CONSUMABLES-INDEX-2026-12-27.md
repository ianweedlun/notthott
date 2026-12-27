# `/consumables` Index Over Served Items (Class 0) — 2026-12-27

- **Slice:** `/consumables` index over served items (class 0), local commit only (no push, no PR, no merge, no deploy, no DB writes).
- **Base SHA:** `1c090995930789d3756af7878c7471a15139f2e4403ae0a11ed389502379dec3`
- **Branch:** `feat/consumables-index` (1 commit over base)
- **Template surface:** `head/internal/surfaces/itemsets/` — the smallest existing browse surface with an in-package `Querier` + `poolQuerier`/direct-SQL pattern (`itemsets.go`, `itemsets.templ`, `itemsets_templ.go`, `itemsets_test.go`; `releases/` and `zones/` are larger). `zones/` and `records/` were read as house references for the browse shell (`bfilters` form, `pager` nav, out-of-range honest state, `[Name]` bracket links, `IconTile`, `recordLink` quality-color markup).

## What Shipped

- **NEW package `head/internal/surfaces/consumables/`**
  - `consumables.go` — `Routes()` exports exactly one route: `GET /consumables`. No detail route, no API route. `Querier` interface (`BuildMeta`, `BrowseOptions`, `Browse`) with `poolQuerier` (direct read-only SQL on the PG statement store) and `WithQuerier` for hermetic tests.
  - `consumables.templ` + regenerated `consumables_templ.go` (templ v0.3.1118, run from `head/` module root; non-owned sibling `records/*_templ.go` regenerations reverted by explicit path).
  - `consumables_test.go` — hermetic fixture-store tests (11 tests) covering house conventions, pagination, filter mirroring, 400s, honest empty/out-of-range states, htmx fragment, missing-field honesty, DB error 500s and no-pool 503.
  - Page shell: own breadcrumbs (`Home > Consumables`), `<h1>Consumables</h1>`, house `bfilters` form (q / quality / slot / level_min / level_max wired to real class-0 facets), `#browse-results` list, JS-off pager, single `<script src="/embed/tooltips.js" defer></script>` on the full page, and a link to the existing `/api/v1/items` API.
  - Each row: `render.IconTile(iconID, name)` (the exact `/item-sets` list-icon markup `<span class="tt-icon ..."><img src="/icons/<id>.png" alt="..." loading="lazy" ...>`), `CONSUMABLE` badge, `[Name]` quality-colored link to `/items/{id}` carrying `data-notthott="item:<id>"`, `iLvl N · Req lvl N` detail (missing required level renders `Req lvl not recorded`), `#<id>`.
  - Data is **not duplicated**: the index lists only the columns needed for the list and links into the records surface at `/items/{id}` (records owns detail + provenance + per-record JSON `/api/v1/items/{id}`). `records/` has 0 diff.
  - Empty states: filtered 0 → `No consumables match these filters.` (+ Clear filters); unfiltered 0 → `No consumables in this index — the export holds none of this kind.`; out-of-range page → HTTP 404 honest out-of-range page (`Out of range — requested page N is beyond the last page L.`), mirroring `/items`.
- **ONE registration in `head/cmd/notthott/main.go`**: the single additive registration is the two-line pair every surface uses — one import line `"github.com/ianweedlun/notthott/head/internal/surfaces/consumables"` and one router entry `consumables.Routes(),` next to `records.Routes(),`. No other wiring file exists (surfaces register via `platform.NewRouter(pool, routeGroups ...[]platform.Route)` in `main.go`; there is no routes registry file).
- **NEW `scripts/verify_consumables_index.sh`** (`100755`) — universal self-start `PORT` gate (any integer 1024–65535 except 8123) + `ss -tln` bound refusal, read-only `DSN` (`PGOPTIONS='-c default_transaction_read_only=on'` + DSN `options`), preview build/env copied from `scripts/verify_zone_tooltips.sh`, trap-kills preview and verifies the port is free, inline Python only (`PYTHONDONTWRITEBYTECODE=1`, no `.py` files).
- **NEW `docs/evidence/CONSUMABLES-INDEX-2026-12-27.md`** (this record; the only new `.md`).

## Class Source Rule (exact)

Client export `ItemSparse` has no class column; the served class statement is the client `Item.ClassID` row, loaded as kind `item_detail`, property `class_id`, source `client:Item.ClassID` (25,305 rows in PG; 0 duplicate `(entity_id, property)` groups).

Exact class-0 predicate used by the store (and replicated read-only in the verify script):

```sql
SELECT count(*)
  FROM public.statements s
  JOIN public.entities e ON e.kind = 'item' AND e.id = s.entity_id
 WHERE s.kind = 'item_detail' AND s.property = 'class_id'
   AND (s.value_json #>> '{}') = '0'
```

- Measured served class-0 total: **1,993** (identical count via the effective-row view `public.v_field_provenance` for the same predicate: `view=1993`).
- Honest limit vs `HELD-DATA-FEASIBILITY-2026-12-23.md` §8 (2,484 client `Item` class-0 rows): the served PG statement store only carries `item_detail.class_id` for the 25,305 items with an `ItemSparse` row; the remaining 491 client class-0 items have no `item_detail` statement in PG and are therefore not in this served index (they are also not served on `/items/{id}`).
- The six index columns (`name`, `quality`, `item_level`, `required_level`, `inventory_type`, `icon_id`) are read with the same effective-row order `public.v_field_provenance` uses (`ORDER BY rank DESC, guid LIMIT 1`) as correlated lookups over the 1,993 class-0 ids. Equivalence was measured against `v_field_provenance` for all 1,993 class-0 items across all six properties: `total=1993`, `name_diff=0 q_diff=0 il_diff=0 rl_diff=0 sl_diff=0 ic_diff=0`. This shape was chosen after measuring that joining the view seven times made `level_min`/`level_max` filters take 45 s+ (statement timeout / 500); the correlated-lookup page now renders in ~0.2 s including facets and count.

## Filters (mirrored from `/items`, records surface)

- Parameter names mirrored exactly: `q`, `quality`, `slot`, `level_min`, `level_max`, `page`, `page_size` (default 50, max 100). No new param names invented.
- 400-on-invalid mirrored exactly (same messages): `invalid page %q` (non-int / `< 1`), `invalid page_size %q` (`< 1` or `> 100`), `invalid quality %q`, `invalid slot %q`, `invalid level_min %q`, `invalid level_max %q` (non-int / `< 0`).
- Measured `/items` behavior on prod `http://127.0.0.1:8123` before implementing: `?page=abc` → 400, `?page=0` → 400, `?page=-1` → 400, `?page_size=abc` → 400, `?quality=abc` → 400; `?page=999` → **404** with `Out of range — requested page 999 is beyond the last page 643.` `/consumables` mirrors that honest out-of-range state (404, 0 item rows), not a fabricated 200 list.
- Facets come from the real class-0 set: qualities `{0,1,2,3,4}` (labels via `render.DecodeQuality`) and inventory types `{0,1,2,3,7,8,22}` (labels via `render.DecodeInventoryType`); every select has rows behind it.

## API

- **No API surface added**: `Routes()` has only `GET /consumables`; `openapi.json` has 0 diff; no `/api/v1/consumables` route or link is rendered. API parity is the existing items API: the index links `/api/v1/items`, and each linked `/items/{id}` record carries its `/api/v1/items/{id}` JSON link.

## Allowlist / Diff Discipline

Changed paths (7; exact allowlist):

1. `docs/evidence/CONSUMABLES-INDEX-2026-12-27.md` (new)
2. `head/cmd/notthott/main.go` (wiring: +1 import, +1 route entry)
3. `head/internal/surfaces/consumables/consumables.go` (new)
4. `head/internal/surfaces/consumables/consumables.templ` (new)
5. `head/internal/surfaces/consumables/consumables_templ.go` (new, regenerated)
6. `head/internal/surfaces/consumables/consumables_test.go` (new)
7. `scripts/verify_consumables_index.sh` (new, `100755`)

Zero diff: `records/`, `apiv1/`, `askengine/`, `surfaces/ask/`, `dungeons/`, `zones/`, `home/`, `itemsets/`, `layerindex/`, `reputation/`, `search/`, `render/`, `toolkit/`, `openapi.json`, `density-budget.json`, doc-lint manifests, `README.md`/`head/README.md`, all pre-existing `*_test.go`; 0 `.py` files.

## Verification Gates (measured)

- `gofmt -l head/internal/surfaces/consumables/ head/cmd/notthott/`: clean (no output).
- `cd head && go build ./...`: exit 0.
- `cd head && go vet ./internal/surfaces/consumables/...`: exit 0.
- `cd head && go test -count=1 ./...`: **exit 0** (all packages `ok`; no pre-existing `*_test.go` edited).
- `cd head && go test -count=1 -v ./internal/surfaces/consumables/...`: **11 PASS** (`TestRoutesRegistersConsumablesIndexOnly`, `TestBrowsePageHouseConventions`, `TestBrowsePaginationPage2`, `TestBrowseFiltersMirrorItemsVocabulary`, `TestBrowseInvalidParamsReturn400`, `TestBrowseEmptyStates`, `TestBrowseOutOfRangeIsHonest404`, `TestBrowseHXFragment`, `TestBrowseMissingFieldStatesStayHonest`, `TestBrowseDatabaseErrors`, `TestBrowseNoPoolIs503`).
- Read-only SQL `SELECT count(*) FROM public.statements`: **863,001** (this slice adds no statements).
- `PORT=19035 ./scripts/verify_consumables_index.sh`: **exit 0**, `SUMMARY pass_count=23 fail_count=0`; port 19035 free after preview. Highlights: `total_matches_sql rendered=1,993 sql=1993`; `page1_rows_le_50 rows=50`; `item_links_data_notthott links=50 mismatched=[]`; `rendered_icons_200 checked=44 bad=[]`; `tooltips_script_once count=1`; `th_no_underscore_outside_details th_total=0`; `pagination_page2_different_rows page2_rows=50 overlap=0`; `out_of_range_page_999_honest status=404 item_links=0`; `invalid_page_params_400 {'abc':400,'0':400,'-1':400}`; `invalid_filter_params_400` all 400; `sample_10_ids_class0_in_sql` 10/10; `full_sweep_all_class0_on_pages pages=40 collected=1993 unique=1993 dups=0 not_on_any_page=0`; Playwright desktop 1440×900 and mobile 390×844 no overflow, `pw_zero_pageerrors`, hover tooltip visible + `/api/v1/items/274048` 200 + Escape hides; screenshots written to a `mktemp -d`, reviewed visually, deleted.
- `PORT=19202 ./scripts/verify_consumables_index.sh`: **exit 0**, `SUMMARY pass_count=23 fail_count=0`; port 19202 free.
- Pre-fix live prod sabotage (`EXTERNAL_BASE=http://127.0.0.1:8123 PORT=19035 ./scripts/verify_consumables_index.sh`): **exit 1**, `SUMMARY pass_count=4 fail_count=18` (prod returns 404 for `/consumables`, 400 checks get 404; deterministic).
- Port gate: `PORT=8123` / `PORT=1023` / `PORT=abc` / `PORT=65536` → exit 2 `refused_port_range`; bound 19035 (socket holder) → exit 2 `port_already_in_use`.
- Official density CLI: `PYTHONDONTWRITEBYTECODE=1 python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:19035 --json` → exit 0, **13 rows, `breaches: []`, `ok: true`**. `/consumables` measured with `density_budget.measure_html`: `{"reading": 691, "map_label_words": 0, "hidden_in_closed_details": 12, "dom": 703, "closed_details": 1}` (within the 800-reading cap; 50 rows/page).
- Impeccable (`TMPDIR=/tmp/imp-tmp .../impeccable detect http://127.0.0.1:19035/consumables --no-advisory --json --viewport <vp>`): 1440×900 `[]` (0 findings); 390×844 `[]` (0 non-advisory). Without `--no-advisory` at 390×844: 1 advisory `straggler` — the shared shell footer disclaimer ("…countries."), identical to live prod `/items` at 390×844 (1 advisory, 0 non-advisory) → **0 new non-advisory findings**.
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: exit 0 (9 tests OK); `python3 scripts/doc_lint.py`: exit 0.
- `git diff --check`: 0; 0 untracked files after commit; 0 pre-existing `*_test.go` edits; 0 `.py` files.
- `/home/ian/notthott-serve/check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"`: `verdict MATCH`. Note: prod advanced from the card's base `1c090995…` to `946b490ca7fa28dcf326dfd159343b6a04862a25f5626d60a7b994cb31fd1e18` (a descendant of base, the 12px surface typography floor PR) during this run; our branch stays on the card's base `1c090995…` with 1 commit and touches no file that `946b490…` touched (`dungeons/`, `zones/`, `home/` templates vs our new package + `main.go` registration + script + doc).

## Measured Limits & Follow-ups

1. **Discoverability (no nav/home edit — forbidden files):** `/consumables` is not linked from the primary nav (`render/render.go` `NavLinks()` lives in `render/`, 0 diff allowed) and not in the `/` browse kindgrid (`home/` is a concurrent HARD-forbidden surface). Neither carries a browse-links hook we may edit from the new package. Follow-up: add a `Consumables` nav link in `render/render.go` or a kindgrid card in `home/` (owner: render/home slice) — no code change here.
2. **Sidecar icon gap (pre-existing, not a code defect):** of 1,993 class-0 items, 1,991 have a `/home/ian/notthott-icons/<icon_id>.png` sidecar. Item `244231` (`Ensemble: Stillwater Fisher Attire`, page 15) references FDID `6893245`, which has no PNG in the sidecar — `/items/244231` already emits `/icons/6893245.png` and returns 404 there too; item `276637` (`Currency Wallet`) has `icon_id=0`, so `IconTile` emits no `<img>` (no `/icons/0.png`). The verify script checks every rendered icon URL on the fetched pages (page 1: 44 unique, all 200). Follow-up: extract FDID `6893245` into the icon sidecar (data/art lane, outside this repo).
3. **Not-indexed class-0 rows:** 491 of the 2,484 client `Item` class-0 rows have no `ItemSparse` row and therefore no `item_detail.class_id` statement in the served PG store; they are absent from this index and from `/items/{id}` alike. Follow-up (only if wanted): import class for non-sparse `Item` rows as a separate layer; not a surface change.
4. **API:** no `/api/v1/consumables` was added (by design). If an API index with a class filter is ever required, it belongs to a separate `apiv1/` slice (openapi change).
5. **Base drift:** prod/origin moved to `946b490…` (descendant of `1c090995…`); rebase onto `origin/main` before landing if the orchestrator wants the candidate re-based (patch-id clean; no overlapping files).
