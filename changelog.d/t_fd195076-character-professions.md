### Changed

- **CAPABILITIES row 8's half that can be answered from a character
  export: `/character/` now carries "What can I make?"** The page keeps its
  existing gear/bags/professions/reputation render and adds a craft section
  that joins the character's learned recipes (the addon's recipes window
  section, from the full dump) against a new build-time `/craft-index.json`
  (KB recipes, KB vendor sell prices, and the pinned commodity lowest asks)
  through `/js/character-craft.js`. Every joined field carries its source
  and age: `data-source="kb"` with the KB build stamp, `data-source="api"`
  with the snapshot's `fetched_at`, and the visitor's own values marked
  `data-origin="visitor"`. A missing price, a missing reagent count, an
  unmatched recipe, an ambiguous match and an unnamed item are all named
  gaps, never zeros and never guessed.
- **No fabricated names.** The index used to emit `"item 871"` as an item's
  name when the KB had none. It now emits `"name": null` plus
  `"name_absence": "the KB names no item with this id"` (or the recipe
  equivalent), and the page prints the absence sentence. A hollow join is
  now visible as an absence instead of passing as a name.
- **An uncaptured reagent need/have is not a verdict.** The join previously
  substituted the KB recipe's count and reported "craftable now". It now
  reports `canMake: null` and shows the KB figures as information
  ("need not captured (KB needs 2; you have 5)"), because the character's
  own capture is what answers the question.
- **The craft join has a gate** (`testing/craft_join_gate.py` + 
  `testing/craft_join.test.js`): the fixture index is checked against the
  read model it came from (recipe set, KB item universe, sell prices,
  market pairs, no orphans, no hollow names), the node join is exercised
  across craftable/missing/skill-short/no-recipes/no-match/ambiguous/
  unknown-need, two renders must be byte-identical, and `--self-test`
  plants seven defects (dropped recipe, market entry with no ask, orphan
  item, ambiguous duplicate, blank item absence, blank recipe absence) and
  requires each to die by name. Three defects in the first run were real
  and are fixed here: the gate queried `item_template` instead of the
  read model's `r_items`, its orphan/market plants only ran the node test
  instead of the index check, and its "dropped recipe" plant removed a
  recipe the fixture character never used.
- **Determinism:** `/craft-index.json` is sorted by id/spell id and
  byte-comparable across renders; no clock or random enters it. The
  `/character/` page's inline parser keeps its caps and now accepts all
  three addon roots (`NotthottAddonDB`, `HermesAddonDB`, `NotthottDB`).
- **Not touched:** `site/dist*` (deploy owns it), CAPABILITIES.md (row 8
  flip is a separate PR conditioned on the split below), and the real
  corpus (the baseline is the fixture build, as the item-gate ruling
  requires).

### Split / flip

Row 8 is one row but two questions: "what can I make" (this PR, answered
from a character export that carries the recipes window) and "what does it
pay" (the same join, but the pinned snapshot is a fixture-sized book in
CI; a real snapshot is an ops input, not a code change). The row flip
proposes `shipped` for the view with the snapshot named as the one input
that must be pinned at deploy time, and keeps `not-yet` only if the owner
prefers the row to wait for a real-corpus snapshot. This PR does not flip
the row.