### Added

- **The real corpus ships (M2).** The KB is staged at its documented
  home (`wow-sync/databases/recipes/wow-forever-db/`, host-local data,
  downloaded artifact per the predecessor's `wow_kb_refresh`
  procedure — upstream `gblaku.github.io/wow-forever-kb`, build
  `1.60.1.71346`). The read model builds on it: 32,011 items,
  4,244 quests, 10,118 NPCs, 2,947 rewards; two sequential builds are
  byte-identical. The site renders 24,511 item pages from it and the
  strict handler serves the gate-verified tree on :8765 — the item
  page capability is `shipped`. The spell/recipe/sets groups are
  named absences: the upstream artifact carries no `db2_spells` /
  `recipes` tables (the predecessor's spell-and-recipe KB came from
  the owner's private wow-tools builder, lost with that tree); the
  pages and search index report the absence instead of pretending.
### Fixed

- The byte-equality read-model harness now works against a staged
  KB: `db_paths` (and the fixture generator that models it) honours
  `WOW_READ_DB`, the output redirect the harness has always passed.
- The item-page gate's visible-source rule answers to the model's
  own `read_model_meta` stamps instead of the fixture's constants —
  a differently-stamped model no longer fails for being honest.
- `r_items.quality` prefers the staged KB's own `quality_name`
  designation when the KB carries one (gblaku 2026-12 shape), with
  the older text-column shape as the fallback; both are the KB's own
  column, verbatim.
