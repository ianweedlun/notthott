### Added

- **Market pages from a pinned snapshot, with a gate that checks every row**
  (`site/render/src/market.rs`, `site/render/src/market.js`,
  `testing/market_page_gate.py`). `/market/` and `/market/item/<id>/`
  render the pinned Battle.net Game Data API snapshot for
  `us:house:111`: the index lists every item with its lowest ask and
  listing count, and each item page lists every auction row with the
  snapshot's own unit price and quantity. Missing names, quality and
  vendor prices are named absences, never zeros. The market pages are a
  capability: `site/serve/deploy_bleeding_edge.py` passes the pinned book
  when it is present and still renders the named absence without it.
- **`testing/market_page_gate.py`** rebuilds the fixture, checks the
  index's row set and every item page's listings against the snapshot,
  and plants each lie (wrong snapshot sha, missing page, wrong price or
  count, downgraded tier, missing stamp) to prove the gate dies by name.
- **The size gate now excludes market data tables from the design shell.**
  `testing/size_gate.py` treats `market` like the other data-derived
  kinds: the model-derived table is measured as data, and the budget
  bounds the summary/toolbar/table chrome. The real 75,718-page tree now
  passes with a market design-shell maximum of 5,511 bytes.
- **CI and deploy wiring**: `ci.yml` runs the market gate on site changes;
  the deploy lane passes the pinned book and refuses a candidate whose
  market pages do not match it.