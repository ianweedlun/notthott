### Added

- `docs/cookbooks/wdc5-reader.md` — the reader/acceptance recipe for full
  1.60.1.71427 `Creature` (841631), `CreatureDisplayInfo` (1108759) and
  `CreatureModelData` (1365368). Primary reader: `wowdev/DBCD` 2.1.3
  (MIT, commit `d649a5a4…`, source archive sha256
  `3ae6371e…`), with `wow.export` 0.2.20 (MIT, `4474fa46…`) and
  `wow_db2` 0.1.0 (MIT) as cross-checks. The recipe marks itself planned:
  the host-local driver/command is not written, the gate is not wired,
  and the full patched payload/patch layer is still the missing input.
- `docs/cookbooks/README.md` — links the reader recipe and states that the
  build/file/table indexes pin what should be there, not the full rows;
  the 15,133 is downstream of the full `Creature` export.
- `docs/vendor-gap-ledger.md` — adds the 2026-12-19 reader/index search,
  corrects the “hard wall” to “hard wall for wow-cdbc, not WDC5
  generally”, records the reader candidates/licences, and adds the
  index/acceptance pack (census/files/manifest/schema commit; no row
  values).
- `docs/cookbooks/itemsparse-casc-half.md` — points at the reader recipe
  and records that a CASC byte match is not a full-table parse receipt.
- `CONSTITUTION.md` — indexed `docs/decisions/2026-12-18-ci-event-heal-lane.md`
  so the docs audit passes; separate one-line index fix, not recipe content.

No code changes; no fork, no in-tree vendor, no wow-cdbc WDC5 work.
WoWDBDefs definitions are not copied; the CC BY-SA copy decision stays
open.