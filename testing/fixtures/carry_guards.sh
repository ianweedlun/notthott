#!/usr/bin/env bash
# Fixture: the carry-forward path must refuse a held/superseded/no-wave PR
# that already carries verify/pass, and must still carry a genuine clean
# update-branch merge.
#
# The `gh` stub is a fake: the carry driver is run against a real local git
# repository (mainline + PR head + the update-branch merge) so the blob and
# parent checks are exercised for real. Run:
#   bash testing/fixtures/carry_guards.sh
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
script="$here/../auto_merge.py"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/bin" "$tmp/origin.git" "$tmp/work"

# --- real git: mainline, a PR branch, and GitHub's update-branch merge -----
git init -q --bare "$tmp/origin.git"
git init -q "$tmp/work"
cd "$tmp/work"
git config user.name Fixture
git config user.email fixture@example.invalid
git config commit.gpgsign false

git commit -q --allow-empty -m base
git branch -M main
git remote add origin "$tmp/origin.git"
git push -q origin main

# The PR owns a.txt; mainline later moves README.md so the carry has work.
git checkout -q -b feature
printf 'a-pr\n' > a.txt
git add a.txt
git commit -q -m "pr change"
verified=$(git rev-parse HEAD)

git checkout -q main
printf 'readme-main\n' > README.md
git add README.md
git commit -q -m "main change"
main_tip=$(git rev-parse HEAD)
git push -q origin main

# GitHub's update-branch merge: first parent = verified PR head, second = main.
git checkout -q -b carry "$verified"
git merge -q --no-edit main
merge=$(git rev-parse HEAD)
git push -q origin "$merge:refs/pull/777/head"
printf '%s\n' "$merge" > "$tmp/merge"

# A crafted two-parent push: a branch with unverified content merged into the
# PR head. Its second parent is not mainline, so the disarm path must reset.
git checkout -q -b side main
printf 'side\n' > side.txt
git add side.txt
git commit -q -m "side commit"
side_tip=$(git rev-parse HEAD)
git checkout -q -b crafted "$verified"
git merge -q --no-edit side
crafted=$(git rev-parse HEAD)

# --- stub gh ---------------------------------------------------------------
cat > "$tmp/bin/gh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH_CALLS"
case "$1 $2" in
  "pr list")
    cat "$FIXTURE/prs.json"
    ;;
  "pr view")
    if [ -f "$FIXTURE/updated" ]; then
      python3 - "$FIXTURE/pr.json" "$FIXTURE/merge" <<'PY'
import json, sys
p = json.load(open(sys.argv[1]))
p["headRefOid"] = open(sys.argv[2]).read().strip()
print(json.dumps(p))
PY
    else
      cat "$FIXTURE/pr.json"
    fi
    ;;
  "api"*)
    case "$*" in
      *update-branch*) touch "$FIXTURE/updated" ;;
      *commits*) cat "$FIXTURE/head.json" ;;
      *) exit 0 ;;
    esac
    ;;
  "pr edit"|"pr merge")
    exit 0
    ;;
  *)
    echo "UNEXPECTED gh call: $*" >&2
    exit 92
    ;;
esac
STUB
chmod +x "$tmp/bin/gh"

export PATH="$tmp/bin:$PATH"
export GH_REPO=ianweedlun/notthott
export PR_NUMBER=777
export FIXTURE="$tmp"
export GH_CALLS="$tmp/calls"

# A PR object carrying verify/pass with the given labels; the head before the
# carry is the verified PR head, and the update-branch merge is what the stub
# reports back once the driver asks GitHub to update the branch.
make_prs() {
  local labels="$1" live="${2:-$verified}"
  cat > "$tmp/pr.json" <<JSON
{"number":777,"state":"OPEN","isDraft":false,"headRefOid":"$live",
 "isCrossRepository":false,"labels":$labels,
 "autoMergeRequest":{"headRefOid":"$live"}}
JSON
  # The list snapshot carries the verified head; the live PR may have moved.
  cat > "$tmp/prs.json" <<JSON
[{"number":777,"state":"OPEN","isDraft":false,"headRefOid":"$verified",
 "isCrossRepository":false,"labels":$labels,
 "autoMergeRequest":{"headRefOid":"$verified"}}]
JSON
}

run_case() {
  local name="$1" labels="$2" live="${3:-$verified}"
  make_prs "$labels" "$live"
  rm -f "$tmp/updated"
  : > "$tmp/calls"
  set +e
  ( cd "$tmp/work" && python3 "$script" carry-forward > "$tmp/out" 2>&1 )
  local rc=$?
  set -e
  if [ "$rc" -ne 0 ]; then
    echo "FAIL [$name]: driver exited $rc" >&2
    cat "$tmp/out" >&2
    exit 1
  fi
}

assert_refused() {
  local name="$1"
  if grep -q -- '--auto' "$tmp/calls"; then
    echo "FAIL [$name]: carry path auto-merged a refused PR" >&2
    grep -- '--auto' "$tmp/calls" >&2
    exit 1
  fi
  if grep -q 'update-branch' "$tmp/calls"; then
    echo "FAIL [$name]: refused PR was update-branched" >&2
    grep 'update-branch' "$tmp/calls" >&2
    exit 1
  fi
  if ! grep -q -- '--remove-label verify/pass' "$tmp/calls"; then
    echo "FAIL [$name]: refused PR was not reset to verify/pending" >&2
    cat "$tmp/calls" >&2
    exit 1
  fi
  if ! grep -q 'REFUSE' "$tmp/out"; then
    echo "FAIL [$name]: driver did not refuse" >&2
    cat "$tmp/out" >&2
    exit 1
  fi
  echo "OK [$name]: refused, not update-branched, reset to verify/pending"
}

assert_carried() {
  local name="$1" head="$2"
  if ! grep -q -- "--match-head-commit $head" "$tmp/calls"; then
    echo "FAIL [$name]: not carried at $head" >&2
    cat "$tmp/calls" >&2
    exit 1
  fi
  if grep -q -- '--disable-auto' "$tmp/calls"; then
    echo "FAIL [$name]: carried PR was disarmed" >&2
    exit 1
  fi
  if ! grep -q -- '--add-label carry/forward' "$tmp/calls"; then
    echo "FAIL [$name]: carry/forward label not set" >&2
    cat "$tmp/calls" >&2
    exit 1
  fi
  if ! grep -q 'FORWARD' "$tmp/out"; then
    echo "FAIL [$name]: driver did not report a forward carry" >&2
    cat "$tmp/out" >&2
    exit 1
  fi
  echo "OK [$name]: clean update-branch merge carried at ${head:0:12}"
}

# Held: a verify/pass PR with hold/owner-decision must never be merged.
run_case held '[{"name":"verify/pass"},{"name":"wave/B"},{"name":"scope/code"},{"name":"hold/owner-decision"}]'
assert_refused held

# Superseded: same, with cull/superseded instead.
run_case cull '[{"name":"verify/pass"},{"name":"wave/B"},{"name":"scope/code"},{"name":"cull/superseded"}]'
assert_refused cull

# No wave label: verify/pass without a wave/* label must not be carried.
run_case nowave '[{"name":"verify/pass"},{"name":"scope/code"}]'
assert_refused nowave

# Stale head: the list and the live PR disagree, so the pass may not cover
# the current head. Refuse and reset without touching update-branch.
run_case stale '[{"name":"verify/pass"},{"name":"wave/B"},{"name":"scope/code"}]' "$main_tip"
assert_refused stale

# Genuine clean update-branch merge must still carry forward.
run_case genuine '[{"name":"verify/pass"},{"name":"wave/B"},{"name":"scope/code"}]'
assert_carried genuine "$merge"

# --- disarm path ----------------------------------------------------------
run_sync_case() {
  local name="$1" head="$2" parents="$3" workdir="${4:-$tmp/work}"
  printf '{"sha":"%s","parents":%s}\n' "$head" "$parents" > "$tmp/head.json"
  rm -f "$tmp/updated"
  : > "$tmp/calls"
  set +e
  ( cd "$workdir" && HEAD_SHA="$head" python3 "$script" sync > "$tmp/out" 2>&1 )
  local rc=$?
  set -e
  if [ "$rc" -ne 0 ]; then
    echo "FAIL [$name]: driver exited $rc" >&2
    cat "$tmp/out" >&2
    exit 1
  fi
}

assert_skipped() {
  local name="$1"
  if ! grep -q 'SKIP' "$tmp/out"; then
    echo "FAIL [$name]: genuine update-branch merge was not skipped" >&2
    cat "$tmp/out" >&2
    exit 1
  fi
  if grep -q -- '--remove-label verify/pass' "$tmp/calls"; then
    echo "FAIL [$name]: genuine update-branch merge was disarmed" >&2
    cat "$tmp/calls" >&2
    exit 1
  fi
  echo "OK [$name]: genuine update-branch merge skipped disarm"
}

assert_disarmed() {
  local name="$1"
  if grep -q 'SKIP' "$tmp/out"; then
    echo "FAIL [$name]: crafted two-parent push was skipped" >&2
    cat "$tmp/out" >&2
    exit 1
  fi
  if ! grep -q -- '--remove-label verify/pass' "$tmp/calls"; then
    echo "FAIL [$name]: crafted push did not reset verify/pass" >&2
    cat "$tmp/calls" >&2
    exit 1
  fi
  if ! grep -q -- '--disable-auto' "$tmp/calls"; then
    echo "FAIL [$name]: crafted push did not disarm auto-merge" >&2
    cat "$tmp/calls" >&2
    exit 1
  fi
  echo "OK [$name]: crafted two-parent push reset and disarmed"
}

# The disarm job checks out the PR head with full history (fetch-depth: 0)
# so the second parent is present for the provenance check.
run_sync_case genuine "$merge" "[\"$verified\", \"$main_tip\"]"
assert_skipped genuine

run_sync_case crafted "$crafted" "[\"$verified\", \"$side_tip\"]"
assert_disarmed crafted

echo "CARRY-GUARDS FIXTURE PASS"