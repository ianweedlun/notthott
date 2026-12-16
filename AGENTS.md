# AGENTS.md — notthott (reboot)

The reboot of the notthott project. The founding documents in
`docs/decisions/` are the constitution; this file is the operating contract
for any agent working in this tree.

## Contracts that survive

From the founding intent (`docs/decisions/2026-12-13-reboot-founding-intent.md`):

- **Determinism everywhere.** No clock, no random, no set iteration in
  anything that renders or verifies. Byte-comparable outputs.
- **No model in the loop.** No LLM judgment sits between a source and a
  rendered answer. Models may draft prose that is committed and reviewed
  like any other source; they never fill a data gap.
- **Every number carries a source and an age.** A value without provenance
  does not render. Provenance is a type in `data/`, not a comment.
- **Attribution is a deliverable.** Every third-party artefact is credited
  before it lands.
- **A gate exists where a visitor-facing claim needs enforcing, and only
  there.** Gates are re-derived from product needs as capabilities ship.
  No count is promised up front.

## Module table

The gate requires every directory at the repository root that is a module to
appear in this table.

| module | owns | may write |
|---|---|---|
| `site/` | the rendered product: static pages pre-generated from the databases, their templates and static assets | its own pages, templates, assets |
| `data/` | the data engine: the Rust workspace, provenance types, the importer (when it moves in), the databases' schema and build | its own crates, schema, build scripts |
| `addon/` | the in-game collector: the Lua addon, its saved-data format and export | its own Lua, TOC, export format |

Nothing else. A new module is a founding-intent-level decision, not a
convenience.

## State of the tree

First capability slice in flight (PR #506, review lane): `data/` carries the
provenance-typed `ReadModel` (named refusals, `Field<T>` with a compile-fail
proof) and the item-slice fixture; `site/` carries the static renderer
(`site/render`), committed goldens (`site/golden`), and the systemd serve
unit (`site/serve`, :8765, the owner's NPM fronts it). `CAPABILITIES.md`
row 1 stays `not-yet` until a visitor reaches an item page at a URL —
fixture-backed pages are not visitor-reachable. `addon/` is still empty on
purpose. Do not import code, databases or gate scripts from the predecessor
tree (`ianweedlun/notthott`) except by explicit owner decision; the
contracts survive, the code does not. One owner decision stands recorded:
the predecessor public snapshot
(`~/backups/notthott-public-snapshot-20261205.git`) is a consult-only
reference — read it before blocking on missing knowledge
(`docs/decisions/2026-12-14-predecessor-snapshot-reference-ruling.md`).
A second owner decision stands recorded: standing pre-approvals for the
recurring decision points — data-sourcing ladder, CAPABILITIES flips,
merge authority, serving infra, credentials, the addon start
(`docs/decisions/2026-12-14-standing-owner-authority.md`). Consult both
before any owner ask. A third ruling stands recorded: ask & chat are
deterministic capabilities with hassil as the engine, and the vendoring
doctrine (vendor/ + manifest + gate) is adopted
(`docs/decisions/2026-12-14-ask-engine-vendoring-ruling.md`). A fourth:
the full predecessor keep/cut sweep, with named return conditions for
every cut (`docs/decisions/archive/2026-12-14-predecessor-keepcut-ruling.md`).

## Working rules

- The remote `main` is protected by the same discipline as the predecessor:
  checks green on the exact head before merge, squash merges, evidence in
  the PR body.
- `CONSTITUTION.md` and `README.md` point at the founding docs; they never
  restate them. When they drift, fix the pointer, not the document.
