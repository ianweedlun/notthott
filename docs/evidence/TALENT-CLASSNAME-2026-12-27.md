# T2a — `talent_tab.class_name` import extension (ChrClasses join)

Date: 2026-12-27 · Card: `t_aa7399eb` · Branch: `feat/talent-classname` ·
Base: `9900d80b06748981adde905f0346f560d7c9100dea735824de74e86622741e64` (#377, deployed prod)

## Scope

Pure-Go extension of `head/internal/pipeline/talentimport/` (the package from PR #377).
Adds ONE new statement property, `talent_tab.class_name`: the human class name
(e.g. `Mage`) resolved at import time from the pinned client export's `ChrClasses`
table. No other package, no `.py`, no CSV, no toolkit, no surface change.

## Source schema probe (pinned client export, read-only)

Pinned export: `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, opened with
`mode=ro`. Build `1.60.1.71619`.

`PRAGMA table_info(ChrClasses)` → **43 columns** (rowid alias `ID` is the PK at
ordinal 29). The columns used by the join: `ID` (INTEGER) and **`Name_lang`**
(TEXT; the human class name — e.g. `Mage`). `Filename` also exists (`MAGE`,
uppercase token) but is not the display name and is not used. `ChrClasses` has
**9 rows** in this build:

| ID | `Name_lang` | `Filename` |
|---|---|---|
| 1 | Warrior | WARRIOR |
| 2 | Paladin | PALADIN |
| 3 | Hunter | HUNTER |
| 4 | Rogue | ROGUE |
| 5 | Priest | PRIEST |
| 7 | Shaman | SHAMAN |
| 8 | Mage | MAGE |
| 9 | Warlock | WARLOCK |
| 11 | Druid | DRUID |

`TalentTab.ClassMask` → class ID via the house mask rule
`mask = 1 << (ChrClasses.ID - 1)`. Measured on the export: every one of the 27
`TalentTab` rows has **exactly one set bit** (`bitcount == 1` for all 27) and
resolves to a named `ChrClasses` row — **27/27 resolved, 0 honest empties** in
this build. 9 classes × 3 trees each.

## Implementation

`head/internal/pipeline/talentimport/talentimport.go`:

- `loadClasses(db)` reads `SELECT ID, Name_lang FROM ChrClasses ORDER BY ID ASC`
  from the pinned export (read-only `mode=ro`, same connection as `loadTabs`).
  A row whose `Name_lang` is NULL is not stored (unresolved).
- `resolveClassName(mask, classes)` accepts the mask only when it has **exactly
  one set bit** (`m & (m-1) == 0`, `m > 0`), maps the bit index `n` to class ID
  `n + 1` (`1 << (ID-1)`), and returns the class's `Name_lang` only when the ID
  exists in `ChrClasses`. A NULL mask, zero-bit mask, multi-bit mask or an ID
  with no `ChrClasses` row returns `("", false)`.
- `BuildTabStatements` emits `talent_tab.class_name` for **every** tab (27
  statements, one per `TalentTab.ID`, `layer=client`, `rank=normal`,
  `target_build=1.60.1.71619`, GUID `talent_tab:<id>:class_name:1`):
  - resolved → `ChrClasses.Name_lang` string, `source = client:ChrClasses.Name_lang`;
  - unresolved (zero-bit / multi-bit / unresolvable / NULL mask) → honest empty
    string `""`, `source = client:TalentTab.ClassMask` — recorded honestly,
    never invented.
- No change to `BuildStatements` (the `talent` kind is unchanged: 3,954
  statements).

`head/internal/pipeline/talentimport/talentimport_test.go` (new file from #377,
additions only):

- `buildFixtureSQLite` gains a `ChrClasses` table (`Warrior` ID 1, `Mage` ID 8);
  `TestBuildStatementsFixture` expects 19 tab statements (was 16) and asserts
  `class_name` = `"Mage"` for tabs 41/61/81 (mask 128).
- `TestBuildStatementsPinnedExport` expects 162 tab statements (was 135; 27 tabs
  × 6 properties), asserts 27 `class_name` statements, 27/27 non-empty, 9
  distinct classes × 3 trees, and specific tab→class values for all 9 classes.
- NEW test function `TestBuildTabStatementsClassNameResolution` covers the
  honest-empty paths on a hermetic fixture: one-bit resolves (`1 → Warrior`),
  multi-bit (`3`), zero-bit (`0`), one-bit without a `ChrClasses` row (`512`),
  and NULL mask all emit `""` with `source = client:TalentTab.ClassMask`.

`scripts/verify_talent_import.sh` — one count-literal alignment line only
(`script_edits`): the `exp_props` expected-per-property table gains
`("talent_tab", "class_name"): len(tabs)` so the per-property count gate
accounts for the +27. No logic change.

### Mask → class resolution table (all 27 tabs, read back from the scratch DB)

Source for every row: `client:ChrClasses.Name_lang` (resolved).

| tab ID | tree name | class mask | class ID | class name |
|---|---|---|---|---|
| 41 | Fire | 128 | 8 | Mage |
| 61 | Frost | 128 | 8 | Mage |
| 81 | Arcane | 128 | 8 | Mage |
| 161 | Arms | 1 | 1 | Warrior |
| 163 | Protection | 1 | 1 | Warrior |
| 164 | Fury | 1 | 1 | Warrior |
| 181 | Combat | 8 | 4 | Rogue |
| 182 | Assassination | 8 | 4 | Rogue |
| 183 | Subtlety | 8 | 4 | Rogue |
| 201 | Discipline | 16 | 5 | Priest |
| 202 | Holy | 16 | 5 | Priest |
| 203 | Shadow | 16 | 5 | Priest |
| 261 | Elemental | 64 | 7 | Shaman |
| 262 | Restoration | 64 | 7 | Shaman |
| 263 | Enhancement | 64 | 7 | Shaman |
| 281 | Feral Combat | 1024 | 11 | Druid |
| 282 | Restoration | 1024 | 11 | Druid |
| 283 | Balance | 1024 | 11 | Druid |
| 301 | Destruction | 256 | 9 | Warlock |
| 302 | Affliction | 256 | 9 | Warlock |
| 303 | Demonology | 256 | 9 | Warlock |
| 361 | Beast Mastery | 4 | 3 | Hunter |
| 362 | Survival | 4 | 3 | Hunter |
| 363 | Marksmanship | 4 | 3 | Hunter |
| 381 | Retribution | 2 | 2 | Paladin |
| 382 | Holy | 2 | 2 | Paladin |
| 383 | Protection | 2 | 2 | Paladin |

Per-class statement counts: Mage 3, Warrior 3, Paladin 3, Hunter 3, Rogue 3,
Priest 3, Shaman 3, Warlock 3, Druid 3 (total 27).

**Honest empty `class_name` cases in this build: none (27/27 resolved).** The
empty-string path exists for a multi-class / zero-bit / unresolvable / NULL
mask and is covered by `TestBuildTabStatementsClassNameResolution`.

## Scratch rebuild + verification

Fresh scratch DB created for this card (never prod/rollback):
`oracle_talent_t2a_df604ef7` on the local PG server
(`user=notthott host=/var/run/postgresql`). Prod (`oracle_v3_t1_9632d939`) was
only ever queried read-only.

Command (CLI built from this worktree, `--retrieved-at "2026-12-26T20:30:00Z"`):

```sh
./notthott oracle build --dsn "dbname=oracle_talent_t2a_df604ef7 user=notthott host=/var/run/postgresql" \
  --retrieved-at "2026-12-26T20:30:00Z"
```

Two full rebuilds into the same fresh scratch DB (each truncates + reloads all
statements, qualifiers, entities):

| run | wall time | statements | qualifiers | entities | reprohash (after `ANALYZE;`) |
|---|---|---|---|---|---|
| rebuild 1 | 50.41 s | 867117 | 5681 | 172292 | `cafa2ff3e7054142158db6d58bf1d60862759bf91cefb5618701eed7843c6da5` |
| rebuild 2 | 51.61 s | 867117 | 5681 | 172292 | `cafa2ff3e7054142158db6d58bf1d60862759bf91cefb5618701eed7843c6da5` |

Deterministic: two rebuilds → identical new reprohash. The reprohash differs
from #377's `9632d939…` because the new `class_name` statements change content
(expected).

Statements delta (vs #377 / prod `867,090`): **867,090 → 867,117 (+27 exactly)**.
Entities **172,292 unchanged**; qualifiers **5,681 unchanged**.

`talent_tab` statement counts on scratch: `name` 27, `class_mask` 27,
`class_name` 27, `order_index` 27, `spell_icon_id` 27, `background_file` 27,
`description` 0 → **162** (was 135, +27). `talent` unchanged at 3954.
Provenance: all 4,116 talent/talent_tab rows `layer=client`, `rank=normal`,
`target_build=1.60.1.71619`, non-null `source`.

## Eval suite (323 rows) on scratch, read-only

`NOTTHOTT_DSN="dbname=oracle_talent_t2a_df604ef7 user=notthott host=/var/run/postgresql"
PGOPTIONS='-c default_transaction_read_only=on' go test -count=1 ./...` →
**exit 0**. Ask eval log lines:
`ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0`;
`ASK EVAL OFFLINE ROUTING: matched=300/300 (across all 323 CSV rows)`. No
pre-existing test or eval CSV was edited.

## Verify script

`scripts/verify_talent_import.sh` run against the scratch DB twice (ports
19043 and 19044), with `SKIP_REBUILD=1` (the #377 rebuild gate only rebuilds
`oracle_talent_t1_*` DBs and refuses the `oracle_talent_t2a_*` name; the
two-rebuild determinism gate was exercised directly above):

- `PORT=19043 DSN="dbname=oracle_talent_t2a_df604ef7 user=notthott host=/var/run/postgresql" SKIP_REBUILD=1 bash scripts/verify_talent_import.sh`
  → exit 0, `SUMMARY pass_count=14 fail_count=0 skip_count=1`, reprohash
  `cafa2ff3…`.
- `PORT=19044 …` → exit 0, `SUMMARY pass_count=14 fail_count=0 skip_count=1`,
  reprohash `cafa2ff3…`.

Script edit (`script_edits`): one added line in the `exp_props` table
`("talent_tab", "class_name"): len(tabs),` (scripts/verify_talent_import.sh
line 215). No other change.

Prod read-only spot check (`oracle_v3_t1_9632d939`, pre-fix signature):
`SELECT count(*) FROM statements` = **867,090**; `talent_tab` properties =
`background_file, class_mask, name, order_index, spell_icon_id` (each 27);
`class_name` count = **0**. Prod was never written.

## Self-gates

- `gofmt -l head/internal/pipeline/talentimport/` → clean (no output).
- `cd head && go build ./... && go vet ./internal/pipeline/...` → exit 0.
- `env -u NOTTHOTT_DSN go test -count=1 ./...` → exit 0 (all packages ok).
- `go test -count=1 -v ./internal/pipeline/talentimport/` → 3 tests PASS
  (`TestBuildStatementsFixture`, `TestBuildStatementsPinnedExport`,
  `TestBuildTabStatementsClassNameResolution`).
- Scratch rebuild ×2 → identical reprohash `cafa2ff3…`; statements +27 exactly.
- Eval 323/323 read-only on scratch.
- Verify script ×2 on scratch → exit 0 both.
- `git diff --check` → 0; changed files exactly the allowlist; 0 `.py`; no
  pre-#377 `*_test.go` touched.

### Changed files

- `head/internal/pipeline/talentimport/talentimport.go`
- `head/internal/pipeline/talentimport/talentimport_test.go` (new-from-#377 file, additions only)
- `scripts/verify_talent_import.sh` (one count-literal line)
- `docs/evidence/TALENT-CLASSNAME-2026-12-27.md` (this record)
