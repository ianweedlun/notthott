### Fixed

- `testing/page_gate.py` — closed the report/absence cross-check blind spot:
  a page carrying both a warm render figure and an absence sentence now
  fails by name (`render-absence-and-figure`, or `render-report-stale` in
  the shipped-report path) instead of being skipped by either
  absence-only reader. Added a self-test plant on item 870;
  `page_gate.py --self-test` and the plain fixture gate are green, as is
  `item_page_gate.py`.