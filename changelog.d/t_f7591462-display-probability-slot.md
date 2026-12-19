### Fixed

- **NPC display slots follow the probability, not slot 0.** `asset_renders.py`
  picked `DisplayID_0` for every NPC, so 61544 and 270313 rendered the
  invisible holder (model 24 / M2 124637) instead of their intended slot-1
  display (13069 / 15435), and 121295/130357 refused on the zero-probability
  slot. The resolver now chooses the slot with the highest nonzero
  `DisplayProbability` (ties to the lowest slot), never slot0 when its
  probability is 0. On the pinned 179 rows this changes exactly four ids and
  leaves the other 175 on their previous display: 61544 -> 13069/124640,
  270313 -> 15435/124639, 121295/130357 -> 11686/124640. The four intended
  displays carry no `TextureVariationFileDataID` in the pinned subset, so their
  bakes refuse by name rather than drawing the holder. Fixture and self-test
  cover the four, a tie, and a single unweighted display.