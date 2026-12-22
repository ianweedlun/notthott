# Ask-Engine Decision Memo: Custom Core vs Reuse

**Date:** 2026-12-22
**Scope:** Private deterministic spike for `wowf` 1.60.1.71542 / enUS. No public deployment, API, data dump, or asset pack.
**Evidence:** 85/90 on `ask-eval-02.csv` (run 02, 90 rows incl. 24 new typo/synonym/word-order/multi-entity/unknown-term cases), 19/19 engine tests (89/89 full suite with test extras), 0 parse failures, 0 unreported gaps, 5 known parser-gap failures (no typo tolerance; no leading-entity parse without a cue), p50 0.15 ms / p95 6.12 ms per ask turn. Search baseline: 46/57 direct terms (11 misses = 4 true negatives + 3 unknown terms + 4 typo rows), 5/5 ambiguous candidate sets, 11/14 compare parts (2 missing-side compares + the three-way row), 2.30 estimated turns vs ask 1.0 (207); exact-ID and item/spell crowding fixes are in `search_merge.py` with 3 new tests.

## Decision

**Keep the custom deterministic core for the spike. Do not add PyDial, Rasa, or DialoStack as runtime dependencies.** The NLU is three intents and a small frame ontology; a library's generic dialogue/ontology/ML machinery is more maintenance surface than this task needs. Keep `AskEngine` as the parser seam: if phrase variety or compositional queries grow, swap the parser (HassIL or Lark) behind the same resolver/policy/executor, not the whole architecture.

This is a spike recommendation, not a public-launch approval. Public launch remains NO-GO pending G1–G8 and the separate owner go-ahead.

## What is built vs reused

| Component | Status | Notes |
|---|---|---|
| Intent detection (`item.fact`, `spell.fact`, `compare.items`, deferred clarify) | Built | Regex maps + explicit compare dispatch; no ML |
| Entity resolution (ID, exact/LIKE name, candidates, no fuzzy winner) | Built | Parameterized LIKE, capped, ambiguous returns candidates |
| Frame/slot selection and defaults | Built | Item core vs optional fields; spell "do" vs "about" field sets |
| Session state (follow-up, correction, compare pair, ambiguity not committed) | Built | JSON session, explicit events, capped history; export read-only |
| Compare handling (shared fields, missing sides, mixed/spell deferral) | Built | No one-sided compare; unsupported types clarify |
| Answer contract (provenance, build/hotfix, gaps, empty text, raw quality IDs) | Built | Reuses `schema.py` read model; `NULL` vs `""` preserved |
| Eval harness + same-query search baseline | Built | 90 rows (24 new typo/synonym/word-order/multi-entity/unknown-term), generated from raw SQL, JSON report, exit codes; 5 known parser-gap failures documented |
| GUS frame/slot architecture, one-facit clarification, 3–5 options, clarification cap | Concepts only | No code imported; implemented directly in the small policy |
| HassIL / Lark / PyDial / Rasa / DialoStack | Not adopted | See options below |

## Options considered

| Option | Fit | Cost / risk | Use? |
|---|---|---|---|
| Custom regex/tokenizer (built) | Best for 3 high-precision frames; smallest dependency | Maintenance grows with phrase variants; needs a golden set and parser seam | **Yes for v1 spike** |
| HassIL (Apache-2.0) | YAML templates, alternatives/optional/permutations; good for phrase variants | Parser only; still need resolver/policy/executor; another grammar format to maintain | Revisit if variants explode; parser-only swap |
| Lark (MIT) | CFG/AST, parse errors, compositional queries | More machinery than 3 frames; overkill until queries compose (ranks/builds/constraints) | Revisit for compositional phase |
| PyDial (Apache-2.0) | Research toolkit: ontology slots, HDCPolicy, NLG, RL benchmarking; speech-oriented | Adaptation expected; speech/benchmarking weight not needed for text web; policy plumbing only if that use case appears | No for text v1 |
| Rasa (Apache-2.0) | Maintained; forms/slots + RulePolicy; ML-by-default | ML pipeline/integration contrary to strict no-model unless RulePolicy-only; large ecosystem/maintenance | No; only if learned NLU is justified later |
| DialoStack (MIT) | Deterministic FSM/frame slot-filling, schema/resume/corrections | Young, ROS 2/robot-specific, domain-specific; not a web-product drop-in | Pattern only; not a dependency |

## Maintenance risk and mitigations

- **Parser overfitting / phrase drift.** The regex map is tuned to the 90-row set. Mitigation: keep the golden set in CI; the 24 new rows include typo/synonym/word-order and fail closed rather than guessing, with 5 known gaps (no typo tolerance, no leading-entity cue). Treat a new phrasing as a parser change with a test, not a silent fallback; no fuzzy winner has been added.
- **Entity name collisions.** 18 Taming Rods, 5 map pieces, 78 Fireball spells. Mitigation: candidates, never a fuzzy winner; IDs win; ambiguous compares fail closed.
- **Schema/read-model drift.** `NULL` vs `""`, missing sparse rows, raw quality IDs. Mitigation: contract tests for empty-vs-NULL, generator expectations from raw SQL, regenerate on a pinned export and review diffs.
- **Session state bugs.** Ambiguity must not commit; corrections must update the session, not the export. Mitigation: the 12 session rows, the hash-immutability test, and explicit `session_event` in the eval.
- **Scope creep.** Spell compare, build/gear, NPC/quest, and freeform guidance are out of scope. Mitigation: explicit `clarify` reasons for deferred mixes, and no freeform generation.

## What would change this recommendation

- Query types expand beyond items/spells facts and item compares (spell compare, build/gear, NPC/quest) or become compositional (ranks, builds, constraints) → evaluate Lark/HassIL for parsing first, keep the resolver/policy/executor.
- A real product needs learned NLU (typos, multilingual, intent discovery) → Rasa only with an explicit no-model exemption or a RulePolicy-only design; measure against the same golden set before adopting.
- Speech or robotics dialogue → PyDial/DialoStack concepts become relevant; this spike is text-only.

## Recommendation

1. Ship the custom core as the private spike; keep `AskEngine` as the only parser seam.
2. Add the 90-row golden set to CI (or a fixture subset) so parser/session regressions fail closed.
3. Search cap fixes are done (`search_merge.py` + 3 tests): exact IDs are prioritized and item/spell results are balanced. Keep the FTS sidecar numeric-ID lookup as a follow-up; it is optional and not on the default path.
4. This run already includes typos/synonyms/word-order and measured 2 gaps; implement the deterministic typo fallback (edit-distance candidate re-run, exactly one candidate, no exact-name collision) and the leading-entity rule, then re-run to 90/90 before considering a parser-library swap.
