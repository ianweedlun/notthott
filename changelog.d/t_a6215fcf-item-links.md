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
  word, so the character page can colour a mention it builds client-side;
  `page_gate` runs the shipped builder over that shape and refuses anything
  but the component's exact bytes.
- The fixture's hostile name now carries a comma beside its apostrophes,
  quotes and tags, so the bracket-and-colour path is exercised on the
  punctuation the card names, end to end, rather than in a unit test only.
- The item page gate refuses any `<a href="/item/…">` that is not the shared
  classed, bracketed, model-tiered mention; its self-test plants a bare
  anchor, a one-tier-off mention and a bracketless mention that each die by
  name.
- `page_gate`'s escaped-markup plant matched the pre-component anchor
  literal, so it stopped planting once the mention changed shape; it now
  matches the anchor by href and dies by name again.
- `design_gate` reads the join's new `{name, …}` shape instead of assuming a
  bare name string.
