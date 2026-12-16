### Changed

- **The search index is an asset, not page data.** The landing and the
  search shell no longer inline the `var INDEX` bootstrap — the shared
  4,436-byte block the size gate leased (t_9176b0b0, lease closed). The
  renderer writes the bounded first-paint slice once as
  `/js/search-index.json` (true total + the first 64 rows) and the full
  index stays at `/search.json`; both pages fetch them, each URL carrying
  the asset's sha256 prefix (`?v=<16 hex>`), so a new index replaces one
  file and busts caches without re-rendering a byte of HTML. The landing
  uses the slice for first paint and upgrades to the full index when it
  lands; a pane with only the slice says so in a visible note, and a pane
  with neither says the index is unavailable rather than searching an
  empty index. The slice is a subset by construction, so names outside it
  answer once the full index lands — gated behaviourally (search-landing).
  Fixture size: the 4,436-byte inline block is gone; the pages gain the
  fetch shim, netting the landing 8,535 → 5,269 bytes and the search
  page 23,205 → 20,008 at the per-kind maxima. (At 71427 scale the
  inlined block is that same 64-row slice, ~4.7 KB; the full 4.5 MB index
  was always the separate `/search.json` asset — the inline copy was
  never the whole index.)
- **The size/duplication gate's lease is closed.** The
  `REGISTERED_SPANS` entry for the inline search-index JSON is gone; the
  stride-1 scan refuses the block if it ever returns. No registration
  prints on green runs any more.
- **The page gate's search rules follow the asset.** The inline-bootstrap
  checks are replaced by asset checks: `/js/search-index.json` exists,
  equals the true total plus the bounded prefix, and both pages fetch it
  and `/search.json` with matching sha256 prefixes; a page carrying inline
  index data, an unstamped asset URL, a stale hash or a tampered asset
  dies by name. The zero-state harness runs three panes — nothing loaded,
  bounded slice only, full index — and the landing gets its own
  behavioural check (slice answers, full upgrades, blocked says so).
  67 plants die by name.