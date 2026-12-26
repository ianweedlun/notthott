# Zone Listed-Rare NPC Pin Overlay (`?rare=1`) & API Parity — 2026-12-26

## Summary
- Added opt-in `?rare=1` listed-rare NPC pin overlay on `/zones/<id>` and `fields.rare_map_pins` on `/api/v1/zones/<id>` with 3-way HTML = API = SQL parity.
- Positive-only & build-matched: only `community:foreverdb` `npc_rare` `status` statements with `value_json == "listed"` and `target_build == servedBuild` (`1.60.1.71619`) are plotted. `not_listed` and mismatched builds never appear, and `"not rare"` never appears on the page.
- Honest provenance separation: rare listing comes from `community:foreverdb`; coordinates come from `world:questie` `npc_spawn` `points` (first valid point matching the zone's AreaTable ID, not patrol paths).
- `<select name="map_layers">` options remain untouched (4 default options, 5 when service provider is injected). Toggle `<a class="rare-layer-toggle">` sits outside `<form>` and `<select>`.

## Files Changed
1. `head/internal/oracle2/zone_rare_pins.go` — `ZoneRarePin`, `ZoneRareRawRow`, `selectZoneRarePins`, `QueryZoneRareSpawnPins`
2. `head/internal/oracle2/zone_rare_pins_test.go` — hermetic unit tests (`TestSelectZoneRarePins`)
3. `head/internal/surfaces/zones/zones.go` — `RarePinVM`, `DetailViewModel` rare fields, `handleDetail` `?rare=1` overlay & toggle href
4. `head/internal/surfaces/zones/zones.templ` — `<a class="rare-layer-toggle">`, `<g class="rare-spawn-pins">` inside both SVG map branches, `zoneRareSection`
5. `head/internal/surfaces/zones/zones_templ.go` — regenerated via `templ generate` (`v0.3.1118`)
6. `head/internal/surfaces/apiv1/records.go` — `handleZone` sets `fields["rare_map_pins"]`
7. `scripts/verify_zone_rare_pins.sh` — 3-way HTML = API = SQL parity, default non-regression, OpenAPI `ZoneRecord` validation
8. `docs/evidence/ZONE-RARE-PINS-2026-12-26.md` — this evidence record

## Verification
- `go test -count=1 ./...` -> exit 0 (including `TestSelectZoneRarePins` and all pre-existing `zones` tests unmodified)
- `PORT=18603 bash scripts/verify_zone_rare_pins.sh` -> `pass_count=11 fail_count=0` (Elwynn rare pins = 5: `[61, 79, 99, 100, 472]`, OpenAPI `ZoneRecord` `15/15` valid)
- `PORT=18644 bash scripts/verify_zone_rare_pins.sh` -> `pass_count=11 fail_count=0`
- `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_zone_rare_pins.sh` (pre-fix sabotage on live prod) -> `fail_count=5`, exit 1
- `density_budget.py` -> 13/13 `ok`, 0 breaches
- `impeccable detect` at `1440x900` and `390x844` -> 0 non-advisory findings
