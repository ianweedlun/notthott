### Fixed

- Carry-forward now runs the `arm_decision` guards — OPEN, not draft, not a
  fork, `verify/pass` on the current head, a `wave/*` label, no
  `hold/owner-decision`, no `cull/superseded` — before either the head-moved
  or head-unchanged branch. A held, superseded, no-wave or stale PR is
  refused and reset to `verify/pending` instead of being update-branched and
  auto-merged.
- The disarm path no longer treats any two-parent head as the update-branch
  merge. It skips only when the first parent is the previously verified head
  and the second parent is an ancestor of `origin/main`; a crafted two-parent
  push (an unverified branch merged into the PR head) now resets
  `verify/pass` and disarms. The disarm job fetches full history so the
  second parent can be checked.
- New `testing/fixtures/carry_guards.sh` (stub `gh` over a real local
  repository) covers refused carry, genuine carry, genuine disarm-skip and
  crafted disarm-reset; `--self-test` runs it.