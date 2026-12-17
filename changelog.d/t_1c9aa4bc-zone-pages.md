# Zone pages render from the pinned client area table

## Added

- `db2_areas` and `db2_maps` in the world DB build, read from the pinned
  `client-tables/1.60.1.71427/AreaTable.csv` (1,375 rows) and `Map.csv`
  (75 rows) already recorded in `data/importer/client-oracle/manifest.json`.
  Before this the builder never read either table, `db2_areas` did not
  exist, and `r_zones` was empty in every build.
- `/zone/<id>/` pages, one per row the build copies: area id, name, type
  (parented vs top-level), parent, continent, exploration level, the quest
  count and level range derived from the quests that name the area, and an
  explicit named absence for the map image (no WorldMapArea table and no
  world-map texture is pinned).
- A `zone` kind in the suggest index (`search.json`), carrying the model's
  own area ids and names.
- `r_quests.area_id`, the AreaTable id a quest's zone resolves through, so
  zone statistics are counts over an id column, never a name match.
- The zone rows in `docs/data-precedence.md`'s field matrix and the
  `zone.*` entries in `FIELD_OF`, with the page's `page_gate.py` zone rules
  and the item gate's page-kind list grown to match.

## Not added

- Map images: the pinned corpus carries no `WorldMapArea` table and no
  world-map texture, so every zone page says so instead of drawing a guess.
- Quest pages still print "the KB records no zone" for a quest whose
  `quests.json` `zone` field is a QuestSort category or a UiMap id; the
  AreaTable id is now carried on `r_quests.area_id`, and wiring the quest
  page to it is a separate change.
