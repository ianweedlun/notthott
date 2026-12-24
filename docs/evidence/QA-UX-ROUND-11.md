# QA ROUND 11 — re-attack of the QA-10 RED/YELLOW fixes on the live URL (oracle names, enum rows, placeholder guard, pin-gap, OpenAPI enum, manifest layers, QuestSort provenance, fallback `#guide-clear`)

```
QA ROUND 11 — live URL re-attack: QA-10 RED/YELLOW fixes (quests 5/6/45/2/16/247/349/8867/9332, NPCs 3/1, objects 2739/38, API+OpenAPI, manifest, no-oracle fallback)
deployed_sha   343d5d4bfa8f2dcc83b9875acc89265c902c7b49da111528a3c5c354fa215fa6        (deploy.commit)
target_sha     343d5d4bfa8f2dcc83b9875acc89265c902c7b49da111528a3c5c354fa215fa6        (card t_8888bd1a / PR #37)
manifest_code  343d5d4bfa8f2dcc83b9875acc89265c902c7b49da111528a3c5c354fa215fa6
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

- **Round:** 11 — re-attack of the five QA-10 REDs and three named QA-10 YELLOWs on the deployed build; spot-checks on the QA-10 GREEN list. (Carryover YELLOW-10-2 / YELLOW-10-3 were not in the round-11 fix list and are recorded as still open below.)
- **Date:** 2026-12-22, ~19:10–19:20 EST (2026-12-23T00:16Z gate re-check).
- **Reviewer:** adversarial UX probe, skill `notthott-qa`; **player persona: Dwight** — veteran WoW player since 2005, Thottbot→Wowhead muscle memory, keyboard-first, six tabs open, zero patience for raw IDs or noise-provenance.
- **Target under test:** `https://notthott.weedlun.me/` (openresty single-origin front) proxying the live `notthott-serve` process on `:8123` — `/usr/bin/python3 -m notthott serve --db /home/ian/notthott-data/wowf-1.60.1.71542.sqlite --world-db /home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite --oracle /home/ian/notthott-data/oracle-v1-2026-12-22.sqlite --host 0.0.0.0 --port 8123` — from deploy worktree `/home/ian/notthott-serve/deploy` (clean, HEAD `343d5d4`).
- **Data provenance (from `/api/v1/manifest`, per-record `oracle` block, build drawer, oracle DB `oracle_meta`):** client export `1.60.1.71542`, build_key `8974db196b2e67b4609f41ce1a88f552`, enUS, hotfix `applied`, `dbcache_sha256 5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`, **exported_at `2026-12-22T01:34:11Z`**, tool `forever-db v0.2.0`; world:questie `5a68449a377a` build `1.60.1.69893` (v2 DB `world-questie-5a68449a377a-v2.sqlite`); **Oracle rules v1, `generated_at 2026-12-22T21:13:46.943492+00:00`**, `present_in [world:questie, world:polestar, world:eglink]`; oracle DB `/home/ian/notthott-data/oracle-v1-2026-12-22.sqlite` (6,362 quests / 15,829 NPCs / 14,716 objects / 4,986 ledger conflicts).
- **Method:** real Chromium via CDP at 1440×900 and 390×844 (DOM geometry, computed style, console error/rejection hooks); `curl` byte comparison origin vs proxy; live JSON validated with `validate_schema` imported from `tests/test_openapi_contract.py` against the **live** `/api/v1/openapi.json`; page↔API parity assertions; a throwaway no-`--oracle` instance of the **same deployed code** on `127.0.0.1:8142`; deployed worktree test run. Artifacts: `/home/ian/qa-artifacts/notthott-round11/`.
- **Nothing was pushed or merged; `docs/evidence/QA-UX-ROUND-10.md` untouched; only `docs/evidence/QA-UX-ROUND-11.md` committed by explicit path on a scratch branch/worktree.**

---

## Gate check (first action)

**MATCH — `bash /home/ian/notthott-serve/check-sha.sh` exit 0** (re-run at 2026-12-23T00:16:48Z, still MATCH). Header pasted above verbatim.

| Gate item | Verdict | Evidence |
|---|---|---|
| Deploy pin == card target == manifest `code.sha` == `origin/main` | PASS | `check-sha.sh` MATCH; `deploy.commit` `343d5d4…15fa6`; `origin/main` `343d5d4`; manifest `code.sha` full = `343d5d4…15fa6`; deploy worktree clean |
| Oracle layer live | PASS | manifest `layers.oracle = "available"`, `oracle {rules_version: "1", generated_at: 2026-12-22T21:13:46.943492+00:00}`; 13/13 records `layers.oracle = "available"` |
| Proxy byte-identical to origin | PASS | sha256 prefix equal for `/quests/5` (`21f1545405fa5eeb`), `/quests/349` (`de094176315b7d4e`), `/npcs/3` (`4f47e47184e6fd97`), `/objects/2739` (`3a5f8bdeec82cddf`), `/api/v1/quests/5` (`070abf52dd17b340`), `/api/v1/npcs/3` (`f7129c4cb05f84f6`), `/api/v1/objects/2739` (`36d722e7a1573281`), `/api/v1/manifest` (`b773544346e9b2fa`), `/api/v1/openapi.json` (`641f1e93cc99a39c`) |
| Live OpenAPI == deployed packaged schema | PASS | live sha256 `641f1e93cc99a39c51989ff86fd643b20006008e6eef4d4d8d78b432d2c438ed` == deployed `toolkit/notthott/data/openapi.json` |
| 13 pages + 13 API records 200 | PASS | 9 quests, 2 NPCs, 2 objects (and their `/api/v1/...` JSON) all HTTP 200 |
| 12px floor / 0 overflow / 0 console errors | PASS | 13 pages × 2 widths: min computed font 12px; `scrollW == innerW` (1440: 1425/1440, 390: 390/390); 0 `error`/`unhandledrejection`/`console.error` |
| Hit boxes ≥24px on oracle pages | PASS | 0 targets <24px on all 13 pages at 1440 and 390 |
| `.pin-note` hidden (QA-07 RED-07-1) | PASS | `.pin-note` exists only inside the single closed `<details>` (13/13 pages, `inClosed=true`, innerText empty); 1 `<details>` per page, `open=[false]` |

---

## Per-check table — QA-10 fixes

| QA-10 item | Verdict on `343d5d4` | Evidence (live URL unless stated) |
|---|---|---|
| **RED-10-1** raw referenced IDs in oracle reading path | **FIXED — PASS** | See §A. 0 raw-ID/token hits across all 13 reading paths at both widths; every faction/item/object/quest/zone resolved to the names QA-10 listed; 32 linked targets -> 200 |
| **RED-10-2** raw enum/mask rows in Details grid | **FIXED — PASS** | See §B. `Side` decoded to `Alliance`/`Horde`/`Both factions`; `Races`/`Classes`/`Type` rows absent on all 9 quest pages; object `Type` row absent on both object pages; raw ints remain only in API `fields` + drawer prose |
| **RED-10-3** EG placeholder text on `/quests/349` | **FIXED — PASS** | See §C. Objective = honest gap with `placeholder_text` reason; no `temp text` anywhere in page HTML/API/reading path; both `description` and `objective_text` are `null` with `not_available · placeholder_text` |
| **RED-10-4** false `build pin gap: 1.60.1.71542 vs 1.60.1.71542` | **FIXED — PASS** | See §D. `/quests/16`, `/quests/349`: `build pin gap: 1.60.1.69893 vs 1.60.1.71542` (real pins: world:questie build vs client build); 0 same-pin gaps anywhere in the 13 reading paths |
| **RED-10-5** live JSON fails published OpenAPI schema | **FIXED — PASS** | See §E. `validate_schema`: 0 errors on 9 QuestRecord + 2 NpcRecord + 2 ObjectRecord + Manifest; served `Provenance.layer` enum includes `world:questie`, `world:polestar`, `world:eglink`, `oracle`, `blizzard_api` |
| **YELLOW-10-1** manifest layers disagree with record layers; no oracle pin | **FIXED — PASS** | manifest `layers` == record `layers` on 13/13 records (`client available, api not_wired, world available, derived available, oracle available`); manifest `oracle {rules_version:"1", generated_at:"2026-12-22T21:13:46.943492+00:00"}` == record `oracle` block == DB `oracle_meta` |
| **YELLOW-10-4** negative-zone provenance claims AreaTable | **FIXED — PASS** | `/quests/8867` Zone: `Lunar Festival (ID -366) — name from the client QuestSort`; `/quests/9332`: `Midsummer (ID -369) — name from the client QuestSort`; API `fields.zone_name_source = "client:QuestSort.SortName_lang"` (layer `client`); positive zones still `client:AreaTable.AreaName_lang` |
| **YELLOW-10-5** fallback `#guide-clear` <24px | **FIXED — PASS** | Fallback `:8142` (deployed code, no `--oracle`): `#guide-clear` = **98.7×24** at 1440 and 390 (`min-height: 24px; display: inline-flex; padding: 2px 4px`); guide `<a>` min height 28.8px |
| **Spot-check** one Oracle value per field | **GREEN** | `/quests/6` rep shows `Stormwind (faction ID 72): 75` only; losing Polestar `150` found only inside the closed `<details>`; `/quests/5` shows the chosen 5-faction list; `/quests/349` shows `Level 45` only (EG Link `35` only in drawer) |
| **Spot-check** conflicts only in closed drawer | **GREEN** | 1 ledger `<tr>` inside the single closed `Where this came from` `<details>` (open=false on all 13 pages, both widths): `reputation_rewards also in world:polestar: [[72,25]] · build 1.60.1.71346 chosen: world:questie: [[47,6.25],…]`; zero-conflict records n3/o2739 show "No conflicts recorded for this record in the Oracle ledger." inside the drawer |
| **Spot-check** no-oracle fallback honest | **GREEN** | `:8142` `/quests/{5,6,16,349}`, `/npcs/3`, `/objects/2739` 200; named reps/zones, guide + checklist rendered; no `oracle` block/labels/`oracle:` strings; `/quests/349` fallback still `Objective: not available — QuestieDB's Forever entry…` (0 `temp text`) |
| **Spot-check** API↔page parity | **GREEN** | 116 parity/consistency assertions across 13 records (title, level, zone name+ID, rewards incl. `(choice)`, typed objective name×count, prereq titles, named rep faction/amount, spawn count+zone): **0 fails** |
| **Spot-check** 0 overflow / 12px floor / 0 console errors | **GREEN** | verified at 1440×900 and 390×844 on all 13 pages (see gate table) |
| **Spot-check** no sub-24px targets on oracle pages | **GREEN** | 0 small targets on 13 pages at both widths |
| **Spot-check** `.pin-note` hidden | **GREEN** | inClosed true on 13/13; the header `Details` drawer is 0px tall closed and opens to show `Code 343d5d4` |
| Deployed worktree tests | **GREEN** | `tests.test_openapi_contract` 28 tests OK; `tests.test_oracle_wiring` 23 tests OK (51 total) |

---

## §A — RED-10-1: names resolved in the reading path (no raw IDs, no `(breadcrumb)`)

Scanned every Details `/npcs /objects` grid row and the DOM reading path (text nodes outside `<details>`) for: `\b(faction|item|object|npc|quest|zone|creature|spell)\s+-?\d+`, `Quest \d+`, `name not resolved`, `(breadcrumb)`/`breadcrumb`, `in zone \d+`, 32-bit masks, `temp text` — **0 hits at 1440 and 0 at 390**.

Resolved values seen (all live, 1440 and 390):

| Record | Resolved reading-path text |
|---|---|
| `/quests/5` | `Ironforge (faction ID 47): 6.25, Gnomeregan Exiles (faction ID 54): 6.25, Darnassus (faction ID 69): 6.25, Stormwind (faction ID 72): 25, Alliance (faction ID 469): 6.25`; `Prerequisites: Raven Hill (required) (in quest chain)` → `/quests/163` |
| `/quests/6` | `Stormwind (faction ID 72): 75`; `Objectives (typed): Garrick's Head ×1` → `/items/182`; `Prerequisites: Brotherhood of Thieves (any one of these)` → `/quests/18` |
| `/quests/45` | `Stormwind (faction ID 72): 50`; `Prerequisites: Find the Lost Guards (any one of these)` → `/quests/37` |
| `/quests/2` | `Horde (67): 25, Undercity (68): 25, Orgrimmar (76): 25, Thunder Bluff (81): 100, Darkspear Trolls (530): 25`; `Sharptalon's Claw ×1` → `/items/16305`; `The Ashenvale Hunt (any one of these)` → `/quests/6383` |
| `/quests/247` | `Horde 37.5 / Undercity 37.5 / Orgrimmar 37.5 / Thunder Bluff 150 / Darkspear Trolls 37.5`; prereqs `Sharptalon's Claw`, `Ursangous's Paw`, `Shadumbra's Head` → `/quests/{2,23,24}` |
| `/quests/349` | `Gorilla Fang ×10` → `/items/2799`; `Prerequisites: Stranglethorn Fever (required)` → `/quests/348` |
| `/quests/16` | `Refreshing Spring Water ×1` → `/items/159` |
| `/quests/8867` | `Firework Launcher ×8` → `/objects/180771`, `Cluster Launcher ×2` → `/objects/180772`; `Cenarion Circle (faction ID 609): 50`; six prereq links `The Lunar Festival (required) (in quest chain)` → `/quests/8870…8875` |
| `/quests/9332` | `Flame of Darnassus ×1` → `/items/23184` |
| `/npcs/3` | `Spawns: 9 spawn points in Duskwood (ID 10)` |
| `/objects/2739` | `Spawns: 1 spawn points in Teldrassil (ID 141)` |

- 32 linked targets opened (items 182/16305/2799/23184/159/60/3070/6076/4536/21711/23211/23326/23247/16658, objects 180771/180772/55/56, npcs 288/823/12696, quests 163/8870/8871/8875/348/2/23/24/37/18/6383): **all HTTP 200**.
- API carries the name fields QA-10 expected: `fields.reputation_reward_named[] {faction_id, faction_name, amount}`, `fields.typed_objectives[].name`, `fields.prereq[].title`, `fields.spawns.zone_names` (`{"10":"Duskwood"}`, `{"141":"Teldrassil"}`); 0 unresolved `name`/`title` across the 13 records.
- Fix seen at: `toolkit/notthott/schema.py` (`oracle_quest` named fields, `_oracle_spawns_summary` `zone_names`) and `toolkit/notthott/server.py` (typed objective/prereq/rep/spawn renderers).

## §B — RED-10-2: enum/mask rows decoded or omitted

- `Side` rows render human labels: `Alliance` (5, 6, 45, 16), `Horde` (2, 247, 9332), `Both factions` (349, 8867). No `Side 1/2/0` anywhere in the reading path.
- `Races` / `Classes` / `Type` rows are **absent** from the Details grid on all 9 quest pages; `Type` is absent on `/objects/2739` and `/objects/38`.
- Raw values remain in API `fields` only (`q5`: `side:1, races:4294967373, classes:0, type:0`; `o2739`: `type:3`; `o38`: `type:2`) — explicitly allowed ("raw may live in the drawer/API").
- Fix seen at: `toolkit/notthott/server.py` `_quest_html` (`_side_labels`, rows removed) and `_npc_object_html` (Type row removed).

## §C — RED-10-3: `/quests/349` placeholder text treated as a gap

- Details grid `/quests/349`: `Objective: not available — The recorded text is source-layer placeholder dump text, not real quest text; it is treated as missing rather than shown as an objective or completion text.`
- `page_q349.html` contains **0** occurrences of `temp text`; API `fields.objective_text = null`, `fields.description = null`; `provenance.objective_text` and `provenance.description`: `status: not_available`, reason `placeholder_text`; `gaps` includes `placeholder_text`; drawer shows both rows with `status not_available · The recorded text is source-layer placeholder dump text…`.
- Whole-DB scan (read-only) for `temp text%`, `placeholder%`, `test%`, `lorem ipsum`, `todo`, `tbd`, `xxx`, `temp %` in `objective_text`/`description`: only quest 349 matches (guard covers the known case).
- Note (non-blocking, WHITE-3): the `Completion text` row is omitted entirely when `description` is null (`server.py:1979-1981`: row only drawn when `description is not None and != objective_text`), so for description the honest `placeholder_text` reason is visible only in the closed drawer. Consistent with pre-existing world-layer behaviour for missing descriptions; no placeholder is shown.

## §D — RED-10-4: real build pins in the `In this client export` gap

- `/quests/16` and `/quests/349`: `Not listed in this client export's QuestV2 table. This quest is in the QuestieDB import but not in this client export's QuestV2 table (build pin gap: 1.60.1.69893 vs 1.60.1.71542).`
  - `1.60.1.69893` = `oracle_meta.inputs_json.questie.build` (world:questie `5a68449a377a`); `1.60.1.71542` = client export `build.version`; API `world.target_build = "1.60.1.69893"`.
- No other in-scope page prints a pin gap; no `X vs X` instance in any of the 13 reading paths.
- Fix seen at: `toolkit/notthott/schema.py` `_oracle_blocks` (`world_build` from oracle_meta builds) and `toolkit/notthott/server.py` (`_gap` only when pins differ).

## §E — RED-10-5: live JSON validates against the served OpenAPI

`validate_schema` imported from `toolkit/tests/test_openapi_contract.py` (deployed worktree) against the live `/api/v1/openapi.json` (`components.schemas`):

| Schema | Instances | Errors |
|---|---|---|
| `QuestRecord` | `/api/v1/quests/{5,6,45,2,16,247,349,8867,9332}` | **0** (was 18 on q5/q6/q349) |
| `NpcRecord` | `/api/v1/npcs/{3,1}` | **0** (was 7 on n3) |
| `ObjectRecord` | `/api/v1/objects/{2739,38}` | **0** (was 5 on o2739) |
| `Manifest` | `/api/v1/manifest` | **0** |

- Served `Provenance.layer` enum: `['client','api','world','derived','world:questie','world:polestar','world:eglink','oracle','blizzard_api']`; `toolkit/openapi.yaml:895` matches; live `openapi.json` == deployed packaged `toolkit/notthott/data/openapi.json` (sha256 `641f1e93…c438ed`).

---

## Carryover YELLOWs (not in the round-11 fix list — still open, non-blocking)

- **YELLOW-10-2** — oracle-wired quest pages still do not render `Guide & checklist`, `Related quests`, `Start items` / `Related quest items`, nor the world-layer rewards caveat (`/quests/5,6,349,8867,9332`; confirmed 0 "Guide & checklist" in visible text on all 9 oracle quest pages; `/quests/6` Rewards row has no caveat).
- **YELLOW-10-3** — Oracle build still collapses present-empty lists to NULL: `/api/v1/quests/5` `fields.rewards = null` with `rewards_not_recorded` gap vs fallback `rewards: []`; page says "No layer records reward items…". Unchanged.

## New YELLOW / WHITE (this round; nothing RED)

- **YELLOW-11-1** — identical prerequisite labels for distinct quest IDs: `/quests/8867` renders six identical `The Lunar Festival (required) (in quest chain)` links (oracle quests 8870–8875 genuinely share the title), and `/quests/349` lists `Stranglethorn Fever (required)` (quest 348 shares the title with 349). Data-accurate and links go to distinct `/quests/<id>`; suggestion: add a disambiguator such as `The Lunar Festival (quest 8870)` or “part N of 6” so a reader can tell them apart. Not a defect against the acceptance.
- **WHITE-1** — fallback guide checklist `.guide-check` labels have no CSS (`quest_guide.py`), so at 390 the two checkbox items flow inline (`…Northshire Abbey.☐ Turn in to Deputy Willem`). Pre-existing, not touched by PR #37; effective hit area is the label (41.8px tall).
- **WHITE-2** — the 13×13 `<input type=checkbox>` inside each `.guide-check` label shows in an input-level hit-box probe, but the wrapping `<label>` is 41.8px tall and is the click target; not a defect.
- **WHITE-3** — as §C: `Completion text` row omitted for null `description`; reason is in the closed drawer only.
- **WHITE-4** — fallback `:8142` manifest reports `layers.oracle = "not_wired"` while fallback record `layers` omits the `oracle` key (live site agrees 13/13); honest, no contradiction.
- **WHITE-5** (carryover, not re-filed) — `1 spawn points` plural grammar; `/quests/9332` `Money reward: 7000` bare copper.

## GREEN (kept / must not regress)

- Deploy gate MATCH end-to-end (deployed == target == manifest code.sha == origin/main; deploy worktree clean; proxy byte-identical to origin incl. OpenAPI/manifest).
- Oracle synthesis: one value per field, per-field winning-layer provenance, losing values only in the closed ledger drawer, honest v1-XP null, honest no-invention nulls.
- Conflicts ledger: one row per (field, other layer) with both values + builds, inside the closed `Where this came from` disclosure; "No conflicts recorded…" on zero-conflict records.
- No-oracle fallback unchanged and honest; guide + checklist present; `#guide-clear` 98.7×24; guide links ≥24px.
- API↔page parity 116/116; live JSON + manifest validate against served OpenAPI (0 errors); 51 deployed tests OK.
- 0 horizontal overflow, 12px font floor, 0 console errors, 0 sub-24px targets on oracle pages, `.pin-note` hidden, both widths 1440×900 and 390×844.

---

## Tickets (against `343d5d4bfa8f2dcc83b9875acc89265c902c7b49da111528a3c5c354fa215fa6`)

**No new REDs.** No blocking tickets. The three QA-10 RED/YELLOW items above that were in scope all pass; YELLOW-11-1 is a non-blocking suggestion; carryover YELLOW-10-2/10-3 remain open from round 10 (not part of this fix list).

## Verdict line

**Sign-off: GREEN — PASS on `343d5d4bfa8f2dcc83b9875acc89265c902c7b49da111528a3c5c354fa215fa6`.** All five QA-10 REDs (raw referenced IDs, raw enum/mask rows, EG placeholder text, false build-pin gap, OpenAPI `Provenance.layer` enum) and the three named YELLOWs (manifest layers + oracle pin, QuestSort zone provenance, fallback `#guide-clear` 24px) are verified fixed on the deployed build, with the QA-10 GREEN list re-confirmed at 1440×900 and 390×844: 116/116 API↔page parity, 0 OpenAPI validation errors, 0 console errors, 0 overflow, 12px floor, 0 sub-24px targets on oracle pages, `.pin-note` hidden. Remaining YELLOW-10-2 / YELLOW-10-3 and the new YELLOW-11-1 / WHITE notes are non-blocking.
