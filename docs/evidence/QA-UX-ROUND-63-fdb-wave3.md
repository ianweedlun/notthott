# QA-UX-ROUND-63 — Wave 3 zone map zoom/pan + `?pin=` deep links, item/spell source maps, Ask consistency & §4 sign-offs on deployed `d017d1ab`

- **Round / wave:** QA-UX-ROUND-63 on wave `fdb-wave-3` (PR #297 — zone map zoom/pan & `?pin=` deep links, item `Source map` / spell `Trainer map`, `/coverage` map cells + record labels + Ask consistency fixes).
- **Target SHA (full 64-hex):** `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b`
- **Previous round:** QA-UX-ROUND-62 on `23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb` (`QA-UX-ROUND-62-fdb-wave2.md`).
- **Overall verdict: GREEN** — deploy pin gate **MATCH** at open, mid-run (10:29:24Z) and close (10:30:03Z); all 9 fast native Go HTTP verify scripts **exit 0** (106 `^PASS` criterion lines, 0 `FAIL`); independent CDP mouse-wheel/pointer/button tests confirm cursor-anchored zoom (1.24994× per notch, **0.111 px** anchor error, exact **16.0×** max clamp), constant-size pins (ratio **1.000**), working pin clicks vs non-navigating drags, truthful `aria-live`, SSR `?pin=` exact coordinates + XSS-safe escaping + honest invalid-input handling, and zero horizontal overflow at 390/1440 px. Item `Source map` and spell `Trainer map` pins and `Showing`/`of` counts are **SQL-verified**; zero-source items/spells render honest notes with **0 map art and 0 pins**; `/coverage` all 6 `media_map` and all 3 tested `media_icon` cells are `ok` with an explicitly qualified legend; Ask consistency/accuracy and non-stealing intents pass against SQL ground truth. **0 confirmed REDs** (0 false numbers/coords/provenance, 0 XSS, 0 wave-introduced mobile breaks). **1 non-blocking YELLOW `ui-polish` issue filed (#298)** for two map-caption copy nits (neither misstates a count or layer). Density budget 13/13 routes within budget (exit 0); impeccable has 0 non-advisory findings on all 5 tested URLs at both viewports.
- **Read-only production discipline:** HTTP GET only — **zero POSTs** on production; PostgreSQL SELECT-only via `psql 'dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql' -X -At`; `/home/ian/projects/notthott` never edited. Detached reference worktree `/tmp/qa63-ref-1759979` created at exact target SHA and removed cleanly (`git worktree remove`) at close. Headless Chromium (`/home/ian/.hermes/tools/chromium-1254/chrome-linux64/chrome`) ran with its own `--user-data-dir` and free CDP ports; every browser process was terminated and its profile directory deleted. Verified at close: `ps` shows **zero** `chrome-linux64/chrome` processes running and no `/tmp/qa63-*` or `/tmp/zm-cdp-*` leftovers. Forbidden legacy scripts (`verify_ask_wave2.sh`, `verify_ask_intents.sh`, `verify_ask_spell_cost.sh`, `verify_ask46_capnote.sh`) were **never run** and no issues were filed for them.

---

## 0. Deploy-SHA pin gate & build/export identity (mandatory header)

**Site / target facts (verified live):**
- Target SHA: `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b`
- `deploy.commit` (`/home/ian/notthott-serve/deploy.commit`): `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b`
- `https://notthott.weedlun.me/api/v1/manifest` `code.sha`: `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b` (`code.source: "env"`, `code.short: "d017d1a"`)
- Site build / data build: `1.60.1.71619` (`build_key` `2544a6cbf19971cf97258bcc87b3285c`, locale `enUS`, source `statement-model`)
- Export / release facts: `export.statement_count` = **713,466**; `release` = `{"id":"v2026.12.3","created_at":"2026-12-24T21:30:00Z","matches_served":true,"policy":"live_vs_era"}` (release creation/export stamp `2026-12-24T21:30:00Z`; record JSON `exported_at` is `null` because the Go statement-model server serves the live PG snapshot — reported honestly, not invented). `hotfix.status` `not_recorded`; server tool `notthott-head 0.6.2`.

**OPEN gate (`bash /home/ian/notthott-serve/check-sha.sh d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b`, start of run ~10:12 UTC):**
```text
deployed_sha   d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b
target_sha     d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b
manifest_code  d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```
`deploy.commit` at open = `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b`; manifest `code.sha` at open = `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b`.

**MID-RUN gate:** `check-sha.sh` at `2026-12-26T10:29:24Z` → `verdict MATCH` (identical `deployed_sha` = `target_sha` = `manifest_code`).

**CLOSE gate (`2026-12-26T10:30:03Z`, run immediately after worktree/process cleanup and the last production HTTP request):**
```text
deployed_sha   d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b
target_sha     d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b
manifest_code  d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```
`deploy.commit` at close = `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b`; live manifest `code.sha` at close = `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b`.

---

## 1. Native fast Go HTTP verify scripts (reference worktree at exact target SHA)

All 9 permitted native scripts run against `https://notthott.weedlun.me`. Counts below are exact `^PASS ` and `^FAIL ` line prefixes (`verify_zone_map_zoom_pin.sh` and `verify_layerindex_counters_filters.sh` also print a trailing `RESULT PASS` summary line, which is not counted in `PASS=`).

| Script | Exit code | `^PASS` count | `^FAIL` count | Tail / summary |
| --- | --- | --- | --- | --- |
| `verify_zone_map_zoom_pin.sh` | 0 | 19 | 0 | `RESULT PASS` (incl. CDP wheel, 5-notch 3.05× scale, 4× pin diameter, drag clamp, reset, `?pin` glide, XSS, overflow) |
| `verify_item_spell_source_maps.sh` | 0 | 7 | 0 | `item=ok, spell=ok, legend_live=True, legend_not_held=True` |
| `verify_coverage_maps_truth.sh` | 0 | 7 | 0 | `C4_live_page_map_art_/dungeons/36` PASS |
| `verify_coverage_icons_truth.sh` | 0 | 3 | 0 | `C3_no_false_missing_reason` PASS (`reason_hits=0, cell_hits=0`) |
| `verify_record_maps_and_fields.sh` | 0 | 11 | 0 | `density_budget_all_routes 13/13_within_budget 0_breaches` |
| `verify_record_api_section_parity.sh` | 0 | 9 | 0 | `quest_5_map_pins_parity` PASS (all scripts `map_pins` parity PASS) |
| `verify_ask_consistency_phrasing.sh` | 0 | 17 | 0 | `where_quests_westfall_area_intent` PASS (`intent=area`) |
| `verify_ask_map_accuracy.sh` | 0 | 21 | 0 | `dungeon_entrance_art_img` `/map-art/1436.png` PASS |
| `verify_layerindex_counters_filters.sh` | 0 | 12 | 0 | `RESULT PASS` (trainers counters/q filter/fragment all PASS) |
| **Total** | **all 0** | **106** | **0** | **0 failures** |

---

## 2. Area A — Zone map zoom/pan and `?pin=` deep links (`/zones/40`, `/zones/12`, `/zones/11` surfaces)

Independent CDP tests used **real CDP `Input.dispatchMouseEvent` wheel (`mouseWheel`) and mouse press/move/release** events (not synthetic JS `WheelEvent` dispatches) on headless Chromium at 1440×900 (and 390×844 for mobile checks), with `Emulation.setScriptExecutionDisabled` for the JS-off test. `viewBox` intrinsic art dimensions are `W=1002`, `H=668`.

| Check | Measured values | Verdict |
| --- | --- | --- |
| **A1 JS-off SSR fidelity** (`Emulation.setScriptExecutionDisabled=true` on `/zones/40`) | SVG present with `viewBox="0 0 1002 668"`; `<img src="/map-art/1436.png">` present; Deadmines pin `<circle>` at `cx="382.76" cy="517.7"` = **38.192% × 77.500%** (PR #291 coordinate fix intact; `cx/1002 = 0.38192`), inside `<a class="zone-pin" href="/dungeons/36">`; JS-off toolbar buttons = **0** (progressive enhancement — no dead buttons without JS); full page text content rendered (body innerText 3,612 chars including map, quests, NPCs, objects, provenance table). | PASS |
| **A2a Cursor-anchored wheel zoom (1 notch `deltaY:-100` at landmark `(0.25*W=250.5, 0.40*H=267.2)`)** | `viewBox` width `1002` → `801.636` (`h` 534.424); zoom factor = **1.249944×** (within 1.2–1.3 and of exact 1.25). Screen position of original map point `(250.5, 267.2)` after zoom vs `(sx, sy)` before: **anchor error = 0.111 px** (`< 6 px` threshold). | PASS |
| **A2b Reverse wheel (`deltaY:+100` at same cursor point)** | Scale returns from 1.24994× to **1.000036×** relative to original 1× (i.e. reverses cleanly to 1×, residual `3.6e-5` easing fraction — not 0.8×; my raw log's `0.80006` field was a ratio of post-reversal scale to pre-reversal 1.25 factor, verified by inspecting `vb` width 1001.964). | PASS |
| **A2c Corner/edge anchor** (anchor at map user coords `(970, 30)` near right/top edge, `deltaY:-100`) | Resulting `viewBox`: `x=193.81, y=5.87, w=801.64, h=534.42` → `x+w = 995.45 ≤ 1002`, `y ≥ 0`; `in_bounds = true`; scale `1.24994×`, no off-map jump. | PASS |
| **A2d Max zoom clamp** (12 fast notches then separate 25-fast-notch run) | After 12 fast notches: `viewBox w=68.857, h=45.905`, scale **14.552×** (= `1.25^12`), all numbers finite, in bounds, no NaN, pin diameter still 40.04 px. After **25 fast notches** (`/static/zonemap.js` has `MIN_SCALE=1`, `MAX_SCALE=16`): `viewBox` = `469.26 312.47 62.625 41.75` (`w = 1002/16 = 62.625`), scale = **exact 16.0×** hard clamp, `aria-live` = `Zoom 16.0×`. | PASS |
| **A3 Pan & controls** | Drag at 1× full extent: `dx=0, dy=0` (correctly clamped at full-map view). Real mouse click on `Zoom in` button: scale → **1.2497×**. Subsequent **120 px pointer drag** at that zoom: `viewBox` `dx=+87.37`, `dy=+58.25` user units (pans with cursor direction and stays inside `[0,1002]×[0,668]`, `in_bounds=true`). `Zoom out` click → scale **1.00015×**. `Reset map` click → `viewBox = [0, 0, 1002, 668]` and `aria-live` = `Zoom 1.0×`. Buttons are real `<button>` elements, `tabIndex=0`, `el.focus()` sets `document.activeElement` to each (`Zoom in`, `Zoom out`, `Reset map` all focusable). `aria-live` text truthful: `Zoom 1.2×` at actual scale 1.24994 and `Zoom 1.3×` at 1.250+ (standard 1-decimal rounding of 1.25), `Zoom 1.0×` at reset, `Zoom 16.0×` at max — **never misleading (no 4× text at 1×)**. | PASS |
| **A3 Pin click vs drag on pin** | Real press+release at Deadmines `<circle>` screen center (no movement): `location.pathname` navigated `/zones/40` → **`/dungeons/36`** (`href` intact). Press on pin + 80/40 px drag + release: stayed on **`/zones/40`** (drag does not trigger accidental link navigation). | PASS |
| **A4 Constant-screen-size pins** | Deadmines `<circle>` `getBoundingClientRect().width`: **40.040 px at 1×**, **40.040 px at 3.0514×** zoom (5 notches, ratio **1.000003**), **40.042 px at 4.0002×** zoom (ratio **1.000052**). Ratio `< 1.6` by huge margin — pins do not blow up with map art. | PASS |
| **A5a `?pin=25,40,Alpha%20Rover` SSR** | HTTP 200; exactly 1 `g.url-pin`; circle `cx=250.5, cy=267.2` = **exact** `(0.25*1002, 0.40*668)`; label `Alpha Rover` rendered. Caption verbatim: `Shared URL pin: Alpha Rover at 25, 40 (user-supplied link label, not a database record).` Explicitly identifies label as user-supplied URL label, not a DB record. | PASS |
| **A5b `?pin=` with JS on after settle (1.0 s)** | `viewBox` center = `(250.5, 267.2)` vs target `(250.5, 267.2)` → **center error 0.0 units** (`< 5%` threshold by far); zoomed in `w=334` (~3.0× scale, `aria-live` `Zoom 3.0×`); `g.url-pin` circle `cx=250.5, cy=267.2, r=6.073`, text `Alpha Rover`. | PASS |
| **A5c XSS vectors in `Name`** (`<script>window.__x=1</script>`, `<img src=x onerror=window.__y=2>`, `"><svg onload=window.__z=3>` URL-encoded) | HTTP responses contain no unescaped vector strings and escape `<` as `&lt;` (note: substring `onerror=window.__y=2` appears only inside the escaped text node `&lt;img src=x onerror=...&gt;`, never as an attribute). In Chromium DOM after JS settle: `window.__x`, `window.__y`, `window.__z` all **`undefined`**; `g.url-pin` descendant `script` = 0, `img` = 0, `svg[onload]` = 0 on all 3 vectors; `g.textContent` shows literal escaped label text (truncated cleanly with `…` on long strings: ` <script>window.__x=1</scrip…`). | PASS |
| **A5d Invalid `pin` values** (`abc,50,x`, `50`, `150,10,x`, `NaN,50,x`, `50,NaN,x`, empty `pin=`) | All 6 return **HTTP 200**, **0 `class="url-pin"` groups**, **no `NaN` anywhere in map `<svg>`** (the single `<circle>` inside the map `<svg>` is the legitimate pre-existing Deadmines `a.zone-pin` circle — never a fake URL pin), and honest note `Invalid pin parameter (expected pin=x,y,Label with 0–100 coordinates)`. No server error. | PASS |
| **A5e Other zone `/zones/12?pin=50,50,B`** | HTTP 200, `viewBox 0 0 1002 668`, `.url-pin` circle at **`cx=501.0, cy=334.0`** (= exact `0.5*W, 0.5*H`), label `B` present. (`/zones/11` also covered by repo native zone scripts and shared zone-map handler.) | PASS |
| **A5f Horizontal overflow** | `document.documentElement.scrollWidth` (`body.scrollWidth` identical): 390 px viewport → **375** on `/zones/40` and `/zones/40?pin=50,50,A%20very%20long%20label%20testing%20overflow%20protection` (both `≤ innerWidth 390 + 2`); 1440 px viewport → **1425** (`≤ 1440 + 2`). Map `<svg>` width 341.0 px at 390. | PASS |

---

## 3. Area B — Item source maps, spell trainer maps, `/coverage`, field labels & API parity

### B.a `/items/2589` `Source map` (`data-section="item-source-map"`) — independent SQL cross-check

- **Structure:** section has **1 `<figure>`** (The Barrens, `[The Barrens]` link `/zones/17`, art `/map-art/1413.png` — Linen Cloth's first/highest cluster group of positioned sources in this build) with **30 `<circle data-pin="1">`** elements and **30 `<a href="/npcs/...">` pin links** (30/30 parsed cleanly — circle count matches pin count, no background decor confusion; other circles on zone maps are outside this section).
- **Figure figcaption verbatim:** `Showing 30 of 90 positioned source NPCs (30 pins) · world:questie` (plus `build 1.60.1.71619`).
- **Section bottom `<p>` verbatim:** `NPC sources from community item_source layers (world:eglink, world:polestar); positions are world:questie spawn points, not Forever-addon observed drop locations. Drawn 30 of 635 positioned source NPCs (605 not drawn on these maps; full list in Sources table).`
- **SQL verification of both denominators (PostgreSQL `statements`):**
  - SQL `item_source` rows for `entity_id='2589'`, `property in ('designed','recorded')` with `source_kind='npc'` yield **741 distinct source NPC IDs** (flat `chance` statement rows are separate — `/api/v1/items/2589` `sources_total` 759 is the entry count across flattened sources as verified in QA-62).
  - Distinct source NPCs with at least one valid `0–100` `world:questie` `npc_spawn` point **globally** = **635** → matches bottom note `635`, and `635 − 30 = 605` matches `(605 not drawn on these maps)` exactly.
  - Distinct source NPCs with valid `world:questie` spawn points **in drawn zone `map = 17` (The Barrens)** = **90** → matches figure caption's `of 90` exactly. So figure-caption `Y` is the **zone-local positioned count** (30 drawn of 90 on The Barrens), while bottom `<p>` `Y` is the **global positioned count** (635). Both are exact; the only nit is copy clarity when comparing `of 90` next to `of 635` without the words "in this zone" on the figure line → filed as non-blocking polish in #298 (YELLOW, not a false number).
- **Source membership:** 10/10 first 10 mapped NPC IDs (`3258, 3260, 3261, 3263, 3265, 3266, 3267, 3268, 3269, 3270`) are SQL `item_source` `source_id`s for item `2589` (`source_kind='npc'`, `designed`/`recorded`). PASS.
- **Coordinate accuracy:** 5/5 detailed samples (`3258` (40.60, 45.37), `3260` (42.87, 55.25), `3261` (43.03, 52.26), `3377` (48.54, 84.63), `3378` (48.64, 84.24)) match SQL `npc_spawn` `world:questie` `(x, y)` with `map = 17` — and **all 30/30 pins** match a SQL `world:questie` point on that map (`cx/1002*100` and `cy/668*100` consistent with `aria-label` percentages). Honest caption explicitly states positions are `world:questie` spawns, **not** Forever-addon observed drop locations. PASS.

### B.b Items with `item_source` NPC sources but ZERO positioned `world:questie` spawns

SQL search for items with `designed`/`recorded` `item_source` `source_kind='npc'` rows where **none** of their NPC `source_id`s appear in `world:questie` `npc_spawn` yielded items **537** and **1368** (1 source NPC each, 0 questie `npc_spawn` rows for that NPC):

| Item | HTTP | `Source map` section present | Map art `/map-art/` imgs inside section | `data-pin` pins inside section | Rendered text in section |
| --- | --- | --- | --- | --- | --- |
| `/items/537` | 200 | Yes | **0** | **0** | `Source map world:questie · build 1.60.1.71619 No verified world:questie source positions to map for this item; see Sources table below for item-source rows or data absence.` |
| `/items/1368` | 200 | Yes | **0** | **0** | Same exact honest note (0 map art, 0 pins) |

PASS — zero fake maps on unpositioned sources.

### B.c `/spells/10` Trainer map and `/spells/13375`

- Note on task label shorthand: in this build's PG snapshot spell `10` is named **`Blizzard`** (`/spells/10` `name` field = `Blizzard`), and `/spells/13375` likewise has 0 `trainer_service` rows — IDs and SQL relations below are exact regardless of task shorthand names.
- **SQL `trainer_service` for entity `'10'` (`property='trainers'`, layer `world:eglink`):** NPC IDs `{3047, 4568}` → distinct `N = 2`. SQL `world:questie` `npc_spawn` valid points exist for both → positioned `M = 2` (`{3047, 4568}`).
- **Page `/spells/10`:** 2 `<figure class="record-map">` maps — Undercity (`/map-art/1458.png`, `/zones/1497`, NPC **4568** Anastasia Hartwell `(85.14, 10.03)`, `1 pin · world:questie`) and Thunder Bluff (`/map-art/1456.png`, `/zones/1638`, NPC **3047** Archmage Shymm `(22.76, 14.53)`, `1 pin · world:questie`). Section bottom text: **`2 of 2 trainers positioned in world:questie`**. Page pin NPCs `{3047, 4568}` ⊆ SQL trainer IDs; `M=2, N=2` match SQL; `1 pin` singular on each single-pin map. PASS.
- **`/spells/13375`:** SQL `trainer_service` rows = **0** (`N=0`, `0` positioned). HTTP **200**, `Trainer map` section present with **0** map art images and **0** pins, text verbatim: `No verified world:questie positions for this spell's recorded trainers (no trainer_service rows in held layers).` PASS — no fake empty map.

### B.d Labels, singular grammar, and field `<td>` ↔ API parity

- `/quests/5` row `data-field="description"` `<th>` = **`Description`** (not `Completion text`). `/spells/10` `data-field="power_cost"` `<th>` = **`Power cost`** (`<th>` value `Power cost`, not raw `power_cost`). Both PASS (also asserted by `verify_item_spell_source_maps.sh`).
- `/npcs/1213` map caption verbatim: `1 pin for 1 verified zone points here (1 total) · world:questie`. `1 pin` itself is singular (not `1 pins` — check passes), but `1 verified zone points` has a plural `points` after `1` → **YELLOW polish nit** included in issue **#298** (source `record_maps.go:539`).
- Field value ↔ `/api/v1/{kind}/{id}` `fields` spot-checks (all pages HTTP 200, API keyless 200; `<td>` text compared after stripping wrapper `<div>`):

| Record | Exact verbatim `<td>` text == JSON `fields` values | Pre-existing display-formatted scalar rows (`<td>` ↔ exact JSON value) | Description parity |
| --- | --- | --- | --- |
| `/quests/5` (`fields` scalars) | **6+ exact verbatim** (spot-checked `title` `Jitters' Growling Gut`, `level` `20`, `min_level` `17`, `zone_name` `Duskwood`, `type` `0`, `classes` `0`, `races` `4294967373` — 8 exact rows total) | `side`: `Alliance` ↔ API `1` (enum label); `zone`: `[Duskwood]` link ↔ API `10` (zone link) — unchanged display formatting from QA-62 | API description has literal `\n\n`; HTML renders `<br>` line breaks inside `whitespace-normal` `<div>` (same text, house render formatting) |
| `/spells/10` | **6/6 exact verbatim**: `name` `Blizzard`, `description`, `icon_id` `135857`, `power_cost` `320 Mana`, `subtext` `Rank 1`, `aura_description` (`$1279976s1 Frost damage every $t3 $lsecond:seconds;.` — raw template preserved verbatim in both page and API, consistent with `Spell lookup + detail` depth gap) | none in sampled set — 0 formatting diffs | exact verbatim |
| `/items/2589` | **3 exact verbatim** among its 8 API-scalar-backed rows: `name` `Linen Cloth`, `item_level` `5`, `icon_id` `132889` (page also has `id` row 2589 outside `fields`) | `quality` `Common (1)` ↔ `quality_id` 1; `required_level` `0 (no minimum level)` ↔ 0; `inventory_type` `Non-equippable (0)` ↔ 0; `buy_price` `55c` ↔ 55; `sell_price` `13c` ↔ 13 — **all 5 match QA-62's documented display formatting verbatim** (QA-62 line 134 recorded `buy_price 55 (55c)` and `quality_id 1 (Common (1))`) | `description` null on item 2589 (row not rendered as scalar) |

Verdict on B.d parity: **PASS — API parity unchanged on `d017d1ab`**; the non-verbatim cells are long-standing human display labels (`Alliance`, `55c`, `Common (1)`) or `<br>` line-break rendering already verified in QA-62, not Wave 3 regressions and not value contradictions.

### B.e `/coverage` cells and legend truthfulness

- All 6 `media_map` cells have `data-status="ok"` simultaneously: `item.media_map`, `spell.media_map`, `npc.media_map`, `object.media_map`, `quest.media_map`, `dungeon.media_map` — all **6/6 `ok`**.
- All 3 tested `media_icon` cells have `data-status="ok"`: `item.media_icon`, `spell.media_icon`, `item_set.media_icon` — **3/3 `ok`** simultaneously (plus cross-checked by `verify_coverage_icons_truth.sh` exit 0).
- `Media: map` legend row (`<th>Media: map</th><td>`) verbatim text:
  > `Map pins or map art on record pages; a cell is ok when the kind's map data is present. Covers zone maps, NPC/object world:questie spawn maps, quest giver/finisher maps, and dungeon Entrance maps on exterior zone art (interior dungeon floor maps are not yet surfaced and are not required for ok). Also live: item source maps (NPC source pins) and spell trainer maps with world:questie positions; items or spells with 0 positioned sources/trainers show an honest note and table instead of a blank map. By design for item_set/faction/reputation (not geographic records).`
- **Overclaiming judgement:** **Truthful, not overclaimed — PASS.** It explicitly qualifies item/spell maps to those *with* `world:questie` positions and explicitly states items/spells with 0 positioned sources/trainers show an honest note instead of a blank map — which our B.b and B.c tests confirmed live. Interior dungeon floor map limitation is also explicitly stated.
- Stale `held for item` / `held for spell` map text contradicting `ok` cells: **0 hits**. `item.media_map`/`spell.media_map` do not appear in the Missing/Held/N-A detail tables (only `item_set.media_map`, `faction.media_map`, `reputation.media_map` appear there as `n/a · by design`, and a design note that member item locations are covered by `item.media_map`). PASS.

### B.f Horizontal overflow (`scrollWidth <= innerWidth + 2`)

| Route | `390×844`: `scrollWidth` / `innerWidth` | `1440×900`: `scrollWidth` / `innerWidth` | Result |
| --- | --- | --- | --- |
| `/items/2589` | 375 / 390 | 1425 / 1440 | PASS |
| `/spells/10` | 375 / 390 | 1425 / 1440 | PASS |
| `/quests/5` | 375 / 390 | 1425 / 1440 | PASS |
| `/coverage` | 375 / 390 | 1425 / 1440 | PASS |
| `/zones/40` (+ long-label `?pin=`) | 375 / 390 | 1425 / 1440 | PASS |

---

## 4. Area C — Ask consistency and accuracy (`/api/v1/ask` JSON + `/ask` HTML, cross-checked to SQL)

Native scripts `verify_ask_consistency_phrasing.sh` (17/17 PASS) and `verify_ask_map_accuracy.sh` (21/21 PASS) both exit 0. Independent results below:

### C.1 Polestar-only yard spawn entities (have `world:polestar` `npc_spawn` `points`, zero `world:questie` rows)

Note on the task's shorthand `Riding Wolf 359`: SQL entity `359`'s `name` is **`"Riding Wolf (Winter)"`** (`359` is the NPC ID, not part of its name; other SQL `Riding Wolf` names include `Riding Wolf (Black)` #356, `(Brown)` #358, `(Gray)` #4268). The literal query `where is Riding Wolf 359` returns `place_not_found` because no NPC is literally named `Riding Wolf 359` (honest name miss, not a layer misattribution). Querying the **exact SQL name** `where is Riding Wolf (Winter)` resolves to NPC 359 and behaves identically to our other 4 Polestar-only picks.

| Entity (SQL `id`, exact SQL `name`) | SQL Polestar point count | `/api/v1/ask` `status` / `reason` | `view` rows / HTML `<circle>` count | Trace + `layers` layer name | Withheld body text verbatim |
| --- | --- | --- | --- | --- | --- |
| 219 `Groundskeeper Lomar` | 1 (`map 0`, world coords) | `not_found` / `map_zone_not_found` | 0 / 0 | `layers · world:polestar (1.60.1.71346)`; `layers[].layer = world:polestar` | `No map location matches "where is Groundskeeper Lomar" in this build. Reason: map_zone_not_found. 1 world-yard source point withheld from map projection (world-yard source points withheld from map projection are never plotted as zone-percent pins).` |
| 420 `Shagu` | 1 | `not_found` / `map_zone_not_found` | 0 / 0 | `world:polestar` only (never hardcoded `world:questie`) | Same pattern: `1 world-yard source point withheld from map projection (world-yard source points withheld from map projection are never plotted as zone-percent pins).` |
| 460 `Alamar Grimm` | 1 | `not_found` / `map_zone_not_found` | 0 / 0 | `world:polestar` | Same singular text (`1 world-yard source point`, not `1 ... points`) |
| 658 `Sten Stoutarm` | 1 | `not_found` / `map_zone_not_found` | 0 / 0 | `world:polestar` | Same singular text |
| **359 `Riding Wolf (Winter)`** (exact name for NPC 359) | 1 (`{"x":2153,"y":-4657,"map":1}`) | `not_found` / `map_zone_not_found` | 0 view rows / 0 plotted | trace `npc · 359`, `layers · world:polestar (1.60.1.71346)` | `... 1 world-yard source point withheld from map projection (world-yard source points withheld from map projection are never plotted as zone-percent pins).` |
| 271929 `Shen'dorei Windwell` (multi-point plural check) | **378** yard points | `not_found` / `map_zone_not_found` | 0 pins | `layers: ['world:polestar']` | `No map location matches "where is Shen'dorei Windwell" in this build. Reason: map_zone_not_found. 378 world-yard source points withheld from map projection.` (clean plural, **no** extra parenthetical on multi-point path) |

- All return HTTP 200 on both JSON and `/ask` HTML, consistent `status: not_found` and `reason: map_zone_not_found` (`intent: map_locate`), **0 plotted pins**, **no world-yard coordinates >100 drawn**, correct singular/plural `point`/`points` grammar, and `world:polestar` in both `trace` and `layers`. On `/ask` for these entities there is no map SVG and no map-pin `<tbody>` — the single small table on the page is a 3-row `source_layers / source_points / withheld_note` provenance summary table (`source_layers world:polestar`, `source_points world:polestar: map 0 (-1506.00, -1838.50) world yards`, `withheld_note ...`), which **explicitly labels the raw values as world yards withheld**, never as map pins. Honest and clear.
- **Extra parenthetical classification (explicitly requested):** on the singular 1-point path, `body` repeats `withheld from map projection` inside the parenthetical (`... 1 world-yard source point withheld from map projection (world-yard source points withheld from map projection are never plotted as zone-percent pins).`). It is **not self-contradictory** — clause 1 states the count of withheld points and the parenthetical states the policy/consequence (never plotted as zone-% pins) — just clunky/repetitive phrasing that does not appear on the 378-point path. **Triage: WHITE** (cosmetic repetition only; fully truthful, no false number/coord/provenance, not filed as a ticket).
- Ambiguous/unmatched name check: `where is Shadowy Figure` returned `place_not_found` with `layers: statement-model` and **no** withheld note; SQL `count(distinct entity_id)` for `kind='npc', property='name', value='"Shadowy Figure"'` = **6** — 6 distinct NPCs share that exact name, so `place_not_found` is honest ambiguity protection, not a false layer claim.

### C.2 Sentinel-only entities (only `(-1,-1)` `world:questie` points)

SQL verified `entity_id` 598, 622, 634 each hold a single point `{"x": -1, "y": -1, "map": 1581}`:

| NPC | Name | `status` / `reason` | Pins (JSON `view.rows` / HTML `<circle>`) | `body` verbatim | `layers` trace |
| --- | --- | --- | --- | --- | --- |
| 598 | `Defias Miner` | `not_found` / `map_zone_not_found` | 0 / 0 | `No map location matches "where is Defias Miner" in this build. Reason: map_zone_not_found. 1 sentinel (-1,-1) or out-of-range source point excluded.` | `layers · world:questie (1.60.1.69893)`, `layers[].layer = world:questie` |
| 622 | `Goblin Engineer` | `not_found` / `map_zone_not_found` | 0 / 0 | Same with `1 sentinel (-1,-1) or out-of-range source point excluded.` | `world:questie` |
| 634 | `Defias Overseer` | `not_found` / `map_zone_not_found` | 0 / 0 | Same with `1 sentinel (-1,-1) or out-of-range source point excluded.` | `world:questie` |

PASS — 0 pins, truthful sentinel exclusion note matching exact SQL point count (1 each), `world:questie` layer trace (consistent with `verify_ask_consistency_phrasing.sh` expectations).

### C.3 Nonexistent gibberish

`where is ZxqwertyNonexistent999` → HTTP 200, `status: not_found`, **`reason: place_not_found`** (not `map_zone_not_found`), `main: "No location found"`, `body` = `No map location matches "where is ZxqwertyNonexistent999" in this build. Reason: place_not_found.` — **no fake withheld note**, 0 pins, `layers: statement-model`. PASS.

### C.4 Dungeon entrance intents and non-stealing controls

| Query | `status` | `intent` | `reason` | `main` / key detail |
| --- | --- | --- | --- | --- |
| `what is the entrance to Deadmines` | `answered` | **`dungeon.entrance`** | null | `Deadmines entrance: 38.2, 77.5 (percent) on ui_map 1436`; HTML has `/map-art/1436.png` and 1 `<circle cx="382.76" cy="517.70">` |
| `where is the entrance to Deadmines?` | `answered` | **`dungeon.entrance`** | null | Identical `main`, `body`, trace and pin `(382.76, 517.70)` on UiMap 1436 |
| `where is Stormwind` (control) | `ambiguous` | **`map_locate`** (not `dungeon.entrance`) | `locate_ambiguous` | Honest ambiguity body listing 8 `Stormwind...` NPC candidates, refuses to guess map |
| `how do I get from Stormwind to Ironforge` (control) | `answered` | **`route_flight`** (not `dungeon.entrance`) | null | `Flight route from Stormwind, Elwynn to Ironforge, Dun Morogh: 1 leg(s)`, `client:TaxiNodes.ContinentID`, route graphic rendered |
| `what is the cost of Frostbolt` (control) | `ambiguous` | **`spell.fact`** (not `dungeon.entrance`) | null | `59 possible matches` candidate list (many Frostbolt ranks + variants), no fake single-spell cost |
| `mana cost of Frostbolt` (control) | `ambiguous` | **`spell.fact`** (not `dungeon.entrance`) | null | Same `spell.fact` intent, not entrance |

- **Page↔Ask consistency:** `view.rows[0]` = `ui_map 1436, x 0.382 (38.2%), y 0.775 (77.5%)`. `/api/v1/dungeons/36` `entrance` = `{"ui_map": 1436, "x": 0.382, "y": 0.775}`; `/dungeons/36` SVG circle is `cx="382.764" cy="517.7"` (Ask rounds `382.764` → `382.76` and `517.70` — sub-0.004-unit rounding of the identical point on `1002×668`). Art `/map-art/1436.png` matches on both. PASS on coordinates/UiMap/intent/art consistency.
- **Non-blocking wording observation (pre-existing since #274/#284, WHITE/YELLOW note, not filed):** Ask's `body` says `Zone not recorded in our data (zone_not_recorded; zone_name null).` (`view.gaps` `[{"code":"zone_not_recorded"}]`, `zone_name: null`), whereas `/dungeons/36` Getting there block renders `Entrance map: [Westfall] (38.2, 77.5) on UiMap 1436 — derived from entrance UiMap (annot:cjber, build 1.60.1.71542); zone not recorded in client dungeon data. gaps: zone_not_recorded`. Both disclose the exact same gap code; Ask's phrase `in our data` is slightly broader than the page's precise `in client dungeon data` because UiMap 1436 → Westfall is resolvable from zone data (page links `[Westfall]`). Coordinates and provenance layers are 100% accurate and `gap · zone_not_recorded` is disclosed openly in trace. Not a RED; noted honestly here.

### C.5 Capped locate query (`where is Scourge Invasion Minion, finder`)

- `status: answered`, `intent: map_locate`.
- `main` verbatim: `Scourge Invasion Minion, finder — 120 of 168 pins on Blasted Lands (UiMap 1419)`.
- `body` verbatim: `Npc 16356 (Scourge Invasion Minion, finder) located on Blasted Lands, UiMap 1419: Scourge Invasion Minion, finder: 120 of 168 pins (world:questie, approx). Coordinates are zone percent, not yards.`
- Structured JSON: `view.layers[0]` `shown: 120`, `total: 168`; `view.total_matching = 168`, `view.cap = 120`, `view.rows` length = **120**.
- **SQL ground truth:** NPC `16356` has `world:questie` spawn points across several maps (`map` distribution `{440:252, 618:222, 4:168, 16:168, 46:163, 139:156}`); SQL count of `world:questie` points for `entity_id='16356'` with **`map = 4` (Blasted Lands, zone 4, UiMap 1419 — `view.zone` selected by Ask)** = **168**, and all 168 are valid `0–100` coords. So `total` 168 is the exact SQL count on the chosen zone (not the global multi-zone total).
- HTML `/ask`: map `<svg>` `<circle>` count = **120** == `shown`; map `<tbody>` data `<tr>` count = **120** == `shown`; all 120 circle coordinates fall inside `viewBox` bounds and all 120 `view.rows` `(x, y)` values are in `[0, 100]`. PASS.

---

## 5. Area D — Impeccable detector, density budget, cross-wave smoke & trust wedges

### Impeccable `detect` at 1440×900 and 390×844

Command: `TMPDIR=/tmp/imp-tmp /home/ian/.hermes/skills/creative/impeccable/scripts/impeccable detect <url> --json --viewport <vp>`.

| URL | 1440×900 findings | 390×844 findings | Finding breakdown & triage |
| --- | --- | --- | --- |
| `/zones/40` | **0** | **2** (both `severity: "advisory"`, `antipattern: "straggler"`) | `figcaption` line wrap leaving `1.60.1.71619` alone on last of 2 lines (24% of measure); `p.disclaimer` footer wrap leaving `"countries."` alone on last of 5 lines (15%). **WHITE / pre-existing advisory polish** (the exact same `p.disclaimer` straggler appears on every page; zero W3 anti-patterns, contrast or touch-target findings). |
| `/items/2589` | **0** | **1** (`advisory` `straggler`) | Same pre-existing `p.disclaimer` `"countries."` footer advisory. Not new W3 markup. |
| `/spells/10` | **0** | **1** (`advisory` `straggler`) | Same pre-existing `p.disclaimer` footer advisory. |
| `/quests/5` | **0** | **1** (`advisory` `straggler`) | Same pre-existing `p.disclaimer` footer advisory. |
| `/ask?q=where+is+Godric+Rothgar` | **0** | **1** (`advisory` `straggler`) | Same pre-existing `p.disclaimer` footer advisory. |

**Zoom toolbar touch targets at 390×844 (measured `getBoundingClientRect()`):**
- `Zoom in`: **32 × 32 px** (font-size 12px)
- `Zoom out`: **32 × 32 px**
- `Reset map`: **48.25 × 32 px**

All button heights are **32 px** — comfortably above both 24 px (WCAG 2.2 AA) and 30 px house minimums. No `badge-xs` regressions and no new W3 detector findings.

### Density budget full run (from detached target-SHA worktree, budget unedited)

`python3 toolkit/scripts/density_budget.py --base https://notthott.weedlun.me --budget toolkit/density-budget.json` → **exit code 0** (13/13 `ok`, 0 breaches). Method M counts SVG `<text>` separately as map label words (`labels` column below); budgets passed on reading words with large headroom.

| Route | Reading | Labels | Hidden | DOM | Max reading budget | Status |
| --- | --- | --- | --- | --- | --- | --- |
| `/models/coverage` | 324 | 0 | 14 | 338 | 1500 | ok |
| `/zones/44` | 475 | 16 | 1045 | 1536 | 800 | ok |
| `/quests/5` | 257 | 0 | 319 | 576 | 487 | ok |
| `/npcs/2671` | 247 | 0 | 50 | 297 | 295 | ok |
| `/items/19019` | 296 | 0 | 113 | 409 | 440 | ok |
| `/items/733` | 240 | 0 | 109 | 349 | 397 | ok |
| `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F` | 139 | 0 | 12 | 151 | 158 | ok |
| `/ask?q=what+level+should+I+be+for+Uldaman%3F` | 164 | 0 | 12 | 176 | 164 | ok |
| `/` | 199 | 0 | 12 | 211 | 235 | ok |
| `/vendors/66` | 264 | 0 | 474 | 738 | 665 | ok |
| `/trainers/542` | 160 | 0 | 583 | 743 | 219 | ok |
| `/diff` | 238 | 0 | 1449 | 1687 | 800 | ok |
| `/data-releases` | 165 | 0 | 47 | 212 | 800 | ok |

### Cross-wave smoke & trust wedges

- `verify_layerindex_counters_filters.sh`: **exit 0** (12 `^PASS` + `RESULT PASS`; trainers counter `1-60_of_423`, `q='Khelden'` rows 1 / total 1, clear filters href `/trainers`, htmx fragment without `<html>`).
- `/data-releases/v2026.12.3` (HTTP 200): `<td>` status cells contain **exactly 7 `match` and 0 `mismatch`** → **7/7 `match`** trust wedge intact.
- `/coverage` `media_icon` cells for `item`, `spell`, `item_set` all `data-status="ok"` (`verify_coverage_icons_truth.sh` exit 0, 0 false missing reasons).
- `/coverage` `data-status` cells on record API (`item.record_api`, `spell.record_api`, etc.) remain `ok` and native API section parity script exited 0.

---

## 6. Child issues filed

Exactly **1** issue filed — a non-blocking YELLOW polish issue; label set verified by `gh issue view` to be **`["ui-polish"]` ONLY** (no `pilot-issue2pr`, no `bug` label, issue `OPEN`). Zero `bug`/RED issues filed because no confirmed RED exists.

| Issue | Labels | Severity / type | Title & URL |
| --- | --- | --- | --- |
| **#298** | `ui-polish` | YELLOW `ui-polish` (code copy fix, not false numbers) | [ui-polish: record-map figcaption grammar (1 ... points) and zone-vs-global denominator clarity](https://github.com/ianweedlun/notthott/issues/298) |

Evidence inside #298:
1. `/npcs/1213` rendered `1 pin for 1 verified zone points here (1 total)` — hardcoded plural `points` in the 1-count branch at `head/internal/surfaces/records/record_maps.go:539`. Expected `1 verified zone point`.
2. `/items/2589` figure caption `Showing 30 of 90 positioned source NPCs (30 pins)` (90 = SQL zone-17 positioned source count) juxtaposed with bottom note `Drawn 30 of 635 positioned source NPCs (605 not drawn...)` (635 = SQL global positioned source count). Both denominators verified exact in PostgreSQL; proposed explicit `in this zone` wording on the figure caption (`record_maps.go:1445`) so 90 vs 635 cannot be misread as a contradiction.

Not filed as tickets (triage discipline): WHITE parenthetical repetition on singular Polestar Ask `body`; WHITE pre-existing `straggler` advisory on global footer `p.disclaimer`; WHITE pre-existing Ask `zone_not_recorded` phrase `in our data` vs page `in client dungeon data` (explicit gap flag, accurate coords/provenance); `skip`/baseline legacy script debt excluded by card.

---

## 7. §4 parity sign-off on exact `d017d1ab` and `FEATURES.md` edit spec

Read `FEATURES.md` §4 at exact target SHA (worktree, includes PR #296 QA-61/QA-62 updates). Spot-checked all **17** of QA-62's PASS rows on `d017d1ab` (deep live DOM/CDP/SQL checks on the 7 Wave-3-touched rows and 1 URL + `/api/v1` JSON spot-checks on the other 10, plus full native verify scripts). All **17 sign PASS** on `d017d1ab`. QA-62's 3 `N/A-skip` rows (`Pets / mounts / events / titles / consumables`, `Buffs & nerfs`, `Corrections`) remain `N/A-skip` (re-confirmed `/mounts`, `/titles`, `/pets`, `/events` all HTTP 404 on `d017d1ab` and Verdict `wait-for-data / skip` / `wait-for-data` / `exists (live); parity needed on public log` backing still accurate — untouched in JSON). All pure `skip` rows (`Accounts / social / community`, `Companion addon`, `DPS sim / logs / replay / rankings`, `Armory / live / journal`, `LFG / guild tools / recruit`, `News / guides / blue tracker` if `skip` in table — every `skip` row in §4 left completely untouched) keep their exact `skip` verdict (`skip` stays `skip`, omitted from JSON).

### Explicit §4 sign-off table on `d017d1ab`

| Feature | QA-63 verdict (PASS/N/A-skip/FAIL) | Evidence on `d017d1ab` |
| --- | --- | --- |
| `Item lookup + detail` | PASS | `/items/2589` 200 (`Linen Cloth`, Sources `Showing 30 of 759`), new `Source map` 30/30 pins SQL `world:questie`-matched & 10/10 NPCs in `item_source`; items 537/1368 honest no-position note with 0 art/0 pins; `/coverage` `item.media_map` `ok` with qualified legend; `/api/v1/items/2589` `sources` 30 / `sources_total` 759 and scalar parity verified; native source-map + parity scripts exit 0. Stale backing claim `item source maps still held (item.media_map D1-7)` replaced in JSON. Verdict stays `exists (live); parity needed on depth`. |
| `Spell lookup + detail` | PASS | `/spells/10` (name `Blizzard`) + `/spells/21992` 200; `Trainer map` plots `{3047,4568}` = SQL `trainer_service` set and `2 of 2 trainers positioned` = SQL count; `/spells/13375` (0 trainer rows in SQL) honest note with 0 art/0 pins; `Power cost` and `Description` labels verified; `/api/v1/spells/10` `taught_by` 2/2 parity; `/spells/21992` still raw `$s1`, `$x1`, `$27648s1%`, `$d` with generic hero and no resolved `−20` (honest depth gap). Added `Trainer map` backing and fixed stale `where_we_win` `Template-variables panel` phrase. Verdict stays `exists (live); parity needed on depth`. |
| `Quest lookup + detail` | PASS | `/quests/5` and `/quests/65` 200; `description` `<th>` is `Description`; 6+ verbatim scalar `<td>` ↔ API `fields` matches (`side`/`zone` use pre-existing label/link formatting); `verify_record_api_section_parity.sh` exit 0 (`quest_5` and `quest_65` `map_pins` == SVG circles == SQL `world:questie` pins); density `/quests/5` 257 reading words ok. Current backing already accurate — omitted from edit JSON, signed on QA-63. Verdict `exists (live); parity needed` unchanged. |
| `Zone pages` | PASS | `/zones/40` (Westfall, UiMap 1436, Level 10–20 anchor, 53 quests, 1 derived Deadmines pin) and `/zones/12` 200; new interactive cursor-anchored wheel zoom/pan + `?pin=` live (Area A numbers); JS-off SSR map art + pin at 38.2%/77.5% intact; `/api/v1/zones/40` 200 `uimap_id` 1436; OpenAPI 30 paths. Backing updated to mention interactive zoom and QA-63; Verdict `exists (live); parity needed on depth` kept (zone spawn/service layers and zone guide depth gap remain). |
| `Item sets` | PASS | `/item-sets/1577` 200 and `/api/v1/item-sets/1577` 200 (`fields.bonuses` spells `Attack Power 12`, `threshold` 2 etc., icon/API structure live); existing QA-62 backing accurate, no Wave 3 regression. Verdict `exists (live)` unchanged (omitted from JSON). |
| `Interactive maps + pins` | PASS | `/zones/40` now genuinely has `/static/zonemap.js` interactive wheel/drag zoom (factor 1.24994, anchor error 0.111 px, edge clamp in bounds, exact 16.0× max clamp, 120 px drag pan in bounds), constant-screen pins (ratio 1.000 at 4×), focusable 32px-high buttons, truthful `aria-live`, working pin `<a>` click vs non-navigating drag, JS-off SSR fallback, and exact XSS-safe provenance-labeled SSR `?pin=` deep links. NPC/item/spell/quest/dungeon maps verified as static SSR SVG+art maps (no `zonemap.js`). Verdict stays **`exists (live); parity needed on depth`** vs ForeverDB `/maps` (flight/service/rare layers, layer toggles and on-map zone spawn pins not surfaced; `/zones/40` still has only the 1 derived entrance pin). JSON replaces stale `no pan/zoom` text with full measured QA-63 evidence. |
| `Dungeons / raids` | PASS | `/dungeons/36` 200 (`Entrance map: [Westfall] (38.2, 77.5) on UiMap 1436`, `/map-art/1436.png`, SVG pin 382.764/517.7); `/api/v1/dungeons/36` `entrance` = `{ui_map:1436, x:0.382, y:0.775}`; entrance map static SSR (not zoom JS). Existing QA-62 backing accurate, omitted from JSON. |
| `Vendors / trainers` | PASS | `/vendors` 200 and `/api/v1/vendors` 200 (`total` 68, `counts.vendors` 68); `/trainers` covered by `verify_layerindex_counters_filters.sh` exit 0 (`423` trainer counter matches rows); 390px overflow clean on record/trainer patterns; existing QA-62 backing accurate, omitted from JSON. Verdict `exists (live)` unchanged. |
| `Reputation` | PASS | `/factions/72` 200 and `/api/v1/factions/72` 200 (`fields.conflict_quest_count` 658 matching QA-62 value, 369,864-byte SSR page); existing QA-62 backing (`700` quests, `253` factions, `2,644` summary) unchanged by Wave 3 and consistent, omitted from JSON. Verdict `exists (live); parity needed on depth` unchanged. |
| `Item stat filters` | PASS | `/items?level_min=10&level_max=20` HTTP 200 (53,487-byte filtered SSR page); `/api/v1/items` 200 (`total` 32,104 served items, documented pagination `page_size`); invalid-param 400 behavior unchanged (native scripts / backing); existing QA-62 backing accurate, omitted from JSON. |
| `Forever-vs-Classic labels` | PASS | `/diff` 200 and `/api/v1/diff` 200 (`policy` live-vs-era structure, `kinds`/`fields` arrays intact; density `/diff` 238 reading words within 800 budget); `/data-releases/v2026.12.3` 7/7 `match`. Existing backing accurate, omitted from JSON. |
| `Search` | PASS | `/search?q=Godric` 200 and `/api/v1/search?q=Godric` 200 (`count` 3, top result `id` 1213 `kind` `npc` `name` `Godric Rothgar` path `/npcs/1213`); existing backing accurate, omitted from JSON. |
| `Ask (natural language)` | PASS | `/ask?q=where+is+Godric+Rothgar` and `/api/v1/ask` 200 (`answered`, `map_locate`, pin 47.69/41.42 UiMap 1429 `world:questie`); entrance paraphrases → `dungeon.entrance` (38.2, 77.5, UiMap 1436) matching `/dungeons/36` and API `entrance`; non-stealing controls route to `map_locate`/`route_flight`/`spell.fact`; capped locate `120 of 168` exact vs SQL map=4 count with 120 circles and 120 rows; sentinels excluded truthfully and Polestar yard points honestly withheld as `not_found`/`map_zone_not_found` with `world:polestar` trace. Re-verified **`we already beat`** kept; backing refreshed in JSON to document capped-pin truthfulness and the explicit Polestar-withholding tradeoff. |
| `Free JSON API` | PASS | `/api/v1/manifest` 200 and `/api/v1/openapi.json` 200 with **`paths` = 30**; all probed `/api/v1/*` endpoints keyless GET 200 and agreeing with HTML; Wave 3 did not break record arrays (native `verify_record_api_section_parity.sh` exit 0). Existing backing accurate, omitted from JSON. |
| `Embeddable tooltips` | PASS | `/embed` 200 and `/api/v1/items/19019` 200 (`Thunderfury, Blessed Blade of the Windseeker`, fields JSON intact); `verify_item_spell_source_maps.sh` icon checks PASS; existing QA-62 backing accurate, omitted from JSON. Verdict `exists (live)` unchanged. |
| `Open source / self-host` | PASS | `/api/v1/manifest` 200 public without credentials and exposes exact deployed `code.sha` `d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b` matching `deploy.commit` and `check-sha.sh` MATCH; `LICENSE`/`docs/evidence/SELF-HOST.md` in target tree unchanged. Verdict `we already beat` and backing remain true (existing string cites historical QA-62 `23d3d6fc` as dated example — accurate, omitted from JSON). |
| `Ads / affiliate / auction house` | PASS | `/items/2589` and site pages have **0** external `<script src="http...">` and **0** `<iframe>`; API serves full JSON keylessly with no paywall; existing backing accurate, omitted from JSON. Verdict `we already beat` unchanged. |
| `Pets / mounts / events / titles / consumables` (QA-62 `N/A-skip` row) | N/A-skip | Re-confirmed `/mounts`, `/titles`, `/pets`, `/events` all HTTP 404 on `d017d1ab`; Verdict `wait-for-data / skip` kept untouched (owner `skip` component untouched). |
| `Buffs & nerfs` (QA-62 `N/A-skip` row) | N/A-skip | Verdict `wait-for-data` and sharpened QA-62 backing (≥2 pinned per-build snapshots gap) unchanged; live `/diff` still `live_vs_era` policy, not build-over-build. Omitted from JSON. |
| `Corrections` (QA-62 `N/A-skip` row) | N/A-skip | Write path never POSTed (read-only prod rule); current Verdict `exists (live); parity needed on public log` and backing unchanged. Omitted from JSON. |

### Machine-readable edit spec

File written: `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA63.json`
- Keys (only rows with backing and/or `where_we_win` edits — 5 rows): `Item lookup + detail`, `Spell lookup + detail`, `Interactive maps + pins`, `Zone pages`, `Ask (natural language)`.
- Unchanged rows omitted per task rule so orchestrator touches only real changes.
- Verified programmatically before completion:
  - `assert all('|' not in v for spec in d.values() for v in spec.values() if isinstance(v,str))` → **True** (zero `|` characters in any string value).
  - Every key matches an exact `Feature` string in `FEATURES.md` §4 at target SHA.
  - Verdict strings use house vocabulary (`exists (live); parity needed on depth` for the four map/detail rows where ForeverDB guide/service/tooltip depth gaps remain, and `we already beat` for `Ask (natural language)` vs ForeverDB's unobserved Ask). No pipes introduced into Markdown table cells.

---

## 8. Cleanup verification

- Detached worktree `/tmp/qa63-ref-1759979` removed via `git -C /home/ian/projects/notthott worktree remove --force /tmp/qa63-ref-1759979` (confirmed absent from `git worktree list`).
- Removed temporary scripts/HTML dumps (`/tmp/qa63_cdp.py`, `/tmp/qa63_bc.py`, `/tmp/qa63_*.html`, `/tmp/qa63_issue_body.md`) and `/tmp/imp-tmp`. Raw measured JSON results retained only inside this task's Kanban scratch workspace (`cdp_results.json`, `bc_results.json`, `s4_probes.json`, `density_out.txt`, `imp/*.json`) — outside the repo and `/tmp`.
- `ps -eo pid,args | grep chrome-linux64/chrome` returned **zero** Chrome processes (all CDP sessions `terminate()`d + `wait()`ed and every `--user-data-dir` temp dir deleted via `shutil.rmtree`). No temporary HTTP servers were started. Final `check-sha.sh` run after cleanup returned `verdict MATCH` at `2026-12-26T10:30:03Z`.
