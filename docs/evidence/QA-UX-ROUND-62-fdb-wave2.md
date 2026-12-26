# QA-UX-ROUND-62 — Re-attack #293/#294, record-API parity & §4 parity sign-offs on deployed `23d3d6fc`

- **Round / wave:** QA-UX-ROUND-62 on wave `fdb-wave-2` (PR #295 — closes #293 and #294, adds record-API section-parity `fields` arrays).
- **Target SHA (full 64-hex):** `23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb`
- **Previous round:** QA-UX-ROUND-61 on SHA `30c729ee8a64d66c9a63c18aceb670993246c24c3bcd1cc4ba333a7525faa4ff` (report `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA-UX-ROUND-61-fdb-wave1.md`).
- **Overall verdict: GREEN** — pin gate MATCH at open and close; #293 **RESOLVED**; #294 **RESOLVED**; all new record-API `fields` arrays match HTML **and** PostgreSQL SQL ground truth with **0 value/provenance contradictions**; **0 unresolved live-site RED defects** found on tested surfaces; **0 new child bug issues filed** (#293 and #294 are already CLOSED on GitHub and independently re-verified closed by us). Every stale §4 backing sentence on the rows we sign PASS is supplied with an exact truthful replacement string in `FEATURES-SECTION4-EDITS-QA62.json` (docs-only edit for orchestrator; no product redeploy required per FEATURES.md rule).
- **Read-only production discipline:** HTTP GET (and HEAD probes) only — **zero POSTs** on production; PostgreSQL SELECT-only via `psql 'dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql' -X -At`; `/home/ian/projects/notthott` never modified. Reference worktree `/tmp/qa62-ref-1592314` was created detached at target SHA and removed cleanly at close. Headless Chromium (`/home/ian/.hermes/tools/chromium-1254/chrome-linux64/chrome`) ran with its own `--user-data-dir` and debug port `19362` (`mobile:false`), killed and profile directory removed at end.

---

## 0. Deploy-SHA pin gate & build/export identity (mandatory header)

**Site / target facts (verified live):**
- `deploy.commit` (`/home/ian/notthott-serve/deploy.commit`): `23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb`
- `https://notthott.weedlun.me/api/v1/manifest` `code.sha`: `23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb` (`code.source: "env"`, `code.short: "23d3d6f"`)
- Site build / data build: `1.60.1.71619` (`build_key` `2544a6cbf19971cf97258bcc87b3285c`, locale `enUS`, source `statement-model`)
- Manifest export / release pin: `export.statement_count` = **713,466**; `release` = `{"id":"v2026.12.3","created_at":"2026-12-24T21:30:00Z","matches_served":true,"policy":"live_vs_era"}` (release creation time `2026-12-24T21:30:00Z`; record JSON `exported_at` is `null` because the Go statement-model server reads the live PG snapshot rather than a timestamped per-request export file — reported honestly, not invented).
- `hotfix.status`: `not_recorded` (0 entries); server tool `notthott-head 0.6.2`.

**OPEN gate (`bash /home/ian/notthott-serve/check-sha.sh 23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb`, ~08:20 UTC start of run):**
```text
deployed_sha   23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb
target_sha     23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb
manifest_code  23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```
- `deploy.commit` == target and `/api/v1/manifest` `code.sha` == target confirmed independently at OPEN (and again mid-run at ~08:56 UTC — `verdict MATCH`).

**CLOSE gate:**
At close (`2026-12-26T08:57:21Z` UTC), after removing the reference worktree:
```text
deployed_sha   23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb
target_sha     23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb
manifest_code  23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```
- Close `deploy.commit` == `23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb` and close live `/api/v1/manifest` `code.sha` == `23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb` (both checked directly at `08:57:21Z` UTC). Zero deploy drift across the entire round.

---

## 1. Re-attack #293 (`/coverage` map cells) and #294 (390px table overflow)

### #293 — `/coverage` `media_map` truth: **RESOLVED** (issue #293 CLOSED on GitHub)

**1. Matrix `data-cell` attributes on live `GET https://notthott.weedlun.me/coverage` (HTTP 200):**

| Cell (`data-cell`) | `data-status` | `data-disposition` | Rendered text |
| --- | --- | --- | --- |
| `npc.media_map` | `ok` | `""` (empty) | `ok` |
| `object.media_map` | `ok` | `""` | `ok` |
| `quest.media_map` | `ok` | `""` | `ok` |
| `dungeon.media_map` | `ok` | `""` | `ok` |
| `zone.media_map` | `ok` | `""` | `ok` |
| `item.media_map` | `n-a` | `held_pending_slice` | `n/a · held` |
| `spell.media_map` | `n-a` | `held_pending_slice` | `n/a · held` |
| `item_set.media_map` / `faction.media_map` / `reputation.media_map` | `n-a` | `by_design` | `n/a · by design` |

**2. Detail rows (Reason AND Evidence) & evidence-count / unit cross-check:**
- `/coverage` renders detail Reason/Evidence rows **only for non-`ok` cells** (`Missing`, `Held — not yet surfaced`, and `N/A by design` tables, class `cov-nonok`). All four re-attacked cells (`npc`, `object`, `quest`, `dungeon` `media_map`) are `ok` and therefore have **no detail row on the page**, and none of their cell strings appears in any non-ok detail row (`verify_coverage_maps_truth.sh` C1/C2 assert `rtxt == ""` and `row_for(...) == ""`, confirmed by our own row scan).
- Live page contains **0** occurrences of `qualifying rows: 0` or `no qualifying map data` tied to npc/object; **0** `planned slice D1-6` (the D1-6 string does not exist anywhere in the detail text for quest); **0** `held: planned slice D1-5` / `planned slice D1-5` for dungeon.
- **Evidence numbers 7,766 and 4,811:** neither `7,766` nor `4,811` is printed on `/coverage` at all (so no unit-mislabelling claim exists on the live page to trigger a provenance-label RED). Independently measured via SQL against `public.statements`:
  - `kind='npc_spawn' AND property='points' AND layer='world:questie'`: `count(*)` = **7,766** statement rows and `count(DISTINCT entity_id)` = **7,766** (1 spawn statement per NPC).
  - `kind='object_spawn' AND property='points' AND layer='world:questie'`: `count(*)` = **4,811** statement rows and `count(DISTINCT entity_id)` = **4,811**.
  - Code check (`head/internal/surfaces/coverage/coverage.go` `buildMediaMapCell` on `23d3d6fc`): qualifying `ok` Evidence strings only populate `Cell.Evidence`, which the HTML template renders only in non-`ok` detail tables — so no hidden/stale number leaks via attributes either.
- Only held `media_map` detail rows rendered (both truthful about what is NOT built):
  - `item.media_map`: Reason `held: planned slice D1-7 (item source map)`; Evidence `2,776/32,104 items have a mapped drop/vendor source (8.6%; brief §3 D1-7)`.
  - `spell.media_map`: Reason `held: planned slice D1-3 (spell trainer map)`; Evidence `703 spells in 867 trainer services with positioned trainers (2.1% of served spells; brief §3 D1-3)`.

**3. `dungeon.media_map` exterior-entrance vs interior-floor distinction & `Media: map` legend verbatim:**
Legend row (`section[aria-label="Surface definitions"]`, `Media: map`):
> Map pins or map art on record pages; a cell is ok when the kind's map data is present. Covers zone maps, NPC/object world:questie spawn maps, quest giver/finisher maps, and dungeon Entrance maps on exterior zone art (interior dungeon floor maps are not yet surfaced and are not required for ok). Held for item (source map) and spell (trainer map). By design for item_set/faction/reputation (not geographic records).

This explicitly names live **Entrance maps on exterior zone art**, explicitly states **interior dungeon floor maps are not yet surfaced**, and lists held vs by-design cells consistently with every matrix cell on the page.
- Live record pages cross-check: `/npcs/1213` (1 `/map-art/*.png` image), `/quests/65` (2), `/dungeons/36` (1, Entrance map) — all HTTP 200 with real sidecar map art.
- **Held cells honesty:** `/items/2589` and `/spells/10` both return HTTP 200 with **0 `/map-art/` images and 0 `<svg>` elements** — honest `held`, no fake map claims.

**4. Verify scripts (from detached target-SHA worktree against `https://notthott.weedlun.me`):**
- `bash scripts/verify_coverage_maps_truth.sh https://notthott.weedlun.me` → **exit 0**, **7 PASS / 0 FAIL** lines.
- `bash scripts/verify_coverage_icons_truth.sh https://notthott.weedlun.me` → **exit 0**, **3 PASS / 0 FAIL** lines (icon cells `item`/`spell`/`item_set` remain `ok`).

### #294 — 390px horizontal table overflow: **RESOLVED** (issue #294 CLOSED on GitHub)

Independent headless Chromium CDP run (`/home/ian/.hermes/tools/chromium-1254/chrome-linux64/chrome`, own `--user-data-dir` `/tmp/qa62-chrome-*` and port `19362`, `Emulation.setDeviceMetricsOverride` with `mobile:false`, re-measured after navigation on live HTTPS URLs):

**Viewport 390×844:**
`window.innerWidth` = **390**, `document.documentElement.clientWidth` = **375** on all four URLs. Pass thresholds: `scrollWidth <= innerWidth + 2 (392)` and `<= clientWidth + 2 (377)`; after `w.scrollLeft = w.scrollWidth`, rightmost `<th>` `right <= innerWidth + 1 (391)`.

| Live URL | `documentElement.scrollWidth` | `clientWidth` | `scrollWidth` check | `.sources-tablewrap` computed `overflowX` | Rightmost `<th>` `right` after full scroll | `wrap.scrollWidth` / `clientWidth` | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `https://notthott.weedlun.me/vendors` | **375** (baseline failed at 411) | 375 | PASS (375 ≤ 377) | `auto` | **358.92** (≤ 391) | 395 / 343 | PASS |
| `https://notthott.weedlun.me/trainers` | **375** (baseline failed at 402) | 375 | PASS | `auto` | **359.44** (≤ 391) | 386 / 343 | PASS |
| `https://notthott.weedlun.me/vendors?q=Godric` | **375** | 375 | PASS | `auto` | **359.14** (≤ 391) | 347 / 343 | PASS |
| `https://notthott.weedlun.me/trainers?tier=cjber` | **375** | 375 | PASS | `auto` | **359.44** (≤ 391) | 351 / 343 | PASS |

**Viewport 1440×900:** no page overflow on all four URLs — `scrollWidth` = **1425** on `/vendors`, `/trainers`, `/trainers?tier=cjber` and **1440** on `/vendors?q=Godric` vs `innerWidth` **1440** (`clientWidth` equal); `.sources-tablewrap` `overflowX` `auto`; rightmost `<th>` `right` **842.08 / 956.41 / 801.52 / 811.78** — all far inside 1440.

**Verify scripts (live):**
- `verify_layerindex_mobile_tables.sh https://notthott.weedlun.me` → **exit 0**, **22 PASS / 0 FAIL** (`RESULT PASS`).
- `verify_layerindex_counters_filters.sh https://notthott.weedlun.me` → **exit 0**, **12 PASS / 0 FAIL** (`RESULT PASS`) — counters, filters, clear links and HX fragments intact.
- Note (not a defect): `/trainers?tier=cjber` renders the full union (`423`) because `tier` is not a supported filter parameter on Go (`/api/v1/trainers` OpenAPI parameters are only `page` and `page_size`). The 390px overflow check on that URL passes regardless.

---

## 2. Record-API ↔ HTML section parity on `23d3d6fc` — **PASS** (0 value/provenance contradictions)

### Verify scripts (all run against live HTTPS base from detached `23d3d6fc` worktree)
| Script | Exit | PASS lines | FAIL lines | `RESULT` |
| --- | --- | --- | --- | --- |
| `verify_record_api_section_parity.sh` | 0 | 9 | 0 | PASS |
| `verify_ask_map_accuracy.sh` | 0 | 21 | 0 | PASS |
| `verify_dungeon_map_and_sources.sh` | 0 | 8 | 0 | PASS |
| (plus §1) `verify_coverage_maps_truth.sh` | 0 | 7 | 0 | PASS |
| (plus §1) `verify_coverage_icons_truth.sh` | 0 | 3 | 0 | PASS |
| (plus §1) `verify_layerindex_mobile_tables.sh` | 0 | 22 | 0 | PASS |
| (plus §1) `verify_layerindex_counters_filters.sh` | 0 | 12 | 0 | PASS |

### Independent Python `urllib` + HTMLParser + read-only SQL ground-truth cross-checks
Performed independently of the verify scripts. `item_source` and `trainer_service` are `kind` values in `public.statements` (`value_json` array/object of entries); `points` statements hold arrays of `{x, y, map}` where `map` is the zone/AreaTable ID and API exposes `zone_id` plus resolved `uimap_id` (verified: zone 40→uimap 1436, 44→1433, 10→1431, 12→1429 via `/api/v1/zones/{id}`).

| Surface / array | HTML ↔ API check | SQL ground-truth spot check (≥4 samples or full set) | Count / cap honesty | Verdict |
| --- | --- | --- | --- | --- |
| `/api/v1/npcs/1213` `fields.locations` | Contains exact `{"zone_id":12,"uimap_id":1429,"x_pct":47.69,"y_pct":41.42,"layer":"world:questie"}`. All **1/1** HTML Locations rows (`Zone`, `X %`, `Y %`, `Source layer`) matched. Ask `/api/v1/ask?q=where+is+Godric+Rothgar` (`status: answered`) pin is `{x:47.69, y:41.42, zone:12, source:'world:questie'}` — exact match. | Entry exists in SQL `npc_spawn` `world:questie` `points` (`[{"x":47.69,"y":41.42,"map":12}]`). All API `locations` entries found in SQL and within 0–100. | `locations` len **1**, `locations_total` **1** = SQL count. | PASS |
| `/api/v1/objects/1731` `fields.locations` | All **10/10** HTML Locations rows present in API `locations` (HTML shows first 10 of 1,604). | 5 samples checked at indices **0, 5, 10, 25, 49** — all 5 exact `(x_pct, y_pct, zone_id)` matches in SQL `object_spawn` points (e.g. idx 10 `(21.18, 54.67)` zone 1 / uimap 1426; idx 25 `(38.87, 37.88)`; idx 49 `(48.48, 35.78)`). `uimap_id` values correctly resolve to their zone's UiMap. | `locations` len **50**, `locations_total` **1604**. SQL raw point elements = **1,606**, of which valid zone-% points (0–100 on numeric coords) = **1,604** (excludes 2 invalid/sentinel coords). OpenAPI `locations` description explicitly documents *"Contains every row of the HTML Locations table plus a deterministic (zone_id, x_pct, y_pct) fill up to 50 entries"* and `locations_total` description says *"Total verified world:questie zone-% spawn points … before any list cap"* — length 50 vs total 1604 is **explicitly documented and honest**, not misleading. Extra check NPC 30: `locations` 16 / `locations_total` 16. | PASS |
| `/api/v1/items/2589` `fields.sources` | **30/30** HTML `Sources` rows (Source link kind+id, Basis, Chance, layer) matched in API with exact `chance`. `chance` `None` ↔ HTML `not recorded`, never `0` (`no_zero_for_not_recorded` True across all rows). | 6 samples (indices 0, 7, 15, 22, 28, 29 — incl. `null` chances at 22 and 29) all found in flattened SQL `item_source` entries with exact `source_id`, `source_kind`, `chance`, `basis` (`property`) and `layer`. Sample 0: source npc 3, chance 11.9, `designed`, `world:polestar`. | `sources` len **30** = HTML 30 rows; `sources_total` **759** = flattened SQL entry count across `designed`/`recorded`/`chance` statements = HTML text `Showing 30 of 759`. | PASS |
| `/api/v1/items/2770` | `sources` = `[]` (0 rows). | SQL `item_source` statement count for `entity_id='2770'` = **0**. | `sources_total` **0** — honest empty. | PASS |
| `/api/v1/spells/10` `fields.taught_by` | `taught_by` NPC IDs = **[3047, 4568]**; all HTML `Taught by` rows present; `cost_text` `"6: 18s 90c"` matches HTML `Cost` column text verbatim on both rows (multiset match True). | SQL `kind='trainer_service' AND entity_id='10' AND property='trainers'` yields NPC IDs **3047** and **4568** (2 entries, layer `world:eglink`, `costs {"6": 1890}`). Both API entries match SQL `npc_id`, `costs` and `source_layer`. | `taught_by` len **2**, `taught_by_total` **2** = SQL trainer count. | PASS |
| `/api/v1/dungeons/36` `fields.loot_sources` + `entrance` | **25/25** HTML loot rows matched by `item_id` and exact `chance_text` (`30%`, `4%`, `100%`, etc.). Across all 25 `loot_sources`, `(chance is None) == (chance_text == "not recorded")` is True (0 `None` rows on this page). `entrance` = `{"ui_map":1436,"x":0.382,"y":0.775}` → **38.2%, 77.5%** matches HTML pin (circle cx 382.764 on viewBox width 1002, cy 517.7 on height 668) and HTML text. | 6 sampled `(item_id, source_npc_id, chance)` tuples all exist in SQL `item_source` under the exact `basis`/`layer` with matching `source_kind='npc'`: idx 0 `(730, 645, 30)`, idx 4 `(1179, 646, 4)`, idx 9 `(2589, 639, 13)`, idx 15 `(2589, 3586, 13)`, idx 20 `(2592, 647, 17)`, idx 24 `(3637, 639, 100)`. Every sampled `source_npc_id` (and all 25 rows' source links) belongs to HTML `Boss source` NPC links `{639, 643, 645, 646, 647, 1763, 3586}` — matched boss IDs confirmed. | `loot_sources` len **25** = HTML 25 rows; `loot_sources_total` **25** = text `Showing 25 of 25`. | PASS |
| `/api/v1/quests/65` & `/api/v1/quests/5` `fields.map_pins` | **Every HTML map SVG `<circle>` matches a `map_pins` entry** via viewBox `0 0 1002 668` pixel→% conversion: quest 65 2/2 circles (`cx 564.43 cy 317.43` → 56.33, 47.52; `214.33/302.94` → 21.39, 45.35); quest 5 2/2 circles. All coords in 0–100. | Quest 65 pins: NPC 234 (giver) `(56.33, 47.52)` on uimap 1436 (zone 40), NPC 266 (finisher) `(21.39, 45.35)` on uimap 1433 (zone 44) — exact `(x, y)` match in SQL `npc_spawn` `world:questie` points for that `npc_id` and zone→uimap mapping verified. Quest 5 pins: NPC 288 `(18.38, 56.37)` uimap 1431 (zone 10), NPC 272 `(73.75, 43.48)` uimap 1431 — both exact SQL matches. | `map_pins` len = plotted circles count on both pages (2 and 2); OpenAPI documents one pin per NPC per zone. | PASS |
| Negative controls (`(-1,-1)` sentinel NPCs 598, 622, 634, 636 and Polestar-only yard NPC 2) | All return `locations: []` and `locations_total: 0`, 0 out-of-bounds values. HTML `/npcs/598` etc. render honest `No verified world:questie spawn points in held layers.`; `/npcs/2` renders honest `No zone-percent spawn points in world:questie; world:polestar yard points unplotted` (no fake yard % plotted). | SQL verified earlier (QA-61): 598/622/634/636 hold only `(-1,-1)` questie points; NPC 2 has only `world:polestar` yard points. None leak into `locations` (schema `const: "world:questie"`, `minimum: 0, maximum: 100`). | 0 total = honest empty, not fabricated coordinates. | PASS |
| Pre-existing scalar `fields` (`/api/v1/items/2589`, `/quests/65`, `/npcs/1213`) + OpenAPI + auth | Scalars match HTML `Fields` table values: item 2589 `name` Linen Cloth, `item_level` 5, `buy_price` 55 (`55c`), `sell_price` 13 (`13c`), `quality_id` 1 (`Common (1)`); quest 65 `title` The Defias Brotherhood, `level` 18, `min_level` 14, `zone_name` Westfall, `description` matches HTML `Completion text` once client escape `$b$b` decodes to line break (per AGENTS.md render rule — raw API string intentionally preserves `$b`); NPC 1213 `name` Godric Rothgar, `subname`, `zone_name` match. All `/api/v1` GETs returned HTTP 200 with **no API key**. | Direct SQL spot checks on item/quest/NPC underlying statements consistent. | OpenAPI `paths` count = **30**. | PASS |

**Minor non-RED transport observation (HEAD, documented not hidden):** HTTP `HEAD` without key returns **405 Method Not Allowed** on dynamic Go routes (`/`, `/items/2589`, `/api/v1/items/2589`, `/api/v1/quests/65`, `/api/v1/npcs/1213`, `/api/v1/manifest`) and **200** on static handlers `/api/v1/openapi.json` and `/embed/tooltips.js`. OpenAPI declares only `get` on `/api/v1/...` record paths, and task/GOAL parity requires keyless GETs (all pass). Our replacement `Free JSON API` backing states **keyless GET** accurately and never claims blanket `HEAD` support (fixing current FEATURES.md's `GET/HEAD` wording too). Not filed as a bug.

**QA-61 HTML-only API gap status on `23d3d6fc`:** All **5** record-API structural gaps named in QA-61's Summary answer are **CLOSED**: NPC/object `Locations` (`locations`/`locations_total`), item `Sources` (`sources`/`sources_total`), spell `Taught by` (`taught_by`/`taught_by_total`), dungeon `item_source` loot table (`loot_sources`/`loot_sources_total`), and quest map pins (`map_pins`) are all now exposed on the per-kind record JSON, with caps documented in OpenAPI and `*_total` giving the uncapped counts (for `locations_total` on object 1731, exact valid SQL point count). Remaining gap is pure **breadth vs competitor's ~35 endpoints** (armory/AH/logs/sim deliberately skipped by owner ruling), not missing page sections.

---

## 3. §4 parity sign-offs on `23d3d6fc` and backing prose audit

Reference: `FEATURES.md` §4 at `23d3d6fc` (lines 352–388 of the file; table header `Feature | ForeverDB today (V) | Notthott today / backing | Verdict | Where we win`).

### Detailed answers to task §3 checks (a)–(h)

- **(a) `Interactive maps + pins` backing claims on `/zones/40` — headless Chromium DOM audit:**
  - **Verified LIVE features:** SSR map figure (`figure.zone-map`) rendering client sidecar art `/map-art/1436.png` with SVG pin overlay (`viewBox="0 0 1002 668"`, `role="img"`, `aria-label="Pins on the map of Westfall"`); 1 derived dungeon-entrance pin (`[Deadmines]` entrance on UiMap 1436, layer `annot:cjber`) with truthful caption `1 pin(s) from statements: dungeon entrances and vendor positions on this UiMap; no spawn layer is in the statement model.`; `UiMap 1436 — Westfall` and Level 10–20 anchor; per-record spawn mini-maps on `/npcs/1213`, `/objects/1731` with SQL-matched pin counts and no-JS SSR Locations tables; quest maps on `/quests/65` and `/quests/5`; dungeon entrance map on `/dungeons/36`; and now API `locations`/`locations_total` and `map_pins` arrays.
  - **STALE features NOT present in live `/zones/40` DOM (remove from backing):**
    1. *vanilla-JS pan/zoom (keyboard/wheel/dblclick/drag, 1–4× clamp, aria-live)*: synthetic `WheelEvent` and `keydown '+'` on the map SVG changed neither `viewBox` (`0 0 1002 668` unchanged) nor any `<g>` transform or parent style; **0** `[aria-live]` elements on page; page loads only `htmx.min.js` and the site-wide Ask omnibox inline script (11,364 chars — omnibox UI, not map JS); no `wheel`/`dblclick`/`zoom`/`clamp` strings in inline script.
    2. *layer chips*: 0 map-layer toggle buttons/inputs in DOM (only button on page is header `SEARCH`).
    3. *enders layer*: 0 occurrences of `ender` in rendered body text.
    4. *flight-pin suffix attribution*: 0 occurrences of `flight` in rendered body text (and page caption explicitly says no client zone spawn layer in statement model).
    5. *`?focus=` SSR deep links*: `GET /zones/40?focus=1213` returns HTTP 200 with a body **byte-identical** to `GET /zones/40` (and `focus=1213` string absent); 0 links containing `focus` on page.
  - Recommended Verdict: `exists (live); parity needed on depth` (SSR maps + pins exist live; interactive pan/zoom and layer toggles are a genuine depth gap vs ForeverDB).

- **(b) `Spell lookup + detail` hero prose:** Re-verified on `/spells/21992` (HTTP 200): hero is literally H1 `Thunderfury` + `Thunderfury is a spell.`; `resolved` word absent from page (`has_resolved_word: false`); raw `$s1`, `$x1`, `$27648s1%`, `$d` render in the `Description` field row and provenance drawer (`has_raw_27648s1: true`; ASCII `-20` substring hits are CSS utility classes like `leading-20`, no resolved `−20` value). What IS live: `Description` field row + per-field provenance drawer + `Taught by (trainer records)` table (verified on `/spells/10`: 2 trainers, SQL-exact, and exposed via `/api/v1/spells/10` `taught_by`). Replacement backing supplied; Verdict stays `exists (live); parity needed on depth`, cross-referencing `Spell tooltip resolution` row (which stays `parity needed` — untouched).

- **(c) `Zone pages` stale OpenAPI 404 note:** Removed. Verified `/api/v1/zones/40` = HTTP 200 JSON (`uimap_id` 1436), and OpenAPI documents both `/zones/{zoneId}` (`get`) and `/api/v1/zones/{zoneId}` (`get`). Recommended Verdict `exists (live); parity needed on depth` (dropping obsolete parenthetical card note from Verdict cell).

- **(d) `Free JSON API` backing:** `9 paths` → **30** measured OpenAPI paths; keyless GET (not blanket HEAD — see §2 HEAD note); states all new record-API section arrays + totals (closing QA-61's 5 HTML-only gaps, with OpenAPI-documented caps); keeps `we already beat on terms; parity needed on breadth` (plain text without asterisks in JSON) and honestly names breadth gap vs ~35 endpoints (armory/AH/logs/sim skipped by owner ruling). `where_we_win` on `Free JSON API` left unchanged (its `no key/limits/watermark` refers to absence of paid API quotas; pagination `page_size` caps are documented in OpenAPI).

- **(e) `Embeddable tooltips`:** Verified on `23d3d6fc`: `/embed` HTTP 200 (loads `/embed/tooltips.js`), `/embed/tooltips.js` HTTP 200 (9,702 B, 5 kinds `item`, `spell`, `quest`, `npc`, `object` all present in code), and all 5 example IDs return HTTP 200 on `/api/v1` JSON (`items/19019`, `spells/21992`, `quests/5`, `npcs/3`, `objects/31`; HTML pages also 200 in QA-61). Recommended Verdict **`exists (live)`** and replacement backing + `where_we_win` comparing kinds axis honestly (`5 embeddable kinds vs ForeverDB's item+spell JS on the kinds axis; open-source self-host... free and no API key` — does NOT falsely imply ForeverDB's free JS charges a key).

- **(f) `Quest lookup + detail` count:** SQL `count(DISTINCT entity_id)` for `kind='quest'` = **6,362** (replaces stale `world v2 4,244 quests` and Python-era `6,447 relations` unverified count — omitted unmeasured counts). Retains per-field provenance/conflict drawer, linked faction names, quest maps + new `map_pins` parity.

- **(g) `Reputation` and `Corrections`:**
  - **`Reputation` — QA-62 sign-off PASS** (with backing replacement and Verdict normalization from non-vocabulary `live: hub + record + quest-page rep rendering (R1–R3 done); R4 spec-freeze pending` to **`exists (live); parity needed on depth`**):
    - `GET /reputation` 200: `253 factions · 2,644 quests carry a reputation-reward list`; faction rows with `N rep quests · M conflicts` (e.g. `[Alliance] 685 rep quests · 669 conflicts #469`, `[Argent Dawn] 217 rep quests · 55 conflicts`).
    - **Stale Python-era backing found:** `?view=quests` returns **byte-identical HTML** to `/reputation` (`r0 == r1` True, len 44,249, only links `/reputation` and `/reputation?page=2`) — there is no live `?view=quests` 2,644-row / 53-page view or `?view=quests&in_client=0` 443 world-only view via that parameter on Go.
    - `GET /factions/72` 200: **700** distinct quests reward Stormwind (700 `/quests/` links — not backing's `715-quest faction → 15 pages`); `GET /api/v1/factions/72` 200 with `fields.name` Stormwind and `conflict_quest_count` 658.
    - `/quests/65` linked faction names: `[Ironforge]` (47), `[Gnomeregan Exiles]` (54), `[Darnassus]` (69), `[Stormwind]` (72), `[Alliance]` (469) — all 5 names verified equal to `/api/v1/factions/{id}` `fields.name`, and all 5 IDs equal `/api/v1/quests/65` `reputation_rewards` faction IDs `[47, 54, 69, 72, 469]`.
    - Depth note: ForeverDB offers rewards-by-standing tables; no dedicated standing-rewards table was verified on `/factions/72` (hence `parity needed on depth` in combined Verdict).
  - **`Corrections` — QA-62 sign-off N/A-skip for POST write path** (never POSTed on production; QA-61 same status):
    - `GET /corrections` → **HTTP 200**, breadcrumb `Admin / Corrections`, renders structured proposal form (`Record` Item/Spell, Record ID, Field, Current value, Proposed value, Source, Note, `Send for review`) and explains 3-step review + append-only `corrections.jsonl` audit (`NOTTHOTT_AUDIT_LOG`), but renders **0 `<tr>` rows / no public log list on that page itself**.
    - `GET /admin/corrections` → **HTTP 200** (unauthenticated GET) and **does** render a live review-queue/audit table (`1 correction(s); latest review status shown. Audit entries are append-only.`, 1 data `<tr>` row: Audit ID `20261222T153711Z-4a1876b9`, `item 19019 / name`, Current → proposed, Status `open`, review controls). (Only the listing page itself was GET-fetched — no approve/reject/apply action links were followed.)
    - `GET /api/v1/corrections` → **HTTP 404**; `/corrections` is **not in OpenAPI `paths`** (no JSON parity endpoint).
    - Current Verdict `we already beat (structure) / parity on public log` relies on unverified-by-us write-path structure. Recommended truthful replacement: Verdict **`exists (live); parity needed on public log`** and backing stating exactly what GETs verified vs write path not exercised and no JSON endpoint (no `we already beat` superlative).

- **(h) `wait-for-data` rows (GOAL.md Done #1: name exact data gap):**
  - Only two §4 rows carry `wait-for-data`: `Buffs & nerfs` and `Pets / mounts / events / titles / consumables` (`Build changelog` has `parity needed / exists (tool)` and already names live-vs-era vs build-over-build distinction — left unchanged; all pure `skip` rows left untouched per owner rulings).
  - **`Buffs & nerfs`:** Verdict stays **`wait-for-data`**. Backing sharpened to name exact data gap: ≥2 pinned per-build client snapshot datasets (consecutive build exports of Spell/SpellEffect & related tables pinned by BuildId) required to compute build-over-build diffs; current `/diff` is `policy: "live_vs_era"` (Forever 1.60.1.71619 vs Classic Era 1.15.9.71313, measured QA-62), NOT build-over-build; and build-watch (single stateless poller in AGENTS.md Technical invariants that detects BuildId changes and wakes re-pin) does not land a queryable multi-build snapshot series dataset. QA sign-off in table: `N/A-skip` (not-built row, no live surface to sign).
  - **`Pets / mounts / events / titles / consumables`:** Measured `/mounts`, `/titles`, `/pets`, `/events` all **HTTP 404** on live. Verdict **kept `wait-for-data / skip`** (preserves owner's deliberate `skip` component — no flip of `skip`). Backing now separates held-but-unwired vs genuinely missing data per subtype using `docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §0/§8: mounts (`Mount` 144 rows held, 139/144 source spells resolve — **surface wiring gap, not missing client data**), titles (`CharTitles` 41 held-unwired), consumables (Item class 0 = 2,484 rows / 1,993 with ItemSparse held-unwired into a dedicated index), pets (no wired structured pet-family/companion dataset), events (`Holidays` 23 measured, `HolidayNames` resolves 18/23, unwired to surface), camping (**genuinely missing structured dataset** — HELD doc §0 `genuinely-missing` includes Camping; editorial-only residue refused), Legacy (held in `annot:foreverdb`: 44 zones / 609 anchors / 130 rewards / 308 instance areas, unwired).
    - **Split recommendation (advisory to owner/orchestrator, not executed in JSON keys):** Keep one row for now (JSON uses existing exact key). Longer term, splitting into `Mounts / titles / consumables` (held-unwired surface gap — closer to `wait-for-data` on wiring, no missing data) and `Pets / events / camping` (`wait-for-data` / `skip` with explicit missing-data notes) would remove the mixed held-vs-missing ambiguity and the non-vocabulary compound Verdict. Not a blocker because the sharpened backing names every subtype's exact gap.

### Additional stale prose corrected on the 16 PASS rows (summary)
- `Item lookup + detail`: clarifies 32,104 served items on `/items` vs client ItemSparse 25,300 rows; documents live `sources`/`sources_total` (30/759) parity and remaining held item source map.
- `Quest lookup + detail`: 4,244 → 6,362 quests; Python-era relations count removed.
- `Dungeons / raids`: `counts 47 on home` / `/dungeons` → measured **48** on `/dungeons` (`Showing 1–48 of 48`); `loot pending labelled` stale → community `item_source` loot/sources table now live on page and API (`loot_sources`/`loot_sources_total` 25 exact on `/dungeons/36`), interior floor maps still not surfaced. Verdict normalized to `exists (live); parity needed on depth` (dropping card-id parenthetical from Verdict cell).
- `Vendors / trainers`: fixes false union arithmetic `union 417 = 222+216−21` — **417 is `cjber_union` (`222+216−21`); full union is `423 = 15 (EG) + 417 − 9 (EG∩cjber overlap)`** per live `/api/v1/trainers` `groups` and HTML header text. Adds #294 390px fix evidence. Verdict normalized from non-vocabulary long `Delivered (...)` string to **`exists (live)`**.
- `Search`: stale `5-kind search live` corrected — live `/api/v1/search` returns **9–10 kinds** in top-20 results (`faction`, `item`, `item_set`, `npc`, `object`, `quest`, `reputation`, `spell`, `zone`, plus `dungeon`); ranking tier check intact. Verdict stays `exists (live); parity needed on breadth`.
- `Zone pages`, `Item sets`, `Forever-vs-Classic labels`, `Ask (natural language)`, `Open source / self-host`, `Ads / affiliate / auction house`: tightened to concise QA-62 measured facts (full citations in JSON).

### Final §4 row sign-off table on exact SHA `23d3d6fc`

Sign-off meanings: `PASS` = live positive claim verified on `23d3d6fc` and API parity confirmed (with exact replacement backing supplied in JSON for every row below so its backing prose is truthful after docs PR); `N/A-skip` = not-built `wait-for-data` row or write-path row excluded by read-only prod rule. **All 17 PASS rows are included as keys in `FEATURES-SECTION4-EDITS-QA62.json`.**

| Feature | QA-62 sign-off (PASS / N/A-skip / FAIL) | Live URL(s) + API check on 23d3d6fc | Exact current backing text issues found | Evidence citations (QA-61 on 30c729ee and/or QA-62 on 23d3d6fc) |
| --- | --- | --- | --- | --- |
| Item lookup + detail | PASS | `https://notthott.weedlun.me/items/2589` 200; `/items` 32,104; `/items/2770` honest 0 sources; `/api/v1/items/2589` scalars match, `sources` 30/30 HTML matched, `sources_total` 759 = SQL = `Showing 30 of 759` | Backing terse (`ItemSparse 25,300` only) — omits 32,104 served items and new live `sources` API/table parity; no false claim. Replaced with fuller QA-62 prose. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Spell lookup + detail | PASS | `https://notthott.weedlun.me/spells/10` and `/spells/21992` 200; `Description` + provenance + `Taught by` live (NPCs 3047, 4568 SQL-exact); `/api/v1/spells/10` `taught_by`/`taught_by_total` 2 exact, `cost_text` verbatim | **False on Go:** claims template variables resolved in hero (`$27648s1=−20` on 21992) + found/resolved/unresolved panel. Actual hero is generic `Thunderfury is a spell.` and raw `$s1`/`$27648s1%`/`$d` render. Replaced. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Quest lookup + detail | PASS | `/quests/65`, `/quests/5` 200; faction links 5/5 names match `/api/v1/factions/{id}`; `/api/v1/quests/65` scalars/`reputation_rewards` match; `map_pins` match all SVG circles and SQL | Stale `world v2 4,244 quests` (actual **6,362** SQL distinct served quest IDs); unmeasured Python-era `6,447 relations`; omits live quest maps and `map_pins` API. Replaced. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Zone pages | PASS | `https://notthott.weedlun.me/zones/40` and `/zones/12` 200 (map art, level anchor, 53 quests on 40); `/api/v1/zones/40` 200 (`uimap_id` 1436); OpenAPI paths `/zones/{zoneId}` and `/api/v1/zones/{zoneId}` both `get` | **Stale/false:** `OpenAPI wrongly documents the page under /api/v1/zones/{zoneId} (404) — spec fix carded`. Fixed on Go — `/api/v1/zones/40` is 200. Removed; notes depth gap (no client spawn layer on zone map). | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Item sets | PASS | `https://notthott.weedlun.me/item-sets` 200 `Showing 1–50 of 545 results`; `/item-sets/1577` (`Blackfathom Avenger's Mail`) 200; `/api/v1/item-sets/1577` `icon_id` 132549 matches HTML icon | Long Python-era provenance cites (`QA-14`, `round 14`, `304 unnamed`) hard to trace on Go; core `exists (live)` true. Replaced with concise verified QA-62 prose citing QA-61 for bonus detail. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Interactive maps + pins | PASS | `/zones/40`, `/npcs/1213`, `/objects/1731`, `/quests/65`, `/dungeons/36` 200 with SSR map art + SVG pins (Chromium DOM + no-JS HTML); API `locations`/`locations_total` and `map_pins` match SQL | **False on `/zones/40` DOM:** claims JS pan/zoom (wheel/dblclick/drag/keyboard 1–4× clamp, aria-live), layer chips, enders layer, flight-pin suffix attribution, `?focus=` deep links — none present (`?focus=1213` byte-identical response). Replaced; Verdict `exists (live); parity needed on depth`. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Dungeons / raids | PASS | `https://notthott.weedlun.me/dungeons` `Showing 1–48 of 48`; `/dungeons/36` 200 (level 17–26, max 5, Entrance map pin 38.2/77.5, loot 25/25 rows SQL-exact); `/api/v1/dungeons/36` `entrance` and `loot_sources`/`loot_sources_total` 25 match | Stale `counts 47 on home` and `loot pending labelled` (loot/sources table now live on page and API); unverified Python-era `44/48 pages` phrasing. Replaced. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Vendors / trainers | PASS | `/vendors` 68 == `/api/v1/vendors` total 68; `/trainers` 423 == `/api/v1/trainers` total 423 (`groups` 15, 222, 216, 51, cjber_union 417, union 423); #294 overflow fixed at 390px (scrollWidth 375) | Stale/wrong union math (`union 417` called the full union — 417 is cjber_union, full union is 423); no mention of #294 mobile fix; Verdict `Delivered (...)` outside stated vocabulary. Normalized Verdict to `exists (live)` and replaced backing. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Reputation | PASS | `/reputation` 200 (253 factions, 2,644 rep quests summary); `/factions/72` 200 (700 quests); `/api/v1/factions/72` 200 (`conflict_quest_count` 658); `/quests/65` 5 faction links match API names + `reputation_rewards` | Stale on Go: `?view=quests` 2,644 rows / 53 pages and `in_client=0` 443 (param returns byte-identical default page); `715-quest faction → 15 pages` (now 700 quests on page); long `R4 spec-freeze pending` Verdict outside vocabulary. Replaced with `exists (live); parity needed on depth`. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee` bonus note) |
| Pets / mounts / events / titles / consumables | N/A-skip | `/mounts`, `/titles`, `/pets`, `/events` all HTTP 404 on live | Backing lists held counts accurately but mixes held-unwired (mounts/titles/consumables/Legacy) with genuinely missing data (camping, pet families) without naming exact per-subtype data gap required by GOAL.md Done #1. Backing sharpened; Verdict `wait-for-data / skip` kept (owner `skip` untouched). | QA-62 (SHA `23d3d6fc` + `HELD-DATA-FEASIBILITY-2026-12-23.md` §0, §8) |
| Item stat filters | PASS | `https://notthott.weedlun.me/items` `Showing 1–50 of 32,104`; `?level_min=10&level_max=20` `2,377` == SQL count 2,377; `?quality=zzz_invalid` HTTP 400 | Mostly accurate; minor unlabelled ItemSparse vs served count juxtaposition (`25,305` vs live 32,104). Replaced with crisp measured filter parity + explicit BiS weights gap. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Forever-vs-Classic labels | PASS | `https://notthott.weedlun.me/diff` 200 (caveat banner, Kind summary `6,668`/`3,390`/`31,110`); `/api/v1/diff` 200 `policy: "live_vs_era"` with item 6668/5805/3390/15247/31110 matching HTML | Core claim accurate and live; Python-era carded prose `7d53ae4b…` hash prefix retained unnecessarily. Replaced with concise verified parity statement. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Buffs & nerfs | N/A-skip | `/diff` 200 is `policy: "live_vs_era"` (Forever vs Era, not build-over-build); no buffs/nerfs build-diff surface | Backing `Not built; would be derived from build diff` fails GOAL.md Done #1 to name exact data gap (≥2 pinned per-build client snapshots + absence of landed multi-build snapshot series dataset). Verdict `wait-for-data` kept; backing sharpened. | QA-62 (SHA `23d3d6fc`) + AGENTS.md build-watch invariant |
| Search | PASS | `/search?q=Godric` top link `/npcs/1213`; `/api/v1/search?q=Godric` count 3, top id 1213 `npc` `Godric Rothgar`; broad queries return 9–10 kinds in top 20 | Stale `5-kind search live` — live search covers 9–10+ kinds (`faction`, `item_set`, `zone`, `reputation`, `dungeon` etc. observed). Replaced; Verdict `exists (live); parity needed on breadth` kept. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Ask (natural language) | PASS | `/api/v1/ask?q=where+is+Godric+Rothgar` `answered` pin 47.69/41.42 zone 12 = NPC Locations + API `locations`; `/ask` 200; negative/sentinel controls clean | Core claim accurate (`5 intents` count not re-audited on Go — replacement describes verified capabilities rather than unverified intent count). Backing refreshed with direct QA-62 + QA-61 citations. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Corrections | N/A-skip | `GET /corrections` 200 (proposal form, 0 `<tr>` log rows); `GET /admin/corrections` 200 (public review queue table, 1 open row); `GET /api/v1/corrections` 404; OpenAPI has no `/corrections` path. POST never sent. | `we already beat (structure)` verdict asserts unverified write-path superiority; backing `POST /corrections, review queue, JSONL audit` omits that public `/corrections` page shows no log list, review queue lives at `/admin/corrections`, write flow was not QA-verified read-only, and no JSON endpoint exists. Replaced; Verdict `exists (live); parity needed on public log`. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Free JSON API | PASS | `/api/v1/openapi.json` 200 `paths` = **30**; keyless GET 200 across all record kinds; new `locations`/`sources`/`taught_by`/`loot_sources`/`map_pins` arrays all match HTML + SQL (closes all 5 QA-61 gaps) | Stale `9 paths`; stale `GET/HEAD` (dynamic routes return 405 on HEAD); omits that QA-61 HTML-only section gaps are now closed (capped arrays + `*_total` documented in OpenAPI); breadth gap vs ~35 endpoints needs explicit owner-skip framing. Replaced. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |
| Embeddable tooltips | PASS | `/embed` 200, `/embed/tooltips.js` 200 (5 kinds in JS, 9,702 B); example IDs `items/19019`, `spells/21992`, `quests/5`, `npcs/3`, `objects/31` all 200 on `/api/v1` (and HTML 200 per QA-61) | Overly pessimistic/stale: backing `Not built; API exists` and Verdict `parity needed` are false — built and live for 5 kinds. Verdict updated to **`exists (live)`**, backing and `where_we_win` replaced with honest 5-vs-2 kinds-axis comparison. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee` touch-tap + 5-kind Chromium proof) |
| Open source / self-host | PASS | Worktree `LICENSE` = AGPL-3.0; `docs/evidence/SELF-HOST.md` present (12,207 B); `/api/v1/manifest` `code.sha` = deployed SHA, public no-key | Accurate claim (`AGPL-3.0 repo + docs/evidence/SELF-HOST.md`) — refreshed with exact QA-62 verification + live manifest `code.sha` pin. | QA-62 (SHA `23d3d6fc`) |
| Ads / affiliate / auction house | PASS | `/` and `/items/2589` 0 external `<script src="http…">`, 0 `<iframe>`, no ad/affiliate links; nav no AH/paid tier; all `/api/v1` GETs keyless 200 | Current backing `None` is truthful but bare; replaced with verifiable QA-62 measured evidence. Verdict `we already beat` unchanged. | QA-62 (SHA `23d3d6fc`); QA-61 (SHA `30c729ee`) |

**Rows deliberately NOT changed in JSON:**
- All `skip` rows (`Accounts / social / community`, `Companion addon`, `DPS sim / logs / replay / rankings`, `Armory / live / journal`, `LFG / guild tools / recruit`, `News / guides / blue tracker`) — owner's deliberate skips stand.
- `Spell tooltip resolution` (`parity needed`) and `Quest guides + checklist` (`parity needed`) — verdicts and backing remain accurate on `23d3d6fc`.
- `Build changelog` (`parity needed / exists (tool)`) — backing already accurately states live `/diff` is live-vs-era, not build-by-build, and stays held on build-watch exports; no change needed for truth.
- `Item stat filters` `where_we_win` and other unchanged `where_we_win` cells — omitted from JSON where unchanged so orchestrator only touches cells needing edits.

---

## 4. Deliverables & machine-readable spec validation

1. **This report:** `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA-UX-ROUND-62-fdb-wave2.md` (outside git, attached via `kanban_attach` to `t_48c4cb9b`). Dated evidence record — never edits QA-61's report.
2. **Machine-readable §4 edit spec:** `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA62.json` (orchestrator applies as docs-only PR on `FEATURES.md` §4 — no product SHA redeploy).
   - **20 keys**, each verified programmatically to equal an exact `Feature` column string from `FEATURES.md` §4 at `23d3d6fc`:
     `Item lookup + detail`, `Spell lookup + detail`, `Quest lookup + detail`, `Zone pages`, `Item sets`, `Interactive maps + pins`, `Dungeons / raids`, `Vendors / trainers`, `Reputation`, `Pets / mounts / events / titles / consumables`, `Item stat filters`, `Forever-vs-Classic labels`, `Buffs & nerfs`, `Search`, `Ask (natural language)`, `Corrections`, `Free JSON API`, `Embeddable tooltips`, `Open source / self-host`, `Ads / affiliate / auction house`.
   - **All 17 rows signed `PASS`** (`rows_signed_pass`) are present in the JSON with truthful replacement `backing` strings, so every PASS row has truthful backing once the docs PR applies.
   - Validation run: `python3 -m json.tool` → **OK**; programmatic check confirms **0 `|` characters** in every `verdict` and `backing` string (and in the 2 supplied `where_we_win` strings), **0 `**` bold markers** inside JSON strings, **0 newline characters** inside strings.
   - Citations: every string cites `QA-62 (SHA 23d3d6fc)` for facts directly measured on this deploy and `QA-61 (SHA 30c729ee)` only for unchanged facts also re-confirmed in QA-62 spot checks.

## Close-out checklist
- Open pin gate MATCH; close pin gate MATCH (full block inserted above); `deploy.commit` and manifest `code.sha` == target at both ends; mid-run gate check also MATCH.
- #293 **RESOLVED**, #294 **RESOLVED** — independently re-verified (not relying on verify scripts alone); both issues confirmed `CLOSED` on GitHub; 0 new issues filed.
- Record-API parity: all new arrays match HTML and SQL; `locations` cap 50 vs `locations_total` 1604 explicitly documented in OpenAPI and equal to true valid SQL point count; 0 provenance or value contradictions.
- Read-only on prod: zero POSTs; SELECT-only SQL; repo checkout untouched; detached reference worktree `/tmp/qa62-ref-1592314` removed cleanly; Chromium killed and `/tmp/qa62-chrome-*` profile removed.
