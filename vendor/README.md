# Vendored third-party code

The vendoring rule (owner ruling `docs/decisions/2026-12-14-ask-engine-vendoring-ruling.md`):
third-party packages are re-fetched from their named upstream, pinned
byte-exact, and committed here. Nothing is installed at run time: a clone
runs with no package manager and no network. Copies are re-fetched from
upstream — never from the predecessor snapshot.

This directory holds libraries we compile into our code (the *link* lane).
Upstream tools we execute as programs (the *run* lane) are not committed
here; they are cloned at a pinned commit and driven by a cookbook under
`docs/cookbooks/`. Ruling: `docs/decisions/2026-12-16-cookbooks-over-vendoring.md`.

## What lives here

| directory | package | version | licence |
|---|---|---|---|
| `hassil/` + `hassil-3.13.1.dist-info/` | hassil | 3.13.1 | Apache-2.0 |
| `yaml/` | PyYAML | 6.0.3 | MIT |
| `unicode_rbnf/` + `unicode_rbnf-2.4.1.dist-info/` | unicode-rbnf | 2.4.1 | MIT |
| `css/modern-normalize/` | modern-normalize | 3.0.1 | MIT |

`MANIFEST.json` pins every file's sha256, the upstream URL, and the source
artifact hash. `testing/vendor_gate.py` enforces the pin: a missing file,
a bad hash, an unversioned entry, a disallowed licence, or an unclaimed
file under this tree is refused by name.

## Import path

The server and the gates put `vendor/` first on `sys.path`, so `hassil`,
`yaml`, and `unicode_rbnf` import top-level and the two `*.dist-info`
directories are found by `importlib.metadata`. The dist-info directories
are required: both `hassil/_resources.py` and `unicode_rbnf/__init__.py`
resolve their version through `importlib.metadata.version()` and die with
`PackageNotFoundError` without them.

## Attribution

- hassil — Copyright the HassIL authors, Apache-2.0
  (https://github.com/OHF-Voice/hassil, shipped in
  `hassil-3.13.1.dist-info/licenses/LICENSE.md`).
- PyYAML — Copyright (c) 2017-2026 Ingy döt Net, Kirill Simonov, MIT
  (https://github.com/yaml/pyyaml, shipped in `yaml/LICENSE`).
- unicode-rbnf — Copyright the Rhasspy authors, MIT
  (https://github.com/rhasspy/unicode-rbnf, shipped in
  `unicode_rbnf-2.4.1.dist-info/licenses/LICENSE.md`).
- modern-normalize — Copyright (c) Sindre Sorhus, Jonathan Neal,
  Nicolas Gallagher, MIT (https://github.com/sindresorhus/modern-normalize,
  shipped in `css/modern-normalize/LICENSE`; the CSS file itself carries the
  MIT header). Served at /css/base.css as the frontend base layer.

This project is AGPL-3.0; Apache-2.0 and MIT both carry.

## Re-vendoring

Re-fetch the artifact named in `MANIFEST.json` (`source_url`, verified
against `source_sha256`), replace the package directory, regenerate the
per-file hashes, and record the new version — a re-pin decision, never a
silent upgrade.
