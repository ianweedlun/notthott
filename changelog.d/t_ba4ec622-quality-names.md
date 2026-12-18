### Fixed

- **A matched name did NOT render in one colour, its tier's — the shipped
  claim was false.** Typing in the omnibar painted the matched span with the
  accent (`color: #7c8cf8`) while the rest of the name carried its quality
  colour, so a legendary row read half orange and half blue — measured on the
  built landing: `Regular Item` rendered `Regular` in `rgb(124,148,248)`
  beside ` Item` in `#ff8000`. This entry's 2026-12-17 text claimed "The
  match keeps its weight (`font-weight: 600`) and inherits the row's ink,
  which is what the paper shell's `.results mark` rule already did". It did
  not: `body.night #suggest li mark` still declared `color: #7c8cf8`, whose
  specificity (1,1,3) beats the `.q-*` class on the parent `.name` span.
  Typing a full name wrapped the whole string in `<mark>`, so no quality
  colour was visible at all. The `search-quality-row` rule this entry added
  asserted `q-*` on the `.name` span only and executed the builder with an
  empty term, so it never saw a `<mark>` and let the false fix ship green.
  The mechanism is fixed by `changelog.d/t_b0a62bbb-quality-mark-and-quest-cells.md`:
  the `<mark>` carries the generated tier class and the night rule inherits
  the row's ink; `search-quality-mark` executes typed queries on both
  surfaces and dies by name on a bare mark or a hardcoded accent.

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
