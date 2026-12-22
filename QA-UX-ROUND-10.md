# QA ROUND 10 — Oracle wiring on the live URL: synthesised fields, conflicts-ledger drawer, no-oracle fallback, provenance

```
QA ROUND 10 — live Oracle wiring (quests 5/6/45/2/16/247/349/8867/9332, NPCs 3/1, objects 2739/38, API, conflicts ledger, no-oracle fallback)
deployed_sha   9f417de87c4b5341660d8831147f0bc5aa8a41c6ee28205d8f0249c9445a8c72        (deploy.commit)
target_sha     9f417de87c4b5341660d8831147f0bc5aa8a41c6ee28205d8f0249c9445a8c72        (card t_5554ca45 / PR #34)
manifest_code  9f417de87c4b5341660d8831147f0bc5aa8a41c6ee28205d8f0249c9445a8c72
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

- **Round:** 10 (first full player-voice attack on the Oracle-wired site; carries QA-07 RED/YELLOW regression checks forward)
- **Date:** 2026-12-22, ~18:15–18:50 EST
- **Reviewer:** adversarial UX probe, skill `notthott-qa` + `notthott`; **player persona: Dwight** — veteran WoW player since 2005, Thottbot→Wowhead muscle memory, keyboard-first, six tabs open, zero patience for raw IDs or slow pages.
- **Core task:** "look up quests *Jitters' Growling Gut*, *Bounty on Garrick Padfoot*, *Discover Rolf's Fate*, *Stranglethorn Fever*, *Lunar Fireworks*, *Stealing Darnassus's Flame*, *Sharptalon's Claw*, *Give Gerard a Drink*, *The Hunt Completed*, NPC *Flesh Eater* / *Waypoint*, object *Chest of the Black Feather* / *Captain Sanders Chest* — confirm each page speaks with ONE Oracle value, the disagreements live only in the provenance drawer, and the API agrees with the page."
- **Target under test:** systemd `notthott-serve.service` on `:8123` (active; ExecStart `--db wowf-1.60.1.71542.sqlite --world-db world-questie-5a68449a377a-v2.sqlite --oracle /home/ian/notthott-data/oracle-v1-2026-12-22.sqlite --host 0.0.0.0 --port 8123`) and its public single-origin front `https://notthott.weedlun.me/` (openresty). Deploy worktree `/home/ian/notthott-serve/deploy` at `9f417de` (clean).
- **Data provenance (from `/api/v1/manifest`, `/api/v1/quests/5`, per-record `oracle` block, build drawer):** client export `1.60.1.71542`, build key `8974db196b2e67b4609f41ce1a88f552`, enUS, hotfix `applied` `dbcache_sha256 5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`, **exported `2026-12-22T01:34:11Z`**, tool `forever-db v0.2.0`; world layer QuestieDB Forever `5a68449a377a` build `1.60.1.69893`; **Oracle synthesis rules v1, `generated_at 2026-12-22T21:13:46.943492+00:00`, present_in `world:questie`, `world:polestar`, `world:eglink`** (private DB `/home/ian/notthott-data/oracle-v1-2026-12-22.sqlite`: 6,362 quests / 15,829 NPCs / 14,716 objects / 4,986 ledger conflicts).
- **Method:** real Chromium via CDP at 1440×900 and 390×844, computed-style + DOM geometry probes, console error/rejection hooks, `curl` byte comparison origin vs proxy, live JSON validated against the deployed `notthott/data/openapi.json` (`validate_schema` from `tests/test_openapi_contract.py`), API↔page parity assertions, a second server instance of the **same deployed code with no `--oracle`** on `127.0.0.1:8141` for the fallback, and the deployed worktree's oracle-wiring/contract tests. Artifacts: `/home/ian/qa-artifacts/notthott-round10/`.
- **Nothing of mine was committed to `origin/main` except this report (detached worktree, explicit path, not pushed).**

---

## Gate check (first action)

**MATCH — `bash /home/ian/notthott-serve/check-sha.sh` exit 0.** Header pasted above verbatim. Cross-checks: `deploy.commit` = `9f417de87c4b…5a8c72`; `origin/main` = `9f417de` at round start; `/api/v1/manifest` `code.sha` = `9f417de87c4b…5a8c72`, `code.short` = `9f417de`; `/api/v1/openapi.json` sha256 equals the deployed packaged schema (`74bb0d64…`); live `/quests/5` and `/quests/349` byte-identical origin vs proxy (sha256 `22cf77e6…` and `62ffc9be…`); unit confirms `--oracle` wired.

| Gate item | Verdict | Evidence |
|---|---|---|
| Deploy pin == card target == manifest `code.sha` | PASS | `check-sha.sh` header above; manifest `code` block |
| Oracle layer actually live | PASS | record `layers.oracle = "available"`; `oracle` block rules_version `"1"`; build drawer `Code 9f417de` |
| Proxy byte-identical to origin | PASS | sha256 equal for `/quests/5` (`22cf77e6…`, 42,543 B) and `/quests/349` (`62ffc9be…`, 42,307 B) |
| Relative URLs only / no overflow | PASS | `scrollW == innerW-15` at 1440 (1425/1440) and 390 (375/390), all 13 pages |
| 12px font floor | PASS | min computed font 12px at 1440 and 390 |
| Console clean | PASS | 0 `error` / `unhandledrejection` on `/quests/{5,6,16,349,8867}`, `/npcs/{3,1}`, `/objects/{2739,38}` |
| ≥24px hit boxes | **PASS live / FAIL fallback** | oracle pages: 0 targets <24px at 1440 & 390; no-oracle fallback `/quests/6`: `Clear checklist` button **91×19** → YELLOW-10-5 |
| Pin-note hidden (QA-07 RED-07-1) | PASS | `.pin-note` inside closed `<details>` (`inClosedDetails=true`); 1 `<details>` per page, summary "Where this came from" |

---

## Scope 1 — quest pages (5 / 6 / 45 / 2 / 16 / 247 / 349 / 8867 / 9332)

| Check | Verdict | Evidence |
|---|---|---|
| Oracle value replaces world layer per field | **GREEN** | every field provenance `source = oracle:*`; `layers.oracle = available`; e.g. `/quests/5` `title oracle:quests.title · layer world:questie · build 1.60.1.69893`; `/quests/6` rewards from `world:polestar`, rep from `world:questie`; `/quests/349` objective from `world:eglink` (world-layer page would say NOT available) |
| Layer labels honest; no client-export tier on synthesised values | **GREEN** | 13 records × provenance: `client` layer only on `zone_name`/`zone_name_source`/`in_client_questv2`/`client_name` (AreaTable / QuestV2.ID / Creature.Name_lang), all traced to client tables; world/derived/oracle sources carry their own layer + build; `xp` is `layer oracle · status not_available` with the "XP is not synthesised in Oracle rules v1" note |
| Oracle build pin visible but hidden from reading path | **GREEN** | `build pin` row *"Oracle synthesis (rules v1, generated 2026-12-22T21:13:46.943492+00:00)…"* inside the closed `Where this came from` `<details>`; attribution lists Polestar/EG Link/QuestieDB licences + "one synthesised value per field" |
| One value per field; no alternatives in reading path | **GREEN** | `/quests/6` shows `faction 72: 75` only — the losing Polestar `150` appears only in the ledger row inside the closed drawer; `/quests/5` shows chosen 5-faction list only, Polestar `[[72,25]]` only in drawer |
| Typed rewards from Oracle (choice marker) | **GREEN** | `/quests/6` `Layered Tunic (choice) · Ensign Cloak (choice) · Tapered Pants (choice)`; `/quests/9332` 4×(choice)+Burning Blossom; `/quests/8867` `Lunar Festival Invitation`; `/quests/16` `Shiny Red Apple`; API `rewards` with `{id,name,kind,count}` |
| Honest nulls where Oracle has no value (no invention) | **GREEN / RED exception** | `/quests/5,45,2` rewards/money/typed objectives = "not available — No layer records … in the Oracle synthesis"; `xp` explicit "not synthesised"; NOT fabricated. **Exception:** `/quests/349` shows EG Link placeholder text as real Objective/Completion → RED-10-3 |
| No raw numeric IDs in the reading path | **RED** | `faction 47: 6.25 …` (5, 6, 45, 2, 247, 8867); `item 182 ×1` etc. typed objectives (6, 2, 16, 349, 9332, 8867); `Quest 163 (all)` prerequisite IDs (5, 6, 45, 2, 247, 349, 8867) + raw `(breadcrumb)` token; new raw mask/enum rows `Side 1 / Races 4294967373 / Classes 0 / Type 0` on every quest (fallback page has none of these rows) → RED-10-1, RED-10-2 |
| False provenance statement on not-in-QuestV2 quests | **RED** | `/quests/16` and `/quests/349`: *"build pin gap: 1.60.1.71542 vs 1.60.1.71542"* (identical versions; 802/6,362 oracle quests are not in client QuestV2) → RED-10-4 |
| Zone name attribution correct | **YELLOW** | `/quests/8867` Lunar Festival (ID -366), `/quests/9332` Midsummer (ID -369): says *"name from the client AreaTable"* while the name comes from client **QuestSort** (fallback page says QuestSort; 983 negative-zone quests) → YELLOW-10-4 |
| Previously fixed RED-07-3 (reward triplication / false linked-items caveat / invented ×1) | **MOSTLY GREEN** | one `Rewards` row, no `Linked items` row, no guide ×1; but the world-layer rewards caveat ("typed links derived from … not from the client export") is not rendered on the oracle Rewards row → YELLOW-10-2 |
| Guide & checklist on oracle quest pages | **YELLOW** | absent on all 9 oracle quest pages (server disables guide when `rec.oracle`); fallback pages still render it → YELLOW-10-2 |

---

## Scope 2 — NPC / object pages (3 / 1 / 2739 / 38)

| Check | Verdict | Evidence |
|---|---|---|
| Oracle values replace world layer; provenance | **GREEN** | `/npcs/3`: `name oracle:npcs.name · layer world:questie · build 1.60.1.69893`; `client_name client:Creature.Name_lang · not_available · Not present in this client export's Creature table`; `/objects/2739` `type oracle:objects.type · layer world:polestar · build 1.60.1.71346` |
| Honest nulls / missing | **GREEN** | `/npcs/1` `Spawns: not available — No layer records spawn points for this record in the Oracle synthesis` (API `spawns:null`, `missing:["spawns"]`); `/objects/38` same; `Subname: not available` npc 3; `Zone not recorded (ID 0)` explained |
| Raw IDs in reading path | **RED** | `/npcs/3` `Spawns: 9 spawn points in zone 10 (name not resolved)`; `/objects/2739` `1 spawn points in zone 141 (name not resolved)` — the Zone row 4 lines above resolves Duskwood (ID 10) / Teldrassil (ID 141); fallback page already prints `Duskwood (ID 10)` → RED-10-1 |
| Raw enum `Type` row added by oracle | **RED** | `/objects/2739` `Type: 3`, `/objects/38` `Type: 2` (no Type row on fallback world-layer object page) → RED-10-2 |
| Conflicts drawer on zero-conflict records | **GREEN** | `/npcs/3`, `/objects/2739`: `conflicts: No conflicts recorded for this record in the Oracle ledger.` inside closed `<details>` |

---

## Scope 3 — conflicts-ledger drawer

| Check | Verdict | Evidence |
|---|---|---|
| Conflict shown once, both values + layers | **GREEN** | `/quests/5` drawer: `reputation_rewards \| also in world:polestar: [[72,25]] · build 1.60.1.71346` / `chosen: world:questie: [[47,6.25],[54,6.25],[69,6.25],[72,25],[469,6.25]]`; API `oracle_conflicts` 1 row (`chosen_layer world:questie`, `other_layer world:polestar`); same single row on 6 and 45 |
| Not user-facing options | **GREEN** | only the chosen value appears in the Details grid; losing value appears nowhere outside the drawer |
| Hidden behind the disclosure, not in default reading path | **GREEN** | ledger rows are `<tr>` inside the single `Where this came from` `<details>` which is `open:false` on all 13 pages (height 34.9px closed; 1,333px open); header `Details` button opens only the build-banner drawer (build/key/code/locale/hotfix/export/tool), ledger stays in the record disclosure |
| Ledger readability | **YELLOW / WHITE** | raw JSON arrays + snake_case key (`reputation_rewards`, `[[72,25]]`) — both values and layers are present and correct; technical drawer, names not resolved → WHITE-1 |

---

## Scope 4 — API parity, manifest, contract

| Check | Verdict | Evidence |
|---|---|---|
| `/api/v1/quests/5`, `/npcs/3`, `/objects/2739` match rendered page | **GREEN** | 87/87 parity assertions across 13 records (title, level, zone name+ID, givers/finishers, rewards, rep pairs, prereq, typed objectives, null messages, spawns, type): 0 mismatches |
| Oracle blocks present in API | **GREEN** | `oracle {rules_version:"1", generated_at, present_in:[world:questie,world:polestar,world:eglink]}` and `oracle_conflicts` on quests 5/6/45 (1 each); `layers.oracle = "available"` |
| `manifest` + `code.sha` MATCH deployed | **GREEN** | manifest `code.sha` full = deployed; site_build matches; manifest validates against its own `Manifest` schema |
| Contract matches `openapi.yaml` / `/api/v1/openapi.json` | **RED** | live oracle JSON fails `validate_schema(…, QuestRecord/NpcRecord/ObjectRecord)` — `provenance.*.layer` values `world:questie`, `world:polestar`, `world:eglink`, `oracle` are not in enum `[client, api, world, derived]`: **18 errors** on `/api/v1/quests/5` (also 6, 45, 349), **7** on `/api/v1/npcs/3`, **5** on `/api/v1/objects/2739`; live `/api/v1/openapi.json` is the deployed file (same sha256) → RED-10-5 |
| Manifest vs record layer reporting | **YELLOW** | manifest: `api:"available"`, no `oracle` key, no oracle pin; record: `api:"not_wired"`, `oracle:"available"`; server passes `api_available=True` blindly (`server.py:3635`) → YELLOW-10-1 |
| Oracle-wiring + contract test run | **GREEN** | deployed worktree `tests.test_oracle_wiring tests.test_openapi_contract` → **Ran 42 tests in 24.4s — OK** (note: `test_oracle_wiring` never calls `validate_schema`, hence RED-10-5 stays green) |

---

## Scope 5 — no-oracle fallback (same deployed code, `:8141` without `--oracle`)

| Check | Verdict | Evidence |
|---|---|---|
| Fallback 200, world-layer behaviour unchanged | **GREEN** | `/quests/{5,6,16,349}` + `/npcs/3` + `/objects/2739` 200 on `127.0.0.1:8141`; `/quests/5` shows named reps `Ironforge (faction ID 47): 6.25 …`, `/npcs/3` `9 spawn points in Duskwood (ID 10)`, guide & checklist present, `Related quests Leads to: Raven Hill`, no `oracle` block/labels, `layers` has no `oracle` key |
| No fabricated values / honest gaps | **GREEN** | `/quests/349` fallback: `Objective not available — QuestieDB's Forever entry at commit 5a68449a has no objectives text…` (no EG placeholder leaks in fallback); `/quests/16` same; gaps `objective_text_missing`, `not_in_client_questv2` |
| Fallback pin-note / disclosure | **GREEN** | QA-07 RED-07-1 fix intact (pin inside closed `<details>`) |
| Fallback hit boxes | **YELLOW** | `Clear checklist` is a `<button id="guide-clear">` **91×19** at 390 (and 1440); the QA-07 fix only covered `#guide a` → YELLOW-10-5 |
| Fallback rewards semantics | **GREEN** | `/quests/5,45,2,349` API `rewards: []`, `status: available`, phrase "none recorded in the world layer" — this is what the oracle build then collapses → YELLOW-10-3 |

---

## Scope 6 — QA-07 carry-forward + layout / 390px

| Item | Status | Evidence |
|---|---|---|
| **QA-07 RED-07-1** `.pin-note` build banner hidden | **STAYS FIXED** | `.pin-note` `inClosedDetails: true` on all probed pages; single `<details>` summary "Where this came from"; no `.record-provenance` footer |
| **QA-07 RED-07-2** raw numeric IDs | **REGRESSED IN ORACLE MODE** | fixed on fallback/world path (named factions/items/zones), raw again on the oracle path → RED-10-1 (+ new enum rows RED-10-2) |
| **QA-07 RED-07-3** reward triplication / false caveat / ×1 | **NOT PRESENT** (guide absent on oracle pages) | one `Rewards` row; no `Linked items`; no guide ×1; caveat intentionally absent → YELLOW-10-2 |
| **QA-07 RED-07-4** guide links ≥24px | **GUIDE NOT RENDERED** in oracle mode; fallback guide links fixed | fallback `/quests/6@390`: all guide `<a>` ≥24px; only `Clear checklist` button is 19px → YELLOW-10-5 |
| **QA-07 YELLOW-07-1** manifest `layers.world=not_wired` | **PARTIAL RELAPSE** | world now `available` on manifest, but `api` flipped to a false `available` and `oracle` missing → YELLOW-10-1 |
| 390px header | YELLOW (carryover) | 127px on record pages (unchanged from QA-07 YELLOW-07-4) |
| 390px layout | **GREEN** | no horizontal overflow on any of 13 pages; text wraps; no clipping |
| Hit boxes on oracle pages | **GREEN** | 0 targets <24px at 1440 and 390 (no guide rendered) |

---

## Scope 7 — Dwight's rant (in character)

> **Dwight, six tabs open, reading `/quests/5`**
>
> OK. The synthesis idea is right — one answer, no "pick a layer" bullshit, the Polestar disagreement tucked in the flap where I have to go looking for it. Good. The drawer says which build every field came from and the Oracle pin is in there too, not sprayed across the top of the page. Whoever moved that: thank you.
>
> Now the bad part. Quest 5. **`Races 4294967373`. `Side 1`. `Classes 0`. `Type 0`.** What the hell am I reading? The world-layer page didn't even have those rows, and now they're in my face as raw bitmasks. Then **`Reputation reward faction 47: 6.25, faction 54: 6.25…`** — that was fixed two rounds ago! The old page said *Ironforge (faction ID 47)*. Oracle mode threw the names away. Same with **`item 182 ×1`** — the oracle DB literally knows item 182 is *Garrick's Head* — and **`Quest 163 (all) (breadcrumb)`** — the word "breadcrumb" is a column name, not English. And `9 spawn points in zone 10 (name not resolved)` right under a Zone row that says Duskwood. Unbelievable — the "(name not resolved)" suffix is technically honest and still reads like a bug report.
>
> `/quests/349` is the kicker: **Objective: `temp text 02 - log`. Completion text: `temp text 02 - description`.** Dev placeholder text. On a live page. Labelled `world:eglink · status available`. And right under it: *"build pin gap: 1.60.1.71542 vs 1.60.1.71542"* — a gap between a build and itself. That's the kind of provenance that reads as noise, and I'll take honest silence over noise every day of the week.
>
> And where did the Guide & checklist go? It was there yesterday. Related quests? Start items? Gone on every oracle page. The fallback page still has them, so it's not the data — it's the wiring.
>
> Try the API like a normal person: `curl /api/v1/quests/5` and run it against `/api/v1/openapi.json` — **18 schema errors**. If I generate a client from your own spec, every oracle record blows up. That's not "provenance-first", that's a spec that wasn't updated.

---

## Pragmatism filter

### RED (5)
- **RED-10-1** — raw referenced IDs are back in the oracle reading path: reputation faction IDs (quests 5/6/45/2/247/8867), typed-objective target IDs `item 182 ×1`, `item 16305 ×1`, `object 180771 ×8` (quests 6/2/16/349/9332/8867), prerequisite quest IDs `Quest 163 (all)` + raw `(breadcrumb)` token (5/6/45/2/247/349/8867), spawn zone `zone 10 (name not resolved)` / `zone 141 (name not resolved)` (NPC 3, object 2739). QA-07 RED-07-2 regression on the oracle-wired build.
- **RED-10-2** — new raw internal enum/mask rows in the Details grid on every oracle quest/object page: `Side 1`, `Races 4294967373` / `8589934770`, `Classes 0`, `Type 0` (quests), `Type 3` / `Type 2` (objects). The world-layer page does not show these rows; the Oracle wiring added them raw.
- **RED-10-3** — EG Link placeholder/dump text shown as real quest text on `/quests/349`: Objective `temp text 02 - log`, Completion text `temp text 02 - description`, provenance `world:eglink · status available`. 1 quest in the oracle DB carries it.
- **RED-10-4** — false provenance claim on the 802 oracle quests absent from client QuestV2: `build pin gap: 1.60.1.71542 vs 1.60.1.71542` (`/quests/16`, `/quests/349` in scope).
- **RED-10-5** — every live oracle record fails the published OpenAPI contract: `Provenance.layer` enum `[client, api, world, derived]` rejects `world:questie` / `world:polestar` / `world:eglink` / `oracle` (18 errors on `/api/v1/quests/5`, 7 on `/api/v1/npcs/3`, 5 on `/api/v1/objects/2739`).

### YELLOW (5)
- **YELLOW-10-1** — `/api/v1/manifest` layers contradict the record layers: manifest `api:"available"` vs record `api:"not_wired"`; manifest has no `oracle` key or oracle pin although the site serves the Oracle synthesis (`server.py:3635` passes `api_available=True` unconditionally).
- **YELLOW-10-2** — oracle-wired quest pages lose the `Guide & checklist`, `Related quests`, `Start items` / `Related quest items` rows (guide disabled when `rec.oracle`, `server.py:3832`; those fields are not in the oracle record) and the world-layer rewards caveat from QA-07 RED-07-3 is not rendered on the oracle `Rewards` row.
- **YELLOW-10-3** — the Oracle build collapses present-empty lists to NULL: v2 world layer reports `rewards: []` `available` ("none recorded in the world layer") for quests 5/2/45/349, oracle pages say `not available — No layer records reward items…` and add `rewards_not_recorded` / `reputation_not_recorded` / `typed_objectives_not_recorded` gaps (`oracle.py:620-623` `p_rew if p_rew else MISSING`), against ORACLE.md principle 3 ("empty vs missing preserved — never collapse them"). Honest null (no invention) but semantics changed; parent handoff already flagged to owner.
- **YELLOW-10-4** — negative-zone quests (8867 Lunar Festival -366, 9332 Midsummer -369; 983 quests in oracle) get *"name from the client AreaTable"* while the name is resolved from client **QuestSort** (fallback page says QuestSort). Layer is right; the table attribution is wrong.
- **YELLOW-10-5** — no-oracle fallback `Clear checklist` is a `<button id="guide-clear">` **91×19** at 390/1440 (below the ≥24px hit-box floor); the QA-07 hit-box rule covered `#guide a` only. Not present on live oracle pages (guide not rendered).

### GREEN (keep)
- Deploy gate MATCH end-to-end; manifest `code.sha` = deployed = target; proxy byte-identical; `--oracle` live in the unit; oracle block `rules_version`/`generated_at`/`present_in` exposed per record.
- Oracle synthesis replaces the world layer per field with one value and honest per-field provenance (`oracle:*` source, winning layer + build); `client` layer used only for client-table lookups; `xp` honest "not synthesised in Oracle rules v1"; no alternatives in the reading path.
- Build pin and attribution live inside the closed `Where this came from` disclosure; QA-07 RED-07-1 (`.pin-note` visible) stays dead.
- Conflicts ledger: one row per (field, other layer) showing both values + chosen layer/builds, only inside the closed disclosure; "No conflicts recorded for this record in the Oracle ledger." on zero-conflict NPC/object records.
- Rewards from Oracle carry `(choice)` where the winning layer records a choice (quests 6, 9332); rewards list appears once; no invented `×1`; typed rewards/objectives nulls stay honest except the EG placeholder (RED-10-3).
- API↔page parity 87/87 across 13 records; API/OpenAPI endpoint serves the deployed schema; `test_oracle_wiring` + `test_openapi_contract` 42 tests OK.
- No-oracle fallback unchanged and honest on `:8141` (world-layer named factions/zones, guide present, no oracle block); fallback guide links ≥24px.
- 0 horizontal overflow at 1440/390, 12px font floor, 0 console errors, 0 sub-24px targets on oracle pages, 127px 390 header (carryover).

### WHITE (discarded / no ticket)
- **WHITE-1** — conflicts-ledger row renders raw JSON pairs + snake_case key (`reputation_rewards`, `[[72,25]]`); both values + layers are present, correct and inside the technical drawer — acceptable, though names would read better.
- **WHITE-2** — `/quests/9332` `Money reward: 7000` (bare copper count, no currency/unit).
- **WHITE-3** — `1 spawn points in …` plural grammar (carryover QA-07 WHITE-2).
- **WHITE-4** — attribution line says "other layers appear only in the conflicts ledger below" while the ledger row sits above the attribution row; the key `reputation_rewards` appears twice (provenance row + ledger row).
- **WHITE-5** — raw `races` mask / `side` / `classes` / `type` in the API fields are fine for the contract; only the presentation must resolve or drop them (per RED-10-2).

---

## Tickets (against `9f417de87c4b5341660d8831147f0bc5aa8a41c6ee28205d8f0249c9445a8c72`)

### RED-10-1 — raw referenced IDs return in the oracle reading path (QA-07 RED-07-2 regression)
> *"Who is faction 47? What is item 182? Which quest is 163? You knew Duskwood four lines up — why does the spawn line say zone 10 (name not resolved)?"*

- **Repro (live URL, 1440×900; same at 390):**
  - `/quests/5` `Reputation reward`: `faction 47: 6.25, faction 54: 6.25, faction 69: 6.25, faction 72: 25, faction 469: 6.25`; `Prerequisites`: `Quest 163 (all) (breadcrumb)`.
  - `/quests/6`: `Reputation reward: faction 72: 75`; `Objectives (typed): item 182 ×1`; `Prerequisites: Quest 18 (any)`.
  - `/quests/45`: `faction 72: 50`, `Quest 37 (any)`; `/quests/2`: `faction 67: 25, faction 68: 25, …`, `item 16305 ×1`, `Quest 6383 (any)`; `/quests/247`: `faction 67: 37.5 …`, `Quest 2/23/24`; `/quests/349`: `item 2799 ×10`, `Quest 348 (all)`; `/quests/16`: `item 159 ×1`; `/quests/8867`: `object 180771 ×8 · object 180772 ×2`, `faction 609: 50`, six `Quest 8870…8875 (all) (breadcrumb)`; `/quests/9332`: `item 23184 ×1`.
  - `/npcs/3`: `Spawns: 9 spawn points in zone 10 (name not resolved)`; `/objects/2739`: `1 spawn points in zone 141 (name not resolved)`.
  - Data exists to resolve all of it: client `Faction.Name_lang` (47 Ironforge, 54 Gnomeregan Exiles, 69 Darnassus, 72 Stormwind, 469 Alliance, 67 Horde, 68 Undercity, 76 Orgrimmar, 81 Thunder Bluff, 530 Darkspear Trolls, 609 Cenarion Circle); oracle `items`: 182 Garrick's Head, 159 Refreshing Spring Water, 16305 Sharptalon's Claw, 2799 Gorilla Fang, 23184 Flame of Darnassus; oracle `objects`: 180771 Firework Launcher, 180772 Cluster Launcher; oracle `quests`: 163 Raven Hill, 18 Brotherhood of Thieves, 348 Stranglethorn Fever, 8870–8875 The Lunar Festival, 2 Sharptalon's Claw, 23 Ursangous's Paw, 24 Shadumbra's Head, 6383 The Ashenvale Hunt, 37 Find the Lost Guards; zone names Duskwood/Teldrassil already resolved on the same page.
- **Expected (QA-07 RED-07-2 acceptance, card §4):** no raw IDs in the reading path — names resolved like the world-layer fix (`Ironforge (faction ID 47): 6.25`, `Sharptalon's Claw (item ID …)`, `Garrick's Head` linked, `Raven Hill` linked, `Duskwood (ID 10)`), raw values only in the drawer; raw relation-type word `(breadcrumb)` never shown.
- **Actual:** oracle pages render the raw pairs/IDs and raw `(breadcrumb)` token; the world-layer fallback on the same build renders the fixed named versions (`fallback_q5.html`: `Ironforge (faction ID 47): 6.25`; `fallback_n3.html`: `9 spawn points in Duskwood (ID 10)`).
- **Cause:** the QA-07 fix added `reputation_reward_named`, `source_item`, `required_source_items_named` and `spawns.zone_names` to the **world** path (`schema.py` + `server.py:2124,2145-2160,2291-2296`); `schema.oracle_quest` / `_oracle_npc_object` never populate them. `_quest_html` typed-objectives loop (`server.py:2066-2073`) interpolates `{kind} {target}` raw; prereq loop (`server.py:2083-2095`) prints `Quest {id}` + `({mode})` + `(breadcrumb)`; spawns (`server.py:2291-2296`) needs `zone_names` which `_oracle_spawns_summary` does not emit.
- **Evidence:** `details_rows.json` (all 13 records), `page_q{5,6,45,2,16,247,349,8867,9332}.html`, `page_n3.html`, `page_o2739.html`, `api_q*.json`/`api_n3.json`/`api_o2739.json`, `10_npcs_3_1440.png`, `10_quests_6_1440.png`, `10_quests_349_1440.png`, `fallback_q5.html`, `fallback_n3.html`.

### RED-10-2 — raw internal enum/mask rows added to the Details grid by the Oracle wiring
> *"`Races 4294967373`. `Side 1`. `Classes 0`. `Type 0`. Is that a WoW quest page or a debug dump?"*

- **Repro:** `/quests/5` (also 6, 45, 2, 16, 247, 349, 8867, 9332) at 1440×900: Details rows `Side: 1`, `Races: 4294967373`, `Classes: 0`, `Type: 0` (`/quests/2,247,9332`: `Races: 8589934770`, `Side: 2`; `/quests/349,8867`: `Races: 0`, `Side: 0`). `/objects/2739`: `Type: 3`; `/objects/38`: `Type: 2`.
- **Expected:** the reading path shows human labels (e.g. Side: Alliance/Horde, Races: Human/Night Elf/…, or omit the row) or keeps the raw enum only in the provenance drawer; none of these rows exist on the QA-07-fixed world-layer page.
- **Actual:** raw integer / 32-bit bitmask values (`4294967373`, `8589934770`) in the primary grid on every oracle quest page and raw type codes on object pages.
- **Cause:** oracle records put `side`, `races`, `classes`, `type` in `fields` (world path does not); `_quest_html` (`server.py:1960-1969`) and `_npc_object_html` (`server.py:2330`) render any present field with `scalar()` raw; `_oracle_races` (`schema.py:1442`) decodes to an int mask and the page prints it directly.
- **Evidence:** `details_rows.json`, `10_quests_349_1440.png`, `10_quests_6_1440.png`, `10_objects_2739_1440.png`, `10_quests_5_fallback_390.png` (fallback page has no Side/Races/Classes/Type rows).

### RED-10-3 — EG Link placeholder text is shown as the real quest Objective/Completion on `/quests/349`
> *"Objective: `temp text 02 - log`. Completion text: `temp text 02 - description`. That's the developer's test row, not a quest."*

- **Repro:** open `https://notthott.weedlun.me/quests/349` (1440×900): Details `Objective: temp text 02 - log`, `Completion text: temp text 02 - description`; provenance `objective_text oracle:quests.objective_text · layer world:eglink · build 1.60.1.71542 · status available`; API `fields.objective_text = "temp text 02 - log"`, `description = "temp text 02 - description"`.
- **Expected (ORACLE.md principle 5, card "no-oracle fallback … no fabricated values"):** placeholder/dump text is treated as a gap — page says `Objective: not available — …` (as the QA-07 world-layer page did: *"QuestieDB's Forever entry at commit 5a68449a has no objectives text…"*), never displays dump prose as a quest objective.
- **Actual:** the EG Link input's placeholder row (`quests.id=349`, `objective_text_src='world:eglink'`) is accepted as a present value and rendered as real quest text. Exactly 1 oracle quest carries `temp text` (queried read-only from the oracle DB).
- **Cause:** oracle rules v1 takes EG Link text whenever present (`objective_text` primary EG where present, ORACLE.md table) with no placeholder/dev-text rejection rule in `oracle.py`; `schema.oracle_quest` surfaces it as `available`.
- **Evidence:** `10_quests_349_1440.png`, `api_q349.json`, `details_rows.json`, `page_q349.html`; read-only oracle DB query `select id,title,objective_text,objective_text_src from quests where objective_text like 'temp%'` → `(349,'Stranglethorn Fever','temp text 02 - log','world:eglink')`.

### RED-10-4 — false provenance statement `build pin gap: 1.60.1.71542 vs 1.60.1.71542` on 802 oracle quests not in client QuestV2
> *"A gap between a build and itself. That's not provenance, that's noise."*

- **Repro:** `/quests/16` and `/quests/349` (1440×900), Details row `In this client export`: `Not listed in this client export's QuestV2 table. This quest is in the QuestieDB import but not in this client export's QuestV2 table (build pin gap: 1.60.1.71542 vs 1.60.1.71542).` API `provenance.in_client_questv2.reason` carries the same sentence (`schema.py:343-344`).
- **Expected:** if the client export truly lacks the quest, say so without a bogus gap — or compare real pins (`world target build` vs client build, e.g. `1.60.1.69893 vs 1.60.1.71542` as the fallback page prints).
- **Actual:** oracle mode sets the `world` block's `target_build = 1.60.1.71542` (client version), so `server.py:2165-2166` prints the same build on both sides. 802 of 6,362 oracle quests are not in client `QuestV2` (queried), so every one of them carries the false line.
- **Cause:** oracle `world` block (`schema.py:_oracle_blocks`) uses client version as `target_build`; `_quest_html` still builds the world-layer `build pin gap` sentence from `world.target_build` vs `rec.build.version` (`server.py:2161-2169`).
- **Evidence:** `page_q16.html`, `page_q349.html`, `api_q16.json`, `details_rows.json`, `fallback_q16.html` (fallback prints `1.60.1.69893 vs 1.60.1.71542`).

### RED-10-5 — live Oracle API records fail the published OpenAPI schema (`Provenance.layer` enum never updated)
- **Repro:** `curl -s https://notthott.weedlun.me/api/v1/quests/5 > q5.json`; validate with the deployed tests' `validate_schema(q5, "QuestRecord", openapi.json components)` (live `/api/v1/openapi.json` sha256 = deployed packaged file `74bb0d64…`): **18 validation errors** — all `provenance.<field>.layer: 'world:questie' / 'world:polestar' / 'world:eglink' / 'oracle' is not one of ['client', 'api', 'world', 'derived']`. Same on `/api/v1/quests/6` (18), `/api/v1/quests/349` (18), `/api/v1/npcs/3` (7), `/api/v1/objects/2739` (5).
- **Expected:** every response validates against the schema served at `/api/v1/openapi.json`; either the `Provenance.layer` enum gains the Oracle layer values (`world:questie`, `world:polestar`, `world:eglink`, `oracle`) or the record uses the documented enum and the sub-layer lives in `source`.
- **Actual:** `toolkit/openapi.yaml:895` still reads `enum: [client, api, world, derived]`; oracle commit added `OracleBlock`/`OracleConflictEntry` and page wiring but not the enum; `tests/test_oracle_wiring.py` never calls `validate_schema`, so the 42-test run stays green.
- **Cause:** contract drift between `schema._oracle_prov` (`schema.py:1391-1407`, writes `world:<layer>` / `oracle`) and `toolkit/openapi.yaml:889-895`.
- **Evidence:** `api_q5.json`, `api_q6.json`, `api_q349.json`, `api_n3.json`, `api_o2739.json`, `live_openapi.json`; validation output captured in run log (`18/18/18/7/5` errors); `openapi.yaml:895`.

### YELLOW-10-1 — manifest `layers` disagrees with record `layers` and omits the Oracle layer
- **Repro:** `curl -s https://notthott.weedlun.me/api/v1/manifest` → `layers: {client: available, api: available, world: available, derived: available}` (no `oracle`); `curl -s https://notthott.weedlun.me/api/v1/quests/5` → `layers: {client: available, api: not_wired, world: available, derived: available, oracle: available}`. Manifest has no oracle pin/rules version block.
- **Cause:** `manifest.build_manifest(..., api_available=True)` hard-coded at `server.py:3635`; `manifest.py:144-149` has no `oracle` key.
- **Suggested fix:** pass `api_available=False`/derive from live state; add `oracle` layer + oracle `{rules_version, generated_at}` pin to manifest when `--oracle` is on; add a contract test that manifest layers agree with a record's layers.
- **Evidence:** `manifest.json`, `api_q5.json`.

### YELLOW-10-2 — oracle mode drops Guide & checklist, related/start-item rows, and the rewards caveat
- **Repro:** `/quests/5` (all 9 oracle quest pages) has no `Guide & checklist` section, no `Related quests` / `Start items` / `Related quest items` rows, and the `Rewards` row on `/quests/6`/`8867`/`9332` has no layer caveat; the fallback page for the same quest (`:8141/quests/5`) renders the guide, `Related quests Leads to: Raven Hill`, `Start items`, and the QA-07 caveat *"Reward items are typed links derived from QuestieDB (world:questie quest_rewards), not from the client export."*
- **Cause:** `server.py:3830-3834` passes `guide=None` when `rec.get("oracle")`; oracle records do not carry `related_quests` / `linked_items` / `start_items` / `related_quest_items` (ORACLE-BUILD-V1 "Not materialised in v1 tables (rules rows reserved, follow-up)"), and oracle `rewards` provenance carries no `caveat`.
- **Suggested fix:** state explicitly in the oracle contract/docs whether the guide/relations are deferred to a follow-up (they are player-visible losses today), and render the layer caveat on oracle rewards from provenance (e.g. "from world:polestar, not the client export").
- **Evidence:** `page_q5.html`, `page_q6.html` vs `fallback_q5.html`, `fallback_q6.html`; `server.py:3832`.

### YELLOW-10-3 — Oracle build collapses present-empty lists to NULL (empty ≠ missing)
- **Repro:** fallback (world v2) `/api/v1/quests/5` → `fields.rewards = []`, provenance `rewards: available`, `gaps: []`, page `Rewards: none recorded in the world layer`; oracle `/api/v1/quests/5` → `fields.rewards = null`, `provenance.rewards = not_available (rewards_not_recorded)`, page `Rewards: not available — No layer records reward items for this quest in the Oracle synthesis.` Same for quests 2, 45, 349 (and `reputation_rewards`/`typed_objectives` where empty).
- **Cause:** `oracle.py:620-623` `choose("item_rewards", [(LAYER_POLESTAR, p_rew if p_rew else MISSING), (LAYER_QUESTIE, q_rew if q_rew else MISSING)])` (same `else MISSING` pattern for rep/typed objectives) collapses an empty list to missing; ORACLE.md principle 3 says "an honest empty stays empty, a missing value stays missing (empty vs missing semantics preserved — never collapse them)".
- **Suggested fix:** treat a per-quest present row with zero reward rows as the empty list (distinct from no row at all), or record an explicit rule change in ORACLE.md; the page wording should not claim "No layer records reward items" when the v2 world layer records an empty list.
- **Evidence:** `fallback_api_q{5,2,45,349}.json` vs `api_q{5,2,45,349}.json`; `fallback_q5.html` vs `page_q5.html`; oracle DB `quests.item_rewards IS NULL` for quests 5/45.

### YELLOW-10-4 — negative-zone quests claim `client AreaTable` provenance; the name comes from `QuestSort`
- **Repro:** `/quests/8867`: `Zone: Lunar Festival (ID -366) — name from the client AreaTable (the world layer records only the ID)`; `/quests/9332`: `Zone: Midsummer (ID -369) — name from the client AreaTable`. API `fields.zone_name_source = "client:AreaTable.AreaName_lang"`, provenance `zone_name· source oracle:quests.zone_name · layer client`. Fallback `/quests/8867` correctly says *"name from the client QuestSort"* and API `zone_name_source = "client:QuestSort.SortName_lang"`.
- **Cause:** oracle DB stores `zone_name_src = 'client'` for both positive and negative zones; `schema.oracle_quest` turns every client-sourced zone name into `"client:AreaTable.AreaName_lang"` (no `QuestSort` branch); `server.py:_zone_value_html` only prints QuestSort when that string is present. 983 oracle quests have negative zones.
- **Suggested fix:** carry `client:QuestSort.SortName_lang` vs `client:AreaTable.AreaName_lang` in the oracle row (`_zone_name`, oracle.py:404-410 knows which table it looked up) and map it in `schema.oracle_quest`.
- **Evidence:** `page_q8867.html`, `page_q9332.html`, `api_q8867.json`, `fallback_q8867` output; oracle DB `select id,zone,zone_name,zone_name_src from quests where id in (8867,9332)` → `(8867,-366,'Lunar Festival','client')`, `(9332,-369,'Midsummer','client')`.

### YELLOW-10-5 — no-oracle fallback `Clear checklist` button is 19px tall (<24px hit-box floor)
- **Repro:** local fallback instance of the deployed code (`127.0.0.1:8141/quests/6`, no `--oracle`), 390×844: `#guide-clear` is `<button type="button" id="guide-clear">Clear checklist</button>` **91×19**; measured at 1440×900 the same height. All guide `<a>` links are ≥24px (QA-07 RED-07-4 fix intact).
- **Expected (card §4):** hit boxes ≥24px at both widths.
- **Actual:** the QA-07 fix added `#guide a { display:inline-flex; align-items:center; min-height:24px; padding:2px 4px }` — buttons in the guide are not covered. Not visible on the live oracle build because the guide section is not rendered there.
- **Cause:** `server.py` guide CSS (`#guide a`) lacks a `#guide button` rule.
- **Evidence:** fallback browser probe `{guide:true, smallN:1, small:[{t:"Clear checklist",w:91,h:19}]}`; `fallback_q6.html`; `fallback_q5.html`.

---

## Verdict line

**Sign-off: WITHHELD / REFUSED — the Oracle synthesis itself is wired correctly (one value per field, honest per-field `oracle:*` provenance, losing layers only in the closed ledger drawer, no-oracle fallback intact, API↔page parity 87/87), but five REDs stand against `9f417de87c4b5341660d8831147f0bc5aa8a41c6ee28205d8f0249c9445a8c72`:**

1. **raw referenced IDs are back in the oracle reading path** — QA-07 RED-07-2 regression (`faction 47: 6.25`, `item 182 ×1`, `Quest 163 (all) (breadcrumb)`, `zone 10 (name not resolved)`);
2. **raw internal enum/mask rows added to every oracle page** (`Side 1`, `Races 4294967373`, `Classes 0`, `Type 0`; object `Type 3`);
3. **EG Link placeholder text displayed as real quest text** on `/quests/349` (`Objective: temp text 02 - log`, `Completion text: temp text 02 - description`);
4. **false provenance sentence** `build pin gap: 1.60.1.71542 vs 1.60.1.71542` on 802 oracle quests absent from client QuestV2 (quests 16, 349 in scope);
5. **live oracle API fails its published OpenAPI schema** (`Provenance.layer` enum rejects `world:questie` / `world:polestar` / `world:eglink` / `oracle`; 18 errors on `/api/v1/quests/5`).

What is solid and must not be disturbed while fixing: the deploy-SHA gate (MATCH, manifest code.sha == deployed == target, proxy byte-identical), Oracle synthesis replacing the world layer with one value per field and honest winning-layer provenance (no client-export tier on synthesised values), the conflict ledger appearing once inside the closed `Where this came from` disclosure with both values + layers, `.pin-note` staying hidden (QA-07 RED-07-1), zero alternatives in the reading path, honest nulls where no layer has a value, no-oracle fallback unchanged and honest, API↔page parity 87/87, 0 overflow / 12px floor / 0 console errors / 0 sub-24px targets on oracle pages at 1440 and 390, and the 42-test oracle-wiring + contract run. YELLOWs recorded (manifest layers, guide/relations dropped, empty-vs-missing collapse, QuestSort provenance, fallback 19px button), not blocking.
