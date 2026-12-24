"""Deterministic ask-engine spike: item/spell facts, comparisons, and ranks.

No LLM, no freeform generation. The parser is deliberately small and rule-based;
entity resolution returns candidates rather than guessing. Missing data is explicit.
"""

from __future__ import annotations

import copy
import json
import re
import sqlite3
from typing import Any

from . import held_drops, schema, zone_levels_surface
from .zone_map import (_art_geometry, _flight_area_ids, _flight_pins,
                       _norm_area_name, _rare_commit, resolve_zone,
                       world_source_label, world_to_uimap_pct)

ITEM_FIELDS = {
    "name": r"\bname\b",
    "item_level": r"\bitem\s+level\b|\bilvl\b|\bitemlevel\b",
    "required_level": r"\brequired\s+level\b|\breq(?:uired)?\s+level\b",
    "quality_id": r"\bquality(?:\s+id)?\b",
    "inventory_type": r"\binventory\s+type\b|\btype\b",
    "class_id": r"\bclass\b",
    "subclass_id": r"\bsubclass\b",
    "material": r"\bmaterial\b",
    "icon_id": r"\bicon\b",
    "description": r"\bdescription\b|\bdetails\b|\bflavor\b",
}

SPELL_FIELDS = {
    "name": r"\bname\b",
    "subtext": r"\bsubtext\b|\bsub-?text\b",
    "description": r"\bdescription\b|\bdetails\b|\beffects?\b",
    "aura_description": r"\baura(?:\s+description)?\b",
    "power_cost": r"\b(?:mana|rage|energy|focus|power)?\s*cost\b|\bhow\s+much\s+(?:mana|rage|energy|focus|power)\b",
}

DEFAULT_ITEM_FIELDS = ("name", "item_level", "quality_id", "required_level")
DEFAULT_SPELL_ABOUT_FIELDS = ("name", "subtext", "description", "aura_description")
DEFAULT_SPELL_DO_FIELDS = ("description", "aura_description")
DEFAULT_COMPARE_FIELDS = (
    "name",
    "item_level",
    "quality_id",
    "required_level",
    "inventory_type",
)
DEFAULT_SPELL_COMPARE_FIELDS = ("name", "subtext", "description", "aura_description")

_ITEM_ID_RE = re.compile(r"\bitem\s*(?:#)?(\d+)\b", re.IGNORECASE)
_SPELL_ID_RE = re.compile(r"\bspell\s*(?:#)?(\d+)\b", re.IGNORECASE)
# A fragment that is nothing but an ID ("19019", "item 19019", "#19019").
_BARE_ID_RE = re.compile(r"^(?:item\s+|spell\s+)?#?(\d+)$", re.IGNORECASE)

# Client ItemQuality enum vocabulary. The export carries only the numeric
# OverallQualityID; these labels are the client's own enum names, never a value
# the export does not hold, and an unknown id stays numeric.
QUALITY_NAMES = {
    0: "poor",
    1: "common",
    2: "uncommon",
    3: "rare",
    4: "epic",
    5: "legendary",
    6: "artifact",
    7: "heirloom",
}

_DEPRECATED_RE = re.compile(r"\bdeprecated\b", re.IGNORECASE)


def quality_name(value: Any) -> str | None:
    """Client enum name for an OverallQualityID, or None when unknown."""
    if isinstance(value, bool) or not isinstance(value, int):
        return None
    return QUALITY_NAMES.get(value)


def is_deprecated_name(name: str | None) -> bool:
    """True when a record's own name marks it DEPRECATED (superseded data)."""
    return bool(name) and bool(_DEPRECATED_RE.search(name))


def _bare_id(text: str) -> int | None:
    match = _BARE_ID_RE.match(text.strip().rstrip(".?"))
    return int(match.group(1)) if match else None


def _escape_like(value: str) -> str:
    return value.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_")


def _like_pattern(value: str) -> str:
    return f"%{_escape_like(value)}%"


def _ids(query: str, kind: str) -> list[int]:
    pattern = _ITEM_ID_RE if kind == "item" else _SPELL_ID_RE
    return [int(match.group(1)) for match in pattern.finditer(query)]


def _name_fragment(query: str) -> str:
    text = query.strip().rstrip("?.")
    lowered = text.lower()
    prefixes = (
        "what does ",
        "what is ",
        "what are ",
        "tell me about ",
        "tell me about the ",
        "about ",
    )
    for prefix in prefixes:
        if lowered.startswith(prefix):
            text = text[len(prefix) :]
            break
    how_much = re.sub(
        r"^how\s+much\s+(?:mana|rage|energy|focus|power)\s+(?:does|do)\s+",
        "",
        text,
        flags=re.IGNORECASE,
    )
    if how_much != text:
        text = re.sub(r"\s+cost$", "", how_much, flags=re.IGNORECASE)
    text = re.sub(r"\s+(?:do|does|doing|please)$", "", text, flags=re.IGNORECASE)
    if " of " in text:
        text = text.rsplit(" of ", 1)[1]
    if " about " in text:
        text = text.rsplit(" about ", 1)[1]
    text = re.sub(r"^(?:the|item|items|spell|spells)\s+", "", text, flags=re.IGNORECASE)
    return text.strip(" ?.")


def _search_items(conn: sqlite3.Connection, text: str) -> list[dict[str, Any]]:
    rows = conn.execute(
        """
        SELECT i.ID, s.Display_lang AS name
        FROM Item i
        JOIN ItemSparse s ON s.ID = i.ID
        WHERE s.Display_lang LIKE ? ESCAPE '\\'
        ORDER BY i.ID
        """,
        (_like_pattern(text),),
    ).fetchall()
    return [{"id": row["ID"], "name": row["name"], "source": "name"} for row in rows]


def _search_spells(conn: sqlite3.Connection, text: str) -> list[dict[str, Any]]:
    rows = conn.execute(
        """
        SELECT s.ID, n.Name_lang AS name
        FROM Spell s
        JOIN SpellName n ON n.ID = s.ID
        WHERE n.Name_lang LIKE ? ESCAPE '\\'
        ORDER BY s.ID
        """,
        (_like_pattern(text),),
    ).fetchall()
    return [{"id": row["ID"], "name": row["name"], "source": "name"} for row in rows]


def _candidate_records(conn: sqlite3.Connection, kind: str, candidates: list[dict[str, Any]]) -> list[dict[str, Any]]:
    records = []
    for candidate in candidates:
        rec = schema.item(conn, candidate["id"]) if kind == "item" else schema.spell(conn, candidate["id"])
        if rec["availability"] != "not_available":
            records.append(rec)
    # A DEPRECATED name marks a superseded row. Demote (never drop) it so the
    # live record is the first thing a client renders; everything else keeps
    # the resolver's order (stable sort).
    records.sort(key=lambda rec: is_deprecated_name((rec.get("fields") or {}).get("name")))
    return records


_MAX_EDIT_DISTANCE = 2
_MIN_TYPED_FRAGMENT_LENGTH = 6
_PARENTHETICAL_QUALIFIER_RE = re.compile(r"\s*\([^()]*\)\s*$")

# Trailing field phrases that can follow a bare leading entity ("<name> item
# level?"). Only used as a fallback when the literal string has no match, and
# only the name part is ever resolved.
_ITEM_FIELD_TAIL_RE = re.compile(
    r"^(?P<name>.+?)\s+(?P<field>"
    r"item\s+level|ilvl|itemlevel|required\s+level|req(?:uired)?\s+level|"
    r"quality(?:\s+id)?|inventory\s+type|class(?:\s+id)?|subclass(?:\s+id)?|"
    r"material|icon(?:\s+id)?|description|details|flavor|name|stats?|type"
    r")$",
    re.IGNORECASE,
)
_SPELL_FIELD_TAIL_RE = re.compile(
    r"^(?P<name>.+?)\s+(?P<field>"
    r"description|details|effects?|aura(?:\s+description)?|subtext|name|"
    r"(?:mana|rage|energy|focus|power)?\s*cost"
    r")$",
    re.IGNORECASE,
)

_ITEM_NAME_SQL = (
    "SELECT i.ID AS id, s.Display_lang AS name FROM Item i "
    "JOIN ItemSparse s ON s.ID = i.ID WHERE s.Display_lang IS NOT NULL"
)
_SPELL_NAME_SQL = (
    "SELECT s.ID AS id, n.Name_lang AS name FROM Spell s "
    "JOIN SpellName n ON n.ID = s.ID WHERE n.Name_lang IS NOT NULL"
)
# id, comparison key, display name, per kind. Cached per database file and
# kind; the export is read-only and ask never writes it, and the cached row
# counts detect a swapped or rewritten file.
_NAME_INDEX_CACHE: dict[
    tuple[str, int, int, str], list[tuple[int, str, str]]
] = {}


def _name_index(
    conn: sqlite3.Connection, kind: str
) -> list[tuple[int, str, str]]:
    """id/key/name list for one entity type, built lazily on first fuzzy use."""
    paths = [row["file"] for row in conn.execute("PRAGMA database_list") if row["file"]]
    item_count = conn.execute("SELECT COUNT(*) FROM ItemSparse").fetchone()[0]
    spell_count = conn.execute("SELECT COUNT(*) FROM SpellName").fetchone()[0]
    # File databases share an index; in-memory connections are their own key.
    location = sorted(paths)[0] if paths else f"conn:{id(conn)}"
    key = (location, item_count, spell_count, kind)
    cached = _NAME_INDEX_CACHE.get(key)
    if cached is not None:
        return cached
    sql = _ITEM_NAME_SQL if kind == "item" else _SPELL_NAME_SQL
    index = [(row["id"], _name_key(row["name"]), row["name"]) for row in conn.execute(sql)]
    _NAME_INDEX_CACHE[key] = index
    return index


def _name_key(text: str) -> str:
    """Lowercase comparison key with trailing parenthetical qualifiers removed.

    Annotations such as "(TEST)" are presentation labels, not part of the name a
    user types; stripping them from the end keeps a typo from being compared
    against an annotated name.
    """
    key = text.strip().lower()
    if "(" not in key:
        return key
    while True:
        stripped = _PARENTHETICAL_QUALIFIER_RE.sub("", key).strip()
        if stripped == key:
            return key
        key = stripped


def _edit_distance_within(a: str, b: str, max_distance: int) -> int:
    """Levenshtein distance capped at max_distance + 1.

    Banded with a per-row minimum: once no cell in a row can recover below the
    budget the true distance is known to exceed it, so the scan stops. The
    capped value means "too far", never a real distance.
    """
    if a == b:
        return 0
    if len(a) < len(b):
        a, b = b, a
    if len(a) - len(b) > max_distance:
        return max_distance + 1
    previous = list(range(len(b) + 1))
    for i, char_a in enumerate(a, 1):
        current = [i]
        row_min = i
        for j, char_b in enumerate(b, 1):
            value = min(
                previous[j] + 1,
                current[j - 1] + 1,
                previous[j - 1] + (char_a != char_b),
            )
            current.append(value)
            if value < row_min:
                row_min = value
        if row_min > max_distance:
            return max_distance + 1
        previous = current
    return previous[-1]


def _fuzzy_lookup(
    conn: sqlite3.Connection, kind: str, fragment: str
) -> tuple[str, list[dict[str, Any]], str | None]:
    """Best typo-corrected name within the edit budget.

    Returns ("ok", [], corrected_name) when exactly one distinct database name
    is within budget, ("ambiguous", tied_candidates, None) when several distinct
    names tie at the best distance, and ("none", [], None) when nothing is close
    enough. The caller re-runs the normal resolver on corrected_name, so a
    correction is never the answer by itself.
    """
    names = _name_index(conn, kind)
    key = _name_key(fragment)
    best_distance: int | None = None
    best: list[tuple[int, str, str]] = []
    for ident, name_key, name in names:
        # Cheap length gate before the banded scan: an edit budget of 2 cannot
        # bridge a longer length difference, and most names fail it.
        if abs(len(key) - len(name_key)) > _MAX_EDIT_DISTANCE:
            continue
        distance = _edit_distance_within(key, name_key, _MAX_EDIT_DISTANCE)
        if distance > _MAX_EDIT_DISTANCE:
            continue
        if best_distance is None or distance < best_distance:
            best_distance = distance
            best = [(ident, name_key, name)]
        elif distance == best_distance:
            best.append((ident, name_key, name))
    if best_distance is None:
        return "none", [], None
    distinct_names = {name.casefold() for _ident, _key, name in best}
    if len(distinct_names) > 1:
        candidates = _candidate_records(
            conn, kind, [{"id": i, "name": n, "source": "name"} for i, _k, n in best]
        )
        return "ambiguous", candidates, None
    return "ok", [], best[0][2]


_MAX_SUGGESTIONS = 3

# Natural acquisition phrasings ("how do I get X?") carry no field cue the
# resolver understands, so the whole sentence misses. The entity tail is
# recoverable for *suggestions only*: a miss may offer links, never an answer.
_NATURAL_GET_PREFIX_RE = re.compile(
    r"^(?:how\s+(?:do|can|would)\s+i\s+(?:get|obtain|find|acquire)"
    r"|how\s+to\s+(?:get|obtain|find|acquire)"
    r"|where\s+(?:do|can|would)\s+i\s+(?:get|obtain|find)"
    r"|where\s+to\s+(?:get|find))\s+(?:the\s+|a\s+|an\s+)?",
    re.IGNORECASE,
)


def _suggestion_fragment(query: str) -> str:
    text = query.strip().rstrip("?.")
    stripped = _NATURAL_GET_PREFIX_RE.sub("", text, count=1).strip()
    return _name_fragment(stripped if stripped != text else text)


def _suggestion_records(
    conn: sqlite3.Connection, kind: str, hits: list[dict[str, Any]]
) -> list[dict[str, Any]]:
    """Available, non-DEPRECATED records for ``hits`` as id+name+kind rows."""
    records = _candidate_records(conn, kind, hits)
    rows = [
        {"kind": kind, "id": rec["id"], "name": rec["fields"].get("name")}
        for rec in records
        if rec["fields"].get("name") and not is_deprecated_name(rec["fields"].get("name"))
    ]
    rows.sort(key=lambda row: row["id"])
    return rows


def _kind_suggestion(
    conn: sqlite3.Connection, kind: str, fragment: str
) -> tuple[str, list[dict[str, Any]]]:
    """One kind's suggestion candidate: ("ok", rows), ("tied", []), or ("none", []).

    The primary path is the existing bounded Levenshtein fallback: a unique
    distinct name within budget 2 (a tie between distinct names is "tied" and
    yields nothing). Only when no full name is within budget does the existing
    substring resolver run, for partial names such as "Thunderfury" — and even
    then only when every hit carries the same single distinct name.
    """
    search = _search_items if kind == "item" else _search_spells
    if len(fragment) >= _MIN_TYPED_FRAGMENT_LENGTH:
        status, _candidates, corrected = _fuzzy_lookup(conn, kind, fragment)
        if status == "ambiguous":
            return "tied", []
        if corrected is not None:
            hits = [
                hit
                for hit in search(conn, corrected)
                if (hit.get("name") or "").casefold() == corrected.casefold()
            ]
            rows = _suggestion_records(conn, kind, hits)
            if rows:
                return "ok", rows
    if len(fragment) >= 3:
        rows = _suggestion_records(conn, kind, search(conn, fragment))
        distinct = {row["name"].casefold() for row in rows}
        if len(distinct) == 1:
            return "ok", rows
        if len(distinct) > 1:
            return "tied", []
    return "none", []


def _suggestions(conn: sqlite3.Connection, query: str, kind: str) -> list[dict[str, Any]]:
    """Bounded tappable suggestions for a miss; never an answer, never a guess.

    Returns at most ``_MAX_SUGGESTIONS`` rows (id+name+kind only) when the
    dispatched kind yields exactly one distinct name within budget. The other
    kind is consulted only on a clean miss there (an untyped name may belong to
    a spell); a tie in either consulted kind returns ``[]`` outright. A bare ID
    miss or an unknown term also returns ``[]``. Callers attach this to
    ``not_found`` responses only; it never commits a session entity.
    """
    fragment = _suggestion_fragment(query)
    if not fragment or _bare_id(fragment) is not None:
        return []
    other = "spell" if kind == "item" else "item"
    for candidate_kind in (kind, other):
        status, rows = _kind_suggestion(conn, candidate_kind, fragment)
        if status == "tied":
            return []
        if status == "ok" and rows:
            return rows[:_MAX_SUGGESTIONS]
    return []


def _split_leading_field(fragment: str, kind: str) -> str | None:
    """Split "<entity> <field>" into the entity when the field trails the name.

    Returns None when the fragment does not end in a known field phrase for the
    entity type, or when what remains is too short to be a name. A numeric
    remainder is an ID ("19019 item level"), so it is not length-gated.
    """
    pattern = _ITEM_FIELD_TAIL_RE if kind == "item" else _SPELL_FIELD_TAIL_RE
    match = pattern.match(fragment.strip())
    if match is None:
        return None
    name = match.group("name").strip(" ?.")
    if len(name) < 4 and not name.isdigit():
        return None
    return name


def _resolve_fragment(conn: sqlite3.Connection, kind: str, fragment: str) -> dict[str, Any]:
    """Run the existing LIKE resolver for one fragment, with no fallbacks."""
    search = _search_items(conn, fragment) if kind == "item" else _search_spells(conn, fragment)
    if len(search) == 1:
        rec = schema.item(conn, search[0]["id"]) if kind == "item" else schema.spell(conn, search[0]["id"])
        if rec["availability"] == "not_available":
            return {"status": "not_found", "reason": f"{kind}_not_found"}
        return {"status": "ok", "record": rec}
    if len(search) > 1:
        return {"status": "ambiguous", "candidates": _candidate_records(conn, kind, search)}
    return {"status": "not_found", "reason": f"{kind}_not_found"}


def _resolve_id(conn: sqlite3.Connection, kind: str, ident: int) -> dict[str, Any]:
    rec = schema.item(conn, ident) if kind == "item" else schema.spell(conn, ident)
    if rec["availability"] == "not_available":
        return {"status": "not_found", "reason": f"{kind}_{ident}_not_found"}
    return {"status": "ok", "record": rec}


_SPELL_RANK_SUFFIX_RE = re.compile(
    r"^(?P<name>.+?)\s*(?:\(\s*rank\s*(?P<paren>\d+)\s*\)|\brank\s+(?P<word>\d+)|\br(?P<short>\d+))\s*$",
    re.IGNORECASE,
)
_SPELL_RANK_PREFIX_RE = re.compile(
    r"^rank\s+(?P<rank>\d+)\s+(?:of\s+)?(?P<name>.+?)\s*$",
    re.IGNORECASE,
)
_SPELL_RANK_ONLY_RE = re.compile(
    r"^(?:rank\s*|r)(?P<rank>\d+)$",
    re.IGNORECASE,
)


def _parse_spell_rank(fragment: str) -> tuple[str, int] | None:
    """Parse ``<name> rank N``, ``<name> (Rank N)``, ``<name> R<N>``, or ``rank N <name>``."""
    cleaned = fragment.strip(" ?.")
    if not cleaned:
        return None
    m = _SPELL_RANK_SUFFIX_RE.match(cleaned)
    if m:
        rank_str = m.group("paren") or m.group("word") or m.group("short")
        rank_num = int(rank_str)
        name = re.sub(r"\s+", " ", m.group("name")).strip(" -:")
        if name and rank_num >= 1:
            return (name, rank_num)
    m = _SPELL_RANK_PREFIX_RE.match(cleaned)
    if m:
        rank_num = int(m.group("rank"))
        name = re.sub(r"\s+", " ", m.group("name")).strip(" -:")
        if name and rank_num >= 1:
            return (name, rank_num)
    return None


def _resolve_spell_named_rank(
    conn: sqlite3.Connection, base_name: str, rank_num: int
) -> dict[str, Any]:
    """Resolve exact ``SpellName.Name_lang`` + ``Spell.NameSubtext_lang`` ('Rank N')."""
    subtext = f"Rank {rank_num}"
    rows = conn.execute(
        """
        SELECT s.ID, n.Name_lang AS name
        FROM Spell s
        JOIN SpellName n ON n.ID = s.ID
        WHERE LOWER(TRIM(n.Name_lang)) = LOWER(TRIM(?))
          AND LOWER(TRIM(COALESCE(s.NameSubtext_lang, ''))) = LOWER(?)
        ORDER BY s.ID
        """,
        (base_name, subtext),
    ).fetchall()
    if len(rows) == 1:
        rec = schema.spell(conn, rows[0]["ID"])
        if rec["availability"] == "not_available":
            return {"status": "not_found", "reason": "spell_not_found"}
        return {"status": "ok", "record": rec}
    if len(rows) > 1:
        return {
            "status": "ambiguous",
            "candidates": _candidate_records(
                conn, "spell", [{"id": row["ID"]} for row in rows]
            ),
        }
    return {"status": "not_found", "reason": "spell_not_found"}


def _resolve_one(
    conn: sqlite3.Connection, kind: str, query: str
) -> dict[str, Any]:
    ids = _ids(query, kind)
    if len(ids) > 1:
        records = _candidate_records(conn, kind, [{"id": ident} for ident in ids])
        return {"status": "ambiguous", "candidates": records}
    if len(ids) == 1:
        return _resolve_id(conn, kind, ids[0])

    fragment = _name_fragment(query)
    if not fragment:
        return {"status": "not_found", "reason": "entity_not_parsed"}

    # A bare numeric entity ("what is the item level of 19019"): in an ID-keyed
    # database an all-digits fragment is the ID, not a name.
    bare = _bare_id(fragment)
    if bare is not None:
        return _resolve_id(conn, kind, bare)

    if kind == "spell":
        parsed_rank = _parse_spell_rank(fragment)
        if parsed_rank is not None:
            return _resolve_spell_named_rank(conn, parsed_rank[0], parsed_rank[1])

    resolved = _resolve_fragment(conn, kind, fragment)
    if resolved["status"] != "not_found":
        return resolved

    # "<entity> <field>" with no cue: the trailing field words are not part of
    # the name. Retried only after the literal string missed, and only a unique
    # entity is accepted; ambiguity is reported, never resolved by preference.
    leading = _split_leading_field(fragment, kind)
    if leading is not None and leading != fragment:
        if kind == "spell":
            parsed_rank = _parse_spell_rank(leading)
            if parsed_rank is not None:
                return _resolve_spell_named_rank(conn, parsed_rank[0], parsed_rank[1])
        bare = _bare_id(leading)
        resolved = (
            _resolve_id(conn, kind, bare)
            if bare is not None
            else _resolve_fragment(conn, kind, leading)
        )
        if resolved["status"] != "not_found":
            return resolved

    # Typo tolerance: nothing within LIKE reach. The correction is a hypothesis
    # only; the resolver re-run must still yield exactly one entity, and a tie
    # between distinct names is reported as ambiguous with those candidates.
    if len(fragment) >= _MIN_TYPED_FRAGMENT_LENGTH:
        status, candidates, corrected = _fuzzy_lookup(conn, kind, fragment)
        if status == "ambiguous":
            return {"status": "ambiguous", "candidates": candidates}
        if corrected is not None:
            resolved = _resolve_fragment(conn, kind, corrected)
            if resolved["status"] != "not_found":
                return resolved
    return {"status": "not_found", "reason": f"{kind}_not_found"}


def _select_fields(query: str, kind: str) -> tuple[str, ...]:
    lowered = query.lower()
    table = ITEM_FIELDS if kind == "item" else SPELL_FIELDS
    selected = []
    for field, pattern in table.items():
        if re.search(pattern, lowered, flags=re.IGNORECASE):
            selected.append(field)
    if kind == "spell":
        if re.search(r"\bdoes\b.*\bdo\b|\bwhat does\b", lowered) and not re.search(
            r"\b(?:tell|describe|about)\b", lowered
        ):
            return DEFAULT_SPELL_DO_FIELDS
        if not selected:
            return DEFAULT_SPELL_ABOUT_FIELDS
    else:
        if not selected:
            return DEFAULT_ITEM_FIELDS
    # Preserve a stable order rather than dict order.
    order = tuple(table)
    return tuple(field for field in order if field in selected)


def _values(rec: dict[str, Any], fields: tuple[str, ...]) -> tuple[dict[str, Any], list[str]]:
    values = {field: rec["fields"].get(field) for field in fields}
    # schema.py treats NULL as missing and "" as an explicit no-text value.
    missing = [field for field in fields if rec["fields"].get(field) is None]
    return values, missing


def _empty_text(rec: dict[str, Any], fields: tuple[str, ...]) -> list[str]:
    return [
        field
        for field in fields
        if isinstance(rec["fields"].get(field), str) and not rec["fields"][field].strip()
    ]


# "$s1", "$27648s1" (cross-spell), and bare tokens ($d, $t, ...).
_PLACEHOLDER_RE = re.compile(r"\$(?:(\d+))?([A-Za-z])(\d+)|\$([A-Za-z])")

# One renderable unit: a whole ${...} arithmetic expression, or one plain
# token. The expression form must win so its inner tokens are evaluated as
# arithmetic, not string-replaced one by one.
_TEMPLATE_UNIT_RE = re.compile(r"\$\{[^}]*\}|\$(?:\d+)?[A-Za-z]\d+|\$[A-Za-z]")
_PLAIN_TOKEN_RE = re.compile(r"\$(?:(\d+))?([A-Za-z])(\d+)?\Z")


def _format_effect_number(number: float) -> str:
    return str(int(number)) if float(number).is_integer() else f"{number:g}"


def _spell_effect_entries(
    conn: sqlite3.Connection, spell_id: int
) -> tuple[bool, dict[int, list[tuple[Any, Any, Any, Any]]]]:
    """Effect rows for one spell grouped by slot.

    Returns ``(present, slots)`` where each entry is
    ``(EffectBasePointsF, EffectChainTargets, ScalingClass, DifficultyID)``
    (``None`` for a column the export does not carry). ``present`` is False
    when there is no usable SpellEffect table or the spell has no rows —
    the distinction the record page needs for "not in export".
    """
    try:
        cols = {r[1] for r in conn.execute("PRAGMA table_info(SpellEffect)")}
    except sqlite3.OperationalError:
        return False, {}
    if "EffectIndex" not in cols or "EffectBasePointsF" not in cols:
        return False, {}
    base = "EffectBasePointsF"
    chain = "EffectChainTargets" if "EffectChainTargets" in cols else "NULL"
    scaling = "ScalingClass" if "ScalingClass" in cols else "0"
    difficulty = "DifficultyID" if "DifficultyID" in cols else "NULL"
    try:
        rows = conn.execute(
            f"SELECT EffectIndex, {base}, {chain}, {scaling}, {difficulty} "
            "FROM SpellEffect WHERE SpellID = ?",
            (spell_id,),
        ).fetchall()
    except sqlite3.OperationalError:
        return False, {}
    slots: dict[int, list[tuple[Any, Any, Any, Any]]] = {}
    for row in rows:
        if row[0] is None:
            continue
        slots.setdefault(int(row[0]), []).append((row[1], row[2], row[3], row[4]))
    return bool(slots), slots


def _display_entries(
    entries: list[tuple[Any, Any, Any, Any]],
) -> list[tuple[Any, Any, Any, Any]]:
    """Rows at the display difficulty (0 = base/all), per ORACLE 6C+7B.

    When the export carries no DifficultyID every row counts as base, which
    keeps the pre-existing agreement rule intact for such exports.
    """
    shown = [e for e in entries if e[3] is None or int(e[3]) == 0]
    return shown


def _slot_resolution(
    present: bool,
    slots: dict[int, list[tuple[Any, Any, Any, Any]]],
    slot: int,
    column_pos: int,
    column_name: str,
    *,
    source_spell: int,
    via_spell: int | None = None,
    confidence: str = "high",
) -> dict[str, Any]:
    """Resolve one effect slot under the strict agreement rule.

    Agreement is required within display difficulty 0 only; a slot that
    exists solely at other difficulties is unresolved, never picked.
    """
    base: dict[str, Any] = {
        "status": "unresolved", "value": None, "number": None, "state": "",
        "slot": slot, "rows": 0, "column": column_name,
        "source_spell": source_spell, "via_spell": via_spell,
        "confidence": confidence, "sources": [],
    }
    if not present:
        return {**base, "state": "not-in-export"}
    entries = slots.get(slot)
    if not entries:
        return {**base, "state": "slot-absent"}
    shown = _display_entries(entries)
    if not shown:
        return {**base, "state": "ambiguous", "rows": len(entries)}
    values = {e[column_pos] for e in shown}
    if len(values) != 1:
        return {**base, "state": "ambiguous", "rows": len(shown)}
    if any(e[2] for e in shown):
        return {**base, "state": "scales", "rows": len(shown)}
    value = values.pop()
    if value is None:
        return {**base, "state": "not-in-export", "rows": len(shown)}
    number = float(value)
    return {
        **base, "status": "resolved", "value": _format_effect_number(number),
        "number": number, "state": "", "rows": len(shown),
        "sources": [{
            "source_spell": source_spell, "via_spell": via_spell,
            "slot": slot, "rows": len(shown), "column": column_name,
            "confidence": confidence,
        }],
    }


def resolve_spell_template(
    conn: sqlite3.Connection, spell_id: int, tokens: list[str] | tuple[str, ...]
) -> dict[str, dict[str, Any]]:
    """Resolve template units found in a spell's text (record page only).

    Covers same-spell ``$sN`` (EffectBasePointsF), ``$xN`` / bare ``$x``
    (EffectChainTargets of the slot the token names; index 0 for ``$x1``
    and bare ``$x``), cross-spell ``$<spell>sN`` followed one level deep
    (ORACLE 3B), and ``${...}`` arithmetic over those. Everything else
    (``$d`` included) stays unresolved with an honest state; ``$d`` gets
    its own "duration not wired" state because Q4A is a future step.
    """
    cache: dict[int, tuple[bool, dict[int, list[tuple[Any, Any, Any, Any]]]]] = {}

    def slots_for(sid: int) -> tuple[bool, dict[int, list[tuple[Any, Any, Any, Any]]]]:
        if sid not in cache:
            cache[sid] = _spell_effect_entries(conn, sid)
        return cache[sid]

    def plain(token: str, *, depth: int = 0) -> dict[str, Any]:
        m = _PLAIN_TOKEN_RE.match(token)
        if not m:
            return {"status": "unresolved", "value": None, "number": None,
                    "state": "undefined", "slot": None, "rows": 0, "column": "",
                    "source_spell": spell_id, "via_spell": None,
                    "confidence": "high", "sources": []}
        prefix, letter, num = m.group(1), m.group(2), m.group(3)
        out: dict[str, Any] = {
            "status": "unresolved", "value": None, "number": None, "state": "",
            "slot": None, "rows": 0, "column": "", "source_spell": spell_id,
            "via_spell": None, "confidence": "high", "sources": [],
        }
        if letter == "d":
            return {**out, "state": "duration"}
        if letter == "s" and num is not None and int(num) < 1:
            return {**out, "state": "slot-absent"}
        if letter == "s" and num is not None and int(num) >= 1:
            slot = int(num) - 1
            if prefix is None:
                present, slots = slots_for(spell_id)
                return _slot_resolution(present, slots, slot, 0, "EffectBasePointsF",
                                        source_spell=spell_id)
            if depth == 0:  # cross-spell: followed exactly one level (3B)
                target = int(prefix)
                present, slots = slots_for(target)
                return _slot_resolution(present, slots, slot, 0, "EffectBasePointsF",
                                        source_spell=target, via_spell=spell_id)
            return {**out, "state": "undefined"}
        if letter == "x" and prefix is None:
            slot = int(num) - 1 if num is not None else 0
            if num is not None and int(num) < 1:
                return {**out, "state": "slot-absent"}
            present, slots = slots_for(spell_id)
            # $x1 is the mapped case; $x2/bare $x are medium confidence.
            confidence = "high" if num == "1" else "lower"
            return _slot_resolution(present, slots, slot, 1, "EffectChainTargets",
                                    source_spell=spell_id, confidence=confidence)
        return {**out, "state": "undefined"}

    def expression(unit: str) -> dict[str, Any]:
        inner = unit[2:-1]
        inners = [mm.group(0) for mm in _PLACEHOLDER_RE.finditer(inner)]
        # Anything left over that is not digits/operators/parens (e.g. the
        # $<damage> spellings in other expressions) is not evaluable here.
        scrubbed = _PLACEHOLDER_RE.sub("", inner)
        if not inners or "$" in scrubbed or "<" in scrubbed or ">" in scrubbed:
            return {"status": "unresolved", "value": None, "number": None,
                    "state": "undefined", "slot": None, "rows": 0, "column": "",
                    "source_spell": spell_id, "via_spell": None,
                    "confidence": "high", "sources": []}
        expr = inner
        sources: list[dict[str, Any]] = []
        for tok in inners:
            res = plain(tok)
            if res["status"] != "resolved":
                return res
            sources.extend(res["sources"])
            expr = expr.replace(tok, repr(res["number"]))
        try:
            import ast as _ast
            import operator as _operator
            tree = _ast.parse(expr, mode="eval")
            ops = {_ast.Add: _operator.add, _ast.Sub: _operator.sub,
                   _ast.Mult: _operator.mul, _ast.Div: _operator.truediv}

            def _eval_node(node: object) -> float:
                # Whitelist walker: only numeric constants and + - * / ()
                # can reach here — the export's text never becomes code.
                if isinstance(node, _ast.Expression):
                    return _eval_node(node.body)
                if isinstance(node, _ast.Constant) and isinstance(node.value, (int, float)):
                    return float(node.value)
                if isinstance(node, _ast.BinOp) and type(node.op) in ops:
                    return ops[type(node.op)](_eval_node(node.left), _eval_node(node.right))
                if isinstance(node, _ast.UnaryOp) and isinstance(node.op, (_ast.USub, _ast.UAdd)):
                    val = _eval_node(node.operand)
                    return -val if isinstance(node.op, _ast.USub) else val
                raise ValueError("unsupported expression")

            number = _eval_node(tree)
        except Exception:
            return {"status": "unresolved", "value": None, "number": None,
                    "state": "expression", "slot": None, "rows": 0, "column": "",
                    "source_spell": spell_id, "via_spell": None,
                    "confidence": "high", "sources": []}
        confidence = "lower" if any(s["confidence"] == "lower" for s in sources) else "high"
        return {"status": "resolved", "value": _format_effect_number(number),
                "number": number, "state": "", "slot": None, "rows": 0,
                "column": "expression", "source_spell": spell_id, "via_spell": None,
                "confidence": confidence, "sources": sources}

    results: dict[str, dict[str, Any]] = {}
    for token in tokens:
        if token in results:
            continue
        if token.startswith("${") and token.endswith("}"):
            results[token] = expression(token)
        else:
            results[token] = plain(token)
    return results


def spell_effect_audit_slots(conn: sqlite3.Connection, spell_id: int) -> list[dict[str, Any]]:
    """Per-slot audit rows (display difficulty) for the template panel."""
    present, slots = _spell_effect_entries(conn, spell_id)
    if not present:
        return []
    rows: list[dict[str, Any]] = []
    for index in sorted(slots):
        entries = slots[index]
        shown = _display_entries(entries)
        if not shown:
            rows.append({"slot": index, "status": "unresolved", "value": None,
                         "state": "ambiguous", "rows": len(entries)})
            continue
        values = {e[0] for e in shown}
        if len(values) != 1:
            rows.append({"slot": index, "status": "unresolved", "value": None,
                         "state": "ambiguous", "rows": len(shown)})
        elif any(e[2] for e in shown):
            rows.append({"slot": index, "status": "unresolved", "value": None,
                         "state": "scales", "rows": len(shown)})
        else:
            value = values.pop()
            rows.append({"slot": index, "status": "resolved",
                         "value": _format_effect_number(float(value)) if value is not None else None,
                         "state": "", "rows": len(shown)})
    return rows


def spell_effect_values(conn: sqlite3.Connection, spell_id: int) -> dict[str, str]:
    """Map ``$sN`` to effect base values for one spell, where that is unambiguous.

    ``$sN`` refers to effect slot ``N-1``. A slot is used only when every
    display-difficulty (0 = base/all) row for it agrees on one base-point
    value and the effect does not scale with level; anything else is left
    out so the caller can report it as unresolved instead of guessing. An
    export without SpellEffect resolves nothing.
    """
    present, slots = _spell_effect_entries(conn, spell_id)
    if not present:
        return {}
    values: dict[str, str] = {}
    for index, entries in slots.items():
        res = _slot_resolution(True, slots, index, 0, "EffectBasePointsF",
                               source_spell=spell_id)
        if res["status"] == "resolved":
            values[f"$s{index + 1}"] = res["value"]
    return values


def render_placeholders(text: str, values: dict[str, str]) -> tuple[str, list[str]]:
    """Inline resolvable ``$sN`` values; also return the tokens left unresolved.

    Only same-spell ``$sN`` slots in ``values`` are substituted. Everything else
    (``$d``, ``$x1``, a cross-spell ``$27648s1``) is kept verbatim and reported,
    so the caller can say plainly that the value is not resolvable.
    """
    unresolved: list[str] = []

    def replace(match: "re.Match[str]") -> str:
        token = match.group(0)
        if match.group(2) == "s" and match.group(1) is None and token in values:
            return values[token]
        unresolved.append(token)
        return token

    return _PLACEHOLDER_RE.sub(replace, text), unresolved


def _status(
    rec: dict[str, Any],
    fields: tuple[str, ...],
    missing: list[str],
    content_fields: tuple[str, ...] | None = None,
) -> str:
    if missing:
        return "partial"
    content = content_fields or fields
    has_content = any(rec["fields"].get(field) not in (None, "") for field in content)
    return "answered" if has_content else "partial"


def _base_response(
    intent: str,
    records: list[dict[str, Any]] | None = None,
    *,
    status: str = "answered",
    reason: str | None = None,
    candidates: list[dict[str, Any]] | None = None,
    suggestions: list[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    response: dict[str, Any] = {
        "status": status,
        "intent": intent,
        "records": records or [],
        "reason": reason,
        "candidates": candidates or [],
        # Tappable links offered on a miss only; empty for every other status.
        # Suggestions are never presented as the answer and never commit state.
        "suggestions": suggestions or [],
    }
    if records:
        rec = records[0]
        response["build"] = rec.get("build")
        response["hotfix"] = rec.get("hotfix")
        response["gaps"] = rec.get("gaps", [])
        response["availability"] = rec.get("availability")
    return response


def _answer_record(
    conn: sqlite3.Connection,
    kind: str,
    rec: dict[str, Any],
    query: str,
    intent: str,
) -> dict[str, Any]:
    fields = _select_fields(query, kind)
    values, missing = _values(rec, fields)
    empty_text = _empty_text(rec, fields)
    content_fields = fields
    if kind == "spell" and len(fields) > 1:
        content_fields = tuple(field for field in fields if field != "name") or fields
    response = _base_response(intent, [rec], status=_status(rec, fields, missing, content_fields))
    response.update(
        {
            "entity": {"kind": kind, "id": rec["id"], "name": rec["fields"].get("name")},
            "fields": values,
            "missing": missing,
            "empty_text": empty_text,
            "provenance": {field: rec["provenance"].get(field) for field in fields},
        }
    )
    return response


def _item_answer(conn: sqlite3.Connection, query: str) -> dict[str, Any]:
    resolved = _resolve_one(conn, "item", query)
    if resolved["status"] != "ok":
        return _base_response(
            "item.fact",
            status=resolved["status"],
            reason=resolved.get("reason"),
            candidates=resolved.get("candidates"),
            suggestions=_suggestions(conn, query, "item") if resolved["status"] == "not_found" else None,
        )
    return _answer_record(conn, "item", resolved["record"], query, "item.fact")


def _spell_answer(conn: sqlite3.Connection, query: str) -> dict[str, Any]:
    resolved = _resolve_one(conn, "spell", query)
    if resolved["status"] != "ok":
        return _base_response(
            "spell.fact",
            status=resolved["status"],
            reason=resolved.get("reason"),
            candidates=resolved.get("candidates"),
            suggestions=_suggestions(conn, query, "spell") if resolved["status"] == "not_found" else None,
        )
    return _answer_record(conn, "spell", resolved["record"], query, "spell.fact")


def _split_compare(query: str) -> tuple[str, str] | None:
    lowered = query.lower()
    if lowered.startswith("compare "):
        rest = query[len("compare ") :]
    elif " compare " in lowered:
        rest = query.split(" compare ", 1)[1]
    elif " versus " in lowered:
        rest = query.split(" versus ", 1)[1]
    elif " vs " in lowered:
        rest = query.split(" vs ", 1)[1]
    else:
        return None
    parts = re.split(r"\s+(?:and|vs\.?|versus)\s+", rest, maxsplit=1, flags=re.IGNORECASE)
    if len(parts) != 2:
        return None
    return parts[0].strip(" ?."), parts[1].strip(" ?.")


def _session_item_record(conn: sqlite3.Connection, session: dict[str, Any]) -> dict[str, Any] | None:
    entity = session.get("entity") or {}
    if entity.get("kind") != "item" or entity.get("id") is None:
        return None
    rec = schema.item(conn, int(entity["id"]))
    return rec if rec["availability"] != "not_available" else None


def _compare_entities(
    conn: sqlite3.Connection,
    query: str,
    kind: str,
    session: dict[str, Any] | None = None,
    *,
    parts: tuple[str, str] | None = None,
) -> dict[str, Any]:
    """Shared two-entity compare for items and spells.

    Only fields both records carry in the read model are compared. The
    response records, per field, both values, which side is missing it
    (``missing_by_side``; a ``None`` value), which side carries it as empty
    text (``empty_text_by_side``; ``""`` is a valid value, never a gap), and
    ``differing_fields`` (fields whose two values differ). A spell side with
    no content text at all makes the comparison ``partial``, mirroring
    ``spell.fact``; an item comparison is ``partial`` exactly when a field is
    missing on either side, as before.
    """
    session = session or {}
    intent = "compare.items" if kind == "item" else "compare.spells"
    fields = DEFAULT_COMPARE_FIELDS if kind == "item" else DEFAULT_SPELL_COMPARE_FIELDS
    if parts is None:
        parts = _split_compare(query)
    if parts is None:
        # A single-side compare after a turn ("compare with item 44") reuses the
        # session entity for the missing side; never guess which side it was.
        # Item-only: spell session reuse is not guessed at.
        ids = _ids(query, "item") + _ids(query, "spell")
        session_entity = session.get("entity") or {}
        if kind == "item" and len(ids) == 1 and session_entity.get("kind") == "item" and session_entity.get("id") is not None:
            rest = re.sub(r"^\s*(?:please\s+)?compare\s+(?:with\s+)?", "", query, flags=re.IGNORECASE).strip()
            parts = (f"item {int(session_entity['id'])}", rest)
        else:
            return _base_response(intent, status="clarify", reason="compare_entities_not_parsed")
    left_query, right_query = parts
    left: dict[str, Any] = _resolve_one(conn, kind, left_query)
    right: dict[str, Any] = _resolve_one(conn, kind, right_query)
    if kind == "item" and (left["status"] != "ok" or right["status"] != "ok") and session.get("entity", {}).get("kind") == "item":
        reused = _session_item_record(conn, session)
        if reused is not None:
            if left["status"] != "ok":
                left = {"status": "ok", "record": reused}
            if right["status"] != "ok":
                right = {"status": "ok", "record": reused}
    if left["status"] != "ok" or right["status"] != "ok":
        return _base_response(
            intent,
            status=left["status"] if left["status"] != "ok" else right["status"],
            reason="compare_entity_not_resolved",
            candidates=(left.get("candidates") or []) + (right.get("candidates") or []),
        )
    recs: list[dict[str, Any]] = [left["record"], right["record"]]
    values = [{field: rec["fields"].get(field) for field in fields} for rec in recs]
    missing = [
        field
        for field in fields
        if values[0].get(field) is None or values[1].get(field) is None
    ]
    missing_by_side = [
        [field for field in fields if values[0].get(field) is None],
        [field for field in fields if values[1].get(field) is None],
    ]
    empty_text_by_side = [
        [field for field in fields if isinstance(values[0].get(field), str) and not values[0][field].strip()],
        [field for field in fields if isinstance(values[1].get(field), str) and not values[1][field].strip()],
    ]
    differing_fields = [field for field in fields if values[0].get(field) != values[1].get(field)]
    status = "answered"
    if missing:
        status = "partial"
    if kind == "spell":
        content = [field for field in fields if field != "name"]
        for side in range(2):
            if all(values[side].get(field) in (None, "") for field in content):
                status = "partial"
    response = _base_response(
        intent,
        recs,
        status=status,
    )
    response.update(
        {
            "entities": [
                {"kind": kind, "id": rec["id"], "name": rec["fields"].get("name")}
                for rec in recs
            ],
            "fields": list(fields),
            "comparison": values,
            "missing": missing,
            "missing_by_side": missing_by_side,
            "empty_text": [field for field in fields if field in empty_text_by_side[0] or field in empty_text_by_side[1]],
            "empty_text_by_side": empty_text_by_side,
            "differing_fields": differing_fields,
            "provenance": [
                {field: rec["provenance"].get(field) for field in fields}
                for rec in recs
            ],
        }
    )
    return response


def _compare_items(
    conn: sqlite3.Connection, query: str, session: dict[str, Any] | None = None
) -> dict[str, Any]:
    """Dispatch a compare query to the item or spell comparison.

    Both sides must carry the same explicit kind cue (``spell`` on both
    sides for spells); an uncued pair keeps the existing item default, and
    exactly one spell cue is an explicit mixed-type clarification, never a
    guess at the uncued side's kind.
    """
    parts = _split_compare(query)
    if parts is None:
        return _compare_entities(conn, query, "item", session)
    left_query, right_query = parts
    left_is_spell = bool(re.search(r"\bspell\b", left_query, re.IGNORECASE))
    right_is_spell = bool(re.search(r"\bspell\b", right_query, re.IGNORECASE))
    left_rank = _parse_spell_rank(_name_fragment(left_query))
    right_rank = _parse_spell_rank(_name_fragment(right_query))
    if left_rank is not None and right_rank is None:
        m_rank_only = _SPELL_RANK_ONLY_RE.match(right_query.strip(" ?."))
        if m_rank_only:
            right_query = f"{left_rank[0]} rank {int(m_rank_only.group('rank'))}"
            parts = (left_query, right_query)
            right_rank = (left_rank[0], int(m_rank_only.group("rank")))
    if (
        (left_is_spell and right_is_spell)
        or (left_rank is not None and right_rank is not None)
        or (left_rank is not None and right_is_spell)
        or (left_is_spell and right_rank is not None)
    ):
        return _compare_entities(conn, query, "spell", session, parts=parts)
    if left_is_spell != right_is_spell:
        return _base_response("compare.items", status="clarify", reason="mixed_entity_types_not_supported")
    return _compare_entities(conn, query, "item", session, parts=parts)


# --- Rank queries (item-only, deterministic SQL over the export) -------------
#
# A rank answer is a capped, fully disclosed ordering: the metric is always
# ItemLevel (the only numeric ranking column the read model holds), ties break
# by ID, and the response states the cap, the total number of matches before
# the cap, every filter applied, and whether a tie continues past the cut.
# "Best" is accepted as a cue but is always disclosed as "highest item level";
# a metric the export does not hold (DPS and friends) is an explicit
# clarification, never a silent substitution. Weapon-type words (sword, axe,
# ...) are outside the bounded vocabulary because one word spans several
# SubclassIDs in the data; guessing a subclass would be inventing a filter.

_MAX_RANK_ROWS = 5

# Item.ClassID values: 2 = Weapon, 4 = Armor. Within Armor, SubclassID is the
# proficiency: 1 cloth, 2 leather, 3 mail, 4 plate.
_RANK_ARMOR_SUBCLASS = {"cloth": 1, "leather": 2, "mail": 3, "plate": 4}
# Slot words -> ItemSparse.InventoryType (client enum values).
_RANK_SLOTS = {
    "head": 1,
    "neck": 2,
    "shoulder": 3,
    "shoulders": 3,
    "chest": 5,
    "waist": 6,
    "belt": 6,
    "legs": 7,
    "feet": 8,
    "boots": 8,
    "wrist": 9,
    "bracers": 9,
    "hands": 10,
    "gloves": 10,
    "ring": 11,
    "trinket": 12,
    "shield": 14,
    "cloak": 16,
    "back": 16,
    "robe": 20,
}
_RANK_UNSUPPORTED_METRIC_RE = re.compile(
    r"\b(?:dps|hps|damage|stats?|rating|ratings|power|score|speed|healing|threat)\b",
    re.IGNORECASE,
)
_RANK_UNSUPPORTED_FILTER_RE = re.compile(
    r"\b(?:swords?|axes|axe|maces?|daggers?|bows?|staves|staff|guns?|polearms?|fists?|wands?|crossbows?|thrown|two[-\s]hand(?:ed)?|one[-\s]hand(?:ed)?)\b",
    re.IGNORECASE,
)
_RANK_SUPERLATIVE_RE = re.compile(r"(?<![\w-])(?:highest|top|best)(?![\w-])", re.IGNORECASE)
_RANK_CUE_WORDS = (
    r"item\s+level|ilvl|weapons?|armor|armour|items?|spells?|dps|"
    r"cloth|leather|mail|plate|"
    r"head|neck|shoulders?|chest|waist|belt|legs|feet|boots|wrist|bracers|"
    r"hands|gloves|ring|trinket|shield|cloak|back|robe"
)
_RANK_CUE_RE = re.compile(rf"\b(?:{_RANK_CUE_WORDS})\b", re.IGNORECASE)


def _is_rank(text: str) -> bool:
    return bool(_RANK_SUPERLATIVE_RE.search(text) and _RANK_CUE_RE.search(text))


def _rank_answer(conn: sqlite3.Connection, query: str) -> dict[str, Any]:
    """Answer a bounded rank query, or say explicitly why it cannot.

    Supported filters are a class word (weapon/armor/item), a cloth/leather/
    mail/plate proficiency, one slot word, and a ``level N`` cap meaning
    ``RequiredLevel <= N``. Anything outside that vocabulary clarifies with a
    named reason; spells are item-only out of scope.
    """
    lowered = query.lower()
    if re.search(r"\bspells?\b", lowered):
        return _base_response("rank.items", status="clarify", reason="rank_spells_not_supported")
    if _RANK_UNSUPPORTED_METRIC_RE.search(query):
        return _base_response("rank.items", status="clarify", reason="rank_metric_not_available")
    if _RANK_UNSUPPORTED_FILTER_RE.search(query):
        return _base_response("rank.items", status="clarify", reason="rank_filter_not_supported")

    class_id: int | None = None
    subclass_id: int | None = None
    for word, subclass in _RANK_ARMOR_SUBCLASS.items():
        if re.search(rf"\b{word}\b", lowered):
            class_id, subclass_id = 4, subclass
            break
    if class_id is None and re.search(r"\bweapons?\b", lowered):
        class_id = 2
    elif class_id is None and re.search(r"\barmo[u]?r\b", lowered):
        class_id = 4

    inventory_type: int | None = None
    for word, slot in _RANK_SLOTS.items():
        if re.search(rf"\b{word}\b", lowered):
            inventory_type = slot
            break

    # A level cap is a "level N" that is not the metric phrase "item level":
    # strip the metric phrases first so their "level" cannot be mistaken.
    stripped = re.sub(r"\bitem\s+level\b|\bilvl\b", "", lowered)
    cap_match = re.search(r"\blevel\s+(\d+)\b", stripped)
    max_required_level = int(cap_match.group(1)) if cap_match else None

    has_filter = (
        class_id is not None
        or inventory_type is not None
        or bool(re.search(r"\bitems?\b", lowered))
        or bool(re.search(r"\bitem\s+level\b|\bilvl\b", lowered))
    )
    if not has_filter:
        return _base_response("rank.items", status="clarify", reason="rank_filter_not_supported")

    clauses = [
        "s.ItemLevel IS NOT NULL",
        "s.Display_lang IS NOT NULL",
        "s.Display_lang NOT LIKE '%DEPRECATED%'",
    ]
    params: list[Any] = []
    if class_id is not None:
        clauses.append("i.ClassID = ?")
        params.append(class_id)
    if subclass_id is not None:
        clauses.append("i.SubclassID = ?")
        params.append(subclass_id)
    if inventory_type is not None:
        clauses.append("s.InventoryType = ?")
        params.append(inventory_type)
    if max_required_level is not None:
        clauses.append("s.RequiredLevel IS NOT NULL AND s.RequiredLevel <= ?")
        params.append(max_required_level)
    where = " AND ".join(clauses)
    total = conn.execute(
        f"SELECT COUNT(*) FROM Item i JOIN ItemSparse s ON s.ID = i.ID WHERE {where}", params
    ).fetchone()[0]
    rank_info: dict[str, Any] = {
        "metric": "item_level",
        "metric_label": "highest item level",
        "direction": "desc",
        "cap": _MAX_RANK_ROWS,
        "tie_break": "ItemLevel DESC, ID ASC",
        "filters": {
            "class_id": class_id,
            "subclass_id": subclass_id,
            "inventory_type": inventory_type,
            "max_required_level": max_required_level,
        },
        "total_matching": int(total),
        "tied_at_boundary": False,
        "rows": [],
    }
    if not total:
        response = _base_response("rank.items", status="not_found", reason="rank_no_matches")
        response["rank"] = rank_info
        return response
    fetched = conn.execute(
        f"""
        SELECT s.ID AS id, s.Display_lang AS name, s.ItemLevel AS item_level,
               s.RequiredLevel AS required_level, s.OverallQualityID AS quality_id
        FROM Item i JOIN ItemSparse s ON s.ID = i.ID
        WHERE {where}
        ORDER BY s.ItemLevel DESC, s.ID ASC
        LIMIT ?
        """,
        [*params, _MAX_RANK_ROWS + 1],
    ).fetchall()
    rows = fetched[:_MAX_RANK_ROWS]
    if len(fetched) > _MAX_RANK_ROWS and fetched[_MAX_RANK_ROWS]["item_level"] == rows[-1]["item_level"]:
        rank_info["tied_at_boundary"] = True
    rank_info["rows"] = [
        {
            "rank": index + 1,
            "id": row["id"],
            "name": row["name"],
            "item_level": row["item_level"],
            "required_level": row["required_level"],
            "quality_id": row["quality_id"],
        }
        for index, row in enumerate(rows)
    ]
    m = schema.meta(conn)
    response = _base_response("rank.items", status="answered")
    response.update(
        {
            "entities": [
                {"kind": "item", "id": row["id"], "name": row["name"]} for row in rank_info["rows"]
            ],
            "missing": [],
            "rank": rank_info,
            "build": {
                "version": m.get("build_version"),
                "build_key": m.get("build_key") or None,
                "locale": m.get("locale"),
                "source": m.get("source"),
            },
            "hotfix": {
                "status": m.get("dbcache_status") or "missing",
                "dbcache_sha256": m.get("dbcache_sha256") or None,
            },
        }
    )
    return response


# --- Area queries (zone + optional level band over the world layer) -------
#
# Deterministic and v1/v2-compatible: only the `quests` columns both world
# schemas hold are read (id/title/level/zone/objective_text/giver_npcs/
# source/target_build), plus `npcs(id, name)` for giver display. Zone names
# come from `AreaTable` in the pinned client export; there is no new import
# and no side column in v1/v2, so `side` stays null with an explicit gap.
# A single level N means the band [N-2, N+2]; `levels A-B` means [A, B];
# a quest matches when its level is inside the band (the overlap rule for a
# point-level quest). Rows are capped at _MAX_AREA_ROWS with the total always
# disclosed, ordered by level then ID. Zero matches is an honest not_found
# with up to two same-continent neighbour suggestions (count in band DESC,
# zone ID ASC) -- suggestions, never an answer.

_MAX_AREA_ROWS = 50
_AREA_LEVEL_RADIUS = 2

# Shared typed-view envelope caps (ASK-GRAPHICS-BRIEF §1.6): row lists 50,
# map pins 120 per layer, chain 200 nodes. On cap the view sets
# `truncated: true` and keeps `total_matching` as the pre-cap total; a
# capped collection is never silently cut.
VIEW_ROW_CAP = 50
VIEW_PIN_CAP = 120
VIEW_CHAIN_NODE_CAP = 200
VIEW_CAPS = {"area": VIEW_ROW_CAP, "map": VIEW_PIN_CAP, "route": VIEW_ROW_CAP,
             "chain": VIEW_CHAIN_NODE_CAP}


def _cap_view_rows(items: list, cap: int) -> tuple[list, bool]:
    """First `cap` items (input order is the declared sort) + truncated flag."""
    shown = list(items[:cap])
    return shown, len(items) > len(shown)


def _view_gap_list(pairs) -> list[dict[str, Any]]:
    """`[{code, count}]` gaps from (code, count) pairs; zero counts are not gaps."""
    return [{"code": code, "count": count} for code, count in pairs if count != 0]


def _sort_view_points(points: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """Deterministic point/layer order: (kind, id, point index) — brief §1.1.6.

    No timestamps or random IDs ever enter a view, so the same query yields
    a byte-identical payload and card HTML.
    """
    def key(point: dict[str, Any]):
        return (str(point.get("kind") or ""), point.get("id") or 0,
                point.get("index") or 0)
    return sorted(points, key=key)


def _view_provenance_strings(rows: list[dict[str, Any]]) -> list[str]:
    """Distinct per-row provenance dicts as sorted human strings."""
    seen = set()
    for row in rows:
        prov = row.get("provenance") if isinstance(row, dict) else None
        if isinstance(prov, dict) and prov.get("source"):
            label = str(prov["source"])
            if prov.get("target_build"):
                label += f" · target {prov['target_build']}"
            seen.add(label)
    return sorted(seen)


_AREA_LEVEL_MIN = 1
_AREA_LEVEL_MAX = 60

_AREA_ZONE_ID_RE = re.compile(r"\b(?:zone|area)\s+#?(\d+)\b", re.IGNORECASE)
_AREA_RANGE_RE = re.compile(r"\blevels?\s+(\d+)\s*(?:-|–|—|\bto\b)\s*(\d+)\b", re.IGNORECASE)
_AREA_LEVEL_RE = re.compile(r"\b(?:level|lvl)\s+(\d+)\b|\bat\s+(\d+)\b", re.IGNORECASE)
_AREA_GUARD_RE = re.compile(r"\bitem\s+level\b|\bilvl\b", re.IGNORECASE)
_AREA_FRAGMENT_RES = (
    re.compile(r"what can i do(?:\s+at\s+(?:level\s+\d+|lvl\s+\d+|\d+))?\s+in\s+(.+)$", re.IGNORECASE),
    re.compile(r"what(?:'s| is| are)\s+in\s+(.+)$", re.IGNORECASE),
    re.compile(r"\bquests?\s+(?:are\s+)?(?:in|for)\s+(.+)$", re.IGNORECASE),
    # Generalized "... quests ... in <Zone>" ("which quests start in X"):
    # without this the leading "<word> quests" pattern below captures the
    # first token ("which") as the zone candidate.
    re.compile(r"\bquests?\b.*?\b(?:in|for)\s+(.+)$", re.IGNORECASE),
    # "what is here at 20-30 in <Zone>": a level/range clause between "what"
    # and "in <Zone>".
    re.compile(r"\bwhat\b.*?\b(?:at|for)\s+(?:levels?\s+|lvl\s+)?\d+(?:\s*(?:-|–|—|\bto\b)\s*\d+)?\s+in\s+(.+)$", re.IGNORECASE),
    re.compile(r"^(.+?)\s+quests?\b", re.IGNORECASE),
)
_AREA_TAIL_RE = re.compile(r"\s+(?:at\s+|for\s+)?(?:levels?\s+\d+(?:\s*(?:-|–|—|to)\s*\d+)?|lvl\s+\d+|\d+\s*(?:-|–|—)\s*\d+)\s*[?.]*$", re.IGNORECASE)
# Bare "at A-B" ranges ("what is here at 20-30 in ..."): the level parser
# otherwise reads only the "at A" single level.
_AREA_AT_RANGE_RE = re.compile(r"\bat\s+(?:levels?\s+|lvl\s+)?(\d+)\s*(?:-|–|—|\bto\b)\s*(\d+)\b", re.IGNORECASE)
_AREA_TOKEN_RE = re.compile(r"[A-Za-z0-9]+(?:'[A-Za-z]+)?")


def _area_key(text: str) -> str:
    """Alphanumeric lowercase key: spaces/punctuation never change identity."""
    return "".join(ch for ch in text.lower() if ch.isalnum())


def _area_pool(conn: sqlite3.Connection) -> list[dict[str, Any]]:
    """AreaTable candidate zones: AreaBit > 0 and not a prototype overlay."""
    try:
        rows = conn.execute(
            "SELECT ID, AreaName_lang, ZoneName, ContinentID, ParentAreaID, AreaBit, "
            "FactionGroupMask, Flags_1 FROM AreaTable "
            "WHERE AreaName_lang IS NOT NULL AND AreaName_lang != '' "
            "AND COALESCE(AreaBit, 0) > 0 AND (COALESCE(Flags_1, 0) & 128) = 0 "
            "ORDER BY ID"
        ).fetchall()
    except sqlite3.Error:
        return []
    return [dict(row) for row in rows]


def _clean_area_fragment(fragment: str) -> str:
    text = fragment.strip().strip(" ?.\"'")
    text = _AREA_TAIL_RE.sub("", text).strip(" ?.\"'")
    text = re.sub(r"^(?:the|a|an)\s+", "", text, flags=re.IGNORECASE)
    return text.strip(" ?.")


def _known_area_fragment(conn: sqlite3.Connection, query: str) -> str | None:
    """Longest known area name appearing as a cued span in ``query``.

    A span counts only when the token before it is ``in``/``for`` ("...
    in Elwynn Forest") or the token after it is ``quest``/``quests``
    ("Elwynn Forest quests"). Longest match wins (most tokens, then
    longest key, then earliest position), so multi-word zone names beat
    any single word inside them and the first token of the question is
    never mistaken for the zone. Returns the canonical pool name, or
    None when no known name matches — the regex fragments then handle
    unknown/substring zones exactly as before.
    """
    pool = _area_pool(conn)
    if not pool:
        return None
    names: dict[str, str] = {}
    max_tokens = 1
    for row in pool:
        for value in (row.get("AreaName_lang"), row.get("ZoneName")):
            if not value:
                continue
            key = _area_key(value)
            if key and key not in names:
                names[key] = value
                max_tokens = max(max_tokens, len(_AREA_TOKEN_RE.findall(value)))
    tokens = [m.group(0).lower() for m in _AREA_TOKEN_RE.finditer(query)]
    best: tuple[int, int, int, str] | None = None  # (tokens, key len, -start, name)
    for start in range(len(tokens)):
        for size in range(1, min(max_tokens, len(tokens) - start) + 1):
            before = tokens[start - 1] if start > 0 else ""
            after = tokens[start + size] if start + size < len(tokens) else ""
            if before not in ("in", "for") and not after.startswith("quest"):
                continue
            key = _area_key(" ".join(tokens[start:start + size]))
            name = names.get(key)
            if name is None:
                continue
            candidate = (size, len(key), -start, name)
            if best is None or candidate[:3] > best[:3]:
                best = candidate
    return best[3] if best is not None else None


def _parse_area_level(query: str) -> tuple[int | None, int | None, int | None, str | None]:
    """(level_min, level_max, single_level, error_reason) for an area query."""
    match = _AREA_RANGE_RE.search(query) or _AREA_AT_RANGE_RE.search(query)
    if match:
        lo, hi = int(match.group(1)), int(match.group(2))
        if lo > hi:
            return None, None, None, "area_level_range_invalid"
        if not (_AREA_LEVEL_MIN <= lo <= _AREA_LEVEL_MAX and _AREA_LEVEL_MIN <= hi <= _AREA_LEVEL_MAX):
            return None, None, None, "area_level_out_of_range"
        return lo, hi, None, None
    match = _AREA_LEVEL_RE.search(query)
    if match:
        level = int(match.group(1) or match.group(2))
        if not (_AREA_LEVEL_MIN <= level <= _AREA_LEVEL_MAX):
            return None, None, None, "area_level_out_of_range"
        return max(_AREA_LEVEL_MIN, level - _AREA_LEVEL_RADIUS), min(_AREA_LEVEL_MAX + _AREA_LEVEL_RADIUS, level + _AREA_LEVEL_RADIUS), level, None
    return None, None, None, None


def _parse_area_query(conn: sqlite3.Connection, query: str) -> dict[str, Any] | None:
    """Parse an area intent, or None when the query is not one.

    Explicit cues only: a zone/area ID, a quests-in fragment, "what's in X",
    "what can I do ... in X", or a leading "<zone> quests". An item-level
    phrase is never an area query.
    """
    if _AREA_GUARD_RE.search(query):
        return None
    zone_id_match = _AREA_ZONE_ID_RE.search(query)
    if zone_id_match and re.search(r"\bquests?\b|\bwhat\b|\bin\b", query, re.IGNORECASE):
        parsed = {"zone_id": int(zone_id_match.group(1)), "fragment": None}
        parsed["level_min"], parsed["level_max"], parsed["level"], parsed["level_error"] = _parse_area_level(query)
        return parsed
    fragment = _known_area_fragment(conn, query)
    if fragment is None:
        for pattern in _AREA_FRAGMENT_RES:
            match = pattern.search(query.strip())
            if match:
                fragment = _clean_area_fragment(match.group(1))
                break
    if fragment is None:
        if not re.search(r"\bquests?\b", query, re.IGNORECASE):
            return None
        # "<zone> quests" with a level clause before the zone word is handled
        # above; anything else carrying "quests" names no zone to resolve.
        return None
    # "in zone 44" reached through a fragment pattern.
    id_match = _AREA_ZONE_ID_RE.fullmatch(fragment) or _AREA_ZONE_ID_RE.search(fragment)
    parsed = {"zone_id": int(id_match.group(1)) if id_match else None,
              "fragment": None if id_match else fragment}
    parsed["level_min"], parsed["level_max"], parsed["level"], parsed["level_error"] = _parse_area_level(query)
    return parsed


def _area_zone_dict(row: dict[str, Any]) -> dict[str, Any]:
    return {
        "id": int(row["ID"]),
        "name": row.get("AreaName_lang"),
        "continent_id": row.get("ContinentID"),
        "parent_area_id": row.get("ParentAreaID"),
        "faction_group_mask": row.get("FactionGroupMask"),
    }


def _area_quest_zones(world_conn: sqlite3.Connection) -> set[int]:
    try:
        return {int(row[0]) for row in world_conn.execute("SELECT DISTINCT zone FROM quests WHERE zone IS NOT NULL")}
    except sqlite3.Error:
        return set()


def _area_giver_ids(raw: Any) -> list[int]:
    if not raw:
        return []
    try:
        data = json.loads(raw) if isinstance(raw, str) else raw
    except (ValueError, TypeError):
        return []
    if not isinstance(data, list):
        return []
    out = []
    for value in data:
        if isinstance(value, int) and not isinstance(value, bool):
            out.append(value)
    return out


def _area_answer(
    conn: sqlite3.Connection, query: str, parsed: dict[str, Any],
    world_conn: sqlite3.Connection | None,
) -> dict[str, Any]:
    view: dict[str, Any] = {
        "kind": "area",
        "zone": None,
        "zone_candidates": [],
        "filters": {"zone_id": parsed.get("zone_id"), "level": parsed.get("level"),
                    "level_min": parsed.get("level_min"), "level_max": parsed.get("level_max")},
        "total_matching": None,
        "cap": _MAX_AREA_ROWS,
        "alt": "",
        "truncated": False,
        "provenance": [],
        "by_level_band": [],
        "rows": [],
        "suggestions": [],
        "gaps": [],
        "source_fragment": parsed.get("fragment"),
    }

    def finish(status: str, reason: str | None = None) -> dict[str, Any]:
        # Shared envelope fields (brief §1.2), filled deterministically from
        # the view itself at every exit so no path can omit them.
        total = view.get("total_matching")
        view["truncated"] = bool(
            isinstance(total, int) and total > len(view.get("rows") or [])
        )
        view["provenance"] = _view_provenance_strings(view.get("rows") or [])
        if not view.get("alt"):
            zone = view.get("zone") or {}
            zone_name = zone.get("name") or view.get("source_fragment") or "this area"
            alt = (f"{total} quests in {zone_name}" if isinstance(total, int)
                   else f"Quests in {zone_name}")
            view["alt"] = alt[:240]
        response = _base_response("area", status=status, reason=reason)
        response["view"] = view
        response["gaps"] = [gap["code"] for gap in view["gaps"]]
        response["missing"] = []
        return response

    if parsed.get("level_error"):
        return finish("clarify", parsed["level_error"])
    if world_conn is None:
        view["gaps"] = [{"code": "world_layer_unavailable", "count": None}]
        return finish("clarify", "area_world_layer_unavailable")

    pool = _area_pool(conn)
    by_id = {int(row["ID"]): row for row in pool}
    zone_row: dict[str, Any] | None = None
    if parsed.get("zone_id") is not None:
        zone_row = by_id.get(int(parsed["zone_id"]))
        if zone_row is None:
            # An explicit ID outside the candidate pool still resolves by ID
            # when the export holds the row at all.
            try:
                raw = conn.execute(
                    "SELECT ID, AreaName_lang, ZoneName, ContinentID, ParentAreaID, AreaBit, "
                    "FactionGroupMask, Flags_1 FROM AreaTable WHERE ID = ?", (int(parsed["zone_id"]),)
                ).fetchone()
            except sqlite3.Error:
                raw = None
            zone_row = dict(raw) if raw is not None else None
        if zone_row is None:
            view["total_matching"] = 0
            return finish("not_found", "area_zone_not_found")
    else:
        fragment = parsed.get("fragment") or ""
        key = _area_key(fragment)
        exact = [row for row in pool if _area_key(row.get("AreaName_lang") or "") == key
                 or _area_key(row.get("ZoneName") or "") == key]
        quest_zones = _area_quest_zones(world_conn)
        candidates = exact
        if not candidates:
            candidates = [row for row in pool if key and key in _area_key(row.get("AreaName_lang") or "")
                          and int(row["ID"]) in quest_zones]
        if not candidates:
            view["total_matching"] = 0
            return finish("not_found", "area_zone_not_found")
        candidate_ids = sorted({int(row["ID"]) for row in candidates})
        if len(candidate_ids) > 1:
            counts: dict[int, int] = {}
            try:
                for zid, n in world_conn.execute("SELECT zone, COUNT(*) FROM quests GROUP BY zone"):
                    counts[int(zid)] = int(n)
            except sqlite3.Error:
                pass
            view["zone_candidates"] = [
                {**_area_zone_dict(by_id[zid]), "quest_count": counts.get(zid, 0)}
                for zid in candidate_ids if zid in by_id
            ]
            return finish("ambiguous", "area_zone_ambiguous")
        zone_row = by_id[candidate_ids[0]]

    zone_id = int(zone_row["ID"])
    view["zone"] = _area_zone_dict(zone_row)
    view["filters"]["zone_id"] = zone_id
    lo, hi = parsed.get("level_min"), parsed.get("level_max")
    sql = ("SELECT id, title, level, objective_text, giver_npcs, source, target_build "
           "FROM quests WHERE zone = ?")
    params: list[Any] = [zone_id]
    if lo is not None and hi is not None:
        sql += " AND level BETWEEN ? AND ?"
        params += [lo, hi]
    sql += " ORDER BY level ASC, id ASC"
    try:
        matched = [dict(row) for row in world_conn.execute(sql, params)]
    except sqlite3.Error:
        view["gaps"] = [{"code": "world_layer_unavailable", "count": None}]
        return finish("clarify", "area_world_layer_unavailable")
    view["total_matching"] = len(matched)

    bands: dict[tuple[int, int], int] = {}
    for quest in matched:
        level = quest.get("level")
        if isinstance(level, int):
            start = ((level - 1) // 5) * 5 + 1
            bands[(start, start + 4)] = bands.get((start, start + 4), 0) + 1
    view["by_level_band"] = [
        {"min": start, "max": end, "count": count} for (start, end), count in sorted(bands.items())
    ]

    quest_cols = set()
    try:
        quest_cols = {row[1] for row in world_conn.execute("PRAGMA table_info(quests)")}
    except sqlite3.Error:
        pass
    side_col = "side" if "side" in quest_cols else ("faction" if "faction" in quest_cols else None)

    shown, _rows_truncated = _cap_view_rows(matched, _MAX_AREA_ROWS)
    giver_ids = sorted({gid for quest in shown for gid in _area_giver_ids(quest.get("giver_npcs"))})
    giver_names: dict[int, Any] = {}
    if giver_ids:
        placeholders = ",".join("?" * len(giver_ids))
        try:
            for nid, name in world_conn.execute(f"SELECT id, name FROM npcs WHERE id IN ({placeholders})", giver_ids):
                giver_names[int(nid)] = name
        except sqlite3.Error:
            giver_names = {}
    rows_out = []
    for quest in shown:
        givers = _area_giver_ids(quest.get("giver_npcs"))
        giver = None
        if givers:
            giver = {"id": givers[0], "name": giver_names.get(givers[0])}
        rows_out.append({
            "id": int(quest["id"]),
            "title": quest.get("title"),
            "level": quest.get("level"),
            "side": quest.get(side_col) if side_col else None,
            "giver": giver,
            "giver_ids": givers,
            "objective_text": quest.get("objective_text") or None,
            "has_objective_text": bool(quest.get("objective_text")),
            "provenance": {"source": quest.get("source"), "target_build": quest.get("target_build")},
        })
    view["rows"] = rows_out

    objective_missing = sum(1 for quest in matched if not quest.get("objective_text"))
    giver_missing = sum(1 for quest in matched if not _area_giver_ids(quest.get("giver_npcs")))
    view["gaps"] = _view_gap_list([
        ("objective_text_missing", objective_missing),
        ("giver_not_recorded", giver_missing),
        ("side_not_recorded", len(matched) if side_col is None else 0),
    ])

    if not matched:
        suggestions: list[dict[str, Any]] = []
        continent = zone_row.get("ContinentID")
        band_sql = "SELECT zone, COUNT(*) AS n FROM quests"
        band_params: list[Any] = []
        if lo is not None and hi is not None:
            band_sql += " WHERE level BETWEEN ? AND ?"
            band_params = [lo, hi]
        band_sql += " GROUP BY zone"
        try:
            counts = {int(zid): int(n) for zid, n in world_conn.execute(band_sql, band_params)}
        except sqlite3.Error:
            counts = {}
        # Neighbour = same continent, top-level zone with quests in the band.
        pool_by_id = by_id
        ranked = sorted(
            (zid for zid, n in counts.items()
             if zid != zone_id and n > 0 and zid in pool_by_id
             and pool_by_id[zid].get("ParentAreaID") == 0
             and pool_by_id[zid].get("ContinentID") == continent),
            key=lambda zid: (-counts[zid], zid),
        )
        for zid in ranked[:2]:
            suggestions.append({
                "zone_id": zid,
                "name": pool_by_id[zid].get("AreaName_lang"),
                "count_in_band": counts[zid],
            })
        view["suggestions"] = suggestions
        return finish("not_found", "area_no_matches")
    return finish("answered")


# --- Rare queries (`npc.rare`, RARE-LAYER-BRIEF §7.2; owner override) ----
#
# Deterministic list intent over the Slice 1 community annotation as
# carried by the oracle `npcs.rare_*` fields (Slice 3): "rare mobs /
# creatures / monsters / npcs in <zone>". Every row links to /npcs/{id}
# and carries community:foreverdb + commit/build provenance; the list is
# a curated annotation count, never a client-rarity or exhaustive-list
# claim (§8.9). A real zone with zero listed rows answers with an
# explicit measured zero, an unknown zone is `not_found`, and no zone /
# out-of-range level / missing or drifted annotation is `clarify` —
# never an empty or guessed answer.

_RARE_CUE_RE = re.compile(
    r"\brare\s+(?:mobs|creatures|monsters|npcs?)\b", re.IGNORECASE)
_RARE_IN_RE = re.compile(
    r"\brare\s+(?:mobs|creatures|monsters|npcs?)\s+in\s+(.+)$",
    re.IGNORECASE)
_RARE_CAP = 20


def _parse_rare_query(query: str) -> dict[str, Any] | None:
    """Parse a `rare mobs in <zone>` intent, or None when not one.

    The rare cue is explicit and requires a mob/npc noun, so an item or
    spell whose name merely contains "rare" never enters this intent.
    """
    if _AREA_GUARD_RE.search(query):
        return None
    if not _RARE_CUE_RE.search(query):
        return None
    match = _RARE_IN_RE.search(query.strip())
    fragment = _clean_area_fragment(match.group(1)) if match else None
    zone_id: int | None = None
    id_match = _AREA_ZONE_ID_RE.search(fragment) if fragment else None
    if id_match:
        zone_id = int(id_match.group(1))
        fragment = None
    elif not fragment:
        id_match = _AREA_ZONE_ID_RE.search(query)
        if id_match:
            zone_id = int(id_match.group(1))
    parsed = {"zone_id": zone_id, "fragment": fragment or None}
    parsed["level_min"], parsed["level_max"], parsed["level"], \
        parsed["level_error"] = _parse_area_level(query)
    return parsed


def _rare_spawn_count_in_zone(raw: Any, zone_id: int, fallback: Any) -> int:
    """Spawn points for ``zone_id`` in an oracle `spawns` payload.

    Questie payloads are ``{zone: [[x, y], ...]}`` dicts; Polestar
    fallback payloads are flat point lists already attributed to the
    oracle row's zone. Anything else falls back to the recorded
    `spawn_count` column (0 when neither is present).
    """
    data = raw
    if isinstance(raw, str):
        try:
            data = json.loads(raw)
        except (ValueError, TypeError):
            data = None
    if isinstance(data, dict):
        points = data.get(str(zone_id))
        return len(points) if isinstance(points, list) else 0
    if isinstance(data, list):
        return len(data)
    try:
        return int(fallback) if fallback is not None else 0
    except (TypeError, ValueError):
        return 0


def _rare_answer(
    conn: sqlite3.Connection, parsed: dict[str, Any],
    oracle_conn: sqlite3.Connection | None,
) -> dict[str, Any]:
    view: dict[str, Any] = {
        "kind": "rare",
        "zone": None,
        "zone_candidates": [],
        "filters": {"zone_id": parsed.get("zone_id"),
                    "level": parsed.get("level"),
                    "level_min": parsed.get("level_min"),
                    "level_max": parsed.get("level_max")},
        "total_matching": None,
        "cap": _RARE_CAP,
        "alt": "",
        "truncated": False,
        "provenance": [],
        "rows": [],
        "gaps": [],
        "source_fragment": parsed.get("fragment"),
        "listed": None,
        "drawn": None,
        "no_spawn": None,
        "rare_src": None,
        "rare_build": None,
        "rare_commit": "",
        "note": "",
    }

    def finish(status: str, reason: str | None = None) -> dict[str, Any]:
        total = view.get("total_matching")
        view["truncated"] = bool(
            isinstance(total, int) and total > len(view.get("rows") or []))
        provenance = _view_provenance_strings(view.get("rows") or [])
        if view.get("rare_commit"):
            provenance.append(
                f"ForeverDB rarenpc commit {view['rare_commit']}")
        view["provenance"] = sorted(set(provenance))
        if not view.get("alt"):
            zone = view.get("zone") or {}
            zone_name = (zone.get("name") or view.get("source_fragment")
                         or "this zone")
            alt = (f"{total} listed rare NPCs in {zone_name}"
                   if isinstance(total, int)
                   else f"Listed rare NPCs in {zone_name}")
            view["alt"] = alt[:240]
        response = _base_response("npc.rare", status=status, reason=reason)
        response["view"] = view
        response["gaps"] = [gap["code"] for gap in view["gaps"]]
        response["missing"] = []
        return response

    if parsed.get("level_error"):
        return finish("clarify", parsed["level_error"])
    if parsed.get("zone_id") is None and not parsed.get("fragment"):
        view["gaps"] = [{"code": "rare_zone_required", "count": None}]
        return finish("clarify", "rare_zone_required")

    pool = _area_pool(conn)
    by_id = {int(row["ID"]): row for row in pool}
    zone_row: dict[str, Any] | None = None
    if parsed.get("zone_id") is not None:
        zone_row = by_id.get(int(parsed["zone_id"]))
        if zone_row is None:
            try:
                raw = conn.execute(
                    "SELECT ID, AreaName_lang, ZoneName, ContinentID, "
                    "ParentAreaID, AreaBit, FactionGroupMask, Flags_1 "
                    "FROM AreaTable WHERE ID = ?",
                    (int(parsed["zone_id"]),)).fetchone()
            except sqlite3.Error:
                raw = None
            zone_row = dict(raw) if raw is not None else None
        if zone_row is None:
            view["total_matching"] = 0
            return finish("not_found", "area_zone_not_found")
    else:
        key = _area_key(parsed.get("fragment") or "")
        exact = [row for row in pool
                 if _area_key(row.get("AreaName_lang") or "") == key
                 or _area_key(row.get("ZoneName") or "") == key]
        candidates = exact or [row for row in pool if key and key in
                               _area_key(row.get("AreaName_lang") or "")]
        if not candidates:
            view["total_matching"] = 0
            return finish("not_found", "area_zone_not_found")
        candidate_ids = sorted({int(row["ID"]) for row in candidates})
        if len(candidate_ids) > 1:
            # Duplicate AreaTable names exist (zone + prototype sharing
            # a name); a real map zone carries a UiMap assignment, which
            # breaks the tie deterministically with client data only.
            mapped: list[int] = []
            try:
                for zid in candidate_ids:
                    count = conn.execute(
                        "SELECT COUNT(*) FROM UiMapAssignment "
                        "WHERE AreaID = ?", (zid,)).fetchone()[0]
                    if count:
                        mapped.append(zid)
            except sqlite3.Error:
                mapped = []
            if len(mapped) == 1:
                candidate_ids = mapped
            else:
                view["zone_candidates"] = [
                    _area_zone_dict(by_id[zid]) for zid in candidate_ids
                    if zid in by_id]
                return finish("ambiguous", "area_zone_ambiguous")
        zone_row = by_id[candidate_ids[0]]

    zone_id = int(zone_row["ID"])
    view["zone"] = _area_zone_dict(zone_row)
    view["filters"]["zone_id"] = zone_id
    zone_name = zone_row.get("AreaName_lang") or str(zone_id)

    # The annotation lives only in the oracle store (Slice 1/3); without
    # it the honest state is unavailable, never a zero.
    def unavailable(reason: str) -> dict[str, Any]:
        view["gaps"] = [{"code": reason, "count": None}]
        view["note"] = ("Rare status unavailable — annotation layer not "
                        "built for this build")
        return finish("clarify", reason)

    if oracle_conn is None:
        return unavailable("rare_status_unavailable")
    cols: set[str] = set()
    try:
        cols = {str(row[1]) for row in
                oracle_conn.execute("PRAGMA table_info(npcs)")}
    except sqlite3.Error:
        return unavailable("rare_status_unavailable")
    if not {"rare_status", "rare_src", "rare_build", "zone", "id"} <= cols:
        return unavailable("rare_status_unavailable")
    try:
        built = oracle_conn.execute(
            "SELECT COUNT(*) FROM npcs WHERE rare_status IN "
            "('listed', 'not_listed')").fetchone()[0]
        builds = {str(row[0]) for row in oracle_conn.execute(
            "SELECT DISTINCT rare_build FROM npcs WHERE rare_build "
            "IS NOT NULL AND rare_build <> '' AND rare_status IN "
            "('listed', 'not_listed')")}
    except sqlite3.Error:
        return unavailable("rare_status_unavailable")
    if not built:
        return unavailable("rare_status_unavailable")
    try:
        client_build = (schema.meta(conn) or {}).get("build_version")
    except Exception:  # noqa: BLE001 - a fixture conn may carry no _meta
        client_build = None
    if client_build and builds and client_build not in builds:
        view["note"] = (
            "Rare status unavailable — annotation layer built for "
            f"{', '.join(sorted(builds))}, not this build "
            f"({client_build}); not shown as zero")
        return unavailable("rare_build_drift")

    select_cols = ["id", "zone", "rare_src", "rare_build"]
    for optional in ("name", "spawns", "spawn_count", "spawn_src",
                     "level_min", "level_max"):
        if optional in cols:
            select_cols.append(optional)
    sql = (f"SELECT {', '.join(select_cols)} FROM npcs WHERE "
           "rare_status = 'listed' AND zone = ?")
    params: list[Any] = [zone_id]
    lo, hi = parsed.get("level_min"), parsed.get("level_max")
    if lo is not None and hi is not None and \
            {"level_min", "level_max"} <= cols:
        # A recorded level range overlaps the asked band; rows with no
        # recorded level are kept and carry that absence in the row.
        sql += (" AND (level_min IS NULL OR level_min <= ?) "
                "AND (level_max IS NULL OR level_max >= ?)")
        params += [hi, lo]
    sql += " ORDER BY id"
    try:
        matched = [dict(row) for row in oracle_conn.execute(sql, params)]
    except sqlite3.Error:
        return unavailable("rare_status_unavailable")

    rows_out = []
    drawn = 0
    for row in matched:
        rare_src = row.get("rare_src") or "community:foreverdb"
        rare_build = row.get("rare_build") or ""
        commit = _rare_commit(oracle_conn, rare_build or None)
        spawn_count = _rare_spawn_count_in_zone(
            row.get("spawns"), zone_id, row.get("spawn_count"))
        if spawn_count:
            drawn += 1
        rows_out.append({
            "id": int(row["id"]),
            "kind": "npc",
            "name": row.get("name"),
            "href": f"/npcs/{int(row['id'])}",
            "zone_id": zone_id,
            "level_min": row.get("level_min"),
            "level_max": row.get("level_max"),
            "spawn_count": spawn_count,
            "spawn_src": row.get("spawn_src"),
            "has_spawn_points": bool(spawn_count),
            "rare_status": "listed",
            "provenance": {
                "source": rare_src,
                "target_build": rare_build or None,
                "layer": "community:foreverdb",
                "commit": commit or None,
            },
        })
    listed = len(rows_out)
    no_spawn = listed - drawn
    shown, _rows_truncated = _cap_view_rows(rows_out, _RARE_CAP)
    view["rows"] = shown
    view["total_matching"] = listed
    view["listed"] = listed
    view["drawn"] = drawn
    view["no_spawn"] = no_spawn
    first_src = rows_out[0]["provenance"] if rows_out else {}
    view["rare_src"] = first_src.get("source") or "community:foreverdb"
    view["rare_build"] = (first_src.get("target_build") or
                          (sorted(builds)[0] if builds else None))
    view["rare_commit"] = _rare_commit(oracle_conn, view["rare_build"])
    if not listed:
        view["note"] = (
            "0 rare NPCs listed in the ForeverDB 414 for this zone; "
            "this is a count of the annotation, not a claim that no "
            "rare NPCs exist")
        view["alt"] = (
            f"0 listed rare NPCs in {zone_name} (annotation count, "
            "not a claim that no rares exist)")[:240]
    else:
        view["alt"] = (
            f"{listed} listed rare NPCs in {zone_name} "
            f"({drawn} drawn / {no_spawn} no-spawn; ForeverDB rarenpc "
            "annotation, not client data)")[:240]
        if no_spawn:
            view["note"] = (
                f"{no_spawn} listed rare NPC"
                f"{'s' if no_spawn != 1 else ''} with no spawn points "
                "in the world layer for this zone (shown, not drawn)")
    return finish("answered")


# --- Dungeon-level queries (`dungeon.level`, GAP-SWEEP-04-YELLOW-1) -------
#
# Deterministic, client-only: resolves dungeon/raid level range + group size
# from GroupFinderActivity via schema.dungeon_level_record. Explicit dungeon
# cues ("what level should I be for X", "level range for X", "recommended level
# for X", "dungeon <id>") always route here; "what level is X" routes here when
# X matches a known dungeon page name (so NPC/quest level queries are never
# stolen).

_DUNGEON_GUARD_RE = re.compile(
    r"\b(?:item\s+level|ilvl|required\s+level|item|spell|quest|npc|object|mob)\b",
    re.IGNORECASE,
)
_DUNGEON_ID_RE = re.compile(
    r"\b(?:dungeon|instance|raid)\s+#?(\d+)\b",
    re.IGNORECASE,
)
_DUNGEON_EXPLICIT_RES = (
    re.compile(r"\bwhat\s+level\s+should\s+i\s+be\s+(?:for|to\s+(?:do|run|enter))\s+(.+)$", re.IGNORECASE),
    re.compile(r"\b(?:what(?:'s|\s+is)\s+the\s+)?(?:recommended\s+|min(?:imum)?\s+|max(?:imum)?\s+)?level\s+range\s+(?:for|of)\s+(.+)$", re.IGNORECASE),
    re.compile(r"\b(?:what(?:'s|\s+is)\s+the\s+)?recommended\s+level\s+(?:for|of)\s+(.+)$", re.IGNORECASE),
    re.compile(r"\bwhat\s+level\s+for\s+(.+)$", re.IGNORECASE),
)
_DUNGEON_SOFT_RES = (
    re.compile(r"\bwhat\s+level\s+is\s+(.+)$", re.IGNORECASE),
    re.compile(r"\bwhat(?:'s|\s+is)\s+the\s+level\s+(?:of|for)\s+(.+)$", re.IGNORECASE),
)


def _clean_dungeon_fragment(fragment: str) -> str:
    text = fragment.strip().strip(" ?.\"'")
    text = re.sub(r"^(?:the|a|an)\s+", "", text, flags=re.IGNORECASE)
    return text.strip(" ?.\"'")


def _match_dungeon_pool(conn: sqlite3.Connection, fragment: str) -> list[dict[str, Any]]:
    key = _area_key(_clean_dungeon_fragment(fragment))
    if not key:
        return []
    matches: list[dict[str, Any]] = []
    for row in schema.dungeon_index(conn):
        name = str(row.get("name") or "")
        if not name:
            continue
        if _area_key(name) == key or _area_key(_clean_dungeon_fragment(name)) == key:
            matches.append(row)
    return matches


def _parse_dungeon_level_query(conn: sqlite3.Connection, query: str) -> dict[str, Any] | None:
    if _DUNGEON_GUARD_RE.search(query):
        return None
    id_match = _DUNGEON_ID_RE.search(query)
    if id_match and re.search(r"\b(?:level|players?|group|size)\b", query, re.IGNORECASE):
        return {"dungeon_id": int(id_match.group(1)), "fragment": None}
    for pattern in _DUNGEON_EXPLICIT_RES:
        m = pattern.search(query.strip())
        if m:
            frag = _clean_dungeon_fragment(m.group(1))
            if not frag:
                return None
            sub_id = _DUNGEON_ID_RE.fullmatch(frag) or _DUNGEON_ID_RE.search(frag)
            if sub_id:
                return {"dungeon_id": int(sub_id.group(1)), "fragment": None}
            if _ZONE_LEVEL_ID_RE.search(frag):
                return None
            if not _match_dungeon_pool(conn, frag) and _match_zone_pool(conn, frag):
                return None
            return {"dungeon_id": None, "fragment": frag}
    for pattern in _DUNGEON_SOFT_RES:
        m = pattern.search(query.strip())
        if m:
            frag = _clean_dungeon_fragment(m.group(1))
            if not frag:
                return None
            sub_id = _DUNGEON_ID_RE.fullmatch(frag) or _DUNGEON_ID_RE.search(frag)
            if sub_id:
                return {"dungeon_id": int(sub_id.group(1)), "fragment": None}
            if _match_dungeon_pool(conn, frag):
                return {"dungeon_id": None, "fragment": frag}
    return None


def _dungeon_level_answer(
    conn: sqlite3.Connection,
    query: str,
    parsed: dict[str, Any],
) -> dict[str, Any]:
    dungeon_id = parsed.get("dungeon_id")
    fragment = parsed.get("fragment")
    if dungeon_id is None:
        matches = _match_dungeon_pool(conn, str(fragment or ""))
        if not matches:
            resp = _base_response("dungeon.level", status="not_found", reason="dungeon_not_found")
            resp["fragment"] = fragment
            return resp
        if len(matches) > 1:
            candidates = [
                {
                    "kind": "dungeon",
                    "id": int(d["id"]),
                    "name": d.get("name"),
                    "instance_type": d.get("instance_type"),
                    "fields": {"name": d.get("name")},
                }
                for d in matches
            ]
            resp = _base_response(
                "dungeon.level",
                status="ambiguous",
                reason="dungeon_ambiguous",
                candidates=candidates,
            )
            resp["fragment"] = fragment
            return resp
        dungeon_id = int(matches[0]["id"])

    rec = schema.dungeon_level_record(conn, int(dungeon_id))
    if rec is None:
        resp = _base_response("dungeon.level", status="not_found", reason="dungeon_not_found")
        resp["fragment"] = fragment or f"dungeon {dungeon_id}"
        return resp

    fields = rec["fields"]
    missing = rec["missing"]
    status = "answered" if not missing else "partial"
    resp = _base_response("dungeon.level", [rec], status=status)
    resp.update({
        "entity": {"kind": "dungeon", "id": rec["id"], "name": fields.get("name")},
        "fields": fields,
        "missing": missing,
        "empty_text": [],
        "provenance": rec["provenance"],
    })
    return resp


# --- Zone-level queries (`zone.level`, issue #237) --------------------------
#
# Deterministic, oracle-backed: resolves zone name/ID via `_area_pool` +
# `zone_map.resolve_zone` (the same zone resolver `/zones/{id}` and
# `/api/v1/zones/{id}` use) and reads `oracle_zone_levels` (rules v1.4) via
# `zone_levels_surface.get_zone_level_range`.

_ZONE_LEVEL_ID_RE = re.compile(r"\b(?:zone|area)\s+#?(\d+)\b", re.IGNORECASE)
_ZONE_LEVEL_GUARD_RE = re.compile(
    r"\b(?:item\s+level|ilvl|required\s+level|items?|spells?|quests?|npcs?|objects?|mobs?)\b",
    re.IGNORECASE,
)


def _match_zone_pool(conn: sqlite3.Connection, fragment: str) -> list[dict[str, Any]]:
    key = _area_key(_clean_dungeon_fragment(fragment))
    if not key:
        return []
    pool = _area_pool(conn)
    by_id = {int(row["ID"]): row for row in pool}
    matches = [
        row
        for row in pool
        if _area_key(str(row.get("AreaName_lang") or "")) == key
        or _area_key(_clean_dungeon_fragment(str(row.get("AreaName_lang") or ""))) == key
    ]
    if len(matches) <= 1:
        return matches
    candidate_ids = sorted({int(r["ID"]) for r in matches})
    mapped: list[int] = []
    try:
        for zid in candidate_ids:
            count = conn.execute(
                "SELECT COUNT(*) FROM UiMapAssignment WHERE AreaID = ?",
                (zid,),
            ).fetchone()[0]
            if count:
                mapped.append(zid)
    except sqlite3.Error:
        mapped = []
    if len(mapped) == 1:
        candidate_ids = mapped
    return [by_id[zid] for zid in candidate_ids if zid in by_id]


def _parse_zone_level_query(conn: sqlite3.Connection, query: str) -> dict[str, Any] | None:
    if _ZONE_LEVEL_GUARD_RE.search(query):
        return None
    id_match = _ZONE_LEVEL_ID_RE.search(query)
    if id_match and re.search(r"\blevels?\b", query, re.IGNORECASE):
        return {"zone_id": int(id_match.group(1)), "fragment": None}
    for pattern in _DUNGEON_EXPLICIT_RES + _DUNGEON_SOFT_RES:
        m = pattern.search(query.strip())
        if m:
            frag = _clean_dungeon_fragment(m.group(1))
            if not frag:
                return None
            sub_id = _ZONE_LEVEL_ID_RE.fullmatch(frag) or _ZONE_LEVEL_ID_RE.search(frag)
            if sub_id:
                return {"zone_id": int(sub_id.group(1)), "fragment": None}
            if _match_zone_pool(conn, frag):
                return {"zone_id": None, "fragment": frag}
    return None


def _zone_level_answer(
    conn: sqlite3.Connection,
    query: str,
    parsed: dict[str, Any],
    oracle_conn: sqlite3.Connection | None,
) -> dict[str, Any]:
    zone_id = parsed.get("zone_id")
    fragment = parsed.get("fragment")
    if zone_id is None:
        matches = _match_zone_pool(conn, str(fragment or ""))
        if not matches:
            resp = _base_response("zone.level", status="not_found", reason="zone_not_found")
            resp["fragment"] = fragment
            return resp
        if len(matches) > 1:
            candidates = [
                {
                    "kind": "zone",
                    "id": int(z["ID"]),
                    "name": z.get("AreaName_lang"),
                    "fields": {"name": z.get("AreaName_lang")},
                }
                for z in matches
            ]
            resp = _base_response(
                "zone.level",
                status="ambiguous",
                reason="zone_ambiguous",
                candidates=candidates,
            )
            resp["fragment"] = fragment
            return resp
        zone_id = int(matches[0]["ID"])

    resolved = resolve_zone(conn, int(zone_id))
    if resolved.get("state") in ("area_not_in_client_table", "quest_sort"):
        resp = _base_response("zone.level", status="not_found", reason="zone_not_found")
        resp["fragment"] = fragment or f"zone {zone_id}"
        return resp

    zone_name = str(resolved.get("zone_name") or fragment or f"Zone {zone_id}")
    client_build = (schema.meta(conn) or {}).get("build_version")
    lr_info = zone_levels_surface.get_zone_level_range(
        oracle_conn, int(zone_id), client_build=client_build
    )
    state = lr_info.get("state")
    entity = {"kind": "zone", "id": int(zone_id), "name": zone_name}
    prov = {
        "zone": {"source": "client:AreaTable.AreaName_lang", "build": client_build},
    }

    if state == "unavailable":
        resp = _base_response("zone.level", status="clarify", reason="zone_level_layer_unavailable")
        resp.update({
            "entity": entity,
            "fields": {"name": zone_name},
            "missing": ["level_range"],
            "gaps": ["zone_level_layer_unavailable"],
            "empty_text": [],
            "provenance": prov,
        })
        return resp

    if state == "not_derivable":
        resp = _base_response("zone.level", status="not_found", reason="zone_level_not_derivable")
        resp.update({
            "entity": entity,
            "fields": {"name": zone_name},
            "missing": ["level_range"],
            "gaps": ["zone_level_not_derivable"],
            "empty_text": [],
            "provenance": prov,
        })
        return resp

    lr = lr_info["level_range"]
    line = zone_levels_surface.format_level_range_line(lr)
    fields = {
        "name": zone_name,
        "min_level": lr["min"],
        "max_level": lr["max"],
        "method": lr["method"],
        "derivation": lr["derivation"],
        "label": lr["label"],
        "tier": lr["tier"],
        "formula": lr["formula"],
        "sample_n": lr["sample_n"],
        "attribution": lr["attribution"],
        "level_range_line": line,
        "source_build": lr.get("source_build"),
        "rules_version": lr.get("rules_version"),
        "conflicts": lr_info.get("conflicts") or [],
    }
    prov["level_range"] = {
        "source": f"oracle:oracle_zone_levels.{lr['method']}",
        "attribution": lr["attribution"],
        "build": lr.get("source_build") or client_build,
        "rules_version": lr.get("rules_version"),
    }
    resp = _base_response("zone.level", status="answered")
    resp.update({
        "entity": entity,
        "fields": fields,
        "missing": [],
        "gaps": [],
        "empty_text": [],
        "provenance": prov,
    })
    return resp


# --- Item-set queries (ItemSet + ItemSetSpell + ItemSparse / world) ------

_ITEM_SET_ID_RE = re.compile(r"\b(?:item[\s-]+)?set\s*#?(\d+)\b", re.IGNORECASE)
_ITEM_SET_EXPLICIT_RES = (
    re.compile(r"\bitem[\s-]+set\s+(?:of|for\s+)?(?P<frag>.+?)\s*[?.]*$", re.IGNORECASE),
    re.compile(r"\b(?:in|for|of|about)\s+(?:the\s+)?(?:item[\s-]+)?set\s+(?P<frag>.+?)\s*[?.]*$", re.IGNORECASE),
    re.compile(
        r"^(?:what(?:'s|\s+is|\s+are)\s+(?:in\s+|the\s+(?:members|pieces|items|bonuses)\s+(?:of|for|in)\s+)?)"
        r"(?:the\s+)?(?P<frag>.+?)\s+(?:item[\s-]+)?set(?:\s+bonuses?)?\s*[?.]*$",
        re.IGNORECASE,
    ),
    re.compile(r"^(?P<frag>.+?)\s+(?:item[\s-]+)?set\s+(?:bonuses?|members?|pieces?|items?)\s*[?.]*$", re.IGNORECASE),
    re.compile(
        r"^(?:what(?:'s|\s+is|\s+are)\s+(?:the\s+)?(?:set\s+)?bonuses?\s+(?:of|for)\s+)"
        r"(?:the\s+)?(?P<frag>.+?)\s*[?.]*$",
        re.IGNORECASE,
    ),
)
_ITEM_SET_TAIL_STRIP_RE = re.compile(
    r"\s+(?:and\s+what\s+are\s+(?:the|its)\s+(?:set\s+)?(?:bonuses?|members?|pieces?|items?)|"
    r"(?:set\s+)?bonuses?|members?|pieces?|items?)\s*$",
    re.IGNORECASE,
)


def _clean_item_set_fragment(fragment: str) -> str:
    text = fragment.strip().strip(" ?.\"'")
    for _ in range(2):
        cleaned = _ITEM_SET_TAIL_STRIP_RE.sub("", text).strip(" ?.\"'")
        if cleaned == text:
            break
        text = cleaned
    text = re.sub(r"^(?:the|an?)\s+", "", text, flags=re.IGNORECASE)
    text = re.sub(r"\s+(?:item[\s-]+)?set$", "", text, flags=re.IGNORECASE)
    return text.strip(" ?.\"'")


def _parse_item_set_query(query: str) -> dict[str, Any] | None:
    text = query.strip()
    id_match = _ITEM_SET_ID_RE.search(text)
    if id_match:
        return {"set_id": int(id_match.group(1)), "fragment": None}
    for pattern in _ITEM_SET_EXPLICIT_RES:
        m = pattern.search(text)
        if m:
            frag = _clean_item_set_fragment(m.group("frag"))
            if not frag:
                return None
            if frag.isdigit():
                return {"set_id": int(frag), "fragment": None}
            return {"set_id": None, "fragment": frag}
    return None


def _match_item_sets(conn: sqlite3.Connection, fragment: str) -> list[dict[str, Any]]:
    has_table = conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'ItemSet'"
    ).fetchone() is not None
    if not has_table or not fragment:
        return []
    exact = conn.execute(
        "SELECT ID, Name_lang FROM ItemSet WHERE Name_lang IS NOT NULL AND LOWER(Name_lang) = LOWER(?) ORDER BY ID",
        (fragment,),
    ).fetchall()
    if exact:
        return [{"id": int(r["ID"]), "name": r["Name_lang"]} for r in exact]
    like_rows = conn.execute(
        "SELECT ID, Name_lang FROM ItemSet WHERE Name_lang IS NOT NULL AND Name_lang LIKE ? ESCAPE '\\' ORDER BY ID",
        (_like_pattern(fragment),),
    ).fetchall()
    return [{"id": int(r["ID"]), "name": r["Name_lang"]} for r in like_rows]


def _item_set_answer(
    conn: sqlite3.Connection,
    query: str,
    parsed: dict[str, Any],
    world_conn: sqlite3.Connection | None = None,
) -> dict[str, Any]:
    set_id = parsed.get("set_id")
    fragment = parsed.get("fragment")
    if set_id is None:
        matches = _match_item_sets(conn, str(fragment or ""))
        if not matches:
            resp = _base_response("item_set", status="not_found", reason="item_set_not_found")
            resp["fragment"] = fragment
            return resp
        if len(matches) > 1:
            candidates = [
                {
                    "kind": "item_set",
                    "id": int(m["id"]),
                    "name": m.get("name"),
                    "fields": {"name": m.get("name")},
                }
                for m in matches
            ]
            resp = _base_response(
                "item_set",
                status="ambiguous",
                reason="item_set_ambiguous",
                candidates=candidates,
            )
            resp["fragment"] = fragment
            return resp
        set_id = int(matches[0]["id"])

    rec = schema.item_set(conn, world_conn, int(set_id))
    if rec["availability"] == "not_available":
        resp = _base_response("item_set", status="not_found", reason="item_set_not_found")
        resp["fragment"] = fragment or f"set {set_id}"
        return resp

    fields = rec["fields"]
    missing = rec["missing"]
    status = "partial" if missing else "answered"
    resp = _base_response("item_set", [rec], status=status)
    resp.update({
        "entity": {"kind": "item_set", "id": rec["id"], "name": fields.get("name")},
        "fields": fields,
        "missing": missing,
        "empty_text": [],
        "provenance": rec["provenance"],
        "world": rec.get("world"),
    })
    return resp


# --- Reputation overview intent (corpus card 7, owner ruling R2) ---

_REPUTATION_ROW_CAP = 50
_REPUTATION_CONFLICT_CAP = 50
_REPUTATION_REQUIREMENT_GUARD_RE = re.compile(
    r"\b(?:needed|required|requires?|standing\s+does)\b.*\b(?:reputation|rep)\b"
    r"|\b(?:reputation|rep)\b.*\b(?:needed|required|requires?)\b",
    re.IGNORECASE,
)
_REPUTATION_NO_FACTION_RES = (
    re.compile(r"^(?:which|what)\s+factions?(?:\s+and\s+what\s+rewards?)?\s*[?.!]*$", re.IGNORECASE),
    re.compile(r"^(?:reputation|reputation\s+overview|factions?)\s*[?.!]*$", re.IGNORECASE),
)
_REPUTATION_FACTION_ID_RE = re.compile(r"\bfaction\s+#?(\d+)\b", re.IGNORECASE)
_REPUTATION_EXPLICIT_RES = (
    re.compile(r"^(?:tell\s+me\s+about\s+)?faction\s+(?P<frag>.+?)\s*[?.!]*$", re.IGNORECASE),
    re.compile(
        r"^(?:what(?:'s|\s+is)?\s+(?:the\s+)?)?reputation\s+(?:overview\s+)?(?:for|with|of)\s+(?P<frag>.+?)\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^(?:which|what)\s+(?:quests?\s+)?give\s+(?P<frag>.+?)\s+(?:reputation|rep)\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^(?:which|what)\s+faction\s+(?:gives|has|grants|rewards)\s+(?P<frag>.+?)\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^(?:what\s+(?:rep(?:utation)?\s+)?rewards?\s+does\s+)(?P<frag>.+?)\s+(?:give|have|grant|offer)\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^(?P<frag>.+?)\s+(?:reputation|rep)(?:\s+(?:overview|rewards?|quests?))?\s*[?.!]*$",
        re.IGNORECASE,
    ),
)


def _clean_faction_fragment(fragment: str) -> str:
    cleaned = fragment.strip(" ?.!\"'")
    cleaned = re.sub(r"^(?:the)\s+", "", cleaned, flags=re.IGNORECASE)
    cleaned = re.sub(r"\s+(?:faction|reputation|rep|rewards?|overview)$", "", cleaned, flags=re.IGNORECASE)
    return cleaned.strip(" ?.!\"'")


def _parse_reputation_query(query: str) -> dict[str, Any] | None:
    text = query.strip()
    if not text:
        return None
    if _REPUTATION_REQUIREMENT_GUARD_RE.search(text):
        return None
    for pattern in _REPUTATION_NO_FACTION_RES:
        if pattern.match(text):
            return {"faction_id": None, "fragment": None, "clarify_no_faction": True}
    id_match = _REPUTATION_FACTION_ID_RE.search(text)
    if id_match:
        return {"faction_id": int(id_match.group(1)), "fragment": None, "clarify_no_faction": False}
    for pattern in _REPUTATION_EXPLICIT_RES:
        m = pattern.match(text)
        if m:
            frag = _clean_faction_fragment(m.group("frag"))
            if not frag or frag.lower() in ("rewards", "reward", "reputation", "rep", "faction", "factions"):
                return {"faction_id": None, "fragment": None, "clarify_no_faction": True}
            if frag.isdigit():
                return {"faction_id": int(frag), "fragment": None, "clarify_no_faction": False}
            return {"faction_id": None, "fragment": frag, "clarify_no_faction": False}
    return None


def _faction_table_columns(conn: sqlite3.Connection, table: str) -> set[str]:
    try:
        return {str(r[1]) for r in conn.execute(f"PRAGMA table_info({table})")}
    except sqlite3.Error:
        return set()


def _rep_parse_quest_pairs(raw: object) -> list[tuple[int, float | int]]:
    if raw is None or raw == "":
        return []
    val = raw
    if isinstance(raw, str):
        try:
            val = json.loads(raw)
        except (ValueError, TypeError):
            return []
    if not isinstance(val, list):
        return []
    pairs: list[tuple[int, float | int]] = []
    for item in val:
        if isinstance(item, dict):
            fid = item.get("faction_id", item.get("faction"))
            amt = item.get("amount")
            if isinstance(fid, int) and not isinstance(fid, bool) and isinstance(amt, (int, float)) and not isinstance(amt, bool):
                pairs.append((fid, amt))
        elif isinstance(item, (list, tuple)) and len(item) == 2:
            fid, amt = item[0], item[1]
            if isinstance(fid, int) and not isinstance(fid, bool) and isinstance(amt, (int, float)) and not isinstance(amt, bool):
                pairs.append((fid, amt))
    return pairs


def _rep_clarify_candidates(conn: sqlite3.Connection, limit: int = 8) -> list[dict[str, Any]]:
    cols = _faction_table_columns(conn, "Faction")
    if not {"ID", "Name_lang"}.issubset(cols):
        return []
    order = "ORDER BY ReputationIndex DESC, ID ASC" if "ReputationIndex" in cols else "ORDER BY ID ASC"
    where = "WHERE Name_lang IS NOT NULL AND Name_lang != ''"
    if "ReputationIndex" in cols:
        where += " AND ReputationIndex >= 0"
    rows = conn.execute(f"SELECT ID, Name_lang FROM Faction {where} {order} LIMIT ?", (limit,)).fetchall()
    return [
        {"kind": "faction", "id": int(r["ID"]), "name": str(r["Name_lang"]), "fields": {"name": str(r["Name_lang"])}}
        for r in rows
    ]


def _resolve_faction(
    conn: sqlite3.Connection, faction_id: int | None, fragment: str | None
) -> dict[str, Any]:
    cols = _faction_table_columns(conn, "Faction")
    if not {"ID", "Name_lang"}.issubset(cols):
        return {"status": "clarify", "reason": "faction_table_unavailable"}
    wanted = ["ID", "Name_lang", "Description_lang", "ReputationIndex", "ParentFactionID"]
    sel = [c for c in wanted if c in cols]
    if faction_id is not None:
        row = conn.execute(f"SELECT {', '.join(sel)} FROM Faction WHERE ID = ?", (faction_id,)).fetchone()
        if row is None:
            return {"status": "not_found", "reason": "faction_not_found"}
        return {"status": "ok", "row": dict(row)}
    frag = str(fragment or "").strip()
    if not frag:
        return {"status": "clarify", "reason": "faction_not_specified", "candidates": _rep_clarify_candidates(conn)}
    exact = conn.execute(
        f"SELECT {', '.join(sel)} FROM Faction WHERE Name_lang IS NOT NULL AND LOWER(Name_lang) = LOWER(?) ORDER BY ID",
        (frag,),
    ).fetchall()
    if len(exact) == 1:
        return {"status": "ok", "row": dict(exact[0])}
    if len(exact) > 1:
        return {
            "status": "ambiguous",
            "reason": "faction_ambiguous",
            "candidates": [
                {"kind": "faction", "id": int(r["ID"]), "name": str(r["Name_lang"]), "fields": {"name": str(r["Name_lang"])}}
                for r in exact
            ],
        }
    like_rows = conn.execute(
        f"SELECT {', '.join(sel)} FROM Faction WHERE Name_lang IS NOT NULL AND Name_lang LIKE ? ESCAPE '\\' ORDER BY ID",
        (_like_pattern(frag),),
    ).fetchall()
    if len(like_rows) == 1:
        return {"status": "ok", "row": dict(like_rows[0])}
    if len(like_rows) > 1:
        return {
            "status": "ambiguous",
            "reason": "faction_ambiguous",
            "candidates": [
                {"kind": "faction", "id": int(r["ID"]), "name": str(r["Name_lang"]), "fields": {"name": str(r["Name_lang"])}}
                for r in like_rows
            ],
        }
    return {"status": "not_found", "reason": "faction_not_found"}


def _reputation_answer(
    conn: sqlite3.Connection,
    parsed: dict[str, Any],
    oracle_conn: sqlite3.Connection | None = None,
) -> dict[str, Any]:
    if parsed.get("clarify_no_faction"):
        return _base_response(
            "reputation",
            status="clarify",
            reason="faction_not_specified",
            candidates=_rep_clarify_candidates(conn),
        )
    resolved = _resolve_faction(conn, parsed.get("faction_id"), parsed.get("fragment"))
    if resolved["status"] != "ok":
        return _base_response(
            "reputation",
            status=resolved["status"],
            reason=resolved.get("reason"),
            candidates=resolved.get("candidates"),
        )

    frow = resolved["row"]
    fid = int(frow["ID"])
    name_raw = frow.get("Name_lang")
    fname = str(name_raw) if isinstance(name_raw, str) and name_raw != "" else None
    desc = frow.get("Description_lang")
    if desc is None:
        desc_state = "missing"
    elif desc == "":
        desc_state = "empty"
    else:
        desc_state = "present"
    rep_index = frow.get("ReputationIndex")
    parent_id = int(frow["ParentFactionID"]) if isinstance(frow.get("ParentFactionID"), int) else 0
    parent_name: str | None = None
    if parent_id:
        prow = conn.execute("SELECT Name_lang FROM Faction WHERE ID = ?", (parent_id,)).fetchone()
        if prow is not None and isinstance(prow["Name_lang"], str) and prow["Name_lang"] != "":
            parent_name = prow["Name_lang"]

    ft_cols = _faction_table_columns(conn, "FactionTemplate")
    template_rows = 0
    if "Faction" in ft_cols:
        r_tpl = conn.execute("SELECT COUNT(*) FROM FactionTemplate WHERE Faction = ?", (fid,)).fetchone()
        template_rows = int(r_tpl[0]) if r_tpl else 0

    sparse_cols = _faction_table_columns(conn, "ItemSparse")
    item_links: list[dict[str, Any]] = []
    item_link_rows = 0
    if {"ID", "MinFactionID"}.issubset(sparse_cols):
        r_cnt = conn.execute("SELECT COUNT(*) FROM ItemSparse WHERE MinFactionID = ?", (fid,)).fetchone()
        item_link_rows = int(r_cnt[0]) if r_cnt else 0
        name_expr = "Display_lang" if "Display_lang" in sparse_cols else "NULL"
        for r_item in conn.execute(
            f"SELECT ID, {name_expr} FROM ItemSparse WHERE MinFactionID = ? ORDER BY ID ASC LIMIT ?",
            (fid, _REPUTATION_ROW_CAP),
        ):
            iname = r_item[1] if isinstance(r_item[1], str) and r_item[1] != "" else None
            item_links.append({"id": int(r_item[0]), "name": iname})

    meta = schema.meta(conn)
    client_build = meta.get("build_version")
    client_locale = meta.get("locale")

    missing: list[str] = []
    if fname is None:
        missing.append("name")
    if desc_state == "missing":
        missing.append("description")
    if parent_id and parent_name is None:
        missing.append("parent_name")

    oracle_cols = _faction_table_columns(oracle_conn, "quests") if oracle_conn is not None else set()
    oracle_available = oracle_conn is not None and {"id", "reputation_rewards"}.issubset(oracle_cols)

    all_reward_rows: list[dict[str, Any]] = []
    all_conflicts: list[dict[str, Any]] = []
    served_layers: set[str] = set()
    conflict_layers: set[str] = set()
    rules_version: str | None = None
    quest_titles: dict[int, str | None] = {}

    if oracle_available:
        assert oracle_conn is not None
        # Per-faction conflict drawer (R2): inspect only conflicts involving this faction.
        conflicted_qids: set[int] = set()
        if _faction_table_columns(oracle_conn, "oracle_conflicts"):
            c_cols = _faction_table_columns(oracle_conn, "oracle_conflicts")
            where_c = "WHERE field = 'reputation_rewards'"
            if "kind" in c_cols:
                where_c += " AND kind = 'quest'"
            c_sel = [c for c in ("entity_id", "chosen_layer", "chosen_value", "chosen_build", "other_layer", "other_value", "other_build", "rules_version") if c in c_cols]
            if {"entity_id", "chosen_value", "other_value"}.issubset(c_sel):
                for crow in oracle_conn.execute(f"SELECT {', '.join(c_sel)} FROM oracle_conflicts {where_c} ORDER BY entity_id ASC"):
                    cd = dict(crow)
                    qid = cd.get("entity_id")
                    if not isinstance(qid, int):
                        continue
                    cmap = dict(_rep_parse_quest_pairs(cd.get("chosen_value")))
                    omap = dict(_rep_parse_quest_pairs(cd.get("other_value")))
                    c_amt = cmap.get(fid)
                    o_amt = omap.get(fid)
                    if c_amt is None and o_amt is None:
                        continue
                    if c_amt == o_amt:
                        # Both layers agree for this faction — reads clean.
                        continue
                    conflicted_qids.add(qid)
                    chosen_layer = str(cd.get("chosen_layer") or "world:questie")
                    other_layer = str(cd.get("other_layer") or "world:polestar")
                    conflict_layers.add(chosen_layer)
                    conflict_layers.add(other_layer)
                    if rules_version is None and cd.get("rules_version") is not None:
                        rules_version = str(cd.get("rules_version"))
                    all_conflicts.append({
                        "quest_id": qid,
                        "quest_title": None,
                        "chosen_layer": chosen_layer,
                        "chosen_build": cd.get("chosen_build"),
                        "chosen_amount": c_amt,
                        "other_layer": other_layer,
                        "other_build": cd.get("other_build"),
                        "other_amount": o_amt,
                    })

        q_sel = [c for c in ("id", "title", "level", "zone", "reputation_rewards", "reputation_rewards_src") if c in oracle_cols]
        for qrow in oracle_conn.execute(f"SELECT {', '.join(q_sel)} FROM quests ORDER BY id ASC"):
            qd = dict(qrow)
            qid = qd.get("id")
            if not isinstance(qid, int):
                continue
            qtitle = qd.get("title") if isinstance(qd.get("title"), str) and qd.get("title") != "" else None
            quest_titles[qid] = qtitle
            pairs = _rep_parse_quest_pairs(qd.get("reputation_rewards"))
            if not pairs:
                continue
            match_amt = next((amt for pfid, amt in pairs if pfid == fid), None)
            if match_amt is None:
                continue
            layer = str(qd.get("reputation_rewards_src") or "world:questie")
            served_layers.add(layer)
            is_conf = qid in conflicted_qids
            all_reward_rows.append({
                "quest_id": qid,
                "quest_title": qtitle,
                "level": qd.get("level") if isinstance(qd.get("level"), int) else None,
                "zone_id": qd.get("zone") if isinstance(qd.get("zone"), int) else None,
                "amount": match_amt,
                "layer": layer,
                "agreed": not is_conf,
                "conflict": is_conf,
            })

        for c in all_conflicts:
            c["quest_title"] = quest_titles.get(c["quest_id"])

    if not oracle_available:
        missing.append("reputation_rewards")
        avail = "unavailable"
        gap_pairs: list[tuple[str, int | None]] = [("oracle_unavailable", None)]
        reason: str | None = "oracle_unavailable"
        status = "partial"
    else:
        gap_pairs = []
        if all_conflicts:
            gap_pairs.append(("rep_reward_conflicts", len(all_conflicts)))
        if not all_reward_rows and not all_conflicts:
            gap_pairs.append(("no_rep_rewards_recorded", 0))
        if all_conflicts or missing:
            avail = "partial"
            status = "partial"
        elif not all_reward_rows:
            avail = "empty"
            status = "answered"
        else:
            avail = "available"
            status = "answered"
        reason = None

    served_layer_label = ", ".join(sorted(served_layers)) if served_layers else ("world:questie" if oracle_available else None)
    shown_rows, truncated = _cap_view_rows(all_reward_rows, _REPUTATION_ROW_CAP)
    shown_conflicts, conflicts_truncated = _cap_view_rows(all_conflicts, _REPUTATION_CONFLICT_CAP)

    prov_labels = [f"client:Faction ({client_build or 'unknown'})"]
    if oracle_available:
        prov_labels.append(f"oracle:quests.reputation_rewards ({served_layer_label or 'world:questie'})")
    if all_conflicts:
        prov_labels.append(f"oracle:oracle_conflicts ({' vs '.join(sorted(conflict_layers))})")

    faction_label = fname or f"Faction #{fid}"
    if not oracle_available:
        alt = f"{faction_label}: oracle reputation-reward layer unavailable."
    elif all_conflicts:
        alt = f"{faction_label}: {len(all_reward_rows)} rep quests, {len(all_conflicts)} per-faction conflicts."
    else:
        alt = f"{faction_label}: {len(all_reward_rows)} rep quests."

    view = {
        "kind": "reputation",
        "cap": _REPUTATION_ROW_CAP,
        "conflict_cap": _REPUTATION_CONFLICT_CAP,
        "faction": {
            "id": fid,
            "name": fname,
            "description": desc,
            "description_state": desc_state,
            "reputation_index": rep_index,
            "parent_id": parent_id,
            "parent_name": parent_name,
            "template_rows": template_rows,
            "item_link_rows": item_link_rows,
            "item_links": item_links,
        },
        "availability": avail,
        "served_layer": served_layer_label,
        "rows": shown_rows,
        "total_matching": len(all_reward_rows),
        "truncated": truncated,
        "conflicts": shown_conflicts,
        "conflicts_total": len(all_conflicts),
        "conflicts_truncated": conflicts_truncated,
        "gaps": _view_gap_list(gap_pairs),
        "provenance": prov_labels,
        "alt": alt[:240],
    }

    rec = {
        "kind": "faction",
        "id": fid,
        "build": client_build,
        "locale": client_locale,
        "fields": {"name": fname, "reputation_index": rep_index},
        "provenance": {
            "faction": {
                "layer": "client",
                "source": "client:Faction",
                "build": client_build,
                "locale": client_locale,
            }
        },
    }
    resp = _base_response("reputation", [rec], status=status, reason=reason)
    resp.update({
        "entity": {"kind": "faction", "id": fid, "name": fname},
        "fields": {
            "name": fname,
            "reputation_index": rep_index,
            "parent_id": parent_id,
            "parent_name": parent_name,
            "template_rows": template_rows,
            "item_link_rows": item_link_rows,
            "rep_quest_count": len(all_reward_rows),
            "conflict_count": len(all_conflicts),
            "served_layer": served_layer_label,
            "availability": avail,
        },
        "missing": missing,
        "empty_text": ["description"] if desc_state == "empty" else [],
        "view": view,
        "provenance": {
            "faction": rec["provenance"]["faction"],
            "reputation_rewards": {
                "source": "oracle:quests.reputation_rewards",
                "served_layer": served_layer_label,
                "conflict_layers": sorted(conflict_layers),
                "rules_version": rules_version,
                "status": "available" if oracle_available else "not_available",
            },
        },
    })
    return resp


# --- Diff routing intent ("what changed between Classic Era and Forever?" -> /diff) ---

_DIFF_QUERY_RES = (
    re.compile(r"\bwhat(?:'s|\s+is|\s+has)?\s+changed\b", re.IGNORECASE),
    re.compile(r"\bwhat(?:'s|\s+is)\s+new\s+in\s+(?:forever|this\s+build)\b", re.IGNORECASE),
    re.compile(r"\b(?:diff|changes?|differences?)\s+(?:between\s+)?(?:classic\s+era|era|forever|builds?)\b", re.IGNORECASE),
    re.compile(r"\bcompare\s+(?:classic\s+era|era)\s+(?:and|vs|versus|with|to)\s+(?:forever|live)\b", re.IGNORECASE),
    re.compile(r"\bcompare\s+(?:forever|live)\s+(?:and|vs|versus|with|to)\s+(?:classic\s+era|era)\b", re.IGNORECASE),
    re.compile(r"^(?:show\s+|open\s+)?/diff$", re.IGNORECASE),
)


def _parse_diff_query(query: str) -> dict[str, Any] | None:
    text = query.strip()
    for pattern in _DIFF_QUERY_RES:
        if pattern.search(text):
            return {"url": "/diff"}
    return None


def _diff_answer(
    conn: sqlite3.Connection,
    query: str,
    parsed: dict[str, Any],
    diff_store: Any = None,
) -> dict[str, Any]:
    meta_row = schema.meta(conn)
    build_info = {
        "version": meta_row.get("build_version"),
        "build_key": meta_row.get("build_key"),
        "locale": meta_row.get("locale"),
        "source": meta_row.get("source"),
    }
    url = parsed.get("url") or "/diff"
    if diff_store is None:
        resp = _base_response("diff", status="partial")
        resp.update({
            "build": build_info,
            "hotfix": {"status": meta_row.get("dbcache_status") or "not_recorded"},
            "fields": {"url": url},
            "missing": ["diff_db"],
            "empty_text": [],
            "gaps": ["diff_db_not_attached"],
            "provenance": {
                "url": {
                    "layer": "route",
                    "source": "server:/diff",
                    "build": build_info.get("version"),
                    "status": "available",
                },
                "diff_db": {
                    "layer": "diff",
                    "source": "diff_db",
                    "status": "not_available",
                    "reason_code": "diff_db_not_attached",
                },
            },
        })
        return resp

    live_pin = diff_store.live_pin
    era_pin = diff_store.era_pin
    kinds = diff_store.kind_summary()
    served_build = schema.normalize_client_build(meta_row.get("build_version"))
    stale = diff_store.stale_vs_manifest(served_build)
    fields = {
        "url": url,
        "live_build": live_pin.get("version"),
        "live_product": live_pin.get("product"),
        "era_build": era_pin.get("version"),
        "era_product": era_pin.get("product"),
        "kinds": kinds,
        "stale_vs_manifest": stale,
    }
    resp = _base_response("diff", status="answered")
    resp.update({
        "build": build_info,
        "hotfix": {"status": meta_row.get("dbcache_status") or "not_recorded"},
        "fields": fields,
        "missing": [],
        "empty_text": [],
        "gaps": ["diff_stale_vs_manifest"] if stale else [],
        "provenance": {
            "diff": {
                "layer": "diff",
                "source": f"diff:{live_pin.get('file_name')} vs {era_pin.get('file_name')}",
                "live_build": live_pin.get("version"),
                "era_build": era_pin.get('version'),
                "locale": live_pin.get("locale"),
                "status": "available",
            }
        },
    })
    return resp


# --- Route queries (directed flight path over client taxi tables) --------
#
# Deterministic, client-only: TaxiNodes / TaxiPath / TaxiPathNode from the
# pinned export, projected with the shared rotated frame
# (zone_map.world_to_uimap_pct) onto the continent UiMap. A route exists
# only when a directed path of at most _ROUTE_MAX_LEGS legs exists; no path
# is an honest not_found (never clarify, never a drawn line). There is no
# flight time/ETA in the data (TaxiPathNode.Delay is 0 on all but 29 of
# 10,965 rows) and TaxiPath.Cost is currency, not time -- both are named as
# gaps, never filled in. Paths referencing missing nodes (14 in the pinned
# export) and the one path with no path-node rows are skipped, never
# invented. Legs are chosen by fewest-legs BFS, ties by path id; that is a
# deterministic search order, not a "fastest/shortest" claim.

_ROUTE_MAX_LEGS = 4
_ROUTE_VERB = (
    r"(?:how do i get|how can i get|how to get|get|fly|travel|route|"
    r"flight(?:\s+path)?|taxi(?:\s+(?:path|route))?)"
)
_ROUTE_TO_RE = re.compile(
    r"(?:^|\b)" + _ROUTE_VERB + r"\s+from\s+(?P<frm>.+?)\s+to\s+(?P<to>.+?)\s*[?.]*$",
    re.IGNORECASE,
)
_ROUTE_BARE_RE = re.compile(r"^from\s+(?P<frm>.+?)\s+to\s+(?P<to>.+?)\s*[?.]*$", re.IGNORECASE)
_ROUTE_FROM_ONLY_RE = re.compile(
    r"(?:^|\b)" + _ROUTE_VERB + r"\s+from\s+(?P<frm>.+?)\s*[?.]*$", re.IGNORECASE
)


def _route_clean_fragment(fragment: str) -> str:
    text = fragment.strip().strip(" ?.\"'")
    text = re.sub(r"^(?:the|a|an)\s+", "", text, flags=re.IGNORECASE)
    return text.strip(" ?.")


def _parse_route_query(query: str) -> dict[str, Any] | None:
    """Parse an explicit flight-route intent, or None when not one.

    Requires a route verb plus `from`; a bare `from` with no destination is
    a route intent missing its destination (clarify), never a guess.
    """
    text = query.strip()
    match = _ROUTE_TO_RE.search(text) or _ROUTE_BARE_RE.match(text)
    if match:
        frm = _route_clean_fragment(match.group("frm"))
        to = _route_clean_fragment(match.group("to"))
        if frm:
            return {"from_fragment": frm, "to_fragment": to or None}
        return None
    match = _ROUTE_FROM_ONLY_RE.search(text)
    if match:
        frm = _route_clean_fragment(match.group("frm"))
        if frm:
            return {"from_fragment": frm, "to_fragment": None}
    return None


def _route_nodes(conn: sqlite3.Connection) -> list[dict[str, Any]]:
    try:
        rows = conn.execute(
            "SELECT ID, Name_lang, Pos_0, Pos_1, Pos_2, ContinentID "
            "FROM TaxiNodes ORDER BY ID"
        ).fetchall()
    except sqlite3.Error:
        return []
    return [dict(row) for row in rows]


def _route_resolve_place(
    nodes: list[dict[str, Any]], fragment: str
) -> tuple[dict[str, Any] | None, list[dict[str, Any]]]:
    """Resolve a typed place to one TaxiNode: (node, candidates).

    Exact full name, then exact head name (before the comma, so
    "Stormwind" is "Stormwind, Elwynn" and never a Transport node), then a
    unique substring. Anything else is not_found or ambiguous -- never a
    guessed node.
    """
    key = _area_key(fragment)
    if not key:
        return None, []

    def head(node: dict[str, Any]) -> str:
        return _area_key((node.get("Name_lang") or "").split(",")[0])

    def full(node: dict[str, Any]) -> str:
        return _area_key(node.get("Name_lang") or "")

    for predicate in (
        lambda n: full(n) == key,
        lambda n: head(n) == key,
    ):
        hits = [n for n in nodes if predicate(n)]
        if len(hits) == 1:
            return hits[0], hits
        if len(hits) > 1:
            return None, hits
    hits = [n for n in nodes if key in head(n) or key in full(n)]
    if len(hits) == 1:
        return hits[0], hits
    return None, hits


def _route_adjacency(
    conn: sqlite3.Connection, node_ids: set[int]
) -> dict[int, list[tuple[int, int]]]:
    """Directed edges: from_node -> [(path_id, to_node)] sorted by path id.

    Paths referencing missing nodes, self-loops, and paths with no
    TaxiPathNode rows are skipped without crashing.
    """
    try:
        with_points = {
            int(row[0])
            for row in conn.execute("SELECT DISTINCT PathID FROM TaxiPathNode")
        }
        rows = conn.execute(
            "SELECT ID, FromTaxiNode, ToTaxiNode FROM TaxiPath ORDER BY ID"
        ).fetchall()
    except sqlite3.Error:
        return {}
    adjacency: dict[int, list[tuple[int, int]]] = {}
    for row in rows:
        path_id, frm, to = int(row["ID"]), row["FromTaxiNode"], row["ToTaxiNode"]
        if frm is None or to is None:
            continue
        frm, to = int(frm), int(to)
        if frm == to or frm not in node_ids or to not in node_ids:
            continue
        if path_id not in with_points:
            continue
        adjacency.setdefault(frm, []).append((path_id, to))
    return adjacency


def _route_bfs(
    adjacency: dict[int, list[tuple[int, int]]], src: int, dst: int
) -> list[tuple[int, int, int]] | None:
    """Fewest-legs directed path [(path_id, from, to)], ties by path id."""
    if src == dst:
        return []
    from collections import deque

    queue: deque[tuple[int, list[tuple[int, int, int]]]] = deque([(src, [])])
    seen = {src}
    while queue:
        node, path = queue.popleft()
        if len(path) >= _ROUTE_MAX_LEGS:
            continue
        for path_id, nxt in adjacency.get(node, []):
            if nxt in seen:
                continue
            seen.add(nxt)
            candidate = path + [(path_id, node, nxt)]
            if nxt == dst:
                return candidate
            queue.append((nxt, candidate))
    return None


def _route_continent_map(
    conn: sqlite3.Connection, continent_id: Any
) -> dict[str, Any] | None:
    """Continent UiMap assignment (AreaID 0, MapID = continent) + region."""
    if continent_id is None:
        return None
    queries = (
        "SELECT a.UiMapID, a.Region_0, a.Region_1, a.Region_3, a.Region_4 "
        "FROM UiMapAssignment a JOIN UiMap u ON u.ID = a.UiMapID "
        "WHERE a.AreaID = 0 AND a.MapID = ? AND u.ParentUiMapID = 947 "
        "ORDER BY a.UiMapID LIMIT 1",
        "SELECT a.UiMapID, a.Region_0, a.Region_1, a.Region_3, a.Region_4 "
        "FROM UiMapAssignment a WHERE a.AreaID = 0 AND a.MapID = ? "
        "ORDER BY a.UiMapID LIMIT 1",
    )
    row = None
    for sql in queries:
        try:
            row = conn.execute(sql, (continent_id,)).fetchone()
        except sqlite3.Error:
            return None
        if row is not None:
            break
    if row is None:
        return None
    uimap_id = int(row["UiMapID"])
    name = None
    try:
        nrow = conn.execute(
            "SELECT Name_lang FROM UiMap WHERE ID = ?", (uimap_id,)
        ).fetchone()
        name = nrow["Name_lang"] if nrow is not None else None
    except sqlite3.Error:
        pass
    return {
        "id": uimap_id,
        "name": name,
        "region": (
            float(row["Region_0"]), float(row["Region_1"]),
            float(row["Region_3"]), float(row["Region_4"]),
        ),
    }


def _route_project(
    region: tuple[float, float, float, float], world_x: Any, world_y: Any
) -> list[float]:
    x_pct, y_pct = world_to_uimap_pct(region, float(world_x), float(world_y))
    return [round(x_pct, 2), round(y_pct, 2)]


def _route_answer(
    conn: sqlite3.Connection, parsed: dict[str, Any]
) -> dict[str, Any]:
    meta = schema.meta(conn)
    build = meta.get("build_version")
    prov_label = (
        f"client TaxiNodes/TaxiPath/TaxiPathNode {build} · client precision"
        if build else "client TaxiNodes/TaxiPath/TaxiPathNode · client precision"
    )

    def finish(status: str, reason: str | None, route_meta: dict[str, Any],
               view: dict[str, Any] | None = None,
               candidates: list[dict[str, Any]] | None = None) -> dict[str, Any]:
        response = _base_response(
            "route_flight", status=status, reason=reason, candidates=candidates
        )
        response["route"] = route_meta
        response["missing"] = []
        if view is not None:
            response["view"] = view
            response["gaps"] = [g["code"] for g in view["gaps"]]
        else:
            response["gaps"] = [reason] if reason else []
        return response

    route_meta: dict[str, Any] = {
        "from_fragment": parsed.get("from_fragment"),
        "to_fragment": parsed.get("to_fragment"),
        "from_name": None,
        "to_name": None,
    }
    if not parsed.get("to_fragment"):
        return finish("clarify", "route_missing_destination", route_meta)

    nodes = _route_nodes(conn)
    from_node, from_cands = _route_resolve_place(nodes, parsed["from_fragment"])
    to_node, to_cands = _route_resolve_place(nodes, parsed["to_fragment"])
    if from_node is not None:
        route_meta["from_name"] = from_node.get("Name_lang")
    if to_node is not None:
        route_meta["to_name"] = to_node.get("Name_lang")
    if from_node is None and len(from_cands) > 1:
        return finish("ambiguous", "route_place_ambiguous", route_meta,
                      candidates=[{"kind": "taxi_node", "id": int(c["ID"]),
                                   "name": c.get("Name_lang")} for c in from_cands])
    if from_node is None:
        return finish("not_found", "route_place_not_found", route_meta)
    if to_node is None and len(to_cands) > 1:
        return finish("ambiguous", "route_place_ambiguous", route_meta,
                      candidates=[{"kind": "taxi_node", "id": int(c["ID"]),
                                   "name": c.get("Name_lang")} for c in to_cands])
    if to_node is None:
        return finish("not_found", "route_place_not_found", route_meta)

    src, dst = int(from_node["ID"]), int(to_node["ID"])
    adjacency = _route_adjacency(conn, {int(n["ID"]) for n in nodes})
    legs_path = _route_bfs(adjacency, src, dst)
    if legs_path is None:
        return finish("not_found", "route_no_path", route_meta)

    by_id = {int(n["ID"]): n for n in nodes}
    continents = {by_id[s].get("ContinentID") for _p, s, _t in legs_path}
    continents |= {by_id[t].get("ContinentID") for _p, _s, t in legs_path}
    continents.add(from_node.get("ContinentID"))
    continents.add(to_node.get("ContinentID"))
    if len(continents) > 1:
        return finish("not_found", "route_cross_map", route_meta)
    cmap = _route_continent_map(conn, from_node.get("ContinentID"))
    if cmap is None:
        return finish("not_found", "route_cross_map", route_meta)
    region = cmap["region"]

    legs: list[dict[str, Any]] = []
    rows_out: list[dict[str, Any]] = []
    for index, (path_id, frm, to) in enumerate(legs_path, 1):
        try:
            prow = conn.execute(
                "SELECT Cost FROM TaxiPath WHERE ID = ?", (path_id,)
            ).fetchone()
            cost = prow["Cost"] if prow is not None else None
            points_rows = conn.execute(
                "SELECT Loc_0, Loc_1, Loc_2 FROM TaxiPathNode WHERE PathID = ? "
                "ORDER BY NodeIndex", (path_id,),
            ).fetchall()
        except sqlite3.Error:
            return finish("not_found", "route_no_path", route_meta)
        points = [_route_project(region, r["Loc_0"], r["Loc_1"]) for r in points_rows]
        length = 0.0
        prev = None
        for r in points_rows:
            cur = (float(r["Loc_0"] or 0), float(r["Loc_1"] or 0), float(r["Loc_2"] or 0))
            if prev is not None:
                length += sum((a - b) ** 2 for a, b in zip(cur, prev)) ** 0.5
            prev = cur
        length = round(length, 1)
        from_name = by_id[frm].get("Name_lang")
        to_name = by_id[to].get("Name_lang")
        legs.append({
            "path_id": path_id, "from_node": frm, "to_node": to,
            "cost": cost, "node_count": len(points),
            "length_yards_3d": length, "points": points,
        })
        rows_out.append({
            "leg": index, "from": from_name, "to": to_name,
            "path_id": path_id, "cost": cost, "node_count": len(points),
            "length_yards_3d": length,
        })

    (layer_w, layer_h), _canvas = _art_geometry(conn, cmap["id"])
    def endpoint(node: dict[str, Any]) -> dict[str, Any]:
        pt = _route_project(region, node["Pos_0"], node["Pos_1"])
        return {"taxi_node": int(node["ID"]), "name": node.get("Name_lang"),
                "x": pt[0], "y": pt[1]}

    if legs_path:
        via = [str(by_id[t].get("Name_lang")) for _p, _s, t in legs_path[:-1]]
        alt = (
            f"Flight route from {from_node.get('Name_lang')} to "
            f"{to_node.get('Name_lang')}: {len(legs)} leg(s)"
            + (f" via {', '.join(via)}" if via else "")
            + ". No flight time is recorded in the client tables."
        )
    else:
        alt = (f"{from_node.get('Name_lang')} is the destination itself; "
               "no flight leg needed.")
    view: dict[str, Any] = {
        "kind": "route",
        "mode": "flight",
        "uimap": {
            "id": cmap["id"],
            "name": cmap["name"],
            "art": {
                "kind": "sidecar", "key": cmap["id"],
                "width": layer_w, "height": layer_h,
                "build": build,
                "provenance": (
                    f"client UiMapArt {build} (sidecar; schematic grid when "
                    "the sidecar is not served)" if build
                    else "client UiMapArt (sidecar; schematic grid when the "
                         "sidecar is not served)"
                ),
            },
        },
        "from": endpoint(from_node),
        "to": endpoint(to_node),
        "legs": legs,
        "rows": rows_out,
        "total_matching": len(rows_out),
        "cap": VIEW_ROW_CAP,
        "alt": alt[:240],
        "truncated": False,
        "gaps": _view_gap_list([
            ("flight_time_unavailable", 1),
            ("cost_is_currency", 1),
        ]),
        "provenance": [prov_label],
    }
    return finish("answered", None, route_meta, view=view)


# --- Quest chain view (ask-graphics Card B, brief section 1.4) -------------
# Deterministic chain answers over the world layer's quest_relations. The
# declared edge policy (brief decision row 4) deduplicates mirrored pairs
# by unordered quest pair: a relation and its declared inverse corroborate
# one orientation (next_in_chain <-> pre_quest_single both orient
# prerequisite -> quest; breadcrumb a->b and breadcrumb_for b->a both
# orient a->b); the orientation corroborated by more relation types wins,
# ties break toward next_in_chain forward. This is the same policy the
# eval generator applies independently (make_ask_eval06.py). Solid =
# next_in_chain/pre_quest_single; dashed = breadcrumb family; every other
# relation type is a note, never an edge. Relations are the static Questie
# layer, never verified "requires" (gap: static_relation_layer_only).

_CHAIN_REL_PRIORITY = {"next_in_chain": 0, "pre_quest_single": 1,
                       "breadcrumb": 2, "breadcrumb_for": 3}
_CHAIN_STYLE = {"next_in_chain": "solid", "pre_quest_single": "solid",
                "breadcrumb": "dashed", "breadcrumb_for": "dashed"}
_CHAIN_AFTER_RE = re.compile(
    r"(?:what(?:'s| is)?\s+after|what\s+comes\s+after)\s+(.+?)\s*[?.]*$",
    re.IGNORECASE)
_CHAIN_BEFORE_RE = re.compile(
    r"(?:what(?:'s| is)?\s+before|what\s+comes\s+before)\s+(.+?)\s*[?.]*$",
    re.IGNORECASE)
_CHAIN_LEADS_RE = re.compile(r"chain\s+leads\s+to\s+(.+?)\s*[?.]*$",
                             re.IGNORECASE)
_CHAIN_FOR_RE = re.compile(r"chain\s+(?:for|of)\s+(.+?)\s*[?.]*$",
                           re.IGNORECASE)

# Per-world-conn quest index cache, same pattern as _WORLD_NAME_INDEX_CACHE.
_CHAIN_QUEST_CACHE: dict[int, tuple[Any, list[dict[str, Any]]]] = {}


def _parse_chain_query(query: str) -> dict[str, Any] | None:
    """Parse an explicit quest-chain intent, or None when not one.

    Directions: `after` (immediate successors), `before` (immediate
    predecessors), `leads` ("chain leads to X": the solid chain ending at
    X, or the forward series when X is a title shared by a whole series).
    """
    text = query.strip()
    for pattern, direction in ((_CHAIN_AFTER_RE, "after"),
                               (_CHAIN_BEFORE_RE, "before"),
                               (_CHAIN_LEADS_RE, "leads"),
                               (_CHAIN_FOR_RE, "leads")):
        match = pattern.search(text)
        if match:
            fragment = match.group(1).strip().strip(" ?.\"'")
            if fragment:
                return {"direction": direction, "fragment": fragment}
    return None


def _chain_quest_index(
    world_conn: sqlite3.Connection,
) -> list[dict[str, Any]]:
    key = id(world_conn)
    cached = _CHAIN_QUEST_CACHE.get(key)
    if cached is not None and cached[0] is world_conn:
        return cached[1]
    try:
        rows = world_conn.execute(
            "SELECT id, title, level, zone FROM quests "
            "WHERE title IS NOT NULL ORDER BY id"
        ).fetchall()
    except sqlite3.Error:
        rows = []
    index = [{"id": int(r[0]), "title": r[1],
              "level": r[2], "zone": r[3]} for r in rows]
    _CHAIN_QUEST_CACHE[key] = (world_conn, index)
    return index


def _chain_oriented(rel_type: str, frm: int, to: int) -> tuple[int, int] | None:
    if rel_type in ("next_in_chain", "breadcrumb"):
        return (frm, to)
    if rel_type == "pre_quest_single":
        return (to, frm)
    if rel_type == "breadcrumb_for":
        return (to, frm)
    return None


def _chain_edges(
    world_conn: sqlite3.Connection, quest_ids: set[int]
) -> list[dict[str, Any]]:
    """Deduplicated oriented edges over both-endpoints-known quests."""
    try:
        rows = world_conn.execute(
            "SELECT quest_id, relation_type, related_quest_id FROM quest_relations"
        ).fetchall()
    except sqlite3.Error:
        return []
    pairs: dict[tuple[int, int], list[tuple[int, int, str]]] = {}
    for row in rows:
        frm, rel, to = row[0], row[1], row[2]
        if frm is None or to is None:
            continue
        frm, to = int(frm), int(to)
        if frm == to or frm not in quest_ids or to not in quest_ids:
            continue
        oriented = _chain_oriented(str(rel), frm, to)
        if oriented is None:
            continue
        pair = (min(frm, to), max(frm, to))
        pairs.setdefault(pair, []).append((*oriented, str(rel)))
    edges: list[dict[str, Any]] = []
    for candidates in pairs.values():
        by_orientation: dict[tuple[int, int], set[str]] = {}
        for frm, to, rel in candidates:
            by_orientation.setdefault((frm, to), set()).add(rel)

        def score(item):
            (frm, to), rels = item
            return (-len(rels),
                    min(_CHAIN_REL_PRIORITY[r] for r in rels),
                    (frm, to))

        (frm, to), rels = min(by_orientation.items(), key=score)
        relation = min(rels, key=lambda r: _CHAIN_REL_PRIORITY[r])
        edges.append({"from": frm, "to": to, "relation": relation,
                      "style": _CHAIN_STYLE[relation]})
    edges.sort(key=lambda e: (e["from"], e["to"], e["relation"]))
    return edges


def _chain_item_hits(
    conn: sqlite3.Connection, fragment: str
) -> list[dict[str, Any]]:
    try:
        rows = conn.execute(
            "SELECT ID, Display_lang FROM ItemSparse "
            "WHERE Display_lang LIKE ? ESCAPE '\\' ORDER BY ID",
            (_like_pattern(fragment),),
        ).fetchall()
    except sqlite3.Error:
        return []
    return [{"id": int(r[0]), "name": r[1]} for r in rows if r[1]]


def _chain_resolve(
    conn: sqlite3.Connection, world_conn: sqlite3.Connection, fragment: str
) -> dict[str, Any]:
    """Resolve a chain fragment to one focus quest, or an honest miss.

    Exact quest-title matches win over substring matches; a title shared
    by a whole series resolves to its lowest-id quest (the series head).
    A fragment matching both quests and items is ambiguous, never picked:
    substring cross-kind matches present the lowest-id candidate per kind
    (brief row C5: quest 66 vs item 934 for "Stalvan").
    """
    text = fragment.strip().strip(" ?.\"'")
    id_match = re.fullmatch(r"quest\s+#?(\d+)|#?(\d+)", text, re.IGNORECASE)
    cleaned = re.sub(r"^quest\s+", "", text, flags=re.IGNORECASE).strip()
    quests = _chain_quest_index(world_conn)
    by_id = {q["id"]: q for q in quests}
    if id_match:
        ident = int(id_match.group(1) or id_match.group(2))
        focus = by_id.get(ident)
        if focus is not None:
            return {"outcome": "ok", "focus": focus, "series": False}
        return {"outcome": "not_found"}
    key = _area_key(cleaned)
    if not key:
        return {"outcome": "not_found"}
    exact_q = [q for q in quests if _area_key(q["title"]) == key]
    item_hits = _chain_item_hits(conn, cleaned)
    exact_i = [i for i in item_hits if _area_key(i["name"]) == key]
    if exact_i and exact_q:
        return {"outcome": "ambiguous", "candidates": [
            {"kind": "quest", "id": exact_q[0]["id"], "name": exact_q[0]["title"]},
            *[{"kind": "item", "id": i["id"], "name": i["name"]} for i in exact_i]]}
    if exact_q:
        return {"outcome": "ok", "focus": exact_q[0],
                "series": len(exact_q) > 1}
    sub_q = [q for q in quests if key in _area_key(q["title"])]
    sub_i = [i for i in item_hits if key in _area_key(i["name"])]
    if sub_q and sub_i:
        return {"outcome": "ambiguous", "candidates": [
            {"kind": "quest", "id": sub_q[0]["id"], "name": sub_q[0]["title"]},
            {"kind": "item", "id": sub_i[0]["id"], "name": sub_i[0]["name"]}]}
    if sub_q:
        titles = {_area_key(q["title"]) for q in sub_q}
        if len(sub_q) == 1 or len(titles) == 1:
            return {"outcome": "ok", "focus": sub_q[0],
                    "series": len(titles) == 1 and len(sub_q) > 1}
        return {"outcome": "ambiguous", "candidates": [
            {"kind": "quest", "id": q["id"], "name": q["title"]} for q in sub_q]}
    if sub_i:
        return {"outcome": "ambiguous", "candidates": [
            {"kind": "item", "id": i["id"], "name": i["name"]} for i in sub_i]}
    return {"outcome": "not_found"}


def _chain_layered(
    node_ids: list[int], edges: list[dict[str, Any]]
) -> tuple[dict[int, int], dict[int, int], list[dict[str, Any]], bool]:
    """(col, row, edges, has_cycle): longest-path layers, ties by quest id.

    If a cycle survives the declared dedupe policy, its lexicographically
    smallest remaining edge is broken as a dashed back-edge (brief 1.4).
    """
    remaining = [dict(e) for e in edges]
    has_cycle = False
    broken: list[dict[str, Any]] = []
    position: dict[int, int] = {}
    while True:
        indegree = {n: 0 for n in node_ids}
        outgoing: dict[int, list[dict[str, Any]]] = {n: [] for n in node_ids}
        for edge in remaining:
            if edge["from"] in indegree and edge["to"] in indegree:
                indegree[edge["to"]] += 1
                outgoing[edge["from"]].append(edge)
        ready = sorted(n for n in node_ids if indegree[n] == 0)
        if not ready and remaining:
            back = min(remaining, key=lambda e: (e["from"], e["to"], e["relation"]))
            back = dict(back)
            back["style"] = "dashed"
            broken.append(back)
            remaining.remove([e for e in remaining
                              if (e["from"], e["to"], e["relation"])
                              == (back["from"], back["to"], back["relation"])][0])
            has_cycle = True
            continue
        col = {n: 0 for n in node_ids}
        order: list[int] = []
        indeg = dict(indegree)
        queue = list(ready)
        for node in queue:
            order.append(node)
        index = 0
        while index < len(queue):
            node = queue[index]
            index += 1
            for edge in sorted(outgoing[node], key=lambda e: (e["to"], e["relation"])):
                nxt = edge["to"]
                col[nxt] = max(col[nxt], col[node] + 1)
                indeg[nxt] -= 1
                if indeg[nxt] == 0:
                    queue.append(nxt)
        position = {node: i for i, node in enumerate(order)}
        break
    by_col: dict[int, list[int]] = {}
    for node in node_ids:
        by_col.setdefault(col[node], []).append(node)
    row_of: dict[int, int] = {}
    for layer in by_col.values():
        for i, node in enumerate(sorted(layer)):
            row_of[node] = i
    return col, row_of, sorted([*remaining, *broken],
                                key=lambda e: (e["from"], e["to"], e["relation"])), has_cycle


def _chain_answer(
    conn: sqlite3.Connection, parsed: dict[str, Any],
    world_conn: sqlite3.Connection | None,
) -> dict[str, Any]:
    direction = parsed["direction"]
    meta: dict[str, Any] = {"fragment": parsed.get("fragment"),
                            "direction": direction,
                            "focus_id": None, "focus_title": None}

    def finish(status: str, reason: str | None = None,
               view: dict[str, Any] | None = None,
               candidates: list[dict[str, Any]] | None = None) -> dict[str, Any]:
        response = _base_response("chain", status=status, reason=reason,
                                  candidates=candidates)
        response["chain"] = meta
        response["missing"] = []
        if view is not None:
            response["view"] = view
            response["gaps"] = [g["code"] for g in view["gaps"]]
            focus = view["focus_quest"]
            response["entity"] = {"kind": "quest", "id": focus["id"],
                                  "name": focus.get("title")}
        else:
            response["gaps"] = [reason] if reason else []
        return response

    if world_conn is None:
        return finish("clarify", "world_layer_unavailable")

    resolved = _chain_resolve(conn, world_conn, parsed["fragment"])
    if resolved["outcome"] == "ambiguous":
        return finish("ambiguous", "chain_ambiguous",
                      candidates=resolved["candidates"])
    if resolved["outcome"] != "ok":
        return finish("not_found", "quest_not_found")
    focus = resolved["focus"]
    meta["focus_id"], meta["focus_title"] = focus["id"], focus["title"]
    series = bool(resolved.get("series"))

    quests = {q["id"]: q for q in _chain_quest_index(world_conn)}
    all_edges = _chain_edges(world_conn, set(quests))
    outgoing: dict[int, list[dict[str, Any]]] = {}
    incoming: dict[int, list[dict[str, Any]]] = {}
    for edge in all_edges:
        outgoing.setdefault(edge["from"], []).append(edge)
        incoming.setdefault(edge["to"], []).append(edge)

    specific_gap: str | None = None
    if direction == "after":
        chosen = list(outgoing.get(focus["id"], []))
        node_ids = [focus["id"], *[e["to"] for e in chosen]]
        if not chosen:
            specific_gap = "chain_no_successors"
    elif direction == "before":
        chosen = list(incoming.get(focus["id"], []))
        node_ids = [focus["id"], *[e["from"] for e in chosen]]
        if not chosen:
            specific_gap = "chain_no_prerequisites"
    elif series:
        # The fragment names a whole titled series: the forward solid
        # chain headed by its first quest (brief row C1).
        node_set = {focus["id"]}
        chosen = []
        frontier = [focus["id"]]
        while frontier:
            following = []
            for node in frontier:
                for edge in outgoing.get(node, []):
                    if edge["style"] != "solid":
                        continue
                    chosen.append(edge)
                    if edge["to"] not in node_set:
                        node_set.add(edge["to"])
                        following.append(edge["to"])
            frontier = following
        node_ids = sorted(node_set)
        if not chosen:
            specific_gap = "chain_no_successors"
    else:
        # "Chain leads to X": the solid ancestor chain ending at X.
        node_set = {focus["id"]}
        chosen = []
        frontier = [focus["id"]]
        while frontier:
            following = []
            for node in frontier:
                for edge in incoming.get(node, []):
                    if edge["style"] != "solid":
                        continue
                    chosen.append(edge)
                    if edge["from"] not in node_set:
                        node_set.add(edge["from"])
                        following.append(edge["from"])
            frontier = following
        node_ids = sorted(node_set)
        if not chosen:
            has_any = bool(outgoing.get(focus["id"]) or incoming.get(focus["id"]))
            specific_gap = ("chain_no_prerequisites" if has_any
                            else "chain_no_relations")

    node_ids = sorted(set(node_ids))
    chosen = sorted({(e["from"], e["to"], e["relation"]): e for e in chosen}.values(),
                    key=lambda e: (e["from"], e["to"], e["relation"]))
    col, row_of, edges_out, has_cycle = _chain_layered(node_ids, chosen)

    total_nodes = len(node_ids)
    layered = sorted(node_ids, key=lambda n: (col[n], row_of[n], n))
    shown_ids = layered[:VIEW_CHAIN_NODE_CAP]
    shown_set = set(shown_ids)
    shown_edges = [e for e in edges_out
                   if e["from"] in shown_set and e["to"] in shown_set]
    truncated = total_nodes > len(shown_ids)
    if len(shown_edges) > 400:
        shown_edges = shown_edges[:400]
        truncated = True

    def quest_fields(qid: int) -> dict[str, Any]:
        q = quests[qid]
        return {"id": qid, "title": q["title"], "level": q["level"],
                "zone": q["zone"]}

    nodes_out = [{**quest_fields(n), "col": col[n], "row": row_of[n]}
                 for n in shown_ids]
    rows_out: list[dict[str, Any]] = []
    for node in shown_ids:
        touching = [e for e in shown_edges
                    if e["from"] == node or e["to"] == node]
        rows_out.append({
            **quest_fields(node),
            "next": sorted(e["to"] for e in shown_edges if e["from"] == node),
            "prev": sorted(e["from"] for e in shown_edges if e["to"] == node),
            "relations": sorted({e["relation"] for e in touching}),
        })

    chosen_set = {(e["from"], e["to"], e["relation"], e["style"]) for e in chosen}
    broken_count = sum(
        1 for e in edges_out
        if (e["from"], e["to"], e["relation"], e["style"]) not in chosen_set
    )
    gap_pairs: list[tuple[str, int]] = []
    if specific_gap:
        gap_pairs.append((specific_gap, 1))
    if has_cycle and broken_count:
        gap_pairs.append(("chain_cycle", broken_count))
    gap_pairs.append(("static_relation_layer_only", 1))

    try:
        wmeta = schema.world_meta(world_conn)
    except Exception:
        wmeta = {}
    prov = "world:questie quest_relations+quests"
    if wmeta.get("source_commit"):
        prov += f" {wmeta['source_commit']}"
    if wmeta.get("target_build"):
        prov += f" · target {wmeta['target_build']}"

    title = str(focus.get("title") or f"quest {focus['id']}")
    if direction == "after":
        names = ", ".join(str(quests[e["to"]]["title"]) for e in chosen) or "none recorded"
        alt = (f"Quests immediately after {title} (#{focus['id']}): {names}. "
               "Immediate successors only.")
    elif direction == "before":
        names = ", ".join(str(quests[e["from"]]["title"]) for e in chosen) or "none recorded"
        alt = (f"Quests immediately before {title} (#{focus['id']}): {names}. "
               "Immediate predecessors only.")
    elif series:
        last = layered[-1] if layered else focus["id"]
        alt = (f"Quest chain {title} from #{focus['id']} to #{last}: "
               f"{total_nodes} quests in sequence.")
    else:
        alt = (f"Quest chain leading to {title} (#{focus['id']}): "
               f"{total_nodes} quest(s), ending at the focus quest.")
    alt += " Static world relations, not verified requirements."

    view: dict[str, Any] = {
        "kind": "chain",
        "focus_quest": quest_fields(focus["id"]),
        "nodes": nodes_out,
        "edges": shown_edges,
        "has_cycle": has_cycle,
        "rows": rows_out,
        "total_matching": total_nodes,
        "cap": VIEW_CHAIN_NODE_CAP,
        "alt": alt[:240],
        "truncated": truncated,
        "gaps": _view_gap_list(gap_pairs),
        "provenance": [prov],
    }
    return finish("answered", view=view)


# --- World entity facts (quest / npc / object over the world layer) --------
#
# Deterministic, cue-driven: a singular `quest`, `npc`, or `object` word selects
# the kind (plural `quests` stays area territory). Resolution is exact ID or
# LIKE substring over the world table, never a fuzzy auto-resolve; a typo is a
# not_found with kind-aware suggestions. Records come from schema.quest/npc/
# game_object so build, gaps and per-field provenance stay identical.

_WORLD_KINDS = ("quest", "npc", "object")
_WORLD_CUE_RES = {
    "quest": re.compile(r"\bquest\b", re.IGNORECASE),
    "npc": re.compile(r"\bnpc\b", re.IGNORECASE),
    "object": re.compile(r"\bobject\b", re.IGNORECASE),
}
_WORLD_TABLES = {"quest": "quests", "npc": "npcs", "object": "objects"}
_WORLD_NAME_COLUMNS = {"quest": "title", "npc": "name", "object": "name"}
_WORLD_ID_RE = re.compile(r"^#?(\d+)$")
_WORLD_FIELD_TAIL_RE = re.compile(
    r"^(?P<name>.+?)\s+(?P<field>level|zone|objectives?|giver|finisher|related|name)$",
    re.IGNORECASE,
)

_WORLD_FIELD_PATTERNS = {
    "quest": {
        "title": r"\b(?:name|title)\b",
        "level": r"\blevel\b",
        "zone_name": r"\bzone\b",
        "objective_text": r"\bobjectives?\b",
        "givers": r"\bgivers?\b",
        "finishers": r"\bfinishers?\b",
        "related_quests": r"\brelated\b",
    },
    "npc": {
        "name": r"\bname\b",
        "level": r"\blevel\b",
        "zone_name": r"\bzone\b",
        "gives_quests": r"\bgives?\b|\bgiven\b|\bstarts?\b",
        "finishes_quests": r"\bfinishes?\b|\bfinished\b",
    },
    "object": {
        "name": r"\bname\b",
        "zone_name": r"\bzone\b",
        "linked_quests": r"\blinked\b|\bquests?\b",
    },
}
_WORLD_DEFAULT_FIELDS = {
    "quest": ("title", "level", "zone_name", "objective_text", "givers", "finishers"),
    "npc": ("name", "level", "zone_name", "gives_quests", "finishes_quests"),
    "object": ("name", "zone_name", "linked_quests"),
}

# --- Locate view (ask-graphics Card D, brief sections 1.3/3.4) ---------------
# Deterministic `map_locate` answers: Questie spawn pins (precision
# "approx", decision row 2) and client flight pins (precision "client") on
# one UiMap frame. Pins are render-by-spawn-key: every spawn-key zone is
# resolved through its ParentAreaID chain to a UiMapAssignment (zone_map.
# resolve_zone), and only points whose key lands on the view UiMap are
# drawn. Quest objective targets decode by exact kind position
# (0=npc, 1=object, 2=item in the Questie objectives array); a target that
# does not resolve to a drawn spawn pin is the brief's
# `target_npc_missing` gap — never a guessed pin or a rendered record.

_LOCATE_KILL_RE = re.compile(
    r"^what do i (kill|do) for quest\s+#?(\d+)\s*[?.]*$", re.IGNORECASE)
_LOCATE_ROLE_RE = re.compile(
    r"^where is the (giver|finisher|turn-?in) of quest\s+#?(\d+)\s*[?.]*$",
    re.IGNORECASE)
_LOCATE_FLIGHT_RE = re.compile(
    r"^where is the flight master in (.+?)\s*[?.]*$", re.IGNORECASE)
_LOCATE_NPC_ID_RE = re.compile(
    r"^where is (?:the\s+)?npc\s+#?(\d+)\s*[?.]*$", re.IGNORECASE)
_LOCATE_WHERE_RE = re.compile(r"^where is (.+?)\s*[?.]*$", re.IGNORECASE)
_LOCATE_OBJECTIVE_KINDS = ("npc", "object", "item")


def _parse_locate_query(text: str) -> dict[str, Any] | None:
    """Parse an explicit locate intent, or None when the query is not one.

    Explicit cues only, inserted in _dispatch ahead of the world-cue and
    area branches (a locate question must never resolve to a quest/npc fact
    or the item fallback): quest kill/do and giver/finisher-by-id forms,
    the zone flight-master form, an explicit NPC id, and the generic
    `where is <name>` form.
    """
    stripped = text.strip()
    match = _LOCATE_KILL_RE.match(stripped)
    if match:
        return {"mode": "quest", "scope": "full", "quest_id": int(match.group(2)),
                "fragment": stripped}
    match = _LOCATE_ROLE_RE.match(stripped)
    if match:
        role = match.group(1).lower().replace("turn-in", "finisher")
        return {"mode": "quest", "scope": "giver" if role == "giver" else "finisher",
                "quest_id": int(match.group(2)), "fragment": stripped}
    match = _LOCATE_FLIGHT_RE.match(stripped)
    if match:
        return {"mode": "flight_zone", "fragment": match.group(1).strip(),
                "query": stripped}
    match = _LOCATE_NPC_ID_RE.match(stripped)
    if match:
        return {"mode": "npc_id", "npc_id": int(match.group(1)),
                "fragment": stripped}
    match = _LOCATE_WHERE_RE.match(stripped)
    if match:
        fragment = match.group(1).strip()
        fragment = re.sub(r"^the\s+", "", fragment)
        return {"mode": "where", "fragment": fragment.strip(" ?.!,"), "query": stripped}
    return None


def _locate_json(raw: Any) -> Any:
    if raw is None or isinstance(raw, (list, dict)):
        return raw
    try:
        return json.loads(raw)
    except (TypeError, ValueError):
        return None


def _locate_id_list(raw: Any) -> list[int]:
    data = _locate_json(raw)
    if not isinstance(data, list):
        return []
    return [int(v) for v in data
            if isinstance(v, int) and not isinstance(v, bool)]


def _locate_objective_targets(raw: Any) -> list[tuple[str, int]]:
    """Flattened (kind, id) objective targets by exact Questie position."""
    data = _locate_json(raw)
    targets: list[tuple[str, int]] = []
    if not isinstance(data, list):
        return targets
    for pos, group in enumerate(data[:3]):
        if not isinstance(group, list):
            continue
        for item in group:
            if (isinstance(item, list) and item
                    and isinstance(item[0], int) and not isinstance(item[0], bool)):
                targets.append((_LOCATE_OBJECTIVE_KINDS[pos], int(item[0])))
    return targets


def _locate_points_by_uimap(
    conn: sqlite3.Connection, wconn: sqlite3.Connection, table: str,
    entity_id: int, cache: dict[int, dict[str, Any]],
) -> tuple[str | None, dict[int, list[tuple[int, float, float]]]]:
    """(name, {uimap_id: [(spawn_zone, x, y), ...]}) for one world entity.

    Points keep spawn-key order (zone ASC, then JSON list order) so the
    same query always yields the same pins. `table` is a fixed internal
    identifier ("npcs"/"objects"), never user input. Spawn-key zones that
    do not resolve to a UiMap are dropped here; callers distinguish "no
    row" (name None) from "row, no resolvable spawns" (empty groups).
    """
    try:
        row = wconn.execute(
            f"SELECT name, spawns FROM {table} WHERE id = ?", (entity_id,)
        ).fetchone()
    except sqlite3.Error:
        return None, {}
    if row is None:
        return None, {}
    name = row["name"]
    spawns = _locate_json(row["spawns"])
    groups: dict[int, list[tuple[int, float, float]]] = {}
    if not isinstance(spawns, dict):
        return name, groups
    for key in sorted(spawns, key=lambda k: int(k) if str(k).lstrip("-").isdigit() else 0):
        try:
            zone_id = int(key)
        except (TypeError, ValueError):
            continue
        resolved = cache.get(zone_id)
        if resolved is None:
            resolved = resolve_zone(conn, zone_id)
            cache[zone_id] = resolved
        if resolved.get("state") != "ok":
            continue
        points = spawns.get(key) or []
        if not isinstance(points, list):
            continue
        bucket = groups.setdefault(int(resolved["uimap_id"]), [])
        for pair in points:
            try:
                bucket.append((zone_id, float(pair[0]), float(pair[1])))
            except (TypeError, ValueError, IndexError):
                continue
    return name, groups


def _locate_zone_dict(
    conn: sqlite3.Connection, zone_id: int, resolved: dict[str, Any],
) -> dict[str, Any]:
    """`_area_zone_dict` plus the resolved UiMap fields (brief section 1.3)."""
    zone: dict[str, Any] = {"id": int(zone_id), "name": resolved.get("zone_name"),
                            "uimap_id": int(resolved["uimap_id"]),
                            "uimap_name": resolved.get("uimap_name"),
                            "parent_uimap_id": None,
                            "art": None}
    try:
        (layer_w, layer_h), _canvas = _art_geometry(conn, int(resolved["uimap_id"]))
        art_build = schema.meta(conn).get("build_version")
        zone["art"] = {
            "kind": "sidecar", "key": int(resolved["uimap_id"]),
            "width": layer_w, "height": layer_h, "build": art_build,
            "provenance": (
                f"client UiMapArt {art_build} (sidecar; schematic grid when "
                "the sidecar is not served)" if art_build
                else "client UiMapArt (sidecar; schematic grid when the "
                     "sidecar is not served)"),
        }
    except (sqlite3.Error, TypeError, ValueError):
        pass
    try:
        row = conn.execute(
            "SELECT ID, AreaName_lang, ContinentID, ParentAreaID, FactionGroupMask "
            "FROM AreaTable WHERE ID = ?", (zone_id,)).fetchone()
        if row is not None:
            base = _area_zone_dict(dict(row))
            zone.update(base)
            zone["uimap_id"] = int(resolved["uimap_id"])
        urow = conn.execute(
            "SELECT ParentUiMapID FROM UiMap WHERE ID = ?",
            (zone["uimap_id"],)).fetchone()
        if urow is not None and urow["ParentUiMapID"] is not None:
            zone["parent_uimap_id"] = int(urow["ParentUiMapID"])
    except (sqlite3.Error, KeyError, TypeError, ValueError):
        pass
    return zone


def _locate_layer(
    layer_id: str, label: str, entity_kind: str, entity_id: int,
    roles: list[str], points: list[tuple[int, float, float]],
    name: str | None, provenance: str, precision: str,
) -> tuple[dict[str, Any], list[dict[str, Any]]]:
    """One pins layer (capped at VIEW_PIN_CAP) + its rows, deterministically."""
    shown, truncated = _cap_view_rows(points, VIEW_PIN_CAP)
    layer = {
        "id": layer_id,
        "kind": "pins",
        "label": label,
        "entity": {"kind": entity_kind, "id": int(entity_id)},
        "roles": list(roles),
        "provenance": provenance,
        "precision": precision,
        "points": [{"x": x, "y": y, "precision": precision,
                    "source": "world:questie" if precision == "approx"
                    else "client TaxiNodes"} for _z, x, y in shown],
        "shown": len(shown),
        "total": len(points),
        "truncated": truncated,
    }
    rows = [{
        "label": name or f"{entity_kind} {entity_id}",
        "kind": entity_kind,
        "id": int(entity_id),
        "role": roles[0] if roles else "",
        "roles": list(roles),
        "zone": zone_id,
        "x": x, "y": y,
        "precision": precision,
        "source": "world:questie" if precision == "approx" else "client TaxiNodes",
    } for zone_id, x, y in shown]
    return layer, rows


def _locate_answer(
    conn: sqlite3.Connection, parsed: dict[str, Any],
    world_conn: sqlite3.Connection | None,
) -> dict[str, Any]:
    meta: dict[str, Any] = {"fragment": parsed.get("fragment"),
                            "mode": parsed.get("mode"),
                            "focus_kind": None, "focus_id": None,
                            "focus_label": None}
    build = schema.meta(conn).get("build_version")
    client_prov = (
        f"client TaxiNodes {build} · client precision" if build
        else "client TaxiNodes · client precision")

    def finish(status: str, reason: str | None = None,
               view: dict[str, Any] | None = None,
               candidates: list[dict[str, Any]] | None = None,
               suggestions: list[dict[str, Any]] | None = None) -> dict[str, Any]:
        response = _base_response("map_locate", status=status, reason=reason,
                                  candidates=candidates,
                                  suggestions=suggestions)
        response["locate"] = meta
        response["missing"] = []
        if view is not None:
            response["view"] = view
            response["gaps"] = [g["code"] for g in view["gaps"]]
            focus = view["focus"]["entity"]
            response["entity"] = {"kind": focus["kind"], "id": focus["id"],
                                  "name": view["focus"].get("label")}
        else:
            response["gaps"] = [reason] if reason else []
        return response

    def build_view(zone: dict[str, Any], focus_kind: str, focus_id: int,
                   focus_label: str, layers: list[dict[str, Any]],
                   rows: list[dict[str, Any]],
                   gap_pairs: list[tuple[str, int]]) -> dict[str, Any]:
        total = sum(int(lay.get("total") or 0) for lay in layers)
        shown = sum(int(lay.get("shown") or 0) for lay in layers)
        approx = any(lay.get("precision") == "approx" for lay in layers)
        alt = (f"{focus_label}: {total} pin{'s' if total != 1 else ''} in {zone.get('name') or 'this zone'} "
               f"(UiMap {zone.get('uimap_id')})."
               + (" Questie pins are approximate." if approx else ""))
        provenance = sorted({str(lay.get("provenance"))
                             for lay in layers if lay.get("provenance")})
        return {
            "kind": "map",
            "mode": "locate",
            "zone": zone,
            "focus": {"entity": {"kind": focus_kind, "id": int(focus_id)},
                      "label": focus_label},
            "projection": "uimap-percent",
            "layers": layers,
            "rows": rows,
            "total_matching": total if (total or shown) else 0,
            "cap": VIEW_PIN_CAP,
            "alt": alt[:240],
            "truncated": any(bool(lay.get("truncated")) for lay in layers),
            "gaps": _view_gap_list(gap_pairs),
            "provenance": provenance,
        }

    resolve_cache: dict[int, dict[str, Any]] = {}

    def resolved_for(zone_id: int) -> dict[str, Any]:
        cached = resolve_cache.get(int(zone_id))
        if cached is None:
            cached = resolve_zone(conn, int(zone_id))
            resolve_cache[int(zone_id)] = cached
        return cached

    def zone_answer(zone_id: int, focus_label: str) -> dict[str, Any]:
        """Zone focus: the flight-master layer over the zone's UiMap."""
        resolved = resolved_for(zone_id)
        if resolved.get("state") != "ok":
            reason = ("map_quest_sort_zone"
                      if resolved.get("state") == "quest_sort"
                      else "map_zone_not_found")
            return finish("not_found", reason)
        pins, _info = _flight_pins(conn, resolved["region"], int(zone_id))
        points = [(int(zone_id), float(p["x_pct"]), float(p["y_pct"]))
                  for p in pins]
        layer, rows = _locate_layer(
            "flight", "Flight masters", "zone", int(zone_id), ["flight"],
            points, focus_label, client_prov, "client")
        layer["kind"] = "flight"
        layer["entity"] = {"kind": "zone", "id": int(zone_id)}
        layer["points"] = [{"x": x, "y": y, "precision": "client",
                            "source": str(p.get("source") or "client TaxiNodes")}
                           for (_z, x, y), p in zip(
                               points[:layer["shown"]], pins[:layer["shown"]])]
        for row_out, pin in zip(rows, pins[:layer["shown"]]):
            row_out["kind"] = "taxi_node"
            row_out["id"] = int(pin["id"])
            row_out["label"] = pin.get("name") or f"TaxiNode {pin['id']}"
            row_out["source"] = "client TaxiNodes"
        gap_pairs = [("map_no_flight_master", 1)] if not points else []
        zone = _locate_zone_dict(conn, int(zone_id), resolved)
        meta.update({"focus_kind": "zone", "focus_id": int(zone_id),
                     "focus_label": focus_label})
        view = build_view(zone, "zone", int(zone_id), focus_label,
                          [layer], rows, gap_pairs)
        return finish("answered" if points else "partial", view=view)

    def npc_answer(npc_id: int) -> dict[str, Any]:
        if world_conn is None:
            return finish("clarify", "world_layer_unavailable")
        name, groups = _locate_points_by_uimap(
            conn, world_conn, "npcs", int(npc_id), resolve_cache)
        if name is None:
            return finish("not_found", "npc_not_found")
        label = name or f"NPC {npc_id}"
        if not groups:
            # The record exists but no spawn key resolves to a map: an
            # honest miss (view null), never a guessed pin.
            return finish("not_found", "map_zone_not_found")
        uimap_id = sorted(groups)[0]
        points = groups[uimap_id]
        spawn_zone = points[0][0]
        resolved = resolved_for(spawn_zone)
        questie_prov = world_source_label(world_conn)
        layer, rows = _locate_layer(
            "pins", label, "npc", int(npc_id), ["npc"], points, name,
            questie_prov, "approx")
        zone = _locate_zone_dict(conn, spawn_zone, resolved)
        meta.update({"focus_kind": "npc", "focus_id": int(npc_id),
                     "focus_label": label})
        view = build_view(zone, "npc", int(npc_id), label, [layer], rows, [])
        return finish("answered", view=view)

    def quest_answer(quest_id: int, scope: str) -> dict[str, Any]:
        if world_conn is None:
            return finish("clarify", "world_layer_unavailable")
        try:
            qrow = world_conn.execute(
                "SELECT id, title, zone, giver_npcs, finisher_npcs, objectives "
                "FROM quests WHERE id = ?", (int(quest_id),)).fetchone()
        except sqlite3.Error:
            qrow = None
        if qrow is None:
            return finish("not_found", "quest_not_found")
        quest_zone = qrow["zone"]
        quest_resolved = (resolved_for(int(quest_zone))
                          if isinstance(quest_zone, int) and quest_zone else None)
        if quest_resolved is not None and quest_resolved.get("state") == "quest_sort":
            return finish("not_found", "map_quest_sort_zone")
        title = qrow["title"] or f"Quest {quest_id}"
        # Ordered scope entities: (kind, id, roles...) merged by (kind, id).
        entities: list[tuple[str, int, list[str]]] = []
        seen_entity: dict[tuple[str, int], int] = {}

        def add_entity(kind: str, ident: int, role: str) -> None:
            key = (kind, int(ident))
            if key in seen_entity:
                roles = entities[seen_entity[key]][2]
                if role not in roles:
                    roles.append(role)
                return
            seen_entity[key] = len(entities)
            entities.append((kind, int(ident), [role]))

        if scope in ("full", "giver"):
            for nid in _locate_id_list(qrow["giver_npcs"]):
                add_entity("npc", nid, "giver")
        if scope in ("full", "finisher"):
            for nid in _locate_id_list(qrow["finisher_npcs"]):
                add_entity("npc", nid, "finisher")
        objectives_missing = qrow["objectives"] is None
        if scope == "full":
            for kind, tid in _locate_objective_targets(qrow["objectives"]):
                add_entity(kind, tid, "target")

        # Primary UiMap: the quest zone's map when it resolves and carries
        # at least one drawable pin, else the first entity's spawn UiMap
        # (spawn-key order). Pins on other UiMaps are not drawn on this map.
        per_entity: list[tuple[str, str | None, dict[int, list[tuple[int, float, float]]]]] = []
        for kind, ident, _roles in entities:
            if kind == "npc":
                ename, groups = _locate_points_by_uimap(
                    conn, world_conn, "npcs", ident, resolve_cache)
            elif kind == "object":
                ename, groups = _locate_points_by_uimap(
                    conn, world_conn, "objects", ident, resolve_cache)
            else:  # item objectives carry no spawn pin
                ename, groups = None, {}
                try:
                    irow = world_conn.execute(
                        "SELECT name FROM items WHERE id = ?", (ident,)).fetchone()
                    ename = irow["name"] if irow is not None else None
                except sqlite3.Error:
                    ename = None
            per_entity.append((kind, ename, groups))

        uimap_id: int | None = None
        if quest_resolved is not None and quest_resolved.get("state") == "ok":
            cand = int(quest_resolved["uimap_id"])
            if any(cand in groups and groups[cand] for _k, _n, groups in per_entity):
                uimap_id = cand
        if uimap_id is None:
            for _k, _n, groups in per_entity:
                for cand in sorted(groups):
                    if groups[cand]:
                        uimap_id = cand
                        break
                if uimap_id is not None:
                    break
        if uimap_id is None:
            return finish("not_found", "map_zone_not_found")

        # The view zone: the quest zone when it resolves onto this UiMap,
        # else the first spawn-key zone that does (rows keep their own
        # spawn zone, so copy can name both — brief row L2).
        if (quest_resolved is not None and quest_resolved.get("state") == "ok"
                and int(quest_resolved["uimap_id"]) == uimap_id):
            view_zone_id = int(quest_zone)
            view_resolved = quest_resolved
        else:
            view_zone_id = None
            view_resolved = None
            for _k, _n, groups in per_entity:
                if groups.get(uimap_id):
                    view_zone_id = groups[uimap_id][0][0]
                    view_resolved = resolved_for(view_zone_id)
                    break
            if view_zone_id is None or view_resolved is None:
                return finish("not_found", "map_zone_not_found")

        questie_prov = world_source_label(world_conn)
        layers: list[dict[str, Any]] = []
        rows: list[dict[str, Any]] = []
        target_missing = 0
        no_spawns = 0
        role_labels = {"giver": "Quest giver", "finisher": "Quest finisher",
                       "target": "Objective target"}
        for (kind, ident, roles), (_k, ename, groups) in zip(entities, per_entity):
            points = groups.get(uimap_id, []) if kind in ("npc", "object") else []
            role = roles[0]
            label = role_labels.get(role, role)
            if len(roles) > 1:
                layer, lrows = _locate_layer(
                    f"{kind}-{ident}", f"{label} ({', '.join(roles)})",
                    kind, ident, roles, points, ename, questie_prov, "approx")
            else:
                layer, lrows = _locate_layer(
                    f"{role}-{ident}", label, kind, ident, roles, points,
                    ename, questie_prov, "approx")
            layers.append(layer)
            rows.extend(lrows)
            if not points:
                if "target" in roles and roles == ["target"]:
                    target_missing += 1
                else:
                    no_spawns += 1
        gap_pairs: list[tuple[str, int]] = []
        if scope == "full" and objectives_missing:
            gap_pairs.append(("quest_objectives_missing", 1))
        if target_missing:
            gap_pairs.append(("target_npc_missing", target_missing))
        if no_spawns:
            gap_pairs.append(("map_no_spawn_points", no_spawns))
        zone = _locate_zone_dict(conn, view_zone_id, view_resolved)
        meta.update({"focus_kind": "quest", "focus_id": int(quest_id),
                     "focus_label": title})
        view = build_view(zone, "quest", int(quest_id), title, layers, rows,
                          gap_pairs)
        status = "answered" if view["total_matching"] else "partial"
        return finish(status, view=view)

    def resolve_zone_fragment(fragment: str) -> tuple[int | None, list[dict[str, Any]]]:
        """Exact (ignoring a leading "The") or unique-shortest-prefix area."""
        pool = _area_pool(conn)
        target = _norm_area_name(fragment)
        exact = [r for r in pool if _norm_area_name(r.get("AreaName_lang")) == target]
        if not exact:
            prefix = [r for r in pool
                      if _norm_area_name(r.get("AreaName_lang")).startswith(target + " ")]
            # A bare zone name means the top-level map area, not a subzone
            # that merely shares the prefix ("Redridge" -> Redridge
            # Mountains 44, not its Redridge Canyons subzone 95).
            top = [r for r in prefix if not r.get("ParentAreaID")]
            if top:
                prefix = top
            if prefix:
                shortest = min(len(_norm_area_name(r.get("AreaName_lang"))) for r in prefix)
                exact = [r for r in prefix
                         if len(_norm_area_name(r.get("AreaName_lang"))) == shortest]
        if len(exact) == 1:
            return int(exact[0]["ID"]), []
        if len(exact) > 1:
            return None, [{"kind": "zone", "id": int(r["ID"]),
                           "name": r.get("AreaName_lang")} for r in exact]
        return None, []

    mode = parsed.get("mode")
    if mode == "npc_id":
        meta.update({"focus_kind": "npc", "focus_id": int(parsed["npc_id"])})
        return npc_answer(int(parsed["npc_id"]))
    if mode == "quest":
        meta.update({"focus_kind": "quest", "focus_id": int(parsed["quest_id"])})
        return quest_answer(int(parsed["quest_id"]), parsed.get("scope") or "full")
    if mode == "flight_zone":
        zone_id, cands = resolve_zone_fragment(parsed.get("fragment") or "")
        if zone_id is None and cands:
            return finish("ambiguous", "locate_ambiguous", candidates=cands)
        if zone_id is None:
            return finish("not_found", "map_zone_not_found")
        return zone_answer(zone_id, parsed.get("fragment") or f"Zone {zone_id}")

    # Generic `where is <name>`: exact NPC name first, then the declared
    # candidate pool (NPC word-prefix, taxi name head, pool areas) — the
    # same rule make_ask_eval06.py regenerates for row L7.
    if world_conn is None:
        return finish("clarify", "world_layer_unavailable")
    frag = parsed.get("fragment") or ""
    key = _name_key(frag)
    index = _world_name_index(world_conn, "npc")
    exact = [(ident, name) for ident, nkey, name in index if nkey == key]
    if len(exact) == 1:
        return npc_answer(exact[0][0])
    pool: list[dict[str, Any]] = []
    if len(exact) > 1:
        pool.extend({"kind": "npc", "id": ident, "name": name}
                    for ident, name in exact)
    else:
        low = frag.casefold()
        for ident, _nkey, name in index:
            if name.casefold().startswith(low + " "):
                pool.append({"kind": "npc", "id": ident, "name": name})
        try:
            taxi_rows = conn.execute(
                "SELECT ID, Name_lang FROM TaxiNodes ORDER BY ID").fetchall()
        except sqlite3.Error:
            taxi_rows = []
        for trow in taxi_rows:
            tname = trow["Name_lang"] or ""
            if tname.split(", ", 1)[0].casefold() == low:
                pool.append({"kind": "taxi_node", "id": int(trow["ID"]), "name": tname})
        for arow in _area_pool(conn):
            aname = arow.get("AreaName_lang") or ""
            if aname.casefold() == low or aname.casefold().startswith(low + " "):
                pool.append({"kind": "zone", "id": int(arow["ID"]), "name": aname})
    if len(pool) > 1:
        return finish("ambiguous", "locate_ambiguous", candidates=pool)
    if len(pool) == 1:
        only = pool[0]
        if only["kind"] == "npc":
            return npc_answer(int(only["id"]))
        if only["kind"] == "zone":
            return zone_answer(int(only["id"]), only["name"])
        # A lone taxi head resolves to its attributed zone's flight layer.
        zone_cands = _flight_area_ids(conn, (only["name"] or "").rsplit(", ", 1)[-1],
                                      None) if ", " in (only["name"] or "") else None
        if zone_cands and len(zone_cands) == 1:
            zid = next(iter(zone_cands))
            return zone_answer(zid, (only["name"] or "").split(", ", 1)[0])
        return finish("ambiguous", "locate_ambiguous", candidates=pool)
    return finish("not_found", "place_not_found",
                  suggestions=_world_suggestions(world_conn, "npc", frag))


# Per-world-conn name index cache: (id(conn), kind) -> (conn ref, entries).
# sqlite3.Connection is not weak-referenceable, so the connection reference is
# held alongside the cached rows to keep its id from being reused.
_WORLD_NAME_INDEX_CACHE: dict[
    tuple[int, str], tuple[Any, list[tuple[int, str, str]]]
] = {}


def _world_cues(text: str) -> list[str]:
    return [kind for kind in _WORLD_KINDS if _WORLD_CUE_RES[kind].search(text)]


def _world_fragment(text: str, kind: str) -> str:
    match = _WORLD_CUE_RES[kind].search(text)
    after = text[match.end() :] if match else text
    after = after.strip().rstrip(" ?.!,")
    after = re.sub(r"\s+in$", "", after, flags=re.IGNORECASE).strip()
    # Strip a lowercase article, never a capitalized title word: "the Old
    # Lion Statue" is cleaned, "The Tome of Divinity" keeps its title.
    after = re.sub(r"^the\s+", "", after)
    return after.strip(" ?.!,")


def _world_record(
    conn: sqlite3.Connection,
    world_conn: sqlite3.Connection,
    kind: str,
    ident: int,
) -> dict[str, Any]:
    if kind == "quest":
        return schema.quest(conn, world_conn, ident)
    if kind == "npc":
        return schema.npc(conn, world_conn, ident)
    return schema.game_object(conn, world_conn, ident)


def _search_world(
    world_conn: sqlite3.Connection, kind: str, fragment: str
) -> list[dict[str, Any]]:
    table = _WORLD_TABLES[kind]
    column = _WORLD_NAME_COLUMNS[kind]
    try:
        rows = world_conn.execute(
            f"SELECT id, {column} AS name FROM {table} "
            f"WHERE {column} LIKE ? ESCAPE '\\' ORDER BY id",
            (_like_pattern(fragment),),
        ).fetchall()
    except sqlite3.Error:
        return []
    return [{"id": int(row[0]), "name": row[1]} for row in rows]


def _world_name_index(
    world_conn: sqlite3.Connection, kind: str
) -> list[tuple[int, str, str]]:
    key = (id(world_conn), kind)
    cached = _WORLD_NAME_INDEX_CACHE.get(key)
    if cached is not None and cached[0] is world_conn:
        return cached[1]
    table = _WORLD_TABLES[kind]
    column = _WORLD_NAME_COLUMNS[kind]
    try:
        rows = world_conn.execute(
            f"SELECT id, {column} AS name FROM {table} "
            f"WHERE {column} IS NOT NULL ORDER BY id"
        ).fetchall()
    except sqlite3.Error:
        rows = []
    index = [
        (int(row[0]), _name_key(row[1]), row[1])
        for row in rows
        if isinstance(row[1], str) and row[1].strip()
    ]
    _WORLD_NAME_INDEX_CACHE[key] = (world_conn, index)
    return index


def _world_suggestions(
    world_conn: sqlite3.Connection, kind: str, fragment: str
) -> list[dict[str, Any]]:
    """Kind-aware miss suggestions: at most three id+name+kind rows, never a guess."""
    fragment = fragment.strip()
    if not fragment or _WORLD_ID_RE.match(fragment):
        return []
    index = _world_name_index(world_conn, kind)
    if len(fragment) >= _MIN_TYPED_FRAGMENT_LENGTH:
        key = _name_key(fragment)
        best_distance: int | None = None
        best: list[tuple[int, str, str]] = []
        for ident, name_key, name in index:
            if abs(len(key) - len(name_key)) > _MAX_EDIT_DISTANCE:
                continue
            distance = _edit_distance_within(key, name_key, _MAX_EDIT_DISTANCE)
            if distance > _MAX_EDIT_DISTANCE:
                continue
            if best_distance is None or distance < best_distance:
                best_distance = distance
                best = [(ident, name_key, name)]
            elif distance == best_distance:
                best.append((ident, name_key, name))
        if best:
            distinct = {name.casefold() for _ident, _key, name in best}
            if len(distinct) > 1:
                return []
            target = best[0][2].casefold()
            rows = [
                {"kind": kind, "id": ident, "name": name}
                for ident, _name_key_value, name in index
                if name.casefold() == target
            ]
            rows.sort(key=lambda row: row["id"])
            return rows[:_MAX_SUGGESTIONS]
    if len(fragment) >= 3:
        hits = _search_world(world_conn, kind, fragment)
        rows = [
            {"kind": kind, "id": hit["id"], "name": hit["name"]}
            for hit in hits
            if isinstance(hit.get("name"), str) and hit["name"].strip()
        ]
        distinct = {row["name"].casefold() for row in rows}
        if len(distinct) == 1:
            rows.sort(key=lambda row: row["id"])
            return rows[:_MAX_SUGGESTIONS]
        if len(distinct) > 1:
            return []
    return []


def _world_candidate_records(
    conn: sqlite3.Connection,
    world_conn: sqlite3.Connection,
    kind: str,
    hits: list[dict[str, Any]],
) -> list[dict[str, Any]]:
    records = []
    for hit in hits:
        rec = _world_record(conn, world_conn, kind, hit["id"])
        if rec["availability"] != "not_available":
            records.append(rec)
    return records


def _resolve_world_id(
    conn: sqlite3.Connection,
    world_conn: sqlite3.Connection,
    kind: str,
    ident: int,
) -> dict[str, Any]:
    rec = _world_record(conn, world_conn, kind, ident)
    if rec["availability"] == "not_available":
        return {"status": "not_found", "reason": f"{kind}_{ident}_not_found", "fragment": None}
    return {"status": "ok", "record": rec}


def _resolve_world_fragment(
    conn: sqlite3.Connection,
    world_conn: sqlite3.Connection,
    kind: str,
    fragment: str,
) -> dict[str, Any]:
    hits = _search_world(world_conn, kind, fragment)
    if len(hits) == 1:
        rec = _world_record(conn, world_conn, kind, hits[0]["id"])
        if rec["availability"] == "not_available":
            return {"status": "not_found", "reason": f"{kind}_not_found", "fragment": fragment}
        return {"status": "ok", "record": rec}
    if len(hits) > 1:
        return {
            "status": "ambiguous",
            "candidates": _world_candidate_records(conn, world_conn, kind, hits),
        }
    return {"status": "not_found", "reason": f"{kind}_not_found", "fragment": fragment}


def _resolve_world(
    conn: sqlite3.Connection,
    world_conn: sqlite3.Connection,
    kind: str,
    query: str,
) -> dict[str, Any]:
    fragment = _world_fragment(query, kind)
    if not fragment:
        return {"status": "not_found", "reason": f"{kind}_not_found", "fragment": None}
    bare = _WORLD_ID_RE.match(fragment)
    if bare:
        return _resolve_world_id(conn, world_conn, kind, int(bare.group(1)))
    resolved = _resolve_world_fragment(conn, world_conn, kind, fragment)
    if resolved["status"] != "not_found":
        return resolved
    # A trailing field phrase ("<name> level") is not part of the name; retried
    # only on a literal miss and only as an exact/substring lookup, never fuzzy.
    match = _WORLD_FIELD_TAIL_RE.match(fragment)
    if match:
        leading = match.group("name").strip(" ?.")
        if leading and leading != fragment:
            bare = _WORLD_ID_RE.match(leading)
            resolved = (
                _resolve_world_id(conn, world_conn, kind, int(bare.group(1)))
                if bare
                else _resolve_world_fragment(conn, world_conn, kind, leading)
            )
            if resolved["status"] != "not_found":
                return resolved
    return resolved


def _select_world_fields(query: str, kind: str) -> tuple[str, ...]:
    table = _WORLD_FIELD_PATTERNS[kind]
    selected = [
        field
        for field, pattern in table.items()
        if re.search(pattern, query, flags=re.IGNORECASE)
    ]
    if not selected:
        return _WORLD_DEFAULT_FIELDS[kind]
    return tuple(field for field in table if field in selected)


def _world_prov_unavailable(prov: Any) -> bool:
    if not isinstance(prov, dict):
        return True
    return prov.get("availability") == "not_available" or prov.get("status") == "not_available"


def _world_answer_record(
    conn: sqlite3.Connection,
    world_conn: sqlite3.Connection,
    kind: str,
    rec: dict[str, Any],
    query: str,
    intent: str,
) -> dict[str, Any]:
    fields = _select_world_fields(query, kind)
    values = {field: rec["fields"].get(field) for field in fields}
    # Object answers expose the raw zone ID alongside the resolved zone name;
    # the eval rows assert it (zone 0 on an unresolved zone is a real value).
    if kind == "object" and "zone_name" in fields:
        values["zone_id"] = rec["fields"].get("zone_id")
    missing = [
        field
        for field in fields
        if rec["fields"].get(field) is None
        or _world_prov_unavailable(rec["provenance"].get(field))
    ]
    empty_text = [
        field
        for field in fields
        if isinstance(rec["fields"].get(field), str) and not rec["fields"][field].strip()
    ]
    if missing:
        status = "partial"
    elif any(values[field] not in (None, "") for field in fields):
        status = "answered"
    else:
        status = "partial"
    response = _base_response(intent, [rec], status=status)
    entity_name = rec["fields"].get("title") if kind == "quest" else rec["fields"].get("name")
    response.update(
        {
            "entity": {"kind": kind, "id": rec["id"], "name": entity_name},
            "fields": values,
            "missing": missing,
            "empty_text": empty_text,
            "provenance": {field: rec["provenance"].get(field) for field in fields},
            "world": rec.get("world"),
        }
    )
    return response


def _world_answer(
    conn: sqlite3.Connection,
    world_conn: sqlite3.Connection,
    kind: str,
    query: str,
) -> dict[str, Any]:
    intent = f"{kind}.fact"
    resolved = _resolve_world(conn, world_conn, kind, query)
    if resolved["status"] != "ok":
        suggestions = None
        if resolved["status"] == "not_found":
            fragment = resolved.get("fragment")
            if fragment is None:
                fragment = _world_fragment(query, kind)
            suggestions = _world_suggestions(world_conn, kind, fragment)
        return _base_response(
            intent,
            status=resolved["status"],
            reason=resolved.get("reason"),
            candidates=resolved.get("candidates"),
            suggestions=suggestions,
        )
    return _world_answer_record(conn, world_conn, kind, resolved["record"], query, intent)


_SESSION_VERSION = 1
_CORRECTION_RE = re.compile(
    r"\b(?:actually|i meant|i was saying|instead|correction|sorry[, ]+i meant)\b",
    re.IGNORECASE,
)
_CORRECTION_LEAD_RE = re.compile(r"^\s*(?:actually|correction|instead)\b[, ]\s*", re.IGNORECASE)
_FOLLOWUP_CUES = (
    "and what about",
    "what about",
    "how about",
    "tell me more",
    "what's it",
    "what is it",
    "and it",
    "also",
    "and the other one",
    "the other one",
)
_FIELD_ONLY_RE = re.compile(
    r"^(?:(?:its|the|my)\s+)?(?:item\s+)?(?:level|quality(?:\s+id)?|required\s+level|name|"
    r"inventory(?:\s+type)?|class(?:\s+id)?|subclass(?:\s+id)?|material|icon(?:\s+id)?|"
    r"description|details|flavor|subtext|aura(?:\s+description)?|effects?|stats?|spell\s+data|"
    r"objectives?|giver|finisher|zone|related|title)"
    r"(?:\s+(?:of|for)\s+(?:it|that|this))?$",
    re.IGNORECASE,
)
_FRAG_STRIP_RE = re.compile(
    r"^(?:(?:can you\s+)?(?:tell me\s+)?(?:what(?:'s| is| are)?|how(?:'s| is)?)\s+(?:about\s+)?)",
    re.IGNORECASE,
)


def _is_compare(text: str) -> bool:
    lowered = text.lower()
    return (
        lowered.startswith("compare ")
        or " compare " in lowered
        or " versus " in lowered
        or " vs " in lowered
    )


def _new_session() -> dict[str, Any]:
    return {
        "version": _SESSION_VERSION,
        "entity": None,
        "intent": None,
        "fields": [],
        "compare_pair": None,
        "last_entity_id": None,
        "last_query": None,
        "turns": 0,
        "clarifications": 0,
        "history": [],
    }


def _clean_followup_fragment(fragment: str) -> str:
    text = fragment.strip().strip(" ?.")
    for _ in range(3):
        cleaned = _FRAG_STRIP_RE.sub("", text, count=1).strip()
        if cleaned == text:
            break
        text = cleaned
    return text


def _followup_fragment(text: str, session: dict[str, Any]) -> str | None:
    """Return the follow-up fragment when the query reuses the session entity.

    Only explicit follow-up cues or a bare field phrase qualify. A new name
    ("what about Taming Rod?") is not a follow-up and must resolve normally.
    """
    if not session or not (session.get("entity") or {}).get("id"):
        return None
    working = _CORRECTION_LEAD_RE.sub("", text).strip()
    if _ids(working, "item") or _ids(working, "spell"):
        return None
    if _is_compare(working):
        return None
    lowered = working.lower()
    if lowered in {"the other one", "other one", "and the other one"}:
        return "the other one"
    cue = next((item for item in _FOLLOWUP_CUES if lowered.startswith(item)), None)
    if cue is None:
        frag = _clean_followup_fragment(lowered)
        return frag if _FIELD_ONLY_RE.match(frag) else None
    frag = _clean_followup_fragment(lowered[len(cue) :])
    if frag in {"it", "that one", "this one", "same", "more", "there"}:
        return frag
    if _FIELD_ONLY_RE.match(frag):
        return frag
    return None


def _touch_session(
    session: dict[str, Any],
    event: str,
    response: dict[str, Any],
    query: str,
    *,
    commit: bool = True,
) -> dict[str, Any]:
    state = copy.deepcopy(session)
    state["turns"] = int(state.get("turns", 0)) + 1
    state["last_query"] = query
    if response.get("status") in ("ambiguous", "clarify"):
        state["clarifications"] = int(state.get("clarifications", 0)) + 1
    if commit and response.get("intent") != "rank.items":
        entity = response.get("entity")
        if isinstance(entity, dict) and entity.get("id") is not None:
            state["entity"] = {
                "kind": entity.get("kind"),
                "id": int(entity["id"]),
                "name": entity.get("name"),
            }
            state["last_entity_id"] = int(entity["id"])
        entities = response.get("entities")
        if isinstance(entities, list) and entities:
            state["compare_pair"] = [int(e["id"]) for e in entities if e.get("id") is not None]
            last = entities[-1]
            state["entity"] = {"kind": last.get("kind"), "id": int(last["id"]), "name": last.get("name")}
            state["last_entity_id"] = int(last["id"])
        if response.get("intent"):
            state["intent"] = response["intent"]
        if isinstance(response.get("fields"), dict) and response["fields"]:
            state["fields"] = list(response["fields"].keys())
    history = state.setdefault("history", [])
    history.append(
        {
            "query": query,
            "status": response.get("status"),
            "intent": response.get("intent"),
            "event": event,
            "entity_id": (response.get("entity") or {}).get("id")
            if isinstance(response.get("entity"), dict)
            else None,
            "candidate_ids": [c.get("id") for c in (response.get("candidates") or [])][:20],
        }
    )
    del history[:-20]
    return state


def _followup_answer(
    conn: sqlite3.Connection,
    text: str,
    session: dict[str, Any],
    event: str,
    world_conn: sqlite3.Connection | None = None,
) -> dict[str, Any]:
    entity = session.get("entity") or {}
    frag = _followup_fragment(text, session) or ""
    if frag in {"the other one", "other one"} and session.get("compare_pair"):
        pair = [int(value) for value in session["compare_pair"]]
        last = session.get("last_entity_id")
        other = pair[0] if last == pair[1] else pair[1]
        other_kind = (session.get("entity") or {}).get("kind") or "item"
        rec = schema.item(conn, other) if other_kind == "item" else schema.spell(conn, other)
        if rec["availability"] == "not_available":
            return _base_response(f"{other_kind}.fact", status="not_found", reason=f"{other_kind}_{other}_not_found")
        return _answer_record(conn, other_kind, rec, text, f"{other_kind}.fact")
    kind = entity.get("kind")
    ident = entity.get("id")
    if kind in _WORLD_KINDS and ident is not None:
        intent = f"{kind}.fact"
        if world_conn is None:
            return _base_response(intent, status="clarify", reason="world_layer_unavailable")
        rec = _world_record(conn, world_conn, kind, int(ident))
        if rec["availability"] == "not_available":
            return _base_response(intent, status="not_found", reason=f"{kind}_{int(ident)}_not_found")
        return _world_answer_record(conn, world_conn, kind, rec, text, intent)
    if kind not in ("item", "spell") or ident is None:
        return _base_response("unknown", status="clarify", reason="session_entity_missing")
    rec = schema.item(conn, int(ident)) if kind == "item" else schema.spell(conn, int(ident))
    if rec["availability"] == "not_available":
        return _base_response(f"{kind}.fact", status="not_found", reason=f"{kind}_{int(ident)}_not_found")
    return _answer_record(conn, kind, rec, text, f"{kind}.fact")


_ITEM_SOURCES_PATTERNS = (
    re.compile(r"^where\s+(?:does|do)\s+(?P<target>.+?)\s+drop(?:\s+from)?\s*[?.]*$", re.IGNORECASE),
    re.compile(r"^(?:what|who|which\s+(?:mobs?|npcs?|creatures?|bosses?|enemies?))\s+drops?\s+(?P<target>.+?)\s*[?.]*$", re.IGNORECASE),
    re.compile(r"^(?:drop\s+sources?|drops?)\s+(?:for|of)\s+(?P<target>.+?)\s*[?.]*$", re.IGNORECASE),
)
_ITEM_SOURCES_EXPLICIT_ITEM_FIELD_RE = re.compile(
    r"\b(?:item\s+level|ilvl|itemlevel|required\s+level|req(?:uired)?\s+level|"
    r"quality(?:\s+id)?|inventory\s+type|sell\s+price|buy\s+price)\b",
    re.IGNORECASE,
)
_NON_SPELL_RANK_GUARD_RE = re.compile(
    r"\b(?:who\s+(?:teaches|trains|sells)|where\s+(?:can\s+i\s+buy|do\s+i\s+(?:train|buy)))\b",
    re.IGNORECASE,
)

_VENDOR_SOLD_BY_PATTERNS = (
    re.compile(
        r"^(?:who\s+sells|what\s+vendors?\s+sell|which\s+vendors?\s+sell)\s+(.+?)\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^where\s+(?:(?:can|do)\s+i|to)\s+buy\s+(.+?)\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^where\s+is\s+(.+?)\s+sold\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^vendors?\s+(?:selling|for)\s+(.+?)\s*[?.!]*$",
        re.IGNORECASE,
    ),
)

_TRAINER_TAUGHT_BY_PATTERNS = (
    re.compile(
        r"^(?:who\s+teaches|what\s+trainers?\s+teach|which\s+trainers?\s+teach)\s+(.+?)\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^where\s+(?:(?:can|do)\s+i|to)\s+(?:train|learn)\s+(.+?)\s*[?.!]*$",
        re.IGNORECASE,
    ),
    re.compile(
        r"^trainers?\s+(?:teaching|for)\s+(.+?)\s*[?.!]*$",
        re.IGNORECASE,
    ),
)

def _parse_item_sources_query(query: str) -> str | None:
    text = query.strip()
    if not text:
        return None
    for pattern in _ITEM_SOURCES_PATTERNS:
        m = pattern.match(text)
        if m:
            target = m.group("target").strip(" ?.")
            if target:
                return target
    return None


def _item_sources_answer(
    conn: sqlite3.Connection,
    target_query: str,
    oracle_conn: sqlite3.Connection | None = None,
) -> dict[str, Any]:
    resolved = _resolve_one(conn, "item", target_query)
    if resolved["status"] != "ok":
        return _base_response(
            "item.sources",
            status=resolved["status"],
            reason=resolved.get("reason") or ("item_not_found" if resolved["status"] == "not_found" else None),
            candidates=resolved.get("candidates"),
            suggestions=_suggestions(conn, target_query, "item") if resolved["status"] == "not_found" else None,
        )
    rec = resolved["record"]
    item_id = int(rec["id"])
    item_name = str(rec["fields"].get("name") or f"item #{item_id}")
    ctx = held_drops.item_drop_sources_context(
        oracle_conn, item_id, client_conn=conn, client_build=rec.get("build")
    )
    api = ctx["api"]
    meta = ctx["meta"]
    names = ctx["source_names"]
    avail = str(api["availability"])
    counts = api["counts"]

    if avail == "unavailable":
        status = "partial"
        reason: str | None = str(meta.get("reason") or "drop_sources_unavailable")
        missing = ["drop_sources"]
        gap_pairs: list[tuple[str, int | None]] = [(reason, None)]
    elif avail == "empty":
        status = "partial"
        reason = "drop_sources_not_recorded"
        missing = ["drop_sources"]
        gap_pairs = [("drop_sources_not_recorded", 0)]
    elif avail == "partial":
        status = "partial"
        reason = None
        missing = []
        no_chance = counts["designed"] - counts["designed_with_chance"]
        gap_pairs = [("chance_not_recorded", no_chance)] if no_chance > 0 else []
    else:
        status = "answered"
        reason = None
        missing = []
        gap_pairs = []

    cap = held_drops.CAP_ROWS
    designed_rows = [
        {**d, "source_name": names.get((d["source_kind"], d["source_id"]))}
        for d in api["designed"][:cap]
    ]
    recorded_rows = [
        {**d, "source_name": names.get((d["source_kind"], d["source_id"]))}
        for d in api["recorded"][:cap]
    ]
    combined_rows: list[dict[str, Any]] = []
    for d in designed_rows:
        combined_rows.append({"tier": "designed", **d})
    for d in recorded_rows:
        if len(combined_rows) >= cap:
            break
        combined_rows.append({"tier": "recorded", **d})

    prov_labels: list[str] = []
    if api["layers"].get("world:polestar") == "available":
        prov_labels.append(f"world:polestar ({meta.get('polestar_build') or 'unknown'})")
    if api["layers"].get("world:eglink") == "available":
        prov_labels.append(f"world:eglink ({meta.get('eg_build') or 'unknown'})")

    if avail == "empty":
        alt = (
            f"No drop source recorded for {item_name}; "
            f"this is not a claim that the item does not drop."
        )
    elif avail == "unavailable":
        alt = f"Drop sources unavailable for {item_name}."
    else:
        alt = (
            f"{item_name}: {counts['designed']} designed, "
            f"{counts['recorded_rows']} recorded drop sources"
        )

    view = {
        "kind": "item_sources",
        "cap": cap,
        "item": {"id": item_id, "name": item_name},
        "availability": avail,
        "counts": counts,
        "layers": api["layers"],
        "layer_pins": {
            "world:polestar": {
                "build": meta.get("polestar_build"),
                "commit": meta.get("polestar_commit"),
                "retrieved_at": meta.get("polestar_retrieved_at"),
                "items_count": meta.get("polestar_items_count"),
            },
            "world:eglink": {
                "build": meta.get("eg_build"),
                "commit": meta.get("eg_commit"),
                "retrieved_at": meta.get("eg_retrieved_at"),
                "items_count": meta.get("eg_items_count"),
                "base_sources_count": meta.get("eg_base_sources_count"),
            },
            "client_build": meta.get("client_build"),
            "rules_version": meta.get("rules_version"),
        },
        "designed": designed_rows,
        "recorded": recorded_rows,
        "conflicts": api["conflicts"],
        "rows": combined_rows,
        "total_matching": len(api["designed"]) + len(api["recorded"]),
        "truncated": len(api["designed"]) > cap or len(api["recorded"]) > cap,
        "gaps": _view_gap_list(gap_pairs),
        "provenance": prov_labels,
        "alt": alt[:240],
    }

    response = _base_response("item.sources", [rec], status=status, reason=reason)
    response.update(
        {
            "entity": {"kind": "item", "id": item_id, "name": item_name},
            "fields": {
                "name": item_name,
                "availability": avail,
                "designed_count": counts["designed"],
                "designed_with_chance": counts["designed_with_chance"],
                "recorded_rows": counts["recorded_rows"],
                "recorded_base_sources": counts["recorded_base_sources"],
                "recorded_items_with_samples": counts["recorded_items_with_samples"],
            },
            "missing": missing,
            "empty_text": [],
            "view": view,
            "provenance": {
                "drop_sources": {
                    "source": "oracle:oracle_item_sources",
                    "rules_version": meta.get("rules_version"),
                    "layers": api["layers"],
                    "polestar_build": meta.get("polestar_build"),
                    "eg_build": meta.get("eg_build"),
                }
            },
        }
    )
    return response
def _parse_vendor_sold_by_query(query: str) -> dict[str, Any] | None:
    text = query.strip()
    for pat in _VENDOR_SOLD_BY_PATTERNS:
        m = pat.match(text)
        if m:
            frag = m.group(1).strip()
            frag = re.sub(r"\s+from$", "", frag, flags=re.IGNORECASE).strip()
            if frag:
                return {"fragment": frag}
    return None


def _parse_trainer_taught_by_query(query: str) -> dict[str, Any] | None:
    text = query.strip()
    for pat in _TRAINER_TAUGHT_BY_PATTERNS:
        m = pat.match(text)
        if m:
            raw_frag = m.group(1).strip()
            if raw_frag:
                return {"fragment": raw_frag, "raw": raw_frag}
    return None


def _item_buy_price(conn: sqlite3.Connection, item_id: int) -> int | None:
    try:
        row = conn.execute(
            "SELECT BuyPrice FROM ItemSparse WHERE ID = ?", (int(item_id),)
        ).fetchone()
    except sqlite3.Error:
        return None
    if row is None or row[0] is None:
        return None
    return int(row[0])


def _vendor_sold_by_answer(
    conn: sqlite3.Connection,
    parsed: dict[str, Any],
    oracle_conn: sqlite3.Connection | None,
) -> dict[str, Any]:
    from . import vendors_surface

    frag = parsed["fragment"]
    resolved = _resolve_one(conn, "item", frag)
    if resolved["status"] == "not_found":
        return _base_response(
            "vendors.sold_by",
            status="not_found",
            reason=resolved.get("reason") or "item_not_found",
            suggestions=_suggestions(conn, frag, "item"),
        )
    if resolved["status"] == "ambiguous":
        return _base_response(
            "vendors.sold_by",
            status="ambiguous",
            candidates=resolved.get("candidates"),
        )
    rec = resolved["record"]
    item_id = int(rec["id"])
    item_name = (rec.get("fields") or {}).get("name")
    buy_price = _item_buy_price(conn, item_id)
    meta = schema.meta(conn)
    client_build = schema.normalize_client_build(meta.get("build"))
    sb = vendors_surface.item_sold_by_context(
        oracle_conn, item_id, client_conn=conn, client_build=client_build
    )
    api = sb["api"]
    sb_meta = sb["meta"]
    if api["availability"] == "unavailable":
        resp = _base_response(
            "vendors.sold_by",
            [rec],
            status="clarify",
            reason=sb_meta.get("reason") or "vendor_layer_unavailable",
        )
        resp["entity"] = {"kind": "item", "id": item_id, "name": item_name}
        resp["fields"] = {
            "sold_by_count": 0,
            "buy_price": buy_price,
            "vendors": [],
        }
        resp["provenance"] = {
            "buy_price": {"source": "client:ItemSparse.BuyPrice", "build": client_build},
            "sold_by": {"source": "world:eglink", "build": None},
        }
        resp["view"] = {
            "kind": "vendors_sold_by",
            "item": {"id": item_id, "name": item_name, "buy_price": buy_price},
            "count": 0,
            "rows": [],
            "eg_build": None,
            "eg_retrieved_at": None,
            "client_build": client_build,
            "attribution": api.get("attribution"),
        }
        return resp

    has_rows = bool(api["rows"])
    status = "answered" if has_rows else "partial"
    reason = None if has_rows else "sold_by_not_recorded"
    resp = _base_response("vendors.sold_by", [rec], status=status, reason=reason)
    resp["entity"] = {"kind": "item", "id": item_id, "name": item_name}
    resp["missing"] = [] if has_rows else ["sold_by"]
    resp["fields"] = {
        "sold_by_count": int(api["count"]),
        "buy_price": buy_price,
        "vendors": [
            {
                "npc_id": r["npc_id"],
                "name": r["name"],
                "stack": r["stack"],
                "costs_decoded": r["costs_decoded"],
                "client_buy_price": r["client_buy_price"],
                "price_key5_match": r["price_key5_match"],
            }
            for r in api["rows"]
        ],
    }
    resp["provenance"] = {
        "sold_by": {
            "source": "world:eglink",
            "build": sb_meta.get("eg_build"),
            "retrieved_at": sb_meta.get("eg_retrieved_at"),
        },
        "buy_price": {
            "source": "client:ItemSparse.BuyPrice",
            "build": sb_meta.get("client_build"),
        },
    }
    resp["view"] = {
        "kind": "vendors_sold_by",
        "item": {"id": item_id, "name": item_name, "buy_price": buy_price},
        "count": int(api["count"]),
        "rows": api["rows"],
        "eg_build": sb_meta.get("eg_build"),
        "eg_retrieved_at": sb_meta.get("eg_retrieved_at"),
        "client_build": sb_meta.get("client_build"),
        "attribution": api.get("attribution"),
    }
    return resp


def _trainer_taught_by_answer(
    conn: sqlite3.Connection,
    parsed: dict[str, Any],
    oracle_conn: sqlite3.Connection | None,
) -> dict[str, Any]:
    from . import trainers_surface

    frag = parsed["fragment"]
    parsed_rank = _parse_spell_rank(frag)
    if parsed_rank is not None:
        resolved = _resolve_spell_named_rank(conn, parsed_rank[0], parsed_rank[1])
    else:
        resolved = _resolve_one(conn, "spell", frag)
    if resolved["status"] == "not_found":
        return _base_response(
            "trainers.taught_by",
            status="not_found",
            reason=resolved.get("reason") or "spell_not_found",
            suggestions=_suggestions(conn, frag, "spell"),
        )
    if resolved["status"] == "ambiguous":
        return _base_response(
            "trainers.taught_by",
            status="ambiguous",
            candidates=resolved.get("candidates"),
        )
    rec = resolved["record"]
    spell_id = int(rec["id"])
    rec_fields = rec.get("fields") or {}
    spell_name = rec_fields.get("name")
    subtext = rec_fields.get("subtext")
    meta = schema.meta(conn)
    client_build = schema.normalize_client_build(meta.get("build"))
    tb = trainers_surface.spell_taught_by_context(
        oracle_conn, spell_id, client_conn=conn, client_build=client_build
    )
    api = tb["api"]
    tb_meta = tb["meta"]
    if api["availability"] == "unavailable":
        resp = _base_response(
            "trainers.taught_by",
            [rec],
            status="clarify",
            reason=tb_meta.get("reason") or "trainer_layer_unavailable",
        )
        resp["entity"] = {"kind": "spell", "id": spell_id, "name": spell_name}
        resp["fields"] = {
            "recorded_count": 0,
            "class_count": 0,
            "set_count": 0,
            "trainers": [],
        }
        resp["provenance"] = {
            "spell": {"source": "client:Spell", "build": client_build},
            "taught_by_eg": {"source": "world:eglink", "build": None},
            "taught_by_annot": {"source": "annot:cjber", "build": None},
        }
        resp["view"] = {
            "kind": "trainers_taught_by",
            "spell": {"id": spell_id, "name": spell_name, "subtext": subtext},
            "recorded_count": 0,
            "class_count": 0,
            "set_count": 0,
            "recorded_rows": [],
            "class_rows": [],
            "set_rows": [],
            "eg_build": None,
            "annot_build": None,
            "client_build": client_build,
            "attribution": api.get("attribution"),
        }
        return resp

    has_any = bool(api["recorded_count"] or api["class_count"] or api["set_count"])
    status = "answered" if has_any else "partial"
    reason = None if has_any else "taught_by_not_recorded"
    resp = _base_response("trainers.taught_by", [rec], status=status, reason=reason)
    resp["entity"] = {"kind": "spell", "id": spell_id, "name": spell_name}
    resp["missing"] = [] if has_any else ["taught_by"]
    resp["fields"] = {
        "recorded_count": int(api["recorded_count"]),
        "class_count": int(api["class_count"]),
        "set_count": int(api["set_count"]),
        "trainers": [
            {
                "npc_id": r["npc_id"],
                "name": r["name"],
                "rank_text": r["rank_text"],
                "costs_decoded": r["costs_decoded"],
            }
            for r in api["recorded_rows"]
        ],
    }
    resp["provenance"] = {
        "taught_by_eg": {"source": "world:eglink", "build": tb_meta.get("eg_build")},
        "taught_by_annot": {"source": "annot:cjber", "build": tb_meta.get("annot_build")},
        "spell": {"source": "client:Spell", "build": tb_meta.get("client_build")},
    }
    resp["view"] = {
        "kind": "trainers_taught_by",
        "spell": {"id": spell_id, "name": spell_name, "subtext": subtext},
        "recorded_count": int(api["recorded_count"]),
        "class_count": int(api["class_count"]),
        "set_count": int(api["set_count"]),
        "recorded_rows": api["recorded_rows"],
        "class_rows": api["class_rows"],
        "set_rows": api["set_rows"],
        "eg_build": tb_meta.get("eg_build"),
        "annot_build": tb_meta.get("annot_build"),
        "client_build": tb_meta.get("client_build"),
        "attribution": api.get("attribution"),
    }
    return resp


def _dispatch(
    conn: sqlite3.Connection, text: str, session: dict[str, Any] | None = None, world_conn: sqlite3.Connection | None = None,
    oracle_conn: sqlite3.Connection | None = None,
    diff_store: Any = None,
) -> dict[str, Any]:
    parsed_diff = _parse_diff_query(text)
    if parsed_diff is not None:
        return _diff_answer(conn, text, parsed_diff, diff_store=diff_store)
    if _is_rank(text):
        return _rank_answer(conn, text)
    if _is_compare(text):
        return _compare_items(conn, text, session)
    # Route intent preempts the world-cue (quest/npc/object) and item
    # fallbacks: an explicit "from X to Y" flight question must never
    # resolve to a quest or an item sharing a place name.
    parsed_route = _parse_route_query(text)
    if parsed_route is not None:
        return _route_answer(conn, parsed_route)
    # Chain intent likewise preempts the world-cue and item fallbacks: the
    # Stalvan chain question must never resolve to item 934, and "what's
    # after quest 5" is a chain view, not a quest fact.
    parsed_chain = _parse_chain_query(text)
    if parsed_chain is not None:
        return _chain_answer(conn, parsed_chain, world_conn)
    # Item drop-source intent preempts locate so "Where does Linen Cloth drop?"
    # resolves to drop_sources rather than map_locate.
    parsed_item_sources = _parse_item_sources_query(text)
    if parsed_item_sources is not None:
        return _item_sources_answer(conn, parsed_item_sources, oracle_conn=oracle_conn)
    # Locate intent likewise preempts the world-cue, area, and item
    # fallbacks: "where is Jitters" is a map answer, not an item miss, and
    # "what do I kill for quest 9" is a locate view, not a quest fact.
    parsed_locate = _parse_locate_query(text)
    if parsed_locate is not None:
        return _locate_answer(conn, parsed_locate, world_conn)
    # Rare intent likewise preempts the world-cue, area, and item
    # fallbacks: "rare mobs in Elwynn" is a listed-annotation view over
    # the oracle, not an npc fact, an area quest list, or an item miss.
    parsed_rare = _parse_rare_query(text)
    if parsed_rare is not None:
        return _rare_answer(conn, parsed_rare, oracle_conn)
    # Dungeon-level intent preempts the area and item fallbacks so
    # "what level should I be for Uldaman?" resolves to the dungeon's
    # GroupFinderActivity level range + group size rather than zone
    # ambiguity.
    parsed_dungeon = _parse_dungeon_level_query(conn, text)
    if parsed_dungeon is not None:
        return _dungeon_level_answer(conn, text, parsed_dungeon)
    parsed_zone = _parse_zone_level_query(conn, text)
    if parsed_zone is not None:
        return _zone_level_answer(conn, text, parsed_zone, oracle_conn=oracle_conn)
    # Item-set intent preempts world-cues and area fallback so "what is in
    # set 201 and what are the bonuses?" resolves to ItemSet 201 rather than
    # misrouting to area intent ("No such zone").
    parsed_item_set = _parse_item_set_query(text)
    if parsed_item_set is not None:
        return _item_set_answer(conn, text, parsed_item_set, world_conn=world_conn)
    parsed_vendor = _parse_vendor_sold_by_query(text)
    if parsed_vendor is not None:
        return _vendor_sold_by_answer(conn, parsed_vendor, oracle_conn)
    parsed_trainer = _parse_trainer_taught_by_query(text)
    if parsed_trainer is not None:
        return _trainer_taught_by_answer(conn, parsed_trainer, oracle_conn)
    parsed_reputation = _parse_reputation_query(text)
    if parsed_reputation is not None:
        return _reputation_answer(conn, parsed_reputation, oracle_conn=oracle_conn)
    world_cues = _world_cues(text)
    if len(world_cues) > 1:
        return _base_response("unknown", status="clarify", reason="kind_ambiguous")
    if len(world_cues) == 1:
        kind = world_cues[0]
        if world_conn is None:
            return _base_response(f"{kind}.fact", status="clarify", reason="world_layer_unavailable")
        return _world_answer(conn, world_conn, kind, text)
    parsed_area = _parse_area_query(conn, text)
    if parsed_area is not None:
        return _area_answer(conn, text, parsed_area, world_conn)
    lowered = text.lower()
    if re.search(r"\bspell\b", lowered, flags=re.IGNORECASE):
        return _spell_answer(conn, text)
    if re.search(r"\bitem\b", lowered, flags=re.IGNORECASE):
        return _item_answer(conn, text)
    if re.search(SPELL_FIELDS["power_cost"], lowered, flags=re.IGNORECASE):
        return _spell_answer(conn, text)
    if (
        not _ITEM_SOURCES_EXPLICIT_ITEM_FIELD_RE.search(lowered)
        and not _NON_SPELL_RANK_GUARD_RE.search(lowered)
    ):
        frag = _name_fragment(text)
        if _parse_spell_rank(frag) is not None:
            return _spell_answer(conn, text)
        leading = _split_leading_field(frag, "spell")
        if leading is not None and _parse_spell_rank(leading) is not None:
            return _spell_answer(conn, text)
    # "What does X do?" with no type keyword: try spells first (effects are the
    # common reading), and only fall back to an item when the spell lookup is a
    # clean miss and the name resolves to exactly one item. Ambiguity is never
    # collapsed by this fallback, and a typo'd item name still resolves through
    # the same exactly-one rule as a typed query.
    if re.search(r"\bwhat does\b.*\bdo\b", lowered, flags=re.IGNORECASE):
        spell = _spell_answer(conn, text)
        if spell["status"] != "not_found":
            return spell
        item = _resolve_one(conn, "item", text)
        if item["status"] == "ok":
            return _answer_record(conn, "item", item["record"], text, "item.fact")
        if item["status"] == "ambiguous":
            return _base_response("item.fact", status="ambiguous", candidates=item.get("candidates"))
        return spell
    return _item_answer(conn, text)


def ask(
    conn: sqlite3.Connection, query: str, state: dict[str, Any] | None = None,
    world_conn: sqlite3.Connection | None = None,
    oracle_conn: sqlite3.Connection | None = None,
    diff_store: Any = None,
) -> dict[str, Any]:
    """Answer one deterministic query, optionally updating a short session.

    Without ``state`` the call is stateless (the v1 CLI default). With a session
    dict, a follow-up reuses the last entity only when the query carries no new
    entity; a correction updates the session slots. The export is never written.
    """
    text = query.strip()
    if not text:
        return _base_response("unknown", status="error", reason="empty_query")
    if state is None:
        return _dispatch(conn, text, world_conn=world_conn, oracle_conn=oracle_conn, diff_store=diff_store)

    session = copy.deepcopy(state) if isinstance(state, dict) else _new_session()
    if _followup_fragment(text, session) is not None:
        event = "correction" if _CORRECTION_RE.search(text) else "followup"
        response = _followup_answer(conn, text, session, event, world_conn=world_conn)
    else:
        response = _dispatch(conn, text, session, world_conn=world_conn, oracle_conn=oracle_conn, diff_store=diff_store)
        if response.get("status") in ("answered", "partial"):
            uses_session_side = (
                _is_compare(text)
                and len(_ids(text, "item")) + len(_ids(text, "spell")) == 1
                and (session.get("entity") or {}).get("kind") == "item"
            )
            event = "correction" if _CORRECTION_RE.search(text) else ("followup" if uses_session_side else "new")
        elif response.get("status") in ("ambiguous", "clarify"):
            event = "clarify"
        else:
            event = "not_found"

    if response.get("status") in ("answered", "partial"):
        session = _touch_session(session, event, response, text)
    else:
        # Ambiguous/not-found/clarify must not commit an entity the user did
        # not confirm; the session keeps its last committed entity.
        session = _touch_session(session, event, response, text, commit=False)
    response["session"] = session
    response["session_event"] = event
    return response


class AskEngine:
    """Small façade so the spike can swap the parser later without callers changing."""

    def __init__(self, conn: sqlite3.Connection, world_conn: sqlite3.Connection | None = None, oracle_conn: sqlite3.Connection | None = None, diff_store: Any = None) -> None:
        self.conn = conn
        self.world_conn = world_conn
        self.oracle_conn = oracle_conn
        self.diff_store = diff_store

    def ask(self, query: str, state: dict[str, Any] | None = None) -> dict[str, Any]:
        return ask(self.conn, query, state, world_conn=self.world_conn, oracle_conn=self.oracle_conn, diff_store=self.diff_store)