# Item-set Fields-table `bonuses`/`members` Value Cells: Human Summaries, Raw JSON in Drawer (2026-12-27)

- **Issue:** #371 (item-sets half; QA-UX-ROUND-78 RED — raw JSON blobs in visible Fields & provenance Value cells outside `<details>`)
- **Base SHA:** `1c090995930789d3756af7878c7471a15139f2e4403ae0a11ed389502379dec3` (deployed prod; `check-sha.sh` verdict `MATCH`)
- **Branch:** `fix/itemset-json-cells` (local commit only)
- **Scope:** `head/internal/surfaces/itemsets/` only. Dungeons (`encounters`, `group_finder_activities`) and zones share the pattern but are owned by the queued chain and untouched here.

## Root Cause

`formatFieldValue(r)` in `head/internal/surfaces/itemsets/itemsets.go` called
`oracle2.DecodeJSONString(r.ValueJSON)`, which returns the raw JSON text verbatim for any
non-string JSON value. `itemsets.templ` rendered `{ f.Text }` in the Value `<td>` outside
`<details>`, so the `bonuses` and `members` arrays (the only array-valued item-set
properties) dumped serialized JSON into the visible table on 544/545 and 541/545 sets.

## Fix Summary

- `head/internal/surfaces/itemsets/itemsets.go`: `formatFieldValue` now dispatches
  `members` and `bonuses` to a typed helper `formatStructuredFieldCell(property, raw)`
  before the scalar path. The payload is parsed once per cell with `encoding/json` into
  minimal typed structs (`itemSetMemberCell{Name *string}`,
  `itemSetBonusCell{Threshold *int64}`) — no string truncation or substring scanning.
  - **`members` rule:** `N members listed`, plus ` · M named` only when `M != N`
    (`N = len(parsed array)`, `M = entries with a non-empty name`; a null/missing name
    counts as unnamed, matching the untouched `[(name not available)]` section rendering).
    Example: `8 members listed`; `3 members listed · 0 named`.
  - **`bonuses` rule:** `N set bonuses`, plus ` (first at M pieces)` when at least one
    threshold parses (`N = len(parsed array)`, `M = minimum parsed threshold`).
    Example: `3 set bonuses (first at 3 pieces)`; `1 set bonuses` when no threshold exists.
  - `null`/empty/malformed values keep the pre-existing behavior exactly (`missing` /
    `empty` scalar path / raw fallback), and scalar fields (`name`, `icon_id`,
    `required_skill`, `required_skill_rank`) render byte-identically to before.
  - **Raw payload preservation:** `render.ProvenanceDrawer` (already in base) renders
    `<code>{ row.ValueJSON }</code>` inside the row's `<details class="prov-drawer">`;
    the full raw JSON stays in the drawer with no template change.
- `head/internal/surfaces/itemsets/itemsets.templ`: **unchanged** (`templ_unchanged: true`).
  The summary string is returned from `formatFieldValue`; the template's `{ f.Text }` cell
  and all member/bonus section markup, icons, tooltips and badges stay 0 diff.
  `itemsets_templ.go` was not regenerated and is not in `changed_files`.
- `head/internal/surfaces/itemsets/json_cell_test.go` (new): hermetic unit tests for the
  summary rules (named/unnamed/empty/null/malformed members, thresholded/thresholdless/
  empty bonuses, scalars, empty string) plus a detail-page test asserting Value cells carry
  the summaries with no raw JSON, each row's `<details>` drawer still carries the exact raw
  JSON in `<code>`, scalars are unchanged, and member/spell links + `[(name not available)]`
  markup stay intact. Zero edits to pre-existing `*_test.go`.
- `scripts/verify_itemset_json_cells.sh` (new, mode `100755`): universal self-start
  `PORT` gate (any integer 1024..65535 except 8123, plus `ss -tln` bound refusal),
  read-only `DSN` (`PGOPTIONS='-c default_transaction_read_only=on'`), `EXTERNAL_BASE`
  GET-only mode, preview build/env copied from `scripts/verify_itemset_member_icons.sh`,
  trap-kill preview + port-free check, inline Python (`PYTHONDONTWRITEBYTECODE=1`,
  `html.parser` tracking `<main>`/`<details>`), no `.py` files. Checks 10 pages (`201`,
  `1577`, `1576`, `2081`, `381`, `348` + SQL sample `1`, `121`, `122`, `123`): Value `<td>`
  has no `{"`/`": "`, equals the summary derived from `/api/v1/item-sets/{id}` `fields`
  counts, the row's `<details>` `<code>` deep-equals the API array, all other `<td>` cells
  outside `<details>` carry 0 raw JSON fragments, icons/tooltips intact
  (`member-item-icon` count vs SQL item `icon_id`, `data-notthott` item/spell counts vs
  API, `tooltips.js` script once), API `fields` deep-equal to prod, `SUMMARY pass_count
  fail_count` (exit 0 iff 0).
- `docs/evidence/ITEMSET-JSON-CELLS-2026-12-27.md`: this evidence record.

## Class-Check (10 item-set pages, prod and preview)

Properties present in the Fields table across the 10 probed pages: `bonuses`, `icon_id`,
`members`, `name`, `required_skill`, `required_skill_rank` (`1576` has no `members` /
`icon_id` rows — API `fields.members` is null and no row renders).

Complete list of **other** Value `<td>` cells outside `<details>` carrying raw JSON
fragments (`{"`, `": "`, or a `[{`/`["` JSON lead): **none — `[]`** on all 10 pages.
(Bracket link names like `[Attack Power 40]` start with `[` but are record-name text, not
JSON fragments; the raw-fragment predicate requires a JSON object/array lead.) No other
structured property leaks on item-set pages; no extra formatter branch was needed.

## Counts

- SQL (read-only, pinned prod DB): `public.statements` = `863,001`; `item_set` statements
  with non-empty `bonuses` = `544/545`, non-empty `members` = `541/545`; all 544 bonus
  arrays and 541 member arrays are `jsonb_typeof ='array'` with integer thresholds
  (0 fractional thresholds, 0 missing thresholds); member `name` values are string or null
  only (0 empty strings, 0 missing keys).
- Pages checked by the verify script: `10` (`201`, `1577`, `1576`, `2081`, `381`, `348`,
  `1`, `121`, `122`, `123`).
- Pre-fix live prod (`EXTERNAL_BASE=http://127.0.0.1:8123`): exit 1,
  `SUMMARY pass_count=91 fail_count=38` (18 structured Value cells render raw JSON and
  fail both the no-raw and summary-parity checks; 19 raw JSON blobs stay in drawers as
  expected). Deterministic (`2` failing checks × `19` populated structured rows; `1576`
  has no `members` row).

## Verification Gates

- `gofmt -l head/internal/surfaces/itemsets/`: clean (no output); new Go files gofmt clean.
- `cd head && go build ./... && go vet ./internal/surfaces/itemsets/...`: exit 0.
- `cd head && go test -count=1 ./...`: exit 0 (all packages pass; 0 pre-existing `*_test.go` edits).
- `cd head && go test -count=1 -run 'TestFormatFieldValueStructuredSummaries|TestDetailPageStructuredFieldsSummarizedAndRawInDrawer' -v ./internal/surfaces/itemsets/`: both PASS (13 subtests + page test).
- `PORT=19039 ./scripts/verify_itemset_json_cells.sh`: exit 0, `SUMMARY pass_count=129 fail_count=0`; port `19039` free after preview.
- `PORT=19222 ./scripts/verify_itemset_json_cells.sh`: exit 0, `SUMMARY pass_count=129 fail_count=0`; port `19222` free after preview.
- `PORT=8123` and `PORT=1023`: refused with exit 2 (`refused_port_range`).
- Candidate vs prod HTML for `/item-sets/201` and `/item-sets/1577`: byte-identical after
  normalizing only the `bonuses`/`members` Value `<td>` texts (all other markup 0 diff).
- `toolkit/scripts/density_budget.py --base http://127.0.0.1:19040 --budget toolkit/density-budget.json --json`: exit 0, `rows 13`, `breaches []`, `ok true`.
  Reading-words delta (main text outside `<details>`): `/item-sets/201` `287 -> 208` words
  (`2398 -> 1468` chars, HTML `32797 -> 31379` bytes); `/item-sets/1577` `222 -> 194` words
  (`1659 -> 1323` chars, HTML `28159 -> 27639` bytes).
- `impeccable detect --json` (same build, 1440x900 + 390x844):
  - `/item-sets/201` 1440x900: candidate `6` non-advisory (all `undersized-ui-text` on the
    pre-existing `span.badge.badge-xs` "present" status badges) vs prod `8` (`6` same
    `undersized-ui-text` + `2` `line-length` on the raw-JSON Value cells) -> `0` new,
    `2` `line-length` reductions.
  - `/item-sets/1577` 1440x900: candidate `6` non-advisory vs prod `6` (identical
    pre-existing `badge-xs` findings; 0 `line-length`) -> `0` new.
  - `/item-sets/201` 390x844: candidate `6` non-advisory + `2` advisory (`straggler`) vs
    prod `0` non-advisory + `2` advisory (`straggler`). The `6` are the same pre-existing
    `badge-xs` "present" status badges (already in prod's 1440x900 baseline and triaged in
    QA-UX-ROUND-61 as a pre-existing shared component, batch with #253); with the raw JSON
    gone the Value column is short enough that the Status column enters the 390px viewport
    and the detector measures them. Same element/rule, not a new finding.
  - `/item-sets/1577` 390x844: candidate `6` non-advisory + `2` advisory vs prod `0`
    non-advisory + `2` advisory — identical pre-existing `badge-xs` viewport reveal.
  - Net new non-advisory findings introduced by this change: `0` (candidate set is a
    subset of prod's 1440x900 baseline; no new rule or element).
- `python3 -m unittest toolkit.tests.test_doc_lint` (from repo root / toolkit path): exit 0, 0 failures.
- `git diff --check`: 0; changed/added files == allowlist; 0 `.py` files; 0 pre-existing
  `*_test.go` diffs; 0 untracked files.
- `/home/ian/notthott-serve/check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"`: verdict `MATCH` (`1c090995930789d3756af7878c7471a15139f2e4403ae0a11ed389502379dec3`).
