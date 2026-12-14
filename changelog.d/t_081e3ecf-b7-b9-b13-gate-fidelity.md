### Fixed

- **The gate answers to the model, and CI actually runs the rules.** The
  item-page gate derives the expected page set from the read model itself
  (never a hardcoded id list) and asserts the renderer's
  `pages=/skipped_no_name=` stdout against the model; every enforced rule
  now has a planted defect that dies by name — including `page-count`,
  `goldens`, and `search-index`, whose plant tampers the committed
  golden — and each self-test scenario runs the full pipeline. CI
  executes the plain gate alongside `--self-test`, which alone never ran
  the goldens or search-index rules (a tampered golden and an off-page
  script in the landing both exited 0). Absence sentences name the field
  they refuse ("the KB records no sell_price_copper for this item"),
  baked in at compile time; the `external-resources` rule covers the
  landing as well as item pages (ruling:
  `docs/decisions/2026-12-14-b15-external-resources-ruling.md`). Hygiene:
  the stale committed build artifact `testing/fixtures/item-slice/test_fix/`
  and the host-path-hardcoded `testing/integration_test.py` are gone.
