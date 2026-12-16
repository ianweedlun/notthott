### Fixed

- **no-model gate:** the vendored docs-governance audit (audit-docs.py under `vendor/docs-governance/`, affaan-m/ecc, MIT) imports its sibling modules `markdown_links` and `module_audit` from the same directory. Those are first-party modules shipped in-tree, but they were not on the no-model gate's allowlist, so the contract CI failed `non-allowlisted-import (markdown_links)` the moment the docs gate landed. Both roots now join the first-party allowlist (added by card t_d3498417, unblocks PR #613); `no_model_gate.py` and `--self-test` green.
