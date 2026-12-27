# Trainer Index and Detail Links Hover Tooltips (`data-notthott` + `/embed/tooltips.js`)

Date: 2026-12-27
Base: `5a1f651835c15d1c7d4aa9aad0b6b4a477cd2f98ce484177ee3c74de573dcbe2`
Branch: `feat/layerindex-tooltips`

## Summary

Added house hover tooltip attributes (`data-notthott="<kind>:<id>"`) and `<script src="/embed/tooltips.js" defer></script>` to the trainer surfaces in `head/internal/surfaces/layerindex/`:

- `TrainerDetailPage` and `TrainerNotFoundPage` (`trainer_detail.templ`):
  - `data-notthott="npc:<id>"` on `/npcs/<id>` trainer profile links.
  - `data-notthott="spell:<id>"` on `/spells/<id>` links across Recorded services (EG Link), Class trainer list (cjber), Profession trainer set recipes (cjber), and Trainer ability requirements (cjber).
  - Co-set `/trainers/<id>` links and navigation links do not carry `data-notthott` (only the five `/embed/tooltips.js` kinds `item`, `spell`, `quest`, `npc`, `object` are annotated).
  - `<script src="/embed/tooltips.js" defer></script>` emitted exactly once per full page.
- `LayerPage` (`layerindex.templ`):
  - `<script src="/embed/tooltips.js" defer></script>` emitted once on the full `/trainers` index page (`vm.Kind == "trainers"`), and **never** inside `BrowseResults` (HTMX partial).
  - `/trainers/<id>` index links do not carry `data-notthott`.

## `/embed/tooltips.js` Contract Verified (Read-Only)

- Supported kinds (`KINDS`): `item`, `spell`, `quest`, `npc`, `object`.
- Event delegation: `delegated: true` (listeners attached on `document` for `mouseover`, `mouseout`, `focusin`, `focusout`, `click`, `keydown`, `touchstart`, `pointerdown`).
- Tooltip container selector: `#notthott-tip` (`.notthott-tip`, `role="tooltip"`).
- Dismissal: `Escape` key hides `#notthott-tip` (`tip.hidden = true`).
- Native `title` suppression: `tooltips.js` does not suppress native `title` attributes; trainer links carry no `title=` attribute.

## Verification

- `cd head && go build ./... && go vet ./internal/surfaces/layerindex/... && go test -count=1 ./...`: exit 0 (3 new test functions in `trainer_tooltip_test.go` pass; zero edits to pre-existing `*_test.go`).
- `templ generate` from `head/`: byte-reproducible on `trainer_detail_templ.go` and `layerindex_templ.go`; zero other `_templ.go` files modified.
- `PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_trainer_tooltips.sh` (pre-fix live prod): exit 1 (`pass_count=9 fail_count=10`).
- `PORT=19003 bash scripts/verify_trainer_tooltips.sh`: exit 0 (`pass_count=21 fail_count=0`), port released.
- `PORT=19032 bash scripts/verify_trainer_tooltips.sh`: exit 0 (`pass_count=21 fail_count=0`), port released.
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:19003 --json`: `breaches: []`, `ok: true` across all 13 rows.
- `impeccable detect` at `1440x900` and `390x844` on `/trainers/1430`, `/trainers/11031`, `/trainers`: 0 new non-advisory findings vs live prod.
