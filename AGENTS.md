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
- Document precedence: **the constitution beats everything** — it is the
  sole home of current law (law 19). A rule change edits `CONSTITUTION.md`
  directly, with a one-line provenance receipt; no decision documents are
  written and the decisions directory is retired, git history being its
  archive (consulted, never re-litigated). When an old document and the
  constitution drift, fix the drift in the constitution.
- Live state lives on the board. Capability truth is
  `CAPABILITIES.md` — the row is the verdict. Neither is restated here.
- Never import code, databases or gate scripts from the predecessor tree
  except by explicit owner decision (constitution law 1); the contracts
  survive, the code does not. The predecessor public snapshot (host-local
  git backup) is a consult-only reference — read it before blocking on
  missing knowledge (law 6h). Standing pre-approvals for recurring decision
  points are constitution law 3. Consult both before any owner ask.
- **Vendoring, full stop:** never build what exists; never import what
  dwarfs the need (laws 1, 8 R1, 16). This covers code, scripts, gates,
  *and skills* — search the installed skills and the hub
  (`hermes skills search`) before authoring any new skill or procedure.
  A licence check and one candidate-register row are required only for
  `vendor/` additions and third-party data ingestion (law 8 R2); ordinary
  dependencies are not gate events. Vendored third-party artefacts land
  with NOTICE + `vendor/MANIFEST.json` entry (law 6f). Upstream tools we
  *run* (not link) are not vendored: they are cloned at a pinned commit
  and driven by a cookbook under `docs/cookbooks/`; patches are a series,
  never an in-place edit (law 7).
- **The docs gate runs in CI** (`.github/workflows/ci.yml`,
  documentation-governance step, vendored from the ECC docs-governance
  skill): spine paths must exist, markdown links must resolve, and the
  audit refuses a decisions directory or a decision-document index — the
  constitution is the sole home of current law (law 19). Keep path-shaped
  prose out of the spine files — the audit reads backticked tokens as paths.
- Strategy enters only through `CONSTITUTION.md` (law 4): an owner
  directive that changes what we build, prioritize or refuse is edited
  into the constitution as a numbered law the same day, never written as
  a new decision document.
