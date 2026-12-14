### Added

- **The spell & recipe pages ship: who learns it, and what it costs.** The
  site renders `/spell/<id>/` for every named spell plus every recipe whose
  teaching spell has no named row — identity (name/subtext/category),
  the recipe facet (profession, required skill, KB skill tier labelled
  separately, tool, cooldown, output with a link only where the item page
  exists, trivial range, the reagent table), and the KB row's own lineage
  as `data-lineage-source`/`-build`/`-generated-at` verbatim under a build
  chip that stays the model's. Every field is stamped
  `data-source="kb"` (`Stamp::KbByConstruction`); what a spell *does* is
  not in the read model, and every page names that gap instead of
  inventing it. Absences render as sentences: no recipe ("the KB records
  no recipe that teaches this spell"), no such spell, item absent/nameless
  routes, NULL count preserved as absent, recorded zero as `0`.
- **`notthott-data` reads the recipes and spells groups.** `recipes()`,
  `recipe(spell_id)`, `recipe_reagents(spell_id)`, `spells()`, `spell(id)`,
  `rebuilt_tables()`/`recipes_group_built()`, `ItemRoute`
  (`Page`/`NoName`/`NoRow`/`NoId`), `RecipeLineage`, and
  `ReadError::GroupAbsent` — a v1 model refuses the group by name with its
  own schema version, while an empty-but-present `r_recipes` is an honest
  `Ok(vec![])`; only `rebuilt_tables` separates the two (R15c class).
  `reagent_count` is typed as the KB's claim; the reagent rows are the
  truth, and the two disagree in the wild.
- **The page gate grows the spell/recipe rules.** `item_page_gate.py` is
  now `testing/page_gate.py`, with `spell-page-count`,
  `spell-provenance-completeness`, `spell-absence-sentences`,
  `recipe-lineage-verbatim`, `meta-build-not-lineage`,
  `kb-by-construction-source`, `item-route-states`,
  `reagent-list-is-truth` and `skill-label-distinct` — 17 planted defects
  in `--self-test`, each dying by name.
- **The fixture carries the recipes group.** `make_kb.py` grows
  `db2_spells`/`recipes`/`recipe_reagents` mirroring the producer's own
  SELECT lists, with the measured traps: lineage build `1.60.1.70000` ≠
  meta build `1.60.1.71139`, all-NULL cost row, KB-claim-≠-list row,
  nameless-item reagent, orphan reagent row, empty-named spell, and a
  non-integer recipe id the builder drops silently.

Evidence: two sequential `--force` fixture builds byte-identical (sha256
`113d0827e195978deaf0f1a545fee5b45bf8a1aebc328be9a9e79e3e19931568`); goldens
committed for all six spell pages, `diff -r site/golden <dist>` zero;
`cargo test --workspace --locked` green (5 integration tests incl. the v1
refusal and the empty-group discriminator); `page_gate.py --self-test` —
all 17 planted defects refused by name.
