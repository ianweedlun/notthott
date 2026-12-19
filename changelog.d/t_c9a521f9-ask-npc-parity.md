### Fixed

- **Ask's exact-name NPC resolver no longer reports a row the index
  carries.** The server resolver required a name to be carried by exactly
  one URL across every kind, so a name shared with a quest, a spell, or a
  repeated NPC row fell through to "the KB records no row named ...". The
  engine now asks the resolver for the page kind its intent resolves to
  (`resolver(name, kind)`), and the resolver answers from the row of that
  kind, first in `search.json` order when the kind repeats the name. A
  repeated NPC name links the first row and lists the siblings on the page,
  so every row's id is reachable by the name. The engine also re-resolves
  the exact sentence remainder when hassil's wildcard drops name
  punctuation ("Mr. Smite" captured as "Mr Smite", "Riding Horse (Brown)"
  as "...(Brown"), which had produced the same false absence for 353
  indexed NPC rows.
- **The check that would have caught it.** `testing/ask_npc_resolver_gate.py`
  plants the cross-kind, duplicate-row and punctuation shapes in a
  `search.json`, asserts the shipped resolver links them, then drops the row
  and requires the link to die. A hardcoded resolver and the old strict
  resolver are negative controls, both refused by name; CI runs the gate.
- Parity sweep over the served index: 15,306 `kind:"npc"` rows / 13,816
  distinct names, every row's `/npc/<id>/` linked by `who is <name>`,
  zero misses (1,490 rows share a name with an earlier row and are listed
  as that name's siblings). The three named probes resolve to `/npc/15212/`,
  `/npc/15214/` (with 121295/130357 listed as siblings) and `/npc/2671/`.