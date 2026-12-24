# QA-UX-ROUND-06 — Grandma re-attack on QA-05 REDs (deployed 5b2d878, via the proxy)

- **Round:** 06 (re-attack / sign-off pass on the three QA-05 REDs; server pages only, no sketches)
- **Date:** 2026-12-22, ~14:00–14:08 EST
- **Reviewer:** adversarial UX probe, skill `adversarial-ux-test`; **same persona as rounds 03/04/05**
- **Persona:** **June Hensley, 71**, retired school secretary. WhatsApp, phone calls, newspaper crossword. No shortcuts, no bookmarks, no devtools, no patience. Give-up line: *"if I can't figure it out in 10 seconds I'm going back to my notebook."*
- **Core task 1 (item):** "look up Thunderfury by name and tell me what the page says about it."
- **Core task 2 (quest/NPC/object by name):** "look up the quest *Jitters' Growling Gut* (and *Discover Rolf's Fate*) by name — level, giver, objectives — and the NPC *Jitters* / the object *Chest of the Black Feather*."
- **Target under test:** built-in server `:8123` (PID 450508, `--world-db` active, **no `--icons-dir`**, deploy.commit `5b2d878eb0cbd7e6…` from `/home/ian/notthott-serve`) and its public single-origin front `https://notthott.weedlun.me/` (openresty). Server code at repo HEAD (`git diff 5b2d878..HEAD -- toolkit/` empty).
- **Build under test:** 1.60.1.71542, enUS, hotfixes applied, exported 2026-12-22T01:34:11Z; world layer QuestieDB Forever (pin 1.60.1.69893).
- **Method:** real Chromium via CDP at 1440×900 and 390×844 (`mobile=False`, viewport re-applied after every navigation), per-key `Input.dispatchKeyEvent` typing (`keyDown`+`char`+`keyUp`), real Enter, real mouse clicks at `elementFromPoint`-proven coordinates, computed-style + DOM geometry, console-error hooks, `curl` byte comparison of origin vs proxy. All screenshots and probe JSON live in `/home/ian/qa-artifacts/notthott-round06/`.
- **Nothing of mine was committed except this report.**

---

## Gate check (first step)

**PASS.**

| Gate item | Verdict | Evidence |
|---|---|---|
| `:8123` serves the ported dark shell | PASS | `/` 200, 34,437 B; `<h1 class="hero-h">Don’t search. <em>Ask.</em></h1>`, `form.omni` pill omnibar, sticky nav, dark tokens (`--bg #0d0e11`, `color-scheme: dark`), footer disclaimer; 13 ms |
| Proxy byte-identical to origin | PASS | `/`, `/quests/5`, `/npcs/288`, `/objects/2739`, `/search?q=thunderfury` — identical sha256 on both hosts (34,437 / 37,136 / 36,174 / 35,689 / 36,720 B); proxy 17–72 ms |
| Search-first hero | PASS | hero copy + live omnibar + example chips on `/`; typing `jitters` → 5-row dropdown (`06_01`, `06_03`) |
| Footer disclaimer on every page | PASS | NAME-CLEARANCE text present on `/` and all walked pages (`06_01`, `06_04`, `06_07`) |
| 5-kind search | PASS | search tabs render All/Items/Spells/Quests/NPCs/Objects; API returns `path` per kind |
| Relative URLs / no LAN host or port | PASS | 0 absolute `href`/`src`, 0 `10.0.1.*`/`127.0.0.1`/`:8123`/`:8125` in served HTML (home, search, quest, item); all resources same-origin |

---

## Verdict table — every QA-05 RED and the touched YELLOWs, my own probes

| Item | Verdict | One-line evidence | Evidence |
|---|---|---|---|
| **RED-1 omnibar kind routing** | **DEAD** | Dropdown for `jitters`: `ITEM Jitters' Completed Journal #2560 → /items/2560`, `QUEST Jitters' Growling Gut #5 → /quests/5`, `QUEST Return to Jitters #240 → /quests/240`, `NPC Jitters #288 → /npcs/288` (no `/items/<id>` for non-items). Real clicks land: `/quests/5` = h1 "Jitters' Growling Gut", crumb "Quests›Jitters' Growling Gut"; `/quests/240` = "Return to Jitters"; `/npcs/288` = h1 "Jitters"; **no "No item record"** on any. Object: `/search?q=chest` → 4 object rows incl. `OBJECT Chest of the Black Feather #2739`, real click → `/objects/2739` h1 "Chest of the Black Feather". API `path` == dropdown `href` for **all five kinds** (`chest`: 8/8 rows: items 5655/6721/7247/7729, spell 6648, quest 614, npc 12375, object 2739) | `06_03`, `06_04`, `06_06`, `06_07`, `dropdown_jitters.json`, `dropdown_chest_vs_api.json`, `red1_landings.json` |
| **RED-3 re-search** | **DEAD** | On `/search?q=thunderfury` (1440): real click in omnibar → `selectionStart 0, selectionEnd 11` (select-all); typed `robes` → value **`robes`** (not `thunderfuryrobes`); real Enter → `/search?q=robes`, "20 of 94", no "No matches". Same at 390 (click → 0/11, typed value `robes`, Enter → `/search?q=robes`). Clear `×` (28×28) → value `""`, `location.pathname+search` = `/search` (no `?q`), `document.activeElement === input` (refocused) | `06_08`, `06_09`, `06_10` |
| **RED-2 record skeleton** | **ONE SUB-ITEM REMAINS RED → RED-06-1**; the rest is DEAD | Fixed on all five (`/quests/5`, `/quests/45`, `/npcs/288`, `/npcs/12375`, `/objects/2739`, 1440+390): breadcrumb `Quests › <name>` / `NPCs › <name>` / `Objects › <name>`; h1 = name only ("Jitters' Growling Gut", not "Quest 5 — …"); first line plain-language with **no raw zone ID** ("Level 20 quest — given by Jitters, finished by Chef Grual.", "Jitters is a level 25 NPC.", "Chest of the Black Feather is an object."); `.source-chip` count 0 in default view (layer info only inside closed "Where this came from"); **0** targets under 24×24 at 1440 and 390 (Jitters/Chef Grual/Dusky Crab Cakes/Raven Hill all ≥33px tall); min font **11px**; 390: `clientW 375 == scrollW 375`, 0 overflow elements; "Search" link gone (single `JSON` link 49×29 remains ≥24px). **BUT the amber build banner (`.pin-note` "World layer: QuestieDB Forever targets build 1.60.1.69893; this client export is build 1.60.1.71542 …") is still visible in the default reading path on all five pages, above the `Details` heading, NOT inside any `<details>` (DOM: `.pin-note` in `.wrap-detail`, before `<h2>Details</h2>`, `closest('details') == null`; `pinInDetails: false` at 1440 and 390)** | `06_d_quests_5/45`, `06_d_npcs_288/12375`, `06_d_objects_2739` @1440+390, `red2_audit_1440.json`, `red2_audit_390.json` |
| YELLOW-1 — `/icons/` requests on results pages | **DEAD** | `serve` unit still has no `--icons-dir`; results pages now issue **ZERO** `/icons/` requests and render **0** `<img>`: `ICON_PREFIX = ''`, no `/icons/` string in served HTML of `/`, `/search?q=robes`, `/search?q=chest`, `/quests/5`, `/items/19019`; browser `imgCount 0`, `iconRes []` on robes/thunderfury/chest/jitters; console errors **0** across 10 walked pages | `06_12`, `06_13`, console sweep |
| YELLOW-3 — `<title>`s | **FIXED** | Served HTML: `/` = "Notthott — ask the Forever reference" (no duplicated brand); `/quests/5` = "Jitters' Growling Gut — Notthott"; `/quests/45` = "Discover Rolf's Fate — Notthott"; `/npcs/288` = "Jitters — Notthott"; `/npcs/12375` = "Chestnut Mare — Notthott"; `/objects/2739` = "Chest of the Black Feather — Notthott"; `/items/19019` = "Thunderfury, Blessed Blade of the Windseeker — Notthott"; `/spells/21992` = "Thunderfury — Notthott" (the 🐴 in browser DOM is the harness prefix, not in bytes) | served HTML |
| YELLOW-4 — per-kind tab totals vs "N results" | **FIXED** | `robes`: "94 results" = tabs `All 20 of 94 · Items 13 of 87 · Spells 2 of 2 · Quests 5 of 5 · NPCs 0 of 0 · Objects 0 of 0` — per-kind totals sum 87+2+5=94 ✓, shown sum 13+2+5=20 ✓. `chest`: 426 = 217+86+4+4+115, shown 20 = 4×5 ✓. `thunderfury`: 8 = 3+4+1 ✓. `jitters`: 4 = 1+2+1 ✓ | `06_12`, `06_13`, browser probe |
| YELLOW-6 — duplicated "Where this came from" on item/spell | **REMAINS YELLOW (unchanged)** | `/items/19019`: 2 text hits — hint line "Where this came from — select any row to see its source." above the grid **plus** `<details><summary>Where this came from</summary>` below. `/spells/21992`: 3 text hits — same hint, plus **two** `<details>` both summarised "Where this came from" (one inside the template-variables panel, one main provenance table). Quest/NPC/object pages have only the single `<details>` | `06_14`, served HTML grep |
| YELLOW-2 — 390px sticky header height | **PARTIAL → REMAINS YELLOW** | home `/` at 390: nav 139px (was 180 on every page in QA-05); every other page (`/search`, `/quests/5`, `/npcs/288`, `/objects/2739`, `/items/19019`, `/spells/21992`): **180px** (sticky, 21% of the 844px viewport; logo row + omnibar row + nav-links row + Details row). No overlap; still heavy while scrolling | `header390.json`, `06_02`, `06_d_quests_5_390` |

### RED-2 sub-item matrix (the must-prove-DEAD list, exactly as filed)

| Sub-item | `/quests/5` | `/quests/45` | `/npcs/288` | `/npcs/12375` | `/objects/2739` |
|---|---|---|---|---|---|
| Breadcrumb `Kind › <name>` | ✓ Quests | ✓ Quests | ✓ NPCs | ✓ NPCs | ✓ Objects |
| h1 = name only (no ID prefix) | ✓ | ✓ | ✓ | ✓ | ✓ |
| First line plain-language, no raw zone ID | ✓ Level 20 quest — given by Jitters, finished by Chef Grual. | ✓ Level 10 quest — given by A half-eaten body, finished by Rolf's corpse. | ✓ Jitters is a level 25 NPC. | ✓ Chestnut Mare is a level 1 NPC. | ✓ Chest of the Black Feather is an object. |
| Build banner out of reading path (Details) | **✗ visible in flow** | **✗ visible in flow** | **✗ visible in flow** | **✗ visible in flow** | **✗ visible in flow** |
| Layer chips behind "Where this came from" | ✓ 0 chips / 1 closed details | ✓ | ✓ | ✓ | ✓ |
| Inline links ≥24px hit box (1440 + 390) | ✓ under24: [] | ✓ [] | ✓ [] | ✓ [] | ✓ [] |
| 11px floor | ✓ 11 | ✓ 11 | ✓ 11 | ✓ 11 | ✓ 11 |
| 390 clean (scrollW == clientW = 375, 0 overflow) | ✓ | ✓ | ✓ | ✓ | ✓ |
| No "Search · JSON" clutter | ✓ Search gone, single JSON 49×29 | ✓ | ✓ | ✓ | ✓ |

**Rewards (expected, not a failure):** the v2 typed rewards are not wired yet (separate card `t_253fb08a`). `/quests/5` shows `Rewards: not available — Rewards are not available: the client export has no per-quest reward rows, and the QuestieDB import does not distinguish reward items from related or starting items.` — honest absence, **noted as expected**, not counted against sign-off.

**Console / JS errors:** 0 (`error`, `unhandledrejection`) across `/`, `/search?q=robes`, `/search?q=jitters`, `/quests/5`, `/quests/45`, `/npcs/288`, `/npcs/12375`, `/objects/2739`, `/items/19019`, `/spells/21992`.

---

## Step 3 — the rant (in character, phone in her lap)

> **June Hensley, looking again after the "fixes"**
>
> Well. The list in the big box finally makes sense. I typed "jitters" and there they were — the quest, the other quest, and the man himself, each on its own line, and when I tapped "Jitters' Growling Gut" it opened a page called **Jitters' Growling Gut**, with "Quests › Jitters' Growling Gut" above it and "Level 20 quest — given by Jitters, finished by Chef Grual." underneath. No "number five", no "zone ten", no "Search · JSON" nonsense at the bottom. The links are big enough for my thumb now, the text doesn't run off the phone, and there's a little × in the search box, thank heavens — I tapped the box, typed "robes" like a normal person and it *replaced* the word instead of making "thunderfuryrobes" and telling me "No matches". That alone was worth the wait.
>
> **But that yellow box is still sitting there.** The one that says "World layer … build 1.60.1.69893 … this client export is build 1.60.1.71542 … IDs are not adjusted across the gap." Right under the badge, bold as brass, before I've even got to the table. I don't know what a build is, dear. You put the "Where this came from" flap at the bottom — put the build lecture in there with the rest of the plumbing. And the icons are gone now, so every row has a little grey `?` box; at least it's not making little red errors in the corner, and they tell me the icon folder isn't on this machine yet. Fine. And the top bar still eats a fifth of my phone screen — though on the front page you've squeezed it down a bit, so that's something. The "Where this came from" line still shows up twice on the sword and the spell — once as a sentence above the table and once as the flap below. Pick one, loves.

---

## Step 4 — Pragmatism filter

### DEAD (verified fixed this round)
- **RED-1 (omnibar kind routing)** — dead across five kinds, dropdown + results-page rows + API `path` all agree; real clicks land on the correct record.
- **RED-3 (re-search appends / no clear ×)** — dead at 1440 and 390; select-on-click, typing replaces, clear × empties field + drops `?q` + refocuses.
- **RED-2, all sub-items except the build banner** — breadcrumb, clean h1, plain-language first line without zone ID, layer chips behind disclosure, ≥24px inline links, 11px floor, 390 no-overflow, "Search · JSON" row gone (only a 49×29 `JSON` link remains).
- **YELLOW-1 `/icons/` 404 storm** — zero `/icons/` requests, zero `<img>`, zero console errors.
- **YELLOW-3 titles** — name-based on every record page and home.
- **YELLOW-4 count reconciliation** — "N results" = sum of per-kind totals; "All X of N" = sum of shown rows.

### REMAINING — RED (1)
- **RED-06-1 — Build/world-layer banner (`.pin-note`) still in the default reading path on all five quest/NPC/object record pages.**

### REMAINING — YELLOW (2)
- **YELLOW-6 (unchanged)** — duplicated "Where this came from" on item (hint + flap) and spell (hint + two flaps with the same label).
- **YELLOW-2 (partly improved)** — 390 sticky header: 139px on home, still 180px on search/item/spell/quest/NPC/object pages.

### WHITE (no ticket)
- **WHITE-1** — `JSON` link still sits under the "Where this came from" flap (49×29, meets target floor, alone now without "Search"); unobtrusive, probed and allowed.
- **WHITE-2** — Object Details row reads "1 spawn points in zone 141" (plural grammar on count 1; zone raw ID inside the grid is the agreed disclosure pattern).
- **WHITE-3** — Quest Details row shows raw zone ID `10 — Zone names are not resolved in this release; the zone is shown as its raw ID.` inside the grid; that is exactly where the fix asked it to live.
- **WHITE-4** — Quest Rewards row is an honest `not available` note (v2 typed rewards card `t_253fb08a` not wired — expected).
- **WHITE-5** — "I want the old plain page back like my notebook." Discarded.

### GREEN
- **GREEN-1 (already shipped this round)** — per-kind totals on the tabs ("Items 13 of 87 · Spells 2 of 2 …") reconcile the headline count at a glance; keep it.

---

## Step 5 — Ticket

### RED-06-1 — Quest / NPC / object pages still print the world-layer build banner in the reading path (all five pages, both viewports)
> *"That yellow box about builds is still sitting right under the name. Put it in the 'Where this came from' flap with the rest of the plumbing."*

- **What:** the QA-05 RED-2 fix landed the record skeleton (crumb, h1, plain first line, disclosure, target sizes, font floor, 390 layout, Search link removal) but left `<p class="pin-note">World layer: QuestieDB Forever targets build 1.60.1.69893; this client export is build 1.60.1.71542 — same 1.60.1 line, different build. IDs are not adjusted across the gap.</p>` in flow at the top of the body — after the AVAILABLE badge and before `<h2>Details</h2>` — on `/quests/5`, `/quests/45`, `/npcs/288`, `/npcs/12375`, `/objects/2739`. Verified in DOM: `.pin-note` is inside `.wrap-detail`, is visible (`top 234` @1440, `top 349–372` @390), and `closest('details') === null`; the only `<details>` on each page is the closed "Where this came from" flap further below.
- **Expected:** provenance/build banner hidden behind the closed "Where this came from" disclosure (or the header Details drawer), not in the default reading path — as the item/spell pages do with their build/provenance blocks.
- **Actual:** an amber warning box sits between the availability badge and the Details table on every quest/NPC/object page, before the user reaches the data they came for.
- **Evidence:** `06_d_quests_5_1440.png`, `06_d_quests_5_390.png`, `06_d_quests_45_1440/390.png`, `06_d_npcs_288_1440/390.png`, `06_d_npcs_12375_1440/390.png`, `06_d_objects_2739_1440/390.png`; `red2_audit_1440.json` / `red2_audit_390.json` (`pin.visible: true`, `pin.inClosedDetails: false`); served HTML: `.pin-note` at byte 25414 precedes `<h2>Details</h2>` at 25611 and `<details>` at 27134.
- **Fix:** move the `.pin-note` paragraph inside the existing "Where this came from" `<details>` (above its provenance table) or into the header Details/build drawer; keep `.firstline`/badge/Details table as the default path. Add a render assertion that `.pin-note` is either absent from the body or inside a non-open `<details>` on the five record routes.
- **Check that would have caught it:** a per-record-type smoke test asserting no visible `.pin-note` in the default view (and no layer chips) for quest/NPC/object pages at 1440 and 390 — the current port check only verified the skeleton exists, not that provenance moved out of flow.

---

## Verdict line

**Sign-off: WITHHELD — one narrow RED stands.** QA-05's RED-1 (kind routing) and RED-3 (re-search/clear) are **DEAD**; RED-2 is **dead except for the build banner**, which is still painted in the default reading path on all five quest/NPC/object pages at 1440 and 390. Everything else on this round's list re-checked clean (gate PASS, `/icons/` request count 0, name-based titles, reconciling tab totals, ≥24px links, 11px floor, 390 no-overflow, 0 console errors). Move `.pin-note` behind the "Where this came from" disclosure and the next pass can sign off; the two YELLOWs (duplicated "Where this came from" on item/spell; 180px sticky header on non-home pages at 390) remain recorded, not blocking.
