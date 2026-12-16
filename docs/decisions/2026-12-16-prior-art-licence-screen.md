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
| GPL-3.0, GPL-3.0-or-later, AGPL-3.0 | yes, into the AGPL tree | yes | the repo is AGPL-3.0; the ask-engine and client-oracle rulings already say GPL-3.0 carries |
| CC BY 4.0 | data only | yes | attribution required |
| CC BY-SA 4.0 | **no, pending owner decision** | pending owner decision | share-alike reaches derived data |
| CC0, W3C document licence | refused by the vendor gate | refused by the vendor gate | policy; amending the gate is an owner decision |

The repository itself is AGPL-3.0, and the rulings
`2026-12-14-ask-engine-vendoring-ruling.md` (vendor gate: "GPL-3.0 carries")
and `2026-12-14-client-oracle-cdn-extraction-ruling.md` (forge-gamedata is
"AGPLv3-compatible") already say copyleft code carries in this tree. The
MIT declarations on `data/` and `site/render/` were never ruled. They came
with the initial commit. The bar is therefore the crate declaration, not the
licence of the candidate: a crate that links GPL code has to be AGPL-3.0.
**Resolved 2026-12-16 (owner):** `data/` and `site/render/` now declare
`AGPL-3.0-or-later`, matching `LICENSE`. The MIT declarations are gone.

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

1. **Retracted: the vendor gate is consistent.** `testing/vendor_gate.py`
   admits GPL-3.0, which the AGPL tree carries per the ask-engine ruling. The
   MIT declarations on `data/` and `site/render/` are corrected to
   `AGPL-3.0-or-later` (owner decision, 2026-12-16). Follow-up: the gate's
   `ALLOWED_LICENCES` should also admit `GPL-3.0-or-later` and
   `AGPL-3.0-or-later`, which the tree now carries.
2. **WoWDBDefs is CC BY-SA 4.0** (`vendor/MANIFEST.json`, clone entry). Its
   definitions feed the DB2 path. Before any copy into the tree, the owner
   decides whether share-alike reaches our derived data.
3. **Prior art for the DB2 reader:** wowdev/DBCD (MIT, C#, WDC5 reader) is
   permissive; forge-gamedata (GPL-3.0-or-later, Rust) is a crate that can be
   linked once the declaration is AGPL. Its licence exceptions (guide packs,
   skin addons) do not cover its own code.

4. **Prior art for the avatar M2/SKIN parse:** warcraft-rs `wow-m2` (MIT OR
   Apache-2.0, `vendor/MANIFEST.json` clone entry, pinned `8b73333`) declares
   `rust-version = 1.92`, which this host's rustc 1.100.1 satisfies. Its
   `MD21` (chunked) parser is a stub — `parse_chunked` builds an empty model
   and leaves a `TODO` — so the avatar parse routes through the `MD20`
   (legacy-header) path instead: the crate's `M2Header`/vertex/material
   readers, fed the legacy header the `MD21` chunk wraps.

## R5 — The candidate register

The screen's record of what was weighed and rejected is a table here, not a
memory. The premise check (`.github/workflows/premise-check.yml`) requires
that a PR which adds a Cargo dependency or a file under `vendor/` add its
row in the same PR. The entries below are that register.

The R1 table is the screen; this is the row for the M2 candidate that landed
with this PR, recorded with the implementation:

| candidate | licence | pin / activity | size | fit | verdict |
|---|---|---|---|---|---|
| warcraft-rs `wow-m2` (`file-formats/graphics/wow-m2`, crate 0.7.0) | MIT OR Apache-2.0 (both `LICENSE-MIT` and `LICENSE-APACHE` at the pin; both carry for this AGPL tree) | commit `8b73333eae1d5ec568ea9d6d5c20e4c1edfc3588` (2026-11-16); upstream main is `d1b1a692`, whose later commits bump the workspace MSRV to rustc 1.98; declared MSRV 1.92 is met by rustc 1.100.1 and the CI toolchain | host-local clone at `wow-sync/clones/warcraft-rs` (gitignored, like every clone home), path dependency from `data/m2-geometry`; `data/m2-geometry/NOTICE` and the `warcraft-rs` clone entry in `vendor/MANIFEST.json` | The legacy (`MD20`) header/vertex/material/array readers are functional and version-aware. The `MD21` (chunked) path is a stub: `parse_chunked` calls `parse_md21_simple` (empty model, placeholder `M2Header::new(Legion)`) and never calls `_parse_md21_chunk` ("full implementation - TODO"). Avatar models are MD21, so the crate alone cannot produce geometry | **adopt, MD20 path** — the crate supplies the header/vertices/materials/arrays the renderer needs, fed the legacy header the MD21 chunk wraps; the stub gap is recorded here and in the NOTICE. Not a full adoption: the crate does no render batch/shader selection, which stays a port in `data/m2-geometry/src/main.rs`. Fork follow-up for the MD21 stub, below. |

### Fork assessment (owner question, 2026-12-16)

Ian asked whether forking warcraft-rs to fix the MD21 stub had been explored.
It was read-only; the answer is that the fix is real but not a one-line fork,
so this card does not carry it.

- Upstream `origin/main` (`d1b1a692`) still has the stub: `parse_chunked`
  (:2478) calls `parse_md21_simple` (:2528), and `_parse_md21_chunk`
  (:3044) is the TODO that returns an empty model. No upstream commit
  implements it.
- The MD21 payload is an MD20 structure, but the crate's monolithic
  `parse_legacy` cannot consume it: probing a real avatar
  (`1000764.m2`, 27,727,360-byte payload) makes the legacy parser read to
  offset 94,836,224 and fail with `failed to fill whole buffer`, even with
  the payload zero-padded by 64 MiB. A fork needs a dedicated chunk parser
  or offset remapping/partial parse, not a one-line swap.
- The crate's `M2TextureType` is lossy for character components: it maps
  6→Environment and 7→Hair and drops 19→Unknown, while the renderer needs
  6=hair and 19=eye. The current `data/m2-geometry` bin therefore reads the
  raw 16-byte texture record's component u32 and scans the TXID chunk; that
  is why the MD20 path is correct but not a pure crate call.
- Verdict: keep the pinned upstream crate + MD20 path for this PR (verified
  byte-identical bake, 200/200), and file the fork as a separate upstream
  follow-up if the owner wants the MD21 parser fixed for everyone. A fork
  would also fix the texture enum; it would not remove the render batch port
  (the crate has no batching).

## Candidate record — rayon (render parallelism, PR #609 rework)

Screened 2026-12-16 for the render-perf rework (one `par_iter().map_init`
helper replacing the hand-rolled `std::thread::scope` loops). `LICENSE-MIT`
and `LICENSE-APACHE` both ship in the crate (read from the crate, not
memory); the crate declares `MIT OR Apache-2.0`.

| candidate | licence | activity | size | fit | verdict |
|---|---|---|---|---|---|
| `rayon` — https://github.com/rayon-rs/rayon (crates.io), pinned `1.12.0` (git `c9ced185`) | MIT OR Apache-2.0 (dual; both license files present) | active, not archived | `rayon` 1.2 MB source; transitive `rayon-core` 1.13.0, `crossbeam-deque` 0.8.8, `crossbeam-epoch` 0.9.21, `crossbeam-utils` 0.8.23, `either` 1.19.0 — all `MIT OR Apache-2.0` | `par_iter().map_init()` renders independent pages with one `ReadModel` connection per worker, results back in input order — exact fit for the item/spell/quest loops; no gap | **adopt** — MIT and Apache-2.0 both pass R2 into the AGPL tree; keep the notices |
