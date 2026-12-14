# Market data answers from the Battle.net API (owner ruling)

**Date:** 2026-12-14 (late)
**Ruling by:** the owner, in chat
**Recorded under:** the strategy-queue standing rule; amends the
extraction run that left market features "unresolved"

## The ruling

The disenchant EV calculator and market pages (CAPABILITIES row 6) are
**not blocked on a missing source**. The Battle.net Game Data API is
the ruled source for auction/market data — standing authority R1 rung 2
(`2026-12-14-standing-owner-authority.md`): "pre-approved when rung 1
leaves a gap the API can lawfully fill." The owner's words on the
ruling: "Blizzard API! Another thing you've forgot we have a source
for already."

## Consequences

1. Market/economy features are cardable now. The open question is the
   same one the idea inventory already carries (L43): **does the API
   expose a WoW: Forever namespace?** The discovery card answers this
   first — no schema assumptions before the probe.
2. Credentials follow R5: the owner stages the API key via the agent
   vault when rung 2 work needs it — one staging ask, never chat, never
   committed. The key's absence does not block discovery of endpoint
   shape.
3. Every market number still carries source and age per the founding
   contract — API-sourced prices render with the API as the source and
   the fetch timestamp as the age, on the same provenance stamps as
   every other field.
