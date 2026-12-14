### Added

- **The client oracle's extraction driver, tested offline.**
  `data/importer/scripts/client_extract.py` runs `forge gamedata` from the
  pinned clone and shapes the output into the artifacts the precedence
  ladder cites: `census` commits the in-tree census index
  (`data/importer/client-oracle/census-<build>.json`, the authority
  absence claims cite as `census:<Table>`), `export` writes the pinned
  CSVs to `wow-sync/databases/polestar/data/sources/client-tables/<build>/`
  with a `source.json` recording rows, sha256 and the encrypted-section
  notes forge skipped with (timing lines parsed, never recorded),
  `reconcile` runs `forge gamedata compare` against the pinned wago cache
  — our CSVs saved and every divergence recorded, not reconciled away —
  and `hotfix` captures the DBCache.bin summary and per-table rows. Every
  output is a pure function of the captured forge output: the self-test
  (`test_client_extract.py`) plants a stub forge in a temp dir it owns and
  removes in `finally` (the t_ccf16348 lesson), proves census / export /
  source.json / reconcile / hotfix outputs byte-deterministic, and
  requires each planted lie — a malformed census line, a row count that
  disagrees with the CSV, a missing binary — to die by name. No game
  bytes are parsed here: forge reads CASC + WoWDBDefs; this only captures,
  hashes and records.

Honest absences: nothing has run against a real client yet — the Forever
installer's download source is the owner's security call
(card t_d2c8a3db). The first real census and extraction land when the
client is installed.
