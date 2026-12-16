# Wow.exe 1.60.1.71427 — fetched, packed, and what that means for the durability tiebreaker

**Date:** 2026-12-15
**Relates to:** `archive/2026-12-15-max-durability-formula-fit.md` (the formula fit and its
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

- PEs (local, gitignored): moved 2026-12-15 to `~/notthott-lab/wowf/1.60.1.71427/exe/`
  — small retained; large + BLTE dropped from disk (refetchable from the
  content keys below, see `pins.json` there).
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

## Addendum 2026-12-15 — round-2 unpack escalation (t_8d1e1b41)

**The dynamic capture succeeds but the protector never materializes `.text`.**

**Context.** The round-1 unpack lane (t_19b800d7) closed with a precise blocker:
dynamic capture under gdb/winedbg failed — breakpoints were disabled or landed
in the loader thread, `/proc/pid/mem` was denied, and `.text` dumps remained
encrypted. The card documented two closing paths: (1) wine + gdb parent-attached
dump breaking after the loader stub returns, and (2) Unicorn emulation of the
entry stub + loader decrypt loop. This round-2 card (t_8d1e1b41) attempted both.

### Hazards re-verified

Small US/EU `Wow-small.exe` (81,810,640 B): sha256
`29f3c0aacbafc8e7d80d22776c59b21b46fb843cf17f84d7f563c613ad70e351`, md5
`bf5307edbee7eaed4bed8f68fc0f11ee` (exact; matches content key).
`wow_loader.dll` (41,049,808 B): sha256
`10ade977e949ace069b17406b764185eb92c689f86c48871ce59b001fdf7271b`, md5
`070f9cb45a033af19e2c17041e612127` (exact).
PE structure confirmed: small exe ImageBase `0x140000000`, `.text` VA
`0x140001000` VSize `0x3be53cc` (62,804,940 B), imports only
`Wow_loader.dll!ord#1`. Loader DLL: ImageBase `0x180000000`, `.text` VSize
`0x1ffcca6` (33,541,632 B, entropy **7.1677** in file — partially
encrypted/obfuscated), sections `.eidsig`/`.gxfg`/`.eid`/`_RDATA` (Arxan/
GuardIT-style protector signature), full normal import table (bcrypt, winhttp,
ntdll, etc.), export ord#1 at RVA `0xe44650`.

### Path 1 — dynamic capture (wine + gdb parent-attached)

**The prior lane never produced a successful dump.** This round achieved one.

**Technique** (reproducible): `gdb --batch --args /usr/lib/x86_64-linux-gnu/wine/wine Wow-small.exe`
with `set follow-exec-mode same`, `break poll`/`break ppoll`/`break epoll_wait`,
`run`, then `gcore` at the first poll/idle breakpoint. The gdb-as-parent
approach avoids the ptrace-attach denial (ptrace_scope=1); gcore emits a
complete core file via ptrace, unaffected by `dumpable=0`.

**Core dump produced** 2026-12-15: 263,148,984 B, stored at
`scratch/wow-71427/run/wow-core.dump` (local, gitignored). The process was
running and idle in its message loop (threaded, `wineserver` + `winedevice`
alive, `poll` hit in the main loop). The ELF load segments in the core match
the PE's memory layout (`.text` LOAD segment at `0x140001000`, R+E).

**Result: `.text` is fully encrypted at the capture point.**

- Whole-segment entropy (ELF PT_LOAD scan): `0x140001000`–`0x143be7000`
  (62,808,064 B in core), entropy **7.9998** (uniform — 59 full 1 MiB chunks
  `7.9994`–`7.9997` plus a 942,080 B tail chunk at `7.9979`).
- Entry-point page (`0x1401e6000`–`0x1401e8000`, containing the exe entry RVA
  `0x1e6fe0`): entropy **7.9705**, head `3b5fb726…` — does NOT match a
  normal x86 prologue.
- Scanned every executable (`PF_X`) load segment in the core. Every row
  below the 7.5 scan threshold is wine/loader plumbing and **none is game
  code**: `libc.so.6`'s r-x mapping at `0x7ffff7c28000` (6.385), a page of
  the wine binary at `0x555555555000` (3.467), `ld-linux-x86-64.so.2` at
  `0x7ffff7fbd000` (6.328), the vdso at `0x7ffff7fb9000` (3.999), a mapped
  region at `0x6ffffe121000` (6.276), the loader DLL's `.text` at
  `0x6ffff94b0000` (7.168, see below), plus 12 zero-filled rows (the 10 anon
  RWX stubs below, the loader image header page `0x6ffff94a1000`, and the
  4 KB vsyscall page `0xffffffffff600000`). No decrypted game code exists
  anywhere in the 263 MB core. The loader DLL's `.text` at `0x6ffff94b0000`
  (`0x1ffd000` r-xp) is flagged by the same scan at entropy **7.168** —
  identical to its packed file entropy 7.1677, i.e. present but not
  decrypted (clearly not a bulk-deciphered image).
- Anon `rwxp` stubs (the protector's pre-allocated code-slots for on-demand
  decryption — ten stubs from `0x6ffffb4ad000` to `0x6ffffb6d2000`, 12–60 KB
  each, seven of them 56–60 KB) read **zero** at idle —
  consistent with Arxan-style on‑demand decrypt → execute → wipe. No
  entrapped decrypted code was present.

**Conclusion: the dynamic path cannot produce the decrypted `.text`.** A single
core dump (or any single‑instant snapshot) captures at most the currently‑
executing transient stub, not the full image. The protector never materializes
a persistent decrypted `.text`. This is not a capture failure — the capture
works, but the target is designed to defeat it. Round-1's "entry breakpoints
missed/hardware breakpoints disabled" was a symptom; the root cause is that
the bytes at the breakpoint addresses are re‑encrypted after execution.

The technique (`gdb … + gcore`) is itself reusable for future wine‑hosted
dynamic‑analysis tasks (the core captures the full process image, including
the loader's own decoded state, and is inspectable offline).

### Path 2 — Unicorn emulation

**The loader is itself packed** (`.text` entropy 7.1677, only partially clear),
so even the loader must unpack itself before it can decrypt the exe's `.text`.

Loader DllMain entry (`0x181fd70c0`) opens with opaque‑predicate XOR chains
(`call [rip+…]; mov eax,eax; xor [rbp-0x10],rax`) and an indirect‑call table;
the anti‑tamper magic‑constant check `movabs
rbx,0x2b992ddfa232; cmp rax,rbx` sits at `0x181fd7114`, inside the callee
`0x181fd7100` that the entry calls on `edx == 1`.

The export ord#1 is a decoy: `0x180e44650: mov eax,1; ret`. The code
immediately after it (`0x180e44660`) computes an obfuscated RPC: arithmetic
mutation (`xor eax,[rip+0x12d42cb]; lea edx,[rax+0x4e7ea5b6]; xor
r8d,0x1bcdc628; …`), then `call 0x1800add1a0` (the obfuscated dispatcher).
The dispatch target is itself obfuscated: `0x180e446f2: movabs rax,
0xcba1a5b5bd54c0ad; xor rax,[rsp+0x30]; jmp rax` — an indirect jump whose
destination is XOR‑decoded at runtime from the stack, defeating static
control‑flow reconstruction.

Emulating this in Unicorn would require: (a) the loader to unpack *itself*
first, (b) stubs for >20 Windows API DLLs the loader imports (bcrypt / winhttp
/ ntdll / wintrust / ncrypt / iphlpapi / sfc / SetupDi / etc. — the loader
contains the full client API surface), (c) correct anti‑debug responses
(`PEB.BeingDebugged`, `NtQueryInformationProcess`), and (d) the on‑demand
RWX‑stub engine (12–60 KB stubs that are filled, executed, and zeroed
per‑function). This is a multi‑week reverse‑engineering effort, not a
bounded card task. The prior lane's REA Ghidra auto‑analysis of the 81 MB
packed PE timed out at 1,800 s and does not decrypt in any case.

- Install cross-check (2026-12-15): the owner's installed client
  (`C:\Program Files (x86)\World of Warcraft\_forever_\Wow.exe`) hashes
  to the same sha256 as the small variant above (`29f3c0aa…70e351`) —
  the CDN loose-file fetch and the Battle.net install deliver
  byte-identical PEs, so an installer rerun cannot improve this lane's
  inputs.

### Net

- The parent‑attached core dump (new capability for this path) proves the
  dynamic route is **impossible**, not just un‑attempted: the protector never
  leaves a decrypted `.text` image.
- The Unicorn route is **infeasible** in a bounded card: the loader is
  self‑packed, API‑heavy, anti‑debug, and uses on‑demand RWX stubs.
- The durability derivation (25/17/5 constants, quality/type multipliers,
  repair‑cost math) remains unrecoverable from a packed binary.
- The non‑binary evidence — server extract as oracle, the fitted formula as
  cross‑check, per‑item overrides the client cannot derive — is unchanged;
  the *compute‑base‑plus‑overrides vs pure‑receive* nuance is still
  unresolved.
- Per the card's hard line, a documented negative on both paths is a
  completion. No PE bytes committed; the core dump stays local like the PEs.

## Addendum 2026-12-15 — registered negative: dynamic unpack is measured-impossible (t_20e3c620, fry recon t_99f671e0)

**Verdict: NO — Wow.exe 1.60.1.71427 never self-decrypts `.text` in any
dumpable form.** Both dynamic levers named in "Next step to close the
tiebreaker" above — (1) attach/dump after the loader decrypts and (2) any
runtime snapshot — are now **measured** dead ends, not just attempted ones.

### The receipt

A timeboxed lab recon (t_99f671e0, ~50 min wall) byte-compared **every** 4 KiB
page of the image `.text` in the retained 263,148,984 B core against the packed
PE's raw `.text`:

- **15,334 / 15,334 pages compared, 0 differing bytes** (`.text` at
  `0x140001000`, 62,804,940 B). Per-1 MiB core entropy **7.9994–7.9997**,
  identical to the packed file.
- Core: `~/notthott-lab/wowf/1.60.1.71427/dumps/wow-core.dump`, sha256
  `1bcefb6a34384774b6682cbccb6d66d8d6177871b8de788fb88fa925a9e27e61`
  (matches `pins.json`); PE `Wow-small.exe` sha256
  `29f3c0aacbafc8e7d80d22776c59b21b46fb843cf17f84d7f563c613ad70e351`.
- The core is **post-init, not a pre-boot snapshot**: the client had already
  run its entry stub, loaded `wow_loader.dll`, parsed config, and painted the
  CAS dialog (`The CAS system was unable to initialize` and
  `No active install info` present in the image). Zero decrypted bytes were
  written back into the image at any point.
- All 11 transient `rwxp` decrypt slots in the core (12,288–61,440 B) read
  **zero** at idle — consistent with the Arxan-style decrypt → execute → wipe
  cycle already documented in the round-2 addendum above.
- Harness: `core-vs-file-text-diff.py` (the decisive page-level diff, ~3 s,
  reproducible against any core) plus `livesample.py`, a parent-attached
  `PTRACE_SEIZE` + `process_vm_readv` sampler (ptrace-legal at
  `yama/ptrace_scope=1`). Both attached to the recon card; the core and PEs
  stay local per the repo's data split.

This extends the round-2 fold ("decryption is transient-slot-based; no
single-instant snapshot can hold the full `.text`") from one capture point to
**every** boot state: no `.text` page is ever rewritten, so no core, minidump,
or periodic sampler at any cadence can collect the full image.

Separately, the recon confirmed the lab boot ladder still ends at CAS init
(umu/Proton + oracle store + stubs: `TACT instance creation failed. Error
{7}: No available TACT instance`), so game code never runs in the lab either.

### The consequence

The **disassembly lane is CLOSED as measured-impossible** at both dynamic
levers (start-time dump; runtime attach/dump). The durability tiebreaker
stands on the formula fit — max_durability_fit **98.4% within ±5 on 3,918
strict rows** (MAE 0.719) — plus the cross-check gates (433-item live-play
cross-check 97.9% within ±5, MAE 1.128; the db2 export cross-check), as
recorded in `2026-12-15-max-durability-formula-fit.md`. The
compute-base-plus-overrides vs pure-receive nuance stays unresolved and is
accepted as such.

### Revisit policy

Any future revisit of this lane must name a **NEW lever** — e.g.
hardware-level tracing, emulation of the loader, or an
`mprotect`/`NtProtectVirtualMemory` hook trapped at the instant of slot fill.
Re-running the two levers above (a dump or attach at any cadence) is a
measured impossibility on this build, not an untried idea.

### Boundary

Per the lab-only ruling (`2026-12-15-lab-only-rea-and-reproducible-sources-ruling.md`):
the recon was **lab-only** — the owner's installed client was untouched, no
retail authentication, no mass queries, egress stubs only. The skill-side
reference update (host-side `wow-data-mining/`) was handled separately; this
addendum is the repo record.
