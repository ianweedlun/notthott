"""/ask HTML surface handler."""

from __future__ import annotations

from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def handle_ask_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    query = h._one(ctx.qs, "q")
    # Rare Slice 4: "rare mobs in <zone>" resolves via the
    # npc.rare ask intent (oracle annotation); the Slice 1
    # interim redirect to npc search applies to /search only.
    ask_wconn = h._open_world() if h.world_db else None
    ask_oconn = h._open_oracle() if h.oracle_db else None
    from . import diff_surface
    ask_diff_store, _ = diff_surface._open_diff_store(h)
    try:
        ask_body = _srv._ask_html(conn, query, ask_wconn, h.map_art_dir, ask_oconn, diff_store=ask_diff_store)
    finally:
        if ask_wconn is not None:
            ask_wconn.close()
        if ask_oconn is not None:
            ask_oconn.close()
        if ask_diff_store is not None:
            ask_diff_store.close()
    h._send_html(
        200,
        _srv._html_page(
            "Ask",
            ask_body,
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
        ),
    )
