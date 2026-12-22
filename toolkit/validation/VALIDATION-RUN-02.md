# Validation run 02 — real 64-entity slice with explicit acceptance

Status: historical. The acceptance was based on a WotLK 3.3.5a vs WoW Forever
1.60.1 version mismatch in the expectation, not an export defect. Run 03 corrects
the expectation/source and passes 97/97 with no `--accept`.

Date: 2026-12-22. Build: `wowf` `1.60.1.71542`, locale `enUS`, schema_version `2`.
Export: `/tmp/nt-real-export/wowf-1.60.1.71542.sqlite` (156,938,240 bytes, read-only; 1,161 tables plus `_hotfixes` with 172,532 entries; `dbcache_status=applied`).
Expected: `validation/expected.run01.csv` (97 rows; 64 distinct entities).
Report: `validation/validation-report-run02.json`.
Mismatches/acceptances: `validation/mismatches-run02.csv`.

## Command

```sh
cd toolkit
PYTHONPATH=. /tmp/nt-test-venv/bin/python -m validation.harness \
  --db /tmp/nt-real-export/wowf-1.60.1.71542.sqlite \
  --expected validation/expected.run01.csv \
  --out validation/validation-report-run02.json \
  --mismatches validation/mismatches-run02.csv \
  --min-entities 50 --max-entities 100 \
  --accept "spell:87:name=Export SpellName 87 is Windwalk; Wowhead WotLK and LineBr 3.3.5a identify ID 87 as Automation Mechanic Immunity. Triaged as an export ID/name mapping defect; DBCache/hotfix is unavailable so this cannot be re-exported here. Accepted as a known export defect for this run; it is not a data fix and launch remains blocked."
```

Exit status is `0`: every failing check is explicitly accepted. The acceptance is
recorded with its reason in the report; the mismatch CSV carries the row with
`status=accepted`.

## Result

| Metric | Value |
|---|---|
| Entities | 64 (33 items, 31 spells) |
| Checks | 97 (66 item fields: 33 names + 33 item levels; 31 spell names) |
| Match | 96 |
| Accepted (known defect) | 1 — `spell:87:name` |
| Unaccepted findings | 0 |
| Expected-source coverage | 97/97 external rows; 2 sources (Wowhead WotLK 88, Warcraft Wiki 9) |
| Export provenance available | 97/97 (ratio 1.0) |
| Exit code | 0 |

The acceptance key was `spell:87:name`. The export's `SpellName` for ID 87 is
`Windwalk`; Wowhead WotLK/LineBr 3.3.5a identify ID 87 as
`Automation Mechanic Immunity`. That is a game-version mismatch: Forever 1.60.1
uses `Windwalk` at 87 (50% melee haste / 25% speed), while WotLK 3.3.5a uses
`Automation Mechanic Immunity`. The export is correct; the expectation/source
was corrected in run 03. Run 02's acceptance is historical and superseded.

## What this proves

- The harness can run a real 64-entity / 97-check slice with two external sources,
  reject client-export provenance, require per-row URL/retrieval time, and report
  provenance and source coverage.
- It can separate an unexplained finding (exit 1) from a documented, accepted
  defect (exit 0) without hiding the row: the acceptance appears in the report
  and the mismatch CSV with its accepted status (the report carries the reason).
- It caught a source-version mismatch (WotLK 3.3.5a vs WoW Forever 1.60.1)
  that copying the export would have hidden.

## Limits / known gaps

- 64 curated entities, not 100; not a random or statistically representative sample.
- Items cover `name` and `item_level` only; spells cover `name` only. The schema
  also supports item class/subclass/material/icon/inventory/description/required
  level and spell subtext/description/aura description; those are not in this run.
- The original spell 87 acceptance was based on a WotLK/Forever version mismatch
  in the expectation; the export is correct. Run 03 corrected the expectation to
  `Windwalk` / WoW Forever (wow-forever.gg) and passes 97/97 with no `--accept`.
  Run 02 is historical and superseded.
- The export has 172,532 `_hotfixes` entries and `dbcache_status=applied`, but no
  DBCache.bin replay inside the export; hotfix provenance is the recorded entry
  counts, not a re-executed patch.
- This does not measure uptime, production correction SLAs, self-host time,
  backup/restore, or a real rebuild/upgrade; those are in
  `PHASE5-MEASUREMENTS-01.md` and `scorecard-run02.md`.
- If "official" means Blizzard-only, this run does not meet that strict definition:
  it uses public authoritative community references because no Blizzard public
  per-entity API is available. Record that as a gap, not an official API.

## Next

1. Run 03 corrects the expectation/source and passes `97/97` with exit `0`
   (no `--accept`) against a fresh re-export.
2. Expand toward 100 entities and more fields with a written field/source matrix;
   keep game build/version explicit per row.
3. For launch: record the separate owner go-ahead and re-check rights G1–G8.