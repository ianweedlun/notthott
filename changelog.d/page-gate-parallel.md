### Changed

- **The page gate renders its verdict 3.75× faster with byte-identical
  output** (owner improvement pick 2026-12-18, profile-first per the
  render-perf precedent). Measured: the four per-page loops (item, spell,
  quest, npc) were 92s of the gate's wall on the full real corpus, 83% of
  it a single-threaded HTMLParser over 73k pages. Each loop body moved
  VERBATIM into a module-level per-page worker (an AST-driven extraction;
  no check text changed), and `run_pages` executes them on a fork pool —
  16 workers, task state riding the fork (per-task pickling of the
  expected dict cost a full 2.4×: 58s at 405% CPU before the fork-carried
  task, 24.5s after). The failure contract is preserved exactly: every
  page is checked, failures return as data, and the parent re-fails on
  the LOWEST id through `gates_common.fail` — proven three ways: (1) the
  full-corpus green run is byte-identical to the serial gate's output
  (`cmp` clean); (2) a planted tree with TWO corrupted item pages (ids 36
  and 291874) refuses identically from both gates, naming item 36, the
  same rule (`provenance-completeness`), the same detail, byte-identical;
  (3) `--self-test`: all 101 planted defects die by name through the
  parallel path. 92s → 24.5s on the real corpus; CI's fixture run gains
  the pool with negligible overhead (16 procs, chunksize 64).
