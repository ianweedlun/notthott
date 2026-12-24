# Deep spike: cascette-rs — NGDP/CASC/CDN in Rust, what it gives Notthott

**Task:** `t_69dfe8f9` — stage-2 deep spike for shortlist #5 in `docs/evidence/TOOLS-LANDSCAPE.md`
(commit `c3f8844`). **Date accessed:** 2026-12-22 (UTC). **Research only** — no
application code, no vendored crate, no data committed; `docs/evidence/TOOLS-LANDSCAPE.md` and
`PLAN.md` untouched.

**Headline.** cascette-rs is a real, live, well-tested **NGDP/TACT/CASC network +
storage** implementation, and it **does** list the Forever products from
Blizzard's CDN with **no key or token**: `https://us.version.battle.net/v2/summary`
returned **1,328 product rows** and `/v2/products/wowf/versions` returned
`1.60.1.71542` (BuildConfig `8974db19…`, our pinned build key), with
`wow_classic_beta` at `1.60.2.71567` (BuildConfig `9014e1ba…`, our PTR probe's
build key). A live example (`dump_product_info -- wowf us`) ran here unmodified
and printed the build/CDN configs, 5 CDN endpoints and **1,425 archives**. But it:

- is **not a CLI** — the only binaries are `cascette-agent` (HTTP service :1120)
  and `cascette-ribbit` (Ribbit server); everything else is library + 61 examples;
- **publishes no current crates on crates.io** (`cascette-*` do not exist there;
  the old `ngdp-client 0.4.3` from 2025-08-11 is the previous generation);
- **cannot decode DB2/WDC and cannot read `DBCache.bin`** (no code parses it);
- has a **local-extraction defect at HEAD**: `ExtractPipeline` reads files through
  `read_file_by_content_key`, which searches the local `.idx` by the first 9 bytes
  of the *content* key while local `.idx` is keyed by the truncated *encoding*
  key — the method's own doc says to use `read_file_by_encoding_key()` instead.

Verdict: **ignore as a dependency; keep as reference / fallback** — the one thing
we wanted (build listing for the watcher) is a 20-line stdlib HTTP+BPSV fetch that
the watcher card already plans; cascette-rs is the verified reference that proves
the endpoint and product names. For the CDN export and local extraction paths it
**does not replace `forever-db`** because it has neither DB2 decoding nor
`DBCache.bin`, and the local extract path is currently broken. Smallest first step
if we ever adopt: pin `5ee6193` and keep `cargo run -p cascette-protocol --example
dump_product_info -- wowf us` as an out-of-cron diagnostic, not a runtime dep.

This report contains **no row values** from any export; it quotes hashes, counts,
field names, versions and URLs only.

---

## 0. Pin, artifact, access date

| | |
| --- | --- |
| Repository | <https://github.com/wowemulation-dev/cascette-rs> (public, default branch `main`) |
| Commit read | **`5ee61938494e0f7781e2f09e7b70b9d43db503af`** — “fix(installation): gate PathNormalizer dir_case to case-sensitive platforms”, `2026-12-20 06:01:35 +0700` (= `2026-12-19T23:01Z`). Equals tag **`v0.3.0`** (`git rev-list -n1 v0.3.0` = `5ee6193…`); no commits after the tag. |
| Repo metadata (GitHub API, seen 2026-12-22) | ★24, forks 6, open issues 1, created `2025-06-15T07:00:22Z`, `pushed_at` `2026-12-19T23:18:08Z`, not archived, API licence `apache-2.0` (repo itself is dual `MIT OR Apache-2.0`, see §2); size 5,283 KB |
| Releases | **`v0.3.0` published `2026-12-19T23:32:30Z`** — 3 assets: `cascette-v0.3.0-x86_64-unknown-linux-gnu.tar.gz` (10,196,307 B), `…-aarch64-apple-darwin.tar.gz` (8,824,482 B), `…-x86_64-pc-windows-msvc.zip` (10,768,032 B); downloads at time of check: 3 / 2 / 4. Prior tags `v0.2.0` (2026-01-20) and `v0.1.0` (2026-01-19); CHANGELOG dates `0.1.0` 2026-01-15, `0.2.0` 2026-01-20, `0.3.0` 2026-12-20 |
| Linux release tarball contents | `tar tzf` shows exactly two files: **`cascette-ribbit`**, **`cascette-agent`** — no `cascette` CLI |
| Readthedocs | <https://cascette-rs.readthedocs.io/en/latest/> — HTTP 200, `<title>Introduction - cascette-rs</title>` (2026-12-22); mdbook source in `docs/` (`book.toml`, 31 markdown pages under `docs/src/`) |
| Local pin copy | `/home/ian/notthott-external/cascette-rs` @ `5ee6193` (outside the repo, not committed) |
| History | 419 commits; 390 by Daniel S. Reichenbach, 16 Michael Farrell, 10 Ludea, 2 WoW Emulation Panda King, 1 Alessio Deiana. 20 commits since 2026-11-22; **v0.2.0→v0.3.0 = 220 commits** after an ~11-month gap |
| Size | 627 tracked files, 440 `.rs` files, **159,833 Rust lines**, **2,176 `#[test]`/`#[tokio::test]` attributes**, 61 `[[example]]` targets, 13 crates |
| Toolchain | Workspace `edition = "2024"`, **`rust-version = "1.98"`**, `rust-toolchain.toml` channel `1.98`; README also requires **`protoc`** and `mdbook`. This machine has `rustc 1.98.1` and `cargo 1.98.1` (no `protoc` installed) |

**Pin finding.** Pin the full SHA `5ee6193…` (= `v0.3.0` tag) — `main` moved only
to the tag last, and there is no semver-stable crates.io release to pin instead.

---

## 1. What exactly is in the workspace

### Crates (13 workspace members, `Cargo.toml` at `5ee6193`)

| Crate | Description (from its `Cargo.toml`) | What it gives |
| --- | --- | --- |
| `cascette-formats` | File format parsers and builders for NGDP/CASC | BuildConfig/CDNConfig/KeyringConfig, BPSV, BLTE, encoding table, root file (FDID/path→CKey), archive index, install/download/size/patch manifests, binary patches |
| `cascette-crypto` | Cryptographic operations for NGDP/CASC | MD5/Jenkins/murmur3, Salsa20, ARC4, TACT key store (`TactKeyStore`, hardcoded retail-era keys + provider trait), Armadillo keys |
| `cascette-protocol` | NGDP/CASC protocol: Ribbit/TACT discovery + CDN delivery | `RibbitTactClient` (HTTPS TACT v2 → HTTP v1 → Ribbit TCP fallback, caching), `CdnClient` (hosts/fallback, range requests, progress), `product_config`, endpoint parsing |
| `cascette-cache` | Multi-layer caching for NGDP/CDN content | memory/disk/WASM caches, NGDP-specific caches |
| `cascette-client-storage` | Local CASC storage implementation | IDX Journal v7, KMT, `data.NNN` archives, local headers, shmem, LRU, residency, hard link; `Installation::open(Data)` with read-by-encoding-key / path / FDID |
| `cascette-containerless` | Containerless storage backend (loose files + encrypted SQLite metadata) | modern Blizzard titles' non-CASC storage |
| `cascette-installation` | CASC installation pipeline | `InstallPipeline`, `UpdatePipeline`, `VerifyPipeline`, `RepairPipeline`, `ExtractPipeline`, manifest resolution, layout, patch, mirror |
| `cascette-maintenance` | Maintenance operations on local CASC installs | preservation, garbage collection, compaction analysis |
| `cascette-import` | Community data source integration | `WagoProvider` (`wago.tools/api/builds`, historical builds), `ListfileProvider` (`wow-listfile` release CSV), `TactKeysProvider` (`wowdev/TACTKeys`), `BlizzTrackProvider` (per-region manifests for fixed product list incl. `wowf`) |
| `cascette-metadata` | File metadata, content categorisation, TACT key orchestration | `FileDataIdService` (FDID↔path via listfile), `MetadataOrchestrator` |
| `cascette-proto` | Generated protobuf types for Agent protocol | `build.rs` calls `prost_build::compile_protos` → **needs `protoc`** |
| `cascette-agent` | Local HTTP agent service compatible with Blizzard Agent (port 1120) | binary `cascette-agent`; operations Install/Update/Repair/Verify/Uninstall/**Extract** over HTTP; SQLite state; ~30 routes |
| `cascette-ribbit` | Ribbit server (TCP v1/v2 + HTTP/HTTPS) | binary `cascette-ribbit`; serves custom builds from `builds.json` + CDN hosts |

**No `ngdp-client` crate exists in v0.3.0.** `ngdp-client` is the **old published
crate family**: crates.io `ngdp-client 0.4.3` (created 2025-06-29, updated
**2025-08-11T12:12:53Z**, description “Command-line interface for Blizzard's NGDP
with product queries, certificate management, and key operations”, `repository =
https://github.com/wowemulation-dev/cascette-rs`, rust-version 1.86), alongside
`ngdp-crypto`, `ngdp-bpsv`, `ngdp-cdn`, `ngdp-cache`, `ngdp-client`, `tact-client`,
`tact-parser`, `ribbit-client` (all max version 0.4.3, last updated 2025-08-11).
The option text's “crates incl. ngdp-client” refers to that earlier generation.

**Current crates are not on crates.io (verified 2026-12-22):**
`https://crates.io/api/v1/crates/cascette-formats` → “crate `cascette-formats`
does not exist”; crates.io search for `cascette` returns only the `ngdp-*`/`tact-*`
2025 packages. Consumption is therefore **git/path dependency or release binary**.

### Binaries and commands

| Binary | Kind | Commands/flags |
| --- | --- | --- |
| `cascette-agent` | Local HTTP server (Axum, default `127.0.0.1:1120`, fallback ports 6881-6883) | Flags: `--port`, `--db-path`, `--locale enUS`, `--show`, `--allowcommands`, `--skipupdate`, `--loglevel`, `--session`, `--patchfreq 300`, `--version-server-url`, `--bind-addr`, `--max-concurrent-versions 1`, `--request-timeout 30`, `--cdn-hosts`, `--cdn-path`, Windows service flags. HTTP ops: install/update/repair/verify/uninstall/extract via a SQLite registry + operation queue. README caveat: admin compatibility endpoints (`/admin`, `/admin_command`, `/gce_state`, `/createshortcut`) are no-op stubs; `authorization` token generated but **not enforced**; relies on loopback bind + Host/CORS checks |
| `cascette-ribbit` | Ribbit server (HTTP `127.0.0.1:8080`, TCP `127.0.0.1:1119`) | `--http-bind`, `--tcp-bind`, `--builds ./builds.json`, `--cdn-hosts cdn.arctium.tools`, `--cdn-path tpr/wow`, `--tls-cert`, `--tls-key` (mod/dev helper, not a consumer of Blizzard data) |
| Examples (61) | `cargo run -p <crate> --example <name> [args]` | Most relevant: `dump_product_info`, `build_file_tree`, `cdn_archive_sizes`, `cdn_protocol_verification`, `cdn_chain_verification` (`cascette-protocol`); `import_community_data`, `wago_verification`, `blizztrack_verification`, `listfile_name_lookup` (`cascette-import`); `extract_by_content_key`, `read_archives`, `dump_index`, `dump_build_info`, `validate_indices`, `local_verification` (`cascette-client-storage`); `install_product`, `verify_installation` (`cascette-installation`); `parse_build_config`, `blte_encoding`, `manifests`, `root_file`, `archive_index` (`cascette-formats`); `tact_keyring` (`cascette-crypto`) |

The protocol examples are the **only runnable entry point** without writing code.
The docs' own `docs/src/protocols/cdn.md` notes its Rust snippets “illustrate
concepts” and points to `cascette-protocol` for working implementations.

### Docs

`docs/src/` (mdbook, served at readthedocs): `products.md` (product codes incl.
`wowf` → `_forever_`, product-tag mapping, `bts` launcher resolution),
`protocols/cdn.md` (TACT v2 URL scheme, config vs data vs patch namespaces,
`Path` vs `ProductPath`, community mirrors `archive.wow.tools`, `casc.wago.tools`,
`cdn.arctium.tools`), `protocols/ribbit.md` + `ribbit-server.md`,
`client/local-storage.md` (Data/ layout, IDX v7 9-byte EKeys, KMT, 30-byte local
headers, shmem, residency), `client/caching.md`, `client/agent.md`,
`formats/*` (config, root, install, download, encoding, archives, patch, tvfs,
bpsv, size-manifest, format transitions), `compression/blte.md`, `encryption/salsa20.md`,
`operations/{mirroring,launcher-install,references}.md`, `development/*`.
The repo also carries **`AGENTS.md` (26 KB)** and **`PROMPT.md` (39 KB)** — coding-
agent instructions/feature prompts committed as project docs.

---

## 2. Licence, attribution obligations, liveness, toolchain

**Licence (read at `5ee6193`).** Root has **two** files: `LICENSE-MIT`
(“Copyright (c) 2023-2026 Daniel S. Reichenbach and WoW Emulation Contributors”)
and `LICENSE-APACHE`; workspace `Cargo.toml`: `license = "MIT OR Apache-2.0"`;
README: “dual-licensed … you may choose to use either license at your option.”
There is **no `NOTICE` file**. GitHub API reports `apache-2.0` only.

*Correction to the landscape table:* the row said “Apache-2.0 (API; README badges
Apache-2.0 + MIT)”; the repo is explicitly **MIT OR Apache-2.0** with both licence
texts present (the API just picks one).

**Obligations for us** (factual summary, not legal advice):

- Both licences are compatible with our AGPL-3.0 project. Pick **Apache-2.0**
  (includes an express patent grant; requires retaining `LICENSE-APACHE` and any
  notices, and stating changes) or **MIT** (give credit `Daniel S. Reichenbach and
  WoW Emulation Contributors`, include the copyright + permission text).
- Obligations attach to **distributing the code/binaries or linking crates into
  our toolkit**. Merely reading the docs, or calling Blizzard's CDN directly with
  our own 20-line fetcher, copies nothing and triggers nothing.
- If we ever vendor a pin or add a git dependency, add a `THIRD_PARTY-NOTICES.md`
  entry: project name, URL, licence (MIT OR Apache-2.0), copyright line, pinned
  commit `5ee6193…` (2026-12-20), and a note if modified. (House rule: no data in
  git; the crate code is not Blizzard data.)

**Liveness.** Last release `v0.3.0` 2026-12-19 (published 23:32Z), last commit
2026-12-20 06:01 +0700, `pushed_at` 2026-12-19T23:18Z — actively released at the
access date. But cadence is bursty: `v0.1.0`/`v0.2.0` in Jan 2026, then nothing
visible until a 220-commit `v0.3.0` in Dec 2026. Maintainer count is effectively
one (390/419 commits); README says: “This is currently a nights-and-weekends
effort by one person.” 24 stars, 6 forks, 1 open issue.

**Toolchain requirement.** **Rust 1.98** (workspace `rust-version`, toolchain
file channel `1.98`; edition 2024) — current stable here (1.98.1) satisfies it.
Full workspace build needs **`protoc`** (`cascette-proto/build.rs` via
`prost-build`; `cascette-installation` depends on `cascette-proto`, so the
install/agent crates need it). **`cascette-protocol` does not depend on
`cascette-proto`** and built/ran here with only cargo. Docs say `mise install`
pins rust/protoc/mdbook. The repo ships prebuilt `cascette-agent`/`cascette-ribbit`
binaries per release.

**What we actually ran (2026-12-22, local):**
`RUSTUP_TOOLCHAIN=1.98.1 cargo run -p cascette-protocol --example dump_product_info
-- wowf us` → compiled from the pinned checkout and printed live data (below).

---

## 3. Era/format fit for WoW: Forever 1.60.1

**The client is modern NGDP/TACT + CASC v7 + DB2 (WDC) + BLTE.** cascette-rs
implements the transport/storage layer for this exact stack (it handles `wowf`
explicitly; CHANGELOG v0.3.0: “support for the `wowf` … product code. `wowf` maps
to the `wow` product tag, the BlizzTrack provider fetches its builds, and process
detection uses `Wow.exe`/`WoW`/`WoW-x86_64`”; docs `products.md` lists
`wowf | World of Warcraft: Forever | _forever_`). It does **not** parse DB2/WDC
tables, DBCache, or BLP.

### 3.1 Live probes (2026-12-22, no key, no token, plain `curl`)

| Endpoint / file | Result (seen) |
| --- | --- |
| `https://us.version.battle.net/v2/summary` | HTTP 200, BPSV `Product!STRING:0|Seqn!DEC:4|Flags!STRING:0`, `## seqn = 4206531`, **1,328 product rows**. One `wowf` pair: `wowf|4019540|cdn` and `wowf|4204291|` |
| `https://us.version.battle.net/v2/products/wowf/versions` | HTTP 200; 5 region rows (us/eu/cn/kr/tw) all identical: `BuildId 71542`, `VersionsName 1.60.1.71542`, `BuildConfig 8974db196b2e67b4609f41ce1a88f552`, `CDNConfig 923911cd4be5bfb5bda70fb7d1faef6d`, `KeyRing` **empty**, `ProductConfig 0d21f2f209a32c57f8c9b838cb35fd0a`. Matches our export `_meta.build_key=8974db19…` exactly |
| `https://us.version.battle.net/v2/products/wow_classic_beta/versions` | HTTP 200; 5 rows: `BuildId 71567`, `VersionsName 1.60.2.71567`, `BuildConfig 9014e1bae2db2fbab584501f1ad5e600` — **matches our PTR probe export `build_key` exactly**. So the Forever **beta/PTR channel product is `wow_classic_beta`**, not a `wowf` variant |
| `…/v2/products/wow_beta/versions` | 12.0.1.66220 (retail beta — different product) |
| `…/v2/products/wow_classic_ptr/versions` | 5.5.4.67849 (Classic progression PTR — not Forever) |
| `…/v2/products/wow_classic_era_beta/versions` | “No matched data for selector …” though present in summary |
| `https://us.version.battle.net/v2/products/wowf/cdns` | 5 rows (us/eu/cn/kr/tw); `Path = tpr/wow`; us hosts `level3.blizzard.com us.cdn.blizzard.com`; `ConfigPath = tpr/configs/data` |
| `https://level3.blizzard.com/tpr/configs/data/0d/21/0d21f2f209a32c57f8c9b838cb35fd0a` (ProductConfig) | JSON: `product: wowf`, `shared_container_default_subfolder: _forever_`, `launcher_install_info: {bootstrapper_product: bts, bootstrapper_branch: launcher, product_tag: wow}`, 10 locales, `update_method: ngdp`, `formats`/titles |
| `https://level3.blizzard.com/tpr/wow/config/89/74/8974db196b2e67b4609f41ce1a88f552` (BuildConfig) | 59,604 B, 1,190 lines: `build-name = WOW-71542patch1.60.1_Retail`, `build-uid = wowf`, `build-product = WoW`, `client-version = 3.12.0`, `root = 68e9966c7dfd8acd18bca499f7770ebb`, `encoding = bfdc2d22… 75a61b19…` (`encoding-size = 141591768 141286089`), `install`, `download`, `size`, `patch-index`, `vfs-1..N` |
| `https://level3.blizzard.com/tpr/wow/config/92/39/923911cd4be5bfb5bda70fb7d1faef6d` (CDNConfig) | 59,458 B: **1,425 data archives**, 80 patch archives, `archive-group`, `file-index = 74607f73…` (527,388 B), `patch-file-index` |
| `http://us.patch.battle.net:1119/v1/products/wowf/versions` | HTTP 404 — the legacy HTTP v1 host no longer serves this path; **use HTTPS v2** (the library's `RibbitTactClient` maps `v1/products/...` → `/v2/products/...` and ran successfully, which is why the example works) |
| `https://wago.tools/api/builds?product=wowf` | HTTP 200 JSON (community history provider used by `cascette-import`'s `WagoProvider`; fields `product, version, created_at, build_config, product_config, cdn_config, is_bgdl`) |
| `https://us.version.battle.net/v2/products/summary` | HTTP 404 (the alternate path the client falls back to only where deployed) |

The `dump_product_info -- wowf us` example output matched: found 5 regions,
1.60.1.71542, build config downloaded (59,604 B), CDN config (59,458 B), 1,425
archives, endpoint list, “To extract files from this build: … root → CKey →
encoding → EKey → archive”.

### 3.2 Which products/versions can it list from the CDN without a key?

- **Products:** all 1,328 rows of `/v2/summary` — no auth, no key, no token (a
  plain GET). The library exposes this via `RibbitTactClient::query("v1/summary")`
  (mapped to `/v2/summary`; unit-tested in `client/tact.rs`); there is no typed
  `list_products()` helper — the caller parses the BPSV.
- **Versions:** the **current** version manifest per product
  (`/v2/products/{product}/versions`), i.e. current BuildId/BuildConfig/CDNConfig/
  VersionsName/ProductConfig per region. **The Blizzard CDN does not list
  historical builds** — only the current row per region. Historical build lists
  come from community providers in `cascette-import`: `wago.tools/api/builds`
  (verified 200; `WagoProvider`, keyed by product incl. `wowf`/`wow_classic_beta`)
  or BlizzTrack (`BlizzTrackProvider`, fixed product list incl. `wowf`).
- For Forever: `wowf` (live 1.60.1.71542) and `wow_classic_beta` (beta/PTR
  1.60.2.71567) are both in the summary and both return versions without a key.
  There is **no** `wowf_beta`/`wowf_ptr`/`wowf-ptr` row.

### 3.3 Can it fetch a build's files by FileDataID / key, and does that need keys?

- **Fetch by key: yes, no CDN API key, no product key.** The flow is
  BuildConfig/CDNConfig (config namespace) → encoding table (EKey in BuildConfig)
  → root (CKey in BuildConfig; EKey resolved via encoding) → archives/loose files
  in `data/` by **encoding key** at `{host}/{path}/{config|data|patch}/{h[0:2]}/{h[2:4]}/{hash}`.
  `CdnClient` handles hosts, fallback, range requests, hash verification,
  progress. All probes above were anonymous GETs.
- **Encryption keys (TACT keys) are separate from CDN access.** They are needed
  only to *decrypt encrypted BLTE chunks* (Salsa20/ARC4 `TactKeyProvider`).
  `cascette-crypto` has a hardcoded `TactKeyStore` (retail-era keys: BfA,
  Shadowlands, The War Within) and `cascette-import::tactkeys` can download
  `wowdev/TACTKeys`. Note wowf 1.60.1.71542's versions row has an **empty
  `KeyRing`** column; the build config also has no `keyring` field. Our own
  exports show some DB2 tables still carry encrypted sections (Era export added
  10 client keys; 71542 export used the embedded community-key snapshot), so
  key coverage for 71542 specifically is a `forever-db` concern, not a CDN-access
  gate. Exact 71542 key coverage was not re-measured here.
- **By FileDataID: supported by the format layer.** `cascette-formats::root`
  parses root files with FDID entries and exposes `resolve(fdid, locale, content)`
  / lookups (`src/root/entry.rs`); `cascette-client-storage::Installation::read_file_by_fdid`
  and the resolver chain exist; `cascette-metadata::FileDataIdService` maps
  FDID↔path from the community listfile (names are *not* in Blizzard's data;
  `ListfileProvider` downloads `github.com/wowdev/wow-listfile` CSV). To fetch by
  FDID from the CDN you still need root + encoding + the archive/loose file
  (root and encoding are fetched by their own keys from the build config).
  *Not independently verified here:* how many FDIDs the 71542 root actually
  indexes — doing that needs the encoding table (141 MB) downloaded; mark as
  expected-by-format, unmeasured.

### 3.4 Can it read the LOCAL client `Data/` incl. `DBCache.bin`?

- **Local CASC storage: yes at the library level.** `Installation::open(<install>/Data)`
  reads `.idx` (IDX Journal v7, little-endian, 18-byte entries keyed by 9-byte
  truncated *encoding* keys), KMT, `data.NNN` archives + 30-byte local headers,
  and decodes BLTE; `read_file_by_encoding_key_with_keys` supports TACT key
  decryption; `resolver` supports path/FDID after `load_root_file()` /
  `load_encoding_file()`. Examples: `dump_index`, `dump_segments`, `read_archives`,
  `dump_local_headers`, `extract_by_content_key`, `local_verification`.
  No local WoW install exists on this machine to test against (searched `Data/`,
  `.idx`, `DBCache.bin` under `/home/ian` — none; the Forever work here only has
  exports and the `~/.cache/forever-db/cdn` CDN cache).
- **Defect at HEAD in the high-level path (must know).**
  `cascette-client-storage/src/installation.rs` documents:
  “WARNING: Local `.idx` files are actually keyed by ENCODING keys (truncated to
  9 bytes), not content keys. This method is provided for backward compatibility
  but may not find files. Use `read_file_by_encoding_key()` for reliable local
  storage access.”
  Yet `read_file_by_content_key` (line ~115) searches local indices by
  `content_key`; `read_file_by_path` (line ~393) and `read_file_by_fdid`
  (line ~427) both call it; and **`cascette-installation/src/extract.rs`
  (`ExtractPipeline`) calls `installation.read_file_by_content_key(&entry.content_key)`**
  for every install-manifest entry. `index/mod.rs::lookup_by_content_key` repeats
  the same warning and hashes the first 9 bytes of the content key. So as shipped
  (v0.3.0/HEAD) the **extract pipeline will generally not find locally stored
  files** unless a first-9-byte collision happens. A caller must instead resolve
  CKey→EKey (via the encoding file) and use `read_file_by_encoding_key_with_keys`.
  Unit tests pass because they build index fixtures keyed the way the test
  expects; this is a code-path mismatch, not a guess.
- Additionally, `ExtractPipeline::run` takes an `InstallManifest` supplied by the
  caller, and the agent resolves manifests **from the CDN** (it needs stored
  build/CDN config hashes in its product registry: “install first”); it does not
  read an install manifest from the local install.
- **`DBCache.bin`: NOT supported.** The only occurrence in the whole repo is a
  glossary line in `docs/src/README.md` (“**DBCache** - Hotfix database cache
  (`Cache/ADB/*.bin`)”). No parser, no reader, no reference in `cascette-*` code.
  Our local hotfix export (1,980,985 base rows + 2,007,670 rows with
  `_hotfixes`, 172,532 hotfix entries) must stay on `forever-db`.
- **DB2/WDC: NOT supported** (README; no `db2`/`wdc` module anywhere). So even a
  perfect CASC read gives bytes, not tables.

---

## 4. Concrete Notthott uses (effort + replaces what?)

Reference: `docs/evidence/TOOLS-LANDSCAPE.md` inventory row cascette-rs (line 67), shortlist
item 5 (§3), and the neighbours cascette-py (68), TACTSharp (74), CascLib (76).
Our current paths: forever-db v0.2.0 local export + `DBCache.bin`; forever-db
`export --cdn` for build-only CDN exports (first run ~300 MB of encoding, root,
archive indices, DB2 files; cache under `$XDG_CACHE_HOME/forever-db/cdn`; the
`~/.cache/forever-db/cdn` here is 302 MB); watcher card `t_aeda4c65`.

### (a) Build viewer / watcher source (`t_aeda4c65`) — **useful as verified source, not as a dependency**

- **What it proves:** the live source is `https://us.version.battle.net/v2/products/wowf/versions`
  (BPSV; field `VersionsName` = `1.60.1.71542`, `BuildId` = `71542`,
  `BuildConfig` = `8974db19…`; us row); the PTR/beta companion is
  `wow_classic_beta` → `1.60.2.71567` / `9014e1ba…`. Product existence check:
  `https://us.version.battle.net/v2/summary` (1,328 rows). No key/UA/token needed
  (we fetched with plain `curl`; the Rust example also works unauthenticated).
- **What it adds beyond that:** typed BPSV parsing, retries, endpoint fallback,
  and `cascette-import`'s `WagoProvider`/`BlizzTrackProvider` for *historical*
  build lists. That is only needed if the watcher later wants build history or
  CDN configs, not for "current build changed?" polling.
- **Effort / recommendation:** **0 for the watcher** — keep it stdlib Python
  (`urllib` GET + split the BPSV lines on `|`; the file is a header line, a
  `## seqn` line, then rows). Citing cascette-rs in `BUILD-WATCH.md` as the
  reference implementation is honest and enough. Only if we wanted a Rust
  watcher would this be S (~half day: git dep + tiny bin), and then cron needs
  cargo/rustup at run time — worse than Python for this.
- **Replaces:** nothing we have; it validates the URL/product names the watcher
  card must use (and corrects any assumption that `wow_classic_beta` is only
  "Classic betas": it is currently the Forever 1.60.2 channel; `wow_classic_era_beta`
  has no data).

### (b) Build download for the CDN export path — **does not replace `forever-db`; possible low-level fallback**

- Our extractor is `forever-db v0.2.0` (`export --cdn [--product --region
  --build-config]`): it already does version-manifest discovery, downloads
  encoding/root/indexes/DB2 files, applies WDC definitions (embedded or generated
  from WoWDBDefs via `defs update --cdn`) and community TACT keys, and writes the
  SQLite with `_meta`/`_columns`/`_tables`/`_hotfixes` (1,161 tables at 71542;
  Era export 967 ok in ~6 s after ~13 s defs generation).
- cascette-rs gives the **download half only**: build/CDN configs, encoding, root,
  archive enumeration (`build_file_tree`), fetch by key/FDID, a `Mirror` pipeline
  in `cascette-installation`, and `wago`/`blizztrack` build history. It has **no
  DB2 decode, no DBD application, no `_columns`/`_tables`, no TACT key coverage
  for Forever verified**. To replace forever-db you would still write the DB2
  parser + definitions layer (M–L, weeks; and `forever-db` already embeds the
  WDC/DBD code).
- **Effort:** L to replace; S to use as a diagnostic (e.g. `build_file_tree
  -- wowf us --paths` to list every tracked file/URL for a build — but note it
  downloads all 1,425 archive indices ~ hundreds of MB; not for cron).
- **Replaces:** nothing; keep forever-db as the CDN exporter. Possible niche:
  if forever-db's Go NGDP client ever fails on a new build (format transition, e.g. new BLTE/encoding variant), cascette-rs `v0.3.0` is the
  better-tested reference to debug or mirror with.

### (c) Local-install extraction path (forever-db local export + `DBCache.bin`) — **no replacement today**

- Current path: `forever-db export --dir <wow>` reads the local CASC, decodes
  DB2, applies `DBCache.bin` (ours: 1,980,985 base rows; hotfix export 2,007,670
  rows / 172,532 `_hotfixes`, 8.87 s), writes 1,161-table SQLite.
- cascette-rs: reads local CASC bytes at the library level (IDX v7/KMT/archives),
  but (1) no DB2 decode; (2) no `DBCache.bin`; (3) the shipped `ExtractPipeline`
  calls the content-key lookup that the crate itself warns is unreliable on
  local indices (§3.4); (4) no CLI — you write Rust against the crates or run
  the `cascette-agent` HTTP extract op (which itself needs a manifest from the
  CDN and a registered product). Net: **cannot accomplish our local export**.
- **Effort:** M just to get *file* extraction working around the defect (own
  EKey resolution + `read_file_by_encoding_key_with_keys` + parsed manifest);
  L to match table decoding; **0 value** since forever-db already does all of it.
- **Replaces:** nothing. Only conceivable use is as a cross-check of local CASC
  integrity (verify/repair) if we ever had a corrupt install — not a current
  need.

### (d) Icons / BLP / other media — **no**

- No BLP, PNG, M2/WMO, ADT or image code in the workspace (that is sibling
  `warcraft-rs`, MPQ/DBC/BLP 1.12.1–5.4.8 per landscape). It can fetch arbitrary
  client files by FDID/key and extract archives, but our icon sidecar already
  reads the local CASC with its own tool; decoding still needs a BLP decoder.
- **Effort:** M+ and a separate dependency for no gain. **Replaces:** nothing.

**Summary table**

| Use | Verdict | Effort | Replaces today? |
| --- | --- | --- | --- |
| (a) watcher/build viewer source | Use its **verified endpoints**; no dependency | 0 (stdlib fetch) or S for Rust watcher | Nothing — validates `wowf` + `wow_classic_beta` + URLs for `t_aeda4c65` |
| (b) CDN export | Not a replacement; fallback/diagnostic | L to replace; S for mirror/file-tree | Nothing — keep forever-db `export --cdn` |
| (c) local install extraction | Not usable for our export (no DB2, no DBCache, extract bug) | M/L for less capability | Nothing — keep forever-db local export |
| (d) icons/media | Ignore (no BLP) | M+ | Nothing |

---

## 5. Risks, limits, verdict, smallest first step

**Risks / limits**

1. **Not a CLI.** Only `cascette-agent` (HTTP service) and `cascette-ribbit`
   (server). Using the NGDP client means writing Rust (git dependency, no
   crates.io release) or invoking one of 61 examples — awkward for a small
   cron watcher; fine for a deliberate Rust tool.
2. **No current crates.io publication.** `cascette-*` fail on crates.io; the
   `ngdp-*`/`tact-*` 0.4.3 packages (2025-08-11, rust 1.86) are the old family and
   do not match this workspace. Pin a git SHA (`5ee6193…`), expect `Cargo.lock`
   churn, vendor if we need reproducibility.
3. **Toolchain weight.** MSRV Rust 1.98 / edition 2024; full workspace needs
   `protoc` (prost-build) and `mdbook`; `rustup` tried to download components
   here. Protocol examples build with cargo alone (verified).
4. **Single-maintainer, bursty cadence, AI-authored docs.** README: nights-and-
   weekends by one person; 390/419 commits one author; v0.2→v0.3 gap ~11 months
   then 220 commits; repo commits `AGENTS.md` (26 KB) + `PROMPT.md` (39 KB).
   160k Rust LOC with 2,176 tests and CI is substantial, but 0.x and one
   maintainer means API churn and bug risk.
5. **Documented-untested states.** README: “Full installs against a live CDN are
   manual verification examples”; Windows shared memory not implemented; WASM
   compiles but browser backends have no CI tests; agent `authorization` token not
   enforced; admin endpoints are no-ops.
6. **Local extraction defect at HEAD** (§3.4): `ExtractPipeline` and
   `read_file_by_path/fdid` route through the content-key lookup that the crate
   itself warns is wrong for local `.idx` (encoding-key keyed). Any local-read
   adoption must use `read_file_by_encoding_key_with_keys` and resolve CKey→EKey
   itself, or wait for an upstream fix.
7. **No `DBCache.bin`, no DB2/WDC, no BLP.** Hotfix extraction and table decoding
   stay in `forever-db`.
8. **Network cost.** The CDN has no auth/API key and our probes saw normal HTTP
   200s (no rate-limit headers observed), but unlocking a build's file graph means
   downloading the encoding table (141 MB for 71542) and archive indices; be
   polite (cache, no tight polling loops, one GET per poll for the watcher).
9. **Wrong product is easy to pick.** `wow_classic_beta` is currently Forever
   1.60.2.71567, but its name suggests Classic; `wow_classic_era_beta` is listed
   in the summary yet returns no data; `wow_classic_ptr` is 5.5.4. Always key off
   the `VersionsName`/`BuildConfig` match, not the product name alone.
10. **Licence/attribution** is easy (MIT OR Apache-2.0, AGPL-compatible) but if we
    ever vendor/link, add the `THIRD_PARTY-NOTICES.md` entry and pick one licence.

**Verdict: ignore as a dependency (reference-only)** for Notthott today.
- Do **not** add a Rust dependency, do **not** vendor code, do **not** change the
  watcher or exporters.
- **Do** treat it as the authoritative reference for the live CDN endpoints and
  product codes, and as the named fallback if `forever-db`'s CDN path breaks on
  a future build (e.g. format transition) — its `build_file_tree`/`dump_product_info`
  examples and `CdnClient` are the debugger's tool.
- Revisit only if (i) we need a Rust NGDP tool (e.g. a fast file mirror or local
  CASC verify/repair), or (ii) upstream fixes the local-extract path and we want
  independent local CASC reads alongside forever-db. Neither is a current need.

**Smallest first step if we ever adopt (consume):** pin
`wowemulation-dev/cascette-rs@5ee61938494e0f7781e2f09e7b70b9d43db503af` (v0.3.0)
as a git/path dependency outside the main toolkit; build only `cascette-protocol`;
run `dump_product_info -- wowf us` and `dump_product_info -- wow_classic_beta us`
as an out-of-cron diagnostic and diff its `VersionsName`/`BuildConfig` against the
watcher's BPSV parse. That is ~1 hour, touches no data pipeline, and tests the
only integration point we would actually use.

---

## 6. Out of scope

- No code, dependency, vendored crate, binary or data committed; no changes to
  `PLAN.md`, `docs/evidence/TOOLS-LANDSCAPE.md`, the watcher card's files, or `THIRD_PARTY-NOTICES.md`.
- No local WoW install was available on this machine, so the local-CASC read path
  was verified by code inspection only (§3.4 defect is cited from the source's own
  warnings and call graph, not executed against an install).
- No real `cascette-agent`/`cascette-ribbit` build or run (needs `protoc`), no
  `install`/`update`/`extract` run; only `cascette-protocol`'s example was built
  and executed.
- No DB2 decoding, no `DBCache.bin`, no BLP; no evaluation of `cascette-py`,
  TACTSharp, CascLib or `warcraft-rs` (other landscape rows).
- No legal advice beyond the licence facts in §2; no Blizzard ToS/rights
  discussion (owner decisions recorded elsewhere).

## 7. Open decisions

1. **Watcher source wording:** `BUILD-WATCH.md` should name
   `https://us.version.battle.net/v2/products/wowf/versions` (field
   `VersionsName`/`BuildId`, us row) and `wow_classic_beta` as the beta/PTR
   channel; do we also watch `wow_classic_beta` in the same script or live only?
   (Card `t_aeda4c65` scope is live; PTR is a separate namespace.)
2. **Historical build lists:** rely on `wago.tools/api/builds` (community, no
   stated licence) or BlizzTrack if "what changed between builds" needs history —
   or stay current-only from Blizzard's manifest.
3. **If a future build breaks forever-db's CDN client:** do we debug with
   cascette-rs examples (Rust 1.98 + protoc on the build host) or fall back to
   wago.tools CSVs? Decide when it happens; no action now.
4. **Attribution pre-registration:** add a `THIRD_PARTY-NOTICES.md` note only if
   we vendor/link; if we merely cite endpoints in build docs, no notice is
   required (current plan: no notice).

---

## Sources & reproducibility (accessed 2026-12-22, ~19:30–20:10 UTC)

- Repo: <https://github.com/wowemulation-dev/cascette-rs>; clone at
  `/home/ian/notthott-external/cascette-rs`, `git rev-parse HEAD` =
  `5ee61938494e0f7781e2f09e7b70b9d43db503af` (= `v0.3.0`); files read there:
  `Cargo.toml`, `README.md`, `CHANGELOG.md`, `AGENTS.md`, `PROMPT.md`,
  `LICENSE-MIT`, `LICENSE-APACHE`, `rust-toolchain.toml`, `.mise.toml`,
  `crates/*/Cargo.toml`, `crates/cascette-protocol/src/{lib.rs,client/tact.rs}`,
  `crates/cascette-protocol/examples/{dump_product_info,build_file_tree}.rs`,
  `crates/cascette-client-storage/src/{installation.rs,index/mod.rs,resolver.rs}`,
  `crates/cascette-installation/src/{lib.rs,extract.rs,config.rs,pipeline/manifests.rs,pipeline/install.rs}`,
  `crates/cascette-import/src/{lib.rs,wago.rs,blizztrack.rs,listfile.rs,tactkeys.rs}`,
  `crates/cascette-crypto/src/keys.rs`, `crates/cascette-metadata/src/lib.rs`,
  `crates/cascette-agent/src/{config.rs,executor/extract.rs,models/operation.rs}`,
  `crates/cascette-ribbit/src/config.rs`, `docs/src/**` (products, protocols/cdn,
  client/local-storage).
- GitHub API: `https://api.github.com/repos/wowemulation-dev/cascette-rs`,
  `/releases?per_page=10` (2026-12-22).
- crates.io API (UA set): `https://crates.io/api/v1/crates/cascette-formats`
  (error: does not exist), `/crates/ngdp-client` (0.4.3, 2025-08-11, repository
  field → cascette-rs), `/crates?q=cascette` (2026-12-22).
- Live CDN probes (`curl`, no auth): `https://us.version.battle.net/v2/summary`
  (1,328 rows), `/v2/products/{wowf,wow_classic_beta,wow_beta,wow_classic_ptr,
  wow_classic_era_beta}/versions`, `/v2/products/wowf/cdns`,
  `https://level3.blizzard.com/tpr/configs/data/0d/21/0d21f2f209a32c57f8c9b838cb35fd0a`,
  `…/tpr/wow/config/89/74/8974db196b2e67b4609f41ce1a88f552`,
  `…/tpr/wow/config/92/39/923911cd4be5bfb5bda70fb7d1faef6d`,
  `http://us.patch.battle.net:1119/v1/products/wowf/versions` (404),
  `https://wago.tools/api/builds?product=wowf` (200).
- Release asset check: `cascette-v0.3.0-x86_64-unknown-linux-gnu.tar.gz` (10,196,307 B)
  `tar tzf` → `cascette-ribbit`, `cascette-agent`.
- Local run: `RUSTUP_TOOLCHAIN=1.98.1 cargo run -p cascette-protocol --example
  dump_product_info -- wowf us` (built from pin, 2026-12-22) — output: 5 regions,
  1.60.1.71542, BuildConfig `8974db19…`, CDNConfig `923911cd…`, 59,604 B build
  config, 59,458 B CDN config, 1,425 archives, 80 patch archives, CDN path
  `tpr/wow`, 2 official hosts + 3 community mirrors.
- Readthedocs: <https://cascette-rs.readthedocs.io/en/latest/> (HTTP 200, title
  “Introduction - cascette-rs”).
- Our baseline: `docs/evidence/TOOLS-LANDSCAPE.md` rows cascette-rs/cascette-py/TACTSharp/
  CascLib/wago.tools and shortlist §3 item 5; `docs/evidence/CLASSIC-ERA-EXPORT.md` §Method
  (forever-db CDN export); `CLIENT-COVERAGE.md` and
  `/home/ian/wowf-ptr-1.60.2/src/forever-db/README.md` (local vs CDN export,
  `DBCache.bin`, cache size), `~/.cache/forever-db/cdn` (302 MB); cards
  `t_aeda4c65` (watcher) and `t_bf9ea66d`/`t_b95976f5` (export `_meta` pins).
