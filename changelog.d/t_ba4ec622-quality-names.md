### Fixed

- **A matched name renders in one colour, its tier's.** Typing in the
  omnibar painted the matched span with the accent (`color: #7c8cf8`) while
  the rest of the name carried its quality colour, so a legendary row read
  half orange and half blue — measured on the built landing: `Regular Item`
  rendered `Regular` in `rgb(124,148,248)` beside ` Item` in `#ff8000`. The
  match keeps its weight (`font-weight: 600`) and inherits the row's ink,
  which is what the paper shell's `.results mark` rule already did; a row
  with no quality now inherits the night ink instead of being mistaken for
  a tier.

### Tests

- `page_gate.py`: new `search-quality-row` rule. The shipped row builder
  runs in node on **both** surfaces (`index.html` and `search/index.html`)
  over one item per tier taken from the shipped `search.json`, plus a
  quality-less row and a row carrying an id the table does not define:
  a tier id must put `q-<tier>` on the name span, no quality must be
  `data-quality="absent"` with no tier class, an unknown id
  `data-quality="unmapped"`, and every class the rows print must be
  declared in the built `css/site.css` with its `--q-*` value in both
  palettes. Four plants (class dropped on the shell, class dropped on the
  landing, absence marker dropped, class unpainted) die by name.

Fixture goldens regenerated: the stylesheet bytes change, so the
content-hashed `/css/site.css?v=` link changes on every page — that is the
whole of the golden diff.
