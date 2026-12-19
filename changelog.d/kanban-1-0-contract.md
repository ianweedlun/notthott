### Added

- **The Kanban 1.0 contract is written law** (owner order 2026-12-18:
  "make sure the 1.0 Kanban contract is enforced and drives the work").
  `docs/decisions/2026-12-18-kanban-1-0-contract.md`, indexed in the
  constitution as current law, states the six rules the board runs on —
  each named with its enforcing mechanism, not left to discipline:
  R1 cards drive the work (REFUSE → one fix card; one verify card per open
  PR unless a cold bless at that exact head already exists; verify is
  cold, exact-head, verdict-only, and accepts only head-pinned CI
  evidence); R2 PR-bound cards declare the completion contract against
  the canonical repo (`ianweedlun/notthott`) so the kernel refuses
  zero-run or stale-head completion; R3 merges are label-armed, never
  manual; R4 CI honesty (exact-head ruleset job, premise checks, the
  event-heal bridge — landed 2026-12-19, timer installed and enabled);
  R5 the served stamp proves every merge; R6 the drivers are deterministic
  — no LLM cron drives the board, both timers live (`notthott-deploy.timer`
  and `notthott-ci-heal.timer`, the latter enabled 2026-12-19; a
  dropped-event stall is handled by the manual fallback named in R4), the
  shared checkout belongs to the deploy lane, and cards never pin skills
  the assignee lacks. Written in the rules-not-rulings format with a
  Source receipt.
