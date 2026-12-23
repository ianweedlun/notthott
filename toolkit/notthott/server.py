"""Local read-only vertical slice: search, detail, correction intake, audit.

Runs against a private SQLite export. Binds to localhost by default; no bulk
export and no asset serving. The API surface is limited to the paths in
``toolkit/openapi.yaml``; anything else under ``/api/v1/`` is a JSON 404.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import sqlite3
import sys
import time
import uuid
from collections import Counter, defaultdict, deque
from datetime import datetime, timezone
from html import escape
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Lock
from urllib.parse import parse_qs, quote, urlencode, urlparse

from . import ask as ask_engine, coverage, fts, held_drops, manifest, quest_guide, schema, sources, zone_map

MAX_RESULTS = 20
ITEM_FIELDS = (
    "class_id",
    "subclass_id",
    "material",
    "icon_id",
    "inventory_type",
    "name",
    "description",
    "item_level",
    "required_level",
    "quality_id",
)
SPELL_FIELDS = ("name", "subtext", "description", "aura_description")
# Single kind -> URL prefix map (RED-1). SSR rows, API `path` fields, and the
# omnibar dropdown must all agree; the shell JS mirrors this map as ROUTES
# and prefers the API-provided `path` when present.
KIND_ROUTES = {
    "item": "items",
    "spell": "spells",
    "quest": "quests",
    "npc": "npcs",
    "object": "objects",
    "zone": "zones",
    # reputation is the hub view over factions: its per-record page is the
    # faction record (/factions/{id} carries the reputation projection).
    "faction": "factions",
    "reputation": "factions",
    "item_set": "item-sets",
}
RATE_WINDOW_SECONDS = 60.0


def _record_path(kind: str, ident: int | str) -> str:
    return f"/{KIND_ROUTES.get(kind, f'{kind}s')}/{int(ident)}"


# sqlite binds only signed 64-bit integers; a longer numeric path id would
# raise OverflowError at bind time and drop the connection. Guard every
# path id before it reaches SQL.
_MAX_SQLITE_INT = 2**63 - 1


def _parse_path_id(raw: str) -> int | None:
    """Positive sqlite-range int for a path segment, else None (invalid)."""
    if not re.fullmatch(r"[+-]?[0-9]+", raw or ""):
        return None
    try:
        value = int(raw)
    except (ValueError, OverflowError):
        return None
    return value if 1 <= value <= _MAX_SQLITE_INT else None


def _numeric_out_of_sqlite_range(raw: str) -> bool:
    """True when a numeric path segment falls outside the sqlite int64 range."""
    if not re.fullmatch(r"[+-]?[0-9]+", raw or ""):
        return False
    try:
        value = int(raw)
    except (ValueError, OverflowError):
        return True
    return not (-_MAX_SQLITE_INT - 1 <= value <= _MAX_SQLITE_INT)

# CORS is deliberately minimal and read-only: the JSON API is public and
# credential-free, so a wildcard origin is enough. Nothing is emitted for HTML
# paths or non-GET methods. The embed script is public static JS and carries
# the same GET/HEAD-only CORS so cross-origin pages may load and call it.
CORS_ALLOW_ORIGIN = "*"
CORS_ALLOW_METHODS = "GET, HEAD"


def _is_api_path(path: str) -> bool:
    return path == "/api/v1" or path.startswith("/api/v1/")


def _is_cors_path(path: str) -> bool:
    return _is_api_path(path) or path == "/embed/tooltips.js"


def _cors_headers(path: str) -> dict[str, str]:
    if _is_cors_path(path):
        return {"Access-Control-Allow-Origin": CORS_ALLOW_ORIGIN}
    return {}


DEFAULT_RATE_LIMITS = {
    "page": 120,
    "search": 30,
    "ask": 30,
    "item_detail": 60,
    "spell_detail": 60,
    "quest_detail": 60,
    "npc_detail": 60,
    "object_detail": 60,
    "dungeon_detail": 60,
    "item_set_detail": 60,
    "manifest": 30,
    "reputation": 60,
    "correction": 5,
    "admin": 10,
}


def _now() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def _fmt(value: object) -> str:
    if value is None:
        return '<span class="missing">— not available</span>'
    if value == "":
        return '<span class="empty">(empty)</span>'
    return escape(str(value))


def _badge(status: str) -> str:
    tone = {
        "available": "good",
        "partial": "warn",
        "not_available": "bad",
        "stale": "info",
        "conflicting": "info",
    }.get(status, "info")
    return f'<p class="badge {tone}">{escape(status.upper())}</p>'


def _detail_badge(status: str) -> str:
    """Detail-page rail (PAGE-DENSITY-BRIEF §8 ruling 4): the normal
    AVAILABLE state stays quiet on record detail pages; every non-normal
    state keeps its badge. `_badge` itself is unchanged elsewhere."""
    return "" if status == "available" else _badge(status)


_FOOTER_DISCLAIMER = (
    "Notthott is an independent fan project. Not affiliated with, endorsed by, "
    "or sponsored by Blizzard Entertainment, Inc. World of Warcraft and "
    "Blizzard Entertainment are trademarks or registered trademarks of "
    "Blizzard Entertainment, Inc. in the U.S. and/or other countries."
)

_QUALITY_COLORS = {
    0: "#9d9d9d", 1: "#ffffff", 2: "#1eff00",
    3: "#3d8fe8", 4: "#b06ae8", 5: "#ff8000",
}

_SHELL_CSS = """
  * { box-sizing: border-box; margin: 0; padding: 0; }
  :root {
    color-scheme: dark;
    --bg: #0d0e11; --panel: #14161a; --panel2: #181a1f; --fg: #e8e9ec; --muted: #9aa0a8;
    --dim: #8f959e; --line: #23262c; --line2: #2e3239;
    --accent: #5eb98a; --accent-dim: rgba(94,185,138,.12); --amber: #c9a86a; --amber-dim: rgba(201,168,106,.1);
    --spell: #8fb3e8; --radius: 12px;
    --mono: ui-monospace, "SF Mono", "Cascadia Code", Menlo, monospace;
  }
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Inter, sans-serif;
    background: var(--bg); color: var(--fg); line-height: 1.55; -webkit-font-smoothing: antialiased;
    text-wrap: pretty; }
  a { color: var(--accent); }
  nav.top { border-bottom: 1px solid var(--line); background: rgba(13,14,17,.92); position: sticky; top: 0; z-index: 40; }
  .nav-inner { max-width: 1040px; margin: 0 auto; padding: 0 24px; min-height: 52px; display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
  .logo { font-weight: 700; font-size: 16px; letter-spacing: -.02em; color: var(--fg); text-decoration: none; padding: 10px 2px; }
  .logo em { color: var(--accent); font-style: normal; }
  .miniwrap { position: relative; width: 300px; margin-left: 8px; }
  .minibar { display: flex; align-items: center; background: var(--panel); border: 1px solid var(--line);
    border-radius: 999px; padding: 4px 6px 4px 14px; transition: border-color .15s; min-height: 36px; }
  .minibar:focus-within { border-color: var(--accent); outline: 2px solid var(--accent); outline-offset: 2px; }
  .minibar input { flex: 1; background: transparent; border: 0; outline: 0; color: var(--fg); font-size: 13.5px; font-family: inherit; padding: 6px 0; min-width: 0; min-height: 24px; }
  .minibar input::placeholder { color: #868b93; }
  .mpill { font-size: 12px; font-weight: 700; letter-spacing: .06em; border-radius: 999px; padding: 6px 12px; min-height: 24px;
    background: var(--panel2); color: var(--dim); border: 1px solid var(--line); cursor: pointer; font-family: inherit; white-space: nowrap; }
  .mpill.ask { background: var(--accent-dim); color: var(--accent); border-color: rgba(94,185,138,.35); }
  .minidrop { position: absolute; top: calc(100% + 8px); left: 0; right: 0; min-width: 320px; background: var(--panel);
    border: 1px solid var(--line2); border-radius: 12px; overflow: hidden; display: none;
    box-shadow: 0 24px 64px rgba(0,0,0,.5); z-index: 50; text-align: left; }
  .drop { position: absolute; top: calc(100% + 8px); left: 0; right: 0; background: var(--panel);
    border: 1px solid var(--line2); border-radius: var(--radius); overflow: hidden; display: none;
    box-shadow: 0 24px 64px rgba(0,0,0,.5); z-index: 50; }
  .minidrop.show, .drop.show { display: block; }
  .mrow, .row { display: flex; align-items: center; gap: 12px; padding: 11px 16px; color: inherit;
    text-decoration: none; border-bottom: 1px solid var(--line); cursor: pointer; min-height: 24px; }
  .mrow:last-child, .row:last-child { border-bottom: 0; }
  .mrow:hover, .row:hover { background: var(--panel2); }
  .mrow.active, .row.active, .ask-row.active { background: var(--panel2); outline: 2px solid var(--accent); outline-offset: -2px; }
  .mrow:focus-visible, .row:focus-visible { outline: 1px solid var(--accent); outline-offset: -2px; }
  .maskrow, .ask-row { background: linear-gradient(90deg, var(--accent-dim), transparent 70%); }
  .ask-row { display: flex; align-items: center; gap: 12px; padding: 12px 16px; cursor: pointer; text-decoration: none;
    border-bottom: 1px solid var(--line); min-height: 24px; color: var(--fg); }
  .mtag, .ask-row .tag { font-size: 12px; font-weight: 700; letter-spacing: .08em; color: var(--accent);
    border: 1px solid rgba(94,185,138,.4); border-radius: 5px; padding: 3px 8px; text-transform: uppercase; }
  .mgo, .ask-row .go { margin-left: auto; color: var(--accent); font-size: 12.5px; }
  .mtile, .ric { width: 20px; height: 20px; border-radius: 4px; flex: none; position: relative; overflow: hidden;
    background: linear-gradient(180deg, #23262c, #1a1d22); border: 1px solid var(--line2); display: block; }
  .mtile .noicon, .ric .noicon { display: flex; width: 100%; height: 100%; align-items: center; justify-content: center;
    color: var(--dim); font-size: 12px; font-weight: 700; line-height: 1; }
  .mtile img, .ric img { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
  .mkind, .row .kind { font-family: var(--mono); font-size: 12px; font-weight: 700; letter-spacing: .05em; text-transform: uppercase; color: var(--muted); flex: none; }
  .row .kind.spell { color: var(--spell); }
  .mname, .row .n { flex: 1; font-size: 14px; font-weight: 550; min-width: 0; overflow-wrap: anywhere; }
  .mid, .row .id { font-family: var(--mono); font-size: 12px; color: var(--muted); flex: none; margin-left: auto; }
  .mempty, .empty-row { padding: 12px 16px; font-size: 13px; color: var(--muted); }
  .mviewall, .viewall { display: block; text-align: center; padding: 10px; font-size: 12.5px; font-weight: 650;
    color: var(--accent); text-decoration: none; background: var(--panel2); min-height: 24px; }
  .mviewall:hover, .viewall:hover { background: rgba(94,185,138,.1); }
  .build-chip { font-family: var(--mono); font-size: 12px; color: var(--muted); background: transparent; border: 1px solid var(--line);
    border-radius: 6px; padding: 6px 10px; min-height: 28px; display: inline-flex; align-items: center; gap: 6px; cursor: pointer; margin-left: auto; }
  .build-chip:hover { color: var(--fg); border-color: var(--line2); }
  .pulse { width: 6px; height: 6px; border-radius: 50%; background: var(--accent); flex: none; }
  nav .navlinks { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
  nav .navlinks a.navsec { color: var(--dim); }
  nav .navlinks a { color: #b6bbc3; font-size: 13.5px; text-decoration: none; padding: 10px 2px; min-height: 24px; }
  nav .navlinks a:hover { color: var(--fg); }
  nav .navlinks .nolink { color: var(--muted); font-size: 13.5px; padding: 10px 2px; cursor: default; }
  nav .navlinks .on { color: var(--accent); cursor: default; }
  .drawer { max-height: 0; overflow: hidden; transition: max-height .25s ease; background: var(--panel); }
  .drawer.open { max-height: 220px; border-bottom: 1px solid var(--line); }
  .drawer-inner { padding: 14px 24px; max-width: 1040px; margin: 0 auto; display: flex; gap: 40px; font-size: 12px; color: var(--muted); flex-wrap: wrap; }
  .drawer-inner b { color: var(--fg); display: block; font-size: 13px; margin-top: 2px; font-weight: 600; overflow-wrap: anywhere; }
  main { max-width: 1040px; margin: 0 auto; padding: 36px 24px 48px; }
  .wrap-home { max-width: 680px; margin: 0 auto; }
  .wrap-detail { max-width: 860px; margin: 0 auto; }
  .wrap-wide { max-width: 1000px; margin: 0 auto; }
  .hero-h { font-family: Georgia, "Times New Roman", serif; font-size: 38px; font-weight: 500; letter-spacing: -.5px; text-align: center; margin-top: 48px; }
  .hero-h em { color: var(--accent); font-style: italic; }
  .sub { text-align: center; color: #a7adb6; margin-top: 10px; font-size: 15px; }
  .sub.left { text-align: left; }
  h1 { font-size: 28px; font-weight: 650; letter-spacing: -.02em; overflow-wrap: anywhere; text-wrap: balance; }
  h2 { font-size: 16px; font-weight: 650; }
  .omniwrap { position: relative; max-width: 620px; margin: 34px auto 0; }
  .omni { display: flex; align-items: center; background: var(--panel); border: 1px solid var(--line);
    border-radius: 999px; padding: 5px 6px 5px 22px; transition: border-color .15s; min-height: 44px; }
  .omni:focus-within { border-color: var(--accent); outline: 2px solid var(--accent); outline-offset: 3px; }
  .omni .icon { color: var(--dim); font-size: 15px; width: 20px; flex: none; }
  .omni input { flex: 1; background: transparent; border: 0; outline: 0; font-size: 16.5px; color: var(--fg);
    font-family: inherit; padding: 10px 4px; min-width: 0; min-height: 24px; }
  .omni input::placeholder { color: #868b93; }
  .mode-pill { font-size: 12px; font-weight: 600; letter-spacing: .04em; border-radius: 999px; padding: 6px 12px; min-height: 24px;
    background: var(--panel2); color: var(--dim); border: 1px solid var(--line); transition: all .15s; white-space: nowrap; cursor: pointer; font-family: inherit; }
  .mode-pill.ask { background: var(--accent-dim); color: var(--accent); border-color: rgba(94,185,138,.35); }
  .omni kbd { font-family: var(--mono); font-size: 12px; color: var(--dim); border: 1px solid var(--line);
    border-radius: 5px; padding: 3px 7px; margin-left: 10px; }
  .qclear { display: none; flex: none; align-items: center; justify-content: center; width: 28px; height: 28px;
    border-radius: 999px; border: 1px solid transparent; background: transparent; color: var(--dim);
    font-size: 16px; line-height: 1; cursor: pointer; font-family: inherit; margin-left: 4px; }
  .qclear.show { display: inline-flex; }
  .qclear:hover { color: var(--fg); border-color: var(--line2); }
  .qclear:focus-visible { outline: 1px solid var(--accent); outline-offset: 2px; }
  .examples { display: flex; gap: 8px; justify-content: center; flex-wrap: wrap; margin-top: 18px; }
  .examples.left { justify-content: flex-start; }
  .ex { font-size: 12.5px; color: #b3b8c0; background: var(--panel); border: 1px solid var(--line);
    border-radius: 999px; padding: 7px 14px; min-height: 28px; cursor: pointer; transition: all .12s; font-family: inherit; text-decoration: none; display: inline-flex; align-items: center; }
  .ex:hover { color: var(--accent); border-color: var(--accent); }
  .ex.q { color: var(--accent); border-color: rgba(94,185,138,.3); }
  .ask-hint { display: none; margin-top: 10px; font-size: 13px; color: var(--muted);
    border: 1px solid rgba(94,185,138,.3); background: var(--accent-dim); border-radius: 8px; padding: 10px 14px; }
  .ask-hint.show { display: block; }
  .crumb { font-size: 13px; color: #a7adb6; overflow-wrap: anywhere; }
  .crumb a { color: #b6bbc3; text-decoration: none; display: inline-block; padding: 8px 4px; min-height: 24px; }
  .crumb a:hover { color: var(--accent); }
  .crumb .sep { margin: 0 7px; color: #6b7078; }
  .rhead { display: flex; align-items: baseline; gap: 16px; flex-wrap: wrap; margin-top: 26px; }
  .rcount { font-size: 17px; font-weight: 650; }
  .rcount .n { color: var(--accent); font-variant-numeric: tabular-nums; }
  .rmeta { color: var(--dim); font-size: 12.5px; }
  .tabs { display: flex; gap: 2px; margin-top: 16px; border-bottom: 1px solid var(--line); flex-wrap: wrap; }
  .tab { font-size: 13px; font-weight: 600; color: var(--muted); padding: 8px 14px; min-height: 28px; border-radius: 7px 7px 0 0;
    cursor: pointer; border: 1px solid transparent; border-bottom: 0; background: transparent; font-family: inherit; text-decoration: none; display: inline-flex; align-items: center; }
  .tab:hover { color: var(--fg); }
  .tab.on { color: var(--accent); background: var(--panel2); border-color: var(--line2); }
  .tab .cnt { font-family: var(--mono); font-size: 12px; color: var(--dim); margin-left: 5px; }
  .tab.on .cnt { color: var(--accent); }
  .results { margin-top: 4px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); overflow: hidden; list-style: none; }
  .results li { margin: 0; padding: 0; }
  .srow { display: flex; align-items: center; gap: 12px; padding: 11px 18px; border-bottom: 1px solid var(--line);
    color: inherit; text-decoration: none; min-height: 24px; }
  .results li:last-child .srow { border-bottom: 0; }
  .srow:hover { background: var(--panel2); }
  .srow .kind { font-family: var(--mono); font-size: 12px; color: var(--dim); border: 1px solid var(--line);
    border-radius: 5px; padding: 3px 7px; text-transform: uppercase; letter-spacing: .05em; min-width: 46px; text-align: center; flex: none; }
  .srow .kind.spell { color: var(--spell); border-color: #2b3a52; }
  .srow .n { font-size: 14.5px; font-weight: 550; min-width: 0; overflow-wrap: anywhere; }
  .srow .id { font-family: var(--mono); font-size: 12px; color: var(--dim); margin-left: auto; flex: none; }
  .dep { font-family: var(--mono); font-size: 12px; font-weight: 700; letter-spacing: .06em; color: var(--amber);
    border: 1px solid rgba(201,168,106,.4); border-radius: 5px; padding: 2px 7px; flex: none; }
  .capnote { margin-top: 14px; font-size: 13px; color: var(--muted); border: 1px solid var(--line);
    background: var(--panel); border-radius: 8px; padding: 11px 15px; }
  .state .t { font-size: 17px; font-weight: 650; margin-top: 8px; }
  .state .m { font-size: 14px; color: var(--muted); margin-top: 8px; line-height: 1.7; }
  .hero-detail { display: flex; gap: 36px; margin-top: 20px; align-items: flex-start; flex-wrap: wrap; scroll-margin-top: 64px; }
  .ttcard { width: 320px; flex: none; padding: 13px 15px 12px;
    background: linear-gradient(180deg, #131519, #0e0f13); border: 1px solid #6b5f4a; border-radius: 4px;
    box-shadow: 0 12px 32px rgba(0,0,0,.45); font-size: 13px; line-height: 1.45; }
  .ttcard .tt-head { display: flex; gap: 10px; align-items: flex-start; }
  .ttcard .tt-icon { width: 40px; height: 40px; border-radius: 6px; border: 1px solid #6b5f4a; flex: none;
    position: relative; overflow: hidden; display: flex; align-items: center; justify-content: center;
    color: #8a8172; font-size: 20px; font-weight: 700; background: linear-gradient(180deg, #23262c, #1a1d22); }
  .ttcard .tt-icon img { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
  .ttcard h1 { font-size: 15.5px; font-weight: 650; padding-right: 6px; }
  .ttcard.spell h1 { font-size: 21px; }
  .ttcard .tt-type { color: #b6bbc3; font-size: 12.5px; margin-top: 3px; }
  .ttcard .tt-line { color: var(--fg); margin-top: 3px; }
  .ttcard .tt-line.req { color: var(--amber); }
  .ttcard .tt-desc { color: #d6d9de; margin-top: 6px; white-space: pre-line; overflow-wrap: anywhere; }
  .ttcard .tt-aura { color: #7fd48f; margin-top: 6px; white-space: pre-line; }
  .ttcard .tt-partial { color: var(--amber); font-size: 12px; margin-top: 5px; font-style: italic; }
  .ttcard .src-chip { font-size: 11px; font-family: var(--mono); color: #b6bbc3; border: 1px solid var(--line2);
    border-radius: 999px; padding: 0 6px; margin-left: 5px; white-space: nowrap; vertical-align: middle; }
  .ttcard .tok-state { font-size: 12px; font-style: italic; color: var(--amber); }
  .ttcard .empty-note { margin-top: 8px; padding: 8px 10px; font-size: 12px; }
  .titleblock { flex: 1; min-width: 260px; }
  .titlecard { display: flex; align-items: baseline; gap: 14px; flex-wrap: wrap; }
  .idchip { font-family: var(--mono); font-size: 13px; color: var(--muted); background: var(--panel);
    border: 1px solid var(--line); border-radius: 6px; padding: 5px 9px; }
  .idchip.spell { color: var(--spell); }
  .typeline { color: var(--muted); font-size: 14.5px; margin-top: 6px; overflow-wrap: anywhere; }
  .firstline { margin-top: 10px; font-size: 15px; color: var(--fg); overflow-wrap: anywhere; }
  .banner-row { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 12px; align-items: baseline; }
  .b { font-family: var(--mono); font-size: 12px; padding: 2px 0; color: #8f959e; }
  .b b { color: #c8ccd3; font-weight: 600; }
  .b.ok { color: #8fd8ab; } .b.ok b { color: #8fd8ab; }
  .b.warn { color: var(--amber); } .b.warn b { color: var(--amber); }
  .badge { display: inline-block; padding: 3px 10px; min-height: 24px; border-radius: 999px; font-weight: 700; font-size: 12px; margin-top: 10px; }
  .good { background: rgba(94,185,138,.16); color: #8fd8ab; }
  .warn { background: var(--amber-dim); color: var(--amber); }
  .bad { background: rgba(224,110,110,.14); color: #f0a3a3; }
  .info { background: rgba(143,179,232,.14); color: var(--spell); }
  .annot-line { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; margin-top: 10px; }
  .annot-line .badge { margin-top: 0; }
  .grid { margin-top: 14px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); overflow: hidden; }
  .srchint { margin-top: 18px; font-size: 12.5px; color: var(--dim); }
  .frow { display: grid; grid-template-columns: 180px 1fr; gap: 6px 16px; align-items: center;
    padding: 13px 18px; border-bottom: 1px solid var(--line); cursor: pointer; }
  .frow:hover, .frow.open { background: var(--panel2); }
  .fl { color: #a7adb6; font-size: 13.5px; }
  .fv { font-size: 15px; font-weight: 600; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .fv a { display: inline-flex; align-items: center; min-height: 24px; padding: 2px 4px; }
  #guide a, #guide button { display: inline-flex; align-items: center; min-height: 24px; padding: 2px 4px; }
  .record-grid .frow { cursor: default; }
  .fv.empty { color: var(--muted); font-weight: 400; font-style: italic; }
  .prov { display: none; padding: 2px 18px 14px; margin-top: -1px; }
  .frow.open + .prov { display: flex; gap: 8px; flex-wrap: wrap; border-bottom: 1px solid var(--line); }
  .prov span { font-family: var(--mono); font-size: 12px; color: var(--muted); background: var(--panel);
    border: 1px solid var(--line); border-radius: 6px; padding: 4px 10px; overflow-wrap: anywhere; }
  .prov span b { color: var(--fg); font-weight: 600; }
  table { border-collapse: collapse; width: 100%; margin: 10px 0 16px; }
  th, td { border-bottom: 1px solid var(--line); padding: 9px 12px; text-align: left; vertical-align: top; font-size: 13.5px; overflow-wrap: anywhere; }
  th { color: #a7adb6; font-weight: 600; width: 13rem; }
  .area-bars { margin: 14px 0 6px; }
  .area-bar-row { display: flex; align-items: center; gap: 8px; margin: 4px 0; font-size: 12px; }
  .area-band { min-width: 3.2em; color: var(--muted); font-family: var(--mono); }
  .area-bar { background: var(--accent-dim); color: var(--accent); border-radius: 4px; padding: 2px 8px; min-width: 2em; font-size: 12px; white-space: nowrap; }
  .area-tablewrap { overflow-x: auto; }
  .area-table { min-width: 320px; }
  .area-sugg { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin: 12px 0; font-size: 12px; }
  .area-sugg a { font-size: 12px; border: 1px solid var(--line2); border-radius: 999px; padding: 4px 10px; text-decoration: none; white-space: nowrap; }
  .area-gaps { color: var(--muted); font-size: 12px; margin: 8px 0 0; }
  .route-map { margin: 14px 0 6px; }
  .route-map-frame { position: relative; overflow: hidden; background: #181c20; border: 1px solid var(--line); border-radius: 8px; }
  .route-map-frame img { width: 100%; height: auto; display: block; }
  .route-svg { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
  .route-cap { color: var(--dim); font-size: 12px; margin: 6px 0 0; overflow-wrap: anywhere; }
  .route-tablewrap { overflow-x: auto; }
  .route-table { font-size: 12.5px; }
  .route-table th { width: auto; }
  .route-table th:first-child, .route-table td:first-child { width: 2.6em; }
  @media (max-width: 520px) { .route-table th, .route-table td { padding: 6px 7px; font-size: 12px; } }
  .chain-dag { margin: 14px 0 6px; }
  .chain-frame { overflow: hidden; }
  .chain-svg { width: 100%; height: auto; display: block; }
  .chain-cap { color: var(--dim); font-size: 12px; margin: 6px 0 0; max-width: 72ch; overflow-wrap: anywhere; }
  .chain-tablewrap { overflow-x: auto; }
  .chain-table { font-size: 12.5px; }
  .chain-table th { width: auto; }
  .chain-list { display: none; margin: 10px 0 16px; padding-left: 22px; font-size: 13px; }
  .chain-list li { padding: 7px 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
  .chain-list a { display: inline-flex; align-items: center; min-height: 24px; }
  @media (max-width: 520px) {
    .chain-tablewrap { display: none; }
    .chain-list { display: block; }
  }
  .locate-map { margin: 14px 0 6px; }
  .locate-map-frame { position: relative; overflow: hidden; background: #181c20; border: 1px solid var(--line); border-radius: 8px; }
  .locate-map-frame img { width: 100%; height: auto; display: block; }
  .locate-svg { position: absolute; inset: 0; width: 100%; height: 100%; display: block; }
  .locate-cap { color: var(--dim); font-size: 12px; margin: 6px 0 0; overflow-wrap: anywhere; }
  .locate-chips { display: flex; flex-wrap: wrap; gap: 6px; margin: 8px 0 0; }
  .locate-chip { font-family: var(--mono); font-size: 12px; min-height: 24px; display: inline-flex; align-items: center; border: 1px solid var(--line2); border-radius: 999px; padding: 4px 10px; color: var(--dim); overflow-wrap: anywhere; }
  .locate-tablewrap { overflow-x: auto; }
  .locate-table { font-size: 12.5px; }
  .locate-table th { width: auto; }
  .locate-list { display: none; margin: 10px 0 16px; padding-left: 22px; font-size: 13px; }
  .locate-list li { padding: 7px 0; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
  .locate-list a { display: inline-flex; align-items: center; min-height: 24px; }
  .locate-pin:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  @media (max-width: 520px) {
    .locate-tablewrap { display: none; }
    .locate-list { display: block; }
  }
  .zone-map { margin: 18px 0 8px; }
  .zone-map figcaption p { margin: 6px 0; font-size: 12px; color: var(--dim); overflow-wrap: anywhere; max-width: 58ch; }
  .zone-map a:focus-visible, .zone-chip:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .zone-chips { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin: 12px 0; }
  .zone-chip { font-size: 12px; border: 1px solid var(--line2); border-radius: 999px; padding: 6px 12px; text-decoration: none; white-space: nowrap; color: var(--dim); }
  .zone-chip.on { border-color: var(--accent); color: var(--accent); }
  .zone-pin-table { min-width: 560px; }
  .zone-pin-table th, .zone-pin-table td { font-size: 12px; }
  .zone-map-zoomable { touch-action: none; }
  .zone-zoom-inner { will-change: transform; }
  .zone-map-controls { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin: 10px 0; font-size: 12px; }
  .zone-map-btn { min-width: 36px; min-height: 36px; padding: 6px 12px; font-size: 14px; line-height: 1;
    border: 1px solid var(--line2); border-radius: 8px; background: var(--panel); color: var(--fg); cursor: pointer; }
  .zone-map-btn:hover { border-color: var(--accent); color: var(--accent); }
  .zone-map-btn:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .zone-zoom-status { font-family: var(--mono); font-size: 12px; color: var(--accent); min-width: 7em; }
  .zone-focus-note { color: var(--accent); }
  .zone-pin { cursor: pointer; }
  .zone-pin:focus { outline: none; }
  .zone-pin:focus-visible .pin-hit { stroke: var(--accent); stroke-width: 3; }
  .zone-pin-table tr.pin-focused-row td { background: var(--accent-dim); }
  .notthott-tip{position:fixed;z-index:9999;max-width:min(320px,calc(100vw - 16px));background:linear-gradient(180deg,#131519,#0e0f13);border:1px solid #6b5f4a;border-radius:4px;box-shadow:0 12px 32px rgba(0,0,0,.45);color:#e8e9ec;padding:10px 12px;font:13px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Inter,sans-serif;text-align:left}
  .notthott-tip .nt-kind{font:700 12px ui-monospace,Menlo,monospace;letter-spacing:.08em;text-transform:uppercase;color:#9aa0a8}
  .notthott-tip .nt-name{font-size:15px;font-weight:650;margin-top:2px;overflow-wrap:anywhere}
  .notthott-tip .nt-fact{color:#d6d9de;margin-top:4px;overflow-wrap:anywhere;white-space:pre-line}
  .notthott-tip .nt-missing{color:#c9a86a;font-size:12px;font-style:italic;margin-top:4px}
  .notthott-tip .nt-prov{border-top:1px solid #23262c;font-size:12px;margin-top:8px;padding-top:6px}
  .source-chip { font-size: 12px; font-family: var(--mono); color: var(--muted); border: 1px solid var(--line); border-radius: 999px; padding: 2px 8px; margin-left: 8px; white-space: nowrap; }
  .sources-sec { margin-top: 28px; }
  .sources-sec h2 { margin-top: 0; }
  .sources-sec h3 { margin: 18px 0 8px; font-size: 15px; font-weight: 600; color: var(--fg); }
  .sources-lead { color: var(--muted); font-size: 13.5px; margin: 6px 0 4px; max-width: 72ch; overflow-wrap: anywhere; }
  .sources-builds { color: var(--dim); font-size: 12px; margin-bottom: 12px; overflow-wrap: anywhere; }
  .sources-sample-lead, .sources-absent, .sources-foot, .sources-attr { color: var(--dim); font-size: 12.5px; margin: 6px 0 10px; max-width: 72ch; overflow-wrap: anywhere; }
  .sources-tablewrap { overflow-x: auto; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); }
  .sources-table { margin-top: 0; font-size: 13px; }
  .sources-table th { width: auto; }
  .sources-table a { display: inline-block; padding: 3px 0; min-height: 24px; }
  .sources-table .num { font-variant-numeric: tabular-nums; }
  .pin-note { color: var(--muted); padding: 0; margin: 0; font-size: 12.5px; overflow-wrap: anywhere; }
  .missing-note, .empty-note { margin-top: 16px; border: 1px solid rgba(201,168,106,.3); background: var(--amber-dim);
    border-radius: var(--radius); padding: 14px 18px; font-size: 13.5px; color: var(--amber); }
  .empty-note { border-color: var(--line2); background: var(--panel); color: var(--muted); }
  .missing-note b, .empty-note b { color: var(--fg); }
  .effects { margin-top: 26px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); overflow: hidden; }
  .effects-head { padding: 13px 18px; border-bottom: 1px solid var(--line); display: flex; align-items: baseline; gap: 12px; flex-wrap: wrap; }
  .effects-head .hint { font-size: 12px; color: var(--dim); }
  .erow { display: grid; grid-template-columns: 130px 1fr auto; gap: 6px 16px; align-items: center;
    padding: 12px 18px; border-bottom: 1px solid var(--line); }
  .erow:last-child { border-bottom: 0; }
  .erow .tok { font-family: var(--mono); font-size: 13px; color: var(--spell); }
  .erow .val { font-size: 13.5px; overflow-wrap: anywhere; }
  .erow .val.unres { color: var(--muted); font-style: italic; }
  .erow .src { font-size: 12px; color: var(--dim); overflow-wrap: anywhere; text-align: right; }
  .erow.audit { color: var(--muted); }
  .erow.audit .tok { color: var(--muted); }
  .effects-foot { padding: 11px 18px; border-top: 1px solid var(--line); font-size: 12.5px; color: var(--dim); }
  .cta { margin-top: 30px; display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
  .cbtn { background: var(--panel); color: var(--fg); border: 1px solid var(--line2); border-radius: 999px;
    padding: 9px 20px; min-height: 32px; font-size: 13.5px; cursor: pointer; font-weight: 600; font-family: inherit; text-decoration: none; display: inline-flex; align-items: center; }
  .cbtn:hover { border-color: var(--accent); color: var(--accent); }
  .ctatext { color: var(--dim); font-size: 12.5px; }
  .answer { max-width: 860px; margin: 26px auto 0; }
  .card { background: var(--panel); border: 1px solid var(--line2); border-radius: var(--radius); padding: 26px 28px; margin-top: 18px; }
  .qecho { font-size: 13px; color: var(--dim); font-style: italic; overflow-wrap: anywhere; }
  .a-main { font-size: 22px; font-weight: 650; margin-top: 10px; overflow-wrap: anywhere; }
  .a-body { margin-top: 8px; font-size: 14.5px; color: var(--muted); overflow-wrap: anywhere; }
  .trace { margin-top: 18px; padding-top: 14px; border-top: 1px dashed var(--line2); display: flex; gap: 8px; flex-wrap: wrap; }
  .t { display: inline-block; font-family: var(--mono); font-size: 12px; color: var(--muted); background: var(--panel2);
    border: 1px solid var(--line); border-radius: 6px; padding: 5px 10px; text-decoration: none; min-height: 24px; overflow-wrap: anywhere; }
  a.t:hover { border-color: var(--line2); color: var(--fg); }
  .missbox { margin-top: 12px; font-size: 13px; color: var(--amber); background: var(--amber-dim);
    border: 1px solid rgba(201,168,106,.25); border-radius: 8px; padding: 10px 14px; }
  .cands { margin-top: 16px; border: 1px solid var(--line); border-radius: 8px; overflow: hidden; }
  .cand { display: flex; align-items: center; gap: 12px; padding: 11px 16px; border-bottom: 1px solid var(--line);
    color: inherit; text-decoration: none; min-height: 24px; flex-wrap: wrap; }
  .cand:last-child { border-bottom: 0; }
  .cand:hover { background: var(--panel2); }
  .cand .meta { font-family: var(--mono); font-size: 12px; color: var(--dim); }
  details { margin-top: 18px; }
  summary { min-height: 28px; padding: 6px 10px; cursor: pointer; font-weight: 650; font-size: 13.5px; color: var(--muted); border: 1px solid var(--line); border-radius: 8px; background: var(--panel); }
  summary:hover { color: var(--fg); }
  .fcard { margin-top: 20px; }
  .fcard .hint { font-size: 12.5px; color: var(--dim); margin-top: 6px; }
  .fgrid { display: grid; gap: 16px; margin-top: 18px; }
  .frow2 { display: grid; grid-template-columns: 170px 1fr; gap: 8px 18px; align-items: start; }
  .lbl { font-size: 13.5px; font-weight: 600; color: #a7adb6; padding-top: 8px; }
  .lbl .req, .lbl .opt { color: var(--dim); font-weight: 400; font-size: 12px; }
  .ctl input, .ctl select, .ctl textarea { width: 100%; background: var(--panel2); color: var(--fg); border: 1px solid var(--line);
    border-radius: 8px; padding: 9px 12px; min-height: 32px; font-family: inherit; font-size: 14px; }
  .ctl textarea { min-height: 72px; resize: vertical; }
  .ctl input:focus, .ctl select:focus, .ctl textarea:focus { outline: 1px solid var(--accent); outline-offset: 1px; border-color: var(--accent); }
  .curval { background: var(--panel2); border: 1px solid var(--line); border-radius: 8px; padding: 9px 12px; font-size: 13.5px; min-height: 32px; overflow-wrap: anywhere; }
  .factions { display: flex; align-items: center; gap: 14px; margin-top: 20px; flex-wrap: wrap; }
  .primary { background: var(--accent); color: #0b1f15; border: 1px solid var(--accent); border-radius: 999px; padding: 9px 20px; min-height: 32px; font-weight: 700; font-size: 13.5px; cursor: pointer; font-family: inherit; }
  .fhint { color: var(--dim); font-size: 12.5px; }
  .steps { display: grid; gap: 12px; margin-top: 14px; }
  .step { display: flex; gap: 12px; font-size: 13.5px; color: var(--muted); }
  .step i { font-style: normal; flex: none; width: 24px; height: 24px; border-radius: 50%; border: 1px solid var(--line2);
    color: var(--accent); display: flex; align-items: center; justify-content: center; font-size: 12px; font-weight: 700; }
  .step b { color: var(--fg); display: block; }
  .two-col { display: grid; grid-template-columns: 1.5fr 1fr; gap: 22px; align-items: start; }
  .muted { color: var(--muted); }
  p, .firstline, .a-body, .state .m, .tt-desc { text-wrap: pretty; }
  .missing { color: #f0a3a3; }
  .empty { color: var(--muted); font-style: italic; }
  .error { color: #f0a3a3; }
  footer { border-top: 1px solid var(--line); margin-top: 56px; padding: 22px 24px 0; text-align: center;
    color: var(--dim); font-size: 12.5px; }
  .kinds { margin-top: 36px; }
  .kinds-h { font-size: 13px; letter-spacing: .08em; text-transform: uppercase; color: var(--muted); font-weight: 700; }
  .kindgrid { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; margin-top: 14px; }
  .kindcard { display: flex; flex-direction: column; gap: 2px; background: var(--panel); border: 1px solid var(--line);
    border-radius: var(--radius); padding: 14px 16px; text-decoration: none; color: var(--fg); min-height: 24px; }
  .kindcard:hover { border-color: var(--accent); }
  .kindcard .kname { font-weight: 650; font-size: 15px; }
  .kindcard .kcount { color: var(--dim); font-size: 12.5px; font-variant-numeric: tabular-nums; }
  .pager { display: flex; gap: 8px; margin-top: 16px; align-items: center; flex-wrap: wrap; }
  .pager .pmeta { color: var(--dim); font-size: 12.5px; }
  .bfilters { display: flex; flex-wrap: wrap; gap: 10px 14px; align-items: end; margin-top: 16px;
    border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); padding: 14px 16px; }
  .bfilters label { display: flex; flex-direction: column; gap: 4px; font-size: 12.5px; color: var(--dim); }
  .bfilters select, .bfilters input { background: var(--panel2); color: var(--fg); border: 1px solid var(--line);
    border-radius: 8px; padding: 7px 10px; min-height: 28px; font-family: inherit; font-size: 13px; max-width: 100%; }
  .bfilters input[type="number"] { width: 7.5em; }
  .bfilters .bf-btn { background: var(--panel2); color: var(--fg); border: 1px solid var(--line2);
    border-radius: 8px; padding: 7px 14px; min-height: 28px; font-family: inherit; font-size: 13px; cursor: pointer; }
  .bfilters .bf-clear { font-size: 13px; padding: 6px 2px; }
  .rep-tablewrap { margin-top: 16px; }
  .rep-table th { width: auto; font-size: 12.5px; }
  .rep-table td { font-size: 13.5px; }
  .rep-table .num { font-variant-numeric: tabular-nums; white-space: nowrap; }
  .rep-id { font-family: var(--mono); font-size: 12.5px; color: var(--muted); }
  .rep-chip { display: inline-block; font-family: var(--mono); font-size: 11.5px; color: var(--muted); border: 1px solid var(--line2); border-radius: 999px; padding: 2px 8px; white-space: nowrap; }
  .rep-internal { display: inline-block; font-family: var(--mono); font-size: 11px; color: var(--dim); border: 1px solid var(--line); border-radius: 999px; padding: 2px 8px; margin-left: 8px; white-space: nowrap; vertical-align: middle; }
  .rep-gap { color: var(--amber); }
  .rep-prov { margin-top: 14px; }
  .rep-prov p { margin-top: 8px; font-size: 13px; color: var(--muted); overflow-wrap: anywhere; }
  .rep-prov code { font-family: var(--mono); font-size: 12px; color: var(--fg); }
  .wrap-wide section { margin-top: 26px; }
  @media (max-width: 640px) {
    .rep-table thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
    .rep-table, .rep-table tbody, .rep-table tr, .rep-table td { display: block; width: 100%; }
    .rep-table tr { border: 1px solid var(--line); border-radius: var(--radius); background: var(--panel); padding: 8px 14px; margin-bottom: 10px; }
    .rep-table td { border-bottom: 0; padding: 5px 0; }
    .rep-table td::before { content: attr(data-label); display: block; font-size: 11px; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--dim); margin-bottom: 2px; }
    .rep-table .num { white-space: normal; }
  }
  .srow .bdet { color: var(--dim); font-size: 12.5px; min-width: 0; overflow-wrap: anywhere; }
  footer .disclaimer { max-width: 72ch; margin: 12px auto 0; line-height: 1.6; }
  footer > div { max-width: 72ch; margin: 0 auto; overflow-wrap: anywhere; }
  li { margin-left: 1.2rem; }
  li a { display: inline-block; padding: 6px 4px; }
  .inline-form { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
  .inline-form select, .inline-form input { background: var(--panel2); color: var(--fg); border: 1px solid var(--line);
    border-radius: 8px; padding: 7px 10px; min-height: 28px; font-family: inherit; font-size: 13px; }
  @media (max-width: 720px) {
    .nav-inner { flex-wrap: wrap; padding: 6px 12px; gap: 2px 10px; }
    .logo { padding: 4px 2px; }
    nav .navlinks { gap: 8px; }
    nav .navlinks a, nav .navlinks .nolink { font-size: 12.5px; }
    .minibar { min-height: 32px; }
    .miniwrap { flex: 1 1 140px; width: auto; margin-left: 0; }
    .minidrop { min-width: 0; }
    main { padding: 24px 16px 40px; }
    .hero-h { font-size: 30px; margin-top: 24px; }
    .omni kbd { display: none; }
    .hero-detail { scroll-margin-top: 140px; flex-direction: column; }
    .ttcard { width: 100%; max-width: 320px; }
    .titleblock { min-width: 0; }
    .frow { grid-template-columns: 1fr; }
    .frow2 { grid-template-columns: 1fr; }
    .erow { grid-template-columns: 110px 1fr; }
    .erow .srcwrap { grid-column: 1 / -1; }
    .two-col { grid-template-columns: 1fr; }
    .card { padding: 20px 18px; }
    footer { padding: 22px 16px 0; }
    .kindgrid { grid-template-columns: 1fr; }
    .srow, .row, .mrow { flex-wrap: wrap; }
    th { width: auto; }
    footer { padding-left: 16px; padding-right: 16px; }
    footer .disclaimer { padding-left: 0; padding-right: 0; }
  }
  .model-section { margin-top: 28px; }
  .model-section h2 { margin-bottom: 4px; font-size: 20px; }
  .model-frame { margin-top: 12px; border: 1px solid var(--line); border-radius: var(--radius);
    background: var(--panel); overflow: hidden; }
  .model-canvas-wrap { position: relative; aspect-ratio: 16 / 10; background: var(--bg); }
  .model-canvas-wrap canvas { display: block; width: 100%; height: 100%; }
  .model-canvas-wrap canvas:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .model-canvas-wrap[data-state="loading"] { background: var(--panel2); }
  .model-status { padding: 12px 16px; font-size: 13px; color: var(--muted); }
  .model-status button { font-family: inherit; font-size: 12.5px; font-weight: 600; color: var(--fg);
    background: var(--panel2); border: 1px solid var(--line2); border-radius: 7px; padding: 7px 12px;
    min-height: 32px; cursor: pointer; margin-left: 8px; }
  .model-status button:hover { border-color: var(--accent); color: var(--accent); }
  .model-status button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .model-controls { display: flex; gap: 8px; flex-wrap: wrap; padding: 10px 12px; border-top: 1px solid var(--line); }
  .model-controls button { font-family: inherit; font-size: 12.5px; font-weight: 600; color: var(--fg);
    background: var(--panel2); border: 1px solid var(--line2); border-radius: 7px; padding: 7px 12px;
    min-height: 32px; cursor: pointer; }
  .model-controls button:hover { border-color: var(--accent); color: var(--accent); }
  .model-controls button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .model-table { margin-top: 14px; }
  .model-empty { margin-top: 12px; border: 1px solid var(--line); border-radius: var(--radius);
    background: var(--panel); padding: 16px 18px; }
  .model-empty .state-title { font-size: 16px; font-weight: 650; }
  .model-empty p { margin-top: 8px; font-size: 13.5px; color: var(--muted); overflow-wrap: anywhere; }
  .model-empty code { font-family: var(--mono); font-size: 12px; color: var(--fg); }
  .coverage-firstline { max-width: 65ch; overflow-wrap: anywhere; }
  .coverage-firstline code { overflow-wrap: anywhere; }
  .coverage-pre { margin-top: 12px; border: 1px solid var(--line); border-radius: var(--radius);
    background: var(--panel); padding: 14px 16px; font-family: var(--mono); font-size: 12px;
    overflow-x: auto; white-space: pre; color: var(--muted); }
"""

_SHELL_JS = r"""
(function () {
  var drawer = document.getElementById('drawer');
  var btn = document.getElementById('buildBtn');
  if (btn && drawer) {
    btn.addEventListener('click', function () {
      var open = drawer.classList.toggle('open');
      btn.setAttribute('aria-expanded', open ? 'true' : 'false');
    });
  }
  var QUALITY = {0:'#9d9d9d',1:'#ffffff',2:'#1eff00',3:'#3d8fe8',4:'#b06ae8',5:'#ff8000'};
  var ROUTES = {item: 'items', spell: 'spells', quest: 'quests', npc: 'npcs', object: 'objects', zone: 'zones', faction: 'factions', reputation: 'factions', item_set: 'item-sets', dungeon: 'dungeons'};
  var ICON_PREFIX = __ICONS_PREFIX__;
  function isQuestion(q) {
    return /\?\s*$/.test(q)
      || /^\s*(what|who|does|is|how|where|when|which|compare)\b/i.test(q)
      || /\brare\s+(?:mobs|creatures|monsters|npcs?)\b/i.test(q);
  }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text != null) n.textContent = text;
    return n;
  }
  function iconTile(iconId, cls) {
    var tile = el('span', cls || 'mtile');
    tile.setAttribute('aria-hidden', 'true');
    tile.appendChild(el('span', 'noicon', '?'));
    if (iconId && ICON_PREFIX) {
      var im = document.createElement('img');
      im.alt = '';
      im.src = ICON_PREFIX + encodeURIComponent(iconId) + '.png';
      im.addEventListener('error', function () { im.remove(); });
      tile.appendChild(im);
    }
    return tile;
  }
  function closeDrop(drop) { if (drop) drop.classList.remove('show'); }
  function wire(input) {
    var wrap = input.closest('.omniwrap,.miniwrap');
    if (!wrap) return;
    var drop = wrap.querySelector('.drop,.minidrop');
    var pill = wrap.querySelector('.mode-pill,.mpill');
    var clearBtn = wrap.querySelector('.qclear');
    var form = wrap.querySelector('form');
    var timer = null;
    var activeIdx = -1;
    if (drop) {
      drop.setAttribute('role', 'listbox');
      if (!drop.id) drop.id = 'omnibar-listbox';
      input.setAttribute('role', 'combobox');
      input.setAttribute('aria-haspopup', 'listbox');
      input.setAttribute('aria-autocomplete', 'list');
      input.setAttribute('aria-controls', drop.id);
      input.setAttribute('aria-expanded', 'false');
    }
    function options() {
      return drop ? Array.prototype.slice.call(drop.querySelectorAll('[role="option"]')) : [];
    }
    function clearActive() {
      activeIdx = -1;
      options().forEach(function (o) { o.classList.remove('active'); o.setAttribute('aria-selected', 'false'); });
      input.removeAttribute('aria-activedescendant');
    }
    function setActive(i) {
      var opts = options();
      if (!opts.length) return;
      activeIdx = ((i % opts.length) + opts.length) % opts.length;
      opts.forEach(function (o, j) {
        var on = j === activeIdx;
        o.classList.toggle('active', on);
        o.setAttribute('aria-selected', on ? 'true' : 'false');
      });
      input.setAttribute('aria-activedescendant', opts[activeIdx].id);
    }
    function closeList() {
      if (drop) drop.classList.remove('show');
      input.setAttribute('aria-expanded', 'false');
      clearActive();
    }
    function setPill(q) {
      if (!pill) return;
      var ask = isQuestion(q);
      pill.textContent = ask ? 'ASK' : 'SEARCH';
      pill.classList.toggle('ask', ask);
      pill.setAttribute('aria-label', ask ? 'Ask this question' : 'Search');
    }
    function go(q) {
      q = q.trim();
      if (!q) return;
      if (isQuestion(q)) { window.location.href = '/ask?q=' + encodeURIComponent(q); }
      else { window.location.href = '/search?q=' + encodeURIComponent(q); }
    }
    function render(q, results) {
      if (!drop) return;
      drop.textContent = '';
      if (isQuestion(q)) {
        var ar = el('a', 'ask-row');
        ar.setAttribute('role', 'option');
        ar.setAttribute('aria-selected', 'false');
        ar.href = '/ask?q=' + encodeURIComponent(q);
        ar.appendChild(el('span', 'tag', 'Ask'));
        ar.appendChild(el('span', 'q', '\u201C' + q + '\u201D'));
        ar.appendChild(el('span', 'go', 'answer \u21B5'));
        drop.appendChild(ar);
      }
      if (!results.length) {
        drop.appendChild(el('div', 'empty-row', 'No matches in this build.'));
      }
      results.slice(0, 8).forEach(function (r) {
        var a = el('a', (drop.classList.contains('minidrop') ? 'mrow' : 'row'));
        a.setAttribute('role', 'option');
        a.setAttribute('aria-selected', 'false');
        a.href = r.path || ('/' + (ROUTES[r.kind] || 'items') + '/' + encodeURIComponent(r.id));
        a.appendChild(iconTile(r.icon_id, drop.classList.contains('minidrop') ? 'mtile' : 'ric'));
        var kind = el('span', 'kind' + (r.kind === 'spell' ? ' spell' : ''), r.kind);
        a.appendChild(kind);
        var name = el('span', 'n', r.name || ('#' + r.id));
        if (r.kind === 'item' && QUALITY[r.quality_id]) name.style.color = QUALITY[r.quality_id];
        if (r.kind === 'spell') name.style.color = '#8fb3e8';
        a.appendChild(name);
        var idSpan = el('span', 'id', '#' + r.id);
        idSpan.setAttribute('aria-hidden', 'true');
        a.appendChild(idSpan);
        drop.appendChild(a);
      });
      var va = el('a', 'viewall', 'View all search results \u2192');
      va.href = '/search?q=' + encodeURIComponent(q);
      drop.appendChild(va);
      options().forEach(function (o, i) { o.id = drop.id + '-opt-' + i; });
      clearActive();
      drop.classList.add('show');
      input.setAttribute('aria-expanded', 'true');
    }
    setPill(input.value);
    function syncClear() {
      if (clearBtn) clearBtn.classList.toggle('show', input.value !== '');
    }
    syncClear();
    // RED-3: select the existing query on focus so re-searching replaces it
    // instead of appending ("thunderfuryrobes"). Defer via rAF and, for a
    // re-click on an already-focused field, select on mouseup with
    // preventDefault so we do not fight the click that sets the caret.
    input.addEventListener('focus', function () {
      if (!input.value) return;
      requestAnimationFrame(function () { input.select(); });
    });
    input.addEventListener('mouseup', function (ev) {
      if (input.value && document.activeElement === input) {
        ev.preventDefault();
        input.select();
      }
    });
    if (clearBtn) clearBtn.addEventListener('click', function () {
      input.value = '';
      if (timer) clearTimeout(timer);
      closeList();
      setPill('');
      syncClear();
      var hint = document.getElementById('askHint');
      if (hint) hint.classList.remove('show');
      if (window.history && window.history.replaceState) {
        window.history.replaceState(null, '', window.location.pathname);
      }
      input.focus();
    });
    input.addEventListener('input', function () {
      syncClear();
      var q = input.value;
      setPill(q);
      var hint = document.getElementById('askHint');
      if (hint) hint.classList.toggle('show', isQuestion(q));
      if (timer) clearTimeout(timer);
      clearActive();
      if (drop) drop.textContent = '';
      if (!q.trim()) { closeList(); return; }
      timer = setTimeout(function () {
        fetch('/api/v1/search?q=' + encodeURIComponent(q.trim()) + '&limit=8')
          .then(function (r) { return r.ok ? r.json() : { results: [] }; })
          .then(function (data) { if (input.value === q) render(q, data.results || []); })
          .catch(function () { /* dropdown is a preview; the page still submits */ });
      }, 150);
    });
    if (drop) drop.addEventListener('mouseover', function (ev) {
      var row = ev.target.closest ? ev.target.closest('[role="option"]') : null;
      if (row) { var i = options().indexOf(row); if (i >= 0) setActive(i); }
    });
    input.addEventListener('keydown', function (ev) {
      var opts = options();
      var open = drop && drop.classList.contains('show');
      if (ev.key === 'ArrowDown' && opts.length) {
        ev.preventDefault();
        if (!open) { drop.classList.add('show'); input.setAttribute('aria-expanded', 'true'); }
        setActive(activeIdx < 0 || activeIdx >= opts.length ? 0 : activeIdx + 1);
      } else if (ev.key === 'ArrowUp' && opts.length) {
        ev.preventDefault();
        if (!open) { drop.classList.add('show'); input.setAttribute('aria-expanded', 'true'); }
        setActive(activeIdx < 0 || activeIdx >= opts.length ? opts.length - 1 : activeIdx - 1);
      } else if (ev.key === 'Home' && opts.length && open) {
        ev.preventDefault(); setActive(0);
      } else if (ev.key === 'End' && opts.length && open) {
        ev.preventDefault(); setActive(opts.length - 1);
      } else if (ev.key === 'Escape') {
        closeList();
      } else if (ev.key === 'Enter') {
        if (activeIdx >= 0 && opts[activeIdx]) {
          ev.preventDefault();
          window.location.href = opts[activeIdx].href;
        } else if (!form) { ev.preventDefault(); go(input.value); }
      }
    });
    if (pill) pill.addEventListener('click', function () { go(input.value); });
    if (form) form.addEventListener('submit', function (ev) {
      var opts = options();
      if (activeIdx >= 0 && opts[activeIdx] && drop.classList.contains('show')) {
        ev.preventDefault();
        window.location.href = opts[activeIdx].href;
      } else if (isQuestion(input.value)) { ev.preventDefault(); go(input.value); }
    });
    document.addEventListener('click', function (ev) {
      if (!wrap.contains(ev.target)) closeList();
    });
  }
  document.querySelectorAll('.omni input, .minibar input').forEach(wire);
  document.querySelectorAll('.ex[data-q]').forEach(function (b) {
    b.addEventListener('click', function () {
      var hero = document.querySelector('.omniwrap input');
      if (!hero) return;
      hero.value = b.getAttribute('data-q');
      hero.dispatchEvent(new Event('input', { bubbles: true }));
      hero.focus();
    });
  });
  document.addEventListener('keydown', function (ev) {
    var tag = (ev.target && ev.target.tagName) || '';
    if (ev.key === '/' && tag !== 'INPUT' && tag !== 'TEXTAREA' && tag !== 'SELECT') {
      var first = document.querySelector('.omni input, .minibar input');
      if (first) { ev.preventDefault(); first.focus(); }
    }
  });
  document.querySelectorAll('.frow').forEach(function (row) {
    row.addEventListener('click', function () { row.classList.toggle('open'); });
  });
  document.querySelectorAll('.tab[data-f]').forEach(function (tab) {
    tab.addEventListener('click', function () {
      document.querySelectorAll('.tab[data-f]').forEach(function (t) { t.classList.toggle('on', t === tab); });
      var f = tab.getAttribute('data-f');
      document.querySelectorAll('.srow[data-kind]').forEach(function (r) {
        var show = (f === 'all' || r.getAttribute('data-kind') === f) ? '' : 'none';
        r.style.display = show;
        if (r.parentElement && r.parentElement.tagName === 'LI') r.parentElement.style.display = show;
      });
    });
  });
})();
"""

# Attribution carried by every embed tooltip (FEATURES §6.6, owner ruling Q6).
# The script prefers the build version from the fetched record itself and
# falls back to this pinned-build string when a record carries no build.
EMBED_ATTRIBUTION = "Data: Notthott · WoW: Forever 1.60.1.71619"

_EMBED_JS = r"""
(function () {
  'use strict';
  var KINDS = { item: 'items', spell: 'spells', quest: 'quests', npc: 'npcs', object: 'objects' };
  var QUALITY = { 0: '#9d9d9d', 1: '#ffffff', 2: '#1eff00', 3: '#3d8fe8', 4: '#b06ae8', 5: '#ff8000', 6: '#e6cc80', 7: '#00ccff' };
  var FALLBACK_ATTRIBUTION = 'Data: Notthott · WoW: Forever 1.60.1.71619';
  var base = '';
  try {
    var script = document.currentScript;
    if (script && script.src) base = new URL(script.src).origin;
  } catch (e) { /* fall through to the page origin */ }
  if (!base) base = window.location.origin;

  var style = document.createElement('style');
  style.textContent =
    '.notthott-tip{position:fixed;z-index:9999;max-width:min(320px,calc(100vw - 16px));' +
    'background:linear-gradient(180deg,#131519,#0e0f13);border:1px solid #6b5f4a;border-radius:4px;' +
    'box-shadow:0 12px 32px rgba(0,0,0,.45);color:#e8e9ec;padding:10px 12px;' +
    'font:13px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Inter,sans-serif;text-align:left}' +
    '.notthott-tip .nt-kind{font:700 12px ui-monospace,Menlo,monospace;letter-spacing:.08em;' +
    'text-transform:uppercase;color:#9aa0a8}' +
    '.notthott-tip .nt-name{font-size:15px;font-weight:650;margin-top:2px;overflow-wrap:anywhere}' +
    '.notthott-tip .nt-fact{color:#d6d9de;margin-top:4px;overflow-wrap:anywhere;white-space:pre-line}' +
    '.notthott-tip .nt-missing{color:#c9a86a;font-size:12px;font-style:italic;margin-top:4px}' +
    '.notthott-tip .nt-prov{border-top:1px solid #23262c;font-size: 12px;margin-top:8px;padding-top:6px}' +
    '.notthott-tip .nt-prov a{color:#5eb98a;text-decoration:none}' +
    '.notthott-tip .nt-prov a:hover{text-decoration:underline}';
  document.head.appendChild(style);

  var tip = document.createElement('div');
  tip.className = 'notthott-tip';
  tip.id = 'notthott-tip';
  tip.setAttribute('role', 'tooltip');
  tip.hidden = true;
  document.body.appendChild(tip);

  var cache = {};
  var current = null;

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text != null) n.textContent = text;
    return n;
  }

  function parseSpec(elmt) {
    var raw = elmt.getAttribute('data-notthott') || '';
    var parts = raw.split(':');
    if (parts.length !== 2) return null;
    var kind = parts[0].trim();
    var id = parts[1].trim();
    if (!KINDS[kind] || !/^\d+$/.test(id)) return null;
    return { kind: kind, id: id };
  }

  function factsFor(rec) {
    var f = rec.fields || {};
    var out = [];
    function line(v) { if (v != null && v !== '') out.push(String(v)); }
    if (rec.kind === 'item') {
      if (f.item_level != null) line('Item Level ' + f.item_level);
      if (f.required_level != null) line(f.required_level === 0 ? 'No minimum level' : 'Requires Level ' + f.required_level);
      line(f.description);
    } else if (rec.kind === 'spell') {
      line(f.subtext); line(f.description); line(f.aura_description);
    } else if (rec.kind === 'quest') {
      if (f.level != null) line('Level ' + f.level + ' quest');
      line(f.objective_text);
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
    } else if (rec.kind === 'npc') {
      if (f.level != null && f.level !== '') line('Level ' + f.level);
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
      if (f.spawns && f.spawns.point_count != null) line(f.spawns.point_count + ' spawn point(s) recorded');
      if (f.gives_quests && f.gives_quests.length) line('Gives ' + f.gives_quests.length + ' quest(s)');
    } else if (rec.kind === 'object') {
      if (f.zone_id != null) line(f.zone_name ? 'Zone: ' + f.zone_name + ' (ID ' + f.zone_id + ')' : 'Zone ID ' + f.zone_id + ' (name not resolved)');
      if (f.spawns && f.spawns.point_count != null) line(f.spawns.point_count + ' spawn point(s) recorded');
      if (f.linked_quests && f.linked_quests.length) line('Linked to ' + f.linked_quests.length + ' quest(s)');
    } else {
      line(f.name || f.title); line(f.description || f.objective_text);
    }
    return out;
  }

  function recordUrl(rec) {
    return base + '/' + (KINDS[rec.kind] || 'items') + '/' + encodeURIComponent(rec.id);
  }

  function render(rec, anchor) {
    tip.textContent = '';
    var f = rec.fields || {};
    tip.appendChild(el('div', 'nt-kind', rec.kind + ' · ' + rec.id));
    var name;
    if (rec.availability === 'not_available') {
      name = 'Not available in this build';
    } else {
      name = f.name || f.title || (rec.kind + ' ' + rec.id);
    }
    var nameEl = el('div', 'nt-name', String(name));
    if (rec.kind === 'item' && QUALITY[f.quality_id]) nameEl.style.color = QUALITY[f.quality_id];
    if (rec.kind === 'spell') nameEl.style.color = '#8fb3e8';
    tip.appendChild(nameEl);
    if (rec.availability === 'not_available') {
      tip.appendChild(el('div', 'nt-fact', 'No ' + rec.kind + ' record with ID ' + rec.id + ' in this build.'));
    } else {
      factsFor(rec).forEach(function (fact) { tip.appendChild(el('div', 'nt-fact', fact)); });
      if (rec.missing && rec.missing.length) {
        tip.appendChild(el('div', 'nt-missing', 'Some fields are not available in this build.'));
      }
    }
    var build = rec.build && rec.build.version;
    var attribution = build ? 'Data: Notthott · WoW: Forever ' + build : FALLBACK_ATTRIBUTION;
    var link = el('a', null, attribution);
    link.href = recordUrl(rec);
    var prov = el('div', 'nt-prov');
    prov.appendChild(link);
    tip.appendChild(prov);
    tip.hidden = false;
    anchor.setAttribute('aria-describedby', tip.id);
    position(anchor);
  }

  function position(anchor) {
    var rect = anchor.getBoundingClientRect();
    var w = tip.offsetWidth;
    var h = tip.offsetHeight;
    var left = Math.min(Math.max(8, rect.left), Math.max(8, window.innerWidth - w - 8));
    var top = rect.bottom + 8;
    if (top + h > window.innerHeight - 8) top = rect.top - h - 8;
    if (top < 8) top = 8;
    tip.style.left = left + 'px';
    tip.style.top = top + 'px';
  }

  function hide() {
    if (current) current.removeAttribute('aria-describedby');
    current = null;
    tip.hidden = true;
  }

  function fetchRecord(spec) {
    var key = spec.kind + ':' + spec.id;
    if (!cache[key]) {
      var url = base + '/api/v1/' + KINDS[spec.kind] + '/' + encodeURIComponent(spec.id);
      cache[key] = fetch(url, { credentials: 'omit' })
        .then(function (r) { return r.json(); })
        .catch(function () {
          return { kind: spec.kind, id: Number(spec.id), availability: 'not_available', fields: {}, build: null };
        });
    }
    return cache[key];
  }

  function show(anchor) {
    var spec = parseSpec(anchor);
    if (!spec) return;
    if (anchor.tagName !== 'A' && !anchor.hasAttribute('tabindex')) {
      anchor.setAttribute('tabindex', '0');
    }
    current = anchor;
    fetchRecord(spec).then(function (rec) {
      if (current === anchor) render(rec, anchor);
    });
  }

  function anchorFor(ev) {
    var t = ev.target;
    if (!t || !t.closest) return null;
    return t.closest('[data-notthott]');
  }

  function init() { /* delegation below needs no per-element wiring */ }

  // Event delegation: links present at load and links added later both work.
  document.addEventListener('mouseover', function (ev) {
    var anchor = anchorFor(ev);
    if (anchor && anchor !== current) show(anchor);
  });
  document.addEventListener('mouseout', function (ev) {
    var anchor = anchorFor(ev);
    if (anchor && (!ev.relatedTarget || !anchor.contains(ev.relatedTarget))) hide();
  });
  document.addEventListener('focusin', function (ev) {
    var anchor = anchorFor(ev);
    if (anchor) show(anchor);
  });
  document.addEventListener('focusout', function (ev) {
    var anchor = anchorFor(ev);
    if (anchor && (!ev.relatedTarget || !anchor.contains(ev.relatedTarget))) hide();
  });
  document.addEventListener('click', function (ev) {
    var anchor = anchorFor(ev);
    if (!anchor) return;
    var coarse = window.matchMedia && window.matchMedia('(pointer: coarse)').matches;
    if (coarse && current !== anchor) { ev.preventDefault(); show(anchor); }
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape') hide();
  });
  window.addEventListener('resize', hide);
  window.addEventListener('scroll', hide, true);

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
"""

_EMBED_PRE_STYLE = (
    ' style="overflow:auto;background:var(--panel);border:1px solid var(--line);'
    'border-radius:8px;padding:14px 16px;font-size:13px;line-height:1.6"'
)


def _embed_html(build_version: str) -> str:
    """Docs page for the embed script (FEATURES §6.6). Static apart from the
    build string, which comes from the export meta when the DB is readable."""
    attribution = f"Data: Notthott · WoW: Forever {escape(build_version)}"
    usage = escape(
        '<script src="https://notthott.example/embed/tooltips.js" defer></script>\n'
        '<a href="https://notthott.example/items/19019" data-notthott="item:19019">Thunderfury</a>\n'
        '<a href="https://notthott.example/spells/1" data-notthott="spell:1">A spell</a>\n'
        '<a href="https://notthott.example/quests/9001" data-notthott="quest:9001">A quest</a>\n'
        '<a href="https://notthott.example/npcs/111" data-notthott="npc:111">An NPC</a>\n'
        '<a href="https://notthott.example/objects/555" data-notthott="object:555">An object</a>'
    )
    rows = "".join(
        f"<tr><th>{escape(kind)}</th><td><code>data-notthott=\"{escape(kind)}:19019\"</code></td>"
        f"<td><code>/api/v1/{escape(plural)}/&#123;id&#125;</code> → <code>/{escape(plural)}/&#123;id&#125;</code></td></tr>"
        for kind, plural in KIND_ROUTES.items()
    )
    body = f"""
<div class="wrap-detail">
<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>Embed</div>
<h1 style="margin-top:20px">Embeddable tooltips</h1>
<p style="margin-top:10px;font-size:15px">Mark any link with a <code>data-notthott</code>
attribute and load one script. Hovering, focusing, or (on touch screens) tapping the
link shows a tooltip fetched from this server's read-only JSON API: the record name
(coloured by the item quality in the data), key facts, and an honest provenance line.
No API key, no cookies, no analytics.</p>
<pre{_EMBED_PRE_STYLE}><code>{usage}</code></pre>
<h2 style="margin-top:26px">The five kinds</h2>
<table><tr><th>Kind</th><th>Attribute value</th><th>JSON → record page</th></tr>{rows}</table>
<h2 style="margin-top:26px">How it behaves</h2>
<ul style="margin-top:10px;font-size:14px;line-height:1.8">
<li>Shows on <b>hover</b> and on <b>keyboard focus</b>; <b>Escape</b> hides it. On touch
screens the first tap shows the tooltip and the next tap follows the link.</li>
<li>Works at 390px wide: the tooltip is capped at the viewport width and kept on screen.</li>
<li>Fetches <code>GET /api/v1/&lt;kind&gt;s/&lt;id&gt;</code> from the same origin that served
<code>tooltips.js</code>, with credentials omitted. CORS is <code>GET</code>/<code>HEAD</code> only.</li>
<li>An unknown ID renders an explicit “Not available in this build” tooltip — never invented data.</li>
</ul>
<h2 style="margin-top:26px">Attribution</h2>
<p style="margin-top:10px;font-size:14px">Every tooltip carries this line, linked to the record page:</p>
<p style="margin-top:8px;font-size:14px"><b>{attribution}</b></p>
<p style="margin-top:10px;font-size:14px">Keep it. The full machine-readable contract is at
<a href="/api/v1/openapi.json">/api/v1/openapi.json</a>.</p>
<h2 style="margin-top:26px">Try it here</h2>
<p style="margin-top:10px;font-size:14px">This live example uses the same script and the same
<code>item:19019</code> pattern:
<a href="/items/19019" data-notthott="item:19019">Thunderfury, Blessed Blade of the Windseeker</a>
(hover, focus, or tap). Unknown IDs say so:
<a href="/items/999999999" data-notthott="item:999999999">an unknown item ID</a>.</p>
</div>
<script src="/embed/tooltips.js" defer></script>
"""
    return body


def _html_page(title: str, body: str, *, drawer_html: str = "", icons_enabled: bool = False, full_title: bool = False) -> str:
    if not drawer_html:
        drawer_html = (
            '<div class="drawer-inner"><div>Build banner<b>record pages carry the build</b></div>'
            "<div>Provenance<b>shown per record, behind each row</b></div></div>"
        )
    title_text = escape(title) if full_title else f"{escape(title)} — Notthott"
    shell_js = _SHELL_JS.replace("__ICONS_PREFIX__", "'/icons/'" if icons_enabled else "''")
    return f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{title_text}</title>
<style>{_SHELL_CSS}</style>
</head>
<body>
<nav class="top">
  <div class="nav-inner">
    <a class="logo" href="/">Notth<em>ott</em></a>
    <div class="miniwrap"><div class="minibar"><input type="text" placeholder="Search, or ask…" autocomplete="off" spellcheck="false" aria-label="Search, or ask" role="combobox" aria-expanded="false" aria-haspopup="listbox" aria-autocomplete="list" aria-controls="omnibar-listbox-mini"><button type="button" class="mpill" aria-label="Search">SEARCH</button></div><div class="minidrop" id="omnibar-listbox-mini" role="listbox"></div></div>
    <span class="navlinks"><a href="/quests">Quests</a><a href="/spells">Spells</a><a href="/items">Items</a><a href="/npcs">NPCs</a><a href="/objects">Objects</a><a href="/zones">Zones</a><a href="/dungeons">Dungeons</a><a href="/item-sets">Sets</a><a href="/reputation">Reputation</a><a href="/coverage">Coverage</a><a href="/ask">Ask</a><a href="/corrections">Corrections</a><a class="navsec" href="/embed">Embed</a><a class="navsec" href="/api/v1/openapi.json">API</a></span>
    <button type="button" class="build-chip" id="buildBtn" aria-expanded="false" aria-controls="drawer"><span class="pulse"></span>Details</button>
  </div>
  <div class="drawer" id="drawer">{drawer_html}</div>
</nav>
<main>
{body}
</main>
<footer>
  <div>Deterministic answers only — no guessing. Every value traces to a row in the pinned export.</div>
  <p class="disclaimer">{escape(_FOOTER_DISCLAIMER)}</p>
</footer>
<script>{shell_js}</script>
</body>
</html>"""


def _banner_html(conn: sqlite3.Connection, code: dict[str, str] | None = None) -> str:
    """Build metadata for the header Details drawer (behind disclosure)."""
    if code is None:
        code = manifest.resolve_code_sha()
    code_short = code.get("short") or "unknown"
    code_title = code.get("sha") or ""
    m = schema.meta(conn)
    build = m.get("build_version") or "unknown"
    key = m.get("build_key") or "—"
    locale = m.get("locale") or "—"
    status = m.get("dbcache_status") or "missing"
    sha = m.get("dbcache_sha256") or ""
    sha = f"{sha[:12]}…" if sha else "—"
    exported = m.get("exported_at") or "—"
    tool = f"forever-db {m.get('tool_version')}" if m.get("tool_version") else "—"
    return (
        '<div class="drawer-inner">'
        f"<div>Build banner<b>{escape(build)}</b></div>"
        f"<div>Build key<b>{escape(key)}</b></div>"
        f'<div>Code<b title="{escape(code_title, quote=True)}">{escape(code_short)}</b></div>'
        f"<div>Locale<b>{escape(locale)}</b></div>"
        f"<div>Hotfix state<b>{escape(status)} · {escape(sha)}</b></div>"
        f"<div>Exported<b>{escape(exported)}</b></div>"
        f"<div>Tool<b>{escape(tool)}</b></div>"
        "</div>"
    )

from .search_merge import merge_search_rows


def _search_row_fields(
    conn: sqlite3.Connection, rows: list[tuple[str, int, str | None]]
) -> list[dict[str, object]]:
    """Build the JSON search hits, adding the display fields clients need.

    Ranking/capping stays in ``search_merge.merge_search_rows`` (which speaks
    ``(kind, id, name)``); this only decorates the final capped page with the
    two fields the site used to fetch a whole detail record per row for:

    * ``quality_id`` — from ``ItemSparse.ItemSparseOverallQualityID``. Null when
      the item has no sparse row: quality is unknown, not a guess.
    * ``icon_id`` — items use ``Item.IconFileDataID``; spells use
      ``SpellMisc.SpellIconFileDataID``. The export has no SpellIcon table, but
      SpellMisc carries the FDID keyed by SpellID and the pinned export has one
      distinct icon per spell, so it is a single grouped lookup rather than a
      per-row detail fetch. If a slim export lacks SpellMisc, spell icons are
      reported as null instead of failing the route.

    Both lookups are batched over the capped page. A stored 0 FileDataID is the
    client's "no icon" sentinel, not a usable file ID, so it is reported as
    null rather than as a fake icon.
    """
    item_ids = [ident for kind, ident, _name in rows if kind == "item"]
    spell_ids = [ident for kind, ident, _name in rows if kind == "spell"]

    item_fields: dict[int, dict[str, object]] = {}
    if item_ids:
        marks = ",".join("?" * len(item_ids))
        for row in conn.execute(
            f"""
            SELECT i.ID AS id, i.IconFileDataID AS icon_id, s.OverallQualityID AS quality_id
            FROM Item i LEFT JOIN ItemSparse s ON s.ID = i.ID
            WHERE i.ID IN ({marks})
            """,
            item_ids,
        ):
            item_fields[int(row["id"])] = {
                "quality_id": row["quality_id"],
                "icon_id": row["icon_id"] or None,
            }

    spell_icons: dict[int, object] = {}
    if spell_ids:
        has_spell_misc = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'SpellMisc'"
        ).fetchone()
        if has_spell_misc:
            marks = ",".join("?" * len(spell_ids))
            # MAX() collapses the extra DifficultyID rows some spells carry;
            # the pinned export has one distinct icon per spell, so this is
            # deterministic rather than a choice between competing icons.
            for row in conn.execute(
                f"SELECT SpellID AS id, MAX(SpellIconFileDataID) AS icon_id "
                f"FROM SpellMisc WHERE SpellID IN ({marks}) GROUP BY SpellID",
                spell_ids,
            ):
                spell_icons[int(row["id"])] = row["icon_id"] or None

    hits: list[dict[str, object]] = []
    for kind, ident, name in rows:
        path = _record_path(kind, ident)
        if kind == "item":
            fields = item_fields.get(int(ident), {"quality_id": None, "icon_id": None})
            hits.append(
                {
                    "kind": kind,
                    "id": ident,
                    "name": name,
                    "path": path,
                    "quality_id": fields["quality_id"],
                    "icon_id": fields["icon_id"],
                }
            )
        else:
            hits.append(
                {
                    "kind": kind,
                    "id": ident,
                    "name": name,
                    "path": path,
                    "quality_id": None,
                    "icon_id": spell_icons.get(int(ident)) if kind == "spell" else None,
                }
            )
    return hits


def _world_candidates(
    wconn: sqlite3.Connection, query: str, limit: int
) -> dict[str, list[tuple[str | None, int]]]:
    """Per-kind world candidates with the same tier ORDER BY as item/spell.

    Cap-before-merge: each kind's SQL is limited to ``limit`` after ordering
    by exact ID, exact name, prefix, then ID, so a best-tier world record
    cannot be crowded out by lower-ID substring matches. ``COALESCE`` keeps
    NULL names from breaking ordering; empty names match only via exact ID
    (for a non-empty query), mirroring the item/spell branches.
    """
    like = f"%{query}%"
    prefix = f"{query}%"
    out: dict[str, list[tuple[str | None, int]]] = {}
    for kind, table, name_col in (
        ("quest", "quests", "title"),
        ("npc", "npcs", "name"),
        ("object", "objects", "name"),
    ):
        out[kind] = [
            (row["name"], int(row["id"]))
            for row in wconn.execute(
                f"""
                SELECT COALESCE({name_col}, '') AS name, id
                FROM {table}
                WHERE {name_col} LIKE ? OR CAST(id AS TEXT) = ?
                ORDER BY
                  (CAST(id AS TEXT) = ?) DESC,
                  (lower(COALESCE({name_col}, '')) = lower(?)) DESC,
                  (COALESCE({name_col}, '') LIKE ?) DESC,
                  id
                LIMIT ?
                """,
                (like, query, query, query, prefix, limit),
            )
        ]
    return out


def _world_search_total(wconn: sqlite3.Connection, query: str) -> int:
    query = query.strip()
    if not query:
        return 0
    like = f"%{query}%"
    row = wconn.execute(
        """
        SELECT
          (SELECT COUNT(DISTINCT id) FROM quests
            WHERE title LIKE ? OR CAST(id AS TEXT) = ?)
        + (SELECT COUNT(DISTINCT id) FROM npcs
            WHERE name LIKE ? OR CAST(id AS TEXT) = ?)
        + (SELECT COUNT(DISTINCT id) FROM objects
            WHERE name LIKE ? OR CAST(id AS TEXT) = ?)
        """,
        (like, query, like, query, like, query),
    ).fetchone()
    return int(row[0])


def _world_search_totals_by_kind(wconn: sqlite3.Connection, query: str) -> dict[str, int]:
    """Per-kind world totals (GREEN-1), same predicate as _world_candidates."""
    query = query.strip()
    if not query:
        return {"quest": 0, "npc": 0, "object": 0}
    like = f"%{query}%"
    out: dict[str, int] = {}
    for kind, table, name_col in (("quest", "quests", "title"), ("npc", "npcs", "name"), ("object", "objects", "name")):
        row = wconn.execute(
            f"SELECT COUNT(DISTINCT id) FROM {table} WHERE {name_col} LIKE ? OR CAST(id AS TEXT) = ?",
            (like, query),
        ).fetchone()
        out[kind] = int(row[0])
    return out


def _fts_totals_by_kind(fts_conn: sqlite3.Connection, query: str) -> dict[str, int]:
    """Per-kind FTS totals, mirroring fts.search_total split by kind."""
    query = query.strip()
    if not query:
        return {"item": 0, "spell": 0}
    match = '"' + query.replace('"', '""') + '"'
    is_id = query.isascii() and query.isdigit()

    def count(table: str) -> int:
        return int(fts_conn.execute(f"SELECT COUNT(DISTINCT id) FROM {table} WHERE {table} MATCH ?", (match,)).fetchone()[0])

    def count_union(name_table: str, id_table: str) -> int:
        return int(
            fts_conn.execute(
                f"SELECT COUNT(*) FROM (SELECT id FROM {name_table} WHERE {name_table} MATCH ? UNION SELECT id FROM {id_table} WHERE {id_table} MATCH ?)",
                (match, match),
            ).fetchone()[0]
        )

    if is_id:
        return {"item": count_union("items_fts", "item_ids_fts"), "spell": count_union("spells_fts", "spell_ids_fts")}
    return {"item": count("items_fts"), "spell": count("spells_fts")}


def _dungeon_candidates(
    conn: sqlite3.Connection, query: str, limit: int
) -> list[tuple[str | None, int]]:
    """Dungeon-page candidates from client Map rows (RED-12-1).

    Same scope as the dungeon pages themselves: Map rows with InstanceType
    1/2 that have DungeonEncounter rows (test map excluded), plus
    encounter-only MapIDs with no Map row, findable by exact ID only.
    Returns [] when the client dungeon tables are absent.
    """
    query = query.strip()
    if not query:
        return []
    like = f"%{query}%"
    prefix = f"{query}%"
    out: list[tuple[str | None, int]] = []
    try:
        out.extend(
            (row["name"], int(row["id"]))
            for row in conn.execute(
                """
                SELECT m.MapName_lang AS name, m.ID AS id
                FROM Map m
                JOIN (SELECT DISTINCT MapID FROM DungeonEncounter) e
                  ON e.MapID = m.ID
                WHERE m.InstanceType IN (1, 2) AND m.ID != 13
                  AND (m.MapName_lang LIKE ? OR CAST(m.ID AS TEXT) = ?)
                ORDER BY
                  (CAST(m.ID AS TEXT) = ?) DESC,
                  (lower(COALESCE(m.MapName_lang, '')) = lower(?)) DESC,
                  (COALESCE(m.MapName_lang, '') LIKE ?) DESC,
                  m.ID
                LIMIT ?
                """,
                (like, query, query, query, prefix, limit),
            )
        )
        out.extend(
            (None, int(row["id"]))
            for row in conn.execute(
                """
                SELECT DISTINCT MapID AS id FROM DungeonEncounter
                WHERE MapID NOT IN (SELECT ID FROM Map)
                  AND CAST(MapID AS TEXT) = ?
                """,
                (query,),
            )
        )
    except sqlite3.Error:
        return []
    return out


def _dungeon_search_total(conn: sqlite3.Connection, query: str) -> int:
    """Every dungeon-page match for *query*, before the cap (uncapped)."""
    query = query.strip()
    if not query:
        return 0
    like = f"%{query}%"
    try:
        row = conn.execute(
            """
            SELECT
              (SELECT COUNT(DISTINCT m.ID)
                 FROM Map m
                 JOIN (SELECT DISTINCT MapID FROM DungeonEncounter) e
                   ON e.MapID = m.ID
                WHERE m.InstanceType IN (1, 2) AND m.ID != 13
                  AND (m.MapName_lang LIKE ? OR CAST(m.ID AS TEXT) = ?))
            + (SELECT COUNT(DISTINCT MapID) FROM DungeonEncounter
                WHERE MapID NOT IN (SELECT ID FROM Map)
                  AND CAST(MapID AS TEXT) = ?)
            """,
            (like, query, query),
        ).fetchone()
    except sqlite3.Error:
        return 0
    return int(row[0])


def _search_totals_by_kind(
    conn: sqlite3.Connection, query: str,
    fts_conn: sqlite3.Connection | None = None,
    wconn: sqlite3.Connection | None = None,
) -> dict[str, int]:
    """Honest per-kind totals before the cap, so search tabs can show
    'shown of total' per kind and agree with the headline total (GREEN-1)."""
    query = query.strip()
    if not query:
        return {"item": 0, "spell": 0, "quest": 0, "npc": 0, "object": 0, "item_set": 0, "dungeon": 0, "zone": 0, "faction": 0, "reputation": 0}
    if fts_conn is not None:
        totals = _fts_totals_by_kind(fts_conn, query)
    else:
        like = f"%{query}%"
        item_row = conn.execute(
            "SELECT COUNT(DISTINCT i.ID) FROM Item i LEFT JOIN ItemSparse s ON s.ID = i.ID WHERE s.Display_lang LIKE ? OR CAST(i.ID AS TEXT) = ?",
            (like, query),
        ).fetchone()
        spell_row = conn.execute(
            "SELECT COUNT(DISTINCT s.ID) FROM Spell s LEFT JOIN SpellName n ON n.ID = s.ID WHERE n.Name_lang LIKE ? OR CAST(s.ID AS TEXT) = ?",
            (like, query),
        ).fetchone()
        totals = {"item": int(item_row[0]), "spell": int(spell_row[0])}
    totals["item_set"] = _item_set_search_total(conn, query)
    if wconn is not None:
        totals.update(_world_search_totals_by_kind(wconn, query))
    totals["dungeon"] = _dungeon_search_total(conn, query)
    totals["zone"] = _zone_search_total(conn, query)
    # faction and reputation are alias kinds over the same Faction rows
    # (see KIND_ROUTES), so their per-kind totals are the same count.
    totals["faction"] = _faction_search_total(conn, query)
    totals["reputation"] = totals["faction"]
    return totals


def _has_table(conn: sqlite3.Connection, name: str) -> bool:
    return conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?", (name,)
    ).fetchone() is not None


def _item_set_candidates(
    conn: sqlite3.Connection, query: str, limit: int
) -> list[tuple[str | None, int]]:
    """Item-set candidates with the same tier ORDER BY as item/spell.

    Cap-before-merge: the SQL is limited to ``limit`` after ordering by
    exact ID, exact name, prefix, then ID, so a best-tier set cannot be
    crowded out by lower-ID substring matches before merge_search_rows.
    """
    if not _has_table(conn, "ItemSet"):
        return []
    like = f"%{query}%"
    prefix = f"{query}%"
    return [
        (row["name"], int(row["id"]))
        for row in conn.execute(
            """
            SELECT COALESCE(Name_lang, '') AS name, ID AS id
            FROM ItemSet
            WHERE Name_lang LIKE ? OR CAST(ID AS TEXT) = ?
            ORDER BY
              (CAST(ID AS TEXT) = ?) DESC,
              (lower(COALESCE(Name_lang, '')) = lower(?)) DESC,
              (COALESCE(Name_lang, '') LIKE ?) DESC,
              ID
            LIMIT ?
            """,
            (like, query, query, query, prefix, limit),
        )
    ]


def _item_set_search_total(conn: sqlite3.Connection, query: str) -> int:
    query = query.strip()
    if not query or not _has_table(conn, "ItemSet"):
        return 0
    row = conn.execute(
        "SELECT COUNT(DISTINCT ID) FROM ItemSet WHERE Name_lang LIKE ? OR CAST(ID AS TEXT) = ?",
        (f"%{query}%", query),
    ).fetchone()
    return int(row[0])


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
    query = query.strip()
    if not query or not _has_table(conn, "AreaTable"):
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


def _zone_search_total(conn: sqlite3.Connection, query: str) -> int:
    """Every AreaTable zone matching *query*, before the cap (uncapped)."""
    query = query.strip()
    if not query or not _has_table(conn, "AreaTable"):
        return 0
    try:
        row = conn.execute(
            "SELECT COUNT(DISTINCT ID) FROM AreaTable WHERE AreaName_lang LIKE ? OR CAST(ID AS TEXT) = ?",
            (f"%{query}%", query),
        ).fetchone()
    except sqlite3.Error:
        return 0
    return int(row[0])


def _faction_candidates(
    conn: sqlite3.Connection, query: str, limit: int
) -> list[tuple[str | None, int]]:
    """Faction candidates from the client ``Faction`` table, tier ORDER BY.

    Factions live in the client export (``Faction.Name_lang`` — the same
    layer the ``/reputation`` hub and ``/factions/{id}`` pages read), not
    in the world DB. Mirrors ``_zone_candidates``: cap-before-merge, SQL
    limited to ``limit`` after ordering by exact ID, exact name, prefix,
    then ID, so a best-tier faction cannot be crowded out by lower-ID
    substring matches before merge_search_rows. Returns [] when the
    client table (or its name column) is absent.
    """
    query = query.strip()
    if not query or not _has_table(conn, "Faction"):
        return []
    like = f"%{query}%"
    prefix = f"{query}%"
    try:
        return [
            (row["name"], int(row["id"]))
            for row in conn.execute(
                """
                SELECT COALESCE(Name_lang, '') AS name, ID AS id
                FROM Faction
                WHERE Name_lang LIKE ? OR CAST(ID AS TEXT) = ?
                ORDER BY
                  (CAST(ID AS TEXT) = ?) DESC,
                  (lower(COALESCE(Name_lang, '')) = lower(?)) DESC,
                  (COALESCE(Name_lang, '') LIKE ?) DESC,
                  ID
                LIMIT ?
                """,
                (like, query, query, query, prefix, limit),
            )
        ]
    except sqlite3.Error:
        return []


def _faction_search_total(conn: sqlite3.Connection, query: str) -> int:
    """Every Faction row matching *query*, before the cap (uncapped).

    Counts one kind's worth of rows; callers serving both the ``faction``
    and ``reputation`` alias kinds add it twice (distinct ``(kind, id)``
    rows, the same accounting ``_search_total`` uses for every kind).
    """
    query = query.strip()
    if not query or not _has_table(conn, "Faction"):
        return 0
    try:
        row = conn.execute(
            "SELECT COUNT(DISTINCT ID) FROM Faction WHERE Name_lang LIKE ? OR CAST(ID AS TEXT) = ?",
            (f"%{query}%", query),
        ).fetchone()
    except sqlite3.Error:
        return 0
    return int(row[0])


def _search_rows(
    conn: sqlite3.Connection, query: str, limit: int = MAX_RESULTS,
    wconn: sqlite3.Connection | None = None,
) -> list[tuple[str, int, str | None]]:
    query = query.strip()
    if not query:
        return []
    limit = max(1, min(int(limit), MAX_RESULTS))
    like = f"%{query}%"
    prefix = f"{query}%"

    # The per-type candidate query caps at *limit* before merge_search_rows
    # re-scores, so the ORDER BY must already express the result tiering
    # (exact ID > exact name > name prefix > name substring) or lower-ID
    # substring matches can crowd a best-tier record out of the cap. merge
    # re-scores the survivors and keeps the same tiering; SQLite LIKE is
    # ASCII case-insensitive, matching the casefold used there.
    item_candidates = [
        (row["name"], int(row["id"]))
        for row in conn.execute(
            """
            SELECT COALESCE(s.Display_lang, '') AS name, i.ID AS id
            FROM Item i LEFT JOIN ItemSparse s ON s.ID = i.ID
            WHERE s.Display_lang LIKE ? OR CAST(i.ID AS TEXT) = ?
            ORDER BY
              (CAST(i.ID AS TEXT) = ?) DESC,
              (lower(COALESCE(s.Display_lang, '')) = lower(?)) DESC,
              (COALESCE(s.Display_lang, '') LIKE ?) DESC,
              i.ID
            LIMIT ?
            """,
            (like, query, query, query, prefix, limit),
        )
    ]
    spell_candidates = [
        (row["name"], int(row["id"]))
        for row in conn.execute(
            """
            SELECT COALESCE(n.Name_lang, '') AS name, s.ID AS id
            FROM Spell s LEFT JOIN SpellName n ON n.ID = s.ID
            WHERE n.Name_lang LIKE ? OR CAST(s.ID AS TEXT) = ?
            ORDER BY
              (CAST(s.ID AS TEXT) = ?) DESC,
              (lower(COALESCE(n.Name_lang, '')) = lower(?)) DESC,
              (COALESCE(n.Name_lang, '') LIKE ?) DESC,
              s.ID
            LIMIT ?
            """,
            (like, query, query, query, prefix, limit),
        )
    ]
    by_kind: dict[str, list[tuple[str | None, int]]] = {
        "item": item_candidates,
        "spell": spell_candidates,
        "item_set": _item_set_candidates(conn, query, limit),
    }
    _dungeon_cands = _dungeon_candidates(conn, query, limit)
    if _dungeon_cands:
        by_kind["dungeon"] = _dungeon_cands
    _zone_cands = _zone_candidates(conn, query, limit)
    if _zone_cands:
        by_kind["zone"] = _zone_cands
    # Faction and its reputation hub-view alias share the Faction feed;
    # both kinds are carried so each gets its search tab/rows and a
    # fair-share slot (see KIND_ROUTES / search_merge.KIND_ORDER).
    _faction_cands = _faction_candidates(conn, query, limit)
    if _faction_cands:
        by_kind["faction"] = _faction_cands
        by_kind["reputation"] = list(_faction_cands)
    if wconn is not None:
        by_kind.update(_world_candidates(wconn, query, limit))
    return merge_search_rows(candidates_by_kind=by_kind, query=query, limit=limit)


def _search_total(
    conn: sqlite3.Connection, query: str,
    wconn: sqlite3.Connection | None = None,
) -> int:
    """Count every distinct matching row, before the result cap.

    ``count`` in the search response is the size of the capped page, so a client
    cannot tell a complete 20-row result from the first page of 282. This is the
    honest corpus total: the same predicate as ``_search_rows`` (name substring
    or exact ID, items plus spells) without the LIMIT, counted by distinct
    entity because ranking de-duplicates on ``(kind, id)``. The cap semantics in
    ``_search_rows``/``MAX_RESULTS`` are untouched.
    """
    query = query.strip()
    if not query:
        return 0
    like = f"%{query}%"
    if not _has_table(conn, "ItemSet"):
        row = conn.execute(
            """
            SELECT
              (SELECT COUNT(DISTINCT i.ID)
                 FROM Item i LEFT JOIN ItemSparse s ON s.ID = i.ID
                WHERE s.Display_lang LIKE ? OR CAST(i.ID AS TEXT) = ?)
            + (SELECT COUNT(DISTINCT s.ID)
                 FROM Spell s LEFT JOIN SpellName n ON n.ID = s.ID
                WHERE n.Name_lang LIKE ? OR CAST(s.ID AS TEXT) = ?)
            """,
            (like, query, like, query),
        ).fetchone()
        total = int(row[0])
        total += _dungeon_search_total(conn, query)
        total += _zone_search_total(conn, query)
        total += 2 * _faction_search_total(conn, query)
        if wconn is not None:
            total += _world_search_total(wconn, query)
        return total
    row = conn.execute(
        """
        SELECT
          (SELECT COUNT(DISTINCT i.ID)
             FROM Item i LEFT JOIN ItemSparse s ON s.ID = i.ID
            WHERE s.Display_lang LIKE ? OR CAST(i.ID AS TEXT) = ?)
        + (SELECT COUNT(DISTINCT s.ID)
             FROM Spell s LEFT JOIN SpellName n ON n.ID = s.ID
            WHERE n.Name_lang LIKE ? OR CAST(s.ID AS TEXT) = ?)
        + (SELECT COUNT(DISTINCT ID)
             FROM ItemSet
            WHERE Name_lang LIKE ? OR CAST(ID AS TEXT) = ?)
        """,
        (like, query, like, query, like, query),
    ).fetchone()
    total = int(row[0]) + _dungeon_search_total(conn, query) + _zone_search_total(conn, query) + 2 * _faction_search_total(conn, query)
    if wconn is not None:
        total += _world_search_total(wconn, query)
    return total


def _merged_search_rows(
    conn: sqlite3.Connection, query: str, limit: int,
    fts_conn: sqlite3.Connection | None = None,
    wconn: sqlite3.Connection | None = None,
) -> list[tuple[str, int, str | None]]:
    """Search rows across client (+ optional FTS) and world kinds.

    Without FTS this is ``_search_rows`` (LIKE path, world candidates merged
    in SQL-cap order). With FTS, the FTS item/spell page is split back into
    per-kind candidates and re-merged with the world candidates through the
    same fair-share rule, so world hits are not lost behind the FTS cap.
    """
    if fts_conn is None:
        return _search_rows(conn, query, limit, wconn)
    base = fts.search(fts_conn, query, limit)
    by_kind: dict[str, list[tuple[str | None, int]]] = {}
    for kind, ident, name in base:
        by_kind.setdefault(kind, []).append((name, ident))
    by_kind.setdefault("item_set", []).extend(
        _item_set_candidates(conn, query.strip(), limit)
    )
    dungeon = _dungeon_candidates(conn, query.strip(), limit)
    if dungeon:
        by_kind.setdefault("dungeon", []).extend(dungeon)
    # Zones are explicitly bypassed around the FTS sidecar (which indexes
    # only items/spells): candidates and totals come from the client
    # AreaTable here, exactly like item_set/dungeon above, so a configured
    # sidecar never silently drops zone rows.
    zone = _zone_candidates(conn, query.strip(), limit)
    if zone:
        by_kind.setdefault("zone", []).extend(zone)
    # Factions likewise bypass the FTS sidecar (client Faction table),
    # for both the faction and reputation alias kinds.
    faction = _faction_candidates(conn, query.strip(), limit)
    if faction:
        by_kind.setdefault("faction", []).extend(faction)
        by_kind.setdefault("reputation", []).extend(faction)
    if wconn is not None:
        world = _world_candidates(wconn, query.strip(), limit)
        for kind, candidates in world.items():
            by_kind.setdefault(kind, []).extend(candidates)
    return merge_search_rows(candidates_by_kind=by_kind, query=query.strip(), limit=limit)


def _merged_search_total(
    conn: sqlite3.Connection, query: str,
    fts_conn: sqlite3.Connection | None = None,
    wconn: sqlite3.Connection | None = None,
) -> int:
    if fts_conn is not None:
        total = fts.search_total(fts_conn, query)
        total += _item_set_search_total(conn, query)
        total += _dungeon_search_total(conn, query)
        total += _zone_search_total(conn, query)
        total += 2 * _faction_search_total(conn, query)
        if wconn is not None:
            total += _world_search_total(wconn, query)
        return total
    return _search_total(conn, query, wconn)


def _question_like(query: str) -> bool:
    """True when the omnibar should treat the text as a question (ask engine)."""
    q = query.strip()
    return bool(q) and (
        q.endswith("?")
        or re.match(r"(what|who|does|is|how|where|when|which|compare)\b", q, re.I) is not None
        or re.search(r"\brare\s+(?:mobs|creatures|monsters|npcs?)\b", q, re.I) is not None
    )


_RARE_QUERY_RE = re.compile(
    r"^\s*rare\s+(?:mobs|creatures|monsters|npcs?)\s+in\s+(.+?)\s*$", re.IGNORECASE)


def _rare_query_redirect(query: str) -> str | None:
    """Interim omnibar redirect for ``rare mobs in <zone>`` queries.

    No static example chip for this query exists in the served pages;
    the dead end is the routed query itself: on ``/ask`` it returned
    ``item_not_found`` and on ``/search`` it matched nothing.  Slice 4
    (RARE-LAYER-BRIEF §7, owner override) supersedes this redirect on
    ``/ask``: the query now resolves to the deterministic ``npc.rare``
    ask intent.  On ``/search`` — entity retrieval, with no rare facet —
    the pattern still routes to the NPC kind of search over the zone
    text instead of a suggestion that cannot resolve.  Returns the
    redirect path, or None when the pattern does not match.
    """
    m = _RARE_QUERY_RE.match(query or "")
    if not m:
        return None
    zone = m.group(1).strip()
    if not zone:
        return None
    return f"/search?q={quote(zone, safe='')}&kind=npc"


# --- 3D model slice (t_68c7a542; MODEL-VIEWER-BRIEF \u00a711) -------------------
# Slice scope is deliberately narrow: two exported models (item 19019 ->
# FDID 148234, creature 2671 -> FDID 126061) and two negative controls
# (item 733, NPC 1). Serving is manifest-gated: /model-files/<fdid>.glb is
# served only when <models_dir>/manifest.json carries an `exported` row for
# that FDID. No download affordance (owner ruling 4); display only.
_MODEL_BUILD_PIN = "build=1.60.1.71619 locale=enUS layer=base+hotfix"
# Pinned-export provenance (brief §7 criterion 1); the live manifest's
# source_sha256 wins when present, this is the pin-level fallback.
_MODEL_SOURCE_SHA256 = "0442192396e495e1c41a140e241d8f3c7d759662130ebd1caa0c329ff26a6849"
_MODEL_SOURCE_DB = "wowf-1.60.1.71619.sqlite"
_MODEL_UNVERIFIED = "unverified at install scope"
_MODEL_EXPORTED: dict[tuple[str, int], int] = {("item", 19019): 148234, ("npc", 2671): 126061}
_MODEL_ITEM_CONTROL = 733
_MODEL_NPC_CONTROL = 1
_MODEL_COVERAGE_QUERIES = (
    "select 'Item', count(*) from Item union all select 'Creature', count(*) from Creature;",
    "select count(distinct ima.ItemID) from ItemModifiedAppearance ima "
    "join ItemAppearance ia on ia.ID = ima.ItemAppearanceID "
    "join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID;",
    "select count(distinct ima.ItemID) items, count(distinct m.FileDataID) fdids "
    "from ItemModifiedAppearance ima join ItemAppearance ia on ia.ID = ima.ItemAppearanceID "
    "join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID "
    "join ModelFileData m on m.ModelResourcesID in (d.ModelResourcesID_0, d.ModelResourcesID_1) "
    "where m.ModelResourcesID <> 0;",
    "select count(distinct cmd.FileDataID) from CreatureModelData cmd where cmd.FileDataID <> 0;",
    "-- with a display-info row (direct or appearance chain), Item rows only:",
    "select count(*) from Item where ID in ("
    "select ima.ItemID from ItemModifiedAppearance ima "
    "join ItemAppearance ia on ia.ID = ima.ItemAppearanceID "
    "join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID "
    "union select i.ID from Item i join ItemDisplayInfo d on d.ID = i.ID);",
    "-- resolving a model FDID (union of paths): appearance chain (slots 0+1) "
    "union direct Item->ItemDisplayInfo slot 0:",
    "select count(distinct id), count(distinct fdid) from ("
    "select ima.ItemID id, m.FileDataID fdid from ItemModifiedAppearance ima "
    "join ItemAppearance ia on ia.ID = ima.ItemAppearanceID "
    "join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID "
    "join ModelFileData m on m.ModelResourcesID in (d.ModelResourcesID_0, d.ModelResourcesID_1) "
    "where m.ModelResourcesID <> 0 "
    "union select i.ID, m.FileDataID from Item i join ItemDisplayInfo d on d.ID = i.ID "
    "join ModelFileData m on m.ModelResourcesID = d.ModelResourcesID_0 "
    "where m.ModelResourcesID <> 0);",
    "-- complements (no display-info row / not resolving) are totals minus the "
    "counts above, computed live; they are never typed in.",
    "select (select count(*) from ItemModifiedAppearance ima join ItemAppearance ia "
    "on ia.ID = ima.ItemAppearanceID join ItemDisplayInfo d on d.ID = ia.ItemDisplayInfoID "
    "where ima.ItemID = 733) as item733_display_rows, "
    "(select count(*) from Creature where ID = 1) as npc1_rows;",
)


def _model_tables(conn: sqlite3.Connection) -> set[str]:
    try:
        return {str(r[0]) for r in conn.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table'")}
    except sqlite3.Error:
        return set()


def _model_counts(conn: sqlite3.Connection) -> dict[str, int | None]:
    """Live coverage counts (MODEL-VIEWER-BRIEF \u00a712 queries), None when a
    table is absent from this export instead of a fabricated number."""
    tables = _model_tables(conn)
    out: dict[str, int | None] = {}

    def one(key: str, sql: str, needed: tuple[str, ...]) -> None:
        if not all(t in tables for t in needed):
            out[key] = None
            return
        try:
            row = conn.execute(sql).fetchone()
            out[key] = int(row[0]) if row and row[0] is not None else None
        except sqlite3.Error:
            out[key] = None

    def pair(key_a: str, key_b: str, sql: str, needed: tuple[str, ...]) -> None:
        if not all(t in tables for t in needed):
            out[key_a] = out[key_b] = None
            return
        try:
            row = conn.execute(sql).fetchone()
            out[key_a] = int(row[0]) if row and row[0] is not None else None
            out[key_b] = int(row[1]) if row and len(row) > 1 and row[1] is not None else None
        except sqlite3.Error:
            out[key_a] = out[key_b] = None

    one("items_total", "SELECT count(*) FROM Item", ("Item",))
    one("creatures_total", "SELECT count(*) FROM Creature", ("Creature",))
    one("items_reaching_display",
        "SELECT count(distinct ima.ItemID) FROM ItemModifiedAppearance ima "
        "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
        "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID",
        ("ItemModifiedAppearance", "ItemAppearance", "ItemDisplayInfo"))
    one("items_resolving",
        "SELECT count(distinct ima.ItemID) FROM ItemModifiedAppearance ima "
        "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
        "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID "
        "JOIN ModelFileData m ON m.ModelResourcesID IN (d.ModelResourcesID_0, d.ModelResourcesID_1) "
        "WHERE m.ModelResourcesID <> 0",
        ("ItemModifiedAppearance", "ItemAppearance", "ItemDisplayInfo", "ModelFileData"))
    one("item_fdids",
        "SELECT count(distinct m.FileDataID) FROM ItemModifiedAppearance ima "
        "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
        "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID "
        "JOIN ModelFileData m ON m.ModelResourcesID IN (d.ModelResourcesID_0, d.ModelResourcesID_1) "
        "WHERE m.ModelResourcesID <> 0",
        ("ItemModifiedAppearance", "ItemAppearance", "ItemDisplayInfo", "ModelFileData"))
    one("creature_fdids",
        "SELECT count(distinct FileDataID) FROM CreatureModelData WHERE FileDataID <> 0",
        ("CreatureModelData",))
    one("creatures_resolving",
        "SELECT count(*) FROM Creature c JOIN CreatureDisplayInfo d ON d.ID = c.DisplayID_0 "
        "JOIN CreatureModelData cmd ON cmd.ID = d.ModelID WHERE cmd.FileDataID <> 0",
        ("Creature", "CreatureDisplayInfo", "CreatureModelData"))
    one("item733_display_rows",
        "SELECT count(*) FROM ItemModifiedAppearance ima "
        "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
        "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID WHERE ima.ItemID = 733",
        ("ItemModifiedAppearance", "ItemAppearance", "ItemDisplayInfo"))
    one("npc1_rows", "SELECT count(*) FROM Creature WHERE ID = 1", ("Creature",))
    # Baseline union-of-paths counts (brief §7/§12): direct-or-appearance
    # display-info reach restricted to Item rows, and resolving items/FDIDs
    # over appearance (slots 0+1) union direct slot 0.
    one("items_with_display",
        "SELECT count(*) FROM Item WHERE ID IN ("
        "SELECT ima.ItemID FROM ItemModifiedAppearance ima "
        "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
        "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID "
        "UNION SELECT i.ID FROM Item i JOIN ItemDisplayInfo d ON d.ID = i.ID)",
        ("Item", "ItemModifiedAppearance", "ItemAppearance", "ItemDisplayInfo"))
    pair("items_resolving_union", "item_fdids_union",
         "SELECT count(distinct id), count(distinct fdid) FROM ("
         "SELECT ima.ItemID id, m.FileDataID fdid FROM ItemModifiedAppearance ima "
         "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
         "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID "
         "JOIN ModelFileData m ON m.ModelResourcesID IN (d.ModelResourcesID_0, d.ModelResourcesID_1) "
         "WHERE m.ModelResourcesID <> 0 "
         "UNION SELECT i.ID, m.FileDataID FROM Item i "
         "JOIN ItemDisplayInfo d ON d.ID = i.ID "
         "JOIN ModelFileData m ON m.ModelResourcesID = d.ModelResourcesID_0 "
         "WHERE m.ModelResourcesID <> 0)",
         ("Item", "ItemModifiedAppearance", "ItemAppearance", "ItemDisplayInfo", "ModelFileData"))
    one("creatures_with_display",
        "SELECT count(*) FROM Creature c JOIN CreatureDisplayInfo d ON d.ID = c.DisplayID_0",
        ("Creature", "CreatureDisplayInfo"))

    def _diff(key: str, total_key: str, part_key: str) -> None:
        total, part = out.get(total_key), out.get(part_key)
        out[key] = (total - part) if isinstance(total, int) and isinstance(part, int) else None

    _diff("items_no_display", "items_total", "items_with_display")
    _diff("items_not_resolving", "items_total", "items_resolving_union")
    _diff("creatures_no_display", "creatures_total", "creatures_with_display")
    _diff("creatures_not_resolving", "creatures_total", "creatures_resolving")
    return out


def _model_manifest(models_dir: str) -> dict[int, dict]:
    """FDID -> manifest row for status=exported rows; {} when unconfigured."""
    if not models_dir:
        return {}
    try:
        data = json.loads((Path(models_dir) / "manifest.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    rows: dict[int, dict] = {}
    for key, row in (data.get("models") or {}).items():
        if not isinstance(row, dict) or row.get("status") != "exported":
            continue
        try:
            fdid = int(row.get("fdid") or key)
        except (TypeError, ValueError):
            continue
        if row.get("file"):
            rows[fdid] = row
    return rows


# Manifest statuses the coverage page reports (brief §3.3/§7). Anything else
# in a row is bucketed as "other" rather than echoed, so an install-scope
# verdict the page is not entitled to make never appears here.
_MODEL_MANIFEST_STATUSES = (
    "exported", "no-model-in-export", "not-in-client-export", "export-failed",
)


def _model_manifest_data(models_dir: str) -> dict:
    if not models_dir:
        return {}
    try:
        data = json.loads((Path(models_dir) / "manifest.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    return data if isinstance(data, dict) else {}


def _model_manifest_status_counts(models_dir: str) -> dict[str, int]:
    """Live manifest row counts by status (brief §7 criterion 3)."""
    counts: dict[str, int] = {s: 0 for s in _MODEL_MANIFEST_STATUSES}
    counts["other"] = 0
    counts["unstatused"] = 0
    for row in (_model_manifest_data(models_dir).get("models") or {}).values():
        if not isinstance(row, dict):
            counts["other"] += 1
            continue
        status = row.get("status")
        if status in _MODEL_MANIFEST_STATUSES:
            counts[status] += 1
        elif status is None:
            counts["unstatused"] += 1
        else:
            counts["other"] += 1
    return counts


_MODEL_FILE_CONTENT_TYPES = {
    ".glb": "model/gltf-binary",
    ".gltf": "model/gltf+json",
    ".png": "image/png",
    ".bin": "model/gltf-binary",
}
_MODEL_FILE_NAME_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.-]*\.(?:glb|gltf|png|bin)")


def _model_file_index(models_dir: str) -> dict[str, str]:
    """Exact manifest-covered file name -> manifest sha256 (Slice 2, brief §5).

    A name is servable only when a manifest row covers it: the row's primary
    ``file`` (sha from the row) or an entry in the row's ``files`` list (sha
    from that entry). Rows are the ``exported`` rows from ``_model_manifest``
    plus pre-schema spike rows (no ``status`` field but a ``files`` list);
    any other status is never served. Names without a manifest sha256 are
    omitted — no sha, no ETag, no serve.
    """
    if not models_dir:
        return {}
    index: dict[str, str] = {}
    for row in _model_manifest(models_dir).values():
        name, sha = row.get("file"), row.get("sha256")
        if name and sha and _MODEL_FILE_NAME_RE.fullmatch(str(name)) and ".." not in str(name):
            index[str(name)] = str(sha)
    try:
        data = json.loads((Path(models_dir) / "manifest.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return index
    for key, row in (data.get("models") or {}).items():
        if not isinstance(row, dict) or row.get("status") not in (None, "exported"):
            continue
        for entry in row.get("files") or []:
            if not isinstance(entry, dict):
                continue
            name, sha = entry.get("name"), entry.get("sha256")
            if name and sha and _MODEL_FILE_NAME_RE.fullmatch(str(name)) and ".." not in str(name):
                index[str(name)] = str(sha)
    return index


_MODEL_VIEWER_JS = r"""
<script type="importmap">{"imports":{"three":"/vendor/three.module.min.js","three/addons/":"/vendor/addons/"}}</script>
<script type="module">
import * as THREE from 'three';
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js';
var section = document.querySelector('.model-section[data-model-url]');
if (section) {
  var canvas = section.querySelector('canvas');
  var status = section.querySelector('.model-status');
  var statusText = section.querySelector('.model-status-text');
  var retryBtn = section.querySelector('.model-retry');
  var url = section.getAttribute('data-model-url');
  var manifestStatus = section.getAttribute('data-model-status') || 'exported';
  /* Render-on-demand in both modes: there is no idle animation loop and
     never any auto-rotation on load. prefers-reduced-motion additionally
     gets a single static first frame at the fixed azimuth, and only an
     explicit user gesture (drag, key, or button) re-renders. */
  var reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  section.dataset.motion = reduced ? 'reduced' : 'full';
  var cancelled = false, controlsBound = false, attempts = 0;
  if (retryBtn) retryBtn.addEventListener('click', function () { attempts++; load(); });
  window.addEventListener('pagehide', function () { cancelled = true; });
  var renderer = null, scene = null, camera = null, model = null;
  var azimuth = 0.6, polar = 1.15, distance = 4, target = null;
  function placeCamera() {
    if (!camera || !target) return;
    var sp = Math.sin(polar), cp = Math.cos(polar);
    camera.position.set(
      target.x + distance * sp * Math.sin(azimuth),
      target.y + distance * cp,
      target.z + distance * sp * Math.cos(azimuth));
    camera.lookAt(target);
  }
  function render() { if (renderer && scene && camera) { placeCamera(); renderer.render(scene, camera); } }
  function resetView() { azimuth = 0.6; polar = 1.15; distance = fitDistance; render(); }
  var fitDistance = 4;
  function bindControls() {
    function act(name) {
      if (name === 'left') azimuth -= 0.25;
      else if (name === 'right') azimuth += 0.25;
      else if (name === 'up') polar = Math.max(0.15, polar - 0.15);
      else if (name === 'down') polar = Math.min(Math.PI - 0.15, polar + 0.15);
      else if (name === 'in') distance = Math.max(0.5, distance * 0.85);
      else if (name === 'out') distance = Math.min(40, distance * 1.18);
      else if (name === 'reset') { resetView(); return; }
      render();
    }
    section.querySelectorAll('[data-model-action]').forEach(function (b) {
      b.addEventListener('click', function () { act(b.getAttribute('data-model-action')); });
    });
    canvas.addEventListener('keydown', function (e) {
      var k = e.key,map = {ArrowLeft:'left',ArrowRight:'right',ArrowUp:'up',ArrowDown:'down','+':'in','=':'in','-':'out','_':'out',r:'reset',R:'reset'};
      if (map[k]) { e.preventDefault(); act(map[k]); }
      else if (k === 'Escape') { canvas.blur(); }
    });
    var dragging = false, lx = 0, ly = 0;
    canvas.addEventListener('pointerdown', function (e) { dragging = true; lx = e.clientX; ly = e.clientY; canvas.setPointerCapture(e.pointerId); });
    canvas.addEventListener('pointermove', function (e) {
      if (!dragging) return;
      azimuth += (e.clientX - lx) * 0.01; polar = Math.min(Math.PI - 0.15, Math.max(0.15, polar - (e.clientY - ly) * 0.01));
      lx = e.clientX; ly = e.clientY; render();
    });
    canvas.addEventListener('pointerup', function () { dragging = false; });
  }
  function setStatus(text) {
    if (status) status.hidden = false;
    if (statusText) statusText.textContent = text;
    else if (status) status.textContent = text;
  }
  function load() {
    if (cancelled) return;
    var wrap = canvas.parentElement;
    if (wrap) wrap.dataset.state = 'loading';
    if (retryBtn) retryBtn.hidden = true;
    setStatus('Loading model\u2026 0 bytes received');
    try { renderer = new THREE.WebGLRenderer({ canvas: canvas, antialias: true }); }
    catch (e) {
      if (wrap) wrap.dataset.state = 'error';
      setStatus('3D rendering is unavailable in this browser (manifest status ' + manifestStatus + '). The table below lists the recorded export facts.');
      if (retryBtn) retryBtn.hidden = false;
      return;
    }
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(wrap.clientWidth || 640, wrap.clientHeight || 400, false);
    scene = new THREE.Scene();
    scene.background = new THREE.Color('#14161a');
    camera = new THREE.PerspectiveCamera(45, (wrap.clientWidth || 640) / (wrap.clientHeight || 400), 0.05, 500);
    scene.add(new THREE.HemisphereLight(0xffffff, 0x334155, 1.1));
    var key = new THREE.DirectionalLight(0xffffff, 1.6); key.position.set(2, 4, 3); scene.add(key);
    var fill = new THREE.DirectionalLight(0xffffff, 0.5); fill.position.set(-3, 1, -2); scene.add(fill);
    new GLTFLoader().load(url, function (gltf) {
      if (cancelled) return;
      model = gltf.scene;
      var box = new THREE.Box3().setFromObject(model);
      target = box.getCenter(new THREE.Vector3());
      var size = box.getSize(new THREE.Vector3());
      var maxDim = Math.max(size.x, size.y, size.z, 0.001);
      fitDistance = Math.max(1.2, maxDim * 2.2);
      distance = fitDistance;
      scene.add(model);
      if (wrap) wrap.dataset.state = 'ready';
      if (status) status.hidden = true;
      render();
    }, function (event) {
      if (cancelled || !event || !event.lengthComputable) return;
      var loadedBytes = event.loaded, totalBytes = event.total;
      setStatus('Loading model\u2026 ' + loadedBytes.toLocaleString() + ' of ' +
        totalBytes.toLocaleString() + ' bytes received');
    }, function () {
      if (cancelled) return;
      if (wrap) wrap.dataset.state = 'error';
      setStatus('Model failed to load (manifest status ' + manifestStatus +
        '). The table below lists the recorded export facts. Retry re-fetches the same immutable URL.');
      if (retryBtn) retryBtn.hidden = false;
    });
    if (!controlsBound) { controlsBound = true; bindControls(); }
  }
  if ('IntersectionObserver' in window) {
    /* No early-margin option: zero model requests until the section
       actually intersects the viewport. */
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (en) { if (en.isIntersecting) { io.disconnect(); load(); } });
    });
    io.observe(section);
  } else { load(); }
}
</script>
"""


def _model_manifest_counts(models_dir: str) -> str:
    """Manifest top-level counts, e.g. '1,473 exported of 1,500 requested'."""
    if not models_dir:
        return "\u2014"
    try:
        data = json.loads((Path(models_dir) / "manifest.json").read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return "\u2014"
    counts = data.get("counts") if isinstance(data, dict) else None
    if not isinstance(counts, dict):
        return "\u2014"
    exported, requested = counts.get("exported"), counts.get("requested")
    if not isinstance(exported, int) or not isinstance(requested, int):
        return "\u2014"
    return f"{exported:,} exported of {requested:,} requested"


def _model_section_html(conn: sqlite3.Connection, kind: str, ident: int, models_dir: str = "") -> str:
    """Viewer / honest empty state for the slice fixtures only (\u00a711).

    Returns "" for every other record so existing pages are unchanged.
    """
    key = (kind, ident)
    if key in _MODEL_EXPORTED:
        fdid = _MODEL_EXPORTED[key]
        row = _model_manifest(models_dir).get(fdid)
        counts = _model_counts(conn)
        if row is None:
            return (
                '<section class="model-section"><h2>3D model</h2>'
                '<div class="model-empty"><p class="state-title">No model in this client export</p>'
                f'<p>No exported model row for FileDataID {fdid} is recorded in the '
                'model manifest: No model in this client export \u2014 install-wide check '
                'pending (status <code>no-model-in-export</code>; no <code>CLIENT-DISCOVERY-2.md</code> row yet). '
                f'Manifest: {escape(_model_manifest_counts(models_dir))}. '
                '<a href="/models/coverage">Model coverage</a></p></div></section>'
            )
        tris = row.get("triangles")
        mats = row.get("materials")
        texs = row.get("textures")
        sha = str(row.get("sha256") or "")
        src = str(row.get("source_path") or "\u2014")
        name = str(row.get("name") or "\u2014")
        status_value = str(row.get("status") or "exported")
        file_name = str(row.get("file") or f"{fdid}.glb")
        if not _MODEL_FILE_NAME_RE.fullmatch(file_name) or ".." in file_name:
            file_name = f"{fdid}.glb"
        table = (
            '<table class="model-table"><tr><th>Field</th><th>Value</th></tr>'
            f'<tr><td>Name</td><td>{escape(name)}</td></tr>'
            f'<tr><td>FileDataID</td><td>{fdid}</td></tr>'
            f'<tr><td>Triangles</td><td>{escape(str(tris)) if tris is not None else "\u2014"}</td></tr>'
            f'<tr><td>Materials</td><td>{escape(str(mats)) if mats is not None else "\u2014"}</td></tr>'
            f'<tr><td>Textures</td><td>{escape(str(texs)) if texs is not None else "\u2014"}</td></tr>'
            f'<tr><td>Bytes</td><td>{escape(str(row.get("bytes") or "\u2014"))}</td></tr>'
            f'<tr><td>SHA-256</td><td>{escape(sha or "\u2014")}</td></tr>'
            f'<tr><td>Status</td><td>{escape(status_value)}</td></tr>'
            f'<tr><td>Build</td><td>{escape(str(row.get("build_pin") or _MODEL_BUILD_PIN))}</td></tr>'
            f'<tr><td>Source path</td><td>{escape(src)}</td></tr>'
            f'<tr><td>Manifest counts</td><td>{escape(_model_manifest_counts(models_dir))}</td></tr></table>'
        )
        return (
            '<section class="model-section" data-model-status="'
            f'{escape(status_value, quote=True)}" data-model-url="'
            f'/model-files/{escape(file_name, quote=True)}"><h2>3D model</h2>'
            f'<p class="muted">FileDataID {fdid} \u00b7 {_MODEL_BUILD_PIN}</p>'
            '<div class="model-frame"><div class="model-canvas-wrap">'
            f'<canvas tabindex="0" role="img" aria-label="3D model, FileDataID {fdid}. '
            'Arrow keys rotate, plus and minus zoom, R resets the view."></canvas></div>'
            '<p class="model-status"><span class="model-status-text">Enable JavaScript to view the 3D model. '
            'The table below works without JavaScript.</span>'
            '<button type="button" class="model-retry" hidden>Retry</button></p>'
            '<div class="model-controls">'
            '<button type="button" data-model-action="left">Rotate left</button>'
            '<button type="button" data-model-action="right">Rotate right</button>'
            '<button type="button" data-model-action="up">Tilt up</button>'
            '<button type="button" data-model-action="down">Tilt down</button>'
            '<button type="button" data-model-action="in">Zoom in</button>'
            '<button type="button" data-model-action="out">Zoom out</button>'
            '<button type="button" data-model-action="reset">Reset view</button>'
            '</div></div>'
            f'{table}'
            '<p class="muted"><a href="/models/coverage">Model coverage</a></p>'
            f'{_MODEL_VIEWER_JS}'
            '</section>'
        )
    if kind == "item" and ident == _MODEL_ITEM_CONTROL:
        counts = _model_counts(conn)
        disp = counts.get("item733_display_rows")
        total = counts.get("items_total")
        resolved = counts.get("items_resolving")
        return (
            '<section class="model-section"><h2>3D model</h2>'
            '<div class="model-empty"><p class="state-title">No model in this client build</p>'
            f'<p>This item has {disp if disp is not None else "\u2014"} ItemDisplayInfo rows '
            'in this export (status <code>no-model-in-export</code> \u2014 install-wide check '
            'pending; no <code>CLIENT-DISCOVERY-2.md</code> row yet, so this is an '
            'export-level verdict, not a client-capability proof). '
            f'{resolved if resolved is not None else "\u2014"} of '
            f'{total if total is not None else "\u2014"} Item rows resolve a model through '
            'the appearance chain in this export. '
            '<a href="/models/coverage">Model coverage</a></p></div></section>'
        )
    if kind == "npc" and ident == _MODEL_NPC_CONTROL:
        counts = _model_counts(conn)
        rows_n = counts.get("npc1_rows")
        total = counts.get("creatures_total")
        resolved = counts.get("creatures_resolving")
        return (
            '<section class="model-section"><h2>3D model</h2>'
            '<div class="model-empty"><p class="state-title">Not in this client build</p>'
            f'<p>This record has {rows_n if rows_n is not None else "\u2014"} Creature rows '
            'in this export (status <code>not-in-client-export</code> \u2014 install-wide check '
            'pending; no <code>CLIENT-DISCOVERY-2.md</code> row yet). '
            f'{resolved if resolved is not None else "\u2014"} of '
            f'{total if total is not None else "\u2014"} Creature rows resolve a model '
            'in this export. <a href="/models/coverage">Model coverage</a></p></div></section>'
        )
    return ""


def _models_coverage_html(conn: sqlite3.Connection, models_dir: str = "") -> str:
    """Coverage page (brief \u00a77/\u00a711): live-measured counts, never typed."""
    banner = _banner_html(conn)
    counts = _model_counts(conn)

    def n(key: str) -> str:
        v = counts.get(key)
        return f"{v:,}" if isinstance(v, int) else "\u2014 (table absent in this export)"

    # Baseline table (brief §7): every cell is a live count above; the
    # complements are computed in _model_counts, never typed here.
    baseline = [
        ("Rows in the export's base table", "items_total", "creatures_total"),
        ("With a display-info row (direct or appearance chain)",
         "items_with_display", "creatures_with_display"),
        ("With no display-info row", "items_no_display", "creatures_no_display"),
        ("Resolving a model FDID (union of paths)",
         "items_resolving_union", "creatures_resolving"),
        ("Not resolving a model in this export",
         "items_not_resolving", "creatures_not_resolving"),
        ("Distinct mesh FDIDs (nonzero)",
         "item_fdids_union", "creature_fdids"),
    ]
    body_rows = "".join(
        f"<tr><td>{escape(label)}</td><td>{escape(n(ik))}</td><td>{escape(n(ck))}</td>"
        f"<td><code>{escape(_MODEL_UNVERIFIED)}</code></td></tr>"
        for label, ik, ck in baseline
    )
    detail = [
        ("Items reaching a display info (appearance chain)", n("items_reaching_display")),
        ("Items resolving a model FDID (appearance chain)", n("items_resolving")),
        ("Distinct item mesh FDIDs (appearance chain)", n("item_fdids")),
        ("Item 733 display-info rows (negative control)", n("item733_display_rows")),
        ("NPC 1 Creature rows (negative control)", n("npc1_rows")),
    ]
    detail_rows = "".join(
        f"<tr><td>{escape(label)}</td><td>{escape(value)}</td>"
        f"<td><code>{escape(_MODEL_UNVERIFIED)}</code></td></tr>"
        for label, value in detail
    )
    manifest_data = _model_manifest_data(models_dir)
    source_sha = str(manifest_data.get("source_sha256") or _MODEL_SOURCE_SHA256)
    source_db = str(manifest_data.get("source_db") or _MODEL_SOURCE_DB)
    status_counts = _model_manifest_status_counts(models_dir)
    if models_dir and manifest_data:
        scope_for = {
            "exported": "sidecar store fact (manifest row)",
            "no-model-in-export": _MODEL_UNVERIFIED,
            "not-in-client-export": _MODEL_UNVERIFIED,
            "export-failed": "sidecar store fact (manifest row)",
            "unstatused": "pre-schema spike row (manifest row)",
            "other": "sidecar store fact (manifest row)",
        }
        status_rows = "".join(
            f"<tr><td><code>{escape(s)}</code></td><td>{status_counts[s]:,}</td>"
            f"<td>{escape(scope_for[s])}</td></tr>"
            for s in (*_MODEL_MANIFEST_STATUSES, "unstatused", "other")
        )
        status_html = (
            "<table><tr><th>Manifest status</th><th>Rows</th><th>Install scope</th></tr>"
            f"{status_rows}</table>"
        )
    else:
        status_html = (
            '<p class="muted">No model manifest is configured on this server '
            "(start with <code>--models-dir</code> pointing at the sidecar store); "
            "manifest status counts are therefore unavailable, not zero.</p>"
        )
    manifest = _model_manifest(models_dir)
    if manifest:
        mrows = "".join(
            f"<tr><td>{fdid}</td><td>{escape(str(r.get('status') or ''))}</td>"
            f"<td>{escape(str(r.get('triangles') if r.get('triangles') is not None else '\u2014'))}</td>"
            f"<td>{escape(str(r.get('materials') if r.get('materials') is not None else '\u2014'))}</td>"
            f"<td>{escape(str(r.get('textures') if r.get('textures') is not None else '\u2014'))}</td>"
            f"<td>{escape(str((r.get('sha256') or '')[:16]))}</td></tr>"
            for fdid, r in sorted(manifest.items())
        )
        manifest_html = (
            "<table><tr><th>FileDataID</th><th>Status</th><th>Triangles</th>"
            f"<th>Materials</th><th>Textures</th><th>SHA-256 (first 16)</th></tr>{mrows}</table>"
        )
    else:
        manifest_html = (
            '<p class="muted">No model manifest is configured on this server '
            "(start with <code>--models-dir</code> pointing at the sidecar store).</p>"
        )
    # Density S1 (PAGE-DENSITY-BRIEF §3): the three-state legend stays in
    # the reading path, worded as export states (never client verdicts);
    # the manifest summary line is derived from the live manifest, not
    # typed, so an unconfigured server never claims exported rows.
    legend_html = (
        '<p class="muted">These are export states, not client verdicts:</p><ul>'
        "<li><code>exported</code> — the export has a model row for this FileDataID.</li>"
        "<li><code>no-model-in-export</code> — the record is in the export, but this build "
        f'carries no model row for it (item 733: {escape(n("item733_display_rows"))} display-info rows).</li>'
        "<li><code>not-in-client-export</code> — this export carries no row for the record "
        f'at all (NPC 1: {escape(n("npc1_rows"))} Creature rows).</li></ul>'
    )
    if manifest:
        manifest_summary = (
            f'<p class="muted">{len(manifest):,} models, one row each, all '
            "<code>exported</code>; full manifest, measure queries and citations below.</p>"
        )
    else:
        manifest_summary = (
            '<p class="muted">No manifest rows are listed below; the manifest note, '
            "measure queries and citations are in the disclosure.</p>"
        )
    queries_pre = "\n".join(_MODEL_COVERAGE_QUERIES)
    body = f"""
<div class="wrap-detail">
<div class="crumb"><a href="/">Home</a><span class="sep">\u203a</span>Models</div>
<h1>Model coverage</h1>
<p class="firstline coverage-firstline">How many records in this pinned export resolve to a display model. Every count below is measured from the export this server is running, with the queries shown — re-run <code>toolkit/scripts/measure_model_coverage.py &lt;export.sqlite&gt;</code> on any new build before quoting a number; its output must match this page.</p>
<section><h2>Measured baseline</h2><table><tr><th>Metric</th><th>Items</th><th>Creatures</th><th>Install scope</th></tr>{body_rows}</table>
<p class="muted">Chain detail (appearance path only; the baseline above is the union of paths):</p><table><tr><th>Metric</th><th>Count</th><th>Install scope</th></tr>{detail_rows}</table></section>
<section><h2>Three states</h2>{legend_html}<table><tr><th>Status</th><th>Wording on record pages</th><th>Meaning</th><th>Count basis</th></tr>
<tr><td><code>exported</code></td><td>viewer shown</td><td>A model row for this FileDataID is in the sidecar manifest.</td><td>Manifest rows: {status_counts['exported']:,}</td></tr>
<tr><td><code>no-model-in-export</code></td><td>No model in this client build</td><td>The record exists in this client export but no model row or path resolves for it. ({escape(_MODEL_UNVERIFIED)}.)</td><td>Items not resolving: {escape(n('items_not_resolving'))}; Creatures not resolving: {escape(n('creatures_not_resolving'))}</td></tr>
<tr><td><code>not-in-client-export</code></td><td>Not in this client build</td><td>The record itself is absent from this client export (world-layer-only). ({escape(_MODEL_UNVERIFIED)}.)</td><td>Manifest rows: {status_counts['not-in-client-export']:,}; NPC 1 Creature rows: {escape(n('npc1_rows'))}</td></tr></table></section>
<section><h2>Manifest status counts</h2>{status_html}</section>
{manifest_summary}
<details><summary>Where these numbers come from — full manifest table, measure queries, build pin and PLAN.md §19 citations</summary>
<p class="muted coverage-firstline">Build pin: <code>{escape(_MODEL_BUILD_PIN)}</code> · source <code>{escape(source_db)}@sha256:{escape(source_sha)}</code> · base+hotfix layer (DBCache replay applied for this export). Per PLAN.md §19, a client-cannot claim needs an install-wide measured check — all DB2/DBC tables in the installed build (not only this SQLite export), DBDefs/schemas, the CASC file listing, and client Lua/XML where relevant — with counts, method and build pin; a census of this export is a hypothesis about the client, not proof of a gap. Field verdicts live in <code>CLIENT-DISCOVERY-2.md</code>: for these model claims there is no ledger row yet (install-wide check pending), so every export-only count below carries <code>{escape(_MODEL_UNVERIFIED)}</code>.</p>
<section><h2>Exported in this slice</h2>{manifest_html}
<p class="muted">Negative controls (live counts): item 733 is <code>no-model-in-export</code> ({escape(n('item733_display_rows'))} display-info rows; {escape(_MODEL_UNVERIFIED)}); NPC 1 is <code>not-in-client-export</code> ({escape(n('npc1_rows'))} Creature rows; {escape(_MODEL_UNVERIFIED)}). WMO models are excluded from this slice. This page carries counts, IDs, hashes and paths only — no asset bytes.</p></section>
<section><h2>Measure-first queries</h2><div class="coverage-pre">{escape(queries_pre)}</div></section>
</details>
</div>
"""
    return _html_page("Model coverage", body, drawer_html=banner)


def _coverage_report(conn, worldlayer_conn=None, world_conn=None, *, oracle_available=False, icons_enabled=False, models_dir="", code=None) -> dict:
    """Live coverage report for /coverage + /api/v1/coverage (coverage.py).

    Counts/named-sample come from the same index queries that serve the
    browse pages; names are used only as a boolean here, never emitted.
    """
    counts = _kind_counts(conn, worldlayer_conn, world_conn)
    named = {}
    for kind in INDEX_KINDS:
        rows, _total, unavailable = _kind_page(kind, conn, worldlayer_conn, world_conn, 1, 1)
        named[kind] = bool(rows and rows[0][1]) if not unavailable else False
    model_records: dict[str, int] = {}
    if models_dir:
        manifest_rows = _model_manifest(models_dir)
        for (kind, _ident), fdid in _MODEL_EXPORTED.items():
            row = manifest_rows.get(fdid) or {}
            if row.get("status", "exported") == "exported":
                model_records[kind] = model_records.get(kind, 0) + 1
    meta = schema.meta(conn)
    return coverage.build_coverage(
        client_conn=conn, worldlayer_conn=worldlayer_conn, counts=counts,
        named=named, icons_enabled=icons_enabled,
        models_configured=bool(models_dir), model_records=model_records,
        oracle_available=oracle_available, retrieved_at=_now(),
        build={"version": meta.get("build_version") or "unknown",
               "locale": meta.get("locale") or "",
               "dbcache_status": meta.get("dbcache_status") or "missing"},
        code_short=(code or {}).get("short") or "",
    )


def _icon_tile_html(icon_id: object, css_class: str = "ric", *, icons_enabled: bool = False) -> str:
    """Icon tile: "?" glyph underlay plus a same-origin image when the export
    carries an icon file ID *and* icons are configured (``--icons-dir``).
    When icons are not configured no ``/icons/`` URL is emitted at all, so
    the browser issues no 404 request and the honest "?" tile shows."""
    inner = '<span class="noicon">?</span>'
    if icons_enabled and isinstance(icon_id, int) and not isinstance(icon_id, bool) and icon_id > 0:
        inner += (
            f'<img src="/icons/{icon_id}.png" alt="" '
            'onerror="this.remove()">'
        )
    return f'<span class="{css_class}" aria-hidden="true">{inner}</span>'


def _quality_style(quality_id: object) -> str:
    color = _QUALITY_COLORS.get(quality_id) if isinstance(quality_id, int) else None
    return f' style="color:{color}"' if color else ""


def _search_html(conn: sqlite3.Connection, query: str, fts_conn: sqlite3.Connection | None = None, wconn: sqlite3.Connection | None = None, *, icons_enabled: bool = False, kind_filter: str = "") -> str:
    form = (
        '<div class="omniwrap"><form class="omni" method="get" action="/search">'
        '<span class="icon" aria-hidden="true">⌕</span>'
        f'<input name="q" value="{escape(query, quote=True)}" placeholder="Search, or ask a question…" autocomplete="off" spellcheck="false" aria-label="Search, or ask" role="combobox" aria-expanded="false" aria-haspopup="listbox" aria-autocomplete="list" aria-controls="omnibar-listbox-hero">'
        '<button type="button" class="qclear" aria-label="Clear search" title="Clear search">×</button>'
        f'<button type="button" class="mode-pill{" ask" if _question_like(query) else ""}">{"ASK" if _question_like(query) else "SEARCH"}</button>'
        "<kbd>/</kbd></form>"
        '<div class="drop" id="omnibar-listbox-hero" role="listbox"></div></div>'
    )
    hint = (
        '<div class="ask-hint show">That reads like a <b>question</b> — the omnibar above answers '
        "these from the pinned export, with sources. This page shows <b>search</b> results only.</div>"
        if _question_like(query) else '<div class="ask-hint" id="askHint"></div>'
    )
    # Live question hint target for pages where the query is not (yet) a question.
    hint = hint.replace('class="ask-hint"', 'class="ask-hint" id="askHint"', 1) if 'id="askHint"' not in hint else hint
    crumb = (
        '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>Search'
        + (f'<span class="sep" aria-hidden="true">›</span><span class="here">“{escape(query)}”</span>' if query.strip() else "")
        + "</div>"
    )
    if not query.strip():
        if wconn is not None:
            idle_text = (
                "traced to the pinned export. Search covers items, spells, quests, NPCs, "
                "objects, zones, factions, and dungeons — quests, NPCs, and objects come from the QuestieDB world layer."
            )
        else:
            idle_text = (
                "traced to the pinned export. Quests are not searchable in this build and are absent "
                'rather than faked.'
            )
        idle = (
            '<div class="state"><div class="t">The full list behind the omnibar.</div>'
            '<p class="m">Same engine, same ranking — up to <b>20 rows</b> per query, every value '
            f'{idle_text}</p><div class="examples left">'
            '<button type="button" class="ex" data-q="thunder">thunder</button>'
            '<button type="button" class="ex" data-q="thunderfury">thunderfury</button>'
            '<button type="button" class="ex" data-q="worn">worn</button>'
            '<button type="button" class="ex" data-q="19019">19019</button>'
            "</div></div>"
        )
        return f'<div class="wrap-detail">{crumb}<h1>Search</h1>{form}{hint}<div style="margin-top:28px">{idle}</div></div>'

    rows = _merged_search_rows(conn, query, MAX_RESULTS, fts_conn, wconn)
    total = _merged_search_total(conn, query, fts_conn, wconn)
    if not rows:
        nomatch = (
            '<div class="state"><div class="t">No matches.</div>'
            '<p class="m">Check spelling. Try fewer letters — the search matches numbers first, '
            "then exact names, then names starting with what you typed, then names containing it."
            '</p><div class="examples left">'
            '<button type="button" class="ex" data-q="thunderfury">thunderfury</button>'
            '<button type="button" class="ex" data-q="worn">worn</button>'
            "</div></div>"
        )
        return f'<div class="wrap-detail">{crumb}<h1>Search</h1>{form}{hint}<div style="margin-top:28px">{nomatch}</div></div>'

    hits = _search_row_fields(conn, rows)
    totals_by_kind = _search_totals_by_kind(conn, query, fts_conn, wconn)
    n_items = sum(1 for h in hits if h["kind"] == "item")
    n_spells = sum(1 for h in hits if h["kind"] == "spell")
    n_quests = sum(1 for h in hits if h["kind"] == "quest")
    n_npcs = sum(1 for h in hits if h["kind"] == "npc")
    n_objects = sum(1 for h in hits if h["kind"] == "object")
    n_item_sets = sum(1 for h in hits if h["kind"] == "item_set")
    n_dungeons = sum(1 for h in hits if h["kind"] == "dungeon")
    n_zones = sum(1 for h in hits if h["kind"] == "zone")
    n_factions = sum(1 for h in hits if h["kind"] == "faction")
    n_reputations = sum(1 for h in hits if h["kind"] == "reputation")
    if total > len(rows):
        summary = (
            f"Showing <strong>{len(rows)}</strong> of <strong>{total}</strong> matching records "
            f"— at most {MAX_RESULTS} are shown per search. Refine the search to narrow it down."
        )
    else:
        summary = (
            f"<strong>{total}</strong> matching record{'s' if total != 1 else ''} in the export — "
            "this is the complete match set, not the first page of a longer list."
        )
    row_html = []
    for hit in hits:
        kind = str(hit["kind"])
        name = str(hit["name"] or "—")
        style = _quality_style(hit.get("quality_id")) if kind == "item" else ' style="color:#8fb3e8"'
        deprecated = ask_engine.is_deprecated_name(name)
        dep = '<span class="dep">DEPRECATED</span>' if deprecated else ""
        display_name = (
            re.sub(r"[\s,\-–—]*deprecated\s*$", "", name, flags=re.IGNORECASE).strip() or name
        ) if deprecated else name
        hidden = ' style="display:none"' if kind_filter and kind != kind_filter else ""
        row_html.append(
            f'<li><a class="srow" data-kind="{escape(kind)}" href="{escape(str(hit.get("path") or _record_path(kind, int(hit["id"]))))}"{hidden}>'
            f'{_icon_tile_html(hit.get("icon_id"), icons_enabled=icons_enabled)}'
            f'<span class="kind{" spell" if kind == "spell" else ""}">{escape(kind)}</span>'
            f'<span class="n"{style}>{escape(display_name)}</span>{dep}'
            f'<span class="id" aria-hidden="true">#{int(hit["id"])}</span></a></li>'
        )
    head = (
        '<div class="rhead"><span class="rcount"><span class="n">' + str(total) + "</span> result"
        + ("s" if total != 1 else "")
        + '</span><span class="rmeta">Reported from the pinned export, not guessed.</span></div>'
    )
    tabs = (
        '<div class="tabs" role="tablist">'
        f'<button type="button" class="tab{" on" if not kind_filter else ""}" data-f="all">All<span class="cnt">{len(hits)} of {total}</span></button>'
        f'<button type="button" class="tab" data-f="item">Items<span class="cnt">{n_items} of {totals_by_kind.get("item", n_items)}</span></button>'
        f'<button type="button" class="tab" data-f="spell">Spells<span class="cnt">{n_spells} of {totals_by_kind.get("spell", n_spells)}</span></button>'
        + (
            f'<button type="button" class="tab" data-f="item_set">Item sets<span class="cnt">{n_item_sets} of {totals_by_kind.get("item_set", n_item_sets)}</span></button>'
            if n_item_sets or totals_by_kind.get("item_set")
            else ""
        )
        + (
            f'<button type="button" class="tab" data-f="quest">Quests<span class="cnt">{n_quests} of {totals_by_kind.get("quest", n_quests)}</span></button>'
            f'<button type="button" class="tab{" on" if kind_filter == "npc" else ""}" data-f="npc">NPCs<span class="cnt">{n_npcs} of {totals_by_kind.get("npc", n_npcs)}</span></button>'
            f'<button type="button" class="tab" data-f="object">Objects<span class="cnt">{n_objects} of {totals_by_kind.get("object", n_objects)}</span></button>'
            if wconn is not None else ""
        )
        + (
            f'<button type="button" class="tab" data-f="zone">Zones<span class="cnt">{n_zones} of {totals_by_kind.get("zone", n_zones)}</span></button>'
            if n_zones or totals_by_kind.get("zone") else ""
        )
        + (
            f'<button type="button" class="tab" data-f="faction">Factions<span class="cnt">{n_factions} of {totals_by_kind.get("faction", n_factions)}</span></button>'
            if n_factions or totals_by_kind.get("faction") else ""
        )
        + (
            f'<button type="button" class="tab" data-f="reputation">Reputation<span class="cnt">{n_reputations} of {totals_by_kind.get("reputation", n_reputations)}</span></button>'
            if n_reputations or totals_by_kind.get("reputation") else ""
        )
        + (
            f'<button type="button" class="tab" data-f="dungeon">Dungeons<span class="cnt">{n_dungeons} of {totals_by_kind.get("dungeon", n_dungeons)}</span></button>'
            if totals_by_kind.get("dungeon") else ""
        )
        + "</div>"
    )
    return (
        f'<div class="wrap-detail">{crumb}<h1>Search</h1>{form}{hint}{head}{tabs}'
        f'<ul class="results" role="list">{"".join(row_html)}</ul>'
        f'<div class="capnote">{summary}</div></div>'
    )




# Human-readable names for the two Item enums a lay reader meets on the HTML
# record page (the shareable URL shape). Only well-established DB2 values are
# decoded; anything unlisted falls back to the raw id, never a guess. The raw
# numeric id is always shown alongside ("Weapon (2)"), so provenance is intact.
_ITEM_CLASS_NAMES = {
    0: "Consumable",
    1: "Container",
    2: "Weapon",
    3: "Gem",
    4: "Armor",
    5: "Reagent",
    6: "Projectile",
    7: "Trade Goods",
    8: "Recipe",
}
# Subclass meanings are per-class; only Weapon and Armor are decoded, and only
# the values attested in the pinned export are listed.
_ITEM_SUBCLASS_NAMES = {
    2: {  # Weapon
        0: "Axe", 1: "Axe", 2: "Bow", 3: "Gun", 4: "Mace", 5: "Mace",
        6: "Polearm", 7: "Sword", 8: "Sword", 10: "Staff", 13: "Fist Weapon",
        14: "Miscellaneous", 15: "Dagger", 16: "Thrown", 17: "Spear",
        18: "Crossbow", 19: "Wand",
    },
    4: {  # Armor
        0: "Miscellaneous", 1: "Cloth", 2: "Leather", 3: "Mail", 4: "Plate",
        6: "Shield", 7: "Libram", 8: "Idol", 9: "Totem",
    },
}


_INVENTORY_TYPE_NAMES = {
    0: "Non-equippable",  # INVTYPE_NON_EQUIP: a real bucket, not a slot
    1: "Head", 2: "Neck", 3: "Shoulder", 4: "Shirt", 5: "Chest", 6: "Waist",
    7: "Legs", 8: "Feet", 9: "Wrist", 10: "Hands", 11: "Finger", 12: "Trinket",
    13: "One-Hand", 14: "Shield", 15: "Ranged", 16: "Back", 17: "Two-Hand",
    18: "Bag", 19: "Tabard", 20: "Robe", 21: "Main Hand", 22: "Off Hand",
    23: "Holdable", 24: "Ammo", 25: "Thrown",
}


def _item_field_display(field: str, value: object, fields: dict) -> str:
    """HTML display text for one item field: decoded enums, honest level 0."""
    if field == "class_id" and isinstance(value, int):
        name = _ITEM_CLASS_NAMES.get(value)
        return f"{name} ({value})" if name else str(value)
    if field == "subclass_id" and isinstance(value, int):
        per_class = _ITEM_SUBCLASS_NAMES.get(fields.get("class_id"))
        name = per_class.get(value) if per_class else None
        return f"{name} ({value})" if name else str(value)
    if field == "inventory_type" and isinstance(value, int):
        name = _INVENTORY_TYPE_NAMES.get(value)
        return f"{name} ({value})" if name else str(value)
    if field == "quality_id" and value is not None:
        name = ask_engine.quality_name(value)
        return f"{name.capitalize()} ({value})" if name else str(value)
    if field == "required_level" and value == 0:
        # Verified against the export (e.g. items 4977/6802/6829/281289): 0 is
        # the stored value and reads as "no minimum level", not a level a
        # player must reach. Say so instead of printing a bare "0".
        return "0 (no minimum level)"
    return _fmt(value)


def _item_set_memberships(conn: sqlite3.Connection, item_id: int) -> list[tuple[int, str | None]]:
    """Sets whose ItemSet.ItemID_* slots contain ``item_id`` (id, name)."""
    if not _has_table(conn, "ItemSet"):
        return []
    try:
        cols = [r[1] for r in conn.execute("PRAGMA table_info(ItemSet)")]
        slot_cols = sorted(
            (c for c in cols if c.startswith("ItemID_") and c[7:].isdigit()),
            key=lambda c: int(c[7:]),
        )
        if not slot_cols:
            return []
        cond = " OR ".join(f"{c} = ?" for c in slot_cols)
        rows = conn.execute(
            f"SELECT ID, Name_lang FROM ItemSet WHERE {cond} ORDER BY ID",
            [item_id] * len(slot_cols),
        ).fetchall()
    except sqlite3.Error:
        return []
    return [(int(r["ID"]), r["Name_lang"]) for r in rows]


def _detail_html(conn: sqlite3.Connection, kind: str, ident: int, rec: dict, *, icons_enabled: bool = False, code: dict[str, str] | None = None, models_dir: str = "", drop_sources_ctx: dict | None = None) -> tuple[int, str]:
    drawer = _banner_html(conn, code)
    if rec["availability"] == "not_available":
        body = (
            '<div class="wrap-detail"><div class="crumb"><a href="/">Home</a></div>'
            f"<h1>Not available</h1><p>No {escape(kind)} record with ID {ident}.</p></div>"
        )
        return 404, _html_page(f"{kind} {ident} not available", body, drawer_html=drawer, icons_enabled=icons_enabled)

    fields = rec["fields"]
    prov = rec.get("provenance") or {}
    name = fields.get("name") or "not available"
    is_item = kind == "item"

    def display(field: str, value: object) -> str:
        if value is None:
            return '<span class="missing">not in export</span>'
        if value == "":
            return '<span class="empty">empty — present, no text</span>'
        if is_item:
            return _item_field_display(field, value, fields)
        return escape(str(value))

    class_word = _ITEM_CLASS_NAMES.get(fields.get("class_id")) if is_item else None
    subclass_word = None
    if is_item:
        per_class = _ITEM_SUBCLASS_NAMES.get(fields.get("class_id"))
        subclass_word = per_class.get(fields.get("subclass_id")) if per_class else None
    inv_word = _INVENTORY_TYPE_NAMES.get(fields.get("inventory_type")) if is_item else None
    type_parts = [w for w in (class_word, subclass_word, inv_word) if w]
    type_line = " · ".join(type_parts) if type_parts else ("Item" if is_item else "Spell")

    # Spell tooltip hero (record page only): resolve template tokens from
    # SpellEffect with per-token provenance chips / honest unresolved
    # states. API and embed stay on the raw fields (SPELL-TOOLTIP-BRIEF §2).
    spell_tokens: list[str] = []
    spell_resolutions: dict[str, dict] = {}
    spell_dup_fields: list[str] = []
    _meta_map: dict[str, str] = {}
    if not is_item:
        try:
            _meta_map = schema.meta(conn)
        except Exception:
            _meta_map = {}
        _seen_tok: set[str] = set()
        for _f in ("description", "subtext", "aura_description"):
            for _m in ask_engine._TEMPLATE_UNIT_RE.finditer(str(fields.get(_f) or "")):
                if _m.group(0) not in _seen_tok:
                    _seen_tok.add(_m.group(0))
                    spell_tokens.append(_m.group(0))
        spell_resolutions = ask_engine.resolve_spell_template(conn, ident, spell_tokens)

    def _tok_state_copy(res: dict) -> str:
        state = res.get("state") or ""
        if state == "not-in-export":
            src = res.get("source_spell")
            if res.get("via_spell") is not None and src is not None and src != ident:
                return f"not in export (spell {src})"
            if src is not None and src != ident:
                return f"not in export (spell {src})"
            return "not in export"
        if state == "slot-absent":
            return "not resolved — slot absent"
        if state == "ambiguous":
            rows_n = res.get("rows") or 0
            return (f"not resolved — ambiguous slot ({rows_n} rows, values differ)"
                    if rows_n else "not resolved — ambiguous slot")
        if state == "scales":
            return "not resolved — scales with level"
        if state == "duration":
            return "not resolved — duration not wired"
        if state == "expression":
            return "not resolved — expression cannot be evaluated"
        return "not resolved — token semantics not defined"

    def _source_desc(src: dict, *, full: bool) -> str:
        # Full form (chip title) carries the client: prefix; the panel's
        # short source stays behind the disclosure's wording (YELLOW-6).
        parts = [f"client:SpellEffect.{src.get('column', '')}" if full
                 else f"SpellEffect.{src.get('column', '')}"]
        if src.get("via_spell") is not None:
            parts.append(f"spell {src['via_spell']} → spell {src.get('source_spell')}")
        else:
            parts.append(f"spell {src.get('source_spell')}")
        parts.append(f"slot {src.get('slot')}")
        rows_n = src.get("rows") or 0
        parts.append("1 row agrees" if rows_n == 1 else f"{rows_n} rows agree")
        if full:
            parts.append("difficulty 0 (base/all)")
            if src.get("confidence") == "lower":
                parts.append("lower confidence")
            parts.append(f"build {_meta_map.get('build_version') or 'unknown'}")
            parts.append(_meta_map.get("locale") or "unknown locale")
            parts.append(f"dbcache {_meta_map.get('dbcache_status') or 'unknown'}")
        return " · ".join(str(p) for p in parts)

    def _chip_html(res: dict) -> str:
        descs = [_source_desc(s, full=True) for s in res.get("sources") or []]
        title = "; ".join(descs)
        return (f'<span class="src-chip source-chip" title="{escape(title)}" '
                f'aria-label="Source: {escape(title)}">SpellEffect</span>')

    def _render_spell_line(text: str) -> str:
        out = ""
        pos = 0
        for m in ask_engine._TEMPLATE_UNIT_RE.finditer(text):
            out += escape(text[pos:m.start()])
            unit = m.group(0)
            res = spell_resolutions.get(unit) or {}
            if res.get("status") == "resolved":
                out += f"{escape(str(res.get('value')))}{_chip_html(res)}"
            else:
                out += (f'<span class="tok-unres">{escape(unit)} '
                        f'<span class="tok-state">({_tok_state_copy(res)})</span></span>')
            pos = m.end()
        out += escape(text[pos:])
        return out

    # Tooltip hero card: in-game look, raw values only, no build line (that
    # lives in the header Details drawer now).
    h1_style = _quality_style(fields.get("quality_id")) if is_item else ' style="color:#8fb3e8"'
    icon = _icon_tile_html(fields.get("icon_id") if is_item else None, "tt-icon", icons_enabled=icons_enabled)
    tt_lines = []
    if is_item and fields.get("item_level") is not None:
        tt_lines.append(f'<div class="tt-line">Item Level {escape(str(fields["item_level"]))}</div>')
    if is_item and fields.get("required_level") is not None:
        req = fields["required_level"]
        req_text = "No minimum level" if req == 0 else f"Requires Level {req}"
        tt_lines.append(f'<div class="tt-line req">{escape(req_text)}</div>')
    desc = fields.get("description")
    if is_item and desc:
        tt_lines.append(f'<div class="tt-desc">{escape(str(desc))}</div>')
    if not is_item:
        _seen_raw: set[str] = set()
        _hero_rendered = False
        for _field, _cls in (("description", "tt-desc"), ("subtext", "tt-desc"),
                             ("aura_description", "tt-aura")):
            _raw = fields.get(_field)
            if not _raw:
                continue
            _raw_s = str(_raw)
            if _raw_s in _seen_raw:
                spell_dup_fields.append(_field)
                continue
            _seen_raw.add(_raw_s)
            tt_lines.append(f'<div class="{_cls}">{_render_spell_line(_raw_s)}</div>')
            _hero_rendered = True
        if not _hero_rendered and all(fields.get(f) == "" for f in
                                       ("description", "subtext", "aura_description")):
            tt_lines.append('<div class="empty-note">empty — present, no text</div>')
    elif fields.get("aura_description"):
        tt_lines.append(f'<div class="tt-aura">{escape(str(fields["aura_description"]))}</div>')
    if rec["availability"] == "partial" or rec.get("missing"):
        tt_lines.append('<div class="tt-partial">Some fields are not in this export — see below.</div>')
    ttcard = (
        '<div class="ttcard' + ('' if is_item else ' spell') + '"><div class="tt-head">' + icon
        + f"<h1{h1_style}>{escape(str(name))}</h1></div>"
        + f'<div class="tt-type">{escape(type_line)}</div>'
        + "".join(tt_lines) + "</div>"
    )

    # Plain-language first line beside the hero.
    if is_item:
        bits = []
        if fields.get("item_level") is not None:
            bits.append(f"Item Level {fields['item_level']}")
        if fields.get("required_level") is not None:
            bits.append("no minimum level" if fields["required_level"] == 0 else f"requires level {fields['required_level']}")
        first = f"{name} — {escape(type_line)}" + (f", {', '.join(bits)}." if bits else ".")
    else:
        sub = fields.get("subtext")
        first = escape(str(name)) + (f" — {escape(str(sub))}." if sub else " — a spell in this export.")

    field_labels = {
        "name": "Name", "description": "Description", "item_level": "Item level",
        "required_level": "Required level", "quality_id": "Quality",
        "class_id": "Class", "subclass_id": "Subclass",
        "inventory_type": "Inventory type", "material": "Material", "icon_id": "Icon file ID",
        "subtext": "Subtext", "aura_description": "Aura description",
    }
    if is_item:
        grid_fields = ("name", "description", "item_level", "required_level", "quality_id",
                       "class_id", "subclass_id", "inventory_type")
    else:
        grid_fields = ("name", "subtext", "description", "aura_description")
    grid_rows = ""
    for f in grid_fields:
        p = prov.get(f) or {}
        # Density S3 (PAGE-DENSITY-BRIEF §3/§8 ruling 3): the row-expand
        # keeps the status span only; source/build/locale live in the
        # "Where this came from" disclosure below, not beside every row.
        prov_spans = "".join(
            f"<span>{escape(label)} <b>{escape(str(p.get(key) or '—'))}</b></span>"
            for label, key in (("status", "status"),)
        )
        grid_rows += (
            f'<div class="frow"><span class="fl">{escape(field_labels.get(f, f))}</span>'
            f'<span class="fv">{display(f, fields.get(f))}</span></div>'
            f'<div class="prov">{prov_spans}</div>'
        )

    # Full provenance behind one disclosure — including the raw Material /
    # Icon file ID values, which stay out of the primary grid (RED-6b).
    prov_rows = ""
    for f, p in prov.items():
        value_text = _item_field_display(f, fields.get(f), fields) if is_item else _fmt(fields.get(f))
        prov_rows += (
            f"<tr><th>{escape(f)}</th><td>{value_text}</td>"
            f"<td>{escape(p.get('source') or '—')}</td><td>{escape(p.get('status') or '—')}</td>"
            f"<td>{escape(p.get('build') or '—')}</td><td>{escape(p.get('locale') or '—')}</td></tr>"
        )

    extra = ""
    conflicts = rec.get("conflicts") or []
    if conflicts:
        rows = "".join(
            f"<tr><td>{escape(c.get('field', '—'))}</td><td>{_fmt(c.get('client'))}</td>"
            f"<td>{_fmt(c.get('secondary'))}</td></tr>" for c in conflicts
        )
        extra += (
            "<section><h2>Secondary source conflicts</h2><table><tr><th>Field</th><th>Client</th>"
            f"<th>Secondary</th></tr>{rows}</table>"
            '<p class="muted">The client value remains primary; review the secondary value and open a correction.</p></section>'
        )
    stale = rec.get("stale") or {}
    if stale.get("reasons"):
        extra += (
            "<section><h2>Stale secondary source</h2>"
            f"<p>{escape('; '.join(stale.get('reasons') or []))}</p>"
            '<p class="muted">The client value remains primary; do not treat the secondary snapshot as current.</p></section>'
        )

    effects_html = ""
    if not is_item and spell_tokens:
        tokens = spell_tokens
        resolved_n = sum(1 for t in tokens
                         if spell_resolutions.get(t, {}).get("status") == "resolved")
        erows = ""
        for tok in tokens:
            res = spell_resolutions.get(tok) or {}
            if res.get("status") == "resolved":
                src_short = "; ".join(_source_desc(s, full=False) for s in res.get("sources") or [])
                if res.get("confidence") == "lower":
                    src_short += " · lower confidence"
                erows += (f'<div class="erow"><span class="tok">{escape(tok)}</span>'
                          f'<span class="val">{escape(str(res.get("value")))}</span>'
                          f'<span class="src">{escape(src_short)}</span></div>')
            else:
                erows += (f'<div class="erow"><span class="tok">{escape(tok)}</span>'
                          f'<span class="val unres">{escape(_tok_state_copy(res))}</span>'
                          f'<span class="src"></span></div>')
        # Audit-only rows: effect slots no text token references, and any
        # field identical to an earlier hero line (shown once in the hero).
        referenced_slots: set[int] = set()
        for tok in tokens:
            for mm in ask_engine._PLACEHOLDER_RE.finditer(tok):
                if mm.group(1) is not None:
                    continue
                if mm.group(2) == "s" and mm.group(3) and int(mm.group(3)) >= 1:
                    referenced_slots.add(int(mm.group(3)) - 1)
                elif mm.group(2) == "x":
                    referenced_slots.add(int(mm.group(3)) - 1 if mm.group(3) else 0)
                elif mm.group(4) == "x":
                    referenced_slots.add(0)
        for slot_row in ask_engine.spell_effect_audit_slots(conn, ident):
            if slot_row["slot"] in referenced_slots:
                continue
            if slot_row["status"] == "resolved" and slot_row.get("value") is not None:
                val_txt = str(slot_row["value"])
            else:
                val_txt = _tok_state_copy({"state": slot_row.get("state") or "",
                                           "rows": slot_row.get("rows") or 0,
                                           "source_spell": ident, "via_spell": None})
            erows += (f'<div class="erow audit"><span class="tok">effect slot {slot_row["slot"]}</span>'
                      f'<span class="val">{escape(val_txt)}</span>'
                      f'<span class="src">not referenced by text</span></div>')
        _field_labels = {"description": "Description", "subtext": "Subtext",
                         "aura_description": "Aura description"}
        for dup_field in spell_dup_fields:
            erows += (f'<div class="erow audit"><span class="tok">{escape(_field_labels.get(dup_field, dup_field))}</span>'
                      f'<span class="val">identical to an earlier line — shown once in hero</span>'
                      f'<span class="src"></span></div>')
        effects_html = (
            '<div class="effects"><div class="effects-head"><h2>Template variables</h2>'
            f'<span class="hint">{len(tokens)} found · {resolved_n} resolved · '
            f'{len(tokens) - resolved_n} unresolved</span></div>'
            + erows
            + '<div class="effects-foot">Resolved values come from SpellEffect rows '
              'for this spell. Anything else is shown as not resolved or not in export '
              'rather than guessed.</div></div>'
        )
        # Template-variable provenance joins the one main disclosure
        # below (YELLOW-6: no second "Where this came from" flap).
        prov_rows += (
            "<tr><th>template variables</th><td>Resolved values come from "
            "client:SpellEffect rows for this spell. Anything not listed there is shown as not resolved "
            "or not in export rather than guessed.</td><td>client:SpellEffect</td><td>available</td><td>—</td><td>—</td></tr>"
        )

    item_set_html = ""
    if is_item:
        memberships = _item_set_memberships(conn, ident)
        if memberships:
            links = ", ".join(
                f'<a href="/item-sets/{sid}">{_qescape(name) if name else f"Item set {sid}"}</a>'
                for sid, name in memberships
            )
            item_set_html = (
                f'<section><h2>Item set</h2><p>Part of {links}.</p></section>'
            )

    drop_sources_html = ""
    if is_item and drop_sources_ctx is not None:
        drop_sources_html = held_drops.render_drop_sources_section(drop_sources_ctx, ident)
        prov_rows += held_drops.drop_sources_drawer_rows(drop_sources_ctx)

    missing_note = ""
    if rec.get("missing"):
        missing_note = (
            '<div class="missing-note"><b>Some fields are not in this export.</b> '
            f"Missing: {escape(', '.join(rec.get('missing') or []))}. "
            f"Gaps: {escape(', '.join(rec.get('gaps') or []) or '—')}.</div>"
        )

    crumb_parts = [f'<a href="/search">{"Items" if is_item else "Spells"}</a>']
    if is_item and class_word:
        crumb_parts.append(f'<span class="sep" aria-hidden="true">›</span>{escape(class_word)}')
    crumb_parts.append(f'<span class="sep" aria-hidden="true">›</span>{escape(str(name))}')
    crumb = f'<div class="crumb">{"".join(crumb_parts)}</div>'

    correction_field = "description" if is_item else "description"
    body = f"""
<div class="wrap-detail">
{crumb}
<div class="hero-detail">
{ttcard}
<div class="titleblock">
<div class="titlecard"><span class="idchip{' spell' if not is_item else ''}">{escape(kind)} · {ident}</span></div>
<div class="typeline">{escape(type_line)}</div>
<p class="firstline">{first}</p>
{_detail_badge(rec['availability'])}
</div>
</div>
{extra}
<div class="grid">{grid_rows}</div>
{effects_html}
{item_set_html}
{drop_sources_html}
{missing_note}
<details><summary>Where this came from</summary><table><tr><th>Field</th><th>Value</th><th>Source</th><th>Status</th><th>Build</th><th>Locale</th></tr>{prov_rows}</table></details>
{_model_section_html(conn, kind, ident, models_dir) if is_item else ""}
<div class="cta"><a class="cbtn" href="/corrections?kind={escape(kind)}&amp;id={ident}&amp;field={escape(correction_field)}">Something wrong? Propose a correction</a><span class="ctatext">A person reviews it first — nothing on this page changes on its own.</span></div>
<p><a class="t" href="/api/v1/{escape(kind)}s/{ident}">JSON</a></p>
</div>
"""
    page_title = str(name) if name and name != "not available" else f"{kind} {ident}"
    return 200, _html_page(page_title, body, drawer_html=drawer, icons_enabled=icons_enabled)





def _qescape(value: object) -> str:
    """Escape HTML text without touching apostrophes/quotes.

    Reason strings and titles must survive verbatim in the page body
    (e.g. "QuestieDB's raw Forever entry ...", "Jitters' Growling Gut");
    html.escape's default quote escaping would turn ' into &#x27;.
    Only & < > are escaped, which is sufficient for text nodes (all
    attribute values on this page are server-generated numeric ids).
    """
    return escape(str(value), quote=False)


_QUEST_RELATION_LABELS = {
    "pre_quest_single": "Requires (single)",
    "pre_quest_group": "Requires (group)",
    "next_in_chain": "Next in chain",
    "child_quest": "Child quest",
    "parent_quest": "Parent quest",
    "in_group_with": "In group with",
    "exclusive_to": "Exclusive to",
    "breadcrumb": "Leads to",
}


_ORACLE_ATTRIBUTION = [
    "Polestar forever-db 2026.12.1 (client build 1.60.1.71346), © Polestar "
    "Guides: core data licensed GPL-3.0-only; mechanics, steps, notes and "
    "schemas licensed CC BY 4.0. Source: "
    "https://github.com/Polestar-Guides/polestar/tree/data-v2026.12.1/forever-db "
    "(accessed 2026-12-22). Names, titles and quest objective lines are "
    "Blizzard Entertainment's and are not covered by these licences.",
    "EG Link: Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.",
    "QuestieDB Forever (layer world:questie) as pinned in the Oracle build "
    "inputs; see THIRD_PARTY-NOTICES.md.",
    "Values on this page are the Oracle's one synthesised value per field "
    "(deterministic merge, ORACLE.md); other layers appear only in the "
    "conflicts ledger below.",
]


def _oracle_value_str(value: object) -> str:
    if value is None:
        return "(none)"
    if isinstance(value, (list, dict)):
        return json.dumps(value, ensure_ascii=False, separators=(",", ":"))
    return str(value)


def _rep_conflict_pairs(value: object) -> list[tuple[int, object]]:
    """Ledger reputation value -> [(faction_id, amount)] pairs.

    Accepts the stored pair lists (`[[faction_id, amount], ...]`) and
    dict entries (`{"faction"/"faction_id": id, "amount": n}`).
    """
    pairs: list[tuple[int, object]] = []
    if not isinstance(value, list):
        return pairs
    for e in value:
        if isinstance(e, (list, tuple)) and len(e) == 2 \
                and isinstance(e[0], int) and not isinstance(e[0], bool):
            pairs.append((e[0], e[1]))
        elif isinstance(e, dict):
            fid = e.get("faction_id", e.get("faction"))
            if isinstance(fid, int) and not isinstance(fid, bool):
                pairs.append((fid, e.get("amount")))
    return pairs


def _faction_name_map(conn: sqlite3.Connection | None,
                      fids: list[int]) -> dict[int, str | None]:
    """Client Faction.Name_lang by ID; {} when the table is absent."""
    wanted = sorted({f for f in fids
                     if isinstance(f, int) and not isinstance(f, bool)})
    names: dict[int, str | None] = {}
    if conn is None or not wanted:
        return names
    try:
        has = conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'table' "
            "AND name = 'Faction'").fetchone()
        if has is None:
            return names
        for fid in wanted:
            row = conn.execute(
                "SELECT Name_lang FROM Faction WHERE ID = ?", (fid,)).fetchone()
            if row is not None:
                names[fid] = row[0]
    except sqlite3.Error:
        return {}
    return names


def _rep_conflict_detail(c: dict, rec: dict,
                         conn: sqlite3.Connection | None) -> str | None:
    """Pair-level reputation conflict diff with faction names (R3).

    Returns None when either ledger value is not a pair list, so the
    caller falls back to the generic raw rendering. The raw ledger
    values stay available in a sub-disclosure, never as the only
    representation.
    """
    chosen = _rep_conflict_pairs(c.get("chosen_value"))
    other = _rep_conflict_pairs(c.get("other_value"))
    if not chosen and not other:
        return None
    names: dict[int, str | None] = {}
    for e in (rec.get("fields") or {}).get("reputation_reward_named") or []:
        if isinstance(e, dict) and isinstance(e.get("faction_id"), int):
            names[e["faction_id"]] = e.get("faction_name")
    for fid, name in _faction_name_map(
            conn, [f for f, _ in chosen + other]).items():
        if name:
            names[fid] = name
    chosen_layer = c.get("chosen_layer") or "—"
    other_layer = c.get("other_layer") or "—"
    cmap = dict(chosen)
    omap = dict(other)
    order = [f for f, _ in chosen] + [f for f, _ in other if f not in cmap]
    items = ""
    for fid in order:
        name = names.get(fid)
        if name:
            label = (f'<a href="/factions/{fid}">{_qescape(str(name))}</a> '
                     f"(faction ID {fid})")
        else:
            label = f"faction {fid} (name not resolved)"
        if fid in cmap and fid in omap:
            text = (f"{label}: chosen {_qescape(str(cmap[fid]))} · "
                    f"also in {_qescape(str(other_layer))} "
                    f"{_qescape(str(omap[fid]))}")
        elif fid in cmap:
            text = (f"{label}: chosen {_qescape(str(cmap[fid]))} · "
                    f"not in the {_qescape(str(other_layer))} list")
        else:
            text = (f"{label}: also in {_qescape(str(other_layer))} "
                    f"{_qescape(str(omap[fid]))} · not in the chosen list")
        items += f"<li>{text}</li>"
    detail = f"<ul>{items}</ul>"
    chosen_pin = (f", build {_qescape(str(c['chosen_build']))}"
                  if c.get("chosen_build") else "")
    other_pin = (f", build {_qescape(str(c['other_build']))}"
                 if c.get("other_build") else "")
    detail += (
        f"<p>Chosen ({_qescape(str(chosen_layer))}{chosen_pin}) and "
        f"also-in ({_qescape(str(other_layer))}{other_pin}) are "
        "whole-list comparisons from the Oracle ledger, not "
        "per-faction alternatives: the chosen list is the single "
        "synthesised value shown in the Reputation reward row; the "
        "other list is the losing layer's whole list for this "
        "field.</p>"
    )
    raw = (
        f"also in {_qescape(str(other_layer))}: "
        f"{_qescape(_oracle_value_str(c.get('other_value')))}"
    )
    if c.get("other_build"):
        raw += f" · build {_qescape(str(c['other_build']))}"
    raw += (
        f"<br>chosen: {_qescape(str(chosen_layer))}: "
        f"{_qescape(_oracle_value_str(c.get('chosen_value')))}"
    )
    if c.get("chosen_build"):
        raw += f" · build {_qescape(str(c['chosen_build']))}"
    detail += f"<details><summary>Raw ledger values</summary>{raw}</details>"
    return detail


def _oracle_drawer_rows(rec: dict,
                        conn: sqlite3.Connection | None = None) -> str:
    """Conflicts-ledger + attribution rows for the provenance drawer.

    Empty outside oracle mode, so non-oracle pages are byte-identical.
    One line per conflicting field/other layer, never an option menu.
    Reputation conflicts render a pair-level diff with faction names
    (R3); other fields keep the raw ledger rendering.
    """
    if not rec.get("oracle"):
        return ""
    rows = ""
    conflicts = rec.get("oracle_conflicts") or []
    if conflicts:
        for c in conflicts:
            rep_detail = None
            if c.get("field") == "reputation_rewards":
                rep_detail = _rep_conflict_detail(c, rec, conn)
            if rep_detail is not None:
                rows += (f"<tr><th>{_qescape(c.get('field') or '—')}</th>"
                         f"<td>{rep_detail}</td></tr>")
                continue
            detail = (
                f"also in {_qescape(c.get('other_layer') or '—')}: "
                f"{_qescape(_oracle_value_str(c.get('other_value')))}"
            )
            if c.get("other_build"):
                detail += f" · build {_qescape(str(c['other_build']))}"
            detail += (
                f"<br>chosen: {_qescape(c.get('chosen_layer') or '—')}: "
                f"{_qescape(_oracle_value_str(c.get('chosen_value')))}"
            )
            rows += f"<tr><th>{_qescape(c.get('field') or '—')}</th><td>{detail}</td></tr>"
    else:
        rows += (
            "<tr><th>conflicts</th><td>No conflicts recorded for this "
            "record in the Oracle ledger.</td></tr>"
        )
    attribution = "<br>".join(_qescape(part) for part in _ORACLE_ATTRIBUTION)
    rows += f"<tr><th>attribution</th><td>{attribution}</td></tr>"
    return rows


def _quest_na_html(prov: dict) -> str:
    reason = prov.get("reason") or ""
    return f'<span class="missing">not available</span>' + (f" — {_qescape(reason)}" if reason else "")


def _zone_value_html(fields: dict, prov: dict) -> str:
    """Zone grid value: resolved name from the client layer, else raw ID + caveat."""
    zone_id = fields.get("zone_id")
    if zone_id is None:
        return _quest_na_html(prov.get("zone_id") or {})
    if zone_id == 0:
        return "Zone not recorded (ID 0)"
    zone_name = fields.get("zone_name")
    if zone_name:
        source = fields.get("zone_name_source") or ""
        table = "QuestSort" if "QuestSort" in source else "AreaTable"
        note = f"name from the client {table} (the world layer records only the ID)"
        return f"Zone: {_qescape(zone_name)} (ID {zone_id}) — {_qescape(note)}"
    zone_reason = (prov.get("zone_name") or {}).get("reason") or (
        "Zone names are not resolved in this release; the zone is shown as its raw ID."
    )
    return f"{zone_id} — {_qescape(zone_reason)}"


def _zone_phrase(fields: dict) -> str:
    """' in <name> (ID <id>)' for a resolved zone, else '' (never a raw ID alone)."""
    zone_name = fields.get("zone_name")
    if zone_name:
        return f" in {zone_name} (ID {fields.get('zone_id')})"
    return ""


def _pin_prov_row(pin_html: str) -> str:
    """Build pin-note as a row inside the (closed) provenance disclosure.

    RED-07-1: the pin note must not sit visible in the default reading
    path — it lives inside "Where this came from" like every other
    provenance detail.
    """
    return f'<tr><th>build pin</th><td>{pin_html}</td></tr>' if pin_html else ""


def _pin_details(pin_html: str) -> str:
    """Pin note wrapped in a closed disclosure (404 pages have no table)."""
    if not pin_html:
        return ""
    return f"<details><summary>Where this came from</summary>{pin_html}</details>"


def _named_item_link(entry: dict) -> str:
    """Item link by resolved name; bare IDs only with an explicit note."""
    label = entry.get("name") or f"Item {entry['id']} (name not resolved)"
    return f'<a href="/items/{entry["id"]}">{_qescape(label)}</a>'


def _quest_group_html(group: dict, prov: dict) -> str:
    if prov.get("status") == "not_available" and prov.get("reason_code") in (
        "world_row_missing", "giver_not_recorded", "finisher_not_recorded",
    ):
        return _quest_na_html(prov)
    parts: list[str] = []
    for item in group.get("npcs", []):
        label = _qescape(item.get("name") or f"NPC {item['id']}")
        parts.append(f'<a href="/npcs/{item["id"]}">{label}</a>')
    for item in group.get("objects", []):
        label = _qescape(item.get("name") or f"Object {item['id']}")
        parts.append(f'<a href="/objects/{item["id"]}">{label}</a>')
    for item in group.get("items", []):
        label = _qescape(item.get("name") or f"Item {item['id']}")
        parts.append(f'<a href="/items/{item["id"]}">{label}</a>')
    if not parts:
        return '<span class="muted">none recorded in the world layer</span>'
    return ", ".join(parts)


# Decoded quest-side labels (same map the quest record page renders).
_QUEST_SIDE_LABELS = {0: "Both factions", 1: "Alliance", 2: "Horde"}


def _quest_html(conn: sqlite3.Connection, ident: int, rec: dict, *, icons_enabled: bool = False, guide: dict | None = None, code: dict[str, str] | None = None) -> tuple[int, str]:
    banner = _banner_html(conn, code)
    world = rec.get("world") or {}
    pin_note = world.get("pin_note") or ""
    pin_html = f'<p class="pin-note">{_qescape(pin_note)}</p>' if pin_note else ""
    if rec["availability"] == "not_available":
        body = (
            '<div class="wrap-detail"><div class="crumb"><a href="/">Home</a></div>'
            f"<h1>Not available</h1><p>No quest record with ID {ident}.</p>{_pin_details(pin_html)}</div>"
        )
        return 404, _html_page(f"quest {ident} not available", body, drawer_html=banner, icons_enabled=icons_enabled)

    fields = rec["fields"]
    prov = rec["provenance"]
    title = fields.get("title")

    def row(label: str, field_name: str, value_html: str) -> str:
        # Layer provenance lives only in the disclosure below, not beside
        # every row label (QA-05 RED-2).
        return (
            f'<div class="frow"><span class="fl">{_qescape(label)}</span>'
            f'<span class="fv">{value_html}</span></div>'
        )

    def scalar(field_name: str, value: object) -> str:
        if value is None:
            return _quest_na_html(prov.get(field_name) or {})
        return _qescape(str(value))

    # Plain-language first line, built from names/numbers only.
    if rec["layers"].get("world") == "not_available" and not rec.get("oracle"):
        first_line = (
            "This quest ID is listed in the client export, but the QuestieDB world layer "
            "has no entry for it, so its details are not available here."
        )
    else:
        bits: list[str] = []
        if fields.get("level") is not None:
            bits.append(f"Level {fields['level']} quest")
        else:
            bits.append("Quest")
        # Resolved zone names may appear; never a raw zone ID alone in the
        # first line (QA-05 RED-2), so unresolved zones are omitted here and
        # explained in the zone row below.
        giver_names = [e["name"] for e in fields["givers"]["npcs"] + fields["givers"]["objects"] + fields["givers"]["items"] if e.get("name")]
        finisher_names = [e["name"] for e in fields["finishers"]["npcs"] + fields["finishers"]["objects"] + fields["finishers"]["items"] if e.get("name")]
        sentence = " ".join(bits) + _zone_phrase(fields)
        if giver_names:
            sentence += f" — given by {giver_names[0]}"
        if finisher_names:
            sentence += f"{', ' if giver_names else ' — '}finished by {finisher_names[0]}"
        first_line = sentence + "."

    zone_value = _zone_value_html(fields, prov)

    rows: list[str] = []
    rows.append(row("ID", "id", str(ident)))
    rows.append(row("Title", "title", scalar("title", title)))
    rows.append(row("Level", "level", scalar("level", fields.get("level"))))
    if "side" in fields:
        # RED-10-2: decode the side enum to a human label; an unmapped
        # value omits the row (raw stays in the API/drawer) rather than
        # printing a bare internal code.
        _side_labels = _QUEST_SIDE_LABELS
        if fields.get("side") in _side_labels:
            rows.append(row("Side", "side", _qescape(_side_labels[fields["side"]])))
    if "min_level" in fields:
        rows.append(row("Minimum level", "min_level", scalar("min_level", fields.get("min_level"))))
    # RED-10-2: races/classes/type are raw internal masks/enums with no
    # verified client label mapping in this layer — omitted from the
    # primary grid; raw values remain in the oracle API fields/drawer.
    rows.append(row("Zone", "zone_id", zone_value))
    obj_lines = fields.get("objectives_text_lines")
    if obj_lines:
        objective_html = "<br>".join(_qescape(line) for line in obj_lines)
    else:
        objective_html = scalar("objective_text", fields.get("objective_text"))
    rows.append(row("Objective", "objective_text", objective_html))
    description = fields.get("description")
    if description is not None and description != fields.get("objective_text"):
        rows.append(row("Completion text", "description", _qescape(str(description))))
    rows.append(row("Given by", "givers", _quest_group_html(fields["givers"], prov.get("givers") or {})))
    rows.append(row("Finished by", "finishers", _quest_group_html(fields["finishers"], prov.get("finishers") or {})))

    related = fields.get("related_quests") or []
    if (prov.get("related_quests") or {}).get("status") == "not_available":
        related_html = _quest_na_html(prov.get("related_quests") or {})
    elif not related:
        related_html = '<span class="muted">none recorded in the world layer</span>'
    else:
        # YELLOW-07-2: several relations can share one title (and a parent
        # can share this page's title); disambiguate those with the quest
        # ID so identical rows never read as accidental duplicates.
        title_counts = Counter(rel.get("title") for rel in related if rel.get("title"))
        items = []
        for rel in related:
            label = _QUEST_RELATION_LABELS.get(rel["relation_type"], "Related quest")
            name = _qescape(rel.get("title") or f"Quest {rel['id']}")
            if rel.get("title") and (title_counts[rel["title"]] > 1 or rel["title"] == title):
                name += f" (ID {rel['id']})"
            items.append(f'<li>{_qescape(label)}: <a href="/quests/{rel["id"]}">{name}</a></li>')
        related_html = f"<ul>{''.join(items)}</ul>"
    if "related_quests" in fields:
        rows.append(row("Related quests", "related_quests", related_html))

    linked = fields.get("linked_items") or []
    if (prov.get("linked_items") or {}).get("status") == "not_available":
        linked_html = _quest_na_html(prov.get("linked_items") or {})
    elif not linked:
        linked_html = '<span class="muted">none recorded in the world layer</span>'
    else:
        items = "".join(
            '<li><a href="/items/%d">%s</a></li>'
            % (e["id"], _qescape(e.get("name") or f"Item {e['id']}"))
            for e in linked
        )
        caveat = (
            "QuestieDB links items to quests as rewards, related items, or starting items; "
            "the import does not distinguish them."
        )
        linked_html = f"<ul>{items}</ul><p class=\"muted\">{_qescape(caveat)}</p>"
    # RED-07-3: on v2 the typed Rewards/Related/Start rows already list
    # these items distinguished, so the untyped Linked-items union (and
    # its now-false "does not distinguish" caveat) is not re-shown beside
    # them. The API field stays for v1 compat. Oracle records carry
    # linked_items only when the synthesis includes that field.
    if "linked_items" in fields and (prov.get("rewards") or {}).get("status") != "available":
        rows.append(row("Linked items", "linked_items", linked_html))

    def typed_items_html(entries, field_name, caveat=None):
        p = prov.get(field_name) or {}
        if p.get("status") == "not_available":
            return _quest_na_html(p)
        if not entries:
            none_text = (
                "none recorded in the Oracle synthesis"
                if rec.get("oracle") else "none recorded in the world layer"
            )
            return f'<span class="muted">{none_text}</span>'
        items = ""
        for e in entries:
            suffix = " (choice)" if e.get("kind") == "choice" else ""
            items += (
                '<li><a href="/items/%d">%s</a>%s</li>'
                % (e["id"], _qescape(e.get("name") or f"Item {e['id']} (name not resolved)"), suffix)
            )
        html = f"<ul>{items}</ul>"
        if caveat:
            html += f'<p class="muted">{_qescape(caveat)}</p>'
        return html

    rewards_prov = prov.get("rewards") or {}
    if rewards_prov.get("status") == "not_available":
        rewards_html = _quest_na_html(rewards_prov)
    else:
        rewards_html = typed_items_html(
            fields.get("rewards") or [], "rewards",
            caveat=rewards_prov.get("caveat"))
    rows.append(row("Rewards", "rewards", rewards_html))
    if "typed_objectives" in fields:
        tobj = fields.get("typed_objectives") or []
        if (prov.get("typed_objectives") or {}).get("status") == "not_available":
            tobj_html = _quest_na_html(prov.get("typed_objectives") or {})
        elif not tobj:
            tobj_html = '<span class="muted">none recorded in the Oracle synthesis</span>'
        else:
            parts = []
            _kind_paths = {"item": "items", "object": "objects", "npc": "npcs"}
            for e in tobj:
                if not isinstance(e, dict):
                    continue
                # RED-10-1: render the resolved name (linked), never a
                # bare "{kind} {target}" id pair.
                count_suffix = f" ×{e['count']}" if e.get("count") is not None else ""
                if e.get("name"):
                    _path = _kind_paths.get(e.get("kind"))
                    _label = _qescape(str(e["name"]))
                    if _path and isinstance(e.get("target"), int):
                        parts.append(
                            f'<li><a href="/{_path}/{e["target"]}">{_label}</a>'
                            f"{_qescape(count_suffix)}</li>")
                    else:
                        parts.append(f"<li>{_label}{_qescape(count_suffix)}</li>")
                else:
                    text = f"{e.get('kind')} {e.get('target')} (name not resolved)"
                    if e.get("count") is not None:
                        text += f" ×{e['count']}"
                    parts.append(f"<li>{_qescape(text)}</li>")
            tobj_html = f"<ul>{''.join(parts)}</ul>"
        rows.append(row("Objectives (typed)", "typed_objectives", tobj_html))
    if "prereq" in fields:
        prereq = fields.get("prereq") or []
        if (prov.get("prereq") or {}).get("status") == "not_available":
            prereq_html = _quest_na_html(prov.get("prereq") or {})
        elif not prereq:
            prereq_html = '<span class="muted">none recorded in the Oracle synthesis</span>'
        else:
            parts = []
            for e in prereq:
                if not isinstance(e, dict) or not isinstance(e.get("quest"), int):
                    continue
                # RED-10-1: resolved quest title linked; mode/breadcrumb
                # render as readable words, never raw tokens.
                suffix = ""
                if e.get("mode") == "all":
                    suffix += " (required)"
                elif e.get("mode") == "any":
                    suffix += " (any one of these)"
                if e.get("breadcrumb"):
                    suffix += " (in quest chain)"
                _label = _qescape(e.get("title") or f"Quest {e['quest']} (name not resolved)")
                parts.append(
                    f'<li><a href="/quests/{e["quest"]}">{_label}</a>'
                    f"{_qescape(suffix)}</li>"
                )
            prereq_html = f"<ul>{''.join(parts)}</ul>"
        rows.append(row("Prerequisites", "prereq", prereq_html))
    if "money" in fields:
        rows.append(row("Money reward", "money", scalar("money", fields.get("money"))))
    if "xp" in fields:
        rows.append(row("XP", "xp", scalar("xp", fields.get("xp"))))
    if "related_quest_items" in fields:
        rows.append(row(
            "Related quest items", "related_quest_items",
            typed_items_html(fields.get("related_quest_items") or [],
                             "related_quest_items")))
    if "start_items" in fields:
        rows.append(row(
            "Start items", "start_items",
            typed_items_html(fields.get("start_items") or [], "start_items")))
    # R3: exactly ONE reputation row per quest, from this single append
    # site, whichever record shape is present (oracle
    # reputation_rewards/reputation_reward_named, world-v2
    # reputation_reward/reputation_reward_named, or honest nulls).
    # Named pairs render as a list with faction names linked to
    # /factions/{id}; unresolved names stay plain, never bare IDs
    # presented as names.
    rep_named = fields.get("reputation_reward_named")
    if "reputation_rewards" in fields:
        rep_key, rep_prov = "reputation_rewards", prov.get("reputation_rewards") or {}
    elif "reputation_reward" in fields:
        rep_key, rep_prov = "reputation_reward", prov.get("reputation_reward") or {}
    elif rep_named:
        rep_key, rep_prov = "reputation_reward_named", prov.get("reputation_reward_named") or {}
    else:
        rep_key, rep_prov = None, {}
    if rep_key is not None:
        if rep_prov.get("status") == "not_available":
            rep_html = _quest_na_html(rep_prov)
        else:
            rep_pairs: list[tuple[object, object, object]] = []
            for pair in rep_named or []:
                if isinstance(pair, dict):
                    rep_pairs.append((pair.get("faction_id"),
                                      pair.get("amount"),
                                      pair.get("faction_name")))
                elif isinstance(pair, (list, tuple)) and len(pair) == 2:
                    rep_pairs.append((pair[0], pair[1], None))
            if not rep_pairs:
                raw_reps = fields.get("reputation_rewards") \
                    if "reputation_rewards" in fields \
                    else fields.get("reputation_reward")
                for e in raw_reps or []:
                    if isinstance(e, dict) and isinstance(
                            e.get("faction", e.get("faction_id")), int):
                        rep_pairs.append((
                            e.get("faction", e.get("faction_id")),
                            e.get("amount"), None))
                    elif isinstance(e, (list, tuple)) and len(e) == 2:
                        rep_pairs.append((e[0], e[1], None))
            if rep_pairs:
                rep_items = ""
                for fid, amount, fname in rep_pairs:
                    amt = _qescape(str(amount))
                    if fname and isinstance(fid, int) \
                            and not isinstance(fid, bool):
                        rep_items += (
                            f'<li><a href="/factions/{fid}">'
                            f"{_qescape(str(fname))}</a> "
                            f"(faction ID {fid}): {amt}</li>")
                    else:
                        rep_items += (
                            f"<li>faction {_qescape(str(fid))} "
                            f"(name not resolved): {amt}</li>")
                rep_html = f"<ul>{rep_items}</ul>"
            elif "reputation_rewards" in fields:
                rep_html = ('<span class="muted">none recorded in the '
                            "Oracle synthesis</span>")
            else:
                rep_html = ('<span class="muted">none recorded in the '
                            "world layer</span>")
        rows.append(row("Reputation reward", rep_key, rep_html))
    source_item = fields.get("source_item")
    source_item_id = fields.get("source_item_id")
    if source_item is not None:
        rows.append(row("Source item", "source_item_id", _named_item_link(source_item)))
    elif source_item_id is not None:
        rows.append(row(
            "Source item", "source_item_id",
            _named_item_link({"id": source_item_id, "name": None})))
    required_named = fields.get("required_source_items_named")
    required_items = fields.get("required_source_items")
    if required_named:
        req_html = "".join(f"<li>{_named_item_link(e)}</li>" for e in required_named)
        rows.append(row("Required source items", "required_source_items",
                        f"<ul>{req_html}</ul>"))
    elif required_items:
        req_html = "".join(
            f'<li>{_named_item_link({"id": iid, "name": None})}</li>'
            for iid in required_items
        )
        rows.append(row("Required source items", "required_source_items",
                        f"<ul>{req_html}</ul>"))
    if fields.get("in_client_questv2"):
        client_html = "Listed in this client export's QuestV2 table."
    else:
        # RED-10-4: only claim a build pin gap when the two pins differ;
        # equal/missing pins are stated plainly, never "X vs X".
        _gap = ""
        _tw = world.get("target_build")
        _cv = (rec.get("build") or {}).get("version")
        if _tw and _cv and _tw != _cv:
            _gap = f" (build pin gap: {_tw} vs {_cv})"
        gap_reason = (
            "This quest is in the QuestieDB import but not in this client export's "
            f"QuestV2 table{_gap}."
        )
        client_html = "Not listed in this client export's QuestV2 table. " + _qescape(gap_reason)
    rows.append(row("In this client export", "in_client_questv2", client_html))

    prov_rows = ""
    for fname, p in prov.items():
        detail = (
            f"{_qescape(p.get('source') or '—')} · layer {_qescape(p.get('layer') or '—')} · "
            f"build {_qescape(p.get('build') or '—')} · status {_qescape(p.get('status') or '—')}"
        )
        if p.get("locale"):
            detail = detail.replace(
                " · status ",
                f" · locale {_qescape(str(p['locale']))} · status ", 1)
        if p.get("status") == "not_available" and p.get("reason"):
            detail += f" · {_qescape(p['reason'])}"
        if p.get("caveat"):
            detail += f" · {_qescape(p['caveat'])}"
        prov_rows += f"<tr><th>{_qescape(fname)}</th><td>{detail}</td></tr>"

    prov_rows += _oracle_drawer_rows(rec, conn)

    guide_html = ""
    guide_prov_rows = ""
    if guide is not None:
        guide_html = quest_guide.render_guide_html(guide)
        for fname, gp in (guide.get("provenance") or {}).items():
            detail = (
                f"{_qescape(gp.get('source') or '—')} · layer {_qescape(gp.get('layer') or '—')} · "
                f"build {_qescape(gp.get('target_build') or '—')}"
            )
            if gp.get("caveat"):
                detail += f" · {_qescape(gp['caveat'])}"
            for alt in gp.get("alternatives") or []:
                detail += (
                    f"<br>Other layer (not shown above): {_qescape(alt.get('layer') or '—')} · "
                    f"{_qescape(alt.get('source') or '')} · {_qescape(alt.get('value'))}"
                )
            guide_prov_rows += f"<tr><th>guide.{_qescape(fname)}</th><td>{detail}</td></tr>"

    h1_name = _qescape(title) if title else "not available"
    # No quest list page exists, so the parent kind is plain text (QA-05).
    crumb = (
        '<div class="crumb">Quests<span class="sep" aria-hidden="true">›</span>'
        f"{h1_name}</div>"
    )
    body = f"""
<div class="wrap-detail">
{crumb}
<h1>{h1_name}</h1>
<p class="firstline">{_qescape(first_line)}</p>
{_detail_badge(rec['availability'])}
<section><h2>Details</h2><div class="grid record-grid">{''.join(rows)}</div></section>
{guide_html}
<details><summary>Where this came from</summary><table>{prov_rows}{guide_prov_rows}{_pin_prov_row(pin_html)}</table></details>
<p><a class="t" href="/api/v1/quests/{ident}">JSON</a></p>
</div>
"""
    page_title = str(title) if title else f"quest {ident}"
    return 200, _html_page(page_title, body, drawer_html=banner, icons_enabled=icons_enabled)


def _npc_object_html(conn: sqlite3.Connection, ident: int, rec: dict, kind: str, *, icons_enabled: bool = False, code: dict[str, str] | None = None, map_html: str = "", models_dir: str = "") -> tuple[int, str]:
    """NPC/object detail page (brief §4.2/§4.3, G6-G9), mirroring _quest_html."""
    is_npc = kind == "npc"
    kind_label = "NPC" if is_npc else "Object"
    banner = _banner_html(conn, code)
    world = rec.get("world") or {}
    pin_note = world.get("pin_note") or ""
    pin_html = f'<p class="pin-note">{_qescape(pin_note)}</p>' if pin_note else ""
    if rec["availability"] == "not_available":
        body = (
            '<div class="wrap-detail"><div class="crumb"><a href="/">Home</a></div>'
            f"<h1>Not available</h1><p>No {kind} record with ID {ident}.</p>{_pin_details(pin_html)}"
            f"{_model_section_html(conn, kind, ident, models_dir)}</div>"
        )
        return 404, _html_page(f"{kind} {ident} not available", body, drawer_html=banner, icons_enabled=icons_enabled)

    fields = rec["fields"]
    prov = rec["provenance"]

    def row(label: str, field_name: str, value_html: str) -> str:
        # Layer provenance lives only in the disclosure below, not beside
        # every row label (QA-05 RED-2).
        return (
            f'<div class="frow"><span class="fl">{_qescape(label)}</span>'
            f'<span class="fv">{value_html}</span></div>'
        )

    def scalar(field_name: str, value: object) -> str:
        if value is None:
            return _quest_na_html(prov.get(field_name) or {})
        return _qescape(str(value))

    def name_value(value: object) -> str:
        if value is None:
            return _quest_na_html(prov.get("name") or {})
        if value == "":
            return '<span class="empty">empty — present, no text</span>'
        return _qescape(str(value))

    name = fields.get("name")
    display_name = _qescape(name) if name else ("empty — present, no text" if name == "" else "not available")

    # Plain-language first line, built from names/numbers only.
    if rec["layers"].get("world") == "not_available" and not rec.get("oracle"):
        first_line = (
            f"This {kind_label.lower()} ID is listed in the client export, but the QuestieDB world layer "
            "has no entry for it, so its details are not available here."
        )
    else:
        subject = name if name else f"This {kind_label.lower()}"
        # Resolved zone names may appear; never a raw zone ID alone here
        # (QA-05 RED-2) — unresolved zones are explained in the grid below.
        zone_phrase = _zone_phrase(fields)
        if is_npc:
            if fields.get("level") is not None:
                first_line = f"{subject} is a level {fields['level']} NPC{zone_phrase}."
            else:
                first_line = f"{subject} is an NPC{zone_phrase}."
        else:
            first_line = f"{subject} is an object{zone_phrase}."

    zone_value = _zone_value_html(fields, prov)

    spawns = fields.get("spawns")
    if spawns is None:
        spawns_value = _quest_na_html(prov.get("spawns") or {})
    else:
        zones = spawns.get("zones") or []
        zone_names = spawns.get("zone_names") or {}

        def zone_label(z: int) -> str:
            zname = zone_names.get(str(z))
            return f"{zname} (ID {z})" if zname else f"zone {z} (name not resolved)"

        if len(zones) == 1:
            spawns_value = f"{spawns['point_count']} spawn points in {zone_label(zones[0])}"
        elif zones:
            spawns_value = f"{spawns['point_count']} spawn points in {', '.join(zone_label(z) for z in zones)}"
        else:
            spawns_value = f"{spawns['point_count']} spawn points"

    rows: list[str] = []
    rows.append(row("ID", "id", str(ident)))
    rows.append(row("Name", "name", name_value(name)))
    client_name = fields.get("client_name")
    if client_name is None:
        client_value = _quest_na_html(prov.get("client_name") or {})
    elif client_name == "":
        client_value = '<span class="empty">empty — present, no text</span>'
    else:
        client_value = _qescape(str(client_name))
    rows.append(row("Client export name", "client_name", client_value))
    if fields.get("name_conflict"):
        conflict_reason = (
            "The world and client layers give different names; both are shown and "
            "neither is silently preferred."
        )
        conflict_value = _qescape(conflict_reason)
    else:
        conflict_value = '<span class="muted">no name conflict recorded</span>'
    rows.append(row("Name conflict", "name_conflict", conflict_value))
    if is_npc:
        rows.append(row("Level", "level", scalar("level", fields.get("level"))))
    if "subname" in fields:
        rows.append(row("Subname", "subname", scalar("subname", fields.get("subname"))))
    # RED-10-2: object "type" is a raw internal code with no verified
    # label mapping here — omitted from the primary grid (raw value
    # remains in the oracle API fields/drawer).
    rows.append(row("Zone", "zone_id", zone_value))
    rows.append(row("Spawns", "spawns", spawns_value))

    # Rare annotation (RARE-LAYER-BRIEF §6 Slice 3): positive-only.
    # ``listed`` gets the name-area chip + a details row carrying the
    # source/commit/build; ``unknown`` (layer absent or drift) gets an
    # honest unavailable row and never a chip; ``not_listed`` gets
    # nothing in the reading path — its only copy is the drawer
    # caveat (§8.9: absence from the curated 414 is not "not rare").
    rare_status = fields.get("rare_status") if is_npc else None
    rare_commit = str(fields.get("rare_commit") or "")
    rare_short = rare_commit[:8]
    rare_build = str(fields.get("rare_build") or "")
    rare_src = str(fields.get("rare_src") or "community:foreverdb")
    rare_chip_html = ""
    if rare_status == "listed":
        _aria = (
            f"Rare: listed in the ForeverDB rarenpc annotation, "
            f"commit {rare_commit or 'not recorded'}, build {rare_build or 'not recorded'}; "
            "annotation, not client data"
        )
        rare_chip_html = (
            f'<p class="annot-line"><span class="badge info annot-chip" '
            f'aria-label="{_qescape(_aria)}">Rare</span> '
            f'<span class="muted">ForeverDB rarenpc, commit '
            f'{_qescape(rare_short or "not recorded")} (annotation, not client data)</span></p>'
        )
        rows.append(row(
            "Rare status", "rare_status",
            f"listed — ForeverDB rarenpc ({_qescape(rare_short or 'commit not recorded')}), "
            f"annotation, not client data · source {_qescape(rare_src)} · "
            f"build {_qescape(rare_build or 'not recorded')}"))
    elif rare_status == "unknown":
        _drift = (prov.get("rare_status") or {}).get("reason_code") == "rare_build_drift"
        _txt = ("rare status unavailable (source build/commit mismatch)"
                if _drift else
                "rare status unavailable — annotation layer not built for this build")
        rows.append(row("Rare status", "rare_status",
                        f'<span class="muted">{_qescape(_txt)}</span>'))

    def quest_list(field_name: str, entries: list, role_labels: dict | None = None) -> str:
        if (prov.get(field_name) or {}).get("status") == "not_available":
            return _quest_na_html(prov.get(field_name) or {})
        if not entries:
            none_text = (
                "none recorded in the Oracle synthesis"
                if rec.get("oracle") else "none recorded in the world layer"
            )
            return f'<span class="muted">{none_text}</span>'
        items = []
        for e in entries:
            label = _qescape(e.get("title") or f"Quest {e['id']}")
            suffix = ""
            if role_labels is not None:
                suffix = f" ({_qescape(role_labels.get(e.get('role'), e.get('role') or 'linked'))})"
            items.append(f'<li><a href="/quests/{e["id"]}">{label}</a>{suffix}</li>')
        return f"<ul>{''.join(items)}</ul>"

    if is_npc:
        rows.append(row("Gives quests", "gives_quests", quest_list("gives_quests", fields.get("gives_quests") or [])))
        rows.append(row("Finishes quests", "finishes_quests", quest_list("finishes_quests", fields.get("finishes_quests") or [])))
    else:
        role_labels = {
            "starts": "starts",
            "ends": "ends",
            "starts_and_ends": "starts and ends",
            "unclassified": "linked",
        }
        rows.append(row("Linked quests", "linked_quests",
                        quest_list("linked_quests", fields.get("linked_quests") or [], role_labels)))

    prov_rows = ""
    for fname, p in prov.items():
        detail = (
            f"{_qescape(p.get('source') or '—')} · layer {_qescape(p.get('layer') or '—')} · "
            f"build {_qescape(p.get('build') or '—')} · status {_qescape(p.get('status') or '—')}"
        )
        if p.get("status") == "not_available" and p.get("reason"):
            detail += f" · {_qescape(p['reason'])}"
        if p.get("caveat"):
            detail += f" · {_qescape(p['caveat'])}"
        prov_rows += f"<tr><th>{_qescape(fname)}</th><td>{detail}</td></tr>"

    prov_rows += _oracle_drawer_rows(rec, conn)

    # No NPC/object list page exists, so the parent kind is plain text (QA-05).
    parent_label = "NPCs" if is_npc else "Objects"
    crumb = (
        f'<div class="crumb">{parent_label}<span class="sep" aria-hidden="true">›</span>'
        f"{display_name}</div>"
    )
    body = f"""
<div class="wrap-detail">
{crumb}
<h1>{display_name}</h1>
<p class="firstline">{_qescape(first_line)}</p>
{rare_chip_html}
{_detail_badge(rec['availability'])}
<section><h2>Details</h2><div class="grid record-grid">{''.join(rows)}</div></section>
{map_html}
{_model_section_html(conn, kind, ident, models_dir)}
<details><summary>Where this came from</summary><table>{prov_rows}{_pin_prov_row(pin_html)}</table></details>
<p><a class="t" href="/api/v1/{'npcs' if is_npc else 'objects'}/{ident}">JSON</a></p>
</div>
"""
    page_title = str(name) if name else f"{kind} {ident}"
    return 200, _html_page(page_title, body, drawer_html=banner, icons_enabled=icons_enabled)


def _dungeons_index_html(conn: sqlite3.Connection, *, icons_enabled: bool = False) -> str:
    """Index of every dungeon page (RED-12-1): client Map rows in dungeon
    scope, plus encounter-only MapIDs with no Map row (name not recorded)."""
    banner = _banner_html(conn)
    entries = schema.dungeon_index(conn)
    items = []
    for e in entries:
        if e["name"]:
            label = _qescape(e["name"])
            sub = _qescape(e["instance_type"] or "type not recorded")
        else:
            label = f"Map {e['id']} — no Map row"
            sub = "name not recorded"
        items.append(
            f'<li><a href="/dungeons/{e["id"]}">{label}</a> '
            f'<span class="muted">({sub} · {e["encounter_count"]} encounter'
            f'{"s" if e["encounter_count"] != 1 else ""} · MapID {e["id"]})</span></li>'
        )
    listing = f"<ul>{''.join(items)}</ul>" if items else "<p>No dungeon pages are recorded in this export.</p>"
    body = f"""
<div class="wrap-detail">
<div class="crumb"><a href="/">Home</a><span class="sep">›</span>Dungeons</div>
<h1>Dungeons</h1>
<p class="firstline">Every dungeon and raid page in this export, from the client Map and DungeonEncounter tables. Maps with no Map row are listed by MapID only — their names are not recorded and are not guessed.</p>
{listing}
</div>
"""
    return _html_page("Dungeons", body, drawer_html=banner, icons_enabled=icons_enabled)


def _dungeon_html(conn: sqlite3.Connection, ident: int, rec: dict, *, icons_enabled: bool = False) -> tuple[int, str]:
    """Dungeon/instance detail page (Wave 2 §5 #3).

    Boss→NPC links are exact-name derived matches only, labelled
    ``derived_name_match`` — never presented as identity. The missing-Map
    (3002) state lists encounters with no guessed name; map 0 renders a
    plain not-an-instance state; the test map (13) is excluded (404).
    """
    banner = _banner_html(conn)
    world = rec.get("world") or {}
    pin_note = world.get("pin_note") or ""
    pin_html = f'<p class="pin-note">{_qescape(pin_note)}</p>' if pin_note else ""
    gaps = rec.get("gaps") or []
    if rec["availability"] == "not_available":
        if "test_dungeon_excluded" in gaps:
            detail = (
                f"<p>Map {ident} is an excluded test map "
                "(Test Dungeon) — it is not rendered as a dungeon page.</p>"
                f"<p class=\"muted\">{_qescape(schema.TEST_DUNGEON_EXCLUDED_REASON)}</p>"
            )
        else:
            detail = f"<p>No dungeon record with MapID {ident}.</p>"
        body = (
            '<div class="wrap-detail"><div class="crumb"><a href="/">Home</a>'
            '<span class="sep">›</span><a href="/dungeons">Dungeons</a></div>'
            f"<h1>Not available</h1>{detail}{_pin_details(pin_html)}</div>"
        )
        return 404, _html_page(f"dungeon {ident} not available", body, drawer_html=banner, icons_enabled=icons_enabled)

    fields = rec["fields"]
    prov = rec["provenance"]
    name = fields.get("name")
    encounters = fields.get("encounters") or []
    not_an_instance = "not_an_instance" in gaps
    map_missing = "map_row_missing" in gaps

    def row(label: str, value_html: str) -> str:
        return (
            f'<div class="frow"><span class="fl">{_qescape(label)}</span>'
            f'<span class="fv">{value_html}</span></div>'
        )

    def scalar(field_name: str, value: object) -> str:
        if value is None:
            return _quest_na_html(prov.get(field_name) or {})
        return _qescape(str(value))

    if map_missing:
        display_name = f"Map {ident} — no Map row"
        first_line = (
            f"MapID {ident} has encounters in the client DungeonEncounter table, "
            "but no client Map row: the map name is not recorded and is not guessed."
        )
    elif not_an_instance:
        display_name = _qescape(name) if name else f"Map {ident}"
        first_line = f"{name or 'This map'} (MapID {ident}) is not an instance."
    else:
        type_word = fields.get("instance_type") or "instance"
        display_name = _qescape(name) if name else f"Map {ident}"
        first_line = (
            f"{name or 'This instance'} is a {type_word} with "
            f"{len(encounters)} encounter{'s' if len(encounters) != 1 else ''}."
        )
        if any(e.get("boss_npc") for e in encounters):
            first_line += (
                " Boss links are derived_name_match: an exact name match "
                "against a world NPC name, not an identity claim."
            )

    if not_an_instance:
        encounters_html = (
            '<span class="missing">not available</span> — '
            + _qescape(schema.NOT_AN_INSTANCE_REASON)
        )
    elif not encounters:
        encounters_html = '<span class="missing">not available</span>'
    else:
        items = []
        for enc in encounters:
            enc_name = _qescape(enc["name"]) if enc.get("name") else _qescape(str(enc["id"]))
            boss = enc.get("boss_npc")
            if boss:
                items.append(
                    f'<li>{enc_name}: <a href="/npcs/{boss["id"]}">'
                    f'{_qescape(boss["name"] or str(boss["id"]))}</a> '
                    '<span class="muted">(derived_name_match: exact-name match, '
                    "not an identity claim)</span></li>"
                )
            else:
                items.append(
                    f"<li>{enc_name} "
                    '<span class="muted">: no exact-name world NPC match</span></li>'
                )
        encounters_html = f"<ul>{''.join(items)}</ul>"

    if fields.get("zone_id") is None:
        zone_html = _quest_na_html(prov.get("zone_id") or {})
    elif fields.get("zone_name"):
        zone_html = (
            f"{_qescape(fields['zone_name'])} (ID {fields['zone_id']})"
            " — name from the client AreaTable via the Map row's AreaTableID"
        )
    else:
        zone_html = _quest_na_html(prov.get("zone_name") or {})

    if fields.get("instance_type") is None:
        type_html = _quest_na_html(prov.get("instance_type") or {})
    else:
        type_html = _qescape(str(fields["instance_type"]))

    # Level range / group size from client GroupFinderActivity rows (RED-12-2).
    # Distinct recorded values only; several activity rows may disagree, in
    # which case every recorded value is shown rather than one picked.
    def _distinct(key: str) -> list:
        vals: list = []
        for a in fields.get("group_finder_activities") or []:
            v = a.get(key)
            if v is not None and v not in vals:
                vals.append(v)
        return vals

    activity_ranges = []
    for a in fields.get("group_finder_activities") or []:
        lo_a, hi_a = a.get("min_level"), a.get("max_level_suggestion")
        if lo_a is not None or hi_a is not None:
            label = f"{lo_a}–{hi_a}" if lo_a != hi_a else f"{lo_a}"
            if label not in activity_ranges:
                activity_ranges.append(label)
    if activity_ranges:
        level_html = _qescape(" · ".join(activity_ranges))
    else:
        level_html = _quest_na_html(prov.get("min_level") or {})

    player_vals = _distinct("max_players")
    if player_vals:
        group_html = _qescape(" · ".join(f"{v} player{'s' if v != 1 else ''}" for v in player_vals))
    else:
        group_html = _quest_na_html(prov.get("max_players") or {})

    rows: list[str] = []
    rows.append(row("MapID", str(ident)))
    rows.append(row("Name", scalar("name", name)))
    rows.append(row("Instance type", type_html))
    rows.append(row("Level range", level_html))
    rows.append(row("Group size", group_html))
    rows.append(row("Zone", zone_html))
    rows.append(row("Encounters", encounters_html))
    rows.append(row(
        "Loot",
        '<span class="missing">not available</span> — no loot source is read '
        "for dungeon pages; no loot is synthesised or guessed.",
    ))

    prov_rows = ""
    for fname, p in prov.items():
        detail = (
            f"{_qescape(p.get('source') or '—')} · layer {_qescape(p.get('layer') or '—')} · "
            f"build {_qescape(p.get('build') or '—')} · status {_qescape(p.get('status') or '—')}"
        )
        if p.get("status") == "not_available" and p.get("reason"):
            detail += f" · {_qescape(p['reason'])}"
        prov_rows += f"<tr><th>{_qescape(fname)}</th><td>{detail}</td></tr>"
    if any(e.get("boss_npc") for e in encounters):
        prov_rows += (
            f"<tr><th>encounters</th><td>{_qescape(schema.DERIVED_NAME_MATCH_REASON)}</td></tr>"
        )

    body = f"""
<div class="wrap-detail">
<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span><a href="/dungeons">Dungeons</a><span class="sep" aria-hidden="true">›</span>{display_name}</div>
<h1>{display_name}</h1>
<p class="firstline">{_qescape(first_line)}</p>
{_badge(rec['availability'])}
<section><h2>Details</h2><div class="grid record-grid">{''.join(rows)}</div></section>
<details><summary>Where this came from</summary><table>{prov_rows}{_pin_prov_row(pin_html)}</table></details>
<p><a class="t" href="/api/v1/dungeons/{ident}">JSON</a></p>
</div>
"""
    page_title = str(name) if name else f"dungeon map {ident}"
    return 200, _html_page(page_title, body, drawer_html=banner, icons_enabled=icons_enabled)


def _item_sets_index_html(conn: sqlite3.Connection) -> tuple[int, str]:
    """``/item-sets`` index: every set with its member count."""
    banner = _banner_html(conn)
    sets: list[tuple[int, str | None, int]] = []
    if _has_table(conn, "ItemSet"):
        try:
            cols = [r[1] for r in conn.execute("PRAGMA table_info(ItemSet)")]
            slot_cols = sorted(
                (c for c in cols if c.startswith("ItemID_") and c[7:].isdigit()),
                key=lambda c: int(c[7:]),
            )
            name_expr = "Name_lang" if "Name_lang" in cols else "NULL"
            for row in conn.execute(f"SELECT ID, {name_expr} AS name, {', '.join(slot_cols) if slot_cols else '0 AS _none'} FROM ItemSet ORDER BY ID"):
                count = sum(1 for c in slot_cols if row[c])
                sets.append((int(row["ID"]), row["name"], count))
        except sqlite3.Error:
            sets = []
    if sets:
        items = "".join(
            f'<li><a href="/item-sets/{sid}">{_qescape(name) if name else f"Item set {sid} (name not available)"}</a> '
            f'<span class="muted">({count} member item{"s" if count != 1 else ""})</span></li>'
            for sid, name, count in sets
        )
        listing = f"<ul>{items}</ul>"
    else:
        listing = ('<span class="missing">not available</span> — '
                   "No item sets are recorded in the client ItemSet table in this export.")
    body = f"""
<div class="wrap-detail">
<div class="crumb">Item sets</div>
<h1>Item sets</h1>
<p class="firstline">{len(sets)} item set{"s" if len(sets) != 1 else ""} in this export. Names and member counts come from the client ItemSet table (ItemID_* slots); open a set for its members, per-threshold bonuses, and provenance.</p>
{listing}
<details><summary>Where this came from</summary><table><tr><th>name</th><td>client:ItemSet.Name_lang</td></tr><tr><th>member count</th><td>derived: client:ItemSet.ItemID_* slots</td></tr></table></details>
</div>
"""
    return 200, _html_page("Item sets", body, drawer_html=banner)


def _item_set_html(conn: sqlite3.Connection, ident: int, rec: dict, *, icons_enabled: bool = False) -> tuple[int, str]:
    """Item-set detail page, mirroring _quest_html.

    Members with no name in either name layer are linked by ID with the
    explicit not-available state — never a guessed or blank-looking name.
    Set bonuses come from ItemSetSpell rows (threshold + bonus spell);
    only the spell name is shown — no bonus description text exists in
    the export, so none is synthesised.
    """
    banner = _banner_html(conn)
    world = rec.get("world") or {}
    pin_note = world.get("pin_note") or ""
    pin_html = f'<p class="pin-note">{_qescape(pin_note)}</p>' if pin_note else ""
    pin_footer = f'<div class="record-provenance">{pin_html}</div>' if pin_html else ""
    if rec["availability"] == "not_available":
        body = (
            '<div class="wrap-detail"><div class="crumb"><a href="/">Home</a></div>'
            f"<h1>Not available</h1><p>No item-set record with ID {ident}.</p>{pin_html}</div>"
        )
        return 404, _html_page(f"item set {ident} not available", body, drawer_html=banner, icons_enabled=icons_enabled)

    fields = rec["fields"]
    prov = rec["provenance"]
    name = fields.get("name")
    members = fields.get("members") or []
    bonuses = fields.get("bonuses") or []
    unnamed = [mb for mb in members if mb.get("name") is None]

    def row(label: str, value_html: str) -> str:
        return (
            f'<div class="frow"><span class="fl">{_qescape(label)}</span>'
            f'<span class="fv">{value_html}</span></div>'
        )

    def scalar(field_name: str, value: object) -> str:
        if value is None:
            return _quest_na_html(prov.get(field_name) or {})
        return _qescape(str(value))

    display_name = _qescape(name) if name else "not available"
    if members:
        first_line = f"{name or 'This set'} is an item set with {len(members)} member items."
    else:
        first_line = f"{name or 'This set'} is an item set with no member items listed."
    if unnamed:
        first_line += " Some member names are not available in this export."

    if not members:
        members_html = (
            '<span class="missing">not available</span> — '
            + _qescape(schema.MEMBERS_NOT_RECORDED_REASON)
        )
    else:
        items = []
        for mb in members:
            if mb.get("name"):
                label = _qescape(mb["name"])
            else:
                label = _qescape(str(mb["id"]))
            items.append(f'<li><a href="/items/{mb["id"]}">{label}</a></li>')
        members_html = f"<ul>{''.join(items)}</ul>"
        if unnamed:
            members_html += (
                '<p class="muted">Items without a name are shown by ID — '
                "member names not available in this export.</p>"
            )

    if bonuses:
        b_items = []
        for bonus in bonuses:
            spell_bits = []
            for sp in bonus.get("spells") or []:
                if sp.get("name"):
                    spell_bits.append(
                        f'<a href="/spells/{sp["id"]}">{_qescape(sp["name"])}</a>'
                    )
                else:
                    spell_bits.append(
                        f'<span class="missing">not available</span> '
                        f'(spell {_qescape(sp.get("id"))} — '
                        "name not available in this export)"
                    )
            b_items.append(
                f"<li>({bonus.get('threshold')}) Set: {', '.join(spell_bits)}</li>"
            )
        bonuses_html = f"<ul>{''.join(b_items)}</ul>"
    else:
        bonuses_html = (
            '<span class="missing">not available</span> — '
            + _qescape(schema.BONUSES_NOT_RECORDED_REASON)
        )

    def skill_value(field_name: str) -> str:
        value = fields.get(field_name)
        if value is None:
            return _quest_na_html(prov.get(field_name) or {})
        if value == 0:
            return '<span class="muted">none recorded</span>'
        return _qescape(str(value))

    rows: list[str] = []
    rows.append(row("ID", str(ident)))
    rows.append(row("Name", scalar("name", name)))
    rows.append(row("Members", members_html))
    rows.append(row("Required skill", skill_value("required_skill")))
    rows.append(row("Required skill rank", skill_value("required_skill_rank")))

    prov_rows = ""
    for fname, p in prov.items():
        detail = (
            f"{_qescape(p.get('source') or '—')} · layer {_qescape(p.get('layer') or '—')} · "
            f"build {_qescape(p.get('build') or '—')} · status {_qescape(p.get('status') or '—')}"
        )
        if p.get("status") == "not_available" and p.get("reason"):
            detail += f" · {_qescape(p['reason'])}"
        prov_rows += f"<tr><th>{_qescape(fname)}</th><td>{detail}</td></tr>"
    # Member-name sources actually used, one row per used source, so the
    # disclosure shows exactly which layer named each member.
    for source in sorted({mb.get("name_source") for mb in members if mb.get("name_source")}):
        prov_rows += f"<tr><th>members</th><td>named from {_qescape(source)}</td></tr>"

    crumb = (
        '<div class="crumb">Item sets<span class="sep" aria-hidden="true">›</span>'
        f"{display_name}</div>"
    )
    body = f"""
<div class="wrap-detail">
{crumb}
<h1>{display_name}</h1>
<p class="firstline">{_qescape(first_line)}</p>
{_badge(rec['availability'])}
<section><h2>Details</h2><div class="grid record-grid">{''.join(rows)}</div></section>
<section><h2>Set bonuses</h2>{bonuses_html}</section>
<details><summary>Where this came from</summary><table>{prov_rows}</table></details>
{pin_footer}
<p><a class="t" href="/api/v1/item-sets/{ident}">JSON</a></p>
</div>
"""
    page_title = str(name) if name else f"item set {ident}"
    return 200, _html_page(page_title, body, drawer_html=banner, icons_enabled=icons_enabled)



# --- Browse indexes (UX P0.1): every live kind reachable from home in <=2 clicks.
# Minimal SSR lists (no filter UI). Counts/lists are always derived from the
# layer that serves the record pages: client export for items/spells/zones/
# dungeons/sets, and the Oracle layer (when configured) else the world layer
# for quests/NPCs/objects — the same split `_world_record` uses. A missing
# table or layer yields an honest "not available" page/count, never a 404
# from a nav link and never a hardcoded number.

INDEX_KINDS = ("quest", "spell", "item", "npc", "object", "zone", "dungeon", "item_set")
INDEX_LABELS = {
    "quest": "Quests", "spell": "Spells", "item": "Items", "npc": "NPCs",
    "object": "Objects", "zone": "Zones", "dungeon": "Dungeons", "item_set": "Sets",
}
INDEX_PLURALS = {
    "quest": "quests", "spell": "spells", "item": "items", "npc": "npcs",
    "object": "objects", "zone": "zones", "dungeon": "dungeons", "item_set": "item-sets",
}
INDEX_PER_PAGE = 50

# kind -> (source, count_sql, list_sql) ; source is "client", "worldlayer"
# (oracle when configured, else world), or "world" (dungeons always world).
# list_sql selects (id, name), ordered by name (unnamed last) then id.
_INDEX_QUERIES = {
    "item": (
        "client",
        "SELECT COUNT(DISTINCT i.ID) FROM Item i",
        "SELECT i.ID AS id, COALESCE(s.Display_lang, '') AS name FROM Item i "
        "LEFT JOIN ItemSparse s ON s.ID = i.ID "
        "ORDER BY (COALESCE(s.Display_lang, '') = '') ASC, lower(COALESCE(s.Display_lang, '')) ASC, i.ID ASC",
    ),
    "spell": (
        "client",
        "SELECT COUNT(DISTINCT s.ID) FROM Spell s",
        "SELECT s.ID AS id, COALESCE(n.Name_lang, '') AS name FROM Spell s "
        "LEFT JOIN SpellName n ON n.ID = s.ID "
        "ORDER BY (COALESCE(n.Name_lang, '') = '') ASC, lower(COALESCE(n.Name_lang, '')) ASC, s.ID ASC",
    ),
    "zone": (
        "client",
        "SELECT COUNT(*) FROM AreaTable",
        "SELECT ID AS id, COALESCE(AreaName_lang, '') AS name FROM AreaTable "
        "ORDER BY (COALESCE(AreaName_lang, '') = '') ASC, lower(COALESCE(AreaName_lang, '')) ASC, ID ASC",
    ),
    "dungeon": (
        "client",
        "SELECT COUNT(DISTINCT m.ID) FROM Map m "
        "JOIN (SELECT DISTINCT MapID FROM DungeonEncounter) e ON e.MapID = m.ID "
        "WHERE m.InstanceType IN (1, 2) AND m.ID != 13",
        "SELECT m.ID AS id, COALESCE(m.MapName_lang, '') AS name FROM Map m "
        "JOIN (SELECT DISTINCT MapID FROM DungeonEncounter) e ON e.MapID = m.ID "
        "WHERE m.InstanceType IN (1, 2) AND m.ID != 13 "
        "ORDER BY (COALESCE(m.MapName_lang, '') = '') ASC, lower(COALESCE(m.MapName_lang, '')) ASC, m.ID ASC",
    ),
    "item_set": (
        "client",
        "SELECT COUNT(*) FROM ItemSet",
        "SELECT ID AS id, COALESCE(Name_lang, '') AS name FROM ItemSet "
        "ORDER BY (COALESCE(Name_lang, '') = '') ASC, lower(COALESCE(Name_lang, '')) ASC, ID ASC",
    ),
    "quest": (
        "worldlayer",
        "SELECT COUNT(DISTINCT id) FROM quests",
        "SELECT id AS id, COALESCE(title, '') AS name FROM quests "
        "ORDER BY (COALESCE(title, '') = '') ASC, lower(COALESCE(title, '')) ASC, id ASC",
    ),
    "npc": (
        "worldlayer",
        "SELECT COUNT(DISTINCT id) FROM npcs",
        "SELECT id AS id, COALESCE(name, '') AS name FROM npcs "
        "ORDER BY (COALESCE(name, '') = '') ASC, lower(COALESCE(name, '')) ASC, id ASC",
    ),
    "object": (
        "worldlayer",
        "SELECT COUNT(DISTINCT id) FROM objects",
        "SELECT id AS id, COALESCE(name, '') AS name FROM objects "
        "ORDER BY (COALESCE(name, '') = '') ASC, lower(COALESCE(name, '')) ASC, id ASC",
    ),
}


def _index_conn_for(kind: str, client_conn, worldlayer_conn, world_conn):
    source = _INDEX_QUERIES[kind][0]
    if source == "client":
        return client_conn
    # Map/DungeonEncounter are client-export tables (the world layer only
    # derives boss NPC links on the detail page), so the dungeon index
    # also reads the client connection.
    if source == "world":
        return world_conn
    return worldlayer_conn


def _kind_total(kind: str, client_conn, worldlayer_conn=None, world_conn=None) -> int | None:
    """Derived record count for *kind*, or None when its layer is unavailable."""
    conn = _index_conn_for(kind, client_conn, worldlayer_conn, world_conn)
    if conn is None:
        return None
    try:
        return int(conn.execute(_INDEX_QUERIES[kind][1]).fetchone()[0])
    except sqlite3.Error:
        return None


def _kind_counts(client_conn, worldlayer_conn=None, world_conn=None) -> dict[str, int | None]:
    return {k: _kind_total(k, client_conn, worldlayer_conn, world_conn) for k in INDEX_KINDS}


def _kind_page(kind, client_conn, worldlayer_conn, world_conn, page, per_page=INDEX_PER_PAGE):
    """(rows, total, unavailable) for one index page; rows are (id, name)."""
    conn = _index_conn_for(kind, client_conn, worldlayer_conn, world_conn)
    if conn is None:
        return [], None, True
    _, count_sql, list_sql = _INDEX_QUERIES[kind]
    try:
        total = int(conn.execute(count_sql).fetchone()[0])
        rows = [(int(r["id"]), r["name"]) for r in conn.execute(
            f"{list_sql} LIMIT ? OFFSET ?", (per_page, (page - 1) * per_page))]
    except sqlite3.Error:
        return [], None, True
    return rows, total, False


def _index_html(kind: str, rows, total, page: int, per_page: int = INDEX_PER_PAGE,
                unavailable: bool = False) -> str:
    label = INDEX_LABELS[kind]
    plural = INDEX_PLURALS[kind]
    crumb = f'<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>{escape(label)}</div>'
    if unavailable:
        body = (
            f'<div class="wrap-wide">{crumb}<h1 style="margin-top:20px">{escape(label)}</h1>'
            f'<p class="empty-note">The {escape(label.lower())} index is not available in this '
            "build: its data layer is not wired or not readable here. Record pages are "
            "unaffected where their own layer is present.</p></div>"
        )
        return body
    if rows:
        start = (page - 1) * per_page + 1
        end = start + len(rows) - 1
        rows_html = "".join(
            f'<li><a class="srow" href="/{plural}/{ident}">'
            f'<span class="kind">{escape(label.upper())}</span>'
            f'<span class="n">{escape(str(name)) if name else "(name not available)"}</span>'
            f'<span class="id" aria-hidden="true">#{ident}</span></a></li>'
            for ident, name in rows
        )
        listing = f'<ul class="results" role="list" style="margin-top:18px">{rows_html}</ul>'
        meta = (f'<p class="rmeta" style="margin-top:12px">Showing <strong>{start}–{end}</strong> '
                f'of <strong>{total:,}</strong> {escape(label.lower())}</p>')
    else:
        listing = ('<p class="empty-note">No records in this index \u2014 either the export '
                   "holds none of this kind or this page is beyond the last record.</p>")
        meta = f'<p class="rmeta" style="margin-top:12px"><strong>0</strong> records</p>'
    pager = ""
    if total:
        links = ""
        if page > 1:
            links += f'<a class="t" href="/{plural}?page={page - 1}">‹ Previous</a>'
        if page * per_page < total:
            links += f'<a class="t" href="/{plural}?page={page + 1}">Next ›</a>'
        if links:
            pager = f'<nav class="pager" aria-label="Index pages">{links}<span class="pmeta">Page {page}</span></nav>'
    return (f'<div class="wrap-wide">{crumb}<h1 style="margin-top:20px">{escape(label)}</h1>'
            f'{meta}{listing}{pager}</div>')


# --- Browse/filter indexes (UX P0.2): SSR, URL-addressable filter state.
# Filters are built ONLY from columns measured present in the layer that
# serves the kind (client export for items/spells; Oracle-else-world for
# quests/NPCs/objects — same split as _world_record). A filter whose
# backing table/column is absent in the wired layer is omitted entirely
# (no dead controls): e.g. quest `side` exists only in the Oracle layer,
# NPC level range only there too (the world layer stores level as text),
# and object `type` is omitted everywhere because the record page carries
# no verified label mapping for it (RED-10-2). Invalid values are a 400
# from the handler, never a 500.

BROWSE_KINDS = ("quest", "item", "spell", "npc", "object")
BROWSE_MAX_PAGE_SIZE = 100
_INT_RE = re.compile(r"^-?\d+$")

_BROWSE_TABLES = {"quest": "quests", "item": "Item", "spell": "Spell",
                  "npc": "npcs", "object": "objects"}


def _table_columns(conn, table: str) -> set:
    try:
        return {r[1] for r in conn.execute(f"PRAGMA table_info({table})")}
    except sqlite3.Error:
        return set()


def _zone_name_map(client_conn) -> dict:
    """AreaTable id -> display name (client layer), {} when unavailable."""
    if client_conn is None:
        return {}
    cols = _table_columns(client_conn, "AreaTable")
    if not cols:
        return {}
    name_expr = ("COALESCE(NULLIF(AreaName_lang, ''), ZoneName)" if "AreaName_lang" in cols
                 else "ZoneName")
    try:
        return {int(r[0]): (r[1] or "") for r in
                client_conn.execute(f"SELECT ID, {name_expr} FROM AreaTable")}
    except sqlite3.Error:
        return {}


def _zone_label(zone_names: dict, zone_id) -> str:
    if zone_id is None:
        return ""
    name = zone_names.get(int(zone_id))
    return f"{name} (ID {int(zone_id)})" if name else f"Unknown zone (ID {int(zone_id)})"


def _distinct_ints(conn, sql: str) -> list:
    try:
        vals = []
        for r in conn.execute(sql):
            if r[0] is not None:
                try:
                    vals.append(int(r[0]))
                except (TypeError, ValueError):
                    continue
        return sorted(set(vals))
    except sqlite3.Error:
        return []


def _browse_spec(kind: str, conn, client_conn) -> list:
    """Filter specs [{param,label,type,options,clause}] for columns present."""
    if conn is None:
        return []
    specs: list[dict] = []

    # Sentinel select value for "column is NULL" (D5): an explicit option
    # so NULL side/zone/level rows are reachable by filter, not only
    # unfiltered. The clause carries no bound parameter.
    def _select(param, label, options, clause, unknown_clause=None, unknown_label=None):
        if unknown_clause:
            options = [*options, ("unknown", unknown_label or "Unknown (no value recorded)")]
        if options:
            entry = {"param": param, "label": label, "type": "select",
                     "options": options, "clause": clause}
            if unknown_clause:
                entry["unknown_clause"] = unknown_clause
            specs.append(entry)

    def _has_null(sql):
        try:
            return conn.execute(sql).fetchone()[0] > 0
        except sqlite3.Error:
            return False

    def _level_pair(prefix, min_clause, max_clause, bound_hi=None):
        # Level bands are bounded below at 0 (a negative level is not a
        # level); quest bands top out at the documented 60 cap (bound_hi).
        specs.append({"param": "level_min", "label": f"{prefix} level at least",
                      "type": "int", "options": [], "clause": min_clause,
                      "bound_lo": 0, "bound_hi": bound_hi})
        specs.append({"param": "level_max", "label": f"{prefix} level at most",
                      "type": "int", "options": [], "clause": max_clause,
                      "bound_lo": 0, "bound_hi": bound_hi})

    if kind == "item":
        sparse = _table_columns(conn, "ItemSparse")
        if "OverallQualityID" in sparse:
            opts = [(v, (ask_engine.quality_name(v) or f"Quality {v}").capitalize()
                     if ask_engine.quality_name(v) else f"Quality {v}")
                    for v in _distinct_ints(conn, "SELECT DISTINCT OverallQualityID FROM ItemSparse")]
            _select("quality", "Quality", opts, "s.OverallQualityID = ?")
        if "ItemLevel" in sparse:
            _level_pair("Item", "s.ItemLevel >= ?", "s.ItemLevel <= ?")
        inv = _distinct_ints(conn, "SELECT DISTINCT InventoryType FROM Item "
                                   "WHERE InventoryType IS NOT NULL")
        _select("slot", "Slot", [(v, _INVENTORY_TYPE_NAMES.get(v, f"Slot {v}"))
                                 for v in inv], "i.InventoryType = ?")
        cls = _distinct_ints(conn, "SELECT DISTINCT ClassID FROM Item "
                                   "WHERE ClassID IS NOT NULL")
        _select("class", "Class", [(v, _ITEM_CLASS_NAMES.get(v, f"Class {v}"))
                                    for v in cls], "i.ClassID = ?")
    elif kind == "spell":
        if _table_columns(conn, "SpellClassOptions"):
            names = {}
            if _table_columns(conn, "ChrClasses"):
                try:
                    names = {int(r[0]): r[1] for r in conn.execute(
                        "SELECT SpellClassSet, Name_lang FROM ChrClasses")}
                except sqlite3.Error:
                    names = {}
            opts = [(v, names.get(v) or f"Class {v}")
                    for v in _distinct_ints(conn, "SELECT DISTINCT SpellClassSet "
                                                  "FROM SpellClassOptions "
                                                  "WHERE SpellClassSet IS NOT NULL")]
            _select("class", "Class", opts, "o.SpellClassSet = ?")
        if "SpellLevel" in _table_columns(conn, "SpellLevels"):
            _level_pair("Spell", "lv.SpellLevel >= ?", "lv.SpellLevel <= ?")
    elif kind in ("quest", "npc", "object"):
        cols = _table_columns(conn, _BROWSE_TABLES[kind])
        if "zone" in cols:
            zone_names = _zone_name_map(client_conn)
            table = _BROWSE_TABLES[kind]
            vals = _distinct_ints(conn, f"SELECT DISTINCT zone FROM {table} "
                                        "WHERE zone IS NOT NULL AND zone != 0")
            alias = "q" if kind == "quest" else "n" if kind == "npc" else "o"
            _select("zone", "Zone", [(v, _zone_label(zone_names, v)) for v in vals[:500]],
                    f"{alias}.zone = ?",
                    unknown_clause=(f"{alias}.zone IS NULL"
                                    if _has_null(f"SELECT COUNT(*) FROM {table} WHERE zone IS NULL")
                                    else None),
                    unknown_label="Unknown zone (no zone recorded)")
        if kind == "quest":
            if "level" in cols:
                # Quest levels run 0-60 with a handful of rows above the
                # cap (61-65 in the pinned build). Clamp the stored level
                # at 60 for band matching so those rows are counted at
                # the cap instead of silently dropping out of every band;
                # the row detail labels them (see _browse_detail).
                _level_pair("Quest", "MIN(q.level, 60) >= ?", "MIN(q.level, 60) <= ?",
                            bound_hi=60)
                if _has_null("SELECT COUNT(*) FROM quests WHERE level IS NULL"):
                    _select("level_unknown", "Quest level",
                            [], "q.level IS NULL",
                            unknown_clause="q.level IS NULL",
                            unknown_label="Unknown level (no level recorded)")
            if "side" in cols:
                present = set(_distinct_ints(conn, "SELECT DISTINCT side FROM quests"))
                opts = [(v, _QUEST_SIDE_LABELS[v]) for v in sorted(present)
                        if v in _QUEST_SIDE_LABELS]
                _select("side", "Side", opts, "q.side = ?",
                        unknown_clause=("q.side IS NULL"
                                        if _has_null("SELECT COUNT(*) FROM quests WHERE side IS NULL")
                                        else None),
                        unknown_label="Unknown side (no side recorded)")
        elif kind == "npc":
            if "level_min" in cols and "level_max" in cols:
                _level_pair("NPC", "COALESCE(n.level_max, n.level_min) >= ?",
                            "COALESCE(n.level_min, n.level_max) <= ?")
                if _has_null("SELECT COUNT(*) FROM npcs "
                             "WHERE level_min IS NULL AND level_max IS NULL"):
                    _select("level_unknown", "NPC level",
                            [],
                            "n.level_min IS NULL AND n.level_max IS NULL",
                            unknown_clause="n.level_min IS NULL AND n.level_max IS NULL",
                            unknown_label="Unknown level (no level recorded)")
        # objects: no level column in either layer; `type` has no verified
        # label mapping (RED-10-2), so no type filter is offered.
    return specs


def _browse_base(kind: str, conn) -> dict | None:
    """FROM/id/name/order + extra display columns, joined only when present."""
    if conn is None or not _table_columns(conn, _BROWSE_TABLES[kind]):
        return None
    if kind == "item":
        sparse = _table_columns(conn, "ItemSparse")
        join = "LEFT JOIN ItemSparse s ON s.ID = i.ID" if sparse else ""
        def _c(col, alias):
            return f"s.{col} AS {alias}" if col in sparse else f"NULL AS {alias}"
        return {"from": f"Item i {join}", "id": "i.ID",
                "name": "COALESCE(s.Display_lang, '')" if sparse else "''",
                "extras": [_c("OverallQualityID", "quality_id"), _c("ItemLevel", "item_level"),
                           "i.InventoryType AS slot_id", "i.ClassID AS class_id"]}
    if kind == "spell":
        joins, extras = "", ["NULL AS class_name", "NULL AS spell_level"]
        if _table_columns(conn, "SpellClassOptions"):
            joins += " LEFT JOIN SpellClassOptions o ON o.SpellID = s.ID"
            if _table_columns(conn, "ChrClasses"):
                joins += " LEFT JOIN ChrClasses cc ON cc.SpellClassSet = o.SpellClassSet"
                extras[0] = "cc.Name_lang AS class_name"
            else:
                extras[0] = "o.SpellClassSet AS class_name"
        if "SpellLevel" in _table_columns(conn, "SpellLevels"):
            joins += " LEFT JOIN SpellLevels lv ON lv.SpellID = s.ID"
            extras[1] = "lv.SpellLevel AS spell_level"
        return {"from": f"Spell s LEFT JOIN SpellName n ON n.ID = s.ID{joins}",
                "id": "s.ID", "name": "COALESCE(n.Name_lang, '')", "extras": extras}
    alias = {"quest": "q", "npc": "n", "object": "o"}[kind]
    cols = _table_columns(conn, _BROWSE_TABLES[kind])
    name_col = "title" if kind == "quest" else "name"
    extras = []
    if "zone" in cols:
        extras.append(f"{alias}.zone AS zone_id")
    if kind == "quest":
        if "level" in cols:
            extras.append("q.level AS level")
        if "side" in cols:
            extras.append("q.side AS side")
    elif kind == "npc" and "level_min" in cols and "level_max" in cols:
        extras += ["n.level_min AS level_min", "n.level_max AS level_max"]
    return {"from": f"{_BROWSE_TABLES[kind]} {alias}", "id": f"{alias}.id",
            "name": f"COALESCE({alias}.{name_col}, '')", "extras": extras}


def _browse_detail(kind: str, row: sqlite3.Row, zone_names: dict) -> str:
    parts = []
    def _add(text):
        if text:
            parts.append(text)
    if kind == "item":
        qn = ask_engine.quality_name(row["quality_id"]) if row["quality_id"] is not None else None
        _add(qn.capitalize() if qn else None)
        if row["item_level"] is not None:
            _add(f"Item Level {row['item_level']}")
        _add(_INVENTORY_TYPE_NAMES.get(row["slot_id"]))
        _add(_ITEM_CLASS_NAMES.get(row["class_id"]))
    elif kind == "spell":
        if row["class_name"] is not None:
            _add(str(row["class_name"]))
        if row["spell_level"] is not None:
            _add(f"Level {row['spell_level']}")
    else:
        _add(_zone_label(zone_names, row["zone_id"]) if "zone_id" in row.keys() else "")
        if kind == "quest":
            if "level" in row.keys() and row["level"] is not None:
                lvl = row["level"]
                _add(f"Level {lvl} (above the 60 cap)" if lvl > 60 else f"Level {lvl}")
            _add(_QUEST_SIDE_LABELS.get(row["side"]) if "side" in row.keys() else None)
        elif kind == "npc" and "level_min" in row.keys() and row["level_min"] is not None:
            lo, hi = row["level_min"], row["level_max"]
            _add(f"Level {lo}" if lo == hi or hi is None else f"Level {lo}–{hi}")
    return " · ".join(parts)


def _parse_browse_params(spec: list, qs: dict):
    """(values, page, per_page, errors) from raw query-string params."""
    values, errors = {}, []
    def _raw(key):
        vals = qs.get(key) or []
        return vals[0].strip() if vals else ""
    for entry in spec:
        raw = _raw(entry["param"])
        if raw == "":
            continue
        # D5 sentinel: "unknown" selects rows whose column is NULL.
        if raw == "unknown" and entry.get("unknown_clause"):
            values[entry["param"]] = raw
            continue
        if not _INT_RE.match(raw):
            errors.append(f"{entry['label']} must be a whole number (got “{raw}”).")
            continue
        val = int(raw)
        if entry["type"] == "select" and val not in {v for v, _ in entry["options"]}:
            errors.append(f"Unknown {entry['label'].lower()} value “{raw}” for this index. "
                          "Clear the filters to see every value.")
            continue
        if entry["type"] == "int":
            lo, hi = entry.get("bound_lo"), entry.get("bound_hi")
            if (lo is not None and val < lo) or (hi is not None and val > hi):
                if lo is not None and hi is not None:
                    span = f"between {lo} and {hi}"
                elif lo is not None:
                    span = f"at least {lo}"
                else:
                    span = f"at most {hi}"
                errors.append(f"{entry['label']} must be {span} (got “{raw}”).")
                continue
        values[entry["param"]] = val
    if ("level_min" in values and "level_max" in values
            and isinstance(values["level_min"], int) and isinstance(values["level_max"], int)
            and values["level_min"] > values["level_max"]):
        errors.append("Level at least cannot be greater than level at most.")
    page_raw, size_raw = _raw("page"), _raw("page_size")
    page, per_page = 1, INDEX_PER_PAGE
    if page_raw:
        if not _INT_RE.match(page_raw) or int(page_raw) < 1:
            errors.append(f"Page must be a positive whole number (got “{page_raw}”).")
        else:
            page = int(page_raw)
    if size_raw:
        if not _INT_RE.match(size_raw) or not (1 <= int(size_raw) <= BROWSE_MAX_PAGE_SIZE):
            errors.append(f"Page size must be between 1 and {BROWSE_MAX_PAGE_SIZE} "
                          f"(got “{size_raw}”).")
        else:
            per_page = int(size_raw)
    return values, page, per_page, errors


def _browse_query(kind, conn, client_conn, spec, values, page, per_page):
    """(row dicts, total, unavailable) for one filtered browse page.

    Single SQL path shared by the HTML indexes and the JSON list routes
    (F5): each dict carries id/name/detail plus the layer extras selected
    by ``_browse_base`` (e.g. quest zone_id/level/side, item
    quality_id/item_level/slot_id/class_id), absent when the wired layer
    has no such column.
    """
    base = _browse_base(kind, conn)
    if base is None:
        return [], None, True
    clauses, params = [], []
    for entry in spec:
        if entry["param"] in values:
            if values[entry["param"]] == "unknown" and entry.get("unknown_clause"):
                clauses.append(entry["unknown_clause"])
                continue
            clauses.append(entry["clause"])
            params.append(values[entry["param"]])
    where = f" WHERE {' AND '.join(clauses)}" if clauses else ""
    zone_names = _zone_name_map(client_conn)
    try:
        total = int(conn.execute(
            f"SELECT COUNT(DISTINCT {base['id']}) FROM {base['from']}{where}",
            params).fetchone()[0])
        extra_sql = (", " + ", ".join(base["extras"])) if base["extras"] else ""
        rows = []
        for r in conn.execute(
                f"SELECT {base['id']} AS id, {base['name']} AS name{extra_sql} "
                f"FROM {base['from']}{where} "
                f"ORDER BY ({base['name']} = '') ASC, lower({base['name']}) ASC, "
                f"{base['id']} ASC LIMIT ? OFFSET ?",
                (*params, per_page, (page - 1) * per_page)):
            row = {"id": int(r["id"]), "name": r["name"],
                   "detail": _browse_detail(kind, r, zone_names)}
            row.update({k: r[k] for k in r.keys() if k not in ("id", "name")})
            rows.append(row)
    except sqlite3.Error:
        return [], None, True
    return rows, total, False


def _browse_page(kind, conn, client_conn, spec, values, page, per_page):
    """(rows[(id,name,detail)], total, unavailable) for one filtered page."""
    rows, total, unavailable = _browse_query(
        kind, conn, client_conn, spec, values, page, per_page)
    return ([(r["id"], r["name"], r["detail"]) for r in rows],
            total, unavailable)


def _browse_href(kind: str, values: dict, spec: list, page: int, per_page: int) -> str:
    params = [(e["param"], values[e["param"]]) for e in spec if e["param"] in values]
    params.append(("page", page))
    if per_page != INDEX_PER_PAGE:
        params.append(("page_size", per_page))
    return f"/{INDEX_PLURALS[kind]}?{urlencode(params)}"


def _browse_html(kind: str, rows, total, page: int, per_page: int, spec: list,
                 values: dict, unavailable: bool = False) -> str:
    label, plural = INDEX_LABELS[kind], INDEX_PLURALS[kind]
    crumb = f'<div class="crumb"><a href="/">Home</a><span class="sep">›</span>{escape(label)}</div>'
    if unavailable:
        body = (
            f'<div class="wrap-wide">{crumb}<h1 style="margin-top:20px">{escape(label)}</h1>'
            f'<p class="empty-note">The {escape(label.lower())} index is not available in this '
            "build: its data layer is not wired or not readable here. Record pages are "
            "unaffected where their own layer is present.</p></div>"
        )
        return body
    controls = ""
    for entry in spec:
        if entry["type"] == "select":
            opts = "".join(
                f'<option value="{v}"{" selected" if values.get(entry["param"]) == v else ""}>'
                f'{escape(str(lbl))}</option>'
                for v, lbl in entry["options"])
            controls += (f'<label>{escape(entry["label"])}<select name="{entry["param"]}">'
                         f'<option value="">Any</option>{opts}</select></label>')
        else:
            cur = values.get(entry["param"])
            controls += (f'<label>{escape(entry["label"])}<input type="number" '
                         f'name="{entry["param"]}" inputmode="numeric" '
                         f'value="{cur if cur is not None else ""}"></label>')
    clear = (f'<a class="bf-clear" href="/{plural}">Clear filters</a>' if values else "")
    form = (f'<form class="bfilters" method="get" action="/{plural}">{controls}'
            f'<button type="submit" class="bf-btn">Filter</button>{clear}</form>')
    # State the NULL/clamp semantics in the UI (brief §3.4): an “Unknown”
    # option matches rows with no value recorded; quest levels above the
    # 60 cap count as 60 in a band rather than dropping out silently.
    _notes = []
    if any(e.get("unknown_clause") for e in spec):
        _notes.append("“Unknown …” options match records with no value recorded for that filter.")
    if kind == "quest":
        _notes.append("Quest levels above 60 count as 60 in a level band.")
    note = (f'<p class="rmeta">{escape(" ".join(_notes))}</p>' if _notes else "")
    capped = total > per_page
    capped_note = f" (capped at {per_page} per page)" if capped else ""
    if rows:
        start = (page - 1) * per_page + 1
        end = start + len(rows) - 1
        meta = (f'<p class="rmeta" style="margin-top:12px">Showing <strong>{start}–{end}</strong> '
                f'of <strong>{total:,}</strong> results{capped_note}</p>')
        rows_html = "".join(
            f'<li><a class="srow" href="/{plural}/{ident}">'
            f'<span class="kind">{escape(label.upper())}</span>'
            f'<span class="n">{escape(str(name)) if name else "(name not available)"}</span>'
            + (f'<span class="bdet">{escape(detail)}</span>' if detail else "")
            + f'<span class="id" aria-hidden="true">#{ident}</span></a></li>'
            for ident, name, detail in rows)
        listing = f'<ul class="results" role="list" style="margin-top:18px">{rows_html}</ul>'
    elif values:
        meta = (f'<p class="rmeta" style="margin-top:12px"><strong>0</strong> results '
                f'matching these filters</p>')
        listing = ('<p class="empty-note">No records match these filters. '
                   f'<a href="/{plural}">Clear the filters</a> to see every '
                   f'{escape(label.lower())}.</p>')
    else:
        listing = ('<p class="empty-note">No records in this index — the export '
                   "holds none of this kind.</p>")
        meta = f'<p class="rmeta" style="margin-top:12px"><strong>0</strong> results</p>'
    pager = ""
    if total:
        links = ""
        if page > 1:
            links += (f'<a class="t" rel="prev" href="{escape(_browse_href(kind, values, spec, page - 1, per_page), quote=True)}">'
                      '‹ Previous</a>')
        if page * per_page < total:
            links += (f'<a class="t" rel="next" href="{escape(_browse_href(kind, values, spec, page + 1, per_page), quote=True)}">'
                      'Next ›</a>')
        if links:
            pages = -(-total // per_page)
            pager = (f'<nav class="pager" aria-label="Index pages">{links}'
                     f'<span class="pmeta">Page {page} of {pages}</span></nav>')
    return (f'<div class="wrap-wide">{crumb}<h1 style="margin-top:20px">{escape(label)}</h1>'
            f'{meta}{form}{note}{listing}{pager}</div>')


# --- Reputation hub + API (REPUTATION-PAGES-BRIEF R1, §4.2/§5/§11.1) ---
# One synthesised value per field: faction rows and counts come from the
# client export; the reputation-reward list is the Oracle synthesis
# (chosen world:questie). The API/HTML expose only `conflict: true` plus
# counts for ledger disagreements, never the losing layer's values.
# Faction detail (/factions/{id}, R2) reuses this dataset: its quest list
# is a projection of each quest's chosen list filtered to one faction.

REP_INTERNAL_IDS = frozenset([*range(1, 10), 14, 2794, 2795])
_GIVER_KIND_ROUTES = {"npc": "npcs", "item": "items", "object": "objects"}
_GIVER_KIND_LABELS = {"npc": "NPC", "item": "Item", "object": "Object"}


def _rep_parse_pairs(raw: object) -> list[tuple[int, object]]:
    """Oracle reputation_rewards JSON -> [(faction_id, amount)], deduped."""
    try:
        value = json.loads(raw) if isinstance(raw, str) else raw
    except (TypeError, ValueError):
        return []
    pairs: list[tuple[int, object]] = []
    seen: set[int] = set()
    if not isinstance(value, list):
        return pairs
    for entry in value:
        if isinstance(entry, dict):
            fid, amount = entry.get("faction"), entry.get("amount")
        elif isinstance(entry, (list, tuple)) and len(entry) == 2:
            fid, amount = entry[0], entry[1]
        else:
            continue
        if not isinstance(fid, int) or isinstance(fid, bool) or fid in seen:
            continue
        seen.add(fid)
        pairs.append((fid, amount))
    return pairs


def _rep_parse_people(raw: object) -> list[dict]:
    """Oracle givers/finishers JSON -> [{id, kind}] for known kinds only."""
    try:
        value = json.loads(raw) if isinstance(raw, str) else raw
    except (TypeError, ValueError):
        return []
    out: list[dict] = []
    if isinstance(value, list):
        for entry in value:
            if (isinstance(entry, dict) and isinstance(entry.get("id"), int)
                    and not isinstance(entry.get("id"), bool)
                    and entry.get("kind") in _GIVER_KIND_ROUTES):
                out.append({"id": int(entry["id"]), "kind": entry["kind"]})
    return out


def _rep_fmt_amount(value: object) -> str:
    if value is None:
        return "—"
    if isinstance(value, float) and value.is_integer():
        return str(int(value))
    return str(value)


def _rep_int_or_none(value: object) -> int | None:
    if isinstance(value, bool):
        return None
    if isinstance(value, int):
        return value
    if isinstance(value, str):
        try:
            return int(value)
        except ValueError:
            return None
    return None


def _reputation_data(client_conn, oracle_conn) -> dict | None:
    """One-pass reputation dataset, or None when a required layer is absent.

    Faction aggregates (distinct rep quests, pairs, conflicted quests) are
    computed in the same single pass over the Oracle lists; no per-faction
    queries. Returns API-shaped faction/quest rows plus global counts.
    """
    if client_conn is None or oracle_conn is None:
        return None
    if "ID" not in _table_columns(client_conn, "Faction"):
        return None
    oracle_cols = _table_columns(oracle_conn, "quests")
    if not {"id", "reputation_rewards"}.issubset(oracle_cols):
        return None
    faction_cols = _table_columns(client_conn, "Faction")
    wanted_faction = ["ID", "Name_lang", "Description_lang", "ReputationIndex",
                      "ParentFactionID", "Expansion", "FriendshipRepID",
                      "RenownFactionID", "ParagonFactionID"]
    faction_select = [c for c in wanted_faction if c in faction_cols]
    extra_columns = {c: c in faction_cols for c in wanted_faction[5:]}
    try:
        faction_raw = [dict(r) for r in client_conn.execute(
            f"SELECT {', '.join(faction_select)} FROM Faction ORDER BY ID ASC")]
    except sqlite3.Error:
        return None

    def _count_by(table: str, key_col: str, where: str = "") -> dict[int, int]:
        if key_col not in _table_columns(client_conn, table):
            return {}
        try:
            return {int(r[0]): int(r[1]) for r in client_conn.execute(
                f"SELECT {key_col}, COUNT(*) FROM {table} {where} "
                f"GROUP BY {key_col}")}
        except sqlite3.Error:
            return {}

    template_counts = _count_by("FactionTemplate", "Faction", "WHERE Faction > 0")
    item_link_counts = _count_by("ItemSparse", "MinFactionID", "WHERE MinFactionID > 0")

    # R2 relations, same single pass: template group rows per faction and
    # item-link rows (ItemSparse.MinFactionID) with names where resolvable.
    group_names: dict[int, str | None] = {}
    fg_cols = _table_columns(client_conn, "FactionGroup")
    if "ID" in fg_cols:
        fg_name_cols = [c for c in ("Name_lang", "InternalName") if c in fg_cols]
        if fg_name_cols:
            try:
                for r in client_conn.execute(
                        f"SELECT ID, {', '.join(fg_name_cols)} FROM FactionGroup"):
                    gid = _rep_int_or_none(r[0])
                    if gid is None:
                        continue
                    gname = None
                    for v in r[1:]:
                        if isinstance(v, str) and v != "":
                            gname = v
                            break
                    group_names[gid] = gname
            except sqlite3.Error:
                group_names = {}
    template_groups_by: dict[int, list[dict]] = {}
    ft_cols = _table_columns(client_conn, "FactionTemplate")
    if {"Faction", "FactionGroup"}.issubset(ft_cols):
        ft_sel = ["Faction", "FactionGroup"] + (["ID"] if "ID" in ft_cols else [])
        try:
            for r in client_conn.execute(
                    f"SELECT {', '.join(ft_sel)} FROM FactionTemplate "
                    "WHERE Faction > 0 ORDER BY ID ASC" if "ID" in ft_cols else
                    f"SELECT {', '.join(ft_sel)} FROM FactionTemplate WHERE Faction > 0"):
                row = dict(r)
                fid = _rep_int_or_none(row.get("Faction"))
                gid = _rep_int_or_none(row.get("FactionGroup"))
                if fid is None or gid is None:
                    continue
                # Resolved only for groups 1-4 present in FactionGroup;
                # 0/5/7/8/9 stay raw IDs, never guessed names.
                resolved = gid in group_names and 1 <= gid <= 4
                template_groups_by.setdefault(fid, []).append({
                    "template_id": _rep_int_or_none(row.get("ID")),
                    "faction_group": gid,
                    "group_name": group_names.get(gid) if resolved else None,
                    "resolved": resolved,
                })
        except sqlite3.Error:
            template_groups_by = {}
    item_links_by: dict[int, list[dict]] = {}
    sparse_cols = _table_columns(client_conn, "ItemSparse")
    if {"ID", "MinFactionID"}.issubset(sparse_cols):
        name_expr = ("Display_lang" if "Display_lang" in sparse_cols
                     else "NULL")
        try:
            for r in client_conn.execute(
                    f"SELECT ID, MinFactionID, {name_expr} FROM ItemSparse "
                    "WHERE MinFactionID > 0 ORDER BY ID ASC"):
                iid = _rep_int_or_none(r[0])
                fid = _rep_int_or_none(r[1])
                if iid is None or fid is None:
                    continue
                iname = r[2] if isinstance(r[2], str) and r[2] != "" else None
                item_links_by.setdefault(fid, []).append(
                    {"id": iid, "name": iname})
        except sqlite3.Error:
            item_links_by = {}
    faction_names: dict[int, str | None] = {}
    factions: list[dict] = []
    faction_by_id: dict[int, dict] = {}
    faction_detail: dict[int, dict] = {}
    for row in faction_raw:
        fid = _rep_int_or_none(row.get("ID"))
        if fid is None:
            continue
        name_raw = row.get("Name_lang")
        name = name_raw if isinstance(name_raw, str) and name_raw != "" else None
        description = row.get("Description_lang")
        if description is None:
            description_state = "missing"
        elif description == "":
            description_state = "empty"
        else:
            description_state = "present"
        parent_id = _rep_int_or_none(row.get("ParentFactionID")) or 0
        entry = {
            "id": fid,
            "name": name,
            "description": description,
            "description_state": description_state,
            "reputation_index": _rep_int_or_none(row.get("ReputationIndex")),
            "parent_id": parent_id,
            "parent_name": None,
            "template_rows": template_counts.get(fid, 0),
            "item_link_rows": item_link_counts.get(fid, 0),
            "rep_quest_count": 0,
            "rep_pair_count": 0,
            "conflict_quest_count": 0,
            "internal_template": fid in REP_INTERNAL_IDS,
        }
        factions.append(entry)
        faction_by_id[fid] = entry
        faction_names[fid] = name
        faction_detail[fid] = {
            "expansion": _rep_int_or_none(row.get("Expansion")),
            "friendship_rep_id": _rep_int_or_none(row.get("FriendshipRepID")),
            "renown_faction_id": _rep_int_or_none(row.get("RenownFactionID")),
            "paragon_faction_id": _rep_int_or_none(row.get("ParagonFactionID")),
            "template_groups": template_groups_by.get(fid, []),
            "item_links": item_links_by.get(fid, []),
        }
    for entry in factions:
        if entry["parent_id"]:
            entry["parent_name"] = faction_names.get(entry["parent_id"])

    questv2_ids: set[int] = set()
    if "ID" in _table_columns(client_conn, "QuestV2"):
        try:
            questv2_ids = {int(r[0]) for r in client_conn.execute("SELECT ID FROM QuestV2")}
        except sqlite3.Error:
            questv2_ids = set()
    zone_names = _zone_name_map(client_conn)

    conflict_ids: set[int] = set()
    conflict_rules: object = None
    if _table_columns(oracle_conn, "oracle_conflicts"):
        try:
            where = "WHERE field = 'reputation_rewards'"
            if "kind" in _table_columns(oracle_conn, "oracle_conflicts"):
                where += " AND kind = 'quest'"
            for r in oracle_conn.execute(
                    f"SELECT entity_id, rules_version FROM oracle_conflicts {where}"):
                qid = _rep_int_or_none(r[0])
                if qid is not None:
                    conflict_ids.add(qid)
                    if conflict_rules is None and r[1] is not None:
                        conflict_rules = r[1]
        except sqlite3.Error:
            conflict_ids = set()

    wanted = ["id", "title", "level", "zone", "zone_name", "givers",
              "finishers", "reputation_rewards", "reputation_rewards_src"]
    select_cols = [c for c in wanted if c in oracle_cols]
    try:
        oracle_rows = [dict(r) for r in oracle_conn.execute(
            f"SELECT {', '.join(select_cols)} FROM quests ORDER BY id ASC")]
    except sqlite3.Error:
        return None

    quests: list[dict] = []
    total_pairs = 0
    rep_faction_ids: set[int] = set()
    for row in oracle_rows:
        qid = _rep_int_or_none(row.get("id"))
        if qid is None:
            continue
        pairs = _rep_parse_pairs(row.get("reputation_rewards"))
        if not pairs:
            continue
        total_pairs += len(pairs)
        is_conflict = qid in conflict_ids
        rewards = [{
            "faction_id": fid,
            "faction_name": faction_names.get(fid),
            "amount": amount,
        } for fid, amount in pairs]
        for fid, _amount in pairs:
            rep_faction_ids.add(fid)
            agg = faction_by_id.get(fid)
            if agg is not None:
                agg["rep_quest_count"] += 1
                agg["rep_pair_count"] += 1
                if is_conflict:
                    agg["conflict_quest_count"] += 1
        zone_id = _rep_int_or_none(row.get("zone"))
        zone_name = row.get("zone_name")
        if not (isinstance(zone_name, str) and zone_name != ""):
            zone_name = zone_names.get(zone_id) if zone_id is not None else None
            if not zone_name:
                zone_name = None
        title = row.get("title")
        quests.append({
            "id": qid,
            "title": title if isinstance(title, str) and title != "" else None,
            "level": _rep_int_or_none(row.get("level")),
            "zone_id": zone_id,
            "zone_name": zone_name,
            "in_client": qid in questv2_ids,
            "reputation_rewards": rewards,
            "conflict": is_conflict,
            "rules_version": conflict_rules,
            "givers": _rep_parse_people(row.get("givers")),
            "finishers": _rep_parse_people(row.get("finishers")),
        })

    try:
        ometa = schema._oracle_meta(oracle_conn)
    except Exception:
        ometa = {}
    builds = ometa.get("builds") or {}
    try:
        client_meta = schema.meta(client_conn)
    except Exception:
        client_meta = {}
    rules_version = ometa.get("rules_version") or conflict_rules
    if rules_version is not None:
        rules_version = str(rules_version)
    for quest in quests:
        if quest["rules_version"] is None:
            quest["rules_version"] = rules_version
    factions_with_rep = sum(1 for f in factions if f["rep_quest_count"] > 0)
    counts = {
        "factions": len(factions),
        "factions_with_rep_quests": factions_with_rep,
        "factions_zero_rep_quests": len(factions) - factions_with_rep,
        "rep_quests": len(quests),
        "rep_pairs": total_pairs,
        "distinct_rep_factions": len(rep_faction_ids),
        "conflict_quests": sum(1 for q in quests if q["conflict"]),
        "conflict_free_quests": 0,
        "in_client_rep_quests": sum(1 for q in quests if q["in_client"]),
        "world_only_rep_quests": 0,
        "internal_template_factions": sum(1 for f in factions if f["internal_template"]),
    }
    counts["conflict_free_quests"] = counts["rep_quests"] - counts["conflict_quests"]
    counts["world_only_rep_quests"] = counts["rep_quests"] - counts["in_client_rep_quests"]
    return {
        "factions": factions,
        "faction_detail": faction_detail,
        "faction_extra_columns": extra_columns,
        "client_meta": client_meta,
        "quests": quests,
        "counts": counts,
        "client_build": client_meta.get("build_version"),
        "client_locale": client_meta.get("locale"),
        "rules_version": rules_version,
        "questie_build": builds.get("world:questie"),
        "polestar_build": builds.get("world:polestar"),
    }


def _rep_parse_params(qs: dict, data: dict):
    """(params, errors, error_codes) — invalid values are 400s, never 500s."""
    def raw(key: str) -> str:
        vals = qs.get(key) or []
        return vals[0].strip() if vals else ""

    errors: list[str] = []
    codes: list[str] = []

    def fail(code: str, message: str) -> None:
        codes.append(code)
        errors.append(message)

    view = raw("view") or "factions"
    if view not in ("factions", "quests"):
        fail("invalid_view", f"Unknown view “{view}”. Use view=factions or view=quests.")
        view = "factions"
    page_raw = raw("page")
    page = 1
    if page_raw:
        if not _INT_RE.match(page_raw) or int(page_raw) < 1:
            fail("invalid_page", f"Page must be a positive whole number (got “{page_raw}”).")
        else:
            page = int(page_raw)
    size_raw = raw("page_size")
    page_size = INDEX_PER_PAGE
    if size_raw:
        if not _INT_RE.match(size_raw) or not (1 <= int(size_raw) <= BROWSE_MAX_PAGE_SIZE):
            fail("invalid_page_size",
                 f"Page size must be between 1 and {BROWSE_MAX_PAGE_SIZE} (got “{size_raw}”).")
        else:
            page_size = int(size_raw)
    sort = raw("sort") or "id"
    allowed_sorts = ("id", "name", "rep_quests") if view == "factions" else ("id", "level", "title")
    if sort not in allowed_sorts:
        fail("invalid_sort",
             f"Unknown sort “{sort}” for the {view} view. Use one of: {', '.join(allowed_sorts)}.")

    def int_param(key: str, label: str) -> int | None:
        value_raw = raw(key)
        if value_raw == "":
            return None
        if not _INT_RE.match(value_raw):
            fail(f"invalid_{key}", f"{label} must be a whole number (got “{value_raw}”).")
            return None
        return int(value_raw)

    parent = int_param("parent", "Parent faction") if view == "factions" else None
    min_rep = int_param("min_rep_quests", "Minimum rep quests") if view == "factions" else None
    faction = int_param("faction", "Faction") if view == "quests" else None
    faction_ids = {f["id"] for f in data["factions"]}
    rep_faction_ids = {f["id"] for f in data["factions"] if f["rep_quest_count"] > 0}
    if view == "factions" and parent is not None:
        if parent < 0:
            fail("invalid_parent", "Parent faction must not be negative.")
            parent = None
        elif parent != 0 and parent not in faction_ids:
            fail("invalid_parent", f"Unknown parent faction “{parent}”: no such faction in this export.")
            parent = None
    if view == "factions" and min_rep is not None and min_rep < 0:
        fail("invalid_min_rep_quests", "Minimum rep quests must not be negative.")
        min_rep = None
    if view == "quests" and faction is not None:
        if faction not in rep_faction_ids:
            fail("invalid_faction",
                 f"Unknown faction “{faction}” for this filter: no reputation-reward quests for it.")
            faction = None

    def bool_param(key: str, label: str) -> bool | None:
        value_raw = raw(key)
        if value_raw == "":
            return None
        if value_raw not in ("0", "1"):
            fail(f"invalid_{key}", f"{label} must be 1 or 0 (got “{value_raw}”).")
            return None
        return value_raw == "1"

    in_client = bool_param("in_client", "In client") if view == "quests" else None
    conflict = bool_param("conflict", "Conflict") if view == "quests" else None
    params = {
        "view": view, "page": page, "page_size": page_size, "sort": sort,
        "q": raw("q"), "parent": parent, "min_rep_quests": min_rep,
        "faction": faction, "in_client": in_client, "conflict": conflict,
    }
    params["filtered"] = any([
        params["q"], parent is not None, min_rep is not None,
        faction is not None, in_client is not None, conflict is not None,
    ])
    return params, errors, codes


def _rep_apply(data: dict, params: dict) -> list[dict]:
    if params["view"] == "factions":
        rows = list(data["factions"])
        if params["q"]:
            needle = params["q"].lower()
            rows = [r for r in rows if r["name"] and needle in r["name"].lower()]
        if params["parent"] is not None:
            rows = [r for r in rows if r["parent_id"] == params["parent"]]
        if params["min_rep_quests"] is not None:
            rows = [r for r in rows if r["rep_quest_count"] >= params["min_rep_quests"]]
        if params["sort"] == "name":
            rows.sort(key=lambda r: (r["name"] is None, (r["name"] or "").lower(), r["id"]))
        elif params["sort"] == "rep_quests":
            rows.sort(key=lambda r: (-r["rep_quest_count"], r["id"]))
        else:
            rows.sort(key=lambda r: r["id"])
        return rows
    rows = list(data["quests"])
    if params["faction"] is not None:
        fid = params["faction"]
        rows = [r for r in rows
                if any(e["faction_id"] == fid for e in r["reputation_rewards"])]
    if params["q"]:
        needle = params["q"].lower()
        rows = [r for r in rows
                if str(r["id"]) == params["q"]
                or (r["title"] and needle in r["title"].lower())]
    if params["in_client"] is not None:
        rows = [r for r in rows if r["in_client"] == params["in_client"]]
    if params["conflict"] is not None:
        rows = [r for r in rows if r["conflict"] == params["conflict"]]
    if params["sort"] == "level":
        rows.sort(key=lambda r: (r["level"] is None, r["level"] or 0, r["id"]))
    elif params["sort"] == "title":
        rows.sort(key=lambda r: (r["title"] is None, (r["title"] or "").lower(), r["id"]))
    else:
        rows.sort(key=lambda r: r["id"])
    return rows


def _rep_href(params: dict, page: int) -> str:
    items: list[tuple[str, object]] = [("view", params["view"])]
    if params["q"]:
        items.append(("q", params["q"]))
    if params["view"] == "factions":
        if params["parent"] is not None:
            items.append(("parent", params["parent"]))
        if params["min_rep_quests"] is not None:
            items.append(("min_rep_quests", params["min_rep_quests"]))
    else:
        if params["faction"] is not None:
            items.append(("faction", params["faction"]))
        if params["in_client"] is not None:
            items.append(("in_client", 1 if params["in_client"] else 0))
        if params["conflict"] is not None:
            items.append(("conflict", 1 if params["conflict"] else 0))
    if params["sort"] != "id":
        items.append(("sort", params["sort"]))
    items.append(("page", page))
    if params["page_size"] != INDEX_PER_PAGE:
        items.append(("page_size", params["page_size"]))
    return "/reputation?" + urlencode(items)


def _rep_zero_cell(count: int) -> str:
    if count == 0:
        return '<span class="muted">none recorded</span>'
    return f"{count:,}"


def _rep_people_html(entries: list, label: str) -> str:
    if not entries:
        return ""
    links = ", ".join(
        f'<a href="/{_GIVER_KIND_ROUTES[e["kind"]]}/{e["id"]}">'
        f'{_GIVER_KIND_LABELS[e["kind"]]} {e["id"]}</a>'
        for e in entries)
    return f"<span>{escape(label)}: {links}</span>"


def _rep_page_params(qs: dict):
    """(page, page_size, errors, codes) for a sub-list; same rules as R1."""
    def raw(key: str) -> str:
        vals = qs.get(key) or []
        return vals[0].strip() if vals else ""

    errors: list[str] = []
    codes: list[str] = []
    page = 1
    page_raw = raw("page")
    if page_raw:
        if not _INT_RE.match(page_raw) or int(page_raw) < 1:
            codes.append("invalid_page")
            errors.append(f"Page must be a positive whole number (got “{page_raw}”).")
        else:
            page = int(page_raw)
    page_size = INDEX_PER_PAGE
    size_raw = raw("page_size")
    if size_raw:
        if not _INT_RE.match(size_raw) or not (1 <= int(size_raw) <= BROWSE_MAX_PAGE_SIZE):
            codes.append("invalid_page_size")
            errors.append(
                f"Page size must be between 1 and {BROWSE_MAX_PAGE_SIZE} (got “{size_raw}”).")
        else:
            page_size = int(size_raw)
    return page, page_size, errors, codes


def _rep_faction_quests(data: dict, fid: int) -> list[dict]:
    """Projected rep-quest rows for one faction (never a second source).

    Each row is the quest's chosen reward list filtered to this faction, so
    `amount` is present by construction; rows stay in quest-ID order.
    """
    rows: list[dict] = []
    for q in data["quests"]:
        match = next((e for e in q["reputation_rewards"]
                      if e["faction_id"] == fid), None)
        if match is None:
            continue
        rows.append({
            "id": q["id"],
            "title": q["title"],
            "level": q["level"],
            "zone_id": q["zone_id"],
            "zone_name": q["zone_name"],
            "amount": match["amount"],
            "in_client": q["in_client"],
            "conflict": q["conflict"],
            "givers": q["givers"],
            "finishers": q["finishers"],
        })
    return rows


def _zone_record(conn: sqlite3.Connection, zone_id: int) -> dict | None:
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
    rec = schema._base("zone", zone_id, meta)
    rec.update({
        "availability": "available" if not missing and not gaps else "partial",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    return rec


def _faction_record(data: dict, fid: int) -> dict:
    """Canonical faction record (R2), or a not_available record for 404s."""
    client_meta = data.get("client_meta") or {}
    faction = next((f for f in data["factions"] if f["id"] == fid), None)
    layers = {"client": "available", "api": "not_wired",
              "world": "available", "derived": "available"}
    if faction is None:
        rec = schema._not_found("faction", fid, client_meta, "faction_not_found")
        rec["layers"] = layers
        return rec
    detail = (data.get("faction_detail") or {}).get(fid) or {}
    extra_cols = data.get("faction_extra_columns") or {}
    client_build = data.get("client_build")
    client_locale = data.get("client_locale")
    questie_build = data.get("questie_build")
    fields = {
        "name": faction["name"],
        "description": faction["description"],
        "description_state": faction["description_state"],
        "reputation_index": faction["reputation_index"],
        "parent_id": faction["parent_id"],
        "parent_name": faction["parent_name"],
        "template_rows": faction["template_rows"],
        "item_link_rows": faction["item_link_rows"],
        "rep_quest_count": faction["rep_quest_count"],
        "rep_pair_count": faction["rep_pair_count"],
        "conflict_quest_count": faction["conflict_quest_count"],
        "internal_template": faction["internal_template"],
        "expansion": detail.get("expansion"),
        "friendship_rep_id": detail.get("friendship_rep_id"),
        "renown_faction_id": detail.get("renown_faction_id"),
        "paragon_faction_id": detail.get("paragon_faction_id"),
        "template_groups": detail.get("template_groups") or [],
        "item_links": detail.get("item_links") or [],
    }
    missing: list[str] = []
    if fields["name"] is None:
        missing.append("name")
    if fields["description_state"] == "missing":
        missing.append("description")
    if fields["reputation_index"] is None:
        missing.append("reputation_index")
    if fields["parent_id"] and fields["parent_name"] is None:
        missing.append("parent_name")
    gaps: list[str] = []
    if fields["name"] is None:
        gaps.append("faction_name_missing")
    if fields["description_state"] == "missing":
        gaps.append("description_missing")
    if fields["parent_id"] and fields["parent_name"] is None:
        gaps.append("parent_name_not_resolved")

    def prov(layer: str, source: str, build: object, locale: object = None,
             status: str = "available", reason_code: str | None = None,
             reason: str | None = None) -> dict:
        entry = {"layer": layer, "source": source, "build": build,
                 "locale": locale, "status": status}
        if reason_code is not None:
            entry["reason_code"] = reason_code
        if reason is not None:
            entry["reason"] = reason
        return entry

    def client_prov(source: str) -> dict:
        return prov("client", source, client_build, client_locale)

    provenance = {
        "name": client_prov("client:Faction.Name_lang"),
        "reputation_index": client_prov("client:Faction.ReputationIndex"),
        "parent_id": client_prov("client:Faction.ParentFactionID"),
        "template_rows": client_prov("client:FactionTemplate.Faction"),
        "item_link_rows": client_prov("client:ItemSparse.MinFactionID"),
        "template_groups": client_prov("client:FactionTemplate.FactionGroup"),
        "item_links": client_prov("client:ItemSparse.MinFactionID"),
    }
    if fields["description_state"] == "missing":
        provenance["description"] = prov(
            "client", "client:Faction.Description_lang", client_build,
            client_locale, "not_available", "description_missing",
            "Description_lang is NULL in this export.")
        provenance["description_state"] = provenance["description"]
    else:
        provenance["description"] = client_prov("client:Faction.Description_lang")
        provenance["description_state"] = client_prov("client:Faction.Description_lang")
    if fields["parent_id"] and fields["parent_name"] is None:
        provenance["parent_name"] = prov(
            "derived", "derived: client Faction.Name_lang names for ParentFactionID",
            client_build, client_locale, "not_available",
            "parent_name_not_resolved", "No Faction row resolves this parent ID.")
    else:
        provenance["parent_name"] = prov(
            "derived", "derived: client Faction.Name_lang names for ParentFactionID",
            client_build, client_locale)
    rep_prov = prov("world:questie", "oracle:quests.reputation_rewards",
                    questie_build)
    provenance["rep_quest_count"] = dict(rep_prov)
    provenance["rep_pair_count"] = dict(rep_prov)
    provenance["conflict_quest_count"] = prov(
        "derived", "derived: oracle_conflicts (field=reputation_rewards) grouped by faction",
        questie_build)
    for field_name, col in (("expansion", "Expansion"),
                            ("friendship_rep_id", "FriendshipRepID"),
                            ("renown_faction_id", "RenownFactionID"),
                            ("paragon_faction_id", "ParagonFactionID")):
        if extra_cols.get(col):
            provenance[field_name] = client_prov(f"client:Faction.{col}")
        else:
            provenance[field_name] = prov(
                "client", f"client:Faction.{col}", client_build, client_locale,
                "not_available", "column_not_in_export",
                "This export's Faction table has no such column.")

    rec = schema._base("faction", fid, client_meta)
    rec["layers"] = layers
    rec.update({
        "availability": "available" if not missing and not gaps else "partial",
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
    })
    return rec


def _faction_html(data: dict, faction: dict, page_rows: list, total: int,
                  pages: int, page: int, page_size: int) -> str:
    fid = faction["id"]
    detail = (data.get("faction_detail") or {}).get(fid) or {}
    client_build = escape(str(data.get("client_build") or "unknown"))
    client_locale = escape(str(data.get("client_locale") or "unknown"))
    questie_build = escape(str(data.get("questie_build") or "world:questie"))
    polestar_build = escape(str(data.get("polestar_build") or "world:polestar"))
    rules = escape(str(data.get("rules_version") or "unknown"))
    name_html = (escape(faction["name"]) if faction["name"]
                 else f'Faction {fid} (name not available)')
    marker = (' <span class="rep-internal">internal/template</span>'
              if faction["internal_template"] else "")
    crumb = ('<div class="crumb"><a href="/">Home</a>'
             '<span class="sep" aria-hidden="true">›</span>'
             '<a href="/reputation">Reputation</a>'
             f'<span class="sep" aria-hidden="true">›</span>Faction {fid}</div>')

    def row(label: str, value_html: str, fv_class: str = "") -> str:
        cls = f'fv {fv_class}' if fv_class else "fv"
        return (f'<div class="frow"><span class="fl">{escape(label)}</span>'
                f'<span class="{cls}">{value_html}</span></div>')

    def recorded(value: object) -> str:
        return "not recorded" if not value else escape(str(value))

    if faction["description_state"] == "present":
        desc_html = escape(faction["description"] or "")
        desc_cls = ""
    elif faction["description_state"] == "empty":
        desc_html = "empty — present, no description"
        desc_cls = "empty"
    else:
        desc_html = "not recorded"
        desc_cls = "empty"
    index_html = ("not recorded" if faction["reputation_index"] is None
                  else escape(str(faction["reputation_index"])))
    if not faction["parent_id"]:
        parent_html = "—"
    elif faction["parent_name"]:
        parent_html = (f'<a href="/factions/{faction["parent_id"]}">'
                       f'{escape(faction["parent_name"])}</a> '
                       f'<span class="rep-id">(ID {faction["parent_id"]})</span>')
    else:
        parent_html = f'Faction {faction["parent_id"]} (name not available)'
    identity = "".join([
        row("Description", desc_html, desc_cls),
        row("Reputation index", index_html),
        row("Parent faction", parent_html),
        row("Expansion", recorded(detail.get("expansion"))),
        row("Friendship rep ID", recorded(detail.get("friendship_rep_id"))),
        row("Renown faction ID", recorded(detail.get("renown_faction_id"))),
        row("Paragon faction ID", recorded(detail.get("paragon_faction_id"))),
        row("Template rows", _rep_zero_cell(faction["template_rows"])),
        row("Item links", _rep_zero_cell(faction["item_link_rows"])),
    ])
    summary = (
        f"<p class=\"rmeta\" style=\"margin-top:12px\">"
        f"<strong>{faction['rep_quest_count']:,}</strong> distinct quests reward "
        f"this faction ({faction['rep_pair_count']:,} faction–quest pairs; for one "
        f"faction pairs equal quests, as no quest lists a faction twice); "
        f"<strong>{faction['conflict_quest_count']:,}</strong> of them carry a "
        f"ledger conflict marker.</p>"
    )

    def td(label: str, content: str, cls: str = "") -> str:
        cls_attr = f' class="{cls}"' if cls else ""
        return (f'<td data-label="{escape(label, quote=True)}"{cls_attr}>{content}</td>')

    def size_option(value: int) -> str:
        sel = " selected" if page_size == value else ""
        return f'<option value="{value}"{sel}>{value}</option>'

    def page_href(p: int) -> str:
        items: list[tuple[str, object]] = [("page", p)]
        if page_size != INDEX_PER_PAGE:
            items.append(("page_size", page_size))
        return escape(f"/factions/{fid}?" + urlencode(items), quote=True)

    size_form = (
        f'<form class="bfilters" method="get" action="/factions/{fid}">'
        '<label>Per page<select name="page_size">'
        + size_option(25) + size_option(50) + size_option(100)
        + '</select></label>'
        f'<button type="submit" class="bf-btn">Show</button></form>'
    )
    projection_line = (
        '<p class="rmeta" style="margin-top:12px">This list is a projection of '
        "the quest’s chosen reputation-reward list, filtered to this faction; "
        "it is not a second source and does not show other factions’ amounts.</p>"
    )
    if total == 0:
        quest_listing = (
            '<p class="empty-note">No reputation rewards recorded for this '
            "faction. Zero is a real zero here, not a failed lookup.</p>"
        )
        quest_meta = ""
        pager = ""
    else:
        if page_rows:
            start = (page - 1) * page_size + 1
            end = start + len(page_rows) - 1
            quest_meta = (f'<p class="rmeta" style="margin-top:12px">Showing '
                          f'<strong>{start}–{end}</strong> of '
                          f'<strong>{total:,}</strong> quests</p>')
        else:
            quest_meta = (f'<p class="rmeta" style="margin-top:12px">'
                          f'<strong>{total:,}</strong> quests; this page is '
                          f'beyond the last record</p>')
        if page_rows:
            headers = ["Quest", "Level", "Zone", "Amount to this faction",
                       "In client", "Conflict", "Giver/Finisher"]
            body_rows = ""
            for r in page_rows:
                title_html = (
                    f'<a href="/quests/{r["id"]}">{escape(r["title"])}</a>'
                    if r["title"] else
                    f'<a href="/quests/{r["id"]}">Quest {r["id"]} (name not resolved)</a>')
                level_html = "—" if r["level"] is None else str(r["level"])
                if r["zone_id"] is None:
                    zone_html = "—"
                elif r["zone_name"]:
                    zone_html = f'{escape(r["zone_name"])} (ID {r["zone_id"]})'
                else:
                    zone_html = f'Zone {r["zone_id"]}'
                amount_html = escape(_rep_fmt_amount(r["amount"]))
                client_html = ("In client export" if r["in_client"] else
                               '<span class="rep-gap">Not in this client export</span>')
                conflict_html = ('<span class="rep-chip">ledger conflict</span>'
                                 if r["conflict"] else "—")
                people_parts = [_rep_people_html(r["givers"], "Giver"),
                                _rep_people_html(r["finishers"], "Finisher")]
                people_html = "<br>".join(p for p in people_parts if p)
                if not people_html:
                    people_html = '<span class="muted">no giver/finisher recorded</span>'
                cells = (
                    td("Quest", title_html)
                    + td("Level", escape(level_html), "num")
                    + td("Zone", zone_html)
                    + td("Amount to this faction", amount_html, "num")
                    + td("In client", client_html)
                    + td("Conflict", conflict_html)
                    + td("Giver/Finisher", people_html)
                )
                body_rows += f"<tr>{cells}</tr>"
            thead = "".join(f'<th scope="col">{escape(h)}</th>' for h in headers)
            quest_listing = (
                f'<div class="rep-tablewrap"><table class="rep-table">'
                f"<thead><tr>{thead}</tr></thead><tbody>{body_rows}</tbody>"
                f"</table></div>")
        else:
            quest_listing = (
                '<p class="empty-note">This page is beyond the last record. '
                f'<a href="{page_href(max(1, pages))}">Go to the last page</a>.</p>')
        pager = ""
        links = ""
        if page > 1:
            links += f'<a class="t" rel="prev" href="{page_href(page - 1)}">‹ Previous</a>'
        if page < pages:
            links += f'<a class="t" rel="next" href="{page_href(page + 1)}">Next ›</a>'
        if links:
            pager = (f'<nav class="pager" aria-label="Faction quest pages">'
                     f'{links}<span class="pmeta">Page {page} of {pages}</span></nav>')

    groups = detail.get("template_groups") or []
    if groups:
        resolved_n = sum(1 for g in groups if g["resolved"])
        group_lines = ""
        for g in groups:
            if g["resolved"]:
                gname = (escape(g["group_name"]) if g["group_name"]
                         else "(name not available)")
                group_lines += (f"<li>FactionGroup "
                                f'<span class="rep-id">{g["faction_group"]}</span>'
                                f" — {gname}</li>")
            else:
                group_lines += (f'<li><span class="rep-id">{g["faction_group"]}</span> '
                                f'<span class="muted">unmapped</span></li>')
        groups_html = (
            f"<p class=\"rmeta\">{resolved_n} resolved, "
            f"{len(groups) - resolved_n} unmapped FactionTemplate row(s) "
            f"for this faction.</p><ul>{group_lines}</ul>")
    else:
        groups_html = '<p class="muted">none recorded</p>'
    items = detail.get("item_links") or []
    if items:
        item_lines = ""
        for it in items:
            if it["name"]:
                item_lines += (f'<li><a href="/items/{it["id"]}">'
                               f'{escape(it["name"])}</a> '
                               f'<span class="rep-id">(ID {it["id"]})</span></li>')
            else:
                item_lines += (f'<li><span class="rep-id">{it["id"]}</span> '
                               f'<span class="muted">(name not available)</span></li>')
        items_html = f"<ul>{item_lines}</ul>"
    else:
        items_html = '<p class="muted">none recorded</p>'

    provenance = (
        '<details class="rep-prov"><summary>Where this came from</summary>'
        f"<p>Identity, template groups, and item links: client <code>Faction</code>, "
        f"<code>FactionTemplate</code>/<code>FactionGroup</code>, and "
        f"<code>ItemSparse.MinFactionID</code> (build {client_build}, locale "
        f"{client_locale}). Reputation rewards: Oracle synthesis "
        f"<code>quests.reputation_rewards</code>, chosen layer world:questie "
        f"(build {questie_build}), rules version {rules}. The client export "
        "stores no quest-keyed faction reward, so every reward list here is "
        "that world-layer synthesis.</p>"
        f"<p>A “ledger conflict” marker means the Oracle ledger records a "
        f"disagreement with the Polestar list (build {polestar_build}) for "
        "that quest. Only the marker and counts are shown here; the other "
        "layer’s values are not. In-client flags check the client "
        "<code>QuestV2</code> table in this export.</p>"
        "</details>"
    )
    return (
        f'<div class="wrap-wide">{crumb}'
        f'<h1 style="margin-top:20px">{name_html}{marker}</h1>'
        f'<p class="rmeta">Faction ID {fid} · client Faction · build '
        f"{client_build} · {client_locale} · reputation rewards "
        f"world:questie {questie_build}</p>"
        f"<section><h2>Details</h2>"
        f'<div class="grid record-grid">{identity}</div></section>'
        f"<section><h2>Reputation summary</h2>{summary}</section>"
        f"<section><h2>Reputation-reward quests</h2>{projection_line}"
        f"{size_form}{quest_meta}{quest_listing}{pager}</section>"
        f"<section><h2>Relations</h2>"
        f"<h3>FactionTemplate groups</h3>{groups_html}"
        f"<h3>Item links</h3>{items_html}</section>"
        f"{provenance}"
        f'<p><a class="t" href="/api/v1/factions/{fid}">JSON</a> · '
        f'<a class="t" href="/api/v1/factions/{fid}/quests">Quest JSON</a></p>'
        "</div>"
    )


def _reputation_html(data: dict | None, params: dict | None = None,
                     page_rows: list | None = None, total: int = 0,
                     pages: int = 0) -> str:
    crumb = ('<div class="crumb"><a href="/">Home</a>'
             '<span class="sep" aria-hidden="true">›</span>Reputation</div>')
    head = f'<div class="wrap-wide">{crumb}<h1 style="margin-top:20px">Reputation</h1>'
    if data is None or params is None:
        return (head + '<p class="empty-note">The reputation index is not available in this '
                "build: its data layer is not wired or not readable here.</p></div>")
    counts = data["counts"]
    view = params["view"]
    tabs = (
        '<div class="tabs" role="navigation" aria-label="Reputation views">'
        f'<a class="tab{" on" if view == "factions" else ""}" href="/reputation">Factions'
        f'<span class="cnt">{counts["factions"]:,}</span></a>'
        f'<a class="tab{" on" if view == "quests" else ""}" href="/reputation?view=quests">Quests'
        f'<span class="cnt">{counts["rep_quests"]:,}</span></a></div>'
    )
    scope = (f'<p class="rmeta" style="margin-top:12px">{counts["factions"]:,} factions in the '
             f'client export; {counts["rep_quests"]:,} quests carry a reputation-reward list '
             "in the Oracle synthesis.</p>")
    questie_build = data.get("questie_build") or "world:questie"
    polestar_build = data.get("polestar_build") or "world:polestar"
    rules = data.get("rules_version") or "unknown"
    client_build = data.get("client_build") or "unknown"
    client_locale = data.get("client_locale") or "unknown"
    provenance = (
        '<details class="rep-prov"><summary>Where this came from</summary>'
        f"<p>Faction rows, template counts, and item links: client <code>Faction</code>, "
        f"<code>FactionTemplate</code>, and <code>ItemSparse</code> (build "
        f"{escape(str(client_build))}, locale {escape(str(client_locale))}). "
        f"Reputation rewards: Oracle synthesis <code>quests.reputation_rewards</code>, "
        f"chosen layer world:questie (build {escape(str(questie_build))}), rules version "
        f"{escape(str(rules))}. The client export stores no quest-keyed faction reward, "
        "so every reward list here is that world-layer synthesis.</p>"
        f"<p>A “ledger conflict” marker means the Oracle ledger records a disagreement "
        f"with the Polestar list (build {escape(str(polestar_build))}) for that quest. "
        "Only the marker and counts are shown here; the other layer’s values are not. "
        "In-client flags check the client <code>QuestV2</code> table in this export.</p>"
        "</details>"
    )

    def option(value: object, label: str, selected: bool) -> str:
        return (f'<option value="{escape(str(value), quote=True)}"'
                f'{" selected" if selected else ""}>{escape(label)}</option>')

    controls = f'<input type="hidden" name="view" value="{view}">'
    if view == "factions":
        controls += (
            f'<label>Search factions<input type="text" name="q" '
            f'value="{escape(params["q"], quote=True)}"></label>'
            f'<label>Parent faction ID<input type="number" name="parent" inputmode="numeric" '
            f'value="{params["parent"] if params["parent"] is not None else ""}"></label>'
            f'<label>At least this many rep quests<input type="number" name="min_rep_quests" '
            f'inputmode="numeric" value="{params["min_rep_quests"] if params["min_rep_quests"] is not None else ""}"></label>'
            '<label>Sort<select name="sort">'
            + option("id", "ID (default)", params["sort"] == "id")
            + option("name", "Name", params["sort"] == "name")
            + option("rep_quests", "Most rep quests", params["sort"] == "rep_quests")
            + "</select></label>"
        )
    else:
        faction_opts = '<option value="">Any faction</option>'
        for f in data["factions"]:
            if f["rep_quest_count"] > 0:
                label = f['name'] or f'Faction {f["id"]}'
                faction_opts += option(
                    f["id"], f"{label} ({f['rep_quest_count']:,} quests)",
                    params["faction"] == f["id"])
        controls += (
            f'<label>Faction<select name="faction">{faction_opts}</select></label>'
            f'<label>Search quests<input type="text" name="q" '
            f'value="{escape(params["q"], quote=True)}"></label>'
            '<label>In client export<select name="in_client">'
            + option("", "Any", params["in_client"] is None)
            + option("1", "In client export", params["in_client"] is True)
            + option("0", "Not in client export", params["in_client"] is False)
            + "</select></label>"
            '<label>Ledger conflict<select name="conflict">'
            + option("", "Any", params["conflict"] is None)
            + option("1", "Ledger conflict", params["conflict"] is True)
            + option("0", "No conflict", params["conflict"] is False)
            + "</select></label>"
            '<label>Sort<select name="sort">'
            + option("id", "ID (default)", params["sort"] == "id")
            + option("level", "Level", params["sort"] == "level")
            + option("title", "Title", params["sort"] == "title")
            + "</select></label>"
        )
    controls += (
        '<label>Per page<select name="page_size">'
        + option("25", "25", params["page_size"] == 25)
        + option("50", "50", params["page_size"] == 50)
        + option("100", "100", params["page_size"] == 100)
        + "</select></label>"
    )
    clear_href = "/reputation" if view == "factions" else "/reputation?view=quests"
    form = (f'<form class="bfilters" method="get" action="/reputation">{controls}'
            f'<button type="submit" class="bf-btn">Filter</button>'
            f'<a class="bf-clear" href="{clear_href}">Clear filters</a></form>')

    label_noun = "factions" if view == "factions" else "quests"
    page_rows = page_rows or []
    if total and page_rows:
        start = (params["page"] - 1) * params["page_size"] + 1
        end = start + len(page_rows) - 1
        meta = (f'<p class="rmeta" style="margin-top:12px">Showing <strong>{start}–{end}</strong> '
                f'of <strong>{total:,}</strong> {label_noun}</p>')
    elif total:
        meta = (f'<p class="rmeta" style="margin-top:12px"><strong>{total:,}</strong> '
                f"{label_noun}; this page is beyond the last record</p>")
    else:
        meta = f'<p class="rmeta" style="margin-top:12px"><strong>0</strong> {label_noun}</p>'

    def td(label: str, content: str, cls: str = "") -> str:
        cls_attr = f' class="{cls}"' if cls else ""
        return (f'<td data-label="{escape(label, quote=True)}"{cls_attr}>{content}</td>')

    if view == "factions":
        headers = ["#", "Faction", "Standing index", "Parent", "Template rows",
                   "Item links", "Rep quests", "Conflicts"]
        body_rows = ""
        for r in page_rows:
            name_html = escape(r["name"]) if r["name"] else f'Faction {r["id"]} (name not available)'
            if r["internal_template"]:
                name_html += ' <span class="rep-internal">internal/template</span>'
            if not r["parent_id"]:
                parent_html = "—"
            elif r["parent_name"]:
                parent_html = f'{escape(r["parent_name"])} (ID {r["parent_id"]})'
            else:
                parent_html = f'Faction {r["parent_id"]} (name not available)'
            standing = "—" if r["reputation_index"] is None else str(r["reputation_index"])
            if r["rep_quest_count"] > 0:
                rep_html = (
                    f'<a href="{escape(_rep_href({**params, "view": "quests", "faction": r["id"], "q": "", "in_client": None, "conflict": None, "sort": "id", "page": 1}, 1), quote=True)}">'
                    f'{r["rep_quest_count"]:,}</a>')
            else:
                rep_html = _rep_zero_cell(0)
            cells = (
                td("#", f'<a class="rep-id" href="/factions/{r["id"]}">{r["id"]}</a>', "num")
                + td("Faction", name_html)
                + td("Standing index", escape(standing), "num")
                + td("Parent", parent_html)
                + td("Template rows", _rep_zero_cell(r["template_rows"]), "num")
                + td("Item links", _rep_zero_cell(r["item_link_rows"]), "num")
                + td("Rep quests", rep_html, "num")
                + td("Conflicts", _rep_zero_cell(r["conflict_quest_count"]), "num")
            )
            body_rows += f"<tr>{cells}</tr>"
    else:
        headers = ["Quest", "Level", "Zone", "Rep", "In client", "Conflict", "Giver/Finisher"]
        body_rows = ""
        for r in page_rows:
            title_html = (f'<a href="/quests/{r["id"]}">{escape(r["title"])}</a>' if r["title"]
                          else f'<a href="/quests/{r["id"]}">Quest {r["id"]} (name not resolved)</a>')
            level_html = "—" if r["level"] is None else str(r["level"])
            if r["zone_id"] is None:
                zone_html = "—"
            elif r["zone_name"]:
                zone_html = f'{escape(r["zone_name"])} (ID {r["zone_id"]})'
            else:
                zone_html = f'Zone {r["zone_id"]}'
            if params["faction"] is not None:
                match = next((e for e in r["reputation_rewards"]
                              if e["faction_id"] == params["faction"]), None)
                if match is None:
                    rep_html = "—"
                elif match["faction_name"]:
                    rep_html = (f'{escape(match["faction_name"])} (ID {match["faction_id"]}): '
                                f'{escape(_rep_fmt_amount(match["amount"]))}')
                else:
                    rep_html = (f'Faction {match["faction_id"]} (name not resolved): '
                                f'{escape(_rep_fmt_amount(match["amount"]))}')
            else:
                n = len(r["reputation_rewards"])
                rep_html = "1 faction" if n == 1 else f"{n} factions"
            client_html = ("In client export" if r["in_client"]
                           else '<span class="rep-gap">Not in this client export</span>')
            conflict_html = ('<span class="rep-chip">ledger conflict</span>' if r["conflict"] else "—")
            people_parts = [_rep_people_html(r["givers"], "Giver"),
                            _rep_people_html(r["finishers"], "Finisher")]
            people_html = "<br>".join(p for p in people_parts if p)
            if not people_html:
                people_html = '<span class="muted">no giver/finisher recorded</span>'
            cells = (
                td("Quest", title_html)
                + td("Level", escape(level_html), "num")
                + td("Zone", zone_html)
                + td("Rep", rep_html)
                + td("In client", client_html)
                + td("Conflict", conflict_html)
                + td("Giver/Finisher", people_html)
            )
            body_rows += f"<tr>{cells}</tr>"

    if body_rows:
        thead = "".join(f'<th scope="col">{escape(h)}</th>' for h in headers)
        listing = (f'<div class="rep-tablewrap"><table class="rep-table">'
                   f"<thead><tr>{thead}</tr></thead><tbody>{body_rows}</tbody></table></div>")
    elif total:
        listing = ('<p class="empty-note">This page is beyond the last record. '
                   f'<a href="{escape(_rep_href(params, max(1, pages)), quote=True)}">Go to the last page</a> '
                   "or clear the filters.</p>")
    elif params["filtered"]:
        listing = ('<p class="empty-note">No records match these filters. '
                   f'<a href="{clear_href}">Clear the filters</a> to see every '
                   f"{label_noun}.</p>")
    else:
        listing = '<p class="empty-note">No records in this index.</p>'

    pager = ""
    if total:
        links = ""
        if params["page"] > 1:
            links += (f'<a class="t" rel="prev" href="{escape(_rep_href(params, params["page"] - 1), quote=True)}">'
                      "‹ Previous</a>")
        if params["page"] < pages:
            links += (f'<a class="t" rel="next" href="{escape(_rep_href(params, params["page"] + 1), quote=True)}">'
                      "Next ›</a>")
        if links:
            pager = (f'<nav class="pager" aria-label="Reputation pages">{links}'
                     f'<span class="pmeta">Page {params["page"]} of {pages}</span></nav>')
    return f"{head}{tabs}{scope}{provenance}{form}{meta}{listing}{pager}</div>"


def _home_html(conn: sqlite3.Connection, world: bool = False, counts: dict | None = None) -> str:
    srchint = (
        "Search covers items, spells, quests, NPCs, and objects by name or ID, or ask a question. "
        "Answers cite the build row they came from — reported, not guessed."
        if world else
        "Search by name or ID, or ask a question. Answers cite the build row they came from — reported, not guessed."
    )
    kinds_html = ""
    if counts is not None:
        cards = ""
        for kind in INDEX_KINDS:
            total = counts.get(kind)
            count_text = (
                f"{total:,} records in this build" if total is not None
                else "not available in this build"
            )
            cards += (
                f'<a class="kindcard" href="/{INDEX_PLURALS[kind]}">'
                f'<span class="kname">{escape(INDEX_LABELS[kind])}</span>'
                f'<span class="kcount">{escape(count_text)}</span></a>'
            )
        kinds_html = (
            '<section class="kinds" aria-label="Browse the reference">'
            '<h2 class="kinds-h">Browse the reference</h2>'
            f'<div class="kindgrid">{cards}</div></section>'
        )
    return f"""
<div class="wrap-home">
<h1 class="hero-h">Don’t search. <em>Ask.</em></h1>
<p class="sub">Or do search — the bar below does both, and always tells you where the answer came from.</p>
<div class="omniwrap"><form class="omni" method="get" action="/search">
<span class="icon" aria-hidden="true">⌕</span>
<input name="q" placeholder="Search, or ask a question…" autocomplete="off" spellcheck="false" aria-label="Search, or ask" role="combobox" aria-expanded="false" aria-haspopup="listbox" aria-autocomplete="list" aria-controls="omnibar-listbox-hero">
<button type="button" class="qclear" aria-label="Clear search" title="Clear search">×</button>
<button type="button" class="mode-pill">SEARCH</button><kbd>/</kbd></form>
<div class="drop" id="omnibar-listbox-hero" role="listbox"></div>
<div class="examples">
<button type="button" class="ex" data-q="thunderfury">thunderfury</button>
<button type="button" class="ex" data-q="worn shortsword">worn shortsword</button>
<button type="button" class="ex q" data-q="what is the item level of Thunderfury?">“what is the item level of Thunderfury?”</button>
<button type="button" class="ex q" data-q="compare Worn Shortsword and Worn Wooden Shield">“compare Worn Shortsword and Worn Wooden Shield”</button>
</div></div>
<p class="srchint" style="text-align:center">{srchint}</p>
{kinds_html}
</div>
"""


def _ask_html(conn: sqlite3.Connection, query: str, world_conn: sqlite3.Connection | None = None, map_art_dir: str = "", oracle_conn: sqlite3.Connection | None = None) -> str:
    form = (
        '<div class="omniwrap" style="margin-top:18px"><form class="omni" method="get" action="/ask">'
        '<span class="icon" aria-hidden="true">⌕</span>'
        f'<input name="q" value="{escape(query, quote=True)}" placeholder="Ask a question…" autocomplete="off" spellcheck="false" aria-label="Ask a question" role="combobox" aria-expanded="false" aria-haspopup="listbox" aria-autocomplete="list" aria-controls="omnibar-listbox-hero">'
        '<button type="button" class="qclear" aria-label="Clear search" title="Clear search">×</button>'
        '<button type="button" class="mode-pill ask">ASK</button><kbd>/</kbd></form>'
        '<div class="drop" id="omnibar-listbox-hero" role="listbox"></div></div>'
    )
    examples = (
        '<div class="examples left">'
        '<button type="button" class="ex q" data-q="what is the item level of Worn Shortsword?">what is the item level of Worn Shortsword?</button>'
        '<button type="button" class="ex q" data-q="does spell 87 exist?">does spell 87 exist?</button>'
        '<button type="button" class="ex q" data-q="compare Worn Shortsword and Worn Wooden Shield">compare Worn Shortsword and Worn Wooden Shield</button>'
        "</div>"
    )
    crumb = '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>Ask</div>'
    head = crumb + "<h1>Ask</h1>" + form
    if not query.strip():
        return (
            f'<div class="wrap-detail">{head}{examples}'
            '<p class="muted" style="margin-top:18px">Ask below and the answer lands here — echoed '
            "question, answer, and where it came from. Each question stands on its own.</p></div>"
        )
    view, raw_view = _ask_projection(conn, query, world_conn, oracle_conn)
    cand_html = ""
    candidates = view.get("candidates") or []
    if candidates:
        rows = ""
        for c in candidates:
            kind = str(c.get("kind") or "item")
            style = _quality_style(c.get("quality_id")) if kind == "item" else ' style="color:#8fb3e8"'
            meta = [f"#{c.get('id')}"]
            if c.get("item_level") is not None:
                meta.append(f"item level {c['item_level']}")
            if c.get("quality"):
                meta.append(f"quality {c['quality']}")
            dep = '<span class="dep">DEPRECATED</span>' if c.get("deprecated") else ""
            name_html = f'<span class="n"{style}>{escape(str(c.get("name") or ""))}</span>'
            if kind in ("item", "spell", "quest", "npc", "object", "dungeon", "zone"):
                row_html = f'<a class="cand" href="/{escape(kind)}s/{int(c["id"])}">{name_html}{dep}<span class="meta">{" · ".join(escape(m) for m in meta)}</span></a>'
            else:
                # Kinds with no record page (route taxi-node candidates)
                # render as plain rows, never as invented links.
                row_html = f'<span class="cand">{name_html}{dep}<span class="meta">{" · ".join(escape(m) for m in meta)}</span></span>'
            rows += row_html
        cand_html = f'<div class="cands">{rows}</div>'
    sugg_html = ""
    suggestions = view.get("suggestions") or []
    if suggestions:
        links = ", ".join(
            f'<a href="/{escape(str(sg.get("kind")))}s/{int(sg["id"])}">{escape(str(sg.get("name") or sg.get("id")))}</a>'
            for sg in suggestions
        )
        sugg_html = f'<div class="missbox">Did you mean: {links}. Suggestions only — not an answer.</div>'
    trace_html = "".join(f'<span class="t">{escape(str(t))}</span>' for t in view.get("trace") or [])
    card = (
        '<div class="card"><div class="qecho">“' + escape(query) + '”</div>'
        + f'<div class="a-main">{escape(str(view.get("main") or ""))}</div>'
        + f'<div class="a-body">{escape(str(view.get("body") or ""))}</div>'
        + cand_html + sugg_html + _ask_view_html(raw_view, map_art_dir)
        + '<details><summary>Where this came from</summary><div class="trace">'
        + trace_html
        + f'</div><p class="muted" style="margin-top:10px">{escape(str(view.get("session_note") or ""))}</p></details>'
        + "</div>"
    )
    return f'<div class="wrap-detail">{head}{examples}{card}</div>'


def _corrections_html(params: dict) -> str:
    kind = params.get("kind", "item")
    if kind not in ("item", "spell"):
        kind = "item"
    ident = params.get("id", "")
    field = params.get("field", "")
    sel_item = " selected" if kind == "item" else ""
    sel_spell = " selected" if kind == "spell" else ""
    return f"""
<div class="wrap-wide">
<div class="crumb"><span>Admin</span><span class="sep" aria-hidden="true">›</span><span>Corrections</span></div>
<h1>Corrections</h1>
<p class="sub left">Structured proposals go in, a human decides, and every decision is appended to an audit log. No value on a record page is ever rewritten in place.</p>
<details><summary>How this works</summary>
<p class="muted" style="margin-top:10px">Every proposal is kept permanently; nothing is overwritten; the export itself is not changed. A reviewer sees each proposal first — nothing on the record page changes on its own.</p>
</details>
<div class="tabs"><a class="tab on" href="/corrections">Propose</a><a class="tab" href="/admin/corrections">Review queue</a></div>
<div class="two-col">
<div class="card fcard">
<h2>Propose a correction</h2>
<p class="hint">One field per proposal. Every submission is recorded with the value it was compared against.</p>
<form method="post" action="/corrections">
<div class="fgrid">
<div class="frow2"><label class="lbl" for="f-kind">Record</label><div class="ctl"><select id="f-kind" name="kind"><option value="item"{sel_item}>Item</option><option value="spell"{sel_spell}>Spell</option></select></div></div>
<div class="frow2"><label class="lbl" for="f-id">Record ID</label><div class="ctl"><input id="f-id" name="id" type="number" min="1" required value="{escape(str(ident), quote=True)}"></div></div>
<div class="frow2"><label class="lbl" for="f-field">Field</label><div class="ctl"><input id="f-field" name="field" required value="{escape(str(field), quote=True)}" placeholder="item: description / spell: description"></div></div>
<div class="frow2"><label class="lbl" for="f-current">Current value <span class="opt">optional</span></label><div class="ctl"><input id="f-current" name="current"></div></div>
<div class="frow2"><label class="lbl" for="f-proposed">Proposed value <span class="req">required</span></label><div class="ctl"><textarea id="f-proposed" name="proposed" required></textarea></div></div>
<div class="frow2"><label class="lbl" for="f-evidence">Source <span class="req">required</span></label><div class="ctl"><textarea id="f-evidence" name="evidence" required placeholder="URL or quote supporting the change"></textarea></div></div>
<div class="frow2"><label class="lbl" for="f-notes">Note <span class="opt">optional</span></label><div class="ctl"><textarea id="f-notes" name="notes"></textarea></div></div>
</div>
<div class="factions"><button class="primary" type="submit">Send for review</button><span class="fhint">Nothing is applied on submit. A reviewer sees it first.</span></div>
</form>
</div>
<aside class="card fcard">
<h2>What happens next</h2>
<div class="steps">
<div class="step"><i>1</i><div><b>Recorded</b>Appended to the audit log with the current value it was compared against.</div></div>
<div class="step"><i>2</i><div><b>Reviewed</b>A human approves or rejects it, always with a written note.</div></div>
<div class="step"><i>3</i><div><b>Applied at export</b>Approved values only reach the site after the next export cycle, with the new provenance attached.</div></div>
</div>
<p class="muted" style="margin-top:16px">The export row is never edited in place, and nothing changes on a record page on its own.</p>
</aside>
</div>
</div>
"""


def _read_audit(audit_path: Path) -> list[dict]:
    if not audit_path.exists():
        return []
    entries: list[dict] = []
    for line in audit_path.read_text(encoding="utf-8").splitlines():
        try:
            entries.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    return entries


def _admin_html(audit_path: Path) -> str:
    entries = _read_audit(audit_path)
    corrections = [e for e in entries if "review" not in e]
    reviews = {e.get("audit_id"): e.get("review", {}) for e in entries if "review" in e}
    if not corrections:
        return "<h1>Corrections</h1><p class=\"muted\">No corrections yet.</p>"

    rows = []
    for e in corrections:
        audit_id = str(e.get("audit_id", "—"))
        review = reviews.get(audit_id, {})
        status = review.get("status", e.get("status", "open"))
        current = "" if e.get("current") is None else str(e.get("current"))
        proposed = "" if e.get("proposed") is None else str(e.get("proposed"))
        rows.append(
            "<tr>"
            f"<td>{escape(audit_id)}</td>"
            f"<td>{escape(str(e.get('kind', '—')))} {escape(str(e.get('id', '—')))} / {escape(str(e.get('field', '—')))}</td>"
            f"<td>{escape(current or '—')} → {escape(proposed or '—')}</td>"
            f"<td>{escape(status)}</td>"
            f"<td>{escape(str(e.get('evidence', '—')))}</td>"
            "<td>"
            f"<form method=\"post\" action=\"/admin/corrections/{escape(audit_id)}/review\" class=\"inline\">"
            f"<input type=\"hidden\" name=\"audit_id\" value=\"{escape(audit_id)}\">"
            "<select name=\"status\"><option value=\"approved\">approved</option>"
            "<option value=\"rejected\">rejected</option></select>"
            "<input name=\"note\" placeholder=\"note\"><button>Apply</button></form>"
            "</td>"
            "</tr>"
        )
    return (
        "<h1>Corrections</h1>"
        f"<p class=\"muted\">{len(corrections)} correction(s); latest review status shown. "
        "Audit entries are append-only.</p>"
        "<table><tr><th>Audit ID</th><th>Record / field</th><th>Current → proposed</th>"
        "<th>Status</th><th>Evidence</th><th>Review</th></tr>"
        + "".join(rows)
        + "</table>"
    )


_ASK_FIELD_LABELS = {
    "name": "Name",
    "title": "Title",
    "level": "Level",
    "zone_name": "Zone",
    "objective_text": "Objectives",
    "givers": "Givers",
    "finishers": "Finishers",
    "gives_quests": "Gives quests",
    "finishes_quests": "Finishes quests",
    "linked_quests": "Linked quests",
    "related_quests": "Related quests",
    "item_level": "Item level",
    "required_level": "Required level",
    "quality_id": "Quality ID",
    "inventory_type": "Inventory type",
    "class_id": "Class ID",
    "subclass_id": "Subclass ID",
    "material": "Material",
    "icon_id": "Icon ID",
    "description": "Description",
    "subtext": "Subtext",
    "aura_description": "Aura description",
}


def _ask_label(field: str) -> str:
    return _ASK_FIELD_LABELS.get(field, field.replace("_", " ").capitalize())


def _ask_value(value: object) -> str:
    if value is None:
        return "not available"
    if value == "":
        return "(empty)"
    return str(value)


_CLAIM_TEXT_FIELDS = ("subtext", "description", "aura_description", "objective_text")


def _claim_label(field: str) -> str:
    """Lower-case field label for a sentence ("Item level" -> "item level")."""
    return _ask_label(field).lower().replace(" id", "")


def _claim_value(field: str, value: object) -> str:
    if field == "quality_id":
        quality = ask_engine.quality_name(value)
        return quality if quality else f"id {value}"
    if isinstance(value, dict):
        # givers/finishers: {"npcs": [{id,name}], "objects": [...], "items": [...]}
        names: list[str] = []
        for entries in value.values():
            if not isinstance(entries, list):
                continue
            for entry in entries:
                if isinstance(entry, dict):
                    name = entry.get("name") or entry.get("title")
                    if name:
                        names.append(str(name))
                elif entry not in (None, ""):
                    names.append(str(entry))
        return ", ".join(names) if names else "none"
    if isinstance(value, list):
        names = []
        for entry in value:
            if isinstance(entry, dict):
                name = entry.get("title") or entry.get("name")
                if name:
                    names.append(str(name))
            elif entry not in (None, ""):
                names.append(str(entry))
        return ", ".join(names) if names else "none"
    return str(value)


def _claim_clause(text: str) -> str:
    """Collapse engine text to one clause: newlines become commas, no runs of space."""
    lines = [line.strip() for line in str(text).replace("\r", "\n").split("\n") if line.strip()]
    return re.sub(r"\s+", " ", ", ".join(lines)).strip()


def _ask_claim(conn: sqlite3.Connection, result: dict) -> str | None:
    """One human sentence for a text or multi-field answer, else None.

    Internal field names, the literal `(empty)` and raw `$sN` placeholders never
    reach the headline: text fields are printed as sentences (newlines become
    commas), resolvable spell effect values are substituted, duplicate sentences
    across fields are printed once, and a value that cannot be resolved is named
    as unresolved instead of invented. A single numeric field keeps the existing
    `Item level 100` headline, which is already plain.
    """
    entity = result.get("entity") or {}
    fields = result.get("fields") or {}
    if len(fields) <= 1 and not any(field in _CLAIM_TEXT_FIELDS for field in fields):
        return None
    kind = entity.get("kind") or "record"
    name = entity.get("name") or fields.get("name") or f"{kind} {entity.get('id')}"
    effect_values: dict[str, str] = {}
    if kind == "spell" and entity.get("id") is not None:
        effect_values = ask_engine.spell_effect_values(conn, int(entity["id"]))

    clauses: list[str] = []
    seen: set[str] = set()
    missing: list[str] = []
    empty: list[str] = []
    for field, value in fields.items():
        if field == "name":
            continue
        if value is None:
            missing.append(_claim_label(field))
            continue
        if isinstance(value, str) and not value.strip():
            empty.append(_claim_label(field))
            continue
        if field in _CLAIM_TEXT_FIELDS:
            text, unresolved = ask_engine.render_placeholders(value, effect_values)
            clause = _claim_clause(text)
            if unresolved:
                tokens = ", ".join(dict.fromkeys(unresolved))
                clause += f" (unresolved: {tokens})"
            key = clause.casefold()
            if key in seen:
                continue
            seen.add(key)
            clauses.append(clause)
            continue
        clauses.append(f"{_claim_label(field)} {_claim_value(field, value)}")

    if missing:
        clauses.append(f"{', '.join(missing)} not present in this build")
    if clauses:
        return f"{name} — {', '.join(clauses)}"
    if empty:
        return f"{name} — {', '.join(empty)} present but empty in this build"
    return f"{name} — no content for the requested fields in this build"


def _ask_candidate_rows(result: dict) -> list[dict]:
    """Compact disambiguation rows: name, item level, quality, link target.

    The engine already returns candidates non-DEPRECATED first; these rows carry
    the fields a client needs to render a linked row (`kind` + `id`) without a
    second fetch.
    """
    rows = []
    for candidate in result.get("candidates") or []:
        fields = candidate.get("fields") or {}
        kind = candidate.get("kind") or "item"
        quality_id = fields.get("quality_id")
        quality_id = quality_id if isinstance(quality_id, int) else None
        rows.append(
            {
                "kind": kind,
                "id": candidate.get("id"),
                "name": fields.get("name") or fields.get("title") or candidate.get("name") or f"{kind} {candidate.get('id')}",
                "item_level": fields.get("item_level"),
                "quality_id": quality_id,
                "quality": ask_engine.quality_name(quality_id),
                "deprecated": ask_engine.is_deprecated_name(fields.get("name") or fields.get("title")),
            }
        )
    return rows


def _ask_build(meta: dict[str, str]) -> tuple[dict, dict, object]:
    build = {
        "version": meta.get("build_version"),
        "build_key": meta.get("build_key") or None,
        "locale": meta.get("locale"),
        "source": meta.get("source"),
    }
    hotfix = {
        "status": meta.get("dbcache_status") or "missing",
        "dbcache_sha256": meta.get("dbcache_sha256") or None,
    }
    return build, hotfix, meta.get("exported_at")


def _ask_fact_view(conn: sqlite3.Connection, result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    entity = result.get("entity") or {}
    kind = entity.get("kind") or "record"
    ident = entity.get("id")
    name = entity.get("name") or f"{kind} {ident}"
    fields = result.get("fields") or {}
    notable = [(field, value) for field, value in fields.items() if field != "name"]
    main = _ask_claim(conn, result) or (
        "; ".join(f"{_ask_label(f)} {_ask_value(v)}" for f, v in notable) or name
    )

    sentence = f"{name} — {kind} {ident}."
    if result.get("status") == "partial":
        missing = result.get("missing") or []
        empty_text = result.get("empty_text") or []
        if missing:
            sentence += f" Not present in this build: {', '.join(missing)}."
        if empty_text:
            sentence += f" Present but empty: {', '.join(empty_text)}."

    trace = [f"{kind} · {ident}"]
    world = result.get("world")
    if isinstance(world, dict) and world.get("target_build"):
        trace.append(f"world · {world['target_build']}")
    for field, prov in (result.get("provenance") or {}).items():
        source = prov.get("source") if isinstance(prov, dict) else None
        trace.append(f"field · {field} ← {source or 'unknown'}")
    for gap in result.get("gaps") or []:
        trace.append(f"gap · {gap}")
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    return main, sentence, trace


def _ask_compare_value(field: str, value: object) -> str:
    """Field value in the compare body; enum ids are decoded, never dropped."""
    if field == "quality_id" and isinstance(value, int) and not isinstance(value, bool):
        quality = ask_engine.quality_name(value)
        if quality:
            return f"{quality} ({value})"
    return _ask_value(value)


def _ask_compare_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    entities = result.get("entities") or []
    names = [e.get("name") or f"{e.get('kind')} {e.get('id')}" for e in entities]
    comparison = result.get("comparison") or []
    fields = result.get("fields") or []
    if len(entities) == 2 and len(comparison) == 2:
        main = f"Compare {names[0]} vs {names[1]}"
        pairs = [
            f"{_claim_label(f).capitalize()}: "
            f"{_ask_compare_value(f, comparison[0].get(f))} vs {_ask_compare_value(f, comparison[1].get(f))}"
            for f in fields
        ]
        body = "; ".join(pairs) or main
        differing = result.get("differing_fields") or []
        if differing:
            body += f". Differing fields: {', '.join(differing)}."
        missing_by_side = result.get("missing_by_side") or []
        notes = []
        for label, side_missing in zip(("Left", "Right"), missing_by_side):
            if side_missing:
                notes.append(f"{label} missing: {', '.join(side_missing)}")
        if notes:
            body += " " + "; ".join(notes) + "."
    else:
        main = "Compare"
        body = "The comparison could not be resolved to two items."

    trace = [f"{e.get('kind')} · {e.get('id')}" for e in entities]
    for prov in result.get("provenance") or []:
        if isinstance(prov, dict):
            for field, p in prov.items():
                source = p.get("source") if isinstance(p, dict) else None
                trace.append(f"field · {field} ← {source or 'unknown'}")
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    return main, body, trace


def _ask_not_found_view(result: dict, query: str, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    version = build.get("version") or "this build"
    noun = {
        "quest.fact": "quest",
        "npc.fact": "NPC",
        "object.fact": "object",
    }.get(result.get("intent"), "item or spell")
    main = f"No match in build {version}"
    body = f'No {noun} matched "{query}" in build {version}. Reported, not guessed.'
    trace = [f"query · {query}", f"build · {version}", f"hotfix · {hotfix.get('status')}"]
    suggestions = result.get("suggestions") or []
    if suggestions:
        labels = []
        for s in suggestions:
            label = s.get('name') or f"{s.get('kind')} {s.get('id')}"
            labels.append(f"{label} ({s.get('kind')} {s.get('id')})")
        body += f" Did you mean: {'; '.join(labels)}. Suggestions only — not an answer."
        trace += [
            f"suggestion · {s.get('kind')} {s.get('id')} — {s.get('name')}" for s in suggestions
        ]
    if result.get("reason"):
        trace.append(f"reason · {result['reason']}")
    return main, body, trace


def _ask_ambiguous_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    rows = _ask_candidate_rows(result)
    version = build.get("version") or "this build"
    main = f"{len(rows)} possible matches"
    labels = []
    for row in rows:
        details = [f"#{row['id']}"]
        if row.get("item_level") is not None:
            details.append(f"item level {row['item_level']}")
        if row.get("quality"):
            details.append(f"quality {row['quality']}")
        elif row.get("quality_id") is not None:
            details.append(f"quality id {row['quality_id']}")
        if row.get("deprecated"):
            details.append("DEPRECATED")
        labels.append(f"{row['name']} ({', '.join(details)})")
    if labels:
        body = "Ambiguous name; candidates: " + "; ".join(labels) + f". In build {version}."
    else:
        body = f"Ambiguous name; no candidate details in build {version}."
    if any(row.get("deprecated") for row in rows):
        body += " DEPRECATED records are superseded rows and are listed last."
    trace = [f"candidate · {label}" for label in labels]
    trace.append(f"build · {version}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    return main, body, trace


def _ask_rank_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    rank = result.get("rank") or {}
    rows = rank.get("rows") or []
    trace = [f"rank · {rank.get('metric_label') or rank.get('metric')}"]
    if rank.get("filters"):
        trace.append(f"filters · {rank['filters']}")
    trace.append(f"total · {rank.get('total_matching')} matching, cap {rank.get('cap')}")
    if rank.get("tied_at_boundary"):
        trace.append("tie · more records share the last shown item level")
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    if not rows:
        return (
            "No matches",
            "No items match those filters in this build. Reported, not guessed.",
            trace,
        )
    top = rows[0]
    main = f"Top item level: {top.get('name')}"
    entries = [
        f"{row.get('rank')}. {row.get('name')} (item level {row.get('item_level')}, required level {row.get('required_level')})"
        for row in rows
    ]
    body = (
        f"Highest item level first, ties by ID, showing {len(rows)} of {rank.get('total_matching')} matches. "
        + "; ".join(entries)
        + "."
    )
    if rank.get("tied_at_boundary"):
        body += " More records tie at the last shown item level."
    return main, body, trace


def _ask_clarify_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    reason = result.get("reason")
    main = "More detail needed"
    body = "The query could not be answered as asked; rephrase with a clearer entity or comparison."
    trace = [f"build · {build.get('version')}", f"hotfix · {hotfix.get('status')}"]
    if reason:
        body += f" Reason: {reason}."
        trace.append(f"reason · {reason}")
    return main, body, trace



def _ask_envelope_view(status: object, view: object) -> dict | None:
    """HTTP `view` envelope (ASK-GRAPHICS-BRIEF §1.1): present only when the
    status is `answered`/`partial`, else null. Shared fields are filled from
    the kind's cap so every view kind carries the same envelope; existing
    values are never overwritten. The engine's internal view is untouched
    (eval/CLI still read area candidates and suggestions from it)."""
    if status not in ("answered", "partial") or not isinstance(view, dict):
        return None
    out = dict(view)
    cap = out.get("cap") or ask_engine.VIEW_CAPS.get(str(out.get("kind") or ""))
    if cap is not None:
        out.setdefault("cap", cap)
    out.setdefault("alt", "")
    total = out.get("total_matching")
    out.setdefault(
        "truncated",
        bool(isinstance(total, int) and cap is not None and total > cap),
    )
    out.setdefault("rows", [])
    out.setdefault("gaps", [])
    out.setdefault("provenance", [])
    return out


def _ask_view_html(view: object, map_art_dir: str = "") -> str:
    """SSR dispatch for typed ask views (brief §3.1): render by `kind`
    beside the existing area renderer. Unknown kinds render nothing — a
    miss never shows a graphic."""
    if not isinstance(view, dict):
        return ""
    if view.get("kind") == "area":
        return _ask_area_html(view)
    if view.get("kind") == "route":
        return _ask_route_html(view, map_art_dir)
    if view.get("kind") == "chain":
        return _ask_chain_html(view)
    if view.get("kind") == "map":
        return _ask_map_html(view, map_art_dir)
    if view.get("kind") == "rare":
        return _ask_rare_html(view)
    return ""


def _route_has_art(map_art_dir: str, uimap_id: object) -> bool:
    if not map_art_dir or uimap_id is None:
        return False
    root = Path(map_art_dir)
    return any(
        candidate.is_file()
        for candidate in (
            root / "zone" / "art" / f"{uimap_id}.png",
            root / "zone" / f"{uimap_id}.png",
            root / f"{uimap_id}.png",
        )
    )


def _ask_route_html(view: dict, map_art_dir: str = "") -> str:
    """Server-rendered flight route: SVG line on the continent map (or an
    honest schematic grid when the sidecar art is not served) + the leg
    table. Pure SSR — the figure stands with JS off, every value escaped,
    gaps named rather than filled in."""
    if not isinstance(view, dict) or view.get("kind") != "route":
        return ""
    uimap = view.get("uimap") or {}
    art = uimap.get("art") or {}
    try:
        layer_w = int(art.get("width") or 1002)
        layer_h = int(art.get("height") or 668)
    except (TypeError, ValueError):
        layer_w, layer_h = 1002, 668
    alt_text = str(view.get("alt") or "Flight route")
    frm, to = view.get("from") or {}, view.get("to") or {}

    def px(point: dict) -> tuple[float, float]:
        return (float(point.get("x") or 0) / 100.0 * layer_w,
                float(point.get("y") or 0) / 100.0 * layer_h)

    def label_x(x: float) -> float:
        return min(max(x, 70.0), layer_w - 70.0)

    polylines = ""
    for leg in view.get("legs") or []:
        pts = []
        for pt in leg.get("points") or []:
            try:
                px_x, px_y = float(pt[0]) / 100.0 * layer_w, float(pt[1]) / 100.0 * layer_h
            except (TypeError, ValueError, IndexError):
                continue
            pts.append(f"{px_x:.1f},{px_y:.1f}")
        if len(pts) >= 2:
            polylines += (
                f'<polyline points="{" ".join(pts)}" fill="none" stroke="#101418" '
                f'stroke-width="10" stroke-linejoin="round" stroke-linecap="round"/>'
                f'<polyline points="{" ".join(pts)}" fill="none" stroke="#f2c14e" '
                f'stroke-width="5" stroke-linejoin="round" stroke-linecap="round"/>'
            )
    fx, fy = px(frm)
    tx, ty = px(to)
    markers = (
        f'<g><title>{escape(str(frm.get("name") or ""))} — flight start</title>'
        f'<circle cx="{fx:.1f}" cy="{fy:.1f}" r="26" fill="#2fbf71" stroke="#101418" stroke-width="5"/>'
        f'<text x="{label_x(fx):.1f}" y="{min(fy + 64.0, layer_h - 10.0):.1f}" text-anchor="middle" font-size="22" font-weight="700" fill="#ffffff" stroke="#101418" stroke-width="5" paint-order="stroke" stroke-linejoin="round">{escape(str(frm.get("name") or "From"))}</text></g>'
        f'<g><title>{escape(str(to.get("name") or ""))} — flight destination</title>'
        f'<polygon points="{tx:.1f},{ty - 28:.1f} {tx + 28:.1f},{ty:.1f} {tx:.1f},{ty + 28:.1f} {tx - 28:.1f},{ty:.1f}" fill="#e06c75" stroke="#101418" stroke-width="5"/>'
        f'<text x="{label_x(tx):.1f}" y="{max(ty - 36.0, 44.0):.1f}" text-anchor="middle" font-size="22" font-weight="700" fill="#ffffff" stroke="#101418" stroke-width="5" paint-order="stroke" stroke-linejoin="round">{escape(str(to.get("name") or "To"))}</text></g>'
    )
    uimap_id = uimap.get("id")
    if _route_has_art(map_art_dir, uimap_id):
        frame_inner = (
            f'<img src="/map-art/{int(uimap_id)}.png" alt="" loading="lazy" decoding="async">'
            f'<svg class="route-svg" viewBox="0 0 {layer_w} {layer_h}" preserveAspectRatio="xMidYMid meet" '
            f'role="img" aria-label="{escape(alt_text, quote=True)}">{polylines}{markers}</svg>'
        )
        caption = (
            f"Map art: client {escape(str(art.get('build') or 'unknown build'))} "
            f"(display-only, UiMap {escape(str(uimap_id))})."
        )
    else:
        grid = ""
        for tick in range(0, 101, 25):
            gx, gy = tick / 100.0 * layer_w, tick / 100.0 * layer_h
            grid += (
                f'<line x1="{gx:.1f}" y1="0" x2="{gx:.1f}" y2="{layer_h}" stroke="#3a4249"/>'
                f'<line x1="0" y1="{gy:.1f}" x2="{layer_w}" y2="{gy:.1f}" stroke="#3a4249"/>'
            )
        frame_inner = (
            f'<svg class="route-svg" style="position:relative" viewBox="0 0 {layer_w} {layer_h}" '
            f'preserveAspectRatio="xMidYMid meet" role="img" aria-label="{escape(alt_text, quote=True)}">'
            f'<rect x="0" y="0" width="{layer_w}" height="{layer_h}" fill="#181c20"/>{grid}{polylines}{markers}</svg>'
        )
        caption = (
            f"Map art unavailable for UiMap {escape(str(uimap_id))} — schematic "
            "grid, not client art. The route line and endpoints are client "
            "taxi data projected onto the UiMap frame."
        )
    parts = [
        '<div class="route-map">'
        f'<div class="route-map-frame" style="aspect-ratio:{layer_w}/{layer_h}">{frame_inner}</div>'
        f'<p class="route-cap">{caption}</p></div>'
    ]
    rows = view.get("rows") or []
    if rows:
        trs = ""
        for r in rows:
            def cell(value: object) -> str:
                return escape(str(value)) if value is not None else "not recorded"
            trs += (
                f'<tr><td>{cell(r.get("leg"))}</td>'
                f'<td>{cell(r.get("from"))} → {cell(r.get("to"))}</td>'
                f'<td>Path {cell(r.get("path_id"))} · cost {cell(r.get("cost"))} · '
                f'{cell(r.get("node_count"))} path nodes · '
                f'length {cell(r.get("length_yards_3d"))} yards (3D)</td></tr>'
            )
        total = view.get("total_matching")
        cap_note = f"Showing {len(rows)} of {total} legs." if total is not None else f"{len(rows)} legs."
        parts.append(
            '<div class="route-tablewrap"><table class="route-table">'
            f'<caption>{escape(cap_note)} Cost is currency, not time; '
            'no flight time is recorded in the client tables.</caption>'
            '<thead><tr><th>Leg</th><th>Route</th><th>Path details</th></tr></thead>'
            f"<tbody>{trs}</tbody></table></div>"
        )
    gaps = view.get("gaps") or []
    if gaps:
        labels = {
            "flight_time_unavailable": "no flight time recorded in the client tables",
            "cost_is_currency": "cost is currency, not time",
        }
        notes = []
        for gap in gaps:
            label = labels.get(str(gap.get("code")), str(gap.get("code")))
            count = gap.get("count")
            notes.append(f"{label} ({count})" if count is not None else label)
        parts.append(f'<p class="area-gaps">Gaps: {escape("; ".join(notes))}.</p>')
    return "".join(parts)


def _ask_map_html(view: dict, map_art_dir: str = "") -> str:
    """Server-rendered locate map: zone pins on the UiMap art (or an honest
    schematic grid when the sidecar art is not served, decision row 5)
    plus the same pins as a table / stacked list. Pure SSR — the figure
    stands with JS off, every value escaped, pin shape carries the role
    (never colour alone), and a zero-data layer is present as an empty
    chip, never drawn as populated."""
    if not isinstance(view, dict) or view.get("kind") != "map":
        return ""
    zone = view.get("zone") or {}
    layers = [lay for lay in (view.get("layers") or []) if isinstance(lay, dict)]
    if not isinstance(zone, dict) or not zone.get("uimap_id") or not layers:
        return ""
    art = zone.get("art") or {}
    try:
        layer_w = int(art.get("width") or 1002)
        layer_h = int(art.get("height") or 668)
    except (TypeError, ValueError):
        layer_w, layer_h = 1002, 668
    alt_text = str(view.get("alt") or "Map pins")
    uimap_id = zone.get("uimap_id")
    rows = [r for r in (view.get("rows") or []) if isinstance(r, dict)]

    def pin_href(row: dict) -> str | None:
        kind, ident = row.get("kind"), row.get("id")
        if kind == "npc" and isinstance(ident, int):
            return f"/npcs/{ident}"
        if kind == "object" and isinstance(ident, int):
            return f"/objects/{ident}"
        return None

    def pin_shape(layer_kind: str, role: str, x: float, y: float) -> str:
        stroke = 'stroke="#101418" stroke-width="5"'
        hit = f'<circle cx="{x:.1f}" cy="{y:.1f}" r="34" fill="transparent"/>'
        if layer_kind == "flight":
            shape = (f'<polygon points="{x:.1f},{y - 24:.1f} {x + 24:.1f},{y:.1f} '
                     f'{x:.1f},{y + 24:.1f} {x - 24:.1f},{y:.1f}" fill="#7cc7ff" {stroke}/>'
                     f'<circle cx="{x:.1f}" cy="{y:.1f}" r="6" fill="#101418"/>')
        elif role == "finisher":
            shape = (f'<polygon points="{x:.1f},{y - 24:.1f} {x + 24:.1f},{y:.1f} '
                     f'{x:.1f},{y + 24:.1f} {x - 24:.1f},{y:.1f}" fill="#f2c14e" {stroke}/>')
        elif role == "target":
            shape = (f'<polygon points="{x:.1f},{y - 26:.1f} {x + 24:.1f},{y + 20:.1f} '
                     f'{x - 24:.1f},{y + 20:.1f}" fill="#e06c75" {stroke}/>')
        else:
            shape = f'<circle cx="{x:.1f}" cy="{y:.1f}" r="20" fill="#2fbf71" {stroke}/>'
        return hit + shape

    pins_svg = ""
    # Draw objective-target pins first so giver/finisher pins stay visible
    # where spawns cluster on the same spot; rows stay in view order.
    layer_offsets = []
    _cursor = 0
    for lay in layers:
        layer_offsets.append(_cursor)
        _cursor += len(lay.get("points") or [])
    draw_order = sorted(
        range(len(layers)),
        key=lambda i: 0 if (layers[i].get("roles") or []) == ["target"] else 1)
    for li in draw_order:
        lay = layers[li]
        row_cursor = layer_offsets[li]
        for point in lay.get("points") or []:
            row = rows[row_cursor] if row_cursor < len(rows) else {}
            row_cursor += 1
            try:
                px_x = float(point.get("x")) / 100.0 * layer_w
                px_y = float(point.get("y")) / 100.0 * layer_h
            except (TypeError, ValueError, AttributeError):
                continue
            roles = row.get("roles") or ([row.get("role")] if row.get("role") else [])
            role = str(roles[0]) if roles else ""
            title = escape(f"{row.get('label') or 'pin'}: {', '.join(str(r) for r in roles) or lay.get('label') or 'pin'}")
            shape = pin_shape(str(lay.get("kind") or ""), role, px_x, px_y)
            href = pin_href(row)
            if href:
                pins_svg += (f'<a class="locate-pin" href="{href}">'
                             f'<title>{title}</title>{shape}</a>')
            else:
                pins_svg += f'<g class="locate-pin"><title>{title}</title>{shape}</g>'

    def precision_word(precision: object) -> str:
        return "approximate" if precision == "approx" else "client precision"

    approx_any = any(lay.get("precision") == "approx" for lay in layers)
    if _route_has_art(map_art_dir, uimap_id):
        frame_inner = (
            f'<img src="/map-art/{int(uimap_id)}.png" alt="" loading="lazy" decoding="async">'
            f'<svg class="locate-svg" viewBox="0 0 {layer_w} {layer_h}" preserveAspectRatio="xMidYMid meet" '
            f'role="img" aria-label="{escape(alt_text, quote=True)}">{pins_svg}</svg>'
        )
        caption = (
            f"Map art: client {escape(str(art.get('build') or 'unknown build'))} "
            f"(display-only, UiMap {escape(str(uimap_id))})."
        )
    else:
        grid = ""
        for tick in range(0, 101, 25):
            gx, gy = tick / 100.0 * layer_w, tick / 100.0 * layer_h
            grid += (
                f'<line x1="{gx:.1f}" y1="0" x2="{gx:.1f}" y2="{layer_h}" stroke="#3a4249"/>'
                f'<line x1="0" y1="{gy:.1f}" x2="{layer_w}" y2="{gy:.1f}" stroke="#3a4249"/>'
            )
        frame_inner = (
            f'<svg class="locate-svg" style="position:relative" viewBox="0 0 {layer_w} {layer_h}" '
            f'preserveAspectRatio="xMidYMid meet" role="img" aria-label="{escape(alt_text, quote=True)}">'
            f'<rect x="0" y="0" width="{layer_w}" height="{layer_h}" fill="#181c20"/>{grid}{pins_svg}</svg>'
        )
        caption = (
            f"Map art unavailable for UiMap {escape(str(uimap_id))} — schematic "
            "grid, not client art."
            + (" Questie spawn pins are approximate zone percentages plotted "
               "on the UiMap frame." if approx_any else
               " Pins are client taxi data plotted on the UiMap frame.")
        )

    chips = ""
    for lay in layers:
        total_l, shown_l = lay.get("total"), lay.get("shown")
        count_note = ("none in table" if not total_l else
                      f"{shown_l} of {total_l} pins")
        chip_label = lay.get('label') or lay.get('id')
        if not total_l:
            ent = lay.get("entity") or {}
            if ent.get("kind") and ent.get("id") is not None:
                chip_label = f"{chip_label} ({ent['kind']} {ent['id']})"
        chip_text = (f"{chip_label}: "
                     f"{lay.get('provenance') or 'not recorded'} · "
                     f"{precision_word(lay.get('precision'))} · {count_note}")
        chips += f'<span class="locate-chip">{escape(chip_text)}</span>'
    parts = [
        '<div class="locate-map">'
        f'<div class="locate-map-frame" style="aspect-ratio:{layer_w}/{layer_h}">{frame_inner}</div>'
        f'<p class="locate-cap">{caption}</p>'
        f'<div class="locate-chips">{chips}</div></div>'
    ]

    def row_label(row: dict) -> str:
        label = escape(str(row.get("label") or f"{row.get('kind')} {row.get('id')}"))
        href = pin_href(row)
        return f'<a href="{href}">{label}</a>' if href else label

    def row_text(row: dict) -> str:
        roles = row.get("roles") or ([row.get("role")] if row.get("role") else [])
        role_text = ", ".join(str(r) for r in roles) or "pin"
        return (
            f"{row_label(row)} ({escape(role_text)}): zone "
            f"{escape(str(row.get('zone')))}, x {escape(str(row.get('x')))}, "
            f"y {escape(str(row.get('y')))} (zone percent), "
            f"{escape(precision_word(row.get('precision')))} · "
            f"{escape(str(row.get('source') or 'not recorded'))}"
        )

    if rows:
        trs = ""
        for r in rows:
            roles = r.get("roles") or ([r.get("role")] if r.get("role") else [])
            try:
                x_disp, y_disp = f"{float(r.get('x')):.2f}", f"{float(r.get('y')):.2f}"
            except (TypeError, ValueError):
                x_disp, y_disp = "not recorded", "not recorded"
            trs += (
                f"<tr><td>{row_label(r)}</td>"
                f"<td>{escape(', '.join(str(x) for x in roles) or 'pin')}</td>"
                f"<td>{escape(str(r.get('zone')))}</td>"
                f"<td>{x_disp}</td><td>{y_disp}</td>"
                f"<td>{escape(precision_word(r.get('precision')))} · "
                f"{escape(str(r.get('source') or 'not recorded'))}</td></tr>"
            )
        total = view.get("total_matching")
        cap_note = (f"Showing {len(rows)} of {total} pins."
                    if total is not None and total != len(rows)
                    else f"{len(rows)} pin{'s' if len(rows) != 1 else ''}.")
        cap_note += " Coordinates are zone percent, not yards."
        if approx_any:
            cap_note += " Questie pins are approximate."
        parts.append(
            '<div class="locate-tablewrap"><table class="locate-table">'
            f'<caption>{escape(cap_note)}</caption>'
            '<thead><tr><th>Pin</th><th>Role</th><th>Spawn zone</th>'
            '<th>X %</th><th>Y %</th><th>Precision</th></tr></thead>'
            f"<tbody>{trs}</tbody></table></div>"
        )
        items = "".join(f"<li>{row_text(r)}</li>" for r in rows)
        parts.append(f'<ol class="locate-list">{items}</ol>')
    else:
        parts.append('<p class="locate-cap">No pins drawn for this record.</p>')

    gaps = view.get("gaps") or []
    if gaps:
        notes = []
        for gap in gaps:
            code = str(gap.get("code"))
            count = gap.get("count")
            if code == "target_npc_missing":
                missing = [
                    lay for lay in layers
                    if "target" in (lay.get("roles") or []) and not lay.get("total")
                ]
                if missing:
                    for lay in missing:
                        ent = lay.get("entity") or {}
                        notes.append(
                            f"Target {ent.get('kind')} {ent.get('id')} is not in "
                            "the world layer; no pin drawn")
                else:
                    notes.append(f"target not in the world layer ({count})")
                continue
            labels = {
                "quest_objectives_missing":
                    "no objectives recorded in the world layer for this quest",
                "map_no_spawn_points":
                    "no spawn points in the world layer for this record",
                "map_no_flight_master":
                    "no flight master in the client TaxiNodes table for this zone",
                "map_zone_not_found":
                    "spawn zone is not in the client map tables",
            }
            label = labels.get(code, code.replace("_", " "))
            notes.append(f"{label} ({count})" if count is not None else label)
        parts.append(f'<p class="area-gaps">Gaps: {escape("; ".join(notes))}.</p>')
    return "".join(parts)


def _ask_chain_html(view: dict) -> str:
    """Server-rendered quest chain: a layered SVG DAG (solid next-in-chain
    links, dashed breadcrumbs/back-edges) plus the same nodes as a table
    on wide screens and a stacked ordered list at <=520px. Pure SSR — the
    figure stands with JS off, every value escaped, the focus quest
    marked by shape and label, never by colour alone."""
    if not isinstance(view, dict) or view.get("kind") != "chain":
        return ""
    alt_text = str(view.get("alt") or "Quest chain")
    nodes = [n for n in (view.get("nodes") or []) if isinstance(n, dict)]
    if not nodes:
        return ""
    edges = [e for e in (view.get("edges") or []) if isinstance(e, dict)]
    focus = view.get("focus_quest") or {}
    focus_id = focus.get("id")

    # Visual layout wraps the layered order into rows of at most 4 boxes so
    # a long linear chain stays readable when the SVG scales to the card;
    # the data `col`/`row` layers are unchanged. The table/list below
    # carries the full text at every width.
    ordered = sorted(
        nodes,
        key=lambda n: (int(n.get("col") or 0), int(n.get("row") or 0),
                       int(n.get("id") or 0)),
    )
    vcols = min(4, len(ordered)) or 1
    vpos: dict[object, tuple[int, int, int]] = {}
    for i, node in enumerate(ordered):
        vpos[node.get("id")] = (i % vcols, i // vcols, i)
    vrows = (len(ordered) + vcols - 1) // vcols or 1
    box_w, box_h, gap_x, gap_y, pad = 176, 36, 34, 22, 12
    width = pad * 2 + vcols * box_w + max(0, vcols - 1) * gap_x
    height = pad * 2 + vrows * box_h + max(0, vrows - 1) * gap_y + 28

    def box_pos(node: dict) -> tuple[float, float]:
        vx, vy, _i = vpos.get(node.get("id"), (0, 0, 0))
        return (pad + vx * (box_w + gap_x), pad + vy * (box_h + gap_y))

    def centre(node: dict) -> tuple[float, float]:
        x, y = box_pos(node)
        return (x + box_w / 2, y + box_h / 2)

    by_id = {n.get("id"): n for n in nodes}
    edge_svg = ""
    for edge in edges:
        src, dst = by_id.get(edge.get("from")), by_id.get(edge.get("to"))
        if src is None or dst is None:
            continue
        x1, y1 = centre(src)
        x2, y2 = centre(dst)
        dashed = str(edge.get("style") or "") == "dashed"
        stroke = "#8a93a0" if dashed else "#c9a86a"
        dash = ' stroke-dasharray="8 6"' if dashed else ""
        sx, _sy = box_pos(src)
        tx, _ty = box_pos(dst)
        svx, svy, sidx = vpos.get(src.get("id"), (0, 0, 0))
        tvx, tvy, tidx = vpos.get(dst.get("id"), (0, 0, 0))
        if tvy == svy and tidx > sidx:
            start, end = (sx + box_w, y1), (tx, y2)
            edge_svg += (
                f'<line x1="{start[0]:.0f}" y1="{start[1]:.0f}" x2="{end[0]:.0f}" '
                f'y2="{end[1]:.0f}" stroke="{stroke}" stroke-width="3"{dash} '
                f'marker-end="url(#chain-arrow)"/>'
            )
        elif tidx > sidx:
            mid_y = (y1 + box_h / 2 + (y2 - box_h / 2)) / 2
            edge_svg += (
                f'<path d="M {x1:.0f} {y1 + box_h / 2:.0f} C {x1:.0f} {mid_y:.0f}, '
                f'{x2:.0f} {mid_y:.0f}, {x2:.0f} {y2 - box_h / 2:.0f}" fill="none" '
                f'stroke="{stroke}" stroke-width="3"{dash} marker-end="url(#chain-arrow)"/>'
            )
        else:
            dip = max(y1, y2) + 34
            edge_svg += (
                f'<path d="M {x1:.0f} {y1 + box_h / 2:.0f} C {x1:.0f} {dip:.0f}, '
                f'{x2:.0f} {dip:.0f}, {x2:.0f} {y2 + box_h / 2:.0f}" fill="none" '
                f'stroke="{stroke}" stroke-width="3"{dash} marker-end="url(#chain-arrow)"/>'
            )

    def short(title: object) -> str:
        text = str(title or "")
        return text if len(text) <= 26 else text[:25] + "…"

    node_svg = ""
    for node in nodes:
        x, y = box_pos(node)
        cx, cy = centre(node)
        nid = node.get("id")
        is_focus = nid == focus_id
        title_text = f"#{nid} {short(node.get('title'))}"
        if is_focus:
            title_text += " ●"
        label = escape(title_text)
        inner_title = escape(str(node.get("title") or nid))
        stroke_w = 4 if is_focus else 2
        stroke_c = "#f2c14e" if is_focus else "#4a545e"
        group = (
            f'<g><title>{inner_title}: quest {escape(str(nid))}'
            f'{" (focus quest)" if is_focus else ""}</title>'
            f'<rect x="{x:.0f}" y="{y:.0f}" width="{box_w}" height="{box_h}" rx="8" '
            f'fill="{"#332d18" if is_focus else "#22282f"}" stroke="{stroke_c}" stroke-width="{stroke_w}"/>'
            f'<text x="{cx:.0f}" y="{cy + 5:.0f}" text-anchor="middle" font-size="15" '
            f'font-weight="{"700" if is_focus else "600"}" fill="#ece9e0">{label}</text></g>'
        )
        if isinstance(nid, int):
            group = f'<a href="/quests/{nid}" aria-label="Quest {escape(str(nid), quote=True)}: {escape(str(node.get("title") or ""), quote=True)}">{group}</a>'
        node_svg += group
    svg = (
        f'<svg class="chain-svg" viewBox="0 0 {width:.0f} {height:.0f}" '
        f'preserveAspectRatio="xMidYMid meet" role="img" aria-label="{escape(alt_text, quote=True)}">'
        '<defs><marker id="chain-arrow" viewBox="0 0 10 10" refX="9" refY="5" '
        'markerWidth="7" markerHeight="7" orient="auto-start-reverse">'
        '<path d="M 0 0 L 10 5 L 0 10 z" fill="#c9a86a"/></marker></defs>'
        f"{edge_svg}{node_svg}</svg>"
    )
    prov = " · ".join(str(p) for p in (view.get("provenance") or []))
    legend = ("Solid link: next in chain. Dashed link: breadcrumb (or a cycle "
              "back-edge, shown dashed). ● marks the focus quest. "
              + (f"Source: {escape(prov)}. " if prov else "")
              + "Relations are static world-layer data, not verified requirements.")
    parts = [
        '<div class="chain-dag">'
        f'<div class="chain-frame">{svg}</div>'
        f'<p class="chain-cap">{legend}</p></div>'
    ]

    rows = view.get("rows") or []

    def cell(value: object) -> str:
        return escape(str(value)) if value is not None else "not recorded"

    def id_links(ids: object) -> str:
        values = ids if isinstance(ids, list) else []
        if not values:
            return "none recorded"
        return ", ".join(
            f'<a href="/quests/{int(v)}">#{int(v)}</a>' if isinstance(v, int)
            else escape(str(v))
            for v in values
        )

    if rows:
        trs = ""
        items = ""
        for r in rows:
            rid = r.get("id")
            is_focus = rid == focus_id
            marker = " ●" if is_focus else ""
            title_html = (
                f'<a href="/quests/{int(rid)}">{cell(r.get("title"))}</a>'
                if isinstance(rid, int) else cell(r.get("title"))
            )
            rels = ", ".join(escape(str(x)) for x in (r.get("relations") or [])) or "none recorded"
            trs += (
                f'<tr><td>{title_html} (#{cell(rid)}){marker}</td>'
                f'<td>{cell(r.get("level"))}</td><td>{cell(r.get("zone"))}</td>'
                f'<td>{id_links(r.get("next"))}</td><td>{id_links(r.get("prev"))}</td>'
                f'<td>{rels}</td></tr>'
            )
            items += (
                f'<li>{title_html} (#{cell(rid)}){marker} · level {cell(r.get("level"))}, '
                f'zone {cell(r.get("zone"))}; next: {id_links(r.get("next"))}; '
                f'previous: {id_links(r.get("prev"))}; relations: {rels}</li>'
            )
        total = view.get("total_matching")
        if total is not None and total != len(rows):
            cap_note = f"Showing {len(rows)} of {total} quests."
        else:
            cap_note = f"{len(rows)} quest(s) in this chain view."
        caption = (f"{cap_note} Solid links are next in chain; dashed links are "
                   "breadcrumbs. Relations are static world-layer data, not "
                   "verified requirements.")
        parts.append(
            '<div class="chain-tablewrap"><table class="chain-table">'
            f'<caption>{escape(caption)}</caption>'
            '<thead><tr><th>Quest</th><th>Level</th><th>Zone</th><th>Next</th>'
            '<th>Previous</th><th>Relations</th></tr></thead>'
            f"<tbody>{trs}</tbody></table></div>"
            f'<ol class="chain-list">{items}</ol>'
        )
    gaps = view.get("gaps") or []
    if gaps:
        labels = {
            "static_relation_layer_only": "static world relation layer only; not verified requirements",
            "chain_no_prerequisites": "no prerequisite recorded",
            "chain_no_successors": "no successor recorded",
            "chain_no_relations": "no relations recorded for this quest",
            "chain_cycle": "cycle in relations; back-edge shown dashed",
        }
        notes = []
        for gap in gaps:
            label = labels.get(str(gap.get("code")), str(gap.get("code")))
            count = gap.get("count")
            notes.append(f"{label} ({count})" if count is not None else label)
        parts.append(f'<p class="area-gaps">Gaps: {escape("; ".join(notes))}.</p>')
    return "".join(parts)


def _ask_area_html(view: dict) -> str:
    """Server-rendered area synthesis: level-band bars + quest table.

    Pure HTML/CSS (no JS dependency): every bar carries its count as text and
    the table stands alone, so the answer degrades to the table at any width.
    Zero matches render honest-zero plus neighbour suggestion chips; gaps are
    named, never filled in.
    """
    if not isinstance(view, dict) or view.get("kind") != "area":
        return ""
    parts: list[str] = []
    bands = view.get("by_level_band") or []
    if bands:
        peak = max(int(b.get("count") or 0) for b in bands) or 1
        rows = ""
        for band in bands:
            count = int(band.get("count") or 0)
            width = max(4, round(count * 100 / peak))
            rows += (
                f'<div class="area-bar-row"><span class="area-band">{escape(str(band.get("min")))}–{escape(str(band.get("max")))}</span>'
                f'<span class="area-bar" style="width:{width}%">{count}</span></div>'
            )
        parts.append(f'<div class="area-bars" aria-label="Quest count by level band">{rows}</div>')
    quest_rows = view.get("rows") or []
    if quest_rows:
        trs = ""
        for quest in quest_rows:
            title = escape(str(quest.get("title") or quest.get("id")))
            level = quest.get("level")
            side = quest.get("side") or "not recorded"
            giver = quest.get("giver") or {}
            if giver.get("id") is not None:
                giver_html = f'<a href="/npcs/{int(giver["id"])}">{escape(str(giver.get("name") or giver["id"]))}</a>'
            else:
                giver_html = "not recorded"
            prov = (quest.get("provenance") or {})
            chip = prov.get("source") or "unknown"
            if prov.get("target_build"):
                chip = f"{chip} · {prov['target_build']}"
            trs += (
                f'<tr><td><a href="/quests/{int(quest["id"])}">{title}</a></td>'
                f'<td>{escape(str(level)) if level is not None else "not recorded"}</td>'
                f'<td>{escape(str(side))}</td><td>{giver_html}</td>'
                f'<td><span class="source-chip">{escape(str(chip))}</span></td></tr>'
            )
        total = view.get("total_matching")
        caption = f'Quests in this area (showing {len(quest_rows)} of {total}).' if total is not None else "Quests in this area."
        parts.append(
            f'<div class="area-tablewrap"><table class="area-table"><caption>{escape(caption)}</caption>'
            '<thead><tr><th>Title</th><th>Level</th><th>Side</th><th>Giver</th><th>Source</th></tr></thead>'
            f"<tbody>{trs}</tbody></table></div>"
        )
    candidates = view.get("zone_candidates") or []
    if candidates:
        links = ", ".join(
            f'<a href="/zones/{int(c["id"])}">zone {int(c["id"])} — {escape(str(c.get("name") or ""))}</a>'
            for c in candidates
        )
        parts.append(f'<div class="area-sugg">Ambiguous zone name; see zone record: {links}</div>')
    suggestions = view.get("suggestions") or []
    if suggestions:
        filters = view.get("filters") or {}
        lo, hi = filters.get("level_min"), filters.get("level_max")
        chips = ""
        for sugg in suggestions:
            name = str(sugg.get("name") or f"zone {sugg.get('zone_id')}")
            if lo is not None and hi is not None:
                q = f"What quests are in zone {int(sugg['zone_id'])} at levels {lo}-{hi}?"
            else:
                q = f"What quests are in zone {int(sugg['zone_id'])}?"
            chips += f'<a href="/ask?q={escape(quote(q, safe=""), quote=True)}">{escape(name)} ({int(sugg.get("count_in_band") or 0)})</a>'
        parts.append(f'<div class="area-sugg">Neighbouring zones with quests at this level: {chips}</div>')
    gaps = view.get("gaps") or []
    if gaps:
        labels = {"objective_text_missing": "objective text not recorded", "giver_not_recorded": "giver not recorded",
                  "side_not_recorded": "side not recorded in the world layer", "world_layer_unavailable": "world layer unavailable"}
        notes = []
        for gap in gaps:
            label = labels.get(str(gap.get("code")), str(gap.get("code")))
            count = gap.get("count")
            notes.append(f"{label} ({count} matching)" if count is not None else label)
        parts.append(f'<p class="area-gaps">Gaps: {escape("; ".join(notes))}.</p>')
    return "".join(parts)


def _ask_rare_html(view: dict) -> str:
    """Server-rendered `npc.rare` list: one row per listed NPC, linked to
    its record page. Pure SSR; the annotation is labelled community
    source + commit/build on every row, and a zero-listed zone renders
    the measured-zero note instead of an empty table."""
    if not isinstance(view, dict) or view.get("kind") != "rare":
        return ""
    parts: list[str] = []
    listed = view.get("listed")
    rows = view.get("rows") or []
    if isinstance(listed, int):
        parts.append(
            f'<p class="rare-counts">{listed} listed / '
            f'{view.get("drawn")} drawn / {view.get("no_spawn")} no-spawn '
            "(ForeverDB rarenpc annotation, not client data)</p>")
    commit = view.get("rare_commit") or ""
    commit_short = str(commit)[:8] if commit else ""
    src_line = (f'Source: {escape(str(view.get("rare_src") or "community:foreverdb"))}'
                + (f' ForeverDB rarenpc commit {escape(commit_short)}' if commit_short else "")
                + (f' · build {escape(str(view.get("rare_build")))}' if view.get("rare_build") else ""))
    parts.append(f'<p class="rare-source">{src_line}</p>')
    if rows:
        trs = ""
        for row in rows:
            prov = row.get("provenance") or {}
            chip = prov.get("source") or "community:foreverdb"
            if prov.get("target_build"):
                chip = f"{chip} · {prov['target_build']}"
            if prov.get("commit"):
                chip = f"{chip} · commit {str(prov['commit'])[:8]}"
            spawns = row.get("spawn_count")
            spawn_text = (f"{spawns} spawn point(s)"
                          + (f" ({row['spawn_src']})" if row.get("spawn_src") else "")
                          if spawns else "no spawn points in the world layer")
            name = escape(str(row.get("name") or row.get("id")))
            href = escape(str(row.get("href") or f"/npcs/{row.get('id')}"))
            trs += (
                f'<tr><td><a href="{href}">{name}</a></td>'
                f'<td>{row.get("id")}</td><td>{escape(spawn_text)}</td>'
                f'<td><span class="source-chip">{escape(str(chip))}</span></td></tr>'
            )
        caption = (f"Listed rare NPCs (showing {len(rows)} of {listed})."
                   if isinstance(listed, int) else "Listed rare NPCs.")
        parts.append(
            f'<div class="area-tablewrap"><table class="area-table"><caption>{escape(caption)}</caption>'
            '<thead><tr><th>NPC</th><th>ID</th><th>Spawns in this zone</th><th>Source</th></tr></thead>'
            f"<tbody>{trs}</tbody></table></div>")
    candidates = view.get("zone_candidates") or []
    if candidates:
        cand_links = []
        for c in candidates:
            cid = int(c.get("id"))
            cand_links.append(
                f'<a href="/zones/{cid}">zone {cid}'
                f" — {escape(str(c.get('name') or ''))}</a>")
        links = ", ".join(cand_links)
        parts.append(f'<div class="area-sugg">Ambiguous zone name; see zone record: {links}</div>')
    note = view.get("note") or ""
    if note:
        parts.append(f'<p class="rare-note">{escape(str(note))}</p>')
    return "".join(parts)


def _ask_area_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    view = result.get("view") or {}
    zone = view.get("zone") or {}
    filters = view.get("filters") or {}
    zone_name = zone.get("name") or "this area"
    band = ""
    if filters.get("level_min") is not None and filters.get("level_max") is not None:
        if filters.get("level") is not None:
            band = f" at levels {filters['level_min']}–{filters['level_max']} (level {filters['level']} ±2)"
        else:
            band = f" at levels {filters['level_min']}–{filters['level_max']}"
    total = view.get("total_matching")
    trace = [f"area · {zone_name} · {zone.get('id')}"] if zone else ["area · unresolved zone"]
    gaps = view.get("gaps") or []
    if gaps:
        trace.append("gaps · " + ", ".join(f"{g.get('code')} ({g.get('count')})" for g in gaps))
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    status = result.get("status")
    if status == "ambiguous":
        names = ", ".join(f"{c.get('name')} (zone {c.get('id')})" for c in (view.get("zone_candidates") or []))
        return (f"Ambiguous zone: {zone_name}", f"The zone name matches more than one area{band}: {names}. Use a zone ID; no zone was picked.", trace)
    if status == "clarify":
        return (f"More detail needed — {zone_name}", f"The area query could not be answered as asked. Reason: {result.get('reason')}.", trace)
    if status == "not_found":
        if result.get("reason") == "area_zone_not_found":
            return (f"No such zone{band}", f"No area in the pinned export matches “{view.get('source_fragment') or zone_name}”. Reported, not guessed.", trace)
        sugg = ", ".join(str(sg.get("name")) for sg in (view.get("suggestions") or []))
        body = f"0 quests in {zone_name}{band} in the world layer."
        if sugg:
            body += f" Neighbouring zones with quests at this level: {sugg}."
        return (f"0 quests in {zone_name}{band}", body, trace)
    main = f"{total} quests in {zone_name}{band}"
    body = f"{len(view.get('rows') or [])} shown of {total} matching quests in {zone_name}{band}, ordered by level then ID."
    bands = view.get("by_level_band") or []
    if bands:
        body += " By level band: " + ", ".join(f"{b.get('min')}–{b.get('max')}: {b.get('count')}" for b in bands) + "."
    if gaps:
        body += " Gaps are listed under the table, not filled in."
    return main, body, trace


def _ask_rare_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    view = result.get("view") or {}
    zone = view.get("zone") or {}
    zone_name = zone.get("name") or view.get("source_fragment") or "this zone"
    listed = view.get("listed")
    trace = [f"npc.rare · {zone_name} · {zone.get('id')}"] if zone else ["npc.rare · unresolved zone"]
    for prov in view.get("provenance") or []:
        trace.append(f"rare · {prov}")
    gaps = view.get("gaps") or []
    if gaps:
        trace.append("gaps · " + ", ".join(f"{g.get('code')} ({g.get('count')})" for g in gaps))
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    status = result.get("status")
    reason = result.get("reason")
    if status == "ambiguous":
        names = ", ".join(f"{c.get('name')} (zone {c.get('id')})" for c in (view.get("zone_candidates") or []))
        return (f"Ambiguous zone: {zone_name}", f"The zone name matches more than one area: {names}. Use a zone ID; no zone was picked.", trace)
    if status == "clarify":
        if reason == "rare_zone_required":
            return ("Which zone?", "Rare-mob lists are per zone (the ForeverDB rarenpc annotation is zone-assigned in the oracle). Name a zone, e.g. “rare mobs in Elwynn Forest”; no zone was guessed.", trace)
        if reason in ("rare_status_unavailable", "rare_build_drift"):
            note = view.get("note") or "Rare status unavailable — annotation layer not built for this build."
            return ("Rare status unavailable", f"{note} No rare list is shown; this is not a zero.", trace)
        return (f"More detail needed — {zone_name}", f"The rare query could not be answered as asked. Reason: {reason}.", trace)
    if status == "not_found":
        return (f"No such zone: {zone_name}", f"No area in the pinned export matches “{view.get('source_fragment') or zone_name}”. Reported, not guessed.", trace)
    if listed == 0:
        return (f"0 listed rare NPCs in {zone_name}", str(view.get("note") or "0 rare NPCs listed in the ForeverDB 414 for this zone; this is a count of the annotation, not a claim that no rare NPCs exist."), trace)
    commit = str(view.get("rare_commit") or "")[:8]
    body = (f"{listed} listed / {view.get('drawn')} drawn / {view.get('no_spawn')} no-spawn "
            "from the ForeverDB rarenpc annotation (community:foreverdb"
            + (f", commit {commit}" if commit else "")
            + (f", build {view.get('rare_build')}" if view.get("rare_build") else "")
            + "); annotation, not client data, and the curated list is not exhaustive.")
    if (listed or 0) > 20:
        body += " Showing the first 20 by ID."
    return (f"{listed} listed rare NPCs in {zone_name}", body, trace)


def _ask_dungeon_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    status = result.get("status")
    version = build.get("version") or "this build"
    entity = result.get("entity") or {}
    fields = result.get("fields") or {}
    name = entity.get("name") or fields.get("name") or result.get("fragment") or "dungeon"
    ident = entity.get("id")
    trace = [f"dungeon · {name} · {ident}"] if ident is not None else ["dungeon · unresolved"]
    for field, prov in (result.get("provenance") or {}).items():
        source = prov.get("source") if isinstance(prov, dict) else None
        if source:
            trace.append(f"field · {field} ← {source}")
    for gap in result.get("gaps") or []:
        trace.append(f"gap · {gap}")
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")

    if status == "ambiguous":
        cands = result.get("candidates") or []
        names = ", ".join(
            f"{c.get('name')} ({c.get('instance_type') or 'dungeon'} #{c.get('id')})"
            for c in cands
        )
        return (
            f"Ambiguous dungeon: {name}",
            f"Multiple dungeon records match “{name}”: {names}. Pick a record below; no dungeon was picked.",
            trace,
        )
    if status == "not_found":
        frag = result.get("fragment") or name
        return (
            f"No such dungeon: {frag}",
            f"No dungeon in the pinned export matches “{frag}”. Reported, not guessed.",
            trace,
        )

    lo = fields.get("min_level")
    hi = fields.get("max_level_suggestion")
    players = fields.get("max_players")
    inst_type = fields.get("instance_type") or "dungeon"
    gfa = fields.get("group_finder_activities") or []

    parts: list[str] = []
    if lo is not None and hi is not None:
        parts.append(f"Level {lo}–{hi}")
    elif hi is not None:
        parts.append(f"Up to level {hi}")
    elif lo is not None:
        parts.append(f"Level {lo}+")
    if players is not None:
        parts.append(f"{players} players")

    if parts:
        main = ", ".join(parts)
    else:
        main = f"{name} — level range not recorded"

    if lo is not None and hi is not None and players is not None:
        body = f"{name} (GroupFinderActivity, build {version})."
    elif gfa:
        rows_txt = "; ".join(
            f"{a.get('difficulty_name') or 'Activity ' + str(a.get('id'))}: "
            f"{a.get('min_level') or '?'}–{a.get('max_level_suggestion') or '?'}, "
            f"{a.get('max_players') or '?'} players"
            for a in gfa[:4]
        )
        body = (
            f"{name} ({inst_type} #{ident}) has multiple GroupFinderActivity rows "
            f"in build {version}: {rows_txt}."
        )
    else:
        body = (
            f"{name} ({inst_type} #{ident}): GroupFinderActivity records no level range "
            f"or group size in build {version}. Reported, not guessed."
        )
    return main, body, trace


def _ask_route_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    route = result.get("route") or {}
    view = result.get("view") or {}
    frm_name = route.get("from_name") or (view.get("from") or {}).get("name") or route.get("from_fragment") or "?"
    to_name = route.get("to_name") or (view.get("to") or {}).get("name") or route.get("to_fragment") or "?"
    version = build.get("version") or "this build"
    trace = [f"route · {frm_name} → {to_name}"]
    for gap in result.get("gaps") or []:
        trace.append(f"gap · {gap}")
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    status, reason = result.get("status"), result.get("reason")
    if status in ("answered", "partial"):
        legs = view.get("legs") or []
        paths = ", ".join(str(leg.get("path_id")) for leg in legs) or "none"
        if legs:
            main = f"Flight from {frm_name} to {to_name}"
            body = (
                f"{len(legs)} leg(s) (taxi path(s) {paths}) on the "
                f"{(view.get('uimap') or {}).get('name') or 'continent'} map. "
                "Cost is currency, not time; no flight time or ETA is "
                "recorded in the client tables."
            )
        else:
            main = f"{frm_name} is the destination"
            body = "Origin and destination are the same flight point; no leg is needed."
        return main, body, trace
    if status == "ambiguous":
        names = ", ".join(str(c.get("name")) for c in (result.get("candidates") or []))
        return (
            f"Ambiguous flight place",
            f"The place name matches more than one flight point: {names}. "
            "Use a more specific name; no route was picked.",
            trace,
        )
    if status == "clarify":
        return (
            "Where to?",
            f"Name the destination flight point for the route from {frm_name}; "
            "the destination was not guessed.",
            trace,
        )
    if reason == "route_no_path":
        return (
            f"No flight path from {frm_name} to {to_name}",
            f"No taxi path from {frm_name} to {to_name} in {version}; "
            "boats and zeppelins are not in the data yet. No line drawn.",
            trace,
        )
    if reason == "route_cross_map":
        return (
            f"No single-map flight route from {frm_name} to {to_name}",
            f"The route from {frm_name} to {to_name} crosses continent maps "
            f"in {version}; no single-map route is drawn.",
            trace,
        )
    if reason == "route_place_not_found":
        missing = route.get("from_fragment") if not route.get("from_name") else route.get("to_fragment")
        return (
            f"No such flight place: {missing}",
            f"No flight point in {version} matches “{missing}”. "
            "Reported, not guessed; no route drawn.",
            trace,
        )
    return (
        f"No flight route from {frm_name} to {to_name}",
        f"The route could not be answered as asked. Reason: {reason}.",
        trace,
    )


def _ask_locate_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    locate = result.get("locate") or {}
    view = result.get("view") or {}
    focus = view.get("focus") or {}
    focus_entity = focus.get("entity") or {}
    focus_label = (focus.get("label") or locate.get("focus_label")
                   or locate.get("fragment") or "this place")
    focus_id = focus_entity.get("id") or locate.get("focus_id")
    zone = view.get("zone") or {}
    zone_name = zone.get("name") or "this zone"
    focus_kind = focus_entity.get("kind") or locate.get("focus_kind")
    if focus_kind and focus_id is not None:
        focus_ref = f"{focus_kind} #{focus_id}"
    elif focus_kind:
        focus_ref = f"{focus_kind} unresolved"
    else:
        focus_ref = "unresolved"
    trace = [f"locate · {focus_label} ({focus_ref})"]
    for gap in result.get("gaps") or []:
        trace.append(f"gap · {gap}")
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    status, reason = result.get("status"), result.get("reason")
    if status in ("answered", "partial"):
        rows = view.get("rows") or []
        total = view.get("total_matching")
        shown_n = total if total is not None else len(rows)
        if total is not None and total != len(rows):
            count_note = f"Showing {len(rows)} of {total} pins"
        else:
            count_note = f"{shown_n} pin{'s' if shown_n != 1 else ''}"
        body = (f"{count_note} on the {zone_name} map "
                f"(UiMap {zone.get('uimap_id')}).")
        if any(lay.get("precision") == "approx" for lay in (view.get("layers") or [])):
            body += " Questie pins are approximate."
        # A missing objective target must say so in the answer copy itself,
        # not only in the figure's gaps paragraph below the table (QA-25
        # RED-1): name each zero-pin target layer the API envelope keeps.
        for gap in view.get("gaps") or []:
            if not isinstance(gap, dict) or gap.get("code") != "target_npc_missing":
                continue
            missing = [
                lay for lay in (view.get("layers") or [])
                if isinstance(lay, dict)
                and "target" in (lay.get("roles") or [])
                and not lay.get("total")
            ]
            if missing:
                for lay in missing:
                    ent = lay.get("entity") or {}
                    body += (f" Target {ent.get('kind')} {ent.get('id')} is not "
                             "in the world layer; no pin drawn.")
            else:
                body += f" Target not in the world layer ({gap.get('count')})."
        other_zones = sorted({r.get("zone") for r in rows
                              if r.get("zone") is not None
                              and r.get("zone") != zone.get("id")})
        if other_zones:
            body += (f" Spawns keyed to zone(s) "
                     f"{', '.join(str(z) for z in other_zones)}; quest "
                     f"zone {zone.get('id')} ({zone_name}).")
        if focus_entity.get("kind") == "quest":
            main = f"{focus_label} — {zone_name}"
        else:
            main = f"{focus_label} in {zone_name}"
        return main, body, trace
    if status == "ambiguous":
        cands = result.get("candidates") or []
        if len(cands) > 5:
            # Concise prose (QA-25 YELLOW-1): the candidate chips below carry
            # every match with kind + ID; the body names only the first few
            # and the total, from the pinned world layer.
            names = ", ".join(str(c.get('name')) for c in cands[:3])
            copy = (f"{len(cands)} records match that name: {names} … and "
                    f"{len(cands) - 3} more — pick below. Use a fuller name "
                    "or an ID; no map was picked (pinned world layer).")
        else:
            names = ", ".join(
                f"{c.get('name')} ({c.get('kind')} #{c.get('id')})"
                for c in cands
            )
            copy = (f"The name matches more than one record: {names}. "
                    "Use a fuller name or an ID; no map was picked.")
        return ("Ambiguous place", copy, trace)
    if status == "clarify":
        return (
            "World layer unavailable",
            "The locate map needs the world layer, which is not "
            "available in this build. No pin was guessed.",
            trace,
        )
    version = build.get("version") or "this build"
    if reason == "npc_not_found":
        return (
            f"No such NPC: {focus_id}",
            f"No NPC #{focus_id} in the pinned world layer. No pin drawn; "
            "no map guessed.",
            trace,
        )
    if reason == "quest_not_found":
        return (
            f"No such quest: {focus_id}",
            f"No quest #{focus_id} in the pinned world layer. No pin drawn.",
            trace,
        )
    if reason == "map_quest_sort_zone":
        return (
            "A quest-sort category, not a place",
            "This zone is a quest-sort category in the client tables, "
            "not a place with a map. No map drawn.",
            trace,
        )
    if reason == "map_zone_not_found":
        return (
            f"No map for {focus_label}",
            f"The zone for this record is not in the client map tables "
            f"of {version}. No pin drawn; no map guessed.",
            trace,
        )
    return (
        f"No location found: {focus_label}",
        f"No place matches in {version}. Reported, not guessed; "
        "no map drawn.",
        trace,
    )


def _ask_chain_view(result: dict, build: dict, hotfix: dict) -> tuple[str, str, list[str]]:
    chain = result.get("chain") or {}
    view = result.get("view") or {}
    focus = view.get("focus_quest") or {}
    focus_id = focus.get("id") or chain.get("focus_id")
    focus_title = (focus.get("title") or chain.get("focus_title")
                   or chain.get("fragment") or "this quest")
    direction = chain.get("direction") or "leads"
    focus_ref = f"#{focus_id}" if focus_id is not None else "unresolved"
    trace = [f"chain · {focus_title} ({focus_ref})"]
    for gap in result.get("gaps") or []:
        trace.append(f"gap · {gap}")
    trace.append(f"build · {build.get('version')}")
    trace.append(f"hotfix · {hotfix.get('status')}")
    status, reason = result.get("status"), result.get("reason")
    if status in ("answered", "partial"):
        nodes = view.get("nodes") or []
        edges = view.get("edges") or []
        solid = sum(1 for e in edges if e.get("style") == "solid")
        dashed = len(edges) - solid
        total = view.get("total_matching")
        count_note = (f"Showing {len(nodes)} of {total} quests."
                      if total is not None and total != len(nodes)
                      else f"{len(nodes)} quest(s).")
        links_note = ""
        if edges:
            links_note = f" {solid} solid link(s), {dashed} dashed (breadcrumb or broken cycle)."
        if direction == "after":
            main = f"After {focus_title}"
            body = (f"{count_note}{links_note} Immediate successors only — "
                    "the rest of the chain is not shown. Relations are static "
                    "world-layer data, not verified requirements.")
        elif direction == "before":
            main = f"Before {focus_title}"
            body = (f"{count_note}{links_note} Immediate predecessors only. "
                    "Relations are static world-layer data, not verified requirements.")
            if not edges:
                body = (f"{count_note} No prerequisite quest is recorded for "
                        f"{focus_title} ({focus_ref}) in the static relation layer. "
                        "Reported, not guessed.")
        elif total is not None and len(nodes) == total and edges and direction == "leads":
            main = f"Quest chain leading to {focus_title}"
            body = (f"{count_note}{links_note} Relations are static world-layer "
                    "data, not verified requirements.")
        else:
            main = f"Quest chain to {focus_title}"
            body = (f"{count_note}{links_note} Relations are static world-layer "
                    "data, not verified requirements.")
        if view.get("has_cycle"):
            body += " A cycle in the relations was broken at a dashed back-edge."
        return main, body, trace
    if status == "ambiguous":
        names = ", ".join(
            f"{c.get('name')} ({c.get('kind')} #{c.get('id')})"
            for c in (result.get("candidates") or [])
        )
        return (
            "Ambiguous chain name",
            f"The name matches more than one record: {names}. "
            "Use a quest ID or a fuller title; no chain was picked.",
            trace,
        )
    if status == "clarify":
        return (
            "World layer unavailable",
            "The quest-chain view needs the world layer, which is not "
            "available in this build. No chain was guessed.",
            trace,
        )
    if reason == "quest_not_found":
        fragment = chain.get("fragment") or focus_title
        return (
            f"No such quest: {fragment}",
            f"No quest title in the pinned world layer matches “{fragment}”. "
            "Reported, not guessed; no chain drawn.",
            trace,
        )
    return (
        f"No quest chain for {focus_title}",
        f"The chain could not be answered as asked. Reason: {reason}.",
        trace,
    )


def _ask_projection(conn: sqlite3.Connection, query: str, world_conn: sqlite3.Connection | None = None, oracle_conn: sqlite3.Connection | None = None) -> tuple[dict, dict | None]:
    """`(http_payload, raw_engine_view)`: the payload applies the §1.1
    envelope rule (`view` null off answered/partial); SSR dispatch renders
    from the raw engine view so area miss chips (candidates/suggestions)
    keep their current behaviour."""
    result = ask_engine.ask(conn, query, world_conn=world_conn, oracle_conn=oracle_conn)
    status = result.get("status")
    intent = result.get("intent")
    build, hotfix, exported_at = _ask_build(schema.meta(conn))

    if intent == "chain":
        main, body, trace = _ask_chain_view(result, build, hotfix)
    elif intent == "route_flight":
        main, body, trace = _ask_route_view(result, build, hotfix)
    elif intent == "map_locate":
        main, body, trace = _ask_locate_view(result, build, hotfix)
    elif intent == "area":
        main, body, trace = _ask_area_view(result, build, hotfix)
    elif intent == "npc.rare":
        main, body, trace = _ask_rare_view(result, build, hotfix)
    elif intent == "dungeon.level":
        main, body, trace = _ask_dungeon_view(result, build, hotfix)
    elif status in ("answered", "partial") and intent in ("compare.items", "compare.spells"):
        main, body, trace = _ask_compare_view(result, build, hotfix)
    elif intent == "rank.items" and status in ("answered", "not_found"):
        main, body, trace = _ask_rank_view(result, build, hotfix)
    elif status in ("answered", "partial") and intent in (
        "item.fact", "spell.fact", "quest.fact", "npc.fact", "object.fact"
    ):
        main, body, trace = _ask_fact_view(conn, result, build, hotfix)
    elif status == "not_found":
        main, body, trace = _ask_not_found_view(result, query, build, hotfix)
    elif status == "ambiguous":
        main, body, trace = _ask_ambiguous_view(result, build, hotfix)
    else:
        main, body, trace = _ask_clarify_view(result, build, hotfix)

    payload = {
        "query": query,
        "status": status,
        "intent": intent,
        "reason": result.get("reason"),
        "main": main,
        "body": body,
        "trace": trace,
        "candidates": _ask_candidate_rows(result),
        "suggestions": [
            {"kind": s.get("kind"), "id": s.get("id"), "name": s.get("name")}
            for s in (result.get("suggestions") or [])
        ],
        "rank": result.get("rank"),
        "view": _ask_envelope_view(status, result.get("view")),
        "session_mode": "stateless",
        "session_note": (
            "HTTP ask is single-turn; follow-up/correction resolution is CLI-only "
            "(--session). No LLM or freeform generation is used."
        ),
        "build": build,
        "hotfix": hotfix,
        "exported_at": exported_at,
    }
    raw_view = result.get("view") if isinstance(result.get("view"), dict) else None
    return payload, raw_view


def _ask_view(conn: sqlite3.Connection, query: str, world_conn: sqlite3.Connection | None = None, oracle_conn: sqlite3.Connection | None = None) -> dict:
    """Project the deterministic ask engine onto a stable JSON shape.

    The HTTP route is single-turn and stateless: it calls ``ask.ask`` with no
    session, so there is no follow-up/correction carry-over between requests
    (that lives in the CLI ``--session`` state). The engine is imported
    unchanged; this only shapes its result into ``main``/``body``/``trace`` and
    the build/provenance fields the other routes already carry. A miss is data,
    not an HTTP error, so the caller still returns 200.
    """
    payload, _raw_view = _ask_projection(conn, query, world_conn, oracle_conn)
    return payload


class RateLimiter:
    """Small sliding-window limiter, per client IP and route."""

    def __init__(self, limits: dict[str, int], window: float = RATE_WINDOW_SECONDS):
        self.limits = limits
        self.window = window
        self._hits: dict[str, deque[float]] = defaultdict(deque)
        self._lock = Lock()

    def allow(self, key: str, limit: int) -> tuple[bool, int]:
        now = time.monotonic()
        with self._lock:
            hits = self._hits[key]
            while hits and now - hits[0] >= self.window:
                hits.popleft()
            if len(hits) < limit:
                hits.append(now)
                return True, 0
            retry = max(1, int(self.window - (now - hits[0])) + 1)
            return False, retry


class SliceHandler(BaseHTTPRequestHandler):
    code_sha: dict[str, str] | None = None  # resolved once in make_server
    db_path = ""
    audit_path = ""
    log_path = ""
    secondary_db = ""
    fts_db = ""
    world_db = ""
    oracle_db = ""
    polestar_db = ""
    eglink_db = ""
    annot_db = ""
    map_art_dir = ""
    icons_dir = ""
    models_dir = ""
    rate_limits: dict[str, int] | None = None
    _limiter: RateLimiter
    _status = 200
    _retry_after = 0
    _started = 0.0

    def log_message(self, format: str, *args: object) -> None:
        # Structured access logs are emitted in _log_access; suppress the default
        # combined log so request bodies/query strings never reach the log.
        return

    def _send_json(self, obj: object, status: int = 200, headers: dict[str, str] | None = None) -> None:
        self._status = status
        self._log_access(status, self._started)
        body = json.dumps(obj, indent=2, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        combined = {**_cors_headers(urlparse(self.path).path), **(headers or {})}
        for key, value in combined.items():
            self.send_header(key, value)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def _send_html(self, status: int, body: str, headers: dict[str, str] | None = None) -> None:
        self._status = status
        self._log_access(status, self._started)
        data = body.encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        for key, value in (headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(data)


    def _send_bytes(
        self, status: int, data: bytes, content_type: str,
        headers: dict[str, str] | None = None,
    ) -> None:
        self._status = status
        self._log_access(status, self._started)
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(data)))
        combined = {**_cors_headers(urlparse(self.path).path), **(headers or {})}
        for key, value in combined.items():
            self.send_header(key, value)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(data)

    def _log_access(self, status: int, started: float) -> None:
        # Path only: never the query string (search terms) or the response body.
        record = {
            "ts": _now(),
            "method": self.command,
            "path": urlparse(self.path).path,
            "status": status,
            "latency_ms": round((time.monotonic() - started) * 1000, 2),
            "client": self.client_address[0],
        }
        line = json.dumps(record, sort_keys=True)
        if self.log_path:
            Path(self.log_path).parent.mkdir(parents=True, exist_ok=True)
            with Path(self.log_path).open("a", encoding="utf-8") as fh:
                fh.write(line + "\n")
        else:
            sys.stderr.write(line + "\n")

    def _form(self) -> dict[str, list[str]]:
        try:
            length = int(self.headers.get("Content-Length") or 0)
        except ValueError:
            return {}
        if length <= 0 or length > 10_000:
            return {}
        raw = self.rfile.read(length).decode("utf-8", errors="replace")
        return parse_qs(raw, keep_blank_values=True)

    @staticmethod
    def _one(qs: dict[str, list[str]], key: str, default: str = "") -> str:
        values = qs.get(key)
        return values[0] if values else default

    def _route_key(self, path: str) -> str:
        if path == "/api/v1/reputation" or path in ("/reputation", "/reputation/"):
            return "reputation"
        if path.startswith("/api/v1/factions/") or path.startswith("/factions/"):
            return "reputation"
        if path == "/api/v1/search":
            return "search"
        if path == "/api/v1/ask":
            return "ask"
        if path.startswith("/api/v1/items/"):
            return "item_detail"
        if path.startswith("/api/v1/spells/"):
            return "spell_detail"
        if path.startswith("/api/v1/quests/"):
            return "quest_detail"
        if path.startswith("/api/v1/npcs/"):
            return "npc_detail"
        if path.startswith("/api/v1/objects/"):
            return "object_detail"
        if path.startswith("/api/v1/dungeons/"):
            return "dungeon_detail"
        if path.startswith("/api/v1/item-sets/"):
            return "item_set_detail"
        if path == "/api/v1/manifest":
            return "manifest"
        if path == "/corrections":
            return "correction"
        if path.startswith("/admin/corrections"):
            return "admin"
        return "page"

    def _allow(self) -> bool:
        path = urlparse(self.path).path
        route = self._route_key(path)
        limits = {**DEFAULT_RATE_LIMITS, **(self.rate_limits or {})}
        limit = limits.get(route, DEFAULT_RATE_LIMITS["page"])
        ok, retry = self._limiter.allow(f"{self.client_address[0]}:{route}", limit)
        if not ok:
            self._retry_after = retry
            headers = {"Retry-After": str(retry)}
            if path.startswith("/api/v1/"):
                self._send_json({"error": "rate_limited", "retry_after": retry}, 429, headers)
            else:
                self._send_html(429, _html_page("Rate limited", "<p>Too many requests. Retry shortly.</p>"), headers)
            return False
        return True

    def _detail_record(self, conn: sqlite3.Connection, kind: str, ident: int) -> dict:
        rec = schema.item(conn, ident) if kind == "item" else schema.spell(conn, ident)
        if self.secondary_db:
            try:
                secondary = sources.SecondarySource(self.secondary_db).get(conn, kind, ident)
            except sqlite3.Error:
                secondary = None
            rec = sources.merge_records(rec, secondary)
        if kind == "item" and rec.get("availability") != "not_available":
            oconn = self._open_oracle() if self.oracle_db else None
            try:
                ds = held_drops.query_item_drop_sources(
                    oconn, ident, client_conn=conn, client_build=rec.get("build")
                )
            finally:
                if oconn is not None:
                    oconn.close()
            rec["drop_sources"] = ds
            if self.oracle_db:
                if ds["availability"] == "unavailable":
                    if "drop_sources" not in rec["missing"]:
                        rec["missing"].append("drop_sources")
                    if "drop_sources_unavailable" not in rec["gaps"]:
                        rec["gaps"].append("drop_sources_unavailable")
                elif ds["availability"] == "empty":
                    if "drop_sources" not in rec["missing"]:
                        rec["missing"].append("drop_sources")
                    if "drop_sources_not_recorded" not in rec["gaps"]:
                        rec["gaps"].append("drop_sources_not_recorded")
        return rec

    def _open_fts(self) -> sqlite3.Connection:
        conn = sqlite3.connect(f"file:{self.fts_db}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        return conn

    def _open_world(self) -> sqlite3.Connection | None:
        """World DB read-only, or None when unconfigured/unreadable (503)."""
        if not self.world_db:
            return None
        conn: sqlite3.Connection | None = None
        try:
            conn = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
            conn.row_factory = sqlite3.Row
            # Force a read so a missing/garbage file fails here, not later.
            conn.execute("SELECT value FROM import_meta LIMIT 1").fetchone()
        except sqlite3.Error:
            if conn is not None:
                conn.close()
            return None
        return conn

    def _open_oracle(self) -> sqlite3.Connection | None:
        """Oracle DB read-only, or None when unconfigured/unreadable (503)."""
        if not self.oracle_db:
            return None
        conn: sqlite3.Connection | None = None
        try:
            conn = sqlite3.connect(f"file:{self.oracle_db}?mode=ro", uri=True)
            conn.row_factory = sqlite3.Row
            conn.execute("SELECT value FROM oracle_meta LIMIT 1").fetchone()
        except sqlite3.Error:
            if conn is not None:
                conn.close()
            return None
        return conn

    def _layer_unavailable_code(self) -> str:
        return "oracle_unavailable" if self.oracle_db else "world_unavailable"

    def _world_record(self, conn: sqlite3.Connection, kind: str, ident: int) -> dict | None:
        """World-layer record for quest/npc/object, or None when unavailable (503).

        With --oracle configured the Oracle synthesis replaces the world
        layer for these records; otherwise behaviour is exactly the
        --world-db v1/v2 path. Dungeons are client-primary with derived
        boss links from the world layer and have no Oracle record shape,
        so they always take the world path even in oracle mode.
        """
        if self.oracle_db and kind != "dungeon":
            oconn = self._open_oracle()
            if oconn is None:
                return None
            try:
                if kind == "quest":
                    return schema.oracle_quest(conn, oconn, ident)
                if kind == "npc":
                    return schema.oracle_npc(conn, oconn, ident)
                return schema.oracle_object(conn, oconn, ident)
            except (sqlite3.Error, KeyError, TypeError, ValueError):
                return None
            finally:
                oconn.close()
        wconn = self._open_world()
        if wconn is None:
            return None
        try:
            if kind == "quest":
                return schema.quest(conn, wconn, ident)
            if kind == "npc":
                return schema.npc(conn, wconn, ident)
            if kind == "dungeon":
                return schema.dungeon(conn, wconn, ident)
            return schema.game_object(conn, wconn, ident)
        except sqlite3.Error:
            return None
        finally:
            wconn.close()

    def _record_map_html(self, conn: sqlite3.Connection, kind: str,
                         ident: int, focus_raw: str | None) -> str:
        """Per-record spawn mini-map (Maps v1 Card C) for /npcs/{id} and
        /objects/{id}. hotspot: server.py — added beside _world_record,
        clear of the QA-20 zone-handler lines. Degrades to an explicit
        world_missing note, never a blank figure, on any layer failure."""
        wconn = self._open_world() if self.world_db else None
        try:
            meta = schema.meta(conn) or {}
            build_version = meta.get("build_version") or "1.60.1.71619"
            try:
                data: dict = zone_map.collect_record_map(
                    conn, wconn, kind, ident, client_build=build_version)
            except (sqlite3.Error, TypeError, ValueError, KeyError):
                data = {"state": "world_missing", "kind": kind, "id": ident,
                        "kind_label": "NPC" if kind == "npc" else "Object",
                        "client_build": build_version, "pins": [],
                        "source": zone_map.world_source_label(wconn)}
        finally:
            if wconn is not None:
                wconn.close()
        has_art = False
        art_ext = "png"
        art_cropped = False
        resolved = data.get("resolved") or {}
        if data.get("state") == "ok" and resolved.get("uimap_id") is not None:
            art_file = self._map_art_file(resolved["uimap_id"])
            has_art = art_file is not None
            art_ext = art_file.suffix.lstrip(".") if art_file else "png"
            art_cropped = (
                has_art
                and self._image_size(art_file) == tuple(resolved["layer"]))
        return zone_map.render_record_map_html(
            data, has_art=has_art, focus=zone_map.parse_focus(focus_raw),
            focus_raw=focus_raw, art_ext=art_ext, art_cropped=art_cropped)

    def _quest_record(self, conn: sqlite3.Connection, ident: int) -> dict | None:
        """Quest record, or None when the world layer is unavailable."""
        return self._world_record(conn, "quest", ident)

    def _item_set_record(self, conn: sqlite3.Connection, ident: int) -> dict | None:
        """Item-set record; the world layer is optional (names only).

        Unlike quest/npc/object, a missing or unreadable world DB never
        blocks the page: the set and its slots are client data, so the
        record is served with world-only member names honestly missing.
        None is returned only when the client read itself fails.
        """
        wconn = self._open_world() if self.world_db else None
        try:
            return schema.item_set(conn, wconn, ident)
        except sqlite3.Error:
            return None
        finally:
            if wconn is not None:
                wconn.close()

    def _open_layer(self, path: str) -> sqlite3.Connection | None:
        if not path:
            return None
        conn = None
        try:
            conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
            conn.row_factory = sqlite3.Row
            conn.execute("SELECT 1").fetchone()
            return conn
        except sqlite3.Error:
            if conn is not None:
                conn.close()
            return None

    def _map_art_file(self, uimap_id: int) -> Path | None:
        """Sidecar zone art for a UiMap, or None (schematic fallback).

        The sidecar lives outside the repo (display-only client art);
        accepted layouts mirror the spike output: ``zone/art/<id>.webp``
        (cropped layer, preferred), ``zone/art/<id>.png``,
        ``zone/<id>.png``, then ``<id>.png`` under --map-art-dir.
        Cropped vs full-canvas is decided per file by its pixel size
        (see _image_size), never assumed from the extension."""
        if not self.map_art_dir:
            return None
        root = Path(self.map_art_dir)
        for candidate in (root / "zone" / "art" / f"{uimap_id}.webp",
                          root / "zone" / "art" / f"{uimap_id}.png",
                          root / "zone" / f"{uimap_id}.png",
                          root / f"{uimap_id}.png"):
            if candidate.is_file():
                return candidate
        return None

    @staticmethod
    def _image_size(path: Path) -> tuple[int, int] | None:
        """Pixel (width, height) from a PNG IHDR or WebP header, or
        None when unprobeable (synthetic/test files). Used to tell a
        cropped layer image (1002x668) from a full-canvas one
        (1024x768) so the <img> sizing matches the file served."""
        try:
            head = path.read_bytes()[:30]
        except OSError:
            return None
        if len(head) >= 24 and head[:4] == b"\x89PNG" and head[12:16] == b"IHDR":
            return (int.from_bytes(head[16:20], "big"),
                    int.from_bytes(head[20:24], "big"))
        if len(head) >= 30 and head[:4] == b"RIFF" and head[8:12] == b"WEBP":
            if head[12:16] == b"VP8X" and len(head) >= 30:
                width = int.from_bytes(head[24:27], "little") + 1
                height = int.from_bytes(head[27:30], "little") + 1
                return width, height
            if head[12:16] == b"VP8 " and head[23:26] == b"\x9d\x01\x2a":
                width = int.from_bytes(head[26:28], "little") & 0x3FFF
                height = int.from_bytes(head[28:30], "little") & 0x3FFF
                return width, height
        return None

    def _quest_guide(self, ident: int, rec: dict) -> dict | None:
        """Synthesised guide (quest_guide) or None on any layer failure."""
        conns = []
        try:
            wconn = self._open_world()
            if wconn is None:
                return None
            conns.append(wconn)
            pconn = self._open_layer(self.polestar_db)
            econn = self._open_layer(self.eglink_db)
            for c in (pconn, econn):
                if c is not None:
                    conns.append(c)
            return quest_guide.build_guide(
                wconn, ident, polestar=pconn, eglink=econn,
                fields=rec.get("fields"))
        except (sqlite3.Error, TypeError, ValueError, KeyError):
            return None
        finally:
            for c in conns:
                c.close()

    def _handle_get(self) -> None:
        parsed = urlparse(self.path)
        path = parsed.path
        qs = parse_qs(parsed.query)
        fts_conn: sqlite3.Connection | None = None

        # Static public routes (FEATURES §6.6): no DB dependency, so a spec
        # or script request never 503s with the export. The OpenAPI JSON is
        # the packaged file generated from toolkit/openapi.yaml (see
        # toolkit/scripts/generate_openapi_json.py); the runtime stays
        # stdlib-only, so no YAML parser is needed here.
        if path == "/api/v1/openapi.json":
            spec_path = Path(__file__).with_name("data") / "openapi.json"
            try:
                spec_bytes = spec_path.read_bytes()
            except OSError:
                self._send_json({"error": "unavailable", "detail": "openapi spec unavailable"}, 503)
                return
            self._send_bytes(
                200, spec_bytes, "application/json; charset=utf-8",
                {"Cache-Control": "public, max-age=300"},
            )
            return

        if path == "/embed/tooltips.js":
            self._send_bytes(
                200, _EMBED_JS.encode("utf-8"), "text/javascript; charset=utf-8",
                {"Cache-Control": "public, max-age=300"},
            )
            return

        if path == "/embed":
            build_version = "1.60.1.71619"
            drawer_html = ""
            try:
                docs_conn = schema.connect(self.db_path)
            except sqlite3.Error:
                docs_conn = None
            if docs_conn is not None:
                try:
                    build_version = schema.meta(docs_conn).get("build_version") or build_version
                    drawer_html = _banner_html(docs_conn, getattr(self, "code_sha", None))
                except sqlite3.Error:
                    pass
                finally:
                    docs_conn.close()
            self._send_html(
                200,
                _html_page("Embed tooltips", _embed_html(build_version), drawer_html=drawer_html),
            )
            return

        try:
            conn = schema.connect(self.db_path)
        except sqlite3.Error:
            if path.startswith("/api/v1/"):
                self._send_json({"error": "unavailable", "detail": "database unavailable"}, 503)
            else:
                self._send_html(503, _html_page("Unavailable", "<p>Database unavailable.</p>"))
            return

        try:
            if self.fts_db:
                try:
                    fts_conn = self._open_fts()
                except sqlite3.Error:
                    if path.startswith("/api/v1/"):
                        self._send_json(
                            {"error": "unavailable", "detail": "search index unavailable"},
                            503,
                        )
                    else:
                        self._send_html(503, _html_page("Unavailable", "<p>Search index unavailable.</p>"))
                    return

            icons_match = re.fullmatch(r"/icons/(\d+)\.png", path)
            if icons_match:
                icon_file = None
                if self.icons_dir:
                    candidate = Path(self.icons_dir) / f"{icons_match.group(1)}.png"
                    if candidate.is_file():
                        icon_file = candidate
                if icon_file is None:
                    self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
                    return
                icon_data = icon_file.read_bytes()
                etag = '"' + hashlib.sha256(icon_data).hexdigest() + '"'
                icon_headers = {
                    "Cache-Control": "public, max-age=31536000, immutable",
                    "ETag": etag,
                }
                inm = self.headers.get("If-None-Match", "")
                if etag in [t.strip() for t in inm.split(",")] or "*" in inm:
                    self._send_bytes(304, b"", "image/png", icon_headers)
                    return
                self._send_bytes(200, icon_data, "image/png", icon_headers)
                return

            if path.startswith("/model-files/"):
                # Slice 2 (brief §5): exact manifest-covered names only —
                # no row, no serve. No directory listing, no traversal
                # (anything else under the prefix is an explicit 404),
                # no Content-Disposition, no range/seek handling.
                name = path[len("/model-files/"):]
                sha = _model_file_index(getattr(self, "models_dir", "")).get(name)
                candidate = Path(self.models_dir) / name if (self.models_dir and sha) else None
                data = None
                if (candidate is not None and ".." not in name
                        and _MODEL_FILE_NAME_RE.fullmatch(name)
                        and candidate.is_file()
                        and candidate.resolve().parent == Path(self.models_dir).resolve()):
                    data = candidate.read_bytes()
                    if hashlib.sha256(data).hexdigest() != sha:
                        data = None
                if data is None:
                    self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
                    return
                etag = '"' + str(sha) + '"'
                content_type = _MODEL_FILE_CONTENT_TYPES.get(Path(name).suffix, "model/gltf-binary")
                headers = {"Cache-Control": "public, max-age=31536000, immutable", "ETag": etag}
                inm = self.headers.get("If-None-Match", "")
                inm_tokens = {t.strip().removeprefix("W/") for t in inm.split(",")}
                if etag in inm_tokens or "*" in inm_tokens:
                    self._send_bytes(304, b"", content_type, headers)
                    return
                self._send_bytes(200, data, content_type, headers)
                return

            vendor_match = re.fullmatch(r"/vendor/((?:addons/(?:loaders|utils)/)?[A-Za-z0-9_.-]+\.js)", path)
            if vendor_match:
                rel = vendor_match.group(1)
                allowed = {"three.module.min.js", "addons/loaders/GLTFLoader.js", "addons/utils/BufferGeometryUtils.js"}
                vendor_file = (Path(__file__).resolve().parent / "vendor" / rel) if rel in allowed else None
                if vendor_file is None or not vendor_file.is_file():
                    self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
                    return
                self._send_bytes(200, vendor_file.read_bytes(), "application/javascript",
                                  {"Cache-Control": "public, max-age=86400"})
                return

            if path in ("/models/coverage", "/models/coverage/"):
                self._send_html(200, _models_coverage_html(conn, getattr(self, "models_dir", "")))
                return

            if path in ("/coverage", "/coverage/"):
                cov_wconn = self._open_world() if self.world_db else None
                cov_oconn = self._open_oracle() if self.oracle_db else None
                try:
                    cov_report = _coverage_report(
                        conn, cov_oconn if cov_oconn is not None else cov_wconn,
                        cov_wconn, oracle_available=cov_oconn is not None,
                        icons_enabled=bool(self.icons_dir),
                        models_dir=getattr(self, "models_dir", ""),
                        code=getattr(self, "code_sha", None))
                finally:
                    if cov_wconn is not None:
                        cov_wconn.close()
                    if cov_oconn is not None:
                        cov_oconn.close()
                self._send_html(200, _html_page(
                    "Coverage", coverage.render_coverage_html(cov_report),
                    drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                    icons_enabled=bool(self.icons_dir)))
                return

            map_art_match = re.fullmatch(r"/map-art/(\d+)\.(?:png|webp)", path)
            if map_art_match:
                art_file = self._map_art_file(int(map_art_match.group(1)))
                if art_file is None:
                    self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
                    return
                mime = "image/webp" if art_file.suffix == ".webp" else "image/png"
                self._send_bytes(
                    200, art_file.read_bytes(), mime,
                    {"Cache-Control": "public, max-age=86400"},
                )
                return

            if path == "/":
                home_wconn = self._open_world() if self.world_db else None
                # Quest/NPC/object counts come from the layer serving their
                # record pages (Oracle when configured, else world); dungeon
                # counts always use the world layer. Same split as indexes.
                home_layer_conn = self._open_oracle() if self.oracle_db else home_wconn
                try:
                    home_counts = _kind_counts(conn, home_layer_conn, home_wconn)
                    home_body = _home_html(conn, world=home_wconn is not None, counts=home_counts)
                finally:
                    if home_wconn is not None:
                        home_wconn.close()
                    if home_layer_conn is not None and home_layer_conn is not home_wconn:
                        home_layer_conn.close()
                self._send_html(200, _html_page("Notthott — ask the Forever reference", home_body, drawer_html=_banner_html(conn, getattr(self, "code_sha", None)), icons_enabled=bool(self.icons_dir), full_title=True))
                return

            if path in ("/dungeons", "/dungeons/"):
                self._send_html(200, _dungeons_index_html(conn, icons_enabled=bool(self.icons_dir)))
                return

            if path in ("/reputation", "/reputation/"):
                rep_oconn = self._open_oracle() if self.oracle_db else None
                try:
                    rep_data = _reputation_data(conn, rep_oconn) if rep_oconn is not None else None
                    if rep_data is None:
                        rep_body = _reputation_html(None)
                        self._send_html(200, _html_page(
                            "Reputation", rep_body,
                            drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                            icons_enabled=bool(self.icons_dir)))
                        return
                    rep_params, rep_errors, _rep_codes = _rep_parse_params(qs, rep_data)
                    if rep_errors:
                        _err_items = "".join(f"<li>{escape(e)}</li>" for e in rep_errors)
                        _err_body = (
                            '<div class="wrap-wide"><h1 style="margin-top:20px">'
                            'Invalid filters</h1><p>These filter values could not be '
                            'applied to the reputation index:</p><ul>' + _err_items + '</ul>'
                            f'<p><a class="t" href="/reputation">Clear the filters</a></p></div>')
                        self._send_html(400, _html_page(
                            "Invalid filters", _err_body,
                            drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                            icons_enabled=bool(self.icons_dir)))
                        return
                    _all_rows = _rep_apply(rep_data, rep_params)
                    _total = len(_all_rows)
                    _pages = -(-_total // rep_params["page_size"]) if _total else 0
                    _start = (rep_params["page"] - 1) * rep_params["page_size"]
                    _page_rows = _all_rows[_start:_start + rep_params["page_size"]]
                    rep_body = _reputation_html(rep_data, rep_params, _page_rows, _total, _pages)
                finally:
                    if rep_oconn is not None:
                        rep_oconn.close()
                self._send_html(200, _html_page(
                    "Reputation", rep_body,
                    drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                    icons_enabled=bool(self.icons_dir)))
                return

            if path.startswith("/factions/"):
                raw_id = path.rstrip("/").rsplit("/", 1)[1]
                if _numeric_out_of_sqlite_range(raw_id):
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                ident = _parse_path_id(raw_id)
                if ident is None:
                    self._send_html(400, _html_page("Bad request", "<p>Invalid faction ID.</p>"))
                    return
                fac_oconn = self._open_oracle() if self.oracle_db else None
                try:
                    fac_data = _reputation_data(conn, fac_oconn) if fac_oconn is not None else None
                finally:
                    if fac_oconn is not None:
                        fac_oconn.close()
                if fac_data is None:
                    self._send_html(
                        503,
                        _html_page("Unavailable", "<p>" + ("Oracle layer unavailable (oracle_unavailable)." if self.oracle_db else "World layer unavailable (world_unavailable).") + "</p>"),
                    )
                    return
                faction = next((f for f in fac_data["factions"] if f["id"] == ident), None)
                if faction is None:
                    _nf_body = (
                        '<div class="wrap-wide"><h1 style="margin-top:20px">'
                        f'Faction {ident}</h1><p class="empty-note">Faction {ident} '
                        "is not in this export: no Faction row with this ID in the "
                        f'client build {escape(str(fac_data.get("client_build") or "unknown"))}. '
                        '<a class="t" href="/reputation">Back to Reputation</a></p></div>')
                    self._send_html(404, _html_page(
                        f"faction {ident} not available", _nf_body,
                        drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                        icons_enabled=bool(self.icons_dir)))
                    return
                _fpage, _fsize, _ferrors, _fcodes = _rep_page_params(qs)
                if _ferrors:
                    _err_items = "".join(f"<li>{escape(e)}</li>" for e in _ferrors)
                    _err_body = (
                        '<div class="wrap-wide"><h1 style="margin-top:20px">'
                        'Invalid filters</h1><p>These values could not be '
                        'applied to this faction’s quest list:</p><ul>' + _err_items + '</ul>'
                        f'<p><a class="t" href="/factions/{ident}">Back to the faction</a></p></div>')
                    self._send_html(400, _html_page(
                        "Invalid filters", _err_body,
                        drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                        icons_enabled=bool(self.icons_dir)))
                    return
                _all_q = _rep_faction_quests(fac_data, ident)
                _ftotal = len(_all_q)
                _fpages = -(-_ftotal // _fsize) if _ftotal else 0
                _fstart = (_fpage - 1) * _fsize
                _frows = _all_q[_fstart:_fstart + _fsize]
                fac_body = _faction_html(fac_data, faction, _frows, _ftotal, _fpages, _fpage, _fsize)
                _title = faction["name"] or f"Faction {ident}"
                self._send_html(200, _html_page(
                    _title, fac_body,
                    drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                    icons_enabled=bool(self.icons_dir)))
                return

            _index_kind = {v: k for k, v in INDEX_PLURALS.items()}.get(path.lstrip("/"))
            if _index_kind is not None:
                if _index_kind == "item_set":
                    # Item sets keep the dedicated index (member counts +
                    # provenance disclosure, RED-2c) inside the unified IA.
                    _status, _iset_body = _item_sets_index_html(conn)
                    self._send_html(
                        _status,
                        _html_page("Item sets", _iset_body, drawer_html=_banner_html(conn, getattr(self, "code_sha", None)), icons_enabled=bool(self.icons_dir)),
                    )
                    return
                try:
                    _page = max(1, int(self._one(qs, "page", "1")))
                except (TypeError, ValueError):
                    _page = 1
                _wconn = self._open_world() if self.world_db else None
                _layer_conn = self._open_oracle() if self.oracle_db else _wconn
                try:
                    _browse_conn = _index_conn_for(
                        _index_kind, conn, _layer_conn, _wconn)
                    if _index_kind in BROWSE_KINDS and _browse_conn is not None:
                        _spec = _browse_spec(_index_kind, _browse_conn, conn)
                        _values, _page, _per_page, _errors = _parse_browse_params(_spec, qs)
                        if _errors:
                            _err_items = "".join(
                                f"<li>{escape(e)}</li>" for e in _errors)
                            _err_body = (
                                '<div class="wrap-wide"><h1 style="margin-top:20px">'
                                f'Invalid filters</h1><p>These filter values could not be '
                                f'applied to the {escape(INDEX_LABELS[_index_kind].lower())} '
                                'index:</p><ul>' + _err_items + '</ul>'
                                f'<p><a class="t" href="/{INDEX_PLURALS[_index_kind]}">'
                                'Clear the filters</a></p></div>')
                            self._send_html(400, _html_page(
                                "Invalid filters", _err_body,
                                drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                                icons_enabled=bool(self.icons_dir)))
                            return
                        _rows, _total, _unavail = _browse_page(
                            _index_kind, _browse_conn, conn, _spec, _values,
                            _page, _per_page)
                        if not _unavail and _total is not None:
                            _last_page = max(1, -(-_total // _per_page))
                            if _page > _last_page:
                                # F2: a page beyond the last is a 404, not a
                                # clamp and never "Page N of M" with N > M.
                                _last_href = escape(
                                    _browse_href(_index_kind, _values, _spec,
                                                 _last_page, _per_page), quote=True)
                                _nf_body = (
                                    '<div class="wrap-wide"><h1 style="margin-top:20px">'
                                    f'Page not found</h1><p class="empty-note">'
                                    f'Requested page {_page} is beyond the last page '
                                    f'({_last_page}) of the '
                                    f'{escape(INDEX_LABELS[_index_kind].lower())} index'
                                    + (" with these filters" if _values else "")
                                    + f'.</p><p><a class="t" href="{_last_href}">'
                                    'Go to the last page</a></p></div>')
                                self._send_html(404, _html_page(
                                    "Page not found", _nf_body,
                                    drawer_html=_banner_html(conn, getattr(self, "code_sha", None)),
                                    icons_enabled=bool(self.icons_dir)))
                                return
                        _body = _browse_html(
                            _index_kind, _rows, _total, _page, _per_page, _spec,
                            _values, unavailable=_unavail)
                    else:
                        try:
                            _page = max(1, int(self._one(qs, "page", "1")))
                        except (TypeError, ValueError):
                            _page = 1
                        _rows, _total, _unavail = _kind_page(
                            _index_kind, conn, _layer_conn, _wconn, _page)
                        _body = _index_html(_index_kind, _rows, _total, _page, unavailable=_unavail)
                finally:
                    if _wconn is not None:
                        _wconn.close()
                    if _layer_conn is not None and _layer_conn is not _wconn:
                        _layer_conn.close()
                self._send_html(200, _html_page(INDEX_LABELS[_index_kind], _body, drawer_html=_banner_html(conn, getattr(self, "code_sha", None)), icons_enabled=bool(self.icons_dir)))
                return

            if path == "/ask":
                query = self._one(qs, "q")
                # Rare Slice 4: "rare mobs in <zone>" resolves via the
                # npc.rare ask intent (oracle annotation); the Slice 1
                # interim redirect to npc search applies to /search only.
                ask_wconn = self._open_world() if self.world_db else None
                ask_oconn = self._open_oracle() if self.oracle_db else None
                try:
                    ask_body = _ask_html(conn, query, ask_wconn, self.map_art_dir, ask_oconn)
                finally:
                    if ask_wconn is not None:
                        ask_wconn.close()
                    if ask_oconn is not None:
                        ask_oconn.close()
                self._send_html(200, _html_page("Ask", ask_body, drawer_html=_banner_html(conn, getattr(self, "code_sha", None)), icons_enabled=bool(self.icons_dir)))
                return

            if path == "/search":
                query = self._one(qs, "q")
                redirect = _rare_query_redirect(query)
                if redirect is not None:
                    self.send_response(302)
                    self.send_header("Location", redirect)
                    self.end_headers()
                    return
                kind_filter = self._one(qs, "kind")
                search_wconn = self._open_world() if self.world_db else None
                if self.world_db and search_wconn is None:
                    self._send_html(503, _html_page("Unavailable", "<p>World layer unavailable (world_unavailable).</p>"))
                    return
                try:
                    search_body = _search_html(conn, query, fts_conn, search_wconn, icons_enabled=bool(self.icons_dir), kind_filter=kind_filter)
                finally:
                    if search_wconn is not None:
                        search_wconn.close()
                self._send_html(200, _html_page("Search", search_body, drawer_html=_banner_html(conn, getattr(self, "code_sha", None)), icons_enabled=bool(self.icons_dir)))
                return

            if path == "/api/v1/reputation":
                rep_oconn = self._open_oracle() if self.oracle_db else None
                try:
                    rep_data = _reputation_data(conn, rep_oconn) if rep_oconn is not None else None
                    if rep_data is None:
                        self._send_json({"error": self._layer_unavailable_code()}, 503)
                        return
                    rep_params, rep_errors, rep_codes = _rep_parse_params(qs, rep_data)
                    if rep_errors:
                        self._send_json(
                            {"error": rep_codes[0], "detail": rep_errors[0]}, 400)
                        return
                    _all_rows = _rep_apply(rep_data, rep_params)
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
                    self._send_json(payload)
                    return
                finally:
                    if rep_oconn is not None:
                        rep_oconn.close()

            if path.startswith("/api/v1/factions/"):
                segments = path.rstrip("/").split("/")
                if len(segments) not in (5, 6) or (len(segments) == 6 and segments[-1] != "quests"):
                    self._send_json({"error": "not_found"}, 404)
                    return
                ident = _parse_path_id(segments[4])
                if ident is None:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                fac_oconn = self._open_oracle() if self.oracle_db else None
                try:
                    fac_data = _reputation_data(conn, fac_oconn) if fac_oconn is not None else None
                    if fac_data is None:
                        self._send_json({"error": self._layer_unavailable_code()}, 503)
                        return
                    if not any(f["id"] == ident for f in fac_data["factions"]):
                        self._send_json(_faction_record(fac_data, ident), 404)
                        return
                    if len(segments) == 6:
                        _fpage, _fsize, _ferrors, _fcodes = _rep_page_params(qs)
                        if _ferrors:
                            self._send_json(
                                {"error": _fcodes[0], "detail": _ferrors[0]}, 400)
                            return
                        _all_q = _rep_faction_quests(fac_data, ident)
                        _ftotal = len(_all_q)
                        _fpages = -(-_ftotal // _fsize) if _ftotal else 0
                        _fstart = (_fpage - 1) * _fsize
                        self._send_json({
                            "faction_id": ident,
                            "total": _ftotal,
                            "page": _fpage,
                            "page_size": _fsize,
                            "pages": _fpages,
                            "rows": _all_q[_fstart:_fstart + _fsize],
                        })
                        return
                    self._send_json(_faction_record(fac_data, ident))
                    return
                finally:
                    if fac_oconn is not None:
                        fac_oconn.close()

            if path == "/api/v1/search":
                query = self._one(qs, "q")
                if not query.strip():
                    self._send_json({"error": "query_required"}, 400)
                    return
                try:
                    limit = int(self._one(qs, "limit", "20"))
                except ValueError:
                    self._send_json({"error": "invalid_limit"}, 400)
                    return
                if limit < 1:
                    self._send_json(
                        {"error": "limit_out_of_range", "min": 1, "max": MAX_RESULTS},
                        400,
                    )
                    return
                if limit > MAX_RESULTS:
                    self._send_json(
                        {"error": "limit_exceeds_max", "max": MAX_RESULTS},
                        400,
                    )
                    return
                wconn = self._open_world() if self.world_db else None
                if self.world_db and wconn is None:
                    self._send_json({"error": "world_unavailable"}, 503)
                    return
                try:
                    rows = _merged_search_rows(conn, query, limit, fts_conn, wconn)
                    total = _merged_search_total(conn, query, fts_conn, wconn)
                except sqlite3.Error:
                    if wconn is not None:
                        wconn.close()
                    self._send_json({"error": "world_unavailable"}, 503)
                    return
                if wconn is not None:
                    wconn.close()
                self._send_json(
                    {
                        "query": query,
                        "limit": limit,
                        "count": len(rows),
                        # Honest counts: `count` is the capped page, `total` is
                        # every matching record in the export, `capped` says the
                        # cap actually cut the result set. No paging is added.
                        "total": total,
                        "capped": total > len(rows),
                        "results": _search_row_fields(conn, rows),
                    }
                )
                return

            if path == "/api/v1/coverage":
                cov_wconn = self._open_world() if self.world_db else None
                cov_oconn = self._open_oracle() if self.oracle_db else None
                try:
                    self._send_json(_coverage_report(
                        conn, cov_oconn if cov_oconn is not None else cov_wconn,
                        cov_wconn, oracle_available=cov_oconn is not None,
                        icons_enabled=bool(self.icons_dir),
                        models_dir=getattr(self, "models_dir", ""),
                        code=getattr(self, "code_sha", None)))
                finally:
                    if cov_wconn is not None:
                        cov_wconn.close()
                    if cov_oconn is not None:
                        cov_oconn.close()
                return

            if path == "/api/v1/manifest":
                # YELLOW-10-1: report the layers this process actually
                # has wired, agreeing with record layers: world when a
                # world DB is openable, oracle (with its pin) when
                # --oracle is on, and api not_wired (records report the
                # API layer as not_wired; this process serves none).
                manifest_wconn = self._open_world() if self.world_db else None
                manifest_oconn = self._open_oracle() if self.oracle_db else None
                oracle_pin = None
                if manifest_oconn is not None:
                    try:
                        _ometa = {
                            r["key"]: r["value"] for r in manifest_oconn.execute(
                                "SELECT key, value FROM oracle_meta")
                        }
                        oracle_pin = {
                            "rules_version": _ometa.get("rules_version"),
                            "generated_at": _ometa.get("generated_at"),
                        }
                    except Exception:
                        oracle_pin = {"rules_version": None, "generated_at": None}
                try:
                    self._send_json(manifest.build_manifest(
                        conn, code=getattr(self, "code_sha", None),
                        world_available=manifest_wconn is not None,
                        api_available=False,
                        oracle_available=manifest_oconn is not None,
                        oracle=oracle_pin))
                finally:
                    if manifest_wconn is not None:
                        manifest_wconn.close()
                    if manifest_oconn is not None:
                        manifest_oconn.close()
                return

            if path == "/api/v1/ask":
                query = self._one(qs, "q")
                if not query.strip():
                    self._send_json({"error": "query_required"}, 400)
                    return
                ask_wconn = self._open_world() if self.world_db else None
                ask_oconn = self._open_oracle() if self.oracle_db else None
                try:
                    ask_payload = _ask_view(conn, query, ask_wconn, ask_oconn)
                finally:
                    if ask_wconn is not None:
                        ask_wconn.close()
                    if ask_oconn is not None:
                        ask_oconn.close()
                self._send_json(ask_payload)
                return

            if path.rstrip("/") in ("/api/v1/quests", "/api/v1/items"):
                # F5 API parity: the same spec/parse/query path as the HTML
                # browse indexes, so predicates, 400s, unknown sentinels,
                # quest 0-60 bounds, NULL semantics and page_size (default
                # 50, max 100) are identical by construction. A page beyond
                # the last is a 404, matching the HTML F2 ruling.
                _list_kind = ("quest" if path.rstrip("/") == "/api/v1/quests"
                              else "item")
                _wconn = self._open_world() if self.world_db else None
                _layer_conn = self._open_oracle() if self.oracle_db else _wconn
                try:
                    _browse_conn = _index_conn_for(
                        _list_kind, conn, _layer_conn, _wconn)
                    if _browse_conn is None:
                        self._send_json(
                            {"error": self._layer_unavailable_code()}, 503)
                        return
                    _spec = _browse_spec(_list_kind, _browse_conn, conn)
                    _values, _page, _per_page, _errors = _parse_browse_params(
                        _spec, qs)
                    if _errors:
                        self._send_json(
                            {"error": "invalid_filters", "errors": _errors}, 400)
                        return
                    _rows, _total, _unavail = _browse_query(
                        _list_kind, _browse_conn, conn, _spec, _values,
                        _page, _per_page)
                    if _unavail or _total is None:
                        self._send_json({"error": "unavailable"}, 503)
                        return
                    _last_page = max(1, -(-_total // _per_page))
                    if _page > _last_page:
                        self._send_json(
                            {"error": "page_not_found", "page": _page,
                             "last_page": _last_page, "total": _total}, 404)
                        return
                    _plural = INDEX_PLURALS[_list_kind]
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
                    self._send_json({
                        "kind": _list_kind,
                        "filters": _values,
                        "page": _page,
                        "page_size": _per_page,
                        "total": _total,
                        "pages": _last_page,
                        "count": len(_results),
                        "results": _results,
                    })
                    return
                finally:
                    if _wconn is not None:
                        _wconn.close()
                    if _layer_conn is not None and _layer_conn is not _wconn:
                        _layer_conn.close()

            if path.startswith("/api/v1/items/") or path.startswith("/api/v1/spells/"):
                kind = "item" if path.startswith("/api/v1/items/") else "spell"
                ident = _parse_path_id(path.rsplit("/", 1)[1])
                if ident is None:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = self._detail_record(conn, kind, ident)
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/quests/"):
                ident = _parse_path_id(path.rstrip("/").rsplit("/", 1)[1])
                if ident is None:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = self._quest_record(conn, ident)
                if rec is None:
                    self._send_json({"error": self._layer_unavailable_code()}, 503)
                    return
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/npcs/") or path.startswith("/api/v1/objects/"):
                kind = "npc" if path.startswith("/api/v1/npcs/") else "object"
                ident = _parse_path_id(path.rstrip("/").rsplit("/", 1)[1])
                if ident is None:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = self._world_record(conn, kind, ident)
                if rec is None:
                    self._send_json({"error": self._layer_unavailable_code()}, 503)
                    return
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/dungeons/"):
                raw_id = path.rstrip("/").rsplit("/", 1)[1]
                ident = 0 if raw_id == "0" else _parse_path_id(raw_id)
                if ident is None:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = self._world_record(conn, "dungeon", ident)
                if rec is None:
                    self._send_json({"error": "world_unavailable"}, 503)
                    return
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/zones/"):
                ident = _parse_path_id(path.rstrip("/").rsplit("/", 1)[1])
                if ident is None:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = _zone_record(conn, ident)
                if rec is None:
                    self._send_json({"error": "unavailable"}, 503)
                    return
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/item-sets/"):
                ident = _parse_path_id(path.rstrip("/").rsplit("/", 1)[1])
                if ident is None:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = self._item_set_record(conn, ident)
                if rec is None:
                    self._send_json({"error": "unavailable"}, 503)
                    return
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/"):
                self._send_json({"error": "not_found"}, 404)
                return

            if path.startswith("/items/") or path.startswith("/spells/"):
                kind = "item" if path.startswith("/items/") else "spell"
                raw_id = path.rstrip("/").rsplit("/", 1)[1]
                if _numeric_out_of_sqlite_range(raw_id):
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                try:
                    ident = int(raw_id)
                except ValueError:
                    self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
                    return
                rec = self._detail_record(conn, kind, ident)
                ds_ctx = None
                if kind == "item" and rec.get("availability") != "not_available":
                    oconn = self._open_oracle() if self.oracle_db else None
                    try:
                        ds_ctx = held_drops.item_drop_sources_context(
                            oconn, ident, client_conn=conn, client_build=rec.get("build")
                        )
                    finally:
                        if oconn is not None:
                            oconn.close()
                status, body = _detail_html(conn, kind, ident, rec, icons_enabled=bool(self.icons_dir), code=getattr(self, "code_sha", None), models_dir=getattr(self, "models_dir", ""), drop_sources_ctx=ds_ctx)
                self._send_html(status, body)
                return

            if path.startswith("/zones/"):
                raw_id = path.rstrip("/").rsplit("/", 1)[1]
                if _numeric_out_of_sqlite_range(raw_id):
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                try:
                    zone_id = int(raw_id)
                except ValueError:
                    self._send_html(400, _html_page("Bad request", "<p>Invalid zone ID.</p>"))
                    return
                wconn = self._open_world() if self.world_db else None
                if wconn is None:
                    self._send_html(503, _html_page("Unavailable", "<p>World layer unavailable (world_unavailable).</p>"))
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
                            _zname = _qescape(d["name"] or f"Map {d['id']}")
                            _ztype = _qescape(d["instance_type"] or "type not recorded")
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
                    build_version = (schema.meta(conn).get("build_version")
                                     if schema.meta(conn) else None) or "1.60.1.71619"
                    map_data = None
                    try:
                        econn = self._open_layer(self.eglink_db)
                        aconn = self._open_layer(self.annot_db)
                        # Rare layer (Slice 2): oracle carries the
                        # Slice 1 rare_status annotation; polestar is
                        # the labelled spawn fallback. Absent either,
                        # the layer renders its unavailable state.
                        oconn = self._open_oracle() if self.oracle_db else None
                        pconn = self._open_layer(self.polestar_db)
                        for layer_conn in (econn, aconn, oconn, pconn):
                            if layer_conn is not None:
                                extra_conns.append(layer_conn)
                        map_data = zone_map.collect_zone_map(
                            conn, wconn, zone_id, eglink=econn, annot=aconn,
                            oracle=oconn, polestar=pconn,
                            client_build=build_version)
                    except (sqlite3.Error, TypeError, ValueError, KeyError):
                        map_data = None
                    if map_data is None:
                        # Client zone tables absent: pre-map plain page.
                        zone_body = quest_guide.render_zone_html(
                            zone_id, quests, dungeons_html=zone_dungeons_html)
                        status = 200
                    else:
                        resolved = map_data["resolved"]
                        state = resolved["state"]
                        if state == "area_not_in_client_table":
                            # World-referenced but absent from AreaTable
                            # (1585 precedent): explicit state, not a bare 404.
                            state_html = zone_map.render_zone_state_html(resolved)
                            zone_body = quest_guide.render_zone_html(
                                zone_id, quests, state_html=state_html,
                                dungeons_html=zone_dungeons_html)
                            status = 200
                        elif state in ("quest_sort", "no_uimap"):
                            state_html = zone_map.render_zone_state_html(resolved)
                            zone_body = quest_guide.render_zone_html(
                                zone_id, quests,
                                zone_name=resolved.get("zone_name"),
                                state_html=state_html,
                                dungeons_html=zone_dungeons_html)
                            status = 200
                        elif state == "ok":
                            selected = zone_map.parse_pin_selection(
                                qs["pins"][0] if qs.get("pins") else None)
                            focus_raw = qs["focus"][0] if qs.get("focus") else None
                            art_file = self._map_art_file(resolved["uimap_id"])
                            has_art = art_file is not None
                            art_ext = art_file.suffix.lstrip(".") if art_file else "png"
                            art_cropped = (
                                has_art
                                and self._image_size(art_file) == tuple(resolved["layer"]))
                            map_html = zone_map.render_zone_map_html(
                                map_data, selected, has_art=has_art, zone_id=zone_id,
                                focus=zone_map.parse_focus(focus_raw),
                                focus_raw=focus_raw,
                                art_ext=art_ext, art_cropped=art_cropped)
                            zone_body = quest_guide.render_zone_html(
                                zone_id, quests,
                                zone_name=resolved.get("zone_name"),
                                map_html=map_html,
                                dungeons_html=zone_dungeons_html)
                            status = 200
                        else:
                            zone_body = quest_guide.render_zone_html(
                                zone_id, quests, dungeons_html=zone_dungeons_html)
                            status = 200
                        if state == "area_not_in_client_table" and not quests:
                            # No world content either: genuinely unknown zone.
                            try:
                                world_refs = wconn.execute(
                                    "SELECT (SELECT COUNT(*) FROM quests WHERE zone = ?) + "
                                    "(SELECT COUNT(*) FROM npcs WHERE zone = ?) + "
                                    "(SELECT COUNT(*) FROM objects WHERE zone = ?)",
                                    (zone_id, zone_id, zone_id)).fetchone()[0]
                            except sqlite3.Error:
                                world_refs = 0
                            # Spawn-JSON keys also reference areas.
                            if not world_refs:
                                for tbl in ("npcs", "objects"):
                                    try:
                                        hit = wconn.execute(
                                            f"SELECT COUNT(*) FROM {tbl} WHERE spawns LIKE ?",
                                            (f'"{zone_id}":%',)).fetchone()[0]
                                    except sqlite3.Error:
                                        hit = 0
                                    if hit:
                                        world_refs = hit
                                        break
                            if not world_refs:
                                self._send_html(404, _html_page(
                                    "Not found",
                                    f"<p>Unknown zone {zone_id}: not in the client "
                                    "AreaTable/QuestSort and no world-layer records "
                                    "reference it.</p>"))
                                return
                finally:
                    for layer_conn in extra_conns:
                        layer_conn.close()
                    wconn.close()
                self._send_html(status, _html_page(f"zone {zone_id}", zone_body, drawer_html=_banner_html(conn, getattr(self, "code_sha", None)), icons_enabled=bool(self.icons_dir)))
                return

            if path.startswith("/quests/"):
                raw_id = path.rstrip("/").rsplit("/", 1)[1]
                if _numeric_out_of_sqlite_range(raw_id):
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                ident = _parse_path_id(raw_id)
                if ident is None:
                    self._send_html(400, _html_page("Bad request", "<p>Invalid quest ID.</p>"))
                    return
                rec = self._quest_record(conn, ident)
                if rec is None:
                    self._send_html(
                        503,
                        _html_page("Unavailable", "<p>" + ("Oracle layer unavailable (oracle_unavailable)." if self.oracle_db else "World layer unavailable (world_unavailable).") + "</p>"),
                    )
                    return
                guide = (
                    self._quest_guide(ident, rec)
                    if rec["availability"] != "not_available" and not rec.get("oracle")
                    else None
                )
                status, body = _quest_html(conn, ident, rec, icons_enabled=bool(self.icons_dir), guide=guide, code=getattr(self, "code_sha", None))
                self._send_html(status, body)
                return

            if path.startswith("/npcs/") or path.startswith("/objects/"):
                kind = "npc" if path.startswith("/npcs/") else "object"
                raw_id = path.rstrip("/").rsplit("/", 1)[1]
                if _numeric_out_of_sqlite_range(raw_id):
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                ident = _parse_path_id(raw_id)
                if ident is None:
                    self._send_html(400, _html_page("Bad request", f"<p>Invalid {kind} ID.</p>"))
                    return
                rec = self._world_record(conn, kind, ident)
                if rec is None:
                    self._send_html(
                        503,
                        _html_page("Unavailable", "<p>" + ("Oracle layer unavailable (oracle_unavailable)." if self.oracle_db else "World layer unavailable (world_unavailable).") + "</p>"),
                    )
                    return
                focus_raw = qs["focus"][0] if qs.get("focus") else None
                map_html = self._record_map_html(conn, kind, ident, focus_raw)
                status, body = _npc_object_html(conn, ident, rec, kind, icons_enabled=bool(self.icons_dir), code=getattr(self, "code_sha", None), map_html=map_html, models_dir=getattr(self, "models_dir", ""))
                self._send_html(status, body)
                return

            if path.startswith("/dungeons/"):
                raw_id = path.rstrip("/").rsplit("/", 1)[1]
                if _numeric_out_of_sqlite_range(raw_id):
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                ident = 0 if raw_id == "0" else _parse_path_id(raw_id)
                if ident is None:
                    self._send_html(400, _html_page("Bad request", "<p>Invalid dungeon ID.</p>"))
                    return
                rec = self._world_record(conn, "dungeon", ident)
                if rec is None:
                    self._send_html(
                        503,
                        _html_page("Unavailable", "<p>World layer unavailable (world_unavailable).</p>"),
                    )
                    return
                status, body = _dungeon_html(conn, ident, rec, icons_enabled=bool(self.icons_dir))
                self._send_html(status, body)
                return

            if path == "/item-sets":
                status, body = _item_sets_index_html(conn)
                self._send_html(status, body)
                return

            if path.startswith("/item-sets/"):
                raw_id = path.rstrip("/").rsplit("/", 1)[1]
                if _numeric_out_of_sqlite_range(raw_id):
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                ident = _parse_path_id(raw_id)
                if ident is None:
                    self._send_html(400, _html_page("Bad request", "<p>Invalid item-set ID.</p>"))
                    return
                rec = self._item_set_record(conn, ident)
                if rec is None:
                    self._send_html(503, _html_page("Unavailable", "<p>Database unavailable.</p>"))
                    return
                status, body = _item_set_html(conn, ident, rec, icons_enabled=bool(self.icons_dir))
                self._send_html(status, body)
                return

            if path == "/corrections":
                params = {
                    "kind": self._one(qs, "kind", "item"),
                    "id": self._one(qs, "id"),
                    "field": self._one(qs, "field"),
                }
                self._send_html(200, _html_page("Corrections", _corrections_html(params), drawer_html=_banner_html(conn, getattr(self, "code_sha", None))))
                return

            if path == "/admin/corrections":
                self._send_html(200, _html_page("Corrections", _admin_html(Path(self.audit_path)), drawer_html=_banner_html(conn, getattr(self, "code_sha", None))))
                return

            self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
        finally:
            if fts_conn is not None:
                fts_conn.close()
            conn.close()

    def _handle_post(self) -> None:
        parsed = urlparse(self.path)
        path = parsed.path
        qs = self._form()

        if path == "/corrections":
            kind = self._one(qs, "kind", "item")
            if kind not in ("item", "spell"):
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Kind must be item or spell.</p>"))
                return
            try:
                ident = int(self._one(qs, "id"))
            except ValueError:
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Record ID must be an integer.</p>"))
                return
            field = self._one(qs, "field").strip()
            fields = ITEM_FIELDS if kind == "item" else SPELL_FIELDS
            if field not in fields:
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Unknown field for this record kind.</p>"))
                return

            proposed = self._one(qs, "proposed")
            evidence = self._one(qs, "evidence").strip()
            notes = self._one(qs, "notes").strip()
            current_raw = self._one(qs, "current")
            if not proposed:
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Proposed value is required.</p>"))
                return
            if not evidence:
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Evidence is required.</p>"))
                return

            try:
                conn = schema.connect(self.db_path)
            except sqlite3.Error:
                self._send_html(503, _html_page("Unavailable", "<p>Database unavailable.</p>"))
                return
            try:
                rec = schema.item(conn, ident) if kind == "item" else schema.spell(conn, ident)
                if rec["availability"] == "not_available":
                    self._send_html(
                        404,
                        _html_page("Not available", f"<p>No {escape(kind)} record with ID {ident}.</p>"),
                    )
                    return
                current = rec["fields"].get(field)
                current_norm = "" if current is None else str(current)
                if current_raw and current_norm != current_raw:
                    self._send_html(
                        400,
                        _html_page(
                            "Bad request",
                            f"<p class=\"error\">Current value does not match the record (current: {escape(current_norm)}).</p>",
                        ),
                    )
                    return
                if proposed == current_norm:
                    self._send_html(
                        400,
                        _html_page("Bad request", "<p class=\"error\">Proposed value equals the current value.</p>"),
                    )
                    return

                entry = {
                    "audit_id": f"{datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%SZ')}-{uuid.uuid4().hex[:8]}",
                    "timestamp": _now(),
                    "kind": kind,
                    "id": ident,
                    "field": field,
                    "current": current_norm,
                    "proposed": proposed,
                    "evidence": evidence,
                    "notes": notes,
                    "status": "open",
                    "submitter": "local",
                }
                audit_path = Path(self.audit_path)
                audit_path.parent.mkdir(parents=True, exist_ok=True)
                with audit_path.open("a", encoding="utf-8") as fh:
                    fh.write(json.dumps(entry, ensure_ascii=False, sort_keys=True) + "\n")

                body = (
                    "<h1>Correction recorded</h1>"
                    f"<p><strong>Audit ID:</strong> {escape(entry['audit_id'])}</p>"
                    f"<p>{escape(kind)} {ident} / {escape(field)}: "
                    f"{escape(current_norm or '—')} → <strong>{escape(proposed)}</strong></p>"
                    f"<p class=\"muted\">Status: open. It does not change the source database or an oracle.</p>"
                    f"<p><a href=\"/admin/corrections\">Review queue</a> · <a href=\"/\">Search</a></p>"
                )
                self._send_html(200, _html_page("Correction recorded", body))
            finally:
                conn.close()
            return

        review_prefix = "/admin/corrections/"
        if path.startswith(review_prefix) and path.endswith("/review"):
            audit_id = path[len(review_prefix) : -len("/review")]
            existing = {
                e.get("audit_id")
                for e in _read_audit(Path(self.audit_path))
                if "review" not in e
            }
            if audit_id not in existing:
                self._send_html(404, _html_page("Not found", "<p>Correction not found.</p>"))
                return
            status = self._one(qs, "status")
            if status not in ("approved", "rejected"):
                self._send_html(400, _html_page("Bad request", "<p class=\"error\">Status must be approved or rejected.</p>"))
                return
            entry = {
                "audit_id": audit_id,
                "review": {
                    "status": status,
                    "reviewer": "local",
                    "timestamp": _now(),
                    "note": self._one(qs, "note"),
                },
            }
            audit_path = Path(self.audit_path)
            audit_path.parent.mkdir(parents=True, exist_ok=True)
            with audit_path.open("a", encoding="utf-8") as fh:
                fh.write(json.dumps(entry, ensure_ascii=False, sort_keys=True) + "\n")
            self.send_response(303)
            self.send_header("Location", "/admin/corrections")
            self.end_headers()
            return

        if path.startswith("/api/v1/"):
            self._send_json({"error": "not_found"}, 404)
            return
        self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))

    def do_GET(self) -> None:
        self._started = time.monotonic()
        self._status = 200
        if not self._allow():
            return
        self._handle_get()

    def do_HEAD(self) -> None:
        # GET/HEAD are the only public API methods (CORS contract); the
        # _send_* helpers suppress the body for HEAD.
        self._started = time.monotonic()
        self._status = 200
        if not self._allow():
            return
        self._handle_get()

    def do_POST(self) -> None:
        self._started = time.monotonic()
        self._status = 200
        if not self._allow():
            return
        self._handle_post()

    def do_OPTIONS(self) -> None:
        """CORS preflight for the public read-only JSON API only."""
        self._started = time.monotonic()
        path = urlparse(self.path).path
        if not _is_cors_path(path):
            self._status = 404
            self._log_access(404, self._started)
            self.send_response(404)
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        self._status = 204
        self._log_access(204, self._started)
        self.send_response(204)
        self.send_header("Access-Control-Allow-Origin", CORS_ALLOW_ORIGIN)
        self.send_header("Access-Control-Allow-Methods", CORS_ALLOW_METHODS)
        self.send_header("Content-Length", "0")
        self.end_headers()


def make_server(
    db_path: str | Path,
    audit_path: str | Path,
    host: str = "127.0.0.1",
    port: int = 8000,
    *,
    rate_limits: dict[str, int] | None = None,
    log_path: str | Path | None = None,
    secondary_db: str | Path | None = None,
    fts_db: str | Path | None = None,
    world_db: str | Path | None = None,
    oracle_db: str | Path | None = None,
    icons_dir: str | Path | None = None,
    models_dir: str | Path | None = None,
    polestar_db: str | Path | None = None,
    eglink_db: str | Path | None = None,
    code_sha: dict[str, str] | None = None,
    annot_db: str | Path | None = None,
    map_art_dir: str | Path | None = None,
) -> ThreadingHTTPServer:
    if code_sha is None:
        code_sha = manifest.resolve_code_sha()
    if polestar_db is None:
        polestar_db = os.environ.get("NOTTHOTT_POLESTAR_DB") or None
    if eglink_db is None:
        eglink_db = os.environ.get("NOTTHOTT_EGLINK_DB") or None
    if annot_db is None:
        annot_db = os.environ.get("NOTTHOTT_ANNOT_DB") or None
    handler = type(
        "SliceHandler",
        (SliceHandler,),
        {
            "db_path": str(db_path),
            "audit_path": str(audit_path),
            "log_path": str(log_path) if log_path else "",
            "secondary_db": str(secondary_db) if secondary_db else "",
            "fts_db": str(fts_db) if fts_db else "",
            "world_db": str(world_db) if world_db else "",
            "oracle_db": str(oracle_db) if oracle_db else "",
            "polestar_db": str(polestar_db) if polestar_db else "",
            "eglink_db": str(eglink_db) if eglink_db else "",
            "annot_db": str(annot_db) if annot_db else "",
            "map_art_dir": str(map_art_dir) if map_art_dir else "",
            "icons_dir": str(icons_dir) if icons_dir else "",
            "models_dir": str(models_dir) if models_dir else "",
            "code_sha": code_sha,
            "rate_limits": rate_limits,
            "_limiter": RateLimiter(rate_limits or DEFAULT_RATE_LIMITS),
        },
    )
    return ThreadingHTTPServer((host, port), handler)


def serve(args: argparse.Namespace) -> int:
    rate_limits = None
    if getattr(args, "rate_limits", None):
        try:
            parsed = json.loads(args.rate_limits)
        except json.JSONDecodeError as exc:
            print(f"notthott: invalid --rate-limits JSON: {exc}", file=sys.stderr)
            return 2
        if (
            not isinstance(parsed, dict)
            or not parsed
            or not all(isinstance(v, int) and v > 0 for v in parsed.values())
        ):
            print("notthott: --rate-limits must be a non-empty JSON object of positive integers", file=sys.stderr)
            return 2
        rate_limits = parsed

    httpd = make_server(
        args.db,
        args.audit,
        args.host,
        args.port,
        log_path=args.log or None,
        secondary_db=args.secondary_db,
        fts_db=args.fts_db,
        world_db=getattr(args, "world_db", None),
        oracle_db=getattr(args, "oracle_db", None),
        icons_dir=getattr(args, "icons_dir", None),
        models_dir=getattr(args, "models_dir", None),
        polestar_db=getattr(args, "polestar_db", None),
        eglink_db=getattr(args, "eglink_db", None),
        annot_db=getattr(args, "annot_db", None),
        map_art_dir=getattr(args, "map_art_dir", None),
        rate_limits=rate_limits,
    )
    print(f"Notthott slice listening on http://{args.host}:{args.port} (db={args.db})")
    try:
        httpd.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        httpd.server_close()
    return 0
