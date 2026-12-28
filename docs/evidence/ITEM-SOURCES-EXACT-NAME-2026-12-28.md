# ITEM-SOURCES-EXACT-NAME-2026-12-28 — exact-name item.sources resolution + acquisition phrasings

Task: `t_0c96a7d6` (bender). Base `5605bb8af1e661160e94e99ee2ab0a27a2520c6392e65889b5709d0beb2f4f89`
(branch `fix/item-sources-exact-name`; origin/main moved to `f56888d8` — `FEATURES.md` docs only,
disjoint from this card, so the branch stays on `BASE`).

## What changed

- `head/internal/askengine/engine.go` — `itemSourcesAnswer` ambiguity block only (old lines
  1199–1208, `-U0` hunks @1199–1201 and @1203–1208; strictly inside the allowed 1199–1211 window).
  When the target has no numeric item id, it now asks `SearchRecordsByName` for hits, filters to
  exact-name matches with `exactNamedItemRecords`, and: 1 exact match → answer that item
  (`res.record = &exact[0]`); >1 distinct exact matches → `ambiguous`/`item_ambiguous` with those
  candidates; 0 exact matches and >1 substring hits → the original `ambiguous`/`item_ambiguous`
  response with the substring candidates; 0 exact and ≤1 substring → existing fall-through.
- `head/internal/askengine/parser.go` — pure insertion of 2 regexes into `itemSourcesPatterns`
  after old line 76 (`@@ -76,0 +77,2 @@`): `^where\s+to\s+get\s+(.+?)\s*[?.!]*$` and
  `^sources?\s+for\s+(.+?)\s*[?.!]*$`. Existing 4 patterns byte-identical.
- `head/internal/askengine/item_sources_exact.go` — NEW. `exactNamedItemRecords(recs, target)`:
  `strings.EqualFold(strings.TrimSpace(r.Name), strings.TrimSpace(target))`, deduplicated by
  `fmt.Sprint(r.ID)` so repeated rows for one entity ID never read as multiple candidates.
- `head/internal/askengine/item_sources_gate_test.go` — NEW. Hermetic
  `TestItemSourcesExactNamedRecords` + `TestItemSourcesAcquisitionPatterns`, plus live
  `TestItemSourcesGate` using `gatekit.ReadOnlyPool(t)` / `gatekit.StartServer(t)` (skips cleanly
  without DSN).
- `toolkit/validation/ask-eval-20-item-sources.csv` — NEW, 6 additive LF rows (12 columns, see
  header rationale below).
- `toolkit/validation/ask-eval-02.csv` — ONLY line 119 (cited supersession, see below).
- `head/internal/askengine/ask_wave4_live_test.go` — ONLY lines 107–108 (single 2-line replacement
  `@@ -107,2 +107,2 @@`, cited supersession, see below).
- `scripts/verify_ask_expand.sh` — ONLY line 81 sha256 literal for `ask-eval-02.csv` updated to the
  new file hash (`@@ -81 +81 @@`, 0 other characters/lines).
- `scripts/verify_ask_expand2.sh` — ONLY line 92 sha256 literal for `ask-eval-02.csv` updated to
  the new file hash (`@@ -92 +92 @@`, 0 other characters/lines). `git grep -n 'ask-eval-02' scripts/`
  found no other hardcoded sha256 for this file.
- `docs/evidence/ITEM-SOURCES-EXACT-NAME-2026-12-28.md` — this record.

Old `ask-eval-02.csv` sha256 `cb835f3c11c071a90bfad51a5250914947fe8c178d76613075026965d06885d0`
→ new `e7c311ba3bbb080baa8f3ab408d199c0d30ecddd47261485f0ef83e7575e6f5d`.

## SQL proof — unique exact names vs substring hits (live PG, read-only)

```sql
SELECT lower(value_json #>> '{}'), count(DISTINCT entity_id)
FROM v_field_provenance
WHERE kind='item' AND property='name' AND lower(value_json #>> '{}')='linen cloth'
GROUP BY 1;
-- linen cloth|1

SELECT lower(value_json #>> '{}'), count(DISTINCT entity_id)
FROM v_field_provenance
WHERE kind='item' AND property='name' AND lower(value_json #>> '{}')='silk cloth'
GROUP BY 1;
-- silk cloth|1

SELECT entity_id, value_json #>> '{}' FROM v_field_provenance
WHERE kind='item' AND property='name'
  AND lower(value_json #>> '{}') IN ('bolt of linen cloth','bolt of silk cloth')
ORDER BY entity_id;
-- 2996|Bolt of Linen Cloth
-- 4305|Bolt of Silk Cloth

SELECT count(*) FROM (
  SELECT lower(value_json #>> '{}') FROM v_field_provenance
  WHERE kind='item' AND property='name'
  GROUP BY 1 HAVING count(DISTINCT entity_id) > 1
) x;
-- 1012
```

So `Linen Cloth` = item **2589** (1 exact ID; 2996 is `Bolt of Linen Cloth`) and `Silk Cloth` =
item **4306** (1 exact ID; 4305 is `Bolt of Silk Cloth`). 1,012 item names in PG are shared by
multiple distinct item IDs — genuine ambiguity must stay fail-closed.

### SQL expected-status derivation (`held_drops.go` `pgItemSourceCounts` + `itemSourcesResponse`)

`availability = empty` when both designed & recorded arrays are empty; `partial` when any designed
entry has `chance: null` (`hasIncompleteDesigned`); else `available`. `itemSourcesResponse` maps
`empty` → `partial` + reason `drop_sources_not_recorded` (missing `drop_sources`), `partial` →
`partial` + gap `chance_not_recorded` (count = designed − designed_with_chance), `available` →
`answered`.

```sql
WITH d AS (
  SELECT entity_id,
         jsonb_array_length(value_json::jsonb) AS designed_n,
         (SELECT count(*) FROM jsonb_array_elements(value_json::jsonb) e WHERE e->>'chance' IS NOT NULL) AS designed_with_chance,
         (SELECT count(*) FROM jsonb_array_elements(value_json::jsonb) e WHERE e->>'chance' IS NULL) AS designed_no_chance
  FROM v_field_provenance WHERE kind='item_source' AND property='designed' AND entity_id IN ('2589','4306')
), r AS (
  SELECT entity_id, jsonb_array_length(value_json::jsonb) AS recorded_n
  FROM v_field_provenance WHERE kind='item_source' AND property='recorded' AND entity_id IN ('2589','4306')
)
SELECT d.entity_id, d.designed_n, d.designed_with_chance, d.designed_no_chance, r.recorded_n,
  CASE WHEN d.designed_n=0 AND r.recorded_n=0 THEN 'empty' WHEN d.designed_no_chance>0 THEN 'partial' ELSE 'available' END AS availability,
  CASE WHEN d.designed_n=0 AND r.recorded_n=0 THEN 'partial' WHEN d.designed_no_chance>0 THEN 'partial' ELSE 'answered' END AS expected_status,
  CASE WHEN d.designed_no_chance>0 THEN 'chance_not_recorded' ELSE '' END AS gap_code
FROM d JOIN r USING (entity_id) ORDER BY d.entity_id;
```

Result:

| item | designed | with_chance | no_chance | recorded | availability | expected_status | gap |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 2589 (Linen Cloth) | 751 | 671 | 80 | 5 | partial | partial | chance_not_recorded |
| 4306 (Silk Cloth) | 1121 | 970 | 151 | 55 | partial | partial | chance_not_recorded |

## 12-column `ask-eval-20-item-sources.csv` header rationale (Blocker 2 ruling)

The mandated 11-column header (`query,intent,entity_kind,entity_id,field,expected_status,
expected_value,expected_reason,expected_view_kind,expected_view_mode,expected_view_zone_id`) makes
the loader set `HasViewCols=true`, which unconditionally runs `checkViewCols`. The real
`item.sources` view is `kind=item_sources` with `gaps=[chance_not_recorded]` (SQL above), so:

- 11-col header with empty `expected_view_kind` → fails `view: expected null, got kind="item_sources"`.
- 11-col header with `expected_view_kind=item_sources` → fails
  `expected_view_gap_codes: want [] got [chance_not_recorded]`.

Per orchestrator ruling 2, the header = the 11 columns from `ask-eval-13-expand.csv` plus 12th
column `expected_view_gap_codes`, with `expected_view_kind=item_sources` and
`expected_view_gap_codes=chance_not_recorded` on all 6 rows. Rows:

| query | entity_id | expected_status | view kind | gap |
| --- | --- | --- | --- | --- |
| who drops silk cloth | 4306 | partial | item_sources | chance_not_recorded |
| where to get silk cloth | 4306 | partial | item_sources | chance_not_recorded |
| sources for silk cloth | 4306 | partial | item_sources | chance_not_recorded |
| who drops linen cloth | 2589 | partial | item_sources | chance_not_recorded |
| where to get linen cloth | 2589 | partial | item_sources | chance_not_recorded |
| sources for linen cloth | 2589 | partial | item_sources | chance_not_recorded |

`field`, `expected_value`, `expected_reason`, `expected_view_mode`, `expected_view_zone_id` are
empty (same convention as the existing `item.sources` partial row `ask-eval-10-view.csv:24`).

## Cited supersessions (orchestrator rulings 1 & 2, 2026-12-28)

1. **`toolkit/validation/ask-eval-02.csv:119`** — `Where does Linen Cloth drop?` was pinned
   `ambiguous` with candidate IDs `2589;2996`. SQL above proves exact name `Linen Cloth` is a single
   item ID `2589` (`2996` is `Bolt of Linen Cloth`), so the pre-fix ambiguity was the exact defect
   this card fixes (same code path as `who drops linen cloth`). Row changed on line 119 only:
   `entity_id` → `2589`, `expected_status` → `partial`, `expected_candidate_ids` cleared, `field`/
   `expected_value` left empty like `ask-eval-10-view.csv:24`, and `notes` appended:
   `SUPERSEDED 2026-12-28 (orchestrator cited SQL): exact name Linen Cloth has 1 item ID 2589 (2996 is Bolt of Linen Cloth); prior ambiguous expectation conflated exact with substring`.
   All other 136 rows and the file's 323-row aggregate are unchanged.
2. **`head/internal/askengine/ask_wave4_live_test.go:107-108`** — the live control block asserted
   the same stale `Where does Linen Cloth drop?` → `ambiguous` outcome. Single 2-line replacement
   `@@ -107,2 +107,2 @@`: status assertion `ambiguous` → `partial`, failure message updated, inline
   comment cites the SQL single ID 2589 supersession. Lines 105–106, 109 and every other line are
   0 diff. The hermetic `ask_wave4_test.go` fixture (two distinct IDs both named `Linen Cloth`) is
   0 diff and still exercises fail-closed ambiguity.
3. **C1 sha256 manifest sync** — `scripts/verify_ask_expand.sh:81` and
   `scripts/verify_ask_expand2.sh:92` sha256 literals for `ask-eval-02.csv` updated to the new file
   hash (1 line each, 0 other characters). No count assertion or other script line was touched.
   Note (out of scope per ruling, untouched): `scripts/verify_ask_expand.sh:344-346` still asserts
   `Where does Linen Cloth drop?` is `ambiguous`; that script was not a required gate for this card
   and its assertion line was not in the supersession allowlist.

## Live before / after matrix

Prod `http://127.0.0.1:8123` runs pre-fix `5605bb8a` (GET-only probe, never restarted). Candidate
responses come from the candidate tree's own binary on loopback port `19552` with the read-only DSN
(server stopped after capture).

| query | prod pre-fix status / intent / main | candidate status / intent / main |
| --- | --- | --- |
| `who drops silk cloth` | ambiguous / item.sources / `Ambiguous item` (reason `item_ambiguous`) | partial / item.sources / `Drop sources for Silk Cloth: 1121 designed, 55 recorded` |
| `where to get silk cloth` | not_found / item.fact / `No match in build 1.60.1.71619` (reason `item_not_found`) | partial / item.sources / `Drop sources for Silk Cloth: 1121 designed, 55 recorded` |
| `sources for silk cloth` | not_found / item.fact / `No match in build 1.60.1.71619` | partial / item.sources / `Drop sources for Silk Cloth: 1121 designed, 55 recorded` |
| `who drops linen cloth` | ambiguous / item.sources / `Ambiguous item` (reason `item_ambiguous`) | partial / item.sources / `Drop sources for Linen Cloth: 751 designed, 5 recorded` |
| `where to get linen cloth` | not_found / item.fact / `No match in build 1.60.1.71619` | partial / item.sources / `Drop sources for Linen Cloth: 751 designed, 5 recorded` |
| `sources for linen cloth` | not_found / item.fact / `No match in build 1.60.1.71619` | partial / item.sources / `Drop sources for Linen Cloth: 751 designed, 5 recorded` |
| `Where does Linen Cloth drop?` | ambiguous / item.sources / `Ambiguous item` (candidates `2589;2996`) | partial / item.sources / `Drop sources for Linen Cloth: 751 designed, 5 recorded` |
| `where does item 14047 drop` | (control) | partial / item.sources / `Drop sources for Runecloth: 750 designed, 69 recorded` |
| `quests from archmage shymm` | (control) | answered / npc.quests_given / `Archmage Shymm gives 1 quest` |

All 6 candidate `item.sources` answers carry view `kind=item_sources`, gaps
`["chance_not_recorded"]`, and 0 candidates.

### Genuine duplicate-name ambiguity preserved (live candidate, exact-name duplicates)

SQL selected names with `count(DISTINCT entity_id) > 1`; candidate answered each as `ambiguous`
with the tied candidate IDs (prod pre-fix returns the identical shape: `ambiguous` / `item.sources`
/ `Ambiguous item`, reason null):

| query | candidate status / intent | candidates |
| --- | --- | --- |
| who drops a bloodstained envelope | ambiguous / item.sources | 22930, 22970 |
| who drops a careworn note | ambiguous / item.sources | 22945, 22972 |
| who drops a crumpled missive | ambiguous / item.sources | 22944, 22973 |
| who drops a dull and flat elven blade | ambiguous / item.sources | 18513, 228695 |
| who drops advertising license application | ambiguous / item.sources | 270887, 270888 |

`TestItemSourcesGate` also queries 5 such names dynamically from PG and asserts
`status == "ambiguous"` + `intent == "item.sources"` for each (at least 3 names required; 5 found).

## Gate results (real runs on the candidate tree)

- `cd head && TMPDIR=/var/tmp go build ./... && go vet ./...` → exit 0, printed `BUILD_OK` / `VET_OK`.
- Hermetic CI-mode (`env -u NOTTHOTT_DSN -u DATABASE_URL -u DSN go test -count=1 ./...`) → exit 0.
  `TestItemSourcesExactNamedRecords` + `TestItemSourcesAcquisitionPatterns` PASS;
  `TestItemSourcesGate` logs `NOTTHOTT_DSN / DATABASE_URL / DSN not set; skipping live gate` and
  `--- SKIP: TestItemSourcesGate`.
- Live `TestItemSourcesGate` (`NOTTHOTT_DSN` set, read-only PG):
  `--- PASS: TestItemSourcesGate (2.93s)`; re-run inside `-run 'ItemSources|ItemGet'` →
  `--- PASS: TestItemSourcesGate (2.98s)`, exit 0.
- Live full Ask eval (`NOTTHOTT_DSN` + `PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=15000'`,
  `go test -count=1 -v -run 'TestAskEvalAll302Live' ./internal/askengine`):
  `ASK EVAL ALL 390 LIVE PG: total=390 pass=390 fail=0` — `--- PASS: TestAskEvalAll302Live (65.12s)`,
  exit 0, 0 skips. Row total proof: Python `csv` reader over all `ask-eval-*.csv` except
  `ask-eval-20-item-sources.csv` = **384** rows across 19 files; plus 6 new rows = **390**
  (`ask-eval-02` still 137 rows; only line 119 content superseded).
- Live full Go suite (`cd head && NOTTHOTT_DSN=... PGOPTIONS=... go test -count=1 ./...`) → exit 0,
  all packages `ok` (askengine 224.773s); includes updated `ask_wave4_live_test.go` control PASSING
  and hermetic `ask_wave4_test.go` two-ID fixture PASSING `ambiguous`.
- `cd head && TMPDIR=/var/tmp go tool templ generate` → `(✓) Complete [ updates=0 ... ]`; no
  `*_templ.go` touched (post-commit `git diff --exit-code` gate in completion log).
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 /usr/bin/python3 -m unittest tests.test_doc_lint` →
  `Ran 9 tests ... OK`, exit 0; `git status --porcelain` stayed clean of `__pycache__`.
- `verify_ask_expand2.sh` on `PORT=19551` with live read-only DSN → `SUMMARY pass=18 fail=0 py_rc=0
  port_released=1`, exit 0; includes `PASS C1_frozen_manifest: 12 original files=12
  sha256_equal=True rows=323 (want 323); phase-1 csv sha256_equal=True rows=21` and
  `PASS C2_live_eval`. Zero failures, so no clean-base failure-set diff was needed. Cleanup check:
  `ss -tln` shows ports 19550–19559 clear and no `gatekit-bin` process remains.
- `git diff --check` → exit 0 (the edited `ask-eval-02.csv` line 119 ends LF while its neighbours
  remain CRLF; the edit is a single-line `@@ -119 +119 @@` replacement and the sha256 manifest was
  updated to the exact on-disk bytes).

## Comma fix after REFUSE (2026-12-28)

Amy's binding verify `t_cfafdbb0` REFUSED candidate `bd432681...` for one CSV defect only:
`toolkit/validation/ask-eval-02.csv:119` parsed as **17 fields vs the 18-column header** — the
empty `search_term` column (index 16) was omitted, so the wave-2 `notes` text (containing the
`SUPERSEDED 2026-12-28 ...` supersession citation) landed in column 17 `search_term` and column 18
`notes` was missing.

Mechanical fix (line 119 only; `csv.writer` default quoting, LF terminator):
- Moved the full notes string (`Wave 2 Card 2 (source.item.drop): ... — SUPERSEDED 2026-12-28 ...`)
  into column 18 `notes` (index 17) and restored column 17 `search_term` (index 16) to empty.
  All non-target columns match `BASE` and the row now parses as 18 fields.
- All other 137 lines of `ask-eval-02.csv` are byte-identical to the refused candidate (CRLF
  unchanged; only raw line 119 differs). Note: pre-existing row 132 (`Stormwind reputation`) has an
  unquoted comma in its notes and parses as 19 fields in `BASE` and all candidates; it was left
  byte-identical (outside this 1-line fix).
- New `ask-eval-02.csv` sha256 = `4130a79bbf93cec643dae6bfac357575a3ff5a8d475cbc928d167d0acf3b082d`
  (was `e7c311ba...` in the refused candidate). Updated ONLY the literal on
  `scripts/verify_ask_expand.sh:81` and `scripts/verify_ask_expand2.sh:92` (each: one line removed,
  one added, token-equal except the 64-hex sha256).
- `git diff bd432681...` outside those 3 files is empty; all other files in the candidate are
  byte-identical to the refused candidate.
- Re-ran gates on the fixed tree: `TestItemSourcesGate` PASS (5.80s), live `TestAskEval`
  `ASK EVAL ALL 390 LIVE PG: total=390 pass=390 fail=0` (0 skips), full live
  `go test -count=1 ./...` exit 0 (52 packages ok, askengine 226.145s), `verify_ask_expand2.sh`
  `PORT=19551` → `SUMMARY pass=18 fail=0 py_rc=0 port_released=1` with C1
  `sha256_equal=True rows=323` and C2 `358/358` live rows green.

## CRLF + row-132 quote fix after CI red (2026-12-28)

CI (`Detect code changes`) went red on the comma-fixed candidate for one reason:
`toolkit/validation/ask-eval-02.csv: contains a CR byte; use LF line endings`.
The file's git blob is 100% CRLF (138/138 lines) on both `BASE` `f56888d` and the branch
base `5605bb8`, so LF normalization necessarily rewrites every line's ending; the
*content* delta vs BASE is exactly two rows:

- Row 119 (`Where does Linen Cloth drop?`): now 18 fields — `entity_id=2589`,
  `expected_status=partial`, `search_term` (idx 16) empty, `notes` (idx 17) holding the
  verbatim prior notes plus `SUPERSEDED 2026-12-28 ... ID 2589 ...`.
- Row 132 (`Stormwind reputation`): pre-existing unquoted comma inside `notes`
  (`...conflict_quest_count 658, matching /api/v1/factions/72...`) made it parse as
  19 fields vs the 18-column header. Left as-is it would fail the same gate with
  `record 132: expected 18 fields, found 19` once the CR check passed, so `notes` is
  now one quoted field; the parsed row is value-equal to BASE (verified).

File now: LF everywhere, 138 data rows, all rows 18 fields, `b"\r" not in bytes`.
New sha256 = `37ea2efcd5700cec9d14befccf8cb9bd2a2cc6adbfd77c4fc0e7db9a71690f2a`
(was `4130a79b...`, the stale CRLF-era sha the scripts pinned). Updated ONLY the hex
literal on `scripts/verify_ask_expand.sh:81` and `scripts/verify_ask_expand2.sh:92`
(one line each, token-equal except the 64-hex).

Local CI gate simulation (`git diff --name-only BASE HEAD | bash scripts/ci_change_gate.sh`):
`changed=true`, exit 0, no CR error. `git diff --ignore-cr-at-eol` shows content-only
rows 119 + 132; the raw diff's 138/138 line pairs are CRLF→LF line-ending normalization.
