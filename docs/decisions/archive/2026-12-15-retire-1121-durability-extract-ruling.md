# The 1.12.1 durability extract is retired as a value source (owner ruling, 2026-12-15)

**Decided by:** Ian, this chat, 2026-12-15 ("let's decide this once and for all.
1.12.1 extract needs to be retired"). Recorded by the agent from the chat.
**Relates to:** `2026-12-15-client-data-oracle-and-receipts-ruling.md` (max
durability is tier-2, server), `2026-12-15-max-durability-formula-fit.md`,
`docs/data-precedence.md` (`item.max_durability`), live deploy card
`t_7f06ed32`.

## The decision

The CMaNGOS classic-db 1.12.1 `item_template_durability.csv` is retired as a
**value source** for `item.max_durability`. It can never become current —
upstream tracks the 1.12 era — so "current" for this tier-2 field means one
thing: an extract of `item_template.MaxDurability` from the **server world DB
at build 1.60.1.71427** (CMaNGOS-schema), after the owner re-stages that world
DB *(superseded 2026-12-15: no re-stage exists — the world DB is ours, derived
from the client-data oracle; `2026-12-15-retire-cmangos-world-db-ruling.md`)*.
Upstream CMaNGOS classic-db is demoted to cross-check tier for this field.

## What does NOT happen while the replacement is not yet extracted

- The stale extract's values keep rendering, **with** the replacement-pending
  note (#575, registry-driven). An honest age beats a silent gap: 8,163 values
  are not dropped to look clean.
- The values are **not** replaced by the fitted formula. The fit
  (98.4% within 5 points, MAE 0.72) is a validated **cross-check tier**, never
  the oracle — a prediction is "We computed", not "The game files say".
- The field is **not** moved to tier 1. The client build has no
  `MaxDurability` column; that stands unchanged
  (`2026-12-15-client-data-oracle-and-receipts-ruling.md`).

## What our own Wow.exe disassembly changes

Since #570 the `wow-exe` fetch is reproducible and pinned, and disassembly is
an in-house capability. Its job is **derivation**: the client derives answers
at runtime — the type×quality durability formula and its constants,
repair-cost math — that are otherwise hidden until a client is logged in.
Disassembly recovers those derivations now, first-party, from the shipped
binary:

- A formula recovered from the binary, applied to tier-1 client tables,
  produces values at the **computed tier** — rendered with the "We computed"
  verb, never passed off as the server's stored word.
- The server's stored `item_template.MaxDurability` column remains the oracle
  where it exists, because it captures per-item overrides no formula predicts.
  The computed path answers when the extract cannot, and cross-checks the
  extract when it can. Both paths replace the retired 1.12.1 CSV; neither is
  a third-party claim.

## The landing sequence (pump action once the replacement DB exists)

> **Superseded in part, 2026-12-15** (`2026-12-15-retire-cmangos-world-db-ruling.md`):
> step 1's owner re-stage no longer exists — CMaNGOS data is retired as a
> source entirely, and the world DB is ours, derived from the client-data
> oracle.

1. ~~Owner re-stages the server world DB to 71427 — the same action that
   gates the live deploy (`t_7f06ed32`).~~ Build our own 71427 world DB
   from the client-data oracle — the same work that gates the live deploy
   (`t_7f06ed32`).
2. Pump extracts `item_template.MaxDurability` from the restaged world DB,
   commits the CSV with full provenance pins (build, sha256, licence,
   upstream), and rebuilds the read model from clean main.
3. Cross-check on landing: every extracted value is compared against the
   fitted model; disagreements are rendered as receipts, not auto-resolved.
4. Deploy. The replacement-pending note dies by registry — when the stale
   extract's pin no longer backs any cell, the note has nothing to say and
   stops rendering. No manual un-painting.

## Why the say-it-out-loud was not blocked on this

The acceptance test targets the receipt *component*, not the durability field.
It was satisfied 2026-12-15 on a stable tier-1 receipt (item 25 sell price)
after the owner ruled the original target out of scope precisely because this
retirement was coming (residual `t_e78915d4`, closed).
