### Fixed

- **The masthead bar's "Search or ask" asks (t_a7b61943, PR #652 defect
  D2).** A question typed into the omnibar — "what level is the Barrens",
  anything ending in `?` — now goes straight to `/ask/?q=<text>` from
  `/js/omnibar.js`'s submit listener; a name or a filter keeps the form's
  own GET to `/search/`. With the script blocked, the form still reaches
  `/search/`, whose zero state now carries the typed text into its own
  `/ask/?q=<text>` link instead of the bare `<a href="/ask/">` that made
  the visitor retype the question. A plain name that misses still gets the
  honest "this name is not in the KB" sentence.
- **`/` works on `/search/` too (defect D3).** The asset binds the one box
  by `#omnibar || #q`: `/search/` moved its field into the masthead as
  `#q`, and a script bound to `#omnibar` alone returned early there.
- **The landing carries the viewport meta (defect D4).** `/` had no
  `width=device-width` tag, so a 390px phone laid the front door out at
  980px with a ~7px bar; `/ask/`'s server-rendered head gained the same
  tag. `/quest/` and `/spell/` keep theirs missing — their shell rollout
  is a separate card.
- **Gates:** `page_gate`'s `search-ask-handoff` rule executes the shell and
  requires the zero state's ask link to carry the probe text; the
  `landing-viewport` rule requires the meta; `check_omnibar_asset` runs
  `/js/omnibar.js` in node for both ids and both submits (`/` focuses the
  bar, a question navigates to `/ask/?q=`, a name is not swallowed). Two
  new plants (`search-ask-handoff`, `landing-viewport`) must die by name.
