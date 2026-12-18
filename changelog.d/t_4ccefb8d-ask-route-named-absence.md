### Fixed

- **Route refusals no longer hand the player a half-formed URL
  (t_4ccefb8d).** `/route?level={level}&faction={faction}` is the declared
  route shape of the not-yet `route` capability. `_format_route()` emptied
  every unfilled `{slot}` field to `""` (contradicting its own docstring),
  so "where do i go at 30 to quest" rendered `It would live at
  <code>/route?level=30&faction=</code>` and
  `data-ask-route="/route?level=30&faction="` — an empty faction field
  dressed as a destination. Unfilled slots now stay NAMED as their
  `{slot}` placeholder (`/route?level=30&faction={faction}`), and the
  `refuse_missing` branch names the absence in prose ("The route needs
  faction — the unfilled slot names what you did not give"), a named
  absence with the reason per `site/AGENTS.md`. A fully-filled override
  (`&faction=alliance`) is unchanged. No link until it ships.
- **The gate that blessed this defect is gone.** `testing/ask_serve_smoke.py`
  had asserted the empty route (`route != "/route?level=&faction="` →
  fail). It now runs a class-level `refusal-shape` gate over the rendered
  bytes: the "It would live at" `<code>` must equal `data-ask-route`,
  carry no empty `=<slot>` field, and name every unfilled `{slot}` as
  missing input. The three player-voice probes and the faction override
  probe all pass through it. The 63-probe corpus's 12 `/route`
  expectations now name their unfilled slots as declared placeholders.
