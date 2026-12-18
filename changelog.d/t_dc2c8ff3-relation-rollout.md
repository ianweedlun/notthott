# NPC and quest pages carry their relation tables

## Added

- **NPC pages render Wowhead's four sourceable relations** (card
  t_dc2c8ff3, continuing the component t_94aa4fb7 built for items):
  `Drops` from `r_npc_drops`, `Sells` from `r_npc_vendor`, and `Starts` /
  `Ends` from the quest merge's start/end npc columns. Each is one
  `<section class="relation-table" data-relation="...">` drawn by the
  shared `relation_table` helper: the heading carries the count of rows the
  table actually has (`Drops (14)`), every row links an in-tree page
  (`/item/<id>/`, `/quest/<id>/`), and a relation with no rows is omitted —
  the NPC keeps its named absence line instead of an empty box. `Starts`
  and `Ends` are two relations, so a quest that both starts and ends at
  the NPC appears in both tables, exactly as Wowhead splits them.
- **Quest pages render `Rewards` through the same component.** The
  `Rewards` list inside `Pays` is now a `relation-table` section with a
  real heading count (`Rewards (6)`) and item links; an empty reward list
  stays the same named absence. The brief's finding stands: a quest has no
  `Related` tab set (only UGC), so `Rewards` is the one feasible quest
  relation, and it is the preview of the item `Reward from` relation.

## Changed

- The NPC vendor table's heading moves from `Vendor stock` to Wowhead's
  `Sells` label (the columns stay ours: stack, per-standing price,
  barter/cost-item form, receipt), and the `Drops`, `Sells` and quest
  headings now carry their row counts.
- The `page_gate` owns the rollout: `check_relation_tables` now runs over
  NPC and quest pages too — heading count == tbody row count, no zero-row
  section, every row links an in-tree page (an unlinked row must carry a
  named absence), and each relation is cross-checked against the store
  (`r_npc_drops`, `r_npc_vendor`, `r_quest_rewards`, and the quest name
  join): a table the store fills that the page omits dies as
  `relation-table-missing`, and a table the store cannot fill that the page
  invents dies as `relation-table-invented`. Five planted defects in
  `--self-test` prove each rule fires.

## Notes

- **Real corpus (read model build 1.60.1.71427, built
  2026-12-17T20:29:07Z):** 4,186 NPCs carry drop rows, 176 carry vendor
  rows, and 1,885 quests carry reward rows. NPC 13155 *Deathstalker Agent*
  renders `Drops (14)` / `Starts (1)` / `Ends (2)`; quest 9023 *The
  Perfect Poison* renders `Rewards (6)` (its six choice items, first
  22347 *Fahrad's Reloading Repeater*); every link is in-tree.
- **Entity types with no feasible relation tables, recorded not built:**
  object pages (no object route and no object data in any pinned source),
  item-set / faction / profession pages (no route in the renderer; set data
  exists in `r_sets` for search only), and the spell `Related` tabs
  (`Taught by`, `Used by NPC`, `Used by Item`, `Modified by`) — no
  NPC↔spell or trainer table is held. `PARITY.md` rows 32–34 cover these
  with return conditions (rows 22–27 are the item-page relations from
  t_64400c90, which this card does not touch).
- **Zones are not duplicated here.** The zone page's `Quests` table is
  card t_267078f7's change (PR #654); this card adds no zone wiring so the
  two lanes do not collide.
- **Still out of scope, unchanged from t_94aa4fb7:** `Transmogrified with`
  and `Outfits` are Wowhead-curated / community content, not game-data
  relations; drop percentages still carry no observation denominator.
