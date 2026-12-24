# QA-UX-ROUND-23 — Filters fix batch F1–F4 + D5 (PR #88, squash 79cb2d5)

Date: 2026-12-23 (round run 2026-12-23, EST)

## Deploy gate header (verbatim)

```
deployed_sha   61e8f3c2bd75a51c559040be08d7069139294a7d40b8611930eefaafbb5a8254
target_sha     61e8f3c2bd75a51c559040be08d7069139294a7d40b8611930eefaafbb5a8254
manifest_code  61e8f3c2bd75a51c559040be08d7069139294a7d40b8611930eefaafbb5a8254
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Target: `https://notthott.weedlun.me` at origin/main tip 61e8f3c (= squash of filters fix
batch 489f09d, PR #88). Repo working tree at 61e8f3c (one untracked file: QA-UX-ROUND-21.md).

## Scope

docs/evidence/SEARCH-FILTERS-BRIEF.md §9.1 rulings, tickets F1–F4 + D5. Verified against the RULED
semantics; no decided point re-opened. F5 (API parity) correctly out of scope — its
absence is expected and was checked, not assumed.

## Verdict: PASS with 1 RED (low severity, cosmetic-but-visible)

Every ruled behavior is implemented and live-correct. One visible defect in the new
D5 UI: the Quest level select renders a duplicate sentinel option.

## Verification (all live against deployed 61e8f3c unless noted)

### F1 — quest level band 0–60, outliers clamped/labeled

- `?level_min=61`, `?level_max=61`, `?level_min=-1` → **400** each (bounds 0–60 enforced).
- `?level_min=60&level_max=60` → **1,797** results = census 1,792 @ 60 + 5 over-cap
  (3×61, 1×62, 1×65). Clamped, not lost — matches brief §1.3 count exactly.
- Over-cap rows render `Level 65 (above the 60 cap)` in row detail (observed on page 1;
  count parity covers the 61/62 rows).
- UI note present: `Quest levels above 60 count as 60 in a level band.` (§3.4 obligation).

### F2 — page beyond last = 404

- `?page=99999` → **404**, body: "Requested page 99999 is beyond the last page (128). Go
  to the last page" with a working last-page link. No "Page 9999 of 128" anywhere.
- Boundary: default page size 50 → `?page_size=20&page=319` → 200, `Page 319 of 319`;
  `page=320` → **404**.
- Non-defect note: a filtered result set smaller than one page (e.g. 22 results) correctly
  renders no pager; I initially flagged this and retracted it after reading
  `INDEX_PER_PAGE = 50`.

### F3 — unnamed/negative zones labeled, filter-by-ID intact

- `/quests` offers exactly 28 `Unknown zone (ID -n)` options (-1 … -369), no `Zone -369`
  anywhere. Matches the census (28 negative of 154 zone values).
- `?zone=-369` → 200, filters by raw ID and returns the expected rows.

### F4 — slot 0 = "Non-equippable", bucket kept

- `/items?slot=0` → 200, **12,710** results (= census 39.6% of all items), option label
  `Non-equippable`, no `Slot 0`. Exact-match bucket preserved, not dropped.

### D5 — explicit unknown options for NULL side/zone/level

- `?side=unknown` → **297** (= NULL side census); `?zone=unknown` → **507**; 
  `?level_unknown=unknown` → **3**. All three count-parity with SQL predicates.
- Labels: `Unknown side (no side recorded)` / `Unknown zone (no zone recorded)` /
  `Unknown level (no level recorded)`; help note "Unknown …" options match records with
  no value recorded" present.
- Sentinel on a control without one → 400 (`?slot=unknown` on /items; mixed
  `?zone=unknown&side=99` → 400).

### Contract invariants

- URL state + JS-off parity: filter form is server-rendered
  `<form class="bfilters" method="get" action="/quests">`; every probe above was plain
  curl, no JS. Pagination/paging URLs carry filters (`_browse_href`).
- No API/OpenAPI change: `openapi.json` contains no `level_unknown`/unknown-sentinel
  entries; `/api/quests?level_min=61` → 404 (route never existed — F5 correctly absent).
- Full suite: `python -m pytest tests` → **624 passed, 122 subtests passed** (5m17s) at
  61e8f3c.

### Impeccable detector (live URL, both widths)

`/quests`, `/items`, `/npcs`, `/objects` at 1440x900 and 390x844: **CLEAN, 8/8 runs**.
The standing baseline advisory (`footer > div` body-text-viewport-edge at 390 on every
page) did not fire on the browse pages — evidently resolved on this build.

## Findings

### QA23-RED-1 — Duplicate "unknown" option in the Quest level select (RED, low severity)

- **Where:** `/quests` filter form, `level_unknown` select (deployed 61e8f3c).
- **Actual:** two `<option value="unknown">` in the same select:
  `Unknown level (no level recorded)` **and** `Unknown (no value recorded)`.
- **Expected:** one sentinel option per control.
- **Cause (read from 79cb2d5):** `_select` appends `(“unknown”, unknown_label or default)`
  when `unknown_clause` is set, but the `level_unknown` call already passes
  `("unknown", "Unknown level (no level recorded)")` in its `options` list — the sentinel
  is added twice with two different labels. `zone`/`side` calls pass no sentinel in
  `options`, which is why they render once. Both options behave identically
  (`?level_unknown=unknown` → the 3 NULL-level quests), so this is confusing, not broken.
- **Repro:** `curl -s https://notthott.weedlun.me/quests` → two options share
  `value="unknown"` in the Quest level select.
- **Fix hint:** drop the explicit sentinel tuple from the `level_unknown` `options`
  argument (or skip the append when `("unknown", …)` is already present).
- Any user opening the Quest level dropdown sees this; filing RED on visibility, severity
  low.

No other findings. Known advisories not re-reported: /ask straggler, /spells/87
flat-type-hierarchy (Round 22 baseline).

## Ticket triage (pragmatism filter)

- QA23-RED-1: RED — real defect, any user of the quest level filter sees it.
- Filtered-result-no-pager: retracted (WHITE — my misread of the default page size).
