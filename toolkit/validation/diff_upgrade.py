#!/usr/bin/env python3
"""Diff two exports of *different* builds: table sets, schema, counts and rows.

Usage:
    python3 diff_upgrade.py OLD.sqlite NEW.sqlite [--json out.json] [--top 20]

Where `diff_exports.py` answers "is this the same build reproducible?", this
answers "what changed between build A and build B?":

1. table sets: tables only in the old export (dropped) and only in the new one
   (added);
2. schema: per common table, columns only on one side, and columns whose type
   changed;
3. counts: per common table, row-count deltas;
4. rows: per common table with an id column, added / removed / modified ids and
   per-column changed-cell counts; tables without an id column fall back to a
   set-based ``EXCEPT`` both ways, which de-duplicates identical rows and so
   cannot see a modified duplicate.

Both exports are opened read-only; nothing is written except the optional JSON
report. Exit 0 when the report was produced, 2 on usage/read error, 1 when a
table could not be read (the report is still written).
"""

from __future__ import annotations

import argparse
import json
import sqlite3
import sys
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

META_TABLES = {"_meta", "_hotfixes", "_tables", "_columns"}

META_KEYS = (
    "product",
    "build_version",
    "build_key",
    "locale",
    "source",
    "dbcache_status",
    "defs_origin",
    "defs_wowdbdefs_commit",
    "tool_version",
    "exported_at",
)


def quote(identifier: str) -> str:
    return '"' + identifier.replace('"', '""') + '"'


def open_ro(path: str) -> sqlite3.Connection:
    conn = sqlite3.connect(f"file:{Path(path).resolve()}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn


def meta(conn: sqlite3.Connection) -> dict[str, str]:
    try:
        rows = conn.execute("SELECT key, value FROM _meta").fetchall()
    except sqlite3.Error:
        return {}
    found = {r["key"]: r["value"] for r in rows}
    return {k: found[k] for k in META_KEYS if k in found}


def table_names(conn: sqlite3.Connection) -> list[str]:
    return [
        r[0]
        for r in conn.execute(
            "SELECT name FROM sqlite_master WHERE type='table' "
            "AND name NOT LIKE 'sqlite_%' ORDER BY name"
        )
        if r[0] not in META_TABLES
    ]


def columns(conn: sqlite3.Connection, table: str) -> dict[str, str]:
    """name -> declared type, in ordinal order."""
    return {
        r["name"]: (r["type"] or "").upper()
        for r in conn.execute(f"PRAGMA main.table_info({quote(table)})")
    }


def id_columns(conn: sqlite3.Connection, table: str) -> list[str]:
    """Key columns: `_columns` metadata first, then the declared PRIMARY KEY.

    `_columns` is written by the exporter and is authoritative; a hand-built or
    partial export can lack it, so fall back to the SQLite table declaration
    rather than silently degrading every table to a set-based compare.
    """
    try:
        rows = conn.execute(
            'SELECT column_name FROM _columns WHERE table_name = ? AND is_id = 1 ORDER BY "ordinal"',
            (table,),
        ).fetchall()
    except sqlite3.Error:
        rows = []
    if rows:
        return [r[0] for r in rows]
    try:
        pk = [
            r["name"]
            for r in conn.execute(f"PRAGMA main.table_info({quote(table)})")
            if (r["pk"] or 0) > 0
        ]
    except sqlite3.Error:
        return []
    return pk


def table_meta(conn: sqlite3.Connection) -> dict[str, dict[str, Any]]:
    """Per-table export metadata from `_tables` (empty when the table is absent)."""
    try:
        rows = conn.execute(
            "SELECT table_name, status, error, base_rows, skipped_rows, skipped_sections FROM _tables"
        ).fetchall()
    except sqlite3.Error:
        return {}
    return {
        r["table_name"]: {
            "status": r["status"],
            "error": r["error"],
            "base_rows": r["base_rows"],
            "skipped_rows": r["skipped_rows"],
            "skipped_sections": r["skipped_sections"],
        }
        for r in rows
    }


def _key_expr(key: list[str]) -> str:
    return "||char(31)||".join(f'COALESCE(CAST({quote(k)} AS TEXT),"")' for k in key)


def compare_table(
    old: sqlite3.Connection,
    new: sqlite3.Connection,
    table: str,
    old_cols: dict[str, str],
    new_cols: dict[str, str],
) -> dict[str, Any]:
    qn = quote(table)
    result: dict[str, Any] = {"table": table}
    old_count = old.execute(f"SELECT COUNT(*) FROM main.{qn}").fetchone()[0]
    new_count = new.execute(f"SELECT COUNT(*) FROM main.{qn}").fetchone()[0]
    result["old_count"] = old_count
    result["new_count"] = new_count
    result["delta"] = new_count - old_count

    shared = [c for c in old_cols if c in new_cols]
    schema_same = list(old_cols) == list(new_cols) and old_cols == new_cols
    key = [c for c in id_columns(new, table) if c in shared] or [
        c for c in id_columns(old, table) if c in shared
    ]

    if not schema_same:
        result["columns_added"] = [c for c in new_cols if c not in old_cols]
        result["columns_removed"] = [c for c in old_cols if c not in new_cols]
        result["columns_retyped"] = [
            {"column": c, "old": old_cols[c], "new": new_cols[c]}
            for c in shared
            if old_cols[c] != new_cols[c]
        ]
        result["columns_reordered"] = [
            c for c in shared if list(old_cols).index(c) != list(new_cols).index(c)
        ]

    if key and shared:
        # Keyed compare on shared columns; a schema addition/removal still allows
        # id-level and cell-level comparison on the columns both sides have.
        # Keyed compare: added/removed ids plus per-column changed cells.
        sel = ", ".join(quote(c) for c in shared)
        key_pos = [shared.index(c) for c in key]
        old_rows = {
            tuple(row[p] for p in key_pos): tuple(row)
            for row in old.execute(f"SELECT {sel} FROM main.{qn}")
        }
        added = removed = modified = 0
        cells: dict[str, int] = {}
        sample: list[dict[str, Any]] = []
        for row in new.execute(f"SELECT {sel} FROM main.{qn}"):
            k = tuple(row[p] for p in key_pos)
            before = old_rows.pop(k, None)
            if before is None:
                added += 1
                continue
            if before == tuple(row):
                continue
            modified += 1
            changed = [c for c, a, b in zip(shared, before, row) if a != b]
            for c in changed:
                cells[c] = cells.get(c, 0) + 1
            if len(sample) < 10:
                sample.append(
                    {
                        "id": "|".join(str(v) for v in k),
                        "changed": changed[:12],
                        "before": {
                            c: before[shared.index(c)] for c in changed[:6]
                        },
                        "after": {c: row[shared.index(c)] for c in changed[:6]},
                    }
                )
        removed = len(old_rows)
        result["key"] = key
        result["rows_added"] = added
        result["rows_removed"] = removed
        result["rows_modified"] = modified
        result["cells_changed"] = dict(sorted(cells.items(), key=lambda kv: -kv[1]))
        result["sample_changes"] = sample
        result["changed"] = bool(added or removed or modified)
        return result

    # Fallback: set-based compare on shared columns (counts identical rows once).
    col_list = ", ".join(quote(c) for c in shared)
    only_old = new.execute(
        f"SELECT COUNT(*) FROM (SELECT {col_list} FROM left.{qn} EXCEPT SELECT {col_list} FROM main.{qn})"
    ).fetchone()[0]
    only_new = new.execute(
        f"SELECT COUNT(*) FROM (SELECT {col_list} FROM main.{qn} EXCEPT SELECT {col_list} FROM left.{qn})"
    ).fetchone()[0]
    result["key"] = []
    result["rows_only_old"] = only_old
    result["rows_only_new"] = only_new
    result["changed"] = bool(only_old or only_new or result["delta"])
    return result


def run(old_path: str, new_path: str) -> dict[str, Any]:
    old = open_ro(old_path)
    new = open_ro(new_path)
    new.execute(f"ATTACH DATABASE '{Path(old_path).resolve()}' AS left")
    try:
        old_tables = set(table_names(old))
        new_tables = set(table_names(new))
        common = sorted(old_tables & new_tables)
        only_old = sorted(old_tables - new_tables)
        only_new = sorted(new_tables - old_tables)

        old_meta = table_meta(old)
        new_meta = table_meta(new)

        tables: list[dict[str, Any]] = []
        problems: list[dict[str, Any]] = []
        for table in common:
            try:
                info = compare_table(
                    old, new, table, columns(old, table), columns(new, table)
                )
                info["old_status"] = old_meta.get(table, {}).get("status")
                info["new_status"] = new_meta.get(table, {}).get("status")
                info["skipped_old"] = old_meta.get(table, {}).get("skipped_rows")
                info["skipped_new"] = new_meta.get(table, {}).get("skipped_rows")
                info["skipped_delta"] = (info["skipped_new"] or 0) - (info["skipped_old"] or 0)
                tables.append(info)
            except sqlite3.Error as exc:
                problems.append({"table": table, "error": str(exc)})

        changed_tables = [t for t in tables if t.get("changed")]
        added_rows = sum(t.get("rows_added", 0) for t in tables)
        removed_rows = sum(t.get("rows_removed", 0) for t in tables)
        modified_rows = sum(t.get("rows_modified", 0) for t in tables)
        changed_cells = sum(sum(t.get("cells_changed", {}).values()) for t in tables)

        # Counts come from the per-table compare for common tables plus a direct
        # count for the tables that exist on only one side.
        old_rows_total = sum(t["old_count"] for t in tables)
        new_rows_total = sum(t["new_count"] for t in tables)
        for name in only_old:
            old_rows_total += old.execute(f"SELECT COUNT(*) FROM main.{quote(name)}").fetchone()[0]
        for name in only_new:
            new_rows_total += new.execute(f"SELECT COUNT(*) FROM main.{quote(name)}").fetchone()[0]
        skipped_old = sum((m or {}).get("skipped_rows") or 0 for m in old_meta.values())
        skipped_new = sum((m or {}).get("skipped_rows") or 0 for m in new_meta.values())

        report = {
            "generated_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
            "old": {"path": str(Path(old_path).resolve()), "meta": meta(old)},
            "new": {"path": str(Path(new_path).resolve()), "meta": meta(new)},
            "tables": {
                "old": len(old_tables),
                "new": len(new_tables),
                "common": len(common),
                "only_old": only_old,
                "only_new": only_new,
                "only_old_meta": {name: old_meta.get(name, {}) for name in only_old},
                "only_new_meta": {name: new_meta.get(name, {}) for name in only_new},
                "unexported": {
                    "old": {
                        name: m
                        for name, m in old_meta.items()
                        if name not in old_tables and name not in META_TABLES
                    },
                    "new": {
                        name: m
                        for name, m in new_meta.items()
                        if name not in new_tables and name not in META_TABLES
                    },
                },
            },
            "schema": {
                "tables_with_schema_change": [
                    t["table"]
                    for t in tables
                    if t.get("columns_added")
                    or t.get("columns_removed")
                    or t.get("columns_retyped")
                    or t.get("columns_reordered")
                ],
                "details": [
                    {
                        k: t[k]
                        for k in (
                            "table",
                            "columns_added",
                            "columns_removed",
                            "columns_retyped",
                            "columns_reordered",
                        )
                        if k in t
                    }
                    for t in tables
                    if t.get("columns_added")
                    or t.get("columns_removed")
                    or t.get("columns_retyped")
                    or t.get("columns_reordered")
                ],
            },
            "totals": {
                "tables_compared": len(tables),
                "tables_changed": len(changed_tables),
                "rows_added": added_rows,
                "rows_removed": removed_rows,
                "rows_modified": modified_rows,
                "cells_changed": changed_cells,
                "data_rows_old": old_rows_total,
                "data_rows_new": new_rows_total,
                "data_rows_delta": new_rows_total - old_rows_total,
                "skipped_rows_old": skipped_old,
                "skipped_rows_new": skipped_new,
                "skipped_rows_delta": skipped_new - skipped_old,
            },
            "changed_tables": [
                {
                    k: t[k]
                    for k in (
                        "table",
                        "old_count",
                        "new_count",
                        "delta",
                        "rows_added",
                        "rows_removed",
                        "rows_modified",
                        "cells_changed",
                        "rows_only_old",
                        "rows_only_new",
                        "old_status",
                        "new_status",
                        "skipped_old",
                        "skipped_new",
                        "skipped_delta",
                    )
                    if k in t
                }
                for t in sorted(
                    changed_tables,
                    key=lambda t: -(t.get("rows_modified", 0) + abs(t.get("delta", 0))),
                )
            ],
            "table_details": tables,
            "problems": problems,
        }
        return report
    finally:
        old.close()
        new.close()


def _fmt(n: Any) -> str:
    if n is None:
        return "—"
    if isinstance(n, int):
        return f"{n:,}"
    return str(n)


def write_markdown(report: dict[str, Any], path: str, top: int = 15) -> None:
    """Render the report as a reviewable markdown summary (tables + movers)."""
    old = report["old"]["meta"]
    new = report["new"]["meta"]
    t = report["tables"]
    tot = report["totals"]
    lines: list[str] = []
    w = lines.append

    w(f"# Upgrade diff: {old.get('build_version', '?')} → {new.get('build_version', '?')}")
    w("")
    w(f"Generated: {report['generated_at']}  ")
    w("")
    w("| | Old | New |")
    w("|---|---|---|")
    w(f"| Build | `{old.get('build_version')}` | `{new.get('build_version')}` |")
    w(f"| Build key | `{old.get('build_key')}` | `{new.get('build_key')}` |")
    w(f"| Source | `{old.get('source')}` | `{new.get('source')}` |")
    w(f"| DBCache | `{old.get('dbcache_status')}` | `{new.get('dbcache_status')}` |")
    w(f"| Export | `{old.get('exported_at')}` | `{new.get('exported_at')}` |")
    w("")
    w("| Measure | Old | New | Delta |")
    w("|---|---:|---:|---:|")
    w(f"| Data tables | {_fmt(t['old'])} | {_fmt(t['new'])} | {t['new'] - t['old']:+d} |")
    w(f"| Data rows | {_fmt(tot['data_rows_old'])} | {_fmt(tot['data_rows_new'])} | {tot['data_rows_delta']:+,} |")
    w(f"| Skipped rows | {_fmt(tot['skipped_rows_old'])} | {_fmt(tot['skipped_rows_new'])} | {tot['skipped_rows_delta']:+,} |")
    w(f"| Rows added / removed / modified (keyed) | {_fmt(tot['rows_added'])} / {_fmt(tot['rows_removed'])} / {_fmt(tot['rows_modified'])} | | |")
    w(f"| Cells changed | {_fmt(tot['cells_changed'])} | | |")
    w("")
    w("## Table set")
    w("")
    if t["only_old"] or t["only_new"]:
        w("| Direction | Table | Status (own export) | Rows |")
        w("|---|---|---|---:|")
        for name in t["only_old"]:
            meta = (t.get("only_old_meta") or {}).get(name, {})
            w(f"| only in old | `{name}` | {meta.get('status', '—')} | {_fmt(meta.get('base_rows'))} |")
        for name in t["only_new"]:
            meta = (t.get("only_new_meta") or {}).get(name, {})
            w(f"| only in new | `{name}` | {meta.get('status', '—')} | {_fmt(meta.get('base_rows'))} |")
    else:
        w("No tables added or removed.")
    w("")
    unexported = t.get("unexported") or {}
    if unexported.get("old") or unexported.get("new"):
        w("Tables listed in export metadata (`_tables`) but absent from the database:")
        w("")
        w("| Side | Table | Status | Error |")
        w("|---|---|---|---|")
        for side in ("old", "new"):
            for name, meta in (unexported.get(side) or {}).items():
                w(f"| {side} | `{name}` | {meta.get('status')} | {meta.get('error') or '—'} |")
        w("")
    w("## Schema changes")
    w("")
    details = report["schema"]["details"]
    if details:
        w("| Table | Added | Removed | Retyped | Reordered |")
        w("|---|---|---|---|---|")
        for d in details:
            w(
                f"| `{d['table']}` | {', '.join(d.get('columns_added', [])) or '—'} "
                f"| {', '.join(d.get('columns_removed', [])) or '—'} "
                f"| {', '.join(x['column'] for x in d.get('columns_retyped', [])) or '—'} "
                f"| {len(d.get('columns_reordered', []))} |"
            )
    else:
        w("No column additions, removals, retypes, or reorderings in common tables.")
    w("")
    w(f"## Table movers (top {top} by absolute row delta)")
    w("")
    w("| Table | Old | New | Delta | +Ids | −Ids | ~Rows | Cells |")
    w("|---|---:|---:|---:|---:|---:|---:|---:|")
    movers = sorted(
        report["changed_tables"], key=lambda r: -abs(r.get("delta", 0))
    )[:top]
    for r in movers:
        w(
            f"| `{r['table']}` | {_fmt(r['old_count'])} | {_fmt(r['new_count'])} "
            f"| {r['delta']:+,} | {_fmt(r.get('rows_added'))} | {_fmt(r.get('rows_removed'))} "
            f"| {_fmt(r.get('rows_modified'))} | {_fmt(sum((r.get('cells_changed') or {}).values()))} |"
        )
    w("")
    w(f"## Most-modified tables (top {top} by modified rows + changed cells)")
    w("")
    w("| Table | ~Rows | Cells | Columns |")
    w("|---|---:|---:|---|")
    mods = sorted(
        report["changed_tables"],
        key=lambda r: -(r.get("rows_modified", 0) + sum((r.get("cells_changed") or {}).values())),
    )[:top]
    for r in mods:
        cols = ", ".join(list((r.get("cells_changed") or {}))[:6]) or "—"
        w(f"| `{r['table']}` | {_fmt(r.get('rows_modified'))} | {_fmt(sum((r.get('cells_changed') or {}).values()))} | {cols} |")
    w("")
    w("## Skipped-row deltas (top movers)")
    w("")
    w("| Table | Old | New | Delta |")
    w("|---|---:|---:|---:|")
    skips = sorted(
        [r for r in report["table_details"] if r.get("skipped_delta")],
        key=lambda r: -abs(r["skipped_delta"]),
    )[:top]
    for r in skips:
        w(f"| `{r['table']}` | {_fmt(r.get('skipped_old') or 0)} | {_fmt(r.get('skipped_new') or 0)} | {r['skipped_delta']:+,} |")
    if not skips:
        w("| — | | | |")
    w("")
    if report["problems"]:
        w("## Problems")
        w("")
        for p in report["problems"]:
            w(f"- `{p['table']}`: {p['error']}")
        w("")
    Path(path).write_text("\n".join(lines) + "\n", encoding="utf-8")


def main() -> int:
    parser = argparse.ArgumentParser(description="Diff two exports of different builds")
    parser.add_argument("old", help="older build export")
    parser.add_argument("new", help="newer build export")
    parser.add_argument("--json", help="write the full report here")
    parser.add_argument("--md", help="write a markdown summary here")
    parser.add_argument("--top", type=int, default=20, help="changed tables to print")
    args = parser.parse_args()

    try:
        report = run(args.old, args.new)
    except (OSError, sqlite3.Error) as exc:
        print(f"upgrade-diff: cannot read export: {exc}", file=sys.stderr)
        return 2

    t = report["tables"]
    tot = report["totals"]
    print(
        f"{t['old']} -> {t['new']} tables ({t['common']} common); "
        f"dropped={t['only_old']} added={t['only_new']}"
    )
    print(
        f"{tot['tables_changed']} of {tot['tables_compared']} common tables changed: "
        f"+{tot['rows_added']} rows, -{tot['rows_removed']}, ~{tot['rows_modified']} "
        f"({tot['cells_changed']} cells); data rows {tot['data_rows_old']} -> "
        f"{tot['data_rows_new']} ({tot['data_rows_delta']:+d}); skipped "
        f"{tot['skipped_rows_old']} -> {tot['skipped_rows_new']} ({tot['skipped_rows_delta']:+d})"
    )
    if report["schema"]["tables_with_schema_change"]:
        print("schema changes:", ", ".join(report["schema"]["tables_with_schema_change"]))
    for row in report["changed_tables"][: args.top]:
        print(
            f"  {row['table']}: {row['old_count']} -> {row['new_count']} "
            f"(+{row.get('rows_added', 0)}/-{row.get('rows_removed', 0)} "
            f"~{row.get('rows_modified', 0)})"
        )
    for problem in report["problems"][:5]:
        print(" PROBLEM", problem)

    if args.json:
        Path(args.json).write_text(
            json.dumps(report, indent=1, ensure_ascii=False, default=str) + "\n",
            encoding="utf-8",
        )
    if args.md:
        write_markdown(report, args.md)
    return 1 if report["problems"] else 0


if __name__ == "__main__":
    sys.exit(main())
