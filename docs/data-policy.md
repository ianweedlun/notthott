# Data policy — sourcing and licensing

This document records the owner's decided lines, not the author's inventions.
Transcribed from the Douglas session (Dec 11) idea inventory
(`docs/decisions/archive/2026-12-14-idea-inventory.md`, lines 39-54).

## The four-tier sourcing ladder

1. **Tier 1 — client files you own** (items, spells, maps, formulas; never redistribute art/models)
2. **Tier 2 — Battle.net Game Data API** (licensed, rate-limited) for bulk item/spell facts. Open question on the table: does it expose a WoW: Forever namespace?
3. **Tier 3 — volunteer opt-in player data.** The uploader is the consent surface: visible payload, opt-in default off, privacy page, delete path. The model discussed: Wowhead Client's upload-when-idle — done right.
4. **Tier 4 — Wowhead is citation only. NO crawler, ever.**

Bright lines: no automated scraping, no re-hosting their percentages, no prose copying, no hotlinked icons, no comment harvesting.

## Consent-surface rules for the uploader

Volunteer opt-in player data requires transparent consent. The uploader is the consent surface:
- visible payload
- opt-in default off
- privacy page
- delete path

The model discussed: Wowhead Client's upload-when-idle, done right.

## The CI gate

The proposal on record: `testing/data_policy_gate.py` — a **CI gate that bans
a wowhead fetcher** (inventory lines 51-52). A fetcher means an http-client
call, a configured request target, or crawler tooling aimed at the site. A
citation link in a rendered page is the permitted use and stays untouched;
the gate's `--self-test` proves both directions.
