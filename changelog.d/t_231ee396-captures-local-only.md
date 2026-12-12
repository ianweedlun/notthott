### Changed

- Character state is local-only: per-character captures (completed quests,
  reputations, exploration, observed, auctions), `wow-sync/databases/characters/`
  and `wow-sync/router/characters.json` are gitignored and untracked; a fresh
  clone and CI carry no character state (owner decision, 2026-12-12 — captures
  that drift with every play session cannot hold a repo pin). The capture-reading
  consumer gates (`quest_log_coverage_gate.py`, `reputation_standing_gate.py`,
  `price_history_gate.py`) now always run a fixture oracle of hand-written
  captures under `testing/fixtures/<gate>/state/` whose hand-checked numbers
  cannot drift, use the on-disk vault as a richer structural oracle when the
  host carries one, and print a named skip — never a silent pass — when it is
  absent. The live-capture `PINNED_COUNTS` mechanism is retired with the
  captures it pinned; `wow-character/STATE-CONTRACT.md` and
  `docs/data-contract.md` carry the new rule.
- The importer stamps the vault: after every clean dump import it writes
  the vault manifest `.vault-manifest.json` in the state folder, recording,
  per capture file, its
  sha256, the sha256 of the raw dump it derived from, `imported_at` and the
  importer's identity/version. The three capture-reading gates verify that
  stamp (`wow_character_sync.py --verify-vault-stamp`) before trusting the
  vault as an oracle, and name an unstamped or drifted capture as a refusal,
  never a silent skip. The ledger detects non-importer writes on this host;
  a tamperer who rewrites the ledger itself is out of scope by design.
