"""Canonical read models for item/spell records.

Reads a private `forever-db` SQLite export in read-only mode. Every lookup is
single-record; missing data is reported explicitly rather than filled in.
"""

from __future__ import annotations

import json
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


# --- World-layer records (quests in v1; NPC/object records follow in part 2) ---
#
# The shared envelope builder below is kind-agnostic about provenance: every
# field carries its layer/source/build/status, world blocks are read from the
# world DB's import_meta (never hard-coded), and a NULL source value is
# reported as not_available with the exact reason codes from
# QUEST-SLICE-BRIEF.md §5. Reasons that name the QuestieDB commit/builds are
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
            na("derived", "derived: client Faction.Name_lang names for world:questie quests.reputation_reward faction ids", None, "reputation_reward_not_recorded")
            if fields["reputation_reward_named"] is None else
            ok("derived", "derived: client Faction.Name_lang names for world:questie quests.reputation_reward faction ids", client_version))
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


# Aliases for callers that prefer record-shaped names.
object_record = game_object
world_object = game_object
