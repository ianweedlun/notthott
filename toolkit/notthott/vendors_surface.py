"""Held-data Parity Slice 2: Vendors (/vendors, /vendors/{id}, /items/{id} #sold-by, API).

Reads ONLY the Oracle v1.3+ synthesis tables (``oracle_vendors``,
``oracle_vendor_stock``, ``oracle_meta``, ``npcs``) and the pinned client
export (``ItemSparse``, ``GlobalStrings``, ``UiMapAssignment``) — never
queries raw world layers directly.
"""

from __future__ import annotations

from collections.abc import Mapping
import json
import sqlite3
from html import escape
from typing import TYPE_CHECKING, Any

from . import schema

if TYPE_CHECKING:
    from .routes import RequestContext

CAP_ROWS = 100
DEFAULT_PAGE_SIZE = 50
MAX_PAGE_SIZE = 200

EG_ATTRIBUTION = (
    "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."
)
EG_DRAWER_ATTRIBUTION = (
    "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0. "
    "Reformatted into SQLite; no values altered."
)


def _parse_version(raw: str | None) -> tuple[int, ...]:
    if not raw:
        return (0, 0)
    parts: list[int] = []
    for piece in str(raw).strip().lstrip("v").split("."):
        try:
            parts.append(int(piece))
        except ValueError:
            break
    while len(parts) < 2:
        parts.append(0)
    return tuple(parts)


def _has_table(conn: sqlite3.Connection | None, name: str) -> bool:
    if conn is None:
        return False
    row = conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (name,)
    ).fetchone()
    return row is not None


def _meta_dict(oconn: sqlite3.Connection | None) -> dict[str, str]:
    if oconn is None or not _has_table(oconn, "oracle_meta"):
        return {}
    return {
        str(r[0]): str(r[1])
        for r in oconn.execute("SELECT key, value FROM oracle_meta").fetchall()
    }


def _json_loads(raw: str | None, default: Any) -> Any:
    if not raw:
        return default
    try:
        return json.loads(raw)
    except (ValueError, TypeError):
        return default


def is_vendor_oracle_ready(
    oconn: sqlite3.Connection | None,
) -> tuple[bool, str | None, dict[str, str]]:
    """Return ``(ready, reason, meta)`` for the Oracle v1.3+ vendor tables."""
    if oconn is None:
        return False, "oracle_absent", {}
    meta = _meta_dict(oconn)
    rules_version = meta.get("rules_version")
    if (
        not _has_table(oconn, "oracle_vendors")
        or not _has_table(oconn, "oracle_vendor_stock")
        or _parse_version(rules_version) < (1, 3)
    ):
        return False, "oracle_v1_3_required", meta
    surface_states = _json_loads(meta.get("surface_states_json"), {})
    if isinstance(surface_states, dict) and surface_states.get("vendors") == "unavailable":
        return False, "eglink_unavailable", meta
    return True, None, meta


def load_standing_map(client_conn: sqlite3.Connection | None) -> dict[str, dict[str, Any]]:
    """Load reputation standing labels 1–8 from ``client:GlobalStrings``.

    Grounded in ``GlobalStrings.BaseTag = 'FACTION_STANDING_LABEL1'..'8'``.
    Never invents labels when ``GlobalStrings`` is absent.
    """
    if client_conn is None or not _has_table(client_conn, "GlobalStrings"):
        return {}
    tags = [f"FACTION_STANDING_LABEL{i}" for i in range(1, 9)]
    placeholders = ",".join("?" for _ in tags)
    rows = client_conn.execute(
        f"SELECT ID, BaseTag, TagText_lang FROM GlobalStrings WHERE BaseTag IN ({placeholders})",
        tags,
    ).fetchall()
    out: dict[str, dict[str, Any]] = {}
    for row in rows:
        tag = str(row[1])
        key = tag.removeprefix("FACTION_STANDING_LABEL")
        label = str(row[2] or "").strip()
        if key.isdigit() and label:
            out[key] = {
                "label": label,
                "provenance": f"client:GlobalStrings.{tag}",
                "string_id": int(row[0]) if row[0] is not None else None,
            }
    return out


def decode_costs(
    costs_raw: dict[str, Any] | None,
    standing_map: dict[str, dict[str, Any]],
) -> list[dict[str, Any]]:
    """Decode raw standing-keyed copper costs using ``standing_map``."""
    if not isinstance(costs_raw, dict):
        return []
    out: list[dict[str, Any]] = []
    for k in sorted(costs_raw.keys(), key=lambda x: (0, int(x)) if str(x).isdigit() else (1, str(x))):
        ks = str(k)
        val = costs_raw[k]
        try:
            copper = int(val)
        except (TypeError, ValueError):
            continue
        entry = standing_map.get(ks)
        if entry:
            out.append(
                {
                    "key": ks,
                    "standing": entry["label"],
                    "copper": copper,
                    "provenance": entry["provenance"],
                }
            )
        else:
            out.append(
                {
                    "key": ks,
                    "standing": None,
                    "copper": copper,
                    "provenance": "raw_unmapped",
                }
            )
    return out


def format_copper_amount(copper: int) -> str:
    """Format an integer copper amount as ``Xg Ys Zc``."""
    if copper <= 0:
        return "0c"
    g = copper // 10000
    s = (copper % 10000) // 100
    c = copper % 100
    parts: list[str] = []
    if g:
        parts.append(f"{g:,}g")
    if s:
        parts.append(f"{s}s")
    if c or not parts:
        parts.append(f"{c}c")
    return " ".join(parts)


def format_buy_price(copper: int | None) -> str:
    if copper is None or copper <= 0:
        return "no buy price in client export"
    return format_copper_amount(int(copper))


def format_costs_html(costs_decoded: list[dict[str, Any]]) -> str:
    if not costs_decoded:
        return '<span class="muted">—</span>'
    parts: list[str] = []
    for c in costs_decoded:
        label = c["standing"] if c.get("standing") else f"standing {c['key']}"
        parts.append(f"{escape(label)}: {escape(format_copper_amount(c['copper']))}")
    return ", ".join(parts)


def _resolve_item_names(
    client_conn: sqlite3.Connection | None, item_ids: set[int]
) -> dict[int, str]:
    if client_conn is None or not item_ids or not _has_table(client_conn, "ItemSparse"):
        return {}
    ids = sorted(item_ids)
    out: dict[int, str] = {}
    for i in range(0, len(ids), 400):
        chunk = ids[i : i + 400]
        ph = ",".join("?" for _ in chunk)
        rows = client_conn.execute(
            f"SELECT ID, Display_lang FROM ItemSparse WHERE ID IN ({ph})", chunk
        ).fetchall()
        for r in rows:
            if r[1]:
                out[int(r[0])] = str(r[1])
    return out


def _resolve_uimap_zones(
    client_conn: sqlite3.Connection | None, ui_maps: set[int]
) -> dict[int, int]:
    if client_conn is None or not ui_maps or not _has_table(client_conn, "UiMapAssignment"):
        return {}
    ids = sorted(ui_maps)
    ph = ",".join("?" for _ in ids)
    rows = client_conn.execute(
        f"SELECT UiMapID, AreaID FROM UiMapAssignment WHERE UiMapID IN ({ph}) AND AreaID > 0 ORDER BY OrderIndex ASC, ID ASC",
        ids,
    ).fetchall()
    out: dict[int, int] = {}
    for r in rows:
        um = int(r[0])
        if um not in out:
            out[um] = int(r[1])
    return out


def _eg_pin_meta(meta: dict[str, str]) -> dict[str, Any]:
    inputs = _json_loads(meta.get("inputs_json"), {})
    eg_in = inputs.get("eglink") if isinstance(inputs, dict) else {}
    if not isinstance(eg_in, dict):
        eg_in = {}
    counters = _json_loads(meta.get("meta_counters_json"), {})
    if not isinstance(counters, dict):
        counters = {}
    return {
        "eg_build": eg_in.get("build"),
        "eg_retrieved_at": eg_in.get("retrieved_at"),
        "counters": counters,
    }


def _standing_summary_note(standing_map: dict[str, dict[str, Any]], key5_matches: int, key5_total: int) -> str:
    if standing_map:
        pairs = ", ".join(
            f"{k}={standing_map[k]['label']}"
            for k in ("4", "5", "6", "7")
            if k in standing_map
        )
        decode_note = f"Standing keys decoded from client GlobalStrings ({pairs})" if pairs else "Standing keys from client GlobalStrings"
    else:
        decode_note = "Standing keys raw (GlobalStrings absent)"
    if key5_total > 0:
        return f"{decode_note}; key 5 (Friendly) equals client ItemSparse.BuyPrice on {key5_matches:,}/{key5_total:,} vendor entries."
    return decode_note + "."


def query_vendors_index(
    oconn: sqlite3.Connection | None,
    *,
    page: int = 1,
    page_size: int = DEFAULT_PAGE_SIZE,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | None = None,
) -> dict[str, Any] | None:
    """Return ``/vendors`` and ``/api/v1/vendors`` data, or ``None`` when unavailable."""
    ready, _reason, meta = is_vendor_oracle_ready(oconn)
    if not ready or oconn is None:
        return None

    eg_meta = _eg_pin_meta(meta)
    counters = eg_meta["counters"]
    eg_build = eg_meta["eg_build"]

    all_rows = oconn.execute(
        "SELECT npc_id, name_oracle, entries_count, distinct_items, visits, "
        "sources_players, last_seen, repairs, positions_json "
        "FROM oracle_vendors ORDER BY npc_id ASC"
    ).fetchall()

    total = len(all_rows)
    positions_total = 0
    uimap_set: set[int] = set()
    repairs_count = 0
    empty_vendors = 0
    dates: list[str] = []

    for r in all_rows:
        pos = _json_loads(r[8], [])
        if isinstance(pos, list):
            positions_total += len(pos)
            for p in pos:
                if isinstance(p, dict) and p.get("uiMap") is not None:
                    uimap_set.add(int(p["uiMap"]))
        if int(r[7] or 0) == 1:
            repairs_count += 1
        if int(r[2] or 0) == 0:
            empty_vendors += 1
        if r[6]:
            dates.append(str(r[6]))

    stock_entries = int(
        counters.get("vendor_stock_entries")
        or oconn.execute("SELECT COUNT(*) FROM oracle_vendor_stock").fetchone()[0]
    )
    distinct_items = int(
        counters.get("vendor_distinct_items")
        or oconn.execute("SELECT COUNT(DISTINCT item_id) FROM oracle_vendor_stock").fetchone()[0]
    )
    key5_matches = int(counters.get("vendor_key5_matches") or 0)
    key5_total = int(counters.get("vendor_key5_total") or 0)

    offset = (page - 1) * page_size
    page_rows = all_rows[offset : offset + page_size]

    api_rows: list[dict[str, Any]] = []
    for r in page_rows:
        pos = _json_loads(r[8], [])
        pos_cnt = len(pos) if isinstance(pos, list) else 0
        api_rows.append(
            {
                "npc_id": int(r[0]),
                "name": str(r[1]) if r[1] is not None else None,
                "entries_count": int(r[2] or 0),
                "distinct_items": int(r[3] or 0),
                "visits": int(r[4]) if r[4] is not None else None,
                "sources": int(r[5]) if r[5] is not None else None,
                "last_seen": str(r[6]) if r[6] is not None else None,
                "repairs": bool(int(r[7] or 0)),
                "positions_count": pos_cnt,
                "layer": "world:eglink",
                "target_build": eg_build,
            }
        )

    counts = {
        "vendors": total,
        "stock_entries": stock_entries,
        "distinct_items": distinct_items,
        "positions": positions_total,
        "maps": len(uimap_set),
        "repair_vendors": repairs_count,
        "empty_vendors": empty_vendors,
        "key5_matches": key5_matches,
        "key5_total": key5_total,
    }
    layers = {
        "world:eglink": "available",
        "client": "available" if client_conn is not None else "unavailable",
    }
    api = {
        "kind": "vendor_index",
        "total": total,
        "page": page,
        "page_size": page_size,
        "counts": counts,
        "rows": api_rows,
        "layers": layers,
        "attribution": EG_ATTRIBUTION,
    }
    return {
        "api": api,
        "all_rows": all_rows,
        "meta": {
            "eg_build": eg_build,
            "eg_retrieved_at": eg_meta["eg_retrieved_at"],
            "client_build": client_build,
            "min_date": min(dates) if dates else None,
            "max_date": max(dates) if dates else None,
        },
    }


def query_vendor_record(
    oconn: sqlite3.Connection | None,
    npc_id: int,
    *,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | None = None,
    client_meta: dict[str, str] | None = None,
) -> dict[str, Any]:
    """Return vendor record context for ``/vendors/{npc_id}`` and ``/api/v1/vendors/{npc_id}``."""
    ready, reason, meta = is_vendor_oracle_ready(oconn)
    if not ready or oconn is None:
        return {
            "status": "unavailable",
            "reason": reason,
            "client_build": client_build,
        }

    row = oconn.execute(
        "SELECT npc_id, name_oracle, vendor_present, entries_count, distinct_items, "
        "visits, sources_players, last_seen, repairs, positions_json, rules_version "
        "FROM oracle_vendors WHERE npc_id = ?",
        (npc_id,),
    ).fetchone()
    if row is None:
        npc_exists = False
        if _has_table(oconn, "npcs"):
            npc_exists = (
                oconn.execute("SELECT 1 FROM npcs WHERE id = ?", (npc_id,)).fetchone()
                is not None
            )
        return {
            "status": "not_found",
            "npc_exists": npc_exists,
        }

    eg_meta = _eg_pin_meta(meta)
    counters = eg_meta["counters"]
    eg_build = eg_meta["eg_build"]
    standing_map = load_standing_map(client_conn)

    stock_rows = oconn.execute(
        "SELECT item_id, stack, costs_json, entry_sources, client_buy_price, price_key5_match "
        "FROM oracle_vendor_stock WHERE npc_id = ? ORDER BY item_id ASC",
        (npc_id,),
    ).fetchall()

    item_ids = {int(sr[0]) for sr in stock_rows}
    item_names = _resolve_item_names(client_conn, item_ids)

    stock_api: list[dict[str, Any]] = []
    for sr in stock_rows:
        iid = int(sr[0])
        costs_raw = _json_loads(sr[2], {})
        if not isinstance(costs_raw, dict):
            costs_raw = {}
        costs_dec = decode_costs(costs_raw, standing_map)
        bp = int(sr[4]) if sr[4] is not None else None
        k5 = bool(int(sr[5])) if sr[5] is not None else None
        stock_api.append(
            {
                "item_id": iid,
                "name": item_names.get(iid),
                "stack": int(sr[1]) if sr[1] is not None else None,
                "costs_raw": costs_raw,
                "costs_decoded": costs_dec,
                "client_buy_price": bp,
                "price_key5_match": k5,
                "entry_sources": int(sr[3]) if sr[3] is not None else None,
            }
        )

    raw_positions = _json_loads(row[9], [])
    if not isinstance(raw_positions, list):
        raw_positions = []
    uimap_ids = {
        int(p["uiMap"])
        for p in raw_positions
        if isinstance(p, dict) and p.get("uiMap") is not None
    }
    uimap_zones = _resolve_uimap_zones(client_conn, uimap_ids)
    positions_api: list[dict[str, Any]] = []
    for p in raw_positions:
        if not isinstance(p, dict):
            continue
        um = int(p["uiMap"]) if p.get("uiMap") is not None else None
        positions_api.append(
            {
                "ui_map": um,
                "map_x": float(p["mapX"]) if p.get("mapX") is not None else None,
                "map_y": float(p["mapY"]) if p.get("mapY") is not None else None,
                "world_x": float(p["worldX"]) if p.get("worldX") is not None else None,
                "world_y": float(p["worldY"]) if p.get("worldY") is not None else None,
                "zone_id": uimap_zones.get(um) if um is not None else None,
            }
        )

    entries_count = int(row[3] or 0)
    availability = "available" if entries_count > 0 else "partial"
    missing: list[str] = [] if entries_count > 0 else ["stock"]
    gaps: list[str] = [] if entries_count > 0 else ["stock_not_recorded"]

    cm = client_meta or {}
    if not cm and client_conn is not None and _has_table(client_conn, "_meta"):
        cm = {
            str(r[0]): str(r[1])
            for r in client_conn.execute("SELECT key, value FROM _meta").fetchall()
        }
    c_build = schema.normalize_client_build(client_build) or cm.get("build_version") or cm.get("build")
    build_obj = {
        "version": c_build,
        "build_key": cm.get("build_key") or None,
        "locale": cm.get("locale"),
        "source": cm.get("source"),
    }
    hotfix_obj = schema.read_hotfix_pin(cm, client_conn)
    exported_at = cm.get("exported_at")

    eg_pin_meta = {
        "layer": "world:eglink",
        "source_commit": "36695d33",
        "target_build": eg_build,
        "retrieved_at": eg_meta["eg_retrieved_at"],
    }
    fields = {
        "name": str(row[1]) if row[1] is not None else None,
        "entries_count": entries_count,
        "distinct_items": int(row[4] or 0),
        "visits": int(row[5]) if row[5] is not None else None,
        "sources": int(row[6]) if row[6] is not None else None,
        "last_seen": str(row[7]) if row[7] is not None else None,
        "repairs": bool(int(row[8] or 0)),
    }
    provenance = {
        "name": {
            "layer": "oracle",
            "source": "oracle:npcs.name",
            "status": "available",
            "build": eg_build,
        },
        "stock": {
            "layer": "world:eglink",
            "source": "world:eglink.vendors.entries_json",
            "status": "available" if entries_count else "not_available",
            "build": eg_build,
        },
        "client_buy_price": {
            "layer": "client",
            "source": "client:ItemSparse.BuyPrice",
            "status": "available",
            "build": c_build,
        },
        "standing_decode": {
            "layer": "client" if standing_map else "derived",
            "source": "client:GlobalStrings.FACTION_STANDING_LABEL1-8",
            "status": "available" if standing_map else "not_available",
            "build": c_build,
        },
    }
    api = {
        "kind": "vendor",
        "id": int(npc_id),
        "build": build_obj,
        "hotfix": hotfix_obj,
        "exported_at": exported_at,
        "layers": {
            "world:eglink": "available",
            "client": "available" if client_conn is not None else "unavailable",
        },
        "availability": availability,
        "fields": fields,
        "missing": missing,
        "provenance": provenance,
        "gaps": gaps,
        "stock": stock_api,
        "positions": positions_api,
        "attribution": EG_ATTRIBUTION,
    }
    return {
        "status": "ok",
        "api": api,
        "meta": {
            "eg_build": eg_build,
            "eg_retrieved_at": eg_meta["eg_retrieved_at"],
            "client_build": c_build,
            "key5_matches": int(counters.get("vendor_key5_matches") or 0),
            "key5_total": int(counters.get("vendor_key5_total") or 0),
            "standing_map": standing_map,
        },
    }


def item_sold_by_context(
    oconn: sqlite3.Connection | None,
    item_id: int,
    *,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | Mapping[str, Any] | None = None,
) -> dict[str, Any]:
    """Build ``sold_by`` context for ``/items/{id}`` and ``/api/v1/items/{id}``."""
    norm_build = schema.normalize_client_build(client_build)
    ready, reason, meta = is_vendor_oracle_ready(oconn)
    if not ready or oconn is None:
        return {
            "api": {
                "availability": "unavailable",
                "count": 0,
                "distinct_items_in_sample": 0,
                "key5_matches": 0,
                "key5_total": 0,
                "rows": [],
                "layers": {"world:eglink": "unavailable"},
                "attribution": EG_ATTRIBUTION,
            },
            "meta": {
                "reason": reason,
                "eg_build": None,
                "eg_retrieved_at": None,
                "client_build": norm_build,
                "standing_map": {},
            },
        }

    eg_meta = _eg_pin_meta(meta)
    counters = eg_meta["counters"]
    eg_build = eg_meta["eg_build"]
    standing_map = load_standing_map(client_conn)

    distinct_items = int(
        counters.get("vendor_distinct_items")
        or oconn.execute("SELECT COUNT(DISTINCT item_id) FROM oracle_vendor_stock").fetchone()[0]
    )
    key5_matches = int(counters.get("vendor_key5_matches") or 0)
    key5_total = int(counters.get("vendor_key5_total") or 0)

    qrows = oconn.execute(
        "SELECT s.npc_id, v.name_oracle, s.stack, s.costs_json, s.entry_sources, "
        "s.client_buy_price, s.price_key5_match, v.visits, v.sources_players "
        "FROM oracle_vendor_stock s "
        "JOIN oracle_vendors v ON v.npc_id = s.npc_id "
        "WHERE s.item_id = ? ORDER BY s.npc_id ASC",
        (item_id,),
    ).fetchall()

    rows_api: list[dict[str, Any]] = []
    for r in qrows:
        costs_raw = _json_loads(r[3], {})
        if not isinstance(costs_raw, dict):
            costs_raw = {}
        rows_api.append(
            {
                "npc_id": int(r[0]),
                "name": str(r[1]) if r[1] is not None else None,
                "stack": int(r[2]) if r[2] is not None else None,
                "costs_raw": costs_raw,
                "costs_decoded": decode_costs(costs_raw, standing_map),
                "client_buy_price": int(r[5]) if r[5] is not None else None,
                "price_key5_match": bool(int(r[6])) if r[6] is not None else None,
                "entry_sources": int(r[4]) if r[4] is not None else None,
                "visits": int(r[7]) if r[7] is not None else None,
                "sources": int(r[8]) if r[8] is not None else None,
            }
        )

    avail = "available" if rows_api else "empty"
    return {
        "api": {
            "availability": avail,
            "count": len(rows_api),
            "distinct_items_in_sample": distinct_items,
            "key5_matches": key5_matches,
            "key5_total": key5_total,
            "rows": rows_api,
            "layers": {"world:eglink": "available"},
            "attribution": EG_ATTRIBUTION,
        },
        "meta": {
            "reason": None,
            "eg_build": eg_build,
            "eg_retrieved_at": eg_meta["eg_retrieved_at"],
            "client_build": norm_build,
            "standing_map": standing_map,
        },
    }


def query_item_sold_by(
    oconn: sqlite3.Connection | None,
    item_id: int,
    *,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | None = None,
) -> dict[str, Any]:
    return item_sold_by_context(
        oconn, item_id, client_conn=client_conn, client_build=client_build
    )["api"]


def render_vendors_index_html(ctx: dict[str, Any]) -> str:
    """Render HTML body for ``GET /vendors``."""
    api = ctx["api"]
    meta = ctx["meta"]
    counts = api["counts"]
    all_rows = ctx["all_rows"]

    eg_build = meta.get("eg_build") or "—"
    client_build = meta.get("client_build") or "—"
    min_date = meta.get("min_date") or "—"
    max_date = meta.get("max_date") or "—"
    date_span = f"{min_date} to {max_date}" if min_date != "—" else "—"

    crumb = '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>Vendors</div>'
    lead = (
        f'<p class="sources-lead">{counts["vendors"]:,} vendors recorded by players through EG Link '
        f'(build {escape(str(eg_build))}; 1–3 players per vendor; collected {escape(date_span)}). '
        f"A sparse sample, not a complete vendor census.</p>"
        f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
        f'<p class="sources-builds">Layer build: <span class="mono">world:eglink {escape(str(eg_build))}</span> '
        f'(served client <span class="mono">{escape(str(client_build))}</span>).</p>'
    )
    strip = (
        f'<p class="sources-sample-lead">'
        f'{counts["vendors"]:,} vendors · {counts["stock_entries"]:,} stock entries · '
        f'{counts["distinct_items"]:,} distinct items · {counts["positions"]:,} recorded positions on '
        f'{counts["maps"]:,} maps · {counts["repair_vendors"]:,} repair vendors · '
        f'{counts["empty_vendors"]:,} vendor with no stock entries'
        f"</p>"
    )

    tbody = ""
    for r in all_rows:
        nid = int(r[0])
        name = str(r[1]) if r[1] else f"Vendor #{nid}"
        entries = int(r[2] or 0)
        dist = int(r[3] or 0)
        visits = str(r[4]) if r[4] is not None else "—"
        sources = str(r[5]) if r[5] is not None else "—"
        last_seen = str(r[6]) if r[6] is not None else "—"
        repairs = "yes" if int(r[7] or 0) == 1 else "no"
        tbody += (
            f'<tr><td><a href="/vendors/{nid}">{escape(name)}</a> '
            f'<span class="muted">(<a href="/npcs/{nid}">NPC #{nid}</a>)</span></td>'
            f'<td class="num">{entries:,}</td>'
            f'<td class="num">{dist:,}</td>'
            f'<td class="num">{escape(visits)}</td>'
            f'<td class="num">{escape(sources)}</td>'
            f'<td class="mono">{escape(last_seen)}</td>'
            f"<td>{repairs}</td></tr>"
        )

    table = (
        '<div class="sources-tablewrap"><table class="sources-table">'
        "<thead><tr><th>Vendor</th><th>Stock entries</th><th>Distinct items</th>"
        "<th>Visits</th><th>Players (sources)</th><th>Last seen</th><th>Repairs</th></tr></thead>"
        f"<tbody>{tbody}</tbody></table></div>"
    )

    drawer = (
        "<details><summary>How this is counted</summary>"
        '<table class="provt">'
        "<tr><th>vendor</th><td>One row in EG Link <code>vendors</code> table.</td></tr>"
        "<tr><th>entry</th><td>One <code>item:*</code> key in <code>entries_json</code>.</td></tr>"
        "<tr><th>players / visits</th><td>Per-record <code>sources</code> and <code>visits</code> counts.</td></tr>"
        "<tr><th>completeness</th><td>Not a complete vendor list; the client export has no NPC vendor stock table in this export's census.</td></tr>"
        f"<tr><th>build gap</th><td>EG Link target {escape(str(eg_build))} vs served client {escape(str(client_build))}.</td></tr>"
        f"<tr><th>attribution</th><td>{escape(EG_DRAWER_ATTRIBUTION)}</td></tr>"
        "</table></details>"
    )
    return f'<div class="wrap-detail">{crumb}<h1>Vendors</h1>{lead}{strip}{table}{drawer}</div>'


def render_vendor_detail_html(ctx: dict[str, Any], npc_id: int) -> str:
    """Render HTML body for ``GET /vendors/{npc_id}``."""
    api = ctx["api"]
    meta = ctx["meta"]
    fields = api["fields"]
    name = fields.get("name") or f"Vendor #{npc_id}"
    eg_build = meta.get("eg_build") or "—"
    client_build = meta.get("client_build") or "—"
    last_seen = fields.get("last_seen") or "—"
    visits = fields.get("visits") if fields.get("visits") is not None else 0
    sources = fields.get("sources") if fields.get("sources") is not None else 0
    repairs = "yes" if fields.get("repairs") else "no"
    standing_map = meta.get("standing_map") or {}
    key5_matches = meta.get("key5_matches", 0)
    key5_total = meta.get("key5_total", 0)

    crumb = (
        '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>'
        f'<a href="/vendors">Vendors</a><span class="sep" aria-hidden="true">›</span>NPC {npc_id}</div>'
    )
    strip = (
        f'<p class="sources-builds">NPC #{npc_id} · vendor · EG Link · '
        f'build <span class="mono">{escape(str(eg_build))}</span> '
        f'(served client <span class="mono">{escape(str(client_build))}</span>) · '
        f'last seen <span class="mono">{escape(str(last_seen))}</span> · '
        f'{visits} visits · {sources} {"player" if sources == 1 else "players"} · '
        f'repairs {repairs} · <a href="/npcs/{npc_id}">NPC record</a></p>'
    )
    lead = (
        f'<p class="sources-lead">Stock recorded by {sources} '
        f'{"player" if sources == 1 else "players"} over {visits} '
        f'{"visit" if visits == 1 else "visits"}. Sample, not complete stock.</p>'
        f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
    )

    stock = api["stock"]
    if not stock:
        stock_html = (
            '<div class="empty-note">'
            "No stock entries recorded for this vendor in EG Link (0 items). "
            "This is not a claim the vendor sells nothing."
            "</div>"
        )
    else:
        rows_html = ""
        for s in stock[:CAP_ROWS]:
            iid = s["item_id"]
            iname = s.get("name") or f"item #{iid}"
            bp_txt = format_buy_price(s.get("client_buy_price"))
            costs_html = format_costs_html(s.get("costs_decoded") or [])
            stack = str(s["stack"]) if s.get("stack") is not None else "—"
            esrc = str(s["entry_sources"]) if s.get("entry_sources") is not None else "—"
            rows_html += (
                f'<tr><td><a href="/items/{iid}">{escape(iname)}</a></td>'
                f'<td class="num">{escape(bp_txt)}</td>'
                f"<td>{costs_html}</td>"
                f'<td class="num">{escape(stack)}</td>'
                f'<td class="num">{escape(esrc)}</td></tr>'
            )
        note = _standing_summary_note(standing_map, key5_matches, key5_total)
        stock_html = (
            f'<p class="sources-sample-lead">{escape(note)}</p>'
            '<div class="sources-tablewrap"><table class="sources-table">'
            "<thead><tr><th>Item</th><th>Client buy price</th><th>Recorded costs</th>"
            "<th>Stack</th><th>Recorded by</th></tr></thead>"
            f"<tbody>{rows_html}</tbody></table></div>"
        )
        if len(stock) > CAP_ROWS:
            stock_html += (
                f'<p class="sources-foot">Showing first {CAP_ROWS} of {len(stock):,} — '
                f'full list in <a href="/api/v1/vendors/{npc_id}">JSON (/api/v1/vendors/{npc_id})</a>.</p>'
            )

    positions = api["positions"]
    pos_html = "<h2>Recorded positions (EG Link, approximate)</h2>"
    if not positions:
        pos_html += '<p class="sources-absent">No positions recorded for this vendor.</p>'
    else:
        items_li = ""
        for p in positions:
            mx = f"{p['map_x']:.4f}" if p.get("map_x") is not None else "—"
            my = f"{p['map_y']:.4f}" if p.get("map_y") is not None else "—"
            um = p.get("ui_map")
            zid = p.get("zone_id")
            if zid is not None:
                um_txt = f'<a href="/zones/{zid}">UiMap {um} (zone #{zid})</a>'
            else:
                um_txt = f"UiMap {um}" if um is not None else "UiMap —"
            items_li += f"<li><span class=\"mono\">{mx} / {my}</span> · {um_txt}</li>"
        pos_html += f"<ul>{items_li}</ul>"

    raw_samples = "; ".join(
        f"item #{s['item_id']}: {json.dumps(s['costs_raw'], sort_keys=True)}"
        for s in stock[:25]
        if s.get("costs_raw")
    )
    if len(stock) > 25:
        raw_samples += f" … ({len(stock)} total items in JSON)"
    if not raw_samples:
        raw_samples = "none"

    drawer = (
        "<details><summary>Where this came from</summary>"
        '<table class="provt">'
        f"<tr><th>layer pin</th><td>world:eglink 36695d33 (target {escape(str(eg_build))}) · retrieved {escape(str(meta.get('eg_retrieved_at') or '—'))} · served client {escape(str(client_build))}</td></tr>"
        f"<tr><th>attribution</th><td>{escape(EG_DRAWER_ATTRIBUTION)}</td></tr>"
        f"<tr><th>client price</th><td>client:ItemSparse.BuyPrice (tier 0, build {escape(str(client_build))})</td></tr>"
        f"<tr><th>standing decode</th><td>{escape(_standing_summary_note(standing_map, key5_matches, key5_total))}</td></tr>"
        f"<tr><th>raw costs preserved</th><td class=\"mono\">{escape(raw_samples)}</td></tr>"
        "<tr><th>conflicts</th><td>0 vendor conflicts recorded in the Oracle ledger.</td></tr>"
        "</table></details>"
    )

    return f'<div class="wrap-detail">{crumb}<h1>{escape(name)}</h1>{strip}{lead}{stock_html}{pos_html}{drawer}</div>'


def render_item_sold_by_section(ctx: dict[str, Any], item_id: int) -> str:
    """Render ``<section id="sold-by">`` for ``/items/{id}``."""
    api = ctx["api"]
    meta = ctx["meta"]
    avail = api["availability"]
    if avail == "unavailable":
        return (
            '<section id="sold-by" class="sources-sec">'
            "<h2>Sold by</h2>"
            '<div class="missing-note">'
            "<b>Vendor stock unavailable</b> — oracle synthesis does not include "
            "vendor stock (rules v1.3 required)."
            "</div></section>"
        )

    eg_build = meta.get("eg_build") or "—"
    client_build = meta.get("client_build") or "—"
    build_line = (
        f'<p class="sources-builds">Layer build: <span class="mono">world:eglink {escape(str(eg_build))}</span> '
        f'(served client <span class="mono">{escape(str(client_build))}</span>).</p>'
    )

    rows = api["rows"]
    if not rows:
        return (
            '<section id="sold-by" class="sources-sec">'
            "<h2>Sold by</h2>"
            f"{build_line}"
            '<div class="empty-note">'
            f'No recorded vendor in the EG Link sample sells this item ({api["distinct_items_in_sample"]:,} items recorded).'
            "</div>"
            f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
            "</section>"
        )

    tbody = ""
    for r in rows[:CAP_ROWS]:
        nid = r["npc_id"]
        vname = r.get("name") or f"Vendor #{nid}"
        bp_txt = format_buy_price(r.get("client_buy_price"))
        costs_html = format_costs_html(r.get("costs_decoded") or [])
        visits = str(r["visits"]) if r.get("visits") is not None else "—"
        sources = str(r["sources"]) if r.get("sources") is not None else "—"
        tbody += (
            f'<tr><td><a href="/vendors/{nid}">{escape(vname)}</a></td>'
            f'<td class="num">{escape(bp_txt)}</td>'
            f"<td>{costs_html}</td>"
            f'<td class="num">{escape(visits)}</td>'
            f'<td class="num">{escape(sources)}</td></tr>'
        )
    table = (
        '<div class="sources-tablewrap"><table class="sources-table">'
        "<thead><tr><th>Vendor</th><th>Client buy price</th><th>Recorded costs</th>"
        "<th>Visits</th><th>Players</th></tr></thead>"
        f"<tbody>{tbody}</tbody></table></div>"
    )
    foot = ""
    if len(rows) > CAP_ROWS:
        foot = (
            f'<p class="sources-foot">Showing first {CAP_ROWS} of {len(rows):,} — '
            f'full list in <a href="/api/v1/items/{item_id}">JSON (/api/v1/items/{item_id})</a>.</p>'
        )
    attr = f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
    return f'<section id="sold-by" class="sources-sec"><h2>Sold by</h2>{build_line}{table}{foot}{attr}</section>'


def sold_by_drawer_rows(ctx: dict[str, Any]) -> str:
    """Provenance rows for ``sold_by`` inside the item's ``Where this came from`` drawer."""
    api = ctx["api"]
    meta = ctx["meta"]
    if api["availability"] == "unavailable":
        return (
            "<tr><th>sold_by</th>"
            '<td colspan="5">Vendor stock unavailable — oracle synthesis does not include '
            "vendor stock (rules v1.3 required).</td></tr>"
        )
    eg_build = meta.get("eg_build") or "—"
    client_build = meta.get("client_build") or "—"
    standing_map = meta.get("standing_map") or {}
    note = _standing_summary_note(
        standing_map, api.get("key5_matches", 0), api.get("key5_total", 0)
    )
    raw_costs = "; ".join(
        f"npc #{r['npc_id']}: {json.dumps(r['costs_raw'], sort_keys=True)}"
        for r in (api.get("rows") or [])[:10]
        if r.get("costs_raw")
    )
    rows = (
        "<tr><th>sold_by layers</th>"
        f'<td colspan="5">world:eglink 36695d33 (target {escape(str(eg_build))}) · '
        f"retrieved {escape(str(meta.get('eg_retrieved_at') or '—'))} · served client {escape(str(client_build))}</td></tr>"
        "<tr><th>sold_by attribution</th>"
        f'<td colspan="5">{escape(EG_DRAWER_ATTRIBUTION)}</td></tr>'
        "<tr><th>sold_by standing keys</th>"
        f'<td colspan="5">{escape(note)}'
        + (f' Raw: <span class="mono">{escape(raw_costs)}</span>' if raw_costs else "")
        + "</td></tr>"
    )
    return rows


def handle_vendors_index(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    v_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cmeta = schema.meta(conn)
        cbuild = schema.normalize_client_build(cmeta.get("build_version") or cmeta.get("build"))
        v_ctx = query_vendors_index(
            v_oconn, page=1, page_size=200, client_conn=conn, client_build=cbuild
        )
    finally:
        if v_oconn is not None:
            v_oconn.close()
    drawer = _srv._banner_html(
        conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)
    )
    if v_ctx is None:
        unavail_body = (
            '<div class="wrap-detail">'
            '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>Vendors</div>'
            '<h1>Vendors</h1>'
            '<div class="missing-note"><b>Vendor stock unavailable</b> (vendor_layer_unavailable) — '
            'oracle synthesis does not include vendor stock (rules v1.3 required).</div></div>'
        )
        h._send_html(
            503,
            _srv._html_page(
                "Vendors unavailable",
                unavail_body,
                drawer_html=drawer,
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    v_body = render_vendors_index_html(v_ctx)
    h._send_html(
        200,
        _srv._html_page(
            "Vendors",
            v_body,
            drawer_html=drawer,
            icons_enabled=bool(h.icons_dir),
        ),
    )


def handle_vendor_page(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    raw_id = ctx.path.rstrip("/").rsplit("/", 1)[1]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    npc_id = _srv._parse_path_id(raw_id)
    if npc_id is None:
        h._send_html(400, _srv._html_page("Bad request", "<p>Invalid vendor NPC ID.</p>"))
        return
    v_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cmeta = schema.meta(conn)
        v_res = query_vendor_record(
            v_oconn,
            npc_id,
            client_conn=conn,
            client_build=cmeta.get("build_version") or cmeta.get("build"),
            client_meta=cmeta,
        )
    finally:
        if v_oconn is not None:
            v_oconn.close()
    drawer = _srv._banner_html(
        conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)
    )
    if v_res["status"] == "unavailable":
        unavail_body = (
            '<div class="wrap-detail">'
            '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>'
            '<a href="/vendors">Vendors</a></div>'
            f"<h1>Vendor #{npc_id}</h1>"
            '<div class="missing-note"><b>Vendor stock unavailable</b> (vendor_layer_unavailable) — '
            'oracle synthesis does not include vendor stock (rules v1.3 required).</div></div>'
        )
        h._send_html(
            503,
            _srv._html_page(
                "Vendor unavailable",
                unavail_body,
                drawer_html=drawer,
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    if v_res["status"] == "not_found":
        npc_link = (
            f' <a href="/npcs/{npc_id}">View NPC #{npc_id} record</a>.'
            if v_res.get("npc_exists")
            else ""
        )
        nf_body = (
            '<div class="wrap-detail">'
            '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>'
            f'<a href="/vendors">Vendors</a><span class="sep" aria-hidden="true">›</span>NPC {npc_id}</div>'
            f"<h1>Vendor #{npc_id} not found</h1>"
            f"<p>No recorded vendor with NPC ID {npc_id}.{npc_link}</p></div>"
        )
        h._send_html(
            404,
            _srv._html_page(
                "Vendor not found",
                nf_body,
                drawer_html=drawer,
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    v_body = render_vendor_detail_html(v_res, npc_id)
    v_title = v_res["api"]["fields"].get("name") or f"Vendor #{npc_id}"
    h._send_html(
        200,
        _srv._html_page(
            str(v_title),
            v_body,
            drawer_html=drawer,
            icons_enabled=bool(h.icons_dir),
        ),
    )


def handle_api_vendors(ctx: RequestContext) -> None:
    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    page_raw = (ctx.qs.get("page") or ["1"])[0]
    ps_raw = (ctx.qs.get("page_size") or [str(DEFAULT_PAGE_SIZE)])[0]
    try:
        v_page = int(page_raw)
        v_ps = int(ps_raw)
    except ValueError:
        h._send_json({"error": "invalid_param", "detail": "page and page_size must be integers"}, 400)
        return
    if v_page < 1 or v_ps < 1 or v_ps > MAX_PAGE_SIZE:
        h._send_json(
            {"error": "invalid_param", "detail": f"page >= 1 and 1 <= page_size <= {MAX_PAGE_SIZE}"},
            400,
        )
        return
    v_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cmeta = schema.meta(conn)
        cbuild = schema.normalize_client_build(cmeta.get("build_version") or cmeta.get("build"))
        v_ctx = query_vendors_index(
            v_oconn, page=v_page, page_size=v_ps, client_conn=conn, client_build=cbuild
        )
    finally:
        if v_oconn is not None:
            v_oconn.close()
    if v_ctx is None:
        h._send_json({"error": "vendor_layer_unavailable"}, 503)
        return
    h._send_json(v_ctx["api"])


def handle_api_vendor_record(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    segments = ctx.path.rstrip("/").split("/")
    if len(segments) != 5:
        h._send_json({"error": "not_found"}, 404)
        return
    raw_id = segments[4]
    if _srv._numeric_out_of_sqlite_range(raw_id):
        h._send_json({"error": "invalid_id"}, 400)
        return
    npc_id = _srv._parse_path_id(raw_id)
    if npc_id is None:
        h._send_json({"error": "invalid_id"}, 400)
        return
    v_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cmeta = schema.meta(conn)
        v_res = query_vendor_record(
            v_oconn,
            npc_id,
            client_conn=conn,
            client_build=cmeta.get("build_version") or cmeta.get("build"),
            client_meta=cmeta,
        )
    finally:
        if v_oconn is not None:
            v_oconn.close()
    if v_res["status"] == "unavailable":
        h._send_json({"error": "vendor_layer_unavailable"}, 503)
        return
    if v_res["status"] == "not_found":
        h._send_json({"error": "vendor_not_found"}, 404)
        return
    h._send_json(v_res["api"])
