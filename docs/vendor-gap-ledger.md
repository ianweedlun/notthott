# Vendor gap ledger

Per-vendored-tool gap assessment against the on-disk build 1.60.1.71427
(`wowf`). Each section names what a tool covers, what it
does not, and what stands between the current state and a clean owned
extractor. Evidence is from three checks:

- **cascette-rs + wow-cdbc cross-check** (`t_c247efd1`, verdict B):
  byte-identical ItemSparse.db2 extraction (sha256
  `42ccd049d01c4f4fdbd245355b463be801a18b72f34d02b111ca0719a4d2fca7`),
  WDC5 rejection by wow-cdbc. Evidence: `verdict-t_c247efd1.md`,
  `cascette-itemsparse-receipt.json`, `probe2.rs` (all attached to
  the spike card).
- **forge-gamedata / wdb coverage check** (`t_6992bf1f`, discovery):
  layouts fully covered, four named gate gaps, no wdb swap.
- **WDC5 reader/index search** (2026-12-19): no local or public `.wdc`
  keyed to 841631/1108759/1365368 was found; `wow.tools` listfile CSV
  404s; `archive.wow.tools` is an unverified hobby archive. Reader routes
  are pinned in `docs/cookbooks/wdc5-reader.md`; the full patched payload
  is still the missing input.

## forge-gamedata / wdb

From t_6992bf1f; scope note: CASC/CDN crates (cascette, wow-cdbc) do
not touch `Cache/WDB` — wdb findings stay in their own section.

Status: **layouts fully covered** (zero value diffs on all shared keys
across all three wdb layouts).

Gaps (all named refusals in `wdb_parse.py`):

| Gap | Detail |
|---|---|
| build check | `wdb_parse.py` refuses on `build-mismatch`; the Rust port lacks this guard |
| zero-length record refusal | Python parser exits 1 on mid-file empty records; Rust must match |
| trailing-bytes refusal | Extra bytes after the last record are a named refusal, not silently ignored |
| per-record refusals + exit 1 | Each decode failure names itself and exits 1; the port must not silently skip |

Output-shape deltas: `Unk114` as array vs scalars, counts only in Rust,
`f32` as string vs number.

**No wdb swap.** `wdb_parse.py` stays the active parser until a real
71427 flush passes the oracle cross-check. Any future Rust port is
~80 lines of gate glue, not a rewrite of the parser.

## cascette-rs

Pinned: [cascette-rs @ `2d1294b9d8eba0c0d0ffc6387f0777f36ecae671`][cascette-pin]
(from `wowemulation-dev/cascette-rs`).

Status: **usable for the CASC half** — extracts ItemSparse.db2
byte-identical to forge's output (sha256 `42ccd049…`, `cmp` clean),
and forge re-emits the pinned `ItemSparse.csv` from those bytes
byte-for-byte (19,377 rows, 19,379 lines). Evidence chain closed
end-to-end: cascette bytes → forge parser → pinned CSV.

Named glue pieces:

| Gap | Detail | Lines |
|---|---|---|
| G1 — `.build.info` parse | cascette's BPSV parser rejects `Active!32:0` (only STRING/HEX/DEC); hand-parse the pipe-delimited file | ~15 |
| G2 — raw slot read | no public pre-BLTE raw read or ekey→archive lookup; read the local v7 `.idx` directly (9-byte keys, 30 offset bits — same layout `cdn_assembler.py` parses) | ~20 |
| G3 — TACT zero-fill | `decompress_with_keys` hard-fails on encrypted chunks; zero-fill `'E'` chunks to logical size and record key names. This is **forge-gamedata's own documented policy** (`blte.rs`: "Encrypted chunks need a TACT key this crate does not have: their bytes come back as zeros") — replicated, not invented. 31 of 439 chunks, 15 key names matching the oracle receipt | — |
| G4 — locale selection | 10 root copies for ItemSparse; pick the first encoding-resident ekey or define a locale preference (forge prefers enUS) | — |

Not a gap: BLTE zlib decode, root parsing, encoding parsing, and
BuildConfig parsing all worked first-try at scale (141 MB encoding,
50 MB root, 2.4 M file root).

**Verdict:** CASC extraction is ~60 lines of glue on cascette. The CASC
half is closed for ItemSparse; the remaining blocker for full tables is
the WDC5 reader plus the full patched payload/layer. Reader routes are
pinned in `docs/cookbooks/wdc5-reader.md`; `wow-cdbc` is blocked, but
`wow.export`, `wowdev/DBCD`, `wow_db2` and `wowsims/mop` are candidates.

## wow-cdbc

Pinned: [warcraft-rs @ `8b73333eae1d5ec568ea9d6d5c20e4c1edfc3588`][warcraft-rs-pin]
(from `wowemulation-dev/warcraft-rs`).

Status: **blocked for this build.** The crate is a WDBC/WDB2/WDB5
parser; build 71427's DB2 files are WDC5. Verbatim rejection:

> Invalid DBC header: Unknown DBC version: "WDC5"

`forge-gamedata/src/db2.rs` supports WDC5; wow-cdbc does not. This is
a hard wall for this crate, not for WDC5 parsing generally.

Paths forward:

1. **WDC3/4/5-capable crate** — a new or upgraded Rust DB2 parser.
   If built into warcraft-rs (MIT/Apache dual), licence-clean.
2. **Forge as CLI subprocess** — polestar is GPL-3.0; subprocess
   use is fine, copying code into `data/` (MIT) is an owner licence
   decision.
3. **wowdev/DBCD 2.1.3** (MIT, commit `d649a5a4…`) — reads WDC1–WDC5
   and needs external WoWDBDefs; run lane, .NET, driver still to be
   written. See `docs/cookbooks/wdc5-reader.md`.
4. **Kruithne/wow.export 0.2.20** (MIT, commit `4474fa46…`) —
   WDC5/Forever export toolkit; verify it accepts the exact `.wdc`/CASC
   input and can emit full rows.
5. **DuckDB `wow_db2` 0.1.0** (MIT) and **wowsims/mop `db2tool`** (MIT)
   — query/prior-art extractors; not the primary receipt unless their
   full-row emission is verified.

Column fidelity, locale-masked fields, and section handling were not
reached — moot until a reader accepts the magic. The remaining blocker
is the full patched payload/patch layer/TACT keys; a reader that cannot
open the supplied container is a parser/container gap, not proof the
data is absent.

## Index/acceptance pack

The index pack is useful for acceptance, not as a payload:

| Artifact | What it pins | What it does not |
|---|---|---|
| `census-1.60.1.71427.json` | 1,161 tables; fids 841631/1108759/1365368; defs/forge commits | row counts/values |
| `files-71427.json` | 1,250,209 fdids; 917 root blocks; 2,201,969 content keys; per-fid sizes | row contents; 10/10 small index holes elsewhere |
| `manifest.json` | 35-table extraction index; `Creature` 179 rows/11,359 B; TACT notes | full tables |
| WoWDBDefs `3408a807…` | external schema/definitions for the three tables | row values; CC BY-SA copy decision open |
| patch indexes | defining layer/entries; 1,231,036 keys scanned, 0 fid hits | row contents |

The full counts are 841,631 / 1,108,759 / 1,365,368 per prior
measurement. The 15,133 is a downstream lookup bucket from the 179-row
subset (15,314 `r_npcs` ids / 15,310 unique; 175 overlay + 4 non-overlay
artifacts), not a fourth missing-data bucket. The reader recipe is the
acceptance step; it refuses stubs/residues/zero-fill and does not accept
the index pack as full data.

## Licence column

| Component | Licence | Impact |
|---|---|---|
| polestar (forge) | GPL-3.0 | CLI subprocess: fine. Code-copy into `data/` (MIT): owner decision |
| warcraft-rs / cascette-rs | MIT / Apache-2.0 dual | Clean |
| wowdev/DBCD 2.1.3 | MIT | Run-lane reader; needs external WoWDBDefs (CC BY-SA 4.0, copy decision open) |
| Kruithne/wow.export 0.2.20 | MIT | Run-lane export/parser candidate; verify full-row emission |
| DuckDB wow_db2 0.1.0 | MIT | Run-lane query candidate; not an export receipt by itself |
| wowsims/mop db2tool | MIT | Run-lane prior-art extractor; not the primary receipt without verification |
| wowmodelviewer DB2Reader | GPL-3.0 + non-commercial | Not selected; non-commercial restriction |
| wow-cdbc / warcraft-rs | MIT / Apache-2.0 dual | Crate blocked on WDC5; not a parser route for this build |

`data/`'s Cargo workspace declares MIT; repo `LICENSE` is AGPL-3.0.

## Evidence trail

All evidence is in the parent card's attachments (`t_c247efd1`); this
section references, does not copy.

- Verdict: `verdict-t_c247efd1.md`
- Extraction receipt: `cascette-itemsparse-receipt.json`
  — 6,939,026 bytes decoded, sha256 `42ccd049…`, 15 TACT key names
  matching the oracle receipt
- Probe source: `probe2.rs` — full end-to-end pipeline driving
  cascette on the lab store
- Pinned clones: [cascette-rs @ `2d1294b9`][cascette-pin],
  [warcraft-rs @ `8b73333e`][warcraft-rs-pin]
- Reader/index search (2026-12-19): no `.wdc` keyed to the three fids in
  the repo, `/tmp`, `/home/ian/.hermes`, or web search; `wow.tools`
  listfile CSV 404s; `archive.wow.tools` unverified. Reader pins:
  [wowdev/DBCD 2.1.3][dbcd-pin],
  [wow.export 0.2.20][wowexport-pin],
  [wow_db2 0.1.0][wowdb2-pin].

[cascette-pin]: https://github.com/wowemulation-dev/cascette-rs/commit/2d1294b9d8eba0c0d0ffc6387f0777f36ecae671
[warcraft-rs-pin]: https://github.com/wowemulation-dev/warcraft-rs/commit/8b73333eae1d5ec568ea9d6d5c20e4c1edfc3588
[dbcd-pin]: https://github.com/wowdev/DBCD/commit/d649a5a460b99a9b034a15c1d471683a3d6244d7
[wowexport-pin]: https://github.com/Kruithne/wow.export/commit/4474fa460eb9b1b6130994a42a232ecd6af64681
[wowdb2-pin]: https://duckdb.org/community_extensions/extensions/wow_db2.html
