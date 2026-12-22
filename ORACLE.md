# ORACLE.md — the Notthott Oracle (synthesis layer)

Status: **owner-approved 2026-12-22** (clarify session; `PLAN.md` §17). This file is the spec.
The rules live in code (`toolkit/notthott/oracle.py`, versioned `ORACLE_RULES_VERSION`); when a rule
changes, bump the version and record the change in §History below.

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

1. **Client export is the oracle wherever the client stores the field — always at the top of the
   food chain** (build + hotfixes pinned). A community layer never overwrites a client-stored field.
   **Client-tier-0 rule (owner, 2026-12-22):** every field is first tested against the pinned client
   export (table.column; rows-with-value / rows-in-scope); a field is assigned to QuestieDB v2,
   Polestar or EG Link **only with a recorded client-gap** (no table/column, NULL for the in-scope
   rows, or an unconvertible join). The closing client coverage census (`CLIENT-COVERAGE.md`, card
   `t_b95976f5`) measures every entity kind and this table bottom-up; when it shows a client source
   for a field that the table assigns to a world layer, the rule moves to client (rules version bump
   + History entry). Until the census lands, each world-layer assignment must cite its client-gap
   evidence and re-check it when the census lands.
2. **World fields (the client does not store them)** use the field precedence table below. Fields
   with no field-specific rule use the fixed tie-break order (owner ruling):
   **client export > QuestieDB v2 > Polestar > EG Link**, and the disagreement is logged.
3. **Fill order:** when the primary layer lacks the value (absent row, NULL, empty), the next layer
   that has it supplies the value; `*_src` names that layer. An honest empty stays empty, a missing
   value stays missing (`empty` vs `missing` semantics preserved — never collapse them).
4. **One value per field on the page.** Different values from other layers are written only to the
   drawer via the conflicts ledger ("Also in <layer>: <value>").
5. **No invention.** No derived/inferred values rendered as facts (e.g. EG's derived `xp` is
   omitted). No proxies for missing data. Nulls stay null with honest reasons.
6. **Deterministic:** no LLM, no ad-hoc per-ID overrides in the oracle (per-ID corrections belong to
   the corrections workflow). Same inputs + rules version = same output.

## Field precedence table — rules v1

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
  `DEEP-SPIKE-POLESTAR-FOREVER-DB.md` §8).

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

## History

- v1 — 2026-12-22: created from the owner-approved clarify rulings (`PLAN.md` §17). Same day, the
  owner added the **client-tier-0 rule**: client data is always top of the food chain for the Oracle;
  discover everything client data can provide → `CLIENT-COVERAGE.md` (card `t_b95976f5`); any field a
  lower tier holds must carry a recorded client-gap.
