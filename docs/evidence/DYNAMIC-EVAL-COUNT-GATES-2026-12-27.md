# Dynamic Ask eval count gates — 2026-12-27

Base: `466aaa432aa51cf2d39665a9a5b772c51c83290938e6def009bb844db5ae0f5b`.
The five updated shell verifiers require `pass == total` and `fail == 0`, in
addition to the existing Go exit-status and no-skip checks. The Go test requires
at least 323 rows. The frozen CSV SHA-256 checks and per-row expectations are
unchanged. This is a harness-only change; no product code or data changed.

## Escape and scope checks

The three Bash probes, run before editing the gates, returned:

```text
MATCH
REJECTED
REJECTED
```

The new verifier's pre-edit check detected all six pinned grep operands across
five scripts and the exact Go row-count check. It ignored the trainer comment and
PASS message, and refused port 8123 without starting a preview.

The changed grep lines, printed with `git grep -n -F 'total=\([0-9]\+\) pass=\1 fail=0' -- scripts/`:

```text
scripts/verify_ask_expand2.sh:179:if [ $? -eq 0 ] && grep -q 'total=\([0-9]\+\) pass=\1 fail=0' "$TMP_WORK/eval_live.log" && ! grep -q -- '--- SKIP' "$TMP_WORK/eval_live.log"; then
scripts/verify_ask_quest_chain.sh:112:    grep -q 'total=\([0-9]\+\) pass=\1 fail=0$' "$EVAL_LOG" && ! grep -q -- '--- SKIP' "$EVAL_LOG"; then
scripts/verify_compare_zones_sets.sh:74:  (( rc == 0 )) && grep -q 'total=\([0-9]\+\) pass=\1 fail=0$' "$work/eval.log" && ! grep -q -- '--- SKIP' "$work/eval.log"
scripts/verify_trainer_disease_sweep.sh:253:  if grep -q 'total=\([0-9]\+\) pass=\1 fail=0' "$EVAL_LOG" && ! grep -q -- '--- SKIP' "$EVAL_LOG"; then
scripts/verify_ux_copy.sh:478:  if [[ $EVAL_RC -eq 0 ]] && grep -q 'total=\([0-9]\+\) pass=\1 fail=0' "$TMP_WORK/eval.log" \
scripts/verify_ux_copy.sh:480:    LINE="$(grep 'total=\([0-9]\+\) pass=\1 fail=0' "$TMP_WORK/eval.log" | head -1)"
```

`git diff -- toolkit/validation/` printed nothing. `git diff --exit-code` for
that directory and `verify_ask_expand.sh`, `verify_chain_grammar.sh`, and
`verify_d3_ask_views.sh` printed nothing and exited 0. Byte comparison against
base confirmed that each existing file changed only at the specified lines.

## Verification

The Go module commands `go build ./...`, `go vet ./...`, and
`go test -count=1 ./...` each exited 0 with ext4 `TMPDIR`; 51 packages reported
`ok`. `python3 toolkit/tests/test_doc_lint.py -v` passed 9 tests. `bash -n`
passed on all five modified scripts and on the new script; ShellCheck passed on
the new script. Live probes used the same explicit production DSN on base and
candidate, with `PGOPTIONS='-c default_transaction_read_only=on'`. Only GET
requests targeted the service on port 8123.

`verify_ask_expand2.sh` passed `C1_frozen_manifest` (12 original files, all
hashes equal, 323 frozen rows; phase-1 CSV hash also equal) and `C2_additive_csv`
(`count_test=323`, all 11 phase-2 rows and intent counts correct) on the
candidate. Some unchanged PASS messages still contain historical count labels;
the authoritative runtime count is the Go eval summary.

| Verifier | Clean base: port, pass/fail, exit | Candidate: port, pass/fail, exit |
| --- | --- | --- |
| `verify_ask_expand2.sh` | 19480, 18/0, 0 | 19489, 18/0, 0 |
| `verify_ask_quest_chain.sh` | 19481, 9/0, 0 | 19480, 9/0, 0 |
| `verify_trainer_disease_sweep.sh` | 19482, 346/0, 0 | 19482, 346/0, 0 |
| `verify_compare_zones_sets.sh` | 19487, 7/0, 0 | 19487 (CDP 19488), 7/0, 0 |
| `verify_ux_copy.sh` | 19483, 67/1, 1 | 19489, 67/1, 1 |
| `verify_chain_grammar.sh` | 19484, 37/5, 1 | 19488, 37/5, 1 |
| `verify_d3_ask_views.sh` | 19486, 9/5, 1 | 19486, 9/5, 1 |

UX copy's sole failure on both trees was
`pre_fix_signature_present_on_reference_prod`; the candidate's `live_eval_355`
check printed the actual `total=365 pass=365 fail=0` line. The final candidate UX
run used a process-local ext4 `/tmp` after the Chromium profile failed on tmpfs.
The unchanged D3 script had the same five failures on both trees: `C3.1`,
`C4.1`, `C4.3`, `C4.5`, and `C4.6`. `C3.1` expects a historical 302-row log
signature even though its Go run exited successfully; the `C4.*` failures
compare today's read-only target to the old data and reprohash baseline.

The unchanged chain grammar script also had identical failure IDs:
`cookbook_d3_label_present`, `cookbook_baseline_hash_captured`,
`cookbook_baseline_hash_matches_readme_d3`,
`cookbook_live_reprohash_matches_index_notes`, and `eval_csv_323_of_323`.
The candidate run used an ext4 `/tmp` and explicit Playwright Chromium for the
local detector after disk-quota and browser-launch failures in earlier runs.
Its Playwright check and all four Impeccable checks passed. Neither unchanged
legacy verifier gained a failure versus the clean base.

Both required invocations of `verify_dynamic_eval_counts.sh` exited 0 with
`SUMMARY pass_count=19 fail_count=0`:

| `PORT` | `CHILD_PORT` | Expand2 | Live Go eval | Preview |
| --- | --- | --- | --- | --- |
| 19481 | 19483 | 18/0, exit 0 | 365/365, zero skips | `/` and `/api/v1/manifest` HTTP 200 |
| 19484 | 19485 | 18/0, exit 0 | 365/365, zero skips | `/` and `/api/v1/manifest` HTTP 200 |

An extra run on 19485/19480 overlapped the second run's child port and failed
its preview and port-release checks; both required runs passed their own
port-release checks. `ss -H -ltn 'sport >= :19480 and sport <= :19489'` printed nothing
after the final run.
