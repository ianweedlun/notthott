# Cookbooks over vendoring — upstream tools are cloned and driven, not imported

**Date:** 2026-12-16
**Ruling by:** the owner (Ian), in conversation this date:
*"I think we're tunneling on putting all of our data pipeline inside of the
project... What I'm looking for is ways we can publish cookbooks in our
project that use pre-existing projects to build and update our oracle."*
Followed by: *"Great, let's look at implementing this"* and, on patching
upstream: *"we can patch the upstream projects too in case we find bugs or
need to tweak something to fit our needs"* — answered with the patch-series
rule below, and the owner directed that this plan go into the documentation
and contract.
**Status:** recorded owner decision.

## R1 — The oracle is built by cookbooks

The project publishes cookbooks: one per data step (a table, a file family,
an icon batch). Each cookbook drives a pre-existing upstream tool. The
project owns the recipe, the pins, the expected receipt and the gate. It does
not own a reimplementation of the tool's work.

A cookbook names:

- the upstream project, its licence, and a credit line;
- the pinned commit, and the sha256 of a source tarball archived at that
  commit (upstream repos can be force-pushed or deleted; a pin alone is not
  enough);
- the patch series applied on top, with each patch's sha256 (may be empty);
- the runtime it needs, and whether that runtime is optional for the step;
- the exact command and its inputs;
- the receipt it must produce, and the gate that checks it.

## R2 — Two lanes: link or run

- **Link:** a library we compile into our own code (for example, the
  warcraft-rs `wow-blp` crate linked into `data/blp-decode`). Vendored in this
  tree under `vendor/` with a `MANIFEST.json` entry and NOTICE. The
  ask-engine ruling's vendor gate governs this lane.
- **Run:** a tool we execute as a separate program (for example, a DB2
  extractor, or a .NET reader run as a subprocess). Cloned at a pinned commit
  on the host, driven by a cookbook. Its code never lands in this tree, so it
  needs no MANIFEST entry. Its licence still gets a credit line in the
  cookbook.

The lane is decided by what the code does, not by how much of it we use.

## R3 — Patches are a series, never an edit in place

When an upstream tool needs a fix or a tweak for our use:

1. The change is a patch file in the repo, applied to the pinned commit at
   fetch time. A clone edited in place drifts silently and is not reviewable.
2. The fix goes upstream as a pull request first. The local patch is removed
   once the upstream release contains it.
3. A receipt built from a patched tool names the pin and every patch hash.
   "Upstream" alone is no longer true and the receipt must not say it.
4. Licence follows the code. A patch to an MIT or Apache tool stays MIT or
   Apache with attribution. A patch to a GPL tool stays GPL with its
   attribution. Copyleft code lands only in a crate whose declared licence is
   AGPL-3.0 (see `2026-12-16-prior-art-licence-screen.md`). `data/` and
   `site/render/` declare `AGPL-3.0-or-later` as of 2026-12-16, so GPL code
   may be linked into them. The run lane stays the default for a tool that is
   not a library, such as a program run as a subprocess.

## R4 — Receipts record what happened

A cookbook's output carries the tool, pin, patch hashes and output hashes.
Gates verify the receipt against the pins. The project never claims a
receipt the tool did not produce.

## What this does not change

- The receipts contract, the artifact boundary, and the owner's gates.
- Ask-engine ruling R2: vendored code is still pinned, licence-checked and
  gated. This ruling only says which lane a tool belongs in.
- Already-landed vendoring (the ask-engine set, and the warcraft-rs `wow-blp`
  link in the BLP swap) stays in the link lane.

## Worked boundary: the DB2 (WDC5) step

The DB2 step can name wowdev/DBCD (MIT, C#) as the reader. It runs in the
run lane, needs .NET, and is optional: the cookbook records whichever
reader produced the receipt. Nothing is vendored, and no runtime is
required of a contributor who does not run that step.
