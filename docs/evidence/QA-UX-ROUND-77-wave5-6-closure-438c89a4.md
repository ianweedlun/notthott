QA ROUND 77 — Wedge closure + hover tooltip wave + schema on pinned `438c89a4`
deployed_sha   438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706        (deploy.commit)
target_sha     438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706        (card t_46964c20)
manifest_code  438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH

# QA-UX-ROUND-77 — closure QA on deployed `438c89a4`

- **Target SHA:** `438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706`
- **Site build key:** `2544a6cbf19971cf97258bcc87b3285c` (build `1.60.1.71619`, locale `enUS`)
- **Export / release timestamp:** release `v2026.12.6` `created_at = 2026-12-26T20:02:56Z` (oracle pin `retrieved_at = 2026-12-26T20:30:00Z`); API record/ask `exported_at` key is exposed with value `null` on live responses (reported verbatim, not invented).
- **Served DB:** `oracle_v2_b1_prod_02a730c3`, `canon-reprohash` = `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359`.
- **Overall verdict:** **RED** — `red_count = 1`, `provenance_reds = 0`, `qa_green: false`.
  - **RED-1 (`accuracy`):** `/zones/12` renders **12 visible snake_case `<th>` row labels outside `<details>`** in the main `Fields & provenance` table (`continent_region_0` … `zone_name`), violating Wedge 1's explicit `0` snake `<th>` gate. Reproduced on loopback AND public `https://notthott.bot/zones/12` in real Chromium at both viewports; class-wide across 10/10 sampled positive zone pages. Filed **GitHub issue #364** (OPEN, label `bug`): https://github.com/ianweedlun/notthott/issues/364
  - **Why `provenance_reds = 0`:** layer/build/source attributions in the drawer and provenance cells were accurate (matching #343's precedent); this is a human-label/raw-key exposure defect, not fabricated or misattributed provenance. Under card rules, `1` RED blocks `GREEN` even with `provenance_reds == 0`.
- **Wedge results:** `w1 = RED` (#364), `w2 = GREEN`, `w3 = GREEN`, `w4 = GREEN`, `w5 = GREEN`.
- **Other binding gates:** AskResult OpenAPI `44/44` valid (`0` failures), record OpenAPI `47/47` valid (`record_openapi_errors = 0`), hover tooltip matrix `8/8` URLs passed, trainer Impeccable non-advisory total `0` across all 4 scans, Section 3 typography checks all passed.

---

## 0. Pin & data-half integrity — OPEN and CLOSE (both PASS)

Exact OPEN `bash /home/ian/notthott-serve/check-sha.sh 438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706` output:

```text
deployed_sha   438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706
target_sha     438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706
manifest_code  438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706
site_build     1.60.1.71619 (key 2544a6cbf19971cf97258bcc87b3285c)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Exact CLOSE `check-sha.sh` output: **byte-identical block above** (`verdict        MATCH`). `cat /home/ian/notthott-serve/deploy.commit` at OPEN and CLOSE: `438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706` (unchanged). Orchestrator merge/deploy freeze held for the entire round.

| Check | Expected | OPEN measured | CLOSE measured | Verdict |
|---|---|---|---|---|
| `deploy.commit` | target SHA | exact `438c89a4…c706` | exact `438c89a4…c706` | PASS |
| `check-sha.sh <target>` | `verdict MATCH` | `MATCH` (rc 0) | `MATCH` (rc 0) | PASS |
| `/api/v1/manifest` `code.sha` | target SHA | exact target SHA | exact target SHA | PASS |
| `release.id` | `v2026.12.6` | `v2026.12.6` | `v2026.12.6` | PASS |
| `release.matches_served` / `mismatched` | `true` / `[]` | `true` / `[]` | `true` / `[]` | PASS |
| `export.statement_count` | `863001` | `863001` | `863001` | PASS |
| `build.version` / `build_key` | `1.60.1.71619` / `2544a6cbf19971cf97258bcc87b3285c` | exact both | exact both | PASS |
| `canon-reprohash` | `02a730c3ade8b95062ab2ca7be10c8b9a59cfec2dd164a317f991cd23bf73359` | exact match | exact match | PASS |
| Live SQL `statements / entities / qualifiers` (`PGOPTIONS='-c default_transaction_read_only=on'`) | `863001 / 171833 / 5681` | `863001 / 171833 / 5681` | `863001 / 171833 / 5681` | PASS |
| RulesVersion (`1.5.1`, no bump) | `1.5.1` where exposed | oracle pin `rules_version: "1.5.1"`; `head/internal/pipeline/oracle/oracle.go:27` `RulesVersion = "1.5.1"`; manifest `rules_version` not exposed (`null`/absent — not invented) | unchanged | PASS |
| Served release self-check `/api/v1/data-releases/v2026.12.6` | coherent | `served_check.ok: true`, `release_current: true`, `matched: 7/7`, all 7 layers `status: "match"` and `release_sha256 == served_sha256` | — | PASS |

All SQL was executed read-only via `PGOPTIONS="-c default_transaction_read_only=on" psql -X -A -t "dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql"` (no `SET` in query text, 0 SQL writes). Diff SQLite opened via `sqlite3.connect('file:...?mode=ro', uri=True)`. All HTTP to the product was `GET` only (`urllib` default GET, zero POST/PUT/DELETE, zero `/ask` write calls).

---

## 1. Five `GOAL.md` wedges live + API parity

OpenAPI validation used `jsonschema` `RefResolver.from_schema(spec)` with `Draft202012Validator` (spec `openapi: "3.1.0"`).

### Wedge 1 — Provenance-first synthesis: **RED** (snake `<th>` on `/zones/12`, issue #364)

12 sampled record pages across **all 8 kinds** (Item, Spell, Quest, Npc, Object, Faction, Zone, Dungeon — 8 fixed probes + 4 SQL-chosen IDs):

| Record URL | HTTP page / API | `<th>` outside `<details>` (total) | Snake `<th>` (`_`) outside `<details>` | `<details>` total / open by default | API `fields` count | Drawer `layer:` tokens vs API/SQL layer truth |
|---|---|---|---|---|---|---|
| `/npcs/61` | 200 / 200 | 13 | **0** | 5 / 0 | 16 | `community:foreverdb` (inline `fields.rare_src`), `world:questie` — consistent (note N1) |
| `/npcs/197` | 200 / 200 | 12 | **0** | 4 / 0 | 16 | `world:questie` — subset of API layers |
| `/quests/5` | 200 / 200 | 18 | **0** | 15 / 0 | 22 | `client`, `world:eglink`, `world:polestar`, `world:questie` — exact match |
| `/quests/12` | 200 / 200 | 19 | **0** | 16 / 0 | 23 | `client`, `world:eglink`, `world:polestar`, `world:questie` — exact match |
| `/items/40` | 200 / 200 | 13 | **0** | 10 / 0 | 12 | `client` — exact match (prose `<code>v_field_provenance</code>` note N2) |
| **`/zones/12`** | **200 / 200** | **27** | **12 — FAIL** | **28 / 0** | **24** | `client`, `oracle:zone_levels` — accurate layers |
| `/dungeons/109` | 200 / 200 | 7 | **0** | 13 / 0 | 16 | `annot:cjber`, `client` — match API layers (`derived` also in API) (note N2) |
| `/spells/116` | 200 / 200 | 21 | **0** | 13 / 0 | 14 | `client` — exact match |
| `/objects/4` (SQL) | 200 / 200 | 7 | **0** | 3 / 0 | 8 | `world:polestar` — subset of API layers |
| `/factions/1` (SQL) | 200 / 200 | 21 | **0** | 17 / 0 | 16 | `client`, `derived`, `world:questie` — exact match |
| `/items/5329` (SQL) | 200 / 200 | 13 | **0** | 10 / 0 | 12 | `client` — exact match (prose note N2) |
| `/spells/1318068` (SQL) | 200 / 200 | 12 | **0** | 9 / 0 | 10 | `client` — exact match |

Other Wedge 1 checks:

| Check | Expected | Measured | Verdict |
|---|---|---|---|
| Provenance `<details>` present & closed by default | present, `open` attr absent | 12/12 pages have provenance `<details>`; `0` open `<details>` on all 12 pages | PASS |
| Machine-key `<th>` with `_` outside `<details>` | `0` on all 12 | `0` on 11/12; **12 on `/zones/12`** | **FAIL (RED-1)** |
| Literal `v_field_provenance` outside `<details>` | not shown as machine field data | 0 field labels / provenance table leaks; literal string appears **only as explanatory prose `<code>v_field_provenance</code>`** on 3 pages (`/items/40`, `/items/5329`, `/dungeons/109` — see N2) | Note N2 (not a RED) |
| `/spells/116` `Aura description` `<th>` outside `<details>` & value | `<th>` present; value `Movement slowed by [value].`, no `$w1` | `<th>` present; td0 exact `'Movement slowed by [value].'`, `$w1` count 0 | PASS |
| `/spells/116` `Description` outside `<details>` | zero `$`; exact clean sentence | `Launches a bolt of frost at the enemy, causing [value] to [value] Frost damage and slowing movement speed by [value] for [duration].` — exact char match, 0 `$` | PASS |
| `/spells/116` raw strings preserved in `<details>` | `${$m2` and `$w1` verbatim | BOTH present verbatim inside `<details>` (`...causing ${$m2$*$<frostdamage>}...` and `Movement slowed by $w1%.`) | PASS |
| NPC 61 rare status | API `rare_status == "listed"` + clean HTML mention | API `fields.rare_status = "listed"`, `rare_src = "community:foreverdb"`; HTML row `Rare status` → `Listed in ForeverDB rarenpc set`, drawer cites `community:foreverdb` and `1.60.1.71619` | PASS |
| NPC 272 positive-only | HTML and API never state `not rare` | `'not rare'` occurrences = **0** in full HTML and **0** in serialized API JSON; API raw `fields.rare_status = "not_listed"` (see N3) | PASS |
| `/zones` filter labels | human `Eastern Kingdoms`, `Kalimdor`; no snake labels | continent `<select>` labels: `['Any', 'Eastern Kingdoms', 'Kalimdor', 'Map 13', 'Map 17', 'Alterac Valley (map 30)', ...]` — both human labels present, `0` labels containing `_` | PASS |
| `/api/v1/quests/12` objective pins | `role == "objective"` npc_ids include `504` and `95` | `map_pins` count 3; objective `npc_id` set `['504', '95']` — both present | PASS |
| Calibration #6 Marshal McBride determinism | 1 distinct `(provenance, body)` pair across 8 sequential calls; multi-layer layers | **1** distinct `(view.provenance, body)` pair across 8 calls AND **1** distinct `(top-level provenance, body)` pair; `view.provenance` = `['world:polestar (1.60.1.71346)', 'world:questie (1.60.1.69893)']`; `main` = `Marshal McBride gives 13 quests` on 8/8 | PASS |

#### RED-1 detail (GitHub issue #364 — classification: `accuracy`)

- **URLs:** `http://127.0.0.1:8123/zones/12` AND `https://notthott.bot/zones/12` (both HTTP 200, identical 12 snake `<th>`).
- **Selector:** `main th` filtered by `!el.closest('details')` and `textContent.includes('_')`. All are `<th>` inside `<tr data-field="...">` in the main **Fields & provenance** table, outside every `<details>` (all `<details>` closed by default).
- **Measured in real Chromium (1440×900):** 12 matching `<th>`, every one `getBoundingClientRect()` width/height > 0, `display != none`, `visibility == visible` → **12/12 visible**.
- **Exact 12 labels (`data-field` == text):**
  `continent_region_0` (`-16000`), `continent_region_1` (`-19199.900390625`), `continent_region_3` (`7466.60009765625`), `continent_region_4` (`16000`), `continent_uimap_id` (`1415`), `continent_uimap_name` (`Eastern Kingdoms`), `parent_uimap_id` (`1415`), `region_0` (`-10254.166015625`), `region_1` (`-1935.4166259765625`), `region_3` (`-7939.5830078125`), `region_4` (`1535.4166259765625`), `zone_name` (`ElwynnForest`).
  Notably `zone_name` renders the unspaced internal string `ElwynnForest` right below the clean `Name` → `Elwynn Forest` row.
- **DOM evidence example:** `<tr class="..." data-field="continent_region_0"><th class="font-medium text-xs ...">continent_region_0</th><td ...>...-16000...</td></tr>`.
- **Class probe:** positive zone IDs `10, 17, 40, 38, 11, 85, 1519, 36` each show **12** snake `<th>` outside `<details>`; `409` shows **1** (**10/10** sampled zone pages affected). Control kinds (`/spells/116`, `/quests/5`, `/npcs/197`, `/factions/1`, `/objects/4`, `/items/16802`, `/dungeons/109`) show `0` snake `<th>`.
- **Layout/overflow:** page `scrollWidth` = 1440 at 1440 and 390 at 390 (the `<th>` issue is raw labels, not overflow); `0` pageerrors.
- **Expected vs actual:** Expected 0 `<th>` containing `_` outside `<details>` (Wedge 1 brief; human labels as shipped on other kinds). Actual 12 visible snake_case `<th>` outside `<details>` on `/zones/12` (and other zones).
- **Screenshots (retained & viewed with vision):**
  - `/home/ian/notthott-artifacts/qa77-shots/w1_zone12_snake_th_1440.png` — visually confirmed raw `continent_region_*`, `continent_uimap_*` labels in the visible Fields & provenance table.
  - `/home/ian/notthott-artifacts/qa77-shots/w1_zone12_snake_th_390.png` — same labels at 390×844.
- **GitHub issue:** https://github.com/ianweedlun/notthott/issues/364 — verified via `gh issue view 364` (`state: "OPEN"`, `labels: ["bug"]`).

### Wedge 2 — Deterministic graphic Ask answers: **GREEN**

#### Reputation (`intent == "reputation"`) — API parity, HTML DOM, real Chromium pixels

| Metric | Expected | Stormwind measured | Orgrimmar measured | Verdict |
|---|---|---|---|---|
| API `intent` / `view.kind` | `reputation` / `reputation` | `reputation` / `reputation` | `reputation` / `reputation` | PASS |
| `len(view.rows)` / `view.cap` / `view.truncated` | `500` / `500` / `true` | `500` / `500` / `true` | `500` / `500` / `true` | PASS |
| HTML `data-rep-view="templ"` count | `1` | `1` | `1` | PASS |
| `h2` present & heading levels no skip | `h2` >=1, 0 skipped levels | `h2` count 2, heading sequence `[1, 2, 2]`, skips `0` | `h2` count 2, `[1, 2, 2]`, skips `0` | PASS |
| `<th>` outside `<details>` | `['Quest', 'Amount', 'Status']` | exact match (0 `_`) | exact match (0 `_`) | PASS |
| `<tbody><tr>` at `<details>` depth 0 (HTML & browser) | `len(view.rows)` = 500 | **500** (static HTML and live DOM) | **500** (static HTML and live DOM) | PASS |
| `.capnote` when truncated | element present & shown | 2 `.capnote` elements in DOM, **2 visible**; text `Showing first 500 of 700 quest rows — full list in /factions/72 or JSON (/api/v1/factions/72).` | 2 `.capnote` elements, **2 visible**; text `Showing first 500 of 582 quest rows — full list in /factions/76 or JSON (/api/v1/factions/76).` | PASS |
| Browser `scrollWidth <= innerWidth + 1` (1440 & 390) | yes | `1440 == 1440` and `390 == 390` | `1440 == 1440` and `390 == 390` | PASS |
| `pageerrors` / external requests | `0` / `0` | `0` / `0` at both widths | `0` / `0` at both widths | PASS |
| Visual inspection (viewed via vision) | clean table | `w2_ask_stormwind_1440x900.png` & `w2_ask_stormwind_390x844.png` — clean `Quest / Amount / Status` columns, readable, 0 overlap | `w2_ask_orgrimmar_1440x900.png` & `w2_ask_orgrimmar_390x844.png` captured (same layout) | PASS |

#### Area (`intent == "area"`) — linked quest list parity (calibration #1 respected: no `<svg>` required)

| Metric | Westfall (`Show me quests in Westfall`) | Elwynn Forest (`Show me quests in Elwynn Forest`) | Verdict |
|---|---|---|---|
| API `intent` | `area` | `area` | PASS |
| `data-area-view="templ"` marker count | `1` | `1` | PASS |
| API `len(view.rows)` vs `<li data-area-quest-row>` count | `35` == `35` | `36` == `36` | PASS |
| Ordered first `<a>` `href` == `/quests/<row.id>` | `35/35` in order, `0` mismatches | `36/36` in order, `0` mismatches | PASS |
| `<th>` with `_` outside `<details>` | `0` | `0` | PASS |
| `h2` count / heading skips | `1` / `0` | `1` / `0` | PASS |
| `<svg>` count (informational — absence is house contract) | `0` | `0` | N/A (not a defect) |
| Browser parity & width at 1440 and 390 | `35` rows, hrefs valid, `scrollWidth` 1440 / 390, 0 pageerrors | `36` rows, hrefs valid, `scrollWidth` 1440 / 390, 0 pageerrors | PASS |

#### Impeccable detector (v4.13.20) — exact non-advisory vs advisory counts

Command: `TMPDIR=/tmp/qa77_imp_tmp /home/ian/.hermes/skills/creative/impeccable/scripts/impeccable detect http://127.0.0.1:8123<path> --json --viewport <1440x900|390x844>`; non-advisory = findings with `severity != "advisory"` (equivalently `advisory: false`).

| Surface | Viewport | Non-advisory total | Non-advisory `skipped-heading` | Non-advisory rule IDs | `line-length` (all / non-advisory) | Advisory findings (informational) |
|---|---|---|---|---|---|---|
| `Show me quests in Westfall` | 1440×900 | **0** | **0** | `{}` | **0 / 0** | 0 |
| `Show me quests in Westfall` | 390×844 | **0** | **0** | `{}` | **0 / 0** | 1 `straggler` (`severity: "advisory"`, `advisory: true`, selector `p.disclaimer.leading-relaxed`) |
| `Stormwind reputation` | 1440×900 | **0** | **0** | `{}` | **0 / 0** | 0 |
| `Stormwind reputation` | 390×844 | **0** | **0** | `{}` | **0 / 0** | 1 `straggler` (`severity: "advisory"`, selector `p.disclaimer.leading-relaxed`) |

`0` non-advisory `skipped-heading` on both surfaces at both widths and `line-length` = `0` — meets card criteria.

#### Map graphic (`Where is Jitters?`), prereq & chain contracts

| Check | Expected | Measured | Verdict |
|---|---|---|---|
| `Where is Jitters?` framed map `<svg>` + pin + legend | `<svg>` with pin & legend; fits 390 and 1440 | `view.kind = "map"` (`intent = "map_locate"`), `<svg class="locate-svg">` width `836px` (h `557.3`) at 1440 and `298px` (h `198.7`) at 390, `1` `<circle>` pin and `1` `<a>` target; explicit legend text `Legend: pin = spawn (Spawn — approximate) · Marked target: [Jitters]` + caption `Npc 288 (Jitters) located on Duskwood: Jitters: 1 of 1 pins (world:questie, approx). Coordinates are zone percent, not yards.`; `scrollWidth == innerWidth` at both widths; `0` pageerrors, `0` external requests | PASS |
| Map screenshot visual check | clean framed map | `w2_ask_jitters_map_1440x900.png` viewed: framed Duskwood map art, green pin at Raven Hill, legend line legible, no clipping (390 screenshot also saved) | PASS |
| `chain for The Forgotten Heirloom` | `intent="chain"`, `status="answered"`, `view.edges` is list `== []` | `intent="chain"`, `status="answered"`, `'edges' in view` true, `isinstance(edges, list)` true, `edges == []` | PASS |
| Non-stealing controls | `prereqs for quest 135` and `chain for quest 135` → `quest.fact` | both returned `intent = "quest.fact"` | PASS |

7 title prereq phrasings (all `intent == "quest.prereq"` → **7/7**):

| Query | `intent` | `status` | Prereq row IDs (`view.rows[].id`) |
|---|---|---|---|
| `prereqs for Jitters' Growling Gut` | `quest.prereq` | `answered` | `[163]` |
| `prereqs for The Forgotten Heirloom` | `quest.prereq` | `partial` | `[]` |
| `prerequisite for Jitters' Growling Gut` | `quest.prereq` | `answered` | `[163]` |
| `prerequisites for The Forgotten Heirloom` | `quest.prereq` | `partial` | `[]` |
| `prereq of Jitters' Growling Gut` | `quest.prereq` | `answered` | `[163]` |
| `What are the prerequisites for The Forgotten Heirloom?` | `quest.prereq` | `partial` | `[]` |
| `What are prerequisites of Jitters' Growling Gut?` | `quest.prereq` | `answered` | `[163]` |

Reference `What do I need to do before quest 5?` → `intent="quest.prereq"`, prereq row IDs **`[163]`**. All **4/4** Jitters' Growling Gut title phrasings match reference IDs `[163]` exactly (note: the 4th Jitters phrasing is `prereq of Jitters' Growling Gut`, which my initial strict harness counter forgot when asserting `len==3` — corrected check passes 4/4). Forgotten Heirloom phrasings return honest `status: "partial"` (`quest 64` 0-edge chain consistent); card requires only `intent == "quest.prereq"` for all 7 (7/7 pass).

#### Broad `AskResult` OpenAPI validation — **44/44 valid, 0 failures**

- **N = 44** unique `/api/v1/ask?q=...` GET requests (>= 40 required; 7 prereq + 8 chain phrasings incl. 0-edge chain + 2 area + 2 reputation + 3 map/locate + 4 rewards/cost + 2 NPC quests + 10 spell/item/zone facts + 6 nonexistent/misc). All 44 returned HTTP 200 and validated against `AskResult` via `jsonschema.RefResolver` → **`44/44` valid, `0` failures**.
- Non-chain `view` objects containing bogus `"edges"` arrays: **0** (`Where is Jitters?` has `view.kind = "map"`, no `edges` key).
- Measured `intent` distribution across the 44: `quest.prereq: 7`, `chain: 7`, `quest.fact: 1` (from the chain-phrasing group), `area: 3`, `reputation: 2`, `map_locate: 3`, `quest.rewards: 3`, `spell.fact: 4`, `npc.quests_given: 2`, `item.fact: 11`, `npc.rare: 1` (remaining queries map onto these counted intents; sum = 44).
- Status distribution: `answered: 24`, `partial: 7`, `not_found: 10`, `ambiguous: 3` (total 44; non-`answered` statuses are valid `AskResult` states per spec).

### Wedge 3 — Open reproducible Diff & data releases: **GREEN**

| Check | Expected | Measured | Verdict |
|---|---|---|---|
| `/diff` HTML | HTTP 200 | HTTP 200 (`31414` B, `<title>Diff — Notthott</title>`) | PASS |
| `/api/v1/diff` | HTTP 200 + OpenAPI 200 body schema | HTTP 200; validated against spec `/api/v1/diff` 200 schema `DiffSummary` → **0 errors** | PASS |
| `/api/v1/diff/item` and `/api/v1/diff/item?id=40` | HTTP 200 + OpenAPI 200 body schema | Path in spec is `/api/v1/diff/{kind}` (`kind=item`); 200 schema `DiffKindRows` → **0 errors** on both (`rows` = 50 unfiltered page 1, `1` filtered) | PASS |
| `GET /api/v1/diff/item?id=40` accuracy | `len(rows)==1`, row id `"40"`, matches unfiltered/SQLite | `rows == [{'kind':'item','entity_id':'40','verdict':'changed','changed_fields':['subclass']}]` — `str(entity_id)=='40'`, `len==1`, **exact dict-equal** to row 40 in unfiltered `/api/v1/diff/item`. Independent SQLite `diff_entity` (`mode=ro`) row for `item`/`40`: `verdict='changed'`, `changed_fields_json={"subclass":"changed"}`, distinct live/era hashes — **verdict and changed fields 100% match** | PASS |
| Nonexistent `/api/v1/diff/item?id=99999999` | clean 200 empty list or documented 404, never 500 | HTTP **200**, `total: 0`, `rows: []` — explicitly documented in spec parameter `id` description ("HTTP 200 with empty rows array when the ID is not in this diff kind") | PASS |
| HTML `/diff?kind=item&id=40` | HTTP 200 filtered result for item 40 + link/reference | HTTP 200; `Items records` result table has **2 `<tr>`** (1 header + **1 data row**), unique `/items/` links in that table == `['/items/40']` (exactly 1) | PASS |
| `/data-releases` + release label | HTTP 200, coherent with `v2026.12.6` | HTTP 200, contains `v2026.12.6`; `/api/v1/data-releases` lists 6 releases; `/api/v1/data-releases/v2026.12.6` `served_check` `ok: true`, `release_current: true`, `7/7` pin hashes match served | PASS |
| D3 cookbook baseline label (#348) | D3 hash not mislabeled as live prod if mentioned | `D3` string occurrences on `/data-releases` = **0** (not mentioned as live release; page header `Data-release cookbook` plus release rows `v2026.12.1` … `v2026.12.6` correctly labelled by release ID and build `1.60.1.71619`) | PASS |

### Wedge 4 — Free open API, embeds and self-host: **GREEN**

| Check | Expected | Measured | Verdict |
|---|---|---|---|
| `/api/v1/openapi.json` | valid OpenAPI 3.x | `openapi: "3.1.0"`, `info.version: "0.6.2"` | PASS |
| Fixed `ZoneRecord` IDs | `12, 17, 40` → 0 errors | **3/3 valid, 0 errors** | PASS |
| Fixed `DungeonRecord` IDs | `109, 209` → 0 errors | **2/2 valid, 0 errors** | PASS |
| Fixed `ItemSetRecord` IDs | `1576, 1593` → 0 errors | **2/2 valid, 0 errors** | PASS |
| SQL random record responses | 10 each Item/Spell/Quest/Npc → 0 errors | 10 random SQL IDs per kind (`ORDER BY random() LIMIT 10` with `PGOPTIONS` read-only env, clean output): `ItemRecord` **10/10**, `SpellRecord` **10/10**, `QuestRecord` **10/10**, `NpcRecord` **10/10** — 40/40, 0 errors | PASS |
| **Total record OpenAPI** | 0 errors | **47/47 valid, 0 errors** (`record_openapi_errors = 0`) | PASS |
| `/embed/tooltips.js` and `/embed` | HTTP 200 JS and HTTP 200 docs | `/embed/tooltips.js` HTTP 200 `Content-Type: text/javascript; charset=utf-8`; `/embed` HTTP 200 | PASS |
| CORS header on `/api/v1/items/16802` | report exact value | `Access-Control-Allow-Origin: *` (HTTP 200) | PASS |
| Self-host runbook at target commit | PG grep-ci >=3, `notthott-go serve`, `--dsn`/`DSN`, pin `1.60.1.71619`, no contradicting primary Python/SQLite runbook | `git show <target>:docs/evidence/SELF-HOST.md`: `grep -ci postgres` = **24** (>=3); literal `notthott-go serve` present (line 170 plus `./bin/notthott-go serve` Step 5); `--dsn` present; build pin `1.60.1.71619` present; legacy Python/SQLite instructions (`pip install`, `serve --db`) confined to Appendix — **0** in primary runbook before `## Appendix` | PASS |
| `README.md` self-host pointer | coherent pointer | `README.md` contains `docs/evidence/SELF-HOST.md` ("how to run and operate your own instance") and `See toolkit/README.md ... docs/evidence/SELF-HOST.md` pointer | PASS |

### Wedge 5 — Map-first record pages & icons in lists: **GREEN**

| Check | Expected | Measured | Verdict |
|---|---|---|---|
| `/zones/12` SVG map & `zonemap.js` | map-first `<svg>`, `/static/zonemap.js` deferred count == 1 | `<svg>` count **1**; `<script src="/static/zonemap.js">` count **1**, `defer` present on **1/1** | PASS |
| `/zones/12?rare=1` `a.rare-spawn-pin` count | **exactly 5** vs `0` on base (`class` list parse) | CSS selector `a.rare-spawn-pin` count **5** on `?rare=1` and **0** on `/zones/12` | PASS |
| Rare pin links & SQL accuracy | each `href="/npcs/<id>"` is one of Elwynn's listed rares in SQL `community:foreverdb` | Pin hrefs: `/npcs/61`, `/npcs/79`, `/npcs/99`, `/npcs/100`, `/npcs/472`. All 5 in SQL `kind='npc_rare' AND property='status' AND value_json='"listed"' AND layer='community:foreverdb' AND target_build='1.60.1.71619'` AND exactly equal to the verified Elwynn map-12 listed set `{61, 79, 99, 100, 472}` (5/5) | PASS |
| Rare layer `<select>` & map controls | options/links intact | `<select>` count 1, 5 options: `NPC spawns`, `Object spawns`, `NPC and object spawns`, `None (dungeon/vendor pins)`, `Service NPCs (Inns, Trainers, Flight Masters)`; base map controls/scripts intact (and `/zones/12` passed tooltip matrix at both widths) | PASS |
| `/item-sets/201` member icons | 8 `img.member-item-icon`, count == named members | **8** `<img class="member-item-icon">`; 8 member `<li>` each pair an `<img>` with named `<a href="/items/...">` (`0` `name not available` among the 8) | PASS |
| Icon SQL `icon_id` parity | `100%` match member item's SQL `icon_id` | **8/8 (100%)**: item `16802`→`132519`, `16799`→`132518`, `16795`→`133155`, `16800`→`132541`, `16801`→`132948`, `16796`→`134588`, `16797`→`135033`, `16798`→`132644` — every `src` `/icons/<n>.png` equals `statements` `kind='item'`, `property='icon_id'`, `layer='client'` value | PASS |
| Icon HTTP 200 & `naturalWidth > 0` | 8 HTTP 200, naturalWidth > 0 | **8/8** `/icons/<id>.png` HTTP **200**; Playwright all **8/8** `naturalWidth == 64`, `naturalHeight == 64` (lazy-load verified after scrolling each into view) | PASS |
| `/item-sets/1577` honest missing name + 390 layout | `[(name not available)]` for `211506`; icons/tooltips render cleanly, 0 collision at 390 | `<a href="/items/211506">` exact text `[(name not available)]` (also `211504`, `211505` honest placeholders); 3 rendered member icons `132549/132634/133111` all match SQL `icon_id` for their item and load `naturalWidth=64`; at 390×844 `scrollWidth == 390`, pairwise member-`li` child rect overlaps = **0** | PASS |
| `1577` 390 screenshot viewed | visual confirmation | `w5_itemset1577_members_390x844.png` viewed: 3 crisp icons, `ITEM` badges, `[(name not available)]` links, `#id` chips cleanly separated with no overlap (lower `Fields & provenance` JSON value column sits inside its `overflow-x-auto` container without widening page — see N7) | PASS |

---

## 2. Site-wide hover tooltip wave matrix — **8/8 URLs PASS**

Script executed: real Chromium (`chromium-1260` executable, `--no-sandbox`) via Node Playwright against `http://127.0.0.1:8123`, fresh context per URL; static `<a>`/`data-notthott` HTML cross-checked independently with BeautifulSoup.

### Static + viewport matrix

| URL | `data-notthott` expected (min) / measured | `<script src="/embed/tooltips.js">` count | Format regex failures (`^(item\|spell\|quest\|npc\|object):\d+$`) | `<a>` href kind/ID mismatches | Non-anchor `data-notthott` | `scrollWidth` @1440 / @390 | External non-loopback requests | `pageerrors` |
|---|---|---|---|---|---|---|---|---|
| `/search?q=frostbolt` | ~50 (>=10) / **50** | **1** | **0** | **0** | **0** | `1440` / `390` | **0** | **0** |
| `/trainers/1430` | 18 / **18** | **1** | **0** | **0** | **0** | `1440` / `390` | **0** | **0** |
| `/factions/72` | 700 (>=100) / **700** | **1** | **0** | **0** | **0** | `1440` / `390` | **0** | **0** |
| `/zones/12` | 566 (>=100) / **566** | **1** | **0** | **0** | **0** | `1440` / `390` | **0** | **0** |
| `/npcs/197` | 18 (>=12) / **18** | **1** | **0** | **0** | **0** | `1440` / `390` | **0** | **0** |
| `/quests/5` | 15 (>=10) / **15** | **1** | **0** | **0** | **0** | `1440` / `390` | **0** | **0** |
| `/dungeons/36` | 57 (>=40, loot items AND bosses) / **57** | **1** | **0** | **0** | **0** | `1440` / `390` | **0** | **0** |
| `/item-sets/201` | 8 / **8** | **1** | **0** | **0** | **0** | `1440` / `390` | **0** | **0** |

(`/zones/12` includes SVG `<a>` pin links; checked with BS4/HTML `<a>` semantics — all 566 match regex and href, 0 non-anchor `data-notthott`.) `/quests` browse page `<script src="/embed/tooltips.js">` count = **`0`** (PASS). `/factions/72` `FactionPage` tooltip script count = **`1`** (PASS).

### Real mouse hover interactions — all passed

All hovered links chosen visible outside closed `<details>`; each hover: visible `#notthott-tip` within 3s, text >=4 chars and free of `404`/`not_available` error tokens, visible tooltip panel count == **1** (deduped `#notthott-tip, .notthott-tip`), bounding box fully inside viewport, `Escape` hides tooltip within 2s, tooltip API GET returns HTTP **200**, `0` external non-loopback requests, `0` pageerrors.

| URL | Viewport | Hovered target (`data-notthott` / text) | Tooltip fetch HTTP status | Panels | Escape hides | Box inside viewport | Measured tooltip text (first lines) | Result |
|---|---|---|---|---|---|---|---|---|
| `/search?q=frostbolt` | 1440×900 | `[Tome of Frostbolt]` `item:3090` | `200` (`/api/v1/items/3090`) | 1 | yes | yes | `ITEM · 3090` / `Tome of Frostbolt` / `Item Level 4` / `Requires Level 4` | PASS |
| `/trainers/1430` | 1440×900 | spell link `[Spiced Wolf Meat]` `spell:2539` | `200` (`/api/v1/spells/2539`) | 1 | yes | yes | `SPELL · 2539` / `Spiced Wolf Meat` / build attribution | PASS |
| `/factions/72` | 1440×900 | quest link `[Jitters' Growling Gut]` `quest:5` | `200` | 1 | yes | yes | `QUEST · 5` / `Jitters' Growling Gut` / `Level 20 quest` / `Zone: Duskwood…` | PASS |
| `/zones/12` | 1440×900 | link `[Applejack Still]` quest | `200` | 1 | yes | yes | `QUEST · 91736` / `Applejack Still` / `Zone: Elwynn Forest (ID 12)` | PASS |
| `/npcs/197` | 1440×900 | quest link `[Kobold Camp Cleanup]` `quest:7` | `200` | 1 | yes | yes | `QUEST · 7` / `Kobold Camp Cleanup` / objective text | PASS |
| `/quests/5` | 1440×900 | quest link `[Raven Hill]` `quest:163` | `200` | 1 | yes | yes | `QUEST · 163` / `Raven Hill` / `Level 20 quest` | PASS |
| `/dungeons/36` | 1440×900 | **loot item** `[Murloc Eye]` `item:730` | `200` (`/api/v1/items/730`) | 1 | yes | yes | `ITEM · 730` / `Murloc Eye` / `Item Level 11` / `No minimum level` | PASS |
| `/dungeons/36` | 1440×900 | **boss NPC** `[Edwin VanCleef]` `npc:639` (Encounters table) | `200` (`/api/v1/npcs/639`) | 1 | yes | yes | `NPC · 639` / `Edwin VanCleef` / `Level 21,21` (note N5) / `Zone ID 1581 (name not resolved)` | PASS |
| `/item-sets/201` | 1440×900 | member `[Arcanist Belt]` `item:16802` | `200` | 1 | yes | yes | `ITEM · 16802` / `Arcanist Belt` / `Some fields are not available in this build.` | PASS |
| `/item-sets/201` | 390×844 | member link @390 | `200` | 1 | yes | yes | clean card, fits 390 viewport | PASS |
| `/item-sets/1577` (null name `211506`) | 390×844 | member `[(name not available)]` `item:211506` | `200` (`/api/v1/items/211506`) | 1 | yes | yes | `ITEM · 211506` / `item 211506` / `Some fields are not available in this build.` — null name handled with **0 pageerrors** | PASS |

Tooltip screenshots retained and representative ones **viewed with vision**:
- `tip__dungeons_36_1440.png` (loot item — viewed: crisp dark house card, green mono `ITEM · 730` header, quality/bold name, attribution link, placed right beside the link without covering it or going off-screen).
- `tip_dungeons_36_boss_npc_1440.png` (boss NPC — viewed: placed adjacent to `[Edwin VanCleef]`, fully inside frame, legible; text shows `Level 21,21` formatting note N5 and honest `(name not resolved)`).
- Also saved in `/home/ian/notthott-artifacts/qa77-shots/`: `tip__search_q_frostbolt_1440.png`, `tip__trainers_1430_1440.png`, `tip__factions_72_1440.png`, `tip__zones_12_1440.png`, `tip__npcs_197_1440.png`, `tip__quests_5_1440.png`, `tip__item_sets_201_1440.png`, `tip_item_sets_201_390.png`, `tip_itemset1577_missing_name_390.png`, `tip_itemset1577_missing_name_1440.png` (all captured from verified-open tooltip states with identical measured properties).

---

## 3. Trainer typography & `/reputation` typography — **PASS**

Computed font check method: every element inside `<main>` with a direct non-empty text node, excluding elements inside `details:not([open])` and hidden/computed `display:none`/`visibility:hidden`/`opacity:0` elements, measured via `getComputedStyle(el).fontSize`. Drawer check repeated on the opened `<details>` inside `<main>` after clicking its `<summary>` (and closed again afterwards).

| URL | Viewport | `<main>` visible text elements measured | `<main>` min font-size (expected >= 11.9px, actual 12.0) | Elements `< 11.9px` | Opened drawer summary / min font inside open `<details>` | `<main>` overflow (`scrollWidth == innerWidth`) | Impeccable non-advisory count (rule IDs) | Impeccable advisory (informational) |
|---|---|---|---|---|---|---|---|---|
| `/trainers/1430` | 1440×900 | all visible `<main>` text nodes | **12.0px** | **0** | `Where this came from` / **12.0px** | PASS (1440) | **0** (`{}`) | 0 |
| `/trainers/1430` | 390×844 | all visible `<main>` text nodes | **12.0px** | **0** | `Where this came from` / **12.0px** | PASS (390) | **0** (`{}`) | 1 `straggler` (`severity:"advisory"`, `p.disclaimer.leading-relaxed`) |
| `/trainers/11031` | 1440×900 | all visible `<main>` text nodes | **12.0px** | **0** | `Where this came from` / **12.0px** | PASS (1440) | **0** (`{}`) | 0 |
| `/trainers/11031` | 390×844 | all visible `<main>` text nodes | **12.0px** | **0** | `Where this came from` / **12.0px** | PASS (390) | **0** (`{}`) | 1 `straggler` (`severity:"advisory"`, `p.disclaimer.leading-relaxed`) |

- **Trainer Impeccable non-advisory total across all 4 independent scans = `0`** (`trainer_impeccable_non_advisory_total: 0`). Advisory `straggler` notices at 390px are non-blocking per calibration #7 / QA-76 method (not `skipped-heading`, not `line-length`).
- Trainer tooltips: `/trainers/1430` `data-notthott` count = **18** (>=15, unchanged) and real spell hover passed at 1440 (see matrix).

| `/reputation` @390×844 check | Expected | Measured | Verdict |
|---|---|---|---|
| `[data-rep-overview-pretty]` computed text-wrap | `textWrapStyle == "pretty"` or `text-wrap` contains `pretty` | `textWrapStyle == "pretty"`, `getPropertyValue('text-wrap') == "pretty"` | PASS |
| `main` innerText identical to source text (no JS text changes) | unchanged vs source | `main.innerText` with JS enabled (after `networkidle`) vs JS-disabled browser context (`javaScriptEnabled: false`, pure server HTML): **exact string match (`innerTextExactMatch: true`)** and normalized match — both `2585` chars | PASS |
| Impeccable `straggler` **non-advisory** count on `/reputation` @390 | `0` | `0` non-advisory `straggler` (`0` non-advisory of any rule). Informational: **1** advisory finding with `antipattern: "straggler"`, `severity: "advisory"`, `advisory: true` on `p.disclaimer.leading-relaxed` — reported transparently under calibration #7 | PASS |
| `/reputation` overflow & errors @390 | fits width, 0 pageerrors | `scrollWidth = 390 = innerWidth`, `0` pageerrors | PASS |
| `FactionPage` `/factions/72` tooltip script | count == 1 | **1** | PASS |

---

## 4. Confirmed REDs list (for verdict accounting)

| RED ID | Class | URL | Selector / JSON evidence | Expected vs actual | Screenshot(s) | GitHub issue |
|---|---|---|---|---|---|---|
| **RED-1** | `accuracy` (not a provenance-attribution fabrication; `provenance_reds = 0`) | `http://127.0.0.1:8123/zones/12` and `https://notthott.bot/zones/12` | `main th` outside `<details>` with `_` → 12 visible `<th>`: `continent_region_0`, `continent_region_1`, `continent_region_3`, `continent_region_4`, `continent_uimap_id`, `continent_uimap_name`, `parent_uimap_id`, `region_0`, `region_1`, `region_3`, `region_4`, `zone_name` (`data-field` values identical; `zone_name` value `ElwynnForest`) | Expected **0** `<th>` with `_` outside `<details>` (human labels in main table, machine keys in drawers). Actual **12** visible snake `<th>` outside `<details>` (class-wide: 10/10 sampled zone pages affected). | `/home/ian/notthott-artifacts/qa77-shots/w1_zone12_snake_th_1440.png`, `w1_zone12_snake_th_390.png` | [#364](https://github.com/ianweedlun/notthott/issues/364) — OPEN, label `bug` |

- **`red_count = 1`**, **`provenance_reds = 0`**.
- **`open_github_issues_for_reds = [364]`**. No other GitHub issues created; no existing issues closed or modified.

---

## 5. Explicit non-blocking observations & calibration notes (NOT filed as REDs)

1. **Calibration #1 (`area` intent renders linked quest list, not `<svg>`):** Westfall and Elwynn Forest `area` answers render typed `templ` quest lists (`data-area-view="templ"` == 1, 35 and 36 `<li>` rows matching API row counts and ordered `/quests/<id>` hrefs, `<svg>` count 0). House contract — not a defect.
2. **Calibration #2 (`What does spell 2 do?`):** not queried as required; positive spell fact checks (`What does spell 116 do?`, `What is the mana cost of Frostbolt?`, `What does Frostbolt do?`, `spell 116 rank`) all validated under `AskResult` (all `spell.fact` intents) — no defect.
3. **Calibration #3 (header omnibar `SEARCH` `button.mode-pill` `text-[11px]`):** outside `<main>` header chrome; all `<main>` and opened provenance drawer text on `/trainers/1430` and `/trainers/11031` measured **12.0px** minimum. Header shell observation only — **never a RED**. Recorded as optional note N0.
4. **Calibration #4 (home hero serif italic):** `DESIGN.md:25` owner-locked hero language — not scanned/filed as a RED this round.
5. **Calibration #5 (ForeverDB positive-only rare status):** `not rare` string count is `0` in NPC 272's HTML and API JSON, and NPC 61 is `listed` with clean `Rare status` row. **Note N3:** NPC 272 API `fields.rare_status` exposes raw community value `"not_listed"` (with no `"not rare"` prose and no rare-status row in HTML); calibration #5's text loosely said `"unknown"/absent`, while its binding invariant and card §1 test (`never state "not rare"`) hold. Recording the exact API value for precision — not filed as a defect.
6. **Calibration #6 (multi-layer quest relation provenance):** Marshal McBride answer `view.provenance` is `['world:polestar (1.60.1.71346)', 'world:questie (1.60.1.69893)']` — two layers together, deterministically sorted; 1 distinct `(provenance, body)` pair over 8 sequential calls. Verified as required — not flagged for having >1 layer.
7. **Calibration #7 (Impeccable non-advisory vs advisory):** distinguished via `severity == "advisory"` (`advisory: true` flag). All advisory `straggler` notices (on `p.disclaimer.leading-relaxed` at 390px) were recorded separately from non-advisory counts (`0` non-advisory everywhere required). Not filed.

Additional brief observations / notes (none are REDs):
- **N1 (API provenance map shape for inline `rare_*` fields on `/npcs/61`):** drawer cites `community:foreverdb`, which is carried in API `fields.rare_src = "community:foreverdb"` plus `fields.rare_build` and `fields.rare_evidence` (and `rare_status` row provenance drawer), while top-level `provenance`/`layers` maps list the base oracle layers (`world:questie`, `derived`) and omit `rare_*` keys. HTML and API state the **same** source layer — consistent provenance truth, just two JSON representations. Observation only.
- **N2 (`v_field_provenance` prose `<code>` outside `<details>` on `/items/40`, `/items/5329`, `/dungeons/109`):** the literal string appears only in an explanatory provenance help sentence such as `Every field below traces directly to v_field_provenance. Expand any row for statement-level provenance and conflicts.` (or the `public.v_field_provenance` source footnote on `/dungeons/109`), NOT as a `<th>` machine-key label or raw provenance dump. Honest provenance disclosure — reported as non-blocking literal-match nuance, not a defect. If the house wants zero literal SQL view names in user-facing prose, that is a copy polish choice, not an accuracy/provenance failure.
- **N4 (Tooltip `Level 21,21` on NPC 639):** tooltip `factsFor` formats the `fields.level` array `[21, 21]` by joining with a comma, rendering `Level 21,21` even though API also provides `level_display: "21"`. Both numbers are true (min == max == 21, no fabricated stat); purely cosmetic formatting polish. Tooltip also honestly renders `Zone ID 1581 (name not resolved)` when `fields.zone_name` is `null` and `item 211506` / `Some fields are not available in this build.` when name is missing — praised for explicit gaps over invented names.
- **N7 (`/item-sets/1577` composite JSON in main Value column):** `Fields & provenance` renders raw JSON arrays for composite `Bonuses`/`Members` values (wrapped inside `overflow-x-auto` cards, page `scrollWidth` stays 390, member list itself has 0 overlap). Pre-existing composite-value rendering style — non-blocking polish note, outside the member-icon contract which passed.

---

## 6. Verdict & hygiene / cleanup verification

- **Verdict:** `verdict: "RED"`, `qa_green: false`.
  - `wedge_results`: `{"w1": "RED", "w2": "GREEN", "w3": "GREEN", "w4": "GREEN", "w5": "GREEN"}`.
  - `red_count = 1`, `provenance_reds = 0`. Since GREEN requires **0 REDs and 0 provenance REDs**, the verified Wedge 1 RED (#364 on `/zones/12` and other zone pages) blocks GREEN on `438c89a4`. W2–W5, hover tooltip wave (`8/8`), schemas (`44/44` Ask + `47/47` record OpenAPI), trainer/reputation typography and data-half integrity are all **GREEN**.
- **No repo or prod mutations:** 0 git commits, 0 branches, 0 pushes, 0 `deploy.sh` runs, 0 service restarts, 0 DB writes, 0 `.py` files added to the repo, 0 preview servers started by this round. `/home/ian/projects/notthott` `git status --porcelain` at close is identical to the QA-76 pre-run baseline (` M DECISIONS-LOG.md`, `?? .local/`, `?? wt-parent/` — all pre-existing).
- **Cleanup completed:** temporary scripts and JSON working files under `/tmp/qa77.hPvO6o` removed after report generation; scratch `/tmp/qa77_work`, `/tmp/qa77_imp_tmp`, `/tmp/qa77_imp_test.*` and uncited debug screenshot removed. All Playwright Chromium instances closed (`0` Chromium processes remaining from this round). No listening ports in `19130–19199` from this round (`0` found). This report file and all cited screenshots in `/home/ian/notthott-artifacts/qa77-shots/` are retained.
- **Post-cleanup CLOSE check (final authoritative stamp):** `deploy.commit` == `438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706`; `check-sha.sh <TARGET_SHA>` prints `verdict MATCH`; DB counts remain `863001 / 171833 / 5681`.
