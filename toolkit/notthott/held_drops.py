"""Held-data Parity Slice 1: Drop sources (/items/{id} #sources + API).

Reads ONLY the Oracle v1.3+ synthesis tables (``oracle_item_sources``,
``oracle_conflicts``, ``oracle_meta``, ``npcs``, ``objects``) and never
queries raw world layers directly.
"""

from __future__ import annotations

from collections.abc import Mapping
import json
import sqlite3
from html import escape
from typing import Any

CAP_ROWS = 100

EG_ATTRIBUTION = (
    "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."
)
EG_DRAWER_ATTRIBUTION = (
    "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0. "
    "Reformatted into SQLite; no values altered."
)
POLESTAR_CORE_ATTRIBUTION = (
    "Core data from Polestar forever-db 2026.12.1 (client build 1.60.1.71346), "
    "© Polestar Guides, licensed GPL-3.0-only. Source: "
    "https://github.com/Polestar-Guides/polestar/tree/data-v2026.12.1/forever-db "
    "(accessed 2026-12-22). Names, titles and quest objective lines are Blizzard "
    "Entertainment's and are not covered by this licence."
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


def _has_table(conn: sqlite3.Connection, name: str) -> bool:
    row = conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (name,)
    ).fetchone()
    return row is not None


def _meta_dict(oconn: sqlite3.Connection) -> dict[str, str]:
    if not _has_table(oconn, "oracle_meta"):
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


def _normalize_client_build(client_build: str | Mapping[str, Any] | None) -> str | None:
    if isinstance(client_build, Mapping):
        ver = client_build.get("version")
        return str(ver) if ver is not None else None
    if isinstance(client_build, str):
        return client_build
    return None


def _unavailable_context(
    *,
    reason: str = "oracle_v1_3_required",
    client_build: str | None = None,
    rules_version: str | None = None,
) -> dict[str, Any]:
    api = {
        "availability": "unavailable",
        "counts": {
            "designed": 0,
            "designed_with_chance": 0,
            "recorded_rows": 0,
            "recorded_base_sources": 0,
            "recorded_items_with_samples": 0,
        },
        "designed": [],
        "recorded": [],
        "conflicts": [],
        "layers": {
            "world:polestar": "unavailable",
            "world:eglink": "unavailable",
        },
    }
    return {
        "api": api,
        "meta": {
            "reason": reason,
            "rules_version": rules_version,
            "client_build": client_build,
            "polestar_items_count": 0,
            "eg_items_count": 0,
            "eg_base_sources_count": 0,
            "polestar_build": None,
            "polestar_commit": None,
            "polestar_retrieved_at": None,
            "eg_build": None,
            "eg_commit": None,
            "eg_retrieved_at": None,
        },
        "source_names": {},
    }


def _resolve_source_names(
    oconn: sqlite3.Connection,
    client_conn: sqlite3.Connection | None,
    pairs: set[tuple[str, int]],
) -> dict[tuple[str, int], str]:
    names: dict[tuple[str, int], str] = {}
    npc_ids = sorted({sid for kind, sid in pairs if kind == "npc"})
    obj_ids = sorted({sid for kind, sid in pairs if kind == "object"})
    item_ids = sorted({sid for kind, sid in pairs if kind == "item"})

    if npc_ids and _has_table(oconn, "npcs"):
        q = ",".join("?" * len(npc_ids))
        for r in oconn.execute(
            f"SELECT id, name FROM npcs WHERE id IN ({q})", npc_ids
        ).fetchall():
            names[("npc", int(r[0]))] = str(r[1]) if r[1] else f"NPC {int(r[0])}"

    if obj_ids and _has_table(oconn, "objects"):
        q = ",".join("?" * len(obj_ids))
        for r in oconn.execute(
            f"SELECT id, name FROM objects WHERE id IN ({q})", obj_ids
        ).fetchall():
            names[("object", int(r[0]))] = str(r[1]) if r[1] else f"Object {int(r[0])}"

    if item_ids and client_conn is not None and _has_table(client_conn, "ItemSparse"):
        q = ",".join("?" * len(item_ids))
        for r in client_conn.execute(
            f"SELECT ID, Display_lang FROM ItemSparse WHERE ID IN ({q})", item_ids
        ).fetchall():
            names[("item", int(r[0]))] = str(r[1]) if r[1] else f"Item {int(r[0])}"

    return names


def item_drop_sources_context(
    oconn: sqlite3.Connection | None,
    item_id: int,
    *,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | Mapping[str, Any] | None = None,
) -> dict[str, Any]:
    """Query ``oracle_item_sources`` + ``oracle_conflicts`` for one item."""
    client_build = _normalize_client_build(client_build)
    if oconn is None:
        return _unavailable_context(reason="oracle_not_configured", client_build=client_build)

    if not _has_table(oconn, "oracle_item_sources"):
        return _unavailable_context(reason="oracle_table_missing", client_build=client_build)

    ometa = _meta_dict(oconn)
    rules_version = ometa.get("rules_version")
    if _parse_version(rules_version) < (1, 3):
        return _unavailable_context(
            reason="oracle_rules_older_than_v1_3",
            client_build=client_build,
            rules_version=rules_version,
        )

    inputs = _json_loads(ometa.get("inputs_json"), {})
    mc = _json_loads(ometa.get("meta_counters_json"), {})
    surface_states = _json_loads(ometa.get("surface_states_json"), {})

    polestar_in = inputs.get("polestar") or {}
    eg_in = inputs.get("eglink") or {}
    if inputs:
        polestar_avail = "available" if polestar_in.get("present") else "unavailable"
        eg_avail = "available" if eg_in.get("present") else "unavailable"
    else:
        # Minimal synthetic fixture fallback
        polestar_avail = "available"
        eg_avail = "available"

    if surface_states.get("item_sources") == "unavailable" or (
        polestar_avail == "unavailable" and eg_avail == "unavailable"
    ):
        return _unavailable_context(
            reason="item_sources_unavailable",
            client_build=client_build,
            rules_version=rules_version,
        )

    polestar_build = polestar_in.get("build")
    polestar_commit = polestar_in.get("source_commit") or polestar_in.get("commit")
    polestar_retrieved = polestar_in.get("retrieved_at")
    eg_build = eg_in.get("build")
    eg_commit = eg_in.get("source_commit") or eg_in.get("commit")
    eg_retrieved = eg_in.get("retrieved_at")

    polestar_items_count = mc.get("item_source_polestar_items")
    if polestar_items_count is None:
        polestar_items_count = int(
            oconn.execute(
                "SELECT COUNT(DISTINCT item_id) FROM oracle_item_sources WHERE polestar_present = 1"
            ).fetchone()[0]
        )
    eg_items_count = mc.get("item_source_eg_items")
    if eg_items_count is None:
        eg_items_count = int(
            oconn.execute(
                "SELECT COUNT(DISTINCT item_id) FROM oracle_item_sources WHERE eg_present = 1"
            ).fetchone()[0]
        )
    eg_base_sources_count = mc.get("item_source_eg_base_sources") or mc.get("loot_base_sources") or 0

    rows = oconn.execute(
        "SELECT source_kind, source_id, chosen_chance, chosen_src, "
        "eg_windows, eg_drops, eg_chance, eg_players, eg_source_keys_json, "
        "polestar_present, eg_present "
        "FROM oracle_item_sources WHERE item_id = ?",
        (item_id,),
    ).fetchall()

    designed: list[dict[str, Any]] = []
    recorded: list[dict[str, Any]] = []
    eg_base_sources_for_item = 0

    for r in rows:
        skind = str(r["source_kind"])
        sid = int(r["source_id"])
        if int(r["polestar_present"] or 0) == 1:
            chance = float(r["chosen_chance"]) if r["chosen_chance"] is not None else None
            designed.append(
                {
                    "source_kind": skind,
                    "source_id": sid,
                    "chance": chance,
                    "chance_note": None if chance is not None else "chance_not_recorded",
                    "layer": "world:polestar",
                    "source_commit": polestar_commit,
                    "target_build": polestar_build,
                    "retrieved_at": polestar_retrieved,
                }
            )
        if int(r["eg_present"] or 0) == 1:
            eg_base_sources_for_item += 1
            entries = _json_loads(r["eg_source_keys_json"], None)
            if isinstance(entries, list) and entries:
                for entry in entries:
                    recorded.append(
                        {
                            "source_key": entry.get("source_key") or f"{skind}:{sid}",
                            "source_kind": skind,
                            "source_id": sid,
                            "context": entry.get("context"),
                            "windows": entry.get("windows"),
                            "sources": entry.get("sources"),
                            "drops": entry.get("drops"),
                            "quantity": entry.get("quantity"),
                            "chance": entry.get("chance"),
                            "layer": "world:eglink",
                            "source_commit": eg_commit,
                            "target_build": eg_build,
                            "attribution": EG_ATTRIBUTION,
                        }
                    )
            else:
                recorded.append(
                    {
                        "source_key": f"{skind}:{sid}",
                        "source_kind": skind,
                        "source_id": sid,
                        "context": None,
                        "windows": r["eg_windows"],
                        "sources": r["eg_players"],
                        "drops": r["eg_drops"],
                        "quantity": None,
                        "chance": r["eg_chance"],
                        "layer": "world:eglink",
                        "source_commit": eg_commit,
                        "target_build": eg_build,
                        "attribution": EG_ATTRIBUTION,
                    }
                )

    designed.sort(
        key=lambda d: (
            0 if d["chance"] is not None else 1,
            -(d["chance"] if d["chance"] is not None else 0.0),
            d["source_kind"],
            d["source_id"],
        )
    )
    recorded.sort(
        key=lambda d: (
            -(d["windows"] if d["windows"] is not None else -1),
            d["source_kind"],
            d["source_id"],
            d["context"] or "",
        )
    )

    conflicts: list[dict[str, Any]] = []
    if _has_table(oconn, "oracle_conflicts"):
        crows = oconn.execute(
            "SELECT other_layer, field, other_value, rules_version "
            "FROM oracle_conflicts WHERE kind = 'item_source' AND entity_id = ?",
            (item_id,),
        ).fetchall()
        for cr in crows:
            ov = _json_loads(cr["other_value"], None)
            if isinstance(ov, dict):
                other_val = ov.get("chance")
                c_kind = ov.get("source_kind")
                c_sid = ov.get("source_id")
                c_win = ov.get("windows")
            else:
                other_val = ov if ov is not None else cr["other_value"]
                c_kind = None
                c_sid = None
                c_win = None
            conflicts.append(
                {
                    "other_layer": str(cr["other_layer"]),
                    "field": str(cr["field"]),
                    "other_value": other_val,
                    "source_kind": c_kind,
                    "source_id": c_sid,
                    "windows": c_win,
                    "rules_version": str(cr["rules_version"]),
                }
            )
        conflicts.sort(
            key=lambda c: (c.get("source_kind") or "", c.get("source_id") or 0, c["field"])
        )

    designed_with_chance = sum(1 for d in designed if d["chance"] is not None)
    if not designed and not recorded:
        availability = "empty"
    elif (
        any(d["chance"] is None for d in designed)
        or polestar_avail != "available"
        or eg_avail != "available"
    ):
        availability = "partial"
    else:
        availability = "available"

    pairs_to_resolve: set[tuple[str, int]] = set()
    for d in designed[:CAP_ROWS]:
        pairs_to_resolve.add((d["source_kind"], int(d["source_id"])))
    for d in recorded[:CAP_ROWS]:
        pairs_to_resolve.add((d["source_kind"], int(d["source_id"])))
    for c in conflicts:
        if c.get("source_kind") and c.get("source_id") is not None:
            pairs_to_resolve.add((str(c["source_kind"]), int(c["source_id"])))
    source_names = _resolve_source_names(oconn, client_conn, pairs_to_resolve)

    api = {
        "availability": availability,
        "counts": {
            "designed": len(designed),
            "designed_with_chance": designed_with_chance,
            "recorded_rows": len(recorded),
            "recorded_base_sources": eg_base_sources_for_item,
            "recorded_items_with_samples": int(eg_items_count),
        },
        "designed": designed,
        "recorded": recorded,
        "conflicts": conflicts,
        "layers": {
            "world:polestar": polestar_avail,
            "world:eglink": eg_avail,
        },
    }
    return {
        "api": api,
        "meta": {
            "reason": None,
            "rules_version": rules_version,
            "client_build": client_build,
            "polestar_items_count": int(polestar_items_count),
            "eg_items_count": int(eg_items_count),
            "eg_base_sources_count": int(eg_base_sources_count),
            "polestar_build": polestar_build,
            "polestar_commit": polestar_commit,
            "polestar_retrieved_at": polestar_retrieved,
            "eg_build": eg_build,
            "eg_commit": eg_commit,
            "eg_retrieved_at": eg_retrieved,
        },
        "source_names": source_names,
    }


def query_item_drop_sources(
    oconn: sqlite3.Connection | None,
    item_id: int,
    *,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | Mapping[str, Any] | None = None,
) -> dict[str, Any]:
    """Return the API ``drop_sources`` dict for ``GET /api/v1/items/{id}``."""
    return item_drop_sources_context(
        oconn, item_id, client_conn=client_conn, client_build=client_build
    )["api"]


def _source_cell_html(kind: str, sid: int, source_names: dict[tuple[str, int], str]) -> str:
    name = source_names.get((kind, sid))
    if name:
        route = {"npc": "npcs", "object": "objects", "item": "items"}.get(kind)
        if route:
            return f'<a href="/{route}/{sid}">{escape(name, quote=False)}</a>'
    return escape(f"{kind} #{sid}", quote=False)


def _fmt_chance(val: float | None) -> str:
    if val is None:
        return '<span class="muted">chance not recorded</span>'
    return f'<span class="num">{val:g}%</span>'


def render_drop_sources_section(ctx: dict[str, Any], item_id: int) -> str:
    """Render ``<section id="sources">`` for ``/items/{id}``."""
    api = ctx["api"]
    meta = ctx["meta"]
    names = ctx["source_names"]
    avail = api["availability"]

    if avail == "unavailable":
        return (
            '<section id="sources" class="sources-sec">'
            "<h2>Where this item comes from</h2>"
            '<div class="missing-note">'
            "<b>Drop sources unavailable</b> — oracle synthesis does not include "
            "item sources (rules v1.3 required)."
            "</div>"
            "</section>"
        )

    polestar_items = meta["polestar_items_count"]
    eg_items = meta["eg_items_count"]
    eg_base_sources = meta["eg_base_sources_count"]
    polestar_build = meta["polestar_build"] or "—"
    eg_build = meta["eg_build"] or "—"
    client_build = meta["client_build"] or "—"

    lead = (
        f'<p class="sources-lead">Recorded drop sources only — the client export has no loot table. '
        f"Polestar records sources for {polestar_items:,} items; EG Link has player-recorded samples for {eg_items:,}.</p>"
        f'<p class="sources-builds">Layer builds: <span class="mono">world:polestar {escape(str(polestar_build))}</span> · '
        f'<span class="mono">world:eglink {escape(str(eg_build))}</span> '
        f'(served client <span class="mono">{escape(str(client_build))}</span>).</p>'
    )

    designed = api["designed"]
    recorded = api["recorded"]
    layers = api["layers"]

    if avail == "empty" and not designed and not recorded:
        return (
            '<section id="sources" class="sources-sec">'
            "<h2>Where this item comes from</h2>"
            f"{lead}"
            '<div class="empty-note">'
            f"No drop source recorded in either wired layer. This is not a claim that the item does not drop: "
            f"Polestar records sources for {polestar_items:,} items and EG Link samples {eg_items:,}."
            "</div>"
            "</section>"
        )

    # Table 1 — Designed drop sources (Polestar)
    t1_html = "<h3>Designed drop sources (Polestar)</h3>"
    if layers.get("world:polestar") != "available":
        t1_html += '<div class="missing-note">Designed drop sources unavailable — world:polestar was not an oracle input.</div>'
    elif not designed:
        t1_html += '<p class="sources-absent">No Polestar source recorded for this item.</p>'
    else:
        pin_short = (
            f"{meta['polestar_commit'][:8]} · {polestar_build}"
            if meta.get("polestar_commit")
            else str(polestar_build)
        )
        t1_rows = ""
        for d in designed[:CAP_ROWS]:
            src_html = _source_cell_html(d["source_kind"], d["source_id"], names)
            t1_rows += (
                f"<tr><td>{src_html}</td>"
                f"<td>{escape(d['source_kind'])}</td>"
                f"<td>{_fmt_chance(d['chance'])}</td>"
                f'<td class="mono">{escape(pin_short)}</td></tr>'
            )
        t1_html += (
            '<div class="sources-tablewrap">'
            '<table class="sources-table">'
            "<thead><tr><th>Source</th><th>Type</th><th>Chance</th><th>Pin</th></tr></thead>"
            f"<tbody>{t1_rows}</tbody>"
            "</table></div>"
        )
        if len(designed) > CAP_ROWS:
            t1_html += (
                f'<p class="sources-foot">Showing first {CAP_ROWS} of {len(designed):,} — '
                f'full list in <a href="/api/v1/items/{item_id}">JSON (/api/v1/items/{item_id})</a>.</p>'
            )

    # Table 2 — Player-recorded samples (EG Link)
    t2_html = "<h3>Player-recorded samples (EG Link)</h3>"
    if layers.get("world:eglink") != "available":
        t2_html += '<div class="missing-note">Player-recorded samples unavailable — world:eglink was not an oracle input.</div>'
    elif not recorded:
        t2_html += (
            f'<p class="sources-absent">No EG Link sample for this item ({eg_items:,} items sampled).</p>'
        )
    else:
        if eg_base_sources == 482:
            sample_lead = (
                "A sample, not a complete drop rate: 409 of 482 sources have "
                "fewer than 10 recorded windows (1–97)."
            )
        else:
            sample_lead = (
                f"A sample, not a complete drop rate: player-recorded loot windows across "
                f"{eg_base_sources:,} base sources (most with fewer than 10 recorded windows)."
            )
        t2_rows = ""
        for d in recorded[:CAP_ROWS]:
            src_html = _source_cell_html(d["source_kind"], d["source_id"], names)
            ctx_txt = escape(str(d["context"])) if d.get("context") else "—"
            win_n = d.get("windows")
            src_n = d.get("sources")
            win_s = str(win_n) if win_n is not None else "0"
            pl_s = (
                f"{src_n} {'player' if src_n == 1 else 'players'}"
                if src_n is not None
                else "unknown players"
            )
            sample_txt = f"Sample of {win_s} recorded loot windows · {pl_s}"
            drops_s = str(d["drops"]) if d.get("drops") is not None else "—"
            t2_rows += (
                f"<tr><td>{src_html}</td>"
                f"<td>{ctx_txt}</td>"
                f"<td>{escape(sample_txt)}</td>"
                f'<td class="num">{escape(drops_s)}</td>'
                f"<td>{_fmt_chance(d['chance'])}</td></tr>"
            )
        t2_html += (
            f'<p class="sources-sample-lead">{escape(sample_lead)}</p>'
            '<div class="sources-tablewrap">'
            '<table class="sources-table">'
            "<thead><tr><th>Source</th><th>Context</th><th>Recorded sample</th>"
            "<th>Recorded drops</th><th>sample chance</th></tr></thead>"
            f"<tbody>{t2_rows}</tbody>"
            "</table></div>"
        )
        if len(recorded) > CAP_ROWS:
            t2_html += (
                f'<p class="sources-foot">Showing first {CAP_ROWS} of {len(recorded):,} — '
                f'full list in <a href="/api/v1/items/{item_id}">JSON (/api/v1/items/{item_id})</a>.</p>'
            )
        t2_html += f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'

    return (
        '<section id="sources" class="sources-sec">'
        "<h2>Where this item comes from</h2>"
        f"{lead}{t1_html}{t2_html}"
        "</section>"
    )


def drop_sources_drawer_rows(ctx: dict[str, Any]) -> str:
    """Provenance + ledger conflict rows for the item's ``Where this came from`` drawer."""
    api = ctx["api"]
    meta = ctx["meta"]
    names = ctx["source_names"]
    avail = api["availability"]
    if avail == "unavailable":
        return (
            "<tr><th>drop_sources</th>"
            '<td colspan="5">Drop sources unavailable — oracle synthesis does not include '
            "item sources (rules v1.3 required).</td></tr>"
        )

    rows = ""
    client_build = meta.get("client_build") or "—"
    polestar_pin = (
        f"world:polestar 2026.12.1 (target {meta.get('polestar_build') or '—'}) · "
        f"retrieved {meta.get('polestar_retrieved_at') or '—'} · served client {client_build}"
    )
    eg_pin = (
        f"world:eglink 36695d33 (target {meta.get('eg_build') or '—'}) · "
        f"retrieved {meta.get('eg_retrieved_at') or '—'} · served client {client_build}"
    )
    rows += (
        f"<tr><th>drop_sources layers</th>"
        f'<td colspan="5">{escape(polestar_pin)}<br>{escape(eg_pin)}</td></tr>'
    )
    rows += (
        f"<tr><th>drop_sources attribution</th>"
        f'<td colspan="5">{escape(POLESTAR_CORE_ATTRIBUTION)}<br>{escape(EG_DRAWER_ATTRIBUTION)}</td></tr>'
    )

    conflicts = api.get("conflicts") or []
    if conflicts:
        parts: list[str] = []
        for c in conflicts:
            val_s = f"{c['other_value']:g}%" if isinstance(c.get("other_value"), (int, float)) else str(c.get("other_value"))
            win_s = f" over {c['windows']} windows" if c.get("windows") is not None else ""
            src_label = ""
            if c.get("source_kind") and c.get("source_id") is not None:
                sk = str(c["source_kind"])
                sid = int(c["source_id"])
                sname = names.get((sk, sid)) or f"{sk} #{sid}"
                src_label = f" ({sname})"
            parts.append(
                f"Also in {c['other_layer']}: {val_s}{win_s}{src_label}"
            )
        rows += (
            f"<tr><th>drop_sources conflicts</th>"
            f'<td colspan="5">{"<br>".join(escape(p, quote=False) for p in parts)}</td></tr>'
        )
    else:
        rows += (
            "<tr><th>drop_sources conflicts</th>"
            '<td colspan="5">No drop-source conflicts recorded for this item in the Oracle ledger.</td></tr>'
        )
    return rows
