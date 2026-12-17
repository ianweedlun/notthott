### Fixed

- `ci.yml`'s "the test run was not empty" step no longer pipes
  `cargo test -- --list` into `grep -q`. `grep -q` exits on the first match,
  the writer takes SIGPIPE and cargo exits non-zero even though the tests
  exist (`m2-geometry`); the step now captures the list to a file and asserts
  it is non-empty and holds test entries (`testing/test_list_gate.sh`, with a
  self-test that rejects the piped form).