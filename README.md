# Notthott — the reboot

A Wowhead-class database site for WoW Forever where every answer carries a
source and an age. This repo is the reboot: started in alignment with the
product goals instead of arriving at them.

The founding intent, the language bake-off and its addendum, the Rust spike
verdict and the read-model seam contract live in
[`docs/decisions/`](docs/decisions/). They are the constitution; this
README is just the door.

## Modules

| module | owns |
|---|---|
| [`site/`](site/) | the rendered product — static pages pre-generated from the databases |
| [`data/`](data/) | the data engine — the Rust workspace and its provenance types, the dump importer |
| [`addon/`](addon/) | the in-game collector — the community's own observations, structured |

Rules that survive the reboot, from the founding intent: determinism
everywhere (no clock, no random, no set iteration), no model in the loop
between source and page, and every number in the tree carries its source and
its age. The full text is in the founding intent; the constitution lives in
the docs, not in slogans.

## Quickstart

The toolchain is Rust (stable) and Python 3 — the tests pull no third-party
packages. These are the same commands CI runs, so a green run here is a green
PR:

```sh
git clone https://github.com/ianweedlun/notthott.git
cd notthott

python3 testing/check_modules.py       # the module table covers the tree
python3 testing/check_capabilities.py  # the capabilities manifest parses
python3 testing/importer_suite.py      # importer self-tests and the seam contract's scenarios
python3 testing/byte_equality.py       # fixture byte equality across the moved producers

cd data
cargo test --workspace --locked        # the provenance types; --locked holds Cargo.lock
```

`byte_equality.py` has a second mode that re-derives the read model from the
host-local staged KB dataset. Without `NOTTHOTT_STAGED` it skips by name, which
is a skip, not a pass. The importer's own capability modes are listed in
[`data/importer/README.md`](data/importer/README.md).

## Status

Scaffold. Every capability is `not-yet` — see
[`CAPABILITIES.md`](CAPABILITIES.md). The predecessor proof of concept is not a
second repository: it is this one's pre-reboot history, preserved under the
`archive/*` tags (`archive/poc-final`, `archive/poc-mirror`) — see the
correction at the head of
[`docs/decisions/2026-12-13-reboot-founding-intent.md`](docs/decisions/2026-12-13-reboot-founding-intent.md).
