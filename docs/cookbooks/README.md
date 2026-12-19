# Cookbooks

A cookbook is how the oracle is built from pre-existing tools. The project
owns the recipe, the pins, the expected receipt and the gate. The upstream
tool does the work. Ruling:
[`2026-12-16-cookbooks-over-vendoring.md`](../decisions/2026-12-16-cookbooks-over-vendoring.md).

## Where clones live

Upstream tools are cloned on the host at a pinned commit, into a host-local
clones directory that is gitignored. Clones are build inputs, not project
code. A clone is never edited in place: patches are a series in this
directory, applied at fetch time.

## The cookbook format

Each cookbook is one file: `docs/cookbooks/<step>.md`, with these sections.

| section | must say |
|---|---|
| Upstream | project name, URL, licence, credit line |
| Pin | commit SHA, and the sha256 of the archived source tarball |
| Patches | ordered patch files with sha256, or "none" |
| Lane | `link` (vendored under `vendor/`) or `run` (cloned, driven as a program) |
| Runtime | what the step needs; whether it is optional |
| Inputs | the exact data the step reads, with its pin |
| Command | the exact command, copy-pasteable |
| Receipt | the file it writes, its fields (tool, pin, patch hashes, output hashes) |
| Gate | the check that verifies the receipt against the pins |

A cookbook that cannot fill every row is not ready. Its status is
"planned" until its gate runs green on a real input.

Each cookbook ends with an acceptance checklist; the checklist is part of
the entry, and an unfilled checklist keeps the cookbook "planned".

## Index

| cookbook | upstream | lane | status |
|---|---|---|---|
| [ItemSparse (CASC half, DB2 export)](itemsparse-casc-half.md) | cascette-rs, Polestar Forge | run | planned — checklist drafted 2026-12-16; gate not wired |
| BLP icon decode | warcraft-rs `wow-blp` | link | in review (PR #616; replaces the Node decoder) |
| [WDC5 DB2 reader + full-table index/acceptance](wdc5-reader.md) | wowdev/DBCD (MIT, 2.1.3), cross-checks wow.export (MIT, 0.2.20) and wow_db2 (MIT, 0.1.0) | run | planned — reader routes pinned; full patched payload/patch layer missing; gate not wired |

The WDC5 reader is a read/acceptance step, not a payload source. The
build/file index (`files-71427.json`), the table/fd index (`census`) and the
35-table extraction index (`manifest`) tell you what is pinned and what
should be there; they do not contain the full 841,631/1,108,759/1,365,368
rows. The reader recipe refuses stubs, residues, 179-row subsets and
zero-filled blind chunks, and it resolves the 15,133 downstream lookup only
after the full `Creature` export exists.
