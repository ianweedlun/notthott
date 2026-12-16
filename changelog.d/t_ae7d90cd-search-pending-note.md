### Changed

- **The slice-only search note waits for the full index to fail, not to
  start.** The landing and the search shell showed "The full search index
  did not load in this pane" as soon as the bounded slice landed, while
  `/search.json` was still in flight — a false error banner for the whole
  4.5 MB fetch (t_cee8e178, repro at 300ms with a 1.5s delayed full). Both
  pages now track the full as pending: the slice-only note renders only
  after the full rejects, and is hidden while it is in flight. The search
  shell's zero state says "the full index is still loading here" meanwhile,
  and switches to "did not load" only after the fetch settles. The
  nothing-loaded and slice-only failure states are unchanged.
- **The page gate has a pending case.** `PENDING_HARNESS` runs the real
  page scripts in fresh VM contexts with the bootstrap immediate and the
  full delayed 1500ms, samples both pages at 300ms, and checks success
  (no banner while pending, hidden after it lands) and rejection (no banner
  while pending, slice-only note after). It also probes the shell's zero
  state while pending with a full row outside the bounded slice. Two plants
  (`search-pending-banner`, `search-pending-zero`) restore the false banner
  and die by name; the self-test is 69/69. The fixture and real-model gates
  are green (real: 19,377 items / 57,651 suggest; pending probe on the real
  dist: early hidden, later slice-only on rejection).