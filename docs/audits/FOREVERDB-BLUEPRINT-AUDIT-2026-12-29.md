# ForeverDB blueprint audit — repos, addon data, and page/API block parity

- **Date:** 2026-12-29 (EST)
- **Author:** fry (research/audit only)
- **Status:** read-only audit. No code, test, CSV, DB, deploy, PR, merge or card changes.
- **Scope:** one pinned deployment (our deploy SHA below), build `1.60.1.71619`, enUS.

---

## 0. Anchor block

### 0.1 Our side

| Item | Value |
|---|---|
| Deployed SHA (`/home/ian/notthott-serve/deploy.commit`) | `304076000a36ac654d817747c03d62da460a7d85a86a79e2b08b6a09d4968bd5` (`3040760`) |
| Client build served / pinned | `1.60.1.71619` (enUS, `wowf`) |
| Site | `https://notthott.bot` (public) |
| Audit branch base | `origin/main` @ `3040760` |

### 0.2 Blueprint repo — ForeverDB.net (Tier A)

| Repo | Commit | Date | License | What it is |
|---|---|---|---|---|
| `github.com/foreverdb/forevercollect-addon` | `529bf34d817fcae7bf844284bdfbf82e85c34178` (merge PR #13) | 2026-11-17 | MIT | The addon; `SCHEMA.md` v9 field reference for the `ForeverCollectDB` SavedVariable; `Modules/` Lua capture logic (trainers, merchants/vendors, quests, items, tooltips, loot, characters, combat log, talents) |
| `github.com/foreverdb/foreverdb-client` | `bc157d4e096e21dc7c83d732989f15aabc7cf9ee` | 2026-11-09 | MIT | Tauri desktop uploader; detects `wowf` / `wow_classic_beta` / `wow_classic_era`, reads `ForeverCollect.lua`, uploads, shows server import status |

- GitHub org `foreverdb` exposes **exactly two public repos** (GitHub API, 2026-12-29). There is **no public data-export repo** and no published bulk download.
- `/about` states: "ForeverDB's own data (the website's data files, the Companion addon's Data folder and the developer API) is published under the GNU General Public License v3.0 with the attribution term in the addon's LICENSE.txt … credit 'Data from ForeverDB.net'."
- `/developers` repeats the GPL-3.0 claim and says each record carries a `sources` array `{key, licence, label, url}`. Neither `/addon` nor `/developers` links a data download or data repo; `/addon` is the addon overview (no `LICENSE`/`Data folder`/download mention).
- The developer API is keyed: `GET https://api.foreverdb.net/api/v1/spells/116` returned **401 `{"error":{"code":"no_key",...}}`**. Per the card, the key was **not** bypassed and no endpoint was brute-forced.
- Uploader scope: `wowf`, `wow_classic_beta`, `wow_classic_era` (incl. Hardcore); retail and other Classic versions unsupported.

### 0.3 Adjacent addon DB we hold (Tier B — **not** ForeverDB.net)

| Item | Value |
|---|---|
| Repo | `github.com/foreverfraddons/forever-db` (explicitly **not** affiliated with ForeverDB.net; `/about` says so) |
| Pinned commit | `c739c0abd6a98f0e31c386e0c980b3390ca6abd8` — tag `v2026.12.22.302`, data hash `0c26da723291724e`, 2026-12-22 |
| License | GPL-3.0 merged data + CC BY-SA 4.0 parts (`LICENSE-DATA.txt`; Drop Tables data stays CC BY-SA 4.0) |
| Newer local clone | `4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381` — `v2026.12.29.359`, data hash `6917e7d13e4248ed`, 2026-12-29 |
| Remote tags | 353 tags; newest seen `v2026.12.29.364` (after `.359`) |
| Our held artifact | `/home/ian/notthott-external/forever.json.gz` (25,634,393 bytes), hash `0c26da723291724e`, meta build `2026-12-22`, target `1.60.1.71542`, sha256 `939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee` |
| Our held sidecar | `/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite` (50,786,304 bytes), **35 tables** (34 data + `import_meta`), 82,588 rows total (82,531 across the 34 data tables + 57 `import_meta` rows) |

### 0.4 URLs fetched (read-only; ≥1 s spacing; no key bypass; no bulk downloads)

ForeverDB.net (11 pages):

1. `/about` — 200, 89,117 B — data sources/licences, GPL-3.0 statement, no data repo
2. `/addon` — 200, 96,396 B — addon overview; no download/LICENSE/Data folder mention
3. `/developers` — 200, 115,133 B — endpoint docs, GPL-3.0 + `sources` array, API key/limits
4. `/spell/116` — 200, 98,547 B — Frostbolt rank table, Learned from, Items with this effect
5. `/item/3090` — 200 → `/item/3090-tome-of-frostbolt`, 97,597 B — Use text, Changes from Classic Era, Where to get it, Raw data
6. `/quest/8949-falrins-vendetta` — 200, 100,856 B — At a glance, How to complete, drop chances with sample counts, rewards with player counts
7. `/dungeon/2994-alcaz-prison` — 200, 115,480 B — Bosses, Loot, Who needs each drop, Quests, Videos, Sources
8. `/class/Mage/arcane` — 200, 271,559 B — guide: stat priority, opener, rotations, cooldowns, key talents, builds, simulator
9. `/trainers` — 200, 100,739 B — category index (weapon skills, class trainers)
10. `/sets` — 200, 135,813 B — armor-set index by class/type
11. `/professions` — 200, 101,082 B — **nav shell only** (no profession data)

Our site (9 pages) and APIs (6):

12. `https://notthott.bot/spells/116` — 200, 61,770 B
13. `https://notthott.bot/items/3090` — 200, 51,631 B
14. `https://notthott.bot/quests/8949` — 200, 66,370 B
15. `https://notthott.bot/dungeons/2994` — 200, 52,051 B
16. `https://notthott.bot/item-sets` — 200, 82,079 B (545 results)
17. `https://notthott.bot/trainers` — 200, 54,806 B (423 rows)
18. `https://notthott.bot/talents/mage` — 200, 213,491 B (talent calculator)
19. `https://notthott.bot/npcs/198` — 200, 48,382 B (spot check)
20. `https://notthott.bot/zones/1497` — 200, 219,252 B (spot check)
21. `https://notthott.bot/api/v1/spells/116` — 200, 4,413 B
22. `https://notthott.bot/api/v1/items/3090` — 200, 1,568 B
23. `https://notthott.bot/api/v1/quests/8949` — 200, 4,755 B
24. `https://notthott.bot/api/v1/dungeons/2994` — 200, 3,957 B
25. `https://notthott.bot/api/v1/trainers` — 200, 15,703 B (`total` 423)
26. `https://notthott.bot/api/v1/item-sets` — 200, 12,194 B (`total` 545); `/api/v1/itemsets` 404
27. `https://api.foreverdb.net/api/v1/spells/116` — 401 `no_key` (recorded, not pursued)

Non-URL evidence: `head/internal/pipeline/foreverdb/foreverdb.go`, `head/internal/pipeline/oracle/held_layers.go`, `head/internal/oracle2/layers_held.go`, `head/internal/askengine/pg_layers.go`, `scripts/verify_annot_vendor_layer2.sh`, `/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite`, `/home/ian/notthott-external/forever-db-clone`, `/home/ian/forever-db`.

**Method limits:** 11 blueprint pages + 9 our pages + 6 API calls, all read-only. No ForeverDB.net API key, no data download, no prod DB write. NPC/zone pages on the blueprint were **not** sampled because no sampled blueprint page linked a live NPC or zone URL (`/trainers`, `/sets`, `/professions` are category indexes; `/dungeon/2994` links only item/quest/dungeon/trending pages). Those cells are marked **not sampled**, not "missing".

---

## 1. What parity means here

Classifications used below (from the card):

- **GAP-RED** — a claimed-live surface is missing core data, shows a wrong/stale source as primary, shows raw tokens, or our API and HTML disagree.
- **GAP-YELLOW** — depth/UX thinner: missing filters, columns, rank tables, cross-references, or confirmation counts.
- **ALREADY-PARITY** — the block/column exists on both and agrees (our page may exceed the blueprint).
- **BY-DESIGN-NO-COPY** — ruled out of parity by a recorded decision (FEATURES §4/§5E, PLAN, or the blueprint page itself carries no such data). Cited, not assumed.

`FEATURES.md` §4 already carries a large matrix vs foreverdb.net. This audit is a **second, block-level pass** that (a) separates the three tiers, (b) measures the addon-data layers we hold rather than the site, and (c) records two count/label corrections the card got wrong:

1. The Go import constant has **34 data tables**, not 35; 35 is the sidecar's table count (34 + `import_meta`). The sidecar is the authoritative import.
2. The layer name `annot:foreverdb-addon` is **misattributed**: the data is from `foreverfraddons/forever-db`, not ForeverDB.net. Any new surface must attribute the former, never "Data from ForeverDB.net".

---

## 2. Tier A — what ForeverDB.net's public repos actually give us

`SCHEMA.md` (v9) describes the **client SavedVariable** `ForeverCollectDB`: catalogs keyed by project/interface/build/season/locale/class/race/faction; per-kind captures (trainers, merchants, quests, items, spell tooltips, loot, characters, combat log, talents); timestamps; coordinates; optional fields; uploader removes only `ForeverCollectDB` after upload. It is a **capture schema for client observations**, not a server data model and not a downloadable dataset.

What that means for us:

- The public repos give us **field semantics and capture rules** (what a trainer service row contains, how ranks/costs/skills are encoded, how tooltips are stored, what the uploader strips), not rows we can ingest.
- Their **server** data is only reachable through the keyed API (401 here) or a private build repo ("available on request"). We did not attempt either.
- Their data licence (GPL-3.0 + per-record `sources`) is a **redistribution** licence for their own data; it does not make their API keyless or their build scripts public.
- Our ingestion should borrow the **schema vocabulary** (e.g. explicit per-record `sources`, "not recorded" vs zero, rank/cost/skill field names) rather than copy tables.

**Check against our ingestion:** our Go `foreverdb` package reads a *different* artifact (foreverfraddons/forever-db, 34 tables) and has no code path that parses `SCHEMA.md` v9 or the ForeverCollect DB layout. If we ever want ForeverDB.net's capture semantics, that is a new adapter with its own source label; it is not a table rename.

---

## 3. Tier B — the addon DB we hold: import reality and held-but-unwired data

### 3.1 What the import actually does

`head/internal/pipeline/foreverdb/foreverdb.go`:

- `baseSubsetTables` declares **34** data tables (the card said 35; the sidecar has 35 including `import_meta`).
- `excludedTables` = `kovrep`, `kxp`, `gold`, `skin`; any key containing `kov` is also excluded.
- Any key starting with `rep` is accepted even if not in the list (the four `rep*` tables are in the list anyway).
- `tableEntityKind` maps **18** tables to entity kinds (`drop`, `iprice`, `vp`, `vlim`, `rprice`, `idis`, `dloot`, `drule`, `trainer`, `tspell`, `legacy`, `lcrit`, `qrep`, `nrep`, `krep`, `qtext`, `seen`, `seenr`).
- `ToStatements` **skips any table not in `tableEntityKind` with no error and no report field**. So of the 34 imported tables, **16 are counted but never emitted** as statements: `prank`, `ptrn`, `recipe`, `skt`, `sla`, `smake`, `rmade`, `gnode`, `ftime`, `ftimeEst`, `tcost`, `explore`, `repitem`, `repkill`, `repnpc`, `repquest`.
- A run would report 34 imported tables and a statement count covering only the 18 mapped ones, with no warning. This is a silent-drop bug in the import path, independent of whether the layer is served.

Measured key shapes in the held sidecar (counts only; no values quoted):

| Table | Rows | Key shape (observation) | Mapping prospect |
|---|---:|---|---|
| `prank` | 21 | spell ID → rank → list of item IDs | spell "learned from"/rank items |
| `ptrn` | 238 | spell ID → rank → 3 ints | spell rank pattern |
| `recipe` | 2,255 | item ID → `{g,l,m,r,re,s,t,y}` | item recipe components |
| `skt` | 2,505 | item ID → skill IDs | item required skills |
| `sla` | 6,265 | entity ID → 8-int list | unspecified; inspect before mapping |
| `smake` | 3,553 | item ID → recipe ID | item made by |
| `rmade` | 2,242 | item ID → recipe ID list | item requires |
| `gnode` | 152 | NPC/object ID → items, skill, zones | NPC/object services |
| `ftime` | 927 | `from>to` → seconds | flight/transport time |
| `ftimeEst` | 254 | `from>to` → estimate | estimated travel time |
| `tcost` | 313 | `from>to` → cost | trainer/service cost |
| `explore` | 44 | zone ID → area weights | zone exploration |
| `repitem` | 43 | faction → rank → item IDs | rep rewards (items) |
| `repkill` | 15 | faction → counts | rep rewards (kill) |
| `repnpc` | 43 | faction → NPC IDs | rep rewards (NPC) |
| `repquest` | 72 | faction/quest → quest IDs | rep rewards (quest) |

The mapping prospects for `prank`/`ptrn`/`sla`/`gnode`/`explore`/`rep*` are **inferences from key shape**; each needs a field-semantics check before any surface reads it. `recipe`/`skt`/`smake`/`rmade` have the clearest item-facing keys.

### 3.2 The held layer has zero serving path

Evidence (all 2026-12-23/27 records, re-checked by grep today):

- `docs/evidence/HELD-DATA-FEASIBILITY-2026-12-23.md` §1.1 row 6: `annot-foreverdb-c739c0ab.sqlite`, `annot:foreverdb-addon`, 35 tables / 82,588 rows total (82,531 data rows + 57 `import_meta`), "**imported but NOT consumed** (not an oracle v1.4 input; no server flag; no per-field source)".
- Same doc §1.5: live process args are `--db … --world-db … --oracle … --eglink-db … --annot-db … --diff-db …` — **no flag or reader for `annot-foreverdb`**; oracle v1.4 `inputs_json` lists 6 stores and **not** this layer.
- `grep -rn "annot:foreverdb-addon" head/` hits only `head/internal/pipeline/foreverdb/foreverdb.go` (the writer). No surface, API, Ask or page reads that layer string.
- The 2026-12-27 `statements` inventory (870,588 rows, 28 kinds, 174 properties, **11 layers**) lists `client`, `world:questie`, `world:polestar`, `world:eglink`, `community:foreverdb`, `oracle:zone_levels`, `derived*`, `annot:cjber` — **no `annot:foreverdb-addon`**. So the layer is not even in the live `statements` table; it lives in the sidecar SQLite.
- `scripts/verify_annot_vendor_layer2.sh` checks the sidecar against a running server and a heading `annot:foreverdb-addon (server-derived + recorded, source not recorded per field)`, but it is a verification fixture, not a serving path.

### 3.3 `trainer_service` is eglink-only (row 1)

`head/internal/pipeline/oracle/held_layers.go:290-322` (`addTrainerServices`) emits one `trainer_service` statement per spell from the pinned **EG Link `trainers.json`** only, layer `eglink.Layer + " trainers.json"`. There is no branch for `annot:foreverdb-addon.trainer` / `tspell`.

Re-measured source state (from `docs/evidence/TRAINER-ROOT-CAUSE-SWEEP-2026-12-27.md` §2, consistent with today's grep):

- 703 PG `trainer_service` statements / 867 service entries / **15 NPC ids** / 703 distinct spells — all from EG Link.
- `annot-foreverdb.trainer` = 506 rows / **1,811 distinct `s` keys**, of which 181 overlap Forever `SpellName` and 1,806 overlap held **Classic Era** `SpellName` → the keys are Classic Era IDs, not Forever IDs. The sweep explicitly says "DO NOT import `s` as spell ids".
- `annot-foreverdb.tspell` = 1,882 rows, unmapped in the Go path.
- `annot-cjber.trainer_abilities` = 17 prerequisite rows / 17 NPCs / 7 spell ids, none equal to 116/133/168.

So the general pattern: a held annotation table (`trainer`, `tspell`) exists, but the rollup (`trainer_service`) is built from a different, narrower source, and the held keys are in a different ID space. A fix must map IDs explicitly and dedupe against the 703 EG Link rows; it must not union the raw `s` keys.

### 3.4 126 of 160 artifact tables are never imported

The artifact has **160 data tables** (appendix + measured). The Go import touches 34. `docs/evidence/SOURCE-LANDSCAPE-2026-12-23.md` Appendix A lists the 126 with row counts and open-spike tags. Big ones include `npc` 15,113, `item` 32,349, `spell` 33,176, `quest` 6,356, `iinfo` 19,470 — these look like full client-table mirrors that may duplicate the client export / other layers, so "unimported" is not automatically "missing". The audit must classify each of the 126 as (a) duplicate of a held layer, (b) annotation with a serving use, or (c) genuine gap. That classification is not in this doc; it is the next measurement.

### 3.5 Pinned data is 7 days stale; the remote has newer tags

- Pinned `c739c0ab` / `v2026.12.22.302` / data `0c26da723291724e` is what our sidecar and Go constants carry (`ReleaseTag`, `SourceCommit`, `DataHash`, `MetaBuild`, `TargetBuild=1.60.1.71542`, `ExpectedSHA256=939f51a1…`).
- Newer local `4d1999f` / `v2026.12.29.359` / data `6917e7d13e4248ed` (2026-12-29). Remote has `v2026.12.29.361`–`.364` and 353 tags total.
- Updating would mean: new `ReleaseTag`/`SourceCommit`/`DataHash`/`MetaBuild`/`ExpectedSHA256`, re-import, re-run `verify_annot_vendor_layer2.sh`, re-check the 16 unmapped tables and the 34-row counts, then a new pin. Per the card, no new release was downloaded; the delta is reported, not applied.
- `/home/ian/forever-db` is a **shallow single-commit** clone (`git rev-list --count HEAD` = 1), so it cannot compute a commit delta; `/home/ian/notthott-external/forever-db-clone` has full history but is checked out at the pinned `c739c0ab`.

### 3.6 Layer label and attribution

The sidecar and Go constant are named `annot:foreverdb-addon`, but the source is `foreverfraddons/forever-db` (GPL-3.0 data + CC BY-SA 4.0 parts). ForeverDB.net explicitly disclaims affiliation. Any new UI/API must use:

- `annot:foreverfraddons-addon` (or an explicit migration alias), and
- attribution "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)", never "Data from ForeverDB.net".

`THIRD_PARTY-NOTICES.md` currently carries the layer; its label should be corrected in the same change (the audit does not edit it).

---

## 4. Matrix 1 — page/section/field blueprint parity

Legend: **FDB** = foreverdb.net (Tier A); **Us** = notthott.bot on `3040760`, build `1.60.1.71619`.

### 4.1 Spell 116 (Frostbolt)

| # | Blueprint block/column | Our HTML | Our API (`/api/v1/spells/116`) | Class | Evidence |
|---|---|---|---|---|---|
| S1 | Hero: rank selector, "Rank 1", subtext | Hero shows "Rank 1", subtext "Rank 1"; no rank selector | `fields.subtext` = "Rank 1"; `max_level` 8, `base_level` 4 | GAP-YELLOW | `/spell/116` h1 "Frostbolt Rank 1"; our page header; JSON |
| S2 | **"Learned from"** block (item that teaches the spell) | **Missing.** Our "Taught by (trainer records)" lists 2 NPCs, not the teaching item | No learned-from field; `taught_by` is NPCs only (2) | **GAP-RED** | `/spell/116` h2 "Learned from"; our page h2 "Taught by (trainer records)"; JSON `taught_by` |
| S3 | **"All ranks vs Classic" table** — Rank/Level/Forever/Classic Era/Coefficient/Classic coefficient | **Missing.** Only Rank 1 in subtext; ranks 2–11 not shown | No rank array; only base/max level (4/8) | **GAP-RED** | `/spell/116` table 0 headers `Rank, Level, Forever, Classic Era, Coefficient, Classic coefficient`, rows Rank 1–11; our page fields; JSON keys |
| S4 | Resolved effect text — `17 to 20` damage, `40%`, `5 sec` | Primary description shows `[value] to [value] … 40% … [duration]`; computed note says `$s1=40`, `$d` uncomputed | `fields.description` same raw template; provenance caveat documents computed `$s1=40`, `$d` uncomputed | **GAP-RED** (raw tokens in primary view) | `/spell/116` resolved description (17–20 / 40% / 5 sec); our page description + provenance caveat; JSON |
| S5 | `Spell power coefficient 0.407` | Not shown in main view | No coefficient field | GAP-YELLOW | `/spell/116` table coefficient column; our page/JSON |
| S6 | Summary row: School / Cast time / Range / Cost / Dispel type | Cast time 1.5 s, cooldown, duration, GCD, range, cost 25 Mana present; **School and Dispel type absent** | `cast_time_ms`, `cooldown_ms`, `duration_ms`, `gcd_ms`, ranges, `power_cost` present; no school/dispel | GAP-YELLOW (partial) | `/spell/116` summary row; our page fields; JSON keys |
| S7 | "Items with this effect" | Missing | No cross-reference field | GAP-YELLOW | `/spell/116` h2; our page; JSON |
| S8 | Taught-by / trainer records | Present: 2 rows, NPC 3047/4568, cost 6:90c, Rank 1, source `world:eglink` build 71542, honest "annotation, not a complete census" | `taught_by` 2 entries with `source_layer`, `taught_by_total` 2 | ALREADY-PARITY | our page table; JSON |
| S9 | Per-field provenance + diff vs Classic Era | Present and strong: layer/build/source/raw per field, diff status vs Era 1.15.9.71313 | `provenance` per field with build/layer/source/status/caveat | ALREADY-PARITY (us exceeds) | our page provenance drawer; JSON |
| S10 | Site chrome: Top resources, Trending now, News/events, Calendar, Spotlights | Absent | n/a | BY-DESIGN-NO-COPY | `/spell/116` chrome; our page chrome (site template differs; not entity data) |
| S11 | Per-rank diff vs Classic — 10 of 11 ranks less damage; Rank 11 457–493 vs 515–555 | **Wrong/stale:** page says "Diff status: unchanged" | `diff_verdict` "unchanged"; no per-rank diff | **GAP-RED** | `/spell/116` rank-diff summary ("Less damage (10 of 11 ranks)") and Rank 11 row; our page provenance header; JSON `diff_verdict` |

### 4.2 Item 3090 (Tome of Frostbolt)

| # | Blueprint block/column | Our HTML | Our API (`/api/v1/items/3090`) | Class | Evidence |
|---|---|---|---|---|---|
| I1 | Name, type, level, classes, slot, buy/sell | Present: Common, ilvl 4, req 4, non-equippable, 40c/10c, Mage | 9 fields incl. quality/ilvl/req/inventory_type/prices/icon/allowable_class | ALREADY-PARITY | `/item/3090` header; our page; JSON |
| I2 | **"Use:" resolved effect text** — `17 to 20` Frost damage, 40%, 5 sec | **Missing.** No use/effect text at all | No description/effects field | **GAP-RED** | `/item/3090` "Use:" paragraph; our page fields; JSON |
| I3 | **"Teaches Frostbolt (Rank 1)"** effect + link | Missing | No effect/links | **GAP-RED** | `/item/3090` quote line; our page; JSON |
| I4 | "Changes from Classic Era" — effects in Classic Era: spell 478 not in Forever | Partial: diff status "unchanged" + per-field provenance, but no Classic-counterpart block | `diff_verdict` "unchanged"; no per-field Classic values in this payload | GAP-YELLOW | `/item/3090` "Changes from Classic Era"; our page provenance; JSON `diff_verdict` |
| I5 | "Where to get it" ("Not known yet") | Partial: "Sources: No item-source rows recorded" + "Source map: No verified world:questie source positions…" — honest, but not a where-to-get block | No source/where-to-get field | GAP-YELLOW | `/item/3090` "Where to get it"; our page source map; JSON |
| I6 | "Raw data" extraction line (build 71619, read 2026-12-28) | Partial: build label present; no read/extraction date line | `build.version` 71619; `exported_at` null | GAP-YELLOW | `/item/3090` Raw data; our page build label; JSON build |
| I7 | 3D model / model coverage | Present as an extra: "no model in this client export", install-wide check pending, manifest 1,473/1,500 | n/a | ALREADY-PARITY (extra) | our page 3D model block |
| I8 | "Get this data from the API" + JSON | Present: JSON link | JSON endpoint | ALREADY-PARITY | `/item/3090` JSON link; our page |
| I9 | Site chrome (Top resources, Trending, News, Calendar) | Absent | n/a | BY-DESIGN-NO-COPY | `/item/3090` chrome; our page chrome |

### 4.3 Quest 8949

| # | Blueprint block/column | Our HTML | Our API (`/api/v1/quests/8949`) | Class | Evidence |
|---|---|---|---|---|---|
| Q1 | "At a glance": level, min level, giver, chain membership | Partial: level 60, min 58, type dungeon 81, zone, objective, description, given/finished by, prereqs; **no at-a-glance giver/chain summary** | `level`, `min_level`, `givers`, `prereq`, `chain` present | GAP-YELLOW | `/quest/…` "At a glance"; our page fields; JSON |
| Q2 | "How to complete": 1 pick up / 2 objectives / 3 hand in, with monsters | Present: Quest steps with Pick up / Objectives / Turn in, layer + map links | `steps`, `typed_objectives`, `map_pins` | ALREADY-PARITY | `/quest/…` how-to-complete; our page Quest steps; JSON |
| Q3 | Quest text (seen in Forever) + objective | Present: Description dialogue + Objective + typed objectives | `description`, `objective_text`, `typed_objectives` | ALREADY-PARITY | `/quest/…` quest text; our page; JSON |
| Q4 | Rewards with player confirmation ("seen in Forever · 11 players · confirmed") | Partial: Rewards choose one + `Sources: item_rewards world:polestar`; **no confirmation counts** | `quest_rewards`, `item_rewards` | GAP-YELLOW | `/quest/…` rewards header; our page Rewards; JSON |
| Q5 | Drop chances per monster with sample counts (e.g. 70% over 128 corpses) | Missing | No drop fields | GAP-YELLOW | `/quest/…` drop-chance list; our page; JSON |
| Q6 | Earlier quests / following quests (full lists) | Partial: single previous-prerequisite and next quest; no earlier/following lists | `chain` (previous_total/next_total) | GAP-YELLOW | `/quest/…` earlier/following; our page Quest chain; JSON |
| Q7 | "Who can use the reward gear" | Missing | No class/reward-eligibility block | GAP-YELLOW | `/quest/…` heading; our page; JSON |
| Q8 | Chain checklist (local ticks) | Present: 0 of 3 ticked, JS-off note | n/a | ALREADY-PARITY | our page Chain checklist |
| Q9 | Per-field provenance + diff | Present and strong | `provenance` per field | ALREADY-PARITY | our page; JSON |
| Q10 | Site chrome | Absent | n/a | BY-DESIGN-NO-COPY | `/quest/…` chrome; our page chrome |

### 4.4 Dungeon 2994 (Alcaz Prison)

| # | Blueprint block/column | Our HTML | Our API (`/api/v1/dungeons/2994`) | Class | Evidence |
|---|---|---|---|---|---|
| D1 | Getting there + entrance map | Present: Getting there, Entrance map | `entrance`, `dungeon_zones`, `zone_*` | ALREADY-PARITY | `/dungeon/…` Getting there; our page; JSON |
| D2 | Bosses (5 named encounters) | Present: Encounters | `encounter_count`, `encounters` | ALREADY-PARITY | `/dungeon/…` Bosses; our page Encounters; JSON |
| D3 | Loot from the dungeon | Present: Loot and item sources (community layers) | `loot_sources`, `loot_sources_total` | ALREADY-PARITY | `/dungeon/…` Loot; our page Loot; JSON |
| D4 | "Who needs each drop" | Missing | No recipient/need field | GAP-YELLOW | `/dungeon/…` heading; our page; JSON |
| D5 | Quests linked (11) | Missing | No quest link field | GAP-YELLOW | `/dungeon/…` Quests list; our page; JSON |
| D6 | "Other dungeons for these levels" | Missing | No similar-instance field | GAP-YELLOW | `/dungeon/…` heading; our page; JSON |
| D7 | "Sources" (incl. "Not known yet") | Partial: Fields & provenance; no explicit Sources block | `provenance` per field | GAP-YELLOW | `/dungeon/…` Sources; our page Fields; JSON |
| D8 | Group-finder activities | Present (extra) | `group_finder_activities` | ALREADY-PARITY (extra) | our page; JSON |
| D9 | Instance type / level range / max players | Present | `instance_type`, `min_level`, `max_level_suggestion`, `max_players` | ALREADY-PARITY | our page; JSON |
| D10 | Site chrome | Absent | n/a | BY-DESIGN-NO-COPY | `/dungeon/…` chrome; our page chrome |

### 4.5 Item sets index (`/item-sets`)

| # | Blueprint block/column | Our HTML | Our API (`/api/v1/item-sets`) | Class | Evidence |
|---|---|---|---|---|---|
| X1 | Index of sets by class/type with filters | Present: 545 results, skill/class filters, Classic comparison (New 64 / Changed 78 / Unchanged 403) | `total` 545, `results`, `filters` | ALREADY-PARITY | `/sets` index; our `/item-sets`; JSON |
| X2 | Per-set detail pages | Not sampled | `/api/v1/itemsets` 404; `/api/v1/item-sets` is the list | OPEN — not a gap finding | card says sample set pages; no set detail fetched |
| X3 | Site chrome | Absent | n/a | BY-DESIGN-NO-COPY | `/sets` chrome; our page chrome |

### 4.6 Trainers index (`/trainers`)

| # | Blueprint block/column | Our HTML | Our API (`/api/v1/trainers`) | Class | Evidence |
|---|---|---|---|---|---|
| T1 | Category index: weapon skills + class trainers | Present: 423 union (15 EG, 222 class, 216 set, 21 class/set overlap, 9 EG/cjber overlap), tiers, zone, filters, source labels | `total` 423, `rows`, `groups`, `layers`, `attribution` | ALREADY-PARITY | `/trainers` index; our `/trainers`; JSON |
| T2 | Per-trainer links | Present (NPC links) | rows include NPC ids | ALREADY-PARITY | `/trainers` rows; `/npcs/198` spot check |
| T3 | Site chrome | Absent | n/a | BY-DESIGN-NO-COPY | `/trainers` chrome; our page chrome |

### 4.7 Class / talent (`/talents/mage` vs `/class/Mage/arcane`)

| # | Blueprint block/column | Our HTML | Our API | Class | Evidence |
|---|---|---|---|---|---|
| C1 | Class hub / talent calculator (planner, trees, order, ranks) | Present: "Mage — Talent Calculator", Talent planner, Arcane/Fire/Frost, Talent Order, Highest Trainable Ranks | Not sampled | ALREADY-PARITY (for the calculator) | `/class/Mage/arcane` talent/build sections; our `/talents/mage`; FEATURES §4 row 163 |
| C2 | Class **guide** (stat priority, opener, single/multiple target, cooldowns, key talents, abilities, what Forever changed, tips, builds, simulator) | Missing | Not sampled | BY-DESIGN-NO-COPY for guide scope — FEATURES §4 row 163 marks `/classes`, `/guides`, `/tier-lists`, `/veterans` **skip/wait-for-data**; the talent calculator itself is our surface | `/class/Mage/arcane` guide headings; FEATURES §4 row 163; our `/talents/mage` |
| C3 | Talent build / simulator data | Not sampled | Not sampled | OPEN — not a gap finding | — |
| C4 | Site chrome | Absent | n/a | BY-DESIGN-NO-COPY | `/class/Mage/arcane` chrome; our page chrome |

### 4.8 Professions (`/professions`)

| # | Blueprint block/column | Our HTML | Our API | Class | Evidence |
|---|---|---|---|---|---|
| P1 | Profession index/data | FDB `/professions` is a **nav shell** (links to classes/guides, no profession rows). Ours `/professions` returns **404**; nav does not link it (Professions & services → Trainers/Vendors) | Not sampled | BY-DESIGN-NO-COPY for content parity (blueprint carries no data); the 404 is noted as a dead URL but there is no parity target | `/professions` body; `curl` 404; our nav |
| P2 | Site chrome | n/a | n/a | BY-DESIGN-NO-COPY | — |

### 4.9 Matrix 1 tally

| Class | Rows |
|---|---|
| GAP-RED | S2, S3, S4, S11, I2, I3 = **6** |
| GAP-YELLOW | S1, S5, S6, S7, I4, I5, I6, Q1, Q4, Q5, Q6, Q7, D4, D5, D6, D7 = **16** |
| ALREADY-PARITY | S8, S9, I1, I7, I8, Q2, Q3, Q8, Q9, D1, D2, D3, D8, D9, X1, T1, T2, C1 = **18** |
| BY-DESIGN-NO-COPY | S10, I9, Q10, D10, X3, T3, C2, C4, P1, P2 = **10** |
| OPEN / not sampled | X2, C3 = **2** |

Total rows: 52. (T3 is site chrome, so it is BY-DESIGN, not parity; C2 is guide scope ruled out by FEATURES §4 row 163, so it is BY-DESIGN.)

---

## 5. Matrix 2 — held-but-unwired data assets

| # | Asset / pattern | What is held | What live surfaces do | Evidence | Class |
|---|---|---|---|---|---|
| 1 | `trainer_service` built eglink-only | 703 statements / 867 entries / 15 NPCs / 703 spells (EG Link); `annot:foreverdb.trainer` 506 rows / 1,811 Classic-Era `s` keys; `tspell` 1,882 rows | `trainer_service` shows EG Link rows only; Ask says "trainer services not recorded" for profession trainers; no ForeverDB addon trainer rows | `held_layers.go:290-322`; `TRAINER-ROOT-CAUSE-SWEEP-2026-12-27.md` §2; sidecar counts | GAP-RED (general pattern; Frostbolt fix is a sibling card — this batch does not duplicate it) |
| 2 | `annot:foreverdb-addon` 34 data tables imported but not consumed | Sidecar 35 tables / 82,588 rows total (82,531 data + 57 `import_meta`); artifact 160 tables | Zero readers; no server flag; not in oracle v1.4 inputs; not in live `statements` layers | `HELD-DATA-FEASIBILITY-2026-12-23.md` §1.1 row 6, §1.5; grep; statements inventory | GAP-RED (held depth with no path) |
| 3 | Import path silently drops 16 of 34 tables | 34 imported; 18 mapped; 16 counted but not emitted | No statements, no warning; report would overstate coverage | `foreverdb.go` `tableEntityKind` + `ToStatements`; sidecar counts for the 16 | GAP-YELLOW (bug in import reporting/emission) |
| 4 | 126 of 160 artifact tables never imported | 126 unimported, incl. `npc` 15,113 / `item` 32,349 / `spell` 33,176 / `quest` 6,356 / `iinfo` 19,470 | Unwired; some may duplicate client layers | `SOURCE-LANDSCAPE-2026-12-23.md` Appendix A; artifact counts | GAP-YELLOW (needs duplicate-vs-gap classification) |
| 5 | Pinned data 7 days stale vs newer release/tags | Pinned `c739c0ab`/`.302`/`0c26da72…`; newer `4d1999f`/`.359`/`6917e7d1…`; remote through `.364` | Served pages build 71619; held layer build 71542 (honest per-layer label) | `foreverdb.go` constants; sidecar meta; `git ls-remote --tags` | GAP-YELLOW (staleness is labeled, not silent; re-pin is an ops decision) |
| 6 | Layer label misattributes the source | Layer `annot:foreverdb-addon` | Would display "ForeverDB.net" attribution if surfaced | `foreverdb.go` `Layer`; `/about` disclaimer; `LICENSE-DATA.txt` | GAP-RED if surfaced as-is (wrong attribution) — fix before any wiring |
| 7 | `trainer` keys are Classic Era IDs, not Forever IDs | 1,811 `s` keys; 181 overlap Forever names, 1,806 overlap Classic Era | Cannot be unioned as spell IDs | `TRAINER-ROOT-CAUSE-SWEEP-2026-12-27.md` §2, §6.2 | GAP-YELLOW (needs explicit ID mapping) |

---

## 6. Prioritized fix batches

Shared hotspots: `head/internal/surfaces/records/records.go` + `records.templ` (generic record page), `head/internal/surfaces/apiv1/*`, `openapi.json` (regenerated, never hand-merged), and `head/cmd/notthott/main.go` (CLI wiring). **B1/B2/B3 all need a new section in the generic record template, so they share `records.go`/`records.templ` and must be sequential unless a refactor card splits the template first.** `openapi.json` is a shared hotspot: regenerate once per batch and let the orchestrator serialize commits; do not hand-merge. No batch touches `server.py`/router unless a new route is required (none here).

### B1 — Spell detail: Learned from, rank table, resolved effect (highest value, pure client data)

- **Files:** `head/internal/surfaces/records/spell_extra_fields.go` (new fields), `head/internal/surfaces/records/records.go` + `records.templ` (section), `head/internal/surfaces/apiv1/spell_detail_extra.go` (API fields), regenerate `openapi.json`.
- **Data:** client export `1.60.1.71619` (spell ranks/effects) + the pinned Era diff; attribution "Data from the WoW Forever client"; build `1.60.1.71619`.
- **Acceptance:** `/spells/116` shows a "Learned from" block naming the teaching item (3090) and an "All ranks vs Classic" table with 11 rank rows (Level, Forever range, Classic range, coefficient, Classic coefficient) and the per-rank diff verdict (10 of 11 ranks changed); the primary description resolves `17–20` / `40%` / `5 sec` or shows an explicit "not computed" state (never bare `[value]`); `/api/v1/spells/116` exposes the same fields; HTML==API==SQL counts; density budget not breached; no raw tokens in primary text.
- **Overlap:** touches `records.go`/`records.templ` with B2/B3 → serialize with them; `openapi.json` regenerate once.

### B2 — Item detail: Use/effect text, Teaches link, Classic changes block, extraction date

- **Files:** `head/internal/surfaces/records/item_diff_badges.go` (extend), `records.go`/`records.templ` (section), `head/internal/surfaces/apiv1/` item detail (fields), regenerate `openapi.json`.
- **Data:** client `1.60.1.71619` + Era diff; attribution "Data from the WoW Forever client".
- **Acceptance:** `/items/3090` shows the resolved "Use" text (`17–20`, `40%`, `5 sec`), a "Teaches Frostbolt (Rank 1)" link to spell 116, a "Changes from Classic Era" block naming the Classic counterpart (spell 478) or stating none, and an extraction date; API exposes the same; no raw tokens; no new third-party data.
- **Overlap:** same `records.go`/`records.templ` as B1/B3 → serialize; `openapi.json` shared.

### B3 — Quest detail: rewards confirmation, earlier/following lists, who-can-use, drop chances

- **Files (B3a, no new data):** `records.go`/`records.templ`, `head/internal/surfaces/records/quest_chain_steps.go`, `head/internal/surfaces/records/w7_rewards_npc_quests.go`, `head/internal/surfaces/apiv1/quest_steps_chain.go`, regenerate `openapi.json`.
- **Acceptance B3a:** `/quests/8949` shows earlier/following quest lists (not just one prev/next), a "who can use the reward gear" block from existing reward/class data, and reward confirmation counts only where a held source exists — otherwise an explicit "no player-confirmed count" (never a fabricated number).
- **B3b (depends on B4):** drop chances per monster with sample counts from the held drop layer; if B4 does not wire `drop`, B3b is **out of scope** for this slice.
- **Overlap:** same template as B1/B2 → serialize; `openapi.json` shared.

### B4 — Wire `annot:foreverfraddons-addon` into a real serving path (or oracle input)

- **Decision first:** this is a data-precedence/oracle-input change (ORACLE.md rules bump + PLAN §17) **or** a direct page read with an explicit layer label. It is not a plain bender card until the owner/rules owner picks one.
- **Files (direct-read option):** new `head/internal/surfaces/records/item_craft.go` (recipe/skt/smake/rmade), `head/internal/surfaces/records/travel_costs.go` (ftime/tcost), `records.go`/`records.templ` sections, `head/internal/surfaces/apiv1/` fields, regenerate `openapi.json`.
- **Files (oracle option):** `head/internal/pipeline/oracle/held_layers.go` (addX), `head/internal/oracle2/layers_held.go`, ORACLE.md rules bump, PLAN §17.
- **Data:** sidecar `annot-foreverdb-c739c0ab.sqlite`, target `1.60.1.71542`, artifact hash `0c26da72…`; attribution "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)"; show the layer target build; never silently mix Classic.
- **Acceptance:** the chosen tables render with layer + target build + attribution; HTML==API==SQL; no duplicate GUIDs; no silent zero/unknown (0 = unknown for `iprice`, rate unknown for `drop` per the held-data doc); density budget; a rollback path (feature flag or new layer read) if the value is wrong.
- **Overlap:** `records.go`/`records.templ` with B1–B3; `openapi.json` shared; oracle option touches ORACLE.md (owner/rules gate).

### B5 — `trainer_service` general mapping (does not duplicate the Frostbolt fix)

- **Files:** `head/internal/pipeline/oracle/held_layers.go` (build/merge), `head/internal/oracle2/trainer_api.go` (read path), a new Classic→Forever ID map under `head/internal/pipeline/foreverdb/` (or an existing mapping helper), `oracle_trainer_services` build.
- **Data:** `annot:foreverdb.trainer` (506 rows / 1,811 Classic-Era `s` keys) + `tspell` (1,882); EG Link 703/867/15 kept as the baseline; attribution foreverfraddons/forever-db; target 71542.
- **Acceptance:** only mapped rows enter `trainer_service`; 0 unmapped keys treated as spell IDs; existing 703 EG Link rows unchanged (no regression); `/api/v1/spells/{id}` `taught_by` equals SQL for a sample incl. 116; Ask trainer intent matches; dedupe rule documented; no raw `s` keys shown.
- **Overlap:** `oracle2/trainer_api.go` only (B5); does not touch `records.go` unless a page section is added. Sibling bender card owns the Frostbolt-specific fix — coordinate in comments, do not redo it.

### B6 — Layer label/attribution correction + stale-pin refresh prep

- **Files:** `head/internal/pipeline/foreverdb/foreverdb.go` (`Layer` constant/alias), `scripts/verify_annot_vendor_layer2.sh` (heading), `THIRD_PARTY-NOTICES.md`, any docs that repeat the label.
- **Acceptance:** label and notices all say foreverfraddons/forever-db; old label kept as an explicit alias/migration note; import constants ready for `v2026.12.29.364`/data `6917e7d1…` but **not applied** until the owner re-pins; verification passes on the pinned sidecar.
- **Overlap:** no `records.go`/API; touches notices (global) — coordinate with any THIRD_PARTY-NOTICES editor.

---

## 7. What this audit does not do / open decisions / smallest first slice

**Does not do:** code/test/CSV edits, DB writes, deploys, PRs/merges, kanban cards, key bypass, bulk downloads, or sampling of unsampled pages (NPC/zone/set-detail/talent-build). Counts are as of the pinned deploy `3040760`; a redeploy can change page renderings without changing data.

**Open decisions (owner/rules owner must rule):**

1. **B4 route:** oracle v1.5 input (rules bump) vs direct page read. This decides the precedence and the label.
2. **Layer rename:** `annot:foreverdb-addon` → `annot:foreverfraddons-addon` with alias, or keep and correct only UI attribution.
3. **Re-pin:** move from `v2026.12.22.302`/`0c26da72…` to `v2026.12.29.364`/`6917e7d1…` (or later) — an ops/spend decision, not a code change.
4. **Class guides:** keep FEATURES §4's skip/wait-for-data, or promote `/guides` into scope (the blueprint's `/class/Mage/arcane` is a full guide).
5. **Drop chances on quest pages:** in scope (needs B4 wiring + sample-count honesty) or out of scope for this slice.

**Smallest first slice:** a single proof card for **B1-S2/S3/S11 on spell 116 only** — add "Learned from" (item 3090), the 11-row "All ranks vs Classic" table, and the per-rank diff verdict (10 of 11 ranks changed) to `/spells/116` and `/api/v1/spells/116`, using only client `1.60.1.71619` + the pinned Era diff, with HTML==API==SQL and density checks. It proves the template/section pattern and the data path without touching the unwired layers, the trainer mapping, or the stale pin. If that lands, B1 expands to the full spell surface, then B2, then B3a, then B4/B5.

---

## 8. Metadata

- `doc_path`: `docs/audits/FOREVERDB-BLUEPRINT-AUDIT-2026-12-29.md`
- `candidate_sha`: final head recorded in the completion metadata (this file is committed by explicit path; see `git log -1 -- docs/audits/FOREVERDB-BLUEPRINT-AUDIT-2026-12-29.md`)
- `counts`: {"red": 6, "yellow": 16, "already_parity": 18, "by_design": 10, "unwired_tables": 16}