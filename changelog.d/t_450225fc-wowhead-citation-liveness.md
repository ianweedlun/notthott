### Fixed

- **Item 17's Wowhead citation no longer dead-ends (F1, card
  t_9f413985).** The KB records a `wowhead` URL for every item, but
  those URLs are the KB builder's pattern output, not checked pages —
  and Wowhead's Forever branch has dropped item 17 (Martin Fury): the
  citation landed visitors on their "Item #17 doesn't exist" splat.
  1 item page was affected; the count is the coverage input's own
  `dropped` figure, not a survey.
- The rule is derived from a pinned input, never an id literal. No
  export we can pin discriminates dropped from live — the wago `Item`
  export at the KB's own build (1.60.1.71346) carries all 32,011 ids,
  17 included, so the drop is Wowhead's own database state. The only
  honest input is the recorded observation:
  `wow-sync/databases/wowhead-forever-coverage/coverage.jsonl` (one row
  per live render check, sha-pinned in its `source.json`; 5 items
  checked 2026-12-14, 1 absence). The read model joins it additively as
  `r_items.wowhead_forever_page` (1 = verified page, 0 = verified
  absence, NULL = unobserved): a verified absence drops the citation
  for the named sentence ("the verified Wowhead Forever coverage check
  records no page for this item — the citation is dropped"); anything
  else keeps the KB's URL. Citing Wowhead's Live item 17 instead was
  rejected: Live is a different flavor with a different id space, and
  we hold no data proving what its item 17 is — that would be
  misattribution, not repair.
- Both gates grew the `wowhead-citation` rule and its plants: a page
  whose model says the citation is dropped but which renders the dead
  URL dies by name, and so does a page claiming a drop the model never
  recorded. The item gate's absence-sentence rule accepts the coverage
  sentence beside the field-naming one. `--check-bindings` proves the
  coverage input and manifest reach the answer (a sha mismatch refuses
  the join, a missing input is a named meta absence).
- Fixture: the item slice carries its own coverage input (item 869 =
  verified absence, 868 = verified presence, the rest unobserved) and
  the goldens were regenerated from the real builder. Seam contract
  and precedence matrix updated.
