# ItemSparse — CASC half (cascette-rs run lane)

**Status:** planned. The acceptance checklist is drafted (2026-12-16); the gate is not wired and has not run green on a real input *through this cookbook*. The lab spike (`t_c247efd1`) produced the bytes and a receipt, but that was a probe, not this gate.

Ruling: [`2026-12-16-cookbooks-over-vendoring.md`](../decisions/2026-12-16-cookbooks-over-vendoring.md) R1–R4. Format and index: [`README.md`](README.md).

**Step:** extract the `ItemSparse` table bytes (WDC5, 6,939,026 bytes) from client build 1.60.1.71427 with cascette-rs as a run-lane tool, and receipt them. This cookbook stops at the WDC5 **bytes**. It does not parse WDC5 into CSV — that is the reader/acceptance step in [`wdc5-reader.md`](wdc5-reader.md); `wow-cdbc` cannot do it (see Non-goals). This is an **independent cross-check, not a replacement**: the in-tree importer still uses Forge as its build-time extractor (`data/importer/scripts/client_extract.py`), and this recipe reproduces the same bytes another way.

## Upstream

- **Tool:** cascette-rs — <https://github.com/wowemulation-dev/cascette-rs> — licence **MIT OR Apache-2.0** (`LICENSE-MIT`, `LICENSE-APACHE`; workspace `license = "MIT OR Apache-2.0"`). Credit: "cascette-rs Copyright (c) 2023-2026 Daniel S. Reichenbach and WoW Emulation Contributors, MIT OR Apache-2.0."
- **Reference producer (not a dependency):** Polestar Forge (`polestar/forge-gamedata`) — **GPL-3.0-or-later** — used only to produce the expected bytes the gate compares against. Subprocess only: its code is never linked, copied, or vendored. Credit: "Polestar Forge (forge-gamedata), GPL-3.0-or-later."
- **Lane:** `run`. cascette-rs is a Rust library; the step drives it through a host-local driver program outside this tree. The tool's code never lands here, so there is no `MANIFEST.json`/NOTICE entry for it (R2); its licence is credited above. The driver is project glue, not the tool, and is pinned by sha256 in the receipt.

## Pin

- **Tool pin:** `2d1294b9d8eba0c0d0ffc6387f0777f36ecae671` (2026-02-27) — <https://github.com/wowemulation-dev/cascette-rs/commit/2d1294b9d8eba0c0d0ffc6387f0777f36ecae671>
- **R1 source archive:** produced with `git archive --format=tar.gz --prefix=cascette-rs-2d1294b9/ 2d1294b9d8eba0c0d0ffc6387f0777f36ecae671 | sha256sum` →
  `392124f5805b149901c91429bea40883b33df8239796e0717e150bde39c9f1e1` (git 2.55.0, 2026-12-16). The prefix and format are part of the archive; a different recipe is a different archive and must be re-hashed before use.
- **Toolchain:** `rust-version = "1.92"` (workspace and every crate), edition 2024; the repo ships `rust-toolchain.toml` pinning 1.92. Lab observed on **rustc 1.98.1**. Rust **>= 1.92** is required.
- **No crates.io artifact as the pin:** the tool is built from the pinned git commit; a crates.io version is not that commit. Dependency downloads are build inputs, not the pin.
- **Reference producer pin (gate only):** polestar/forge-gamedata @ `07a8b86bafd0228eccc40b2df7a8fd85062d4adc` (the build used in the spike).

## Patches

**none** — no patch files, no patch sha256 (empty list today). The glue pieces G1–G3 live in the host-local driver, not as patches to cascette; G4 is the open locale policy (see Locale). If a fix is upstreamed and a local patch is still needed, it becomes a patch series with each file's sha256, and the receipt names every hash (R3). A receipt built from a patched tool must not say "upstream".

## Lane

`run` — cloned at a pinned commit on the host, driven by this cookbook; its code never lands in this tree.

## Runtime

- Rust **>= 1.92** (rust-version 1.92; repo pins toolchain 1.92; lab on 1.98.1), plus the host-local driver built against the pinned cascette commit.
- Build cost (observed): `cargo check -p cascette-formats --lib` ≈7.5 s clean on rustc 1.98.1 with the dependency cache warm (≈12 s as first observed on a cold cache); `cargo test -p cascette-formats --lib` 716 passed / 0 failed (2.55 s).
- The client build / lab store (below) — build-time only.
- **Optional: yes.** A contributor who does not run this step needs no extra runtime beyond the normal build, and the read model does not invoke the tool. CI runs only the fixture self-test; the real-store gate runs outside CI on the lab store.

## Inputs

Data pin (distinct from the tool pin):

- Client build **1.60.1.71427** (wowf), build key `8ef148828ac83e009f604e5db1c4eddb`, root format `V2`, store census 2,433,309 files / 917 blocks.
- Read: `.build.info`; `Data/config/<build_key>` (flat or nested 2/2); the encoding and root archives through `cascette-client-storage::Installation`; the v7 `.idx` for the ekey→slot; `Data/data.<archive>` for the raw BLTE blob.
- Target: fdid **1572924** (`ItemSparse`), 10 root entries; the lab store holds locale 514 only.
- The store is host-local and gitignored; the cookbook names the build pin, not a path.

## Command

Copy-pasteable. The driver is the spike's `probe2.rs` (sha256 `fc4adf27452bbf9bca3ebe41350c9692f4e40ff0c69dccf4cf9c1c23f3277d2c`), built against the pinned commit and kept outside the tree; it is driven by environment variables and hardcodes fdid 1572924 and the first-encoding-resident choice (G4 — see Locale).

```bash
set -euo pipefail
PIN=2d1294b9d8eba0c0d0ffc6387f0777f36ecae671
CLONE=~/clones/cascette-rs
DRIVER=~/clones/cascette-itemsparse-driver   # host-local, outside the tree
STORE=~/clones/lab-store                     # host-local, built for 1.60.1.71427
OUT=~/out/cascette-itemsparse
mkdir -p "$OUT"

# 1. fetch the pin; the R1 archive must match before use
git clone https://github.com/wowemulation-dev/cascette-rs.git "$CLONE"
git -C "$CLONE" checkout --detach "$PIN"
test "$(git -C "$CLONE" rev-parse HEAD)" = "$PIN"
test "$(git -C "$CLONE" archive --format=tar.gz --prefix=cascette-rs-2d1294b9/ "$PIN" \
       | sha256sum | cut -d' ' -f1)" \
  = 392124f5805b149901c91429bea40883b33df8239796e0717e150bde39c9f1e1

# 2. build the pinned tool (rustc >= 1.92; lab 1.98.1)
cargo +1.98 build --release --manifest-path "$CLONE/Cargo.toml" \
  -p cascette-formats -p cascette-client-storage -p cascette-crypto

# 3. run the host-local driver against the store (probe2.rs @ fc4adf27…)
cd "$DRIVER"
PROBE_CLIENT_DIR="$STORE" PROBE_OUT_DIR="$OUT" \
  cargo +1.98 run --release --manifest-path "$DRIVER/Cargo.toml"

# 4. compare to the reference producer (polestar @ 07a8b86b…)
forge gamedata file --fdid 1572924 --out "$OUT/forge-itemsparse.db2"   # write the table bytes to a file
sha256sum "$OUT/cascette-itemsparse.db2"     # must equal 42ccd049d01c4f4fdbd245355b463be801a18b72f34d02b111ca0719a4d2fca7
cmp "$OUT/cascette-itemsparse.db2" "$OUT/forge-itemsparse.db2"
```

A stable CLI for the driver is a follow-up, not this card; until then the env-var interface above is the pinned interface. The Forge line is the spike's exact invocation: with `--out` the pinned CLI writes the file and prints only a byte count on stderr, so the artifact is the path passed to `--out` and `cmp` compares the two files.

## Receipt

File: `cascette-itemsparse-receipt.json` (the spike's name and shape), extended by this cookbook with the pin/patch/locale/driver fields. ItemSparse values from the spike:

| field | value |
|---|---|
| tool / tool_pin / tool_archive_sha256 | cascette-rs / `2d1294b9d8eba0c0d0ffc6387f0777f36ecae671` / `392124f5805b149901c91429bea40883b33df8239796e0717e150bde39c9f1e1` |
| rustc (observed) | `1.98.1` |
| driver | `probe2.rs` @ `fc4adf27452bbf9bca3ebe41350c9692f4e40ff0c69dccf4cf9c1c23f3277d2c` |
| patches | `[]` — empty today |
| data_pin | build `1.60.1.71427`, build key `8ef148828ac83e009f604e5db1c4eddb`, root `V2` |
| table / fdid | `ItemSparse` / `1572924` |
| ekey | `1288de68d825e81656ae453a6cbdd880` |
| slot (ekey→archive) | `{archive: 0, offset: 180209529, size: 754939}` |
| output | `cascette-itemsparse.db2`, sha256 `42ccd049d01c4f4fdbd245355b463be801a18b72f34d02b111ca0719a4d2fca7`, 6,939,026 bytes, magic `WDC5` |
| chunks | zlib `408`, raw `0`, encrypted zero-filled `31`, total `439` |
| **E count** | **`31`** (encrypted/zero-filled chunks) |
| tact_key_names | 15 unique names, ascending hex, leading zeros trimmed: `0x1C43CC2976172D0C`, `0x39862674CB78D0CD`, `0x42A3244EEEC79997`, `0x4A65D29877A83715`, `0x5699DB626E0CD467`, `0x630ED39C028F266B`, `0xA25F88CB0FDA1966`, `0xB83B85D7FADE4F73`, `0xC508E508FE8885A7`, `0xCE85D44AAA89B1A5`, `0xD14A84AAF3DFA283`, `0xD731877A6452D7E6`, `0xDA0E7785727A0A65`, `0xDEFE949FF04343D4`, `0xE7FB635D039786E5` |
| locale_rule | **OPEN** (owner decision). The spike's driver used "first encoding-resident ekey"; the receipt must record the rule actually used, verbatim, and it is not evidence of the policy (see Locale). |
| glue | G1 hand-parsed `.build.info` (cascette BPSV rejects `Active!32:0`); G2 raw `.idx` slot lookup (no public pre-BLTE raw read); G3 TACT zero-fill (cascette hard-fails; forge-gamedata's documented policy) |
| reference | forge @ `07a8b86bafd0228eccc40b2df7a8fd85062d4adc`, same sha256, `cmp` clean; forge re-export of the pinned `ItemSparse.csv` byte-identical (19,377 rows / 19,379 lines) |

The spike receipt (`cascette-itemsparse-receipt.json`, sha256 `d5a72c4b37d9f9915b0430659094761de2e30445f95bd521a871b942c928a3b9`) lacks `tool_pin`, `tool_archive_sha256`, `patches`, `driver` and `locale_rule`, so it is **not** yet cookbook-compliant; the gate must require the full schema and refuse the spike receipt as-is.

## Gate

Fail-closed; any mismatch, missing field, or pin/archive mismatch exits 1 and names the field.

1. **ItemSparse:** output sha256 `== 42ccd049d01c4f4fdbd245355b463be801a18b72f34d02b111ca0719a4d2fca7` and bytes `== 6939026`; and `cmp` against `forge gamedata file --fdid 1572924` output clean.
2. **E>0 sample:** a second fdid whose census shows at least one encrypted/zero-filled chunk, compared byte-for-byte to `forge gamedata file --fdid <id>`. Selection rule: the lowest fdid in the store census with E>0, fixed by the census — not guessed. Mismatch → exit 1.
3. **Receipt schema:** all fields above present, with `patches` empty-or-hashed, the pin/archive matching, and `locale_rule` recorded. Missing → exit 1.
4. **TACT zero-fill policy:** an `'E'` chunk is zero-filled to its logical size and its key name recorded; an `'E'` chunk with no readable key name **refuses** (exit 1) rather than zero-filling blind. Zero-fill is a parity policy, not a correctness claim — a zero-filled chunk may still carry data for tables that have not been cross-checked.

## Locale (G4) — OPEN

fdid 1572924 has 10 root copies; the lab store holds only locale 514. The spike's driver picks the first encoding-resident ekey; forge prefers enUS; the oracle planner has its own first-vs-locale-preferred rule (`cdn_assembler.py root_ckey_map_all`). This cookbook does **not** hard-code either policy. It is recorded as an **open owner decision**: choose (a) first encoding-resident copy (forge's observed behaviour) or (b) locale-preferred copy (planner behaviour) before the gate runs on a multi-locale store. Until then the gate is scoped to the single-locale lab store (locale 514), which is what the spike proved, and the receipt records the rule used.

## CI

- The gate ships a `--self-test` that runs on a small synthetic fixture store (a tiny CASC/BLTE fixture with one zlib and one encrypted chunk, expected bytes computed in the test) — **no real 1.60 build**.
- CI runs the self-test only; the real-store gate is an offline/manual step on the lab store.
- **No runtime dependency in the read model:** the read model serves pages from the built databases and never invokes cascette-rs or Forge at request time. Forge is already used by the in-tree importer as a build-time extractor (`data/importer/scripts/client_extract.py`); this cookbook adds no runtime dependency and no build-time dependency for a reader who does not run the step. CI's only dependency is the fixture self-test.

## Risks

1. **TACT zero-filled chunks may carry data for uncross-checked tables.** Zero-fill is correct only where the table's bytes were compared against a producer that also zero-fills (forge) or where the chunk is provably padding. Parity with forge's policy ≠ correctness: two implementations can agree and both be wrong. Cheapest test: an E>0 census sample that includes an encrypted chunk — decrypt it if the key is available, or refuse on mismatch; do not accept zero-fill on parity alone.
2. The driver picks the first encoding-resident copy (G4); a multi-locale store can silently pick a different copy than the producer. Gate on the locale rule (open).
3. The spike receipt is incomplete (see Receipt); a gate that trusts it would pass an incomplete receipt.
4. The tarball hash depends on the archive recipe (prefix, format, git version); re-derive with the exact command and re-hash if the recipe changes.
5. cascette-rs ships no extractor CLI; the driver is glue that must be maintained outside the tree. A driver change is a recipe change and must be re-received.
6. A CASC byte match is not a full-table parse. The reader recipe in `wdc5-reader.md` must accept the full patched container and full row counts; this cookbook does not certify table contents.

## Non-goals

- No fork of cascette-rs, warcraft-rs/wow-cdbc, or polestar/forge-gamedata.
- No in-tree vendor; no MANIFEST/NOTICE entry for the run-lane tool.
- No wow-cdbc WDC5 work — wow-cdbc rejects the build verbatim (`Invalid DBC header: Unknown DBC version: "WDC5"`); the DB2 parse is out of scope for this cookbook.
- No extractor implementation and no code changes in this card.
- No full-table export or table-content certification; that is `wdc5-reader.md`. A CASC byte match is not a parse receipt.

## Acceptance checklist

- [ ] Pin committed; the R1 archive re-derives to `392124f5…` with the exact command; mismatch blocks.
- [ ] `rust-version` is 1.92 (workspace and crates); the toolchain (1.92 pinned, 1.98.1 observed) builds; `cargo check -p cascette-formats --lib` clean; `cargo test -p cascette-formats --lib` **716 passed / 0 failed**.
- [ ] Patches empty and the receipt says so; driver sha256 recorded; no in-tree vendor and no MANIFEST/NOTICE for the tool.
- [ ] Receipt carries the full schema: pin, tarball sha256, patches `[]`, driver sha256, data pin, fdid, ekey→slot, output sha256/bytes, chunk counts (408/31/0, total 439), E=31, 15 TACT keys (ascending hex), locale rule, glue.
- [ ] ItemSparse output sha256 `== 42ccd049d01c4f4fdbd245355b463be801a18b72f34d02b111ca0719a4d2fca7` and bytes `== 6939026`; `cmp` against forge clean.
- [ ] Gate has an E>0 sample (a second fdid with ≥1 encrypted chunk) compared to forge; mismatch exits 1.
- [ ] TACT zero-fill policy documented; an `'E'` chunk with no readable key name refuses, never zero-fills blind.
- [ ] Locale G4 recorded open with both candidate policies; no policy hard-coded; receipt records the rule used.
- [ ] CI runs only the fixture-store self-test; no real 1.60 build; no runtime dependency in the read model.
- [ ] This CASC cookbook is not a full-table export; the reader/acceptance receipt lives in `wdc5-reader.md`, and a CASC byte match alone is not a parse receipt.
- [ ] Non-goals hold: no fork, no in-tree vendor, no wow-cdbc WDC5 work.