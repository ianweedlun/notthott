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

## First actions

1. Add minimal session state for follow-ups and corrections.
2. Expand the eval to 50–100 queries and run it against the private export.
3. Build the search baseline and record failures/mismatches.
4. Write the decision memo and report measurements.

Stop after the decision memo and report; do not start the public site/UI yet.