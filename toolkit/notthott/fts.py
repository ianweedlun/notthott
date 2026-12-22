"""Optional FTS5 sidecar index for capped search.

The export stays read-only. Build a sidecar SQLite database with trigram FTS5
tables for substring name search plus small unicode61 tables that index record
IDs directly, so numeric queries find items/spells by ID even when a record has
no sparse display name:

    items_fts(id UNINDEXED, name)        -- trigram, name substring
    spells_fts(id UNINDEXED, name)       -- trigram, name substring
    item_ids_fts(id, name UNINDEXED)     -- unicode61, exact ID token
    spell_ids_fts(id, name UNINDEXED)    -- unicode61, exact ID token

Trigram tokenization cannot index 1-2 character tokens, so IDs live in their
own tables with a tokenizer that can. A query that is entirely digits is matched
against both the name and ID tables, mirroring the LIKE path's ID branch. Rebuild
the sidecar when the source export changes; it is derived data, not a second
source of truth.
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
DROP TABLE IF EXISTS item_ids_fts;
DROP TABLE IF EXISTS spell_ids_fts;
CREATE VIRTUAL TABLE items_fts USING fts5(id UNINDEXED, name, tokenize='trigram');
CREATE VIRTUAL TABLE spells_fts USING fts5(id UNINDEXED, name, tokenize='trigram');
CREATE VIRTUAL TABLE item_ids_fts USING fts5(id, name UNINDEXED, tokenize='unicode61');
CREATE VIRTUAL TABLE spell_ids_fts USING fts5(id, name UNINDEXED, tokenize='unicode61');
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
        # Read from Item/Spell (the record tables) so IDs exist even when a
        # record has no sparse display name; fall back to an empty name.
        item_rows = src.execute(
            "SELECT i.ID, COALESCE(s.Display_lang, '') "
            "FROM Item i LEFT JOIN ItemSparse s ON s.ID = i.ID"
        ).fetchall()
        spell_rows = src.execute(
            "SELECT s.ID, COALESCE(n.Name_lang, '') "
            "FROM Spell s LEFT JOIN SpellName n ON n.ID = s.ID"
        ).fetchall()
        dst.executemany("INSERT INTO items_fts(id, name) VALUES (?, ?)", item_rows)
        dst.executemany("INSERT INTO spells_fts(id, name) VALUES (?, ?)", spell_rows)
        dst.executemany("INSERT INTO item_ids_fts(id, name) VALUES (?, ?)", item_rows)
        dst.executemany("INSERT INTO spell_ids_fts(id, name) VALUES (?, ?)", spell_rows)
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
            "item_ids": dst.execute("SELECT count(*) FROM item_ids_fts").fetchone()[0],
            "spell_ids": dst.execute("SELECT count(*) FROM spell_ids_fts").fetchone()[0],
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


def _matches(
    fts_conn: sqlite3.Connection, table: str, match: str, limit: int
) -> list[tuple[str | None, int]]:
    return [
        (row["name"], int(row["id"]))
        for row in fts_conn.execute(
            f"SELECT id, name FROM {table} WHERE {table} MATCH ? ORDER BY rank LIMIT ?",
            (match, limit),
        )
    ]


def _is_id_query(query: str) -> bool:
    # ASCII digits only; Unicode digits are not record IDs in the export.
    return query.isascii() and query.isdigit()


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
    # Candidate selection: the FTS tables rank by their own relevance (`rank`,
    # bm25/trigram) and the survivors are then tiered by merge_search_rows, the
    # same helper the default LIKE path uses (`server._search_rows`). The LIKE
    # path additionally pushes the exact/prefix/substring tiering into its SQL
    # ORDER BY so its per-type LIMIT keeps the best-tier candidates; the FTS
    # path deliberately does not, because its `rank` ordering already reflects
    # match quality and re-tiering the candidate pool here would change the
    # sidecar's query cost. The final ordering is identical either way.
    item_candidates = _matches(fts_conn, "items_fts", match, limit)
    spell_candidates = _matches(fts_conn, "spells_fts", match, limit)
    if _is_id_query(query):
        # Exact-ID lookup for numeric queries; the ID tables use a tokenizer
        # that can index 1-2 character tokens, unlike trigram.
        item_candidates += _matches(fts_conn, "item_ids_fts", match, limit)
        spell_candidates += _matches(fts_conn, "spell_ids_fts", match, limit)
    return merge_search_rows(item_candidates, spell_candidates, query, limit)


def open_index(index_path: str | Path) -> sqlite3.Connection:
    conn = sqlite3.connect(f"file:{Path(index_path)}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn
