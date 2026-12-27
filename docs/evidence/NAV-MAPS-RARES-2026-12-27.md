# Maps and Rares navigation verification — 2026-12-27

Base: `8be521010100127628ec88a34cee892d45170c62be0f9592af41cdda78a8abf5` (fetched `origin/main`, already includes #414).

`head/internal/render/nav.go` changed by exactly two insertions in `DatabaseGroups()`, both in **The world**:

- After Zones: `{Label: "Maps", Href: "/maps", Glyph: "map"},`
- After NPCs: `{Label: "Rares", Href: "/rares", Glyph: "users"},`

Neither claims a `CountKind`. No removals or other list edits. The Database dropdown reads `DatabaseGroups()`; the HTML sitemap handler passes `SitemapGroups()` to the template, and the XML handler enumerates `PublicSurfacePaths()` from those same groups. No home, template, generated, budget or test file changes; `templ generate` was not run.

## Read-only preview results

`PORT=19241 bash scripts/verify_nav_maps_rares.sh` exited 0: `SUMMARY pass_count=17 fail_count=0`. Both `/` and `/sitemap` returned HTTP 200 with two server-rendered anchors per destination. On `/`, one is in the Database dropdown and one in the home grid; on `/sitemap`, one is in the dropdown and one in the sitemap body. `/maps` and `/rares` each returned direct HTTP 200. No JavaScript was needed to obtain the links.

| Sitemap XML baseline | `<loc>` count | Added paths vs live prod |
| --- | ---: | --- |
| Live prod (GET only) | 38 | — |
| Unmodified base preview | 41 | `/pets`, `/races`, `/travel` |
| Candidate preview | 43 | `/maps`, `/pets`, `/races`, `/rares`, `/travel` |

No live prod paths were removed and no candidate paths were duplicated. Against the unmodified base, only `/maps` and `/rares` were added. Running the new script on that base at `19243` exited 1 (`pass_count=8 fail_count=3`): both HTML link checks and the XML path check failed even though both destinations still returned 200.

### Density (full rendered HTML, Method M)

Budget: `/home/ian/notthott-serve/deploy/toolkit/density-budget.json`; unchanged.

| Route | Reading (base → candidate) | Map-label words | Hidden words (base → candidate) | DOM words (base → candidate) | Limits |
| --- | ---: | ---: | ---: | ---: | --- |
| `/` | 219 → 223 | 0 | 118 → 120 | 337 → 343 | Reading ≤235; map-label words ≤0; no DOM maximum |
| `/sitemap` | 165 → 167 | 0 | 70 → 72 | 235 → 239 | No pinned row in the deployed budget |

No density breach. Impeccable reported no new `(antipattern, selector)` pairs on `/` at either 1440×900 or 390×844 compared to live prod. Both shared the desktop `italic-serif-display` at `h1.hero-h.text-4xl` and mobile `straggler` at `p.sub.text-center`. At 390×844 (`is_mobile=False`), both new links computed to 12px in the open Database dropdown and in the sitemap body. Both documents measured 390px at a 390px viewport, and the dropdown and sitemap groups had no internal horizontal overflow.

## Other gates

- `go test ./internal/render/...` passed before editing; `go build ./...`, `go vet ./...`, `go test -count=1 ./internal/render/... ./internal/surfaces/home/...`, and full `go test ./...` passed in `head/` with the task's ext4 TMPDIR.
- `bash -n` and `shellcheck` passed; ports 1023, 8123, and an occupied 19246 were refused with exit 2. Preview and Chromium listeners were closed after the probes.
- `python3 -B toolkit/tests/test_doc_lint.py` and `git diff --check` passed in the worktree.

Local candidate only. No push, PR, merge, or deploy; prod HTTP requests were GET only and preview database sessions were read-only.
