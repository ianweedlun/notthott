#!/usr/bin/env python3
"""Logically diff two SQLite exports: table counts and full-row EXCEPT both ways.

Usage:
    python3 diff_exports.py LEFT.sqlite RIGHT.sqlite [--json out.json]

The exports must use the same schema. This is a reproducibility/upgrade check,
not a substitute for comparing build/locale metadata: a clean diff of two
exports of the same build does not prove a new build/locale is equivalent.
"""

from __future__ import annotations

import argparse
import json
import sqlite3
import sys
from pathlib import Path

META_TABLES = {"_meta", "_hotfixes", "_tables"}


def quote(identifier: str) -> str:
    return '"' + identifier.replace('"', '""') + '"'


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("left", help="export to diff against (attached as LEFT)")
    parser.add_argument("right", help="export to inspect (main)")
    parser.add_argument("--json", help="write the full result here")
    args = parser.parse_args()

    right = sqlite3.connect(f"file:{Path(args.right).resolve()}?mode=ro", uri=True)
    right.execute(f"ATTACH DATABASE '{Path(args.left).resolve()}' AS left")
    right.row_factory = sqlite3.Row

    tables = [
        row[0]
        for row in right.execute(
            "SELECT name FROM sqlite_master WHERE type='table' "
            "AND name NOT LIKE 'sqlite_%' AND name NOT IN ('_meta','_hotfixes','_tables') "
            "ORDER BY name"
        )
    ]

    count_diffs: list[dict] = []
    row_diffs: list[dict] = []
    problems: list[dict] = []
    for table in tables:
        qn = quote(table)
        try:
            right_count = right.execute(f"SELECT COUNT(*) FROM main.{qn}").fetchone()[0]
            left_count = right.execute(f"SELECT COUNT(*) FROM left.{qn}").fetchone()[0]
        except Exception as exc:
            problems.append({"table": table, "error": f"count: {exc}"})
            continue
        if right_count != left_count:
            count_diffs.append(
                {"table": table, "left": left_count, "right": right_count, "delta": right_count - left_count}
            )
        try:
            only_left = right.execute(
                f"SELECT COUNT(*) FROM (SELECT * FROM left.{qn} EXCEPT SELECT * FROM main.{qn})"
            ).fetchone()[0]
            only_right = right.execute(
                f"SELECT COUNT(*) FROM (SELECT * FROM main.{qn} EXCEPT SELECT * FROM left.{qn})"
            ).fetchone()[0]
        except Exception as exc:
            problems.append({"table": table, "error": f"EXCEPT: {exc}"})
            continue
        if only_left or only_right:
            row_diffs.append(
                {"table": table, "only_left": only_left, "only_right": only_right}
            )

    result = {
        "left": str(args.left),
        "right": str(args.right),
        "data_tables": len(tables),
        "count_diffs": count_diffs,
        "row_diffs": row_diffs,
        "problems": problems,
        "clean": not count_diffs and not row_diffs and not problems,
    }
    print(
        f"{len(tables)} data tables: {len(count_diffs)} count differences, "
        f"{len(row_diffs)} row differences, {len(problems)} problems; "
        f"clean={result['clean']}"
    )
    for row in sorted(row_diffs, key=lambda r: r["only_left"] + r["only_right"], reverse=True)[:20]:
        print(" ROW DIFF", row)
    for row in sorted(count_diffs, key=lambda r: abs(r["delta"]), reverse=True)[:20]:
        print(" COUNT DIFF", row)
    for row in problems[:10]:
        print(" PROBLEM", row)

    if args.json:
        Path(args.json).write_text(json.dumps(result, indent=1) + "\n")
    right.close()
    return 0 if result["clean"] else 1


if __name__ == "__main__":
    sys.exit(main())