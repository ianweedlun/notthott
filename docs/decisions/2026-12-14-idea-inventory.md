# The idea inventory — every good idea we've discussed for notthott.bot

Harvested 2026-12-14 from every source that outlived the conversations:
the ai-memory wiki, the predecessor backup snapshot
(`~/backups/notthott-public-snapshot-20261205.git`), and session
history (Dec 2–14). The owner asked that nothing good get lost; this
document is the answer. Each item cites where it came from. The owner
prunes; the board ships.

## The mission

**A Wowhead killer for WoW: Forever — parity or better, provenance as
the differentiator.** The treasure is first-party data plus a
reproducible pipeline: "protect the treasure" (predecessor
`decisions/protect-the-treasure.md`; memory page
`decisions/charter-2026-12-09.md` carries the charter — 27 numbered
decisions in 8 sections, committed to the predecessor at `828ac01`).

**Release definitions (Dec 7 CEO session):** one final parity pass,
then two consecutive release candidates, then the owner's v1.0
sign-off; v1.1 polish follows. Parity is a **per-behavior register**
(the 240-MP upstream-parity quality bar) — never a blanket claim of
"feature-complete."

**v0.9 ruling (predecessor `decisions/notthott-v09-lan-only-beta.md`):**
the beta is LAN-only, and that is not a limitation to fix.

## Provenance as the differentiator (the core idea)

The number one idea discussed, repeatedly: **every number carries its
source and its age.** Where Wowhead says "4.48%," we say "4.48%, 207 of
4,620 kills, VMaNGOS-derived pre-hotfix, unverified since Dec 10."
This is the founding contract of the reboot (determinism, no model in
the loop, provenance as a type) — and it is the product's spine, not
just its engineering discipline.

## Data sourcing — the ladder and the bright lines (Douglas session, Dec 11)

- **Tier 1 — client files you own** (items, spells, maps, formulas;
  never redistribute art/models).
- **Tier 2 — Battle.net Game Data API** (licensed, rate-limited) for
  bulk item/spell facts. Open question on the table: does it expose a
  WoW: Forever namespace?
- **Tier 3 — volunteer opt-in player data.** The uploader is the
  consent surface: visible payload, opt-in default off, privacy page,
  delete path. The model discussed: Wowhead Client's
  upload-when-idle — done right.
- **Tier 4 — Wowhead is citation only. NO crawler, ever.** Bright
  lines: no automated scraping, no re-hosting their percentages, no
  prose copying, no hotlinked icons, no comment harvesting. The
  proposal on record: `docs/data-policy.md` with a **CI gate that bans
  a wowhead fetcher** (shipped: t_901e2a9a, PR #509, data_policy_gate.py
  live in CI + wowhead-scan in the page gate).
- Drop rates with real denominators are the thing Wowhead cannot be
  beaten on without volunteers — hence the addon.

## The data pipeline (Dec 7 session, committed to the predecessor as `4e1afd9`)

The WoW data discovery sources inventory: local client/Forge
extraction, the Blizzard API, the server dump/KB, player snapshots,
external research — each with freshness cautions and field-ownership
warnings. CDN/tooling threads discussed: wow.tools, blizztrack,
archive.wow.tools build history (for patch pinning against client
builds).

**The addon is the collection arm** (reboot module `addon/`): the
in-game Notthott.bot Addon (fork-time names `HermesAddonDB` /
`HermesAddon.lua` kept on purpose — do not "fix" them). Dumps may hold
**multiple characters** — iterate every key under `characters`, never
assume one; a dump's `["last"]` names only the most recent.
Absence is not zero (predecessor
`wow-sync/NOTES-hermesaddon-dumps.md`, recoverable from the backup
snapshot).

## Feature candidates discussed

- **Disenchant expected-value calculator** — the top-priority feature
  from the auction-house session (memory page
  `notes/site-features-ah-session-review-2026-12-08.md`): fill the TSM
  gap on this server.
- **Fresh-sync comparison features** and auction-economy tooling (the
  AH session list).
- **Market pages** — CAPABILITIES row 6: "What is this worth on my
  house right now, and how old is that answer?"
- **Timeline** — CAPABILITIES row 8: "What changed between builds —
  what did the hotfix touch?"
- **Search & suggest** — row 5; FTS5 trigram tables already live in
  the read model.
- **Spell & recipe pages** — row 2; the recipes group landed (PR #505).

## Serving and delivery ideas

- **notthott.bot** is the public domain; the owner's NPM proxies to
  the LAN host on **:8765** (committed: the serve card and the systemd
  unit shipped from the repo).
- The owner watches **bleeding-edge builds** — serve the edge, not a
  pinned commit (Dec 7 session; the reboot does this by serving the
  current rendered tree).
- The predecessor's `docs/design-system.md` and `docs/serving.md`
  survive in the backup snapshot — recoverable when the site needs a
  look beyond semantic HTML.
- **Gap flagged tonight:** `docs/data-precedence.md` traveled to the
  reboot but its enforcement gate (`testing/precedence_gate.py`) did
  not — ladder rule 5 ("every answer prints which tier answered it")
  is unenforced. A real card. (shipped: t_91841f93, precedence_gate.py
  with self-test plants + client-stamp rules).

## What this maps to

CAPABILITIES.md is the roadmap; the milestone ladder on the notthott
board (M0 liftoff → M1 item page → M2 real corpus → M4 recipes → M3
search → rows 3–8 → 1.0 sign-off) is the march order. M2's recovery
path: the predecessor inventory (above) documents every source; the
server dump/KB must be re-staged from the owner's data — everything
else on the ladder needs no owner input.

> This document is a harvest snapshot taken on December 14, 2026, recording
> the state of the idea inventory at that time. Items are claims made on
> December 14 morning, not live status.
