"""Live coverage + gap dashboard data (``/coverage``, ``/api/v1/coverage``).

Every cell is measured from the deployment this process is serving at
request time: record counts from the serving layers, media facets from
data/config presence, and the manifest ``gaps`` registry counters with
their definitions stated. Nothing here is copied from a QA sweep report
(those age), and no record names or world-layer text values are ever
emitted — counts, booleans, and registry metadata only.

Cell vocabulary mirrors ``toolkit/scripts/live_gap_probe.py`` in lower
case: ``ok`` / ``missing`` / ``n-a``. Definitions are kind-level
deployment availability (route dispatched + serving layer returns rows),
not the probe's three-record markup sample; where the two differ
(``media_model``) the definition below says so.

Each cell also carries an additive ``disposition``
(MEDIA-NA-DISPOSITION-BRIEF §4.5, ruled D1 ADOPT): ``null`` for ok,
``data_absent`` for missing, ``held_pending_slice`` for n-a cells whose
data is held and a slice is planned (the slice id rides in ``slice``),
and ``by_design`` for n-a cells that are facet/kind scope statements.
``status`` keeps its ok/missing/n-a enum; ``n_a_held`` /
``n_a_by_design`` split the former n-a list beside ``missing``.
"""

from __future__ import annotations

import sqlite3
from html import escape

from . import gaps as gaps_mod

KINDS = (
    "item", "spell", "quest", "npc", "object", "zone", "dungeon",
    "item_set", "faction", "reputation",
)
SURFACES = (
    "nav", "search_api", "search_tab", "browse", "record", "record_api",
    "media_icon", "media_map", "media_model", "media_tooltip",
)
SURFACE_LABELS = {
    "nav": "Nav", "search_api": "Search API", "search_tab": "Search tab",
    "browse": "Browse page", "record": "Record page",
    "record_api": "Record API", "media_icon": "Media: icon",
    "media_map": "Media: map", "media_model": "Media: model",
    "media_tooltip": "Media: tooltip",
}
# kind -> (browse path, record path prefix, example record API path)
ROUTES = {
    "item": ("/items", "/items/", "/api/v1/items/<id>"),
    "spell": ("/spells", "/spells/", "/api/v1/spells/<id>"),
    "quest": ("/quests", "/quests/", "/api/v1/quests/<id>"),
    "npc": ("/npcs", "/npcs/", "/api/v1/npcs/<id>"),
    "object": ("/objects", "/objects/", "/api/v1/objects/<id>"),
    "zone": ("/zones", "/zones/", "/api/v1/zones/<id>"),
    "dungeon": ("/dungeons", "/dungeons/", "/api/v1/dungeons/<id>"),
    "item_set": ("/item-sets", "/item-sets/", "/api/v1/item-sets/<id>"),
    "faction": ("/reputation", "/factions/", "/api/v1/factions/<id>"),
    "reputation": ("/reputation", "/factions/", "/api/v1/reputation"),
}
NAV_DEPTH = {kind: 1 for kind in KINDS} | {"faction": 2}
# Media facets have a scope in this deployment (same scope the gap probe
# uses). Outside the scope a facet is n-a, never silently ok.
MEDIA_SCOPE = {
    "media_icon": {"item", "spell", "item_set"},
    "media_map": {"zone", "npc", "object"},
    "media_model": {"item", "npc"},
    "media_tooltip": {"item", "spell"},
}
DEFINITIONS = {
    "nav": "Browse path linked from the home navigation (depth 1), except "
           "faction records, which are reached in 2 clicks via /reputation.",
    "search_api": "GET /api/v1/search returns a row of this kind for a "
                  "named record in the serving layer (faction searches as "
                  "reputation and vice versa — one collection).",
    "search_tab": "The /search page carries a tab/row for this kind "
                  "(same search index as search_api).",
    "browse": "The browse page lists records: the serving layer count "
              "for the kind is greater than zero. A zero count is an "
              "empty layer, reported missing — not an absent page.",
    "record": "A record page route is dispatched for the kind and the "
              "serving layer returns at least one record.",
    "record_api": "The per-record JSON route is dispatched and returns "
                  "records (reputation: the /api/v1/reputation "
                  "collection). Faction routes require the oracle layer.",
    "media_icon": "Record-page icon from a client icon FileDataID + the "
                  "icon sidecar. Live for item, spell, and item_set (derived "
                  "from member item); held for npc (portrait/family). By "
                  "design for quest/object/zone/faction/reputation (no "
                  "per-record client icon field). Dungeon has an icon slot "
                  "that is 0-populated in this build — see gap "
                  "dungeon_icon_absent.",
    "media_map": "Record-page map pins. Live for zone/npc/object; held for "
                 "item (recorded sources), spell (trainer positions), "
                 "quest (giver/finisher pins), dungeon (community-layer "
                 "maps, 35/47). By design for item_set/faction/reputation "
                 "(not geographic records).",
    "media_model": "Exported 3D record model in the sidecar manifest. Live "
                   "for item/npc; held for object (GameObjectDisplayInfo, "
                   "1,181 reachable FDIDs). By design for spell/quest/zone/"
                   "dungeon/item_set/faction/reputation (no record model).",
    "media_tooltip": "Record-page hero tooltip card (in-game tooltip "
                     "look). Live for item/spell; by design for other "
                     "kinds. Hover/embeddable tooltips are a separate "
                     "surface (/embed/tooltips.js) and already support "
                     "item, spell, quest, npc and object.",
}
GAP_COUNTER_DEFINITIONS = {
    "total": "Entries in the gaps registry (toolkit/notthott/data/gaps.json) "
             "shipped with this deployment.",
    "open": "Registry entries with status \"open\": known gaps not yet "
            "resolved. Changing what counts as a gap changes this number, "
            "which is why each entry's definition is listed below.",
    "tool_limitation": "Registry entries with status \"tool-limitation\": "
                       "gaps caused by this tool/export, not by the data.",
    "accepted": "Registry entries with status \"accepted\": known, "
                "intentional behaviour (e.g. a normal lookup miss returns "
                "not_available rather than a fabricated record).",
}
STATUS_WORD = {"ok": "ok", "missing": "missing", "n-a": "n-a"}
# Four-state presentation labels + CSS classes (MEDIA-NA-DISPOSITION-BRIEF
# §4.5 table, ruled D1 ADOPT). ``status`` stays ok/missing/n-a.
STATE_LABEL = {
    "ok": "ok",
    "missing": "missing",
    "held_pending_slice": "n/a · held",
    "by_design": "n/a · by design",
}
STATE_CLASS = {
    "ok": "cov-ok",
    "missing": "cov-missing",
    "held_pending_slice": "cov-held",
    "by_design": "cov-na-design",
}
# Disposition of the 32 former n-a media cells (brief §2–§5; ruled D1
# + D6 ADOPT). Held cells cite the planned slice id from brief §3; the
# by-design reasons are the brief's non-debt-shaped strings (§4); the one
# genuine data gap points at its gaps-registry entry (brief §5).
HELD_CELLS = {
    "spell.media_map": {
        "slice": "D1-3",
        "reason": "held: planned slice D1-3 (spell trainer map)",
        "evidence": "703 spells in 867 trainer services with positioned "
                    "trainers (2.1% of served spells; brief §3 D1-3)",
    },
    "npc.media_icon": {
        "slice": "D1-4",
        "reason": "held: planned slice D1-4 (NPC portrait/family icon)",
        "evidence": "540/15,829 NPCs reachable: 34 portrait, 506 family "
                    "icon (3.4%; brief §3 D1-4)",
    },
    "dungeon.media_map": {
        "slice": "D1-5",
        "reason": "held: planned slice D1-5 (dungeon map)",
        "evidence": "35/47 dungeons have a community-layer map source "
                    "(cjber); 12 honest empty (brief §3 D1-5)",
    },
    "quest.media_map": {
        "slice": "D1-6",
        "reason": "held: planned slice D1-6 (quest map)",
        "evidence": "6,167/6,362 quests have a giver/finisher spawn or "
                    "zone assignment (96.9%; brief §3 D1-6)",
    },
    "item.media_map": {
        "slice": "D1-7",
        "reason": "held: planned slice D1-7 (item source map)",
        "evidence": "2,776/32,104 items have a mapped drop/vendor source "
                    "(8.6%; brief §3 D1-7)",
    },
    "object.media_model": {
        "slice": "D1-8",
        "reason": "held: planned slice D1-8 (object model)",
        "evidence": "6,208/14,716 objects resolve to 1,181 distinct "
                    "GameObjectDisplayInfo FDIDs (brief §3 D1-8)",
    },
}
BY_DESIGN_CELLS = {
    "spell.media_model": {
        "reason": "by design: no record model for spells; spell visual "
                  "tables are FX attachments, not one record model",
        "evidence": "SpellVisualEffectName / SpellVisualKitModelAttach / "
                    "SpellXSpellVisual: many FX models per spell "
                    "(brief §4.1)",
    },
    "quest.media_icon": {
        "reason": "by design: no per-quest icon in client DB2 (QuestInfo "
                  "has no icon field)",
        "evidence": "install-wide 1,161-table DB2 scan: no per-quest icon "
                    "field (brief §4.3)",
    },
    "quest.media_model": {
        "reason": "by design: no record model for quests",
        "evidence": "no model column or concept for quests in the 1,161 "
                    "DB2 tables (brief §4.1)",
    },
    "quest.media_tooltip": {
        "reason": "by design: record-page hero tooltip is item/spell; "
                  "hover embed covers quest",
        "evidence": "hover/embeddable tooltips (/embed/tooltips.js) "
                    "support item, spell, quest, npc and object "
                    "(brief §4.4)",
    },
    "npc.media_tooltip": {
        "reason": "by design: no record-page hero tooltip card for NPCs; "
                  "hover embed covers npc",
        "evidence": "hover/embeddable tooltips support npc; record template "
                    "hero is the NPC record (brief §4.4)",
    },
    "object.media_icon": {
        "reason": "by design: no per-object icon in client DB2 "
                  "(GameObjectArtKit is texture variations, no icon)",
        "evidence": "install-wide 1,161-table DB2 scan: no per-object icon "
                    "field (brief §4.3)",
    },
    "object.media_tooltip": {
        "reason": "by design: no record-page hero tooltip card for "
                  "objects; hover embed covers object",
        "evidence": "hover/embeddable tooltips support object; record "
                    "template hero is the object record (brief §4.4)",
    },
    "zone.media_icon": {
        "reason": "by design: zones carry map art, no per-zone icon column",
        "evidence": "AreaTable 1,421 / UiMap 60 have no icon field "
                    "(brief §4.3)",
    },
    "zone.media_model": {
        "reason": "by design: zone media is the map, not a record model",
        "evidence": "no model column or concept for zones (brief §4.1)",
    },
    "zone.media_tooltip": {
        "reason": "by design: no tooltip-card concept for zones",
        "evidence": "record-page hero tooltip card is item/spell only "
                    "(brief §4.4)",
    },
    "dungeon.media_model": {
        "reason": "by design: dungeon media are map + encounters, no "
                  "record model",
        "evidence": "no model column or concept for dungeons (brief §4.1)",
    },
    "dungeon.media_tooltip": {
        "reason": "by design: no tooltip-card concept for dungeons",
        "evidence": "record-page hero tooltip card is item/spell only "
                    "(brief §4.4)",
    },
    "item_set.media_map": {
        "reason": "by design: item sets have no location of their own "
                  "(only 18/545 reachable via members)",
        "evidence": "member item locations are covered by item.media_map "
                    "(brief §4.2)",
    },
    "item_set.media_model": {
        "reason": "by design: no set model; members have item models",
        "evidence": "no model column or concept for item sets "
                    "(brief §4.1)",
    },
    "item_set.media_tooltip": {
        "reason": "by design: no set tooltip card",
        "evidence": "record-page hero tooltip card is item/spell only "
                    "(brief §4.4)",
    },
    "faction.media_icon": {
        "reason": "by design: Faction has no icon field in client DB2",
        "evidence": "install-wide 1,161-table DB2 scan: Faction 253 has no "
                    "icon; FactionGroup textures are not faction icons "
                    "(brief §4.3)",
    },
    "faction.media_map": {
        "reason": "by design: factions are not geographic records",
        "evidence": "no location of their own (brief §4.2)",
    },
    "faction.media_model": {
        "reason": "by design: no record model for factions",
        "evidence": "no model column or concept for factions (brief §4.1)",
    },
    "faction.media_tooltip": {
        "reason": "by design: no faction tooltip card",
        "evidence": "record-page hero tooltip card is item/spell only "
                    "(brief §4.4)",
    },
    "reputation.media_icon": {
        "reason": "by design: same collection as faction; no icon field "
                  "in client DB2",
        "evidence": "install-wide 1,161-table DB2 scan: no reputation icon "
                    "field (brief §4.3)",
    },
    "reputation.media_map": {
        "reason": "by design: reputation is not a geographic record",
        "evidence": "no location of its own (brief §4.2)",
    },
    "reputation.media_model": {
        "reason": "by design: no record model for reputation",
        "evidence": "no model column or concept for reputation "
                    "(brief §4.1)",
    },
    "reputation.media_tooltip": {
        "reason": "by design: no reputation tooltip card",
        "evidence": "record-page hero tooltip card is item/spell only "
                    "(brief §4.4)",
    },
}
# Facet is meaningful for the kind but the datum is 0-populated in every
# DB2 table of the pinned build → status missing, gap id in the reason
# (brief §5, ruled D6 ADOPT).
GAP_CELLS = {
    "dungeon.media_icon": {
        "gap": "dungeon_icon_absent",
        "reason": "expected data absent: gap dungeon_icon_absent: "
                  "LFGDungeons.IconTextureFileID 0/76 and "
                  "DungeonEncounter.SpellIconFileID 0/403 in build "
                  "1.60.1.71619",
        "evidence": "install-wide 1,161-table DB2 scan found no other "
                    "per-dungeon icon column; CASC/Lua/XML not enumerated "
                    "(brief §5)",
    },
}


def _cell(status: str, reason: str = "", evidence: str = "",
          *, disposition: str | None = None,
          slice_id: str | None = None) -> dict:
    return {
        "status": status,
        "reason": reason,
        "evidence": evidence,
        "disposition": disposition,
        "slice": slice_id,
    }


def _classify_na_cell(kind: str, surface: str, cell: dict) -> None:
    """Apply the ruled disposition to a non-ok cell (brief §4.5/D1+D6)."""
    ref = f"{kind}.{surface}"
    if ref in GAP_CELLS:
        detail = GAP_CELLS[ref]
        cell.update(status="missing", reason=detail["reason"],
                    evidence=detail["evidence"], disposition="data_absent",
                    slice=None)
    elif ref in HELD_CELLS:
        detail = HELD_CELLS[ref]
        cell.update(reason=detail["reason"], evidence=detail["evidence"],
                    disposition="held_pending_slice",
                    slice=detail["slice"])
    elif ref in BY_DESIGN_CELLS:
        detail = BY_DESIGN_CELLS[ref]
        cell.update(reason=detail["reason"], evidence=detail["evidence"],
                    disposition="by_design", slice=None)
    else:
        cell["disposition"] = "data_absent"
        cell["slice"] = None


def _cell_state(cell: dict) -> str:
    """Four-state key for the page: ok / missing / held / by_design."""
    if cell["status"] == "ok":
        return "ok"
    if cell["status"] == "missing":
        return "missing"
    disp = cell.get("disposition")
    if disp == "held_pending_slice":
        return "held_pending_slice"
    if disp == "by_design":
        return "by_design"
    return "missing"


def _count(conn, sql: str) -> int | None:
    if conn is None:
        return None
    try:
        return int(conn.execute(sql).fetchone()[0])
    except (sqlite3.Error, TypeError, IndexError):
        return None


def _faction_counts(client_conn) -> tuple[int | None, bool]:
    """(faction rows, any named) from the client layer, or (None, False)."""
    total = _count(client_conn, "SELECT COUNT(*) FROM Faction")
    if total is None:
        return None, False
    named = _count(
        client_conn,
        "SELECT COUNT(*) FROM Faction WHERE COALESCE(Name_lang, '') <> ''",
    )
    return total, bool(named)


def _media_data(client_conn, worldlayer_conn) -> dict[str, int | None]:
    """Qualifying-data counts behind the media facets (counts only)."""
    spawns_npc = _count(
        worldlayer_conn,
        "SELECT COUNT(*) FROM npcs WHERE COALESCE(spawn_count, 0) > 0 "
        "OR (spawns IS NOT NULL AND spawns <> '' AND spawns <> '[]')",
    )
    spawns_object = _count(
        worldlayer_conn,
        "SELECT COUNT(*) FROM objects WHERE COALESCE(spawn_count, 0) > 0 "
        "OR (spawns IS NOT NULL AND spawns <> '' AND spawns <> '[]')",
    )
    def _count_icon_item_sets() -> int | None:
        if client_conn is None:
            return None
        try:
            has_set = client_conn.execute(
                "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'ItemSet'"
            ).fetchone() is not None
            has_item = client_conn.execute(
                "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'Item'"
            ).fetchone() is not None
            if not (has_set and has_item):
                return None
            cols = [r[1] for r in client_conn.execute("PRAGMA table_info(ItemSet)")]
            slot_cols = [
                c for c in cols if c.startswith("ItemID_") and c[7:].isdigit()
            ]
            if not slot_cols:
                return 0
            in_list = ", ".join(f"ItemSet.{c}" for c in slot_cols)
            row = client_conn.execute(
                f"SELECT COUNT(*) FROM ItemSet WHERE EXISTS ("
                f"SELECT 1 FROM Item WHERE Item.ID IN ({in_list}) AND Item.IconFileDataID > 0"
                f")"
            ).fetchone()
            return int(row[0]) if row else 0
        except sqlite3.Error:
            return None

    return {
        "icon_items": _count(
            client_conn, "SELECT COUNT(*) FROM Item WHERE IconFileDataID > 0"),
        "icon_spells": _count(
            client_conn,
            "SELECT COUNT(DISTINCT SpellID) FROM SpellMisc "
            "WHERE SpellIconFileDataID > 0"),
        "icon_item_sets": _count_icon_item_sets(),
        "zone_uimap_areas": _count(
            client_conn,
            "SELECT COUNT(DISTINCT AreaID) FROM UiMapAssignment"),
        "npc_spawn_rows": spawns_npc,
        "object_spawn_rows": spawns_object,
    }


def build_coverage(
    *,
    client_conn,
    worldlayer_conn,
    counts: dict[str, int | None],
    named: dict[str, bool],
    icons_enabled: bool,
    models_configured: bool,
    model_records: dict[str, int],
    oracle_available: bool,
    retrieved_at: str,
    build: dict[str, str],
    code_short: str = "",
) -> dict:
    """Assemble the same report the page and the API both serve."""
    faction_total, faction_named = _faction_counts(client_conn)
    all_counts = dict(counts)
    all_counts["faction"] = faction_total if oracle_available else None
    all_counts["reputation"] = all_counts["faction"]
    all_named = dict(named)
    all_named["faction"] = faction_named
    all_named["reputation"] = faction_named
    media = _media_data(client_conn, worldlayer_conn)

    def layer_reason(kind: str) -> tuple[str, str]:
        count = all_counts.get(kind)
        if count is None:
            if kind in ("faction", "reputation") and not oracle_available:
                return ("oracle layer not configured (faction surfaces "
                        "require --oracle)"), "serving layer unavailable"
            return ("serving layer/table unavailable in this deployment"), \
                "count unavailable"
        if count == 0:
            return ("serving layer present but returns 0 rows (empty, "
                    "not absent)"), "0 rows"
        return "", f"{count:,} rows in serving layer"

    matrix: dict[str, dict[str, dict]] = {}
    for kind in KINDS:
        count = all_counts.get(kind)
        present = isinstance(count, int) and count > 0
        reason, evidence = layer_reason(kind)
        browse_path, record_prefix, api_path = ROUTES[kind]
        cells: dict[str, dict] = {}
        cells["nav"] = _cell(
            "ok", evidence=f"{browse_path} reachable in "
                           f"{NAV_DEPTH[kind]} click(s) from /")
        for surface in ("search_api", "search_tab"):
            if present and all_named.get(kind):
                cells[surface] = _cell("ok", evidence=evidence)
            elif present:
                cells[surface] = _cell(
                    "missing",
                    "no named record in the serving layer to find",
                    "named rows: 0")
            else:
                cells[surface] = _cell("missing", reason, evidence)
        cells["browse"] = (
            _cell("ok", evidence=evidence) if present
            else _cell("missing", reason, evidence))
        cells["record"] = (
            _cell("ok", evidence=evidence) if present
            else _cell("missing", reason, evidence))
        cells["record_api"] = (
            _cell("ok", evidence=f"{api_path} dispatched; {evidence}")
            if present else _cell("missing", reason, evidence))
        # Media facets.
        if "media_icon" in MEDIA_SCOPE and kind in MEDIA_SCOPE["media_icon"]:
            if kind == "spell":
                n = media["icon_spells"]
                label = "SpellMisc rows with SpellIconFileDataID > 0"
                column = "SpellIconFileDataID"
            elif kind == "item_set":
                n = media["icon_item_sets"]
                total_sets = all_counts.get("item_set")
                label = (
                    f"/{total_sets:,} sets have a member-item icon"
                    if isinstance(total_sets, int) and total_sets > 0
                    else "sets have a member-item icon"
                )
                column = "Item.IconFileDataID"
            else:
                n = media["icon_items"]
                label = "Item rows with IconFileDataID > 0"
                column = "IconFileDataID"
            if present and icons_enabled and isinstance(n, int) and n > 0:
                ev_str = (
                    f"{n:,}{label}; sidecar holds all chosen FDIDs"
                    if kind == "item_set" and isinstance(all_counts.get("item_set"), int)
                    else f"{n:,} {label}; icons sidecar configured"
                )
                cells["media_icon"] = _cell("ok", evidence=ev_str)
            elif present and isinstance(n, int) and n > 0:
                ev_str = (
                    f"{n:,}{label}"
                    if kind == "item_set" and isinstance(all_counts.get("item_set"), int)
                    else f"{n:,} {label}"
                )
                cells["media_icon"] = _cell(
                    "missing",
                    "icon data present but no icons sidecar configured "
                    "(--icons-dir); record pages render the '?' tile",
                    ev_str)
            elif present:
                ev = "unavailable" if n is None else f"{n:,} rows"
                cells["media_icon"] = _cell(
                    "missing", f"no {kind} row with {column} > 0",
                    f"qualifying rows: {ev}")
            else:
                cells["media_icon"] = _cell("missing", reason, evidence)
        else:
            cells["media_icon"] = _cell(
                "n-a", evidence="icon facet is item/spell/item_set-only in this deployment")
        if kind in MEDIA_SCOPE["media_map"]:
            key = {"zone": "zone_uimap_areas", "npc": "npc_spawn_rows",
                   "object": "object_spawn_rows"}[kind]
            n = media[key]
            if present and isinstance(n, int) and n > 0:
                label = ("areas with a UiMapAssignment" if kind == "zone"
                         else "rows with spawns")
                cells["media_map"] = _cell(
                    "ok", evidence=f"{n:,} {label} in serving layer")
            elif present:
                cells["media_map"] = _cell(
                    "missing",
                    "no qualifying map data in the serving layer",
                    "qualifying rows: unavailable" if n is None
                    else f"qualifying rows: {n:,}")
            else:
                cells["media_map"] = _cell("missing", reason, evidence)
        else:
            cells["media_map"] = _cell(
                "n-a", evidence="map facet is zone/npc/object-only here")
        if kind in MEDIA_SCOPE["media_model"]:
            n = int(model_records.get(kind, 0))
            if present and models_configured and n > 0:
                cells["media_model"] = _cell(
                    "ok", evidence=f"{n:,} exported model record(s) for "
                                   "this kind in the sidecar manifest")
            elif present:
                cells["media_model"] = _cell(
                    "missing",
                    "model sidecar not configured" if not models_configured
                    else "no exported model record for this kind in the "
                         "sidecar manifest",
                    f"exported records: {n:,}")
            else:
                cells["media_model"] = _cell("missing", reason, evidence)
        else:
            cells["media_model"] = _cell(
                "n-a", evidence="model facet is item/npc-only in this slice")
        if kind in MEDIA_SCOPE["media_tooltip"]:
            cells["media_tooltip"] = (
                _cell("ok", evidence="record template renders tooltip card")
                if present else _cell("missing", reason, evidence))
        else:
            cells["media_tooltip"] = _cell(
                "n-a", evidence="tooltip facet is item/spell-only here")
        matrix[kind] = {s: cells[s] for s in SURFACES}

    # Apply the additive disposition (brief §4.5, D1/D6 ADOPT): ok -> null,
    # missing -> data_absent, and the former n-a cells classified as
    # held_pending_slice / by_design (dungeon.media_icon becomes missing).
    for kind in KINDS:
        for surface in SURFACES:
            cell = matrix[kind][surface]
            if cell["status"] == "ok":
                cell["disposition"] = None
                cell["slice"] = None
            elif cell["status"] == "n-a":
                _classify_na_cell(kind, surface, cell)
            else:
                cell["disposition"] = "data_absent"
                cell["slice"] = None

    gap_entries = [
        {"id": str(g.get("id") or ""), "title": str(g.get("title") or ""),
         "layer": str(g.get("layer") or ""), "scope": str(g.get("scope") or ""),
         "status": str(g.get("status") or "")}
        for g in gaps_mod.load_gaps()
    ]
    gap_counts = {
        "total": len(gap_entries),
        "open": sum(1 for g in gap_entries if g["status"] == "open"),
        "tool_limitation": sum(
            1 for g in gap_entries if g["status"] == "tool-limitation"),
        "accepted": sum(1 for g in gap_entries if g["status"] == "accepted"),
    }
    summary = {s: sum(1 for k in KINDS for c in [matrix[k][s]]
                      if c["status"] == "ok") for s in SURFACES}

    def _refs(pred) -> list[str]:
        return [f"{k}.{s}" for k in KINDS for s in SURFACES
                if pred(matrix[k][s])]

    return {
        "retrieved_at": retrieved_at,
        "build": dict(build),
        "code": code_short or "unknown",
        "layers": {
            "client_export": "available",
            "world_or_oracle_for_worldlayer_kinds":
                "available" if worldlayer_conn is not None else "not_wired",
            "oracle": "available" if oracle_available else "not_wired",
            "icons_sidecar": "available" if icons_enabled else "not_wired",
            "model_sidecar": "available" if models_configured else "not_wired",
        },
        "counts": {k: all_counts.get(k) for k in KINDS},
        "media_data": media,
        "surfaces": list(SURFACES),
        "surface_labels": dict(SURFACE_LABELS),
        "definitions": dict(DEFINITIONS),
        "matrix": matrix,
        "ok_by_surface": summary,
        "missing": _refs(lambda c: c["status"] == "missing"),
        "n_a_held": _refs(lambda c: c["status"] == "n-a"
                          and c["disposition"] == "held_pending_slice"),
        "n_a_by_design": _refs(lambda c: c["status"] == "n-a"
                               and c["disposition"] == "by_design"),
        "gaps": {
            "counts": gap_counts,
            "counter_definitions": dict(GAP_COUNTER_DEFINITIONS),
            "entries": gap_entries,
        },
    }


def _prov_line(report: dict) -> str:
    build = report.get("build") or {}
    bits = [f"Build <code>{escape(str(build.get('version') or 'unknown'))}</code>"]
    if build.get("locale"):
        bits.append(f"locale <code>{escape(str(build['locale']))}</code>")
    bits.append(f"retrieved <code>{escape(str(report.get('retrieved_at') or ''))}</code>")
    bits.append(f"code <code>{escape(str(report.get('code') or 'unknown'))}</code>")
    return '<p class="muted">' + " · ".join(bits) + "</p>"


def render_coverage_html(report: dict) -> str:
    """SSR body for /coverage. No JS required; table scrolls on narrow screens."""
    matrix = report["matrix"]
    counts = report["counts"]
    head = "".join(
        f"<th>{escape(SURFACE_LABELS[s])}</th>" for s in SURFACES)
    state_counts = {s: 0 for s in STATE_LABEL}
    for kind in KINDS:
        for surface in SURFACES:
            state_counts[_cell_state(matrix[kind][surface])] += 1
    rows = []
    for kind in KINDS:
        count = counts.get(kind)
        count_text = f"{count:,}" if isinstance(count, int) else "unavailable"
        cells = []
        for s in SURFACES:
            state = _cell_state(matrix[kind][s])
            cells.append(
                f'<td><span class="{STATE_CLASS[state]}">'
                f"{escape(STATE_LABEL[state])}</span></td>")
        rows.append(
            f"<tr><th>{escape(kind)}</th><td>{count_text}</td>"
            f"{''.join(cells)}</tr>")

    def non_ok_rows(state: str) -> list[str]:
        out = []
        for kind in KINDS:
            for surface in SURFACES:
                cell = matrix[kind][surface]
                if _cell_state(cell) != state:
                    continue
                detail = cell["reason"] or cell["evidence"]
                extra = (cell["evidence"]
                         if cell["reason"] and cell["evidence"] else "")
                extra_html = (
                    f'<br><span class="muted">{escape(extra)}</span>'
                    if extra else "")
                out.append(
                    f"<tr><td><code>{escape(kind)}.{escape(surface)}</code></td>"
                    f'<td><span class="{STATE_CLASS[state]}">'
                    f"{escape(STATE_LABEL[state])}</span></td>"
                    f"<td>{escape(detail)}{extra_html}</td></tr>")
        return out

    def non_ok_table(state: str, empty_text: str) -> str:
        table_rows = non_ok_rows(state)
        if not table_rows:
            return f'<p class="muted">{escape(empty_text)}</p>'
        return (
            '<div class="cov-scroll"><table class="cov-nonok">'
            "<tr><th>Cell</th><th>State</th><th>Reason / evidence</th></tr>"
            + "".join(table_rows) + "</table></div>")

    missing_html = non_ok_table(
        "missing",
        "No missing cells: expected data is present for every in-scope "
        "surface.")
    held_html = non_ok_table(
        "held_pending_slice",
        "No held cells: no planned slice is pending on a non-ok surface.")
    design_html = non_ok_table("by_design", "No by-design cells.")
    legend_html = (
        '<p class="cov-legend" aria-label="Cell state counts">'
        f'<span class="cov-chip cov-ok">ok {state_counts["ok"]}</span>'
        '<span class="cov-chip cov-na-design">n/a by design '
        f'{state_counts["by_design"]}</span>'
        '<span class="cov-chip cov-held">n/a held '
        f'{state_counts["held_pending_slice"]}</span>'
        '<span class="cov-chip cov-missing">missing '
        f'{state_counts["missing"]}</span></p>')
    definition_rows = "".join(
        f"<tr><th>{escape(SURFACE_LABELS[s])}</th><td>{escape(DEFINITIONS[s])}</td></tr>"
        for s in SURFACES)
    gaps = report["gaps"]
    counter_rows = "".join(
        f"<tr><th>{escape(name)}</th><td>{gaps['counts'][name]:,}</td>"
        f"<td>{escape(text)}</td></tr>"
        for name, text in GAP_COUNTER_DEFINITIONS.items())
    gap_rows = "".join(
        f"<tr><td><code>{escape(g['id'])}</code></td><td>{escape(g['title'])}</td>"
        f"<td>{escape(g['layer'])}</td><td>{escape(g['scope'])}</td>"
        f"<td>{escape(g['status'])}</td></tr>"
        for g in gaps["entries"])
    layer_rows = "".join(
        f"<tr><th>{escape(name)}</th><td>{escape(state)}</td></tr>"
        for name, state in report["layers"].items())
    prov = _prov_line(report)
    return f"""
<div class="wrap-wide">
<div class="crumb"><a href="/">Home</a><span class="sep">›</span>Coverage</div>
<h1>Coverage</h1>
<p class="firstline coverage-firstline">What this deployment serves, kind by kind and surface by
surface — measured live from the layers wired into this process, not copied
from a dated sweep. Machine form: <a href="/api/v1/coverage">/api/v1/coverage</a>.</p>
<p class="coverage-firstline"><code>n/a · by design</code> means the facet does not apply to
that kind — it is not a gap and not planned work. <code>n/a · held</code> means the data is
held and a slice is planned (see the linked brief/slice). <code>missing</code> means expected
data is absent; only <code>missing</code> enters the gaps registry.</p>
<section><h2>Kind × surface</h2>{prov}{legend_html}
<div class="cov-scroll"><table class="cov-table"><tr><th>Kind</th><th>Records</th>{head}</tr>{''.join(rows)}</table></div>
<p class="muted coverage-firstline"><code>Records</code> is the row count in the layer serving
that kind (client export, or oracle/world for quests, NPCs and objects;
factions need the oracle layer). <code>unavailable</code> means that layer
is not wired into this process — the count is unknown, not zero.</p></section>
<section><h2>Missing (data absent / gaps)</h2>{prov}{missing_html}</section>
<section><h2>Held — not yet surfaced (planned slices)</h2>{prov}{held_html}</section>
<section><h2>N/A by design (no work planned)</h2>{prov}{design_html}</section>
<section><h2>What each surface means</h2>{prov}
<table class="cov-defs">{definition_rows}</table></section>
<section><h2>Manifest gaps</h2>{prov}
<p class="muted coverage-firstline">Counters from the gaps registry shipped with this deployment.
A counter is only meaningful under its definition — if a definition changes,
the number is not comparable to earlier readings.</p>
<table><tr><th>Counter</th><th>Count</th><th>Definition</th></tr>{counter_rows}</table>
<table><tr><th>Gap</th><th>Title</th><th>Layer</th><th>Scope</th><th>Status</th></tr>{gap_rows}</table></section>
<section><h2>Serving layers</h2>{prov}
<table>{layer_rows}</table>
<p class="muted">Model-detail counts live on <a href="/models/coverage">Model
coverage</a>; this page carries counts and states only.</p></section>
</div>
<style>
.cov-scroll {{ overflow-x: auto; }}
.cov-table th {{ width: auto; white-space: nowrap; overflow-wrap: normal; }}
.cov-table td {{ overflow-wrap: normal; }}
.cov-nonok {{ width: 100%; }}
.cov-nonok th, .cov-nonok td {{ vertical-align: top; }}
.cov-nonok td:nth-child(-n+2) {{ white-space: nowrap; }}
.cov-nonok td:last-child {{ overflow-wrap: anywhere; }}
.cov-ok {{ color: #7bc47f; font-weight: 600; }}
.cov-missing {{ color: #e0a458; font-weight: 600; }}
.cov-held {{ color: var(--spell); font-weight: 600; }}
.cov-na-design {{ color: var(--muted); }}
.cov-legend {{ display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin: 10px 0 12px; }}
.cov-chip {{ font-family: var(--mono); font-size: 12px; border: 1px solid var(--line2); border-radius: 999px; padding: 2px 10px; background: var(--panel); }}
.cov-defs {{ max-width: 580px; width: 100%; }}
.cov-defs th {{ width: 140px; }}
.cov-defs td {{ overflow-wrap: anywhere; }}
@media (max-width: 520px) {{ .cov-table th, .cov-table td {{ padding: 6px 7px; font-size: 12px; }} .cov-nonok {{ min-width: 460px; }} }}
</style>
"""
