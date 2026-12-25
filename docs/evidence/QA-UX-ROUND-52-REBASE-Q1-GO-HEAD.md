# QA-UX-ROUND-52 — REBASE Q1: adversarial QA on the deployed Go+PG head

**Date:** 2026-12-25 (session 14:43–15:20 UTC / 09:43–10:20 EST)
**Card:** t_03714dc3 · **Target:** PR #246 / `origin/main` `8743e32bb94365b48205b31d9b6274eb27b81d53aff110351a9fc67ee09e45be` (PR #246 squash: V7-blessed tree `5d2286f` + docs + 3 test-only edits)
**Mode:** read-only QA on the live deployed site + repo at the deployed sha + production DB `oracle_v2`. No pushes, no repo edits. Findings only.

```
QA ROUND 52 — REBASE Q1: Go+PG head adversarial QA (semantic contract + five wedges)
deployed_sha   8743e32bb94365b48205b31d9b6274eb27b81d53aff110351a9fc67ee09e45be  (deploy.commit)
target_sha     8743e32bb94365b48205b31d9b6274eb27b81d53aff110351a9fc67ee09e45be  (PR #246 / origin/main)
manifest_code  8743e32bb94365b48205b31d9b6274eb27b81d53aff110351a9fc67ee09e45be
site_build     1.60.1.71619 (key - — build_key null / hotfix not_recorded)
live_http      200 https://notthott.weedlun.me
verdict        MATCH
```

**Gate history (round opened on the interim deploy, re-pointed at close):**
- 14:43 UTC — interim deploy `5d2286f39dd0d11a442fbd00f912b189a5a7133d5ab90f0736b8969c60b77dbb` (scratch build dir + scratch verify DB `oracle_v2_v6_verify`); `check-sha.sh 5d2286f…` → **MATCH**.
- 15:05 UTC — operator landed PR #246 and deployed `8743e32bb94365b48205b31d9b6274eb27b81d53aff110351a9fc67ee09e45be` (tree = `5d2286f` + DECISIONS-LOG/THIRD_PARTY-NOTICES + 3 test-only edits; **zero runtime/surface code delta**, verified `git diff --stat 5d2286f 8743e32` = 5 files, 50 insertions, only docs + `*_test.go` + `toolkit/tests/test_density_budget.py`). Durable worktree `/home/ian/notthott-serve/deploy`, prod DB `oracle_v2`, binary sha256 `d5075e9e333ae04340ba89409ed78eb07bdab5a83d37439c232a780e8fc71b53`.
- 15:04 UTC and 15:15 UTC (close) — `check-sha.sh` default target `origin/main` → **MATCH** (`deployed = target = manifest = 8743e32…45be`, HTTP 200).
- After the re-point I re-verified on `8743e32`: parity samples (item/quest/npc/faction/vendor/spell/zone = OK), ask API/HTML behaviour, `/item-sets/1` copy + drawer count, density 13/13, prod DB `oracle_v2` counts + reprohash. The MISMATCH latch `.heal-drift` = `5d2286f != 5f73566` is the expected pre-finalisation snapshot (heal clears on next tick); no drift at close.

**Data provenance (production DB `oracle_v2`, re-measured read-only):**
- Entities **105,039** · statements **573,612** · qualifiers **5,560** · 13 kinds; single `target_build` = `1.60.1.71619`.
- **Reprohash** `32c12b4c5dfab0533e597772db5b9f8036b9afe02a341cdb367f4d281d3e2530` (`go run ./cmd/reprohash --dsn "dbname=oracle_v2 …"`) = `head/README.md` canonical hash. **PASS**.
- Manifest: `build.version 1.60.1.71619`, `build.build_key null`, `build.source statement-model`, `hotfix.status not_recorded`, `export.statement_count 573612`, `code.source env`; release block `v2026.12.3`, `matches_served: false`, `mismatched: []` (honest unattested state — see Evidence notes).
- Held diff artifact sha256 `7d53ae4b…` == release diff pin (detail `served_check`: diff `match`, build `unverified`, 5 layer pins `not_checked`; `ok:false`, 1 of 7 match, page copy explains).

## Verdict: **REFUSED** — 8 RED, 2 YELLOW. The rebase QA gate is NOT GREEN.

The product is genuinely a Go+PG head at `:8123` (no Python *process* serving `:8123`; Python unit stopped+disabled; all Go tests + 302-row ask eval green), and **value parity between page, `v_field_provenance` and API is clean on 47 sampled record pages (8 kinds) plus 12 item-set/dungeon pages and all 10 conflict classes**. But Q1 has **zero tolerance for provenance REDs**, and the rebased head has several: the statement model mislabels 27.7% of statements' layer/build, the ask engine still reads legacy held SQLite (including a stale 1.60.1.71542 client export) at runtime and leaks file descriptors, the free ask API contradicts itself on 105/302 eval intents with the typed views stubbed and their eval columns never asserted, 35,600 double-encoded JSONB arrays make two published reputation endpoints silently return zero, and two record-page classes lost their per-field provenance drawers. The 19:38 zero-Python condition is met on `:8123` today but is not durable (watchdog restarts the Python unit; Python icon sidecar enabled+running).

---

## 1. Zero-Python audit (19:38 amendment condition)

| Check | Evidence at 8743e32 | Result |
|---|---|---|
| `:8123` listener / process | `ss`: `notthott-go` pid 3831412 `serve --addr 0.0.0.0:8123 --dsn "dbname=oracle_v2 …"`; `ps`: no python on 8123 | PASS |
| `notthott-go.service` | enabled, active; `ExecStart=/home/ian/notthott-serve/go-bin/notthott-go …`; `WorkingDirectory=/home/ian/notthott-serve/deploy/head`; `EnvironmentFile=deploy.env` | PASS |
| `notthott-serve.service` (Python head) | disabled, stopped (unit + 7 drop-ins kept for rollback) | PASS (today) |
| Running process binary | sha256 `d5075e9e…1b53`; `go version -m` Go 1.27.1 build of `head/cmd/notthott`; `CGO_ENABLED=1` | PASS |
| `head/` module | no `.py` files; only `exec.Command` in non-test Go is `git` (questie) — no Python invocation | PASS |
| CLI / importers / loader | Go `notthott` subcommands (16), `cmd/oracle2load`, `cmd/reprohash`; pipeline packages Go; `toolkit/oracle2` absent | PASS |
| `deploy.sh` | pinned Go build (`go mod verify`, `GOFLAGS=-mod=readonly`), stops Python unit, restarts `notthott-go`; python3 only used for smoke JSON parsing (ops tooling, not product path) | PASS |
| **Watchdog `heal.sh` (cron `notthott-servers-heal`, every 5 m, enabled)** | on `:8123` unhealthy: `systemctl --user restart notthott-serve.service` → **restarts the Python head** (disabled ≠ un-restartable); identical copy at `~/.hermes/scripts/notthott-heal.sh` | **RED-8** |
| **`notthott-icons.service`** | enabled + active: `/usr/bin/python3 /home/ian/notthott-icons/serve.py 8125` (pid 2425). Go head serves `/icons/*` itself (`--icons-dir`, 200 image/png); pages/tooltips have zero `8125` references | **RED-8** |

## 2. Semantic contract (attached) — gate by gate

| # | Contract clause | Evidence | Result |
|---|---|---|---|
| 1 | **Value parity** (page ↔ v_field_provenance ↔ API) | 47 live record pages sampled across item/quest/npc/object/spell/zone/faction/vendor (4 non-existent ids returned 404, excluded; 7 re-pointed on 8743e32) + 12 item-set/dungeon pages + all 10 conflict-bearing property classes: drawer raw == `value_json::text`, API field == DB preferred value, API provenance layer/source/build == DB row, displayed values parse-equal to API/DB. 0 value mismatches. | **PASS** (values) |
| 2 | **Provenance present and correct** (per-field layer/source/build; conflicts render both values with rank evidence; empty≠missing) | Conflicts: all 10 classes render `conflict (2)` + both statements + rank/layer/src/build (`quest/5 reputation_rewards`, `item/10057 name`, `npc/11560 name`, `object/165618 name`, quest level/money/objective_text/title/typed_objectives/zone). Empty≠missing: `empty — present, no text` vs `not in export` verified (`spell/1`, `npc/3`). Conflict ledger parity vs held oracle v1.4: 5,560 = 5,560, all 16 (kind,property) rows exact. **BUT** the layer/build labels are wrong in the DB itself (RED-1, 158,835 statements; 3,747/5,560 qualifiers contradict; live drawer self-contradicts) and item-set/dungeon pages have no per-field provenance (RED-6); API hides conflicts (RED-7). | **FAIL** |
| 3 | **House conventions** (`[Name]` links, icons in lists, client-text escapes, JS-off) | `[Name]` on every record link sampled (quest/5, zones/44, item-sets, faction parent, lists 50/50 bracketed); `$b$b` → line breaks while `$n` personalization kept literal (quest/1014), raw kept in drawer; JS-off: raw HTML carries records/search results/ask answers/zone pins/diff rows (11 routes). Icons: `/items` 50 imgs + item hero ✓; `/spells`, `/item-sets` lists 0 imgs, spell/item-set records 0 imgs despite 33,065/520 `icon_id` statements (YELLOW-2). | **PARTIAL** (YELLOW-2) |
| 4 | **Density budget** | `toolkit/scripts/density_budget.py --base https://notthott.weedlun.me --budget toolkit/density-budget.json` (budget from deployed sha): **ok=true, breaches=[], 13/13 rows** (`/` 199/235, `/quests/5` 241/487, `/items/19019` 175/440, `/zones/44` 428/800 map 16/600, `/vendors/66` 482/665, `/diff` 238/800, `/data-releases` 183/800, …). | **PASS** |
| 5 | **API contract** (openapi.yaml authored; 33 contract tests pass unchanged) | `go test ./internal/surfaces/apiv1` PASS; 33 ported contract tests ok; served `/api/v1/openapi.json` == `head/internal/surfaces/apiv1/openapi.json` == `toolkit/openapi.yaml` (ruby YAML/JSON deep-equal, 30 paths). **BUT** the fixture suite does not exercise live PG: live API defects R-4/R-5/R-6/R-7 run outside its coverage. | **PASS (suite) / live defects** |
| 6 | **Ask eval** (CSVs pass; add rows never loosen) | `NOTTHOTT_DSN=…oracle_v2_v6_verify go test ./internal/askengine -run TestAskEvalAll302Live` → **302/302 pass**; CSV set = 302 data rows in 11 files (contract text says 312 — stale count, note). **BUT** `checkEvalRow` never asserts the `expected_view_*` columns carried by 46 rows (e.g. `where is Chef Grual?` expects zone 10 / uimap 1431 / focus npc 272 / pin_count 1; live engine returns `view:{"kind":"map"}`) → the pass overclaims (RED-4). | **FAIL (overclaim)** |
| 7 | **Data reproducibility** (one hash gate) | Reprohash on prod `oracle_v2` = `32c12b4c…` (canonical `head/README.md`). **BUT** ask paths serve from held SQLite files outside this hash (RED-2). | **PASS (DB) / split** |

## 3. Five wedges spot-check

| Wedge | State on 8743e32 | Result |
|---|---|---|
| 1. Provenance-first synthesis | Drawers + conflicts + ledger on all record pages with drawers; but layer/build labels wrong (RED-1), item-set/dungeon no drawers (RED-6), API hides conflicts (RED-7). | **FAIL** |
| 2. Deterministic ask with graphics (`area`, `locate`, `chain`, `route`) | Engine answers (302/302) but: API returns answered+"More detail needed"+view null for 105/302 intents (RED-4); HTML dumps Go pointers for vendor/dungeon-level answers (RED-5); typed views are stubs and no map/pin/DAG/route graphics render (svg=0, zone-pin=0 on locate/chain/route/area), eval never checks view columns (RED-4). | **FAIL** |
| 3. Open diff + data-release | `/diff` (verdict counts: Items 6,668 new / 5,805 era / 3,390 changed / 15,247 unchanged; 9 details drawers), `/api/v1/diff`, `/api/v1/diff/item`; `/data-releases` index 3 releases, detail v2026.12.3 honest `1 of 7 match; 6 could not be verified`, diff pin `match`; bad ids → 400/404 explicit. | **PASS** |
| 4. Free API + embeds | `/api/v1/*` CORS `*`, no keys/cookies, 30-path openapi; `/embed`, `/embed/tooltips.js` (8,777 B, 5 kinds, data-notthott, honest not-found line), same-origin fetch. Exceptions: ask API (RED-4), reputation quests endpoints empty (R-5), NUL search 503 (Y-2). | **PARTIAL / FAIL via ask** |
| 5. Map-first zones | `/zones/44`: SSR map art `<img>` + inline `<svg>` + 4 `.zone-pin` (matches DB: 4 vendor `positions` on UiMap 1433; no dungeon entrance on 1433), deep URL, layer/attribution line, "no spawn layer is in the statement model" gap; 45 quests linked; JS-off complete. Pins one per vendor entity = DB rows. | **PASS** |

## 4. Tickets (10 max; 8 RED, 2 YELLOW)

### RED-1 — Provenance labels lie: 158,835 world-sourced statements stamped `layer=client` / `build=1.60.1.71619`; 3,747/5,560 conflict qualifiers contradict the winner row; live drawer contradicts itself
- **See:** live `https://notthott.weedlun.me/quests/5` drawer for Reputation rewards → `[normal] layer=client source=world:questie build=1.60.1.71619 value="[{…}]"` … `[normal] layer=world:polestar build=1.60.1.71619 value="[[72,25]]" conflict with layer="world:questie"` (the winner is labelled `client` and the same drawer says the conflict is with `world:questie`). Same pattern on `npc/11560` (`Centaur Spectre` — `layer=client source=world:questie`), `quest/240`, etc.
- **Measured (`oracle_v2`):**
  - `select count(*) from statements where layer='client' and source like 'world:%'` → **158,835** of 573,612 (**27.7%**): `world:polestar` 71,098, `world:questie` 65,592, `world:eglink` 22,145. Every one has `target_build=1.60.1.71619`.
  - All 573,612 statements carry `target_build=1.60.1.71619` (1 distinct value), while the pinned release index attests `world` (questie) artifact target `1.60.1.69893`, `eglink` `1.60.1.71542`, `annot` `1.60.1.71542`. So 60 `annot:cjber` rows, 2,786 `world:questie`, 2,597 `world:polestar`, 1,652 `world:eglink` + the 158,835 `client`-labelled world rows are stamped with the wrong layer build.
  - Conflict ledger (`qualifiers` `conflict_with_layer`) vs the winning row: **3,747 of 5,560 (67.4%)** `chosen_layer` ≠ the winner statement's own `layer` column (e.g. `quest:5:reputation_rewards:c1` qualifier `"world:questie"` vs winner row `layer=client`).
- **Cause (code-verified):** `head/internal/pipeline/oracle/oracle.go:64-88` `addBase` hardcodes `Layer: "client"` and `TargetBuild: b.targetBuild` even though every importer defines its layer constant (`questie.Layer="world:questie"`, `polestar.Layer="world:polestar"`, `eglink.Layer="world:eglink"`, `cjber.Layer="annot:cjber"`, `eglink/foreverdb…`). `head/internal/oracle2/schema.sql` itself documents `layer -- client | world:questie | world:polestar | …`.
- **Expected vs actual:** a `world:questie` value must carry `layer=world:questie` and the world layer's pinned build (`1.60.1.69893`), and conflict qualifiers must agree with the winner row. Actual: `layer=client`, `1.60.1.71619`, qualifier contradiction. Violates "build namespaces never mix" and the trustworthy claim (a false provenance sentence on 27.7% of statements).
- **Fix routing:** code + data (`oracle.go addBase` to use the source layer + per-layer build pin; rebuild cookbook → new reprohash). Affects every record page + API provenance block.

### RED-2 — Ask engine still serves from legacy held SQLite at runtime, including a stale **1.60.1.71542** client export; cross-surface conflict count disagrees (612 vs 658)
- **Direct evidence (running process pid 3831412, `/proc/3831412/fd`):** open handles to
  `/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite`, `/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite`, `/home/ian/notthott-data/rare-annotation-c739c0ab.sqlite`, **`/home/ian/notthott-data/wowf-1.60.1.71542.sqlite`** (the 152 MB client export — `_meta.build_version 1.60.1.71542`, `build_key 8974db196b2e67b4609f41ce1a88f552`, exported 2026-12-22) — 38 FDs per file at count time.
- **Code:** `head/internal/askengine/held.go:24-27` hardcoded defaults (`defaultClientPath = …wowf-1.60.1.71542.sqlite`, `defaultHeldOraclePath`, `defaultWorldPath`, `defaultRarePath`); none is in `deploy.env`; `openHeldLayers()` opens all four read-only on demand.
- **Contradiction this produces:** `Stormwind reputation` on `/ask` (HTML) → `partial reputation Stormwind (reputation #72) conflict_count 612 rep_quest_count 700`; `/api/v1/factions/72` → `rep_quest_count 700, conflict_quest_count 658`; SQL truth on `oracle_v2` = **700 quests, 658 conflicts**. The ask number comes from `oracle-v1.4-2026-12-23.sqlite`/`oracle_conflicts` with a different rule (`intents_held.go:229-274`), the record number from PG. Two live surfaces disagree on the same named count.
- **Why it is a provenance defect:** the deployed build is 1.60.1.71619 and the pinned client artifact is `wowf-1.60.1.71619.sqlite` (`build_key 2544a6cb…`); the ask engine reads the **71542** client export (build_key `8974db…`) and labels its output `build: 1.60.1.71619`. The "provenance lives in the DB — renderers render rows" contract is only true for record pages; ask intents (map_locate/area/route/chain/rank/reputation/held drops…) read held SQLite outside the reprohash gate.
- **Fix routing:** code (move remaining held values into PG statement layers, or at minimum pin the client export to 1.60.1.71619 and surface the source layer/build in the answer envelope) + ops (deploy.env pins). Rebuild + reprohash.

### RED-3 — File-descriptor leak in the public `/api/v1/ask` path (+8 / +16 / +48 FDs per request)
- **Measured on pid 3831412:**
  - before/after 6 × `GET /api/v1/ask?q=where is Chef Grual?`: sqlite FDs **104 → 152** (+48; 8/request), total FDs 118 → 166.
  - `what is the item level of Worn Shortsword?` (item.fact): **+8**; `What quests are in Duskwood?` (area): **+16**; `what chain leads to quest 240` (chain): **+48**; `/api/v1/search` **+0**.
  - after probing: 238 open FDs, 152 sqlite (38 × 4 files); `Max open files 524288`.
- **Cause:** `openHeldLayers()` constructs a fresh `heldLayers` (with its own `sync.Once`) per call and `openReadOnlySQLite` opens each of 4 SQLite files; nothing closes them (`held.go:52-97`). Chain/area call it several times per request.
- **Impact:** unauthenticated public endpoint; ~10k–60k ask requests (or a single loop) exhaust the FD table → `EMFILE`, `database unavailable` 503s until restart. Expected: fixed pool, close on shutdown, O(1) FDs.
- **Fix routing:** code.

### RED-4 — Wedge 2 ask surface is non-conforming in four linked ways: API contradictions, pointer-dump HTML, stub views without graphics, eval harness ignoring `expected_view_*`
- **(a) API `/api/v1/ask` contradicts itself on 105/302 eval intents.** Live: `GET /api/v1/ask?q=who sells coarse thread` → `status:"answered", intent:"vendors.sold_by", main:"More detail needed", body:"The query could not be answered as asked; rephrase with a clearer entity or comparison.", view:null` — while `/ask?q=…` renders the real answer (`answered vendors.sold_by [Coarse Thread] (item #2320) …`). Same for `where is Jitters`, `what level should I be for Uldaman`, `What quests are in Duskwood?`, `how much is the flight…`, `what chain leads to quest 240`, `Stormwind reputation`. Counted from the eval CSVs: **105 of 302 rows** across 12 answered intents (`area` 19, `map_locate` 14, `chain` 12, `dungeon.level` 11, `route_flight` 10, `npc.rare` 9, `item.sources` 8, `reputation` 7, `vendors.sold_by` 6, `item_set` 4, `diff` 2, `trainers.taught_by` 2, `unknown` 1); `buildAskEnvelope` only handles compare/rank/fact (`apiv1/ask_api.go:330-344` default → `clarifyAskView`) and never assigns `env.View` (`View: nil` at :280). Verified at `5d2286f` and again at `8743e32`.
- **(b) HTML `/ask` dumps Go internals + heap pointers.** `who sells coarse thread` → field rows with `map[client_buy_price:0x96f968b84d8 costs:map[5:10] href: name:Tharryn Bouden npc_id:66 price_key5_match:0x96f968b84e0 stack:0x96f968b84c8]`; `what level should I be for Uldaman` → `group_finder_activities [{807 0x96f9819aa90 Normal …}]`. Pointer addresses change per process/request → non-deterministic output (violates deterministic-ask) and unreadable. Cause: `formatFieldVal` = `fmt.Sprintf("%v", v)` on nested maps/slices (`surfaces/ask/ask.go:51-56` rendered through `ask.templ` FieldPairs).
- **(c) Typed views are stubs and no graphics render.** `go run ./cmd/notthott ask … "where is Chef Grual?"` → `view:{"kind":"map"}` only (CSV expects `expected_view_mode locate`, `zone 10`, `uimap 1431`, `focus npc 272`, `pin_count 1`; `what do I kill for quest 9` expects pins 36). `what chain leads to quest 240` → `view:{"kind":"chain","focus_id":240,"quest_ids":[5,93,163,240]}` (CSV expects node_count 3 / edge_count 2 / gaps). `route_flight` → `path_id 13, node_count 2, edge_count 1`, no `path_points 62`, no `uimap_id 1415`. HTML `/ask` for locate/chain/route/npc.rare renders **no** `<svg>`, no `.zone-pin`, no map/DAG/route markup (only `area` renders Zone + Rows table); chain entity name is `[(name not available)]` for quest 240 though PG has title "Return to Jitters".
- **(d) Eval harness never asserts view expectations.** `head/internal/askengine/eval_test.go checkEvalRow` checks status/intent/entity_id/candidates/value/reason/event only — **none** of `expected_view_kind/mode/zone_id/uimap_id/focus_kind/focus_id/pin_count/path_id/path_points/node_count/edge_count/gap_codes/truncated` that 46 CSV rows carry. `TestAskEvalAll302Live` therefore reports 302/302 while view expectations are unmet. ("add rows never loosen" — the columns exist but are not checked.)
- **Fix routing:** code (`apiv1/ask_api.go`, `surfaces/ask/ask.go`+`ask.templ`, `askengine` view builders for map/chain/route/rare/area, `eval_test.go` to assert expected_view_*; then re-run eval — expect red until views are built).

### RED-5 — Double-encoded JSONB arrays (35,600 statements) make `/api/v1/factions/{id}/quests` and `/api/v1/reputation?view=quests` silently return zero
- **Live:** `GET /api/v1/factions/72/quests?page=1` → `{"faction_id":72,"page":1,"page_size":50,"pages":0,"rows":[],"total":0}` while `/api/v1/factions/72` says `rep_quest_count: 700`; `GET /api/v1/reputation?view=quests` → `total:0, rows:[]` while `/reputation` header says "253 factions · **2,644** quests carry a reputation-reward list". DB truth: 700 quests reward faction 72 (658 with conflicts); 2,644 quests carry a rep list.
- **Cause:** `v_field_provenance.value_json` for quest array fields is a JSON **string** containing an array (`jsonb_typeof = 'string'`): `reputation_rewards` 2,644, `givers` 5,889, `finishers` 5,981, `typed_objectives` 5,438, `prereq` 3,412, `quest_ids` 6,726, `item_rewards` 1,896 (+ `chance` 395, `giver_npcs` 24, `quest_links` 23, …) — **35,600** statements; only 2,418 statements have a real JSONB array/object. `queryQuestRepProjections` filters `jsonb_typeof(q.value_json) = 'array'` (`oracle2/apiv1_queries.go:352`) → every row excluded; the endpoints return an empty 200 (looks like a real zero). Same pattern at `surfaces_b.go:480` and `:1103`.
- **Expected vs actual:** the API must list the 700/2,644 records (or return an explicit gap). Actual: silent empty, contradicting the record page's own count.
- **Fix routing:** code/data (store arrays as JSONB arrays in the statement model — CanonJSON/encoding fix + rebuild — and make the SQL tolerate both shapes), then re-run contract tests against live PG (fixture suite missed it).

### RED-6 — Semantic contract §2: item-set and dungeon record pages show no per-field provenance drawer; item-sets copy promises one that does not exist; API provenance gaps
- **Live:** `/item-sets/1` and `/dungeons/109` have **0** `prov-drawer` rows and 1 `<details>` (the nav build drawer); their "Fields & provenance" tables are Property|Value|Status only (`present`), no layer/source/build. `/item-sets/1` says: "Every row above is read from the statement model (public.v_field_provenance); **open a row for its layer/source/build provenance**." — nothing opens. Contract §2: "every record page shows per-field layer/source/build labels from the DB". API does carry provenance for item-sets (6/6) but for dungeons fields are returned without provenance: `/api/v1/dungeons/109` → `max_players`, `zone_name_source`; `129/209` → `zone_id`, `zone_name`, `zone_name_source`; `189` → `min_level`, `max_level_suggestion`, `zone_id`, `zone_name`, `zone_name_source`; `229` → `max_players`, `min_level`, `zone_name_source` (14 fields returned with no provenance entry across 6 samples).
- **Also:** dungeon page row `Suggested max level` is rendered although the API field name is `max_level_suggestion` (label→key mapping inconsistency; harmless but breaks a parity parser).
- **Fix routing:** code (`surfaces/itemsets/itemsets.templ`, `surfaces/dungeons/dungeons.templ` add drawer; `oracle2` record provenance map emit per-field entries for derived fields or name them in `gaps`).

### RED-7 — Hidden conflicts in the API: `layers` omits conflict layers, `conflicts`/`name_conflict` never emitted
- **Live:** `/api/v1/quests/5` → `"layers":{"client":"available"}` although DB has a `layer='world:polestar'` statement for `reputation_rewards` (the page drawer shows it); no `conflicts` key (openapi `RecordBase.conflicts`: "Present when a secondary source disagrees with the client source"); `/api/v1/npcs/11560` → `layers":{"client":"available"}`, no `name_conflict` though `client` vs `world:polestar` names differ and description says "including name_conflict"; `/api/v1/objects/{id}` same.
- **Scope:** 4,851 distinct entities have conflict qualifiers (5,560 conflicts, all 16 kind/property classes). `observedLayers` is computed from preferred-only rows (`provLayer` on `FieldProvenance` rows) so every losing layer is dropped; API consumers cannot see that a value is contested.
- **Fix routing:** code (`apiv1` record serializer: derive layers from all statements incl. conflict rows; emit `conflicts` entries and `name_conflict` per openapi; page already renders both values).

### RED-8 — Zero-Python condition is not durable: the 5-minute watchdog restarts the Python head; Python icon sidecar is enabled and running
- **Live:** cron `notthott-servers-heal` (every 5m, enabled, `~/.hermes/scripts/notthott-heal.sh`, identical to `/home/ian/notthott-serve/heal.sh`) — on `:8123` health failure → `systemctl --user restart notthott-serve.service` (the Python head; unit + 7 drop-ins intact; disabled only affects boot). Any Go flap silently flips `:8123` back to Python. `notthott-icons.service` — enabled + active: `/usr/bin/python3 /home/ian/notthott-icons/serve.py 8125` (Python http.server), while `/icons/*` is served same-origin by the Go head and no page references `:8125` (0 hits).
- **Expected:** a failed Go head must be restarted as Go (`notthott-go.service`); no enabled Python serving unit in the deployment (icon sidecar retired/disabled; Go `--icons-dir` already serves them).
- **Fix routing:** ops (heal.sh + cron copy; disable/retire `notthott-icons.service`; keep `notthott-serve.service` only as a manual rollback path documented in DEPLOY-NOTES).

### YELLOW-1 — Impeccable detector non-clean: 745 findings / 50 scans (711 warning, 34 advisory), zero pages clean at both widths
- Detector `impeccable 4.13.20` (TMPDIR=/tmp/imp-tmp), 25 routes × 1440×900 + 390×844: `/` 1+1 (`italic-serif-display`: `h1.hero-h.text-4xl` "Don't search. Ask." 48px italic Georgia — **warning**; + straggler), `/factions/72` **676** warnings (10px `badge-xs` "ledger conflict"/"Not in this client export" on 676 rows), `/dungeons/109` 14+1 (12 `undersized-ui-text` "present" badges + 2 line-length), `/item-sets/1` 8+3 (6 undersized + 2 line-length), `/data-releases/v2026.12.3` 4+5 (4 undersized "unverified"/"not recorded"), `/coverage` 3+2 (line-length), `/vendors/66` 1+1 (line-length), `/items/19019` 1+2 (unbalanced-heading), 34 straggler advisories (mostly footer disclaimer `p.disclaimer`).
- Previous rounds signed detector **0**; the Tailwind/daisyUI rebuild introduced `badge-xs` 10px functional text and the italic-serif hero (pre-existing visual language, but detector-clean was a gate). Fix routing: UI polish code (CSS class/typography), or a dated disposition ruling for the hero face.

### YELLOW-2 — House conventions / feature gaps: spell & item-set icons not rendered; `/trainers/{id}` renders NPC detail; NUL query → 503
- **Icons**: `/spells` (40 rows) and `/item-sets` (50 rows) render **0** `<img>`; `/spells/116` and `/item-sets/1` render 0 imgs though `icon_id` statements exist (33,065 spells; 520 item sets) and `/items`/`/items/19019` render 50/1 (`/icons/<id>.png` 200). Pre-rebase parity rows D1-1/D1-2 landed these; contract §3 "icons in lists".
- **Trainer page**: `/trainers/198` renders the NPC record (Name/Subname/Level/Zone fields table) while `/api/v1/trainers/198` carries `class_trainer` (158 MAGE spells, fees/levels), `annotations`, `trainer_sets`, `recorded`, `attribution`; the index advertises "services and positions".
- **Search NUL**: `GET /api/v1/search?q=%00` → HTTP 503 `{"error":"unavailable","detail":"database unavailable"}` (DB is fine; a malformed query error is reported as DB down — misleads ops; `%01`/`%7F` → 200 empty). `/search?q=%00` → 200 with NUL in `<title>`. Expected 400 invalid query.
- **Fix routing:** code (browse/record templates; trainers route→trainer surface; search query validation 400).

---

## 5. Evidence notes (not defects — recorded as-is per convention)

- **`release.matches_served: false` / `mismatched: []`** and `served_check` `build unverified` + 5 layers `not_checked` (diff `match`, 1/7). Per §17 E2 ruling this is the honest incomplete state ("cannot confirm" ≠ "confirmed different"), and the `/data-releases/v2026.12.3` page explains it inline. **Not drift**, flagged per operator note. Consequence noted in Y-5 below.
- **Build/hotfix pins**: manifest `build.build_key: null`, `hotfix.status: "not_recorded"`, no `exported_at`; the PG statement model does not carry the client `build_key` (2544a6cb…) or dbcache sha. Labels are honest ("not_recorded"), but the served build cannot be pin-verified against the release index until the model carries them (YELLOW-5 below).
- **`code.sha` source**: manifest `code.source: "env"` (deploy.env `NOTTHOTT_CODE_SHA`), not `"git"`; `DEPLOY-NOTES` says "source deploy" (doc nit, WHITE). At interim `5d2286f`, `resolveCodeBlock` derived sha from `runtime.Caller` build path `git rev-parse HEAD` in an orchestrator scratch worktree — fragile; fixed by env injection on 8743e32 (no action).
- **Ask eval count wording**: semantic-contract text says "312 expectations"; CSV set on disk = **302** data rows (11 files). The strict test asserts 302/302. Recorded as a contract-doc precision note.
- **Link sweep**: 1,613 unique internal `href`s collected from 29 walked pages → **1,611 × 200**, 2 × 404: `/items/999999999` (intentional unknown-id example on `/embed`) and `/spells/43` (a `/diff` "Only in Era" row; 404 page says "spell 43 not available" — honest, no Forever record). No broken links beyond examples.
- **404 / bad-input surfaces**: unknown ids → HTML 404 with honest "not available" page + JSON 404 with `availability:not_available` + gap token; `/items/abc` 400; search `limit` bounds 400 `limit_exceeds_max`/`limit_out_of_range`/`invalid_limit`; data-releases page 0/99/101 → 400/404 explicit; `/api/v1/diff/bogus` 400 listing valid kinds; ask blank → 400 `query_required`; `/api/v1/ask?q=%00` → 200 not_found.
- **XSS**: HTML `/search` and `/ask` escape `<script>` payloads (`&lt;script&gt;`); API JSON echoes the literal text inside `application/json` (JSON encoding, no HTML context) — acceptable, noted.
- **Search**: 19–31 ms public latency (sub-100 ms); ordering exact-ID first (`19019` → item 19019 before object 19019), exact name then prefix/substring (`thunderfury` → 19019, 289294, DEPRECATED 17802, then Thunder Ale…); `capped`/`limit` envelope present. Ask latency 88–388 ms (chain 320 ms, miss 388 ms) — watch, not ticketed.
- **Conflict classes**: all 10 sampled conflict-bearing (kind,property) classes re-verified live: page badge `conflict (2)`, both values, rank/layer/source/build shown, no hidden values; ledger 5,560 == held oracle v1.4 (all 16 rows exact) — the ledger itself is complete; the labels on it are wrong (RED-1).
- **Yellowbrick-5 (build pin completeness, wording only):** manifest `build.build_key null`, `hotfix not_recorded`, no `exported_at`; release `matches_served:false` is therefore unverified, not matched. Fix: carry client build_key + dbcache sha into the PG meta/statement model. (Counted as evidence note + this YELLOW; not a ticket slot.)

## 6. Checks run (receipts)

- **Gate**: `check-sha.sh` 5d2286f (interim) MATCH; `check-sha.sh` default + explicit 8743e32 MATCH at 15:04 and 15:15 UTC.
- **Go**: `go build ./...` PASS; `go vet ./...` PASS; `go test ./...` with `NOTTHOTT_DSN=dbname=oracle_v2_v6_verify` PASS (all packages); `TestAskEvalAll302Live` → `total=302 pass=302 fail=0` (80.7 s); `./internal/surfaces/apiv1` 33 contract tests PASS.
- **Reprohash**: `oracle_v2` = `32c12b4c…` (105,039 / 573,612 / 5,560); `oracle_v2_v6_verify` = same hash.
- **Parity**: `parity_probe.py` on 47 record pages + 12 item-set/dungeon pages + 10 conflict classes → 0 value mismatches; `sweep.py`; API fields/provenance vs `v_field_provenance`.
- **Density**: 13/13 ok (`density.json`); **Impeccable**: 50 scans, 745 findings (`imp_*.json`); **links**: 1,613 checked / 1,611 200; **JS-off**: 11 routes content in raw HTML.
- **DB probes**: `oracle_v2` counts, layer/source/target_build cross-tabs, qualifier-vs-winner layer join, `jsonb_typeof` census, held oracle v1.4 vs PG conflict ledger diff.
- **Process**: `/proc/3831412/fd` before/after ask requests; `systemctl --user` unit states; `~/.hermes/cron/jobs.json` (`notthott-servers-heal` enabled, 5 m).
- **Repo**: `git diff --stat 5d2286f 8743e32`; openapi YAML↔JSON deep-equal (30 paths); code citations `oracle.go:64-88`, `held.go:24-27,52-97`, `apiv1/ask_api.go:280,330-344`, `surfaces/ask/ask.go:51-56`, `oracle2/apiv1_queries.go:352`, `surfaces_b.go:480,1103`, `askengine/eval_test.go checkEvalRow`, `intents_held.go:229-274`.

## 7. GREEN ideas worth stealing / praise

- **Honest empty-state vocabulary** (`empty — present, no text` vs `not in export` vs `not recorded`, raw value kept in drawer; "no spawn layer is in the statement model") — the best part of the rebuild; keep it.
- **Data-release "cannot confirm" copy** (`1 of 7 match; 6 could not be verified`, per-row reason) is exactly the right shape for incomplete pins.
- **Conflict ledger completeness** (5,560/5,560 vs held oracle) and **deterministic search ordering** (exact-ID first, DEPRECATED last, 19–31 ms) are solid.
- Release verdict for this round: **REFUSED** — feature work should NOT resume until the 8 REDs are closed and a fresh round re-attacks the new deployed sha (reprohash will change for RED-1/RED-2/RED-5 rebuilds; re-point the gate header to the new sha).
