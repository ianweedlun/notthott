# Prior art: reach for it, screen it lightly

**Date:** 2026-12-18 (supersedes the 2026-12-16 five-rule screen recorded in
this same file)
**Ruling by:** the owner (Ian), in conversation this date:
*"My goal was to stop wheel reinvention, reach for vendoring and forking
when its helpful. Not to handcuff us."*
**Status:** recorded owner decision. Extends the vendoring doctrine in
`CONSTITUTION.md` ("never build what exists").

## What survived the 2026-12-18 slimming

Two rules. Everything else from the 2026-12-16 screen (mandatory candidate
tables for every build, register rows for ordinary Cargo dependencies, the
clean-room prose) is retired — ceremony that taxed the thing it was meant
to encourage.

**1. Search before build.** Before writing new code, look for existing art.
Name what you found (or "none found") in the PR body. One line. Vendoring,
forking, and pinning an upstream crate are the preferred outcomes, not the
exception.

**2. Licence check for third-party artefacts that land in the tree.** When
a new file lands under `vendor/`, or third-party data is ingested, read the
upstream `LICENSE` (not the README) and record one row in the register
below, in the same PR. Permissive (MIT, BSD, ISC, Apache-2.0) and
GPL-family carry in the AGPL tree (rulings
`2026-12-14-ask-engine-vendoring-ruling.md`,
`2026-12-14-client-oracle-cdn-extraction-ruling.md`); CC BY is data-only
with attribution. **CC BY-SA stays blocked pending an owner decision** —
share-alike may reach derived data. Upstream tools we run stay in the
cookbook lane (`2026-12-16-cookbooks-over-vendoring.md`), unchanged.

A new Cargo dependency is **not** a gate event. Adding `serde` does not
require a row; adding `vendor/hassil` does. The premise check enforces
exactly this split (`testing/premise_check.py`, self-tested, plants both
directions).

## Open question preserved from the 2026-12-16 screen

**WoWDBDefs is CC BY-SA 4.0** (`vendor/MANIFEST.json`, clone entry). Its
definitions feed the DB2 path. Before any copy into the tree, the owner
decides whether share-alike reaches our derived data.

## Candidate register (consulted; new rows only for `vendor/` additions and third-party data ingestion)

Rows recorded under the 2026-12-16 screen, kept as receipts.

| candidate | licence | verdict |
|---|---|---|
| warcraft-rs `wow-m2` (crate 0.7.0, commit `8b73333`) | MIT OR Apache-2.0 | adopt, MD20 path — the MD21 chunk parser is an upstream stub (`parse_chunked` :2478 calls `parse_md21_simple` :2528; `_parse_md21_chunk` :3044 is the TODO); a fork needs a dedicated chunk parser, not a one-line fix (probed: legacy parse of `1000764.m2`, 27,727,360-byte payload, fails reading to offset 94,836,224); `M2TextureType` is lossy for character components (maps 6→Environment, 7→Hair, drops 19), so `data/m2-geometry` reads the raw 16-byte texture record and scans TXID instead; the crate does no render batch/shader selection, which stays a port |
| `rayon` 1.12.0 (git `c9ced185`; transitives `rayon-core` 1.13.0, `crossbeam-deque` 0.8.8, `crossbeam-epoch` 0.9.21, `crossbeam-utils` 0.8.23, `either` 1.19.0) | MIT OR Apache-2.0 | adopt — `par_iter().map_init()` for the item/spell/quest render loops, one ReadModel connection per worker |
| wowdev/DBCD (C#, WDC5 reader) | MIT | prior art for the DB2 reader — reference |
| forge-gamedata | GPL-3.0-or-later | linkable in the AGPL tree; its licence exceptions (guide packs, skin addons) do not cover its own code |

The full 2026-12-16 screen text (the R1 candidate-table template, the R2
licence table, the clean-room rule, the named reject reasons, the M2 fork
assessment in full) is history: consult it at the predecessor snapshot of
this file in git (`git log -- docs/decisions/2026-12-16-prior-art-licence-screen.md`).
The operative rules above replaced it.
