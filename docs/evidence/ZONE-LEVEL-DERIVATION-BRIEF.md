# ZONE-LEVEL-DERIVATION-BRIEF — zone level-range derivation methodology (D4=B)

**Status:** discovery brief for the implementation card (card to be cut after this lands).
**Base:** `origin/main` `75b426f` (2026-12-23). **Docs only:** this file is the only file written.
**Author:** fry (discovery scout). Every number below was re-derived read-only from the private DBs
this session; SQL and denominators are in §12.

---

## 0. Summary (one paragraph)

Owner ruling **D4=B** (`PLAN.md` §17, ruling commit `f040f64`) overrules the held-data brief's v1
plan (`docs/evidence/HELD-DATA-PARITY-BRIEF.md` §6.D): the 42-row `annot:cjber.zone_levels` set does **not** ship
alone — a wider derived set ships first, with the 42 held rows as anchors inside it. This brief
specifies the derivation: keyed on client `AreaTable` areas, aggregated over each area's
`ParentAreaID` subtree, from three derived sources — client `AreaTable.ExplorationLevel`, oracle
synthesized quest levels, and oracle synthesized NPC levels — ranked by a measured two-tier
precedence under the 42 anchors. On the pinned layers it produces **826 / 1,421 areas (58.1%)**,
including **131 / 131 resolved world-content areas (100%)**, with **179 conflict rows** in the
ledger; **595 / 1,421 areas (41.9%) stay `not available`** and are not padded. Every row carries
`derived` + method + formula + sample size + attribution; no row is presented as a client-stored
range and no row uses the word "estimate". The implementation lands as **rules v1.4** in
`ORACLE.md`, extending Parity Slice 0's `oracle_zone_levels` table.

---

## 1. Ruling, scope, and constraints

### 1.1 The ruling being executed

**D4 = B — zone level ranges derive wider first** (`PLAN.md` §17 "Held-data parity rulings D1–D5 —
ruled 2026-12-23", text in commit `f040f64b13ad4c9b5364d64d2db23c0a1ace3122fd8254d42ff274817760fa84`):

> "The 42-row held set does NOT ship as v1; a derivation methodology (client
> `AreaTable.ExplorationLevel` + world quest/NPC level aggregation, per-row `derived` + method +
> attribution labels) must be briefed and landed before the surface ships. The 42 held rows (40
> Warcraft Wiki facts + 2 ExplorationLevel) become anchors inside the derived set. Consequence: the
> zone-level-range FEATURES §5A row flips later, not sooner."

Note for the implementation card: at this brief's base `75b426f`, `f040f64` is **not** an ancestor
of `origin/main`; the ruling is cited from its commit. The card that edits `ORACLE.md` must re-read
`ORACLE.md` from disk first and record `ORACLE_RULES_VERSION` as it finds it (see §7.1).

### 1.2 What this brief decides

1. Sources + exact aggregation grain and formula per row, and precedence/conflict handling (§3–§4).
2. The per-row label/attribution vocabulary and display copy (§5).
3. The coverage target with denominators, and which areas stay `not available` and why (§6).
4. Oracle integration: rules-version call, `oracle_zone_levels` v1.4 schema, conflict rows,
   `oracle_meta` keys, and the FEATURES §5A line 376 flip criteria (§7–§8).
5. Smallest-first implementation slices with file-touch sets and checkable ACs (§9).

### 1.3 Constraints honoured

- **Docs only:** one file (`docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` at repo root); no code, no edits to
  `PLAN.md` / `ORACLE.md` / `GOAL.md` / `FEATURES.md` / `THIRD_PARTY-NOTICES.md`, no cards, no push.
- **Counts and IDs only.** No world-layer text values (no zone, NPC, quest or area names) appear
  here; examples are IDs and levels.
- **Client-capability rule (PLAN.md §19).** This brief makes **no** "client cannot provide X" claim.
  The statement that the pinned export's `AreaTable` stores a single scalar `ExplorationLevel` (not
  a min/max band) is an **export observation** (table.column, 1,421 rows; §2.3) and is labelled as
  such; no install-wide check was run here. If an install-wide check later finds a client-stored
  range field, the v1.4 precedence rationale must be re-measured (PLAN §19).
- **Licence posture** (`references/world-layer.md` lines 15–21): consume, never vendor; ship
  `THIRD_PARTY-NOTICES.md`; state the factual caveat at most once. Warcraft Wiki CC BY-SA 4.0
  (facts only) rows and the two client-derived anchor rows are already pinned in
  `THIRD_PARTY-NOTICES.md` lines 309–314; the cjber layer attribution is lines 319–328.
- **No legal-gate language** and no re-litigation of recorded owner risk decisions.

---

## 2. What exists today (measured this session)

### 2.1 Inputs and pins (read from each private DB's `import_meta` / `oracle_meta`)

| Input | Private DB (`/home/ian/notthott-data/`) | Pin | Build |
| --- | --- | --- | --- |
| Client export (live served) | `wowf-1.60.1.71619.sqlite` | build pin 1.60.1.71619 | served |
| Client export (oracle v1 input) | `wowf-1.60.1.71542.sqlite` | sha256 `102cabc0…` per `oracle_meta.inputs_json` | 1.60.1.71542 |
| World v2 (QuestieDB Forever) | `world-questie-5a68449a377a-v2.sqlite` | `5a68449a377a079b5266ded5ce8bcc132586de17` | target 1.60.1.69893 |
| Polestar `forever-db` | `world-polestar-2026.12.1.sqlite` | `data-v2026.12.1` / `ca47a794…` | target 1.60.1.71346 |
| EG Link | `world-eglink-36695d33.sqlite` | `36695d33…` | target 1.60.1.71542 |
| cjber annotation | `annot-cjber-2026-12-22.sqlite` | Tweaks `109698d4c5ecee59986edc5d12827778ea29ffdb` | target 1.60.1.71542 |
| Oracle (current live) | `oracle-v1-2026-12-23.sqlite` | `rules_version = "1"` | inputs as above |

**Build invariance of the client side (measured):** `AreaTable` has the same 1,421 IDs in 71542
and 71619 with **0 value differences** across `ID, ParentAreaID, ExplorationLevel, ContinentID`, and
`UiMapAssignment` is byte-identical between the two builds (61 rows, same `(UiMapID, AreaID)`
pairs; **0** `UiMapID`s map to more than one `AreaID`). The derivation result is therefore
identical at both pins; the row's `source_build` is the client build actually used by the oracle
build, and the drawer carries the live-served build gap.

### 2.2 The held 42-row anchor set (`annot:cjber.zone_levels`, re-derived)

- **42 rows / 42 distinct `UiMapID` → 42 distinct `AreaID`** via
  `AreaTable.ID` → `UiMapAssignment.UiMapID` (join direction: zone page `AreaID` →
  `UiMapAssignment.UiMapID` → `zone_levels.ui_map_id`). 42/42 `UiMapID`s exist in client `UiMap`.
- **40** `derivation = wiki_fact`, `label = warcraft_wiki_curated`, attribution verbatim
  `Warcraft Wiki CC BY-SA 4.0 (facts only) — https://warcraft.wiki.gg/wiki/Zones_by_level_(original)`
  (`THIRD_PARTY-NOTICES.md` lines 309–314). All 40 are top-level areas
  (`ParentAreaID = 0`), all 40 resolve in the 131 oracle world-content areas (§2.4), and none has
  `ExplorationLevel > 0` on its own row (40/40 have positive values only on descendants — §2.3).
- **2** `derivation = extracted_client`, `label = client_derived_exploration_levels`, attribution
  verbatim `AreaTable.ExplorationLevel min/max over subzones, build 1.60.1.71542`:
  `UiMapID` 2521 → `AreaID` 16593 range **3–12**; `UiMapID` 2548 → `AreaID` 16591 range **36–44**.
- Reproducible: for area 16593 the subtree has 23 positive `ExplorationLevel` values
  `[3,4,5,5,6,6,6,6,6,7,7,8,8,8,8,10,10,10,10,10,10,12,12]` → raw min/max **3–12**; for 16591,
  19 positive values → raw min/max **36–44**. Both anchors were produced by raw min–max over the
  subtree — not by any percentile rule.
- Ranges span 1–60. Examples by ID: 12 → 1–10; 44 → 15–25; 16593 → 3–12; 16591 → 36–44.

### 2.3 Client `AreaTable.ExplorationLevel` — measured coverage (export observation)

| Measure | 1,421 areas | of which top-level (192) | of which descendants (1,229) |
| --- | ---: | ---: | ---: |
| `ExplorationLevel > 0` (own row) | **706** (49.7%) | 13 (6.8%) | 693 (56.4%) |
| `ExplorationLevel = 0` | 714 | 179 | 535 |
| `ExplorationLevel = -1` | 1 (area 2521) | 0 | 1 |
| subtree has ≥1 positive value | **763** (53.7%) | 70 (36.5%) | 693 |
| subtree has exactly 1 positive value | 707 | — | — |

- Value distribution: min −1, max 63; positive values are a single scalar per area.
- `AreaTable.ContentTuningID` is non-zero on **28 / 1,421** areas; `UiMap` has 60 rows and **0**
  of them carry `ContentTuningID` (measured; consistent with `docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md`'s
  earlier export census). Neither field is a min/max range in the export.
- **On the 131 oracle world-content areas:** `ExplorationLevel > 0` on the own row for **25**
  (19.1%); subtree has a positive value for **68** (51.9%). Of the **89 non-anchor** world-content
  areas, only **26** have any positive value: 25 have exactly **1** and 1 has **5**; only **1**
  non-anchor area reaches 3+ positive subareas. In other words, multi-subarea
  `ExplorationLevel` signal is essentially the anchor set (39/40 wiki anchors have ≥3 positive
  descendants; the 40th has 2; the 2 client anchors have 23 and 19). This is why §4 treats
  `ExplorationLevel` as a range-capable source only when `n ≥ 3`.

### 2.4 World-content denominators — measured correction of "99 / 1,421"

`PAGES.md` (lines 17, 88–90, 124, 140) and `FEATURES.md` line 375 state **99 / 100 positive world
zone IDs resolve; 91 quest / 77 NPC / 74 object distinct zone IDs; 1,321 areas with no world
content**. Those figures were measured on the **v1** Questie import
(`world-questie-5a68449a377a.sqlite`), which reproduces exactly them (3,260 / 7,520 / 4,896
positive rows; 91 / 77 / 74 distinct zones; union 100; 99 resolve in `AreaTable`, missing 1585).
The **live** server now serves **v2** (`--world-db world-questie-5a68449a377a-v2.sqlite`), which
measures differently:

| Zone set | Distinct positive zone IDs | Resolve in `AreaTable` | Unresolvable IDs |
| --- | ---: | ---: | --- |
| world v2 quests | 90 | 90 | — |
| world v2 NPCs | 80 | 77 | 1585, 10073, 10074 |
| world v2 objects | 78 | 75 | 1585, 10073, 10089 |
| **world v2 union** | **102** | **98** | **1585, 10073, 10074, 10089** |
| oracle quests (v2 + Polestar/EG zone fill) | 126 | 126 | — |
| oracle NPCs | 80 | 77 | 1585, 10073, 10074 |
| oracle objects | 78 | 75 | 1585, 10073, 10089 |
| **oracle union** | **135** | **131** | **1585, 10073, 10074, 10089** |

- Resolved world-content areas: **98** (v2) and **131** (oracle; +33 areas from Polestar's quest
  layer: 18 top-level, 15 descendants). 101–104: `1585` (79 NPCs, 19 objects), `10073` (1 NPC,
  1 object), `10074` (3 NPCs), `10089` (1 object) have no `AreaTable` row and keep the existing
  `area_not_in_client_table` zone-page state.
- **The denominator this brief uses for "world-content zones" is the oracle's 131 resolved areas
  (135 zone IDs incl. the 4 unresolvable).** "1,421" is the client `AreaTable` page denominator.
  Write both denominators everywhere; do not carry the stale 99/100 into new copy.

### 2.5 Live surface today

- `/zones/{id}` and `/api/v1/zones/{id}` render client data + world lists; no level-range field or
  copy exists (measured in `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §3; route code `server.py:5690`
  `_zone_record` plus `zone_map.resolve_zone`). The zone-level work is additive.
- Live server process (measured): `--db wowf-1.60.1.71619.sqlite
  --world-db world-questie-5a68449a377a-v2.sqlite --oracle oracle-v1-2026-12-23.sqlite
  --eglink-db world-eglink-36695d33.sqlite --annot-db annot-cjber-2026-12-22.sqlite ...`.
  The oracle DB is already a server input, so extending the oracle table needs **no new flag**.

---

## 3. Source coverage table (measured, with denominators)

### 3.1 Areas × source

| Source | Coverage definition (on the area subtree) | 1,421 areas | 131 oracle world-content areas | 98 v2 resolved areas |
| --- | --- | ---: | ---: | ---: |
| `anchor_wiki` | 40 held Warcraft Wiki rows (AreaID via UiMapAssignment) | 40 (2.8%) | 40 (30.5%) | 40 (40.8%) |
| `anchor_client` | 2 held cjber ExplorationLevel rows | 2 (0.1%) | 2 (1.5%) | 0 |
| client `ExplorationLevel` | ≥1 positive value in subtree | 763 (53.7%) | 68 (51.9%) | 55 (56.1%) |
| oracle quest levels | ≥1 leveled quest in subtree (zone>0, level≥1) | 126 (8.9%) | 126 (96.2%) | 93 (94.9%) |
| oracle NPC levels | ≥1 leveled NPC in subtree (zone>0, level_min present) | 77 (5.4%) | 77 (58.8%) | 77 (78.6%) |
| **any source (derivable)** | union | **826 (58.1%)** | **131 (100%)** | **98 (100%)** |
| **none (not available)** | — | **595 (41.9%)** | **0** | **0** |

World-content zone IDs incl. unresolvable: oracle **131 / 135 (97.0%)**; v2 **98 / 102 (96.1%)**.
The 42 anchors are 42 / 131 (32.1%) of oracle world-content areas and 42 / 1,421 (3.0%) of all
areas. The old "42 / 1,421 = 3.0%" held-set coverage is retained as a sub-count, not the headline.

### 3.2 Observation counts behind the sources (measured)

- **Quest levels:** `oracle.quests` (6,362 rows) with `zone > 0` = 4,872; with `zone > 0` and
  `level IS NOT NULL` = 4,871; usable (level ≥ 1) = **4,862**. By `level_src` (usable):
  `world:questie` 3,260; `world:polestar` 1,440; `world:eglink` 162. By `zone_src` (usable):
  questie 3,260; polestar 1,442; eglink 160. One positive-zone quest has NULL level (3 quests
  overall: 1 in area 3217, 2 with no zone); 9 positive-zone quests carry level **0** (unleveled)
  and are excluded. 5 quests carry levels **61–65** (areas 2017, 1977, 2317) and are kept as
  recorded (no clamping). Quest level range 1–65.
- **NPC levels:** `oracle.npcs` rows with `zone > 0` = **7,911**; all 7,911 have `level_min`/
  `level_max` (range 1–63), all `level_src = world:questie`. Parsing check: `world-questie.npcs.level`
  text matches `^\d+(-\d+)?$` on **7,911 / 7,911** rows (0 failures) and equals the oracle
  `level_min`/`level_max` on **7,911 / 7,911** (0 differences).
- **Oracle vs raw world v2 for quests:** using `oracle.quests` (questie primary + Polestar/EG
  fill) covers 126 zones; using raw `world-questie` v2 quests covers 90 zones and leaves **20 of
  the 131** world-content areas without any range (IDs 77, 616, 2317, 3217, 16544, 16550, 16554,
  16560, 16597, 16606, 16611, 16620, 16651, 16732, 16842, 16848, 16871, 16919, 16941, 16985 → 111 /
  131 covered). The oracle synthesis is therefore required to hit the 131 / 131 target and is also
  what ORACLE.md principle 1 ("pages read the oracle") requires.
- **Bottom 4 (tier-2) low-n rows:** the 595 unavailable areas have **0** positive
  `ExplorationLevel` in their subtree, no oracle quest and no oracle NPC (74 top-level, 521
  descendants). Of those, 63 of 131 world-content areas have no ExplorationLevel, 54 have no NPC
  data, and 5 have no quest-based band.

---

## 4. Method — formula, thresholds, precedence

### 4.1 Grain and the "zone subtree"

- **Row grain:** one row per client `AreaTable.ID` (the zone page key). `ui_map_id` is filled via
  `AreaTable.ID` → `UiMapAssignment.UiMapID` when a unique mapping exists (0 multi-maps measured),
  else NULL.
- **Subtree:** an area's subtree = the area itself plus all descendants reachable through
  `AreaTable.ParentAreaID` (measured depths: 192 at depth 0, 1,228 at depth 1, 1 at depth 2; no
  orphan parents). A parent zone page aggregates content assigned to its descendants; a
  descendant page aggregates only its own subtree — never its parent or siblings.
- Rollup measured: 20 of 40 wiki-anchor areas have quests assigned to descendants (so subtree
  rollup is required for consistency); 0 anchors have NPCs assigned to descendants; on the 131
  areas, quest/NPC zone counts are unchanged by rollup (126 / 77 either way).

### 4.2 Per-source band construction

All percentile ranks use linear interpolation on the sorted sample and round **half-up**
(`floor(x + 0.5)`) to an integer; `min ≤ max` always holds (checked on all 826 rows; no inverted
bands).

| Source key | Observations | Band rule | Small-n rule |
| --- | --- | --- | --- |
| `derived_client_exploration` | positive `AreaTable.ExplorationLevel` values over the subtree (0 and −1 excluded) | `n ≥ 3` → **p10 – p90** of those values | `n = 1–2` → raw **min – max** |
| `derived_quest_levels` | `oracle.quests` rows in subtree with `zone > 0`, `level ≥ 1` | `n ≥ 5` → **p15 – p85** of quest levels | `n = 1–4` → raw **min – max** |
| `derived_npc_levels` | `oracle.npcs` rows in subtree with `zone > 0`, `level_min`/`level_max` present (one observation per distinct NPC, not per spawn point) | `n ≥ 5` → **p20 of `level_min` – p80 of `level_max`** | `n = 1–4` → **min `level_min` – max `level_max`** |

Why these bands (measured against the 40 wiki anchors; §4.4): raw min–max over quest/NPC data is
dominated by a handful of out-of-band quests/NPCs (zone 1: quest raw 1–60 vs wiki 1–10; NPC raw
1–60; zone 14: quest raw 1–60; zone 493: ExplorationLevel raw 15–15 vs wiki 55–60). The chosen
percentile bands are the measured best fit; the constants are fixed here and must be re-measured
if the anchor set or build changes — not tuned per zone.

### 4.3 Precedence — anchors first, then a two-tier choice

**Tier 0 — anchors (2, no engine needed; carried verbatim).**
1. `anchor_wiki` — the 40 held Warcraft Wiki rows (area 12 → 1–10, area 44 → 15–25, …).
2. `anchor_client` — the 2 held ExplorationLevel rows (area 16593 → 3–12; 16591 → 36–44).

**Tier 1 — range-capable derived sources, precedence `E > Q > N`:**
1. `derived_client_exploration` if `n_expl ≥ 3`;
2. else `derived_quest_levels` if `n_quests ≥ 5`;
3. else `derived_npc_levels` if `n_npcs ≥ 5`.

**Tier 2 — low-n fallback (no source meets its tier-1 threshold):** choose the available source
with the **largest observation count** (tie-break `E > Q > N`), and use its raw **min – max** band
as in §4.2. If no source has any observation → **no row** (`not derivable`, §6).

This is deterministic, needs no per-zone override, keeps the anchor rows authoritative, and
prevents a single client scalar (or a single quest) from outranking a 50-observation distribution.
Measured effect: 26 of 131 world-content areas and 711 of 826 covered areas take tier-2 rows;
the 595 no-row areas are untouched.

### 4.4 Formula calibration against the 40 wiki anchors (measured; the only independent check)

The 40 Warcraft Wiki anchors are treated as the calibration set (they are published facts,
independent of our aggregation). For each candidate formula, compare the band it would produce
for the same area with the anchor's range: max endpoint distance `max(|min−wiki_min|,
|max−wiki_max|)`.

| Candidate | Areas with a candidate | Exact | ≤ 2 levels | ≤ 5 levels | overlap | median max-dist | p90 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| **E p10–p90 (n≥3), else min–max — chosen** | 40/40 | 0 | **24** | **39** | 39 | **2.0** | **4.0** |
| E raw min–max | 40/40 | 6 | 20 | 30 | 39 | 2.5 | 10.0 |
| Q p15–p85 (n≥5), else min–max — chosen | 39/40 | 0 | 8 | 28 | 39 | 3.0 | 10.0 |
| Q raw min–max | 39/40 | 2 | 6 | 12 | 39 | 13.0 | 50.0 |
| N p20–p80 (n≥5), else min–max — chosen | 40/40 | 2 | 17 | 31 | 40 | 3.0 | 10.0 |
| N raw min–max | 40/40 | 1 | 1 | 1 | 40 | 39.0 | 51.0 |

Reading: E is the best source when it has ≥3 subareas and is therefore first in tier 1; Q beats
E only when E is thin (the two anchors below n=3 are left to the anchors anyway); N is the last
resort. The one E outlier is area 493 (wiki 55–60 vs E 15–15, n=2) — the anchor wins and the
conflict goes to the drawer (§4.5). Alternatives rejected on this data: raw min–max for any
source; median-of-sources (median 3.0 / p90 6–7, not better than the banded precedence);
scaling `E > Q` without thresholds (single-value E would outrank 94-quest distributions).

### 4.5 Disagreement / conflict rule

- **Material = any endpoint difference ≥ 1 level** (exact integer compare), consistent with
  ORACLE.md's conflict rule ("numeric compare on real values"; no tolerance is invented). Every
  eligible non-chosen source (including the derived sources under an anchor) is compared with the
  chosen band. Bands that agree are not logged.
- **Conflicts are metadata, never alternatives on the reading path.** One `oracle_conflicts` row
  per `(area, other source)` pair that differs, readable by `(kind='zone_level', id=area_id)`;
  the drawer renders "Also derived from …: min–max (n)". Never render an alternative as a primary
  value, never a source menu.
- **Measured expected ledger size (exact compare):** **179 rows across 93 areas**:
  - `anchor_wiki` vs `derived_client_exploration`: 40; vs `derived_quest_levels`: 39; vs
    `derived_npc_levels`: 38.
  - `anchor_client` vs `derived_client_exploration`: 2; vs `derived_quest_levels`: 2.
  - `derived_client_exploration` vs `derived_quest_levels`: 10; `derived_quest_levels` vs
    `derived_client_exploration`: 14; `derived_npc_levels` vs `derived_client_exploration`: 1;
    `derived_quest_levels` vs `derived_npc_levels`: 25; `derived_npc_levels` vs
    `derived_quest_levels`: 8.
  - (If the owner prefers a tolerance: `> 5 levels` gives **49** rows; `> 2` gives 117. The
    proposed default is exact compare — 179 — and is listed as an open item only for confirmation,
    not a blocker.)

### 4.6 Expected method distribution (measured)

| Method | 1,421 areas | of which tier-1 | of which tier-2 fallback | 131 oracle world-content areas |
| --- | ---: | ---: | ---: | ---: |
| `anchor_wiki` | 40 | 40 (tier 0) | 0 | 40 |
| `anchor_client` | 2 | 2 (tier 0) | 0 | 2 |
| `derived_client_exploration` | 706 | 11 | 695 | 11 (1 tier-1 + 10 tier-2) |
| `derived_quest_levels` | 66 | 51 | 15 | 66 (51 tier-1 + 15 tier-2) |
| `derived_npc_levels` | 12 | 11 | 1 | 12 (11 tier-1 + 1 tier-2) |
| **rows** | **826** | 115 | 711 | **131** |
| not derivable (no row) | 595 | — | — | 0 |

Single-level bands (`min = max`): **718 / 826** overall and **35 / 131** world-content (mostly
descendant areas whose only positive `ExplorationLevel` is a single scalar; display "Level
{min}" rather than "Levels {n}–{n}" — §5).

Worked examples (IDs + level numbers only):
- anchor wiki: 12 → 1–10; 44 → 15–25.
- anchor client: 16593 → 3–12; 16591 → 36–44.
- derived quest: 9 → 1–5 (n=14, p15–p85); 132 → 2–5 (n=13); 1519 → 18–60 (n=94); 1637 → 34–60
  (n=137). (1519 and 1637 had no row in the held 42 — the widened set covers them; 20 of the 131
  areas would be uncovered if only raw v2 quests were used.)
- derived client: 19 → 40 (n=1, tier 2); 131 → 5 (n=1, tier 2).
- derived NPC: 209 → 20–24 (n=31, p20–p80); 491 → 25–31 (n=41, p20–p80).
- not derivable: 21, 30, 65 (top-level); 2, 7, 13 (descendants), plus 595 total.

---

## 5. Labels, attribution, copy

### 5.1 Per-row vocabulary (required columns, exact tokens)

| `method` | `derivation` | `label` | `tier` | `formula` | Reading-path line |
| --- | --- | --- | --- | --- | --- |
| `anchor_wiki` | `wiki_fact` | `warcraft_wiki_curated` | `anchor` | `anchor` | `Levels {min}–{max} · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)` |
| `anchor_client` | `extracted_client` | `client_derived_exploration_levels` | `anchor` | `anchor` | `Levels {min}–{max} · derived — client AreaTable.ExplorationLevel min/max over subzones (build 1.60.1.71542)` |
| `derived_client_exploration` | `derived_client_exploration` | `client_exploration_subtree` | `tier1` / `tier2` | `p10-p90` / `min-max` | `Levels {min}–{max} · derived — client ExplorationLevel across {n} subarea(s) (p10–p90)` (or `(min–max, n={n})` for n<3) |
| `derived_quest_levels` | `derived_quest_aggregation` | `quest_levels_subtree` | `tier1` / `tier2` | `p15-p85` / `min-max` | `Levels {min}–{max} · derived — {n} quests in this zone (p15–p85)` (or `(min–max, n={n})`) |
| `derived_npc_levels` | `derived_npc_aggregation` | `npc_levels_subtree` | `tier1` / `tier2` | `p20-p80` / `min-max` | `Levels {min}–{max} · derived — {n} NPCs in this zone (p20–p80)` (or `(min–max, n={n})`) |

- **Every** row carries the word **`derived`** on the reading path and the method/attribution in
  the drawer. Never present a range as a client-stored value; never use the word **"estimate"**
  (the ForeverDB pattern we do not copy); never show a bare range.
- Single-level (`min = max`): render `Level {min}` (singular), still with `· derived — …`.
- `attribution` strings (stored per row, shown in the drawer):
  - anchor rows: **verbatim** the held strings (Warcraft Wiki sentence; `AreaTable.ExplorationLevel
    min/max over subzones, build 1.60.1.71542`).
  - `derived_client_exploration`: `Derived: client AreaTable.ExplorationLevel over the zone subtree
    (p10–p90, n≥3, else min–max), build {client_build}`.
  - `derived_quest_levels`: `Derived: {n} leveled quests in the zone subtree from the oracle
    synthesis (layers: world:questie {a}, world:polestar {b}, world:eglink {c}), p15–p85 (n≥5,
    else min–max)`.
  - `derived_npc_levels`: `Derived: {n} NPCs in the zone subtree from the oracle synthesis
    (world:questie), p20–p80 (n≥5, else min–max)`.
- Layer attribution/notices: no `THIRD_PARTY-NOTICES.md` edit is required. Warcraft Wiki CC BY-SA
  4.0 facts-only + the two client rows are lines 309–314; cjber attribution lines 319–328; the
  licence posture is `references/world-layer.md` lines 15–21. The drawer repeats the per-row
  attribution verbatim and shows the pins/build gap; the page shows the per-row line.

### 5.2 Drawer content (closed `<details>` "Where this came from")

Per zone: method + `derivation`/`label`, formula, `sample_n`, inputs counts (subtree areas,
positive ExplorationLevel count, quests by level-source layer, NPCs), build pins (`client
1.60.1.71542` / live-served `1.60.1.71619` gap; world layer target builds 69893 / 71346 / 71542),
`retrieved_at`, `rules_version`, and the conflict list from `oracle_conflicts` for
`(zone_level, area_id)`: one line per differing source, e.g. `Also derived from client
ExplorationLevel (p10–p90 of 11 subareas): 5–11`. Conflicts never appear on the reading path.

---

## 6. Coverage target and honest "not available"

**Target (measured, achievable on the pinned layers):**

- **826 / 1,421 client `AreaTable` areas (58.1%)** carry a derived row = 42 anchors + 784 derived.
- **131 / 131 resolved oracle world-content areas (100%)** are covered; **131 / 135 world-content
  zone IDs (97.0%)** are covered, the other 4 (`1585`, `10073`, `10074`, `10089`) have no
  `AreaTable` row and stay `area_not_in_client_table` (existing zone state, not a level-range
  state).
- **595 / 1,421 areas (41.9%) stay `not available`** — 74 top-level + 521 descendants. Reason per
  area: **0** positive `ExplorationLevel` anywhere in its subtree, **0** oracle quests, **0**
  oracle NPCs. They include no world-content area (all 131 are covered) and are mostly areas
  outside world content. **Do not pad them**; do not extrapolate from a parent/neighbour.

**State copy (distinct, never collapsed):**

| State | Condition | Copy / gap token |
| --- | --- | --- |
| Row present | `oracle_zone_levels` row | line from §5.1; `level_range.status = "available"` |
| `not derivable` | oracle table present, no row (the 595) | `No level range can be derived for this zone — it has no client exploration level, quests or NPCs (826 of 1,421 areas have a derived range).` neutral; gap `zone_level_not_derivable` (distinct from an error and from the old "not recorded") |
| `unavailable` | table missing/empty, or `rules_version < 1.4` | `Level range unavailable — oracle zone-level derivation requires rules v1.4.` amber; gap `zone_level_layer_unavailable`; never reported as zero/not-derivable |
| `quest_sort` / `area_not_in_client_table` / `no_uimap` | existing zone states | unchanged; no range rendered |
| `not_found` | unknown zone ID | existing 404 behaviour |

The old §6.D copy `"No level range recorded for this zone (42 zones carry a derived range)."` is
**superseded** — the count and wording change to the derivation set (§8.1). The plain-language
note becomes: "Every range here is derived — the client export stores at most one exploration
level per area, not a stored min/max range. Source attribution is in Where this came from."

---

## 7. Oracle integration (rules v1.4)

### 7.1 Rules-version call

- `ORACLE.md` line 104: **"Changing any row = new rules version."** Parity Slice 0
  (`t_0a9690ae`, owner D1=A) is adding **v1.3** with the four held-data rows, including a
  zone-level row `annot:cjber zone_levels — no other layer`. D4=B **supersedes the zone-level
  substance** of that row (derived set + anchors + ledger) and adds new output columns. That is a
  new rules version: **`ORACLE_RULES_VERSION = "1.4"`**.
- Required `ORACLE.md` edits by the implementation card (not this brief):
  1. Add a new section **"Field precedence table — zone level ranges, rules v1.4"** (a table
     whose rows are the §4.3 precedence, the §4.2 formulas, the §4.5 conflict rule, and the
     first-party note in §1.3) and state that it **replaces** the v1.3 zone-level row from
     Slice 0.
  2. Add a History entry: `v1.4 — 2026-12-23/…: zone level-range derivation (owner D4=B) …`
     naming this brief, the 179 expected ledger rows, and the coverage denominator.
  3. Update the "Inputs" list if needed: the derivation uses `--annot` anchors + the oracle's own
     synthesized `quests`/`npcs` + the client input; no new input flag is required.
- The card must first verify the landed `ORACLE.md`/`oracle.py` state: if Slice 0 has landed,
  confirm `ORACLE_RULES_VERSION == "1.3"`, then bump to `"1.4"`. If Slice 0 is not yet landed, the
  zone card still targets v1.4 after it — never fold the derivation silently into v1.3.
- ORACLE.md line numbers at this base: rules v1 table line 75 (item sources row line 99);
  spell-tooltip v1.2 section line 107; Conflicts ledger line ~138; History line 160.

### 7.2 `oracle_zone_levels` v1.4 schema (extends Slice 0's v1.3 table)

Slice 0's v1.3 table is (`docs/evidence/HELD-DATA-PARITY-BRIEF.md` §5.2 line 164):
`oracle_zone_levels(area_id, ui_map_id, min_level, max_level, derivation, label, attribution,
source_commit, source_build, retrieved_at, rules_version)` — 42 rows. **v1.4 keeps every v1.3
column and adds the derivation provenance columns; the table now holds 826 rows.**

```
oracle_zone_levels(
  area_id INTEGER PRIMARY KEY,   -- AreaTable.ID
  ui_map_id INTEGER,             -- via UiMapAssignment.UiMapID; NULL when unmapped
  min_level INTEGER NOT NULL,
  max_level INTEGER NOT NULL,
  method TEXT NOT NULL,          -- anchor_wiki | anchor_client | derived_client_exploration | derived_quest_levels | derived_npc_levels
  derivation TEXT NOT NULL,      -- wiki_fact | extracted_client | derived_client_exploration | derived_quest_aggregation | derived_npc_aggregation
  label TEXT NOT NULL,           -- one of the §5.1 labels
  attribution TEXT NOT NULL,     -- §5.1 per-row string; anchors verbatim held strings
  tier TEXT NOT NULL,            -- anchor | tier1 | tier2
  formula TEXT NOT NULL,         -- anchor | p10-p90 | p15-p85 | p20-p80 | min-max
  sample_n INTEGER NOT NULL,     -- observations behind the band (0 for anchors)
  inputs_json TEXT NOT NULL,     -- count-only: {"subtree_areas":N,"expl_positive":n,"quests":n,"npcs":n,"quest_level_src":{...},"npc_level_src":{...}}
  source_commit TEXT,            -- anchors: cjber commit 109698d4…; derived rows: NULL
  source_build TEXT,             -- anchors: 1.60.1.71542; derived_client_exploration: client input build; derived quest/npc: NULL (layer pins in inputs_json + oracle_meta)
  retrieved_at TEXT,             -- anchors: held 2026-12-22T00:00:00+00:00; derived: oracle build generated_at
  rules_version TEXT NOT NULL    -- "1.4"
)
```

- Anchor rows keep the held values verbatim (`derivation`, `label`, `attribution`, `source_commit`,
  `source_build`, `retrieved_at`, `min/max`), with `method` `anchor_wiki` / `anchor_client`,
  `tier='anchor'`, `formula='anchor'`, `sample_n=0`.
- Derived rows must carry `inputs_json` (counts only, no text) so coverage arithmetic is
  auditable; `alt` values live only in the conflicts ledger, not in `inputs_json` (avoid
  duplication/divergence).
- The existing `oracle-v1-2026-12-23.sqlite` and any `oracle-v1.3-*` DB stay untouched; the new
  private DB is `oracle-v1.4-<date>.sqlite` (not in git).

### 7.3 `oracle_conflicts` rows (existing 10-column schema)

- One row per `(kind='zone_level', id=area_id, field='level_range', other_layer=other method)`
  where the other source differs by ≥1 on either endpoint (exact integer compare; §4.5).
- `chosen_layer` / `other_layer` = the `method` token (`anchor_wiki`, `anchor_client`,
  `derived_client_exploration`, `derived_quest_levels`, `derived_npc_levels`).
- `chosen_value` / `other_value` = `"min-max"` (e.g. `"1-10"`).
- `chosen_build` / `other_build` = `1.60.1.71542` for anchors and `derived_client_exploration`;
  `oracle:1.4` for `derived_quest_levels` / `derived_npc_levels` (their per-layer pins are in
  `oracle_meta.inputs_json` and the row's `inputs_json`).
- `rules_version = "1.4"`.
- Expected count to assert in the build report: **179 rows / 93 distinct areas** (breakdown
  §4.5). The build report also states the tolerance variants (49 at >5, 117 at >2) as
  non-committed comparisons.

### 7.4 `oracle_meta` additions (build report assertions)

`rules_version = "1.4"`; input pins + sha256 for client / questie / polestar / eglink / annot /
rare (existing behaviour, preserved); `zone_levels_rows = 826`; `zone_levels_anchor_wiki = 40`;
`zone_levels_anchor_client = 2`; `zone_levels_derived_client_exploration = 706`;
`zone_levels_derived_quest_levels = 66`; `zone_levels_derived_npc_levels = 12`;
`zone_levels_tier1 = 73` (+42 anchors = 115); `zone_levels_tier2 = 711`;
`zone_levels_not_derivable = 595`; `zone_levels_ledger_rows = 179`;
`zone_levels_world_content_covered = "131/131"`;
`zone_levels_world_content_zone_ids = "135"`; `zone_levels_areas_covered = "826/1421"`.
Existing conflict counts must be preserved by the rebuild (report the delta; expected existing
counts from the live v1 DB: item 1,813 / npc 398 / object 43 / quest 2,732 = 4,986 total).

### 7.5 CLI and inputs

- No new CLI flag: `notthott oracle build --client … --questie … --polestar … --eglink …
  --annot … --rare … --out oracle-v1.4-<date>.sqlite` performs the derivation after synthesizing
  `quests`/`npcs`, using the same input pins. The page/API keeps reading the oracle DB only
  (ORACLE.md principle 1/4).
- **Missing inputs are skipped, never invented:** no `--annot` → 0 anchors (`anchors` meta 0;
  those 42 areas fall through to derived sources — measured: all 42 have positive
  `ExplorationLevel` subtrees, so coverage stays 826 with different methods); no `--questie` →
  explore only what remains; no client → no derivation table (`unavailable` state). The build
  report lists which inputs were present.
- **Why oracle quests, not raw v2:** §3.2 (raw v2 covers 111/131; oracle synthesis covers
  131/131; Polestar supplies 33 extra areas incl. the two Forever anchor areas 16591/16593).

### 7.6 Determinism

Same inputs + rules v1.4 → byte-identical logical output (sorted traversal by `area_id`, no
randomness, no LLM, no per-ID overrides). Rounding is defined (§4.2) and tested on synthetic
fixtures; percentile interpolation and half-up rounding are implemented once in oracle.py.

---

## 8. Zone page + API spec (for Slice B)

### 8.1 `/zones/{id}` — level-range line

- Additive line in the existing summary/header block; server-rendered, no JS, no map change, no
  change to existing zone states (`ok`, `quest_sort`, `no_uimap`, `area_not_in_client_table`).
- Row present → §5.1 line (single-level uses `Level {n}`); plain-language note once near the
  block (§6); drawer per §5.2 carries attribution + method + `sample_n` + pins + conflicts.
- No row → the `not derivable` sentence (§6), neutral; `missing` includes `level_range`; `gaps`
  includes `zone_level_not_derivable`.
- Oracle unavailable / rules < 1.4 → `unavailable` sentence; `gaps` includes
  `zone_level_layer_unavailable`; distinct from `not derivable`.
- `quest_sort` / `area_not_in_client_table` → no range line; existing copy unchanged.
- Example URLs for QA: `/zones/12` (anchor wiki 1–10), `/zones/44` (anchor wiki 15–25),
  `/zones/16593` (anchor client 3–12), `/zones/16591` (anchor client 36–44), `/zones/1519`
  (derived quest 18–60), `/zones/19` (derived client single level 40), `/zones/209` (derived NPC
  20–24), `/zones/21` (not derivable, top-level), `/zones/2` (not derivable, descendant),
  `/zones/1585` (unresolved world zone ID → existing not-in-table state).
- Design language: locked tokens (`DESIGN.md`), plain-language line first, provenance in closed
  drawer, 12px minimum meta copy (11px absolute floor), AA contrast, ≥24px targets, 0 overflow at
  1440×900 and 390×844; `impeccable detect` clean at both widths (load `impeccable` before
  markup).

### 8.2 `GET /api/v1/zones/{id}` — additive top-level `level_range`

```json
{
  "level_range": {
    "min": 18, "max": 60,
    "method": "derived_quest_levels",
    "derivation": "derived_quest_aggregation",
    "label": "quest_levels_subtree",
    "tier": "tier1",
    "formula": "p15-p85",
    "sample_n": 94,
    "attribution": "Derived: 94 leveled quests in the zone subtree from the oracle synthesis (layers: world:questie 77, world:polestar 15, world:eglink 2), p15–p85 (n≥5, else min–max)",
    "inputs": {"subtree_areas": 3, "expl_positive": 1, "quests": 94, "npcs": 279,
               "quest_level_src": {"world:questie": 77, "world:polestar": 15, "world:eglink": 2},
               "npc_level_src": {"world:questie": 279}},
    "source_build": null,
    "layer": "oracle:zone_levels",
    "status": "available",
    "rules_version": "1.4"
  }
}
```

- No row (table present, rules 1.4): `level_range: null`; `missing` includes `level_range`;
  `gaps: ["zone_level_not_derivable"]`.
- Table missing / rules < 1.4: `level_range: null`; `gaps: ["zone_level_layer_unavailable"]`.
- Unknown zone: existing 404 (`zone_not_found`); `quest_sort` / `area_not_in_client_table`
  keep existing behaviour; `availability` stays the existing zone record (additive gaps only).
- OpenAPI: update `toolkit/openapi.yaml`, regenerate `toolkit/notthott/data/openapi.json`, extend
  `toolkit/tests/test_openapi_contract.py`; add fixture tests (`toolkit/tests/test_zone_levels.py`)
  with **synthetic** area/NPC/quest rows only (no real game data, no world-layer text).

### 8.3 Flip criteria — `FEATURES.md` §5A line 376 (`Zone level ranges`)

The flip card (after Slice B is deployed + QA-signed) flips line 376 and records: live + QA-signed
deployed SHA + `check-sha.sh` MATCH + API parity + URLs (`/zones/12`, `/zones/44`, `/zones/16593`,
`/zones/16591`, `/zones/1519`, `/zones/21`) + QA report SHA + `impeccable detect` clean at both
widths. Backing cell must carry the coverage limit visibly:

> `oracle_zone_levels 826/1,421 areas (58.1%): 42 anchors (40 Warcraft Wiki facts CC BY-SA 4.0 +
> 2 client-derived ExplorationLevel) + 784 derived (706 client ExplorationLevel, 66 quest-level,
> 12 NPC-level); 131/131 oracle world-content areas (135 zone IDs incl. 4 unresolvable);
> 595/1,421 not derivable; 179 ledger rows; rules v1.4; all rows labelled derived`

Verdict leaves `wait-for-data` on flip; the "42/1,421" limit is replaced everywhere by the
826/1,421 + 131/131 figures (and the stale 99/100 denominator in `PAGES.md`/`FEATURES.md` is
corrected in the flip card's report, not silently).

---

## 9. Slice plan (smallest first; serialization on `server.py`)

**Hotspot rule:** `toolkit/notthott/server.py` has Parity Slices 1–3 (`t_e78212d8`,
`t_30baf732`, `t_2d5af55c`) + land cards in flight; `toolkit/notthott/oracle.py` is owned by
Parity Slice 0 (`t_0a9690ae`, running). **Slice Z1** touches `oracle.py` → serial after Slice 0
(and can run in parallel with Parity Slices 1–3, which do not touch `oracle.py`). **Slice Z2**
touches `server.py` → serial **behind Parity Slice 3** (start only after Slice 3 + its land card
merge; re-read `server.py` from disk before patching; if an earlier start is wanted, post
`hotspot: toolkit/notthott/server.py — zone-level derivation` on the card and rebase).
`toolkit/openapi.yaml` / `openapi.json` are the secondary contention points.

| Slice | Deliverable | Files touched (expected) | server.py? | Depends on |
| --- | --- | --- | --- | --- |
| **Z1 — oracle v1.4 derivation (headless, no UI)** | `ORACLE_RULES_VERSION` 1.3→1.4; ORACLE.md v1.4 section + History; derive `oracle_zone_levels` (826 rows) + conflicts (179 rows) from client `AreaTable` + oracle `quests`/`npcs` + `annot:cjber` anchors; private `oracle-v1.4-<date>.sqlite` rebuild report; synthetic tests | `ORACLE.md` (v1.4 section + History), `toolkit/notthott/oracle.py`, `toolkit/tests/test_oracle.py`, new `toolkit/tests/fixtures/zone-level-tiny/` (synthetic only) | No | Parity Slice 0 landed (`t_0a9690ae` + `t_d3710ba0`) |
| **Z2 — zone page line + API** | `/zones/{id}` level-range line + drawer conflicts + honest states; `/api/v1/zones/{id}.level_range`; OpenAPI + contract tests; zone tests | `server.py`, new `toolkit/notthott/zone_levels_surface.py` (query/render helpers to keep the `server.py` diff small), `toolkit/notthott/zone_map.py` (only if the header line lives there), `toolkit/openapi.yaml`, `toolkit/notthott/data/openapi.json`, `toolkit/tests/test_openapi_contract.py`, new `toolkit/tests/test_zone_levels.py`, `toolkit/tests/test_zone_map.py` | **Yes** | Z1; Parity Slice 3 + land landed; server hotspot cleared |
| **Z3 — flip + QA** | QA round report (cover the §8.3 URLs, both widths, JS-off, states) + FEATURES.md §5A line 376 flip with the 826/1,421 + 131/131 backing cell; PAGES/FEATURES denominator correction recorded | `FEATURES.md` (§5A line 376 flip only; `PAGES.md` correction only if the owner/reviewer asks), `QA-UX-ROUND-<n>.md` (QA-owned) | No | Z2 live deployed + SHA MATCH + QA GREEN |

**Smallest first slice: Z1 alone** — one card, headless, no UI. It proves the methodology against
the real private DBs and the counts (826 rows, method distribution, 179 ledger rows, 595
not-derivable) before any HTML exists. **First user-visible proof:** Z2 on `/zones/{id}` +
`/api/v1/zones/{id}`.

**Checkable ACs per slice (copy into the cards):**

*Z1:*
1. `ORACLE.md` has a "zone level ranges, rules v1.4" section + History entry, and
   `ORACLE_RULES_VERSION == "1.4"` in `oracle.py`; the v1.3 zone-level row is marked superseded.
2. A private rebuild `oracle-v1.4-<date>.sqlite` contains `oracle_zone_levels` with **826 rows**
   (asserted by a counts-only verification step, not a committed test) and `oracle_meta`
   counters: `zone_levels_rows=826`, `anchor_wiki=40`, `anchor_client=2`,
   `derived_client_exploration=706`, `derived_quest_levels=66`, `derived_npc_levels=12`,
   `tier1=73`, `tier2=711`, `not_derivable=595`.
3. `oracle_conflicts` gains **179** `zone_level` rows across **93** areas with the exact
   `(chosen_layer, other_layer)` breakdown of §4.5; existing conflict counts unchanged
   (delta reported).
4. Spot checks: area 12 → 1–10 (`anchor_wiki`); 16593 → 3–12 (`anchor_client`); 9 → 1–5
   (`derived_quest_levels`, n=14, `p15-p85`); 19 → 40 (`derived_client_exploration`, tier2,
   `min-max`, n=1); 491 → 25–31 (`derived_npc_levels`, n=41, `p20-p80`); area 21 has no row.
5. Synthetic-fixture tests cover: anchor precedence, tier-1 thresholds (E n=2 vs 3; Q n=4 vs 5;
   N n=4 vs 5), tier-2 largest-n tie-break, percentile rounding, level-0 exclusion, conflict
   emission, all-missing → no row, no-anchor build. No real data in tests.
6. Re-running the build on the same inputs is logically identical; `--annot` absent yields 0
   anchors and no invented rows; existing oracle tests pass.

*Z2:*
1. `/zones/12` renders `1–10 · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)` + drawer
   attribution; `/zones/16593` renders `3–12 · derived — client AreaTable.ExplorationLevel
   min/max over subzones (build 1.60.1.71542)`; `/zones/1519` renders the derived-quest line
   (`18–60`, n=94); `/zones/19` renders `Level 40 · derived — … (min–max, n=1)`;
   `/zones/491` renders the derived-NPC line; `/zones/21` renders the `not derivable` sentence.
2. `/api/v1/zones/{id}` returns `level_range` with `method, derivation, label, tier, formula,
   sample_n, attribution, inputs, layer, status, rules_version`; page ↔ API parity for all §8.1
   example IDs; `level_range: null` + gap token for area 21; unavailable state when the oracle
   table is absent/rules < 1.4 (fixture).
3. JS-off rendering works (raw HTML); no `href="#"`; 390×844 + 1440×900 clean; `impeccable detect`
   0 findings or each triaged.
4. OpenAPI contract tests pass; existing zone/page tests pass; no real data fixtures.

*Z3:* QA report GREEN on the deployed SHA at both widths + the flip with the backing cell (§8.3).

---

## 10. Out of scope (what this explicitly does not do)

- No code, tests, oracle rebuild, data edits, cards, deploy or push in this brief.
- No edits to `PLAN.md`, `ORACLE.md`, `GOAL.md`, `FEATURES.md`, `THIRD_PARTY-NOTICES.md`.
- No new data sources or imports (no ForeverDB addon rows, no new world layer, no WoWDBDefs /
  community schema reads for a range field); the derivation consumes only the pinned inputs.
- No install-wide "client cannot" measurement or new `CLIENT-DISCOVERY-2.md` ledger row (PLAN
  §19); if one is wanted it is a separate card.
- No zone **search/ask** intent, no `/zones` index-level range column, no map overlay of ranges,
  no new Ask eval rows.
- No changes to `_zone_record` field semantics beyond the additive `level_range` object; no
  change to `quest_sort`, `area_not_in_client_table`, `no_uimap` states.
- No range for the 4 world zone IDs without an `AreaTable` row (`1585`, `10073`, `10074`,
  `10089`); no invented rows for the 595 not-derivable areas.
- No per-ID manual overrides in the oracle (corrections workflow untouched); no tolerance-based
  conflict suppression unless the owner rules the open item in §11.
- No re-pin of the 71542/71346 layers to 71619 in this work (separate re-pin card); build gaps
  are visible labels. The derivation is measured build-invariant across 71542/71619 (§2.1).
- No legal-gate language; no re-argument of recorded owner risk decisions.

---

## 11. Open decisions (owner/reviewer must rule; defaults proposed)

1. **O1 — rules v1.4 approval (blocking the implementation card's ORACLE.md edit).** Proposed:
   approve v1.4 as specified (v1.4 supersedes the v1.3 zone-level row; new section + History
   entry; `oracle_zone_levels` extended; `oracle_conflicts` 179 rows). Alternative: keep the zone
   row at v1.3 and ship only 42 anchors — rejected by D4=B.
2. **O2 — conflict materiality: exact compare (179 rows, proposed) vs tolerance (>5 → 49, >2 →
   117).** Proposed: exact compare, consistent with ORACLE.md's numeric-compare rule and "never
   silent". Tolerance would hide small anchor-vs-derived differences; if the owner wants a
   quieter ledger, >5 is the measured fallback.
3. **O3 — band constants and thresholds** (`E p10–p90 n≥3`, `Q p15–p85 n≥5`, `N p20–p80 n≥5`,
   `round half up`, subtree rollup). Proposed: freeze exactly as measured so the build is
   reproducible; re-measure only on a new anchor set or build pin. Alternative: single-level
   rows could be hidden — not proposed (they are 35/131 world-content rows and are honest client
   scalars).
4. **O4 — 595 not-derivable areas wording.** Proposed gap token `zone_level_not_derivable` and the
   neutral sentence in §6 (replacing the old "not recorded" copy). Alternative: reuse
   `zone_level_not_recorded` — not proposed, because "not recorded" implies a missing record,
   which is false here.
5. **O5 — anchor-vs-derived conflicts in the drawer (121 of the 179 rows).** Proposed: log all
   (the anchor is the displayed value; the derived alternative is in the drawer). Alternative:
   log only non-anchor conflicts (58 rows) — rejected as it would make anchor overrides silent.

None of O1–O5 blocks the brief; the implementation card needs O1 before it edits `ORACLE.md`.

---

## 12. Verification method (re-run recipe; all read-only)

Run from `/home/ian/notthott-data/` against the private DBs (no writes; `mode=ro`):

- **Pins:** `SELECT key,value FROM import_meta` on `wowf-1.60.1.71619.sqlite` /
  `...71542.sqlite`, `world-questie-5a68449a377a-v2.sqlite`,
  `world-polestar-2026.12.1.sqlite`, `world-eglink-36695d33.sqlite`,
  `annot-cjber-2026-12-22.sqlite`; `SELECT key,value FROM oracle_meta` on
  `oracle-v1-2026-12-23.sqlite`.
- **Anchor join:** `annot.zone_levels` ⋈ `UiMapAssignment` on `UiMapID` → `AreaID` (42/42, 42
  distinct; `SELECT UiMapID, COUNT(DISTINCT AreaID) … HAVING >1` returns 0 rows); attribution
  distinct values 2 strings.
- **AreaTable:** count 1,421; `SUM(ExplorationLevel>0)=706`, `=0` 714, `<0` 1; `ContentTuningID<>0`
  28; parent/child depth counts 192 / 1,228 / 1; `UiMapAssignment` 61 rows, 0 multi-AreaID
  UiMaps; compare 71542 vs 71619 row-by-row (0 diffs).
- **World sets:** distinct positive `zone` per table on v2 and oracle (`quests` 90 / 126, `npcs`
  80 / 80, `objects` 78 / 78; unions 102 / 135; resolve 98 / 131; missing four IDs); v1 file
  reproduction (3,260 / 7,520 / 4,896; 91 / 77 / 74; union 100; resolve 99) for the PAGES
  denominator note.
- **Source samples:** oracle quests total 6,362; `zone>0` 4,872; `zone>0 AND level IS NOT NULL`
  4,871; usable `level>0` 4,862; level_src counts 3,260 / 1,440 / 162; level 0 with zone>0 = 9
  (27 overall: 7 in area 15, 1 in 616, 1 in 1377, 18 with no positive zone); NULL level overall 3
  (1 positive-zone in area 3217, 2 with no zone); level>60 = 5
  (areas 2017, 1977, 2317). Oracle NPC `zone>0 AND level_min IS NOT NULL` = 7,911, level_src all
  `world:questie`; v2 `level` text regex 7,911/7,911; oracle vs v2 level 0 diffs.
- **Derivation recompute:** build `QL`/`NL` maps keyed by zone; for each `AreaTable.ID` compute
  subtree via `ParentAreaID`; E/Q/N bands §4.2; anchors §4.3; tier-1 thresholds; tier-2
  largest-n; assert method distribution (826 / 131 counts §4.6), 595 no-row, single-level 718 /
  35, conflicts 179 / 93 areas, and the worked examples in §4.6.
- **Live state:** process args (measured above) show `--oracle oracle-v1-2026-12-23.sqlite` and
  `--annot-db annot-cjber-2026-12-22.sqlite`; `/zones/{id}` and `/api/v1/zones/{id}` currently
  have no level-range fields (per `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §3).
- **Child-claim rule:** no child claims are used; every number above was computed in this session.
- **Docs carry counts/IDs only:** no zone/NPC/quest/area names in this file.

---

## 13. Done criteria for this brief

This brief is complete when it is committed at the repo root by explicit path (one file,
`docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md`), on a workspace branch based on `origin/main`, with: the D4=B
ruling cited; measured source coverage tables with denominators (incl. the 99/100 → 131/135 +
98/102 denominator correction); the formula/threshold/precedence spec calibrated against the 40
anchors; the conflict rule with expected ledger count; the label/attribution/copy spec; the
coverage target and not-available reasons; the oracle v1.4 integration (rules bump, table
schema, conflicts, meta); the FEATURES §5A line 376 flip criteria with the coverage limit
visible; the three-slice plan with file-touch sets, serialization and checkable ACs; out-of-scope
and open decisions; and no unmeasured claims.
