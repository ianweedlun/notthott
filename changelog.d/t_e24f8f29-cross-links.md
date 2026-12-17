### Added

- **Cross-links between entity pages (`site/render/src/linkify.rs`).** One
  index built from the read model at render start (items, NPCs, quests,
  zones), shared by every page. Prose fields — quest description,
  completion text, objective text and objective rows — link the first
  mention of a known entity name; matching is longest-name-first,
  case-insensitive for multi-word names (a one-word name must be
  capitalised in the prose — the zone `Ruins` and the NPC `Here!` exist in
  the model and must not claim "the ruins of Zoram" or "here!"), never
  touches text inside an existing anchor, `code`/`pre` block or heading,
  never links the page to itself, and never links a name that resolves to
  more than one row (875 NPC and 472 item names are shared — an ambiguous
  name stays text).
  Structured references from the Wowhead pattern brief now link in
  place: a kill/talk/object objective target to `/npc/<id>/` (name-checked
  against the id), an item's drop-source NPC to `/npc/<id>/`, its
  drop-source zone to `/zone/<id>/` when exactly one zone owns the name,
  an item's `starts_quest` to `/quest/<id>/`, and a zone's parent area to
  `/zone/<parent>/`. Every target is probed against the pages the render
  will emit, so the pass can never produce a 404.
