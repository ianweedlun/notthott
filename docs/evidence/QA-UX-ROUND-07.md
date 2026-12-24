# QA ROUND 07 — typed world-layer wiring on quest/NPC/object pages + API (grandma re-attack, via the proxy)

```
QA ROUND 07 — live typed world-layer wiring (quests 5/45/6/2/16/247/349/8867/9332, NPCs 3/1, objects 2739/38, API)
deployed_sha   eab145e70bc378e73420ed1a740646f05199b4e8f9f79d23f72cd8fd71d10ea7        (deploy.commit)
target_sha     eab145e70bc378e73420ed1a740646f05199b4e8f9f79d23f72cd8fd71d10ea7        (card t_7b064947 / PR #26)
manifest_code  - (not exposed yet — PR #27 `7b49244` is on origin/main but not deployed; check-sha reads "-")
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

- **Round:** 07 (first pass on the v2 world-layer wiring build `eab145e`; carries QA-06's open RED-06-1 forward)
- **Date:** 2026-12-22, ~17:10–17:45 EST
- **Reviewer:** adversarial UX probe, skill `notthott-qa` + `adversarial-ux-test`; **same persona as rounds 03–06**
- **Persona:** **June Hensley, 71**, retired school secretary. WhatsApp, phone calls, newspaper crossword. No shortcuts, no bookmarks, no devtools, no patience. Give-up line: *"if I can't figure it out in 10 seconds I'm going back to my notebook."*
- **Core task:** "look up the quest *Jitters' Growling Gut*, *Bounty on Garrick Padfoot* and *Discover Rolf's Fate* by name — what does it pay, what do I have to do — and the NPC *Flesh Eater* / the object *Chest of the Black Feather*."
- **Target under test:** systemd `notthott-serve.service` on `:8123` (PID 1374431, ExecStart `--db wowf-1.60.1.71542.sqlite --world-db world-questie-5a68449a377a-v2.sqlite`, no `--polestar-db` / `--eglink-db` / `--icons-dir`) and its public single-origin front `https://notthott.weedlun.me/` (openresty). Deploy worktree `/home/ian/notthott-serve/deploy` at `eab145e` (clean).
- **Data provenance (from `/api/v1/manifest`, `/api/v1/quests/5`, build drawer):** client export `1.60.1.71542`, build key `8974db196b2e67b4609f41ce1a88f552`, enUS, hotfix `applied` `dbcache_sha256 5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`, exported `2026-12-22T01:34:11Z`, tool `forever-db v0.2.0`; world layer QuestieDB Forever, target build `1.60.1.69893`, source commit `5a68449a377a079b5266ded5ce8bcc132586de17`, retrieved `2026-12-22T19:22:47Z`.
- **Method:** real Chromium via CDP at 1440×900 and 390×844, real mouse click on the header `Details` drawer, computed-style + DOM geometry probes, console error/rejection hooks on every reload, `curl` byte comparison origin vs proxy, live JSON validation against `toolkit/openapi.yaml`, direct read-only calls of the deployed `schema.quest()` against the v1 and v2 DBs, and the deployed worktree's unittest suite. Artifacts: `/home/ian/qa-artifacts/notthott-round07/`.
- **Nothing of mine was committed except this report.**

---

## Gate check (first action)

**MATCH — `/home/ian/notthott-serve/check-sha.sh` exit 0.** Header pasted above. Cross-checks: `deploy.commit` = `eab145e70bc…10ea7`; `origin/main` was `eab145e` at round start; `/api/v1/manifest` has no `code` block (`manifest_code -`); live `/` 200. `:8125` icons server untouched (out of scope).

> **Note (mid-round main advance, not drift):** `origin/main` moved to `7b49244` (PR #27 "Expose deployed code SHA") after the gate was taken; the deployed pin stayed `eab145ea…` and the card target is PR #26 `eab145e` (deploy == target). A bare `check-sha.sh` now defaults to origin/main and reports `live <backend>` vs `7b49244` — that is PR #27's landing pending its own ops deploy, not a drift of this round. All findings are against deployed `eab145e70bc…10ea7`.

| Gate item | Verdict | Evidence |
|---|---|---|
| Deploy pin == card target | PASS | `check-sha.sh` header above |
| `:8123` serves the ported dark shell | PASS | `body` bg `rgb(13,14,17)`, sticky nav + omnibar, `details` disclosure on every record page |
| Proxy byte-identical to origin | PASS | sha256 equal for `/quests/5` (`f86f50d2…`), `/quests/6` (`53689a76…`), `/quests/45` (`cb12dc9c…`) — 42,480 / 43,090 / 42,626 B |
| Relative URLs only | PASS | 0 absolute `href`/`src` on all 8 probed pages (`absUrls: []`) |
| 11px font floor | PASS | min computed font 12px at 1440 and 390 (was 11 in QA-06) |
| No horizontal overflow | PASS | `clientW == scrollW` on all 8 pages × 2 widths (1425/1425, 375/375), 0 overflow elements |
| Console clean | PASS | 0 `error` / `unhandledrejection` on `/quests/{5,6,2,16}`, `/npcs/{3,1}`, `/objects/{2739,38}` |
| Single "Where this came from" | PASS | exactly 1 `<details>` + 1 summary text on every probed page; 0 stray hint text |
| **≥24px link hit boxes** | **FAIL** | Details-grid links are 27.3px tall (`.fv a` min-height 24), but the live **Guide & checklist** inline links are **17px tall**: `Show on map` 98×17, `A Threat Within` 109×17, `Brotherhood of Thieves` 166×17, `Deputy Willem` 103×17 (both widths) → RED-07-4 |

---

## Scope 1 — quest pages (5 / 45 / 6 / 2 / 16 / 247 / 349 / 8867 / 9332)

| Check | Verdict | Evidence |
|---|---|---|
| Typed rewards list with item names (v2) | **GREEN** | `/quests/6` Details `Rewards`: Layered Tunic, Ensign Cloak, Tapered Pants (all link `/items/<id>`); API `rewards = [{id,name}×3]`; provenance `layer=world source=world:questie quest_rewards build=1.60.1.69893 status=available` |
| "not in client export / QuestieDB-derived" caveat on rewards | **GREEN** | Rendered under Details Rewards: *"Reward items are typed links derived from QuestieDB (world:questie quest_rewards), not from the client export."*; also present in API `provenance.rewards.caveat` (quest 5/6/45) — but **absent** from the Guide's repeated Rewards list → RED-07-3 |
| Present-empty rewards (no zero-as-empty) | **GREEN** | `/quests/5` & `/quests/45`: `Rewards: none recorded in the world layer`; API `rewards: []`, `status: available`, `gaps: []`, **no `rewards_not_in_export`**; `/quests/16` has 1 real reward (Shiny Red Apple) |
| Reputation reward | **RED** | `/quests/5`: `Reputation reward: faction 47: 6.25, faction 54: 6.25, faction 69: 6.25, faction 72: 25, faction 469: 6.25`; `/quests/6`: `faction 72: 75`; Guide repeats `Reputation with faction 72: +75`. Names exist in the loaded client DB. → RED-07-2 |
| Structured objectives lines | **GREEN** | `/quests/5` Objective = `Speak with Chef Grual.` from `objectives_text_lines` (API `["Speak with Chef Grual."]`); `/quests/6`, `/quests/45` likewise; provenance `world:questie quests.objectives_text_lines · layer world · build 1.60.1.69893` |
| Null-objective quests stay honest (3 of 648 spot-checked) | **GREEN** | `/quests/16`, `/quests/247`, `/quests/349`: Objective = `not available — QuestieDB's Forever entry at commit 5a68449a has no objectives text, even after the v2 corrections applied in this import.`; API `objective_text_missing` gap kept on 16/247/349; stored `'[]'` (58 quests, quest 349) reported as null lines, not `[]` |
| Related / start items typed with names | **GREEN** | `/quests/2`: `Start items: Sharptalon's Claw` (link `/items/16305`); `/quests/9332`: `Start items: Flame of Darnassus`; `/quests/8867`: `Related quest items: Small Red Rocket … Red Rocket Cluster` (6 named). API `start_items` / `related_quest_items` with `ItemRef` objects |
| Source / required-source items | **RED** | `/quests/2`: `Source item: Item 16305`; `/quests/28`: `Required source items: Item 15877`; `/quests/8867`: `Item 21557 Item 21558 Item 21559 Item 21571 Item 21574 Item 21576` — raw IDs although the names exist (Sharptalon's Claw, Shrine Bauble, Small Red Rocket…). → RED-07-2 |
| No raw IDs anywhere in the reading path | **RED** | Raw numeric IDs found: reputation faction IDs, `Item <id>` links, spawn zone numbers, guide `zone page for zone 9`. Zone row `Duskwood (ID 10) — name from the client AreaTable …` is the accepted explained pattern (see WHITE-1). → RED-07-2 |
| No duplicated / contradictory rewards | **RED** | `/quests/6`: `Linked items` lists the same 3 items with the now-false caveat *"the import does not distinguish them"*, immediately above `Rewards` listing the same 3 items, and the Guide lists them a **third** time as `Layered Tunic ×1 …` (invented ×1, no caveat). → RED-07-3 |

---

## Scope 2 — NPC / object pages

| Check | Verdict | Evidence |
|---|---|---|
| Spawn count + source label | **GREEN / YELLOW** | `/npcs/3`: `Spawns: 9 spawn points in zone 10`; `/objects/2739`: `1 spawn points in zone 141`. Disclosure: `spawns | derived: world:questie npcs.spawns JSON (point_count and zones only; no coordinates exposed) · layer derived · build — · status available` — right source text, **build lost (`—`)** and the row prints a raw zone ID while the Zone row 4 lines above resolves the name (Duskwood / Teldrassil). → YELLOW-07-3 (zone ID raw part → RED-07-2) |
| Missing spawns says so (no zero-as-empty) | **GREEN** | `/npcs/1`: `Spawns: not available — The QuestieDB entry records no spawn points.`; `/objects/38`: same; API `spawns: null`, `missing: ["spawns"]`, gap `spawns_missing`, `status: not_available` |
| No raw IDs (reading path) | **RED** | `in zone 10` / `in zone 141` raw zone IDs in the Spawns row; `Zone not recorded (ID 0)` is explained → RED-07-2 |
| Live guide section on quest pages | **RED** | See Scope 1 / RED-07-3 + RED-07-4 |

---

## Scope 3 — API + contract + v1/v2 compat

| Check | Verdict | Evidence |
|---|---|---|
| `/api/v1/quests/5` has new typed fields + provenance | **GREEN** | `fields`: `rewards` ([] present-empty), `related_quest_items`, `start_items`, `objectives_text_lines`, `reputation_reward` (5 pairs), `source_item_id` (null), `required_source_items` (null); `provenance` entry per field with `layer`, `source`, `build`, `status`, `caveat`; `gaps: []` |
| `/api/v1/quests/6` typed rewards + no rewards gap | **GREEN** | `rewards: [{60 Layered Tunic},{3070 Ensign Cloak},{6076 Tapered Pants}]`, `reputation_reward: [[72,75]]`, `gaps: ["linked_items_untyped"]` only; `/api/v1/quests/16` `objective_text_missing` kept, rewards present |
| Contract matches `openapi.yaml` (fields, nullability) | **GREEN** | Live JSON validated with the worktree's `validate_schema` against `QuestRecord` (quests 5, 6, 45, 2, 8867), `NpcRecord` (npc 3), `ObjectRecord` (object 2739): all **OK**. `openapi.yaml` documents `rewards` `anyOf[array ItemRef, null]`, `objectives_text_lines` `[array, null]`, `reputation_reward` `[array, null]`, `source_item_id` `[integer, null]`, `required_source_items` `[array, null]`; generated `openapi.json` in sync (contract tests green) |
| v1/v2 compat | **GREEN** | Deployed `schema.quest()` on the **v1** DB: field set has **no** v2 keys, `rewards=None`, `gaps=["rewards_not_in_export"]`, `rewards` provenance `not_available / rewards_not_in_export`. On v2: fields added, `rewards=[]`, `gaps=[]`, provenance `available`. Deployed worktree test run: `tests.test_quest_slice tests.test_openapi_contract` → **Ran 61 tests OK**, incl. existing v1 C1–C9 tests and `QuestV2Tests` (typed rewards, empty-lines→null, present-empty, client-only, start items, OpenAPI validation, HTML rows+caveat) |
| Choice rewards | N/A (honest) | v2 has **no** choice-reward table/column (`quest_rewards(item_id, quest_id)` only; importer maps `questRewards` flat); no page/API field models choice. Card says "choice where present" — nothing present. See WHITE-4 |
| `manifest` layers block | **YELLOW** | `/api/v1/manifest` says `layers.world = "not_wired"` (hard-coded in `manifest.py:86`) while `/api/v1/quests/5` says `layers.world = "available"` and the site serves world-layer data → YELLOW-07-1 |

---

## Scope 4 — QA-06 carry-forward (open RED / YELLOWs)

| Item | Status | Evidence |
|---|---|---|
| **RED-06-1 `.pin-note` build banner in the reading path** | **NOT DEAD → RED-07-1** | Moved from the top of `.wrap-detail` to a footer `<div class="record-provenance">` **after** `<details>`; still `visible: true`, `inClosedDetails: false`, `inAnyDetails: false` on `/quests/5,6,2,16`, `/npcs/3,1`, `/objects/2739,38` at 1440 and 390 (top 1522/1734 @1440; 2154/2510 @390). QA-06's stated acceptance ("absent from the body or inside a non-open `<details>`") is still not met |
| QA-06 YELLOW-6 duplicated "Where this came from" on item/spell | **DEAD** | `/items/19019`: 1 summary, 0 hint text; `/spells/21992`: 1 summary, 0 hint text |
| QA-06 YELLOW-2 390 sticky header | **IMPROVED / YELLOW-07-4** | home 92px; record pages **127px** (was 180 at QA-06), still sticky and heavy |
| QA-06 WHITE-3 raw zone ID in the grid | Extended | zone row now carries the resolved name + ID + source note; accepted (WHITE-1) |

---

## Scope 5 — Grandma's rant (in character)

> **June Hensley, reading her quest page**
>
> Well, the potion man's quest finally tells me what I get. Three pieces of clothing — Layered Tunic, Ensign Cloak, Tapered Pants — and they're clickable now, and there's a little note under them saying where they came from and that it's not from the game files. That's more honest than my son-in-law. And when there's nothing — the jelly-belly quest — it just says "none recorded in the world layer" instead of leaving me staring at a blank. Good.
>
> **But dear, it tells me the same three things three times.** First under "Linked items" there's a note saying the computer *can't tell* rewards from other items — and then the very next line, "Rewards", lists the same three things like it *can* tell. Then further down under "Guide & checklist" it lists them **again**, each with a "×1", and I don't know where that "1" came from because nobody said there was a quantity. In the Details table it's `faction 47: 6.25, faction 54: 6.25, faction 69: 6.25` — am I supposed to know who 47 is? The note under "Given by" says Jitters, and the zone says Duskwood, so the computer knows names when it feels like it. "Item 16305" and "Item 15877" same thing — just the number. On Flesh Eater it says "9 spawn points in zone 10", though four lines up it already told me that's Duskwood.
>
> And that yellow build lecture is still sitting there at the bottom of the page, out in plain sight. You said you'd put it in the flap. Now the links in the new "Guide & checklist" bit are tiny little words — hard to tap on my phone, though the ones in the table are fine.

---

## Scope 6 — Pragmatism filter

### RED (4)
- **RED-07-1** — `.pin-note` build banner still visible in the default reading path on all quest/NPC/object pages (QA-06 RED-06-1 not dead; relocated to the footer after the disclosure instead of hidden inside it).
- **RED-07-2** — raw numeric IDs in the reading path on the new world-layer rows: reputation faction IDs (`faction 47: 6.25 …`, quests 5/6/45/2/16/247/28/8867), `Source item: Item 16305` (2, 9332), `Required source items: Item 15877 …` (28, 8867), neutral spawn zone (`in zone 10` / `in zone 141`), and the guide's `faction 72: +75` / `zone page for zone 9`. Names exist in the loaded DBs (Faction.Name_lang, world items).
- **RED-07-3** — rewards shown up to 3× and self-contradicting on v2: `Linked items` caveat *"the import does not distinguish them"* (false on v2) directly above typed `Rewards`; Guide `Rewards` repeats the same items with an invented `×1` (v2 `quest_rewards` has no quantity) and no QuestieDB caveat / no world build in `guide.rewards` provenance.
- **RED-07-4** — layout gate: `≥24px` link hit boxes broken in the live Guide & checklist section (inline links 17px tall at 1440 and 390: `Show on map` 98×17, chain/giver links 103–166×17).

### YELLOW (4)
- **YELLOW-07-1** — `/api/v1/manifest` `layers.world = "not_wired"` contradicts `/api/v1/quests/5` `layers.world = "available"` and the live world data (`manifest.py:86` hard-coded). Also `manifest_code` is `-` (PR #27 not in this sha — expected, traced here).
- **YELLOW-07-2** — related-quests label map misses `breadcrumb`: `/quests/8867` shows `Related quest: The Lunar Festival` **6×** (6 different quest IDs 8870–8875 with identical titles); `/quests/349` shows `Parent quest: Stranglethorn Fever` (same title as the page).
- **YELLOW-07-3** — spawns provenance loses the world build: `derived: world:questie npcs.spawns JSON … · layer derived · build —` although the underlying data is world layer build 1.60.1.69893.
- **YELLOW-07-4** — 390px sticky header still 127px on record pages (improved from 180 in QA-06).

### GREEN (keep)
- Typed rewards on v2 with names, links, layer provenance and the QuestieDB-derived caveat; present-empty rewards honest with **no** `rewards_not_in_export` gap; `rewards_not_in_export` preserved on the v1 DB.
- `objectives_text_lines` rendered as the Objective when present; the 648 null-objective quests still say `objective_text_missing` honestly with provenance (16/247/349 verified; stored `'[]'` → null).
- `start_items` / `related_quest_items` resolved to named `/items/<id>` links (quests 2, 9332, 8867).
- API v2 fields + per-field provenance validate against `openapi.yaml`; contract tests + v1 C1–C9 + synthetic v2 tests green (61 tests); v1 DB behaviour verified directly.
- Proxy byte-identical to origin for `/quests/5`, `/quests/6`, `/quests/45`; relative URLs only; 0 overflow; 12px min font; 0 console errors; single "Where this came from" on all record types.
- QA-06 YELLOW-6 (duplicated "Where this came from" on item/spell) is dead; 390 header trimmed 180→127.

### WHITE (discarded / no ticket)
- **WHITE-1** — `Zone: Duskwood (ID 10) — name from the client AreaTable (the world layer records only the ID)` — name + explained ID is the accepted provenance pattern (QA-06 WHITE-3 extended).
- **WHITE-2** — `1 spawn points in zone 141` plural grammar (carry-over from QA-06 WHITE-2).
- **WHITE-3** — Guide `Show on map` plumbing parenthetical "(zone page for zone N; map art is not available yet — the zone page lists its quests)" and blank line under the `Guide & checklist` heading.
- **WHITE-4** — No choice-reward data exists in v2 (`quest_rewards` has no choice marker; `openapi` models a flat list); the guide's `Choice of:` branch is dead data-free. Not a defect of this card; worth a data/Oracle note if "pick one" rewards matter.
- **WHITE-5** — `manifest_code -`: expected until PR #27 lands (recorded for the SHA gate).

---

## Tickets (against `eab145e70bc378e73420ed1a740646f05199b4e8f9f79d23f72cd8fd71d10ea7`)

### RED-07-1 — `.pin-note` build banner is still visible in the default reading path (all quest/NPC/object pages, both widths)
> *"You said you'd put the build lecture in the flap. It's still sitting out in the open — now at the bottom instead of the top."*

- **Repro:** open `https://notthott.weedlun.me/quests/6` at 1440×900 (also `/quests/5,45,2,16`, `/npcs/3,1`, `/objects/2739,38`, both widths). Scroll to the bottom: `<div class="record-provenance"><p class="pin-note">World layer: QuestieDB Forever targets build 1.60.1.69893; this client export is build 1.60.1.71542 …</p></div>` sits **after** `<details><summary>Where this came from</summary>`.
- **Expected (QA-06 RED-06-1 acceptance):** `.pin-note` absent from the body or inside a non-open `<details>` — provenance/build info behind the "Where this came from" disclosure or the header Details drawer.
- **Actual:** visible in flow, not inside any `<details>`: DOM probe `pin.visible=true`, `inClosedDetails=false`, `inAnyDetails=false` on all 8 pages; `top` 1522/1734 @1440, 2154/2510 @390; served HTML `.pin-note` at byte 34749 vs `<details>` at 30845.
- **Cause:** `_quest_html` / `_npc_object_html` build `pin_footer = f'<div class="record-provenance">{pin_html}</div>'` and emit `{pin_footer}` after `{details}` (`toolkit/notthott/server.py:1812,2037` and the body templates).
- **Suggested fix:** render `pin_note` inside the existing `<details>` (append a row/to the provenance table) or in the header Details drawer; add a render test asserting no `.pin-note` outside a closed `<details>` on quest/NPC/object pages.
- **Evidence:** `07_quests_6_1440.png`, `07_quests_6_390_full.png`, `07_quests_5_1440/390.png`, `07_quests_2_1440/390.png`, `07_quests_16_1440/390.png`, `07_npcs_3_1440/390.png`, `07_objects_2739_1440/390.png`; `layout_probe.json` / `layout_probe2.json` (`pin.visible`, `pin.inClosedDetails`, `pin.top`); `proxy_quests_6.html`.

### RED-07-2 — raw numeric IDs in the reading path on the new world-layer rows (factions, source/required items, spawn zone, guide)
> *"Who is faction 47? What is Item 15877? You know the zone is Duskwood — why does the spawn line say zone 10?"*

- **Repro (all via `https://notthott.weedlun.me`, both widths; text is in the Details grid unless noted):**
  - `/quests/5` — `Reputation reward`: `faction 47: 6.25, faction 54: 6.25, faction 69: 6.25, faction 72: 25, faction 469: 6.25`
  - `/quests/6` — `Reputation reward: faction 72: 75`; Guide: `Reputation with faction 72: +75`
  - `/quests/45` — `faction 72: 50`; `/quests/2` — `faction 67/68/76/81/530`; `/quests/247`, `/quests/8867`, `/quests/28` same pattern
  - `/quests/2` — `Source item: Item 16305`; `/quests/9332` — `Source item: Item 23184` (item names exist and are already linked elsewhere on the same page: `Sharptalon's Claw`, `Flame of Darnassus`)
  - `/quests/28` — `Required source items: Item 15877` (world item name `Shrine Bauble`); `/quests/8867` — `Item 21557 Item 21558 Item 21559 Item 21571 Item 21574 Item 21576` (names `Small Red Rocket …` are on the same page in `Related quest items`)
  - `/npcs/3` — `Spawns: 9 spawn points in zone 10`; `/objects/2739` — `1 spawn points in zone 141` (Zone row 4 lines above already resolves `Duskwood (ID 10)` / `Teldrassil (ID 141)`)
  - Guide `Show on map (zone page for zone 9; …)`
  - Data availability for the fix: client `Faction.Name_lang` has 47=Ironforge, 54=Gnomeregan Exiles, 69=Darnassus, 72=Stormwind, 469=Alliance, 67=Horde, 68=Undercity, 76=Orgrimmar, 81=Thunder Bluff, 530=Darkspear Trolls, 609=Cenarion Circle; world `items.name` resolves all listed item IDs.
- **Expected (card §1):** no raw IDs anywhere in the reading path — names resolved like zone names already are, with the raw ID kept inside "Where this came from" (or explicit `faction 47 (name not resolved)` when no name exists).
- **Actual:** bare numeric IDs in the primary grid and guide.
- **Cause:** `_quest_html` renders `faction {pair[0]}: {pair[1]}`, `Item {source_item_id}`, `Item {iid}` (`server.py:1945-1975`); `spawns_value` formats `zone {z}` (`server.py:2087-2096`); `quest_guide.py:721` renders `Reputation with faction {id}`; `_quest_group_html` already resolves item/NPC names, so the resolver exists.
- **Evidence:** served text in `proxy_quests_{5,6,45,2,28,8867,9332}.html`, `proxy_npcs_3.html`, `proxy_objects_2739.html`; screenshots `07_quests_2_1440.png`, `07_quests_6_1440.png`, `07_npcs_3_1440.png`; API fields `reputation_reward` raw pairs, `source_item_id`, `required_source_items` (contract may stay raw; presentation must resolve).

### RED-07-3 — rewards appear up to 3× and contradict each other on v2 (false "does not distinguish" caveat; invented ×1 in guide; missing caveat)
> *"It tells me three times and the first time says it can't tell rewards apart, right before telling me which ones are rewards. And where did the '×1' come from?"*

- **Repro:** `/quests/6` (also `/quests/16`, `/quests/2`, `/quests/9332`), 1440×900, one viewport around `Linked items`:
  1. Details `Linked items`: Layered Tunic / Ensign Cloak / Tapered Pants + *"QuestieDB links items to quests as rewards, related items, or starting items; the import does not distinguish them."*
  2. Details `Rewards` (immediately below): the same 3 items + *"Reward items are typed links derived from QuestieDB (world:questie quest_rewards), not from the client export."*
  3. Guide & checklist `Rewards` (further down): `Layered Tunic ×1`, `Ensign Cloak ×1`, `Tapered Pants ×1` — no caveat, no links, and the `×1` is not in v2 (`quest_rewards` columns are `item_id, quest_id` only; `quest_guide.py:392` hard-codes `"count": 1`); drawer row `guide.rewards` reads `layer world:questie · build —` with no caveat.
- **Expected:** one home for the typed reward list on the reading path with its layer + QuestieDB caveat. On v2 the untyped `linked_items` union should be reworded or hidden (the caveat "the import does not distinguish them" is now false) or clearly shown as a legacy/union view; no invented quantity (`×1`) where the layer records none; guide rewards either defer to the Details row or carry the caveat and build.
- **Actual:** three lists, a self-contradicting caveat, an invented quantity, a caveat-less guide reward block.
- **Cause:** `server.py` still emits `linked_items` unconditionally (v1 contract keeps the field, presentation need not repeat it beside `rewards`); `quest_guide.py:386-399,713-731` synthesises rewards from v2 with `count: 1` and renders them without caveat/link/build.
- **Evidence:** `07_quests_6_1440.png` (Linked items + Rewards in one screen), full innerText capture, `proxy_quests_6.html`; guide provenance extraction in `proxy_quests_6.html` (`guide.rewards | guide rewards (see module precedence) · layer world:questie · build —`).

### RED-07-4 — Guide & checklist inline links are 17px tall (below the ≥24px hit-box floor) at 1440 and 390
> *"The links in the new guide bit are tiny — I have to aim like a dart."*

- **Repro:** open `/quests/6` (also 5, 16, 2) at 1440×900 and 390×844; measure every visible `a`: `Show on map` 98×17, `A Threat Within` 109×17, `Brotherhood of Thieves` 166×17, `Deputy Willem` 103×17 (×2). Identical at both widths. Failure count per page: quest 5 → 3, quest 6 → 5, quest 2 → 4, quest 16 → 3 (NPC/object pages 0).
- **Expected (card §4):** every link ≥24px hit box at both widths (the Details-grid links meet this — `.fv a` is `inline-flex; min-height: 24px; padding: 2px 4px` → 27.3px; the `.t` JSON link 49×29).
- **Actual:** guide links are default `display: inline`, `min-height: 0`, no padding → 17px line box.
- **Cause:** the guide CSS (`toolkit/notthott/quest_guide.py` / its injected style) has no `a` padding/min-height rule; only `server.py` `.fv a` does.
- **Suggested fix:** apply the same hit-box rule to guide links (e.g. `#guide a, .guide a { display:inline-flex; align-items:center; min-height:24px; padding:2px 4px; }`), and add an audit assertion to the layout probe for guide anchors.
- **Evidence:** `layout_probe.json` / `layout_probe2.json` (`smallTargets`, `smallN`); `07_quests_6_1440.png` (partial), `07_quests_6_390_full.png`.

### YELLOW-07-1 — `/api/v1/manifest` reports `layers.world = "not_wired"` while the site serves the world layer
- **Repro:** `curl -s https://notthott.weedlun.me/api/v1/manifest` → `"layers": {"client":"available","api":"not_wired","world":"not_wired","derived":"available"}`; `curl -s https://notthott.weedlun.me/api/v1/quests/5` → `"layers": {..., "world":"available"}` and world-layer rows on `/quests/5`.
- **Cause:** hard-coded constant `toolkit/notthott/manifest.py:86`; manifest doesn't know about `--world-db`.
- **Suggested fix:** derive `world` (and `api`) from the live layer availability at request time, or at minimum stop claiming `not_wired`. Add a contract test that manifest layers agree with a record's `layers`.
- **Evidence:** `/home/ian/qa-artifacts/notthott-round07/manifest.json`, `api_quests_5.json`.

### YELLOW-07-2 — `breadcrumb` relation type is unmapped → six identical "Related quest: The Lunar Festival" rows
- **Repro:** `/quests/8867` Details `Related quests` lists `Related quest: The Lunar Festival` 6 times (API `related_quests`: `breadcrumb` → IDs 8870–8875, all titled "The Lunar Festival"), then `Next in chain: Valadar Starsong`. `/quests/349`: `Parent quest: Stranglethorn Fever` (page title "Stranglethorn Fever" — different quest ID 348, same title).
- **Cause:** `_QUEST_RELATION_LABELS` in `server.py` has no `breadcrumb` entry → falls back to `"Related quest"`.
- **Suggested fix:** add a label for `breadcrumb` (e.g. "Leads to") and, when several relations share a title, include the quest ID/level or collapse visually; test the relation-type map has a label for every `relation_type` in the DB.
- **Evidence:** API `api_quests_8867.json`, `api_quests_349.json`; HTML `proxy_quests_8867.html`, `proxy_quests_349.html`.

### YELLOW-07-3 — spawns provenance drops the world build (`build —`)
- **Repro:** open `/npcs/3` → Where this came from: `spawns | derived: world:questie npcs.spawns JSON (point_count and zones only; no coordinates exposed) · layer derived · build — · status available`; API `provenance.spawns.build = null` while `world.target_build = 1.60.1.69893`. Same on `/objects/2739`.
- **Suggested fix:** carry `target_build` on the derived spawns provenance (the underlying rows are world-layer rows at 1.60.1.69893), or split `layer=world` / `derived` consistently with `zone_kind`.
- **Evidence:** `proxy_npcs_3.html` prov block, `api_npcs_3.json`.

### YELLOW-07-4 — 390px sticky header still 127px on record pages
- **Repro:** 390×844: `/` nav 92px; `/quests/6`, `/npcs/3`, `/items/19019` sticky header **127px** (logo row + omnibar row + nav row + Details row). Improved from 180px (QA-06), still 15% of viewport while scrolling.
- **Evidence:** `07_quests_6_390_full.png`; header heights printed in browser probe (`navH 92 / 127 / 127 / 127`).

---

## Verdict line

**Sign-off: WITHHELD / REFUSED — the v2 wiring itself is functionally sound, but four REDs stand against `eab145e`:**

1. QA-06's **RED-06-1** is not dead — `.pin-note` is still visible in the default reading path (moved to the footer, not hidden in the disclosure);
2. **raw numeric IDs** (`faction 47: 6.25`, `Item 16305`, `Item 15877`, `in zone 10`, guide `faction 72` / `zone 9`) are in the reading path, contradicting "no raw IDs anywhere";
3. **rewards are triplicated and self-contradicting** on v2 (false `linked_items` caveat directly above typed `Rewards`; guide repeats with invented `×1` and no caveat);
4. guide links are **17px tall** (below the 24px hit-box floor) at both widths.

What is solid and should not be touched while fixing: typed rewards + provenance + caveat in Details/API, present-empty rewards with no gap, `objectives_text_lines` + honest `objective_text_missing` on the 648 nulls, typed `start_items` / `related_quest_items` with names, openapi contract match, v1-unchanged behaviour (61 tests green), byte-identical proxy, single "Where this came from" on all record types, 0 overflow / 12px floor / 0 console errors at both widths. YELLOWs (manifest `layers.world`, `breadcrumb` label, spawns build, 127px 390 header) recorded, not blocking.
