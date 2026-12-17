### Fixed

- `testing/size_gate.py` budgets `npc` pages and excludes their
  model-derived data tables from the budget and the duplication scan.
  #632 fixed the design-shell measurement but added no `npc` entry, so
  PR #633's fresh recut died on `npc/1/index.html: page kind 'npc' has
  no budget`. The budget is 8,000 B, calibrated to the wave3 dist-3
  build: the real npc design shell maxes at 3,448 B across 4,674 npc
  pages (item 5,596 / quest 6,159 / spell 1,049 on the same tree), so
  8,000 is ~2.3x the max for one honest page-growth round.
- npc pages are data-derived like item: their identity/spawn/drop/
  vendor/quest tables carry the renderer's `data-field` provenance stamp,
  so each such table is its own span, excluded from the per-kind budget
  and the duplication scan. Design markup outside the tables stays in
  the shell where the budget can see it; the exemption is per table, not
  a first-to-last span.
- The self-test adds synthetic npc pages (a data-field identity table
  around a small shell) and plants: an npc design overlay dies by
  `page-size-budget` (9,038 B shell vs 8,000), two npc pages sharing a
  >4KB design block die by `cross-page-duplication` with both shells at
  4,629 B (under budget), and a large npc data table with a small shell
  is allowed (528 B shell, 96,788 B listing excluded). `--self-test` is
  green with every plant dying by name.
- Full-dist evidence: `size_gate.py --dist` on the 62,325-page wave3
  build is green with per-kind design-shell maxes item 5,596 / npc 3,448
  / quest 6,159 / root 260 / spell 1,049 and no cross-page block
  repeats, after excluding the zero-byte npc/5712 build artifact; the
  raw tree's `check_budgets` is green including that artifact.