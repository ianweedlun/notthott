### Added

- Item mentions render like the client's chat link: `[Full Name]` in the
  item's quality colour, via one shared `design::item_link` used by every
  cross-page mention (relation rows, recipe reagents, quest rewards and
  starters, NPC drops and vendors, the character page's item tiles).
- Item mentions carry a tooltip with the name in its quality colour and the
  tier word and item id beneath it, built from text nodes only — a name with
  `<`, `&`, a comma or an apostrophe stays inert.

### Changed

- `/item-names.json` now carries each item's quality id, tier class and tier
  word, so the character page can colour a mention it builds client-side.
- The item page gate refuses any `<a href="/item/…">` that is not the shared
  classed, bracketed, model-tiered mention; its self-test plants a bare
  anchor, a one-tier-off mention and a bracketless mention that each die by
  name.
