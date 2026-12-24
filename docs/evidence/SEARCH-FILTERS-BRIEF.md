# SEARCH-FILTERS-BRIEF — browse/filter indexes (quests zone/level/side; items slot/level/quality)

**Status:** brief only. No code changed, no cards created, no other docs edited.
**Date:** 2026-12-23.
**Build under study:** wowf `1.60.1.71542` (enUS), BuildConfig `8974db196b2e67b4609f41ce1a88f552`, hotfix state **applied** (DBCache sha256 `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`), exported `2026-12-22T01:34:11Z`, forever-db v0.2.0.
**Code:** live server reports `8d62a2e`; basis commit `cf81599` (`origin/main`). The browse/filter indexes landed in `826e4bf` (PR #52, QA-UX-ROUND-17 GREEN); both `826e4bf` and `8d62a2e` are ancestors of `cf81599`.
**Data (read-only, not committed):** `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (client export, 1,165 tables) and `/home/ian/notthott-data/oracle-v1-2026-12-22.sqlite` (Oracle layer, 6 tables). The live server on `127.0.0.1:8123` was started with those exact files plus the Questie world DB.
**Scope:** PLAN.md §18 wedge C — search filters on the live browse/filter indexes (UX P0.2). Docs only. Counts and IDs only; no world-layer text values in fixtures.

---

## 0. Verdict

1. **The stated targets are live, not planned.** `/quests` offers zone, quest level band, and side; `/items` offers quality, slot, item level band, and class. Both are SSR pages with a plain GET form, URL-addressable filter state, JS-off parity, and filtered counts that equal direct SQL on the same DBs.
2. **Measured 2026-12-23 against the live server:** 20/20 filter-count parity cases exact; 9/9 invalid-parameter cases return 400 with an honest "Invalid filters" page; `/search` and `/api/v1/search` ignore filter params (byte-identical HTML), so today there is no search-ranking or ask-eval impact.
3. **Therefore no implementation card is required for the stated targets.** The residual work is the three small P0.2 tickets already logged (YELLOW-1 negative `level_min`, WHITE-1 page-beyond-last pager, WHITE-2 unnamed zone placeholders), plus optional API parity and a data-blocked stat-filter card. See §7.
4. **The ranking invariant in the task is real and already pinned for the search path** (`toolkit/tests/test_search_rank.py:139`), but it does **not** apply to the browse path: `_browse_page` never calls `merge_search_rows`, `fts.search`, or `_search_rows`. If a future card exposes filters on `/search` or `/api/v1/search`, it becomes a ranking change and must obey §4.

If you were about to cut a card for "add the filter matrix": do not. The matrix shipped in P0.2. Cut the residual tickets instead.

---

## 1. What is live today

### 1.1 Code path (basis `cf81599`)

- `BROWSE_KINDS = ("quest", "item", "spell", "npc", "object")` — `toolkit/notthott/server.py:3324`; `_BROWSE_TABLES` maps quest→`quests`, item→`Item`, spell→`Spell`, npc→`npcs`, object→`objects` (3328–3329).
- `_browse_spec` (3377) builds controls **only from columns measured present** in the layer that serves the kind (`_table_columns`/PRAGMA). A filter whose backing column is absent in the wired layer is omitted entirely — no dead control. Consequence: quest `side` exists only in the Oracle layer; NPC level range only there (the world layer stores level as text); object `type` is never offered because there is no verified label mapping (RED-10-2).
- `_parse_browse_params` (3526) takes the first query value per param, requires whole numbers, requires select values to be in the option list, rejects `level_min > level_max`, requires `page ≥ 1` and `page_size` 1–100, and collects errors. Any error → HTTP 400 (never 500).
- `_browse_page` (3564) builds `WHERE` from the spec clauses, runs `COUNT(DISTINCT id)` with the **same** WHERE/params, then selects rows `ORDER BY (name = '') ASC, lower(name) ASC, id ASC LIMIT ? OFFSET ?`. Filters therefore cannot influence search tiering: this function never touches the search merge.
- `_browse_html` (3602) renders a plain `<form method="get" action="/{plural}">` (no JS), a Clear link, a capped-result note, an empty state, and a pager with `rel=prev/next`; pagination hrefs go through `_browse_href` (3594) and preserve every filter plus `page`/`page_size`.
- Route: `/quests`, `/items`, `/spells`, `/npcs`, `/objects` dispatch through `INDEX_PLURALS` at `server.py:4938–4996`; the browse path runs only for `BROWSE_KINDS` when a layer connection exists, otherwise the generic index renders.
- Search path, for contrast: `_search_rows` (1443) caps each kind at `limit` **before** `merge_search_rows`, with the tier ORDER BY at 1467 (item) and 1484 (spell); `search_merge.merge_search_rows` (38–147) ranks, fair-shares, re-sorts, and caps; the FTS sidecar (`fts.search`, 121–147) selects by FTS `rank` and only tiers via `merge_search_rows`.

### 1.2 Live measured matrix (2026-12-23, live `127.0.0.1:8123`, pinned DBs read-only)

"HTML" is the `of <strong>N</strong> results` count on the page; "SQL" is `COUNT(*)` on the same DB with the same predicate. All 20 match exactly.

| Path | Layer / DB | HTML | SQL | Match |
|---|---|---:|---:|---|
| `/quests` | Oracle | 6,362 | 6,362 | yes |
| `/quests?zone=1` | Oracle | 59 | 59 | yes |
| `/quests?side=1` | Oracle | 2,114 | 2,114 | yes |
| `/quests?side=0` | Oracle | 2,147 | 2,147 | yes |
| `/quests?level_min=15&level_max=25` | Oracle | 696 | 696 | yes |
| `/quests?zone=1&side=1&level_min=10&level_max=30` | Oracle | 22 | 22 | yes |
| `/quests?level_min=999` | Oracle | 0 | 0 | yes |
| `/quests?level_min=-5` | Oracle | 6,359 | 6,359 | yes (see YELLOW-1: 3 NULL-level quests drop out) |
| `/items` | client export | 32,080 | 32,080 | yes |
| `/items?quality=2` | client export | 7,013 | 7,013 | yes |
| `/items?slot=21` | client export | 660 | 660 | yes |
| `/items?slot=0` | client export | 12,710 | 12,710 | yes |
| `/items?class=4` | client export | 15,209 | 15,209 | yes |
| `/items?level_min=1` | client export | 25,300 | 25,300 | yes (sparse rows only) |
| `/items?quality=2&slot=21&level_min=10&level_max=30` | client export | 90 | 90 | yes |
| `/items?quality=7` | client export | 4 | 4 | yes |
| `/npcs?zone=1` | Oracle | 181 | 181 | yes |
| `/npcs?level_min=15` | Oracle | 10,215 | 10,215 | yes |
| `/npcs?zone=1&level_min=15` | Oracle | 42 | 42 | yes |
| `/objects?zone=1` | Oracle | 123 | 123 | yes |

Invalid-input checks (all HTTP 400, body contains "Invalid filters" and a Clear link): `/quests?side=9`, `/quests?zone=abc`, `/quests?level_min=30&level_max=10`, `/quests?page=0`, `/quests?page_size=101`, `/items?quality=99`, `/items?slot=-1`, `/items?class=x`, `/items?level_max=1.5`. `/quests?page_size=100` is accepted (6,362; 64 pages).

Pagination: `/quests?page_size=100` → 64 pages; `/items?page_size=100` → 321 pages. `/quests?page=9999` returns 0 rows but renders **"Page 9999 of 128"** (WHITE-1, open). `/items?page=9999` renders "Page 9999 of 642".

### 1.3 Data coverage behind the filters (why the counts are what they are)

These are counts from the pinned DBs; they explain the semantics in §2–§3. No names.

**Items (client export):**
- `Item` = 32,080 rows; `ItemSparse` = 25,300. **6,780 Items (21.1%) have no `ItemSparse` row.** The item base LEFT JOINs `ItemSparse`, so those rows render with a blank name and NULL level/quality; the last `/items` page (page 321, 100/page) is 80/80 rows labelled "(name not available)". They are reachable by `slot`/`class` (read from `Item`) but **not** by `quality`/`level` (read from `ItemSparse`, which behaves as an inner join because the clause is on the sparse columns). The detail page for such a row is PARTIAL with `item_sparse_missing` and per-field `not_available` (e.g. the lowest orphan ID is 17).
- Quality distribution over the 25,300 sparse rows: ID 0 = 1,567; 1 = 9,264; 2 = 7,013; 3 = 4,942; 4 = 2,435; 5 = 61; 6 = 14; 7 = 4. The control offers 8 values + Any (9 options).
- Class distribution over all 32,080 `Item` rows: 4 = 15,209; 12 = 4,103; 2 = 3,874; 9 = 2,981; 0 = 2,484; 15 = 2,313; 7 = 670; 1 = 157; 13 = 150; 5 = 50; 6 = 46; 11 = 41; 18 = 2. The control offers 13 values + Any (14 options).
- `InventoryType`: 28 distinct values; ID 0 = 12,710 (39.6% of all Items) and is offered as "Slot 0"; ID 21 (Main Hand) = 660. The control offers 28 values + Any (29 options), including Slot 0.

**Quests (Oracle, 6,362 rows):**
- Level range 0–65: 27 at level 0, 1,792 at 60, 3 at 61, 1 at 62, 1 at 65 (5 above the documented 60 cap). NULL level = 3. NULL zone = 507. NULL side = 297. 738 quests have at least one NULL among level/zone/side.
- Side: NULL 297; 0 "Both factions" 2,147; 1 "Alliance" 2,114; 2 "Horde" 1,804. The control offers 3 values + Any (4 options); NULL side is reachable only unfiltered (or combined with another filter that doesn't test side).
- Zone: 154 distinct non-zero values; 126 resolve to an `AreaTable` name, 28 are negative and have no name (rendered "Zone <id>"). `AreaTable` has 1,421 rows, all named. The control offers 154 values + Any (155 options).

**NPCs / objects (Oracle):**
- NPCs 15,829; objects 14,716. NPC zone control offers 80 values; object zone 78. NPC level band uses `COALESCE(level_max, level_min)` and is Oracle-only; the world layer stores level as text, so no level control there (pinned by test). Objects get zone only; `type` is never offered.

### 1.4 Tests and QA evidence

- `toolkit/tests/test_browse_indexes.py` (synthetic fixtures only): **25 tests / 30 subtests pass** at `cf81599` (run 2026-12-23). It pins per-filter count parity with SQL on the same fixture; quest `side` absent in world mode; object `type` never offered; pagination preserves filters and `page_size`; filtered empty state; every record href answers 200; invalid params 400 never 500; unfiltered indexes still list; Oracle side/zone/level; NPC level range; object zone in Oracle mode.
- `toolkit/tests/test_search_rank.py:139` pins the cap/tiering invariant (ten lower-ID substring items plus a high-ID exact item; the exact item must survive a cap of 4 and rank first).
- QA-UX-ROUND-17 GREEN on deployed `826e4bf6` (PR #52). UX-BEAT-PLAN marks P0.2 DONE with counts 32,080 items / 33,188 spells / 1,421 zones / 6,362 quests / 15,829 NPCs / 14,716 objects.
- Open tickets recorded against P0.2 in UX-BEAT-PLAN: **YELLOW-1** negative `level_min` (400-or-clamp suggested), **WHITE-1** "Page 9999 of 128" wording, **WHITE-2** zone placeholder names.

---

## 2. Filter matrix

Legend: the target rows are quest `zone`/`level_min`/`level_max`/`side` and item `quality`/`slot`/`level_min`/`level_max`; all other rows are existing siblings, unchanged by this brief.

### 2.1 Quests (Oracle layer; world layer has no `side`, and the world layer's level is text)

| Param | Type | Options / source | SQL semantics | Absent when | Live example |
|---|---|---|---|---|---|
| `zone` | select | Distinct non-NULL, non-zero `zone` from `quests`, labelled through client `AreaTable` (unknown → `Zone <id>`) | `q.zone = ?` | no `zone` column | 154 values + Any; `/quests?zone=1` → 59 |
| `level_min` | int (number input) | none (free integer) | `q.level >= ?` | no `level` column | any integer accepted today, including negative; `/quests?level_min=15&level_max=25` → 696 |
| `level_max` | int (number input) | none (free integer) | `q.level <= ?` | no `level` column | as above |
| `side` | select | Distinct `side` in `{0,1,2}` with labels from `_QUEST_SIDE_LABELS` (0 both factions, 1 Alliance, 2 Horde) | `q.side = ?` | no `side` column (world layer) | 3 values + Any; `/quests?side=1` → 2,114 |

Target matrix: **zone × level band × side**, ANDed, with Any = unset for each. `/quests?zone=1&side=1&level_min=10&level_max=30` → 22 (verified).

### 2.2 Items (client export)

| Param | Type | Options / source | SQL semantics | Absent when | Live example |
|---|---|---|---|---|---|
| `quality` | select | Distinct `OverallQualityID` from `ItemSparse`, labelled via `ask_engine.quality_name` (unknown → `Quality N`) | `s.OverallQualityID = ?` (sparse row required) | no `ItemSparse`/`OverallQualityID` | 8 values + Any; `/items?quality=2` → 7,013 |
| `slot` | select | Distinct non-NULL `InventoryType` from `Item`, labelled `_INVENTORY_TYPE_NAMES` else `Slot N` | `i.InventoryType = ?` | no `InventoryType` | 28 values + Any incl. Slot 0; `/items?slot=21` → 660; `/items?slot=0` → 12,710 |
| `level_min` | int | none | `s.ItemLevel >= ?` (sparse row required) | no `ItemSparse`/`ItemLevel` | `/items?level_min=1` → 25,300 (all sparse) |
| `level_max` | int | none | `s.ItemLevel <= ?` (sparse row required) | as above | as above |
| `class` | select | Distinct non-NULL `ClassID` from `Item`, labelled `_ITEM_CLASS_NAMES` else `Class N` | `i.ClassID = ?` | no `ClassID` | 13 values + Any; `/items?class=4` → 15,209 |

Target matrix: **slot × level band × quality**, ANDed, plus the existing `class` sibling. `/items?quality=2&slot=21&level_min=10&level_max=30` → 90 (verified).

Important asymmetry: `slot` and `class` read `Item` and can return the 6,780 no-sparse rows; `quality` and both level bounds read `ItemSparse` and cannot. A "quality" or "level" filter is therefore a filter on the 25,300 sparse subset, not on all 32,080 items.

### 2.3 Siblings (existing, unchanged)

- **Spells (client):** `class` via `SpellClassOptions`/`ChrClasses` (`o.SpellClassSet = ?`); level band via `SpellLevels` (`lv.SpellLevel` between). `/spells?class=3`, `/spells?level_min=15`.
- **NPCs (Oracle; world layer has zone only):** `zone` (`n.zone = ?`); level band via `COALESCE(level_max, level_min)` ranges, Oracle only. `/npcs?zone=1` → 181; `/npcs?level_min=15` → 10,215.
- **Objects (Oracle):** `zone` only (`o.zone = ?`); `type` is never offered (no verified label mapping, RED-10-2). `/objects?zone=1` → 123.

---

## 3. Param/state design (the contract)

### 3.1 Canonical params and URL shape

- Browse params: `zone`, `side`, `level_min`, `level_max`, `slot`, `quality`, `class`, `page`, `page_size`.
- Shape: `/quests?zone=1&side=1&level_min=10&level_max=30&page=2&page_size=50`. `_browse_href` emits spec-order params, then `page`, then `page_size` only when it differs from the default (50). The form submits every control, so "Any" is an empty value (`param=`), not an omitted param.
- State is entirely in the query string: no JS state, no cookies, no session. A shared URL reloads the same page and count; Back/Forward works because every navigation is a GET document.
- First value wins for repeated params (`qs.get(key)`); duplicates are not normalized or rejected.

### 3.2 Validation and error behavior

- Non-integer → 400; select value not in the options → 400; `level_min > level_max` → 400; `page` non-integer or `< 1` → 400; `page_size` outside 1–100 → 400.
- Error response: HTTP 400, "Invalid filters", one bullet per reason, and a Clear-filters link to the bare index. Never a 500 and never a silent ignore (pinned by 9/9 live checks and the test suite).
- Empty string is "unset" (the form's Any), not zero.

### 3.3 Pagination and ordering

- `page_size` default 50, max 100. Pager suppressed when `total ≤ page_size`. Hrefs preserve all filters, `page`, and a non-default `page_size`.
- Order: rows with a blank name last, then case-insensitive name, then numeric id (stable). This is browse ordering, not search tiering.
- A page beyond the last currently renders 0 rows with "Page N of M" where N > M and a Previous link to N−1 (WHITE-1). This is the one pagination acceptance gap.

### 3.4 Semantics rule (must be stated in UI copy or docs)

Each filter is an exact SQL predicate on the layer column. **NULL values are excluded by that single-value filter but included in the unfiltered index.** A level band excludes rows with NULL level (3 quests today); a side/zone filter excludes NULL side/zone (297/507 quests today). "0 results" therefore means "no row satisfies this predicate", not "no such records exist". This is the honest contract; it should be in the filter row's help text or the brief/card, not left implicit.

### 3.5 Domain gaps (residual, open)

| Gap | Current behavior | Measured impact | Ticket |
|---|---|---|---|
| Negative or out-of-domain `level_min`/`level_max` | Accepted as any integer; negative min drops NULL-level rows; 999 returns 0 | `/quests?level_min=-5` → 6,359 vs 6,362 | YELLOW-1 |
| Page beyond last | 0 rows, "Page 9999 of 128", Previous to 9998 | Any deep/padded link | WHITE-1 |
| Unnamed/negative zones | Renders "Zone <id>" (28 negative IDs today, e.g. "Zone -369") | 28 of 154 zone options | WHITE-2 |
| `slot=0` | Offered as "Slot 0"; exact match on `InventoryType` 0 | 12,710 items (39.6% of the index) | owner decision |
| Quest levels above the 60 cap | Not clamped; 61/62/65 included and filterable | 5 quests (61: 3, 62: 1, 65: 1) | owner decision / data note |
| No NULL/unknown option | NULL side/zone/level reachable only unfiltered | 297 side, 507 zone, 3 level | owner decision |

Recommended canonical rules for the residual cards (decisions, not implementation): level domain 0–60 (cap) vs 0–65 (data max) vs 400 above; clamp page to the last page (or 404) and never print N > M; placeholder "Unknown zone (ID n)" for unnamed zones; label Slot 0 "Unassigned (0)" or hide it with documentation; add explicit NULL options only if the owner wants them filterable.

---

## 4. Ranking impact analysis (the CRITICAL convention)

### 4.1 Browse path: no ranking code is involved

`_browse_page` does not call `merge_search_rows`, `fts.search`, or `_search_rows`. A filter changes `WHERE`, `COUNT`, and `LIMIT/OFFSET`; ordering stays "blank name last, name, id". Therefore browse filters cannot crowd, reorder, or demote search tiers, and they cannot be affected by the per-kind cap. The only way a browse filter could touch ranking is if the same parameter were honored on the search route — today it is not (§4.3).

### 4.2 Search path: the invariant and where it lives

- `server._search_rows` (1443) builds per-kind candidates in SQL with `ORDER BY (ID = text) DESC, (lower(name) = lower(query)) DESC, name LIKE prefix DESC, id ASC` and `LIMIT ?` at `limit`: item 1467, spell 1484 (LIMIT 1472/1489), item-set 1420/1400, world candidates 1211 (`_world_candidates`, 1185). This is the cap-before-merge requirement: each kind may contribute at most `limit` rows, and the best tier must be inside that cap.
- `search_merge.merge_search_rows` (38–147) scores, dedupes by `(kind, id)`, fair-shares `max(1, limit // n)` per kind (127), fills remaining slots in global rank order, re-sorts by `_rank` (exact-ID first, then kind order, then tier desc, deprecated demotion, id), and caps at `limit` (146–147).
- The FTS sidecar (`fts.search`, 121–147) selects candidates by FTS `rank` and only tiers via `merge_search_rows`. Its own comment (132–139) records why it does not re-tier the FTS pool: that would change sidecar query cost, and the final ordering is identical through merge. It cannot take a WHERE filter today.
- Test pin: `toolkit/tests/test_search_rank.py:139` — ten lower-ID `Firebolt NN` items plus high-ID exact `Bolt` (999); `_search_rows(conn, "bolt", 4)` must return 999 first and exactly 4 rows. If someone moves the cap after a filter or drops the SQL tier ORDER BY, this test fails.

**Rule for any future filtered search:** the filter must be in the same per-kind SELECT, before `ORDER BY`/`LIMIT`, so the cap applies to the filtered candidate set; the tier ORDER BY must be preserved; `merge_search_rows` stays unchanged. Filtering after `LIMIT` or after merge would let lower-tier rows consume the cap and would make totals/paging wrong. For FTS, either add a filter-aware query (schema/work plus measurement) or fall back to the LIKE path with the filter, documenting the rank-vs-tier difference; never post-filter a capped FTS page.

Concrete failure mode this prevents: `/search?q=bolt&slot=21` implemented as `fts.search("bolt", 20)` then filtering those 20 rows could hide an exact-slot match outside the top 20 and undercount the total; the cap must apply to the filtered candidate set, not to the unfiltered one.

### 4.3 Today: search ignores filters

`/api/v1/search` exposes only `q` and `limit` (OpenAPI, 14 paths; no browse filter params). `/search?q=ring` and `/search?q=ring&zone=1&side=1&quality=2&slot=21` return byte-identical HTML (verified 2026-12-23). The browse params are not read on the search route.

Consequence: **no ranking impact, no ask-eval impact, no cap-behavior change today.** Browse pagination uses its own `page_size` max 100; search uses `MAX_RESULTS` 20. They are different code paths with different caps; do not cross-apply one to the other.

---

## 5. Eval impact

- Ask-eval files in `toolkit/validation/`: `ask-eval-02.csv` (93 rows), `ask-eval-03.csv` (9), `ask-eval-04.csv` (14), `ask-eval-05.csv` (31) — 147 rows total. The house "90-row eval" is the canonical set the notthott skill refers to. **No rows are added by this brief**: `/search` ignores filter params and the ask engine does not read browse filters, so no existing expectation is affected. Do not loosen any expectation (house rule).
- If a future card adds filters to `/search` or `/ask`, add rows to the canonical eval — one per filter axis, one NULL/case case, one multi-filter AND, one invalid-param case — with expected counts from the pinned DB, not from rendered HTML, and re-run the full eval plus `test_search_rank.py`. Keep a separate browse parity check (HTML count vs SQL); it is a browse concern, not an ask Q/A row, and mixing it into the ask eval would conflate "the answer is right" with "the page count is right".
- Today there is no ask row for a browse filter because there is no ask behavior to pin. A row that only asserts a URL redirect would test routing, not the deterministic answer.

---

## 6. Acceptance criteria

Checkable statements; "current" is the 2026-12-23 measurement.

- **AC-1 Filter parity.** For every live filter combination on a build pin, the page's result count equals `COUNT(*)` on the same DB with the same predicate, including NULL semantics. Current: **20/20**. Re-run after any change; a mismatch is a defect, not an accepted difference.
- **AC-2 Invalid input.** Non-integer, unknown select value, `level_min > level_max`, `page < 1`, and `page_size` outside 1–100 all return 400 "Invalid filters" with a Clear link; none returns 500. Current: **9/9**.
- **AC-3 JS-off/SSR.** Filtering, paginating, and clearing work with a plain GET form and no JavaScript; filter state is in the URL; reload/share reproduces the same page and count. Current: form is `method="get"`; tests pin parity and pagination; share-reproduce is manual but straightforward.
- **AC-4 Pagination.** `page_size` 1–100, default 50; hrefs preserve filters; pager suppressed at ≤1 page; a page beyond the last is clamped to the last page (or 404) and never prints "Page N of M" with N > M. Current: 3 of 4 pass; page-beyond-last is **open (WHITE-1)**.
- **AC-5 Shareability.** `/quests?zone=1&side=1&level_min=10&level_max=30` reloads to the same 22 rows/count. Current: verified by construction and by the matrix; an automated reload assertion is recommended in the residual card.
- **AC-6 No raw enums.** Every control renders a label; unnamed zones use a documented placeholder rather than a bare enum as the only label. Current: quality/slot/class/side are labelled; 28 zones render "Zone <id>" — **open (WHITE-2)**.
- **AC-7 Record hrefs.** Every item/quest/npc/object link on a filtered page answers 200. Current: pinned on synthetic fixtures; spot-checked live.
- **AC-8 Ranking neutral.** `/search` and `/api/v1/search` output is unchanged by browse filter params (byte-identical today); if search filters are added, `test_search_rank.py` and the full eval must pass and the cap-before-merge path must be exercised. Current: pass / not applicable.
- **AC-9 A11y/detector.** Controls are real labels/selects/number inputs, keyboard reachable; `impeccable detect` clean at 1440×900 and 390×844 (P0.2 baseline: clean at 1440 except known advisories; the 390 footer `body-text-viewport-edge` is a separate known issue). Current: P0.2 baseline.
- **AC-10 Provenance.** Any brief/card/QA citing these counts names build `1.60.1.71542`, hotfix state, export timestamp, and the DB; "0 results" is never presented as "no records exist" without the NULL/domain explanation. Current: this doc.

---

## 7. Recommended card split (no cards created)

| Card | Scope | Size | Why now | Gate |
|---|---|---|---|---|
| **F1 — YELLOW-1 level domain** | Bound `level_min`/`level_max` (or 400) to an owner-decided domain; decide 0–60 vs 0–65; test negative, above-max, and NULL semantics; update §3.5 copy | S | Fixes a live 6,359/6,362 semantic and the P0.2 YELLOW | own QA round |
| **F2 — WHITE-1 page clamp** | Clamp `page` to the last page (or 404) and fix "Page N of M" when N > M; test `page=9999` and the last page | S | Broken deep links; one-file | own QA round |
| **F3 — WHITE-2 zone placeholders** | Label unnamed/negative zones "Unknown zone (ID n)"; no data change; test that filtering by the raw ID still works and the label is not a bare enum | S | 28 of 154 zone options; honesty | own QA round |
| **F4 — Slot 0 decision** | If "not a slot": hide from the control and document the 12,710 unassigned items; if kept: label "Unassigned (0)" and keep the exact-match semantics | S | 39.6% of the index sits in a non-equipment bucket | owner decision + QA |
| **F5 — API parity (optional)** | `GET /api/v1/quests` and `/api/v1/items` with the same filters, OpenAPI params, same predicates/400s; parity test | M | Only if the owner wants API-addressable filters; today OpenAPI has none | own QA round |
| **F6 — stat filters (separate, data-blocked)** | Not this brief. Needs enum IDs + a scaling formula; FEATURES records 8,573 items with a non-zero `StatPercentEditor_0` and no verified formula | S–M after data card | Data, not UI, is the blocker | data card, then QA |

Recommended sequencing: F1–F4 are independent and small; they can ship in one PR if the owner prefers, but each needs its own QA round under the PLAN §18 feedback loop (fix → land/deploy → QA N+1 → triage). F5 only if API parity is wanted. F6 belongs after the stat data card. The stated targets themselves need no card.

Status (2026-12-23): F1–F4 + D5 shipped as one batch (commit 489f09d, PR #88, squash
79cb2d5; deployed 61e8f3c at QA time). **QA-UX-ROUND-23: PASS** — all ruled semantics
verified live (level band 0–60 with clamp 1,797 census parity; page-beyond-last 404;
28 `Unknown zone (ID n)` labels, filter-by-ID intact; slot 0 "Non-equippable" 12,710;
NULL unknown options 297/507/3 count parity; JS-off parity; no API/OpenAPI change;
detector CLEAN 8/8). One RED (low): **QA23-RED-1** — the Quest level select renders two
`value="unknown"` options (`_select` appends the sentinel that the `level_unknown` call
already passes in `options`); adjudicated 2026-12-23 as fix-in-code. F5 (API parity) shipped
separately: landed `ab674db` (PR #97), **QA-UX-ROUND-27: PASS** — API filter parity verified
live on deployed `ab674db` (quest level 0–60 bounds, unknown-value 400s, NULL sentinels,
slot=0, beyond-last 404, HTML/API 400 semantics identical via shared parser; set parity exact
on 3 combos; regenerated openapi.json byte-equals live with every param + 200/400/404/503;
672 tests OK; detector 0 findings). One YELLOW-low adjudicated 2026-12-23 as
**accepted-with-note** (not cut): unknown filter param NAMES are silently ignored on both
surfaces (`?item_level_min=-5` → 200 unfiltered, `filters: {}` honestly empty) —
parity-consistent footgun; a future API card may 400 `unknown_filter`, OpenAPI may document
the ignore behavior. Ladder F1–F5 closed 2026-12-23; F6 stat filters remains data-blocked
(separate data card required).

---

## 8. Out of scope

- Implementing any code, editing other docs, or changing landed P0.2 behavior without an owner ruling.
- Stat filters, search-result filter chips, API parity (unless F5), item sets/dungeons, bulk export, asset packs, and any world-layer text fixtures.
- Re-arguing owner risk decisions, editing historical QA/validation reports, or changing the 90-row eval expectations.

## 9. Open decisions (owner must rule)

1. **D1 — level domain:** 0–60 (documented cap) vs 0–65 (data max, 5 quests) vs 400 above. Determines F1.
2. **D2 — page beyond last:** clamp to last page vs 404 vs keep. Determines F2.
3. **D3 — unnamed/negative zones:** "Unknown zone (ID n)" vs hide vs raw. Determines F3.
4. **D4 — Slot 0:** keep as "Unassigned (0)" vs hide; affects 12,710 items.
5. **D5 — NULL options:** add explicit "unknown side/zone/level" controls, or keep the documented exclusion (NULL only reachable unfiltered).
6. **D6 — API parity:** yes (F5) or HTML-only.
7. **D7 — stat filters:** out of scope here; separate data-blocked card (F6).

## 10. Evidence appendix

- Live server: `127.0.0.1:8123`, built from the pinned DBs, banner reports build `1.60.1.71542`, BuildConfig `8974db196b2e67b4609f41ce1a88f552`, hotfix state applied (`5408a3ff9afa…`), code `8d62a2e`.
- Matrix SQL predicates (same DBs, read-only): quests — `COUNT(*) FROM quests` plus `WHERE zone=?`, `side=?`, `level BETWEEN ? AND ?`; items — `COUNT(*) FROM Item` plus `JOIN ItemSparse s ON s.ID=i.ID` for quality/level and direct `Item` columns for slot/class; npcs/objects — Oracle `npcs`/`objects` with the same zone/COALESCE predicates.
- Tests: `cd /home/ian/projects/notthott && python3 -m pytest toolkit/tests/test_browse_indexes.py toolkit/tests/test_search_rank.py -q` → 25 passed, 30 subtests (at `cf81599`).
- Ranking refs: `server.py:1185` (`_world_candidates`), `1400`/`1420` (item-set candidates + ORDER BY), `1443` (`_search_rows`), `1467`/`1484` (ORDER BY) + `1472`/`1489` (LIMIT); `search_merge.py:112` (`_rank`), `127` (fair share), `146–147` (re-sort/cap); `fts.py:121–147` (FTS candidates + merge); `test_search_rank.py:139`.
- Docs refs: `PLAN.md` §18 (wedge C), `UX-BEAT-PLAN.md` P0.2 (done + YELLOW-1/WHITE-1/WHITE-2), `FEATURES.md` §4 row 342 (filters live; stats wait), `server.py:3377/3526/3564/3594/3602/4938–4996`.
- No data was modified; the pinned DBs were opened read-only. No Blizzard data or bulk export was committed.