Card: t_52952a2e — the owner repin and the lander race (owner-flagged 2026-12-12, ordered built in session).

The repin wrapper holds LOCK_EX on the root-owned repin lock file for its
whole run — verify the advance, then write the manifest. The lander checked
the trust root once at tick start and merged up to a minute later with no lock
and no re-check (evidence: check 18:15:53, merge 18:16:05, manifest written
18:16:35). A merge landing in that window pins bytes nobody verified.

testing/land.py now takes LOCK_SH on the same file around every merge
(read-only: the lock file is root-owned -rw-r--r--, and the lander never
needs write access to the trust root) and re-runs the trust gate under the
lock:

- a tick whose merge collides with a running repin skips by name — "an owner
  repin holds the trust-root lock; nothing merged this tick"
- a gate that reads red on the second, under-lock run is a named skip —
  "trust root moved mid-tick: <why>" — never a merge
- a lock file a root act removed or never created is named in the tick's
  record and the merge proceeds, rather than a guessed halt
- a mid-merge exception releases the lock (try/finally)

land.py is a PINNED file: this PR cannot be auto-landed by design, and its
merge must be followed by the owner's repin — one sitting: drop
docs/qa/autonomy/KILL-SWITCH, merge by hand, repin, release the kill switch.
That sitting is the bootstrap the fix then makes unnecessary: after it, every
repin and every lander tick are mutually exclusive by construction. The
determinism ratchet is untouched — land.py's frozen missing list (replay,
bindings, header) is unchanged; ratchet run: 89 capability script(s), 88
frozen identities, 0 refusal(s).

Script: testing/land.py
Self-test: python3 testing/land.py --self-test
Self-test output: PASS - one lane, oldest first, every skip named, the lock releases (21 canaries: the fence, lock and guard flips — contended repin lock, free lock, absent lock file, mid-tick gate red — each must move a named outcome)
Replay: python3 testing/land.py --dry-run
Replay output: land: queue ... — the live queue's decisions with nothing touched; the shape is frozen debt recorded in .determinism.toml (no --replay surface for this driver yet, frozen 2026-12-06)
Fixture source: the self-test's fake gh views (FakeApi/FakeMerger, testing/land.py itself) — the same fixtures canaries 1-18 run on; the new canaries plant the contention with a real in-process flock
Bindings: python3 testing/land.py --self-test
Bindings output: the flipped reads: with ACCEPTED_PREFIXES emptied nothing merges, with the fence dropped every head merges, with the repin lock held no merge is created (canary 19), with the gate flipped red mid-tick no merge is created (canary 20)
Header: python3 testing/land.py --help
Header output: usage flags now include --repin-lock; no provenance header exists for this driver (frozen debt: replay, bindings, header — unchanged by this PR)

Attack: the race itself — the real root-owned repin lock held exclusive (the wrapper's own LOCK_EX) while the merge path runs on two trees; the committed fixture re-runs it after any land.py change
Attack command: bash testing/fixtures/land/repin-race-attack.sh
Attack output: --- this tree (expects the named skip): NOT-MERGED | land: skip #7 - an owner repin holds the trust-root lock; nothing merged this tick — the merge and the repin are mutually exclusive. --- origin/main worktree (expects the unguarded merge): MERGED | land: landed #7 — the merge is created while the repin lock is held, the race verbatim. Fixture exit 0.
Forced change: repin_guard() takes LOCK_SH on land.REPIN_LOCK around the merge; the gate is re-run under the lock; both refusals are named skips, both planted in the self-test, and the fixture keeps the differential reproducible.

## Not-applicable: no data table touched
