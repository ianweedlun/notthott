"""Quest guide + checklist v1 (FEATURES §6.4, PLAN §17 synthesis policy).

One synthesised value per field on the reading path; losing layer values
appear only under ``provenance.alternatives`` (the "Where this came from"
drawer), never as a multi-option menu.

Deterministic precedence (quest-guide-v1, following PLAN §17):

- objective *text*: EG Link ``objectives_text`` (exact build 71542) ->
  QuestieDB v2 ``objectives_text_lines`` / ``objective_text`` -> honest null
  ("no objective text" state on the page).
- objective *structure*: Polestar ``quest_objective`` (kind/target/count,
  n order) -> EG Link ``objectives_json`` -> text lines only. Polestar
  ``step`` rows contribute step order/action/target/count structure only;
  step ``text``/``place`` prose is never read into the guide in v1
  (owner ruling Q10: structure only, no verbatim quoting yet).
- rewards: Polestar ``quest_reward`` (item/choice/rep) -> QuestieDB v2
  ``quest_rewards`` + ``reputation_reward``; money from EG Link observed
  ``money`` (copper), falling back to Polestar ``money_copper``.
- prerequisites: Polestar ``quest_prereq`` mode (all/any); breadcrumb from
  QuestieDB v2 ``next_in_chain`` ancestry.
- giver/finisher: the existing quest record groups (QuestieDB-derived,
  npc/object/item kinds) when the caller supplies them, else Polestar
  ``quest_start``/``quest_end``, else QuestieDB v2 ``starts``/``ends``.
- zone: QuestieDB v2 ``zone`` -> EG Link ``zone_area_id`` -> Polestar
  ``zone_area``.

Pure stdlib; every connection is read-only and optional layers degrade to
an explicit layer-tagged absence, never a guessed value.
"""

from __future__ import annotations

import json
import re
import sqlite3
from html import escape
from typing import Any

RULES_VERSION = "quest-guide-v1"

_LAYER_SOURCES = {
    "world:questie": "world:questie",
    "world:polestar": "world:polestar",
    "world:eglink": "world:eglink",
}

# AreaTable IDs of instanced areas, used only when no client export is
# supplied to derive them (Map.AreaTableID with InstanceType 1/2).
_FALLBACK_DUNGEON_AREAS = {717, 721, 722, 723, 729, 736, 739, 750, 753, 756}


def _col(row, name):
    if row is None:
        return None
    try:
        return row[name] if name in row.keys() else None
    except Exception:
        return None


def _esc(value: Any) -> str:
    return escape(str(value), quote=False)


_QUEST_LINE_BREAK_RE = re.compile(r"\$[bB]|\r\n|\r|\n")


def _quest_text_html(value: Any) -> str:
    return _QUEST_LINE_BREAK_RE.sub("<br>", _esc(value))


def _has_table(conn: sqlite3.Connection | None, name: str) -> bool:
    if conn is None:
        return False
    try:
        return conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (name,)
        ).fetchone() is not None
    except sqlite3.Error:
        return False


def _json(value: Any) -> Any:
    if value is None or isinstance(value, (list, dict)):
        return value
    try:
        return json.loads(value)
    except (TypeError, ValueError):
        return None


def _norm_text(value: Any) -> str | None:
    if not isinstance(value, str):
        return None
    text = value.replace("$B", "\n").strip()
    return text or None


def _prov(layer: str, source: str, build: Any, alternatives: list | None = None,
          caveat: str | None = None) -> dict:
    prov = {
        "layer": layer,
        "source": source,
        "target_build": build,
        "alternatives": alternatives or [],
    }
    if caveat:
        prov["caveat"] = caveat
    return prov


# Mirrors schema.REWARDS_V2_CAVEAT (kept local: this module stays standalone).
_QUESTIE_REWARDS_CAVEAT = (
    "Reward items are typed links derived from QuestieDB "
    "(world:questie quest_rewards), not from the client export."
)


def _row_prov(row: sqlite3.Row | None, layer: str, source: str) -> dict:
    if row is None:
        return _prov(layer, source, None)
    keys = row.keys()
    build = row["target_build"] if "target_build" in keys else None
    return _prov(layer, source, build)


def _name(
    wconn: sqlite3.Connection | None,
    pconn: sqlite3.Connection | None,
    kind: str,
    ident: int,
) -> str | None:
    tables = {"npc": ("npcs", "npc"), "object": ("objects", "object"), "item": ("items", "item")}
    wt, pt = tables[kind]
    if wconn is not None and _has_table(wconn, wt):
        try:
            row = wconn.execute(f"SELECT name FROM {wt} WHERE id = ?", (ident,)).fetchone()
            if row is not None and row["name"]:
                return row["name"]
        except sqlite3.Error:
            pass
    if pconn is not None and _has_table(pconn, pt):
        try:
            row = pconn.execute(f"SELECT name FROM {pt} WHERE id = ?", (ident,)).fetchone()
            if row is not None and row["name"]:
                return row["name"]
        except sqlite3.Error:
            pass
    return None


def _title(
    wconn: sqlite3.Connection | None,
    pconn: sqlite3.Connection | None,
    econn: sqlite3.Connection | None,
    quest_id: int,
) -> str | None:
    if wconn is not None and _has_table(wconn, "quests"):
        try:
            row = wconn.execute("SELECT title FROM quests WHERE id = ?", (quest_id,)).fetchone()
            if row is not None and row["title"]:
                return row["title"]
        except sqlite3.Error:
            pass
    if pconn is not None and _has_table(pconn, "quest"):
        try:
            row = pconn.execute("SELECT title FROM quest WHERE id = ?", (quest_id,)).fetchone()
            if row is not None and row["title"]:
                return row["title"]
        except sqlite3.Error:
            pass
    if econn is not None and _has_table(econn, "quests"):
        try:
            row = econn.execute("SELECT title FROM quests WHERE quest_id = ?", (quest_id,)).fetchone()
            if row is not None and row["title"]:
                return row["title"]
        except sqlite3.Error:
            pass
    return None


def _eg_objectives(econn: sqlite3.Connection | None, quest_id: int) -> list[dict]:
    if econn is None or not _has_table(econn, "quests"):
        return []
    try:
        row = econn.execute(
            "SELECT objectives_json FROM quests WHERE quest_id = ?", (quest_id,)
        ).fetchone()
    except sqlite3.Error:
        return []
    raw = _json(row["objectives_json"]) if row is not None else None
    out = []
    for i, item in enumerate(raw or []):
        if not isinstance(item, dict):
            continue
        out.append({
            "n": i + 1,
            "kind": item.get("type"),
            "target_id": item.get("objectId"),
            "count": item.get("amount"),
        })
    return out


def _steps(pconn: sqlite3.Connection | None, quest_id: int) -> list[dict]:
    """Step *structure* only: action/target/count. text/place never read."""
    if pconn is None or not _has_table(pconn, "step"):
        return []
    try:
        rows = pconn.execute(
            "SELECT n, action, target_kind, target, count FROM step "
            "WHERE quest = ? ORDER BY n",
            (quest_id,),
        ).fetchall()
    except sqlite3.Error:
        return []
    return [
        {
            "n": r["n"], "action": r["action"], "target_kind": r["target_kind"],
            "target_id": r["target"], "count": r["count"],
            "layer": "world:polestar",
        }
        for r in rows
    ]


def _typed_label(kind: str | None, name: str | None, ident: Any, count: Any) -> str:
    target = name or (f"{kind} {ident}" if ident is not None else kind or "target")
    label = str(target)
    if count is not None:
        label += f" ×{count}"
    return label


def _ancestors(wconn: sqlite3.Connection | None, quest_id: int, cap: int = 20) -> list[int]:
    """Walk pre_quest_single backwards (the breadcrumb), newest first."""
    if wconn is None or not _has_table(wconn, "quest_relations"):
        return []
    out: list[int] = []
    current = quest_id
    seen = {quest_id}
    while len(out) < cap:
        try:
            row = wconn.execute(
                "SELECT related_quest_id FROM quest_relations WHERE quest_id = ? "
                "AND relation_type = 'pre_quest_single' ORDER BY related_quest_id LIMIT 1",
                (current,),
            ).fetchone()
        except sqlite3.Error:
            break
        if row is None or row["related_quest_id"] in seen:
            break
        out.append(int(row["related_quest_id"]))
        seen.add(int(row["related_quest_id"]))
        current = int(row["related_quest_id"])
    out.reverse()
    return out


def build_guide(
    wconn: sqlite3.Connection | None,
    quest_id: int,
    *,
    polestar: sqlite3.Connection | None = None,
    eglink: sqlite3.Connection | None = None,
    fields: dict | None = None,
) -> dict[str, Any]:
    """Synthesised guide for one quest from up to three world layers."""
    alternatives: dict[str, list] = {k: [] for k in
                                     ("objective_text", "objectives", "rewards",
                                      "prerequisites", "givers", "finishers", "zone")}
    v2row = None
    if wconn is not None and _has_table(wconn, "quests"):
        try:
            v2row = wconn.execute("SELECT * FROM quests WHERE id = ?", (quest_id,)).fetchone()
        except sqlite3.Error:
            v2row = None
    erow = proow = None
    if eglink is not None and _has_table(eglink, "quests"):
        try:
            erow = eglink.execute("SELECT * FROM quests WHERE quest_id = ?", (quest_id,)).fetchone()
        except sqlite3.Error:
            erow = None
    if polestar is not None and _has_table(polestar, "quest"):
        try:
            proow = polestar.execute("SELECT * FROM quest WHERE id = ?", (quest_id,)).fetchone()
        except sqlite3.Error:
            proow = None

    # --- objective text (one synthesised value) -------------------------
    eg_text = _norm_text(_col(erow, "objectives_text")) if erow is not None else None
    v2_lines = _json(_col(v2row, "objectives_text_lines")) if v2row is not None else None
    v2_lines = [t for t in v2_lines if _norm_text(t)] if isinstance(v2_lines, list) else []
    v2_text = _norm_text(_col(v2row, "objective_text")) if v2row is not None else None
    text_layer = text_source = text_build = None
    if eg_text:
        objective_text, text_layer = eg_text, "world:eglink"
        text_source = "world:eglink quests.objectives_text"
        text_build = _col(erow, "target_build") if erow is not None else None
        if v2_text and v2_text != eg_text:
            alternatives["objective_text"].append(
                {"layer": "world:questie", "source": "world:questie quests.objective_text",
                 "value": v2_text})
    elif v2_text:
        objective_text, text_layer = v2_text, "world:questie"
        text_source = "world:questie quests.objective_text"
        text_build = _col(v2row, "target_build") if v2row is not None else None
    else:
        objective_text = None

    # --- typed objective structure --------------------------------------
    typed: list[dict] = []
    typed_layer = None
    if polestar is not None and _has_table(polestar, "quest_objective"):
        try:
            rows = polestar.execute(
                "SELECT n, kind, target, count FROM quest_objective "
                "WHERE quest = ? ORDER BY n", (quest_id,)).fetchall()
        except sqlite3.Error:
            rows = []
        typed = [{"n": r["n"], "kind": r["kind"], "target_id": r["target"],
                  "count": r["count"]} for r in rows]
        if typed:
            typed_layer = "world:polestar"
    eg_typed = _eg_objectives(eglink, quest_id)
    if not typed and eg_typed:
        typed, typed_layer = eg_typed, "world:eglink"
    elif typed and eg_typed:
        alternatives["objectives"].append(
            {"layer": "world:eglink", "source": "world:eglink quests.objectives_json",
             "value": eg_typed})

    steps = _steps(polestar, quest_id)

    # Lines to zip onto typed objectives (only when counts line up is the
    # attachment unambiguous; otherwise text stays guide-level).
    lines: list[str] = []
    lines_layer = None
    if eg_text:
        lines, lines_layer = [eg_text], "world:eglink"
    elif v2_lines:
        lines, lines_layer = v2_lines, "world:questie"

    objectives: list[dict] = []
    if typed:
        for i, t in enumerate(typed):
            kind = t["kind"]
            name_kind = {"kill": "npc", "item": "item", "object": "object"}.get(kind)
            name = (_name(wconn, polestar, name_kind, t["target_id"])
                    if name_kind and t["target_id"] is not None else None)
            text = lines[i] if i < len(lines) else None
            objectives.append({
                "n": t["n"], "text": text,
                "text_layer": lines_layer if text else None,
                "kind": kind, "target_id": t["target_id"], "target_name": name,
                "count": t["count"], "layer": typed_layer,
                "label": _typed_label(kind, name, t["target_id"], t["count"]),
            })
    elif lines:
        for i, line in enumerate(lines):
            objectives.append({
                "n": i + 1, "text": line, "text_layer": lines_layer,
                "kind": None, "target_id": None, "target_name": None,
                "count": None, "layer": lines_layer, "label": line,
            })
    elif objective_text:
        objectives.append({
            "n": 1, "text": objective_text, "text_layer": text_layer,
            "kind": None, "target_id": None, "target_name": None,
            "count": None, "layer": text_layer, "label": objective_text,
        })

    # --- rewards ----------------------------------------------------------
    rewards: list[dict] = []
    rewards_layer = None
    if polestar is not None and _has_table(polestar, "quest_reward"):
        try:
            rows = polestar.execute(
                "SELECT kind, id, count FROM quest_reward WHERE quest = ? "
                "ORDER BY kind, id", (quest_id,)).fetchall()
        except sqlite3.Error:
            rows = []
        for r in rows:
            entry = {"kind": r["kind"], "id": r["id"], "count": r["count"],
                     "layer": "world:polestar"}
            if r["kind"] in ("item", "choice"):
                entry["name"] = _name(wconn, polestar, "item", r["id"])
            rewards.append(entry)
        if rewards:
            rewards_layer = "world:polestar"
    money = None
    money_layer = None
    if erow is not None and _col(erow, "money"):
        money, money_layer = int(_col(erow, "money")), "world:eglink"
    elif proow is not None and _col(proow, "money_copper"):
        money, money_layer = int(_col(proow, "money_copper")), "world:polestar"
    if money is not None:
        rewards.append({"kind": "money", "id": None, "count": money,
                        "layer": money_layer})
        rewards_layer = rewards_layer or money_layer
    if not rewards and wconn is not None and _has_table(wconn, "quest_rewards"):
        try:
            rows = wconn.execute(
                "SELECT item_id FROM quest_rewards WHERE quest_id = ? ORDER BY item_id",
                (quest_id,)).fetchall()
        except sqlite3.Error:
            rows = []
        for r in rows:
            # v2 quest_rewards has no quantity column: count stays None,
            # never an invented 1 (RED-07-3).
            rewards.append({"kind": "item", "id": r["item_id"], "count": None,
                            "name": _name(wconn, polestar, "item", r["item_id"]),
                            "layer": "world:questie"})
        rep = _json(_col(v2row, "reputation_reward")) if v2row is not None else None
        rep_names = {
            e.get("faction_id"): e.get("faction_name")
            for e in ((fields or {}).get("reputation_reward_named") or [])
            if isinstance(e, dict)
        }
        for faction, amount in rep or []:
            rewards.append({"kind": "rep", "id": faction, "count": amount,
                            "name": rep_names.get(faction),
                            "layer": "world:questie"})
        if rewards:
            rewards_layer = "world:questie"

    # --- prerequisites + breadcrumb ---------------------------------------
    prereqs: list[dict] = []
    prereq_mode = None
    if polestar is not None and _has_table(polestar, "quest_prereq"):
        try:
            rows = polestar.execute(
                "SELECT pre, mode, breadcrumb FROM quest_prereq WHERE quest = ? "
                "ORDER BY pre", (quest_id,)).fetchall()
        except sqlite3.Error:
            rows = []
        prereqs = [{"id": r["pre"], "title": _title(wconn, polestar, eglink, r["pre"]),
                    "mode": r["mode"], "breadcrumb": r["breadcrumb"]} for r in rows]
        modes = {r["mode"] for r in rows}
        # One synthesised mode: 'all' only when every row says all.
        prereq_mode = "all" if modes == {"all"} else ("any" if modes else None)
    breadcrumb = [{"id": q, "title": _title(wconn, polestar, eglink, q)}
                  for q in _ancestors(wconn, quest_id)]

    # --- giver / finisher ---------------------------------------------------
    def group_from_fields(key: str, layer: str) -> list[dict]:
        out = []
        for kind_plural, kind in (("npcs", "npc"), ("objects", "object"), ("items", "item")):
            for e in ((fields or {}).get(key) or {}).get(kind_plural, []):
                out.append({"kind": kind, "id": e.get("id"), "name": e.get("name"),
                            "layer": layer})
        return out

    def group_from_polestar(table: str) -> list[dict]:
        if polestar is None or not _has_table(polestar, table):
            return []
        try:
            rows = polestar.execute(
                f"SELECT kind, id FROM {table} WHERE quest = ? ORDER BY kind, id",
                (quest_id,)).fetchall()
        except sqlite3.Error:
            return []
        return [{"kind": r["kind"], "id": r["id"],
                 "name": _name(wconn, polestar, r["kind"], r["id"])
                 if r["kind"] in ("npc", "object", "item") else None,
                 "layer": "world:polestar"} for r in rows]

    givers = group_from_fields("givers", "world:questie (quest record)")
    finishers = group_from_fields("finishers", "world:questie (quest record)")
    if not givers:
        givers = group_from_polestar("quest_start")
    if not finishers:
        finishers = group_from_polestar("quest_end")

    # --- zone ----------------------------------------------------------------
    zone_id = zone_layer = None
    if v2row is not None and _col(v2row, "zone"):
        zone_id, zone_layer = int(_col(v2row, "zone")), "world:questie"
    elif erow is not None and _col(erow, "zone_area_id"):
        zone_id, zone_layer = int(_col(erow, "zone_area_id")), "world:eglink"
        alternatives["zone"].append({"layer": "world:polestar", "value": _col(proow, "zone_area") if proow else None})
    elif proow is not None and _col(proow, "zone_area"):
        zone_id, zone_layer = int(_col(proow, "zone_area")), "world:polestar"
    map_url = f"/zones/{zone_id}#quest-{quest_id}" if zone_id and zone_id > 0 else None
    # Zone display name resolved by the quest record (client AreaTable);
    # the guide never prints a bare "zone <id>" (RED-07-2).
    zone_name = (fields or {}).get("zone_name")

    # --- checklist -------------------------------------------------------------
    checklist = []
    for obj in objectives:
        label = obj["text"] or obj["label"]
        checklist.append({"key": f"quest:{quest_id}:objective:{obj['n']}", "label": label})
    finisher_label = ", ".join(
        (f"{e['name'] or e['kind'] + ' ' + str(e['id'])}" for e in finishers)) or None
    if finisher_label:
        checklist.append({"key": f"quest:{quest_id}:turn-in",
                          "label": f"Turn in to {finisher_label}"})

    provenance = {
        "objective_text": (
            _prov(text_layer or "none", text_source or "none", text_build, alternatives["objective_text"])
            if objective_text else
            _prov("none", "none: no layer records objective text for this quest", None)),
        "objectives": _prov(typed_layer or lines_layer or "none",
                            "guide structure (see module precedence)", None,
                            alternatives["objectives"]),
        "steps": _prov("world:polestar" if steps else "none",
                       "world:polestar step (action/target/count only; prose not used)", None),
        "rewards": _prov(
            rewards_layer or "none",
            "guide rewards (see module precedence)",
            _col(v2row, "target_build") if rewards_layer == "world:questie" else None,
            caveat=_QUESTIE_REWARDS_CAVEAT if rewards_layer == "world:questie" else None),
        "prerequisites": _prov("world:polestar" if prereqs else "none",
                               "world:polestar quest_prereq + world:questie chain", None),
        "givers": _prov(givers[0]["layer"] if givers else "none",
                        "quest record groups / world:polestar quest_start", None),
        "finishers": _prov(finishers[0]["layer"] if finishers else "none",
                           "quest record groups / world:polestar quest_end", None),
        "zone": _prov(zone_layer or "none", "guide zone (see module precedence)", None),
    }

    return {
        "rules_version": RULES_VERSION,
        "quest_id": quest_id,
        "objective_text": objective_text,
        "objective_text_state": "present" if objective_text else "no_objective_text",
        "objectives": objectives,
        "steps": steps,
        "rewards": rewards,
        "prerequisites": {"mode": prereq_mode, "quests": prereqs},
        "breadcrumb": breadcrumb,
        "givers": givers,
        "finishers": finishers,
        "zone_id": zone_id,
        "zone_name": zone_name,
        "zone_layer": zone_layer,
        "show_on_map_url": map_url,
        "checklist": checklist,
        "provenance": provenance,
    }


def dungeon_area_ids(client: sqlite3.Connection | None) -> set[int]:
    """Instance area IDs from the client Map table, else the fallback set."""
    if client is not None:
        try:
            rows = client.execute(
                "SELECT AreaTableID FROM Map WHERE InstanceType IN (1, 2) AND AreaTableID > 0"
            ).fetchall()
            ids = {int(r[0]) for r in rows}
            if ids:
                return ids
        except sqlite3.Error:
            pass
    return set(_FALLBACK_DUNGEON_AREAS)


def _chain_lengths(wconn: sqlite3.Connection) -> dict[int, int]:
    nxt: dict[int, int] = {}
    if _has_table(wconn, "quest_relations"):
        for r in wconn.execute(
            "SELECT quest_id, related_quest_id FROM quest_relations "
            "WHERE relation_type = 'next_in_chain'"):
            nxt[int(r[0])] = int(r[1])
    lengths: dict[int, int] = {}
    for start in nxt:
        seen, cur, n = set(), start, 0
        while cur in nxt and cur not in seen and n < 100:
            seen.add(cur); cur = nxt[cur]; n += 1
        lengths[start] = n
    return lengths


def select_sample_quests(
    wconn: sqlite3.Connection,
    polestar: sqlite3.Connection | None = None,
    eglink: sqlite3.Connection | None = None,
    client: sqlite3.Connection | None = None,
) -> dict[str, dict[str, Any]]:
    """One sample quest per §6.4 criterion, deterministic (lowest id wins,
    except chain which takes the longest next_in_chain run)."""
    picked: dict[str, dict[str, Any]] = {}
    used: set[int] = set()

    def take(criterion: str, quest_id: int | None, reason: str) -> None:
        if quest_id is not None and quest_id not in used:
            picked[criterion] = {"quest_id": quest_id, "reason": reason}
            used.add(quest_id)

    # Item rewards: Polestar typed reward preferred, else v2 quest_rewards.
    item_q = None
    if polestar is not None and _has_table(polestar, "quest_reward"):
        row = polestar.execute(
            "SELECT MIN(quest) FROM quest_reward WHERE kind IN ('item', 'choice')"
        ).fetchone()
        item_q = row[0] if row else None
    if item_q is None and _has_table(wconn, "quest_rewards"):
        row = wconn.execute("SELECT MIN(quest_id) FROM quest_rewards").fetchone()
        item_q = row[0] if row else None
    take("item_rewards", item_q, "typed item/choice reward recorded")

    # Chain >= 4 via next_in_chain: longest run wins (tie: lowest start).
    lengths = _chain_lengths(wconn)
    if lengths:
        best_len = max(lengths.values())
        if best_len >= 4:
            start = min(q for q, n in lengths.items() if n == best_len)
            # Pick the end of the longest run so the breadcrumb is deepest.
            nxt = {}
            for r in wconn.execute(
                "SELECT quest_id, related_quest_id FROM quest_relations "
                "WHERE relation_type = 'next_in_chain'"):
                nxt[int(r[0])] = int(r[1])
            cur, seen = start, set()
            while cur in nxt and cur not in seen:
                seen.add(cur); cur = nxt[cur]
            take("chain_ge4", cur, f"next_in_chain run of {best_len + 1} quests")

    # One of the 648 null-objective-text quests (v2 objective_text IS NULL),
    # preferring one with Polestar typed objectives.
    null_q = None
    if polestar is not None and _has_table(polestar, "quest_objective") and _has_table(wconn, "quests"):
        try:
            null_ids = {int(r[0]) for r in wconn.execute(
                "SELECT id FROM quests WHERE objective_text IS NULL")}
            typed_ids = [int(r[0]) for r in polestar.execute(
                "SELECT DISTINCT quest FROM quest_objective ORDER BY quest")]
            null_q = next((q for q in typed_ids if q in null_ids), None)
        except sqlite3.Error:
            null_q = None
    if null_q is None:
        row = wconn.execute(
            "SELECT MIN(id) FROM quests WHERE objective_text IS NULL").fetchone()
        null_q = row[0] if row else None
    take("null_objective_text", null_q,
         "QuestieDB v2 objective_text is null (one of the 648)")

    # Polestar typed objectives/steps.
    typed_q = None
    if polestar is not None and _has_table(polestar, "quest_objective") and _has_table(polestar, "step"):
        rows = polestar.execute(
            "SELECT DISTINCT quest FROM quest_objective WHERE quest IN "
            "(SELECT quest FROM step WHERE target_kind IS NOT NULL) ORDER BY quest").fetchall()
        typed_q = next((r[0] for r in rows if r[0] not in used), None)
    take("polestar_typed_steps", typed_q,
         "Polestar typed objectives and targeted steps recorded")

    # Dungeon quest: zone is an instanced area.
    areas = dungeon_area_ids(client)
    dungeon_q = None
    if areas and _has_table(wconn, "quests"):
        placeholders = ",".join("?" * len(areas))
        rows = wconn.execute(
            f"SELECT id FROM quests WHERE zone IN ({placeholders}) ORDER BY id",
            sorted(areas)).fetchall()
        dungeon_q = next((r[0] for r in rows if r[0] not in used), None)
    take("dungeon", dungeon_q, "zone is an instanced (dungeon) area")

    return picked


def zone_quests(wconn: sqlite3.Connection, zone_id: int) -> list[dict]:
    if not _has_table(wconn, "quests"):
        return []
    try:
        rows = wconn.execute(
            "SELECT id, title, level FROM quests WHERE zone = ? ORDER BY id",
            (zone_id,)).fetchall()
    except sqlite3.Error:
        return []
    return [{"id": r["id"], "title": r["title"], "level": r["level"]} for r in rows]


def render_guide_html(guide: dict[str, Any]) -> str:
    """Guide/checklist section. Checklist state is localStorage-only."""
    qid = guide["quest_id"]
    parts = ['<section id="guide"><h2>Guide &amp; checklist</h2>']

    if guide["show_on_map_url"]:
        zone_name = guide.get("zone_name")
        if zone_name:
            zone_phrase = f"zone page for {_esc(zone_name)} (ID {guide['zone_id']})"
        else:
            zone_phrase = f"zone page for zone {guide['zone_id']} (name not resolved)"
        parts.append(
            f'<p><a href="{_esc(guide["show_on_map_url"])}">Show on map</a> '
            f'<span class="muted">({zone_phrase}; '
            f'map art is not available yet — the zone page lists its quests)</span></p>')
    else:
        parts.append('<p class="muted">Show on map: not available — no zone recorded for this quest.</p>')

    parts.append("<h3>Objectives</h3>")
    if guide["objective_text_state"] == "no_objective_text":
        parts.append('<p class="muted">No objective text recorded in any layer for this quest.</p>')
    if guide["objectives"]:
        items = []
        for obj in guide["objectives"]:
            if obj["text"]:
                body = _quest_text_html(obj["text"])
            else:
                body = (f'<span class="muted">No objective text — </span>'
                        f'{_esc(obj["label"])}')
            items.append(f"<li>{body}</li>")
        parts.append(f'<ol class="guide-objectives">{"".join(items)}</ol>')
    elif guide["steps"]:
        parts.append('<p class="muted">No objective text recorded; step structure only:</p>')
        items = []
        for step in guide["steps"]:
            label = step["action"] or "step"
            if step["target_id"] is not None:
                label += f" → {step['target_kind'] or 'target'} {step['target_id']}"
            if step["count"] is not None:
                label += f" ×{step['count']}"
            items.append(f"<li>{_esc(label)}</li>")
        parts.append(f'<ol class="guide-steps">{"".join(items)}</ol>')
    else:
        parts.append('<p class="muted">No objectives recorded in any layer for this quest.</p>')

    if guide["prerequisites"]["quests"] or guide["breadcrumb"]:
        parts.append("<h3>Requires</h3>")
        mode = guide["prerequisites"]["mode"]
        if guide["prerequisites"]["quests"]:
            word = {"all": "all of", "any": "any one of"}.get(mode, "requires")
            links = ", ".join(
                f'<a href="/quests/{p["id"]}">{_esc(p["title"] or f"Quest {p["id"]}")}</a>'
                for p in guide["prerequisites"]["quests"])
            parts.append(f"<p>Requires {word}: {links}.</p>")
        if guide["breadcrumb"]:
            crumbs = " › ".join(
                f'<a href="/quests/{b["id"]}">{_esc(b["title"] or f"Quest {b["id"]}")}</a>'
                for b in guide["breadcrumb"])
            parts.append(f'<p class="breadcrumb">Chain: {crumbs} › this quest</p>')

    def people(label: str, entries: list[dict]) -> str:
        if not entries:
            return f"<p>{label}: none recorded in the layers behind this guide.</p>"
        bits = []
        for e in entries:
            ename = e["name"] or ("%s %s" % (e['kind'], e['id']))
            name = _esc(ename)
            route = {"npc": "npcs", "object": "objects", "item": "items"}.get(e["kind"])
            linked = f'<a href="/{route}/{e["id"]}">{name}</a>' if route and e["id"] else name
            bits.append(f"{linked} ({_esc(e['kind'])})")
        return f"<p>{label}: {', '.join(bits)}.</p>"

    parts.append(people("Given by", guide["givers"]))
    parts.append(people("Finished by", guide["finishers"]))

    parts.append("<h3>Rewards</h3>")
    if guide["rewards"]:
        # QuestieDB v2 item/rep rewards are the same typed rows the Details
        # section lists once; the guide points there instead of re-listing
        # them (RED-07-3). Other layers' rewards (Polestar typed counts,
        # money) are guide-only data and stay listed with their real counts.
        questie_typed = [r for r in guide["rewards"]
                         if r.get("layer") == "world:questie"
                         and r["kind"] in ("item", "rep")]
        others = [r for r in guide["rewards"]
                  if id(r) not in {id(x) for x in questie_typed}]
        if questie_typed:
            parts.append(
                '<p class="muted">Rewards are listed once, in the Details '
                'section above. ' + _esc(_QUESTIE_REWARDS_CAVEAT) + "</p>")
        items = []
        for r in others:
            if r["kind"] == "money":
                copper = int(r["count"])
                label = f"{copper // 10000}g {(copper // 100) % 100}s {copper % 100}c ({copper} copper)"
            elif r["kind"] == "rep":
                rname = r.get("name")
                if rname:
                    label = f"Reputation with {_esc(rname)} (faction ID {r['id']}): +{r['count']}"
                else:
                    label = f"Reputation with faction {r['id']} (name not resolved): +{r['count']}"
            elif r["kind"] == "choice":
                iname = r.get('name') or ("Item %s (name not resolved)" % r['id'])
                label = "Choice of: %s ×%s" % (_esc(iname), r['count'])
                items.append(f"<li>{label}</li>")
                continue
            else:
                iname = r.get('name') or ("Item %s (name not resolved)" % r['id'])
                if r.get("count") is None:
                    label = "%s" % (_esc(iname),)
                else:
                    label = "%s ×%s" % (_esc(iname), r['count'])
            items.append(f"<li>{label}</li>")
        if items:
            parts.append(f"<ul>{''.join(items)}</ul>")
    else:
        parts.append('<p class="muted">No typed rewards recorded in the layers behind this guide.</p>')

    if guide["checklist"]:
        parts.append("<h3>Checklist</h3>")
        boxes = []
        for entry in guide["checklist"]:
            boxes.append(
                f'<label class="guide-check"><input type="checkbox" '
                f'data-check-key="{_esc(entry["key"])}"> {_quest_text_html(entry["label"])}</label>')
        parts.append(
            '<div class="guide-checklist">' + "".join(boxes) + "</div>"
            '<p class="muted">Saved on this device only — no account, and nothing is sent '
            'to the server.</p>'
            '<p><button type="button" id="guide-clear">Clear checklist</button></p>'
            "<script>\n"
            "(function(){var K='notthott:quest-guide:" + str(qid) + "';"
            "var boxes=document.querySelectorAll('.guide-check input[data-check-key]');"
            "var saved={};try{saved=JSON.parse(localStorage.getItem(K)||'{}');}catch(e){saved={};}"
            "boxes.forEach(function(b){if(saved[b.getAttribute('data-check-key')])b.checked=true;"
            "b.addEventListener('change',function(){saved[b.getAttribute('data-check-key')]=b.checked;"
            "try{localStorage.setItem(K,JSON.stringify(saved));}catch(e){}});});"
            "var c=document.getElementById('guide-clear');if(c)c.addEventListener('click',function(){"
            "try{localStorage.removeItem(K);}catch(e){}boxes.forEach(function(b){b.checked=false;});});"
            "})();\n</script>")
    parts.append("</section>")
    return "".join(parts)


def render_zone_html(zone_id: int, quests: list[dict], *, zone_name: str | None = None,
                       map_html: str = "", state_html: str = "", dungeons_html: str = "",
                       level_range_html: str = "") -> str:
    """Zone page: optional SSR map section (zone_map) above the quest list.

    ``map_html``/``state_html`` are empty for the plain fallback page
    (client zone tables absent), which keeps the pre-map behaviour."""
    items = []
    for q in quests:
        level = f" · level {q['level']}" if q.get("level") is not None else ""
        items.append(
            f'<li id="quest-{q["id"]}"><a href="/quests/{q["id"]}">'
            f'{_esc(q["title"] or ("Quest %s" % q["id"]))}</a>{_esc(level)}</li>')
    listing = f"<ul>{''.join(items)}</ul>" if items else "<p>No quests recorded in this zone.</p>"
    heading = _esc(zone_name) if zone_name else f"Zone {zone_id}"
    subline = ""
    if zone_name:
        subline = (f'<p class="muted">Zone {zone_id} — name from the client '
                   "AreaTable (the world layer records only the ID).</p>")
    elif not map_html and not state_html:
        subline = ('<p class="muted">Map art is not available yet; this page lists the quests '
                   "recorded in this zone.</p>")
    return (
        f'<div class="wrap-detail"><div class="crumb"><a href="/">Home</a>'
        f'<span class="sep" aria-hidden="true">›</span>Zone {zone_id}</div>'
        f"<h1>{heading}</h1>" + subline + level_range_html + state_html + map_html + dungeons_html
        + "<h2>Quests in this zone</h2>" + listing + "</div>")
