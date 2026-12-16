### Changed

- **The renderer parses its constant comment JSON once per process, not
  once per page** (t_c21e5c7b, profile-first per the render-perf card).
  `comments::block_in` re-parsed the compile-time template constants and
  the 331 KB `cast.json` through the hand-rolled JSON parser on every
  page; profiling (gdb stack sampling, 10/10 samples inside
  `comments::Parser`) named that re-parse as the entire render cost —
  sys time was ~0.04% of wall, so it was never I/O. The parse is
  deterministic over a constant, so a `OnceLock` cache returns the same
  value and the same errors on every call. Fixture A/B (93 pages): the
  render fell **42.18 s → 0.55 s** (~77×) with byte-identical output.
- **The three page loops (item, spell, quest) render on worker threads via
  rayon parallel iterators** (one `render_parallel` helper; `rayon` 1.12,
  screened `MIT OR Apache-2.0` into the AGPL tree). A page's bytes depend
  only on the model and the page's own inputs, so `par_iter().map_init`
  opens one `ReadModel` connection per worker and each worker writes its
  pages as disjoint files into the same staging tree; writes may
  interleave, the bytes cannot. rusqlite connections are not Sync, so
  each worker reads the model of record through its own connection (open
  probes shape and stamps first — a bad model still fails by name);
  results return in input order, so counters and the stamped-icon set
  fold deterministically after the join. The icon-copy phase, suggest
  index, landing, search, prove-it, and professions JSON stay serial.
- **Measured on the full real corpus** (model of record, build
  1.60.1.71427, 19,377 items + 32,184 spell + 6,090 quest pages, 57,651
  pages total): **~3 s wall** on 16 threads (15.2 CPU-s), twice, byte
  for byte identical between runs. The pre-fix serial renderer measured
  ~0.45 s/page on the same code path (fixture A/B), which extrapolates
  to ~7.3 h for this corpus — the recurring per-build render is now
  minutes-to-seconds, answering the card's question: the inefficiency
  was real, and it was the per-page JSON re-parse, not I/O and not the
  loop structure.
- Byte-identity evidence: committed fixture goldens unchanged (zero
  diffs); serial-fix vs parallel renders byte-identical; full-corpus
  double render byte-identical (`diff -rq`); old-binary vs new-binary
  A/Bs byte-identical on the fixture both without and with an icon
  fixture (the icon path carries the render's only cross-worker state,
  the stamped-icon set); the real-model gate (supplied tree, full
  corpus), page, design, precedence, and integration gates all green on
  this tree.
