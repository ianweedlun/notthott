### Fixed

- **`/` focuses the ask bar on `/ask/` (t_a008caf4, t_3257d122 refusal).**
  The `/ask/` route is server-rendered and shipped no script at all, so a
  `/` keystroke from the page body left focus on `BODY` while every other
  shell route focused its bar. `render_ask` now emits the same
  hash-pinned `/js/omnibar.js` the shell pages load — the pin is the
  sha256 of the bytes the served root actually ships, the ask.css
  discipline — so `/ask/` and `/ask/?q=…` take the one binding
  (`#omnibar || #q`) instead of carrying a second copy of the contract.
  No other behavior changed: the form, its `?q=` round-trip and the page's
  deterministic bytes are untouched.
- **Gates:** `ask_serve_smoke` asserts over real HTTP that `/ask/` and the
  answering `/ask/?q=` page carry the pin matching the served
  `/js/omnibar.js`, and that it is served as `text/javascript`;
  `design_gate` presses `/` in the real browser on the `/ask/` routes and
  requires focus on `#omnibar` (`ask-slash-focus`).
- **Goldens regenerated** because `/js/omnibar.js`'s comment (and therefore
  its content hash) changed on every shell page.
