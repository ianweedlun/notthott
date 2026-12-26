QA ROUND 72 — Wave 2 Ask + #319 tiny-text closure + Batch-1 cookbook DB v2026.12.6 closure QA
deployed_sha   828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b
target_sha     828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b
manifest_code  828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH

# QA-UX-ROUND-72 — closure QA on `828c1047…` Wave 2 Ask + #319 fix + Batch-1 DB `v2026.12.6`

**Date:** 2026-12-26 (read-only closure QA on `notthott.bot`, product `wowf` **WoW: Forever**, build `1.60.1.71619`, `enUS`).
**Overall verdict: GREEN — 0 confirmed non-advisory REDs across §1–§4. GitHub issues filed: 0.** Issue #319 is verified closed on the deployed build (GitHub state `CLOSED`, label `ui-polish` only, and live fix confirmed).
Two non-blocking advisory carry-overs are recorded prominently below per the card's explicit adjudication: the 2 `/ask` density word-count rows (**172** on Worn Shortsword vs gate 158; **197** on Uldaman vs gate 164) and 1 pre-existing-class Impeccable `line-length` warning on `/ask?q=Show+me+quests+in+Westfall` at 1440px (YELLOW; 0 non-advisory findings on all four #319 views).

- **Deploy-SHA gate (`check-sha.sh 828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b`, always explicit 64-hex):**
  - OPEN (`2026-12-26`): verbatim block above; `verdict MATCH`.
  - CLOSE (end of run): identical block (`deployed_sha`, `target_sha`, `manifest_code` all `828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b`, `site_build 1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)`, `verdict MATCH`).
  - `/home/ian/notthott-serve/deploy.commit` = `828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b` at open and close; `/home/ian/notthott-serve/deploy` git HEAD = same SHA; `deploy.commit` process env `NOTTHOTT_CODE_SHA` = same SHA.
- **Build / export / hotfix provenance (`/api/v1/manifest`):** `build.version` = `1.60.1.71619`, `build.build_key` = `2544a6cbf19971cf97258bcc87b3285c`, `build.locale` = `enUS`, `build.source` = `statement-model`; `export.statement_count` = **863,001** (`exported_at` is not exposed — `exported_at: null` on API record payloads); `hotfix.status` = `not_recorded` (`dbcache_sha256` = `null`, `entries_total` = 0). `notthott.weedlun.me` HTTP 200 inside `check-sha.sh`.
- **Read-only discipline honored:** every `psql` call used `PGOPTIONS='-c default_transaction_read_only=on'` and `SET default_transaction_read_only=on;`; HTTP `GET` only (browser UA `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36` on `https://notthott.bot`, 0.35s spacing — **0 HTTP 429 rate-limit responses**, all sampled loopback & public statuses 200); `sqlite3 -readonly` on client DB; `notthott-go reprohash` read-only; headless Chromium only for Playwright and Impeccable. **0 git edits/commits/PRs/DB writes/service restarts/`deploy.sh`/merges.** Pre-existing checkout dirt (`/home/ian/notthott-serve/deploy` untracked `_qa44-backup/`; `/home/ian/projects/notthott` `M DECISIONS-LOG.md`, untracked `.local/`, `wt-parent/`) unchanged at close. QA files were created only in the kanban card workspace and `/tmp/imp-tmp`. Report written once to this path outside git.
- **Skills loaded:** `notthott` (+ `references/qa-harness-pitfalls.md`, `references/live-probing.md`), archived `notthott-qa` (`/home/ian/.hermes/profiles/dwight/skills/.archive/notthott-qa/SKILL.md`), read repo `AGENTS.md`. Impeccable detector version **4.13.20**.

## 0. Served DB, reprohash, release index, descriptor & rollback — PASS (all exact)

| Fact | Expected | Measured | Result |
|---|---|---|---|
| Running process `cmdline` `--dsn` (PID 2684876 via `systemctl --user show notthott-go.service -p MainPID --value`, `/proc/<pid>/cmdline`) | `oracle_v2_b1_prod_02a730c3` | `... serve --addr 0.0.0.0:8123 --dsn dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql ...` | PASS |
| Running process `environ` (`/proc/<pid>/environ`) | `NOTTHOTT_RELEASE_INDEX=/home/ian/notthott-data/release-index-2026-12-26-b1.json` | exact string present (plus `NOTTHOTT_CODE_SHA=828c1047…`) | PASS |
| DB counts on `oracle_v2_b1_prod_02a730c3` | statements 863,001; entities 171,833; qualifiers 5,681 | **863,001 / 171,833 / 5,681** | PASS |
| `canon-reprohash` | `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` | exact match (also unchanged at close) | PASS |
| Live `/home/ian/notthott-serve/go-bin/notthott-go reprohash --dsn "<served dsn>"` | `02a730c3…` | `reprohash` = **`02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359`**, statements 863001, qualifiers 5681, entities 171833 | PASS |
| Manifest `release` block (loopback & public) | `id == "v2026.12.6"`, `matches_served == true`, `mismatched == []` | `{"id": "v2026.12.6", "created_at": "2026-12-26T20:02:56Z", "matches_served": true, "mismatched": [], "policy": "live_vs_era", "diff_available": false}` on both | PASS |
| Manifest `code.sha` (loopback & public) | `828c1047…` | `828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b` on both | PASS |
| Index `v2026.12.6` oracle layer `rules_version` / `repin_trigger` / `created_at` | `1.5.1` / `"layer-reimport"` / strictly after `2026-12-26T18:30:01Z` (`v2026.12.5`) | `rules_version: "1.5.1"` on oracle layer; `repin_trigger: "layer-reimport"`; `created_at: "2026-12-26T20:02:56Z"` > `18:30:01Z` | PASS |
| Oracle layer `sha256` vs real `sha256sum /home/ian/notthott-data/oracle-b1-pg-2026-12-26.json` | equal | index `31655d833d6af19b16d177bb7e3759a210475917a43e19dcc1d2c273fc071510` == computed `31655d833d6af19b16d177bb7e3759a210475917a43e19dcc1d2c273fc071510` | PASS |
| Descriptor `oracle-b1-pg-2026-12-26.json` | `dsn_dbname`, `reprohash`, `code_commit` | `dsn_dbname = "oracle_v2_b1_prod_02a730c3"`, `reprohash = "02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359"`, `code_commit = "828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b"` (also `rules_version: "1.5.1"`, `target_build: "1.60.1.71619"`) | PASS — no provenance RED |
| Rollback DB `statements` `count(*)` (read-only) | `oracle_v2_v151_84888808` = 713,724; `oracle_v2_v15_afcce807` = 713,601; `oracle_v2_2b1030a5` = 713,466 | **713,724 / 713,601 / 713,466** | PASS |
| Lexically last systemd drop-in | `zzzzzzzz-oracle-b1-promotion.conf` | sorted drop-ins end with `zzzzzzzz-oracle-b1-promotion.conf`; `systemctl --user cat` confirms its `ExecStart` is last applied with `--dsn dbname=oracle_v2_b1_prod_02a730c3…` | PASS |

## 1. #319 closure on deployed `828c1047…` — PASS (`impeccable_319_nonadvisory = 0`)

Four target URLs (card's exact paths without trailing `?` in query string):
1. `/ask?q=What+level+is+Westfall`
2. `/ask?q=What+are+the+rewards+for+quest+8906`
3. `/ask?q=How+much+gold+does+An+Earnest+Proposition+cost`
4. `/ask?q=What+quests+does+Marshal+McBride+give`

- **`<p class="text-[11px]` absence:** count = **0** in raw served HTML on loopback AND public for all 4 URLs, and count = **0** in rendered Chromium HTML (`page.content()`) and **0** matching `p.text-\[11px\]` elements in live DOM on both 1440×900 and 390×844. (Non-`<p>` elements such as `<th>`/`<summary>` still legitimately carry Tailwind `text-[11px]`; the #319 selector `<p class="text-[11px]` is gone.)
- **Impeccable `4.13.20`** (`TMPDIR=/tmp/imp-tmp ~/.hermes/skills/creative/impeccable/scripts/impeccable detect "<http://127.0.0.1:8123 URL>" --json --viewport …`):

| URL | 1440×900 non-advisory | 1440×900 advisory | 390×844 non-advisory | 390×844 advisory |
|---|---:|---:|---:|---:|
| `/ask?q=What+level+is+Westfall` | **0** (exit 0) | 0 | **0** (exit 0) | 1 `straggler` (`p.disclaimer.leading-relaxed`) |
| `/ask?q=What+are+the+rewards+for+quest+8906` | **0** (exit 0) | 0 | **0** (exit 0) | 1 `straggler` (`p.disclaimer.leading-relaxed`) |
| `/ask?q=How+much+gold+does+An+Earnest+Proposition+cost` | **0** (exit 0) | 0 | **0** (exit 0) | 1 `straggler` (`p.disclaimer.leading-relaxed`) |
| `/ask?q=What+quests+does+Marshal+McBride+give` | **0** (exit 0) | 0 | **0** (exit 0) | 2 `straggler` (footer/disclaimer paragraphs) |

  - Total non-advisory `tiny-text` = **0**; total non-advisory of any rule = **0** (PASS criterion met). Total advisory `straggler` notices at 390px = **5** (all severity `advisory`, pre-existing footer/source/disclaimer copy — non-blocking, no ticket).
  - GitHub issue **#319** state: `CLOSED`, labels `["ui-polish"]` only (verified via `gh issue view 319`).

## 2. Wave 2 Ask live verification — PASS (loopback AND public; SQL/API oracles)

All sampled prompts returned HTTP 200 for both `/api/v1/ask?q=` and HTML `/ask?q=` on `http://127.0.0.1:8123` and `https://notthott.bot`. JSON payloads were **byte-value identical between loopback and public for all 52 distinct sampled queries**. HTML link checks (parser-extracted `<a href data-notthott>`) and `data-notthott` kind checks passed on both hosts (`data-notthott` only on `<a>` tags with `item|spell|quest|npc|object` kinds; no `[[Name]]` double-bracketed rendering).

### 2.1 Quest rewards & money sign parity (SQL oracles on served `oracle_v2_b1_prod_02a730c3`)

- **Quest 5 (`What rewards does quest 5 give?`, `What do I get from Jitters' Growling Gut?`)** — `intent: "quest.rewards"`, `status: "answered"`, `trace` contains `"quest · 5"`.
  - SQL `v_field_provenance` (`kind='quest' AND entity_id='5'`): `reputation_rewards` (`layer = world:questie`) = `[{"amount":6.25,"faction":47},{"amount":6.25,"faction":54},{"amount":6.25,"faction":69},{"amount":25,"faction":72},{"amount":6.25,"faction":469}]`; `money` winner rows = **0**; `item_rewards` winner rows = **0**.
  - Live `view.rows` reputation rows exactly match all 5 `(faction_id, amount, faction_name)` tuples in order, verified against SQL `kind='faction' AND property='name'`: `(47, 6.25, "Ironforge")`, `(54, 6.25, "Gnomeregan Exiles")`, `(69, 6.25, "Darnassus")`, `(72, 25, "Stormwind")`, `(469, 6.25, "Alliance")`.
  - HTML `/ask` pages have **0 `/items/` reward links**, `[Jitters' Growling Gut]` linked to `/quests/5` (`data-notthott="quest:5"`), and honest `body`: `"0 fixed item reward(s), 0 choice item reward(s), 5 reputation reward entr(y/ies). No item rewards are recorded for this quest in the held layers (absent, not guessed); … No money reward or turn-in cost is recorded in held layers either."` Neither page contains `Hunter Quest Boss`. `main` summarizes the first faction (`Rewards for Jitters' Growling Gut: reputation: +6.25 Ironforge`) with all 5 rows in `view.rows`/HTML table.
- **Quest 8906 (`What rewards do I get from quest 8906?`)** — `quest.rewards` `answered`; SQL `item_rewards` = `[{"id":22011,"kind":"item","count":null}]` and `money` = `-200000` (`world:eglink`). Live HTML & JSON contain `[Beastmaster's Bindings]` `/items/22011` `data-notthott="item:22011"` and exact **`Turn-in cost: 20 gold (200,000 copper)`** (also present on `/quests/8906` HTML, and `/api/v1/quests/8906` `fields.money == -200000`, `fields.quest_rewards.money_copper == -200000` on loopback & public).
- **Quest 12 (`What do I get for completing quest 12?`)** — SQL `money` = `500`; live `quest.rewards` `main` = `Rewards for The People's Militia: Money reward: 5 silver` — positive money rendered as `Money reward: …`, never `Turn-in cost`.
- **`quest.money` prompts** — `Cost of quest 8906`, `How much does An Earnest Proposition cost?`, `How much gold do I need for quest 8906?`, `What does turn-in for 8906 cost?` all returned `intent: "quest.money"`, `status: "answered"`, `main` = exact **`Turn-in cost: 20 gold (200,000 copper)`** on both hosts. SQL multi-ID check for title `"An Earnest Proposition"`: **34** quest entities carry that title and **all 34** have winning `money = -200000` (34/34 on `money` property).

### 2.2 Levels & cross-kind (SQL oracles)

- `Level range for The Barrens` -> `zone.level`, `main` = **`The Barrens: levels 10–33`**. SQL `kind='zone', entity_id='17', property='level_range'` winner on `oracle:zone_levels` has `min: 10, max: 33`, `rules_version: "1.5.1"`; `view.rows[0]` = `zone_id: 17`, `level_range: "10-33"`, `href: "/zones/17"`.
- `level range for Uldaman` -> `dungeon.level`, `main` = `Uldaman: level 41–51` (CSV-pinned control, `trace` has `dungeon · 70`).
- `What level are the Deadmines?` -> `dungeon.level`, `main` = `Deadmines: level 17–26` (17–26).
- `What level is Westfall?` -> `zone.level`, `main` = **`Westfall: levels 9–18`** (SQL zone 40 `min: 9, max: 18`, `rules_version: "1.5.1"`).
- `What level is Senir Whitebeard?` -> `npc.fact` `main` = `Level 8-12`, HTML contains `/npcs/1252` `data-notthott="npc:1252"` (`[Senir Whitebeard]`); SQL `npc 1252 level` = `[8, 12]`. No `No such dungeon`.
- `What level is Marshal McBride?` -> `npc.fact` `main` = `Level 20`, HTML `/npcs/197` `data-notthott="npc:197"`; SQL `npc 197 level` = `[20, 20]` (point). No `No such dungeon`.
- `Info on Marshal McBride` -> `npc.fact`, HTML link `[Marshal McBride]` to `/npcs/197` `data-notthott="npc:197"`, **zero `/items/` links** (never `Marshal McBride's Documents`).
- `Details about Westfall` -> `zone.level`, `main` = `Westfall: levels 9–18` (`body` includes `9-18`), HTML contains `<a href="/zones/40" …>` **without** `data-notthott` and zero `/items/` or `Recipe:` links (never `Recipe: Westfall…`). Note: `/zones/40` is a plain link here so `data-notthott` is correctly omitted (zones are outside the 5 tooltip kinds).

### 2.3 Turn-in vs giver, area, chain, locate, spell disambiguation, frozen contracts

- `Where do I turn in Jitters' Growling Gut?` and `Who do I turn in quest 5 to?` -> `intent: "quest.turn_in"`, `status: "answered"`, `main` = `Turn in to Chef Grual (#272)`, HTML link `[Chef Grual]` `/npcs/272` `data-notthott="npc:272"` (not Jitters 288 as turn-in target). SQL `finishers` for quest 5 = `[{"id": 272, "kind": "npc"}]` (`givers` = `[{"id": 288, "kind": "npc"}]`).
- `Who gives quest 5?` -> `intent: "quest.fact"` (CSV-pinned), `main` = `Jitters' Growling Gut — Givers Jitters (npc #288)` — names Jitters, not raw `Givers npc #288` alone.
- `Show me quests in Westfall` and `Where are quests for Westfall?` -> `intent: "area"`, `status: "answered"`, `main` = exact **`35 quests in Westfall`**, `view.total_matching` = 35, `view.rows` length = **35** distinct quest IDs. SQL oracle: all **35/35** view row IDs resolve in `v_field_provenance` to `kind='quest', property='zone', value_json='40'` (Westfall) on `world:questie` (`zone_name` = Westfall) — **0 Stonetalon / non-Westfall quests**. (SQL note: total `zone=40` winners across all layers = 53 = 35 `world:questie` + 18 `world:polestar`-layer quests; the area view is explicitly pinned to `world:questie` in `view.provenance`, and its 35 rows match the `world:questie` subset exactly.) `view` body also honestly discloses duplicate zone 206 exclusion and gaps `giver_not_recorded (5)`, `side_not_recorded (35)`.
- `Chain for quest 12` and `Next quest after Jitters' Growling Gut?` -> `intent: "chain"`, `status: "answered"` (never `quest.fact` `quest_not_found`). Quest 12 chain includes nodes 12 (`The People's Militia`) and 13 with edge `12 -> 13`.
- `Where can I find Mankrik?` -> `intent: "map_locate"`, `status: "answered"` with real pin result: `main` = `Mankrik — 1 pin(s) on The Barrens (UiMap 1413)`, `view.kind: "map"`, row `id: 3432`, `kind: "npc"`, `x: 51.95, y: 31.58` (`world:questie`, precision `approx`) — never `item.fact` `item_not_found`.
- `Frostbolt` and `Show me "Frostbolt"` -> `intent: "spell.fact"`, `status: "ambiguous"`, `candidates[0].id == 116` (Rank 1 first; 47 candidates).
- `Frostbolt rank 2` and `Rank 2 Frostbolt` -> `spell.fact` `answered` on spell 205 (`trace` includes `spell · 205`, HTML `/spells/205` `data-notthott="spell:205"`), `main` = `Frostbolt — Rank 2, Power cost 35 Mana` (contains `Frostbolt`, **no `$`**, power cost text present; SQL spell 205 `power_cost` = `"35 Mana"`).
- `What is the mana cost of Frostbolt?` -> still CSV-pinned `spell.fact` `ambiguous` with **59** candidates and `candidates[0].id == 116`.
- Frozen contracts (documented card shorthand noted precisely — never RED):
  - `What does spell 2 do?`: on the live DB spell `2` does not exist (`v_field_provenance` **0** rows for `kind='spell', entity_id='2'`; `/api/v1/spells/2` returns **HTTP 404**). Live API on loopback & public returns `intent: "spell.fact"`, `status: "not_found"`, `reason: "spell_not_found"`, `main: "No match in build 1.60.1.71619"` — honest missing-record behavior, not an unresolved-placeholder failure. The card's `(unresolved: $d)` string comes from a fixture-only Go unit test (`apiv1_contract_test.go` injects `d.spells[2]`). **Live proof the `(unresolved: $d)` path works on the deployed build:** `What does spell 56 do?` returns `main` = `Stun — Stuns target for $d. (unresolved: $d), Stunned.` on both loopback and public (same as QA-UX-ROUND-71).
  - `prereqs for quest 135`: `intent: "quest.fact"` on both hosts (`main` = `The Defias Brotherhood — …`). `view` is `null` on this scalar `quest.fact` response: `AskResult` OpenAPI `view` is a typed envelope only for view-bearing intents and has **no `version` property** in `openapi.json` (`AskView` version schema is absent); the `1` in the card's `view.version: 1` shorthand is `SessionState{Version: 1}` passed to Go `Ask()` in `ask_wave2_live_test.go`. Listed under the card's explicit "Frozen items (never RED)" `quest.fact` fall-through.
  - `How do I get Sun Shades?` -> `intent: "item.fact"`, `status: "not_found"`, `reason: "item_not_found"` (frozen pin, PASS as expected).

### 2.4 OpenAPI `AskResult` validation

Validated with host `/usr/bin/python3` (`jsonschema` 4.19.2, schema from `/home/ian/notthott-serve/deploy/head/internal/surfaces/apiv1/openapi.json` component `AskResult`, `$ref` resolver bound to the full spec; nothing pip-installed, no `.py` files left in any repo):
**104/104 valid** across loopback + public JSON responses (**52 distinct queries × 2 hosts**, covering all sampled intents `quest.rewards`, `quest.money`, `zone.level`, `dungeon.level`, `npc.fact`, `quest.turn_in`, `quest.fact`, `area`, `chain`, `map_locate`, `spell.fact`, `item.fact`, `npc.quests_given`, `reputation`, `route_flight` and all statuses `answered`, `ambiguous`, `partial`, `not_found`). `N/N` = **104/104**.

## 3. Batch-1 new fields live + provenance + non-regression — PASS

### 3.1 Spell 116 fields vs client SQLite (`sqlite3 -readonly /home/ian/notthott-data/wowf-1.60.1.71619.sqlite`)

Query: `SpellMisc m` (`SpellID=116 AND DifficultyID=0`) joined `SpellCastTimes ct ON ct.ID=m.CastingTimeIndex`, `SpellRange r ON r.ID=m.RangeIndex`, `SpellDuration d ON d.ID=m.DurationIndex`, `SpellCooldowns cd ON cd.SpellID=m.SpellID AND cd.DifficultyID=m.DifficultyID` (1 `SpellCooldowns` row for spell 116 difficulty 0).

| Field | API `/api/v1/spells/116` `fields` | SQLite raw | API `provenance` `layer` / `source` | Match |
|---|---:|---:|---|---|
| `cast_time_ms` | **1500** | `ct.Base` = 1500 | `client` / `client:SpellCastTimes.Base` | PASS |
| `range_min_yards` | **0** | `r.RangeMin_0` = 0.0 | `client` / `client:SpellRange.RangeMin_0` | PASS |
| `range_max_yards` | **30** | `r.RangeMax_0` = 30.0 | `client` / `client:SpellRange.RangeMax_0` | PASS |
| `duration_ms` | **5000** | `d.Duration` = 5000 | `client` / `client:SpellDuration.Duration` | PASS |
| `cooldown_ms` | **0** | `cd.RecoveryTime` = 0 | `client` / `client:SpellCooldowns.RecoveryTime` | PASS |
| `gcd_ms` | **1500** | `cd.StartRecoveryTime` = 1500 | `client` / `client:SpellCooldowns.StartRecoveryTime` | PASS |

- `/spells/116` HTML renders `<tr … data-field="cast_time_ms">` with value `1500` and `<details class="prov-drawer …">` showing `client` summary and `layer: client`, `source: client:SpellCastTimes.Base`, `build: 1.60.1.71619` — provenance matches `v_field_provenance` (`layer = client`, `source = client:SpellCastTimes.Base`).
- `/api/v1/items/7508` `fields.allowable_class` = **128**; `/api/v1/items/22011` `fields.allowable_class` = **-1** (signed `-1`, NOT `4294967295`) — verified on loopback and SQL `v_field_provenance` (`client:ItemSparse.AllowableClass`).
- Served DB counts: `v_field_provenance` `allowable_class` = **25,305**, `cast_time_ms` = **33,062** — exact match.

### 3.2 Rules v1.5.1 non-regression — PASS

- `zone.level_range` winners: **734/734** carry `rules_version: "1.5.1"` (`layer = oracle:zone_levels`); `kind='zone_level'` rows are plain string `"min-max"` values (`value_json` has no `rules_version` key by schema) and API `/api/v1/zones/40` and `/api/v1/zones/17` return `level_range.rules_version == "1.5.1"` and top-level `level_range.rules_version == "1.5.1"` on both loopback and public.
- `/zones/40` HTML still renders `9-18` / hero `9–18`; `/api/v1/quests/8906` returns `fields.money == -200000` and `fields.quest_rewards.money_copper == -200000` on loopback and public (note exact JSON key locations: `money_copper` lives under `fields.quest_rewards`, alongside top-level-of-`fields` `money`; there is no top-level root `money_copper` key).
- `quest.prereq`: non-`world:polestar` winners = **0** (3,412 polestar winners); `:cN` conflict rows (`kind='quest' AND property='prereq' AND guid ~ ':c[0-9]+$'`) = **77**; empty-array (`value_json='[]'`) conflicts = **0**.
- `npc.subname` `:cN` conflict rows = **41**; NPC `15078` winner `subname` = `Fishing Extravaganza Prizes` in SQL (`world:eglink`) and `/api/v1/npcs/15078` `fields.subname`.
- `"0 Rage"` `power_cost` count: `statements` = **0**, `v_field_provenance` winners = **0**.

### 3.3 `/data-releases` honesty — PASS

- `/data-releases` returns **HTTP 200 on loopback AND public** and lists both `v2026.12.6` (`2026-12-26T20:02:56Z`, build `1.60.1.71619`, `wowf`, 5 layer pins) and historical `v2026.12.5` (`2026-12-26T18:30:01Z`).
- `/data-releases/v2026.12.6` (HTTP 200 on public) renders the release record verbatim: re-pin trigger `layer-reimport`, policy `live_vs_era`, `Pins vs served: 7 of 7 match` (consistent with manifest `matches_served: true, mismatched: []`), build `1.60.1.71619` / `2544a6cbf19971cf97258bcc87b3285c` / `enUS`, oracle artifact `oracle-b1-pg-2026-12-26.json` with `sha256` **`31655d83…`510** matching the real file hash and index pin, target build `1.60.1.71619`. Page explicitly explains layer `sha256` is the streaming file hash of the pinned artifact (does NOT conflate it with DB `reprohash` `02a730c3…`) and states where pins come from. `rules_version` is honestly `1.5.1` (no rules bump fabricated or required).

### 3.4 Record-route density spot-check (`measure_html` via official `density_budget.py`)

From `/home/ian/notthott-serve/deploy` (`toolkit/density-budget.json` at `828c1047…`):

| Route | Measured reading | Gate (`max_reading`) | Status |
|---|---:|---:|---|
| `/quests/5` | **348** | 487 | ok |
| `/items/19019` | **299** | 440 | ok |
| `/items/733` | **243** | 397 | ok |
| `/vendors/66` | **264** | 665 | ok |
| `/trainers/542` | **160** | 219 | ok |

## 4. Chromium, Impeccable & density accounting on new Wave 2 surfaces — PASS (0 confirmed REDs; 2 advisory carry-overs)

### 4.1 Headless Chromium (Playwright) at 1440×900 and 390×844

All 6 viewport×URL combinations measured on `http://127.0.0.1:8123` (using real Playwright `locator.hover()` after `scrollIntoViewIfNeeded` on the first visible `main a[data-notthott]`):

| URL | Viewport | `scrollWidth <= innerWidth` | Tooltip appears ≤2s | Tooltip right ≤ viewport | Escape hides | Headings (`h1` count, no level skip) | JS `pageerror` | No `[[` in main / `data-notthott` kinds valid |
|---|---|---|---|---|---|---|---|---|
| `/ask?q=Frostbolt` | 1440×900 | 1440 ≤ 1440 | 137 ms | right 634 ≤ 1440 | yes | 1 `h1`, levels `1,2` | 0 | PASS (`data-notthott` links: 47) |
| `/ask?q=Show+me+quests+in+Westfall` | 1440×900 | 1440 ≤ 1440 | 307 ms | right 564.23 ≤ 1440 | yes | 1 `h1`, levels `1` | 0 | PASS (`data-notthott` links: 65) |
| `/ask?q=What+are+the+rewards+for+quest+8906%3F` | 1440×900 | 1440 ≤ 1440 | 305 ms | right 613 ≤ 1440 | yes | 1 `h1`, levels `1,2` | 0 | PASS (`data-notthott` links: 2) |
| `/ask?q=Frostbolt` | 390×844 | 390 ≤ 390 | 143 ms | right 378 ≤ 390 | yes | 1 `h1`, levels `1,2` | 0 | PASS |
| `/ask?q=Show+me+quests+in+Westfall` | 390×844 | 390 ≤ 390 | 301 ms | right 308.23 ≤ 390 | yes | 1 `h1`, levels `1` | 0 | PASS |
| `/ask?q=What+are+the+rewards+for+quest+8906%3F` | 390×844 | 390 ≤ 390 | 305 ms | right 357 ≤ 390 | yes | 1 `h1`, levels `1,2` | 0 | PASS |

(Tooltips queried by `.notthott-tip` / `role="tooltip"`; hovered `data-notthott` keys: `spell:116`, `quest:184`, `quest:8906`. An initial manual `page.mouse.move` on Westfall 390px missed the anchor center — harness coordinate artifact, verified clean via `elementFromPoint` + `loc.hover()` and re-run uniformly across all 6.)

### 4.2 Impeccable on the 3 §4 URLs (detector 4.13.20)

| URL | 1440×900 | 390×844 |
|---|---|---|
| `/ask?q=Frostbolt` | **0 findings** | **0 non-advisory** (1 advisory `straggler` on footer disclaimer) |
| `/ask?q=Show+me+quests+in+Westfall` | **1 non-advisory warning:** `line-length` on `div.text-sm.text-base-content\/80` — snippet `~136 chars on 2 of 3 rendered lines (aim for <80)` (exit code 2) | **0 non-advisory** (2 advisory `straggler`: `p.area-gaps` `"(35)."` and footer `p.disclaimer`) |
| `/ask?q=What+are+the+rewards+for+quest+8906%3F` | **0 findings** | **0 non-advisory** (1 advisory `straggler`) |

**Triage of the 1 `line-length` warning — YELLOW (pre-existing container class, NOT a confirmed RED, no GitHub issue filed):**
- The flagged node is the area answer's prose summary paragraph (`div.text-sm.text-base-content/80`) rendering `"35 quest(s) matched in Westfall. First: Furlbrow's Deed; … Resolved exact zone name to zone 40 … Gaps: …"`. Players scan the `35 quests in Westfall` headline and the linked quest rows; the summary sentence is secondary context.
- **Control proof it is pre-existing class drift, not a Wave 2 regression:** untouched pre-Wave-2 area query `/ask?q=Quests+in+Duskwood` fires the exact same finding on the exact same selector (`div.text-sm.text-base-content\/80`, `~133 chars on 2 of 2 rendered lines`, `warning` at 1440×900).
- **Precedent:** QA-UX-ROUND-43 (`Y1a`), QA-UX-ROUND-44 (`Y1`) and QA-UX-ROUND-48 explicitly triaged Ask full-width body `line-length` warnings as **YELLOW — same pre-existing class** routed to the ask-surface max-width backlog rather than blocking closure QA. Card §4 requires reporting non-advisory findings (done above), and this is not a #319 tiny-text regression nor a correctness/provenance defect.

### 4.3 Official density CLI & non-blocking advisory carry-overs (prominent record)

Ran `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:8123 --json` from `/home/ian/notthott-serve/deploy` (`828c1047…`). Result: **13 rows total, 11 `status: "ok"`, and exactly 2 `status: "BREACH"` rows — both on the expected `/ask` URLs only** (`breaches` array length 2, both `field: "reading"`, `delta` +14 and +33). No record or other route breaches.

**Non-blocking density advisory carry-overs (2 routes, orchestrator-adjudicated for this round; remediation queued in Wave 3 `/ask` card-copy trim):**
1. `/ask?q=what+is+the+item+level+of+Worn+Shortsword%3F` — measured reading = **172** (gate **158**, **+14**) — well below the >215 RED material-worsening threshold.
2. `/ask?q=what+level+should+I+be+for+Uldaman%3F` — measured reading = **197** (gate **164**, **+33**) — well below the >220 RED material-worsening threshold.

Per the card's explicit adjudication these 2 minor UX-copy word-count breaches are recorded as **non-blocking density advisory carry-overs** and are NOT marked overall RED (`density_nonblocking_routes` = 2). All other 11 density budget rows pass.

## Transitional Ask notes (fixed in Wave 3 in flight) — NOT counted as QA-72 REDs

The exact 5 Wave 2 spell-attribute prompts (from `scripts/verify_ask_wave2.sh`) return `intent: "spell.fact"`, `status: "partial"`, `main: "Frostbolt — Rank 1"`, `body: "Frostbolt — spell 116."` on both loopback and public. Their values are NOW present in PostgreSQL and `/api/v1/spells/116` (`cast_time_ms=1500`, `range_min_yards=0`, `range_max_yards=30`, `duration_ms=5000`, `cooldown_ms=0`, `gcd_ms=1500`), and Wave 3 is wiring Ask to answer from them. None emit fabricated numbers or false provenance source claims — Ask honestly says the attribute is not held in its held-layer lookup rather than guessing.

| Prompt | `status` | `reason` | `main` | `body` |
|---|---|---|---|---|
| `What is Frostbolt's cast time?` | `partial` | `spell_cast_time_not_held` | `Frostbolt — Rank 1` | `Frostbolt — spell 116.` |
| `What is the cast time of Frostbolt?` | `partial` | `spell_cast_time_not_held` | `Frostbolt — Rank 1` | `Frostbolt — spell 116.` |
| `What is the range of Frostbolt?` | `partial` | `spell_range_not_held` | `Frostbolt — Rank 1` | `Frostbolt — spell 116.` |
| `What is the cooldown of Frostbolt?` | `partial` | `spell_cooldown_not_held` | `Frostbolt — Rank 1` | `Frostbolt — spell 116.` |
| `How long does Frostbolt last?` | `partial` | `spell_duration_not_held` | `Frostbolt — Rank 1` | `Frostbolt — spell 116.` |

## Coverage notes for future waves (non-gating, unpinned — 0 issues filed)

- Frozen / never-RED items confirmed on this build: spell 2 fixture-vs-live note (`spell 56` proves live `(unresolved: $d)`); `prereqs for quest 135` `quest.fact` scalar fall-through (`view: null`); `How do I get Sun Shades?` `item.fact` `not_found`.
- Unpinned phrasings observed on both hosts (non-gating, listed for Wave 3+ routing backlog):
  - `How many levels is Westfall?` -> currently `item.fact` `not_found` (`item_not_found`), whereas `What level is Westfall?` answers `zone.level`.
  - `What mobs are in Westfall?` -> currently `item.fact` `not_found` (`item_not_found`).
  - `What is the GCD of Frostbolt?` -> currently `item.fact` `ambiguous` (11 item candidates) rather than `spell.fact` gcd attribute; Wave 3 spell-attribute work may wish to claim GCD/global cooldown phrasings alongside the 5 prompts above.
- Advisory Impeccable `straggler` counts at 390px (recorded, non-blocking): 5 across the 4 #319 pages (1, 1, 1, 2) and 4 across the 3 §4 Wave 2 pages (1, 2, 1); 0 `straggler` findings at 1440px on those 7 pages.

## Close re-verification

- Close `bash /home/ian/notthott-serve/check-sha.sh 828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b` printed `verdict MATCH` with identical `deployed_sha` / `target_sha` / `manifest_code` / `site_build` block as at open.
- `deploy.commit` = `828c10474d4dcd32ec97d60df4292d7eb172f9a21afa091546efc2702cd4a17b`; `canon-reprohash` = `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359`; served DB `oracle_v2_b1_prod_02a730c3`; release `v2026.12.6` with `matches_served: true` on loopback and public.
