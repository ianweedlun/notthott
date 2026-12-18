### Fixed

- **The eight restored Magister's Regalia sell-price receipts no longer claim
  "same build".** `14582` and the other seven prices are pinned to the
  pre-`#623` tree (`KB build 1.60.1.71346`, read model built at
  `2026-12-14T15:30:03Z`), but the receipt measured the assembly stamp and
  printed `Players report · same build` while the next row honestly said
  `The extract is stale · replacement pending`. `data/importer/item-name-overlay/source.json`
  now declares that tree's build and stamp (checked against the dataset's own
  `sell_price_source` sentence, refused by name on disagreement); the build
  records both in `read_model_meta`. The data layer gives ONLY the
  `sell_price_copper` field the historical tree's age, and the renderer routes
  it through the existing `Receipt.age` hatch: `pinned to KB 1.60.1.71346 ·
  built 2026-12-14`. The number, the other four claim rows, the
  `max_durability` receipt and every other item page are unchanged.

### Added

- `testing/item_name_overlay_gate.py` gains a field-level `receipt-age` rule:
  for all eight pages it asserts the sell-price cell and its receipt carry the
  pinned tree's stamp, that `data-age` and the visible `receipt-age` span name
  its build and date, that "same build" never appears, that the pinned standing
  did not leak onto another claim row, and that the `max_durability` receipt
  keeps its stale-extract standing. `--self-test` plants the eight receipts
  back to "same build" and proves the rule dies by name.

### Notes

- The `14582`-vs-`14211` conflict stays pinned to ONE named source, recorded,
  not resolved. `age_label()` gained no special case: this is the second use
  of the existing stale-extract fixed-age hatch and a true historical stamp.
- `wow_read_build.py --self-test` gains a corruption plant for a sell-price
  pin the dataset's own sentence does not name; its no-op test also carries
  the two new pins, so a model built before them rebuilds.
- No merge, deploy or live smoke: PR #676 stays open / "Do not merge"; that
  remains Ian's decision on the root card.
