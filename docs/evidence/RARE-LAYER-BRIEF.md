# RARE-LAYER-BRIEF — rare-creature layer on zone maps + NPC records

**Date:** 2026-12-23 (owner feedback 2026-12-23, GAP-YELLOW-3 from QA-GAP-SWEEP-01 `t_bdbfb12e`)
**Task:** `t_9509bada` · **Owner:** fry · **Type:** docs-only brief (no cards, no code, no assets, no data changes)
**Build pinned:** `wowf` 1.60.1.71542 (enUS), build key `8974db196b2e67b4609f41ce1a88f552`
**Export:** `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`, 156,950,528 B, sha256 `102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42`
**Install:** `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft` (1.60.1.71542, same build key; `_forever_/Cache/ADB/enUS/DBCache.bin`, 11,194,886 B, sha256 `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`)
**Live:** `https://notthott.weedlun.me` (71542; live product is 71619 — see `build-pin-2026-12-23.json`, status `DRIFT`, one build behind)
**Status:** scoping brief. Data measured; no implementation. This file is the only document written.
**Estimate:** ~1–2 person-days for Slice 1; ~2–3 for Slice 2; ~1–2 for Slice 3; ~2–3 for Slice 4 only if the owner overrides the recommendation (Slice 1 first).

---

## 1. Verdict

The owner's "who is this rare" is a dead end for a concrete, measured reason: **no layer the site reads carries a rare designation for the NPC roster.**

- The pinned 71542 export has **190 `Creature` rows** and **190 `CreatureDifficulty` rows**. **0 of the 414** ForeverDB rare-NPC IDs resolve to `Creature`. `Creature` is not the NPC roster: its 190 rows are pets, familiars, player models, dummies, props and the like (IDs 2,671–276,331; every `Classification` is 0). Only **86 of 10,119** Questie NPC IDs (0.85%) have any client `Creature` row at all.
- The world layers have no rare column: `world:questie.npcs` (10,119 rows; id/name/zone/spawns/level), `world:polestar.npc` (15,310; rank is the only candidate signal), `world:eglink.creature_details` (6,398; `flags_json` is not a rare enum).
- The only observed rare designation is ForeverDB's **`rarenpc`** table: **414 creature IDs**, commit `c739c0ab`, in the public `forever.json` artifact. It is a **community annotation**, not client data. It aligns exactly with Polestar `npc.rank` (414/414, `r == rank`, 0 mismatches); Polestar has **506 rank 2/4** rows, of which **414 are curated** and **92 are not**.
- **No "client lacks a rare field" claim is made in this brief.** The export census is a hypothesis about the client, not proof (PLAN.md §19). Turning it into a client-capability ledger row requires the install-wide check listed in §2.4 and §8.8. Until then the verdict is `export-only — unverified at install scope`.

**Recommendation:** build a pinned **community annotation layer** (`rarenpc`, 414) into the served/oracle data, label it `community:foreverdb` with commit/build, and add (a) a `rare` pin layer on `/zones/{id}` and (b) a positive-only badge/details row on `/npcs/{id}`. Keep the ask engine **search-only in v1**; defer a `npc.rare` intent to a gated slice with eval rows. The site should not offer `rare mobs in Elwynn` as a working Ask example until Slice 1 exists.

**Slices, in order:** 1 data annotation (headless, no UI) → 2 `rare` pin layer on `/zones/{id}` → 3 badge/details row on `/npcs/{id}` → 4 Ask engine (recommend deferred; owner decides). **Smallest first slice: Slice 1 alone** — one card, no UI, proves the data and denominators before any map or badge work.

**What would change this verdict:** an install-wide check that finds a client rarity field (then use client-first, client oracle, and re-label); a re-pin to 1.60.1.71619 that moves the 414/374/393 counts (re-measure, do not carry the numbers); or an owner ruling to wait for a client field instead of adopting the community annotation.

---

## 2. What exists today (measured 2026-12-23)

### 2.1 Site state (live `:443`/public, build 71542)

| Surface | Measured | Consequence |
|---|---|---|
| `/zones/44` Redridge Mountains | 200. Layers: quest givers **15**, quest enders **14**, flight masters **1**, dungeon entrances **0**, innkeepers/vendors **5**, named POIs **0**. **0 occurrences of "rare"**. Page says "5 of 20 distinct quest givers have no spawn points keyed to zone 44 (not drawn)" and "5 of 19 distinct quest enders…" | The map has 6 layers; `rare` is absent. Existing pins are `world:questie 5a68449a (target 1.60.1.69893)`, client `TaxiNodes`, `annot:cjber`, `world:eglink 36695d33`. |
| `/zones/12` Elwynn Forest | 200. Layers: givers **17**, enders **16**, flight **1**, dungeon **0**, services **4**, POIs **0**. **0 "rare"**. | This is the QA example zone. It already has 5 rarenpc (below) that the map does not show. |
| `/npcs/1` | 200. Name "Waypoint (Only GM can see it)"; **"Client export name not available — Not present in this client export's Creature table"**; level 1; zone not recorded (ID 0); spawns not available. **0 "rare"**. | The record already explains a client `Creature` miss; it has no rare concept at all. |
| `/npcs/61` Thuros Lightfingers | 200. Level 11, Elwynn Forest (ID 12), **8 spawn points / 8 pins**, client export name not available. **0 "rare"**. | ID 61 is a `rarenpc` member (ForeverDB rank 4). The page looks ordinary; that is the gap. |
| `/ask?q=rare mobs in Elwynn` | 200. "No item or spell matched … **reason `item_not_found`**". No suggestion. The page itself offers "rare mobs in Elwynn" as an example query. | The example dead-ends. Ask dispatch order is route → chain → locate → world cues → area → spell/item; this query has no type keyword or zone cue, so it falls through to `_item_answer` (`toolkit/notthott/ask.py:3652-3690`). |
| `/search?q=rare mobs in Elwynn` | 200. "No matches. Check spelling. Try fewer letters…"; 0 rows; no rare facet. | Search is entity retrieval, not an intent parser; it cannot answer a rare-creature question without a rare field/filter. |
| `/zones` | 200. 1,421 zones, 50 per page; zone pages are broadly reachable. | A rare layer can ship per zone page without a new navigation surface. |

The site's NPC record already has a provenance drawer with `layer / build / status` per field (e.g. `name oracle:npcs.name · world:questie · 1.60.1.69893 · available`, `client_name client:Creature.Name_lang · client · 1.60.1.71542 · not_available`). There is no rare field, no source, and no honest "not recorded" state for rarity.

### 2.2 Data: the pinned 71542 export (candidate fields, measured)

The export has **1,165 tables**. The candidate tables and the measured facts:

| Candidate | Table | Measured | Verdict |
|---|---|---|---|
| Creature template | `Creature` | **190 rows**; IDs 2,671–276,331; 20 columns; **all `Classification` = 0**; `CreatureType` 12×137, 7×24, 1×15, 0×8, 10×5, 8×1; **0/414** rarenpc IDs | Names/display/family data for a small non-NPC set, not the NPC roster. No rare column. |
| Creature difficulty | `CreatureDifficulty` | **190 rows**, 1:1 with `Creature` via `CreatureID` (190/190); `Flags_0` has 14 distinct values; `Flags_1` 2 nonzero, `Flags_2` 12, `Flags_3` 150, `Flags_4` **190**, `Flags_6` 1, `Flags_7` 10; `ContentTuningID` nonzero 6; no rank/rare column | The flag columns are not a clean rarity enum; `Flags_4` is constant, `Flags_3` covers 150/190, and the 14 `Flags_0` values are mixed. Not usable as a rare flag without a documented bit meaning. |
| Creature labels | `CreatureLabel` | **1,725 rows**; **1,619 distinct** `CreatureDifficultyID`; **only 6 rows resolve** to `CreatureDifficulty` | Broken/partial join; cannot designate rarity for the 190, let alone the roster. |
| Creature display | `CreatureDisplayInfo` | **14,238 rows**; `Flags` 0 for 14,049, 2 for 105, 8 for 49, 1 for 15, other small counts | Display flags, not rarity. |
| Creature display links | `CreatureXDisplayInfo` | **287 rows**; 259 distinct `CreatureID`; **199 resolve** to `Creature`; all 287 resolve to `CreatureDisplayInfo` | Some links point at IDs outside the 190; a display/creation gap, not a rarity source. |
| Taxonomy | `CreatureFamily` / `CreatureType` | 27 / 13 rows | Taxonomy, not rarity. |
| World NPCs | `world:questie.npcs` | **10,119 rows** (id, name, zone, spawns JSON, level); 7,958 with non-empty spawns; no rarity column | No rare field. |
| World NPCs + rank | `world:polestar.npc` | **15,310 rows**; rank distribution: null 3,274, 0 8,152, 1 3,158, **2 187**, 3 220, **4 319**; rank 2/4 = **506** | Candidate rank signal. `rarenpc` is a 414-ID curated subset; 92 rank 2/4 are not curated. |
| World creature details | `world:eglink.creature_details` | **6,398 rows**; `flags_json` dominant `[134217728,0,0]` (4,777), `[0,0,0]` (544), `[134217729,0,0]` (422), … | Not a rare enum; the dominant value is a generic flag. |
| Community annotation | ForeverDB `rarenpc` (in `forever.json`, commit `c739c0ab`) | **414 IDs**; `r` ∈ {2 (129), 4 (285)}; `lv`, `z` (47 map keys), `i` | The only observed rare designation. |
| Community annotation | ForeverDB `rare` (same artifact) | **5 entries**; map-coordinate `at`, optional `gap`, `n` | Not NPCs; out of scope for a creature layer. |

**Join / denominator table (read-only, sha-pinned export + the pinned artifact):**

| Join | Result |
|---|---|
| `rarenpc` → `world:polestar.npc` | **414 / 414**; `r == rank` in **414 / 414** (0 mismatches) |
| `rarenpc` → `world:questie.npcs` | **374 / 414**; with non-empty Questie spawns **344 / 414**; in Questie but no spawns **30**; not in Questie **40** |
| `rarenpc` → `world:polestar.spawn` | **366 / 414** distinct IDs with spawn rows |
| `rarenpc` with a spawn row in Questie **or** Polestar | **393 / 414 (94.9%)**; no spawn rows anywhere **21 / 414 (5.1%)** |
| `rarenpc` → oracle `npcs` | **414 / 414**; non-zero zone **341**; zone 0/None **73** |
| `rarenpc` → client export `Creature` | **0 / 414** |
| `rarenpc` in zone 12 (Elwynn) | **5** — IDs 61, 79, 99, 100, 472 |
| `rarenpc` in zone 44 (Redridge) | **8** |
| `rarenpc` in zone 17 / 331 | **25 / 11** |
| Oracle NPCs by zone | zone 12: **181** NPCs, **5** rarenpc (2.76%); zone 44: **118**, **8** (6.78%); zone 17: **320**, **25** (7.81%); zone 331: **232**, **11** (4.74%) |
| Polestar rank 2/4 vs `rarenpc` | 506 rank 2/4; 414 curated; **92 rank 2/4 not in `rarenpc`** (e.g. IDs 3735, 3736, 4066, 5789–5797) |
| Rare as a share of the NPC roster | 414 / oracle 15,829 = **2.62%**; 414 / Polestar 15,310 = **2.70%**; 414 / Questie 10,119 = **4.09%** |

**Denominators before any coverage quote:** the 414 is a *curated annotation*, not a complete rarity census. Polestar has 506 rank 2/4 and 92 are not in the list; 21 rarenpc have no spawn rows; 73 have no non-zero zone. Do not write "x% of NPCs are rare" from these numbers without saying "listed in the ForeverDB 414". Do not write "0% of NPCs are rare" from the client export: the client `Creature` table is 190 non-NPC rows and is not the roster.

### 2.3 Why the client export cannot supply it — and what it cannot prove

`/npcs/1` already says the client `Creature` table is not the roster: its name is "not available — Not present in this client export's Creature table". Measured: **86 / 10,119** Questie NPC IDs (0.85%) join to a `Creature` row; **0 / 414** rarenpc IDs do. The 190 `Creature` rows are pets/familiars/player models/dummies/props (`Mechanical Squirrel`, `Tux`, `Mocha`, `RTC Player Dummy`, `[DNT] Template Creature`, …). The export's `CreatureLabel` join is broken (1,725 rows, 6 resolve), and `CreatureDifficulty` has no clean rare bit.

**This is an export census, not a client-capability proof.** Per PLAN.md §19, a census of the 1,165-table export is a hypothesis about the installed build. The export is 1,161/1,161 DB2s per `CLIENT-DISCOVERY-2.md` §6/§7, so the 190 rows are not an obvious missing table — but "not an obvious missing table" is not "the client has no rare field". The install has CASC data (48 GB under `Data/`, `indices/`) and a DBCache, but this run did not extract/inspect the installed DB2s. No `client-cannot` verdict is recorded here, and none may be written until the ledger row exists.

### 2.4 Installed build / PLAN §19 status

- Installed build: 1.60.1.71542, build key `8974db196b2e67b4609f41ce1a88f552` (same as the export/site). `_build.info` matches. DBCache present: 11,194,886 B, sha `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`.
- `build-pin-2026-12-23.json` labels the pinned export **"base (no hotfix DBCache replay recorded for this file)"**; the live banner reports "hotfix state applied" with the same DBCache sha; the live product is 71619 (`DRIFT`, one build behind). This brief uses the sha-pinned export and **does not use hotfix deltas**; any re-derivation must record the DBCache state and re-measure.
- The `WoWDBDefs` repo is multi-build (5.0.1.15589, 4.4.x, 3.4.x, 2.5.x, 1.15.x) and **not pinned to 71542**; it cannot settle the 71542 schema alone.
- **Install-wide check required before any "client cannot" claim** (not run here): (a) CASC/DB2 file listing from the installed 1.60.1.71542 with DBCache `5408a3ff…`; (b) DBDefs/schema for `Creature` / `CreatureDifficulty` at that exact build; (c) client Lua/XML where relevant; (d) community-tool cross-check (wow.tools / wago.tools / wowdev.wiki / CascLib) if it reads the datum; (e) a `CLIENT-DISCOVERY-2.md` ledger row: field → verdict → evidence (table.column, counts) → checked surface → build pin → date. Until then: `export-only, unverified at install scope`.

### 2.5 Ask/search today

Ask has 5 live intents (`item.fact`, `spell.fact`, `compare.items`, `compare.spells`, `rank.items`) plus the `area` / `route` / `chain` / `locate` views; the eval suite spans `ask-eval-02..06` with **167 rows** (93 / 9 / 14 / 31 / 20 measured today). The dispatch in `ask.py:3652-3690` preempts route, chain, locate, world cues, area, then spell/item. `rare mobs in Elwynn` has no type keyword and no zone cue, so it reaches `_item_answer` and returns `item_not_found`. The UI nevertheless offers the string as an example — a dead-end suggestion. Search has no rare facet and returns 0 rows with "No matches".

---

## 3. Design decisions settled by this brief

1. **Source:** ForeverDB `rarenpc` (414 IDs, commit `c739c0ab`) as a **community annotation layer**, cross-checked against Polestar `npc.rank` (414/414). It is not a client field and not a complete rarity census.
2. **Label:** positive-only. A "Rare" chip/badge appears **only** for an ID in the 414. Absence from the 414 is `not_listed`, not `not rare`; it is shown, if at all, in the provenance drawer with the caveat that the list is curated and not exhaustive (92 rank 2/4 not curated).
3. **Data model:** a `rare_npc` annotation table (`id, source, source_commit, target_build, label, retrieved_at, r, lv_json, z_json, evidence_json`) plus oracle fields `rare_status` (`listed` / `not_listed` / `unknown`), `rare_src`, `rare_build`. Community fills a first-party gap; no client field exists; it never overrides a client value (there is none).
4. **Map:** add a `rares` layer to `LAYER_DEFS` (`toolkit/notthott/zone_map.py:41-49`), pins from the existing spawn data (Questie first, Polestar fallback), 393/414 with any spawn row, 21 listed-with-no-spawn-data in an appendix; explicit zero and unavailable states.
5. **Record:** add `rare_status` / `rare_src` / `rare_build` to `_npc_object` (`toolkit/notthott/schema.py:990`, `npc()` at `:1234`), a "Rare status" details row, and a chip only when `listed`. `/npcs/61` gets the chip; `/npcs/1` does not and keeps its existing no-data rows.
6. **Ask:** search-only in v1; a `rare` filter/slot on search (NPC kind + zone + rare) with a count and zero-state; no new Ask intent until Slice 1 is built and tested. If the owner overrides, add `npc.rare` with the eval rows in §7.3 and source labels.
7. **Build pin:** 71542 for this brief; 71619 is a separate re-pin measurement, not a silent reuse.
8. **Docs only:** this file is the only document written; no other doc, code, config, test, asset or data file is edited. No push.

---

## 4. Slice 1 — data annotation layer (headless, no UI)

**Goal:** a durable, pinned, build-once annotation of the 414 `rarenpc` IDs with full provenance, wired into the oracle/served store, with **no UI change**.

**Implementation shape:**
- New build script (e.g. `toolkit/notthott/build_rare_annotation.py`) that reads the pinned ForeverDB artifact/commit `c739c0ab` (or a pinned, reviewed `rarenpc` extract), validates the 414 IDs, joins them to the world/oracle layers, and writes a derived `rare_npc` table plus the oracle fields. The repo carries manifest metadata (IDs/counts/hashes/pin), not the 103 MB raw JSON and not Blizzard data. The ForeverDB data is GPL-3.0; carry `LICENSE-DATA.txt`/attribution per `docs/evidence/DEEP-SPIKE-FOREVERDB-ADDON.md` §110-142.
- Build-once per pin (SERVED-DATA-BRIEF §4.1): rebuild on pin or selector-set change; a rebuild on an unchanged pin reports equal counts and writes nothing new. Record `build`, `source_commit`, `source_sha256`, `retrieved_at`, tool/version, counts, and the denominator table in the manifest.
- The oracle synthesis gains `rare_status` / `rare_src` / `rare_build` using the existing `*_src` pattern; precedence: community annotation fills a first-party gap; no client field exists; no override.
- Tests: row counts, every join in the table below, the 0/414 client join, the 5/8 zone counts, the 21/73 no-spawn/no-zone counts, idempotence, and a dry-run that prints the denominator table before writing.

**Acceptance criteria (Slice 1):**
1. `rare_npc` has exactly **414** unique IDs; `source = community:foreverdb`; `source_commit = c739c0ab…`; `target_build = 1.60.1.71542`; every row has `retrieved_at` and evidence JSON.
2. Join assertions: **414/414** Polestar; **374/414** Questie; **344/414** with Questie spawns; **366/414** with Polestar spawn rows; **393/414** with either; **21/414** with none; **0/414** in client `Creature`; **341/414** with a non-zero oracle zone; **5** in zone 12; **8** in zone 44.
3. Oracle exposes `rare_status` for all **15,829** NPCs: 414 `listed`, 15,415 `not_listed` (with the caveat that `not_listed` is not `not rare`); `rare_src` and `rare_build` present on every row.
4. A dry-run prints the denominator table and exits nonzero on any count drift; a mismatch never writes a partial table.
5. Rebuild on the unchanged pin is a no-op (counts equal, no new rows); rebuild on 71619 re-measures and records drift rather than silently reusing.
6. No client data/asset bytes in git; no other DB/doc/test/config edits; `/zones/44`, `/zones/12`, `/npcs/1`, `/npcs/61` remain functionally unchanged (no rare strings) at the end of Slice 1.
7. The 92 Polestar rank 2/4 IDs not curated are **not** added; they are recorded as an open decision, not silently folded in.

**Out of scope for Slice 1:** map layer, badge, Ask, the 92 review, client-field proof, other builds, item/spell/pet/mount/object rarity.

---

## 5. Slice 2 — `rare` pin layer on `/zones/{id}`

**Goal:** add a "Rare" layer to the zone map and pin table alongside givers/enders/flight/dungeon/services/pois, with per-pin provenance and honest no-data states.

**Implementation shape:**
- Add `("rares", "Rare (ForeverDB)")` to `LAYER_DEFS` (`toolkit/notthott/zone_map.py:41-49`), a letter/style distinct from the existing shapes (`toolkit/notthott/zone_map.py:51-63`), and wire it into the layer add/order/focus paths (`:614-620`, `:697`, `:738`).
- Pins: for each zone, the intersection of `rarenpc` with a non-zero oracle zone (341/414) and existing spawn rows (393/414 union). Prefer `world:questie` spawns (344/414) for consistency with the existing giver/ender/service layers; use Polestar spawn rows (366/414) as a labelled fallback; never invent a coordinate. The 21 with no spawn rows appear in the layer's appendix as "listed rare, no spawn points in the world layer", not as pins and not as zero.
- Per-pin tooltip/name: name, "rare (ForeverDB rarenpc, commit c739c0ab; annotation, not client data)", spawn count, zone %, precision, source/build. Layer chip: "Rare (n)" with the drawn/listed/no-spawn breakdown.
- No-JS: the existing SSR pin table gains a rare section with the same fields; the layer chip and counts render server-side. `?focus=` deep links follow the existing per-layer pattern.
- Zero/unavailable states: zone with 0 listed → "0 rare NPCs listed in the ForeverDB 414 for this zone; this is a count of the annotation, not a claim that no rare NPCs exist"; annotation not built/build drift → "Rare status unavailable — annotation layer not built for this build"; never "no rares" as a world claim.

**Acceptance criteria (Slice 2):**
1. `/zones/12` shows a Rare layer with **5 pins** (IDs 61, 79, 99, 100, 472), each with the ForeverDB source/commit and spawn counts; the layer chip says 5 listed / 5 drawn / 0 no-spawn.
2. `/zones/44` shows its measured count (8 listed; the drawn/no-spawn split from the build) and does not show a pin for an ID outside the 414.
3. A zero-listed zone (e.g. 1637, 218 oracle NPCs, 0 rarenpc) shows 0 with the annotation-count caveat; a build-drift state shows "unavailable", not zero.
4. The 21 no-spawn IDs appear in the no-JS/appendix with "listed, no spawn points"; they are not dropped silently.
5. Layer counts equal the Slice 1 manifest counts; every pin has a source/build; no rare label on a non-listed NPC; no new map art or existing-layer changes.
6. No-JS table complete; keyboard/focus and `?focus=` behave as the existing layers; impeccable 0 findings at 1440×900 and 390×844; detector baseline diff clean; a QA persona task "show me the rares in Elwynn on the zone map" passes in ≤2 interactions.

**Out of scope for Slice 2:** new map art, changing existing layers, rare items/spells, other builds, bulk map regeneration.

---

## 6. Slice 3 — record affordance on `/npcs/{id}`

**Goal:** a positive-only rare badge/label and a details/provenance row for listed NPCs, without a negative "not rare" claim.

**Implementation shape:**
- `_npc_object` (`toolkit/notthott/schema.py:990`; `npc()` at `:1234`) gains `rare_status` (`listed` / `not_listed` / `unknown`), `rare_src`, `rare_build`, and an `evidence` reference. The details table gains a "Rare status" row; the name area gains a "Rare" chip only when `listed`.
- `/npcs/61`: chip "Rare" + source line "ForeverDB rarenpc, commit c739c0ab (annotation, not client data)"; details row with the same. `/npcs/1`: no chip; existing "not available" rows unchanged; the drawer may say "not listed in the ForeverDB 414 — absence is not a non-rare verdict".
- API `/api/v1/npcs/{id}` exposes the same fields; page/API parity; no new write endpoint. Build drift/stale → "rare status unavailable (source build/commit mismatch)", never a stale badge.

**Acceptance criteria (Slice 3):**
1. `/npcs/61` 200 with a Rare chip and a source/commit line; the details row says "listed — ForeverDB rarenpc (c739c0ab), annotation, not client data".
2. All 414 listed IDs render the chip; a sampled non-listed NPC (e.g. an NPC in zero-listed zone 1637) renders no chip; `/npcs/1` renders no chip and keeps its existing no-data states.
3. `not_listed` is never rendered as "not rare"; the only absence copy is the drawer caveat.
4. API and page agree on `rare_status`/source/build; 414/414 listed, 15,415/15,829 not_listed (or `unknown` where the layer is unavailable); no stale badge after a rebuild/drift.
5. Detector 0 findings at 1440/390; no-JS details table; keyboard/screen-reader label; no layout shift; QA task "is this NPC rare?" passes with the source line.

**Out of scope for Slice 3:** negative badges, a "rare probability"/score, the 92 review, other builds, item/spell/pet/mount/object rarity.

---

## 7. Slice 4 — ask engine: recommendation (owner decides)

### 7.1 Recommendation: stay search-only in v1

Do **not** add a `rare` Ask intent in the same slice as the data build. Instead:
- Add a **search-only `rare` filter/slot** (`/search?q=<zone>&rare=1` or an NPC "Rare" facet) backed by the same annotation, with a count and a measured zero state. This fixes the dead end without changing Ask's deterministic answer contract.
- Change the omnibar example "rare mobs in Elwynn" to route to the search/zone rare view (or stop offering it) until Slice 1 exists. A suggestion that currently returns `item_not_found` is worse than no suggestion.
- Keep `/ask` answer-only for item/spell facts and the existing views; a rare answer from a community annotation would need its own source-labelled list contract and eval rows, and should not ship before the table is built and tested.

**Why:** Ask is deterministic and its answers must trace to a source row. The only rare source is a community annotation, not the client export; a new intent is a separate contract (list/view, source labels, eval rows, cap) and should not ride with the data build. Search is entity retrieval and can expose the annotation as a facet without pretending to be an answer engine.

### 7.2 If the owner overrides: `npc.rare` intent design

- Dispatch after the area resolver and before the item fallback (`ask.py:3652-3690`), reusing the area zone resolution; parse "rare mobs/creatures/npcs in <zone>" and optional level. No type keyword → still a rare-intent candidate when "rare" is present and a zone resolves; no zone → clarify.
- Response: capped list (max 20) of NPC IDs/names/zone/spawn counts/source/commit, with a `view`-style payload and the existing provenance fields; a zero state for a real zone with 0 listed; `not_found` for an unknown zone; `clarify` for no zone/out-of-range level. No "not rare" inference; no client-rarity claim.
- Eval rows (add to `ask-eval-06.csv` or a new `ask-eval-07.csv`; never loosen existing 167):
  1. `rare mobs in Elwynn` → `npc.rare`, zone 12, 5 IDs (61, 79, 99, 100, 472), source `community:foreverdb` + commit.
  2. `rare mobs in Redridge Mountains` → zone 44, 8 listed (drawn/no-spawn split per Slice 1).
  3. `rare mobs in <zero-listed zone, e.g. 1637>` → 0, status `answered` with a measured zero state (not an error).
  4. `rare mobs in Atlantis` → `not_found`, `area_zone_not_found` (no guessed zone).
  5. `rare mobs` (no zone) → `clarify` (zone required).
  6. `rare mobs in Elwynn at level 99` → `clarify` (level out of range) unless the owner rules that level is ignored for the curated list.
- The eval must assert the source/commit in the answer and the cap; a list answer is not a single-record fact and must not reuse the item-fact response shape.

### 7.3 Search-only filter acceptance (the recommended v1)
1. `/search?q=elwynn&rare=1` returns the 5 zone-12 rarenpc with a "Rare" facet/count; `/search?q=<zero zone>&rare=1` returns 0 with the annotation-count caveat.
2. The filter is a facet, not an intent; no raw full-text noise; the omnibar suggestion either routes to the filtered search/zone page or is removed.
3. Existing 167 eval rows unchanged; no loosening.

**Out of scope for Slice 4:** a chatbot/freeform answer, an LLM, a new search index, changes to the 167 expectations, other builds.

---

## 8. Must-include rules (binding on the implementation card)

### 8.1 Don't-edit list — all other docs
Only `docs/evidence/RARE-LAYER-BRIEF.md` is written by this card. **Every other file is read-only**, including but not limited to all 89 other root `.md` docs (complete list in Appendix A), `design/README.md`, `references/*`, `toolkit/**`, `toolkit/openapi.yaml`, tests, configs, `.github/**`, and every dated evidence record (`QA-UX-ROUND-*.md`, `VALIDATION-RUN-*.md`, `scorecard-run*.md`, `BOARD-HYGIENE-*.md`, `OWNER-RISK-*.md`, `BUILD-REPIN-*.md`). Corrections go to `POST /corrections` (form-encoded, appended to `corrections.jsonl`) or to a **new dated** record — never an edit to a historical report. If a verdict changes, write a new dated record; do not rewrite the old one. Key docs this brief reads but does not edit: `PLAN.md` §19 (`PLAN.md:425-447`), `FEATURES.md` §4/§5B (`FEATURES.md:128,337,394`), `docs/evidence/SERVED-DATA-BRIEF.md` (`:74,138,209`), `CLIENT-DISCOVERY-2.md` (1,161/1,161; no rare row), `docs/evidence/QA-GAP-SWEEP-01.md` (`:107-109`), `docs/evidence/MODEL-VIEWER-BRIEF.md` (style precedent), `docs/evidence/DEEP-SPIKE-FOREVERDB-ADDON.md` (`:110-142` license map).

### 8.2 Counts-only / no bulk world text
No bulk world-layer text values (NPC/quest/zone names, descriptions) are quoted in this brief, code, tests, fixtures or the coverage page. Records are identified by ID and role; the only names shown are the site-displayed examples needed to make the brief checkable (Thuros Lightfingers/61, Narg/79, Morgaine/99, Gruff/100, Fedfennel/472, and the 92-ID examples as IDs). Every number is a count, a schema fact, or a structural fact from the pinned sources.

### 8.3 No client data/asset bytes in git
No Blizzard data, no DBC/MPQ/CASC extracts, no model/icon assets, no world-layer text dumps in this brief or its commits. The repo gets manifest metadata (IDs, counts, hashes, pins) and, at most, a derived 414-row annotation table if the owner approves its licensing; the raw ForeverDB artifact stays outside the repo. `git ls-files` must contain no `.sqlite/.db/.json` data dump from the export and no model/icon artifacts.

### 8.4 Measure first / denominators
The coverage number is invalid until the `rarenpc` joins and the oracle denominator are run against the pinned artifact/export and printed. Re-run on any new build/pin/artifact before quoting a new number. The §2.2 table is the baseline; a re-pin to 71619 requires a re-measure, not a carried number.

### 8.5 No cards, docs only
This card creates no kanban cards and ships no code. Implementation cards owned by the next profile own the build script, table/schema, server changes, tests, and manifest writes; this brief only scopes them.

### 8.6 Provenance-first labels
Every displayed rare value carries `layer / source / commit / build / status`: e.g. "Rare — ForeverDB rarenpc, commit c739c0ab, annotation (not client data), build 1.60.1.71542". Map pins, NPC chips, API fields and search facets use the same label shape. `empty` (blank string in the row) and `missing` (no row/absent from the export) render differently; "not listed" is not "not rare".

### 8.7 Honest no-data states
The brief requires five states, never a silent default: `listed`, `not_listed` (curated list, not exhaustive), `unknown` (layer not built/drift), `no_spawn_data` (listed but no spawn rows), and `build_drift`/`stale` (source build/commit mismatch). Each has copy and a link/provenance. No empty canvas/empty badge/blank chip; no "no rares" as a world claim.

### 8.8 No client-cannot claim without install-wide evidence
No card/brief/QA may assert "the client lacks a rare field" without the §2.4 install-wide check and a `CLIENT-DISCOVERY-2.md` ledger row (field → verdict → evidence → checked surface → build pin → date). Export-only verdicts stay marked "unverified at install scope". If a community tool reads the datum from client files, the claim is not settled — check it first.

### 8.9 No negative/exhaustive claims
No "not rare" badge, no "these are all the rares", no claim that the 414 list is complete (92 Polestar rank 2/4 are not curated). The annotation is a curated list of 414; absence is `not_listed`, not a negative verdict.

### 8.10 Ask eval rule
Every Ask change adds eval rows first; never loosen existing expectations. The 167 rows in `ask-eval-02..06` are the baseline; a `npc.rare` addition gets new rows with the source/commit asserted and the list cap; a search-only filter is not an Ask eval change but needs its own search assertions.

### 8.11 Licensing/attribution
ForeverDB merged data is GPL-3.0 (`LICENSE-DATA.txt`; `docs/evidence/DEEP-SPIKE-FOREVERDB-ADDON.md:110-142`); the repo's obligation map requires attribution and share-alike for derived databases, and client data is not relicensed. Serving the annotation in the site must follow that map; public-launch/legal sign-off is an owner decision (§10.6), not something this brief grants. No Blizzard data/asset relicensing.

---

## 9. Explicitly NOT in scope

- **Client-side rarity proof / install-wide DB2 extraction** (not run here; required before any "client lacks" wording).
- **The 92 Polestar rank 2/4 IDs not curated** — an open decision, not silently folded into 414.
- **ForeverDB `rare` (5 entries)** — map coordinates/gap/n, not NPCs; out of scope for a creature layer.
- **Item/spell/pet/mount/object/dungeon/raid rarity; Classic/PTR; 71619** (separate re-pin).
- **Negative "not rare" claims / exhaustive-list claims / a rarity probability or score.**
- **Search ranking/omnibar redesign; changes to the 167 existing Ask expectations; a chatbot/freeform/LLM answer.**
- **Code/UI/cards/assets/data dumps in this brief** (docs only); no implementation, no push.
- **Legal clearance/public launch/redistribution of Blizzard data**; owner/legal sign-off only.

---

## 10. Open decisions (owner must rule)

1. **Source:** adopt ForeverDB `rarenpc` (GPL-3.0, 414) now, or wait for a client-side field after the install-wide check. Recommendation: adopt the annotation now, labelled community, and keep the client-field check open.
2. **Ask:** search-only v1 (recommended) vs add `npc.rare` now with the §7.2 eval rows. Owner decides.
3. **Badge wording/visibility:** "Rare" chip vs "Listed rare"; whether `not_listed` appears in the drawer only (recommended) or also as a muted line. Positive-only is required either way.
4. **The 92:** review/expose Polestar rank 2/4 (414 → 506) or keep the curated 414. Recommendation: keep 414 for v1, record the 92 as a future annotation review.
5. **Build pin:** 71542 only, or also re-pin/re-measure on 71619 before Slice 2. Recommendation: 71542 for this brief; a separate re-pin card for 71619.
6. **License/public serving:** GPL-3.0/AGPL-3.0 obligation and any public-launch/legal sign-off for the annotation. Recommendation: follow `docs/evidence/DEEP-SPIKE-FOREVERDB-ADDON.md` §110-142; owner/legal sign-off before public serving if not already covered.

---

## 11. Smallest first slice (one card's worth)

**Slice 1 only — data annotation, no UI:**

1. Write the build script against the pinned artifact/export; `--dry-run` prints the denominator table (414/374/344/366/393/21/0/341/5/8) and exits nonzero on drift.
2. Build the derived `rare_npc` table + oracle `rare_status`/`rare_src`/`rare_build`; pin commit/build/sha/retrieved_at; build-once and idempotent rebuild.
3. Tests for every join, the 0/414 client join, the broken `CreatureLabel` join (6/1,725), the 21 no-spawn and 73 no-zone rows, and the 92-not-curated exclusion.
4. Docs/provenance labels and the manifest; no `/zones` or `/npcs` UI change; no other docs/data edits.
5. Verify: counts exact; dry-run match; rebuild no-op; API/oracle parity for a sample (61 listed, 1 not_listed); no data bytes in git.

That proves the data and denominators before any map or badge work. If it passes, Slice 2; if it fails, the failure is in the annotation/build, not the UI.

---

## 12. Evidence appendix (reproduction)

**Build/provenance:**
- Export: `/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`, 156,950,528 B, sha256 `102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42`.
- Install DBCache: `/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft/_forever_/Cache/ADB/enUS/DBCache.bin`, 11,194,886 B, sha256 `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`.
- `build-pin-2026-12-23.json`: pinned 71542; live 71619; status `DRIFT`; export layer "base (no hotfix DBCache replay recorded for this file)".
- ForeverDB artifact: `/home/ian/notthott-external/forever-db-artifact/forever.json` (103,791,822 B), commit `c739c0ab`, `meta.counts.rarenpc = 414`, `meta.counts.rare = 5`.

**Measure-first queries (read-only; 71542 export + world/oracle/forever layers):**

```sql
-- client export candidate tables
SELECT 'Creature' t, count(*) n FROM Creature
UNION ALL SELECT 'CreatureDifficulty', count(*) FROM CreatureDifficulty
UNION ALL SELECT 'CreatureLabel', count(*) FROM CreatureLabel
UNION ALL SELECT 'CreatureDisplayInfo', count(*) FROM CreatureDisplayInfo
UNION ALL SELECT 'CreatureXDisplayInfo', count(*) FROM CreatureXDisplayInfo;

-- Creature/Difficulty/Label joins
SELECT (SELECT count(*) FROM Creature c JOIN CreatureDifficulty d ON d.CreatureID=c.ID) cd_join,
       (SELECT count(DISTINCT CreatureDifficultyID) FROM CreatureLabel) label_diffs,
       (SELECT count(*) FROM CreatureLabel l JOIN CreatureDifficulty d ON d.ID=l.CreatureDifficultyID) label_resolve,
       (SELECT count(*) FROM CreatureXDisplayInfo x JOIN Creature c ON c.ID=x.CreatureID) xd_join;

-- rarenpc joins (rarenpc loaded as a temp table from the artifact)
SELECT count(*) FROM rarenpc r JOIN polestar_npc p ON p.id=r.id;                 -- 414
SELECT count(*) FROM rarenpc r JOIN questie_npc q ON q.id=r.id;                  -- 374
SELECT count(*) FROM rarenpc r JOIN questie_npc q ON q.id=r.id
  WHERE q.spawns IS NOT NULL AND q.spawns<>'';                                   -- 344
SELECT count(DISTINCT s.id) FROM rarenpc r JOIN polestar_spawn s ON s.id=r.id;   -- 366
SELECT count(*) FROM rarenpc r
  WHERE r.id IN (SELECT id FROM questie_npc WHERE spawns IS NOT NULL AND spawns<>'')
     OR r.id IN (SELECT id FROM polestar_spawn);                                 -- 393
SELECT count(*) FROM rarenpc r WHERE r.id NOT IN (SELECT id FROM client_creature); -- 0
SELECT count(*) FROM rarenpc r JOIN oracle_npc o ON o.id=r.id
  WHERE o.zone IS NOT NULL AND o.zone<>0;                                        -- 341
SELECT count(*) FROM rarenpc r JOIN oracle_npc o ON o.id=r.id WHERE o.zone=12;    -- 5
SELECT count(*) FROM rarenpc r JOIN oracle_npc o ON o.id=r.id WHERE o.zone=44;    -- 8

-- Polestar rank cross-check
SELECT rank, count(*) FROM polestar_npc GROUP BY rank;                           -- 2:187, 4:319, 2/4=506
SELECT count(*) FROM rarenpc r JOIN polestar_npc p ON p.id=r.id WHERE p.rank=r.r; -- 414
SELECT count(*) FROM polestar_npc p WHERE p.rank IN (2,4)
  AND p.id NOT IN (SELECT id FROM rarenpc);                                      -- 92

-- oracle denominators
SELECT count(*) FROM oracle_npc;                                                 -- 15,829
SELECT count(*) FROM rarenpc r JOIN oracle_npc o ON o.id=r.id;                    -- 414
```

**Live checks (2026-12-23):**
```bash
curl -s https://notthott.weedlun.me/zones/44 | grep -o 'data-pin-layer="[^"]*"' | sort -u
# enders flight-masters givers services  (no rares)
curl -s https://notthott.weedlun.me/zones/12 | grep -oE 'Quest givers [0-9]+|Quest enders [0-9]+|Flight masters [0-9]+|Dungeon entrances [0-9]+|Innkeepers / vendors [0-9]+|Named POIs \(AreaPOI\) [0-9]+'
# 17 / 16 / 1 / 0 / 4 / 0
curl -s https://notthott.weedlun.me/npcs/61 | grep -ci rare      # 0
curl -s https://notthott.weedlun.me/npcs/1 | grep -ci rare       # 0
curl -sG --data-urlencode 'q=rare mobs in Elwynn' https://notthott.weedlun.me/ask | grep -o 'item_not_found'
curl -sG --data-urlencode 'q=rare mobs in Elwynn' https://notthott.weedlun.me/search | grep -c 'No matches'
```

**QA/evidence context:** `docs/evidence/QA-GAP-SWEEP-01.md` §3/§4 GAP-YELLOW-3 (`:107-109`) records the same dead end and the six layer chips; `FEATURES.md:128` lists "flight masters, towns, instance entrances, rares, services" for ForeverDB `/maps`; `FEATURES.md:337` records our live six-layer maps/enders/flight attribution. `docs/evidence/MODEL-VIEWER-BRIEF.md` is the style/structure precedent (verdict → today → data/decisions → slices → must-include → out-of-scope → open decisions → smallest slice → evidence → verdict).

**Client-capability ledger status:** no `CLIENT-DISCOVERY-2.md` row exists for a rare field. The export-only verdict is `export-only, unverified at install scope`. The install-wide check in §2.4 is the gate before any `client-cannot` row.

---

## Appendix A — don't-edit list (all other root docs)

All 89 other root `.md` files are read-only for this card. The new file is `docs/evidence/RARE-LAYER-BRIEF.md`; everything else in the list below is untouchable by this card. `design/README.md`, `references/*`, `toolkit/**`, `toolkit/openapi.yaml`, tests, configs, `.github/**` and all dated evidence records are likewise read-only.

```
ART-AND-TAKEDOWN-POLICY.md  docs/evidence/ART-PIPELINE-SWEEP.md  docs/evidence/ART-TOOLING-LANDSCAPE.md
docs/evidence/ASK-DECISION-MEMO.md  docs/evidence/ASK-ENGINE-SPIKE-SPEC.md  docs/evidence/ASK-GRAPHICS-BRIEF.md
docs/evidence/BLIZZARD-API-COVERAGE.md  docs/evidence/BLIZZARD-API-PILOT.md  docs/evidence/BOARD-HYGIENE-2026-12-23.md
docs/evidence/CLASSIC-ERA-EXPORT.md  CLIENT-COVERAGE.md  CLIENT-DISCOVERY-2.md
docs/evidence/DEEP-SPIKE-CASCETTE-RS.md  docs/evidence/DEEP-SPIKE-CJBER-ADDON-DATA.md  docs/evidence/DEEP-SPIKE-EG-LINK.md
docs/evidence/DEEP-SPIKE-FOREVERDB-ADDON.md  docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md  docs/evidence/DEEP-SPIKE-WOWDBDEFS.md
DESIGN.md  docs/evidence/DIFF-V0.md  FEATURES.md  docs/evidence/FORGE-RUN-SPIKE.md  docs/evidence/GAMEOBJECTS-ANOMALY.md
GOAL.md  docs/evidence/GOAL-NEXT.md  docs/evidence/MAP-ART-DISCOVERY.md  docs/evidence/MAP-ART-SPIKE.md  docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md
docs/evidence/MAPS-V1-SPIKE.md  docs/evidence/MODEL-VIEWER-BRIEF.md  NAME-CLEARANCE.md  docs/evidence/ORACLE-BUILD-V1.md
ORACLE.md  ORACLE-SPELL-TOOLTIP-DECISIONS.md  docs/evidence/OWNER-RISK-ACCEPTANCE-ART.md
docs/evidence/OWNER-RISK-ACCEPTANCE-LAUNCH.md  PAGES.md  PLAN.md  docs/evidence/QA-A11Y-AUDIT-2026-12-22.md
docs/evidence/QA-GAP-SWEEP-01.md  docs/evidence/QA-UX-ROUND-01.md  docs/evidence/QA-UX-ROUND-02.md  docs/evidence/QA-UX-ROUND-03.md
docs/evidence/QA-UX-ROUND-04.md  docs/evidence/QA-UX-ROUND-05.md  docs/evidence/QA-UX-ROUND-06.md  docs/evidence/QA-UX-ROUND-07.md
docs/evidence/QA-UX-ROUND-09.md  docs/evidence/QA-UX-ROUND-10.md  docs/evidence/QA-UX-ROUND-11.md  docs/evidence/QA-UX-ROUND-12.md
docs/evidence/QA-UX-ROUND-13.md  docs/evidence/QA-UX-ROUND-14.md  docs/evidence/QA-UX-ROUND-15.md  docs/evidence/QA-UX-ROUND-16.md
docs/evidence/QA-UX-ROUND-17.md  docs/evidence/QA-UX-ROUND-18.md  docs/evidence/QA-UX-ROUND-19.md  docs/evidence/QA-UX-ROUND-20.md
docs/evidence/QA-UX-ROUND-22.md  docs/evidence/QA-UX-ROUND-23.md  docs/evidence/QA-UX-ROUND-24.md  docs/evidence/QA-UX-ROUND-25.md
docs/evidence/QA-UX-ROUND-26.md  docs/evidence/QA-UX-ROUND-27.md  docs/evidence/QA-UX-ROUND-28.md  docs/evidence/QA-UX-ROUND-29.md
docs/evidence/QA-UX-ROUND-30.md  docs/evidence/QA-UX-ROUND-31.md  docs/evidence/QA-UX-ROUND-33.md  docs/evidence/QUEST-GUIDANCE-SOURCES.md
docs/evidence/QUEST-SLICE-BRIEF.md  README.md  docs/evidence/REPUTATION-PAGES-BRIEF.md
docs/evidence/RESEARCH-CLIENT-DATA-ACQUISITION.md  docs/evidence/SEARCH-FILTERS-BRIEF.md  docs/evidence/SELF-HOST.md
docs/evidence/SERVED-DATA-BRIEF.md  SKILLS-LOOP.md  docs/evidence/SPELL-TOOLTIP-BRIEF.md  THIRD_PARTY-NOTICES.md
docs/evidence/TOOLS-LANDSCAPE.md  UX-BEAT-PLAN.md  docs/evidence/VERTICAL-SLICE.md  docs/evidence/WORLD-LAYER-SPIKE.md
docs/evidence/WORLD-LAYER-SPIKE-V2.md  docs/evidence/WOW-3D-SPIKE.md  docs/evidence/WOW-DATA-ACQUISITION-SPIKE.md
docs/evidence/WOW-FOREVER-EMULATION-RESEARCH.md
```

## 13. Verdict + evidence (this card)

**Verdict:** the rare gap is real but **not a client-data gap**: the pinned export has no usable rare field for the NPC roster, and the only observed designation is the ForeverDB `rarenpc` community annotation (414 IDs, commit `c739c0ab`, 414/414 aligned to Polestar rank, 393/414 with spawn rows, 0/414 in the client `Creature` table). Cut four slices in order — data annotation (headless), map `rare` layer, NPC badge/details, Ask (recommend search-only now, `npc.rare` only on owner override) — and make Slice 1 the first card. Do not claim the client lacks a rare field; do not call the 414 exhaustive; do not offer `rare mobs in Elwynn` as a working Ask example.

**Evidence:**

| Check | Result | Source |
|---|---|---|
| `/zones/44` layers | givers 15, enders 14, flight 1, dungeon 0, services 5, POIs 0; 0 "rare" | live curl 2026-12-23 |
| `/zones/12` layers | givers 17, enders 16, flight 1, dungeon 0, services 4, POIs 0; 0 "rare"; 5 rarenpc | live curl; `forever.json` + oracle |
| `/npcs/61` | 8 spawns, zone 12, 0 "rare" | live curl |
| `/npcs/1` | client name not available (not in `Creature`), no spawns, zone 0, 0 "rare" | live curl; export |
| `/ask` `rare mobs in Elwynn` | `item_not_found`, no suggestion | live curl |
| `/search` same | "No matches", 0 rows | live curl |
| `Creature` / `CreatureDifficulty` | 190 / 190; 1:1; 0/414 rarenpc; no clean rare bit | export, read-only |
| `CreatureLabel` | 1,725 rows, 1,619 distinct difficulties, 6 resolve | export |
| `CreatureXDisplayInfo` | 287 rows, 259 IDs, 199 → `Creature`, 287 → display | export |
| `world:questie.npcs` | 10,119; 7,958 with spawns; no rare column | world layer |
| `world:polestar.npc` | 15,310; rank 2/4 = 506; 414 curated, 92 not | world layer + artifact |
| `world:eglink.creature_details` | 6,398; `flags_json` not a rare enum | world layer |
| `rarenpc` → Polestar / Questie / either spawn / client `Creature` | 414 / 374 / 393 / 0 | artifact + layers |
| `rarenpc` no spawn / no zone | 21 / 73 | artifact + layers |
| Zone 12 / zone 44 | 5 / 8 rarenpc; 181/118 oracle NPCs | artifact + oracle |
| Eval baseline | 167 rows across `ask-eval-02..06` (93/9/14/31/20) | `toolkit/validation/` |
| Install | 71542, key `8974db…`, DBCache `5408a3ff…`, 11,194,886 B; no DB2 extraction in this run | install / `build-pin-2026-12-23.json` |
| Client-capability ledger | no rare-field row; export-only, unverified at install scope | `CLIENT-DISCOVERY-2.md` |

**Residual risks:** export-only is not a client-capability proof; the 414 is curated, not exhaustive (92 rank 2/4 not curated); 21 rarenpc have no spawn rows and 73 no zone; the live build is 71619 while all measurements are 71542 (DRIFT); the ForeverDB annotation is GPL-3.0 and its public-serving/license handling is an owner/legal decision; the `CreatureLabel` join is broken (6/1,725) and should not be used. None blocks Slice 1; all are recorded in §10/§13.

**Commit / delivery:** docs-only, `docs/evidence/RARE-LAYER-BRIEF.md` at the repo root, committed by explicit path (`git add docs/evidence/RARE-LAYER-BRIEF.md && git commit -m "Docs: rare-layer brief" -- docs/evidence/RARE-LAYER-BRIEF.md`), no push. No other file is added, modified or staged. The commit SHA is recorded in the task completion metadata; this file is the sole deliverable.

**No cards, no code, no data changes, no push.**