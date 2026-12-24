# QA ROUND 12 — first player-voice attack on the live dungeons/encounters surface (discoverability, derived boss links, absent loot, entrance provenance, API parity, 1440/390)

```
QA ROUND 12 — dungeons/encounters surface (live URL)
deployed_sha   6edfb3ffd73b9a6ea6c98148b52c106bc52ede70c406f04007c34d8798cfe055        (deploy.commit)
target_sha     6edfb3ffd73b9a6ea6c98148b52c106bc52ede70c406f04007c34d8798cfe055        (origin/main at report time; card t_3520ad84 / PR #39 code 0ae3dfa — see Deploy movement)
manifest_code  6edfb3ffd73b9a6ea6c98148b52c106bc52ede70c406f04007c34d8798cfe055
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

- **Round:** 12 — first QA pass over the new `/dungeons/{mapId}` + `/api/v1/dungeons/{mapId}` surface (salvaged from `cd49f4f`, landed PR #39).
- **Date:** 2026-12-22, ~19:31–19:55 EST.
- **Reviewer:** adversarial UX probe, skill `notthott-qa`; **player persona: Dwight** — veteran WoW player since 2005, Thottbot→Wowhead muscle memory, keyboard-first, six tabs open, zero patience for missing icons, raw IDs or provenance noise in the reading path. Core task: *"I'm headed to Deadmines — what level is it, how many players, where is the entrance, who are the bosses, and what do they drop?"*
- **Target under test:** `https://notthott.weedlun.me` (openresty proxy over the live `notthott-serve` process on `:8123`, deploy worktree `/home/ian/notthott-serve/deploy`).
- **Data provenance (manifest + record blocks):** client export `1.60.1.71542`, build_key `8974db196b2e67b4609f41ce1a88f552`, enUS, hotfix `applied`, `dbcache_sha256 5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`, **exported_at `2026-12-22T01:34:11Z`**, tool `forever-db v0.2.0`; world layer `world:questie` commit `5a68449a377a079b5266ded5ce8bcc132586de17`, target build `1.60.1.69893` (v2 DB `world-questie-5a68449a377a-v2.sqlite`, retrieved `2026-12-22T19:22:47Z`), `pin_mismatch: true`; Oracle rules v1 `generated_at 2026-12-22T21:13:46.943492+00:00` (manifest), dungeon path bypasses Oracle by design (`server.py:3548` `if self.oracle_db and kind != "dungeon"`); manifest layers `client available, api not_wired, world available, derived available, oracle available`; gaps total 13 / open 6.
- **Method:** raw SSR via `curl`; real Chromium via CDP at 1440×900 and 390×844 (console error/rejection hooks, DOM geometry, computed styles, keyboard, `<details>` state); live JSON validated with `validate_schema` imported from the deployed `tests/test_openapi_contract.py` against the **live** `/api/v1/openapi.json`; page↔API parity script over 7 records; deployed worktree tests; impeccable design detector v4.13.20 at both widths. Artifacts: `/home/ian/qa-artifacts/notthott-round12/`.
- **Nothing was pushed or merged; only `docs/evidence/QA-UX-ROUND-12.md` committed by explicit path on branch `qa/round-12`.**

## Gate check (first action) + deploy movement during the round

- **First action, 19:31 EST:** `bash /home/ian/notthott-serve/check-sha.sh` → **MATCH**, deployed = target = manifest = `0ae3dfa52b1910d744c1a0bb95511507691b52d0ed4069e8c7564eabcde0c4d1` (= merge sha of PR #39, the dungeons landing named in parent `t_9606a8fc`). Exit 0.
- **Mid-round at 19:34:14 EST** the live site moved forward to `6edfb3f` (PR #40, *UX beat plan*) — after this round had already gathered its API/live samples. Re-check with the PR #39 sha reports `MISMATCH — live site is behind/ahead of the target commit` (live ahead).
- **Is this deploy drift against the card?** No — verified code-equivalence: `git diff --name-status 0ae3dfa 6edfb3f` = **`A UX-BEAT-PLAN.md` only** (1 file, +144 docs lines; zero changes under `toolkit/`, `scripts/`, DBs or any served path). `check-sha.sh` with no arg at report time → **MATCH** (`deployed = origin/main = manifest = 6edfb3f`, exit 0). All findings below therefore apply to the same dungeons code that shipped in `0ae3dfa`; the header above records the live sha at report time so the verdict is traceable. No deploy was run by QA.

| Gate item | Verdict | Evidence |
|---|---|---|
| Deploy pin == manifest `code.sha` == `origin/main` | PASS | `check-sha.sh` MATCH at 19:31 (`0ae3dfa`) and again at report time (`6edfb3f`); manifest `code.sha` full sha == deployed |
| Dungeons code identical between the round's open sha and report sha | PASS | `git diff --name-status 0ae3dfa 6edfb3f` → `A UX-BEAT-PLAN.md` only |
| Live OpenAPI == deployed packaged schema | PASS | live `/api/v1/openapi.json` sha256 `00f051e6ac3bc926bb324d40987df687fb2ee39ad6dea1e418f456307ccf3503` == deployed `toolkit/notthott/data/openapi.json`; 13 paths, includes `/api/v1/dungeons/{mapId}` + `DungeonRecord` |
| Build / export recorded | PASS | build `1.60.1.71542` key `8974db196b2e67b4609f41ce1a88f552`; record `exported_at 2026-12-22T01:34:11Z`; hotfix applied `5408a3ff…` |
| World layer pin recorded | PASS | every record `world.source world:questie`, commit `5a68449a377a…`, target build `1.60.1.69893`, `pin_mismatch true` |
| Deployed worktree tests | PASS | `tests.test_dungeons` 15 tests OK; `tests.test_openapi_contract` 28 tests OK (deployed worktree `6edfb3f`) |

---

## Verdict: **WITHHELD** — 4 RED, 5 YELLOW, 4 WHITE, tested on `6edfb3f` (dungeons code == `0ae3dfa`)

The honesty work on this surface is genuinely good — derived boss links are flagged, unmatched encounters are named without invention, MapID 3002 gets a real missing-map state, 404/400 edges are honest, loot is explicitly absent, JSON validates and the page is responsive/a11y clean. But a player cannot **find** a dungeon page at all, the page cannot answer two thirds of the core task (level, group size; entrance is silent), and two previously-fixed QA regressions (raw enum ID in the reading path, `.pin-note` in the reading path) reappeared on this new route.

## Per-check table (the card's checklist)

| # | Check | Verdict | Evidence |
|---|---|---|---|
| 1 | Deploy-SHA gate | PASS (with mid-round deploy note) | see gate table; header above |
| 2 | Index / entry point (nav, zone link, search) | **FAIL — RED-12-1** | `/dungeons` 404; nav has no Dungeons; `/search?q=deadmines` = 4 hits, 0 dungeons; `/zones/40` no link; `/api/v1/search` kinds `item/spell/quest/npc/object` only; breadcrumb `Dungeons` is plain text |
| 3 | Levels / players from `GroupFinderActivity` + layer/pin | **FAIL — RED-12-2** | no Level, no Players row, no API field, no honest gap; client `GroupFinderActivity` ID 799 MapID 36 = MinLevel 17 / MaxLevelSuggestion 26 / MaxPlayers 5 exists; `toolkit` never references `GroupFinderActivity` |
| 4 | Boss↔NPC link flagged as derived, not identity | PASS | first line + every link: `derived_name_match — exact-name match, not an identity claim`; API `match: "derived_name_match"`, `provenance.encounters.layer: "derived"`, gap `derived_name_match` |
| 5 | Unresolved encounter names honest (no invented name) | PASS | 23 unmatched names across 109/409/2856/3002 rendered `— no exact-name world NPC match`; 3002 `Deathulus`, `Crushfist Bloodbreaker` shown with no boss link |
| 6 | Loot explicitly absent-with-reason | PASS on page / **YELLOW-12-1** | page: `Loot: not available — no loot source is read for dungeon pages; no loot is synthesised or guessed.`; reason is implementation-level not data-level, and API has no `loot` key and `missing: []` |
| 7 | Entrance from world object spawns, layer+build, no coords if none | **YELLOW-12-2** | no entrance row and no honest gap; no coordinates claimed (pass); world:questie v2 has no Deadmines entrance object (only unrelated `Service Entrance` 175461) |
| 8 | Provenance drawer: per-field layer/build | PASS | closed `<details>` 1 per content page, 8 rows incl. per-field `layer`/`build`/`status`, `derived` encounters + `build —`; 404 pages have 0 disclosures (pin note still visible — RED-12-4) |
| 9 | One disclosure / no provenance in reading path | **FAIL — RED-12-4** | `.pin-note` visible outside `<details>` on every dungeon page and every 404 at 1440 and 390 (`inDetails: false`, visible 860×39 / 358×58) |
| 10 | No raw enum/mask rows in reading path (`Type 3` regression) | **FAIL — RED-12-3** | `Instance type: dungeon (raw ID 1)` / `raid (raw ID 2)` / `none (raw ID 0)` on every content page, both widths |
| 11 | No raw IDs in reading path | PASS with note | own-ID `MapID 36` + resolved `(ID 1477)` convention matches QA-11; only raw enum is RED-12-3; raw `instance_type_id` stays in API+drawer |
| 12 | API↔page parity for 3+ dungeons incl. a raid | PASS (except loot, YELLOW-12-1) | 7 records (0, 33, 36, 109, 409 raid, 2856 custom raid, 3002) × name, type, encounter count/order/links, unmatched count, zone: **0 parity fails** (`parity.json`) |
| 13 | Edge: unknown map → 404 | PASS | `/dungeons/999999` 404 "No dungeon record with MapID 999999."; API 404 `not_available` DungeonRecord, gaps `dungeon_not_found`; `/dungeons/13` 404 with Test Dungeon rule; `/api/v1/dungeons/30` 404; `/dungeons/abc` 400 |
| 14 | Edge: MapID 3002 (no Map row) → honest explanation, not crash | PASS | 200 PARTIAL: "MapID 3002 has encounters in the client DungeonEncounter table, but no client Map row: the map name is not recorded and is not guessed." + 2 encounters listed, no guessed name; API `name: null`, `map_row_missing` |
| 15 | Edge: non-dungeon map id | PASS | `/dungeons/0` 200 PARTIAL "not an instance", no bosses presented; type-3 no-encounter map `/dungeons/30` 404 `dungeon_not_found` |
| 16 | Edge: huge encounter list | PASS / **YELLOW-12-4** | `/dungeons/109` 24 encounters renders at both widths, 0 overflow, 0 small targets; duplicate names from DifficultyID rows shown as 24 bosses with no note |
| 17 | `validate_schema` live JSON vs live `/api/v1/openapi.json` | PASS | 10 DungeonRecord instances (0,13,30,33,36,109,409,2856,3002,999999 incl. 404 bodies) + Error + Manifest: **0 errors** |
| 18 | 0 console errors | PASS | 9 URLs × 2 widths, 18 loads: 0 `error` / `unhandledrejection` / `console.error` |
| 19 | 0 horizontal overflow | PASS | 1440: scrollW 1425–1440 ≤ 1440; 390: 390/390 on all 9 URLs |
| 20 | 12px font floor | PASS | min computed font 12px on all 18 loads; 0 text nodes <12px |
| 21 | ≥24px hit boxes | PASS | 0 interactive targets <24px on all 18 loads (`a/button/summary/input/select/textarea/[role=button]`) |
| 22 | JS-off fallback (SSR list/table present) | PASS | raw HTML contains `<h1>Deadmines</h1>`, the Details grid, 8-encounter list, closed `<details>` table, JSON link; search is a GET form |
| 23 | Keyboard | PASS | `/` focuses search; summary focusable and toggles; boss links in tab order (no icon gaps — encounters are text links, no icon expectations met) |
| 24 | Impeccable design detector (both widths) | 22 findings, triaged | v4.13.20; 12 scans → 12 warnings site-wide footer edge + 8 em-dash advisories + 2 straggler advisories; see detector section |

---

## REDs

### RED-12-1 — A dungeon page has no discoverable route anywhere on the live site (index, nav, search, zone page all dead ends)

- **Deployed:** `6edfb3f` (dungeons code == `0ae3dfa`).
- **Repro (player path):** type `deadmines` in the search bar → 4 results (item `Deadmines Cleaver`, spells `Deadmines Dynamite` / `[DNT] Teleport to Deadmines`, object `Mysterious Deadmines Chest`), **no dungeon result**; click zone Westfall `/zones/40` → no link to the instance; open the nav → no Dungeons entry; guess `/dungeons` → `404 Not found.`; on `/dungeons/36` the breadcrumb `Dungeons ›` is plain text, not a link.
- **Evidence:**
  - `GET /dungeons` → 404 "Not found." (live).
  - `GET /api/v1/search?q=deadmines` → `total 4`, kinds `item, object, spell`; 0 dungeon.
  - `/` raw HTML nav: `Items · Spells · Ask · Corrections · Sources` (only hrefs `/`, `/search`, `/ask`, `/corrections`).
  - `/zones/40` raw HTML: `href="/dungeons…"` count = 0; section says "dungeon entrance layer unavailable — annot:cjber is not wired".
  - Repo-wide: `grep 'href="/dungeons' toolkit/notthott/server.py` → only the JSON self-link (`server.py:2579`); no inbound link is rendered anywhere.
- **Expected vs actual:** expected a player can reach `/dungeons/36` from the site (an index page, a nav entry, a search hit, or the zone page). Actual: zero inbound links; only by knowing the numeric MapID. The card says: *"If there is no discoverable route, file it."*
- **Cause:** `toolkit/notthott/server.py:942` (nav without Dungeons); `server.py:4089` (only `path.startswith("/dungeons/")` is routed; no `/dungeons` index); `server.py:1184` (`_search_totals_by_kind` has kinds item/spell/quest/npc/object only; search rows likewise); `server.py:2572` (`<div class="crumb">Dungeons‹span›…` plain text).
- **Evidence artifact:** `/home/ian/qa-artifacts/notthott-round12/home_1440.png`, `/home/ian/qa-artifacts/notthott-round12/page_36.html`.

### RED-12-2 — The core "what level is it, how many players" questions are unanswered and undeclared, while the client data holds them (`GroupFinderActivity`)

- **Deployed:** `6edfb3f` (dungeons code == `0ae3dfa`).
- **Repro:** open `https://notthott.weedlun.me/dungeons/36` (Deadmines) and the JSON `/api/v1/dungeons/36`. Details grid shows only: MapID, Name, Instance type, Zone, Encounters, Loot. No level range, no group size, no `missing` entry, no gap, no "not available — reason" line for either. Same on 33, 109, 409, 2856.
- **Data that exists (measured on the pinned client export used by the live server, `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`):** `GroupFinderActivity` has 116 rows; row ID 799 `Deadmines`, `MapID 36`, **`MinLevel 17`, `MaxLevelSuggestion 26`, `MaxPlayers 5`**; also 810/1606 Sunken Temple 50–60 / 5 & 20, 839/1613 Molten Core 60–60 / 40.
- **Expected vs actual:** expected, per this round's stated acceptance ("levels/players come from `GroupFinderActivity` (State the layer/pin)") and `FEATURES.md` §4 (`Level/group from client group finder`), a level range and group size shown from the client layer with build `1.60.1.71542` in the provenance drawer (or, at minimum, an explicit `not available — reason` row like Loot). Actual: silent absence; the player asking "what level is Deadmines / how many players?" gets nothing and no explanation, and the API `fields` keys are only `name, instance_type, instance_type_id, encounters, zone_id, zone_name, zone_name_source` with `missing: []`.
- **Cause:** `toolkit/notthott/schema.py:1268` (`DUNGEON_FIELDS` has no level/players field; the `dungeon()` builder never reads `GroupFinderActivity` — `grep -n 'GroupFinder' toolkit/notthott/*.py` → 0 hits); `toolkit/notthott/server.py:2544-2554` (rows list has no Level/Players rows).
- **Adjudication note:** the archived shipping card `t_8ad85a71` body said "no loot/descriptions/level ranges in data", which contradicts the measured `GroupFinderActivity` rows and `FEATURES.md:337/377`. Triage must pick: (a) implement level range + max players from `GroupFinderActivity` with per-field layer `client` / build `1.60.1.71542` (and state the join: `GroupFinderActivity.MapID → Map.ID`), or (b) amend `FEATURES.md` §4 and this round's acceptance to record levels/players as deliberately out of scope. Silence is not acceptable under either.
- **Evidence artifact:** `/home/ian/qa-artifacts/notthott-round12/api_36.json`, `page_36.html`, `dungeons36_1440.png`, `dungeons36_390.png`.

### RED-12-3 — Raw enum ID in the reading path: `Instance type: dungeon (raw ID 1)` (QA-10 RED-2 regression; card explicitly calls `Type 3`-style raw rows a RED)

- **Deployed:** `6edfb3f` (dungeons code == `0ae3dfa`).
- **Repro:** open `/dungeons/36` (or 33/109/409/2856/0) at 1440 and 390; read the `Instance type` row: `dungeon (raw ID 1)`. Molten Core: `raid (raw ID 2)`. Eastern Kingdoms: `none (raw ID 0)`.
- **Expected vs actual:** expected the decoded word only (`dungeon`, `raid`) in the reading path, raw id kept to API `fields.instance_type_id` and the closed provenance drawer (QA-10 RED-2 convention: enum ints live in API + drawer, never in the reading grid). Actual: raw enum printed inline in the reading path on every content page.
- **Cause:** `toolkit/notthott/server.py:2538-2542` (`type_html` appends `f"(raw ID {fields.get('instance_type_id')})"`); row emitted at `server.py:2547`.
- **Evidence artifact:** `/home/ian/qa-artifacts/notthott-round12/dungeons36_1440.png`, `page_36.html`, `page_0.html`.

### RED-12-4 — `.pin-note` build-gap banner back in the reading path, outside the single disclosure (QA-07 RED-1 / QA-10/11 regression)

- **Deployed:** `6edfb3f` (dungeons code == `0ae3dfa`).
- **Repro:** open `/dungeons/36` (or any dungeon page, and `/dungeons/13`, `/dungeons/999999`) at 1440 and 390 without opening anything. The footer text *"World layer: QuestieDB Forever targets build 1.60.1.69893; this client export is build 1.60.1.71542 — same 1.60.1 line, different build. IDs are not adjusted across the gap."* is rendered visibly below the closed `Where this came from` disclosure; on 404 pages it is rendered with **no disclosure at all** (`<details>` count 0).
- **Measured:** `<details>` count 1 (open=false) on content pages; `.pin-note` `inDetails: false`, visible, rect **860×39 @1440**, **358×58 @390** on 36/409/109/2856/3002/0; on `/dungeons/13` and `/dungeons/999999` `.pin-note` visible, 0 `<details>`.
- **Expected vs actual:** expected the build-pin note inside the single closed `Where this came from` disclosure (the fix used on quest/NPC/object pages: `_pin_prov_row` / `_pin_details`, `server.py:1859/1869`, emitted at `server.py:2249/2423`), or absent from the reading path per QA-07/QA-09/QA-11 acceptance. Actual: the old footer pattern is back, reading-path noise on every dungeon page.
- **Cause:** `toolkit/notthott/server.py:2443` (`pin_footer = <div class="record-provenance">…`), inserted after `</details>` at `server.py:2578`; 404 branch uses raw `{pin_html}` at `server.py:2456`; `_dungeon_html` does not reuse `_pin_prov_row`/`_pin_details` (which exist at `server.py:1859-1875`).
- **Evidence artifact:** `/home/ian/qa-artifacts/notthott-round12/browser_metrics.json` (`pin.inDetails=false` on every dungeon page, both widths), `page_36.html`.

---

## YELLOWs

### YELLOW-12-1 — Loot's "absent-with-reason" is implementation-level, and the API doesn't declare loot absent at all
- Page reads `Loot: not available — no loot source is read for dungeon pages; no loot is synthesised or guessed.` The card's reason was the data fact: **no client loot table** (client export has no `CreatureLoot`; only retail `ItemDisenchantLoot` 54 / `ItemSalvageLoot` 527 — `FEATURES.md:377`). Saying "no loot source is read for dungeon pages" describes our code, not the data layer.
- API `/api/v1/dungeons/36`: `fields` has no `loot` key, `missing: []`, `gaps: ["zone_not_recorded","derived_name_match"]` — nothing carries the loot-absent disclosure, so page↔API parity on loot is asymmetric.
- Cause: `server.py:2550-2554` (hard-coded page row), `schema.py:1268` (`DUNGEON_FIELDS` excludes loot).
- Artifact: `api_36.json`, `page_36.html`.

### YELLOW-12-2 — Entrance is silent: no row, no honest gap (no coordinates claimed — passes that half)
- No `Entrance` row on any page; `/dungeons/36` mentions nothing about where the Deadmines entrance is. Checked the world layer actually wired for this serve (`/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` `objects`): no Deadmines / dungeon-entrance object row exists (only `Service Entrance` 175461 and `Mysterious Deadmines Chest` 180024). So "no coordinates claimed if none exist" is satisfied, but the player asking "where is the entrance?" gets silence instead of `not available — the world layer records no dungeon-entrance object for this map` (the same honest-gap pattern Zone uses).
- Card expects the entrance check to name layer + build; if a future CJBEr/Polestar entrance layer lands, this page has no entrance slot to fill.
- Artifact: `page_36.html`, `api_36.json`.

### YELLOW-12-3 — Derived-name caveat repeated verbatim per encounter (24× on Sunken Temple) → noise + em-dash saturation advisory
- `/dungeons/109`: the phrase `(derived_name_match — exact-name match, not an identity claim)` repeats on every matched row (20 times); `/dungeons/36` 8 times; `/dungeons/409` 11 times. First line + drawer already say it once. Impeccable `em-dash-overuse` advisory fires on 36/409/109/3002 at 1440 and 390 (13+ em-dashes in body text) — root cause is this repetition.
- Suggest one legend above the list ("Boss names link on an exact name match to a world NPC — derived, not identity") plus a compact per-row tag, keeping the full sentence in the drawer. Keep it visibly derived (the acceptance is met) — this is polish, not an honesty failure.
- Cause: `server.py:2513-2517` per-item string.
- Artifact: `dungeons109_1440.png`, `impeccable_dungeons_109_390x844.json`, `impeccable_dungeons_36_390x844.json`.

### YELLOW-12-4 — Sunken Temple shows the same boss 2–3× with no note (24 encounters, 13 distinct names; DifficultyID ignored)
- `/dungeons/109` lists `Avatar of Hakkar` ×3, `Atal'alarion` ×3, `Morphaz` ×2, `Hazzas` ×2, `Dreamscythe` ×2, `Weaver` ×2, `Shade of Eranikus` ×2, `Jammal'an the Prophet` ×2 as separate bullet bosses. Source rows are distinct `DungeonEncounter` rows with `DifficultyID` 0 / 201 / 215 (measured: IDs 492/3583/2956 etc.), but the page and API emit neither difficulty nor a grouping, so a player reads 24 bosses where there are 13 names. Rows are honestly distinct; the *presentation* implies duplicates.
- Cause: `schema.py:1389-1402` (encounter dict has `id/name/boss_npc/match` only — no `difficulty_id`), `server.py:2509-2522` (one `<li>` per row, no grouping/annotation).
- Artifact: `page_109.html`, `api_109.json`.

### YELLOW-12-5 — Provenance drawer has two `encounters` rows (duplicate `<th>`)
- `/dungeons/36` drawer `th` heads: `name, instance_type, instance_type_id, encounters, zone_id, zone_name, zone_name_source, encounters` — one per-field provenance row and a second caveat row with the same label. Merge into one row (or label the second `encounter match rule`).
- Cause: `server.py:2557-2568` (loop over `prov` then appended `encounters` row).
- Artifact: `browser_metrics.json`, `page_36.html`.

---

## WHITE (grumbling, discarded / accepted)

- **WHITE-12-1** Own-ID label `MapID 36` and resolved-zone parenthetical `The Temple of Atal'Hakkar (ID 1477)` are consistent with the accepted QA-11 convention (name + ID; own record ID). Only the raw *enum* value is ticketed (RED-12-3).
- **WHITE-12-2** `/dungeons/999999999999999999999999` on the HTML route returns `400 application/json {"error":"invalid_id"}` (shared numeric-range guard) while `/dungeons/abc` returns an HTML 400 page — pre-existing server-wide behaviour, cosmetic.
- **WHITE-12-3** Impeccable `straggler` advisories at 390 on `/dungeons/109` `p.firstline` ("claim." alone) and `/dungeons/3002` first `<li>` ("match" alone) — classic orphan word; advisory only.
- **WHITE-12-4** Deadmines Zone = `not available — client Map row records no AreaTableID (0)` — honest gap (Westfall is not claimed because the Map row doesn't record it); not a defect per the honesty rules, even though a WoW player knows Deadmines is in Westfall.

## GREEN (worth keeping / praising grudgingly)

- **Derived boss links are flagged everywhere they appear** — first line, per-row caveat, API `match: "derived_name_match"`, `provenance.encounters.layer: "derived"` with `build —`, `gaps` includes `derived_name_match`, and the drawer carries the full `DERIVED_NAME_MATCH_REASON`. Not one page states the encounter boss *is* the NPC.
- **Unmatched encounters are honest** — `— no exact-name world NPC match` on 23 rows across 109 (5: `Festering Rotslime`, `Atal'ai Defenders`, `Dreamscythe and Weaver`, `Jammal'an and Ogom`, `Morphaz and Hazzas`), 409 (`The Molten Core`), 2856 (7 of 8), 3002 (2 of 2). No invented names, no fake links.
- **MapID 3002 is a model missing-row state** — 200 with "no client Map row: the map name is not recorded and is not guessed", encounter list shown, both `name` and `instance_type` `not_available` with reason, API 200 schema-valid, no crash.
- **Edge handling is clean** — `/dungeons/13` 404 with the Test Dungeon exclusion rule; `/dungeons/30` (PvP no-encounter map) 404 `dungeon_not_found`; `/dungeons/0` 200 "not an instance", encounter rows not presented as bosses; `/dungeons/abc` 400 HTML; API error bodies validate against the `Error` schema.
- **Loot is explicitly absent on the page, not blank** — even if the wording should be data-level (YELLOW-12-1).
- **Live OpenAPI validation is clean**: 10 DungeonRecord instances (including the 404 `not_available` bodies), `Error` and `Manifest` → 0 errors; live spec == deployed packaged spec (sha256 `00f051e6…ccf3503`).
- **Rendering discipline is clean**: 18 loads (9 URLs × 2 widths) — 0 console errors, 0 horizontal overflow (390 scrollW 390/390), min font 12px, 0 hit-boxes <24px, SSR content complete with JS off, keyboard `/` focus + disclosure operable.
- **The world pin is stated honestly on the record** (`pin_mismatch: true`, `target_build 1.60.1.69893` vs client `1.60.1.71542`) — the wording is right; it just belongs inside the drawer (RED-12-4).

---

## Impeccable design detector (v4.13.20) — 22 findings, triaged

Scans (`TMPDIR=/tmp/imp-tmp`, `detect <url> --json --viewport <vp>`), artifacts `impeccable_*.json`:

| URL | 1440×900 | 390×844 |
|---|---|---|
| `/` | 0 | 2 warning (`body-text-viewport-edge` ⊕ `footer > div`, `p.disclaimer`) |
| `/dungeons/36` | 1 advisory (`em-dash-overuse`) | 2 warning (footer edge) + 1 advisory (em-dash) |
| `/dungeons/409` | 1 advisory | 2 warning + 1 advisory |
| `/dungeons/109` | 1 advisory | 2 warning + 1 advisory (`straggler`) + 1 advisory (em-dash) |
| `/dungeons/3002` | 1 advisory | 2 warning + 1 advisory (`straggler`) + 1 advisory (em-dash) |
| `/dungeons/0` | 0 | 2 warning |
| `/dungeons/13` (404) | detector refuses: "the page returned an error (HTTP 404). Findings would describe the error page, so none are reported." | same |
| `/dungeons/999999` (404) | not scanned — same 404 refusal (1 of 2 error pages spot-checked with the detector) | — |

Totals: **12 warnings** `body-text-viewport-edge`, **8 advisories** `em-dash-overuse`, **2 advisories** `straggler` = 22 findings across 12 scans; 0 findings on `/dungeons/0` @1440 and `/` @1440.

Triage:
- **`body-text-viewport-edge` (12 warnings, 390 only, `footer > div` + `p.disclaimer`)** — the site footer has 0px horizontal padding at 390 and fires identically on `/` (home), so it is a **pre-existing global footer issue, not introduced by the dungeons surface**. Out of scope for this card; triaged to a global polish card (recommend a follow-up card rather than a dungeon-fix ticket). Not dropped: recorded here with the home-page proof.
- **`em-dash-overuse` (8 advisories)** — root cause is the repeated `derived_name_match — …` caveat per encounter → folded into **YELLOW-12-3**.
- **`straggler` (2 advisories)** — WHITE-12-3.

---

## Ticket summary

| ID | Sev | Title | Cause (file:line) |
|---|---|---|---|
| RED-12-1 | RED | No discoverable route to dungeon pages (index 404, no nav, no search hit, no zone link, dead breadcrumb) | `server.py:942`, `:1184`, `:4089`, `:2572` |
| RED-12-2 | RED | Level range + group size absent with no honest gap; `GroupFinderActivity` data exists (Deadmines 17–26, 5 players) and toolkit never reads it | `schema.py:1268`, `server.py:2544-2554` |
| RED-12-3 | RED | Raw enum in reading path: `dungeon (raw ID 1)` / `raid (raw ID 2)` / `none (raw ID 0)` (QA-10 RED-2 regression) | `server.py:2538-2542` |
| RED-12-4 | RED | `.pin-note` visible in reading path outside the single disclosure, plus on 404 with 0 disclosures (QA-07 RED-1 regression) | `server.py:2443`, `:2456`, `:2578` |
| YELLOW-12-1 | YELLOW | Loot reason is implementation-level ("no loot source is read"), not "no client loot table"; API omits loot absence | `server.py:2550-2554`, `schema.py:1268` |
| YELLOW-12-2 | YELLOW | Entrance silent — no row, no honest gap (no coords claimed; world layer has no entrance object) | `server.py:2544-2554`, world `objects` |
| YELLOW-12-3 | YELLOW | Derived-name caveat repeated per encounter (24× on 109) + em-dash saturation advisory | `server.py:2513-2517` |
| YELLOW-12-4 | YELLOW | Duplicate encounter names (DifficultyID 0/201/215 ignored): 24 rows / 13 names on Sunken Temple | `schema.py:1389-1402`, `server.py:2509-2522` |
| YELLOW-12-5 | YELLOW | Provenance drawer has two `encounters` rows | `server.py:2557-2568` |

Counts: **4 RED, 5 YELLOW, 4 WHITE**, 4 GREEN observations; 24 per-check rows; 7 page↔API records parity-checked with 0 fails; 10 live JSON records + Error + Manifest schema-validated with 0 errors; 18 browser loads (9 URLs × 2 widths) with 0 console errors / 0 overflow / 0 sub-12px text / 0 sub-24px targets; 12 detector scans (22 findings, triaged); deployed tests 15 + 28 OK.

**Verdict: WITHHELD** — fix RED-12-1..4 (or adjudicate RED-12-2's scope conflict in `FEATURES.md` §4 vs `t_8ad85a71`), then re-attack on the landing sha.
