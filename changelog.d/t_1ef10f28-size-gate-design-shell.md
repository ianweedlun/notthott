### Fixed

- `testing/size_gate.py` budgets each page's **design shell**, not its
  total bytes. Model-derived data tables/lists — the item quest-only-drop
  overlay, the prove-it claims index, and the quest/spell field tables —
  are excluded from the per-kind budgets and from the cross-page
  duplication scan, because they are generated from the read model and
  checked row-by-row by `item_page_gate` against the model, not by the
  design gate. The span is the renderer's own shape (item: the contiguous
  first-to-last `<table>` — the claims table and the drop table;
  quest/spell: their field tables; prove-it: the claims list carrying a
  claim card), so the exemption cannot hide added bytes: a listing without
  the renderer's shape counts as design. The self-test asserts both
  directions (a data-rich page with a small shell passes; a shell-over-
  budget pad dies by name).
- The item budget's 24,000 B was calibrated to a fixture whose item pages
  carry no quest-only-drop overlay. On the real 71427 corpus the item
  design shell maxes at 5,649 B while the largest page is 1,645,866 B of
  data (1,550 drop sources); the 208 pages over 24,000 B are data payload,
  not design bloat. Preserved 71346: 37 pages over 24,000, max 160,136 —
  the budget was already exceeded before #623, and the same split explains
  it.
- The cross-page duplication scan now runs at O(bytes) with a 64-bit
  rolling hash at stride 1 (byte-verified on any match) instead of hashing
  every 4 KB window from scratch. It stays exact at both threshold edges —
  a block over the threshold contains a full WINDOW window, one of exactly
  the threshold contains none — asserted by the self-test's boundary plants,
  and it skips each page's data spans plus the registered search-index
  JSON, so data tables no longer produce false duplication hits.
- `size_gate.py --dist site/dist` is green on the real 71427 corpus:
  57,660 pages, per-kind design-shell maxes character 28,691 / item 5,649 /
  prove-it 4,272 / quest 6,159 / root 8,862 / search 23,532 / spell 1,049,
  all within their budgets, no cross-page design duplication; the full run
  completes in ~25 s (the old stride-1 scan could not finish the 290 MB
  corpus inside the tool/CI window). `--self-test` is green with every
  plant dying by name and the data-rich positives passing.