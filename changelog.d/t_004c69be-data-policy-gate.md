### Added

- **The data policy is on paper and enforced.** `docs/data-policy.md`
  transcribes the owner's recorded lines (four-tier sourcing ladder,
  consent-surface rules, bright lines) from the Dec 11 idea inventory;
  `testing/data_policy_gate.py` is the recorded **CI gate that bans a
  wowhead fetcher**: three rules — no http-client call aimed at the site,
  no configured request target in config, no crawler tooling — over
  tracked files only, each rule's planted defect dying by name in
  `--self-test`, citation links untouched (the permitted use). CI runs
  both the self-test and the plain scan.
