# T3 — Talent calculator: point-picker + shareable builds on `/talents/{tabID}`

Date: 2026-12-27 · Card: `t_ab66fcca` · Branch: `feat/talent-calculator` ·
Base: `85ecff0377fb4c5141331f4c4ec89b67d7ed5450e9fd1c5318e9295205af3081` (deployed prod —
`check-sha.sh` MATCH).

## Scope

`head/internal/surfaces/talents/` (planner VM + server `?b=` validation + templ cells),
the new `head/static/talents.js` asset, one embed line in `head/static/static.go`
(`//go:embed … talents.js …` — the only wiring needed to serve `/static/talents.js`),
the new verifier `scripts/verify_talent_calculator.sh`, and new
`head/internal/surfaces/talents/planner_test.go`. No `.py` file; `toolkit/` untouched;
no API route / `openapi.json` / ask changes; **zero edits to pre-existing
`*_test.go`** anywhere (existing `talents_test.go` and the T2 surface contract are
unchanged — `verify_talents_surface.sh` still passes). No push, no merge, no deploy.

## Provenance honesty

- **Data comes from statements only.** Names, tiers, columns, max ranks
  (`len(spell_ranks)`), and prerequisite pairs (`prereq_talents`) are rendered from
  the same `v_field_provenance` VM as T2; the browser reads the SSR-rendered cell
  attributes (`data-talent-id`, `data-max-rank`, `data-tier`,
  `data-prereq='[{"id":N,"rank":R}]'`, `data-rank`) and never re-fetches (0
  xhr/fetch requests observed; the asset contains no `fetch(`/`XMLHttpRequest`).
- **The budget is a UI convention, not a data claim.** Every tree page renders once
  (inside the planner panel, 12px): *"Planner follows standard Classic talent rules:
  level 60 → 51 points, max 31 per tree, 5 points spent per tier row. These are
  planner conventions, not client-table statements."*

## Rules enforced (identical Go model + `talents.js`)

| Rule | Server (`plannerModel`) | Client (`talents.js`) |
|---|---|---|
| Max rank per talent | `len(spell_ranks)`; a pair with rank > max is ignored + notice | `data-max-rank`; clicks above max are no-ops |
| Prerequisite gating | every `prereq_talents` pair: prereq talent rank >= required rank (rank 0 pairs are satisfied at 0) | `data-prereq` pairs read from cells; same comparison |
| Tier unlock | tier T needs `5 * T` points spent in tiers strictly below T in that tree (tier 0 always open) | same, computed from cell `data-tier`/`data-rank` |
| Tree cap | 31 per tab (sibling trees tracked separately) | 31, panel `data-tree-cap` |
| Class total cap | 51 across the three trees of the class (`class_mask`) | 51 = tree spent + `data-other-build` sibling spend |
| No stranded removals | `removePoint` re-validates the whole build: no stranded prereq dependent and no stranded tier row | right-click / Shift+click / Shift+Enter removes only if the remaining build stays fully legal |

Removal blocks both a prerequisite dependent (e.g. `[Combustion]` needing 2 in
`[Critical Mass]`) and a tier row that would lose its unlock (removing tier-0 points
while a tier-1 point is spent).

## Shareable build encoding (`?b=`)

`b=<talentId>:<rank>,<talentId>:<rank>,…` — **class-wide**, ascending numeric talent
id, rank > 0 only, no zero-rank entries (e.g. `b=26:5,30:2`, or a 51-point Mage build
`b=26:5,30:5,34:5,…,37:4,38:3,…,1649:3`). `history.replaceState` keeps the URL in
sync on every add/remove/reset; the empty build removes `b`. Talents from the other
two trees of the same class are validated server-side, counted toward the 51 total,
carried in the planner panel's `data-other-build` attribute, preserved in the URL,
and surfaced as `Other trees in this build: [Frost] 25` links that carry the same
`?b=` build to the sibling tree page. Server-side legality uses a deterministic fixed
point (pairs sorted by talent id and retried) so a legal link that lists a higher-tier
talent before its filler still resolves. Illegal pairs are dropped and counted; the
legal remainder is rendered with the notice *"Part of this build link was invalid and
has been ignored"*.

## Server `?b=` validation matrix

Measured live against the preview (all `200` unless noted; never `500`):

| Input | Result |
|---|---|
| `?b=26:3,30:2` (legal) | rendered ranks 3 & 2, pips `●●●○○`, tree 5, total 5, no notice |
| `?b=99999:5` (unknown id) | 200, build 0, notice |
| `?b=99999:5,26:3` (unknown + legal) | 200, legal remainder 26 rank 3, notice |
| `?b=26:99` (rank > max) | 200, 26 rank 0, notice |
| `?b=34:5` (tier 1 locked at 0 below) | 200, 34 rank 0, notice |
| `?b=36:1` (prereq + tier unmet) | 200, 36 rank 0, notice |
| all Fire talents at max (46 > 31) | 200, tree 31, notice |
| all Fire + all Frost at max (71 > 51) | 200, total 51, notice |
| `?b=<Fire 26 + Frost 25>` | 200, tree 26, total 51, no notice, sibling line Frost 25 |
| duplicate id (`26:3,26:2`) | 200, first entry wins (rank 3), notice |
| rank 0 (`26:0`) | 200, ignored, notice |
| `?b=` (empty) | 200, no build, no notice |
| malformed (`abc`, `:`, `1:`, `:1`, `26:3,`, overflow `99999999999999999999:1`, `26:1:2`) | **400 `Invalid build link.`** |

**House-mirror choice for malformed `?b=`:** the house answers 400 for bad query
parameters that carry record/id state (`/talents/abc` → 400 `Invalid talent tree ID.`,
`/records?page=abc` → 400 `invalid page "abc"`, `/zones/abc` → 400), while
non-binding caps are ignored (`/search?limit=abc` falls back to the default). `b`
carries build state, so malformed syntax is a 400 with the same `http.Error` shape
as `/talents/abc`; well-formed-but-illegal pairs are semantic misses answered 200
with the legal remainder + honest notice (mirroring the house's honest 404/empty-state
convention). Verified live: `/talents/abc` and `?b=abc` both answer 400.

## Rendering & a11y choices

- **Planner panel** above the grid (`<section id="talent-planner"
  aria-label="Talent planner">`): `<h2>Talent planner</h2>` (JS-off fallback),
  counters `N/31 points in this tree · M/51 points in this class` in an
  `aria-live="polite"` paragraph, a one-line usage hint, optional sibling-tree links,
  the `Copy link` / `Reset` buttons, an optional `role="status"` invalid-link notice,
  and the disclosure text. All text is `text-xs` (12px) or `text-sm`; measured floor
  in the panel is 12px at 1440 and 390.
- **Pips.** T2's `.talent-pips` (exactly `len(spell_ranks)` filled `●` = max rank) is
  kept byte-for-byte so the T2 surface + `verify_talents_surface.sh` contract stands.
  The planner rank is a separate row per cell: `.talent-rank-pips`
  (`●` spent + `○` remaining, always `max-rank` glyphs, `aria-hidden="true"`) plus
  the readable rank text `3/5`. The JS updates both in place and mirrors the rank in
  `data-rank`.
- **Click affordance.** Left-click on a cell adds a point (clicks inside the spell
  link, `<details>`/`<summary>` or a button are ignored so navigation/tooltips/drawers
  keep working); right-click or Shift+click removes one. JS sets `cursor:pointer` and
  a title hint on cells.
- **Keyboard.** Each cell carries a native
  `<button type="button" data-talent-add aria-label="Add a point to [Name]">+</button>`,
  rendered `hidden` in SSR and unhidden by the script (same no-dead-controls pattern
  as `zonemap.js`'s JS-only toolbar). Tab reaches the button; Enter/Space adds,
  Shift+Enter/Shift+Space removes (keydown `preventDefault` so nothing double-fires).
  Verified: focus → Enter → rank 1; Shift+Enter → rank 0.
- **Copy link.** Clipboard write with `navigator.clipboard.writeText`; on rejection or
  absence it reveals the URL in a `overflow-wrap:anywhere` mono `<p>` and selects it
  (fallback path). Copy canonicalizes the URL first.
- **Script tag.** Exactly one `<script src="/static/talents.js" defer></script>` on
  tree pages only; the `/talents` browse page loads none.

## Verification (exact observed output)

- `gofmt -l` clean; `cd head && go build ./... && go vet ./internal/surfaces/talents/...`:
  exit 0.
- `cd head && go test -count=1 ./...` (read-only PG): **exit 0** (all packages ok; new
  tests in `planner_test.go` PASS `-v`: `TestParseBuild`,
  `TestPlannerMaxRankAndTreeCap`, `TestPlannerTierGating`,
  `TestPlannerPrereqGatingAndDependents`, `TestPlannerRemoveKeepsTierRowsValid`,
  `TestPlannerTotalCap51`, `TestPlannerPageAttributesAndScript`,
  `TestTreePlannerPanelOnEmptyTab`, `TestServerBuildValidation` (10 subtests)).
- `PORT=19053 scripts/verify_talent_calculator.sh` → `SUMMARY pass_count=50 fail_count=0`
  (exit 0), port released.
- `PORT=19292 scripts/verify_talent_calculator.sh` → `SUMMARY pass_count=50 fail_count=0`
  (exit 0), port released.
- `EXTERNAL_BASE=http://127.0.0.1:8123 scripts/verify_talent_calculator.sh`
  (pre-fix prod, GET-only) → `SUMMARY pass_count=5 fail_count=20` (exit 1; prod has no
  planner yet — `talents.js` 404, no data attrs/script/disclosure, interactive
  selectors absent).
- `PORT=8123 scripts/verify_talent_calculator.sh` → refused `refused_port_range`
  (exit 2). Universal gate accepts any integer 1024..65535 except 8123, refuses a
  bound port via `ss -tln`.
- Script's Playwright run (1440x900 + 390x844, `/talents/41` and the 51-point build):
  0 pageerrors, `scrollWidth <= innerWidth + 1` (delta 0), computed floor **12px**
  inside `<main>` and inside the planner panel, disclosure 12px; tier gating (3
  clicks → `3/5`, tree `3/31`; tier-1 locked at 3, addable at 5), prereq gating (36
  locked at 33 rank 1 with tier 6 open; Shift+click removes 25, 33 → 2, 36 addable),
  max-rank cap 5, tree cap 31, total cap 51 with `[Frost] 25` sibling build,
  dependent-blocked removal then allowed, `?b=26:3,30:2` reload restores exact pips,
  Copy link URL re-renders with `javaScriptEnabled: false` (3 filled pips / rank 2 /
  tree 5 / total 5), Reset clears, 0 xhr/fetch requests.
- `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:19053 --json`:
  `ok: true`, `breaches: []`, 13 rows (new routes not in `toolkit/density-budget.json`
  — outside allowlist, not edited). Same Method M helper against the preview:
  `/talents/41` reading **365** / dom 2114 / hidden 1749 (17 closed details), under
  the 800-word cap (T2 was 248).
- `impeccable detect --json` on `/talents/41` (1440x900 and 390x844) and on the
  51-point build URL: **0 non-advisory findings**; 1 advisory at 390x844 — pre-existing
  shell footer `p.disclaimer.leading-relaxed` straggler ("countries."), identical on
  prod, not this surface.
- DB `statements`: `867,117` (`public.statements`, target build `1.60.1.71619`).
- `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"` → `verdict MATCH`.

## Screenshots (captured during verification; temp, not committed)

- `/tmp/t3-prev/shot-1440.png` — `/talents/41?b=<Fire 26 + Frost 25>` at 1440x900:
  planner bar (`26/31 points in this tree · 51/51 points in this class`, Copy link /
  Reset, hint, `Other trees in this build: [Frost] 25`, disclosure) above the tier
  grid; cells show max-rank pips, the `+` button, rank pips and `5/5`, `2/2`, `0/2`
  rank text.
- `/tmp/t3-prev/shot-390.png` — same URL at 390x844: planner bar wraps cleanly, no
  overflow, 12px disclosure readable, cells scroll inside the T2 table container.
- Vision-checked: planner bar, pips and disclosure readable at both widths.

## Changed files

- `head/internal/surfaces/talents/talents.go` — planner VM fields, `?b=` parsing +
  class-wide validation model, fixed-point evaluation, removal rule, deterministic
  encoding, prereq JSON attr, sibling build plan, rank pips.
- `head/internal/surfaces/talents/talents.templ` — `PlannerPanel`, cell planner data
  attributes + rank row + keyboard add button, deferred `talents.js` script tag.
- `head/internal/surfaces/talents/talents_templ.go` — regenerated (`templ generate -f
  internal/surfaces/talents/talents.templ`, v0.3.1118; sibling `*_templ.go` 0 diff).
- `head/internal/surfaces/talents/planner_test.go` — new hermetic planner rule /
  server-validation tests.
- `head/static/talents.js` — new vanilla JS point-picker (no dependencies, no network).
- `head/static/static.go` — one line: `talents.js` added to the `//go:embed` list.
- `scripts/verify_talent_calculator.sh` — new verifier (`100755`).
- `docs/evidence/TALENT-CALCULATOR-2026-12-27.md` — this record.
