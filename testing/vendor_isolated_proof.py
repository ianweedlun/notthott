#!/usr/bin/env python3
"""The vendored engine's isolated proof.

The ask-engine ruling's load-bearing claim: the vendored hassil closure
runs with zero installed packages, no site-packages, and no network —
`python3 -S -E` with ONLY `vendor/` on sys.path. This script IS that
proof, committed so CI re-runs it on every PR instead of trusting the
brief that vendored it (the discovery seat's t_3c40d816 ran this once; a proof that
lives in a chat log is not a proof).

Asserts, in order:
  1. hassil, yaml, unicode_rbnf all import — and their versions come
     from the vendored dist-info directories, not the host.
  2. A template probe with a number slot and a word slot recognizes
     with the expected slot values (the discovery seat's A01-shaped probe).
  3. Unknown text matches NOTHING — the engine's no-guess line.

Usage: python3 -S -E testing/vendor_isolated_proof.py
Exits 0 green; non-zero names what broke.
"""

import os
import sys

from gates_common import REPO_ROOT as REPO
sys.path.insert(0, str(REPO / "vendor"))

import hassil  # noqa: E402
import hassil._resources  # noqa: E402,F401  (resolves via importlib.metadata)
import unicode_rbnf  # noqa: E402,F401
import yaml  # noqa: E402


def die(what: str):
    print(f"VENDOR_ISOLATED_PROOF FAIL: {what}", file=sys.stderr)
    sys.exit(1)


def main():
    versions = {
        "hassil": hassil._resources.__version__,
        "yaml": yaml.__version__,
        "unicode_rbnf": unicode_rbnf.__version__,
    }
    expected = {"hassil": "3.13.1", "yaml": "6.0.3", "unicode_rbnf": "2.4.1"}
    for pkg, want in expected.items():
        got = versions[pkg]
        if got != want:
            die(f"{pkg} resolves to {got!r}, manifest pins {want!r}")

    from hassil import Intents, recognize  # noqa: E402

    fixture = REPO / "testing" / "fixtures" / "vendor" / "probe-intents.yaml"
    intents = Intents.from_yaml(fixture.read_text())

    hit = recognize("where do i go at 33 as alliance", intents)
    if hit is None:
        die("template probe did not match — the engine is dead")
    entities = {e.name: e.value for e in hit.entities_list}
    if entities.get("level") != 33.0 or entities.get("faction") != "alliance":
        die(f"probe slots wrong: {entities}")

    miss = recognize("banana smoothie", intents)
    if miss is not None:
        die(f"unknown text matched: {miss}")

    print(
        "VENDOR_ISOLATED_PROOF OK "
        + ", ".join(f"{k} {v}" for k, v in sorted(versions.items()))
        + f"; probe -> {entities}; unknown -> None"
    )


if __name__ == "__main__":
    main()
