# PR labelling policy — wave, verify, scope, hold and cull labels

**Date:** 2026-12-16
**Ruling by:** the owner (Ian), in conversation this date, answering the
mess of stale heads, merges without a verify, duplicate verifies and
superseded PRs still open. The labels named here already exist on GitHub;
this document is the policy that makes them binding.
**Status:** recorded owner decision.

The labels carry the merge decision, not the PR title. A crew seat opens a
PR, labels it, and only the verify evidence on the label moves it toward
merge. Nothing here is advisory: a label is a state, and the state gates the
merge.

## R1 — Wave labels set merge order

`wave/A` through `wave/D` order the merge so each wave lands on a head the
next wave depends on, never the reverse.

- `wave/A` — the foundation (#613). Merges first.
- `wave/B` — independent PRs. Merge only after `wave/A`.
- `wave/C` — docs-gated and render work. Waits on `wave/A`; its docs gate
  cannot run green on a head that is not the foundation's.
- `wave/D` — addon import proof. Waits on the golden re-cut, so its proof
  runs against the corpus the earlier waves actually produced.

A later wave merged before its dependency is a stale-head defect, not a
scheduling nicety.

## R2 — Verify labels carry the cold-verify result per head

- `verify/pending` is the default on any new head. It says "no verify at
  this head" and blocks auto-merge.
- `verify/pass` is set only by a cold verify PASS at the exact head. It is
  the only verify state that may proceed toward merge.
- `verify/fail` means a cold verify FAIL at the head. It blocks merge.
- A push to a PR resets `verify/pass` to `verify/pending`. The old
  `verify/pass` was for a head that no longer exists.
- Verify evidence is pinned to a head SHA, never to a PR number. A PR number
  does not move; a head does. "Verified" means "verified at this SHA", and
  the label records which.

Two verifies of the same head, or a verify that survives a push, are both
defects. The label answers "has this head been cold-verified", not "has this
PR ever been verified".

## R3 — Only a verified head may arm auto-merge

A PR may arm auto-merge only when it carries `verify/pass`, and only when the
required checks are green: the `contract` job and the `importer` job. A green
check without `verify/pass` is not enough; `verify/pass` without green checks
is not enough. The two move together or the merge does not move.

## R4 — Scope labels decide the docs gate

- `scope/docs` — touches docs, the constitution, AGENTS or the capabilities
  manifest. The docs gate applies.
- `scope/code` — code only. The docs gate does not apply; a code-only PR is
  not held by a docs gate it cannot be expected to satisfy.

This is the owner's ruling from 2026-12-16: the docs gate binds docs PRs,
not code PRs. A PR that changes both carries `scope/docs` and passes the
docs gate like any docs change.

## R5 — hold/owner-decision freezes a PR

`hold/owner-decision` means the PR is blocked on an owner decision. Nobody
merges it and nobody verifies it until the owner clears the label. A hold
outranks every other label: a held PR is not merged even if it carries
`verify/pass` and green checks.

## R6 — cull/superseded closes, never merges

`cull/superseded` marks a PR that another PR replaces. Close it with a
pointer to the replacement. It is never merged, never verified, and never
counted among open work. Leaving it open is a superseded-PR defect.

## R7 — Every crew PR is labelled before it leaves draft

Every PR opened by a crew seat carries a wave label, a scope label and a
verify label before it leaves draft. A PR that reaches review without all
three has not finished being opened; the seat does not hand it off until the
labels are on.
