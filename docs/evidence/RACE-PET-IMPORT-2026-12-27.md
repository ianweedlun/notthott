# F1 — races + pets data import (`race` + `creature_family` statement kinds)

Date: 2026-12-27 · Card: `t_5fe402d6` · Branch: `feat/races-pets-import` ·
Candidate pin: `backup/racespets-candidate` (local branch, never pushed) ·
Base: `c80fa88a7c235e4ec97f4e7025215b8afc626d0a580678fece21fecfe9931574` (orchestrator go-ahead 2026-12-27, current `origin/main` at cut).

Scope: **data import only** (no UI in F1; F2 builds `/races` + `/pets`). Promotion to
prod (Batch-5) is performed by the orchestrator at the wave boundary; this card only
rebuilds scratch databases and leaves the candidate commit pinned on
`backup/racespets-candidate` with a recorded scratch reprohash.

## Source schema facts (pinned client export, read-only)

Pinned export: `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite`, opened with
`mode=ro` (never for write). Build `1.60.1.71619`.

| Table | Rows | Columns measured / used | Facts observed in this build |
|---|---|---|---|
| `ChrRaces` | **58** | `ID, Name_lang, Short_name_lang, Lore_name_lang, LoreDescription_lang, Flags, FactionID, Alliance, CreatureType, UiDisplayOrder, PlayableRaceBit, BaseLanguage, DefaultClassID, CreateScreenFileDataID, SelectScreenFileDataID` | `ID` 1..96 (58 distinct PKs). All 12 text/numeric base columns non-NULL on 58/58. `Short_name_lang` non-empty 26 (`""` on 32); `LoreDescription_lang` non-empty 34 (`""` on 24); `Lore_name_lang` non-empty 35. `PlayableRaceBit` ≥ 0 on 32 rows, `-1` on 26. `CreateScreenFileDataID` / `SelectScreenFileDataID` non-zero on **36** rows each (FDIDs imported as numbers only — art extraction is a separate card). |
| `Faction` | 253 | `ID, Name_lang` | Only **52/58** `ChrRaces.FactionID` rows resolve a `Faction` row (**6 unresolved rows** across 4 IDs): `FactionID` 115 (Gnome, Mechagnome — 2 rows), 116 (Troll, Zandalari Troll — 2 rows), 3628 (Windshaper Skyborne — 1 row) and 3629 (High Order Skyborne — 1 row) have **no** `Faction` row. Where `Faction` rows exist their `Name_lang` is an internal race-faction label (`'PLAYER, Human'`, `'PLAYER, Orc'`, …), not a side name. |
| `ChrRaces.Alliance` | (col) | `Alliance` | Raw client column in held export: **0** on 18 rows (Human, Dwarf, Night Elf, Gnome, Draenei, Worgen, … Alliance side), **1** on 16 rows (Orc, Undead, Tauren, Troll, Goblin, Blood Elf, … Horde side), **2** on 24 rows (neutral/unassigned NPC and dragonriding races). Cross-checked against `CharBaseInfo` playable races: races 1, 3, 4, 7, 95 all `Alliance=0`; races 2, 5, 6, 8, 96 all `Alliance=1`. Emitted raw as `alliance` (never relabeled from invented text). |
| `SkillRaceClassInfo` | **186** | `ID, SkillID, ClassMask, Flags, Availability, MinLevel, SkillTierID, RaceMasks_0, RaceMasks_1` | **Not** a race↔class availability matrix: there is no `race_id`/`class_id` column. `SkillID` resolves 186/186 to `SkillLine` (Defense, Unarmed, Plate Mail, Fishing, languages, class specializations, racials, etc.); `ClassMask` = 1503 (all classes) or `-1` on many rows, and complementary mask pairs (e.g. `RaceMasks_0 = 8` with `Flags=128` vs `-9` with `Flags=160`) encode skill-line inclusion/exclusion rather than race↔class permission. Not used for `race.classes`. |
| `CharBaseInfo` | **56** | `ID, RaceID, ClassID, OtherFactionRaceID` | **Used for the race↔class matrix** (explicit `RaceID, ClassID` pairs; 56 distinct pairs across **10** races: 1–8 and Skyborne 95, 96). Per-race class counts: 1→7, 2→6, 3→6, 4→5, 5→6, 6→4, 7→5, 8→7, 95→5, 96→5 (sum = **56**). All ClassIDs ∈ the 9 `ChrClasses` IDs. |
| `SkillLine` / `SkillLineAbility` / `SpellName` | 154 / 7,861 / 33,200 | `SkillLine.ID, CategoryID, Flags`; `SkillLineAbility.SkillLine, Spell, RaceMasks_0, RaceMasks_1`; `SpellName.ID, Name_lang` | Racial skill lines are exactly the 9 rows with `CategoryID = 9 AND Flags = 146`: IDs 101, 124, 125, 126, 220, 733, 753, 754, 2980. Joining `SkillLineAbility` on those SkillLines and testing the 64-bit race mask `(uint32(RaceMasks_0)) \| (uint64(uint32(RaceMasks_1)) << 32)` at bit `ChrRaces.PlayableRaceBit` resolves racial spell IDs for exactly the same 10 races (1–8, 95, 96): **10 `racial_spells` statements**, **50 race→spell links** (47 distinct spell IDs; class-specific rank variants such as Orc `Command` 20575/20576/21563 are distinct client spell IDs and all are retained as distinct array entries after dedup of exact spell IDs). **50/50 spell IDs resolve to a non-empty `SpellName.Name_lang`** (0 missing names). |
| `ChrRaceRacialAbility` | **40** | `ID, Name_lang, Description_lang, DescriptionShort_lang, Icon, "Order", ChrRacesID` | Client character-creation racial ability rows: 4 rows each for the same **10** races (1–8, 95, 96); all text/icon/order columns non-NULL; `Name_lang` raw (`'Human - Active - Will to Survive'`), `Icon` is an icon FDID. Imported raw on `race.racial_abilities` so F2 can render held client racial text + icon without stream-footage guesses. |
| `CreatureFamily` | **27** | `ID, Name_lang, PetFoodMask, PetTalentType, IconFileID, SkillLine_0, SkillLine_1` | `Name_lang` non-empty 27/27. `PetFoodMask` (diet bitmask) non-zero on 19, explicit 0 on 8; distinct masks {0, 1, 3, 14, 33, 48, 52, 58, 63, 178}. `PetTalentType` non-zero on 1 (Core Hound). `IconFileID` non-zero on **25** (0 on ID 28 Remote Control and ID 310 Felguard). `SkillLine_0` non-zero on 27/27; `SkillLine_1` non-zero on **20**. No diet-food label table is held for the bitmask, so food mask is imported raw (diet present as mask; bit labels never invented). Table also holds warlock/minion families (`Felhunter`, `Voidwalker`, `Succubus`, `Doomguard`, `Imp`, `Incubus`, `Felguard`) and `Remote Control` — **all 27 imported unfiltered**; hunter-vs-other filtering belongs to the F2 surface via held columns. |

## Import rules chosen

New pure-Go importer package `head/internal/pipeline/racepetimport/`
(`BuildRaceStatements`, `BuildCreatureFamilyStatements`, `Options{ClientDB, TargetBuild}`),
wired additively in `head/internal/pipeline/oracle/kind_b.go` via two `RegisterKind`
entries (`race`, `creature_family`) — same `resolveClientDBForB(ctx)` + `ctx.TargetBuild()`
pattern as `talent`/`mount` (resolves to `wowf-1.60.1.71619.sqlite` on this host).

Statement conventions (#377 / #391): `layer = client`, `rank = normal`,
`target_build = 1.60.1.71619`, `source = client:<Table>.<Column>` (resolved
`creature_type_name` uses `client:CreatureType.Name_lang`, or
`client:ChrRaces.CreatureType` with honest `""` if a type row were missing — 0 missing
in this build); `source_commit` / `retrieved_at` NULL; GUID `<kind>:<id>:<property>:1`;
entities created by the loader from distinct `(kind, entity_id)`.

Empty-vs-missing: NULL client value → property absent (missing); present text
(including `""`) → raw value (explicit no-text). Zero numeric IDs for art
(`create_screen_fdid`, `select_screen_fdid`, `icon_fdid`) and `skill_line_1` are
omitted (absent); `flags`/`faction_id`/`alliance`/`pet_food_mask`/`pet_talent_type`
are emitted as authored (including explicit `0`). `classes` and `racial_spells` are
emitted only where non-empty (10 races each); absence on the other 48 races is
honest "no held availability/spell rows for this race", never a fabricated list.

### `race` (entity per `ChrRaces.ID`, 58 entities — 856 statements)

| property | value | source | count |
|---|---|---|---|
| `name` | `Name_lang` raw | `client:ChrRaces.Name_lang` | 58 |
| `short_name` | `Short_name_lang` raw (`""` on 32) | `client:ChrRaces.Short_name_lang` | 58 |
| `lore_name` | `Lore_name_lang` raw | `client:ChrRaces.Lore_name_lang` | 58 |
| `lore_description` | `LoreDescription_lang` raw (`""` on 24) | `client:ChrRaces.LoreDescription_lang` | 58 |
| `flags` | `Flags` | `client:ChrRaces.Flags` | 58 |
| `faction_id` | `FactionID` raw | `client:ChrRaces.FactionID` | 58 |
| `alliance` | `Alliance` raw (0/1/2) | `client:ChrRaces.Alliance` | 58 |
| `creature_type` | `CreatureType` | `client:ChrRaces.CreatureType` | 58 |
| `creature_type_name` | `CreatureType.Name_lang` | `client:CreatureType.Name_lang` | 58 |
| `ui_display_order` | `UiDisplayOrder` | `client:ChrRaces.UiDisplayOrder` | 58 |
| `playable_race_bit` | `PlayableRaceBit` as authored (`-1` on 26) | `client:ChrRaces.PlayableRaceBit` | 58 |
| `base_language` | `BaseLanguage` | `client:ChrRaces.BaseLanguage` | 58 |
| `default_class_id` | `DefaultClassID` as authored | `client:ChrRaces.DefaultClassID` | 58 |
| `create_screen_fdid` | `CreateScreenFileDataID` where non-zero | `client:ChrRaces.CreateScreenFileDataID` | 36 |
| `select_screen_fdid` | `SelectScreenFileDataID` where non-zero | `client:ChrRaces.SelectScreenFileDataID` | 36 |
| `classes` | sorted JSON array of `CharBaseInfo.ClassID` for `RaceID` | `client:CharBaseInfo.ClassID` | 10 (56 pairs) |
| `racial_spells` | sorted distinct `SkillLineAbility.Spell` IDs on racial `SkillLine` (`CategoryID=9 AND Flags=146`) matching 64-bit `PlayableRaceBit` mask | `client:SkillLineAbility.Spell` | 10 (50 links) |
| `racial_abilities` | JSON array of `{name, description, short_description, icon_fdid, order}` from `ChrRaceRacialAbility` ordered by `Order, ID` | `client:ChrRaceRacialAbility` | 10 (40 rows) |

### `creature_family` (entity per `CreatureFamily.ID`, 27 entities — 153 statements)

| property | value | source | count |
|---|---|---|---|
| `name` | `Name_lang` raw | `client:CreatureFamily.Name_lang` | 27 |
| `pet_food_mask` | `PetFoodMask` as authored (diet bitmask; `0` on 8) | `client:CreatureFamily.PetFoodMask` | 27 |
| `pet_talent_type` | `PetTalentType` as authored | `client:CreatureFamily.PetTalentType` | 27 |
| `skill_line_0` | `SkillLine_0` as authored | `client:CreatureFamily.SkillLine_0` | 27 |
| `icon_fdid` | `IconFileID` where non-zero | `client:CreatureFamily.IconFileID` | 25 |
| `skill_line_1` | `SkillLine_1` where non-zero | `client:CreatureFamily.SkillLine_1` | 20 |

New statement total = 856 + 153 = **1,009**; new entity total = 58 + 27 = **85**.

## Implementation (changed files — allowlist only)

- `head/internal/pipeline/racepetimport/racepetimport.go` — new importer package.
- `head/internal/pipeline/racepetimport/racepetimport_test.go` — new hermetic fixture
  test (temp-dir SQLite, incl. 64-bit high mask bit 32, dedup, non-racial SkillLine
  exclusion, explicit `""` vs NULL, zero-icon omission, ability ordering) + pinned
  export test (skips if SQLite absent). No pre-existing `*_test.go` edited.
- `head/internal/pipeline/oracle/kind_b.go` — additive wiring only: one import line
  and two `RegisterKind` blocks (diff verified additive-only).
- `scripts/verify_race_pet_import.sh` — new verifier (`100755`, inline Python only).
- `docs/evidence/RACE-PET-IMPORT-2026-12-27.md` — this record (only new `.md`).

`toolkit/`, eval CSVs, `DECISIONS-LOG.md`, legal/gate docs, `surfaces/`, `render/`,
`home/`, `filters/`, `openapi.*` untouched.

## Scratch rebuild + verification (prod never written)

Scratch DBs created for this card on local PG (`user=notthott host=/var/run/postgresql`),
left in place:
- `oracle_racepet_f1a` — candidate build, rebuilt ×2 + used for the full Go test suite
  and live PG ask eval.
- `oracle_racepet_f1b` — candidate build rebuilt ×4 more by two full verify-script
  determinism runs (PORTS 19075 and 19402), hashes identical every time.
- `oracle_racepet_base_c80` — clean base-only build (`c80fa88`, separate detached
  worktree, binary `notthott-base`) to measure the attributable delta independently
  of prod.

Command (CLI built from worktree):
`./notthott oracle build --dsn "<scratch DSN>" --retrieved-at "2026-12-26T20:30:00Z"`.

| build / DB | statements | entities | qualifiers | reprohash (after `ANALYZE;`) |
|---|---|---|---|---|
| base-only build (`oracle_racepet_base_c80`, run 1) | 869,579 | 172,500 | 5,681 | `d9a43fe595aa4a0fcbd88be8da5ba726b4c8064c85ef17137c7717dfdcc649e4` |
| live prod `oracle_v3_t4a_d9a43fe5` (served on :8123, read-only) | 869,579 | 172,500 | 5,681 | `d9a43fe595aa4a0fcbd88be8da5ba726b4c8064c85ef17137c7717dfdcc649e4` |
| candidate rebuild 1 (`oracle_racepet_f1a`, 52.41 s) | 870,588 | 172,585 | 5,681 | `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332` |
| candidate rebuild 2 (`oracle_racepet_f1a`, 52.33 s) | 870,588 | 172,585 | 5,681 | `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332` |

- **Determinism:** 2 manual rebuilds on `f1a` + 4 script-gate rebuilds on `f1b` all
  produce `b777b9da2584e1c5b9731bc7579804e5a5b188779e7ad88af48f1d3e0b54f332` (`ANALYZE;`
  before each read-only `reprohash`).
- **Pre-fix prod signature:** prod `oracle_v3_t4a_d9a43fe5` has **0** `race` and
  `creature_family` entities and **0** statements of those kinds (asserted by the
  verify script via `PRE_FIX_DSN`).
- **Delta:** statements 869,579 → **870,588** (`statements_delta` = **+1,009** =
  856 + 153), entities 172,500 → **172,585** (+85 = 58 + 27), qualifiers 5,681 → 5,681
  (0). Verified both against live prod (`BASE_DSN` check in the verify script) and
  against the clean base-only build `oracle_racepet_base_c80`.
- **Non-race/family parity:** all 869,579 non-`race`/`creature_family` statements
  (md5 over ordered tuples `guid, kind, entity_id, property, value_json, rank, layer,
  source, target_build` = `b56c0b3852affadd6a5081295c8ea8f6`) and all 172,500
  non-`race`/`creature_family` entities (`(kind, id)` md5
  `c2dfb7a40494f572cd51a9105ec69b0b`) are **byte-identical** across base build,
  candidate build and live prod.

## Tests + eval on scratch (read-only DSN)

`NOTTHOTT_DSN="dbname=oracle_racepet_f1a user=notthott host=/var/run/postgresql"
PGOPTIONS='-c default_transaction_read_only=on' go test -count=1 ./...` from `head/`
→ **exit 0** (48 packages `ok`, 0 FAIL lines). `preexisting_test_edits` = **0**.

Frozen ask eval is now **355** rows on this base (after landed ask expansions; card
allowed "eval 323/323 or current frozen count"). Verbose askengine run on scratch:
- `ASK EVAL ALL 355 LIVE PG: total=355 pass=355 fail=0`
- `ASK EVAL KINDS_C LIVE PG: overall_pass=355/355 kinds_c_pass=19/19`
- `ASK EVAL OFFLINE ROUTING: matched=332/332 (across all 355 CSV rows)`

## Verify script

`scripts/verify_race_pet_import.sh` (`100755`, inline Python only, no `.py` files):
universal port gate (integer 1024..65535 except 8123, unbound per `ss -tln`; never
starts an HTTP server). Read-only DSN handling (`PGOPTIONS` + `options`, never
`SET`). Rebuild gate only runs on dbnames starting with `oracle_racepet_` and
refuses any other dbname. Inline-Python checks: source/PG entity and per-property
statement parity, totals (856/153/1009), provenance, all-row cross-check of all 58
races and all 27 families (values and absence), explicit deterministic 20-per-kind
SQLite cross-checks (**20/20 race**, **20/20 creature_family**), matrix & racial
spell rollups, optional `PRE_FIX_DSN` (0 race/family kinds on prod) and `BASE_DSN`
(exact statements/entity delta vs base/prod). Two-rebuild reprohash determinism gate
on `SCRATCH_DSN` (or `DSN`).

Observed runs:
- `PORT=19075` (full script incl. 2 rebuilds, `PRE_FIX_DSN` + `BASE_DSN` = prod):
  exit 0, **17 PASS / 0 FAIL / 0 SKIP**, rebuild hashes identical `b777b9da…`.
- `PORT=19402` (full script incl. 2 rebuilds, `PRE_FIX_DSN` + `BASE_DSN` = prod):
  exit 0, **17 PASS / 0 FAIL / 0 SKIP**, rebuild hashes identical `b777b9da…`.
- Refusals: `PORT=8123` → exit 2 (`refused_port_range`); `PORT=22` → exit 2
  (`refused_port_range`); `PORT=5432` (bound, ≥1024) → exit 2 (`port_already_in_use`).

## F2 surface hook (`/races` + `/pets`)

- `race` holds all 58 `ChrRaces` rows (retail NPC/dragonriding sub-races included);
  F2 browse should use held fields (`charbaseinfo` `classes` presence or
  `playable_race_bit` / `alliance` / `ui_display_order`) deliberately and state its
  filter rule honestly — never silently drop rows without labeling.
- `alliance` is raw (0/1/2); `faction_id` is raw client faction index and does not
  resolve in `Faction` for 6 rows (115/116/3628/3629). Prefer `alliance` + explicit
  label legend documented from held data.
- `racial_spells` (spell IDs → house spell tooltips / links, all named in `SpellName`)
  and `racial_abilities` (raw client name/desc/short_description/icon_fdid) are held
  for the 10 classic + Skyborne races; absent on the other 48 → render the house
  honest-empty state (missing ≠ empty array). Art FDIDs
  (`create_screen_fdid`/`select_screen_fdid`/`icon_fdid`) are numbers only until the
  separate art extraction card lands.
