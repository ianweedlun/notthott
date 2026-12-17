### Fixed

- PR #633 QA defects (t_63c30be5). The strict ask server no longer refuses
  to boot: the engine's NPC register matches CAPABILITIES.md (`shipped`), and
  `testing/check_capabilities.py` now fails when the manifest and the route
  register disagree by name, so the cap-drift cannot ship again.
- `/prove-it/npcs/` is generated with a labelled sample and a landing link,
  and every NPC receipt anchors on its own page and self-links there instead
  of pointing at the old hub, so the 10,466 dead `/prove-it/npcs/#claim-`
  links are gone. `testing/site_gate.py` checks the built tree: every internal
  href resolves and every fragment has an id, every `data-sha256` is 64 hex,
  and the NPC disclosures (world DB name, world DB identity, Drops scope,
  costItem names, barter rank) are present.
- Name mismatches surface the world DB name: the read model carries
  `r_npc_world_db.world_db_name`, the page titles from it when the roster
  says "Unknown", and prints "the world DB calls this ..." on the Name row,
  plus a World DB row block (classification, creature type/family, display
  ids, overlay membership, world-DB-only, source).
- Vendor cost items resolve to the KB name and link to the item page; a
  currency prints the source's name when it recorded one ("Honor Points")
  instead of a bare id. Bartered entries print `rank N → Standing amount`
  (and `rank ?` when the game would not say the rank), and the vendor note
  states the `bartered[rank][standing]` schema.
- Drops state the scope: the overlay's whole npc kind, not the full loot
  template and not the item page's quest-only scope, with the dataset counts
  the build actually read (36,838 rows / 4,186 NPCs / 25,272 with chance /
  11,566 without) and the brief's 1,067 of 1,422 quest-flagged count named
  as not sourced (no quest flag in the data file, 0 world-DB quest rows).
- `testing/ask_serve_smoke.py` proves the engine loads before the socket
  binds, so a cap-drift fails the boot instead of the first probe.
