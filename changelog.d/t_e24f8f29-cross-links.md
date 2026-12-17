### Added

- **Cross-links between entity pages (`site/render/src/linkify.rs`).** One
  index built from the read model at render start (items, NPCs, quests,
  zones), shared by every page. Prose fields — quest description,
  completion text, objective text and objective rows, plus the zone and
  NPC identity fields — link the first mention of a named entity under
  three rules a hand-labelled 200-link sample measured at 96.5%
  (`testing/linkify_precision_sample.json`, reproduced from a rendered
  tree by `testing/linkify_prose_links.py`): the name must be proper-noun
  shaped and at least two words (`LinkPolicy::prose_min_words` — a bare
  `Stormwind`, `City`, `Hammer`, `Lady` or `Maul` is a noun or a fragment
  of a longer name far more often than it is the indexed row), a name the
  data writes in lower case (`new life`, `the good stuff`) never links, and
  a match that opens a longer title (`Craftsman's Writ - Dense
  Weightstone`, `Cauldron Lord`, `the stone watcher Fozruk`) stays text.
  Matching is longest-name-first, case-insensitive for multi-word names,
  never touches text inside an existing anchor, `code`/`pre` block or heading,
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
