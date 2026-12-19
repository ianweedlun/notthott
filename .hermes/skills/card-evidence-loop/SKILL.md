---
name: card-evidence-loop
description: Implementer ritual for notthott cards — worktree from the card base, gates on the exact head, evidence in the PR. Use when picking up any kanban card that ends in a PR to notthott.
---

# Card evidence loop

The remote `main` is protected: checks green on the exact head before merge,
squash merges, evidence in the PR body. This skill is the ritual; the repo's
`AGENTS.md` is the contract. When they disagree, the contract wins.

## The loop

1. **Read the card.** Note the lane, the base ref, and the named gates.
   If the card names no gates, derive them from `CAPABILITIES.md` — a gate
   exists where a visitor-facing claim needs enforcing, and only there.
2. **Materialise the base.**
   ```bash
   git -C ~/projects/notthott fetch origin
   git -C ~/projects/notthott worktree add .worktrees/<card-id> <base-ref>
   ```
3. **Sanity the head.** `git log -1 --format='%H %s'` — record the exact sha
   you are building on. Every claim you make later is about *this* sha.
4. **Implement.** Stay inside the module table (`AGENTS.md`). A module's
   `may write` column is a hard boundary, not a suggestion.
5. **Run the gates yourself, on the exact head, in the worktree.** Never run
   a subset and call it green. Paste the real output — not a summary of it.
6. **Evidence pack in the PR body:**
   - the head sha
   - each gate's command + verbatim output (or a pointer to CI run on that sha)
   - anything you refuted while working (a refuted claim is a finding, not a failure)
7. **Squash merge only on green-at-head.** If CI is red on your head, the PR
   is not done — no matter how green your local run was.
   - `gh pr checks --watch` and `mergeStateStatus: CLEAN` can be STALE after a
     second push (CI may not have re-run yet; the view can reflect the old
     head). Before merging, query the **check-runs API for the exact head
     sha** and require every required check (`contract`, `importer`)
     `completed` + `success` on that sha. The main-protection ruleset fails
     closed — a merge on an unverified head is rejected with "base branch
     policy prohibits the merge" — and per the constitution's exact-head law
     (law 12) that fail-closed path is the design, not an obstacle.
     Never bypass it with `--admin`.

## Standing directives that outrank a tidy narrative

- **"Remember forge!" (2026-12-14, owner directive):** the ultimate oracle is
  the game data itself, read with polestar's **forge**; third-party exports
  (wago) are a fallback cross-check tier. Own Wow.exe disassembly is in the
  same family: it **derives** formulas the client applies at runtime that are
  otherwise hidden until a client is logged in — rendered as the computed
  tier ("We computed"), never as the server's stored word.
- Owner rulings made in chat get recorded the same hour: edit
  `CONSTITUTION.md` as a numbered law with a one-line `Source:` receipt
  (law 4), card comment for the evidence. Never leave a ruling living only
  in chat scrollback. No new decision documents are written (law 19).

## Hard rules

- **Never plant a defect through a hardlink clone.** A negative control
  that edits a hardlinked copy writes through the shared inode and
  corrupts the original — the 2026-12-14 incident shipped the plant LIVE
  on the served tree (mtime said which file; `diff -rq` against a fresh
  render named it). Plant only on a copy with the link broken first
  (`cp --remove-destination` / `install` / a fresh clone), assert the
  source pristine, and treat any mtime newer than your render on the
  "restored" tree as a failed restore, not a success.
- Uncommitted = unsaved. Commit before any restart, requeue, or handoff.
- Refuted claims go in the PR body and the changelog fragment, not in the trash.
- Do not import code from the predecessor tree except by owner ruling.
- A verdict you did not verify yourself is a rumor. Run it.

## Shared checkout hygiene (operator runs)

The shared checkout is the operator's tree, not a card workspace. If it is dirty with changes this run did not make:

1. Check the board for a RUNNING card on that scope. None → not in flight.
2. Check whether the dirty content is superseded by a merged commit on `origin/main`. If yes, back it up (`git diff > /tmp/<name>.patch`, copy untracked files) and `git reset --hard origin/main`; do not merge the partial.
3. If a live session may still be writing, leave it, report it, and act only on the board.
