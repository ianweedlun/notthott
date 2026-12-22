"""Optional FTS5 sidecar index for capped search.

The export stays read-only. Build a sidecar SQLite database with trigram FTS5
tables so substring searches can use an index instead of a leading-wildcard
full scan:

    items_fts(id UNINDEXED, name)
    spells_fts(id UNINDEXED, name)

Trigram tokenization supports phrase/substring MATCH. Rebuild the sidecar when
the source export changes; it is derived data, not a second source of truth.
"""

from __future__ import annotations

import os
import sqlite3
from pathlib import Path
from typing import Any

from .search_merge import merge_search_rows

MAX_RESULTS = 20

SCHEMA = """
CREATE TABLE meta(key TEXT PRIMARY KEY, value TEXT);
DROP TABLE IF EXISTS items_fts;
DROP TABLE IF EXISTS spells_fts;
CREATE VIRTUAL TABLE items_fts USING fts5(id UNINDEXED, name, tokenize='trigram');
CREATE VIRTUAL TABLE spells_fts USING fts5(id UNINDEXED, name, tokenize='trigram');
"""


def build_index(db_path: str | Path, index_path: str | Path) -> dict[str, Any]:
    """Build a fresh FTS5 sidecar from a read-only export.

    Writes to a temporary file and atomically replaces the target. Returns row
    counts and the source build version. Raises OSError/sqlite3.Error on failure.
    """
    source = Path(db_path)
    target = Path(index_path)
    if source.resolve() == target.resolve():
        raise ValueError("index path must differ from the export path")

    tmp = Path(str(target) + ".tmp")
    if tmp.exists():
        tmp.unlink()

    src = sqlite3.connect(f"file:{source}?mode=ro", uri=True)
    dst = sqlite3.connect(tmp)
    try:
        dst.executescript(SCHEMA)
        item_rows = src.execute(
            "SELECT ID, Display_lang FROM ItemSparse WHERE Display_lang IS NOT NULL"
        ).fetchall()
        spell_rows = src.execute(
            "SELECT ID, Name_lang FROM SpellName WHERE Name_lang IS NOT NULL"
        ).fetchall()
        dst.executemany("INSERT INTO items_fts(id, name) VALUES (?, ?)", item_rows)
        dst.executemany("INSERT INTO spells_fts(id, name) VALUES (?, ?)", spell_rows)
        row = src.execute("SELECT value FROM _meta WHERE key = 'build_version'").fetchone()
        build = row[0] if row else ""
        dst.execute(
            "INSERT OR REPLACE INTO meta(key, value) VALUES ('source_build', ?)",
            (build,),
        )
        dst.commit()
        counts = {
            "items": dst.execute("SELECT count(*) FROM items_fts").fetchone()[0],
            "spells": dst.execute("SELECT count(*) FROM spells_fts").fetchone()[0],
            "source_build": row[0] if row else None,
        }
    finally:
        dst.close()
        src.close()

    os.replace(tmp, target)
    return counts


def _phrase(query: str) -> str:
    # Quote the user input so SQL/FTS syntax characters are literal.
    return '"' + query.replace('"', '""') + '"'


def search(
    fts_conn: sqlite3.Connection,
    query: str,
    limit: int = MAX_RESULTS,
) -> list[tuple[str, int, str | None]]:
    """Return capped (kind, id, name) rows from the FTS sidecar."""
    query = query.strip()
    if not query:
        return []
    limit = max(1, min(int(limit), MAX_RESULTS))
    match = _phrase(query)
    item_candidates = [
        (row["name"], int(row["id"]))
        for row in fts_conn.execute(
            f"SELECT id, name FROM items_fts WHERE items_fts MATCH ? ORDER BY rank LIMIT ?",
            (match, limit),
        )
    ]
    spell_candidates = [
        (row["name"], int(row["id"]))
        for row in fts_conn.execute(
            f"SELECT id, name FROM spells_fts WHERE spells_fts MATCH ? ORDER BY rank LIMIT ?",
            (match, limit),
        )
    ]
    return merge_search_rows(item_candidates, spell_candidates, query, limit)


def open_index(index_path: str | Path) -> sqlite3.Connection:
    conn = sqlite3.connect(f"file:{Path(index_path)}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn
