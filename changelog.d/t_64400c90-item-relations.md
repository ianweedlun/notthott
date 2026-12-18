### Added

- **Item pages carry their feasible bottom relation tables** (card
  t_64400c90, the rollout half of t_94aa4fb7's reusable component):
  `Sold by` (vendors whose persisted `r_npc_vendor` stock names the
  item), `Created by` (`r_recipes.output_item_id`, reversed),
  `Reagent for` (`r_recipe_reagents`, reversed through `r_recipes`), and
  `Objective of` (`r_quest_objectives` kind `item`, one row per quest) —
  joining the existing `Reward from` table at the bottom of every item
  page. Each table is one persisted-store query per page, never a live
  fetch; each row links an in-tree page (`/npc/`, `/spell/`, `/quest/`);
  a row whose page the model does not carry keeps its store name with a
  named absence instead of a dead link; and a table with no rows renders
  nothing at all — the hide-when-empty rule the gate enforces.

### Changed

- **The item-page gate now checks every relation table against the
  store.** `testing/item_page_gate.py` derives each item's expected rows
  per `data-relation` marker from the read model's own joins (the
  renderer's join, spelled once on each side), so a table the store
  fills that the page omits dies by name, a row count that disagrees
  with the store dies by name, and a table the store cannot fill dies by
  name. Two new plants prove both branches, and the fixture assertions
  name the vendor, recipe, reagent and objective rows the fixture holds
  (including the orphan reagent cost row that is not a recipe and must
  never appear).
- **`testing/size_gate.py` treats relation sections as data spans.**
  They are one link per store row and scale with the corpus (Rune Thread
  is a reagent in 310 recipes), so the per-kind design-shell budget must
  not charge them to the design; the exemption is the renderer's own
  `<section class="relation-table">` shape, never a first-to-last span.

### Notes

- **Transmogrified with (9) and Outfits (100) stay absent, with the
  reason on the record.** The discovery phase (t_7c06fc0f, 20 captures)
  found the first is a Wowhead-curated pairing (a sword beside Naxx T3
  cloth) and the second is community UGC; neither is a game-data
  relation. `PARITY.md` rows 20–21 already carry the return conditions.
  Item 19019 therefore renders exactly `Reward from (1)` — the one table
  our sources can honestly fill.
- **Count deltas against Wowhead, recorded rather than smoothed.** Our
  store's coverage is what it is: item 117 `Sold by` renders 13 vendor
  rows against Wowhead's 58 (the EG vendor snapshot covers 176 vendors),
  item 2589 `Reagent for` renders 14 against Wowhead's 21, and
  `Objective of` counts our objective rows (2589: 6, matching Wowhead).
  `Dropped by` and `Starts` are not wired here: drops are a partial
  source (2589: 738 store rows against Wowhead's 246, item 117: 0 against
  171) that needs its own coverage card, and `Starts` needs the id-level
  `quest_start` import (`PARITY.md` rows 26–27).
