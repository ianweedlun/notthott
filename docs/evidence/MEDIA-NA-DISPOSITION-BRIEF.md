# MEDIA-NA-DISPOSITION-BRIEF — disposition every N/A cell on the coverage matrix

**Status:** dated discovery brief (docs only — this file is the only repo file written; no code changes, no `gaps.json` edit, no FEATURES/PLAN edit, no cards cut, no push).
**Date:** 2026-12-24 · **Task:** `t_34c0e347` · **Author:** fry (discovery scout)
**Base:** branch `brief/media-na-disposition-t_34c0e347` off `993a907` (the deployed sha named on the card). While this brief was being written `main` advanced to `178ee57` (ask capnote fix); the coverage matrix was re-fetched on both and is identical: **68 ok / 32 n-a / 0 missing**.
**Live enumeration:** `GET http://127.0.0.1:8123/api/v1/coverage` — snapshot `retrieved_at=2026-12-24T15:52:24+00:00`, `code=993a907`, build `1.60.1.71619`, key `2544a6cbf19971cf97258bcc87b3285c`, locale `enUS`, `dbcache_status=applied`. Re-fetched `15:59:14Z` (`code=178ee57`) — same 32 n-a cells, same evidence strings, `missing: []`.
**Measurements run:** 2026-12-24T15:55Z–16:05Z, read-only `sqlite3` (`mode=ro`) on the serving client layer and the pinned world/oracle/annotation stores (exact files and pins in §10).
**Answer to the owner question** ("Are we planning to implement all of those NAs?"): **No — only 8 of the 32 are worth planning, 1 is a genuine data gap, and 23 are N/A by design.** The "~40 N/A cells" estimate was high: the live matrix has exactly **32** n-a cells, all in the four media facets. Nothing in the matrix is currently `missing` (`missing: []`).

---

## 0. Answer in one paragraph

Every one of the 32 n-a cells on `/api/v1/coverage` is a scope marker from `MEDIA_SCOPE` (`toolkit/notthott/coverage.py:55-60`), not a data-gap claim. Dispositioning them cell-by-cell against the pinned `1.60.1.71619` client export, the deployed oracle (`oracle-v1.3-2026-12-23.sqlite`), the wired world layers and the existing sidecars gives: **8 surfaceable-from-held-data** (spell icon, item-set icon, spell trainer map, NPC portrait/family icon, dungeon map, quest map, item source map, object model), **23 not-applicable-by-design** (facet has no meaning for the kind), and **1 genuinely-missing** (`dungeon.media_icon`: the client schema has the two icon slots but both are 0-populated in this build and in Era 1.15.9 — proposed for the gaps registry, not a slice). The two cheapest wins are **`spell.media_icon`** (32,923 spells have a `SpellMisc.SpellIconFileDataID` and the icon sidecar already holds 2,459/2,490 of the distinct PNGs — only the spell record hero/API don't surface it) and **`item_set.media_icon`** (520/545 sets can derive an icon from a member item whose PNG is already sidecar-served). The biggest is **`object.media_model`** (6,208 objects resolve to 1,181 distinct `GameObjectDisplayInfo.FileDataID`s; export them in 2–3 model slices). The other five surfaceable cells are real but partial and must carry their measured coverage (quest map 6,167/6,362 = 97%; dungeon map 35/47 = 74% via a community layer only; spell map 703/33,197 = 2.1%; item map 2,776/32,104 = 8.6%; NPC icon 540/15,829 = 3.4%).

| Disposition | Cells | What it means |
| --- | ---: | --- |
| **1. Surfaceable-from-held-data** | **8** | facet meaningful for the kind AND measured data held → slice list in §3 |
| **2. Not-applicable-by-design** | **23** | facet has no meaning for the kind → wording proposal in §4; not debt |
| **3. Genuinely-missing** | **1** | facet meaningful, datum absent from every DB2 table in the pinned build → gaps patch in §5 |
| **Total n-a** | **32** | every live n-a cell enumerated once in §2 |

---

## 1. Method and measurement pins

1. **Enumeration, not hand-copy.** The 32 cells were extracted programmatically from the live `/api/v1/coverage` payload (`matrix[kind][surface].status == "n-a"`), kept with each cell's live `evidence` string, and compared across the `993a907` and `178ee57` snapshots. All 32 appear exactly once in §2.
2. **Client counts.** Primary: `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` — build `1.60.1.71619`, key `2544a6cb…`, `dbcache_status=applied`, `dbcache_sha256=0f6e676b…`, exported `2026-12-23T16:05:06Z`, `source=cdn`, **1,165 tables** (1,161 DB2 + `_meta`/`_tables`/`_columns`/`_hotfixes`). This is the client layer the live process serves and the layer behind `/api/v1/coverage` counts (item 32,080, spell 33,197, etc.).
   - Cross-check: the base dump `/home/ian/notthott-data/repin-71619/base/wowf-1.60.1.71619-cdn.sqlite` (same build, `dbcache_status=missing`, exported `2026-12-23T13:16:12Z`, also 1,165 tables) was measured for every D1 client count; where it differs it is noted inline (item icon 30,398 vs 30,462; spell icon distinct spells 32,304 vs 32,923; `Map` 80 vs 81; `CreatureDisplayInfo` 14,231 vs 14,238). The live API and this brief use the serving layer; the base numbers are quoted so a reader can reconcile the two files.
3. **World/oracle counts.** Deployed oracle `oracle-v1.3-2026-12-23.sqlite` (rules 1.3, the `--oracle` arg of the live process): `items` 32,104 · `npcs` 15,829 · `objects` 14,716 · `quests` 6,362 · `oracle_item_sources` 39,177 · `oracle_trainers` 423 · `oracle_trainer_services` 867 · `oracle_vendors` 68 · `oracle_vendor_stock` 1,062. (v1.4 has the same base row counts; only `oracle_zone_levels` differs. Counts were re-measured on v1.3 because v1.3 is what is served.)
4. **Display mappings.** `world-eglink-36695d33.sqlite` (source_version `36695d33`, target build `1.60.1.71542`, retrieved `2026-12-22T19:08:52Z`, CC BY 4.0): `creature_details` 6,398 rows with `displays_json`, `object_details` 6,212 rows (6,208 with `display_id > 0`). These are the only held world→client display joins: all 6,398 match oracle NPC ids, 6,208 match oracle object ids.
5. **Sidecar facts.** Icon sidecar `/home/ian/notthott-icons` (outside the repo): `icons-map.json` + 4,742 PNGs, build `1.60.1.71542`; measured against the 71619 FDID sets: 2,459/2,490 spell FDIDs present, 3,403/3,436 item FDIDs present, 4,505/4,539 union present (34 union FDIDs absent; the extraction failures/absent list is recorded in `icons-map.json.missing`). Model manifest `/home/ian/notthott-artifacts/models-71542` (outside the repo): 1,502 rows, 1,473 `status=exported`, build `1.60.1.71542`; 22 object FDIDs are already among its exported creature/item FDIDs.
6. **Client-capability rule (PLAN.md §19).** This brief makes no "client cannot" claim outside the checked surface. The pinned export is the install-wide DB2 surface (**all 1,161 DB2 tables**, every column scanned for `icon|portrait|texture|atlas|model|display`); CASC/Lua/XML was **not** enumerated, and that limit is stated wherever it matters (§5, §8).
7. **Art provenance.** The icon sidecar and model store live outside the repo; no Blizzard art or derived binaries in git. D1 slices reuse the existing extraction/serving pipeline rather than adding art to the repo.

---

## 2. All 32 N/A cells — enumeration and disposition

Enumerated from the live API (32 rows, each cell once). `Live evidence` is verbatim from `/api/v1/coverage` at `993a907`, `retrieved_at=2026-12-24T15:52:24+00:00`.

| # | Cell | Live evidence | Disposition | Evidence / slice |
| ---: | --- | --- | --- | --- |
| 01 | `item.media_map` | map facet is zone/npc/object-only here | **1 — surfaceable** | D1-7 · item sources 2,776/32,104 mappable |
| 02 | `spell.media_icon` | icon facet is item-only in this deployment | **1 — surfaceable** | D1-1 · SpellMisc icon 32,923 spells; sidecar has PNGs |
| 03 | `spell.media_map` | map facet is zone/npc/object-only here | **1 — surfaceable** | D1-3 · trainer services 867 / 703 spells with positions |
| 04 | `spell.media_model` | model facet is item/npc-only in this slice | **2 — by design** | spell FX attachments ≠ record model (§4.3) |
| 05 | `quest.media_icon` | icon facet is item-only in this deployment | **2 — by design** | no per-quest icon field; QuestInfo 7 rows has none (§4.3) |
| 06 | `quest.media_map` | map facet is zone/npc/object-only here | **1 — surfaceable** | D1-6 · 5,980 spawn + 3,879 zone; 6,167/6,362 union |
| 07 | `quest.media_model` | model facet is item/npc-only in this slice | **2 — by design** | no quest model concept (§4.3) |
| 08 | `quest.media_tooltip` | tooltip facet is item/spell-only here | **2 — by design** | record-page hero tooltip is item/spell; hover embed covers quest (§4.4) |
| 09 | `npc.media_icon` | icon facet is item-only in this deployment | **1 — surfaceable** | D1-4 · 101 portraits/51 FDIDs; 540 NPCs reachable (3.4%) |
| 10 | `npc.media_tooltip` | tooltip facet is item/spell-only here | **2 — by design** | hover embed already supports npc; no hero tooltip card (§4.4) |
| 11 | `object.media_icon` | icon facet is item-only in this deployment | **2 — by design** | no per-object icon field in any DB2 table (§4.3) |
| 12 | `object.media_model` | model facet is item/npc-only in this slice | **1 — surfaceable** | D1-8 · GDI 3,261 FileDataIDs; 6,208 objects / 1,181 FDIDs |
| 13 | `object.media_tooltip` | tooltip facet is item/spell-only here | **2 — by design** | hover embed supports object; no hero tooltip card (§4.4) |
| 14 | `zone.media_icon` | icon facet is item-only in this deployment | **2 — by design** | zones carry map art, no icon column (§4.3) |
| 15 | `zone.media_model` | model facet is item/npc-only in this slice | **2 — by design** | zone media is the map, not a record model (§4.3) |
| 16 | `zone.media_tooltip` | tooltip facet is item/spell-only here | **2 — by design** | no tooltip-card concept for zones (§4.4) |
| 17 | `dungeon.media_icon` | icon facet is item-only in this deployment | **3 — genuinely missing** | D3-1 · LFG icon 0/76, encounter icon 0/403; gaps patch §5 |
| 18 | `dungeon.media_map` | map facet is zone/npc/object-only here | **1 — surfaceable** | D1-5 · 35/47 dungeons via cjber (community layer) |
| 19 | `dungeon.media_model` | model facet is item/npc-only in this slice | **2 — by design** | dungeon media is map + encounters (§4.3) |
| 20 | `dungeon.media_tooltip` | tooltip facet is item/spell-only here | **2 — by design** | no tooltip-card concept for dungeons (§4.4) |
| 21 | `item_set.media_icon` | icon facet is item-only in this deployment | **1 — surfaceable** | D1-2 · 520/545 sets derive from member item icon |
| 22 | `item_set.media_map` | map facet is zone/npc/object-only here | **2 — by design** | sets have no location of their own; only 18/545 via members (§4.3) |
| 23 | `item_set.media_model` | model facet is item/npc-only in this slice | **2 — by design** | no set model; members have item models (§4.3) |
| 24 | `item_set.media_tooltip` | tooltip facet is item/spell-only here | **2 — by design** | no set tooltip card (§4.4) |
| 25 | `faction.media_icon` | icon facet is item-only in this deployment | **2 — by design** | Faction has no icon field (§4.3) |
| 26 | `faction.media_map` | map facet is zone/npc/object-only here | **2 — by design** | factions are not geographic records (§4.3) |
| 27 | `faction.media_model` | model facet is item/npc-only in this slice | **2 — by design** | no faction model (§4.3) |
| 28 | `faction.media_tooltip` | tooltip facet is item/spell-only here | **2 — by design** | no faction tooltip card (§4.4) |
| 29 | `reputation.media_icon` | icon facet is item-only in this deployment | **2 — by design** | same collection as faction; no icon field (§4.3) |
| 30 | `reputation.media_map` | map facet is zone/npc/object-only here | **2 — by design** | not geographic (§4.3) |
| 31 | `reputation.media_model` | model facet is item/npc-only in this slice | **2 — by design** | no reputation model (§4.3) |
| 32 | `reputation.media_tooltip` | tooltip facet is item/spell-only here | **2 — by design** | no reputation tooltip card (§4.4) |

**Tally:** 8 disposition-1 · 23 disposition-2 · 1 disposition-3 = 32 n-a; 68 ok; 0 missing; 100 cells.

---

## 3. Disposition 1 — surfaceable-from-held-data (8 cells)

Ranked cheapest/clearest first, sequenced **after** PLAN.md §18 Sequence C's current head (the coverage/gap dashboard and the other C items are live) and the in-flight `MODEL-VIEWER-BRIEF` stage-2 expansion (`t_413a6b35`). `object.media_model` is an extension of that model brief, not a parallel workstream. Effort is rough discovery grade: **S** = one small card/1–2 days; **M** = 2–5 days; **L** = multi-slice batch (model export).

### D1-1 · `spell.media_icon` — S (smallest first slice)

- **Data citation.** Serving export `Item`-adjacent spell tables: `SpellMisc` 33,176 rows; `SpellMisc.SpellIconFileDataID > 0` on **33,034 rows / 32,923 distinct `SpellID` / 2,490 distinct FDIDs**; join to `SpellName` (33,200 rows) gives 32,923 of the 33,197 served spells (99.2%) a non-zero icon. Base cdn dump: 32,304 distinct spells / 2,490 FDIDs (same FDID set). Sidecar `icons-map.json`: `spell_distinct_fdid` 2,490; measured against the 71619 set **2,459/2,490 PNGs present** (31 absent, 34 union absent) — the extraction failure list already exists in `icons-map.json.missing`.
- **What exists today.** Search rows already carry `icon_id` for spells (`server.py:1275-1345`; `DESIGN.md:49` says spell FDIDs come from the sidecar map/search rows). The spell **record API** has no `icon_id` field (live `/api/v1/spells/87` `fields` = name/subtext/description/aura_description/power_cost) and the spell **record template** only renders an icon when `is_item` (`records_surface.py:201`). The coverage cell is n-a because `MEDIA_SCOPE["media_icon"] = {"item"}` (`coverage.py:56`).
- **Pipeline assessment — reuse.** Existing `icons-map.json`/PNG sidecar already contains the spell icons; no new extraction required. Work is: add `icon_id` to the spell record schema/API (source `client:SpellMisc.SpellIconFileDataID`, per-row provenance), render the item-style icon tile in the spell hero (placeholder when FDID 0 or PNG absent), and (after QA) widen the coverage `media_icon` scope + definition. Optional: extract the 31 absent spell FDIDs via `nicextract` (same recipe) if a completeness pass is wanted; not required for the first card.
- **Slice proposal.** One card: spell API `icon_id` + spell hero icon tile + tests (API↔SQL parity for 3 sample spells incl. one zero-icon spell; no empty-src `<img>`; server-rendered JS-off). QA gate: live `/spells/87` shows `/icons/<fdid>.png` at both 1440 and 390, detector clean; `/api/v1/spells/87` `fields.icon_id` equals `SpellMisc.SpellIconFileDataID`; a zero-icon spell renders the deliberate placeholder; coverage cell `spell.media_icon` becomes `ok` with evidence "32,923 SpellMisc rows with SpellIconFileDataID > 0; icons sidecar configured"; page↔API parity cell check; provenance chip cites `client:SpellMisc.SpellIconFileDataID`.
- **FEATURES §4 cross-check.** Deepens **"Spell lookup + detail"** (line 334, currently `exists (live); parity needed on depth`); does not flip it on its own. Icon is also a prerequisite for the "Spell tooltip resolution" row's rendered-tooltip claim (line 343) but not a flip. Flip only after live + QA-signed per GOAL.md:25-26.

### D1-2 · `item_set.media_icon` — S

- **Data citation.** `ItemSet` 545 rows; `ItemSet.ItemID_0..ItemID_16` slots contain 3,141 member references. **520/545 sets (95.4%)** have at least one member item with `Item.IconFileDataID > 0`; all 520 resolve to an icon FDID already present in the icon-sidecar PNGs (0 missing among the chosen first-member icons). 25 sets (4.6%, mostly unnamed/empty) have no member icon and must render a placeholder.
- **What exists today.** `/item-sets/{id}` and `/api/v1/item-sets/{id}` render set name/members/bonuses (`server.py:3876-3925`, `schema.py:1841+`) with no icon; `records_surface.py:201` restricts the tooltip icon to items.
- **Pipeline assessment — reuse.** No new art: derive `icon_id` from the first member item with `IconFileDataID > 0` (record the derivation honestly: `derived: client:ItemSet.ItemID_* → client:Item.IconFileDataID`); reuse the existing item icon sidecar. Add `icon_id` to the set record API schema and an icon tile to the set page header/list (optional index row icon).
- **Slice proposal.** One S card: schema field + template icon tile + tests (520 sets with derived icon; 25 placeholder; API equality; JS-off). QA gate: `/item-sets/201` renders the derived icon at 1440/390, detector clean; API `fields.icon_id` matches the derived SQL; a no-member-icon set renders the placeholder; coverage cell `item_set.media_icon` `ok`; provenance says derived-from-member; page↔API parity.
- **FEATURES §4 cross-check.** Deepens **"Item sets"** (line 337, currently `exists (live)`); no row flip claimed.

### D1-3 · `spell.media_map` — S–M

- **Data citation.** Deployed oracle: `oracle_trainer_services` **867 rows / 703 distinct `spell_id`**; `oracle_trainers` 423 rows, **15 with non-empty `positions_json`** (the EG Link trainer sample), and all 15 trainer NPC ids are in `oracle_npcs` with `spawn_count > 0` (`oracle_trainers` + `npcs` spawn JSON: 10,631 NPCs with spawns overall). Every one of the 703 distinct trainer spells resolves to at least one trainer NPC with positions/spawns. Coverage: **703 / 33,197 served spells = 2.1%**.
- **What exists today.** `/spells/{id}` and the record API already render a **"Taught by"** section (`trainers_surface.py:1497-1618`; live `/spells/87` shows "No trainer recorded for this spell in either layer (867 observed services; 1,202 class-list spells)"), with build/layer attribution and honest `taught_by` gaps. It is a text/table, **not** a map. The zone/NPC/object map component already exists (`zone_map.py:1594-1945`, per-record "Spawn map"; `/zones/{id}`).
- **Pipeline assessment — reuse.** Reuse the `zone_map` pin component and `oracle_trainers.positions_json`/`oracle_npcs.spawns`; add a small "Where to learn it" map under the existing "Taught by" block only when the spell has recorded trainer positions. Label the source layer (`world:eglink` 36695d33, CC BY 4.0) and the coverage (703/33,197); no map for the other 97.9% spells, with the existing honest "no trainer recorded" text unchanged. Note the cjber class-list (1,202 spells) has no per-NPC positions — do not invent pins from it.
- **Slice proposal.** S–M card (schema join + template + map markup + JS-off pin table). QA gate: `/spells/{a trainer spell}` renders the map with pin count equal to SQL (`oracle_trainer_services` × positioned trainers); a non-trainer spell renders no map and keeps the honest text; `/spells/{id}` JS-off shows the pin table; 1440/390 detector clean; provenance chip for pin layer; coverage cells: spell.media_map `ok` with `703 spells in 867 trainer services with positioned trainers`.
- **FEATURES §4 cross-check.** Deepens **"Shows where to learn them"** parity in **"Vendors / trainers"** (line 340, Delivered) and **"Spell lookup + detail"** (line 334, depth); no flip.

### D1-4 · `npc.media_icon` — S–M (deliberately honest partial)

- **Data citation (measured, not assumed).**
  - `CreatureDisplayInfo` 14,238 rows (base cdn 14,231): `PortraitTextureFileDataID > 0` on **101 rows / 51 distinct FDIDs**; `PortraitCreatureDisplayInfoID > 0` on 5 rows. `CreatureFamily.IconFileID > 0` on **25/27 rows**.
  - Wired display join: `world:eglink.creature_details.displays_json` covers **6,398 oracle NPCs** (all in the 15,829 oracle NPC ids); resolving those displays through `CreatureDisplayInfo` gives **34 oracle NPCs with a portrait texture (0.21%)** and **506 oracle NPCs with a family icon (3.2%, 23 families per HELD-DATA-FEASIBILITY §1)**; union **540/15,829 = 3.4%**. 15,289 NPCs have neither in the held layers.
  - Sidecar: the 47/51 portrait and 25/25 family FDIDs already have PNGs in `/home/ian/notthott-icons` (they overlap the item/spell sets); only **4 portrait FDIDs** would need `nicextract` to complete the 51.
  - Install-wide DB2 scan: all 1,161 DB2 tables were scanned for `icon|portrait|texture` columns; no other per-NPC portrait table exists in this build (no `UnitPortrait` table). CASC/Lua not enumerated.
- **What exists today.** `/npcs/{id}` and `/api/v1/npcs/{id}` have no icon field; search rows do not carry an NPC icon (`server.py:1326-1345` only items/spells have `icon_id`). The NPC page shows model/spawn data only when resolved; there is no icon tile.
- **Pipeline assessment — reuse + small new extraction.** Reuse the icons sidecar (extract the 4 missing portrait FDIDs via `nicextract`); build an NPC→portrait/family map from `oracle_npcs.id → world:eglink.creature_details.displays_json → CreatureDisplayInfo.PortraitTextureFileDataID` and `creature_details.family → CreatureFamily.IconFileID`. New small template/API field. Must label the two tiers distinctly: **portrait** (34 NPCs, per-NPC art) vs **family icon** (506 NPCs, generic family glyph) vs **placeholder** (15,289 NPCs). Never present a family glyph as a portrait.
- **Slice proposal.** S–M card; optionally split: (a) portrait-only (34 NPCs, tiny) or (b) portrait + labelled family fallback (540 NPCs). Default: implement both tiers with the explicit label and a placeholder for the rest; render the icon only when a FDID exists. QA gate: an NPC with a portrait shows `/icons/<fdid>.png` with "portrait" provenance; a family-only NPC shows the family icon labelled "family icon"; a no-icon NPC shows the placeholder (never a broken `<img>`); API parity for the 3 cases; 1440/390 detector clean; coverage cell `npc.media_icon` becomes `ok` with evidence stating the measured 540/15,829 coverage (not "all NPCs"), and the coverage definition is rewritten to say "portrait or family icon where held".
- **FEATURES §4 cross-check.** No §4 row flips; adds depth to NPC records (not a named row; the "Pets / mounts" row is unrelated and not touched). If the owner expects an icon for **every** NPC, the 15,289-NPC remainder is a separate install-wide gap candidate — see §7 open decision 2.

### D1-5 · `dungeon.media_map` — M (community-layer dependency, honest 35/47)

- **Data citation.** 47 dungeon page ids (coverage count query: `Map` rows with `InstanceType IN (1,2)` + `DungeonEncounter`, id 13 excluded; the schema's `_dungeon_page_rows` additionally lists encounter-only MapID 3002 → 48 index rows; the 47-count is the coverage kind). Map sources for the **47**:
  - `annot:cjber.dungeon_zones.instance_map_id` **35/47**; `dungeon_entrances.instance_map_id` **25/47** (42 entrance pins); union **35/47 (74.5%)**.
  - Client `UiMapAssignment`: **0/47** via `MapID`; **0/47** via `Map.AreaTableID` → `UiMapAssignment.AreaID` (22 maps have a non-zero `AreaTableID`, none matches an assignment area). `Map` rows have `Directory` on all 47.
  - **12/47 with no map source:** 2720 The Searing Basin, 2791 Storm Cliffs, 2804 The Crystal Vale, 2921 Naxxramas, 2970 The Drowned City, 2974 Blackmaw Hold, 2981 Hyjal Summit, 2994 Alcaz Prison, 3001 The Shaper's Terrace, 3039 Krol'dok Stronghold, 3049 Archimonde's Fall, 3052 The Barrow Deeps. Honest empty state required; do not invent a map.
- **What exists today.** `/dungeons/{id}` live page shows Details (name, type, level range, group size, encounters) with no map (`schema.py:1637-1800`, `records_surface.py:664`); `/zones/{id}` already renders the map component (`zone_map.py`) and `/zones/{id}` has a "Dungeons" section whose join is `Map.AreaTableID` only (`schema.py:2128+`).
- **Pipeline assessment — reuse + new join.** Reuse `zone_map` map rendering; new join `dungeon map id → cjber.dungeon_zones.zone_ui_map_id` (+ `dungeon_entrances` x/y pins) and an honest empty state for the 12. **Source caution:** the only map join is `annot:cjber` (skillup/tweaks, GPL-3.0-or-later, CMaNGOS server-derived, low confidence per FEATURES line 340 / HELD-DATA-FEASIBILITY §1) — label it as derived/community, not client data; `UiMapAssignment` is client and has zero instance-map joins. Do **not** claim the client lacks dungeon maps; the check here is the pinned export only.
- **Slice proposal.** M card: schema map field (community layer provenance), template "Map" section before/after Details, JS-off pin table, 12 honest no-map states. QA gate: `/dungeons/36` (Deadmines, 35/47) renders pins equal to cjber `dungeon_entrances` for map 36 and labels the layer; one of the 12 (e.g. `/dungeons/2921`) renders the honest "no map recorded in wired layers" state; API parity; 1440/390 detector clean; coverage cell `dungeon.media_map` `ok` with evidence `35/47 dungeons have a community-layer map source (cjber); 12 honest empty`; page↔API parity.
- **FEATURES §4 cross-check.** Deepens **"Dungeons / raids"** (line 339, `exists (live); parity needed on depth`, carded `t_8ad85a71`); no flip.

### D1-6 · `quest.media_map` — M (strongest coverage of the map slices: 97%)

- **Data citation.** Deployed oracle `quests` **6,362** rows; `givers`/`finishers` JSON lists of `{id, kind}`. Joined to `oracle_npcs` (`spawn_count > 0`: 10,631) and `oracle_objects` (`spawn_count > 0`: 7,677): **5,980 quests (94.0%)** have at least one giver/finisher NPC or object with spawn points. Separately, **3,879 quests** have `quests.zone` in `UiMapAssignment.AreaID`; union **6,167/6,362 = 96.9%** have a mappable giver/finisher spawn or zone. (World v2 `quests` 4,244 has `giver_npcs`/`finisher_npcs` JSON too — available as fallback; the oracle layer is the served synthesis.) The remaining 195 quests have neither (e.g. item-start / no map coords) → honest no-map state.
- **What exists today.** Quest record pages/API are live, with guide/checklist and givers/finishers rendered as text/links; no map section on `/quests/{id}`. `zone_map.py` already renders multi-pin maps for zones and single-record spawn mini-maps for NPCs/objects; the `area` ask graphic is separate.
- **Pipeline assessment — reuse.** Reuse `zone_map` pin rendering and the oracle giver/finisher JSON + `npcs`/`objects` spawn JSON. New: a quest-page multi-pin map (givers, finishers; optional star/zone fallback); group pins by map; cap with "N pins, table lists all" rule like zone maps; label each layer/build (oracle rules 1.3, world layers). Pin provenance per pin (source layer + build). New template section only.
- **Slice proposal.** M card: schema `map` field (or template-side join), map + JS-off SSR pin table, honest no-map state for 195, tests for giver/object/zone pin counts. QA gate: `/quests/5` (givers/finishers with spawns) renders map pins equal to SQL; one no-map quest renders honest state; JS-off table matches pin count; 1440/390 detector clean; coverage cell `quest.media_map` `ok` with evidence `5,980 quests with giver/finisher spawns; 3,879 with zone assignment; 6,167 union of 6,362`; page↔API parity; provenance layer labels.
- **FEATURES §4 cross-check.** Deepens **"Quest lookup + detail"** (line 335, `exists (live); parity needed`) and **"Interactive maps + pins"** (line 338); no flip.

### D1-7 · `item.media_map` — M (thin coverage: 8.6%, honest "recorded sources only")

- **Data citation.** Deployed oracle `oracle_item_sources` **39,177 rows** covering **2,379 distinct items** (`source_kind`: npc 37,818 rows / 1,979 items, object 1,339 / 533, item 20 / 20); **2,226** of those items have a source row whose NPC/object has `spawn_count > 0`; **570** items are sold by the 68 `oracle_vendors` with non-empty `positions_json`; union **2,776 distinct items = 8.6% of 32,104 oracle items** (8.7% of the 32,080 served). 2,226 + 570 − 2,776 = 20 overlap. No client loot table exists (`CLIENT-COVERAGE.md` line 133: 0/14,889) — this is world-layer data, never present it as client-sourced.
- **What exists today.** `/items/{id}` already has **"Where this item comes from"** (`held_drops.py:440-571`) and **"Sold by"** (`vendors_surface.py:872-927`) text/table sections with honest "No drop source recorded in either wired layer" notes; no map. The map component exists (`zone_map.py`).
- **Pipeline assessment — reuse.** Reuse `zone_map` and the held drops/vendor joins; add an item "Source map" multi-pin section with pins from source NPC/object spawns and vendor positions; group by map; show source layer (polestar/eglink) + chance where present; do not imply a complete census (the page already states Polestar 1,774 / EG 773 source coverage). New template + join only.
- **Slice proposal.** M card (multi-source pins, map grouping, chance/label). QA gate: `/items/{an item with mapped source}` renders map pins matching SQL; `/items/19019` (no source) renders the existing honest no-source text and no empty map; JS-off pin table; 1440/390 detector clean; coverage cell `item.media_map` `ok` with evidence `2,776/32,104 items have a mapped drop/vendor source; 2,226 spawn + 570 vendor`; provenance labels; page↔API parity.
- **FEATURES §4 cross-check.** Deepens **"Item lookup + detail"** (line 333, depth) and **"Interactive maps + pins"** (line 338); no flip.

### D1-8 · `object.media_model` — L (2–3 export slices; extends MODEL-VIEWER-BRIEF)

- **Data citation.** `GameObjectDisplayInfo` **3,282 rows; 3,261 with `FileDataID > 0`; 3,234 distinct FDIDs** (base cdn identical: 3,261). `GameObjects` (client placed subset) 1,526 rows / 99 distinct `DisplayID` → all 99 resolve to a `GameObjectDisplayInfo` row. Wired world join: `world:eglink.object_details` 6,208 oracle objects have `display_id > 0`; **6,208/14,716 oracle objects (42.2%)** resolve through `GameObjectDisplayInfo` to a non-zero `FileDataID`; **1,181 distinct object FDIDs**. 8,508 oracle objects have no display mapping in the held layers. **Already in the model manifest:** 22 of those 1,181 FDIDs are among the exported 1,473 (they came in via the creature/item first-set selection; 110 oracle objects resolve to them). The 2 pre-schema spike rows (`202316` elevatorcar.m2, `113750` gianttotem.wmo) exist in `manifest.json` without `status=exported`, so the manifest gate (`server.py:2078-2101`) does not serve them. Remaining work: **1,159 distinct FDIDs** (1,181 − 22).
- **What exists today.** Model viewer is live for the two slice-fixture pages (item 19019, NPC 2671) plus honest empty states (`server.py:2325-2426`); `/models/coverage` reports live counts; the manifest pipeline is `toolkit/scripts/model_slice1b_batch.py` (1,500 requested → 1,473 exported, 27 export-failed; `hated-wow-mcp 0.10.1`/`wow.export 0.2.19`; ~0.025 s export wall mean per asset, validator external). Objects have **no** viewer section (`_model_section_html` has item/npc branches only; `records_surface` doesn't call it for objects).
- **Pipeline assessment — reuse with a new selection set.** Reuse the model manifest/pipeline, viewer JS and `/models/coverage`; add an object model-key → `GameObjectDisplayInfo.FileDataID` join and a `kind: object` selection batch. **WMO caveat:** object FDIDs mix M2 (doodads/props) and WMO (structures); MODEL-VIEWER-BRIEF §10 ruled WMO→GLTF allowed as a labelled side pane/blockout (texture-simplified, doodad-free; owner ruling 2026-12-23), WMO→OBJ remains unusable. Label WMO-derived entries as blockout/side-pane; never present them as hero-fidelity. Estimate: 1,159 FDIDs ≈ 2.4 batches at the measured 500/batch first-set; with the observed 27/1,500 (~1.8%) export-failure rate budget ~1,200 requested; export is fast (measured 0.025 s mean export wall; the long pole is validation/staging). Art lives outside the repo; no download affordance.
- **Slice proposal.** Split into: (a) object model key + manifest selection query + coverage counts (S–M, no new assets yet); (b) export batch 1 (~500 FDIDs, M); (c) batch 2 (~500, M); (d) batch 3 (~159 + retries, S) + object record template viewer/empty state (M). QA gate (per slice): `/objects/{an object with an exported FDID}` renders the model section, table shows manifest SHA/bytes/build pin; an object with no display row renders the honest "no model recorded in wired layers" state (not "client cannot"); `/models/coverage` manifest counts update; WMO rows carry the blockout label; 1440/390 detector clean; coverage cell `object.media_model` `ok` with evidence stating the measured 6,208/14,716 object→FDID reach; page↔API parity.
- **FEATURES §4 cross-check.** No §4 row flips; this extends **`docs/evidence/MODEL-VIEWER-BRIEF.md`** (owner-approved model work) and its `/models/coverage`; 3D models are not a §4 parity row today. Do not flip any §4 row.

---

## 4. Disposition 2 — not-applicable-by-design (23 cells)

These are **scope statements, not debt**. The facet has no meaning for the kind: there is no per-record datum to surface, or the facet's definition (record-page hero tooltip card) is intentionally item/spell-only. Grouped so §4.1–§4.4 can be checked against §2.

### 4.1 Model × non-model kinds (7 cells)

`spell.media_model`, `quest.media_model`, `zone.media_model`, `dungeon.media_model`, `item_set.media_model`, `faction.media_model`, `reputation.media_model`.

- **Spells (the named by-design example).** A spell has no single record model. The held tables are visual-effect attachments, not a record model: `SpellVisualEffectName` 3,036 rows (2,869 with `ModelFileDataID > 0`, 2,376 distinct FDIDs), `SpellVisualKitModelAttach` 9,160 rows, `SpellXSpellVisual` 21,244 rows / 21,031 distinct spells — many models per spell, per visual, none is the record's model. A "spell visual preview" would be a separate feature choice, not the `media_model` facet (open decision 5).
- **Quests / zones / dungeons / item sets / factions / reputation.** No model column or concept exists for these kinds anywhere in the 1,161 DB2 tables; zones and dungeons are represented by maps (the map facet), item sets by member items, factions/reputation by text/relations. Adding a 3D section would be a new product concept, not surfacing held record media.

### 4.2 Map × non-geographic kinds (3 cells)

`faction.media_map`, `reputation.media_map`, `item_set.media_map`.

- Factions and reputation are not geographic records; they have no location of their own (their quests/rewards may be on maps, but that is a property of the linked quest/item, not the faction record).
- Item sets have no location of their own: only **18/545 sets (3.3%)** have any member item with a mapped source/vendor (measured via `oracle_item_sources` + `oracle_vendors` positions); the location belongs to the member items and is covered by `item.media_map` (D1-7). Do not build a second set-level map; cross-link from a set to its members once D1-7 is live.

### 4.3 Icon × no-icon kinds (5 cells)

`quest.media_icon`, `object.media_icon`, `zone.media_icon`, `faction.media_icon`, `reputation.media_icon`.

- Install-wide DB2 scan (all 1,161 tables, every icon/portrait/texture/atlas column): **no per-quest icon field** (`QuestInfo` 7 rows carries `InfoName_lang`/`Type`/`Modifiers`/`Profession` only; in-game quest markers such as the exclamation mark are fixed UI glyphs, not per-record art), **no per-object icon field** (`GameObjects` 1,526 / `GameObjectDisplayInfo` 3,282 carry display/model data only; `GameObjectArtKit` 16 rows has texture variations, no icon; `LockType.TrackingIcon` is not per-object), **no per-zone icon field** (`AreaTable` 1,421 / `UiMap` 60 carry names and map art; `AreaPOI.Icon` 372 is per-POI), **no per-faction/reputation icon field** (`Faction` 253 has no icon; `FactionGroup` 4 rows has honor/conquest currency textures, not faction icons; `FriendshipReputation.TextureFileID` exists on 1 row only).
- These are conceptual absences, not missing data: the kind's media are its map/name/relations (zones/dungeons use maps; objects use models + spawn maps; quests use text/steps/map). CASC/Lua not enumerated; no claim beyond the DB2 scan is made (PLAN §19).

### 4.4 Tooltip × non-item/spell kinds (8 cells)

`quest.media_tooltip`, `npc.media_tooltip`, `object.media_tooltip`, `zone.media_tooltip`, `dungeon.media_tooltip`, `item_set.media_tooltip`, `faction.media_tooltip`, `reputation.media_tooltip`.

- **What the facet actually means.** `coverage.py:88-89`: "Item/spell records only: the record template renders the tooltip card." The record-page **hero tooltip card** is the WoW item/spell tooltip; there is no in-game tooltip card for a zone/dungeon/faction/reputation/object/item-set record. Quests and NPCs have in-game *unit/quest* tooltips, but the site deliberately uses its own record template hero for those kinds.
- **Important distinction (already implemented):** **hover/embeddable tooltips already support item, spell, quest, npc and object** — `_EMBED_JS` `KINDS = {item, spell, quest, npc, object}` (`server.py:917`), route `/embed/tooltips.js` (`routes.py:56`), prose at `server.py:1137-1182`. So n-a on `quest/npc/object.media_tooltip` does **not** mean "no tooltip anywhere"; it means no record-page hero tooltip card. Wording should say so (§4.5).
- Cross-check flag: FEATURES §4 line 353 still reads "Embeddable tooltips | Free item+spell JS | Not built; API exists | parity needed", which is stale relative to code (5 kinds supported). This brief does not edit FEATURES; flagged in §9 for the orchestrator/dwight.

### 4.5 Proposed coverage-page wording (so "N/A by design" stops reading as debt)

**Goal:** a reader must be able to tell three different non-ok states apart at a glance: *not yet surfaced (held data, planned)* vs *N/A by design (no work exists)* vs *missing (data absent / gap)*.

**Proposed state labels** (cell text, CSS class, API field — additive change; keep existing `status` values so current probe/tests keep working unless deliberately migrated):

| State | Cell text | Colour | API (`cell.disposition`, additive) | Meaning |
| --- | --- | --- | --- | --- |
| OK | `ok` | green `.cov-ok` | `null` | live and measured |
| Missing | `missing` | amber `.cov-missing` | `data_absent` | expected, not held; carries gap id |
| Held, planned | `n/a · held` | neutral/blue `.cov-held` | `held_pending_slice` | data held, slice planned (the 8 D1 cells until shipped; link the slice id) |
| N/A by design | `n/a · by design` | muted `.cov-na-design` | `by_design` | facet has no meaning for the kind (the 23 D2 cells) |

**Proposed page copy** (replace `coverage.py:396-406` + `407` section heading):

- Lead paragraph: "`n/a · by design` means the facet does not apply to that kind — it is not a gap and not planned work. `n/a · held` means the data is held and a slice is planned (see the linked brief/slice). `missing` means expected data is absent; only `missing` enters the gaps registry."
- Legend row above the matrix: three chips with counts (`ok 68 · n/a by design 23 · n/a held 8 · missing 0`).
- Split the "Missing and n-a cells" section into **three** tables: **Missing (data absent / gaps)**; **Held — not yet surfaced (planned slices)**; **N/A by design (no work planned)**. Today's single "Missing and n-a cells" table is what makes all 32 read like debt.
- Definitions table (`coverage.py:61-90`): move the scope out of the definition and into the wording, e.g.
  - `media_icon`: "Record-page icon from a client icon FileDataID + the icon sidecar. Live for item; held for spell, item_set, npc (portrait/family). By design for quest/object/zone/faction/reputation (no per-record client icon field). Dungeon has an icon slot that is 0-populated in this build — see gap `dungeon_icon_absent`."
  - `media_map`: "Record-page map pins. Live for zone/npc/object; held for item (recorded sources), spell (trainer positions), quest (giver/finisher pins), dungeon (community-layer maps, 35/47). By design for item_set/faction/reputation (not geographic records)."
  - `media_model`: "Exported 3D record model in the sidecar manifest. Live for item/npc; held for object (GameObjectDisplayInfo, 1,181 reachable FDIDs). By design for spell/quest/zone/dungeon/item_set/faction/reputation (no record model)."
  - `media_tooltip`: "Record-page hero tooltip card (in-game tooltip look). Live for item/spell; by design for other kinds. Hover/embeddable tooltips are a separate surface (`/embed/tooltips.js`) and already support item, spell, quest, npc and object."
- Per-cell reason strings for the 23 by-design cells should be short and non-debt-shaped, e.g. `"by design — factions are not geographic"`, `"by design — no record model for quests"`, `"by design — no per-quest icon in client DB2 (QuestInfo has no icon field)"`, `"by design — record-page hero tooltip is item/spell; hover embed covers quest"`, `"by design — dungeon media are map + encounters"`. Keep the measurement in the definitions/notes, not as an implied `missing`.
- **API:** keep `matrix[kind][surface].status` (`ok`/`missing`/`n-a`) for compatibility, add `disposition` (`by_design` / `held_pending_slice` / `data_absent`) and split `missing: []` semantics: add `n_a_held: [...]` and `n_a_by_design: [...]` lists so consumers don't sum n-a as debt. Do not change the status enum silently (it is checked by `toolkit/tests/test_coverage_dashboard.py` and the gap probe).

---

## 5. Disposition 3 — genuinely missing (1 cell)

### D3-1 · `dungeon.media_icon`

- **Why meaningful.** Dungeons/raids have an icon slot in the client schema: `LFGDungeons.IconTextureFileID` and `DungeonEncounter.SpellIconFileID` (a per-dungeon/per-encounter icon is the natural "record icon" for the kind, matching how items/spells/NPCs carry one). This is not "no concept"; it is a field that exists and is empty.
- **Measured evidence (DB2 install-wide scope).**
  - `LFGDungeons` 76 rows in 71619: **`IconTextureFileID > 0` on 0/76**. `DungeonEncounter` 403 rows: **`SpellIconFileID > 0` on 0/403**. Same on the base cdn dump (76/403 rows, 0 populated) and on the previous pin 71542 (76/403, 0 populated) and on Classic Era `classicera-1.15.9.71313.sqlite` (`LFGDungeons` 67 rows / `DungeonEncounter` 307 rows, 0 populated) — so this is not a one-build export accident.
  - All 1,161 DB2 tables in the pinned export were scanned column-by-column for `icon|texture|atlas`; tables with non-zero icon/texture columns that relate to maps/dungeons/instances are only `AreaPOI`/`AreaPOIState` (per-POI, 372/20) and `WorldMapOverlay` (texture dimensions), not per-dungeon record icons. `Map` has no icon column; `GroupFinderActivity` has no icon column.
  - **Install-wide limit (PLAN §19):** this is the full 1,161-table install-wide **DB2** surface + schema fields (WoWDBDefs derives them; the export populates them as 0). CASC/Lua/XML was **not** enumerated — if the in-game LFG pane draws dungeon icons from a UI atlas/Lua table rather than these DB2 columns, the record-level datum is still absent from DB2 but the "client cannot" verdict stays unverified at install scope. State exactly that; do not write "client-cannot".
- **Route:** gaps registry (proposed patch below), **not** a slice. No implementation card until/unless a CASC/Lua/atlas sweep produces a per-dungeon icon.

**Proposed `toolkit/notthott/data/gaps.json` entry — DO NOT APPLY, proposal only** (matches the existing 13-entry schema; `id` is unique against the current file):

```json
{
  "id": "dungeon_icon_absent",
  "title": "Dungeon/encounter record icon is 0-populated in client DB2",
  "layer": "client",
  "scope": "dungeon",
  "status": "open",
  "evidence": "Build 1.60.1.71619 (serving export wowf-1.60.1.71619.sqlite, 1,161 DB2 tables scanned): LFGDungeons.IconTextureFileID > 0 on 0/76 rows; DungeonEncounter.SpellIconFileID > 0 on 0/403 rows. Same 0/N on base cdn dump 71619, previous pin 71542, and Classic Era 1.15.9.71313 (0/67 and 0/307). No other per-dungeon icon column in the 1,161-table install-wide DB2 scan (AreaPOI/AreaPOIState icons are per-POI; Map has no icon; GroupFinderActivity has no icon). CASC/Lua/XML not enumerated — install-scope verdict unverified (PLAN §19).",
  "impact": "Dungeon pages and the kind×surface coverage matrix cannot show a per-dungeon record icon; media_icon is n-a for dungeon. Record media remain map + encounters + level/group.",
  "workaround": "Render the dungeon record from Map/DungeonEncounter (name, level range, group size, encounters, map where available from the community layer); never synthesize an icon or present a 0-populated field as available.",
  "next_step": "If a per-dungeon icon is required, run a CASC/Lua/UI-atlas check on the installed 1.60.1.71619 build (wow.tools/wago.tools DBDefs + client Lua/XML) and reopen only with a per-dungeon source; otherwise keep this gap open and re-measure on the next build pin."
}
```

(A proposed `gaps.json` patch is a text proposal in this brief only; the registry is **not** edited by this card. After the brief lands, an implementer card can apply the JSON and add a test that it loads; the coverage cell `dungeon.media_icon` should then move from `n-a` to `missing` with reason pointing at `dungeon_icon_absent` only after that wording/UI change is made.)

---

## 6. FEATURES.md §4 parity cross-check (planning only — no flips)

Per GOAL.md:25-26 a §4 row flips only when the surface is **live, QA-signed on the deployed SHA, and the API agrees with the page**. No slice in §3 closes a §4 row by itself; the rows each deepens are named in its entry. Summary:

| D1 slice | FEATURES §4 row it deepens | Would close? |
| --- | --- | --- |
| D1-1 spell.media_icon | Spell lookup + detail (line 334) | No — depth row; stays parity-ready |
| D1-2 item_set.media_icon | Item sets (line 337) | No — row already exists (live) |
| D1-3 spell.media_map | Spell lookup + detail (334); Vendors / trainers (340) | No |
| D1-4 npc.media_icon | (no named row; NPC depth) | No |
| D1-5 dungeon.media_map | Dungeons / raids (339, carded `t_8ad85a71`) | No — depth card |
| D1-6 quest.media_map | Quest lookup + detail (335); Interactive maps + pins (338) | No — both depth |
| D1-7 item.media_map | Item lookup + detail (333); Interactive maps + pins (338) | No — both depth |
| D1-8 object.media_model | No §4 row (MODEL-VIEWER-BRIEF / /models/coverage) | No |

**Stale row noted, not touched:** FEATURES §4 "Embeddable tooltips" (line 353) says "Not built; API exists | parity needed" while `/embed/tooltips.js` is live and covers item/spell/quest/npc/object (`server.py:917`, route `routes.py:56`). A QA-signed surface exists; this brief does not flip it — flag for the orchestrator/dwight triage.

**Also noted (definition diff, not a matrix change):** `/coverage` uses the kind-level `media_model` definition (68 ok / 32 n-a / 0 missing), while `live_gap_probe.py`'s 3-record sample reports 2 missing (`item.media_model`, `npc.media_model` on slice fixtures). That is the stated 2-definition diff from QA-GAP-SWEEP-03/07; this brief does not change it. D1-4/D1-8 won't resolve that gap; model stage-2 (general-record expansion) owns it.

---

## 7. Open decisions (defaults; dwight-delegated per PLAN §17)

1. **Coverage wording / disposition labels (§4.5)** — adopt the four-state label scheme (`ok` / `missing` / `n/a · held` / `n/a · by design`), split the non-ok section into three tables, keep `status` values and add `disposition`. **Default: adopt**, dwight-delegated (implementation card after this brief lands). If rejected, the minimum is relabeling the 23 D2 cells "by design" and removing them from the debt-looking table.
2. **NPC icon scope** — is a generic **family icon** acceptable when no per-NPC portrait exists (506 NPCs), or should the facet show only true portraits (34 NPCs) and placeholders elsewhere? And if the owner expects an icon for every NPC, the 15,289 with neither in held layers are an install-wide gap candidate. **Default:** ship portrait + labelled family fallback + placeholder (540/15,829); no all-NPC promise; if all-NPC is required, open a separate gaps entry after a CASC/DB2 check.
3. **Item map depth** — build the item source map for the 2,776/32,104 (8.6%) mappable items despite thin coverage, or leave item.media_map by-design until source coverage improves? **Default:** build it with the existing "recorded sources only" caveat (matches the live page's honesty pattern); sequence after quest/dungeon maps.
4. **Item-set map** — confirm by-design (cross-link to member items, no set-level map). **Default:** by-design.
5. **Spell visual models** — confirm `spell.media_model` is by-design (SpellVisualEffectName/SpellVisualKitModelAttach are FX attachments, not a record model), or commission a separate "spell visual preview" spike? **Default:** by-design; do not fold FX models into media_model. If the owner wants it, it is a new brief, not a disposition-1 slice here.
6. **Dungeon icon** — apply the `dungeon_icon_absent` gaps entry and, optionally, run a CASC/Lua/atlas check on the installed 1.60.1.71619 build to settle the install-scope verdict. **Default:** apply the gap entry as proposed (after an implementer card); no slice.
7. **Dungeon map source** — accept the community `annot:cjber` map join (GPL-3.0-or-later, CMaNGOS-derived, low confidence) with explicit labels for 35/47 dungeons and honest empty for 12, or ship client-only maps (0/47 → no dungeon map)? **Default:** use cjber with labels + honest 12; do not call the client "cannot".
8. **Tooltip facet definition** — confirm `media_tooltip` = record-page hero tooltip card only (item/spell), with hover/embed tooltips documented as a separate surface covering item/spell/quest/npc/object. **Default:** confirm; wording update in §4.5. Also flag the stale FEATURES "Embeddable tooltips" row to dwight.
9. **Sequencing after PLAN §18 C's current head** — default order: D1-1 spell icon → D1-2 set icon → D1-3 spell map → D1-4 NPC icon → D1-5 dungeon map → D1-6 quest map → D1-7 item map → D1-8 object models (extends the in-flight model-viewer brief). **Default:** as ranked in §3; dwight/orchestrator may reorder by demand without re-opening dispositions.

---

## 8. Out of scope (what this brief does NOT do)

- No code, template, schema, API, coverage-page wording, test or `gaps.json` change — this is a planning artifact (the `gaps.json` JSON is a **proposed** patch, not applied).
- No FEATURES.md §4 flip, no PLAN.md edit, no QA sign-off; flips wait for live + QA-signed per GOAL.md.
- No art extraction, no bulk export, no Blizzard data in git, no asset pack; the icon sidecar and model store stay outside the repo, display-only.
- No spell visual-effect model viewer; no per-quest/object/zone/faction/reputation icons; no per-NPC portrait generation; no underground/cave map floors.
- No CASC/Lua/XML enumeration (the DB2 install-wide scope was measured; the CASC/Lua limit is stated in §5 and §4.3).
- No cards cut; implementation cards are cut from this brief after it lands.
- No re-litigating owner rulings / legal gates; no new gate language.

---

## 9. Smallest first slice (one card proof)

**Card: spell record icon — surface `SpellMisc.SpellIconFileDataID` on `/spells/{id}` + `/api/v1/spells/{id}` using the existing icon sidecar.**

- **Why this one:** smallest surfaceable cell with the highest held coverage (32,923/33,197 spells have a non-zero icon; 2,459/2,490 distinct PNGs are already in the icon sidecar), existing search rows already carry spell `icon_id`, and it fixes a visible gap on the page hero. Effort **S**.
- **Scope:** add `icon_id` to the spell record schema/API (source `client:SpellMisc.SpellIconFileDataID`), render the icon tile in the spell hero (currently `records_surface.py:201` gates on `is_item`), placeholder when FDID 0 or PNG absent; tests (API↔SQL parity, zero-icon placeholder, no empty-src img); update coverage `MEDIA_SCOPE`/definition + evidence **only after** QA, not in the implementation card.
- **QA gate:** live `/spells/87` + `/api/v1/spells/87` parity; JS-off page renders icon/placeholder; 1440×900 and 390×844 detector clean; coverage cell `spell.media_icon` becomes `ok` with `32,923 SpellMisc rows` evidence; provenance chip `client:SpellMisc.SpellIconFileDataID`; no asset in git.
- **Not in this card:** the 31 absent spell FDIDs re-extraction; other D1 slices; any FEATURES flip.

---

## 10. Measurement appendix (pins, files, queries)

**Files measured (all read-only, `mode=ro`):**

| File | Pin / role |
| --- | --- |
| `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` | serving client layer, build `1.60.1.71619`, key `2544a6cb…`, dbcache applied (`0f6e676b…`), exported `2026-12-23T16:05:06Z`, 1,165 tables (1,161 DB2) |
| `/home/ian/notthott-data/repin-71619/base/wowf-1.60.1.71619-cdn.sqlite` | base cdn dump, same build/key, `dbcache_status=missing`, exported `2026-12-23T13:16:12Z`, 1,165 tables — used as cross-check |
| `/home/ian/notthott-data/oracle-v1.3-2026-12-23.sqlite` | deployed oracle (rules 1.3); counts in §1; server counts match `/api/v1/coverage` |
| `/home/ian/notthott-data/world-eglink-36695d33.sqlite` | `source_version 36695d33`, target build `1.60.1.71542`, retrieved `2026-12-22T19:08:52Z`, CC BY 4.0; `creature_details` 6,398 / `object_details` 6,212 |
| `/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite` | source_build `1.60.1.71542`; `dungeon_entrances` 25 · `dungeon_zones` 38 · `dungeon_entrance_pins` 42 |
| `/home/ian/notthott-data/classicera-1.15.9.71313.sqlite` | Era comparison for dungeon icon 0/U; not a serving layer |
| `/home/ian/notthott-icons/icons-map.json` + PNGs | sidecar built build `1.60.1.71542`; 4,742 PNGs; counts in §1; union present 4,505/4,539 |
| `/home/ian/notthott-artifacts/models-71542/manifest.json` | 1,502 rows / 1,473 `exported`, build `1.60.1.71542`; 22 object FDIDs among exported |

**Key SQL (run 2026-12-24T15:55Z–16:05Z):**

```sql
-- icon
SELECT count(*), count(distinct IconFileDataID) FROM Item WHERE IconFileDataID>0; -- 30,462 / 3,436
SELECT count(*), count(distinct SpellID), count(distinct SpellIconFileDataID)
  FROM SpellMisc WHERE SpellIconFileDataID>0;                                   -- 33,034 / 32,923 / 2,490
SELECT count(*), count(distinct PortraitTextureFileDataID)
  FROM CreatureDisplayInfo WHERE PortraitTextureFileDataID>0;                   -- 101 / 51
SELECT count(*) FROM CreatureFamily WHERE IconFileID>0;                         -- 25/27
SELECT count(*) FROM LFGDungeons WHERE IconTextureFileID>0;                     -- 0/76
SELECT count(*) FROM DungeonEncounter WHERE SpellIconFileID>0;                  -- 0/403
-- item-set icon (ItemSet.ItemID_0..16 join Item.IconFileDataID>0)               -- 520/545 sets
-- model
SELECT count(*), count(distinct FileDataID) FROM GameObjectDisplayInfo WHERE FileDataID>0; -- 3,261 / 3,234
SELECT count(*), count(distinct FileDataID) FROM CreatureModelData WHERE FileDataID>0;     -- 1,197 / 1,071
-- map (serving export)
SELECT count(*), count(distinct MapID), count(distinct AreaID) FROM UiMapAssignment;      -- 61 / 7 / 55
-- world/oracle joins (sqlite, deployed oracle)
SELECT count(distinct item_id) FROM oracle_item_sources;                         -- 2,379 (39,177 rows)
-- item sources spawn/vendor: 2,226 spawn + 570 vendor → 2,776 union
-- oracle_trainer_services: 867 rows / 703 distinct spells; 15 trainers with positions; 703 spells resolve
-- quest map: 5,980 giver/finisher spawns; 3,879 zone assignments; union 6,167/6,362
-- dungeon map: 35/47 via cjber dungeon_zones; 0/47 via UiMapAssignment; 12 honest empty
```

**Display-join method (NPC/object):**

- NPC: `world:eglink.creature_details` (6,398) matched to `oracle npcs.id` (6,398) → `displays_json[*].displayId` → `CreatureDisplayInfo.ID` → `ModelID → CreatureModelData.FileDataID` (6,398 resolve a non-zero FDID; 379 distinct FDIDs; 2,577 NPCs resolve to an FDID already exported, 246 of 379 FDIDs) and `PortraitTextureFileDataID` (34 NPCs; 51 FDIDs) / `creature_details.family → CreatureFamily.ID → IconFileID` (506 NPCs; 25 FDIDs) → union 540 NPCs.
- Object: `world:eglink.object_details` (6,208 with `display_id>0`) matched to `oracle objects.id` → `GameObjectDisplayInfo.ID` → `FileDataID` (6,208 resolve; 1,181 distinct FDIDs; 22 FDIDs already exported → 110 objects; 1,159 FDIDs × ~2.3 batches of 500).
- These joins are not yet in the serving schema; they are the pipeline work proposed in §3 (D1-4, D1-8).

**Live snapshot compare:** `/api/v1/coverage` at `15:52:24Z` `code=993a907` and at `15:59:14Z` `code=178ee57`: `ok_by_surface` identical, `missing: []`, 32 n-a cells with identical evidence strings. The code_short changed only because `main` advanced while this brief was in flight.

---

*End of brief. No code changes; no registry edits; no FEATURES/PLAN edits; docs only.*
