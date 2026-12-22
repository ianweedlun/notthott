"""Local read-only vertical slice: search, detail, correction intake, audit.

Runs against a private SQLite export. Binds to localhost by default; no bulk
export and no asset serving. The API surface is limited to the paths in
``toolkit/openapi.yaml``; anything else under ``/api/v1/`` is a JSON 404.
"""

from __future__ import annotations

import argparse
import json
import re
import sqlite3
import sys
import time
import uuid
from collections import defaultdict, deque
from datetime import datetime, timezone
from html import escape
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Lock
from urllib.parse import parse_qs, urlparse

from . import ask as ask_engine, fts, manifest, schema, sources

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
RATE_WINDOW_SECONDS = 60.0

# CORS is deliberately minimal and read-only: the JSON API is public and
# credential-free, so a wildcard origin is enough. Nothing is emitted for HTML
# paths or non-GET methods.
CORS_ALLOW_ORIGIN = "*"
CORS_ALLOW_METHODS = "GET, HEAD"


def _is_api_path(path: str) -> bool:
    return path == "/api/v1" or path.startswith("/api/v1/")


def _cors_headers(path: str) -> dict[str, str]:
    if _is_api_path(path):
        return {"Access-Control-Allow-Origin": CORS_ALLOW_ORIGIN}
    return {}


DEFAULT_RATE_LIMITS = {
    "page": 120,
    "search": 30,
    "ask": 30,
    "item_detail": 60,
    "spell_detail": 60,
    "quest_detail": 60,
    "manifest": 30,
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


def _html_page(title: str, body: str) -> str:
    return f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{escape(title)} — Notthott</title>
<style>
  :root {{ color-scheme: light dark; }}
  body {{ font: 16px/1.5 system-ui, sans-serif; margin: 0; padding: 0 1rem 3rem; }}
  header {{ display: flex; gap: 1rem; align-items: baseline; padding: 1rem 0; border-bottom: 1px solid #8884; }}
  header a {{ font-weight: 700; text-decoration: none; }}
  header span {{ color: #666; }}
  main {{ max-width: 62rem; margin: 1rem auto; }}
  footer {{ margin-top: 3rem; border-top: 1px solid #8884; padding-top: 1rem; color: #666; font-size: .9rem; }}
  table {{ border-collapse: collapse; width: 100%; margin: .5rem 0 1rem; }}
  th, td {{ border-bottom: 1px solid #8884; padding: .45rem .5rem; text-align: left; vertical-align: top; }}
  th {{ width: 12rem; font-weight: 600; overflow-wrap: anywhere; }}
  td {{ overflow-wrap: anywhere; }}
  summary {{ min-height: 24px; padding: .3rem .4rem; cursor: pointer; font-weight: 700; }}
  .source-chip {{ font-size: .75rem; border: 1px solid #8884; border-radius: 999px; padding: .1rem .45rem; margin-left: .4rem; white-space: nowrap; }}
  .pin-note {{ border: 1px solid #8884; border-radius: .4rem; padding: .75rem; margin: 1rem 0; }}
  .banner {{ border: 1px solid #8884; border-radius: .4rem; padding: .75rem; margin: 1rem 0; display: flex; flex-wrap: wrap; gap: .5rem 1rem; }}
  .badge {{ display: inline-block; padding: .15rem .5rem; border-radius: 999px; font-weight: 700; font-size: .85rem; }}
  .good {{ background: #146c2e22; color: #146c2e; }}
  .warn {{ background: #9a670022; color: #9a6700; }}
  .bad {{ background: #cf222e22; color: #cf222e; }}
  .info {{ background: #0969da22; color: #0969da; }}
  .missing {{ color: #cf222e; }}
  .empty {{ color: #666; font-style: italic; }}
  form {{ display: grid; gap: .6rem; max-width: 40rem; }}
  label {{ display: grid; gap: .25rem; font-weight: 600; }}
  input, select, textarea {{ font: inherit; padding: .4rem; }}
  textarea {{ min-height: 5rem; }}
  button {{ font: inherit; padding: .5rem .9rem; cursor: pointer; }}
  .muted {{ color: #666; }}
  .error {{ color: #cf222e; }}
  /* WCAG 2.5.8 (AA): every pointer target at least 24px tall. Body text is
     16px/1.5 (24px line box), so vertical padding lifts links clear of 24px. */
  a {{ display: inline-block; padding: .3rem .4rem; }}
  li a {{ display: block; padding: .35rem .4rem; }}
  header a {{ padding: .3rem .4rem; }}
</style>
</head>
<body>
<header><a href="/">Notthott</a> <span>vertical slice · local read-only</span></header>
<main>
{body}
</main>
<footer>Single-record reads. No bulk export. Build/locale/hotfix provenance is shown per record.</footer>
</body>
</html>"""


def _banner_html(conn: sqlite3.Connection) -> str:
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
        '<section class="banner"><strong>Build banner</strong>'
        f"<span>{build}</span><span>{escape(key)}</span><span>{escape(locale)}</span>"
        f"<span>DBCache: {escape(status)} {sha}</span>"
        f"<span>exported {escape(exported)}</span><span>{escape(tool)}</span>"
        "</section>"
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
        if kind == "item":
            fields = item_fields.get(int(ident), {"quality_id": None, "icon_id": None})
            hits.append(
                {
                    "kind": kind,
                    "id": ident,
                    "name": name,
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
                    "quality_id": None,
                    "icon_id": spell_icons.get(int(ident)),
                }
            )
    return hits


def _search_rows(
    conn: sqlite3.Connection, query: str, limit: int = MAX_RESULTS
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
    return merge_search_rows(item_candidates, spell_candidates, query, limit)


def _search_total(conn: sqlite3.Connection, query: str) -> int:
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
    return int(row[0])


def _search_html(conn: sqlite3.Connection, query: str, fts_conn: sqlite3.Connection | None = None) -> str:
    form = (
        '<form method="get" action="/search">'
        "<label>Search items/spells"
        f'<input name="q" value="{escape(query)}" placeholder="name or ID" autofocus>'
        "</label><button type=\"submit\">Search</button></form>"
    )
    if not query.strip():
        return form + '<p class="muted">Search by name or ID. Results are capped at 20; there is no bulk export.</p>'

    rows = fts.search(fts_conn, query, MAX_RESULTS) if fts_conn is not None else _search_rows(conn, query)
    if not rows:
        return form + "<p>No matches.</p>"

    # Same honest total the JSON API reports (`total`/`capped`): `len(rows)` is
    # only the capped page, so say "showing X of Y" rather than a bare count.
    total = fts.search_total(fts_conn, query) if fts_conn is not None else _search_total(conn, query)
    if total > len(rows):
        summary = (
            f"<p>Showing <strong>{len(rows)}</strong> of <strong>{total}</strong> "
            f"matching records (cap {MAX_RESULTS}). Refine the search to narrow it down.</p>"
        )
    else:
        summary = f"<p><strong>{total}</strong> result{'s' if total != 1 else ''} — the complete match set.</p>"

    items = []
    for kind, ident, name in rows:
        url = f"/{kind}s/{ident}"
        items.append(f'<li><a href="{url}">{escape(kind.title())} {ident} — {escape(name or "—")}</a></li>')
    return form + summary + f"<ul>{''.join(items)}</ul>"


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


def _item_field_display(field: str, value: object, fields: dict) -> str:
    """HTML display text for one item field: decoded enums, honest level 0."""
    if field == "class_id" and isinstance(value, int):
        name = _ITEM_CLASS_NAMES.get(value)
        return f"{name} ({value})" if name else str(value)
    if field == "subclass_id" and isinstance(value, int):
        per_class = _ITEM_SUBCLASS_NAMES.get(fields.get("class_id"))
        name = per_class.get(value) if per_class else None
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


def _detail_html(conn: sqlite3.Connection, kind: str, ident: int, rec: dict) -> tuple[int, str]:
    banner = _banner_html(conn)
    if rec["availability"] == "not_available":
        body = f"<h1>Not available</h1><p>No {escape(kind)} record with ID {ident}.</p>{banner}"
        return 404, _html_page(f"{kind} {ident} not available", body)

    fields = ITEM_FIELDS if kind == "item" else SPELL_FIELDS
    if kind == "item":
        # Lay-reader order on the shareable page: what it is and what level it
        # needs come before the raw classification ids (now decoded in place).
        fields = (
            "name", "description", "item_level", "required_level", "quality_id",
            "class_id", "subclass_id", "inventory_type", "material", "icon_id",
        )
    field_labels = {
        "name": "Name", "description": "Description", "item_level": "Item level",
        "required_level": "Required level", "quality_id": "Quality",
        "class_id": "Class", "subclass_id": "Subclass",
        "inventory_type": "Inventory type", "material": "Material", "icon_id": "Icon file ID",
    }
    field_rows = "".join(
        f"<tr><th>{escape(field_labels.get(f, f))}</th><td>"
        f"{_item_field_display(f, rec['fields'].get(f), rec['fields']) if kind == 'item' else _fmt(rec['fields'].get(f))}"
        f"</td></tr>"
        for f in fields
    )
    prov_rows = "".join(
        "<tr>"
        f"<th>{escape(f)}</th>"
        f"<td>{escape(p.get('source') or '—')}</td>"
        f"<td>{escape(p.get('status') or '—')}</td>"
        f"<td>{escape(p.get('build') or '—')}</td>"
        f"<td>{escape(p.get('locale') or '—')}</td>"
        "</tr>"
        for f, p in rec["provenance"].items()
    )
    missing = ", ".join(rec.get("missing") or []) or "—"
    gaps = ", ".join(rec.get("gaps") or []) or "—"
    name = rec["fields"].get("name") or "not available"

    extra = ""
    conflicts = rec.get("conflicts") or []
    if conflicts:
        rows = "".join(
            "<tr>"
            f"<td>{escape(c.get('field', '—'))}</td>"
            f"<td>{_fmt(c.get('client'))}</td>"
            f"<td>{_fmt(c.get('secondary'))}</td>"
            "</tr>"
            for c in conflicts
        )
        extra += (
            "<section><h2>Secondary source conflicts</h2>"
            "<table><tr><th>Field</th><th>Client</th><th>Secondary</th></tr>"
            f"{rows}</table>"
            "<p class=\"muted\">The client value remains primary; review the secondary value and open a correction.</p>"
            "</section>"
        )
    stale = rec.get("stale") or {}
    if stale.get("reasons"):
        extra += (
            "<section><h2>Stale secondary source</h2>"
            f"<p>{escape('; '.join(stale.get('reasons') or []))}</p>"
            "<p class=\"muted\">The client value remains primary; do not treat the secondary snapshot as current.</p>"
            "</section>"
        )

    body = f"""
<h1>{escape(kind.title())} {ident} — {escape(name)}</h1>
{_badge(rec['availability'])}
{banner}
{extra}
<section><h2>Fields</h2><table>{field_rows}</table></section>
<section><h2>Missing / gaps</h2><p><strong>Missing:</strong> {escape(missing)}<br><strong>Gaps:</strong> {escape(gaps)}</p></section>
<section><h2>Provenance</h2><table><tr><th>Field</th><th>Source</th><th>Status</th><th>Build</th><th>Locale</th></tr>{prov_rows}</table></section>
<p><a href="/">Search</a> · <a href="/api/v1/{kind}s/{ident}">JSON</a></p>
"""
    return 200, _html_page(f"{kind} {ident}", body)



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
}
_QUEST_LAYER_CHIP = {"world": "QuestieDB", "client": "Client export", "derived": "Derived"}


def _quest_na_html(prov: dict) -> str:
    reason = prov.get("reason") or ""
    return f'<span class="missing">not available</span>' + (f" — {_qescape(reason)}" if reason else "")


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


def _quest_html(conn: sqlite3.Connection, ident: int, rec: dict) -> tuple[int, str]:
    banner = _banner_html(conn)
    world = rec.get("world") or {}
    pin_note = world.get("pin_note") or ""
    pin_html = f'<p class="pin-note">{_qescape(pin_note)}</p>' if pin_note else ""
    if rec["availability"] == "not_available":
        body = f"<h1>Not available</h1><p>No quest record with ID {ident}.</p>{pin_html}{banner}"
        return 404, _html_page(f"quest {ident} not available", body)

    fields = rec["fields"]
    prov = rec["provenance"]
    title = fields.get("title")

    def chip(field_name: str) -> str:
        layer = (prov.get(field_name) or {}).get("layer")
        label = _QUEST_LAYER_CHIP.get(layer or "", "")
        return f'<span class="source-chip">{_qescape(label)}</span>' if label else ""

    def row(label: str, field_name: str, value_html: str) -> str:
        return f"<tr><th>{_qescape(label)}{chip(field_name)}</th><td>{value_html}</td></tr>"

    def scalar(field_name: str, value: object) -> str:
        if value is None:
            return _quest_na_html(prov.get(field_name) or {})
        return _qescape(str(value))

    # Plain-language first line, built from names/numbers only.
    if rec["layers"].get("world") == "not_available":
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
        if fields.get("zone_id") is not None:
            bits.append(f"in zone {fields['zone_id']}")
        giver_names = [e["name"] for e in fields["givers"]["npcs"] + fields["givers"]["objects"] + fields["givers"]["items"] if e.get("name")]
        finisher_names = [e["name"] for e in fields["finishers"]["npcs"] + fields["finishers"]["objects"] + fields["finishers"]["items"] if e.get("name")]
        sentence = " ".join(bits)
        if giver_names:
            sentence += f" — given by {giver_names[0]}"
        if finisher_names:
            sentence += f"{', ' if giver_names else ' — '}finished by {finisher_names[0]}"
        first_line = sentence + "."

    zone_value: str
    if fields.get("zone_id") is None:
        zone_value = _quest_na_html(prov.get("zone_id") or {})
    elif fields["zone_id"] == 0:
        zone_value = "Zone not recorded (ID 0)"
    else:
        zone_reason = "Zone names are not resolved in this release; the zone is shown as its raw ID."
        zone_value = f"{fields['zone_id']} — {_qescape(zone_reason)}"

    rows: list[str] = []
    rows.append(row("Title", "title", scalar("title", title)))
    rows.append(row("Level", "level", scalar("level", fields.get("level"))))
    rows.append(row("Zone", "zone_id", zone_value))
    rows.append(row("Objective", "objective_text", scalar("objective_text", fields.get("objective_text"))))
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
        items = []
        for rel in related:
            label = _QUEST_RELATION_LABELS.get(rel["relation_type"], "Related quest")
            name = _qescape(rel.get("title") or f"Quest {rel['id']}")
            items.append(f'<li>{_qescape(label)}: <a href="/quests/{rel["id"]}">{name}</a></li>')
        related_html = f"<ul>{''.join(items)}</ul>"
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
    rows.append(row("Linked items", "linked_items", linked_html))
    rows.append(row("Rewards", "rewards", _quest_na_html(prov.get("rewards") or {})))
    if fields.get("in_client_questv2"):
        client_html = "Listed in this client export's QuestV2 table."
    else:
        gap_reason = (
            "This quest is in the QuestieDB import but not in this client export's QuestV2 table "
            f"(build pin gap: {world.get('target_build')} vs {(rec.get('build') or {}).get('version')})."
        )
        client_html = "Not listed in this client export's QuestV2 table. " + _qescape(gap_reason)
    rows.append(row("In this client export", "in_client_questv2", client_html))

    prov_rows = ""
    for fname, p in prov.items():
        detail = (
            f"{_qescape(p.get('source') or '—')} · layer {_qescape(p.get('layer') or '—')} · "
            f"build {_qescape(p.get('build') or '—')} · status {_qescape(p.get('status') or '—')}"
        )
        if p.get("status") == "not_available" and p.get("reason"):
            detail += f" · {_qescape(p['reason'])}"
        prov_rows += f"<tr><th>{_qescape(fname)}</th><td>{detail}</td></tr>"

    h1_name = _qescape(title) if title else "not available"
    body = f"""
<h1>Quest {ident} — {h1_name}</h1>
<p>{_qescape(first_line)}</p>
{_badge(rec['availability'])}
{pin_html}
{banner}
<section><h2>Details</h2><table>{''.join(rows)}</table></section>
<details><summary>Where this came from</summary><table>{prov_rows}</table></details>
<p><a href="/">Search</a> · <a href="/api/v1/quests/{ident}">JSON</a></p>
"""
    return 200, _html_page(f"quest {ident}", body)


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


_CLAIM_TEXT_FIELDS = ("subtext", "description", "aura_description")


def _claim_label(field: str) -> str:
    """Lower-case field label for a sentence ("Item level" -> "item level")."""
    return _ask_label(field).lower().replace(" id", "")


def _claim_value(field: str, value: object) -> str:
    if field == "quality_id":
        quality = ask_engine.quality_name(value)
        return quality if quality else f"id {value}"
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
                "name": fields.get("name") or f"{kind} {candidate.get('id')}",
                "item_level": fields.get("item_level"),
                "quality_id": quality_id,
                "quality": ask_engine.quality_name(quality_id),
                "deprecated": ask_engine.is_deprecated_name(fields.get("name")),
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
    main = f"No match in build {version}"
    body = f'No item or spell matched "{query}" in build {version}. Reported, not guessed.'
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


def _ask_view(conn: sqlite3.Connection, query: str) -> dict:
    """Project the deterministic ask engine onto a stable JSON shape.

    The HTTP route is single-turn and stateless: it calls ``ask.ask`` with no
    session, so there is no follow-up/correction carry-over between requests
    (that lives in the CLI ``--session`` state). The engine is imported
    unchanged; this only shapes its result into ``main``/``body``/``trace`` and
    the build/provenance fields the other routes already carry. A miss is data,
    not an HTTP error, so the caller still returns 200.
    """
    result = ask_engine.ask(conn, query)
    status = result.get("status")
    intent = result.get("intent")
    build, hotfix, exported_at = _ask_build(schema.meta(conn))

    if status in ("answered", "partial") and intent in ("compare.items", "compare.spells"):
        main, body, trace = _ask_compare_view(result, build, hotfix)
    elif intent == "rank.items" and status in ("answered", "not_found"):
        main, body, trace = _ask_rank_view(result, build, hotfix)
    elif status in ("answered", "partial") and intent in ("item.fact", "spell.fact"):
        main, body, trace = _ask_fact_view(conn, result, build, hotfix)
    elif status == "not_found":
        main, body, trace = _ask_not_found_view(result, query, build, hotfix)
    elif status == "ambiguous":
        main, body, trace = _ask_ambiguous_view(result, build, hotfix)
    else:
        main, body, trace = _ask_clarify_view(result, build, hotfix)

    return {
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
        "session_mode": "stateless",
        "session_note": (
            "HTTP ask is single-turn; follow-up/correction resolution is CLI-only "
            "(--session). No LLM or freeform generation is used."
        ),
        "build": build,
        "hotfix": hotfix,
        "exported_at": exported_at,
    }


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
    db_path = ""
    audit_path = ""
    log_path = ""
    secondary_db = ""
    fts_db = ""
    world_db = ""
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

    def _quest_record(self, conn: sqlite3.Connection, ident: int) -> dict | None:
        """Quest record, or None when the world layer is unavailable."""
        wconn = self._open_world()
        if wconn is None:
            return None
        try:
            return schema.quest(conn, wconn, ident)
        except sqlite3.Error:
            return None
        finally:
            wconn.close()

    def _handle_get(self) -> None:
        parsed = urlparse(self.path)
        path = parsed.path
        qs = parse_qs(parsed.query)
        fts_conn: sqlite3.Connection | None = None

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

            if path == "/":
                body = (
                    "<h1>Notthott vertical slice</h1>"
                    "<p>Read-only item/spell reference for one pinned build. "
                    "Search by name or ID; detail pages show provenance and explicit gaps.</p>"
                    + _search_html(conn, "", fts_conn)
                )
                self._send_html(200, _html_page("Notthott", body))
                return

            if path == "/search":
                query = self._one(qs, "q")
                self._send_html(200, _html_page("Search", _search_html(conn, query, fts_conn)))
                return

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
                rows = fts.search(fts_conn, query, limit) if fts_conn is not None else _search_rows(conn, query, limit)
                total = fts.search_total(fts_conn, query) if fts_conn is not None else _search_total(conn, query)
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

            if path == "/api/v1/manifest":
                self._send_json(manifest.build_manifest(conn))
                return

            if path == "/api/v1/ask":
                query = self._one(qs, "q")
                if not query.strip():
                    self._send_json({"error": "query_required"}, 400)
                    return
                self._send_json(_ask_view(conn, query))
                return

            if path.startswith("/api/v1/items/") or path.startswith("/api/v1/spells/"):
                kind = "item" if path.startswith("/api/v1/items/") else "spell"
                try:
                    ident = int(path.rsplit("/", 1)[1])
                except ValueError:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                if ident < 1:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = self._detail_record(conn, kind, ident)
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/quests/"):
                try:
                    ident = int(path.rstrip("/").rsplit("/", 1)[1])
                except ValueError:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                if ident < 1:
                    self._send_json({"error": "invalid_id"}, 400)
                    return
                rec = self._quest_record(conn, ident)
                if rec is None:
                    self._send_json({"error": "world_unavailable"}, 503)
                    return
                status = 404 if rec["availability"] == "not_available" else 200
                self._send_json(rec, status)
                return

            if path.startswith("/api/v1/"):
                self._send_json({"error": "not_found"}, 404)
                return

            if path.startswith("/items/") or path.startswith("/spells/"):
                kind = "item" if path.startswith("/items/") else "spell"
                try:
                    ident = int(path.rstrip("/").rsplit("/", 1)[1])
                except ValueError:
                    self._send_html(404, _html_page("Not found", "<p>Not found.</p>"))
                    return
                rec = self._detail_record(conn, kind, ident)
                status, body = _detail_html(conn, kind, ident, rec)
                self._send_html(status, body)
                return

            if path.startswith("/quests/"):
                try:
                    ident = int(path.rstrip("/").rsplit("/", 1)[1])
                except ValueError:
                    self._send_html(400, _html_page("Bad request", "<p>Invalid quest ID.</p>"))
                    return
                if ident < 1:
                    self._send_html(400, _html_page("Bad request", "<p>Invalid quest ID.</p>"))
                    return
                rec = self._quest_record(conn, ident)
                if rec is None:
                    self._send_html(
                        503,
                        _html_page("Unavailable", "<p>World layer unavailable (world_unavailable).</p>"),
                    )
                    return
                status, body = _quest_html(conn, ident, rec)
                self._send_html(status, body)
                return

            if path == "/corrections":
                body = (
                    "<h1>Corrections</h1>"
                    "<p class=\"muted\">Submit a correction proposal. It is recorded as open; "
                    "it does not change the source database or an oracle.</p>"
                    '<form method="post" action="/corrections">'
                    "<label>Kind<select name=\"kind\"><option value=\"item\">Item</option>"
                    "<option value=\"spell\">Spell</option></select></label>"
                    "<label>Record ID<input name=\"id\" type=\"number\" min=\"1\" required></label>"
                    "<label>Field<input name=\"field\" required "
                    "placeholder=\"item: description / spell: description\"></label>"
                    "<label>Current value (optional)<input name=\"current\"></label>"
                    "<label>Proposed value<textarea name=\"proposed\" required></textarea></label>"
                    "<label>Evidence (URL or quote)<textarea name=\"evidence\" required></textarea></label>"
                    "<label>Notes<textarea name=\"notes\"></textarea></label>"
                    "<button type=\"submit\">Submit correction</button></form>"
                )
                self._send_html(200, _html_page("Corrections", body))
                return

            if path == "/admin/corrections":
                self._send_html(200, _html_page("Corrections", _admin_html(Path(self.audit_path))))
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
        if not _is_api_path(path):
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
) -> ThreadingHTTPServer:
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
