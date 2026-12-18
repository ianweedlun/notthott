
## R10 — a reset PR is healed back into the lane, not stranded

When main advances, `carry-forward` keeps `verify/pass` only where the PR
owns the carry. A PR whose pass reset (an owned file changed, a conflict, a
disarm) carries no label and is invisible to the carry pass — before
2026-12-18 nothing drove it back into the merge lane, so every later main
advance stranded it further until a person clicked update branch by hand.

The rule: on every push to main, after the carry pass, the
`carry-forward-on-main` job sweeps open PRs that carry no `verify/pass` and
runs `update-branch` on them (`testing/auto_merge.py heal-behind`). The
sweep's only operation is the update-branch REST call: no arming, no labels,
no PR code checked out or executed. A healed PR carries no `verify/pass`, so
the merge still waits for a cold verify at the new head — the same bar the
manual click had, minus the human step. The sweep refuses to race a live
worker: it skips a PR whose head commit is younger than a 45-minute settle
window (`HEAL_SETTLE_S`), aged by the head commit's own date. It never
touches a PR carrying `verify/pass` (the carry pass owns those), a fork, a
draft, a held (`hold/owner-decision`) or superseded (`cull/superseded`) PR,
or a `release/*` branch — release-branch mutations remain an owner decision.
A PR whose update-branch conflicts is logged and left for a person: conflict
resolution is implementer-card work, never a workflow action.

Source: recorded owner decision, 2026-12-18 — the owner asked for the
manual update-branch step to be removed ("I've been clicking update branch
so I can see auto-merge happen but think we could remove the extra step")
and approved the widened sweep ("Fix please") with the trust argument that
the heal adds no new operation to the write-token workflow and cannot merge
anything, because the verify/pass gate is untouched.
