# AGENTS.md — notthott (reboot)

The reboot of the notthott project. [`CONSTITUTION.md`](CONSTITUTION.md) is
the one-page need-to-knows — the receipts contract, the boundaries, the
current-law index. This file is the operating contract for any agent working
in this tree: the module table, the working rules, and the pointers.

## The receipts contract (short form)

Every number carries its source and its age; every page can be recomputed
by anyone; a missing value renders as a named refusal, never a guess; no
model in the loop between a source and a rendered answer; every third-party
artefact is credited before it lands. Full text and the terminology ruling
("determinism" retired — say *receipts*, *reproducible*, *provenance*) live
in the constitution.

## Module table

The gate requires every directory at the repository root that is a module to
appear in this table.

| module | owns | may write |
|---|---|---|
| `site/` | the rendered product: static pages pre-generated from the databases, their templates and static assets | its own pages, templates, assets |
| `data/` | the data engine: the Rust workspace, provenance types, the importer, the databases' schema and build | its own crates, schema, build scripts |
| `addon/` | the in-game collector: the Lua addon, its saved-data format and export | its own Lua, TOC, export format |

Nothing else. A new module is a founding-intent-level decision, not a
convenience. Each module's `AGENTS.md` owns its own "what is here" — this
file does not duplicate it.

## Working rules

- The remote `main` is protected: checks green on the exact head before
  merge, squash merges, evidence in the PR body.
- Document precedence: a current decision document beats the constitution;
  the constitution beats everything in `docs/decisions/archive/` (history —
  consulted, never re-litigated). When they drift, fix the drift; a rule
  change edits the constitution, and where precedent-setting records the
  owner's words in a decision document.
- Live state lives on the board. Capability truth is
  `CAPABILITIES.md` — the row is the verdict. Neither is restated here.
- Never import code, databases or gate scripts from the predecessor tree
  except by explicit owner decision; the contracts survive, the code does
  not. The predecessor public snapshot (host-local git backup) is a
  consult-only reference — read it before blocking on missing knowledge
  (`docs/decisions/2026-12-14-predecessor-snapshot-reference-ruling.md`).
  Standing pre-approvals for recurring decision points:
  (`docs/decisions/2026-12-14-standing-owner-authority.md`). Consult both
  before any owner ask.
- **Vendoring, full stop:** never build what exists; never import what
  dwarfs the need. This covers code, scripts, gates, *and skills* — search
  the installed skills and the hub (`hermes skills search`) before authoring
  any new skill or procedure. Reach for vendoring and forking when they
  help; a licence check and one register row are required only for
  `vendor/` additions and third-party data ingestion:
  `docs/decisions/2026-12-16-prior-art-licence-screen.md`. Vendored third-party artefacts land with
  NOTICE + `vendor/MANIFEST.json` entry. Upstream tools we *run* (not link) are
  not vendored: they are cloned at a pinned commit and driven by a cookbook
  under `docs/cookbooks/`; patches are a series, never an in-place edit.
  Ruling: `docs/decisions/2026-12-16-cookbooks-over-vendoring.md`. Before any
  build, a candidate table is recorded and screened by licence:
  `docs/decisions/2026-12-16-prior-art-licence-screen.md`.
- **The docs gate runs in CI** (`.github/workflows/ci.yml`,
  documentation-governance step, vendored from the ECC docs-governance
  skill): spine paths must exist, markdown links must resolve, every
  decision file must be indexed in the constitution or live under
  `docs/decisions/archive/`. Keep path-shaped prose out of the spine files
  — the audit reads backticked tokens as paths.
- Strategy enters only through `docs/decisions/`
  (`docs/decisions/2026-12-14-strategy-enters-through-decisions.md`).
