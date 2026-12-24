# HELD-DATA-PARITY-BRIEF — held-data parity surfaces v1

**Date:** 2026-12-23
**Task:** `t_28d474d2` · **Owner:** fry · **Type:** docs-only brief (no code, no cards, no data changes, no assets)
**Base:** `origin/main` `eb0605c` (worktree branch `docs/held-data-parity-brief-t_28d474d2`)
**Live measured:** `https://notthott.weedlun.me`, manifest code `5be1bd1`, build `1.60.1.71619`, build key `2544a6cbf19971cf97258bcc87b3285c`
**Status:** scoping brief + acceptance criteria. This file is the only file written. No cards created.
**Scope:** four held-data surfaces — drop sources, vendors, trainers, zone level ranges — that unblock four FEATURES.md wait-for-data rows.

---

## 1. Verdict

The data for all four surfaces is held, pinned and measured; none of it is complete, and every surface must say so before it claims parity.

1. **Drop sources** — `world:polestar.item_source` 38,105 rows / 1,774 distinct items / 26,525 with `chance`; `world:eglink.loot_sources` 545 rows (482 base sources, 1,513 base-item pairs, 773 items) with recorded window counts. This is a *recorded / designed* source list, never a completion claim: the client export has no loot table (`CLIENT-COVERAGE.md` line 203, "Confirmed client gap"). Displays must carry per-row layer/source and the sample size where one exists (EG Link windows/players); Polestar has no sample size and must say so rather than inventing one.
2. **Vendors** — `world:eglink.vendors` 68 rows / 1,062 stock entries / 570 distinct items / 76 recorded positions. A sparse player-recorded sample (1–3 players per vendor), CC BY 4.0, not a vendor census. Page copy must not imply the 68 rows are complete (ForeverDB's listed 1,105 is a competitor count, not ours).
3. **Trainers** — `world:eglink.trainers` 15 rows / 867 services / 703 distinct spells (observed, CC BY 4.0), plus `annot:cjber` class-trainer data: `class_trainers` 222 NPCs / `class_spells` 1,202 spells / `trainer_fees` 439 / `trainer_ranks` 31 / `trainer_abilities` 17 / `trainer_levels` 22 / `trainer_sets` 51 sets / 216 NPCs (union with class trainers 417 NPCs), all server-derived from CMaNGOS, low confidence, not client data. Two confidence tiers, displayed separately, never merged.
4. **Zone level ranges** — `annot:cjber.zone_levels` 42 rows covering 42 zone pages: 40 Warcraft Wiki facts (CC BY-SA 4.0, "facts only") and 2 derived from client `AreaTable.ExplorationLevel` min/max. Every displayed range says **derived** plus its per-row origin; no range is presented as a client-stored value.

**Row-mapping correction (measured in this repo, not copied):** only **one** of the four named rows is literally in the FEATURES.md **§4 parity matrix** — line 339 (`Vendors / trainers`). The other three live in **§5A**: line 376 (`Zone level ranges`), line 379 (`Dungeon loot / drop sources`), line 381 (`Vendors / trainers`), with restatements in **§5B** lines 398 (`Drop sources`) and 401 (`"Where do I buy/train X?"`). The flip criteria in §7 name the exact lines; the flip card must either flip those lines as written or record the heading reconciliation in its report. The brief does not edit FEATURES.md.

**Recommendation:** implement through the Oracle synthesis (rules v1.3 additions, §5), in four serialised UI slices behind the `server.py` hotspot, and flip the rows only after live + QA-signed deployed SHA + page/API parity.

---

## 2. Pins and re-derived counts (measured 2026-12-23, private DBs read-only)

### 2.1 Layer pins (from `import_meta`, re-read this session)

| Layer | Private DB | Pin fields | Licence posture | Attribution requirement |
| --- | --- | --- | --- | --- |
| `world:polestar` | `/home/ian/notthott-data/world-polestar-2026.12.1.sqlite` | `source_version` `2026.12.1`; `target_build` `1.60.1.71346`; `source_commit` `ca47a79499df17026c035db02f5f7e173740856e`; retrieved `2026-12-22T19:07:35Z` | Core tables GPL-3.0-only (includes `item_source`); names/objective lines are Blizzard content, excluded | Core attribution string per `THIRD_PARTY-NOTICES.md` lines 150–154; page-level layer/build label |
| `world:eglink` | `/home/ian/notthott-data/world-eglink-36695d33.sqlite` | `source_version` `36695d33`; `source_commit` `36695d3301cdd49d4787ae2cca20547ae95e7a7e`; `target_build` `1.60.1.71542`; retrieved `2026-12-22T19:08:52Z` | **CC BY 4.0**; reformatted into SQLite, values unaltered; crowd-recorded annotation, never an oracle | `Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.` on every surface showing EG rows |
| `annot:cjber` | `/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite` | `layer` `annot:cjber`; `source_build` `1.60.1.71542`; `skillup_source_commit` `feecf5ed6a482a13654ef7246588465832d4ce9a`; `tweaks_source_commit` `109698d4c5ecee59986edc5d12827778ea29ffdb`; retrieved `2026-12-22` | GPL-3.0-or-later (cjber); CMaNGOS classic-db GPL-3.0 server-derived rows; Warcraft Wiki CC BY-SA 4.0 facts-only for 40 zone rows | Layer attribution in the drawer; per-row Warcraft Wiki string for 40 zone rows; client-derived label for 2 |
| Live client export | `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` | build `1.60.1.71619`, key `2544a6cb…`; manifest layers report client/world/derived/oracle `available`, api `not_wired`, **no `polestar` entry** | Tier 0 | Existing build/hotfix banner |

**Build gap is content, not a bug:** Polestar targets `1.60.1.71346`, EG Link and cjber target `1.60.1.71542`, the served client is `1.60.1.71619`. Every surface shows the per-layer target build and retrieved date. No layer is re-labelled as 71619.

### 2.2 Drop sources — re-derived, not copied

**Polestar `item_source`** (`world-polestar-2026.12.1.sqlite`):

- **38,105 rows**; unique `(item, kind, id)` = **38,105** (no duplicate pair rows).
- **1,774 distinct items**; **26,525 rows (69.6%) with `chance`**; **11,580 rows with `chance` NULL**.
- By `kind`: `npc` 36,838 rows / 1,422 items / 25,272 with chance; `object` 1,267 rows / 481 items / 1,253 with chance.
- `chance` range 0.1–100.0, mean 20.56 (percent scale; only where a designed loot table gives one).
- **"1,774 quest-relevant items" needs a precision note:** 1,774 is *all* distinct items in `item_source`. Only **1,399** of them have `item.quest_item = 1`; **1,501** appear in a quest reward or quest objective target. The page must not print "1,774 quest-relevant items" as if all were quest-flagged.
- All 1,774 items resolve client `ItemSparse` (1,774/1,774).
- Scale check: 38,105 rows across 1,774 items; item 14047 has **750 rows** (744 with chance), item 4306 has **1,121 rows** (970 with chance). Page tables need a deterministic cap (§6.A).
- Polestar's own `import_meta` `coverage_json` says `"items with drop sources (of items with a known dropper)": 1771 of 10915`; the SQL row count is **1,774**. Do not repeat 1,771 as the row-derived count; record the 3-item discrepancy for the re-import check.

**EG Link `loot_sources`** (`world-eglink-36695d33.sqlite`):

- **545 rows**: `kind` `npc` 470, `object` 65, `item` 10.
- **485 of 545 rows have `source_id` NULL** because `_split_loot_key` (`toolkit/notthott/world_eglink.py:430-437`) only parses `kind:<int>` and fails on composite keys (`|group`, `|quest`, `|spell:<id>`, `|quest|group`, …). `source_key` is the only reliable key today. Only **60 rows** carry `source_id` (55 `npc` + 5 `item`).
- Parsing `source_key` up to the first `|` gives **482 distinct base sources** (63 rows are contextual duplicates of a base source: 545 − 482 = 63). **453** base sources list at least one item; **1,513 base-item pairs**; **773 distinct items** (773/773 resolve client `ItemSparse`).
- `windows` (recorded loot windows = sample size) range **1–97**; **409 of 482 base sources have < 10 windows**; `sources` (players contributing) is 1 on 402 rows, 2 on 86, 3 on 57.
- `items_json` entries carry `chance` (fraction 0–1), `drops`, `quantity`; `loot_kills` has **174 rows** (`deaths` 1–158; `empty` sum 129), `loot_rolls` **77 rows** (encounter context). `loot_kills.source_id` is NULL on 107/174 and `loot_rolls.source_id` on 77/77 — same parse bug.
- **Cross-layer comparison (base-source parse):** Polestar 4,767 distinct sources; EG 482 base sources; shared base sources **303**; shared distinct items **168** (Polestar-only 1,606; EG-only 605); shared base-item pairs **441**; of those **436** have a chance in both layers, **5** have a Polestar-row `chance` NULL. Exact numeric compare after normalising EG fraction × 100: **41 equal, 395 differ** (e.g. `(npc, 10901, 16705)`: 17.0 vs 16.67). The 1-percentage-point tolerance comparison gives 374 differences; ORACLE.md's documented numeric compare uses exact real values, so **expected `oracle_conflicts` = 395 rows** of kind `item_source`, field `chance`, chosen layer `world:polestar`, other layer `world:eglink`. Record the method in the oracle report.
- EG-only base-item pairs = 1,513 − 441 = **1,072**; Polestar-only = 38,105 − 441 = **37,664**.

### 2.3 Vendors — re-derived

`world-eglink.vendors` (**68 rows**):

- All **68/68** join `oracle.npcs`; **55/68** join `world-questie.npcs`; **0 name mismatches** against the 68 oracle NPC names.
- **1,062 stock entries**; **570 distinct item IDs**, all 570 resolve client `Item` and `ItemSparse`; entries per vendor min **0**, max **82** (vendor 256734), vendor 214954 has **0 entries** (`entries_json` empty).
- `visits` 1–34 (sum 202); `sources` (players) 1 on 61, 2 on 4, 3 on 3; `last_seen` 2026-12-18 to 2026-12-22; `repairs = 1` on 26/68.
- **Positions:** 76 recorded positions across **20 distinct UiMaps**; all 68 vendors have ≥1 position; `positions_json` provides `uiMap`, `mapX`, `mapY`, `worldX`, `worldY`.
- **Prices:** `entries_json[item].costs` is a standing-keyed map `{key: copper}` with key counts across 1,062 entries: key 4 → 39, key 5 → 238, key 6 → 577, key 7 → 81. Client `ItemSparse.BuyPrice` equals `costs["5"]` on **238/238** entries carrying key 5, and `costs["4"]` on 39/39 entries carrying key 4; keys 6 and 7 differ from `BuyPrice`. Keys are standing tiers, not currency types; **do not decode tiers in v1** (raw keys, labelled).
- `entries_json[item]` also carries `stack` and per-entry `sources`.
- The zone-map `services` layer already draws EG vendor pins (`toolkit/notthott/zone_map.py:533-592`; `LAYER_DEFS` `:41-49`), verified on live `/zones/44` as `innkeepers/vendors` pins; 55/68 vendor pins link to `/npcs/{id}`, 13 have no link because the NPC is absent from the world layer.

### 2.4 Trainers — re-derived

`world-eglink.trainers` (**15 rows**):

- All **15/15** join `oracle.npcs`; **12/15** join `world-questie.npcs`; **0 name mismatches** against oracle NPC names.
- `trainer_type` 0 → 13 rows (`tradeskill` 0); `trainer_type` 2 → 2 rows (`tradeskill` 1). Show raw fields; do not invent enum labels.
- **867 service entries** / **703 distinct spell IDs**; entries per trainer **2–164**; **703/703** spells resolve client `SpellName` at 1.60.1.71542.
- `sources` = 1 on all 15; `last_seen` 2026-12-19 to 2026-12-21; **17 positions** across **8 distinct UiMaps**; all 15 have ≥1 position.
- Service entries carry `spellId`, `name`, `rankText`, `level`, `skill`/`skillRank` (some), `costs` (standing-keyed raw), `sources`, `icon`.

`annot:cjber` (**15 trainer-related tables**, pins in §2.1):

| Table | Rows | Re-derived facts |
| --- | ---: | --- |
| `class_trainers` | 222 | 222 distinct NPCs, all 222 in `oracle.npcs`, 209 with a non-zero world zone, 21 zones; confidence `mixed_server_derived_client_verified_ids` |
| `class_spells` | 1,202 | 9 classes, 1,202 distinct spells; per class: DRUID 171, HUNTER 109, MAGE 158, PALADIN 125, PRIEST 173, ROGUE 82, SHAMAN 151, WARLOCK 138, WARRIOR 95; class-level, **not** per-NPC; `derivation = server_classicdb`, low confidence |
| `trainer_fees` | 439 | 435/439 resolve client `SpellName` at 71542 (4 unresolved); fee + required skill; `server_classicdb` |
| `trainer_ranks` | 31 | 31 `(skill_line, rank_index)` rows; `server_classicdb` |
| `trainer_abilities` | 17 | 17 `(npc_id, required_spell_id)` rows; `server_classicdb` |
| `trainer_levels` | 22 | 22 spell→level rows; `server_classicdb` |
| `trainer_sets` | 51 | 51 sets, **216 distinct NPCs**; `recipe_trainer_sets` 439 recipe→set rows |
| `rank_quests` | 6 | 6 rank quest rows (not surfaced in v1; counted) |

- Union of `class_trainers` NPCs and `trainer_sets` NPCs = **417** (21 in both; 201 class-only; 195 set-only).
- Overlap with EG trainers: **7/15** in `class_trainers`, **2/15** in `trainer_sets`, **9/15** in the union; **8/15** EG trainers have no cjber record.
- **Cost comparison (not a conflict):** EG services and cjber `trainer_fees` overlap on **38** spells. Where EG carries standing key 5, fee equals cjber fee **7/7**; where EG carries key 4 (31 spells), 10 equal and 21 differ. Because keys 4–7 are standing tiers and their mapping is not ruled, these 21 differences are **not** logged as conflicts; the drawer shows both raw values and a "standing-keyed, not decoded" note.

### 2.5 Zone level ranges — re-derived

`annot:cjber.zone_levels` (**42 rows**):

- **40** `derivation = wiki_fact`, `confidence = wiki_fact_not_client`, `label = warcraft_wiki_curated`, per-row attribution `Warcraft Wiki CC BY-SA 4.0 (facts only) — https://warcraft.wiki.gg/wiki/Zones_by_level_(original)`.
- **2** `derivation = extracted_client`, `confidence = exact_client`, `label = client_derived_exploration_levels`, attribution `AreaTable.ExplorationLevel min/max over subzones, build 1.60.1.71542`: `ui_map_id` 2521 → `AreaID` 16593, range **3–12**; `ui_map_id` 2548 → `AreaID` 16591, range **36–44**.
- **42/42** `ui_map_id` values exist in client `UiMap` (71542); **42/42** map through `UiMapAssignment` to an `AreaTable` area; **42 distinct AreaIDs** — i.e. 42 zone pages; **42 / 1,421** AreaTable zones = **3.0%** coverage.
- Ranges 1–60. Examples by ID only: zone 12 = 1–10; zone 44 = 15–25; zone 16593 = 3–12 (client-derived); zone 16591 = 36–44 (client-derived); zones 1519 and 1637 have **no row**.
- The join must go zone page `AreaID` → `UiMapAssignment.UiMapID` → `zone_levels.ui_map_id`; `ui_map_id` is not an `AreaTable.ID`.

---

## 3. What exists today (measured)

| Surface | Measured today | Consequence |
| --- | --- | --- |
| `/vendors`, `/trainers`, `/api/v1/vendors`, `/api/v1/trainers` | **404** on live (`5be1bd1`, build 71619) | New index + record pages and API routes required |
| `/items/19019` | 200; no drop-source or vendor section; only client `ItemSparse` fields | Drop sources and "Sold by" are additive sections |
| `/api/v1/items/19019` | 200; `fields` are client item fields only; no `drop_sources` / `sold_by` | Additive top-level objects; existing contract tests must keep passing |
| `/zones/44` | 200; headings `Map`, `Dungeons`, `Quests in this zone`; no level-range string found; services layer already draws EG Link vendor pins | Zone level range is an additive header/detail line; vendor pins already exist on the map |
| `/api/v1/zones/44` | 200; `fields` = `name`, `state`, `uimap_id`, `uimap_name`, `assignment_area_id`; no level fields | Additive `level_range` object |
| Live server process | `--eglink-db world-eglink-36695d33.sqlite`, `--annot-db annot-cjber-2026-12-22.sqlite`, `--oracle oracle-v1-2026-12-23.sqlite`, `--db wowf-1.60.1.71619.sqlite`; **no `--polestar-db`** | If surfaces read only the rebuilt oracle DB, no new server flag is needed; Polestar is read by the offline oracle build |
| Live manifest | `layers` = client/world/derived/oracle `available`, api `not_wired`; no polestar layer entry; `oracle.rules_version = "1"` | Rebuild oracle at v1.3 and update its rules/meta; add a manifest layer entry only if a first-class layer (optional) |
| `CLIENT-COVERAGE.md` | item sources row line 203 "Confirmed client gap" (line 133: no CreatureLoot/GameObjectLoot; only modern `CollectableSourceVendor*` zero-overlap); no equivalent row for vendor stock / trainer services | Drop copy may cite the ledger row. Vendor/trainer copy says "not in the pinned export" (export census) until a ledger row is recorded; never assert "the client cannot" without the install-wide check (PLAN §19) |
| `world_eglink.loot_sources.source_id` | NULL on 485/545 rows (importer parse bug) | Fix in Slice 0 or always parse `source_key`; do not join on `source_id` |
| Zone services pins | `zone_map.py:533-592` reads EG `vendors.positions_json`; live zone page shows them | Reuse existing pin layer; do not duplicate or regress it |

---

## 4. Cross-surface rules

1. **Consume the Oracle synthesis only.** Pages/API read the private oracle SQLite built by `oracle.py`; they do not query `world:polestar`, `world:eglink` or `annot:cjber` directly for these surfaces. Raw layers remain re-runnable and diffable; the oracle build writes synthesized tables, `*_src` provenance and `oracle_conflicts`.
2. **One value per field; conflicts in the drawer.** Other-layer values appear only inside the closed "Where this came from" drawer and only via the ledger. The page never shows a selectable layer menu.
3. **Provenance-first.** Every displayed value carries layer, source field, build pin, retrieved date, and status; the build gap (71346/71542 vs served 71619) is visible per section/drawer.
4. **Honest states are distinct and never collapse:** `empty` (layer present, in scope, no value), `missing` (no row / not recorded), `partial` (some rows lack a field such as `chance`), `unavailable` (layer/table not built or code rules older than the data), `not_found` (unknown ID). Never render `empty` as "does not exist", never render `unavailable` as zero.
5. **SSR + JS-off.** Every table/list is server-rendered HTML. No JS required to read; existing vanilla JS is not required for these sections. Real `<a href>` links; no `href="#"`, no dead controls. `<details>` is allowed for closed disclosures and works without JS.
6. **390px and design language.** Locked tokens from `DESIGN.md`; one plain-language line first; provenance in the closed drawer; no raw enum ints in reading paths; 12px minimum body/meta copy on new screens (11px absolute floor, `DESIGN.md`/`UX-BEAT-PLAN.md` §4); AA contrast; ≥24px hit targets; 0 overflow at 1440×900 and 390×844; `impeccable detect` clean at both widths or each finding triaged.
7. **Attribution is visible on the surface.** Any section showing EG Link rows prints the exact string `Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.` plus "reformatted; no values altered" in the drawer (`THIRD_PARTY-NOTICES.md` lines 83–87). Polestar core attribution and cjber/Warcraft Wiki attribution live in the drawer with the layer pins. No new legal-gate language.
8. **Docs carry counts + IDs only.** Committed docs (including this brief) never include world-layer text values; pages may display names through their layers.
9. **Corrections path unchanged.** These pages are read-only; `POST /corrections` and the corrections CTA remain as they are. CORS stays GET/HEAD for API reads.
10. **No data in git.** SQLite DBs, bulk rows and fixture copies of real game data stay outside the repo; tests use tiny synthetic fixtures only.

---

## 5. Oracle synthesis additions (rules v1.3 — owner decision D1)

**Why this is required:** ORACLE.md's field-precedence table has one relevant row — line 99, `Item sources (drops / holders)` → Polestar primary, EG `loot` as annotation with sources/window counts — and no rows for vendor stock, trainer services, or zone level ranges. Adding a table or row changes the owner-approved rules (ORACLE.md line 104: "Changing any row = new rules version"). The brief does not edit ORACLE.md; the implementation card does so only after the owner approves v1.3 and records the History entry.

### 5.1 Proposed precedence rows (v1.3)

| Field / surface | Primary | Fill / check order | First-party gap / evidence |
| --- | --- | --- | --- |
| Item sources (drops / holders) — **refines existing row, no substance change** | **Polestar** `item_source` (`chance` only where designed) | EG Link `loot_sources` / `loot_kills` as annotation with windows/drops/players, never filling `chance`; disagreement → ledger | client export has no loot table (`CLIENT-COVERAGE.md` line 203); 38,105 rows / 26,525 chance; EG 1,513 base-item pairs |
| Vendor stock (who sells item X) | **EG Link** `vendors` (recorded, CC BY 4.0) | client `ItemSparse.BuyPrice` for price (tier 0); no other stock layer; no fill | client export has no NPC vendor stock table (export census; only modern `CollectableSourceVendor*` with 0 scoped-item overlap, `CLIENT-COVERAGE.md` line 133/175); record a vendor-stock ledger row before any "client cannot" wording |
| Trainer services (who trains spell X) | **EG Link** `trainers` (observed, exact build 71542) | `annot:cjber` `class_spells`/`class_trainers`/`trainer_sets`/`trainer_fees`/`trainer_ranks`/`trainer_abilities`/`trainer_levels` as separately labelled server-derived annotation; never merged into EG services | client export has no trainer-service table; record a trainer-services ledger row before any "client cannot" wording; cjber rows are CMaNGOS-derived and low confidence |
| Zone level ranges | **annot:cjber** `zone_levels` | no other layer; per-row `derivation` + `attribution` carried through | every source is derived; 2 rows client-derived (`AreaTable.ExplorationLevel`), 40 Warcraft Wiki facts; never a client-stored value |

### 5.2 Proposed oracle outputs (additive tables in the private oracle DB)

- `oracle_item_sources(item_id, source_kind, source_id, chosen_chance, chosen_src, eg_windows, eg_drops, eg_chance, eg_players, eg_source_keys_json, polestar_present, eg_present, rules_version)` — one row per base-item pair; Polestar primary rows 38,105; EG-only pairs appended as annotation (1,072); shared 441 carry both.
- `oracle_vendors(npc_id, name_oracle, vendor_present, entries_count, visits, sources_players, last_seen, repairs, positions_json, rules_version)` and `oracle_vendor_stock(npc_id, item_id, stack, costs_json, entry_sources, client_buy_price, price_key5_match, rules_version)`.
- `oracle_trainers(npc_id, name_oracle, eg_present, cjber_class, cjber_trainer_index, cjber_sets_json, rules_version)`, `oracle_trainer_services(npc_id, spell_id, rank_text, level, skill, skill_rank, costs_json, entry_sources, rules_version)`, `oracle_trainer_annotations` (or normalized tables for class spells/fees/ranks/abilities/levels/sets) carrying `derivation`, `confidence`, `label`, `attribution` per row.
- `oracle_zone_levels(area_id, ui_map_id, min_level, max_level, derivation, label, attribution, source_commit, source_build, retrieved_at, rules_version)` — 42 rows.
- `oracle_conflicts`: existing ledger schema, 10 columns; expected rows:
  - `item_source` / `chance`: **395** (exact compare; 41 equal, 5 Polestar-NULL).
  - `vendor` / any: **0** (single stock layer; price key-5 equality is coverage, not conflict).
  - `trainer` / fee: **0** until standing keys are ruled (21 raw key-4 differences recorded in the build report as non-comparable, not in the ledger).
  - `zone_level` / any: **0** (single layer).
  - Existing conflict counts (4,986 total in `oracle-v1-2026-12-23.sqlite`: item 1,813 / npc 398 / object 43 / quest 2,732) must be preserved by the rebuild; report the delta.
- `oracle_meta`: add `rules_version = "1.3"` (or next agreed string), input pins + sha256 for client/questie/polestar/eglink/annot/rare, per-surface counts, `zone_levels_wiki 40`, `zone_levels_client 2`, `item_source_*`, `vendor_*`, `trainer_*`, `loot_base_sources 482`, `loot_source_id_null 485`, conflict counts.

**CLI:** `notthott oracle build …` gains optional `--annot <annot-cjber.sqlite>` (or `--cjber`; naming chosen by the implementation card). Missing `--annot` leaves trainer-annotation and zone-level tables empty with `unknown` states; missing `--polestar`/`--eglink` leaves their tables `unavailable` rather than inventing values. The existing `--rare` input must keep working so rare fields survive the rebuild.

**Importer fix (Slice 0):** `_split_loot_key` must parse the base id before `|` (e.g. `npc:1114|group` → `npc`, 1114) and record the context suffix (new nullable `base_source_id`/`context` columns or equivalent). Re-import is idempotent; counts 545 rows / 482 base sources / 1,513 base-item pairs / 773 items must be the same before and after. Tests use synthetic keys only.

---

## 6. Surface specifications

Every surface below is SSR, JS-off, 390px-safe, provenance-drawer-first, and reads the Oracle DB (§5). Route names are additive; existing routes and contracts stay intact.

### 6.A Drop sources — "what drops item X?"

**Page:** `/items/{id}` gains section `#sources`, heading **"Where this item comes from"**, placed after the item field grid / set memberships and before the corrections CTA.

**Anatomy (top to bottom):**
1. Plain-language lead with counts: "Recorded drop sources only — the client export has no loot table. Polestar records sources for 1,774 items; EG Link has player-recorded samples for 773." (Counts are oracle meta values, not hard-coded copy; the exact sentence may vary but must name both limits.)
2. **Table 1 — Designed drop sources (Polestar `world:polestar`):** columns `Source` (link `/npcs/{id}` or `/objects/{id}`, unresolved target shown as `npc #id` plain text), `Type` (`npc`/`object` raw), `Chance` (`{value}%` when present; else `chance not recorded`), `Pin` (short mono build/commit). Sort: chance present first (desc), NULL chance last, then kind, id. Cap **100 rows** with a truthful footer: `Showing first 100 of N — full list in JSON (/api/v1/items/{id})`. For item 14047, N = 750 (744 with chance).
3. **Table 2 — Player-recorded samples (EG Link `world:eglink`):** one row per raw `loot_sources` row matching the item (context rows shown, not silently merged): columns `Source` (base kind/id link), `Context` (the suffix after `|`, or `—`), `Recorded sample` (**`Sample of N recorded loot windows · S player(s)`** — N = `windows`, S = `sources`), `Recorded drops` (`drops` count), `Chance` (`{}`% as recorded; label column header `sample chance`). Sort: windows desc, kind, base id, context. Cap **100 rows** with the same truthful footer. Lead line above the table: "A sample, not a complete drop rate: 409 of 482 sources have fewer than 10 recorded windows (1–97)." For item 14047: 66 base sources / 69 rows; max 48 windows; 37/66 base sources <10 windows.
4. **Honest-state copy:**
   - Both empty (e.g. item 19019, item 25): "No drop source recorded in either wired layer. This is not a claim that the item does not drop: Polestar records sources for 1,774 items and EG Link samples 773."
   - Polestar rows only / EG rows only: print each table's own absence sentence (`No EG Link sample for this item (773 items sampled).` / `No Polestar source recorded for this item.`), not a combined zero.
   - Polestar row with NULL chance: `chance not recorded` (never `0%`).
   - Oracle table absent / rules older than v1.3: `Drop sources unavailable — oracle synthesis does not include item sources (rules v1.3 required).` Amber/unavailable, not empty.
   - Build gap: drawer shows `world:polestar 2026.12.1 (target 1.60.1.71346)` and `world:eglink 36695d33 (target 1.60.1.71542)`; a short line beside the section shows both vs served 1.60.1.71619.
5. **Drawer (closed `<details>` "Where this came from"):** layer pins + retrieved dates; attribution strings (Polestar core GPL-3.0-only per `THIRD_PARTY-NOTICES.md` lines 150–154; EG Link exact CC BY 4.0 string + "reformatted; no values altered"); per-item ledger conflicts: for each of the 395 conflicting pairs, `Also in world:eglink: {chance}% over {windows} windows` — never as a primary alternative. Conflicts are read by `(kind, id)` from `oracle_conflicts`.

**API:** `GET /api/v1/items/{id}` gains top-level `drop_sources`:

```json
{
  "drop_sources": {
    "availability": "available | partial | empty | unavailable",
    "counts": {"designed": 750, "designed_with_chance": 744, "recorded_rows": 69,
               "recorded_base_sources": 66, "recorded_items_with_samples": 773},
    "designed": [{"source_kind": "npc", "source_id": 123, "chance": 13.4,
                  "chance_note": null, "layer": "world:polestar",
                  "source_commit": "ca47a794…", "target_build": "1.60.1.71346",
                  "retrieved_at": "2026-12-22T19:07:35Z"}],
    "recorded": [{"source_key": "npc:1114", "source_kind": "npc", "source_id": 1114,
                  "context": null, "windows": 2, "sources": 1, "drops": 2,
                  "quantity": 2, "chance": 1.0, "layer": "world:eglink",
                  "source_commit": "36695d33…", "target_build": "1.60.1.71542",
                  "attribution": "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."}],
    "conflicts": [{"other_layer": "world:eglink", "field": "chance",
                   "other_value": 16.67, "rules_version": "1.3"}],
    "layers": {"world:polestar": "available", "world:eglink": "available"}
  }
}
```

- Unknown item keeps the existing 404 shape; the existing `fields`/`missing`/`provenance` contract is unchanged. `missing` gains `drop_sources` only when the surface is empty/unavailable; `gaps` names `drop_sources_not_recorded` vs `drop_sources_unavailable`.
- API returns **all** rows (no page cap); page/API parity tests compare counts and a sampled row set (including the first capped page). OpenAPI + generated `toolkit/notthott/data/openapi.json` updated; `test_openapi_contract.py` extended.

**Honest limits:** EG Link's 545 rows are player-recorded, 1–3 players, 409/482 base sources <10 windows; Polestar's 38,105 rows are partial (1,774 items, 1,606 items only Polestar, 605 only EG, 168 both) and carry no sample size. No combined "drop chance" is ever computed or displayed.

**Flip criteria:** after Slice 1 is live, QA-signed on the deployed SHA, API parity passes, the flip card updates **FEATURES.md §5A line 379** (`Dungeon loot / drop sources`) and **§5B line 398** (`Drop sources`) with URL (`https://notthott.weedlun.me/items/14047`), deploy SHA, QA report name, and the exact counts/limits; §4 matrix has no drop row (heading note recorded). Sign-off requires the §8 QA matrix.

---

### 6.B Vendors — "who sells this / what does vendor Y sell?"

**Pages:**
- `GET /vendors` — index.
- `GET /vendors/{npc_id}` — vendor record.
- `/items/{id}` gains section **"Sold by"** (cross-link; same slice).
- `/npcs/{id}` gains a one-line link **"Vendor record"** only when the NPC is in the vendor set (optional within this slice; no stock duplicated there).

**`/vendors` anatomy:**
1. Breadcrumb `Home › Vendors`; `<h1>Vendors</h1>`.
2. Plain-language lead: "68 vendors recorded by players through EG Link (build 1.60.1.71542; 1–3 players per vendor; collected 2026-12-18 to 2026-12-22). A sparse sample, not a complete vendor census." Exact EG CC BY 4.0 attribution string printed in the lead or immediately below it.
3. Counts strip from oracle meta: `68 vendors · 1,062 stock entries · 570 distinct items · 76 recorded positions on 20 maps · 26 repair vendors · 1 vendor with no stock entries`.
4. SSR table (68 rows, no pagination needed): `Vendor` (link `/vendors/{id}` + secondary `/npcs/{id}` link), `Stock entries`, `Distinct items`, `Visits`, `Players (sources)`, `Last seen`, `Repairs`. Sort `npc_id` asc; deterministic.
5. Closed `<details>` "How this is counted": vendor = EG Link `vendors` row; entry = an `item:*` key in `entries_json`; players = per-record `sources`; visits = per-record `visits`; "not a complete vendor list; the client export has no NPC vendor stock table in this export's census"; build gap note; no "client cannot" claim unless the `CLIENT-COVERAGE.md` ledger row exists.

**`/vendors/{npc_id}` anatomy:**
1. Breadcrumb `Home › Vendors › NPC {id}`; `<h1>` name from the Oracle NPC synthesis (EG name agrees 68/68; mismatch would be a drawer conflict); status strip `NPC #id · vendor · EG Link · build 1.60.1.71542 · last seen {date} · {visits} visits · {sources} player(s) · repairs {yes/no}`.
2. Plain-language lead: "Stock recorded by {sources} player(s) over {visits} visit(s). Sample, not complete stock."
3. SSR stock table: `Item` (link `/items/{item_id}`, name from client `ItemSparse` via oracle item), `Client buy price` (`ItemSparse.BuyPrice` formatted gold/silver/copper; `no buy price in client export` when NULL/0), `Recorded costs` (raw standing-keyed map rendered `standing {key}: {copper}c`, comma-separated; caption says "standing-keyed, raw — not decoded"), `Stack`, `Recorded by` (entry `sources`). Sort item_id asc; cap **100** with truthful footer (vendor 256734 has 82, so no cap hit today; cap still enforced).
4. Positions list: `Recorded positions (EG Link, approximate)` — each `mapX/mapY` + `UiMap {id}`; link to `/zones/{area_id}` when `UiMapAssignment` resolves the UiMap to an AreaTable area, else plain text. No new map layer in v1 (zone `services` pins already draw vendor positions).
5. **Honest states:**
   - Vendor 214954 has 0 entries → "No stock entries recorded for this vendor in EG Link (0 items). This is not a claim the vendor sells nothing."
   - Unknown `npc_id` → 404 `No recorded vendor with NPC ID {id}.` plus a link to `/npcs/{id}` when that NPC record exists, else no link.
   - Oracle vendor tables absent / rules older → 503 HTML/API `vendor_layer_unavailable` with the rules-v1.3 explanation (never empty 200).
   - EG table/DB absent at oracle build → same unavailable state.
   - Build gap shown in strip/drawer (`target 1.60.1.71542` vs served 1.60.1.71619).
6. Drawer: layer pin + CC BY 4.0 exact string + "reformatted; no values altered"; client price provenance (`client:ItemSparse.BuyPrice`, tier 0); standing-key note; no conflicts expected (0 vendor ledger rows).

**Item page "Sold by" section:** on `/items/{id}` after `#sources` (or before it): table of vendor records for the item (`Vendor` link `/vendors/{id}`, `Client buy price`, `Recorded costs` raw, `Visits`, `Players`), sorted npc_id; empty state `No recorded vendor in the EG Link sample sells this item (570 items recorded).`; attribution string; cap 100.

**API:**
- `GET /api/v1/vendors?page=&page_size=` → `{kind:"vendor_index", total:68, page, page_size, rows:[{npc_id, name, entries_count, distinct_items, visits, sources, last_seen, repairs, positions_count, layers...}], layers, attribution}`; invalid params 400 (consistent with browse routes); default page_size 50.
- `GET /api/v1/vendors/{npc_id}` → base envelope (`kind, id, build, hotfix, exported_at, layers, availability, fields, missing, provenance, gaps`) + `stock: [{item_id, stack, costs_raw:{...}, client_buy_price, price_key5_match, entry_sources}]` + `positions: [{ui_map, map_x, map_y, world_x, world_y, zone_id?}]`; unknown 404 `vendor_not_found`; layer unavailable 503 `vendor_layer_unavailable`. Availability `available` / `partial` (e.g. 0 entries → `partial` with `stock_empty` gap, or `available` with count 0 — pick one and test it; proposal: `available` with `fields.entries_count: 0` and `gaps: ["stock_not_recorded"]`).
- `GET /api/v1/items/{id}` gains top-level `sold_by`: `{count, rows:[{npc_id, entries... , costs_raw, client_buy_price, visits, sources}]}`.
- OpenAPI + `data/openapi.json` + contract tests updated for all routes.

**Honest limits:** 68 vendors vs 1,105 competitor-listed; 570 items; 1–3 players; no vendor table in the pinned export; prices are client `BuyPrice` primary, EG standing costs raw. Never merge EG stock with a Classic fallback; never show a fabricated stock count.

**Flip criteria:** only together with trainers (§6.C) for FEATURES.md **§4 line 339** (`Vendors / trainers`), **§5A line 381** (`Vendors / trainers`), **§5B line 401** (`"Where do I buy/train X?"`): live + QA-signed on deployed SHA + API parity + URLs (`https://notthott.weedlun.me/vendors`, `/vendors/66`, `/vendors/214954`, `/items/14047`) + deploy SHA + QA report + exact counts/limits recorded.

---

### 6.C Trainers — "who trains this / what does trainer Y teach?"

**Pages:**
- `GET /trainers` — index with three clearly separated sections (never merged).
- `GET /trainers/{npc_id}` — trainer record (any of the 417 union NPCs).
- `/spells/{id}` gains section **"Taught by"** (cross-link; same slice).
- `/npcs/{id}` gains a one-line **"Trainer record"** link only when in the trainer set (optional).

**`/trainers` anatomy:**
1. Breadcrumb `Home › Trainers`; `<h1>Trainers</h1>`.
2. Plain-language lead: "Two layers, never merged: 15 trainers recorded by players through EG Link (services observed; build 1.60.1.71542) and 222 class-trainer NPCs / 51 profession trainer sets from the cjber annotation (server-derived from CMaNGOS, low confidence — not client data)." Both attribution blocks visible (EG CC BY 4.0 string; cjber GPL-3.0-or-later + CMaNGOS server-derived note).
3. **Section 1 — Recorded trainers (EG Link, 15 rows):** table `Trainer` (link `/trainers/{id}`), `trainer_type` (raw 0/2), `tradeskill` (raw yes/no), `Services`, `Positions`, `Players`, `Last seen`. Totals line: `15 trainers · 867 services · 703 distinct spells · 703/703 resolve SpellName at 1.60.1.71542 · 17 positions on 8 maps`. Sort npc_id.
4. **Section 2 — Class trainer lists (cjber, server-derived, low confidence):** grouped by the 9 class keys (raw class names from the layer) with per-class counts (171/109/158/125/173/82/151/138/95 = 1,202 spells) and the 222 trainer NPC IDs linked to `/trainers/{id}`. Each class has a closed `<details>` listing its spell IDs as links to `/spells/{id}` (no JS needed). A visible caveat: "Class-level list: cjber records the class spell list and trainer NPC IDs, not which spells each individual NPC teaches. Fees/levels are CMaNGOS classic-db derived (low confidence), not client data."
5. **Section 3 — Profession trainer sets and fees (cjber, server-derived, low confidence):** 51 sets / 216 distinct NPCs / 439 recipe fee rows (435/439 resolve a `SpellName`; the 4 unresolved IDs are listed as `unresolved spell id {id}` and never dropped); 31 rank rows, 17 ability rows, 22 level rows. SSR table of 51 sets: `Set`, `NPCs` (links), `Recipes` (count; `recipe_trainer_sets` 439), `Fee rows`, `Required skills`. Sort set_id. Collapsed "How this is counted" explains the union of 417 NPCs (222 class + 216 sets − 21 overlap) and the confidence labels.
6. **Honest states:** EG section absent → "Recorded trainer services unavailable — oracle synthesis does not include the EG Link trainer layer." cjber section absent → "Class/profession trainer annotation unavailable — annot:cjber was not an oracle input." Both absent → both unavailable sentences, not an empty "0 trainers". A layer with 0 rows is `empty` with the layer named, never `not_found`.

**`/trainers/{npc_id}` anatomy:**
1. Breadcrumb `Home › Trainers › NPC {id}`; `<h1>` name from Oracle NPC synthesis; status strip lists which layers hold the ID (EG recorded / cjber class / cjber set) with their builds.
2. If **EG recorded** (15 IDs): lead "Services observed by {sources} player(s); sample, not a complete trainer spell list." Table `Spell` (link `/spells/{spell_id}`), `Rank` (`rankText` raw), `Level`, `Skill` (`skill`/`skillRank` raw pairs), `Recorded costs` (raw standing-keyed map), `Recorded by` (entry `sources`). Sort spell_id; cap 100 (max 164 → footer `Showing first 100 of 164 — full list in JSON`). Positions list (same pattern as vendors). Attribution string on section.
3. If **cjber class trainer** (222 IDs): block "Class trainer list (cjber, server-derived, low confidence)" — class key, `trainer_index`, repeated class-level caveat; link/anchor to the class spell list (rendered in a closed `<details>` or the class list section; no per-NPC spell claim). Show the class spell count.
4. If **cjber trainer set** (216 IDs): block "Profession trainer set (cjber, server-derived, low confidence)" — set id, co-set NPC links, recipes with fees required skill and resolution status (`spell #id`, unresolved flagged).
5. If **cjber trainer ability** (17 rows): row `Requires spell {required_spell_id}` labelled server-derived.
6. If **EG + cjber** (7/15 in class, 2/15 in sets): show EG observed block first, cjber block clearly separate below; drawer says "EG observed N spells; cjber class list M spells (class-level, not per-NPC) — different granularity, not a conflict." Never subtract or merge the counts.
7. Unknown `npc_id` (not in any layer) → 404 `No trainer record with NPC ID {id}.` with `/npcs/{id}` link when that record exists. Layer unavailable → 503/unavailable state as in 6.B. 0-service EG trainer (none today; min 2) → `No services recorded for this trainer in EG Link`, not `teaches nothing`.

**Spell page "Taught by" section:** on `/spells/{id}` after the tooltip/fields: two blocks — `Recorded trainers (EG Link)` (15-NPC observed set; 703 spells; rows trainer link, rank, costs raw, sample) and `Class trainer list (cjber, server-derived)` (9 classes; 1,202 spells; class key + notes; no per-NPC claim). Empty state `No trainer recorded for this spell in either layer (703 observed services; 1,202 class-list spells).` Attribution strings per block.

**API:**
- `GET /api/v1/trainers?page=&page_size=` → `{kind:"trainer_index", total:417, page, page_size, rows:[{npc_id, name, eg_recorded, cjber_class, cjber_set_ids, services_count?, classes?, layers...}], groups:{recorded:15, class_trainers:222, trainer_sets:{sets:51, npcs:216}, union:417, overlap:21}, layers, attribution}`; invalid params 400.
- `GET /api/v1/trainers/{npc_id}` → base envelope + `recorded` (services list / positions / sample / EG pin) | null, `class_trainer` ({class, trainer_index, class_spell_count}) | null, `trainer_sets` ([...]) , `annotations` (fees/ranks/abilities/levels rows for this NPC where applicable, with `derivation/confidence/label`), `layers`. Unknown 404 `trainer_not_found`; unavailable 503 `trainer_layer_unavailable`.
- `GET /api/v1/spells/{id}` gains top-level `taught_by`: `{recorded_count, class_count, rows:[...], layers}`.
- OpenAPI + `data/openapi.json` + contract tests updated.

**Honest limits:** EG only 15 NPCs (`sources` = 1 on all 15) and 867 services; cjber 222/216/417 NPCs but fees/ranks/levels are CMaNGOS classic-db derived, low confidence; class list is class-level; 4 fee rows lack a client spell name; no client trainer data. Standing-keyed costs are raw (no tier decode).

**Flip criteria:** with vendors (§6.B), FEATURES.md **§4 line 339**, **§5A line 381**, **§5B line 401**: live + QA-signed deployed SHA + API parity + URLs (`https://notthott.weedlun.me/trainers`, `/trainers/927`, `/trainers/542`, `/spells/1020`) + SHA + QA report + exact counts/limits.

---

### 6.D Zone level ranges — "what level is this zone?"

**Page:** `/zones/{id}` gains a **level-range line** in the zone summary/header block (server-rendered text above/inside the existing page; not an overlay, no JS required). It does not alter the map, layers, quests, dungeons, or existing state branches (`ok`, `quest_sort`, `no_uimap`, `area_not_in_client_table`).

**Copy per row (must contain the word "derived" and the origin):**
- 40 wiki rows: `Levels {min}–{max} · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)`; drawer carries the full per-row attribution string from `zone_levels.attribution`.
- 2 client-derived rows: `Levels {min}–{max} · derived — client AreaTable.ExplorationLevel min/max (build 1.60.1.71542)`.
- Zone with no annotation row (1,379 of 1,421): `No level range recorded for this zone (42 zones carry a derived range).` Neutral; not an error.
- Annotation/oracle unavailable: `Level range unavailable — annot:cjber zone levels were not an oracle input (42 zones in the held annotation).` Distinct from the 1,379 `not recorded` state.
- Plain-language note once near the line: "Every range here is derived — the client has no stored range. Source attribution is in Where this came from." Never print a bare range without `derived`, never copy ForeverDB's word "estimate" as our label.
- Existing zone states: for `quest_sort` / `area_not_in_client_table` no range is rendered; for `no_uimap`, no range; no errors.
- Examples by ID: zone 12 → 1–10; zone 44 → 15–25; zone 16593 → 3–12 (client-derived); zone 16591 → 36–44 (client-derived); zones 1519 and 1637 → no-row state.

**API:** `GET /api/v1/zones/{id}` gains top-level `level_range`:

```json
{
  "level_range": {
    "min": 15, "max": 25,
    "derivation": "wiki_fact",
    "label": "warcraft_wiki_curated",
    "attribution": "Warcraft Wiki CC BY-SA 4.0 (facts only) — https://warcraft.wiki.gg/wiki/Zones_by_level_(original)",
    "source_commit": "109698d4c5ecee59986edc5d12827778ea29ffdb",
    "source_build": "1.60.1.71542",
    "retrieved_at": "2026-12-22T00:00:00+00:00",
    "layer": "annot:cjber",
    "status": "available"
  }
}
```

- When the oracle has the table but no row for the zone: `level_range: null`; `missing` includes `level_range`; `gaps` includes `zone_level_not_recorded` (neutral, `not recorded`). When the annot input was absent from the oracle build (table missing/empty with layer status unavailable): `level_range: null`; `gaps: ["zone_level_layer_unavailable"]` (unavailable, never reported as `not recorded`). `availability` stays as the existing zone record (additive gaps only). Unknown zone keeps existing 404 behavior.
- The join is `AreaID` → `UiMapAssignment.UiMapID` → `zone_levels.ui_map_id`; 42/42 rows map to 42 zone IDs; tests assert the two client-derived rows land on zones 16593/16591 and the four examples above.
- OpenAPI + `data/openapi.json` + contract tests updated; existing `/zones/{id}` HTML + `openapi` entries keep working.

**Layer / conflicts:** single layer (`annot:cjber`); **0 ledger rows**. Per-row `derivation`, `label`, `attribution` carried verbatim. No fallback to quest/NPC-derived ranges in v1; no client `ExplorationLevel` derivation beyond the 2 rows already in the annotation (out of scope, decision D4).

**Flip criteria:** FEATURES.md **§5A line 376** (`Zone level ranges`): live + QA-signed deployed SHA + API parity + URLs (`https://notthott.weedlun.me/zones/44`, `/zones/16593`, `/zones/1519`) + SHA + QA report; backing cell records `annot:cjber.zone_levels 42 (40 Warcraft Wiki facts CC BY-SA 4.0 + 2 client-derived ExplorationLevel), 42/1,421 zones, all labelled derived`; verdict leaves `wait-for-data`.

---

## 7. §4 / §5 matrix row flip criteria (all rows)

A flip is valid only when **all** hold on the deployed SHA:

1. `check-sha.sh` / manifest reports **MATCH** for the deployed SHA; the QA round report (`QA-UX-ROUND-<n>.md`) is **GREEN** on that SHA (0 RED, YELLOW triaged) at 1440×900 and 390×844; `impeccable detect` clean on the live URLs at both widths (or every finding triaged).
2. Page ↔ API parity passes: sampled page rows equal API rows; counts equal oracle meta counts; JS-off rendering verified (disable JS / raw HTML fetch); no `href="#"`; 404/empty/partial/unavailable states each exercised; build-gap labels present.
3. Provenance + attribution checks pass: layer/build/retrieved_at/source on every field/row; EG Link exact CC BY 4.0 string present on every EG surface; no losing-layer value outside the closed drawer; conflicts only from `oracle_conflicts`.
4. The flip card edits FEATURES.md with **URL + deploy SHA + QA report name + counts/limits**. Required row flips:
   - **§4 line 339** `Vendors / trainers` — only after §6.B + §6.C both pass.
   - **§5A line 376** `Zone level ranges` — after §6.D passes; keep the "42/1,421 derived" limit visible.
   - **§5A line 379** `Dungeon loot / drop sources` and **§5B line 398** `Drop sources` — after §6.A passes; keep "no client loot table; 1,774 items; 773 EG-sampled; sample sizes" visible.
   - **§5A line 381** `Vendors / trainers` and **§5B line 401** `"Where do I buy/train X?"` — with §4 line 339.
   - Heading note: only line 339 is literally in §4; the rest are §5A/§5B. Record the reconciliation in the flip report rather than silently calling them §4 rows.
5. Deployment recorded; no row flips on unmerged branch, local demo, or staged fixture; no row flips before the oracle rebuild and deploy are live.

---

## 8. Slice plan and file-touch sets

**Hotspot first:** `toolkit/notthott/server.py` has **three cards in flight** — `t_d38f6437` (Rare Slice 4), `t_8a086b41` (coverage), `t_a979eda4` (diff impl). Slices 1–4 each touch `server.py`. **Rule:** slices 1–4 run **one at a time**, start only after those three cards are merged/landed (or, if the owner wants earlier start, post a `hotspot: toolkit/notthott/server.py — held-data parity slice <n>` comment on the card, re-read the file from disk before every patch, and rebase onto the landed hotspot state). Do not run two slice implementations on `server.py` concurrently. `toolkit/openapi.yaml` and the generated `toolkit/notthott/data/openapi.json` are secondary contention points: regenerate from the spec and run the contract test; avoid hand-editing the JSON. `toolkit/notthott/oracle.py` and `world_eglink.py` are clean of the three named cards, so Slice 0 can run in parallel.

| Slice | Deliverable | Files touched (expected) | Server.py? | Depends on |
| --- | --- | --- | --- | --- |
| **0 — Oracle v1.3 + loot key fix** | Headless data: EG `source_key` parse fix; oracle build accepts `--annot`; new oracle tables + ledger (395 `item_source` rows); tests + private oracle rebuild report | `toolkit/notthott/world_eglink.py`, `toolkit/notthott/oracle.py`, `toolkit/notthott/cli.py`, `toolkit/tests/test_world_eglink.py`, `toolkit/tests/test_oracle.py`, new tiny fixtures under `toolkit/tests/fixtures/held-tiny/`; private `/home/ian/notthott-data/oracle-v1-2026-12-23.sqlite` **not** in git | No | Owner D1 (ORACLE.md v1.3 approval) |
| **1 — Drop sources** | `/items/{id}` `#sources` section + `/api/v1/items/{id}.drop_sources` + tests | `server.py`, `schema.py`, new `toolkit/notthott/held_drops.py` (query/render helpers to keep `server.py` diff small), `toolkit/openapi.yaml`, `toolkit/notthott/data/openapi.json`, `toolkit/tests/test_openapi_contract.py`, new `toolkit/tests/test_held_drop_sources.py` | **Yes** | Slice 0; server hotspot cleared |
| **2 — Vendors** | `/vendors`, `/vendors/{id}`, item "Sold by", `/api/v1/vendors`, `/api/v1/vendors/{id}`, item `sold_by`, nav/home link, tests | `server.py`, `toolkit/notthott/vendors_surface.py` (new), `toolkit/openapi.yaml`, `toolkit/notthott/data/openapi.json`, `toolkit/tests/test_openapi_contract.py`, new `toolkit/tests/test_held_vendors.py`; maybe `toolkit/notthott/manifest.py` only if manifest layer table is extended (not required) | **Yes** | Slice 1 (serial on server.py) |
| **3 — Trainers** | `/trainers`, `/trainers/{id}`, spell "Taught by", `/api/v1/trainers`, `/api/v1/trainers/{id}`, spell `taught_by`, tests | `server.py`, `toolkit/notthott/trainers_surface.py` (new), `toolkit/openapi.yaml`, `toolkit/notthott/data/openapi.json`, `toolkit/tests/test_openapi_contract.py`, new `toolkit/tests/test_held_trainers.py` | **Yes** | Slice 2 (serial on server.py) |
| **4 — Zone level ranges** | `/zones/{id}` derived range line/empty/unavailable states + `/api/v1/zones/{id}.level_range` + tests | `server.py`, `toolkit/notthott/quest_guide.py` and/or `zone_map.py` (render line), `toolkit/openapi.yaml`, `toolkit/notthott/data/openapi.json`, `toolkit/tests/test_openapi_contract.py`, `toolkit/tests/test_zone_map.py`, new `toolkit/tests/test_held_zone_levels.py` | **Yes** | Slice 3 (serial on server.py) |
| **Flip/QA** | QA round report + FEATURES.md row flips after deploy | `FEATURES.md` (flip card only; not this brief), `QA-UX-ROUND-<n>.md` (QA-owned) | No | Slices 1–4 live + deployed SHA MATCH |

**Test fixtures:** all synthetic, tiny (hand-written IDs/rows), never real world-layer text or bulk rows. Acceptance uses the private DBs read-only for count assertions in a separate verification step (counts-only report), not in committed tests.

**Smallest first slice:** **Slice 0 alone** — one card, headless, no UI: fixes the loot key parse, builds oracle v1.3 tables, reproduces the counts and the 395 conflict rows, and proves the four surfaces' denominators before any HTML. If a user-visible proof is demanded, pair Slice 0 + Slice 1 (drop sources on `/items/{id}`), which is one data card + one UI card and closes two FEATURES rows.

---

## 9. Ruling reconciliation and attribution

1. **EG Link CC BY 4.0** — `references/world-layer.md` sets the licence posture (consume, never vendor; ship `THIRD_PARTY-NOTICES.md`; state the factual caveat once, no legal gates), and `THIRD_PARTY-NOTICES.md` lines 61–96 already has the EG Link section: repo URL, commit pin `36695d3301cdd49d4787ae2cca20547ae95e7a7e`, data path `data/wowf/1.60.1.71542/` + manifest sha256, datasets imported including `trainers`, `vendors`, `loot`, licence **CC BY 4.0**, exact attribution string, and the "reformatted; no values altered" statement, plus "crowd-recorded annotation layer, never an oracle; per-record `sources`; missing stays missing". **No THIRD_PARTY-NOTICES.md edit is required.** Only page-level attribution is new (exact string on every surface showing EG rows).
2. **Polestar `forever-db`** — `THIRD_PARTY-NOTICES.md` lines 98–166 already pins `data-v2026.12.1` / `ca47a794…` / `1.60.1.71346`; `item_source` is a core table under **GPL-3.0-only** (line 132) with the core attribution string (lines 150–154); names/objective lines excluded. **No edit required.** Page drawer carries the core attribution + build gap.
3. **cjber + Warcraft Wiki** — `THIRD_PARTY-NOTICES.md` lines 250–319 already pins SkillUp `feecf5ed…`, Tweaks `109698d4…`, build `1.60.1.71542`, the imported layers including `Trainer` and `ZoneLevels` 42 rows, GPL-3.0-or-later, CMaNGOS classic-db GPL-3.0 server-derived rows, and Warcraft Wiki CC BY-SA 4.0 facts-only with the 40-row attribution and the 2 client-derived rows (2521, 2548). **No edit required.** Page drawer carries the layer attribution and the per-row attribution string; 2 client-derived rows use the `ExplorationLevel` attribution.
4. **World-layer text values in committed docs** — per `references/world-layer.md` ("the world layer" sourcing rules) and the task don't-edit list: this brief uses counts/IDs only; no legal-gate language; owner risk acceptances remain recorded, not re-argued.
5. **Don't-edit list honoured:** `PLAN.md`, `ORACLE.md`, `GOAL.md`, `FEATURES.md`, `THIRD_PARTY-NOTICES.md` are cited only. This brief writes only itself.

---

## 10. Out of scope (what this explicitly does not do)

- No code, no tests, no oracle rebuild, no data edits, no cards, no deploy, no push in this brief.
- No changes to `PLAN.md`, `ORACLE.md`, `GOAL.md`, `FEATURES.md`, `THIRD_PARTY-NOTICES.md`.
- No new Ask intents or Ask eval rows (drop/vendor/trainer/zone-level questions); no new search facets/filters; no browse query parameters on `/vendors` or `/trainers` in v1 beyond pagination.
- No map geometry or new map pin layers (vendor positions already appear in the existing `services` layer; trainers/drop sources are not mapped in v1).
- No derivation of zone ranges from quest/NPC levels or from client `ExplorationLevel` beyond the 2 rows held in `annot:cjber`; no claim that the 42 rows cover 1,421 zones.
- No import of ForeverDB addon `drop`/`iprice`/everloot/Drop Tables (CC BY-SA component) or any new source; only the held Polestar / EG Link / cjber layers.
- No decoding of standing-keyed cost keys 4–7; no currency conversion beyond formatting the client `BuyPrice` copper value; no combined drop probability across layers.
- No re-import/re-pin of the 71346/71542 layers to 71619 in v1 (separate re-pin card); build gaps are visible labels, not smoothed.
- No changes to corrections workflow, auth, accounts, CORS, bulk export, or asset/icon pipelines.
- No "client cannot" claims beyond existing `CLIENT-COVERAGE.md` rows; vendor/trainer client gaps need the ledger row/install-wide check first (PLAN §19).

---

## 11. Open decisions (owner must rule)

**D1 — ORACLE.md rules v1.3 approval.** ORACLE.md is owner-approved; adding the vendor-stock, trainer-services, and zone-level precedence rows and the new oracle tables requires a rules-version bump and an ORACLE.md History entry. The brief does not edit it. **Approve v1.3 or direct an alternative** (e.g., surface raw layers without oracle synthesis is not recommended and conflicts with ORACLE.md principle 1/4). Proposed answer: approve v1.3 with the four rows in §5.1, oracle tables in §5.2, and `--annot` input.

**D2 — Serve the 71542/71346 layers on the 71619 live site with visible build-gap labels, or hold for a 71619 re-import?** Proposed: ship v1 with per-layer build labels (the data is held at exact 71542 for EG/cjber and 71346 for Polestar; the gap is content, per `references/world-layer.md`) and re-pin later. The alternative delays all four rows.

**D3 — Trainer scope: include the cjber 222 class-trainer NPCs + 51 sets (417 union) in v1, labelled server-derived low confidence, or show only the 15 EG observed trainers until broader data lands?** Proposed: show both layers separated (parity is on the job "who trains this", with honest per-layer labels; the cjber class list is the only breadth available). If the owner wants EG-only v1, the trainers slice is smaller but the `/trainers` page covers 15 NPCs and 2 tradeskill trainers.

**D4 — Zone range coverage: accept 42/1,421 zone pages (3.0%) as v1 and flip the row with the limit shown, or first derive ranges for more zones (client ExplorationLevel / quest-NPC levels)?** Proposed: accept 42 with every row labelled derived + attribution; wider derivation is a separate card with its own accuracy labels.

**D5 — Standing-keyed costs (keys 4–7): keep raw keys in v1 (proposed; key 5 equals client `BuyPrice` 238/238 on vendor entries, key 4 39/39; trainer key 5 equals cjber fee 7/7), or decode standing tiers now?** Proposed: raw keys + the key-5 equality note; decoding needs a ruled standing map and is not required to close parity.

---

## 12. Verification method (re-run recipe)

- Pins: `SELECT key, value FROM import_meta` on each of the three private DBs; `PRAGMA table_info`; row counts and joins quoted in §2 were run read-only with `sqlite3` / Python on 2026-12-23 from `/home/ian/notthott-data/`.
- Drop sources: `item_source` counts/kind/chance; distinct `(item,kind,id)`; `item.quest_item`; `quest_reward`/`quest_objective` overlap; EG `loot_sources` base parse; pairwise chance comparison with exact numeric compare after EG ×100; `loot_kills`/`loot_rolls` counts/null `source_id`.
- Vendors/trainers: `vendors`/`trainers` row counts, JSON entry/service counts, `costs` key histogram, `ItemSparse.BuyPrice`/`SpellName` resolution at 1.60.1.71542, oracle-NPC/Questie joins, name equality, positions; cjber table counts and `class_trainers`/`trainer_sets`/EG overlaps; fee-key comparison.
- Zone levels: `zone_levels` derivation/label/attribution distribution; `UiMap` + `UiMapAssignment` + `AreaTable` 42/42 join; example IDs; 42/1,421 denominator.
- Live state: `curl` status probes (`/vendors`, `/trainers`, `/api/v1/vendors`, `/api/v1/trainers` 404; `/zones/44`, `/api/v1/zones/44`, `/items/19019` 200; no drop/vendor/range strings); `/api/v1/manifest` layers/build/code; systemd `oracle-rare.conf` ExecStart (no `--polestar-db`).
- Child-claim rule: no child claims are used in this brief; every count above was re-derived this session.

---

## 13. Done criteria for this brief

This brief is complete when `docs/evidence/HELD-DATA-PARITY-BRIEF.md` is committed at the repo root by explicit path with: all four surfaces spec'd (routes, anatomy, honest states, API, layers/conflicts, attribution, flip criteria), verified re-derived counts and pins, the §4/§5 row mapping correction, the slice plan with `server.py` hotspot coordination, ruling reconciliation citing `references/world-layer.md` and `THIRD_PARTY-NOTICES.md` (no notices edit), a non-empty decision section (D1–D5), out-of-scope, and the smallest first slice (Slice 0; or Slice 0 + 1 for a visible proof).
