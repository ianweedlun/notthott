# Exact-head CI enforcement — green means green on this sha

**Date:** 2026-12-18
**Ruling by:** the owner (Ian), improvement pick #1 in the owner order this
date, closing the stale-head evidence class the verify lane kept catching.
**Status:** recorded owner decision.

## R1 — The rule

No PR can be called green unless every check-run's `head_sha` equals the PR
head. A check-run green on a parent sha is not evidence for the head; it is
evidence for a commit that is no longer the head. A check-run that does not
exist at the head is not evidence either. This is the receipts contract
applied to CI itself: a green receipt names its source (the head) and its
age (the sha), or it does not render.

The defect this closes: PR #669 shipped a false "Verified" receipt backed by
check-runs green on a stale head, and cold verifies kept finding
`premise-run-missing` on heads whose evidence was quoted from a parent
commit. A startup-failed workflow suite creates zero check runs, which
`gh pr checks` cannot see; a rollup can be green on a sha that is not the
PR head. Nothing in CI refused either shape.

## R2 — The job

A required CI job in the site/data scope group (`exact-head` in
[`ci.yml`](../../.github/workflows/ci.yml)) grades the head on every
`pull_request` and every `push` to main. Its logic is
[`testing/exact_head_gate.py`](../../testing/exact_head_gate.py).

- It reads the PR's `headRefOid` (for a push, the checked-out sha) and the
  PR's whole check-run rollup through the GitHub API. The REST endpoint that
  filters check-runs by a commit sha could never report a stale-head run;
  reading the PR's own rollup is what makes a green-on-a-parent receipt
  visible.
- It refuses `stale-head-check` when any check-run's `head_sha` differs from
  the head, or when `headRefOid` has moved away from the checkout.
- It refuses `expected-run-missing` when a check-run the checked-out tree's
  workflows declare for this event does not exist at the head. A missing run
  is the `premise-run-missing` lie in machine form.
- It refuses `check-runs-api-failed` when the API cannot be read: an
  unreadable API is a refusal, never an absent run.

The job is head-pinned by construction. The checkout is the PR head sha (or
`GITHUB_SHA` on a push), the gate takes the head from that same checkout's
`git rev-parse HEAD`, derives the expected check-runs from that tree's own
workflow files, and refuses if the API's `headRefOid` disagrees. Nothing
floats to a branch name or "latest", so the job cannot pass on a stale head.

It grades which head the evidence describes and that the evidence exists —
never conclusions. The required status checks grade their own conclusions;
grading them here would make the job wait on itself.

## R3 — Expected runs and SKIPPED hygiene

The expected set is derived from the checked-out tree, event- and
action-aware: workflows whose `on:` does not declare this event, whose
`pull_request` types do not include this action (the `labeled`-only
handoffs), or which are `workflow_run` graders, owe no check-run on this
head. A triggered workflow owes every one of its jobs, because GitHub
creates a SKIPPED check-run for a job whose `if:` refuses it.

A **SKIPPED but completed** check-run is fine: it exists, so its head is
proven. A **non-existent** run is not. The `rescan` /
`carry-forward-on-main` SKIPPED patterns on PR #676 stay valid; the new job
must not spuriously fail on them. Extra runs at the same sha and in-progress
runs are tolerated: the gate is not a conclusion gate.

The required CI scope group (`contract`, `importer`, `exact-head`) must
remain in the tree-derived expected set; a tree that drops one has removed
the enforcement the gate grades and refuses `expected-scope-incomplete`.

## R4 — Plants and evidence

The gate's `--self-test` plants both defect classes and asserts each dies by
name, with the named refusal printed into the log: a check-run green on a
parent sha (`stale-head-check`) and an absent expected check-run
(`expected-run-missing`), plus the premise-handoff shape, an absent SKIPPED
run, a moved `headRefOid`, no runs at all, the shipped tree's required scope
group, and a failed API. The PR body carries the unedited self-test output;
CI runs the same plants on its own head.

## What this does not change

- The [PR labelling policy](2026-12-16-pr-labelling-policy.md): `verify/pass`
  is still set only by a cold verify at the exact head, and auto-merge still
  needs `verify/pass` plus green required checks. This job makes the green
  half of that conjunction honest; it does not replace the verify half.
- The existing required checks (`contract`, `importer`) and their path-scoped
  steps.
- The premise-run gate, which reads the Actions runs API for a startup-failed
  suite. The two gates answer different questions: did the premise *run*
  exist, and is every check-run's *head* this head.
