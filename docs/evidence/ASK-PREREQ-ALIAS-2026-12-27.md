# Ask `prereqs for <quest title>` Routing & Chain `view.edges` OpenAPI Contract Fix

- **Date:** 2026-12-27
- **Task:** `t_174cf43e` (deliverable refusal cycle 2; prior cycle-1 `t_23685ae7` / `ce689f7c26cc3418e8c758ca0e5eb0d27176bdbe383507edce21c456c282bc70` refused by amy `t_4ce4bc8a` on `19/20` OpenAPI due to pre-existing `edges` omission on 0-edge chain views)
- **Base:** `9b959762db76c84788bf03228cf24e0f2a4121644716bda5da4b3a201066223e` (`origin/main`)
- **Branch:** `fix/prereq-alias-chain-edges`
- **Deployed prod verified:** `9b959762db76c84788bf03228cf24e0f2a4121644716bda5da4b3a201066223e` (`statements` = `863,001`)

## Problem & Root Cause

1. **Prereq title alias:** Live probes on `:8123` showed `prereqs for <quest title>` falling through `chainPatterns` (`QueryQuestChain` returning `nil`) to `item.fact` (`not_found` / `No match in build 1.60.1.71619`), or `quest.overview` for `prereq of ...`:
   - `"prereqs for Jitters' Growling Gut"` -> `item.fact` `not_found`
   - `"prereqs for The Forgotten Heirloom"` -> `item.fact` `not_found`
   - `"prerequisite for The Forgotten Heirloom"` -> `item.fact` `not_found`
   - `"prerequisites for The Forgotten Heirloom"` -> `item.fact` `not_found`
   - `"What are the prerequisites for The Forgotten Heirloom?"` -> `item.fact` `not_found`
2. **Chain `view.edges` OpenAPI omission (QA-10):** On `9b959762`, `/api/v1/ask?q=chain+for+The+Forgotten+Heirloom` returned HTTP 200 with `view.kind == "chain"` but omitted `view.edges` because `askengine.ViewPayload.Edges` has `json:"edges,omitempty"` and quest `#64` has 0 prereq edges (`encoding/json` omits empty slices under `omitempty`). `AskChainView.required` in `openapi.json` requires `"edges"` (along with `"nodes"`, `"rows"`, `"gaps"`, `"provenance"`), causing `jsonschema` validation failure (`19/20` in amy `t_4ce4bc8a`).

## Minimal Changes

1. **`head/internal/askengine/ask_wave4.go` (byte-identical to `ce689f7c`):**
   - Added `wave4PrereqForOfRe` and `wave4WhatPrereqsForRe`.
   - Added `shouldRoutePrereqAlias(text string) (string, bool)` which skips numeric `quest <digits...>` targets (including `prereqs for quest 135` CSV pin) while allowing title targets (including hypothetical titles like `"Quest for Glory"`).
   - Added `wave4PrereqAliasAnswer(ctx, store, text)` calling existing `questPrereqAnswer` unchanged, returning `handled=false` when `Reason == "quest_not_found"` so non-quests fall through cleanly instead of fabricating a `quest.prereq` not-found.
   - Wired `wave4PrereqAliasAnswer` at the top of `wave4PreDispatch`.
2. **`head/internal/surfaces/apiv1/ask_api.go` (chain-scoped shadow wrapper):**
   - Added `askChainViewJSON` embedding `*askengine.ViewPayload` and shadowing `Nodes`, `Edges`, `Rows`, `Gaps`, `Provenance` without `omitempty` (defaulting `nil` slices to non-nil `[]` so `null` is never emitted for `type: array` fields).
   - Added `viewForAPIEnvelope(v *askengine.ViewPayload) any` which returns `askChainViewJSON` only when `v.Kind == "chain"` and returns `v` unchanged (pointer-identical) for all non-`"chain"` views (`nil` returns `nil`).
   - Updated `buildAskEnvelope` (`env.View = viewForAPIEnvelope(resp.View)`).
3. **`scripts/verify_prereq_alias.sh`:**
   - Removed the cycle-1 OpenAPI exclusion and expanded to 20 distinct `/api/v1/ask` queries (all 7+ title prereq phrasings, non-stealing controls, `chain for The Forgotten Heirloom` 0-edge check, non-chain `Where is Jitters?` check), validating 100% (`20/20`) of fetched responses against `/api/v1/openapi.json` `AskResult`.

## Verification Gates

- `gofmt -l ./internal/askengine/ ./internal/surfaces/apiv1/`: clean on all touched/created files
- `cd head && go build ./... && go vet ./internal/askengine/... ./internal/surfaces/apiv1/...`: exit `0`
- `cd head && go test -count=1 ./...`: exit `0` (`0` edits to pre-existing `*_test.go`)
- `head/internal/askengine/ask_wave4.go` and `head/internal/askengine/ask_wave4_prereq_alias_test.go`: `0`-line diff vs `ce689f7c26cc3418e8c758ca0e5eb0d27176bdbe383507edce21c456c282bc70`
- New `apiv1` tests (`TestViewForAPIEnvelopeNil`, `TestViewForAPIEnvelopeChainZeroEdgesEmitsRequiredArrays`, `TestViewForAPIEnvelopeChainPreservesNonEmptySlices`, `TestViewForAPIEnvelopeNonChainUnchanged`): `4/4` PASS
- New `askengine` prereq alias tests (`TestShouldRoutePrereqAlias`, `TestWave4PrereqAliasFallback`, `TestAskPrereqTitleAliasEndToEnd`, `TestAskWave4ParsePrereqShapes`): `4/4` PASS
- Live PG read-only CSV suite (`PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DSN='dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql' go test -count=1 -v ./internal/askengine/... -run 'TestAskEvalAll302Live|TestAskEvalKindsCLivePG'`): exit `0`, `TestAskEvalAll302Live` `323/323` PASS (`0` fails), `TestAskEvalKindsCLivePG` `323/323` PASS (`19/19` `kinds_c`)
- Pre-fix sabotage run (`PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_prereq_alias.sh`): exit `1`, `SUMMARY pass_count=10 fail_count=14` (includes `chain for The Forgotten Heirloom` `edges` omission + `openapi_askresult_all` `19/20`)
- Post-fix preview runs (`scripts/verify_prereq_alias.sh`):
  - `PORT=18901`: exit `0`, `SUMMARY pass_count=24 fail_count=0`, `openapi_valid=20/20` (`distinct=20 checked=20 failures=0`)
  - `PORT=18922`: exit `0`, `SUMMARY pass_count=24 fail_count=0`, `openapi_valid=20/20` (`distinct=20 checked=20 failures=0`)
- Density CLI (`toolkit/scripts/density_budget.py`): `breaches: []`, `13/13` rows `ok`
- Impeccable (`detect --json`) on preview `/ask?q=prereqs+for+The+Forgotten+Heirloom` and `/ask?q=chain+for+The+Forgotten+Heirloom` at `1440x900` and `390x844`: `0` non-advisory findings across all 4 runs (matching prod `:8123` baseline `0` non-advisory)
