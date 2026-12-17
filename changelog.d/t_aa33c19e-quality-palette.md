### Added

- **One quality table, eight tiers, two themes.** `site/render/src/
  quality.rs` is now the only place a quality colour is chosen: the client
  OverallQualityID (0 Poor … 7 Heirloom) maps to the tier's name, its CSS
  class, the canonical client hex for dark surfaces and a hue-preserving
  counterpart for the paper shell. It replaces four disagreeing copies —
  the item card's palette, the night preview's, the light preview's and the
  search script's own id map (four of six shared hexes differed between the
  card and the preview, and the card's comment claimed "an epic is one
  purple everywhere"). The search script's `QUALITY_CLASS` is now generated
  from the table, so the landing and `/search/` colour tiers 6 and 7 by
  construction instead of marking them `unmapped`.
- **Artifact and Heirloom colour.** 18 items in the read model are Artifact
  (14) or Heirloom (4) and had no slot in any palette; they rendered as
  ordinary ink (`/item/6698/` shipped `class="item-card"` with no tier
  class). Canonical `#e6cc80` / `#00ccff` on dark surfaces, `#806213` /
  `#0a5f74` on paper (4.99:1 and 6.32:1 measured against `#f5efe3`).
- **`ReadModel::item_quality(id)`** — the per-id quality accessor the typed
  surface lacked, so a cross-page item mention (which holds only an id) can
  read the tier the renderer colours from.

### Changed

- **The stylesheet carries one palette per theme.** `:root` holds the paper
  hexes, `body.night`, the item card and `#ntt-tooltip` the dark ones, as
  `--q-*` custom properties; `.q-*` rules are no longer container-scoped
  (`body.night
  #suggest li .name.q-*`, `.item-card.q-* h1`), so a class on a new surface
  actually colours. The item card marks its tier on the card and publishes
  it to the heading only, so the fact rows stay ink.
- **The item card keys its tier on the client id**, not the KB's quality
  text: `site/render/src/main.rs`'s name-keyed `item_quality_class` is
  gone. `docs`-level claim in `lib.rs` ("the renderer keys its colour
  lookup on this") is now true.

### Fixed

- **The fixture dataset carries a quality on every item.** It was the only
  dataset in the tree with holes — 70 filler rows plus the NULL-fields row
  had no quality at all, so CI could never assert the tier class. Filler
  rows 100/101/102 are now Artifact, Heirloom and Poor, giving the fixture
  all eight tiers; the NULL-fields row (870) keeps its `item_class` and
  sell-price holes.

### Tests

- `quality.rs` unit tests: every tier's name/class/night hex/light hex, the
  named absence for an unknown or missing id, the generated search map, and
  two stylesheet invariants — exactly one `--q-*` declaration per tier per
  theme (so a fourth palette is a red test), and a standalone `.q-*` rule
  with no raw colour in it.
- `notthott-data` unit test: `item_quality` answers the model's tier, and
  `None` for a NULL-quality row and for a missing row.
- `item_page_gate.py`: new `quality-present` rule (no item row without a
  quality; the two columns must agree) and `quality-coloured` rule (every
  item page's card carries its model tier's class), with a plant that
  strips the class and is refused by name.

Fixture goldens regenerated (`site/golden`, 77 items, all eight tier
classes present). Because the stylesheet bytes change, the content-hashed
`/css/site.css?v=` link changes on every page — that is the whole of the
golden diff.
