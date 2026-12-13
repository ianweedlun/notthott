### Changed

- docs: the recipe-tree record is corrected — the same-day "accept absence"
  ruling (card `t_40bcb433`, PR #498) was overtaken by the card's own repair:
  the three databases had moved to the in-tree `wow-forever-db` namespace in
  the 2026-11-30 cutover, and the commands actually died on nine hardcoded
  `sys.path` resolvers pointing at the deleted pre-rename workspace root,
  now rewired `__file__`-relative. `recipe_tool` works again on this host;
  the absence record is deleted and superseded by
  `docs/decisions/2026-12-13-recipe-tree-repair-overtakes-ruling.md`
  (`t_40bcb433`).
