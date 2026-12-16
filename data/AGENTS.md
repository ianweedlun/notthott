# data/

The data engine. Rust, per the language decision (spike verdict, archived at
`docs/decisions/archive/2026-12-13-rust-spike-verdict.md`): provenance is a
newtype, not a convention — a value that cannot name its source and its age
does not compile into an answer.

This module owns: the Cargo workspace, provenance types, the importer, the
databases' schema and build scripts, and the pinned source snapshots those
builds consume.

## What is here

- The Cargo workspace (`Cargo.toml`) with one crate, `notthott-data`:
  the provenance-typed read model (`src/lib.rs`, ~3.7k lines) — `Field<T>`
  with named refusals, `Tier`/`Stamp`, and the domain types (items, quests,
  recipes, spells, market snapshots) — plus unit and integration tests.
  The consumer-side read rules are already binding: the seam contract
  (`docs/decisions/2026-12-13-read-model-seam-contract.md`) governs any
  code that reads these databases, in any language, from day one.
- `importer/` — the Python producers moved in as a move, not a rewrite
  (owner absorption ruling; byte-equality proof in `testing/`). The
  inventory, the staged-dependency rules, and the layout constraint are in
  `importer/README.md` — read it before running any script. Highlights:
  the read-model and character builders (`scripts/wow_read_build.py`,
  `scripts/wow_character_sync.py`), the CDN assembler and WDB
  harvest/parse, the client oracle (census pinned at 1.60.1.71427 under
  `importer/client-oracle/`), and the Rust BLP icon decoder.
- `market/` — pinned market snapshots from the capture job
  (`Stamp::Api` + `Tier::Api`), one directory per house.

## What the oracle can answer

`docs/client-data-index.md` is the durable map of what the pinned client
data can and cannot populate — check it (or the store's own `source.json`,
which outranks it) before asking whether the client holds a fact.

A real read-model build needs host-local staged data under `wow-sync/`
(gitignored; declared, not hidden — see `importer/README.md`), except for
the deliberately tracked files noted in `.gitignore`.
