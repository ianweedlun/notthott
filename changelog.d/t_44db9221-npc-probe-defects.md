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
  branch now fills both.

- **D3 — no NPC `.table-wrap` scrolls inside itself at 390px.**
  The identity table's min-content was 524px inside a 366px container (the
  64-char sha256 in the source clause has no break point), so identity rows
  clipped and swiped sideways while the document stayed 390 — invisible to
  the document-level 390 bar. The identity table and the vendor stock
  table now permit long tokens to break (`overflow-wrap: anywhere`), and
  the vendor head row keeps `white-space: nowrap` so "Stack"/"Receipt"
  stay on one line. `design_gate` grows the container-level rule
  `table-wrap-overflow`: no `.table-wrap` may have `scrollWidth >
  clientWidth` at 390, with the pre-fix markup as its plant.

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
  (`died as nothing`) is pre-existing and unrelated to this change: it is
  the landing-CSS plant no longer tripping axe, and no landing CSS moved.
