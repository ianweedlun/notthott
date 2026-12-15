# Client data source: Blizzard source only (owner ruling)

**Date:** 2026-12-15
**Ruling by:** the owner, in chat
**Amends:** `2026-12-14-client-oracle-cdn-extraction-ruling.md` — the
mechanism constraint ("CDN only, no client installer") is lifted. The
content ruling of that document stands: our own extraction is tier 1,
pins and hashes are how a source becomes oracle-grade.

## The ruling

Client data must come from a **Blizzard source**. Both the unauthenticated
CDN assembly and the Battle.net installer (including the owner's installed
client) qualify. The mechanism is chosen by least resistance, not doctrine.

The owner also struck the "331 GB client data size" figure as made-up: no
measurement in the repo supports it, and the owner's installed client is
**99 GB**. No sizing or path decision may ride on the 331 number.

## What survives unchanged

1. **Provenance.** A source becomes oracle-grade the same way regardless of
   mechanism: pin the build config, hash-verify extracted content against
   the content keys we already hold. A Battle.net-installed client is a
   content-addressed CASC store — every file verifies against the same
   encoding/root keys the CDN assembly pins. Determinism is unaffected.
2. **No brute force against Blizzard** (`wow-forever` skill hard rule 2)
   still governs *how* live services are touched. An owner-directed
   install through the official launcher on the owner's own machine is
   normal player traffic, not a probe. Agent-driven retry loops, repeated
   install-flag probes, and auth-flow automation remain banned.
3. **Watches and re-pins.** `client_build_watch.py` and the census pin
   apply whichever source feeds the oracle; the live versions endpoint
   still names the build (as of this ruling: 1.60.1.71427, matching the
   pinned oracle exactly).

## Consequences

1. The 2026-12-14 line "no client installer is needed" is demoted from
   rule to observation.
2. The `wow-forever` skill's hard rule 1 is reworded to "Blizzard source
   only" with this doc as the record.
3. The 331 GB figure is struck everywhere it may appear; cite 99 GB
   (owner's installed client, 2026-12-15) or measure before claiming size.
