### Added

- **The client-build watcher keeps a ledger: every live `--watch` run
  appends the observation, and offline `--check` reads it.** The watcher
  was a movement detector with no chronology — a bump between two checks
  left no trace of the intermediate build. Now each live verdict (no-bump
  included) lands as one append-only JSONL line in
  `testing/fixtures/client-build/versions-wowf-ledger.jsonl` (`build`,
  `versions_name`, `outcome`, `recording`, `observed_at` — the clock is
  evidence recording only, the coverage.jsonl `verified_at` status; no
  verify path reads it). The ledger write failing is exit 3: an
  unrecorded observation is a finding, not a shrug. `--check` — CI's
  offline mode — now also validates the ledger when it exists (JSONL,
  required keys, one product family) and flags `pin-stale` (exit 10)
  when the newest observed build is ahead of the recording's: a bump a
  watch saw but the pin never answered is red by name without network.
  No ledger yet means unchanged behavior — it is born with the first
  watch. The ledger carries no sha pin by design: it is append-only, so
  the format gate, not a hash, is its integrity check. Self-test grew
  four plants (agreeing ledger green; malformed, keyless and pin-stale
  ledgers die by name).

Evidence: head 8bd2d812e4 + this change; `--self-test` rc=0 with the
ledger plants each dying by name; one live `--watch` appended
`{"build":71427,"outcome":"no-bump",...}` (observed 2026-12-15T16:33:12Z)
and the subsequent offline `--check` read it green (rc=0).
