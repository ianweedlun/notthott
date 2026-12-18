### Fixed

- **The live `/ask/` engine no longer goes stale on a deploy (2nd stale-serve
  occurrence, `t_b5ddd39c`).** `site/dist` swaps under the :8765 process, but
  the `/ask/` route is server-rendered from code loaded once at process start,
  so it kept emitting the old head's bytes (no viewport meta, no hash-pinned
  `/js/omnibar.js`, `/` focus and the question handoff dead). The serve unit
  now owns its own reload: `notthott_site_server.py` fingerprints the deploy's
  `served.json` stamp for its own serve root at startup and, on a changed
  stamp, exits (75) so the unit's `Restart=on-failure` brings it back on the
  code at the checked-out head. The deploy lane never touches the unit (R5 of
  the Kanban 1.0 contract); fixture/manual roots whose stamp does not name
  them never reload.
- **A post-deploy live check that would have caught it.**
  `testing/ask_live_smoke.py` pins the checkout and the stamp to one sha,
  compares the live `/ask/` landing and one `?q=` page byte-for-byte to
  `render_ask()` from that sha's `notthott_site_server.py`, asserts the
  viewport meta and the hash-pinned omnibar tag, and refuses
  `serve-process-stale` when the process on the front-door port started
  before the stamp's `rendered_at`. `deploy_bleeding_edge.py:verify_live()`
  runs it first with a 30 s wait for the stamp-triggered reload, so a stale
  process rolls the swap back instead of shipping. `ask_serve_smoke.py`
  spawns its own server and can never see the live process; CI grades the
  smoke's seven planted refusals by name via `--self-test`.
