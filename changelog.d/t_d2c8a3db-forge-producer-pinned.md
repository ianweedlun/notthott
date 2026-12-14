### Added

- **The client oracle's producer is pinned durably (`vendor/MANIFEST.json`
  gains two clone entries).** The full polestar source clone
  (`polestar-repo`, upstream `next` at the pinned commit `07a8b86`, GPL-3.0)
  moved out of the agent scratch home — pruned after 24h idle — into
  `wow-sync/clones/polestar`, the gitignored host-local staging tree every
  other third-party home already uses. This is the forge-gamedata home the
  client oracle runs from: `forge gamedata list` (the census), `export
  --table T` (the pinned extraction) and `hotfix` (the DBCache overlay)
  all execute from this checkout (owner directive, card t_d2c8a3db: the
  ultimate oracle is the game data itself; wago demotes to cross-check).
  With it, WoWDBDefs (`wowdbdefs`, `master` @ `3408a80`, definitions CC
  BY-SA 4.0 / code BSD-3-Clause) is checked out at polestar's canonical
  `data/sources/wowdbdefs` and pinned — the table definitions forge reads
  the installed client's DB2 files with, credited, never copied. Both
  entries follow the manifest's standing rule: a missing host checkout is
  a named absence, never a failure; CI has no databases.

Honest absences: the extraction itself (`client-tables/<build>/`) and the
in-tree census wait on the Forever client installer, whose download source
is the owner's security call (never a random mirror).
