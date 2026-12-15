# The client oracle is our own forge extraction from the CDN (owner ruling)

**Date:** 2026-12-14
**Ruling by:** the owner, relayed in chat (with a live challenge that
corrected the record — see "The hotfix channel" below)
**Recorded under:** card `t_d2c8a3db`; supersedes decision (a) of
2026-12-14 ("wago.tools at the exact build is the client oracle"),
which was the fallback chosen on the day the client install at
`/home/ian/notthott/wow-client` was lost in the reboot (PR #533)

## The ruling

The ultimate oracle for notthott is the game data itself. The source is
**Blizzard's CDN, unauthenticated — no client installer is needed**: the
`wowf` product's data (base archives, patch layer, icons, models, DB2
tables) is published at `us.cdn.blizzard.com/tpr/wow/...`, discovered via
`https://us.version.battle.net/v2/products/wowf/versions`. The card's
"install the Forever client" step shrank to "assemble the data from the
CDN", which also keeps host state smaller and reproducible. The spike
constraint the owner set as he went offline holds for any re-run: shared
host, price every download before its GET, cap parallelism, prefer named
refusal over a heroic run.

## What was measured (evidence, 2026-12-14)

1. **Spike verdict — forge reads the CDN-assembled store.** A CASC store
   assembled from the CDN's archive indices + encoding + root (one
   `data.000` with forge-layout `.idx` files, `.build.info` naming
   `wowf 1.60.1.71427`) is opened by forge 0.2.0 (pinned clone
   `07a8b86ba`) like an installed client: `forge gamedata list` returned
   the full census. Store footprint at this build: ~175 MB host-local at
   `/home/ian/notthott/wow-client`, grown slot by slot, each slot priced
   before its GET.
2. **Census in-tree.** `data/importer/client-oracle/census-1.60.1.71427.json`
   — 1,161 tables at `wowf 1.60.1.71427`, measured by
   `data/importer/scripts/client_extract.py` (PR #544's driver) from our
   own store. The counts the precedence doc's prose cites (2 `loot`
   tables, 26 `quest`, 28 `creature`, no spawn-position table) reproduce
   exactly. `testing/client_build_watch.py --check` now refuses a pin
   whose census is missing or names another build (`census-pin`).
3. **Export.** 35 oracle tables extracted to
   `wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/`
   with `source.json` (per-table rows, sha256, encrypted-section notes).
   This is the layout the ladder cites; it was empty since the reboot.
4. **The wago reconciliation, and why the diffs exist.** 26 tables
   compared: **17 byte-identical**. The 9 divergences differ *only* by
   rows wago holds that our store cannot read — every one is a
   TACT-encrypted section forge skips with the named key (`changed 0`,
   `ours only 0` in all 9 verdicts; e.g. ItemSparse 19,377 vs wago's
   19,466, all 89 missing ids in encrypted sections). wago extracts with
   keys we do not hold; nothing else differs. The card's earlier
   hypothesis ("hotfix state baked in at extraction time") is superseded
   by this stronger, row-for-row explanation. Committed at
   `data/importer/client-oracle/reconcile-forge-vs-wago-1.60.1.71427.json`.
5. **The hotfix channel — the owner challenged the first caveat and was
   right.** The launcher's download channel *is* on the CDN: the 71427
   BuildConfig carries `patch-index`/`patch` and the CDNConfig carries
   `patch-archives`/`patch-file-index`, so in-build data corrections ride
   the same CDN as base data. The record-level hotfix stream is genuinely
   absent: the wowf BuildConfig has **no `hotfix` key** (grep over all
   1,190 lines: only `patch*`), so the per-row DB2 hotfix records retail
   clients get as a PSBS stream do not exist on this product's manifest;
   `forge gamedata hotfix` refuses by name against the CDN store (no
   client Cache). Per-row hotfixes on Forever come from the game server
   at login and live in the server's own data — tier 2's authority, as
   the ladder already says. A future BuildConfig gaining a `hotfix` key
   is a first-class census diff and the early-warning signal.

## Consequences

1. **Tier 1 is our extraction; wago demotes to cross-check.** The wago
   cache at `1.60.1.71427` stays pinned, hash-verified and valid — the
   rendered client stamps keep quoting its bytes **until the consumers
   re-point**, which is its own card (the readers
   `wow-sync/router/scripts/client_items.py` and `hotfix_sweep.py`, the
   renderer's stamp bytes, and the goldens). Never a silent flip.
   **Re-point status: completed by t_5a93f6c6 (2026-12-14).** The manifest's
   tier-1 pins quote the extraction's `source.json`, the renderer stamps
   quote `client-tables/<build>/`, and the readers read the extraction; the
   wago cache stays pinned and hash-verified under `cross_check.wago`. The
   reconcile record's verdicts (17 byte-identical, 9 wago-only divergences,
   0 changed rows, 0 ours-only) are cited wherever the divergence appears.
2. **A newer live build is a re-pin decision**, flagged by
   `testing/client_build_watch.py --watch` (exit 10, `build-bump`). The
   census-pin gate proves the committed census agrees with the pin, so a
   build move is red in CI the same day.
3. **The store assembler is spike-grade today.** The step scripts that
   assemble the store live in the card workspace; promoting them to a
   committed, gated tool is a follow-up card. Until then the oracle
   manifest's `extraction` section is the recipe of record (URLs, config
   hashes, slot pricing, store layout).
4. **Attribution.** forge-gamedata is GPLv3 (AGPLv3-compatible), carried
   via `vendor/MANIFEST.json` clone `polestar-repo` with its NOTICE/
   THIRD_PARTY credits; WoWDBDefs definitions are CC BY-SA 4.0 (clone
   `wowdbdefs`); DB2 data © Blizzard Entertainment. The repository
   commits pins and records, never game bytes.
5. **No model in the loop, determinism everywhere** apply to everything
   exported: the driver's outputs are pure functions of the forge output
   it captured (no clock, sorted, keyed), and encrypted sections are
   skipped with a named note, never guessed.
