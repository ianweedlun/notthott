"""Notthott Oracle v1: deterministic synthesis of the pinned world layers.

Implements ORACLE.md rules v1 exactly (see the module-level RULES table whose
comments cite the first-party gap evidence from CLIENT-COVERAGE.md, card
t_b95976f5, beside every world-layer assignment). Inputs are private SQLite
files outside the repo, opened read-only; the output is a private oracle
SQLite, also outside the repo (repo writes are refused).

Precedence (ORACLE.md): client export > Blizzard API > QuestieDB v2 >
Polestar > EG Link. The Blizzard API layer is an optional input
(``--api``): rules v1 reserves its tier-0 slot ahead of QuestieDB v2, but
the pilot API layer (achievements / item-sets / talents / playable-class)
serves no quests/npcs/objects/items field, so a supplied API layer is
pinned and counted in meta and simply contributes no field values in v1.
No API call is ever made from here.

Normalisation: trailing-whitespace trim only (``str.rstrip``); ``""`` is a
present empty value and is never collapsed into NULL (missing). One
documented encoding decode applies to EG Link *text* fields only: EG Link
stores line breaks as the literal token ``$B`` and CRLF endings (the same
decode the toolkit already applies to annotation text in
``quest_guide._norm_text``), so EG text is decoded to real newlines before
the trailing-trim comparison. That decode is what makes the EG-vs-Questie
objective-text comparison reproduce the measured 72 conflicts
(docs/evidence/DEEP-SPIKE-EG-LINK.md §3.1); without it the raw encodings differ on 257.
No fuzzy matching, no derived XP (EG ``xp`` and Polestar ``xp`` are omitted
from the output entirely), and no per-ID overrides.

Rule-hit definitions that reproduce the spike ledger sizes (ORACLE.md
"Conflicts ledger" + docs/evidence/DEEP-SPIKE-POLESTAR-FOREVER-DB.md §8 +
docs/evidence/DEEP-SPIKE-EG-LINK.md §3.1/§5) are documented per field below; the build
report returned by :func:`build_oracle` contains counts only.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import math
import re
import sqlite3
from collections import Counter, defaultdict
from pathlib import Path
from typing import Any, Iterable

ORACLE_RULES_VERSION = "1.4"
ZONE_LEVEL_NOT_DERIVABLE_TOKEN = "zone_level_not_derivable"

LAYER_CLIENT = "client"
LAYER_API = "blizzard_api"
LAYER_QUESTIE = "world:questie"
LAYER_POLESTAR = "world:polestar"
LAYER_EGLINK = "world:eglink"
LAYER_ANNOT = "annot:cjber"

CJBER_TRAINER_ATTRIBUTION = "cjber (GPL-3.0-or-later; CMaNGOS classic-db server-derived)"

# Tie-break order when a field has no field-specific rule (ORACLE.md §2).
TIER_ORDER = (LAYER_CLIENT, LAYER_API, LAYER_QUESTIE, LAYER_POLESTAR, LAYER_EGLINK)

MISSING = object()  # sentinel: no value in that layer (distinct from "" / [])


class OracleError(ValueError):
    """Raised for bad inputs or a refused output path."""


# ---------------------------------------------------------------------------
# Small helpers
# ---------------------------------------------------------------------------

def _ro(path: str | Path) -> sqlite3.Connection:
    p = Path(path)
    if not p.is_file():
        raise OracleError(f"input layer not found: {p}")
    conn = sqlite3.connect(f"file:{p}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn


def _sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def _repo_root() -> Path:
    return Path(__file__).resolve().parents[2]


def _refuse_repo_write(out_path: Path, inputs: Iterable[Path]) -> None:
    resolved = out_path.resolve()
    repo = _repo_root()
    if resolved == repo or repo in resolved.parents:
        raise OracleError(
            f"refusing to write the oracle sqlite into the repo ({resolved}); "
            "the private oracle DB lives outside the repo"
        )
    for parent in resolved.parents:
        if (parent / ".git").exists():
            raise OracleError(
                f"refusing to write the oracle sqlite into a git worktree ({resolved})"
            )
    for src in inputs:
        if src.resolve() == resolved:
            raise OracleError(f"refusing to overwrite an input layer: {resolved}")


def _norm_text(value: Any) -> Any:
    """Trailing-whitespace trim only; non-strings pass through unchanged."""
    return value.rstrip() if isinstance(value, str) else value


def _decode_eg_text(value: Any) -> Any:
    """Decode EG Link's $B/CRLF line-break encoding, then trailing-trim."""
    if not isinstance(value, str):
        return value
    return value.replace("$B", "\n").replace("\r\n", "\n").replace("\r", "\n").rstrip()


def _json_list(value: Any) -> list | None:
    if value is None:
        return None
    if isinstance(value, list):
        return value
    if isinstance(value, str):
        try:
            parsed = json.loads(value)
        except (TypeError, ValueError):
            return None
        return parsed if isinstance(parsed, list) else None
    return None


def _json_obj(value: Any) -> dict | None:
    if value is None:
        return None
    if isinstance(value, dict):
        return value
    if isinstance(value, str):
        try:
            parsed = json.loads(value)
        except (TypeError, ValueError):
            return None
        return parsed if isinstance(parsed, dict) else None
    return None


def _canon(obj: Any) -> str:
    return json.dumps(obj, ensure_ascii=False, sort_keys=True, separators=(",", ":"))


def _ledger_value(value: Any) -> str:
    if isinstance(value, str):
        return value
    return _canon(value)


_LEVEL_RE = re.compile(r"^(\d+)(?:-(\d+))?$")


def _parse_level_range(value: Any) -> tuple[int, int] | None:
    """Questie NPC level text ('12' or '12-14') -> (min, max)."""
    if value is None:
        return None
    m = _LEVEL_RE.match(str(value).strip())
    if not m:
        return None
    lo = int(m.group(1))
    return (lo, int(m.group(2)) if m.group(2) else lo)


# EG Link objective kind names -> Polestar quest_objective kind names.
# Vocabulary mapping only; target/count comparison needs no mapping.
_EG_KIND_MAP = {
    "monster": "kill",
    "talkTo": "talk",
    "gameObject": "object",
    "areaTrigger": "event",
    "areaTriggerEnter": "event",
    "criteriaTree": "event",
}


def _eg_objectives(rows_value: Any) -> list[dict[str, Any]] | None:
    """EG objectives_json -> canonical typed objectives (kind mapped)."""
    objs = _json_list(rows_value)
    if objs is None:
        return None
    out: list[dict[str, Any]] = []
    for i, o in enumerate(objs):
        if not isinstance(o, dict):
            continue
        kind = o.get("type")
        kind = _EG_KIND_MAP.get(kind, kind) if kind else "unidentified"
        out.append({
            "n": i + 1,
            "kind": kind,
            "target": o.get("objectId"),
            "count": o.get("amount"),
        })
    return out


class _Ledger:
    def __init__(self) -> None:
        self.rows: list[tuple] = []
        self.counts: Counter = Counter()  # (kind, field, other_layer) -> n

    def add(self, kind: str, ident: int, field: str,
            chosen_layer: str, chosen_value: Any, chosen_build: str | None,
            other_layer: str, other_value: Any, other_build: str | None) -> None:
        self.rows.append((
            kind, ident, field,
            chosen_layer, _ledger_value(chosen_value), chosen_build,
            other_layer, _ledger_value(other_value), other_build,
            ORACLE_RULES_VERSION,
        ))
        self.counts[(kind, field, other_layer)] += 1


class _Chooser:
    """Per-kind accumulator for chosen-by-source counts."""

    def __init__(self) -> None:
        self.counts: Counter = Counter()  # (table, field, layer) -> n

    def note(self, table: str, field: str, layer: str | None) -> None:
        self.counts[(table, field, layer or "missing") ] += 1


def _pick(candidates: list[tuple[str, Any]]) -> tuple[Any, str | None]:
    """First present (non-MISSING) candidate wins; order is the rule order."""
    for layer, value in candidates:
        if value is not MISSING:
            return value, layer
    return None, None


def _ledger_others(ledger: _Ledger, kind: str, ident: int, field: str,
                   chosen_layer: str | None, chosen_cmp: Any, chosen_build: Any,
                   others: Iterable[tuple[str, Any, Any]]) -> None:
    """One ledger row per non-chosen layer whose comparable value differs.

    ``others`` yields (layer, comparable_value_or_MISSING, build); the
    ledger stores the comparable value (canonical for sets).
    """
    if chosen_layer is None:
        return
    for layer, value, build in others:
        if layer == chosen_layer or value is MISSING:
            continue
        if value != chosen_cmp:
            ledger.add(kind, ident, field, chosen_layer, chosen_cmp, chosen_build,
                       layer, value, build)


# ---------------------------------------------------------------------------
# Layer loaders (read-only; only the columns the oracle consumes)
# ---------------------------------------------------------------------------

def _client_meta(conn: sqlite3.Connection) -> dict[str, str]:
    try:
        return {r["key"]: r["value"] for r in conn.execute("SELECT key, value FROM _meta")}
    except sqlite3.Error:
        return {}


def _meta_map(conn: sqlite3.Connection) -> dict[str, str]:
    try:
        return {r["key"]: r["value"] for r in conn.execute("SELECT key, value FROM import_meta")}
    except sqlite3.Error:
        return {}


def _load_layer(path: str | Path | None, required_tables: Iterable[str]) -> sqlite3.Connection | None:
    if path is None:
        return None
    conn = _ro(path)
    present = {r[0] for r in conn.execute(
        "SELECT name FROM sqlite_master WHERE type='table'")}
    missing = [t for t in required_tables if t not in present]
    if missing:
        conn.close()
        raise OracleError(f"{path}: missing required table(s): {', '.join(missing)}")
    return conn


def _pin(path: Path | None, build: str | None, retrieved_at: str | None,
         counts: dict[str, int]) -> dict[str, Any]:
    if path is None:
        return {"present": False}
    return {
        "present": True,
        "path": str(path),
        "sha256": _sha256(path),
        "size_bytes": path.stat().st_size,
        "build": build,
        "retrieved_at": retrieved_at,
        "tables": counts,
    }


# ---------------------------------------------------------------------------
# Output schema
# ---------------------------------------------------------------------------

_SCHEMA = """
CREATE TABLE quests (
    id INTEGER PRIMARY KEY,
    title TEXT, title_src TEXT,
    level INTEGER, level_src TEXT,
    zone INTEGER, zone_src TEXT,
    zone_name TEXT, zone_name_src TEXT,
    side INTEGER, side_src TEXT,
    min_level INTEGER, min_level_src TEXT,
    races TEXT, races_src TEXT,
    classes INTEGER, classes_src TEXT,
    type INTEGER, type_src TEXT,
    description TEXT, description_src TEXT,
    objective_text TEXT, objective_text_src TEXT,
    givers TEXT, givers_src TEXT,
    finishers TEXT, finishers_src TEXT,
    prereq TEXT, prereq_src TEXT,
    typed_objectives TEXT, typed_objectives_src TEXT,
    item_rewards TEXT, item_rewards_src TEXT,
    reputation_rewards TEXT, reputation_rewards_src TEXT,
    money INTEGER, money_src TEXT,
    present_in TEXT NOT NULL
);
CREATE TABLE npcs (
    id INTEGER PRIMARY KEY,
    name TEXT, name_src TEXT,
    level_min INTEGER, level_max INTEGER, level_src TEXT,
    zone INTEGER, zone_src TEXT,
    subname TEXT, subname_src TEXT,
    spawns TEXT, spawn_count INTEGER, spawn_src TEXT,
    rare_status TEXT, rare_src TEXT, rare_build TEXT,
    present_in TEXT NOT NULL
);
CREATE TABLE objects (
    id INTEGER PRIMARY KEY,
    name TEXT, name_src TEXT,
    type INTEGER, type_src TEXT,
    zone INTEGER, zone_src TEXT,
    quest_ids TEXT, quest_ids_src TEXT,
    spawns TEXT, spawn_count INTEGER, spawn_src TEXT,
    present_in TEXT NOT NULL
);
CREATE TABLE items (
    id INTEGER PRIMARY KEY,
    name TEXT, name_src TEXT,
    quality INTEGER, quality_src TEXT,
    item_level INTEGER, item_level_src TEXT,
    required_level INTEGER, required_level_src TEXT,
    inventory_type INTEGER, inventory_type_src TEXT,
    sell_price INTEGER, sell_price_src TEXT,
    buy_price INTEGER, buy_price_src TEXT,
    icon_id INTEGER, icon_src TEXT,
    present_in TEXT NOT NULL
);
CREATE TABLE oracle_conflicts (
    kind TEXT NOT NULL,
    entity_id INTEGER NOT NULL,
    field TEXT NOT NULL,
    chosen_layer TEXT NOT NULL,
    chosen_value TEXT,
    chosen_build TEXT,
    other_layer TEXT NOT NULL,
    other_value TEXT,
    other_build TEXT,
    rules_version TEXT NOT NULL
);
CREATE INDEX oracle_conflicts_by_entity ON oracle_conflicts(kind, entity_id);
CREATE TABLE oracle_item_sources (
    item_id INTEGER NOT NULL,
    source_kind TEXT NOT NULL,
    source_id INTEGER NOT NULL,
    chosen_chance REAL,
    chosen_src TEXT NOT NULL,
    eg_windows INTEGER,
    eg_drops INTEGER,
    eg_chance REAL,
    eg_players INTEGER,
    eg_source_keys_json TEXT,
    polestar_present INTEGER NOT NULL,
    eg_present INTEGER NOT NULL,
    rules_version TEXT NOT NULL,
    PRIMARY KEY (item_id, source_kind, source_id)
);
CREATE INDEX oracle_item_sources_by_item ON oracle_item_sources(item_id);
CREATE TABLE oracle_vendors (
    npc_id INTEGER PRIMARY KEY,
    name_oracle TEXT,
    vendor_present INTEGER NOT NULL,
    entries_count INTEGER NOT NULL,
    distinct_items INTEGER NOT NULL,
    visits INTEGER,
    sources_players INTEGER,
    last_seen TEXT,
    repairs INTEGER,
    positions_json TEXT,
    rules_version TEXT NOT NULL
);
CREATE TABLE oracle_vendor_stock (
    npc_id INTEGER NOT NULL,
    item_id INTEGER NOT NULL,
    stack INTEGER,
    costs_json TEXT,
    entry_sources INTEGER,
    client_buy_price INTEGER,
    price_key5_match INTEGER,
    rules_version TEXT NOT NULL,
    PRIMARY KEY (npc_id, item_id)
);
CREATE INDEX oracle_vendor_stock_by_item ON oracle_vendor_stock(item_id);
CREATE TABLE oracle_trainers (
    npc_id INTEGER PRIMARY KEY,
    name_oracle TEXT,
    eg_present INTEGER NOT NULL,
    trainer_type INTEGER,
    tradeskill INTEGER,
    services_count INTEGER,
    sources_players INTEGER,
    last_seen TEXT,
    positions_json TEXT,
    cjber_class TEXT,
    cjber_trainer_index INTEGER,
    cjber_sets_json TEXT,
    rules_version TEXT NOT NULL
);
CREATE TABLE oracle_trainer_services (
    npc_id INTEGER NOT NULL,
    spell_id INTEGER NOT NULL,
    rank_text TEXT,
    level INTEGER,
    skill INTEGER,
    skill_rank INTEGER,
    costs_json TEXT,
    entry_sources INTEGER,
    rules_version TEXT NOT NULL,
    PRIMARY KEY (npc_id, spell_id)
);
CREATE INDEX oracle_trainer_services_by_spell ON oracle_trainer_services(spell_id);
CREATE TABLE oracle_trainer_annotations (
    kind TEXT NOT NULL,
    key_a TEXT NOT NULL,
    key_b INTEGER NOT NULL DEFAULT 0,
    key_c INTEGER NOT NULL DEFAULT 0,
    payload_json TEXT NOT NULL,
    derivation TEXT NOT NULL,
    confidence TEXT NOT NULL,
    label TEXT NOT NULL,
    attribution TEXT NOT NULL,
    source_commit TEXT NOT NULL,
    source_build TEXT NOT NULL,
    retrieved_at TEXT NOT NULL,
    rules_version TEXT NOT NULL,
    PRIMARY KEY (kind, key_a, key_b, key_c)
);
CREATE INDEX oracle_trainer_annotations_by_kind_b ON oracle_trainer_annotations(kind, key_b);
CREATE TABLE oracle_zone_levels (
    area_id INTEGER PRIMARY KEY,
    ui_map_id INTEGER,
    min_level INTEGER NOT NULL,
    max_level INTEGER NOT NULL,
    method TEXT NOT NULL,
    derivation TEXT NOT NULL,
    label TEXT NOT NULL,
    attribution TEXT NOT NULL,
    tier TEXT NOT NULL,
    formula TEXT NOT NULL,
    sample_n INTEGER NOT NULL,
    inputs_json TEXT NOT NULL,
    source_commit TEXT,
    source_build TEXT,
    retrieved_at TEXT,
    rules_version TEXT NOT NULL
);
CREATE TABLE oracle_meta (key TEXT PRIMARY KEY, value TEXT);
"""


# ---------------------------------------------------------------------------
# Per-kind synthesis
# ---------------------------------------------------------------------------

def _starts_triple(value: Any) -> tuple[list[int], list[int], list[int]]:
    """Questie starts/ends positional triple -> (npc ids, object ids, item ids)."""
    parsed = _json_list(value)
    out: list[list[int]] = [[], [], []]
    if parsed is None:
        return ([], [], [])
    for idx in range(min(3, len(parsed))):
        cell = parsed[idx]
        if isinstance(cell, list):
            out[idx] = [int(v) for v in cell if isinstance(v, int)]
    return (out[0], out[1], out[2])


def _typed_links(raw: Any) -> list[dict[str, Any]]:
    """(npcs, objects, items) triple -> canonical typed link list."""
    npcs, objects, items = raw
    links = (
        [{"kind": "npc", "id": i} for i in npcs]
        + [{"kind": "object", "id": i} for i in objects]
        + [{"kind": "item", "id": i} for i in items]
    )
    return sorted(links, key=lambda d: (d["kind"], d["id"]))


def _zone_name(zone: int | None, area_names: dict[int, str],
               sort_names: dict[int, str]) -> tuple[str | None, str | None]:
    """Zone name is client-primary (AreaTable; negative zones -> QuestSort).

    The stored source names the actual client table it came from
    (YELLOW-10-4): ``client:AreaTable.AreaName_lang`` for positive
    zones, ``client:QuestSort.SortName_lang`` for negative ones.
    """
    if zone is None or zone == 0:
        return None, None
    if zone > 0:
        name = area_names.get(zone)
        source = "client:AreaTable.AreaName_lang"
    else:
        name = sort_names.get(abs(zone))
        source = "client:QuestSort.SortName_lang"
    return (name, source) if name is not None else (None, None)


def _build_quests(ctx: dict[str, Any], ledger: _Ledger, chooser: _Chooser) -> list[tuple]:
    q = ctx["questie_quests"]
    p = ctx["polestar_quests"]
    e = ctx["eglink_quests"]
    builds = ctx["builds"]
    area_names, sort_names = ctx["area_names"], ctx["sort_names"]
    ids = set(q) | set(p) | set(e)
    rows: list[tuple] = []
    for qid in sorted(ids):
        qr, pr, er = q.get(qid), p.get(qid), e.get(qid)
        present = [layer for layer, row in
                   ((LAYER_QUESTIE, qr), (LAYER_POLESTAR, pr), (LAYER_EGLINK, er))
                   if row is not None]
        vals: dict[str, Any] = {}
        srcs: dict[str, str | None] = {}

        def choose(field: str, cands: list[tuple[str, Any]]) -> None:
            value, layer = _pick(cands)
            vals[field] = value
            srcs[field] = layer
            chooser.note("quests", field, layer)

        # title: QuestieDB v2 -> Polestar -> EG (client gap: QuestV2 has no
        # title column; QuestV2CliTask is 0 rows — CLIENT-COVERAGE §2).
        choose("title", [
            (LAYER_QUESTIE, *_scal(qr, "title")),
            (LAYER_POLESTAR, *_scal(pr, "title")),
            (LAYER_EGLINK, *_scal(er, "title")),
        ])
        if vals["title"] is not None:
            vals["title"] = _norm_text(vals["title"])
        _ledger_others(
            ledger, "quest", qid, "title", srcs["title"], vals["title"], builds.get(srcs["title"]),
            [(layer, _norm_text(v) if v is not MISSING else MISSING, builds.get(layer))
             for layer, v in ((LAYER_QUESTIE, _scal(qr, "title")[0]),
                              (LAYER_POLESTAR, _scal(pr, "title")[0]),
                              (LAYER_EGLINK, _scal(er, "title")[0]))])

        # level: QuestieDB v2 -> Polestar -> EG (same client gap as title).
        choose("level", [
            (LAYER_QUESTIE, *_num(qr, "level")),
            (LAYER_POLESTAR, *_num(pr, "level")),
            (LAYER_EGLINK, *_num(er, "level")),
        ])
        _ledger_others(
            ledger, "quest", qid, "level", srcs["level"], vals["level"], builds.get(srcs["level"]),
            [(layer, v, builds.get(layer)) for layer, v in (
                (LAYER_QUESTIE, _num(qr, "level")[0]),
                (LAYER_POLESTAR, _num(pr, "level")[0]),
                (LAYER_EGLINK, _num(er, "level")[0]))])

        # zone: QuestieDB v2 raw zone (0 = missing) -> Polestar zone_area ->
        # EG zone_area_id. The zone *name* is client-primary (AreaTable /
        # QuestSort), resolved from the chosen zone id.
        def _zone(row: Any, key: str) -> Any:
            if row is None:
                return MISSING
            v = row.get(key)
            return MISSING if v is None or v == 0 else v
        choose("zone", [
            (LAYER_QUESTIE, _zone(qr, "zone")),
            (LAYER_POLESTAR, _zone(pr, "zone_area")),
            (LAYER_EGLINK, _zone(er, "zone_area_id")),
        ])
        # Zone ledger compares area ids only: a negative Questie zone is a
        # QuestSort bucket (different id space than Polestar zone_area / EG
        # zone_area_id), so negative-vs-positive is not a disagreement.
        _ledger_others(
            ledger, "quest", qid, "zone",
            srcs["zone"] if isinstance(vals["zone"], int) and vals["zone"] > 0 else None,
            vals["zone"], builds.get(srcs["zone"]),
            [(layer, v if (v is not MISSING and isinstance(v, int) and v > 0) else MISSING,
              builds.get(layer))
             for layer, v in ((LAYER_QUESTIE, _zone(qr, "zone")),
                              (LAYER_POLESTAR, _zone(pr, "zone_area")),
                              (LAYER_EGLINK, _zone(er, "zone_area_id")) )])
        zone_name, zone_name_src = _zone_name(vals["zone"], area_names, sort_names)
        vals["zone_name"], srcs["zone_name"] = zone_name, zone_name_src
        chooser.note("quests", "zone_name", zone_name_src)

        # side / races / classes / min_level / type: Polestar primary
        # (QuestieDB v2 does not carry these; client gap: QuestV2 has no
        # such columns and QuestInfo is unjoinable — CLIENT-COVERAGE §2).
        # Fill follows the general fill rule: min_level/type from EG where
        # Polestar lacks them; races from the EG hex raceMask where Polestar
        # lacks it. Side and classes exist only in Polestar.
        choose("side", [(LAYER_POLESTAR, *_num(pr, "side"))])
        choose("min_level", [
            (LAYER_POLESTAR, *_num(pr, "min_level")),
            (LAYER_EGLINK, *_num(er, "min_level")),
        ])
        races_eg = MISSING
        if er is not None and er.get("race_mask") is not None:
            try:
                races_eg = int(str(er["race_mask"]).strip(), 16)
            except ValueError:
                races_eg = MISSING
        choose("races", [
            (LAYER_POLESTAR, *_num(pr, "races")),
            (LAYER_EGLINK, races_eg),
        ])
        if vals["races"] is not None:
            # 64-bit race masks can exceed SQLite INTEGER; store decimal text.
            vals["races"] = str(vals["races"])
        choose("classes", [(LAYER_POLESTAR, *_num(pr, "classes"))])
        choose("type", [
            (LAYER_POLESTAR, *_num(pr, "type")),
            (LAYER_EGLINK, *_num(er, "quest_type")),
        ])

        # description: EG Link (server-observed, exact build) primary.
        # Fill is the QuestieDB v2 description column, which the v2 importer
        # stores from triggerText (world_questie importer mapping) — a
        # different text than EG's server description, so the two are NOT
        # ledger-compared (incomparable fields, like spawn representations).
        desc_eg = _decode_eg_text(er.get("description")) if er is not None else MISSING
        if er is not None and er.get("description") is None:
            desc_eg = MISSING
        choose("description", [
            (LAYER_EGLINK, desc_eg),
            (LAYER_QUESTIE, *_text(qr, "description")),
        ])
        if isinstance(vals["description"], str) and srcs["description"] == LAYER_QUESTIE:
            vals["description"] = _norm_text(vals["description"])

        # objective_text: EG Link where present -> QuestieDB v2 -> honest
        # NULL. "" (present-empty) is chosen, never filled over.
        obj_eg = _decode_eg_text(er.get("objectives_text")) if er is not None else MISSING
        if er is not None and er.get("objectives_text") is None:
            obj_eg = MISSING
        choose("objective_text", [
            (LAYER_EGLINK, obj_eg),
            (LAYER_QUESTIE, *_text(qr, "objective_text")),
        ])
        if isinstance(vals["objective_text"], str) and srcs["objective_text"] == LAYER_QUESTIE:
            vals["objective_text"] = _norm_text(vals["objective_text"])
        q_obj = _norm_text(qr.get("objective_text")) if qr is not None else MISSING
        if qr is not None and qr.get("objective_text") is None:
            q_obj = MISSING
        _ledger_others(
            ledger, "quest", qid, "objective_text", srcs["objective_text"],
            vals["objective_text"], builds.get(srcs["objective_text"]),
            [(LAYER_QUESTIE, q_obj, builds.get(LAYER_QUESTIE)),
             (LAYER_EGLINK, obj_eg, builds.get(LAYER_EGLINK))])

        # givers / finishers: QuestieDB v2 typed starts/ends primary ->
        # Polestar quest_start/quest_end -> (EG Link imports no starts/ends
        # columns, so no EG fill exists in v1). An all-empty typed set is
        # "lacks the value" for fill purposes. The ledger compares the
        # NPC-only sets (the spike's giver-24/finisher-13 definition):
        # both layers non-empty and differing.
        for field, qkey, ptable, ledger_field in (
            ("givers", "starts", "quest_start", "giver_npcs"),
            ("finishers", "ends", "quest_end", "finisher_npcs"),
        ):
            q_links = _typed_links(_starts_triple(qr.get(qkey))) if qr is not None else []
            if qr is None:
                q_has = MISSING
            else:
                q_has = q_links  # may be [] (present row, no links)
            p_links = ctx["polestar_links"].get((ptable, qid), [])
            choose(field, [
                (LAYER_QUESTIE, q_has if q_links else MISSING),
                (LAYER_POLESTAR, p_links if p_links else MISSING),
            ])
            # NPC-only ledger pair (both non-empty, differing).
            q_npcs = {d["id"] for d in q_links if d["kind"] == "npc"}
            p_npcs = {d["id"] for d in p_links if d["kind"] == "npc"}
            if srcs[field] == LAYER_QUESTIE and q_npcs and p_npcs and q_npcs != p_npcs:
                ledger.add("quest", qid, ledger_field, LAYER_QUESTIE, sorted(q_npcs),
                           builds.get(LAYER_QUESTIE), LAYER_POLESTAR, sorted(p_npcs),
                           builds.get(LAYER_POLESTAR))

        # prerequisites: Polestar quest_prereq only (EG quest_prerequisites
        # is ignored per ORACLE.md — derived order, unreliable; QuestieDB
        # relations carry no any/all/breadcrumb semantics).
        pre = ctx["polestar_prereq"].get(qid)
        choose("prereq", [(LAYER_POLESTAR, pre if pre else MISSING)])

        # typed objectives: Polestar quest_objective primary -> EG
        # objectives[] where Polestar has none. Ledger conflict = the
        # (target, count) sets differ (the spike's 492 definition);
        # kind-name-only differences are counted in meta, not ledgered.
        p_objs = ctx["polestar_objectives"].get(qid)
        e_objs = _eg_objectives(er.get("objectives_json")) if er is not None else None
        choose("typed_objectives", [
            (LAYER_POLESTAR, p_objs if p_objs else MISSING),
            (LAYER_EGLINK, e_objs if e_objs else MISSING),
        ])
        if p_objs and e_objs:
            p_tc = sorted({(o["target"], o["count"]) for o in p_objs}, key=_tc_key)
            e_tc = sorted({(o["target"], o["count"]) for o in e_objs}, key=_tc_key)
            if p_tc != e_tc:
                ledger.add("quest", qid, "typed_objectives", LAYER_POLESTAR,
                           [list(t) for t in p_tc], builds.get(LAYER_POLESTAR),
                           LAYER_EGLINK, [list(t) for t in e_tc], builds.get(LAYER_EGLINK))
            elif _triples(p_objs) != _triples(e_objs):
                ctx["meta_counters"]["typed_objectives_kind_only_diff"] += 1

        # item/choice rewards: Polestar quest_reward primary -> QuestieDB v2
        # quest_rewards pairs where Polestar has no item/choice row. Questie
        # carries no count, so filled rows store count=None (never invented).
        p_rew = ctx["polestar_rewards"].get(qid)
        q_rew = ctx["questie_rewards"].get(qid)
        choose("item_rewards", [
            (LAYER_POLESTAR, p_rew if p_rew else MISSING),
            (LAYER_QUESTIE, q_rew if q_rew else MISSING),
        ])
        # Ledger scope = quests present in both quest tables (the spike's
        # shared-quest definition, §8.2: identical pair sets, 0 conflicts).
        if p_rew and q_rew and qr is not None and pr is not None:
            p_ids = sorted({d["id"] for d in p_rew})
            q_ids = sorted({d["id"] for d in q_rew})
            if p_ids != q_ids:
                ledger.add("quest", qid, "item_rewards", LAYER_POLESTAR, p_ids,
                           builds.get(LAYER_POLESTAR), LAYER_QUESTIE, q_ids,
                           builds.get(LAYER_QUESTIE))

        # reputation rewards: QuestieDB v2 multi-faction list primary (no
        # fill). Ledger vs Polestar per-row rep where both are present and
        # the faction->amount maps differ (the spike's 1,850 definition).
        # EG carries faction+tier only (no amount): incomparable, skipped.
        q_rep = None
        if qr is not None:
            parsed = _json_list(qr.get("reputation_reward"))
            if parsed:
                # Amounts may be floats (e.g. 6.25) in the v2 list; keep as-is.
                q_rep = [{"faction": a, "amount": b} for a, b in parsed
                         if isinstance(a, int) and not isinstance(a, bool)
                         and isinstance(b, (int, float)) and not isinstance(b, bool)]
        choose("reputation_rewards", [
            (LAYER_QUESTIE, q_rep if q_rep else MISSING),
        ])
        p_rep = ctx["polestar_rep"].get(qid)
        if q_rep and p_rep:
            q_map = {d["faction"]: d["amount"] for d in q_rep}
            if q_map != p_rep:
                ledger.add("quest", qid, "reputation_rewards", LAYER_QUESTIE,
                           sorted(q_map.items()), builds.get(LAYER_QUESTIE),
                           LAYER_POLESTAR, sorted(p_rep.items()), builds.get(LAYER_POLESTAR))

        # money: EG Link observed money primary -> Polestar money_copper
        # fill. (XP is omitted entirely: EG xp is derived, Polestar partly
        # rounded — ORACLE.md "XP | omitted".)
        eg_money = MISSING
        if er is not None:
            rewards = _json_obj(er.get("rewards_json")) or {}
            if rewards.get("money") is not None:
                eg_money = rewards["money"]
        choose("money", [
            (LAYER_EGLINK, eg_money),
            (LAYER_POLESTAR, *_num(pr, "money_copper")),
        ])
        _ledger_others(
            ledger, "quest", qid, "money", srcs["money"], vals["money"], builds.get(srcs["money"]),
            [(LAYER_EGLINK, eg_money, builds.get(LAYER_EGLINK)),
             (LAYER_POLESTAR, _num(pr, "money_copper")[0], builds.get(LAYER_POLESTAR))])

        def j(field: str) -> str | None:
            v = vals[field]
            return None if v is None else _canon(v)

        rows.append((
            qid,
            vals["title"], srcs["title"],
            vals["level"], srcs["level"],
            vals["zone"], srcs["zone"],
            vals["zone_name"], srcs["zone_name"],
            vals["side"], srcs["side"],
            vals["min_level"], srcs["min_level"],
            vals["races"], srcs["races"],
            vals["classes"], srcs["classes"],
            vals["type"], srcs["type"],
            vals["description"], srcs["description"],
            vals["objective_text"], srcs["objective_text"],
            j("givers"), srcs["givers"],
            j("finishers"), srcs["finishers"],
            j("prereq"), srcs["prereq"],
            j("typed_objectives"), srcs["typed_objectives"],
            j("item_rewards"), srcs["item_rewards"],
            j("reputation_rewards"), srcs["reputation_rewards"],
            vals["money"], srcs["money"],
            _canon(present),
        ))
    return rows


def _scal(row: Any, key: str) -> tuple[Any]:
    """Scalar text candidate: (value_or_MISSING,)."""
    if row is None:
        return (MISSING,)
    v = row.get(key)
    return (MISSING if v is None else v,)


def _text(row: Any, key: str) -> tuple[Any]:
    return _scal(row, key)


def _num(row: Any, key: str) -> tuple[Any]:
    return _scal(row, key)


def _tc_key(t: tuple) -> tuple:
    return tuple(-1 if v is None else v for v in t)


def _triples(objs: list[dict[str, Any]]) -> set[tuple]:
    return {(o["kind"], o["target"], o["count"]) for o in objs}


def _spawn_payload(q_spawns: Any, p_spawns: list | None,
                   q_layer: str, p_layer: str) -> tuple[str | None, int, str | None]:
    """Questie spawns (zone-% points) primary; Polestar only where zero.

    Representations differ (Questie {map: [[x,y],...]} zone-percent vs
    Polestar yard{x,y,z} rows), so spawn sets are not ledger-compared;
    the chosen payload records its source layer.
    """
    q_points: list[dict[str, Any]] = []
    parsed = _json_obj(q_spawns)
    if parsed:
        for map_id, pts in parsed.items():
            if isinstance(pts, list):
                for pt in pts:
                    if isinstance(pt, list) and len(pt) >= 2:
                        q_points.append({"map": int(map_id), "x": pt[0], "y": pt[1], "z": None})
    q_points.sort(key=lambda d: (d["map"], d["x"], d["y"]))
    if q_points:
        return _canon(q_points), len(q_points), q_layer
    if p_spawns:
        return _canon(p_spawns), len(p_spawns), p_layer
    return None, 0, None


def _build_npcs(ctx: dict[str, Any], ledger: _Ledger, chooser: _Chooser) -> list[tuple]:
    q, p = ctx["questie_npcs"], ctx["polestar_npcs"]
    e_cd, e_npc = ctx["eglink_creatures"], ctx["eglink_npcs"]
    c_name, c_level = ctx["client_creature_names"], ctx["client_creature_levels"]
    builds = ctx["builds"]
    ids = set(q) | set(p) | set(e_cd) | set(e_npc) | set(c_name)
    rows: list[tuple] = []
    for nid in sorted(ids):
        qr, pr = q.get(nid), p.get(nid)
        er = e_cd.get(nid)
        en = e_npc.get(nid)
        present = [layer for layer, row in (
            (LAYER_QUESTIE, qr), (LAYER_POLESTAR, pr), (LAYER_EGLINK, er or en),
            (LAYER_CLIENT, c_name.get(nid))) if row is not None]

        def scal_of(row: Any, key: str) -> Any:
            if row is None or row.get(key) is None:
                return MISSING
            return row[key]

        # name: QuestieDB v2 -> Polestar -> EG creature_details -> EG npcs
        # -> client Creature fill (client gap measured: 86/10,119 scoped
        # names — CLIENT-COVERAGE §2; audit keeps world primary).
        name, name_src = _pick([
            (LAYER_QUESTIE, scal_of(qr, "name")),
            (LAYER_POLESTAR, scal_of(pr, "name")),
            (LAYER_EGLINK, scal_of(er, "name") if er is not None else scal_of(en, "name")),
            (LAYER_CLIENT, c_name.get(nid, MISSING)),
        ])
        if isinstance(name, str):
            name = _norm_text(name)
        chooser.note("npcs", "name", name_src)
        _ledger_others(
            ledger, "npc", nid, "name", name_src, name, builds.get(name_src),
            [(LAYER_QUESTIE, _norm_text(v) if v is not MISSING else MISSING, builds.get(LAYER_QUESTIE))
             for v in [scal_of(qr, "name")]]
            + [(LAYER_POLESTAR, _norm_text(v) if v is not MISSING else MISSING, builds.get(LAYER_POLESTAR))
               for v in [scal_of(pr, "name")]]
            + [(LAYER_EGLINK, _norm_text(v) if v is not MISSING else MISSING, builds.get(LAYER_EGLINK))
               for v in [scal_of(er, "name") if er is not None else MISSING]]
            + [(LAYER_CLIENT, _norm_text(v) if v is not MISSING else MISSING, builds.get(LAYER_CLIENT))
               for v in [c_name.get(nid, MISSING)]])

        # level range: QuestieDB v2 level text -> Polestar min/max ->
        # client CreatureDifficulty fill -> EG npcs levels list fill.
        q_range = _parse_level_range(qr.get("level")) if qr is not None else None
        p_range = None
        if pr is not None and pr.get("level_min") is not None and pr.get("level_max") is not None:
            p_range = (pr["level_min"], pr["level_max"])
        c_range = c_level.get(nid)
        e_range = None
        if en is not None:
            levels = _json_list(en.get("levels_json"))
            ints = [v for v in (levels or []) if isinstance(v, int)]
            if ints:
                e_range = (min(ints), max(ints))
        level, level_src = _pick([
            (LAYER_QUESTIE, q_range if q_range is not None else MISSING),
            (LAYER_POLESTAR, p_range if p_range is not None else MISSING),
            (LAYER_CLIENT, c_range if c_range is not None else MISSING),
            (LAYER_EGLINK, e_range if e_range is not None else MISSING),
        ])
        chooser.note("npcs", "level", level_src)
        if level_src == LAYER_QUESTIE and q_range is not None and p_range is not None \
                and q_range != p_range:
            ledger.add("npc", nid, "level", LAYER_QUESTIE, list(q_range),
                       builds.get(LAYER_QUESTIE), LAYER_POLESTAR, list(p_range),
                       builds.get(LAYER_POLESTAR))

        zone, zone_src = (qr.get("zone"), LAYER_QUESTIE) if qr is not None and qr.get("zone") is not None \
            else (None, None)
        chooser.note("npcs", "zone", zone_src)
        subname, subname_src = _pick([(LAYER_POLESTAR, scal_of(pr, "subname"))])
        if isinstance(subname, str):
            subname = _norm_text(subname)
        chooser.note("npcs", "subname", subname_src)

        spawns, spawn_count, spawn_src = _spawn_payload(
            qr.get("spawns") if qr is not None else None,
            ctx["polestar_spawns"].get(("npc", nid)),
            LAYER_QUESTIE, LAYER_POLESTAR)
        chooser.note("npcs", "spawns", spawn_src)
        # Spike-scope fill counter: Questie row present but zero spawns.
        if spawn_src == LAYER_POLESTAR and qr is not None:
            ctx["meta_counters"]["spawn_fill_polestar_npcs"] += 1

        # Rare annotation (Slice 1, RARE-LAYER-BRIEF §4): a community
        # annotation layer, never a client field and never an override.
        # Without the annotation input the honest state is 'unknown'
        # with no source/build (§8.7); with it, every NPC is 'listed'
        # (in the curated set) or 'not_listed' (absence from the curated
        # list is not a "not rare" verdict, §8.9), labelled with the
        # annotation source/build on every row.
        if ctx.get("rare_present"):
            rare_status = "listed" if nid in ctx["rare_ids"] else "not_listed"
            rare_src, rare_build = ctx["rare_src"], ctx["rare_build"]
            chooser.note("npcs", "rare_status", rare_src)
        else:
            rare_status, rare_src, rare_build = "unknown", None, None

        rows.append((
            nid, name, name_src,
            level[0] if level else None, level[1] if level else None, level_src,
            zone, zone_src, subname, subname_src,
            spawns, spawn_count, spawn_src,
            rare_status, rare_src, rare_build, _canon(present),
        ))
    return rows


def _build_objects(ctx: dict[str, Any], ledger: _Ledger, chooser: _Chooser) -> list[tuple]:
    q, p = ctx["questie_objects"], ctx["polestar_objects"]
    e, c_name = ctx["eglink_objects"], ctx["client_object_names"]
    builds = ctx["builds"]
    ids = set(q) | set(p) | set(e) | set(c_name)
    rows: list[tuple] = []
    for oid in sorted(ids):
        qr, pr, er = q.get(oid), p.get(oid), e.get(oid)
        present = [layer for layer, row in (
            (LAYER_QUESTIE, qr), (LAYER_POLESTAR, pr), (LAYER_EGLINK, er),
            (LAYER_CLIENT, c_name.get(oid))) if row is not None]

        def scal_of(row: Any, key: str) -> Any:
            if row is None or row.get(key) is None:
                return MISSING
            return row[key]

        # name: QuestieDB v2 -> Polestar -> EG object_details -> client
        # GameObjects fill (client gap: 642/6,645 — CLIENT-COVERAGE §2).
        name, name_src = _pick([
            (LAYER_QUESTIE, scal_of(qr, "name")),
            (LAYER_POLESTAR, scal_of(pr, "name")),
            (LAYER_EGLINK, scal_of(er, "name")),
            (LAYER_CLIENT, c_name.get(oid, MISSING)),
        ])
        if isinstance(name, str):
            name = _norm_text(name)
        chooser.note("objects", "name", name_src)
        for layer, row in ((LAYER_QUESTIE, qr), (LAYER_POLESTAR, pr), (LAYER_EGLINK, er)):
            v = scal_of(row, "name")
            if name_src and layer != name_src and v is not MISSING \
                    and _norm_text(v) != name:
                ledger.add("object", oid, "name", name_src, name, builds.get(name_src),
                           layer, _norm_text(v), builds.get(layer))

        otype, type_src = _pick([
            (LAYER_POLESTAR, scal_of(pr, "type")),
            (LAYER_EGLINK, scal_of(er, "type")),
        ])
        chooser.note("objects", "type", type_src)

        zone, zone_src = (qr.get("zone"), LAYER_QUESTIE) if qr is not None and qr.get("zone") is not None \
            else (None, None)
        chooser.note("objects", "zone", zone_src)

        # quest links: QuestieDB v2 objects.quest_ids primary -> Polestar
        # start/end object links fill where Questie has none. Ledger = the
        # spike's 23 (link sets differ, empty-vs-nonempty included).
        q_links = sorted({v for v in (_json_list(qr.get("quest_ids")) or []) if isinstance(v, int)}) \
            if qr is not None else []
        p_links = sorted(ctx["polestar_object_links"].get(oid, []))
        if q_links:
            quest_ids, quest_ids_src = q_links, LAYER_QUESTIE
        elif p_links:
            quest_ids, quest_ids_src = p_links, LAYER_POLESTAR
        elif qr is not None:
            quest_ids, quest_ids_src = [], LAYER_QUESTIE
        else:
            quest_ids, quest_ids_src = None, None
        chooser.note("objects", "quest_ids", quest_ids_src)
        if ctx.get("polestar_present") and quest_ids_src == LAYER_QUESTIE and q_links != p_links and (q_links or p_links):
            ledger.add("object", oid, "quest_links", LAYER_QUESTIE, q_links,
                       builds.get(LAYER_QUESTIE), LAYER_POLESTAR, p_links,
                       builds.get(LAYER_POLESTAR))

        spawns, spawn_count, spawn_src = _spawn_payload(
            qr.get("spawns") if qr is not None else None,
            ctx["polestar_spawns"].get(("object", oid)),
            LAYER_QUESTIE, LAYER_POLESTAR)
        chooser.note("objects", "spawns", spawn_src)
        if spawn_src == LAYER_POLESTAR and qr is not None:
            ctx["meta_counters"]["spawn_fill_polestar_objects"] += 1

        rows.append((
            oid, name, name_src, otype, type_src, zone, zone_src,
            _canon(quest_ids) if quest_ids is not None else None, quest_ids_src,
            spawns, spawn_count, spawn_src, _canon(present),
        ))
    return rows


def _build_items(ctx: dict[str, Any], ledger: _Ledger, chooser: _Chooser) -> list[tuple]:
    sparse, icon = ctx["client_item_sparse"], ctx["client_item_icon"]
    q, p = ctx["questie_items"], ctx["polestar_items"]
    builds = ctx["builds"]
    ids = set(sparse) | set(icon) | set(q) | set(p)
    rows: list[tuple] = []
    fields = (
        ("quality", "OverallQualityID"),
        ("item_level", "ItemLevel"),
        ("required_level", "RequiredLevel"),
        ("inventory_type", "InventoryType"),
        ("sell_price", "SellPrice"),
        ("buy_price", "BuyPrice"),
    )
    for iid in sorted(ids):
        sr, qr, pr = sparse.get(iid), q.get(iid), p.get(iid)
        present = [layer for layer, row in (
            (LAYER_CLIENT, sr or icon.get(iid)), (LAYER_QUESTIE, qr),
            (LAYER_POLESTAR, pr)) if row is not None]

        def scal_of(row: Any, key: str) -> Any:
            if row is None or row.get(key) is None:
                return MISSING
            return row[key]

        # name: client ItemSparse primary -> QuestieDB v2 -> Polestar
        # (the 667 name-fill items: in Item but no ItemSparse row —
        # CLIENT-COVERAGE §2). Other client fields have no world fill.
        name, name_src = _pick([
            (LAYER_CLIENT, scal_of(sr, "Display_lang")),
            (LAYER_QUESTIE, scal_of(qr, "name")),
            (LAYER_POLESTAR, scal_of(pr, "name")),
        ])
        if isinstance(name, str):
            name = _norm_text(name)
        chooser.note("items", "name", name_src)
        for layer, row in ((LAYER_QUESTIE, qr), (LAYER_POLESTAR, pr)):
            v = scal_of(row, "name")
            if name_src and layer != name_src and v is not MISSING and _norm_text(v) != name:
                ledger.add("item", iid, "name", name_src, name, builds.get(name_src),
                           layer, _norm_text(v), builds.get(layer))

        vals: dict[str, Any] = {}
        srcs: dict[str, str | None] = {}
        for field, col in fields:
            v, src = _pick([(LAYER_CLIENT, scal_of(sr, col))])
            vals[field], srcs[field] = v, src
            chooser.note("items", field, src)
        icon_id, icon_src = _pick([(LAYER_CLIENT, icon.get(iid, MISSING))])
        chooser.note("items", "icon_id", icon_src)

        rows.append((
            iid, name, name_src,
            vals["quality"], srcs["quality"],
            vals["item_level"], srcs["item_level"],
            vals["required_level"], srcs["required_level"],
            vals["inventory_type"], srcs["inventory_type"],
            vals["sell_price"], srcs["sell_price"],
            vals["buy_price"], srcs["buy_price"],
            icon_id, icon_src,
            _canon(present),
        ))
    return rows


def _split_loot_key(key: str) -> tuple[str, int | None, str | None]:
    kind, _, rest = str(key).partition(":")
    base, sep, ctx = rest.partition("|")
    context = ctx if (sep and ctx) else None
    try:
        return kind, int(base), context
    except ValueError:
        return kind, None, context


def _build_item_sources(ctx: dict[str, Any], ledger: _Ledger) -> list[tuple]:
    """Rules v1.3: Polestar item_source primary; EG loot_sources annotation + ledger."""
    mc = ctx["meta_counters"]
    builds = ctx["builds"]

    polestar_map: dict[tuple[int, str, int], float | None] = {}
    for item_id, skind, sid, chance in ctx["polestar_item_sources"]:
        if item_id is None or skind is None or sid is None:
            continue
        polestar_map[(int(item_id), str(skind), int(sid))] = (
            float(chance) if chance is not None else None
        )
    mc["item_source_polestar_rows"] = len(polestar_map)

    eg_pairs: dict[tuple[int, str, int], list[dict[str, Any]]] = defaultdict(list)
    eg_base_sources: set[tuple[str, int]] = set()
    eg_items: set[int] = set()
    eg_rows = ctx["eglink_loot_sources"]
    eg_null_id = 0
    for r in eg_rows:
        if r.get("source_id") is None:
            eg_null_id += 1
        skind, base_id, context = _split_loot_key(r["source_key"])
        if base_id is None:
            continue
        eg_base_sources.add((skind, base_id))
        items_obj = _json_obj(r.get("items_json")) or {}
        windows = r.get("windows")
        sources = r.get("sources")
        for item_str, info in sorted(items_obj.items()):
            if not isinstance(info, dict):
                continue
            try:
                item_id = int(item_str)
            except ValueError:
                continue
            eg_items.add(item_id)
            raw_chance = info.get("chance")
            eg_pairs[(item_id, skind, base_id)].append({
                "source_key": r["source_key"],
                "context": context,
                "windows": windows,
                "drops": info.get("drops"),
                "chance": round(float(raw_chance) * 100.0, 6) if raw_chance is not None else None,
                "quantity": info.get("quantity"),
                "sources": sources,
            })

    mc["loot_source_id_null"] = eg_null_id
    mc["loot_base_sources"] = len(eg_base_sources)
    mc["item_source_eg_rows"] = len(eg_rows)
    mc["item_source_eg_base_sources"] = len(eg_base_sources)
    mc["item_source_eg_base_item_pairs"] = len(eg_pairs)
    mc["item_source_eg_items"] = len(eg_items)

    all_keys = sorted(set(polestar_map) | set(eg_pairs))
    rows: list[tuple] = []
    shared_pairs = 0
    equal_count = 0
    conflict_count = 0
    p_null_in_shared = 0

    for key in all_keys:
        item_id, skind, sid = key
        p_present = 1 if key in polestar_map else 0
        e_present = 1 if key in eg_pairs else 0
        p_chance = polestar_map.get(key)

        if e_present:
            entries = sorted(
                eg_pairs[key],
                key=lambda d: (-(d["windows"] or 0), d["source_key"]),
            )
            eg_windows = sum(d["windows"] or 0 for d in entries)
            eg_drops = sum(d["drops"] or 0 for d in entries)
            eg_players = max((d["sources"] or 0) for d in entries)
            eg_chance = entries[0]["chance"]
            eg_keys_json = _canon(entries)
        else:
            eg_windows = None
            eg_drops = None
            eg_players = None
            eg_chance = None
            eg_keys_json = None

        if p_present:
            chosen_chance = p_chance
            chosen_src = LAYER_POLESTAR
        else:
            chosen_chance = None
            chosen_src = LAYER_EGLINK

        if p_present and e_present:
            shared_pairs += 1
            if p_chance is None:
                p_null_in_shared += 1
            elif eg_chance is not None:
                if p_chance == eg_chance:
                    equal_count += 1
                else:
                    conflict_count += 1
                    ledger.add(
                        "item_source", item_id, "chance",
                        LAYER_POLESTAR,
                        {"source_kind": skind, "source_id": sid, "chance": p_chance},
                        builds.get(LAYER_POLESTAR),
                        LAYER_EGLINK,
                        {"source_kind": skind, "source_id": sid, "chance": eg_chance,
                         "windows": eg_windows},
                        builds.get(LAYER_EGLINK),
                    )

        rows.append((
            item_id, skind, sid, chosen_chance, chosen_src,
            eg_windows, eg_drops, eg_chance, eg_players, eg_keys_json,
            p_present, e_present, ORACLE_RULES_VERSION,
        ))

    mc["item_source_shared_pairs"] = shared_pairs
    mc["item_source_equal"] = equal_count
    mc["item_source_conflicts"] = conflict_count
    mc["item_source_polestar_null_in_shared"] = p_null_in_shared
    return rows


def _build_vendors(ctx: dict[str, Any], npc_name_by_id: dict[int, str | None]) -> tuple[list[tuple], list[tuple]]:
    """Rules v1.3: EG Link vendors + client ItemSparse.BuyPrice."""
    mc = ctx["meta_counters"]
    client_sparse = ctx["client_item_sparse"]
    vendor_rows: list[tuple] = []
    stock_rows: list[tuple] = []
    distinct_items: set[int] = set()
    key5_matches = 0
    key5_total = 0

    for v in ctx["eglink_vendors"]:
        nid = int(v["npc_id"])
        entries_obj = _json_obj(v.get("entries_json")) or {}
        item_entries: list[tuple[int, dict[str, Any]]] = []
        for k, info in entries_obj.items():
            if not isinstance(info, dict):
                continue
            raw_id = info.get("itemId")
            if raw_id is None and str(k).startswith("item:"):
                try:
                    raw_id = int(str(k).split(":", 1)[1])
                except ValueError:
                    raw_id = None
            if raw_id is None:
                continue
            item_entries.append((int(raw_id), info))

        item_entries.sort(key=lambda pair: pair[0])
        seen_for_vendor: set[int] = set()
        for item_id, info in item_entries:
            if item_id in seen_for_vendor:
                continue
            seen_for_vendor.add(item_id)
            distinct_items.add(item_id)
            costs = info.get("costs") or {}
            sr = client_sparse.get(item_id)
            buy_price = sr["BuyPrice"] if sr is not None else None
            key5_val = costs.get("5") if isinstance(costs, dict) else None
            if key5_val is not None:
                key5_total += 1
                if buy_price is not None and int(key5_val) == int(buy_price):
                    key5_match: int | None = 1
                    key5_matches += 1
                else:
                    key5_match = 0
            else:
                key5_match = None
            stock_rows.append((
                nid, item_id, info.get("stack"), _canon(costs),
                info.get("sources"), buy_price, key5_match, ORACLE_RULES_VERSION,
            ))

        name_oracle = npc_name_by_id.get(nid) or v.get("name")
        vendor_rows.append((
            nid, name_oracle, 1, len(item_entries), len(seen_for_vendor),
            v.get("visits"), v.get("sources"), v.get("last_seen"),
            v.get("repairs"), v.get("positions_json"), ORACLE_RULES_VERSION,
        ))

    mc["vendor_count"] = len(vendor_rows)
    mc["vendor_stock_entries"] = len(stock_rows)
    mc["vendor_distinct_items"] = len(distinct_items)
    mc["vendor_key5_matches"] = key5_matches
    mc["vendor_key5_total"] = key5_total
    return vendor_rows, stock_rows


def _build_trainers(
    ctx: dict[str, Any], npc_name_by_id: dict[int, str | None]
) -> tuple[list[tuple], list[tuple], list[tuple]]:
    """Rules v1.3: EG Link trainers/services + separately labelled annot:cjber tables."""
    mc = ctx["meta_counters"]
    eg_by_npc = {int(t["npc_id"]): t for t in ctx["eglink_trainers"]}
    cjber_class_by_npc = {int(r["npc_id"]): r for r in ctx["annot_class_trainers"]}
    cjber_sets_by_npc: dict[int, list[int]] = defaultdict(list)
    for r in ctx["annot_trainer_sets"]:
        set_id = int(r["set_id"])
        for nid in (_json_list(r.get("npc_ids_json")) or []):
            cjber_sets_by_npc[int(nid)].append(set_id)

    all_npcs = sorted(set(eg_by_npc) | set(cjber_class_by_npc) | set(cjber_sets_by_npc))
    trainer_rows: list[tuple] = []
    service_rows: list[tuple] = []
    distinct_spells: set[int] = set()
    eg_spell_costs: dict[int, dict[str, Any]] = {}

    for nid in all_npcs:
        eg = eg_by_npc.get(nid)
        ct = cjber_class_by_npc.get(nid)
        sets = sorted(cjber_sets_by_npc.get(nid, []))
        if eg is not None:
            svcs_obj = _json_obj(eg.get("services_json")) or {}
            svc_items: list[tuple[int, dict[str, Any]]] = []
            for k, info in svcs_obj.items():
                if not isinstance(info, dict):
                    continue
                sid = info.get("spellId")
                if sid is None:
                    try:
                        sid = int(k)
                    except ValueError:
                        continue
                svc_items.append((int(sid), info))
            svc_items.sort(key=lambda p: p[0])
            seen_spells: set[int] = set()
            for sid, info in svc_items:
                if sid in seen_spells:
                    continue
                seen_spells.add(sid)
                distinct_spells.add(sid)
                costs = info.get("costs") or {}
                if isinstance(costs, dict):
                    eg_spell_costs.setdefault(sid, costs)
                service_rows.append((
                    nid, sid, info.get("rankText"), info.get("level"),
                    info.get("skill"), info.get("skillRank"),
                    _canon(costs), info.get("sources"), ORACLE_RULES_VERSION,
                ))
            eg_present = 1
            trainer_type = eg.get("trainer_type")
            tradeskill = eg.get("tradeskill")
            services_count = len(seen_spells)
            sources_players = eg.get("sources")
            last_seen = eg.get("last_seen")
            positions_json = eg.get("positions_json")
            name_oracle = npc_name_by_id.get(nid) or eg.get("name")
        else:
            eg_present = 0
            trainer_type = None
            tradeskill = None
            services_count = None
            sources_players = None
            last_seen = None
            positions_json = None
            name_oracle = npc_name_by_id.get(nid)

        trainer_rows.append((
            nid, name_oracle, eg_present, trainer_type, tradeskill,
            services_count, sources_players, last_seen, positions_json,
            ct["class_name"] if ct else None,
            ct["trainer_index"] if ct else None,
            _canon(sets) if sets else None,
            ORACLE_RULES_VERSION,
        ))

    annot_rows: list[tuple] = []
    def _add_annot(kind: str, ka: str, kb: int, kc: int, payload: dict[str, Any], row: dict[str, Any]) -> None:
        annot_rows.append((
            kind, ka, kb, kc, _canon(payload),
            row["derivation"], row["confidence"], row["label"],
            CJBER_TRAINER_ATTRIBUTION,
            row["source_commit"], row["source_build"], row["retrieved_at"],
            ORACLE_RULES_VERSION,
        ))

    for r in ctx["annot_class_spells"]:
        _add_annot("class_spell", r["class_name"], int(r["spell_id"]), int(r["skill_line"]), {
            "class_name": r["class_name"], "spell_id": r["spell_id"], "level": r["level"],
            "fee_copper": r["fee_copper"], "skill_line": r["skill_line"],
            "needs": _json_list(r.get("needs_json")), "races": _json_list(r.get("races_json")),
        }, r)
    fee_by_spell: dict[int, int] = {}
    for r in ctx["annot_trainer_fees"]:
        sid = int(r["spell_id"])
        fee_by_spell[sid] = int(r["fee_copper"])
        _add_annot("trainer_fee", str(sid), sid, 0, {
            "spell_id": sid, "fee_copper": r["fee_copper"],
            "required_base_skill": r["required_base_skill"],
            "required_level": r["required_level"],
            "classic_skill": r["classic_skill"], "inferred": r["inferred"],
        }, r)
    for r in ctx["annot_trainer_ranks"]:
        _add_annot("trainer_rank", str(r["skill_line"]), int(r["skill_line"]), int(r["rank_index"]), {
            "skill_line": r["skill_line"], "rank_index": r["rank_index"],
            "cap": r["cap"], "fee_copper": r["fee_copper"],
            "required_base_skill": r["required_base_skill"],
            "required_level": r["required_level"],
        }, r)
    for r in ctx["annot_trainer_abilities"]:
        _add_annot("trainer_ability", str(r["npc_id"]), int(r["npc_id"]), int(r["required_spell_id"]), {
            "npc_id": r["npc_id"], "required_spell_id": r["required_spell_id"],
        }, r)
    for r in ctx["annot_trainer_levels"]:
        _add_annot("trainer_level", str(r["spell_id"]), int(r["spell_id"]), 0, {
            "spell_id": r["spell_id"], "required_level": r["required_level"],
        }, r)
    for r in ctx["annot_trainer_sets"]:
        _add_annot("trainer_set", str(r["set_id"]), int(r["set_id"]), 0, {
            "set_id": r["set_id"], "npc_ids": _json_list(r.get("npc_ids_json")) or [],
            "npc_count": r["npc_count"],
        }, r)
    for r in ctx["annot_recipe_trainer_sets"]:
        _add_annot("recipe_trainer_set", str(r["spell_id"]), int(r["spell_id"]), int(r["trainer_set_id"]), {
            "spell_id": r["spell_id"], "trainer_set_id": r["trainer_set_id"],
        }, r)
    for r in ctx["annot_rank_quests"]:
        _add_annot("rank_quest", str(r["skill_line"]), int(r["skill_line"]), int(r["rank_index"]), {
            "skill_line": r["skill_line"], "rank_index": r["rank_index"],
            "cap": r["cap"], "quest_id": r["quest_id"],
            "required_base_skill": r["required_base_skill"],
            "required_level": r["required_level"], "side": r["side"],
        }, r)

    # Compare EG trainer service costs vs cjber trainer_fees (non-comparable, NOT in ledger).
    overlap = 0
    k5_eq = k5_diff = k4_eq = k4_noncomp = 0
    for sid, costs in eg_spell_costs.items():
        if sid not in fee_by_spell:
            continue
        overlap += 1
        fee = fee_by_spell[sid]
        if "5" in costs:
            if int(costs["5"]) == fee:
                k5_eq += 1
            else:
                k5_diff += 1
        if "4" in costs:
            if int(costs["4"]) == fee:
                k4_eq += 1
            else:
                k4_noncomp += 1

    mc["trainer_eg_count"] = len(eg_by_npc)
    mc["trainer_eg_services"] = len(service_rows)
    mc["trainer_eg_distinct_spells"] = len(distinct_spells)
    mc["trainer_cjber_class_count"] = len(cjber_class_by_npc)
    mc["trainer_cjber_set_count"] = len(ctx["annot_trainer_sets"])
    mc["trainer_cjber_set_npcs"] = len(cjber_sets_by_npc)
    mc["trainer_union_npcs"] = len(all_npcs)
    mc["trainer_fee_overlap"] = overlap
    mc["trainer_fee_key5_equal"] = k5_eq
    mc["trainer_fee_key5_diff"] = k5_diff
    mc["trainer_fee_key4_equal"] = k4_eq
    mc["trainer_fee_key4_noncomparable"] = k4_noncomp
    return trainer_rows, service_rows, annot_rows


def _percentile_half_up(sorted_vals: list[int], pct: int) -> int:
    """Linear interpolation on a sorted sample, rounded half-up (floor(x + 0.5))."""
    n = len(sorted_vals)
    if n == 1:
        return sorted_vals[0]
    pos = (pct / 100.0) * (n - 1)
    lo = int(math.floor(pos))
    hi = int(math.ceil(pos))
    val = sorted_vals[lo] + (pos - lo) * (sorted_vals[hi] - sorted_vals[lo])
    return int(math.floor(val + 0.5))


def _ordered_src_items(counts: Counter[str]) -> list[tuple[str, int]]:
    pref = [LAYER_QUESTIE, LAYER_POLESTAR, LAYER_EGLINK]
    out: list[tuple[str, int]] = []
    for k in pref:
        if counts.get(k, 0) > 0:
            out.append((k, counts[k]))
    for k in sorted(counts):
        if k not in pref and counts[k] > 0:
            out.append((k, counts[k]))
    return out


def _build_zone_levels(
    ctx: dict[str, Any],
    quest_rows: list[tuple],
    npc_rows: list[tuple],
    object_rows: list[tuple],
    ledger: _Ledger,
    generated_at: str,
) -> list[tuple]:
    """Rules v1.4: anchor-first, two-tier subtree derivation for AreaTable areas."""
    mc = ctx["meta_counters"]
    area_rows: dict[int, dict[str, int]] = ctx["area_rows"]
    uimap_to_area: dict[int, int] = ctx["uimap_to_area"]
    area_to_uimap: dict[int, int] = ctx["area_to_uimap"]
    client_build = ctx["builds"].get(LAYER_CLIENT) or "unknown"
    oracle_build = f"oracle:{ORACLE_RULES_VERSION}"

    # 1. Anchors from annot:cjber.zone_levels mapped via UiMapAssignment -> AreaID.
    anchors_by_area: dict[int, dict[str, Any]] = {}
    unmapped = 0
    for r in sorted(ctx["annot_zone_levels"], key=lambda x: int(x["ui_map_id"])):
        uid = int(r["ui_map_id"])
        area_id = uimap_to_area.get(uid)
        if area_id is None or area_id not in area_rows:
            unmapped += 1
            continue
        anchors_by_area[area_id] = r

    # 2. Subtree graph via AreaTable.ParentAreaID.
    children: dict[int, list[int]] = defaultdict(list)
    for aid, info in area_rows.items():
        pid = info["parent_id"]
        if pid and pid in area_rows and pid != aid:
            children[pid].append(aid)

    def _subtree(root_id: int) -> list[int]:
        seen = {root_id}
        stack = [root_id]
        while stack:
            cur = stack.pop()
            for ch in children.get(cur, ()):
                if ch not in seen:
                    seen.add(ch)
                    stack.append(ch)
        return sorted(seen)

    # 3. Index synthesized oracle quests & NPCs by positive zone, plus world-content zone IDs.
    quests_by_zone: dict[int, list[tuple[int, str]]] = defaultdict(list)
    wc_zone_ids: set[int] = set()
    for qr in quest_rows:
        q_level, q_level_src, q_zone = qr[3], qr[4], qr[5]
        if q_zone is not None and int(q_zone) > 0:
            z = int(q_zone)
            wc_zone_ids.add(z)
            if q_level is not None and int(q_level) >= 1:
                quests_by_zone[z].append((int(q_level), str(q_level_src or "")))

    npcs_by_zone: dict[int, list[tuple[int, int, str]]] = defaultdict(list)
    for nr in npc_rows:
        n_min, n_max, n_level_src, n_zone = nr[3], nr[4], nr[5], nr[6]
        if n_zone is not None and int(n_zone) > 0:
            z = int(n_zone)
            wc_zone_ids.add(z)
            if n_min is not None and n_max is not None:
                npcs_by_zone[z].append((int(n_min), int(n_max), str(n_level_src or "")))

    for objr in object_rows:
        o_zone = objr[5]
        if o_zone is not None and int(o_zone) > 0:
            wc_zone_ids.add(int(o_zone))

    rows: list[tuple] = []
    counts = Counter()
    ledger_rows_count = 0
    covered_areas: set[int] = set()

    for area_id in sorted(area_rows):
        subtree = _subtree(area_id)

        expl_vals = sorted(
            area_rows[aid]["exploration_level"]
            for aid in subtree
            if area_rows[aid]["exploration_level"] > 0
        )

        q_levels: list[int] = []
        q_src_counts: Counter[str] = Counter()
        for aid in subtree:
            for lvl, src in quests_by_zone.get(aid, ()):
                q_levels.append(lvl)
                if src:
                    q_src_counts[src] += 1
        q_levels.sort()

        n_mins: list[int] = []
        n_maxs: list[int] = []
        n_src_counts: Counter[str] = Counter()
        for aid in subtree:
            for lmin, lmax, src in npcs_by_zone.get(aid, ()):
                n_mins.append(lmin)
                n_maxs.append(lmax)
                if src:
                    n_src_counts[src] += 1
        n_mins.sort()
        n_maxs.sort()

        n_expl = len(expl_vals)
        n_quests = len(q_levels)
        n_npcs = len(n_mins)

        # Build per-source candidate bands: (method, lo, hi, formula, sample_n, build)
        candidates: dict[str, tuple[int, int, str, int, str]] = {}
        if n_expl > 0:
            if n_expl >= 3:
                e_lo = _percentile_half_up(expl_vals, 10)
                e_hi = _percentile_half_up(expl_vals, 90)
                e_formula = "p10-p90"
            else:
                e_lo, e_hi = expl_vals[0], expl_vals[-1]
                e_formula = "min-max"
            candidates["derived_client_exploration"] = (
                e_lo, e_hi, e_formula, n_expl, str(client_build))

        if n_quests > 0:
            if n_quests >= 5:
                q_lo = _percentile_half_up(q_levels, 15)
                q_hi = _percentile_half_up(q_levels, 85)
                q_formula = "p15-p85"
            else:
                q_lo, q_hi = q_levels[0], q_levels[-1]
                q_formula = "min-max"
            candidates["derived_quest_levels"] = (
                q_lo, q_hi, q_formula, n_quests, oracle_build)

        if n_npcs > 0:
            if n_npcs >= 5:
                n_lo = _percentile_half_up(n_mins, 20)
                n_hi = _percentile_half_up(n_maxs, 80)
                n_formula = "p20-p80"
            else:
                n_lo, n_hi = n_mins[0], n_maxs[-1]
                n_formula = "min-max"
            candidates["derived_npc_levels"] = (
                n_lo, n_hi, n_formula, n_npcs, oracle_build)

        anchor = anchors_by_area.get(area_id)
        if anchor is None and not candidates:
            counts["not_derivable"] += 1
            continue

        inputs_json = _canon({
            "subtree_areas": len(subtree),
            "expl_positive": n_expl,
            "quests": n_quests,
            "npcs": n_npcs,
            "quest_level_src": dict(sorted(q_src_counts.items())),
            "npc_level_src": dict(sorted(n_src_counts.items())),
        })

        if anchor is not None:
            method = "anchor_wiki" if anchor["derivation"] == "wiki_fact" else "anchor_client"
            ui_map_id: int | None = int(anchor["ui_map_id"])
            min_lvl = int(anchor["min_level"])
            max_lvl = int(anchor["max_level"])
            derivation = str(anchor["derivation"])
            label = str(anchor["label"])
            attribution = str(anchor["attribution"])
            tier = "anchor"
            formula = "anchor"
            sample_n = 0
            source_commit: str | None = anchor["source_commit"]
            source_build: str | None = anchor["source_build"]
            retrieved_at: str | None = anchor["retrieved_at"]
            chosen_build = str(anchor["source_build"] or client_build)
            counts[method] += 1
        else:
            ui_map_id = area_to_uimap.get(area_id)
            if n_expl >= 3:
                method, tier = "derived_client_exploration", "tier1"
            elif n_quests >= 5:
                method, tier = "derived_quest_levels", "tier1"
            elif n_npcs >= 5:
                method, tier = "derived_npc_levels", "tier1"
            else:
                tier = "tier2"
                tie_rank = {
                    "derived_client_exploration": 3,
                    "derived_quest_levels": 2,
                    "derived_npc_levels": 1,
                }
                method = max(
                    candidates,
                    key=lambda m: (candidates[m][3], tie_rank[m]),
                )

            min_lvl, max_lvl, formula, sample_n, chosen_build = candidates[method]
            source_commit = None
            retrieved_at = generated_at
            if method == "derived_client_exploration":
                derivation = "derived_client_exploration"
                label = "client_exploration_subtree"
                attribution = (
                    f"Derived: client AreaTable.ExplorationLevel over the zone subtree "
                    f"(p10–p90, n≥3, else min–max), build {client_build}"
                )
                source_build = str(client_build)
            elif method == "derived_quest_levels":
                derivation = "derived_quest_aggregation"
                label = "quest_levels_subtree"
                layers_str = ", ".join(f"{k} {v}" for k, v in _ordered_src_items(q_src_counts))
                attribution = (
                    f"Derived: {n_quests} leveled quests in the zone subtree from the oracle "
                    f"synthesis (layers: {layers_str}), p15–p85 (n≥5, else min–max)"
                )
                source_build = None
            else:
                derivation = "derived_npc_aggregation"
                label = "npc_levels_subtree"
                npc_layers_str = ", ".join(k for k, _ in _ordered_src_items(n_src_counts))
                attribution = (
                    f"Derived: {n_npcs} NPCs in the zone subtree from the oracle synthesis "
                    f"({npc_layers_str}), p20–p80 (n≥5, else min–max)"
                )
                source_build = None

            counts[method] += 1
            counts[tier] += 1

        # Exact integer compare against every eligible non-chosen derived source.
        chosen_str = f"{min_lvl}-{max_lvl}"
        for other_method in (
            "derived_client_exploration",
            "derived_quest_levels",
            "derived_npc_levels",
        ):
            if other_method == method or other_method not in candidates:
                continue
            o_lo, o_hi, _, _, o_build = candidates[other_method]
            if (o_lo, o_hi) != (min_lvl, max_lvl):
                ledger.add(
                    "zone_level", area_id, "level_range",
                    method, chosen_str, chosen_build,
                    other_method, f"{o_lo}-{o_hi}", o_build,
                )
                ledger_rows_count += 1

        covered_areas.add(area_id)
        rows.append((
            area_id, ui_map_id, min_lvl, max_lvl,
            method, derivation, label, attribution,
            tier, formula, sample_n, inputs_json,
            source_commit, source_build, retrieved_at,
            ORACLE_RULES_VERSION,
        ))

    wc_resolved = sum(1 for z in wc_zone_ids if z in area_rows)
    wc_covered = sum(1 for z in wc_zone_ids if z in covered_areas)

    mc["zone_levels_rows"] = len(rows)
    mc["zone_levels_anchor_wiki"] = counts["anchor_wiki"]
    mc["zone_levels_anchor_client"] = counts["anchor_client"]
    mc["zone_levels_derived_client_exploration"] = counts["derived_client_exploration"]
    mc["zone_levels_derived_quest_levels"] = counts["derived_quest_levels"]
    mc["zone_levels_derived_npc_levels"] = counts["derived_npc_levels"]
    mc["zone_levels_tier1"] = counts["tier1"]
    mc["zone_levels_tier2"] = counts["tier2"]
    mc["zone_levels_not_derivable"] = counts["not_derivable"]
    mc["zone_levels_ledger_rows"] = ledger_rows_count
    mc["zone_levels_unmapped"] = unmapped
    mc["zone_levels_areas_covered"] = f"{len(rows)}/{len(area_rows)}"
    mc["zone_levels_world_content_covered"] = f"{wc_covered}/{wc_resolved}"
    mc["zone_levels_world_content_zone_ids"] = str(len(wc_zone_ids))
    return rows


# ---------------------------------------------------------------------------
# Build
# ---------------------------------------------------------------------------

def _load_rare_annotation(path: str | Path) -> tuple[set[int], str, str, str | None]:
    """(listed ids, source, target_build, source_commit) from a rare
    annotation sqlite built by ``rare_annotation.build_rare_annotation``.

    Refuses a database that is not the pinned community annotation
    (wrong source label, missing ``rare_npc`` table, or no target
    build in its manifest) rather than silently synthesising labels.
    """
    conn = _ro(path)
    try:
        if not _has_table(conn, "rare_npc"):
            raise OracleError(
                f"rare annotation db {path} has no rare_npc table")
        ids = {int(r[0]) for r in conn.execute("SELECT id FROM rare_npc")}
        meta: dict[str, str] = {}
        if _has_table(conn, "rare_manifest"):
            meta = {str(k): str(v) for k, v in
                    conn.execute("SELECT key, value FROM rare_manifest")}
    finally:
        conn.close()
    source = meta.get("source", "")
    if source != "community:foreverdb":
        raise OracleError(
            f"rare annotation db {path}: source {source!r}, "
            "expected 'community:foreverdb'")
    build = meta.get("target_build", "")
    if not build:
        raise OracleError(f"rare annotation db {path}: manifest has no target_build")
    return ids, source, build, meta.get("source_commit")


def build_oracle(*, client: str | Path | None = None,
                 questie: str | Path | None = None,
                 polestar: str | Path | None = None,
                 eglink: str | Path | None = None,
                 api: str | Path | None = None,
                 rare: str | Path | None = None,
                 annot: str | Path | None = None,
                 out: str | Path,
                 generated_at: str) -> dict[str, Any]:
    """Build the private oracle sqlite; returns a counts-only report dict.

    ``rare`` is an optional rare-annotation sqlite (see
    ``notthott.rare_annotation``); when supplied, ``npcs`` gains
    per-row ``rare_status``/``rare_src``/``rare_build`` labels, and
    when absent every row is ``unknown`` with no source/build.
    ``annot`` is an optional ``annot:cjber`` sqlite (trainer annotations +
    zone level ranges, rules v1.3).
    """
    out_path = Path(out)
    in_paths = {name: (Path(p) if p is not None else None) for name, p in (
        ("client", client), ("questie", questie), ("polestar", polestar),
        ("eglink", eglink), ("api", api), ("annot", annot))}
    _refuse_repo_write(out_path, [p for p in in_paths.values() if p is not None])

    conns: dict[str, sqlite3.Connection | None] = {}
    try:
        conns["client"] = _load_layer(in_paths["client"], (
            "ItemSparse", "Item", "AreaTable", "QuestSort", "Creature"))
        conns["questie"] = _load_layer(in_paths["questie"], (
            "quests", "npcs", "objects", "items", "quest_rewards"))
        conns["polestar"] = _load_layer(in_paths["polestar"], (
            "quest", "quest_start", "quest_end", "quest_objective",
            "quest_prereq", "quest_reward", "npc", "object", "item", "spawn"))
        conns["eglink"] = _load_layer(in_paths["eglink"], (
            "quests", "creature_details", "object_details"))
        conns["api"] = _load_layer(in_paths["api"], ("entities",))
        conns["annot"] = _load_layer(in_paths["annot"], (
            "zone_levels", "class_trainers", "class_spells", "trainer_fees",
            "trainer_ranks", "trainer_abilities", "trainer_levels",
            "trainer_sets", "recipe_trainer_sets"))
        ctx, pins = _gather(conns, in_paths)
        if rare is not None:
            rare_ids, rare_src, rare_build, rare_commit = _load_rare_annotation(rare)
            ctx.update({
                "rare_present": True, "rare_ids": rare_ids,
                "rare_src": rare_src, "rare_build": rare_build,
                "rare_commit": rare_commit,
            })
        else:
            ctx.update({"rare_present": False, "rare_ids": set(),
                        "rare_src": None, "rare_build": None, "rare_commit": None})
    except BaseException:
        for c in conns.values():
            if c is not None:
                c.close()
        raise

    ledger = _Ledger()
    chooser = _Chooser()
    try:
        quest_rows = _build_quests(ctx, ledger, chooser)
        npc_rows = _build_npcs(ctx, ledger, chooser)
        object_rows = _build_objects(ctx, ledger, chooser)
        item_rows = _build_items(ctx, ledger, chooser)
        npc_name_by_id = {r[0]: r[1] for r in npc_rows}
        item_source_rows = _build_item_sources(ctx, ledger)
        vendor_rows, vendor_stock_rows = _build_vendors(ctx, npc_name_by_id)
        trainer_rows, trainer_service_rows, trainer_annot_rows = _build_trainers(
            ctx, npc_name_by_id)
        zone_level_rows = _build_zone_levels(
            ctx, quest_rows, npc_rows, object_rows, ledger, generated_at)
    finally:
        for c in conns.values():
            if c is not None:
                c.close()

    chosen_counts: dict[str, Counter] = defaultdict(Counter)
    for (table, field, layer), n in chooser.counts.items():
        chosen_counts[f"{table}.{field}"][layer] = n
    conflict_counts: dict[str, Counter] = defaultdict(Counter)
    for (kind, field, other), n in ledger.counts.items():
        conflict_counts[f"{kind}.{field}"][other] = n

    mc = ctx["meta_counters"]
    meta_extra = {
        "typed_objectives_kind_only_diff": mc["typed_objectives_kind_only_diff"],
        "spawn_fill_polestar_npcs": mc["spawn_fill_polestar_npcs"],
        "spawn_fill_polestar_objects": mc["spawn_fill_polestar_objects"],
        "loot_base_sources": mc["loot_base_sources"],
        "loot_source_id_null": mc["loot_source_id_null"],
        "item_source_polestar_rows": mc["item_source_polestar_rows"],
        "item_source_eg_rows": mc["item_source_eg_rows"],
        "item_source_eg_base_sources": mc["item_source_eg_base_sources"],
        "item_source_eg_base_item_pairs": mc["item_source_eg_base_item_pairs"],
        "item_source_eg_items": mc["item_source_eg_items"],
        "item_source_shared_pairs": mc["item_source_shared_pairs"],
        "item_source_equal": mc["item_source_equal"],
        "item_source_conflicts": mc["item_source_conflicts"],
        "item_source_polestar_null_in_shared": mc["item_source_polestar_null_in_shared"],
        "vendor_count": mc["vendor_count"],
        "vendor_stock_entries": mc["vendor_stock_entries"],
        "vendor_distinct_items": mc["vendor_distinct_items"],
        "vendor_key5_matches": mc["vendor_key5_matches"],
        "vendor_key5_total": mc["vendor_key5_total"],
        "trainer_eg_count": mc["trainer_eg_count"],
        "trainer_eg_services": mc["trainer_eg_services"],
        "trainer_eg_distinct_spells": mc["trainer_eg_distinct_spells"],
        "trainer_cjber_class_count": mc["trainer_cjber_class_count"],
        "trainer_cjber_set_count": mc["trainer_cjber_set_count"],
        "trainer_cjber_set_npcs": mc["trainer_cjber_set_npcs"],
        "trainer_union_npcs": mc["trainer_union_npcs"],
        "trainer_fee_overlap": mc["trainer_fee_overlap"],
        "trainer_fee_key5_equal": mc["trainer_fee_key5_equal"],
        "trainer_fee_key5_diff": mc["trainer_fee_key5_diff"],
        "trainer_fee_key4_equal": mc["trainer_fee_key4_equal"],
        "trainer_fee_key4_noncomparable": mc["trainer_fee_key4_noncomparable"],
        "zone_levels_rows": mc["zone_levels_rows"],
        "zone_levels_anchor_wiki": mc["zone_levels_anchor_wiki"],
        "zone_levels_anchor_client": mc["zone_levels_anchor_client"],
        "zone_levels_derived_client_exploration": mc["zone_levels_derived_client_exploration"],
        "zone_levels_derived_quest_levels": mc["zone_levels_derived_quest_levels"],
        "zone_levels_derived_npc_levels": mc["zone_levels_derived_npc_levels"],
        "zone_levels_tier1": mc["zone_levels_tier1"],
        "zone_levels_tier2": mc["zone_levels_tier2"],
        "zone_levels_not_derivable": mc["zone_levels_not_derivable"],
        "zone_levels_ledger_rows": mc["zone_levels_ledger_rows"],
        "zone_levels_unmapped": mc["zone_levels_unmapped"],
        "zone_levels_areas_covered": mc["zone_levels_areas_covered"],
        "zone_levels_world_content_covered": mc["zone_levels_world_content_covered"],
        "zone_levels_world_content_zone_ids": mc["zone_levels_world_content_zone_ids"],
    }
    surface_states = {
        "item_sources": "available" if (pins["polestar"]["present"] or pins["eglink"]["present"]) else "unavailable",
        "vendors": "available" if pins["eglink"]["present"] else "unavailable",
        "trainers_eg": "available" if pins["eglink"]["present"] else "unavailable",
        "trainers_annot": "available" if pins["annot"]["present"] else "unknown",
        "zone_levels": "available" if pins["client"]["present"] else "unavailable",
    }

    tmp_path = out_path.with_suffix(out_path.suffix + ".tmp")
    out_path.parent.mkdir(parents=True, exist_ok=True)
    try:
        if tmp_path.exists():
            tmp_path.unlink()
        conn = sqlite3.connect(f"file:{tmp_path}?mode=rwc", uri=True)
        try:
            with conn:
                conn.executescript(_SCHEMA)
                conn.executemany(
                    "INSERT INTO quests VALUES (%s)" % ",".join("?" * 38), quest_rows)
                conn.executemany(
                    "INSERT INTO npcs VALUES (%s)" % ",".join("?" * 17), npc_rows)
                conn.executemany(
                    "INSERT INTO objects VALUES (%s)" % ",".join("?" * 13), object_rows)
                conn.executemany(
                    "INSERT INTO items VALUES (%s)" % ",".join("?" * 18), item_rows)
                conn.executemany(
                    "INSERT INTO oracle_conflicts VALUES (?,?,?,?,?,?,?,?,?,?)", ledger.rows)
                conn.executemany(
                    "INSERT INTO oracle_item_sources VALUES (%s)" % ",".join("?" * 13),
                    item_source_rows)
                conn.executemany(
                    "INSERT INTO oracle_vendors VALUES (%s)" % ",".join("?" * 11),
                    vendor_rows)
                conn.executemany(
                    "INSERT INTO oracle_vendor_stock VALUES (%s)" % ",".join("?" * 8),
                    vendor_stock_rows)
                conn.executemany(
                    "INSERT INTO oracle_trainers VALUES (%s)" % ",".join("?" * 13),
                    trainer_rows)
                conn.executemany(
                    "INSERT INTO oracle_trainer_services VALUES (%s)" % ",".join("?" * 9),
                    trainer_service_rows)
                conn.executemany(
                    "INSERT INTO oracle_trainer_annotations VALUES (%s)" % ",".join("?" * 13),
                    trainer_annot_rows)
                conn.executemany(
                    "INSERT INTO oracle_zone_levels VALUES (%s)" % ",".join("?" * 16),
                    zone_level_rows)
                rows_summary = {
                    "quests": len(quest_rows), "npcs": len(npc_rows),
                    "objects": len(object_rows), "items": len(item_rows),
                    "oracle_conflicts": len(ledger.rows),
                    "oracle_item_sources": len(item_source_rows),
                    "oracle_vendors": len(vendor_rows),
                    "oracle_vendor_stock": len(vendor_stock_rows),
                    "oracle_trainers": len(trainer_rows),
                    "oracle_trainer_services": len(trainer_service_rows),
                    "oracle_trainer_annotations": len(trainer_annot_rows),
                    "oracle_zone_levels": len(zone_level_rows),
                }
                meta = {
                    "rules_version": ORACLE_RULES_VERSION,
                    "generated_at": generated_at,
                    "inputs_json": _canon(pins),
                    "layers_json": _canon({
                        "client": "present" if pins["client"]["present"] else "absent",
                        "blizzard_api": "present" if pins["api"]["present"] else "absent",
                        "world:questie": "present" if pins["questie"]["present"] else "absent",
                        "world:polestar": "present" if pins["polestar"]["present"] else "absent",
                        "world:eglink": "present" if pins["eglink"]["present"] else "absent",
                        "annot:cjber": "present" if pins["annot"]["present"] else "absent",
                    }),
                    "surface_states_json": _canon(surface_states),
                    "blizzard_api_note": (
                        "absent" if not pins["api"]["present"] else
                        "present; pilot endpoints serve no "
                        "quests/npcs/objects/items field in rules v1"),
                    "tie_break_order": _canon(list(TIER_ORDER)),
                    "chosen_counts_json": _canon(
                        {k: dict(sorted(v.items())) for k, v in sorted(chosen_counts.items())}),
                    "rule_hits_json": _canon(
                        {k: dict(sorted(v.items())) for k, v in sorted(chosen_counts.items())}),
                    "conflict_counts_json": _canon(
                        {k: dict(sorted(v.items())) for k, v in sorted(conflict_counts.items())}),
                    "conflict_total": str(len(ledger.rows)),
                    "meta_counters_json": _canon(meta_extra),
                    "rows_json": _canon(rows_summary),
                }
                if ctx["rare_present"]:
                    listed = sum(1 for r in npc_rows if r[13] == "listed")
                    meta.update({
                        "rare_source": ctx["rare_src"],
                        "rare_source_commit": ctx["rare_commit"] or "",
                        "rare_target_build": ctx["rare_build"],
                        "rare_listed_in_oracle": str(listed),
                        "rare_status_counts_json": _canon({
                            "listed": listed,
                            "not_listed": len(npc_rows) - listed}),
                    })
                conn.executemany(
                    "INSERT INTO oracle_meta VALUES (?,?)", sorted(meta.items()))
        finally:
            conn.close()
        tmp_path.replace(out_path)
    except BaseException:
        if tmp_path.exists():
            tmp_path.unlink()
        raise

    report = {
        "out": str(out_path),
        "size_bytes": out_path.stat().st_size,
        "rules_version": ORACLE_RULES_VERSION,
        "rows": rows_summary,
        "chosen_counts": {k: dict(sorted(v.items())) for k, v in sorted(chosen_counts.items())},
        "conflict_counts": {k: dict(sorted(v.items())) for k, v in sorted(conflict_counts.items())},
        "meta_counters": meta_extra,
        "surface_states": surface_states,
        "non_comparable": {
            "trainer_fee_key4_diff": mc["trainer_fee_key4_noncomparable"],
        },
        "layers": {
            "client": "present" if pins["client"]["present"] else "absent",
            "blizzard_api": "present" if pins["api"]["present"] else "absent",
            "world:questie": "present" if pins["questie"]["present"] else "absent",
            "world:polestar": "present" if pins["polestar"]["present"] else "absent",
            "world:eglink": "present" if pins["eglink"]["present"] else "absent",
            "annot:cjber": "present" if pins["annot"]["present"] else "absent",
        },
    }
    if ctx["rare_present"]:
        report["rare"] = {
            "source": ctx["rare_src"],
            "source_commit": ctx["rare_commit"],
            "target_build": ctx["rare_build"],
            "listed_in_oracle": sum(1 for r in npc_rows if r[13] == "listed"),
            "not_listed_in_oracle": sum(1 for r in npc_rows if r[13] == "not_listed"),
        }
    return report


def _gather(conns: dict[str, sqlite3.Connection | None],
            in_paths: dict[str, Path | None]) -> tuple[dict[str, Any], dict[str, Any]]:
    ctx: dict[str, Any] = {"meta_counters": Counter()}
    builds: dict[str, str | None] = {}
    pins: dict[str, Any] = {}

    def table_rows(conn: sqlite3.Connection | None, sql: str) -> list[dict[str, Any]]:
        if conn is None:
            return []
        return [dict(r) for r in conn.execute(sql)]

    def count_tables(conn: sqlite3.Connection | None) -> dict[str, int]:
        if conn is None:
            return {}
        out: dict[str, int] = {}
        for (name,) in conn.execute(
                "SELECT name FROM sqlite_master WHERE type='table'").fetchall():
            if not name.startswith("sqlite_"):
                out[name] = conn.execute(f'SELECT count(*) FROM "{name}"').fetchone()[0]
        return out

    # --- client layer -------------------------------------------------------
    conn = conns["client"]
    if conn is not None:
        meta = _client_meta(conn)
        builds[LAYER_CLIENT] = meta.get("build_version")
        ctx["area_names"] = {r["ID"]: r["AreaName_lang"] for r in table_rows(
            conn, "SELECT ID, AreaName_lang FROM AreaTable WHERE AreaName_lang IS NOT NULL")}
        area_cols = {r[1] for r in conn.execute("PRAGMA table_info(AreaTable)")}
        sel_parent = "ParentAreaID" if "ParentAreaID" in area_cols else "0 AS ParentAreaID"
        sel_expl = "ExplorationLevel" if "ExplorationLevel" in area_cols else "0 AS ExplorationLevel"
        ctx["area_rows"] = {
            int(r["ID"]): {
                "parent_id": int(r["ParentAreaID"] or 0),
                "exploration_level": int(r["ExplorationLevel"] if r["ExplorationLevel"] is not None else 0),
            }
            for r in table_rows(conn, f"SELECT ID, {sel_parent}, {sel_expl} FROM AreaTable")
        }
        ctx["sort_names"] = {}
        if _has_table(conn, "QuestSort"):
            ctx["sort_names"] = {r["ID"]: r["SortName_lang"] for r in table_rows(
                conn, "SELECT ID, SortName_lang FROM QuestSort WHERE SortName_lang IS NOT NULL")}
        ctx["client_item_sparse"] = {
            r["ID"]: r for r in table_rows(conn,
            "SELECT ID, Display_lang, OverallQualityID, ItemLevel, RequiredLevel,"
            " InventoryType, SellPrice, BuyPrice FROM ItemSparse")}
        ctx["client_item_icon"] = {
            r["ID"]: r["IconFileDataID"] for r in table_rows(
                conn, "SELECT ID, IconFileDataID FROM Item WHERE IconFileDataID IS NOT NULL")}
        ctx["client_creature_names"] = {
            r["ID"]: r["Name_lang"] for r in table_rows(
                conn, "SELECT ID, Name_lang FROM Creature WHERE Name_lang IS NOT NULL")}
        ctx["client_creature_levels"] = {}
        if _has_table(conn, "CreatureDifficulty"):
            for r in table_rows(conn, "SELECT ID, MinLevel, MaxLevel FROM CreatureDifficulty"):
                lo, hi = r.get("MinLevel"), r.get("MaxLevel")
                if lo and hi:
                    ctx["client_creature_levels"][r["ID"]] = (lo, hi)
        ctx["client_object_names"] = {}
        if _has_table(conn, "GameObjects"):
            ctx["client_object_names"] = {
                r["ID"]: r["Name_lang"] for r in table_rows(
                    conn, "SELECT ID, Name_lang FROM GameObjects WHERE Name_lang IS NOT NULL")}
        ctx["uimap_to_area"] = {}
        ctx["area_to_uimap"] = {}
        if _has_table(conn, "UiMapAssignment"):
            for r in table_rows(
                    conn, "SELECT UiMapID, AreaID FROM UiMapAssignment WHERE AreaID > 0 ORDER BY OrderIndex, ID"):
                ctx["uimap_to_area"].setdefault(r["UiMapID"], r["AreaID"])
                ctx["area_to_uimap"].setdefault(r["AreaID"], r["UiMapID"])
        pins["client"] = _pin(in_paths["client"], builds[LAYER_CLIENT],
                              meta.get("exported_at"), count_tables(conn))
    else:
        ctx.update(area_names={}, area_rows={}, sort_names={}, client_item_sparse={},
                   client_item_icon={}, client_creature_names={},
                   client_creature_levels={}, client_object_names={},
                   uimap_to_area={}, area_to_uimap={})
        builds[LAYER_CLIENT] = None
        pins["client"] = _pin(None, None, None, {})

    # --- QuestieDB v2 layer -------------------------------------------------
    conn = conns["questie"]
    if conn is not None:
        meta = _meta_map(conn)
        builds[LAYER_QUESTIE] = meta.get("target_build")
        ctx["questie_quests"] = {r["id"]: r for r in table_rows(conn,
            "SELECT id, title, level, zone, objective_text, description, starts,"
            " ends, giver_npcs, finisher_npcs, reputation_reward FROM quests")}
        ctx["questie_npcs"] = {r["id"]: r for r in table_rows(
            conn, "SELECT id, name, zone, spawns, level FROM npcs")}
        ctx["questie_objects"] = {r["id"]: r for r in table_rows(
            conn, "SELECT id, name, zone, spawns, quest_ids FROM objects")}
        ctx["questie_items"] = {r["id"]: r for r in table_rows(
            conn, "SELECT id, name FROM items")}
        rewards: dict[int, list[dict[str, Any]]] = defaultdict(list)
        for r in table_rows(conn, "SELECT quest_id, item_id FROM quest_rewards"):
            rewards[r["quest_id"]].append(
                {"kind": "item", "id": r["item_id"], "count": None})
        ctx["questie_rewards"] = {k: sorted(v, key=lambda d: d["id"]) for k, v in rewards.items()}
        pins["questie"] = _pin(in_paths["questie"], builds[LAYER_QUESTIE],
                                meta.get("retrieved_at"), count_tables(conn))
    else:
        ctx.update(questie_quests={}, questie_npcs={}, questie_objects={},
                   questie_items={}, questie_rewards={})
        builds[LAYER_QUESTIE] = None
        pins["questie"] = _pin(None, None, None, {})

    # --- Polestar layer -----------------------------------------------------
    conn = conns["polestar"]
    ctx["polestar_present"] = conn is not None
    if conn is not None:
        meta = _meta_map(conn)
        builds[LAYER_POLESTAR] = meta.get("target_build")
        ctx["polestar_quests"] = {r["id"]: r for r in table_rows(conn,
            "SELECT id, title, level, min_level, races, classes, side, type,"
            " zone_area, money_copper FROM quest")}
        ctx["polestar_npcs"] = {r["id"]: r for r in table_rows(
            conn, "SELECT id, name, subname, level_min, level_max FROM npc")}
        ctx["polestar_objects"] = {r["id"]: r for r in table_rows(
            conn, "SELECT id, name, type FROM object")}
        ctx["polestar_items"] = {r["id"]: r for r in table_rows(
            conn, "SELECT id, name FROM item")}
        links: dict[tuple[str, int], list[dict[str, Any]]] = defaultdict(list)
        obj_links: dict[int, set[int]] = defaultdict(set)
        for table, kind_col in (("quest_start", "quest_start"), ("quest_end", "quest_end")):
            for r in table_rows(conn, f"SELECT quest, kind, id FROM {table}"):
                links[(kind_col, r["quest"])].append({"kind": r["kind"], "id": r["id"]})
                if r["kind"] == "object":
                    obj_links[r["id"]].add(r["quest"])
        ctx["polestar_links"] = {
            k: sorted(v, key=lambda d: (d["kind"], d["id"])) for k, v in links.items()}
        ctx["polestar_object_links"] = {k: sorted(v) for k, v in obj_links.items()}
        objectives: dict[int, list[dict[str, Any]]] = defaultdict(list)
        for r in table_rows(conn,
                "SELECT quest, n, kind, target, count FROM quest_objective ORDER BY quest, n"):
            objectives[r["quest"]].append(
                {"n": r["n"], "kind": r["kind"], "target": r["target"], "count": r["count"]})
        ctx["polestar_objectives"] = dict(objectives)
        prereq: dict[int, list[dict[str, Any]]] = defaultdict(list)
        for r in table_rows(conn,
                "SELECT quest, pre, mode, breadcrumb FROM quest_prereq ORDER BY quest, pre"):
            prereq[r["quest"]].append(
                {"quest": r["pre"], "mode": r["mode"], "breadcrumb": bool(r["breadcrumb"])})
        ctx["polestar_prereq"] = dict(prereq)
        rewards_p: dict[int, list[dict[str, Any]]] = defaultdict(list)
        rep: dict[int, dict[int, int]] = defaultdict(dict)
        for r in table_rows(conn, "SELECT quest, kind, id, count FROM quest_reward"):
            if r["kind"] == "rep":
                rep[r["quest"]][r["id"]] = r["count"]
            else:
                rewards_p[r["quest"]].append(
                    {"kind": r["kind"], "id": r["id"], "count": r["count"]})
        ctx["polestar_rewards"] = {
            k: sorted(v, key=lambda d: (d["kind"], d["id"])) for k, v in rewards_p.items()}
        ctx["polestar_rep"] = dict(rep)
        spawns: dict[tuple[str, int], list[dict[str, Any]]] = defaultdict(list)
        for r in table_rows(conn, "SELECT kind, id, map, x, y, z FROM spawn"):
            kind = "npc" if r["kind"] == "npc" else "object" if r["kind"] == "object" else None
            if kind:
                spawns[(kind, r["id"])].append(
                    {"map": r["map"], "x": r["x"], "y": r["y"], "z": r["z"]})
        ctx["polestar_spawns"] = {
            k: sorted(v, key=lambda d: (d["map"], d["x"], d["y"])) for k, v in spawns.items()}
        ctx["polestar_item_sources"] = [
            (r["item"], r["kind"], r["id"], r["chance"])
            for r in table_rows(conn, "SELECT item, kind, id, chance FROM item_source")
        ] if _has_table(conn, "item_source") else []
        pins["polestar"] = _pin(in_paths["polestar"], builds[LAYER_POLESTAR],
                                 meta.get("retrieved_at"), count_tables(conn))
    else:
        ctx.update(polestar_quests={}, polestar_npcs={}, polestar_objects={},
                   polestar_items={}, polestar_links={}, polestar_object_links={},
                   polestar_objectives={}, polestar_prereq={}, polestar_rewards={},
                   polestar_rep={}, polestar_spawns={}, polestar_item_sources=[])
        builds[LAYER_POLESTAR] = None
        pins["polestar"] = _pin(None, None, None, {})

    # --- EG Link layer ------------------------------------------------------
    conn = conns["eglink"]
    if conn is not None:
        meta = _meta_map(conn)
        builds[LAYER_EGLINK] = meta.get("target_build")
        ctx["eglink_quests"] = {r["quest_id"]: r for r in table_rows(conn,
            "SELECT quest_id, title, level, min_level, quest_type, race_mask,"
            " zone_area_id, description, objectives_text, objectives_json,"
            " rewards_json FROM quests")}
        ctx["eglink_creatures"] = {r["creature_id"]: r for r in table_rows(
            conn, "SELECT creature_id, name FROM creature_details")}
        ctx["eglink_objects"] = {r["object_id"]: r for r in table_rows(
            conn, "SELECT object_id, name, type FROM object_details")}
        ctx["eglink_npcs"] = {r["id"]: r for r in table_rows(
            conn, "SELECT id, name, levels_json FROM npcs")} if _has_table(conn, "npcs") else {}
        ctx["eglink_loot_sources"] = table_rows(
            conn, "SELECT source_key, kind, source_id, windows, items_json, sources FROM loot_sources ORDER BY source_key"
        ) if _has_table(conn, "loot_sources") else []
        ctx["eglink_vendors"] = table_rows(
            conn, "SELECT npc_id, name, repairs, visits, last_seen, positions_json, entries_json, sources FROM vendors ORDER BY npc_id"
        ) if _has_table(conn, "vendors") else []
        ctx["eglink_trainers"] = table_rows(
            conn, "SELECT npc_id, name, trainer_type, tradeskill, last_seen, positions_json, services_json, sources FROM trainers ORDER BY npc_id"
        ) if _has_table(conn, "trainers") else []
        pins["eglink"] = _pin(in_paths["eglink"], builds[LAYER_EGLINK],
                               meta.get("retrieved_at"), count_tables(conn))
    else:
        ctx.update(eglink_quests={}, eglink_creatures={}, eglink_objects={}, eglink_npcs={},
                   eglink_loot_sources=[], eglink_vendors=[], eglink_trainers=[])
        builds[LAYER_EGLINK] = None
        pins["eglink"] = _pin(None, None, None, {})

    # --- annot:cjber layer --------------------------------------------------
    conn = conns["annot"]
    if conn is not None:
        meta = _meta_map(conn)
        builds[LAYER_ANNOT] = meta.get("source_build")
        ctx["annot_zone_levels"] = table_rows(conn, "SELECT * FROM zone_levels")
        ctx["annot_class_trainers"] = table_rows(conn, "SELECT * FROM class_trainers")
        ctx["annot_class_spells"] = table_rows(conn, "SELECT * FROM class_spells")
        ctx["annot_trainer_fees"] = table_rows(conn, "SELECT * FROM trainer_fees")
        ctx["annot_trainer_ranks"] = table_rows(conn, "SELECT * FROM trainer_ranks")
        ctx["annot_trainer_abilities"] = table_rows(conn, "SELECT * FROM trainer_abilities")
        ctx["annot_trainer_levels"] = table_rows(conn, "SELECT * FROM trainer_levels")
        ctx["annot_trainer_sets"] = table_rows(conn, "SELECT * FROM trainer_sets")
        ctx["annot_recipe_trainer_sets"] = table_rows(conn, "SELECT * FROM recipe_trainer_sets")
        ctx["annot_rank_quests"] = table_rows(conn, "SELECT * FROM rank_quests") if _has_table(conn, "rank_quests") else []
        pins["annot"] = _pin(in_paths["annot"], builds[LAYER_ANNOT],
                             meta.get("retrieved_at"), count_tables(conn))
    else:
        ctx.update(
            annot_zone_levels=[], annot_class_trainers=[], annot_class_spells=[],
            annot_trainer_fees=[], annot_trainer_ranks=[], annot_trainer_abilities=[],
            annot_trainer_levels=[], annot_trainer_sets=[], annot_recipe_trainer_sets=[],
            annot_rank_quests=[],
        )
        builds[LAYER_ANNOT] = None
        pins["annot"] = _pin(None, None, None, {})

    # --- Blizzard API layer (reserved tier; contributes no v1 fields) -------
    conn = conns["api"]
    builds[LAYER_API] = None
    if conn is not None:
        meta = _meta_map(conn)
        builds[LAYER_API] = meta.get("build")
        endpoints = {r[0]: r[1] for r in conn.execute(
            "SELECT endpoint, count(*) FROM entities GROUP BY endpoint")}
        pin = _pin(in_paths["api"], builds[LAYER_API], meta.get("retrieved_at"),
                   count_tables(conn))
        pin["endpoints"] = dict(sorted(endpoints.items()))
        pins["api"] = pin
    else:
        pins["api"] = _pin(None, None, None, {})

    ctx["builds"] = builds
    return ctx, pins


def _has_table(conn: sqlite3.Connection, name: str) -> bool:
    return conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (name,)
    ).fetchone() is not None


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def add_parser(sub: argparse._SubParsersAction) -> None:
    parser = sub.add_parser(
        "oracle", help="build the private oracle sqlite (ORACLE.md rules v1.3)")
    nested = parser.add_subparsers(dest="oracle_command", required=True)
    build = nested.add_parser(
        "build", help="merge the pinned layers into one oracle sqlite")
    build.add_argument("--client", help="client export SQLite (tier 0)")
    build.add_argument("--questie", help="world:questie v2 SQLite")
    build.add_argument("--polestar", help="world:polestar SQLite")
    build.add_argument("--eglink", help="world:eglink SQLite")
    build.add_argument("--api", help="optional world:blizzardapi SQLite (tier 0, reserved)")
    build.add_argument("--rare", help="optional rare-annotation SQLite (community:foreverdb; adds npcs.rare_status/rare_src/rare_build)")
    build.add_argument("--annot", help="optional annot:cjber SQLite (trainer annotations + zone level ranges)")
    build.add_argument("--out", required=True, help="private oracle SQLite to write")
    build.add_argument("--generated-at",
                       help="generated_at stamp for oracle_meta "
                            "(default: latest input retrieved_at pin, else 'unknown')")


def _default_generated_at(paths: dict[str, Path | None]) -> str:
    stamps: list[str] = []
    for path in paths.values():
        if path is None or not path.is_file():
            continue
        try:
            conn = _ro(path)
            try:
                if _has_table(conn, "import_meta"):
                    for (value,) in conn.execute(
                            "SELECT value FROM import_meta WHERE key='retrieved_at'"):
                        if value:
                            stamps.append(value)
                if _has_table(conn, "_meta"):
                    for (value,) in conn.execute(
                            "SELECT value FROM _meta WHERE key='exported_at'"):
                        if value:
                            stamps.append(value)
            finally:
                conn.close()
        except sqlite3.Error:
            continue
    return max(stamps) if stamps else "unknown"
