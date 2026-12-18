### Fixed

- **The search core no longer ships duplicated inline in the landing and
  `/search/` pages.** The two pages printed the same script block — the
  quality class map, the name-match ranking, the row builder and the
  floor constant — and that contiguous run (starting at `index.html`
  offset 1095, >4 KB) was the cross-page duplication `size_gate` refused
  at PR #689's head. It now ships once as `/js/search-core.js`,
  content-hashed into both pages' tags (`?v=<16 hex>`) the same way
  `tooltip.js` and `omnibar.js` are, written by the renderer beside the
  other page assets. The pages keep their own inline app logic (the
  omnibar IIFE, the search parser and chip/zero-state code), so nothing
  a visitor runs moved except the shared library into one file.
  Measured after: the fixture build is green
  (`SIZE_GATE OK ... no cross-page block repeats`), the asset is 4274
  bytes and served `text/javascript`, and a headless browser run over the
  fixture build shows both pages loading exactly one hash-pinned core
  with no inline core, correct `NTT_META`, and working search —
  a `Durotar` prefix query leads with the two zone pages on both the
  landing suggestions and the results list, and `elwynn forest` parses
  to its chip and returns `/zone/12/`.
- **`testing/page_gate.py` executes the shipped core, not a page copy.**
  The floor, ranking and quality-row/mark rules now read
  `/js/search-core.js` and the page's hash-pinned link to it; the
  harnesses that ran the page as one script prepend the asset ahead of
  the page's own script, in the order the browser loads it. Core plants
  mutate the asset and re-pin both pages to its new bytes, so a stale
  pin can no longer masquerade as the rule the plant is named for. The
  self-test still kills all 108 planted defects by name (same count as
  before the move — no plant was lost, none was added that does not
  apply).