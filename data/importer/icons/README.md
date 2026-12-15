# The BLP → PNG icon decoder

`decode_blp.js` turns one game client icon — the BLP2 bytes `forge gamedata
file` writes out of the CASC storage — into a PNG, one Node process for a
whole batch. `data/importer/scripts/client_icons.py` owns the cache, batches
the work and writes the manifest this script reads; this file never decides
where a file lives.

## Setup (host state, once per checkout)

    cd data/importer/icons
    npm install --omit=dev

`node_modules/` is gitignored host state, like the polestar clone and the
Rust `target/` trees: it is never committed and never served.

## Attribution (founding intent: attribution is a deliverable)

- [`@wowserhq/format` 0.28.0](https://github.com/wowserhq/format) — MIT
  licence. Reads the BLP2 container and expands DXT1/DXT5 pixels. It was
  measured against a hand-written decoder and won on 1-bit alpha in DXT1
  three-colour mode and on 5:6:5 colour expansion; it is a dependency of the
  decode step, pinned exactly in `package.json` and `package-lock.json`.
- The decoded pixels are **Blizzard's art**, extracted from the game client
  the host has installed. Display-only: the PNGs land in the gitignored
  client-tables cache and the rendered `site/dist`, are never committed, and
  are never redistributed. `testing/vendor_gate.py` fails the build if
  client art ever becomes tracked.

Nothing here runs at serve time: the site is pre-generated static pages, and
the icons are plain files in the rendered tree.
