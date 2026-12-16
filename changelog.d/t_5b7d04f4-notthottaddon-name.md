### Changed

- **The character page and the importer now name the current addon dump
  `NotthottAddon.lua` (v0.25.0+).** The upload label on `/character/` reads
  "Bring your addon dump (NotthottAddon.lua; older HermesAddon.lua dumps
  still accepted — addon/DUMP-FORMAT.md)", and the importer's `captured_from`
  reports a new dump as `NotthottAddon.lua dump`. A pre-v0.25.0 dump keeps
  its own label (`HermesAddon.lua dump`), per `addon/DUMP-FORMAT.md` "Roots
  and migration"; the legacy `HermesAddon.lua` fixture name in the page gate
  is kept on purpose as the legacy-path check.
