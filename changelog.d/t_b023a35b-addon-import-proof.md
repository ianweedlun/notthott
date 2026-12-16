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
  the root rather than the (derived) file name. `captured_from` still names the
  file actually read — that string is a separate golden-output decision.
