QA ROUND 70 — Promoted ORACLE rules v1.5.1 DB + Wave 1 label closure QA (`npc.subname` EG winner/conflict ledger, `quest.prereq` Polestar winner/real-only conflicts, races/classes/npc-level labels, non-regression & release coherence)
deployed_sha   3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72
target_sha     3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72
manifest_code  3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH

# QA-UX-ROUND-70 — closure QA on promoted rules v1.5.1 (`3f5cdb3…` + reprohash `84888808…`) & Wave 1 labels on `notthott.bot`

**Overall verdict: GREEN — 0 confirmed REDs. No GitHub issues filed.** All card acceptance checks passed on exact deployed code `3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72` (PR #316, includes Wave 1 PR #315) and served PostgreSQL DB `oracle_v2_v151_84888808` across SQL, loopback `http://127.0.0.1:8123`, and public `https://notthott.bot` (browser User-Agent; all probed URLs HTTP 200). The consolidated assertion harness ran **75/75 checks PASS (0 failures)** at close. Two card-body phrasing shorthand items are documented precisely below with SQL proof so neither is mistaken for a product regression.

- **Read-only discipline honored:** SELECT-only SQL via `psql -X`, HTTP GET only (normal browser UA on `notthott.bot`, 0.35s spacing so 0 rate-limit 429s), `reprohash` CLI (read-only, 1.1s runtime), local headless Chromium only for the impeccable detector. **0 git edits, 0 commits, 0 DB writes, 0 service restarts, 0 `deploy.sh` runs.**
- **Git state untouched by QA:** pre-existing dirt in `/home/ian/projects/notthott` (`M DECISIONS-LOG.md` mtime `2026-12-25 23:28:04` — 14h before task open at `2026-12-26 13:27:54` — plus untracked `.local/`, `wt-parent/`) and `/home/ian/notthott-serve/deploy` (untracked `_qa44-backup/`, HEAD `3f5cdb3da2e3…`) was byte-for-byte identical at open and close. QA created files only in its card workspace and `/tmp/imp-tmp-r70` (removed after the detector run), plus this report.
- **Skill loading:** `skill_view('notthott-qa')` is archived (per skill note); loaded archived `/home/ian/.hermes/profiles/dwight/skills/.archive/notthott-qa/SKILL.md`, `skill_view('notthott')` + `references/qa-deploy-gate.md`, `references/live-probing.md`, `references/qa-harness-pitfalls.md`, `impeccable` (4.13.20), and read repo `AGENTS.md`. Always passed the explicit 64-hex SHA to `check-sha.sh`.
- **Export/build provenance:** `build.version` = `1.60.1.71619`, `build.build_key` = `2544a6cbf19971cf97258bcc87b3285c`, `build.locale` = `enUS`, `build.source` = `statement-model`; `hotfix.status` = `not_recorded` (`dbcache_sha256` = `null`); `export.statement_count` = `713724`; manifest `export.exported_at` is not exposed (`exported_at: null` on record API payloads). `release.id` = `v2026.12.5` (`release.created_at` = `2026-12-26T18:30:01Z`), `matches_served` = `true`, `mismatched` = `[]`. `notthott.weedlun.me` also returned HTTP 200 with the same `manifest_code` in `check-sha.sh`.
- **Origin ↔ public HTML parity:** public `notthott.bot` HTML differed from loopback origin HTML by **exactly +367 bytes per page**, solely Cloudflare's injected `static.cloudflareinsights.com/beacon.min.js` `<script>` tag. Stripping that, HTML bodies are byte-identical; JSON `/api/v1/*` payloads were byte-identical between loopback and public.

## 1. Deploy-SHA gate & served DB / reprohash / release-index coherence — PASS

Gate run at **OPEN and CLOSE** via `bash /home/ian/notthott-serve/check-sha.sh 3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72` — both printed verbatim:

```
deployed_sha   3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72
target_sha     3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72
manifest_code  3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

| Fact | Measured value | Evidence / result |
|---|---|---|
| `/home/ian/notthott-serve/deploy.commit` | `3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72` | exact match |
| Manifest `code.sha` loopback + public | `3f5cdb3da2e3d8b632c19d414aab52273b85813a5deecbc90489137cdf875f72` on both (`http://127.0.0.1:8123` & `https://notthott.bot`, HTTP 200) | exact match |
| Systemd drop-in `zzzzzzz-oracle-v151-promotion.conf` `ExecStart` `--dsn` | `dbname=oracle_v2_v151_84888808 user=notthott host=/var/run/postgresql` | match |
| `systemctl --user show notthott-go.service -p ExecStart` | `... serve --addr 0.0.0.0:8123 --dsn dbname=oracle_v2_v151_84888808 user=notthott host=/var/run/postgresql ...` (pid 2488471, started 2026-12-26 13:27:22 EST) | running process on target DB |
| Row counts (`oracle_v2_v151_84888808`) | `statements` = **713,724**, `qualifiers` = **5,681**, `entities` = **171,833** | exact match |
| `/home/ian/notthott-serve/canon-reprohash` | `84888808a69503dc2f8a27ec1e976bcdcd7a146b2c5d820338095d3f8179ff12` | exact match (`canon-reprohash.prev` = `afcce807…` for rollback) |
| Live `notthott-go reprohash --dsn "dbname=oracle_v2_v151_84888808 user=notthott host=/var/run/postgresql"` | `reprohash` = **`84888808a69503dc2f8a27ec1e976bcdcd7a146b2c5d820338095d3f8179ff12`**, statements 713724, qualifiers 5681, entities 171833 | exact match to pin |
| Manifest `release` block (loopback + public) | `id == "v2026.12.5"`, `matches_served == true`, `mismatched == []` | PASS on both |
| `release-index-2026-12-26-v151.json` release `v2026.12.5` oracle layer | `rules_version == "1.5.1"`, `retrieved_at == "2026-12-26T19:00:00Z"`, artifact `oracle-v151-pg-2026-12-26.json` | PASS |
| Oracle layer `sha256` vs real `sha256` of `/home/ian/notthott-data/oracle-v151-pg-2026-12-26.json` | index `81c98fbb2950229d2dc54b8ad57ca841a3a183cf81daf2e7fe407f63537c893e` == computed `81c98fbb2950229d2dc54b8ad57ca841a3a183cf81daf2e7fe407f63537c893e` | exact match |
| Prior DBs preserved for rollback | `oracle_v2_v15_afcce807` `count(*)` = **713,601**; `oracle_v2_2b1030a5` `count(*)` = **713,466** | exact match, untouched |

## 2. `npc.subname` EG winner + conflict ledger (rules 1.5.1) — PASS

View definition verified (`pg_get_viewdef`): `v_field_provenance` is `row_number() OVER (PARTITION BY kind, entity_id, property ORDER BY rank DESC, guid) = 1` with `statement_count = count(*) OVER (PARTITION BY kind, entity_id, property)`. Conflict statements in `statements` carry `:cN` guid suffixes (globally **5,681** `:cN` rows == **5,681** `qualifiers` rows, all with `qualifier = 'conflict_with_layer'` and 1:1 linkage).

- **Winners:** `SELECT entity_id, value_json, layer, statement_count FROM v_field_provenance WHERE kind='npc' AND property='subname' AND entity_id IN ('15078','251364','272633','264508')`:

| NPC | `v_field_provenance` winner (`value_json` / `layer` / `statement_count`) | API `fields.subname` (loopback & public) | API `provenance.subname.layer` | HTML `Subname` value cell (outside `<details>`) | Polestar loser in HTML drawer (`<details>`) & API `conflicts` |
|---|---|---|---|---|---|
| 15078 | `"Fishing Extravaganza Prizes"` / `world:eglink` / 2 | `Fishing Extravaganza Prizes` | `world:eglink` | `Fishing Extravaganza Prizes` | `Fishmaster Apprentice` (`layer=world:polestar`, `conflict with layer="world:eglink"`) |
| 251364 | `"Weapon Merchant"` / `world:eglink` / 2 | `Weapon Merchant` | `world:eglink` | `Weapon Merchant` | `Cloth & Leather Armor` (named check — present) |
| 272633 | `"Elder Farseer"` / `world:eglink` / 2 | `Elder Farseer` | `world:eglink` | `Elder Farseer` | `Earthen Ring` (named check — present) |
| 264508 | `"Messenger of the Wild King"` / `world:eglink` / 2 | `Messenger of the Wild King` | `world:eglink` | `Messenger of the Wild King` | `Blackthorne Pact` |

- **Conflict ledger SQL:** `npc.subname` conflict rows (`kind='npc' AND property='subname' AND guid ~ ':c[0-9]+$'`) = **41**; non-`:1` rows that are not `:cN` = **0**; orphan conflict rows lacking `conflict_with_layer` qualifier = **0**; conflict rows with wrong layer pairing (`layer <> 'world:polestar'` or `conflict_with_layer <> 'world:eglink'`) = **0**.
- **Zero empty-string winners:** `SELECT count(*) FROM v_field_provenance WHERE kind='npc' AND property='subname' AND btrim(value_json#>>'{}')=''` = **0**.

## 3. `quest.prereq` Polestar winner unchanged + real-only conflicts — PASS

- **Winner layer:** `v_field_provenance` (`kind='quest' AND property='prereq'`) layers = `world:polestar` **3,412** winners, **0** non-`world:polestar` winners. Base statements (`guid LIKE '%:1'`) = **3,412** rows, all `world:polestar` (**0** non-`world:polestar`).
- **Real-only conflicts:** `quest.prereq` `:cN` conflict rows = **77**; rows with `value_json = '[]'::jsonb` = **0**; conflict rows with orphan `conflict_with_layer` missing = **0**; malformed array elements (non-object, missing `quest`, or non-number `quest`) = **0**; elements with `quest <= 0` (0 or negative IDs) = **0**. Observed `quest` ID range across all 77 conflict arrays: min **18**, max **98,398**.
- **`/quests/5` conflict badge audit:**
  - SQL `v_field_provenance` for quest `5`, `property='prereq'` → `statement_count` = **1** (`value_json` `[{"mode": "all", "quest": 163, "breadcrumb": true}]` on `world:polestar`).
  - HTML `<tr data-field="prereq">`: `Prerequisites` value cell renders `[Raven Hill]` (`href="/quests/163"`) and carries **zero `conflict` badges / text** (both inside and outside `<details>`).
  - Sweep of all 15 `<tr data-field>` rows on `/quests/5`: the **only** row containing a `conflict (N)` badge is `data-field="reputation_rewards"` with **`conflict (2)`** — and its SQL `v_field_provenance.statement_count` is **2** (`world:questie` 5-faction entry vs polestar `[[72,25]]`). Every other field row has `statement_count = 1` and **0** conflict badges. **0** rows show conflict while `statement_count == 1`. Verified on both loopback and `notthott.bot`.

## 4. Wave 1 label polish live parity — PASS

Checked outside `<details>` provenance blocks (`value_cell` = first `<td>` text with `<details>…</details>` stripped) on both hosts:

- **`/quests/5` races & classes:**
  - HTML `Races` value cell = **`Human, Dwarf, Night Elf, Gnome`** (exact); `4294967373` appears **only** inside the provenance drawer `raw:` line (`0` occurrences in visible text).
  - No `Classes 0` row: the `data-field="classes"` row's value cell renders **`empty — present, no text`** (honest empty-state label, **not** raw `0`). *Note:* a `<tr data-field="classes">` row still exists with that explicit empty-state cell; the card's acceptance condition ("no `Classes 0` row") is met, and the house honest-empty-state convention is respected.
  - API `/api/v1/quests/5`: `fields.races_text == "Human, Dwarf, Night Elf, Gnome"`, raw `fields.races == "4294967373"` (unchanged), `fields.classes == 0`, and `classes_text` **omitted** (key absent, `.get()` → `None`).
- **Class-restricted quest:** card SQL `SELECT entity_id, value_json::text FROM v_field_provenance WHERE kind='quest' AND property='classes' AND (value_json#>>'{}') IN ('256','1024','1') LIMIT 3` returned `1470|256`, `1471|256`, `1472|256`. Checked `1470` and `1471`: HTML `Classes` value cell = **`Warlock`** == API `classes_text` (`"Warlock"`), raw API `classes` = **256** (unchanged) on both hosts.
- **`/npcs/1252` level:** HTML `Level` value cell = **`8-12`** (`[8, 12]` appears only in drawer `raw:`/`value=` lines, 0 occurrences in visible page text). API `fields.level_display == "8-12"` and raw `fields.level == [8, 12]`. PASS on both hosts.

## 5. Non-regression spot checks — PASS (with one card-body layer label note)

| Check | Measured result (loopback & public identical) | Verdict |
|---|---|---|
| `/quests/8906` turn-in cost | HTML contains exact **`Turn-in cost: 20 gold (200,000 copper)`** (`data-money-kind="cost"`) outside `<details>`; API `fields.quest_rewards.money_copper == -200000`, `money_text` exact, and top-level `fields.money == -200000` | PASS |
| `/zones/40` level band | API top-level `level_range.min == 9`, `max == 18`, `rules_version == "1.5.1"` (also `fields.level_range.rules_version == "1.5.1"`, method `anchor_forever`); HTML hero `Level 9–18` and field row `Level 9–18 · tier anchor · forever_reference_anchor · method anchor_forever` | PASS |
| `quest 8266` level | Value **`60`** preserved on SQL winner, API `fields.level == 60`, and HTML Level cell (`60`) — **but its winner layer is `world:eglink`, NOT `world:polestar`** (`guid quest:8266:level:1 layer=world:eglink value=60`, conflict `c1 world:questie value=39`). `min_level` (`10`) is the `world:polestar` statement on this quest. This is unchanged from `oracle_v2_v15_afcce807` and matches QA-UX-ROUND-69 §2 row 81 verbatim (`8266 | world:eglink | 60`). **Card-body shorthand (`on world:polestar`) is imprecise; product non-regression itself PASSES** (no regression filed). | PASS (value/layer unchanged) |
| `"0 Rage"` `power_cost` | `statements` count with `value_json = '"0 Rage"'::jsonb` = **0**; `v_field_provenance` winners = **0** | PASS |
| `quest.level` non-number conflicts | `:cN` conflict rows for `kind='quest' property='level'`: **32** total, **all** `jsonb_typeof = 'number'`, non-number = **0** | PASS |
| `zone` vs `zone_level` winners & endpoints | `kind='zone' property='level_range'` winners = **734**; `kind='zone_level' property='level_range'` winners = **734**; entity_id set difference = **0**; comparing parsed `"min-max"` string (`zone_level.value_json`) against `zone.value_json` `min`/`max` → **0 endpoint mismatches** | PASS |

### Method M density & house link-style spot check (observed vs baseline)

- **Method M (`toolkit/scripts/density_budget.py` `measure_html` from deployed worktree `3f5cdb3`, budget file from same deployed tree):**
  - `/quests/5`: reading words = **355** (`max_reading` budget **487**, baseline `now` **487** — **355 ≤ 487**, well under the 800 global cap), `map_label_words` = 0. Loopback and public identical.
  - Uncatalogued budget routes measured for reference (same on both hosts): `/npcs/1252` reading **233**, `/npcs/251364` reading **223**, `/quests/8906` reading **403** (all < 800); `/zones/40` reading **635**, `map_label_words` **318** (< 600 zone map-label cap; `/zones/40` is not a pinned row in `density-budget.json`, so no regression row claimed).
- **Link-style (`[Name]` house convention):** 10 sampled in-page record links across `/quests/5` and `/quests/8906` — `/zones/10` `[Duskwood]`, `/npcs/288` `[Jitters]`, `/npcs/272` `[Chef Grual]`, `/quests/163` `[Raven Hill]`, `/quests/93` `[Dusky Crab Cakes]`, `/quests/5` `[Jitters' Growling Gut]`, `/zones/1537` `[Ironforge]`, `/npcs/16013` `[Deliana]`, `/items/22011` `[Beastmaster's Bindings]`, `/items/21928` `[Winterspring Blood Sample]` — **10/10 have `[Name]` brackets**.
  - *Baseline context (not a regression):* across 6 pages, 423 total `/quests|npcs|items|zones/<id>` anchors had 287 bracketed and 136 non-bracketed; the non-bracketed ones are **icon-only map-pin anchors** (empty anchor text over SVG pin icons) and `/zones/40` **coordinate-spawn list rows** formatted `NPC: Name (x,y)` (UI/spawn-list labels, pre-existing convention), not prose record links. Nothing new introduced by v1.5.1 or Wave 1.

## 6. Impeccable detector (skill playbook gate)

Ran `/home/ian/.hermes/profiles/dwight/skills/creative/impeccable/scripts/impeccable` **4.13.20** on live `https://notthott.bot` URLs (browser-rendered Chromium):

| URL | 1440×900 findings | 390×844 findings |
|---|---|---|
| `/quests/5` | **0** | **1** advisory `straggler` (`severity: advisory`, `p.disclaimer.leading-relaxed` — footer word `"countries."` alone on last line) |
| `/npcs/251364` | **0** | **3** advisory `straggler` (all `severity: advisory` quality-copy wraps, incl. footer/prose last-word widows) |
| `/npcs/1252` | **0** | **1** advisory `straggler` (`p.disclaimer.leading-relaxed`, footer `"countries."`) |

**Triage:** 0 non-advisory / 0 layout or functional findings. The 5 advisory-only `straggler` notices are pre-existing footer/prose copy wrapping at 390px (`text-wrap` cosmetic polish), unrelated to v1.5.1 data or Wave 1 labels — classified **WHITE (grumbling, discarded)**, no ticket filed. Temporary Chromium temp dir `/tmp/imp-tmp-r70` cleaned after run.
