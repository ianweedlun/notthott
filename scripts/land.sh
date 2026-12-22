#!/usr/bin/env bash
# land.sh — land named commits on main through the PR gate without touching the
# shared checkout or local main.
#
#   scripts/land.sh <topic> <sha>... [--title "PR title"] [--dry-run]
#
# What it does: fetch origin/main -> cherry-pick the SHAs in a throwaway
# worktree -> push HEAD to land/<topic> -> open or refresh the PR -> poll CI ->
# squash-merge -> delete the remote branch -> report the merge SHA.
#
# Walkback: the PR is never merged until its check is green; before that,
# close it. After a merge, revert the squash commit on main.
#
# Env: REPO (default /home/ian/projects/notthott)
#      GH_CONFIG_DIR (default /home/ian/.config/gh)
#      POLL_SECS (default 15), POLL_MAX (default 40)
set -euo pipefail

REPO="${REPO:-/home/ian/projects/notthott}"
export GH_CONFIG_DIR="${GH_CONFIG_DIR:-/home/ian/.config/gh}"
POLL_SECS="${POLL_SECS:-15}"
POLL_MAX="${POLL_MAX:-40}"

die() { echo "land.sh: $*" >&2; exit 1; }

TOPIC="${1:-}"
[ -n "$TOPIC" ] || die "usage: land.sh <topic> <sha>... [--title T] [--dry-run]"
shift
SHAS=(); TITLE=""; DRY=0
while [ $# -gt 0 ]; do
  case "$1" in
    --title) TITLE="${2:-}"; shift 2 ;;
    --dry-run) DRY=1; shift ;;
    -*) die "unknown flag $1" ;;
    *) SHAS+=("$1"); shift ;;
  esac
done
[ ${#SHAS[@]} -gt 0 ] || die "no commit SHAs given"
[ -n "$TITLE" ] || TITLE="$TOPIC"
[ "$DRY" -eq 1 ] || command -v gh >/dev/null || die "gh missing"

git -C "$REPO" fetch origin main --quiet || die "fetch failed"

WT="$(mktemp -d "${TMPDIR:-/tmp}/land.XXXXXX")"
cleanup() {
  git -C "$REPO" worktree remove --force "$WT" >/dev/null 2>&1 || true
  rm -rf "$WT"
}
trap cleanup EXIT

git -C "$REPO" worktree add --detach "$WT" origin/main >/dev/null 2>&1 || die "worktree add failed"

for sha in "${SHAS[@]}"; do
  git -C "$WT" rev-parse --verify --quiet "${sha}^{commit}" >/dev/null || die "not a commit: $sha"
  if ! git -C "$WT" cherry-pick --empty=drop "$sha" >/dev/null 2>&1; then
    git -C "$WT" cherry-pick --abort >/dev/null 2>&1 || true
    die "cherry-pick failed (conflict?) for $sha — nothing pushed"
  fi
done

RANGE="$(git -C "$WT" log --oneline origin/main..HEAD)"
[ -n "$RANGE" ] || { echo "nothing to land: picked commits are already on origin/main"; exit 0; }

CARDS="$(git -C "$WT" log --format=%B origin/main..HEAD | grep -oE 't_[0-9a-f]{8}' | sort -u | tr '\n' ' ' || true)"

echo "== to land =="
echo "$RANGE"
if [ "$DRY" -eq 1 ]; then
  echo "== dry run: nothing pushed =="
  git -C "$WT" diff --stat origin/main..HEAD | tail -3
  exit 0
fi

BR="land/$TOPIC"
git -C "$WT" push origin "HEAD:refs/heads/$BR" >/dev/null 2>&1 || die "push failed"

SLUG="$(cd "$WT" && gh repo view --json nameWithOwner --jq .nameWithOwner)" || die "cannot resolve repo slug"
BODY="$(printf 'Commits:\n%s\n\nCards: %s\n\nWalkback: close this PR unmerged, or revert the squash commit on main.\n' "$RANGE" "${CARDS:-none}")"

PR="$(cd "$WT" && gh pr list --repo "$SLUG" --head "$BR" --state open --json number --jq '.[0].number // empty' 2>/dev/null || true)"
if [ -z "$PR" ]; then
  URL="$(cd "$WT" && gh pr create --repo "$SLUG" --base main --head "$BR" --title "$TITLE" --body "$BODY" 2>/dev/null | grep -oE 'https://[^ ]+/pull/[0-9]+' | tail -1 || true)"
  PR="$(echo "$URL" | grep -oE '[0-9]+$' || true)"
fi
[ -n "$PR" ] || die "could not create or find the PR for $BR"
echo "PR #$PR: $(cd "$WT" && gh pr view "$PR" --repo "$SLUG" --json url --jq .url 2>/dev/null)"

# Poll CI + merge state. Output: state|mergeStateStatus|checkCount|pending|bad
verdict() {
  python3 -c '
import json, sys
d = json.loads(sys.argv[1])
checks = d.get("statusCheckRollup") or []
bad, pend = [], []
for c in checks:
    name = c.get("name") or c.get("context") or "?"
    concl = (c.get("conclusion") or c.get("state") or c.get("status") or "").upper()
    if concl in ("SUCCESS", "NEUTRAL", "SKIPPED"):
        continue
    if concl in ("PENDING", "IN_PROGRESS", "QUEUED", "EXPECTED", ""):
        pend.append(name)
    else:
        bad.append(f"{name}:{concl}")
print("|".join([d["state"], d.get("mergeStateStatus", ""), str(len(checks)), ",".join(pend), ",".join(bad)]))
' "$1"
}

i=0; updates=0
while :; do
  J="$(cd "$WT" && gh pr view "$PR" --repo "$SLUG" --json state,mergeStateStatus,statusCheckRollup 2>/dev/null)"
  V="$(verdict "$J")"
  IFS='|' read -r ST MS NCHK PEND BAD <<<"$V"
  if [ "$ST" != "OPEN" ]; then
    die "PR #$PR is $ST (not merged) — inspect: gh pr view $PR --repo $SLUG"
  fi
  if [ -n "$BAD" ]; then
    die "CI failed on PR #$PR ($BAD) — PR left open; nothing merged"
  fi
  if [ "$MS" = "BEHIND" ] && [ "$updates" -lt 3 ]; then
    (cd "$WT" && gh pr update-branch "$PR" --repo "$SLUG" >/dev/null 2>&1) && updates=$((updates+1))
  fi
  if [ "$MS" = "CLEAN" ] && [ -z "$PEND" ] && [ "$NCHK" -gt 0 ]; then
    break
  fi
  i=$((i+1))
  if [ "$i" -ge "$POLL_MAX" ]; then
    die "timed out waiting for CI on PR #$PR (state=$ST mergeState=$MS pending=$PEND) — PR left open"
  fi
  sleep "$POLL_SECS"
done

(cd "$WT" && gh pr merge "$PR" --repo "$SLUG" --squash) >/dev/null 2>&1 || die "merge command failed for PR #$PR"
git -C "$WT" push origin --delete "$BR" >/dev/null 2>&1 || true

J="$(cd "$WT" && gh pr view "$PR" --repo "$SLUG" --json state,mergeCommit,url 2>/dev/null)"
STATE="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["state"])' "$J")"
MERGED="$(python3 -c 'import json,sys; d=json.loads(sys.argv[1]); print((d.get("mergeCommit") or {}).get("oid",""))' "$J")"
URL="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["url"])' "$J")"
[ "$STATE" = "MERGED" ] || die "PR #$PR state is $STATE after merge — check: $URL"

git -C "$REPO" fetch origin main --quiet || true
echo "== landed =="
echo "pr:    $URL"
echo "merge: $MERGED"
echo "walkback: git -C $REPO revert $MERGED (via a new land.sh PR) or revert in a PR"
echo "next (on the serving host): bash /home/ian/notthott-serve/deploy.sh $MERGED"
echo "release (optional):         gh release create wave-$TOPIC --repo $SLUG --target $MERGED --generate-notes"
echo "note: local main untouched; shared checkout untouched"
