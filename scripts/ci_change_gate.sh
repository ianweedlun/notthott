#!/usr/bin/env bash
set -euo pipefail

# Paths are relative to the checkout root, one per line as in git diff --name-only.
mapfile -t paths
changed=false
csv_paths=()
for path in "${paths[@]}"; do
    case "$path" in
        toolkit/validation/*/*)
            changed=true
            ;;
        toolkit/validation/*.csv)
            if [[ -L $path || -e $path ]]; then
                csv_paths+=("$path")
            else
                changed=true  # Deletion: do not take the fast path.
            fi
            ;;
        *.md|references/doc-lint-manifest.json|toolkit/*|'"toolkit/'*|scripts/smoke_install.sh|scripts/ci_change_gate.sh|scripts/run_unittest_parallel.py|.github/workflows/ci.yml)
            # Git C-quotes unusual names. Do not fast-path a quoted toolkit path.
            changed=true
            ;;
    esac
done

if ((${#csv_paths[@]})); then
    python3 - "${csv_paths[@]}" <<'PY'
import csv
import io
from pathlib import Path
import sys

for name in sys.argv[1:]:
    try:
        path = Path(name)
        if path.is_symlink() or not path.is_file():
            raise ValueError("expected a regular CSV file, not a symlink or special file")
        data = path.read_bytes()
        if b"\r" in data:
            raise ValueError("contains a CR byte; use LF line endings")
        rows = csv.reader(io.StringIO(data.decode("utf-8"), newline=""), strict=True)
        header = next(rows, [])
        if not any(field.strip() for field in header):
            raise ValueError("missing or empty header row")
        record = 1
        for record, row in enumerate(rows, start=2):
            if len(row) != len(header):
                raise ValueError(f"record {record}: expected {len(header)} fields, found {len(row)}")
        if record == 1:
            raise ValueError("expected at least one data row")
    except (OSError, ValueError, csv.Error) as error:
        sys.exit(f"{name}: {error}")
PY
fi

if [[ -n ${GITHUB_OUTPUT:-} ]]; then
    printf 'changed=%s\n' "$changed" >> "$GITHUB_OUTPUT"
fi
printf 'changed=%s\n' "$changed"
