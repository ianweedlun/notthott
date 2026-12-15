# addon/DUMP-FORMAT.md — pointer

The dump format contract lives in the standalone addon repo:

<https://github.com/ianweedlun/notthott-addon/blob/v0.25.0/DUMP-FORMAT.md>

This path used to hold the contract in-tree. It is now a pointer so the
notthott-side docs do not duplicate a moving contract; the old bytes are in
this path's git history, not deleted.

Current statements (the contract is the authority):

- Canonical addon output: `NotthottAddon.lua`, root `NotthottAddonDB`
  (v0.25.0+, the renamed release).
- Permanent accepted reader roots: `NotthottAddonDB`, `HermesAddonDB`,
  `NotthottDB`. A dump's identity is its content, not its root name; any
  other root is refused by name (`dump_unknown_root`).
- Migration: `Migrate.lua` deep-copies `HermesAddonDB` into
  `NotthottAddonDB` when the new root is absent; the old root and old file
  are never written, renamed or deleted. A pre-`v0.25.0` dump is
  `HermesAddon.lua` / `HermesAddonDB`; its report must say so.
- The importer (`data/importer/scripts/wow_character_sync.py`) and the visitor
  reader accept all three roots; the importer-side notes are in
  `wow-sync/NOTES-hermesaddon-dumps.md`.

See the contract for the full field table, absence semantics, export schema,
parser caps and refusal codes.