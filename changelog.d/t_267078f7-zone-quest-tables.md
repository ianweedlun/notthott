# Zone pages carry a Quests table; the tables we cannot draw say so

## Added

- `/zone/<id>/` renders a **Quests** table under the identity block: every
  `r_quests` row whose own client `area` id is that area, ordered by name
  then id (a fixed order — two renders are byte-identical), each row a link
  to `/quest/<id>/` with the quest's own level and required level cells.
  The rows and the identity row's count are one query over one table, so the
  count and the list cannot disagree. Read-model reader:
  `ReadModel::zone_quests`.
- `zone.quests_list` in the precedence matrix and `zone_quest_name`,
  `zone_quest_level`, `zone_quest_required_level` in `precedence_gate.py`'s
  `FIELD_OF`: every cell carries its own source, tier and age like the rest
  of the surface.
- `page_gate.py` zone rules: the identity count must equal the table's row
  count, a zero-quest zone must print the named-absence sentence rather than
  an empty `<tbody>`, and every `/quest/<id>/` link a zone row prints must
  resolve to a page in the same render. Self-test plants both lies and
  requires each to fail by name (`zone-quests-table`, `zone-quest-links`).
- Named absences on every zone page for the tables the pinned corpus cannot
  draw yet: NPCs (no quest-giver/turn-in id join in the read model; the
  spawn-to-ui-map join is a read-build change), Fishing (no fishable-object
  type and no fishing loot table anywhere we pin), and Quest rewards
  (`r_quest_rewards` empty; 36 reward blocks in `quests.json`). Each names
  the missing source rather than printing a zero or an empty table.
- `testing/size_gate.py`: `zone` joins the data-table kinds whose stamped
  tables are excluded from the design-shell budget. The budget comment
  always said the zone identity table was excluded; `data_spans()` did not
  exclude it, so the first table added would have breached a budget meant
  for the shell. Measured after the change on the fixture build: zone
  design-shell max 2,778 B against the 12,000 B budget.

## Not added

- The NPCs, Objects, Fishing and Quest-rewards tables: each is printed as a
  named absence (above). The spawn/`ui_map` join that reaches near Wowhead's
  NPC tab is a read-build card, objects need a type filter before their count
  means anything, and fishing has no source in any pinned dataset.
- Client-side sort/filter: the repo has no table-sorter precedent and any new
  `/js/*.js` needs a sha256 pin; every table stays correct with JS off, in a
  fixed order.
