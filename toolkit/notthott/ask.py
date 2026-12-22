"""Deterministic ask-engine spike: item/spell facts and item comparisons.

No LLM, no freeform generation. The parser is deliberately small and rule-based;
entity resolution returns candidates rather than guessing. Missing data is explicit.
"""

from __future__ import annotations

import copy
import re
import sqlite3
from typing import Any

from . import schema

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
    r"description|details|effects?|aura(?:\s+description)?|subtext|name"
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

    resolved = _resolve_fragment(conn, kind, fragment)
    if resolved["status"] != "not_found":
        return resolved

    # "<entity> <field>" with no cue: the trailing field words are not part of
    # the name. Retried only after the literal string missed, and only a unique
    # entity is accepted; ambiguity is reported, never resolved by preference.
    leading = _split_leading_field(fragment, kind)
    if leading is not None and leading != fragment:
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


def spell_effect_values(conn: sqlite3.Connection, spell_id: int) -> dict[str, str]:
    """Map ``$sN`` to effect base values for one spell, where that is unambiguous.

    ``$sN`` refers to effect slot ``N-1``. A slot is used only when every
    difficulty row for it agrees on one base-point value and the effect does not
    scale with level; anything else is left out so the caller can report it as
    unresolved instead of guessing. An export without SpellEffect resolves
    nothing.
    """
    try:
        rows = conn.execute(
            "SELECT EffectIndex, EffectBasePointsF, ScalingClass "
            "FROM SpellEffect WHERE SpellID = ?",
            (spell_id,),
        ).fetchall()
    except sqlite3.OperationalError:
        return {}
    slots: dict[int, list[tuple[Any, Any]]] = {}
    for row in rows:
        if row["EffectIndex"] is None:
            continue
        slots.setdefault(int(row["EffectIndex"]), []).append(
            (row["EffectBasePointsF"], row["ScalingClass"])
        )
    values: dict[str, str] = {}
    for index, entries in slots.items():
        points = {value for value, _scaling in entries}
        if len(points) != 1 or any(scaling for _value, scaling in entries):
            continue
        value = points.pop()
        if value is None:
            continue
        number = float(value)
        values[f"$s{index + 1}"] = str(int(number)) if number.is_integer() else f"{number:g}"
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


def _compare_items(
    conn: sqlite3.Connection, query: str, session: dict[str, Any] | None = None
) -> dict[str, Any]:
    session = session or {}
    parts = _split_compare(query)
    if parts is None:
        # A single-side compare after a turn ("compare with item 44") reuses the
        # session entity for the missing side; never guess which side it was.
        ids = _ids(query, "item") + _ids(query, "spell")
        session_entity = session.get("entity") or {}
        if len(ids) == 1 and session_entity.get("kind") == "item" and session_entity.get("id") is not None:
            rest = re.sub(r"^\s*(?:please\s+)?compare\s+(?:with\s+)?", "", query, flags=re.IGNORECASE).strip()
            parts = (f"item {int(session_entity['id'])}", rest)
        else:
            return _base_response("compare.items", status="clarify", reason="compare_entities_not_parsed")
    left_query, right_query = parts
    left_is_spell = bool(re.search(r"\bspell\b", left_query, re.IGNORECASE))
    right_is_spell = bool(re.search(r"\bspell\b", right_query, re.IGNORECASE))
    if left_is_spell and right_is_spell:
        return _base_response("compare.items", status="clarify", reason="spell_compare_not_supported")
    if left_is_spell != right_is_spell:
        return _base_response("compare.items", status="clarify", reason="mixed_entity_types_not_supported")
    left: dict[str, Any] = _resolve_one(conn, "item", left_query)
    right: dict[str, Any] = _resolve_one(conn, "item", right_query)
    if (left["status"] != "ok" or right["status"] != "ok") and session.get("entity", {}).get("kind") == "item":
        reused = _session_item_record(conn, session)
        if reused is not None:
            if left["status"] != "ok":
                left = {"status": "ok", "record": reused}
            if right["status"] != "ok":
                right = {"status": "ok", "record": reused}
    if left["status"] != "ok" or right["status"] != "ok":
        return _base_response(
            "compare.items",
            status=left["status"] if left["status"] != "ok" else right["status"],
            reason="compare_entity_not_resolved",
            candidates=(left.get("candidates") or []) + (right.get("candidates") or []),
        )
    recs: list[dict[str, Any]] = [left["record"], right["record"]]
    values = [{field: rec["fields"].get(field) for field in DEFAULT_COMPARE_FIELDS} for rec in recs]
    missing = [
        field
        for field in DEFAULT_COMPARE_FIELDS
        if values[0].get(field) is None or values[1].get(field) is None
    ]
    response = _base_response(
        "compare.items",
        recs,
        status="partial" if missing else "answered",
    )
    response.update(
        {
            "entities": [
                {"kind": "item", "id": rec["id"], "name": rec["fields"].get("name")}
                for rec in recs
            ],
            "fields": DEFAULT_COMPARE_FIELDS,
            "comparison": values,
            "missing": missing,
            "provenance": [
                {field: rec["provenance"].get(field) for field in DEFAULT_COMPARE_FIELDS}
                for rec in recs
            ],
        }
    )
    return response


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
    r"description|details|flavor|subtext|aura(?:\s+description)?|effects?|stats?|spell\s+data)"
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
    if commit:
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
    conn: sqlite3.Connection, text: str, session: dict[str, Any], event: str
) -> dict[str, Any]:
    entity = session.get("entity") or {}
    frag = _followup_fragment(text, session) or ""
    if frag in {"the other one", "other one"} and session.get("compare_pair"):
        pair = [int(value) for value in session["compare_pair"]]
        last = session.get("last_entity_id")
        other = pair[0] if last == pair[1] else pair[1]
        rec = schema.item(conn, other)
        if rec["availability"] == "not_available":
            return _base_response("item.fact", status="not_found", reason=f"item_{other}_not_found")
        return _answer_record(conn, "item", rec, text, "item.fact")
    kind = entity.get("kind")
    ident = entity.get("id")
    if kind not in ("item", "spell") or ident is None:
        return _base_response("unknown", status="clarify", reason="session_entity_missing")
    rec = schema.item(conn, int(ident)) if kind == "item" else schema.spell(conn, int(ident))
    if rec["availability"] == "not_available":
        return _base_response(f"{kind}.fact", status="not_found", reason=f"{kind}_{int(ident)}_not_found")
    return _answer_record(conn, kind, rec, text, f"{kind}.fact")


def _dispatch(
    conn: sqlite3.Connection, text: str, session: dict[str, Any] | None = None
) -> dict[str, Any]:
    if _is_compare(text):
        return _compare_items(conn, text, session)
    lowered = text.lower()
    if re.search(r"\bspell\b", lowered, flags=re.IGNORECASE):
        return _spell_answer(conn, text)
    if re.search(r"\bitem\b", lowered, flags=re.IGNORECASE):
        return _item_answer(conn, text)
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
    conn: sqlite3.Connection, query: str, state: dict[str, Any] | None = None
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
        return _dispatch(conn, text)

    session = copy.deepcopy(state) if isinstance(state, dict) else _new_session()
    if _followup_fragment(text, session) is not None:
        event = "correction" if _CORRECTION_RE.search(text) else "followup"
        response = _followup_answer(conn, text, session, event)
    else:
        response = _dispatch(conn, text, session)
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

    def __init__(self, conn: sqlite3.Connection) -> None:
        self.conn = conn

    def ask(self, query: str, state: dict[str, Any] | None = None) -> dict[str, Any]:
        return ask(self.conn, query, state)