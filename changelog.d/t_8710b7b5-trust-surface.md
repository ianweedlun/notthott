# Trust surface batch: design system, four-verbs receipts, Prove-It pages, parity register (t_8710b7b5)

Added:

- `site/render/src/design.rs` + `design.css` — the design system: 2006
  bones (paper, ink, double rule, hard shadow) with 2026 manners (one
  accent per source tier, never color-only; 44rem measure in a bounded,
  centered column). The shell inlines the stylesheet into every page —
  B15's self-contained-bytes invariant, no `<link>`, no runtime fetch.
- `site/render/src/design.rs::receipt` — the four-verbs receipt: dot +
  verb + age inline (`The game files say / The server says / Players
  report / We computed`), compact on a page, full on Prove-It with the
  source and a deep link to the exact claim. A named gap renders naked:
  no dot, no verb, no invented number.
- `site/render/src/main.rs` — item pages put the receipt and a visible
  `source:` line on every answered row; absent rows stay named sentences.
  The search shell is one self-contained page: the core and the app are
  real `<script>` tags, the parser is embedded from the same source the
  eval reads (one parser, no model), and the zero state keys on what
  actually loaded — a name miss over the whole index answers absence, a
  filter miss or a bounded slice says it is not a full answer.
- `site/render/src/search_parse.js` — the query parser: the parse shown as
  editable chips, facets grown from the result set (kind counts + id
  span), no 40-checkbox panel. Browser global and Node export are the
  same object.
- `site/render/src/comments.rs` — the Moonbrook Archive: a deterministic
  fictional cast with a provenance gate (a module naming real player
  data fails the build by name).
- `site/render/src/main.rs::write_prove_it_pages` — `/prove-it/` landing
  plus one page per shipped capability, claims first, deep links by claim
  anchor (`/prove-it/items/#claim-item-100-sell_price_copper`).
- `PARITY.md` — the parity register seeded beside `CAPABILITIES.md`: 18
  Wowhead behaviors, each same / better / absent-with-reason, with the
  axis, the reason and the return condition for every absent row.
- `testing/page_gate.py` — the zero-state harness runs the page's scripts
  as a whole with `window === globalThis` (the page's bare globals), and
  the self-test plants die by the checks that exist (the qualified-zero
  plant now names `search-zero-state`, the behavior that catches it).
- `testing/item_page_gate.py` — unchanged in this batch; the item pages
  carry the visible source line the rule already required.

Verified on the head:

```
$ python3 testing/page_gate.py
PAGE_GATE OK provenance, absence, escaping, lineage, routes, search, goldens all green
$ python3 testing/page_gate.py --self-test
self-test: all 63 planted defects died by name (the source declares 63 refuse sites)
PAGE_GATE OK self-test green
$ python3 testing/item_page_gate.py
ITEM_PAGE_GATE OK provenance, absence, drop sources, escaping, goldens all green
```

Determinism: the renderer emits the same bytes for the same model; the
goldens are the fresh fixture render with zero normalization. The
say-it-out-loud human sign-off and the axe-based 390px `design_gate` are
recorded as the remaining checks on this card, not claimed here.