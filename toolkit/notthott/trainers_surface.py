"""Held-data Parity Slice 3: Trainers (/trainers, /trainers/{id}, /spells/{id} #taught-by, API).

D3=A: both trainer layers are shown separately and never merged in any row:
- Primary observed tier: ``world:eglink`` (15 observed trainers / 867 services / 703 spells, build 1.60.1.71542, CC BY 4.0).
- Annotation tier: ``annot:cjber`` (222 class-trainer NPCs / 51 profession sets / 216 set NPCs, union 417, server-derived from CMaNGOS classic-db, low confidence).

Reads ONLY the Oracle v1.3+ synthesis tables (``oracle_trainers``,
``oracle_trainer_services``, ``oracle_trainer_annotations``, ``oracle_meta``,
``npcs``) and the pinned client export (``SpellName``, ``GlobalStrings``,
``UiMapAssignment``, ``AreaTable``) — never queries raw world layers directly.
"""

from __future__ import annotations

from collections.abc import Mapping
import json
import sqlite3
from html import escape
from typing import TYPE_CHECKING, Any

from . import schema, vendors_surface

if TYPE_CHECKING:
    from .routes import RequestContext

CAP_ROWS = 100
DEFAULT_PAGE_SIZE = 50
MAX_PAGE_SIZE = 200

EG_ATTRIBUTION = vendors_surface.EG_ATTRIBUTION
EG_DRAWER_ATTRIBUTION = vendors_surface.EG_DRAWER_ATTRIBUTION

CJBER_CONFIDENCE_LABEL = "server-derived, low confidence"
CJBER_ATTRIBUTION = (
    "Data from cjber SkillUp Forever & Tweaks Forever "
    "(GPL-3.0-or-later; CMaNGOS classic-db server-derived, low confidence)."
)
CJBER_DRAWER_ATTRIBUTION = (
    "Data from cjber SkillUp Forever (cjber/skillup-forever @ feecf5ed) and "
    "Tweaks Forever (cjber/tweaks-forever @ 109698d4), target build 1.60.1.71542; "
    "generated tables GPL-3.0-or-later; trainer/class fees labelled server-derived "
    "facts from CMaNGOS classic-db (GPL-3.0, pins 22b51464 / ec4f5961); "
    "annotation layer, never an oracle."
)


def _has_table(conn: sqlite3.Connection | None, name: str) -> bool:
    return vendors_surface._has_table(conn, name)


def _meta_dict(oconn: sqlite3.Connection | None) -> dict[str, str]:
    return vendors_surface._meta_dict(oconn)


def _json_loads(raw: str | None, default: Any) -> Any:
    return vendors_surface._json_loads(raw, default)


def _parse_version(raw: str | None) -> tuple[int, ...]:
    return vendors_surface._parse_version(raw)


def _layer_pins(meta: dict[str, str]) -> dict[str, Any]:
    inputs = _json_loads(meta.get("inputs_json"), {})
    if not isinstance(inputs, dict):
        inputs = {}
    eg_raw = inputs.get("eglink")
    eg_in: dict[str, Any] = eg_raw if isinstance(eg_raw, dict) else {}
    annot_raw = inputs.get("annot")
    annot_in: dict[str, Any] = annot_raw if isinstance(annot_raw, dict) else {}
    counters = _json_loads(meta.get("meta_counters_json"), {})
    if not isinstance(counters, dict):
        counters = {}
    surface_states = _json_loads(meta.get("surface_states_json"), {})
    if not isinstance(surface_states, dict):
        surface_states = {}
    return {
        "eg_build": eg_in.get("build"),
        "eg_retrieved_at": eg_in.get("retrieved_at"),
        "annot_build": annot_in.get("build"),
        "annot_retrieved_at": annot_in.get("retrieved_at"),
        "counters": counters,
        "surface_states": surface_states,
    }


def is_trainer_oracle_ready(
    oconn: sqlite3.Connection | None,
) -> tuple[bool, str | None, dict[str, str]]:
    """Return ``(ready, reason, meta)`` for Oracle v1.3+ trainer tables."""
    if oconn is None:
        return False, "oracle_absent", {}
    meta = _meta_dict(oconn)
    rules_version = meta.get("rules_version")
    if (
        not _has_table(oconn, "oracle_trainers")
        or not _has_table(oconn, "oracle_trainer_services")
        or not _has_table(oconn, "oracle_trainer_annotations")
        or _parse_version(rules_version) < (1, 3)
    ):
        return False, "oracle_v1_3_required", meta
    return True, None, meta


def _resolve_spell_names(
    client_conn: sqlite3.Connection | None, spell_ids: set[int]
) -> dict[int, str]:
    if client_conn is None or not spell_ids or not _has_table(client_conn, "SpellName"):
        return {}
    ids = sorted(spell_ids)
    out: dict[int, str] = {}
    for i in range(0, len(ids), 400):
        chunk = ids[i : i + 400]
        ph = ",".join("?" for _ in chunk)
        rows = client_conn.execute(
            f"SELECT ID, Name_lang FROM SpellName WHERE ID IN ({ph})", chunk
        ).fetchall()
        for r in rows:
            if r[1]:
                out[int(r[0])] = str(r[1])
    return out


def _resolve_zone_names(
    client_conn: sqlite3.Connection | None, area_ids: set[int]
) -> dict[int, str]:
    if client_conn is None or not area_ids or not _has_table(client_conn, "AreaTable"):
        return {}
    ids = sorted(area_ids)
    out: dict[int, str] = {}
    for i in range(0, len(ids), 400):
        chunk = ids[i : i + 400]
        ph = ",".join("?" for _ in chunk)
        rows = client_conn.execute(
            f"SELECT ID, AreaName_lang FROM AreaTable WHERE ID IN ({ph})", chunk
        ).fetchall()
        for r in rows:
            if r[1]:
                out[int(r[0])] = str(r[1])
    return out


def _resolve_npc_names(
    oconn: sqlite3.Connection, npc_ids: set[int]
) -> dict[int, str]:
    if not npc_ids:
        return {}
    ids = sorted(npc_ids)
    out: dict[int, str] = {}
    if _has_table(oconn, "oracle_trainers"):
        for i in range(0, len(ids), 400):
            chunk = ids[i : i + 400]
            ph = ",".join("?" for _ in chunk)
            for r in oconn.execute(
                f"SELECT npc_id, name_oracle FROM oracle_trainers WHERE npc_id IN ({ph})",
                chunk,
            ).fetchall():
                if r[1]:
                    out[int(r[0])] = str(r[1])
    missing = [nid for nid in ids if nid not in out]
    if missing and _has_table(oconn, "npcs"):
        for i in range(0, len(missing), 400):
            chunk = missing[i : i + 400]
            ph = ",".join("?" for _ in chunk)
            for r in oconn.execute(
                f"SELECT id, name FROM npcs WHERE id IN ({ph})", chunk
            ).fetchall():
                if r[1]:
                    out[int(r[0])] = str(r[1])
    return out


def _format_positions(
    positions_raw: list[dict[str, Any]],
    client_conn: sqlite3.Connection | None,
) -> list[dict[str, Any]]:
    ui_maps = {
        int(p["uiMap"])
        for p in positions_raw
        if isinstance(p, dict) and p.get("uiMap") is not None
    }
    uimap_to_area = vendors_surface._resolve_uimap_zones(client_conn, ui_maps)
    area_names = _resolve_zone_names(client_conn, set(uimap_to_area.values()))
    out: list[dict[str, Any]] = []
    for p in positions_raw:
        if not isinstance(p, dict):
            continue
        um = int(p["uiMap"]) if p.get("uiMap") is not None else None
        area_id = uimap_to_area.get(um) if um is not None else None
        out.append(
            {
                "ui_map": um,
                "zone_id": area_id,
                "zone_name": area_names.get(area_id) if area_id is not None else None,
                "map_x": p.get("mapX"),
                "map_y": p.get("mapY"),
                "world_x": p.get("worldX"),
                "world_y": p.get("worldY"),
            }
        )
    return out


def query_trainers_index(
    oconn: sqlite3.Connection | None,
    *,
    page: int = 1,
    page_size: int = DEFAULT_PAGE_SIZE,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | Mapping[str, Any] | None = None,
) -> dict[str, Any] | None:
    """Query the union trainer index (EG primary + cjber annotation, separated)."""
    client_build = schema.normalize_client_build(client_build)
    ready, _reason, meta = is_trainer_oracle_ready(oconn)
    if not ready or oconn is None:
        return None

    pins = _layer_pins(meta)
    surface_states = pins["surface_states"]
    eg_state = surface_states.get("trainers_eg", "available")
    annot_state = surface_states.get("trainers_annot", "available")
    if eg_state == "unavailable" and annot_state == "unavailable":
        # Both layers explicitly marked unavailable in oracle_meta.
        return {
            "both_unavailable": True,
            "api": {
                "kind": "trainer_index",
                "total": 0,
                "page": page,
                "page_size": page_size,
                "rows": [],
                "groups": {
                    "recorded": 0,
                    "class_trainers": 0,
                    "trainer_sets": {"sets": 0, "npcs": 0},
                    "cjber_union": 0,
                    "union": 0,
                    "overlap": 0,
                    "eg_cjber_overlap": 0,
                },
                "layers": {"world:eglink": "unavailable", "annot:cjber": "unavailable"},
                "attribution": {
                    "world:eglink": EG_ATTRIBUTION,
                    "annot:cjber": CJBER_ATTRIBUTION,
                },
            },
            "meta": {
                "eg_build": pins["eg_build"],
                "annot_build": pins["annot_build"],
                "client_build": client_build,
                "eg_state": "unavailable",
                "annot_state": "unavailable",
                "counters": pins["counters"],
            },
            "eg_rows": [],
            "eg_totals": {},
            "class_groups": [],
            "set_rows": [],
            "fee_stats": {},
        }

    all_trainers = oconn.execute(
        "SELECT npc_id, name_oracle, eg_present, trainer_type, tradeskill, "
        "services_count, sources_players, last_seen, positions_json, "
        "cjber_class, cjber_trainer_index, cjber_sets_json "
        "FROM oracle_trainers ORDER BY npc_id ASC"
    ).fetchall()

    total_union = len(all_trainers)
    eg_count = 0
    class_count = 0
    set_npcs_count = 0
    cjber_union_count = 0
    overlap_class_sets = 0
    eg_cjber_overlap = 0

    rows_all_api: list[dict[str, Any]] = []
    eg_rows_html: list[dict[str, Any]] = []
    eg_pos_total = 0
    eg_uimaps: set[int] = set()
    eg_dates: list[str] = []

    for r in all_trainers:
        nid = int(r[0])
        name = str(r[1]) if r[1] else None
        eg_pres = bool(int(r[2] or 0))
        t_type = int(r[3]) if r[3] is not None else None
        tradeskill = bool(int(r[4])) if r[4] is not None else None
        svc_cnt = int(r[5]) if r[5] is not None else None
        src_players = int(r[6]) if r[6] is not None else None
        last_seen = str(r[7]) if r[7] is not None else None
        pos_list = _json_loads(r[8], [])
        if not isinstance(pos_list, list):
            pos_list = []
        cj_class = str(r[9]) if r[9] is not None else None
        cj_idx = int(r[10]) if r[10] is not None else None
        cj_sets = _json_loads(r[11], [])
        if not isinstance(cj_sets, list):
            cj_sets = []
        cj_sets_ints = [int(x) for x in cj_sets]
        has_cjber = cj_class is not None or bool(cj_sets_ints)

        if eg_pres:
            eg_count += 1
            eg_pos_total += len(pos_list)
            for p in pos_list:
                if isinstance(p, dict) and p.get("uiMap") is not None:
                    eg_uimaps.add(int(p["uiMap"]))
            if last_seen:
                eg_dates.append(last_seen)
            eg_rows_html.append(
                {
                    "npc_id": nid,
                    "name": name or f"Trainer #{nid}",
                    "trainer_type": t_type,
                    "tradeskill": tradeskill,
                    "services_count": svc_cnt or 0,
                    "positions_count": len(pos_list),
                    "sources_players": src_players,
                    "last_seen": last_seen,
                }
            )
        if cj_class is not None:
            class_count += 1
        if cj_sets_ints:
            set_npcs_count += 1
        if has_cjber:
            cjber_union_count += 1
        if cj_class is not None and cj_sets_ints:
            overlap_class_sets += 1
        if eg_pres and has_cjber:
            eg_cjber_overlap += 1

        layers: list[str] = []
        if eg_pres:
            layers.append("world:eglink")
        if has_cjber:
            layers.append("annot:cjber")

        rows_all_api.append(
            {
                "npc_id": nid,
                "name": name,
                "eg_recorded": eg_pres,
                "services_count": svc_cnt if eg_pres else None,
                "sources_players": src_players if eg_pres else None,
                "last_seen": last_seen if eg_pres else None,
                "trainer_type": t_type if eg_pres else None,
                "tradeskill": tradeskill if eg_pres else None,
                "cjber_class": cj_class,
                "cjber_trainer_index": cj_idx,
                "cjber_set_ids": cj_sets_ints,
                "cjber_confidence": CJBER_CONFIDENCE_LABEL if has_cjber else None,
                "layers": layers,
            }
        )

    start = (page - 1) * page_size
    page_rows = rows_all_api[start : start + page_size]

    # EG service / spell counts
    eg_svc_rows = oconn.execute(
        "SELECT DISTINCT spell_id FROM oracle_trainer_services"
    ).fetchall()
    eg_distinct_spells = {int(r[0]) for r in eg_svc_rows}
    eg_services_total = oconn.execute(
        "SELECT COUNT(*) FROM oracle_trainer_services"
    ).fetchone()[0]
    eg_spell_names = _resolve_spell_names(client_conn, eg_distinct_spells)

    # cjber class spells & trainers
    cs_rows = oconn.execute(
        "SELECT key_a, key_b FROM oracle_trainer_annotations WHERE kind='class_spell' ORDER BY key_a ASC, key_b ASC"
    ).fetchall()
    cs_spell_ids = {int(r[1]) for r in cs_rows}
    cs_spell_names = _resolve_spell_names(client_conn, cs_spell_ids)
    by_class: dict[str, list[dict[str, Any]]] = {}
    for cls_name, sp_id in cs_rows:
        cname = str(cls_name)
        sid = int(sp_id)
        by_class.setdefault(cname, []).append(
            {"spell_id": sid, "name": cs_spell_names.get(sid)}
        )

    class_npcs_by_cls: dict[str, list[dict[str, Any]]] = {}
    for r in all_trainers:
        if r[9] is not None:
            cname = str(r[9])
            nid = int(r[0])
            class_npcs_by_cls.setdefault(cname, []).append(
                {"npc_id": nid, "name": str(r[1]) if r[1] else f"NPC #{nid}"}
            )

    class_groups: list[dict[str, Any]] = []
    for cname in sorted(set(by_class.keys()) | set(class_npcs_by_cls.keys())):
        spells_list = by_class.get(cname, [])
        npcs_list = class_npcs_by_cls.get(cname, [])
        class_groups.append(
            {
                "class_name": cname,
                "spell_count": len(spells_list),
                "spells": spells_list,
                "trainer_npcs": npcs_list,
                "confidence": CJBER_CONFIDENCE_LABEL,
            }
        )

    # cjber trainer sets & fees
    tset_rows = oconn.execute(
        "SELECT key_b, payload_json FROM oracle_trainer_annotations WHERE kind='trainer_set' ORDER BY key_b ASC"
    ).fetchall()
    rts_rows = oconn.execute(
        "SELECT key_b, key_c FROM oracle_trainer_annotations WHERE kind='recipe_trainer_set'"
    ).fetchall()
    fee_rows = oconn.execute(
        "SELECT key_b, payload_json FROM oracle_trainer_annotations WHERE kind='trainer_fee'"
    ).fetchall()
    fee_by_spell: dict[int, dict[str, Any]] = {}
    for sp_id, pj in fee_rows:
        fee_by_spell[int(sp_id)] = _json_loads(pj, {})
    fee_spell_names = _resolve_spell_names(client_conn, set(fee_by_spell.keys()))
    unresolved_fees = sorted(sid for sid in fee_by_spell if sid not in fee_spell_names)

    recipes_by_set: dict[int, list[int]] = {}
    for sp_id, set_id in rts_rows:
        recipes_by_set.setdefault(int(set_id), []).append(int(sp_id))

    all_set_npc_ids: set[int] = set()
    parsed_sets: list[tuple[int, list[int]]] = []
    for set_id_raw, pj in tset_rows:
        sid = int(set_id_raw)
        payload = _json_loads(pj, {})
        nids = [int(x) for x in (payload.get("npc_ids") or [])]
        all_set_npc_ids.update(nids)
        parsed_sets.append((sid, nids))
    set_npc_names = _resolve_npc_names(oconn, all_set_npc_ids)

    set_rows_html: list[dict[str, Any]] = []
    for sid, nids in parsed_sets:
        rec_spells = recipes_by_set.get(sid, [])
        req_skills = sorted(
            {
                int(fee_by_spell[sp]["required_base_skill"])
                for sp in rec_spells
                if sp in fee_by_spell
                and fee_by_spell[sp].get("required_base_skill") is not None
            }
        )
        fee_cnt = sum(1 for sp in rec_spells if sp in fee_by_spell)
        set_rows_html.append(
            {
                "set_id": sid,
                "npcs": [
                    {"npc_id": nid, "name": set_npc_names.get(nid, f"NPC #{nid}")}
                    for nid in nids
                ],
                "recipes_count": len(rec_spells),
                "fee_rows_count": fee_cnt,
                "required_skills": req_skills,
                "confidence": CJBER_CONFIDENCE_LABEL,
            }
        )

    ranks_count = oconn.execute(
        "SELECT COUNT(*) FROM oracle_trainer_annotations WHERE kind='trainer_rank'"
    ).fetchone()[0]
    abilities_count = oconn.execute(
        "SELECT COUNT(*) FROM oracle_trainer_annotations WHERE kind='trainer_ability'"
    ).fetchone()[0]
    levels_count = oconn.execute(
        "SELECT COUNT(*) FROM oracle_trainer_annotations WHERE kind='trainer_level'"
    ).fetchone()[0]

    eg_avail = "unavailable" if eg_state == "unavailable" else ("available" if eg_count else "empty")
    annot_avail = (
        "unavailable"
        if annot_state == "unavailable"
        else ("available" if cjber_union_count else "empty")
    )

    return {
        "both_unavailable": False,
        "api": {
            "kind": "trainer_index",
            "total": total_union,
            "page": page,
            "page_size": page_size,
            "rows": page_rows,
            "groups": {
                "recorded": eg_count,
                "class_trainers": class_count,
                "trainer_sets": {"sets": len(set_rows_html), "npcs": set_npcs_count},
                "cjber_union": cjber_union_count,
                "union": total_union,
                "overlap": overlap_class_sets,
                "eg_cjber_overlap": eg_cjber_overlap,
            },
            "layers": {
                "world:eglink": eg_avail,
                "annot:cjber": annot_avail,
            },
            "attribution": {
                "world:eglink": EG_ATTRIBUTION,
                "annot:cjber": CJBER_ATTRIBUTION,
            },
        },
        "meta": {
            "eg_build": pins["eg_build"],
            "annot_build": pins["annot_build"],
            "client_build": client_build,
            "eg_state": eg_avail,
            "annot_state": annot_avail,
            "counters": pins["counters"],
        },
        "eg_rows": eg_rows_html,
        "eg_totals": {
            "trainers": eg_count,
            "services": int(eg_services_total),
            "distinct_spells": len(eg_distinct_spells),
            "resolved_spells": len(eg_spell_names),
            "positions": eg_pos_total,
            "maps": len(eg_uimaps),
            "min_date": min(eg_dates) if eg_dates else None,
            "max_date": max(eg_dates) if eg_dates else None,
        },
        "class_groups": class_groups,
        "set_rows": set_rows_html,
        "fee_stats": {
            "total_fees": len(fee_by_spell),
            "resolved_fees": len(fee_spell_names),
            "unresolved_spell_ids": unresolved_fees,
            "recipes_total": len(rts_rows),
            "ranks_count": int(ranks_count),
            "abilities_count": int(abilities_count),
            "levels_count": int(levels_count),
            "cjber_distinct_class_spells": len(cs_spell_ids),
        },
    }


def query_trainer_record(
    oconn: sqlite3.Connection | None,
    npc_id: int,
    *,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | Mapping[str, Any] | None = None,
    client_meta: dict[str, Any] | None = None,
) -> dict[str, Any]:
    """Query a single trainer record by ``npc_id`` across both separated layers."""
    client_build = schema.normalize_client_build(client_build)
    ready, reason, meta = is_trainer_oracle_ready(oconn)
    if not ready or oconn is None:
        return {"status": "unavailable", "reason": reason}

    pins = _layer_pins(meta)
    surface_states = pins["surface_states"]
    eg_state = surface_states.get("trainers_eg", "available")
    annot_state = surface_states.get("trainers_annot", "available")
    if eg_state == "unavailable" and annot_state == "unavailable":
        return {"status": "unavailable", "reason": "trainer_layers_unavailable"}

    trow = oconn.execute(
        "SELECT npc_id, name_oracle, eg_present, trainer_type, tradeskill, "
        "services_count, sources_players, last_seen, positions_json, "
        "cjber_class, cjber_trainer_index, cjber_sets_json "
        "FROM oracle_trainers WHERE npc_id = ?",
        (npc_id,),
    ).fetchone()
    if trow is None:
        npc_exists = False
        if _has_table(oconn, "npcs"):
            npc_exists = (
                oconn.execute("SELECT 1 FROM npcs WHERE id = ?", (npc_id,)).fetchone()
                is not None
            )
        return {"status": "not_found", "npc_exists": npc_exists}

    name = str(trow[1]) if trow[1] is not None else None
    eg_pres = bool(int(trow[2] or 0))
    t_type = int(trow[3]) if trow[3] is not None else None
    tradeskill = bool(int(trow[4])) if trow[4] is not None else None
    sources_players = int(trow[6]) if trow[6] is not None else None
    last_seen = str(trow[7]) if trow[7] is not None else None
    positions_raw = _json_loads(trow[8], [])
    if not isinstance(positions_raw, list):
        positions_raw = []
    cj_class = str(trow[9]) if trow[9] is not None else None
    cj_idx = int(trow[10]) if trow[10] is not None else None
    cj_sets_raw = _json_loads(trow[11], [])
    if not isinstance(cj_sets_raw, list):
        cj_sets_raw = []
    cj_set_ids = [int(x) for x in cj_sets_raw]

    standing_map = vendors_surface.load_standing_map(client_conn)

    # 1. EG recorded block
    recorded_block: dict[str, Any] | None = None
    if eg_pres:
        srows = oconn.execute(
            "SELECT spell_id, rank_text, level, skill, skill_rank, costs_json, entry_sources "
            "FROM oracle_trainer_services WHERE npc_id = ? ORDER BY spell_id ASC",
            (npc_id,),
        ).fetchall()
        eg_spell_ids = {int(r[0]) for r in srows}
        eg_spell_names = _resolve_spell_names(client_conn, eg_spell_ids)
        services: list[dict[str, Any]] = []
        for r in srows:
            sp_id = int(r[0])
            costs_raw = _json_loads(r[5], {})
            if not isinstance(costs_raw, dict):
                costs_raw = {}
            services.append(
                {
                    "spell_id": sp_id,
                    "name": eg_spell_names.get(sp_id),
                    "rank_text": str(r[1]) if r[1] is not None else None,
                    "level": int(r[2]) if r[2] is not None else None,
                    "skill": int(r[3]) if r[3] is not None else None,
                    "skill_rank": int(r[4]) if r[4] is not None else None,
                    "costs_raw": costs_raw,
                    "costs_decoded": vendors_surface.decode_costs(costs_raw, standing_map),
                    "entry_sources": int(r[6]) if r[6] is not None else None,
                }
            )
        recorded_block = {
            "availability": "available" if services else "empty",
            "services_count": len(services),
            "trainer_type": t_type,
            "tradeskill": tradeskill,
            "sources_players": sources_players,
            "last_seen": last_seen,
            "positions": _format_positions(positions_raw, client_conn),
            "services": services,
            "eg_pin": {
                "build": pins["eg_build"],
                "retrieved_at": pins["eg_retrieved_at"],
                "attribution": EG_ATTRIBUTION,
            },
        }

    # 2. cjber class trainer block
    class_trainer_block: dict[str, Any] | None = None
    if cj_class is not None:
        cs_rows = oconn.execute(
            "SELECT key_b, payload_json FROM oracle_trainer_annotations "
            "WHERE kind='class_spell' AND key_a = ? ORDER BY key_b ASC",
            (cj_class,),
        ).fetchall()
        cs_ids = {int(r[0]) for r in cs_rows}
        cs_names = _resolve_spell_names(client_conn, cs_ids)
        cs_spells: list[dict[str, Any]] = []
        for sp_raw, pj in cs_rows:
            sp_id = int(sp_raw)
            payload = _json_loads(pj, {})
            cs_spells.append(
                {
                    "spell_id": sp_id,
                    "name": cs_names.get(sp_id),
                    "level": payload.get("level"),
                    "fee_copper": payload.get("fee_copper"),
                    "skill_line": payload.get("skill_line"),
                }
            )
        class_trainer_block = {
            "class": cj_class,
            "trainer_index": cj_idx,
            "class_spell_count": len(cs_spells),
            "confidence": CJBER_CONFIDENCE_LABEL,
            "label": "server_derived_cmangos_client_verified_ids",
            "caveat": (
                "Class-level list: cjber records the class spell list and trainer NPC IDs, "
                "not which spells each individual NPC teaches."
            ),
            "spells": cs_spells,
        }

    # 3. cjber trainer sets
    trainer_sets_list: list[dict[str, Any]] = []
    set_recipe_spell_ids: set[int] = set()
    if cj_set_ids:
        ph = ",".join("?" for _ in cj_set_ids)
        rts_rows = oconn.execute(
            f"SELECT key_b, key_c FROM oracle_trainer_annotations WHERE kind='recipe_trainer_set' AND key_c IN ({ph}) ORDER BY key_b ASC",
            cj_set_ids,
        ).fetchall()
        tset_rows = oconn.execute(
            f"SELECT key_b, payload_json FROM oracle_trainer_annotations WHERE kind='trainer_set' AND key_b IN ({ph})",
            cj_set_ids,
        ).fetchall()
        tset_map = {int(r[0]): _json_loads(r[1], {}) for r in tset_rows}
        co_npc_ids: set[int] = set()
        for payload in tset_map.values():
            for nid in payload.get("npc_ids") or []:
                co_npc_ids.add(int(nid))
        co_npc_names = _resolve_npc_names(oconn, co_npc_ids)

        rec_by_set: dict[int, list[int]] = {}
        for sp_raw, set_raw in rts_rows:
            sp_id = int(sp_raw)
            set_recipe_spell_ids.add(sp_id)
            rec_by_set.setdefault(int(set_raw), []).append(sp_id)

        fee_map: dict[int, dict[str, Any]] = {}
        lvl_map: dict[int, int] = {}
        if set_recipe_spell_ids:
            sph = ",".join("?" for _ in set_recipe_spell_ids)
            s_args = sorted(set_recipe_spell_ids)
            for r in oconn.execute(
                f"SELECT key_b, payload_json FROM oracle_trainer_annotations WHERE kind='trainer_fee' AND key_b IN ({sph})",
                s_args,
            ).fetchall():
                fee_map[int(r[0])] = _json_loads(r[1], {})
            for r in oconn.execute(
                f"SELECT key_b, payload_json FROM oracle_trainer_annotations WHERE kind='trainer_level' AND key_b IN ({sph})",
                s_args,
            ).fetchall():
                p = _json_loads(r[1], {})
                if p.get("required_level") is not None:
                    lvl_map[int(r[0])] = int(p["required_level"])

        rec_spell_names = _resolve_spell_names(client_conn, set_recipe_spell_ids)
        for sid in sorted(cj_set_ids):
            payload = tset_map.get(sid, {})
            nids = [int(x) for x in (payload.get("npc_ids") or [])]
            recipes: list[dict[str, Any]] = []
            for sp_id in rec_by_set.get(sid, []):
                fee_p = fee_map.get(sp_id, {})
                sp_name = rec_spell_names.get(sp_id)
                recipes.append(
                    {
                        "spell_id": sp_id,
                        "name": sp_name,
                        "resolved": sp_name is not None,
                        "fee_copper": fee_p.get("fee_copper"),
                        "required_base_skill": fee_p.get("required_base_skill"),
                        "required_level": fee_p.get("required_level") or lvl_map.get(sp_id),
                        "confidence": CJBER_CONFIDENCE_LABEL,
                    }
                )
            trainer_sets_list.append(
                {
                    "set_id": sid,
                    "npc_ids": nids,
                    "npcs": [
                        {"npc_id": nid, "name": co_npc_names.get(nid, f"NPC #{nid}")}
                        for nid in nids
                    ],
                    "recipes": recipes,
                    "confidence": CJBER_CONFIDENCE_LABEL,
                    "label": "server_derived_cmangos_forever_adjusted",
                }
            )

    # 4. cjber trainer_ability annotations for this NPC
    ab_rows = oconn.execute(
        "SELECT key_c, derivation, confidence, label FROM oracle_trainer_annotations "
        "WHERE kind='trainer_ability' AND key_b = ? ORDER BY key_c ASC",
        (npc_id,),
    ).fetchall()
    ab_spell_ids = {int(r[0]) for r in ab_rows}
    ab_spell_names = _resolve_spell_names(client_conn, ab_spell_ids)
    abilities = [
        {
            "required_spell_id": int(r[0]),
            "name": ab_spell_names.get(int(r[0])),
            "derivation": str(r[1]),
            "confidence": CJBER_CONFIDENCE_LABEL,
            "raw_confidence": str(r[2]),
            "label": str(r[3]),
        }
        for r in ab_rows
    ]

    layers = {
        "world:eglink": "available" if eg_pres else ("unavailable" if eg_state == "unavailable" else "missing"),
        "annot:cjber": "available"
        if (cj_class is not None or cj_set_ids or abilities)
        else ("unavailable" if annot_state == "unavailable" else "missing"),
    }

    cmeta = client_meta or {}
    if not cmeta and client_conn is not None and _has_table(client_conn, "_meta"):
        cmeta = {
            str(r[0]): str(r[1])
            for r in client_conn.execute("SELECT key, value FROM _meta").fetchall()
        }
    client_build = client_build or cmeta.get("build_version") or cmeta.get("build")
    locale = str(cmeta.get("locale") or "enUS")
    hotfix_pin = schema.read_hotfix_pin(cmeta, client_conn)
    hotfix_applied = (hotfix_pin["status"] == "applied") or bool(cmeta.get("hotfix_applied"))

    missing: list[str] = []
    gaps: list[str] = []
    if not eg_pres:
        missing.append("recorded_services")
        gaps.append("eglink_trainer_not_recorded")
    if cj_class is None and not cj_set_ids:
        missing.append("cjber_annotation")
        gaps.append("cjber_trainer_not_recorded")

    api_payload = {
        "kind": "trainer",
        "id": npc_id,
        "availability": "available" if (eg_pres and recorded_block and recorded_block["services"]) else "partial",
        "build": client_build,
        "locale": locale,
        "hotfix_applied": hotfix_applied,
        "fields": {
            "npc_id": npc_id,
            "name": name,
            "eg_recorded": eg_pres,
            "cjber_class": cj_class,
            "cjber_set_ids": cj_set_ids,
        },
        "missing": missing,
        "gaps": gaps,
        "provenance": {
            "name": "oracle:npcs",
            "recorded": "world:eglink" if eg_pres else None,
            "annotation": "annot:cjber" if (cj_class is not None or cj_set_ids) else None,
        },
        "recorded": recorded_block,
        "class_trainer": class_trainer_block,
        "trainer_sets": trainer_sets_list,
        "annotations": {
            "abilities": abilities,
        },
        "layers": layers,
        "attribution": {
            "world:eglink": EG_ATTRIBUTION,
            "annot:cjber": CJBER_ATTRIBUTION,
        },
    }

    return {
        "status": "ok",
        "api": api_payload,
        "meta": {
            "eg_build": pins["eg_build"],
            "eg_retrieved_at": pins["eg_retrieved_at"],
            "annot_build": pins["annot_build"],
            "annot_retrieved_at": pins["annot_retrieved_at"],
            "client_build": client_build,
            "standing_map": standing_map,
            "counters": pins["counters"],
        },
    }


def spell_taught_by_context(
    oconn: sqlite3.Connection | None,
    spell_id: int,
    *,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | Mapping[str, Any] | None = None,
) -> dict[str, Any]:
    """Build ``taught_by`` context for ``/spells/{id}`` and ``/api/v1/spells/{id}``."""
    client_build = schema.normalize_client_build(client_build)
    ready, reason, meta = is_trainer_oracle_ready(oconn)
    if not ready or oconn is None:
        return {
            "api": {
                "availability": "unavailable",
                "recorded_count": 0,
                "class_count": 0,
                "set_count": 0,
                "recorded_rows": [],
                "class_rows": [],
                "set_rows": [],
                "rows": [],
                "layers": {"world:eglink": "unavailable", "annot:cjber": "unavailable"},
                "attribution": {
                    "world:eglink": EG_ATTRIBUTION,
                    "annot:cjber": CJBER_ATTRIBUTION,
                },
            },
            "meta": {
                "reason": reason,
                "eg_build": None,
                "annot_build": None,
                "client_build": client_build,
                "eg_services": 0,
                "eg_distinct_spells": 0,
                "cjber_class_spells": 0,
                "standing_map": {},
            },
        }

    pins = _layer_pins(meta)
    counters = pins["counters"]
    surface_states = pins["surface_states"]
    eg_state = surface_states.get("trainers_eg", "available")
    annot_state = surface_states.get("trainers_annot", "available")
    standing_map = vendors_surface.load_standing_map(client_conn)

    # Tier 1: EG Link recorded trainers
    srows = oconn.execute(
        "SELECT s.npc_id, t.name_oracle, s.rank_text, s.level, s.skill, s.skill_rank, "
        "s.costs_json, s.entry_sources, t.sources_players "
        "FROM oracle_trainer_services s "
        "JOIN oracle_trainers t ON t.npc_id = s.npc_id "
        "WHERE s.spell_id = ? ORDER BY s.npc_id ASC",
        (spell_id,),
    ).fetchall()
    recorded_rows: list[dict[str, Any]] = []
    for r in srows:
        costs_raw = _json_loads(r[6], {})
        if not isinstance(costs_raw, dict):
            costs_raw = {}
        recorded_rows.append(
            {
                "tier": "recorded",
                "layer": "world:eglink",
                "npc_id": int(r[0]),
                "name": str(r[1]) if r[1] is not None else None,
                "rank_text": str(r[2]) if r[2] is not None else None,
                "level": int(r[3]) if r[3] is not None else None,
                "skill": int(r[4]) if r[4] is not None else None,
                "skill_rank": int(r[5]) if r[5] is not None else None,
                "costs_raw": costs_raw,
                "costs_decoded": vendors_surface.decode_costs(costs_raw, standing_map),
                "entry_sources": int(r[7]) if r[7] is not None else None,
                "sources_players": int(r[8]) if r[8] is not None else None,
            }
        )

    # Tier 2a: cjber class_spell
    crows = oconn.execute(
        "SELECT key_a, payload_json, derivation, label FROM oracle_trainer_annotations "
        "WHERE kind='class_spell' AND key_b = ? ORDER BY key_a ASC",
        (spell_id,),
    ).fetchall()
    class_rows: list[dict[str, Any]] = []
    for r in crows:
        payload = _json_loads(r[1], {})
        class_rows.append(
            {
                "tier": "cjber_annotation",
                "layer": "annot:cjber",
                "class_name": str(r[0]),
                "level": payload.get("level"),
                "fee_copper": payload.get("fee_copper"),
                "skill_line": payload.get("skill_line"),
                "confidence": CJBER_CONFIDENCE_LABEL,
                "derivation": str(r[2]),
                "label": str(r[3]),
                "caveat": "Class-level list: cjber does not record which individual NPC teaches this spell.",
            }
        )

    # Tier 2b: cjber recipe_trainer_set + trainer_fee
    rts_rows = oconn.execute(
        "SELECT key_c FROM oracle_trainer_annotations "
        "WHERE kind='recipe_trainer_set' AND key_b = ? ORDER BY key_c ASC",
        (spell_id,),
    ).fetchall()
    set_rows: list[dict[str, Any]] = []
    if rts_rows:
        set_ids = [int(r[0]) for r in rts_rows]
        ph = ",".join("?" for _ in set_ids)
        tset_rows = oconn.execute(
            f"SELECT key_b, payload_json FROM oracle_trainer_annotations WHERE kind='trainer_set' AND key_b IN ({ph})",
            set_ids,
        ).fetchall()
        tset_map = {int(r[0]): _json_loads(r[1], {}) for r in tset_rows}
        fee_row = oconn.execute(
            "SELECT payload_json FROM oracle_trainer_annotations WHERE kind='trainer_fee' AND key_b = ? LIMIT 1",
            (spell_id,),
        ).fetchone()
        fee_p = _json_loads(fee_row[0], {}) if fee_row else {}
        for sid in set_ids:
            nids = [int(x) for x in (tset_map.get(sid, {}).get("npc_ids") or [])]
            set_rows.append(
                {
                    "tier": "cjber_annotation",
                    "layer": "annot:cjber",
                    "set_id": sid,
                    "npc_ids": nids,
                    "fee_copper": fee_p.get("fee_copper"),
                    "required_base_skill": fee_p.get("required_base_skill"),
                    "required_level": fee_p.get("required_level"),
                    "confidence": CJBER_CONFIDENCE_LABEL,
                }
            )

    eg_services = int(
        counters.get("trainer_eg_services")
        or oconn.execute("SELECT COUNT(*) FROM oracle_trainer_services").fetchone()[0]
    )
    eg_distinct_spells = int(
        counters.get("trainer_eg_distinct_spells")
        or oconn.execute(
            "SELECT COUNT(DISTINCT spell_id) FROM oracle_trainer_services"
        ).fetchone()[0]
    )
    cjber_class_spells = int(
        oconn.execute(
            "SELECT COUNT(*) FROM oracle_trainer_annotations WHERE kind='class_spell'"
        ).fetchone()[0]
    )

    combined_rows = recorded_rows + class_rows + set_rows
    if eg_state == "unavailable" and annot_state == "unavailable":
        avail = "unavailable"
    elif combined_rows:
        avail = "available"
    else:
        avail = "empty"

    return {
        "api": {
            "availability": avail,
            "recorded_count": len(recorded_rows),
            "class_count": len(class_rows),
            "set_count": len(set_rows),
            "recorded_rows": recorded_rows,
            "class_rows": class_rows,
            "set_rows": set_rows,
            "rows": combined_rows,
            "layers": {
                "world:eglink": "unavailable" if eg_state == "unavailable" else "available",
                "annot:cjber": "unavailable" if annot_state == "unavailable" else "available",
            },
            "attribution": {
                "world:eglink": EG_ATTRIBUTION,
                "annot:cjber": CJBER_ATTRIBUTION,
            },
        },
        "meta": {
            "reason": None,
            "eg_build": pins["eg_build"],
            "eg_retrieved_at": pins["eg_retrieved_at"],
            "annot_build": pins["annot_build"],
            "annot_retrieved_at": pins["annot_retrieved_at"],
            "client_build": client_build,
            "eg_services": eg_services,
            "eg_distinct_spells": eg_distinct_spells,
            "cjber_class_spells": cjber_class_spells,
            "standing_map": standing_map,
        },
    }


def query_spell_taught_by(
    oconn: sqlite3.Connection | None,
    spell_id: int,
    *,
    client_conn: sqlite3.Connection | None = None,
    client_build: str | Mapping[str, Any] | None = None,
) -> dict[str, Any]:
    return spell_taught_by_context(
        oconn, spell_id, client_conn=client_conn, client_build=client_build
    )["api"]


def render_trainers_index_html(ctx: dict[str, Any]) -> str:
    """Render HTML body for ``GET /trainers`` with both tiers strictly separated."""
    api = ctx["api"]
    meta = ctx["meta"]
    groups = api["groups"]
    eg_build = meta.get("eg_build") or "—"
    annot_build = meta.get("annot_build") or "—"
    client_build = meta.get("client_build") or "—"

    crumb = '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>Trainers</div>'
    if ctx.get("both_unavailable"):
        return (
            f'<div class="wrap-detail">{crumb}<h1>Trainers</h1>'
            '<div class="missing-note">'
            "<p>Recorded trainer services unavailable — oracle synthesis does not include the EG Link trainer layer.</p>"
            "<p>Class/profession trainer annotation unavailable — annot:cjber was not an oracle input.</p>"
            "</div></div>"
        )

    eg_t = ctx["eg_totals"]
    fee_s = ctx["fee_stats"]

    lead = (
        f'<p class="sources-lead" style="max-width:60ch">Two layers, never merged: '
        f'{groups["recorded"]:,} trainers recorded by players through EG Link '
        f'(services observed; build {escape(str(eg_build))}) and '
        f'{groups["class_trainers"]:,} class-trainer NPCs / '
        f'{groups["trainer_sets"]["sets"]:,} profession trainer sets from the cjber annotation '
        f'({CJBER_CONFIDENCE_LABEL}; not client data).</p>'
        f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
        f'<p class="sources-attr">{escape(CJBER_ATTRIBUTION)}</p>'
        f'<p class="sources-builds">Layer builds: '
        f'<span class="mono">world:eglink {escape(str(eg_build))}</span> · '
        f'<span class="mono">annot:cjber {escape(str(annot_build))}</span> '
        f'(served client <span class="mono">{escape(str(client_build))}</span>).</p>'
    )

    # Section 1: EG Link primary tier
    if meta.get("eg_state") == "unavailable":
        sec1 = (
            '<section class="sources-section" id="recorded-trainers">'
            "<h2>Recorded trainers (EG Link — primary observed tier)</h2>"
            '<p class="sources-empty">Recorded trainer services unavailable — '
            "oracle synthesis does not include the EG Link trainer layer.</p>"
            "</section>"
        )
    elif not ctx["eg_rows"]:
        sec1 = (
            '<section class="sources-section" id="recorded-trainers">'
            "<h2>Recorded trainers (EG Link — primary observed tier)</h2>"
            '<p class="sources-empty">No trainers recorded in EG Link (empty).</p>'
            "</section>"
        )
    else:
        eg_tbody = ""
        for r in ctx["eg_rows"]:
            nid = r["npc_id"]
            ts = "yes" if r["tradeskill"] else "no"
            tt = str(r["trainer_type"]) if r["trainer_type"] is not None else "—"
            players = str(r["sources_players"]) if r["sources_players"] is not None else "—"
            last_seen = r["last_seen"] or "—"
            eg_tbody += (
                f'<tr><td><a href="/trainers/{nid}">{escape(r["name"])}</a> '
                f'<span class="muted">(<a href="/npcs/{nid}">NPC #{nid}</a>)</span></td>'
                f'<td class="mono">{escape(tt)}</td>'
                f"<td>{ts}</td>"
                f'<td class="num">{r["services_count"]:,}</td>'
                f'<td class="num">{r["positions_count"]:,}</td>'
                f'<td class="num">{escape(players)}</td>'
                f'<td class="mono">{escape(last_seen)}</td>'
                f"<td>EG Link observed</td></tr>"
            )
        sec1 = (
            '<section class="sources-section" id="recorded-trainers">'
            "<h2>Recorded trainers (EG Link — primary observed tier)</h2>"
            f'<p class="sources-sample-lead">'
            f'{eg_t["trainers"]:,} trainers · {eg_t["services"]:,} services · '
            f'{eg_t["distinct_spells"]:,} distinct spells · '
            f'{eg_t["resolved_spells"]:,}/{eg_t["distinct_spells"]:,} resolve SpellName at {escape(str(client_build))} · '
            f'{eg_t["positions"]:,} positions on {eg_t["maps"]:,} maps</p>'
            f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
            '<div class="sources-tablewrap"><table class="sources-table">'
            "<thead><tr><th>Trainer</th><th>trainer_type</th><th>tradeskill</th>"
            "<th>Services</th><th>Positions</th><th>Players</th><th>Last seen</th><th>Tier</th></tr></thead>"
            f"<tbody>{eg_tbody}</tbody></table></div></section>"
        )

    # Section 2 & 3: cjber annotation tier
    if meta.get("annot_state") == "unavailable":
        sec2 = (
            '<section class="sources-section" id="class-trainers">'
            f"<h2>Class trainer lists (cjber — {CJBER_CONFIDENCE_LABEL})</h2>"
            '<p class="sources-empty">Class/profession trainer annotation unavailable — '
            "annot:cjber was not an oracle input.</p></section>"
        )
        sec3 = ""
    else:
        cls_blocks = ""
        for cg in ctx["class_groups"]:
            cname = cg["class_name"]
            npc_links = ", ".join(
                f'<a href="/trainers/{n["npc_id"]}">{escape(n["name"])}</a>'
                for n in cg["trainer_npcs"][:12]
            )
            extra_npcs = ""
            if len(cg["trainer_npcs"]) > 12:
                rest_links = ", ".join(
                    f'<a href="/trainers/{n["npc_id"]}">{escape(n["name"])}</a>'
                    for n in cg["trainer_npcs"][12:]
                )
                extra_npcs = f" <details><summary>All {len(cg['trainer_npcs'])} trainer NPCs</summary><p>{rest_links}</p></details>"
            spell_links = ", ".join(
                f'<a href="/spells/{s["spell_id"]}">{escape(s["name"] or ("spell #" + str(s["spell_id"])))}</a>'
                for s in cg["spells"]
            )
            cls_blocks += (
                f'<div id="class-{escape(cname)}" class="sources-class-group">'
                f'<h3><span class="mono">{escape(cname)}</span> <span class="pill">{CJBER_CONFIDENCE_LABEL}</span></h3>'
                f'<p style="max-width:60ch">Trainer NPCs ({len(cg["trainer_npcs"]):,}): {npc_links}</p>'
                f"{extra_npcs}"
                f'<details><summary>Class spell list ({cg["spell_count"]:,} spells)</summary><p>{spell_links}</p></details>'
                f"</div>"
            )
        sec2 = (
            '<section class="sources-section" id="class-trainers">'
            f"<h2>Class trainer lists (cjber: {CJBER_CONFIDENCE_LABEL})</h2>"
            '<p class="sources-lead" style="max-width:70ch">Class-level list: cjber records the class spell list and trainer NPC IDs, '
            "not which spells each individual NPC teaches. Fees/levels are CMaNGOS classic-db derived "
            "(low confidence), not client data.</p>"
            f'<p class="sources-attr">{escape(CJBER_ATTRIBUTION)}</p>'
            f"{cls_blocks}</section>"
        )

        unres_html = ""
        if fee_s.get("unresolved_spell_ids"):
            unres_items = ", ".join(
                f"unresolved spell id {sid}" for sid in fee_s["unresolved_spell_ids"]
            )
            unres_html = f'<p class="sources-builds">Unresolved fee spell IDs: <span class="mono">{escape(unres_items)}</span></p>'

        set_tbody = ""
        for sr in ctx["set_rows"]:
            nlinks = ", ".join(
                f'<a href="/trainers/{n["npc_id"]}">{escape(n["name"])}</a>'
                for n in sr["npcs"]
            )
            skills_str = ", ".join(str(x) for x in sr["required_skills"]) if sr["required_skills"] else "—"
            set_tbody += (
                f"<tr>"
                f'<td class="mono">Set #{sr["set_id"]}</td>'
                f'<td><span class="pill">{CJBER_CONFIDENCE_LABEL}</span></td>'
                f"<td>{nlinks}</td>"
                f'<td class="num">{sr["recipes_count"]:,}</td>'
                f'<td class="num">{sr["fee_rows_count"]:,}</td>'
                f'<td class="mono">{escape(skills_str)}</td>'
                f"</tr>"
            )
        sec3 = (
            '<section class="sources-section" id="profession-sets">'
            f"<h2>Profession trainer sets and fees (cjber — {CJBER_CONFIDENCE_LABEL})</h2>"
            f'<p class="sources-sample-lead">'
            f'{len(ctx["set_rows"]):,} sets · {groups["trainer_sets"]["npcs"]:,} distinct NPCs · '
            f'{fee_s.get("total_fees", 0):,} recipe fee rows '
            f'({fee_s.get("resolved_fees", 0):,}/{fee_s.get("total_fees", 0):,} resolve SpellName) · '
            f'{fee_s.get("ranks_count", 0):,} rank rows · '
            f'{fee_s.get("abilities_count", 0):,} ability rows · '
            f'{fee_s.get("levels_count", 0):,} level rows</p>'
            f"{unres_html}"
            '<div class="sources-tablewrap"><table class="sources-table">'
            "<thead><tr><th>Set</th><th>Confidence</th><th>NPCs</th><th>Recipes</th><th>Fee rows</th><th>Required skills</th></tr></thead>"
            f"<tbody>{set_tbody}</tbody></table></div></section>"
        )

    drawer = (
        "<details><summary>How this is counted</summary>"
        '<table class="provt">'
        f'<tr><th>union count</th><td>{groups["union"]:,} total trainer NPCs = '
        f'{groups["cjber_union"]:,} cjber union ({groups["class_trainers"]:,} class + '
        f'{groups["trainer_sets"]["npcs"]:,} sets − {groups["overlap"]:,} overlap) + '
        f'{groups["union"] - groups["cjber_union"]:,} EG-only ({groups["eg_cjber_overlap"]:,} EG trainers also appear in cjber).</td></tr>'
        "<tr><th>two-tier separation</th><td>EG Link observed services and cjber server-derived annotations are never merged into one row.</td></tr>"
        "<tr><th>completeness</th><td>Client export has no trainer-service table in this export's census. EG is a 15-NPC observed sample; cjber fees/levels are CMaNGOS classic-db server-derived (low confidence).</td></tr>"
        f"<tr><th>build gap</th><td>world:eglink {escape(str(eg_build))} · annot:cjber {escape(str(annot_build))} vs served client {escape(str(client_build))}.</td></tr>"
        f"<tr><th>EG attribution</th><td>{escape(EG_DRAWER_ATTRIBUTION)}</td></tr>"
        f"<tr><th>cjber attribution</th><td>{escape(CJBER_DRAWER_ATTRIBUTION)}</td></tr>"
        "</table></details>"
    )
    return f'<div class="wrap-detail">{crumb}<h1>Trainers</h1>{lead}{sec1}{sec2}{sec3}{drawer}</div>'


def render_trainer_detail_html(ctx: dict[str, Any], npc_id: int) -> str:
    """Render HTML body for ``GET /trainers/{npc_id}`` with strict two-tier separation."""
    api = ctx["api"]
    meta = ctx["meta"]
    fields = api["fields"]
    name = fields.get("name") or f"Trainer #{npc_id}"
    eg_build = meta.get("eg_build") or "—"
    annot_build = meta.get("annot_build") or "—"
    client_build = meta.get("client_build") or "—"
    counters = meta.get("counters") or {}

    crumb = (
        '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>'
        f'<a href="/trainers">Trainers</a><span class="sep" aria-hidden="true">›</span>NPC {npc_id}</div>'
    )

    layer_badges: list[str] = []
    if api["recorded"] is not None:
        layer_badges.append(f"EG Link observed (build {escape(str(eg_build))})")
    if api["class_trainer"] is not None:
        layer_badges.append(
            f"cjber class trainer: {escape(api['class_trainer']['class'])} "
            f"(build {escape(str(annot_build))}; {CJBER_CONFIDENCE_LABEL})"
        )
    if api["trainer_sets"]:
        sids = ", ".join(f"#{s['set_id']}" for s in api["trainer_sets"])
        layer_badges.append(
            f"cjber trainer set {escape(sids)} "
            f"(build {escape(str(annot_build))}; {CJBER_CONFIDENCE_LABEL})"
        )

    strip = (
        f'<p class="sources-lead"><a href="/npcs/{npc_id}">NPC #{npc_id} record</a> · '
        f'Layers: {" · ".join(layer_badges)}</p>'
        f'<p class="sources-builds">Served client <span class="mono">{escape(str(client_build))}</span> · '
        f'Layer builds: <span class="mono">eglink {escape(str(eg_build))}</span>, '
        f'<span class="mono">cjber {escape(str(annot_build))}</span>.</p>'
    )

    # Tier 1: EG recorded
    eg_html = ""
    rec = api["recorded"]
    if rec is not None:
        services = rec["services"]
        players = rec["sources_players"] if rec["sources_players"] is not None else 0
        tt_val = str(rec["trainer_type"]) if rec["trainer_type"] is not None else "—"
        ts_val = "yes" if rec["tradeskill"] else "no"
        if not services:
            svc_block = '<p class="sources-empty">No services recorded for this trainer in EG Link.</p>'
        else:
            shown = services[:CAP_ROWS]
            tbody = ""
            for s in shown:
                sp_id = s["spell_id"]
                sp_label = escape(s["name"]) if s["name"] else f"spell #{sp_id}"
                rank = escape(s["rank_text"]) if s["rank_text"] else "—"
                lvl = str(s["level"]) if s["level"] is not None else "—"
                if s["skill"] is not None:
                    sk = f"{s['skill']} ({s['skill_rank'] or 0})"
                else:
                    sk = "—"
                costs_html = vendors_surface.format_costs_html(s["costs_decoded"])
                rec_by = str(s["entry_sources"]) if s["entry_sources"] is not None else "—"
                tbody += (
                    f'<tr><td><a href="/spells/{sp_id}">{sp_label}</a></td>'
                    f"<td>{rank}</td>"
                    f'<td class="num">{escape(lvl)}</td>'
                    f'<td class="mono">{escape(sk)}</td>'
                    f"<td>{costs_html}</td>"
                    f'<td class="num">{escape(rec_by)}</td></tr>'
                )
            cap_foot = ""
            if len(services) > CAP_ROWS:
                cap_foot = (
                    f'<p class="sources-foot">Showing first {CAP_ROWS} of {len(services):,} — '
                    f'full list in JSON (<a href="/api/v1/trainers/{npc_id}">/api/v1/trainers/{npc_id}</a>).</p>'
                )
            svc_block = (
                '<div class="sources-tablewrap"><table class="sources-table">'
                "<thead><tr><th>Spell</th><th>Rank</th><th>Level</th>"
                "<th>Skill</th><th>Recorded costs</th><th>Recorded by</th></tr></thead>"
                f"<tbody>{tbody}</tbody></table></div>{cap_foot}"
            )

        pos_items = ""
        for p in rec["positions"]:
            um = p.get("ui_map")
            zid = p.get("zone_id")
            zname = p.get("zone_name")
            mx = p.get("map_x")
            my = p.get("map_y")
            coords = f"({mx:.4f}, {my:.4f})" if mx is not None and my is not None else "—"
            z_html = (
                f' (<a href="/zones/{zid}">{escape(zname or ("Zone #" + str(zid)))}</a>)'
                if zid is not None
                else ""
            )
            pos_items += f'<li><span class="mono">UiMap #{um}</span>{z_html} — <span class="mono">{coords}</span></li>'
        pos_html = f'<section><h3>Recorded positions</h3><ul>{pos_items}</ul></section>' if pos_items else ""

        eg_html = (
            '<section class="sources-section" id="eg-recorded">'
            "<h2>Recorded services (EG Link — primary observed tier)</h2>"
            f'<p class="sources-lead">Services observed by {players} player(s); sample, not a complete trainer spell list. '
            f'trainer_type: <span class="mono">{escape(tt_val)}</span> · tradeskill: {ts_val}.</p>'
            f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
            f"{svc_block}{pos_html}</section>"
        )

    # Tier 2a: cjber class trainer
    cls_html = ""
    ct = api["class_trainer"]
    if ct is not None:
        spell_links = ", ".join(
            f'<a href="/spells/{s["spell_id"]}">{escape(s["name"] or ("spell #" + str(s["spell_id"])))}</a>'
            for s in ct["spells"]
        )
        cls_html = (
            '<section class="sources-section" id="cjber-class">'
            f"<h2>Class trainer list (cjber — {CJBER_CONFIDENCE_LABEL})</h2>"
            f'<p class="sources-lead"><span class="pill">{CJBER_CONFIDENCE_LABEL}</span> '
            f'Class: <span class="mono">{escape(ct["class"])}</span> · '
            f'trainer_index: <span class="mono">{ct["trainer_index"]}</span> · '
            f'Class spell count: {ct["class_spell_count"]:,}.</p>'
            f'<p class="sources-builds">{escape(ct["caveat"])}</p>'
            f'<p class="sources-attr">{escape(CJBER_ATTRIBUTION)}</p>'
            f'<details><summary>Class spell list ({ct["class_spell_count"]:,} spells — class-level, not per-NPC)</summary>'
            f"<p>{spell_links}</p></details></section>"
        )

    # Tier 2b: cjber trainer sets
    sets_html = ""
    if api["trainer_sets"]:
        set_blocks = ""
        for sr in api["trainer_sets"]:
            co_links = ", ".join(
                f'<a href="/trainers/{n["npc_id"]}">{escape(n["name"])}</a>'
                for n in sr["npcs"]
            )
            rtbody = ""
            shown_recipes = sr["recipes"][:CAP_ROWS]
            for rc in shown_recipes:
                sp_id = rc["spell_id"]
                if rc["resolved"]:
                    sp_cell = f'<a href="/spells/{sp_id}">{escape(rc["name"])}</a>'
                else:
                    sp_cell = f'<span class="mono">unresolved spell id {sp_id}</span>'
                fee_str = (
                    vendors_surface.format_copper_amount(int(rc["fee_copper"]))
                    if rc.get("fee_copper") is not None
                    else "—"
                )
                req_sk = (
                    str(rc["required_base_skill"])
                    if rc.get("required_base_skill") is not None
                    else "—"
                )
                req_lvl = (
                    str(rc["required_level"])
                    if rc.get("required_level") is not None
                    else "—"
                )
                rtbody += (
                    f"<tr><td>{sp_cell}</td>"
                    f"<td>{escape(fee_str)}</td>"
                    f'<td class="mono">{escape(req_sk)}</td>'
                    f'<td class="num">{escape(req_lvl)}</td>'
                    f'<td><span class="pill">{CJBER_CONFIDENCE_LABEL}</span></td></tr>'
                )
            cap_note = ""
            if len(sr["recipes"]) > CAP_ROWS:
                cap_note = (
                    f'<p class="sources-foot">Showing first {CAP_ROWS} of {len(sr["recipes"]):,} — '
                    f'full list in JSON (<a href="/api/v1/trainers/{npc_id}">/api/v1/trainers/{npc_id}</a>).</p>'
                )
            set_blocks += (
                f'<h3>Set #{sr["set_id"]} <span class="pill">{CJBER_CONFIDENCE_LABEL}</span></h3>'
                f"<p>Co-set trainer NPCs: {co_links}</p>"
                '<div class="sources-tablewrap"><table class="sources-table">'
                "<thead><tr><th>Recipe spell</th><th>Fee</th><th>Required skill</th><th>Required level</th><th>Confidence</th></tr></thead>"
                f"<tbody>{rtbody}</tbody></table></div>{cap_note}"
            )
        sets_html = (
            '<section class="sources-section" id="cjber-sets">'
            f"<h2>Profession trainer set (cjber — {CJBER_CONFIDENCE_LABEL})</h2>"
            f'<p class="sources-attr">{escape(CJBER_ATTRIBUTION)}</p>'
            f"{set_blocks}</section>"
        )

    # Tier 2c: cjber trainer_ability
    ab_html = ""
    abilities = api["annotations"]["abilities"]
    if abilities:
        ab_items = "".join(
            f'<li>Requires spell <a href="/spells/{ab["required_spell_id"]}">'
            f'{escape(ab["name"] or ("spell #" + str(ab["required_spell_id"])))}</a> '
            f'<span class="pill">{CJBER_CONFIDENCE_LABEL}</span></li>'
            for ab in abilities
        )
        ab_html = (
            '<section class="sources-section" id="cjber-abilities">'
            f"<h2>Trainer ability requirements (cjber — {CJBER_CONFIDENCE_LABEL})</h2>"
            f"<ul>{ab_items}</ul></section>"
        )

    # Drawer
    drawer_rows = ""
    if rec is not None and ct is not None:
        drawer_rows += (
            f'<tr><th>granularity</th><td>EG observed {rec["services_count"]} spells; '
            f'cjber class list {ct["class_spell_count"]} spells (class-level, not per-NPC) — '
            f"different granularity, not a conflict.</td></tr>"
        )
    if rec is not None:
        raw_samples = [
            f"spell {s['spell_id']}: {json.dumps(s['costs_raw'], separators=(',', ':'))}"
            for s in rec["services"][:15]
            if s["costs_raw"]
        ]
        drawer_rows += (
            "<tr><th>standing decode (D5=B)</th>"
            "<td>Standing keys decoded via <code>client:GlobalStrings.FACTION_STANDING_LABEL1..8</code> "
            "(4=Neutral, 5=Friendly, 6=Honored, 7=Revered).</td></tr>"
            f"<tr><th>raw costs_json (sample)</th><td class=\"mono\">{escape('; '.join(raw_samples) or 'none')}</td></tr>"
        )
    k5_eq = counters.get("trainer_fee_key5_equal", 7)
    k4_nc = counters.get("trainer_fee_key4_noncomparable", 21)
    drawer_rows += (
        f"<tr><th>cost comparison</th><td>Key-5 equality: {k5_eq}/{k5_eq} match cjber trainer_fee where EG carries key 5. "
        f"{k4_nc} raw key-4 differences vs cjber trainer_fee are standing-tier differences, non-comparable (not conflicts).</td></tr>"
        f"<tr><th>build gap</th><td>world:eglink {escape(str(eg_build))} · annot:cjber {escape(str(annot_build))} vs served client {escape(str(client_build))}.</td></tr>"
        f"<tr><th>EG attribution</th><td>{escape(EG_DRAWER_ATTRIBUTION)}</td></tr>"
        f"<tr><th>cjber attribution</th><td>{escape(CJBER_DRAWER_ATTRIBUTION)}</td></tr>"
    )
    drawer = f'<details><summary>Where this came from</summary><table class="provt">{drawer_rows}</table></details>'

    return f'<div class="wrap-detail">{crumb}<h1>{escape(str(name))}</h1>{strip}{eg_html}{cls_html}{sets_html}{ab_html}{drawer}</div>'


def render_spell_taught_by_section(ctx: dict[str, Any], spell_id: int) -> str:
    """Render the ``#taught-by`` section on ``/spells/{id}``."""
    api = ctx["api"]
    meta = ctx["meta"]
    avail = api["availability"]
    eg_build = meta.get("eg_build") or "—"
    annot_build = meta.get("annot_build") or "—"
    client_build = meta.get("client_build") or "—"

    if avail == "unavailable":
        return (
            '<section class="sources-section" id="taught-by">'
            "<h2>Taught by</h2>"
            '<p class="sources-empty">Trainer layers unavailable — oracle synthesis does not include '
            "trainer services (rules v1.3 required).</p></section>"
        )

    rec_rows = api["recorded_rows"]
    cls_rows = api["class_rows"]
    set_rows = api["set_rows"]

    if not rec_rows and not cls_rows and not set_rows:
        return (
            '<section class="sources-section" id="taught-by">'
            "<h2>Taught by</h2>"
            f'<p class="sources-empty">No trainer recorded for this spell in either layer '
            f'({meta["eg_services"]:,} observed services; {meta["cjber_class_spells"]:,} class-list spells).</p>'
            f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
            f'<p class="sources-attr">{escape(CJBER_ATTRIBUTION)}</p>'
            "</section>"
        )

    # Block 1: Recorded trainers (EG Link)
    if rec_rows:
        rtbody = ""
        for r in rec_rows:
            nid = r["npc_id"]
            tname = escape(r["name"] or f"Trainer #{nid}")
            rank = escape(r["rank_text"]) if r.get("rank_text") else "—"
            lvl = str(r["level"]) if r.get("level") is not None else "—"
            costs_html = vendors_surface.format_costs_html(r["costs_decoded"])
            samp = f'{r["entry_sources"] or 0} player(s)'
            rtbody += (
                f'<tr><td><a href="/trainers/{nid}">{tname}</a></td>'
                f"<td>{rank}</td>"
                f'<td class="num">{escape(lvl)}</td>'
                f"<td>{costs_html}</td>"
                f"<td>{escape(samp)}</td></tr>"
            )
        eg_block = (
            "<h3>Recorded trainers (EG Link: primary observed tier)</h3>"
            f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
            '<div class="sources-tablewrap"><table class="sources-table">'
            "<thead><tr><th>Trainer</th><th>Rank</th><th>Level</th><th>Recorded costs</th><th>Sample</th></tr></thead>"
            f"<tbody>{rtbody}</tbody></table></div>"
        )
    else:
        eg_block = (
            "<h3>Recorded trainers (EG Link: primary observed tier)</h3>"
            f'<p class="sources-empty">No EG Link trainer service recorded for this spell '
            f'({meta["eg_distinct_spells"]:,} distinct spells observed across 15 trainers).</p>'
            f'<p class="sources-attr">{escape(EG_ATTRIBUTION)}</p>'
        )

    # Block 2: cjber class trainer list / profession sets
    cj_parts: list[str] = []
    if cls_rows:
        ctbody = ""
        for r in cls_rows:
            cname = r["class_name"]
            lvl = str(r["level"]) if r.get("level") is not None else "—"
            fee = (
                vendors_surface.format_copper_amount(int(r["fee_copper"]))
                if r.get("fee_copper") is not None
                else "—"
            )
            sk = str(r["skill_line"]) if r.get("skill_line") is not None else "—"
            ctbody += (
                f'<tr><td><a href="/trainers#class-{escape(cname)}">{escape(cname)}</a></td>'
                f'<td><span class="pill">{CJBER_CONFIDENCE_LABEL}</span></td>'
                f'<td class="num">{escape(lvl)}</td>'
                f"<td>{escape(fee)}</td>"
                f'<td class="mono">{escape(sk)}</td>'
                f"<td>{escape(r['caveat'])}</td></tr>"
            )
        cj_parts.append(
            '<div class="sources-tablewrap"><table class="sources-table">'
            "<thead><tr><th>Class</th><th>Confidence</th><th>Level</th><th>Fee</th><th>Skill line</th><th>Note</th></tr></thead>"
            f"<tbody>{ctbody}</tbody></table></div>"
        )
    if set_rows:
        stbody = ""
        for r in set_rows:
            sid = r["set_id"]
            nlinks = ", ".join(
                f'<a href="/trainers/{nid}">NPC #{nid}</a>' for nid in r["npc_ids"][:8]
            )
            fee = (
                vendors_surface.format_copper_amount(int(r["fee_copper"]))
                if r.get("fee_copper") is not None
                else "—"
            )
            sk = str(r["required_base_skill"]) if r.get("required_base_skill") is not None else "—"
            stbody += (
                f'<tr><td class="mono">Set #{sid}</td>'
                f'<td><span class="pill">{CJBER_CONFIDENCE_LABEL}</span></td>'
                f"<td>{escape(fee)}</td>"
                f'<td class="mono">{escape(sk)}</td>'
                f"<td>{nlinks}</td></tr>"
            )
        cj_parts.append(
            '<div class="sources-tablewrap"><table class="sources-table">'
            "<thead><tr><th>Profession set</th><th>Confidence</th><th>Fee</th><th>Required skill</th><th>Trainer NPCs</th></tr></thead>"
            f"<tbody>{stbody}</tbody></table></div>"
        )
    if not cj_parts:
        cj_inner = '<p class="sources-empty">No cjber class or profession trainer annotation for this spell.</p>'
    else:
        cj_inner = "".join(cj_parts)

    cj_block = (
        f"<h3>Class trainer list (cjber: {CJBER_CONFIDENCE_LABEL})</h3>"
        f'<p class="sources-attr">{escape(CJBER_ATTRIBUTION)}</p>'
        f"{cj_inner}"
    )

    builds_line = (
        f'<p class="sources-builds">Layer builds: <span class="mono">world:eglink {escape(str(eg_build))}</span> · '
        f'<span class="mono">annot:cjber {escape(str(annot_build))}</span> '
        f'(served client <span class="mono">{escape(str(client_build))}</span>).</p>'
    )
    return (
        '<section class="sources-section" id="taught-by">'
        f"<h2>Taught by</h2>{builds_line}{eg_block}{cj_block}</section>"
    )


def taught_by_drawer_rows(ctx: dict[str, Any]) -> str:
    """Return provenance drawer ``<tr>`` rows for spell ``#taught-by``."""
    meta = ctx["meta"]
    api = ctx["api"]
    eg_build = meta.get("eg_build") or "—"
    annot_build = meta.get("annot_build") or "—"
    client_build = meta.get("client_build") or "—"
    return (
        f'<tr><td>taught_by (EG)</td><td>{api["recorded_count"]} trainer(s)</td>'
        f"<td>world:eglink</td><td>{escape(api['layers']['world:eglink'])}</td>"
        f"<td>{escape(str(eg_build))} (served {escape(str(client_build))})</td><td>—</td></tr>"
        f'<tr><td>taught_by (cjber)</td><td>{api["class_count"]} class / {api["set_count"]} set</td>'
        f"<td>annot:cjber ({CJBER_CONFIDENCE_LABEL})</td><td>{escape(api['layers']['annot:cjber'])}</td>"
        f"<td>{escape(str(annot_build))} (served {escape(str(client_build))})</td><td>—</td></tr>"
    )


def handle_trainers_index(ctx: RequestContext) -> None:
    from . import server as _srv

    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    t_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cmeta = schema.meta(conn)
        cbuild = schema.normalize_client_build(cmeta.get("build_version") or cmeta.get("build"))
        t_ctx = query_trainers_index(
            t_oconn, page=1, page_size=200, client_conn=conn, client_build=cbuild
        )
    finally:
        if t_oconn is not None:
            t_oconn.close()
    drawer = _srv._banner_html(
        conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)
    )
    if t_ctx is None:
        unavail_body = (
            '<div class="wrap-detail">'
            '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>Trainers</div>'
            "<h1>Trainers</h1>"
            '<div class="missing-note"><b>Trainer layer unavailable</b> (trainer_layer_unavailable) — '
            "oracle synthesis does not include trainer tables (rules v1.3 required).</div></div>"
        )
        h._send_html(
            503,
            _srv._html_page(
                "Trainers unavailable",
                unavail_body,
                drawer_html=drawer,
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    t_body = render_trainers_index_html(t_ctx)
    h._send_html(
        200,
        _srv._html_page(
            "Trainers",
            t_body,
            drawer_html=drawer,
            icons_enabled=bool(h.icons_dir),
        ),
    )


def handle_trainer_page(ctx: RequestContext) -> None:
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
        h._send_html(400, _srv._html_page("Bad request", "<p>Invalid trainer NPC ID.</p>"))
        return
    t_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cmeta = schema.meta(conn)
        t_res = query_trainer_record(
            t_oconn,
            npc_id,
            client_conn=conn,
            client_build=cmeta.get("build_version") or cmeta.get("build"),
            client_meta=cmeta,
        )
    finally:
        if t_oconn is not None:
            t_oconn.close()
    drawer = _srv._banner_html(
        conn, getattr(h, "code_sha", None), release=getattr(h, "release_current", None)
    )
    if t_res["status"] == "unavailable":
        unavail_body = (
            '<div class="wrap-detail">'
            '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>'
            '<a href="/trainers">Trainers</a></div>'
            f"<h1>Trainer #{npc_id}</h1>"
            '<div class="missing-note"><b>Trainer layer unavailable</b> (trainer_layer_unavailable) — '
            "oracle synthesis does not include trainer tables (rules v1.3 required).</div></div>"
        )
        h._send_html(
            503,
            _srv._html_page(
                "Trainer unavailable",
                unavail_body,
                drawer_html=drawer,
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    if t_res["status"] == "not_found":
        npc_link = (
            f' <a href="/npcs/{npc_id}">View NPC #{npc_id} record</a>.'
            if t_res.get("npc_exists")
            else ""
        )
        nf_body = (
            '<div class="wrap-detail">'
            '<div class="crumb"><a href="/">Home</a><span class="sep" aria-hidden="true">›</span>'
            f'<a href="/trainers">Trainers</a><span class="sep" aria-hidden="true">›</span>NPC {npc_id}</div>'
            f"<h1>Trainer #{npc_id} not found</h1>"
            f"<p>No trainer record with NPC ID {npc_id}.{npc_link}</p></div>"
        )
        h._send_html(
            404,
            _srv._html_page(
                "Trainer not found",
                nf_body,
                drawer_html=drawer,
                icons_enabled=bool(h.icons_dir),
            ),
        )
        return
    t_body = render_trainer_detail_html(t_res, npc_id)
    t_title = t_res["api"]["fields"].get("name") or f"Trainer #{npc_id}"
    h._send_html(
        200,
        _srv._html_page(
            str(t_title),
            t_body,
            drawer_html=drawer,
            icons_enabled=bool(h.icons_dir),
        ),
    )


def handle_api_trainers(ctx: RequestContext) -> None:
    h = ctx.handler
    conn = ctx.conn
    assert conn is not None
    page_raw = (ctx.qs.get("page") or ["1"])[0]
    ps_raw = (ctx.qs.get("page_size") or [str(DEFAULT_PAGE_SIZE)])[0]
    try:
        t_page = int(page_raw)
        t_ps = int(ps_raw)
    except ValueError:
        h._send_json({"error": "invalid_param", "detail": "page and page_size must be integers"}, 400)
        return
    if t_page < 1 or t_ps < 1 or t_ps > MAX_PAGE_SIZE:
        h._send_json(
            {"error": "invalid_param", "detail": f"page >= 1 and 1 <= page_size <= {MAX_PAGE_SIZE}"},
            400,
        )
        return
    t_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cmeta = schema.meta(conn)
        cbuild = schema.normalize_client_build(cmeta.get("build_version") or cmeta.get("build"))
        t_ctx = query_trainers_index(
            t_oconn, page=t_page, page_size=t_ps, client_conn=conn, client_build=cbuild
        )
    finally:
        if t_oconn is not None:
            t_oconn.close()
    if t_ctx is None or t_ctx.get("both_unavailable"):
        h._send_json({"error": "trainer_layer_unavailable"}, 503)
        return
    h._send_json(t_ctx["api"])


def handle_api_trainer_record(ctx: RequestContext) -> None:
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
    t_oconn = h._open_oracle() if h.oracle_db else None
    try:
        cmeta = schema.meta(conn)
        t_res = query_trainer_record(
            t_oconn,
            npc_id,
            client_conn=conn,
            client_build=cmeta.get("build_version") or cmeta.get("build"),
            client_meta=cmeta,
        )
    finally:
        if t_oconn is not None:
            t_oconn.close()
    if t_res["status"] == "unavailable":
        h._send_json({"error": "trainer_layer_unavailable"}, 503)
        return
    if t_res["status"] == "not_found":
        h._send_json({"error": "trainer_not_found"}, 404)
        return
    h._send_json(t_res["api"])
