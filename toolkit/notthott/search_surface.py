"""/search HTML surface handler."""

from __future__ import annotations

from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def handle_search_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    query = h._one(ctx.qs, "q")
    redirect = _srv._rare_query_redirect(query)
    if redirect is not None:
        h.send_response(302)
        h.send_header("Location", redirect)
        h.end_headers()
        return
    kind_filter = h._one(ctx.qs, "kind")
    search_wconn = h._open_world() if h.world_db else None
    if h.world_db and search_wconn is None:
        h._send_html(
            503,
            _srv._html_page("Unavailable", "<p>World layer unavailable (world_unavailable).</p>"),
        )
        return
    search_oconn = h._open_oracle() if h.oracle_db else None
    try:
        search_body = _srv._search_html(
            conn,
            query,
            ctx.fts_conn,
            search_wconn,
            icons_enabled=bool(h.icons_dir),
            kind_filter=kind_filter,
            oconn=search_oconn,
        )
    finally:
        if search_wconn is not None:
            search_wconn.close()
        if search_oconn is not None:
            search_oconn.close()
    h._send_html(
        200,
        _srv._html_page(
            "Search",
            search_body,
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
        ),
    )
