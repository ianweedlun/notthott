# npc.quests_given provenance determinism and relation-layer truth (2026-12-26)

Card: `t_392b9b57` (binding review child `t_ac9ab450`).
Base: `48a8a194afcb0395210db50cfe81e44dc8eb6213e4c2f7bc22d2acd5868722ee`.
Branch: `feat/ask-prov-determinism` (local commit only; pin `backup/ask-prov-det-candidate`).

## Root cause

1. `npcQuestsGivenAnswer` (`head/internal/askengine/ask_excellence.go`) iterated `for _, qp := range qProps` — a Go map with randomized per-request iteration order — and took the first quest's `title` `Layer`/`Build` as `provLayer` for `view.Provenance`. On live production (`:8123`), 20–40 back-to-back GETs for `What quests does Marshal McBride give?` alternated between `["world:polestar (1.60.1.71346)"]` and `["world:questie (1.60.1.69893)"]`, and labeled a quest **title** layer as the source of **giver/finisher relation** data.
2. `npcQuestsGivenHeadline` hardcoded `(world:questie givers/finishers in v_field_provenance, matching the NPC record page)` in friend prose — falsely naming `world:questie` as sole source even for polestar-sourced quests, and exposing the DB view name `v_field_provenance`.

Verified read-only SQL (`PGOPTIONS='-c default_transaction_read_only=on'`, DB `oracle_v2_b1_prod_02a730c3`) over the quest IDs in Marshal McBride's `view.rows` shows winning `givers`/`finishers` layers are BOTH `world:polestar` (`1.60.1.71346`) and `world:questie` (`1.60.1.69893`). Served DB `statements` count is `863,001` before and after.

## Change

Only `npcQuestsGivenAnswer` and `npcQuestsGivenHeadline` in `head/internal/askengine/ask_excellence.go` changed:

- `batchPropsOrGet` now fetches `["title", "level", "givers", "finishers"]` in the same single batched call (no extra DB roundtrips; `GetRecord` fallback also works).
- Relation provenance is computed from the unique quest IDs actually present in `rows` (read via `exInt64(r["id"])`), collecting `givers` and `finishers` `fieldPropRow` layers with non-empty `Layer`, formatted `"%s (%s)"` when `Build` is non-empty else `Layer` (matching `layerSet.provenance()`). Labels are deduplicated and `sort.Strings`-sorted into non-nil `labels := []string{}` and assigned to `view.Provenance = labels` (JSON `[]`, never `null`). Sorted bare layer names go into `fields["quest_relation_layers"]` (non-nil `[]string`).
- Headline `main` strings (`"%s gives %d quests"` and the `given == 0` branch/body) are byte-identical. Only the `given > 0` body parenthetical now uses pure local helper `npcRelationLayerText` on `resp.Fields["quest_relation_layers"]` (handles `[]string` and `[]any`): non-empty -> `"givers/finishers layers: " + strings.Join(sortedNames, ", ")`; empty -> `"held quest giver/finisher fields"` (never invents a layer). Existing `if given > npcQuestLinkCapW1` and `if matched > 1` suffix sentences are unchanged.

No other file in `askengine/` (nor `surfaces/`, `toolkit/`, `store.go`, `engine.go`, `pg_layers.go`, `projection.go`, CSVs, or pre-existing tests) was modified.

## Measured verification

- `gofmt -l`: clean. `cd head && go build ./... && go vet ./internal/askengine/...`: exit `0`.
- `cd head && go test -count=1 ./...`: exit `0` (all pre-existing tests pass unmodified; 0 pre-existing `*_test.go` edits).
- New tests (`go test -count=1 -v -run 'TestNPCQuestsGivenRelationProvenance' ./internal/askengine/`): 2/2 PASS (`TestNPCQuestsGivenRelationProvenanceDeterministic50` — 50 calls against shuffled-insertion fake store, asserting relation layers rather than differing title layers, plus `TestNPCQuestsGivenRelationProvenanceFallbacks` — `GetRecord` fallback with/without `rec.Layer`, plain `Store` 20 calls, and `[]any` input).
- Sabotage run (pre-fix `ask_excellence.go` restored temporarily with new tests present): `go test` exit `1` — both new tests FAIL on pre-fix code; fixed file restored afterward.
- Live PG eval: `PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DSN='dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql' go test -count=1 ./internal/askengine/...` exit `0` — `ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0`, 0 skips. `statements` still `863001`.
- `bash scripts/verify_prov_determinism.sh` on `PORT=18431` and `PORT=18562`: BOTH exit `0`, `SUMMARY pass_count=12 fail_count=0`, port confirmed released after each. Measured on preview:
  - Marshal McBride 40/40 requests returned exactly 1 distinct `view.provenance` = `["world:polestar (1.60.1.71346)", "world:questie (1.60.1.69893)"]` (`deterministic_40_of_40`).
  - SQL relation-layer parity 5/5 on exact `view.rows` IDs: Marshal McBride, Sentinel Farsong (both 2 labels), Maywiki of Zuldazar, Falthir the Sightless, Craftsman Wilhelm (1 `world:questie` label each). All 5 `intent == "npc.quests_given"`, body cites all bare SQL relation layers and never mentions `v_field_provenance`.
  - Served `openapi.json` `AskResult` `jsonschema` validation: `15/15` valid. Control `prereqs for quest 135` `intent == "quest.fact"`.
  - Official density CLI: `breaches: []`, 13/13 rows `status == "ok"`. Impeccable (`TMPDIR=/tmp/imp-tmp`): non-advisory findings `0` at 1440×900 and `0` at 390×844 on `/ask?q=What+quests+does+Marshal+McBride+give%3F`.
- Pre-fix live prod probe `PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_prov_determinism.sh` (HTTP GET-only): exit `1`, `SUMMARY pass_count=2 fail_count=8` (`pre_fix_view_provenance` distinct=2: `["world:polestar (1.60.1.71346)"]` and `["world:questie (1.60.1.69893)"]`; McBride provenance single-element vs 2-element SQL expected; hardcoded `world:questie` body claims). `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"` prints `verdict MATCH`.
