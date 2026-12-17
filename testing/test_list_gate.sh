#!/usr/bin/env bash
# Assert the Rust workspace's test list is non-empty — without piping it into
# an early-exiting reader.
#
# `cargo test -- --list` streams the whole list to stdout. `grep -q` exits as
# soon as it matches, the writer takes SIGPIPE, and cargo exits non-zero even
# though the tests exist: m2-geometry's list is long enough to hit it, and the
# step then fails — or, under a shell without pipefail, passes after cargo has
# already died. Capture the list to a file and assert on the file: no reader
# closes the pipe early.
#
# Run the CI step:  bash testing/test_list_gate.sh
# Self-test:        bash testing/test_list_gate.sh --self-test
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/.." && pwd)

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT
list="$tmpdir/test-list.txt"

run_gate() {
  cargo test --manifest-path "$root/data/Cargo.toml" --workspace --locked \
    -- --list > "$list"
  test -s "$list"
  grep -q "test" "$list"
}

self_test() {
  local fake tmp failed=0
  tmp=$(mktemp -d)
  fake="$tmp/cargo"
  # 20k lines: more than any pipe buffer, so a pipeline into `grep -q` would
  # SIGPIPE this stub (141) and, under the script's pipefail, fail the gate.
  cat > "$fake" <<'STUB'
#!/usr/bin/env bash
case "${FAKE_MODE:-large}" in
  empty) exit 0 ;;
  fail)  exit 101 ;;
  large) ;;
esac
i=0
while (( i < 20000 )); do
  printf 'test fake_%05d test\n' "$i"
  i=$((i + 1))
done
STUB
  chmod +x "$fake"
  export PATH="$tmp:$PATH"

  if ! FAKE_MODE=large run_gate; then
    echo "SELF-TEST FAIL: a large non-empty list was rejected" >&2
    failed=1
  fi
  if FAKE_MODE=empty run_gate; then
    echo "SELF-TEST FAIL: empty list accepted (zero tests must not pass silently)" >&2
    failed=1
  fi
  if FAKE_MODE=fail run_gate; then
    echo "SELF-TEST FAIL: cargo failure was swallowed" >&2
    failed=1
  fi
  rm -rf "$tmp"
  (( failed == 0 )) && echo "SELF-TEST OK: large list passes; empty and failing cargo die by name"
  return "$failed"
}

if [[ "${1:-}" == "--self-test" ]]; then
  self_test
else
  run_gate
fi