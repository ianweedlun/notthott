### Changed

- **testing:** the gates' shared plumbing moved into one boring module —
  `testing/gates_common.py` carries `REPO_ROOT`, the named-refusal
  `fail()`, and `sha256_file()`. The 23 scripts that each carried their
  own repo-root discovery line, the 11 gates that each carried their own
  `FAIL <rule>: <detail>` format-and-exit body, and the 3 gates that
  each carried their own chunked digest now import it: 37 duplicated
  definitions deleted, each `fail` reduced to a one-line delegation that
  keeps its gate's exact name, stream (stdout, or stderr where it
  always was), and exit code. Behavior-preserving, proven by running
  all 28 CI-listed gate invocations before and after: 24 byte-identical,
  4 differing only in a wall-clock stamp (byte_equality, by the stamp
  ruling), tempdir names inside refusal evidence, and the no-model
  gate's scanned-file count 96→97 (the new module itself, allowlisted
  deliberately). precedence_gate's `table_after`/`parse_matrix` stay
  put — one consumer each, so they are not shared plumbing, and the
  per-gate plant/die-by-name self-test scaffolding stays per-gate on
  purpose (t_2540eb21).
