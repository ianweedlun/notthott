"""Shared read-only reader for the ``annot:foreverdb-addon`` annotation store.

Owner ruling R1 (DECISIONS-LOG.md, 2026-12-23): annotation facts are served
through ONE shared read-only reader with explicit layer labels — never wired
into the Oracle synthesis store (no rules bump). This module is that reader
(the ``held_drops`` pattern: the caller opens a connection once and passes
it in; every query is read-only).

Honest-zero mapping lives here, not per surface: the store's positional rows
use ``0`` as an "unknown" sentinel (``iprice``/``vp`` price 0 = price unknown,
not free; ``drop`` chance 0 = known drop, rate unknown). ``honest_price`` and
``honest_chance`` return typed values (``state`` ``recorded`` or ``unknown``)
so no surface can render a 0-claim.
"""

from __future__ import annotations

import json
import sqlite3
from pathlib import Path
from typing import Any

LAYER = "annot:foreverdb-addon"
HONESTY_LINE = "server-derived + recorded; source not recorded per field"
PROVENANCE_NOTE = "source not recorded per field"
SOURCE_BUILD = "1.60.1.71542"
DEFAULT_DB = "/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite"

# Artifact-excluded tables referenced by the vendor-depth feasibility note
# (§4 S8): not in the imported store, so they need an importer slice first.
NOT_IMPORTED_TABLES = ("vend", "fvend", "nsvc")
NOT_IMPORTED_NOTE = (
    "artifact-excluded; they need an importer slice first."
)

PRICE_UNKNOWN_NOTE = "price 0 = unknown (not free)"
CHANCE_UNKNOWN_NOTE = "known drop, rate unknown"

_RECORDED = "recorded"
_UNKNOWN = "unknown"


def _str_or_none(value: Any) -> str | None:
    if value is None:
        return None
    text = str(value)
    return text if text else None


def _json_loads(raw: Any, default: Any) -> Any:
    if raw is None:
        return default
    try:
        return json.loads(raw)
    except (ValueError, TypeError):
        return default


def _has_table(conn: sqlite3.Connection | None, name: str) -> bool:
    if conn is None:
        return False
    try:
        row = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (name,)
        ).fetchone()
    except sqlite3.Error:
        return False
    return row is not None


def open_store(path: str | Path | None) -> sqlite3.Connection | None:
    """Open the annotation store read-only, or ``None`` when unconfigured.

    Absent path, missing file, or a file that is not an annotation store all
    return ``None`` — callers surface an honest "annotation layer not
    configured" state and never error. The connection uses SQLite URI
    ``mode=ro`` so no write is possible through it.
    """
    if not path:
        return None
    conn: sqlite3.Connection | None = None
    try:
        conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        if not _has_table(conn, "import_meta"):
            conn.close()
            return None
        # Force a read so a garbage file fails here, not later.
        conn.execute("SELECT key FROM import_meta LIMIT 1").fetchone()
    except sqlite3.Error:
        if conn is not None:
            conn.close()
        return None
    return conn


def provenance(conn: sqlite3.Connection | None) -> dict[str, Any] | None:
    """Layer provenance from ``import_meta`` (surfaced once per response)."""
    if conn is None or not _has_table(conn, "import_meta"):
        return None
    try:
        meta = {
            str(r[0]): r[1]
            for r in conn.execute("SELECT key, value FROM import_meta").fetchall()
        }
    except sqlite3.Error:
        return None
    return {
        "name": _str_or_none(meta.get("layer")) or LAYER,
        "source_commit": _str_or_none(meta.get("source_commit")),
        "release_tag": _str_or_none(meta.get("release_tag")),
        "source_build": _str_or_none(meta.get("target_build")) or SOURCE_BUILD,
        "retrieved_at": _str_or_none(meta.get("retrieved_at")),
        "data_hash": _str_or_none(meta.get("data_hash")),
        "honesty": HONESTY_LINE,
        "provenance_note": _str_or_none(meta.get("provenance_note")) or PROVENANCE_NOTE,
    }


def honest_price(value: Any) -> dict[str, Any]:
    """Map a stored price slot; 0/None is typed ``unknown`` (never free)."""
    if value is None or isinstance(value, bool):
        return {"state": _UNKNOWN, "copper": None, "note": PRICE_UNKNOWN_NOTE}
    try:
        copper = int(value)
    except (TypeError, ValueError):
        return {"state": _UNKNOWN, "copper": None, "note": PRICE_UNKNOWN_NOTE}
    if copper <= 0:
        return {"state": _UNKNOWN, "copper": None, "note": PRICE_UNKNOWN_NOTE}
    return {"state": _RECORDED, "copper": copper, "note": None}


def honest_chance(rate_per_10000: Any) -> dict[str, Any]:
    """Map a stored drop-rate slot; 0 is typed ``unknown`` (rate unknown)."""
    if rate_per_10000 is None or isinstance(rate_per_10000, bool):
        return {
            "state": _UNKNOWN,
            "rate_per_10000": None,
            "percent": None,
            "note": CHANCE_UNKNOWN_NOTE,
        }
    try:
        rate = int(rate_per_10000)
    except (TypeError, ValueError):
        return {
            "state": _UNKNOWN,
            "rate_per_10000": None,
            "percent": None,
            "note": CHANCE_UNKNOWN_NOTE,
        }
    if rate <= 0:
        return {
            "state": _UNKNOWN,
            "rate_per_10000": None,
            "percent": None,
            "note": CHANCE_UNKNOWN_NOTE,
        }
    return {
        "state": _RECORDED,
        "rate_per_10000": rate,
        "percent": rate / 100.0,
        "note": None,
    }


def item_price(conn: sqlite3.Connection | None, item_id: int) -> dict[str, Any] | None:
    """``iprice`` row for one item with honest-zero buy/sell prices."""
    if conn is None or not _has_table(conn, "iprice"):
        return None
    try:
        row = conn.execute(
            "SELECT value_json FROM iprice WHERE entity_key = ?", (str(int(item_id)),)
        ).fetchone()
    except sqlite3.Error:
        return None
    if row is None:
        return None
    raw = _json_loads(row[0], None)
    if not isinstance(raw, list) or len(raw) < 2:
        return None
    return {
        "item_id": int(item_id),
        "layer": LAYER,
        "buy": honest_price(raw[0]),
        "sell": honest_price(raw[1]),
    }


def item_drop_chances(
    conn: sqlite3.Connection | None, item_id: int
) -> list[dict[str, Any]]:
    """``drop`` links for one item with honest-zero chance mapping."""
    if conn is None or not _has_table(conn, "drop"):
        return []
    try:
        row = conn.execute(
            'SELECT value_json, seen_json, seenr_json FROM "drop" '
            "WHERE entity_key = ?",
            (str(int(item_id)),),
        ).fetchone()
    except sqlite3.Error:
        return []
    if row is None:
        return []
    raw = _json_loads(row[0], None)
    if not isinstance(raw, list):
        return []
    seen = _json_loads(row[1], {}) if len(row) > 1 else {}
    seenr = _json_loads(row[2], {}) if len(row) > 2 else {}
    if not isinstance(seen, dict):
        seen = {}
    if not isinstance(seenr, dict):
        seenr = {}
    out: list[dict[str, Any]] = []
    for link in raw:
        if not isinstance(link, list) or len(link) < 2:
            continue
        try:
            npc_id = int(link[0])
        except (TypeError, ValueError):
            continue
        seen_val = seen.get(str(npc_id))
        seenr_val = seenr.get(str(npc_id))
        out.append(
            {
                "npc_id": npc_id,
                "chance": honest_chance(link[1]),
                "seen": int(seen_val) if isinstance(seen_val, (int, float)) else None,
                "seen_recent": int(seenr_val) if isinstance(seenr_val, (int, float)) else None,
            }
        )
    return out


def _table_scan(
    conn: sqlite3.Connection | None, table: str
) -> tuple[int, int, int]:
    """``(rows, entries, distinct_items)`` over a vendor annotation table."""
    if conn is None or not _has_table(conn, table):
        return 0, 0, 0
    try:
        rows = conn.execute(
            f'SELECT entity_key, value_json FROM "{table}"'
        ).fetchall()
    except sqlite3.Error:
        return 0, 0, 0
    entries = 0
    items: set[str] = set()
    for r in rows:
        data = _json_loads(r[1], None)
        if isinstance(data, dict):
            entries += len(data)
            items.update(str(k) for k in data.keys())
    return len(rows), entries, len(items)


def store_counts(conn: sqlite3.Connection | None) -> dict[str, int]:
    """Store-wide ``vp`` / ``vlim`` counts (NPCs, entries, distinct items)."""
    vp_npcs, vp_entries, vp_items = _table_scan(conn, "vp")
    vlim_npcs, vlim_entries, vlim_items = _table_scan(conn, "vlim")
    return {
        "vp_npcs": vp_npcs,
        "vp_entries": vp_entries,
        "vp_items": vp_items,
        "vlim_npcs": vlim_npcs,
        "vlim_entries": vlim_entries,
        "vlim_items": vlim_items,
    }


def _empty_counts() -> dict[str, int]:
    return {
        "vp_entries": 0,
        "vp_items": 0,
        "vp_unknown_price_entries": 0,
        "vlim_entries": 0,
        "vlim_items": 0,
        "store_vp_npcs": 0,
        "store_vp_entries": 0,
        "store_vp_items": 0,
        "store_vlim_npcs": 0,
        "store_vlim_entries": 0,
        "store_vlim_items": 0,
    }


def _unavailable_annotation(reason: str) -> dict[str, Any]:
    return {
        "availability": "unavailable",
        "reason": reason,
        "layer": None,
        "counts": _empty_counts(),
        "vp": [],
        "vlim": [],
        "not_imported_tables": list(NOT_IMPORTED_TABLES),
        "not_imported_note": NOT_IMPORTED_NOTE,
    }


def _vendor_row_map(
    conn: sqlite3.Connection, table: str, npc_id: int
) -> dict[str, Any]:
    if not _has_table(conn, table):
        return {}
    row = conn.execute(
        f'SELECT value_json FROM "{table}" WHERE entity_key = ?',
        (str(int(npc_id)),),
    ).fetchone()
    if row is None:
        return {}
    data = _json_loads(row[0], {})
    return data if isinstance(data, dict) else {}


def _item_sort_key(key: str) -> tuple[int, int, str]:
    try:
        return (0, int(key), "")
    except (TypeError, ValueError):
        return (1, 0, str(key))


def vendor_annotation(
    conn: sqlite3.Connection | None, npc_id: int
) -> dict[str, Any]:
    """Layer-2 annotation block for one vendor (``vp`` price rows + ``vlim``).

    Returns the typed API block. ``availability`` is ``unavailable`` when the
    store is not configured/unreadable, ``empty`` when the store has no rows
    for this NPC, and ``available`` otherwise. Prices pass through
    ``honest_price`` so stored 0 is typed ``unknown``, never a free claim.
    """
    if conn is None:
        return _unavailable_annotation("annotation_layer_not_configured")
    prov = provenance(conn)
    if prov is None:
        return _unavailable_annotation("annotation_store_unreadable")
    try:
        vp_raw = _vendor_row_map(conn, "vp", npc_id)
        vlim_raw = _vendor_row_map(conn, "vlim", npc_id)
        sc = store_counts(conn)
    except sqlite3.Error:
        return _unavailable_annotation("annotation_store_unreadable")

    vp_rows: list[dict[str, Any]] = []
    unknown_prices = 0
    for key in sorted(vp_raw.keys(), key=_item_sort_key):
        try:
            item_id = int(key)
        except (TypeError, ValueError):
            continue
        value = vp_raw[key]
        values = value if isinstance(value, list) else [value]
        price = honest_price(values[0] if values else None)
        if price["state"] == _UNKNOWN:
            unknown_prices += 1
        vp_rows.append(
            {
                "item_id": item_id,
                "name": None,
                "price": price,
                "values": values,
                "conflict": None,
            }
        )

    vlim_rows: list[dict[str, Any]] = []
    for key in sorted(vlim_raw.keys(), key=_item_sort_key):
        try:
            item_id = int(key)
        except (TypeError, ValueError):
            continue
        value = vlim_raw[key]
        values = value if isinstance(value, list) else [value]
        vlim_rows.append(
            {
                "item_id": item_id,
                "name": None,
                "values": values,
            }
        )

    counts = _empty_counts()
    counts.update(
        {
            "vp_entries": len(vp_rows),
            "vp_items": len({r["item_id"] for r in vp_rows}),
            "vp_unknown_price_entries": unknown_prices,
            "vlim_entries": len(vlim_rows),
            "vlim_items": len({r["item_id"] for r in vlim_rows}),
            "store_vp_npcs": sc["vp_npcs"],
            "store_vp_entries": sc["vp_entries"],
            "store_vp_items": sc["vp_items"],
            "store_vlim_npcs": sc["vlim_npcs"],
            "store_vlim_entries": sc["vlim_entries"],
            "store_vlim_items": sc["vlim_items"],
        }
    )
    availability = "available" if (vp_rows or vlim_rows) else "empty"
    return {
        "availability": availability,
        "reason": None,
        "layer": prov,
        "counts": counts,
        "vp": vp_rows,
        "vlim": vlim_rows,
        "not_imported_tables": list(NOT_IMPORTED_TABLES),
        "not_imported_note": NOT_IMPORTED_NOTE,
    }
