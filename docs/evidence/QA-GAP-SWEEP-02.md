# QA GAP SWEEP 02 — matrix diff vs sweep 01 + omnibar + /search parity (t_45fb4848)

Date: 2026-12-23. Standing gap sweep round 02 (PLAN.md §18). Sweep 01 is untouched; this is a new dated report.

## 1. Deploy-SHA gate

```
$ /home/ian/notthott-serve/check-sha.sh 915ff6cf7751470a8edc278070cab2f0ed0739b510e0b2d153493ba3ae9c021f
deployed_sha   915ff6cf7751470a8edc278070cab2f0ed0739b510e0b2d153493ba3ae9c021f
target_sha     915ff6cf7751470a8edc278070cab2f0ed0739b510e0b2d153493ba3ae9c021f
manifest_code  915ff6cf7751470a8edc278070cab2f0ed0739b510e0b2d153493ba3ae9c021f
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Deployed build: code 915ff6c (PR #123 squash: GAP-RED-2 + zone.record_api t_b45bc2dc + GAP-YELLOW-2 ask multi-word t_66e315de, plus zone search t_11d911d5/t_d1c727aa), build 1.60.1.71542, key 8974db196b2e67b4609f41ce1a88f552, hotfix applied 5408a3ff9afa…, exported 2026-12-22T01:34:11Z, forever-db v0.2.0. Site build banner verified live in-browser (Code 915ff6c).

Gate note (YELLOW, tooling): the first gate invocation with the abbreviated sha (`check-sha.sh 915ff6c`) printed `verdict MISMATCH — live site is behind/ahead of the target commit` even though `deployed_sha == manifest_code == 915ff6cf…`. The script compares `deploy.commit` (full sha) against the target **as given**, with no abbreviation resolution — any card citing a short sha false-fails the gate. Full-sha invocation MATCHes. No site defect; script fix is one line.

## 2. Probe + matrix diff vs sweep 01

`live_gap_probe.py --base-url https://notthott.weedlun.me --sample 3` run FIRST, before hand checks. Raw JSON: run log (`--json` emit; retained in task workspace `probe_raw.json`). Exit 1 (probe exits non-zero while any cell is MISSING).

Matrix (10 kinds × 10 surfaces = 100 cells): **66 OK, 32 N-A, 2 MISSING.**

Diff vs sweep 01 baseline (9 MISSING) — cell-by-cell:

| Cell | Sweep 01 | Sweep 02 | Fix card verified |
|---|---|---|---|
| zone.search_api | MISSING | OK | t_11d911d5 / t_d1c727aa (zone search) ✓ |
| zone.search_tab | MISSING | OK | t_11d911d5 / t_d1c727aa ✓ |
| zone.record_api | MISSING | OK | t_b45bc2dc (GET /api/v1/zones/{id}) ✓ |
| faction.search_api | MISSING | OK | t_b45bc2dc ✓ |
| faction.search_tab | MISSING | OK | t_b45bc2dc ✓ |
| reputation.search_api | MISSING | OK | t_b45bc2dc ✓ |
| reputation.search_tab | MISSING | OK | t_b45bc2dc ✓ |
| item.media_model | MISSING | MISSING | carded: GAP-YELLOW-1, fry t_413a6b35 brief + slice chain (expected, not re-filed) |
| npc.media_model | MISSING | MISSING | carded: GAP-YELLOW-1, t_413a6b35 (expected, not re-filed) |

All 7 MISSING→OK flips have a matching landed fix card on the board (PR #123 / earlier zone-search landing); no flip is a false positive. No cell flipped OK→MISSING. Remaining 2 MISSING cells are the carded model-viewer brief — no new GAP-RED, no new GAP-YELLOW from the matrix.

## 3. Omnibar + /search parity pass (real browser, live build)

- **Omnibar, zone**: typed `elwynn` → suggestion rows render (items/spells/objects/zones); ArrowDown to the zone row (`/zones/12`, Elwynn Forest), Enter → landed on `/zones/12` (title "🐴 zone 12 — Notthott", H1 "Elwynn Forest"). **1 interaction after typing** — within the ≤2 budget. ✓
- **Omnibar, faction/reputation**: typed `stormwind` → rows include `zone Stormwind Mountains /zones/80`, `faction Stormwind /factions/72`, `reputation Stormwind /factions/72` (both alias kinds route to the faction record, per t_b45bc2dc decision); ArrowDown to faction row, Enter → `/factions/72` (H1 "Stormwind"). **1 interaction.** ✓
- **/search?q=stormwind tabs**: tablist renders `Factions 1 of 1` and `Reputation 1 of 1` tabs alongside All/Items/…/Zones/Dungeons. Faction tab click → rows `/factions/72` labelled faction and reputation. Zone tab → `/zones/80` Stormwind Mountains, `/zones/1519` Stormwind City. ✓
- **Ask multi-word zone parse**: `/ask?q=which quests start in Redridge Mountains` → "36 quests in Redridge Mountains", 36 shown, level-band breakdown 11–15:9 / 16–20:12 / 21–25:12 / 26–30:3 — matches t_66e315de's expectation (zone 44). No first-token ("which") mis-parse. ✓

WHITE (grumble, not filed): the zone record's `<title>` is "🐴 zone 12 — Notthott" while every other record titles by name ("🐴 Stormwind — Notthott"). Cosmetic; H1 and breadcrumb are correct.

## 4. Detector baseline diff

`impeccable detect --json` on `/`, `/search?q=stormwind`, `/zones/12`, `/factions/72`, `/ask?q=…Redridge Mountains` at **1440×900** and **390×844**: **exit 0, CLEAN on all 10 page×viewport runs** — no new findings to triage. Improvement vs the 2026-12-22 baseline: the `body-text-viewport-edge` on `footer > div` at 390 is no longer present on any probed page.

## 5. Verdict

**PASS.** Gate MATCH (deployed = target = 915ff6c, build 1.60.1.71542 / key 8974db19…). Probe: 9 MISSING → 2 MISSING, all 7 flips verified against their landed fix cards, 0 regressions. Omnibar and /search parity: all swept surfaces reach the right record in ≤2 interactions. Ask multi-word zone parse verified live. Detector clean at both widths.

Findings this round: **0 RED, 1 YELLOW** (GAP-SWEEP-02-YELLOW-1, tooling: `check-sha.sh` does not resolve an abbreviated target sha and reports MISMATCH on a matching deploy — full-sha invocation is the workaround). Standing missing cells (item/npc.media_model) remain carded GAP-YELLOW-1 and are not re-filed.
