# Ask Wave 3 JSON `main` projection fix — 2026-12-26

Status: candidate implementation record (binding verification by amy card `t_57e6bf3e`).

Base: `a77a2e6ad74cb5daaca31588332a20812918b4ef16bb8066b5ee7353f2ac2244` (`origin/main` and deployed production build at the time of work).
Branch: `fix/ask-wave3-json-main`. Worktree: `/tmp/wt-ask-w3-json`.

## Root cause

`/ask` HTML and `/api/v1/ask` JSON used different projection paths. HTML rendered `askengine.Headline(resp)` via `vm.Headline`, which already dispatched `wave3SpellAttrHeadline` and `wave3ItemMaskHeadline` and produced value-bearing text (`Frostbolt (Rank 1) — Cast time: 1.5 sec (1500 ms)`, `Ley Orb — Classes (client mask): Mage`). The API envelope builder in `head/internal/surfaces/apiv1/ask_api.go` routed `spell.fact` and `item.fact` under `status == "answered"` through `factAskView` -> `selectFactFields`, which selected `subtext` for cast-time phrasings (`Frostbolt — Rank 1`) and `name` for class-mask phrasings (`Name Ley Orb`) and dropped `cast_time_ms` / `allowable_class`. `spell.attr` and `item.class_mask` are free strings in OpenAPI `AskResult.intent` (no enum), so giving answered results distinct intents routes the unchanged API switch's `default:` branch straight to `askengine.Headline(resp)` with zero `apiv1` non-test edits.

## Changes (exact hunks)

- `head/internal/askengine/ask_wave3.go` (all edits inside this file; **zero** diff to `engine.go` or `ask_excellence.go`):
  - Added `wave3ItemIDTargetRe = regexp.MustCompile(` + "`(?i)^item\\s+#?(\\d+)$`" + `)` for explicit `item <id>` class targets.
  - `heldSpellAttrAnswer` (only the `Status: "answered"` result carrying `spell_attr`): `Intent` changed `"spell.fact"` -> `"spell.attr"`. `spellAttrPartialFromResolved` and all `_not_held` partial fallbacks remain on `"spell.fact"` unchanged (preserves `ask_wave2_test.go` 0 diff).
  - `wave3LoadItemEntries`: when the cleaned target matches `wave3ItemIDTargetRe`, parse the positive ID, verify existence via `store.GetRecord(ctx, "item", id)` (missing record -> returns `nil`, producing existing honest `not_found` `item.fact` `item_not_found`), and load that single ID's `name` and `allowable_class` via existing batch/GetRecord code — bypassing exact-name conflict `ambiguous` resolution for explicit IDs only. Bare ambiguous names still run the existing conflict check (`Beastmaster's Bindings` stays `ambiguous` with candidates `22011` and `226885`).
  - `itemClassMaskListAnswer` and `itemClassMaskCanUseAnswer`: added `r.Intent = "item.class_mask"` immediately after `r.Status = "answered"` only. `partial` (`allowable_class_not_held`), `ambiguous`, `not_found`, and `clarify` intents remain `"item.fact"`.
- `head/internal/askengine/projection.go` (`Headline` switch only; all pre-existing case bodies untouched):
  - Added separate `case "item.class_mask":` returning `wave3ItemMaskHeadline(resp)` when `ok`.
  - Added `case "spell.attr":` returning `wave3SpellAttrHeadline(resp)` when `resp.Status == "answered" && exStr(resp.Fields["spell_attr"]) != ""` and `wave2SpellAttrPartialHeadline(resp)` defensively on `spell_*_not_held` reasons.
- Narrow expectation updates:
  - `ask_wave2_live_test.go`: only the 5 named Frostbolt spell-attribute rows' 2nd field `"spell.fact"` -> `"spell.attr"`.
  - `scripts/verify_ask_wave2.sh` (mode `100755`): only the 5 named tuples' lambdas changed `j["intent"]` to `"spell.attr"` and added `j["main"]` value assertions (`Cast time: 1.5 sec`, `Range: 0–30 yd`, `Cooldown` + `none`, `Duration: 5 sec`), retaining all existing HTML/provenance checks verbatim.
  - `ask_wave3_test.go` / `ask_wave3_live_test.go`: only pre-existing `status == "answered"` spell-attribute (including GCD answered) and item class-mask intent expectations updated. Additive hermetic cases added in `ask_wave3_test.go` for explicit `item 22011` / `item 226885` class queries, nonexistent `item 99999999` `not_found`, bare `Beastmaster's Bindings` conflict `ambiguous`, and `Headline` parity.
- New files:
  - `head/internal/surfaces/apiv1/ask_wave3_projection_test.go` (only file added/changed under `apiv1/`): drives the real HTTP router (`newTestRouter` -> `handleAsk`) via `httptest` against an embedded `fixtureStore` stub (no PG, no external data dir), decodes JSON envelopes, validates every response against `AskResult` via `validateSchema`, asserts value-bearing `main`/`body`, provenance/layers/trace non-empty, and `env.Main`/`env.Body` parity with `askengine.Headline` (the HTML renderer's function).
  - `scripts/verify_ask_json_main.sh` (mode `100755`): header documents `PORT` (default `18371`), `DSN` / `NOTTHOTT_DSN` (default `dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql`), and optional `EXTERNAL_BASE`. Self-starts a read-only preview (`PGOPTIONS='-c default_transaction_read_only=on'` and DSN `options='-c default_transaction_read_only=on'`), curls `/api/v1/ask` JSON and `/ask` HTML via inline python (no committed `.py`), validates `AskResult` with `jsonschema`, kills the preview via trap, verifies the port is free, and prints `SUMMARY pass_count=... fail_count=...`. With `EXTERNAL_BASE` it only issues read-only HTTP GETs against an existing server and never starts/stops it.
  - This evidence doc (`doc-lint-manifest.json` untouched).

## Measured gates (all read-only on DB; PGOPTIONS read-only enforced)

1. `gofmt -l` on all 6 changed `.go` files: empty output (exit 0). Note: `internal/surfaces/apiv1/w7_rewards_npc_quests.go` is pre-existing unformatted on base and was left 0 diff. `go vet ./internal/askengine/... ./internal/surfaces/apiv1/...`: exit 0. `cd head && go build ./... && go test -count=1 ./...`: **exit 0** (`GO_TEST_ALL_EXIT=0`). New test run `go test -count=1 -v ./internal/surfaces/apiv1/ -run 'TestAskWave3ProjectionJSONMain'`: PASS (11 value cases + 2 negative/ambiguous cases, 13/13 subtests).
2. Live PG read-only from `head/`: `PGOPTIONS='-c default_transaction_read_only=on' NOTTHOTT_DSN='dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql' go test -count=1 ./internal/askengine/...`: **exit 0**, `ASK EVAL ALL 323 LIVE PG: total=323 pass=323 fail=0` (323/323 CSV pass, not skipped). `statements` count on `oracle_v2_b1_prod_02a730c3` after: **863001**.
3. `PORT=18372 DSN='dbname=oracle_v2_b1_prod_02a730c3 user=notthott host=/var/run/postgresql' bash scripts/verify_ask_wave2.sh`: **exit 0**, `SUMMARY pass_count=67 fail_count=0` (all 5 strengthened JSON `main` lambdas PASS, Impeccable checks included). Port `18372` released afterwards.
   `PORT=18371 bash scripts/verify_ask_json_main.sh`: **exit 0**, `SUMMARY pass_count=19 fail_count=0` (including `openapi_askresult_schema_all_sampled valid=18/18` and `cleanup_port_released`). Port `18371` released.
4. Sabotage (two proofs):
   - `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_ask_json_main.sh` (read-only HTTP GETs only against live pre-fix prod `a77a2e6`): **exit 1**, `SUMMARY pass_count=5 fail_count=14` -> `pre_fix_live_fail_count = 14`. Failures included `main='Frostbolt — Rank 1'` / `intent=spell.fact` on all spell attributes and `main='Name Ley Orb'` on Ley Orb, plus `not_found` on explicit `item 226885` queries. Afterward `check-sha.sh a77a2e6...` printed `verdict MATCH` (prod untouched).
   - Clean detached worktree at base `a77a2e6` with ONLY `ask_wave3_projection_test.go` copied in: `go test -count=1 ./internal/surfaces/apiv1/ -run 'TestAskWave3ProjectionJSONMain'` -> **exit 1** (fails with `intent = "spell.fact", want "spell.attr"` and item-ID `not_found`). Temp worktree removed immediately.
5. Density & Impeccable on candidate preview at `127.0.0.1:18373`: `python3 toolkit/scripts/density_budget.py --base http://127.0.0.1:18373 --json` -> `ok: true`, `breaches: []`, 13/13 rows `status: 'ok'`. Impeccable on `/ask?q=What+is+Frostbolt%27s+cast+time%3F` and `/ask?q=Which+classes+can+use+Ley+Orb%3F` at `1440x900` and `390x844`: **0 non-advisory findings** (rc=0 on all 4). `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v` -> exit 0 (`Ran 9 tests`, `OK`). `git diff --check <base>..HEAD` exit 0 (verified at commit time).

## Live-preview `/api/v1/ask` JSON for the 8 required queries (curl output)

All from candidate preview on `127.0.0.1:18373` against `oracle_v2_b1_prod_02a730c3` (read-only):

1. `What is Frostbolt's cast time?` -> status `answered`, intent `spell.attr`
   - main: `"Frostbolt (Rank 1) — Cast time: 1.5 sec (1500 ms)"`
   - body: `"Cast time 1500 ms (1.5 sec) from held client SpellCastTimes.Base (cast_time_ms) for spell #116; no template estimate. Source: client (1.60.1.71619)."`
2. `What is the range of Frostbolt?` -> status `answered`, intent `spell.attr`
   - main: `"Frostbolt (Rank 1) — Range: 0–30 yd"`
   - body: `"Range min 0 yd, max 30 yd (range_min_yards=0, range_max_yards=30) from held client SpellRange for spell #116. Source: client (1.60.1.71619)."`
3. `What is the cooldown of Frostbolt?` -> status `answered`, intent `spell.attr`
   - main: `"Frostbolt (Rank 1) — Cooldown: none"`
   - body: `"Held client cooldown_ms = 0 ms, meaning no spell-specific cooldown for Frostbolt (spell #116); global cooldown rules are separate. Source: client (1.60.1.71619)."`
4. `How long does Frostbolt last?` -> status `answered`, intent `spell.attr`
   - main: `"Frostbolt (Rank 1) — Duration: 5 sec (5000 ms)"`
   - body: `"Duration 5000 ms (5 sec) from held client SpellDuration.Duration (duration_ms) for spell #116. Source: client (1.60.1.71619)."`
5. `Which classes can use Ley Orb?` -> status `answered`, intent `item.class_mask`
   - main: `"Ley Orb — Classes (client mask): Mage"`
   - body: `"From client AllowableClass mask; armor/skill proficiency rules are separate. Mask 128 decodes to: Mage (layer client). Source: client (1.60.1.71619)."`
6. `Can a mage use item 22011?` -> status `answered`, intent `item.class_mask`
   - main: `"Beastmaster's Bindings — Allowed by client class mask: no class restriction recorded"`
   - body: `"Client AllowableClass = -1 (all class bits). Scoped to client AllowableClass mask; armor/skill proficiency rules are separate. Source: client (1.60.1.71619)."`
7. `Can a mage use item 226885?` -> status `answered`, intent `item.class_mask`
   - main: `"Beastmaster's Bindings — Not allowed by client class mask: Mage"`
   - body: `"Client AllowableClass mask 4 does not include Mage. Allowed classes on this mask: Hunter. Scoped to client AllowableClass mask; armor/skill proficiency rules are separate. Source: client (1.60.1.71619)."`
8. `Can a mage use Beastmaster's Bindings?` -> status `ambiguous`, intent `item.fact` (UNCHANGED, correct)
   - main: `"2 possible matches"`
   - body: `"Ambiguous name; candidates: Beastmaster's Bindings (#22011, item level 65, quality rare); Beastmaster's Bindings (#226885, item level 65, quality rare). In build 1.60.1.71619. DEPRECATED records are superseded rows and are listed last."`
   - linked item candidates: `[{kind: "item", id: 22011, name: "Beastmaster's Bindings"}, {kind: "item", id: 226885, name: "Beastmaster's Bindings"}]`

## Cleanup

All preview servers on `18371`, `18372`, `18373` stopped; ports verified free via `ss -tln`; temp preview binary removed. Only ONE local commit on exact base by explicit paths; branch pinned at `backup/ask-w3-json-candidate`. Never pushed, never deployed, never restarted any service.
