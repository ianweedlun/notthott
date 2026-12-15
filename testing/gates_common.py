#!/usr/bin/env python3
"""Shared plumbing for the gates in testing/.

A module, not a framework. It holds exactly the things two or more
gates carried their own byte-identical copy of (measured 2026-12-15,
card t_2540eb21: 23 repo-root copies, 11 named-refusal copies, 3
chunked-digest copies):

- REPO_ROOT      the repository root, discovered the way every gate
                 discovered it: `parents[1]` of this file.
- fail()         the named-refusal convention: `<GATE> FAIL <rule>:
                 <detail>` and exit 1. Each gate binds its own name
                 with a one-line delegating def; the stream (stdout,
                 or stderr for the gates that always used it) and the
                 exit code live here so they cannot drift apart.
- sha256_file()  chunked digest of a file (1 MiB reads).

A helper lands here only when gates carried identical copies.
Single-consumer helpers stay in their gate: precedence_gate's
`table_after`/`parse_matrix` have exactly one consumer each and are
not shared plumbing. The plant / die-by-name self-test scaffolding is
deliberately NOT extracted — every gate's plants are shaped by what
that gate verifies; a shared harness there would be a framework, and
the gates' self-tests are the part whose independence is the point.

Gates run as `python3 testing/<gate>.py`, so the script directory is
sys.path[0] and `import gates_common` resolves without path munging
(including under `python3 -S -E`). A new first-party import root must
join the no-model gate's allowlist (`ALLOWED_ROOTS` in
testing/no_model_gate.py) — that gate is the enforcement, so growing
this module's imports is a deliberate, reviewed change.
"""
import hashlib
import sys
from pathlib import Path
from typing import NoReturn

REPO_ROOT = Path(__file__).resolve().parents[1]


def fail(gate: str, rule: str, detail: str, *, err: bool = False) -> NoReturn:
    """Print `<GATE> FAIL <rule>: <detail>` and exit 1.

    `err=True` sends the refusal to stderr, for the gates that always
    refused on stderr. The message goes out unwrapped and untruncated:
    a refusal is evidence, and evidence is quoted verbatim.
    """
    print(f"{gate} FAIL {rule}: {detail}", file=sys.stderr if err else sys.stdout)
    sys.exit(1)


def sha256_file(path: Path) -> str:
    """Hex digest of a file, read in 1 MiB chunks."""
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()
