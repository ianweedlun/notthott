# Homepage Index shortcuts deduplication — 2026-12-27

## Root cause and scope

[The navigation evidence](NAV-UX-2026-12-27.md) says the legacy cards were kept in a collapsed drawer to preserve old DOM and raw-HTML test assertions. Collapsing the drawer hid the duplicates without removing them from `<main>`. The home template deletes only base lines 86–96, from `<details class="legacy-kinds mt-6">` through its closing tag, including the summary and card loop. `Browse the reference`, the template signatures, and `home.go` are unchanged. `home_templ.go` was regenerated from `head/`.

The home semantic test now checks for legacy drawer/card absence, exactly one main link per affected href, and unique intent-card hrefs. The only other test edit removes the obsolete Items count string from the raw HTML assertions; the other JS-off assertions, live-PG test, and density budgets are unchanged. Before removing the markup, the migrated regression test failed on the drawer, all eight legacy cards, the summary, and all eight href multiplicities.

## Live comparison

Base: `561dbbef8bfcc5fc6307f2a8d0d6d6264c59c58e823dedd844fa6432cdf3c5c3`. Production was queried by GET at `http://127.0.0.1:8123/`; the candidate used a separate loopback preview and `oracle_v3_f1_b777b9da` with read-only session options. No production service or data changes.

| Href | Production links in `<main>` | Preview links in `<main>` | Preview GET |
| --- | ---: | ---: | ---: |
| `/quests` | 2 | 1 | 200 |
| `/spells` | 2 | 1 | 200 |
| `/items` | 2 | 1 | 200 |
| `/npcs` | 2 | 1 | 200 |
| `/objects` | 2 | 1 | 200 |
| `/zones` | 2 | 1 | 200 |
| `/item-sets` | 2 | 1 | 200 |
| `/dungeons` | 2 | 1 | 200 |

Preview: four intent groups with 22 unique intent-card hrefs; zero legacy drawers, cards, or raw occurrences of `Index shortcuts`.

Full-page Method M (production → preview): reading **224 → 222** (cap 235), map-label words **0 → 0** (cap 0), hidden words **120 → 72**, DOM words **344 → 294**, and closed details **5 → 4**. The base budget file matched the deployed copy byte-for-byte. The Go semantic test also measured 222 reading words and zero map-label words.

| Viewport | Impeccable primary (prod → preview) | Advisory (prod → preview) | New finding identities |
| --- | ---: | ---: | ---: |
| 1440 × 900 | 1 → 1 | 0 → 0 | 0 |
| 390 × 844 | 0 → 0 | 1 → 1 | 0 |

At both sizes, visible `<main>` text had a 12 px minimum, document width matched viewport width, homepage JS reported no page errors, submitting `Frostbolt` returned HTTP 200 with 16 matching spell links, and clicking Quests reached `/quests` with HTTP 200. With JavaScript disabled, the search input, heading and all eight browse links remained visible. Desktop screenshot (outside Git): `/home/ian/notthott-artifacts/home-no-index-shortcuts-candidate.png`.

## Gates

- `PORT=19471 bash scripts/verify_home_no_legacy_index_shortcuts.sh`: exit 0, `SUMMARY pass_count=35 fail_count=0`. Port guards refused privileged, forbidden, out-of-range, nonnumeric, and occupied ports. Preview and CDP listeners closed after the run.
- `go build ./...` and `go vet ./...` from `head/`: exit 0. `go test -count=1 ./...`: 51 tested packages passed, four packages had no test files; live-DSN tests were skipped in that run.
- Focused home tests passed under the normal environment and with empty DSN; `TestLivePGHome` skipped without a DSN and passed against the explicit live read-only DSN.
