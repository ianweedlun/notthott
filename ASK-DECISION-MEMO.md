# Ask-Engine Decision Memo: Custom Core vs Reuse

**Date:** 2026-12-22
**Scope:** Private deterministic spike for `wowf` 1.60.1.71542 / enUS. No public deployment, API, data dump, or asset pack.
**Evidence:** 90/90 on `ask-eval-02.csv` (run 02, 90 rows incl. 24 new typo/synonym/word-order/multi-entity/unknown-term cases; 0 failures, exit 0), 28/28 ask-engine tests (89/89 full suite with test extras), 0 parse failures, 0 false answers, 0 unreported gaps, p50 ≈0.2 ms / p95 ≈70–180 ms per ask turn (one-time name-index build plus a banded scan on the first fallback row; exact figures in the committed report and sensitive to machine load; ID/LIKE turns stay sub-millisecond). Search baseline: 46/57 direct terms (11 misses = 4 true negatives + 3 unknown terms + 4 typo rows), 5/5 ambiguous candidate sets, 11/14 compare parts (2 missing-side compares + the three-way row), 2.30 estimated turns vs ask 1.0 (207); exact-ID and item/spell crowding fixes are in `search_merge.py` with 3 new tests.

## Decision

**Keep the custom deterministic core for the spike. Do not add PyDial, Rasa, or DialoStack as runtime dependencies.** The NLU is three intents and a small frame ontology; a library's generic dialogue/ontology/ML machinery is more maintenance surface than this task needs. Keep `AskEngine` as the parser seam: if phrase variety or compositional queries grow, swap the parser (HassIL or Lark) behind the same resolver/policy/executor, not the whole architecture.

This is a spike recommendation, not a public-launch approval. Public launch remains NO-GO pending G1–G8 and the separate owner go-ahead.

## What is built vs reused

| Component | Status | Notes |
|---|---|---|
| Intent detection (`item.fact`, `spell.fact`, `compare.items`, deferred clarify) | Built | Regex maps + explicit compare dispatch; no ML |
| Entity resolution (ID, exact/LIKE name, bounded typo fallback, candidates, no fuzzy winner) | Built | Parameterized LIKE plus a banded edit-distance fallback (budget ≤2) that is accepted only after re-resolution yields exactly one candidate; ambiguity returns candidates |
| Frame/slot selection and defaults | Built | Item core vs optional fields; spell "do" vs "about" field sets |
| Session state (follow-up, correction, compare pair, ambiguity not committed) | Built | JSON session, explicit events, capped history; export read-only |
| Compare handling (shared fields, missing sides, mixed/spell deferral) | Built | No one-sided compare; unsupported types clarify |
| Answer contract (provenance, build/hotfix, gaps, empty text, raw quality IDs) | Built | Reuses `schema.py` read model; `NULL` vs `""` preserved |
| Eval harness + same-query search baseline | Built | 90 rows (24 new typo/synonym/word-order/multi-entity/unknown-term), generated from raw SQL, JSON report, exit codes; 90/90 after the deterministic fallback fixes, no known gaps |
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

- **Parser overfitting / phrase drift.** The regex map is tuned to the 90-row set. Mitigation: keep the golden set in CI; the 24 new rows include typo/synonym/word-order and fail closed rather than guessing. The two fallbacks are bounded and re-resolved, not open-ended: edit distance ≤2 with a unique result after re-resolution, and a trailing-field split that only fires after a literal miss. Treat a new phrasing as a parser change with a test, not a silent fallback.
- **Fuzzy false positives / latency.** A distance-2 scan can propose a near-miss and costs a one-time index build (~60–90 ms) plus a ~25–80 ms scan per fallback on this export. Mitigation: the correction is only a hypothesis — the resolver re-run must return exactly one candidate, ties are ambiguous, fragments under 6 characters skip the fallback, and the primary ID/LIKE path is untouched. Accepted p95 cost is recorded in `ASK-EVAL-RUN-02.md`; if the engine ever moves to a network/service boundary, replace the scan with an indexed/edition-aware matcher and re-run the 90 rows.
- **Entity name collisions.** 18 Taming Rods, 5 map pieces, 78 Fireball spells. Mitigation: candidates, never a fuzzy winner; IDs win; ambiguous compares fail closed; a corrected name that maps to several items (duplicate names) is ambiguous.
- **Schema/read-model drift.** `NULL` vs `""`, missing sparse rows, raw quality IDs. Mitigation: contract tests for empty-vs-NULL, generator expectations from raw SQL, regenerate on a pinned export and review diffs.
- **Session state bugs.** Ambiguity must not commit; corrections must update the session, not the export. Mitigation: the 12 session rows, the hash-immutability test, and explicit `session_event` in the eval.
- **Scope creep.** Spell compare, build/gear, NPC/quest, and freeform guidance are out of scope. Mitigation: explicit `clarify` reasons for deferred mixes, and no freeform generation.

## What would change this recommendation

- Query types expand beyond items/spells facts and item compares (spell compare, build/gear, NPC/quest) or become compositional (ranks, builds, constraints) → evaluate Lark/HassIL for parsing first, keep the resolver/policy/executor.
- A real product needs learned NLU (multilingual, intent discovery, open-ended phrasing) → Rasa only with an explicit no-model exemption or a RulePolicy-only design; measure against the same golden set before adopting. Bounded typo tolerance is already covered deterministically here.
- Speech or robotics dialogue → PyDial/DialoStack concepts become relevant; this spike is text-only.

## Recommendation

1. Ship the custom core as the private spike; keep `AskEngine` as the only parser seam.
2. Add the 90-row golden set to CI (or a fixture subset) so parser/session regressions fail closed.
3. Search cap fixes are done (`search_merge.py` + 3 tests): exact IDs are prioritized and item/spell results are balanced. Keep the FTS sidecar numeric-ID lookup as a follow-up; it is optional and not on the default path.
4. **Both parser gaps are implemented and the eval is 90/90** (see the decision record below). Keep the golden set in CI and re-run it on every parser change; a red run is a regression, not a known gap.

## Decision record: typo fallback + leading-entity split (run 02b)

**Problem.** Run 02 was 85/90: four typo rows returned `not_found` (the resolver was a plain `LIKE '%fragment%'`) and one bare leading-name-plus-field row (`Tigole's Boomstick item level?`) returned `not_found` because `_name_fragment` had no cue and no trailing-field rule.

**Options.**

| Option | Risk | Verdict |
|---|---|---|
| Closest-name winner (pick min edit distance, no re-resolution) | Invents an entity for typos that are genuinely ambiguous; fails the no-fuzzy-winner constraint | Rejected |
| Fuzzy on every lookup, including literal hits | Slow path on all queries; can override an exact LIKE hit | Rejected — fallback only after a literal miss |
| Edit distance ≤2 with a unique re-resolved candidate (chosen) | Needs a full name scan (~25–80 ms) and a one-time index; still fails closed on ties | **Yes** |
| Distance ≤3 / stemming / plural rules | Catches more typos but increases ties and false positives; not evidenced by the 90 rows | Rejected for now; revisit with a larger golden set |
| Leading name + trailing field always split | Would shadow literal names containing a field phrase | Rejected — split only after a literal miss, and only on a unique entity |
| LLM/freeform correction | Breaks the deterministic no-LLM constraint | Rejected |

**Pick.** (a) After a literal miss, scan that entity type's names with a banded Levenshtein (≤2, length-gated, trailing parenthetical annotations stripped from both sides), take the best distinct name, and re-run the existing resolver on it; accept only a single candidate with no duplicate-name collision, else return `ambiguous` with candidates. (b) After a literal miss, if the fragment ends in a known field phrase for the entity type, split it off and resolve the remaining name with the same literal resolver, accepting only a unique entity.

**Why these guards.** The correction/split is a hypothesis, never the answer: the acceptance test is the existing resolver, so a corrected name that maps to several items (e.g. duplicate "Taming Rod" names) still returns ambiguity. Ties between distinct names at the best distance are ambiguous, not a coin flip. Unknown names (`Zzyth's Renderpod`) remain `not_found` because nothing is within budget. The literal path keeps priority, so an item literally named `Foo item level` still beats the split.

**Cost/limitation accepted.** One index build per database file and entity type (~60–90 ms here) plus a ~25–80 ms scan per fallback; primary ID/LIKE turns stay sub-millisecond. Coverage is single edits within distance 2, including dropped apostrophes and trailing `(annotation)` qualifiers; transliteration, dropped spaces, and fragments under 6 characters are out of scope. If the engine outgrows a local process, swap the scan for an indexed matcher and re-run the 90 rows.
