QA ROUND 65 — closure QA on #302 objective-null fix & build-diff pagination + §4 sign-off
deployed_sha   041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874
target_sha     041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874
manifest_code  041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH

# QA-UX-ROUND-65 — closure verification on deployed `0417051` (PR #303)

**Overall verdict: GREEN — 0 confirmed REDs.**
- **GitHub issue #302: confirmed resolved** (`state: CLOSED`, `closedAt: 2026-12-26T14:32:04Z`, verified via `gh issue view 302` on exact deployed `0417051…`). No new GitHub issue filed.
- **QA-64 pagination YELLOW: confirmed resolved** on live server at exact deployed SHA.
- **§4 sign-off:** all **29** rows reviewed on `0417051…`; **0 verdict cells changed relative to QA-64's signed-off JSON** (`FEATURES-SECTION4-EDITS-QA64.json`), so `Build changelog` carries `**exists (live); parity needed on breadth**` relative to `origin/main` `FEATURES.md` (which still shows `**parity needed / exists (tool)**` pending the orchestrator's doc-sync PR), and the other 28 rows keep their QA-64 / `origin/main` values. `Quest lookup + detail` stays `**exists (live); parity needed**` and `Quest guides + checklist` stays `**parity needed**` — checklist is still absent on Go, the QuestieDB-null objective-text gap and ForeverDB guide-prose breadth gap are still open, so neither row is inflated.

## Gate checks (OPEN, MID-RUN, CLOSE — all MATCH)

Target = `041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874` (`0417051 Fix #302 objective null labels and build-diff out-of-range pagination captions (#303)` on base `6869474a…`).

| Gate | Time (UTC) | `check-sha.sh` verdict | `/home/ian/notthott-serve/deploy.commit` | Public `/api/v1/manifest` `code.sha` | Local `127.0.0.1:8123` `code.sha` |
|---|---|---|---|---|---|
| OPEN | start of run | `MATCH` (exit 0) | `0417051…874` (exact) | `0417051…874` | `0417051…874` |
| MID-RUN | during scripts/sweep | `MATCH` | `0417051…874` | `0417051…874` | `0417051…874` |
| CLOSE | `2026-12-26T14:39:30Z` | `MATCH` (exit 0) | `041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874` | `041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874` | `041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874` |

All three `check-sha.sh` header blocks printed identically:
```
deployed_sha   041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874
target_sha     041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874
manifest_code  041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance from live `/api/v1/manifest`: `build.version` `1.60.1.71619`, `build.build_key` `2544a6cbf19971cf97258bcc87b3285c` (`build.source: statement-model`, `locale: enUS`), `export.statement_count` `713,466`, `export.exported_at` not exposed (key absent), `hotfix.dbcache_sha256` `null` (`hotfix.status: not_recorded`), `release.id` `v2026.12.3`, `release.matches_served` `true` (under `release` key, verified `True` on both public and loopback). Owner PR #279 untouched; production traffic GET-only throughout (no non-GET ever issued to prod or loopback).

## 1. #302 independent SQL re-attack (read-only `psql` SELECT only)

Connection: `psql -X -At "dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql"` (SELECTs only). Code check (`head/internal/oracle2/schema.sql` lines 54–64): one winning row per `(kind, entity_id, property)` is selected by `row_number() OVER (PARTITION BY kind, entity_id, property ORDER BY rank DESC, guid ASC)` `= 1`, exposed as view **`v_field_provenance`**.

### SQL winning-set size and cross-checks
- **Exact N = 508 quests** having any dict-shaped `typed_objectives` element with `count` JSON `null`, `target` JSON `null`, `kind IN ('unidentified','event')`, or numeric `count <= 0`:
  - Winning-layer set (`v_field_provenance`): **N = 508**.
  - Raw `statements` set (any layer with such an element): **N = 508**, and the **508 quest IDs are set-identical** (`win_ids == raw_ids` = `true`).
  - Raw `statements` vs `v_field_provenance` cross-check on a random 40-quest sample (seed 302): every quest's raw `statements` row in the winning `layer` had `value_json` equal to `v_field_provenance.value_json` — **0 mismatches**.

### Full 508-quest live API sweep (`http://127.0.0.1:8123/api/v1/quests/{id}`, 8 concurrent GET workers)
- HTTP **200 on 508/508**.
- Served `fields.typed_objectives` == raw SQL winning `value_json` on **508/508** (raw typed_objectives untouched — exact).
- Expected retained slice computed **independently from SQL `value_json`** (`kind` in `{item, kill, talk, object, npc}` and `target` an integer `> 0`) and **also from served `fields.typed_objectives`**: served `fields.steps.objectives` length matched both expected lists on **508/508**.
- Exact SQL `count` null parity (`None` ↔ JSON `null`, integer ↔ integer, never coerced to `0`) verified on **305 retained objective pairs** across the sweep (many of the 508 quests contain only event/unidentified/null-target rows whose filtered `objectives` list is legitimately `[]`): **0 parity violations**.
- Per-bullet assertions — **0 violations across the entire sweep**:
  - Digit-anchored zero regex `(?<!\d)0\s*×`: **0** matches.
  - `target #0` / `#0` zero-target and `target #-` negative-target labels: **0** matches.
  - Negative-count labels `-\d+\s*×`: **0** matches.
  - `kind` outside `{item, kill, talk, object, npc}`: **0**; non-integer or `target <= 0`: **0**.
  - Exact byte-level label formula (`{verb} {count} × {namePart}` when `count != null && count > 0`, else unquantified `{verb} {namePart}` with `namePart` = `[target_name]` or kind fallback): **305/305 matched, 0 mismatches**.
- **JSON sweep result: 508/508 quests full pass; 0 JSON violations; 0 `count` coercion violations.**

### HTML spot-check (37 sweep quests + 3 positive-regression pages = 40 quest pages parsed via `HTMLParser`)
- Spot-checked **37** sweep-pool pages: required `/quests/1099`, `/1249`, `/1144`, `/1086`, `/1265`, `/1036`, `/6421` plus 30 random from the 508 pool (seed `6502`): `219, 435, 954, 1270, 1273, 1640, 2480, 2969, 3625, 4245, 4265, 8024, 8025, 8356, 8447, 8911, 8916, 78270, 92812, 93122, 94489, 94927, 96056, 96476, 96917, 97903, 97915, 97922, 97941, 99194`.
- `<li data-objective-item>` elements parsed across the 37 spot-check pages: **20**; `data-label` list == JSON `[o['label'] for o in objectives]` (order and count exact) on **37/37** pages; concatenated visible `<li>` text == label on **37/37** pages; 0 zero/negative regex hits on HTML labels; **0 HTML violations**.
- Linked-label checks: 18 unique objective links found in spot-check; every link text is bracketed `[Name]`; **0** `/items/` links on `kill`/`object` (or `talk`/`npc`), `item` links under `/items/`, `object` links under `/objects/`; **18/18** sampled hrefs GET HTTP **200**.
- Empty-`objectives` pages: `<ol><li data-step="objectives">` non-blank on all checked empty cases (carries `data-step-obj-text` or explicit `not recorded in held layers` note), **0** blank-objective-step violations.

### Named cases (all pass)
| Quest | Measured JSON `objectives` labels / `count` | Result |
|---|---|---|
| `/quests/1099` | `["Collect [Goblin Race Ticket]"]`, `count` `[null]` | PASS |
| `/quests/1249` | `["Kill [Tapoke \"Slim\" Jahn]"]`, `count` `[null]` | PASS |
| `/quests/1144` | `objectives == []`; `<li data-step="objectives">` text = `"Objectives Escort Willix the Importer out of Razorfen Kraul."` (`data-step-obj-text` non-blank) | PASS |
| `/quests/6421` | `["Collect 10 × [Resonite Crystal]"]`, `count` `[10]` (digit-anchored `(?<!\d)0\s*×` does NOT false-positive on `10 ×`) | PASS |

### Positive-label regression + scalar parity
- `/quests/46`: `["Collect 8 × [Torn Murloc Fin]"]`, `count` `[8]` — exact.
- `/quests/5` and `/quests/65`: have **no `typed_objectives` statement at all** in `v_field_provenance` (verified in SQL), so `objectives` is legitimately `[]` and Objective step carries `objective_text` (`"Speak with Chef Grual."` and `"Gryan Stoutmantle wants you to talk to Wiley in Lakeshire."`); 0 malformed labels.
- Additional positive-label sweep on **150** SQL quests with `count > 1` (`ORDER BY entity_id::int LIMIT 150`): **150/150** quests passed, **226** positive-count bullets checked — every one exact `{verb} {count} × [...]` format with matching positive integer `count`, 0 mismatches.
- Pre-existing scalars `title`, `level`, `objective_text` on `/quests/46`, `/quests/5`, `/quests/65`: JSON `fields` == SQL `v_field_provenance.value_json` **9/9**, and HTML `<tr data-field="…">` first `<td>` == JSON value **9/9**.

### OpenAPI (`/api/v1/openapi.json`)
- HTTP 200, OpenAPI version `3.1.0`, `paths` count = **30**.
- `steps.objectives` `count` schema at `/components/schemas/QuestRecord/allOf[1]/properties/fields/properties/steps/properties/objectives/items/properties/count` = **`{"type": ["integer", "null"]}`** — null explicitly allowed.

## 2. Pagination YELLOW re-attack on live server

Probed on `http://127.0.0.1:8123` (same `0417051` binary as public, public HTML spot checks also 200):

| URL | HTTP | `Showing start–end` matches / inverted (`start > end`) | Captions measured | `Back to page 1` |
|---|---|---|---|---|
| `/diff?mode=build&table=SpellEffect&page=2` | 200 | 0 matches / **0 inverted** | `Showing 0 of 44 added`, `Showing 0 of 0 removed`, `Showing 25 of 82 modified rows (first 25 shown)` | present (2 anchors) |
| `/diff?mode=build&table=SpellEffect&page=999` | 200 | 0 matches / **0 inverted** | `Showing 0 of 44 added`, `Showing 0 of 0 removed`, `Showing 25 of 82 modified rows (first 25 shown)` | present |
| `/diff?mode=build&table=ItemSparse&page=2` | 200 | 0 matches / **0 inverted** | `Showing 0 of 5 added`, `Showing 0 of 0 removed`, `Showing 4 of 4 modified rows (first 25 shown)` | present |
| `/diff?mode=build&table=ItemSparse&page=999` (extra) | 200 | 0 / **0 inverted** | `Showing 0 of 5 added`, etc. | present |
| `/diff?mode=build&table=Spell&page=999` (extra) | 200 | 0 / **0 inverted** | `Showing 0 of 9 added`, `Showing 0 of 0 removed`, `Showing 0 of 0 modified rows…` | present |
| `/diff?mode=build&table=SpellEffect&page=3` (extra) | 200 | 0 / **0 inverted** | `Showing 0 of 44 added`, etc. | present |

- Body-wide regex `Showing\s+(\d+)–(\d+)` checked for every match `start <= end`: **0 inverted `start–end` anywhere in any tested body** (added AND removed captions included; `45–44`/`6–5` class eliminated). Out-of-range positive pages render `Showing 0 of <total>` for added and removed.
- `Back to page 1` href = `/diff?mode=build&page=1&table=SpellEffect` (and `...&table=ItemSparse`): parsed via `urllib.parse.urlparse` + `urllib.parse.parse_qs` → **`query['page'] == ['1']`** on all anchors (sorted `url.Values.Encode()` order puts `page` between `mode` and `table` — query parsing, not raw substring order, used).
- GET of `Back to page 1` href: HTTP **200** and renders page 1 items — SpellEffect page 1 shows `Showing 44 of 44 added` with **44** `<li>SpellEffect ID …</li>` items; ItemSparse page 1 shows `Showing 5 of 5 added` with all 5 `<li>ItemSparse ID … — Name</li>` items (`14867`, `278917`, `278973`, `278987`, `286014`).
- Invalid pages (Option B ruling): `page=0`, `page=-1`, `page=-3`, `page=abc` all return **HTTP 400** with **no** `Traceback`/`panic:`/`goroutine` stack trace.
- Default `/diff?mode=build` summary table vs `format=json`: **9 tables seen, 54/54** summary values (`rows_a`, `rows_b`, `net_delta`, `added`, `removed`, `modified` across all 9 tables) match **exactly (54/54, 0 mismatches)**.

## 3. Gates, regression scripts, Method M, UX

### Go build & tests (fresh detached worktree at exact `0417051…`)
- Worktree `/tmp/wt-qa65-0417051` created detached at `041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874` and **removed** (`git worktree remove --force`; 0 leftover worktree entries/dirs).
- `cd head && go build ./...`: **rc 0**.
- `go test -count=1 ./...`: **37 packages `ok`, 0 `FAIL` lines** (all packages with tests ok).
- `go test -count=1 ./internal/surfaces/apiv1/...`: **PASS** (`ok github.com/ianweedlun/notthott/head/internal/surfaces/apiv1 0.050s`).
- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: **Ran 9 tests, OK — 9/9 pass**.

### 9 native verify scripts (from worktree against `http://127.0.0.1:8123`)
GET-only verified by source inspection before running: every script's HTTP client calls are `urllib.request.urlopen(base + path, timeout=…)` with **no** `data=` body and **no** `method=` override (pure GET).

| Script | Exit code | PASS | FAIL |
|---|---:|---:|---:|
| `verify_build_changelog.sh` | 0 | 13 | 0 |
| `verify_quest_chain_steps.sh` | 0 | 51 | 0 |
| `verify_coverage_maps_truth.sh` | 0 | 7 | 0 |
| `verify_coverage_icons_truth.sh` | 0 | 3 | 0 |
| `verify_record_maps_and_fields.sh` | 0 | 11 | 0 |
| `verify_item_spell_source_maps.sh` | 0 | 7 | 0 |
| `verify_record_api_section_parity.sh` | 0 | 9 | 0 |
| `verify_caption_copy_298.sh` | 0 | 2 | 0 |
| `verify_ask_map_accuracy.sh` | 0 | 21 | 0 |
| **Total (9 scripts)** | **all 0** | **124** | **0** |

Matches expected >= 124 PASS / 0 FAIL (legacy `verify_ask_wave2.sh` not run).

### `/coverage` map & icon cells, release pins, manifest (verified on BOTH loopback and public)
- Expected 6 `media_map` cells (`item`, `spell`, `npc`, `object`, `quest`, `dungeon` `.media_map`): **all 6 `data-status="ok"`**.
- Icon cells (`item.media_icon`, `spell.media_icon`, `item_set.media_icon`): **all 3 `data-status="ok"`**.
- All 10 `.media_map` cells: 7 `ok` (the 7th is `zone.media_map`) + 3 `n-a` (`by_design`), 0 unexpected statuses.
- `/data-releases/v2026.12.3`: `data-status="match"` count = **7/7**.
- `/api/v1/manifest` `release.matches_served` = **`true`** on both localhost and public.

### Method M density budget (public base)
Command run from exact-SHA worktree: `python3 toolkit/scripts/density_budget.py --base https://notthott.weedlun.me --budget toolkit/density-budget.json` → **exit code 0**, **13/13 budgeted rows `status: ok`**, 0 breaches:

| Route | Reading words | Labels | `max_reading` | Status |
|---|---:|---:|---:|---|
| `/models/coverage` | 324 | 0 | 1500 | ok |
| `/zones/44` | 475 | 16 | 800 | ok |
| `/quests/5` | 292 | 0 | 487 | ok |
| `/npcs/2671` | 247 | 0 | 295 | ok |
| `/items/19019` | 296 | 0 | 440 | ok |
| `/items/733` | 240 | 0 | 397 | ok |
| `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F` | 139 | 0 | 158 | ok |
| `/ask?q=what+level+should+I+be+for+Uldaman%3F` | 164 | 0 | 164 | ok |
| `/` | 199 | 0 | 235 | ok |
| `/vendors/66` | 264 | 0 | 665 | ok |
| `/trainers/542` | 160 | 0 | 219 | ok |
| `/diff` | 242 | 0 | 800 | ok |
| `/data-releases` | 165 | 0 | 800 | ok |

### Chromium viewports (public `https://notthott.weedlun.me`)
Chrome for Testing (`/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome`) driven directly over CDP (Node 24 native `WebSocket`), fresh isolated `--user-data-dir`, `Emulation.setDeviceMetricsOverride` with `mobile: false` applied before AND re-applied after every navigation:

| Route | Viewport | `innerWidth` | `scrollWidth` | `scrollWidth <= innerWidth + 2` |
|---|---:|---:|---:|---|
| `/quests/1099` | 1440x900 | 1440 | 1425 | **PASS** |
| `/quests/1144` | 1440x900 | 1440 | 1425 | **PASS** |
| `/diff?mode=build&table=SpellEffect&page=2` | 1440x900 | 1440 | 1425 | **PASS** |
| `/quests/1099` | 390x844 | 390 | 375 | **PASS** |
| `/quests/1144` | 390x844 | 390 | 375 | **PASS** |
| `/diff?mode=build&table=SpellEffect&page=2` | 390x844 | 390 | 375 | **PASS** |

- 6/6 viewport checks pass; 0 runtime JS exceptions. Cleanup verified: `Browser.close` + process kill + `rmSync` of profile — **0** matching chrome processes and **0** `/tmp/qa65-chrome-*` directories remaining.

### Impeccable detector (`4.13.20`) on `/quests/1099`
Binary `/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable`, `TMPDIR=/tmp/imp-tmp impeccable detect https://notthott.weedlun.me/quests/1099 --json --viewport …`:
- `1440x900`: exit 0, **0 findings**.
- `390x844`: exit 0, **1 advisory-only finding** — `straggler` (`advisory: true`, severity `advisory`) on `p.disclaimer.leading-relaxed` (`"countries."` alone on last of 5 lines) — the pre-existing global footer, unrelated to the #302 Steps copy. **Triage: WHITE / cosmetic advisory; 0 non-advisory findings.**

## 4. §4 feature-parity sign-off on exact deployed `041705197689ed0b69b0d964111d47f2529fc2f9e54dc7d2aec5f41e31c64874`

Reviewed all 29 §4 rows against live evidence on this SHA. Only difference from `origin/main` `FEATURES.md` cells is `Build changelog`, which keeps QA-64's signed-off `**exists (live); parity needed on breadth**` (live `/diff?mode=build` 9-table build-to-build surface verified 13/13 script PASS + 54/54 summary parity + clean pagination; ForeverDB compares 25 builds vs our 2 pinned builds so breadth qualifier remains honest).

Explicit non-inflation calls requested by card:
- `Quest lookup + detail` → `**exists (live); parity needed**` (unchanged). #302's fabricated null labels are fixed and steps/chain are clean, but `origin/main` backing's guide-step/objective-text depth gap still stands. Measured SQL on this build: 6,362 quests with a `title` statement and 5,430 with a non-empty winning `objective_text` (the specific QuestieDB-null subset cited in `FEATURES.md` is 648 QuestieDB-null objective texts; not re-estimated downward here because #302 did not touch source objective_text coverage).
- `Quest guides + checklist` → `**parity needed**` (unchanged). Verified on live Go `/quests/65`: no `checklist` string and 0 `<input type="checkbox">` — browser checklist is still not on Go, and ForeverDB guide prose breadth is still ahead.
- Skip rows untouched: **6** pure `**skip**` rows (`Accounts / social / community`, `Companion addon`, `DPS sim / logs / replay / rankings`, `Armory / live / journal`, `LFG / guild tools / recruit`, `News / guides / blue tracker`) and `Pets / mounts / events / titles / consumables` `**wait-for-data / skip**` unchanged.

All 29 verdict strings returned in `FEATURES-SECTION4-EDITS-QA65.json` (bold `**…**` format, no `|` characters, no `QA-XX` strings, exact 29 keys validated `len == 29` and round-trip re-read from disk). `FEATURES.md` itself not edited by QA.

## Deliverables & disposition
- Report: `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA-UX-ROUND-65-fdb-fix302.md`
- §4 edits JSON: `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA65.json`
- Player-voice summary: Clean closure. #302's phantom `0 ×` / `#0` labels are dead at the SQL source across all 508 affected quests — including `10 ×` surviving intact where 10 is real — and the build-diff pager now says `Showing 0 of 44 added` with a working `Back to page 1` link instead of printing upside-down ranges. Nothing here needs another ticket. Ship the doc sync, leave the breadth gaps labelled.
