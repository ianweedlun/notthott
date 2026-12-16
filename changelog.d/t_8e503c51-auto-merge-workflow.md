### Added

- **Auto-merge is armed by a workflow, never by hand.** `.github/workflows/auto-merge.yml`
  (logic in `testing/auto_merge.py`, unit-tested) arms squash auto-merge —
  pinned to the verified head SHA — when `verify/pass` lands on an open,
  non-draft, wave-labelled PR, refusing on a held or superseded PR or when
  `verify/pass` is not on the current head. A real push resets
  `verify/pass`→`verify/pending` and disarms, so a pushed head never stays
  armed. A push to main carries open `verify/pass` PRs forward: `update-branch`
  (never rebase) and keep the pass only where every file the PR owns is
  unchanged at the new head (`carry/forward`); otherwise reset to
  `verify/pending` and leave the conflict. The labelling policy
  (`docs/decisions/2026-12-16-pr-labelling-policy.md`) names the workflow the
  only arming path (R8).

### Changed

- A fork PR never arms or is carried. The ARM job is guarded to
  `github.event.pull_request.head.repo.full_name == github.repository`, the
  driver refuses cross-repository PRs (`arm_decision`, carry skip), and the
  false "fork PR never gets a write token" comment is corrected — under
  `pull_request_target` forks do get a write token, which is exactly why the
  guard exists. A fixture (`testing/fixtures/fork_arm_refuse.sh`) proves a
  fork PR exits 1 with no merge call; CI runs it.
