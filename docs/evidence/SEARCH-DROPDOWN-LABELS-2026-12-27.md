# Search dropdown kind labels — 2026-12-27

The initial fetched base was `142b2f2566da829fadf6678c61d931f13b650ab2938576cd9d1deebe4930a387`. `origin/main` advanced during the card. The tracked patch was byte-identical after moving the worktree to the refreshed base, `24623345f48d60b8d5adcbd87617a51332f05c5a4a6bc1720a8583dbd7970981`; the final gates below ran there.

Read-only `SELECT DISTINCT kind FROM statements` returned the same 28 kinds as `SELECT DISTINCT kind FROM public.entities`. `oracle2.QueryLiveKinds` queries `public.entities`; `search.go` passes those keys to the rendered dropdown and supported-kinds summary. The 14 live kinds without explicit labels are now covered. Existing labels, including `Items`, `Item sets`, and `Taxi flight paths`, are unchanged. The singular Kind badge map and the templates are unchanged.

## Observed option text on `/search?q=frostbolt`

| Raw `value` (unchanged) | Deployed before | Preview after |
|---|---|---|
| `creature_family` | Creature Family | Creature families |
| `holiday` | Holiday | Holidays |
| `item_source` | Item Source | Item sources |
| `mount` | Mount | Mounts |
| `npc_spawn` | Npc Spawn | NPC spawns |
| `quest_relation` | Quest Relation | Quest relations |
| `race` | Race | Races |
| `reputation` | Reputation | Reputation (now explicit) |
| `talent` | Talent | Talents |
| `talent_tab` | Talent Tab | Talent tabs |
| `taxi_node` | Taxi Node | Flight points |
| `title` | Title | Titles |
| `trainer_service` | Trainer Service | Trainer services |
| `zone_level` | Zone Level | Zone levels |

## Verification

- `go build ./...`, `go vet ./...`, `go test -count=1 ./internal/surfaces/search/...` (`ok …/search 0.008s`), and `go test ./...` all exited 0 from `head/` with the card's scratch `TMPDIR`.
- `python3 -m unittest -q toolkit/tests/test_doc_lint.py`: `Ran 9 tests`, `OK`. `bash -n`, `shellcheck -S warning`, and `git diff --check` exited 0.
- `PORT=19251 bash scripts/verify_search_dropdown_labels.sh`: `SUMMARY pass_count=22 fail_count=0`, exit 0. All 28 raw kind values and the empty option matched production in order; no invalid option text. All 50 Kind badge cells matched the deployed text and contained no underscores. The script also refused `PORT=8123` without starting a preview (`SUMMARY pass_count=0 fail_count=1`). No listeners remained on `19250`–`19259` after the run.
- Playwright with JS disabled: select font `12px` at both viewports; `scrollWidth=390px` at `390×844` and `scrollWidth=1440px` at `1440×900`. Impeccable: 0 candidate and 0 deployed primary findings at both viewports, hence 0 new `(antipattern, selector)` pairs.
- Full-page `measure_html` against `/home/ian/notthott-serve/deploy/toolkit/density-budget.json` at deployed SHA `24623345f48d60b8d5adcbd87617a51332f05c5a4a6bc1720a8583dbd7970981`: no `/search` entry. Candidate and deployed counts were identical on the same query: `reading=462`, `map_label_words=0`, `hidden_in_closed_details=70`, `dom=532`, `closed_details=4`. The budget was not edited.

### Sabotage

Copied only `search_dropdown_labels_test.go` into a temporary detached worktree at the initial base (the pre-fix map is identical on the refreshed base). `go test -count=1 -run '^TestSearchDropdownLabels$' ./internal/surfaces/search` exited 1, with all 14 promoted keys failing the explicit map assertion. Example from the runner:

```text
--- FAIL: TestSearchDropdownLabels/npc_spawn (0.00s)
    search_dropdown_labels_test.go:45: explicit label = "", want "NPC spawns"
    search_dropdown_labels_test.go:48: searchKindLabel = "Npc Spawn", want "NPC spawns"
    search_dropdown_labels_test.go:52: option with raw value "npc_spawn": count=1, text="Npc Spawn"; want one with text "NPC spawns"
```

### Exact fallback-test diff

```diff
@@ -38,7 +37,0 @@ func TestSearchKindLabelFallback(t *testing.T) {
-		"item_source":     "Item Source",
-		"zone_level":      "Zone Level",
-		"npc_spawn":       "Npc Spawn",
-		"quest_relation":  "Quest Relation",
-		"taxi_node":       "Taxi Node",
-		"trainer_service": "Trainer Service",
-		"reputation":      "Reputation",
```
