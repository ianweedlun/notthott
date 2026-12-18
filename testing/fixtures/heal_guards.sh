#!/usr/bin/env bash
# Fixture: the heal-behind sweep reads the head commit's date from the real
# REST shape (commit.committer.date, NOT the top-level committer user object)
# and update-branches only settled, candidate PRs — never racing a young head,
# never arming, never labelling.
#
# The stub `gh` returns the exact shape /commits/{sha} serves in production,
# including the trap: top-level "committer" is a USER object with no date.
# Run: bash testing/fixtures/heal_guards.sh
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
script="$here/../auto_merge.py"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/bin"

now=$(python3 -c 'import time; print(int(time.time()))')
settled_date=$(python3 -c "import datetime; print((datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(seconds=7200)).strftime('%Y-%m-%dT%H:%M:%SZ'))")
young_date=$(python3 -c "import datetime; print((datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(seconds=60)).strftime('%Y-%m-%dT%H:%M:%SZ'))")
old_head="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
young_head="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

cat > "$tmp/bin/gh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH_CALLS"
case "$1 $2" in
  "pr list")
    cat "$FIXTURE/prs.json"
    ;;
  "api"*)
    case "$*" in
      *"/commits/"*)
        # The REAL /commits/{sha} shape: top-level committer is a USER
        # object with no date; the date lives under commit.committer.
        head=$(printf '%s' "$*" | sed 's/.*commits\///')
        cat "$FIXTURE/commit-${head:0:4}.json"
        ;;
      *"update-branch"*)
        echo '{"message":"Updating pull request branch."}'
        ;;
      *) exit 0 ;;
    esac
    ;;
  *) echo "UNEXPECTED gh call: $*" >&2; exit 92 ;;
esac
STUB
chmod +x "$tmp/bin/gh"

export PATH="$tmp/bin:$PATH"
export GH_REPO=ianweedlun/notthott
export GH_CALLS="$tmp/calls"
export HEAL_SETTLE_S=3600
export FIXTURE="$tmp"

cat > "$tmp/prs.json" <<JSON
[{"number":101,"state":"OPEN","isDraft":false,"headRefOid":"$old_head",
  "headRefName":"fix/settled","isCrossRepository":false,"labels":[]},
 {"number":102,"state":"OPEN","isDraft":false,"headRefOid":"$young_head",
  "headRefName":"fix/hot","isCrossRepository":false,"labels":[]}]
JSON

# Real-shape commit responses: the trap is baked in.
printf '{"sha":"%s","commit":{"author":{"date":"%s"},"committer":{"date":"%s"}},"committer":{"login":"web-flow"}}\n' \
  "$old_head" "$settled_date" "$settled_date" > "$tmp/commit-aaaa.json"
printf '{"sha":"%s","commit":{"author":{"date":"%s"},"committer":{"date":"%s"}},"committer":{"login":"web-flow"}}\n' \
  "$young_head" "$young_date" "$young_date" > "$tmp/commit-bbbb.json"

: > "$tmp/calls"
set +e
python3 "$script" heal-behind > "$tmp/out" 2>&1
rc=$?
set -e

if [ "$rc" -ne 0 ]; then
  echo "FAIL [driver]: heal-behind exited $rc" >&2; cat "$tmp/out" >&2; exit 1
fi

if ! grep -q "pulls/101/update-branch" "$tmp/calls"; then
  echo "FAIL [settled]: PR #101 (7d-old-shape head) was not update-branched — the date was not read from commit.committer.date" >&2
  cat "$tmp/out" >&2; cat "$tmp/calls" >&2; exit 1
fi
if grep -q "pulls/102/update-branch" "$tmp/calls"; then
  echo "FAIL [hot]: PR #102 (young head) was raced" >&2
  cat "$tmp/out" >&2; cat "$tmp/calls" >&2; exit 1
fi
if ! grep -q "head is younger than the settle window" "$tmp/out"; then
  echo "FAIL [hot]: young head was skipped without the settle reason" >&2
  cat "$tmp/out" >&2; exit 1
fi
if grep -q -- '--auto\|pr merge\|pr edit' "$tmp/calls"; then
  echo "FAIL [lane]: the heal armed, merged, or labelled" >&2
  grep -E 'pr merge|pr edit|--auto' "$tmp/calls" >&2; exit 1
fi
if ! grep -q "HEALED: PR #101" "$tmp/out"; then
  echo "FAIL [report]: settled PR was not reported as HEALED" >&2
  cat "$tmp/out" >&2; exit 1
fi

echo "OK: date read from commit.committer.date; settled PR healed, hot PR skipped, no arm/merge/label calls"
