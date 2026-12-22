"""Zone map v0: client zone art (sidecar) + layered SSR pins + pin table.

Implements MAPS-AND-GRAPHICS-BRIEF.md §3.1/§6-v0 with the owner pin-layer
ruling (Q9): quest givers + flight masters + dungeon entrances +
innkeepers/vendors + named POIs (AreaPOI) where the data allows.

Frame (proven by MAP-ART-SPIKE.md §2): WoW zone-map percent is rotated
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
  region-box containment alone never assigns a point to a zone).

Pure stdlib. Every connection is read-only and optional layers degrade
to an explicit layer-tagged absence, never an invented pin.
"""

from __future__ import annotations

import json
import sqlite3
from html import escape
from typing import Any

# Map (SVG) cap per layer; the pin table always lists every pin.
MAX_PINS_SHOWN = 120

LAYER_DEFS = (
    ("givers", "Quest givers"),
    ("flight-masters", "Flight masters"),
    ("dungeon-entrances", "Dungeon entrances"),
    ("services", "Innkeepers / vendors"),
    ("pois", "Named POIs (AreaPOI)"),
)
LAYER_IDS = tuple(layer_id for layer_id, _ in LAYER_DEFS)

# layer_id -> (letter, fill). Shape is also varied in the SVG so colour
# is never the only cue.
_LAYER_STYLE = {
    "givers": ("G", "#2fbf71"),
    "flight-masters": ("F", "#f2c14e"),
    "dungeon-entrances": ("D", "#c792ea"),
    "services": ("S", "#5aa9e6"),
    "pois": ("P", "#e06c75"),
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


def _giver_pins(wconn: sqlite3.Connection | None,
                zone_id: int) -> tuple[list[dict], dict]:
    info = {"total_givers": 0, "givers_without_spawns": 0}
    if wconn is None or not _has_table(wconn, "quests"):
        return [], info
    source = world_source_label(wconn)
    giver_ids: set[int] = set()
    for row in wconn.execute(
            "SELECT giver_npcs FROM quests WHERE zone = ?", (zone_id,)):
        for gid in _json(_col(row, "giver_npcs")) or []:
            try:
                giver_ids.add(int(gid))
            except (TypeError, ValueError):
                continue
    info["total_givers"] = len(giver_ids)
    pins = []
    for gid in sorted(giver_ids):
        name, points = _spawn_points(wconn, gid, zone_id)
        if not points:
            info["givers_without_spawns"] += 1
            continue
        for idx, (x_pct, y_pct) in enumerate(points):
            pins.append({
                "layer": "givers", "kind": "quest giver", "id": gid,
                "name": name or f"NPC {gid}", "x_pct": x_pct, "y_pct": y_pct,
                "precision": "approx", "source": source,
                "href": f"/npcs/{gid}", "point_index": idx,
            })
    return pins, info


def _flight_pins(conn: sqlite3.Connection, region: tuple) -> list[dict]:
    pins = []
    if not _has_table(conn, "TaxiNodes"):
        return pins
    for row in conn.execute(
            "SELECT ID, Name_lang, Pos_0, Pos_1 FROM TaxiNodes ORDER BY ID"):
        world_x, world_y = _col(row, "Pos_0"), _col(row, "Pos_1")
        if world_x is None or world_y is None:
            continue
        x_pct, y_pct = world_to_uimap_pct(region, float(world_x), float(world_y))
        if not _inside(x_pct, y_pct):
            continue
        nid = int(_col(row, "ID"))
        pins.append({
            "layer": "flight-masters", "kind": "flight master", "id": nid,
            "name": _col(row, "Name_lang") or f"TaxiNode {nid}",
            "x_pct": x_pct, "y_pct": y_pct, "precision": "client",
            "source": "client TaxiNodes (world -> UiMap frame)", "href": None,
            "point_index": 0,
        })
    return pins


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


def collect_zone_map(conn: sqlite3.Connection, wconn: sqlite3.Connection | None,
                     zone_id: int, *, eglink: sqlite3.Connection | None = None,
                     annot: sqlite3.Connection | None = None,
                     client_build: str = "1.60.1.71542") -> dict[str, Any] | None:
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
    flight_pins = _flight_pins(conn, region)
    dungeon_pins, dungeon_note = _dungeon_pins(conn, annot, uimap_id)
    service_pins, service_notes = _service_pins(wconn, eglink, zone_id, uimap_id)
    poi_pins = _poi_pins(conn, zone_id, region)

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

    flight_note = None
    if not flight_pins:
        flight_note = "no flight masters (TaxiNodes) project inside this zone's UiMap region"
    add("flight-masters", "Flight masters", flight_pins,
        f"pins: {client_source} TaxiNodes (world -> UiMap frame)", flight_note)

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


def _chip_url(zone_id: int, current: set[str], toggle: str) -> str:
    new = set(current)
    if toggle in new:
        new.discard(toggle)
    else:
        new.add(toggle)
    ordered = [layer_id for layer_id in LAYER_IDS if layer_id in new]
    if not ordered:
        return f"/zones/{zone_id}?pins=none"
    if set(ordered) == set(LAYER_IDS):
        return f"/zones/{zone_id}"
    return f"/zones/{zone_id}?pins={','.join(ordered)}"


def _pin_shape(layer_id: str, cx: float, cy: float, scale: float) -> str:
    """SVG shape centred at (cx, cy); scale is 1 visual unit per pct-ish
    unit (layer px in art mode, pct in schematic mode)."""
    r = 13 * scale
    if layer_id == "flight-masters":
        return (f'<polygon points="{cx:.1f},{cy - r:.1f} {cx + r:.1f},{cy + r:.1f} '
                f'{cx - r:.1f},{cy + r:.1f}"/>')
    if layer_id == "dungeon-entrances":
        return (f'<polygon points="{cx:.1f},{cy - r:.1f} {cx + r:.1f},{cy:.1f} '
                f'{cx:.1f},{cy + r:.1f} {cx - r:.1f},{cy:.1f}"/>')
    if layer_id == "services":
        return f'<rect x="{cx - r:.1f}" y="{cy - r:.1f}" width="{2 * r:.1f}" height="{2 * r:.1f}"/>'
    return f'<circle cx="{cx:.1f}" cy="{cy:.1f}" r="{r:.1f}"/>'


def render_zone_map_html(data: dict[str, Any], selected: set[str],
                         *, has_art: bool, zone_id: int) -> str:
    """SSR map figure + filter chips + pin table. Works with JS off;
    the table lists every pin in the selected layers even when the
    map itself is capped."""
    resolved = data["resolved"]
    uimap_id = resolved["uimap_id"]
    layer_w, layer_h = resolved["layer"]
    zone_label = resolved.get("zone_name") or f"zone {zone_id}"
    layers = data["layers"]

    # --- filter chips (plain links, SSR re-render) ---
    chips = []
    for layer in layers:
        active = layer["id"] in selected
        pressed = "true" if active else "false"
        url = _chip_url(zone_id, selected, layer["id"])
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

    def pin_el(layer: dict, pin: dict, cx: float, cy: float, scale: float) -> str:
        letter, fill = _LAYER_STYLE[layer["id"]]
        title = (f'{pin["name"]} — {pin["kind"]} at {pin["x_pct"]:.2f}%, '
                 f'{pin["y_pct"]:.2f}% ({pin["precision"]}; {pin["source"]})')
        anchor_id = (f'pin-{layer["id"]}-{pin["id"] if pin["id"] is not None else "x"}'
                     f'-{pin["point_index"]}')
        hit_r = 30 * scale
        inner = (
            f'<circle cx="{cx:.1f}" cy="{cy:.1f}" r="{hit_r:.1f}" fill="rgba(0,0,0,0)"/>'
            f'<g fill="{fill}" stroke="#101418" stroke-width="{2 * scale:.1f}">'
            f'{_pin_shape(layer["id"], cx, cy, scale)}</g>'
            f'<text x="{cx:.1f}" y="{cy:.1f}" dy="{8 * scale:.1f}" text-anchor="middle" '
            f'font-size="{15 * scale:.1f}" font-weight="700" fill="#101418" '
            f'pointer-events="none">{letter}</text>')
        if pin.get("href"):
            return (f'<a href="{_esc(pin["href"])}" id="{anchor_id}">'
                    f'<title>{_esc(title)}</title>{inner}</a>')
        return f'<g id="{anchor_id}"><title>{_esc(title)}</title>{inner}</g>'

    if has_art:
        art_url = f"/map-art/{uimap_id}.png"
        canvas_w, canvas_h = resolved["canvas"]
        # Frame aspect = declared layer; img is the full tile canvas
        # (style 1: 1024x768 with right/bottom padding), scaled so the
        # layer crop fills the frame exactly and padding is clipped.
        img_w_pct = canvas_w / layer_w * 100.0
        svg_pins = []
        for layer, pin in shown_pins:
            px, py = pct_to_layer_px(pin["x_pct"], pin["y_pct"], layer_w, layer_h)
            svg_pins.append(pin_el(layer, pin, px, py, 1.0))
        figure_inner = (
            f'<div class="zone-map-frame" style="position:relative;'
            f'aspect-ratio:{layer_w}/{layer_h};overflow:hidden;background:#181c20">'
            f'<img src="{art_url}" alt="{alt}" width="{canvas_w}" height="{canvas_h}" '
            f'style="width:{img_w_pct:.2f}%;height:auto;display:block" loading="lazy" decoding="async">'
            f'<svg viewBox="0 0 {layer_w} {layer_h}" preserveAspectRatio="xMidYMid meet" '
            f'style="position:absolute;inset:0;width:100%;height:100%" '
            f'role="img" aria-label="{alt}">{"".join(svg_pins)}</svg></div>')
        art_caption = f'art: client {data["client_build"]} (display-only)'
    else:
        grid_lines = []
        for tick in range(0, 101, 25):
            grid_lines.append(
                f'<line x1="{tick}" y1="0" x2="{tick}" y2="100" stroke="#3a4249"/>'
                f'<line x1="0" y1="{tick}" x2="100" y2="{tick}" stroke="#3a4249"/>')
        svg_pins = [pin_el(layer, pin, pin["x_pct"], pin["y_pct"], 0.013)
                    for layer, pin in shown_pins]
        figure_inner = (
            f'<div class="zone-map-frame" style="position:relative;'
            f'aspect-ratio:1/1;overflow:hidden;background:#181c20">'
            f'<svg viewBox="0 0 100 100" preserveAspectRatio="xMidYMid meet" '
            f'style="position:absolute;inset:0;width:100%;height:100%" '
            f'role="img" aria-label="{alt}">{"".join(grid_lines)}{"".join(svg_pins)}</svg></div>')
        art_caption = ("map art unavailable — schematic grid (art: client "
                       f'{data["client_build"]} (display-only) not served for UiMap {uimap_id})')

    # --- provenance + layer notes ---
    prov_lines = [f"<p>{_esc(art_caption)}</p>"]
    for layer in layers:
        prov_lines.append(f"<p>{_esc(layer['provenance'])}</p>")
        if layer.get("note"):
            prov_lines.append(f'<p class="muted">{_esc(layer["note"])}</p>')
    for note in truncated_notes:
        prov_lines.append(f'<p class="muted">{_esc(note)}</p>')

    # --- pin table: every pin in the selected layers ---
    rows = []
    for layer in layers:
        if layer["id"] not in selected:
            continue
        for pin in layer["pins"]:
            anchor_id = (f'pin-{layer["id"]}-{pin["id"] if pin["id"] is not None else "x"}'
                         f'-{pin["point_index"]}')
            name = _esc(pin["name"])
            if pin.get("href"):
                name_cell = (f'<a href="{_esc(pin["href"])}" id="{anchor_id}-row">{name}</a>')
            else:
                name_cell = f'<span id="{anchor_id}-row">{name}</span>'
            rows.append(
                f'<tr><td>{name_cell} ({_esc(pin["kind"])})'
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

    return (
        '<section class="zone-map"><h2>Map</h2>'
        f'<figure style="margin:0">{figure_inner}'
        f'<figcaption>{"".join(prov_lines)}</figcaption></figure>'
        f'{chips_html}{table_html}</section>')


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
