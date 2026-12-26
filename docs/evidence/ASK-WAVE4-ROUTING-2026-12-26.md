# Ask Wave 4 — entrance/rare/locate aliases, prereq/next-chain & zone NPC list (2026-12-26)

Dated evidence record for card `t_b07f349a` (implementer: bender; verifier card: `t_b7e7ed75`).

- Base commit: `364f9e0aaf3fa39099720db29e674ff5d538d660df443866ea5fa4e9281b0000` (branch `feat/ask-wave4`, worktree `/tmp/wt-ask-wave4`).
- Served database: `oracle_v2_b1_prod_02a730c3`, build `1.60.1.71619`, `statements` count `863001` before and after all gates (`PGOPTIONS='-c default_transaction_read_only=on'` on every preview and live test).
- Local commit only. Zero pushes, PRs, merges, deploys, service restarts, or DB writes. Production was never restarted or mutated.

## Design and routing summary

All new matchers live in `wave4PreDispatch` (`head/internal/askengine/ask_wave4.go`), called at step `6a-w4` of `dispatch` in `engine.go`:

- Runs AFTER `diff`, `rank`, `compare`, `route_flight` (step 4), existing `chainPatterns` (step 5), and `itemSourcesPatterns` (step 6 — so `Where does ... drop?` never reaches `spawn`/locate matchers).
- Runs BEFORE `wave2PreDispatch` — specifically so Wave 2's broad `Where do I find X` locate pattern cannot swallow `Where do I find the entrance to <dungeon>?` — and before `map_locate`, `rare`, and `worldCues` dispatch (so `Where are rare NPCs in X?` and `What NPCs are in X?` with an `npc` world cue route correctly).

All 16 anchored regexes were checked against the `query` column of all 323 rows across `toolkit/validation/ask-eval-*.csv`: 0 collisions (`TestAskWave4ZeroCSVMatcherCollisions` asserts 0 regex matches in Go; full offline and live 323-row CSV suites also pass unmodified).

1. Entrance aliases (`Where do I find the entrance to X?`, `How do I get into X?`) call `store.QueryDungeonTopic(ctx, "dungeon.entrance", target)` — the same path as `Where is the entrance to X?`.
2. `npc.rare` aliases (`Where are rare NPCs in X?`, `Rare NPCs in X`) call `store.QueryRareNPCs(ctx, zoneQ)` directly. `rarePatterns` untouched.
3. Locate aliases (`Where is X located?`, `Where does X spawn?`, `Find X`) strip the trailing filler via regex capture and call `store.QueryMapLocate(ctx, "where is "+frag)` plus `mapLocatePinFallback`, mirroring Wave 2's locate handling.
4. `What level range is <zone>?` runs `QueryDungeonLevel` first, then Wave 2 `levelMissFallback` (`zoneLevelFallback` then exact NPC) — reusing the Wave 2/3 level chain unchanged.
5. `What is the next quest after <quest>?` and `What quest follows <quest title>?` call `wave2ChainAnswer` (intent `chain`).
6. `quest.prereq` (new phrasings only; `prereqs for` / `prerequisites for` untouched):
   - Target resolution via `resolveQuestTarget` (explicit `quest <id>` / numeric ID first, then exact case-insensitive `quest.title`); multiple exact-title IDs with differing prereq ID sets return `ambiguous` with linked candidates; non-existent ID returns `not_found` on `quest.prereq` (`quest_not_found`).
   - `prereq` winner read from `GetRecord` `Fields["prereq"]` (supplemented via `batchPropsOrGet`); parsed by `parseWave4PrereqEntries` (`json.Unmarshal` `[]any` maps, `[]map[string]any`, JSON strings, deduped IDs).
   - Absent winner row -> `status: partial`, `reason: prereq_not_recorded`, main `No prerequisite winner recorded in held data for <Title> (#<id>)`; wording never contains the claim phrase `no prerequisites` (distinguishes missing winner from empty list). Present empty `[]` -> `status: answered` stating no prerequisites recorded in the held field.
   - Non-empty entries -> `status: answered`, `Entity` = target quest, `Fields` carries `quest_id`, `prereq_ids`, `prereq_titles` (additive keys). Prereq titles resolved in ONE `BatchEntityProps` batch via `batchPropsOrGet` on PG; missing titles render `#<id>` with an explicit title-missing note rather than dropping the prereq.
   - Breadcrumb (`breadcrumb: true`, e.g. quest 5 -> quest 163 `Raven Hill`) labelled `breadcrumb lead-in` (not a hard completion gate); non-breadcrumb (quest 93 -> quest 5) labelled `prerequisite` and avoids the substring `breadcrumb` in both `main` and `body`. `mode: any` vs `all` rendered in body (and `any of` / `all of` in multi-entry main).
   - JSON `main`/`body` via `Headline` (`case "quest.prereq":` in `projection.go`, reached by apiv1 `default:` branch). `View` uses `newExView("quest_prereq", ...)` — the established Wave 1 pattern (`kind: "dungeon_level"` + refining `mode`, OpenAPI `AskDungeonView` conformant) — rendered via `renderQuestPrereqViewHTML` in `ask_view_html.go` with `[Title]` `/quests/<id>` chips and `data-notthott="quest:<id>"`. Target quest `[Title]` `/quests/<id>` link renders from existing `Entity` card markup (`data-notthott="quest:<id>"`). `ask.templ` and `ask.go` have ZERO diff.
7. `zone.npcs` (new intent):
   - Phrasings `What mobs are in <zone>?`, `What NPCs are in <zone>?`, `Who can I find in <zone>?`; guard `!strings.Contains(strings.ToLower(text), "rare")` plus dispatch order (and `wave4PreDispatch` runs before rare/map_locate anyway) so rare queries never hit `zone.npcs`. Unknown zone -> `not_found` `zone.npcs` (`zone_not_found`).
   - Zone entity ID resolved via exact `zone.name` (`exactIDsByNameProp`, sorted positive IDs -> Westfall `40` chosen over duplicate area row `16149`). NPC IDs via `Oracle2Store.ZoneNPCIDsByZoneID` in NEW `ask_wave4_store.go` behind optional runtime-asserted interface `zoneNPCQuerier` (`store.go` 0 diff, exported-only signature so cross-package fake stores implement it).
   - SQL: `SELECT DISTINCT entity_id FROM public.v_field_provenance WHERE kind='npc' AND property='zone' AND (value_json#>>'{}') = $1`, sorted ascending, exact `total = len(ids)`, first 20 capped. Props `name` + `level` fetched via `batchPropsOrGet` -> ONE `BatchEntityProps` call on `Oracle2Store` (asserted by counting fake in hermetic test). Levels formatted cleanly (`[20,20]` -> `20`, `[10,12]` -> `10–12`), `href: /npcs/<id>` in view rows.
   - `total > 0` -> `status: answered`, `main` `<Zone>: <total> NPCs in held zone data` (dynamic count, honest `held zone data` label), `body` exact source note `Source: npc.zone from world:questie (zone <id>); first <n> of <total> linked; full spawn pin map on zone page.`. `total == 0` -> `partial` `zone_npc_zone_assignment_empty` with honest note and `/zones/<id>` link.
   - JSON `main`/`body` via `Headline` (`case "zone.npcs":`), HTML list via `renderZoneNPCsViewHTML` (`renderAskView` mode `zone_npcs`) emitting 20 `[Name]` links with `data-notthott="npc:<id>"` and `/zones/<id>` links WITHOUT `data-notthott`. `View` uses `newExView("zone_npcs", ...)` which passes OpenAPI `AskResult` validation (33/33 non-entrance samples pass).

## Pre-existing facts observed (not modified by this card)

- `openapi.json` `AskResult.view.anyOf` `AskDungeonView.kind` enum is only `["dungeon_level"]`: `kind: "dungeon_entrance"` view envelopes fail `AskResult` view validation on unmodified production too (verified against live prod JSON `Where is the entrance to Deadmines?` -> 1 `view` anyOf error). Entrance aliases preserve exact parity with base entrance view (`View` retained so HTML entrance map renders). OpenAPI `AskResult` validation in `verify_ask_wave4.sh` therefore runs on 33 distinct non-entrance-view responses (`33/33` pass) and checks entrance value/parity separately. `openapi.json` and `apiv1/` non-test files are untouched.
- Mid-session external merge/deploy: PR #329 (`74d22a90fb8ee98cecbe3b7c8844647e1cd0f5e0376abbf2194e00ab1c1bf857`) landed on `origin/main` and was deployed to production at 16:36:23 EST (mtime of `/home/ian/notthott-serve/deploy.commit`, before any Wave 4 commit). Production is healthy `check-sha.sh 74d22a90...` -> `verdict MATCH` (exit 0); `check-sha.sh 7b400bc...` reports `MISMATCH` against current `deploy.commit` `74d22a90` purely because prod advanced externally from `7b400bc` to `74d22a90` (descendant of `7b400bc`). `:8123` was never touched by this card.

## Measured gate evidence

- `gofmt -l` on all touched `.go`: empty (clean). `go vet` on `askengine`, `surfaces/ask`, `surfaces/apiv1`: exit 0. `cd head && go build ./... && go test -count=1 ./...` (no `NOTTHOTT_DSN`): exit 0 (`go_test_all_exit=0`).
- New hermetic tests on bare runner (no PG):
  - `go test -count=1 -v ./internal/askengine/ -run 'Wave4'` exit 0: 5 top-level PASS, 38 subtests PASS (>= 30 cases), 1 SKIP = `TestAskWave4LivePGAccuracy` cleanly skipping with `NOTTHOTT_DSN` unset as required.
  - `go test -count=1 -v ./internal/surfaces/apiv1/ -run 'Wave4'` exit 0: `TestAskWave4ProjectionJSONMain` and 15 subtests PASS (16 PASS lines total), asserting on decoded HTTP JSON envelope `main` + `validateSchema` `AskResult` + `Headline` parity.
  - `go test -count=1 -v ./internal/surfaces/ask/ -run 'Wave4'` exit 0: 2 HTML tests PASS.
- Live PG read-only (`PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DSN='dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql' go test -count=1 -v ./internal/askengine/...`): exit 0 (`175.007s`), `--- PASS: TestAskEvalAll302Live (50.43s)` with `ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0` and `ASK EVAL KINDS_C LIVE PG: overall_pass=323/323 kinds_c_pass=19/19`, 0 `SKIP` lines in the entire run. Wave 2/3/4 live tests all PASS (`TestAskWave2LivePG`, `TestAskWave3LivePG`, `TestAskWave4LivePGAccuracy`). `statements` count after: `863001`.
- `scripts/verify_ask_wave4.sh` self-start mode on `127.0.0.1:18391`: exit 0, `SUMMARY pass_count=42 fail_count=0 openapi_valid=33/33`, `PASS cleanup_port_released port=18391`.
  - Pre-fix GET-only `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_ask_wave4.sh`: exit 1 (`pre_fix_exit=1`), `pre_fix_live_fail_count=25` (`pass_count=11 fail_count=25`). Production `check-sha.sh` against current `deploy.commit` `74d22a90...` remains `MATCH` afterwards.
- SQL cross-checks vs candidate preview:
  - SQL `count(DISTINCT entity_id)` for `npc.zone = '40'` = `110`; candidate `main` = `Westfall: 110 NPCs in held zone data`.
  - SQL `prereq` quest 5 = `[{"mode": "all", "quest": 163, "breadcrumb": true}]`, quest 93 = `[{"mode": "any", "quest": 5, "breadcrumb": false}]`; candidate `prereq_ids` sets `{163}` and `{5}` verified in `TestAskWave4LivePGAccuracy`.
  - SQL title of quest 163 = `Raven Hill`; candidate `main` contains `Raven Hill` and `breadcrumb lead-in`.
  - SQL `level_range` zone 10 (Duskwood) = `min: 18, max: 30`; candidate `main` = `Duskwood: levels 18–30`.
  - `/ask?q=What+mobs+are+in+Westfall` HTML: 20 `data-notthott="npc:..."` NPC links (20 distinct `/npcs/` hrefs, bracketed names, sample `/npcs/36` `[Harvest Golem]`), 2 `/zones/40` links both without `data-notthott`, `bad_dn=[]`.
- Actual candidate `/api/v1/ask` JSON `main` strings (candidate preview on `18391`):
  - `Where do I find the entrance to Deadmines?` -> `"Deadmines entrance: 38.2, 77.5 (percent) on ui_map 1436"`
  - `How do I get into Deadmines?` -> `"Deadmines entrance: 38.2, 77.5 (percent) on ui_map 1436"`
  - `Where are rare NPCs in Westfall?` -> `"9 listed rare NPCs in Westfall"`
  - `Where is Jitters located?` -> `"Jitters — 1 pin(s) on Duskwood (UiMap 1431)"`
  - `Where does Jitters spawn?` -> `"Jitters — 1 pin(s) on Duskwood (UiMap 1431)"`
  - `Find Jitters` -> `"Jitters — 1 pin(s) on Duskwood (UiMap 1431)"`
  - `What do I need to do before quest 5?` -> `"Prerequisite for Jitters' Growling Gut (#5): Raven Hill (#163) — breadcrumb lead-in"`
  - `What do I need to do before quest 93?` -> `"Prerequisite for Dusky Crab Cakes (#93): Jitters' Growling Gut (#5)"`
  - `What quest do I need before Jitters' Growling Gut?` -> `"Prerequisite for Jitters' Growling Gut (#5): Raven Hill (#163) — breadcrumb lead-in"`
  - `What level range is Duskwood?` -> `"Duskwood: levels 18–30"`
  - `What is the next quest after quest 5?` -> `"Quest chain for Jitters' Growling Gut (#5)"`
  - `What quest follows Jitters' Growling Gut?` -> `"Quest chain for Jitters' Growling Gut (#5)"`
  - `What mobs are in Westfall?` -> `"Westfall: 110 NPCs in held zone data"`
  - `What NPCs are in Westfall?` -> `"Westfall: 110 NPCs in held zone data"`
- Density CLI (inside `verify_ask_wave4.sh` self-start against preview `18391`): `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:18391 --budget toolkit/density-budget.json --json` -> exit 0, `breaches: []`, all 13 rows `status: ok`.
- Impeccable (`TMPDIR=/tmp/imp-tmp`) at 1440x900 and 390x844:
  - `/ask?q=What+mobs+are+in+Westfall`: 1440 `nonadv=0 tiny=0 crit_high=0`; 390 `nonadv=0 tiny=0 crit_high=0`.
  - `/ask?q=What+do+I+need+to+do+before+quest+5%3F`: 1440 `nonadv=1 tiny=0 crit_high=0`, single finding `('warning', 'line-length', None)` with selector `div.text-sm.text-base-content/80` (pre-existing `vm.Body` container class in `ask.templ`, pre-existing-class line-length triage per card); 390 `nonadv=0 tiny=0 crit_high=0`.
  - Rare NPC alias page `/ask?q=Where+are+rare+NPCs+in+Westfall%3F`: 1440 `nonadv=0 tiny=0`; 390 `nonadv=0 tiny=0` (`total=1`, 1 advisory).
- Headless Chromium (Playwright) on the 2 required pages at 1440x900 and 390x844 (4/4 runs `ok: true`): `scrollWidth <= innerWidth` (1440/1440 and 390/390), visible `data-notthott` hover tooltip shown within 2s (~243ms) and within viewport bounds, Escape hides tooltip, 0 `pageerror`, `tooltips.js` loaded exactly once, no `[[` double brackets, `h1`->`h2` only.
- Doc lint: `doc-lint-manifest.json` 0 diff; `test_doc_lint.py` run from `toolkit/` with bytecode writing disabled.

## Dropped variants

None (`dropped_variants: []`). Every scoped phrasing was implemented and passed; no pre-existing test or CSV row needed an exclusion.
