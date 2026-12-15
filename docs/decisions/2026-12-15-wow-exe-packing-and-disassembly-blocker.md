# Wow.exe 1.60.1.71427 — fetched, packed, and what that means for the durability tiebreaker

**Date:** 2026-12-15
**Relates to:** `2026-12-15-max-durability-formula-fit.md` (the formula fit and its
"disassembly was not run" note), `2026-12-14-client-oracle-cdn-extraction-ruling.md`.
**Card:** `t_2379a6a7` (disassembly tiebreaker). Follow-up: unpack/dynamic disassembly card.

**Receipt:** `cdn_assembler.py wow-exe` reproduced both rows on 2026-12-15 —
91,862,328 → 104,846,032 and 68,592,082 → 81,810,640, identical sha256 on
repeat runs — with the BLTE on-disk length, the md5 against the content key,
and the decoded length against the manifest `size` each checked before the
PE was written.

## The PE is real, and both variants are packed

The 71427 install manifest (`data/importer/client-oracle/files-71427.json`,
`install.entries`) lists two `Wow.exe` loose files with the same tag set
(Windows, x86_64, enUS, US/EU/CN/KR/TW, all locales). Both were fetched, BLTE-decoded,
and MD5-verified against their content keys. The client data CASC tree was not needed
for this question.

| variant | content key (MD5 of decoded PE) | BLTE on-disk | decoded PE | sha256 (decoded) | encoded CDN key |
|---|---|---|---|---|---|
| large | `3964b642e6a90d58f183523c42c96a5b` | 91,862,328 | 104,846,032 | `c30e1b3dbf991e37cc6e0d6482e52416f0c0620ba3f40bfbae74cae3786da795` | `d777ed975c6c6aedc45ab4d1ff197324` |
| small | `bf5307edbee7eaed4bed8f68fc0f11ee` | 68,592,082 | 81,810,640 | `29f3c0aacbafc8e7d80d22776c59b21b46fb843cf17f84d7f563c613ad70e351` | `d645232d2edcc9df2b2aa189a32bce41` |

Fetch path (no launcher, no auth): resolve the install content key through the encoding
manifest (`encoding-ekey.bin`, 141,285,466 bytes, BLTE-decoded) to its 16-byte encoded
key, then `GET /tpr/wow/data/<aa>/<bb>/<encoded>` with range requests, then BLTE-decode
and verify `md5(decoded) == content_key`. Both fetches are reproducible and hash-pinned.

The large PE is PE32+ x86-64, 7 sections, image base `0x140000000`, entry point RVA
`0xb18b0` (VA `0x1400b18b0`), `SizeOfImage 0x8a29000`. It is not UPX (no UPX0/UPX1
sections; the "UPX" byte hits are incidental). No Themida/Enigma/VMProtect/Denuvo/
WinLicense/StarForce/SafeDisc strings. That does not clear it: see below.

## Why static disassembly cannot see the durability logic

`.text` is encrypted/compressed at rest:

- large: `.text` 71,355,820 bytes, entropy **8.000** in every 1 MiB chunk (mean 7.992);
- small: `.text` 62,804,940 bytes, entropy **7.9976**.
- The import table contains **only `USER32.dll`** — a normal game client imports
  kernel32/ntdll/advapi/etc.; a single-import table plus 100% code entropy is the
  signature of a protector/loader that resolves the real imports at runtime.
- The entry point is an obfuscated stub: valid prologue, then an FNV-1a-style hash loop,
  a linked-list walk, an `int $0x29`, and interleaved garbage — anti-debug/VM style, not
  a normal CRT entry.
- The `.data` script-API table is clear at rest: it pairs name pointers (e.g.
  `GetInventoryItemDurability` at VA `0x14572ab40`) with pointers into `.text`
  (e.g. `0x142ebeb60`), but the bytes at those `.text` addresses are encrypted
  (`hlt`/`int3`/garbage). So the table tells us the API exists, not what it does.

Consequence: `objdump`/`rizin`/Ghidra on the file as shipped see an encrypted `.text`.
The 25/17/5 constants and the `Cquality`/`Ctype`/`Cwtype` logic are not recoverable by
static disassembly of this build without unpacking first. The tiebreaker is **blocked by
packing**, not by a missing fetch.

## Fallback conclusion (clearly labelled as not binary-confirmed)

The static branch was the tiebreaker. It is not executable on the packed bytes, so the
answer rests on the schema/data/live evidence already gathered, and it should be read
with that caveat:

- **No MaxDurability column in any of the 1,161 client tables.** `Item`/`ItemSparse`
  carry the formula inputs (class, subclass, `InventoryType`, `ItemLevel`,
  `OverallQualityID`) but not the cap, and no per-item overrides.
- **The UI only reads the value.** `GetInventoryItemDurability(slot)` and
  `C_Container.GetContainerItemDurability(container, slot)` return current+max; the
  durability frame renders those. The exe's script-API table confirms those APIs exist.
- **The server extract has per-item values that the type×quality formula cannot produce.**
  8,163 durable rows; the fitted model (base by class/slot/material/quality + level
  ramps) matches 98.4% within 5 (MAE 0.719); the remaining 61 rows (1.6%) are mostly
  low-ilvl/no-base-key and per-item overrides (e.g. epic 2H/shield −5). A client that
  only computed type×quality would not know those overrides.
- **Independent live-play cross-check:** 433 items, 97.9% within 5 (MAE 1.128).

So the practical answer for the read model is: the authoritative max durability is
**server-authored** (`item_template.MaxDurability` plus per-item overrides); the client
either receives it or receives overrides and uses a local derivation as a fallback.
The client tables do not contain the cap, and the exceptions are server-side values the
client cannot derive from type×quality alone. What the static tiebreaker would still
distinguish is "pure receive" vs "compute base + consume server overrides"; that
distinction is not resolved by this card because the PE is packed.

## Next step to close the tiebreaker

1. **Unpack the PE and disassemble.** Run the packaged exe under wine (it starts; a
   prefix is at `scratch/wow-71427/wp`), attach a debugger as the parent process
   (`gdb`/`winedbg`; ptrace_scope=1 requires the parent), break after the entry stub
   decrypts `.text`, dump `0x140001000`–`0x14440e000`, check entropy, then disassemble
   with rizin/Ghidra. Alternatively emulate the entry stub (Unicorn) to materialize
   `.text` offline. Then: grep for 25/17/5 and the quality/type tables, cross-reference
   `GetInventoryItemDurability` / `C_Container.GetContainerItemDurability`, and read the
   computation or the field load.
2. **Or dynamic attestation.** Under wine, log `GetInventoryItemDurability` results for
   a fixed set of items and compare with the server extract and the fitted model; a
   per-item override that changes without a client formula change proves receive.
3. Keep the PE gitignored (`wow-client/`, `*.exe` per the repo's data split); commit only
   this receipt/pin and the analysis record.

## Files

- PEs (local, gitignored): `scratch/wow-71427/Wow.exe` (large), `Wow-small.exe` (small),
  plus their `.blte` blobs.
- This note is the analysis record; the repo commits pins/records, never the PE.

## Packaging fix (2026-12-15, same PR, follow-up)

The `wow-exe` target was not self-contained: `fetch_wow_exe` called `load_raw`,
which read the gitignored `wowdbdefs` manifest that only `store`/`tables`
consume, so a clean checkout died with an uncaught `FileNotFoundError` before
any fetch. Fix: `load_raw(need_defs=False)` for `wow-exe`; a missing defs
manifest for `store`/`tables` is now a named refusal (exit 2), checked before
any network work. The default output carries the variant
(`Wow-big.exe` / `Wow-small.exe`, or `Wow.exe` for a single match), and pins
are checked against `manifest_sha256`, so a manifest swap with identical entry
fields cannot slip through. Both PEs and both pins are unchanged (same
sha256/sizes/content keys); the clean-worktree gate is re-run by a separate
verification card.
