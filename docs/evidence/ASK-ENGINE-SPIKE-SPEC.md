# Notthott — Private Ask-Engine Spike Spec

**Status:** Scaffold in progress 2026-12-22; private/local spike only. No public deployment, public API, data dump, or asset pack in this phase.  
**Build:** `wowf` `1.60.1.71542`, `enUS`, DBCache hotfix applied; use the private spike SQLite read-only.  
**Purpose:** Test whether a deterministic, GUS-style ask engine can be the product’s standout “ask” interface without an LLM or freeform answer generation.

## 1. Goal and non-goals

**Goal:** Prove that a narrow, task-based ask engine can answer common item/spell questions and comparisons with explicit provenance, honest gaps, and useful clarification — while staying faster and more predictable than search for known-item lookups.

**In scope:** Five core intents — `item.fact`, `spell.fact`, `compare.items`, `compare.spells`, `rank.items` — plus follow-up corrections and a search fallback.

**Out of scope:** Guides, comments, forums, NPC/quest content, “best/optimal” recommendations without a metric and data, combat DPS/spell-effect claims unless they exist in the data, bulk export, asset packs/downloads, public deployment, and any LLM/neural answer generation. Client art/icons/screenshots are optional and only under the owner’s risk-accepted public-art scope; they remain outside repo/build/source distributions.

## 2. Core intents

| Intent | Example | Slots | Answer contract |
|---|---|---|---|
| `item.fact` | “What is the item level of Recruit’s Pants?” / “Tell me about item 39.” | Entity (ID/name/alias); optional field (`item_level`, `quality_id`, `required_level`, `name`, `inventory_type`, `class_id`, `subclass_id`, `description`, etc.) | Return the requested field(s) from the canonical item read model, or say which fields are unavailable. |
| `spell.fact` | “What does spell 56 do?” / “Tell me about Stun.” | Entity (spell ID/name/rank if resolvable); optional field (`name`, `subtext`, `description`, `aura_description`) | Return requested spell text; if multiple ranks/names resolve, ask or show candidates. Do not invent rank/level/combat stats not present. |
| `compare.items` | “Compare Recruit’s Pants and Squire’s Pants.” | Two item entities; optional shared fields (`item_level`, `quality_id`, `required_level`, `name`, `inventory_type`, etc.) | Compare only fields available for both. If only one common field exists, say the comparison is limited. No unsupported stats. |
| `compare.spells` | “Compare spell 56 and spell 67.” | Two spell entities (both sides spell-cued; an uncued pair keeps the item default, one cue clarifies as mixed) | Mirror of `compare.items` over (`name`, `subtext`, `description`, `aura_description`). Record both values, `differing_fields`, `missing_by_side` (NULL per side), and `empty_text_by_side` (`""` is valid empty text). A side with no content text is `partial`. Ambiguity/miss on either side is explicit, never a one-sided answer. |
| `rank.items` | “Highest item level weapons.” / “Best plate chest for level 40.” | Optional class (weapon/armor), proficiency (cloth/leather/mail/plate), one slot word, optional `level N` cap (`RequiredLevel <= N`) | Deterministic SQL order by `ItemLevel DESC, ID ASC`, cap 5, DEPRECATED-named records excluded. The response discloses metric (always item level — “best” never silently means a stat), filters, cap, `total_matching` before the cap, and `tied_at_boundary`. Item-only. Unsupported metrics (DPS…), unsupported filters (weapon-type words), and spell ranks clarify with a named reason; zero matches is an explicit `not_found`, never invented rows. |

Spell compare and bounded item ranks landed in ask scope v2 (`ASK-EVAL-RUN-04.md`): `compare.spells` and `rank.items` as tabled above. Stat-weighted “best” intents remain out of scope until a metric exists in the data; the rank intent clarifies rather than substitutes.

## 3. Parser, entity resolution, and dialogue

- **Parser:** HassIL templates first for phrase variants; entity is an open wildcard resolved separately. Move to Lark/a formal grammar only if the query language becomes compositional. Keep `parse()` swappable.
- **Entity resolution:** exact IDs/names/aliases first, then FTS5/trigram/BM25. Return a small candidate list when ambiguous. No silent fuzzy match or guessed entity.
- **State/policy:** short-session frame state. If slots are complete and unambiguous, execute. If a slot is missing and the question changes, ask one clarification with 3–5 concrete options. If ambiguous, show candidates or a search fallback. Allow corrections (“actually ilvl 85”) and follow-ups (“what about the other one?”). Cap clarifications; show results/results alternatives when the user is stuck.
- **No freeform model:** templates plus structured facts. No generated prose, no “I think,” no hallucinated stats.

## 4. Data and answer contract

Reuse `toolkit/notthott/schema.py` and the existing canonical read model. Treat `NULL` as missing; `""` as valid empty text.

- **Item core:** `class_id`, `subclass_id`, `name`, `item_level`, `required_level`, `quality_id`. Optional: `material`, `icon_id`, `inventory_type`, `description`.
- **Spell core:** `name`. Optional: `subtext`, `description`, `aura_description`.
- Every answer includes build/locale/hotfix status, field availability/provenance, and explicit gaps. Missing data is `not available`/`partial`, never zero/blank-as-fact.
- Compare only shared, available fields. If a requested field is missing for either item, show the gap rather than omitting it silently.
- Client art/icons/screenshots: display only under owner risk acceptance; no repo/build/source inclusion, no downloads/asset pack/bulk export; text-only fallback. No bulk/export paths.

## 5. UX

Search-first omnibar remains primary. Ask is a side panel or inline mode. Clarifications are chips/options, not a blocking form. Show results or a search fallback whenever the engine is unsure. Keep it keyboard-first and accessible. Answers should be scannable: value, build/locale/hotfix, source/provenance, gap.

## 6. Evaluation and decision

**Eval set:** a focused set of 50–100 queries covering known-item direct questions, ambiguous names/ranks, missing fields, no-data, typos/corrections, and item comparisons; include a search baseline. Use the same private data and official validation approach.

**Metrics:** task success, entity/slot accuracy, parse failure rate, clarification usefulness, false-answer/gap rate, turns/time versus search, and user bypass/fallback rate. Do not count “sounded plausible” as success.

**Decision memo:** compare the custom core against PyDial/Rasa/DialoStack concepts. Record what is reused, what is built, maintenance risk, and whether the NLU is truly rule-based. Keep the custom core small: frame schema, state, policy, templates. Do not build a general chatbot platform.

**Definition of done:** private spike runs end-to-end; deterministic; no freeform LLM; explicit gaps; eval cases classified; direct known-item answers match the oracle; ambiguous cases either answer correctly or ask a useful question; no regressions versus search; decision memo written.

## 7. Scaffold status (2026-12-22)

`notthott ask --db <export.sqlite> "<query>"` returns a JSON result. Implemented: rule-based intent detection, ID/name resolution, candidate lists for ambiguous names, item/spell fact extraction, item and spell comparison, bounded item ranks, partial-gap status, and build/hotfix provenance. `toolkit/tests/test_ask.py` covers the synthetic cases; see `ASK-EVAL-RUN-04.md` for the latest full-suite count.
`run_ask_eval.py` runs the template and writes a JSON report; run 01 is 16/16
on the fresh export with `ASK-EVAL-RUN-01.md`. Next: expand the eval to 50–100
queries, add follow-up/correction state, and compare against search before
deciding custom-vs-reuse.