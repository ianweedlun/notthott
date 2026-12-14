### Added

- **The three side datasets are pinned (M2 follow-up), each with
  sha256 + licence + upstream in its own manifest.** The durability
  extract (`cmangos-item-durability-1.12.1`, CMaNGOS classic-db
  z2815 @ `28ef625`, GPL-3.0; 17,718 reduced rows, 8,163 with a
  max durability, 8,159 joined additively onto the 32,011 KB items) now
  feeds `max_durability` on the item pages with inline provenance —
  repair-cost data at last. The quest merge
  (`polestar/data/forever/quests.json`, rebuilt with polestar's own
  `forge data build` at the predecessor-pinned commit `07a8b86`, GPL-3.0)
  carries 6,217 quests: the KB's 4,244 plus 1,923 the KB never held
  (127 placeholder titles excluded by the loader). The quest-only-drop
  overlay (polestar `forever-db` datapackage v2026.11.2, 3,163
  quest-only drop rows over 1,030 items, scoped to the 2,297 objective
  items the served sources do not already cover) is hash-verified
  against its `datapackage.json` before any insert. `vendor/MANIFEST.json`
  pins the polestar clone; the staged data homes under `wow-sync/` stay
  host-local, re-creatable from the named upstreams.

- **A merge-sha refusal, to match the other two inputs.** The durability
  extract and the overlay refused corrupted bytes before importing; the
  quest merge only stamped the hash it computed. Where the merge's own
  `source.json` declares a sha256, a mismatch now refuses the build
  before any merge row is imported (`_refuse_bad_merge`), with a
  self-test canary (13 checks, 4 planted defects die). The quests build
  group declares `source.json` as an input, so the stamp covers the read.

### Fixed

- **The build's no-op check answers content, not the clock.** A stamped
  model whose inputs were absent at stamp time stayed served when a
  dataset was pinned later (a new file changes no stored mtime). The
  stamped branch now also compares the stored durability / overlay /
  merge hashes and versions against the current bytes before skipping.

- **The fixture byte-equality gate gives both sides equal data homes.**
  The moved side inherited the checkout's `NOTTHOTT_HOME`, so the moment
  a dataset was pinned host-locally the new side resolved quest names
  the pinned archive never could — six files of lawful difference the
  same-second retry loop could never absorb. Each side now runs against
  its own empty home (normalised as `<TREE>`), so the gate proves the
  move, and the move alone: 23 files, 78,832 bytes identical.

- The quest loader treats a missing `db2_areas` table as an honest NULL
  zone instead of failing the build (the real upstream KB artifact does
  not carry it).

Honest absences: `quest-entities.json` and `quest-facts.json` (their
lost-tree producers are unrecoverable so far) and drop-source rendering
(the overlay is joined and stamped in the read model; the renderer does
not yet surface it — follow-up).
