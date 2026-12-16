# The BLP → PNG icon decoder

`data/blp-decode` (a bin crate in the `data/` Cargo workspace) turns one game
client icon — the BLP2 bytes `forge gamedata file` writes out of the CASC
storage — into a PNG, one process for a whole batch.
`data/importer/scripts/client_icons.py` owns the cache, batches the work and
writes the manifest this binary reads; the decoder never decides where a file
lives.

## Setup (host state, once per checkout)

The crate builds against the vendored warcraft-rs `wow-blp` crate, pinned at
commit `8b73333eae1d5ec568ea9d6d5c20e4c1edfc3588` in `vendor/MANIFEST.json`.
The clone lives host-local under `wow-sync/clones/warcraft-rs` (gitignored,
like every clone home; CI materializes it at the pinned commit before the
data workspace builds):

    git clone https://github.com/wowemulation-dev/warcraft-rs \
        wow-sync/clones/warcraft-rs
    git -C wow-sync/clones/warcraft-rs checkout \
        8b73333eae1d5ec568ea9d6d5c20e4c1edfc3588
    cargo build --release -p blp-decode   # in data/

`client_icons.py` then resolves the binary FORGE-style: `--decoder PATH`,
`NOTTHOTT_BLP_DECODE`, or `blp-decode` on PATH. There is no Node, no
`npm install`, no `node_modules` — the Rust `target/` tree is the only
build state, and it is never committed and never served.

## Attribution (founding intent: attribution is a deliverable)

- [warcraft-rs](https://github.com/wowemulation-dev/warcraft-rs) — the
  `wow-blp` crate (0.7.0), MIT OR Apache-2.0 dual licence. Reads the BLP2
  container and expands DXT1/DXT5 pixels. Vendored at the pinned commit
  (path, pin and licence recorded in `vendor/MANIFEST.json`; provenance and
  pin rationale in `data/blp-decode/NOTICE`). It replaced
  `@wowserhq/format` 0.28.0 (MIT), which is gone with the Node runtime; the
  swap's acceptance gate was a byte-for-byte `cmp` of every PNG the old and
  new decoders produce over the full pinned icon set.
- The decoded pixels are **Blizzard's art**, extracted from the game client
  the host has installed. Display-only: the PNGs land in the gitignored
  client-tables cache and the rendered `site/dist`, are never committed, and
  are never redistributed. `testing/vendor_gate.py` fails the build if
  client art ever becomes tracked.

Nothing here runs at serve time: the site is pre-generated static pages, and
the icons are plain files in the rendered tree.
