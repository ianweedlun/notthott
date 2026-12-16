### Fixed

- **testing:** the page gate's self-test count can no longer drift from the plants that actually execute — each plant now runs through one `refuse()` helper that appends to `plants_run`, and the summary prints `len(plants_run)` (31 executed; the hand-bumped `len(targets) + 17` printed 32). Found during the discovery seat's t_87495e52 verify of #527; the #527 changelog's "32 plants" echoed the drifted printed number, the honest executed count was 31 then too (t_42f9dbf9).
- **testing:** the search-ranking case plant now restores the exact pre-fix comparison — the raw term `t` against the lowercased name — instead of a raw-name/lowercased-term near-miss, and its comment matches the lie it plants. Same `FAIL search-ranking` death, honest description.
