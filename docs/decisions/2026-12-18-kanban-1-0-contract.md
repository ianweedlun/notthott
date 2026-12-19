# The Kanban 1.0 contract

**Status:** project rule. Source: recorded owner decision, 2026-12-18
("make sure the 1.0 Kanban contract is enforced and drives the work").

The board drives all work on this project; machines enforce the contract;
agents are hands. Every rule below is enforced by a mechanism, not by
discipline.

## R1 — Cards drive the work

- All implementation enters through cards. A verifier **REFUSE** becomes
  exactly one fix card cut from the refusal's file:line evidence — never a
  re-litigated verify.
- One verify card per open PR, cut at the PR's exact head — unless a cold
  bless at that exact head already exists (check the verifier's recent
  completions first; a duplicate burns the same tokens twice).
- A verify card is cold, exact-head, and verdict-only: real CI on that
  sha, claims re-derived against the rendered output, never a merge. CI
  evidence is valid only when the check-runs carry the PR head — a rerun
  or a heal-dispatch at the exact head qualifies; a green rollup on any
  other sha does not.

## R2 — PR completion contracts bind cards to the repo

Every PR-bound card is created with `completion_contract:
ianweedlun/notthott` (the canonical owner — other spellings are redirects
and must not appear where anything binds or matches). The kanban kernel
gates completion on branch-protection rulesets, required contexts, and
**exact-head check-runs**, refusing missing, pending, failed, stale,
skipped, or **zero-run** evidence. Workers pass `metadata.published_pr`;
the first matching URL binds permanently — a green sibling PR cannot
substitute. Acceptance reads run as the assignee agent's own `gh` login
from its `.env`; a scrubbed shell export does not count.

## R3 — Merges are label-armed, never manual

A cold verify **PASS** arms the PR: the `verify/pass` label at the current
head (or `gh pr merge --auto --squash` at the blessed head, in a
user-initiated turn, when the label lane is down). GitHub's workflows arm
squash auto-merge pinned to that head, disarm on any real push, and carry
`verify/pass` forward across a main advance. No agent merges directly.

## R4 — CI is honest or it is refused

- The exact-head ruleset job refuses a stale-head check-run and a missing
  expected run, by name (`stale-head-check`, `expected-run-missing`).
- The premise check re-verifies every PR's cited premises against main by
  machine; stale premises disarm.
- The event-heal lane dispatches CI at any same-repo head with zero
  check-runs past the event-delay lag — a bridge for dropped events,
  never a path around them. A healed run carries the head sha and is
  genuine evidence. **Landed 2026-12-19:** the script, the in-tree units
  (`testing/systemd/`), the `workflow_dispatch` trigger and the timer
  install are all live; `~/.config/systemd/user/notthott-ci-heal.timer`
  is enabled and the 10-minute tick is armed. The manual fallback
  (rerun or dispatch at the exact head) remains for a host without the
  timer, never as a relaxation of the evidence bar.

## R5 — The served tree proves every merge

A merge is live when the deploy stamp
(`~/.hermes/cache/notthott-deploy/served.json`) equals the new main head.
The deploy lane is deterministic and stamp-gated: it renders, gates, then
swaps, refuses with a named refusal on any red, and never touches the
serve unit.

## R6 — Determinism of the drivers

- No LLM cron drives the board. Recurring duties are deterministic
  scripts on systemd timers (both timers live: `notthott-deploy.timer`
  and `notthott-ci-heal.timer`, the latter enabled 2026-12-19; a
  dropped-event stall is handled by the manual fallback named in R4);
  arming and card-cutting belong to the orchestrating session, in
  user-initiated turns.
- The shared checkout (`~/projects/notthott`) belongs to the deploy lane:
  in-session work commits before the next timer tick or lives in a
  worktree; the tree stays clean.
- Cards never pin `skills` the assignee's profile lacks; a worker that
  cannot boot crash-loops and strands the lane.
