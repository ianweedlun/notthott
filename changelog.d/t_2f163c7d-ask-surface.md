# Ask-engine card 3: the /ask/ surface + omnibar dispatch (t_2f163c7d)

Added:

- `/ask/` — the ONE deterministic dispatch route added to the static-serve
  contract (`site/serve/notthott_site_server.py`, docstring amended):
  `?q=` plus last-turn slot params run the vendored-hassil engine and
  render the outcome — a link to the shipped page that answers, the named
  full-rule refusal (missing input + declared route, no link until
  shipped), or the menu. No model, no network, no clock anywhere in the
  path. The engine loads at startup and refuses to serve on cap-drift;
  names resolve through the served root's committed `search.json`, an
  ambiguous name is a named absence.
- Slot overrides (card 3's follow-up contract): a follow-up URL re-runs
  the last intent with overridden slots
  (`engine.answer_with_overrides`); its answer equals the fresh
  equivalent's. Unknown param keys are ignored, never guessed.
- The landing omnibar dispatches: a direct suggest match still opens its
  page; unmatched/question text now reaches `/ask/?q=`.
- Spell resolution proven: a recipe probe's name resolves to
  `/spell/<id>/` (engine `_RESOLVABLE` generalised; the eval resolves
  item, quest and spell through the read-model fixture).
- `testing/ask_serve_smoke.py` — the route proven over real HTTP against
  a freshly rendered fixture tree: landing, answer, refusal, menu, slot
  override vs fresh equivalent, the static contract untouched, HEAD,
  3× byte-identical. (CI wiring is card 4's scope.)
- `testing/ask_eval.py`: expectation plants now die by their own rule
  name (`intent-match`/`slots-match`, not generic pass-rate) and the
  self-test asserts the named rule — the discovery seat's t_692f5d3c residual.

Deterministic throughout; CAPABILITIES.md untouched — the ask & chat row
flip is card 4's, on gate proof.
