### Added

- **Quest-only drop sources render on item pages.** The pinned
  quest-only-drop overlay (polestar `forever-db` v2026.11.2, 3,163 rows
  over 1,030 items) now surfaces as a drop-source section on
  `/item/<id>/`: kind (drop / object / container), resolved source name
  with its kind and id, zone, level range, and the dataset's chance —
  every cell stamped with the row's own provenance (dataset, source
  file, sha256, version, commit, built_at, server tier), the same
  discipline as `max_durability` at row granularity. The reader gains
  `Stamp::Overlay` (a row that cannot print its five pins was never
  importable; now it cannot render either) and the `item_drops` /
  `quest_objective_items` reads.

- **The absence rule is honest about what the model knows.** An item
  page for a quest objective with no overlay row carries the sentence:
  the quest-only-drop overlay names no source, and the read model
  carries no served sources. The read model does not carry the KB's
  `item_sources`, so the page cannot tell a true gap item from one the
  KB serves some other way — and claims neither. An item that is
  neither objective nor overlay-covered renders no section at all: a
  silent item is not a lie, a phantom section is.

- **The item gate grows the `drop-sources` rule** (and plants that die
  by name: a covered page losing an overlay row, a gap page losing its
  absence sentence, a drop row losing its dataset pins). B8 now demands
  the pins a server field's stamp actually carries: licence + upstream
  for the extract, version + commit for the overlay, sha256 for both.
  The gate also gains a supplied-tree mode
  (`item_page_gate.py --model <db> --dist <tree>`) so the real corpus
  is gated by the same rules as the fixture, by command, not by
  hand-editing. The item-slice fixture now carries a quest merge and a
  pinned polestar clone, so the REAL builder produces the overlay on
  CI — fixture coverage by production code, never by a fake.

### Fixed

- The item-slice fixture's `item_sources` row for item 870 used kind
  `npc`, which is not in the builder's served vocabulary; it is now
  `drop`, so the served-exclusion case is actually exercised.
