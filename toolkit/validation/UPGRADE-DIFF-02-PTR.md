# Upgrade Diff 02 — `wowf` 1.60.1.71542 → 1.60.2.71567 (PTR)

**Date:** 2026-12-22
**Scope:** Build-only CDN export of `wowf` 1.60.1.71542 → build-only CDN export of the
1.60.2.71567 PTR build, enUS. Private spike data; the exports stay outside this
repository and nothing here is redistributed.
**Tool:** `toolkit/validation/diff_upgrade.py`
**Artifacts (private):** `/home/ian/wowf-ptr-1.60.2/upgrade-diff-02-raw.json`,
`/home/ian/wowf-ptr-1.60.2/verify-02.json`.

## The rule this report obeys

Build-only CDN export versus build-only CDN export. Both sides carry
`dbcache_status = missing` and `source = cdn`, so neither side has hotfix rows
applied. Diffing a hotfix-applied export against a build-only export measures
the hotfix layer, not the build upgrade — §"Corrected baseline" shows what that
mistake looks like.

## Inputs

| | Baseline (old) | PTR (new) |
|---|---|---|
| Path | `baseline/wowf-1.60.1.71542-cdn.sqlite` | `out/wowf-1.60.2.71567-cdn.sqlite` |
| Build | `1.60.1.71542` | `1.60.2.71567` |
| Build key | `8974db196b2e67b4609f41ce1a88f552` | `9014e1bae2db2fbab584501f1ad5e600` |
| Source / DBCache | `cdn` / `missing` | `cdn` / `missing` |
| Definitions commit | `3a7954cf…ee8964b` | same (`3a7954cf…ee8964b`) |
| Tool | `forever-db v0.2.0` | `v0.2.0+ptrspike1` |
| Exported | 2026-12-21T21:07:39Z | 2026-12-22T14:09:43Z |
| Size | 147,808,256 B | 145,866,752 B |

The definitions snapshot is unchanged across both exports, so a table that the
new build declares but the snapshot does not know about is a definitions gap,
not a data loss (see `SpellCastTimes`).

## Method

```sh
python3 toolkit/validation/diff_upgrade.py \
  /home/ian/wowf-ptr-1.60.2/baseline/wowf-1.60.1.71542-cdn.sqlite \
  /home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite \
  --json /home/ian/wowf-ptr-1.60.2/upgrade-diff-02-raw.json \
  --md /home/ian/wowf-ptr-1.60.2/upgrade-diff-02-summary.md
```

Both exports are opened read-only (the old one is `ATTACH`ed with a `file:…?mode=ro`
URI). For every table present on both sides the tool:

1. compares `COUNT(*)`;
2. derives the key from `_columns.is_id` (fallback: the declared PRIMARY KEY);
3. loads both sides keyed by that id and counts ids added, ids removed, and ids
   whose row differs in any shared column, plus per-column changed cells
   (`IS NOT` comparison in Python tuple form, so NULL is a value);
4. reports schema additions / removals / retypes / reorderings instead of
   guessing when columns do not line up.

Tables without a key fall back to a set-based `EXCEPT` in both directions; that
form de-duplicates identical rows and so cannot see a modified duplicate. No
table in this diff hit the fallback (all 1,160 common tables have a key).

Tables that exist on only one side are counted by a direct `COUNT(*)` and are
not keyed-compared; metadata rows in `_tables` that never materialised as a
table are reported separately (`defs_wowdbdefs` gap).

**Not covered:** row *order*, page layout, and byte-level identity. Duplicate
identical rows are counted once by the keyed compare (last write wins on the
key). Nothing here validates a row's meaning against an external source.

## Corrected baseline

The first attempt at this diff (kept at `upgrade-diff-raw.json`, superseded)
used `/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite` as the old side. That
export is the *same build* as the baseline but hotfix-applied
(`source = local`, `dbcache_status = applied`), so its two sides differed by the
hotfix layer as well as by the build:

| Measure | Contaminated first diff | This diff (build-only / build-only) |
|---|---:|---:|
| Changed tables | 158 | 142 |
| Rows removed | 112,059 | 95,958 |
| Rows added | 11,679 | 11,707 |
| Rows modified | 1,449 | 1,538 |
| Cells changed | 2,462 | 2,511 |

The 16,101 extra "removed" rows in the first diff are hotfix-layer rows the
applied export carried and the PTR build does not:

- `Hotfixes` itself read 94,580 on the applied side; here it reads 94,580 → 0
  because the *baseline* is build-only too.
- `ItemSparse` is the tell. Under the contaminated diff it moved by thousands of
  rows; build-only versus build-only it moves 19,407 → 19,420 (13 added, 8
  modified). The item layer is essentially untouched by the build bump, which
  is what a small content patch should look like.

Conclusion: the 02 diff below is the one to quote. The first diff is retained
only as evidence of the contamination, not as a measurement.

## Results

| Measure | Old | New | Delta |
|---|---:|---:|---:|
| Data tables | 1,161 | 1,160 | −1 |
| Data rows | 1,980,985 | 1,896,662 | −84,323 |
| Skipped rows (`_tables.skipped_rows` sum) | 4,656 | 5,825 | +1,169 |
| Rows added / removed / modified (keyed) | 11,707 / 95,958 / 1,538 | | |
| Cells changed | 2,511 | | |
| Tables changed | 142 of 1,160 common | | |
| Schema changes | none in common tables | | |
| Read problems | 0 | | |

54 tables have at least one modified row; 142 changed in total once additions
and removals are counted. The full per-table ledger is the raw JSON
(`table_details`, 1,160 entries); the generated summary is
`upgrade-diff-02-summary.md`.

### Hotfix layer drained

`Hotfixes` goes 94,580 → 0: the PTR build-only export has an empty hotfix table,
exactly like the baseline. This is the expected shape of a clean build export
and is the single largest contributor to the net row decline — 94,580 of the
95,958 removed ids are hotfix rows. The remaining 1,378 removed ids are spread
across content tables (WMOMinimapTexture, StartupFiles, CollectableSourceVendor,
TextureFileData, and others in the mover list).

### `SpellCastTimes` is gone from the new export

`SpellCastTimes` (72 rows in the baseline) is absent from the PTR database. The
new export's `_tables` metadata still declares it with
`status = no_definition`, `error = layout A8FAAB20 not in the definitions snapshot`,
`base_rows = 0`. So the table was requested, the exporter had no layout for it
in the pinned definitions commit, and it was skipped rather than written empty.

That is a definitions-snapshot lag (the catalog changed under a pinned
`wowdbdefs` commit), not a claim that 1.60.2 removed spell cast times. Treat
cast-time data on 1.60.2 as **not exported yet** until the definitions snapshot
is bumped and the export re-run.

### Table count: 1,161 vs 1,160

Both exports write 1,161 rows into `_tables` (the exporter's own catalog of
tables it intended to write). The database table count differs because exactly
one of those catalog entries never materialised:

| | `_tables` rows | Physical data tables | Mismatch |
|---|---:|---:|---|
| Old | 1,161 (all `ok`) | 1,161 | none |
| New | 1,161 (1,160 `ok` + 1 `no_definition`) | 1,160 | `SpellCastTimes` |

Counts exclude the four meta tables (`_meta`, `_hotfixes`, `_tables`,
`_columns`), which the tool sets aside before comparing. So "1,161 data tables"
on the old side and "1,160 on the new" describes *materialised* tables; the
extra catalog entry on the new side is the one `no_definition` skip above.

### Top movers (by absolute row delta)

| Table | Old | New | Delta | +Ids | −Ids | ~Rows | Cells |
|---|---:|---:|---:|---:|---:|---:|---:|
| `Hotfixes` | 94,580 | 0 | −94,580 | 0 | 94,580 | 0 | 0 |
| `ChrCustomizationElement` | 39,109 | 42,735 | +3,626 | 3,702 | 76 | 86 | 86 |
| `TextureFileData` | 58,817 | 59,593 | +776 | 786 | 10 | 0 | 0 |
| `CreatureDisplayInfoOption` | 87,928 | 88,698 | +770 | 770 | 0 | 25 | 25 |
| `WMOMinimapTexture` | 97,172 | 97,871 | +699 | 1,370 | 671 | 0 | 0 |
| `ChrCustomizationMaterial` | 51,686 | 52,208 | +522 | 522 | 0 | 0 | 0 |
| `CollectableSourceVendor` | 4,431 | 4,911 | +480 | 532 | 52 | 0 | 0 |
| `StartupFiles` | 562 | 948 | +386 | 724 | 338 | 0 | 0 |

Customization and display data dominate the additions — consistent with a
content patch adding transmog/appearance options rather than a systems change.

### Most modified

| Table | ~Rows | Cells | Columns |
|---|---:|---:|---|
| `UiTextureAtlasMember` | 254 | 898 | CommittedBottom, CommittedTop, CommittedRight, CommittedLeft, Width, Height |
| `CreatureDisplayInfoExtra` | 285 | 285 | BakeMaterialResourcesID, Flags |
| `WMOAreaTable` | 212 | 212 | AmbienceID, Flags |
| `SpellMisc` | 189 | 194 | Attributes_0/1/2/16, DurationIndex, SpellIconFileDataID |
| `Achievement` | 103 | 103 | Ui_order, Flags |

`Spell` itself is 32,566 → 32,611 (45 added, 0 removed, 20 modified, 30 cells:
`Description_lang`, `AuraDescription_lang`), and `SpellName` 32,569 → 32,614
(45 added, 1 modified). No spell was deleted by the patch.

### Skipped-row delta

Skipped rows are rows the exporter could not decode into the table layout
(missing sections / unknown field blocks); they are *not* counted in the data
row totals. They rise 4,656 → 5,825 (+1,169) across 83 tables (58 in the
baseline):

| Table | Old | New | Delta |
|---|---:|---:|---:|
| `SoundKitEntry` | 443 | 1,072 | +629 |
| `SoundKit` | 37 | 105 | +68 |
| `SoundKitAdvanced` | 35 | 102 | +67 |
| `SpellVisualKitEffect` | 0 | 46 | +46 |
| `SpellVisualEvent` | 15 | 37 | +22 |
| `Item` | 53 | 72 | +19 |
| `ItemSparse` | 64 | 83 | +19 |
| `SpellEffect` | 877 | 896 | +19 |

The sound tables carry almost the whole increase (+764 of +1,169). That pattern
— a large, concentrated skip increase on one subsystem — points at a layout
mismatch for sound data under the pinned definitions, not at 1,169 deleted rows.
The affected rows are absent from both exports' data populations, so they do not
distort the build-to-build row counts, but any sound answer built on 1.60.2 is
incomplete until the definitions are updated.

## Arithmetic self-check

The row totals must reconcile with the keyed counts and the dropped table:

```
rows_removed − rows_added + dropped_table_rows
  95,958    −   11,707   +        72           = 84,323
data_rows_old − data_rows_new
  1,980,985   −   1,896,662                    = 84,323   ✓
```

`SpellCastTimes`' 72 rows are added back because they are not in the common
table set the keyed compare walks; they leave the old population but show up in
neither `rows_removed` nor `rows_added`.

Independent recomputation with plain SQL (`toolkit/validation/verify_upgrade_diff.py`,
one keyed join per table, no code shared with the diff engine):

| Table | Old → New | +Ids | −Ids | ~Rows | Cells | Matches report |
|---|---|---:|---:|---:|---:|---|
| `Spell` | 32,566 → 32,611 | 45 | 0 | 20 | 30 | yes |
| `SpellName` | 32,569 → 32,614 | 45 | 0 | 1 | 1 | yes |
| `Item` | 32,013 → 32,029 | 16 | 0 | 1 | 1 | yes |
| `ItemSparse` | 19,407 → 19,420 | 13 | 0 | 8 | 12 | yes |
| `Achievement` | 493 → 507 | 15 | 1 | 103 | 103 | yes |

Exit 0, no duplicate keys on either side, every recomputed figure equal to the
tool's. This is a same-method cross-check of the numbers, not a second opinion
on the data.

## Derived PTR validation

`toolkit/validation/make_ptr_expected.py` derives 760 checks over 100 entities
(60 items, 40 spells) from the PTR export with raw SQL, and
`toolkit/validation/harness.py` runs them against the PTR export: **760/760
match, exit 0**. Details and the honest framing of what that proves are in
`VALIDATION-RUN-PTR-1.60.2.md`.

## What this proves / does not prove

**Proves:** between the pinned 1.60.1.71542 and 1.60.2.71567 build-only exports,
1,160 common tables were compared by key with zero read errors and zero schema
drift; 142 tables changed; the net row decline is fully explained by the hotfix
layer going empty plus a dropped table; item and spell content barely moved; and
the read model returns the PTR values for a 100-entity derived sample.

**Does not prove:** that 1.60.2 *removed* `SpellCastTimes` or spell cast times —
the exporter lacked the layout. It does not cover the sound-layer rows that were
skipped, rows the exporter never decoded, or hotfix application on 1.60.2 (there
is no hotfix-applied 1.60.2 export yet). It is also not external corroboration
of any value: both sides are client data, and the derived validation compares
the client export against the code that reads it.

## Reproduction

```sh
# authoritative diff
python3 toolkit/validation/diff_upgrade.py \
  /home/ian/wowf-ptr-1.60.2/baseline/wowf-1.60.1.71542-cdn.sqlite \
  /home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite \
  --json /home/ian/wowf-ptr-1.60.2/upgrade-diff-02-raw.json \
  --md /home/ian/wowf-ptr-1.60.2/upgrade-diff-02-summary.md

# independent re-count of five tables
python3 toolkit/validation/verify_upgrade_diff.py \
  --old /home/ian/wowf-ptr-1.60.2/baseline/wowf-1.60.1.71542-cdn.sqlite \
  --new /home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite \
  --compare /home/ian/wowf-ptr-1.60.2/upgrade-diff-02-raw.json \
  --json /home/ian/wowf-ptr-1.60.2/verify-02.json

# derived PTR self-consistency validation
python3 toolkit/validation/make_ptr_expected.py \
  --db /home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite \
  --out toolkit/validation/expected.ptr-1.60.2.csv --items 60 --spells 40 \
  --retrieved-at 2026-12-22
cd toolkit && PYTHONPATH=. python3 validation/harness.py \
  --db /home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite \
  --expected validation/expected.ptr-1.60.2.csv \
  --out validation/validation-report-ptr-1.60.2.json \
  --mismatches validation/mismatches-ptr-1.60.2.csv
```
