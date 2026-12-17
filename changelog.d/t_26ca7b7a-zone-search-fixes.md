# Zone search stops offering coin flips: one row per place, no placeholders, stubs labelled

QA `t_ef726e58` (defects D1, D2, D5) found the zone slice green in a branch
render and dishonest on the served site: duplicate AreaTable names reached the
index unqualified, the client's own non-place rows shipped as zones, and the
live process still answered 404 for every `/zone/` URL.

### Changed

- A zone name shared by more than one AreaTable row now reaches the index and
  the page heading with a qualifier taken from the row itself — the parent
  area's id, else the map it sits on, else its own area id. The parent is
  qualified by id rather than name so a sub-area never answers a search for
  its parent's name: `arathi highlands` still names exactly one zone. When
  exactly one colliding row carries quests, that row keeps the bare name (it
  is the place the name means) and the others are qualified; any remaining
  collision gets the area id appended. The identity row still shows the
  unqualified AreaTable name, stamped to `wow_forever.db/db2_areas/<id>`. In
  1.60.1.71427 that is four `Elwynn Forest` rows and two `Stormwind City`
  rows becoming distinguishable labels instead of identical rows.
- A zone page with no quests says so in a stub sentence (`data-field=
  "zone_stub"`), so a vocabulary row is never presented as a populated zone.

### Fixed

- `wow_read_build.py` drops AreaTable rows the client itself marks as
  non-places from `r_zones` (and so from `r_zones_fts`, the pages and the
  search kind): area 16941, the `CraftingQuestNameOnly` bucket with its 150
  quests (D5), and the 40 rows carrying a raw placeholder name — 39 with
  `UNUSED` welded into the name and 5 `***On Map Dungeon***` rows, none of
  which carries a quest. The zone vocabulary shrinks 1,375 → 1,334.
- `page_gate.py` grew the rules the defects needed, each with a self-test
  plant that must fail by name: `zone-heading` (the page's heading must be
  the model-derived label, so a duplicated name cannot lose its qualifier),
  `zone-stub-label` (a zero-quest page must carry the stub sentence; a page
  with quests must not), `zone-name-collision` (no two zone index rows share
  a name) and `zone-placeholder-name` (no `UNUSED`/`***` name in the zone
  kind). The fixture KB gained area 1414, a second `Durotar` row with no
  parent, map or quests, so the fixture render exercises the shape.
- `testing/zone_live_smoke.py`: the deploy-path probe D1 asked for. It fetches
  the serving process (default `http://127.0.0.1:8765`) and asserts
  `/zone/45/` is 200 with the zone identity row, `/zone/16941/` is 404, the
  served `/search.json` carries the `zone` kind, `"arathi highlands"`
  resolves to exactly one zone row (45), and no zone row is a duplicate or a
  placeholder. Run it after `systemctl --user restart notthott-site`.

### Not changed

- The read model's quest join (`r_quests.zone`, the UiMap roll-up, quest-page
  Zone field, zone level ranges) is the separate card for `fry` (D3/D4/D6).
  This card touches only which rows become zones and how they are labelled.
- Map images and the NPCs/Fishing/Quest-rewards tables stay named absences:
  the pinned corpus carries no source for them.

### Verified

- Deployed: KB rebuilt (1,375 AreaTable rows → 1,334 zone rows), read model
  rebuilt, site re-rendered (74,291 suggest rows), serving unit restarted.
  `zone_live_smoke.py` on the live process: `/zone/45/` 200, `/zone/16941/`
  404, 1,334 zone rows, `"arathi highlands"` → 1 row, 0 collisions, 0
  placeholders.
