### Added

- **The addon stands alone in its own repo, born renamed** (`t_94a1e758`):
  [NotthottAddon](https://github.com/ianweedlun/notthott-addon) `v0.25.0` —
  folder `NotthottAddon`, TOC `NotthottAddon.toc`, main `NotthottAddon.lua`,
  SavedVariables root `NotthottAddonDB`, dump `NotthottAddon.lua`. Seeded from
  predecessor public snapshot commit `612ed6d6823120014cec01064e3865b062041f49`
  (fork `0.25.0`), not a GitHub fork; the collector lineage is in the repo's
  `NOTICE`. `Migrate.lua` deep-copies `HermesAddonDB` into
  `NotthottAddonDB` when the new root is absent; the old root and old file are
  never written, renamed or deleted. The old roots (`HermesAddonDB`,
  `NotthottDB`) and the old file name (`HermesAddon.lua`) remain permanent
  accepted reader history; a pre-`v0.25.0` dump's report must say so.
- **The notthott-side module docs point at the new repo**: `addon/SOURCE-REPO.md`
  and a now-pointer `addon/DUMP-FORMAT.md` (the contract moved to the new repo;
  the old bytes are in git history). `vendor/MANIFEST.json` gains a
  `notthott-addon` clone entry pinning the release commit, the seed commit and
  the tag. The `addon/AGENTS.md` amendment is carried separately for owner
  application (see the card handoff).