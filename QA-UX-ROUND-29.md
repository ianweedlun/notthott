# QA-UX-ROUND-29 — Re-attack QA23-RED-1 on the deployed build

Date: 2026-12-23
Scope: QA23-RED-1 fix verification ONLY (duplicate `unknown` sentinel options in browse filter selects), plus the regressions named on the card. (Card was titled "round 24"; 24–27 were already in use, so this report renumbered from 28 — main already carried a dwight Card B re-attack as ROUND-28 (PR #100); 29 is the next free number.)

## Deploy gate header

```
deployed_sha   8fed08fc0008298a9ca2882aaa110d9dea4aa27f2b8cb8bb3e96542b6c01c927
target_sha     8fed08fc0008298a9ca2882aaa110d9dea4aa27f2b8cb8bb3e96542b6c01c927
manifest_code  8fed08fc0008298a9ca2882aaa110d9dea4aa27f2b8cb8bb3e96542b6c01c927
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

deployed = target = 8fed08f (PR #99, QA23-RED-1 fix; scope server.py + test_browse_indexes.py only).

## QA23-RED-1 re-attack

Rendered `<select>` blocks scraped from live HTML; `unknown` options counted per select:

| Page | Select | `value="unknown"` options | Label |
|---|---|---|---|
| /quests | zone | 1 | Unknown zone (no zone recorded) |
| /quests | level_unknown | **1** | **Unknown level (no level recorded)** |
| /quests | side | 1 | Unknown side (no side recorded) |
| /npcs | zone | 1 | Unknown zone (no zone recorded) |
| /npcs | level_unknown | **1** | **Unknown level (no level recorded)** |

The RED-1 defect (duplicate sentinel options in the `level_unknown` select) is fixed: exactly one `value="unknown"` option per select, labeled with the "no X recorded" wording. Zone/side sentinels unchanged and single.

## Semantics spot-checks

- `/quests?level_unknown=unknown` → exactly the 3 NULL-level quests: 60860, 60870, 97271. ✓
- `/quests?zone=unknown` → HTTP 200, "Showing 1–50 of **507** results" (matches QA23 count of 507). ✓
- `/quests?level_min=61` → HTTP **400** (bounds 0–60 still enforced). ✓

## Impeccable detector

`impeccable detect <url> --json`:

| Page | 1440x900 | 390x844 |
|---|---|---|
| /quests | rc=0, 0 findings | rc=0, 0 findings |
| /npcs | rc=0, 0 findings | rc=0, 0 findings |

(Note: the 2026-12-22 baseline `footer > div` padding advisory at 390 no longer fires on these pages.)

## Informational, no ticket

`/npcs?level_min=61` and `/npcs?level_min=999` return 200 — NPC level filtering accepts out-of-band values. QA23's F1 rule scoped the 0–60 band to quests ("quest level band"), so this is as-ruled.

## Verdict

**GREEN** — 0 RED, 0 YELLOW. QA23-RED-1 verified fixed on deployed 8fed08f.
