### Fixed

- **Zone pages no longer scroll sideways at 390px** (t_bf6e4c02 F2, amy's
  cold verify of #654): the quest source note prints a 64-hex sha256
  receipt — one unbreakable word — so every zone page measured
  scrollWidth 544 against clientWidth 390. `.src-note` now wraps
  `overflow-wrap: anywhere`, and the design gate's mobile sweep gains
  `/zone/14/` so the class of defect cannot land unseen again.
- **The fixture baseline pin check runs in CI** (t_bf6e4c02 F1): the
  committed fixture goldens and the current fixture build could drift
  apart with every required check green, because nothing in `ci.yml` ran
  `make_fixture_golden.py --check`. It now runs on every PR, always —
  not scoped — because the baseline is one pin regardless of which
  paths moved.
