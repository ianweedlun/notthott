# GitHub footer link verification — 2026-12-27

Base: `04beb30e56c5bdb1de8b776eb5312ac8faa0f63b27c2a6db12438dff969cd31e` (`origin/main` after fetch). The candidate adds one external `FooterLinks()` entry immediately after `Self-host`. Templates, local public paths, and budgets are unchanged. The only existing test change is the authorized two-line `/vendors` reading-count update described below.

## Live footer comparison

`PORT=19401 bash scripts/verify_footer_github_link.sh` exited 0 (`SUMMARY pass_count=16 fail_count=0`). The script built a loopback preview using the read-only PostgreSQL session. The production baseline at `http://127.0.0.1:8123` was accessed only with GET.

For every page in the table, both responses were HTTP 200. The candidate href set was exactly the production href set plus `https://github.com/ianweedlun/notthott`, with no removals. Each candidate footer contained exactly one such anchor, labeled `GitHub`, with both `noopener` and `noreferrer` in `rel`.

| Route | Production hrefs | Preview hrefs | Added | Removed |
| --- | ---: | ---: | ---: | ---: |
| `/` | 29 | 30 | 1 | 0 |
| `/items/25` | 29 | 30 | 1 | 0 |
| `/spells/116` | 29 | 30 | 1 | 0 |
| `/talents/druid` | 29 | 30 | 1 | 0 |
| `/maps` | 29 | 30 | 1 | 0 |
| `/rares` | 29 | 30 | 1 | 0 |
| `/trainers` | 29 | 30 | 1 | 0 |
| `/search?q=frostbolt` | 29 | 30 | 1 | 0 |

All 28 internal home-footer hrefs returned direct HTTP 200 on the preview: `/api/v1/openapi.json`, `/ask`, `/consumables`, `/corrections`, `/coverage`, `/data-releases`, `/data-releases/cookbook`, `/diff`, `/dungeons`, `/embed`, `/events`, `/item-sets`, `/items`, `/models/coverage`, `/mounts`, `/npcs`, `/objects`, `/quests`, `/reputation`, `/search`, `/sitemap`, `/spells`, `/talents`, `/titles`, `/trainers`, `/vendors`, `/whats-new`, `/zones`. The GitHub repository URL returned HTTP 200 with the prescribed curl user agent.

## Home layout and density

Playwright Chromium (`is_mobile=False`): the GitHub anchor computed to `12px` at both 1440×900 and 390×844; `document.documentElement.scrollWidth` was 1440px and 390px respectively. The anchor remained visible with JavaScript disabled. Full preview HTML measured 224 reading words against the base cap of 235 (0 breaches); the pre-fix preview measured 223 words.

Impeccable primary findings compared by `(antipattern, selector)`:

| Viewport | Production | Preview | New |
| --- | --- | --- | --- |
| 1440×900 | `('italic-serif-display', 'h1.hero-h.text-4xl')` | Same | None |
| 390×844 | None | None | None |

The verifier run before applying the Go change exited 1 (`pass_count=5 fail_count=11`): all eight footer checks saw zero GitHub repository anchors, and the two layout checks and the JavaScript-off link check also failed.

## Go gates

`go test -count=1 ./...` exited 0 on the unmodified base and exited 1 with the footer addition alone. `TestVendorsIndexNonRegression` counts the complete rendered `/vendors` response, including its shared footer: the new label made the count 149 rather than 148. The 2026-12-27 ruling authorized updating only the exact count and matching error message in `head/internal/surfaces/layerindex/layerindex_test.go:395–396`. The vendor lead, cell, and row assertions and page copy were unchanged.

On the final code, `go build ./...`, `go vet ./...`, `go test -count=1 ./internal/render/... ./internal/surfaces/layerindex/...`, and the full `go test -count=1 ./...` all exited 0. The footer verifier was rerun on port 19401 and still passed 16/16.
