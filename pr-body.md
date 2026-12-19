## D3-R1: NPC "no Creature row" pages blame the client

Follow-up to t_c95f21b4, opened against PR #699 head `8e5d29aad6`
(base `notthott/t_59c67bc6-render-models`) so the diff is this fix only.

### The defect

15,135 NPC pages printed "The client records no model for this creature, so
the page shows none." for a bake-report why of "no Creature row names NPC N".
The read model's Creature table has 179 rows (vanity pets only); those NPCs
have a model in the client but no Creature row in our data. The page blamed
the client for a model it records. The old page_gate rule refused the client
sentence only on a `Display ids` row / `ModelResourcesID_0` row / stamped
appearance id — those pages carry none — so the gate passed the lie.

### Fixed

- `renders::Reason::NoCreatureRow` classifies the why; the NPC sentence is
  "Our data has no creature row for this NPC, so the page shows none."
  (`site/render/src/renders.rs`).
- `testing/page_gate.py` copies the sentence, classifies each page's report
  `why`, and cross-checks every page against its report entry: the page must
  read that reason's sentence. New rules: `render-absence-data-gap`,
  `render-absence-report-mismatch`, `render-absence-report-unclassified`.
  `--report <bake-report.json>` wires the cross-check into
  `page_gate.py --model/--dist`; `real_model_gate.py` passes the bake report
  by default (found above the model).
- Self-test plant `render-absence-data-gap`: an NPC page carrying the client
  sentence, a report entry "no Creature row names NPC 2", and no HTML model
  id — the exact shipped shape — must die by name. The gap root's honest
  page is the positive control.

### Verification (real corpus, build 1.60.1.71427, 72,973 pages)

- Re-rendered the model of record with the fixed binary: **15,135** npc pages
  carry the data-gap sentence, **0** npc pages carry the client sentence
  (was 15,135), **0** item pages carry it.
- `diff -rq` old deployed dist vs new: **15,135 files differ, all under
  `npc/`** — 0 item/spell/quest/zone regressions.
- `page_gate.py --model ... --dist ... --report ...` → OK, report cross-check
  on, every page checked against its report why.
- `real_model_gate.py` → OK (item_page_gate, page_gate with report,
  precedence_gate).
- `page_gate.py --self-test` → 110/110 planted defects died by name (new
  plant included; the source declares 110 refuse sites).
- `cargo test renders::` → 11/11.

No merge.