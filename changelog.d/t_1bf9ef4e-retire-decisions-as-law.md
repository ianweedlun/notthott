### Changed

- **The decisions directory is retired as a source of law** (owner order
  2026-12-19: "cut everything docs — stale and likely rot"; the constitution
  is the sole home of current law, edited directly with a one-line
  provenance receipt, no new decision documents written). The 32 decision
  documents under `docs/decisions/` (~155 KB) are removed; git history is the
  archive. Every operative rule is folded inline into `CONSTITUTION.md` as
  numbered law with a `Source:` receipt: founding intent (1), the read-model
  seam contract's 20 conformance rules (2), **standing owner pre-approvals
  R1–R6 (3)**, strategy entering through the constitution (4), the artifact
  boundary (5), the ten source laws (6), cookbook link/run lanes (7),
  prior-art R1/R2 and the candidate register (8), licence declarations (9),
  the PR labelling policy R1–R10 (10), release stage names (11), exact-head
  CI (12), bracket-marked quality tiers (13), the Kanban 1.0 contract (14),
  the CI event-heal lane (15), community tooling (16), WoWDBDefs share-alike
  (17), gates (18), and the retirement itself (19).

### Fixed

- **The docs gate now enforces the inverted precedence.** The vendored
  `audit-docs.py` `check_adr` no longer asserts "every decision indexed as
  current law": it refuses a decisions directory and is called from
  `--scope spine` so CI grades it; `.governance/docs-map.json` drops the
  `adr_dir`/`adr_index` mappings, and `ci.yml`'s founding-documents step
  asserts the directory is gone. MANIFEST pins and NOTICE carry the local
  patch.
- **Premises migrate to `CONSTITUTION.md@<blob sha>`.**
  `testing/premise_check.py` re-points `PRIOR_ART_DOC` to the constitution
  (law 8 R2 register, law 17 CC BY-SA), rewrites its docstring and self-test
  plants to the new format, and `.github/PULL_REQUEST_TEMPLATE.md` carries
  the new premise block; blob-sha staleness is unchanged.
- **Stale path tokens re-pointed to constitution law numbers** in
  `testing/vendor_gate.py`, `testing/make_fixture_golden.py`,
  `testing/importer_suite.py`, `testing/ci_event_heal.py`,
  `testing/precedence_gate.py`, `testing/size_gate.py`,
  `testing/max_durability_fit.py`, `testing/auto_merge.py`, `ci.yml`,
  `auto-merge.yml`, `README.md`, `site/golden/model.json`, the three
  cookbooks, and the in-tree skills' routers. `AGENTS.md`'s precedence
  bullet and its citation pointers are the remaining re-point.
