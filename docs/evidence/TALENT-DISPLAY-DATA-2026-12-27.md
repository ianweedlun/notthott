# T4a — talent display data: `talent.description` + `talent.icon_fdid` import

Date: 2026-12-27 · Card: `t_fb0a08a5` · Branch: `feat/talent-display-data` ·
Base: `b64122424888e4d1105c0512247340241d6ec8b43af3eba021b4dd9ac3267da5` (#388, deployed prod)

## Scope

Pure-Go extension of `head/internal/pipeline/talentimport/` (the #377/#382 package).
Adds two statement properties to the existing `talent` kind:

- `talent.description` — raw `Talent.Description_lang`;
- `talent.icon_fdid` — icon FileDataID resolved from the base-rank spell through the
  measured `SpellMisc` join.

No other package, no `.py`, no CSV, no `toolkit/`, no surface change, no new
`talent_tab` statement.

## Icon-join measurement (pinned client export, read-only `mode=ro`)

Pinned export: `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, build `1.60.1.71619`.
`PRAGMA` sweep of all **1,165** tables: **39** carry an icon FileDataID-style column
(`IconFileDataID` / `SpellIconFileID` / `IconFileID` / `SpellIconFileDataID` / …).
Spell-adjacent candidates probed:

| Table | Rows | Icon column(s) | Measurement |
|---|---|---|---|
| `SpellMisc` | 33,176 | `SpellIconFileDataID`, `ActiveIconFileDataID` | keyed by its own `ID`; links to a spell via **`SpellID`**. 33,034 rows carry a non-zero `SpellIconFileDataID`. |
| `Spell` | 33,197 | none | columns: `ID, NameSubtext_lang, Description_lang, AuraDescription_lang` — no icon column. |
| `SpellName` | 33,200 | none | columns: `ID, Name_lang` — no icon column. |
| `SpellXSpellVisual` | 21,244 | `SpellIconFileID`, `ActiveIconFileID` | 0 of the 432 base-rank talent spells have a non-zero icon row here. |
| `TalentTab` | 27 | `SpellIconID` | tree icons already imported as `talent_tab.spell_icon_id` (27/27); 135810/135846/135932 (mage trees) verified present in the sidecar. No new tab statement. |

**Why the naive join failed:** `Talent.SpellRank_0` values are *spell ids*; joining
`SpellMisc.ID = Talent.SpellRank_0` matches **0 rows** (SpellMisc.ID is the SpellMisc
row id), so the coalesced icon is 0 on all 432 talents — exactly the earlier observation.
`Talent.SpellID` is 0 on all 432 rows and is not a usable link.

**Join chosen:** base-rank spell (first non-zero `SpellRank_N`; `= SpellRank_0` on all
432 rows) → `SpellMisc.SpellID` → `SpellMisc.SpellIconFileDataID`, restricted to
non-zero icons, ordered `SpellID ASC, ID ASC` with the first non-zero row per spell
winning (whole table has 111 duplicate-`SpellID` groups, **none** differing in icon;
among the 432 base-rank spells there are **0** duplicate SpellMisc rows).

**Resolution: 416 / 432** base-rank spells resolve a non-zero FDID; **16** do not.
The 16 unresolved talents are exactly the 16 whose base-rank spell also has no
`SpellName` row (the existing empty-name set): 134, 141, 144, 202, 413, 562, 800,
1022, 1101, 1121, 1162, 1241, 1325, 1351, 1431, 1443. Three of them (141, 144, 562)
have a *higher* rank spell in `SpellMisc`; per the house name rule that icon is
deliberately **not borrowed**. For the 16 unresolved talents `talent.icon_fdid` is
omitted (missing) — never an invented FDID, never 0.

**Sidecar coverage:** 416/416 emitted FDIDs exist in `/home/ian/notthott-icons/<fdid>.png`
(304 distinct FDIDs, all 304 present; 0 missing). Tree icons 135810 / 135846 / 135932
already present. No asset-pipeline follow-up is needed for the resolved icons.

## Description measurement

`Talent.Description_lang` is **present** on all 432 rows and **empty string on all
432** (0 non-empty, 0 NULL) in build `1.60.1.71619` — consistent with the T1 evidence
record (`TALENT-IMPORT-2026-12-27.md`). House empty-vs-missing convention (mirroring
`talent.name`): a present value (including `""`) is emitted raw as explicit no-text;
a NULL column value would leave the property absent. So `talent.description` is
emitted for **every** talent: 432 statements, all `""`, source
`client:Talent.Description_lang`. No description text is invented.

**Follow-up finding (measured, NOT imported on this card):** for the same 416
base-rank spells, `Spell.Description_lang` (joined `Spell.ID = Talent.SpellRank_0`)
is non-empty on **416/432** talents (e.g. spell 11083 Burning Soul:
`Gives your Fire spells a $s1% chance to not lose casting time when you take damage
and reduces the threat caused by your Fire spells by $s2%.`). The card pins
`talent.description` to `Talent.Description_lang` raw (and the accuracy check is
against it), so the spell text was **not** imported; it is a candidate tooltip
source for a separate future card/decision.

## Implementation

`head/internal/pipeline/talentimport/talentimport.go`:

- `loadSpellIcons(db)` builds `SpellMisc.SpellID → SpellIconFileDataID` from
  `SpellMisc WHERE SpellIconFileDataID IS NOT NULL AND SpellIconFileDataID <> 0
  ORDER BY SpellID ASC, ID ASC` (first non-zero row per spell wins; SpellID = 0 rows
  skipped). Read-only on the same `mode=ro` client connection.
- `BuildStatements` reads `Talent.Description_lang` and emits:
  - `talent.description` = raw `Description_lang` when the column value is present
    (`NULL` → absent), source `client:Talent.Description_lang` — same convention as
    `talent.name`;
  - `talent.icon_fdid` = `SpellMisc.SpellIconFileDataID` of the base-rank spell when
    resolvable, source `client:SpellMisc.SpellIconFileDataID`; absent when the base
    spell has no non-zero SpellMisc icon.
- Provenance unchanged: `layer=client`, `rank=normal`, `target_build=1.60.1.71619`,
  GUID `<kind>:<id>:<property>:1` (`talent:<id>:description:1`,
  `talent:<id>:icon_fdid:1`). No change to `BuildTabStatements` or any other kind.

`head/internal/pipeline/talentimport/talentimport_test.go` (existing #377 file,
additions only):

- Fixture gains a `SpellMisc` table (11083 → 135810; 11129 → 135846 plus a zero-icon
  higher-`DifficultyID` row that must not clobber; 77777 → no row) and fixture
  descriptions (`'Gives your Fire spells a $s1% chance.'`, `''`, `NULL`). Fixture
  count 32 → 36; asserts raw description, present-empty `""`, NULL → absent,
  icon resolved, no SpellMisc row → absent.
- Pinned-export test: talent statements 3954 → **4802**; asserts `description` = 432
  (all `""`), `icon_fdid` = 416, specific values (talent 23 icon 135805, talent 36
  icon 135824, talent 1022 icon absent), and provenance on every statement.

`scripts/verify_talent_import.sh` — count literals only (2 added lines in the
`exp_props` table): `("talent", "description"): len(talents),` and
`("talent", "icon_fdid"): 416,`. No logic change.

## Scratch rebuild + verification

Fresh scratch DB created for this card (never prod/rollback):
`oracle_t4a_7c3a91be` on the local PG server
(`user=notthott host=/var/run/postgresql`). Prod (`oracle_v3_mega_2dbf92d8`) was only
ever queried read-only.

Command (CLI built from this worktree, `--retrieved-at "2026-12-26T20:30:00Z"`):

```sh
./notthott oracle build --dsn "dbname=oracle_t4a_7c3a91be user=notthott host=/var/run/postgresql" \
  --retrieved-at "2026-12-26T20:30:00Z"
```

Two full rebuilds into the same scratch DB (each truncates + reloads all statements,
qualifiers, entities):

| run | wall time | statements | qualifiers | entities | reprohash (after `ANALYZE;`) |
|---|---|---|---|---|---|
| rebuild 1 | 53.12 s | 867965 | 5681 | 172292 | `a2e8c7398e008e592bbe48a443ec9c5922351528dd0e85423be9fe93b0fd0216` |
| rebuild 2 | 54.12 s | 867965 | 5681 | 172292 | `a2e8c7398e008e592bbe48a443ec9c5922351528dd0e85423be9fe93b0fd0216` |

Deterministic: two rebuilds → identical reprohash `a2e8c739…` (each verified with
`ANALYZE;` then read-only `reprohash` under
`PGOPTIONS='-c default_transaction_read_only=on'`).

Statements delta: base-tree build (#377+#382 tree, scratch `oracle_v3_t2a_cafa2ff3`)
= **867,117** → **867,965 (+848)** = **+432 `description`** (one per talent, all
explicit `""`) **+416 `icon_fdid`** (16 truly unresolvable, omitted). Entities 172,292
unchanged (no new entities); qualifiers 5,681 unchanged. `talent` statements 3954 →
4802; `talent_tab` unchanged at 162. Provenance: all 4,964 talent/talent_tab rows
`layer=client`, `rank=normal`, `target_build=1.60.1.71619`, non-null `source`;
`icon_fdid` source `client:SpellMisc.SpellIconFileDataID` on 416/416, `description`
source `client:Talent.Description_lang` on 432/432.

Prod read-only spot check (`oracle_v3_mega_2dbf92d8`, pre-fix signature): 868,731
statements (this base tree plus the breadth mega-import's 1,614 statements on a
different branch); `talent` properties = class_id, class_mask_resolved, column_index,
flags, name, prereq_talents, required_spell_id, spell_id, spell_ranks, tab_id, tier —
**no** `description`, **no** `icon_fdid`. Prod was never written.

## Value accuracy (20 sampled talents)

Deterministic sample (same 20 ids as the verify script):
23, 68, 125, 149, 201, 272, 350, 481, 587, 661, 795, 830, 984, 1162, 1303, 1352, 1409,
1463, 1630, 1703.

Read back from the scratch PG `statements` table and compared against raw
`Talent.Description_lang` and the measured `SpellMisc.SpellID → SpellIconFileDataID`
join: **20/20 exact** (description 20/20; icon_fdid 20/20 — talent 1162, base spell
16857 has no SpellMisc row, so its `icon_fdid` is absent as measured, while its
`description` is the present empty string). All-432 cross-check: **432/432 exact**.

## Eval suite (323 rows) on scratch, read-only

`NOTTHOTT_DSN="dbname=oracle_t4a_7c3a91be user=notthott host=/var/run/postgresql"
PGOPTIONS='-c default_transaction_read_only=on' go test -count=1 ./...` → **exit 0**
(all packages ok). Ask eval log lines:
`ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0`;
`ASK EVAL OFFLINE ROUTING: matched=300/300 (across all 323 CSV rows)`. No pre-existing
test or eval CSV was edited.

## Verify script

`scripts/verify_talent_import.sh` (no HTTP server needed or started — the PORT gate
exercises the universal port rule only; `DSN` always read-only):

- `PORT=19059 DSN="dbname=oracle_t4a_7c3a91be user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'" bash scripts/verify_talent_import.sh`
  → exit 0, `SUMMARY pass_count=14 fail_count=0 skip_count=1` (rebuild determinism
  SKIPs because the scratch DB is not `oracle_talent_t1_*`; determinism was exercised
  directly above), reprohash `a2e8c739…`.
- `PORT=19322 …` → exit 0, `SUMMARY pass_count=14 fail_count=0 skip_count=1`.
- Ports 19059 and 19322 were free before and after; no preview servers/browsers
  started.

## Self-gates

- `gofmt -l internal/pipeline/talentimport/` → clean.
- `cd head && go build ./... && go vet ./internal/pipeline/...` → exit 0.
- `go test -count=1 ./...` (scratch DSN read-only) → exit 0.
- `go test -count=1 -v ./internal/pipeline/talentimport/` → 3 tests PASS.
- Scratch rebuild ×2 → identical reprohash `a2e8c739…`; statements +848.
- Eval 323/323 read-only on scratch.
- Verify script ×2 (19059, 19322) → exit 0 both.
- `git diff --check` → 0; changed files exactly the allowlist; 0 `.py`; no
  pre-#377 `*_test.go` touched; 0 untracked files.

### Changed files

- `head/internal/pipeline/talentimport/talentimport.go`
- `head/internal/pipeline/talentimport/talentimport_test.go` (new-from-#377 file, additions only)
- `scripts/verify_talent_import.sh` (two count-literal lines)
- `docs/evidence/TALENT-DISPLAY-DATA-2026-12-27.md` (this record)
