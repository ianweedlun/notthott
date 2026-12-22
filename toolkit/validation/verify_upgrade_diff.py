#!/usr/bin/env python3
"""Independent re-count of the keyed row diff used by the upgrade dry-run.

`diff_upgrade.py` builds the authoritative report. This script recomputes the
same headline numbers with plain SQL — one keyed join per table, no shared
Python code — so a bug in the diff engine cannot silently agree with itself.
It is a cross-check, not a replacement: run it for the tables that matter to
the review (Spell, SpellName, Item, ItemSparse, Achievement by default).

Method per table, both exports opened read-only (the older one ATTACHed as
`left` with an absolute path):

    shared   = columns present in both exports
    key      = `_columns.is_id` columns (fallback: declared PRIMARY KEY)
    added    = rows in new whose key has no old row
    removed  = rows in old whose key has no new row
    modified = keys on both sides where any shared column differs
               (SQLite `IS NOT`, so NULL vs value counts as a change)
    cells    = per-column `SUM(col IS NOT col)` over the keyed join

Usage:
    python3 toolkit/validation/verify_upgrade_diff.py \
        --old /path/old.sqlite --new /path/new.sqlite \
        --tables Spell,SpellName,Item,ItemSparse,Achievement \
        --compare /path/upgrade-diff-02-raw.json --json /path/verify-02.json

Exit 0 when every recomputed figure matches the report (or no --compare was
given), 1 on a disagreement, 2 on usage/read error.
"""

from __future__ import annotations

import argparse
import json
import sqlite3
import sys
from pathlib import Path
from typing import Any

DEFAULT_TABLES = ("Spell", "SpellName", "Item", "ItemSparse", "Achievement")


def quote(identifier: str) -> str:
    return '"' + identifier.replace('"', '""') + '"'


def open_ro(path: str) -> sqlite3.Connection:
    return sqlite3.connect(f"file:{Path(path).resolve()}?mode=ro", uri=True)


def columns(conn: sqlite3.Connection, table: str, schema: str) -> list[str]:
    return [row[1] for row in conn.execute(f"PRAGMA {schema}.table_info({quote(table)})")]


def key_columns(conn: sqlite3.Connection, table: str) -> list[str]:
    try:
        rows = [
            row[0]
            for row in conn.execute(
                'SELECT column_name FROM _columns WHERE table_name = ? AND is_id = 1 ORDER BY "ordinal"',
                (table,),
            )
        ]
    except sqlite3.Error:
        rows = []
    if rows:
        return rows
    return [
        row[1]
        for row in conn.execute(f"PRAGMA main.table_info({quote(table)})")
        if row[5]
    ]


def scalar(conn: sqlite3.Connection, sql: str, params: tuple = ()) -> int:
    return int(conn.execute(sql, params).fetchone()[0] or 0)


def compare_table(conn: sqlite3.Connection, table: str) -> dict[str, Any]:
    qn = quote(table)
    old_cols = columns(conn, table, "left")
    new_cols = columns(conn, table, "main")
    shared = [c for c in old_cols if c in new_cols]
    key = [c for c in key_columns(conn, table) if c in shared]

    result: dict[str, Any] = {
        "table": table,
        "old_count": scalar(conn, f"SELECT COUNT(*) FROM left.{qn}"),
        "new_count": scalar(conn, f"SELECT COUNT(*) FROM main.{qn}"),
        "columns_shared": len(shared),
        "key": key,
    }
    if not key:
        result["error"] = "no key column; the tool falls back to a set-based compare"
        return result

    on = " AND ".join(f"o.{quote(k)} IS m.{quote(k)}" for k in key)
    differs = " OR ".join(f"o.{quote(c)} IS NOT m.{quote(c)}" for c in shared)

    result["duplicate_keys_old"] = scalar(
        conn,
        f"SELECT COUNT(*) - COUNT(DISTINCT "
        + "||char(31)||".join(f"CAST({quote(k)} AS TEXT)" for k in key)
        + f") FROM left.{qn}",
    )
    result["duplicate_keys_new"] = scalar(
        conn,
        f"SELECT COUNT(*) - COUNT(DISTINCT "
        + "||char(31)||".join(f"CAST({quote(k)} AS TEXT)" for k in key)
        + f") FROM main.{qn}",
    )
    result["rows_added"] = scalar(
        conn,
        f"SELECT COUNT(*) FROM main.{qn} m WHERE NOT EXISTS "
        f"(SELECT 1 FROM left.{qn} o WHERE {on})",
    )
    result["rows_removed"] = scalar(
        conn,
        f"SELECT COUNT(*) FROM left.{qn} o WHERE NOT EXISTS "
        f"(SELECT 1 FROM main.{qn} m WHERE {on})",
    )
    result["rows_modified"] = scalar(
        conn,
        f"SELECT COUNT(*) FROM main.{qn} m JOIN left.{qn} o ON {on} WHERE {differs}",
    )
    cell_row = conn.execute(
        "SELECT "
        + ", ".join(f"SUM(o.{quote(c)} IS NOT m.{quote(c)})" for c in shared)
        + f" FROM main.{qn} m JOIN left.{qn} o ON {on}"
    ).fetchone()
    cells = {c: int(v or 0) for c, v in zip(shared, cell_row) if v}
    result["cells_changed"] = dict(sorted(cells.items(), key=lambda kv: -kv[1]))
    result["cells_changed_total"] = sum(cells.values())
    result["delta"] = result["new_count"] - result["old_count"]
    return result


def check_against_report(result: dict[str, Any], report_table: dict[str, Any]) -> dict[str, bool]:
    """Compare recomputed figures with the tool's per-table entry."""
    checks = {
        "old_count": result["old_count"] == report_table.get("old_count"),
        "new_count": result["new_count"] == report_table.get("new_count"),
        "rows_added": result["rows_added"] == report_table.get("rows_added"),
        "rows_removed": result["rows_removed"] == report_table.get("rows_removed"),
        "rows_modified": result["rows_modified"] == report_table.get("rows_modified"),
        "cells_changed_total": result["cells_changed_total"]
        == sum((report_table.get("cells_changed") or {}).values()),
    }
    return checks


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Recompute the keyed upgrade diff independently")
    parser.add_argument("--old", required=True, help="older build export (read-only, attached)")
    parser.add_argument("--new", required=True, help="newer build export (read-only, main)")
    parser.add_argument(
        "--tables",
        default=",".join(DEFAULT_TABLES),
        help="comma-separated tables to recompute",
    )
    parser.add_argument("--compare", help="diff_upgrade JSON report to cross-check against")
    parser.add_argument("--json", help="write the recomputed figures here")
    args = parser.parse_args(argv)

    old = Path(args.old).resolve()
    new = Path(args.new).resolve()
    if not old.is_file() or not new.is_file():
        print("verify: export path does not exist", file=sys.stderr)
        return 2

    conn = open_ro(str(new))
    conn.execute(f"ATTACH DATABASE 'file:{old}?mode=ro' AS left")
    results: list[dict[str, Any]] = []
    failures: list[str] = []
    try:
        report_tables: dict[str, dict[str, Any]] = {}
        if args.compare:
            report = json.loads(Path(args.compare).read_text(encoding="utf-8"))
            results_by_name = {t["table"]: t for t in report.get("table_details", [])}
            for name in report.get("tables", {}).get("only_old", []):
                results_by_name.setdefault(name, {})
            report_tables = results_by_name

        for table in [t.strip() for t in args.tables.split(",") if t.strip()]:
            try:
                result = compare_table(conn, table)
            except sqlite3.Error as exc:
                print(f"verify: cannot compare {table}: {exc}", file=sys.stderr)
                return 2
            if args.compare:
                if table not in report_tables:
                    result["matches_report"] = False
                    result["report_note"] = "table absent from report"
                    failures.append(f"{table}: absent from report")
                else:
                    checks = check_against_report(result, report_tables[table])
                    result["matches_report"] = all(checks.values())
                    result["report_checks"] = checks
                    for name, ok in checks.items():
                        if not ok:
                            failures.append(
                                f"{table}.{name}: recomputed {result.get(name)} vs report "
                                f"{report_tables[table].get(name)}"
                            )
            results.append(result)
    finally:
        conn.close()

    for r in results:
        status = "" if "matches_report" not in r else (" OK" if r["matches_report"] else " FAIL")
        print(
            f"{r['table']}: {r['old_count']} -> {r['new_count']} "
            f"(+{r.get('rows_added', 0)}/-{r.get('rows_removed', 0)} "
            f"~{r.get('rows_modified', 0)}, {r.get('cells_changed_total', 0)} cells){status}"
        )

    payload = {
        "old": str(old),
        "new": str(new),
        "tables": results,
        "matches_report": all(r.get("matches_report", True) for r in results),
        "failures": failures,
    }
    if args.json:
        Path(args.json).write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")
    if failures:
        print("disagreement:", *failures, sep="\n  ", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
