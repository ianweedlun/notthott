"""Live coverage + gap dashboard data (``/coverage``, ``/api/v1/coverage``).

Every cell is measured from the deployment this process is serving at
request time: record counts from the serving layers, media facets from
data/config presence, and the manifest ``gaps`` registry counters with
their definitions stated. Nothing here is copied from a QA sweep report
(those age), and no record names or world-layer text values are ever
emitted — counts, booleans, and registry metadata only.

Cell vocabulary mirrors ``toolkit/scripts/live_gap_probe.py`` in lower
case: ``ok`` / ``missing`` / ``n-a``. Definitions are kind-level
deployment availability (route dispatched + serving layer returns rows),
not the probe's three-record markup sample; where the two differ
(``media_model``) the definition below says so.
"""

from __future__ import annotations

import sqlite3
from html import escape

from . import gaps as gaps_mod

KINDS = (
    "item", "spell", "quest", "npc", "object", "zone", "dungeon",
    "item_set", "faction", "reputation",
)
SURFACES = (
    "nav", "search_api", "search_tab", "browse", "record", "record_api",
    "media_icon", "media_map", "media_model", "media_tooltip",
)
SURFACE_LABELS = {
    "nav": "Nav", "search_api": "Search API", "search_tab": "Search tab",
    "browse": "Browse page", "record": "Record page",
    "record_api": "Record API", "media_icon": "Media: icon",
    "media_map": "Media: map", "media_model": "Media: model",
    "media_tooltip": "Media: tooltip",
}
# kind -> (browse path, record path prefix, example record API path)
ROUTES = {
    "item": ("/items", "/items/", "/api/v1/items/<id>"),
    "spell": ("/spells", "/spells/", "/api/v1/spells/<id>"),
    "quest": ("/quests", "/quests/", "/api/v1/quests/<id>"),
    "npc": ("/npcs", "/npcs/", "/api/v1/npcs/<id>"),
    "object": ("/objects", "/objects/", "/api/v1/objects/<id>"),
    "zone": ("/zones", "/zones/", "/api/v1/zones/<id>"),
    "dungeon": ("/dungeons", "/dungeons/", "/api/v1/dungeons/<id>"),
    "item_set": ("/item-sets", "/item-sets/", "/api/v1/item-sets/<id>"),
    "faction": ("/reputation", "/factions/", "/api/v1/factions/<id>"),
    "reputation": ("/reputation", "/factions/", "/api/v1/reputation"),
}
NAV_DEPTH = {kind: 1 for kind in KINDS} | {"faction": 2}
# Media facets have a scope in this deployment (same scope the gap probe
# uses). Outside the scope a facet is n-a, never silently ok.
MEDIA_SCOPE = {
    "media_icon": {"item"},
    "media_map": {"zone", "npc", "object"},
    "media_model": {"item", "npc"},
    "media_tooltip": {"item", "spell"},
}
DEFINITIONS = {
    "nav": "Browse path linked from the home navigation (depth 1), except "
           "faction records, which are reached in 2 clicks via /reputation.",
    "search_api": "GET /api/v1/search returns a row of this kind for a "
                  "named record in the serving layer (faction searches as "
                  "reputation and vice versa — one collection).",
    "search_tab": "The /search page carries a tab/row for this kind "
                  "(same search index as search_api).",
    "browse": "The browse page lists records: the serving layer count "
              "for the kind is greater than zero. A zero count is an "
              "empty layer, reported missing — not an absent page.",
    "record": "A record page route is dispatched for the kind and the "
              "serving layer returns at least one record.",
    "record_api": "The per-record JSON route is dispatched and returns "
                  "records (reputation: the /api/v1/reputation "
                  "collection). Faction routes require the oracle layer.",
    "media_icon": "Item records only: at least one Item row carries a "
                  "nonzero IconFileDataID and an icons sidecar "
                  "(--icons-dir) is configured, so record pages render "
                  "/icons/ images instead of the '?' tile.",
    "media_map": "Zone/NPC/object records only: qualifying map data "
                 "exists in the serving layers (zone: a UiMapAssignment "
                 "row for the area; npc/object: a row with spawns).",
    "media_model": "Item/NPC records only: at least one record of the "
                   "kind has an exported model in the sidecar manifest "
                   "and renders the model section. Kind-level "
                   "availability, not a 3-record sample.",
    "media_tooltip": "Item/spell records only: the record template "
                     "renders the tooltip card.",
}
GAP_COUNTER_DEFINITIONS = {
    "total": "Entries in the gaps registry (toolkit/notthott/data/gaps.json) "
             "shipped with this deployment.",
    "open": "Registry entries with status \"open\": known gaps not yet "
            "resolved. Changing what counts as a gap changes this number, "
            "which is why each entry's definition is listed below.",
    "tool_limitation": "Registry entries with status \"tool-limitation\": "
                       "gaps caused by this tool/export, not by the data.",
    "accepted": "Registry entries with status \"accepted\": known, "
                "intentional behaviour (e.g. a normal lookup miss returns "
                "not_available rather than a fabricated record).",
}
STATUS_WORD = {"ok": "ok", "missing": "missing", "n-a": "n-a"}


def _cell(status: str, reason: str = "", evidence: str = "") -> dict:
    return {"status": status, "reason": reason, "evidence": evidence}


def _count(conn, sql: str) -> int | None:
    if conn is None:
        return None
    try:
        return int(conn.execute(sql).fetchone()[0])
    except (sqlite3.Error, TypeError, IndexError):
        return None


def _faction_counts(client_conn) -> tuple[int | None, bool]:
    """(faction rows, any named) from the client layer, or (None, False)."""
    total = _count(client_conn, "SELECT COUNT(*) FROM Faction")
    if total is None:
        return None, False
    named = _count(
        client_conn,
        "SELECT COUNT(*) FROM Faction WHERE COALESCE(Name_lang, '') <> ''",
    )
    return total, bool(named)


def _media_data(client_conn, worldlayer_conn) -> dict[str, int | None]:
    """Qualifying-data counts behind the media facets (counts only)."""
    spawns_npc = _count(
        worldlayer_conn,
        "SELECT COUNT(*) FROM npcs WHERE COALESCE(spawn_count, 0) > 0 "
        "OR (spawns IS NOT NULL AND spawns <> '' AND spawns <> '[]')",
    )
    spawns_object = _count(
        worldlayer_conn,
        "SELECT COUNT(*) FROM objects WHERE COALESCE(spawn_count, 0) > 0 "
        "OR (spawns IS NOT NULL AND spawns <> '' AND spawns <> '[]')",
    )
    return {
        "icon_items": _count(
            client_conn, "SELECT COUNT(*) FROM Item WHERE IconFileDataID > 0"),
        "zone_uimap_areas": _count(
            client_conn,
            "SELECT COUNT(DISTINCT AreaID) FROM UiMapAssignment"),
        "npc_spawn_rows": spawns_npc,
        "object_spawn_rows": spawns_object,
    }


def build_coverage(
    *,
    client_conn,
    worldlayer_conn,
    counts: dict[str, int | None],
    named: dict[str, bool],
    icons_enabled: bool,
    models_configured: bool,
    model_records: dict[str, int],
    oracle_available: bool,
    retrieved_at: str,
    build: dict[str, str],
    code_short: str = "",
) -> dict:
    """Assemble the same report the page and the API both serve."""
    faction_total, faction_named = _faction_counts(client_conn)
    all_counts = dict(counts)
    all_counts["faction"] = faction_total if oracle_available else None
    all_counts["reputation"] = all_counts["faction"]
    all_named = dict(named)
    all_named["faction"] = faction_named
    all_named["reputation"] = faction_named
    media = _media_data(client_conn, worldlayer_conn)

    def layer_reason(kind: str) -> tuple[str, str]:
        count = all_counts.get(kind)
        if count is None:
            if kind in ("faction", "reputation") and not oracle_available:
                return ("oracle layer not configured (faction surfaces "
                        "require --oracle)"), "serving layer unavailable"
            return ("serving layer/table unavailable in this deployment"), \
                "count unavailable"
        if count == 0:
            return ("serving layer present but returns 0 rows (empty, "
                    "not absent)"), "0 rows"
        return "", f"{count:,} rows in serving layer"

    matrix: dict[str, dict[str, dict]] = {}
    for kind in KINDS:
        count = all_counts.get(kind)
        present = isinstance(count, int) and count > 0
        reason, evidence = layer_reason(kind)
        browse_path, record_prefix, api_path = ROUTES[kind]
        cells: dict[str, dict] = {}
        cells["nav"] = _cell(
            "ok", evidence=f"{browse_path} reachable in "
                           f"{NAV_DEPTH[kind]} click(s) from /")
        for surface in ("search_api", "search_tab"):
            if present and all_named.get(kind):
                cells[surface] = _cell("ok", evidence=evidence)
            elif present:
                cells[surface] = _cell(
                    "missing",
                    "no named record in the serving layer to find",
                    "named rows: 0")
            else:
                cells[surface] = _cell("missing", reason, evidence)
        cells["browse"] = (
            _cell("ok", evidence=evidence) if present
            else _cell("missing", reason, evidence))
        cells["record"] = (
            _cell("ok", evidence=evidence) if present
            else _cell("missing", reason, evidence))
        cells["record_api"] = (
            _cell("ok", evidence=f"{api_path} dispatched; {evidence}")
            if present else _cell("missing", reason, evidence))
        # Media facets.
        if "media_icon" in MEDIA_SCOPE and kind in MEDIA_SCOPE["media_icon"]:
            n = media["icon_items"]
            if present and icons_enabled and isinstance(n, int) and n > 0:
                cells["media_icon"] = _cell(
                    "ok", evidence=f"{n:,} Item rows with IconFileDataID > 0; "
                                   "icons sidecar configured")
            elif present and isinstance(n, int) and n > 0:
                cells["media_icon"] = _cell(
                    "missing",
                    "icon data present but no icons sidecar configured "
                    "(--icons-dir); record pages render the '?' tile",
                    f"{n:,} Item rows with IconFileDataID > 0")
            elif present:
                ev = "unavailable" if n is None else f"{n:,} rows"
                cells["media_icon"] = _cell(
                    "missing", "no Item row with IconFileDataID > 0",
                    f"qualifying rows: {ev}")
            else:
                cells["media_icon"] = _cell("missing", reason, evidence)
        else:
            cells["media_icon"] = _cell(
                "n-a", evidence="icon facet is item-only in this deployment")
        if kind in MEDIA_SCOPE["media_map"]:
            key = {"zone": "zone_uimap_areas", "npc": "npc_spawn_rows",
                   "object": "object_spawn_rows"}[kind]
            n = media[key]
            if present and isinstance(n, int) and n > 0:
                label = ("areas with a UiMapAssignment" if kind == "zone"
                         else "rows with spawns")
                cells["media_map"] = _cell(
                    "ok", evidence=f"{n:,} {label} in serving layer")
            elif present:
                cells["media_map"] = _cell(
                    "missing",
                    "no qualifying map data in the serving layer",
                    "qualifying rows: unavailable" if n is None
                    else f"qualifying rows: {n:,}")
            else:
                cells["media_map"] = _cell("missing", reason, evidence)
        else:
            cells["media_map"] = _cell(
                "n-a", evidence="map facet is zone/npc/object-only here")
        if kind in MEDIA_SCOPE["media_model"]:
            n = int(model_records.get(kind, 0))
            if present and models_configured and n > 0:
                cells["media_model"] = _cell(
                    "ok", evidence=f"{n:,} exported model record(s) for "
                                   "this kind in the sidecar manifest")
            elif present:
                cells["media_model"] = _cell(
                    "missing",
                    "model sidecar not configured" if not models_configured
                    else "no exported model record for this kind in the "
                         "sidecar manifest",
                    f"exported records: {n:,}")
            else:
                cells["media_model"] = _cell("missing", reason, evidence)
        else:
            cells["media_model"] = _cell(
                "n-a", evidence="model facet is item/npc-only in this slice")
        if kind in MEDIA_SCOPE["media_tooltip"]:
            cells["media_tooltip"] = (
                _cell("ok", evidence="record template renders tooltip card")
                if present else _cell("missing", reason, evidence))
        else:
            cells["media_tooltip"] = _cell(
                "n-a", evidence="tooltip facet is item/spell-only here")
        matrix[kind] = {s: cells[s] for s in SURFACES}

    gap_entries = [
        {"id": str(g.get("id") or ""), "title": str(g.get("title") or ""),
         "layer": str(g.get("layer") or ""), "scope": str(g.get("scope") or ""),
         "status": str(g.get("status") or "")}
        for g in gaps_mod.load_gaps()
    ]
    gap_counts = {
        "total": len(gap_entries),
        "open": sum(1 for g in gap_entries if g["status"] == "open"),
        "tool_limitation": sum(
            1 for g in gap_entries if g["status"] == "tool-limitation"),
        "accepted": sum(1 for g in gap_entries if g["status"] == "accepted"),
    }
    summary = {s: sum(1 for k in KINDS for c in [matrix[k][s]]
                      if c["status"] == "ok") for s in SURFACES}
    return {
        "retrieved_at": retrieved_at,
        "build": dict(build),
        "code": code_short or "unknown",
        "layers": {
            "client_export": "available",
            "world_or_oracle_for_worldlayer_kinds":
                "available" if worldlayer_conn is not None else "not_wired",
            "oracle": "available" if oracle_available else "not_wired",
            "icons_sidecar": "available" if icons_enabled else "not_wired",
            "model_sidecar": "available" if models_configured else "not_wired",
        },
        "counts": {k: all_counts.get(k) for k in KINDS},
        "media_data": media,
        "surfaces": list(SURFACES),
        "surface_labels": dict(SURFACE_LABELS),
        "definitions": dict(DEFINITIONS),
        "matrix": matrix,
        "ok_by_surface": summary,
        "missing": [f"{k}.{s}" for k in KINDS for s in SURFACES
                    if matrix[k][s]["status"] == "missing"],
        "gaps": {
            "counts": gap_counts,
            "counter_definitions": dict(GAP_COUNTER_DEFINITIONS),
            "entries": gap_entries,
        },
    }


def _prov_line(report: dict) -> str:
    build = report.get("build") or {}
    bits = [f"Build <code>{escape(str(build.get('version') or 'unknown'))}</code>"]
    if build.get("locale"):
        bits.append(f"locale <code>{escape(str(build['locale']))}</code>")
    bits.append(f"retrieved <code>{escape(str(report.get('retrieved_at') or ''))}</code>")
    bits.append(f"code <code>{escape(str(report.get('code') or 'unknown'))}</code>")
    return '<p class="muted">' + " · ".join(bits) + "</p>"


def render_coverage_html(report: dict) -> str:
    """SSR body for /coverage. No JS required; table scrolls on narrow screens."""
    matrix = report["matrix"]
    counts = report["counts"]
    head = "".join(
        f"<th>{escape(SURFACE_LABELS[s])}</th>" for s in SURFACES)
    rows = []
    for kind in KINDS:
        count = counts.get(kind)
        count_text = f"{count:,}" if isinstance(count, int) else "unavailable"
        cells = "".join(
            f'<td><span class="cov-{matrix[kind][s]["status"]}">'
            f'{STATUS_WORD[matrix[kind][s]["status"]]}</span></td>'
            for s in SURFACES)
        rows.append(
            f"<tr><th>{escape(kind)}</th><td>{count_text}</td>{cells}</tr>")
    non_ok = []
    for kind in KINDS:
        for surface in SURFACES:
            cell = matrix[kind][surface]
            if cell["status"] == "ok":
                continue
            detail = cell["reason"] or cell["evidence"]
            non_ok.append(
                f"<tr><td><code>{escape(kind)}.{escape(surface)}</code></td>"
                f"<td>{escape(cell['status'])}</td>"
                f"<td>{escape(detail)}</td></tr>")
    non_ok_html = (
        "<table><tr><th>Cell</th><th>State</th><th>Reason / evidence</th></tr>"
        + "".join(non_ok) + "</table>"
    ) if non_ok else "<p>No missing cells: every in-scope surface is ok.</p>"
    definition_rows = "".join(
        f"<tr><th>{escape(SURFACE_LABELS[s])}</th><td>{escape(DEFINITIONS[s])}</td></tr>"
        for s in SURFACES)
    gaps = report["gaps"]
    counter_rows = "".join(
        f"<tr><th>{escape(name)}</th><td>{gaps['counts'][name]:,}</td>"
        f"<td>{escape(text)}</td></tr>"
        for name, text in GAP_COUNTER_DEFINITIONS.items())
    gap_rows = "".join(
        f"<tr><td><code>{escape(g['id'])}</code></td><td>{escape(g['title'])}</td>"
        f"<td>{escape(g['layer'])}</td><td>{escape(g['scope'])}</td>"
        f"<td>{escape(g['status'])}</td></tr>"
        for g in gaps["entries"])
    layer_rows = "".join(
        f"<tr><th>{escape(name)}</th><td>{escape(state)}</td></tr>"
        for name, state in report["layers"].items())
    prov = _prov_line(report)
    return f"""
<div class="wrap-wide">
<div class="crumb"><a href="/">Home</a><span class="sep">›</span>Coverage</div>
<h1>Coverage</h1>
<p class="firstline coverage-firstline">What this deployment serves, kind by kind and surface by
surface — measured live from the layers wired into this process, not copied
from a dated sweep. <code>missing</code> is never dressed up as empty, and
<code>n-a</code> means the facet does not apply to that kind here. Machine
form: <a href="/api/v1/coverage">/api/v1/coverage</a>.</p>
<section><h2>Kind × surface</h2>{prov}
<div class="cov-scroll"><table class="cov-table"><tr><th>Kind</th><th>Records</th>{head}</tr>{''.join(rows)}</table></div>
<p class="muted coverage-firstline"><code>Records</code> is the row count in the layer serving
that kind (client export, or oracle/world for quests, NPCs and objects;
factions need the oracle layer). <code>unavailable</code> means that layer
is not wired into this process — the count is unknown, not zero.</p></section>
<section><h2>Missing and n-a cells</h2>{prov}{non_ok_html}</section>
<section><h2>What each surface means</h2>{prov}
<table class="cov-defs">{definition_rows}</table></section>
<section><h2>Manifest gaps</h2>{prov}
<p class="muted coverage-firstline">Counters from the gaps registry shipped with this deployment.
A counter is only meaningful under its definition — if a definition changes,
the number is not comparable to earlier readings.</p>
<table><tr><th>Counter</th><th>Count</th><th>Definition</th></tr>{counter_rows}</table>
<table><tr><th>Gap</th><th>Title</th><th>Layer</th><th>Scope</th><th>Status</th></tr>{gap_rows}</table></section>
<section><h2>Serving layers</h2>{prov}
<table>{layer_rows}</table>
<p class="muted">Model-detail counts live on <a href="/models/coverage">Model
coverage</a>; this page carries counts and states only.</p></section>
</div>
<style>
.cov-scroll {{ overflow-x: auto; }}
.cov-table th {{ width: auto; white-space: nowrap; overflow-wrap: normal; }}
.cov-table td {{ overflow-wrap: normal; }}
.cov-ok {{ color: #7bc47f; font-weight: 600; }}
.cov-missing {{ color: #e0a458; font-weight: 600; }}
.cov-n-a {{ color: var(--muted); }}
.cov-defs td {{ max-width: 52ch; }}
@media (max-width: 520px) {{ .cov-table th, .cov-table td {{ padding: 6px 7px; font-size: 12px; }} }}
</style>
"""
