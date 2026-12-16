# The CMaNGOS world DB is retired as a source; our server world DB is our own, derived from the client-data oracle (owner ruling, 2026-12-15)

**Decided by:** Ian, this chat, 2026-12-15 ("the cmangos data is being retired
and we need to use our own db derived from our client-data oracle. Enough.").
Recorded by the agent from the chat.
**Relates to:** `2026-12-15-retire-1121-durability-extract-ruling.md` (the
1.12.1 CSV retirement — this ruling retires its remaining re-stage path),
`2026-12-15-client-data-oracle-and-receipts-ruling.md` (oracle + receipts
doctrine), live deploy card `t_7f06ed32`, tier-2 finding `t_b2c44c01`,
`docs/data-precedence.md`.

## The decision

CMaNGOS data — any vintage, any schema, including a fresh 71427 re-stage — is
**retired as a source for our world data**. There is no "owner re-stages the
server world DB to 71427" action anywhere in the plan; that ask does not exist
and must not be raised again. The server world DB is **our own database,
derived from our client-data oracle** (the pinned `wowf 1.60.1.71427` CDN
extraction), built by the repo's own tooling under the standing contracts:
provenance types, receipts naming the actual oracle, derived values rendered
as computed-tier receipts — never passed off as stored server words.

## What this supersedes

- The landing-sequence step 1 in
  `2026-12-15-retire-1121-durability-extract-ruling.md` ("owner re-stages the
  server world DB to 71427") — dead. Its replacement trigger is our own
  oracle-derived world DB.
- The live-deploy owner gate on `t_7f06ed32` ("owner action: re-stage server
  world DB to 71427") — dead. The card's gate is implementation, not owner
  staging: build the 71427 world DB from the oracle, rebuild the read model,
  restart.
- The Wave 3 "owner input: server world DB re-stage" line in `STATE.md` —
  dead. No owner input on data staging; Wave 3 waits on its own wave gates.
- The tier-2 durability replacement framing on `t_b2c44c01` ("the only full DB
  with the column is cmangos 1.12.1 z2815") — moot. The replacement does not
  come from any third-party full DB; it comes from our own oracle-derived DB
  (computed/derived tier receipts per the fit + validation doctrine).

## Version bumps are routine, not panic (owner, 2026-12-15)

"Seeing a more up-to-date version should not be reason for panic. We should
note the new version and update our database." A new client build (71346 →
71427 → next) is a first-class but ordinary pipeline event:

1. **Note it** — the build watcher and census/manifest record the new build
   key + pins (sha256, BuildConfig).
2. **Update our database** — re-extract from the CDN oracle for the new build,
   re-derive what we derive, rebuild our world DB and the read model.
3. **Redeploy when green** — the usual gates decide, not alarm.
4. **Ledger the diff** — keep a build-to-build ledger of what changed between
   versions (new/changed/removed rows and fields, extraction-vs-extraction).
   That is what the site's **/timeline** is for: the ledger is the data
   behind it. Two censuses make a diff, which is why /timeline waits on two
   (`STATE.md` Wave 4); every completed bump from here on extends it.

A build mismatch between the served read model and the client oracle is a
normal transient during the update, not a deployment emergency and never an
owner escalation.

## Unchanged

- Determinism, provenance-as-type, every number carries source and age.
- The client data is CDN-only — never the owner's installation.
- The receipts doctrine: claim text names the actual oracle tier; computed
  values say "We computed", client values say "the game files say".
- Where the client genuinely cannot answer a field, our derivation rules
  (fit + independent validation, `2026-12-15-client-data-oracle-and-receipts-ruling.md`)
  govern the answer and its receipt — this ruling changes **who owns the
  database** (us, not CMaNGOS), not the honesty rules for what we render.
