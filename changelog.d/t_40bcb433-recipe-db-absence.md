### Changed

- docs: the staged recipe tree's three core databases dangle at the deleted
  `wow-tools` checkout with no copy of the targets on the host; the owner
  ruled to accept the absence — `recipe_tool`, `sniper`, `xcheck_blizzard_api`
  and `blizzard_forever` are unavailable by name on this host and the tree is
  not rebuilt from `RELEASES/0.3.md` (`docs/decisions/2026-12-13-recipe-db-absence.md`,
  card `t_40bcb433`). No shipped capability row assumes them.
