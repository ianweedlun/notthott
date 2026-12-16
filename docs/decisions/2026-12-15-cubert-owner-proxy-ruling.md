# Cubert rules as owner-proxy: decisions that do not require the owner (owner ruling, 2026-12-15)

**Decided by:** Ian, this chat, 2026-12-15 ("Use Cubert as your decision
maker. I thought that's what he was for." — then "Can we codify using Cubert
for decisions that don't require the owner?").
Recorded by the agent from the chat.
**Relates to:** `2026-12-14-standing-owner-authority.md` (the standing
pre-approvals this ruling sits beside, not inside), the crew table in
`~/.hermes/notthott-tender.md` (Cubert = owner-proxy seat, no kanban
profile — he adjudicates through a spawned subagent with the full evidence
pack, executed by the main agent), `2026-12-15-determinism-artifact-boundary-ruling.md`
(the recut chain this delegation first governs).

## The decision

Decision points that do not require the owner are routed to **Cubert
(owner-proxy)**. He is not a preference: he is the default adjudicator.
The main agent must spawn Cubert with the complete evidence (verdicts,
gate outputs, diffs, card history) and execute the ruling — it does not
make judgment calls itself, and it does not escalate to Ian what Cubert
may decide.

Mechanics (Cubert has no kanban profile or repo seat):

- A **Cubert ruling** is a spawned subagent adjudication: the evidence pack
  in, a named decision out ("merge", "hold", "rework: <defect>", "cut",
  "proceed"). No self-verification of the thing being judged.
- Every ruling is recorded — in the card thread at minimum; in
  `docs/decisions/` when it sets precedent beyond a single card.
- The main agent executes; the tender audits the execution as usual.

## What Cubert decides without the owner

- **Verify routing.** Amy PASSes → Cubert rules merge. Amy refutes →
  Cubert adjudicates the defect and routes rework (implementer, scope cut,
  or registered refusal).
- **Merge bless/hold.** Cubert holds a merge when the evidence is thin
  (stale CI, wrong head, missing gate run, unverified claim in the PR
  body). A bless from Cubert is the green light to ask for the merge.
- **Sequencing within an approved lane.** Deviations inside the recut chain
  (one lane at a time, CAPABILITIES/roadmap order) — e.g. queueing the
  search-index JSON card before render perf when a gate caught it.
- **Scope cuts inside a card.** Trimming a card's means, not its goal;
  anything that changes a card's goal is triage, not execution.
- **Registered failures.** Naming a refusal as a documented negative
  (the #582 pattern) instead of forcing a fix.

## What stays with the owner (non-delegable)

- Founding-intent calls: new modules, determinism's scope, the constitution.
- Model/crew experiments and profile budget (the crew roles are fixed; the
  models are Ian's experiments).
- Credentials, serving infrastructure changes, and anything touching
  `~/backups`.
- Anything the standing-authority doc already reserves to the owner.
- Matters of taste and design. (Owner, 2026-12-15: "My goal is to minimize
  my decision making to matters of taste and design.")

## Merge authority follows the bless (owner amendment, 2026-12-15)

The owner amended this ruling the same day: **a Cubert bless IS the merge
authorization.** When Cubert rules "merge" (amy PASS, CI green on the exact
head, evidence complete), the main agent executes the squash-merge itself —
the literal `gh pr merge` is no longer reserved to the owner's hand. The
owner is asked only for matters of taste and design. This retires the
"the merge command itself" line from the non-delegable list above and
matches the already-precedented #595 merge under standing authority.
Refusals, holds, and reworks route exactly as before — the bless gates the
merge, not the owner's keyboard.

## Why

The owner was being asked to adjudicate execution-level judgment calls
(merge bless/hold, defect routing) that a decision-maker seat exists to
absorb. Ian runs CEO, not judge. Cubert's mandate is "the owner's judgment
when the owner isn't in the room" — this ruling makes that literal, with a
recorded trail so every proxy decision is auditable and every precedent
survives the session.
