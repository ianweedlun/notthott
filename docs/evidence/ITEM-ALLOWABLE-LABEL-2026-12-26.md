# Item `allowable_class` client-mask display label — 2026-12-26

## Scope and decision summary

- Base: `828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b` (branch `feat/item-allowable-label`).
- Package touched: `head/internal/surfaces/records/` ONLY (plus verify script and this dated evidence record).
- `AllowableClass` (`source = client:ItemSparse.AllowableClass`, `layer = client`) is the signed **client class bitmask**, NOT armor-type or skill proficiency. Labels and copy never claim armor proficiency.

## What changed

- New `head/internal/surfaces/records/item_allowable.go` holds:
  - `itemAllowableLabel = "Allowed classes (client mask)"`.
  - `foreverClasses`: the 9 Forever `ChrClasses` IDs (`1,2,3,4,5,7,8,9,11`); ID 6 (bit 32) is absent and never named.
  - `formatItemAllowableClass(raw string) (string, bool)` parsing with `strconv.ParseInt(strings.TrimSpace(raw), 10, 64)` and decoding via `recipes.DecodeClassMask(uint32(mask), foreverClasses)`.
- `records.go` adds a 6-line `case "allowable_class":` branch inside `formatRow` gated on `kind == "item"`, returning `makeField(prop, itemAllowableLabel, text, "present", false, nil)` when `ok` and falling through to generic `present` rendering on parse failure. Raw `ProvRow`/`ValueJSON` and `render.ProvenanceDrawer` are untouched.

### Display mapping (`item` kind, `status == "present"`)

| Raw `allowable_class` | Label | Visible value | Status |
| --- | --- | --- | --- |
| `-1` | `Allowed classes (client mask)` | `Unrestricted (client mask)` | `present` |
| `128` | `Allowed classes (client mask)` | `Mage` | `present` |
| `5` | `Allowed classes (client mask)` | `Warrior, Hunter` | `present` |
| `32767` | `Allowed classes (client mask)` | `Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid` | `present` |
| `0` (defensive; 0 rows on served DB) | `Allowed classes (client mask)` | `No class bits set (client mask)` | `present` |
| unmapped bits only, e.g. `32` | `Allowed classes (client mask)` | `Unmapped client mask (32)` | `present` |
| unparseable string | generic `allowable_class` label | raw string (generic fallback) | `present` |

## API `allowable_class_text` finding (`api_text_field_wired = false`)

Measured source and live response before editing:

- `classes_text`, `races_text`, and `level_display` are emitted ONLY in `head/internal/surfaces/apiv1/apiv1.go` inside `normalizeRecordFields` (lines 728–873, additive block at 827–871). A repo-wide grep for `classes_text` finds no occurrence in `head/internal/surfaces/records/` and `apiv1` never imports `records` (only comments mirror records logic).
- `normalizeRecordFields` builds `/api/v1` `fields` directly from statement `r.ValueJSON` via `decodeFieldValue(r.ValueJSON)` — `records.buildDetailViewModel` `makeField` text never reaches `/api/v1` `fields`. There is no in-package `records` API fields mapper or hook.
- Because `head/internal/surfaces/apiv1/` is explicitly FORBIDDEN (0 diff) on this card, `allowable_class_text` cannot be emitted without violating the allowlist. Per card instructions, HTML display is cleaned via `makeField` and `api_text_field_wired` is reported `false` for follow-up by the API owner.
- Verified on preview: `/api/v1/items/7508` `fields.allowable_class` is still numeric `128` and `/api/v1/items/22011` `fields.allowable_class` is numeric `-1`; `/api/v1/items/7508` validates against `openapi.json` `$ref: #/components/schemas/ItemRecord` (`Draft202012Validator`).

## Measured self-gates (all on candidate worktree `/tmp/wt-item-allow-label`)

- `gofmt -l` on changed Go files: empty output; `go vet ./internal/surfaces/records/...`: exit 0.
- `go test -count=1 ./internal/surfaces/records/...`: `ok ... 0.164s` (exit 0). Full `cd head && go test -count=1 ./...`: all packages `ok` (exit 0), no live-PG or `/home/ian/notthott-data` dependency added to Go tests.
- `bash scripts/verify_item_allowable_label.sh` (self-started read-only preview on `127.0.0.1:18361`, `PGOPTIONS='-c default_transaction_read_only=on'`, DSN `dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql`): `SUMMARY pass_count=9 fail_count=0`, exit 0, `PASS cleanup_port_released port=18361`.
  - `/items/7508` value cell = `Mage`; `/items/22011` = `Unrestricted (client mask)` (never `empty — present, no text`); `/items/2589` = all 9 names; mask-`5` item `209047` (looked up via SQL on `v_field_provenance`) = `Warrior, Hunter`. Label `th` = `Allowed classes (client mask)` on all four.
  - Provenance `<details>` drawer on `7508` and `22011` still contains `layer: client`, `source: client:ItemSparse.AllowableClass`, and `raw: 128` / `raw: -1`.
  - `/api/v1/items/7508` `fields.allowable_class == 128` (int) and `/api/v1/items/22011` `== -1` (int); `ItemRecord` OpenAPI schema validation passed.
- Density (`python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:18361 --route /items/19019 --route /items/733 --route /quests/5 --json`): `ok: true`, all three routes `"status": "ok"` (readings 213, 197, 348).
- Impeccable (`detect /items/7508 --json`): 1440×900 -> `[]`; 390×844 -> 1 pre-existing footer advisory straggler (`p.disclaimer.leading-relaxed`, `"countries."` alone on last line, `advisory: true`), 0 non-advisory findings at both viewports.
- Sabotage: `git grep 'case "allowable_class"' <base> -- head/internal/surfaces/records/` = 0 matches (exit 1). Temporarily disabling `kind == "item"` in the candidate branch made `TestItemAllowableClassDetailViewModelAndHTML` FAIL with raw `"128"`/`"-1"` labels (`sabotage_test_exit=1`); restoring it returned PASS. Candidate `git grep` finds `case "allowable_class"` in `records.go`.
- `git diff --check <base>..HEAD`: exit 0. Pre-existing `*_test.go` files: 0 modified. Forbidden paths (`apiv1/`, `ask/`, `askengine/`, `render/`, `pipeline/`, `embed/`, `head/cmd/`, `toolkit/`, `.py`, `openapi.*`, `doc-lint-manifest.json`): 0 diff.
- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: 9 tests, `OK` (exit 0).
- Cleanup: all preview processes stopped, temporary preview binaries and script removed, ports `18361`–`18363` confirmed free. Local commit only — never pushed, never deployed, port `8123` untouched.
