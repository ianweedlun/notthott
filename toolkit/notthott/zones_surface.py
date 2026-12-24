"""Zones surface handlers and co-located zone record/candidate helpers."""

from __future__ import annotations

import sqlite3

from . import quest_guide, schema, zone_levels_surface, zone_map
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def _zone_candidates(
    conn: sqlite3.Connection, query: str, limit: int
) -> list[tuple[str | None, int]]:
    """Zone candidates from the client AreaTable, same tier ORDER BY.

    Zones live in the client export (``AreaTable`` — the same layer the
    ``/zones`` index and ``/zones/{id}`` pages read), not in the world DB,
    which has no zones table. Cap-before-merge: the SQL is limited to
    ``limit`` after ordering by exact ID, exact name, prefix, then ID, so
    a best-tier zone cannot be crowded out by lower-ID substring matches
    before merge_search_rows. Returns [] when the client table (or its
    name column) is absent, mirroring ``_dungeon_candidates``.
    """
    from . import server as _srv

    query = query.strip()
    if not query or not _srv._has_table(conn, "AreaTable"):
        return []
    like = f"%{query}%"
    prefix = f"{query}%"
    try:
        return [
            (row["name"], int(row["id"]))
            for row in conn.execute(
                """
                SELECT COALESCE(AreaName_lang, '') AS name, ID AS id
                FROM AreaTable
                WHERE AreaName_lang LIKE ? OR CAST(ID AS TEXT) = ?
                ORDER BY
                  (CAST(ID AS TEXT) = ?) DESC,
                  (lower(COALESCE(AreaName_lang, '')) = lower(?)) DESC,
                  (COALESCE(AreaName_lang, '') LIKE ?) DESC,
                  ID
                LIMIT ?
                """,
                (like, query, query, query, prefix, limit),
            )
        ]
    except sqlite3.Error:
        return []


def _zone_record(
    conn: sqlite3.Connection,
    zone_id: int,
    *,
    oracle: sqlite3.Connection | None = None,
) -> dict | None:
    """Canonical zone record for GET /api/v1/zones/{id}, or None on 503s.

    Mirrors ``_faction_record``'s shape (``schema._base`` build/hotfix
    pin, ``fields``/``missing``/``provenance``/``gaps``) over client data
    only: identity comes from the same ``zone_map.resolve_zone`` the
    ``/zones/{id}`` HTML page uses (AreaTable, QuestSort fallback for
    negative ids, UiMapAssignment), plus the proven ``Map.AreaTableID``
    dungeon join. The HTML page's world-layer quest/pin layers are not
    embedded here; they stay on the HTML surface. Returns None only when
    the client read itself fails (absent tables/columns), which the
    handler surfaces as 503; an unknown id returns the explicit
    ``not_available`` record (``zone_not_found``) for a 404.
    """
    try:
        meta = schema.meta(conn)
    except sqlite3.Error:
        meta = {}
    try:
        resolved = zone_map.resolve_zone(conn, zone_id)
    except sqlite3.Error:
        return None
    state = resolved.get("state")
    if state == "client_tables_missing":
        return None
    if state == "area_not_in_client_table":
        return schema._not_found("zone", zone_id, meta, "zone_not_found")
    name = resolved.get("zone_name") or None
    fields: dict = {
        "name": name,
        "state": state,
        "uimap_id": resolved.get("uimap_id"),
        "uimap_name": resolved.get("uimap_name"),
        "assignment_area_id": resolved.get("assignment_area_id"),
    }
    provenance = {
        "name": schema._prov("client:AreaTable.AreaName_lang", meta),
        "uimap_id": schema._prov("client:UiMapAssignment.UiMapID", meta),
        "uimap_name": schema._prov("client:UiMap.Name_lang", meta),
        "assignment_area_id": schema._prov(
            "client:UiMapAssignment.AreaID", meta),
    }
    missing: list[str] = []
    gaps: list[str] = []
    if name is None:
        missing.append("name")
        gaps.append("zone_name_missing")
    if state == "quest_sort":
        # Negative QuestSort categories are not places: named, no map.
        provenance["name"] = schema._prov(
            "client:QuestSort.SortName_lang", meta)
        missing.append("uimap_id")
        gaps.append("quest_sort_category_has_no_map")
    elif state == "no_uimap":
        missing.append("uimap_id")
        gaps.append("no_uimap_assignment")
    try:
        fields["dungeons"] = schema.dungeons_for_zone(conn, zone_id)
    except sqlite3.Error:
        fields["dungeons"] = []
        missing.append("dungeons")
        gaps.append("dungeons_unavailable")
    provenance["dungeons"] = schema._prov("client:Map.AreaTableID", meta)
    level_range_val: dict | None = None
    include_level_range = state in ("ok", "no_uimap")
    if include_level_range:
        lr_info = zone_levels_surface.get_zone_level_range(
            oracle, zone_id, client_build=meta.get("build_version")
        )
        if lr_info["state"] == "available":
            level_range_val = dict(lr_info["level_range"])
            level_range_val["conflicts"] = list(lr_info.get("conflicts") or [])
        elif lr_info["state"] == "not_derivable":
            missing.append("level_range")
            gaps.append("zone_level_not_derivable")
        else:
            gaps.append("zone_level_layer_unavailable")
    rec = schema._base("zone", zone_id, meta)
    rec.update({
        "availability": "available" if not missing and not gaps else "partial",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    if include_level_range:
        rec["level_range"] = level_range_val
    return rec


def handle_zone_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    try:
        zone_id = int(raw_id)
    except ValueError:
        h._send_html(400, _srv._html_page("Bad request", "<p>Invalid zone ID.</p>"))
        return
    wconn = h._open_world() if h.world_db else None
    if wconn is None:
        h._send_html(
            503,
            _srv._html_page("Unavailable", "<p>World layer unavailable (world_unavailable).</p>"),
        )
        return
    extra_conns = []
    try:
        quests = quest_guide.zone_quests(wconn, zone_id)
        try:
            zone_dungeons = schema.dungeons_for_zone(conn, zone_id)
        except sqlite3.Error:
            zone_dungeons = []
        if zone_dungeons:
            _zitems = ""
            for d in zone_dungeons:
                _zname = _srv._qescape(d["name"] or f"Map {d['id']}")
                _ztype = _srv._qescape(d["instance_type"] or "type not recorded")
                _zitems += (
                    f'<li><a href="/dungeons/{d["id"]}">{_zname}</a> '
                    f'<span class="muted">({_ztype} · MapID {d["id"]})</span></li>'
                )
            zone_dungeons_html = f"<h2>Dungeons in this zone</h2><ul>{_zitems}</ul>"
        else:
            zone_dungeons_html = (
                "<h2>Dungeons</h2><p class=\"muted\">No dungeon page records this "
                "zone in the client Map table (AreaTableID); "
                '<a href="/dungeons">browse all dungeons</a>.</p>'
            )
        build_version = (
            schema.meta(conn).get("build_version") if schema.meta(conn) else None
        ) or "1.60.1.71619"
        map_data = None
        oconn = None
        try:
            econn = h._open_layer(h.eglink_db)
            aconn = h._open_layer(h.annot_db)
            # Rare layer (Slice 2): oracle carries the
            # Slice 1 rare_status annotation; polestar is
            # the labelled spawn fallback. Absent either,
            # the layer renders its unavailable state.
            oconn = h._open_oracle() if h.oracle_db else None
            pconn = h._open_layer(h.polestar_db)
            for layer_conn in (econn, aconn, oconn, pconn):
                if layer_conn is not None:
                    extra_conns.append(layer_conn)
            map_data = zone_map.collect_zone_map(
                conn,
                wconn,
                zone_id,
                eglink=econn,
                annot=aconn,
                oracle=oconn,
                polestar=pconn,
                client_build=build_version,
            )
        except (sqlite3.Error, TypeError, ValueError, KeyError):
            map_data = None
        if map_data is None:
            # Client zone tables absent: pre-map plain page.
            zone_body = quest_guide.render_zone_html(
                zone_id, quests, dungeons_html=zone_dungeons_html
            )
            status = 200
        else:
            resolved = map_data["resolved"]
            state = resolved["state"]
            if state == "area_not_in_client_table":
                # World-referenced but absent from AreaTable
                # (1585 precedent): explicit state, not a bare 404.
                state_html = zone_map.render_zone_state_html(resolved)
                zone_body = quest_guide.render_zone_html(
                    zone_id,
                    quests,
                    state_html=state_html,
                    dungeons_html=zone_dungeons_html,
                )
                status = 200
            elif state in ("quest_sort", "no_uimap"):
                state_html = zone_map.render_zone_state_html(resolved)
                level_range_html = ""
                if state == "no_uimap":
                    lr_info = zone_levels_surface.get_zone_level_range(
                        oconn, zone_id, client_build=build_version
                    )
                    level_range_html = zone_levels_surface.render_zone_level_html(lr_info)
                zone_body = quest_guide.render_zone_html(
                    zone_id,
                    quests,
                    zone_name=resolved.get("zone_name"),
                    state_html=state_html,
                    dungeons_html=zone_dungeons_html,
                    level_range_html=level_range_html,
                )
                status = 200
            elif state == "ok":
                selected = zone_map.parse_pin_selection(
                    ctx.qs["pins"][0] if ctx.qs.get("pins") else None
                )
                focus_raw = ctx.qs["focus"][0] if ctx.qs.get("focus") else None
                art_file = h._map_art_file(resolved["uimap_id"])
                has_art = art_file is not None
                art_ext = art_file.suffix.lstrip(".") if art_file else "png"
                art_cropped = (
                    has_art
                    and h._image_size(art_file) == tuple(resolved["layer"])
                )
                map_html = zone_map.render_zone_map_html(
                    map_data,
                    selected,
                    has_art=has_art,
                    zone_id=zone_id,
                    focus=zone_map.parse_focus(focus_raw),
                    focus_raw=focus_raw,
                    art_ext=art_ext,
                    art_cropped=art_cropped,
                )
                lr_info = zone_levels_surface.get_zone_level_range(
                    oconn, zone_id, client_build=build_version
                )
                level_range_html = zone_levels_surface.render_zone_level_html(lr_info)
                zone_body = quest_guide.render_zone_html(
                    zone_id,
                    quests,
                    zone_name=resolved.get("zone_name"),
                    map_html=map_html,
                    dungeons_html=zone_dungeons_html,
                    level_range_html=level_range_html,
                )
                status = 200
            else:
                zone_body = quest_guide.render_zone_html(
                    zone_id, quests, dungeons_html=zone_dungeons_html
                )
                status = 200
            if state == "area_not_in_client_table" and not quests:
                # No world content either: genuinely unknown zone.
                try:
                    world_refs = wconn.execute(
                        "SELECT (SELECT COUNT(*) FROM quests WHERE zone = ?) + "
                        "(SELECT COUNT(*) FROM npcs WHERE zone = ?) + "
                        "(SELECT COUNT(*) FROM objects WHERE zone = ?)",
                        (zone_id, zone_id, zone_id),
                    ).fetchone()[0]
                except sqlite3.Error:
                    world_refs = 0
                # Spawn-JSON keys also reference areas.
                if not world_refs:
                    for tbl in ("npcs", "objects"):
                        try:
                            hit = wconn.execute(
                                f"SELECT COUNT(*) FROM {tbl} WHERE spawns LIKE ?",
                                (f'"{zone_id}":%',),
                            ).fetchone()[0]
                        except sqlite3.Error:
                            hit = 0
                        if hit:
                            world_refs = hit
                            break
                if not world_refs:
                    h._send_html(
                        404,
                        _srv._html_page(
                            "Not found",
                            f"<p>Unknown zone {zone_id}: not in the client "
                            "AreaTable/QuestSort and no world-layer records "
                            "reference it.</p>",
                        ),
                    )
                    return
    finally:
        for layer_conn in extra_conns:
            layer_conn.close()
        wconn.close()
    h._send_html(
        status,
        _srv._html_page(
            f"zone {zone_id}",
            zone_body,
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
        ),
    )
