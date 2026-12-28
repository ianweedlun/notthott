# CI premise fix — 2026-12-27

Base: `91359a1a217a1cf7e5edc41908e4aad3b7b0f2b26186f0cedca91ad5b80735ee`.

## Baseline and intent

The card's GitHub Actions measurements put the serial `Unit tests` step at
284–304 s (representative run: 298 s), versus about 30 s for the rest of the
`test` job. OpenAPI generation was about 1 s, the model asset gate 6 s, and
packaging smoke 6–7 s. The `head` job took 28–43 s. Those existing gates and both
job names are unchanged. The earlier host premise check measured 62.1 s with
eight workers versus 424.9 s summed per-module time.

CI now uses `--jobs 4` on the four-vCPU `ubuntu-latest` runner. Overlapping
independent test-module processes should shorten the unit step without pruning
tests; the eight-worker host time below is not a GitHub timing forecast.
No Actions run was started for this local-only candidate.

## Python retention and runner checks

On the host with `/usr/bin/python3` 3.14.8 and an ext4 `TMPDIR`:

```text
$ PYTHONDONTWRITEBYTECODE=1 /usr/bin/python3 scripts/run_unittest_parallel.py --root toolkit --jobs 8
UNIT_PARALLEL_SUMMARY modules=73/73 tests=1012 failed_modules=0 wall_seconds=88.17
```

Exit 0. Independently, from `toolkit/`, `unittest.TestLoader().discover("tests")`
returned `countTestCases() == 1012` with no loader errors. The exact equality
`1012 == 1012` shows no discoverable test cases were dropped by sharding;
standard unittest skips retain their usual semantics.

`PYTHONDONTWRITEBYTECODE=1 /usr/bin/python3 -m unittest scripts.test_run_unittest_parallel -v`
exited 0 (`Ran 7 tests in 2.190s`, `OK`): all-pass counts and sorted output,
deliberate failure without stopping later modules, timeout with partial output
and child/TMPDIR cleanup, empty discovery failure, four-way execution under the
1.3 s bound, exit-zero child without a summary rejected, and pattern/external
symlink handling with an allowed unittest skip. The all-pass probe failed before
the runner existed.

## Workflow and shell gates

- Unchanged `bash scripts/verify_ci_csv_gate.sh`: exit 0,
  `SUMMARY pass_count=23 fail_count=0`.
- Direct `ci_change_gate.sh` probes: `scripts/run_unittest_parallel.py` returned
  `changed=true`; a valid synthetic `toolkit/validation/ask-eval-19-test.csv`
  and an unrelated shell script path each returned `changed=false`.
- PyYAML 6.0.3 parsed both workflows (base and candidate); after accounting for
  three authorized `run` edits the parsed documents were equal. `bash -n`
  passed for all 13 candidate `run` blocks. The zero-context workflow diff
  showed only the guard insertion after base line 47, the run replacement on
  line 88, and the two-line insertion after line 146.
- In a temporary Git repository, the extracted PR detection block returned
  exit 1 with the expected diagnostic and no `GITHUB_OUTPUT` for a new verify
  script and a rename to a new verify path. The base accepted both. An edit to
  an existing verify script, an ordinary script addition, and a valid CSV each
  passed with exactly one `changed=false` output line. A runner change passed
  with exactly one `changed=true` line. The push branch passed with exactly
  one `changed=true` line even with a new verify path present.

## Go and generated output

From `head/` with `DSN` and `NOTTHOTT_DSN` unset: `go tool templ version`
reported `v0.3.1118`, `go tool templ generate` reported `updates=0`, and
`git diff --exit-code` returned 0. `go build ./...`, `go vet ./...`, and
`go test -count=1 ./...` exited 0 (51 packages `ok`, four with no test files).
This was default CI mode, not a live PostgreSQL verification.
