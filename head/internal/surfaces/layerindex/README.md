# layerindex & apiv1 record files (owner ruling D5)

`layerindex` and `apiv1` split per-surface-kind code into per-kind files so parallel
branches adding or editing one kind do not collide in shared monolith files.

## Where code lives

### `head/internal/surfaces/layerindex/` (package `layerindex`)

- `layerindex.go` — `Routes()`, shared `IndexRow` / `FilterOption` / `IndexVM` /
  `IndexStore` types, `WithIndexStore`, `poolIndexStore` core (`BuildMeta`), shared
  pagination/href/window helpers, `renderIndex`, `writeUnavailable`.
- `layerindex.templ` — shared browse layout only: `OutOfRangePage`, `LayerPage`,
  `BrowseResults`.
- `vendors.go` — `/vendors` handler, vendor row mapping, vendor SQL filter/store
  methods, vendor attribution. Add vendor-specific helpers here.
- `trainers.go` — `/trainers` handler, trainer tier/zone facets, union/legacy
  adapters, trainer store methods, trainer attribution. Add union-index trainer
  helpers here.
- `trainer_detail.go` + `trainer_detail.templ` — `/trainers/{id}` record surface.
- `trainer_in_place.go` + `trainer_in_place.templ` — `/trainers/in_place`
  handlers/view model and `InPlacePage` / `InPlaceResults` templates.
- `rares.go` + `rares_queries.go` + `rares.templ` — `/rares` and `/rares/{id}`.

Adding a new layer browse surface: create `<kind>.go` and `<kind>.templ` for its
handler and kind-specific templates, reuse the shared helpers in `layerindex.go`,
and add its single route line in `Routes()`. Do not put kind-specific logic back
into `layerindex.go` or `layerindex.templ`.

### `head/internal/surfaces/apiv1/records*.go` (package `apiv1`)

- `records.go` — shared statement-record handler (`handleRecord`,
  `recordPayload`) used by item/spell/quest/npc/object/dungeon/item_set routes,
  plus shared helpers (`parsePageParams`, `derefString`, `firstQuery`) and
  `handleCoverage`.
- `records_zone.go` — `handleZone` (`/api/v1/zones/{zoneId}`).
- `records_faction.go` — faction record, faction quests, reputation views.
- `records_vendor.go` — vendor index and vendor record APIs.
- `records_trainer.go` — trainer index and trainer record APIs (+ `SpellNames`).
- `records_trainer_in_place.go` — `/api/v1/trainers/in_place` API store interface,
  `WithTrainersInPlaceStore` (exported test hook — keep exported), handler.

Kind-specific JSON/record endpoints go in `records_<kind>.go` (new file for a new
kind). Keep genuinely cross-kind helpers in `records.go`. Never move functions in
or out of `ask_api.go` or `diff.go` as part of a kind split.

## Regeneration (CI drift checks)

Run from these exact directories; commit the resulting generated files:

```sh
cd head && go tool templ generate   # regenerates *_templ.go (writes relative paths)
PATH=/usr/bin:$PATH python3 toolkit/scripts/generate_openapi_json.py
# (equivalent: cd toolkit && python3 scripts/generate_openapi_json.py with PyYAML installed)
```

`head/internal/surfaces/apiv1/openapi.json` is embedded by `apiv1.go` and is not
emitted by the toolkit generator; do not hand-edit either `openapi.json` in a pure
file-move refactor. After running generators, `git status --porcelain` must be
clean for unchanged generated artifacts (only intended `*_templ.go` changes).
