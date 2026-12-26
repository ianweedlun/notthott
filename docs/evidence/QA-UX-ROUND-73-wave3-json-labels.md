# QA-UX-ROUND-73 — Closure QA on `03029ea5…` Wave 3 Ask (`main` JSON fix) + item `allowable_class` labels

**Verdict: GREEN** — 0 confirmed REDs, 0 issues filed. Deploy-SHA gate `check-sha.sh 03029ea5…` **MATCH** at OPEN and CLOSE; density gate **exit 0, `ok: true`, `breaches: []` (13/13 `ok`)**; OpenAPI `AskResult` **102/102 valid** across 51 distinct queries × 2 hosts (exceeds the ≥40 requirement). Two non-blocking phrasing-coverage notes and one pre-existing unchanged-markup `tiny-text` carry-over on `/items/7508` model caption are recorded below (no issues filed, per card instructions).

- **Task:** `t_1d2146a3` (QA-UX-ROUND-73), QA date 2026-12-26, tester dwight. Read-only QA throughout: HTTP `GET` only (browser UA `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36`), `PGOPTIONS='-c default_transaction_read_only=on'` on all `psql` calls with `-U notthott`, no git edits/commits/PRs, no service restarts, no deploys. Repo scripts extracted from the exact deployed SHA via `git archive 03029ea5…` into an isolated scratch dir (never run from the lagging shared checkout); temp dirs cleaned up after.

## 0. Deploy-SHA gate (OPEN and CLOSE) and live data / release pins

### `check-sha.sh` OPEN (before any QA probe)

```
deployed_sha   03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc
target_sha     03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc
manifest_code  03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

- `cat /home/ian/notthott-serve/deploy.commit` = `03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc` (`RC=0` on `check-sha.sh`).

### `check-sha.sh` CLOSE (after all QA probes)

```
deployed_sha   03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc
target_sha     03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc
manifest_code  03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

- `deploy.commit` still `03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc`.
- Loopback `http://127.0.0.1:8123/api/v1/manifest` and public `https://notthott.bot/api/v1/manifest` (re-checked at CLOSE): `code.sha = "03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc"` (`source: "env"`), `release.id = "v2026.12.6"`, `release.matches_served = true`, `release.mismatched = []`.
- Site build key: `1.60.1.71619` (`2544a6cbf19971cf97258bcc87b3285c`), locale `enUS`, release `created_at` `2026-12-26T20:02:56Z`.

### Served PostgreSQL DB and `reprohash`

- Running process PID `2822734` `/proc/<pid>/cmdline`: `/home/ian/notthott-serve/go-bin/notthott-go serve --addr 0.0.0.0:8123 --dsn dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql ...`
- Process `environ`: `NOTTHOTT_RELEASE_INDEX=/home/ian/notthott-data/release-index-2026-12-26-b1.json`, `NOTTHOTT_CODE_SHA=03029ea5bb5129e626d4b62984e8480f657f004edb3e501d9d89c053694a84fc`.
- Live `notthott-go reprohash --dsn "<served dsn>"` (read-only): `reprohash = 02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359`, `statements = 863001`, `entities = 171833`, `qualifiers = 5681` — matches `/home/ian/notthott-serve/canon-reprohash` and direct read-only SQL `count(*)` (`statements` 863,001; `entities` 171,833; `qualifiers` 5,681).
- Rollback DBs: `oracle_v2_v151_84888808` = **713,724** statements; `oracle_v2_2b1030a5` = **713,466** statements (both exact).
- Oracle descriptor `/home/ian/notthott-data/oracle-b1-pg-2026-12-26.json` sha256 = `31655d833d6af19b16d177bb7e3759a210475917a43e19dcc1d2c273fc071510`, identical to release-index `v2026.12.6` oracle layer `sha256` and page-rendered `sha256` on `/data-releases/v2026.12.6`. Descriptor fields: `reprohash` `02a730c3…7359`, `dsn_dbname` `oracle_v2_b1_prod_02a730c3`, `code_commit` `828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b` (the commit that BUILT the DB), `rules_version` `1.5.1`.
- **Build-commit vs running-code distinction — honest, no false claim:** running code SHA is `03029ea5…` (manifest `code.sha`, `NOTTHOTT_CODE_SHA`); DB build commit is `828c1047…` (descriptor `code_commit`), with pure code-only commits `cbeac3f4` / `a77a2e6` / `03029ea5` in between that did not rebuild the DB. Neither `/data-releases` nor `/data-releases/v2026.12.6` claims DB build commit == current code commit: on `/data-releases/v2026.12.6` the oracle layer `Commit / release` renders `not recorded` (not `03029ea5` or `828c1047`), and the page renders `Pins vs served: 7 of 7 match` — consistent with manifest `matches_served: true` and `mismatched: []`.

## 1. Wave 3 spell-attribute and item class-mask answers — JSON `main` + HTML `/ask`

All probes run on **loopback `127.0.0.1:8123` AND public `https://notthott.bot`**: every query below returned identical `status`, `intent`, and `main` on both hosts, and the HTML `/ask` answer card carried the same value text.

### 1.1 Frostbolt (spell 116 Rank 1) — SQL `v_field_provenance` oracle

SQL values for `kind='spell', entity_id='116'`: `cast_time_ms=1500`, `range_min_yards=0`, `range_max_yards=30`, `duration_ms=5000`, `cooldown_ms=0`, `gcd_ms=1500`, `name="Frostbolt"`.

| Query | `status` / `intent` | JSON `main` (verbatim) | HTML `/ask` visible | Verdict |
|---|---|---|---|---|
| `What is Frostbolt's cast time?` | `answered` / `spell.attr` | `Frostbolt (Rank 1) — Cast time: 1.5 sec (1500 ms)` | contains `1.5 sec` / `1500`; `[Frostbolt]` `/spells/116` with `data-notthott="spell:116"` in raw HTML | PASS |
| `What is the cast time of Frostbolt?` | `answered` / `spell.attr` | `Frostbolt (Rank 1) — Cast time: 1.5 sec (1500 ms)` | same; linked `[Frostbolt]` | PASS |
| `What is the range of Frostbolt?` | `answered` / `spell.attr` | `Frostbolt (Rank 1) — Range: 0–30 yd` | `0–30 yd` | PASS |
| `What is the cooldown of Frostbolt?` | `answered` / `spell.attr` | `Frostbolt (Rank 1) — Cooldown: none` | `Cooldown: none` (matches SQL `cooldown_ms=0`, never `not held`) | PASS |
| `How long does Frostbolt last?` | `answered` / `spell.attr` | `Frostbolt (Rank 1) — Duration: 5 sec (5000 ms)` | `5 sec` / `5000 ms` | PASS |

- `main` is never bare `Frostbolt — Rank 1` on these answers; body cites `held client SpellCastTimes.Base` / `SpellRange` / `cooldown_ms` / `SpellDuration.Duration` and `Source: client (1.60.1.71619)`; `layers` / `provenance` carry `client`.
- Shipped `scripts/verify_ask_json_main.sh` (deployed-SHA blob) against live loopback: **`EXTERNAL_BASE=http://127.0.0.1:8123` -> `SUMMARY pass_count=19 fail_count=0`, exit 0** (no server spawned/stopped by the script).

### 1.2 Generalization, rank-2 and `partial` honesty controls (R55 non-hardcoding)

| Probe | SQL oracle for that exact ID | Observed `status` / `intent` | `main` | Assessment |
|---|---|---|---|---|
| `What is the cooldown of Blade Flurry?` | spell `13877` `cooldown_ms=120000` | `answered` / `spell.attr` | `Blade Flurry — Cooldown: 2 min (120000 ms)` | Exact SQL match (not `none`) |
| `What is the cooldown of Hearthstone?` | spell `8690` `cooldown_ms=0` | `answered` / `spell.attr` | `Hearthstone — Cooldown: none` | Exact SQL match (`0` ms) |
| `What is the cast time of Pyroblast?` | spell `11366` `cast_time_ms=6000` | `answered` / `spell.attr` | `Pyroblast (Rank 1) — Cast time: 6 sec (6000 ms)` | Resolves to that spell, exact SQL `6000 ms` (not `1500`) |
| `What is the cast time of Chaos Bolt?` | spell `403629` `cast_time_ms=2500` | `answered` / `spell.attr` | `Chaos Bolt — Cast time: 2.5 sec (2500 ms)` | Exact SQL `2500 ms` |
| `What is the cast time of Frostbolt rank 2?` | spell `205` (`Frostbolt` Rank 2) `cast_time_ms=1800` | `answered` / `spell.attr` | `Frostbolt (Rank 2) — Cast time: 1.8 sec (1800 ms)` | Rank-2 phrasing routes correctly, exact `1800 ms` |
| `How long does Charge last?` | spell `100` HAS `name` (`Charge`), LACKS `duration_ms` | `partial` / `spell.fact` (`reason: "spell_duration_not_held"`) | `Charge — Rank 1` | Honest `partial`, never invents 5 sec or 0 ms |
| `What is the duration of Charge?` | same | `partial` / `spell.fact` (`spell_duration_not_held`) | `Charge — Rank 1` | Honest `partial` |
| `How long does Hearthstone last?` | spell `8690` LACKS `duration_ms` | `partial` / `spell.fact` (`spell_duration_not_held`) | `Name Hearthstone` | Honest `partial`, no fabricated duration |

Non-blocking phrasing observations are in §5 (Coverage notes).

### 1.3 Item `allowable_class` — SQL + independent bit-decode oracle

Forever class bit math: `{1:Warrior,2:Paladin,3:Hunter,4:Rogue,5:Priest,7:Shaman,8:Mage,9:Warlock,11:Druid}`, bit `1<<(c-1)`, **never** class ID 6. SQL `v_field_provenance` (`kind='item'`, `property='allowable_class'`): `7508` = `128` (`Ley Orb`), `22011` = `-1` (`Beastmaster's Bindings`), `226885` = `4` (`Beastmaster's Bindings`), `2589` = `32767` (`Linen Cloth`).

| Query | Expected mask decode | Observed `status` / `intent` | JSON `main` (verbatim) | Verdict |
|---|---|---|---|---|
| `Which classes can use Ley Orb?` | 128 -> Mage | `answered` / `item.class_mask` | `Ley Orb — Classes (client mask): Mage` | PASS (not bare `Name Ley Orb`) |
| `Can a mage use item 22011?` | -1 all bits | `answered` / `item.class_mask` | `Beastmaster's Bindings — Allowed by client class mask: no class restriction recorded` | PASS — main says `client mask`; body says `Client AllowableClass = -1 (all class bits). Scoped to client AllowableClass mask; armor/skill proficiency rules are separate.` |
| `Can a mage use item 226885?` | 4 -> Hunter only | `answered` / `item.class_mask` | `Beastmaster's Bindings — Not allowed by client class mask: Mage` | PASS — negative verdict in `main` alone; body names `Hunter` (`Allowed classes on this mask: Hunter`) |
| `Which classes can use item 226885?` | Hunter only, no Mage | `answered` / `item.class_mask` | `Beastmaster's Bindings — Classes (client mask): Hunter` | PASS (`Hunter` in `main`, no `Mage`) |
| `Which classes can use item 8878?` (random >=2-bit positive composite filter sample, `Tome of Fire Blast VII`, mask `31360` = `0x7A80`) | 31360 bits set only on Mage bit 128 among the 9 mapped Forever classes (bit 5 for absent class ID 6 also set) -> `[Mage]` | `answered` / `item.class_mask` | `Tome of Fire Blast VII — Classes (client mask): Mage` | PASS — exact bit decode match (mapped Forever classes only, no cross-item mix-up) |
| `Which classes can use item 17412?` (mask `31264` = `0x7A40`, only bit 6 + unmapped bits among class bits) | no mapped Forever class bits set -> `[]` | `answered` / `item.class_mask` | `zzOLDCodex of Prayer of Fortitude — Classes (client mask): none of the 9 Forever client classes` | PASS — matches independent decode `[]` |
| `Which classes can use item 21820?` (mask `32767`, `Heart Candy`) | all 9 Forever classes | `answered` / `item.class_mask` | `Heart Candy — Classes (client mask): Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid` | PASS — all 9 exact, no DK |
| `Can a mage use Beastmaster's Bindings?` | two items `22011` and `226885` with different masks | `ambiguous` / `item.fact` | `2 possible matches` — `candidates` IDs `[22011, 226885]` | PASS — never guesses |
| `Which classes can use item 99999999?` | nonexistent | `not_found` / `item.fact` | `No match in build 1.60.1.71619` | PASS — never 200 `answered` with invented class |

Note on composite masks `8878`/`17412`: `value_json::bigint NOT IN (single-bit powers)` included masks with non-Forever high bit 6 set; the service decodes ONLY the 9 mapped Forever client classes and reports `none of the 9 Forever client classes` when none of those 9 bits are set — honest and consistent with independent 9-class bit math.

### 1.4 Item detail pages (W3B labels) and raw JSON preservation

Exact DOM `<tr data-field="allowable_class">` checks (label `<th>` vs value first `<td>` vs provenance `<details>`):

| Route | Label `<th>` | Visible value `<td>` | Provenance drawer & API raw numeric | Verdict |
|---|---|---|---|---|
| `/items/7508` | `Allowed classes (client mask)` | `Mage` (not bare `128`) | Drawer contains `client:ItemSparse.AllowableClass`, `client` layer, `raw: 128`; `/api/v1/items/7508` `fields.allowable_class == 128` (HTTP 200) | PASS |
| `/items/22011` | `Allowed classes (client mask)` | `Unrestricted (client mask)` (not `-1`, 0 occurrences of `empty — present, no text` on page) | Drawer `raw: -1`, `client:ItemSparse.AllowableClass`; `/api/v1/items/22011` `fields.allowable_class == -1` (HTTP 200) | PASS |
| `/items/2589` | `Allowed classes (client mask)` | `Warrior, Paladin, Hunter, Rogue, Priest, Shaman, Mage, Warlock, Druid` (all 9, not `32767`) | Drawer `raw: 32767`; `/api/v1/items/2589` `fields.allowable_class == 32767` (HTTP 200) | PASS |

`/api/v1/spells/116` also HTTP 200 and consistent with page. `/items/19019`, `/items/733`, `/quests/5` density all `status: "ok"` with `breaches: []` in the official full-budget run (§3.3).

## 2. Wave 2 + #319 + rules v1.5.1 non-regression

### 2.1 Wave 2 spot checks (loopback AND public identical)

| Query | Observed (loopback = public) | Verdict |
|---|---|---|
| `What rewards does quest 5 give?` | `intent: quest.rewards`, `status: answered`, `main` `Rewards for Jitters' Growling Gut: reputation: +6.25 Ironforge`; body `0 fixed item reward(s), 0 choice item reward(s), 5 reputation reward entr(y/ies)…` (5 questie factions, 0 item links) | PASS |
| `How much does An Earnest Proposition cost?` | `quest.money`, `main` `Turn-in cost: 20 gold (200,000 copper)` | PASS |
| `What level is Senir Whitebeard?` | `npc.fact` `answered`, `main` `Level 8-12` | PASS |
| `Show me quests in Westfall` | `area` `answered`, `main` `35 quests in Westfall` | PASS |
| `Frostbolt` | `candidates[0].id == 116` (`status: ambiguous`, `main` `47 possible matches`) | PASS |
| `What does spell 2 do?` | `spell.fact` `not_found` (`reason: spell_not_found`), `main` `No match in build 1.60.1.71619` — **same live-vs-fixture shorthand documented in QA-UX-ROUND-72**: spell 2 is absent from the live DB (`0` rows in `v_field_provenance`); live `(unresolved: $d)` path verified via `What does spell 56 do?` -> `main` = `Stun — Stuns target for $d. (unresolved: $d), Stunned.` | PASS (documented shorthand, not a regression) |
| `prereqs for quest 135` | `intent: quest.fact`, `status: answered`, `view: null` — same scalar `quest.fact` shorthand as Round 72 (card's `view.version: 1` refers to Go `SessionState{Version: 1}` in unit tests, and `AskView` OpenAPI has no `version` property) | PASS (documented shorthand) |

### 2.2 Shipped verify scripts (from deployed SHA `git archive`, read-only)

- `scripts/verify_ask_json_main.sh` with `EXTERNAL_BASE=http://127.0.0.1:8123` (no server lifecycle touched): **`SUMMARY pass_count=19 fail_count=0`**, exit 0 (includes its own OpenAPI `AskResult` check `valid=18/18`).
- `scripts/verify_ask_excellence_w1.sh` with `BASE_URL=http://127.0.0.1:8123` (header confirms `if [[ -z "$BASE_URL" ]]` guards all server start/kill logic; no process spawned or killed): **`SUMMARY pass_count=16 fail_count=0`**, `PASS overall verify_ask_excellence_w1`, exit 0 (`p50_ms=104.8`). Note: its internal default DSN env is unused on the external-`BASE_URL` path.

### 2.3 OpenAPI schema validation

- Schema: `head/internal/surfaces/apiv1/openapi.json` from `03029ea5…` (`openapi 3.1.0`), validated with Python `jsonschema` `Draft202012Validator` on `AskResult` (with `components` embedded for `$ref` resolution).
- Sampled **51 distinct queries × 2 hosts (loopback + public) = 102 distinct responses**: **`102/102 valid`**, `bad=[]`. Covers `spell.attr` (cast time, range, cooldown, duration, GCD, rank-2, multi-rank named spells), `item.class_mask` (allowed, disallowed, unrestricted, composite masks, 9-class masks), plus controls (`item.fact`, `spell.fact`, `quest.rewards`, `quest.money`, `quest.fact`, `npc.fact`, `area`, `map_locate`, `zone.level`, `dungeon.level`, `npc.quests_given`) and all 4 statuses (`answered`, `ambiguous`, `partial`, `not_found`).

### 2.4 Rules v1.5.1 non-regression (SQL read-only + API/HTML on loopback & public)

- `/zones/40`: HTML renders `9–18`/`9-18`; `/api/v1/zones/40` `fields.level_range` = `min: 9, max: 18, rules_version: "1.5.1"`. SQL `v_field_provenance` `kind='zone', property='level_range'`: `value_json->>'rules_version' == '1.5.1'` on **734/734** rows.
- `quest.prereq`: non-`world:polestar` winners = **0** (total winners **3,412**, all polestar); conflict rows (`statements` `kind='quest' AND property='prereq' AND guid ~ ':c[0-9]+$'`) = **77**; empty-array (`value_json='[]'`) conflicts = **0**.
- `npc.subname` conflict rows (`:cN`) = **41**; NPC `15078` winner `subname` = `"Fishing Extravaganza Prizes"` (`layer = world:eglink`) in SQL and `/api/v1/npcs/15078` `fields.subname`.
- `/quests/8906`: API `fields.money == -200000` and `fields.quest_rewards.money_copper == -200000` on both hosts; HTML contains `Turn-in cost: 20 gold (200,000 copper)`.
- `"0 Rage"` `power_cost`: `statements` count = **0**, `v_field_provenance` winners = **0**.

### 2.5 Density gate — CLEAN, 0 carry-overs

Ran `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:8123 --json` from the extracted `03029ea5…` tree (budget file from that exact commit, not the shared checkout; `git diff origin/main 03029ea5… -- toolkit/density-budget.json` empty).

- **`DENS_RC=0`, `ok: true`, `breaches: []`, 13/13 rows `status: "ok"`, `breaches: []` on every row.**
- Rows verified `ok`: `/models/coverage` (reading 324), `/zones/44` (571), `/quests/5` (348 vs max 487), `/npcs/2671` (278), `/items/19019` (304 vs max 440), `/items/733` (248 vs max 397), `/ask` item-level (137), `/ask` dungeon level (164), `/` (199), `/vendors/66` (264), `/trainers/542` (259), `/diff` (242), `/data-releases` (183). Zero density REDs.

## 3. Impeccable detector and headless Chromium (UI conventions)

### 3.1 Impeccable (`4.13.x`, `~/.hermes/skills/creative/impeccable/scripts/impeccable detect --json`)

Run with `TMPDIR=/tmp/imp-tmp` against `http://127.0.0.1:8123` (same served HTML as public) at `1440x900` and `390x844`:

| # | Path | 1440×900 non-advisory `tiny-text` | 390×844 non-advisory `tiny-text` | Other findings |
|---|---|---|---|---|
| 1 | `/ask?q=What+level+is+Westfall` | **0** | **0** | 1 advisory `straggler` at 390px (`p.disclaimer.leading-relaxed`, `"countries."`) |
| 2 | `/ask?q=What+are+the+rewards+for+quest+8906` | **0** | **0** | 1 advisory `straggler` at 390px (`p.disclaimer`) |
| 3 | `/ask?q=How+much+gold+does+An+Earnest+Proposition+cost` | **0** | **0** | 1 advisory `straggler` at 390px (`p.disclaimer`) |
| 4 | `/ask?q=What+quests+does+Marshal+McBride+give` | **0** | **0** | 2 advisory `straggler` at 390px |
| 5 | `/ask?q=What+is+the+cast+time+of+Frostbolt%3F` (new Wave 3) | **0** (0 findings at all) | **0** | only 1 advisory `straggler` on footer `p.disclaimer` at 390px |
| 6 | `/ask?q=Which+classes+can+use+Ley+Orb%3F` (new Wave 3) | **0** (0 findings at all) | **0** | only 1 advisory `straggler` on footer `p.disclaimer` at 390px |
| 7 | `/items/7508` | **0** on changed markup* — *see triage below: 1 pre-existing non-advisory `tiny-text` on unchanged 3D-model attribution caption* | same | 1 advisory `straggler` at 390px (`"countries."`) and 1 advisory `straggler` at 1440px (`"download"`) |

- On both **new Wave 3 views** (#5, #6): **0 non-advisory findings of any kind**, and **0 `tiny-text` findings of any kind**. The only finding is the known pre-existing advisory `straggler` on the global footer disclaimer at 390px — explicitly non-blocking per the card.
- All 4 **#319 closure views**: **0 non-advisory findings of any kind** and **0 `tiny-text`** — #319 remains closed clean.

**Triage of `/items/7508` `tiny-text` warning (non-blocking pre-existing carry-over, NOT a Wave 3 RED):**
- Finding: `{"antipattern": "tiny-text", "severity": "warning", "advisory" not set, "snippet": "11px body text", "selector": "p.font-mono.text-\\[11px\\]"}` at both viewports.
- Source HTML: `<p class="font-mono text-[11px] text-base-content/65">FileDataID 144436 · asset 1.60.1.71542 (enUS, base, key 8974db19…) · bytes unchanged in 1.60.1.71619 (0/1,502 in-scope model FDIDs changed) · display only, no download</p>` — the 3D-model preview attribution caption on items with a held model.
- **Not introduced or touched by this round's changes:** W3B PR #323 (`cbeac3f4`) `git show --stat` modified only `head/internal/surfaces/records/item_allowable.go` (new), `records.go` (+6 lines setting field `Label`/`Text` in the Go view model), its unit test, verify script and evidence doc — **zero template or CSS changes**. The identical `<p>` caption and `tiny-text` finding appears on untouched item `/items/19019` (`FileDataID 148234…`, exact same `class="font-mono text-[11px] text-base-content/65"`).
- Precedent: QA-UX-ROUND-71 #319 was RED because PR #317 *newly added* four 11px provenance `<p>` elements on changed Ask markup; QA-UX-ROUND-72 §4.1 precedent triaged pre-existing non-advisory warnings on unchanged markup (then `line-length`) as YELLOW/non-blocking carry-overs, and pre-existing 11px/line-length backlog sits in open `ui-polish` issue #253. The card's RED rule is "triage genuine new critical/high findings on changed markup as RED", and its Verdict gate is `0` confirmed non-advisory REDs. Classified **YELLOW (pre-existing, unchanged markup; backlog class of #253)**, **0 issues filed**.

### 3.2 Headless Chromium (Playwright) + JS-off SSR

Tested `/ask?q=What+is+the+cast+time+of+Frostbolt%3F` and `/ask?q=Which+classes+can+use+Ley+Orb%3F` at `1440×900` and `390×844` (4 browser sessions, each plus a fresh JS-disabled context):

| Check | Frostbolt 1440 / 390 | Ley Orb 1440 / 390 |
|---|---|---|
| `document.documentElement.scrollWidth <= innerWidth` | `1440<=1440` / `390<=390` PASS | `1440<=1440` / `390<=390` PASS |
| Hover `[Frostbolt]` / `[Ley Orb]` `data-notthott` link tooltip visible within 2s | visible (`#notthott-tip.notthott-tip`) in **104 ms / 105 ms** | visible in **219 ms / 103 ms** |
| Tooltip right edge <= viewport width | right `357` <= `1440` / `357` <= `390` | right `554.0` <= `1440` / `298.0` <= `390` |
| Escape hides tooltip | visible tooltip count after Escape = **0** | **0** |
| Heading order `h1`->`h2` (no skipped/inverted levels) | headings `['H1']` (`<h1>Ask</h1>`) — no inverted/skipped order | `['H1']` — PASS |
| Uncaught JS `pageerror` | **0** / **0** | **0** / **0** |
| `[Name]` brackets on record links (non-icon anchors to `/items/`, `/spells/`, `/quests/`, `/npcs/`, `/objects/`) | **0** violations (`[Frostbolt]`) | **0** violations (`[Ley Orb]`) |
| `data-notthott` only on item/spell/quest/npc/object `<a>` links | **0** violations | **0** violations |
| `/embed/tooltips.js` loaded once on full page | script tag count = **1** | **1** |
| JS-off plain HTTP GET returns complete answer text in SSR | contains `Cast time: 1.5 sec (1500 ms)` (`true`) | contains `Classes (client mask): Mage` (`true`) |

## 4. Verdict summary

- `check-sha.sh 03029ea5…`: **MATCH at OPEN and MATCH at CLOSE** (`RC=0`).
- Served DB `oracle_v2_b1_prod_02a730c3`, live `reprohash = 02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359`, manifest `matches_served: true` / `mismatched: []` on loopback & public, release `v2026.12.6` consistent with `/data-releases` (descriptor build commit `828c1047…` not conflated with running code `03029ea5…`).
- Wave 3 JSON `main` projection fix (PR #326) and item `allowable_class` labels (PR #323) verified value-accurate against SQL and independent bit math on loopback AND public. R55 hardcoded-number trap refuted (Pyroblast `6000 ms`, Chaos Bolt `2500 ms`, Blade Flurry cooldown `120000 ms`, Frostbolt Rank 2 `1800 ms` all exact per-spell SQL values).
- Density: **`ok: true`, `breaches: []`, exit 0 on all 13 rows** — 0 carry-overs.
- OpenAPI `AskResult`: **102/102 valid** (51 distinct queries × 2 hosts).
- Shipped verify scripts: `verify_ask_json_main.sh` **19/0**, `verify_ask_excellence_w1.sh` **16/0**.
- **Verdict: GREEN, `confirmed_reds = 0`, `issues_filed = 0`.**

## 5. Coverage notes (non-blocking phrasing observations — NO issues filed per card)

1. **`What is spell <id>'s cast time?` possessive-ID phrasing falls through to `spell.fact` rather than `spell.attr`:**
   - `What is spell 13877's cast time?` -> `status: answered`, `intent: spell.fact`, `main` = `Blade Flurry — Increases your melee attack speed by $s1%…` (description, not the held `0` ms cast time).
   - `What is spell 205's cast time?` -> `status: answered`, `intent: spell.fact` (Frostbolt description, not `1800 ms`), whereas `What is the cast time of Frostbolt rank 2?` and `What is the cast time of spell …` without possessive-`'s` (`What is the cast time of Frostbolt?`, `What is spell <id>'s…` vs natural name phrasing) — natural `<name>` phrasings route cleanly to `spell.attr`. Values returned by `spell.fact` are still real held fields (no fabricated number, honest `partial` on spell 1 with empty text: `partial` / `spell.fact` / `Word of Recall (OLD) — subtext, description, aura_description present but empty in this build`).
   - Likewise `How long does spell 100 last?` routed to `spell.fact` `answered` description (`Charge — Rank 1, Charge an enemy…`), not `spell.attr` duration — it never invented a duration. By contrast `How long does Charge last?` / `What is the duration of Charge?` returned honest `partial` with `reason: spell_duration_not_held`. If a future wave wants spell-ID possessive phrasings to claim `spell.attr`, that's a small router-coverage polish item; none of these outputs make a false claim.
2. **`/items/7508` pre-existing model attribution `tiny-text` warning** (detailed in §3.1): pre-existing `11px` `FileDataID …` caption on unchanged markup (also on `/items/19019`), already within the open `ui-polish` #253 class of non-blocking 11px/line-length carry-overs. Not a Wave 3 regression.
