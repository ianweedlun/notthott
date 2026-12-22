# Notthott validation — field/source matrix (run 04)

Build: `wowf` `1.60.1.71542`, locale `enUS`, schema_version `2`.
Export: `/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite` (fresh re-export from the
local install with its DBCache; manifest-equivalent to the validated export).
Expected: `validation/expected.run04.csv` (205 rows; 100 distinct entities).
Report: `validation/validation-report-run04.json`.
Mismatches: `validation/mismatches-run04.csv` (header only).

This matrix documents **where every checked value comes from**, what game build /
locale / hotfix it applies to, and what is deliberately not checked. The CSV is
the row-level matrix: one row per `kind,id,field`, with `source`, `url`, and
`retrieved_at` on every row. This file is the field-level and coverage-level
matrix.

## Field matrix

| Field | Kind | Harness support | Source(s) | URL pattern | Retrieved at | Coverage | Excluded / why |
|---|---|---|---|---|---|---|---|
| `name` | item | yes | Warcraft Wiki (current, name cross-check) and/or Wowhead (WotLK), per row | Wiki page or `https://www.wowhead.com/wotlk/item=<id>` | `2026-12-22T01:04:17Z` | 33/33 items | none |
| `item_level` | item | yes | Wowhead (WotLK) | `https://www.wowhead.com/wotlk/item=<id>` | `2026-12-22T01:04:17Z` | 33/33 items | none |
| `quality` | item | yes (`quality` maps `OverallQualityID` to `Poor/Common/Uncommon/Rare/Epic/Legendary/Artifact`) | WoW Forever item page | `https://wow-forever.gg/db/items/<id>/` | `2026-12-22T01:04:17Z` | 20/33 items | 13 items: the wow-forever.gg page has no published quick facts, so quality is not externally sourced. IDs: 35, 45, 61, 79, 80, 85, 117, 118, 121, 127, 129, 139, 140 |
| `name` | spell | yes | run 03 sources for 31 existing spells; WoW Forever class ability list for 36 new spells | Wiki/Wowhead per run 03 row; `https://wow-forever.gg/db/spells/browse/class/<class>/` for new spells | `2026-12-22T01:04:17Z` | 67/67 spells | none |
| `subtext` | spell | yes | WoW Forever class ability list (build `1.60.1.71542`) | `https://wow-forever.gg/db/spells/browse/class/<class>/` | `2026-12-22T01:04:17Z` | 52/67 spells | 15 spells: not a ranked/summon spell in Forever. IDs: 45, 65, 71, 75, 81, 87, 89, 96, 101, 107, 113, 130, 131, 134, 136 |

`quality` is a presentation label for the client's `ItemSparse.OverallQualityID`.
The harness maps the client ID through a fixed enum (`0=Poor`, `1=Common`,
`2=Uncommon`, `3=Rare`, `4=Epic`, `5=Legendary`, `6=Artifact`) and records the
client field as provenance. This is not a client-export source: the expected
value comes from the wow-forever.gg page, and the mapping is a deterministic
presentation enum, not data copied from the export.

## Coverage summary

| Kind | Field | Rows | Entities with at least one row |
|---|---|---:|---:|
| item | `name` | 33 | 33 |
| item | `item_level` | 33 | 33 |
| item | `quality` | 20 | 20 |
| spell | `name` | 67 | 67 |
| spell | `subtext` | 52 | 52 |
| **total** | | **205** | **100 distinct entities (33 items, 67 spells)** |

Run 04 result: **100 entities / 205 checks / 205 match / 0 mismatch / 0
unaccepted / 100% expected-source coverage / 100% export provenance / exit 0**.
The mismatch CSV is header-only. No `--accept` was used.

## Source and build/locale rules

- **One external source per check.** Every row carries one `source`, one `url`,
  and one `retrieved_at`. The harness rejects client-export sources and rows
  missing `url` or `retrieved_at`.
- **Version-correct source per ID.** Forever IDs use wow-forever.gg for Forever
  values. Wowhead WotLK and Warcraft Wiki are used only for legacy item name /
  item_level cross-checks, not for Forever-only quality or subtext values.
- **Build/locale.** All run 04 values are for build `1.60.1.71542`, `enUS`,
  schema_version `2`. The class ability pages are build `1.60.1.71542`; the item
  pages are the current Forever build; Wowhead WotLK and Wiki current pages are
  the cross-check sources recorded per row.
- **Hotfixes.** No run 04 value is tagged to a specific hotfix build. If a value
  changes in a later hotfix, re-run against the new export and update the row's
  source/URL/retrieval time; do not edit the export to make a mismatch disappear.
- **No client-export source.** The export is the thing under test, not an
  expectation source.
- **No guesses.** Missing fields are omitted and listed in the exclusion column;
  they are not filled with a default or with an export-derived value.

## Expected-value corrections

The run 04 first pass had one expectation error, not an export defect: item 44
(`Squire's Pants`) was recorded as `Common`, while the wow-forever.gg page and
the export both say `Poor`. The expected row was corrected to `Poor`; the export
was not edited. After that correction the run is 205/205 match.

## Reproduction

```sh
cd toolkit
PYTHONPATH=. python3 validation/harness.py \
  --db /tmp/reexport-spell87/wowf-1.60.1.71542.sqlite \
  --expected validation/expected.run04.csv \
  --out validation/validation-report-run04.json \
  --mismatches validation/mismatches-run04.csv \
  --min-entities 50 --max-entities 100
```

Expected exit status: `0`. The mismatch CSV should contain only the header.

## Launch position

Run 04 expands coverage to 100 entities and adds item `quality` plus spell
`subtext`, with a written source matrix. It does not change the launch position:
rights G1–G8 remain open and the separate explicit owner go-ahead is not
recorded. Public launch stays **NO-GO**.