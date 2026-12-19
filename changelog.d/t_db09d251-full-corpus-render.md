### Added

- **The full-corpus model bake is receipted.** All 34,699 read-model
  entities were run through the shipped `asset_renders.py`: 2,593 rendered
  (2,485 item / 108 NPC) and 32,106 named refusals — 31,675 NoAppearance,
  279 TextureRefusal, 152 MissingBytes. The report is
  `wow-sync/router/data/asset-renders.json` (5,984,184 bytes, sha256
  `3ae47559af8fbaeeecb4dc2fbcbdc61ccc79fc3ea95b250acd2b5decc61a1178`).
  The cache and served copy stay host-local and gitignored; the build ships
  the bytes its pages draw from the cache. A deploy with the report and
  cache present serves the renders; a cold build shows the honest
  missing-bake reason (never a client claim).

### Fixed

- Item/NPC pages whose display row exists but carries no `ModelResourcesID_0`
  now say "This item/creature has no world model" instead of blaming the
  client for a model it does record (the client-tier icon can still be
  present). 3,789 corpus entries take the new sentence; the
  `render-absence-client-lie` gate stays red on the old sentence with a
  client icon.
- The same rule now covers missing appearance rows and blank models:
  12,732 pages that carry a client icon say "This item/creature has no
  appearance row" or "This item/creature's model is blank" instead of the
  client-has-no-model sentence (12,679 `no ItemModifiedAppearance row`,
  3 `no ItemAppearance with a display id`, ~50 zero-coverage blank models).
  The gate stays red on the old client sentence with a client icon.