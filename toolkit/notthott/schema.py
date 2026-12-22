"""Canonical read models for item/spell records.

Reads a private `forever-db` SQLite export in read-only mode. Every lookup is
single-record; missing data is reported explicitly rather than filled in.
"""

from __future__ import annotations

import sqlite3
from typing import Any

LAYERS = ("client", "api", "world", "derived")
AVAILABILITY = ("available", "partial", "not_available", "stale", "conflicting")

LAYER_STATUS = {
    "client": "available",
    "api": "not_wired",
    "world": "not_wired",
    "derived": "available",
}


def connect(path: str) -> sqlite3.Connection:
    conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn


def meta(conn: sqlite3.Connection) -> dict[str, str]:
    return {row["key"]: row["value"] for row in conn.execute("SELECT key, value FROM _meta")}


def _base(kind: str, ident: int, m: dict[str, str]) -> dict[str, Any]:
    return {
        "kind": kind,
        "id": ident,
        "build": {
            "version": m.get("build_version"),
            "build_key": m.get("build_key") or None,
            "locale": m.get("locale"),
            "source": m.get("source"),
        },
        "hotfix": {
            "status": m.get("dbcache_status") or "missing",
            "dbcache_sha256": m.get("dbcache_sha256") or None,
        },
        "exported_at": m.get("exported_at"),
        "layers": dict(LAYER_STATUS),
    }


def _prov(source: str, m: dict[str, str], status: str = "available") -> dict[str, Any]:
    return {
        "layer": "client" if source.startswith("client:") else "derived",
        "source": source,
        "build": m.get("build_version"),
        "locale": m.get("locale"),
        "tool": f"forever-db {m.get('tool_version')}" if m.get("tool_version") else None,
        "exported_at": m.get("exported_at"),
        "status": status,
    }


def _clean(value: Any) -> Any:
    """NULL is missing; "" is an explicit no-text value, not a data gap."""
    return value


def _not_found(kind: str, ident: int, m: dict[str, str], gap: str | None) -> dict[str, Any]:
    rec = _base(kind, ident, m)
    rec.update(
        {
            "availability": "not_available",
            "fields": {},
            "missing": ["record"],
            "provenance": {},
            "gaps": [gap] if gap else [],
        }
    )
    return rec


def item(conn: sqlite3.Connection, item_id: int) -> dict[str, Any]:
    m = meta(conn)
    row = conn.execute("SELECT * FROM Item WHERE ID = ?", (item_id,)).fetchone()
    if row is None:
        return _not_found("item", item_id, m, "item_not_found")

    sparse = conn.execute("SELECT * FROM ItemSparse WHERE ID = ?", (item_id,)).fetchone()
    fields: dict[str, Any] = {
        "class_id": row["ClassID"],
        "subclass_id": row["SubclassID"],
        "material": row["Material"],
        "icon_id": row["IconFileDataID"],
        "inventory_type": row["InventoryType"],
        "name": None,
        "description": None,
        "item_level": None,
        "required_level": None,
        "quality_id": None,
    }
    gaps: list[str] = []
    if sparse is not None:
        fields.update(
            {
                "name": _clean(sparse["Display_lang"]),
                "description": _clean(sparse["Description_lang"]),
                "item_level": sparse["ItemLevel"],
                "required_level": sparse["RequiredLevel"],
                "quality_id": sparse["OverallQualityID"],
                "inventory_type": sparse["InventoryType"],
            }
        )
    else:
        gaps.append("item_sparse_missing")

    missing = [f for f in ("class_id", "subclass_id", "name", "description", "item_level", "required_level", "quality_id") if fields[f] is None]
    if "name" in missing and "item_sparse_missing" not in gaps:
        gaps.append("item_name_missing")

    availability = "available" if not missing and not gaps else "partial"

    def prov(field: str, source: str, status: str | None = None) -> dict[str, Any]:
        return _prov(source, m, status or ("available" if fields[field] is not None else "not_available"))

    provenance = {
        "class_id": prov("class_id", "client:Item.ClassID"),
        "subclass_id": prov("subclass_id", "client:Item.SubclassID"),
        "material": prov("material", "client:Item.Material"),
        "icon_id": prov("icon_id", "client:Item.IconFileDataID"),
        "inventory_type": prov("inventory_type", "client:ItemSparse.InventoryType" if sparse is not None else "client:Item.InventoryType"),
        "name": prov("name", "client:ItemSparse.Display_lang"),
        "description": prov("description", "client:ItemSparse.Description_lang"),
        "item_level": prov("item_level", "client:ItemSparse.ItemLevel"),
        "required_level": prov("required_level", "client:ItemSparse.RequiredLevel"),
        "quality_id": prov("quality_id", "client:ItemSparse.OverallQualityID"),
    }

    rec = _base("item", item_id, m)
    rec.update(
        {
            "availability": availability,
            "fields": fields,
            "missing": missing,
            "provenance": provenance,
            "gaps": gaps,
        }
    )
    return rec


def spell(conn: sqlite3.Connection, spell_id: int) -> dict[str, Any]:
    m = meta(conn)
    row = conn.execute("SELECT * FROM Spell WHERE ID = ?", (spell_id,)).fetchone()
    name_row = conn.execute("SELECT Name_lang FROM SpellName WHERE ID = ?", (spell_id,)).fetchone()
    if row is None and name_row is None:
        return _not_found("spell", spell_id, m, "spell_not_found")

    fields: dict[str, Any] = {
        "name": None,
        "subtext": None,
        "description": None,
        "aura_description": None,
    }
    gaps: list[str] = []
    if name_row is not None:
        fields["name"] = _clean(name_row["Name_lang"])
    if row is not None:
        fields.update(
            {
                "subtext": _clean(row["NameSubtext_lang"]),
                "description": _clean(row["Description_lang"]),
                "aura_description": _clean(row["AuraDescription_lang"]),
            }
        )
    else:
        gaps.append("spell_missing_row")

    missing = [f for f in ("name", "subtext", "description", "aura_description") if fields[f] is None]
    if row is not None and any(
        fields[f] is None for f in ("subtext", "description", "aura_description")
    ) and "spell_text_missing" not in gaps:
        gaps.append("spell_text_missing")
    if fields["name"] is None and "spell_name_missing" not in gaps:
        gaps.append("spell_name_missing")

    availability = "available" if not missing and not gaps else "partial"

    def prov(field: str, source: str, status: str | None = None) -> dict[str, Any]:
        return _prov(source, m, status or ("available" if fields[field] is not None else "not_available"))

    provenance = {
        "name": prov("name", "client:SpellName.Name_lang"),
        "subtext": prov("subtext", "client:Spell.NameSubtext_lang"),
        "description": prov("description", "client:Spell.Description_lang"),
        "aura_description": prov("aura_description", "client:Spell.AuraDescription_lang"),
    }

    rec = _base("spell", spell_id, m)
    rec.update(
        {
            "availability": availability,
            "fields": fields,
            "missing": missing,
            "provenance": provenance,
            "gaps": gaps,
        }
    )
    return rec