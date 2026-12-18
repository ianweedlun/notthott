### Fixed

- **Ask answers no longer hand the player a 404 link.** A shipped
  answer whose route was still a template pattern (`recipe` ->
  `/spell/<id>/`, `quest` -> `/quest/<id>/`, `npc` -> `/npc/<id>/`)
  reached `render_ask()`'s plain `answer` branch, which linked
  `_href(route)` unconditionally — rendering `/spell/%3Cid%3E/` (or
  `/quest/%3Cid%3E/`) as a clickable "That answer lives at" link that
  404s. The branch now links only a concrete route (the search shell,
  `/search/?q=...`); a pattern names an honest named absence with a
  working search fallback instead. Class-level fix: `_is_concrete_route`
  rejects any route still carrying an angle-bracket or brace field.
- **The check that would have caught it.** `testing/ask_serve_smoke.py`
  now GETs every real path `href` in each ask page over HTTP and refuses
  on any non-200 (`answer-link-live`), and refuses on any href carrying
  an unfilled template field (`<`/`>`/`%3C`/`%3E`/`{`/`}`/`%7B`/`%7D`,
  `answer-link-placeholder`). The three player-voice probes are asserted
  to be an honest named absence, never a dead answer link. Both rules die
  by name on planted dead hrefs; resurrecting the base server makes the
  smoke fail by name.
