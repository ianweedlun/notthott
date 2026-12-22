# Notthott — Session Goal

## Goal

Make Notthott a working, provenance-first WoW Forever reference and ask experience. For this session, finish the private deterministic ask-engine spike so the product’s standout “ask” interface is measured, not just specced.

## Done when

1. `notthott ask` handles item/spell facts and item comparisons by ID/name, returns candidates for ambiguous entities, emits explicit partial/not-found states, includes build/hotfix provenance, and never silently guesses.
2. Follow-up/correction session state works: a follow-up can reuse the last entity and adjust fields; a correction updates the session, not the oracle or export.
3. The eval is expanded from the 16-row starter to a real 50–100 query set covering known-item, ambiguous, missing-data, not-found, comparison, and follow-up cases, and runs with `toolkit/validation/run_ask_eval.py`.
4. A search baseline is measured on the same queries. Report task success, entity/slot accuracy, parse failure and clarification usefulness, false-answer/gap rate, and time/turns versus search.
5. A short decision memo recommends a custom parser/dialogue core versus reuse of PyDial/Rasa/DialoStack concepts, records what is built/reused, and states maintenance risk.
6. The existing test suite stays green; no expected CSV/export is edited to hide a mismatch.

## Constraints

- Deterministic only; no LLM/freeform answer generation.
- Private spike only: no public deployment, public API, data dump, or asset pack.
- No bulk export or redistribution.
- Art is optional display-only under the owner’s recorded risk acceptance; keep it outside the repo, build, source, and distributable packages; no downloads/asset packs.
- Keep the public layer display-only/free/noncommercial; do not open-license or redistribute Blizzard data/art.
- Treat the owner’s art risk acceptance as recorded; do not re-argue it.
- Community annotations never override oracles or expected exports.
- Public launch/site deployment remains behind a separate explicit owner go-ahead.

## Current context

- Repo: `/home/ian/projects/notthott`
- Private export: `/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite`
- Current scaffold: `toolkit/notthott/ask.py`
- Eval runner: `toolkit/validation/run_ask_eval.py`
- Run 01: 16/16 on the fresh export; `toolkit/validation/ASK-EVAL-RUN-01.md`
- Run 02: 66/66 on the expanded set; `toolkit/validation/ASK-EVAL-RUN-02.md`
- Decision memo: `ASK-DECISION-MEMO.md`

## Completion record (2026-12-22)

All six done-when items are complete for the private spike.

1. `notthott ask` handles item/spell facts and item comparisons by ID/name, returns candidates for ambiguous entities, emits explicit partial/not-found states, includes build/hotfix provenance, and never silently guesses.
2. Follow-up/correction session state works: follow-ups reuse the last entity and adjust fields; corrections update the session, not the oracle/export (hash-immutability test); ambiguity does not commit; "the other one" resolves the pair's other side.
3. The eval is expanded to 66 queries (within the 50–100 target) covering known-item, ambiguous, missing-data, not-found, comparison, deferred spell-compare, and 12 follow-up/correction turns, and runs with `toolkit/validation/run_ask_eval.py`.
4. A search baseline is measured on the same queries: direct 35/39 (4 true negatives), ambiguous 5/5, compare parts 8/10 (2 missing-side compares), plus latency and 2.41 vs 1.0 estimated turns. Search-merge fixes for exact IDs and item/spell crowding are in `search_merge.py` with 3 new tests. The report (`ASK-EVAL-RUN-02.md`) records task success, entity/slot accuracy, parse failures (0), clarification usefulness (16), false answers/gaps (0/0), and time/turns versus search.
5. `ASK-DECISION-MEMO.md` recommends the custom deterministic core over PyDial/Rasa/DialoStack, records built vs concepts-only, and states maintenance risk and the parser seam.
6. The test suite is green: 89/89 with test extras in a clean venv (75 run + 2 skipped without extras). No expected CSV/export was edited to hide a mismatch; the eval generator reads raw SQL and regenerates from the pinned export.

**Artifacts:** `ASK-EVAL-RUN-02.md`, `toolkit/validation/ask-eval-02.csv`, `toolkit/validation/ask-eval-report-02.json`, `toolkit/validation/make_ask_eval.py`, `toolkit/validation/run_ask_eval.py`, `toolkit/notthott/ask.py`, `toolkit/tests/test_ask.py`, `PLAN.md` §14, this record.

Public launch remains **NO-GO** pending the G1–G8 rights/risk review and a separate explicit owner go-ahead. Stop point reached.