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