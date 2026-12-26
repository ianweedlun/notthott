QA ROUND 69 — Promoted ORACLE rules v1.5 closure QA (quest/npc levels, zone level_range & instance exclusion, spell zero power_cost removal, numeric conflicts, manifest/release coherence)
deployed_sha   108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa
target_sha     108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa
manifest_code  108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH

# QA-UX-ROUND-69 — closure QA on promoted ORACLE rules v1.5 (`108cbfb…`, DB `oracle_v2_v15_afcce807`)

**Overall verdict: GREEN — 0 confirmed REDs. No GitHub issues filed.** Everything tested on `https://notthott.weedlun.me` (public URL through the proxy, never loopback for parity verdicts) matches independent read-only SQL on `oracle_v2_v15_afcce807` and the approved v1.5 rules. Approved rule outcomes (e.g. `world:polestar` level 1 on quest `91736` instead of `0`, Q non-point `[14,15]` kept on NPC `2174`, NPC `level` arrays serialized as `[8, 12]` per pre-existing JSON convention, `Feralas`/`Shadow Hold` zones with no held `level_range` rendering `no level range recorded`) are working as specified and were NOT filed as defects.

- **Read-only discipline:** all PostgreSQL sessions used `SET default_transaction_read_only=on` on DSN `dbname=oracle_v2_v15_afcce807 user=notthott host=/var/run/postgresql` (and `oracle_v2_2b1030a5` for before/after cost comparison); 0 PG writes, 0 git edits/commits to the repo (reprohash CLI built from a temporary `git archive` extract under `/tmp/qa69-tmp/repro`, removed after use; `go run` cache outside repo), 0 `deploy.sh` runs, 0 service restarts, 0 POST requests to prod. Chromium profile `/tmp/qa69-chrome-profile` auto-deleted and verified gone (`No such file or directory`). Owner PR #279 never touched.
- **Skill loading note:** `skill_view('notthott-qa')` returns not-found (archived); read directly from `/home/ian/.hermes/profiles/dwight/skills/.archive/notthott-qa/SKILL.md`. Loaded `notthott` via `skill_view` plus `references/qa-deploy-gate.md`, `references/live-probing.md`, and `references/qa-harness-pitfalls.md`. Always passed the explicit 64-hex target SHA to `check-sha.sh`.
- **Firecrawl usage: 0 calls** (cap was ≤6 optional external spot checks; SQL ↔ live HTML ↔ public API three-way parity was conclusive and task instructed not to re-scrape Wowhead).
- **Export/build provenance:** manifest `build.version` = `1.60.1.71619`, `build.build_key` = `2544a6cbf19971cf97258bcc87b3285c`, `build.source` = `statement-model`, `locale` = `enUS`; `hotfix.status` = `not_recorded` (`dbcache_sha256` = `null`); `export.statement_count` = `713601`; `export.exported_at` is **not exposed** by manifest (`exported_at: null` on record API payloads too); `release.created_at` = `2026-12-26T18:30:00Z`, release pin file `retrieved_at` = `2026-12-26T18:00:00Z` (`/home/ian/notthott-data/oracle-v15-pg-2026-12-26.json`).

## Gate checks (OPEN, MID-RUN, CLOSE — all MATCH)

Target = `108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa` (`PR #313`). All checks ran `/home/ian/notthott-serve/check-sha.sh 108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa`.

| Gate | Time (UTC) | `check-sha.sh` verdict | `deploy.commit` | Public `/api/v1/manifest` `code.sha` | `origin/main` |
|---|---|---|---|---|---|
| OPEN | `~2026-12-26T17:28Z` (immediately on claim, before DB/page probes) | `MATCH` (exit 0) | exact target | exact target | `108cbfba…` (equals `deploy.commit`) |
| MID-RUN | `2026-12-26T17:34Z` (after SQL + HTML/API parity sweeps, before Chromium/impeccable) | `MATCH` (exit 0) | exact target | exact target | `108cbfba…` |
| CLOSE | `2026-12-26T17:39:25Z` (after Chromium, impeccable and cleanup) | `MATCH` (exit 0) | `108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa` | exact target | `108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa` |

All three `check-sha.sh` header blocks were byte-identical to the report header above.

### DB pin, reprohash and release-index checks (OPEN & CLOSE)

| Check | Evidence | Result |
|---|---|---|
| Running process DSN | PID `2399024` `/proc/<pid>/cmdline`: `/home/ian/notthott-serve/go-bin/notthott-go serve … --dsn dbname=oracle_v2_v15_afcce807 user=notthott host=/var/run/postgresql` | exact promoted DB |
| Running `NOTTHOTT_RELEASE_INDEX` | `/proc/2399024/environ`: `NOTTHOTT_RELEASE_INDEX=/home/ian/notthott-data/release-index-2026-12-26-v15.json` (not the stale `2026-12-23.json` in `deploy.env`) | drop-in override effective |
| PG ground-truth counts (read-only) | `statements` = **713,601** (+135 vs old DB `713,466`), `entities` = **171,833** | matches card & pin JSON |
| Independent `reprohash` recomputation | Built `head/cmd/reprohash` from exact deployed SHA `108cbfb…` (`git archive 108cbfb… head`) and ran against `oracle_v2_v15_afcce807` → `reprohash` = **`afcce80782b73a31a895a1a23890012ee0b2795ca5ca2799bb5f3c50a2954d58`**, `statements` 713,601, `qualifiers` 5,563, `entities` 171,833 | exact match to `/home/ian/notthott-serve/canon-reprohash` (re-read at CLOSE unchanged), `/home/ian/notthott-data/oracle-v15-pg-2026-12-26.json` and amy's BLESS |
| Public `/api/v1/manifest` | `code.sha` = `108cbfb…`; `export.statement_count` = `713601`; `release.id` = `"v2026.12.4"`; `matches_served` = `true`; `mismatched` = `[]`; `policy` = `live_vs_era`; `diff_available` = `false` | PASS |
| `/data-releases` & `/api/v1/data-releases` | HTTP **200** both; HTML contains `v2026.12.4` (2 occurrences, length 18,932 B) and JSON contains `v2026.12.4` (length 6,527 B); 0 template error strings (`template:`, `error calling`) | PASS |

## 1. Non-rule Go bugfixes (`PR #312`)

### 1a. `client.CreatureDifficulty` keyed by `CreatureID` — PASS

Local client SQLite `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` (`mode=ro`): `CreatureDifficulty` has **190 rows / 190 distinct `CreatureID`**. Cross-checking PG against this table:

- `statements` where `kind='npc' and property='level' and layer='client'`: **63 rows / 63 distinct NPCs** — **0** `entity_id` values absent from `CreatureDifficulty.CreatureID`.
- All **63/63** client NPC level `value_json` values equal the exact `[MinLevel, MaxLevel]` pair from `CreatureDifficulty` for that `CreatureID` (**63/63 exact**, **0** mismatches).
- `v_field_provenance` `npc` `level` winners by layer: `world:questie` 9,846, `world:polestar` 3,210, `client` **63**, `world:eglink` 2 — all **63** `client` winners also verified inside `CreatureDifficulty.CreatureID` (0 bogus row-`ID`-keyed client winners).

### 1b. Spell `power_cost` zero strings removed, non-zero costs & renderer clean — PASS

Used exact numeric-zero regex `value_json #>> '{}' ~ '^0 '` (never naive substring `0 Rage`, which would match `10 Rage`).

| Check | Old DB `oracle_v2_2b1030a5` | Promoted DB `oracle_v2_v15_afcce807` | Live HTML / API / Ask evidence | Result |
|---|---:|---:|---|---|
| `statements` `spell.power_cost` total rows | 3,476 | **2,944** (`-532` exact delta) | — | PASS |
| `power_cost` matching `^0 ` | **532** | **0** | — | PASS |
| `v_field_provenance` `power_cost` winners | 3,476 | **2,944** | — | PASS |
| Non-zero resource strings (`%Mana`, `%Rage`, `%Energy` LIKE) | — | 2,467 Mana / 157 Rage / 134 Energy (remaining rows other units/types) | non-zero strings preserved | PASS |
| Spell `22426` (`Crush Armor`, formerly `"0 Rage"`) | — | **0** `power_cost` statement rows; 0 winners | `/api/v1/spells/22426` omits `fields.power_cost`; `/spells/22426` has **0** occurrences of `Power cost` in HTML and **0** `Power cost` / `0 Rage` lines in Chromium visible `innerText` at 1440 & 390 — no blank label, no `None` | PASS |
| Spell `116` (`Frostbolt` Rank 1) & Spell `133` (Rank 1 Fireball ID — checked SQL rather than trusting card's naming hint) | — | `116` = `"25 Mana"`, `133` = `"30 Mana"` (`layer=client`) | `/spells/116` Power cost `25 Mana` and `/spells/133` `30 Mana` in HTML + API `fields.power_cost` exact SQL match (`raw: "25 Mana"` / `"30 Mana"` in provenance) | PASS |
| `/ask` mana sanity | — | — | `GET /api/v1/ask?q=mana+cost+of+spell+116` and `what is the power cost of spell 116` → `status: "answered"`, `intent: "spell.fact"`, **`main: "Power cost 25 Mana"`**, trace `field · client`, `fields · power_cost`, `build · 1.60.1.71619`. (`mana cost of Frostbolt` without ID → `status: "ambiguous"`, `intent: "spell.fact"` with honest candidate list — documented pre-existing Ask behavior in `FEATURES.md`, not a bug.) | PASS |

### 1c. Numeric conflict JSON values & clean drawer text — PASS

- SQL `jsonb_typeof(value_json)` across `statements` for `kind='quest'` and `property in ('level','zone','money')`:
  - `level`: **5,351** `world:eglink`, **120** `world:polestar`, **894** `world:questie` — **100% `number`**, 0 strings.
  - `money`: **1,702** `world:eglink`, **195** `world:polestar` — **100% `number`**.
  - `zone`: **264** `world:eglink`, **1,444** `world:polestar`, **4,244** `world:questie` — **100% `number`**.
- HTML `Conflicting statements:` drawer lines render raw unquoted numbers: quest `8266` `value= 60` vs `value= 39` (no `"60"`); quest `212` money `value= 10000` vs `value= 15000`; NPC `1252` `value= [8, 12]` vs `value= [8, 8]`. (`layer= "world:…"` quoting on the layer string is pre-existing format, not a numeric value quote.)
- API `conflicts` arrays: across the 18 distinct checked quests, `level` conflicts had **0** string-typed `client`/`secondary` values (all ints, e.g. `{"client": 60, "field": "level", "secondary": 39}`); money conflicts checked on `212` (`10000`/`15000`) and `2605` (`9290`/`7000`) and zone conflicts on `1116` (`8`/`400`) and `1140` (`148`/`331`) were all `int`/`int`. String-typed conflict values only appeared on legitimately textual fields (`objective_text`).
- `all_statements` format (`normal:world:eglink=60 | normal:world:questie=39`): all 18 quest `level` rows split cleanly on ` | ` and `=` with every value side parsing via `json.loads` (**0** parse failures).

## 2. `quest.level` ladder `E (>0) → Q → P` — PASS

SQL disputed pool (`statements` `kind='quest' property='level'` grouped by `entity_id` having `count(DISTINCT value_json) > 1`): **21 quests** total. Named 8 verified plus **10 fresh random quests sampled (`seed=69`) from the 13 non-fixed remaining disputed quests**, disjoint from the named 8 → **18 distinct quests, 18/18 PASS** on: (a) approved ladder prediction from raw layer statements (skipping `E<=0`) == `v_field_provenance` `value_json` and `layer`, (b) live API `fields.level` and `provenance.level.layer` parity, (c) live HTML `Level` cell parity.

| Quest ID | Origin | SQL `value_json` | Winner `layer` | API `fields.level` | HTML Level cell | Losing conflict(s) in `all_statements` | Result |
|---:|---|---:|---|---:|---:|---|---|
| 8266 | named | 60 | `world:eglink` | 60 | 60 | `questie=39` | PASS |
| 6983 | named | 60 | `world:eglink` | 60 | 60 | checked | PASS |
| 1484 | named | 33 | `world:eglink` | 33 | 33 | checked | PASS |
| 620 | named | 50 | `world:eglink` | 50 | 50 | checked | PASS |
| 86615 | named | 41 | `world:eglink` | 41 | 41 | checked | PASS |
| 421 | named | 11 | `world:eglink` | 11 | 11 | checked | PASS |
| 2741 | named | 47 | `world:eglink` | 47 | 47 | checked | PASS |
| 91736 | named | **1** | **`world:polestar`** (NOT 0) | 1 | 1 | single statement (no P=0 statement stored) | PASS |
| 8410 | random #1 | 52 | `world:eglink` | 52 | 52 | `questie=50 \| polestar=50` | PASS |
| 2750 | random #2 | 60 | `world:eglink` | 60 | 60 | `polestar=47` | PASS |
| 2858 | random #3 | 45 | `world:eglink` | 45 | 45 | `questie=48` (E beats Q) | PASS |
| 349 | random #4 | 35 | `world:eglink` | 35 | 35 | `questie=45 \| polestar=45` | PASS |
| 8411 | random #5 | 52 | `world:eglink` | 52 | 52 | `questie=50 \| polestar=50` | PASS |
| 7043 | random #6 | 60 | `world:eglink` | 60 | 60 | `polestar=35` | PASS |
| 8055 | random #7 | 60 | `world:eglink` | 60 | 60 | `questie=61 \| polestar=61` | PASS |
| 8053 | random #8 | 60 | `world:eglink` | 60 | 60 | `questie=61 \| polestar=61` | PASS |
| 615 | random #9 | 50 | `world:eglink` | 50 | 50 | `questie=51 \| polestar=51` | PASS |
| 614 | random #10 | 47 | `world:eglink` | 47 | 47 | `questie=51 \| polestar=51` | PASS |

## 3. `npc.level` point-vs-span demotion — PASS

Named `1252` and `2174` plus **6 random NPCs** drawn (`seed=20261226`) from the **360-NPC** disputed pool (`count(DISTINCT value_json) > 1`): **8/8** SQL == API `fields.level` == HTML Level cell (normalized JSON array equality; exact rendered strings shown below, **0** broken Go-style `[8 12]` space-only artifacts), and **8/8** `v_field_provenance` winners also matched independent Python application of the approved rule (`non-point P [a,b]` beats `Q` point `[a,a]`, else `Q → P → client(CreatureID) → E`) from raw `statements`.

| NPC ID | Origin | Raw statements by layer | SQL winner (`value_json` / layer) | API `fields.level` | Exact HTML rendered `Level` value | Conflict shown in HTML | Rule result |
|---:|---|---|---|---|---|---|---|
| 1252 | named | P `[8,12]`, Q `[8,8]` | `[8, 12]` `world:polestar` | `[8, 12]` | `[8, 12]` | `value= [8, 12]` and `value= [8, 8]` present | PASS (non-point P beats Q point) |
| 2174 | named | Q `[14,15]`, P `[14,16]` | `[14, 15]` `world:questie` | `[14, 15]` | `[14, 15]` | `value= [14, 15]` and `value= [14, 16]` present | PASS (Q non-point kept per algorithm) |
| 8131 | random | P `[43,45]`, Q `[43,43]` | `[43, 45]` `world:polestar` | `[43, 45]` | `[43, 45]` | conflict (2) | PASS |
| 1109 | random | Q `[13,14]`, P `[12,14]` | `[13, 14]` `world:questie` | `[13, 14]` | `[13, 14]` | conflict (2) | PASS |
| 7997 | random | P `[41,43]`, Q `[41,41]` | `[41, 43]` `world:polestar` | `[41, 43]` | `[41, 43]` | conflict (2) | PASS |
| 5086 | random | P `[33,35]`, Q `[33,33]` | `[33, 35]` `world:polestar` | `[33, 35]` | `[33, 35]` | conflict (2) | PASS |
| 4042 | random | Q `[25,26]`, P `[24,26]` | `[25, 26]` `world:questie` | `[25, 26]` | `[25, 26]` | conflict (2) | PASS |
| 4883 | random | P `[41,43]`, Q `[41,41]` | `[41, 43]` `world:polestar` | `[41, 43]` | `[41, 43]` | conflict (2) | PASS |

**Exact rendering note (requested by card):** on `/npcs/{id}` HTML the `Level` field cell renders **`[8, 12]`** (and `[14, 15]`, `[43, 45]`, …) — the verbatim JSON array string with comma+space — and API `fields.level` returns the JSON array `[8, 12]`. It is **never** broken Go slice syntax `[8 12]`. This matches the pre-existing convention where `npc.level` is stored as a 2-element `[min,max]` JSON array (unlike `quest.level` scalar numbers), so HTML ↔ API ↔ SQL are 100% consistent. Not filed as a defect (see §6 WHITE triage).

## 4. Zone `level_range` unified & instance exclusion (`RulesVersion 1.5`) — PASS

- **SQL counts & cross-kind endpoint parity:** `kind='zone' property='level_range'` = **734** winners; `kind='zone_level' property='level_range'` = **734** winners. `zone.level_range` is a JSON **object** (`{"min":9,"max":18,…,"method":"anchor_forever","rules_version":"1.5"}`), while `zone_level.level_range` is a JSON **string** `"9-18"` (pre-existing storage shape). Comparing parsed endpoints across all **734** shared `entity_id`s: **0** endpoint mismatches. (All 734 strings contain `-`; 0 point-only strings without `-`.) Method distribution across the 734 `zone` winners: `derived_client_exploration` 613, `anchor_wiki` 38, `derived_quest_levels` 67, `derived_npc_levels` 12, `anchor_client` 2, `anchor_forever` 2. Every non-null `zone` winner carries `rules_version` `"1.5"`.

| Zone ID | SQL `min`–`max` | SQL `method` | API `fields.level_range` == top-level `level_range` (`min`,`max`,`method`, `rules_version` `"1.5"`) | HTML rendering | Result |
|---:|---|---|---|---|---|
| 40 | 9–18 | `anchor_forever` | yes (9, 18, `anchor_forever`, `1.5`) | hero `Westfall · Level 9–18 (anchor · forever_reference_anchor)`; field row `Level range Level 9–18 · … · method anchor_forever` | PASS |
| 17 | 10–33 | `anchor_forever` | yes | `Level 10–33` + method `anchor_forever` | PASS |
| 12 | 1–10 | `anchor_wiki` | yes | `Level 1–10` + method `anchor_wiki` | PASS |
| 16591 | 36–44 | `anchor_client` | yes | `Level 36–44` + method `anchor_client` | PASS |
| 100 (open-world Stranglethorn subzone, non-instance) | 31–31 | `derived_client_exploration` | yes (31, 31, `derived_client_exploration`, `1.5`) | `Level 31` (single point rendered once for `min==max`) + method `derived_client_exploration`; no `31–31` artifact needed | PASS |
| 1000 (open-world Redridge Mountains area, non-instance) | 22–22 | `derived_client_exploration` | yes (22, 22, …, `1.5`) | `Level 22` + method `derived_client_exploration` | PASS |
| 1477 (open-world, non-instance) | 47–52 | `derived_npc_levels` | yes | `Level 47–52` + method | PASS |
| 2159 (open-world, non-instance) | 1–63 | `derived_npc_levels` | yes | `Level 1–63` + method | PASS |
| 1116 (open-world, non-instance) | 50–55 | `derived_quest_levels` | yes | `Level 50–55` + method | PASS |
| 1216 (open-world, non-instance) | 55–60 | `derived_quest_levels` | yes | `Level 55–60` + method | PASS |
| **16018** (`zone` name `Feralas` in this DB/AreaTable — verified by SQL & live page, not assumed a raid name) | none (0 rows) | — | top-level `level_range` = `null`, `fields.level_range` omitted | `Feralas · no level range recorded`; **no `37–60`**, no `12–16`, no `0-0`, no `None` text | PASS |
| **16362** (`zone` name `Shadow Hold`, AreaTable `ExplorationLevel` 15) | none (0 rows) | — | top-level `level_range` = `null`, `fields.level_range` omitted | `Shadow Hold · no level range recorded`; **never the old `12–16` exploration band**, no `0-0` or `None` | PASS |

**Instance exclusion (cross-checked against local client SQLite `Map` / `AreaTable` in `wowf-1.60.1.71619.sqlite`):**

- Client `Map` has 81 rows: `InstanceType` 0 = 18 maps, **1 = 43 maps**, **2 = 15 maps** (`InstanceType IN (1,2)` = **58 instance maps**). Mapping `AreaTable.ContinentID` (and `ParentAreaID` walk) to those instance `Map.ID`s yields **255 instance AreaTable areas** (note: zone entity IDs are AreaTable IDs — `40` Westfall, `17` The Barrens, `12` Elwynn Forest — not Map IDs; e.g. `Map.ID 40` does not exist).
- Of those 255 instance areas, **35** have a `zone` `level_range` winner in `v_field_provenance`; **0** of those 35 carry `method = 'derived_client_exploration'` (all are `derived_npc_levels` or `derived_quest_levels`). Global SQL count of instance rows carrying `derived_client_exploration` = **0**.
- Three named `Map.InstanceType IN (1,2)` instances verified live on API as well:
  - `Map 33` Shadowfang Keep (`InstanceType 1`) → zone `209`: live API `level_range` min `20`, max `24`, method **`derived_npc_levels`**, `rules_version` `"1.5"`.
  - `Map 34` Stormwind Stockade (`InstanceType 1`) → zone `717`: live API `26`–`28`, method **`derived_quest_levels`**, `"1.5"`.
  - `Map 36` Deadmines (`InstanceType 1`) → zone `1581`: live API `18`–`21`, method **`derived_quest_levels`**, `"1.5"`.
- Card's sample IDs note: the card referred to `16018` as "raid" and `16362` as "dungeon"; in the promoted DB and AreaTable those two zone entities are named `Feralas` and `Shadow Hold` (both with null `level_range` on live API and clean `no level range recorded` HTML, zero old exploration text). Real instance areas with non-null bands (the 35 above, plus named 209/717/1581 live API checks) were additionally verified for instance exclusion, so both readings of the instruction pass.

## 5. Release/manifest coherence & cross-wave regression — PASS

| Check | Evidence | Result |
|---|---|---|
| Manifest coherence | `code.sha == 108cbfb…`, `export.statement_count == 713601`, `release.id == "v2026.12.4"`, `matches_served == true`, `mismatched == []` (verified OPEN, MID and CLOSE) | PASS |
| `/data-releases` & `/api/v1/data-releases` | HTTP 200, `v2026.12.4` present as current, no template errors | PASS |
| W7-A quest `8906` | HTML 200 and exact `Turn-in cost: 20 gold (200,000 copper)` present | PASS |
| W7-A quest `10` | HTML 200 and exact `Money reward: 66 silver` present | PASS |
| W7-A quest `5` | HTML 200; `quest-steps`, `quest-chain`, `chain-quest-checklist`, `quest-rewards` data-sections and `Rewards` heading all render | PASS |
| NPC quests sections on 3 NPCs | `/npcs/1252` `Showing 3 of 3 quests given` + `Quest turn-ins`; `/npcs/15350` `Showing 37 of 37 quests given`; `/npcs/288` `Showing 2 of 2 quests given` — all 200 and clean | PASS |
| `/search?q=Redridge` & `/api/v1/search?q=Redridge` | Both HTTP 200; API top-20 has `zone` hits `/zones/44` (`Redridge Mountains`) and `/zones/95` (`Redridge Canyons`), 0 `zone_level` kind entries and 0 duplicate zone paths; HTML has 4 `href="/zones/…"` links and 200. The string `zone_level` in HTML exists only inside a provenance layer-name legend (`… item_source, zone_level, item_detail …`), not as result entries. | PASS |

## 6. Chromium, impeccable & pragmatism filter

**Chromium (`/snap/bin/chromium` headless CDP, `Emulation.setDeviceMetricsOverride` `mobile:False` at both 1440×900 and 390×844, `Runtime`/`Log` listeners active, fresh profile deleted afterwards):**

| URL | Width | `innerWidth` | `documentElement.scrollWidth` | Horizontal overflow | JS exceptions / console errors | Notes from live `innerText` |
|---|---:|---:|---:|---|---:|---|
| `/zones/40` | 1440 | 1440 | 1425 (scrollbar) | **0** | 0 JS exceptions; 1 `Log.entryAdded` network 404 | `Level 9–18 (anchor · forever_reference_anchor)` |
| `/zones/40` | 390 | 390 | 375 | **0** | 0 | clean |
| `/npcs/1252` | 1440 | 1440 | 1425 | **0** | 0 | Level cell `[8, 12]`, no `[8 12]` |
| `/npcs/1252` | 390 | 390 | 375 | **0** | 0 | clean |
| `/quests/8266` | 1440 | 1440 | 1425 | **0** | 0 | `Level 60 quest in Warsong Gulch.` |
| `/quests/8266` | 390 | 390 | 375 | **0** | 0 | clean |
| `/spells/22426` | 1440 | 1440 | 1425 | **0** | 0 | `powerLines: []` — no `Power cost` label, no `0 Rage` |
| `/spells/22426` | 390 | 390 | 375 | **0** | 0 | clean |

- The single network 404 on the first navigation in the fresh browser profile is the default `/favicon.ico` request: page has no `<link rel="icon">`, `/map-art/1436.png` returns HTTP **200**, all CSS/JS assets exist, and `curl https://notthott.weedlun.me/favicon.ico` → **404**. Chromium requests favicon once per fresh profile (subsequent 7 navigations logged 0 network errors). Pre-existing global, 0 JS errors.

**Impeccable detector `4.13.20`** (`/home/ian/.hermes/profiles/dwight/skills/creative/impeccable/scripts/impeccable`, `TMPDIR=/tmp/imp-tmp`, public URLs):

| URL | 1440×900 findings | 390×844 findings | Non-advisory findings |
|---|---|---|---:|
| `/zones/40` | 1 advisory (`Shape-assembled illustration` on map schematic) | 3 advisories (`Straggler` ×2 pre-existing #258 footer, `Shape-assembled illustration`) | **0** |
| `/npcs/1252` | 0 | 1 advisory (`Straggler` #258) | **0** |
| `/quests/8266` | 0 | 2 advisories (`Straggler` #258) | **0** |
| `/spells/22426` | 0 | 1 advisory (`Straggler` #258) | **0** |
| **Total** | | **8 advisories total** | **0** |

**Pragmatism filter (player voice + strict triage):**
- **RED (real defect): 0 confirmed.** **0 GitHub issues filed** — protocol is confirmed reproducible REDs only; nothing failed SQL ↔ API ↔ HTML parity and nothing violated an approved v1.5 rule.
- **YELLOW-lite (observed, pre-existing / outside v1.5 code delta — not filed as RED):**
  - `/api/v1/search?q=Redridge` top-20 contains `/factions/17` and `/factions/920` twice each among faction results (zone results themselves are 2 distinct `/zones/...` URLs with 0 `zone_level` duplicates). Search ranking code was untouched by `PR #312`/`#313`; noted for future search sweep, not a v1.5 promotion regression.
- **WHITE (discarded grumbling / pre-existing conventions / honest data states):**
  - NPC `level` field cell displays `[8, 12]` rather than a prose range like `8–12`: exact pre-existing JSON-array convention for NPC `level` (SQL `value_json` itself is `[8, 12]`, API `fields.level` is the array `[8, 12]`), never broken Go `[8 12]`. Card explicitly conditioned acceptance on pre-existing convention parity; passed.
  - Point bands (`min == max`, e.g. zone `100` 31–31) render `Level 31` once rather than `31–31`; API gives `min=31, max=31` and both hero and field row agree. Clean UX choice.
  - `/api/v1/ask` `layers` entry `source` string says `client:Spell.AuraDescription_lang` while `trace` says `fields · power_cost` and `provenance` says `client (1.60.1.71619)` — pre-existing ask provenance label quirk on untouched ask code (value `Power cost 25 Mana` is correct).
  - Global `/favicon.ico` 404 on fresh browser load; pre-existing #258 footer `Straggler` advisories; 429 risk avoided by pacing requests (~0.12–0.2s spacing, zero 429 pages encountered).

## 7. §4 feature-parity sign-off on exact deployed SHA `108cbfb…` and DB `oracle_v2_v15_afcce807`

Baseline 29 verdict cells parsed directly from `git show 108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa:FEATURES.md` (`FEATURES.md` untouched by QA; all 29 byte-identical to QA-68's signed map). Output JSONs validated by reload:

- `FEATURES-SECTION4-EDITS-QA69.json`: exact **29 keys**, all bold `**...**`, 0 `|` characters, **0 verdict flips** — byte-identical to the `108cbfb…` baseline.
- `FEATURES-SECTION4-EVIDENCE-QA69.json`: **3 keys** (`Quest lookup + detail`, `Zone pages`, `Spell lookup + detail`) supplied as full 3rd-column replacement paragraphs (193, 214 and 181 words respectively; 0 `|` characters; each cites `QA-UX-ROUND-69`, full SHA `108cbfba1b0c494ab8cfe410229539fd7061c189b0bd43c609bc83040bd918fa` and DB `oracle_v2_v15_afcce807`). Other 26 Evidence cells left untouched because v1.5 level/zone/cost rules did not materially change their backing surfaces.

### Verdict changes proposed: 0 rows

- `Quest lookup + detail` → stays **`**exists (live); parity needed**`** (Evidence refreshed). Level ladder and conflict numeric rendering verified, plus W7-A rewards/cost regression intact; named remaining gaps still hold: **648 documented QuestieDB-null objective texts** and **ForeverDB per-zone editorial guide prose breadth**.
- `Zone pages` → stays **`**exists (live); parity needed on depth**`** (Evidence refreshed). Unified v1.5 `level_range`, 0 endpoint mismatches and 0 instance exploration bands verified; remaining depth gaps still hold: **taxi flight route lines, rare overlays, town guide overlays and zone guide prose breadth**.
- `Spell lookup + detail` → stays **`**exists (live); parity needed on depth**`** (Evidence refreshed). Zero-cost removal and non-zero Mana costs verified; remaining depth gap still holds: **raw `$s1`/`$x1`/`$d` template tokens unresolved on spell hero** (Spell tooltip resolution row also stays `**parity needed**` for the same reason).
- All other 26 rows → **unchanged** (including `Quest guides + checklist` guide-depth qualifier, `Free JSON API` breadth qualifier, `Spell tooltip resolution` `parity needed`, all `skip` and `wait-for-data` rows).

## Deliverables and cleanup verification (all verified on disk)
1. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/QA-UX-ROUND-69-v15-promotion.md` (this report).
2. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EDITS-QA69.json` (29 keys, 0 flips, identical to `108cbfb…` baseline).
3. `/home/ian/.hermes/profiles/orchestrator/cache/scratch/FEATURES-SECTION4-EVIDENCE-QA69.json` (3 full Evidence-cell replacements, 0 `|`).

Temp artifacts cleaned: `/tmp/qa69-tmp/repro` removed; `/tmp/qa69-chrome-profile` removed; repo checkout untouched (`git` writes: none). Probe scripts and raw JSON evidence remain inside Dwight's kanban workspace `/home/ian/.hermes/kanban/boards/notthott/workspaces/t_85718d16/` (`qa69_parity_results.json`, `qa69_quest_fresh10.json`, `qa69_chromium.json`) only — no extra files written into orchestrator scratch.

## Player-voice summary
Closing out v1.5 on `108cbfb`: the promoted DB hash matches the canon pin when I recompute it myself from the deployed commit, not just because someone wrote a number into a text file. Quest levels stop handing me garbage `0`s (91736 is level 1 off Polestar), point-value quest levels agree across page, API and SQL on all 18 quests I checked, and zone levels finally line up with v1.5 anchors (Westfall 9–18) without slapping `12–16` exploration bands onto instance or null-band areas. The 532 bogus `0 Rage`/`0 Mana` strings are gone — all 532 of them, verified against the old DB count — while Frostbolt's `25 Mana` and `/ask` mana answers still work, and `/spells/22426` doesn't leave a sad empty `Power cost:` label hanging on the page. Zero REDs, zero tickets, ship stays shipped.
