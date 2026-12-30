# ORACLE.md — the Notthott Oracle (synthesis layer)

Status: **owner-approved 2026-12-22** (clarify session; `PLAN.md` §17). This file is the spec.
The rules for the Go-served cookbook live in code (`head/internal/pipeline/oracle`, versioned
`RulesVersion` — currently `"1.6.1"`); legacy Python `toolkit/notthott/oracle.py` (`ORACLE_RULES_VERSION`)
is superseded for the Go-served cookbook. When a rule changes, bump `RulesVersion` and record the
change in §History below.

## Why

Pages must speak with one voice. Owner ruling: *"I want a synthesis, not every option shown."* The
page shows ONE synthesised value per field; differences between layers are visible only in the
"Where this came from" drawer, never as selectable menus. Provenance-first still holds — every value
carries the layer and pin it actually came from.

## What the Oracle is (and is not)

- Not a new data source and not a legal claim: it is the **deterministic, versioned result of merging
  our pinned layers under committed rules**. Raw layers stay untouched in `/home/ian/notthott-data/`
  and remain re-runnable and diffable.
- **Inputs (pinned, optional — absent layer = skipped in precedence):**
  - client export `wowf-1.60.1.71542.sqlite` — build `1.60.1.71542`, key `8974db19…`, hotfixes applied.
  - **Blizzard Battle.net API (official, first-party)** — namespace + build + retrieved_at + response hash per call; Forever namespaces are community-reported (`static-forever-*` etc.) and count only where a live probe confirms (card `t_1623400a`); credentials come from the environment only (never in the repo or chat).
  - `world-questie-5a68449a377a-v2.sqlite` — QuestieDB `5a68449a`, target build `1.60.1.69893`, corrections + typed fields.
  - `world-polestar-2026.12.1.sqlite` — Polestar `forever-db` `data-v2026.12.1` / `ca47a794…`, build `1.60.1.71346` (GPL-3.0 core + CC BY 4.0 own layer).
  - `world-eglink-36695d33.sqlite` — EG Link `36695d33…`, build `1.60.1.71542` (CC BY 4.0, crowd-recorded annotation).
- **Outputs:** private `oracle-<rulesver>-<date>.sqlite`:
  - synthesised entity rows (`quests`, `npcs`, `objects`, and the world fields of `items`) with
    per-field `*_src` provenance columns naming the layer actually used;
  - `oracle_conflicts` ledger — every material disagreement (kind, id, field, chosen layer/value/build,
    other layer/value/build, rules version);
  - `oracle_meta` — rules version, input pins + sha256, generated_at, per-field counts (chosen by
    which layer, rule hits, conflicts).
- **Re-run:** `notthott oracle build --client … --questie … --polestar … --eglink … --out …`; same
  inputs + same rules version → byte-identical logical output (tested). Re-run on every import/re-pin.

## Principles

1. **First-party tier 0 — the client export and the official Blizzard Battle.net API — always at
   the top of the food chain.**
   - The **client export** (build + hotfixes pinned) is the oracle for every field it stores; no
     community layer or API call silently overwrites a client-stored field.
   - The **Blizzard Battle.net API** is an official first-party source **alongside** the client:
     every field it verifiably serves for our game/namespace enters tier 0 ahead of QuestieDB v2,
     Polestar and EG Link. Only endpoints a live probe confirms count (Forever namespaces are
     undocumented — see `docs/evidence/BLIZZARD-API-COVERAGE.md`, card `t_1623400a`); each call records namespace,
     build, retrieved_at and response hash. Where the API contradicts a client-stored field: the
     client value is displayed and the disagreement is logged — unless the API namespace targets a
     different build than our pin, in which case it is flagged and not comparable.
   - **Client-tier-0 rule (owner, 2026-12-22):** every field is first tested against first-party
     sources — the pinned client export (table.column; rows-with-value / rows-in-scope), then the
     API where a verified namespace serves it; a field is assigned to QuestieDB v2, Polestar or EG
     Link **only with a recorded first-party gap** (no table/column, NULL for the in-scope rows, no
     official endpoint/field, or an unconvertible join). The closing client coverage census
     (`CLIENT-COVERAGE.md`, card `t_b95976f5`) and API coverage (`docs/evidence/BLIZZARD-API-COVERAGE.md`, card
     `t_1623400a`) measure every entity kind and this table bottom-up; when either shows a
     first-party source for a field the table assigns to a world layer, the rule moves up (rules
     version bump + History entry). Until they land, each world-layer assignment must cite its
     first-party gap evidence and re-check it when they land.
2. **World fields (the client does not store them)** use the field precedence table below. Fields
   with no field-specific rule use the fixed tie-break order (owner ruling):
   **client export > Blizzard API > QuestieDB v2 > Polestar > EG Link**, and the disagreement is logged.
3. **Fill order:** when the primary layer lacks the value (absent row, NULL, empty), the next layer
   that has it supplies the value; `*_src` names that layer. An honest empty stays empty, a missing
   value stays missing (`empty` vs `missing` semantics preserved — never collapse them).
4. **One value per field on the page.** Different values from other layers are written only to the
   drawer via the conflicts ledger ("Also in <layer>: <value>").
5. **No invention.** No derived/inferred values rendered as facts (e.g. EG's derived `xp` is
   omitted). No proxies for missing data. Nulls stay null with honest reasons.
   Presentation guard (QA-10 RED-10-3, no rules-version change — display-time only, the stored
   oracle row is untouched): source-layer placeholder/dump text matching `^\s*temp text\b`
   (e.g. EG Link's `temp text 02 - log`) in quest `objective_text`/`description` is treated as
   missing with reason `placeholder_text` in `schema.oracle_quest`, never shown as real text.
6. **Deterministic:** no LLM, no ad-hoc per-ID overrides in the oracle (per-ID corrections belong to
   the corrections workflow). Same inputs + rules version = same output.

## Field precedence table — rules v1

**First-party status:** the client export sits at tier 0 above; the Blizzard Battle.net API joins tier 0
alongside it — fields the API verifiably serves are API-primary / API-fill ahead of every world layer
(coverage pending `docs/evidence/BLIZZARD-API-COVERAGE.md`, card `t_1623400a`; add the API rows when it lands). No
row below may hold a world layer without a recorded first-party gap.

| Field | Primary | Fill / check order | Why / evidence |
| --- | --- | --- | --- |
| Item name, quality, level, req level, slot, price, icon | **client** (`ItemSparse`, `Item`) | fill from QuestieDB v2 item name → Polestar item name → EG item names; ledger | client stores it; 667 items recover names from world layer |
| Spell name / text / subtext | **client** (`SpellName`, `Spell`) | — | client stores it |
| Zone name | **client** (`AreaTable`; negative quest zones → `QuestSort`) | — | client stores it |
| NPC / object name | **QuestieDB v2** (corrections applied) | Polestar → EG creature/object details; ledger | world field; agreement 10,005/10,024 NPC, 6,558/6,640 object |
| Quest title / level / zone | **QuestieDB v2** | Polestar; ledger | agreement 4,158/4,167 titles (7 differ), 4,159/4,167 levels |
| Quest side / races / classes / min_level / type | **Polestar** | — | QuestieDB v2 does not carry these |
| Quest text (description, objective text) | **EG Link** where present (server-observed, exact build 71542) | QuestieDB v2 text → honest NULL (the 648 stay; EG fills 2 texts) | 3,039/3,111 shared texts equal; 72 conflicts → ledger |
| Typed objectives (targets / counts) | **Polestar** (`quest_objective`) | EG `objectives[]` where Polestar has none for the quest; ledger | 6,114 rows; 2,351/2,939 sets equal with EG, 492 differ |
| Prerequisites | **Polestar** (`quest_prereq` any/all + breadcrumb) | — | EG `quest_prerequisites` ignored (median 85 entries/quest, unreliable) |
| Giver / finisher | **QuestieDB v2** | Polestar starts/ends kinds → EG starts/ends; ledger | agreement 4,063/4,167 givers; 24 giver / 13 finisher conflicts logged |
| Item / choice rewards | **Polestar** (`quest_reward`) with QuestieDB v2 typed check | v2 `quest_rewards` where Polestar has no row | 6,058 reward rows; shared pairs agree 2,812/2,812 |
| Reputation rewards | **QuestieDB v2** multi-faction list | — | 1,850 rep conflicts vs Polestar → ledger |
| Money | **EG Link** (observed) | — | matches 35/35 observed turn-ins |
| XP | **omitted** | — | EG xp is derived; fails 30/72 turn-ins; Polestar partly rounded — not shown |
| Spawns (NPC / object) | **QuestieDB v2** | Polestar `spawn` only where v2 has zero spawns (185 NPCs / 143 objects); ledger | v2 7,958 NPCs / 61,902 pts; Polestar 99,745 spawns + `ui_map` frames |
| Item sources (drops / holders) | **Polestar** (`item_source`; chance only where designed) | EG `loot` as annotation with sources/window counts, not primary | 38,105 rows; 26,525 with chance |
| Mechanics / steps (prose layer) | **Polestar** own layer (CC BY 4.0) | — | structure only in v1; no verbatim prose |
| Flights | **client** (`TaxiNodes`, `TaxiPathNode`) | EG `flights` as annotation (observed times/costs) | client has the route geometry; EG has 35 masters + 483 routes |
| Zone POIs | **client** (`AreaPOI` where `AreaID` resolves) | EG / Polestar positions where available | 111 linked AreaIDs |

Rules v1 is the owner-approved default from the 2026-12-22 clarify session. Changing any row = new
rules version.

## Field precedence table — spell tooltips, rules v1.2

Added 2026-12-22 from the ORACLE spell-tooltip ruling batch (card `t_c8964228`; source: the
1-3-1 brief `ORACLE-SPELL-TOOLTIP-DECISIONS.md` — fry's recommendations, commit `b13af1d` — plus
the ruling comments on `t_c8964228`, including the Q2 cross-check that superseded the brief's
conservative Q2-A pick). These rows govern the spell-tooltip resolver; they do not change any
rules-v1 world-field row (spell tooltips resolve from the tier-0 client export only — no world
layer may supply tooltip text or values).

| # | Question | Ruling | Rule / evidence |
| --- | --- | --- | --- |
| 1 | `$sN` amount column; is `0` a true zero? | **A** | `SpellEffect.EffectBasePointsF` is the amount; `0` is a true zero and the 170 base-0 occurrences stay. Evidence ticket: in-client check of one base=0 row at two caster levels. |
| 2 | `$xN` semantics / source | **Mapped** | `$xN` → `SpellEffect.EffectChainTargets`. Value comes from the effect the description belongs to (primary/chain effect, index 0) — never max/first-nonzero across effects. `${…}` arithmetic expressions are evaluated, not string-replaced. `$x2` and bare `$x` map to the same column (medium confidence, 1–2 spells each). Evidence: 18/18 spell pages agree across Wowhead /forever + ForeverDB.net, pin `1.60.1.71542` (datamined pages, not an in-game capture). |
| 3 | Cross-spell refs (`$27648s1`) | **B** | Follow them: depth 1, no cycles, same export, strict slot uniqueness; provenance renders as two chips. |
| 4 | `$d` duration source | **A** | `Duration` authoritative; `MaxDuration` only when `Duration`=0; per-level/per-resource qualifiers deferred to a later version. |
| 5 | Bare tokens (`$t1`, `$m1`, `$w1`, `$o1`, …) | **A** | No mapping — they stay unresolved in the undeclared-token registry; an evidence-gated mapping roadmap comes later; resemblance guesses are rejected. |
| 6 + 7 | Ambiguous slots / difficulty scoping (paired) | **C + B** | Filter to the declared display difficulty 0 (base/all) with a stated context label; agreement is required within it; ambiguous slots resolve to the difficulty-0 value. |
| 8 | Future `ScalingClass != 0` | **A** | Hide/reject, never compute — 0 such rows exist to validate a formula. |
| 9 | Empty text values | **A + C** | Empty = "no text", never filled from world layers (tier-0 holds); plus aggregate per-field coverage counts for transparency. |
| 10 | Name source / orphans / empty names | **A** | `SpellName` is the sole source; the 13 empty names render an empty state; the 3 orphan IDs are excluded from the spell surface (separate API fix, outside the P1.1 slice). |
| 11 | Unreferenced effect slots | **A** | Audit-only for now; zero-text promotion (12,026 spells) is a later narrow exception with labeled effect-slot lines. |
| 12 | Record page vs embed/API scope | **A** | P1.1 is record-page-only; an additive API + embed fallback is a later follow-up that would re-scope card `t_60a11b5d`. |

Answer line: **1A, 2=$xN→EffectChainTargets (mapped), 3B, 4A, 5A, 6C+7B, 8A, 9A+C, 10A, 11A,
12A.** No world-layer text values are used by any row above — tooltips are client-export only.

## Field precedence table — held-data parity surfaces, rules v1.3

Added 2026-12-23 (owner ruling D1=A, `PLAN.md` §17; spec in `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §5.1–5.2).
These rows add vendor stock, trainer services, and zone level ranges to the Oracle synthesis and
refine the existing item-sources row (no substance change to existing v1/v1.2 rows).

| Field / surface | Primary | Fill / check order | First-party gap / evidence |
| --- | --- | --- | --- |
| Item sources (drops / holders) — refines v1 row | **Polestar** `item_source` (`chance` only where designed) | EG Link `loot_sources` / `loot_kills` as annotation with windows/drops/players, never filling `chance`; disagreement → ledger (`item_source.chance`) | client export has no loot table (`CLIENT-COVERAGE.md` line 203); 38,105 rows / 26,525 with `chance`; EG 1,513 base-item pairs |
| Vendor stock (who sells item X) | **EG Link** `vendors` (recorded, CC BY 4.0) | client `ItemSparse.BuyPrice` for price (tier 0); no other stock layer; no fill | client export has no NPC vendor stock table (export census; only modern `CollectableSourceVendor*` with 0 scoped-item overlap, `CLIENT-COVERAGE.md` line 133/175); record a vendor-stock ledger row before any "client cannot" wording |
| Trainer services (who trains spell X) | **EG Link** `trainers` (observed, exact build 71542) | `annot:cjber` `class_spells`/`class_trainers`/`trainer_sets`/`trainer_fees`/`trainer_ranks`/`trainer_abilities`/`trainer_levels` as separately labelled server-derived annotation; never merged into EG services | client export has no trainer-service table; record a trainer-services ledger row before any "client cannot" wording; cjber rows are CMaNGOS-derived and low confidence |
| Zone level ranges *(superseded by rules v1.4)* | **annot:cjber** `zone_levels` | no other layer; per-row `derivation` + `attribution` carried through | **Superseded by rules v1.4 below.** Every source is derived; 2 rows client-derived (`AreaTable.ExplorationLevel`), 40 Warcraft Wiki facts; never a client-stored value |

## Field precedence table — zone level ranges, rules v1.4

Added 2026-12-23 (owner ruling D4=B + O1 yes, `PLAN.md` §17; spec in `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md`
§4–§7; binding co-signed criteria O2–O4 in `DECISIONS-LOG.md`). **Replaces the v1.3 zone-level row
above.** Keyed on client `AreaTable.ID` (1,421 areas), aggregated over each area's
`AreaTable.ParentAreaID` subtree. Export observation (not a client-capability claim, `PLAN.md` §19):
the pinned export's `AreaTable` stores a single scalar `ExplorationLevel` per area rather than a
min/max range.

| Tier / rule | Source / formula | Threshold / tie-break | Notes & provenance |
| --- | --- | --- | --- |
| Tier 0 — Anchors | `anchor_wiki` (40 held Warcraft Wiki facts, `wiki_fact`); `anchor_client` (2 held cjber `ExplorationLevel` rows, `extracted_client`) | Always wins when present | Carried verbatim (`derivation`, `label`, `attribution`, `source_commit`, `source_build`, `retrieved_at`); `tier="anchor"`, `formula="anchor"`, `sample_n=0`. |
| Tier 1 — Range-capable derived | Precedence `E > Q > N`: `derived_client_exploration` (positive `ExplorationLevel` > 0 in subtree, `p10–p90`) > `derived_quest_levels` (`oracle.quests` `zone > 0`, `level ≥ 1`, `p15–p85`) > `derived_npc_levels` (`oracle.npcs` `zone > 0`, `level_min`/`level_max` present, `p20(level_min)–p80(level_max)`) | `E`: `n ≥ 3`; `Q`: `n ≥ 5`; `N`: `n ≥ 5` | Frozen constants (O3): linear interpolation on sorted sample, rounded half-up `floor(x + 0.5)` to integer (calibration `p90 = 4` in brief §4.4 is the floor-index statistic; linear interpolation gives `4.1`). Level-0 quests excluded. |
| Tier 2 — Low-n fallback | Raw `min–max` of the chosen source (`E`, `Q`, or `N`) | Largest `n`; tie-break `E > Q > N` | Applies when no source meets its tier-1 threshold. |
| No source | No row emitted in `oracle_zone_levels` | All three sources have `n = 0` | Gap token `zone_level_not_derivable` (O4; 595/1,421 areas); never padded or extrapolated. Missing table / `rules_version < 1.4` → `zone_level_layer_unavailable`. |
| Conflicts ledger | `oracle_conflicts` (`kind='zone_level'`, `field='level_range'`) | Exact integer compare: any endpoint differs by `≥ 1` (O2) | Every eligible non-chosen source (including derived sources under an anchor, O5) is logged; agreeing bands are not logged. Expected: 179 rows across 93 areas. |

## Conflicts ledger

- `oracle_conflicts(kind, id, field, chosen_layer, chosen_value, chosen_build, other_layer,
  other_value, other_build, rules_version)` — one row per (kind, id, field, other_layer) material
  difference; counts in `oracle_meta`.
- Material = differing after documented normalisation (trim trailing whitespace only; `""` ≠ NULL;
  numeric compare on real values). No fuzzy matching at v1.
- The provenance drawer reads the ledger by `(kind, id)`; the page never lists alternatives.
- Expected real-layer ledger sizes must reproduce the measured conflict counts (rep 1,850; titles 7;
  giver 24 / finisher 13; object links 23; NPC levels 360; item names 1,652 vs raw item names — note
  that last one is against pre-correction raw names, so it is NOT an independent conflict; see
  `docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md` §8).

## Non-goals

- No LLM, no freeform generation, no invented values, no normalised "best guess".
- No data in git: the oracle sqlite is private; the repo carries rules, tests (synthetic fixtures)
  and count-only reports. Attribution strings per layer live in `THIRD_PARTY-NOTICES.md`.
- No per-ID manual overrides here — those go through the corrections workflow.

## Acceptance for the build card

`notthott oracle build` produces `oracle-<rulesver>-<date>.sqlite` from the pinned inputs; logical
digest reproducible; per-field choice counts + ledger counts reported (real-layer counts reproduce
the measured conflicts); synthetic-fixture tests cover every precedence/fill/tie-break rule and the
empty-vs-missing behaviour; no page code changed in that card.

## Field precedence table — level & zone recipes, rules v1.5

Added 2026-12-26 (owner ruling, verbatim: *"I approve recommended defaults after pool check"*;
implementation & operations record `docs/evidence/RULES-V15-COOKBOOK-2026-12-26.md`). Rules home is
Go `head/internal/pipeline/oracle` (`RulesVersion = "1.5"`). **Unchanged:** frozen O3 percentiles and
thresholds (`derived_client_exploration` `p10–p90` at `n ≥ 3`, `derived_quest_levels` `p15–p85` at
`n ≥ 5`, `derived_npc_levels` `p20–p80` at `n ≥ 5`, linear interpolation half-up, existing tier/tie
rules, low-`n` `min–max` fallback) and `quest.title` / `quest.zone` precedence (both stay v1
`Q → P → E`, `0` zone = missing — `quest.title` and `quest.zone` precedence is **not** changed).

| Field / recipe | Primary | Fill / fallback order | Supersedes & evidence |
| --- | --- | --- | --- |
| `quest.level` (level only) | **EG Link** (`world:eglink`) only when `level > 0` (`E ≤ 0` treated as absent sentinel, never conflicts) | QuestieDB v2 (`world:questie`, non-null level) → Polestar (`world:polestar`, non-null level); symmetric typed JSON-number conflicts against every other present differing layer | Supersedes **only** the **level** primary/fill of v1 `Quest title / level / zone` (`level` moves `Q → P → E` to `E (>0) → Q → P`; `title` and `zone` stay v1). Evidence: `/home/ian/notthott-artifacts/LEVEL-POOL-VALIDATION-2026-12-26.md` — `E→Q→P` **13/13** on measured disputed pool vs live `Q→P→E` **3/13** (`E→P→Q` 10/13); changes only **19 / 6,359** quest level winners. Verified flips: `8266`→60, `1484`→33, `620`→50, `86615`→41, `421`→11, `2741`→47; `6983` stays Q=60 (E absent), `91736` skips E=`0`. |
| `npc.level` | **Targeted point-vs-span demotion first:** non-point Polestar span (`pRange[0] < pRange[1]`) beats degenerate Questie point `[a,a]` (`qRange[0] == qRange[1]`) | Otherwise unchanged: **Q** (`world:questie`) → **P** (`world:polestar`) → **client** `CreatureDifficulty` (keyed by `CreatureID`) → **E** (`world:eglink`); symmetric Q-vs-P conflicts regardless of winner, `[]int64` array values | Supersedes the held oracle's `npc.level` (`Q → P → client → E`) rule. Evidence: `/home/ian/notthott-artifacts/LEVEL-POOL-VALIDATION-2026-12-26.md` — rule scores best **4/8** on 8 measured NPC samples vs live **2/8** (Q degenerate points went **0/5** exact while Q non-points went **2/3**); **modest sample caveat: purposive `8/360` NPC sample** (e.g. `1252` Q point `[8,8]` vs P span `[8,12]` → P `[8,12]`; `2174` Q non-point `[14,15]` kept on `world:questie` with P `[14,16]` as conflict, as predicted by the pool report). |
| Zone anchor tier | **`anchor_forever`** (Forever reference anchors from Wowhead Forever zone pages, JSON input layer) | **`anchor_client`** → **`anchor_wiki`** → derived candidates | Supersedes v1.4 Tier-0 unconditional `anchor_wiki` position (now `anchor_forever > anchor_client > anchor_wiki`). `anchor_forever` carries `tier="anchor"`, `formula="anchor"`, `derivation="reference_fact"`, `label="forever_reference_anchor"`, `sample_n=0`, attribution composed as `attribution — source_url`. Evidence: `/home/ian/notthott-artifacts/COOKBOOK-DB-VALIDATION-2026-12-26.md` (`t_58f98a7e`) — Westfall `40` Forever ref **`9-18`** vs classic wiki `10-20`; Barrens `17` Forever ref **`10-33`** vs classic `10-25`. |
| `derived_client_exploration` scope | Client `AreaTable.ExplorationLevel` subtree aggregation **only on open-world areas** (`ContinentID` maps to client `Map.InstanceType == 0`) | On `InstanceType != 0` (`1` dungeon, `2` raid, `3` pvp, or `-1` missing `Map` row) exploration candidate is **not added**; area uses quest/NPC derived candidates or emits no band when none | Supersedes v1.4 unscoped `derived_client_exploration`. O3 percentiles (`p10–p90` / `p15–p85` / `p20–p80`) and `n` thresholds/tie-breaks unchanged. Evidence: `COOKBOOK-DB-VALIDATION-2026-12-26.md` (`t_58f98a7e`) — raid `16018` (`Map.InstanceType=2`) has **no Wowhead `Level:` row** but got derived **`37-60`** from stray exploration samples; now emits **no `level_range`**. |
| Unified zone `level_range` writer | Single Go derivation loop in `head/internal/pipeline/oracle` emits **both** `zone.level_range` (`zone.LevelRange` object) and `zone_level.level_range` (`"min-max"` string) from identical chosen endpoints | Both kinds carry `layer="oracle:zone_levels"`, `src="oracle:zone_levels."+method`, `source_build` = target build (`1.60.1.71619`), and `rules_version: "1.5"`; `zone.level_range` conflicts not emitted; `zone_level.level_range` conflicts keep `"min-max"` strings | Supersedes v1.4 **dual-kind divergence** (legacy Python v1.4 SQLite `zone` object vs Go `zone_level` string). `zone.go` stops reading `oracle_zone_levels` SQLite. HTML (`surfaces_b.go`), `/api/v1/zones/{id}` (`zone` object), and `askengine` (`zone_level`) now read identical endpoints on 100% of banded areas. Evidence: `COOKBOOK-DB-VALIDATION-2026-12-26.md` (`t_58f98a7e`). |

## Field precedence table — subname & prereq ledger, rules v1.5.1

Added 2026-12-26 (owner ruling 2026-12-26, verbatim: *"Approve rules follow up"*, in direct reply to
the follow-up proposal; evidence `t_791e441b`). Rules home is Go `head/internal/pipeline/oracle`
(`RulesVersion = "1.5.1"`). Scope is strictly the two rows below; all other v1–v1.5 rules are unchanged.

| Field / recipe | Primary | Fill / fallback order | Supersedes & evidence |
| --- | --- | --- | --- |
| `npc` `subname` | **EG Link `creature_details.title`** (non-blank after `strings.TrimSpace`, emitted `rstrip`ped on `world:eglink`) | Polestar `subname` (non-blank after `strings.TrimSpace`, `world:polestar`); when both non-blank and `rstrip` values differ, emit conflict-ledger row carrying the Polestar loser value (`layer` = `world:polestar`, `conflict_with_layer` = `world:eglink`, same convention as `npc.name` conflicts); never emit blank `""` `subname` | Adds explicit subname governance: `npc` `subname` had **no `ORACLE.md` v1 row** and was an `oracle.go` P-only code default; now governed by this explicit v1.5.1 row (`E → P` + ledger). EG build **71542** server-observed titles matched external subtitle checks **4/4** on `15078` (`Fishing Extravaganza Prizes`), `251364` (`Weapon Merchant`), `272633` (`Elder Farseer`), `264508` (`Messenger of the Wild King`) vs Polestar wrong **4/4** (permuted swap pairs). Cross-layer pool: shared both non-empty **1,676**, equal **1,635**, **differ 41**. Evidence: `/home/ian/notthott-artifacts/EXTERNAL-MYSTERIES-2026-12-26.md` (`t_791e441b`). |
| `quest` `Prerequisites` (`prereq`) | **Unchanged winner: Polestar `quest_prereq` only** (`world:polestar`) — EG prereqs stay ignored per v1; Questie is **never** used as winner or fill | Adds conflict-ledger logging only: when Polestar base prereq is emitted **and Questie's positive pre-ID set is non-empty (Q-empty treated as missing/absent, never conflicting)** and Questie `pre_quest_single`/`pre_quest_group` positive pre-ID set (`id <= 0` artifacts such as `-4962`/`-4963` excluded; `breadcrumb` kind excluded) differs from Polestar's `pr.Pre` ID set (ID-set compare only — `mode`/`breadcrumb` differences alone do not trigger), emit conflict row on `world:questie` with `conflict_with_layer` = `world:polestar`. Conflict `value` is a JSON array of `prereq` objects (`breadcrumb: false`, `quest`, `mode` = exact Questie relation kind string `pre_quest_single`/`pre_quest_group`, never guessed `any`/`all`), deduped by ID preferring `pre_quest_single` and sorted by ID ascending. | Winner unchanged from v1 `Prerequisites` row (`Polestar` only — never Questie base/fill); when Polestar `pPrereqs` is empty, neither base nor conflict rows are emitted. Evidence from fry `/home/ian/notthott-artifacts/EXTERNAL-MYSTERIES-2026-12-26.md` (`t_791e441b`): measured **77** prereq conflict rows emitted (all from both-nonempty differing ID sets; 0 empty `[]` conflicts; 1,217 Q-empty quests excluded as missing rather than conflicting), P winner supported on tested Wowhead Series checks (Q-superset cases inconclusive from markdown, so ledger-only annotation never overrides P). |

## Field precedence table — trainer-service synthesis & item-learn availability gate, rules v1.6

Added 2026-12-29 (owner-directed P0 data-accuracy fix after live answers contradicted target-source
cross-checks; card `t_63ed5b39`). Rules home remains Go `head/internal/pipeline/oracle`
(`RulesVersion = "1.6"`). Scope is strictly the two rows below; all other v1–v1.5.1 rules are unchanged.

| Field / recipe | Primary | Fill / fallback order | Supersedes & evidence |
| --- | --- | --- | --- |
| Trainer services (who trains spell X) — **supersedes the v1.3 row** | **Synthesized `trainer_service` relation** (`layer = oracle:synth-trainer`, rule `trainer-synthesis-v1.6`, target build `1.60.1.71619`), one statement per spell read by Ask, `/api/v1` and the record page (cross-surface parity). Per spell: when the spell is in the embedded cross-checked reference map (`head/internal/pipeline/oracle/data/trainer_reference_forever.json`, `layer = reference:wowhead-forever`, `retrieved_at = 2026-12-29`, `target_build = 1.60.1.71619`, 4 spells 116/205/5143/591, NPC IDs + source URL only) | membership = the reference NPC set exactly (`derivation = cross_checked_reference`); corroborated by `world:eglink` observed rows where present (`eg_observed: true` + EG costs/provenance in `sources[]`) and labeled `annot:cjber` class-curriculum level/fee where present; **no extra unverified NPCs added** — cjber-only / EG-only conflicts counted in the per-spell `synthesis` statement (`excluded_count`, `excluded_npcs`, `conflict_summary`), never user-facing options. **When the spell is NOT in the reference map:** union `world:eglink` observed rows (`derivation = observed`, layer `world:eglink`, build `1.60.1.71542`) with `annot:cjber` `class_trainers` × `class_spells` rows (`derivation = class_curriculum_inferred`, layer `annot:cjber`, build `1.60.1.71542`, `level` + `fee_copper` from `class_spells`, attribution `cjber (GPL-3.0-or-later; CMaNGOS classic-db server-derived)`), **except** no inference for any NPC whose held `world:eglink` trainer row lists services omitting this spell (observed-specialist guard). Entries deduped on `(npc_id, spell_id)`. | Supersedes the v1.3 EG-only trainer row ("EG Link `trainers` … never merged into EG services"): measured wrong for spell 116 (only 2 EG trainers vs 29 cross-checked trainer NPCs; portal specialists 2492/5957/5958 wrongly inferred). Evidence: card `t_63ed5b39` body (Wowhead Forever cross-check URLs for spells 116/205/5143/591, retrieved 2026-12-29; 4 new Forever NPC IDs verified present in live PG `entities`). Layer label `oracle:synth-trainer` keeps `v_field_provenance` accurate; first-party gap unchanged (client export has no trainer-service table). `annot:cjber` rows stay server-derived annotation, never presented as observed or client-verified. |
| Spell item-taught learn sources (`learned_from_items`) | client `ItemXItemEffect` → `ItemEffect` TriggerType=6 (tier 0, build `1.60.1.71619`), **gated at build time** | Keep an edge in the primary `learned_from_items` statement only when **both** hold: (1) the item's client `Item.ClassID` does not map to an `OBSOLETE` `ItemClass` name (pinned `ItemClass` rows 4/9/11/15: `Jewelry(OBSOLETE)`, `Generic(OBSOLETE)`, `Money(OBSOLETE)`, `Permanent(OBSOLETE)`), **and** (2) the item has >0 held acquisition sources (`item_source` designed/recorded rollup non-empty or `recorded_base_sources > 0`, vendor stock entry, or quest `item_rewards` item). Excluded edges move to the non-primary provenance property `learned_from_items_unconfirmed` with a reason list (`obsolete_item_class:<id>`, `no_held_acquisition_source`) and the label `unconfirmed DB2 item link, no acquisition source` — never linked in the primary learn block. | Supersedes the ungated client item-learn reading (card `t_330df9ab`): spell 116's slot-0 DB2 edge was `Tome of Frostbolt` (item 3090, `ItemClass` 9 `Generic(OBSOLETE)`, 0 held acquisition sources) and its use spell is generic `'Learning'` (402265). Measured wrong as a primary learn source. Evidence: card `t_63ed5b39` body + orchestrator corroborating note 2026-12-29. |

### v1.6.1 amendment (2026-12-29)

The v1.6 trainer-service precedence row is amended (v1.6 History text preserved):

- `reference:wowhead-forever` is **retired from serving** after owner review of the live
  `/ask?q=who teaches Frostbolt rank 1?` answer; it may only appear in offline QA
  cross-check notes, never in `statements`, API fields, page HTML, Ask prose or
  provenance strings.
- `annot:foreverfraddons` replaces it: exact per-NPC trainer rows decoded from the
  pinned `foreverfraddons/forever-db` sqlite (commit `4d1999f…`, sqlite sha256
  `03146a90c9259b1ea8988f79e495963dd3d54538bfc51bc0df2fc24d09b909dd`, `slice_build=2026-12-29`,
  `target_client_build=1.60.1.71542`; `trainer.s` keys decode via `tspell.learn`;
  attribution `Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)`).
  Rows whose learned spell target is not held in the client export's `SpellName`
  are skipped and counted in the build log.
- `annot:cjber` class-curriculum inference (`class_curriculum_inferred`) is removed
  from the primary `trainer_service` relation — coarse class-level rows inflated
  portal specialists and over-counted exact sets. The cjber import stays for its
  other consumers.
- Precedence: `annot:foreverfraddons` ∪ `world:eglink` observed rows, deduped on
  `(npc_id, spell_id)`. Where both hold a pair, the observed row's cost/service
  fields stay primary (never overwritten) and both sources are carried; union
  membership is preserved.
- **Additive-only properties 2026-12-29 (no rules_version bump):** `item_source.sold_by`
  and `quest.starter_items` from `annot:foreverfraddons` (pinned slice `4d1999f`,
  sha256 `03146a90…`; attribution `Data from foreverfraddons/forever-db (GPL-3.0;
  CC BY-SA 4.0 parts)`); join-gated to held `item`/`quest`/`npc` entities; never
  overwrite client `BuyPrice` or existing `item_source.designed`/`recorded` or
  `quest.givers`. `sold_by` is one statement per item (sorted held vendor NPC ids,
  empty vendor arrays emit nothing); `starter_items` is one statement per quest
  (sorted item links, mirroring the `givers` typed-link envelope, never folded into
  `givers`/`giver_npcs`). No precedence or food-chain rule changed.
- **Additive-only property 2026-12-29 (no rules_version bump, Slice 2):** `item_source.dropped_by`
  from `annot:foreverfraddons` (same pinned slice `4d1999f`, sha256 `03146a90…`, same
  slice attribution); join-gated to held `item` and `npc` entities, one statement per item
  whose `value_json` carries entries `{npc_id, chance_per_10000}` sorted by `npc_id`.
  `chance_per_10000` is the raw slice integer in per-10,000 units (max `10000` = 100%);
  `0` means known drop with unknown/unmeasured rate and is displayed as `rate unknown`,
  never `0%`. Never overrides `item_source.recorded`, existing `item_source` properties
  (`designed`/`recorded`/`recorded_base_sources`/`chance`/`sold_by`), or client data.
  No precedence or food-chain rule changed.
- **Additive-only property 2026-12-29 (no rules_version bump, Slice 4):** `item_source.crafted_by`
  from `annot:foreverfraddons` `tbl='recipe'` (same pinned slice `4d1999f`, sha256 `03146a90…`,
  same slice attribution); join-gated to held `item`/`npc` entities and aggregated to ONE
  statement per crafted item carrying `recipes` sorted by `recipe_spell_id` with skill line,
  required/yellow/grey skill, `learnable_skill_source` provenance (`k` badge: 1 →
  `trainer_observed`, 2 → `warcraft_wiki_forever`, missing → `server_derived`), held trainer
  NPC ids, held recipe-book item ids and exact reagent quantities (verified item ids only);
  `skill_line_name` decoded from first-party client `SkillLine.DisplayName_lang`
  (`1.60.1.71619`, empty when the ID is absent). Never overrides existing `item_source`
  properties or client data. No precedence or food-chain rule changed.
- **Additive-only property 2026-12-29 (no rules_version bump, Slice 5):** `item.recipe_teaches`
  from `annot:foreverfraddons` `tbl='recipe'` `i` field (same pinned slice `4d1999f`, sha256
  `03146a90…`, same slice attribution); ONE statement per held recipe-book item carrying sorted
  unique `spell_ids` for pairs that pass BOTH held `item`/`spell` entity existence and exact
  first-party client `ItemEffect` `TriggerType=6` pair membership on `1.60.1.71619`
  (`client_corroboration`); pairs failing any gate are skipped and logged. Feeds the item Teaches
  block (rule `recipe-book-client-crosschecked`) and Ask `item.teaches`; never modifies the
  rules-v1.6 `learned_from_items` gate or its zero-source item 3090 exclusion.
- **Additive-only property 2026-12-29 (no rules_version bump, Slice 6):** `npc.service_flags`
  from `annot:foreverfraddons` `tbl='nsvc'` (same pinned slice `4d1999f`, sha256 `03146a90…`,
  same slice attribution); ONE statement per held `npc` entity carrying sorted unique raw `flags`
  letters, sorted machine `services` codes, `count` and `derivation: "server_npcflag"`
  (server npcflag-derived flags, never player-observed); unknown letters are ignored and counted,
  rows whose NPC is absent or carry no known service are skipped and logged. Feeds the NPC
  Services block, `/api/v1/npcs/{id}` `fields.services`, and Ask `npc.service_flag`/`npc.services`;
  never overrides existing `npc` fields. No precedence or food-chain rule changed.
- **Additive-only property 2026-12-29 (no rules_version bump, Slice 7):** `skill_line.rank_trainers`
  from the `annot:foreverfraddons` prank JSON slice (same pinned slice `4d1999f`, sha256
  `959778ef…`, same slice attribution): ONE statement per held `skill_line` entity (20 lines;
  skill line 242 excluded — no client `SkillLine` row) carrying client `SkillLine.DisplayName_lang`,
  per-step `rank_label` (`Apprentice`/`Journeyman`/`Expert`/`Artisan`) and sorted unique `npc_ids`
  (543 held triples; held profession-rank trainer lists — server and recorded list data, not a
  complete player-observed census). Feeds the NPC Profession training block,
  `/api/v1/npcs/{id}` `fields.profession_ranks_taught`, and Ask `profession.rank_trainers`; never
  overrides existing `npc` fields. No precedence or food-chain rule changed.
- **Additive-only property 2026-12-29 (no rules_version bump, Slice 10):** every `item_source.crafted_by`
  recipe object carries client-verified skill-up breakpoints `yellow_skill` (`SkillLineAbility`
  `TrivialSkillLineRankLow`) and `grey_skill` (`TrivialSkillLineRankHigh`) from the first-party client
  sqlite (build `1.60.1.71619`) with `skill_threshold_source = "client SkillLineAbility (1.60.1.71619)"`;
  measured 2,249/2,249 emitted recipes resolve and match (`learnable_skill` and all other recipe
  fields unchanged; `MinSkillLineRank` never used). No precedence or food-chain rule changed.
- **Additive-only property 2026-12-29 (no rules_version bump, Slice 11):** `npc.limited_stock`
  from `annot:foreverfraddons` `tbl='vlim'` (same pinned slice `4d1999f`, sha256 `03146a90…`,
  same slice attribution): ONE statement per held `npc` entity carrying `entries`
  `{item_id, max_count, restock_seconds}` sorted by `item_id`, `count`, and
  `derivation: "server_npc_vendor"`. `max_count` is the base stock capacity and
  `restock_seconds` is the base restock interval from server `npc_vendor` config (`maxcount` /
  `incrtime`) — never live remaining stock, live countdown timer, or player-observed; unknown
  NPCs/items are skipped and logged. Feeds read-only `stock_max`/`restock_seconds` annotations on
  item `sold_by` and NPC `vendor_stock` rows, the item Sold by / NPC Sells notes, and Ask
  `item.limited_stock`; never overrides existing `npc`/`item_source`/`vendor` fields or counts.
  No precedence or food-chain rule changed.
- **Additive-only property 2026-12-29 (no rules_version bump, Slice 12):** `quest.object_givers`
  from `annot:foreverfraddons` `tbl='qg'` `'o'` refs (same pinned slice `4d1999f`, sha256
  `03146a90…`, same slice attribution; `'c'` NPC refs counted and NOT imported): ONE statement per
  held `quest` entity carrying `object_ids` sorted unique object ids, `count`, `derivation:
  "server_qg_object_refs"`, and provenance; join-gated to held `quest` and `object` entities
  (skipped pairs logged). Feeds quest API/HTML `Object starters`, non-duplicating object page
  `Additional object-started quests` (read-time union with `object.quest_ids`, delta only), and Ask
  `object.quests`; never overrides existing `quest.givers`/`object.quest_ids` fields or counts.
  No precedence or food-chain rule changed.
- **Additive-only properties 2026-12-30 (no rules_version bump, Slice 15):** `quest.ffdb_giver_npcs`
  (344 statements / 390 net-new NPC pairs) and `quest.ffdb_finisher_npcs` (181 statements / 183
  net-new NPC pairs) from `annot:foreverfraddons` `tbl='qg'` / `tbl='qe'` `'c'` NPC refs (same
  pinned slice `4d1999f`, sha256 `03146a90…`, same slice attribution; `'o'` object refs counted and
  handled by Slice 12 `object_givers`): ONE statement per held `quest` with >= 1 net-new NPC,
  carrying sorted unique `npc_ids`, `count`, `derivation` (`server_qg_npc_giver_fill` /
  `server_qe_npc_finisher_fill`) and provenance; join-gated to held `quest` and `npc` entities and
  subtracting NPC links already held in `quest.givers` / `quest.finishers`. Feeds a read-time union
  into `quest.givers` (Ask), `quest.turn_in` (Ask), quest API `fields.givers` / `fields.finishers`,
  and quest HTML `Given by` / `Finished by`; never modifies the stored `quest.givers` /
  `quest.finishers` statements or `quest.fact`. No precedence or food-chain rule changed.

## History

- v1 — 2026-12-22: created from the owner-approved clarify rulings (`PLAN.md` §17). Same day, the
  owner added the **client-tier-0 rule**: client data is always top of the food chain for the Oracle;
  discover everything client data can provide → `CLIENT-COVERAGE.md` (card `t_b95976f5`); any field a
  lower tier holds must carry a recorded client-gap.
- v1.1 — 2026-12-22: owner added the **Blizzard Battle.net API** to tier 0 alongside the client
  export (first-party official source, ahead of QuestieDB/Polestar/EG; client wins on fields it
  stores, API disagreements logged, API usable only where a live probe confirms namespace + field +
  build) → `docs/evidence/BLIZZARD-API-COVERAGE.md` (card `t_1623400a`).
- Presentation guard — 2026-12-22 (QA-10 RED-10-3, rules v1 unchanged): `schema.oracle_quest`
  treats `temp text …` placeholder quest text as missing (`placeholder_text` reason) per
  principle 5 above.
- v1.2 — 2026-12-22: **spell-tooltip precedence rows** added (§ above) — all 12 ORACLE rulings
  from the `t_c8964228` decision batch: `1A, 2=$xN→EffectChainTargets (mapped), 3B, 4A, 5A,
  6C+7B, 8A, 9A+C, 10A, 11A, 12A`. Source: `ORACLE-SPELL-TOOLTIP-DECISIONS.md` (fry's 1-3-1
  brief, commit `b13af1d`) + the ruling comments on card `t_c8964228`. Notable supersession:
  Q2 is ruled as **mapped** (`$xN` → `SpellEffect.EffectChainTargets`, 18/18 Wowhead /forever +
  ForeverDB page evidence) rather than the brief's conservative "leave unresolved". Tooltips
  resolve from the tier-0 client export only; no rules-v1 world-field row changed.
- v1.3 — 2026-12-23: **held-data parity precedence rows** added (§ above, owner ruling D1=A,
  `PLAN.md` §17; `docs/evidence/HELD-DATA-PARITY-BRIEF.md` §5.1–5.2, `rules_version = "1.3"`): Polestar item
  sources (refines v1 row, EG Link annotation + 395 `item_source.chance` ledger rows), EG Link
  vendor stock (client `BuyPrice` tier 0), EG Link trainer services + `annot:cjber` separately
  labelled server-derived trainer annotation, and `annot:cjber` zone level ranges (42 derived
  rows). `notthott oracle build` gains optional `--annot` input and builds `oracle_item_sources`,
  `oracle_vendors`, `oracle_vendor_stock`, `oracle_trainers`, `oracle_trainer_services`,
  `oracle_trainer_annotations`, and `oracle_zone_levels`.
- v1.4 — 2026-12-23: **zone level-range derivation** added (§ above, owner ruling D4=B + O1 yes,
  `PLAN.md` §17; `docs/evidence/ZONE-LEVEL-DERIVATION-BRIEF.md` §4–§7; binding co-signed criteria O2–O4 in
  `DECISIONS-LOG.md`, `rules_version = "1.4"`). Supersedes the v1.3 zone-level row (without
  deleting it) and extends `oracle_zone_levels` with `method`, `tier`, `formula`, `sample_n`, and
  `inputs_json` (dropping `confidence`, making `ui_map_id`/`source_commit`/`source_build` nullable).
  Derives 826 / 1,421 areas (58.1%) — 42 anchors (40 `anchor_wiki`, 2 `anchor_client`) + 784 derived
  (706 `derived_client_exploration`, 66 `derived_quest_levels`, 12 `derived_npc_levels`; 73 tier-1 +
  711 tier-2) — covering 131 / 131 resolved oracle world-content areas (135 zone IDs incl. 4
  unresolvable); 595 / 1,421 areas stay `zone_level_not_derivable`. Exact integer compare logs 179
  `zone_level` conflict rows across 93 areas.
- v1.5 — 2026-12-26: **level & zone recipes update** (owner ruling 2026-12-26, verbatim: *"I approve
  recommended defaults after pool check"*; `RulesVersion = "1.5"`). Rules home is Go
  `head/internal/pipeline/oracle` (legacy Python `toolkit/notthott/oracle.py` superseded for the
  Go-served cookbook). Supersedes only: v1 `quest.level` primary/fill (now `E (>0) → Q → P`), the held
  oracle's `npc.level` rule (now point-vs-span demotion then `Q → P → client(CreatureID) → E`), and
  v1.4 zone rules for `anchor_wiki` Tier-0 position (now `anchor_forever > anchor_client >
  anchor_wiki`), `derived_client_exploration` scope (open-world `Map.InstanceType == 0` only), and
  dual-kind divergence (single loop emits both `zone.level_range` and `zone_level.level_range` with
  `rules_version="1.5"`). `quest.title`/`quest.zone` and frozen O3 percentiles unchanged. Evidence:
  `/home/ian/notthott-artifacts/LEVEL-POOL-VALIDATION-2026-12-26.md` and
  `/home/ian/notthott-artifacts/COOKBOOK-DB-VALIDATION-2026-12-26.md` (`t_58f98a7e`); ops record
  `docs/evidence/RULES-V15-COOKBOOK-2026-12-26.md`.
- v1.5.1 — 2026-12-26: **subname precedence & prereq conflict ledger** (owner ruling 2026-12-26,
  verbatim: *"Approve rules follow up"*, in reply to the follow-up proposal; `RulesVersion = "1.5.1"`).
  `npc.subname` moves from the unruled `oracle.go` P-only default to explicit EG Link
  `creature_details.title` (non-blank) → Polestar `subname` with Polestar-loser conflict ledger rows;
  `quest.prereq` keeps Polestar `quest_prereq` winner unchanged and adds conflict-ledger-only rows only
  when both Polestar and a non-empty positive Questie `pre_quest_single`/`pre_quest_group` pre-ID set exist
  and differ (`id <= 0` excluded; Q-empty treated as missing, not conflicting) — measured **77** conflicts
  (0 empty `[]` rows).
  Evidence: `/home/ian/notthott-artifacts/EXTERNAL-MYSTERIES-2026-12-26.md` (`t_791e441b`); recipe and
  self-test record `docs/evidence/RULES-V151-COOKBOOK-2026-12-26.md`.
- v1.6 — 2026-12-29: **trainer-service synthesis + item-learn availability gate** (owner-directed P0
  data-accuracy fix, card `t_63ed5b39`; `RulesVersion = "1.6"`). Trainer services move from the
  EG-only observed slice to ONE synthesized `trainer_service` relation (`layer = oracle:synth-trainer`,
  rule `trainer-synthesis-v1.6`): reference-backed exact NPC sets for the 4 cross-checked spells
  (`reference:wowhead-forever`, embedded `data/trainer_reference_forever.json`, retrieved 2026-12-29)
  with EG observed corroboration + labeled cjber level/fee, and observed ∪ annot:cjber
  class-curriculum union for unlisted spells with the observed-specialist guard; conflicts are
  counted in the per-spell `synthesis` statement, never added as extra NPCs. Client item-taught
  learn sources (`learned_from_items`) are now gated at build time: kept only when the item has a
  non-obsolete `ItemClass` AND >0 held acquisition sources; excluded edges move to the non-primary
  `learned_from_items_unconfirmed` provenance note.  Supersedes the v1.3 trainer-services row and the
  ungated item-learn reading; History preserved above.
  *(Superseded 2026-12-29 by v1.6.1: serving now uses `annot:foreverfraddons` + `world:eglink`; `reference:wowhead-forever` and class-curriculum inference retired from `trainer_service` — see v1.6.1 below.)*
- v1.6.1 — 2026-12-29: **retire Wowhead trainer serving layer; independent per-NPC sources**
  (`RulesVersion = "1.6.1"`). `reference:wowhead-forever` retired from serving (offline QA
  cross-check notes only); `annot:foreverfraddons` exact per-NPC trainer layer added (pinned
  sqlite sha256, `trainer`→`tspell.learn`, tuple cost/level, GPL-3.0/CC BY-SA 4.0 attribution)
  unioned with `world:eglink` observed rows (observed fields primary on overlap);
  `annot:cjber` class-level inference removed from primary `trainer_service` statements.
  Evidence: owner review of live `/ask` answer 2026-12-29; independent snapshot
  `foreverfraddons/forever-db 4d1999f` (slice_build 2026-12-29).
