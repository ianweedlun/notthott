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

## R8 — The workflow is the only arming path

Auto-merge is armed by the workflow, never by hand. A crew seat sets
`verify/pass` at a cold-verified head and stops; the label change triggers
`.github/workflows/auto-merge-trigger.yml` (read-only, PR merge commit), which
hands off to `.github/workflows/auto-merge-arm.yml`. That arm job runs
default-branch code with a write token via `workflow_run` and refuses to arm
unless `verify/pass` is on the current head (no push between verify and arm) and a
`wave/*` label is present, then arms squash auto-merge pinned to that head
SHA. `disarm-on-push` and `carry-forward-on-main` remain in
`.github/workflows/auto-merge.yml`. A held (`hold/owner-decision`) or superseded
(`cull/superseded`) PR is never armed.

Why two workflows: GitHub blocks `pull_request_target` by default on public
repositories, so the old arm job was `startup_failure` with zero jobs. The
`pull_request` label event is not blocked; `workflow_run` then runs the arm job
from the default branch with a write token. The arm job never checks out or
executes PR code, and the trigger runs with a read-only token. If the repository
later enables the `pull_request_target` Actions policy, the direct event can be
restored, but the trigger/arm pair is the default-policy-safe path and keeps the
write token off PR code.

A real push triggers the synchronize handler, which resets `verify/pass` to
`verify/pending` and disarms auto-merge — a pushed head never stays armed.
The one exception is the workflow's own `update-branch` merge (a push to
main carries open `verify/pass` PRs forward): it updates the branch without
rebasing, and keeps the pass only where every file the PR owns is unchanged
at the new head, marking the carry with `carry/forward`. The carried head
must still be that update-branch merge — two parents, first the verified
head, second an ancestor of main; a post-verify commit, a new file, an
unrelated edit, or a merge with a non-mainline second parent resets to
`verify/pending`. Where an owned file changed, or the update conflicts, the
pass resets to `verify/pending` and the conflict is left for a person.

Running `gh pr merge --auto` directly is an arming defect, not an agent
action; a verify that does not land in a merge is a label defect, not a
reason to arm by hand.

## R9 — premises are named and re-checked by machine

A PR that relies on a decision or receipt names it in a `## Premises` block
in its body, one premise per line, as `docs/decisions/<file>.md@<blob sha at
the time the PR was cut>` (`.github/PULL_REQUEST_TEMPLATE.md` carries the
block; get the sha with `git rev-parse main:<path>`). The `premise-check`
workflow (`.github/workflows/premise-check.yml`) runs on every pull_request
and on every push to main:

- A premise is **stale** when the cited file's blob no longer matches the
  recorded sha, or when the cited decision's header declares itself
  superseded. A stale premise sets `premise/stale` and removes the
  auto-merge arm.
- A PR that adds a file under `vendor/` must screen the candidate and
  record its row in
  `docs/decisions/2026-12-16-prior-art-licence-screen.md` in the same PR.
  A missing row sets `premise/review`. A new Cargo dependency is not a gate
  event (owner ruling 2026-12-18).
- A PR with no `## Premises` block is **ok**: it relies on nothing named,
  so the premise gate has nothing to re-check. *(Amendment 2026-12-17, owner
  order in conversation: the blanket no-block → review rule forced every PR
  to cite something and parked premise-clean work — the whole omnibar wave
  sat in premise/review because its PRs cited no decision. The block is
  required when premises exist; the prior-art screen applies regardless.)*

`premise/review` means the owner (or a proxy) judges whether the PR still
fits the project; `premise/stale` means it cites something that has moved
out from under it. Both block auto-merge. A PR that names premises and
passes the prior-art screen carries neither.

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
