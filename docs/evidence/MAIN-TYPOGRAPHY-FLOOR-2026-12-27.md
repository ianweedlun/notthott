# Main Typography Floor — 12px inside `<main>` across 7 surface packages — 2026-12-27

- **Base:** `c0ffda662878ca71f165d220c6e4f9d10afcd5536bda6fd7e2a15064bd6843ce` (deployed prod — `check-sha.sh` MATCH)
- **Branch:** `fix/main-typography-floor`
- **Fixes:** issue #380 (QA-79 Section 1.5: computed font floor >= 12px inside `<main>` + 0 `text-[11px]` in served HTML)
- **Scope:** class-only `.templ` edits in 7 surface packages (`records/`, `itemsets/`, `search/`, `reputation/`, `zones/`, `consumables/`, `home/`), their regenerated `*_templ.go`, new `scripts/verify_main_typography_floor.sh`, and this evidence record. No `.py`, no `toolkit/`, no `render/`, no `dungeons/`.

## Test pins read first

Grep of the 7 packages' `*_test.go` for `text-[11px]`, `text-xs`, `btn-xs`, `badge-xs` found one reference: `head/internal/surfaces/home/home_trust_test.go:81-90` compares the **dynamic** `strings.Count(body, "text-[11px]")` with/without `p.home-trust` (0 == 0 before and after). No literal count pin changes → **`test_pin_edits: []`**, **0 pre-existing `*_test.go` edits**.

## Complete replacement list (52 `.templ` sites)

### `head/internal/surfaces/records/records.templ` (17 sites)

| Line | Change |
|---:|---|
| 67 | Filter `btn btn-xs` + `text-xs` |
| 93 | `badge badge-xs badge-outline font-mono text-[11px]` → `text-xs` |
| 118 | Prev `btn btn-xs` + `text-xs` |
| 121 | Next `btn btn-xs` + `text-xs` |
| 202 | Build footer div `text-[11px]` → `text-xs` |
| 225 | `Build { vm.TargetBuild }` `text-[11px]` → `text-xs` |
| 279 | `no statement` `text-[11px]` → `text-xs` |
| 355 | 3D-model FileDataID line `text-[11px]` → `text-xs` |
| 370 | `model-retry` `btn btn-xs` + `text-xs` (hidden until model error) |
| 373-379 | 3D-model camera controls `btn btn-xs` + `text-xs` (7 buttons) |
| 459 | `guide-clear` `btn btn-xs` + `text-xs` (chain checklist) |

### `head/internal/surfaces/itemsets/itemsets.templ` (11 sites)

| Line | Change |
|---:|---|
| 48 | Filter `btn btn-xs` + `text-xs` |
| 68 | `ITEM SET` badge `text-[11px]` → `text-xs` |
| 93 | Prev `btn btn-xs` + `text-xs` |
| 96 | Next `btn btn-xs` + `text-xs` |
| 163 | Build chip `text-[11px]` → `text-xs` |
| 190 | `ITEM` badge `text-[11px]` → `text-xs` |
| 267 | Status cell `badge badge-xs badge-ghost font-mono` + `text-xs` (mirrors header badge on line 67; dungeons twin not touched) |
| 272 | `no statement` `text-[11px]` → `text-xs` |
| 287 | JSON `btn btn-xs` + `text-xs` |
| 288 | All item sets `btn btn-xs` + `text-xs` |
| 310 | All item sets (not-found) `btn btn-xs` + `text-xs` |

### `head/internal/surfaces/search/search.templ` (2 sites)

| Line | Change |
|---:|---|
| 184 | Result kind `badge badge-sm badge-ghost font-mono text-[11px]` → `text-xs` |
| 186 | Result tier `badge badge-sm badge-outline font-mono text-[11px]` → `text-xs` |

(Rendered `/search?q=frostbolt` drops from 100 served `text-[11px]` — 50 rows x 2 badges — to 0.)

### `head/internal/surfaces/reputation/reputation.templ` (8 sites)

| Line | Change |
|---:|---|
| 51 | Filter `btn btn-xs` + `text-xs` |
| 70 | `FACTION` badge `text-[11px]` → `text-xs` (rendered `/reputation`: 50 → 0 served `text-[11px]`) |
| 95 | Prev `btn btn-xs` + `text-xs` |
| 98 | Next `btn btn-xs` + `text-xs` |
| 164 | Build chip `text-[11px]` → `text-xs` |
| 211 | `no statement` `text-[11px]` → `text-xs` |
| 253 | `Not in this client export` `badge badge-xs badge-warning font-mono` + `text-xs` |
| 258 | `ledger conflict` `badge badge-xs badge-outline font-mono` + `text-xs` |

### `head/internal/surfaces/zones/zones.templ` (6 sites)

| Line | Change |
|---:|---|
| 49 | Filter `btn btn-xs` + `text-xs` |
| 93 | Prev `btn btn-xs` + `text-xs` |
| 96 | Next `btn btn-xs` + `text-xs` |
| 336 | `guide-clear` `btn btn-xs` + `text-xs` |
| 435 | Apply `btn btn-xs` + `text-xs` |
| 510 | inline `<style>` `.zone-map-stage .zm-status` `font-size: 11px` → `font-size: 12px` (the rule is template-owned, unlayered CSS that beats layered `text-xs`, and the `zm-status` class is assigned by `head/static/zonemap.js` — shared static file left untouched) |

### `head/internal/surfaces/consumables/consumables.templ` (3 sites)

| Line | Change |
|---:|---|
| 69 | Filter `btn btn-xs` + `text-xs` |
| 118 | Prev `btn btn-xs` + `text-xs` |
| 121 | Next `btn btn-xs` + `text-xs` |

### `head/internal/surfaces/home/home.templ` (5 sites)

| Line | Change |
|---:|---|
| 32 | Omnibar `kbd kbd-xs font-mono` + `text-xs` (`kbd-xs` computed 10px) |
| 37-40 | 4 example query chips `btn btn-xs` + `text-xs` (11px) |

### Regenerated `*_templ.go`

`templ generate` run from `head/` (module root, templ v0.3.1118) regenerated:
`records_templ.go`, `itemsets_templ.go`, `search_templ.go`, `reputation_templ.go`, `zones_templ.go`, `consumables_templ.go`, `home_templ.go`.
Running the generator from the module root also normalized the legacy root-relative `FileName:` paths in three pre-existing sibling generated files inside `records/` (`quest_chain_steps_templ.go`, `record_sections_templ.go`, `w7_rewards_npc_quests_templ.go` — path-only diffs, no behavior change); re-running `templ generate` in `head/` is byte-identical.

## Per-page before/after min px inside `<main>` (outside `<details>`) and served `text-[11px]`

Before = live prod `http://127.0.0.1:8123` (`EXTERNAL_BASE` preview of the deployed base); after = candidate preview (`PORT=19047`). Both widths (1440x900, 390x844) measured identically.

| Page | `text-[11px]` before → after | 1440 min px before → after | 390 min px before → after | Below-12 elements before |
|---|---:|---|---|---:|
| `/items/16802` | 8 → 0 | 11 → 12 | 11 → 12 | 9 (2 build footer spans + 7 `no statement`) |
| `/spells/116` | 2 → 0 | 11 → 12 | 11 → 12 | 2 (Build + `no statement`) |
| `/quests/12` | 2 → 0 | 11 → 12 | 11 → 12 | 3 (Build + `no statement` + `guide-clear` btn-xs) |
| `/npcs/61` | 3 → 0 | 11 → 12 | 11 → 12 | 3 (Build + 2 `no statement`) |
| `/zones/12` | 0 → 0 | 11 → 12 | 11 → 12 | 3 (Apply btn-xs + `guide-clear` btn-xs + `.zm-status`) |
| `/item-sets/201` | 9 → 0 | 10 → 12 | 10 → 12 | 17 (6 Status `badge-xs` + 8 `ITEM` badges + 1 Build + 2 btn-xs) |
| `/consumables` | 0 → 0 | 11 → 12 | 11 → 12 | 2 (Filter btn-xs + Next btn-xs) |
| `/` (home) | 0 → 0 | 10 → 12 | 10 → 12 | 5 (`kbd-xs` 10px + 4 example `btn-xs`) |
| `/search?q=frostbolt` | 100 → 0 | 11 → 12 | 11 → 12 | 100 (kind + tier badges) |
| `/reputation` | 50 → 0 | 11 → 12 | 11 → 12 | 52 (Filter + Next btn-xs + 50 `FACTION` badges) |

Header chrome min: 12px before and after. Opened provenance drawer min on `/items/16802`: 12px before and after (render chrome already passed in #369). SVG `<text>` map pin glyphs are excluded from the `<main>` floor sweep: their computed `font-size` is SVG user units scaled by the viewBox, not a CSS px text style.

## Verification

- `cd head && gofmt -l ./internal/surfaces/...`: clean; `go build ./... && go vet ./internal/surfaces/...`: exit 0
- `cd head && go test -count=1 ./...`: exit 0 (0 pre-existing test edits)
- `templ generate` in `head/` re-run: byte-identical (zero diff)
- `PORT=19047 bash scripts/verify_main_typography_floor.sh`: `SUMMARY pass_count=103 fail_count=0`, exit 0, `overall_main_min_px=12.00`
- `PORT=19262 bash scripts/verify_main_typography_floor.sh`: `SUMMARY pass_count=103 fail_count=0`, exit 0
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_main_typography_floor.sh`: `SUMMARY pass_count=75 fail_count=27`, exit 1 (pre-fix sabotage: 7 static `no_11px_html_*` + 20 `pw_main_font_floor_*` failures)
- `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:19047 --json`: `breaches: []`, 13 rows, exit 0
- Impeccable detect (`/items/16802`, `/search?q=frostbolt`, `/reputation` at 1440x900 + 390x844), candidate vs prod: identical findings; 1 pre-existing non-advisory finding on `/search?q=frostbolt` 1440x900 (`p.text-sm.text-base-content/75`, same on prod), 0 new non-advisory; advisory 1 per page at 390 on item/reputation/search (same on prod).
- `git diff --check`: 0; `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"` -> MATCH.

## Follow-ups (out of scope, 0 diff)

- `head/internal/surfaces/dungeons/dungeons.templ:387` Status `badge badge-xs badge-ghost font-mono` (10px) is owned by the concurrent dungeons chain.
- No literal `text-[11px]` remains in any non-test `.templ`/`.go` under `head/`; remaining string references live in test assertions owned by other slices (`render/render_typography_test.go`, `surfaces/ask/ask_wave2_test.go`, `ask_wave4_test.go`, `answer_templates_test.go`, `surfaces/layerindex/trainer_typography_test.go`, `surfaces/home/home_trust_test.go` dynamic baseline) — none edited.
- Found 0 `text-[11px]` in `trainers/`/`layerindex/` outside the trainer detail slice.
