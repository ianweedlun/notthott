# data/importer — the dump importer, moved

The end-to-end derivation quickstart (clone → CDN oracle → read model
→ render → gates) lives in `docs/CONTRIBUTING-DATA.md`; this file is
the importer's move provenance and its declared staged dependencies.

The two Python producers from the predecessor tree
(`ianweedlun/notthott` @ `archive/poc-final`, commit `d3710dcc`), moved in
**as a move, not a rewrite** (owner absorption ruling, 2026-12-13). The
proof is `testing/byte_equality.py`, which runs the moved producers against
the pinned golden (`archive/character-sync-golden`, a child of the move
commit re-cut by PR #620 for the report-line change) over the same inputs
and demands identical bytes.

| script | writes |
|---|---|
| `scripts/wow_read_build.py` | the read model `wow_read.db`, one file, replaced atomically |
| `scripts/wow_character_sync.py` | `wow-character/<slug>/`, the roster json, `state/` manifests |

The three siblings (`armory_parse.py`, `character_render.py`,
`client_items.py`) are the minimal import closure — verified stdlib-only,
no vendored third-party code, so no ATTRIBUTION row is owed.

The layout is `data/importer/scripts/` (not `data/importer/` directly)
because both producers resolve their repo root as
`Path(__file__).resolve().parents[3]`; at this depth that is the repository
root, exactly as it was in the predecessor tree.

## Host-local staged dependencies (declared, not hidden)

The committed scripts alone run their hermetic capability modes
(`--self-test`, `--check-bindings`, `--header`, and the character importer
against `testing/fixtures/dumps/`). A **real** read-model build needs the
predecessor tree's gitignored staged data, which does not travel with the
move:

- `db_paths.py` — untracked, lives beside the KB under
  `wow-sync/databases/recipes/wow-forever-db/` in the staged tree; it
  hardcodes host paths and stays host-side by design. `wow_read_build.py`
  imports it only for a real build and refuses by name without it.
- the KB `wow_forever.db`, the durability extract, the recipe trees and the
  polestar quest DB (`quests.json` and siblings) — all inputs to the build,
  all declared in `docs/data-precedence.md`.

A real build from this tree therefore points `NOTTHOTT_HOME` at the staged
checkout (or sets `WOW_KB_TARGET` / `WOW_READ_DB` per `db_paths.py`). That
is exactly how `testing/byte_equality.py --mode read-model` proves the
move on the host; CI proves the same equality hermetically in fixture mode.

## Tests

- `python3 data/importer/scripts/wow_read_build.py --self-test`
- `python3 data/importer/scripts/wow_character_sync.py --self-test`
- `python3 testing/importer_suite.py` — self-tests plus the seam contract's
  section-9 scenarios (truncated-dump refusal, fixture import, vault-stamp
  verify, tamper detection)
- `python3 testing/byte_equality.py` — the move proof; fixture mode is CI,
  read-model mode is host-only and skips by name without `NOTTHOTT_STAGED`
