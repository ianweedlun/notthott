# T2 — `/talents` browse + class tree pages

Date: 2026-12-27 · Card: `t_046bbaad` · Branch: `feat/talents-surface` · Base: `3ad4dba2021760989febb3221db9b5043566d43b3110e0fcc08a1ba829e32b88` (deployed prod — `check-sha.sh` MATCH)

## Scope

New typed-`templ` surface package `head/internal/surfaces/talents/` plus one additive
registration in `head/cmd/notthott/main.go` (`import` line + `talents.Routes()` entry in
`platform.NewRouter`). No API route in this slice (`openapi.json` 0 diff); no `.py`
files; `toolkit/` untouched; no pre-existing surface / render / test file edited.

## Routes

| Route | Handler | Purpose |
|---|---|---|
| `/talents` | `handleBrowse` | SSR overview — 9 class groups × 3 talent trees, 27 `/talents/{tabID}` links, SQL talent count per tree, honest totals line. |
| `/talents/{id}` | `handleTree` | SSR tree page — tier × column grid of talent cells with per-talent provenance drawer. `id` parsed as an integer (house convention measured on prod: `/zones/abc` → 400 `Invalid zone ID.`, so `/talents/abc` → 400 `Invalid talent tree ID.`). Unknown integer id → 404 `Talent tree not available` (lookup miss, never fabricated). |

Both pages render inside `render.Shell` (JS-off complete: all records, counts, ranks and
prereqs are server-rendered HTML) and carry exactly one
`<script src="/embed/tooltips.js" defer></script>`.

### `/talents` overview ordering and content

- Groups keyed by the `talent_tab` `class_name` statement; class order = `class_mask`
  ascending (bit order: Warrior 1, Paladin 2, Hunter 4, Rogue 8, Priest 16, Shaman 64,
  Mage 128, Warlock 256, Druid 1024).
- Trees inside a group ordered by `order_index` ascending (tiebreak numeric tab id).
- Every tree row is a house `[Name]` record link (`render.RecordLink`) to `/talents/{id}`
  followed by the SQL-derived talent count text (e.g. `16 talents`).
- Totals line: `9 classes · 27 talent trees · 432 talents`.
- Empty state (export holds no `talent_tab` rows):
  `No talent trees in this index — the export holds none of this kind.`

### `/talents/{tabID}` tree grid

- Table grid: rows = `tier` ascending from 0 to the maximum tier present in the data,
  columns = `column_index` 0..3 (`Column 1`..`Column 4`).
  **Grounded correction:** the card brief assumed tiers 0..11; the pinned build
  (`1.60.1.71619`) measures `tier` ∈ 0..6 (`column_index` ∈ 0..3), so the grid renders
  0..maxTier (7 rows for every tree in this build).
- Each talent cell (`article.talent-cell[data-talent-id]`) renders:
  - derived base-spell icon `<img class="talent-icon" src="/icons/{icon_id}.png">` where
    the `spell` kind holds an `icon_id` for the base spell (see icon decision below);
  - primary link = the talent's base spell page `/spells/{spell_id}` with
    `data-notthott="spell:{spell_id}"`, displaying `[<name>]` (or
    `[(name not available)]` for the 16 honest empty names);
  - max-rank pips = exactly `len(spell_ranks)` filled `●` glyphs (text, not images) and
    the text `Max rank N`;
  - prerequisite text resolved in Go from the `prereq_talents` JSON pairs + each
    prerequisite talent's own `name` statement:
    `Requires {rank} points in [{prereq name}]` (rank value kept literal as authored;
    an empty/missing prerequisite name renders `[(name not available)]`);
  - a per-talent `<details class="prov-drawer">` provenance drawer (closed by default).
- Empty tab: `No talents are recorded for this tree in the pinned export.`

## Label map (drawer property rows)

Human labels only; raw statement values live inside the closed drawer as `<code>` rows
with their layer/rank/source/build evidence line. Unknown future properties are
humanized (`_` → space, first letter upper) so a raw snake_case key can never render as
a label.

| property | label |
|---|---|
| `name` | Name |
| `tab_id` | Talent tree |
| `tier` | Tier |
| `column_index` | Column |
| `flags` | Flags |
| `class_id` | Class ID |
| `class_mask_resolved` | Class |
| `spell_ranks` | Spell ranks (N) — N = non-zero rank count |
| `spell_id` | Base spell |
| `required_spell_id` | Required spell |
| `prereq_talents` | Requires talents |
| `category_mask_0` / `category_mask_1` | Category mask 0 / Category mask 1 |
| `overrides_spell_id` | Overrides spell |

## Icon decision — derivable (partial, base spell only)

Probed read-only against `oracle_v3_t2a_cafa2ff3`: the `spell` kind carries an `icon_id`
statement (33,065 of 33,200 spells). For a talent, its base spell (`spell_id`, first
non-zero `SpellRank_N`, = `SpellRank_0` on all 432 rows) resolves to a single
`spell.icon_id` for **416 of 432 talents**; all 416 icon ids have a sidecar PNG in
`/home/ian/notthott-icons` (checked: 0 missing). Rendered via the house icon sidecar
pattern (`<img src="/icons/{id}.png" width="24" height="24" loading="lazy" alt="">`,
the same `/icons/<id>.png` URLs served by the head's icon sidecar route).

The remaining **16 talents** have no `spell` kind row for their base spell and render
text-only (no `<img>`), which is exactly the same 16 talents whose `name` statement is
the honest empty string (empty `SpellName` row absent). A higher-rank spell in
`spell_ranks` happens to hold an `icon_id` for 3 of those 16 (rank spells 12792, 12962,
16120), but those icons are deliberately NOT borrowed — the base-rank-only rule matches
the name-resolution rule and avoids inventing an icon for a rank the talent is not
granted at. Tree-tab `spell_icon_id` statements were not used on the overview (the card
scope is text + count + link; one of the 27 tab icon sidecars, 237542, is absent on disk,
so the overview stays text-only rather than emit a 404 image).

## Honest-empty handling

- `talent.name` is emitted as `""` for 16 talents in this build: 134, 141, 144, 202,
  413, 562, 800, 1022, 1101, 1121, 1162, 1241, 1325, 1351, 1431, 1443. They render
  `[(name not available)]` on the primary `/spells/{spell_id}` link — never an invented
  or higher-rank name. The verify script discovers a tab holding an empty-name talent
  from SQL (tab 302, talent 1022 in this build) and checks the honest form live. The
  three verified Mage tabs (41/61/81) hold no empty-name talents; the Go hermetic tests
  cover the empty-name cell, the empty prereq name, and an empty tab.
- `prereq_talents` statements exist on 65 talents build-wide (all single-prerequisite);
  2 prerequisites point at an empty-name talent and render
  `Requires N points in [(name not available)]`.
- No `is_missing`/`is_empty` conflation: values are read straight from
  `public.v_field_provenance`; absent property rows are simply absent from the drawer.

## Grounded counts (`oracle_v3_t2a_cafa2ff3`, release v2026.12.8, 867,117 statements)

- `talent_tab` entities: 27 (9 classes × 3 trees); `talent` entities: 432.
- Talents per tab from SQL: min 14 (Hunter Survival), max 19 (Rogue Combat); the
  verified Mage tabs render 16 (Fire 41), 17 (Frost 61), 16 (Arcane 81) cells — equal
  to their SQL entity counts.
- Per-talent statements rendered in drawers: `tab_id`, `tier`, `column_index`, `flags`,
  `class_id`, `class_mask_resolved`, `spell_ranks`, `spell_id`, `name` (all 432), plus
  `required_spell_id` (1 talent: 761 → 339) and `prereq_talents` (65 talents).
- Prerequisite sample (SQL pairs + resolved prerequisite names): 41/32
  `Requires 0 points in [Pyroblast]`, 41/36 `Requires 2 points in [Critical Mass]`,
  61/67 `Requires 1 points in [Improved Frost Nova]`, 61/71 `Requires 0 points in [Ice
  Block]`, 81/421 `Requires 0 points in [Presence of Mind]`.

## Discoverability + API follow-up

- `render/` (shell/nav/browse links) is explicitly outside this card's allowlist, so
  `/talents` is not yet linked from the primary nav or a browse index. **Follow-up:** a
  render-allowed card adds a `Talents` nav/browse entry (`render.NavLinks`).
- **No API route in this slice** (`openapi.json` 0 diff). Follow-up: add deterministic
  `/api/v1/talents` (class/tree index) and `/api/v1/talents/{tabId}` (tree payload —
  tabs, tier/column, `spell_ranks`, `prereq_talents`, provenance pins), register the
  `talent` / `talent_tab` kinds with search/APIV1, and regenerate `openapi.json` +
  `toolkit/openapi.yaml` in the same change.

## T3 calculator hook

The tree page's Go view model (`TreeViewModel` / `TierRowVM` / `TalentVM`) already
carries everything a calculator needs server-side and stays JS-off complete: tab id,
class name, ordered tier rows with 4 column slots, per-talent `spell_ranks` (max rank),
`prereq_talents` pairs (rank literal) and base `spell_id`. T3 can reuse `Talents(ctx,
tabID)` / `Tab(ctx, id)` and the `buildTreeVM` tier/column placement, then add:
deterministic shareable build encoding (talent → spent rank), remaining-point budget
math, `?build=…` server-side validation/rendering, and the API/search registration
listed above. No JS is required for the base view; calculator interactivity layers on
top of the same statement read.

## Verification (exact observed output)

- `gofmt -l` clean; `cd head && go build ./... && go vet ./internal/surfaces/talents/...`: exit 0.
- `cd head && go test -count=1 ./...` (read-only PG): exit 0 — 42 packages ok, all
  pre-existing tests unmodified; new `internal/surfaces/talents` tests PASS
  (`TestBrowseGroupsClassesAndTrees`, `TestBrowseEmptyState`,
  `TestTreePageRendersTalentsGrid`, `TestTreePageNotFoundAndBadID`,
  `TestTreePageEmptyTab`, `TestTalentFieldLabelHumanized`, `TestTypographyFloor`).
- `scripts/verify_talents_surface.sh` (`100755`):
  - `PORT=19051` → `SUMMARY pass_count=54 fail_count=0` (exit 0), port released.
  - `PORT=19282` → `SUMMARY pass_count=54 fail_count=0` (exit 0), port released.
  - `EXTERNAL_BASE=http://127.0.0.1:8123` (pre-fix prod, GET-only) →
    `SUMMARY pass_count=1 fail_count=53` (exit 1, deterministic 404s).
  - `PORT=8123` → refused `refused_port_range`, exit 2.
- `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:19051 --json`:
  `ok: true`, `breaches: []`, 13 rows. New routes are not in `toolkit/density-budget.json`
  (outside allowlist — not edited); measured with the same Method M helper against the
  preview: `/talents` reading **184** / dom 196 (1 closed detail); `/talents/41` reading
  **248** / dom 1997 / hidden 1749 (17 closed details: 16 talent drawers + shell build
  drawer) — both far under the 800-word cap.
- `impeccable detect` (TMPDIR=/tmp/imp-tmp) on `/talents` and `/talents/41` at
  1440x900 and 390x844: **0 non-advisory** findings. Advisory: 1 per page at 390x844 —
  pre-existing global footer `p.disclaimer.leading-relaxed` straggler ("countries."
  alone on the last line), shell chrome identical on prod, not this surface.
- Playwright (via verify script) 1440x900 + 390x844 on `/talents` + `/talents/41`:
  0 pageerrors, `scrollWidth <= innerWidth + 1` (delta 0), computed font floor **12px**
  inside `<main>` for visible text-bearing elements (0 below 12), hover first spell link
  → `#notthott-tip` visible, spell API fetch 200, Escape hides.
- DB `statements`: `867,117` (read-only `PGOPTIONS='-c default_transaction_read_only=on'`).
- `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"` → `verdict MATCH`.

## Changed files

- `head/internal/surfaces/talents/talents.go` — new package (Querier interface,
  `v_field_provenance` pool reader, VM builders, handlers, label map).
- `head/internal/surfaces/talents/talents.templ` — typed templ components
  (`BrowsePage`, `TreePage`, `TalentCell`, `NotFoundPage`).
- `head/internal/surfaces/talents/talents_templ.go` — generated (`templ generate -f`
  from the `head/` module root; v0.3.1118, sibling `*_templ.go` 0 diff).
- `head/internal/surfaces/talents/talents_test.go` — new hermetic fixture-store tests.
- `head/cmd/notthott/main.go` — wiring: one import line + `talents.Routes()`.
- `scripts/verify_talents_surface.sh` — new verifier (`100755`).
- `docs/evidence/TALENTS-SURFACE-2026-12-27.md` — this record.
