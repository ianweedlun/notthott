"""Coverage and model-coverage HTML surface handlers."""

from __future__ import annotations

from . import coverage
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext


def handle_models_coverage(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    h._send_html(200, _srv._models_coverage_html(conn, getattr(h, "models_dir", "")))


def handle_coverage(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    cov_wconn = h._open_world() if h.world_db else None
    cov_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cov_report = _srv._coverage_report(
            conn,
            cov_oconn if cov_oconn is not None else cov_wconn,
            cov_wconn,
            oracle_available=cov_oconn is not None,
            icons_enabled=bool(h.icons_dir),
            models_dir=getattr(h, "models_dir", ""),
            code=getattr(h, "code_sha", None),
        )
    finally:
        if cov_wconn is not None:
            cov_wconn.close()
        if cov_oconn is not None:
            cov_oconn.close()
    h._send_html(
        200,
        _srv._html_page(
            "Coverage",
            coverage.render_coverage_html(cov_report),
            drawer_html=_srv._banner_html(conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)),
            icons_enabled=bool(h.icons_dir),
        ),
    )
