"""Zone level-range query and SSR rendering helpers (D4=B, rules v1.4)."""

from __future__ import annotations

import json
import sqlite3
from html import escape
from typing import Any


def _esc(value: Any) -> str:
    return escape(str(value), quote=True)


def _has_table(conn: sqlite3.Connection | None, name: str) -> bool:
    if conn is None:
        return False
    try:
        return (
            conn.execute(
                "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?",
                (name,),
            ).fetchone()
            is not None
        )
    except sqlite3.Error:
        return False


def _parse_rules_version(version: str | None) -> tuple[int, ...]:
    if not version:
        return ()
    parts: list[int] = []
    for seg in str(version).strip().split("."):
        try:
            parts.append(int(seg))
        except ValueError:
            return ()
    return tuple(parts)


def _read_oracle_meta(oconn: sqlite3.Connection) -> dict[str, Any]:
    if not _has_table(oconn, "oracle_meta"):
        return {}
    try:
        raw = {
            str(k): str(v)
            for k, v in oconn.execute("SELECT key, value FROM oracle_meta")
        }
    except sqlite3.Error:
        return {}
    def _load_json_dict(key: str) -> dict[str, Any]:
        val = raw.get(key)
        if not val:
            return {}
        try:
            parsed = json.loads(val)
            return parsed if isinstance(parsed, dict) else {}
        except json.JSONDecodeError:
            return {}

    return {
        "rules_version": raw.get("rules_version"),
        "generated_at": raw.get("generated_at"),
        "inputs": _load_json_dict("inputs_json"),
        "meta_counters": _load_json_dict("meta_counters_json"),
        "rows": _load_json_dict("rows_json"),
    }


def _derive_zone_coverage_counts(meta: dict[str, Any]) -> tuple[int | None, int | None]:
    """Extract (derived_areas, total_areas) from oracle_meta without inventing values."""
    counters = meta.get("meta_counters") or {}
    rows = meta.get("rows") or {}
    inputs = meta.get("inputs") or {}

    derived: int | None = None
    total: int | None = None

    covered = counters.get("zone_levels_areas_covered") if isinstance(counters, dict) else None
    if isinstance(covered, str) and "/" in covered:
        parts = covered.split("/", 1)
        try:
            derived = int(parts[0].strip())
            total = int(parts[1].strip())
        except ValueError:
            derived = None
            total = None

    if derived is None and isinstance(counters, dict):
        val = counters.get("zone_levels_rows")
        if isinstance(val, int) and not isinstance(val, bool):
            derived = val
    if derived is None and isinstance(rows, dict):
        val = rows.get("oracle_zone_levels")
        if isinstance(val, int) and not isinstance(val, bool):
            derived = val

    if total is None and isinstance(inputs, dict):
        client = inputs.get("client")
        if isinstance(client, dict):
            tables = client.get("tables")
            if isinstance(tables, dict):
                val = tables.get("AreaTable")
                if isinstance(val, int) and not isinstance(val, bool):
                    total = val

    return derived, total


def get_zone_level_range(
    oconn: sqlite3.Connection | None,
    zone_id: int,
    *,
    client_build: str | None = None,
) -> dict[str, Any]:
    """Read one zone's derived level range + conflicts from the oracle DB.

    Distinguishes three honest states:
    - ``available``: ``oracle_zone_levels`` present, rules >= 1.4, row exists.
    - ``not_derivable``: ``oracle_zone_levels`` present, rules >= 1.4, no row.
    - ``unavailable``: no oracle DB, missing/empty table, or rules < 1.4.
    """
    if oconn is None:
        return {
            "state": "unavailable",
            "level_range": None,
            "conflicts": [],
            "meta": {"client_build": client_build},
            "retrieved_at": None,
            "source_commit": None,
        }
    meta = _read_oracle_meta(oconn)
    meta["client_build"] = client_build
    if _parse_rules_version(meta.get("rules_version")) < (1, 4):
        return {
            "state": "unavailable",
            "level_range": None,
            "conflicts": [],
            "meta": meta,
            "retrieved_at": None,
            "source_commit": None,
        }
    if not _has_table(oconn, "oracle_zone_levels"):
        return {
            "state": "unavailable",
            "level_range": None,
            "conflicts": [],
            "meta": meta,
            "retrieved_at": None,
            "source_commit": None,
        }
    try:
        has_any = oconn.execute("SELECT 1 FROM oracle_zone_levels LIMIT 1").fetchone()
    except sqlite3.Error:
        return {
            "state": "unavailable",
            "level_range": None,
            "conflicts": [],
            "meta": meta,
            "retrieved_at": None,
            "source_commit": None,
        }
    if has_any is None:
        return {
            "state": "unavailable",
            "level_range": None,
            "conflicts": [],
            "meta": meta,
            "retrieved_at": None,
            "source_commit": None,
        }

    try:
        row = oconn.execute(
            """
            SELECT area_id, ui_map_id, min_level, max_level, method, derivation,
                   label, attribution, tier, formula, sample_n, inputs_json,
                   source_commit, source_build, retrieved_at, rules_version
            FROM oracle_zone_levels
            WHERE area_id = ?
            """,
            (zone_id,),
        ).fetchone()
    except sqlite3.Error:
        return {
            "state": "unavailable",
            "level_range": None,
            "conflicts": [],
            "meta": meta,
            "retrieved_at": None,
            "source_commit": None,
        }

    if row is None:
        return {
            "state": "not_derivable",
            "level_range": None,
            "conflicts": [],
            "meta": meta,
            "retrieved_at": None,
            "source_commit": None,
        }

    cols = [
        "area_id", "ui_map_id", "min_level", "max_level", "method", "derivation",
        "label", "attribution", "tier", "formula", "sample_n", "inputs_json",
        "source_commit", "source_build", "retrieved_at", "rules_version",
    ]
    rec = dict(zip(cols, row)) if not isinstance(row, sqlite3.Row) else dict(row)
    try:
        inputs = json.loads(rec["inputs_json"]) if rec["inputs_json"] else {}
    except json.JSONDecodeError:
        inputs = {}

    level_range = {
        "min": int(rec["min_level"]),
        "max": int(rec["max_level"]),
        "method": rec["method"],
        "derivation": rec["derivation"],
        "label": rec["label"],
        "tier": rec["tier"],
        "formula": rec["formula"],
        "sample_n": int(rec["sample_n"]),
        "attribution": rec["attribution"],
        "inputs": inputs,
        "source_build": rec["source_build"],
        "layer": "oracle:zone_levels",
        "status": "available",
        "rules_version": rec["rules_version"],
    }

    conflicts: list[dict[str, Any]] = []
    if _has_table(oconn, "oracle_conflicts"):
        try:
            c_rows = oconn.execute(
                """
                SELECT other_layer, other_value, other_build
                FROM oracle_conflicts
                WHERE kind = 'zone_level' AND entity_id = ?
                ORDER BY other_layer
                """,
                (zone_id,),
            ).fetchall()
            for cr in c_rows:
                if isinstance(cr, sqlite3.Row):
                    conflicts.append({
                        "other_layer": cr["other_layer"],
                        "other_value": cr["other_value"],
                        "other_build": cr["other_build"],
                    })
                else:
                    conflicts.append({
                        "other_layer": cr[0],
                        "other_value": cr[1],
                        "other_build": cr[2],
                    })
        except sqlite3.Error:
            conflicts = []

    return {
        "state": "available",
        "level_range": level_range,
        "conflicts": conflicts,
        "meta": meta,
        "retrieved_at": rec["retrieved_at"],
        "source_commit": rec["source_commit"],
    }


def get_all_zone_level_ranges(
    oconn: sqlite3.Connection | None,
) -> dict[int, tuple[int, int]]:
    """Read all derived (min_level, max_level) pairs keyed by area_id.

    Returns ``{}`` when the oracle layer is absent, empty, or below rules
    v1.4 — matching ``get_zone_level_range``'s availability contract.
    """
    if oconn is None:
        return {}
    meta = _read_oracle_meta(oconn)
    if _parse_rules_version(meta.get("rules_version")) < (1, 4):
        return {}
    if not _has_table(oconn, "oracle_zone_levels"):
        return {}
    try:
        rows = oconn.execute(
            "SELECT area_id, min_level, max_level FROM oracle_zone_levels"
        ).fetchall()
    except sqlite3.Error:
        return {}
    if not rows:
        return {}
    return {int(r[0]): (int(r[1]), int(r[2])) for r in rows}


def format_level_range_short(min_lvl: int, max_lvl: int) -> str:
    """Short reading label for one zone's level range (e.g. 'Levels 1–10')."""
    return f"Level {min_lvl}" if min_lvl == max_lvl else f"Levels {min_lvl}–{max_lvl}"


def format_level_range_line(lr: dict[str, Any]) -> str:
    """Format the §5.1 plain-language reading-path level-range line."""
    min_lvl = int(lr["min"])
    max_lvl = int(lr["max"])
    prefix = format_level_range_short(min_lvl, max_lvl)
    method = lr["method"]
    formula = lr.get("formula") or ""
    n = int(lr.get("sample_n") or 0)

    if method == "anchor_wiki":
        return f"{prefix} · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)"
    if method == "anchor_client":
        build_pin = lr.get("source_build") or "1.60.1.71542"
        return (
            f"{prefix} · derived — client AreaTable.ExplorationLevel "
            f"min/max over subzones (build {build_pin})"
        )
    if method == "derived_client_exploration":
        sub = "subarea" if n == 1 else "subareas"
        detail = "(p10–p90)" if formula == "p10-p90" else f"(min–max, n={n})"
        return f"{prefix} · derived — client ExplorationLevel across {n} {sub} {detail}"
    if method == "derived_quest_levels":
        q_word = "quest" if n == 1 else "quests"
        detail = "(p15–p85)" if formula == "p15-p85" else f"(min–max, n={n})"
        return f"{prefix} · derived — {n} {q_word} in this zone {detail}"
    if method == "derived_npc_levels":
        npc_word = "NPC" if n == 1 else "NPCs"
        detail = "(p20–p80)" if formula == "p20-p80" else f"(min–max, n={n})"
        return f"{prefix} · derived — {n} {npc_word} in this zone {detail}"
    return f"{prefix} · derived — {lr.get('label') or method}"


_CONFLICT_LAYER_LABELS = {
    "derived_client_exploration": "client ExplorationLevel",
    "derived_quest_levels": "oracle quest levels",
    "derived_npc_levels": "oracle NPC levels",
    "anchor_wiki": "Warcraft Wiki (facts only)",
    "anchor_client": "client ExplorationLevel anchor",
}


def _format_inputs_summary(inputs: dict[str, Any]) -> str:
    parts = [
        f"subtree areas: {int(inputs.get('subtree_areas') or 0)}",
        f"positive ExplorationLevel: {int(inputs.get('expl_positive') or 0)}",
    ]
    q_count = int(inputs.get("quests") or 0)
    q_src = inputs.get("quest_level_src") or {}
    if isinstance(q_src, dict) and q_src:
        q_layers = ", ".join(f"{k} {v}" for k, v in sorted(q_src.items()))
        parts.append(f"quests: {q_count} ({q_layers})")
    else:
        parts.append(f"quests: {q_count}")
    n_count = int(inputs.get("npcs") or 0)
    n_src = inputs.get("npc_level_src") or {}
    if isinstance(n_src, dict) and n_src:
        n_layers = ", ".join(f"{k} {v}" for k, v in sorted(n_src.items()))
        parts.append(f"NPCs: {n_count} ({n_layers})")
    else:
        parts.append(f"NPCs: {n_count}")
    return "; ".join(parts)


def _format_pins(info: dict[str, Any], lr: dict[str, Any]) -> str:
    meta = info.get("meta") or {}
    pins: list[str] = [f"rules v{lr.get('rules_version', '1.4')}"]
    if lr.get("source_build"):
        pins.append(f"source client build {lr['source_build']}")
    client_build = meta.get("client_build")
    if client_build:
        if lr.get("source_build") and lr["source_build"] != client_build:
            pins.append(f"live served build {client_build} (build gap)")
        else:
            pins.append(f"live served build {client_build}")
    meta_inputs = meta.get("inputs") or {}
    if isinstance(meta_inputs, dict):
        layer_builds: list[str] = []
        for k in ("questie", "polestar", "eglink"):
            entry = meta_inputs.get(k)
            if isinstance(entry, dict):
                b = entry.get("build") or entry.get("target_build")
                if b:
                    layer_builds.append(f"{k} {b}")
        if layer_builds:
            pins.append("world targets: " + ", ".join(layer_builds))
    if info.get("retrieved_at"):
        pins.append(f"retrieved {info['retrieved_at']}")
    if info.get("source_commit"):
        pins.append(f"commit {str(info['source_commit'])[:12]}")
    return " · ".join(pins)


def render_zone_level_html(info: dict[str, Any]) -> str:
    """Render the /zones/{id} level-range reading line + closed provenance drawer."""
    state = info.get("state")
    if state == "not_derivable":
        meta = info.get("meta") or {}
        derived_count, total_areas = _derive_zone_coverage_counts(meta)
        if derived_count is not None and total_areas is not None:
            cov_text = f"{derived_count:,} of {total_areas:,} areas have a derived range"
        elif derived_count is not None:
            cov_text = f"{derived_count:,} areas have a derived range"
        else:
            cov_text = "derived area count unavailable in oracle_meta"
        prov_parts: list[str] = []
        if meta.get("rules_version"):
            prov_parts.append(f"rules v{meta['rules_version']}")
        if meta.get("client_build"):
            prov_parts.append(f"live build {meta['client_build']}")
        prov_suffix = f"; {', '.join(prov_parts)}" if prov_parts else ""
        return (
            '<div class="zone-level-block" id="zone-level-range">'
            '<p class="muted zone-level-line">'
            "No level range can be derived for this zone — it has no client "
            f"exploration level, quests or NPCs ({_esc(cov_text)}{_esc(prov_suffix)})."
            "</p></div>"
        )
    if state == "unavailable":
        return (
            '<div class="zone-level-block" id="zone-level-range">'
            '<p class="annot-line zone-level-line">'
            '<span class="badge warn">Unavailable</span> '
            "<span>Level range unavailable — oracle zone-level derivation requires rules v1.4.</span>"
            "</p></div>"
        )
    lr = info.get("level_range")
    if not lr:
        return ""

    line = format_level_range_line(lr)
    inputs_summary = _format_inputs_summary(lr.get("inputs") or {})
    pins_summary = _format_pins(info, lr)

    rows = [
        f"<tr><th>Attribution</th><td>{_esc(lr['attribution'])}</td></tr>",
        (
            f"<tr><th>Method</th><td><code>{_esc(lr['method'])}</code> "
            f"({_esc(lr['derivation'])} · {_esc(lr['label'])} · {_esc(lr['tier'])})</td></tr>"
        ),
        (
            f"<tr><th>Formula</th><td><code>{_esc(lr['formula'])}</code> "
            f"(n={int(lr['sample_n'])})</td></tr>"
        ),
        f"<tr><th>Inputs</th><td>{_esc(inputs_summary)}</td></tr>",
        f"<tr><th>Pins</th><td>{_esc(pins_summary)}</td></tr>",
    ]
    conflicts = info.get("conflicts") or []
    if conflicts:
        conflict_items = []
        for c in conflicts:
            other_label = _CONFLICT_LAYER_LABELS.get(
                c["other_layer"], c["other_layer"]
            )
            val = str(c.get("other_value") or "").replace("-", "–")
            build_note = f" ({c['other_build']})" if c.get("other_build") else ""
            conflict_items.append(
                f"<li>Also derived from {_esc(other_label)}: "
                f"{_esc(val)}{_esc(build_note)}</li>"
            )
        rows.append(
            f"<tr><th>Conflicts ({len(conflicts)})</th>"
            f"<td><ul class=\"zone-level-conflicts\">{''.join(conflict_items)}</ul></td></tr>"
        )

    return (
        '<div class="zone-level-block" id="zone-level-range">'
        f'<p class="firstline zone-level-line">{_esc(line)}</p>'
        '<p class="muted zone-level-note">'
        "Every range here is derived — the client export stores at most one "
        "exploration level per area, not a stored min/max range. "
        "Source attribution is in Where this came from."
        "</p>"
        '<details class="zone-level-prov"><summary>Where this came from</summary>'
        f'<table class="provt">{"".join(rows)}</table>'
        "</details>"
        "</div>"
    )
