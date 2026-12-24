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
    inputs: dict[str, Any] = {}
    if raw.get("inputs_json"):
        try:
            parsed = json.loads(raw["inputs_json"])
            if isinstance(parsed, dict):
                inputs = parsed
        except json.JSONDecodeError:
            inputs = {}
    return {
        "rules_version": raw.get("rules_version"),
        "generated_at": raw.get("generated_at"),
        "inputs": inputs,
    }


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


def format_level_range_line(lr: dict[str, Any]) -> str:
    """Format the §5.1 plain-language reading-path level-range line."""
    min_lvl = int(lr["min"])
    max_lvl = int(lr["max"])
    prefix = f"Level {min_lvl}" if min_lvl == max_lvl else f"Levels {min_lvl}–{max_lvl}"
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
            if isinstance(entry, dict) and entry.get("target_build"):
                layer_builds.append(f"{k} {entry['target_build']}")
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
        return (
            '<div class="zone-level-block" id="zone-level-range">'
            '<p class="muted zone-level-line">'
            "No level range can be derived for this zone — it has no client "
            "exploration level, quests or NPCs (826 of 1,421 areas have a derived range)."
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
