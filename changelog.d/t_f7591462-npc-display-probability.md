### Fixed

- **The NPC asset resolver now follows the display slot with the highest
  nonzero `DisplayProbability` instead of always taking `DisplayID_0`.** A
  creature can name up to four weighted displays; slot 0 is a column, not a
  default. That was baking the zero-weight holder for 61544 (slot 0 display
  169 -> model 124637, the sha256 `2b5bcf26123c0c31d273dc1db516d29dc88ac2a62520e9e9636c659c2d59a2ef`
  PNG) and 270313 (1126 -> 124637) instead of the intended 13069 -> 124640
  and 15435 -> 124639, and naming 56187 -> 125512 for 121295/130357 instead
  of 11686 -> 124640. The refusal now names the display and model the plan
  actually chose, and a cache entry from the old plan is evicted before a
  re-bake or a refusal, so the holder cannot be served as the fixed render.
- **The check that would have caught it.** `asset_renders.py --self-test`
  gains the four ids with their real displays/models, asserts the weighted
  slot and provenance, asserts the zero-weight models are never chosen, and
  asserts the no-texture refusal names display 11686 / model 124640. It also
  covers the cache: a warm hit for the same plan still returns `cached`, a
  warm hit for a different plan is evicted and redrawn, and a no-texture
  plan with a stale holder in the cache evicts it before refusing.
- **Counts on the real 1.60.1.71427 asset tables:** 4/4 resolve to the
  weighted slot; a scratch re-bake against the old report/cache refuses all
  four with the right ids (13069/124640, 15435/124639, 11686/124640,
  11686/124640) and leaves no holder PNG in the cache or served tree.