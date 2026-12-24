"""Reputation index and faction detail HTML surface handlers."""

from __future__ import annotations

from html import escape

from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def handle_reputation_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    rep_oconn = h._open_oracle() if h.oracle_db else None
    try:
        rep_data = _srv._reputation_data(conn, rep_oconn) if rep_oconn is not None else None
        if rep_data is None:
            rep_body = _srv._reputation_html(None)
            h._send_html(
                200,
                _srv._html_page(
                    "Reputation",
                    rep_body,
                    drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
                    icons_enabled=bool(h.icons_dir),
                ),
            )
            return
        rep_params, rep_errors, _rep_codes = _srv._rep_parse_params(ctx.qs, rep_data)
        if rep_errors:
            _err_items = "".join(f"<li>{escape(e)}</li>" for e in rep_errors)
            _err_body = (
                '<div class="wrap-wide"><h1 style="margin-top:20px">'
                'Invalid filters</h1><p>These filter values could not be '
                'applied to the reputation index:</p><ul>' + _err_items + '</ul>'
                '<p><a class="t" href="/reputation">Clear the filters</a></p></div>'
            )
            h._send_html(
                400,
                _srv._html_page(
                    "Invalid filters",
                    _err_body,
                    drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
                    icons_enabled=bool(h.icons_dir),
                ),
            )
            return
        _all_rows = _srv._rep_apply(rep_data, rep_params)
        _total = len(_all_rows)
        _pages = -(-_total // rep_params["page_size"]) if _total else 0
        _start = (rep_params["page"] - 1) * rep_params["page_size"]
        _page_rows = _all_rows[_start:_start + rep_params["page_size"]]
        rep_body = _srv._reputation_html(rep_data, rep_params, _page_rows, _total, _pages)
    finally:
        if rep_oconn is not None:
            rep_oconn.close()
    h._send_html(
        200,
        _srv._html_page(
            "Reputation",
            rep_body,
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
        ),
    )


def handle_faction_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    ident = _srv._parse_path_id(raw_id)
    if ident is None:
        h._send_html(400, _srv._html_page("Bad request", "<p>Invalid faction ID.</p>"))
        return
    fac_oconn = h._open_oracle() if h.oracle_db else None
    try:
        fac_data = _srv._reputation_data(conn, fac_oconn) if fac_oconn is not None else None
    finally:
        if fac_oconn is not None:
            fac_oconn.close()
    if fac_data is None:
        h._send_html(
            503,
            _srv._html_page(
                "Unavailable",
                "<p>"
                + ("Oracle layer unavailable (oracle_unavailable)." if h.oracle_db else "World layer unavailable (world_unavailable).")
                + "</p>",
            ),
        )
        return
    faction = next((f for f in fac_data["factions"] if f["id"] == ident), None)
    if faction is None:
        _nf_body = (
            '<div class="wrap-wide"><h1 style="margin-top:20px">'
            f'Faction {ident}</h1><p class="empty-note">Faction {ident} '
            "is not in this export: no Faction row with this ID in the "
            f'client build {escape(str(fac_data.get("client_build") or "unknown"))}. '
            '<a class="t" href="/reputation">Back to Reputation</a></p></div>'
        )
        h._send_html(
            404,
            _srv._html_page(
                f"faction {ident} not available",
                _nf_body,
                drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    _fpage, _fsize, _ferrors, _fcodes = _srv._rep_page_params(ctx.qs)
    if _ferrors:
        _err_items = "".join(f"<li>{escape(e)}</li>" for e in _ferrors)
        _err_body = (
            '<div class="wrap-wide"><h1 style="margin-top:20px">'
            'Invalid filters</h1><p>These values could not be '
            'applied to this faction’s quest list:</p><ul>' + _err_items + '</ul>'
            f'<p><a class="t" href="/factions/{ident}">Back to the faction</a></p></div>'
        )
        h._send_html(
            400,
            _srv._html_page(
                "Invalid filters",
                _err_body,
                drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    _all_q = _srv._rep_faction_quests(fac_data, ident)
    _ftotal = len(_all_q)
    _fpages = -(-_ftotal // _fsize) if _ftotal else 0
    _fstart = (_fpage - 1) * _fsize
    _frows = _all_q[_fstart:_fstart + _fsize]
    fac_body = _srv._faction_html(fac_data, faction, _frows, _ftotal, _fpages, _fpage, _fsize)
    _title = faction["name"] or f"Faction {ident}"
    h._send_html(
        200,
        _srv._html_page(
            _title,
            fac_body,
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
        ),
    )
