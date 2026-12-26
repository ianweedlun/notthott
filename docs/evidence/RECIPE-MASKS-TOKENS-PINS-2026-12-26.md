# RECIPE-MASKS-TOKENS-PINS-2026-12-26 — class/race mask decoders, unmodified-base `$s`/`$o` helpers, API build-pin gate

- **Date:** 2026-12-26 (EST; live API probes and local SQLite read-only checks re-run 2026-12-26)
- **Author:** bender (kanban `t_20c40527`)
- **Branch / candidate commit:** branch `feat/go-recipes-masks-tokens`; candidate commit `"recorded in commit message"`
- **Base:** `ed5a53b603e38319cefe1716e9dcace07447a7285c0f43388eab4e9f85ed7562` (`origin/main` at branch point)
- **Go package:** `head/internal/pipeline/recipes/` (package `recipes`, stdlib only: `math`, `sort`, `fmt`, `regexp`, `strconv`)
- **Scope:** Go-only standalone recipes + hermetic Go unit tests + this recipe record. Pure deterministic functions; **no production resolver or surface wiring** (`head/internal/surfaces/`, `head/internal/oracle2/`, `head/cmd/` untouched). **Read-only evidence; no DB rebuild, no `ORACLE.md` edit, no `ORACLE_RULES_VERSION` bump, zero Python files added or edited** (`toolkit/` is legacy and untouched). Rules-version bumps and wiring are owner-only decisions on separate cards.

---

## 1. Inputs & pins

All local DB2 facts below come from the pinned hotfix-applied client export, queried read-only (`sqlite3 -readonly`, i.e. URI `mode=ro`).

| Pin item | Measured value | Provenance |
| --- | --- | --- |
| Client export path | `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` | `_meta` key/value rows (`SELECT key, value FROM _meta`) |
| `build_version` | `1.60.1.71619` | `_meta.build_version` |
| `build_key` | `2544a6cbf19971cf97258bcc87b3285c` | `_meta.build_key` (matches NGDP `BuildConfig` for 71619) |
| `dbcache_status` | `applied` | `_meta.dbcache_status` |
| `dbcache_sha256` (pinned export) | `0f6e676bdbc15fef623ea687f299660e36dffe4a17117a0c33ab71c6a6fd6c11` | `_meta.dbcache_sha256` |
| `defs_wowdbdefs_commit` | `3a7954cfb8ee4f1132c83cd1859753294ee8964b` | `_meta.defs_wowdbdefs_commit` |
| `_meta.exported_at` | `2026-12-23T16:05:06Z` | `_meta.exported_at` |
| **Local live `DBCache.bin` hash today (2026-12-26)** | `5c689070bf1d85662a85fadccb3745bc5fb2b291573840c9a3003c84399cc63c` (`5c689070bf1d…`) | `sha256sum ".../World of Warcraft/_forever_/Cache/ADB/enUS/DBCache.bin"` on local install |

**Critical finding — live hotfix cache drifted:** the live install's `DBCache.bin` hash today (`5c689070bf1d…`) differs from the pinned export's `dbcache_sha256` (`0f6e676b…`) even though both are build `1.60.1.71619`. Live client hotfixes have drifted since the 2026-12-23 export. **These recipes bind to the pinned hotfix-applied SQLite export, never to raw live `DBCache.bin` without a fresh re-export and pin bump.** Recipes must record `_meta.build_version` + `_meta.dbcache_sha256` as their hotfix-layer provenance.

**`wago.tools` CSVs are pre-hotfix** (`wow-dev` skill, `references/acquisition-pipeline.md`): they are the build-time CDN file without DBCache hotfix replay. **Never use a wago CSV to override our hotfix-applied DB2 rows.** Use wago only for corroboration or explained base-vs-hotfix diffs.

---

## 2. First-party official Battle.net API recipe (tier-0, build-gated)

### 2.1 Auth & request pattern

- **Credentials:** read from process environment variables **`BLIZZARD_CLIENT_ID`** and **`BLIZZARD_CLIENT_SECRET`** only. Never write client IDs, secrets, or access tokens to disk logs, commit messages, or docs (none appear in this repo or document).
- **Token request:** `POST https://oauth.battle.net/token` with HTTP Basic auth (`BLIZZARD_CLIENT_ID`:`BLIZZARD_CLIENT_SECRET`) and body `grant_type=client_credentials` → returns `access_token`, `token_type=bearer`, `expires_in≈86399`.
- **API request pattern:**

  ```
  GET https://us.api.blizzard.com<path>?namespace=static-forever-us&locale=en_US
  Authorization: Bearer <token>
  ```

  (`<token>` above is a placeholder, never a literal credential.) Also seen in `docs/evidence/BLIZZARD-API-COVERAGE.md`: sending `Battlenet-Namespace: <ns>` header alongside `?namespace=` query; the query-parameter form above is what was re-measured on 2026-12-26.
- **Mandatory per-call recording:** record HTTP status and the **`battlenet-namespace` response header** on every call — payloads carry no build field, so the served namespace header is the only first-party build identity of the response.

### 2.2 Measured results (live 2026-12-26; consistent with `t_1623400a` on 2026-12-22)

| Probe (`locale=en_US` on every call) | HTTP | `battlenet-namespace` response header | Note |
| --- | ---: | --- | --- |
| `/data/wow/playable-class/1`, `namespace=static-forever-us` | **200** | `static-1.60.1_70399-forever-us` | Generic alias is **server-pinned to build 70399**, not client pin 71619 |
| `/data/wow/playable-class/1`, `namespace=static-1.60.1_71619-forever-us` | **403** | (absent) | Explicit current-client static namespace is rejected |
| `/data/wow/playable-class/1`, `namespace=dynamic-1.60.1_71619-forever-us` | **403** | (absent) | Explicit current-client dynamic namespace also rejected |
| `/data/wow/playable-class/1`, `namespace=dynamic-forever-us` | **404** | `dynamic-forever-us` | Dynamic namespace does not serve static playable-class endpoints |
| `/data/wow/item/2589`, `namespace=static-forever-us` | **200** | `static-1.60.1_70399-forever-us` | `purchase_price: 55`, `sell_price: 13`, `level: 5`, `required_level: 0` |

Item 2589 field mapping & comparison:
- Official API keys are **`purchase_price`** (not `buy_price`) and **`sell_price`**, in **copper**. They map to client `ItemSparse.BuyPrice` and `ItemSparse.SellPrice` (and our `buy_price`/`sell_price` fields). API `level` / `required_level` map to `ItemSparse.ItemLevel` / `ItemSparse.RequiredLevel`.
- Local client check on pinned 71619 SQLite: `SELECT ID, BuyPrice, SellPrice, ItemLevel, RequiredLevel FROM ItemSparse WHERE ID=2589;` → `2589|55|13|5|0` (item name `Linen Cloth` in `ItemSparse.Display_lang`). The **55/13 copper price fields, level 5, required_level 0 match** the 70399 API values.
- **However, every comparison must pass `APIBuildComparable(servedBattlenetNamespace, targetBuildVersion)` first.** For `static-1.60.1_70399-forever-us` vs `1.60.1.71619`, `APIBuildComparable` returns `false, "namespace build 70399 != target build 71619 (not comparable)"`. Per **`ORACLE.md` Principle 1** (client-tier-0 rule: an API namespace targeting a different build is **flagged and not comparable** for contradiction resolution), API values here are corroboration at build 70399 only — never a conflict winner over the 71619 client export. Consistent with `docs/evidence/BLIZZARD-API-COVERAGE.md` (card `t_1623400a`).

### 2.3 `APIBuildComparable` contract (`pins.go`)

- Namespace build ID = last `_<digits>-` segment of `servedBattlenetNamespace` (`static-1.60.1_70399-forever-us` → `70399`). Unparseable/empty namespace → `(false, "unparseable namespace ...")` (fail closed).
- Target build ID accepted forms: dotted `1.60.1.71619` (trailing `.71619` → `71619`) or underscore `1.60.1_71619-forever-us` (last `_<digits>-` → `71619`). Unparseable target → `(false, "unparseable target build version ...")`.
- Both parse cleanly and equal → `(true, "")`; otherwise `(false, "namespace build <ns> != target build <target> (not comparable)")`. Numeric comparison (`strconv.ParseUint`), pure stdlib `regexp`/`strconv`/`fmt`.

### 2.4 Exact local DB2 SQL to build caller maps

Open the pinned export **read-only** (e.g. DSN `file:/home/ian/notthott-data/wowf-1.60.1.71619.sqlite?mode=ro`):

```sql
SELECT ID, Name_lang FROM ChrClasses;
SELECT ID, Name_lang FROM ChrRaces;
```

Build `map[int]string` as `m[int(id)] = name`. Verified `ChrClasses` rows (exactly 9 classes on Forever, **ID 6 absent**):

| ID | Name_lang | Bit value `1 << (ID-1)` |
| ---: | --- | ---: |
| 1 | Warrior | 1 |
| 2 | Paladin | 2 |
| 3 | Hunter | 4 |
| 4 | Rogue | 8 |
| 5 | Priest | 16 |
| 7 | Shaman | 64 |
| 8 | Mage | 128 (`1<<7`) |
| 9 | Warlock | 256 (`1<<8`) |
| 11 | Druid | 1024 (`1<<10`) |

`ChrRaces` IDs 1–8 (`SELECT ID, Name_lang FROM ChrRaces WHERE ID BETWEEN 1 AND 8 ORDER BY ID` — note filter only in the verification query; production map uses all rows): 1 Human, 2 Orc, 3 Dwarf, 4 Night Elf, 5 Undead, 6 Tauren, 7 Gnome, 8 Troll. (`ChrRaces` has 58 rows total, including non-playable races; pass the full map or a filtered map — the decoder emits only IDs present in the caller's map.)

---

## 3. Class & race mask recipes

### 3.1 Class mask — `DecodeClassMask(mask uint32, classesByID map[int]string) []string`

- **Formula:** class ID `c` is selected iff `c >= 1`, `c <= 32`, `c` is a key in `classesByID`, and `mask & (1 << (c-1)) != 0`. Output sorted by ascending `classID`.
- **Never guesses unmapped names:** bits for IDs absent from `classesByID` emit nothing. In particular **bit 5 (`1<<5 = 32`) is ID 6 Death Knight, which is ABSENT from Forever `ChrClasses`** — on Forever, class masks with bit 5 set omit it rather than labelling `"Death Knight"`. `c <= 0` keys are also guarded so a shift is never negative.
- **Worked examples (all verified against pinned 71619 SQLite + world layers):**

| Mask | Bit expansion | Result | Evidence |
| ---: | --- | --- | --- |
| `1` | bit 0 → ID 1 | `["Warrior"]` | `ChrClasses` ID 1 |
| `64` | bit 6 → ID 7 | `["Shaman"]` | `ItemSparse.AllowableClass=64` real rows: `16518` "Blood Guard's Mail Walkers", `16519` "Blood Guard's Mail Grips", `16520` "Legionnaire's Mail Cinch" — Shaman mail PvP pieces (`SELECT s.ID, s.Display_lang FROM ItemSparse s WHERE s.AllowableClass=64 LIMIT 3`) |
| `1024` | bit 10 → ID 11 | `["Druid"]` | `ChrClasses` ID 11 (`1<<10`) |
| `256` | bit 8 → ID 9 | `["Warlock"]` | Oracle `quests.classes=256` (`oracle-v1.4-2026-12-23.sqlite` `quests` table) on IDs `1471` "The Binding" and `1473` "Creature of the Void" (also `1470` "Piercing the Veil" and `1472` "Devourer of Souls" all `classes=256`); Warlock-only class quests |
| `0` | none | `[]` | — |
| `1535` (`0x5FF`) | bits `0,1,2,3,4,5,6,7,8,10` (`0xFF + 0x100 + 0x400 = 255 + 256 + 1024`) | `["Warrior","Paladin","Hunter","Rogue","Priest","Shaman","Mage","Warlock","Druid"]` — **bit 5 (`32`, ID 6) skipped** because ID 6 is absent from `classesByID` (bit 9 / `512` / ID 10 is not set in `0x5FF` and would also be skipped) | `ChrClasses` 9 Forever class rows |
| `1<<4 + 1<<5` (`48`) | bit 4 → ID 5 Priest; bit 5 → ID 6 absent | `["Priest"]` | Demonstrates unmapped bit omission |

### 3.2 Race mask — `DecodeRaceMask(mask uint64, raceNamesByID map[int]string) []string`

- **Formula:** compute `low := uint32(mask & 0xFFFFFFFF)`. Race ID `r` is selected iff `r` is in **`[1, 32]`**, `r` is a key in `raceNamesByID`, and `low & (1 << (r-1)) != 0`. Output sorted by ascending race ID.
- **Shift & bit-range guard (deliberate):** bit `(raceID - 1)` for `raceID` 1..32 maps to low32 bits 0..31. We cap checks to `raceID >= 1 && raceID <= 32` so no negative or ≥32 shift on the 32-bit word is attempted, and bits above bit 31 are ignored cleanly.
- **High 32 bits deliberately excluded (open observation):** EG Link `quests.enUS.json` (`quests` map) stores `raceMask` as a **16-hex-digit 64-bit string** (e.g. `ffffffffffffffff`, `000000010000004d`, `00000002000000b2` — the 16-hex form is confirmed in the file; `0x10000004D` and `0x2000000B2` appear as decimal `races` integers in Polestar/Oracle). Measured decimal values:
  - `4294967373` = hex `0x10000004D` (16-hex padded `000000010000004d`)
  - `8589934770` = hex `0x2000000B2` (16-hex padded `00000002000000b2`)
  - Empirical hex correlation with `world:polestar` `quest.side` (`world-polestar-2026.12.1.sqlite` `quest.races` INTEGER, `quest.side`; `target_build=1.60.1.71346`, `source=world:polestar`, retrieved 2026-12-22 — lower-tier world layer, cross-checked against tier-0 `ChrRaces` names):
    - low32 `0x4D` = bits 0,2,3,6 → race IDs `1,3,4,7` → **`Human, Dwarf, Night Elf, Gnome`** (Alliance) ↔ `side=1`.
    - low32 `0xB2` = bits 1,4,5,7 → race IDs `2,5,6,8` → **`Orc, Undead, Tauren, Troll`** (Horde) ↔ `side=2`.
  - High 32 bits (`0x00000001` vs `0x00000002`) correlate with the Alliance/Horde faction side tag and are **intentionally NOT used to invent race names**. Exact high32 bit semantics beyond that faction-side correlation remain an **open observation**; high bits are ignored rather than guessed.
- **Explicitly omitted unmapped bits:** any bit whose `raceID` is absent from `raceNamesByID` (e.g. IDs > 8 when caller supplies only the 8 classic playable races), race IDs outside `[1, 32]`, and **all 32 high bits** (`mask >> 32`).
- **Worked test vectors:**
  - `uint64(0x10000004D)` (`4294967373`) → `["Human","Dwarf","Night Elf","Gnome"]`
  - `0x00000002000000B2` (`8589934770`) → `["Orc","Undead","Tauren","Troll"]`
  - `0xFFFFFFFFFFFFFFFF` with IDs 1..8 map → the 8 names in ID order
  - Unknown bits absent from map → ignored; `0` → `[]`

### 3.3 Live defect & ready-to-wire scope (wiring is a separate card)

- **Live defect measured:** `/quests/5` ("Jitters' Growling Gut") currently displays raw `Races 4294967373` in its field drawer — `oracle-v1.4-2026-12-23.sqlite` `quests` row `id=5` has `races='4294967373'`, `races_src='world:polestar'`, `side=1`. Decoding `races` low32 against `ChrRaces` turns that drawer value into Human, Dwarf, Night Elf, Gnome (client-evidenced labels).
- **Ready to wire (NOT wired here):**
  - Item detail "Which classes can use it" from tier-0 `ItemSparse.AllowableClass` via `DecodeClassMask`.
  - Quest `classes` mask via `DecodeClassMask` (verified `classes=256` Warlock quests `1470` "Piercing the Veil", `1471` "The Binding", `1472` "Devourer of Souls", `1473` "Creature of the Void").
  - Quest `races` low32 via `DecodeRaceMask` with documented high32 exclusion + provenance note.
  - Each wiring change needs its own card, surface tests, and owner review; this package changes no UI or API output today.

---

## 4. Spell token recipes & **PROPOSED** rules-bump items for owner

> **OWNER-ONLY RULES BUMP WARNING:** Everything marked **PROPOSED** below is evidence for owner review only. No rule in `ORACLE.md` is changed by this card, `ORACLE_RULES_VERSION` is untouched, and the Go package is not called by any production resolver.
>
> **Default-tooltip-only rule (owner, 2026-12-26):** default pages show the **default, unmodified spell**. Every formula below uses **unmodified, hotfix-applied client DB2 base values** (`SpellEffect.EffectBasePointsF`, `SpellEffect.EffectAuraPeriod`, `SpellDuration.Duration` via `SpellMisc.DurationIndex`) — **NEVER character spell power, NEVER gear bonuses, NEVER talent multipliers, and NEVER tooltip coefficient notes** (e.g. Corruption's `0.2` coefficient note is NOT multiplied into `$o1`'s default number).

### 4.1 Token → formula → evidence → current `ORACLE.md` status → recommendation

| Token | Formula on unmodified client DB2 columns | Evidence strength | Current `ORACLE.md` status (rules v1.2 spell-tooltip table, lines 107–131) | Recommended owner decision (**PROPOSED**) |
| --- | --- | --- | --- | --- |
| `$sN` positive / zero base | `SpellEffect.EffectBasePointsF` (effect index `N-1`, `DifficultyID=0` per row 6C+7B) — unchanged | **PROVEN** local client table (`SpellEffect.EffectBasePointsF`) + 18/18 rulings precedent | **Q1 ruling 1A mapped**: `EffectBasePointsF` is the amount; `0` is a true zero (170 base-0 occurrences stay) | **Keep as-is** for positive and zero bases |
| `$sN` negative base | `abs(SpellEffect.EffectBasePointsF)` (Go: `AbsSAmount`) | **EMPIRICAL** matched ForeverDB render: 21992 (`$s1`) base `-25` (`EffectIndex=0`) → `"... reduces that victim's Nature resistance by 25"`, `"$s2"` base `300` → `300` at <https://foreverdb.net/spell/21992> (retrieved 2026-12-26; verbatim DB2 desc: `... Each jump reduces that victim's Nature resistance by $s1. ...`) | **Q1 (1A)** names `EffectBasePointsF` as source but does not state a sign-flip rule | **PROPOSED**: adopt positive `abs(EffectBasePointsF)` for `$s` display so resistance reduction reads `25`, not `-25`. Owner ruling required before rules bump |
| Cross-spell `$27648s1` | Follow depth 1 (same export, no cycles, strict slot uniqueness) → target `SpellEffect.EffectBasePointsF` (`SpellID=27648`, `EffectIndex=0`, `DifficultyID=0` = `-20`), then `abs(-20) = 20` | **EMPIRICAL** matched ForeverDB render: `$27648s1` on 21992 renders `"20%"` (`slowing its attack speed by 20%` — base `-20` on 27648 `EffectIndex=0`) at <https://foreverdb.net/spell/21992> (retrieved 2026-12-26) | **Q3 ruling 3B** follows cross-spell depth 1, but `ORACLE-SPELL-TOOLTIP-DECISIONS.md` Q3 text (lines 126, 355) and our live site (per `QA-UX-ROUND-20.md` line 264: `$27648s1=−20 on 21992`) show signed **`-20`** | **FLAG SIGN DISCREPANCY for owner ruling — do not silently contradict spec:** brief/spec text said `-20`, whereas ForeverDB renders `20%` (`abs(-20)`). Recommend owner rule `abs` on cross-spell `$s` too (matching the positive render), or explicitly confirm signed `-20` stays |
| `$oN` (integer-tick DoT total) | `ticks = Duration / EffectAuraPeriod` (`SpellDuration.Duration` via `SpellMisc.DurationIndex`); emit `abs(base) * ticks` **only** when `EffectAuraPeriod > 0`, `Duration > 0`, and `Duration/EffectAuraPeriod` is within `1e-9` of a positive integer (`math.Round`); else leave raw (Go: `DoTTotalAmount` returns `false`) | **EMPIRICAL** 5 real spells computed directly from client SQLite `SpellEffect` + `SpellDuration` and matched **verbatim** against ForeverDB rendered HTML (all retrieved 2026-12-26 — table in §4.2) | **Q5 / ruling 5A (row 5A)**: bare tokens incl. `$o1` **stay unmapped** (undeclared-token registry; resemblance guesses rejected). `$d` duration itself is separately mapped by **Q4 ruling 4A** (`Duration` authoritative; `MaxDuration` only when `Duration=0`) | **PROPOSED** narrow rules-bump: map `$oN` **only for exact positive integer ticks** under the default-unmodified rule, using `SpellEffect.EffectAuraPeriod` and `SpellDuration.Duration` (never `MaxDuration` unless separately ruled), and keep non-integer cases raw. Recommend adopting once owner signs off |
| `$xN` chain targets | `SpellEffect.EffectChainTargets` from description's effect (index 0) | Owner-ruled on 18/18 pages (`ORACLE.md` line 119) | **Q2 Mapped**: effect index 0 only; `$x2` and bare `$x` same column (medium confidence, 1–2 spells); `${…}` evaluated | **Keep current mapping**; leave non-zero-index `$x` expansions raw (see must-stay-raw list) |
| `$t` / `$d` non-integer or `Duration<=0` / index 0 | None (unverified) | **UNVERIFIED** | Q4A maps `$d` duration source; Q5A leaves `$t` unmapped | **Leave raw / keep current `$d` source rule only** — no new computation |
| `$m`, `$w`, `$l`, `$?`, `$a` (no radius) and other bare namespaces | None | **UNVERIFIED** for mapping | **Q5 ruling 5A**: all unmapped | **Leave raw** — resemblance guesses rejected |

### 4.2 `$o` candidate (`DoTTotalAmount`) — 5 verified vectors

Exact local client SQL (pinned 71619 hotfix-applied SQLite, `mode=ro`):

```sql
SELECT se.SpellID, se.EffectIndex, se.EffectBasePointsF, se.EffectAuraPeriod,
       sd.ID AS DurationID, sd.Duration, sd.MaxDuration
FROM SpellEffect se
JOIN SpellMisc sm ON sm.SpellID = se.SpellID AND sm.DifficultyID = 0
JOIN SpellDuration sd ON sd.ID = sm.DurationIndex
WHERE se.DifficultyID = 0 AND se.SpellID IN (133, 172, 589, 139, 339);
```

All 5 rows re-verified on 2026-12-26 against the pinned SQLite export (`EffectAuraPeriod` non-zero in all 5; `Duration == MaxDuration` in all 5). Token suffix `N` corresponds to `SpellEffect.EffectIndex = N-1` (`$o2` → `EffectIndex=1`, `$o1` → `EffectIndex=0`).

| Spell | Token | `EffectIndex` | `EffectBasePointsF` (base) | `EffectAuraPeriod` (ms) | `SpellDuration.Duration` (ms) (`DurationIndex`) | Ticks | Computed total `abs(base)*ticks` | ForeverDB URL (retrieved 2026-12-26) | Verbatim ForeverDB rendered fragment |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | --- | --- |
| 133 Fireball | `$o2` | 1 | 1 | 2000 | 4000 (`35`) | 2 | **2** | <https://foreverdb.net/spell/133> | `"... and an additional 2 Fire damage over 4 sec."` (DB2 template: `Hurls a fiery ball that causes $s1 Fire damage and an additional $o2 Fire damage over $d.`) |
| 172 Corruption | `$o1` | 0 | 10 | 3000 | 12000 (`29`) | 4 | **40** | <https://foreverdb.net/spell/172> | `"Corrupts the target, causing 40 Shadow damage over 12 sec."` (tooltip coefficient note `0.2` **not** applied in default base number — owner default-only rule) |
| 589 Shadow Word: Pain | `$o1` | 0 | 5 | 3000 | 18000 (`85`) | 6 | **30** | <https://foreverdb.net/spell/589> | `"... causes 30 Shadow damage over 18 sec."` (DB2 template: `A word of darkness that causes $o1 Shadow damage over $d.`) |
| 139 Renew | `$o1` | 0 | 9 | 3000 | 15000 (`8`) | 5 | **45** | <https://foreverdb.net/spell/139> | `"Heals the target of 45 damage over 15 sec."` (DB2 template: `Heals the target of $o1 damage over $d.`) |
| 339 Entangling Roots | `$o2` | 1 | 5 | 3000 | 12000 (`29`) | 4 | **20** | <https://foreverdb.net/spell/339> | `"... causes 20 Nature damage over 12 sec."` (DB2 template: `Roots the target in place and causes $o2 Nature damage over $d. ...`) |

Negative cases returning `(0, false)`: `period=0`, `duration=-1` (sentinel), `duration<=0`, and non-integer tick ratio `duration=10000, period=3000` (`ticks=3.333…`). Floating tolerance `1e-9` on `|ticks - math.Round(ticks)|` avoids float division false negatives while rejecting true fractions.

### 4.3 Must-stay-raw list (explicit non-goals)

Leave the raw token untouched (and recorded in the undeclared-token registry where applicable) for:
- **`Variance != 0` decimal ranges beyond verified cases** (see §4.4 — variance ranges are NOT implemented in the Go package).
- **Non-integer `$t`/`$d` values** and any `$d` case with **`Duration<=0` or index 0** ambiguity not covered by `ORACLE.md` Q4A — leave raw.
- **`$x` non-zero-index** expansion beyond the owner-mapped description effect (effect index 0), other than the narrow `$x2`/bare `$x` note already recorded in `ORACLE.md` Q2 (which itself is medium-confidence and not extended here).
- **No-radius `$a`** — area radius formulas are unverified here; leave raw.
- **`$m`, `$w`, `$l`, `$?` namespaces** (and other bare tokens under row 5A) — **leave raw**; `$?` conditionals and `$l` target plurals remain governed by their existing rules only.
- **Any `$o` token that fails `DoTTotalAmount`'s `ok` check** (zero/negative period, sentinel/negative/zero duration, non-integer ticks, NaN/Inf) — returns `false` and the caller must render the raw token.

### 4.4 `$s` variance-range observation (recorded for completeness; NOT implemented)

Token research observed `$s` damage ranges where `SpellEffect.Variance != 0` matching empirical formula `round(base*(1∓Variance/2))` (i.e. low = `round(base*(1 - Variance/2))`, high = `round(base*(1 + Variance/2))`) against ForeverDB renders:

| Spell (`EffectIndex=0`, `DifficultyID=0`) | `SpellEffect.EffectBasePointsF` (`base`) | `SpellEffect.Variance` (exact DB2 REAL) | Computed `base*(1-Var/2)` / `base*(1+Var/2)` | Rounded range | ForeverDB matched render text |
| --- | ---: | ---: | --- | --- | --- |
| 421 | 215 | `0.12745098769664764` | 201.2999 / 228.7000 | **201 to 229** | `"201 to 229"` |
| 596 | 178 | `0.064308680593967438` | 172.2767 / 183.7233 | **172 to 184** | `"172 to 184"` |
| 133 (Fireball direct `$s1`) | 20 | `0.4444444477558136` | 15.5556 / 24.4444 | **16 to 24** | `"16 to 24"` |

*(All three `Variance` values above were queried directly from the pinned 71619 `SpellEffect` table on 2026-12-26; `base` 215, 178, 20 likewise.)*

**Honesty / scope boundary:** this is **EMPIRICAL / unverified-decimal-rounding** evidence — three integer-boundary matches do not prove half-up vs half-even rounding, boundary behaviour at exact `.5` values, or tooltip behaviour when base is negative. It is **NOT implemented in `head/internal/pipeline/recipes/`**. If pursued later, it needs its own fixture census and an explicit owner rules-bump ruling; until then `$s` values with unverified variance stay out of scope.

---

## 5. Verification & scope gates

Run from `/tmp/wt-go-recipes/head` (pure Go stdlib, hermetic tests — no `/home/ian/notthott-data` access and no PostgreSQL in tests):

- `go test -count=1 -v ./internal/pipeline/recipes/...` → **PASS** (`ok github.com/ianweedlun/notthott/head/internal/pipeline/recipes`).
- `go vet ./internal/pipeline/recipes/...` → exit 0, no output.
- `gofmt -l internal/pipeline/recipes/` → prints nothing.

Out-of-scope / not done: no `ORACLE.md` or `ORACLE_RULES_VERSION` edit, no `toolkit/` or Python edits, no DB rebuild or write, no surface/resolver wiring, no push, no PR, no merge. Local candidate ref `refs/backup/go-recipes-masks-tokens` only.
