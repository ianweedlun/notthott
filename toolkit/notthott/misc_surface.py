"""Home, dungeons index, corrections, and HTML 404 fallback handlers."""

from __future__ import annotations

from pathlib import Path

from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def handle_home(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    home_wconn = h._open_world() if h.world_db else None
    # Quest/NPC/object counts come from the layer serving their
    # record pages (Oracle when configured, else world); dungeon
    # counts always use the world layer. Same split as indexes.
    home_layer_conn = h._open_oracle() if h.oracle_db else home_wconn
    try:
        home_counts = _srv._kind_counts(conn, home_layer_conn, home_wconn)
        home_body = _srv._home_html(conn, world=home_wconn is not None, counts=home_counts)
    finally:
        if home_wconn is not None:
            home_wconn.close()
        if home_layer_conn is not None and home_layer_conn is not home_wconn:
            home_layer_conn.close()
    h._send_html(
        200,
        _srv._html_page(
            "Notthott — ask the Forever reference",
            home_body,
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
            full_title=True,
        ),
    )


def handle_dungeons_index(ctx: RequestContext) -> None:
    from . import index_surface
    from .routes import RequestContext

    norm_ctx = RequestContext(
        handler=ctx.handler,
        path="/dungeons",
        qs=ctx.qs,
        conn=ctx.conn,
        fts_conn=ctx.fts_conn,
    )
    index_surface.handle_index_page(norm_ctx)


def handle_corrections_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    params = {
        "kind": h._one(ctx.qs, "kind", "item"),
        "id": h._one(ctx.qs, "id"),
        "field": h._one(ctx.qs, "field"),
    }
    h._send_html(
        200,
        _srv._html_page(
            "Corrections",
            _srv._corrections_html(params),
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
        ),
    )


def handle_admin_corrections_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    h._send_html(
        200,
        _srv._html_page(
            "Corrections",
            _srv._admin_html(Path(h.audit_path)),
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
        ),
    )


def handle_not_found(ctx: RequestContext) -> None:
    from . import server as _srv

    ctx.handler._send_html(404, _srv._html_page("Not found", "<p>Not found.</p>"))
