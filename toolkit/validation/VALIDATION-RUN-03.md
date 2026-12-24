# Validation run 03 — clean 97/97 against a fresh re-export

Date: 2026-12-22. Build: `wowf` `1.60.1.71542`, locale `enUS`, schema_version `2`.
Export: `/tmp/reexport-spell87/wowf-1.60.1.71542.sqlite` (156,950,528 bytes),
produced by a fresh `forever-db export` from the local install with its DBCache.
Expected: `validation/expected.run03.csv` (97 rows; 64 distinct entities).
Report: `validation/validation-report-run03.json`.
Mismatches: `validation/mismatches-run03.csv` (header only).

## Re-export

```sh
/home/ian/go/bin/forever-db export \
  --dir "/home/ian/Games/battlenet/drive_c/Program Files (x86)/World of Warcraft" \
  --out /tmp/reexport-spell87 --force
```

Result: 8.56 s; 1,161 tables ok, 0 failed; hotfixes applied with 46,826 upserts,
13,315 deletes, 37,493 reverts, 0 errors; 595 encrypted/skipped rows (2 missing
keys); 145 client keys added; build `1.60.1.71542`, `enUS`, DBCache SHA
`5408a3ff9afa7b8eaf4434c7013ff2cdfc9abac6f0e7004cbf187fd14dcf23bf`.

The fresh re-export has the same manifest counters as the validated export
(1,161 tables, 2,007,670 data rows, 172,532 hotfix entries) and the same build
key/locale/DBCache SHA. Its byte size is 12,288 bytes larger than the previously
validated file (156,950,528 vs 156,938,240); that is a file-layout/allocation
difference, not a manifest or key-record difference. Spell 87 and its effects
were checked directly.

## The spell 87 correction

The original run 01/02 expected row used Wowhead **WotLK 3.3.5a** data, where
spell 87 is `Automation Mechanic Immunity` (a QAE/immunity spell). Notthott is
**WoW Forever 1.60.1**, where spell 87 is `Windwalk`: attack speed +50% and
movement speed +25% (effects 128/aura 319/50 and 128/aura 171/25). The export
and the fresh re-export both correctly contain `Windwalk` at ID 87; the original
expected row mixed game versions.

`expected.run03.csv` therefore changes only that row:

```
spell,87,name,Windwalk,WoW Forever (wow-forever.gg),https://wow-forever.gg/db/spells/87-windwalk,2026-12-22T20:40:00Z
```

No export row was edited. The fix is the expectation/source: use a
Forever-specific source for Forever IDs, not WotLK/Cata IDs.

## Command (no `--accept`)

```sh
cd toolkit
PYTHONPATH=. /tmp/nt-test-venv/bin/python -m validation.harness \
  --db /tmp/reexport-spell87/wowf-1.60.1.71542.sqlite \
  --expected validation/expected.run03.csv \
  --out validation/validation-report-run03.json \
  --mismatches validation/mismatches-run03.csv \
  --min-entities 50 --max-entities 100
```

Exit status is `0`.

## Result

| Metric | Value |
|---|---|
| Entities | 64 (33 items, 31 spells) |
| Checks | 97 (66 item fields: 33 names + 33 item levels; 31 spell names) |
| Match | 97 |
| Mismatch | 0 |
| Unaccepted findings | 0 |
| Expected-source coverage | 97/97 external rows; 3 sources: Wowhead (WotLK) 87, Warcraft Wiki 9, WoW Forever (wow-forever.gg) 1 |
| Export provenance available | 97/97 (ratio 1.0) |
| Exit code | 0 |

The mismatch CSV contains only the header: there is no accepted or unaccepted
finding in run 03.

## What this proves

- A clean re-export from the local install/DBCache reproduces build `1.60.1.71542`
  and the manifest counters, and still yields `Windwalk` for spell 87.
- The harness can run with no `--accept` when the expectation is sourced for the
  correct game version: 97/97, 0 mismatches, exit 0.
- The prior finding was a source-version error in the expectation, not an export
  defect. Run 01/02 remain historical evidence of that discovery; run 03 is the
  clean result.

## Limits / known gaps

- 64 curated entities, not 100; not a random or statistically representative sample.
- Items cover `name` and `item_level` only; spells cover `name` only. The harness
  schema supports more fields; they are not in this run.
- The re-export is manifest-equivalent and key-record-checked, not a full binary
  diff; the 12,288-byte size difference was not exhaustively diffed table by table.
- The export has no DBCache.bin replay inside the file; hotfix provenance is the
  recorded entry counts, not a re-executed patch.
- This does not measure uptime, production correction SLAs, or production-scale
  load; those remain separate scorecard/TBD items.
- If "official" means Blizzard-only, this run still uses public community
  references (Wowhead, Warcraft Wiki, wow-forever.gg) because no Blizzard public
  per-entity API is available. Record that as a gap.

## Next

1. Expand toward 100 entities and more fields with a written field/source matrix;
   keep source/build/version explicit per row.
2. Add production uptime/SLA and real-load evidence; the uptime/incident plan is
   prepared in `docs/evidence/SELF-HOST.md` §9.
3. Record the separate explicit owner go-ahead and re-check rights G1–G8 before
   any public publish. Public launch remains NO-GO.