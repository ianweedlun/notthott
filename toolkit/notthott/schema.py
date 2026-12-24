"""Canonical read models for item/spell records.

Reads a private `forever-db` SQLite export in read-only mode. Every lookup is
single-record; missing data is reported explicitly rather than filled in.
"""

from __future__ import annotations

from collections.abc import Mapping
import json
import re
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


def normalize_client_build(client_build: Any) -> str | None:
    """Return a clean client build version string from a string or build dict."""
    if isinstance(client_build, Mapping):
        v = client_build.get("version") or client_build.get("build_version")
        return str(v) if v is not None else None
    if isinstance(client_build, str):
        return client_build
    return str(client_build) if client_build is not None else None


def read_hotfix_pin(
    client_meta: Mapping[str, Any] | None = None,
    client_conn: sqlite3.Connection | None = None,
) -> dict[str, str | None]:
    """Read the true hotfix pin (dbcache_status, dbcache_sha256) from client _meta."""
    cm = dict(client_meta) if client_meta else {}
    if not cm and client_conn is not None:
        try:
            row = client_conn.execute(
                "SELECT 1 FROM sqlite_master WHERE type='table' AND name='_meta'"
            ).fetchone()
            if row is not None:
                cm = {
                    str(r[0]): str(r[1])
                    for r in client_conn.execute("SELECT key, value FROM _meta").fetchall()
                }
        except sqlite3.Error:
            cm = {}
    return {
        "status": cm.get("dbcache_status") or "missing",
        "dbcache_sha256": cm.get("dbcache_sha256") or None,
    }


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


_DEFAULT_POWER_TYPES: dict[int, tuple[str, int]] = {
    -2: ("Health", 1),
    0: ("Mana", 1),
    1: ("Rage", 10),
    2: ("Focus", 1),
    3: ("Energy", 1),
    4: ("Combo Points", 1),
    27: ("Happiness", 1000),
}


def _power_type_info(conn: sqlite3.Connection) -> dict[int, tuple[str, int]]:
    info = dict(_DEFAULT_POWER_TYPES)
    has_pt = conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'PowerType'"
    ).fetchone()
    if not has_pt:
        return info
    for row in conn.execute(
        "SELECT PowerTypeEnum, NameGlobalStringTag, DisplayModifier FROM PowerType"
    ).fetchall():
        enum_val = row["PowerTypeEnum"]
        tag = _clean(row["NameGlobalStringTag"])
        mod = row["DisplayModifier"]
        if enum_val is None:
            continue
        name = (
            tag.replace("_", " ").title()
            if tag
            else info.get(int(enum_val), (f"Power {enum_val}", 1))[0]
        )
        modifier = int(mod) if isinstance(mod, int) and mod > 0 else 1
        info[int(enum_val)] = (name, modifier)
    return info


def _format_power_number(value: float) -> str:
    return str(int(value)) if float(value).is_integer() else f"{value:g}"


def _spell_power_cost(conn: sqlite3.Connection, spell_id: int) -> str | None:
    has_sp = conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'SpellPower'"
    ).fetchone()
    if not has_sp:
        return None
    rows = conn.execute(
        """
        SELECT OrderIndex, PowerType, ManaCost, ManaPerSecond,
               PowerCostPct, PowerPctPerSecond
        FROM SpellPower
        WHERE SpellID = ?
        ORDER BY OrderIndex, ID
        """,
        (spell_id,),
    ).fetchall()
    if not rows:
        return None
    pt_info = _power_type_info(conn)
    parts: list[str] = []
    for row in rows:
        pt = int(row["PowerType"]) if row["PowerType"] is not None else 0
        power_name, mod = pt_info.get(pt, (f"Power {pt}", 1))
        mana_cost = row["ManaCost"] or 0
        mana_per_sec = row["ManaPerSecond"] or 0
        pct = float(row["PowerCostPct"] or 0.0)
        pct_per_sec = float(row["PowerPctPerSecond"] or 0.0)

        row_parts: list[str] = []
        if mana_cost > 0:
            val = mana_cost / mod
            unit = "Combo Point" if power_name == "Combo Points" and val == 1 else power_name
            row_parts.append(f"{_format_power_number(val)} {unit}")
        if pct > 0:
            row_parts.append(f"{_format_power_number(pct)}% {power_name}")
        if mana_per_sec > 0:
            mps = mana_per_sec / mod
            row_parts.append(f"{_format_power_number(mps)} {power_name}/sec")
        if pct_per_sec > 0:
            row_parts.append(f"{_format_power_number(pct_per_sec)}% {power_name}/sec")
        if not row_parts:
            row_parts.append(f"0 {power_name}")
        parts.extend(row_parts)
    return ", ".join(parts) if parts else None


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
        "power_cost": None,
        "icon_id": None,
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

    fields["power_cost"] = _spell_power_cost(conn, spell_id)

    # Icon file ID (MEDIA-NA-DISPOSITION-BRIEF §3 D1-1): same semantics as
    # the item record's IconFileDataID — the stored value is returned as-is
    # (0 is the export's "no icon" sentinel) and null when the export has no
    # SpellMisc table/row for this spell. MAX() collapses the extra
    # DifficultyID rows; the pinned export has one distinct icon per spell.
    try:
        icon_row = conn.execute(
            "SELECT MAX(SpellIconFileDataID) AS icon_id FROM SpellMisc "
            "WHERE SpellID = ?",
            (spell_id,),
        ).fetchone()
    except sqlite3.Error:
        icon_row = None
    fields["icon_id"] = icon_row["icon_id"] if icon_row is not None else None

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
        "power_cost": prov("power_cost", "client:SpellPower"),
        "icon_id": prov("icon_id", "client:SpellMisc.SpellIconFileDataID"),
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


# --- World-layer records (quests in v1; NPC/object records follow in part 2) ---
#
# The shared envelope builder below is kind-agnostic about provenance: every
# field carries its layer/source/build/status, world blocks are read from the
# world DB's import_meta (never hard-coded), and a NULL source value is
# reported as not_available with the exact reason codes from
# docs/evidence/QUEST-SLICE-BRIEF.md §5. Reasons that name the QuestieDB commit/builds are
# assembled from the actual import_meta/client values, so on the pinned pair
# they reproduce the brief's strings byte-for-byte.

QUEST_CORE_FIELDS = ("title", "level", "zone_id", "objective_text", "givers", "finishers")
QUEST_FIELDS = (
    "title", "level", "zone_id", "zone_kind", "zone_name", "zone_name_source",
    "objective_text", "description",
    "givers", "finishers", "related_quests", "linked_items", "rewards",
    "in_client_questv2",
)
# Optional world-layer v2 fields (present only when the world DB carries the
# v2 tables/columns; a v1 DB keeps the exact v1 field set above).
QUEST_V2_FIELDS = (
    "objectives_text_lines", "related_quest_items", "start_items",
    "reputation_reward", "reputation_reward_named", "source_item_id",
    "source_item", "required_source_items", "required_source_items_named",
)
REWARDS_V2_CAVEAT = (
    "Reward items are typed links derived from QuestieDB "
    "(world:questie quest_rewards), not from the client export."
)


def world_meta(wconn: sqlite3.Connection) -> dict[str, Any]:
    """Read the world import provenance from import_meta (read-only caller).

    The provenance columns (repeated on every row) are preferred when they
    agree; the key/value rows are the fallback. Either way the values come
    from the file, never from constants here.
    """
    rows = list(wconn.execute("SELECT key, value, source, source_commit, target_build, retrieved_at FROM import_meta"))
    values = {row["key"]: row["value"] for row in rows}

    def col(name: str) -> str | None:
        distinct = {row[name] for row in rows}
        return distinct.pop() if len(distinct) == 1 else None

    return {
        "source": col("source") or values.get("source"),
        "source_commit": col("source_commit") or values.get("source_commit"),
        "target_build": col("target_build") or values.get("target_build"),
        "retrieved_at": col("retrieved_at") or values.get("retrieved_at"),
    }


def _build_line(version: object) -> str | None:
    """First three numeric dot-parts of a build string (``1.60.1``), else None."""
    if not isinstance(version, str):
        return None
    parts = version.split(".")
    if len(parts) < 3 or not all(part.isdigit() for part in parts[:3]):
        return None
    return ".".join(parts[:3])


def world_block(wmeta: dict[str, Any], client_version: str | None) -> dict[str, Any]:
    target = wmeta.get("target_build")
    mismatch = target != client_version
    if mismatch:
        line = _build_line(target)
        if line is not None and line == _build_line(client_version):
            relation = f"same {line} line, different build"
        else:
            relation = "different build line"
        note = (
            f"World layer: QuestieDB Forever targets build {target}; this client export is build "
            f"{client_version} — {relation}. IDs are not adjusted across the gap."
        )
    else:
        note = (
            f"World layer: QuestieDB Forever targets build {target}; this client export is build "
            f"{client_version}. IDs are not adjusted across the gap."
        )
    return {
        "source": wmeta.get("source"),
        "source_commit": wmeta.get("source_commit"),
        "target_build": target,
        "retrieved_at": wmeta.get("retrieved_at"),
        "pin_mismatch": mismatch,
        "pin_note": note,
    }


def _world_reasons(wmeta: dict[str, Any], client_version: str | None,
                   v2: bool = False) -> dict[str, str]:
    short = (wmeta.get("source_commit") or "")[:8]
    target = wmeta.get("target_build")
    if v2:
        world_missing = (
            f"Not in the QuestieDB world import at commit {short}; "
            "the v2 corrections applied in this import assign it no row."
        )
        objective_missing = (
            f"QuestieDB's Forever entry at commit {short} has no objectives text, "
            "even after the v2 corrections applied in this import."
        )
    else:
        world_missing = (
            f"Not in the QuestieDB world import at commit {short}; corrections are not applied in this import."
        )
        objective_missing = (
            f"QuestieDB's raw Forever entry at commit {short} has no objectives text; "
            "corrections are not applied in this import."
        )
    return {
        "world_row_missing": world_missing,
        "objective_text_missing": objective_missing,
        "zone_id_missing": "The QuestieDB entry has no zone or sort ID.",
        "giver_not_recorded": "No creature, object, or item is recorded as starting this quest in the QuestieDB import.",
        "finisher_not_recorded": "No creature or object is recorded as finishing this quest in the QuestieDB import.",
        "rewards_not_in_export": (
            "Rewards are not available: the client export has no per-quest reward rows, and the "
            "QuestieDB import does not distinguish reward items from related or starting items."
        ),
        "zone_name_not_resolved": "Zone names are not resolved in this release; the zone is shown as its raw ID.",
        "linked_items_untyped": (
            "QuestieDB links items to quests as rewards, related items, or starting items; "
            "the import does not distinguish them."
        ),
        "reputation_reward_not_recorded": "The QuestieDB entry records no reputation reward for this quest.",
        "source_item_not_recorded": "The QuestieDB entry records no source item for this quest.",
        "required_source_items_not_recorded": "The QuestieDB entry records no required source items for this quest.",
        "not_in_client_questv2": (
            "This quest is in the QuestieDB import but not in this client export's QuestV2 table "
            f"(build pin gap: {target} vs {client_version})."
        ),
        "spawns_missing": "The QuestieDB entry records no spawn points.",
        "client_row_missing_creature": "Not present in this client export's Creature table.",
        "client_row_missing_gameobjects": "Not present in this client export's GameObjects table.",
        "name_conflict": "The world and client layers give different names; both are shown and neither is silently preferred.",
    }


def _wprov(layer: str, source: str, build: str | None, status: str,
           reason_code: str | None = None, reason: str | None = None,
           locale: str | None = None, exported_at: str | None = None,
           caveat: str | None = None) -> dict[str, Any]:
    prov: dict[str, Any] = {
        "layer": layer,
        "source": source,
        "build": build,
        "locale": locale,
        "exported_at": exported_at,
        "status": status,
    }
    if status == "not_available":
        prov["reason_code"] = reason_code
        prov["reason"] = reason
    if caveat is not None:
        prov["caveat"] = caveat
    return prov


def _json_list(raw: Any) -> list:
    if raw is None:
        return []
    try:
        value = json.loads(raw)
    except (TypeError, ValueError):
        return []
    return value if isinstance(value, list) else []


def _starts_triple(raw: Any) -> list[list[int]]:
    """Normalise a stored starts/ends JSON value to [npcs, objects, items].

    The importer stores Questie's startedBy/finishedBy triple verbatim, e.g.
    ``[[288]]``, ``[null, [55]]`` or ``[null, null, [16305]]`` (or SQL NULL).
    """
    parsed = _json_list(raw)
    out: list[list[int]] = []
    for idx in range(3):
        part = parsed[idx] if idx < len(parsed) else None
        if part is None:
            out.append([])
        elif isinstance(part, list):
            out.append([int(v) for v in part if isinstance(v, int) and not isinstance(v, bool)])
        elif isinstance(part, int) and not isinstance(part, bool):
            out.append([part])
        else:
            out.append([])
    return out


def _named(wconn: sqlite3.Connection, table: str, ids: list[int]) -> list[dict[str, Any]]:
    """[{id, name}] for ids in a world table, sorted by id; missing name -> None."""
    if not ids:
        return []
    col = "title" if table == "quests" else "name"
    out: list[dict[str, Any]] = []
    for ident in sorted(set(ids)):
        row = wconn.execute(f"SELECT {col} AS name FROM {table} WHERE id = ?", (ident,)).fetchone()
        out.append({"id": ident, "name": row["name"] if row is not None else None})
    return out


def _zone_kind(zone_id: Any) -> str | None:
    if zone_id is None:
        return None
    if zone_id > 0:
        return "area"
    if zone_id < 0:
        return "quest_sort"
    return "unspecified"


def _table_columns(conn: sqlite3.Connection, table: str) -> set[str]:
    return {row[1] for row in conn.execute(f"PRAGMA table_info({table})")}


def _world_v2_features(wconn: sqlite3.Connection) -> dict[str, bool]:
    """Feature-detect world-layer v2 by schema, never by filename.

    v2 adds the typed link tables (quest_rewards / related_quests_items /
    start_items) and the quests columns objectives_text_lines, objectives,
    reputation_reward, source_item_id, required_source_items. Each feature
    is detected independently so a partial DB degrades per-field.
    """
    tables = {
        r[0] for r in wconn.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table'"
        )
    }
    qcols = _table_columns(wconn, "quests") if "quests" in tables else set()
    return {
        "quest_rewards": "quest_rewards" in tables,
        "related_quests_items": "related_quests_items" in tables,
        "start_items": "start_items" in tables,
        "objectives_text_lines": "objectives_text_lines" in qcols,
        "objectives": "objectives" in qcols,
        "reputation_reward": "reputation_reward" in qcols,
        "source_item_id": "source_item_id" in qcols,
        "required_source_items": "required_source_items" in qcols,
    }


def _typed_item_links(wconn: sqlite3.Connection, table: str,
                      quest_id: int) -> list[dict[str, Any]]:
    """[{id, name}] from a v2 typed link table, sorted by item id."""
    ids = [
        int(r[0]) for r in wconn.execute(
            f"SELECT item_id FROM {table} WHERE quest_id = ? ORDER BY item_id",
            (quest_id,),
        )
    ]
    return _named(wconn, "items", ids)


def _resolve_zone_name(client_conn: sqlite3.Connection, zone_id: Any) -> tuple[str | None, str | None]:
    """(zone_name, source) resolved from the client layer only.

    Positive IDs are AreaTable IDs (``AreaName_lang``, falling back to
    ``ZoneName``); negative IDs are QuestSort IDs by absolute value
    (``SortName_lang``). 0/None, a missing table/row, or an empty name
    stay unresolved (name None). The world zone ID itself is never
    relabelled: callers keep ``zone_id``/``zone_kind`` unchanged and
    carry this resolution as a separate client-layer field.
    """
    if zone_id is None or zone_id == 0:
        return None, None
    if zone_id > 0:
        if "AreaTable" not in {
            r[0] for r in client_conn.execute(
                "SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'AreaTable'"
            )
        }:
            return None, "client:AreaTable.AreaName_lang"
        cols = _table_columns(client_conn, "AreaTable")
        wanted = [c for c in ("AreaName_lang", "ZoneName") if c in cols]
        if not wanted or "ID" not in cols:
            return None, "client:AreaTable.AreaName_lang"
        row = client_conn.execute(
            f"SELECT {', '.join(wanted)} FROM AreaTable WHERE ID = ?", (zone_id,)
        ).fetchone()
        if row is None:
            return None, "client:AreaTable.AreaName_lang"
        for col, source_col in zip(wanted, wanted):
            value = row[col]
            if value:
                return value, f"client:AreaTable.{source_col}"
        return None, "client:AreaTable.AreaName_lang"
    # Negative: QuestSort ID is the absolute value.
    if "QuestSort" not in {
        r[0] for r in client_conn.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'QuestSort'"
        )
    }:
        return None, "client:QuestSort.SortName_lang"
    cols = _table_columns(client_conn, "QuestSort")
    if "SortName_lang" not in cols or "ID" not in cols:
        return None, "client:QuestSort.SortName_lang"
    row = client_conn.execute(
        "SELECT SortName_lang FROM QuestSort WHERE ID = ?", (abs(zone_id),)
    ).fetchone()
    if row is None or not row["SortName_lang"]:
        return None, "client:QuestSort.SortName_lang"
    return row["SortName_lang"], "client:QuestSort.SortName_lang"


def _faction_name(client_conn: sqlite3.Connection, faction_id: Any) -> str | None:
    """Faction display name from the client layer (``Faction.Name_lang``).

    Any absence (no table/column/row, empty name, non-int ID) stays
    unresolved (None) — callers render the ID with an explicit
    "(name not resolved)" note instead of a bare ``faction <id>``.
    """
    try:
        fid = int(faction_id)
    except (TypeError, ValueError):
        return None
    cols = _table_columns(client_conn, "Faction")
    if "ID" not in cols or "Name_lang" not in cols:
        return None
    try:
        row = client_conn.execute(
            "SELECT Name_lang FROM Faction WHERE ID = ?", (fid,)
        ).fetchone()
    except sqlite3.Error:
        return None
    if row is None or not row[0]:
        return None
    return row[0]


def _zone_name_fields(client_conn: sqlite3.Connection, zone_id: Any,
                      m: dict[str, str], reasons: dict[str, str],
                      world_row_missing: bool = False) -> tuple[str | None, str | None, dict[str, Any]]:
    """(zone_name, zone_name_source, provenance) for a world zone ID.

    Resolved names carry client-layer provenance (real client build).
    Unresolved nonzero/0 IDs keep the ``zone_name_not_resolved`` reason;
    a missing zone ID keeps ``zone_id_missing``; a client-only record
    keeps ``world_row_missing``. The returned provenance dict is meant
    to be stored under both ``zone_name`` and ``zone_name_source``.
    """
    client_version = m.get("build_version")
    name, source = _resolve_zone_name(client_conn, zone_id)
    if world_row_missing:
        prov = _wprov("client", "client:AreaTable.AreaName_lang", client_version,
                      "not_available", "world_row_missing",
                      reasons["world_row_missing"],
                      locale=m.get("locale"), exported_at=m.get("exported_at"))
        return None, None, prov
    if name is not None:
        prov = _wprov("client", source or "client:AreaTable.AreaName_lang",
                      client_version, "available",
                      locale=m.get("locale"), exported_at=m.get("exported_at"))
        return name, source, prov
    if zone_id is None:
        code = "zone_id_missing"
        default_source = "client:AreaTable.AreaName_lang"
    else:
        code = "zone_name_not_resolved"
        default_source = source or "client:AreaTable.AreaName_lang"
    prov = _wprov("client", default_source, client_version, "not_available",
                  code, reasons[code],
                  locale=m.get("locale"), exported_at=m.get("exported_at"))
    return None, None, prov


def quest(client_conn: sqlite3.Connection, wconn: sqlite3.Connection, quest_id: int) -> dict[str, Any]:
    """One quest record merging the client export (presence) and world rows.

    Returns a 200-shaped record (available/partial) when the ID exists in
    either layer, or a 404-shaped not_available record (gaps quest_not_found)
    when it exists in neither. Raises sqlite3.Error if the world DB is
    unreadable; the caller maps that to 503 world_unavailable.
    """
    m = meta(client_conn)
    client_version = m.get("build_version")
    wmeta = world_meta(wconn)
    block = world_block(wmeta, client_version)
    v2 = _world_v2_features(wconn)
    is_v2 = v2["quest_rewards"]
    reasons = _world_reasons(wmeta, client_version, v2=is_v2)
    target_build = wmeta.get("target_build")

    has_questv2 = client_conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'QuestV2'"
    ).fetchone() is not None
    in_client = bool(
        has_questv2
        and client_conn.execute("SELECT 1 FROM QuestV2 WHERE ID = ?", (quest_id,)).fetchone()
    )

    row = wconn.execute("SELECT * FROM quests WHERE id = ?", (quest_id,)).fetchone()
    if row is None and not in_client:
        rec = _base("quest", quest_id, m)
        rec.update({
            "world": block,
            "layers": {**LAYER_STATUS, "world": "available"},
            "availability": "not_available",
            "fields": {},
            "missing": ["record"],
            "provenance": {},
            "gaps": ["quest_not_found"],
        })
        return rec

    def na(layer: str, source: str, build: str | None, code: str) -> dict[str, Any]:
        return _wprov(layer, source, build, "not_available", code, reasons[code])

    def ok(layer: str, source: str, build: str | None) -> dict[str, Any]:
        return _wprov(layer, source, build, "available")

    fields: dict[str, Any] = {}
    provenance: dict[str, Any] = {}
    empty_group = {"npcs": [], "objects": [], "items": []}

    if row is None:
        # Client-only: every world field unavailable, never guessed (C9).
        fields = {
            "title": None, "level": None, "zone_id": None, "zone_kind": None,
            "zone_name": None, "zone_name_source": None,
            "objective_text": None, "description": None,
            "givers": dict(empty_group), "finishers": dict(empty_group),
            "related_quests": [], "linked_items": [], "rewards": None,
            "in_client_questv2": True,
        }
        if v2["objectives_text_lines"]:
            fields["objectives_text_lines"] = None
        if v2["related_quests_items"]:
            fields["related_quest_items"] = []
        if v2["start_items"]:
            fields["start_items"] = []
        if v2["reputation_reward"]:
            fields["reputation_reward"] = None
            fields["reputation_reward_named"] = None
        if v2["source_item_id"]:
            fields["source_item_id"] = None
            fields["source_item"] = None
        if v2["required_source_items"]:
            fields["required_source_items"] = None
            fields["required_source_items_named"] = None
        # copy empty lists per group so callers cannot alias-mutate
        fields["givers"] = {"npcs": [], "objects": [], "items": []}
        fields["finishers"] = {"npcs": [], "objects": [], "items": []}
        provenance = {
            "title": na("world", "world:questie quests.title", target_build, "world_row_missing"),
            "level": na("world", "world:questie quests.level", target_build, "world_row_missing"),
            "zone_id": na("world", "world:questie quests.zone", target_build, "world_row_missing"),
            "zone_kind": na("derived", "derived: sign of world:questie quests.zone", None, "world_row_missing"),
            "zone_name": _zone_name_fields(client_conn, None, m, reasons, world_row_missing=True)[2],
            "zone_name_source": _zone_name_fields(client_conn, None, m, reasons, world_row_missing=True)[2],
            "objective_text": na("world", "world:questie quests.objective_text", target_build, "world_row_missing"),
            "description": na("world", "world:questie quests.description", target_build, "world_row_missing"),
            "givers": na("derived", "derived: world:questie quests.giver_npcs + quests.starts[1] + quests.starts[2] with npcs/objects/items names", None, "world_row_missing"),
            "finishers": na("derived", "derived: world:questie quests.finisher_npcs + quests.ends[1] + quests.ends[2] with npcs/objects/items names", None, "world_row_missing"),
            "related_quests": na("derived", "derived: world:questie quest_relations + quests.title", None, "world_row_missing"),
            "linked_items": na("derived", "derived: world:questie items.quest_ids + items.name", None, "world_row_missing"),
            "rewards": na("derived", "none: client export has no quest-keyed reward table; world items.quest_ids merges questRewards/relatedQuests/startQuest", None, "rewards_not_in_export") if not is_v2 else na("world", "world:questie quest_rewards", target_build, "world_row_missing"),
            "in_client_questv2": _wprov("client", "client:QuestV2.ID", client_version, "available",
                                         locale=m.get("locale"), exported_at=m.get("exported_at")),
        }
        if v2["objectives_text_lines"]:
            provenance["objectives_text_lines"] = na("world", "world:questie quests.objectives_text_lines", target_build, "world_row_missing")
        if v2["related_quests_items"]:
            provenance["related_quest_items"] = na("world", "world:questie related_quests_items", target_build, "world_row_missing")
        if v2["start_items"]:
            provenance["start_items"] = na("world", "world:questie start_items", target_build, "world_row_missing")
        if v2["reputation_reward"]:
            provenance["reputation_reward"] = na("world", "world:questie quests.reputation_reward", target_build, "world_row_missing")
            provenance["reputation_reward_named"] = na("derived", "derived: client Faction.Name_lang names for world:questie quests.reputation_reward faction ids", None, "world_row_missing")
        if v2["source_item_id"]:
            provenance["source_item_id"] = na("world", "world:questie quests.source_item_id", target_build, "world_row_missing")
            provenance["source_item"] = na("derived", "derived: world:questie items.name for quests.source_item_id", None, "world_row_missing")
        if v2["required_source_items"]:
            provenance["required_source_items"] = na("world", "world:questie quests.required_source_items", target_build, "world_row_missing")
            provenance["required_source_items_named"] = na("derived", "derived: world:questie items.name for quests.required_source_items", None, "world_row_missing")
        gaps = ["world_row_missing"] if is_v2 else ["world_row_missing", "rewards_not_in_export"]
        rec = _base("quest", quest_id, m)
        rec.update({
            "world": block,
            "layers": {**LAYER_STATUS, "client": "available", "world": "not_available"},
            "availability": "partial",
            "fields": fields,
            "missing": list(QUEST_CORE_FIELDS),
            "provenance": provenance,
            "gaps": gaps,
        })
        return rec

    # World row present.
    fields["title"] = row["title"]
    fields["level"] = row["level"]
    fields["zone_id"] = row["zone"]
    fields["zone_kind"] = _zone_kind(row["zone"])
    _zn, _zn_src, _zn_prov = _zone_name_fields(client_conn, row["zone"], m, reasons)
    fields["zone_name"] = _zn
    fields["zone_name_source"] = _zn_src
    fields["objective_text"] = row["objective_text"]
    fields["description"] = row["description"]

    starts = _starts_triple(row["starts"])
    ends = _starts_triple(row["ends"])
    giver_npc_ids = [int(v) for v in _json_list(row["giver_npcs"]) if isinstance(v, int)]
    finisher_npc_ids = [int(v) for v in _json_list(row["finisher_npcs"]) if isinstance(v, int)]
    fields["givers"] = {
        "npcs": _named(wconn, "npcs", giver_npc_ids),
        "objects": _named(wconn, "objects", starts[1]),
        "items": _named(wconn, "items", starts[2]),
    }
    fields["finishers"] = {
        "npcs": _named(wconn, "npcs", finisher_npc_ids),
        "objects": _named(wconn, "objects", ends[1]),
        "items": _named(wconn, "items", ends[2]),
    }

    related: list[dict[str, Any]] = []
    for rel in wconn.execute(
        "SELECT relation_type, related_quest_id FROM quest_relations WHERE quest_id = ? "
        "ORDER BY relation_type, related_quest_id",
        (quest_id,),
    ):
        trow = wconn.execute(
            "SELECT title FROM quests WHERE id = ?", (rel["related_quest_id"],)
        ).fetchone()
        related.append({
            "relation_type": rel["relation_type"],
            "id": int(rel["related_quest_id"]),
            "title": trow["title"] if trow is not None else None,
        })
    fields["related_quests"] = related

    linked: list[dict[str, Any]] = []
    for irow in wconn.execute("SELECT id, name, quest_ids FROM items"):
        if quest_id in _json_list(irow["quest_ids"]):
            linked.append({"id": int(irow["id"]), "name": irow["name"]})
    linked.sort(key=lambda e: e["id"])
    fields["linked_items"] = linked
    if is_v2:
        fields["rewards"] = _typed_item_links(wconn, "quest_rewards", quest_id)
    else:
        fields["rewards"] = None
    if v2["related_quests_items"]:
        fields["related_quest_items"] = _typed_item_links(
            wconn, "related_quests_items", quest_id)
    if v2["start_items"]:
        fields["start_items"] = _typed_item_links(wconn, "start_items", quest_id)
    if v2["objectives_text_lines"]:
        raw_lines = row["objectives_text_lines"]
        lines = (
            None if raw_lines is None
            else [s for s in _json_list(raw_lines) if isinstance(s, str)]
        )
        # An empty stored list records no lines; report it as null, not [].
        fields["objectives_text_lines"] = lines or None
    if v2["reputation_reward"]:
        rep = (
            None if row["reputation_reward"] is None
            else _json_list(row["reputation_reward"])
        )
        fields["reputation_reward"] = rep or None
        fields["reputation_reward_named"] = (
            None if not rep else [
                {
                    "faction_id": int(pair[0]),
                    "faction_name": _faction_name(client_conn, pair[0]),
                    "amount": pair[1],
                }
                for pair in rep
                if isinstance(pair, (list, tuple)) and len(pair) == 2
                and isinstance(pair[0], int) and not isinstance(pair[0], bool)
            ] or None
        )
    if v2["source_item_id"]:
        fields["source_item_id"] = row["source_item_id"]
        fields["source_item"] = (
            None if row["source_item_id"] is None
            else _named(wconn, "items", [int(row["source_item_id"])])[0]
        )
    if v2["required_source_items"]:
        req = (
            None if row["required_source_items"] is None
            else [int(v) for v in _json_list(row["required_source_items"])
                  if isinstance(v, int) and not isinstance(v, bool)]
        )
        fields["required_source_items"] = req or None
        fields["required_source_items_named"] = (
            None if not req else _named(wconn, "items", req)
        )
    fields["in_client_questv2"] = in_client

    def scalar_prov(field_name: str, source: str, code: str) -> dict[str, Any]:
        if fields[field_name] is None:
            return na("world", source, target_build, code)
        return ok("world", source, target_build)

    provenance["title"] = scalar_prov("title", "world:questie quests.title", "world_row_missing")
    provenance["level"] = scalar_prov("level", "world:questie quests.level", "world_row_missing")
    provenance["zone_id"] = (
        na("world", "world:questie quests.zone", target_build, "zone_id_missing")
        if fields["zone_id"] is None else ok("world", "world:questie quests.zone", target_build)
    )
    provenance["zone_kind"] = (
        na("derived", "derived: sign of world:questie quests.zone", None, "zone_id_missing")
        if fields["zone_kind"] is None
        else ok("derived", "derived: sign of world:questie quests.zone", None)
    )
    provenance["zone_name"] = _zn_prov
    provenance["zone_name_source"] = _zn_prov
    provenance["objective_text"] = scalar_prov(
        "objective_text", "world:questie quests.objective_text", "objective_text_missing")
    provenance["description"] = scalar_prov(
        "description", "world:questie quests.description", "objective_text_missing")

    giver_empty = not any(fields["givers"][k] for k in ("npcs", "objects", "items"))
    finisher_empty = not any(fields["finishers"][k] for k in ("npcs", "objects", "items"))
    provenance["givers"] = (
        na("derived", "derived: world:questie quests.giver_npcs + quests.starts[1] + quests.starts[2] with npcs/objects/items names", None, "giver_not_recorded")
        if giver_empty else
        ok("derived", "derived: world:questie quests.giver_npcs + quests.starts[1] + quests.starts[2] with npcs/objects/items names", None)
    )
    provenance["finishers"] = (
        na("derived", "derived: world:questie quests.finisher_npcs + quests.ends[1] + quests.ends[2] with npcs/objects/items names", None, "finisher_not_recorded")
        if finisher_empty else
        ok("derived", "derived: world:questie quests.finisher_npcs + quests.ends[1] + quests.ends[2] with npcs/objects/items names", None)
    )
    # A related target with no title: still present-empty/list available; the
    # unresolved entry carries a null title (C10) — provenance stays available
    # because the relation row itself is recorded.
    provenance["related_quests"] = ok("derived", "derived: world:questie quest_relations + quests.title", None)
    provenance["linked_items"] = ok("derived", "derived: world:questie items.quest_ids + items.name", None)
    if is_v2:
        provenance["rewards"] = _wprov(
            "world", "world:questie quest_rewards", target_build, "available",
            caveat=REWARDS_V2_CAVEAT)
    else:
        provenance["rewards"] = na(
            "derived",
            "none: client export has no quest-keyed reward table; world items.quest_ids merges questRewards/relatedQuests/startQuest",
            None, "rewards_not_in_export")
    if v2["related_quests_items"]:
        provenance["related_quest_items"] = ok(
            "world", "world:questie related_quests_items", target_build)
    if v2["start_items"]:
        provenance["start_items"] = ok("world", "world:questie start_items", target_build)
    if v2["objectives_text_lines"]:
        provenance["objectives_text_lines"] = (
            ok("world", "world:questie quests.objectives_text_lines", target_build)
            if fields["objectives_text_lines"] is not None else
            na("world", "world:questie quests.objectives_text_lines", target_build,
               "objective_text_missing"))
    if v2["reputation_reward"]:
        provenance["reputation_reward"] = scalar_prov(
            "reputation_reward", "world:questie quests.reputation_reward",
            "reputation_reward_not_recorded")
        provenance["reputation_reward_named"] = (
            _wprov("derived", "derived: client Faction.Name_lang names for world:questie quests.reputation_reward faction ids", client_version, "not_available", "reputation_reward_not_recorded", reasons["reputation_reward_not_recorded"], locale=m.get("locale"))
            if fields["reputation_reward_named"] is None else
            _wprov("derived", "derived: client Faction.Name_lang names for world:questie quests.reputation_reward faction ids", client_version, "available", locale=m.get("locale")))
    if v2["source_item_id"]:
        provenance["source_item_id"] = scalar_prov(
            "source_item_id", "world:questie quests.source_item_id",
            "source_item_not_recorded")
        provenance["source_item"] = (
            na("derived", "derived: world:questie items.name for quests.source_item_id", None, "source_item_not_recorded")
            if fields["source_item"] is None else
            ok("derived", "derived: world:questie items.name for quests.source_item_id", target_build))
    if v2["required_source_items"]:
        provenance["required_source_items"] = scalar_prov(
            "required_source_items", "world:questie quests.required_source_items",
            "required_source_items_not_recorded")
        provenance["required_source_items_named"] = (
            na("derived", "derived: world:questie items.name for quests.required_source_items", None, "required_source_items_not_recorded")
            if fields["required_source_items_named"] is None else
            ok("derived", "derived: world:questie items.name for quests.required_source_items", target_build))
    provenance["in_client_questv2"] = _wprov(
        "client", "client:QuestV2.ID", client_version, "available",
        locale=m.get("locale"), exported_at=m.get("exported_at"))

    missing: list[str] = []
    if fields["title"] is None:
        missing.append("title")
    if fields["level"] is None:
        missing.append("level")
    if fields["zone_id"] is None:
        missing.append("zone_id")
    if fields["objective_text"] is None:
        missing.append("objective_text")
    if giver_empty:
        missing.append("givers")
    if finisher_empty:
        missing.append("finishers")

    gaps: list[str] = []
    for fname in QUEST_FIELDS:
        code = provenance[fname].get("reason_code")
        if code and code not in gaps:
            gaps.append(code)
    if fields["zone_id"] is not None and fields.get("zone_name") is None and "zone_name_not_resolved" not in gaps:
        gaps.append("zone_name_not_resolved")
    if linked and "linked_items_untyped" not in gaps:
        gaps.append("linked_items_untyped")
    if not in_client and "not_in_client_questv2" not in gaps:
        gaps.append("not_in_client_questv2")

    rec = _base("quest", quest_id, m)
    rec.update({
        "world": block,
        "layers": {**LAYER_STATUS, "client": "available", "world": "available"},
        "availability": "partial" if missing else "available",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    return rec


# --- NPC / object world records (brief §4.2/§4.3, fixtures D/E) ---

NPC_CORE_FIELDS = ("name", "level", "zone_id", "spawns")
OBJECT_CORE_FIELDS = ("name", "zone_id", "spawns")
NPC_FIELDS = (
    "name", "client_name", "name_conflict", "level", "zone_id", "zone_kind",
    "zone_name", "zone_name_source", "spawns", "gives_quests", "finishes_quests",
)
OBJECT_FIELDS = (
    "name", "client_name", "name_conflict", "zone_id", "zone_kind",
    "zone_name", "zone_name_source", "spawns", "linked_quests",
)

# --- Rare annotation fields (RARE-LAYER-BRIEF §6 Slice 3) ---
# Positive-only community annotation (Slice 1): ``listed`` renders a
# chip + details row; ``not_listed`` is absence from a curated list,
# never a "not rare" verdict (§8.9); ``unknown`` covers a missing
# layer or build/commit drift, where no stale badge may render (§8.7).
RARE_FIELDS = ("rare_status", "rare_src", "rare_build", "rare_commit",
               "rare_evidence")
RARE_SOURCE_LABEL = "community:foreverdb"
RARE_NOT_LISTED_CAVEAT = (
    "not listed in the ForeverDB 414 — absence is not a non-rare verdict"
)


def _rare_view(status: Any, src: Any, build: Any, commit: Any,
               client_version: str | None) -> tuple[dict[str, Any], dict[str, Any]]:
    """(fields, provenance) for the rare annotation on one NPC (§6).

    Drift rule: a listed/not_listed row whose recorded ``build``
    differs from the served client build is ``unknown`` — the stale
    annotation is never rendered as a badge (§6/§8.7); its src/build
    stay in the API fields as drift evidence, with a not_available
    provenance naming the mismatch. An absent layer is likewise
    ``unknown`` with no source/build invented.
    """
    src_s = src if isinstance(src, str) and src else None
    build_s = build if isinstance(build, str) and build else None
    commit_s = commit if isinstance(commit, str) and commit else None
    layer = src_s or RARE_SOURCE_LABEL
    source = "community:foreverdb:rarenpc annotation"
    if status not in ("listed", "not_listed") or src_s is None or build_s is None:
        fields = {"rare_status": "unknown", "rare_src": src_s,
                  "rare_build": build_s, "rare_commit": commit_s,
                  "rare_evidence": None}
        return fields, _wprov(
            layer, source, build_s, "not_available",
            "rare_status_unavailable", ORACLE_REASONS["rare_status_unavailable"])
    if client_version and build_s != client_version:
        fields = {"rare_status": "unknown", "rare_src": src_s,
                  "rare_build": build_s, "rare_commit": commit_s,
                  "rare_evidence": None}
        return fields, _wprov(
            layer, source, build_s, "not_available",
            "rare_build_drift", ORACLE_REASONS["rare_build_drift"])
    evidence = f"ForeverDB rarenpc, commit {commit_s}" if commit_s else "ForeverDB rarenpc"
    fields = {"rare_status": status, "rare_src": src_s, "rare_build": build_s,
              "rare_commit": commit_s, "rare_evidence": evidence}
    prov = _wprov(layer, source, build_s, "available",
                  caveat=RARE_NOT_LISTED_CAVEAT if status == "not_listed" else None)
    return fields, prov



def _client_named(conn: sqlite3.Connection, table: str, ident: int) -> tuple[bool, Any]:
    """(row_present, Name_lang) from a client table, table-absence tolerant."""
    has = conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?", (table,)
    ).fetchone()
    if has is None:
        return False, None
    row = conn.execute(f"SELECT Name_lang FROM {table} WHERE ID = ?", (ident,)).fetchone()
    if row is None:
        return False, None
    return True, row["Name_lang"]


def _spawns_summary(raw: Any, client_conn: sqlite3.Connection | None = None) -> dict[str, Any] | None:
    """{point_count, zones, zone_names} from stored spawns JSON; never coordinates.

    ``zone_names`` maps each zone ID (as a string, JSON-style) to its
    client AreaTable/QuestSort name, or None when unresolved — so the
    reading path never prints a bare ``in zone <id>``.
    """
    if raw is None:
        return None
    try:
        parsed = json.loads(raw)
    except (TypeError, ValueError):
        return None
    if not isinstance(parsed, dict):
        return None
    zones: list[int] = []
    point_count = 0
    for key, points in parsed.items():
        try:
            zones.append(int(key))
        except (TypeError, ValueError):
            continue
        if isinstance(points, list):
            point_count += len(points)
    zones.sort()
    zone_names = {
        str(z): (_resolve_zone_name(client_conn, z)[0] if client_conn is not None else None)
        for z in zones
    }
    return {"point_count": point_count, "zones": zones, "zone_names": zone_names}


def _npc_object(client_conn: sqlite3.Connection, wconn: sqlite3.Connection,
                kind: str, ident: int) -> dict[str, Any]:
    """Shared NPC/object record builder (brief §4.2/§4.3).

    ``kind`` is ``"npc"`` or ``"object"``. Returns a 404-shaped
    ``not_available`` record when the ID is in neither layer.
    """
    is_npc = kind == "npc"
    world_table = "npcs" if is_npc else "objects"
    client_table = "Creature" if is_npc else "GameObjects"
    field_names = NPC_FIELDS if is_npc else OBJECT_FIELDS
    core_fields = NPC_CORE_FIELDS if is_npc else OBJECT_CORE_FIELDS
    client_missing_key = (
        "client_row_missing_creature" if is_npc else "client_row_missing_gameobjects"
    )

    m = meta(client_conn)
    client_version = m.get("build_version")
    wmeta = world_meta(wconn)
    block = world_block(wmeta, client_version)
    reasons = _world_reasons(
        wmeta, client_version,
        v2=_world_v2_features(wconn)["quest_rewards"])
    target_build = wmeta.get("target_build")

    client_present, client_name = _client_named(client_conn, client_table, ident)
    if client_name is None:
        client_present = False
    row = wconn.execute(f"SELECT * FROM {world_table} WHERE id = ?", (ident,)).fetchone()

    if row is None and not client_present:
        rec = _base(kind, ident, m)
        rec.update({
            "world": block,
            "layers": {**LAYER_STATUS, "world": "available"},
            "availability": "not_available",
            "fields": {},
            "missing": ["record"],
            "provenance": {},
            "gaps": [f"{kind}_not_found"],
        })
        return rec

    def na(layer: str, source: str, build: str | None, code: str,
           reason_text: str | None = None) -> dict[str, Any]:
        return _wprov(layer, source, build, "not_available", code,
                      reasons[code] if reason_text is None else reason_text)

    def ok(layer: str, source: str, build: str | None) -> dict[str, Any]:
        return _wprov(layer, source, build, "available")

    client_source = f"client:{client_table}.Name_lang"
    world_name_source = f"world:questie {world_table}.name"
    zone_source = f"world:questie {world_table}.zone"
    spawns_source = (
        f"derived: world:questie {world_table}.spawns JSON "
        "(point_count and zones only; no coordinates exposed)"
    )
    conflict_source = f"derived: world:questie {world_table}.name vs {client_source} (byte comparison)"

    def client_ok() -> dict[str, Any]:
        return _wprov("client", client_source, client_version, "available",
                      locale=m.get("locale"), exported_at=m.get("exported_at"))

    fields: dict[str, Any] = {}
    provenance: dict[str, Any] = {}

    if row is None:
        # Client-only partial (D7/E8): name from client, world fields missing.
        fields["name"] = client_name
        fields["client_name"] = client_name
        fields["name_conflict"] = False
        if is_npc:
            fields["level"] = None
        fields["zone_id"] = None
        fields["zone_kind"] = None
        fields["zone_name"] = None
        fields["zone_name_source"] = None
        fields["spawns"] = None
        if is_npc:
            fields["gives_quests"] = []
            fields["finishes_quests"] = []
        else:
            fields["linked_quests"] = []
        provenance["name"] = client_ok()
        provenance["client_name"] = client_ok()
        provenance["name_conflict"] = ok("derived", conflict_source, None)
        if is_npc:
            provenance["level"] = na("world", f"world:questie {world_table}.level", target_build, "world_row_missing")
        provenance["zone_id"] = na("world", zone_source, target_build, "world_row_missing")
        provenance["zone_kind"] = na("derived", f"derived: sign of {zone_source}", None, "world_row_missing")
        _zn_prov = _zone_name_fields(client_conn, None, m, reasons, world_row_missing=True)[2]
        provenance["zone_name"] = _zn_prov
        provenance["zone_name_source"] = _zn_prov
        provenance["spawns"] = na("derived", spawns_source, None, "world_row_missing")
        if is_npc:
            # No world row: the annotation covers oracle NPCs only, so
            # the honest state here is unknown (§6/§8.7), never a guess.
            _rf, _rp = _rare_view(None, None, None, None, client_version)
            fields.update(_rf)
            provenance["rare_status"] = _rp
            provenance["gives_quests"] = na("derived", "derived: world:questie quests.giver_npcs + quests.title", None, "world_row_missing")
            provenance["finishes_quests"] = na("derived", "derived: world:questie quests.finisher_npcs + quests.title", None, "world_row_missing")
        else:
            provenance["linked_quests"] = na(
                "derived",
                "derived: world:questie objects.quest_ids + quests.title + quests.starts[1] + quests.ends[1]",
                None, "world_row_missing")
        missing = [f for f in core_fields if fields[f] is None]
        gaps: list[str] = []
        for fname in field_names:
            code = provenance[fname].get("reason_code")
            if code and code not in gaps:
                gaps.append(code)
        rec = _base(kind, ident, m)
        rec.update({
            "world": block,
            "layers": {**LAYER_STATUS, "client": "available", "world": "not_available"},
            "availability": "partial",
            "fields": fields,
            "missing": missing,
            "provenance": provenance,
            "gaps": gaps,
        })
        return rec

    # World row present. Empty string name is present, never missing.
    world_name = row["name"]
    name_conflict = bool(
        world_name is not None and client_present and client_name is not None
        and world_name != client_name
    )
    if world_name is not None:
        fields["name"] = world_name
        provenance["name"] = ok("world", world_name_source, target_build)
    elif client_present:
        fields["name"] = client_name
        provenance["name"] = client_ok()
    else:
        fields["name"] = None
        provenance["name"] = na("world", world_name_source, target_build, "world_row_missing")

    fields["client_name"] = client_name if client_present else None
    provenance["client_name"] = (
        client_ok() if client_present
        else na("client", client_source, client_version, "client_row_missing", reasons[client_missing_key])
    )
    fields["name_conflict"] = name_conflict
    provenance["name_conflict"] = ok("derived", conflict_source, None)

    if is_npc:
        fields["level"] = row["level"]
        provenance["level"] = (
            na("world", f"world:questie {world_table}.level", target_build, "world_row_missing")
            if fields["level"] is None else ok("world", f"world:questie {world_table}.level", target_build)
        )
    fields["zone_id"] = row["zone"]
    fields["zone_kind"] = _zone_kind(row["zone"])
    _zn, _zn_src, _zn_prov = _zone_name_fields(client_conn, row["zone"], m, reasons)
    fields["zone_name"] = _zn
    fields["zone_name_source"] = _zn_src
    provenance["zone_id"] = (
        na("world", zone_source, target_build, "zone_id_missing")
        if fields["zone_id"] is None else ok("world", zone_source, target_build)
    )
    provenance["zone_kind"] = (
        na("derived", f"derived: sign of {zone_source}", None, "zone_id_missing")
        if fields["zone_kind"] is None else ok("derived", f"derived: sign of {zone_source}", None)
    )
    provenance["zone_name"] = _zn_prov
    provenance["zone_name_source"] = _zn_prov

    fields["spawns"] = _spawns_summary(row["spawns"], client_conn)
    # YELLOW-07-3: the spawns JSON comes from world-layer rows, so its
    # provenance carries the world target build, not a blank.
    provenance["spawns"] = (
        na("derived", spawns_source, target_build, "spawns_missing")
        if fields["spawns"] is None else ok("derived", spawns_source, target_build)
    )

    if is_npc:
        # Rare annotation (§6): read the columns when the world table
        # carries them (Slice 1 writes them into the oracle; a plain
        # world DB without them is the honest ``unknown`` state).
        _cols = row.keys()
        _rf, _rp = _rare_view(
            row["rare_status"] if "rare_status" in _cols else None,
            row["rare_src"] if "rare_src" in _cols else None,
            row["rare_build"] if "rare_build" in _cols else None,
            row["rare_commit"] if "rare_commit" in _cols else None,
            client_version)
        fields.update(_rf)
        provenance["rare_status"] = _rp

    if is_npc:
        gives: list[dict[str, Any]] = []
        finishes: list[dict[str, Any]] = []
        for qrow in wconn.execute(
            "SELECT id, title, giver_npcs, finisher_npcs FROM quests ORDER BY id"
        ):
            qid = int(qrow["id"])
            if ident in [int(v) for v in _json_list(qrow["giver_npcs"]) if isinstance(v, int) and not isinstance(v, bool)]:
                gives.append({"id": qid, "title": qrow["title"]})
            if ident in [int(v) for v in _json_list(qrow["finisher_npcs"]) if isinstance(v, int) and not isinstance(v, bool)]:
                finishes.append({"id": qid, "title": qrow["title"]})
        fields["gives_quests"] = gives
        fields["finishes_quests"] = finishes
        provenance["gives_quests"] = ok(
            "derived", "derived: world:questie quests.giver_npcs + quests.title", None)
        provenance["finishes_quests"] = ok(
            "derived", "derived: world:questie quests.finisher_npcs + quests.title", None)
    else:
        linked: list[dict[str, Any]] = []
        for qid in sorted({int(v) for v in _json_list(row["quest_ids"]) if isinstance(v, int) and not isinstance(v, bool)}):
            qrow = wconn.execute(
                "SELECT title, starts, ends FROM quests WHERE id = ?", (qid,)
            ).fetchone()
            if qrow is None:
                linked.append({"id": qid, "title": None, "role": "unclassified"})
                continue
            starts = _starts_triple(qrow["starts"])[1]
            ends = _starts_triple(qrow["ends"])[1]
            is_start = ident in starts
            is_end = ident in ends
            if is_start and is_end:
                role = "starts_and_ends"
            elif is_start:
                role = "starts"
            elif is_end:
                role = "ends"
            else:
                role = "unclassified"
            linked.append({"id": qid, "title": qrow["title"], "role": role})
        fields["linked_quests"] = linked
        provenance["linked_quests"] = ok(
            "derived",
            "derived: world:questie objects.quest_ids + quests.title + quests.starts[1] + quests.ends[1]",
            None)

    missing = [f for f in core_fields if fields.get(f) is None]
    gaps = []
    for fname in field_names:
        code = provenance[fname].get("reason_code")
        if code and code not in gaps:
            gaps.append(code)
    if fields["zone_id"] is not None and fields.get("zone_name") is None and "zone_name_not_resolved" not in gaps:
        gaps.append("zone_name_not_resolved")
    if name_conflict and "name_conflict" not in gaps:
        gaps.append("name_conflict")

    rec = _base(kind, ident, m)
    rec.update({
        "world": block,
        "layers": {**LAYER_STATUS, "client": "available", "world": "available"},
        "availability": "partial" if missing else "available",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    return rec


def npc(client_conn: sqlite3.Connection, wconn: sqlite3.Connection, npc_id: int) -> dict[str, Any]:
    """One NPC record (brief §4.2). See ``quest`` for the contract."""
    return _npc_object(client_conn, wconn, "npc", npc_id)


def game_object(client_conn: sqlite3.Connection, wconn: sqlite3.Connection, object_id: int) -> dict[str, Any]:
    """One object record (brief §4.3). See ``quest`` for the contract."""
    return _npc_object(client_conn, wconn, "object", object_id)


# --- Dungeon / encounter records (Wave 2 pages §5 #3) ---
#
# Client-primary: the Map row and DungeonEncounter rows live in the client
# export. Boss→NPC links are a *derived* exact-name match between the
# client encounter Name_lang and the world layer's npcs.name — labelled
# ``derived_name_match`` everywhere, never an identity claim, and only when
# exactly one world NPC carries that exact name.
#
# Stated rules (PAGES.md §5 #3 / card):
# - Scope is the Map rows that have encounters (49 resolved maps on the
#   pinned build), plus the missing-map state below. A Map row with no
#   encounters is ``dungeon_not_found`` here, not an empty dungeon page.
# - MapID 0: a continent map (InstanceType 0, "none"), not an instance.
#   Rendered as a plain not-an-instance state; encounter rows recorded
#   against it are not presented as bosses.
# - MapID 13 ("Test Dungeon" on the pinned build) is excluded: a test
#   map, never a dungeon page (404-shaped ``test_dungeon_excluded``).
# - Encounters whose MapID has no Map row (3002 on the pinned build)
#   render an explicit missing-map state with the encounter list — not a
#   404 and never a guessed name.
# - Zone: the only proven Map→area join is the client Map row's own
#   ``AreaTableID`` FK (0 = none recorded). When nonzero it resolves via
#   client ``AreaTable.AreaName_lang``; otherwise no zone link is shown.

DUNGEON_FIELDS = ("name", "instance_type", "instance_type_id", "encounters",
                  "zone_id", "zone_name", "zone_name_source",
                  "min_level", "max_level_suggestion", "max_players",
                  "group_finder_activities")
INSTANCE_TYPE_WORDS = {0: "none", 1: "dungeon", 2: "raid", 3: "pvp"}
TEST_DUNGEON_MAP_ID = 13
DERIVED_NAME_MATCH_REASON = (
    "Boss links are derived_name_match: the client DungeonEncounter.Name_lang "
    "exactly equals a world npcs.name. An exact name match is not an identity "
    "claim that the encounter boss and that NPC are the same entity."
)
BOSS_NPC_NOT_MATCHED_REASON = (
    "No exact-name world NPC match is recorded for one or more encounters; "
    "those encounters carry no boss link."
)
MAP_ROW_MISSING_REASON = (
    "No client Map row exists for this MapID; the map name and instance type "
    "are not recorded in this export and are not guessed."
)
ZONE_NOT_RECORDED_REASON = (
    "The client Map row records no AreaTableID (0) for this map, so no zone "
    "link is shown; no Map/area join is asserted."
)
NOT_AN_INSTANCE_REASON = (
    "This map's client InstanceType is 0 (none): it is not an instance, so "
    "it is not rendered as a dungeon page and its encounter rows are not "
    "presented as bosses."
)
TEST_DUNGEON_EXCLUDED_REASON = (
    "MapID 13 is the test map \"Test Dungeon\" on the pinned build; test maps "
    "are excluded and never rendered as dungeon pages."
)
GROUP_FINDER_NOT_RECORDED_REASON = (
    "No client GroupFinderActivity row records this MapID in this export, "
    "so the level range and group size are not recorded and are not guessed."
)
GROUP_FINDER_AMBIGUOUS_REASON = (
    "More than one client GroupFinderActivity row records this MapID with "
    "different values; no single value is picked — each activity row is "
    "listed as recorded."
)
DUNGEON_ENCOUNTERS_SOURCE = (
    "derived: client:DungeonEncounter rows for this MapID, with boss_npc from "
    "an exact derived_name_match against world:npcs.name"
)


def _dungeon_gfa(
    client_conn: sqlite3.Connection,
    map_id: int,
    m: dict[str, Any],
    *,
    not_an_instance: bool = False,
) -> tuple[list[dict[str, Any]], int | None, int | None, int | None, bool, Any]:
    """Extract GroupFinderActivity rows + agreed level/player fields + prov helper."""
    client_version = m.get("build_version")
    gfa_activities: list[dict[str, Any]] = []
    if not not_an_instance:
        gfa_tables = {r[0] for r in client_conn.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'GroupFinderActivity'"
        )}
        if gfa_tables:
            gfa_cols = {r[1] for r in client_conn.execute(
                "PRAGMA table_info(GroupFinderActivity)")}
            need = {"ID", "MapID", "MinLevel", "MaxLevelSuggestion", "MaxPlayers"}
            if need <= gfa_cols:
                order = "OrderIndex, ID" if "OrderIndex" in gfa_cols else "ID"
                diff_names: dict[int, Any] = {}
                if "DifficultyID" in gfa_cols:
                    d_tables = {r[0] for r in client_conn.execute(
                        "SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'Difficulty'"
                    )}
                    if d_tables:
                        d_cols = {r[1] for r in client_conn.execute(
                            "PRAGMA table_info(Difficulty)")}
                        if {"ID", "Name_lang"} <= d_cols:
                            diff_names = {
                                int(r[0]): r[1] for r in client_conn.execute(
                                    "SELECT ID, Name_lang FROM Difficulty")
                            }
                for r in client_conn.execute(
                    f"SELECT * FROM GroupFinderActivity WHERE MapID = ? ORDER BY {order}",
                    (map_id,),
                ):
                    gfa_activities.append({
                        "id": int(r["ID"]),
                        "difficulty_id": int(r["DifficultyID"]) if "DifficultyID" in gfa_cols and r["DifficultyID"] is not None else None,
                        "difficulty_name": diff_names.get(int(r["DifficultyID"])) if "DifficultyID" in gfa_cols and r["DifficultyID"] is not None else None,
                        "min_level": int(r["MinLevel"]) if r["MinLevel"] else None,
                        "max_level_suggestion": int(r["MaxLevelSuggestion"]) if r["MaxLevelSuggestion"] else None,
                        "max_players": int(r["MaxPlayers"]) if r["MaxPlayers"] else None,
                    })

    def _agreed(key: str) -> Any:
        vals = {a[key] for a in gfa_activities if a[key] is not None}
        return vals.pop() if len(vals) == 1 else None

    agreed_min_level = _agreed("min_level")
    agreed_max_level = _agreed("max_level_suggestion")
    agreed_max_players = _agreed("max_players")
    gfa_ambiguous = any(
        len({a[k] for a in gfa_activities if a[k] is not None}) > 1
        for k in ("min_level", "max_level_suggestion", "max_players")
    )

    def _gfa_prov(source: str, value: Any) -> dict[str, Any]:
        if value is not None:
            return _wprov("client", source, client_version, "available",
                          locale=m.get("locale"), exported_at=m.get("exported_at"))
        if not_an_instance:
            return _wprov("client", source, client_version, "not_available",
                          "not_an_instance", NOT_AN_INSTANCE_REASON,
                          locale=m.get("locale"), exported_at=m.get("exported_at"))
        key = {"MinLevel": "min_level", "MaxLevelSuggestion": "max_level_suggestion",
               "MaxPlayers": "max_players"}.get(source.rsplit(".", 1)[-1])
        distinct = {a.get(key) for a in gfa_activities if a.get(key) is not None}
        if len(distinct) > 1:
            return _wprov("client", source, client_version, "not_available",
                          "group_finder_ambiguous", GROUP_FINDER_AMBIGUOUS_REASON,
                          locale=m.get("locale"), exported_at=m.get("exported_at"))
        return _wprov("client", source, client_version, "not_available",
                      "group_finder_not_recorded", GROUP_FINDER_NOT_RECORDED_REASON,
                      locale=m.get("locale"), exported_at=m.get("exported_at"))

    return gfa_activities, agreed_min_level, agreed_max_level, agreed_max_players, gfa_ambiguous, _gfa_prov


def dungeon_level_record(client_conn: sqlite3.Connection, map_id: int) -> dict[str, Any] | None:
    """Client-only dungeon level + group-size record for ask `dungeon.level`."""
    m = meta(client_conn)
    client_version = m.get("build_version")
    rows = {r["id"]: r for r in _dungeon_page_rows(client_conn)}
    row = rows.get(int(map_id))
    if row is None:
        return None
    (gfa_activities, agreed_min_level, agreed_max_level,
     agreed_max_players, gfa_ambiguous, _gfa_prov) = _dungeon_gfa(
         client_conn, int(map_id), m, not_an_instance=False)
    fields = {
        "name": row["name"],
        "instance_type": row["instance_type"],
        "min_level": agreed_min_level,
        "max_level_suggestion": agreed_max_level,
        "max_players": agreed_max_players,
        "group_finder_activities": gfa_activities,
    }
    provenance = {
        "name": _wprov("client", "client:Map.MapName_lang", client_version, "available",
                       locale=m.get("locale"), exported_at=m.get("exported_at")),
        "instance_type": _wprov("client", "client:Map.InstanceType", client_version, "available",
                                locale=m.get("locale"), exported_at=m.get("exported_at")),
        "min_level": _gfa_prov("client:GroupFinderActivity.MinLevel", agreed_min_level),
        "max_level_suggestion": _gfa_prov("client:GroupFinderActivity.MaxLevelSuggestion", agreed_max_level),
        "max_players": _gfa_prov("client:GroupFinderActivity.MaxPlayers", agreed_max_players),
        "group_finder_activities": _gfa_prov("client:GroupFinderActivity", gfa_activities or None),
    }
    missing = [k for k in ("min_level", "max_level_suggestion", "max_players")
               if fields[k] is None]
    gaps: list[str] = []
    if gfa_ambiguous:
        gaps.append("group_finder_ambiguous")
    elif not gfa_activities:
        gaps.append("group_finder_not_recorded")
    rec = _base("dungeon", int(map_id), m)
    rec.update({
        "availability": "partial" if missing else "available",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    return rec


def dungeon(client_conn: sqlite3.Connection, wconn: sqlite3.Connection,
            map_id: int) -> dict[str, Any]:
    """One dungeon/instance record from client Map + DungeonEncounter rows.

    ``wconn`` is required (same loader as the quest slice): boss links are
    derived from world ``npcs.name``. Raises sqlite3.Error if either layer
    is unreadable; the caller maps that to 503 world_unavailable.
    Returns a 404-shaped ``not_available`` record (gaps
    ``dungeon_not_found``) for MapIDs outside the stated scope.
    """
    m = meta(client_conn)
    client_version = m.get("build_version")
    wmeta = world_meta(wconn)
    block = world_block(wmeta, client_version)

    def not_found(gaps: list[str]) -> dict[str, Any]:
        rec = _base("dungeon", map_id, m)
        rec.update({
            "world": block,
            "layers": {**LAYER_STATUS, "world": "available"},
            "availability": "not_available",
            "fields": {},
            "missing": ["record"],
            "provenance": {},
            "gaps": gaps,
        })
        return rec

    tables = {r[0] for r in client_conn.execute(
        "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('Map', 'DungeonEncounter')"
    )}
    if tables != {"Map", "DungeonEncounter"}:
        return not_found(["dungeon_not_found"])

    map_row = client_conn.execute(
        "SELECT * FROM Map WHERE ID = ?", (map_id,)
    ).fetchone()
    map_cols = {r[1] for r in client_conn.execute("PRAGMA table_info(Map)")}
    enc_cols = {r[1] for r in client_conn.execute("PRAGMA table_info(DungeonEncounter)")}
    order_col = "OrderIndex" if "OrderIndex" in enc_cols else "ID"
    enc_rows = list(client_conn.execute(
        f"SELECT * FROM DungeonEncounter WHERE MapID = ? ORDER BY {order_col}, ID",
        (map_id,),
    ))

    if map_id == TEST_DUNGEON_MAP_ID and map_row is not None:
        return not_found(["dungeon_not_found", "test_dungeon_excluded"])
    if map_row is None and not enc_rows:
        return not_found(["dungeon_not_found"])
    if map_row is not None and not enc_rows and map_id != 0:
        # Scope rule: only Map rows that have encounters are dungeon pages.
        return not_found(["dungeon_not_found"])

    def client_prov(source: str, value: Any, code: str, reason: str) -> dict[str, Any]:
        if value is None or value == "":
            return _wprov("client", source, client_version, "not_available", code, reason,
                          locale=m.get("locale"), exported_at=m.get("exported_at"))
        return _wprov("client", source, client_version, "available",
                      locale=m.get("locale"), exported_at=m.get("exported_at"))

    map_name = map_row["MapName_lang"] if map_row is not None and "MapName_lang" in map_cols else None
    raw_type = map_row["InstanceType"] if map_row is not None and "InstanceType" in map_cols else None
    type_word = INSTANCE_TYPE_WORDS.get(raw_type, "unknown") if raw_type is not None else None
    area_id = map_row["AreaTableID"] if map_row is not None and "AreaTableID" in map_cols else None
    zone_id = int(area_id) if area_id else None
    zone_name, zone_source = (None, None)
    if zone_id is not None:
        zone_name, zone_source = _resolve_zone_name(client_conn, zone_id)
        if zone_source is None:
            zone_source = "client:AreaTable.AreaName_lang"

    not_an_instance = map_row is not None and raw_type == 0

    (gfa_activities, agreed_min_level, agreed_max_level,
     agreed_max_players, gfa_ambiguous, _gfa_prov) = _dungeon_gfa(
         client_conn, map_id, m, not_an_instance=not_an_instance)

    # Derived boss links: exact-name match against world npcs.name, only
    # when exactly one world NPC carries that exact name.
    encounters: list[dict[str, Any]] = []
    if not not_an_instance:
        names = sorted({r["Name_lang"] for r in enc_rows if r["Name_lang"]})
        by_name: dict[str, list[int]] = {}
        if names:
            marks = ", ".join("?" * len(names))
            for wrow in wconn.execute(
                f"SELECT id, name FROM npcs WHERE name IN ({marks})", names
            ):
                by_name.setdefault(wrow["name"], []).append(int(wrow["id"]))
        for r in enc_rows:
            enc_name = r["Name_lang"] if "Name_lang" in enc_cols else None
            ids = by_name.get(enc_name, []) if enc_name else []
            if len(ids) == 1:
                encounters.append({
                    "id": int(r["ID"]), "name": enc_name,
                    "boss_npc": {"id": ids[0], "name": enc_name},
                    "match": "derived_name_match",
                })
            else:
                encounters.append({
                    "id": int(r["ID"]), "name": enc_name,
                    "boss_npc": None, "match": None,
                })

    fields: dict[str, Any] = {
        "name": map_name,
        "instance_type": type_word,
        "instance_type_id": int(raw_type) if raw_type is not None else None,
        "encounters": encounters,
        "zone_id": zone_id,
        "zone_name": zone_name,
        "zone_name_source": zone_source,
        "min_level": agreed_min_level,
        "max_level_suggestion": agreed_max_level,
        "max_players": agreed_max_players,
        "group_finder_activities": gfa_activities,
    }

    provenance: dict[str, Any] = {
        "name": client_prov("client:Map.MapName_lang", map_name,
                            "map_row_missing", MAP_ROW_MISSING_REASON),
        "instance_type": client_prov("client:Map.InstanceType", type_word,
                                     "map_row_missing", MAP_ROW_MISSING_REASON),
        "instance_type_id": client_prov("client:Map.InstanceType", raw_type,
                                        "map_row_missing", MAP_ROW_MISSING_REASON),
        "zone_id": client_prov("client:Map.AreaTableID", zone_id,
                               "zone_not_recorded", ZONE_NOT_RECORDED_REASON),
        "zone_name": client_prov(zone_source or "client:AreaTable.AreaName_lang",
                                 zone_name, "zone_not_recorded", ZONE_NOT_RECORDED_REASON),
        "zone_name_source": client_prov(zone_source or "client:AreaTable.AreaName_lang",
                                        zone_source, "zone_not_recorded", ZONE_NOT_RECORDED_REASON),
        "min_level": _gfa_prov("client:GroupFinderActivity.MinLevel", agreed_min_level),
        "max_level_suggestion": _gfa_prov("client:GroupFinderActivity.MaxLevelSuggestion", agreed_max_level),
        "max_players": _gfa_prov("client:GroupFinderActivity.MaxPlayers", agreed_max_players),
        "group_finder_activities": _gfa_prov("client:GroupFinderActivity", gfa_activities or None),
    }
    if not_an_instance:
        provenance["encounters"] = _wprov(
            "derived", DUNGEON_ENCOUNTERS_SOURCE, None, "not_available",
            "not_an_instance", NOT_AN_INSTANCE_REASON)
    elif encounters and all(e["boss_npc"] is not None for e in encounters):
        provenance["encounters"] = _wprov(
            "derived", DUNGEON_ENCOUNTERS_SOURCE, None, "available")
    elif encounters:
        provenance["encounters"] = _wprov(
            "derived", DUNGEON_ENCOUNTERS_SOURCE, None, "not_available",
            "boss_npc_not_matched", BOSS_NPC_NOT_MATCHED_REASON)
    else:
        provenance["encounters"] = _wprov(
            "derived", DUNGEON_ENCOUNTERS_SOURCE, None, "not_available",
            "map_row_missing", MAP_ROW_MISSING_REASON)
    provenance = {fname: provenance[fname] for fname in DUNGEON_FIELDS}

    missing: list[str] = []
    if map_name is None:
        missing.append("name")
    if type_word is None:
        missing.append("instance_type")
    if agreed_min_level is None:
        missing.append("min_level")
    if agreed_max_level is None:
        missing.append("max_level_suggestion")
    if agreed_max_players is None:
        missing.append("max_players")
    if not_an_instance:
        missing.append("instance")
    elif not encounters:
        missing.append("encounters")

    gaps: list[str] = []
    if map_row is None:
        gaps.append("map_row_missing")
    if not_an_instance:
        gaps.append("not_an_instance")
    if zone_id is None:
        gaps.append("zone_not_recorded")
    if any(e["boss_npc"] is not None for e in encounters):
        gaps.append("derived_name_match")
    if any(e["boss_npc"] is None for e in encounters):
        gaps.append("boss_npc_not_matched")
    if gfa_ambiguous:
        gaps.append("group_finder_ambiguous")
    elif not gfa_activities and not not_an_instance:
        gaps.append("group_finder_not_recorded")

    rec = _base("dungeon", map_id, m)
    rec.update({
        "world": block,
        "layers": {**LAYER_STATUS, "world": "available"},
        "availability": "partial" if missing else "available",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    return rec


# --- Item-set records (Wave 2 pages §5 #2) ---
#
# Client-primary: the set row and its ItemID_* slots live in the client
# export. Member names are a derived union — client ItemSparse.Display_lang
# first, then the optional world layer's items.name — and a slot with no
# name in either layer stays explicitly unnamed (name None), never guessed.
# Set bonuses live in the client ItemSetSpell table: one row per
# (set, threshold, spell). Only the threshold and the bonus spell's
# SpellName name are derivable from the export — no bonus description
# text exists there, so none is synthesised.

ITEM_SET_FIELDS = ("name", "members", "bonuses", "required_skill", "required_skill_rank", "icon_id")
ITEM_SET_CORE_FIELDS = ("name", "members")
ITEM_SET_ICON_SOURCE = "derived: client:ItemSet.ItemID_* → client:Item.IconFileDataID"
MEMBER_NAME_MISSING_REASON = (
    "Member names not available in this export for one or more items in this set."
)
MEMBERS_NOT_RECORDED_REASON = "This set lists no member items in the client ItemSet table."
ITEM_SET_NAME_MISSING_REASON = "This set has no name in the client ItemSet table."
REQUIRED_SKILL_MISSING_REASON = "No required skill is recorded for this set in the client ItemSet table."
REQUIRED_SKILL_RANK_MISSING_REASON = (
    "No required skill rank is recorded for this set in the client ItemSet table."
)
ITEM_SET_MEMBERS_SOURCE = (
    "derived: client:ItemSet.ItemID_* slots with member names from "
    "client:ItemSparse.Display_lang or world:items.name"
)
BONUSES_NOT_RECORDED_REASON = "No set-bonus spells are recorded for this set in the client ItemSetSpell table."
BONUS_SPELL_NAME_MISSING_REASON = (
    "Bonus spell names not available in this export for one or more bonus spells in this set."
)
ITEM_SET_BONUSES_SOURCE = (
    "derived: client:ItemSetSpell rows (threshold, SpellID) with spell names from "
    "client:SpellName.Name_lang"
)


def item_set(client_conn: sqlite3.Connection,
             wconn: sqlite3.Connection | None = None,
             set_id: int = 0) -> dict[str, Any]:
    """One item-set record merging client slots with optional world names.

    ``wconn`` is optional: without a world layer, member names come from
    client ItemSparse only and world-only names are honestly missing.
    Returns a 404-shaped ``not_available`` record (gaps
    ``item_set_not_found``) when the ID is in no ItemSet row.
    """
    # Tolerate the (conn, set_id) positional shape used by other callers.
    if isinstance(wconn, int) and not isinstance(wconn, bool):
        set_id, wconn = wconn, None
    m = meta(client_conn)
    client_version = m.get("build_version")

    block: dict[str, Any] | None = None
    target_build = None
    world_ok = False
    if wconn is not None:
        try:
            wmeta = world_meta(wconn)
            block = world_block(wmeta, client_version)
            target_build = wmeta.get("target_build")
            world_ok = True
        except sqlite3.Error:
            block, target_build, world_ok = None, None, False

    def not_found() -> dict[str, Any]:
        rec = _base("item_set", set_id, m)
        rec.update({
            "layers": {**LAYER_STATUS, "world": "available" if world_ok else "not_available"},
            "availability": "not_available",
            "fields": {},
            "missing": ["record"],
            "provenance": {},
            "gaps": ["item_set_not_found"],
        })
        if block is not None:
            rec["world"] = block
        return rec

    has_table = client_conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'ItemSet'"
    ).fetchone() is not None
    if not has_table:
        return not_found()
    row = client_conn.execute("SELECT * FROM ItemSet WHERE ID = ?", (set_id,)).fetchone()
    if row is None:
        return not_found()

    cols = {row_key[1] for row_key in client_conn.execute("PRAGMA table_info(ItemSet)")}
    slot_cols = sorted(
        (c for c in cols if c.startswith("ItemID_") and c[len("ItemID_"):].isdigit()),
        key=lambda c: int(c[len("ItemID_"):]),
    )
    has_sparse = client_conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'ItemSparse'"
    ).fetchone() is not None

    members: list[dict[str, Any]] = []
    for col in slot_cols:
        raw = row[col] if col in row.keys() else None
        if raw is None or raw == 0:
            continue
        member_id = int(raw)
        name: Any = None
        name_source: str | None = None
        if has_sparse:
            srow = client_conn.execute(
                "SELECT Display_lang FROM ItemSparse WHERE ID = ?", (member_id,)
            ).fetchone()
            if srow is not None and srow["Display_lang"]:
                name, name_source = srow["Display_lang"], "client:ItemSparse.Display_lang"
        if name is None and world_ok and wconn is not None:
            try:
                wrow = wconn.execute(
                    "SELECT name FROM items WHERE id = ?", (member_id,)
                ).fetchone()
            except sqlite3.Error:
                wrow = None
            if wrow is not None and wrow["name"]:
                name, name_source = wrow["name"], "world:items.name"
        members.append({"id": member_id, "name": name, "name_source": name_source})

    # Set bonuses: ItemSetSpell rows for this set, grouped by threshold,
    # spell names resolved from client SpellName only (never guessed).
    bonuses: list[dict[str, Any]] = []
    has_bonus_table = client_conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'ItemSetSpell'"
    ).fetchone() is not None
    has_spell_name = client_conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'SpellName'"
    ).fetchone() is not None
    if has_bonus_table:
        bonus_by_threshold: dict[int, list[dict[str, Any]]] = {}
        try:
            bonus_rows = client_conn.execute(
                "SELECT Threshold, SpellID FROM ItemSetSpell WHERE ItemSetID = ? "
                "ORDER BY Threshold, SpellID",
                (set_id,),
            ).fetchall()
        except sqlite3.Error:
            bonus_rows = []
        for brow in bonus_rows:
            threshold = brow["Threshold"]
            spell_id = brow["SpellID"]
            if threshold is None or spell_id is None:
                continue
            spell_name: Any = None
            spell_name_source: str | None = None
            if has_spell_name:
                nrow = client_conn.execute(
                    "SELECT Name_lang FROM SpellName WHERE ID = ?", (int(spell_id),)
                ).fetchone()
                if nrow is not None and nrow["Name_lang"]:
                    spell_name = nrow["Name_lang"]
                    spell_name_source = "client:SpellName.Name_lang"
            bonus_by_threshold.setdefault(int(threshold), []).append(
                {"id": int(spell_id), "name": spell_name, "name_source": spell_name_source}
            )
        bonuses = [
            {"threshold": t, "spells": bonus_by_threshold[t]}
            for t in sorted(bonus_by_threshold)
        ]

    set_name = row["Name_lang"] if "Name_lang" in cols else None
    required_skill = row["RequiredSkill"] if "RequiredSkill" in cols else None
    required_rank = row["RequiredSkillRank"] if "RequiredSkillRank" in cols else None

    # Derived icon (MEDIA-NA-DISPOSITION-BRIEF §3 D1-2): first member item in
    # ItemSet.ItemID_0..16 order with Item.IconFileDataID > 0. Never presented
    # as a client per-set icon; null when no member has an icon.
    icon_id: int | None = None
    has_item = client_conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'Item'"
    ).fetchone() is not None
    if has_item and members:
        for mb in members:
            try:
                irow = client_conn.execute(
                    "SELECT IconFileDataID FROM Item WHERE ID = ?",
                    (mb["id"],),
                ).fetchone()
            except sqlite3.Error:
                irow = None
            if irow is not None:
                raw_ic = irow["IconFileDataID"]
                if isinstance(raw_ic, int) and not isinstance(raw_ic, bool) and raw_ic > 0:
                    icon_id = raw_ic
                    break

    fields: dict[str, Any] = {
        "name": set_name,
        "members": members,
        "bonuses": bonuses,
        "required_skill": required_skill,
        "required_skill_rank": required_rank,
        "icon_id": icon_id,
    }

    def client_prov(source: str, value: Any, code: str, reason: str) -> dict[str, Any]:
        if value is None or value == "":
            return _wprov("client", source, client_version, "not_available", code, reason,
                          locale=m.get("locale"), exported_at=m.get("exported_at"))
        return _wprov("client", source, client_version, "available",
                      locale=m.get("locale"), exported_at=m.get("exported_at"))

    provenance: dict[str, Any] = {
        "name": client_prov("client:ItemSet.Name_lang", set_name,
                            "name_missing", ITEM_SET_NAME_MISSING_REASON),
        "required_skill": client_prov("client:ItemSet.RequiredSkill", required_skill,
                                      "required_skill_missing", REQUIRED_SKILL_MISSING_REASON),
        "required_skill_rank": client_prov(
            "client:ItemSet.RequiredSkillRank", required_rank,
            "required_skill_rank_missing", REQUIRED_SKILL_RANK_MISSING_REASON),
    }
    if members and all(mb["name"] is not None for mb in members):
        provenance["members"] = _wprov("derived", ITEM_SET_MEMBERS_SOURCE, None, "available")
    elif members:
        provenance["members"] = _wprov(
            "derived", ITEM_SET_MEMBERS_SOURCE, None, "not_available",
            "member_name_missing", MEMBER_NAME_MISSING_REASON)
    else:
        provenance["members"] = _wprov(
            "derived", ITEM_SET_MEMBERS_SOURCE, None, "not_available",
            "members_not_recorded", MEMBERS_NOT_RECORDED_REASON)
    _bonus_spells = [sp for b in bonuses for sp in b["spells"]]
    if bonuses and all(sp["name"] is not None for sp in _bonus_spells):
        provenance["bonuses"] = _wprov("derived", ITEM_SET_BONUSES_SOURCE, None, "available")
    elif bonuses:
        provenance["bonuses"] = _wprov(
            "derived", ITEM_SET_BONUSES_SOURCE, None, "not_available",
            "bonus_spell_name_missing", BONUS_SPELL_NAME_MISSING_REASON)
    else:
        provenance["bonuses"] = _wprov(
            "derived", ITEM_SET_BONUSES_SOURCE, None, "not_available",
            "bonuses_not_recorded", BONUSES_NOT_RECORDED_REASON)
    provenance["icon_id"] = _wprov(
        "derived",
        ITEM_SET_ICON_SOURCE,
        client_version,
        "available" if icon_id is not None else "not_available",
        locale=m.get("locale"),
        exported_at=m.get("exported_at"),
    )
    # Keep provenance in field order.
    provenance = {fname: provenance[fname] for fname in ITEM_SET_FIELDS}

    missing: list[str] = []
    if not set_name:
        missing.append("name")
    if not members or any(mb["name"] is None for mb in members):
        missing.append("members")
    if not bonuses or any(sp["name"] is None for b in bonuses for sp in b["spells"]):
        missing.append("bonuses")
    if required_skill is None:
        missing.append("required_skill")
    if required_rank is None:
        missing.append("required_skill_rank")

    gaps: list[str] = []
    for fname in ITEM_SET_FIELDS:
        code = provenance[fname].get("reason_code")
        if code and code not in gaps:
            gaps.append(code)

    rec = _base("item_set", set_id, m)
    rec.update({
        "layers": {**LAYER_STATUS,
                   "world": "available" if world_ok else "not_available"},
        "availability": "partial" if missing else "available",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    if block is not None:
        rec["world"] = block
    return rec

def _dungeon_page_rows(client_conn: sqlite3.Connection) -> list[dict[str, Any]]:
    """MapIDs that render as dungeon pages, with name/type/encounter count.

    Same scope as ``dungeon()``: Map rows with InstanceType 1/2 that have
    DungeonEncounter rows (test map 13 excluded), plus encounter-only
    MapIDs with no Map row (name/type honestly null). Returns [] when the
    client tables are absent.
    """
    tables = {r[0] for r in client_conn.execute(
        "SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('Map', 'DungeonEncounter')"
    )}
    if tables != {"Map", "DungeonEncounter"}:
        return []
    rows: list[dict[str, Any]] = []
    for r in client_conn.execute(
        """
        SELECT m.ID AS id, m.MapName_lang AS name, m.InstanceType AS itype,
               COUNT(e.ID) AS n_enc
        FROM Map m JOIN DungeonEncounter e ON e.MapID = m.ID
        WHERE m.InstanceType IN (1, 2) AND m.ID != ?
        GROUP BY m.ID, m.MapName_lang, m.InstanceType
        """,
        (TEST_DUNGEON_MAP_ID,),
    ):
        rows.append({
            "id": int(r["id"]), "name": r["name"],
            "instance_type": INSTANCE_TYPE_WORDS.get(r["itype"], "unknown"),
            "encounter_count": int(r["n_enc"]),
        })
    for r in client_conn.execute(
        """
        SELECT e.MapID AS id, COUNT(e.ID) AS n_enc
        FROM DungeonEncounter e LEFT JOIN Map m ON m.ID = e.MapID
        WHERE m.ID IS NULL
        GROUP BY e.MapID
        """
    ):
        rows.append({
            "id": int(r["id"]), "name": None, "instance_type": None,
            "encounter_count": int(r["n_enc"]),
        })
    rows.sort(key=lambda d: (d["name"] is None, (d["name"] or "").casefold(), d["id"]))
    return rows


def dungeon_index(client_conn: sqlite3.Connection) -> list[dict[str, Any]]:
    """Every dungeon page, for the /dungeons index."""
    return _dungeon_page_rows(client_conn)


def dungeons_for_zone(client_conn: sqlite3.Connection,
                      zone_id: int) -> list[dict[str, Any]]:
    """Dungeon pages whose client Map row records this zone (AreaTableID).

    The only proven Map→zone join; maps with AreaTableID 0 never appear.
    """
    keep = {d["id"] for d in _dungeon_page_rows(client_conn)}
    if not keep:
        return []
    marks = ", ".join("?" * len(keep))
    out = []
    for r in client_conn.execute(
        f"SELECT ID, MapName_lang, InstanceType FROM Map "
        f"WHERE AreaTableID = ? AND ID IN ({marks}) ORDER BY MapName_lang, ID",
        (int(zone_id), *sorted(keep)),
    ):
        out.append({
            "id": int(r["ID"]), "name": r["MapName_lang"],
            "instance_type": INSTANCE_TYPE_WORDS.get(r["InstanceType"], "unknown"),
        })
    return out


# Aliases for callers that prefer record-shaped names.
object_record = game_object
world_object = game_object


# --- Oracle synthesis records (ORACLE.md; one synthesised value per field) ---

_ORACLE_SRC_BUILD_KEY = {
    "client": "client",
    "world:questie": "questie",
    "world:polestar": "polestar",
    "world:eglink": "eglink",
    "blizzard_api": "api",
}

ORACLE_REASONS: dict[str, str] = {
    "oracle_row_missing": (
        "This ID is in the client export but has no row in the Oracle synthesis; "
        "no single-layer values are substituted at display time."
    ),
    "title_not_recorded": "No layer supplies a title for this quest in the Oracle synthesis.",
    "level_not_recorded": "No layer supplies a level for this quest in the Oracle synthesis.",
    "zone_not_recorded": "No layer supplies a zone for this record in the Oracle synthesis.",
    "zone_id_missing": "No layer supplies a zone ID for this record in the Oracle synthesis.",
    "zone_name_not_resolved": "Zone names are not resolved in this release; the zone is shown as its raw ID.",
    "side_not_recorded": "No layer supplies a side for this quest in the Oracle synthesis.",
    "min_level_not_recorded": "No layer supplies a minimum level for this quest in the Oracle synthesis.",
    "races_not_recorded": "No layer supplies a races mask for this quest in the Oracle synthesis.",
    "classes_not_recorded": "No layer supplies a classes mask for this quest in the Oracle synthesis.",
    "type_not_recorded": "No layer supplies a type for this record in the Oracle synthesis.",
    "description_not_recorded": "No layer supplies description text for this quest in the Oracle synthesis.",
    "objective_text_missing": (
        "No layer supplies objective text for this quest in the Oracle synthesis "
        "(the QuestieDB-null quests stay null unless EG Link supplied the text)."
    ),
    "giver_not_recorded": "No layer records a quest giver for this quest in the Oracle synthesis.",
    "finisher_not_recorded": "No layer records a quest finisher for this quest in the Oracle synthesis.",
    "prereq_not_recorded": "No layer records prerequisites for this quest in the Oracle synthesis.",
    "typed_objectives_not_recorded": "No layer supplies typed objectives for this quest in the Oracle synthesis.",
    "rewards_not_recorded": "No layer records reward items for this quest in the Oracle synthesis.",
    "reputation_not_recorded": "No layer records a reputation reward for this quest in the Oracle synthesis.",
    "money_not_recorded": "No layer records a money reward for this quest in the Oracle synthesis.",
    "name_not_recorded": "No layer supplies a name for this record in the Oracle synthesis.",
    "subname_not_recorded": "No layer supplies a subname for this NPC in the Oracle synthesis.",
    "spawns_missing": "No layer records spawn points for this record in the Oracle synthesis.",
    "quest_links_not_recorded": "No layer records linked quests for this object in the Oracle synthesis.",
    "xp_not_in_oracle": (
        "XP is not synthesised in Oracle rules v1: no layer supplies a "
        "client-export XP value, so none is shown rather than a derived estimate."
    ),
    "client_row_missing_creature": "Not present in this client export's Creature table.",
    "client_row_missing_gameobjects": "Not present in this client export's GameObjects table.",
    "not_in_client_questv2": (
        "This quest is in the Oracle synthesis but not in this client "
        "export's QuestV2 table."
    ),
    "placeholder_text": (
        "The recorded text is source-layer placeholder dump text, "
        "not real quest text; it is treated as missing rather than shown "
        "as an objective or completion text."
    ),
    "rare_status_unavailable": (
        "Rare status unavailable — annotation layer not built for this build; "
        "no rare claim is made."
    ),
    "rare_build_drift": (
        "Rare status unavailable — annotation source build/commit mismatch; "
        "the stale annotation is not shown."
    ),
}

# Deterministic placeholder guard (ORACLE.md principle 5, presentation
# guard): dump/test text such as EG Link's "temp text 02 - log" is a
# gap, never real quest text.
_PLACEHOLDER_TEXT_RE = re.compile(r"^\s*temp text\b", re.IGNORECASE)


def _is_placeholder_text(value: Any) -> bool:
    return isinstance(value, str) and bool(_PLACEHOLDER_TEXT_RE.match(value))


def _oracle_meta(oconn: sqlite3.Connection) -> dict[str, Any]:
    """Rules version / generated_at / per-layer builds from oracle_meta."""
    meta = {r["key"]: r["value"] for r in oconn.execute("SELECT key, value FROM oracle_meta")}
    builds: dict[str, Any] = {}
    try:
        inputs = json.loads(meta.get("inputs_json") or "{}")
    except (TypeError, ValueError):
        inputs = {}
    if isinstance(inputs, dict):
        for src, key in _ORACLE_SRC_BUILD_KEY.items():
            entry = inputs.get(key)
            if isinstance(entry, dict):
                builds[src] = entry.get("build")
    return {
        "rules_version": meta.get("rules_version"),
        "generated_at": meta.get("generated_at"),
        "builds": builds,
        # Rare annotation pin (Slice 1 oracle_meta keys; §6 Slice 3
        # surfaces the commit on the NPC record badge/row).
        "rare_source": meta.get("rare_source"),
        "rare_source_commit": meta.get("rare_source_commit") or None,
        "rare_target_build": meta.get("rare_target_build"),
    }


def _oj(raw: Any) -> tuple[bool, Any]:
    """(present, value) for an oracle JSON-TEXT column; NULL is missing."""
    if raw is None:
        return False, None
    try:
        return True, json.loads(raw)
    except (TypeError, ValueError):
        return False, None


def _oracle_value(raw: Any) -> Any:
    """Ledger value: JSON-decode when stored as JSON, else the raw value."""
    if raw is None or not isinstance(raw, str):
        return raw
    try:
        return json.loads(raw)
    except ValueError:
        return raw


def _oracle_conflicts(oconn: sqlite3.Connection, kind: str, ident: int) -> list[dict[str, Any]]:
    """Conflicts-ledger rows for one record, oldest layer last per field."""
    out: list[dict[str, Any]] = []
    for r in oconn.execute(
        "SELECT field, chosen_layer, chosen_value, chosen_build, "
        "other_layer, other_value, other_build FROM oracle_conflicts "
        "WHERE kind = ? AND entity_id = ? ORDER BY field, other_layer",
        (kind, ident),
    ):
        out.append({
            "field": r["field"],
            "chosen_layer": r["chosen_layer"],
            "chosen_value": _oracle_value(r["chosen_value"]),
            "chosen_build": r["chosen_build"],
            "other_layer": r["other_layer"],
            "other_value": _oracle_value(r["other_value"]),
            "other_build": r["other_build"],
        })
    return out


def _oracle_blocks(ometa: dict[str, Any], present_raw: Any,
                   client_version: str | None) -> tuple[dict[str, Any], dict[str, Any], list[str]]:
    """(world-shaped pin block, oracle block, present_in layers)."""
    present_flag, present = _oj(present_raw)
    present_in: list[str] = present if present_flag and isinstance(present, list) else []
    rules = ometa.get("rules_version")
    generated = ometa.get("generated_at")
    # RED-10-4: the world-shaped block must carry the real world-layer
    # build pinned in oracle_meta (QuestieDB 1.60.1.69893 in the live
    # pins), never the client version — otherwise the page prints a
    # "build pin gap" between a build and itself.
    builds = ometa.get("builds") or {}
    world_build = next(
        (builds[p] for p in present_in
         if p.startswith("world:") and builds.get(p)),
        builds.get("world:questie"),
    )
    block = {
        "source": "oracle",
        "source_commit": None,
        "target_build": world_build,
        "retrieved_at": generated,
        "pin_mismatch": False,
        "pin_note": (
            f"Oracle synthesis (rules v{rules or 'unknown'}, generated "
            f"{generated or 'unknown'}): one synthesised value per field; "
            "losing layers appear only as conflicts-ledger lines in "
            "'Where this came from'."
        ),
    }
    oracle = {
        "rules_version": rules,
        "generated_at": generated,
        "present_in": present_in,
    }
    return block, oracle, present_in


def _oracle_prov(ometa: dict[str, Any], m: dict[str, str], source: str,
                 src: str | None, present: bool, code: str) -> dict[str, Any]:
    """Provenance for one oracle field; the layer is the field's *_src."""
    # A full client source string ("client:QuestSort.SortName_lang")
    # still reports layer "client" (YELLOW-10-4).
    base = "client" if src == "client" or (src or "").startswith("client:") else src
    layer = base or "oracle"
    build = (ometa.get("builds") or {}).get(base) if base else None
    if present:
        return _wprov(
            layer, source, build, "available",
            locale=m.get("locale") if base == "client" else None,
            exported_at=m.get("exported_at") if base == "client" else None,
        )
    return _wprov(
        layer, source, build, "not_available", code, ORACLE_REASONS[code],
    )


def _oracle_named(oconn: sqlite3.Connection, table: str, ids: list[int]) -> list[dict[str, Any]]:
    """[{id, name}] from an oracle table, sorted by id; missing name -> None."""
    out: list[dict[str, Any]] = []
    for ident in sorted(set(ids)):
        row = oconn.execute(f"SELECT name FROM {table} WHERE id = ?", (ident,)).fetchone()
        out.append({"id": ident, "name": row["name"] if row is not None else None})
    return out


def _oracle_group(oconn: sqlite3.Connection, raw: Any) -> dict[str, Any]:
    """Oracle [{id, kind}] giver/finisher list -> {npcs, objects, items}."""
    _, entries = _oj(raw)
    grouped = {"npcs": [], "objects": [], "items": []}
    by_kind = {
        "npc": ("npcs", "npcs"),
        "object": ("objects", "objects"),
        "item": ("items", "items"),
    }
    ids_by_group: dict[str, list[int]] = {"npcs": [], "objects": [], "items": []}
    tables: dict[str, str] = {}
    if isinstance(entries, list):
        for e in entries:
            if not isinstance(e, dict) or not isinstance(e.get("id"), int):
                continue
            kind = e.get("kind")
            if kind not in by_kind:
                continue
            group, table = by_kind[kind]
            ids_by_group[group].append(int(e["id"]))
            tables[group] = table
    for group, ids in ids_by_group.items():
        grouped[group] = _oracle_named(oconn, tables.get(group, group), ids) if ids else []
    return grouped


def _oracle_races(raw: Any) -> int | None:
    """Races mask stored as decimal TEXT (64-bit masks overflow INTEGER)."""
    if raw is None:
        return None
    try:
        return int(raw)
    except (TypeError, ValueError):
        return None


def _in_client_questv2(client_conn: sqlite3.Connection, quest_id: int) -> bool:
    has = client_conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'QuestV2'"
    ).fetchone() is not None
    return bool(
        has
        and client_conn.execute(
            "SELECT 1 FROM QuestV2 WHERE ID = ?", (quest_id,)).fetchone()
    )


def oracle_quest(client_conn: sqlite3.Connection, oconn: sqlite3.Connection,
                 quest_id: int) -> dict[str, Any]:
    """One quest record from the Oracle synthesis (one value per field).

    Same envelope as :func:`quest`; provenance layer is the winning
    field's ``*_src`` and losing layers surface only in
    ``oracle_conflicts``. Raises sqlite3.Error on an unreadable oracle
    DB; the caller maps that to 503.
    """
    m = meta(client_conn)
    client_version = m.get("build_version")
    ometa = _oracle_meta(oconn)
    in_client = _in_client_questv2(client_conn, quest_id)
    row = oconn.execute("SELECT * FROM quests WHERE id = ?", (quest_id,)).fetchone()
    conflicts = _oracle_conflicts(oconn, "quest", quest_id)

    def prov(field: str, col: str, src: Any, present: bool, code: str) -> dict[str, Any]:
        return _oracle_prov(ometa, m, f"oracle:quests.{col}", src, present, code)

    if row is None and not in_client:
        block, oracle, _ = _oracle_blocks(ometa, None, client_version)
        rec = _base("quest", quest_id, m)
        rec.update({
            "world": block,
            "oracle": oracle,
            "oracle_conflicts": conflicts,
            "layers": {**LAYER_STATUS, "client": "available", "world": "available",
                       "oracle": "available"},
            "availability": "not_available",
            "fields": {},
            "missing": ["record"],
            "provenance": {},
            "gaps": ["quest_not_found"],
        })
        return rec

    fields: dict[str, Any] = {}
    provenance: dict[str, Any] = {}

    if row is None:
        # In the client export but absent from the Oracle synthesis: honest
        # nulls, never a display-time single-layer fallback.
        fields = {
            "title": None, "level": None, "zone_id": None, "zone_kind": None,
            "zone_name": None, "zone_name_source": None,
            "side": None, "min_level": None, "races": None, "classes": None,
            "type": None, "description": None, "objective_text": None,
            "givers": {"npcs": [], "objects": [], "items": []},
            "finishers": {"npcs": [], "objects": [], "items": []},
            "prereq": None, "typed_objectives": None, "rewards": None,
            "reputation_rewards": None, "money": None, "xp": None,
            "in_client_questv2": True,
        }
        code = "oracle_row_missing"
        for fname, col in (
            ("title", "title"), ("level", "level"), ("zone_id", "zone"),
            ("zone_name", "zone_name"), ("zone_name_source", "zone_name"),
            ("side", "side"), ("min_level", "min_level"), ("races", "races"),
            ("classes", "classes"), ("type", "type"),
            ("description", "description"), ("objective_text", "objective_text"),
            ("givers", "givers"), ("finishers", "finishers"),
            ("prereq", "prereq"), ("typed_objectives", "typed_objectives"),
            ("rewards", "item_rewards"),
            ("reputation_rewards", "reputation_rewards"), ("money", "money"),
            ("xp", "xp"),
        ):
            provenance[fname] = prov(fname, col, None, False, code)
        provenance["zone_kind"] = _wprov(
            "derived", "derived: sign of oracle:quests.zone", None,
            "not_available", code, ORACLE_REASONS[code])
        provenance["in_client_questv2"] = _wprov(
            "client", "client:QuestV2.ID", client_version, "available",
            locale=m.get("locale"), exported_at=m.get("exported_at"))
        block, oracle, _ = _oracle_blocks(ometa, None, client_version)
        rec = _base("quest", quest_id, m)
        rec.update({
            "world": block,
            "oracle": oracle,
            "oracle_conflicts": conflicts,
            "layers": {**LAYER_STATUS, "client": "available",
                       "world": "not_available", "oracle": "available"},
            "availability": "partial",
            "fields": fields,
            "missing": list(QUEST_CORE_FIELDS),
            "provenance": provenance,
            "gaps": [code],
        })
        return rec

    block, oracle, present_in = _oracle_blocks(ometa, row["present_in"], client_version)

    def scalar(fname: str, col: str, code: str) -> None:
        fields[fname] = row[col]
        provenance[fname] = prov(fname, col, row[f"{col}_src"],
                                 row[col] is not None, code)

    scalar("title", "title", "title_not_recorded")
    scalar("level", "level", "level_not_recorded")
    fields["zone_id"] = row["zone"]
    provenance["zone_id"] = prov("zone_id", "zone", row["zone_src"],
                                  row["zone"] is not None, "zone_not_recorded")
    fields["zone_kind"] = _zone_kind(row["zone"])
    provenance["zone_kind"] = (
        _wprov("derived", "derived: sign of oracle:quests.zone", None, "available")
        if row["zone"] is not None else
        _wprov("derived", "derived: sign of oracle:quests.zone", None,
               "not_available", "zone_not_recorded", ORACLE_REASONS["zone_not_recorded"])
    )
    fields["zone_name"] = row["zone_name"]
    # YELLOW-10-4: legacy oracle rows store zone_name_src="client" for
    # both tables. The resolver rule is sign-based (positive -> AreaTable,
    # negative -> QuestSort), so derive the real source string from the
    # zone sign; rows that already carry a full source string keep it.
    _zn_src_raw = row["zone_name_src"]
    if row["zone_name"] is None:
        fields["zone_name_source"] = None
    elif _zn_src_raw in ("client:QuestSort.SortName_lang",
                         "client:AreaTable.AreaName_lang"):
        fields["zone_name_source"] = _zn_src_raw
    elif _zn_src_raw == "client":
        fields["zone_name_source"] = (
            "client:QuestSort.SortName_lang" if (row["zone"] or 0) < 0
            else "client:AreaTable.AreaName_lang"
        )
    else:
        fields["zone_name_source"] = _zn_src_raw
    zone_name_prov = prov("zone_name", "zone_name", row["zone_name_src"],
                          row["zone_name"] is not None, "zone_name_not_resolved")
    provenance["zone_name"] = zone_name_prov
    provenance["zone_name_source"] = zone_name_prov
    scalar("side", "side", "side_not_recorded")
    scalar("min_level", "min_level", "min_level_not_recorded")
    fields["races"] = _oracle_races(row["races"])
    provenance["races"] = prov("races", "races", row["races_src"],
                                fields["races"] is not None, "races_not_recorded")
    scalar("classes", "classes", "classes_not_recorded")
    scalar("type", "type", "type_not_recorded")
    # RED-10-3 placeholder guard: source dump text ("temp text …") is a
    # gap, rendered as honest missing with a reason (ORACLE.md p.5).
    for _fname, _code in (("description", "description_not_recorded"),
                          ("objective_text", "objective_text_missing")):
        if _is_placeholder_text(row[_fname]):
            fields[_fname] = None
            provenance[_fname] = prov(_fname, _fname, row[f"{_fname}_src"],
                                      False, "placeholder_text")
        else:
            scalar(_fname, _fname, _code)
    scalar("money", "money", "money_not_recorded")

    for fname, col, code in (
        ("givers", "givers", "giver_not_recorded"),
        ("finishers", "finishers", "finisher_not_recorded"),
    ):
        fields[fname] = _oracle_group(oconn, row[col])
        group_empty = not any(fields[fname][k] for k in ("npcs", "objects", "items"))
        provenance[fname] = prov(fname, col, row[f"{col}_src"],
                                  not group_empty, code)

    def json_field(fname: str, col: str, code: str) -> None:
        present_flag, value = _oj(row[col])
        fields[fname] = value if present_flag else None
        provenance[fname] = prov(fname, col, row[f"{col}_src"], present_flag, code)

    json_field("prereq", "prereq", "prereq_not_recorded")
    json_field("typed_objectives", "typed_objectives", "typed_objectives_not_recorded")
    json_field("reputation_rewards", "reputation_rewards", "reputation_not_recorded")

    # RED-10-1: resolve referenced names for the reading path from the
    # oracle tables (items/objects/npcs/quests) and the client Faction
    # table, exactly as the world path does. Raw ids/targets stay in
    # the API/drawer; the page renders the names.
    if isinstance(fields.get("typed_objectives"), list):
        _kind_tables = {"item": "items", "object": "objects", "npc": "npcs"}
        for _e in fields["typed_objectives"]:
            if isinstance(_e, dict) and isinstance(_e.get("target"), int) \
                    and _e.get("kind") in _kind_tables:
                _e["name"] = _oracle_named(
                    oconn, _kind_tables[_e["kind"]], [_e["target"]])[0]["name"]
    if isinstance(fields.get("prereq"), list):
        for _e in fields["prereq"]:
            if isinstance(_e, dict) and isinstance(_e.get("quest"), int):
                _t = oconn.execute(
                    "SELECT title FROM quests WHERE id = ?", (_e["quest"],)
                ).fetchone()
                _e["title"] = _t["title"] if _t is not None else None
    _named_reps: list[dict[str, Any]] = []
    for _e in fields.get("reputation_rewards") or []:
        if isinstance(_e, dict) and isinstance(_e.get("faction"), int) \
                and not isinstance(_e.get("faction"), bool):
            _fid, _amt = _e["faction"], _e.get("amount")
        elif isinstance(_e, (list, tuple)) and len(_e) == 2 \
                and isinstance(_e[0], int) and not isinstance(_e[0], bool):
            _fid, _amt = _e[0], _e[1]
        else:
            continue
        _named_reps.append({
            "faction_id": _fid,
            "faction_name": _faction_name(client_conn, _fid),
            "amount": _amt,
        })
    fields["reputation_reward_named"] = _named_reps or None
    # R3: the derived names come from the client Faction table, so the
    # row carries the real client build/locale pins, never blanks.
    provenance["reputation_reward_named"] = (
        _wprov("derived",
               "derived: client Faction.Name_lang names for "
               "oracle:quests.reputation_rewards faction ids",
               client_version, "available", locale=m.get("locale"))
        if _named_reps else
        _wprov("derived",
               "derived: client Faction.Name_lang names for "
               "oracle:quests.reputation_rewards faction ids",
               client_version, "not_available", "reputation_not_recorded",
               ORACLE_REASONS["reputation_not_recorded"], locale=m.get("locale"))
    )

    rewards_present, reward_entries = _oj(row["item_rewards"])
    if rewards_present and isinstance(reward_entries, list):
        fields["rewards"] = [
            {
                "id": int(e["id"]),
                "name": _oracle_named(oconn, "items", [int(e["id"])])[0]["name"],
                "kind": e.get("kind"),
                "count": e.get("count"),
            }
            for e in reward_entries
            if isinstance(e, dict) and isinstance(e.get("id"), int)
        ]
    else:
        fields["rewards"] = None
    provenance["rewards"] = prov("rewards", "item_rewards", row["item_rewards_src"],
                                  rewards_present, "rewards_not_recorded")

    fields["xp"] = None
    provenance["xp"] = _wprov(
        "oracle", "oracle:quests.xp", None, "not_available",
        "xp_not_in_oracle", ORACLE_REASONS["xp_not_in_oracle"])

    fields["in_client_questv2"] = in_client
    provenance["in_client_questv2"] = _wprov(
        "client", "client:QuestV2.ID", client_version, "available",
        locale=m.get("locale"), exported_at=m.get("exported_at"))

    missing: list[str] = []
    if fields["title"] is None:
        missing.append("title")
    if fields["level"] is None:
        missing.append("level")
    if fields["zone_id"] is None:
        missing.append("zone_id")
    if fields["objective_text"] is None:
        missing.append("objective_text")
    if not any(fields["givers"][k] for k in ("npcs", "objects", "items")):
        missing.append("givers")
    if not any(fields["finishers"][k] for k in ("npcs", "objects", "items")):
        missing.append("finishers")

    gaps: list[str] = []
    for p in provenance.values():
        code = p.get("reason_code")
        if code and code != "xp_not_in_oracle" and code not in gaps:
            gaps.append(code)
    if (fields["zone_id"] is not None and fields["zone_name"] is None
            and "zone_name_not_resolved" not in gaps):
        gaps.append("zone_name_not_resolved")
    if not in_client and "not_in_client_questv2" not in gaps:
        gaps.append("not_in_client_questv2")

    world_available = any(p.startswith("world:") for p in present_in)
    rec = _base("quest", quest_id, m)
    rec.update({
        "world": block,
        "oracle": oracle,
        "oracle_conflicts": conflicts,
        "layers": {**LAYER_STATUS, "client": "available",
                   "world": "available" if world_available else "not_available",
                   "oracle": "available"},
        "availability": "partial" if missing else "available",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    return rec


def _oracle_spawns_summary(raw: Any,
                           client_conn: sqlite3.Connection | None = None) -> dict[str, Any] | None:
    """{point_count, zones, zone_names} from oracle spawn points.

    ``zone_names`` maps each spawn map/zone ID (as a string) to its
    client AreaTable/QuestSort name, or None when unresolved — the
    reading path must never print a bare ``in zone <id>`` (RED-10-1).
    """
    present_flag, points = _oj(raw)
    if not present_flag or not isinstance(points, list):
        return None
    zones = sorted({
        int(p["map"]) for p in points
        if isinstance(p, dict) and isinstance(p.get("map"), int)
    })
    zone_names = {
        str(z): (_resolve_zone_name(client_conn, z)[0] if client_conn is not None else None)
        for z in zones
    }
    return {"point_count": len(points), "zones": zones, "zone_names": zone_names}


def _oracle_npc_object(client_conn: sqlite3.Connection, oconn: sqlite3.Connection,
                       kind: str, ident: int) -> dict[str, Any]:
    """Shared oracle NPC/object builder; see ``oracle_quest`` for the contract."""
    is_npc = kind == "npc"
    table = "npcs" if is_npc else "objects"
    client_table = "Creature" if is_npc else "GameObjects"
    client_missing_key = (
        "client_row_missing_creature" if is_npc else "client_row_missing_gameobjects"
    )
    core_fields = NPC_CORE_FIELDS if is_npc else OBJECT_CORE_FIELDS

    m = meta(client_conn)
    client_version = m.get("build_version")
    ometa = _oracle_meta(oconn)
    conflicts = _oracle_conflicts(oconn, kind, ident)
    client_present, client_name = _client_named(client_conn, client_table, ident)
    if client_name is None:
        client_present = False
    client_source = f"client:{client_table}.Name_lang"
    row = oconn.execute(f"SELECT * FROM {table} WHERE id = ?", (ident,)).fetchone()

    def prov(col: str, src: Any, present: bool, code: str) -> dict[str, Any]:
        return _oracle_prov(ometa, m, f"oracle:{table}.{col}", src, present, code)

    def client_ok() -> dict[str, Any]:
        return _wprov("client", client_source, client_version, "available",
                      locale=m.get("locale"), exported_at=m.get("exported_at"))

    def finish(fields: dict[str, Any], provenance: dict[str, Any],
               missing: list[str], gaps: list[str], block_present: Any,
               world_available: bool) -> dict[str, Any]:
        block, oracle, _ = _oracle_blocks(ometa, block_present, client_version)
        rec = _base(kind, ident, m)
        rec.update({
            "world": block,
            "oracle": oracle,
            "oracle_conflicts": conflicts,
            "layers": {**LAYER_STATUS, "client": "available",
                       "world": "available" if world_available else "not_available",
                       "oracle": "available"},
            "availability": "partial" if missing else "available",
            "fields": fields,
            "missing": missing,
            "provenance": provenance,
            "gaps": gaps,
        })
        return rec

    if row is None and not client_present:
        block, oracle, _ = _oracle_blocks(ometa, None, client_version)
        rec = _base(kind, ident, m)
        rec.update({
            "world": block,
            "oracle": oracle,
            "oracle_conflicts": conflicts,
            "layers": {**LAYER_STATUS, "client": "available",
                       "world": "available", "oracle": "available"},
            "availability": "not_available",
            "fields": {},
            "missing": ["record"],
            "provenance": {},
            "gaps": [f"{kind}_not_found"],
        })
        return rec

    fields: dict[str, Any] = {}
    provenance: dict[str, Any] = {}
    code_missing = "oracle_row_missing"

    if row is None:
        # Client-only: name from the client, oracle fields honestly missing.
        fields["name"] = client_name
        fields["client_name"] = client_name
        fields["name_conflict"] = False
        if is_npc:
            fields["level"] = None
            fields["level_min"] = None
            fields["level_max"] = None
            fields["subname"] = None
        else:
            fields["type"] = None
        fields["zone_id"] = None
        fields["zone_kind"] = None
        fields["zone_name"] = None
        fields["zone_name_source"] = None
        fields["spawns"] = None
        if is_npc:
            fields["gives_quests"] = []
            fields["finishes_quests"] = []
        else:
            fields["linked_quests"] = []
        provenance["name"] = client_ok()
        provenance["client_name"] = client_ok()
        provenance["name_conflict"] = _wprov(
            "derived", f"derived: oracle:{table}.name vs {client_source}", None,
            "available")
        na_cols = [("zone_id", "zone"), ("spawns", "spawns")]
        if is_npc:
            na_cols += [("level", "level"), ("level_min", "level"),
                        ("level_max", "level"), ("subname", "subname")]
        else:
            na_cols.append(("type", "type"))
        for fname, col in na_cols:
            provenance[fname] = prov(col, None, False, code_missing)
        provenance["zone_kind"] = _wprov(
            "derived", f"derived: sign of oracle:{table}.zone", None,
            "not_available", code_missing, ORACLE_REASONS[code_missing])
        zn_prov = _oracle_prov(ometa, m, "client:AreaTable.AreaName_lang", None,
                               False, code_missing)
        provenance["zone_name"] = zn_prov
        provenance["zone_name_source"] = zn_prov
        list_cols = ("gives_quests", "finishes_quests") if is_npc else ("linked_quests",)
        for fname in list_cols:
            provenance[fname] = _wprov(
                "derived", f"derived: oracle:quests (kind={'npc' if is_npc else 'object'})",
                None, "not_available", code_missing, ORACLE_REASONS[code_missing])
        if is_npc:
            _rf, _rp = _rare_view(None, None, None, None, client_version)
            fields.update(_rf)
            provenance["rare_status"] = _rp
        missing = [f for f in core_fields if fields[f] is None]
        return finish(fields, provenance, missing, [code_missing], None, False)

    _, oracle, present_in = _oracle_blocks(ometa, row["present_in"], client_version)

    # Name: the oracle value wins; the client name is kept beside it.
    fields["name"] = row["name"]
    provenance["name"] = prov("name", row["name_src"], row["name"] is not None,
                              "name_not_recorded")
    fields["client_name"] = client_name if client_present else None
    provenance["client_name"] = (
        client_ok() if client_present else
        _wprov("client", client_source, client_version, "not_available",
               "client_row_missing", ORACLE_REASONS[client_missing_key])
    )
    fields["name_conflict"] = bool(
        row["name"] is not None and client_present and client_name is not None
        and row["name"] != client_name
    )
    provenance["name_conflict"] = _wprov(
        "derived", f"derived: oracle:{table}.name vs {client_source}", None, "available")

    if is_npc:
        lo, hi = row["level_min"], row["level_max"]
        if lo is None and hi is None:
            level_str = None
        elif lo is None or hi is None or lo == hi:
            level_str = str(lo if lo is not None else hi)
        else:
            level_str = f"{lo}-{hi}"
        fields["level"] = level_str
        fields["level_min"] = lo
        fields["level_max"] = hi
        level_prov = prov("level", row["level_src"], level_str is not None,
                          "level_not_recorded")
        provenance["level"] = level_prov
        provenance["level_min"] = level_prov
        provenance["level_max"] = level_prov
        fields["subname"] = row["subname"]
        provenance["subname"] = prov("subname", row["subname_src"],
                                     row["subname"] is not None,
                                     "subname_not_recorded")
    else:
        fields["type"] = row["type"]
        provenance["type"] = prov("type", row["type_src"], row["type"] is not None,
                                  "type_not_recorded")

    fields["zone_id"] = row["zone"]
    provenance["zone_id"] = prov("zone", row["zone_src"], row["zone"] is not None,
                                 "zone_not_recorded")
    fields["zone_kind"] = _zone_kind(row["zone"])
    provenance["zone_kind"] = (
        _wprov("derived", f"derived: sign of oracle:{table}.zone", None, "available")
        if row["zone"] is not None else
        _wprov("derived", f"derived: sign of oracle:{table}.zone", None,
               "not_available", "zone_not_recorded", ORACLE_REASONS["zone_not_recorded"])
    )
    zn, zn_src, zn_prov = _zone_name_fields(client_conn, row["zone"], m, ORACLE_REASONS)
    fields["zone_name"] = zn
    fields["zone_name_source"] = zn_src
    provenance["zone_name"] = zn_prov
    provenance["zone_name_source"] = zn_prov

    fields["spawns"] = _oracle_spawns_summary(row["spawns"], client_conn)
    provenance["spawns"] = prov("spawns", row["spawn_src"],
                                fields["spawns"] is not None, "spawns_missing")

    if is_npc:
        # Rare annotation (§6): per-row status/src/build from the
        # Slice 1 oracle columns (absent on pre-Slice-1 oracle DBs ->
        # the honest ``unknown`` state); the commit pin comes from
        # oracle_meta (rare_source_commit), never invented per row.
        _cols = row.keys()
        _rf, _rp = _rare_view(
            row["rare_status"] if "rare_status" in _cols else None,
            row["rare_src"] if "rare_src" in _cols else None,
            row["rare_build"] if "rare_build" in _cols else None,
            ometa.get("rare_source_commit") or (
                row["rare_commit"] if "rare_commit" in _cols else None),
            client_version)
        fields.update(_rf)
        provenance["rare_status"] = _rp

    if is_npc:
        gives: list[dict[str, Any]] = []
        finishes: list[dict[str, Any]] = []
        for qrow in oconn.execute("SELECT id, title, givers, finishers FROM quests ORDER BY id"):
            qid = int(qrow["id"])
            for col, acc in (("givers", gives), ("finishers", finishes)):
                _, entries = _oj(qrow[col])
                if isinstance(entries, list) and any(
                    isinstance(e, dict) and e.get("kind") == "npc" and e.get("id") == ident
                    for e in entries
                ):
                    acc.append({"id": qid, "title": qrow["title"]})
        fields["gives_quests"] = gives
        fields["finishes_quests"] = finishes
        for fname in ("gives_quests", "finishes_quests"):
            provenance[fname] = _wprov(
                "derived",
                "derived: oracle:quests givers/finishers (kind=npc) + oracle:quests.title",
                None, "available")
    else:
        linked: list[dict[str, Any]] = []
        links_present, qids = _oj(row["quest_ids"])
        if not links_present or not isinstance(qids, list):
            fields["linked_quests"] = []
            provenance["linked_quests"] = prov(
                "quest_ids", row["quest_ids_src"], False, "quest_links_not_recorded")
        else:
            for qid in sorted({int(v) for v in qids if isinstance(v, int) and not isinstance(v, bool)}):
                qrow = oconn.execute(
                    "SELECT title, givers, finishers FROM quests WHERE id = ?", (qid,)
                ).fetchone()
                if qrow is None:
                    linked.append({"id": qid, "title": None, "role": "unclassified"})
                    continue
                roles = {}
                for col, role in (("givers", "starts"), ("finishers", "ends")):
                    _, entries = _oj(qrow[col])
                    roles[role] = isinstance(entries, list) and any(
                        isinstance(e, dict) and e.get("kind") == "object" and e.get("id") == ident
                        for e in entries
                    )
                if roles["starts"] and roles["ends"]:
                    role = "starts_and_ends"
                elif roles["starts"]:
                    role = "starts"
                elif roles["ends"]:
                    role = "ends"
                else:
                    role = "unclassified"
                linked.append({"id": qid, "title": qrow["title"], "role": role})
            fields["linked_quests"] = linked
            provenance["linked_quests"] = prov(
                "quest_ids", row["quest_ids_src"], True, "quest_links_not_recorded")

    missing = [f for f in core_fields if fields.get(f) is None]
    gaps: list[str] = []
    for p in provenance.values():
        code = p.get("reason_code")
        # Rare-status unavailability is a labelled field state (§8.7),
        # not a record gap — it must not make every NPC read broken.
        if code and code not in gaps and code not in (
                "rare_status_unavailable", "rare_build_drift"):
            gaps.append(code)
    if fields["zone_id"] is not None and fields.get("zone_name") is None \
            and "zone_name_not_resolved" not in gaps:
        gaps.append("zone_name_not_resolved")
    if fields["name_conflict"] and "name_conflict" not in gaps:
        gaps.append("name_conflict")
    world_available = any(p.startswith("world:") for p in present_in)
    return finish(fields, provenance, missing, gaps, row["present_in"], world_available)


def oracle_npc(client_conn: sqlite3.Connection, oconn: sqlite3.Connection,
               npc_id: int) -> dict[str, Any]:
    """One NPC record from the Oracle synthesis. See ``oracle_quest``."""
    return _oracle_npc_object(client_conn, oconn, "npc", npc_id)


def oracle_object(client_conn: sqlite3.Connection, oconn: sqlite3.Connection,
                  object_id: int) -> dict[str, Any]:
    """One object record from the Oracle synthesis. See ``oracle_quest``."""
    return _oracle_npc_object(client_conn, oconn, "object", object_id)

