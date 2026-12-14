# The question corpus (63 probes)

`questions.json` is the ask-engine's fixture corpus: 63 real visitor
questions harvested from forum threads (2026-12-03), re-authored in this
tree with tree-native expectations.

## Where it came from

The provenance fields (`id`, `src`, `url`, `date`, `family`, `path`,
`title`, `quote`, `intent`, `slots`, plus optional `note` and
`quote_scope`) are preserved **verbatim** from the consult-only
predecessor snapshot (`~/backups/notthott-public-snapshot-20261205.git`
@ `612ed6d6`, `testing/fixtures/question-corpus/questions.json`), read
once at fixture-authoring time per the predecessor-snapshot ruling
(`docs/decisions/2026-12-14-predecessor-snapshot-reference-ruling.md`).
Nothing reads the snapshot at test time or at runtime. The authoring
script is committed beside this fixture (`author_fixture.py`) for the
audit trail; it is not part of any test.

## The tree-native expectation (and why it differs from the snapshot)

The snapshot's `intent`/`slots`/`path` are a human's classification of
title **plus quote**. The engine (site/ask/templates.yaml + the readers
in site/ask/engine.py) is deterministic and reads the **title alone** —
a template engine does not read comprehension-level context. So the
tree-native expectation is re-derived, not copied:

- `expected_intent` / `expected_slots` — exactly what the engine must
  produce from the title. Where the snapshot's slots relied on quote
  context (e.g. B02's item name), the tree-native expectation is the
  title-derivable subset (often `{}`).
- `expected_outcome` — `answer` (matched intent maps to a SHIPPED
  capability) or `refuse` (everything else). Shipped status comes from
  the tree's own register (CAPABILITIES.md) via the engine's cap-drift
  guard: when row 3 (quest pages) shipped in PR #539 mid-lane, the
  guard refused to load the stale engine and the quest probes
  re-derived as answers.
- `refusal_class` — `refuse-no-route` (the menu; the probes whose honest
  answer is the menu — A10, C05, C06, E04, F02–F08, G01, G04 — are
  deliberately untemplated: for a removed chain, an uncarried mechanic,
  a layering complaint or a rant the menu is the honest answer) or
  `refuse-missing-capability` (matched, but the owning row is `not-yet`:
  the refusal names the row, the declared route string and the missing
  input, with no link until shipped).
- `capability` / `route` / `missing` — the owning CAPABILITIES.md row
  (or null for the menu), the declared route string, and what data is
  absent.
- `deviation` — present on the 9 probes where the tree-native
  expectation differs from the snapshot's human classification, with the
  reason. The load-bearing ones: B02/B04/B06 (snapshot "answer an item
  page" — but the item name is only in the quote; the engine refuses to
  guess an item), E06/E07 (professions questions map to the professions
  view row, not a spell page), F01 (the quest-comment grammar cannot see
  the parenthetical layering complaint; the quest-page refusal still
  names row + route + missing input), H01/B03/B09 (item-source-shaped
  titles route through shipped search).

The count is derived from the JSON (63 unique `id`s, asserted by the
eval) — never from prose. (The snapshot's prose said "62"; the JSON had
63. The prose was stale by one.)

## The bar

`testing/ask_eval.py` runs the engine over all 63 probes and requires
`pass=1.000` (63/63 outcome match, no guess), every `answer` naming a
real shipped route, every refusal naming row/route/missing input, and
three repeated runs byte-identical. Item/spell id resolution is proven
against the item-slice read-model fixture (see the eval).
