# Zone quests roll up by the client's UiMap zone; quest pages link back

## Added

- `data/importer/client-oracle/ui-map-assignment-1.60.1.71427.json`: a cited,
  54-pair reduction of the client's own `UiMapAssignment` table (UiMapID ->
  AreaID), read with the pinned forge against the installed 71427 client. It
  carries the build, forge/defs commits, the extraction command, its row count
  and its CSV sha256. `quests.json.zone` is a UiMap id and zone pages key on
  AreaTable ids; the namespaces collide numerically (UiMap 320 is Ahn'Qiraj,
  area 320 was a farm in Arathi), so the id is resolved through this pin rather
  than joined raw or guessed from a corpus vote. The CSV was extracted into a
  scratch dir, not added to the pinned 50-table export.
- `r_quests.place_area_id`: one place per quest — its client UiMap zone through
  the pin, else its own `area` rolled up `r_zones.parent_area_id`; only an area
  this build gives a zone page is stored, so no quest links to a dead zone.
  `_annotate_zone_stats`, `ReadModel::zone_quests` and the quest page's Zone
  link all read this column, which makes zone -> quest and quest -> zone one
  source (`ui_map_assignment_sha256` in `read_model_meta` is the pin's receipt).
- Every `/quest/<id>/` page whose quest has a place now renders its Zone as a
  link to `/zone/<place_area_id>/` (D6); 6,003 of the corpus's 6,090 quest
  pages get one, the rest print the existing named absence.
- `page_gate.py` rule `zone-quest-bidirectional`: every quest a zone page lists
  must have a link back to that zone on its quest page. A self-test plant
  replaces the anchor with plain text and requires the rule to fail by name.
  Data-side test: `quest_place_is_the_zone_that_lists_the_quest`.
- Measured on the real corpus (Wowhead counts from the QA report's pinned
  captures; ours are the rendered Quests tables): Arathi Highlands 117/179
  (65%), Durotar 151/156 (97%), Ironforge 254/441 (58%), Stormwind City
  244/445 (55%). Before this change the pages carried 58, 51, 90, 92. Each zone
  page's src-note names the model and says the shortfall is measured, not
  hidden. **Stated tolerance:** full coverage of the quests the client places
  in each zone; Wowhead's city tabs also count quests that merely start or end
  there, so parity for the three cities is not claimed by this card.

## Changed

- "Content level" is now **"Quest levels"** on every zone page (D4): the value
  is still min/max of the listed quests' levels. There is no client zone level
  range in the pinned export (no ContentTuning table), so the label no longer
  claims one. The page's prose names it a range over the listed quests.
- `docs/data-precedence.md` rows `quest.zone`, `zone.level_range`,
  `zone.quests` and `zone.quests_list` name `place_area_id` and the pin.

## Not added

- The hub/spawn model that counts quests starting or ending in a zone: it is a
  separate read-build card (spawn -> ui_map join), and its Durotar frame overlap
  is unsettled. The search index is untouched (D1/D2/D5's card), as is
  `/zone/16941/` "Crafting" (D5). No pinned client-tables CSV was added; that
  extraction's pin is a pinned-source card of its own.
