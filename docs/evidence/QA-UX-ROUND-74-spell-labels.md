# QA-UX-ROUND-74 — Focused closure QA on final deployed spell-label SHA (`7b400bc3`) + Wave 3 batch non-regression

- **Date / closed (UTC):** 2026-12-26 (report finalized 2026-12-26T21:19Z)
- **Product / build / locale:** WoW: Forever (`wowf`), client build `1.60.1.71619`, `enUS`, site build key `2544a6cbf19971cf97258bcc87b3285c`
- **Target code SHA:** `7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84` (PR #327 spell base-fact labels squash merge on `03029ea5`)
- **Deployed SHA (`deploy.commit`, loopback & public manifest `code.sha`):** `7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84`
- **Export / release stamp:** manifest `release.id = "v2026.12.6"`, `release.created_at = "2026-12-26T20:02:56Z"`, `matches_served = true`, `mismatched = []` on BOTH loopback `http://127.0.0.1:8123` and public `https://notthott.bot`
- **Served DB:** `oracle_v2_b1_prod_02a730c3` (confirmed via `ps` PID 2849049 `notthott-go serve ... --dsn dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql`)
- **Verdict:** **GREEN** — **0 confirmed REDs**. `check-sha.sh` = `MATCH` at OPEN and CLOSE. All product requirements verified; one card-body expectation discrepancy (`What does spell 2 do?`) is proven non-defect (documented below with repo-verified control).
- **Scope / safety compliance:** Read-only QA. No git edits/commits/PRs, no DB writes (all SQL with `PGOPTIONS='-c default_transaction_read_only=on'`), no service restarts, no `deploy.sh`, HTTP `GET` only with browser UA `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36`. Extracted exact commit via `git archive 7b400bc3...` into `mktemp -d` (`.../scratch/qa74-n4GbDS`) and removed it after the run. No files created in any repo checkout. No GitHub issues filed.

## 1. Deploy-SHA gate header blocks (`check-sha.sh`)

OPEN (`bash /home/ian/notthott-serve/check-sha.sh 7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84`):
```text
deployed_sha   7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84
target_sha     7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84
manifest_code  7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

CLOSE (identical command, after all probes):
```text
deployed_sha   7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84
target_sha     7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84
manifest_code  7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

## 2. DB / release pin facts (independently verified)

| Check | Expected | Measured | Pass |
|---|---|---|---|
| `statements` on `oracle_v2_b1_prod_02a730c3` | 863,001 | 863,001 | PASS |
| `entities` | 171,833 | 171,833 | PASS |
| `qualifiers` | 5,681 | 5,681 | PASS |
| Live `notthott-go reprohash --dsn "<served dsn>"` | `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` | `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` | PASS |
| `/home/ian/notthott-serve/canon-reprohash` pin | same | `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` | PASS |
| Rollback DB `oracle_v2_v151_84888808` statements | 713,724 | 713,724 | PASS |
| Manifest `release.id` / `matches_served` / `mismatched` (loopback + public) | `v2026.12.6` / `true` / `[]` | `v2026.12.6` / `true` / `[]` | PASS |

## 3. Spell labels on `/spells/116` and `/spells/205`

Method: fetched loopback AND public HTML (HTTP 200 both), parsed `<tr data-field="...">` rows outside `<details>` with Python `html.parser` (cell 1 = value `<td>`, cell 2 = inline provenance `<td>`), cross-checked against SQL `v_field_provenance` for `kind='spell'`. Loopback and public rows were identical.

| `data-field` | SQL value (116 / 205) | Label `<th>` (116 / 205) | Primary value `<td>` (116 / 205) | SQL cross-check & assertions | Result |
|---|---|---|---|---|---|
| `cast_time_ms` | `1500` / `1800` | `Cast time` / `Cast time` | `1.5 sec (1500 ms)` / `1.8 sec (1800 ms)` | Exact match; no snake_case `cast_time_ms` `<th>` | PASS |
| `cooldown_ms` | `0` / `0` | `Cooldown` / `Cooldown` | `No cooldown` / `No cooldown` | SQL 0 -> `No cooldown`; label `Cooldown` | PASS |
| `duration_ms` | `5000` / `6000` | `Duration` / `Duration` | `5 sec (5000 ms)` / `6 sec (6000 ms)` | Exact match | PASS |
| `gcd_ms` | `1500` / `1500` | `Global cooldown` / `Global cooldown` | `1.5 sec (1500 ms)` / `1.5 sec (1500 ms)` | Exact match | PASS |
| `range_min_yards` | `0` / `0` | `Min range` / `Min range` | `0 yd` / `0 yd` | Shows `0 yd`; NO `empty — present, no text` on row | PASS |
| `range_max_yards` | `30` / `30` | `Max range` / `Max range` | `30 yd` / `30 yd` | Exact match | PASS |

Each row's provenance cell honestly reports `layer: client`, `source: client:Spell...`, `build: 1.60.1.71619`, and `raw: <ms>` (e.g. `raw: 1500`, `raw: 0`). Provenance `<details>` on `/spells/116` still names `client:SpellCastTimes.Base` and layer `client` (`prov_has_base = true`, `prov_has_client_layer = true`).

### API raw numeric & provenance unchanged
- Loopback `/api/v1/spells/116`: `fields.cast_time_ms = 1500` (`int`, `isinstance(v,(int,float)) == True`), `cooldown_ms = 0` (`int`, True), `range_max_yards = 30` (`int`, True). Public `/api/v1/spells/116` also `1500`/`0`/`30` (`int`).
- Loopback `/api/v1/spells/205`: `fields.cast_time_ms = 1800` (`int`, True), `cooldown_ms = 0` (`int`).

### Random sample accuracy (SQL oracle)
Sampling SQL note: PostgreSQL rejects `SELECT DISTINCT entity_id ... ORDER BY (entity_id::bigint)` (`for SELECT DISTINCT, ORDER BY expressions must appear in select list`), so the identical deterministic set was obtained with `GROUP BY entity_id ORDER BY (entity_id::bigint) LIMIT ... OFFSET ...` (verified deterministic, ascending numeric id).

- Cast-time sample SQL (`property='cast_time_ms' ... LIMIT 5 OFFSET 1200`): IDs `3127, 3129, 3130, 3131, 3132`.
- Positive-cooldown sample SQL (`property='cooldown_ms' AND value_json::text::bigint > 0 ... LIMIT 2 OFFSET 7`): IDs `454, 603`.
- Fetched loopback `/spells/<id>` HTML (all HTTP 200) and cross-checked every cell against `v_field_provenance` for that `entity_id`/`property`:

| Spell ID | SQL `cast_time_ms` | `cast_time_ms` cell value `<td>` | SQL `cooldown_ms` | `cooldown_ms` cell value `<td>` | Verdict |
|---|---|---|---|---|---|
| 3127 | `0` | `0 sec (0 ms)` | (no row) | (row not rendered) | PASS |
| 3129 | `250` | `0.25 sec (250 ms)` | (no row) | (row not rendered) | PASS |
| 3130 | `0` | `0 sec (0 ms)` | `0` | `No cooldown` (SQL 0) | PASS |
| 3131 | `250` | `0.25 sec (250 ms)` | `0` | `No cooldown` (SQL 0) | PASS |
| 3132 | `1000` | `1 sec (1000 ms)` | `0` | `No cooldown` (SQL 0) | PASS |
| 454 | `0` | `0 sec (0 ms)` | `30000` | `30 sec (30000 ms)` (NOT `No cooldown`) | PASS |
| 603 | `0` | `0 sec (0 ms)` | `60000` | `60 sec (60000 ms)` (NOT `No cooldown`) | PASS |

Every `cast_time_ms` value (7/7) and every rendered `cooldown_ms` value match the SQL value formatted as `<sec> sec (<ms> ms)` (or `No cooldown` only when SQL `cooldown_ms = 0`). Both positive-cooldown spells correctly avoid `No cooldown`.

## 4. Wave 3 batch non-regression

### Official `verify_ask_json_main.sh` (extracted from exact SHA)
- Header verified before running: with `EXTERNAL_BASE` set, "NO preview server is started or stopped; HTTP GETs are issued against EXTERNAL_BASE only."
- Ran from extracted `mktemp` root (`scripts/` + `head/` layout intact; `head/internal/surfaces/apiv1/openapi.json` present):
  `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_ask_json_main.sh`
- **Exit code: `0`**; `SUMMARY pass_count=19 fail_count=0`; `PASS openapi_askresult_schema_all_sampled valid=18/18 bad=[]`. All 19 rows PASS (spell cast/range/cooldown/duration/gcd, Ley Orb classes, Black Mageweave Robe & item 22011/226885 masks, not_found 99999999, ambiguous 22011/226885, mana cost ambiguous, quest turn_in control).

### Public spot checks (`https://notthott.bot`)
| Probe | Measured | Expected | Pass |
|---|---|---|---|
| `GET /api/v1/ask?q=Which classes can use Ley Orb?` | `status=answered`, `main = "Ley Orb — Classes (client mask): Mage"` (HTTP 200) | `main` contains `Mage` | PASS |
| `GET /api/v1/ask?q=What is Frostbolt's cast time?` | `status=answered`, `main = "Frostbolt (Rank 1) — Cast time: 1.5 sec (1500 ms)"` | `main` contains `1.5 sec` | PASS |
| `GET /items/7508` | HTTP 200, contains `Mage` and `Allowed classes (client mask)` | `Mage` under `Allowed classes (client mask)` | PASS |
| `GET /items/22011` | HTTP 200, contains `Unrestricted (client mask)` and `Allowed classes (client mask)` | shows `Unrestricted (client mask)` | PASS |
| `GET /api/v1/ask?q=What does spell 2 do?` (loopback AND public) | `status = not_found`, `intent = spell.fact`, `main = "No match in build 1.60.1.71619"` | Card body expected `main` contains `(unresolved: $d)` | **Non-defect card-expectation discrepancy** (explained below) |

**Why `What does spell 2 do?` is NOT a product RED:**
1. SQL `v_field_provenance` on served DB `oracle_v2_b1_prod_02a730c3` has **0 rows** for `kind='spell' AND entity_id='2'`; `/spells/2` returns HTTP **404**. (Rollback DB `oracle_v2_v151_84888808` also has **0** rows for spell 2.) The honest answer for a non-existent spell id is `not_found` — inventing or matching a fuzzy name instead would violate provenance-first.
2. The deployed commit's own `scripts/verify_ask_wave3.sh` (lines 286–289) pins this exact live expectation with an explicit comment:
   ```python
   ("control_spell_2_dollar_main", "What does spell 2 do?",
    # Live base returns spell.fact not_found (verified identical on :8123);
    # hermetic $d / (unresolved: $d) contract stays pinned by apiv1 tests.
    lambda j: j["intent"] == "spell.fact" and j["status"] == "not_found"),
   ```
   Live result (`intent = spell.fact`, `status = not_found`) matches that binding control byte-for-byte. Hermetic test `head/internal/surfaces/apiv1/apiv1_contract_test.go:755` asserts `(unresolved: $d)` against a stub store containing spell 2, not live corpus.
3. Live `$d` unresolved-escape rendering is confirmed working on a real spell: `GET /api/v1/ask?q=What does spell 116 do?` (loopback and public) returns `main = "Frostbolt — Launches a bolt of frost ... for $d. (unresolved: $M2, $d, $m2, $s1), ... (unresolved: $w1)"`, which contains `(unresolved: $M2, $d, $m2, $s1)` and the literal `(unresolved: $d)` token pattern with `$d` in the list.

## 5. Density & Impeccable

### Density budget
- Official script from extracted SHA:
  `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:8123 --budget <tmp>/toolkit/density-budget.json --json`
- **Exit code `0`**, **`ok: true`**, **`breaches: []`** across all **13 rows**:
  - `/models/coverage` reading 324 / max 1500
  - `/zones/44` reading 571 / max 800, map_label_words 322 / max 600
  - `/quests/5` reading 348 / max 487
  - `/npcs/2671` reading 278 / max 295
  - `/items/19019` reading 304 / max 440
  - `/items/733` reading 248 / max 397
  - `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F` reading 137 / max 158
  - `/ask?q=what+level+should+I+be+for+Uldaman%3F` reading 162 / max 164
  - `/` reading 199 / max 235
  - `/vendors/66` reading 264 / max 665
  - `/trainers/542` reading 160 / max 219
  - `/diff` reading 242 / max 800
  - `/data-releases` reading 204 / max 800
- Direct `density_budget.measure_html(html)` module calls:
  - `/spells/116`: **`reading` = 262 words** (`< 800` PASS), `map_label_words` 0, `dom` 444, `hidden_in_closed_details` 182, `closed_details` 13.
  - `/spells/205`: **`reading` = 264 words** (`< 800` PASS), `map_label_words` 0, `dom` 446, `hidden_in_closed_details` 182, `closed_details` 13.

### Impeccable (`TMPDIR=/tmp/imp-tmp ~/.hermes/skills/creative/impeccable/scripts/impeccable detect https://notthott.bot/spells/116 --viewport <WxH> --json`)
| Viewport | Exit | Total findings | Non-advisory findings | Advisory findings (exact detail) |
|---|---|---|---|---|
| 1440×900 | 0 | 0 | **0** | 0 |
| 390×844 | 0 | 1 | **0** | 1 `straggler` (`severity: "advisory"`, `advisory: true`, `category: "quality"`), selector `p.disclaimer.leading-relaxed`, snippet `"countries." alone on the last of 5 lines (15% of the measure)` |

Matches the pre-existing, non-blocking 390px footer `straggler` advisory allowance. 0 non-advisory findings at both widths.

## 6. Triage & verdict

- **Confirmed REDs: 0.** (Pragmatism filter: the `What does spell 2 do?` mismatch against card text is harness/card-expectation drift already adjudicated in `scripts/verify_ask_wave3.sh` on this exact SHA, not a live defect; WHITE — no ticket filed.)
- Deploy SHA stayed pinned at `7b400bc372d4d83e872b6cc60a6cd96260ae233d9140caf2f8807a0644c90c84` at OPEN and CLOSE (`MATCH`, `matches_served: true`, DB reprohash `02a730c3...`). Density `ok: true`, Impeccable 0 non-advisory findings, all functional spell-label and API checks pass.
- **Verdict: GREEN.**
