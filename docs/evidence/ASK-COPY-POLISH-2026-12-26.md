# Ask post-template copy polish — 2026-12-26

Base: `48a8a194afcb0395210db50cfe81e44dc8eb6213e4c2f7bc22d2acd5868722ee` (`origin/main` at cut time, Ask templ conversion PR #335).
Branch: `feat/ask-copy-polish` in worktree `/tmp/wt-ask-copy-polish` (local commit only; never pushed, no PR, no deploy).

## Changes (exact 5-file allowlist)

1. `head/internal/surfaces/ask/answer_template_helpers.go`
   - Removed `reGapsSentence`, `reSourceSentence`, `reZoneResolve` (`[^.]*\.` regexes chopped `"1."` off build `1.60.1.71619`, leaving `.60.1.71619)` visible).
   - Added `reLayerParen` (`\s*\(layer\s+[^)]*\)`) and `stripMachineSentences` (splits on `". "` so decimal build versions never split; drops `Gaps:`, `Source:`, `Source layers:`, `Resolved exact zone name to zone` prefixes and sentences containing `quest.prereq`, `breadcrumb: true`, `class_mask_mode`).
   - `cleanDisplayBody` early-returns `""` for `bespokeViewMode` and for `spell.attr` with `"Cast time:"` in `Main`; applies `reLayerParen` and `stripMachineSentences` in the generic path. API JSON untouched.
   - Added `filterRedundantPrimaryPairs` (moves redundant raw keys from primary to detail for `spell.attr` and `item.class_mask` only).
   - `internalFieldKeys` and `partitionFieldPairs` have 0 diff.
2. `head/internal/surfaces/ask/ask.go` — 1 added line, 0 deleted (`1\t0` numstat): calls `filterRedundantPrimaryPairs` immediately after `partitionFieldPairs` in `handleAsk`.
3. `head/internal/surfaces/ask/answer_copy_polish_test.go` — NEW; 5 hermetic test funcs on verbatim live inputs, `partitionFieldPairs` line-277 contract + `filterRedundantPrimaryPairs` conservation/passthrough, build-version preservation, and `[^.]*` source guard. Zero pre-existing `*_test.go` edits.
4. `scripts/verify_ask_copy_polish.sh` — NEW (mode `100755`); universal self-start port gate `1024..65535` except `8123` with `ss -tln` check, read-only DSN (`default_transaction_read_only=on`), `<details>`-depth HTML parser auditing text and `<dt>`/`<dd>` + `<th>`/`<td>` bare-1500 rows, 15-query JSON parity vs live `:8123`, and 15-query served `openapi.json` `AskResult` `jsonschema` validation. `EXTERNAL_BASE` mode does read-only GETs only.
5. `docs/evidence/ASK-COPY-POLISH-2026-12-26.md` — this file.

## Measured self-gates

- `gofmt -l` on the 3 touched `.go` files: clean (empty output).
- `cd head && go build ./...` exit 0; `go vet ./internal/surfaces/ask/...` exit 0.
- `go test -count=1 ./...` exit 0 (`GO_TEST_ALL_EXIT=0`, every package `ok`, including unmodified `answer_templates_test.go` `TestHumanFactRowsLabelsAndDetailPartition`).
- New tests `-v`: 5/5 top-level test funcs PASS (`TestCleanDisplayBodyCopyPolishLiveInputs` with 6/6 subtests PASS, `TestCleanDisplayBodyCopyPolishPreservesBuildNumbers`, `TestStripMachineSentencesCopyPolish`, `TestFilterRedundantPrimaryPairsCopyPolish`, `TestAnswerTemplateHelpersSourceNoDotStarRegex`).
- Served DB `statements` count via read-only `SELECT`: `863001`.
- `git diff --numstat head/internal/surfaces/ask/ask.go`: `1	0`.

### Verify script runs

`PORT=18425 bash scripts/verify_ask_copy_polish.sh` -> exit 0:

```text
PASS visible_copy_spellcast code=200 dot_frags=0 bad_tokens=[] ths_out=[] cast_dup=False
PASS visible_copy_itemmask code=200 dot_frags=0 bad_tokens=[] ths_out=[] cast_dup=False
PASS visible_copy_prereq5 code=200 dot_frags=0 bad_tokens=[] ths_out=[] cast_dup=False
PASS visible_copy_npcquests code=200 dot_frags=0 bad_tokens=[] ths_out=[] cast_dup=False
PASS visible_copy_rewards8906 code=200 dot_frags=0 bad_tokens=[] ths_out=[] cast_dup=False
PASS visible_copy_zonemobs code=200 dot_frags=0 bad_tokens=[] ths_out=[] cast_dup=False
PARITY volatile_keys_ignored=[]
PASS json_parity_15_vs_live count=15/15 ignored=[]
PASS openapi_askresult_schema_15 valid=15/15 bad=[]
PASS cleanup_port_released port=18425
SUMMARY pass_count=8 fail_count=0 json_parity=15/15 openapi_valid=15/15
```

`PORT=18555 bash scripts/verify_ask_copy_polish.sh` -> exit 0, identical summary (`SUMMARY pass_count=8 fail_count=0 json_parity=15/15 openapi_valid=15/15`, `cleanup_port_released port=18555`, `volatile_keys_ignored=[]`).

Pre-fix live run (`PYTHONDONTWRITEBYTECODE=1 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_ask_copy_polish.sh`) -> exit 1, `fail_count=3`:

```text
FAIL visible_copy_spellcast code=200 dot_frags=1 bad_tokens=[] ths_out=[] cast_dup=True frag_snippets=['ell #116; no template estimate.60.1.71619).Cast time 1500Name Fr']
FAIL visible_copy_itemmask code=200 dot_frags=1 bad_tokens=[] ths_out=[] cast_dup=False frag_snippets=['ecodes to: Mage (layer client).60.1.71619).Allowable class mask ']
FAIL visible_copy_prereq5 code=200 dot_frags=1 bad_tokens=['quest.prereq', 'breadcrumb: true'] ths_out=[] cast_dup=False frag_snippets=[' here as hard completion gates.60.1.71346), world:eglink (1.60.1']
SUMMARY pass_count=5 fail_count=3 json_parity=15/15 openapi_valid=15/15
```

Production `deploy.commit` = `7c23cef467156604a16ec7a56e938a5ef9111e54cacdab8f9caf5ecb326eff27`; `check-sha.sh "$(cat /home/ian/notthott-serve/deploy.commit)"` verdict `MATCH`. Production still exhibits the pre-fix Ask copy bugs as expected.

### Density and Impeccable (candidate preview on `127.0.0.1:18426`)

- Density CLI (`toolkit/scripts/density_budget.py --base http://127.0.0.1:18426 --budget toolkit/density-budget.json --json`): exit 0, `ok: true`, `breaches: []`, all 13 rows `status: "ok"`. Budget rows `/` (`reading=223`, `max_reading=235`, `ok`) and `/ask?q=what+level+should+I+be+for+Uldaman%3F` (`reading=150`, `max_reading=164`, `ok`) stay within budget (reading words only went down).
- Impeccable (`TMPDIR=/tmp/imp-tmp`, `impeccable detect --json --viewport ...`):
  - `/ask?q=What+is+Frostbolt%27s+cast+time%3F`: 1440×900 `0` findings (`0` non-advisory); 390×844 `1` advisory (`0` non-advisory).
  - `/ask?q=Which+classes+can+use+Ley+Orb%3F`: 1440×900 `0` findings (`0` non-advisory); 390×844 `1` advisory (`0` non-advisory).
  - `/ask?q=What+do+I+need+to+do+before+quest+5%3F`: 1440×900 `0` findings (`0` non-advisory); 390×844 `2` advisory (`0` non-advisory).
  - All 6 runs: **0 non-advisory findings**.

### Other gates

- `cd toolkit && python3 -m unittest discover -s tests -p 'test_doc_lint.py' -v`: 9 tests OK, exit 0. `doc-lint-manifest.json` 0 diff; `density-budget.json` 0 diff; no `.py` files added or edited; no `.templ` / `_templ.go` changes.
- Note for parity checks: on `npc.quests_given` (`"What quests does Marshal McBride give?"`), pre-existing engine behavior can return a nondeterministic single-element `view.provenance` layer choice on back-to-back same-server GETs; our 2 final preview runs observed `volatile_keys_ignored=[]` (15/15 exact equality).
- All preview servers terminated and temp binaries removed; ports `18425`, `18426`, `18555` verified free. Never pushed.
