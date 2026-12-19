### Fixed

- `testing/real_model_gate.py` — `--skip-page-gate` is now honored: when the
  lane runs `page_gate` explicitly (on the target tree for a `pr-head`, with
  the bake report), the internal page-gate copy is skipped instead of still
  running the pinned origin/main copy. Previously the flag was accepted and
  ignored, so the lane's explicit target gate could be vetoed by the old
  pinned page gate (npc 15698 named refusal) and the deploy refused even
  though the target's own gate passed.