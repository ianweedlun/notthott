### Fixed

- **`wow-sync/router/scripts/npc_join.py`** now calls the resolver that shipped
  on `origin/main`: `asset_renders.creature_display_slot(creature, npc_id)`
  (PR #704), not `choose_display(creature)` from the closed PR #702 branch.
  As merged, PR #703 died with `AttributeError: module 'asset_renders' has no
  attribute 'choose_display'` before classifying a single `r_npcs` id. With
  the landed resolver the join reproduces the pinned-subset counts exactly:
  139 `model rendered` / 40 `no texture` / 2 `non-creature` / 15,133
  `no Creature row` (15,314 ids).
- **Test:** `testing/npc_join_contract.py --self-test` plants a Creature row
  whose zero-probability slot 0 names a different display from the weighted
  slot 1 and requires the join to walk the weighted slot through
  CreatureDisplayInfo and CreatureModelData; it also checks ids 1/2 and a
  named refusal. Wired as an unscoped CI step. Against the pre-fix join it
  fails by name with the same `AttributeError`.
