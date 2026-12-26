# Diff Per-Entity Lookup Verification — 2026-12-26

- **Task:** `t_a5f8391b` — Diff per-entity lookup on `/diff` and `/api/v1/diff/{kind}?id=`
- **Base commit:** `ade34908c39d70ad6bd0ea947efe4107d8c758a1d9fb6d0762adaafdb947364b`
- **Branch:** `feat/diff-entity-lookup`

## Summary of Changes

1. **`oracle2.DiffStore.EntityByID(kind, entityID string)`** (`head/internal/oracle2/diff_entity_lookup.go`):
   Queries `diff_entity` by `(kind, entity_id)` in `rowid` order (`LIMIT 1`), returns `(nil, nil)` on `sql.ErrNoRows`, and decodes `changed_fields_json` into a sorted, non-nil `[]string` of changed field names.
2. **API `GET /api/v1/diff/{kind}?id=`** (`head/internal/surfaces/apiv1/diff.go`, `head/internal/surfaces/apiv1/openapi.json`):
   - Accepts optional positive decimal integer `id` query parameter (canonical decimal match; invalid values return HTTP 400 `invalid_id`).
   - Returns HTTP 200 with `page: 1`, `total: 0` or `1`, and `rows: []` or `[row]` (if `verdict` is explicitly non-`all` and differs from `row.Verdict`, returns `total: 0`, `rows: []`).
   - Requests without `id` remain byte-for-byte unchanged, including `404 page_not_found` for pages beyond `last_page`.
3. **HTML `/diff` Entity ID Filter** (`head/internal/surfaces/diff/diff.go`, `diff.templ`, `diff_templ.go`):
   - Adds `Entity ID` `<input type="number" min="1" step="1" name="id">` inside `form.bfilters`.
   - When `kind` is selected, looks up that `(kind, id)`; when `kind` is empty, performs a cross-kind lookup across `oracle2.DiffKinds` and renders matching rows visibly outside `<details>` with `Kind`, `Entity ID`, `Verdict`, and `Changed fields`.

## Verification Gates

- `go test -v -run TestDiffStoreEntityByID ./internal/oracle2/...`: 4/4 subtests PASS.
- `go test -count=1 ./...`: all packages PASS (exit 0), 0 pre-existing test edits.
- `scripts/verify_diff_entity_lookup.sh`:
  - `PORT=18601`: 16/16 PASS, `fail_count=0`, exit 0.
  - `PORT=18622`: 16/16 PASS, `fail_count=0`, exit 0.
  - `EXTERNAL_BASE=http://127.0.0.1:8123` (pre-fix live prod GET-only): `pass_count=2 fail_count=14`, exit 1.
- `toolkit/scripts/density_budget.py`: `breaches: []`, `ok: true` across all 13 routes (`/diff` reading=244 <= 800).
- `impeccable detect` at `1440x900` and `390x844` on `/diff` and `/diff?kind=item&id=40`: 0 anti-patterns found.
- `toolkit` `test_doc_lint.py` + `git diff --check`: verified before commit.
