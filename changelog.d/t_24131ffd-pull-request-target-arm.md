### Fixed

- **The auto-merge arm no longer depends on `pull_request_target`.** That event
  is blocked by GitHub's default policy on public repositories, which made the
  arm runs `startup_failure` with zero jobs (the `#617`/`#624`/`#625` label
  runs). Added `.github/workflows/auto-merge-trigger.yml` (label-only, read-only
  token, PR merge commit) and `.github/workflows/auto-merge-arm.yml`
  (`workflow_run`, default-branch code with a write token);
  `auto-merge.yml` keeps the disarm/carry jobs. The arm job resolves the PR
  number/head from the triggering run; the driver still refuses stale heads,
  forks, drafts, held/superseded PRs, and PRs without `verify/pass` or a
  `wave/*` label. A scratch-PR run proved the path: the arm job started, armed
  the PR, and it auto-merged.