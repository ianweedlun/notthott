# NPC "no Creature row" pages no longer blame the client

Adversarial QA (`t_e1af58be`, defect card `t_c95f21b4`, D3-R1) found 15,135 NPC
pages printing "The client records no model for this creature, so the page shows
none." for an entity whose bake report says "no Creature row names NPC N". The
read model's Creature table has 179 rows (vanity pets only); the other ~15,135
NPCs have a model in the client but no Creature row in our data, so the page
blamed the client for a model it records. The page_gate rule at the time only
refused the client sentence on a `Display ids` row / `ModelResourcesID_0` row /
stamped appearance id, and those pages carry none — so the gate passed the lie.

### Fixed

- `renders::Reason::NoCreatureRow` classifies the report's "no Creature row"
  why (and the measured "no row in extract" a scoped client lookup records),
  and `Kind::Npc::absence` gives it its own sentence: "The baked asset table
  has no creature row for this NPC, so the page shows none." The client
  sentence is no longer reachable for that why. The 179-row
  `asset-tables-71427/Creature.csv` is the CDN store's pinned asset-bake
  subset, not the client's full table (full census 841,631); the gap is
  closed by the full-export card `t_606723c5`, and until then the page must
  name the asset-table gap, never the client.
- `testing/page_gate.py` copies the new sentence, classifies the report `why`
  per page, and cross-checks every page against its report entry: the page must
  read that reason's sentence. A data-gap why can never print the client
  sentence, and any other report/page disagreement is refused by name
  (`render-absence-data-gap`, `render-absence-report-mismatch`,
  `render-absence-report-unclassified`).
- `--report <bake-report.json>` is new for `page_gate.py --model/--dist`, and
  `real_model_gate.py` passes the bake report for the real corpus, so the
  full-scale gate runs the cross-check too.

### Added

- Self-test plant `render-absence-data-gap`: an NPC page carrying the client
  sentence, a report entry "no Creature row names NPC 2", and no HTML model id
  — the exact shipped shape — must die by name. The gap root's honest page is
  the positive control that the refusal is about the sentence, not the page.
- `cargo test` case: a "no Creature row" why maps to `NoCreatureRow`, and an
  NPC prints the data-gap sentence rather than the client sentence.