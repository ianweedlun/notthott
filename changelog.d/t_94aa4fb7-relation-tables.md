### Added

- **The item page carries its related tables at the bottom, Wowhead's
  placement on our own sources** (card t_94aa4fb7; the two discovery
  findings are t_18d392de's source audit and t_7c06fc0f's 20-capture
  catalog). One reusable renderer function
  (`site/render/src/main.rs` `relation_table`) draws a bottom-of-page
  table: the heading carries the count of the rows the table actually
  has (`Reward from (1)`), every row links an in-tree entity page, and a
  table with no rows is not emitted at all — the same hide-when-empty
  rule Wowhead follows (item 19019 shows 3 of ~19 possible item tabs).
  Item pages wire it as `Reward from`, fed by a new
  `ReadModel::item_reward_quests_all()` that reads the persisted
  `r_quest_rewards` table; the table also carries a stable
  `data-relation` marker so the gate counts rows per table instead of
  trusting the heading's number.

- **`r_quest_rewards` fills from the pinned polestar dataset.** The
  builder's KB join (`item_sources` kind `'quest'`) stays first, but the
  oracle KB carries no such rows, so `Reward from` was structurally empty
  (0 rows rendered for every item). `_load_quest_rewards` now imports
  `forever-db/data/quest_reward.jsonl` — `kind` `item` and `choice` rows
  only (a reputation row is a different relation) — after verifying the
  file's sha256 against the hash its own `datapackage.json` declares; a
  mismatch refuses the build rather than import unattributable rows, and
  an absent file is a named absence (CI holds no polestar checkout). The
  build stamps seven `quest_reward_*` meta keys. Real corpus: 0 → 3,140
  rows; item 19019 → quest 7787 "Rise, Thunderfury!".

### Changed

- **The item-page gate owns the relation tables.** New
  `check_relation_tables` rules in `testing/item_page_gate.py`: heading
  count == row count, no zero-row sections, every row links an in-tree
  page (a row with no link must carry a named absence), and `Reward from`
  is cross-checked against `r_quest_rewards` — a table the store cannot
  fill is a phantom and dies by name (`reward-table-invented`), as does a
  table the store fills that the page omits (`reward-table-missing`).
  Six planted defects in `--self-test` prove each rule fires.

- **A registered non-row literal keeps earning its keep.**
  `testing/data_sync_gate.py`'s count-literal scan now fails a
  `NOT_ROW_PINS` registration whose literal has gone (or has become a
  store row count), so a stale exception cannot silence the next genuine
  count literal in that file; the item id this card cites in a docstring
  is the first registration, and the self-test plants both branches.

### Notes

- **Out of scope, by the discovery phase's own finding.** `Transmogrified
  with` and `Outfits` are not built: the catalog found the first is a
  Wowhead-curated pairing (a sword beside Naxx T3 cloth, not a game-data
  relation) and the second is community UGC. Drop rates stay out too
  (drop tables are a separate relation; `PARITY.md` row 7 already names
  the community-rate case). `PARITY.md` gains rows 19–21 recording all
  three with return conditions.
- The committed fixture baseline is regenerated: items 868/869/870 gain
  their `Reward from` table, quest 705's reward list gains the
  dataset-carried item 868, and `model.json` moves rewards 5 → 6. The
  diff has those five causes and nothing else.
- `testing/fixtures/item-slice/make_kb.py` now writes the pinned
  `quest_reward.jsonl` and declares it in the fixture `datapackage.json`:
  an `item` row (quest 705 → 868), a `choice` row (quest 700 → 870), and
  a `rep` row that must never become an item relation.
