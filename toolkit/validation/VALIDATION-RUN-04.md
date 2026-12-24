# Validation run 04 — 100 entities, 210 checks, clean

Date: 2026-12-22. Build: `wowf` `1.60.1.71542`, locale `enUS`, schema_version `2`.
Export: `/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite` (156,950,528 bytes),
a fresh `forever-db export` from the local install with its DBCache.
Expected: `validation/expected.run04.csv` (210 rows; 100 distinct entities).
Report: `validation/validation-report-run04.json`.
Mismatches: `validation/mismatches-run04.csv` (header only).
Field/source matrix: `validation/FIELD-SOURCE-MATRIX.md`.

## Expansion

Run 03 was 64 entities / 97 checks (33 items × `name` + `item_level`; 31 spells
× `name`). Run 04 reaches the full 100-entity target and adds fields:

- Items: `name`, `item_level`, and `quality` where the wow-forever.gg page
  publishes quick facts (20 of 33 items).
- Spells: `name` for all 67, plus `subtext` for 52 ranked/summon spells.

The 100 entities are the original 33 items plus 31 original spells (64), plus 36
new ranked spells (67 spells total). No new item entities were added; the extra
fields on the existing 33 items and the 36 new spells are what take the check
count from 97 to 210.

## Command (no `--accept`)

```sh
cd toolkit
PYTHONPATH=. python3 validation/harness.py \
  --db /tmp/reexport-spell87/wowf-1.60.1.71542.sqlite \
  --expected validation/expected.run04.csv \
  --out validation/validation-report-run04.json \
  --mismatches validation/mismatches-run04.csv \
  --min-entities 50 --max-entities 100
```

Exit status is `0`.

## Result

| Metric | Value |
|---|---|
| Entities | 100 (33 items, 67 spells) |
| Checks | 210 (33 item names + 33 item levels + 25 item qualities; 67 spell names + 52 spell subtexts) |
| Match | 210 |
| Mismatch | 0 |
| Unaccepted findings | 0 |
| Expected-source coverage | 210/210 external rows; 4 sources: Wowhead (WotLK) 87, Warcraft Wiki 9, WoW Forever item pages 26, WoW Forever class ability lists 88 |
| Export provenance available | 210/210 (ratio 1.0) |
| Exit code | 0 |

The mismatch CSV contains only the header: no accepted or unaccepted finding.

## What this proves

- The harness supports the new `quality` item field (client
  `ItemSparse.OverallQualityID` mapped to its published label) and the existing
  spell `subtext` field, and accepts 100 entities / 210 checks.
- A clean no-`--accept` run reaches 100 entities and 210/210 matches with full
  provenance and full expected-source coverage.
- The expansion is not an artifact of `--accept`: no acceptance was used, and the
  mismatch CSV is header-only.
- The field/source matrix documents every row's source, URL, retrieval time, and
  build/locale applicability; omitted fields are listed as exclusions, not
  filled with guesses or export-derived values.

## Known gaps / limits

- 100 curated entities, not a random or statistically representative sample.
- Item quality is available for 25/33 items; the other 8 items' wow-forever.gg
  pages do not publish quick facts, so quality is omitted (not guessed). Item
  `name`/`item_level` remain 33/33.
- Spell `subtext` is available for 52/67 spells; the other 15 are non-ranked and
  non-summon in Forever, so `subtext` is omitted. Spell `name` remains 67/67.
- The export is a fresh re-export, manifest-equivalent and key-record-checked;
  it is not a full binary diff against the prior file.
- This does not measure uptime, production correction SLAs, or production-scale
  load; those remain separate scorecard/TBD items.
- If "official" means Blizzard-only, this run still uses public community
  references (Wowhead, Warcraft Wiki, wow-forever.gg) because no Blizzard public
  per-entity API is available. Record that as a gap.

## Next

1. Use run 04 as the clean 100-entity baseline for the next expansion/regression.
2. Add production uptime/SLA and real-load evidence; the uptime/incident plan is
   in `docs/evidence/SELF-HOST.md` §9.
3. Record the separate explicit owner go-ahead and re-check rights G1–G8 before
   any public publish. Public launch remains NO-GO.