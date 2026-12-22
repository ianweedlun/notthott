# Export Re-Export / Upgrade Diff 01

**Date:** 2026-12-22
**Scope:** Reproducibility of two hotfix-applied exports of `wowf` 1.60.1.71542 / enUS. Private spike data; no bulk redistribution.

## Inputs

| Export | Path | Exported at | Build key | DBCache |
|---|---|---|---|---|
| Left | `/tmp/nt-real-export/wowf-1.60.1.71542.sqlite` | 2026-12-22T00:37:30Z | `8974db196b2e67b4609f41ce1a88f552` | `applied`, sha256 `5408a3ff…d14dcf23bf` |
| Right | `/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite` | 2026-12-22T01:34:11Z | same | same |

Both report 1,161 tables ok / 0 failed, 172,532 hotfix entries (13,315 delete, 74,898 ignored, 37,493 revert, 46,826 upsert). File sizes differ by 12,288 bytes (156,950,528 vs 156,938,240).

## Method

`toolkit/validation/diff_exports.py` attaches the left export read-only, enumerates data tables (excludes `_meta`, `_hotfixes`, `_tables`), and for each table:

1. compares `COUNT(*)` on both sides;
2. runs `EXCEPT` both ways (`LEFT EXCEPT RIGHT`, `RIGHT EXCEPT LEFT`) to find rows present on only one side;
3. records schema errors instead of guessing.

`EXCEPT` is set-based and de-duplicates, so a table with duplicate identical rows could hide a swap; the count check catches count changes but not duplicate rearrangements. That limitation is recorded here rather than claimed away.

## Result

| Check | Result |
|---|---|
| Data tables compared | 1,162 |
| Count differences | 0 |
| Row differences (either direction) | 0 |
| Schema/EXCEPT problems | 0 |
| Clean | **yes** |

The two exports are logically identical across every data table. The byte-size difference is page/freelist or export-layout noise, not data.

## What this proves / does not prove

**Proves:** a re-export of the same build key and DBCache is stable and reproducible across an hour and different export timestamps; the hotfix-applied export is not drifting between runs.

**Does not prove:** a new build/locale, a different DBCache, or that the hotfix application itself is correct. Both inputs are already hotfix-applied; this is a stability check, not a build-only-vs-applied reconciliation. The 172,532 entry counts are not net changes (the manifest includes ignored/no-op entries); per the skill, hotfix deltas must be reconciled by ID and full-row compare against a build-only export, not by entry counts.

**Next:** a genuinely new build/locale export (different build key) and a full diff with `diff_exports.py`; the build-only vs applied hotfix reconciliation remains a separate check if that path is in scope.

## Reproduction

```sh
python3 toolkit/validation/diff_exports.py \
  /tmp/nt-real-export/wowf-1.60.1.71542.sqlite \
  /tmp/reexport-spell87/wowf-1.60.1.71542.sqlite \
  --json /tmp/export-diff.json
# 1162 data tables: 0 count differences, 0 row differences, 0 problems; clean=True
```

Exit 0 only when the diff is clean; a non-zero exit lists the differing tables.