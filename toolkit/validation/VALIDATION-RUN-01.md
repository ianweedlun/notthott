# Validation run 01 — real 64-entity slice

Status: historical. Its spell 87 triage was corrected by run 03: the mismatch was
a WotLK 3.3.5a vs WoW Forever 1.60.1 version mismatch in the expectation, not an
export defect. Run 03 is the clean 97/97, no-`--accept` result.

Date: 2026-12-22T01:04:17Z
Build: `wowf` `1.60.1.71542`, locale `enUS`, schema_version `2`, product `wowf`, source `local`, defs_origin `embedded`, defs commit `3a7954cfb8ee4f1132c83cd1859753294ee8964b`.
Export: `/tmp/nt-real-export/wowf-1.60.1.71542.sqlite` (156,938,240 bytes, opened read-only). It has 1,161 tables plus `_hotfixes` (172,532 entries: 46,826 upserts, 13,315 deletes, 37,493 reverts, 74,898 ignored); DBCache status is `applied` with SHA `5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`.
Expected rows: `validation/expected.run01.csv` (97 rows; 64 distinct entities).
Report: `validation/validation-report-run01.json`.
Mismatches: `validation/mismatches-run01.csv`.

## Command

```sh
cd toolkit
PYTHONPATH=. /tmp/nt-test-venv/bin/python -m validation.harness \
  --db /tmp/nt-real-export/wowf-1.60.1.71542.sqlite \
  --expected validation/expected.run01.csv \
  --out validation/validation-report-run01.json \
  --mismatches validation/mismatches-run01.csv \
  --min-entities 50 --max-entities 100
```

Exit status is `1`: the harness found one mismatch. That is the intended
behavior — a finding is not a pass.

## Result

| Metric | Value |
|---|---|
| Entities | 64 (33 items, 31 spells) |
| Checks | 97 (66 item fields: 33 names + 33 item levels; 31 spell names) |
| Match | 96 |
| Mismatch | 1 |
| Expected sources | 2 distinct: Wowhead (WotLK) 88 rows, Warcraft Wiki (current, name cross-check) 9 rows |
| External expected rows | 97 / 97 |
| Export provenance available | 97 / 97 (ratio 1.0) |
| Exit code | 1 (one known mismatch) |

This is a curated 50–100 entity boundary, not a random or statistically
representative sample. It covers starting gear (IDs 25–140), consumables
(117, 118), and class/defense spells. It excludes placeholder/debug entities
and spell 128, whose Wowhead page returned 404. The entity selection rule is
"non-placeholder items/spells with a usable public name/level, spanning gear,
consumables, and spells"; it is recorded here so the run is repeatable.

## Sources and cross-checks

- **Wowhead WotLK** (`https://www.wowhead.com/wotlk/...`) is the primary
  name/level source for 88 rows. It is a public community database, not a
  Blizzard official API. Blizzard does not expose a public per-entity
  expectation API in this access path; the export is the permissioned DB2-derived
  system under test.
- **Warcraft Wiki** (`https://warcraft.wiki.gg/...`) was used to cross-check the
  names of 9 entities (items 25, 35, 36, 37, 38; spells 17, 53, 65, 113). All
  names match. The Wiki is current retail, so it was **not** used for item
  levels: it shows `Worn Shortsword` at level 1, while the WotLK/export layer
  has level 2. Mixing source versions would create false mismatches. Item
  levels come only from the WotLK pages.
- **LineBr 3.3.5a** (`https://db.linebr.com/woltlk/?spell=87`) was consulted
  only for the spell-87 triage. It confirms `Automation Mechanic Immunity`.
  `Windwalk` is a different Cataclysm enchant (spell 74244 per Warcraft Wiki);
  `Windwalking` is a later spell (460478). Neither is spell 87 in this build.

Source terms are display/community references. See
`/home/ian/wow-kb/notthott-legal-rights-matrix.md` and `LEGAL-GATE.md`; this run
does not change the public-launch position.

## Mismatch triage

`spell 87 / name`: expected `Automation Mechanic Immunity`, actual `Windwalk`.

- Wowhead WotLK 3.3.5a and LineBr 3.3.5a identify spell 87 as
  `Automation Mechanic Immunity` (a QAE/immunity spell).
- WoW Forever 1.60.1 spell 87 is `Windwalk` (attack speed +50%, movement speed
  +25%). A fresh `forever-db` re-export from the local install/DBCache also
  returns `Windwalk` with the same effects.
- Triage: **expected-source version mismatch**, not an export defect. The original
  expectation used WotLK/Cata IDs for a Forever build. The export is correct; the
  expectation/source was corrected in `expected.run03.csv` to
  `Windwalk` / WoW Forever (wow-forever.gg). Run 03 re-runs with no `--accept`
  and passes 97/97, exit 0. Run 01/02 remain historical.

No other mismatches were found.

## What this proves

- The harness can consume a real 64-entity / 97-check expected file with two
  external sources, reject client-export provenance, and report source coverage.
- It caught a source-version mismatch (WotLK 3.3.5a vs WoW Forever 1.60.1)
  that a copy-the-export workflow would have hidden.
- It reports `97/97` export provenance coverage and a mismatch CSV.

## Limits / known gaps

- 64 curated entities, not 100; no statistical claim.
- Items cover `name` and `item_level` only. The harness schema also supports
  `class_id`, `subclass_id`, `material`, `icon_id`, `inventory_type`,
  `description`, and `required_level`; those fields are not in this run.
- Spells cover `name` only; `subtext`, `description`, and `aura_description`
  are not in this run.
- Build/locale/hotfix state is pinned from `_meta` and `_hotfixes` (`dbcache_status=applied`, 172,532 entries). There is no DBCache.bin replay inside the export, so hotfix provenance is the recorded entry counts, not a re-executed patch.
- This does not measure uptime, correction turnaround, self-host time, backup/
  restore, or rebuild/upgrade; those are separate scorecard items and remain
  `TBD`.
- If "official" means Blizzard-only, this run does not meet that strict
  definition. It uses public authoritative community references because no
  Blizzard public entity API is available; record that as a gap rather than
  pretending it is an official API.

## Next

1. Run 03 corrects the expectation/source and passes `97/97` with exit `0`
   (no `--accept`) against a fresh re-export.
2. Expand toward 100 entities and more fields with a written field/source matrix;
   keep game build/version explicit per row.
3. For launch: record the separate owner go-ahead and re-check rights G1–G8.