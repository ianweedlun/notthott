# CI CSV fast path — 2026-12-27

## Observed GitHub Actions baseline

These are historical runs of the **old** workflow, checked with `gh run view --json event,jobs,url`:

| Event | `test` job | `Unit tests` step |
| --- | --- | --- |
| [#440, zone and item-set comparisons](https://github.com/ianweedlun/notthott/actions/runs/52178927347/job/161351471570) | 336 s (344 s for the workflow run) | Success, 301 s (22:09:19–22:14:20 UTC) |
| [Main push after #440](https://github.com/ianweedlun/notthott/actions/runs/52179643976/job/161353775129) | 339 s | Success, 310 s (22:15:08–22:20:18 UTC) |
| [#439, homepage change with no toolkit files](https://github.com/ianweedlun/notthott/actions/runs/52177050041/job/161345454562) | 6 s | Skipped |

The only toolkit change in #440 was `toolkit/validation/ask-eval-17-compare-kinds.csv`. Searching `toolkit/tests/` for `ask-eval-` and `validation/` found a comment about mirrored cases and Markdown path fixtures, not a reader of the eval CSV rows. The new fast path has been exercised locally; its GitHub Actions latency has not yet been measured.

## Exact workflow change

```diff
@@ -39,2 +39,3 @@ jobs:
         run: |
+          set -euo pipefail
           if [ "$EVENT_NAME" != "pull_request" ]; then
@@ -45,9 +46,4 @@ jobs:
             BASE="$(git merge-base HEAD FETCH_HEAD)"
-            if git diff --name-only "$BASE" HEAD -- \
-                 toolkit scripts/smoke_install.sh .github/workflows/ci.yml \
-                 | grep -q .; then
-              echo "changed=true" >> "$GITHUB_OUTPUT"
-            else
-              echo "changed=false" >> "$GITHUB_OUTPUT"
-            fi
+            # Keep rename sources in the list so a moved toolkit file still counts.
+            git diff --name-only --no-renames "$BASE" HEAD | bash scripts/ci_change_gate.sh
           fi
```

The required `test` job still reports a check; only its gated steps are skipped. The `head` job, check names, step conditions, and unconditional full run on a main push are unchanged. Toolkit Python, Markdown, pyproject, and other non-exempt toolkit paths still select the full Python suite, as do edits to the smoke script, gate script, and CI workflow. An ordinary validation CSV is exempt only if it has no CR bytes, contains a nonempty header and at least one data row, and every data row has the header's field count. Invalid CSV fails the detection step before emitting any result, including on mixed code/CSV diffs. Deleting a validation CSV selects the full suite. The script prints one decision to stdout and appends it to `GITHUB_OUTPUT` once when set; the workflow does not redirect stdout back into that file.

## Local verification

`bash scripts/verify_ci_csv_gate.sh` exited 0:

```text
PASS | valid LF CSV (changed=false)
PASS | CSV plus Go (changed=false)
PASS | GITHUB_OUTPUT appended exactly once
PASS | CRLF CSV (exit 1)
PASS | ragged CSV (exit 1)
PASS | ragged CSV plus Python (exit 1)
PASS | empty CSV header (exit 1)
PASS | header-only CSV (exit 1)
PASS | unclosed CSV quote (exit 1)
PASS | quoted comma and LF in a field (changed=false)
PASS | toolkit Python (changed=true)
PASS | toolkit pyproject (changed=true)
PASS | validation Markdown (changed=true)
PASS | smoke script (changed=true)
PASS | gate script (changed=true)
PASS | CI workflow (changed=true)
PASS | deleted CSV (changed=true)
PASS | empty input (changed=false)
PASS | docs plus Go (changed=false)
PASS | Go test only (changed=false)
PASS | Git-quoted path conservatively runs full suite (changed=true)
PASS | CSV outside the validation directory (changed=true)
PASS | workflow YAML: PyYAML 6.0.3 (/usr/bin/python3); test/head, guards, main branch and pipefail
SUMMARY pass_count=23 fail_count=0
```

The verifier ran before implementation and failed (`pass_count=0 fail_count=23`): the old workflow did not have the gate or `pipefail`. The parsed candidate and base YAML were identical after removing only the `test` detection step's `run` value. Running the parsed candidate block in a temporary Git repository also returned exit 0 with exactly one `changed=false` for an LF CSV PR, exit 1 with no output file for a CRLF CSV PR, and exit 0 with exactly one `changed=true` for a push.

- `bash -n` on both scripts, ShellCheck on both scripts, and `git diff --check`: exit 0.
- `go build ./...` from `head` with a temporary directory on ext4: exit 0.
- `PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s tests -p test_doc_lint.py -v` from `toolkit`: 9 passed. The full toolkit suite was not run locally; no toolkit files changed.
- No TCP listeners were started.
