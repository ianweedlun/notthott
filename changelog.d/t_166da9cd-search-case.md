### Fixed

- **site:** search matching is case-insensitive — `nttFind` lowercases the term once (`var q = t.toLowerCase()`) and compares it against the lowercased name, so a visitor typing "Liadrin" gets the same rows as "liadrin". The raw-term comparison answered a capitalized name with the zero state's "this name is not in the KB" — a false absence for a name the KB holds (t_166da9cd, found during the #526 implementation).
- **testing:** the executed ranking rule proves the case behaviour: the harness runs an upper-cased probe whose expected ranking is its lowercase form's, and `expected_rank` lowercases the term on the derived side. The zero-state harness's hit probe now ships UPPERCASED, so the zero path exercises case handling too. The matching plant — the raw-term comparison restored — dies `FAIL search-ranking` by name (32 plants, was 31).
- **goldens:** re-blessed from the fixture render at this head (the shell's text changed).
