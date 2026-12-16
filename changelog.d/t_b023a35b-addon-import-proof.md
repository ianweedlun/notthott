### Added

- **The importer accepts the addon's three roots and refuses unknown roots by
  name.** `wow_character_sync.py` now reads the top-level global a dump opens
  with and accepts only `NotthottAddonDB`, `HermesAddonDB` and `NotthottDB`
  (`addon/DUMP-FORMAT.md`). Any other root — or a file with no root global — is
  refused as `dump_unknown_root` (exit 2) before any table is normalized or any
  character folder touched, with no fallback to a filename guess. A planted
  `NotthottAddonDB` dump imports cleanly; a pre-`v0.25.0` `HermesAddonDB` dump
  is still accepted.

- **The state report names the root it came from.** `<slug>-STATE-REPORT.md`
  now opens `Retrieved … from `<canonical file>` / `<root>` (the file read was
  …)`, so a `HermesAddonDB` dump is reported `HermesAddon.lua / HermesAddonDB`
  and a `NotthottAddonDB` dump `NotthottAddon.lua / NotthottAddonDB`, keyed by
  the root and the file name actually read together, never a guess from the
  (possibly derived) file name alone.

- **The state report's `Retrieved` date is now capture-derived, not the import
  clock.** It previously stamped `Retrieved <date>` with the import wall clock
  (`now`), so re-importing the same dump on a different day changed the report's
  bytes — a receipts-contract violation the byte-equality fixture's same-second
  retries were absorbing. The date now derives from the capture (`dumpedAt`),
  making the whole report byte-reproducible from the dump alone. The vault
  ledger's event stamps (`imported_at`, `stamped_at`, `.lastsynced`) remain wall
  clock, as the 2026-12-13 importer-stamp ruling sanctions.

### Changed

- **The byte-equality golden was re-cut for the report-line change.** The
  fixture comparison target moved from the move commit (`archive/poc-final`,
  `d3710dcc`) to `archive/character-sync-golden` (a child of `d3710dcc` with the
  report line regenerated), and `testing/byte_equality.py` pins the new commit.
