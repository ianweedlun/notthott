# Ask dungeon view kinds in OpenAPI — issue #379 (QA-79 RED)

Date: 2026-12-27
Base: `c0ffda662878ca71f165d220c6e4f9d10afcd5536bda6fd7e2a15064bd6843ce` (deployed prod; `check-sha.sh` MATCH, build `1.60.1.71619`, key `2544a6cbf19971cf97258bcc87b3285c`).
Scope: `head/internal/surfaces/apiv1/openapi.json` only (plus this evidence record and `scripts/verify_ask_dungeon_openapi.sh`).

## Defect

`/api/v1/ask` returns three typed dungeon views whose `view.kind` values —
`dungeon_bosses`, `dungeon_entrance`, `dungeon_overview` (emitted by
`head/internal/askengine/dungeon_overview.go:209,270,326`) — had no branch in
`AskResult.properties.view.anyOf`. `AskDungeonView` allowed only
`enum: ["dungeon_level"]`, so all three live payloads failed Draft202012
validation against both the repo and served `openapi.json`.

## Chosen schema shape: separate typed view schemas (not enum widening)

`AskDungeonView` (kind `dungeon_level`) was left untouched. Three new view
schemas were added to `AskResult.properties.view.anyOf`, each with its own
typed row item schema:

- `AskDungeonBossesView` (`kind: dungeon_bosses`) → `AskDungeonBossRow`
- `AskDungeonEntranceView` (`kind: dungeon_entrance`) → `AskDungeonEntranceRow`
- `AskDungeonOverviewView` (`kind: dungeon_overview`) → `AskDungeonOverviewRow`

Why separate schemas rather than widening `AskDungeonView.enum`: the four
kinds do not share a row shape. `dungeon_level` rows carry
`group_finder_activities`; `dungeon_bosses` rows carry encounter/NPC match
fields; `dungeon_entrance` and `dungeon_overview` rows are keyed on zone/level
and entrance coordinates. Widening the enum with an untyped `rows` item object
would have declared the kinds without describing what they actually emit.
Separate branches with typed rows mirror how `AskAreaView`/`AskReputationView`
declare their typing and give the tightest honest constraints: required
envelope fields (`kind`, `alt`, `rows`, `total_matching`, `cap`, `truncated`,
`gaps`, `provenance`), per-kind `kind` enum, typed `gaps` (`code` required,
`count` integer|null), and typed row items with only fields the pipeline
actually emits (optional keys are documented as optional, never required).

`AskResult.properties.view.anyOf` branch count: **13 → 16** (12 `Ask*View`
refs + `null` → 15 refs + `null`).

## Per-kind row fields measured from live payloads (read-only GET, :8123)

Captured from the deployed base for the three issue queries and `dungeon_level`:

| kind | query | rows | row fields (live) |
|---|---|---:|---|
| `dungeon_bosses` | `Who are the bosses in Deadmines?` | 8 | `encounter_id` int, `name` str, `match` (`""` \| `derived_name_match`), `derived` bool, `boss_npc_id` int\|null, `boss_npc_name` str\|null, `npc_href` str, `note` str |
| `dungeon_entrance` | `Where is the entrance to Deadmines?` | 1 | `name` str, `zone_name` str\|null, `zone_status` `zone_not_recorded`, `min_level` int, `max_level_suggestion` int, `ui_map` int, `x` number, `y` number, `x_percent` number, `y_percent` number, `entrance_source` str |
| `dungeon_overview` | `Dungeon Deadmines` | 1 | `name` str, `instance_type` str, `encounter_count` int, `derived_match_count` int, `no_npc_match_count` int, `min_level` int, `max_level_suggestion` int, `max_players` int, `zone_name` str\|null, `zone_status` `zone_not_recorded`, `entrance_ui_map` int, `entrance_x` number, `entrance_y` number |
| `dungeon_level` | `What level is Deadmines?` | 1 | `name`, `instance_type`, `min_level`, `max_level_suggestion`, `max_players`, `group_finder_activities` (array) — existing `AskDungeonView`, unchanged |

Row-shape variability taken from `dungeon_overview.go` (not just Deadmines):
`min_level`/`max_level_suggestion`/`max_players` appear only when recorded;
entrance/map keys appear only when an entrance is recorded; `zone_name` is
always present (null with `zone_status: zone_not_recorded` when not recorded);
`zone_status` appears only when not recorded. These keys are optional in the
row schemas; required sets are `["encounter_id","name","match","derived","boss_npc_id","boss_npc_name","npc_href","note"]`
(bosses), `["name","zone_name"]` (entrance) and
`["name","instance_type","encounter_count","derived_match_count","no_npc_match_count","zone_name"]`
(overview). The Go `ViewPayload` envelope always emits the shared required
keys for every view.

## Validation results

Validated with Python `jsonschema` Draft202012 + `RefResolver.from_schema(spec)`
against the served `AskResult` (`{BASE}/api/v1/openapi.json`).

- Pre-fix (`EXTERNAL_BASE=http://127.0.0.1:8123`, read-only GETs): `SUMMARY pass_count=18 fail_count=5`, exit 1 —
  the 3 dungeon payloads fail (`kind` not in `AskDungeonView`), served
  `anyOf` permits none of the three kinds, and `anyOf` count is 13 (expected 16);
  17/17 regression samples pass.
- Candidate preview (`PORT=19045`): `SUMMARY pass_count=23 fail_count=0`, exit 0 —
  dungeon views 3/3 valid, 17/17 regression valid.
- Candidate preview (`PORT=19252`): `SUMMARY pass_count=23 fail_count=0`, exit 0 —
  dungeon views 3/3 valid, 17/17 regression valid.
- Regression kinds sampled (17): `dungeon_level`, `route`, `area`, `map`,
  `reputation`, `chain`, `rare`, `item_sources`, `vendors_sold_by`,
  `trainers_taught_by`, `diff`, `item_set`, `zone_level` (`zone.level`
  mode), `npc_quests` (`npc.quests_given` mode), `quest_prereq`, `quest_money`,
  `quest_rewards` — 17/17 valid against the candidate schema.
- Extra live sweep (read-only GETs on :8123): 3 views × 13 further dungeons
  (Wailing Caverns, Shadowfang Keep, Gnomeregan, Ragefire Chasm, Blackfathom
  Deeps, Razorfen Kraul, Zul'Farrak, Maraudon, Dire Maul, Molten Core,
  Onyxia's Lair, Blackwing Lair, Zul'Gurub) all validate; no row-shape
  rejection.

## Contract test

`apiv1_contract_test.go` pins the 30 paths, per-path status codes, and
`info.version` — it does not pin the schema count or `view.anyOf` count.
`openapi.json` schema count moved 127 → 130 (`AskResult.view.anyOf` 13 → 16),
so no pinned constant changed and `apiv1_contract_test.go` has 0 diff
(`contract_test_edits: []`).

## Gates

- `cd head && go build ./... && go vet ./internal/surfaces/apiv1/...`: exit 0.
- `cd head && go test -count=1 ./...`: exit 0 (all packages ok; apiv1 0.404s).
- `python3 -c "import json; json.load(open('.../openapi.json'))"`: parses (130 schemas).
- `gofmt -l`: no changed Go file (only JSON + bash changed; pre-existing
  `w7_rewards_npc_quests.go` is unformatted at base too and untouched).
- `scripts/verify_ask_dungeon_openapi.sh`: ports 19045 and 19252 both exit 0
  (23/0); `EXTERNAL_BASE` against 8123 exits 1 with fail_count=5;
  `PORT=8123`/out-of-range/non-integer/bound-port gates refuse with exit 2.
- `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"`: verdict MATCH.
- `toolkit/tests/test_doc_lint.py`: exit 0; no untracked files after cleanup.
