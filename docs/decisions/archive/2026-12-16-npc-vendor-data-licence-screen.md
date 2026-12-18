# NPC/vendor data file — prior-art licence screen, run 2026-12-16

**Screen:** `2026-12-16-prior-art-licence-screen.md` R1 (candidate table),
R2 (licence compatibility with the module the artefact lands in), R3
(clean-room for copyleft), R4 (named reject reasons).
**Tree:** AGPL-3.0 (`LICENSE`). `data/` and `site/render/` declare
AGPL-3.0-or-later (2026-12-16-agpl-crate-declarations).
**Carries:** GPL-3.0 into the AGPL tree per
`2026-12-14-ask-engine-vendoring-ruling.md`; CC BY 4.0 is data-only with
attribution. CC BY-SA 4.0 would need an owner decision before any copy
(R2) — no candidate here is share-alike.
**Artefact screened:** the planned Wave 3 data file
`wow-sync/databases/polestar/data/forever/npc-vendors.json` (16,170,829 bytes,
sha256 `132a8838f22345e10a21786cdaff1a9cec8212f20bced622c35402f2495f8e09`),
a deterministic reduction of three inputs, plus the read model that consumes
it. Every licence below was read out of the upstream licence files / the
datapackage / the file's own `meta` — not from memory, not from the README.

## Candidate table (R1)

| candidate | licence (from the file) | activity | size (measured) | fit (measured) | verdict |
|---|---|---|---|---|---|
| `polestar` forever-db dataset — `wow-sync/databases/polestar/forever-db` (datapackage producer commit `4e1cd841c94d41348635d7c67a7280c8ad9960c5`, client build `1.60.1.70888`, version `2026.11.2`, created 2026-11-21) | **GPL-3.0-only** for `data/npc.jsonl`, `data/spawn.jsonl`, `data/item_source.jsonl` (datapackage `resources[].licenses`); **CC BY 4.0** for the dataset's own layer (`mechanic`/`step`/`note`, schemas, corrections, docs); `NOTICE.md` credits EG Link (CC BY 4.0), CMaNGOS classic-db (GPL-3.0), VMaNGOS/QuestieDB/ForeverTDB, pfQuest (MIT), and the client tables | released 2026.11.1 → 2026.11.2 (CHANGELOG), not archived | `npc.jsonl` 1,399,610 B; `spawn.jsonl` 6,856,910 B; `item_source.jsonl` 1,777,385 B | the roster of record (15,310 NPCs), the spawn points (63,784 npc-kind rows / 9,475 NPCs) and the npc-kind drops (36,838 rows / 4,186 NPCs). The world DB answers none of the three (0 `item_sources`, no spawn/vendor tables) | **adopt** (data; GPL-3.0 carries into the AGPL tree), attribution required, per-row lineage not in the package (recorded limitation, not a blocker) |
| EG Link vendor snapshot — `wow-sync/databases/eg-link-output-wowf/data/wowf/1.60.1.71346/vendors.json` (commit `cc1a3c7a35079b9d1b5e4fdbbd742d7fbaad036a`, 2026-12-14, build `1.60.1.71346`, 8 sources, collected 2026-12-09..14) | **CC BY 4.0** — the file's own `meta.license` and `meta.attribution` ("Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0"), and the clone's `LICENSE` | not archived; daily commits, this pin is 2026-12-14 | 532,369 B | the only vendor-stock source in-tree: 177 vendor NPCs (176 with `entries`) / 2,731 entries / 1,951 copper-priced / 769 barter / 191 costItems / 53 limited | **adopt** (data; CC BY 4.0, attribution required) |
| `wow_forever.db` — this repo's build (`data/importer/scripts/wow_world_db_build.py`) from the pinned 71427 client-tables export (`wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/`) | no upstream licence: built in-repo. The client tables' own game text is © Blizzard Entertainment and is **not** covered by any licence in this screen (the forever-db `NOTICE.md` says the same of its own inputs) | n/a — a build, not a candidate | 3,796,992 B | 179 NPC identities (companions/critters/dummies; classification 0 everywhere, no level/faction/zone). Answers none of spawns/drops/vendor stock. It supplies the 4 world-DB-only roster rows and the 175 shared-id cross-check | **adopt as the repo's own build** for identity only; no third-party bytes copied |

No candidate is rejected. The two third-party data candidates are adopted
with attribution; the world DB is the repo's own artefact.

## Why each passes (R2)

- **GPL-3.0-only → the AGPL tree.** GPL-3.0 is one-way compatible into
  AGPL-3.0, and `2026-12-14-ask-engine-vendoring-ruling.md` already records
  "GPL-3.0 carries" for this tree. The data file does not link any code; it
  is data. The reader that consumes it is AGPL-3.0-or-later, matching the
  tree's declaration.
- **CC BY 4.0 → data only.** Attribution required, no share-alike, no
  copyleft extension. The EG snapshot is data; the file that reduces it
  carries the same attribution.
- **No CC BY-SA 4.0, no CC0, no W3C licence** in any candidate, so the R2
  refusals and the pending owner decision on share-alike are not triggered.

## R3 — clean room

No upstream source was transcribed into the reader or the page. The reader
projects the file's own keys (`costs`, `bartered`, `costItems`, `limited`,
`stockMax`, absence objects) into tables named after what they are; the
rendering reads those tables. The reduction (`tools/build_npc_vendors.py`)
is this repo's code, written against the documented shapes, not a copy of a
producer.

## Residual risks recorded, not hidden

1. **Per-row lineage is not in the datapackage.** Whether any given value is
   CMaNGOS-derived cannot be verified from the package; the file stamps
   `Overlay`/server by the settled design and does not claim client
   derivation. The 2026-12-15 CMaNGOS-retirement ruling is about *sources*,
   and this dataset is a merged package that credits CMaNGOS; the owner
   ruling's consequence for this specific merged dataset is not re-litigated
   here — it is the standing open question in the feasibility brief (§6.1).
2. **The game's own words are Blizzard's.** NPC names/titles and any quest
   objective lines in the package are not covered by GPL-3.0 or CC BY 4.0
   for the package's authors. The data file carries names; `NOTICE.md` says
   so and the pages must not claim a licence for them.
3. **The reduced 204/2,992 cache is not the artefact.** This file is the
   raw single-build 177/2,731 snapshot, not the reduced Honored-only cache
   described in the feasibility brief. The reduction is not reproducible on
   host (a from-scratch run yields 269/3,914) and would have shown 121
   current vendors as absent. The file does not use it.

## Result and what landed

- **Screen run:** all three candidates recorded above, measured from the
  files; no reject.
- **NOTICE:** `NOTICE.md` at the repo root credits the data file's sources
  and the Blizzard-words limit.
- **`vendor/MANIFEST.json`:** the forever-db dataset is pinned as its own
  clone entry (`polestar-forever-db`, GPL-3.0, producer commit
  `4e1cd841c94d41348635d7c67a7280c8ad9960c5`) with the licence split and
  the `NOTICE.md` credits named, so the pin and the attribution are one
  fact rather than two documents that can drift.
- **Check:** `testing/npc_vendor_licence_screen.py` re-reads the datapackage,
  the EG `meta`, the MANIFEST entries and the repo `LICENSE`, and fails by
  name when any attribution or licence claim drifts. `--self-test` plants
  each drift and asserts the matching rule fires.