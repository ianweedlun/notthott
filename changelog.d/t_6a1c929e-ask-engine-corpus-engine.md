# Ask-engine card 2: the question corpus + the template engine (t_6a1c929e)

Added:

- `site/ask/` — the ask engine: `templates.yaml` (hassil intent grammar,
  authored against the 63-probe corpus) and `engine.py` (deterministic
  slot readers, a route table keyed to CAPABILITIES.md rows, and the
  three-outcome vocabulary: answer with a shipped route,
  refuse-missing-capability naming row/route/missing input, or the menu).
  The engine refuses to load when its route table and CAPABILITIES.md
  disagree about shipped status (`cap-drift`).
- `testing/fixtures/question-corpus/` — the 63-probe corpus re-authored
  in-tree (`questions.json`, README with the method, and the one-time
  `author_fixture.py`): snapshot provenance preserved verbatim,
  tree-native expectations derived from the title-shape grammar,
  deviations named per probe.
- `testing/ask_eval.py` — the corpus eval: 63/63 outcome match
  (`pass=1.000`, no guess), every answer naming a shipped route, every
  refusal naming row/route/missing input, three runs byte-identical,
  item-id resolution through the item-slice read-model fixture, and a
  `--self-test` whose six plants each die by name.
- CI contract step: the eval runs plain + `--self-test` on every push.

Deterministic throughout: no clock, no random, no set iteration in the
engine or the eval. No model anywhere — the engine is the vendored
hassil matcher plus readers.
