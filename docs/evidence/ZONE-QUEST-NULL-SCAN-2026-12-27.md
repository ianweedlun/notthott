# #420 — Zone quest level NULL scan

Local candidate on `fix/zone-quest-null-scan`, based on `fa59af9461c2e657bf7218ac98e87460dde15e51824befc323d0a01abf60e4a7`. No deployment or production writes. SQL measurements used the local production PostgreSQL pin `oracle_v3_f1_b777b9da` with both the DSN startup option and `PGOPTIONS` setting `default_transaction_read_only=on`.

## SQL audit

The read-only query joined zone-tagged quest statements to their title and level statements using the original `QueryZoneDetail` join predicates. There were 5,855 quest rows across 154 distinct zone IDs. The view's `entity_id` and `value_json` are catalog-nullable (`information_schema.columns.is_nullable = YES`); the underlying `public.statements` columns are `NO` for both. The view had zero stored SQL NULLs in either column. That does not protect a `LEFT JOIN` projection.

| Quest SELECT column | View source and catalog nullability | NULL before normalization | SQL NULL scanned (base → candidate) |
| --- | --- | ---: | ---: |
| `q.entity_id` | `entity_id`, YES | 0 | 0 → 0 |
| `COALESCE(t.value_json #>> '{}', '')` | `value_json`, YES; left joined | 0 | 0 → 0 |
| `lv.value_json #>> '{}'` | `value_json`, YES; left joined | 9 | 9 → 9 (nullable destination) |

All nine NULL levels were missing level statements, not numeric zeroes or stored JSON nulls. `count(DISTINCT zone_id) FILTER (WHERE level IS NULL)` returned 3. The quest SELECT, ordering and roster membership are unchanged. Instead of converting NULL to a SQL sentinel, `scanZoneQuestRow` scans into `**string` via `&level`, leaving the existing `ZoneQuestRow.Level *int64` nil on a missing value. Present levels use `sbOptInt` unchanged (the existing helper also returns nil for `""`). This makes the live fix directly exercisable with pgx's text codec in a DB-free test.

Sibling scan review: `QueryEntityExists` uses non-null `EXISTS`. `QueryFieldProvenance` (including `zone_level`) had no projected NULLs in its ten columns on the live winner view; `QueryEntityStatements` already coalesces nullable source/retrieval time and qualifier-join values. The dungeon and vendor pin scans also coalesce left-joined names, and the vendor scan guards and coalesces the derived positions array. Across the 25 dungeon entrance statements with a map and the 68 vendor positions statements audited, there were zero NULL IDs, raw payloads or joined names. The dungeon payload can't be SQL NULL on a row whose map predicate matched. No other live nullable scan failures were found in this path.

## Production reproduction and preview results

GET-only `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_zone_quest_null_scan.sh` exited 1:

```text
PRE_FIX_SIGNATURE /zones/15 status=500 cannot scan NULL
FAIL external pre-fix zone quest scan
SUMMARY pass_count=0 fail_count=1
```

`PORT=19281 bash scripts/verify_zone_quest_null_scan.sh` exited 0 with `SUMMARY pass_count=25 fail_count=0`. All three affected pages returned HTTP 200, contained their zone names, and had zero visible error signatures. The verifier compared every name and level against read-only SQL by quest ID in `section[aria-label="Quests in this zone"] > ul > li` (not the capped checklist).

| Zone | HTML rows | SQL rows | NULL levels | Existing checklist level cells for those quests |
| --- | ---: | ---: | ---: | --- |
| `/zones/15` Dustwallow Marsh | 76 | 76 | 7 | `['', '', '', '', '', '', '']` |
| `/zones/616` Mount Hyjal | 175 | 175 | 1 | Not in the first 150 checklist entries; present in full roster |
| `/zones/3217` The Maul | 4 | 4 | 1 | `['']` |

In the full roster all nine quests kept their name/link and had no `level` span (`None` from the parser), not a fake `level 0`. The existing handler maps a nil level to empty `LevelTxt`; the existing roster conditionally omits that span. No handler, template or generated file changed.

The zone API does not use `QueryZoneDetail` or expose a quest collection. Preview and production `/api/v1/zones/{15,616,3217}` all returned 200 with exactly equal parsed JSON; no timestamp exclusion was needed. `/zones`, `/zones?q=elwynn`, `/search`, `/maps`, and 30 distinct browse links returned 200. Chromium on both `/zones/15` and `/zones/616` measured a 12 px minimum with zero elements below 12 px and zero horizontal overflow at 1440×900 and 390×844 (`is_mobile=False`). Impeccable reported zero primary findings on preview `/zones/15` and the working production sibling `/zones/12` at both viewports, hence zero new `(antipattern, selector)` pairs.

## Regression and gates

Before the nullable fix, the unchanged base scan was extracted into the helper to run it with pgx's text decoder. The following test exited 1 on that extraction and exited 0 after the fix (both missing and known-level cases passed):

```console
$ NOTTHOTT_DSN= go test -count=1 -run '^TestScanZoneQuestLevel$' ./internal/oracle2
--- FAIL: TestScanZoneQuestLevel (0.00s)
    --- FAIL: TestScanZoneQuestLevel/missing (0.00s)
        zone_quest_scan_test.go:34: cannot scan NULL into *string
FAIL
```

From `head/` with an ext4 scratch `TMPDIR` and empty `NOTTHOTT_DSN`: `go build ./...`, `go vet ./...`, targeted `go test -count=1 ./internal/oracle2/... ./internal/surfaces/zones/...`, and full `go test -count=1 ./...` all exited 0. `uv run --no-project --with pytest pytest -q toolkit/tests/test_doc_lint.py`: `9 passed`. `bash -n`, ShellCheck and `git diff --check` exited 0. Invalid and production ports were rejected; no listeners remained in 19280–19289 after verification.

Changed files: `head/internal/oracle2/surfaces_b.go`, `head/internal/oracle2/zone_quest_scan_test.go`, `scripts/verify_zone_quest_null_scan.sh`, and this evidence note. No domain type or API contract changes.
