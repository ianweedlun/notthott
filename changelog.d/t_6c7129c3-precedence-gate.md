### Added

- **The precedence gate exists again: every rendered answer names its tier,
  and the tier is checked against the stamp beside it.**
  `testing/precedence_gate.py` reads the committed goldens (a fresh render is
  already proven byte-identical to them by `item_page_gate.py` in the same CI
  job) and enforces six rules, each with a planted lie that `--self-test`
  proves turns the gate red by name: `ladder-table` (the document's ladder
  still lists client > server > KB > computed > void), `tier-required` (every
  `data-value` names a tier, and an empty tree is red rather than vacuously
  green), `tier-stamp-agreement` (a KB row `db/table/id` is `kb`, a pinned
  extract — `sha256`/`licence`/`upstream` — is `server`, and never the other
  way round; a tier the renderer has no stamp shape for is refused), 
  `field-coverage` (every rendered `data-field` maps to a matrix row, so a new
  field cannot ship without its tier), `ladder-order` (each row's order is the
  document's ladder or records a `reason:`, and a tier marked able to answer is
  ranked), and `silent-override` (a page never prints a tier its row does not
  declare, and never prints below a tier that can answer unless the row
  records a `reason:`). CI runs it beside the item-page gate.
- **The field matrix now covers every field the reboot renders.**
  `docs/data-precedence.md` gains `item.starts_quest` (client > kb > void; the
  read model has no client tier, recorded as a reason) and
  `item.max_durability` (server > void: the client cannot cap durability per
  item and the item-slice KB has no column, so the CMaNGOS extract answers),
  and `item.quality` / `item.sell_price` record the reason the reboot's page
  draws the KB while the client can answer — the gate refused them without it.

### Fixed

- **Three claims in `docs/data-precedence.md` no longer outrun the tree.** The
  census-citation paragraph said a gate resolved `census:` citations (the
  reboot's gate reads the ladder, the matrix and the pages, and the census
  index is not in this tree); tie-break rule 5 cited `precedence_gate.py`
  rule 3 (the gate now names its rules); and "Pages that name their tier"
  described `wow-chat/view.py` literals as gate-enforced (the reboot's pages
  name the tier in the markup, and a per-field visible tier word is left as an
  open product question).
