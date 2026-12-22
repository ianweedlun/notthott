"""Benchmark detail and capped search latency against a local export.

Read-only. Never calls bulk/export/asset paths. The report includes query plans
and index recommendations so the capped search can be optimized on a copy or a
properly licensed export.
"""

from __future__ import annotations

import argparse
import json
import sqlite3
import statistics
import sys
import time
from pathlib import Path
from typing import Any

from notthott import fts, schema
from notthott.server import MAX_RESULTS, _search_rows


def _stats(times: list[float]) -> dict[str, Any]:
    if not times:
        return {"iterations": 0}
    ordered = sorted(times)

    def pct(q: float) -> float:
        idx = min(len(ordered) - 1, max(0, int(round(q * (len(ordered) - 1)))))
        return ordered[idx]

    return {
        "iterations": len(times),
        "p50_ms": round(pct(0.50) * 1000, 3),
        "p95_ms": round(pct(0.95) * 1000, 3),
        "max_ms": round(max(times) * 1000, 3),
        "mean_ms": round(statistics.fmean(times) * 1000, 3),
    }


def _bench_detail(conn: sqlite3.Connection, kind: str, ident: int, iterations: int) -> dict[str, Any]:
    times: list[float] = []
    availability = ""
    for _ in range(iterations):
        started = time.perf_counter()
        rec = schema.item(conn, ident) if kind == "item" else schema.spell(conn, ident)
        times.append(time.perf_counter() - started)
        availability = rec["availability"]
    return {"kind": kind, "id": ident, "availability": availability, **_stats(times)}


def _bench_search(
    conn: sqlite3.Connection, term: str, iterations: int, limit: int = MAX_RESULTS
) -> dict[str, Any]:
    times: list[float] = []
    counts: set[int] = set()
    for _ in range(iterations):
        started = time.perf_counter()
        rows = _search_rows(conn, term, limit)
        times.append(time.perf_counter() - started)
        counts.add(len(rows))
    return {
        "query": term,
        "limit": limit,
        "result_counts": sorted(counts),
        "cap_respected": all(count <= MAX_RESULTS for count in counts),
        **_stats(times),
    }


def _bench_fts_search(
    fts_conn: sqlite3.Connection, term: str, iterations: int, limit: int = MAX_RESULTS
) -> dict[str, Any]:
    times: list[float] = []
    counts: set[int] = set()
    for _ in range(iterations):
        started = time.perf_counter()
        rows = fts.search(fts_conn, term, limit)
        times.append(time.perf_counter() - started)
        counts.add(len(rows))
    return {
        "query": term,
        "backend": "fts5",
        "limit": limit,
        "result_counts": sorted(counts),
        "cap_respected": all(count <= MAX_RESULTS for count in counts),
        **_stats(times),
    }


def _plan(conn: sqlite3.Connection, sql: str, params: tuple[object, ...]) -> list[dict[str, Any]]:
    return [dict(row) for row in conn.execute("EXPLAIN QUERY PLAN " + sql, params).fetchall()]


def _indexes(conn: sqlite3.Connection, table: str) -> list[str]:
    return [row[1] for row in conn.execute(f'PRAGMA index_list("{table}")')]


def build_report(
    db_path: str,
    iterations: int,
    item_id: int,
    spell_id: int,
    term: str,
    fts_path: str | None = None,
) -> dict[str, Any]:
    conn = schema.connect(db_path)
    fts_conn = fts.open_index(fts_path) if fts_path else None
    try:
        detail_item = _bench_detail(conn, "item", item_id, iterations)
        detail_spell = _bench_detail(conn, "spell", spell_id, iterations)
        search = _bench_search(conn, term, iterations)
        item_plan = _plan(
            conn,
            "SELECT i.ID, s.Display_lang FROM Item i JOIN ItemSparse s ON s.ID = i.ID "
            "WHERE s.Display_lang LIKE ? OR CAST(i.ID AS TEXT) = ? LIMIT ?",
            (f"%{term}%", term, MAX_RESULTS),
        )
        spell_plan = _plan(
            conn,
            "SELECT s.ID, n.Name_lang FROM Spell s JOIN SpellName n ON n.ID = s.ID "
            "WHERE n.Name_lang LIKE ? OR CAST(s.ID AS TEXT) = ? LIMIT ?",
            (f"%{term}%", term, MAX_RESULTS),
        )
        report = {
            "db": db_path,
            "generated_at": __import__("datetime").datetime.now(__import__("datetime").timezone.utc).isoformat(timespec="seconds"),
            "iterations": iterations,
            "item_detail": detail_item,
            "spell_detail": detail_spell,
            "search": search,
            "query_plans": {"item_search": item_plan, "spell_search": spell_plan},
            "indexes": {
                "ItemSparse": _indexes(conn, "ItemSparse"),
                "SpellName": _indexes(conn, "SpellName"),
            },
            "recommendations": [
                "If ItemSparse(Display_lang) is not indexed, create an index on a copy/permissioned export: "
                "CREATE INDEX IF NOT EXISTS idx_itemsparse_display ON ItemSparse(Display_lang);",
                "If SpellName(Name_lang) is not indexed, create an index on a copy/permissioned export: "
                "CREATE INDEX IF NOT EXISTS idx_spellname_name ON SpellName(Name_lang);",
                "Leading-wildcard LIKE cannot use those indexes. Use the optional FTS5 trigram sidecar "
                "(`notthott search-index --db ... --out ...` and `serve --fts-db ...`) for substring search; "
                "it is derived data and must be rebuilt when the export changes.",
                "Keep the capped search at LIMIT 20; never add a bulk/export path to satisfy a latency target.",
            ],
        }
        if fts_conn is not None:
            report["search_fts"] = _bench_fts_search(fts_conn, term, iterations)
            report["fts"] = {"path": fts_path, "source_build": fts_conn.execute("SELECT value FROM meta WHERE key='source_build'").fetchone()[0]}
        return report
    finally:
        if fts_conn is not None:
            fts_conn.close()
        conn.close()


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Benchmark detail and capped search latency")
    parser.add_argument("--db", required=True, help="path to the read-only SQLite export")
    parser.add_argument("--iterations", type=int, default=50)
    parser.add_argument("--item-id", type=int, default=25)
    parser.add_argument("--spell-id", type=int, default=1)
    parser.add_argument("--search-term", default="Worn")
    parser.add_argument("--fts-db", default=None, help="optional FTS5 sidecar to benchmark alongside LIKE")
    parser.add_argument("--out", default="benchmark.json")
    args = parser.parse_args(argv)

    try:
        report = build_report(
            args.db, args.iterations, args.item_id, args.spell_id, args.search_term, args.fts_db
        )
    except (OSError, ValueError) as exc:
        print(f"benchmark: cannot read export: {exc}", file=sys.stderr)
        return 2

    Path(args.out).parent.mkdir(parents=True, exist_ok=True)
    Path(args.out).write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(json.dumps({key: report[key] for key in ("item_detail", "spell_detail", "search")}, indent=2))
    print(f"benchmark report: {args.out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
