# Vendor swap: the BLP icon decoder is Rust now — blp-decode on the vendored warcraft-rs blp crate, Node gone (t_6c7bd1e3)

Changed:

- `data/blp-decode/` — new bin crate in the data Cargo workspace: same CLI
  shape as the Node decoder it replaces (`--manifest <batch>.json` in, PNGs
  out atomically via `.part` + rename, one JSON report line, exit 0/1/2), the
  same hand-rolled PNG shape (8-bit RGBA, filter `none`, one IDAT, zlib
  level 9). Builds on the vendored `wow-blp` 0.7.0 crate by path dependency.
- `vendor/MANIFEST.json` — new `warcraft-rs` clone entry, pinned at
  `8b73333eae1d5ec568ea9d6d5c20e4c1edfc3588` (MIT OR Apache-2.0). Pinned
  there rather than main's `d1b1a692` because upstream bumped its MSRV to
  rustc 1.98, above this host's and CI's toolchain; the DXT1/DXT5 decode
  path is byte-identical between the two revisions (verified by diff).
  Existing pins untouched (pure manifest insertion; vendor gate green).
- `data/importer/scripts/client_icons.py` — the exporter now resolves the
  decoder FORGE-style (`--decoder PATH` > `NOTTHOTT_BLP_DECODE` >
  `blp-decode` on PATH; never a tree-relative hardcode) and `source.json`
  names `wow-blp 0.7.0` as the decoder.
- `.github/workflows/ci.yml` — CI materializes the warcraft-rs clone at
  the manifest's pinned commit before the data workspace builds, and
  refuses a checkout that is not exactly that revision.
- `testing/client_art_gate.py` — the `icon-decoder-attributed` rule now
  demands the new attribution trail (`data/blp-decode/NOTICE`: upstream,
  pinned commit, dual licence, manifest pointer; README: warcraft-rs
  attribution plus Blizzard display-only posture). All 4 self-test plants
  still die by name.

Removed:

- `data/importer/icons/decode_blp.js`, `package.json`,
  `package-lock.json` — the Node runtime is gone from the icon pipeline;
  no `npm install`, no `node_modules`. (`data/importer/icons/README.md`
  documents the cargo build instead.)

Accepted, with proof:

- The swap's gate is byte equality, not visual similarity: the old (Node
  @wowserhq/format) and new (Rust wow-blp) decoders were run over the same
  freshly-extracted BLPs for every readable icon of the pinned set (build
  1.60.1.71427: 3,377 PNGs) and every pair `cmp`'d byte-for-byte. Result:
  **3,377 / 3,377 byte-identical** — old-vs-new, old-vs-cache, and
  new-vs-cache all match exactly (the decompressed RGBA scanlines are the
  same for every icon, so the DXT1 1-bit-alpha and DXT5 alpha-interpolation
  conventions carry over unchanged). Evidence in the PR body.
