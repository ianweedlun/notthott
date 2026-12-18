### Fixed

- **The eight Magister's Regalia item pages render again.** At the
  `client-oracle@1.60.1.71427` re-pin, `ItemSparse.csv` — the importer's only
  name source — lost ids 16682–16689 to TACT-encrypted chunks while `Item.csv`
  still carried them, so `r_items`, the rendered tree and both indices lost the
  whole set and `/item/16682/` became a static 404. A pinned named overlay
  (`data/importer/item-name-overlay/`, sha256 + version declared in
  `source.json`) backfills exactly those eight `r_items` rows through the normal
  build chain. Every row carries its own `source_db =
  magisters-regalia-overlay`, `source_table = items`, `source_id` and the items
  group's `built_at`; the KB wins on any id it already names, so no existing
  row, page or golden changes.
- `item_page_gate.py`'s `visible-source` rule now reads the expected source
  filename from the model's own `r_items.source_db` instead of a hardcoded
  `wow_forever.db`, so an honestly-stamped overlay page is refused or accepted
  on the row's own evidence. The rule's planted defect still dies by name.

### Added

- `testing/item_name_overlay_gate.py`: builds two fixture trees (overlay absent
  / overlay present), asserts the eight `r_items` rows and their 13 declared
  columns, the eight pages in the 19019 shape, both `item-names.json` and
  `search.json` rows, byte-identical existing item pages, and the supplied-mode
  `item_page_gate.py` over the overlay tree. `--self-test` plants a missing
  16682 row and proves the gate refuses by name. Wired into CI.
- `wow_read_build.py --self-test` gains a corruption plant for the named-item
  overlay's sha256 declaration, and `--check-bindings`/`--header` name the new
  varying read.

### Notes

- **The sell-price conflict is pinned, not resolved.** The Wowhead reference
  for 16682 prints `Sell Price: 14211`; the pre-`#623` rendered tree
  (`KB build 1.60.1.71346`, read model built at `2026-12-14T15:30:03Z`)
  prints `14582`. ONE named source is used for the whole column: that earlier
  tree's per-id `sell_price_copper` claim values, which carried all eight rows.
  The disagreement is recorded in the dataset's `sell_price_conflict` field and
  in `data/importer/item-name-overlay/README.md`; the two sources are never
  mixed.
- `max_durability` stays out of the overlay: the existing sha256-pinned
  CMaNGOS durability extract already carries all eight values (16682 = 40) and
  the build joins them exactly as it does for every other item. Names, `Armor`
  class, `Rare` quality and icon 132536 are corroborated by
  [Magister's Boots on Wowhead WoW Forever](https://www.wowhead.com/forever/item=16682/magisters-boots)
  and its set page — a citation-only reference, never a fetcher and never a
  `wowhead.com` link on an item page.
