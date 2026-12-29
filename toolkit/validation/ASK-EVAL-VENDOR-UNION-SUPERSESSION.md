# Ask-Engine Eval — supersession record (2026-12-29)

## Context

Supersessions applied by orchestrator AFTER merging BLESSED Slice 3 Ask-parity candidate `057d21519e87df2bc5c7e45276ce83e6d35f1e4e29ec7b5c4501582b7b185853` (amy BLESS `t_c63c0b4c`). Ask `vendors.sold_by` now reports the shared held-vendor union (`item_source.sold_by` from `annot:foreverfraddons` union `world:eglink` `vendor.stock`) that item pages and API `fields.sold_by` already render, instead of EG `world:eglink` stock alone. Bender left all CSVs byte-identical; amy independently verified the 124-union counts.

| CSV file (line) | Field | Before | After | Reason |
|---|---|---|---|---|
| `ask-eval-02.csv` (122) | `sold_by_count` | `{"expected_value": "6"}` | `{"expected_value": "124"}` | Held vendor union for item 2320 returns 124 distinct vendor NPCs (all 6 prior EG-observed vendors retained inside union — verified in test and by amy BLESS t_c63c0b4c). |
| `ask-eval-02.csv` (124) | `sold_by_count` | `{"expected_value": "6"}` | `{"expected_value": "124"}` | Same item 2320 vendor union as row 122 (6 EG-observed all inside 124 union; Ask now matches API fields.sold_by_total and page Sold by count). |

**Byte-identity:** apart from the rows listed above (and an added `notes` header column where needed to carry the pointer), all other CSV lines are unchanged. Original dated run reports are untouched.
