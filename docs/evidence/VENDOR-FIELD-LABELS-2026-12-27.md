# Vendor Field Human Labels for 3 Vendor `<th>` Headers (2026-12-27)

- **Issue:** #370 (QA-UX-ROUND-78 RED)
- **Base SHA:** `1c090995930789d3756af7878c7471a15139f2e4403ae0a11ed389502379dec3`
- **Branch:** `fix/vendor-field-labels`

## Root Cause

`labelForProperty(kind, prop string) string` in
`head/internal/surfaces/records/records.go` looks up the global `propertyLabels` map and
falls back to `return prop` when the key is missing. `propertyLabels` lacked the three
vendor field keys `distinct_items`, `entries_count`, and `last_seen`, so the main Fields &
provenance table on `/vendors/{id}` rendered those literal snake_case strings as `<th>`
row headers outside `<details>` (3 offenders on every sampled vendor page).

## Fix Summary

- `head/internal/surfaces/records/records.go`: added 3 explicit entries to the global
  `propertyLabels` map — `distinct_items` -> `Distinct items`, `entries_count` -> `Entries`,
  `last_seen` -> `Last seen`. `labelForProperty` and its `return prop` fallback are 0 diff;
  no template, markup, value, or provenance row changed.
- `head/internal/surfaces/records/vendor_field_label_test.go`: NEW hermetic unit test
  covering the 3 vendor labels, existing mapped labels (`description` for spell/quest/item,
  `name`, `positions`, `aura_description`, `zone_name`, `quest_ids`), the unchanged raw
  fallback for unmapped keys, and 0 underscores in any mapped label / vendor page label.
- `scripts/verify_vendor_field_labels.sh` (`100755`): NEW live/preview verifier (universal
  `PORT` gate: any integer 1024..65535 except 8123, plus `ss -tln` bound refusal; read-only
  `DSN`; `EXTERNAL_BASE` GET-only mode; trap-kills preview and verifies the port is free).
  Inline Python (`PYTHONDONTWRITEBYTECODE=1`, `html.parser`) tracks `<main>`/`<details>`:
  12 vendor pages (`/vendors/66` + 11 sampled from `/api/v1/vendors` rows) have 0
  snake_case `<th>` outside `<details>` and show `Distinct items`/`Entries`/`Last seen` on
  every page; 7 non-vendor record pages (`/items/16802`, `/spells/116`, `/quests/5`,
  `/npcs/197`, `/objects/31`, `/factions/72`, `/zones/12`) have 0 snake_case `<th>` outside
  `<details>`; `/vendors/66` `<tr data-field>` row list equals live prod (self-start mode).
- `docs/evidence/VENDOR-FIELD-LABELS-2026-12-27.md`: This evidence record.

## Class-Check Before / After (live prod `1c090995`, read-only GET)

Every `<th>` containing `_` outside `<details>` in `<main>` was probed BEFORE the edit on
12 vendor pages (`/vendors/66`, `274`, `982`, `1213`, `1286`, `1287`, `1289`, `1471`,
`2483`, `2843`, `2908`, `2997`) and on the record-kind pages.

**Before (distinct snake_case `<th>` labels outside `<details>`):**

| Page | Offending `<th>` labels |
|---|---|
| `/vendors/66,274,982,1213,1286,1287,1289,1471,2483,2843,2908,2997` (12/12 pages, 3 each = 36 `<th>`) | `distinct_items`, `entries_count`, `last_seen` |
| `/items/16802` (12 th) | none |
| `/spells/116` (21 th) | none |
| `/quests/5` (18 th) | none |
| `/npcs/197` (12 th) | none |
| `/npcs/61` (13 th) | none |
| `/objects/31` (12 th) | none |
| `/factions/72` (27 th) | none |
| `/dungeons/36` (11 th) | none |
| `/item-sets/201` (6 th) | none |
| `/zones/12` (27 th) | none |
| `/reputation` (0 th) | none |
| `/trainers/1430` (11 th) | none |

`class_check_before = ["distinct_items", "entries_count", "last_seen"]`.

The vendor pages also carry lowercase single-token `<th>` headers `repairs`, `sources`,
`visits` that contain no underscore and are outside #370's snake_case gate; they were left
unchanged (labels only, no churn to non-offending labels).

**After (preview at candidate):**

- 12/12 vendor pages: 0 `<th>` containing `_` outside `<details>`; each page renders
  `Distinct items`, `Entries`, `Last seen`.
- 7/7 re-swept record pages: 0 `<th>` containing `_` outside `<details>`.
- `class_check_after = []`.

## Verification Gates

- `gofmt -l head/internal/surfaces/records/records.go head/internal/surfaces/records/vendor_field_label_test.go`: clean (no output).
- `cd head && go build ./... && go vet ./internal/surfaces/records/...`: exit 0.
- `cd head && go test -count=1 ./...`: exit 0 (all packages pass; no pre-existing `*_test.go` edits).
- `cd head && go test -count=1 -run TestVendorFieldHumanLabels -v ./internal/surfaces/records/...`: `TestVendorFieldHumanLabels` PASS (all 14 subtests).
- Read-only SQL `SELECT count(*)::bigint FROM public.statements`: `863001`.
- `PORT=19037 ./scripts/verify_vendor_field_labels.sh`: exit 0, `SUMMARY pass_count=53 fail_count=0`; port `19037` free after preview.
- `PORT=19212 ./scripts/verify_vendor_field_labels.sh`: exit 0, `SUMMARY pass_count=53 fail_count=0`; port `19212` free after preview.
- Pre-fix live prod sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123`): exit 1, `SUMMARY pass_count=28 fail_count=24` (12 pages × 2 failures: 3 snake_case `<th>` offenders per page + 3 missing new labels per page; 24 >= 12 deterministic).
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:19038 --json`: exit 0, `rows 13`, `breaches []`, `ok true`.
- `impeccable detect --no-advisory --json` on `/vendors/66` at 1440x900 and 390x844: candidate `0` findings vs live prod `0` findings at both widths (`0` new non-advisory).
- `toolkit/tests/test_doc_lint.py`: exit 0 (`Ran 9 tests ... OK`).
- `git diff --check`: 0; changed/added files == 4 allowlisted; 0 `.py`; 0 pre-existing `*_test.go` diffs.
- `/home/ian/notthott-serve/check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"`: `verdict MATCH` (`1c090995930789d3756af7878c7471a15139f2e4403ae0a11ed389502379dec3`).
