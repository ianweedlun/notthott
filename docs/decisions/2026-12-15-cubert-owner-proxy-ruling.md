# Decisions that do not require the owner are made by the standing owner-proxy (owner ruling, 2026-12-15)

**Decided by:** Ian, this chat, 2026-12-15 ("Use Cubert as your decision
maker. I thought that's what he was for." — then "Can we codify using Cubert
for decisions that don't require the owner?"), amended the same day ("If
Cubert validates something, it can be merged. My goal is to minimize my
decision making to matters of taste and design.").
Recorded by the agent from the chat.
**Relates to:** `2026-12-14-standing-owner-authority.md` (the standing
pre-approvals this ruling sits beside, not inside),
`2026-12-14-strategy-enters-through-decisions.md`.

## The decision

Decision points that do not require the owner are decided by the **owner's
standing proxy**. The proxy's judgment is the owner's for operational
matters; the owner is consulted only for **matters of taste and design**.

**A proxy validation IS merge authorization.** A validated change (independent
verification PASS at the exact head, CI green, evidence complete in the PR
body) is merged under the repo's normal merge discipline — no separate
owner step. The same-day amendment supersedes any earlier practice of
holding merges for an owner command.

Scope of the proxy's authority:

- Verification outcomes: an independent PASS routes to merge; a refutation
  routes to rework with named defects.
- Merge bless/hold on any staged change (hold when evidence is thin:
  stale CI, wrong head, missing gate run, unverified claims).
- Sequencing within an approved lane; scope cuts inside a card's means.
- Registering a documented negative instead of forcing a fix
  (the #582 pattern).

Non-delegable (owner decides): founding-intent calls (new modules,
determinism's scope, the constitution), credential and
serving-infrastructure decisions, crew and model budget, anything the
standing-authority doc already reserves to the owner, and matters of
taste and design.

## Mechanics are out of tree (owner, 2026-12-15)

Who occupies the proxy seat and how adjudications are convened, recorded,
and executed are **agent-platform mechanics, deliberately not part of this
repository** — this project is meant to be runnable by anyone; its innards
are not its product. Those mechanics are recorded in the owner's local
platform repo (`~/hermes-setup/decisions/2026-12-15-cubert-owner-proxy-ruling.md`)
and the operator's private runbook. This document records the project-facing
governance decision only: what the proxy may decide, and that a
validation merges.
