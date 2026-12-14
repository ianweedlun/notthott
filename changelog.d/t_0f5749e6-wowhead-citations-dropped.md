### Removed

- **No Wowhead citations render — anywhere.** The owner ruled on
  2026-12-14 (docs/decisions/2026-12-14-owner-directives-late.md §2):
  "If we're using Wowhead citations, then we're not producing our own
  work." Provenance stamps (source, sha, licence, upstream, built-at,
  tier) carry the site's legitimacy alone. The citation-liveness
  machinery of t_450225fc (PR #531) is superseded by full removal, per
  the ruling's own words.

- **The removal is total, not a rewording.** No item page emits a
  wowhead.com link, and the "compare at Wowhead" affordance is gone.
  The citation-absence sentence does not render either: an absent
  citation is silence, not a named field — the ruling was "drop them",
  not "name their absence", so the renderer emits no Wowhead row in any
  state (answered or absent).

- **The coverage input and its join died with the citations.** Confirmed
  before deletion that nothing outside the citation chain consumed
  `r_items.wowhead_forever_page` or
  `wow-sync/databases/wowhead-forever-coverage/`: the consumers were the
  builder's join, the reader, the two page gates and the fixture — all
  removed together. The read model's `r_items` shape returns to twelve
  columns; a model built before the removal is migrated (the retired
  column is dropped in place, `v_items` rebuilt). The KB's own `wowhead`
  URL column stays in the table: the KB records it, the data policy
  (Tier 4 — citation only) permits recording it, and the reader still
  carries it as a KB answer — the renderer simply never exercises it.

- **The removal guards itself.** Both page gates retired the
  `wowhead-citation` rule with its plants and grew
  `no-wowhead-citations`: any wowhead.com reference on any item page —
  link or mention — dies by name, with the exact pre-removal render as
  the self-test plant. A regression to citations cannot ship silently.

- **The precedence matrix retires `item.wowhead`** (the gate's
  field-coverage mapping with it): a field no page renders has no
  matrix row. The data-policy gate is unchanged in rule — it still
  allows citations and bans fetchers/crawlers — and its clean fixtures
  were updated to the uses that remain (prose mentions, the CI wire);
  the renderer exercises none of the permission any more.

- **One rule refinement fell out, stated here because it narrows a
  check:** B6's visible-source rule demanded the source filename in
  visible text on every item page. The fixture's filler items answered
  exactly one KB field — the Wowhead URL — so with the citation gone
  their pages carry no answered cell at all. A page with nothing
  answered has no row-level source to attribute beyond the header's
  model stamps, so the filename clause now applies only when the page
  carries at least one answered cell. built_at and KB build are still
  demanded of every page.

- Fixture: the item slice no longer writes a coverage input; goldens
  regenerated from the real builder (the fresh render contains zero
  wowhead.com references). Seam contract §2.1 and the rationale above
  updated; both gates plain + self-test green; byte equality holds.
