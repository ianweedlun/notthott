# Zone Field Human Labels for 12 Zone-Placement `<th>` Headers (2026-12-27)

- **Issue:** #364 (QA-UX-ROUND-77 RED-1)
- **Base SHA:** `438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706`
- **Branch:** `fix/zone-field-labels`

## Root Cause

`zonePropLabel(prop string) string` in `head/internal/surfaces/zones/zones.go` ended with
`return prop`, so the 12 zone-placement properties added by the D3 geometry rebuild fell
through as raw snake_case `<th>` labels outside `<details>` in the main Fields & provenance
table (`/zones/12`: `continent_region_0`, `continent_region_1`, `continent_region_3`,
`continent_region_4`, `continent_uimap_id`, `continent_uimap_name`, `parent_uimap_id`,
`region_0`, `region_1`, `region_3`, `region_4`, `zone_name`).

## Fix Summary

- `head/internal/surfaces/zones/zones.go`: added 12 explicit `case` labels to
  `zonePropLabel` (`zone_name` -> `Client zone name`, `parent_uimap_id` -> `Parent UiMap ID`,
  `continent_uimap_id` -> `Continent UiMap ID`, `continent_uimap_name` -> `Continent UiMap name`,
  `region_0/1/3/4` -> `Map region 0/1/3/4`, `continent_region_0/1/3/4` ->
  `Continent map region 0/1/3/4`). Existing cases and the `return prop` default are unchanged;
  no other function, template, row, value, or provenance drawer changed.
- `head/internal/surfaces/zones/zone_prop_label_test.go`: hermetic unit test covering all 12
  new labels, all 12 existing mapped properties, 0 underscores in mapped labels, and the raw
  default for unmapped keys.
- `scripts/verify_zone_field_labels.sh`: live/preview verifier (any free `PORT` 1024..65535
  except 8123; read-only `DSN`; `EXTERNAL_BASE` GET-only mode; trap-kills preview and verifies
  the port is free). Parses `<main>`/`<details>` with inline `html.parser`: 6 zone pages
  (`12`, `17`, `40`, `38`, `11`, `409`) have 0 snake_case `<th>` outside `<details>`; all 12
  new labels render across the 6 pages plus the `/zones/12` spot set; existing human labels
  remain; `/zones/12` `<tr data-field>` rows equal live prod in count and order (self-start
  mode); `/zones/12?rare=1` link and 5 `rare-spawn-pin` anchors remain; map-art reference and
  `/static/zonemap.js` each count 1; the 12 properties exist on zone 12 in
  `public.v_field_provenance`.
- `docs/evidence/ZONE-FIELD-LABELS-2026-12-27.md`: This evidence record.

## Verification Gates

- `gofmt -l head/internal/surfaces/zones/zones.go head/internal/surfaces/zones/zone_prop_label_test.go`: clean (no output).
- `cd head && go build ./... && go vet ./internal/surfaces/zones/...`: exit 0.
- `cd head && go test -count=1 ./...`: exit 0 (all packages pass; no pre-existing `*_test.go` edits).
- `cd head && go test -count=1 -run TestZonePropLabel -v ./internal/surfaces/zones/...`: `TestZonePropLabelHumanLabels` PASS.
- Read-only SQL `SELECT count(*)::bigint FROM public.statements`: `863001`.
- `PORT=19025 ./scripts/verify_zone_field_labels.sh`: exit 0, `SUMMARY pass_count=22 fail_count=0`; port `19025` free after preview.
- `PORT=19152 ./scripts/verify_zone_field_labels.sh`: exit 0, `SUMMARY pass_count=22 fail_count=0`; port `19152` free after preview.
- Pre-fix live prod sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123`): exit 1, `SUMMARY pass_count=13 fail_count=8` (12 snake_case `<th>` offenders on each of zones `12`, `17`, `40`, `38`, `11`; 1 on `409`; `/zones/12` spot labels missing; all-12 labels missing).
- `PORT=8123` and `PORT=1023`: refused with exit 2 (`refused_port_range`).
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:19026 --json`: exit 0, `rows 13`, `breaches []`, `ok true`.
- `impeccable detect --no-advisory --json` on `/zones/12` (1440x900 and 390x844): candidate `0` findings vs live prod `0` findings at both widths (`0` new non-advisory).
- `toolkit/tests/test_doc_lint.py`: exit 0 (`Ran 9 tests ... OK`).
- `git diff --check`: 0; changed/added files == 4 allowlisted; 0 `.py`; 0 pre-existing `*_test.go` diffs.
- `/home/ian/notthott-serve/check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"`: `verdict MATCH` (`438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706`).
