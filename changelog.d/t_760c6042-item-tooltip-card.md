### Changed

- **Item pages carry the item the way the game does: one tooltip card**
  (owner note 2026-12-17: "item pages still lack tooltip design a la
  Wowhead"). The page's subject now renders as a single bordered card in
  the 2006 tooltip's own bones — square corners, a 1px gold rule on navy,
  a hard offset shadow — with the client's 64px icon floated top right
  (the client's own tile size: no scaling, no blur) and the name printed
  in its quality colour. It is a skin over the claims the gate already
  checks, not a second rendering of them: the provenanced fact rows move
  inside the card unchanged, so every value still prints exactly once,
  with its receipt (`data-field`/`data-source`/`data-built-at`/
  `data-tier`, the visible `source:` line, the compact receipt and its
  Prove-It link). The page's intro sentence steps below the card, where
  it reads as the page's provenance footnote instead of a caption on the
  item.

- **One quality palette, six names.** A new lookup
  (`site/render/src/main.rs` `item_quality_class`) maps the KB's quality
  name onto the same six classes the search preview prints
  (`q-poor` … `q-legendary`, client `OverallQualityID` 0–5), so an epic
  is one purple on every surface. A quality the palette has no slot for
  — Artifact, Heirloom (client ids 6/7) or anything the KB spells
  differently — gets no class and renders in the card's own ink: a
  default colour, never a guessed one. The card is scoped under
  `.item-card` in `site/render/src/design.css`, so no other page's
  markup or colour changes.

### Fixed

- **A provenance token no longer escapes the item card.** The card is
  narrower than the prose column it replaced (30rem), and `source:
  wow_forever.db/items/19019` is one unbreakable run: on a desktop the
  receipt column grew past the gold rule and the Prove-It link printed
  *outside* the frame. `.item-card .src` / `.smallprint` now wrap
  (`overflow-wrap: anywhere`), so every row stays inside the card. Found
  by looking at the real rendered page, not by a gate: no rule measured
  it, and the fixture item pages do not carry a source token long enough
  to trip it.

### Notes

- The committed fixture baseline (`site/golden`) is regenerated: the
  theme hash moves (`/css/site.css?v=` changes on every page) and every
  item page's markup changes. The diff is explained by those two causes
  and nothing else — `testing/make_fixture_golden.py --check` is the
  proof it is the current fixture build.
- No new resource is linked, no field is added or re-stated, and the
  hover-tooltip asset is untouched: the externalized `/js/tooltip.js`
  work lives on its own branch.
