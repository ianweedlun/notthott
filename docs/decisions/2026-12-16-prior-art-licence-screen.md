# Prior art is screened by licence before anything is built

**Date:** 2026-12-16
**Ruling by:** the owner (Ian), in conversation this date:
*"I want to make sure prior art that is compatible with our licensing is
considered and weighed before inventing our own wheels."*
**Status:** recorded owner decision. Extends the vendoring doctrine in
`CONSTITUTION.md` ("never build what exists") with a licence step.

## R1 — Screen before build

Before any new code, data source, asset, or component is written, the
author records a candidate table in the card or PR:

| column | what it records |
|---|---|
| candidate | name, upstream URL, pinned commit or version |
| licence | from the upstream `LICENSE` file, not from memory or the README |
| activity | last push; archived or not |
| size | measured, not estimated |
| fit | measured against our need; named gaps |
| verdict | `adopt`, `adapt`, `reference-only`, or `reject`, with a named reason |

A build is allowed only when no candidate passes the screen. The record
says which candidates were rejected and why.

## R2 — The licence screen

A candidate passes only if its licence is compatible with the module it lands
in, or it runs in the run lane (`docs/decisions/2026-12-16-cookbooks-over-vendoring.md`).

| candidate licence | link into an MIT-declared crate (`data/`, `site/render/`) | run lane | notes |
|---|---|---|---|
| MIT, BSD-2/3-Clause, ISC | yes | yes | keep the notice |
| Apache-2.0 | yes | yes | keep NOTICE and the patent grant text |
| GPL-3.0, GPL-3.0-or-later, AGPL-3.0 | **no** | yes | linking would force the crate to GPL |
| CC BY 4.0 | data only | yes | attribution required |
| CC BY-SA 4.0 | **no, pending owner decision** | pending owner decision | share-alike reaches derived data |
| CC0, W3C document licence | refused by the vendor gate | refused by the vendor gate | policy; amending the gate is an owner decision |

The repository itself is AGPL-3.0. A crate's own MIT declaration is a
statement about its own code. Linking GPL code into it changes what the
crate is, so the declaration would be false.

## R3 — Clean-room rule for copyleft prior art

Reading a copyleft project to learn a format is allowed. Copying its
expression is not. For a GPL candidate we do not link:

- implement from the format documentation or the spec where one exists;
- where we read the source, record that in the card, and write our code from
  the behaviour observed (or the spec), not by transcribing the source.

## R4 — Named reject reasons

- `archived upstream`: no maintainer; reference-only, never a link dependency.
- `licence incompatible with target`: the R2 table says no.
- `share-alike reaches our data`: pending owner decision before any copy.
- `no measured fit`: the candidate was measured and does not meet the need.
- `dwarfs the need`: the vendoring rule's own reason, unchanged.

## What this ruling makes concrete

These findings from the screen are open:

1. **The vendor gate allows GPL-3.0 into the link lane regardless of the
   target crate.** `testing/vendor_gate.py` admits `GPL-3.0` in
   `ALLOWED_LICENCES` and does not check the linking crate's declaration.
   That contradicts `2026-12-16-cookbooks-over-vendoring.md`. Fix: the gate
   checks the target crate's declared licence against R2.
2. **WoWDBDefs is CC BY-SA 4.0** (`vendor/MANIFEST.json`, clone entry). Its
   definitions feed the DB2 path. Before any copy into the tree, the owner
   decides whether share-alike reaches our derived data.
3. **Prior art for the DB2 reader:** wowdev/DBCD (MIT, C#, WDC5 reader) is
   the permissive candidate; forge (GPL-3.0, Polestar) is the run-lane
   candidate. Neither is linked into an MIT crate.
