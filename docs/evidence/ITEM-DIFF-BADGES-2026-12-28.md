# Item parity badges: New in Forever / Changed on `/items` and `/api/v1/items` (2026-12-28)

Task: `t_ef6415ad` (Fry items parity brief §"Slice 2"). Code commit `60892e7453199dc1e43aa25eaad9f880d3b2c361d4c20948f0e9dfbcb177f4d4` on base `d052f01296ec8daec7ab494b12903c041d37f39d9f56b2818370ef96ba7a6cff` (`origin/main`). Branch: `feat/items-diff-badges-t_ef6415ad`.

Scope: read-only `diff_entity` lookup for `kind = 'item'` only. Zero ingest, zero schema change, zero `statements` / SQL browse query changes (`queries.go`, `apiv1.go`, `apiv1_contract_test.go` untouched). Badges and API verdicts are strictly `kind == "item"` gated; `/spells`, `/quests`, `/npcs`, `/objects` HTML and `/api/v1/quests` JSON carry no badge or `diff_*` fields.

## 1. Source of truth and connection path

- `/items` badges and `/api/v1/items` verdicts read **only** `diff_entity`, never `diff_table`.
- Path resolution (`records.ItemDiffDBPath`) is identical to the HTML `/diff` page's `resolveDiffDBPath`: `NOTTHOTT_DIFF_PATH` when non-blank, else `oracle2.ResolveDiffDBPath()` (`NOTTHOTT_DIFF_DB` override, else the held default). Prod sets `NOTTHOTT_DIFF_PATH=/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite`, which is also what `/diff` and `/api/v1/diff` read.
- Connection opens the resolved path with the same read-only DSN pattern as `oracle2.OpenDiffStore` (`file:<abs>?mode=ro`, `SetMaxOpenConns(1)`), once per request. `mode=ro` was verified not to create a missing file. Because `DiffStore.db` is unexported and `oracle2` is outside the card allowlist, the single batch `IN` query runs on that one read-only handle rather than per-row `EntityByID` calls.
- Queries per request: one `SELECT key, value FROM diff_meta` read plus one batched `SELECT entity_id, verdict, changed_fields_json FROM diff_entity WHERE kind = ? AND entity_id IN (...)` for the page's IDs (50 IDs default). No per-row queries, no Go memo caches (D1). Measured direct `LookupItemDiffs` cost: ~0.77–1.6 ms per call.

### `diff_table` vs `diff_entity` reconciliation note (data-quality note, not fixed here)

`diff_table` disagrees with `diff_entity` and is never read for badges. Measured read-only on the pinned artifact (`mode=ro`):

- `diff_table` row `table_name='Item'`: `live_rows` 32,080, `era_rows` 24,973, `both` 24,960, `only_live` **7,120**, `only_era` **13**, `changed` **3,787** (raw single-table `Item` DBC census with differing column lists).
- `diff_entity` `WHERE kind='item'`: `only_live` **6,668**, `only_era` **5,805**, `changed` **3,390**, `unchanged` **15,247** (total 31,110 logical entity verdict rows — the exact source `/diff` and QA-36 use).

A follow-up `diff_table.Item reconciliation` data-quality card is separate and non-blocking. Badges and API verdicts intentionally agree with `/diff` (`diff_entity`), never `diff_table`.

## 2. Pin and publication policy gate

`LookupItemDiffs` returns `Status` (`ok` | `unavailable_pin_mismatch` | `diff_unavailable`) before reading `diff_entity` verdicts:

1. Publication policy resolved exactly as `/diff` (`EffectiveDiffPolicy(ResolveDiffPolicy(), releaseIndex)`): rejects unconfigured/invalid policy, `ptr_internal` (`1.60.2.*` either side), and `live_only` policy on a cross-product diff. Rejection status: `diff_unavailable` (zero badges, no row verdicts).
2. Pin gate: `servedBuild` non-empty and equal to `diff_meta` `live._meta.build_version`; if `servedBuildKey` non-empty, must equal `live._meta.build_key`; and `live.file_name` when recorded must contain `live._meta.build_version` (diff source file matches pin).
   - On mismatch: HTML renders **zero badges and zero no-verdict hints** and adds one neutral note via `render.CollectPageProvExtra` inside the existing footer provenance drawer (`footer details.prov-drawer [data-page-prov-footer]`): `diff pinned to <pin>; served build <build>`. On API, `diff_status` is `"unavailable_pin_mismatch"`, `diff_verdict` is omitted on every row, and top-level `diff_build_pair` still reports both pins read from `diff_meta`.
   - When matched: `diff_status` is `"ok"`, badges/notes render on HTML, and API rows carry `diff_verdict`.

Unit test `TestItemDiffPinGateMismatchHTMLAndAPI` covers version mismatch and build-key-only mismatch for HTML browse, HTML detail, and API; sabotage-run (temporarily forcing `pinOK = true`) made the test fail (`--- FAIL: TestItemDiffPinGateMismatchHTMLAndAPI`) and restoring code returned it to green. `TestItemDiffUnavailableAndPolicyGates` covers missing DB (`diff_unavailable`), `live_only` policy suppression, and PTR rejection.

## 3. Shared HTML/API verdict mapping and live overlap arithmetic

Both HTML and API call the same `LookupItemDiffs` and `BuildItemBadge` mapping in `item_diff_badges.go`.

Measured served overlap on live DB `oracle_v3_f1_b777b9da` (served item IDs from `public.entities WHERE kind='item'` = 32,104, identical to `/items` and `/api/v1/items` `total`):

| `diff_entity` verdict | Rows in `diff_entity` | Present among 32,104 live `/items` IDs | HTML on live rows | API `diff_verdict` |
| --- | --- | --- | --- | --- |
| `only_live` | 6,668 | 6,668 | **New in Forever** badge (`badge-sm badge-success text-xs`) | `new_in_forever` |
| `changed` | 3,390 | 3,390 | **Changed** badge (`badge-sm badge-warning text-xs`) + capped field summary (up to 3 names + `+N more`); full list in title, drawer, and API | `changed` (+ `changed_fields` sorted array) |
| `unchanged` | 15,247 | 15,247 | no badge | `unchanged` |
| `only_era` | 5,805 | 5,801 (4 `only_era` diff IDs are not in the live statement index) | no badge; never labelled `only_era` or "Only in Era" | `unchanged` (no change badge) |
| absent from `diff_entity` | — | 32,104 − 31,106 = **998** | no badge + explicit muted `no verdict in pinned diff` note | `no_verdict` |

Arithmetic: matched `diff_entity` rows among live items = 6,668 + 3,390 + 15,247 + 5,801 = **31,106**; `no_verdict` = 32,104 − 31,106 = **998**. The 5,801 live-listed `only_era` IDs (items present in the statement store despite an Era-only `diff_entity` verdict) never show an Era-only label and are not "absent from `diff_entity`", so they map to the no-badge `unchanged` bucket; `no_verdict` stays strictly the absent-from-diff count (998). Raw `only_era` verdicts remain queryable unchanged on `/diff` and `/api/v1/diff`.

Page count note: at 50 rows/page, 32,104 items paginate into **643** pages (`ceil(32,104 / 50) = ceil(642.08) = 643`; page 643 has 4 rows). The card text's "644 pages" is a 1-page overestimate; pagination was verified through `page = pages = 643` with row sum 32,104 and 32,104 distinct item IDs.

HTML markup:
- Browse badge/note sits inline inside the existing `flex flex-wrap` name/detail `<span>` — no extra table/list row per item. `<li>` carries `data-diff-verdict` when the gate is open (absent on non-item kinds and pin mismatch).
- Badge labels render once and are never repeated in `title` or `aria-label`: raw HTML string count of `New in Forever` and `no verdict in pinned diff` across the full pagination equals 6,668 and 998 respectively.
- Detail `/items/{id}` (`kind == "item"` only) renders the badge + field summary (or the `no verdict in pinned diff` note) in the hero side box, plus a `Diff status: ...` line inside the closed footer provenance drawer. No dates and no `Speculation` label appear anywhere in badge copy or tooltips.

## 4. API additive contract (`/api/v1/items` only)

- `diff_status` (top-level string, enum `ok` | `unavailable_pin_mismatch` | `diff_unavailable`).
- `diff_build_pair` (top-level object, present when `diff_meta` readable): `live_version`, `era_version`, `live_build_key` (optional), `era_build_key` (optional), `diff_id` (`diff-forever-1601-71619-vs-era-1159` in prod).
- Per row when `diff_status == "ok"`: `diff_verdict` (`new_in_forever` | `changed` | `unchanged` | `no_verdict`) and `changed_fields` (sorted string array, only when `changed`).
- Per row when gate closed: `diff_verdict` and `changed_fields` omitted.

`head/internal/surfaces/apiv1/openapi.json` documents these under `ItemList` and `ItemListHit` (all 37 paths and all pre-existing schema keys unchanged; `TestContractSurfaceIsExactlyTheImplementedPaths` passes). `toolkit/openapi.yaml` intentionally untouched (Go-only surface, matching card scope).

## 5. Live verification on own preview server (`127.0.0.1:18442`, prod `:8123` never touched)

Server built from rebased tree (patch-identical to commit `60892e7453199dc1e43aa25eaad9f880d3b2c361d4c20948f0e9dfbcb177f4d4`), DSN `dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql`, `PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=15000'`, prod `NOTTHOTT_DIFF_PATH`/`NOTTHOTT_DIFF_POLICY`/`NOTTHOTT_RELEASE_INDEX`.

Full pagination of all 643 HTML pages and all 643 API pages (`verify_live.py`, exit 0, `ALL FULL-SCAN ASSERTIONS PASSED`):

- Total rows = 32,104, unique IDs = 32,104; HTML↔API `(id, verdict)` sequence identical on **every one of the 643 pages**.
- HTML badge element counts: `New in Forever` = 6,668, `Changed` = 3,390; raw string totals = 6,668 and 998 for `no verdict in pinned diff`.
- HTML verdict counts == API verdict counts: `new_in_forever` 6,668, `changed` 3,390, `unchanged` 21,048 (15,247 unchanged + 5,801 live-listed `only_era`), `no_verdict` 998. Badges on `unchanged` rows = 0. `only_era` string never rendered.

Filtered HTML↔API sequence parity (7 pages, all `id_seq_match=True verdict_seq_match=True`):

- `quality=3&page=2` (4,942 total), `quality=4&page=1` (2,439), `slot=13&page=2` (857), `class=9&page=1` (2,737), `class=9&page=2` (2,737), `class=2&page=3` (2,895), `quality=3&level_min=60&page=1` (1,812). `class` filter works and totals match.

Detail spot checks:

- `changed` `/items/10047` (`quality`), `/items/10048` (`item_level`), `/items/2589` (`subclass`): **Changed** badge and changed field names rendered.
- `only_live` `/items/10037`: **New in Forever** rendered. `unchanged` `/items/19019`: no badge. Absent `/items/17` (and `/items/288873`): explicit `no verdict in pinned diff` and no badge.
- Non-item `/spells`, `/quests`, `/npcs`, `/objects`: zero item badges/notes.

## 6. Performance (100 warm GETs per route after 15 warmups, own preview server)

Clean base binary (`b91808c`, before change) baseline on the same machine/port pattern measured earlier: HTML `/items` p95 203–237 ms; API `/api/v1/items` p95 55–61 ms. Running the page's independent read-only queries concurrently for `kind == "item"` only (and skipping the unused quest `ZoneNames` join while keeping identical `bfilters` HTML — verified byte-identical `<form class="bfilters">` vs base) plus concurrent API build-pin fetch brings p95 well under the 100 ms budget:

| Route | HTML p50 (ms) | HTML p95 (ms) | Max (ms) |
| --- | --- | --- | --- |
| `/items` | 65.03 | 77.25 | 87.87 |
| `/items?page=1` | 65.44 | 79.81 | 90.82 |
| `/items?quality=3&page=1` | 53.64 | 68.63 | 71.73 |
| `/items?class=9&page=1` | 66.53 | 93.84 | 105.11 |

| API route | API p50 (ms) | API p95 (ms) | Max (ms) |
| --- | --- | --- | --- |
| `/api/v1/items` | 65.71 | 66.99 | 68.55 |
| `/api/v1/items?quality=3&page=1` | 53.07 | 54.70 | 66.93 |
| `/api/v1/items?class=9` | 52.93 | 54.40 | 63.16 |

Worst measured route p95: HTML 93.84 ms, API 66.99 ms (both < 100 ms). Non-item kinds use the unchanged sequential query path.

## 7. UI, JS-off, density, and Impeccable checks

- SSR with JavaScript disabled (`javaScriptEnabled: false` Chromium contexts at 1440 and 390 widths): `/items?quality=3&page=2` renders 27 badges; `/items/2589` renders the Changed badge; `/items/17` renders the no-verdict note.
- Viewports 1440×900 and 390×844 across `/items`, `/items?page=2`, `/items?quality=3&page=1`, `/items?class=9&page=1`, `/items/2589`, `/items/10037`, `/items/17`: `document.documentElement.scrollWidth <= window.innerWidth` on all (no horizontal overflow). Badge computed font-size 12 px (`text-xs`); `badge-warning` computed contrast ratio 8.54:1.
- Density (`toolkit/scripts/density_budget.py --base http://127.0.0.1:18442`): `/items/733` reading 227 (max 397), `/items/19019` reading 281 (max 440), breaches `[]`. Live Go density assertions inside `TestLivePGRecordParityAndDensity` also passed reading checks (reading 176 and 190 on its internal router); that live test overall fails on clean base too (below).
- Impeccable (`impeccable detect --cdp 18493 --json` attached to Playwright Chromium with short ext4 `TMPDIR=/var/tmp/t_ef6415ad/imp`, scanned at 1440×900 and 390×844): `/items`, `/items?quality=3&page=2` (27 badges), `/items/2589` (detail badge), and `/items?page=4` (no-verdict rows) on both candidate and clean base (`:18441`).
  - All browse URLs (both viewports, candidate and base): 0 findings (`[]`), exit 0.
  - Detail `/items/2589`: 1 pre-existing advisory `line-length` warning on `section.space-y-3.rounded-box:nth-of-type(3) > p.text-xs.text-base-content/70` (Item sources paragraph, ~124 chars) on **both** base and candidate identically — zero new findings from this change (exit 2 from detector on that pre-existing advisory on both).

## 8. Test runs (anti-churn policy)

New tests: `item_diff_badges_test.go` (5 tests, all hermetic with synthetic `diff_meta`/`diff_entity`/decoy `diff_table` SQLite fixtures and injected `Querier` / `apiv1.Store`; none call `t.Skip`).

Run twice sequentially from clean committed worktree with `NOTTHOTT_DSN` set and `TMPDIR` on ext4 (`env -u NOTTHOTT_DIFF_PATH -u NOTTHOTT_RELEASE_INDEX -u NOTTHOTT_DIFF_POLICY -u PGOPTIONS TMPDIR=/var/tmp/t_ef6415ad/tmp NOTTHOTT_DSN='dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql' go test -count=1 -v -run 'TestItemDiff' ./internal/surfaces/records/`).

Run 1 tail (`run1_exit=0`):

```text
--- PASS: TestItemDiffHTMLBrowseBadgesAndNoVerdict (0.03s)
--- PASS: TestItemDiffHTMLDetailBadges (0.03s)
--- PASS: TestItemDiffPinGateMismatchHTMLAndAPI (0.07s)
--- PASS: TestItemDiffAPIFieldsAndSequenceParity (0.04s)
--- PASS: TestItemDiffUnavailableAndPolicyGates (0.04s)
PASS
ok  github.com/ianweedlun/notthott/head/internal/surfaces/records 0.214s
```

Run 2 tail (`run2_exit=0`):

```text
--- PASS: TestItemDiffHTMLBrowseBadgesAndNoVerdict (0.04s)
--- PASS: TestItemDiffHTMLDetailBadges (0.04s)
--- PASS: TestItemDiffPinGateMismatchHTMLAndAPI (0.06s)
--- PASS: TestItemDiffAPIFieldsAndSequenceParity (0.04s)
--- PASS: TestItemDiffUnavailableAndPolicyGates (0.03s)
PASS
ok  github.com/ianweedlun/notthott/head/internal/surfaces/records 0.214s
```

Both runs: 0 `SKIP`, 5 `--- PASS` per run. Sabotage-run: temporarily forcing `pinOK = true` in `LookupItemDiffs` caused `--- FAIL: TestItemDiffPinGateMismatchHTMLAndAPI` (assertions failed for both HTML drawer/badge and API `diff_status`); restoring the file returned the test to `ok`.

Full hermetic `cd head && go test -count=1 ./...` (with `NOTTHOTT_DSN`, `NOTTHOTT_DIFF_PATH`, `NOTTHOTT_RELEASE_INDEX`, `NOTTHOTT_DIFF_POLICY`, `PGOPTIONS` unset, `TMPDIR` on ext4): exit code **0**, 54 packages `ok`, zero `FAIL` (log `/var/tmp/t_ef6415ad/hermetic-final.log`). `TestContractSurfaceIsExactlyTheImplementedPaths` run explicitly: `--- PASS` (`baselinePaths=37 openAPIPaths=37`). `cd head && go tool templ generate` on the rebased committed tree produced `updates=0` and clean `git status`.

Pre-existing unrelated live failure (not attributed to patch): `TestLivePGRecordParityAndDensity` (gated on `NOTTHOTT_TEST_DSN`, skipped in hermetic runs) fails with `live GET /quests/1038 missing tr[data-field="classes"]` and `/quests/5` on this DB; the exact same two quest `classes` failures reproduce on a clean detached worktree at base `01dc74ef4b47f66b4c186b6e43e3d2665899b94531d693b24b6acab5346c7ad8`. Its item and page density checks pass on both.
