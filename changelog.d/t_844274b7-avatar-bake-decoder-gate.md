### Added

- **The avatar bake is decoder-proofing-gated in CI.** `testing/avatar_gate.py`
  is a two-rule gate: `avatar-npm-free` refuses any `@wowserhq/format` /
  `WOWSER_FORMAT` / `decode_blp.js` / `node_modules` token under `wow-sync/`
  (the npm decoder the bake used to inherit both BLP decode and M2/SKIN
  geometry from was deleted when the icon decoder moved to Rust), and
  `avatar-renderer-green` runs `render_bust.js --self-test` (the camera) and
  `m2parse.js --self-test` (synthetic M2/skin geometry **plus a synthetic BLP
  decoded through the real Rust `blp-decode` bin**). The `contract` job runs
  both the plain gate and `--self-test` with `NOTTHOTT_BLP_DECODE` pointed at
  the bin the rust-workspace step just built, so a future decoder deletion
  fails CI by name instead of silently under the bake. Every rule carries a
  planted defect in `--self-test` that must turn the gate red; a missing
  `blp-decode` bin reds `avatar-renderer-green` outright.

### Accepted, with proof

- **The repoint is pixel-exact.** The full 100-bust bake (200 PNGs at 44 px
  and 2×) was run twice — once on the pre-repoint tree (commit `9a2af074`,
  whose `render_bust.js` still decodes via the npm `@wowserhq/format` at the
  on-disk `node_modules`) and once on this head (`m2parse.js` + the Rust
  `blp-decode` bin) — and every pair `cmp`'d: **200 / 200 byte-identical**.
  The committed per-member report is byte-identical in both runs too, so the
  repoint changed neither which members render nor a single pixel.
