# Blizzard Battle.net API coverage for WoW: Forever

**Task:** `t_1623400a` — Oracle tier-0 input (owner directive 2026-12-22:
the official Blizzard Battle.net API joins tier 0 alongside the client
export). **Date accessed:** 2026-12-22, ~15:15–16:06 UTC. **Research only** —
no application code, no importer, no Blizzard data committed; `PLAN.md`,
`ORACLE.md`, `PAGES.md` and `docs/evidence/TOOLS-LANDSCAPE.md` untouched.

**Anchors:** WoW: Forever, live build **1.60.1.71542** (enUS); our pinned
client export `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite` (1,161
tables, `_meta.build_version=1.60.1.71542`, `dbcache_status=applied`,
`exported_at=2026-12-22T01:34:11Z`, `build_key=8974db19…`). All counts in this
report are counts of IDs/rows/fields; no item/quest/NPC names, texts, stats or
coordinates from our private layers are printed.

**Headline:** a live OAuth token works (HTTP 200) and the undocumented
Forever static namespace is **real but serves an older build**:
`static-forever-us` resolves to **`static-1.60.1_70399-forever-us`**
(build `1.60.1_70399`), not to our `1.60.1_71542` pin; the versioned
`static-1.60.1_71542-forever-us` is 403. Every working response in this run
carried that 70399 namespace (1,602 of 1,602 cached 200 responses). The API
carries substantive first-party Forever data — including quest titles/text/
rewards, talent trees/talents, achievements, item previews and icon media —
but it is **partial** (item sample 224/400 hit, creature 112/190, spell
5/100) and **at a different build**, so it is flagged and not silently usable
for conflict resolution against the 71542 pin (see §7).

---

## 0. Access, credentials, method

- **Credentials:** loaded from the existing host environment
  (`BLIZZARD_CLIENT_ID` / `BLIZZARD_CLIENT_SECRET`); no new registration, no
  credentials written to the repo. `POST https://oauth.battle.net/token`
  (`grant_type=client_credentials`, Basic auth) → **HTTP 200**,
  `token_type=bearer`, `expires_in=86399` (no `scope` field returned). The
  token was never printed, never placed in the report, and the temporary
  scratch token file (mode 600) was deleted after the run.
- **Calls:** us host `https://us.api.blizzard.com`, `locale=en_US`,
  `Authorization: Bearer …`, `Battlenet-Namespace: <namespace>` (plus query
  `?namespace=` spot checks). ≈2,100 GET calls this session (1,887 cached
  responses in scratch + ad-hoc matrix probes), well under the documented
  36,000/hour / 100-per-second limit.
- **Namespaces tested:** `static-us`, `static-forever-us`, `dynamic-us`,
  `dynamic-forever-us`, `profile-forever-us`, direct versioned
  `static-1.60.1_70399-forever-us`, `static-1.60.1_71542-forever-us`,
  `static-classic-us`, `static-classic1x-us`, plus invalid controls
  (`static-forever`, `static-wowf-us`, `static-forever1-us`,
  `static-nonsense-us`).
- **What was recorded per call (scratch only):** path, requested namespace,
  HTTP status, resolved `battlenet-namespace` header, `_links.self.href`,
  byte length, response SHA-256, schema headers, payload keys/field paths,
  row/list counts, and — for the coverage comparison — IDs/fields compared
  against the pinned client export (counts only).
- **No build/version field exists in any payload.** A recursive scan of all
  cached 200 payloads for `build`, `build_version`, `version`, `patch`,
  `updated_at`, `last_updated_timestamp` found 0 fields. The build is only
  recoverable from the `battlenet-namespace` response header and the
  `_links.self.href` `?namespace=` parameter.

---

## 1. Namespace resolution and build check (the decisive finding)

| Requested namespace | Result on `/data/wow/playable-class/index` | Resolved `battlenet-namespace` | Build |
| --- | --- | --- | --- |
| `static-us` | 200 (retail control, 13 classes) | `static-12.1.7_71067-us` | 12.1.7_71067 (retail live is 12.1.7.71586 — also behind) |
| **`static-forever-us`** | **200 (9 classes)** | **`static-1.60.1_70399-forever-us`** | **1.60.1_70399** |
| `static-1.60.1_70399-forever-us` (direct) | 200 | `static-1.60.1_70399-forever-us` | 1.60.1_70399 |
| `static-1.60.1_71542-forever-us` (our pin) | **403** | — | — |
| `static-classic-us` | 200 (11 classes) | `static-5.5.4_67732-classic-us` | 5.5.4_67732 |
| `static-classic1x-us` | 200 (9 classes) | `static-1.15.9_68185-classic1x-us` | 1.15.9_68185 (client Era is 1.15.9.71313) |
| `static-forever`, `static-wowf-us`, `static-forever1-us`, `static-nonsense-us`, `static-forever-eu` (on US host) | 403 | — | — |
| `dynamic-forever-us` | 404 on static endpoints; `region/index` 200; `region/91` 200 | echoed `dynamic-forever-us` | payload `patch_string=1.60.1` (no build) |
| `profile-forever-us` | 404 on a synthetic realm-free character path | echoed `profile-forever-us` (not 403) | no character to validate |

**Build conclusion.** All Forever game-data responses are served from
**`static-1.60.1_70399-forever-us`** — build **1.60.1_70399**, which is
older than our pinned live build **1.60.1.71542** (and older than the
live launch build 70790 noted by community sources). Direct requests for
the 71542 namespace are rejected with HTTP 403, so the API cannot currently
serve our exact pin. Per `ORACLE.md` §Principles 1, tier-0 API data at a
different build is **flagged and not comparable** for contradiction
resolution. Every API row proposed below must carry
`namespace=static-1.60.1_70399-forever-us`, `build=1.60.1_70399`,
`retrieved_at`, and response hash.

**Response headers/timestamps.** Working responses carry
`battlenet-namespace: static-1.60.1_70399-forever-us`,
`battlenet-schema: <entity>` (e.g. `item`, `quest`, `achievement`,
`talent-tree`), `battlenet-schema-revision: 1`, `cache-control: public,
max-age=86400`, and `last-modified`. Across 1,602 cached 200 responses there
were 328 distinct `last-modified` values spanning **Tue, 22 Dec 2026
15:15:46 GMT → 16:05:42 GMT** — i.e. the header tracks response generation
time during this run, **not** a data build/update date. Do not use it as a
freshness/build signal.

---

## 2. Endpoint matrix (all on `static-forever-us` unless noted)

Matrix file: scratch `endpoints.json` (100 recorded probes, 62 HTTP 200) plus
per-entity sweeps in `coverage.json` / `api_cache/`. `—` = no list.

### 2.1 Index endpoints that return data (HTTP 200)

| Endpoint | List key(s) | Rows | Notes |
| --- | --- | ---: | --- |
| `achievement/index` | `achievements` | 176 | retail control: 9,195 |
| `achievement-category/index` | `categories`, `root_categories` | 29, 7 | retail: 174 / 17 (+32 guild) |
| `item-class/index` | `item_classes` | 13 | IDs `0,1,2,4,5,6,7,9,11,12,13,15,18` |
| `item-set/index` | `item_sets` | 163 | |
| `mount/index` | `mounts` | 141 | |
| `playable-class/index` | `classes` | 9 | |
| `playable-race/index` | `races` | 10 | client `ChrRaces` has 58 rows |
| `playable-specialization/index` | `character_specializations` | 27 | |
| `profession/index` | `professions` | 13 | |
| `creature-family/index` | `creature_families` | 27 | |
| `creature-type/index` | `creature_types` | 13 | |
| `power-type/index` | `power_types` | 6 | |
| `talent/index` | `talents` | 652 | |
| `talent-tree/index` | `spec_talent_trees`, `class_talent_trees` | 27, 9 | hrefs only (no ids) |
| `title/index` | `titles` | 41 | |
| `toy/index` | `toys` | 13 | |
| `quest/index` | `categories`, `areas`, `types` | 33, 138, 5 | pointer index only — **no quest ID list** |
| `quest/category/index` | `categories` | 33 | |
| `quest/area/index` | `areas` | 138 | |
| `quest/type/index` | `types` | 5 | |
| `modified-crafting/index` | `categories`, `slot_types` | (present) | minimal payload (396 B) |

**Index endpoints that return 200 but are empty (`_links` only, no data):**
`azerite-essence/index`, `covenant/index`, `pvp-tier/index`,
`heirloom/index`, `journal-expansion/index`, `journal-encounter/index`,
`journal-instance/index` (each ~118–127 B).

**Index routes that 404:** `item/index`, `spell/index`, `spell-class` /
`spell-class/index` / `spell-class/1`, `spell-school/index`,
`realm/index` (static namespace), `region/index` (static namespace),
`pvp-season/index`, `zone/index` (0-byte 404), `area/index` (0 B),
`npc/index` (0 B), `gameobject/index` (0 B), `drop/index` (0 B),
`loot/index` (0 B), `mythic-keystone/index`, `connected-realm/index`
(static), `token/index` (static), `auction/index` (0 B).

### 2.2 Detail endpoints

| Endpoint family | Path probed | Result | Sample / count | Notes |
| --- | --- | --- | --- | --- |
| item | `/data/wow/item/{id}` | 200 / 404 | **224 / 400** random client `Item` IDs | 56.0% hit; all hits have `ItemSparse` rows; 176 misses |
| item media | `/data/wow/media/item/{id}` | 200 | 80 / 80 sampled hit items | `assets[0]` = icon, has `key`, `value`, `file_data_id` |
| item class | `/data/wow/item-class/{id}` | 200 | 13 / 13 index IDs | detail list key `item_subclasses` |
| item subclass | `/data/wow/item-class/{classId}/item-subclass/{subId}` | 200 | e.g. `2/1`, `0/0` | standalone `/data/wow/item-subclass/{id}` = **404 (0 B)**; list `/item-class/{id}/item-subclass` = 404 |
| item set | `/data/wow/item-set/{id}` | 200 | 163 / 163 | |
| spell | `/data/wow/spell/{id}` | 200 / 404 | **5 / 100** random client `Spell` IDs | 95% 404; no index; retail `static-us` control `spell/133` = 200 |
| spell media | `/data/wow/media/spell/{id}` | 200 / 404 | 5 / 5 of the hit spell IDs = 200; `133` = 404 | works only for the few served spell IDs |
| quest | `/data/wow/quest/{id}` | 200 / 404 | **282 / 300** random client `QuestV2` IDs | no quest index list; `quest/1` works |
| quest text | `/data/wow/quest/quest-text/{id}` | 404 (0 B) | — | route absent; text comes inside `quest/{id}` |
| creature (NPC) | `/data/wow/creature/{id}` | 200 / 404 | **112 / 190** client `Creature` IDs | no creature index; family/type indexes work |
| object | `/data/wow/object/1` | 404 (0 B) | — | absent |
| zone | `/data/wow/zone/1` | 404 (0 B) | — | absent on Forever **and** retail control `static-us` (route not present) |
| drop tables | `/data/wow/drop/1` | 404 (0 B) | — | absent; no drop endpoint in matrix |
| achievement | `/data/wow/achievement/{id}` | 200 | 176 / 176 index IDs | |
| playable class | `/data/wow/playable-class/{id}` | 200 | 9 / 9 | `…/pvp-talent-slots` 200 (9/9; payload is `_links` only) |
| playable race | `/data/wow/playable-race/{id}` | 200 | 10 / 10 | |
| playable spec | `/data/wow/playable-specialization/{id}` | 200 | 27 / 27 | |
| talent tree (class) | `/data/wow/talent-tree/{id}` | 200 | 9 / 9 | 467 `talent_nodes` |
| talent tree (spec) | `/data/wow/talent-tree/{id}/playable-specialization/{sid}` | 200 | 27 / 27 | 467 `spec_talent_nodes` (same node pool partitioned by spec) |
| talent | `/data/wow/talent/{id}` | 200 | 80 / 80 sampled (of 652) | |
| profession | `/data/wow/profession/{id}` | 200 | 13 / 13 | |
| title | `/data/wow/title/{id}` | 200 | 41 / 41 | |
| toy | `/data/wow/toy/{id}` | 200 | 13 / 13 | |
| mount | `/data/wow/mount/{id}` | 200 | 141 / 141 | |
| creature family/type, power type | `…/{id}` | 200 | 27/27, 13/13, 6/6 | |
| quest category / area / type | `…/{id}` | 200 | 33/33, 138/138, 5/5 | |

**Media route summary**

| Route | Forever result | Coverage in sweep |
| --- | --- | --- |
| `media/item/{id}` | 200 | 80/80 (icon) |
| `media/playable-class/{id}` | 200 | 9/9 (icon) |
| `media/playable-specialization/{id}` | 200 | 27/27 (icon) |
| `media/achievement/{id}` | 200 | 60/60 (icon) |
| `media/creature-family/{id}` | 200 | 25/27 (icon; 2 × 404) |
| `media/spell/{id}` | 200 only for a served spell | 5/5 among hit spells; 404 otherwise |
| `media/playable-race/{id}` | 404 (0 B) | 0/10 |
| `media/mount/{id}`, `media/creature-display/{id}`, `media/icon/{id}` | 404 | absent for Forever (retail control `media/spell/133` = 200) |

### 2.3 Dynamic and profile namespaces

- `dynamic-forever-us`: `GET /data/wow/region/index` → **200**, 1 region;
  its href `/data/wow/region/91` → **200**, fields
  `{id, name, tag, patch_string}` (`patch_string` = `1.60.1`, region `tag`
  = `US`). `GET /data/wow/search/realm?term=…` → **200** but **0 results**
  for 5 term probes. `realm/index`, `connected-realm/index`, `token/index`,
  `pvp-season/index`, `auction/commodities`, `leaderboard/…` → **404**.
  Direct versioned `dynamic-1.60.1_70399-forever-us` → 403.
  (Control: `dynamic-us` `realm/index`, `connected-realm/index`,
  `token/index` = 200.)
- `profile-forever-us`: namespace is not rejected with 403, but a synthetic
  realm-free character route (`/profile/wow/character/testname`) returns
  404; without a real Forever character/realm we could not validate profile
  data. No Forever realm list was retrievable from the API on 2026-12-22.

### 2.4 Explicit gaps probed (for the Oracle gap record)

| Family asked for | Finding on 2026-12-22 |
| --- | --- |
| quest text | **present** inside `quest/{id}` (`title`, `description`); standalone `quest-text` route 404 |
| quest objectives / giver / finish NPC / prerequisites | **not present** in `quest/{id}` payload (only `requirements: classes/faction/reputations/races` + `rewards`) |
| NPC / creature | **present by ID** via `creature/{id}` (112/190 client IDs); no index |
| object / gameobject | **absent** (404, empty body) |
| zone / area | **absent** (`zone/index`, `zone/{id}`, `area/index` = 404); quest areas still resolve against client `AreaTable` |
| drop tables / loot | **absent** (404; no item-source endpoint) |
| spell bulk / spell-class | **absent** (`spell/index` 404, `spell-class` family 404, only 5% of random spell IDs served) |
| realm list | **absent for Forever** on `dynamic-forever-us` (404); only `region` works |
| journal (instances/encounters) | routes 200 but **empty** (`_links` only) |

---

## 3. Field inventory (what the API actually returns)

Presence counts are from the sampled 200 responses (item n=224, quest
n=282, creature n=112, achievement n=176, item-set n=163, talent sample
n=80, etc.).

**Item (`item/{id}`)** — top-level present 224/224 unless noted:
`id`, `name`, `description` (45/224), `quality{type,name}`,
`level`, `required_level`, `item_class{id,name}`, `item_subclass{id,name}`,
`inventory_type{type,name}`, `purchase_price`, `sell_price`, `max_count`,
`is_equippable`, `is_stackable`, `purchase_quantity`, `media{id}`,
`appearances[{id}]` (86/224), `preview_item` (224/224).

`preview_item` sub-keys present (224): `item`, `quality`, `name`, `media`,
`item_class`, `item_subclass`, `inventory_type`; optional:
`binding` 152, `is_subclass_hidden` 139, `sell_price{value,display_strings}`
137, `requirements` 103, `durability{value,display_string}` 84,
`armor{value,display}` 67, `stats[{type,value,display}]` 60,
`unique_equipped` 53, `spells` 44, `description` 36,
`weapon{damage{min_value,max_value,display_string,damage_class},
attack_speed{value,display_string},dps{value,display_string}}` 21,
`recipe` 21, `shield_block` 9, `crafting_reagent` 8, `set` 8,
`name_description` 4, `item_starts_quest` 4, `limit_category` 2,
`charges` 2, `context` 2, `bonus_list` 2, `toy` 1, `conjured` 1,
`expiration_time_left` 1.

**Quest (`quest/{id}`)** — present across 282 hits:
`id`, `title` 282, `area{id,name}` 230, `description` 267,
`requirements` 94 (keys observed: `classes` 41, `faction` 49,
`reputations` 12, `races` 14; each list item / faction carries
`id`/`name` or `faction`+`min_reputation`),
`rewards` 267 (`experience` 244, `items{items[{item{id,name}}]}` 68,
`reputations[{reward{id,name},value}]` 149, `money{value,units{gold,
silver,copper}}` 107, plus `spell` 5, `currency` 2, `trade_skill_spell` 3).

**Creature (`creature/{id}`)**: `id`, `name`, `type{id,name}`,
`creature_displays[{id}]`, `is_tameable` — all present 112/112.

**Achievement (`achievement/{id}`)**: `id`, `category{id,name}`, `name`,
`description`, `points`, `is_account_wide`, `criteria{id,description,
amount}`, `reward_description`, `media{id}`, `display_order` — present
176/176 (reward_description non-empty on 130).

**Item set (`item-set/{id}`)**: `id`, `name`, `items[{id,name}]`,
`effects[{display_string,required_count}]` (required_count distribution:
2×133, 3×96, 4×74, 5×29, 6×105, 8×18).

**Class (`playable-class/{id}`)**: `id`, `name`, `gender_name`,
`power_type`, `specializations`, `media`, `pvp_talent_slots`,
`playable_races`, `additional_power_types` (4/9).

**Race (`playable-race/{id}`)**: `id`, `name`, `gender_name`,
`faction{type,name}` (no id), `is_selectable`, `is_allied_race`,
`playable_classes`, `racial_spells`.

**Specialization (`playable-specialization/{id}`)**: `id`,
`playable_class`, `name`, `media`, `spec_talent_tree`, `power_type`.

**Talent tree** (class/spec): `id`, `spec_talent_trees` (class tree),
`playable_class`, `playable_specialization`, `name`, `media`,
`talent_nodes` / `spec_talent_nodes`; per node: `id`, `locked_by`,
`node_type{id,type}`, `ranks[{rank,tooltip{talent{id,name},
spell_tooltip{spell{id,name},description,cast_time,power_cost,range,
cooldown}}}]`, `display_row`, `display_col`, `raw_position_x`,
`raw_position_y`.

**Talent (`talent/{id}`)**: `id`, `rank_descriptions` (66/80),
`spell{id,name}` (66/80), `playable_class` (66/80),
`playable_specialization` (58/80).

**Profession**: `id`, `name`, `description`, `type{type,name}`, `media`,
`skill_tiers` (13/13).
**Title**: `id`, `name`, `gender_name{male,female}`, `source` (3/41).
**Toy**: `id`, `item{id,name}`, `source{type,name}`,
`should_exclude_if_uncollected`, `media`, `source_description` (1/13).
**Mount**: `id`, `name`, `creature_displays[{id}]`, plus optional
`should_exclude_if_uncollected` 48, `faction` 90, `requirements` 96,
`source` 2; `description` null/absent 141/141.
**Creature family/type, power type**: `id`, `name` (+ `media` on family
25/27).
**Media**: `id`, `assets[{key,value,file_data_id}]` — key `icon` on all
sampled 200s.

---

## 4. Coverage vs the pinned client export (1.60.1.71542, counts only)

### 4.1 Entity-level overlap

| API index | API n | Client table n | Overlap | API-only | Client-only |
| --- | ---: | ---: | ---: | ---: | ---: |
| `achievement/index` | 176 | 493 (`Achievement`) | 176 | 0 | 317 |
| `achievement-category/index` | 29 | 56 (`Achievement_Category`) | 29 | 0 | 27 |
| `item-set/index` | 163 | 545 (`ItemSet`) | 163 | 0 | 382 |
| `mount/index` | 141 | 144 (`Mount`) | 141 | 0 | 3 |
| `playable-class/index` | 9 | 9 (`ChrClasses`) | 9 | 0 | 0 |
| `playable-race/index` | 10 | 58 (`ChrRaces`) | 10 | 0 | 48 |
| `playable-specialization/index` | 27 | 10 (`ChrSpecialization`) | **0** | 27 | 10 |
| `profession/index` | 13 | 154 (`SkillLine`) | 13 | 0 | 141 |
| `title/index` | 41 | 41 (`CharTitles`) | **0** by ID, **41** by `Mask_ID` | 41* | 41* |
| `toy/index` | 13 | 22 (`Toy`) | 13 | 0 | 9 |
| `talent/index` | 652 | 432 (`Talent`) | **0** | 652 | 432 |
| `creature-family/index` | 27 | 27 (`CreatureFamily`) | 27 | 0 | 0 |
| `creature-type/index` | 13 | 13 (`CreatureType`) | 13 | 0 | 0 |
| `item-class/index` | 13 | 17 (`ItemClass`) | 11 | 2 | 6 |
| `power-type/index` | 6 | 6 (`PowerType` enums) | 6 by `PowerTypeEnum` / 4 by ID | 2* | 2* |
| `quest/area/index` | 138 | 1,421 (`AreaTable`) | 138 | 0 | 1,283 |
| `quest/category/index` | 33 | 39 (`QuestSort`) | 33 | 0 | 6 |
| `quest/type/index` | 5 | 7 (`QuestInfo`) | 5 | 0 | 2 |

\* Title `id` equals client `CharTitles.Mask_ID` (41/41); client `CharTitles.ID`
is a different ID space. Power-type API `id` equals client `PowerTypeEnum`
(6/6), not `PowerType.ID` (4/6).

### 4.2 Item sample — 400 random client `Item` IDs

- **Hit rate:** 224/400 = **56.0%** HTTP 200; 176/400 404. All 224 hits have
  both `Item` and `ItemSparse` rows. Among the 312 sampled IDs present in
  `ItemSparse`, 224 hit (**71.8%**); all 88 sampled IDs absent from
  `ItemSparse` miss (0% hit). Of the 176 misses, 88 are in `ItemSparse`,
  61 in `ItemSearchName`.
- **Hit rate by ID band:** 0–10k 53/94 (56%), 10k–50k 81/118 (69%),
  150k–250k 18/95 (19%), 250k–300k 72/93 (77%).
- **Field agreement (all 224 hits):** name 224/224, quality 224/224,
  level 224/224, required_level 224/224, purchase_price 224/224,
  sell_price 224/224, max_count 224/224, item_class 224/224,
  item_subclass 224/224, is_equippable 224/224,
  is_stackable == client `(Stackable > 1)` **224/224** (client `Stackable`
  is the stack-size column, not a boolean flag), `description` 45/45
  matched where present.
- **Appearances:** 86/224 items carry `appearances`; for those 86 the API
  ID set equals the client `ItemModifiedAppearance` set **86/86**; 4 more
  sampled items have client appearance rows but no API `appearances`.
  Totals: API 86 IDs vs client 90 rows across the 90 items that have either.
- **Media:** 80/80 fetched item media have 1 icon asset;
  `file_data_id == client Item.IconFileDataID` **79/80** (1 mismatch —
  build drift or API correction).
- **Preview vs client storage:** weapon damage/DPS/attack-speed
  (21/224), durability (84/224), `sell_price.display_strings` (137/224),
  quality/inventory enum labels, `purchase_quantity`, binding/requirements/
  stats/recipe/set/spells sub-objects are **not stored per item** in our
  client export (`ItemDamage*`/`ItemArmor*` are lookup curves keyed by ID,
  not per-item values; no `ItemQuality`/`ItemInventoryType` table exists in
  the export).

### 4.3 Quest sample — 300 random client `QuestV2` IDs

- 282/300 = **94.0%** HTTP 200; 18/300 404. All 282 hits are in `QuestV2`.
- **Field fill counts:** title 282/282, description 267/282, area 230/282
  (area IDs 230/230 in `AreaTable`; area names 230/230 equal the client
  name), requirements 94/282, rewards 267/282 (experience 244, items 68,
  reputations 149, money 107, spell 5, currency 2, trade_skill_spell 3).
- **Referential checks:** reward item IDs 51/51 in client `Item`;
  reputation faction IDs 187/187 in client `Faction`.
- **Client export does not store quest text/mapping:** `QuestV2` has only
  `ID, UniqueBitFlag, UiQuestDetailsThemeID`; `QuestObjective` 0 rows;
  `QuestPackageItem` 0 rows; `QuestV2CliTask` 0 rows; `CampaignXQuestLine`
  0 rows; `QuestXP` / `QuestMoneyReward` are 100-row level/difficulty-style
  tables (ID range 1–100), not per-quest text. So quest title, description,
  quest→area mapping, requirements, rewards are **genuine API fills** (at
  70399; flagged).

### 4.4 Creature sample — 190 client `Creature` IDs

- 112/190 = **58.9%** HTTP 200; 78/190 404.
- For all 112 hits: name 112/112 match, `type.id` 112/112 in client
  `CreatureType` and 112/112 equal `Creature.CreatureType`,
  `creature_displays[0].id` 112/112 equal `Creature.DisplayID_0`;
  `is_tameable` present 112/112 (all false; client family = 0 for those).
- Client `Creature` has only 190 rows total; the API does not expose the
  remaining NPC universe either (no creature index, only by-ID).

### 4.5 Achievements, item sets, and other entities

- **Achievements (all 176 API IDs):** 176/176 HTTP 200; name 176/176,
  description 176/176, points 176/176, category 176/176 (`Achievement.
  Category`), reward_description 130/130 where both present; category IDs
  176/176 in `Achievement_Category`. API-only fields present 176/176:
  `is_account_wide`, `criteria{id,description,amount}`, `media`,
  `display_order`. Client has 317 more achievement rows than the API
  exposes.
- **Item sets (all 163 API IDs):** 163/163 HTTP 200; name 163/163 match;
  item membership exact set **158/163**, 5 differ (API 895 item refs vs
  client 904 total; the differing sets are mostly client-extra refs).
  Effects: 455 API effects
  across 163 sets; per-set effect count equals client `ItemSetSpell` row
  count **159/163** (4 sets differ by +1 client row); 459 client
  `ItemSetSpell` rows map to API set IDs (of 1,516 total rows, many
  `ItemSetID=0`/unmapped). Effect `display_string` is API-only.
- **Classes:** 9/9 names match client `ChrClasses`. **Races:** 10/10 names
  match client `ChrRaces`; API `faction{type,name}` has no id and did not
  match client `Faction` via `ChrRaces.FactionID` (0/10) — not directly
  joinable.
- **Specializations:** 27/27 HTTP 200; client `ChrSpecialization` (10 rows,
  IDs 1482–1493) overlaps **0**; `TalentTab` (27 rows) name overlap 22/24
  unique names, id overlap 1. API spec entity is largely new data relative
  to the client export.
- **Talents:** 80/80 sampled HTTP 200; `spell` 66/80, `playable_class`
  66/80, `playable_specialization` 58/80, 177 rank descriptions. Sampled
  API spell IDs 65/65 are in client `Spell`/`SpellName`. Client `Talent`
  (432 rows) has `SpellID`/`ClassID`/`SpecID` **NULL in 432/432 rows**
  (`TierID` null 63/432) — API is the fill for talent↔spell/class/spec.
- **Talent trees:** 36/36 (9 class + 27 spec) HTTP 200; 467 class nodes and
  467 spec nodes (same node pool partitioned per spec, 16–20 nodes per spec
  tree). Tooltip `talent.id`s 467/467 are in the API `talent/index`; tooltip
  `spell.id`s 467/467 are in client `Spell`. Node ids themselves do not
  overlap client `Talent.ID` (0), and tree node ids do not equal talent
  index ids (0) — join through tooltip `talent.id`/`spell.id`. Position
  fields (`display_row/col`, `raw_position_x/y`) are not in the client
  export.
- **Professions:** 13/13 names match client `SkillLine`; fields
  `description`, `type`, `media`, `skill_tiers` present 13/13.
- **Titles:** 41/41 HTTP 200; API `id` == client `Mask_ID` 41/41; API
  `name` is a substring of client `Name_lang` 41/41 (0 exact — API omits
  article/case wrapper); `gender_name{male,female}` present 41/41 but not
  equal to client `Name_lang`/`Name1_lang`; `source` present 3/41.
- **Toys:** 13/13 HTTP 200; `item.id` 13/13 equals client `Toy.ItemID`;
  `source`, `should_exclude_if_uncollected`, `media` 13/13;
  `source_description` 1/13.
- **Mounts:** 141/141 HTTP 200 (name 141/141 match); `creature_displays`
  exact set equal to client `MountXDisplay` **141/141**; optional
  `should_exclude_if_uncollected` 48, `faction` 90, `requirements` 96,
  `source` 2.
- **Creature families/types/power types:** 27/27, 13/13, 6/6 names match
  client (power-type names not in client export; IDs match
  `PowerTypeEnum` 6/6).
- **Item classes:** API 13 names all present in client `ItemClass` 13/13;
  ID overlap 11/13 (API ids include 0 and 18); subclass detail 200.
- **Media:** item 80/80, class 9/9, spec 27/27, achievement 60/60,
  creature-family 25/27 serve `icon`; race media 0/10; mount/creature-
  display/icon routes 404.

---

## 5. Proposed Oracle rules-table rows

All API rows below are **namespace `static-forever-us` → resolved
`static-1.60.1_70399-forever-us`, build `1.60.1_70399`, retrieved 2026-12-22** —
i.e. **flagged** relative to the 71542 pin. Verdicts use the owner's three
labels; "flagged" means do not let the row override a client value or
resolve a conflict until the build matches or the owner rules otherwise
(§9 decision 1).

| Field / entity | API endpoint (namespace, build) | Coverage (n/N) | Verdict |
| --- | --- | --- | --- |
| Item name, quality, level, required_level, class/subclass, purchase/sell price, max_count, is_equippable, is_stackable | `item/{id}` (static-forever-us / 1.60.1_70399) | sample 224/224 match; item ID hit 224/400 | **API-primary (flagged)** — confirms client only where ID is served; cannot be primary item list (44% 404, no item index) |
| Item description | `item/{id}` | 45/45 match where present | **API-primary (flagged)** |
| Item appearances | `item/{id}` | exact set 86/86 where both; client has 4 extra items | **API-primary (flagged)**; client retains appearance rows API lacks |
| Item preview strings/stats/weapon/armor/durability/binding/requirements/recipe/set/spells | `item/{id}` `preview_item` | preview 224/224; weapon 21, armor 67, durability 84, sell display 137, stats 60 | **API-fill (flagged)** — client has no per-item preview values |
| Item icon / icon URL | `media/item/{id}` | 80/80 asset; file_data_id == client IconFileDataID 79/80 | **API-fill (flagged)**; 1 conflict to ledger |
| Quest title | `quest/{id}` | 282/282 hits (282/300 sampled) | **API-fill (flagged)** — client stores no quest title |
| Quest description | `quest/{id}` | 267/282 | **API-fill (flagged)** — replaces world-layer text where present, after build/owner ruling |
| Quest → area mapping / area name | `quest/{id}` | 230/282; 230/230 valid in AreaTable, 230/230 name match | **API-fill (flagged)** — client has AreaTable but no quest→area mapping |
| Quest requirements (classes/faction/reputations/races) | `quest/{id}` | 94/282 | **API-fill (flagged)** |
| Quest rewards (XP, items, reputations, money, spell/currency/trade-skill) | `quest/{id}` | 267/282; reward item IDs 51/51 in client Item; rep factions 187/187 in client Faction | **API-fill (flagged)** |
| Quest objectives, giver/finisher, prerequisites | `quest/{id}` has none; `QuestObjective` 0 rows | — | **client-gap-confirmed** — keep Polestar/QuestieDB/EG assignments |
| Creature name, type, display list, is_tameable | `creature/{id}` | 112/190 hit; 112/112 match on all fields | **API-primary (flagged)**; partial 59% coverage |
| Achievement name, description, points, category, reward_description | `achievement/{id}` | 176/176 match (reward 130/130 both) | **API-primary (flagged)** |
| Achievement criteria description/amount, is_account_wide, media, display_order | `achievement/{id}` | 176/176 present | **API-fill (flagged)** |
| Item-set name | `item-set/{id}` | 163/163 match | **API-primary (flagged)** |
| Item-set item membership | `item-set/{id}` | 158/163 exact; 5 conflicts (904 vs 895 refs) | **API-primary (flagged)**; log 5 conflicts, prefer client until build alignment |
| Item-set effects (display text + required count) | `item-set/{id}` | 455 effects; per-set count match 159/163 | **API-fill (flagged)** |
| Spell name/description/media | `spell/{id}`, `media/spell/{id}` | 5/100 hit; name 5/5; description 1/5 match, **4/5 mismatch**; media 5/5 on hits | **client-primary** — API too partial and 4/5 text drift; API-fill only for hit IDs (flagged) |
| Talent spell/class/spec linkage, rank descriptions | `talent/{id}` | 80/80 sample; spell IDs 65/65 in client Spell; client Talent SpellID/ClassID/SpecID NULL 432/432 | **API-fill (flagged)** |
| Talent-tree layout, nodes, tooltips (tooltip talent 467/467 in talent index; spell 467/467 in client Spell) | `talent-tree/{id}` and `…/playable-specialization/{sid}` | 36/36 trees; 467 nodes | **API-fill (flagged)** |
| Playable class / race names, lists | `playable-class/{id}`, `playable-race/{id}` | 9/9, 10/10 names match | **API-primary (flagged)** |
| Class power_type/specializations/playable_races/pvp_talent_slots; race faction/is_selectable/is_allied_race/playable_classes/racial_spells | class/race endpoints | 9/9, 10/10 present | **API-fill (flagged)** |
| Specialization name/class/spec tree | `playable-specialization/{id}` | 27/27; client ChrSpecialization overlap 0; TalentTab names 22/24 | **API-fill (flagged)** — needs ID mapping; new first-party entity |
| Profession name/description/type/skill tiers | `profession/{id}` | 13/13 match SkillLine; fields 13/13 | **API-primary / API-fill (flagged)** |
| Mount name + creature displays | `mount/{id}` | 141/141 match; displays exact 141/141 vs MountXDisplay | **API-primary (flagged)** |
| Mount faction/requirements/source/should_exclude | `mount/{id}` | 90/96/2/48 of 141 | **API-fill (flagged)** |
| Title name/gender/source | `title/{id}` | id=Mask_ID 41/41; name substring 41/41; gender 41/41; source 3/41 | **API-fill (flagged)** |
| Toy item/source/media | `toy/{id}` | item 13/13 match; source/media 13/13 | **API-fill (flagged)** |
| Item class/subclass names | `item-class/{id}`, `…/item-subclass/{sid}` | names 13/13; IDs 11/13 | **API-fill (flagged)** |
| Creature family/type names, power-type names | family/type/power-type endpoints | 27/27, 13/13, 6/6 (PowerTypeEnum) | **API-primary / API-fill (flagged)** |
| Zone names / areas | `zone/index`, `zone/{id}` 404; client `AreaTable` 1,421 | — | **client-primary** (API absent) |
| Drop tables / item sources | `drop/loot` 404; no item-source endpoint | — | **client-gap-confirmed** — Polestar stays primary |
| Object / gameobject, realm list, token, auction, journal | 404 or empty `_links` | — | **client-gap-confirmed** |

---

## 6. Constraints and risks

1. **Terms / redistribution.** Blizzard Developer API Terms of Use: you must
   register an application (Battle.net account + Authenticator, 2FA); the
   licence is limited, non-exclusive, non-transferable, revocable, and
   permits distributing Data to end users for personal use **via your
   registered Application only**; unregistered applications, sale,
   sublicensing, transfer or monetisation are prohibited. Rate limit:
   **36,000 calls/hour and 100 requests/second**; exceed hourly → throttled,
   exceed per-second → 429; may not use third-party services to make
   requests on your behalf. (Official docs: `develop.battle.net`
   getting-started + game-data-apis; Terms of Use §2, §17.) House rules
   (`wow-data-product/references/provenance-legal.md`,
   `wow-research/SKILL.md`, `wow-kb/api-examples.md`): no bulk export, no
   asset pack, **no Blizzard data in git**; API data is not open-licensed
   and cannot be relicensed; keep it in a private SQLite outside the repo;
   every displayed value carries source/build/retrieved_at; mark
   unavailable as unavailable. This spike did not write any API data to
   the repo.
2. **Undocumented Forever namespaces may change.** `static-forever-us` is
   community-discovered (not in public API docs) and is an alias that
   resolves to a versioned namespace (`static-1.60.1_70399-forever-us`);
   community trackers report the alias target changed before and that
   live-build versioned names are 403. Pin the namespace string **and** the
   resolved build, store `retrieved_at` + per-response SHA-256, fail loudly
   if the resolved namespace or build differs from the expected pin, and
   re-probe on every rebuild / weekly.
3. **Freshness vs our build pin.** API static build `1.60.1_70399` ≠ live
   client pin `1.60.1.71542`; there is no payload build field and
   `last-modified` is response-time only. Observed drift against 71542:
   4/5 spell descriptions differ, 1/80 item icons differ, 5/163 item sets
   differ in membership, 4/163 effect counts differ, and large 404 rates
   (176/400 items, 78/190 creatures, 18/300 quests, 95/100 spells) may mix
   API coverage subsetting with post-70399 additions. Treat all API rows as
   flagged tier-0 candidates, not conflict winners, until build alignment
   or an owner decision.
4. **Coverage shape forces client-ID-driven imports.** No item/quest/
   creature/spell ID index exists; enumeration must start from our client
   export (or world layers). Per-ID budget: 224 item hits took 400 calls;
   covering all 25,300 `ItemSparse` IDs would be ≈35k–45k calls plus detail
   requests — near/over the hourly limit and a bulk pattern the terms
   discourage. Sample or scoped imports only; prefer index-driven entities
   (achievements 176, item-sets 163, trees 36, talents 652, mounts 141,
   titles 41, classes/races/specs/professions/families ~100) which are
   cheap and complete.
5. **Credential/token safety.** Credentials live only in the host env/secret
   store; the access token expires in 86,399 s, was never printed, and was
   removed from scratch after the run. Any import worker must fetch a fresh
   token at runtime, never log it, never commit it, and not echo request
   headers/URLs containing it.
6. **Namespace/region and dynamic/profile gaps.** Only the US host was
   tested; EU/KR/TW are community-reported and CN needs its own gateway.
   `dynamic-forever-us` gives only region info (`patch_string` 1.60.1);
   `realm/index` is 404 on 2026-12-22 despite community reports that it
   works. Profile-forever could not be validated (no real character to
   probe). Do not assume dynamic/profile coverage.
7. **Media rights.** Icon URLs/file_data_ids are Blizzard content; keep
   private and do not mirror into the repo/asset pack (see house art
   takedown policy).

---

## 7. Verdict and smallest first step

**Verdict: official, substantial, but build-stale and partial — worth a
guarded private pilot, not an unqualified tier-0 override today.**

What it adds that the client export genuinely lacks (the prize):
- Quest title (282/282), description (267/282), quest→area (230/282),
  requirements (94/282), rewards (267/282) — the client has no quest text
  at all (`QuestObjective` 0 rows; `QuestV2` has 3 ID/flag columns).
- Talent spell/class/spec linkage and rank descriptions (client `Talent`
  SpellID/ClassID/SpecID NULL 432/432), plus full 467-node tree layout and
  tooltips (36 trees).
- Achievement criteria text/amount, account-wide flag, media/order;
  176/176 match on name/description/points/category.
- Item preview strings/values (weapon damage/DPS/speed 21, armor 67,
  durability 84, sell-price display strings 137, stats 60, binding,
  requirements, recipes, sets) and icon URLs (`file_data_id` 79/80 vs
  client icon IDs).
- Item-set effect display text + required counts (455 effects; counts match
  client `ItemSetSpell` 159/163 sets).
- Spec/talent-tree/class/race derived lists, mount faction/requirements/
  source, profession/toy/title metadata.

What it does **not** solve: quest objectives/giver/finisher/prerequisites;
drop tables; zone/area endpoints; objects/gameobjects; realm list; journal;
spell bulk (5/100); full item/creature coverage. Those remain
client-gap-confirmed and stay with the lower-tier/world layers.

Because every response is build `1.60.1_70399` (not `1.60.1_71542`), the
Oracle rule "different build → flagged, not comparable" applies. Do not
populate API-primary rows ahead of client values or use API values to
settle conflicts until the owner rules on flagged-build use (§9).

**Smallest first step (one card, if owner approves):** an import CLI card
producing a **private** `world:blizzardapi-static-1.60.1_70399-forever-us.sqlite`
(gitignored, outside the repo) with a provenance table
`api_responses(endpoint, path, namespace_requested, namespace_resolved,
build, retrieved_at, http_status, schema, schema_revision, response_sha256)`
and the **smallest useful slice**: the index-driven complete sets —
`achievement/index` + all 176 details, `item-set/index` + all 163 details,
`talent-tree/index` + 36 trees, `talent/index` + 652 details (≈1,200 calls,
~4% of hourly quota) — plus a build guard that fails loudly if the resolved
namespace is not `static-1.60.1_70399-forever-us`. Report counts vs the
71542 client export (the numbers in §4.5) and write nothing into the Oracle
output. A follow-up card can add a scoped quest slice (e.g. 300 IDs driven
from `QuestV2`) and only then a rules-version bump, after the owner decides
decision 1 below.

**What would change the verdict:** (a) the namespace starts serving
`static-1.60.1_71542-forever-us` (or any 71542 build) → API becomes
unflagged tier-0 for the fields above; (b) the alias disappears/403s or
returns a different product → pin + retest, drop the layer; (c) owner rules
flagged-build API-fill acceptable → proceed with the pilot; (d) terms/app
registration prohibit serving API-derived text in our public app → keep the
layer local/private or drop it.

---

## 8. Out of scope

- No importer, no Oracle code, no rules-version change, no tests; no edits
  to `PLAN.md`, `ORACLE.md`, `PAGES.md`, `docs/evidence/TOOLS-LANDSCAPE.md`,
  `THIRD_PARTY-NOTICES.md`.
- No data files committed; no API response bodies or tokens in the repo;
  scratch cache stays private in the task workspace.
- No EU/KR/TW/CN host probes, no PTR (1.60.2) checks, no profile/character
  validation beyond the synthetic 404, no dynamic realm-list investigation
  beyond recorded probes.
- No bulk fetch of all items/quests/creatures/spells; samples only.
- No legal opinion beyond citing the published Terms/rate limits and house
  rules.

## 9. Open decisions (owner)

1. **Flagged-build policy (blocking the Oracle rows).** May a tier-0
   `static-1.60.1_70399-forever-us` layer supply **API-fill** values for
   71542 pages with the build flag shown in provenance, or must tier-0 API
   data wait until a 71542 namespace exists? `ORACLE.md` says different
   build = flagged/not comparable; the import pilot is useful either way,
   but rules rows cannot move without this ruling.
2. **Slice and cadence:** which pilot set (index-driven achievements/
   item-sets/trees/talents vs scoped quests) and whether to re-pull daily/
   weekly with provenance hashes; who owns the registered app and hourly
   budget.
3. **Display of API text:** quest titles/descriptions, achievement criteria,
   preview strings come from the Developer API under the registered-app
   personal-use licence — confirm what may be displayed on the public site
   vs kept in a private layer.
4. **ID mapping for specializations/talents/titles:** API spec/talent ID
   spaces differ from client `ChrSpecialization`/`Talent` (0 overlap); map
   via TalentTab names/tooltip IDs or treat API as a new entity? Title joins
   via `Mask_ID`; power types via `PowerTypeEnum`.
5. **When to bump `ORACLE_RULES_VERSION`:** only after the pilot and a
   build-match (or explicit owner waiver) — do not add API rows to
   `ORACLE.md` before then.

---

## Sources & reproducibility (accessed 2026-12-22)

- Official developer docs: <https://develop.battle.net/documentation/guides/getting-started>,
  <https://community.developer.battle.net/documentation/guides/game-data-apis>
  (namespaces, 36,000 requests/hour + 100/s throttling); Blizzard Developer
  API Terms of Use <https://www.blizzard.com/en-us/legal/a2989b50-5f16-43b1-abec-2ae17cc09dd6/blizzard-developer-api-terms-of-use>.
- Local house rules: `/home/ian/.hermes/skills/wow-data-product/references/provenance-legal.md`,
  `/home/ian/.hermes/skills/wow-research/SKILL.md` (§Live API Check),
  `/home/ian/wow-kb/api-examples.md`, `/home/ian/wow-research-goal.md` §5/§8.
- Community corroboration of the undocumented Forever namespace / 70399
  alias (not used as authority; observed live here):
  <https://mhuijskens.com/WoWForever/Api>,
  <https://us.forums.blizzard.com/en/blizzard/t/world-of-warcraft-forever-api-namespace/59774>,
  <https://github.com/SideQuest-Guild/wow-forever-sdk> (AGENTS.md).
- Our pinned comparison layer: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`
  (`_meta`: `build_version=1.60.1.71542`, `product=wowf`, `locale=enUS`,
  `dbcache_status=applied`, `exported_at=2026-12-22T01:34:11Z`, 1,161
  tables; `Item` 32,080, `ItemSparse` 25,300, `Spell` 33,188, `SpellName`
  33,191, `QuestV2` 6,715, `Creature` 190, `Achievement` 493, `ItemSet`
  545, `AreaTable` 1,421, `Talent` 432, `ChrSpecialization` 10).
- Measurement workspace (scratch, private, not committed):
  `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_1623400a/` —
  `probe.py`, `collect_endpoints.py`, `collect_coverage.py`,
  `endpoints.json`, `coverage.json`, `api_cache/` (1,887 cached responses;
  no token stored).
