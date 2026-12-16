### Added

- **The frontend base layer is vendored: `modern-normalize` 3.0.1 as
  `/css/base.css`** (t_a032e7be, landing fry's discovery brief t_dce65143).
  MIT, one file (3,442 B / 1,392 gz), pinned at
  `sindresorhus/modern-normalize@076c61bd806ba4770a8d766d8e63903e4fb0dfa6`
  (file sha256 `a3af19dc…c871e3`) under `vendor/css/modern-normalize/` with
  LICENSE + NOTICE and a `vendor/MANIFEST.json` entry. The renderer writes
  it as `/css/base.css` and links it **before** the theme (`/css/site.css`),
  each with its own 16-hex content-hash: a base swap is a one-pin change
  with no HTML byte re-rendered. The count line extends to
  `base_sha256=… css_sha256=…`; the size gate now asserts two assets,
  base-then-theme order, and honours both hashes.
- **The base layer regresses no authored style** (the artifact-boundary
  consequence of an intentional pick): fry's probe measured zero delta
  against the reference theme; `testing/base_css_probe.py` extends that
  invariant to the shipped `design.css` and reports zero regressions on the
  authored surface. The four remaining deltas are normalizations, not
  flips — modern-normalize normalizes the UA defaults the 2006 theme left
  unset (bare form-control font inheritance, the `code`/`pre` monospace
  stack), restating what the theme intends rather than wiping it (the
  hard-reset runner-up flipped six *authored* properties and dropped `code`
  to system-ui).

### Removed

- **The stale Bootstrap 5.3.3 row in the vendoring ruling's inventory
  (`docs/decisions/2026-12-14-ask-engine-vendoring-ruling.md` R3).** It
  named Bootstrap as "the one shipped stylesheet" with Pico as its recorded
  fallback — a pre-design-direction claim now contradicted by the 2006 theme.
  Replaced with the modern-normalize base-layer row (pinned, landed).
