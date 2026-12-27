# Evidence: Search Kind badges human labels (#400) — 2026-12-27

- **Task:** `t_a62b9803` (Fix #400: search results Kind badges must render human labels, never raw snake_case)
- **Base:** `2d32b23d9bc584a03f5ce494847d7eac4710d7c7fe273ca4c11f6df05962e267`
- **Branch:** `branch_a` (local commit only; never pushed, never merged, never deployed; prod `:8123` untouched)
- **Scope:** `head/internal/surfaces/search/` package only, plus `scripts/verify_search_kind_badges.sh` and this evidence file.

## Root cause and fix

`head/internal/surfaces/search/search.templ` rendered `{ h.Kind }` directly inside the Kind badge `<td><span class="badge ...">`, emitting raw machine keys such as `talent_tab`, `item_detail`, `creature_family`, `item_set`.

Fix:
- Added dedicated `searchKindBadgeLabels` map (singular, human-readable badge labels) and `searchKindBadgeLabel(k string) string` in `search_kind_labels.go`. Fallback is `titleWords(strings.ReplaceAll(k, "_", " "))` with non-empty guard (`"Record"`), so unknown kinds never emit `_` or snake_case.
- `searchKindLabels` map and `searchKindLabel` function left **byte-identical** (`git diff` on `search_kind_labels.go` shows pure insertion above `searchKindLabel`). `<option value={ k } ...>{ searchKindLabel(k) }</option>` unchanged.
- `search.templ` changed ONLY line 184 badge expression to `{ searchKindBadgeLabel(h.Kind) }`.
- Ran `/home/ian/go/bin/templ generate` from `head/` module root: `search_templ.go` diff is exactly the 2-line badge expression + column number change.

## Measured kind coverage

`psql -X "dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql"` (with `PGOPTIONS='-c default_transaction_read_only=on'`) — `SELECT DISTINCT kind FROM entities ORDER BY 1` and `statements` both returned the same 28 kinds, all covered in `searchKindBadgeLabels` (also covers `oracle2.KindOrder` and `searchKindLabels` keys):

| Raw kind key | Badge label after fix | Dropdown `searchKindLabel` (unchanged) |
|---|---|---|
| `creature_family` | `Creature family` | `Creature family` (fallback) |
| `dungeon` | `Dungeon` | `Dungeons` |
| `faction` | `Faction` | `Factions` |
| `holiday` | `Holiday` | `Holiday` |
| `item` | `Item` | `Items` |
| `item_detail` | `Item detail` | `Item detail rows` |
| `item_set` | `Item set` | `Item sets` |
| `item_source` | `Item source` | `Item Source` |
| `mount` | `Mount` | `Mount` |
| `npc` | `NPC` | `NPCs` |
| `npc_rare` | `Rare NPC` | `Rare NPC records` |
| `npc_spawn` | `NPC spawn` | `Npc Spawn` |
| `object` | `Object` | `Objects` |
| `object_spawn` | `Object spawn` | `Object spawn rows` |
| `quest` | `Quest` | `Quests` |
| `quest_relation` | `Quest relation` | `Quest Relation` |
| `race` | `Race` | `Race` |
| `reputation` | `Reputation` | `Reputation` |
| `spell` | `Spell` | `Spells` |
| `talent` | `Talent` | `Talent` |
| `talent_tab` | `Talent tab` | `Talent Tab` |
| `taxi_node` | `Flight point` | `Taxi Node` |
| `taxi_path` | `Flight path` | `Taxi flight paths` |
| `title` | `Title` | `Title` |
| `trainer_service` | `Trainer service` | `Trainer Service` |
| `vendor` | `Vendor` | `Vendor listings` |
| `zone` | `Zone` | `Zones` |
| `zone_level` | `Zone level` | `Zone Level` |

Unknown kind fallback: `some_new_kind` → `Some New Kind` (no `_`, non-empty).

## Before / after live badges on `/search?q=frostbolt`

- **Before (pre-fix prod `http://127.0.0.1:8123`):** `['item', 'mount', 'npc', 'object', 'quest', 'spell', 'talent', 'talent_tab']` (raw `talent_tab` badge count = 1).
- **After (candidate preview):** `['Item', 'Mount', 'NPC', 'Object', 'Quest', 'Spell', 'Talent', 'Talent tab']` (raw `talent_tab` count = 0, `Talent tab` count = 1).
- `/search?q=frostbolt&kind=talent_tab`: badge labels all `Talent tab`; `<option value="talent_tab" selected>` has raw `value='talent_tab'`, visible label `'Talent Tab'` (via `searchKindLabel`).
- Live diverse query labels observed in verify script:
  - `frostbolt`: `['Item', 'Mount', 'NPC', 'Object', 'Quest', 'Spell', 'Talent', 'Talent tab']`
  - `Wolf`: `['Creature family', 'Faction', 'Item', 'Mount', 'NPC', 'Quest', 'Reputation', 'Spell', 'Talent']`
  - `Thunderfury`: `['Faction', 'Item', 'Item set', 'NPC', 'Object', 'Quest', 'Reputation', 'Spell', 'Zone']`
  - `19019` (numeric ID): `['Item', 'Item detail', 'Object', 'Object spawn']` (4 hits)

## Go gates (run in worktree `head/`)

```
$ go build ./...
go build exit=0
$ go vet ./...
go vet exit=0
$ go test ./internal/surfaces/search/...
ok  	github.com/ianweedlun/notthott/head/internal/surfaces/search	0.007s
search tests exit=0
$ go test ./...
```

`go test ./...` exited **0** across all `head/` packages (only `[no test files]` on `oracle2load`, `reprohash`, `pipeline`, `static`; `search` ok).

## Sabotage proof

Temporarily reverted `search.templ` badge line to `{ h.Kind }`, ran templ generate on package, ran `go test ./internal/surfaces/search/ -run TestSearchKindBadge -v`:

```
=== SABOTAGE RUN (pre-fix badge { h.Kind }) ===
=== RUN   TestSearchKindBadgeLabelKnownKinds
--- PASS: TestSearchKindBadgeLabelKnownKinds (0.00s)
=== RUN   TestSearchKindBadgeLabelFallback
--- PASS: TestSearchKindBadgeLabelFallback (0.00s)
=== RUN   TestSearchKindBadgePageRender
    search_badge_labels_test.go:136: badge labels = [talent_tab item some_new_kind], want [Talent tab Item Some New Kind]
--- FAIL: TestSearchKindBadgePageRender (0.00s)
FAIL
FAIL	github.com/ianweedlun/notthott/head/internal/surfaces/search	0.004s
FAIL
SABOTAGE_EXIT=1
```

Restored fix, regenerated from `head/` module root, re-ran: `ok github.com/ianweedlun/notthott/head/internal/surfaces/search` (exit 0). Note: `TestSearchKindBadgeLabelPageRender` uses goquery to extract the rendered Kind badge cell text, so it fails specifically on raw `talent_tab` in the badge while unit-only mapping tests still pass.

## Verify script (`scripts/verify_search_kind_badges.sh`)

Run: `PORT=19111 ./scripts/verify_search_kind_badges.sh` (self-start on `127.0.0.1:19111`, read-only prod DSN, `PGOPTIONS` + DSN `options` forced read-only).

- Exit code: **0**
- Summary: `SUMMARY pass_count=47 fail_count=0`
- 17 queries checked (12 required: `frostbolt`, `Wolf`, `Thunderfury`, `a`, `of`, `sword`, `orc`, `boots`, `ring`, `staff`, `fireball`, `19019`, plus `talent`, `mount`, `faction`, `taxi`, `rare`), parsed via Python stdlib `html.parser` outside `<details>`; 15 non-short-circuit queries rendered 4–50 badges each with 0 raw keys / 0 underscores; `a` and `of` return 200 and short-circuit to the `<3 chars` alert (0 badges, 0 bad badges). Row link href → badge label accuracy checked on all 17 queries (`mismatches=[]`).
- `PRE_FIX_SIGNATURE base=http://127.0.0.1:8123 badge_text=talent_tab count=1 sample_badges=['item', 'mount', 'npc', 'object', 'quest', 'spell', 'talent', 'talent_tab']`
- Playwright (`/usr/bin/python3` playwright + local chromium): min computed font size `12.0px` at both viewports; `scrollWidth == innerWidth` (1440 and 390, zero horizontal overflow); JS-off context renders 50 human badges and 1 `form.bfilters[action="/search"]`.
- `EXTERNAL_BASE=http://127.0.0.1:19112 PORT=19113 ./scripts/verify_search_kind_badges.sh` (GET-only mode, no build/start/stop of target): exit 0, `SUMMARY pass_count=47 fail_count=0`.

Port-gate negative tests:
- `PORT=8123` → `FAIL port_gate port=8123`, `SUMMARY pass_count=0 fail_count=1`, exit `2`
- `PORT=1023` → `FAIL port_gate port=1023`, exit `2`
- `PORT=abc` → `FAIL port_gate port=abc`, exit `2`
- Occupied `PORT=19112` (held by test socket) → `FAIL port_occupied port=19112`, exit `1`

## Density check (`toolkit/scripts/density_budget.py` `measure_html`)

On `/search?q=frostbolt` against `/home/ian/notthott-serve/deploy/toolkit/density-budget.json` (identical route list to repo `toolkit/density-budget.json`):
- `density-budget.json` has **no pinned route entry for `/search` or `/search?q=frostbolt`** (budget routes are `/models/coverage`, `/zones/44`, `/quests/5`, `/npcs/2671`, `/items/19019`, `/items/733`, two `/ask` routes, `/`, `/vendors/66`, `/trainers/542`, `/diff`, `/data-releases`), so no pinned budget for `/search` is breached.
- Measured after: `{'reading': 462, 'map_label_words': 0, 'hidden_in_closed_details': 67, 'dom': 529, 'closed_details': 4}`
- Measured pre-fix (`:8123`): `{'reading': 461, 'map_label_words': 0, 'hidden_in_closed_details': 67, 'dom': 528, 'closed_details': 4}`
- Delta: `+1` reading word — whitespace splitting of `talent_tab` (1 token) into `Talent tab` (2 words). Well inside general ≤800-word reading guidance.

## Impeccable detector

Command: `TMPDIR=/tmp/imp-tmp ~/.hermes/skills/creative/impeccable/scripts/impeccable detect <url> --json --viewport <WxH>`

- Candidate `http://127.0.0.1:19112/search?q=frostbolt` at **390x844**: `[]` — **0 findings** (rc=0).
- Candidate at **1440x900**: **2 pre-existing findings, identical to pre-fix prod `:8123`** (rc=2 on both candidate and `:8123`, byte-identical `antipattern`, `selector`, and `snippet`):
  1. `line-length` on `p.text-sm.text-base-content\/75`: `~144 chars on 3 of 4 rendered lines (aim for <80)` — pre-existing intro paragraph outside the badge cell.
  2. `straggler` (advisory) on `p.disclaimer.leading-relaxed`: `"Inc." alone on the last of 4 lines` — global shell footer disclaimer rendered by `render.Shell` (outside `search` package; touching `render/` is forbidden by card allowlist).
- Neither finding is caused by the Kind badge markup (badge labels add characters inside table `<td>` cells, which are not flagged); 390x844 has 0 findings on both candidate and prod.

## Doc-lint gate

```
$ cd <worktree>/toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py'
Ran 9 tests in 0.228s
OK
```
Exit 0.
