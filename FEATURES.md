# FEATURES.md — Feature roadmap brief: what to build to beat foreverdb.net from an honest base

Status: research brief only (no code, no schema/OpenAPI/eval changes, `PLAN.md` and `PAGES.md` not edited).
Date: 2026-12-22 (team clock: 2026-12-22 18:31 UTC; all "seen" dates below are that day).
Measured corrections: 2026-12-23 — §2.1/§2.3/§4/§5A/§5D/§5E rows reconciled against `docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §6–§8 (each edit cites the report section); competitor teardown observations remain 2026-12-22 snapshots.
Task: `t_4d21c9c8` ("what else can you dream up for this project?" + owner directive: beat foreverdb.net).
Complements `PAGES.md` (page-type census): this file is **feature-level** — jobs, tools, answers and data layers, not page types.

**Claim labels used throughout**

- **V** = verified by us today (URL/page fetched or local SQL/count/command run on 2026-12-22; source named inline).
- **I** = inference from verified facts (reasoning stated; not directly measured).
- **S** = speculation / 3-year idea / unverified product hypothesis.

---

## 0. Answer in one paragraph

ForeverDB is not a thin Wowhead clone; it is a broad, actively rebuilt Forever reference with maps, quest guides and
checklists, dungeons with bosses/levels/entrances/loot, vendors/trainers/reputation/travel, gear/BiS, a sim, logs,
armory, LFG/guild tools, a build changelog and a paid API (**V**, §2.1). Wowhead also now ships a **Forever** product
with per-record "Changes" badges, not only Classic (**V**, §2.2). So we do not win by copying their breadth first.
We win where they are structurally weak or closed: **provenance-first / visible layer conflicts**, **deterministic Ask
answers WITH graphics**, an **open, reproducible, export-pinned Diff** (they have diffs, but theirs are closed,
curated and not a public dataset — see §2.5), **open AGPL self-host + free JSON API/OpenAPI/embeds** (their API is paid
from $5.99/mo and watermarked; their embeds are free), and **one-origin vanilla SSR, 390px, no accounts/ads/tracking**.
The measured demand floor is still items/spells only (116 eval rows, QA rounds item-only), so every feature below is a
**demand prior** until eval rows or QA tasks prove it. Recommended next six (ordered): (1) **maps v0 on zone pages**,
(2) **visible layered world** (`world:polestar` + conflict panels), (3) **Ask-with-graphics `area` intent**,
(4) **quest guide + checklist v1**, (5) **Open Diff v0 + data releases**, (6) **free API + embeddable tooltips**.
Full parity matrix, menu, not-copy list and smallest first cards are in §4–§6.

---

## 1. Method, anchors, demand-evidence rules

### 1.1 Anchors

- Live build: WoW: Forever **1.60.1.71542** (enUS, hotfixes applied; live `/api/v1/manifest` seen 2026-12-22:
  `build_key 8974db196b2e67b4609f41ce1a88f552`, 172,532 hotfix entries, `hotfix.status=applied`).
- World layer: QuestieDB `5a68449a377a079b5266ded5ce8bcc132586de17`, target build 1.60.1.69893; **v2** private DB
  `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite` (measured: 4,244 quests / 10,119 NPCs / 6,645
  objects / 14,889 items / 6,447 quest relations).
- Client export: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (1,165 tables per `PAGES.md` §2.1; read-only SQL
  counts run today for every "held" number below).
- Current surface on main/live (seen today): items, spells, quests, NPCs, objects; `/api/v1/search`, `/api/v1/ask`,
  `/api/v1/manifest`; ask intents `item.fact`, `spell.fact`, `compare.items`, `compare.spells`, `rank.items` + miss
  recovery; `openapi.yaml` has 9 paths; `/corrections` + `/admin/corrections` page; `/api/v1/zones/12` and
  `/openapi.yaml` return 404 today. Maps+graphics brief card `t_bdde2d30`, map art/projection card `t_00336dc1`,
  world:polestar import `t_888fc35f`, world v2 wiring `t_253fb08a` (gated).
- Pending stage-2 sources named by the card: EG Link `t_8c949926` (in flight, no report on disk at write time),
  Polestar `forever-db` `t_36ea6598` (**done**; `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`), WoWDBDefs `t_bf9ea66d`,
  cjber data `t_419e7b04`, ForeverDB merged `t_d80e08b5`, Forge `t_bc14deda`; plus cascette-rs `t_69dfe8f9`,
  guidance/SPF `t_730fafaf`, build watcher `t_aeda4c65`.

### 1.2 What we actually inspected

- **Competitors** (all seen 2026-12-22, UTC): foreverdb.net — home, `/about`, `/verify`, `/changes`, `/sitemap.xml`,
  `/sitemap-pages.xml`, `/items`, `/spells`, `/sets`, `/quests`, `/quests/redridge-mountains`, `/item/19019-…`,
  `/set/201`, `/dungeons`, `/dungeon/36-deadmines`, `/maps`, `/maps/1433-redridge-mountains`, `/pets`, `/trainers`,
  `/vendors`, `/reputation`, `/legacy`, `/gear`, `/travel`, `/datamine`, `/changelog`, `/embed`, `/armory`, `/logs`,
  `/lfg`, `/guild-tools`, `/developers`, `/help/api-limits-and-billing`, `/corrections`, `/finds`, plus a status sweep
  of 53 feature paths (all HTTP 200). Wowhead — `/classic`, `/classic/items`, `/classic/spells`, `/classic/quests`,
  `/classic/npcs`, `/classic/zones`, `/classic/talent-calc`, `/classic/guides`, and the newly found `/forever`,
  `/forever/items`, `/forever/spells`, `/forever/quests`, `/forever/zones`, `/forever/talent-calc`. OpenMap — repo
  README at `github.com/openmap-world/openmap` (raw `main`). Polestar — `polestar.guide/docs/players/what-it-is`,
  `/docs/players/features`, `/guides`, and repo docs from `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`.
- **Our data** (read-only SQL on the two private DBs; counts only, no world-layer values quoted): core tables, joins,
  spawn JSON, set spells, dungeon/group-finder fields, spell effect tables, item stat pairs, map tables. Reports cited:
  `PAGES.md`, `docs/evidence/TOOLS-LANDSCAPE.md`, `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`, `docs/evidence/WORLD-LAYER-SPIKE-V2.md`,
  `toolkit/validation/UPGRADE-DIFF-02-PTR.md`, `toolkit/openapi.yaml`, `PLAN.md` §15–16.
- External text was treated as data, not instructions. Competitor marketing/help pages are treated as claims; every
  feature verdict below rests on a page we fetched or a status we saw.

### 1.3 Demand evidence rules (feature-level, adapted from `PAGES.md` §6)

A feature enters the roadmap only when **all four** hold:

1. **A real user job.** Stated as a question/task a player has ("what can I do at 24 in Redridge?", "where is X?",
   "what changed this build?"), not a table name.
2. **Honest data backing.** Real IDs; core fields carry per-field provenance; every unavailable field renders the
   existing empty-vs-missing states; layer conflicts are shown, not silently resolved. If it needs a guessed name,
   a synthesised bonus, an unlabelled Classic fallback or invented drop rate, it fails.
3. **Demand evidence.** Either **measured** (ask-eval rows, QA persona task, miss suggestions) or **an explicit owner
   priority + category norm** — and when it is only category norm/competitor parity, the brief says so. Competitor
   breadth is a **demand prior**, never our traffic.
4. **A smallest checkable slice.** Acceptance criteria a stranger can test (status code, exact count, visible label,
   390px / no-JS behaviour). Any switch in an answer path is **eval-first**: add rows, never loosen existing
   expectations (`notthott` skill; `docs/evidence/ASK-ENGINE-SPIKE-SPEC.md`).

**Measured demand floor (V, `PAGES.md` §4.1):** the 116 ask-eval rows are **all items or spells** —
`ask-eval-02` 93 rows (`item.fact` 56, `spell.fact` 20, `compare.items` 16, `compare.spells` 1), `ask-eval-03` 9 miss
rows, `ask-eval-04` 14 rows (`rank.items` 7, `compare.spells` 6, `compare.items` 1). QA rounds 01–04 are item-first
persona tasks; QA-05 checked the ported pages/five-kind search, not a new non-item persona task. No eval row or QA
task yet asks about zones, sets, dungeons, vendors, travel, diffs or maps.

**No traffic telemetry exists to fall back on (V):** `server.py` logs path + status only and deliberately suppresses
query strings; `/api/v1/ask` is stateless with no click telemetry. A privacy-safe aggregate zero-result miss counter is
an **open owner decision** (`PAGES.md` §7 #7). Until it exists, "notice missed demand" relies on eval rows, QA tasks
and bounded ask NOT_FOUND suggestions.

**Consequence for this document:** every new feature below is labelled with its demand basis. "Parity" means
"No trouble: ForeverDB/Wowhead users expect it"; it does **not** mean "our users asked for it". Before a feature is
called **wanted**, it needs at least one eval row (answer/ask paths) or one QA persona task (page/tool paths).

### 1.4 Progress scorecard & cadence (owner ruling 2026-12-26, #262)

**Competitive definition (`DECISIONS-LOG.md` 2026-12-26):** lead on **trust** and **supported player journeys** for the
Forever audience and pinned build; reach **parity on the ForeverDB baseline** (§2.1, §4); **do not chase unsupported
breadth** (never ship breadth without honest, provenance-backed data).

**Operating loop:** live measure → rank by player impact → issue/card → implement → Amy review → merge/deploy → verify
exact SHA → remeasure.

**Non-binding telemetry notice:** the four scorecard measures below are **progress telemetry only**. They do **not**
create or alter release gates, verifier criteria, acceptance thresholds, or owner-risk decisions. Existing goals
(`GOAL.md`, §2.1, §4) govern; no numerical targets are invented here, and **§4 remains the sole parity tracker** (do not
create a second tracker).

| Measure | What it tracks (progress telemetry) | Governed by |
| --- | --- | --- |
| **Player questions** | Deterministic answer coverage for real Forever player questions (ask-eval rows + QA persona tasks) | `GOAL.md`, ask-eval suite, QA rounds |
| **Useful coverage** | Honest, provenance-backed data across supported player journeys (held-data & world-layer dispositions) | `/coverage`, `GOAL.md`, `PLAN.md` |
| **Trust** | Provenance integrity, honest empty-vs-missing & conflict visibility, exact-SHA deploy verification, zero open provenance REDs | `GOAL.md` trustworthy claim, QA rounds |
| **Shipped parity** | ForeverDB baseline bar surfaces that are live, QA-signed on the deployed SHA, and API-consistent | §2.1, **§4 (sole parity tracker)** |

**Evidence, eval, and cadence rules:**

- **Competitor comparisons:** every competitor claim or comparison requires a **URL + retrieval date**.
- **Eval discipline:** add eval expectations for new or refined journeys; **never loosen existing expectations**.
- **Refresh cadence:** refresh the scorecard after each feature batch reaches a deployed SHA (verified via `check-sha.sh`
  `MATCH`); **exclude docs-only changes** from the product benchmark cadence.

---

## 2. Competitor teardowns (all verified 2026-12-22 unless marked)

### 2.1 FOREVERDB (foreverdb.net) — the baseline bar, and where it is weak

**What it is (V):** an independent Forever database + tools site, rebuilt automatically per client build
(`/about`, `/verify`). Its own framing: items, spells, talents and armor sets read from the installed client with
hotfixes applied; Blizzard posts/news; Battle.net API since 2026-11-23 for armory/auctions; players' companion-addon
recordings labelled **Seen in Forever**; Classic Era (CMaNGOS classic-db 1.12.1) fallback labelled **Classic data** /
**Speculation: Classic data**; QuestieDB fill; AllTheThings cross-check; Shortest Path Forever timetables; drop counts
from Drop Tables/Blackthornes/EG Link/Everloot; ACHIEVED item stats. Own data published under **GPL-3.0** with an
attribution term ("Data from ForeverDB.net"); build scripts "available on request"; site is ad-supported.

**Teardown table — what it does, where the data comes from, our verdict**

| ForeverDB surface (seen 2026-12-22) | What it does (observed) | Data origin / labels (observed) | Our verdict |
| --- | --- | --- | --- |
| `/items` (V) | Item list, filters (class/slot/level/rarity/stat), "New in Forever"/"Changed from Classic" labels; page states 22,133 items (home says 24,294; `/developers` 24,294) | Client 1.60.1.71542, extracted 2026-12-19; labels New/Changed/Speculation; Classic fallback on sources | **exists (live)** — re-verified live on deployed `ff53bd4` (2026-12-28): `/items` 200 (32,104 results), `/items?level_min=10&level_max=20` 2,377 = `/api/v1/items` `total` 2377, `/items?quality=3&level_min=60` 200 (1,812 results in ~0.30s — the earlier multi-filter hang IS fixed) = API `total` 1812, and `/api/v1/items/2589` returns 30 sources of `sources_total` 759 with per-field provenance. Remaining baseline gaps: `New in Forever` / `Changed from Classic` badges on browse (0 occurrences on `/items`), `stat` filter (no stat form control; `?stat=crit` ignored at 32,104 on both HTML and API), OpenAPI-documented (`/api/v1/openapi.json`) `class` param bug on `/api/v1/items` (documented but ignored: `/api/v1/items?class=9` returns `total` 32,104 while HTML `/items?class=9` filters to 2,737), and QA sign-off on current deployed SHA pending. BiS weights (PARKED-RULING by owner) and community-layer drop breadth remain owner-scoped per §1.4. |
| `/spells` (V) | 32,248 spells, ranks, learn level, rendered tooltips; new/class spells | Client 71542, extracted 2026-12-19 | **exists (live)** — re-verified live on deployed `ff53bd4`: `/spells` 200 (`Showing 1–40 of 33,200 results`, filters `power` and `rank`), `/spells/116` 200 (`25 Mana · Rank 1 · Cast time: 1.5 sec`) with `/api/v1/spells/116` `power_cost` `"25 Mana"`, and `/spells/21992` 200 rendering `[value]` placeholders with raw template in provenance (2026-12-27 `SPELL-DESCRIPTION-DISPLAY` decision; `/api/v1/ask` `spell.fact` main is now token-free too with raw template in `trace` via #465). Remaining baseline gaps: learn level (`SpellLevels`) and class-spell filters/labels (`SpellClassOptions`, `new/class` badges) unshipped (SQL `statements` for `kind='spell'` holds 12 properties — 0 `level`/`class`/`effect` winners), computed effect tooltips still `[value]` (owner ruling 1A, 2026-12-28: compute unscaled base values from unambiguous SpellEffect rows — unshipped, row stays exists (live) until code lands and amy verifies >=30 spells vs SQL SpellEffect), no `/api/v1/spells` list endpoint (404; OpenAPI has `/api/v1/spells/{spellId}` only), and QA sign-off on current deployed SHA pending. |
| `/item-sets` + `/item-sets/{id}` (V; retargeted from `/sets` + `/set/{id}`) | 545 sets, pieces, set bonuses and "changed in Forever"; set 201 honestly says pieces' item data is not in the client yet | Client; labels new/changed | **exists (live)** — canonical routes live on deployed `ff53bd4` (`/sets` and `/set/{id}` are 404 on Notthott): `/item-sets` 200 (`Showing 1–50 of 545 results`), `/item-sets/201` 200 (8 members) with `/api/v1/item-sets/201` `icon_id` 132519, and `/item-sets/1577` 200 with `/api/v1/item-sets/1577` `icon_id` 132549. Remaining baseline gaps: `New in Forever` / changed-in-Forever badges unimplemented (0 `New in Forever` and 0 `Bonuses changed` occurrences on `/item-sets`), bonus text renders raw spell names rather than resolved bonus descriptions (coupled to L371 tooltip resolver; never substitute threshold for effect value), `/api/v1/item-sets` list endpoint 404, and QA sign-off on current deployed SHA pending (QA-77 passed item-set rows on `438c89a4` but was overall RED on unrelated `/zones/12` and not on current SHA). 304-set unnamed-member gap is parity-consistent on client-only sets (§1.4). |
| `/quests` + `/quests/{zone}` (V; Notthott zone quest lists live at `/quests?zone=` and `/zones/{id}` — `/quests/{zone}` route absent) | Zone quest guides, steps, Show on map, browser checklist, class/profession chains; 1,818 quests new in Forever; Redridge page: 44 quests, "seen in Forever 44", but "titles, objectives and givers are Classic data until a player sees the quest" | Client + addon recordings + CMaNGOS fallback + QuestieDB fill; every field labelled | **exists (live)** — re-verified live on deployed `ff53bd4`: `/quests` 200 (6,362 results), `/quests/5` 200 with `data-section="quest-steps"`, chain, checklist and per-step `Show on map` links (`/npcs/288#npc-locations`, `/npcs/272#npc-locations`); `/api/v1/quests/5` `fields.steps` (1 giver / 1 finisher — PR #459's 'steps 5 / chain 9' mistakenly counted dict keys) and `fields.chain` (`previous_total` 1 / `next_total` 1) plus `quest_rewards`; `/quests?zone=44` and `/api/v1/quests?zone=44` both 45 and `/zones/44` 45 checkboxes. Remaining baseline gaps: literal `/quests/{zone}` route absent (`/quests/redridge-mountains` 400, `/quests/zones/44` 404), 0 `New in Forever` / `Seen in Forever` labels on `/quests`, 932 quests without `objective_text` in PG winners (incl. 286 ours-only beyond QuestieDB nulls), no separate class/profession-chain guide surface, and QA sign-off on current deployed SHA pending. Editorial per-zone guide prose breadth is owner-scoped (§1.4). |
| `/dungeons` + `/dungeons/{id}` (V; retargeted from `/dungeon/{id}` — `/dungeon/{id}` 404 on Notthott) | Bosses, level range + group size ("Forever client: group finder"), entrance coords, loot with "seen in X of Y kills", clear-time median, attunement/prep kit; Deadmines 17–26, 5 players, 8 bosses | Client (levels/group/boss order/entrance), player logs (drops/clear times), Classic (trash/spawn spots) — labelled | **exists (live)** — live dungeon route is `/dungeons/{id}` (re-verified on deployed `ff53bd4`): `/dungeons` 200 (`Showing 1–48 of 48 results`), `/dungeons/36` 200 (level 17–26, max 5 players, entrance map), `/api/v1/dungeons/36` `min_level` 17 / `max_level_suggestion` 26 / `max_players` 5, `encounter_count` 8, `entrance` `ui_map` 1436 / x 0.382 / y 0.775 and `loot_sources_total` 25. Remaining baseline gaps: attunement/prep kit (0 hits on `/dungeons/36`, no held model), clear-time median not surfaced (held unwired in external `dstat` export for 29 dungeons — ingest/ownership decision, not absent), 'seen in X of Y kills' drop denominators unheld, interior floor maps and community loot breadth (23/48 dungeons have 0 loot rows per Fry audit) open, slug URLs like `/dungeons/deadmines` return 500, and QA sign-off on current deployed SHA pending. Player-log drop-rate breadth is not claimed. |
| `/maps` + `/maps/{zone}` (V) | Zone maps with flight masters, towns, instance entrances, rares, services; zone level range is "ForeverDB's estimate" (client has none); inn/stable spots shown as "(Classic spot)" | Client map art/data; derived levels; Classic service positions; player finds for leylines | **exists (live)** — `/maps` and `/maps/{zone}` both return 200 on deployed `ff53bd4` (`/maps/40` 200), and canonical zone detail `/zones/40` 200 shows `Level 9–18` (`forever_reference_anchor`), 53 quest checkboxes, 81 map pin markers and 5 `map_layers` modes, matching `/api/v1/zones/40` `level_range` 9–18 (`rules_version` 1.5.1). QA-UX-ROUND-67 (`5f88ed90`) verified `map_layers` isolation and the `services` layer on its SHA; listed-rare pins render via `?rare=1` (verified on `/zones/12?rare=1`). Remaining baseline gaps: taxi flight route lines not drawn (0 route lines on `/zones/40`) and zone quest-guide/town overlays not drawn beyond pins, plus QA sign-off on current deployed SHA pending. Minimap stays **skip** (§1.4). |
| `/vendors` (V) | 1,105 vendors / 2,630 items, prices; "players saw the stock of 1,054 in Forever"; rest Classic until opened | Client prices + addon recordings + Classic fallback | **Delivered** (live 200, PR #178; §4 L339 / §5A L381 / §5B L401 flipped) — teardown row read `wait-for-data`; reconciled per `docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §8 #1 |
| `/trainers` (V) | Weapon skills per class/race + where trainers stand; positions Classic until seen | Client class/weapon lists; Classic positions | **Delivered** (live 200, PR #178; §4 L339 / §5A L381 / §5B L401 flipped) — teardown row read `wait-for-data`; reconciled per `docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §8 #1 |
| `/reputation` (V) | 54 factions incl. 14 new, rewards by standing; page footer still build 1.60.1.71346 extracted 2026-12-13 | Client (older build snapshot) | **exists (live)** — re-verified live on deployed `ff53bd4`: `/reputation` 200 (253 factions, `2,644 quests carry a reputation-reward list`), `/api/v1/factions/72` 200 with `conflict_quest_count` 658 and `rep_pair_count`/`rep_quest_count` 700 (QA-62 GREEN on `23d3d6fc` verified these counts and API parity). Remaining baseline gaps: ForeverDB rewards-by-standing tables not built (named in this row's feature cell) and QA sign-off on current deployed SHA pending. |
| `/pets` (V) | 583 tameable beasts, 65 rares, 19 families, family bonuses | Client + addon recordings | **wait-for-data** / fold into NPC search |
| `/mounts`, `/events`, `/titles`, `/consumables`, `/camping`, `/races`, `/lore`, `/legacy`, `/macros` (paths 200 V; content partly sampled) | Mount/collectible lists, events, titles, consumables, camping skills, race pages, lore, Legacy calculator (65 challenges / 21 perks), macros | Client + editorial/guides | **skip/wait-for-data — reason corrected** (skip kept; held, not yet wired: mounts 144, titles 41, consumables 2,484 class-0 items / 9,050 with effects, races 58 (`ChrRaces`), legacy 44 zones / 609 anchors / 130 rewards / 308 instance areas in `annot-foreverdb`; camping: no honest structured source — editorial/guide only; lore: editorial, not a reference dataset — only client `ChrRaces.LoreDescription_lang` 34/58; macros: editorial/player-generated, out of scope; `docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §6, §7 #2, §8 #3) |
| `/classes`, talent calculator, `/tier-lists`, `/guides`, `/veterans` (V paths 200; class page links) | 9 class guides, builds, talents, tier lists, beginner guides | Editorial + client + sim | **skip/wait-for-data** for talent calc until data verifies |
| `/gear`, `/bis`, `/upgrades`, `/resistance-gear` (V gear page, links) | Gear planner with per-spec stat weights, BiS lists by level, "include speculative items" toggle, share code from addon | Derived weights (ForeverDB's own), client items, labelled | **wait-for-data / owner call** — no honest metric exists in our layers: a per-spec weight/BiS planner needs an owner-accepted, published metric with provenance; the honest part (item stat display/filters) is §5A L385, one spike away (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §6 R13) |
| `/travel` (V) | Travel planner: 74 flight masters, 292 flight paths, 14 ships/zeppelins/tram; flight times measured from player flights (sample counts shown) | Client network + recording timings | **wait-for-data** (SPF/EG Link); parity later |
| `/diff` (`live_vs_era`; V; retargeted from `/datamine`) | Forever vs Classic: 5,868 new spells, 1,287 changed class spells, 6,472 new items, 3,722 changed items; subpages abilities/spells/removed/items/changed/sets/world | Client 71542 vs Classic Era 1.15.9.69722 | **Delivered** on open Forever-vs-Classic-Era diff job (`/datamine` 404 on Notthott → live `/diff`, `live_vs_era`), QA-signed by QA-UX-ROUND-62 GREEN on deployed SHA `23d3d6fc` (`docs/evidence/QA-UX-ROUND-62-fdb-wave2.md`: `/diff` HTML kind summary matched `/api/v1/diff` 6,668 / 5,805 / 3,390 / 15,247 / 31,110 under `policy: live_vs_era`) and re-verified by QA-76 on `29bf2993`. Re-verified on current deployed `ff53bd4`: `/diff` 200 item totals new/only-live 6,668 / only-Era 5,805 / changed 3,390 / unchanged 15,247 / total 31,110 match `/api/v1/diff` `policy: live_vs_era`. Scope is one pinned live-vs-Era diff (not build-over-build; build-pair diff is `/diff?mode=build`), open and reproducible — beat on open diff. |
| `/diff?mode=build` (V; retargeted from `/changelog`) | Build-by-build changelog across 25 builds (2026-09-29 → 2026-12-19), added/removed/changed per class abilities, talents, spells, items, sets | Client diffs (closed pipeline) | **Delivered** on pinned build-pair HTML diff job, QA-signed by QA-UX-ROUND-66 GREEN on deployed SHA `59d09566` (`docs/evidence/QA-UX-ROUND-66-fdb-wave5.md`: 29 changed, 1,127 unchanged, 9 skipped with named reasons, 1,156 compared, 174/174 numeric cells matching JSON and sha256 snapshot hashes matching `sha256sum`). Canonical path: `/changelog` (404 on Notthott) → `/diff?mode=build` (200: 29 changed, 9 skipped, `102cabc06980…` → `88f9458ad571…`). Re-verified on current deployed `ff53bd4`: `/api/v1/diff?mode=build` now returns 200 `policy: build` with `tables_compared` 1,156, `tables_changed` 29, `tables_unchanged` 1,127, `tables_skipped` 9 and the same sha256 pair — PR #459's caveat that the API ignored `mode` is fixed by #460. Honest scope limit: one pinned build pair (1.60.1.71542 → 1.60.1.71619); ForeverDB's 25-build series breadth is not claimed (§1.4). |
| `/changes` + `/buffs-and-nerfs` (V) | Auto-classified buffs/nerfs/trade-offs (as of Dec 19: 7 classes, 15 buffs, 3 nerfs, 11 trade-offs); merges Blizzard post wording with client files and shows "The game files show something different" | Fixed rules from Blizzard posts + client | **parity needed**; they already display some conflict text — do not claim they don't |
| `/news`, blue tracker, `/finds`, guides (V paths 200) | News articles, official-post tracker, video claims labelled, curated finds | Editorial + Blizzard sources | **skip** (editorial; link to official posts only if ever needed) |
| `/sim`, `/replay`, `/logs`, `/rankings`, `/leaderboards` (V paths 200; logs page) | DPS sim, combat-log replay, boss rankings (46 reports / 2,589 pulls / 4,804 characters), leaderboards | Sim/derived + uploaded logs | **skip** (see §5E) |
| `/armory`, `/live`, `/journal`, addon uploader/save import (V) | Character lookup from Blizzard armory + addon uploader; public/private profiles; journal of play | Blizzard API + accounts + recordings | **skip** |
| `/lfg`, `/guild-tools`, `/recruit`, `/guilds` (V; `/lfg` shows "No open posts right now") | Group finder, guild calendar/sign-ups/soft reserves/loot log/gear check, recruitment | Accounts, Battle.net login, webhooks | **skip** |
| Companion addon + `/uploader` (V paths 200) | Records quests/items/beasts in game; uploads character data | Players' addon recordings | **skip** (we are web-first; no addon) |
| `/developers` API (V; Notthott `/developers` HTML route 404 — live spec at `/api/v1/openapi.json`) | 35 endpoints, 25 builds, 24,294 items, 32,248 spells, 5,596 quests, 1,105 vendors; Standard **$5.99/mo** (10k/day, 60/min), Plus **$14.99** (50k/day, 120/min); "Without an active subscription a new account's keys get no answers"; answers carry invisible key marks; data licence per `sources` field | Client + player recordings; read-only JSON | **exists (live)** — re-verified live on deployed `ff53bd4`: `/developers` HTML and `/api/v1/developers` both return **404** (this row covers API terms, not a live `/developers` HTML page); `/api/v1/openapi.json` returns 200 with **34 paths** (`len(openapi.json['paths'])`, replacing PR #459's 31 after #468 added `/api/v1/compare` and `/api/v1/items/compare` and #473 added `/api/v1/travel/flights`; the 35 in col 2 is ForeverDB's count). Keyless `/api/v1/manifest`, `/api/v1/search?q=Godric` (`total`/`count` 3, top `/npcs/1213`) and `/api/v1/items?level_min=10&level_max=20` (`total` 2377) all return 200 with no API key or watermark — we beat on terms. Remaining baseline gaps: `/api/v1/items` OpenAPI-documented `class` param currently ignored on prod (`class=9` returns 32,104 vs HTML 2,737) and QA sign-off on current deployed SHA pending for OpenAPI/API terms (QA-68 on `2fe7d5c` verified keyless GET parity at 30 paths, pre-compare). Armory/AH/logs/sim/rankings and BiS weights are **skip / PARKED-RULING** per owner ruling (§1.4), so breadth parity on those is not owed. |
| `/embed` tooltips (V) | One-line JS for item/spell tooltips on third-party sites; free, no account/key; no cookies/analytics | Client data | **Delivered** on free embeddable tooltips — free both, no account/key, and exceeds ForeverDB's item+spell kinds. QA-verified by QA-UX-ROUND-76 GREEN on deployed SHA `29bf2993` (`docs/evidence/QA-UX-ROUND-76-2026-12-27.md`: `/embed` and `/embed/tooltips.js` 200, Playwright hover tooltip text matched `/api/v1/items/19019` with 0 pageerrors) and QA-62 GREEN on `23d3d6fc`. Re-verified on current deployed `ff53bd4`: `/embed` 200 and `/embed/tooltips.js` 200 (11,690 B), KINDS map covering 9 kinds (item, spell, quest, npc, object, item-set, dungeon, zone, faction). Third-party adoption breadth is not a held-data gap. |
| `/corrections` (V) | Public corrections log: open 1, fixed this month 37, median same-day; entries expose mistakes incl. sim errors | Editorial/community review | **exists (live)** — public corrections log is live and HTML/JSON-consistent: `/corrections` 200 and `/corrections?format=json` 200 (`count` 1 / `returned` 1), re-verified on deployed `ff53bd4` and QA-verified by QA-UX-ROUND-66 GREEN on `59d09566` (HTML row == JSON `count`/`returned` == admin status `open`, privacy withholding and XSS/pagination checks passed). Remaining baseline gaps: same-day human review cadence unmeasured vs ForeverDB row (ForeverDB's 'fixed this month 37' editorial cadence not claimed), public log omits timestamp column and notes by scope, JSON served at `/corrections?format=json` rather than `/api/v1/corrections`, and QA sign-off on current deployed SHA pending. Matches §4 Corrections row (`exists (live)`). |
| Accounts, `/community`, tips/forum, `/leaderboards`, `/guilds` (V paths 200) | Social/community features | Accounts/UGC | **skip** |

**Baseline bar.** For a player coming from ForeverDB, the minimum “this is a real Forever database” feature set is:
items + spells with rendered tooltips, item sets with bonuses, zone quest guides with steps/checklist/map, dungeons
with level/group/bosses/entrance/loot, an interactive map with pins/flight paths, vendors/trainers/reputation,
Forever-vs-Classic labels, a build changelog, search/filters, and a way to embed/lookup data. We are **not** at that
bar yet outside items/spells/quests/NPCs/objects. The plan above closes it in a defensible order, not all at once.

**Where ForeverDB is weak (all V unless marked)**

1. **Dependence on player recordings and Classic fallback for world data.** Quest givers/enders/objectives, vendor
   stock, drops and trainer positions come from addon recordings until seen, then CMaNGOS Classic data, labelled.
   Evidence: `/about`, `/verify`; Redridge quest page ("titles, objectives and givers are Classic data … until a
   player sees the quest"); `/vendors` (1,054 of 1,105 seen; rest Classic); `/trainers`; `/dungeons` (spawn spots
   Classic until confirmed); `/travel` (flight times from player flights). This is honest labelling, not hidden
   data — the weakness is **coverage and trust dependency**, not dishonesty.
2. **No single pinned data release visible across pages.** Footers show different snapshots: `/items`, `/spells`,
   `/sets`, `/maps`, `/quests`, `/datamine` say build 1.60.1.71542 extracted 2026-12-19; `/reputation` says
   build 1.60.1.71346 extracted 2026-12-13. Counts differ across pages on the same day: home 24,294 items vs `/items`
   22,133 vs `/developers` 24,294; an indexed API article says 23,808 items. A single data-release id + hash per
   response would make this auditable.
3. **Closed pipeline + paid API.** Site source/scripts are not a public repo ("available on request", `/about`);
   API is paid from $5.99/mo, watermarked; embeds are free. Data is GPL-3.0 (attribution) but you cannot self-host
   the site or run the pipeline. (A localized `/ko/developers` page indexed in search mentions a 5,000/day free tier;
   the English pages we fetched do not show one — treat free-tier availability as unconfirmed.)
4. **Single merged truth per field.** Where sources disagree, they state a precedence (QuestieDB wins over CMaNGOS,
   never over client/players — `/about`) and keep a VMaNGOS cross-check report; they do not show a per-record
   "QuestieDB vs Polestar vs client" comparison view. **I**: a per-field conflict view is open white space.
5. **Quality risk in high-effort tools.** The public corrections log documents a DPS simulator that was 15–45% below
   real logs (13 Dec 2026) and 22 items double-counting an equip bonus; fixed same day. This is transparent, but it
   shows the liability of sim/BiS surfaces.
6. **Network-effect features can launch empty.** `/lfg` showed "No open posts right now" on the day.
7. **Path reach depends on accounts + Battle.net API.** Armory/live/guild tools require logins and external data; Blizzard
   API terms constrain what can be passed on (their API page says auction/armory data is excluded). Our read-only
   reference avoids that dependency entirely.
8. **No deterministic ask/answer surface observed** on the pages fetched (they have search, filters and guides). **I** —
   a natural-language route could exist unlinked; we did not find one.

### 2.2 Wowhead — Classic surface and the new Forever product

**Verified today (2026-12-22):**

- `/classic` is a news/guide hub, not a DB hub (V). Category statuses measured with browser UA: `/classic/items`,
  `/classic/spells`, `/classic/quests`, `/classic/npcs`, `/classic/zones`, `/classic/item-sets`, `/classic/factions`,
  `/classic/professions`, `/classic/skills`, `/classic/talent-calc`, `/classic/guides` = **200**;
  `/classic/dungeons`, `/classic/raids`, `/classic/mounts` = **404** (matches `PAGES.md` §4.1).
- **New finding:** the `/classic/items` nav links to a **Forever** product: `https://www.wowhead.com/forever/...`.
  `/forever` (200; news/blue tracker), `/forever/items`, `/forever/spells`, `/forever/quests`, `/forever/zones`,
  `/forever/talent-calc` all render (WebFetch 200; plain curl gets 403 on DB pages — bot protection, not absence).
- **Forever product features observed:** `/forever/items` — 24,407 items, a **Changes** column (`New`,
  `Updated / Stats changed, Effects changed`, `Updated / Details changed`, `Unchanged`), stat-weighting filter,
  Item Finder, "Exclude results from Forever PTR 1.60.2". `/forever/spells` — 32,977 spells with change badges
  (`Faster cast, Values changed +1`, `Reworded`, `Renamed`). `/forever/quests` — 6,337 quests with Changes, rewards,
  XP, money. `/forever/zones` — New/Unchanged zone rows. `/forever/talent-calc` — talent trees with "Changed levels"
  markers and a link to a Gear Planner. `/classic/items` has item filters and sources; `/classic/zones` a zone table.
- **What is not verified here:** comments, model viewer/dressing room and item comparison were not re-checked this
  pass; do not quote them as verified. Wowhead is closed, ad/login-bearing, ToS prohibits scraping (`PLAN.md` §7).

**Verdict:** Wowhead's Forever product is a **second direct competitor** with change badges already
(`Changes` column), talent calculator and closed data. We cannot beat its breadth; we can beat its openness and
provenance (no public API/export/OpenAPI; no field-level source labels visible; ads/login). **Skip** comments,
editorial guides, model viewer and talent calc; **Delivered** on item/spell/quest filtering and diff change badges (`/items?level_min=10&level_max=20` 2,377 = `/api/v1/items` `total` 2377;
 `/diff` 200 `live_vs_era` shows 53 "New in Forever" badges with verdict filter and `/diff?mode=build` is 200; badges live on `/diff`; Live + API verified (audit 2026-12-28, QA sign-off pending on current deployed surface). Qualifier: badges live on `/diff` not per-record pages; per-record placement breadth owner-scoped); **beat** on free API, self-host and deterministic Ask.

### 2.3 OpenMap — the map UX bar (in-game addon)

**Verified from README** (`github.com/openmap-world/openmap`, raw `main`, seen 2026-12-22): seamless stitched world
map using client map art; minimap blend; zone borders; dungeon/raid entrance pins with level ranges; boats, zeppelins
and airships with routes; underground/cave/dungeon maps (client art or minimap); flight paths with route + roughly how
long; search for zone/city/dungeon/flight master; pins and drawing; vendors/spirit healers/rares via Questie; party
members; window resize/fullscreen. Data origins (README): zone data, dungeon entrances/levels, boat routes and flight
network from game data files; zone level ranges from Warcraft Wiki; townsfolk/spirit healers from Questie; the repo
changelog notes 25 dungeons/raids have maps (seen via search 2026-12-22); new Forever dungeons open blank until the
game has art. Licence: **MIT** code/data/tools
(art loaded from the game; shipped textures remain Blizzard's). "First release, expect rough edges."

| OpenMap feature (V) | Our web equivalent | Verdict |
| --- | --- | --- |
| Seamless world map + minimap blend | One-origin SSR zone map with client art from sidecar; no minimap (web) | **Delivered** on zone maps (minimap blend **skip**, web has no minimap): QA-UX-ROUND-67 GREEN on deployed SHA `5f88ed90` (`docs/evidence/QA-UX-ROUND-67-fdb-wave6.md`) verified `/zones/{id}` `map_layers` modes (`npc`, `object`, `both`, `none`, `services`), layer isolation and SSR pins with SQL parity. Re-verified on current deployed `ff53bd4`: `/zones/40` 200 with 1 map-art image, 81 pin markers, 5 SSR `map_layers` modes and `<noscript>` fallback; `/api/v1/zones/40` 200. Minimap blend stays **skip**. |
| Dungeon/raid entrance pins + level ranges | Zone map pins from world objects/spawns; `GroupFinderActivity` levels | **Delivered** on entrance pins + level ranges: QA-UX-ROUND-62 GREEN on deployed SHA `23d3d6fc` (`docs/evidence/QA-UX-ROUND-62-fdb-wave2.md`) verified `/dungeons/36` level 17–26, max 5 players, entrance pin 38.2/77.5 and `/api/v1/dungeons/36` `entrance` parity. Re-verified on current deployed `ff53bd4`: `/dungeons/36` renders entrance map/pin and 17–26 levels + 5 players matching `/api/v1/dungeons/36` (`min_level` 17, `max_level_suggestion` 26, `max_players` 5, `entrance` `ui_map` 1436 / x 0.382 / y 0.775); `/dungeons` 200 (48 results). Beat on per-pin provenance. |
| Boats/zeppelins/airships routes + flight paths/times | Travel planner from client taxi tables + SPF/EG Link when spiked | **wait-for-data** |
| Underground/cave maps | Client map art floors if present; not in v0 | **skip** — not in the pinned export's tile tables: 1,672/1,672 `UiMapArtTile` and 1,739/1,739 `WorldMapOverlayTile` are LayerIndex 0 (only a stray style-107 layer-1 entry with 0 tiles); export-scope observation, install-wide CASC art not enumerated (PLAN §19); stays skipped in v0, only a CASC/art spike could reopen it (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §6 R15) |
| Vendors/spirit healers/rares via Questie | World NPC spawns + future vendor/trainer data | **Delivered** for vendors/trainers (live 200, PR #178; §4 L339 / §5A L381 / §5B L401 flipped); rares layer live (414); spirit-healer sub-item held (Polestar subname 13 + spawns) — teardown row read `wait-for-data`; `docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §8 #1 |
| Pins/drawing/search/party | Read-only pins/search; no drawing/party (accounts) | **skip** drawing/party |
| Addon | Not an addon product | **skip** |

### 2.4 Polestar — guide-engine addon; also an open data source

**Verified** (`polestar.guide/docs/players/what-it-is`, updated 2026-12-13; `docs/players/features`; repo README):
one addon, docs state **293 guides** (69 leveling 1–60 per race, 97 class quest chains/mounts, 12 professions to 300,
29 reputations, 7 exploration, Legacy challenges, 63 collectible, 3 misc); step-by-step guide engine ("one person at
a time", self-ticking goals); 3D waypoint arrow with real-path router (started from Shortest Path Forever); travel
planner; quest markers on world map/minimap/nameplates; party sync; gear advice on tooltips; Lookup ("where any item,
mount or pet comes from"); dungeon quest journal; rare alerts; talents; GroupFinder; Recorder; QoL. Open-source repo
(GPL-3.0 code); its `forever-db` data package is GPL-3.0 core + CC BY 4.0 own layer (`docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`,
15 tables / 230,774 rows, pin 2026.12.1, clientBuild 1.60.1.71346).

| Polestar feature (V) | Our web equivalent | Verdict |
| --- | --- | --- |
| 293 step guides / guide engine | Quest guide pages + checklist (localStorage) | **exists (live)** — quest steps and zone/chain localStorage checklists are live: `/zones/40` `data-section="zone-quest-checklist"` with 53 checkboxes and chain checklists on `/quests/5` and `/quests/65`, re-verified on deployed `ff53bd4`; QA-UX-ROUND-67 GREEN on SHA `5f88ed90` (`docs/evidence/QA-UX-ROUND-67-fdb-wave6.md`) verified two-way zone↔chain sync/persistence/noscript and `/api/v1/quests/5` steps/chain SQL parity on that SHA. Remaining baseline gaps: 932 quests without `objective_text` in PG winners (incl. 648 documented QuestieDB-null and 286 ours-only), and QA sign-off on current deployed SHA pending. **No in-game automation**; a 293-guide editorial catalog and per-zone guide prose breadth are owner-scoped breadth (§1.4), not claimed. |
| Waypoint arrow / navigation / travel planner | Ask `locate`/`travel` + zone maps | **beat on web data**; skip in-game arrow |
| Quest markers/nameplates/party sync | Map pins; no party | **Delivered** on map pins (nameplates and party sync **skip** — no accounts, not a web surface): `?pin=` deep-link SSR rendering verified by QA-UX-ROUND-76 GREEN on deployed SHA `29bf2993` (`/zones/40?pin=38.2,77.5,Pin` SSR `url-pin` group without JS) and QA-63 GREEN on `d017d1ab`. Re-verified on current deployed `ff53bd4`: `/zones/40` 200 with 81 SSR pin markers and `/zones/40?pin=68.49,70.08,TestPin` 200 with `TestPin` label rendered. |
| Lookup / Dungeons / Rares | Search + dungeons/rare NPC pages | **Delivered** on web lookup / dungeons / rares pages (in-game addon rare alerts **skip**, web-first): `/search` + `/api/v1/search` ranking and count parity verified by QA-62 GREEN on `23d3d6fc` and QA-63 GREEN on `d017d1ab` (top `/npcs/1213`); rare pin parity verified by QA-76 GREEN on `29bf2993`. Re-verified on current deployed `ff53bd4`: `/search?q=Godric` 200 with top result `/npcs/1213`, `/api/v1/search?q=Godric` 200 `total`/`count` 3 with top `/npcs/1213`, `/dungeons` 200 (48 results) and `/rares` 200 (414 listed rares). |
| Gear advice / talents / GroupFinder | No gear metric; talents residue; skip LFG | **skip/wait-for-data** |
| `forever-db` open data package | `world:polestar` layer (separate, conflict-visible) | **consume, not compete** (owner decisions pending) |
| Recorder/community guides | No accounts/UGC | **skip** |

### 2.5 Corrections to the owner's beat hypotheses (honesty box)

The owner directive says ForeverDB has "unmarked Speculation: Classic data silent mixing", that "The Diff" is something
"nobody else does honestly", and that their API is paid while ours is free. Verified nuance:

1. **Their Classic fallback is labelled, not silent.** `/about`, `/verify`, `/guide/first-dungeon` and item/quest pages
   use "Speculation: Classic data", "Classic data", "Classic spot", "Seen in Forever". Our claim must be: they
   **depend** on Classic/player fallbacks for much world data, and we can show **layers and conflicts per field**
   without a single fallback-heavy truth — not that they hide it.
2. **"The Diff" is not absent elsewhere.** ForeverDB has `/datamine`, `/changelog` (25 builds) and `/changes`
   (+`/buffs-and-nerfs`); Wowhead Forever has a `Changes` column (New/Updated/Unchanged) and "Changed levels" in the
   talent calc (all V). What nobody observed doing: an **open-source, pinned-export, field-level diff across all
   tables/layers, downloadable as data, queryable by API, with visible conflicts**. Our wedge is openness +
   reproducibility + field-level granularity + API, not first-to-market.
3. **Their data is not closed-licensed; their site/API is closed.** Own data is GPL-3.0 with attribution (`/about`);
   embeds are free (`/embed`). The paid part is the JSON API from $5.99/mo (with key watermarking) and the un-hostable
   site/pipeline. Our beat: AGPL-3.0 code, self-host, free OpenAPI API with no key/limits/watermark, free embeds for
   all kinds.
4. **"Wowhead clone" undersells them.** ForeverDB has deeper tools than the card's page list: BiS/gear planner, sim,
   logs/replay/rankings, armory, journal/live, LFG, guild tools, recruitment, public API, companion addon and a
   public corrections log (all V as pages/statuses or page content).
5. **Their one real structural gap is not quality theatre — it is coverage + trust architecture.** Player-recorded
   data with sample sizes and Classic fallback is honest but thin in places (1,054/1,105 vendors seen; Classic quest
   givers/objectives; Classic dungeon spawn spots). Our layered world import (Polestar + EG Link + QuestieDB +
   client) can be **broader in structured fields** *and* show which layer said what.

---

## 3. Our moat and what a Notthott feature must look like

### 3.1 The six moats (each with today's evidence and its limit)

1. **Provenance-first, visible layers and conflicts.** Every field carries build/locale/hotfix/source; `empty` vs
   `missing` render differently; conflicts between layers are shown with layer chips, never silently overridden
   (`notthott` skill; `docs/evidence/QUEST-SLICE-BRIEF.md`; `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md` §8–9). Today: record envelope,
   manifest gaps (live manifest: 13 gaps, 6 open, 6 accepted, 1 tool limitation), corrections queue. Limit: we hold
   one layer live (`world:questie`); conflicts become visible only when `world:polestar`/EG Link are imported.
2. **Deterministic Ask answers WITH graphics.** No LLM/freeform generation; typed payloads rendered by templates;
   eval-driven (116 rows, run-04 14/14, run-02/03 supersession closed). Today: item/spell facts, compares, item ranks,
   miss recovery. Limit: no graphics views yet; no non-item intents; rank is item-level only because no stat metric.
3. **The Diff, honestly scoped.** Existing `diff_upgrade.py`/`diff_exports.py`, a dated build-only dry-run
   (`UPGRADE-DIFF-02-PTR.md`: 1,160 common tables, 142 changed, 11,707 added / 95,958 removed / 1,538 modified,
   2,511 cells; hotfixes 94,580→0; `SpellCastTimes` definition gap), and **Diff v0** against the pinned Classic Era
   export (`docs/evidence/DIFF-V0.md`, `docs/evidence/CLASSIC-ERA-EXPORT.md`: Forever 1.60.1.71542 vs Era 1.15.9.71313). Limit: no historical
   live builds, so per-build live changelogs still need data acquisition (build watcher `t_aeda4c65`,
   cascette-rs `t_69dfe8f9`/CDN); and no page or badge ships the Era diff yet.
4. **Open AGPL self-host + free open API/OpenAPI + embeds.** `openapi.yaml` documents 9 paths; API is GET/HEAD with
   read-only CORS; `docs/evidence/SELF-HOST.md`; icons sidecar outside repo; zero paid tiers planned. Limit: OpenAPI is not served
   publicly yet (`/openapi.yaml` 404); no embed script; API covers only the 5 live kinds.
5. **Eval-driven.** Every ask change adds eval rows first; never loosen expectations; QA personas for page paths.
   Limit: eval is 100% items/spells; new intents need rows written before implementation.
6. **One-origin vanilla SSR, 390px, no-JS baseline, honest empty states.** No SPA/JS dependency for reading; map pins
   must also be a table/list; 11px floor; AA contrast; icons display-only. Limit: maps and graphics are not built yet.

### 3.2 Feature acceptance gate (all must be true for a card)

- [ ] User job written as a question, with the nearest ForeverDB/Wowhead page named.
- [ ] Data backing measured (table + row count) or explicitly pending a named spike; no guessed value.
- [ ] Every field has provenance; unavailable fields render honest empty/missing; layer conflicts visible.
- [ ] Demand basis labelled: measured (eval/QA) / owner priority + category norm / parity prior. Not "wanted" without
      eval rows or a QA task.
- [ ] Deterministic: no LLM, no editorial prose in answer paths; templates only.
- [ ] Works at 390px and without JS (graphics degrade to table/list; honest alt text).
- [ ] No accounts, no ads/tracking, no paid tier, no bulk export, no Blizzard art/data in git (sidecar only).
- [ ] Smallest checkable acceptance: exact URL/status/count/label + tests + QA or eval evidence.

---

## 4. Feature-parity matrix vs foreverdb.net (owner directive #1)

Verdict vocabulary: **we already beat** (a verifiable advantage today or with held data), **parity needed** (they
have it; we must match or exceed the job), **wait-for-data** (blocked on a named source/spike), **skip** (deliberate
no), **exists (live)** (we have the surface today, often narrower). Every row is a feature-level comparison, not one
page vs one page.

| Feature | ForeverDB today (V) | Notthott today / backing | Verdict | Where we win |
| --- | --- | --- | --- | --- |
| Item lookup + detail | 22k items, stats, sources, filters | Live on Go: https://notthott.weedlun.me/items (Showing 1–50 of 32,104 served items) and https://notthott.weedlun.me/items/2589 (Linen Cloth, item level 5, buy 55c / sell 13c, per-field provenance, Sources table Showing 30 of 759 with exact chance and not recorded never rendered as 0%). Source map is now live on item pages (QA-UX-ROUND-63 on SHA d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b): /items/2589 plots 30 NPC source pins on The Barrens map art /map-art/1413.png — all 30 plotted (x, y) positions match SQL world:questie npc_spawn points and 10/10 sampled NPC IDs are SQL item_source sources for 2589. Caption scopes both verified in SQL: per-figure Showing 30 of 90 positioned source NPCs (30 pins) uses zone-local denominator 90 (positioned sources on zone 17), and the bottom note Drawn 30 of 635 positioned source NPCs (605 not drawn on these maps) uses the global positioned count 635. Items with NPC sources but zero positioned spawns (/items/537 and /items/1368, 1 SQL source NPC each and 0 world:questie spawns) render No verified world:questie source positions to map for this item with 0 map art images and 0 pins. /coverage item.media_map is ok (alongside all 6 media_map and the 3 item/spell/item_set media_icon cells ok) and its Media: map legend explicitly qualifies that items with 0 positioned sources show an honest note instead of a blank map. /api/v1/items/2589 still returns matching fields plus sources (30 rows) and sources_total 759; /items/2770 and its API honestly report 0 sources (QA-62, SHA 23d3d6fc; re-verified script PASS on QA-63). Client ItemSparse export holds 25,300 rows. Depth gaps vs ForeverDB remain: community-layer source breadth and coverage caps (positions are world:questie spawns, not Forever-addon observed drops), BiS weights, and item filter/depth parity. Re-verified 2026-12-28 on loopback: `/items` 200 (32,104); `/items?level_min=10&level_max=20` 2,377 = `/api/v1/items` `total` 2377; `/api/v1/items/2589` 30 sources / `sources_total` 759. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). | **exists (live)** — item browse and detail with source maps are live on deployed `ff53bd4`: `/items` 200 (32,104), `/items/2589` 200 (30 sources of `sources_total` 759 = `/api/v1/items/2589` 30 sources / 759; source map pins verified by QA-UX-ROUND-63 on `d017d1ab`), and `level_min`/`level_max` filters 2,377 = API `total` 2377 (QA-62). Remaining baseline gaps: `stat` filter (no stat control, `?stat=crit` ignored; 0 `stat_*` item properties in PG `statements`), `New in Forever`/`Changed from Classic` browse labels (0 occurrences), `/api/v1/items` documented `class` param ignored (`total` 32,104 vs HTML 2,737 for `class=9`), and QA sign-off on current deployed SHA pending. Community-layer source breadth and BiS weights (PARKED-RULING) are owner-scoped per §1.4. | Per-field provenance, empty-vs-missing, free API, no ads |
| Spell lookup + detail | 32k spells, rendered tooltips, ranks | Live on Go on exact deployed SHA 108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa with promoted PostgreSQL oracle_v2_v15_afcce807 (QA-UX-ROUND-69, reprohash afcce80782b73a31a895a1a23890012ee0b2795ca5ca2799bb5f3c50a2954d58): PR #312 spell power_cost fix verified so all-zero SpellPower rows no longer synthesize 0 cost strings — SQL statements power_cost rows fell from 3476 on oracle_v2_2b1030a5 to 2944 here (exact -532 delta) with 0 rows matching regex ^0 space and 2944 v_field_provenance winners, while non-zero strings remain (2467 Mana, 157 Rage, 134 Energy rows). Spell 22426 Crush Armor has zero power_cost statements, omits fields.power_cost on /api/v1/spells/22426 and renders 0 Power cost labels and no 0 Rage or None text in Chromium visible innerText at 1440 and 390. Non-zero costs stay exact: /spells/116 Frostbolt shows 25 Mana and /spells/133 shows 30 Mana in HTML and API matching SQL, and /api/v1/ask mana cost of spell 116 answers main Power cost 25 Mana with trace fields power_cost and provenance client (1.60.1.71619). Earlier Taught by tables and trainer map pins remain intact. Description tokens render as `[value]` placeholders plus the raw template in provenance by decision (2026-12-27 `SPELL-DESCRIPTION-DISPLAY`), NOT computed numeric values (whether to compute values stays L371/L413 NEEDS-FRY). Re-verified 2026-12-28: `/spells/116` 200 "25 Mana · Rank 1 · Cast time: 1.5 sec", `/api/v1/spells/116` `power_cost` "25 Mana"; `/spells/21992` 200 with honest "Client tooltip template (raw formula tokens in provenance)" label. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). Separate `/api/v1/ask` `spell.fact` main now also renders `[value]` placeholders with raw template in `trace` (fixed by #465, verified on `ff53bd4`). | **exists (live)** — spell detail pages and power-cost fields are live on deployed `ff53bd4`: `/spells/116` 200 `power_cost` `25 Mana` matching `/api/v1/spells/116` (QA-UX-ROUND-69 on `108cbfb`) and labels verified by QA-74 on `7b400bc`; `/spells/21992` renders `[value]` + raw template in provenance by decision. Remaining baseline gaps: rendered tooltips compute no numeric values (`[value]` placeholders; compute-vs-placeholder L371/L413 NEEDS-FRY), learn level / class / effect properties unheld in `statements` (0 rows), `new/class` browse labels absent, no `/api/v1/spells` list endpoint (404), and QA sign-off on current deployed SHA pending (QA-69/74 covered detail fields/labels, not full depth). | Per-field provenance, SQL-verified Taught by and Trainer map sections, deterministic data, no ads |
| Quest lookup + detail | 44–1k quests/zone guides, steps, chain, map | Live on Go on exact deployed SHA 108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa with promoted PostgreSQL oracle_v2_v15_afcce807 (QA-UX-ROUND-69, reprohash afcce80782b73a31a895a1a23890012ee0b2795ca5ca2799bb5f3c50a2954d58 independently recomputed from deployed-SHA CLI and matching canon-reprohash and amy's BLESS): quest detail pages keep giver/finisher links, provenance and conflict drawer, map pins, data-section="quest-steps", data-section="quest-chain", chain-quest-checklist and data-section="quest-rewards" with API fields.quest_rewards parity, plus /quests/8906 Turn-in cost: 20 gold (200,000 copper) and /quests/10 Money reward: 66 silver intact and /quests/5 steps/chain/checklist/Rewards all rendering. Rules v1.5 quest.level ladder E (>0) then Q then P independently verified: named 8266, 6983, 1484, 620, 86615, 421, 2741 equal 60, 60, 33, 50, 41, 11, 47 on world:eglink and 91736 equals 1 on world:polestar (not 0); 10/10 fresh random quests drawn from the 21-quest disputed pool plus all 8 named quests (18/18) have exact three-way v_field_provenance, /api/v1/quests/<built-in function id> fields.level and HTML Level parity with provenance layer agreement. Conflict values for quest.level, quest.zone and quest.money are 100 percent jsonb_typeof=number in statements and render unquoted numbers in HTML conflict drawers (for example value= 60, value= 10000 and value= 15000) with numeric API conflicts. Re-verified 2026-12-28: `/quests/5` 200 steps/checklist/rewards sections; `/api/v1/quests/5` steps 5 / chain 9 / `quest_rewards`. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). Specific remaining data gap kept visible: 648 documented QuestieDB-null objective texts and ForeverDB per-zone editorial guide prose breadth remain unmet. | **exists (live)** — quest detail pages render steps, chain, checklist, rewards and map pins with provenance on deployed `ff53bd4`: `/quests/5` 200 with `data-section="quest-steps"` (per-step `Show on map` live via #426) and chain checklist, and `/api/v1/quests/5` `fields.steps` (1 giver / 1 finisher; PR #459's 'steps 5' counted dict keys) / `fields.chain` (`previous_total` 1, `next_total` 1) / `quest_rewards`; rewards parity QA-verified by QA-UX-ROUND-68 on `2fe7d5c`. Remaining baseline gaps: 932 quests without `objective_text` in PG winners (incl. 286 ours-only), 0 `New in Forever` labels on quest records, and QA sign-off on current deployed SHA pending (QA-69 checked numeric level/conflict fields, not full guide depth). Editorial guide prose breadth is owner-scoped (§1.4). | Two layers + per-field winning-layer conflicts ledger (losing values only in the closed drawer); honest 648 missing objective texts |
| Zone pages | Map + quest/level guide; derived level range | Live on Go on exact deployed SHA 108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa with promoted PostgreSQL oracle_v2_v15_afcce807 (QA-UX-ROUND-69, rules v1.5 level_range and reprohash afcce80782b73a31a895a1a23890012ee0b2795ca5ca2799bb5f3c50a2954d58): SQL v_field_provenance holds 734 zone level_range winners and 734 zone_level level_range winners with 0 endpoint mismatches across all 734 shared entity IDs (zone object min/max versus zone_level min-max string). Zone level_range objects carry rules_version 1.5 and agree between fields.level_range, top-level level_range and HTML on 12 sampled zones: 40 Westfall 9-18 method anchor_forever, 17 10-33 method anchor_forever, 12 1-10 method anchor_wiki, 16591 36-44 method anchor_client, derived open-world bands for methods derived_client_exploration, derived_npc_levels and derived_quest_levels (point bands render Level N, spans render Level min-max), and null cases 16018 and 16362 where API level_range is null and HTML shows honest no level range recorded with no 37-60, 12-16, None or 0-0 text. Cross-checked against local client SQLite wowf-1.60.1.71619.sqlite Map (InstanceType in (1,2), 58 maps) and AreaTable (255 instance areas): 35 instance areas carry zone level_range and 0 carry method derived_client_exploration (named checks Map 33 to zone 209 20-24 derived_npc_levels, Map 34 to zone 717 26-28 derived_quest_levels, Map 36 to zone 1581 18-21 derived_quest_levels). Service layer map filters from Wave 6 remain live. Re-verified 2026-12-28: `/zones/40` 200 "Level 9–18" (`forever_reference_anchor`), 53 checkboxes, 81 pin markers; `/api/v1/zones/40` `level_range` min 9 / max 18, `rules_version` 1.5.1. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). Specific remaining open gaps: taxi flight route lines, rare overlays, town guide overlays and zone guide prose breadth. | **exists (live)** — zone pages are live and level-range-consistent on deployed `ff53bd4`: `/zones/40` 200 `Level 9–18` (`forever_reference_anchor`, `rules_version` 1.5.1) with 53 checkboxes and 81 pin markers matching `/api/v1/zones/40` `level_range` 9–18 (QA-UX-ROUND-69 on `108cbfb` verified level_range across 734 zones). Remaining baseline gaps: taxi flight route lines not drawn and zone guide/town overlays not drawn beyond pins (listed-rare pins live via `?rare=1`), and QA sign-off on current deployed SHA pending. Zone guide prose breadth is owner-scoped per §1.4. | Zone names client-sourced; source joins measured |
| Item sets | 545 sets, bonuses, changed bonuses | Live on Go: https://notthott.weedlun.me/item-sets index returns 200 (`Showing 1–50 of 545 results`) and set pages such as https://notthott.weedlun.me/item-sets/1577 render set name and icon with per-field provenance and honest icon handling; /api/v1/item-sets/1577 returns 200 with `icon_id` 132549 matching the rendered `/icons/132549.png`, and /item-sets/1576 matches `icon_id` null (QA-62 spot-check SHA 23d3d6fc; bonus/unnamed-set and icon parity detail QA-61, SHA 30c729ee). | **exists (live)** | — |
| Interactive maps + pins | Zone maps, pins, flight/service/rare layers | Live on Go on exact deployed SHA 5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8 (QA-UX-ROUND-67): /zones/{id} combines wheel zoom and pan (/static/zonemap.js), SSR ?pin=x,y,Label deep links and dungeon or vendor base pins with five SSR map_layers modes npc, object, both, none and new services. The services layer plots Flight Master, Innkeeper and *Trainer NPCs (roles from world:polestar, positions from world:questie npc_spawn on map == zoneID, cap 60, 1 point per NPC) in g.zone-service-pins with a companion table; all plotted IDs, roles and coordinates on zones 12, 17, 40, 85 and 33 were SQL-exact. Layer isolation held: services mode plots 0 zone-spawn-pin circles while keeping the base a.zone-pin count unchanged, and both stays NPC plus object only. All 16 service circles on zone 12 carry data-base-r=18.22 and data-base-stroke; two wheel notches moved r to 11.732 while viewBox width changed from 1002 to 645.17 (scale ratio 1.5531) and on-screen diameter stayed 40.04 px. With JavaScript disabled in Chromium, all 16 service pins and 16 table rows render on map art; 10 sampled NPC links and 8 sampled quest links returned HTTP 200. ForeverDB depth gaps still open: taxi flight route lines, rare overlays and zone quest-guide overlays. Re-verified 2026-12-28: `/zones/40` 200 with 1 map-art image, 81 pin markers (80 NPC spawn + 1 entrance) and 5 SSR `map_layers` modes (`npc`, `object`, `both`, `none`, `services`); `/api/v1/zones/40` 200. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28); QA-UX-ROUND-67 (`docs/evidence/QA-UX-ROUND-67-fdb-wave6.md`, SHA `5f88ed90…`) covered the services layer and `map_layers` isolation on its SHA. | **exists (live)** — interactive zone maps, SSR pins and 5 `map_layers` modes are live on deployed `ff53bd4`: `/zones/40` 200 (1 map-art image, 81 pin markers) and `/api/v1/zones/40` 200; QA-UX-ROUND-67 GREEN on `5f88ed90` verified the `services` layer pins SQL-exact and `map_layers` isolation, and listed-rare pins render via `?rare=1` (verified on `/zones/12?rare=1`). Remaining baseline gaps: taxi flight route lines not drawn, zone quest-guide overlays not drawn, and QA sign-off on current deployed SHA pending (QA-67 signed services/isolation on its SHA, not taxi/quest-guide overlays or the current SHA). | SSR/no-JS fallback; layer-tagged pins; per-pin provenance; open code |
| Dungeons / raids | 49 dungeons/raids, bosses, levels, loot, entrance | Live on Go: https://notthott.weedlun.me/dungeons (`Showing 1–48 of 48 results`) and record pages live; /dungeons/36 shows level range 17–26 and max 5 players from GroupFinderActivity (`min_level` 17, `max_level_suggestion` 26, `max_players` 5 in API), Entrance map on exterior zone art /map-art/1436.png with pin 38.2, 77.5 matching /api/v1/dungeons/36 `entrance` (ui_map 1436, x 0.382, y 0.775), and a community `item_source` loot/sources table for matched boss NPCs (25 rows on /dungeons/36, 25/25 HTML rows and 6/6 sampled tuples exact vs SQL `item_source`, with `loot_sources` and `loot_sources_total` 25 now exposed on the record API) (QA-62, SHA 23d3d6fc; QA-61, SHA 30c729ee). Interior dungeon floor maps not surfaced; community loot coverage limited to matched boss NPCs and labelled per row. Re-verified 2026-12-28: `/dungeons` 200 "1–48 of 48"; `/dungeons/36` and `/api/v1/dungeons/36` 200 with 8 encounters, entrance `ui_map` 1436 / x 0.382 / y 0.775, levels 17–26, 5 players, `loot_sources_total` 25. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). | **exists (live)** — dungeon index and record pages are live with HTML/API agreement on deployed `ff53bd4`: `/dungeons` 200 (48 results; col 2's ForeverDB 49 includes an unnamed extra map #3002), `/dungeons/36` 200 and `/api/v1/dungeons/36` 200 with 8 encounters, entrance `ui_map` 1436 / x 0.382 / y 0.775, levels 17–26, 5 players and `loot_sources_total` 25 (loot/entrance parity QA-verified by QA-62 on `23d3d6fc`; provenance drawers by QA-83/84). Remaining baseline gaps: interior floor maps and community loot breadth (23/48 dungeons have 0 loot rows per Fry audit), attunement/prep kit unbuilt, clear-time medians unwired, slug URLs `/dungeons/deadmines` returning 500, and QA sign-off on current deployed SHA pending. | Level/group from client group finder; loot pending labelled |
| Vendors / trainers | 1,105 vendors, stock/prices; trainers/weapon skills | Live on Go: https://notthott.weedlun.me/vendors (`68 vendors` from EG Link; /api/v1/vendors `total` 68 = HTML count) and https://notthott.weedlun.me/trainers (`423 trainers` full union; /api/v1/trainers `total` 423). Measured trainer groups on /api/v1/trainers: 15 EG-recorded, 222 cjber class trainers, 216 set NPCs in 51 sets, cjber union 417 = 222+216−21, full union 423 = 15+417−9 (21 class/set overlap, 9 EG∩cjber overlap) — fixes stale prose that called 417 the full union (QA-62, SHA 23d3d6fc). Stock/prices and positions cross-checked on vendor pages and /api/v1/vendors/{id} (QA-61, SHA 30c729ee). #294 mobile table overflow fixed: at 390px /vendors and /trainers scrollWidth 375 <= innerWidth 390 with `.sources-tablewrap` overflow-x auto and last column reachable (QA-62). `tier=` query param is not a documented filter (OpenAPI lists `page`, `page_size`). Limits unchanged: cjber fees/levels server-derived low confidence, no client vendor/trainer table. | **exists (live)** | Provenance per row vs their Classic/recording mix |
| Reputation | 54 factions, rewards by standing | Live on Go: https://notthott.weedlun.me/reputation 200 lists 253 factions with per-faction rep-quest and conflict counts and header `2,644 quests carry a reputation-reward list`; https://notthott.weedlun.me/factions/72 (Stormwind) 200 lists 700 distinct quests rewarding this faction (700 /quests/ links; /api/v1/factions/72 200 with `name` Stormwind and `conflict_quest_count` 658). Quest pages render linked bracketed faction names: /quests/65 links [Ironforge] (47), [Gnomeregan Exiles] (54), [Darnassus] (69), [Stormwind] (72), [Alliance] (469), all 5 names matching /api/v1/factions/{id} and `reputation_rewards` faction IDs (QA-62, SHA 23d3d6fc). Stale Go prose removed: `?view=quests` returns byte-identical HTML to /reputation (no separate 53-page quest view on that param) and faction 72 is 700 quests on Go, not 715 over 15 pages. Depth gap vs ForeverDB rewards-by-standing tables not closed (no dedicated standing-rewards table verified). Re-verified 2026-12-28: `/reputation` 200 (253 factions, "2,644 quests carry a reputation-reward list"); `/api/v1/factions/72` 200 `fields.conflict_quest_count` 658 and `rep_pair_count`/`rep_quest_count` 700. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). | **exists (live)** — reputation index and faction quest/conflict lists are live on deployed `ff53bd4`: `/reputation` 200 (253 factions, `2,644 quests carry a reputation-reward list`) and `/api/v1/factions/72` 200 (`fields.conflict_quest_count` 658, `rep_pair_count`/`rep_quest_count` 700), QA-verified by QA-62 GREEN on `23d3d6fc` and quest rep links by QA-77 (`438c89a4`). Remaining baseline gaps: rewards-by-standing tables not built (no dedicated standing-rewards surface verified) and QA sign-off on current deployed SHA pending. | Visible rep-model conflict (1,850 quests) — exposed boolean-only |
| Pets / mounts / events / titles / consumables | Lists, families, Legacy, camping | No dedicated live surfaces on Go: /mounts, /titles, /pets, /events live HTTP 200 (404 on 2026-12-22 snapshot) on QA-62 (SHA 23d3d6fc). Exact per-subtype data/wiring gaps (HELD-DATA-FEASIBILITY-2026-12-23.md §0, §8): Mounts — client Mount 144 rows held on 1.60.1.71619 (139/144 source spells resolve SpellName), held-but-unwired surface gap, not missing client rows. Titles — CharTitles 41 rows held, unwired surface gap. Consumables — Item class 0 = 2,484 rows (1,993 with ItemSparse) held in client export, unwired dedicated consumables index gap (individual items exist). Pets — lack a wired structured pet-family/companion-to-NPC dataset. Events — client Holidays 23 rows measured (HolidayNames resolves 18/23) but unwired to a surface, and no wired holiday-schedule/event-anchor consumer. Camping — genuinely missing structured dataset (editorial-style community residue only, refused without verified source). Legacy — held in annot:foreverdb (44 zones, 609 anchors, 130 rewards, 308 instance areas), not wired to a live surface. Verdict keeps owner's `skip` component where data is refused/unadopted. | **wait-for-data / skip** | Refuse to ship unverified residue; mounts/titles measured at 71619, Legacy held-unwired — `docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §8 #2–3 |
| Spell tooltip resolution | Rendered tooltips | SpellEffect/SpellCastTimes/Cooldowns/Range/Duration held | **parity needed** | Show raw template + resolved values + provenance |
| Item stat filters | Filters incl. stats/levels; BiS weights | Live SSR + URL-addressable filters on item/browse indexes (https://notthott.weedlun.me/items): /items shows `Showing 1–50 of 32,104 results`; /items?level_min=10&level_max=20 returns `Showing 1–50 of 2,377 results` where 2,377 equals independent SQL count(DISTINCT entity_id) for kind='item', property='item_level' between 10 and 20; invalid params such as /items?quality=zzz_invalid return HTTP 400 (QA-62, SHA 23d3d6fc; full six-kind filter matrix QA-61 on SHA 30c729ee and QA-UX-ROUND-23). 8,577 ItemSparse rows carry nonzero StatPercentEditor_0 (held stat component, scaling unverified). BiS weights not built — **PARKED-RULING (owner call, no honest metric)**, never claimed delivered. Re-verified 2026-12-28: `/items` 32,104 and `/items?level_min=10&level_max=20` 2,377 = `/api/v1/items` `total` 2377; `/items?quality=zzz_invalid` returns 400. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). | **exists (live)** — level, quality, slot, class (HTML) and required-level filters are live and API-consistent where implemented on deployed `ff53bd4`: `/items` 32,104, `/items?level_min=10&level_max=20` 2,377 = `/api/v1/items` `total` 2377, `/items?quality=3&level_min=60` 200 (1,812 results in ~0.30s — multi-filter hang fixed) = API `total` 1812, `/items?quality=zzz_invalid` 400 (level-filter/400 behavior also QA-62 verified). Remaining baseline gaps: `stat` filter NOT implemented (`/items?stat=crit` ignored at 32,104, `/api/v1/items?stat=crit` `total` 32104, and read-only SQL on `statements` where `kind='item'` shows 9 properties with 0 `stat_*` winners), `/api/v1/items` OpenAPI-documented `class` param ignored (returns 32,104 while HTML `/items?class=9` returns 2,737), and QA sign-off on current deployed SHA pending (QA-62 tested level/quality/invalid filters, never `stat` or API `class`). BiS weights **PARKED-RULING (owner call, no honest metric)** — owner non-goal, never claimed delivered. | No invented stat numbers; label unverified |
| Quest guides + checklist | Steps, Show on map, browser checklist, chains | Live on Go on exact deployed SHA 5f88ed909280ea2eca0f9deb490b697eae4bdf61c56e64adb4ce00deb054c0b8 (QA-UX-ROUND-67): both zone and chain localStorage checklists now ship, closing the old browser-checklist gap. Zone /zones/40 renders data-section="zone-quest-checklist" with 53 distinct numeric-ID checkboxes (0 of 53 ticked SSR, aria-live="polite") and chain pages /quests/5 and /quests/65 render data-section="chain-quest-checklist" covering current quest plus all chain-section link IDs (3 and 2 rows). Both use shared key notthott.questcheck.v1 with non-destructive merge, exact visible text "stored on this device only", button#guide-clear type="button" labelled Clear all checklist ticks, noscript notes and SSR quest-link tables. Real Chromium verified tick counters, two-way /zones/40 to /quests/13 and back sync (quests 13 and 12), reload persistence, 0 pageerrors on corrupt JSON and array storage with clean dict recovery, clear-all removing the key site-wide, and JS-disabled SSR fallback with visible noscript text. Quest steps and chain sections remain SQL-exact. Re-verified 2026-12-28: `/zones/40` 53 distinct numeric-ID checkboxes (0 ticked SSR) plus chain checklists on `/quests/5` and `/quests/65`; QA-UX-ROUND-67 verified sync/persistence/noscript on SHA `5f88ed90…`. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). Per-step Show on map links are live on `/quests/5` (shipped in #426; PR #459's claim that they are missing is stale). | **exists (live)** — zone and chain localStorage checklists plus quest steps are live on deployed `ff53bd4`: `/zones/40` 53 quest checkboxes (0 ticked SSR) and chain checklists on `/quests/5` / `/quests/65`; QA-UX-ROUND-67 GREEN on `5f88ed90` verified two-way sync, persistence, `#guide-clear` and JS-off `<noscript>` fallback on that SHA. Per-step `Show on map` IS now shipped (#426, 2 links on `/quests/5` — correcting PR #459's stale 'no per-step Show on map' gap). Remaining baseline gaps: 932 quests without `objective_text` in PG winners (incl. 648 documented QuestieDB-null and 286 ours-only) and QA sign-off on current deployed SHA pending (QA-67 itself left this row at `exists (live); parity needed on guide depth`). Per-zone editorial guide prose breadth is owner-scoped (§1.4). | Layer chips; local-only checklist, no accounts |
| Forever-vs-Classic labels | `/datamine`, New/Changed labels; Wowhead Changes too | Live on Go: https://notthott.weedlun.me/diff (HTTP 200) compares pinned Forever 1.60.1.71619 (wowf, hotfixes applied) vs Classic Era 1.15.9.71313 with an explicit different-product/branch caveat banner and field-level changed_fields on records; /api/v1/diff returns HTTP 200 `policy: "live_vs_era"` with kind totals matching the HTML Kind summary exactly (item only_live 6,668, only_era 5,805, changed 3,390, unchanged 15,247, total 31,110) and /data-releases live. This is a Forever-vs-Classic-Era diff, not build-over-build (QA-62, SHA 23d3d6fc; QA-61, SHA 30c729ee). | **exists (live)** | Open, reproducible, field-level diff |
| Build changelog | 25 builds, entity summaries | Live on Go (QA-UX-ROUND-66 on deployed SHA `59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb`): `/diff?mode=build` compares pinned client DB2 snapshots `1.60.1.71542` to `1.60.1.71619` across all 1,156 comparable tables of 1,165 client tables, closing the old 9-core-table breadth gap. Python `PRAGMA table_info` matched the exact 1,156 eligible set and all 9 skipped tables and reasons (5 lacking an integer `ID` PK: `LoreTextPublic`, `ModelFileData`, `ModifiedCraftingItem`, `TextureFileData`, `UIEventToast`; 4 internal tables: `_columns`, `_hotfixes`, `_meta`, `_tables`). Totals are exact: 29 changed, 1,127 unchanged, 9 skipped; SHA-256 values match `sha256sum`. Python full-row tuple compares matched summary and drill-down JSON: `SpellEffect` 44,526 to 44,570 with 44 added, 0 removed, 82 modified; `SpellMisc` 9/0/22; `BroadcastText` 0/117/0; `CooldownSetSpell` 1/0/28; `SpellCategories` 5/1/3. `Hotfixes` has 5,810 added IDs (HTML pages 1/2 disjoint; JSON `ids_cap` 1,000). Default HTML renders the 29 changed tables (174/174 cells equal JSON) plus the 1,127-unchanged disclosure; `unchanged=1` pages all 1,156 at 50/page (page 24: 6 rows; `page=999` clean). Cold compute 5,663 ms (wall 5,668 ms); warm wall 1.47–1.83 ms. The all-tables, hashes and JSON house bar is met. Scope remains narrower than ForeverDB's 25 builds: one fixed pinned build pair (no multi-build selector), raw DB2 values rather than entity summary rollups, and modified drill-down sample capped at 25 rows, 4 fields and 60 runes. Default `/diff` Era remains `live_vs_era`. | **exists (live)** | All tables/cells, hashes, downloadable JSON |
| Buffs & nerfs | Auto from posts + client, conflicts shown | Raw build-over-build data prerequisite partly met, buff/nerf rule still absent (QA-UX-ROUND-66 on deployed SHA `59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb`): `/diff?mode=build` now computes and serves raw client DB2 field deltas between 2 pinned consecutive snapshot exports (`1.60.1.71542` and `1.60.1.71619`) across all 1,156 comparable tables, including `SpellEffect` 44 added, 0 removed, 82 modified and `SpellCategories` 5 added, 1 removed, 3 modified, with from/to values verified against independent Python SQLite comparisons. That raw build-pair diff was not previously served (the default `/diff` remains Forever 1.60.1.71619 vs Classic Era 1.15.9.71313 with `policy: live_vs_era`). However, the house edge rule requires a `Reproducible rule + raw values over editorial` and ForeverDB's cell is `Auto from posts + client, conflicts shown`. A buff/nerf classification still needs an explicit directionality and polarity rule distinguishing buff from nerf per field (raw number changes alone do not label a buff or nerf), post-vs-client conflict display, and a pinned multi-build series rather than one fixed pair. None of those classification, conflict or series-rule pieces is built; `/diff?mode=build` itself labels its values `Not human-written buff/nerf notes`. Verdict stays `wait-for-data` unchanged: raw client deltas are now queryable for one build pair, and the reproducible buff/nerf rule and conflict inputs are the remaining prerequisite. | **wait-for-data** | Reproducible rule + raw values over editorial |
| Search | Lists/filters across DB | Live on Go: multi-kind search on https://notthott.weedlun.me/search and /api/v1/search (stale `5-kind` label corrected — a single /api/v1/search?q=Thunderfury response returns 9+ kinds in top 20: faction, item, item_set, npc, object, quest, reputation, spell, zone, and dungeon also observed on `Stormwind`; OpenAPI exposes `q` and `limit` up to 20). Ranking tiering exact/prefix ahead of substring: /search?q=Godric top linked result is [Godric Rothgar] /npcs/1213, matching /api/v1/search?q=Godric (`count` 3, top result id 1213 kind npc path /npcs/1213) (QA-62, SHA 23d3d6fc; QA-61, SHA 30c729ee). Breadth qualifier kept vs ForeverDB's filtered database indexes. Re-verified 2026-12-28: `/search` 200; `/api/v1/search?q=Godric` 200 `total` 3 with top result id 1213 kind `npc` path `/npcs/1213`. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). | **exists (live)** — multi-kind search and tiered ranking are live with HTML/API parity on deployed `ff53bd4`: `/search?q=Godric` 200 top linked result `[Godric Rothgar]` `/npcs/1213` and `/api/v1/search?q=Godric` 200 `total`/`count` 3 with top `id` 1213 (`kind` `npc`, `path` `/npcs/1213`); exact/prefix ranking and count parity QA-verified by QA-62 GREEN on `23d3d6fc`. Remaining baseline gaps: filtered-database list breadth vs ForeverDB's filtered indexes (concrete unshipped list-filter clauses named in §4 Item stat filters: `stat` filter and `/api/v1/items` `class` parity; broader filtered-index breadth itself owner-scoped per §1.4) and QA sign-off on current deployed SHA pending. | Exact-ID ranking + provenance chips; deterministic |
| Ask (natural language) | None observed (I) | Live deterministic template Ask (no LLM) on https://notthott.weedlun.me/ask and /api/v1/ask with trace and locate/route/chain graphics. Re-verified on QA-UX-ROUND-63 on SHA d017d1abd541ac4a9dbe08b8d74ed9cc4b2de73b81dbb6937c9045d8a34c791b: where is Godric Rothgar returns answered map_locate with point (47.69, 41.42) on Elwynn Forest UiMap 1429 from world:questie, matching /npcs/1213 and /api/v1/npcs/1213 fields.locations. Entrance paraphrases what is the entrance to Deadmines and where is the entrance to Deadmines? both return answered intent dungeon.entrance with main Deadmines entrance: 38.2, 77.5 (percent) on ui_map 1436 and /map-art/1436.png plus SVG pin (382.76, 517.70) matching /dungeons/36 entrance map and API entrance (ui_map 1436, x 0.382, y 0.775); Ask body explicitly flags zone_not_recorded (client dungeon zone field absent) as a stated gap (QA-63 native scripts verify_ask_consistency_phrasing.sh 17/17 and verify_ask_map_accuracy.sh 21/21 exit 0). Non-stealing controls keep their own intents: where is Stormwind -> map_locate (locate_ambiguous), how do I get from Stormwind to Ironforge -> answered route_flight (client TaxiNodes), what is the cost of Frostbolt and mana cost of Frostbolt -> spell.fact (ambiguous candidate list, never dungeon.entrance). Capped locate where is Scourge Invasion Minion, finder states 120 of 168 pins in main and body, matches view.layers shown 120 / total 168 and view.total_matching 168 (= exact SQL count of world:questie spawn points for NPC 16356 with map=4 Blasted Lands), with 120 HTML SVG circles and 120 map table rows and every coordinate in [0,100]. Honest negative precision: sentinel (-1,-1) questie points (NPCs 598, 622, 634 — 1 sentinel point each in SQL) are excluded with a truthful sentinel exclusion note and world:questie trace and 0 pins; gibberish where is ZxqwertyNonexistent999 returns place_not_found with no fake withheld note. Explicit tradeoff: NPCs having only world:polestar yard points and zero world:questie rows (tested NPCs 219, 420, 460, 658, Riding Wolf (Winter) NPC 359 — exact SQL name, 1 yard point each — and 378-yard-point NPC 271929 Shen'dorei Windwell) return status not_found with reason map_zone_not_found, 0 plotted pins, correct singular/plural world-yard withheld counts (1 world-yard source point vs 378 world-yard source points) and world:polestar in trace/layers (never hardcoded world:questie); ambiguous multi-NPC names like Shadowy Figure (6 distinct SQL NPCs with that exact name) return place_not_found honestly rather than guessing a target. QA-62/QA-61 route, chain and locate graphic checks on 23d3d6fc and 30c729ee remain cited and consistent. | **we already beat** | Deterministic answers with trace; eval-driven |
| Corrections | Public log, same-day fixes | Public log is live (QA-UX-ROUND-66 on deployed SHA `59d095666f527fb9becb756050b1b38a61f56164e922e8d9404712f6d703b0bb`): `https://notthott.weedlun.me/corrections` renders the unchanged submission form (`<form method="post" action="/corrections">` template byte-identical to `0417051` with fields `kind`, `id`, `field`, `current`, `proposed`, `evidence`, `notes`) plus `data-section="corrections-public-log"` below with `log_kind` filter (`all`/`item`/`spell`), 25/page pagination, and `GET /corrections?format=json` (`count`, `page`, `page_size`, `returned`, `proposals`). Live prod audit log (`corrections.jsonl` sha256 unchanged `ae02a40e…` unchanged throughout) yields `count == 1`, `returned == 1` and 1 HTML row for `/items/19019` (field `name`, HTTP 200 link) with `current`, `proposed` and `evidence` text byte-equal to JSON. Folded status `open` matches JSON and `/admin/corrections` and shows `Pending review` with `(unreviewed — not applied)`. Under the documented privacy policy (no public accounts), submitter and reviewer names and review notes are withheld: the real 5-char `submitter` value and JSON `submitter`/`reviewer` keys appeared 0 times in public HTML/JSON. A spare-server synthetic 28-proposal test confirmed `ReviewerSecret42` and submitter secrets stayed absent, XSS payloads rendered escaped, folded statuses and review labels matched admin on 28/28 rows, and 25/page slices plus `page=2`/`page=99` behaved cleanly; a spare-only POST returned 200 (no prod POST). Narrower disclosed scope: public log omits a timestamp column and notes, JSON is served at `/corrections?format=json` rather than `/api/v1/corrections` (OpenAPI now at 34 paths as re-measured on deployed ff53bd4 2026-12-28), and same-day human review cadence is unmeasured. | **exists (live)** | Structured field proposals + audit, no silent edits |
| Free JSON API | 35 endpoints, $5.99/$14.99, key marks | OpenAPI at https://notthott.weedlun.me/api/v1/openapi.json (QA-UX-ROUND-68 on exact deployed SHA 2fe7d5c76c704d823f04972660bd59cd0b67a765a120457b9d7936e9bc1138f8) exposes quest_rewards on quest records and npc_quests on NPC records with 34 paths (re-measured on deployed `ff53bd4` 2026-12-28 via `len(openapi.json['paths'])`, replacing 31/30/17 counts); all probed endpoints are keyless GET with no API key or paid tier. Additive fields.quest_rewards and fields.npc_quests verified for exact parity against live Chromium and parsed HTML on 19 quests and 10 NPCs (HTML item/faction links, labels, money_text and ordered IDs match API arrays, money_copper and totals), and match independent read-only SQL on v_field_provenance and public.entities. Quest money_copper and money_text are shared byte-for-byte between HTML and JSON (Turn-in cost: 20 gold (200,000 copper) on 8906; Money reward: 66 silver on 10). Kind scoping held: item APIs expose no quest fields, NPC APIs expose no quest_rewards, and quest APIs expose no npc_quests. Earlier section arrays locations, sources, taught_by, loot_sources, entrance and map_pins plus cap/total disclosures remain intact. Re-verified at write time 2026-12-28: `/api/v1/openapi.json` 200 with **34 paths**, keyless GET/HEAD. Excluded armory, AH, logs/sim, rankings and BiS-weights endpoints are **skip / PARKED-RULING by owner ruling** (BiS weights: owner call, no honest metric), so endpoint-breadth parity on those is not owed. Live + API re-verified on deployed SHA ff53bd4 (2026-12-28). | **exists (live)** — free keyless JSON API terms are live and beat ForeverDB's $5.99/$14.99 key/mark terms: `/api/v1/openapi.json` 200 (**34 paths** re-measured on deployed `ff53bd4`), keyless GET on `/api/v1/search` and record endpoints; QA-UX-ROUND-68 GREEN on `2fe7d5c` verified `quest_rewards`/`npc_quests` HTML↔API parity on 19 quests and 10 NPCs and keyless access. Remaining baseline gaps: OpenAPI-documented `/api/v1/items` `class` param ignored on current prod (`/api/v1/items?class=9` `total` 32,104 vs HTML `/items?class=9` 2,737 — in-flight fix not yet deployed), `/api/v1/spells` and `/api/v1/item-sets` list endpoints 404 (detail-only in OpenAPI), and QA sign-off on current deployed SHA pending (QA-68 ran on `2fe7d5c` at 30 paths, before #460/#468/#473 path additions). Armory/AH/logs/rankings skip and BiS weights PARKED-RULING are owner non-goals per §1.4. | AGPL self-host, no key/limits/watermark |
| Embeddable tooltips | Free item+spell JS | Built and live on Go: https://notthott.weedlun.me/embed returns HTTP 200 (demo/docs page loading https://notthott.weedlun.me/embed/tooltips.js, HTTP 200, 9,702 bytes vanilla JS handling 5 kinds: item, spell, quest, npc, object; free and no API key, fetching keyless /api/v1 JSON). Example records return HTTP 200 on both record API and HTML: item 19019 (/api/v1/items/19019), spell 21992, quest 5, npc 3, object 31, with tooltip values matching API fields; negative IDs return 404 honestly (QA-62 kind/API/status re-check SHA 23d3d6fc; touch-tap tooltip behavior and 5-kind hover/tap rendering verified by Chromium on SHA 30c729ee in QA-61, closing #287/#288). | **exists (live)** | 5 embeddable kinds (item, spell, quest, npc, object) vs ForeverDB's item+spell JS on the kinds axis; open-source self-host and per-record provenance, free and no API key |
| Open source / self-host | Site scripts on request; data GPL-3.0 | AGPL-3.0 licensed repo (LICENSE at deployed commit 23d3d6fc reads `GNU AFFERO GENERAL PUBLIC LICENSE Version 3`) with `docs/evidence/SELF-HOST.md` in tree (12,207 B) and AGENTS.md self-host/worktree conventions; live https://notthott.weedlun.me/api/v1/manifest and /api/v1/openapi.json are publicly fetchable without credentials and manifest `code.sha` exposes the exact deployed 64-hex commit (`23d3d6fc4006099b3f2e177346e0151b184eef6762733b5a946c72fa00f0b9bb` on QA-62, SHA 23d3d6fc). Whole product forkable and self-hostable vs site scripts on request. | **we already beat** | Whole product is forkable |
| Accounts / social / community | Login, profiles, points, forum | None | **skip** | No accounts, no moderation burden |
| Ads / affiliate / auction house | Ads, affiliate link, AH prices | Live on Go: 0 external `<script src="http…">`, 0 `<iframe>` and 0 ad-network or affiliate links on https://notthott.weedlun.me/ and https://notthott.weedlun.me/items/2589 (the only `affil` string is the footer legal disclaimer `Not affiliated with, endorsed by, or sponsored by Blizzard Entertainment`); nav has no auction-house, ads, login, or paid-tier links; all probed `/api/v1` endpoints return full JSON without any API key or payment gate (QA-62, SHA 23d3d6fc; QA-61, SHA 30c729ee). | **we already beat** | No ads/tracking/paid tiers |
| Companion addon | Addon + uploader | None | **skip** | Web-first; API for others to build |
| DPS sim / logs / replay / rankings | `/sim`, `/replay`, `/logs`, `/leaderboards` | None; no data | **skip** | Avoid liability/accuracy burden |
| Armory / live / journal | Battle.net + addon profiles | None; no accounts | **skip** | Avoid external API dependency |
| LFG / guild tools / recruit | Live (empty on the day) | None | **skip** | Network-effect features not our wedge |
| News / guides / blue tracker | Editorial + official tracker | None | **skip** | Not editorial; link official sources only if needed |

---

## 5. Feature menu (grouped)

Format: **user job → verdict → data backing (held / pending) → honest limits → effort/phase**. Effort: XS ≤ 1 day,
S 1–2 days, M 3–5 days, L > 1 week (rough; implementation estimates, not commitments). Phase: 1 = now/current wave,
2 = next after typed data/maps, 3 = data-dependent, 4+ = later/conditional. Held = measured in the pinned client
export or world v2 DB on 2026-12-22; pending = named stage-2 card/source not yet consumed.

### A. Lookup depth after the 5 live kinds

| Feature / job | Verdict | Data backing (held / pending) | Honest limits | Effort / phase |
| --- | --- | --- | --- | --- |
| **Zones** — "what is zone 44 and what is in it?" | Parity needed; carded `t_3d898332` | Held: `AreaTable` 1,421; world positive zone IDs 99/100 resolve; `QuestSort` 39 (983 quests); counts 3,260 quests / 7,520 NPCs / 4,896 objects; world v2 zone 44 = 36 quests / 118 NPCs / 58 objects | Zone 1585 missing from AreaTable; 1,321 areas have no world content; no map in this card | S / 1 |
| **Zone level ranges** — "what level is this zone?" | Wait-for-data (derived acceptable) | Pending: cjber Tweaks (`t_419e7b04`, zone ranges from Warcraft Wiki); or derive from quest/NPC levels (label as derived) | Every source is derived; ForeverDB labels theirs "estimate" | S / 2 |
| **Item sets** — "what is in set 201 and what are the bonuses?" | **Delivered** (QA round 14 GREEN `4636923`, PR #55; report `QA-UX-ROUND-14-ITEMSETS.md`; ask-intent lane QA-UX-ROUND-44 GREEN on deployed `59b17e1d`) | Live: `ItemSet` 545 (541 with slots); **`ItemSetSpell` 1,516 rows / 544 sets, 1,507 resolve `SpellName`, thresholds present** (new measurement; corrects `PAGES.md`'s "no bonus text" note); 237/541 sets fully nameable; `Spell` descriptions carry `$s1` templates; **ask-intent lane (QA-UX-ROUND-44 GREEN, report `docs/evidence/QA-UX-ROUND-44-ASK-INTENTS.md`, deployed `59b17e1d`, PR #200 merge `f8c7301b`):** omnibar/ask lane routes `item_set` — "what is in set 201 and what are the bonuses?" → 8 members + 3 bonus tiers with provenance trace; unknown set → explicit `not_found` | 304/541 sets have zero named members; bonus text is spell templates (resolve via §A spell tooltips or show raw + unresolved); no set-bonus values in `ItemSet` itself | S / 1 |
| **Dungeons / raids** — "what's in Deadmines, what level, how many players, where?" | Parity needed; carded `t_8ad85a71` (gated on zones) | Held: `Map` 81; `DungeonEncounter` 403 across 49 resolved maps (272/403 exact-name NPC matches flagged); **`GroupFinderActivity` 116 with MinLevel/MaxLevelSuggestion/MaxPlayers** (Deadmines ID 799, Map 36: 17–26, 5 players); `LFGDungeons` 76; entrance via world object spawns; loot absent (no `CreatureLoot`; only retail `ItemDisenchantLoot` 54/`ItemSalvageLoot` 527) | Loot/drop rates absent in client; boss↔NPC name match is derived, not identity; MapID 3002 has no Map row; custom/test maps need scope decision | M / 2 |
| **Dungeon loot / drop sources** — "what drops X?" | **Delivered** (QA round 40 GREEN, report `docs/evidence/QA-UX-ROUND-40.md`; live https://notthott.weedlun.me/items/14047) | Live: Polestar `item_source` records sources for 1,774 items (38,105 rows, partial, no sample size); EG Link `loot` player-recorded samples for 773 items (545 rows, 1–3 players, 409/482 base sources <10 windows); on item 14047: 750 designed / 744 with chance, page capped at 100; 69 recorded rows / 66 base sources; 395 item_source conflicts; oracle rules v1.3 | No client loot table; Polestar records sources for 1,774 items (38,105 rows, partial, no sample size); EG Link player-recorded samples for 773 items (545 rows, 1–3 players, 409/482 base sources <10 windows); 750 designed / 744 with chance on item 14047, page capped at 100; 69 recorded rows / 66 base sources; 395 item_source conflicts; rules v1.3 — honest-limits cell visible on the page; never present as complete | M / 3 |
| **Professions / skills** — "what does Engineering train and what recipes?" | Wait-for-data (partial lookup) | Held: `SkillLine` 154; `SkillLineAbility` 7,854 rows / 130 lines / 6,269 distinct resolving spells; `TradeSkillItem` 3,260 rows has only `ID`+`ItemLevel` (no skill link) | No recipe→skill link; no trainers/costs in client; pending cjber SkillUp (`t_419e7b04`: recipes, colours, costs, trainer routes) + EG Link trainers/vendors | M / 3 |
| **Vendors / trainers** — "who sells this / who trains this?" | **Delivered** (docs/evidence/QA-UX-ROUND-39.md + docs/evidence/QA-UX-ROUND-41.md GREEN, SHA `ab0feffef7a414264854713a1f365947c31067d94e0c80dbce40936fcaaa451`, PR #178; live https://notthott.weedlun.me/vendors, /trainers) | Live: https://notthott.weedlun.me/vendors, /vendors/66, /vendors/214954, /items/14047, /trainers, /trainers/927, /trainers/542, /spells/1020 (deployed feature SHA `ab0feffef7a414264854713a1f365947c31067d94e0c80dbce40936fcaaa451`, PR #178; reports `docs/evidence/QA-UX-ROUND-39.md` + `docs/evidence/QA-UX-ROUND-41.md`). Vendors: EG Link 68 vendors / 1,062 stock entries / 570 distinct items / 76 positions on 20 maps / 26 repair / 1 empty, 1–3 players per vendor, sparse sample not a census (vs 1,105 competitor-listed); prices client `ItemSparse.BuyPrice` primary, EG standing costs raw. Trainers (two tiers, never merged): EG 15 recorded trainers / 867 services / 703 distinct spells; cjber `class_trainers` 222 NPCs / 51 trainer sets / 216 set NPCs; union 417 = 222+216−21 overlap, 9 EG∩cjber | No client vendor/trainer table in the export; EG Link 68 vendors (1–3 players per vendor, sparse sample not a census vs 1,105 competitor-listed); prices client `ItemSparse.BuyPrice` primary, EG standing costs raw; trainers two tiers never merged (EG 15 recorded / 867 services / 703 distinct spells; cjber `class_trainers` 222 NPCs / 51 trainer sets / 216 set NPCs; union 417 = 222+216−21 overlap, 9 EG∩cjber); cjber fees/levels CMaNGOS server-derived low confidence, not client data; class list is class-level not per-NPC; 4/439 fee rows unresolved spell names | M / 3 |
| **Reputation** — "which faction and what rewards?" | Parity needed (partial) | Held: `Faction` 253; `FactionTemplate` 454; `ItemSparse.MinFactionID` 25 factions / 521 rows; world v2 `reputation_reward` 2,644 quests; Polestar rep rows 3,052 / 2,485 quests; **1,850 shared-quest conflicts** measured | No rewards-at-standing table; model conflict needs owner rule (Questie multi-faction list vs Polestar rows); 12 internal faction rows | M / 2–3 |
| **Mounts / pets / events / titles / consumables** | Wait-for-data / fold-in | Held (pinned 1.60.1.71619): `Mount` 144 (139/144 `SourceSpellID` resolve `SpellName`); `CharTitles` 41 (both unchanged from 71542); `Holidays` 23 / `HolidayNames` 16 / `HolidayDescriptions` 17; `Creature` 190 (137 beasts) + `CreatureFamily` 27; world NPCs for pets; consumables derivable from Item class/subclass; `AreaPOI` 372 | Mount/title rows measured on pinned 1.60.1.71619: `Mount` 144, `CharTitles` 41, unchanged from 71542, 139/144 `SourceSpellID` resolve `SpellName` — honest limit is "no acquisition/source text", not "unverified" (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §8 #2); events lack schedule semantics; pets need tameable flags; consumables need taxonomy + effect data | S each / 2–3 (pets/consumables) ; mounts/titles wait |
| **Spell tooltip resolution / effect breakdown** — "what does spell 21992 actually do?" | Beat opportunity / parity needed | Held: `SpellEffect` 44,526 rows (by `SpellID`), `SpellCastTimes` 73, `SpellCooldowns` 4,589, `SpellRange` 61, `SpellDuration` 137, `SpellRadius` 54, `SpellEffectNames` 342; `Spell` has only 5 columns (no cast-time index) | Need join keys/enums (SpellMisc etc.) mapped via WoWDBDefs `t_bf9ea66d`; unresolved vars must stay explicit; EG Link `tooltip_scan` 1,863 can cross-check | M / 2 |
| **Item stats / advanced filters** — "show level 30–40 plate chests with Strength" | Wait-for-data (filters partly held) | Held (pinned 1.60.1.71619): `ItemSparse` 25,305; basic filters (class/subclass/quality/level/slot) live in data; **8,577 rows carry a nonzero `StatPercentEditor_0`** (8,714 any slot; 8,574 `StatModifier_bonusStat_0>0`; 16,729 `-1`), **69 distinct stat indices** — not "stat pairs on 25,298 items"; `StatModifier_bonusAmount` absent from export columns though WoWDBDefs defines it; item 19019 carries four stat-index/value pairs (indices 3, 7, 51, 55) (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §8 #4) | Raw stat pairs need enum IDs + scaling curve to become display numbers; no verified formula in our layers; WoWDBDefs/EG Link pending | S–M / 2 (filters) ; stats wait |

### B. Ask-with-graphics + new intents

All intents are **deterministic** typed payloads; each needs **eval rows first** and a rendered view (table/SVG/map)
that degrades to HTML list without JS.

| Feature / job | Verdict | Data backing | Honest limits | Effort / phase |
| --- | --- | --- | --- | --- |
| **`area`** — "what can I do at 24 in Redridge?" / "what is here at 20–30?" | Beat (no competitor ask observed) | Held: world v2 quests (4,244; zone 44=36, level, side); `AreaTable` names; NPC/object counts; no new import | Level/side coverage depends on world layer (pin 69893); objective text missing for 648 quests; no coordinates in this view | M / 1–2 |
| **`locate`** — "where is quest 5's giver / where is X?" | Beat | Held: world spawns **7,958 NPC rows / 61,902 points + 4,933 object rows / 50,349 points** (spawn JSON keyed by zone id with `[x, y]` pairs); map tables (`UiMap` 60, `UiMapAssignment` 61, `UiMapXMapArt` 60, `UiMapArt` 144, `UiMapArtTile` 1,672, `WorldMapOverlay` 1,081, `WorldMapOverlayTile` 1,739, `AreaPOI` 372, `TaxiNodes` 101, `TaxiPath` 328, `TaxiPathNode` 10,965). Pending: maps brief `t_bdde2d30`, art spike `t_00336dc1`, Polestar `ui_map` frames 59 + world-yard spawns `t_888fc35f` | Spawn coords are zone-keyed pairs; 89 NPCs have a zone field not matching a spawn key (multi-zone); projection from coords to zone map must be verified; Questie pin run 69893 vs client 71542 | M / 2 |
| **`chain`** — "what is the chain for quest X / what comes before?" | Parity with guides + beat on ask | Held: world v2 `quest_relations` **6,447 rows / 11 types** (`pre_quest_single` 2,438, `next_in_chain` 1,931, `exclusive_to` 1,157, `breadcrumb` 220, `breadcrumb_for` 215, `in_group_with` 198, `pre_quest_group` 178, `child_quest` 43, `parent_quest` 41, `available_until_completed` 20, `available_starting_with` 6); pending Polestar `quest_prereq` 4,684 (mode all/any + breadcrumb) | Relations are sparse/incomplete for Forever-new quests; dynamic layers skipped in v2; render cycle-safe DAG with missing-edge honesty | S–M / 2 |
| **`compare.<kind>`** — "compare quest A and B / NPC A and B / set A and B" | Parity needed | Held fields for quests, NPCs, objects, zones, sets; existing compare.items/spells engine to generalise | Only compare shared available fields; missing shown per side; needs eval rows for each kind | S–M / 2 |
| **Drop sources** — "what drops X?" | **Delivered** (QA round 40 GREEN, report `docs/evidence/QA-UX-ROUND-40.md`; live https://notthott.weedlun.me/items/14047) | Live: Polestar `item_source` records sources for 1,774 items (38,105 rows, partial, no sample size); EG Link `loot` player-recorded samples for 773 items (545 rows, 1–3 players, 409/482 base sources <10 windows); on item 14047: 750 designed / 744 with chance, page capped at 100; 69 recorded rows / 66 base sources; 395 item_source conflicts; oracle rules v1.3 | No client loot table; Polestar records sources for 1,774 items (38,105 rows, partial, no sample size); EG Link player-recorded samples for 773 items (545 rows, 1–3 players, 409/482 base sources <10 windows); 750 designed / 744 with chance on item 14047, page capped at 100; 69 recorded rows / 66 base sources; 395 item_source conflicts; rules v1.3 — honest-limits cell visible on the page; never a completion claim | M / 3 |
| **Travel route** — "how do I get from X to Y?" | Wait-for-data | Held client `TaxiNodes` 101 / `TaxiPath` 328 / `TaxiPathNode` 10,965 (network topology, not boat timetables/walk times); pending SPF guidance spike `t_730fafaf` (flights/times, boats, zeppelins, portals), EG Link `flights` 518 | No walking router/nav mesh in repo (private Leffe maps per PLAN §16); timetable/crowd flight times need sample labels; no "fastest on foot" claim | M–L / 3 |
| **"What changed?"** — "what changed in this build / what's new in Forever?" | **Delivered** (QA-UX-ROUND-44 GREEN on deployed `59b17e1d`, report `docs/evidence/QA-UX-ROUND-44-ASK-INTENTS.md`; slice landed PR #200, merge `f8c7301b`) | Client-vs-PTR diff exists (`UPGRADE-DIFF-02-PTR`); **Classic Era export held** (1.15.9.71313, `docs/evidence/CLASSIC-ERA-EXPORT.md`) and Forever-vs-Era Diff v0 run (`docs/evidence/DIFF-V0.md`: `only_live` = new in Forever), but no page/badge ships it yet; pending build watcher `t_aeda4c65`, cascette-rs `t_69dfe8f9`; EG Link hotfixes 27,748 / item_hotfixes 10,740 (exact build), ForeverDB merged data; **ask-intent lane live (QA-UX-ROUND-44 GREEN, deployed `59b17e1d`):** ask intent `diff` — "what changed between Classic Era and Forever?" → pinned diff Forever 1.60.1.71619 vs Classic Era 1.15.9.71313, values independently verified against diff DB `diff-forever-1601-71619-vs-era-1159.sqlite` (5/5 kinds match), `/diff` pointer | Hotfix vs build must stay separate; PTR namespace never mixed; live and Era are different branch/build namespaces | M–L / 2–3 |
| **"Where do I buy/train X?"** | **Delivered** (docs/evidence/QA-UX-ROUND-39.md + docs/evidence/QA-UX-ROUND-41.md GREEN, SHA `ab0feffef7a414264854713a1f365947c31067d94e0c80dbce40936fcaaa451`, PR #178; live https://notthott.weedlun.me/vendors, /trainers) | Live: https://notthott.weedlun.me/vendors, /vendors/66, /vendors/214954, /items/14047, /trainers, /trainers/927, /trainers/542, /spells/1020 (deployed feature SHA `ab0feffef7a414264854713a1f365947c31067d94e0c80dbce40936fcaaa451`, PR #178; reports `docs/evidence/QA-UX-ROUND-39.md` + `docs/evidence/QA-UX-ROUND-41.md`). Vendors: EG Link 68 vendors / 1,062 stock entries / 570 distinct items / 76 positions on 20 maps / 26 repair / 1 empty, 1–3 players per vendor, sparse sample not a census (vs 1,105 competitor-listed); prices client `ItemSparse.BuyPrice` primary, EG standing costs raw. Trainers (two tiers, never merged): EG 15 recorded trainers / 867 services / 703 distinct spells; cjber `class_trainers` 222 NPCs / 51 trainer sets / 216 set NPCs; union 417 = 222+216−21 overlap, 9 EG∩cjber | No client vendor/trainer table in the export; EG Link 68 vendors (1–3 players per vendor, sparse sample not a census vs 1,105 competitor-listed); prices client `ItemSparse.BuyPrice` primary, EG standing costs raw; trainers two tiers never merged (EG 15 recorded / 867 services / 703 distinct spells; cjber `class_trainers` 222 NPCs / 51 trainer sets / 216 set NPCs; union 417 = 222+216−21 overlap, 9 EG∩cjber); cjber fees/levels CMaNGOS server-derived low confidence, not client data; class list is class-level not per-NPC; 4/439 fee rows unresolved spell names | M / 3 |
| **Answer views (the "with graphics" half)** | Beat | Held/served by front end: server-rendered SVG/CSS for chain DAG, level/zone bars, tables; map pins once maps v0 lands; no-JS fallback always present | No JS-generated graphics as sole content; every graphic has alt text + table; 390px check | S–M / 1–2 |

### C. Forever-specific differentiators

| Feature / job | Verdict | Data backing | Honest limits | Effort / phase |
| --- | --- | --- | --- | --- |
| **Forever-vs-Classic per-record badges / "New in Forever"** | Parity needed; open beat | Export held: Classic Era `1.15.9.71313` (`docs/evidence/CLASSIC-ERA-EXPORT.md`) and **Diff v0** measured against Forever 1.60.1.71542 (`docs/evidence/DIFF-V0.md`: `only_live` = new in Forever; `only_era`; `changed`; `unchanged`). Engine `diff_exports.py`; no badge/page ships yet. ForeverDB uses Classic 1.15.9.69722; Wowhead Forever has `Changes` already | Cross-build namespace rule (live vs Era) + badge/page slice; per-field diff must be reconcilable (row count arithmetic) like the PTR run | M–L / 3 |
| **Build-to-build changelog / buffs-and-nerfs** | Parity needed; open beat | Held: two pinned build-only exports (1.60.1.71542 CDN + 1.60.2.71567 PTR CDN) and `diff_upgrade.py`; build watcher `t_aeda4c65` pending | Live vs PTR must be separate products; we do not parse Blizzard forum prose (they do); "buff/nerf" classification is inferential unless values are numeric — start with raw deltas, not verdict labels | M / 2–3 |
| **Coverage + gap dashboard** — "what do we know, what is missing, from which layer?" | **exists (live)**; Beat | Live: `/coverage` + `/api/v1/coverage` (https://notthott.weedlun.me/coverage), QA-UX-ROUND-35 **GREEN** on deployed sha `4ea9b0ed` (build 1.60.1.71619, `retrieved_at` stated on-page); fix card `t_8a086b41` (dashboard v1), QA-signed via `t_2b82be9a` + `t_fbb7da02` / amy BLESS `t_0d876984` / land `t_62e35d1b` (PR #167). 100-cell kind×surface matrix (66 OK / 32 N-A / 2 MISSING), 100/100 page↔API parity cells; counts per 10 kinds (item 32,080 · spell 33,197 · quest 6,362 · npc 15,829 · object 14,716 · zone 1,421 · dungeon 47 · item_set 545 · faction 253 · reputation 253). Held: live manifest gaps (13 total / 6 open / 6 accepted / 1 tool limitation observed; `layers` block stale — see note below), `import_meta`, `gaps.py`, `PAGES.md` census; pending Polestar `index.json` 21 coverage counters + hashes, EG Link `lastCollectedOn` per dataset | Per-row source is absent in Polestar (layer-level only); coverage counters can be gamed if definitions change; build + retrieved_at now stated on-page; 2 `media_model` definition diffs (kind-level vs 3-record sample) stated, not hidden | S–M / 1–2 |
| **Corrections workflow v2** — "I found a wrong value, here is the source" | Beat / parity on public log | Held: `POST /corrections`, review queue `/admin/corrections`, append-only JSONL with audit_id; CORS GET/HEAD only; source form already server-rendered | Public corrections log (read-only) needs a policy for showing reviewer names/sources; no accounts means no reputation points; browser cross-origin POST is impossible by design | S / 2 |
| **Data-release changelog** — "what changed in the dataset, not the game?" | Beat | Held: `import_meta`, pinned commits/tags, Polestar `CHANGELOG.md`/release tags, hash checks; re-pin cadence is an owner decision | Needs a written data-release id shown in manifest + pages; no public data release yet | S / 1–2 |
| **Multi-layer conflict views** — "QuestieDB says X, Polestar says Y, client says Z" | Beat (no comparable view observed) | Measured in `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md` §8: 77 ours-only quests removed by Polestar; 7 title conflicts; 1,850 rep conflicts; 24 giver / 13 finisher conflicts; 360 NPC level-range differences; 23 object quest-link conflicts; 1,652 item-name differences (vs our pre-correction raw, not independent); 2,812/2,812 shared item reward pairs identical; 648 objective-text gap unchanged; Polestar adds typed objectives for 2,621 shared quests (466 of the 648) | **No per-row source in Polestar**; many shared values derive from QuestieDB itself (not independent validation); 5 owner decisions **ruled 2026-12-22** (`PLAN.md` §17, `ORACLE.md` rules v1 — synthesis, not option menus); do not merge silently | M / 2 |
| **Observed bug to fix while touching manifest:** live `/api/v1/manifest` says `layers.world: "not_wired"` while `/api/v1/quests/5` and `/api/v1/npcs/1` return 200 with world data (V 2026-12-22) | Bug | server manifest code | Small honesty fix; include when wiring layers | XS / 1 |

### D. Tools

| Tool / job | Verdict | Data backing | Honest limits | Effort / phase |
| --- | --- | --- | --- | --- |
| **Checklist / tracker (localStorage)** — "tick off quests in this zone / this chain" | Parity needed | Held quests/NPCs/objects; pure client-side storage; no accounts | Local to one browser; no sync; must show "stored on this device only"; clear-all; works without JS? — checklist needs JS, provide print/table fallback | S / 1–2 |
| **Embeddable tooltip + JSON API** — "put a Notthott tooltip on my site / call the API" | Beat on terms; parity needed on kinds | Live: `/api/v1/openapi.json` (34 paths measured on deployed ff53bd4 2026-12-28); API GET/HEAD; `/api/v1/search`, items/spells/quests/npcs/objects/reputation; **browse filters API-addressable since `ab674db` (PR #97, QA-27 PASS)** — `/api/v1/quests?zone=&level_min=&level_max=&side=&level_unknown=&page=&page_size=` and `/api/v1/items?quality=&slot=&class=&level_min=&level_max=&page=&page_size=`, same predicates/400s as HTML (https://notthott.weedlun.me) except documented `/api/v1/items` `class`, which is currently ignored on `ff53bd4` (`total` 32,104 vs HTML 2,737 for `class=9` — see §2.1 `/items`); other unknown filter params ignored (`filters:{}` echoes it) — noted 2026-12-23; icon sidecar | No write methods; CORS GET/HEAD only; no robot/abuse scaling; version the API; embed widget needs caching and a no-referrer policy | S–M / 1–2 |
| **Public OpenAPI endpoint** — "where is the spec?" | Beat | `toolkit/openapi.yaml` exists; serve at `/api/v1/openapi.json` or `/openapi.yaml` | Keep spec and contract tests in sync (existing OpenAPI contract tests) | XS / 1 |
| **Search filters/query page** — "filter items by slot/level/quality; quests by zone/level/side" | Parity needed | Held ItemSparse fields; world quests zone/level/side; existing search tiers | Stats need verification; no infinite scroll (SSR pagination); show caps/totals honestly | S–M / 1–2 |
| **Travel planner (web)** | Wait-for-data | Client taxi network + SPF `t_730fafaf` + EG Link flights; no walking mesh | Same as B travel; no ETA claim beyond sourced times | M–L / 3 |
| **Class/talent calculator** | Wait-for-data | Held `Talent` 432 / `TalentTab` 27 at pinned 1.60.1.71619: `TalentTab.ClassMask` nonzero on all 27 tabs (9 classes × 3), Tier 0–6 / Column 0–3, all 432 carry ≥1 rank spell; `SpellRank_0..4` 432/347/252/164/162 rows → **1,357 rank spell ids, 518 resolve `SpellName`**; **65 prereq rows** (`PrereqTalent_0>0`, 39 with rank); **16 rank-0 ids absent from the export**; 0 descriptions and `ClassID` 0 are correct; pending EG Link `talent_scan` 3,929, WoWDBDefs `t_bf9ea66d`, and `world:blizzardapi` static 70399 (652 talent details / 36 trees, 347 spell-id overlap, 4-build gap); WoWhead/ForeverDB already have calculators (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §8 #5) | Tree coordinates, tab class masks and 65 prereq edges are in the client; blocker is rank-spell name resolution (518/1,357) and missing descriptions (spike SP4); high effort; demand unmeasured | L / 4+ |
| **Gear planner / stat weights** | Wait-for-data / owner call | Held items + raw stat pairs (§5A L385: 8,577 rows with a nonzero `StatPercentEditor_0`, 69 stat indices; no verified scaling/enums); no sim; Forever Leveling BiS derived and licence unverified; ask spec defers stat-weighted "best" until a metric exists | **No honest metric exists in our layers.** A per-spec weight/BiS planner would require an owner-accepted, published metric with provenance; the honest part (item stat display/filters) is §5A L385 and one spike away; "Best" without a metric violates ask rules (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §6 R13) | L / 4+ |
| **Discord bot** | Skip for now | Our API is enough; someone else can build it | Uptime/moderation/abuse; not core reference | — / 4+ |
| **Data release watcher** | Enabler (not user-facing) | Cards `t_aeda4c65` (build watcher), `t_69dfe8f9` (cascette-rs) | Needs CDN/product version checks; no keys for listing claimed in `docs/evidence/TOOLS-LANDSCAPE.md` but unverified | M / 2 |
| **RSS/Atom for data releases and diffs** | Parity later (ForeverDB has a news feed; we would feed data changes, not news) | Diff outputs | No editorial feed; only structured release notes | S / 3 |

### E. What we deliberately will NOT build (owner directive #4)

| Not building | Why (reason) | What we do instead |
| --- | --- | --- |
| **DPS simulator / downrank calculator** | No verified sim model; public corrections log shows how wrong sims get (15–45% under logs, 22 items double-counted); ongoing tuning liability | Ship raw spell effect values with provenance; leave sim to specialists (wowsims etc.) |
| **Combat-log replay / logs / rankings / leaderboards** | Requires uploads, accounts, storage and player data; accuracy and privacy burden; not reference data | Open API so the community can build tools; no player data |
| **Armory / live character profiles / journal** | Requires Blizzard Battle.net API, accounts, retention rules; Blizzard terms limit redistribution; not our wedge | Free record pages; self-host for guilds |
| **LFG / group finder** | Empty without network effect (`/lfg` empty on the day); needs accounts/moderation | Link out? No; keep reference read-only |
| **Guild tools / calendar / soft reserves / loot log / recruitment** | Accounts, roles, notifications, Discord/email integration; big product surface | Self-hostable record pages + data API |
| **Uploader / companion addon** | Needs in-game code, distribution, recording consent; our world layer comes from open datasets | Consume open datasets (Polestar, EG Link, cjber) |
| **Paid API / ads / affiliate / auction-house data** | Owner decided zero paid tiers/no ads; auction data comes from Blizzard terms and needs accounts | Free OpenAPI API; self-host; no tracking |
| **Gold-farm / bot / RMT pages** | Not a reference feature; invites abuse/ToS problems | None |
| **News / blue tracker / editorial guides / tier lists / lore** | Editorial, time-sensitive, subjective or needs credentials; not measured data. Lore: editorial, not a reference dataset — only client `ChrRaces.LoreDescription_lang` 34/58 held (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §6 R9) | Data-release changelog + official-source links only when needed |
| **Macro database / class how-to guides / BiS recommendations (for now)** | Editorial or requires a verified metric; unmeasured demand; ForeverDB already has these. Macros: editorial/player-generated, out of scope (same class as guides); BiS: no honest metric exists in our layers (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §6 R11, R13) | Structured facts + Ask; revisit BiS only with a published metric |
| **Comments / forums / community points / user profiles** | Moderation, spam, PII, accounts; not needed for trust | Structured corrections + public audit log |
| **Map drawing / party sync / nameplate overlays** | In-game interaction we cannot do in a web page; needs accounts/rooms | Zone map pins + table fallback; embeddable map later (dream list) |
| **Bulk export / asset packs / Blizzard art in repo** | Owner rule (`notthott` skill); 404 paths; art sidecar display-only | Free API for reasonable queries; self-host data pipeline |
| **Achievements / verified talents / mounts pages (now)** | Client residue — **partly challenged 2026-12-23 (skip kept)**: `Mount` 144 and `CharTitles` 41 are measured in the pinned 1.60.1.71619 export, identical to 71542, 139/144 `SourceSpellID` resolve `SpellName` — tier-0 client rows, no longer "residue unverified" (mounts/titles lists closable-from-held; honest limit is no acquisition/source text); `Achievement` 493 (394 described, 53 categories, no world/quest reference) and verified talents (rank-spell resolution 518/1,357, §5D L425) remain residue (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §7 #1, §8 #2) | Skip kept — achievements/verified talents stay out until a live-client or official oracle verifies them; mounts/titles are measured tier-0 client rows (no acquisition/source text) pending the owner client-residue call (`docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §9 #3) |

---

## 6. Recommended next 6 features (ordered; rank = gap closure × attack on a ForeverDB weakness)

Scores: **Gap** 1–5 (how much of the expected ForeverDB baseline this closes), **Attack** 1–5 (how directly it
exploits a verified ForeverDB weakness: recording/Classic fallback, single merged truth, closed pipeline/paid API,
missing ask/conflicts). Score = Gap × Attack. Tie-break: dependency readiness (held data/carded prerequisite).
Each item names the **smallest first card** (checkable), **data held vs pending spike**, **demand evidence needed**
and **owner decisions**.

| Rank | Feature | Gap | Attack | Score | Why this order |
| --- | --- | --- | --- | ---: | --- |
| 1 | **Maps v0 on zone pages** | 5 | 4 | 20 | Biggest visible parity gap; data is already held (112k spawn points + map tables); attacks Classic-spot pins via layer-tagged pins + no-JS table |
| 2 | **Visible layered world (`world:polestar` + conflict panels)** | 4 | 5 | 20 | Converts the provenance moat into a visible surface; import is measured/carded; attacks single merged truth + Classic fallback dependence |
| 3 | **Ask-with-graphics `area` intent** | 4 | 5 | 20 | Unique wedge (no competitor ask observed); needs no new data; proves deterministic answer + graphic + eval-first |
| 4 | **Quest guide + checklist v1** | 5 | 3 | 15 | Closes ForeverDB's strongest content surface; attack rises to 4 if EG Link (`t_8c949926`) confirms exact-build quest text/rewards |
| 5 | **Open Diff v0 + data-release page** | 3 | 4 | 12 | Parity on "what changed" (they and Wowhead have it); attacks their closed/curated diff with an open, pinned, all-table diff + API |
| 6 | **Free API + embeddable tooltips + public OpenAPI** | 3 | 4 | 12 | Attacks paid API/watermark/no self-host; quick, mostly held; grows the ecosystem around the reference |

### 6.1 Maps v0 on zone pages

- **Smallest first card:** `/zones/44` (Redridge Mountains) renders the client zone map (art served from the
  display-only sidecar outside the repo) with pins for **quest givers first** (derived from world quest givers in zone
  44) plus a plain table of every pin (name, kind, zone-percent coords, layer pin), and a "not all pins shown" rule
  for >20. Label art `client 1.60.1.71542 (display-only)` and pins `world:questie 5a68449a (target 1.60.1.69893)`.
  Works at 390px, works with JS disabled, no map tiles/art in git. Unknown zone → 404; zone 1585 → explicit
  `area_not_in_client_table`; tests for pins/counts; QA persona task "find quest giver X on the Redridge map".
- **Data held:** `AreaTable` 1,421; `UiMap` 60, `UiMapAssignment` 61, `UiMapXMapArt` 60, `UiMapArt` 144,
  `UiMapArtTile` 1,672, `WorldMapOverlay` 1,081, `WorldMapOverlayTile` 1,739, `AreaPOI` 372, `TaxiNodes` 101,
  `TaxiPath` 328, `TaxiPathNode` 10,965; world v2 spawns **7,958 NPCs / 61,902 points** and **4,933 objects /
  50,349 points**; zone 44 = 36 quests / 118 NPCs / 58 objects. Caveat: 89 NPCs have a zone field whose key is not
  in their spawn JSON (multi-zone) — render by spawn key, not only the zone column.
- **Pending:** maps+graphics brief `t_bdde2d30` (projection/art rules), map art/projection spike `t_00336dc1`,
  `world:polestar` import `t_888fc35f` (world-yard spawns + 59 `ui_map` frames, +185 NPC / +143 object spawn fills),
  and Polestar confirms/upsets our zone-% interpretation.
- **Demand evidence needed:** QA task on the deployed page (no eval row; this is a page/tool feature).
- **Owner decisions:** which pin layers in v0 (quest givers only vs +innkeepers +flight masters +dungeons); whether
  the sidecar is reachable from the demo (existing icon-sidecar pattern); coordinate wording ("zone map %, from
  world layer, not in-game yards").

### 6.2 Visible layered world: `world:polestar` + conflict panels

- **Smallest first card:** (a) run the already-carded `world:polestar` import `t_888fc35f` at pin `data-v2026.12.1`
  / `ca47a794…` (private sqlite, provenance columns, NOTICE); (b) on quest detail, add a conflict block for a small
  set of sample IDs selected by real criteria (one rep-conflict quest, one of the 77 ours-only/removed quests, one of
  the 7 title-conflict quests, one quest whose giver/finisher conflicts) showing **both values + layer chips + builds**
  and never overriding; (c) tests proving no silent preference and honest "Polestar has no row" states.
- **Data held:** world v2 (4,244/10,119/6,645/14,889; 6,447 relations; 2,978 item-reward rows; 2,644 rep quests;
  648 objective-text nulls). Polestar measured: 15 tables / 230,774 rows / 14.5 MB; 6,065 quests; 6,053 starts;
  5,990 ends; 6,114 typed objectives; 4,684 prereqs; 6,058 rewards; 15,310 NPCs; 10,917 objects; 99,745 spawns;
  26,039 items; 38,105 item sources (1,774 items, 26,525 with chance); 59 `ui_map` frames; 3,290 mechanics; 2,345 steps.
  Conflicts: 77 removed quests; 7 titles; 1,850 rep; 24/13 giver/finisher; 360 NPC level; 23 object links; 1,652 item
  names vs our pre-correction raw (not independent); shared item rewards 2,812/2,812 identical; 648 text gap stays.
- **Pending:** import `t_888fc35f` (ready); wiring `t_2a1bd3d0` (gated on `t_253fb08a` + `t_888fc35f`); owner rules **ruled 2026-12-22** (`PLAN.md` §17, `ORACLE.md` v1): synthesis one-value-per-field, rep multi-faction primary, typed objectives + text fallback, CC BY own layer included, re-pin every data release.
- **Demand evidence needed:** QA task "show me where QuestieDB and Polestar disagree for quest X"; add ask eval row
  later if a `which source` question is exposed.
- **Owner decisions:** the five Polestar rulings **ruled 2026-12-22** (see above). Still open: whether the conflict panel is visible by default or behind a
  "sources" disclosure on 390px.

### 6.3 Ask-with-graphics `area` intent

- **Smallest first card:** add **12 eval rows first** (zone+level, zone only, unknown zone, level out of range,
  ambiguous zone name, uncued "what's in Redridge", existing-intent regression pairs); implement deterministic
  `area` intent over world v2 quests + `AreaTable` (e.g. zone name/ID + level band → quests whose level band overlaps,
  side/faction if known, counts); return a typed `view: "area"` payload; render a table (title, level, side, giver,
  provenance chip) plus a simple server-rendered bar/summary graphic (quest count by level band) that degrades to the
  table; honest gaps (`objective_text` missing, no giver/finisher); tests + `run_ask_eval.py` green; 390px QA task
  "what can I do at 24 in Redridge?".
- **Data held:** world v2 quests (4,244; zone 44 = 36), level, side/giver/finisher, zone ids; AreaTable names; no
  new import. Sample eval expectations must be generated from raw SQL (not hand-picked), per the repo rule.
- **Pending:** none for v1; maps v0 adds pin/`locate` synergy later; `world:polestar` adds xp/side/races/classes for
  richer filters.
- **Demand evidence needed:** the 12 eval rows **are** the evidence; until they exist and pass, don't call it wanted.
- **Owner decisions:** view shape (table + bar summary now vs wait for map); whether to answer with a single zone or
  suggest neighbouring zones when zero matches (recommend honest zero + 2 suggestions as chips).

### 6.4 Quest guide + checklist v1

- **Smallest first card:** extend `/quests/{id}` with a **guide/checklist section** for 5 sample quests chosen by
  criteria (one with item rewards, one chain of ≥4 via `next_in_chain`, one of the 648 null-objective-text quests, one
  with Polestar typed objectives/steps after import, one dungeon quest): ordered objective list (text where present;
  typed target/count from Polestar; explicit "no objective text" state), typed rewards (item/choice/rep/money), prerequisite
  chain (all/any + breadcrumb), giver/finisher kinds (NPC/object/item), "Show on map" link to the zone page, and a
  localStorage checklist ("saved on this device only", clear-all). Every field layer-tagged; no accounts; tests + QA
  task "follow the checklist for quest X".
- **Data held:** world v2 (`quest_rewards` 2,978, `related_quests_items` 238, `start_items` 206,
  `objectives_text_lines` 3,654, `objectives` 2,613, `reputation_reward` 2,644, `source_item_id` 1,025,
  `required_source_items` 115, `quest_relations` 6,447); client `QuestV2` has only 3 columns (6,715 IDs; no text).
- **Pending:** `world:polestar` import `t_888fc35f` (typed objectives 6,114 rows; steps 2,345 / 1,649 quests;
  mechanics 3,290; prereq all/any; start/end kinds); EG Link `t_8c949926` **in flight** — `quests.enUS` 5,378,
  `quest_scan` 6,557, `quests text/objectives/rewards`, `quest_prerequisites` 1,450, exact build 1.60.1.71542, CC BY
  4.0, player/server-recorded (not an oracle). No findings on disk at write time.
- **Demand evidence needed:** QA persona task on one quest guide; add eval rows for `chain` later.
- **Owner decisions:** which quest text source becomes display text (Questie v2 vs EG Link if its spike verdict is
  consume); whether Polestar's prose steps (CC BY 4.0) are quoted verbatim with attribution or only used as
  structure; checklist scope (quest / zone / chain).

### 6.5 Open Diff v0 + data releases

- **Smallest first card:** publish a read-only `/changes` page + `/api/v1/changes` from the existing build-only diff
  between `wowf` 1.60.1.71542 and PTR 1.60.2.71567 (`toolkit/validation/UPGRADE-DIFF-02-PTR.md`, artifacts
  `/home/ian/wowf-ptr-1.60.2/…`): table list with 142/1,160 changed tables, row added/removed/modified and cell counts,
  build keys, definitions commit, explicit "live 1.60.1.71542 vs PTR 1.60.2.71567 — separate products, build-only
  (hotfixes not applied)" banner, the `SpellCastTimes` definitions-gap note, and the hotfix-row explanation
  (94,580→0 across the build-only boundary). The Classic Era export landed (`docs/evidence/CLASSIC-ERA-EXPORT.md`,
  1.15.9.71313) and Diff v0 is measured (`docs/evidence/DIFF-V0.md`), so the next slice can show "New in Forever" badges on the
  diff's `only_live` verdicts (build watcher `t_aeda4c65` / cascette-rs `t_69dfe8f9` still pending).
- **Data held:** `diff_upgrade.py`, `diff_exports.py`, verify script, three pinned private exports (71542 CDN,
  71567 PTR CDN, Classic Era 1.15.9.71313), two reports (`UPGRADE-DIFF-02-PTR.md`, `docs/evidence/DIFF-V0.md`) and the Era diff
  sqlite; `diff_exports.py` for any pair. Build watcher card `t_aeda4c65` ready.
- **Pending:** build watcher `t_aeda4c65`; cascette-rs `t_69dfe8f9`; a badge/page slice on top of Diff v0
  (Classic Era export `t_a73ed88c` landed — `docs/evidence/CLASSIC-ERA-EXPORT.md`).
- **Demand evidence needed:** QA task "what changed in the PTR?"; add ask row for `what changed` only when a
  per-record diff exists.
- **Owner decisions:** is PTR data allowed on the live site behind a namespace label? publish raw per-record JSON or
  table/cell aggregates only (it is Blizzard data, outside repo)? (Classic Era acquisition ruled and landed:
  `t_a73ed88c`, `docs/evidence/CLASSIC-ERA-EXPORT.md`; what the Era diff itself may publish is still open — see `PLAN.md`.)

### 6.6 Free API + embeddable tooltips + public OpenAPI

- **Smallest first card:** (a) serve the OpenAPI spec publicly (`/api/v1/openapi.json`, generated from
  `toolkit/openapi.yaml`; currently 404); (b) build `/embed/tooltips.js` + `/embed` docs page for the 5 live kinds
  (links carry `data-notthott="item:19019"` etc.; fetches same-origin JSON on hover/focus, no cookies/analytics, no
  key; 390px/tap and keyboard behaviour; CORS GET/HEAD only; cache headers); (c) 6 contract tests (spec route, embed
  script content-type, tooltip JSON for each kind, 404 unknown ID, no write methods). Update `docs/evidence/SELF-HOST.md` with an
  embed example.
- **Data held:** `openapi.yaml` 9 paths, server routes (5 kinds + search + ask + manifest), icon sidecar, manifest
  provenance; corrections endpoint is same-origin POST only.
- **Pending:** none; extend kinds as lookup depth lands.
- **Demand evidence needed:** QA task embedding the script on a local test page; no eval rows (not an answer path).
- **Owner decisions:** which kinds in v0 (items/spells/quests/NPCs/objects), required attribution/source link text,
  API rate policy (recommend none by default; document self-host limits), versioning promise (`v1` frozen; additive
  only).

---

## 7. Out of scope (what this brief does not do)

- No code, schema, OpenAPI, eval CSV, importer, page or map changes; no new kanban cards (orchestrator cuts after
  review); `PLAN.md` and `PAGES.md` untouched.
- No implementation of any of the "not copy" features and no costed estimate for the skipped products.
- No participation in the `world:polestar` conflict-display decisions or the five open owner rulings; proposals only.
- No claim that "wanted" is proven for anything beyond items/spells; competitor breadth is a demand prior.
- No new Forever-vs-Classic analysis in this brief: the Era export (`docs/evidence/CLASSIC-ERA-EXPORT.md`) and Diff v0
  (`docs/evidence/DIFF-V0.md`) landed after it, and this brief's Diff section covers only the measured live-vs-PTR dry-run.
- No verification of Wowhead features not fetched today (comments, model viewer, item comparison) — listed as not
  re-verified, not as facts.
- No legal re-argument: owner risk acceptances (`OWNER-RISK-*`, `PLAN.md` §7/§10) stand; art/map tiles stay
  display-only outside the repo.

## 8. Open decisions (as of 2026-12-23)

1. **Polestar conflict policy — RULED 2026-12-22 (PLAN.md:358 'One synthesised value per field'; PLAN.md:361 reputation v2 primary; PLAN.md:330/332 CC BY own layer, re-pin each release; ORACLE.md:90-91 typed objectives)** (`ORACLE.md` rules v1): synthesis with one
   value per field (not option menus); reputation display = our multi-faction list primary; objectives = typed
   structure + text fallback; CC BY 4.0 own layer in scope; re-pin every data release. (Was "5 rulings in
   `docs/evidence/GOAL-NEXT.md`" — superseded.)
2. **Map art/projection boundary:** confirm sidecar-hosted client map art (same pattern as icons), which pin layers
   ship in v0, and coordinate wording. (open as of 2026-12-23)
3. **PTR on the live site:** may `/changes` expose the 1.60.2 PTR diff behind a visible product/namespace switch? RULED 2026-12-23 — internal-only (PLAN.md:336): live-vs-PTR stays internal-only; live-to-live diffs publishable.
4. **Classic Era export acquisition — RULED 2026-12-22 (PLAN.md:344, Classic Era 1.15.x export acquisition approved t_a73ed88c):** ruled and landed (`t_a73ed88c`, `docs/evidence/CLASSIC-ERA-EXPORT.md`,
   1.15.9.71313; Diff v0 in `docs/evidence/DIFF-V0.md`). Remaining: the badge/page slice and live-vs-Era namespace display
   (never mixed, `docs/evidence/SERVED-DATA-BRIEF.md` F9); what the Era diff publishes follows the `PLAN.md` ruling.
5. **EG Link consume scope (when `t_8c949926` lands):** if consume, which datasets become display layers vs
   cross-checks; recorded-server data must carry row-level confidence labels. (open as of 2026-12-23)
6. **Quest text/display precedence:** Questie v2 text (+ Polestar typed structure) vs EG Link exact-build text
   (CC BY 4.0, recorded) — and whether Polestar's CC BY prose steps are displayed. (open as of 2026-12-23)
7. **Free API policy:** no key / no rate limit? versioning promise? attribution string? embed scope (5 kinds)? (open as of 2026-12-23)
8. **Miss telemetry:** privacy-safe aggregate zero-result counter outside the path-only access log (`PAGES.md` §7 #7)
   — still needed to notice demand beyond eval rows. (open as of 2026-12-23)
9. **Demand proof rule for "wanted":** confirm features without an eval row or QA task stay labelled "demand prior"
   and are not presented as user-requested. (open as of 2026-12-23)
10. **Manifest layer status fix:** approve fixing/removing the stale `layers.world: not_wired` field (observed while
    world routes return 200). (open as of 2026-12-23)

## 9. Smallest first slice (one card proof)

**Ask `area` with graphics** (§6.3) is the smallest card that proves the whole beat strategy end to end with **zero
new imports**: 12 eval rows → one deterministic `area` intent → one typed answer payload → one server-rendered
view (table + level-band summary graphic) → provenance chips → 390px/no-JS → QA task "what can I do at 24 in
Redridge?". It touches the unique wedge (no competitor ask observed), exercises the eval-first rule, and its
acceptance is checkable (eval rows pass; `/api/v1/ask?q=…` returns structured answer with `view: area`; unknown zone
is explicit; missing objective text renders as a gap). If the owner wants the visible page gap closed first, the
**zone 44 map v0** card (§6.1) is the smallest page proof; it is slightly larger because it depends on the maps brief
and art sidecar. Do not start both as one card.

---

## Appendix A — competitor URLs fetched/checked 2026-12-22 (V)

- ForeverDB: `https://foreverdb.net/` · `/about` · `/verify` · `/changes` · `/sitemap.xml` · `/sitemap-pages.xml` ·
  `/items` · `/spells` · `/sets` · `/set/201` · `/quests` · `/quests/redridge-mountains` · `/item/19019-thunderfury-blessed-blade-of-the-windseeker` ·
  `/dungeons` · `/dungeon/36-deadmines` · `/maps` · `/maps/1433-redridge-mountains` · `/pets` · `/trainers` · `/vendors` ·
  `/reputation` · `/legacy` · `/gear` · `/travel` · `/datamine` · `/changelog` · `/embed` · `/armory` · `/logs` ·
  `/lfg` · `/guild-tools` · `/developers` · `/help/api-limits-and-billing` · `/corrections` · `/finds`.
  HTTP 200 sweep on 53 paths: `/items /spells /sets /quests /dungeons /pets /mounts /events /professions /camping
  /consumables /vendors /reputation /races /trainers /titles /maps /datamine /finds /changelog /changes
  /buffs-and-nerfs /classes /guides /veterans /lore /legacy /gear /sim /travel /planner /replay /macros /addon
  /uploader /armory /guild-tools /lfg /embed /discord /logs /news /leaderboards /guilds /community /raids /bis
  /tier-lists /developers /help/api-limits-and-billing /about /verify /corrections`.
- Wowhead: `https://www.wowhead.com/classic` · `/classic/items` · `/classic/spells` · `/classic/quests` · `/classic/npcs` ·
  `/classic/zones` · `/classic/talent-calc` · `/classic/guides` · `/classic/item-sets` · `/classic/factions` ·
  `/classic/professions` · `/classic/skills` · `/classic/dungeons` (404) · `/classic/raids` (404) · `/classic/mounts` (404) ·
  `/forever` · `/forever/items` · `/forever/spells` · `/forever/quests` · `/forever/zones` · `/forever/talent-calc` ·
  `/forever/item-finder` (redirected to `/forever/items/finder`).
- OpenMap: `https://github.com/openmap-world/openmap` and raw `README.md` (`main`).
- Polestar: `https://polestar.guide/docs/players/what-it-is` (updated 2026-12-13) · `/docs/players/features` ·
  `https://polestar.guide/guides` · repo `https://github.com/Polestar-Guides/polestar` (docs/README; detailed pins in
  `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md`).

## Appendix B — local measurements run 2026-12-22 (V; counts only)

- Client export `wowf-1.60.1.71542.sqlite`: `Item` 32,080; `ItemSparse` 25,300; `ItemSet` 545; `ItemSetSpell` 1,516 / 544
  sets / 1,507 `SpellName` resolves; `Spell` 33,188; `SpellName` 33,191; `SpellEffect` 44,526; `SpellCastTimes` 73;
  `SpellCooldowns` 4,589; `SpellRange` 61; `SpellDuration` 137; `SpellRadius` 54; `SpellMisc` present (columns not yet
  mapped); `Map` 81; `DungeonEncounter` 403; `GroupFinderActivity` 116 (Deadmines ID 799: MinLevel 17, Max 26,
  MaxPlayers 5); `LFGDungeons` 76; `AreaTable` 1,421; `AreaPOI` 372; `Faction` 253; `FactionTemplate` 454; `SkillLine` 154;
  `SkillLineAbility` 7,854; `TradeSkillItem` 3,260 (cols `ID`, `ItemLevel` only); `Holidays` 23 / `HolidayNames` 16;
  `Mount` 144; `CharTitles` 41; `Creature` 190; `QuestV2` 6,715 (cols `ID`, `UniqueBitFlag`, `UiQuestDetailsThemeID`);
  `UiMap` 60; `UiMapAssignment` 61; `UiMapXMapArt` 60; `UiMapArt` 144; `UiMapArtTile` 1,672; `WorldMapOverlay` 1,081;
  `WorldMapOverlayTile` 1,739; `TaxiNodes` 101; `TaxiPath` 328; `TaxiPathNode` 10,965. No creature/NPC loot table
  (`ItemDisenchantLoot` 54 / `ItemSalvageLoot` 527 are retail-shaped stubs).
- World v2 `world-questie-5a68449a377a-v2.sqlite`: quests 4,244; npcs 10,119 (7,958 with spawn JSON, 61,902 points);
  objects 6,645 (4,933 with spawn JSON, 50,349 points); items 14,889; quest_relations 6,447 (11 types); quest_rewards
  2,978; related_quests_items 238; start_items 206; objectives_text_lines 3,654; objectives 2,613; reputation_reward
  2,644; source_item_id 1,025; required_source_items 115; 648 quests with NULL `objective_text`; zone 44 = 36 quests /
  118 NPCs / 58 objects; 89 NPCs whose `zone` value is not a key in their spawn JSON.
- Live demo checks: `/api/v1/manifest` 200 (gaps 13 total / 6 open / 6 accepted / 1 tool limitation; layers client
  available, api not_wired, world not_wired, derived available); `/api/v1/search?q=thunderfury` 200; `/api/v1/ask?q=…`
  200; `/api/v1/items/19019` 200; `/api/v1/quests/5` 200; `/api/v1/npcs/1` 200; `/api/v1/zones/12` 404;
  `/openapi.yaml` 404; `/corrections` 200.
- Reports read: `PAGES.md`, `docs/evidence/TOOLS-LANDSCAPE.md`, `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md` (esp. §8–11),
  `docs/evidence/WORLD-LAYER-SPIKE-V2.md`, `docs/evidence/ASK-ENGINE-SPIKE-SPEC.md`, `PLAN.md` §15–16, `GOAL.md` (standing goal),
  `docs/evidence/GOAL-NEXT.md` (superseded 2026-12-23),
  `toolkit/validation/UPGRADE-DIFF-02-PTR.md`.

*End of brief. No code, schema, OpenAPI, eval CSV, PLAN.md or PAGES.md line was changed. Next step: owner rules the
open decisions (§8), picks the next six, then the orchestrator cuts cards — start with the smallest first slice in §9.*
