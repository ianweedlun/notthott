---
name: wow-forever-forensics
description: "WoW Forever build forensics: ID blocks, withheld items."
version: 1.0.0
author: IanWeedlun, Hermes Agent
license: MIT
platforms: [linux, macos, windows]
metadata:
  hermes:
    tags: [wow, forever, datamining, forensics, sqlite, evidence]
    related_skills: [wow-research, video-claim-audit, reddit-reading]
---

# WoW Forever Build Forensics

Use when a WoW: Forever question needs build-level evidence rather than patch notes: what shipped in
which build, what the client is withholding, how fresh an ID block is, or whether a creator's
data-mining claim holds up. Encodes the method reconstructed from @daveondev's public work
(2026-10) and reproduced on local Forever client DBs (2026-12), plus the evidence rules for
auditing video claims about it.

## When to Use

- Detecting withheld/unrevealed items or spells in a Forever export, or dating new content by ID block.
- Reproducing or refuting a "data-mining" claim (ID cutoffs, orphaned maps, same-shape successor items).
- Auditing a video/creator's method: transcripts, frames, quote status tags — pair with `video-claim-audit`.
- Not for Retail/Classic patch history (use `wow-research`) or for redistribution of client assets.

## The confirmed workflow (reference: @daveondev)

1. **Source: wago.tools builds, not a maintained dump.** Pick the *specific build* (e.g. `wowf`
   1.60.1.71309) and record build ID + export date. Never mix builds.
2. **Snapshot trio per round.** Forever build + hotfix overlay, plus a SoD build and an Era build for
   provenance classification (Era / SoD / new-in-Forever). Each snapshot is a SQLite file (`store.db`)
   with build ID, table count and row count on its face. Reference sizes (2026-12-05): Forever
   1.60.1.71309 = 614 tables / 1.80M rows; SoD 1.15.9.68808 = 417 / 0.86M; Era 1.14.4.51001 = 352 / 0.73M.
3. **Model a relational layer on top** (`form.db`, `form_prop`, `GlobalStrings`, item↔spell links).
   The link map is the slow, manual part — do not skip it and then trust counts.
4. **Withheld = absent `ItemSparse` row.** `Item` and the effect tables persist; `ItemSparse` (name,
   ilvl, stats, quality) arrives only when the server reveals the item. Verify by diffing the *same
   build* with and without hotfix/dbcache — additions arrive in consecutive-ID runs, zero deletions.
5. **Classify new content by ID range.** Spells/items above the last SoD-shipped block are new Forever
   content (`SpellName`, 240 ID ranges; Era / SoD-only / neither). Counts: ~32k items ≈ 17.9k Era /
   7.1k SoD / 7.1k new; 25.6k with head / 6.4k withheld.
6. **Detect obfuscation as ID gaps.** Deliberate jumps leave huge empty blocks shared across `Item`
   and `ItemSparse` (74k–158k wide in 1.60.x). A gap seam needs its own anchor (binding strings,
   build dates); monotonic dating only works inside a block.
7. **Tooltip-render from raw tables** (Python `render.py` decoding modifiers) to read candidate items,
   then **verify in-game with a scraping add-on** (server vs cache counts) — the cheapest check
   against snapshot lag.
8. **Seal guesses, then score.** Write a timestamped guess file (sealed date + source build), score
   it against a later build, and publish the diff UI with "same / differs / not guessed" buckets.
   Accuracy claims without a seal are not auditable.
9. **Dating rule:** a ship-date cutoff is an **upper bound** ("anything below this ID existed before
   that date"), never a creation date. Jumps, reused IDs and ticket ordering break per-ID inference.

## Auditing a claim about this method

- Status tags: `confirmed` / `inferred` / `unconfirmed`; every row carries video ID + timestamp +
  verbatim quote + evidence medium (transcript / frame / DB / comment).
- **Frames beat transcripts** for tooling questions: check title bars for script names, app tabs,
  dashboard legends. If nothing shows an editor/terminal/chat, the authorship question stays open —
  "no public evidence" is the finding, not a gap to fill with a guess.
- **Animated dashboards:** a frame grabbed mid-animation lies (bars fill over seconds). Capture the
  settled state before quoting a number from it.
- **Auto-captions:** proper nouns are homophones (a leadership name came out "Ian" for "Ion");
  a spoken table name may split into words ("item sparse"). Grep case-insensitively on token splits
  before claiming a term was never spoken.
- **Sums ≠ spoken totals:** "every single one accurate" next to a dashboard showing "18 differ" and
  large "not guessed" buckets is overstated; quote the caveat with the claim.
- Unauthenticated Reddit is dead from datacenter IPs (403/404); get OAuth app credentials or a
  human-supplied permalink, and record the attempt log rather than fabricating a thread.

## Pitfalls

- Reusing Retail/Classic patch dates for Forever builds — Forever has its own version line (1.60.x).
- Treating placeholder names (`NOT USED`, `UNUSED`, `deprecated`, `[DNT]`) as the withholding
  mechanism. They are legacy junk; withholding is row absence.
- Assuming a build export equals live server state — hotfix overlays and build IDs differ.
- Reporting funnel counts (5,000 → 3,000 → 770 → 200 → 189) as reproducible: they need the
  unpublished link map and hand-curated names.
- Citing a chapter title from video metadata as if it were spoken.

## Known open questions (as of 2026-12)

- Author of the renderer/graph app: unverified (stream self-description says Claude Code, no
  on-screen proof in method videos; comment-section consensus says Claude-assisted visualizers).
- Apparent funnel counts and the 384-item sealed guess set not reproducible from local tables.
- Map 3104 is a genuine orphan (0 AreaTable children, MapType 1); his "shares ocean with only EK and
  Kalimdor" detail is off (six other maps share liquid 1250).
