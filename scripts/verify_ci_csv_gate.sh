#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
gate="$root/scripts/ci_change_gate.sh"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
cd "$tmp"
unset GITHUB_OUTPUT
mkdir -p toolkit/validation

pass=0 fail=0
check() {
    local label=$1 expected=$2 rc=0
    shift 2
    { if (($#)); then printf '%s\n' "$@"; fi; } |
        bash "$gate" >stdout 2>stderr || rc=$?
    if [[ $expected == reject ]]; then
        if ((rc != 0)) && [[ ! -s stdout ]] && grep -Fq -- "$1:" stderr; then
            printf 'PASS | %s (exit %s)\n' "$label" "$rc"
            ((pass+=1))
            return
        fi
    elif ((rc == 0)) && [[ ! -s stderr ]] && cmp -s stdout <(printf 'changed=%s\n' "$expected"); then
        printf 'PASS | %s (changed=%s)\n' "$label" "$expected"
        ((pass+=1))
        return
    fi
    printf 'FAIL | %s (expected %s, exit %s, stdout=%q, stderr=%q)\n' "$label" "$expected" "$rc" "$(<stdout)" "$(<stderr)"
    ((fail+=1))
}

csv=toolkit/validation/ask-eval-99-test.csv
mixed=toolkit/validation/ask-eval-14-expand2.csv
printf 'a,b\n1,2\n' > "$csv"
check 'valid LF CSV' false "$csv"
cp -- "$csv" "$mixed"
export GITHUB_OUTPUT="$tmp/github-output"
printf 'existing=value\n' > "$GITHUB_OUTPUT"
check 'CSV plus Go' false "$mixed" head/internal/askengine/engine.go
if cmp -s "$GITHUB_OUTPUT" <(printf 'existing=value\nchanged=false\n'); then
    printf 'PASS | GITHUB_OUTPUT appended exactly once\n'
    ((pass+=1))
else
    printf 'FAIL | GITHUB_OUTPUT did not append exactly once\n'
    ((fail+=1))
fi
unset GITHUB_OUTPUT
printf 'a,b\r\n1,2\r\n' > "$csv"
check 'CRLF CSV' reject "$csv"
printf 'a,b\n1,2,3\n' > "$csv"
check 'ragged CSV' reject "$csv"
check 'ragged CSV plus Python' reject "$csv" toolkit/notthott/server.py
printf '\n1,2\n' > "$csv"
check 'empty CSV header' reject "$csv"
printf 'a,b\n' > "$csv"
check 'header-only CSV' reject "$csv"
printf 'a,b\n1,"unterminated\n' > "$csv"
check 'unclosed CSV quote' reject "$csv"
printf 'a,b\n1,"two,\nlines"\n' > "$csv"
check 'quoted comma and LF in a field' false "$csv"
check 'toolkit Python' true toolkit/notthott/server.py
check 'toolkit pyproject' true toolkit/pyproject.toml
check 'validation Markdown' true toolkit/validation/VALIDATION-NOTES.md
check 'smoke script' true scripts/smoke_install.sh
check 'gate script' true scripts/ci_change_gate.sh
check 'CI workflow' true .github/workflows/ci.yml
check 'deleted CSV' true toolkit/validation/deleted.csv
check 'empty input' false
check 'docs plus Go' false docs/evidence/SOME-DOC.md head/foo.go
check 'Go test only' false head/internal/askengine/eval_test.go
check 'Git-quoted path conservatively runs full suite' true '"toolkit/validation/nonascii\303\251.csv"'
check 'CSV outside the validation directory' true toolkit/example.csv

verify_yaml() {
    local python
    for python in "${PYTHON_YAML:-python3}" /usr/bin/python3; do
        if "$python" -c 'import yaml' 2>/dev/null; then
            break
        fi
    done
    "$python" - "$root/.github/workflows/ci.yml" <<'PY'
import sys
from pathlib import Path

import yaml

workflow = yaml.safe_load(Path(sys.argv[1]).read_text(encoding="utf-8"))
triggers = workflow.get("on", workflow.get(True))  # PyYAML resolves plain `on` as a bool.
assert triggers == {"push": {"branches": ["main"]}, "pull_request": None}
jobs = workflow["jobs"]
assert set(jobs) == {"test", "head"}
assert all(job.get("name", key) == key for key, job in jobs.items())
steps = jobs["test"]["steps"]
conditions = [step["if"] for step in steps if "if" in step]
assert conditions == ["steps.code.outputs.changed == 'true'"] * 8
[detect] = [step for step in steps if step.get("id") == "code"]
assert detect["name"] == "Detect code changes"
assert '''if [ "$EVENT_NAME" != "pull_request" ]; then
  # Push to main: run everything.
  echo "changed=true" >> "$GITHUB_OUTPUT"
else
''' in detect["run"]
assert "set -euo pipefail" in detect["run"].splitlines()[0]
assert "| bash scripts/ci_change_gate.sh" in detect["run"]


def check_no_continue_on_error(node):
    if isinstance(node, dict):
        assert "continue-on-error" not in node
        for value in node.values():
            check_no_continue_on_error(value)
    elif isinstance(node, list):
        for value in node:
            check_no_continue_on_error(value)


check_no_continue_on_error(workflow)
print(f"PASS | workflow YAML: PyYAML {yaml.__version__} ({sys.executable}); test/head, guards, main branch and pipefail")
PY
}

if (set -e; verify_yaml); then
    ((pass+=1))
else
    printf 'FAIL | workflow YAML (requires Python with PyYAML; set PYTHON_YAML if needed)\n'
    ((fail+=1))
fi

printf 'SUMMARY pass_count=%s fail_count=%s\n' "$pass" "$fail"
((fail == 0))
