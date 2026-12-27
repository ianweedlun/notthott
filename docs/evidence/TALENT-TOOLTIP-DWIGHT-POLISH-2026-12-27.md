# Talent hover tooltip: Dwight polish — 2026-12-27

Base: `04beb30e56c5bdb1de8b776eb5312ac8faa0f63b27c2a6db12438dff969cd31e` (`origin/main` after fetch). Browser inputs: read-only production data, `wowf` 1.60.1.71619 enUS, pinned production layer via loopback preview, Chromium 1260. No asset or data exports are committed.

## Change and regression

In `head/static/talents.js`, removed the label variable, `.tt-dlbl` creation, append, and three label assignments (base lines 152, 194, 204, 273, 277, 281). Changed the populated spell-link text (base line 289) to `[Name]`, retaining its `/spells/<id>` href, class, and empty-link behavior. The template CSS, position calculation, allocator, prerequisites, Unspent, formula cleaner, and record provenance are unchanged. The shipped talent verifier scripts do not pin the old suffix.

The new verifier failed on the untouched base with exit 1 (`pass_count=4 fail_count=27`). The first Druid tooltip's browser `innerText` before and after:

```text
TALENT
Starlight Wrath
Rank 0/5
Description (spell; client talent description empty)
Formula values are shown on the spell page.
Prerequisite: none
[Starlight Wrath] spell #16814
```

```text
TALENT
Starlight Wrath
Rank 0/5
Formula values are shown on the spell page.
Prerequisite: none
[Starlight Wrath]
```

The verifier also printed the first Mage tooltip (`Arcane Subtlety`, `Rank 0/2`, formula note, `Prerequisite: none`, `[Arcane Subtlety]`). The Starlight Wrath preview retains the existing fallback note, rather than adopting the mock's illustrative description sentence.

## Browser and build gates

| Script | Port | Exit | Pass | Fail |
| --- | ---: | ---: | ---: | ---: |
| `verify_talent_tooltip_clean_link.sh` | 19421 | 0 | 31 | 0 |
| `verify_talent_clean_hover.sh` | 19422 | 0 | 34 | 0 |
| `verify_talent_ui_parity.sh` | 19423 | 0 | 46 | 0 |
| `verify_talent_unspent.sh` | 19424 | 0 | 16 | 0 |

The new verifier covers 12 distinct cells across Druid and Mage at both viewport sizes, plus a click-to-allocate Rank 1 hover at each size. Each hover checked visible content, tooltip font sizes, viewport containment, and the linked spell's direct HTTP 200 response. Guard probes refused 1023, 8123, 65536, and an occupied 19425 with exit 2.

Computed styles match Dwight's `talent-mock.html` exactly at both 1440×900 and 390×844: `linear-gradient(rgb(19, 21, 25), rgb(14, 15, 19))`; border `rgb(107, 95, 74)`; radius `6px`; padding `10px 12px`; `.tt-name` `15px`, `rgb(240, 213, 138)`. A few right-column mobile hovers sit flush with the viewport edge; they do not overflow. No position code was changed. Screenshot (1440×900, Druid Rank 1): `/home/ian/notthott-artifacts/talent-hover-dwight-polish-candidate.png`.

- `impeccable detect --json --changed`: `[]`. Rendered CDP scans of both routes at both widths: zero primary findings; one advisory per mobile route on unchanged planner copy, outside the tooltip. The supplementary alignment instrument could not start its separate Chromium process (profile `SingletonLock` permission denied).
- Full-page Method M density matched deployed `a1e1b3c1b0919f2b1c22c8928030a9fc0d75d34aad79a3208df606d307a91d52`: 749 Druid and 1,581 Mage reading words; the deployed budget has no talent entries. The unchanged UI parity verifier passed its JS-off check.
- `go build ./...`, `go vet ./...`, and `go test -count=1 ./internal/surfaces/talents/...` all exited 0 with a read-only DSN and again with `NOTTHOTT_DSN=`. The full `NOTTHOTT_DSN= go test -count=1 ./...` exited 0. `node --check` on a scratch copy of `talents.js`, `bash -n` on the new verifier, `git diff --check`, and doc lint (9 passed) were green. Preview ports were cleared; no production service changes.
