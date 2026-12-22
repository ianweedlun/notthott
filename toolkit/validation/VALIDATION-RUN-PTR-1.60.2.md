# Validation run — PTR 1.60.2.71567 (derived, self-consistency)

Date: 2026-12-22. Build: `wowf` `1.60.2.71567` PTR, locale `enUS`, build key
`9014e1bae2db2fbab584501f1ad5e600`, `source = cdn`, `dbcache_status = missing`.
Export: `/home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite`
(145,866,752 bytes) — private spike data, not in this repository.
Expected: `validation/expected.ptr-1.60.2.csv` (643 rows; 100 distinct entities).
Report: `validation/validation-report-ptr-1.60.2.json`.
Mismatches: `validation/mismatches-ptr-1.60.2.csv` (header only).
Generator: `validation/make_ptr_expected.py`.
Related: `UPGRADE-DIFF-02-PTR.md` (the upgrade diff this run accompanies).

## What kind of check this is

This is a **self-consistency** run, not an independent factual verification.
Expected values are read straight out of the PTR export by SQL (`Item`,
`ItemSparse`, `Spell`, `SpellName`), never through `notthott.schema` or the ask
engine, and then the unmodified harness re-reads the same SQLite file through
`notthott.schema`. A pass means the read model returns what the client tables
say for this build; a failure would mean a column mapping or filter broke under
the 1.60.2 layout. It cannot tell us whether 1.60.2's own values are right —
both sides are the same client data.

Every row is labelled `source = "PTR export self-consistency (derived, internal)"`
with the export file as `url` and `2026-12-22` as `retrieved_at`. The harness
accepts that label because it is neither `client:*` nor `export`/"local export",
but it also counts it as an "external" row in the coverage summary. It is not an
external source and must not be read as corroboration.

## Selection

- 60 items: items present in both `Item` and `ItemSparse` with a non-empty
  `Display_lang`, taken at even intervals across the ID-sorted list.
- 40 spells: spells present in both `Spell` and `SpellName` with a non-empty
  name and at least one non-empty text block, taken the same way.
- Fields emitted only when the raw value is non-NULL. Free-text fields
  (`description`, `subtext`, `aura_description`) are skipped when empty, because
  an empty-versus-empty comparison tests nothing; that removes 117 vacuous rows
  from the first draft (760 → 643 checks, same 100 entities).

The sample is deterministic (no clock, no randomness) — re-running the generator
on the same export reproduces the file.

## Commands

Derive the CSV:

```bash
python3 toolkit/validation/make_ptr_expected.py \
  --db /home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite \
  --out toolkit/validation/expected.ptr-1.60.2.csv \
  --items 60 --spells 40 --retrieved-at 2026-12-22
```

Then the unchanged harness (no `--accept`):

```bash
cd toolkit
PYTHONPATH=. python3 validation/harness.py \
  --db /home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite \
  --expected validation/expected.ptr-1.60.2.csv \
  --out validation/validation-report-ptr-1.60.2.json \
  --mismatches validation/mismatches-ptr-1.60.2.csv
```

`harness.py` is unchanged: no new flags, no PTR-specific code path.

## Result

| Metric | Value |
|---|---|
| Entities | 100 (60 items, 40 spells) |
| Checks | 643 |
| Match | 643 |
| Mismatch | 0 |
| Accepted | 0 (`--accept` not used) |
| Unaccepted findings | 0 |
| Export provenance available | 643/643 (ratio 1.0) |
| Expected-source coverage | 643 rows, 1 source: `PTR export self-consistency (derived, internal)` |
| Mismatch CSV | header only |
| Exit code | 0 |

| Kind | Field | Checks |
|---|---|---:|
| item | `name` | 60 |
| item | `item_level` | 60 |
| item | `required_level` | 60 |
| item | `quality` | 60 |
| item | `inventory_type` | 60 |
| item | `class_id` | 60 |
| item | `subclass_id` | 60 |
| item | `material` | 60 |
| item | `icon_id` | 60 |
| item | `description` | 11 |
| spell | `name` | 40 |
| spell | `subtext` | 5 |
| spell | `description` | 36 |
| spell | `aura_description` | 11 |

## What this proves / does not prove

**Proves:** on the PTR 1.60.2 build-only export, `notthott.schema` resolves item
and spell fields to the same values the client tables hold for a 100-entity
sample spanning the ID range — including `ItemSparse`'s sparse inventory type
and the quality label mapping — with full provenance and no data gaps.

**Does not prove:** that any value matches Wowhead, Warcraft Wiki, or the game.
It does not cover tables outside item/spell, and it inherits the upgrade diff's
`SpellCastTimes` gap (cast-time data is not exported on 1.60.2). The 1.60.2 data
remains a separate namespace: nothing here promotes PTR values into the 1.60.1
dataset or the public site.

## Reproduction

Run the two commands in "Commands" in order. Both artifacts
(`expected.ptr-1.60.2.csv`, `validation-report-ptr-1.60.2.json`) are committed,
so a reviewer can confirm the report against the CSV without touching the
private export.

