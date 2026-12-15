# addon/SOURCE-REPO.md — where the Lua addon lives

The in-game collector is not vendored in this repository. It stands alone in
[NotthottAddon](https://github.com/ianweedlun/notthott-addon) at tag `v0.25.0`,
born renamed 2026-12-14:

- folder `NotthottAddon`, TOC `NotthottAddon.toc`, main `NotthottAddon.lua`
- SavedVariables root `NotthottAddonDB`, dump file `NotthottAddon.lua`
- copy-migration from `HermesAddonDB` on load; the old file is never
  written, renamed or deleted
- seeded from predecessor snapshot commit `612ed6d6823120014cec01064e3865b062041f49`
  (fork 0.25.0), not a GitHub fork; lineage and attribution in the repo's
  `NOTICE`

This repository owns the notthott-side contract: accepted roots
(`NotthottAddonDB`, `HermesAddonDB`, `NotthottDB`), the format pointer
(`addon/DUMP-FORMAT.md`), and the importer/export path into `data/`. It does
not own any interpretation of the data the addon collects.