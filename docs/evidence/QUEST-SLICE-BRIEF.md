# Quest / NPC / object slice — v1 brief and world-layer data contract

Status: brief only (no implementation). Date: 2026-12-22.
Inputs read: `docs/evidence/WORLD-LAYER-SPIKE.md`, `THIRD_PARTY-NOTICES.md`,
`toolkit/notthott/world_questie.py`, `toolkit/notthott/server.py`,
`toolkit/notthott/schema.py`, `toolkit/notthott/search_merge.py`,
`toolkit/openapi.yaml`, `sketches/007-search-results/index.html`, and
skill `notthott` `references/site-design.md`.

Verified inputs on disk (2026-12-22):

- Spike SQLite: `/home/ian/notthott-data/world-questie-5a68449a377a.sqlite`
  (8.5 MB, present; tables `quests` 4,244 / `npcs` 10,119 / `objects` 6,645 /
  `items` 14,889 / `quest_relations` 4,803, `skipped_rows` 0, provenance on
  every table).
- Client export: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`
  (`QuestV2` 6,715 distinct IDs; columns `ID`, `UniqueBitFlag`,
  `UiQuestDetailsThemeID` only).
- Design language: `notthott` `references/site-design.md` (locked).
- Existing API/server patterns: `server.py` record envelope
  (`kind/id/build/hotfix/exported_at/layers/availability/fields/missing/provenance/gaps`),
  `schema.py` per-field provenance, `search_merge.py` tiering, item/spell
  detail routes.

All counts below are measured against the two SQLite files above (the spike
report's numbers plus follow-up measurements on the same files); the SQL is
reproducible from the schema in `docs/evidence/WORLD-LAYER-SPIKE.md`.

---

## 1. Decisions (settled for v1)

1. **Raw world tables, corrections NOT applied.** v1 reads the spike SQLite
   exactly as imported from QuestieDB commit `5a68449a…`. QuestieDB
   corrections (`src/corrections/Forever`, generated delta-base, trace
   layers) are **not** applied and must not be simulated in the server. Every
   gap listed below renders as an explicit unavailable state, never a guessed
   value. Applying corrections is a separate follow-up import card.
2. **Quests with no objectives text render as a partial state, not a guess.**
   The 592 quests whose `quests.objective_text` is `NULL` render
   "not available" with reason code `objective_text_missing` and the human
   reason from §5. There is no fallback to the title, to `description`
   (`description` is NULL for exactly the same 592 rows), or to a generated
   sentence. `availability` becomes `partial`.
3. **Zone is a raw ID in v1, not a resolved name.** `quests.zone` /
   `npcs.zone` / `objects.zone` is an integer (`>0` AreaTable ID, `<0`
   QuestSort ID, `0` unspecified). v1 exposes `zone_id` + derived
   `zone_kind` (`area` | `quest_sort` | `unspecified` | `null`) and states
   visibly that names are not resolved in this release. (Resolution is
   possible later: 3,260/3,260 positive quest zone IDs resolve in client
   `AreaTable` and 983/983 negative IDs resolve in client `QuestSort`, but it
   is deliberately not part of v1.)
4. **Rewards are honestly unavailable; linked items are not called rewards.**
   The client export has no quest-ID-keyed reward table (`QuestMoneyReward`,
   `QuestXP`, `QuestFactionReward` are keyed by difficulty/index, not quest
   ID; `QuestV2` has no reward column). The spike's `items.quest_ids` column
   merges `questRewards`, `relatedQuests`, and `startQuest` into one sorted
   union, so it cannot identify reward items. v1 therefore renders the
   `rewards` field as `not_available` (`rewards_not_in_export`) and shows:
   - `linked_items`: reverse lookup `items.quest_ids` (untyped, caveat
     `linked_items_untyped`), and
   - `start_items`: quest-side `quests.starts[2]` item IDs (205 quests, 206
     item refs — these are *not* present in `items.quest_ids`, measured 206
     missing links).
   Typed reward data requires a follow-up import that stores the raw item
   fields separately.
5. **Layer priority for names.** The world tables are the complete index
   (10,119 NPCs vs 190 client `Creature` rows; 6,645 objects vs 1,526 client
   `GameObjects` rows; quests have no client name at all). `name` is
   world-layer when the world row exists, else the client-layer name when
   only the client row exists. A client name is also exposed separately as
   `client_name` when the client row exists. If both names exist and are not
   byte-identical, `name_conflict: true` and both are shown — never silently
   preferred (measured conflicts: NPC 7559 world "Spotted Rabbit" vs client
   "Arctic Hare"; object 165558 "Zeppelin Landing" vs "Zeppelin Landing " with
   a trailing space).
6. **Client-only IDs still render, partial.** 3,180 quest IDs, 104 NPC IDs,
   and 884 object IDs exist in the client cross-check tables but not in the
   world import. A quest/NPC/object ID that exists in its client table gets
   HTTP 200 `partial` with the world fields explicitly unavailable
   (`world_row_missing`), not a 404. An ID in neither layer is 404
   (`<kind>_not_found`).
7. **Search covers five kinds with the existing tiering.** `/api/v1/search`
   adds `quest`, `npc`, `object` hits (when `--world-db` is configured) using
   the existing tiering and cap-before-merge rules; see §8.
8. **Ask is not touched.** The omnibar/ask integration is a separate card
   (`ask.py` must not be modified by this slice).
9. **World data stays private.** The world SQLite is opened read-only by
   explicit `--world-db PATH`; it is never copied into the repo, never
   committed, never bundled, and tests must use synthetic fixtures, never the
   real QuestieDB file.

---

## 2. Routes and configuration

CLI: `notthott serve` gains `--world-db PATH` (optional; no auto-discovery,
no hard-coded default path).

| Surface | JSON | HTML |
| --- | --- | --- |
| Quest detail | `GET /api/v1/quests/{id}` | `GET /quests/{id}` |
| NPC detail | `GET /api/v1/npcs/{id}` | `GET /npcs/{id}` |
| Object detail | `GET /api/v1/objects/{id}` | `GET /objects/{id}` |

- Invalid ID (non-integer or `< 1`) → HTTP 400 `{"error":"invalid_id"}`,
  matching the item/spell routes.
- ID in neither layer → HTTP 404 with a full `not_available` record body
  (`availability: "not_available"`, `missing: ["record"]`,
  `gaps: ["quest_not_found" | "npc_not_found" | "object_not_found"]`).
- `--world-db` omitted or unreadable → the three JSON detail routes return
  HTTP 503 `{"error":"world_unavailable"}` (HTML 503), never a fake 404.
  Search without `--world-db` behaves exactly as today (items + spells only).
  If `--world-db` is given but unreadable, `/api/v1/search` returns 503
  `world_unavailable` rather than silently dropping world kinds.
- World fields are read per request from the world SQLite (read-only, same
  style as the client export connection); the world block is read from
  `import_meta` and the per-row provenance columns, never hard-coded.
- Rate limiting: new detail routes map to `quest_detail` / `npc_detail` /
  `object_detail` in `DEFAULT_RATE_LIMITS` with the same 60/minute default as
  item/spell detail; behaviour matches existing routes.

---

## 3. Shared record envelope

Every 200 JSON record has this shape (extends the existing item/spell
`RecordBase`):

```json
{
  "kind": "quest",
  "id": 5,
  "build": {"version": "1.60.1.71542", "build_key": "...", "locale": "...", "source": "..."},
  "hotfix": {"status": "missing", "dbcache_sha256": null},
  "exported_at": "...",
  "world": {
    "source": "world:questie",
    "source_commit": "5a68449a377a079b5266ded5ce8bcc132586de17",
    "target_build": "1.60.1.69893",
    "retrieved_at": "2026-12-22T17:16:48.766287+00:00",
    "pin_mismatch": true,
    "pin_note": "World layer: QuestieDB Forever targets build 1.60.1.69893; this client export is build 1.60.1.71542 — same 1.60.1 line, different build. IDs are not adjusted across the gap."
  },
  "layers": {"client": "available", "world": "available", "derived": "available", "api": "not_wired"},
  "availability": "available",
  "fields": { "...": "per-kind, §4" },
  "missing": [],
  "provenance": {
    "title": {"layer": "world", "source": "world:questie quests.title", "build": "1.60.1.69893", "locale": null, "exported_at": null, "status": "available"},
    "rewards": {"layer": "derived", "source": "none: client export has no quest-keyed reward table; world items.quest_ids merges questRewards/relatedQuests/startQuest", "build": null, "locale": null, "exported_at": null, "status": "not_available", "reason_code": "rewards_not_in_export", "reason": "..."}
  },
  "gaps": ["zone_name_not_resolved", "rewards_not_in_export"]
}
```

Rules:

- `world.pin_mismatch` is computed as `world.target_build != build.version`
  (true for the current pair; if a fixture has equal builds it must be false).
  `pin_note` is assembled from the actual values; it is always present.
- Every key in `fields` has a matching entry in `provenance`, with:
  `layer` in `{client, world, derived}`, non-empty `source`, `status` in
  `{available, not_available}`, and `build` equal to the source build
  (`client` layer → the client export build `1.60.1.71542`; `world` layer →
  the world `target_build` `1.60.1.69893`; `derived` layer → `null`, because
  `source` names its inputs and both builds are in the envelope).
- Any provenance entry with `status: "not_available"` has non-empty
  `reason_code` and `reason` (see §5). `gaps` contains the distinct
  `reason_code`s present in `provenance` plus any applicable caveat codes
  (`zone_name_not_resolved`, `rewards_not_in_export`,
  `linked_items_untyped`, `not_in_client_questv2`, `name_conflict`).
- `missing` lists only the **core fields** that are unavailable (null). It
  does not list optional secondary fields (`client_name`) or constant v1
  limitations (`rewards`). `availability` is `partial` iff `missing` is
  non-empty (for a 200 record); otherwise `available`.
- `layers.world` is `not_available` when no world row exists for the ID
  (client-only records); `layers.client` is `available` whenever the client
  file is open.
- Empty string is a present value (`status: "available"`, value `""`), never
  a missing field; `NULL` is missing. This is the repo's existing
  empty-vs-missing distinction.
- `world`, `layers`, `provenance`, `gaps` and per-field `reason_code`/`reason`
  are additive to the existing OpenAPI `RecordBase`/`Provenance` schemas.

### Core field sets (drive `availability`)

| Kind | Core fields |
| --- | --- |
| quest | `title`, `level`, `zone_id`, `objective_text`, `givers`, `finishers` |
| npc | `name`, `level`, `zone_id`, `spawns` |
| object | `name`, `zone_id`, `spawns` |

Measured availability under these rules on the real data:
quests 3,581 available / 663 partial (+ 3,180 client-only partial = 200
`partial`); NPCs 7,520 available / 2,599 partial (+ 104 client-only);
objects 4,896 available / 1,749 partial (+ 884 client-only).

---

## 4. Field-level source map

Abbreviations: `world:` = `world:questie` at commit
`5a68449a377a079b5266ded5ce8bcc132586de17`, `target_build`
`1.60.1.69893`; `client:` = client export build `1.60.1.71542`.
"derived" = computed by the server from the named inputs.

### 4.1 Quest (`/api/v1/quests/{id}`, `/quests/{id}`)

`fields`:

```json
{
  "title": "Jitters' Growling Gut",
  "level": 20,
  "zone_id": 10,
  "zone_kind": "area",
  "objective_text": "Speak with Chef Grual.",
  "description": "Speak with Chef Grual.",
  "givers": {"npcs": [{"id": 288, "name": "Jitters"}], "objects": [], "items": []},
  "finishers": {"npcs": [{"id": 272, "name": "Chef Grual"}], "objects": [], "items": []},
  "related_quests": [
    {"relation_type": "next_in_chain", "id": 93, "title": "Dusky Crab Cakes"},
    {"relation_type": "pre_quest_single", "id": 163, "title": "Raven Hill"}
  ],
  "linked_items": [],
  "rewards": null,
  "in_client_questv2": true
}
```

| Field | Layer | Source | Build | Notes / missing behaviour |
| --- | --- | --- | --- | --- |
| `title` | world | `world:questie quests.title` (raw `name`) | 1.60.1.69893 | never null for a world row; null + `world_row_missing` for client-only |
| `level` | world | `world:questie quests.level` (`questLevel`, fallback `requiredLevel`) | 1.60.1.69893 | integer as stored (range −1..70; `-1` is shown raw, not decoded) |
| `zone_id` | world | `world:questie quests.zone` (raw `zoneOrSort`) | 1.60.1.69893 | `NULL` → missing, `zone_id_missing` (1 quest: 9321) |
| `zone_kind` | derived | sign of `zone_id`: `>0` area, `<0` quest_sort, `0` unspecified | null | null with `zone_id_missing` when `zone_id` is null |
| `objective_text` | world | `world:questie quests.objective_text` (joined `objectivesText`) | 1.60.1.69893 | `NULL` → missing, `objective_text_missing` (592) |
| `description` | world | `world:questie quests.description` (`triggerEnd` text else `objectivesText`) | 1.60.1.69893 | `NULL` for the same 592; when non-null and different from `objective_text` (32 quests) rendered as completion text |
| `givers.npcs` | world | `quests.giver_npcs` + `npcs.name` | 1.60.1.69893 | list, possibly `[]`; all referenced IDs exist in `npcs` (0 dangling) |
| `givers.objects` | derived | `quests.starts[1]` + `objects.name` | null | list; 239 quests have object starters; all 225 distinct object refs exist |
| `givers.items` | derived | `quests.starts[2]` + `items.name` | null | list; 205 quests have start items (206 refs, all resolve) |
| `finishers.npcs` | world | `quests.finisher_npcs` + `npcs.name` | 1.60.1.69893 | list; 296 quests have no creature finisher |
| `finishers.objects` | derived | `quests.ends[1]` + `objects.name` | null | 206 quests have object finishers; 0 item finishers (`ends[2]` is empty everywhere) |
| `finishers.items` | derived | `quests.ends[2]` (always `[]` at this commit) | null | present-empty list |
| `givers` (composite) | derived | union of the three categories | null | single provenance entry keyed `givers`; reason `giver_not_recorded` when all three lists are empty (85 quests, e.g. 614) |
| `finishers` (composite) | derived | union of the three categories | null | reason `finisher_not_recorded` when all three lists are empty (91 quests) |
| `related_quests` | derived | `quest_relations` + `quests.title`, sorted by `(relation_type, id)` | null | 4,803 rows across 3,000 quests; 7 relation types: `pre_quest_single` 2,341, `next_in_chain` 1,431, `exclusive_to` 632, `in_group_with` 204, `pre_quest_group` 110, `child_quest` 43, `parent_quest` 42; all target IDs exist in `quests` (0 dangling); `[]` allowed |
| `linked_items` | derived | reverse lookup `items.quest_ids` contains quest id + `items.name`, sorted by id | null | 1,792 quests / 2,947 links; **untyped** (merged reward/related/starter); `[]` present-empty |
| `rewards` | derived (none) | client has no quest-keyed reward table; world `items.quest_ids` merges types | null | always `null`, `not_available`, `rewards_not_in_export`; not in `missing`, does not affect availability |
| `in_client_questv2` | client | `client:QuestV2.ID` presence | 1.60.1.71542 | boolean; `false` for 709 world-only quests, `true` for 3,535 matched; when `false` add gap `not_in_client_questv2` |

Related quest plain-language labels for HTML (grouping only; JSON keeps the
raw `relation_type`): `pre_quest_single` → "Requires (single)", `pre_quest_group`
→ "Requires (group)", `next_in_chain` → "Next in chain", `child_quest` →
"Child quest", `parent_quest` → "Parent quest", `in_group_with` → "In group
with", `exclusive_to` → "Exclusive to". Do not invent gameplay claims beyond
the QuestieDB key names.

### 4.2 NPC (`/api/v1/npcs/{id}`, `/npcs/{id}`)

`fields`:

```json
{
  "name": "Flesh Eater",
  "client_name": null,
  "name_conflict": false,
  "level": "24-25",
  "zone_id": 10,
  "zone_kind": "area",
  "spawns": {"point_count": 9, "zones": [10]},
  "gives_quests": [],
  "finishes_quests": []
}
```

| Field | Layer | Source | Build | Notes / missing behaviour |
| --- | --- | --- | --- | --- |
| `name` | world (or client fallback) | `world:questie npcs.name`; if no world row, `client:Creature.Name_lang` | corresponding build | empty string is present (`""`, neutral empty state — 1 NPC: 15672); null only if neither row exists (404) |
| `client_name` | client | `client:Creature.Name_lang` | 1.60.1.71542 | null + `client_row_missing` when the ID is not in `Creature` (10,033 of 10,119 world NPCs); optional secondary field, not in `missing` |
| `name_conflict` | derived | `npcs.name` vs `Creature.Name_lang` (byte comparison) | null | true only when both exist and differ (7559); gap `name_conflict` |
| `level` | world | `world:questie npcs.level` (text from `minLevel`/`maxLevel`) | 1.60.1.69893 | string, e.g. `"24-25"` or `"25"`; 0 nulls |
| `zone_id` | world | `world:questie npcs.zone` | 1.60.1.69893 | 0 for 2,599 NPCs (the same NPCs without spawns) — shown as "Zone not recorded (ID 0)", present not missing |
| `zone_kind` | derived | sign of `zone_id` | null | `area` / `quest_sort` / `unspecified` (`0`) |
| `spawns` | derived | `world:questie npcs.spawns` JSON → `{point_count, zones}` | null | no coordinates exposed in v1; null + `spawns_missing` for 2,599 NPCs; zones is a sorted list of integer zone IDs from the JSON keys |
| `gives_quests` | derived | reverse lookup `quests.giver_npcs` contains NPC id + `quests.title`, sorted by quest id | null | 1,504 NPCs give ≥1 quest; `[]` present-empty ("No quests recorded…") |
| `finishes_quests` | derived | reverse lookup `quests.finisher_npcs` contains NPC id + `quests.title`, sorted by id | null | 1,361 NPCs finish ≥1 quest; `[]` present-empty |

### 4.3 Object (`/api/v1/objects/{id}`, `/objects/{id}`)

`fields`:

```json
{
  "name": "Old Lion Statue",
  "client_name": null,
  "name_conflict": false,
  "zone_id": 44,
  "zone_kind": "area",
  "spawns": {"point_count": 1, "zones": [44]},
  "linked_quests": [
    {"id": 94, "title": "A Watchful Eye", "role": "ends"},
    {"id": 248, "title": "Looking Further", "role": "starts"},
    {"id": 249, "title": "Morganth", "role": "starts"}
  ]
}
```

| Field | Layer | Source | Build | Notes / missing behaviour |
| --- | --- | --- | --- | --- |
| `name` | world (or client fallback) | `world:questie objects.name`; if no world row, `client:GameObjects.Name_lang` | corresponding build | empty string is present: 80 objects (e.g. 3265, 6286) |
| `client_name` | client | `client:GameObjects.Name_lang` | 1.60.1.71542 | null + `client_row_missing` for 6,003 world-only objects; optional, not in `missing` |
| `name_conflict` | derived | `objects.name` vs `GameObjects.Name_lang` (byte comparison) | null | true for 165558 (trailing space in client name); gap `name_conflict` |
| `zone_id` | world | `world:questie objects.zone` | 1.60.1.69893 | 0 for 1,749 objects (the same objects without spawns) — "Zone not recorded (ID 0)" |
| `zone_kind` | derived | sign of `zone_id` | null | `area` / `quest_sort` / `unspecified` |
| `spawns` | derived | `world:questie objects.spawns` JSON → `{point_count, zones}` | null | null + `spawns_missing` for 1,749 objects; no coordinates exposed |
| `linked_quests` | derived | `objects.quest_ids` + `quests.title`, role from `quests.starts[1]` / `quests.ends[1]`, sorted by quest id | null | `role` ∈ `starts` / `ends` / `starts_and_ends` (85 quest-object pairs do both) / `unclassified`; measured 0 mismatch between `objects.quest_ids` and the quest-side lists; 225 objects have links, 6,420 have `[]` (present-empty) |

### 4.4 Client tables used (and not used)

Used by this slice from the client export (build `1.60.1.71542`):
`QuestV2.ID` (quest presence), `Creature.Name_lang` (NPC `client_name` /
client-only fallback), `GameObjects.Name_lang` (object `client_name` /
client-only fallback), plus the existing item/spell tables for the existing
detail pages.

Not used by this slice: `QuestV2.UniqueBitFlag` /
`UiQuestDetailsThemeID` (not rendered; may be exposed as raw client
provenance later), `Spell` (no quest→spell link exists in the spike
import), `QuestMoneyReward` / `QuestXP` / `QuestFactionReward` (not
quest-ID-keyed), `Creature`/`GameObjects` positions (no map in v1).
Coverage cross-check (from the spike): quests 3,535 matched / 709
world-only / 3,180 client-only; NPCs 86 / 10,033 / 104; objects 642 / 6,003
/ 884; items 14,874 / 15 / 17,206.

---

## 5. Honest-missing rules

1. A field whose value is `NULL` in the source layer is returned as `null`
   with provenance `status: "not_available"`, a `reason_code`, and the exact
   human `reason` from §5. The HTML renders the literal phrase
   `not available` plus that reason. Never a placeholder value, never a
   guessed fallback, never the title used as objectives text.
2. A present empty value is **not** missing: `""` for a string, `[]` for a
   list, `0` for `zone_id`. HTML renders these as neutral states:
   - empty string name: `empty — present, no text` (not `not available`);
   - `zone_id` 0: `Zone not recorded (ID 0)`;
   - empty list (`linked_items`, `linked_quests`, `gives_quests`,
     `finishes_quests`): a short neutral "none recorded in the world layer"
     line — never "not available", and never interpreted as "no rewards".
3. A record that exists only in the client layer (client-only quest 1, NPC
   23909, object 423052) is HTTP 200 `partial`; every world field is `null`
   with `world_row_missing`; `layers.world` is `not_available`; the page
   says the ID is not in the QuestieDB import (for quest 1 it also says the
   ID is present in `QuestV2`). It is not a 404.
4. An ID in neither layer is 404 `not_available` with
   `gaps: ["<kind>_not_found"]`. The JSON body is still a valid record
   envelope (`fields: {}`, `missing: ["record"]`).
5. Corrections are never implied: every reason that touches a raw-table gap
   says corrections are not applied in this import. The page must not show a
   correction form that suggests the page value changed (existing item/page
   rule); no correction intake is added by this slice.
6. Build-pin honesty is visible, not hidden: the world block carries
   `target_build` 1.60.1.69893, the client block carries 1.60.1.71542,
   `pin_mismatch: true`, and the HTML shows both builds and the pin note
   outside the provenance disclosure.

### Reason-code table (exact human strings)

| `reason_code` | When | Human `reason` (exact) |
| --- | --- | --- |
| `world_row_missing` | world row absent, client row present | `Not in the QuestieDB world import at commit 5a68449a; corrections are not applied in this import.` |
| `objective_text_missing` | `objective_text` / `description` NULL (592 quests) | `QuestieDB's raw Forever entry at commit 5a68449a has no objectives text; corrections are not applied in this import.` |
| `zone_id_missing` | `zone` NULL (1 quest: 9321) | `The QuestieDB entry has no zone or sort ID.` |
| `giver_not_recorded` | all giver lists empty (85 quests) | `No creature, object, or item is recorded as starting this quest in the QuestieDB import.` |
| `finisher_not_recorded` | all finisher lists empty (91 quests) | `No creature or object is recorded as finishing this quest in the QuestieDB import.` |
| `spawns_missing` | `spawns` NULL (2,599 NPCs / 1,749 objects) | `The QuestieDB entry records no spawn points.` |
| `client_row_missing` | no client `Creature` / `GameObjects` row | `Not present in this client export's Creature table.` / `Not present in this client export's GameObjects table.` |
| `rewards_not_in_export` | quest `rewards` (always) | `Rewards are not available: the client export has no per-quest reward rows, and the QuestieDB import does not distinguish reward items from related or starting items.` |
| `zone_name_not_resolved` | caveat when `zone_id` is non-null | `Zone names are not resolved in this release; the zone is shown as its raw ID.` |
| `linked_items_untyped` | caveat when `linked_items` non-empty | `QuestieDB links items to quests as rewards, related items, or starting items; the import does not distinguish them.` |
| `not_in_client_questv2` | caveat when `in_client_questv2` is false | `This quest is in the QuestieDB import but not in this client export's QuestV2 table (build pin gap: 1.60.1.69893 vs 1.60.1.71542).` |
| `name_conflict` | world name ≠ client name | `The world and client layers give different names; both are shown and neither is silently preferred.` |

## 6. JSON field details worth pinning

- `givers` / `finishers` each carry one provenance entry (layer `derived`,
  source naming all inputs and tables); their sublists carry only
  `{id, name}` objects sorted by id. `finishers.items` is always `[]`.
- `spawns` never serialises coordinates in v1; `point_count` is the total
  number of `[x, y]` pairs across all zone keys, `zones` is the sorted list
  of integer keys.
- `related_quests` sorting is `(relation_type asc, id asc)`; titles are
  looked up from `quests.title` for the target id (all resolve).
- `linked_items` and `start_items` item names come from the world `items`
  table; HTML links them to the existing `/items/{id}` page. (15 world items
  are not in client `Item`; those links resolve to the existing honest
  `not_available` item page — acceptable in v1.)
- `in_client_questv2` is always a boolean (never null): the client export is
  always present when the server runs.

---

## 7. HTML pages (locked design language)

Follow `notthott` `references/site-design.md` and the existing record-page
grammar; the slice adds no new visual system. Required patterns, cited from
the skill:

- **Plain-language first line** before the field grid: one sentence stating
  what the record is (e.g. "Level 20 quest in zone 10 — given by Jitters,
  finished by Chef Grual."), using names not raw enum tokens or reason codes.
- **Field grid is the hero**: label · value per row *(amended 2026-12-22: after QA-05 the per-row source chips moved into the `Where this came from` disclosure — the grid is label · value; the disclosure lists every field's source string)*; each row's
  full provenance (layer, source, build, status, reason) is behind a
  **`Where this came from`** disclosure (`<details><summary>Where this came
  from</summary>…</details>`) — provenance is not a second wall of tables in
  the reading path. Per-field source strings listed in §4 appear inside it.
- **Partial/empty states**: missing fields render `not available` (amber)
  with the human reason; empty fields render the neutral states in §5
  (`empty — present, no text`, `Zone not recorded (ID 0)`, "none recorded").
  Status badge `AVAILABLE`/`PARTIAL` matches JSON `availability`.
- **Build-pin note visible** outside the disclosure on every quest/NPC/object
  page: both build strings (`1.60.1.69893` and `1.60.1.71542`), "QuestieDB",
  and the statement that IDs are not adjusted. The client build banner stays.
- **Links**: quest giver/finisher names link to `/npcs/{id}`,
  `/objects/{id}`, `/items/{id}` as applicable; related quests link to
  `/quests/{id}`; NPC `gives_quests`/`finishes_quests` and object
  `linked_quests` link to `/quests/{id}`; item lists link to `/items/{id}`.
  No dead links on the fixture records below.
- **No map, no coordinates**: spawn info is text summary ("9 spawn points in
  zone 10"), never a map, marker, or coordinate readout.
- **Search results page (007 pattern)**: `/search` HTML shows kind chips and
  per-kind counts for item/spell/quest/npc/object when world is configured;
  each row links to the right detail URL; the form/help copy says search
  covers items, spells, quests, NPCs, and objects. (Sketch 007 is untracked
  exploration; its "quests are not searchable" line is stale and must not be
  copied into the server-rendered page or committed.) Home page copy
  likewise.
- **Objective/polish floor from round 03**: functional text ≥ 11px (word-
  bearing labels ≥ 12px), pointer targets ≥ 24px, no horizontal overflow at
  390px viewport, heading hierarchy does not skip, no zero-offset chromatic
  glows, focus uses outline + border. Existing `_html_page` CSS fixes are the
  floor.

---

## 8. Search contract

`GET /api/v1/search?q=…&limit=…` (limit 1..20, default 20; blank q / bad
limit unchanged 400).

- **Kinds**: `item`, `spell` (existing) plus `quest` (name = `quests.title`),
  `npc` (`npcs.name`), `object` (`objects.name`) when `--world-db` is set.
  Hit shape keeps `kind, id, name, quality_id, icon_id`; world kinds have
  `quality_id: null, icon_id: null`. Empty names stay `""` in hits (ID search
  still finds them).
- **Tiering** (`search_merge`): tier = 4 exact ID (`str(id) == query`), 3
  exact name (casefold), 2 prefix, 1 substring, 0 otherwise. Rank key:
  `(0 if tier == 4 else 1, kind_order, -tier, deprecated_demote, id)` with
  `kind_order` = `item < spell < quest < npc < object`. This preserves owner
  decision D1 for item/spell (exact ID first across kinds, then items across
  tiers, then spells) and extends the same rule to the new kinds.
- **Cap before merge**: each kind's SQL candidate query is limited to
  `limit` with an `ORDER BY` that already expresses exact-ID, exact-name,
  prefix, then id (and the existing deprecated demotion for items/spells), so
  no match can be crowded out by a lower-ID set of substring matches. Use
  `COALESCE(name, '')` so NULL names do not break ordering; empty names only
  match via the exact-ID branch for non-empty queries.
- **Fair share**: let `n` be the number of kinds with ≥1 candidate. Each
  such kind reserves `max(1, limit // n)` slots in rank order; remaining
  slots fill from the global rank order; the final list is re-sorted by the
  rank key and capped at `limit`. For two kinds present this is identical to
  today's half-split (`max(1, limit // 2)`), so existing item/spell tests
  keep passing.
- **`total`** = distinct matching records across all five kinds before the
  cap; `capped` = `total > count`. With no `--world-db`, total/results are
  exactly today's item+spell set. With `--fts-db` **and** `--world-db`, the
  FTS item/spell rows are merged with the world candidates through the same
  merge rule and `total` adds both; world hits must not silently disappear.
- **HTML**: `/search?q=…` lists all returned kinds with links; per-kind
  counts shown (007 pattern); no bulk export; home page copy updated.

Pinned real-data expectations (computed with the rule above):

| Query | count | total | capped | Expected result order `(kind, id)` |
| --- | --- | --- | --- | --- |
| `Old Lion Statue` | 1 | 1 | false | `(object, 31)` |
| `Flesh Eater` | 1 | 1 | false | `(npc, 3)` |
| `Jitters` | 4 | 4 | false | `(item, 2560)`, `(quest, 5)`, `(quest, 240)`, `(npc, 288)` |
| `3265` | 3 | 3 | false | `(item, 3265)`, `(npc, 3265)`, `(object, 3265)` (object name `""`) |
| `Wanted` | 20 | 53 | true | `(item, 221314)`, `(quest, 169)`, `(quest, 176)`, `(quest, 180)`, `(quest, 256)`, `(quest, 398)`, `(quest, 549)`, `(quest, 566)`, `(quest, 684)`, `(quest, 685)`, `(quest, 895)`, `(quest, 2781)`, `(quest, 2875)`, `(quest, 4740)`, `(object, 256)`, `(object, 1763)`, `(object, 3972)`, `(object, 164867)`, `(object, 47)`, `(object, 60)` |

(For `Wanted`: item 221314 = "Wanted Notice"; 21 quest + 31 object + 1 item
matches; kind fair share 6 + global fill yields 1 item / 13 quests / 6
objects; objects 256/1763/3972/164867 are named exactly "WANTED" so they
outrank the prefix-named objects inside the object kind.)

---

## 9. Acceptance criteria (binding; verify-writer amy)

Each check is against `/home/ian/notthott-data/world-questie-5a68449a377a.sqlite`,
`/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`, and live server output at
the pinned paths. "Record" means the JSON body; "page" means the HTML body.
No criterion below is aesthetic; CSS/viewport checks are objective
measurements.

### A. Configuration, provenance, data boundary

- **A1** `notthott serve --db <client> --world-db <world>` starts; the three
  JSON routes and HTML routes return 200 for fixtures in C/D/E.
- **A2** Without `--world-db`: `/api/v1/quests/5`, `/api/v1/npcs/3`,
  `/api/v1/objects/31` return 503 `{"error":"world_unavailable"}`; `/search`
  and `/api/v1/search` return the existing item+spell results unchanged
  (full existing suite passes). With `--world-db` pointing at a missing
  file: world routes 503 and `/api/v1/search` 503 `world_unavailable`.
- **A3** With the real world DB, every quest/NPC/object record's `world`
  block equals `import_meta`: `source "world:questie"`, `source_commit`
  `5a68449a377a079b5266ded5ce8bcc132586de17`, `target_build "1.60.1.69893"`,
  `retrieved_at "2026-12-22T17:16:48.766287+00:00"`; `build.version` is
  `"1.60.1.71542"`; `pin_mismatch` is `true`; `pin_note` contains both build
  strings. Mutating a copy's `import_meta` (`source_commit`, `target_build`)
  and restarting changes those values and the world-layer provenance
  `build`s (no hard-coded constants in server code).
- **A4** Data boundary: `git ls-files` matches no `*.sqlite`/`*.db`; the
  world DB path is not referenced as a committed default; new tests use
  synthetic client+world fixtures only (no QuestieDB rows); `/api/v1/export`,
  `/api/v1/bulk`, `/api/v1/assets`, `/api/v1/assets/x.png` remain 404; no
  `/export`, `/bulk`, `/assets` in OpenAPI paths; server opens the world DB
  read-only.
- **A5** Baseline counts unchanged in the spike DB (sanity against accidental
  edits): quests 4,244, npcs 10,119, objects 6,645, items 14,889,
  quest_relations 4,803, skipped_rows 0; `objective_text` NULL 592;
  `zone` NULL 1; `giver_npcs='[]'` 527; `finisher_npcs='[]'` 296; composite
  no giver 85; composite no finisher 91; NPC spawns NULL 2,599; object
  spawns NULL 1,749; `in QuestV2` matched 3,535 / world-only 709 / client-only
  3,180.

### B. Shared record contract

- **B1** Every 200 record has all top-level keys `kind, id, build, hotfix,
  exported_at, world, layers, availability, fields, missing, provenance,
  gaps`; `kind` matches the route.
- **B2** Every `fields` key has a `provenance` entry with `layer` ∈
  `{client, world, derived}`, non-empty `source`, `status` ∈
  `{available, not_available}`; world-layer entries have `build` =
  `"1.60.1.69893"`, client-layer entries `"1.60.1.71542"`, derived entries
  `null`; every `not_available` entry has non-empty `reason_code` from the §5
  table and the exact `reason` string from that table.
- **B3** `missing` contains only core fields (§3 table); `availability` is
  `partial` iff `missing` is non-empty on a 200 record, else `available`.
  `gaps` contains every distinct provenance `reason_code` plus applicable
  caveats. `rewards` is never in `missing` and does not affect availability.
- **B4** Unknown IDs `999999` → 404 with `availability: "not_available"`,
  `missing: ["record"]`, `gaps: ["quest_not_found"]` (same for NPC/object
  with `npc_not_found` / `object_not_found`); non-integer or `0` ID → 400
  `invalid_id`.

### C. Quest detail fixtures (`/api/v1/quests/{id}`, `/quests/{id}`)

- **C1 (quest 5)** `availability: "available"`, `missing: []`,
  `fields.title` `"Jitters' Growling Gut"`, `level` 20, `zone_id` 10,
  `zone_kind` `"area"`, `objective_text` and `description`
  `"Speak with Chef Grual."`, `givers` `{"npcs":[{"id":288,"name":"Jitters"}],"objects":[],"items":[]}`,
  `finishers` `{"npcs":[{"id":272,"name":"Chef Grual"}],"objects":[],"items":[]}`,
  `related_quests` exactly
  `[{"relation_type":"next_in_chain","id":93,"title":"Dusky Crab Cakes"},{"relation_type":"pre_quest_single","id":163,"title":"Raven Hill"}]`,
  `linked_items: []`, `rewards: null`, `in_client_questv2: true`;
  `gaps` contains `zone_name_not_resolved` and `rewards_not_in_export`;
  `provenance.rewards.status` `not_available` / `rewards_not_in_export`.
- **C2 (quest 45)** `givers` `{"npcs":[],"objects":[{"id":55,"name":"A half-eaten body"}],"items":[]}`,
  `finishers` `{"npcs":[],"objects":[{"id":56,"name":"Rolf's corpse"}],"items":[]}`,
  `availability: "available"`, `in_client_questv2: true`, fields
  title `"Discover Rolf's Fate"`, level 10, zone_id 12, objective
  `"Search the murloc village for Rolf, or signs of his death."`; related
  quests contain `next_in_chain → 71` ("Report to Thomas") and
  `pre_quest_single → 37` ("Find the Lost Guards").
- **C3 (quest 2)** `givers` `{"npcs":[],"objects":[],"items":[{"id":16305,"name":"Sharptalon's Claw"}]}`,
  `finishers` `{"npcs":[{"id":12696,"name":"Senani Thunderheart"}],"objects":[],"items":[]}`,
  `availability: "available"`, `missing: []` (item giver satisfies the
  givers core field).
- **C4 (quest 6)** `linked_items` exactly
  `[{"id":60,"name":"Layered Tunic"},{"id":3070,"name":"Ensign Cloak"},{"id":6076,"name":"Tapered Pants"}]`,
  `gaps` contains `linked_items_untyped`; `rewards` is null
  (`rewards_not_in_export`); page labels the section as linked items, not
  "Rewards", and shows the untyped caveat.
- **C5 (quest 247)** `objective_text: null`, `description: null`,
  `missing` contains `objective_text`, `availability: "partial"`,
  `in_client_questv2: true`, `provenance.objective_text` status
  `not_available`, reason_code `objective_text_missing`, exact reason string;
  page contains `not available` and the exact reason string.
- **C6 (quest 9321)** `zone_id: null`, `zone_kind: null`,
  `objective_text: null`, `level: -1` (present), `in_client_questv2: false`;
  `missing` contains `zone_id` and `objective_text`; reasons
  `zone_id_missing` and `objective_text_missing`; `gaps` contains
  `not_in_client_questv2`; `availability: "partial"`.
- **C7 (quest 614)** `givers` all three lists `[]`, `finishers` all three
  lists `[]`; `missing` contains `givers` and `finishers`; reasons
  `giver_not_recorded` and `finisher_not_recorded`; `availability: "partial"`;
  `in_client_questv2: true`.
- **C8 (quest 117)** `in_client_questv2: false` (provenance layer client,
  build `1.60.1.71542`, status available, value false); `gaps` contains
  `not_in_client_questv2`; `availability: "available"` (world core fields all
  present); page says the quest is not in this client export's `QuestV2`.
- **C9 (quest 1, client-only)** HTTP 200, `availability: "partial"`,
  `layers.world: "not_available"`, `fields.title/level/zone_id/objective_text`
  all `null`, `givers`/`finishers` all lists `[]`, `related_quests: []`,
  `linked_items: []`, `rewards: null`, `in_client_questv2: true`; `missing`
  contains `title`, `level`, `zone_id`, `objective_text`, `givers`,
  `finishers`; world-field provenance reasons are `world_row_missing`; page
  shows `not available` with the exact `world_row_missing` reason.
- **C10** Related quests 4,803-row/7-type totals match the source table
  (geo check via fixture queries); any target title unresolved → `null` +
  reason (0 unresolved in real data).

### D. NPC detail fixtures (`/api/v1/npcs/{id}`, `/npcs/{id}`)

- **D1 (NPC 3)** `name` `"Flesh Eater"`, `client_name: null` with
  provenance reason `client_row_missing`, `name_conflict: false`, `level`
  `"24-25"`, `zone_id` 10, `zone_kind` `"area"`, `spawns`
  `{"point_count":9,"zones":[10]}`, `gives_quests: []`,
  `finishes_quests: []`, `availability: "available"`.
- **D2 (NPC 288)** `name` `"Jitters"`, `level` `"25"`, `zone_id` 10,
  `spawns` `{"point_count":1,"zones":[10]}`, `gives_quests` exactly
  `[{"id":5,"title":"Jitters' Growling Gut"},{"id":268,"title":"Return to Sven"}]`,
  `finishes_quests` exactly
  `[{"id":163,"title":"Raven Hill"},{"id":240,"title":"Return to Jitters"},{"id":453,"title":"Finding the Shadowy Figure"}]`.
- **D3 (NPC 19)** `spawns: null`, `missing: ["spawns"]`, reason
  `spawns_missing`, `zone_id: 0`, `zone_kind: "unspecified"`,
  `availability: "partial"`; page shows `not available` + spawns reason and
  `Zone not recorded (ID 0)`.
- **D4 (NPC 15672)** `name: ""` with provenance status `available`, value
  `""`; page contains `empty — present, no text` for the name and does not
  render the name as `not available`; `spawns: null` → `missing: ["spawns"]`.
- **D5 (NPC 7559)** `name` `"Spotted Rabbit"` (layer world, build
  `1.60.1.69893`), `client_name` `"Arctic Hare"` (layer client, build
  `1.60.1.71542`), `name_conflict: true`, `gaps` contains `name_conflict`;
  page shows both names and the conflict reason.
- **D6 (NPC 2671)** `name` `"Mechanical Squirrel"`, `client_name`
  `"Mechanical Squirrel"`, `name_conflict: false`.
- **D7 (NPC 23909, client-only)** HTTP 200, `availability: "partial"`,
  `name` `"Sinister Squashling"` with provenance layer `client` and build
  `1.60.1.71542`, `client_name` `"Sinister Squashling"`, `name_conflict:
  false`, `layers.world: "not_available"`,`level`/`zone_id`/`spawns` null
  with `world_row_missing`, `missing` contains `level`, `zone_id`, `spawns`.
- **D8** Unknown NPC `999999` → 404 `npc_not_found`.

### E. Object detail fixtures (`/api/v1/objects/{id}`, `/objects/{id}`)

- **E1 (object 31)** `name` `"Old Lion Statue"`, `client_name: null`
  (`client_row_missing`), `name_conflict: false`, `zone_id` 44,
  `zone_kind: "area"`, `spawns` `{"point_count":1,"zones":[44]}`,
  `linked_quests` exactly
  `[{"id":94,"title":"A Watchful Eye","role":"ends"},{"id":248,"title":"Looking Further","role":"starts"},{"id":249,"title":"Morganth","role":"starts"}]`,
  `availability: "available"`.
- **E2 (objects 55, 56)** object 55 `linked_quests` =
  `[{"id":37,"title":"Find the Lost Guards","role":"starts"},{"id":45,"title":"Discover Rolf's Fate","role":"starts"}]`;
  object 56 `linked_quests` =
  `[{"id":45,"title":"Discover Rolf's Fate","role":"ends"},{"id":71,"title":"Report to Thomas","role":"ends"}]`.
  *Corrected 2026-12-22 (amy, t_770e0dc6): the roles above are transposed in this brief — raw
  rows: quest 37 `ends=[null,[55]]`, quest 71 `starts=[null,[56]]`; the API implementation per
  §4.3 (object 55 → quest 37 role `ends`; object 56 → quest 71 role `starts`) is correct.*
- **E3 (object 38)** `spawns: null`, `missing: ["spawns"]`, reason
  `spawns_missing`, `zone_id: 0`, `zone_kind: "unspecified"`,
  `linked_quests: []` (present-empty, not missing), `availability: "partial"`;
  page shows the neutral "none recorded" line for quests, not `not available`.
- **E4 (object 3265)** `name: ""` (present-empty), `zone_id: 0`,
  `spawns: null`, `linked_quests: []`, `availability: "partial"`; page
  contains `empty — present, no text` for the name and not a missing state.
- **E5 (object 6286)** `name: ""` (present-empty), `zone_id` 331,
  `spawns` `{"point_count":1,"zones":[331]}`, `linked_quests: []`,
  `availability: "available"` (empty name does not force partial).
- **E6 (object 165558, name conflict)** `name` `"Zeppelin Landing"`,
  `client_name` `"Zeppelin Landing "` (trailing space preserved byte-exact),
  `name_conflict: true`, `gaps` contains `name_conflict`; page shows both and
  the conflict reason.
- **E7 (object 80)** `name` `"Old Coast Road"`, `client_name`
  `"Old Coast Road"`, `name_conflict: false`.
- **E8 (object 423052, client-only)** HTTP 200, `availability: "partial"`,
  `name` `"Hammerfall"` (layer client, build `1.60.1.71542`), `client_name`
  `"Hammerfall"`, `name_conflict: false`, `layers.world: "not_available"`,
  `zone_id`/`spawns` null with `world_row_missing`, `missing` contains
  `zone_id`, `spawns`.
- **E9** Unknown object `999999` → 404 `object_not_found`.

### F. Search

- **F1** `/api/v1/search?q=Old+Lion+Statue` → 200, `count` 1, `total` 1,
  `capped` false, results `[{"kind":"object","id":31,"name":"Old Lion Statue","quality_id":null,"icon_id":null}]`.
- **F2** `/api/v1/search?q=Flesh+Eater` → 200, count 1, total 1, result
  `kind":"npc","id":3,"name":"Flesh Eater"`.
- **F3** `/api/v1/search?q=Jitters` → 200, count 4, total 4, `(kind, id)`
  order exactly `(item,2560), (quest,5), (quest,240), (npc,288)`.
- **F4** `/api/v1/search?q=3265` → 200, count 3, total 3, order
  `(item,3265), (npc,3265), (object,3265)`, object name `""`.
- **F5** `/api/v1/search?q=Wanted` → 200, count 20, total 53, capped true,
  order exactly the 20 `(kind,id)` pairs in §8's table.
- **F6** Cap-before-merge tests for the new kinds: synthetic fixture where
  the exact/prefix match has a higher ID than `limit` substring matches must
  surface the best-tier row; SQL `ORDER BY` must express the tier. Merge
  fixture proves exact ID (any kind) first, then kind order
  `item < spell < quest < npc < object`, then exact name > prefix > substring,
  then id; fair share `max(1, limit // n_present)` then global fill; with
  only item+spell present the results equal today's (existing tests
  unchanged).
- **F7** `total` includes all matching kinds (no double count); without
  `--world-db`, `/api/v1/search?q=Jitters` returns only the item hit and
  total 1 (existing behaviour). With `--fts-db` + `--world-db`, a query
  matching both (e.g. `Jitters`) still returns the quest/npc hits and the
  item hit; `total` adds both sources.
- **F8** Validation unchanged: blank `q` → 400 `query_required`; `limit=0`,
  `limit=21`, non-integer → 400; oversize strings still 400/413 as today.

### G. HTML acceptance (objective)

- **G1** For quest 5, NPC 3, object 31: HTTP 200; `<h1>` contains the record
  name/title and ID; a plain-language first line appears before the field
  grid; page contains `<details` with `<summary>Where this came from</summary>`;
  inside it every field key from §4 appears with its source string (e.g.
  `world:questie quests.title`, `world:questie quests.objective_text`,
  `world:questie objects.spawns`, `client:Creature.Name_lang` where
  applicable) and its layer/build/status; the page body outside the
  disclosure contains both `"1.60.1.69893"` and `"1.60.1.71542"`, the word
  `"QuestieDB"`, and the statement that IDs are not adjusted.
- **G1a (amends G1, 2026-12-22 after QA-05 RED-2):** the `<h1>` is the record name/title
  only (the design port's plain-language heading — QA round 5 required the title without an ID
  prefix). The record ID must still be visible on the page outside the `<h1>` (record meta line or
  Details fact row, e.g. `ID 5`); the G1 ID check moves there. Everything else in G1 stands.
- **G2** Quest 5 page: contains `"Jitters' Growling Gut"`, `20`, `10`,
  `"Speak with Chef Grual."`, `"Jitters"` as a link to `/npcs/288`,
  `"Chef Grual"` as a link to `/npcs/272`, links to `/quests/93` and
  `/quests/163`; rewards section shows `not available` and the exact
  `rewards_not_in_export` reason; zone shows the raw ID 10 and the
  `zone_name_not_resolved` sentence; no coordinate pair (e.g. `18.38`,
  `56.37`) and no map/img/canvas element appears.
- **G3** Quest 6 page: linked items link to `/items/60`, `/items/3070`,
  `/items/6076` and display the untyped caveat; the section heading is not
  "Rewards". Quest 2 page links the start item `/items/16305`.
- **G4** Quest 247 page: `not available` + the exact `objective_text_missing`
  reason; badge/state reflects `partial`. Quest 9321 page shows zone
  unavailable with `zone_id_missing`.
- **G5** Quest 614 page: giver and finisher sections show `not available`
  with the exact `giver_not_recorded` and `finisher_not_recorded` reasons.
- **G6** Quest 1 page: `partial` state, world fields `not available` with
  the exact `world_row_missing` reason, and states the ID exists in
  `QuestV2`. NPC 23909 / object 423052 pages: client name shown, world
  fields `not available` with `world_row_missing`.
- **G7** NPC 15672 and object 3265 pages contain `empty — present, no text`
  for the name and do not render the name as `not available`; object 38 page
  contains the neutral no-quests-recorded line, not `not available`.
- **G8** NPC 19 page shows `Zone not recorded (ID 0)` and spawns
  `not available` + `spawns_missing` reason. NPC 3 page (world-only) shows
  the `client_row_missing` note for client name.
- **G9** NPC 7559 and object 165558 pages show both layer names (including
  the trailing space for object 165558) and the `name_conflict` sentence; no
  layer name is dropped.
- **G10** `/search?q=Jitters` HTML contains links `/items/2560`,
  `/quests/5`, `/quests/240`, `/npcs/288` and kind labels; `/search?q=Old+Lion+Statue`
  HTML contains `/objects/31`; the search form/help copy mentions quests,
  NPCs, and objects and does not say quests are not searchable. `/` home
  copy likewise.
- **G11** Structure/CSS: every `font-size` in the rendered CSS is ≥ 11px and
  word-bearing labels ≥ 12px; pointer targets have min height ≥ 24px;
  heading levels start at `<h1>` and do not skip; at 390px viewport
  `document.scrollingElement.scrollWidth <= 390`; no zero-offset chromatic
  glow shadows (`box-shadow` with 0 0 and a colored blur is absent); focus
  styles use outline/border. *Clarified 2026-12-22 (after amy found violations): word-bearing
  labels incl. `a.t` "JSON", `button.mpill` "SEARCH", `button.mode-pill`, search kind/count labels
  must be ≥ 12px; `/search` needs a level-1 heading; long headings/tokens wrap
  (`overflow-wrap`) so `scrollWidth <= 390` holds for the longest record names.*
- **G12** Following the links from `/search?q=Jitters` to `/quests/5`,
  `/npcs/288`, `/items/2560`, and from `/search?q=Old+Lion+Statue` to
  `/objects/31` all return 200.

### H. OpenAPI, tests, scope hygiene

- **H1** `toolkit/openapi.yaml` paths are exactly the existing five plus the
  three new ones (8 total); each new detail path documents responses
  `{200, 400, 404, 503}`; schemas resolve and validate real/synthetic
  responses (`QuestRecord`, `NpcRecord`, `ObjectRecord`); `SearchHit.kind`
  enum includes `item, spell, quest, npc, object`; `Provenance` documents
  optional `reason_code`/`reason`; `RecordBase`/world block documents the new
  `world` object; `test_openapi_contract.py` updated (surface set, error
  codes, schema validation) and passes.
- **H2** Full test suite passes with no skips (same `.venv` extras used by
  the spike); new tests cover: synthetic world fixture import→serve,
  per-kind field/provenance/missing states, client-only partials, name
  conflicts, search tiering/cap/fair-share/total, HTML disclosure/pin/
  empty-vs-missing, and data-boundary (no sqlite in repo; world read path
  explicit).
- **H3** The implementation commit does not touch `toolkit/notthott/ask.py`
  or `toolkit/validation/*`; it commits no `sketches/` files and no data
  files; only intended source/test/OpenAPI files are in the commit.
- **H4** No map, no route planner, no annotations, no bulk export, no new
  write endpoint, no correction UI change; the world SQLite is never written
  (opened read-only).
- **H5** Values equal the raw spike DB (no corrections applied): e.g. quest
  45 objective text, quest 247 null objectives, object 31 links, and the
  counts in A5.

---

## 10. Non-goals (explicit)

- No map, no coordinate rendering, no route planner, no spawn markers.
- No annotations, comments, or user-contributed data.
- No bulk export, no download path, no paging beyond the existing 20-row
  search cap; no `corrections` change to world values.
- No QuestieDB corrections application (raw `data/Forever` spike tables
  only), no zone-name resolution, no typed reward split (`questRewards` vs
  `relatedQuests` vs `startQuest`), no structured objectives (`objectives`
  array), no reputation rewards, no `sourceItemId` — all follow-up import
  work.
- No new data files in git; the world SQLite stays outside the repo.
- No ask-engine/omnibar changes (`ask.py` untouched; quest ask entity is a
  later card).
- No changes to item/spell detail semantics, search limits/validation, or
  the corrections flow (other than the shared search-total/doc updates
  required to include the new kinds).

## 11. Open decisions (owner)

1. **Zone resolution:** v1 shows raw zone IDs. Client `AreaTable` resolves
   3,260/3,260 positive quest zone IDs and `QuestSort` resolves 983/983
   negative IDs; do we want a v1.1 card to display names (with the client
   layer label), or keep raw IDs until the world layer has its own zone
   names?
2. **Typed reward import:** do we want a follow-up import card that reads
   the raw QuestieDB item fields separately (`questRewards`, `relatedQuests`,
   `startQuest`) and the raw quest `objectives` / `reputationReward`
   fields, so the Rewards and Objectives sections can be populated instead
   of "not available"? (This also requires a re-import and a new spike DB.)
3. **QuestieDB corrections:** applying `src/corrections/Forever` is the
   known follow-up from the spike; confirm it stays a separate card and that
   v1 ships raw tables with the visible gaps.
4. **Name-conflict display:** v1 shows both names and flags the conflict
   (NPC 7559, object 165558). Confirm this is preferred over a single
   preferred name with a subtle marker.

## 12. Smallest first slice (one card proof)

One card can deliver a vertical proof on quests alone: add `--world-db` +
the shared world-record loader/provenance builder, implement
`/api/v1/quests/{id}` + `/quests/{id}` for quests 5, 45, 247, 9321, 1 and
unknown-ID handling, with the pin note and `Where this came from` disclosure,
plus synthetic-fixture tests and OpenAPI for that one path. That proves the
world-layer read, build-pin honesty, missing/empty states (including the 592
objective-null rule), and client-only partials. NPC/object detail pages,
search-kind extension, and the remaining HTML polish follow as the next cards
on the same loader.
