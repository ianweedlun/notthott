### Added

- **Pre-land gates for the NPC/vendor implementation closed** (prep card
  t_1cd78d93, before the implementation card commits):
  - **Licence screen run and recorded** — `docs/decisions/2026-12-16-npc-vendor-data-licence-screen.md`
    screens the three inputs of `wow-sync/databases/polestar/data/forever/npc-vendors.json`
    (the forever-db dataset, the EG Link snapshot, the repo's own world DB) with
    licences read from the datapackage, the file's `meta`, the clone `LICENSE`
    files and `vendor/MANIFEST.json`. No reject: GPL-3.0-only tables carry into
    the AGPL-3.0 tree, CC BY 4.0 is data with attribution, and the world DB is
    the repo's own build. `NOTICE.md` lands at the repo root with the credits and
    the Blizzard-words limit; `vendor/MANIFEST.json` pins the forever-db data set
    as its own clone entry (`polestar-forever-db`, producer commit
    `4e1cd841c94d41348635d7c67a7280c8ad9960c5`) with the licence split and the
    `NOTICE.md` credits named; `testing/npc_vendor_licence_screen.py` re-reads
    all of it and fails by name when a licence or attribution drifts (6 rules,
    self-test plants each drift).
  - **Schema bump made and backed:** the builder now writes `schema_version = "4"`
    (was `"3"`), because this work adds `r_npc_vendor_price`,
    `r_npc_vendor_bartered`, `r_npc_vendor_cost_item`, `r_npc_absence`, the
    `WorldDb` stamp and the `r_npc_vendor` primary key — the reader's pre-existing
    `"4"` acceptance is now backed by a producer instead of standing alone. The
    reader's version assertion in `data/notthott-data/tests/integration.rs` moved
    to `"4"` with it.
  - **Projection round-trip checked** against the real 16 MB file: every one of
    the 2,731 vendor entries resolves, every one of the 2,113 per-standing price
    rows, 787 barter rows and 226 cost-item rows lands with its values, and
    there are no extras, no missing rows and no invented values; 15,312 NPCs
    carry a named absence where the file records one (2 NPCs have all three
    sections). The Rust reader already exposes the per-standing price list rather
    than a single Honored price, so the projection is consumed whole.

### Changed

- `docs/data-precedence.md` `npc.vendor_cost` now describes the per-standing
  projection (2,113 price rows / 1,951 entries / 789 with a Honored price) instead
  of the old single-`cost_copper` shape.
- `changelog.d/t_bbd088e5-npc-vendor-pages.md` no longer calls the artefact the
  "reduced EG Link vendor cache": it is the raw single-build 1.60.1.71346 snapshot
  (177 / 2,731), and the read model section names schema version 4.

### Reproducibility record (real 16 MB file)

- Two builds from the same inputs: identical sha256
  `2a4bacfc0b21a13e8e34dac019b6c8ff4857f7adad98e750a40fca67445f3cd2`
  (schema 4, `cmp` clean). An earlier schema-3 build pair was also byte-identical
  (`8829dce0464878a1e5267228df9eb8a7502887c146427bd242a3b5b7f81c6a3b`).
- Counts from the build: 15,314 NPCs / 63,784 spawns / 36,838 drops /
  2,731 vendor entries; plus 2,113 price rows, 787 barter rows, 226 cost-item
  rows, 15,312 absence rows.
- Two renders from that schema-4 model: byte-identical (`diff -r` clean),
  72,974 pages — 19,377 item / 32,184 spell / 6,090 quest / 15,314 npc pages,
  72,957 search entries, identical `base_sha256` and `css_sha256`.

Known, recorded: the overlay records no z for 25,155 of the 63,784 spawn points
(39%) — the page must name that absence per row, never print `0`. The 121 current
EG vendors without a Honored price are not absences; they carry their other
standings, and only 15,137 NPCs have no vendor record at all.