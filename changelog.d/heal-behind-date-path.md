### Fixed

- **The heal sweep read the head commit's date from the wrong REST level.**
  `/commits/{sha}` puts the date under `commit.committer.date`; the
  top-level `committer` is the GitHub USER object (absent for web-flow
  merges). The first live sweep skipped every candidate with "head commit
  has no date; refusing to race" — reading the user object found no date.
  `testing/fixtures/heal_guards.sh` now replays the real response shape
  against the driver: the settled PR heals, the hot PR is skipped by the
  settle window, and no arm/merge/label call is ever made. The self-test
  kills the wrong-level read by name.
