# Blueprint: Wave-2 non-Wowhead Oracle fill — `foreverfraddons` 4d1999f + AllTheThings MIT Forever zones

**Anchor** — date 2026-12-29 · owner-facing blueprint (fry) · no code changes · read-only against prod PG.
**Product** — Notthott / ForeverDB.net, Oracle v1.6.1 synthesis in flight (`t_43f195b6`), client pin 1.60.1.71619 (71542 read-only rollback), enUS, Forever flavor.
**Sources** — `foreverfraddons/forever-db` commit `4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381` (manifest data hash `6917e7d13e4248ed`, slice build 2026-12-29, sha256 `03146a90c9259b1ea8988f79e495963dd3d54538bfc51bc0df2fc24d09b909dd`, 6.5 MB) and AllTheThings commit `b243030ea931817bbe5f75a57180b89b5cabe387` (MIT), Forever sources under `.contrib/.db/forever/`.
**Prod DB** — `oracle_v3_trainer_p0_0bffa62a` (read-only sessions).
**Deliverable** — this file only. No code, no `ORACLE.md`, no CSVs, no other docs. No cards created. No push.

**Verdict up front.** Wave 2 has real, measurable volume in three places — vend item sources (3,849 items / 18,721 vendor pairs), quest item-starters (719 items / 701 quests) and ATT zone coordinates/quest givers (4,141 quest calls / 1,873 NPC calls) — but it is **not** a drop-in import. Three join-validity gates dominate the design: (a) `drop` carries 2,040 item IDs that prod does not hold as items and 7,369 NPC keys that are not in the `npc` table, so unmapped records must be filtered, not converted; (b) `start` has 242 item IDs absent from prod's 32,104 item entities; (c) the ffdb trainer table and prod `trainer_service` share **zero** (NPC, spell) pairs, so a trainer addendum cannot be sized as a delta until that zero is explained. `qrw` money is **not** a usable fill source (3,367 of 4,303 rows are 0; 343 disagreements with prod, all but a handful qrw=0 vs prod>0). ATT vendor stock is **not** in the Forever zone data at all (`g` appears 0 times), so vend stays ffdb's job.

---

## 1. Source & licence matrix

### 1.1 `foreverfraddons` 4d1999f slice (`kv(tbl, entity_key, value_json)`)

Attribution string from the slice's own `import_meta` (quoted exactly, it is the slice's, not mine):

```
Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)
```

with `source_repo=https://github.com/foreverfraddons/forever-db`, `pinned_commit=4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381`, `manifest_data_hash=6917e7d13e4248ed`, `slice_build=2026-12-29`, `target_build=1.60.1.71542 (slice meta build 2026-12-29)`, `license_file=LICENSE-DATA.txt`.

| table | rows | key shape | decoded value fields | notes / measured quirks |
|---|---|---|---|---|
| `vend` | 3,849 | item id → **array of vendor NPC ids** | `[npc, npc, ...]` | 3,576 non-empty arrays, **273 empty arrays**, 1,181 distinct NPCs, 18,721 (item,npc) pairs, max 217 NPCs on one item (so the README's "cut at 30 per item" applies to the published addon, not this slice). Item `16` has **no row at all**; item `10284` has 25. All 3,849 item ids exist in prod's 32,104 item entities. |
| `drop` | 11,369 | NPC id → **flat array of alternating item,chance** | `[item, chance, item, chance, …]` | every value is even-length (0 malformed); 185,508 (npc,item) pairs, 0 item-0 pairs, 24,211 pairs with chance 0 (README: `0` = known to drop there, rate unknown); 7,369 NPC keys are **not** in the `npc` table; 5,943 distinct items, of which 3,903 exist in prod and 2,040 do not. |
| `start` | 719 | item id → **quest id (scalar)** | `item → quest` | 719 items map to 701 distinct quests (18 quests have 2+ item starters); `6497 → 1` verified; 477 item ids exist in prod, 242 do not. |
| `qrw` | 4,303 | quest id → reward shape (see 2.2) | see 2.2 | 4 shape classes; money 0 in 3,367 rows; carries **item ids without counts** and choice/fixed grouping. |
| `trainer` | 507 | NPC id → `{cl, t, s:{spell:[cost, skill, skillValue, level]}}` | 30,274 (npc,spell) pairs, 1,933 distinct spells, 507 NPCs | `t`: 2=259, 0=224, 3=15, 1=8, null=1. |
| `tspell` | 1,882 | spell id → `{learn, item, n}` | 1,878 distinct `learn`, 470 distinct `item` | 4 duplicate `learn` keys. |
| `trn` | 30 | NPC id → **name-keyed** map | recipe NPCs: item name → `[cost, 0, skill, level]`; spell NPCs: spell name → `{rank: cost}` | **names, not ids** — needs a name→id resolution step before any edge can be built. |
| `nspell` | 3,861 | NPC id → `{spell: [flags, min, max]}` | 2,382 distinct spells | cast/emphasis data, not training. |
| `nsvc` | 3,488 | NPC id → flag string | `q` 1,644 · `tq` 414 · `vq` 359 · `v` 317 · `vr` 299 · `t` 165 · `f` 55 · `viq` 45 | service flags; `t` (trainer) on 165 NPCs. |
| `vlim` | 296 | NPC id → `{item:[count, seconds]}` | limited-stock restock | fill-only for stock, never for price. |
| `vp` | 687 | NPC id → `{item:[price, …]}` | observed prices | fill-only, never overrides client `buy_price`. |
| `recipe` | 2,255 | recipe spell id → `{y,t,s,r,m,l,g,re}` | `re` = `{item: qty}` reagents | out of scope for this wave (no card). |
| `qg` / `qe` | 5,743 / 6,113 | quest id → `[creature/object refs]` | givers / enders | dedup baseline vs ffdb `start` and ATT. |
| `npc` | 15,119 | NPC id → `{1:name,3:minLv,4:maxLv,5:flags}` | — | 4 of the 4 new Forever NPC ids live here. |
| `meta` | 15 | key → value | build/chainPrereqs/combed/… | **no `sourceList` table in this slice**; attribution comes from `import_meta` (1.1). |

**`src_badge` / `src_masks`: NOT PRESENT in this slice.** Measured: 0 rows in `kv` whose `value_json` contains `src_mask`, 0 containing `"src"`. The README documents `src` (which source has each entry) only for `ForeverDB_Full` (uncapped drops + `src`), which this slice is not. Consequence for this wave: **per-row `src_badge` provenance is unavailable**, so the brief must not claim a bit table (`SRC_DROP` bit 32 etc.) — the card's premise is contradicted by the pinned artifact and is recorded here as an open decision (§4, O3) rather than invented.

**CC BY-SA vs GPL on `drop`.** Because `src`/badges are absent, the slice cannot say which `drop` records carry `Drop Tables` CC BY-SA 4.0 versus GPL-3.0. Serving labels must therefore use the slice-level attribution string (1.1) and **must not** tag individual drop rows CC BY-SA 4.0. This is a factual limitation, not a legal conclusion.

### 1.2 AllTheThings MIT Forever sources

`MIT — Source: AllTheThings (MIT), commit b243030ea931817bbe5f75a57180b89b5cabe387`. Forever data: `.contrib/.db/forever/zones/kalimdor/*.lua` (25 files), `.contrib/.db/forever/zones/eastern kingdoms/*.lua` (29), plus 2 root files (`zephras isle.lua`, `common vendor items.lua`) = **56 zone files** (the card's 23/28 counts were low). No attribution string beyond the MIT license is required by the upstream; the repo keeps its own NOTICE.

---

## 2. Measured fill opportunities vs current prod

### 2.1 Item acquisition (`vend`, `vp`, `vlim`, `drop`)

Current prod baseline (exact SQL, run read-only):

```sql
-- item_source rows and items
SELECT property, count(*), count(DISTINCT entity_id) FROM statements
 WHERE kind='item_source' GROUP BY 1 ORDER BY 2 DESC;
-- result: designed 1774/1774 · recorded 773/773 · recorded_base_sources 773/773
--         chance 516/121 (121 items carry multiple chance rows)
SELECT count(DISTINCT entity_id) FROM statements WHERE kind='item_source';  -- 2379
```

So the current item-source surface is **2,379 distinct items / 3,063 rows** across two properties (`designed` = world:polestar design layer, `recorded` = world:eglink loot), plus a `chance` property for multi-source rows. The prod layer inventory also carries `community:foreverdb` (15,829 rows) — the B6 foreverdb-addon data — so ffdb is a **third** acquisition source, not a replacement.

Fill envelope, all measured on the slice:

| source | distinct items | distinct NPCs | (item,NPC) pairs | join-valid against prod item entities | usable today? |
|---|---|---|---|---|---|
| `vend` (non-empty) | 3,576 | 1,181 | 18,721 | **3,849/3,849 items exist** (all of `vend`) | yes — cleanest source |
| `vp` (observed prices) | 687 NPC keys | — | — | not item-keyed (NPC→item) | fill-only price |
| `vlim` (limited stock) | 296 NPC keys | — | — | not item-keyed | fill-only stock |
| `drop` | 5,943 | 11,369 NPC keys | 185,508 | **3,903 items exist, 2,040 do not**; 7,369 NPC keys not in `npc` | only the filtered subset |

**Design consequence (the core of this wave).** `vend` is safe to wire as an acquisition edge for all 3,849 items because every item id resolves. `drop` must be filtered three ways before any edge: item id must exist in prod items (drops 2,040 unknown ids), NPC key must exist in `npc` (drops 7,369 unknown NPCs), and the README's rule that unmapped records must not become item edges blindly must be enforced as an explicit filter, not a silent join. Zero-chance pairs (24,211) are "known to drop, rate unknown" — they may create an edge with no rate, but should not be presented as a rate.

`vend` and `vp` are **different domains**: `vend` is a set of vendor NPCs per item (no price), `vp` is observed prices per NPC per item. `vlim` is restock count/time. They must not be merged into one `vendor` value; the brief proposes separate properties (§3 O1).

Expected statement envelope (upper bound, not a promise): ≤3,849 new `item_source`-class vendor rows (one per item, or per (item,NPC) if the schema is pair-level — a decision, O1), plus ≤185,508 drop pairs before filtering, realistically the subset that passes the three gates (not yet computed end-to-end — that is the first card's measurement, not this blueprint's claim). Conflicts with `community:foreverdb`: unknown until the card diffs; the brief requires a conflicts-ledger entry per disagreement, never a silent override.

### 2.2 Quest domain (`start`, `qrw`)

`start` — 719 item→quest rows, 701 distinct quests. Prod has **no** item-starter property today (`quest` properties present: `givers` 5,889 items, `giver_npcs` 48, `money` 1,751, `item_rewards` 1,896; no `starter_items`/`item_starter`). So all 719 rows would be new statements, of which 477 items join to prod item entities and 242 do not. The join gate is mandatory: a starter item that prod does not hold as an item is not a usable edge. Verified example: item `6497` → quest `1` (matches the card's example; prod quest `1` exists as an entity).

`qrw` shape, measured by sampling all 4,303 rows:

| shape | rows | decoded meaning (inferred from cross-check) |
|---|---|---|
| array len 2 | 2,467 | `[money_copper, xp]` |
| array len 3 | 516 | `[money_copper, xp, <item id>]` (one reward item) |
| array len 4 | 54 | `[money_copper, xp, [choice ids…], [fixed ids…]]` |
| object `{"1","2","4"}` | 1,266 | `{1: money_copper, 2: xp, 4: [fixed item ids…]}` (no choice group) |

Worked decode, quest `103`: prod `money=600`, prod `item_rewards = [{118,choice,3},{2455,choice,3},{955,item,1},{1180,item,1}]`; ffdb `qrw[103] = [600,1150,[2455,118],[955,1180]]`. The **item-id sets match exactly** (choice group {2455,118}, fixed group {955,1180}) and money matches (600); counts (3/3/1/1) are **not** carried in ffdb. So `qrw` is a reliable money+item-id+choice/fixed source and an unreliable count source.

`qrw` money vs prod `money` (exact method: dump all prod `quest.money` to CSV, join on quest id, compare first element):

- prod money rows: 1,751 · overlapping quests: 1,223 · **agree 880** · **disagree 343** · prod-only 528 · qrw-only 3,080.
- The 343 disagreements are overwhelmingly ffdb money = 0 where prod has a value (e.g. quest 10: prod 6,600 / ffdb 0; quest 1125: 13,419 / 0; quest 162: 9,263 / 0). ffdb money = 0 in **3,367 of 4,303** rows overall.
- Fill candidates (ffdb money > 0 on a prod quest with no money row): **3**.

**Conclusion: `qrw.money` is not a fill source.** Rule for the wave: use `qrw` for (a) quest item rewards where prod has no `item_rewards` and (b) XP where ffdb carries a nonzero value; do **not** emit a `money` statement from a 0, and do not overwrite a prod money value. That single rule removes the 343-disagreement class by construction.

Item-reward counts: ffdb carries ids only; prod already carries counts for 1,896 quests. The wave may therefore only add `item_rewards` for quests prod lacks, and must take counts from prod/another held source where available — never invent counts from ffdb.

Dedup vs existing relations: `qg`/`qe` (5,743/6,113) are giver/ender refs; `quest_relation` (3,320) is chain/exclusivity. `start` is an **item** starter and must be stored in a distinct property (`starter_items`), never folded into `givers` (which would fake NPC givers — the card's house rule, and it matches ATT's `qs` handling below).

### 2.3 Trainer extras (`trainer`, `tspell`, `trn`, `nspell`, `nsvc`)

Current prod trainer surface: `kind='trainer_service'`, 2,744 rows = 1,372 `trainers` + 1,372 `synthesis`, all layer `oracle:synth-trainer` / `trainer-synthesis-v1.6`, 29,016 (npc,spell) pairs across 1,372 spells. This is the surface `t_43f195b6` is rewriting to v1.6.1 (per-NPC `annot:foreverfraddons` + `world:eglink`, no `reference:wowhead-forever`, no `annot:cjber` inference).

Measured ffdb↔prod overlap:

| metric | value |
|---|---|
| ffdb `trainer` (npc,spell) pairs | 30,274 over 507 NPCs / 1,933 spells |
| prod `trainer_service` pairs | 29,016 over 1,372 spells |
| spells in both | **39** / 1,933 |
| (npc,spell) pairs in both | **0** |
| ffdb pairs not in prod | 30,274 |
| prod pairs not in ffdb | 29,016 |
| 4 new Forever NPCs (246797/251379/252373/254086) in ffdb `npc` | all 4 |
| … in ffdb `trainer`/`trn`/`tspell`/`nspell`/`nsvc` | **none** |
| … in prod `npc` entities | all 4 |
| … as prod trainers | **none** |

The zero pair-overlap with only 39 shared spell ids is a red flag, not a result: either the two sides use different id namespaces (server template vs client spell ids) or the sources genuinely disagree. **No trainer addendum card may claim a delta count until a bender/amy measurement resolves this.** What is already safe: the 4 new NPCs are held as NPCs in both sources and are trainers in neither, so they add no trainer edges in this wave — the card's expected "extra NPC rows for spells 116/205/5143/591" is **0 delta** on the evidence.

`trn` (30 NPCs) is **name-keyed**, not id-keyed: recipe NPCs map item names → `[cost, 0, skill, level]`, spell NPCs map spell names → `{rank: cost}`. It cannot be joined to `trainer` without a name→id pass, and its 30 NPCs do not include the 4 new ids. Recommendation: **do not import `trn` in Wave 2**; it is a resolver project, not a data-fill project (§5).

`nspell` (3,861 NPCs / 2,382 spells) is cast data, not training; `nsvc` (3,488 NPCs; `t` on 165) is service flags. Neither produces trainer edges. `tspell` (1,882 rows) is the spell→item/learn map and is already the kind of table `trainer` feeds; no new edge class.

**Sequencing.** Any trainer work is sequenced AFTER `t_43f195b6` lands (v1.6.1), touches only `trainer_service` synthesis, and must not edit the files that card touches. If the zero-overlap is later shown to be an id-namespace artifact, the addendum is a separate small card with its own measurement gate.

### 2.4 AllTheThings MIT Forever zones

Counting method (reproducible; this is a lexical scanner, not a Lua interpreter — see limits): strip comments and long-bracket strings to spaces at equal length, then walk the text tracking paren/brace depth and a call stack; every `name(` whose first argument is a numeric literal is a block; the block's table argument is split at depth 0 to test for keys (`qg`, `qs`, `coord`, `g`…). Cross-checked against plain regex counts of `q(\s*\d+\s*,` / `n(\s*\d+\s*,`.

| metric | scanner | regex cross-check |
|---|---|---|
| zone `.lua` files | 56 | 56 (2 root + 25 Kalimdor + 29 Eastern Kingdoms) |
| `q(id, …)` quest calls | 4,141 | 4,138 with a trailing comma |
| `n(id, …)` NPC calls | 1,873 | 1,468 with comma + 640 single-argument |
| `r(id, …)` recipe calls | 23 | 15 with comma + 10 single-argument |
| `i(…)` item references | 5,345 | not separately counted |
| `qg` present | 3,589 | — |
| `qs` (item starter) present | 737 | — |
| `qi` / `qis` | 48 / 0 | — |
| `cr` / `crs` | 33 / 15 | — |
| `aqd` / `hqd` | 17 / 0 | — |
| `coord` present on quests | 460 | — |
| `sourceQuest` present | 3,936 | — |
| `coord` present on NPCs | 1,688 | — |
| vendor key `g` on NPCs | **0** | raw grep `g = {` → 0 |
| `r` under an NPC block | 3 | — |
| `r` under a `prof` block | 20 | — |

Raw greps that anchor the table: `coord =` 6,079 occurrences; `n(<digits>)` single-argument 640; `r(<digits>)` single-argument 10.

**Interpretation.** ATT's Forever zone data is strong on *where* and *who*: 4,141 quest declarations, 1,873 NPC declarations, 1,688 NPCs with a map coordinate, 737 item-starting quests (`qs`) — exactly the property the card says must never become a fake NPC giver. It carries **no vendor stock** (`g` absent), so ATT cannot fill vend; it is a quest-giver/coordinate source, not a vendor source. Only 3 `r` calls sit under an NPC (trainer recipes taught) vs 20 under `prof` (profession-rank trainer groups), which matches the README's `prank` shape (profession → rank → NPCs) rather than per-NPC recipe lists.

`MAP.*` constants (`.config/constants/maps.lua`): `KALIMDOR = 1414`, `EASTERN_KINGDOMS = 1415`, `THOUSAND_NEEDLES = 1441`; 93 map entries total. These are **map ids**, not uiMap ids; the brief records them as measured constants and leaves the map→uiMap conversion to the implementing card, which must cite the client's uiMap table rather than assume equality.

**Limits (stated so nobody over-reads the numbers).** The scanner's key detection uses a 4,000-char window per call, so a key far beyond that window in a very large block would be missed; it counts calls by numeric first argument, which includes any non-`q`/`n`/`r` numeric-id convention in these files; and it does not execute Lua, so dynamically built ids (`q(IDS[i], …)`) would be missed — none were seen, but that is an absence of evidence, not proof. The card owner must re-run the same script on the pinned commit and publish the per-class counts before any card claims a delta.

### 2.5 Wowhead cross-checks (3 lookups, one inconclusive)

Cached outside git in `/home/ian/notthott-data/qa-truth-cache/`; no prose copied; IDs/counts only.

| # | claim checked | source A | source B | result |
|---|---|---|---|---|
| 1 | item `10284` vendor list | ffdb `vend[10284]` = 25 NPC ids | Wowhead Forever item page = 25 distinct npc ids, **same set** | **PASS** (set equality, 25/25) |
| 2 | quest `103` reward items | ffdb `qrw[103]` = choice {2455,118}, fixed {955,1180} | Wowhead Forever quest 103 reward page contains item ids 118, 955, 1180, 2455 | **PASS** (id set matches; counts not claimed) |
| 3 | item `16` missing `vend` row | ffdb has no `vend` key for 16 | Wowhead URL returned a generic "Forever Items" index page, not an item page | **INCONCLUSIVE** — does not explain the missing row; the join-validity gate (§2.1) is the operative rule regardless |

Not run: a fourth lookup. The card allowed ≤6 and recommended ≤4; three were enough to exercise the pass/inconclusive paths, and the remaining claims in this brief are measured against prod or the slice, not against Wowhead.

---

## 3. Proposed bender card split (Wave 2)

Shared hotspots: `head/internal/pipeline/oracle/held_layers.go`, `head/internal/pipeline/oracle/oracle.go`, any `schema.sql`/`queries.go`, and `apiv1`/`records`/`askengine` if serving surfaces change. The plan keeps **one** serial registration slice and makes every other card file-disjoint.

**W2-1 — ffdb item sources + quest item-starters (serial, first).**
- Files (allowed): new `head/internal/pipeline/foreverdb/ffdb_source.go` (decode + gates + edges), `head/internal/pipeline/foreverdb/ffdb_test.go`; registration lines in `head/internal/pipeline/oracle/held_layers.go` (the only shared file, and only in this card); any schema/queries addition needed for the new properties.
- Lanes: owns `held_layers.go`; no other Wave 2 card may edit it.
- New properties (proposed, requires O1): `item_source` / `sold_by` (vendor NPC ids per item) and `quest` / `starter_items` (item ids per quest). Existing `item_source` properties stay `designed`/`recorded`/`chance`; vendor data must not overwrite them.
- ORACLE: ffdb is a community layer filling recorded first-party gaps; where prod `designed`/`recorded` already speak, the new vendor property is additive and any disagreement goes to the conflicts ledger. `rules_version` bump to `1.7` if the properties are new (owner/orchestrator decision, O2).
- Provenance strings: `Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)` + per-row layer `community:foreverfraddons`; ATT rows (W2-2) `MIT — Source: AllTheThings (MIT), commit b243030e`.
- Accuracy assertions (must hold or the card fails): all 3,849 `vend` items resolve to prod items; 0 edges emitted for the 2,040 unknown drop items; 0 edges for the 7,369 unknown NPC keys; `6497 → 1` present; 719 `start` rows → ≤719 statements with 477 join-valid; `qrw` never emits money when the ffdb value is 0 and never overwrites prod money; the 343-disagreement class produces zero statements.
- `db_rebuild_needed`: **true** → sidecar-preserving promotion + `canon-reprohash` + release index + systemd drop-in per the house drill.
- CSV impact: no CSV asset exists in-repo (`toolkit/notthott/data/` holds manifests/openapi only); any expected-CSV change is recorded by the orchestrator as a dated supersession record after amy verifies, never edited by the worker.

**W2-2 — ATT Forever zones: quest givers/item-starters + NPC coordinates (parallel to W2-1, no shared files).**
- Files (allowed): new `head/internal/pipeline/att/att_source.go` + test. **Must not** edit `held_layers.go`; it plugs into the registry W2-1 exposes (or, if W2-1 has not landed, it is gated on W2-1's registration commit).
- New properties (proposed): `quest` / `giver_items` (from `qs`, never `qg` when `qs` present) and `npc` / `map_coord` (percent + map id).
- ORACLE: MIT layer, additive; ATT `qg` dedupes against ffdb `qg`/`qe` and prod `quest.givers`; `qs` goes to `giver_items` only.
- Accuracy assertions: 4,141 quest calls / 1,873 NPC calls parsed on the pinned commit; 737 `qs` → `giver_items`; 0 `qs` rows written as NPC givers; 1,688 NPC coordinates; 0 vendor claims (no `g`); counts re-run by the card owner with the committed script before any delta claim.
- `db_rebuild_needed`: true (same promotion drill).
- CSV impact: as W2-1.

**W2-3 — trainer addendum (GATED, after `t_43f195b6` v1.6.1 lands).**
- Files: new `head/internal/pipeline/foreverdb/trainer_addendum.go` + test; edits only to the `trainer_service` synthesis path, and only after the v1.6.1 card's files are settled — coordinate in comments, do not blind-redo.
- Precondition (checkable first step): if v1.6.1 is not on `origin/main`, report and stop.
- Required measurement before any delta claim: explain the 0-pair / 39-spell overlap (id namespace vs data gap). If it is an artifact, the addendum may proceed with a corrected delta; if it is a real gap, the card ships per-NPC `annot:foreverfraddons` entries only where ffdb has a pair prod lacks.
- Accuracy assertions: 4 new NPCs remain non-trainers (0 edges); `trn` not imported unless a name→id resolver is shipped and measured; `nspell`/`nsvc` produce no trainer edges.
- `db_rebuild_needed`: true.

**Recommended sequencing.** W2-1 first (it owns the only shared file and establishes the property names and the gate helper). W2-2 in parallel only after W2-1 lands, because it needs the registry; if a second builder can be registered without touching `held_layers.go`, W2-2 may run concurrently from the start — the brief recommends the conservative serialized registration to avoid a hot-spot collision. W2-3 last and gated on v1.6.1.

**Hotspot coordination.** `t_712f5388` (records item_diff_badges/spell_base_values/spell_desc_export) is expected landed before Wave 2; W2-1/W2-2 must not touch `records`/`apiv1` at all. Any card that later needs a serving surface posts a coordination comment naming the sibling before editing.

---

## 4. Open decisions (an owner/orchestrator must rule)

- **O1 — vendor edge shape.** One row per (item, vendor NPC) (18,721 pairs for `vend`) or one row per item with an NPC array? Pair-level is more precise and matches `item_source`'s existing array-of-source shape; item-level is cheaper. Affects statement count by ~5×.
- **O2 — new property names + `rules_version`.** Proposed `sold_by` / `starter_items` / `giver_items` / `map_coord`. New properties need an ORACLE rules-version bump (1.7 or 1.7.1) and a History entry; this blueprint does not make that change.
- **O3 — `src_badge`/`src_masks` absent.** The pinned slice has no `src`/`src_mask` rows, so the README's bit table cannot be documented here. Decide whether Wave 2 uses the slice-level attribution only (recommended) or whether the full `ForeverDB_Full` export is acquired for badges.
- **O4 — zero-chance drops.** Whether 24,211 chance-0 pairs create rate-less edges or are held as "rate unknown" (recommended: edge without rate, never displayed as a rate).
- **O5 — trainer zero-overlap.** Owner/orchestrator to treat the 0-pair result as a measurement to explain, not as a fill; W2-3 stays gated until resolved.
- **O6 — `trn`.** Whether to fund a name→id resolver now or defer `trn` to a later wave (recommended: defer).

## 5. Deliberately NOT imported (measured evidence)

- **`drop` wholesale** — 2,040 item ids absent from prod, 7,369 NPC keys absent from `npc`, 24,211 zero-chance pairs. Unfiltered conversion would invent entities and edges.
- **`qrw.money`** — 0 in 3,367 rows; 343 disagreements with prod; 3 fill candidates. Not a money source.
- **`qrw` counts** — ffdb carries item ids without quantities; prod already carries counts for 1,896 quests. Inventing counts would be fabrication.
- **`trn`** — name-keyed, 30 NPCs, includes none of the 4 new ids; needs a resolver first.
- **ATT vendor stock** — `g` occurs 0 times; ATT cannot fill vend.
- **`recipe` / `qg` / `qe` / `nspell` / `nsvc`** — no new edge class in this wave; they are dedup baselines or out-of-scope domains.
- **Anything from Wowhead** — used only for the three numeric cross-checks in 2.5; it is not proposed as a serving layer and contributes no rows.

## 6. Smallest first slice

One card, one file, one measurement: **decode `vend` only** — 3,849 items / 3,576 non-empty arrays / 18,721 pairs, emit ≤1 vendor edge per (item,NPC) for items that exist in prod, emit 0 for everything else, and report the exact count of emitted/skipped rows with the skip reasons (unknown item, unknown NPC). That proves the decoder, the join gate and the provenance string on the cleanest source before `drop` or `start` adds the unknown-id classes. Acceptance: the 25/25 item-10284 set reproduces from the emitted edges; the 273 empty-array items produce 0 edges; no `drop` or `start` rows are read.

---

## Appendix A — method notes / reproducibility

- All sqlite reads: `sqlite3 -readonly` / `mode=ro` URI on `/home/ian/notthott-data/foreverfraddons-4d1999f.sqlite`; sha256 verified at task start.
- All prod reads: `psql -h /var/run/postgresql -U notthott -d oracle_v3_trainer_p0_0bffa62a` inside `SET default_transaction_read_only = on` (or `-c` single statements); no DDL, no temp tables left behind.
- Prod counts quoted: `statements` schema is `(guid, kind, entity_id, property, value_json, rank, layer, source, source_commit, target_build, retrieved_at)`; `item_source` properties are `designed`/`recorded`/`recorded_base_sources`/`chance`; `trainer_service` properties are `trainers`/`synthesis`; quest properties include `givers`, `giver_npcs`, `money`, `item_rewards`; `quest_relation` property is `relations`.
- ATT counting: the scanner masks comments/long strings, tracks paren depth and a call stack, and reads keys from the block's second top-level argument; the regex cross-check counts `q(\s*\d+\s*,` / `n(\s*\d+\s*,` / `r(\s*\d+\s*,`. Residual differences (4,141 vs 4,138; 1,873 vs 1,468+640; 23 vs 15+10) are single-argument or edge call forms and must be re-run by the card owner before any delta claim.
- Not measured, and not claimed: end-to-end statement deltas (no implementation ran), the 2,040/7,369/242 skip rates after full filtering (the gates are counted, the filtered output is not), and any ATT map→uiMap conversion.
