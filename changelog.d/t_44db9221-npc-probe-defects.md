### Fixed

- **D1 — the vendor "Special" cell no longer renders blank (t_d376bd8b).**
  The limited-stock branch pushed `limited (stockMax N)` into the plain
  join but not the HTML one, so `/npc/1/`'s fourth stock row carried
  `data-value="limited (stockMax 2)"` in an empty `<td>`: the page held an
  answer no player could read. Both joins now move together, and a new
  `npc-value-visible` page-gate rule asserts the general case — a
  non-absent `[data-value]` cell whose own text (receipt and source clause
  stripped) is empty dies by name, with the pre-fix render as its plant.

- **D2 — cost-item names and currency names reach the visible cell.**
  Only the `(Some(name), Some(Page))` branch of the cost-item builder
  pushed into `parts_html`; the no-KB-name and currency branches pushed
  into the plain parts only, so the cell read `costItems: 15×, 9000×` while
  `data-value` held `item 20558` and `Honor Points (currency 1792)`. Every
  branch now fills both. The linked branch was also dead in a second way:
  the joined `special_html` was escaped again at the `<td>`, so a named
  cost item printed a literal `&lt;a href=…&gt;` instead of a link. The
  cell now emits the assembled markup (every name is escaped at its push
  site), and page_gate grows `npc-markup-escaped` — an escaped anchor in a
  rendered page dies by name, planted on npc 1's drop link. The fixture's
  only cost item has no KB row, so the link path is proved by a
  read-model probe that names item 20558 (see the card's handoff), not by
  a golden.

- **D3 — no NPC `.table-wrap` scrolls inside itself at 390px.**
  The identity table's min-content was 524px inside a 366px container (the
  64-char sha256 in the source clause has no break point), so identity rows
  clipped and swiped sideways while the document stayed 390 — invisible to
  the document-level 390 bar. The identity table and the vendor stock
  table now permit long tokens to break (`overflow-wrap: anywhere`), and
  the vendor head row keeps `white-space: nowrap` so "Stack"/"Receipt"
  stay on one line. `design_gate` grows the container-level rule
  `table-wrap-overflow`: no `.table-wrap` may have `scrollWidth >
  clientWidth` at 390, with the pre-fix markup as its plant. `MOBILE_ROUTES`
  now carries all four fixture NPC shapes (`/npc/1/`, `/npc/2/`,
  `/npc/214954/`, `/npc/6110000/`), so "any NPC page" is measured on every
  one of them, not on two.

- **D4 — a single-token NPC name wraps instead of widening the page.**
  The NPC `<h1>` (and, via the identity table's inherited rule, the name
  cell) now break long unbroken tokens: the probe's 27+ char name took the
  document from 390 to 552; with the rule the same name lays out at 366
  inside the phone column.

### Notes

- D5 (a wrong id lands on the stdlib 404) is untouched: the probe recorded
  it as site-wide, pre-existing and explicitly out of the #648 restyle.
- `design.css` is untouched, so `site.css?v=` is unchanged and every item,
  quest, spell and root golden is byte-identical: `site/golden/npc/**`
  (4 pages) is the whole golden diff.
- The `design_gate --self-test` `axe-color-contrast` red
  (`died as nothing`) is pre-existing and not fixed here. Because it was
  the second plant and the runner aborted on the first failure, it also
  hid every later plant; the self-test now runs every plant, reports each
  failure, and exits non-zero at the end (still red on axe only). Without
  that, the new `table-wrap-overflow` plant would never be exercised. The
  `mobile-layout-viewport` / `mobile-no-overflow` plants now also run and
  pass.
- The `mobile-no-overflow` plant had to grow: unwrapping `.table-wrap`
  no longer widens the document once the identity table breaks its own
  tokens, so the plant now strips both halves of the pre-fix shape
  (wrapper and long-token rules). A plant that stopped planting would
  have been a silent green.
