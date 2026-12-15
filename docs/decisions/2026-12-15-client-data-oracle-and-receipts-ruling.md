# Max durability is a tier-2 field: the server/CMaNGOS extract is the oracle, not the client build (owner ruling, 2026-12-15)

**Date:** 2026-12-15
**Ruling by:** the owner, relayed in chat
**Recorded under:** residual `t_e78915d4` / PR #564 (item 100, max durability receipt)
**Relates to:** `2026-12-14-client-oracle-cdn-extraction-ruling` (the CDN is the client-data source); `2026-12-14-b15-external-resources-ruling` (self-contained bytes)

## The ruling

The tier that owns a field (`docs/data-precedence.md`) is the oracle. For
max durability that is **tier 2 (server)**, owned by the CMaNGOS classic-db
`item_template.MaxDurability` extract — the client build (tier 1) explicitly
cannot answer per-item durability caps. So replacing the stale 1.12 classicdb
extract stays a tier-2 (server) replacement; it must not be moved to tier 1,
and the receipt names the current tier-2 extract's build/sha, not the client
build. (For fields the client owns, the client build is the oracle — tier 1.)

## What this means

- The cmangos 1.12.1 `item_template_durability.csv` is stale; it is being
  replaced by a current tier-2 (server/CMaNGOS-classic-db) extract, still tier 2.
  Until the replacement lands, a receipt read from 1.12.1 does not attest the
  1.60.1.71346 build. The client build cannot answer per-item durability, so it
  is not the oracle for this field (`docs/data-precedence.md`).
- Example: item 100 = "Deprecated Dwarven Squire's Pants"; the 1.12.1 CSV row
  100 says MaxDurability 25. Once the current tier-2 extract is in, that value
  (or its replacement) is the oracle for the receipt.
- The receipt/acceptance wording must match what is recorded: for max durability
  the claim text says "current tier-2 extract (replacing stale 1.12.1) says 25"
  — not "client data" and not "the server says, same build." If the replacement
  has not landed, record the known value with a note that the authoritative data
  is being replaced. A live-server attestation is the exception, not the default.
- If a claim genuinely needs the live server (server-only state), a server
  attestation is required — exception, not default.

## Related gate refinement (B15 invariant, over-strict as implemented)

B15's invariant is "nothing that reaches off-page for rendering." A
`<link rel="icon" href="data:,">` is inline, self-contained bytes — it does NOT
reach off-page. The `external-resources` rule was over-strict by flagging any
`<link>`, including `data:`. Allow non-network `data:` URIs in the rule; do not
drop legitimate favicons to silence the gate. (PR #564 hit this on item 100's page.)

## Documentation (research, 2026-12-15)

Ian asked for documentation on whether max durability is stored or a formula.
Findings, so it is not arcane:

- **Stored column (authoritative).** The server schema stores it per item:
  `item_template.MaxDurability` is a `SMALLINT UNSIGNED` column, default 0,
  "The maximum durability of this item." (AzerothCore, TrinityCore, Mangos
  `item_template` schema.) The read model reads that column (CMaNGOS
  `item_template_durability.csv`), so it returns the stored value, including
  any per-item overrides.
- **But it is also derivable by a type×quality formula.** Wowpedia (Durability →
  Maximum durability) says max durability depends on quality, type (slot/armor/
  weapon), and item level (≤28), and gives:
  - Armor: `Durability = 5 × round(25 × Cquality × Ctype)`
  - Weapons/shields: `Durability = 5 × round(17 × Cquality × Cwtype)`
  with known exceptions (epic two-handers and shields are 5 low under the
  weapon formula; "some items have lower durability"; some wands higher). So
  the stored value usually equals the formula result, with exceptions.
- **DurabilityCosts / DurabilityQuality are NOT the max-durability formula.**
  They are repair-cost/quality multipliers (cost per durability point, and a
  quality factor) — a different thing from the max-durability `Cquality`/`Ctype`
  constants. The max-durability formula has its own constants.
- **Client data**: has item type and quality (ItemSparse/Item) but no
  `MaxDurability` column (confirmed across all 1,161 tables). So the client can
  DERIVE max durability via the formula for formula-following items, but cannot
  return the authoritative stored column/overrides. This refines the ruling's
  "cannot answer per-item durability caps" above: the correct reading is
  "cannot return the authoritative stored value; can derive for
  formula-following items."
- **API**: the Forever/retail-shaped API item endpoint does not expose
  MaxDurability (name/quality/level/price/icon only); `GetInventoryItemDurability`
  is a client API for equipped items (current/maximum), not static data.

### Source landscape (documentation found, 2026-12-15)

- **wago.tools** — a data-mining site for WoW (replacement for WoW.tools):
  CASC file browser, DBC browser/exporter, builds monitor (Forever
  1.60.1.71346 is tracked), world map, hotfixes. It publishes **CSV exports**
  of tables/DBCs, and consumers build on them (e.g. RPGLogs/wow-dbc). It
  documents the DATA and build list, but no detailed extraction-pipeline
  whitepaper was found.
- **RPGLogs/wow-dbc** (github) — data extraction "via wago.tools", built on
  wago.tools' CSV exports; shows the consumer pattern.
- **AzerothCore / TrinityCore / Mangos item_template schema** — MaxDurability
  stored column (the authoritative per-item value).
- **Wowpedia (Durability)** — max-durability type×quality formula + exceptions.
- **Wowhead Client** — uploads collected data to keep the DB current (data
  acquisition via gameplay/client), vs. CASC data-mining (wago.tools).
- **Forever data API** — foreverdb.net/developers / Blizzard Forever Game Data
  API for the API side (no MaxDurability).

### Formula validation: how we build, validate and document (Ian, 2026-12-15)

Every derived formula/field must have all four, or it does not ship:

1. **Provenance (RTFM)** — a documented source (Wowpedia/schema/etc.), its
   domain (which items/fields it applies to) and its exceptions. No formula
   without a citation.
2. **Derivation from client data** — implemented against the client tables
   (type/quality/ilvl/…), inputs and exceptions documented.
3. **Independent validation** — compare against wago.tools' CSV export
   (`wago.tools/db2/`, downloadable; thespags/WowDbScripts / a DB2 downloader
   / the DB2 MCP server) for the same build (Forever 1.60.1.71346):
   agreement rate + every disagreement enumerated and classified (formula
   exception/undocumented vs our bug vs export quirk). An independent
   data-mined source is a genuine cross-check, not a duplicate.
4. **Automated gate + fixtures** — a harness/test + hand-checked fixtures that
   re-run the derivation vs the export and fail/warn on unexplained
   disagreement (like the existing gates/fixtures), enforced in CI. The
   validation (sample, agreement, disagreements) is recorded in the
   decision/tiers doc.

We do not defer to docs or to others' work: the derivation is run and
compared, disagreements are investigated and resolved, and the result is
recorded. (Clarification: the data-mining/CSV-export site is **wago.tools**;
wago.io is the WeakAuras/addons site, not the data source.)

### Provenance of the Wowpedia durability formula (2026-12-15)

- **Publisher:** Gourra (Wowpedia editor) built the "Maximum durability" and
  "Calculation" sections — first substantive edit 14 Jan 2015 (+84 bytes,
  "→Maximum durability"), continued 2015–2016, corrected 8 Aug 2016
  ("Corrected some values for the calculation to be accurate"). Earlier small
  edits by Gourra (2013–2014).
- **Derivation source: not cited.** The page presents the scheme/formulas as
  fact with no data/analysis citation. It is not from the client Item.dbc —
  the 335 Item.dbc has only 8 fields (ID, ClassID, SubclassID,
  SoundOverrideSubclassID, Material, DisplayInfoID, InventoryType, SheatheType),
  no durability column. So it likely comes from the server's per-item
  MaxDurability values fitted to type×quality×level, or empirical testing —
  the page doesn't say which. (Durability LOSS was separately studied
  empirically by KimmoKM, cc-buglist #1823, 2015–16 — that's loss, not max.)
- **Gap → our validation:** the formula is documented but its derivation
  isn't sourced. Close it by fitting the server extract's MaxDurability
  (8,163 stored values) to the formula (type×quality×level) and checking
  residuals/exceptions — that gives the formula a derivation basis (a fit to
  the authoritative stored values) and validates it, then cross-check
  wago.tools.

### Keeping it current (2026-12-15)

The formula/data must be re-validated whenever the client or the DB source
changes; don't re-derive from a stale source. Pipeline, reusing what exists:

- **Trigger** — a new client build/patch: `testing/client_build_watch.py
  --check` (enforces the census pin 1.60.1.71427) and the manifest pins; a
  mismatch = revalidate.
- **Re-extract** — re-run the client extraction (forge/polestar CASC) and/or
  pull the wago.tools/db2 CSV for the new build; re-pin census/manifest.
- **Re-derive + re-fit** — re-run the derivation and fit the new build's
  MaxDurability to the type×quality formula; update constants/exception set
  if they drift.
- **Cross-check** — re-run vs the wago.tools export for the new build.
- **Update + gate** — refresh fixtures/expected.json, the decision/tiers doc
  (source/validation/cadence), re-run gates/CI.

Lever caveat: `/exportinterfacefiles` exports the default UI (FrameXML/
Interface Lua/XML + art) to `BlizzardInterfaceCode`/`BlizzardInterfaceArt`
folders. Useful only if the max-durability computation lives in UI Lua — but
core item logic is more likely in the executable (C++/embedded) than UI Lua,
and the tooltip `$` strings are spell scaling, not item durability. So check
the export for durability references; if absent, fall back to disassembly
(IDA/Ghidra) of Wow.exe.

Note the console constraint (warcraft.wiki.gg): the command works ONLY from
the real console at the LOGIN / CHARACTER-SELECT screens — not via `/console`
slash, and not in-game (logged into a character): you get "Unknown Command."
Run it with the client's `-console` flag at the login/char-select screen.

For keeping it current, automation beats the in-client command:
Gethe/InterfaceExport extracts from a LOCAL INSTALL or the CDN via
`lua export.lua [project] [branch] [filter]` (project: retail/classic/wrath/
classic_era/vanilla; branch: live/ptr/ptr2/beta; filter: all/code/art/png) —
so you can re-extract per build/branch without running in-client. Online:
Gethe/wow-ui-source (UI repo), Gethe/wow-ui-textures, Townlong Yak
(townlong-yak.com/framexml) — track the UI per build for diffing. Feed any
of these into the re-extract → re-fit → cross-check → refresh-gates loop
above.

### Prior art: the WoW data-mining ecosystem (2026-12-15)

The community has built a mature toolchain; this is prior art to learn, not
reinvent:

- **CASC extraction (client data):** CascView (zezula.net) / Ladik's Casc
  Viewer — browse/extract from local or online CASC; needs a CSV listfile
  (wow.tools/casc/listfile/download/csv) and Bnet closed. Also `wow-casc-dbc`
  (Node.js, CASC→DBC/DB2), SimC's CASC Extract / DBC Extract
  (simulationcraft wiki), and the wow-data-extract-cheat-sheet.
- **DBC/DB2 parsing + schema:** `wowdev/WoWDBDefs` (DBD column definitions,
  per-build, `?` = unverified, id/relation/noninline annotations) +
  wowdev.wiki/DB/Item, /DB/Spell, /DB2 (schema docs per table/build);
  `wow_cdbc` (DBC→CSV/JSON). This is how binaries become columns/CSVs.
- **UI/FrameXML:** `/exportinterfacefiles` (in-client, login/char-select
  console) or Gethe/InterfaceExport (local/CDN, `lua export.lua [project]
  [branch] [filter]`); Gethe/wow-ui-source, Townlong Yak.
- **Server values (authoritative stored data):** emulator DB schemas —
  TrinityCore/AzerothCore/MaNGOS `item_template.MaxDurability` (SMALLINT
  UNSIGNED, default 0, "The maximum durability of this item") — prior art that
  reverse-engineered the server math and provides the schema; plus
  wago.tools/db2 CSV exports (data-mined).
- **Server combat formulas (theorycrafting):** SimulationCraft + combat-log
  regression (for server-computed mechanics like damage/mitigation/DR — not
  static item attributes).

Our addition (not prior art): the type×quality fit + validation against an
independent source (wago.tools) — the prior art gives the data/schema; the
fit/validation is ours.

### exportInterfaceFiles dump — result (2026-12-15)

Uploaded `BlizzardInterfaceCode.zip` (5,163 files, UI-only: FrameXML/Lua/art).
41 files mention "durability", but ALL of them **read** maxDurability via the
client API — `GetInventoryItemDurability(slot)` / `C_Container.GetContainerItemDurability(bag, slot)`
return `durability, maxDurability` (current+max from the API/server), and Garrison
follower data provides `maxDurability`. The Garrison DurabilityFrame mixin
(`SetDurability(durability, maxDurability, durabilityLoss)`) only renders a
bar from those values (Clamp, loops, `width = maxDurability * ...`) — it does
NOT compute maxDurability from type×quality. There are **no**
Cquality/Ctype/Cwtype constants and no 25/17/5 durability formula in the UI.

So the formula is **not in the UI** — the UI treats maxDurability as a value
given by the client API (server-provided, or computed internally in Wow.exe).
Next lever: disassembly of Wow.exe — does the executable compute it from
type×quality (then it's in Blizzard's executable, discoverable via
disassembly), or receive it from the server (then the formula is server-side
/ a fit to server values)?

## Locked / ratified (2026-12-15)

Ratified by the owner; this ruling and the tooling/data split are locked in.

- **Reproducible work (law):** work must be reproduceable — tooling (scripts,
  harness, gates, helpers) committed to the repo; data local but PINNED
  (census/manifest sha256 + build key `wowf 1.60.1.71427` /
  BuildConfig `8ef148828ac83e009f604e5db1c4eddb`), not in git; procedure documented
  (decision doc + skill) so anyone can re-run from repo tooling + local pinned
  data. (Corrected 2026-12-15, t_c01d9399/t_fe88c335: this line previously
  quoted `9de11845924efd4f559b27ac6b7d807b` as the build key — that is the
  encoding EKey, the encoding blob's address, an assembler conflation bug;
  the Build Key is the BuildConfig's MD5.)
- **Tooling in repo / data out:** tooling committed; client data (CSVs/DB2/CASC/
  exe, exported UI contents) local-only, gitignored/untracked (`.gitignore`:
  `wow-sync/`, `*.db2`, `*.casc`, `wow-client/`). The exported UI ZIP lives in
  `~/.hermes/cache` (outside repo); `/home/ian/notthott/wow-client` (183M) is
  outside the repo.
- **Next lever:** disassembly of Wow.exe (computes vs receives) — the apt
  toolchain below.

## Disassembly toolchain (apt, Ubuntu)

    sudo apt update
    sudo apt install -y binutils gdb file python3-capstone rizin cutter upx-ucl strace ltrace
    # Ghidra (primary static decompiler; often NOT in apt — official release from ghidra.re, needs Java):
    #   sudo apt install ghidra   # if your distro ships it; else download the zip + run ghidraRun (needs a JDK/JRE)
    # Optional: dynamic analysis of the Windows PE on Linux
    sudo apt install -y wine wine64   # + winedbg/gdb
    # rizin is the maintained fork of radare2 (older); Cutter is its GUI. IDA Pro is commercial/licensed —
    # Ghidra/rizin/Cutter are free. upx-ucl unpacks UPX-packed binaries; strace/ltrace trace under wine.

    ## Client-data oracle clears blockers (2026-12-15, owner)

    The pinned client-data oracle (1.60.1.71427) is now the default to clear blockers: use it wherever
    the client answers the field (per-field tier-owner, `docs/data-precedence.md`), and let the pins
    (sha256 + build key) give determinism. For max durability the client cannot return the authoritative
    stored cap, but it derives it for formula-following items via type×quality×level — the fit/validation
    (`t_e772c76c`) clears that blocker for formula-following items, while server/CMaNGOS
    (`item_template.MaxDurability`) remains authoritative for the stored value, overrides, and exceptions.

    Determinism: the extraction is sha256-pinned (census/manifest) and keyed to build
    `wowf 1.60.1.71427` / BuildConfig `8ef148828ac83e009f604e5db1c4eddb`, so re-runs are
    reproducible. (Corrected 2026-12-15, t_c01d9399/t_fe88c335: this pin previously
    quoted `9de11845924efd4f559b27ac6b7d807b`, the encoding EKey, as the build key.)

## Addendum 2026-12-15 — unpacking attempts, the loader dependency, and the precise blocker

**New fact: the US/EU small variant needs a second PE.** `Wow-small.exe`
(81,810,640, sha256 `29f3c0aacbafc8e7d80d22776c59b21b46fb843cf17f84d7f563c613ad70e351`)
imports `Wow_loader.dll` ordinal 1. That DLL is in the 71427 install manifest:
content key `070f9cb45a033af19e2c17041e612127`, 41,049,808 decoded /
30,675,719 BLTE. It was fetched through the t_a67e4186 assembler path, BLTE-decoded,
and MD5-verified against the content key (local only, not committed; sha256
`10ade977e949ace069b17406b764185eb92c689f86c48871ce59b001fdf7271b`). With the
loader beside it, the small starts under wine/Xvfb and reaches the UI/log files;
without it, `module:import_dll Library Wow_loader.dll ... not found`
(`c0000135`). So the small's `.text` is decrypted by the loader at process start,
not by a stub inside the exe alone.

**The loader is itself packed/obfuscated.** `wow_loader.dll`: `.text` ~33 MB at
entropy 7.168 (not 8.0, but not clean), `.data` 7.905, an `.eid` section 7.494,
and an obfuscated dispatcher at `0x1800add1a0` (hash/compare/jump-table, no
plaintext loop). Its export 1 at RVA `0xe44650` is `mov eax,1; ret`, while the
code after it (`0xe44660`) calls that dispatcher. The unpacker is not a simple
readable routine; it is the same protector family.

**Dynamic capture attempts (all failed to yield a decrypted `.text`):**
- Small under wine + gdb/winedbg: `/proc/<pid>/mem` is denied (`ptrace_scope=1`,
  `dumpable=0`) even for the parent; gdb proxies via `winedbg --gdb` rebase the PE
  and the software/hardware breakpoint at the entry either lands in the loader
  thread (reported at `0x6ffff7cd8ef1`) or is disabled ("Invalid address ...
  disabling it") because the packed `.text` page is read-only; winedbg's own
  `break` at `0x1401e6fe0` is disabled the same way. Dumps at `0x140001000` are
  7.9998 entropy / head `c7bb44c3…` — still the encrypted blob.
- Large China variant: same story; the clear stub at `0x1400b18b0` did not produce
  a decrypted dump in the timebox. Dumps are 8.0000 entropy / head `78a59ded…`.
- Ghidra via REA on the small timed out (`provider_timeout`, 1800 s) and does not
  decrypt regardless.

**Precise remaining blocker:** the protector/loader materializes `.text` only in
memory at runtime, and the Linux/Wine debugging path available here cannot capture
that image — anti-debug/entry-thread scheduling, ASLR/rebasing, read-only packed
pages, and ptrace/`/proc/pid/mem` restrictions. The static tiebreaker is therefore
still blocked by packing, not by fetch.

**What would close it:** (a) a native Windows VM/debugger (x64dbg/WinDbg) with the
real `Wow_loader.dll`, breaking after the loader's unpack and dumping the decoded
image; (b) offline reversal of `wow_loader.dll`'s unpacker (same protector family,
obfuscated dispatcher at `0x1800add1a0`) to extract the key/algorithm and decrypt
the small `.text` statically; or (c) a licensed native analysis provider with an
unpacking engine. Until then the binary answer is not available.

**Effect on the tiebreaker:** the non-binary evidence is unchanged and still points
to server-authored values (no MaxDurability column in the 1,161 client tables; the
server extract has per-item overrides the type×quality formula cannot produce; the
addon live oracle observes per-item `maxDurability`). What remains unresolved is
only "pure receive" vs "compute base + consume per-item overrides" — and the binary
was the tiebreaker for that.
## Addendum 2026-12-15 — client durability attributes and the tiebreaker's residual

The 1.60.1.71427 client DB2 export carries more than the Item/ItemSparse pair used
for the fit. Beyond those, the cache holds:

- `Item.csv`: ClassID, SubclassID, **Material** (armor material), **InventoryType**,
  and via ItemSparse OverallQualityID/ItemLevel — the formula's inputs.
- `ItemArmorTotal.csv` (100 armor types × ItemLevel × Cloth/Leather/Mail/Plate) —
  armor *value* by material/level, not durability.
- `ItemArmorQuality.csv` (armor type × Qualitymod_0..6 =
  0.90/0.95/1.00/1.10/1.20/1.20/1.20) — the quality multiplier used for armor
  value (and plausibly durability).
- `ItemArmorShield.csv` — shield armor by quality/level.
- `DurabilityQuality.csv` (per item class: 1, 0.6, 1, 0.8, 1, 1, 1.2, 1.25, 1.44,
  2.5, 1.73, 3, 0, …) and `DurabilityCosts.csv` (per subclass per-hit cost arrays,
  values 1–10).

Read: the client has the formula's inputs and adjacent durability logic, so it
**can** compute a base — the earlier "the client cannot compute" phrasing was too
strong. But no client table carries a MaxDurability column, and the 25/17/5
constants are absent from the data (DurabilityQuality's 2.5/3/1.44 are per-class
multipliers, not the formula's 25/17/5; DurabilityCosts are per-hit costs). The
authoritative value remains server-authored (`item_template.MaxDurability`) with
per-item overrides the client cannot derive — the 61 >5 rows include three crafted
ilvl-54 armor pieces (−10 each) and three weapon/item overrides (e.g. Cragwood
Maul −15, Staff of Soran'ruk −13).

Determination: the client **receives** the authoritative max durability. What the
packed exe would still settle is whether it also computes a base/fallback that the
server overrides — the "pure receive" vs "compute base + consume per-item overrides"
nuance. That is unconfirmed: both 1.60.1.71427 PEs are packed (the small imports
`Wow_loader.dll`, itself obfuscated; `.text` ~8.0 entropy) and the unpack lane
(t_19b800d7) is closed — dynamic capture blocked by `ptrace_scope=1`/`dumpable=0`/
read-only packed pages; Ghidra via REA timed out; offline reversal not done.
Closure paths: native Windows VM/debugger with the real loader; offline reversal of
`wow_loader.dll`'s unpacker; licensed analysis provider. No PE bytes committed.

Effect on the ruling: unchanged — max durability is a tier-2/server field; the
shipped fit stands (98.4% within 5 on 3,918 strict-joined rows; 97.9% live on 433).
This addendum corrects only the strength of the "client cannot compute" phrasing
and records the tiebreaker's residual.
