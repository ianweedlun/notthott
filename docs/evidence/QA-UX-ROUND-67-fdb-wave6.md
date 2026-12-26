QA ROUND 67 — Wave 6 adversarial QA (zone service map layer / zone+chain localStorage quest checklists) + §4 sign-off
deployed_sha   5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8
target_sha     5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8
manifest_code  5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH

# QA-UX-ROUND-67 — adversarial QA on Wave 6 (`fdb-wave-6`, PR #307) and §4 feature-parity sign-off

**Overall verdict: GREEN — 0 confirmed REDs.** No GitHub issues filed (card protocol files issues for confirmed REDs; none reproduced). Owner PR #279 never touched. All production and loopback traffic **GET-only** (0 POST requests made anywhere in this round, including spare tests — none were needed). `notthott-qa` was read directly from `/home/ian/.hermes/profiles/dwight/skills/.archive/notthott-qa/SKILL.md` (`skill_view('notthott-qa')` returns not-found because the skill is archived; `notthott` and `impeccable` skills loaded normally).

- **W6-1 Zone map services layer:** GREEN. Independent read-only SQL on `oracle_v2_2b1030a5` matched every plotted service pin on 5 zones (12, 17, 40, 85, 33): exact NPC ID sets, SQL `subname` role per NPC, representative coordinates (`0<=x,y<=100`, `map == zoneID`), circles == `<tbody>` row counts, exact captions and explicit `world:polestar` role / `world:questie` position provenance. Filter isolation clean across `npc`/`default`/`none`/`services`/`both`/`object`/`bogus`; zero-service `/zones/1` renders honest `0 of 0` note with map art and 0 fake circles. Constant pin screen size verified under real wheel zoom (40.040 px → 40.042 px screen diameter).
- **W6-2 Shared localStorage quest checklists:** GREEN on both public and loopback origins in real headless Chrome (`Chrome for Testing 1260`, CDP with real mouse clicks/wheel) AND in a separate JavaScript-disabled Chrome process (`--blink-settings=scriptEnabled=false` plus CDP `Emulation.setScriptExecutionDisabled(true)`). Two-way zone↔chain sync verified (`/zones/40` ↔ `/quests/13` on quests `13` and `12`), non-destructive merge verified (chain-only `93` survives later zone ticks), corrupt JSON `'{bad json'` and array `'[1,2]'` recovery clean with **0 pageerrors and 0 console errors**, `#guide-clear` removes the shared key and resets all boxes/counters, JS-off `<noscript>` visible and SSR tables/links intact. Chain link IDs 100% represented in checklists for `/quests/5` and `/quests/65`.
- **Gates, 10 native scripts, Method M, coverage, impeccable:** fresh detached worktree `go build ./...` rc 0, `go test -count=1 ./...` rc 0 (**37** packages `ok`, **5** `[no test files]`, **0** `FAIL`), `doc_lint` **9/9 OK**; **10/10 native scripts exit 0** with **188 `^PASS` lines / 0 `^FAIL` lines** (legacy Python-head wrappers never run); Method M against loopback exit **0** (`ok: true`, **13/13** rows `ok`); expected `/coverage` map/icon cells `ok`, release pins **7/7** `match`, `release.matches_served` `true`; impeccable **4.13.20** **0 non-advisory** findings on `/zones/40` and `/quests/5` at 1440 and 390 (only pre-existing advisories).
- **§4 sign-off:** all **29** rows reviewed on exact SHA `5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8`; **1 verdict changed** (`Quest guides + checklist` `**parity needed**` → `**exists (live); parity needed on guide depth**`), **28 verdicts unchanged** (including 6 `skip`, `Pets` `**wait-for-data / skip**`, and `Quest lookup + detail` `**exists (live); parity needed**`); **4 Evidence cells** supplied as full 3rd-column replacements. `FEATURES.md` was NOT edited by QA.

## Gate checks (OPEN, MID-RUN, CLOSE — all MATCH)

Target = `5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8` (`5f88ed9 Add zone service map layer and localStorage zone/chain quest checklists (#307)` on `origin/main`).

| Gate | Time (UTC) | `check-sha.sh` verdict | `/home/ian/notthott-serve/deploy.commit` | Public `/api/v1/manifest` `code.sha` | Local `127.0.0.1:8123` `code.sha` |
|---|---|---|---|---|---|
| OPEN | `2026-12-26T16:07Z` (card started `2026-12-26T16:05:51Z`) | `MATCH` (exit 0) | exact target | exact target | exact target |
| MID-RUN | `~2026-12-26T16:10Z` (after service/isolation/chain HTML probes, before Chromium suite) | `MATCH` (exit 0) | exact target | exact target | exact target |
| CLOSE | `2026-12-26T16:17:15Z` (after all browser and worktree tests, worktree removed) | `MATCH` (exit 0, re-verified exact) | `5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8` | exact target | exact target |

All three `check-sha.sh` header blocks were identical:
```text
deployed_sha   5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8
target_sha     5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8
manifest_code  5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance from `/api/v1/manifest` (public and loopback identical): `build.version` `1.60.1.71619`, `build.build_key` `2544a6cbf19971cf97258bcc87b3285c`, `build.source` `statement-model`, `locale` `enUS`, `export.statement_count` `713466`, `export.exported_at` **not exposed** by manifest (`/api/v1/quests/5` `exported_at` is also `null`), `release.id` `v2026.12.3`, `release.created_at` `2026-12-24T21:30:00Z`, `release.matches_served` **`true`**, `hotfix.status` `not_recorded` (`dbcache_sha256` `null`), `tool` `notthott-head` `0.6.2`.

## 1. W6-1 Zone map services layer (`map_layers=services`)

### Independent SQL ground truth and layer honesty
Read-only `psql` (`SET default_transaction_read_only=on`, DSN `dbname=oracle_v2_2b1030a5 user=notthott host=/var/run/postgresql`):
- Service roles: `subname` (from `statements` `kind='npc'`, `property='subname'`) equal to `Flight Master`, `Innkeeper`, or ending in `Trainer` (Python `endswith('Trainer')` cross-checked against SQL `right(...,7)='Trainer'`). All **562** matching subname statement rows belong to layer **`world:polestar`** (no other layer holds service `subname`s — verified `GROUP BY layer`). Role layers observed in the pin input rows: `{world:polestar}` only.
- Positions: `statements` `kind='npc_spawn'`, `property='points'`, `layer='world:questie'` expanded via `jsonb_array_elements`, filtered `map == zoneID` and `0 <= x <= 100`, `0 <= y <= 100` (sentinels/negatives excluded in Python independently of the page). One representative point per NPC = smallest `x` then `y`; expected ordering per `zoneSvcSelect` is `Role asc, Name asc, numeric ID asc`, cap **60**. (0 zones in SQL exceeded the 60-NPC cap — max observed on tested zones was 16.)
- **Harness note on card zone nicknames (not a product defect):** the card's parenthetical nicknames for IDs `12` and `17` do not match the served zone names on this SHA. Measured live `<h1>` / map art: `/zones/12` = **Elwynn Forest** (`/map-art/1429.png`), `/zones/17` = **The Barrens** (`/map-art/1413.png`), `/zones/40` = Westfall (`1436`), `/zones/85` = Tirisfal Glades (`1420`), `/zones/33` = Stranglethorn Vale (`1434`), and Dun Morogh is `/zones/1` (`1426`). Every numeric per-ID count in the card (`12`=16, `17`=4, `40`=1, `85`=14, `33`=5) matched independent SQL **exactly**.

### Per-pin and companion-table verification (public HTTPS)
| Zone ID (`<h1>`) | HTTP | Plotted `.zone-service-pin` (`<a>` / circles) | Companion `<tbody>` rows | SQL distinct eligible | Caption drawn / total (exact) | Role breakdown (SQL) | Sampled `/npcs/` links HTTP |
|---|---:|---:|---:|---:|---|---|---|
| 12 (Elwynn Forest) | 200 | 16 / 16 | 16 | 16 | `16 of 16 service NPCs drawn` | Demon Trainer 2, Mage 2, Paladin 2, Priest 2, Rogue 2, Warlock 2, Warrior 2, Herbalism 1, Innkeeper 1 | 8/8 loopback + cross-checked 200 |
| 17 (The Barrens) | 200 | 4 / 4 | 4 | 4 | `4 of 4 service NPCs drawn` | **Flight Master 1**, Innkeeper 3 | 4/4 HTTP 200 |
| 40 (Westfall) | 200 | 1 / 1 | 1 | 1 | `1 of 1 service NPCs drawn` | **Innkeeper 1** (ID `8931`) | 1/1 loopback + public 200 |
| 85 (Tirisfal Glades) | 200 | 14 / 14 | 14 | 14 | `14 of 14 service NPCs drawn` | 6 trainer types ×2 (Warrior, Rogue, Priest, Mage, Warlock, Demon) + Innkeeper 1 + First Aid 1 = 14 | 8/8 loopback HTTP 200 |
| 33 (Stranglethorn Vale) | 200 | 5 / 5 | 5 | 5 | `5 of 5 service NPCs drawn` | Hunter 1, Rogue 1, Pet 1, Innkeeper 2 | 5/5 loopback HTTP 200 |

Assertions passing on all 5 zones (40 service pins total, 40 `<tbody>` rows):
- Plotted ordered ID list **exactly equals** SQL expected sorted+capped list (0 duplicates, 0 missing, 0 extra NPC IDs).
- Every `data-role` is an actual SQL `subname` of that NPC matching the service rule, and `data-pin-kind="service"`.
- Every `(data-x-pct, data-y-pct)` equals that NPC's SQL representative point on `map == zoneID` within the `%.2f` rounding step (0.005); 0 sentinel/negative/out-of-range coordinates.
- Every circle has `data-base-r` and `data-base-stroke`. Circle count == `<a class="zone-service-pin">` count == `<tbody>` row count; each `<tbody>` row's Role, `/npcs/<id>` link, Map x and Map y cells are exact and consistent with its pin.
- Companion provenance `<p class="rmeta ...">` on all 5 pages literally reads: `Roles from world:polestar subname; positions from world:questie npc_spawn points on map <zoneID>.` — names `world:polestar` for roles and `world:questie` for positions, never attributing subnames to Questie.
- `<select name="map_layers">` options in order: `npc`, `object`, `both`, `none`, `services` (5 options), `services` selected when `map_layers=services`.
- Link health: 8/8 sampled `/npcs/` links per multi-pin zone HTTP 200 on loopback, and 6/6 sampled NPC service links HTTP 200 on public (`/npcs/8931, /6374, /6373, /915, /3934, /7714`). Separately 8/8 sampled checklist `/quests/` links HTTP 200 on BOTH public and loopback.

### Filter isolation on `/zones/40` (all HTTP 200)
| Mode | Service `<a class="zone-service-pin">` | Spawn circles in `<g class="zone-spawn-pins">` | Base `class="zone-pin"` (`a.zone-pin`) | Selected option | Caption |
|---|---:|---:|---:|---|---|
| bare `/zones/40` (`npc`) | 0 | 80 | **1** | `npc` | NPC spawns — 80 of 121 distinct NPCs drawn (world:questie; 1 representative point per NPC; 1426 total point spawns) |
| `map_layers=npc` | 0 | 80 | **1** | `npc` | same NPC caption |
| `map_layers=none` | **0** | **0** | **1** (unchanged) | `none` | `spawn layers off — showing 1 dungeon/vendor pins only` |
| `map_layers=services` | 1 | **0** | **1** (unchanged) | `services` | `service NPCs — 1 of 1 service NPCs drawn (Innkeepers, Trainers, Flight Masters; 1 point per NPC; cap 60)` |
| `map_layers=both` | **0** | **140** (80 NPC + 60 obj) | **1** | `both` | unchanged `NPC and object spawns — 80 of 121 ... and 60 of 130 ...` |
| `map_layers=object` | 0 | 60 | 1 | `object` | unchanged object caption |
| `map_layers=bogus` | 0 | 80 | 1 | `npc` (fallback) | unchanged `npc` caption |

### Zero-service zone with map art
Found via SQL (`summary.get(zoneID, 0) == 0` among zone IDs, verified rendered map art): **`/zones/1` (Dun Morogh)** with `?map_layers=services`:
- HTTP **200**, map art `<img src="/map-art/1426.png">` rendered, `<g class="zone-service-pins">` present with **0** circles, companion section `[data-section="zone-service-pins"]` present with **0** `<tbody>` rows.
- Caption `Map layers: service NPCs — 0 of 0 service NPCs drawn (...)` and explicit empty note `0 service NPCs with world:questie positions on this zone` (not a blank box and not invented pins); provenance line still honestly states `Roles from world:polestar subname; positions from world:questie npc_spawn points on map 1.`

### Service pin zoom and visual check (real Chromium)
On `/zones/12?map_layers=services` at 1440×900 via public URL (CDP `Input.dispatchMouseEvent` `mouseWheel`):
- Before zoom: 16 `.zone-service-pin circle[data-base-r]`, `data-base-r="18.22"`, `data-base-stroke="3.64"`, `r="18.220"`, SVG viewBox width `1002`, on-screen diameter `40.04034 px`.
- After 2 wheel notches (`deltaY = -100`): `r="11.732"`, viewBox width `645.17` (scale ratio `1002 / 645.17 = 1.5531`; `r` ratio `18.22 / 11.732 = 1.5530` — exact inverse scaling), on-screen diameter **`40.04163 px`** (screen-size ratio **1.000032**, constant within 0.003%). Identical result on loopback (`40.04193 px`). Zoom controls badge showed `Zoom 1.6×`.
- Visual screenshot inspected (`/home/ian/.hermes/profiles/dwight/cache/scratch/qa67_clean_zone12_services_map.png`): green `#9bd65a` service circles sit on Elwynn terrain around Northshire Abbey and Goldshire, on the landmass (not shifted into Westfall/Duskwood or open water), with zoom controls visible. **Pragmatism-filter polish note (WHITE/YELLOW-lite, not RED):** at default 1.0× zoom the 40 px-diameter circles (shared `pinRadius` sizing with W5 spawn pins) overlap in dense town clusters (Goldshire, Northshire) and partially cover the map's town-name labels; zooming in or using the 16-row companion table resolves individual NPCs cleanly. Legibility/provenance are fine.

## 2. Shared localStorage quest checklists — real Chromium tests

Harness: Chrome for Testing (`/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome`) driven over CDP (Node 24 native `WebSocket`). Viewports set with `Emulation.setDeviceMetricsOverride({mobile:false})` before and after navigation, and `goto` waited on **actual `location.origin`+`pathname` commit and `document.readyState === 'complete'`** (after an initial stale-document race in our first draft — fixed before final run; final run completed cleanly). All checkbox/button/summary interactions used **real mouse events** (`mouseMoved`/`mousePressed`/`mouseReleased` with `buttons:1` at verified in-viewport coordinates via `elementFromPoint`) after clicking `<summary>` with real mouse when the zone checklist `<details>` was collapsed. Isolated `--user-data-dir` per browser process; both browser processes closed and their profile directories deleted and verified gone.

The full flow below was executed **twice — once on public `https://notthott.weedlun.me` and once on loopback `http://127.0.0.1:8123`** (separate localStorage origins) — with **identical results**.

| Check | Measured result (public & loopback identical) |
|---|---|
| `/zones/40` initial SSR + IIFE | 53 `input[data-quest-check]`; **all `.disabled === false`** after load; all 53 IDs unique positive digits and each matches its row's `/quests/<id>` link and `id="zqc-<id>"`; SSR counter `0 of 53 ticked` (aria-live `polite`); visible `<p>` contains literal `stored on this device only` (bounding height > 0, `display != none`); `<button type="button" id="guide-clear">` text `Clear all checklist ticks`; `<noscript>` text `Checklist ticking needs JavaScript. Quest links and the table below work without JavaScript.` |
| Zone `<details>` behavior | `<details>` starts collapsed (`open=false`); **real click on `<summary>` opens it** (`open=true`) via native disclosure; table has 53 rows inside `overflow-x:auto` wrapper (not CSS-hidden by JS-off) |
| Tick 3 via real mouse click | Ticked `['13', '184', '6181']` sequentially: counters **`1 of 53 ticked` → `2 of 53 ticked` → `3 of 53 ticked`**; final `localStorage['notthott.questcheck.v1']` parses to a non-array object with **exactly those 3 keys all `true`** |
| Open `/quests/13` directly | Chain checklist `[data-section="chain-quest-checklist"]` present, visible `stored on this device only` `<p>`, `aria-live="polite"` counter, `button#guide-clear` type `button`; 3 boxes `[13, 12, 14]` **all enabled**; current-quest checkbox `data-chain-quest-check="13"` **already checked**; counter `1 of 3 ticked` |
| Tick `Q2 = 12` on `/quests/13` (also in zone 40 list) | `12` checked, chain counter **`2 of 3 ticked`**, localStorage now holds `{"13":true,"184":true,"6181":true,"12":true}` (non-destructive read-modify-write) |
| Chain-only tick on `/quests/5` (`93`, not in zone 40 checklist) then back to `/zones/40` | On return to `/zones/40`: `12` and `13` checkboxes **checked** (counter `4 of 53 ticked` from `13, 184, 6181, 12`), `93` absent from zone list but preserved in localStorage. Then ticking one more zone checkbox left **`93: true` in localStorage** — true non-destructive merge across disjoint page sets |
| Non-destructive cross-surface merge | On `/zones/40` real click of first unchecked box (`6281`): localStorage became `{"12","13","93","184","6181","6281"}` (6 keys, **`"93": true` preserved**) while on-page counter showed `5 of 53 ticked` (only the 5 zone-listed IDs show checked) |
| Reload persistence | Reload `/zones/40` → checked IDs exactly `['184','6181','6281','12','13']` and counter `5 of 53 ticked` (matching the 5 zone-listed ticked IDs; chain-only `93` stays in storage untouched) |
| Corrupt `'{bad json'` on `/zones/40` | Reload: **0 `pageErrors`, 0 console errors**; all boxes enabled; after real tick on `13`, localStorage recovers to clean dict **`{"13":true}`** (0 leftover corrupt tokens, 1 checked box) |
| Array JSON `'[1,2]'` on `/zones/40` | Reload + real tick on `14`: **0 pageerrors, 0 console errors**, boxes enabled, stored value is **`{"14":true}`** (`Array.isArray` false, array discarded cleanly by `readObj`) |
| Corrupt `'{oops'` on `/quests/5` chain checklist | Reload + real tick on `5`: **0 pageerrors, 0 console errors**, checkbox enabled and storage recovers to **`{"5":true}`** |
| `#guide-clear` on `/quests/5` | Pre-seeded `{"5":true,"13":true,"93":true}` → 2 boxes on `/quests/5` checked (`preClearChecked` = `['5','93']`, since `13` is not on quest 5's chain list); real click `#guide-clear` → all page boxes unchecked, counter **`0 of 3 ticked`**, `localStorage.getItem('notthott.questcheck.v1')` === **`null`** (key removed). Navigating to `/zones/40` shows `0 of 53 ticked`, 0 checked |
| Chain checklist coverage | `/quests/5`: chain section link IDs `{93, 163}` all in checklist box IDs `[5, 93, 163]` (`missingChainLinks: []`). `/quests/65`: chain link IDs `{132}` all in box IDs `[65, 132]` (`missingChainLinks: []`). Note chain checklist caps at 40 rows in code (`chainQCheckMaxRows`); on these quests rows are uncapped (3 and 2) and UI states `Showing N of M` when capped |
| Normal-load errors & scripts | Clean normal load of `/quests/5` and `/zones/40`: **0 uncaught page errors and 0 console errors** on both. Static HTML script census: `/quests/5` has **3** `<script>` tags — external `/static/htmx.min.js` and 2 inline IIFEs (1,854-char chain checklist IIFE + 11,364-char shared tooltip/QUALITY IIFE); `/zones/40` has **4** `<script>` tags — `/static/htmx.min.js`, `/static/zonemap.js` (both same-origin first-party static) and 2 inline IIFEs (1,838-char zone checklist IIFE + same 11,364-char tooltip IIFE). **Zero third-party script origins**, no unescaped `<script>` payload injection, templ-escaped text labels |

### Label honesty of `Clear all checklist ticks` and `stored on this device only`
- Both pages carry exact literal `stored on this device only` in a visible `<p>` explaining no sync across browsers/accounts (within-browser sharing via one localStorage key is consistent with "this device").
- `#guide-clear` calls `localStorage.removeItem('notthott.questcheck.v1')`, which clears ticks shared with the *other* checklist surface (verified: clearing on `/quests/5` also zeroed `/zones/40`). Its visible label is **`Clear all checklist ticks`** (not "Clear chain ticks" or "Reset this list") and counter resets to `0 of N ticked` immediately — **label scope is honest** ("all checklist ticks", global localStorage scope, local to browser). Judged honest, no RED/YELLOW finding.

### JS-disabled tests (separate Chrome process, real disabled JS)
Launched a **second, independent Chrome process** with `--blink-settings=scriptEnabled=false` and CDP `Emulation.setScriptExecutionDisabled(true)` enforced before and after each navigation against public `https://notthott.weedlun.me` (profile removed on close, process exited verified):

| Route & viewport | Checkboxes (count) | All `disabled`? | `<noscript>` message & visible height | Table / rows fallback | Mobile/desktop overflow (`scrollW` vs `innerW`) |
|---|---:|---|---|---|---|
| `/zones/40` @ 1440×900 | 53 | **True** (IIFE never ran) | `Checklist ticking needs JavaScript. Quest links and the table below work without JavaScript.` — height 24 px | SSR `<table>` present (layout height 1,834 px measured even pre-disclosure); `<summary>` real click toggled `<details>` natively to open (`open=true`, height 1,834 px); 53 `/quests/` links | `1425 <= 1442` PASS |
| `/zones/40` @ 390×844 | 53 | **True** | same text — height 72 px, wraps cleanly | native `<summary>` click opened table at 390px (height 2,614 px); `sources-tablewrap` `overflow-x:auto` prevents page overflow | `375 <= 392` PASS |
| `/quests/5` @ 1440×900 | 3 | **True** | `Checklist ticking needs JavaScript. The quest links below and chain section above work without JavaScript.` — height 24 px | SSR `<table>` directly visible (`height=104 px`, not inside closed `<details>`), links present | `1425 <= 1442` PASS |
| `/quests/5` @ 390×844 | 3 | **True** | same text — height 72 px | SSR `<table>` directly visible (height 104 px) | `375 <= 392` PASS |
| `/zones/12?map_layers=services` @ 1440×900 | 0 checklist boxes | n/a | no `<noscript>` in service section (not required — pure SSR) | 16 SSR service pins and 16 SSR service table rows rendered without JS | `1425 <= 1442` PASS |
| `/zones/12?map_layers=services` @ 390×844 | 0 checklist boxes | n/a | same | 16 SSR service pins and 16 rows rendered | `375 <= 392` PASS |

All `allDisabled == true` results are positive proof that page inline scripts were genuinely disabled during load. Every `anyChecked` was `false` initially.

### Mobile/desktop overflow with JS enabled (both origins, `mobile:false`)
12 checks per run set (6 public + 6 loopback = **12/12 PASS**): `/zones/40`, `/quests/5`, `/zones/12?map_layers=services` at both 390×844 (`innerWidth=390`, `scrollWidth=375` on desktop-scrollbar emulation — well under `392` threshold) and 1440×900 (`innerWidth=1440`, `scrollWidth=1425` <= `1442`). Combined with JS-off 6/6: **18/18 viewport overflow checks PASS**.

## 3. Repo gates, diff scope, API parity, native scripts, coverage, Method M, impeccable

### Build, tests, `doc_lint`, diff scope
Fresh detached worktree `/tmp/wt-qa67-5f88ed9` at exact `5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8`:
- `cd head && go build ./...` → **rc 0**; `go test -count=1 ./...` → **rc 0**, **37** `^ok` packages, **5** `[no test files]` packages, **0** `FAIL` lines/panics.
- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v` → **Ran 9 tests, OK (9/9)**.
- Diff `git diff --name-only 59d0956 5f88ed9`: commits in range are `91af56d` (docs-only PR #306: `FEATURES.md` and `docs/evidence/QA-UX-ROUND-66-fdb-wave5.md`) and `5f88ed9` (#307: 10 files in `head/internal/surfaces/records/` and `head/internal/surfaces/zones/` plus `scripts/verify_chain_checklist.sh` and `scripts/verify_zone_services_checklist.sh`). Direct path-scoped check confirmed **`apiv1/`, `openapi.json`, and `static/` have 0 changed files** (`wc -l` = 0).
- Worktree **removed after tests** via `git worktree remove --force`; `git worktree list` has no `qa67` entry and `/tmp/wt-qa67-5f88ed9` no longer exists.

### Live `/api/v1/quests/5` `fields.chain` / `fields.steps` vs independent SQL (public)
Queried `statements` directly (`kind='quest_relation'`, `property='relations'` layers and `kind='quest'` `prereq`):
- SQL `previous` candidate set `{163}` (from `pre_quest_single`/`prereq` union), `next` `{93}` (`next_in_chain`), `breadcrumbs` `{163}` (`breadcrumb`), `group` `{}` — all related IDs exist in `kind='quest'`.
- Live API `fields.chain`: `previous` `[{id:163, relation:"prereq", title:"Raven Hill"}]` `previous_total:1`, `next` `[{id:93, relation:"next_in_chain", title:"Dusky Crab Cakes"}]` `next_total:1`, `breadcrumbs` `[{id:163, ...}]` `breadcrumbs_total:1`, `group:[]` `group_total:0`. **All IDs and totals match SQL exactly** (unchanged from QA-66/QA-65 post-#302 baseline; native `verify_quest_chain_steps.sh` also passed 51/51).
- `fields.steps`: `givers` `[{id:288, name:"Jitters"}]` matching SQL `givers` `[{"id":288,"kind":"npc"}]`, `finishers` `[{id:272, name:"Chef Grual"}]`, `objective_text` `"Speak with Chef Grual."` exact match to SQL `objective_text`, `layers: ["world:questie"]`.

### 10 native scripts ONLY (GET-only source-verified, run from exact-SHA worktree against `http://127.0.0.1:8123`)
Checked sources before running: all HTTP fetches are GET (`method="GET"` or `urllib.request.urlopen` with no body data); `verify_zones_roster.sh` passed `BASE_URL=http://127.0.0.1:8123` so it probed loopback directly instead of spawning a child server. Legacy Python-head wrappers (`verify_zone_levels_z2.sh`, `verify_ask_wave2.sh`, `verify_ask_intents.sh`) were **never run**.

| Script | Exit | `^PASS` lines | `^FAIL` lines |
|---|---:|---:|---:|
| `verify_zone_services_checklist.sh` | 0 | 26 | 0 |
| `verify_chain_checklist.sh` | 0 | 23 | 0 |
| `verify_zone_map_spawn_layers.sh` | 0 | 8 | 0 |
| `verify_zone_map_zoom_pin.sh` | 0 | 19 (+ final `RESULT PASS` summary line) | 0 |
| `verify_zones_roster.sh` | 0 | 4 | 0 |
| `verify_build_changelog.sh` | 0 | 21 | 0 |
| `verify_corrections_public_log.sh` | 0 | 4 | 0 |
| `verify_quest_chain_steps.sh` | 0 | 51 | 0 |
| `verify_record_maps_and_fields.sh` | 0 | 11 | 0 |
| `verify_ask_map_accuracy.sh` | 0 | 21 | 0 |
| **Total (10 native scripts)** | **all 0** | **188** | **0** |

### `/coverage`, release pins, manifest
Verified on BOTH public and `http://127.0.0.1:8123` via `<td data-cell="..." data-status="...">` DOM attributes:
- Expected `media_map` cells all `ok`: `item.media_map`, `spell.media_map`, `npc.media_map`, `object.media_map`, `quest.media_map`, `dungeon.media_map` (`ok`) plus pre-existing 7th `zone.media_map: ok` (3 other `media_map` cells `n-a`: `item_set`, `faction`, `reputation`).
- Expected 3 icon cells all `ok`: `item.media_icon: ok`, `spell.media_icon: ok`, `item_set.media_icon: ok` (other `media_icon` statuses unchanged baseline: `n-a` on quest/npc/object/zone/faction/reputation and pre-existing `dungeon.media_icon: missing` — unchanged from pre-W6, W6 touched no coverage/media code).
- `/data-releases/v2026.12.3` `data-status="match"` count = **7/7** on public and loopback; `/api/v1/manifest` `release.matches_served == true` on both.

### Method M density budget
Run from exact-SHA worktree `toolkit/`: `python3 scripts/density_budget.py --base http://127.0.0.1:8123 --budget density-budget.json --json` (**base = loopback `http://127.0.0.1:8123`**) → **exit 0**, `ok: true`, `breaches: []`, **13/13** budgeted rows `status: ok`:

| Route | Reading words (now → max) | Map label words | Status |
|---|---|---|---|
| `/models/coverage` | 324 / 1500 | 0 | ok |
| `/zones/44` | 571 / 800 (QA-66 was 531 — +40 attributed to new zone checklist heading/counter/caption text outside `<details>`) | 322 | ok |
| `/quests/5` | 330 / 487 (QA-66 was 292 — +38 attributed to chain checklist block outside `<details>`) | 0 | ok |
| `/npcs/2671` | 247 / 295 | 0 | ok |
| `/items/19019` | 296 / 440 | 0 | ok |
| `/items/733` | 240 / 397 | 0 | ok |
| `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F` | 139 / 158 | 0 | ok |
| `/ask?q=what+level+should+I+be+for+Uldaman%3F` | 164 / 164 | 0 | ok |
| `/` | 199 / 235 | 0 | ok |
| `/vendors/66` | 264 / 665 | 0 | ok |
| `/trainers/542` | 160 / 219 | 0 | ok |
| `/diff` | 242 / 800 | 0 | ok |
| `/data-releases` | 165 / 800 | 0 | ok |

### Impeccable detector (`4.13.20`)
Binary `/home/ian/.hermes/skills/creative/impeccable/scripts/impeccable`, `TMPDIR=/tmp/imp-tmp ... detect <url> --json --viewport <vp>` on public URLs, exit 0 on all 4 runs:
- `/quests/5` @ 1440×900: **0 findings** (clean).
- `/quests/5` @ 390×844: **1 finding, `severity: advisory`, `advisory: true`** — `straggler` on `p.disclaimer.leading-relaxed` (**pre-existing global footer**, tracked family in issue #258 — WHITE/pre-existing).
- `/zones/40` @ 1440×900: **1 finding, advisory** — `shape-assembled-illustration` on `body` (**false positive on data-pin SVG overlay over real map art**, same pre-existing heuristic as QA-66 — WHITE).
- `/zones/40` @ 390×844: **3 findings, all advisory** — `straggler` on `figcaption` (build version token, pre-existing), `straggler` on `p.disclaimer` (footer #258, pre-existing), `shape-assembled-illustration` (same map SVG — all WHITE/pre-existing).
- **0 non-advisory findings and 0 new W6-introduced findings** on `/zones/40` and `/quests/5`. Did not touch issue #258.

## 4. Pragmatism filter and player-voice notes (no raw complaints shipped as tickets)
- **RED:** none (0 confirmed REDs; no GitHub issues filed). Every W6 functional, SQL-accuracy, provenance, persistence, corrupt-storage recovery and JS-off assertion passed on both origins and in JS-disabled Chromium.
- **YELLOW (house-conformance nit for the standing sweep, not filed as a QA-67 RED ticket):** the new zone checklist table links render unbracketed quest names (`Furlbrow's Deed`, `<a ...>{ q.Title }</a>` in `zones.templ`), whereas the main `/zones/40` quest list renders house-bracketed links (`[Furlbrow's Deed]`) and the new chain checklist also renders bracketed `[Title]`. House `AGENTS.md` convention says linked record names render `[Name]`. Pure house-style consistency nit — links, IDs and labels work 100%; good candidate for a 1-line polish alongside the standing HOUSE-CONFORMANCE-SWEEP.
- **WHITE (cosmetic polish, no ticket):** default 40 px service circles overlap in dense town clusters (Goldshire/Northshire) at 1.0× zoom; green pin color (`#9bd65a`) is distinct from blue NPC/gold object pins and companion table lists every NPC cleanly. Also noted in report: card's parenthetical zone nicknames for `12`/`17` were swapped relative to served `<h1>` names (Elwynn Forest / The Barrens), but all SQL counts per ID matched the card — harness label drift only, not a site bug.

## 5. §4 feature-parity sign-off on exact deployed SHA `5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8`

Baseline 29 verdict cells parsed directly from `5f88ed9:FEATURES.md` (`FEATURES.md` untouched by QA). Output JSONs validated by reload: exact **29** keys, every verdict bold `**...**`, **0** `|` characters and **0** `QA-` strings inside verdict cells, 6 `**skip**` rows and `Pets` `**wait-for-data / skip**` byte-identical to baseline. Evidence JSON has **4** full 3rd-column replacement strings (151–200 words each, single paragraph, **0** `|` characters, each citing `QA-UX-ROUND-67` and full SHA `5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8`).

### Verdict change (1 row)
| Row | Baseline (`5f88ed9`) | Signed-off (`QA-UX-ROUND-67`) | Evidence-based justification |
|---|---|---|---|
| `Quest guides + checklist` | `**parity needed**` | `**exists (live); parity needed on guide depth**` | Every browser-checklist bullet is now live and verified: both zone and chain localStorage checklists with shared `notthott.questcheck.v1` key, two-way cross-page sync, non-destructive merge, literal `stored on this device only`, clear-all button, `aria-live` counters, `<noscript>` and SSR table/link fallback working with JS disabled; Steps and Chains sections and quest maps are already live and SQL-exact. House vocabulary defines `exists (live)` as "we have the surface today, often narrower" — the surface now exists and the checklist parity slice is delivered. We keep a specific short `parity needed on guide depth` suffix rather than bare `exists (live)` because the named ForeverDB depth gaps remain real: **648 documented QuestieDB-null objective texts**, **ForeverDB per-zone guide prose breadth**, and **no per-step `Show on map` button** (quest pages show map pins for givers/finishers/locations rather than a per-step map toggle). This also stays consistent with sibling `Quest lookup + detail` keeping `**exists (live); parity needed**` on the same 648-text and guide-breadth gaps. |

### Explicitly judged non-changes (verdicts unchanged, 28 rows)
- `Quest lookup + detail` → **`**exists (live); parity needed**`** unchanged (Evidence refreshed to record the new chain checklist while noting 648 null objective texts and guide prose breadth still gate parity).
- `Zone pages` → **`**exists (live); parity needed on depth**`** unchanged (Evidence replaced: adds 5th `services` toggle and SQL-verified service pins + zone checklist, and replaces stale blanket "service guide overlays missing" wording with exact remaining gaps: **taxi flight route lines**, **rare overlays**, **town guide overlays**, and **zone guide prose breadth** — Flight Master NPC service pins now exist, taxi paths do not).
- `Interactive maps + pins` → **`**exists (live); parity needed on depth**`** unchanged (Evidence replaced: removes stale "`map_layers` (`npc`, `object`, `both`, `none`)" and "service overlays ... not surfaced" claims; remaining ForeverDB depth gaps are **flight route lines**, **rare overlays**, and **zone quest-guide overlays**).
- `Spell tooltip resolution` (`**parity needed**`), `Buffs & nerfs` (`**wait-for-data**`), all 6 pure `**skip**` rows and `Pets / mounts / events / titles / consumables` (`**wait-for-data / skip**`) and all remaining rows are byte-identical to the `5f88ed9` baseline verdicts.

## Deliverables and cleanup verification (all verified on disk)
1. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA-UX-ROUND-67-fdb-wave6.md` (this report).
2. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA67.json` (29 keys, all bold, 0 `|`, 0 `QA-` inside values).
3. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EVIDENCE-QA67.json` (4 keys, full replacement 3rd-column Evidence cells, 0 `|`).
- Screenshots (kept in dwight scratch, outside repo): `/home/ian/.hermes/profiles/dwight/cache/scratch/qa67_clean_zone40_checklist.png` (visually inspected: clean checklist layout, readable `Clear all checklist ticks`, `0 of 53 ticked`, links, levels, no overlaps) and `/home/ian/.hermes/profiles/dwight/cache/scratch/qa67_clean_zone12_services_map.png` (visually inspected: service pins on Elwynn landmass around Northshire/Goldshire).
- Cleanup verified: both Chrome test processes exited (`procExited: true`), both temporary Chrome profiles removed (`profileRemoved: true`), **0** `/tmp/qa67-chrome-*` or `/tmp/probe-click*` profile directories left, detached worktree `/tmp/wt-qa67-5f88ed9` removed from git and disk, CLOSE deploy gate `MATCH` at `2026-12-26T16:17:15Z` after all test/cleanup activity.

## Player-voice summary
Green flight-master and trainer dots on the zone map and checklists that remember what I already ticked when I hop from a zone page into a quest chain and back — that's the quality-of-life stuff I want in game. The part that earned it is that I tried to break the saved state with busted JSON and an array and the page didn't even burp a console error; it just rebuilt a clean dict and kept going. And with JavaScript turned off, the noscript note and real quest links are right there instead of a dead widget. Keep the depth labels honest: taxi lines, rare overlays, and the upstream quests with no objective text from Questie are still not here.
