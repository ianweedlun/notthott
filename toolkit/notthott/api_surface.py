"""/api/v1/* JSON surface handlers."""

from __future__ import annotations

import sqlite3

from . import manifest, releases
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def handle_api_reputation(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    rep_oconn = h._open_oracle() if h.oracle_db else None
    try:
        rep_data = _srv._reputation_data(conn, rep_oconn) if rep_oconn is not None else None
        if rep_data is None:
            h._send_json({"error": h._layer_unavailable_code()}, 503)
            return
        rep_params, rep_errors, rep_codes = _srv._rep_parse_params(ctx.qs, rep_data)
        if rep_errors:
            h._send_json({"error": rep_codes[0], "detail": rep_errors[0]}, 400)
            return
        _all_rows = _srv._rep_apply(rep_data, rep_params)
        _total = len(_all_rows)
        _pages = -(-_total // rep_params["page_size"]) if _total else 0
        _start = (rep_params["page"] - 1) * rep_params["page_size"]
        _page_rows = _all_rows[_start:_start + rep_params["page_size"]]
        payload: dict = {
            "view": rep_params["view"],
            "total": _total,
            "page": rep_params["page"],
            "page_size": rep_params["page_size"],
            "pages": _pages,
            "rows": _page_rows,
        }
        if not rep_params["filtered"]:
            # Global scope counts only on the unfiltered list;
            # a filtered total must not carry stale globals.
            payload["counts"] = dict(rep_data["counts"])
        h._send_json(payload)
    finally:
        if rep_oconn is not None:
            rep_oconn.close()


def handle_api_factions(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    segments = ctx.path.rstrip("/").split("/")
    if len(segments) not in (5, 6) or (len(segments) == 6 and segments[-1] != "quests"):
        h._send_json({"error": "not_found"}, 404)
        return
    ident = _srv._parse_path_id(segments[4])
    if ident is None:
        h._send_json({"error": "invalid_id"}, 400)
        return
    fac_oconn = h._open_oracle() if h.oracle_db else None
    try:
        fac_data = _srv._reputation_data(conn, fac_oconn) if fac_oconn is not None else None
        if fac_data is None:
            h._send_json({"error": h._layer_unavailable_code()}, 503)
            return
        if not any(f["id"] == ident for f in fac_data["factions"]):
            h._send_json(_srv._faction_record(fac_data, ident), 404)
            return
        if len(segments) == 6:
            _fpage, _fsize, _ferrors, _fcodes = _srv._rep_page_params(ctx.qs)
            if _ferrors:
                h._send_json({"error": _fcodes[0], "detail": _ferrors[0]}, 400)
                return
            _all_q = _srv._rep_faction_quests(fac_data, ident)
            _ftotal = len(_all_q)
            _fpages = -(-_ftotal // _fsize) if _ftotal else 0
            _fstart = (_fpage - 1) * _fsize
            h._send_json({
                "faction_id": ident,
                "total": _ftotal,
                "page": _fpage,
                "page_size": _fsize,
                "pages": _fpages,
                "rows": _all_q[_fstart:_fstart + _fsize],
            })
            return
        h._send_json(_srv._faction_record(fac_data, ident))
    finally:
        if fac_oconn is not None:
            fac_oconn.close()


def handle_api_search(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    query = h._one(ctx.qs, "q")
    if not query.strip():
        h._send_json({"error": "query_required"}, 400)
        return
    try:
        limit = int(h._one(ctx.qs, "limit", "20"))
    except ValueError:
        h._send_json({"error": "invalid_limit"}, 400)
        return
    if limit < 1:
        h._send_json(
            {"error": "limit_out_of_range", "min": 1, "max": _srv.MAX_RESULTS},
            400,
        )
        return
    if limit > _srv.MAX_RESULTS:
        h._send_json(
            {"error": "limit_exceeds_max", "max": _srv.MAX_RESULTS},
            400,
        )
        return
    wconn = h._open_world() if h.world_db else None
    if h.world_db and wconn is None:
        h._send_json({"error": "world_unavailable"}, 503)
        return
    oconn = h._open_oracle() if h.oracle_db else None
    try:
        rows = _srv._merged_search_rows(conn, query, limit, ctx.fts_conn, wconn, oconn)
        total = _srv._merged_search_total(conn, query, ctx.fts_conn, wconn, oconn)
    except sqlite3.Error:
        if wconn is not None:
            wconn.close()
        if oconn is not None:
            oconn.close()
        h._send_json({"error": "world_unavailable"}, 503)
        return
    if wconn is not None:
        wconn.close()
    if oconn is not None:
        oconn.close()
    h._send_json(
        {
            "query": query,
            "limit": limit,
            "count": len(rows),
            # Honest counts: `count` is the capped page, `total` is
            # every matching record in the export, `capped` says the
            # cap actually cut the result set. No paging is added.
            "total": total,
            "capped": total > len(rows),
            "results": _srv._search_row_fields(conn, rows),
        }
    )


def handle_api_coverage(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    cov_wconn = h._open_world() if h.world_db else None
    cov_oconn = h._open_oracle() if h.oracle_db else None
    try:
        h._send_json(
            _srv._coverage_report(
                conn,
                cov_oconn if cov_oconn is not None else cov_wconn,
                cov_wconn,
                oracle_available=cov_oconn is not None,
                icons_enabled=bool(h.icons_dir),
                models_dir=getattr(h, "models_dir", ""),
                code=getattr(h, "code_sha", None),
            )
        )
    finally:
        if cov_wconn is not None:
            cov_wconn.close()
        if cov_oconn is not None:
            cov_oconn.close()


def handle_api_manifest(ctx: RequestContext) -> None:
    from . import diff_surface

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    manifest_wconn = h._open_world() if h.world_db else None
    manifest_oconn = h._open_oracle() if h.oracle_db else None
    oracle_pin = None
    if manifest_oconn is not None:
        try:
            _ometa = {
                r["key"]: r["value"]
                for r in manifest_oconn.execute("SELECT key, value FROM oracle_meta")
            }
            oracle_pin = {
                "rules_version": _ometa.get("rules_version"),
                "generated_at": _ometa.get("generated_at"),
            }
        except Exception:
            oracle_pin = {"rules_version": None, "generated_at": None}
    try:
        rel_releases = getattr(h, "release_releases", None)
        served_check = None
        current = releases.current_release(rel_releases)
        if current is not None:
            served_check, _pin_reasons, _pin_build = (
                diff_surface._release_served_check(h, conn, current)
            )
        h._send_json(
            manifest.build_manifest(
                conn,
                code=getattr(h, "code_sha", None),
                world_available=manifest_wconn is not None,
                api_available=False,
                oracle_available=manifest_oconn is not None,
                oracle=oracle_pin,
                release=diff_surface.release_manifest_block(
                    rel_releases,
                    getattr(h, "diff_db", ""),
                    diff_surface._effective_diff_policy(h),
                    getattr(h, "diff_sha", None),
                    served_check=served_check,
                ),
            )
        )
    finally:
        if manifest_wconn is not None:
            manifest_wconn.close()
        if manifest_oconn is not None:
            manifest_oconn.close()


def handle_api_ask(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    query = h._one(ctx.qs, "q")
    if not query.strip():
        h._send_json({"error": "query_required"}, 400)
        return
    ask_wconn = h._open_world() if h.world_db else None
    ask_oconn = h._open_oracle() if h.oracle_db else None
    from . import diff_surface
    ask_diff_store, _ = diff_surface._open_diff_store(h)
    try:
        ask_payload = _srv._ask_view(conn, query, ask_wconn, ask_oconn, diff_store=ask_diff_store)
    finally:
        if ask_wconn is not None:
            ask_wconn.close()
        if ask_oconn is not None:
            ask_oconn.close()
        if ask_diff_store is not None:
            ask_diff_store.close()
    h._send_json(ask_payload)


def handle_api_browse_list(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    _list_kind = "quest" if ctx.path.rstrip("/") == "/api/v1/quests" else "item"
    _wconn = h._open_world() if h.world_db else None
    _layer_conn = h._open_oracle() if h.oracle_db else _wconn
    try:
        _browse_conn = _srv._index_conn_for(_list_kind, conn, _layer_conn, _wconn)
        if _browse_conn is None:
            h._send_json({"error": h._layer_unavailable_code()}, 503)
            return
        _spec = _srv._browse_spec(_list_kind, _browse_conn, conn)
        _values, _page, _per_page, _errors = _srv._parse_browse_params(_spec, ctx.qs)
        if _errors:
            h._send_json({"error": "invalid_filters", "errors": _errors}, 400)
            return
        _rows, _total, _unavail = _srv._browse_query(
            _list_kind, _browse_conn, conn, _spec, _values, _page, _per_page
        )
        if _unavail or _total is None:
            h._send_json({"error": "unavailable"}, 503)
            return
        _last_page = max(1, -(-_total // _per_page))
        if _page > _last_page:
            h._send_json(
                {"error": "page_not_found", "page": _page, "last_page": _last_page, "total": _total},
                404,
            )
            return
        _plural = _srv.INDEX_PLURALS[_list_kind]
        _results = []
        for _row in _rows:
            _hit = {
                "id": _row["id"],
                "name": _row["name"] or None,
                "path": f"/{_plural}/{_row['id']}",
                "detail": _row["detail"],
            }
            for _k, _v in _row.items():
                if _k not in _hit:
                    _hit[_k] = _v
            _results.append(_hit)
        h._send_json({
            "kind": _list_kind,
            "filters": _values,
            "page": _page,
            "page_size": _per_page,
            "total": _total,
            "pages": _last_page,
            "count": len(_results),
            "results": _results,
        })
    finally:
        if _wconn is not None:
            _wconn.close()
        if _layer_conn is not None and _layer_conn is not _wconn:
            _layer_conn.close()


def handle_api_item_or_spell(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    kind = "item" if ctx.path.startswith("/api/v1/items/") else "spell"
    ident = _srv._parse_path_id(ctx.path.rsplit("/", 1)[1])
    if ident is None:
        h._send_json({"error": "invalid_id"}, 400)
        return
    rec = h._detail_record(conn, kind, ident)
    status = 404 if rec["availability"] == "not_available" else 200
    h._send_json(rec, status)


def handle_api_quest(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    ident = _srv._parse_path_id(ctx.path.rstrip("/").rsplit("/", 1)[1])
    if ident is None:
        h._send_json({"error": "invalid_id"}, 400)
        return
    rec = h._quest_record(conn, ident)
    if rec is None:
        h._send_json({"error": h._layer_unavailable_code()}, 503)
        return
    status = 404 if rec["availability"] == "not_available" else 200
    h._send_json(rec, status)


def handle_api_npc_or_object(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    kind = "npc" if ctx.path.startswith("/api/v1/npcs/") else "object"
    ident = _srv._parse_path_id(ctx.path.rstrip("/").rsplit("/", 1)[1])
    if ident is None:
        h._send_json({"error": "invalid_id"}, 400)
        return
    rec = h._world_record(conn, kind, ident)
    if rec is None:
        h._send_json({"error": h._layer_unavailable_code()}, 503)
        return
    status = 404 if rec["availability"] == "not_available" else 200
    h._send_json(rec, status)


def handle_api_dungeon(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    ident = 0 if raw_id == "0" else _srv._parse_path_id(raw_id)
    if ident is None:
        h._send_json({"error": "invalid_id"}, 400)
        return
    rec = h._world_record(conn, "dungeon", ident)
    if rec is None:
        h._send_json({"error": "world_unavailable"}, 503)
        return
    status = 404 if rec["availability"] == "not_available" else 200
    h._send_json(rec, status)


def handle_api_zone(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    ident = _srv._parse_path_id(ctx.path.rstrip("/").rsplit("/", 1)[1])
    if ident is None:
        h._send_json({"error": "invalid_id"}, 400)
        return
    oconn = h._open_oracle() if h.oracle_db else None
    try:
        rec = _srv._zone_record(conn, ident, oracle=oconn)
    finally:
        if oconn is not None:
            oconn.close()
    if rec is None:
        h._send_json({"error": "unavailable"}, 503)
        return
    status = 404 if rec["availability"] == "not_available" else 200
    h._send_json(rec, status)


def handle_api_item_set(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    ident = _srv._parse_path_id(ctx.path.rstrip("/").rsplit("/", 1)[1])
    if ident is None:
        h._send_json({"error": "invalid_id"}, 400)
        return
    rec = h._item_set_record(conn, ident)
    if rec is None:
        h._send_json({"error": "unavailable"}, 503)
        return
    status = 404 if rec["availability"] == "not_available" else 200
    h._send_json(rec, status)


def handle_api_not_found(ctx: RequestContext) -> None:
    ctx.handler._send_json({"error": "not_found"}, 404)
