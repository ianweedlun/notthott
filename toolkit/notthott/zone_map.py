"""Zone map v0: client zone art (sidecar) + layered SSR pins + pin table.

Implements docs/evidence/MAPS-AND-GRAPHICS-BRIEF.md §3.1/§6-v0 with the owner pin-layer
ruling (Q9): quest givers + flight masters + dungeon entrances +
innkeepers/vendors + named POIs (AreaPOI) where the data allows.

Frame (proven by docs/evidence/MAP-ART-SPIKE.md §2): WoW zone-map percent is rotated
relative to world X/Y --

    mapX% = (Region_4 - worldY) / (Region_4 - Region_1) * 100
    mapY% = (Region_3 - worldX) / (Region_3 - Region_0) * 100

and percent maps onto the declared layer (style 1: the top-left
1002x668 crop of the 1024x768 tile canvas), never onto the full canvas.

Sources, kept separate and labelled per pin (never silently merged):
- quest givers / innkeepers: world:questie spawns (zone-% keyed by
  AreaTable ID; approximate, labelled as such);
- flight masters: client TaxiNodes projected through UiMapAssignment;
- dungeon entrances: annot:cjber dungeon pin clusters (only when an
  annot DB is wired; otherwise the layer says so explicitly);
- vendors: world:eglink vendor positions (only when wired);
- POIs: client AreaPOI rows assigned to the zone (AreaID match --
  region-box containment alone never assigns a point to a zone);
- rares: community ForeverDB rarenpc annotation (oracle
  ``npcs.rare_status = 'listed'`` rows for this zone), pins from
  world:questie zone-% spawns first, world:polestar spawns projected
  through the zone region as a labelled fallback; listed NPCs with no
  drawable spawns are appendix entries, never pins, never zero.

Pure stdlib. Every connection is read-only and optional layers degrade
to an explicit layer-tagged absence, never an invented pin.
"""

from __future__ import annotations

import json
import re
import sqlite3
from html import escape
from typing import Any

# Map (SVG) cap per layer; the pin table always lists every pin.
MAX_PINS_SHOWN = 120

LAYER_DEFS = (
    ("givers", "Quest givers"),
    ("enders", "Quest enders"),
    ("flight-masters", "Flight masters"),
    ("dungeon-entrances", "Dungeon entrances"),
    ("services", "Innkeepers / vendors"),
    ("pois", "Named POIs (AreaPOI)"),
    ("rares", "Rare (ForeverDB)"),
)
LAYER_IDS = tuple(layer_id for layer_id, _ in LAYER_DEFS)

# layer_id -> (letter, fill). Shape is also varied in the SVG so colour
# is never the only cue.
_LAYER_STYLE = {
    "givers": ("G", "#2fbf71"),
    "enders": ("E", "#7fe0b2"),
    "flight-masters": ("F", "#f2c14e"),
    "dungeon-entrances": ("D", "#c792ea"),
    "services": ("S", "#5aa9e6"),
    "pois": ("P", "#e06c75"),
    # Rares: hexagon (distinct from circle/diamond/triangle/rect) in a
    # colour clear of the flight gold and dungeon purple.
    "rares": ("R", "#ef476f"),
    # Per-record spawn mini-maps (Maps v1 Card C) use a single layer.
    "spawns": ("S", "#e07a5f"),
}


def _esc(value: Any) -> str:
    return escape(str(value), quote=True)


def _has_table(conn: sqlite3.Connection | None, name: str) -> bool:
    if conn is None:
        return False
    try:
        return conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (name,)
        ).fetchone() is not None
    except sqlite3.Error:
        return False


def _col(row: Any, name: str) -> Any:
    if row is None:
        return None
    try:
        return row[name] if name in row.keys() else None
    except Exception:
        return None


def world_to_uimap_pct(region: tuple[float, float, float, float],
                       world_x: float, world_y: float) -> tuple[float, float]:
    """World yards -> UiMap percent in the rotated frame (Region_0..3 =
    minX, minY, maxX, maxY). Returns (x%, y%); may fall outside 0..100
    when the point is outside the region box."""
    min_x, min_y, max_x, max_y = region
    x_pct = (max_y - world_y) / (max_y - min_y) * 100.0
    y_pct = (max_x - world_x) / (max_x - min_x) * 100.0
    return x_pct, y_pct


def pct_to_layer_px(x_pct: float, y_pct: float,
                    layer_w: int, layer_h: int) -> tuple[float, float]:
    """Zone percent -> pixel in declared-layer space (1002x668 style 1)."""
    return x_pct / 100.0 * layer_w, y_pct / 100.0 * layer_h


def _inside(x_pct: float, y_pct: float) -> bool:
    return 0.0 <= x_pct <= 100.0 and 0.0 <= y_pct <= 100.0


def _meta_map(conn: sqlite3.Connection | None) -> dict[str, str]:
    if conn is None or not _has_table(conn, "import_meta"):
        return {}
    try:
        return {str(k): str(v) for k, v in conn.execute(
            "SELECT key, value FROM import_meta WHERE key IN "
            "('source_commit', 'target_build', 'source_version')")}
    except sqlite3.Error:
        return {}


def _short(commit: str | None) -> str:
    return (commit or "")[:8]


def world_source_label(wconn: sqlite3.Connection | None) -> str:
    meta = _meta_map(wconn)
    commit = _short(meta.get("source_commit"))
    build = meta.get("target_build") or ""
    label = "world:questie"
    if commit:
        label += f" {commit}"
    if build:
        label += f" (target {build})"
    return label


def eglink_source_label(econn: sqlite3.Connection | None) -> str:
    meta = _meta_map(econn)
    version = meta.get("source_version") or _short(meta.get("source_commit"))
    build = meta.get("target_build") or ""
    label = "world:eglink"
    if version:
        label += f" {version}"
    if build:
        label += f" (target {build})"
    return label


def resolve_zone(conn: sqlite3.Connection, zone_id: int) -> dict[str, Any]:
    """Resolve a zone id against the client tables.

    Returns one of:
    - {"state": "ok", ...} with zone_name/uimap/region/layer/canvas;
    - {"state": "area_not_in_client_table"} when the id is in neither
      AreaTable nor QuestSort (e.g. 1585, referenced by the world layer
      but absent from the client export);
    - {"state": "quest_sort", "zone_name": ...} for negative QuestSort
      categories, which are not places and have no map;
    - {"state": "no_uimap", ...} when the area exists but has no
      UiMapAssignment (directly or via a parent area);
    - {"state": "client_tables_missing"} when the client DB has no
      AreaTable at all (minimal synthetic exports) -- callers fall back
      to the plain zone page.
    """
    if not _has_table(conn, "AreaTable"):
        return {"state": "client_tables_missing", "zone_id": zone_id}
    row = conn.execute(
        "SELECT ID, AreaName_lang, ParentAreaID FROM AreaTable WHERE ID = ?",
        (zone_id,)).fetchone()
    if row is None:
        if zone_id < 0 and _has_table(conn, "QuestSort"):
            sort = conn.execute(
                "SELECT SortName_lang FROM QuestSort WHERE ID = ?",
                (abs(zone_id),)).fetchone()
            if sort is not None:
                return {"state": "quest_sort", "zone_id": zone_id,
                        "zone_name": _col(sort, "SortName_lang")}
        return {"state": "area_not_in_client_table", "zone_id": zone_id}
    zone_name = _col(row, "AreaName_lang")
    parent = _col(row, "ParentAreaID") or 0

    assignment = None
    assignment_area = None
    if _has_table(conn, "UiMapAssignment"):
        # Direct assignment first, then the parent-area chain (subzones
        # such as 9 Northshire Valley resolve to Elwynn's UiMap).
        chain = [zone_id]
        seen = {zone_id}
        cursor = parent
        while cursor and cursor not in seen:
            chain.append(int(cursor))
            seen.add(int(cursor))
            prow = conn.execute(
                "SELECT ParentAreaID FROM AreaTable WHERE ID = ?",
                (cursor,)).fetchone()
            cursor = int(_col(prow, "ParentAreaID") or 0) if prow else 0
        for area_id in chain:
            found = conn.execute(
                "SELECT * FROM UiMapAssignment WHERE AreaID = ? ORDER BY ID LIMIT 1",
                (area_id,)).fetchone()
            if found is not None:
                assignment = found
                assignment_area = area_id
                break
    if assignment is None:
        return {"state": "no_uimap", "zone_id": zone_id, "zone_name": zone_name}
    uimap_id = int(_col(assignment, "UiMapID"))
    region = (float(_col(assignment, "Region_0")), float(_col(assignment, "Region_1")),
              float(_col(assignment, "Region_3")), float(_col(assignment, "Region_4")))
    uimap_name = None
    if _has_table(conn, "UiMap"):
        urow = conn.execute(
            "SELECT Name_lang FROM UiMap WHERE ID = ?", (uimap_id,)).fetchone()
        if urow is not None:
            uimap_name = _col(urow, "Name_lang")
    layer, canvas = _art_geometry(conn, uimap_id)
    return {
        "state": "ok", "zone_id": zone_id, "zone_name": zone_name,
        "uimap_id": uimap_id, "uimap_name": uimap_name or zone_name,
        "assignment_area_id": assignment_area, "region": region,
        "layer": layer, "canvas": canvas,
    }


def _art_geometry(conn: sqlite3.Connection,
                  uimap_id: int) -> tuple[tuple[int, int], tuple[int, int]]:
    """(layer, canvas) pixel sizes for a UiMap's art from client tables.

    Style 1: layer 1002x668 over a 1024x768 tile canvas. Falls back to
    the style-1 sizes when the style tables are absent."""
    layer = (1002, 668)
    canvas = (1024, 768)
    try:
        if _has_table(conn, "UiMapXMapArt") and _has_table(conn, "UiMapArt"):
            xrow = conn.execute(
                "SELECT UiMapArtID FROM UiMapXMapArt WHERE UiMapID = ? LIMIT 1",
                (uimap_id,)).fetchone()
            if xrow is not None and _has_table(conn, "UiMapArtStyleLayer"):
                arow = conn.execute(
                    "SELECT UiMapArtStyleID FROM UiMapArt WHERE ID = ?",
                    (_col(xrow, "UiMapArtID"),)).fetchone()
                if arow is not None:
                    srow = conn.execute(
                        "SELECT LayerWidth, LayerHeight, TileWidth, TileHeight "
                        "FROM UiMapArtStyleLayer WHERE UiMapArtStyleID = ? AND LayerIndex = 0",
                        (_col(arow, "UiMapArtStyleID"),)).fetchone()
                    if srow is not None:
                        layer = (int(_col(srow, "LayerWidth")), int(_col(srow, "LayerHeight")))
                        tile_w = int(_col(srow, "TileWidth") or 256)
                        tile_h = int(_col(srow, "TileHeight") or 256)
                        if _has_table(conn, "UiMapArtTile"):
                            trow = conn.execute(
                                "SELECT MAX(RowIndex), MAX(ColIndex) FROM UiMapArtTile "
                                "WHERE UiMapArtID = ?", (_col(xrow, "UiMapArtID"),)).fetchone()
                            if trow is not None and trow[0] is not None:
                                canvas = ((int(trow[1]) + 1) * tile_w,
                                          (int(trow[0]) + 1) * tile_h)
                            else:
                                canvas = layer
                        else:
                            canvas = layer
    except (sqlite3.Error, TypeError, ValueError):
        pass
    return layer, canvas


def _json(value: Any) -> Any:
    if value is None or isinstance(value, (list, dict)):
        return value
    try:
        return json.loads(value)
    except (TypeError, ValueError):
        return None


def _spawn_points(wconn: sqlite3.Connection, npc_id: int,
                  zone_id: int) -> tuple[str | None, list[tuple[float, float]]]:
    row = wconn.execute(
        "SELECT name, spawns FROM npcs WHERE id = ?", (npc_id,)).fetchone()
    if row is None:
        return None, []
    points = []
    spawns = _json(_col(row, "spawns")) or {}
    for pair in spawns.get(str(zone_id)) or []:
        try:
            points.append((float(pair[0]), float(pair[1])))
        except (TypeError, ValueError, IndexError):
            continue
    return _col(row, "name"), points


def _role_pins(wconn: sqlite3.Connection | None, zone_id: int, column: str,
               layer_id: str, kind: str) -> tuple[list[dict], dict]:
    """Quest giver (giver_npcs) / quest ender (finisher_npcs) pins from
    world:NPC spawns keyed to this zone. Column is a fixed internal
    identifier from this module, never user input."""
    label = "givers" if layer_id == "givers" else "enders"
    info = {f"total_{label}": 0, f"{label}_without_spawns": 0}
    if wconn is None or not _has_table(wconn, "quests"):
        return [], info
    source = world_source_label(wconn)
    npc_ids: set[int] = set()
    for row in wconn.execute(
            f"SELECT {column} FROM quests WHERE zone = ?", (zone_id,)):
        for nid in _json(_col(row, column)) or []:
            try:
                npc_ids.add(int(nid))
            except (TypeError, ValueError):
                continue
    info[f"total_{label}"] = len(npc_ids)
    pins = []
    for nid in sorted(npc_ids):
        name, points = _spawn_points(wconn, nid, zone_id)
        if not points:
            info[f"{label}_without_spawns"] += 1
            continue
        for idx, (x_pct, y_pct) in enumerate(points):
            pin = {
                "layer": layer_id, "kind": kind, "id": nid,
                "name": name or f"NPC {nid}", "x_pct": x_pct, "y_pct": y_pct,
                "precision": "approx", "source": source,
                "href": f"/npcs/{nid}", "point_index": idx,
            }
            if name is None:
                pin["record_missing"] = True
            pins.append(pin)
    return pins, info


def _giver_pins(wconn: sqlite3.Connection | None,
                zone_id: int) -> tuple[list[dict], dict]:
    return _role_pins(wconn, zone_id, "giver_npcs", "givers", "quest giver")


def _ender_pins(wconn: sqlite3.Connection | None,
                zone_id: int) -> tuple[list[dict], dict]:
    return _role_pins(wconn, zone_id, "finisher_npcs", "enders", "quest ender")


def _norm_area_name(name: str | None) -> str:
    text = (name or "").strip().lower()
    return text[4:] if text.startswith("the ") else text


def _area_chain(conn: sqlite3.Connection, start_id: int) -> list[int]:
    chain = []
    seen: set[int] = set()
    cursor = int(start_id or 0)
    while cursor and cursor not in seen:
        chain.append(cursor)
        seen.add(cursor)
        try:
            prow = conn.execute(
                "SELECT ParentAreaID FROM AreaTable WHERE ID = ?",
                (cursor,)).fetchone()
        except sqlite3.Error:
            prow = None
        cursor = int(_col(prow, "ParentAreaID") or 0) if prow else 0
    return chain


def _flight_area_ids(conn: sqlite3.Connection, suffix: str,
                     continent_id) -> set[int] | None:
    """Resolve a TaxiNodes name suffix against AreaTable (attribution
    option (b), owner ruling Q7).

    Exact normalised name match first (ignoring a leading "The "). If
    no exact match, a unique shortest word-boundary prefix match
    ("Redridge" -> "Redridge Mountains"). Candidates are filtered to
    the node's containment when that leaves any, which drops phased
    duplicate AreaTable rows. Returns None when unresolved/ambiguous
    (transport/generic/quest-path nodes), else the candidate AreaIDs
    (usually one)."""
    target = _norm_area_name(suffix)
    if not target:
        return None
    try:
        rows = conn.execute(
            "SELECT ID, AreaName_lang, ContinentID, ParentAreaID "
            "FROM AreaTable").fetchall()
    except sqlite3.Error:
        return None
    exact = [r for r in rows if _norm_area_name(_col(r, "AreaName_lang")) == target]
    candidates = exact
    if not candidates:
        prefix = [r for r in rows
                  if _norm_area_name(_col(r, "AreaName_lang")).startswith(target + " ")]
        if not prefix:
            return None
        shortest = min(len(_norm_area_name(_col(r, "AreaName_lang"))) for r in prefix)
        candidates = [r for r in prefix
                      if len(_norm_area_name(_col(r, "AreaName_lang"))) == shortest]
        if len({_norm_area_name(_col(r, "AreaName_lang")) for r in candidates}) > 1:
            return None
    if continent_id is not None:
        same_continent = [r for r in candidates
                          if _col(r, "ContinentID") == continent_id]
        if same_continent:
            candidates = same_continent
    return {int(_col(r, "ID")) for r in candidates}


def _flight_pins(conn: sqlite3.Connection, region: tuple,
                 zone_id: int) -> tuple[list[dict], dict]:
    """Flight masters attributed by TaxiNodes Name_lang suffix resolved
    against AreaTable (option (b)); the suffix area (or its ancestor
    chain) must meet this zone's parent chain. Region-box projection
    alone is never used for membership (spike §2.2): it listed
    Ironforge on The Barrens. Unresolvable nodes are excluded and
    counted in info."""
    info = {"total_nodes": 0, "excluded_unresolved": 0}
    pins = []
    if not _has_table(conn, "TaxiNodes"):
        return pins, info
    zone_chain = set(_area_chain(conn, zone_id))
    for row in conn.execute(
            "SELECT ID, Name_lang, Pos_0, Pos_1, ContinentID "
            "FROM TaxiNodes ORDER BY ID"):
        info["total_nodes"] += 1
        name = _col(row, "Name_lang") or ""
        if ", " not in name:
            info["excluded_unresolved"] += 1
            continue
        suffix = name.rsplit(", ", 1)[1].strip()
        area_ids = _flight_area_ids(conn, suffix, _col(row, "ContinentID"))
        if not area_ids:
            info["excluded_unresolved"] += 1
            continue
        attributed = set()
        for area_id in area_ids:
            attributed.update(_area_chain(conn, area_id))
        if not (attributed & zone_chain):
            continue
        world_x, world_y = _col(row, "Pos_0"), _col(row, "Pos_1")
        if world_x is None or world_y is None:
            continue
        x_pct, y_pct = world_to_uimap_pct(region, float(world_x), float(world_y))
        if not _inside(x_pct, y_pct):
            continue
        nid = int(_col(row, "ID"))
        pins.append({
            "layer": "flight-masters", "kind": "flight master", "id": nid,
            "name": name or f"TaxiNode {nid}",
            "x_pct": x_pct, "y_pct": y_pct, "precision": "client",
            "source": "client TaxiNodes (name-suffix -> AreaTable)",
            "href": None, "point_index": 0,
        })
    return pins, info


def _poi_pins(conn: sqlite3.Connection, zone_id: int,
              region: tuple) -> list[dict]:
    pins = []
    if not _has_table(conn, "AreaPOI"):
        return pins
    try:
        rows = conn.execute(
            "SELECT ID, Name_lang, Pos_0, Pos_1 FROM AreaPOI "
            "WHERE AreaID = ? ORDER BY ID", (zone_id,)).fetchall()
    except sqlite3.Error:
        return pins
    for row in rows:
        world_x, world_y = _col(row, "Pos_0"), _col(row, "Pos_1")
        if world_x is None or world_y is None:
            continue
        x_pct, y_pct = world_to_uimap_pct(region, float(world_x), float(world_y))
        if not _inside(x_pct, y_pct):
            continue
        pid = int(_col(row, "ID"))
        pins.append({
            "layer": "pois", "kind": "POI", "id": pid,
            "name": _col(row, "Name_lang") or f"AreaPOI {pid}",
            "x_pct": x_pct, "y_pct": y_pct, "precision": "client",
            "source": "client AreaPOI (world -> UiMap frame)", "href": None,
            "point_index": 0,
        })
    return pins


def _dungeon_pins(client: sqlite3.Connection, annot: sqlite3.Connection | None,
                  uimap_id: int) -> tuple[list[dict], str | None]:
    """Returns (pins, unavailable_note). Pins are 0..1 fractions stored
    by annot:cjber, presented as zone percent."""
    if annot is None:
        return [], "dungeon entrance layer unavailable — annot:cjber is not wired (no --annot-db)"
    if not _has_table(annot, "dungeon_entrance_pins"):
        return [], "dungeon entrance layer unavailable — annot DB has no dungeon_entrance_pins table"
    pins = []
    rows = annot.execute(
        "SELECT pin_index, instances_json, x, y, source_name, source_commit, "
        "source_build FROM dungeon_entrance_pins WHERE ui_map_id = ? ORDER BY pin_index",
        (uimap_id,)).fetchall()
    for row in rows:
        instances = _json(_col(row, "instances_json")) or []
        names = []
        for inst in instances:
            try:
                mrow = client.execute(
                    "SELECT MapName_lang FROM Map WHERE ID = ?",
                    (int(inst),)).fetchone()
            except sqlite3.Error:
                mrow = None
            names.append((_col(mrow, "MapName_lang") if mrow else None)
                         or f"instance map {inst}")
        commit = _short(str(_col(row, "source_commit") or ""))
        build = _col(row, "source_build") or ""
        source = str(_col(row, "source_name") or "annot:cjber")
        if commit:
            source += f" {commit}"
        if build:
            source += f" (client {build})"
        pins.append({
            "layer": "dungeon-entrances", "kind": "dungeon entrance",
            "id": int(instances[0]) if instances else None,
            "name": ", ".join(names) or "dungeon entrance",
            "x_pct": float(_col(row, "x")) * 100.0,
            "y_pct": float(_col(row, "y")) * 100.0,
            "precision": "client", "source": source, "href": None,
            "point_index": int(_col(row, "pin_index") or 0),
        })
    return pins, None


def _service_pins(wconn: sqlite3.Connection | None,
                  econn: sqlite3.Connection | None,
                  zone_id: int, uimap_id: int) -> tuple[list[dict], list[str]]:
    """Innkeepers (world NPCs titled Innkeeper, spawned in the zone) and
    vendors (world:eglink vendor positions on this UiMap)."""
    pins: list[dict] = []
    notes: list[str] = []
    if wconn is not None and _has_table(wconn, "npcs"):
        source = world_source_label(wconn)
        for row in wconn.execute("SELECT id, name, spawns FROM npcs ORDER BY id"):
            name = _col(row, "name") or ""
            if "innkeeper" not in name.lower():
                continue
            spawns = _json(_col(row, "spawns")) or {}
            for idx, pair in enumerate(spawns.get(str(zone_id)) or []):
                try:
                    x_pct, y_pct = float(pair[0]), float(pair[1])
                except (TypeError, ValueError, IndexError):
                    continue
                nid = int(_col(row, "id"))
                pins.append({
                    "layer": "services", "kind": "innkeeper", "id": nid,
                    "name": name, "x_pct": x_pct, "y_pct": y_pct,
                    "precision": "approx", "source": source,
                    "href": f"/npcs/{nid}", "point_index": idx,
                })
    if econn is not None and _has_table(econn, "vendors"):
        source = eglink_source_label(econn)
        for row in econn.execute(
                "SELECT npc_id, name, positions_json FROM vendors ORDER BY npc_id"):
            for pos in _json(_col(row, "positions_json")) or []:
                try:
                    if int(pos.get("uiMap")) != int(uimap_id):
                        continue
                    x_pct = float(pos["mapX"]) * 100.0
                    y_pct = float(pos["mapY"]) * 100.0
                except (TypeError, ValueError, KeyError, AttributeError):
                    continue
                nid = int(_col(row, "npc_id"))
                # Link only when the NPC record exists in the world layer;
                # EG Link vendors absent there would dead-end at a 404.
                href = None
                if wconn is not None and _has_table(wconn, "npcs"):
                    try:
                        if wconn.execute(
                                "SELECT 1 FROM npcs WHERE id = ?",
                                (nid,)).fetchone() is not None:
                            href = f"/npcs/{nid}"
                    except sqlite3.Error:
                        href = None
                pins.append({
                    "layer": "services", "kind": "vendor", "id": nid,
                    "name": _col(row, "name") or f"NPC {nid}",
                    "x_pct": x_pct, "y_pct": y_pct, "precision": "approx",
                    "source": source, "href": href, "point_index": 0,
                })
    elif econn is None:
        notes.append("vendor positions unavailable — world:eglink is not wired")
    pins.sort(key=lambda p: (p["kind"], p["id"], p["point_index"]))
    return pins, notes


def _polestar_source_label(pconn: sqlite3.Connection | None) -> str:
    meta = _meta_map(pconn)
    commit = _short(meta.get("source_commit"))
    build = meta.get("target_build") or ""
    label = "world:polestar"
    if commit:
        label += f" {commit}"
    if build:
        label += f" (target {build})"
    return label


def _rare_commit(oracle: sqlite3.Connection | None,
                 rare_build: str | None) -> str:
    """ForeverDB rarenpc commit pin for display: the oracle_meta value
    written by the Slice 1 oracle build when present, else the
    committed Slice 1 manifest when its target build matches."""
    if oracle is not None and _has_table(oracle, "oracle_meta"):
        try:
            row = oracle.execute(
                "SELECT value FROM oracle_meta WHERE key = "
                "'rare_source_commit'").fetchone()
            if row is not None and row[0]:
                return str(row[0])
        except sqlite3.Error:
            pass
    try:
        from pathlib import Path as _Path
        manifest = json.loads(
            (_Path(__file__).parent / "data"
             / "rare-annotation-manifest.json").read_text(
                 encoding="utf-8"))
        if rare_build and manifest.get("target_build") == rare_build:
            return str(manifest.get("source_commit") or "")
    except (OSError, ValueError, TypeError):
        pass
    return ""


def _rare_pins(oracle: sqlite3.Connection | None,
               wconn: sqlite3.Connection | None,
               pconn: sqlite3.Connection | None,
               conn: sqlite3.Connection, zone_id: int,
               region: tuple, uimap_id: int,
               client_build: str) -> tuple[list[dict], list[dict], dict]:
    """Rare (ForeverDB rarenpc) pins for one zone (Slice 2).

    Listed set comes only from the oracle ``npcs.rare_status`` column
    (Slice 1 annotation); a missing/unbuilt/drifted layer returns the
    ``unavailable`` state, never a zero. Pins prefer world:questie
    zone-% spawns; world:polestar ``spawn`` rows are the labelled
    fallback, projected through this zone's client region and kept
    only when inside it on the matching MapID. Listed NPCs with no
    drawable spawns go to the appendix list, not the pins.
    """
    info: dict[str, Any] = {
        "state": "unavailable", "listed": 0, "drawn": 0,
        "no_spawn": 0, "rare_src": None, "rare_build": None,
        "rare_commit": "",
        "note": ("Rare status unavailable — annotation layer not "
                 "built for this build"),
    }
    if oracle is None or not _has_table(oracle, "npcs"):
        return [], [], info
    cols = set()
    try:
        for r in oracle.execute("PRAGMA table_info(npcs)"):
            try:
                cols.add(str(r[1]))
            except (TypeError, IndexError):
                cols.add(str(_col(r, "name")))
    except sqlite3.Error:
        return [], [], info
    if not {"rare_status", "rare_src", "rare_build"} <= cols:
        return [], [], info
    try:
        built = oracle.execute(
            "SELECT COUNT(*) FROM npcs WHERE rare_status IN "
            "('listed', 'not_listed')").fetchone()[0]
        if not built:
            return [], [], info
        builds = {str(r[0]) for r in oracle.execute(
            "SELECT DISTINCT rare_build FROM npcs WHERE rare_build "
            "IS NOT NULL AND rare_build <> '' AND rare_status IN "
            "('listed', 'not_listed')")}
    except sqlite3.Error:
        return [], [], info
    if client_build and builds and client_build not in builds:
        info["note"] = (
            "Rare status unavailable — annotation layer built for "
            f"{', '.join(sorted(builds))}, not this build "
            f"({client_build}); not shown as zero")
        return [], [], info
    try:
        rows = oracle.execute(
            "SELECT id, name, rare_src, rare_build FROM npcs WHERE "
            "rare_status = 'listed' AND zone = ? ORDER BY id",
            (zone_id,)).fetchall()
    except sqlite3.Error:
        return [], [], info

    # MapID for the Polestar fallback (client assignment for this UiMap).
    map_id = None
    try:
        mrow = conn.execute(
            "SELECT MapID FROM UiMapAssignment WHERE UiMapID = ? "
            "ORDER BY ID LIMIT 1", (uimap_id,)).fetchone()
        if mrow is not None and _col(mrow, "MapID") is not None:
            map_id = int(_col(mrow, "MapID"))
    except (sqlite3.Error, TypeError, ValueError):
        map_id = None

    pins: list[dict] = []
    appendix: list[dict] = []
    drawn_ids: set[int] = set()
    for row in rows:
        nid = int(_col(row, "id"))
        rare_src = _col(row, "rare_src") or "community:foreverdb"
        rare_build = _col(row, "rare_build") or ""
        commit = _rare_commit(oracle, rare_build)
        commit_short = _short(commit)
        base_source = (
            f"rare (ForeverDB rarenpc"
            + (f", commit {commit_short}" if commit_short else "")
            + f"; annotation, not client data) · {rare_src}"
            + (f" · build {rare_build}" if rare_build else ""))
        name = _col(row, "name")
        points: list[tuple[float, float]] = []
        spawn_source = ""
        spawn_count = 0
        if wconn is not None and _has_table(wconn, "npcs"):
            qname, qpoints = _spawn_points(wconn, nid, zone_id)
            if name is None:
                name = qname
            if qpoints:
                points = qpoints
                spawn_count = len(qpoints)
                spawn_source = world_source_label(wconn)
        if not points and pconn is not None and _has_table(pconn, "spawn") \
                and map_id is not None:
            ppoints: list[tuple[float, float]] = []
            try:
                for srow in pconn.execute(
                        "SELECT map, x, y FROM spawn WHERE kind = 'npc' "
                        "AND id = ? ORDER BY rowid", (nid,)):
                    if _col(srow, "map") is not None \
                            and int(_col(srow, "map")) != map_id:
                        continue
                    wx, wy = _col(srow, "x"), _col(srow, "y")
                    if wx is None or wy is None:
                        continue
                    x_pct, y_pct = world_to_uimap_pct(
                        region, float(wx), float(wy))
                    if _inside(x_pct, y_pct):
                        ppoints.append((x_pct, y_pct))
            except (sqlite3.Error, TypeError, ValueError):
                ppoints = []
            if ppoints:
                points = ppoints
                spawn_count = len(ppoints)
                spawn_source = _polestar_source_label(pconn)
        if not points:
            appendix.append({
                "id": nid, "name": name or f"NPC {nid}",
                "rare_src": rare_src, "rare_build": rare_build,
                "rare_commit": commit,
            })
            continue
        drawn_ids.add(nid)
        source = (f"{base_source} · spawns: {spawn_source} "
                  f"({spawn_count} in this zone)")
        cx = sum(p[0] for p in points) / len(points)
        cy = sum(p[1] for p in points) / len(points)
        pins.append({
            "layer": "rares", "kind": "rare NPC", "id": nid,
            "name": name or f"NPC {nid}",
            "x_pct": cx, "y_pct": cy,
            "precision": "approx", "source": source,
            "href": f"/npcs/{nid}", "point_index": 0,
            "spawn_count": spawn_count,
            "rare_status": "listed", "rare_src": rare_src,
            "rare_build": rare_build, "rare_commit": commit,
        })
    listed = len(rows)
    info.update({
        "state": "ok" if listed else "zero",
        "listed": listed, "drawn": len(drawn_ids),
        "no_spawn": len(appendix),
        "rare_src": (_col(rows[0], "rare_src") if rows else "community:foreverdb"),
        "rare_build": (_col(rows[0], "rare_build") if rows
                       else (sorted(builds)[0] if builds else None)),
        "rare_commit": _rare_commit(
            oracle, (_col(rows[0], "rare_build") if rows
                     else (sorted(builds)[0] if builds else None))),
        "note": None,
    })
    if not listed:
        info["note"] = ("0 rare NPCs listed in the ForeverDB 414 for "
                        "this zone; this is a count of the annotation, "
                        "not a claim that no rare NPCs exist")
    elif appendix:
        info["note"] = (f"{len(appendix)} listed rare NPC"
                        f"{'s' if len(appendix) != 1 else ''} with no "
                        "spawn points in the world layer for this zone "
                        "(listed below, not drawn)")
    return pins, appendix, info


def collect_zone_map(conn: sqlite3.Connection, wconn: sqlite3.Connection | None,
                     zone_id: int, *, eglink: sqlite3.Connection | None = None,
                     annot: sqlite3.Connection | None = None,
                     oracle: sqlite3.Connection | None = None,
                     polestar: sqlite3.Connection | None = None,
                     client_build: str = "1.60.1.71619") -> dict[str, Any] | None:
    """Assemble the zone-map payload, or None when the client tables are
    absent (plain-page fallback). Non-ok resolutions return a dict with
    state != "ok" and no layers."""
    resolved = resolve_zone(conn, zone_id)
    if resolved["state"] == "client_tables_missing":
        return None
    data: dict[str, Any] = {"resolved": resolved, "client_build": client_build}
    if resolved["state"] != "ok":
        data["layers"] = []
        data["gaps"] = []
        return data
    region = resolved["region"]
    uimap_id = resolved["uimap_id"]

    giver_pins, giver_info = _giver_pins(wconn, zone_id)
    ender_pins, ender_info = _ender_pins(wconn, zone_id)
    flight_pins, flight_info = _flight_pins(conn, region, zone_id)
    dungeon_pins, dungeon_note = _dungeon_pins(conn, annot, uimap_id)
    service_pins, service_notes = _service_pins(wconn, eglink, zone_id, uimap_id)
    poi_pins = _poi_pins(conn, zone_id, region)
    rare_pins, rare_appendix, rare_info = _rare_pins(
        oracle, wconn, polestar, conn, zone_id, region, uimap_id,
        client_build)

    client_source = f"client {client_build}"
    layers = []
    gaps: list[str] = []
    def add(layer_id, label, pins, provenance, note=None):
        layers.append({
            "id": layer_id, "label": label, "pins": pins,
            "total": len(pins), "provenance": provenance, "note": note,
        })

    giver_note = None
    if wconn is None:
        giver_note = "quest giver layer unavailable — world layer not wired"
    elif giver_info["total_givers"] and giver_info["givers_without_spawns"]:
        giver_note = (f"{giver_info['givers_without_spawns']} of "
                      f"{giver_info['total_givers']} distinct quest givers have no "
                      f"spawn points keyed to zone {zone_id} (not drawn)")
    add("givers", "Quest givers", giver_pins,
        f"pins: {world_source_label(wconn)} — zone % (approximate)", giver_note)

    ender_note = None
    if wconn is None:
        ender_note = "quest ender layer unavailable — world layer not wired"
    elif ender_info["total_enders"] and ender_info["enders_without_spawns"]:
        ender_note = (f"{ender_info['enders_without_spawns']} of "
                      f"{ender_info['total_enders']} distinct quest enders have no "
                      f"spawn points keyed to zone {zone_id} (not drawn)")
    add("enders", "Quest enders", ender_pins,
        f"pins: {world_source_label(wconn)} — zone % (approximate)", ender_note)

    flight_note = (
        f"attribution by TaxiNodes name-suffix resolved against "
        f"AreaTable (option b); {flight_info['excluded_unresolved']} of "
        f"{flight_info['total_nodes']} TaxiNodes excluded — suffix "
        f"unresolved or ambiguous (transport/generic/quest-path nodes). "
        f"Flight networks are faction-specific; this list does not imply "
        f"cross-faction routes.")
    if not _has_table(conn, "TaxiNodes"):
        flight_note = "no TaxiNodes table in the client export"
    add("flight-masters", "Flight masters", flight_pins,
        f"pins: {client_source} TaxiNodes (name-suffix -> AreaTable attribution)",
        flight_note)

    dungeon_prov = "pins: annot:cjber dungeon entrances (client projection)"
    dungeon_layer_note = dungeon_note
    if dungeon_note is None and not dungeon_pins:
        dungeon_layer_note = "no dungeon entrances recorded for this UiMap in annot:cjber"
    add("dungeon-entrances", "Dungeon entrances", dungeon_pins,
        dungeon_prov, dungeon_layer_note)
    if dungeon_note:
        gaps.append(dungeon_note)

    service_note = "; ".join(service_notes) if service_notes else None
    if not service_pins and service_note:
        pass
    elif not service_pins:
        service_note = "no innkeepers or vendors recorded for this zone in the wired layers"
    add("services", "Innkeepers / vendors", service_pins,
        f"pins: {world_source_label(wconn)} (innkeepers) + {eglink_source_label(eglink)} (vendors)",
        service_note)
    if service_notes and eglink is None:
        gaps.append("vendor positions unavailable — world:eglink is not wired")

    poi_note = None
    if not poi_pins:
        poi_note = ("no named POIs (AreaPOI) assigned to this zone in the client "
                    "table (AreaID match); none invented")
    add("pois", "Named POIs (AreaPOI)", poi_pins,
        f"pins: {client_source} AreaPOI (world -> UiMap frame)", poi_note)

    rare_commit_short = _short(rare_info.get("rare_commit") or "")
    if rare_info["state"] == "unavailable":
        rare_prov = ("rareness: community:foreverdb rarenpc annotation "
                     "unavailable for this build")
    else:
        rare_prov = (
            "rareness: community:foreverdb ForeverDB rarenpc"
            + (f" commit {rare_commit_short}" if rare_commit_short else "")
            + " (annotation, not client data)"
            + (f" · build {rare_info['rare_build']}"
               if rare_info.get("rare_build") else "")
            + " · pins: world:questie zone % first, "
              "world:polestar fallback (world -> UiMap frame)")
    add("rares", "Rare (ForeverDB)", rare_pins, rare_prov,
        rare_info.get("note"))
    rare_layer = layers[-1]
    rare_layer["rare_state"] = rare_info["state"]
    rare_layer["rare_listed"] = rare_info["listed"]
    rare_layer["rare_drawn"] = rare_info["drawn"]
    rare_layer["rare_no_spawn"] = rare_appendix
    rare_layer["rare_src"] = rare_info.get("rare_src")
    rare_layer["rare_build"] = rare_info.get("rare_build")
    rare_layer["rare_commit"] = rare_info.get("rare_commit") or ""

    data["layers"] = layers
    data["gaps"] = gaps
    data["total_pins"] = sum(layer["total"] for layer in layers)
    return data


def parse_pin_selection(raw: str | None) -> set[str]:
    """?pins= absent -> all layers; 'none' -> empty; else the named set."""
    if raw is None:
        return set(LAYER_IDS)
    if raw.strip() == "none":
        return set()
    return {part.strip() for part in raw.split(",") if part.strip() in LAYER_IDS}


FOCUS_KINDS = ("npc", "object", "taxi", "taxinode", "poi", "dungeon")

# layer_id -> canonical ?focus= kind for that layer's pins. The flight
# layer's canonical public key is `taxi-<TaxiNodeId>` (matching the
# TaxiNodes table it is keyed by); `taxinode-<id>` is accepted as an
# alias and normalised to the same canonical kind in parse_focus.
_LAYER_FOCUS_KIND = {
    "givers": "npc",
    "enders": "npc",
    "flight-masters": "taxinode",
    "dungeon-entrances": "dungeon",
    "services": "npc",
    "pois": "poi",
    "rares": "npc",
}


def parse_focus(raw: str | None) -> tuple[str, int | None] | None:
    """?focus=<kind>-<id> (e.g. npc-288, taxi-5). Returns (kind, id)
    or (kind, None) for a malformed id; None when absent or the kind
    is unknown. `taxi` is the canonical flight-master kind and is
    normalised to `taxinode`; `taxinode-<id>` is accepted as an alias
    and returns the same canonical kind."""
    if not raw or "-" not in raw:
        return None
    kind, _, ident = raw.partition("-")
    kind = kind.strip().lower()
    if kind not in FOCUS_KINDS:
        return None
    if kind == "taxi":
        kind = "taxinode"
    try:
        return kind, int(ident)
    except ValueError:
        return kind, None


def _chip_url(zone_id: int, current: set[str], toggle: str,
              focus_raw: str | None = None) -> str:
    new = set(current)
    if toggle in new:
        new.discard(toggle)
    else:
        new.add(toggle)
    ordered = [layer_id for layer_id in LAYER_IDS if layer_id in new]
    suffix = f"&focus={focus_raw}" if focus_raw else ""
    if not ordered:
        return f"/zones/{zone_id}?pins=none{suffix}"
    if set(ordered) == set(LAYER_IDS):
        return f"/zones/{zone_id}" + (f"?focus={focus_raw}" if focus_raw else "")
    return f"/zones/{zone_id}?pins={','.join(ordered)}{suffix}"


def _pin_shape(layer_id: str, cx: float, cy: float, scale: float) -> str:
    """SVG shape centred at (cx, cy); scale is 1 visual unit per pct-ish
    unit (layer px in art mode, pct in schematic mode)."""
    r = 13 * scale
    if layer_id == "enders":
        return (f'<polygon points="{cx:.1f},{cy - r:.1f} {cx + r:.1f},{cy:.1f} '
                f'{cx:.1f},{cy + r:.1f} {cx - r:.1f},{cy:.1f}"/>')
    if layer_id == "flight-masters":
        return (f'<polygon points="{cx:.1f},{cy - r:.1f} {cx + r:.1f},{cy + r:.1f} '
                f'{cx - r:.1f},{cy + r:.1f}"/>')
    if layer_id == "dungeon-entrances":
        return (f'<polygon points="{cx:.1f},{cy - r:.1f} {cx + r:.1f},{cy:.1f} '
                f'{cx:.1f},{cy + r:.1f} {cx - r:.1f},{cy:.1f}"/>')
    if layer_id == "rares":
        # Hexagon: distinct from every existing layer shape.
        r2 = r * 0.8660254
        return (f'<polygon points="{cx - r:.1f},{cy - r2:.1f} '
                f'{cx:.1f},{cy - r:.1f} {cx + r:.1f},{cy - r2:.1f} '
                f'{cx + r:.1f},{cy + r2:.1f} {cx:.1f},{cy + r:.1f} '
                f'{cx - r:.1f},{cy + r2:.1f}"/>')
    if layer_id == "services":
        return f'<rect x="{cx - r:.1f}" y="{cy - r:.1f}" width="{2 * r:.1f}" height="{2 * r:.1f}"/>'
    return f'<circle cx="{cx:.1f}" cy="{cy:.1f}" r="{r:.1f}"/>'


def _source_slug(source: str) -> str:
    slug = re.sub(r"[^a-z0-9]+", "-", str(source).lower()).strip("-")
    return slug or "source"


def _pin_anchor_ids(layers: list[dict]) -> dict[int, str]:
    """DOM id per pin, keyed by id(pin).

    The base id is `pin-{layer}-{id}-{point_index}`. A base id used by
    exactly one pin keeps that form unchanged (existing anchors and
    JS-off snapshots are stable for unaffected pins). When two sources
    resolve the same record to the same base id -- e.g. an innkeeper
    pin from world:questie and a vendor pin from world:eglink for the
    same NPC, both at point_index 0 -- the repeated pins get the
    pin's source slug appended (`...-{source-slug}`), and any pin
    still colliding after that (same source, same base) gets a
    trailing occurrence number. The table row id is `{anchor}-row`,
    so unique anchors make unique row ids too."""
    counts: dict[str, int] = {}
    for layer in layers:
        for pin in layer["pins"]:
            base = (f'pin-{layer["id"]}-'
                    f'{pin["id"] if pin["id"] is not None else "x"}-'
                    f'{pin["point_index"]}')
            counts[base] = counts.get(base, 0) + 1
    anchors: dict[int, str] = {}
    seen: set[str] = set()
    for layer in layers:
        for pin in layer["pins"]:
            base = (f'pin-{layer["id"]}-'
                    f'{pin["id"] if pin["id"] is not None else "x"}-'
                    f'{pin["point_index"]}')
            candidate = base
            if counts[base] > 1:
                candidate = f'{base}-{_source_slug(pin.get("source", ""))}'
            anchor = candidate
            occurrence = 1
            while anchor in seen:
                occurrence += 1
                anchor = f"{candidate}-{occurrence}"
            seen.add(anchor)
            anchors[id(pin)] = anchor
    return anchors


def render_zone_map_html(data: dict[str, Any], selected: set[str],
                         *, has_art: bool, zone_id: int,
                         focus: tuple[str, int | None] | None = None,
                         focus_raw: str | None = None,
                         art_ext: str = "png",
                         art_cropped: bool = False) -> str:
    """SSR map figure + filter chips + pin table. Works with JS off;
    the table lists every pin in the selected layers even when the
    map itself is capped. With art, a vanilla-JS pan/zoom enhancement
    (no external library) scales img+SVG as one unit; schematic mode
    has no zoom. Pin cards reuse the .notthott-tip grammar and carry
    no hover-only facts (everything is also in the pin table).

    art_cropped: the served image is already the declared layer crop
    (1002x668 style-1 / 512x512 style-4), so it fills the frame at
    100% width. Full-canvas art is scaled canvas/layer % as in v0.
    """
    resolved = data["resolved"]
    uimap_id = resolved["uimap_id"]
    layer_w, layer_h = resolved["layer"]
    zone_label = resolved.get("zone_name") or f"zone {zone_id}"
    layers = data["layers"]
    client_build = data.get("client_build") or "1.60.1.71619"

    # --- focus resolution (all layers, selected or not) ---
    anchor_by_pin = _pin_anchor_ids(layers)
    focus_kind, focus_id = focus if focus else (None, None)
    focus_matches: list[tuple[dict, dict]] = []
    if focus_kind and focus_id is not None:
        for layer in layers:
            if _LAYER_FOCUS_KIND.get(layer["id"]) != focus_kind:
                continue
            for pin in layer["pins"]:
                if pin.get("id") == focus_id:
                    focus_matches.append((layer, pin))
    focused_anchor_ids = {
        anchor_by_pin[id(pin)]
        for layer, pin in focus_matches if layer["id"] in selected
    }
    focus_note = None
    if focus_raw:
        if not focus_matches:
            focus_note = (f'No pin for {_esc(focus_raw)} on this map — '
                          'no pin with that focus id exists in any layer '
                          'for this zone.')
        elif not focused_anchor_ids:
            layer_names = ", ".join(
                layer["label"] for layer, _pin in focus_matches)
            focus_note = (f'Focused pin {_esc(focus_raw)} exists on this '
                          f'map ({_esc(layer_names)}) but that layer is '
                          'not selected by ?pins= — add the layer to '
                          '?pins= to highlight the pin and its table row.')
        else:
            _fl, fpin = focus_matches[0]
            focus_note = (f'Focused pin: {_esc(fpin["name"])} '
                          f'({_esc(fpin["kind"])}) at '
                          f'{fpin["x_pct"]:.2f}%, {fpin["y_pct"]:.2f}% '
                          f'({_esc(fpin["precision"])}; '
                          f'{_esc(fpin["source"])}).')

    # --- filter chips (plain links, SSR re-render) ---
    chips = []
    for layer in layers:
        active = layer["id"] in selected
        pressed = "true" if active else "false"
        url = _chip_url(zone_id, selected, layer["id"], focus_raw)
        if layer["id"] == "rares" and layer.get("rare_state") in (
                "ok", "zero"):
            suffix = (f' {layer.get("rare_listed", 0)} listed / '
                      f'{layer.get("rare_drawn", 0)} drawn / '
                      f'{len(layer.get("rare_no_spawn") or [])} no-spawn')
        elif layer["id"] == "rares":
            suffix = " unavailable"
        else:
            suffix = f' {layer["total"]}' if layer["total"] else " 0 (none in data)"
        chips.append(
            f'<a class="zone-chip{" on" if active else ""}" href="{_esc(url)}" '
            f'aria-pressed="{pressed}">{_esc(layer["label"])}{suffix}</a>')
    chips_html = f'<div class="zone-chips">{"".join(chips)}</div>'

    # --- pins ---
    shown_pins: list[tuple[dict, dict]] = []
    truncated_notes = []
    for layer in layers:
        if layer["id"] not in selected:
            continue
        shown = layer["pins"][:MAX_PINS_SHOWN]
        if layer["total"] > MAX_PINS_SHOWN:
            truncated_notes.append(
                f'not all pins shown: {layer["label"]} shows the first '
                f'{MAX_PINS_SHOWN} of {layer["total"]} pins on the map; '
                f'the table below lists every pin.')
        for pin in shown:
            shown_pins.append((layer, pin))

    alt_pins = "; ".join(
        f'{pin["name"]} ({pin["kind"]}) at {pin["x_pct"]:.1f}%, {pin["y_pct"]:.1f}%'
        for _layer, pin in shown_pins[:240])
    alt = (f"Map of {_esc(zone_label)} (UiMap {uimap_id}) with "
           f"{len(shown_pins)} pins shown: {alt_pins}")[:1000]

    def pin_el(layer: dict, pin: dict, cx: float, cy: float, scale: float,
               hit_r: float) -> str:
        letter, fill = _LAYER_STYLE[layer["id"]]
        if layer["id"] == "rares":
            title = (f'{pin["name"]} (rare NPC, {pin["x_pct"]:.2f}%, '
                     f'{pin["y_pct"]:.2f}%; ForeverDB)')
        else:
            title = (f'{pin["name"]} — {pin["kind"]} at {pin["x_pct"]:.2f}%, '
                     f'{pin["y_pct"]:.2f}% ({pin["precision"]}; {pin["source"]})')
        anchor_id = anchor_by_pin[id(pin)]
        is_focused = anchor_id in focused_anchor_ids
        ring = ""
        if is_focused:
            rr = 20 * scale
            ring = (f'<circle class="pin-focus-ring" cx="{cx:.1f}" cy="{cy:.1f}" '
                    f'r="{rr:.1f}" fill="none" stroke="#5eb98a" '
                    f'stroke-width="{3 * scale:.1f}" pointer-events="none"/>')
        missing = "true" if pin.get("record_missing") else "false"
        data_attrs = (
            f' data-pin-kind="{_esc(pin["kind"])}"'
            f' data-pin-name="{_esc(pin["name"])}"'
            f' data-pin-id="{pin["id"] if pin["id"] is not None else ""}"'
            f' data-pin-x="{pin["x_pct"]:.2f}" data-pin-y="{pin["y_pct"]:.2f}"'
            f' data-pin-precision="{_esc(pin["precision"])}"'
            f' data-pin-source="{_esc(pin["source"])}"'
            f' data-pin-layer="{_esc(layer["id"])}"'
            f' data-pin-missing="{missing}"'
            f' data-pin-build="{_esc(client_build)}"')
        inner = (
            f'<circle class="pin-hit" cx="{cx:.1f}" cy="{cy:.1f}" r="{hit_r:.1f}" fill="rgba(0,0,0,0)"/>'
            f'{ring}'
            f'<g class="pin-shape" fill="{fill}" stroke="#101418" stroke-width="{2 * scale:.1f}">'
            f'{_pin_shape(layer["id"], cx, cy, scale)}</g>'
            f'<text x="{cx:.1f}" y="{cy:.1f}" dy="{8 * scale:.1f}" text-anchor="middle" '
            f'font-size="{15 * scale:.1f}" font-weight="700" fill="#101418" '
            f'pointer-events="none">{letter}</text>')
        cls = "zone-pin pin-focused" if is_focused else "zone-pin"
        if pin.get("href"):
            return (f'<a class="{cls}" href="{_esc(pin["href"])}" id="{anchor_id}"{data_attrs}>'
                    f'<title>{_esc(title)}</title>{inner}</a>')
        return (f'<g class="{cls}" id="{anchor_id}" tabindex="0" '
                f'aria-label="{_esc(title)}"{data_attrs}>'
                f'<title>{_esc(title)}</title>{inner}</g>')

    controls_html = ""
    zoom_script = ""
    if has_art:
        art_url = f"/map-art/{uimap_id}.{art_ext}"
        canvas_w, canvas_h = resolved["canvas"]
        if art_cropped:
            img_style = "width:100%;height:100%;display:block"
            img_w, img_h = layer_w, layer_h
        else:
            img_w_pct = canvas_w / layer_w * 100.0
            img_style = f"width:{img_w_pct:.2f}%;height:auto;display:block"
            img_w, img_h = canvas_w, canvas_h
        svg_pins = []
        for layer, pin in shown_pins:
            px, py = pct_to_layer_px(pin["x_pct"], pin["y_pct"], layer_w, layer_h)
            # Hit diameter 68 layer-px = ~24px at a 358px-wide column
            # (390px viewport): 68 * 358/1002 = 24.3px.
            svg_pins.append(pin_el(layer, pin, px, py, 1.0, 34.0))
        figure_inner = (
            f'<div class="zone-map-frame zone-map-zoomable" style="position:relative;'
            f'aspect-ratio:{layer_w}/{layer_h};overflow:hidden;background:#181c20">'
            f'<div class="zone-zoom-inner" style="position:absolute;inset:0">'
            f'<img src="{art_url}" alt="{alt}" width="{img_w}" height="{img_h}" '
            f'style="{img_style}" loading="lazy" decoding="async">'
            f'<svg viewBox="0 0 {layer_w} {layer_h}" preserveAspectRatio="xMidYMid meet" '
            f'style="position:absolute;inset:0;width:100%;height:100%" '
            f'role="img" aria-label="{alt}">{"".join(svg_pins)}</svg></div></div>')
        art_caption = f'art: client {client_build} (display-only)'
        controls_html = (
            '<div class="zone-map-controls">'
            '<button type="button" class="zone-map-btn" data-zoom-in '
            'aria-label="Zoom in">+</button>'
            '<button type="button" class="zone-map-btn" data-zoom-out '
            'aria-label="Zoom out">−</button>'
            '<button type="button" class="zone-map-btn" data-zoom-reset '
            'aria-label="Reset zoom">Reset</button>'
            '<span class="zone-zoom-status" aria-live="polite" '
            'data-zoom-status>Zoom 100%</span>'
            '<span class="muted">Drag, pinch, wheel or double-click to '
            'pan/zoom. Arrow keys zoom/pan, Home and Escape reset.</span>'
            '</div>')
        zoom_script = _ZONE_MAP_SCRIPT
    else:
        grid_lines = []
        for tick in range(0, 101, 25):
            grid_lines.append(
                f'<line x1="{tick}" y1="0" x2="{tick}" y2="100" stroke="#3a4249"/>'
                f'<line x1="0" y1="{tick}" x2="100" y2="{tick}" stroke="#3a4249"/>')
        svg_pins = [pin_el(layer, pin, pin["x_pct"], pin["y_pct"], 0.013, 3.4)
                    for layer, pin in shown_pins]
        figure_inner = (
            f'<div class="zone-map-frame" style="position:relative;'
            f'aspect-ratio:1/1;overflow:hidden;background:#181c20">'
            f'<svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid meet" '
            f'style="position:absolute;inset:0;width:100%;height:100%" '
            f'role="img" aria-label="{alt}">{"".join(grid_lines)}{"".join(svg_pins)}</svg></div>')
        art_caption = ("map art unavailable — schematic grid (art: client "
                       f'{client_build} (display-only) not served for UiMap {uimap_id})')

    # --- provenance + layer notes ---
    # Density S2 (PAGE-DENSITY-BRIEF §3 S2): the per-layer provenance
    # token lines and the art caption stay visible in the figcaption
    # (primary path); the layer notes and truncated notes move behind
    # the pin-table disclosure below.
    prov_lines = [f"<p>{_esc(art_caption)}</p>"]
    if focus_note:
        prov_lines.append(f'<p class="zone-focus-note">{focus_note}</p>')
    note_lines = []
    for layer in layers:
        prov_lines.append(f"<p>{_esc(layer['provenance'])}</p>")
        if layer.get("note"):
            note_lines.append(f'<p class="muted">{_esc(layer["note"])}</p>')
    for note in truncated_notes:
        note_lines.append(f'<p class="muted">{_esc(note)}</p>')

    # --- pin table: every pin in the selected layers ---
    rows = []
    kind_counts: dict[str, int] = {}
    for layer in layers:
        if layer["id"] not in selected:
            continue
        for pin in layer["pins"]:
            kind_counts[pin["kind"]] = kind_counts.get(pin["kind"], 0) + 1
            anchor_id = anchor_by_pin[id(pin)]
            name = _esc(pin["name"])
            if pin.get("href"):
                name_cell = (f'<a href="{_esc(pin["href"])}" id="{anchor_id}-row">{name}</a>')
            else:
                name_cell = f'<span id="{anchor_id}-row">{name}</span>'
            row_class = ' class="pin-focused-row"' if anchor_id in focused_anchor_ids else ""
            rows.append(
                f'<tr{row_class}><td>{name_cell} ({_esc(pin["kind"])})'
                f'<br><span class="muted">#{pin["id"] if pin["id"] is not None else "—"}</span></td>'
                f'<td>{_esc(layer["id"])}</td>'
                f'<td>{pin["x_pct"]:.2f}, {pin["y_pct"]:.2f}</td>'
                f'<td>{_esc(pin["precision"])}</td>'
                f'<td>{_esc(pin["source"])}</td></tr>')
    if rows:
        table_html = (
            '<div class="area-tablewrap"><table class="zone-pin-table">'
            '<caption>Every pin on this map (name, kind, zone-percent '
            'coordinates, source layer) — the no-JS equivalent of the map.</caption>'
            '<thead><tr><th>Name (kind)</th><th>Layer</th><th>Zone % (x, y)</th>'
            '<th>Precision</th><th>Source</th></tr></thead>'
            f'<tbody>{"".join(rows)}</tbody></table></div>')
    else:
        table_html = ('<p class="muted">No pins in the selected layers for '
                      'this zone.</p>')

    # --- pin count line + disclosure (Density S2) ---
    # Counts are computed from the rendered table rows above (after the
    # layer filter), never typed: kinds with 0 pins are omitted, ties
    # keep first-appearance order. The table and the layer notes move
    # behind one closed disclosure; the honest no-pins empty state
    # stays visible when there are no rows.
    if kind_counts:
        ordered_kinds = sorted(kind_counts.items(), key=lambda kv: -kv[1])
        count_parts = " · ".join(
            f"{count} {_esc(kind)}{'' if count == 1 else 's'}"
            for kind, count in ordered_kinds)
        count_text = f"{len(rows)} pins — {count_parts}"
    else:
        count_text = "0 pins"
    count_html = f'<p class="zone-pin-counts">{count_text}</p>'
    notes_html = "".join(note_lines)
    if rows:
        details_html = (
            '<details><summary>Full pin table and map provenance</summary>'
            f'{notes_html}{table_html}</details>')
        after_map_html = f"{count_html}{details_html}"
    else:
        after_map_html = f"{count_html}{table_html}"
        if notes_html:
            after_map_html += (
                '<details><summary>Full pin table and map provenance</summary>'
                f'{notes_html}</details>')

    # --- rare appendix: listed NPCs with no drawable spawns (no-JS) ---
    appendix_html = ""
    if "rares" in selected:
        for layer in layers:
            if layer["id"] != "rares":
                continue
            entries = layer.get("rare_no_spawn") or []
            if not entries:
                break
            items = []
            for entry in entries:
                commit_short = _short(entry.get("rare_commit") or "")
                label = ("rare (ForeverDB rarenpc"
                         + (f", commit {commit_short}"
                            if commit_short else "")
                         + "; annotation, not client data) · "
                         + str(entry.get("rare_src")
                               or "community:foreverdb")
                         + (f" · build {entry['rare_build']}"
                            if entry.get("rare_build") else ""))
                items.append(
                    f'<li><a href="/npcs/{entry["id"]}">'
                    f'{_esc(entry["name"])}</a> '
                    f'<span class="muted">#{entry["id"]} — '
                    f'listed, no spawn points in the world layer '
                    f'for this zone (not drawn); {_esc(label)}</span></li>')
            appendix_html = (
                '<div class="zone-rare-appendix">'
                '<h3>Rare (ForeverDB) — listed with no spawn points</h3>'
                '<p class="muted">Listed in the ForeverDB rarenpc '
                'annotation but with no spawn points in the wired '
                'world layers for this zone. They appear here, not '
                'as pins and not as zero.</p>'
                f'<ul>{"".join(items)}</ul></div>')
            break

    pin_card_script = _ZONE_PIN_CARD_SCRIPT
    return (
        '<section class="zone-map"><h2>Map</h2>'
        f'<figure style="margin:0">{figure_inner}'
        f'<figcaption>{"".join(prov_lines)}</figcaption></figure>'
        f'{controls_html}{chips_html}{after_map_html}{appendix_html}'
        f'{zoom_script}{pin_card_script}</section>')


_ZONE_MAP_SCRIPT = """
<script>
(function () {
  var section = document.currentScript.closest('.zone-map');
  var frame = section.querySelector('.zone-map-frame');
  var inner = section.querySelector('.zone-zoom-inner');
  var status = section.querySelector('[data-zoom-status]');
  if (!frame || !inner) return;
  var scale = 1, tx = 0, ty = 0, dragged = false;
  function clampPan() {
    var w = frame.clientWidth, h = frame.clientHeight;
    tx = Math.min(0, Math.max(w - w * scale, tx));
    ty = Math.min(0, Math.max(h - h * scale, ty));
  }
  function apply() {
    clampPan();
    inner.style.transform = 'translate(' + tx + 'px,' + ty + 'px) scale(' + scale + ')';
    if (status) status.textContent = 'Zoom ' + Math.round(scale * 100) + '%';
  }
  function zoomAt(factor, cx, cy) {
    var rect = frame.getBoundingClientRect();
    var px = cx == null ? rect.left + rect.width / 2 : cx;
    var py = cy == null ? rect.top + rect.height / 2 : cy;
    var next = Math.min(4, Math.max(1, scale * factor));
    if (next === scale) return;
    var lx = px - rect.left, ly = py - rect.top;
    tx = lx - (lx - tx) * (next / scale);
    ty = ly - (ly - ty) * (next / scale);
    scale = next;
    if (scale === 1) { tx = 0; ty = 0; }
    apply();
  }
  function reset() { scale = 1; tx = 0; ty = 0; apply(); }
  var pointers = new Map(), pinchDist = 0, lastX = 0, lastY = 0, moved = false;
  frame.addEventListener('pointerdown', function (e) {
    pointers.set(e.pointerId, {x: e.clientX, y: e.clientY});
    frame.setPointerCapture(e.pointerId);
    lastX = e.clientX; lastY = e.clientY; moved = false;
    if (pointers.size === 2) {
      var pts = Array.from(pointers.values());
      pinchDist = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
    }
  });
  frame.addEventListener('pointermove', function (e) {
    if (!pointers.has(e.pointerId)) return;
    pointers.set(e.pointerId, {x: e.clientX, y: e.clientY});
    if (pointers.size === 2) {
      var pts = Array.from(pointers.values());
      var d = Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y);
      if (pinchDist > 0) zoomAt(d / pinchDist, (pts[0].x + pts[1].x) / 2, (pts[0].y + pts[1].y) / 2);
      pinchDist = d; moved = true; return;
    }
    var dx = e.clientX - lastX, dy = e.clientY - lastY;
    if (Math.abs(dx) + Math.abs(dy) > 2) moved = true;
    if (moved && scale > 1) { tx += dx; ty += dy; apply(); }
    lastX = e.clientX; lastY = e.clientY;
  });
  function endPointer(e) {
    if (moved) { dragged = true; setTimeout(function () { dragged = false; }, 0); }
    pointers.delete(e.pointerId); pinchDist = 0;
  }
  frame.addEventListener('pointerup', endPointer);
  frame.addEventListener('pointercancel', endPointer);
  frame.addEventListener('wheel', function (e) {
    e.preventDefault();
    zoomAt(e.deltaY < 0 ? 1.15 : 1 / 1.15, e.clientX, e.clientY);
  }, {passive: false});
  frame.addEventListener('dblclick', function (e) {
    if (scale > 1) reset(); else zoomAt(2.5, e.clientX, e.clientY);
  });
  section.querySelector('[data-zoom-in]').addEventListener('click', function () { zoomAt(1.5); });
  section.querySelector('[data-zoom-out]').addEventListener('click', function () { zoomAt(1 / 1.5); });
  section.querySelector('[data-zoom-reset]').addEventListener('click', reset);
  section.addEventListener('keydown', function (e) {
    var step = Math.max(frame.clientWidth, frame.clientHeight) * 0.15;
    if (e.key === 'Escape') { reset(); }
    else if (e.key === '+' || e.key === '=') { zoomAt(1.5); }
    else if (e.key === '-' || e.key === '_') { zoomAt(1 / 1.5); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); zoomAt(1.25); }
    else if (e.key === 'ArrowDown') { e.preventDefault(); zoomAt(1 / 1.25); }
    else if (e.key === 'ArrowLeft') { tx += step; apply(); }
    else if (e.key === 'ArrowRight') { tx -= step; apply(); }
    else if (e.key === 'Home') { e.preventDefault(); reset(); }
  });
  var focused = section.querySelector('.pin-focused');
  if (focused) {
    focused.addEventListener('click', function () {
      setTimeout(function () { focused.focus({preventScroll: true}); }, 0);
    });
  }
  window.__zoneMapDragged = function () { return dragged; };
  apply();
})();
</script>
"""

_ZONE_PIN_CARD_SCRIPT = """
<script>
(function () {
  var section = document.currentScript.closest('.zone-map');
  initPinCards(section);
  function initPinCards(scope) {
    var tip = document.createElement('div');
    tip.className = 'notthott-tip zone-pin-card';
    tip.id = 'zone-pin-card';
    tip.setAttribute('role', 'tooltip');
    tip.hidden = true;
    document.body.appendChild(tip);
    var current = null;
    function el(tag, cls, text) {
      var n = document.createElement(tag);
      if (cls) n.className = cls;
      if (text != null) n.textContent = text;
      return n;
    }
    function hide() {
      if (current) current.removeAttribute('aria-describedby');
      current = null; tip.hidden = true;
    }
    function position(anchor) {
      var rect = anchor.getBoundingClientRect();
      var w = tip.offsetWidth, h = tip.offsetHeight;
      var left = Math.min(Math.max(8, rect.left), Math.max(8, window.innerWidth - w - 8));
      var top = rect.bottom + 8;
      if (top + h > window.innerHeight - 8) top = rect.top - h - 8;
      if (top < 8) top = 8;
      tip.style.left = left + 'px'; tip.style.top = top + 'px';
    }
    function show(anchor) {
      var d = anchor.dataset;
      tip.textContent = '';
      tip.appendChild(el('div', 'nt-kind', (d.pinKind || '') + (d.pinId ? ' \\u00b7 ' + d.pinId : '')));
      tip.appendChild(el('div', 'nt-name', d.pinName || 'Pin'));
      if (d.pinMissing === 'true') {
        tip.appendChild(el('div', 'nt-missing', 'Not available in this build'));
      }
      tip.appendChild(el('div', 'nt-fact', 'Layer: ' + (d.pinLayer || '')));
      tip.appendChild(el('div', 'nt-fact', 'Zone %: ' + d.pinX + ', ' + d.pinY));
      tip.appendChild(el('div', 'nt-fact', 'Precision: ' + (d.pinPrecision || '')));
      var prov = el('div', 'nt-prov', (d.pinSource || '') + ' \\u00b7 Data: Notthott \\u00b7 WoW: Forever ' + (d.pinBuild || ''));
      tip.appendChild(prov);
      tip.hidden = false;
      anchor.setAttribute('aria-describedby', tip.id);
      current = anchor;
      position(anchor);
    }
    function onFocus(e) {
      var pin = e.target.closest ? e.target.closest('.zone-pin') : null;
      if (pin) show(pin);
    }
    scope.addEventListener('focusin', onFocus);
    scope.addEventListener('focus', onFocus, true);
    scope.addEventListener('focusout', function (e) {
      if (current && !scope.contains(e.relatedTarget)) hide();
    });
    scope.addEventListener('mouseover', function (e) {
      var pin = e.target.closest('.zone-pin');
      if (pin && !(window.__zoneMapDragged && window.__zoneMapDragged())) show(pin);
    });
    scope.addEventListener('mouseout', function (e) {
      var pin = e.target.closest('.zone-pin');
      if (pin && current === pin && document.activeElement !== pin) hide();
    });
    scope.addEventListener('click', function (e) {
      var pin = e.target.closest('.zone-pin');
      if (!pin) return;
      if (window.__zoneMapDragged && window.__zoneMapDragged()) { e.preventDefault(); return; }
      if (pin.tagName.toLowerCase() === 'a' && current !== pin) {
        e.preventDefault(); show(pin); return;
      }
      if (pin.tagName.toLowerCase() === 'g') { e.preventDefault(); show(pin); }
    }, true);
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') hide();
    });
    window.addEventListener('resize', function () { if (current) position(current); });
  }
})();
</script>
"""


def render_zone_state_html(resolved: dict[str, Any]) -> str:
    """Honest state block for zones with no map (1585-style ids,
    quest-sort categories, areas without a UiMap assignment)."""
    state = resolved.get("state")
    zone_id = resolved.get("zone_id")
    if state == "area_not_in_client_table":
        return (f'<p><code>area_not_in_client_table</code>: area {zone_id} is '
                'referenced by the world layer but is absent from the client '
                'AreaTable, so it has no client zone map. The quests and '
                'records below are listed as recorded.</p>')
    if state == "quest_sort":
        name = resolved.get("zone_name") or f"quest sort {abs(int(zone_id or 0))}"
        return (f'<p>No map: this is a quest-sort category ({_esc(name)}), '
                'not a place. The quests below are listed as recorded.</p>')
    if state == "no_uimap":
        return (f'<p>No map: area {zone_id} exists in the client AreaTable '
                'but has no UiMapAssignment, so there is no zone art or '
                'projection for it. The quests below are listed as recorded.</p>')
    return ""


# --- Per-record spawn mini-maps (Maps v1 Card C) ---------------------------
#
# Reuses the zone figure/pan-zoom component on /npcs/{id} and
# /objects/{id}, sourcing pins from world-layer npcs.spawns /
# objects.spawns (zone-% keyed by AreaTable ID, approx-labelled).
# One map per spawn zone group: zones resolving to the same UiMap are
# one group; the group with the most points is mapped and every other
# zone is named with its count in a note. Records with no spawns get
# the explicit no-spawn state, never an empty figure.

def _record_spawn_points(wconn: sqlite3.Connection | None, kind: str,
                         ident: int) -> tuple[str | None, dict[int, list[tuple[float, float]]], bool]:
    """(name, {zone_id: [(x_pct, y_pct), ...]}, row_present) from the
    world layer. Empty dict when the row has no (valid) spawn points."""
    table = "npcs" if kind == "npc" else "objects"
    if wconn is None or not _has_table(wconn, table):
        return None, {}, False
    row = wconn.execute(
        f"SELECT name, spawns FROM {table} WHERE id = ?", (ident,)).fetchone()
    if row is None:
        return None, {}, False
    by_zone: dict[int, list[tuple[float, float]]] = {}
    spawns = _json(_col(row, "spawns")) or {}
    if isinstance(spawns, dict):
        for key, pairs in spawns.items():
            try:
                zone_id = int(key)
            except (TypeError, ValueError):
                continue
            points = []
            for pair in pairs or []:
                try:
                    points.append((float(pair[0]), float(pair[1])))
                except (TypeError, ValueError, IndexError):
                    continue
            if points:
                by_zone[zone_id] = points
    return _col(row, "name"), by_zone, True


def collect_record_map(conn: sqlite3.Connection,
                       wconn: sqlite3.Connection | None,
                       kind: str, ident: int, *,
                       client_build: str = "1.60.1.71619") -> dict[str, Any]:
    """Assemble the per-record spawn-map payload for one NPC/object.

    state is one of: "ok" (primary group has a UiMap; pins drawn),
    "no_spawns" (world row present/absent with zero spawn points),
    "world_missing" (no world layer wired, so nothing can be claimed),
    or a resolve_zone state ("no_uimap" / "area_not_in_client_table" /
    "quest_sort" / "client_tables_missing") for the primary group when
    its zone has no map. Zones resolving to the same UiMap form one
    group; the largest group wins (ties: lowest zone id)."""
    if kind not in ("npc", "object"):
        raise ValueError(f"unknown record kind {kind!r}")
    data: dict[str, Any] = {
        "state": "no_spawns", "kind": kind, "id": ident,
        "kind_label": "NPC" if kind == "npc" else "Object",
        "client_build": client_build, "name": None,
        "total_points": 0, "zones": [], "groups": [], "pins": [],
        "primary": None, "resolved": None,
        "source": world_source_label(wconn),
        "world_wired": wconn is not None and _has_table(
            wconn, "npcs" if kind == "npc" else "objects"),
    }
    if not data["world_wired"]:
        data["state"] = "world_missing"
        return data
    name, by_zone, row_present = _record_spawn_points(wconn, kind, ident)
    data["name"] = name
    data["row_present"] = row_present
    data["total_points"] = sum(len(p) for p in by_zone.values())
    if not by_zone:
        return data

    zone_entries = []
    groups: dict[tuple, dict[str, Any]] = {}
    for zone_id in sorted(by_zone):
        resolved = resolve_zone(conn, zone_id)
        entry = {
            "zone_id": zone_id,
            "zone_name": resolved.get("zone_name"),
            "count": len(by_zone[zone_id]),
            "uimap_id": resolved.get("uimap_id") if resolved["state"] == "ok" else None,
            "uimap_name": resolved.get("uimap_name") if resolved["state"] == "ok" else None,
            "state": resolved["state"],
            "resolved": resolved,
        }
        zone_entries.append(entry)
        key = (("uimap", entry["uimap_id"]) if entry["uimap_id"] is not None
               else ("zone", zone_id))
        group = groups.setdefault(key, {
            "key": key, "uimap_id": entry["uimap_id"],
            "uimap_name": entry["uimap_name"],
            "state": resolved["state"], "resolved": resolved,
            "zones": [], "count": 0,
        })
        group["zones"].append(entry)
        group["count"] += entry["count"]
    data["zones"] = zone_entries
    ordered = sorted(groups.values(),
                     key=lambda g: (-g["count"], min(z["zone_id"] for z in g["zones"])))
    data["groups"] = ordered
    primary = ordered[0]
    data["primary"] = primary
    data["resolved"] = primary["resolved"]
    data["state"] = "ok" if primary["state"] == "ok" else primary["state"]

    pins = []
    for entry in sorted(primary["zones"], key=lambda z: z["zone_id"]):
        for idx, (x_pct, y_pct) in enumerate(by_zone[entry["zone_id"]]):
            pins.append({
                "layer": "spawns",
                "kind": "spawn point" if kind == "npc" else "spawn point",
                "id": ident, "name": name or f"{data['kind_label']} {ident}",
                "x_pct": x_pct, "y_pct": y_pct, "precision": "approx",
                "source": data["source"], "href": None,
                "point_index": len(pins),
                "zone_id": entry["zone_id"],
                "zone_name": entry["zone_name"],
                "zone_point_index": idx,
            })
    data["pins"] = pins
    return data


def _zone_count_label(entry: dict[str, Any]) -> str:
    name = entry.get("zone_name")
    label = f"{name} (zone {entry['zone_id']})" if name else f"zone {entry['zone_id']} (name not resolved)"
    count = entry["count"]
    return f"{label} — {count} point" + ("" if count == 1 else "s")


def render_record_map_html(data: dict[str, Any], *, has_art: bool,
                           focus: tuple[str, int | None] | None = None,
                           focus_raw: str | None = None,
                           art_ext: str = "png",
                           art_cropped: bool = False) -> str:
    """SSR spawn mini-map for one NPC/object record: figure + pin table,
    pan/zoom only with art (same controls/script as zone pages). Works
    with JS off; the table lists every pin on the mapped UiMap."""
    client_build = data.get("client_build") or "1.60.1.71619"
    kind = data["kind"]
    ident = data["id"]
    prov_source = (f"pins: {_esc(data.get('source') or 'world:questie')} "
                   f"— zone % (approximate)")
    focus_focus_kind, focus_id = focus if focus else (None, None)
    focus_matched = bool(focus_focus_kind == kind and focus_id == ident
                         and data.get("pins"))
    focus_note = None
    if focus_raw:
        if focus_matched:
            focus_note = (f'Focused pin: {_esc(focus_raw)} matches this '
                          f'record — all {len(data["pins"])} spawn '
                          'point(s) on this map are highlighted.')
        else:
            focus_note = (f'No pin for {_esc(focus_raw)} on this map — '
                          f'no spawn pin with that focus id exists for this '
                          f'{_esc(data.get("kind_label") or kind)} record.')

    state = data["state"]
    if state == "world_missing":
        inner_note = ('<p>Spawn map unavailable — the world layer is not '
                      'wired, so no spawn points can be shown for this '
                      'record.</p>')
        return (f'<section class="zone-map record-map"><h2>Spawn map</h2>'
                f'{inner_note}'
                + (f'<p class="zone-focus-note">{focus_note}</p>' if focus_note else "")
                + f'<p>{prov_source}</p></section>')
    if state == "no_spawns":
        return (f'<section class="zone-map record-map"><h2>Spawn map</h2>'
                '<p>No spawn points in the world layer for this record.</p>'
                + (f'<p class="zone-focus-note">{focus_note}</p>' if focus_note else "")
                + f'<p>{prov_source}</p></section>')
    if state != "ok":
        resolved = data.get("resolved") or {"state": state}
        state_html = render_zone_state_html(resolved)
        counts = "; ".join(_zone_count_label(z) for z in data.get("zones") or [])
        return (f'<section class="zone-map record-map"><h2>Spawn map</h2>'
                f'{state_html}'
                f'<p class="muted">Spawn counts by zone: {_esc(counts)}.</p>'
                + (f'<p class="zone-focus-note">{focus_note}</p>' if focus_note else "")
                + f'<p>{prov_source}</p></section>')

    resolved = data["resolved"]
    primary = data["primary"]
    uimap_id = resolved["uimap_id"]
    layer_w, layer_w_h = resolved["layer"]
    layer_h = layer_w_h
    primary_zones = primary["zones"]
    if len(primary_zones) == 1:
        zone_label = primary_zones[0].get("zone_name") or f"zone {primary_zones[0]['zone_id']}"
    else:
        zone_label = ", ".join(
            z.get("zone_name") or f"zone {z['zone_id']}" for z in primary_zones)
    name = data.get("name") or f"{data['kind_label']} {ident}"

    # Multi-group corrected note: other zones/groups not on this UiMap.
    other_lines = []
    for group in data["groups"]:
        if group is primary:
            continue
        for entry in group["zones"]:
            other_lines.append(_zone_count_label(entry))
    multi_note = None
    if other_lines:
        multi_note = ('This record also has spawn points in other zones, '
                      'not shown on this map: ' + "; ".join(other_lines) +
                      '. The map above shows the zone group with the most '
                      f'points ({len(data["pins"])} points).')

    layer = {"id": "spawns", "label": "Spawn points", "pins": data["pins"],
             "total": len(data["pins"])}
    anchor_by_pin = _pin_anchor_ids([layer])
    focused = focus_matched

    def pin_el(pin: dict, cx: float, cy: float, scale: float, hit_r: float) -> str:
        letter, fill = _LAYER_STYLE["spawns"]
        title = (f'{pin["name"]} — spawn point at {pin["x_pct"]:.2f}%, '
                 f'{pin["y_pct"]:.2f}% ({pin["precision"]}; {pin["source"]})')
        anchor_id = anchor_by_pin[id(pin)]
        ring = ""
        if focused:
            rr = 20 * scale
            ring = (f'<circle class="pin-focus-ring" cx="{cx:.1f}" cy="{cy:.1f}" '
                    f'r="{rr:.1f}" fill="none" stroke="#5eb98a" '
                    f'stroke-width="{3 * scale:.1f}" pointer-events="none"/>')
        data_attrs = (
            f' data-pin-kind="{_esc(pin["kind"])}"'
            f' data-pin-name="{_esc(pin["name"])}"'
            f' data-pin-id="{pin["id"]}"'
            f' data-pin-x="{pin["x_pct"]:.2f}" data-pin-y="{pin["y_pct"]:.2f}"'
            f' data-pin-precision="{_esc(pin["precision"])}"'
            f' data-pin-source="{_esc(pin["source"])}"'
            f' data-pin-layer="spawns"'
            f' data-pin-missing="false"'
            f' data-pin-build="{_esc(client_build)}"')
        inner = (
            f'<circle class="pin-hit" cx="{cx:.1f}" cy="{cy:.1f}" r="{hit_r:.1f}" fill="rgba(0,0,0,0)"/>'
            f'{ring}'
            f'<g class="pin-shape" fill="{fill}" stroke="#101418" stroke-width="{2 * scale:.1f}">'
            f'{_pin_shape("spawns", cx, cy, scale)}</g>'
            f'<text x="{cx:.1f}" y="{cy:.1f}" dy="{8 * scale:.1f}" text-anchor="middle" '
            f'font-size="{15 * scale:.1f}" font-weight="700" fill="#101418" '
            f'pointer-events="none">{letter}</text>')
        cls = "zone-pin pin-focused" if focused else "zone-pin"
        return (f'<g class="{cls}" id="{anchor_id}" tabindex="0" '
                f'aria-label="{_esc(title)}"{data_attrs}>'
                f'<title>{_esc(title)}</title>{inner}</g>')

    shown_pins = data["pins"][:MAX_PINS_SHOWN]
    truncated_note = None
    if len(data["pins"]) > MAX_PINS_SHOWN:
        truncated_note = (
            f'not all pins shown: this map shows the first '
            f'{MAX_PINS_SHOWN} of {len(data["pins"])} spawn points; '
            'the table below lists every pin.')
    alt_pins = "; ".join(
        f'{p["name"]} spawn point at {p["x_pct"]:.1f}%, {p["y_pct"]:.1f}%'
        for p in shown_pins[:240])
    alt = (f"Map of {_esc(zone_label)} (UiMap {uimap_id}) with "
           f"{len(shown_pins)} spawn points for {_esc(name)}: {alt_pins}")[:1000]

    controls_html = ""
    zoom_script = ""
    if has_art:
        art_url = f"/map-art/{uimap_id}.{art_ext}"
        canvas_w, canvas_h = resolved["canvas"]
        if art_cropped:
            img_style = "width:100%;height:100%;display:block"
            img_w, img_h = layer_w, layer_h
        else:
            img_w_pct = canvas_w / layer_w * 100.0
            img_style = f"width:{img_w_pct:.2f}%;height:auto;display:block"
            img_w, img_h = canvas_w, canvas_h
        svg_pins = []
        for pin in shown_pins:
            px, py = pct_to_layer_px(pin["x_pct"], pin["y_pct"], layer_w, layer_h)
            svg_pins.append(pin_el(pin, px, py, 1.0, 34.0))
        figure_inner = (
            f'<div class="zone-map-frame zone-map-zoomable" style="position:relative;'
            f'aspect-ratio:{layer_w}/{layer_h};overflow:hidden;background:#181c20">'
            f'<div class="zone-zoom-inner" style="position:absolute;inset:0">'
            f'<img src="{art_url}" alt="{alt}" width="{img_w}" height="{img_h}" '
            f'style="{img_style}" loading="lazy" decoding="async">'
            f'<svg viewBox="0 0 {layer_w} {layer_h}" preserveAspectRatio="xMidYMid meet" '
            f'style="position:absolute;inset:0;width:100%;height:100%" '
            f'role="img" aria-label="{alt}">{"".join(svg_pins)}</svg></div></div>')
        art_caption = f'art: client {client_build} (display-only)'
        controls_html = (
            '<div class="zone-map-controls">'
            '<button type="button" class="zone-map-btn" data-zoom-in '
            'aria-label="Zoom in">+</button>'
            '<button type="button" class="zone-map-btn" data-zoom-out '
            'aria-label="Zoom out">−</button>'
            '<button type="button" class="zone-map-btn" data-zoom-reset '
            'aria-label="Reset zoom">Reset</button>'
            '<span class="zone-zoom-status" aria-live="polite" '
            'data-zoom-status>Zoom 100%</span>'
            '<span class="muted">Drag, pinch, wheel or double-click to '
            'pan/zoom. Arrow keys zoom/pan, Home and Escape reset.</span>'
            '</div>')
        zoom_script = _ZONE_MAP_SCRIPT
    else:
        grid_lines = []
        for tick in range(0, 101, 25):
            grid_lines.append(
                f'<line x1="{tick}" y1="0" x2="{tick}" y2="100" stroke="#3a4249"/>'
                f'<line x1="0" y1="{tick}" x2="100" y2="100" stroke="#3a4249"/>')
        svg_pins = [pin_el(pin, pin["x_pct"], pin["y_pct"], 0.013, 3.4)
                    for pin in shown_pins]
        figure_inner = (
            f'<div class="zone-map-frame" style="position:relative;'
            f'aspect-ratio:1/1;overflow:hidden;background:#181c20">'
            f'<svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid meet" '
            f'style="position:absolute;inset:0;width:100%;height:100%" '
            f'role="img" aria-label="{alt}">{"".join(grid_lines)}{"".join(svg_pins)}</svg></div>')
        art_caption = ("map art unavailable — schematic grid (art: client "
                       f'{client_build} (display-only) not served for UiMap {uimap_id})')

    prov_lines = [f"<p>{_esc(art_caption)}</p>"]
    prov_lines.append(f"<p>{prov_source}</p>")
    if focus_note:
        prov_lines.append(f'<p class="zone-focus-note">{focus_note}</p>')
    if multi_note:
        prov_lines.append(f'<p class="muted">{_esc(multi_note)}</p>')
    if truncated_note:
        prov_lines.append(f'<p class="muted">{_esc(truncated_note)}</p>')

    rows = []
    for pin in data["pins"]:
        anchor_id = anchor_by_pin[id(pin)]
        row_class = ' class="pin-focused-row"' if focused else ""
        zone_cell = _esc(pin.get("zone_name") or f"zone {pin.get('zone_id')}")
        rows.append(
            f'<tr{row_class}><td><span id="{anchor_id}-row">'
            f'{_esc(pin["name"])} (spawn point)</span>'
            f'<br><span class="muted">#{pin["id"]} · point '
            f'{pin["zone_point_index"] + 1} in {zone_cell}</span></td>'
            f'<td>{pin["x_pct"]:.2f}, {pin["y_pct"]:.2f}</td>'
            f'<td>{_esc(pin["precision"])}</td>'
            f'<td>{_esc(pin["source"])}</td></tr>')
    table_html = (
        '<div class="area-tablewrap"><table class="zone-pin-table">'
        '<caption>Every spawn point on this map (name, zone-percent '
        'coordinates) — the no-JS equivalent of the map.</caption>'
        '<thead><tr><th>Name (kind)</th><th>Zone % (x, y)</th>'
        '<th>Precision</th><th>Source</th></tr></thead>'
        f'<tbody>{"".join(rows)}</tbody></table></div>')

    return (
        '<section class="zone-map record-map"><h2>Spawn map</h2>'
        f'<figure style="margin:0">{figure_inner}'
        f'<figcaption>{"".join(prov_lines)}</figcaption></figure>'
        f'{controls_html}{table_html}'
        f'{zoom_script}{_ZONE_PIN_CARD_SCRIPT}</section>')
