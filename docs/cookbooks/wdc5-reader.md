# WDC5 DB2 reader + full-table index/acceptance

**Status:** planned. The reader routes are identified and pinned below; the
driver/command is not yet written, the gate is not wired, and no full
1.60.1.71427 table has been read through this recipe. The input is still
the full patched WDC5/CASC layer or a full patched `.wdc`; this recipe does
not supply it.

Ruling: [`2026-12-16-cookbooks-over-vendoring.md`](../decisions/2026-12-16-cookbooks-over-vendoring.md) R1–R4.
Format and index: [`README.md`](README.md).

**Step:** read the full WDC5 tables for fdids **841631** (`Creature`),
**1108759** (`CreatureDisplayInfo`) and **1365368** (`CreatureModelData`)
from build **1.60.1.71427**, and emit a row-level receipt that can be checked
against the census and the full-table counts. This recipe is a reader and an
acceptance step. It is not a payload source: a CASC byte extract or a
`.wdc` stub/residue is not a full table, and zero-filled chunks are a
parity policy, not correctness.

## Upstream

- **Primary reader:** `wowdev/DBCD` (C#, MIT) — <https://github.com/wowdev/DBCD>.
  2.1.3 reads `WDBC`, `WDB2`–`WDB6` and `WDC1`–`WDC5` (`.db2`) and applies
  hotfixes; it needs WoWDBDefs definitions to load table structures. The
  tool is cloned at a pinned commit and driven by a host-local C# driver
  outside this tree. Its code never lands here, so no `MANIFEST.json`/NOTICE
  entry for the tool (R2); credit: "wowdev/DBCD, MIT."
- **Cross-check reader:** `Kruithne/wow.export` (MIT) — <https://github.com/Kruithne/wow.export>.
  0.2.20 added Forever/WDC5 support; it is an export toolkit, not just a
  parser. Verify that it accepts the exact `.wdc`/CASC input before relying
  on it; a GUI/portable app is not automatically a batch driver.
- **Cross-check query:** DuckDB community extension `wow_db2` (MIT) —
  <https://duckdb.org/community_extensions/extensions/wow_db2.html>.
  0.1.0 reads WDC5 with WoWDBDefs definitions; use it for query/schema
  checks, not as the export receipt unless it can emit the full rows.
- **Prior-art extractor:** `wowsims/mop` `tools/db2tool` (MIT) — uses
  `tact` + `wdc` + `dbd` and writes a SQLite DB; useful as a third-party
  extractor cross-check, not as the project's pinned tool.
- **Not selected:** `wowmodelviewer` DB2Reader (GPL-3.0 plus non-commercial
  use); `wow-cdbc` (warcraft-rs MIT/Apache, but it rejects this build's WDC5
  verbatim); `wdb_parse.py` (runtime `Cache/WDB` parser, not the DBC parser).

## Pin

- **Primary tool pin:** `wowdev/DBCD` 2.1.3, commit
  `d649a5a460b99a9b034a15c1d471683a3d6244d7` — <https://github.com/wowdev/DBCD/commit/d649a5a460b99a9b034a15c1d471683a3d6244d7>
- **R1 source archive:** GitHub tag archive
  `https://github.com/wowdev/DBCD/archive/refs/tags/2.1.3.tar.gz`
  → sha256 `3ae6371ef3f3c973b7066eecc722b0fb3bfb9fb32bc33710a5bba2ab97e84bf5`
  (downloaded 2026-12-19). The archive recipe is part of the pin; a
  different recipe is a different archive and must be re-hashed before use.
- **Cross-check pin:** `Kruithne/wow.export` 0.2.20, commit
  `4474fa460eb9b1b6130994a42a232ecd6af64681` — <https://github.com/Kruithne/wow.export/commit/4474fa460eb9b1b6130994a42a232ecd6af64681>
- **Definitions pin (external, not copied):** WoWDBDefs commit
  `3408a807c8e0f7256f3cfbdd5de6b4826efe2369` (the census
  `defs_commit`). The definitions are CC BY-SA 4.0 and the owner has an open
  decision on whether share-alike reaches derived data. Do not copy the
  `.dbd` files into this tree; load them externally or use a tool that
  ships/loads definitions under a compatible licence. Record the decision
  in the receipt.
- **Reference producer:** polestar/forge-gamedata @
  `07a8b86bafd0228eccc40b2df7a8fd85062d4adc` (GPL-3.0-or-later), subprocess
  only, used to produce expected bytes for a cross-check. No code is linked,
  copied, or vendored.

## Patches

**none** in this recipe. If DBCD or a driver needs a fix, it is a patch
series with each file's sha256, applied at fetch time, and the receipt
names every hash; a receipt built from a patched tool must not say
"upstream" (R3). The host-local driver is project glue, not the tool; its
sha256 belongs in the receipt.

## Lane

`run` — DBCD is cloned at the pinned commit on the host and driven by a
host-local C# driver. The tool's code never lands in this tree; no
`vendor/` addition and no licence register row for a run-lane tool.

## Runtime

- .NET SDK for DBCD and the host-local driver; optional for contributors
  who do not run the step. The read model does not invoke the tool at
  request time.
- `wow.export`/DuckDB/`wowsims/mop` cross-check runtimes only if those
  routes are used; each is optional and must record its version.
- Build-time / offline only. No runtime dependency in the read model.
- The full client build / CASC store or full patched `.wdc` is input-only.

## Inputs

Data pins, distinct from tool pins:

- Client build **1.60.1.71427** (wowf), build key
  `8ef148828ac83e009f604e5db1c4eddb`; census
  `data/importer/client-oracle/census-1.60.1.71427.json` (1,161 tables;
  fids 841631, 1108759, 1365368).
- File index `data/importer/client-oracle/files-71427.json` (1,250,209
  fdids; 917 root blocks; 2,201,969 distinct content keys). It is a
  build/file index, not a row index.
- Local 35-table extraction index
  `data/importer/client-oracle/manifest.json` (35 tables; `Creature`
  179 rows/11,359 B; TACT notes). It is not the full export.
- Schema/definitions pin `3408a807c8e0f7256f3cfbdd5de6b4826efe2369`,
  loaded externally; no copy into the tree.
- Input: full patched WDC5 for the three fids, or a full CASC store with
  the patch/vfs layer resolved through `base → patch → vfs`; include TACT
  keys/decrypted files if encrypted. A root stub, base stub, 179-row
  subset, or zero-filled residue is not acceptable.
- Full-table counts are **841,631** (`Creature`),
  **1,108,759** (`CreatureDisplayInfo`) and **1,365,368**
  (`CreatureModelData`), per the prior 71427 measurements. They are
  acceptance targets, not claims the index can prove.
- Downstream: `r_npcs` 15,314 ids / 15,310 unique; 175 in the overlay,
  15,133 no-row against the 179-row subset, and 61544/121295/130357/262224
  as the four non-overlay artifacts. The 15,133 is a derived lookup bucket;
  it is not a fourth missing-data bucket and must not be counted as one.

## Command

Planned; the host-local `dbc-read` driver is not yet written. The driver
contract is: read one WDC5/WDC1–WDC5 container (or a CASC-resolved full
slot) with the pinned DBCD build, load the external WoWDBDefs definitions
for build 71427, emit one CSV per table plus `source.json`, and refuse by
name on: wrong build, unsupported magic, missing/partial section, missing
TACT key for an encrypted chunk, row-count mismatch, schema mismatch, or a
full-count mismatch. The exact command must be pinned with the driver
sha256 before this cookbook leaves "planned"; do not invent a command here.

```text
# contract only — not a working recipe yet
dbc-read --wdc5 <full-patched-file> --build 71427 \
  --defs <external-WoWDBDefs> --out <dir>
```

A cross-check may use `wow.export` 0.2.20 or `wow_db2` 0.1.0 after their
own version/usage smoke tests; their commands are not pinned here.

## Receipt

`wdc5-reader-receipt.json`, with at least:

- tool / pin / archive sha256 / patch hashes; driver sha256; parser version;
- data pin: build, build key, schema/definitions commit and licence decision;
- per fid: input sha256/bytes, layer (base/patch/vfs), full row count,
  output sha256/bytes, table name, schema hash, TACT/zero-filled chunk
  counts and key names, locale rule, refusal reason;
- full-count check: 841,631 / 1,108,759 / 1,365,368; no 179-row
  substitution; no silent zero-fill;
- downstream: `r_npcs` ids classified only after the full `Creature`
  export; the 15,133 is a derived lookup count, not a payload count.

## Gate

Fail-closed. Any mismatch, missing field, stub/residue, zero-filled chunk
with an unreadable key, full-count mismatch, or schema mismatch exits 1 and
names the field.

1. Input is full and patched: the three fids resolve through
   `base → patch → vfs` to the full WDC5, not a root/base stub; no 179-row
   subset; no zero-filled blind chunk.
2. DBCD/reader version and definitions pin match; the schema commit is
   `3408a807…`; licence decision recorded.
3. Per-table full counts equal 841,631 / 1,108,759 / 1,365,368; output
   sha256/bytes recorded; `source.json` carries them.
4. Cross-check the full bytes/rows against the reference producer or a
   second reader; mismatch exits 1. A CASC byte match alone is not a
   full-table parse receipt.
5. TACT/zero-fill: every encrypted chunk has a readable key or refuses;
   zero-fill is recorded as parity, not correctness; no blind fill.
6. Downstream: the 15,133 join runs only after the full `Creature` export;
   each id classifies present/absent/non-creature/encrypted/stub; page
   wording only for rows the export supports.

## Risks

1. **DBCD needs WoWDBDefs; the definitions are CC BY-SA 4.0.** The owner
   has an open decision on share-alike. Do not copy `.dbd` files into the
   tree. If the decision is unresolved, use a MIT route that ships/loads
   compatible definitions or a driver that loads external definitions
   without copying; record which.
2. **`wow.export`/DBCD may not accept a bare `.wdc` directly.** Verify the
   container path before claiming a parser route; if it refuses, that is a
   parser/container gap, not evidence the data is absent.
3. **A `.wdc` may be a stub/residue.** The reader must refuse it; a
   readable WDC5 with 179 rows is not the full 841,631-row table.
4. **Zero-filled TACT chunks may carry data for uncross-checked tables.**
   Zero-fill is forge/parity policy, not correctness; the gate must name
   chunks and refuse unreadable keys.
5. **No public `.wdc` keyed to the three fids was found** in the repo,
   `/tmp`, `/home/ian/.hermes`, or web search; `wow.tools` listfile CSV
   404s and `archive.wow.tools` is an unverified hobby archive. The only
   plausible supply remains the owned full install/full patched layer or
   full patched `.wdc`/CASC.
6. **The 15,133 is downstream.** Do not turn the missing full `Creature`
   export into a separate payload bucket or count it as missing client
   rows; it resolves only after the parent export.

## Non-goals

- No fork, in-tree vendor, or `vendor/` addition for DBCD/`wow.export`/
  `wow_db2`/`wowsims/mop`; they are run-lane tools.
- No copy of WoWDBDefs definitions into this tree; the licence decision is
  open.
- No wow-cdbc WDC5 work; it rejects this build verbatim.
- No full payload supply, no patch-layer implementation, and no Wowhead
  ingestion in this recipe.
- No extractor implementation and no code changes in this card.

## Acceptance checklist

- [ ] DBCD 2.1.3 commit `d649a5a4…` and tarball sha
      `3ae6371e…` re-derive with the exact archive recipe; mismatch blocks.
- [ ] .NET/DBCD build and a single-fid smoke test pass; driver sha256 and
      parser version recorded; no in-tree vendor.
- [ ] Full patched input resolves for 841631/1108759/1365368; stubs,
      residues, 179-row subsets, and unreadable TACT chunks refuse by name.
- [ ] Definitions commit `3408a807…`; licence decision recorded; no copied
      `.dbd` files in the tree.
- [ ] Full counts 841,631 / 1,108,759 / 1,365,368 with sha256/bytes in the
      receipt and `source.json`; schema match; no silent zero-fill.
- [ ] Cross-check against forge or a second reader; mismatch exits 1.
- [ ] TACT/zero-fill policy: readable key required or refuse; parity is
      not correctness; chunk counts/key names recorded.
- [ ] Downstream 15,133 only after full `Creature` export; classifications
      recorded; no separate missing-data bucket; page wording only for
      supported rows.
- [ ] CI runs a fixture/interface self-test only; no real 1.60 build; no
      runtime dependency in the read model.
- [ ] Non-goals hold: no fork/vendor, no WoWDBDefs copy, no wow-cdbc WDC5
      work, no payload supply, no Wowhead ingestion.