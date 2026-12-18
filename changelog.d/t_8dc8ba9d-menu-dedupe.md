### Fixed

- **The /ask/ "What the site answers today" menu no longer lists "search &
  suggest" twice.** `ROUTE_TABLE` maps both the `item-search` and
  `item-filter` intents to the same shipped capability + route
  (`"search & suggest"`, `/search/?q={q}`), and the two menu builders —
  `_menu()` in `site/ask/engine.py` (unmatched-text menus) and
  `menu_rows()` in `site/serve/notthott_site_server.py` (the landing) — each
  appended one row per shipped route-table intent, so every menu and the
  landing printed 6 `<li>` rows with only 5 distinct. Both now draw from one
  canonical `shipped_menu()` that dedupes by `(capability, route)` in
  route-table order (set membership only, never set iteration), so each
  shipped capability is named once. `testing/ask_serve_smoke.py` gains a
  `menu-shape` rule: it parses the rendered `<li>` rows, refuses duplicates,
  and asserts the set of `(capability, route)` pairs equals the distinct
  shipped pairs re-derived from the engine's `ROUTE_TABLE` by path — the
  check that would have caught this, where before it only asserted "item
  page" is present. The cap-drift boot guard still proves every capability
  here is a shipped CAPABILITIES.md row; no status or route changed.
