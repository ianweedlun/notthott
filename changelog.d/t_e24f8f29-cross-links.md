### Added

- **Typed cross-links between entity pages (`site/render/src/linkify.rs`).**
  One index built from the read model at render start (items, NPCs, quests,
  zones), shared by every page, linking only references the record itself
  carries: a kill/objective target's NPC id to `/npc/<id>/` (the id is
  trusted only when the page it names carries the same name, so a
  colliding id cannot point at a stranger), an item's drop-source NPC to
  `/npc/<id>/`, its drop-source zone to `/zone/<id>/` when exactly one
  zone page owns the name, an item's `starts_quest` to `/quest/<id>/`, and
  a zone's parent area to `/zone/<parent>/`. Every target is probed
  against the pages the render will emit, so the pass can never produce a
  404, and a zone's parent anchor prints as HTML — the cell that shipped
  in PR #663 escaped it into visible text on 1,191 pages
  (`t_26ad391c` D1), and the page gate now refuses an escaped anchor in
  any zone cell.
  Prose name scans are deliberately absent: QA measured 88–95% precision
  against the brief's 95% floor because 875 NPC and 472 item names are
  ordinary words (`t_26ad391c` D2/D3). Prose linking is its own card
  behind a hand-labelled precision artifact.
