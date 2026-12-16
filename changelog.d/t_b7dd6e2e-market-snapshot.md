### Added

- **The first market snapshot is pinned: `us:house:111` commodities from the
  Battle.net Game Data API (t_b7dd6e2e).** The ruling
  (`docs/decisions/2026-12-14-market-data-blizzard-api-ruling.md`, PR #537)
  named the API the source for auction/market data; the discovery seat's brief
  (t_893851f6) live-verified the undocumented `*-forever-{region}` namespaces.
  The pin lives at `data/market/us-house-111/` — the response's verbatim
  bytes (9,114,974 B, 104,290 commodity entries, 1,399 distinct item ids) plus
  `meta.json` carrying both captured stamps: the API's own
  `export_last_modified` and the injected `fetched_at` (pinned
  2026-12-14T21:33:36Z; export 21:29:51Z). Nothing renders yet — the fetch is
  a pinning event like the oracle re-pin, never fetched live into a render.
- **The market capture job** (`data/importer/scripts/market_capture.py`):
  `--once` pins (credentials read from the env, presence-only reporting,
  never printed or committed; 429 refuses with no retry storm);
  `--verify` re-derives sha256, byte count, entry count and distinct item ids
  from the snapshot's bytes and refuses anything but byte-identity with the
  committed meta; `--self-test` proves every refusal by name over a committed
  fixture, including the trap the brief probed — the `{ruleset}` path segment
  does NOT filter, the house id selects the book, so the market is keyed
  `us:house:111` and a meta whose key disagrees with its own
  `(region, house)` is refused (`market-key-mismatch`); an empty house is an
  object without the `auctions` key, never `[]` or zero. No ambient clock
  anywhere: the source greps itself for one in self-test. Registered in
  `testing/importer_suite.py` (self-test + verify over the committed pin).

### Changed

- **The market tier is wired at the type level.** `Tier::Api` and
  `Stamp::Api { host, path, namespace, house, export_last_modified,
  snapshot_sha256 }` in `data/notthott-data`, plus the `MarketSnapshot`
  reader over the committed pair and `MarketQuote` — a market answer is
  constructible only inside the crate, from the committed meta's pins, and
  ages by `fetched_at`, never a clock. The compile-fail proof extends: a
  `MarketQuote` with a KB stamp does not compile (private fields, no public
  constructor). The renderer names the tier (`data-tier="api"`,
  `battle-net-api/<region>:house:<id>`) and prints both stamps honestly
  (`data-export-last-modified` + `data-built-at`). No field answers from the
  tier yet — the market page is card C.
- **`docs/data-precedence.md` grows the market-pin paragraph and five matrix
  rows** (`market.commodity_unit_price`, `market.commodity_quantity`,
  `market.commodity_time_left`, `market.export_as_of`, `market.fetched_at`,
  all api>void with a recorded `reason:` for ranking outside the general
  ladder), and the rules the pin carries: house-not-ruleset, the empty-house
  shape, names from the client/KB only (the API's item endpoint 404s for ~43%
  of auction-listed ids — a missing name is a named absence, never a missing
  price), byte truth re-derived never trusted.
- **`precedence_gate.py` grows the api-stamp rules** (ten planted lies now):
  api evidence is api — a `battle-net-api` source carries `data-tier="api"`
  with the snapshot's sha256 and both captured stamps, never a `kb`
  downgrade; the sha256, the export stamp and the built-at must each equal
  the committed meta's (t_6498f77d's lesson, market edition). Both new lies
  die by name in `--self-test`.
