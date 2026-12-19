### Added

- `site/serve/deploy_bleeding_edge.py` — deterministic hardening for the
  bleeding-edge lane (no model in the loop, no clock/random in rendered
  output):
  - **Preflight before any move:** `fetch origin`, resolve the target
    (`origin/main`, or `--sha` for QA), refuse an unresolved/not-fetched
    target, refuse a normal deploy whose target is not `origin/main`, and
    refuse a shared checkout with tracked changes or untracked paths outside
    the lane allowlist *before* HEAD moves. `checkout` re-checks the tree
    immediately before detaching HEAD, and a failed deploy restores the
    shared checkout to the previous HEAD (the live process is only restarted
    by rollback/verify, after the tree/stamp decision).
  - **Untracked inputs are explicit, not mixed in:** the lane uses
    `git status --porcelain --untracked-files=all` so allowlisting is per
    file, not per directory. Allowed: `changelog.d/` (operator fragment),
    `site/dist/` (live serve root), the host report
    `wow-sync/router/data/asset-renders.json`, the read-model build output
    `wow-sync/databases/recipes/wow-forever-db/`, renderer build outputs
    `site/render/target/`/`target/`, `__pycache__`/test/lint/cargo caches,
    and `*.pyc`. These are host/build outputs; the candidate is a fresh
    renderer output in the lane cache, so an allowed untracked path never
    enters a candidate. Anything else refuses before HEAD moves.
  - **Lane logic pinned to origin/main:** the running lane script must
    byte-match the lane script at `origin/main`, and the page/real/market
    gates run from a separate worktree at `origin/main` (`LANE_TREE`), with
    absolute model/dist paths. App code/target may be a PR head via `--sha`;
    the lane script and the gates are not replaced by PR-head code.
  - **Cold fixture pin in a clean worktree:** the fixture baseline runs in a
    clean worktree of the target, with `make_fixture_golden.py`,
    `item_page_gate.py`, and `gates_common.py` asserted byte-identical to
    `origin/main` (a PR head cannot replace its own gate).
  - **Exact head/stamp:** after checkout, `HEAD == target`; after swap,
    `served.json.sha == target`; after live verify, re-read the stamp and
    refuse/rollback on mismatch. The stamp records sha, lane version
    (lane-script blob at origin/main), target class (`main` vs `pr-head`),
    read-model build (from the read model, not the lane constant),
    `rendered_at`, dist, and sha256 of the read model/report when present.
    The stamp is written atomically (`*.tmp` + `os.replace`) so a crash
    cannot leave a partial file.
  - **Fixed gate order:** cold fixture pin → `page_gate` (when the #709
    figure-plus-absence rule is present in the pinned lane) →
    `real_model_gate` (with `--skip-page-gate` when the lane already ran
    page) → `market_page_gate` (only when `data/market/us-house-111` is
    present) → swap → post-swap live verify. A red gate never swaps; the
    lane restores the previous tree/stamp and restarts the serve unit on a
    live-verify mismatch. The shared checkout is restored to the previous
    HEAD on any failure after checkout.
  - **Post-swap live verify:** restarts the serve unit, runs the `/ask/`
    live smoke (bytes/process/stamp), checks `/`, `/about/`, the build chip
    in the served body, and the zone smoke, then re-reads the stamp. Any
    mismatch rolls the tree and stamp back and restarts.

- `testing/deploy_lane_gate.py` — self-test with fake `git`/runner seams
  (26 checks): stamp fields/read-back and all mismatch refusals (sha, lane,
  target class, build, missing), exact head accept/refuse, dirty-tracked and
  untracked-input refusal without moving HEAD, allowed untracked host
  outputs proceeding, lane-pin mismatch, unresolved `--sha`, PR-head deploy
  recording `pr-head`, exact-head-after-checkout, cold gate pin mismatch,
  red real/market gates never swapping (and restoring the shared checkout),
  swap stamp read-back, stamp-mismatch rollback restoring tree/stamp without
  restarting, live stamp mutation rolling back and restarting, verify
  refusing a stale stamp before work, rollback restoring tree/stamp and
  restarting, and gate order with/without #709/market (including the
  `real_model_gate --skip-page-gate` call).

- `testing/real_model_gate.py` — `--skip-page-gate` so the lane can run
  `page_gate` once from the pinned lane tree and keep the full-corpus gate
  focused on item/precedence.

- `ci.yml` — runs the deploy-lane helper self-test.

- `.github/workflows/heal-behind.yml` — every 15 minutes (plus manual
  dispatch), runs `testing/auto_merge.py heal-behind` to call
  `gh pr update-branch` on open, non-release, non-held PRs that fell
  behind main. It never arms, labels, or merges; the new head re-runs CI
  and the verify lane re-decides. Skips `verify/pass`, drafts, forks,
  held/superseded PRs, and `release/*` branches (owner word required).

### Changed

- `gates()` comment now records the exact order and the #709 conditional;
  `real_model_gate` runs `item_page_gate`, `page_gate` (with the report when
  present), and `precedence_gate`; market is separate and conditional.

### Notes

- The lane script and the self-test are pinned to `origin/main`; the PR
  carries the hardening on top of the current `main` tip. A live deploy still
  requires Dwight/verify at the exact head.