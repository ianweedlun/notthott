# MAPS-GALLERY evidence — 2026-12-27

Card: `t_562063f4` (`/maps` gallery + `/maps/{id}` 301 bridge, `zones` package only, local commit).
Branch: `feat/maps-gallery` (backup ref `backup/maps-gallery-candidate`).
Base: `2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267`.
Pre-fix production (`http://127.0.0.1:8123`, read-only GET probes): `/maps` = **404**, `/maps/145` = **404**, `/zones/145` = **200**, `/zones/1036` = **200**, `/zones/1411` = **404**, `/zones/1433` = **404**. Production DB accessed READ-ONLY only (`PGOPTIONS='-c default_transaction_read_only=on'`, `options='-c default_transaction_read_only=on'`).

## What changed (file allowlist respected)

- `head/internal/surfaces/zones/zones.go`: ONLY the two added `Routes()` entries (`GET /maps` → `handleMapsGallery`, `GET /maps/{id}` → `handleMapsByID`); `git diff` on this file shows exactly +2 lines and 0 deletions. Existing handlers untouched.
- NEW `head/internal/surfaces/zones/zones_maps.go`: gallery + bridge handlers following `handleBrowse`/`handleDetail` dual path (`getQuerier` stub first, else `platform.PoolFromContext` + `oracle2.Query*`).
- NEW `head/internal/surfaces/zones/zones_maps.templ` + generated `zones_maps_templ.go` (`/home/ian/go/bin/templ generate` run from `head/` module root; 0 sibling templ files modified).
- NEW `head/internal/surfaces/zones/zones_maps_test.go`: hermetic fake `Querier` tests (no DB, no `/home/ian/notthott-external` dependency). `zones_test.go` not edited.
- NEW `scripts/verify_maps_gallery.sh` (mode 0755).
- NEW `docs/evidence/MAPS-GALLERY-2026-12-27.md`. No other files touched; no push, PR, merge, deploy, or service restart.

## Measured data facts and exact gallery selection rule

Measured via read-only SQL on `oracle_v3_f1_b777b9da`:

- Browsable `kind='zone'` entities (`QueryZonesBrowse` base set): **1,460** (all 1,460 `id` values match `^-?[0-9]+$`; 0 non-integer IDs). Negative integer IDs exist (e.g. `-1`); `/zones/-1` GETs 200.
- Zone entities carrying a `uimap_id` statement: **1,066** (394 have no UiMap assigned). Those 1,066 rows span **54 distinct UiMap IDs** (many subzones share a parent map, e.g. UiMap `1411` = Durotar is shared by ~40 zone records), and **all 54** distinct UiMap IDs have map art sidecar files in `/home/ian/notthott-maps/zone/art` (60 `.png` + 60 `.webp` files in that directory). Thus **1,066 of 1,460** browsable zones have map art available; page 1 at default filter measured **16 with map art on this page** out of 24 cards (12 distinct `/map-art/` image URLs on page 1).

**Chosen clean rule (all browsable zones, honest placeholder):** `/maps` lists every browsable zone matching the `QueryZonesBrowse` filters, SQL-paginated at default page size **24** (`page_size` also accepted if `1..50`, >50 or invalid → 400). A card renders `<img src="/map-art/..." loading="lazy" width height>` inside a fixed 3:2 aspect-ratio box only when `findArtFile(row.UIMapID, "")` resolves an existing sidecar file; otherwise it renders an honest `No map art available` placeholder in the same 3:2 box. Both stated total and on-page art count are shown and exposed as `data-total` / `data-count` on `.rmeta`: `Showing 1–24 of 1,460 matching zones (16 with map art on this page)`. Because `findArtFile` only returns `<uimap>.png` or `<uimap>.webp` basenames resolved under `zone/art/`, `zone/`, or the root of `mapArtDir` — the exact three candidate locations `handleMapArt` serves — every emitted `/map-art/` URL serves 200 (asserted in both unit and live verify gates).

**Route `{id}` vs `uimap_id` (measured distinction):** `/zones/{id}` and `QueryZoneDetail(ctx, id)` take the zone **entity ID** (`row.ID` / `det.ID`), not the UiMap ID (e.g. entity `145` "Algaz Gate" has `uimap_id = 1432`, and `/zones/145` returns 200 while `/zones/1432` is a different record's route ID). Gallery card links therefore use `/zones/{row.ID}` so every card link GETs 200, and `/maps/{id}` validates `QueryZoneDetail` on that same integer ID and redirects 301 to `/zones/{id}` — the exact contract exercised by sampling IDs out of `/maps` card hrefs.

Filters & provenance: house `bfilters` GET form (`action="/maps"`, native SSR submit, JS-off complete) reuses `parseBrowseFilter` parameter names `q`, `state`, `continent` and `buildControls` options (real `QueryZoneBrowseOptions` facets wired straight to `QueryZonesBrowse`). Invalid `page` (`abc`, `0`, negative) and invalid `page_size` → **400**; out-of-range page numbers reuse house `OutOfRangePage` **404** (with `platform.PageOffsetOverflows` guard). Provenance is functional-only via collapsed `<details class="prov-drawer text-xs">` per card (`Zone ID`, UiMap text, map art filename or `No map art file available`) — 0 brag jargon outside `<details>` and custom meta description avoids the default `Provenance-first` meta fallback.

## Route semantics (measured on preview `127.0.0.1:19141` unless noted)

| Request | Status | `Location` / body result |
|---|---|---|
| `GET /maps` | 200 | SSR gallery; `data-total="1460"` = SQL count 1,460; 24 `.map-card` cards; 16 with art, 12 distinct `/map-art/*.png` srcs all 200 `image/png`; 24 distinct `/zones/{id}` card links all 200, all bracketed `[Name]` |
| `GET /maps?page=2` | 200 | 24 cards (61 total pages at page size 24; `page` omitted from page-1 canonical links, `?page=2` works) |
| `GET /maps?page=abc` / `?page=0` | 400 / 400 | `parseBrowseFilter` page validation |
| `GET /maps?page_size=99` / `?page_size=0` | 400 | page size capped ≤50 |
| `GET /maps?q=zzzznomatchmapsq123` | 200 | `0 matching zones`, 0 `.map-card` and 0 card links, working `Show all maps` → `/maps` (200) |
| `GET /maps/{sample id}` (10 sampled from card hrefs, e.g. `145`) | 301 | `Location: /zones/{id}` (10/10 exact match); `curl -L`/follow lands 200 at `/zones/{id}` |
| `GET /maps/145?focus=12%2C34` | 301 | `Location: /zones/145?focus=12%2C34` (raw query preserved after `url.ParseQuery` validation) |
| `GET /maps/1036?map_layers=npc&focus=1%2C2` (unit) | 301 | `Location: /zones/1036?map_layers=npc&focus=1%2C2` |
| `GET /maps/99999999` (SQL-verified 0 rows for `kind='zone', id='99999999'`) | 404 | empty `Location` (never a blind 301 to a 404) |
| `GET /maps/abc` / `/maps/1abc` / `/maps/0` / `/maps/-5` | 400 | invalid or `<1` integer ID |
| `GET /maps/1%0d%0aX-Test:1` | 400 | no `X-Test` header emitted, no `Location` |
| `GET /maps/145?bad=%zz` (unit) | 400 | invalid query string rejected, no redirect |

Bridge path construction is always literal `"/zones/" + strconv.FormatInt(idVal, 10)` (local path of digits only, no host/scheme possible → no open redirect). `Location` headers on non-301 statuses are never set.

## Gate outputs (real recorded runs)

### 1. Go build / vet / tests (in `<worktree>/head`)

```
$ go build ./... ; echo build_exit=$?
build_exit=0
$ go vet ./... ; echo vet_exit=$?
vet_exit=0
$ go test ./internal/surfaces/zones/...
ok  	github.com/ianweedlun/notthott/head/internal/surfaces/zones	0.109s
zones_test_exit=0
$ go test ./... ; echo all_test_exit=$?
all_test_exit=0   (48 packages reported ok, 0 failures; log grep for non-'ok'/non-'no test files' lines was empty)
```

Hermetic unit tests use `mapsFakeQuerier` + `t.TempDir()` PNG fixture (`SetMapArtDir` restored in `t.Cleanup`) and `platform.NewRouterWithPinger` — zero DB or external-directory dependency.

### 2. Sabotage proof (temporary edits to `zones_maps.go`, restored byte-identical afterwards via `cp` from pre-sabotage backup; restored `go test -run 'TestMaps'` = `ok ... 0.008s`)

Sabotage 1 — inserted `http.NotFound(w, r); return` at top of `handleMapsGallery`:
```
=== SABOTAGE 1: /maps returns 404 ===
--- FAIL: TestMapsGalleryHermetic200CountsArtAndBracketLinks (0.00s)
FAIL	github.com/ianweedlun/notthott/head/internal/surfaces/zones	0.006s
FAIL
```

Sabotage 2 — made `if det == nil` issue a blind 301 to `/zones/<id>` instead of 404:
```
=== SABOTAGE 2: /maps/{id} blind-301 unknown ID ===
--- FAIL: TestMapsByIDBridgeSemantics (0.00s)
    zones_maps_test.go:274: /maps/99999999 status = 301, want 404
    zones_maps_test.go:278: /maps/99999999 Location = "/zones/99999999", want ""
FAIL
FAIL	github.com/ianweedlun/notthott/head/internal/surfaces/zones	0.003s
```

### 3. `PORT=19141 ./scripts/verify_maps_gallery.sh` (exit 0; server self-started with `--map-art-dir` and killed cleanly, port released verified)

```
PASS maps_status_200 status=200
PASS gallery_counts_accurate stated_total=1460 sql_total=1460 rendered_cards=24 data_count=24
PASS gallery_map_art_srcs_200_image_ctype checked=12 bad=[]
PASS gallery_zone_links_200_and_bracketed distinct_links=24 bad=[] non_numeric=[] unbracketed=0
PASS maps_page2_works status=200 page2_cards=24 last_page=61
PASS maps_malformed_page_400 codes={'page=abc': 400, 'page=0': 400}
PASS maps_bogus_search_honest_empty_with_back_link status=200 cards=0 card_links=0 back_links=1 back_status=200
PASS maps_by_id_sample_301_exact_location sampled=10 ok=10 bad=[]
PASS maps_by_id_301_preserves_query status=301 location=/zones/145?focus=12%2C34
PASS maps_unknown_id_404_no_blind_redirect nonexistent_verified=True status=404 location=''
PASS maps_malformed_and_injection_safe abc=400 crlf_id=400
PASS maps_follow_redirect_lands_200 final_status=200 final_url=http://127.0.0.1:19141/zones/145
PASS zero_provenance_brag_outside_details found=[]
PASS playwright_12px_floor_no_overflow_and_js_off 1440x900(overflow=0,min_fs=12,cards=24,js_off_cards=24,js_off_links=24) 390x844(overflow=0,min_fs=12,cards=24,js_off_cards=24,js_off_links=24)
PASS impeccable_zero_new_findings_both_viewports 1440x900:non_adv=0 total=0 rules=[] 390x844:non_adv=0 total=0 rules=[]
PASS density_measure_html_within_budget reading=663 hidden=299 dom=962 universal_max_reading=800 (no /maps budget row; budget untouched) budget_file=/home/ian/notthott-serve/deploy/toolkit/density-budget.json
SUMMARY pass_count=16 fail_count=0
```

Port gate checks (script exits 2 with `SUMMARY pass_count=0 fail_count=1`):
- `PORT=80` → `FAIL refused_port port=80` exit 2; `PORT=8123` → `FAIL refused_port port=8123` exit 2; occupied port refused in self-start mode.

`EXTERNAL_BASE` pre-fix probe (GET-only, no server started):
```
$ EXTERNAL_BASE=http://127.0.0.1:8123 ./scripts/verify_maps_gallery.sh ; echo external_exit=$?
Using EXTERNAL_BASE=http://127.0.0.1:8123 (read-only GET-only mode)
PRE_FIX_SIGNATURE /maps=404 /maps/145=404 (both 404 before bridge)
SUMMARY pass_count=0 fail_count=1
external_exit=1
```

Density: measured with `toolkit/scripts/density_budget.py` `measure_html` and checked against `/home/ian/notthott-serve/deploy/toolkit/density-budget.json` (fallback `toolkit/density-budget.json`). `/maps` has no dedicated budget row (new route); it passes the budget's universal 800-word reading gate at `reading=663` (`hidden_in_closed_details=299`, `dom=962`). Budget file never edited.

Screenshots (outside git, not committed): `/tmp/maps-gallery-shots-19141/maps-1440x900.png` and `maps-390x844.png` — visually inspected (clean 4-column desktop grid, single-column mobile stack, no overflow, bracket links, honest placeholders).

### 4. Doc-lint and whitespace / allowlist checks

```
$ (cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py')
.........
----------------------------------------------------------------------
Ran 9 tests in 0.178s

OK
doclint_exit=0
$ git diff --check
diffcheck_exit=0
$ git diff --stat <base>
 head/internal/surfaces/zones/zones.go | 2 ++
 1 file changed, 2 insertions(+)
```
(`git diff` on `zones.go` contains ONLY the two added `Routes()` lines; post-commit `git diff --check <base>..HEAD` also exit 0.)
