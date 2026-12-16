#!/usr/bin/env bash
# Fixture: a fork PR labelled verify/pass must refuse to arm.
#
# The arm job runs under pull_request_target, which hands a fork PR a write
# token. The fork guard must stop the driver before any merge call. Run:
#   bash testing/fixtures/fork_arm_refuse.sh
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
script="$here/../auto_merge.py"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cat > "$tmp/gh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH_CALLS"
case "$1 $2" in
  "pr view")
    cat <<'JSON'
{"state":"OPEN","isDraft":false,"headRefOid":"abc123","labels":[{"name":"verify/pass"},{"name":"wave/B"},{"name":"scope/code"}],"isCrossRepository":true}
JSON
    ;;
  "pr merge")
    echo "UNEXPECTED: fork PR was merged" >&2
    exit 91
    ;;
  *)
    echo "UNEXPECTED gh call: $*" >&2
    exit 92
    ;;
esac
STUB
chmod +x "$tmp/gh"

export PATH="$tmp:$PATH"
export GH_REPO=ianweedlun/notthott
export PR_NUMBER=777
export EVENT_HEAD=abc123
export GH_CALLS="$tmp/calls"

set +e
out=$(python3 "$script" arm 2>&1)
status=$?
set -e

if [ "$status" -eq 0 ]; then
  echo "FAIL: fork PR was armed (exit 0)" >&2
  printf '%s\n' "$out" >&2
  exit 1
fi
if ! printf '%s' "$out" | grep -q 'REFUSE.*fork'; then
  echo "FAIL: refusal did not name the fork guard" >&2
  printf '%s\n' "$out" >&2
  exit 1
fi
if grep -q '^pr merge' "$GH_CALLS"; then
  echo "FAIL: merge call reached the fork PR" >&2
  exit 1
fi
echo "FORK-ARM REFUSED (exit $status, no merge call)"