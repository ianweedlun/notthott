### Fixed

- `testing/size_gate.py` budgets each page's **design shell**, not its
  total bytes. Model-derived data tables/lists — the item claims and
  quest-only-drop tables, the prove-it claims index, and the quest/spell
  field tables — are excluded from the per-kind budgets and from the
  cross-page duplication scan, because they are generated from the read
  model and checked row-by-row by `item_page_gate` against the model.
  The exclusion is **per table, not a first-to-last span**: a table counts
  as data when it carries a `data-field` attribute (the renderer's
  per-cell provenance stamp), and each such table is its own span. Design
  markup between two data tables — or before the first — is therefore not
  exempt: it stays in the design shell where the budget can see it. The
  self-test asserts both directions (a data-rich page with a small shell
  passes; a design pad between/before the data tables dies by name) and
  carries the negative plants for the holes this closed.
- The item budget's 24,000 B was calibrated to a fixture whose item pages
  carry no quest-only-drop overlay. On the real 71427 corpus the item
  design shell maxes at 5,596 B (5,649 B under the old first-to-last
  span — the 140 B difference is design the old span hid) while the
  largest page is 1,645,866 B of data (1,550 drop sources); the 208 pages
  over 24,000 B are data payload, not design bloat. Preserved 71346:
  37 pages over 24,000, max 160,136 — the budget was already exceeded
  before #623, and the same split explains it.
- The cross-page duplication scan now runs at O(bytes) with a 64-bit
  rolling hash at stride 1 (byte-verified on any match) instead of hashing
  every 4 KB window from scratch. It stays exact at both threshold edges —
  a block over the threshold contains a full WINDOW window, one of exactly
  the threshold contains none — asserted by the self-test's boundary plants,
  and it skips each page's data spans plus the registered search-index
  JSON, so data tables no longer produce false duplication hits.
- `size_gate.py --dist /tmp/real-dist3` (the 71427 build, 57,660 pages) is
  green with the fixed gate: per-kind design-shell maxes character 28,762
  / item 5,596 / prove-it 4,272 / quest 6,159 / root 5,612 / search 20,550
  / spell 1,049, all within their budgets, no cross-page design
  duplication. All 93,661 data-bearing tables on those pages carry a
  `data-field` attribute; the 12 table matches without it are 7 JS
  template literals in `character/index.html` and 5 static
  `<table class="ladder">` precedence tables on the prove-it pages, none
  of them model-derived data, so the per-table rule classifies exactly
  the tables the old span did — the only behavioural difference is that
  the gaps between them are no longer exempt. The run
  takes ~100 s rather than the old 14 s because the fixed range scans
  every window, including the small pages the old range skipped entirely;
  the fixture and CI paths are unchanged (~2 s).
- **D1/D2 re-verify (2026-12-16, Amy's REFUTE of 8e1de74a):** the rolling
  range ended at `end - WINDOW`, which skipped the final WINDOW bytes of
  every page and yielded zero windows on pages under 2*WINDOW-1 (~8,193B),
  so a duplicated 4,097B block at EOF — or on a small page — passed. The
  range is now `end - 1`. The self-test gains a tail plant (two item pages
  sharing a 4,097B block at EOF, past every data span) and a window-
  coverage assertion across the 8,192B skip boundary; both fail if the old
  range returns. A window that only *overlaps* a data span is emitted (the
  old range made it invisible) but refused only when it carries no data
  byte on either page — a window with model-derived content is a data
  match, not a duplicated design block, and the clean fixture's
  landing/search JSON straddle is exactly that case.
- D2: the item exemption is now per table (`data-field` stamped), so a
  44,000B design `<div>` between the claims and drop tables, and a
  44,213B design `<table>` prepended before them, are measured as design
  and die by `page-size-budget`; both plants are in the self-test and both
  passed under the old gate (exit 0) and refuse under this one. On the
  real corpus the only shell movement is item max 5,456 → 5,596 B — the
  design the old first-to-last span was hiding.
- Rebased onto current main (8be76a97f8) so #619's three-asset contract
  (`/css/base.css` + `/css/site.css` + `/css/ask.css`) is preserved rather
  than reverted; the design-shell logic is unchanged by the rebase. The
  live `site/dist` was rebuilt from current main with the same read model
  and icon cache: `diff -rq` against the deployed tree shows exactly one
  addition, `css/ask.css` — every other byte is identical — so the deploy
  now carries #619 and the gate's three-asset contract.