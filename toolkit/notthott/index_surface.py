"""Kind browse and paginated index HTML surface handlers."""

from __future__ import annotations

from html import escape

from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def match_index_path(path: str) -> bool:
    from . import server as _srv

    return path.lstrip("/") in _srv.INDEX_PLURALS.values()


def handle_index_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    _index_kind = {v: k for k, v in _srv.INDEX_PLURALS.items()}.get(ctx.path.lstrip("/"))
    assert _index_kind is not None
    if _index_kind == "item_set":
        # Item sets keep the dedicated index (member counts +
        # provenance disclosure, RED-2c) inside the unified IA.
        _status, _iset_body = _srv._item_sets_index_html(conn)
        h._send_html(
            _status,
            _srv._html_page(
                "Item sets",
                _iset_body,
                drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    try:
        _page = max(1, int(h._one(ctx.qs, "page", "1")))
    except (TypeError, ValueError):
        _page = 1
    _wconn = h._open_world() if h.world_db else None
    _layer_conn = h._open_oracle() if h.oracle_db else _wconn
    _oracle_conn = _layer_conn if h.oracle_db else None
    try:
        _browse_conn = _srv._index_conn_for(_index_kind, conn, _layer_conn, _wconn)
        if _index_kind in _srv.BROWSE_KINDS and _browse_conn is not None:
            _spec = _srv._browse_spec(_index_kind, _browse_conn, conn, oracle_conn=_oracle_conn)
            _values, _page, _per_page, _errors = _srv._parse_browse_params(_spec, ctx.qs)
            if _errors:
                _err_items = "".join(f"<li>{escape(e)}</li>" for e in _errors)
                _err_body = (
                    '<div class="wrap-wide"><h1 style="margin-top:20px">'
                    f'Invalid filters</h1><p>These filter values could not be '
                    f'applied to the {escape(_srv.INDEX_LABELS[_index_kind].lower())} '
                    'index:</p><ul>' + _err_items + '</ul>'
                    f'<p><a class="t" href="/{_srv.INDEX_PLURALS[_index_kind]}">'
                    'Clear the filters</a></p></div>'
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
            _rows, _total, _unavail = _srv._browse_query(
                _index_kind, _browse_conn, conn, _spec, _values, _page, _per_page,
                oracle_conn=_oracle_conn,
            )
            if not _unavail and _total is not None:
                _last_page = max(1, -(-_total // _per_page))
                if _page > _last_page:
                    # F2: a page beyond the last is a 404, not a
                    # clamp and never "Page N of M" with N > M.
                    _last_href = escape(
                        _srv._browse_href(_index_kind, _values, _spec, _last_page, _per_page),
                        quote=True,
                    )
                    _nf_body = (
                        '<div class="wrap-wide"><h1 style="margin-top:20px">'
                        f'Page not found</h1><p class="empty-note">'
                        f'Requested page {_page} is beyond the last page '
                        f'({_last_page}) of the '
                        f'{escape(_srv.INDEX_LABELS[_index_kind].lower())} index'
                        + (" with these filters" if _values else "")
                        + f'.</p><p><a class="t" href="{_last_href}">'
                        'Go to the last page</a></p></div>'
                    )
                    h._send_html(
                        404,
                        _srv._html_page(
                            "Page not found",
                            _nf_body,
                            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
                            icons_enabled=bool(h.icons_dir),
                        ),
                    )
                    return
            _body = _srv._browse_html(
                _index_kind, _rows, _total, _page, _per_page, _spec, _values,
                unavailable=_unavail,
                icons_enabled=bool(h.icons_dir),
                icons_dir=h.icons_dir or "",
            )
        else:
            try:
                _page = max(1, int(h._one(ctx.qs, "page", "1")))
            except (TypeError, ValueError):
                _page = 1
            _rows, _total, _unavail = _srv._kind_page(
                _index_kind, conn, _layer_conn, _wconn, _page
            )
            _body = _srv._index_html(_index_kind, _rows, _total, _page, unavailable=_unavail)
    finally:
        if _wconn is not None:
            _wconn.close()
        if _layer_conn is not None and _layer_conn is not _wconn:
            _layer_conn.close()
    h._send_html(
        200,
        _srv._html_page(
            _srv.INDEX_LABELS[_index_kind],
            _body,
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
        ),
    )
