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

### Reconciled against the full export (t_756fcd8a, 2026-12-19)

The TACT wall fell on `t_92ce5fb6`: all 11 residue BLTE blobs were decrypted
(`md5 == content key`), and the full client tables exported with `notes: []`.
**189 rows IS the full client `Creature` table** (sha256 `545d7964…`);
`CreatureDisplayInfo` is 14,237 rows (sha256 `f3d6be2f…`). The
`841,631` / `1,108,759` / `1,365,368` "census counts" above are the fdids
comma-formatted, not row counts — there is no 841,631-row table at this build.
So the 179-row `asset-tables-71427/Creature.csv` was the unencrypted part of
the full table, not the "asset-bake subset vs a larger client census" split
this entry described; the "gap is closed by t_606723c5" framing is retired.

The authoritative 15,314-id classification (`join-diagnostic.json`, produced
by `npc_join.py` @ `a7536839c0` with the full CSVs first in `--tables` order)
is **147 `model rendered` / 42 `no texture` / 2 `non-creature` /
15,123 `no Creature row`**. Exactly 10 ids changed against the 179-row bake
(8 → `model rendered`, 2 → `no texture`). The 15,123 are a **client-data
fact** — the decrypted full table genuinely has no row for them — not an
encrypted residue, not a subset artifact, and never to be called
"encrypted" or "zero-filled".

Consequently the `NoCreatureRow` sentence changed to name the client table
itself: `The client's Creature table has no row for this NPC, so the page
shows none.` It remains distinct from a missing row in the baked asset table
and from a row whose model file could not be bound or drawn; the
`render-absence-data-gap` gate plant and the report cross-check are unchanged
in behaviour. The 15,135-figure in the D3-R1 scan above was the old
179-row bake's corpus (`15,314 − 179`), replaced here by the measured
15,123 `no Creature row` class.