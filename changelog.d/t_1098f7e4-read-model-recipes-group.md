### Added

- **The read model answers who learns a craft and what it costs.** The
  importer gains an additive `recipes` group: `r_recipes` (2,349 rows, PK
  `spell_id` — the teaching spell's id, so the page joins `r_spells` for the
  learner) and `r_recipe_reagents` (8,041 rows, PK `spell_id`+`slot`), copied
  from the staged KB with every row stamped and the KB's per-row provenance
  (`source`/`build`/`generated_at`) carried verbatim; `schema_version` bumps
  `"1"` → `"2"` and `counts` names both tables. Evidence: two sequential
  `--force` builds over the unchanged staged KB are byte-identical (sha256
  `3656dcea8c29143e8b0863ac01fea8d7b24830c2e57a10e0bf66fc376509ee70`,
  18,673,664 bytes, no clock coordination); `importer_suite.py` 8/8;
  `byte_equality.py` fixture mode 23 files identical.
