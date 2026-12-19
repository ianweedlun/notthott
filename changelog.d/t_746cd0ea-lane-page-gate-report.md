### Added

- `site/serve/deploy_bleeding_edge.py` — the deploy lane now always runs the
  page gate explicitly with the bake report (`--report`), and on a PR head
  runs the PR head's own `testing/page_gate.py` instead of the pinned
  origin/main copy. Main deploys still run the pinned lane page gate.
  This lets the lane bless a PR head whose renderer prints the report-derived
  named texture refusal (e.g. npc 15698: display 15660 / model 900914)
  without weakening the lane script, cold fixture pins, or item/real/market
  gates, which stay pinned to origin/main. The lane no longer branches on
  the #709 marker; the page gate always runs with the report and
  `real_model_gate --skip-page-gate` follows it.
- `testing/deploy_lane_gate.py` — self-test covers the always-on page gate
  order, the `--report` argument, and the target-copy-vs-pinned-lane-copy
  choice (27 checks).
