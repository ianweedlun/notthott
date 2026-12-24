"""Static, embed, icon, model-file, vendor-JS, and map-art surface handlers."""

from __future__ import annotations

import hashlib
import re
import sqlite3
from pathlib import Path

from . import schema
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .routes import RequestContext

_ICONS_RE = re.compile(r"/icons/(\d+)\.png")
_VENDOR_RE = re.compile(r"/vendor/((?:addons/(?:loaders|utils)/)?[A-Za-z0-9_.-]+\.js)")
_MAP_ART_RE = re.compile(r"/map-art/(\d+)\.(?:png|webp)")
_ALLOWED_VENDOR_FILES = {
    "three.module.min.js",
    "addons/loaders/GLTFLoader.js",
    "addons/utils/BufferGeometryUtils.js",
}


def handle_openapi_json(ctx: RequestContext) -> None:
    h = ctx.handler
    spec_path = Path(__file__).with_name("data") / "openapi.json"
    try:
        spec_bytes = spec_path.read_bytes()
    except OSError:
        h._send_json({"error": "unavailable", "detail": "openapi spec unavailable"}, 503)
        return
    h._send_bytes(
        200,
        spec_bytes,
        "application/json; charset=utf-8",
        {"Cache-Control": "public, max-age=300"},
    )


def handle_embed_js(ctx: RequestContext) -> None:
    from . import server as _srv

    ctx.handler._send_bytes(
        200,
        _srv._EMBED_JS.encode("utf-8"),
        "text/javascript; charset=utf-8",
        {"Cache-Control": "public, max-age=300"},
    )


def handle_embed_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    build_version = "1.60.1.71619"
    drawer_html = ""
    try:
        docs_conn = schema.connect(h.db_path)
    except sqlite3.Error:
        docs_conn = None
    if docs_conn is not None:
        try:
            build_version = schema.meta(docs_conn).get("build_version") or build_version
            drawer_html = _srv._banner_html(docs_conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None))
        except sqlite3.Error:
            pass
        finally:
            docs_conn.close()
    h._send_html(
        200,
        _srv._html_page("Embed tooltips", _srv._embed_html(build_version), drawer_html=drawer_html),
    )


def handle_icon(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    icons_match = _ICONS_RE.fullmatch(ctx.path)
    assert icons_match is not None
    icon_file = None
    if h.icons_dir:
        candidate = Path(h.icons_dir) / f"{icons_match.group(1)}.png"
        if candidate.is_file():
            icon_file = candidate
    if icon_file is None:
        h._send_html(404, _srv._html_page("Not found", "<p>Not found.</p>"))
        return
    icon_data = icon_file.read_bytes()
    etag = '"' + hashlib.sha256(icon_data).hexdigest() + '"'
    icon_headers = {
        "Cache-Control": "public, max-age=31536000, immutable",
        "ETag": etag,
    }
    inm = h.headers.get("If-None-Match", "")
    if etag in [t.strip() for t in inm.split(",")] or "*" in inm:
        h._send_bytes(304, b"", "image/png", icon_headers)
        return
    h._send_bytes(200, icon_data, "image/png", icon_headers)


def handle_model_file(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    name = ctx.path[len("/model-files/"):]
    sha = _srv._model_file_index(getattr(h, "models_dir", "")).get(name)
    candidate = Path(h.models_dir) / name if (h.models_dir and sha) else None
    data = None
    if (
        candidate is not None
        and ".." not in name
        and _srv._MODEL_FILE_NAME_RE.fullmatch(name)
        and candidate.is_file()
        and candidate.resolve().parent == Path(h.models_dir).resolve()
    ):
        data = candidate.read_bytes()
        if hashlib.sha256(data).hexdigest() != sha:
            data = None
    if data is None:
        h._send_html(404, _srv._html_page("Not found", "<p>Not found.</p>"))
        return
    etag = '"' + str(sha) + '"'
    content_type = _srv._MODEL_FILE_CONTENT_TYPES.get(Path(name).suffix, "model/gltf-binary")
    headers = {"Cache-Control": "public, max-age=31536000, immutable", "ETag": etag}
    inm = h.headers.get("If-None-Match", "")
    inm_tokens = {t.strip().removeprefix("W/") for t in inm.split(",")}
    if etag in inm_tokens or "*" in inm_tokens:
        h._send_bytes(304, b"", content_type, headers)
        return
    h._send_bytes(200, data, content_type, headers)


def handle_vendor_js(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    vendor_match = _VENDOR_RE.fullmatch(ctx.path)
    assert vendor_match is not None
    rel = vendor_match.group(1)
    vendor_file = (
        (Path(__file__).resolve().parent / "vendor" / rel)
        if rel in _ALLOWED_VENDOR_FILES
        else None
    )
    if vendor_file is None or not vendor_file.is_file():
        h._send_html(404, _srv._html_page("Not found", "<p>Not found.</p>"))
        return
    h._send_bytes(
        200,
        vendor_file.read_bytes(),
        "application/javascript",
        {"Cache-Control": "public, max-age=86400"},
    )


def handle_map_art(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    map_art_match = _MAP_ART_RE.fullmatch(ctx.path)
    assert map_art_match is not None
    art_file = h._map_art_file(int(map_art_match.group(1)))
    if art_file is None:
        h._send_html(404, _srv._html_page("Not found", "<p>Not found.</p>"))
        return
    mime = "image/webp" if art_file.suffix == ".webp" else "image/png"
    h._send_bytes(
        200,
        art_file.read_bytes(),
        mime,
        {"Cache-Control": "public, max-age=86400"},
    )
