Card: t_63717d8b — the trustgate timer writes the manifest without a lock; the
owner ruled it worked in session (2026-12-12): one lock file, three writers,
no unlocked pen.

What changed, and why it is the last writer:

- `ops/trustgate/trustgate.py` — the root timer's `guard` auto-advance and
  the CLI `pin` wrote `/etc/notthott/trust-root.sha256` with no lock, so the
  timer (every 15 min; last fired 19:16:32, manifest written 19:16:35) could
  rewrite the manifest between the lander's under-lock gate re-check and its
  merge commit — the same TOCTOU class #481 closed for the wrapper. The
  gatekeeper now takes LOCK_EX on /usr/local/lib/notthott-repin.lock — the
  file the wrapper already holds LOCK_EX on (fd 9) and the lander LOCK_SH —
  around pin_manifest's and guard's verify-to-write critical sections,
  bounded by a 120s deadline: a longer holder is a refusal by name
  (`trust-root-lock-contended`), never a silent stale write. The wrapper's
  child re-locks the inherited fd as a no-op, so the root pair cannot
  deadlock on itself. The gatekeeper's own content defences (refuse an
  unverified advance by name; halt the guard on a moved main — GAP-1) remain
  the inner wall; the lock is the outer one.
- `testing/notthott-repin.wrapper.sh` — passes NOTTHOTT_TRUST_LOCK_FD=9 into
  the scrubbed child environment and refreshes EXPECTED_GATEKEEPER_SHA256
  to the new gatekeeper bytes (5be29f98eab7...), keeping the pair-tripwire
  in lockstep; the owner's single `ops/trustgate/install.sh` applies both.
- `docs/determinism/trust-root-proofs.md` — new section 8: one lock file,
  three writers, the residual (a root act deleting the lock file is loud:
  the lander names the absent state, the gatekeeper refuses
  trust-root-lock-unavailable), and the layering (content defences inner,
  lock outer).

Self-test grows from 32 to 39 checks with the lock class planted three ways:
a free lock is taken and released; a shared holder (the lander's lock) makes
the pin refuse by name and write nothing; the inherited fd re-locks as a
no-op. Also observed live: an unprivileged caller cannot even open the
root-owned lock for writing — the default lock resolves by privilege: root
(timer, wrapper child) takes the shared lock; unprivileged callers (CI,
probes, self-tests) default to no lock so P13 still probes the pin's content
guarantees — `trust-root-lock-unavailable`, fail closed.

The lander needs no change: testing/land.py already takes LOCK_SH on the
same file (#481). This PR touches no PINNED file — ops/trustgate/ is outside
the trust root's pinned set — so it lands unattended and needs no repin; the
root pair install (`sudo bash ops/trustgate/install.sh`) is the owner's
apply step, after which the running timer writes under the lock.

The attack that forced the change: the timer's unlocked window — the same probe the lander fix uses, pointed at the gatekeeper's own write path
Run: python3 ops/trustgate/trustgate.py self-test
Output: self-test: 39/39 checks passed — including "a contended shared lock refuses by name and writes nothing" (trust-root-lock-contended, manifest bytes unchanged) and "the wrapper's inherited fd re-locks as a no-op"; before this change the same suite passed at 32/32 with no lock canary at all, which is how an unlocked production writer survived three days of green gates.
Forced by: acquire_manifest_lock/release_manifest_lock wrap pin_manifest and guard in LOCK_EX on the shared file, bounded and refused by name; NOTTHOTT_TRUST_LOCK_FD makes the wrapper's child reentrant.

Not-applicable: process change to the root gatekeeper and its launcher draft; no capability script and no data table is touched — ops/trustgate/trustgate.py and the .sh draft are outside the watchdog's capability paths by its own exclusion list.
