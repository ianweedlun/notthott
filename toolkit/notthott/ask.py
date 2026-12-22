"""Deterministic ask-engine spike: item/spell facts and item comparisons.

No LLM, no freeform generation. The parser is deliberately small and rule-based;
entity resolution returns candidates rather than guessing. Missing data is explicit.
"""

from __future__ import annotations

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
    return records


def _resolve_one(
    conn: sqlite3.Connection, kind: str, query: str
) -> dict[str, Any]:
    ids = _ids(query, kind)
    if len(ids) > 1:
        records = _candidate_records(conn, kind, [{"id": ident} for ident in ids])
        return {"status": "ambiguous", "candidates": records}
    if len(ids) == 1:
        rec = schema.item(conn, ids[0]) if kind == "item" else schema.spell(conn, ids[0])
        if rec["availability"] == "not_available":
            return {"status": "not_found", "reason": f"{kind}_{ids[0]}_not_found"}
        return {"status": "ok", "record": rec}

    fragment = _name_fragment(query)
    if not fragment:
        return {"status": "not_found", "reason": "entity_not_parsed"}
    search = _search_items(conn, fragment) if kind == "item" else _search_spells(conn, fragment)
    if len(search) == 1:
        rec = schema.item(conn, search[0]["id"]) if kind == "item" else schema.spell(conn, search[0]["id"])
        if rec["availability"] == "not_available":
            return {"status": "not_found", "reason": f"{kind}_not_found"}
        return {"status": "ok", "record": rec}
    if len(search) > 1:
        return {"status": "ambiguous", "candidates": _candidate_records(conn, kind, search)}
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
) -> dict[str, Any]:
    response: dict[str, Any] = {
        "status": status,
        "intent": intent,
        "records": records or [],
        "reason": reason,
        "candidates": candidates or [],
    }
    if records:
        rec = records[0]
        response["build"] = rec.get("build")
        response["hotfix"] = rec.get("hotfix")
        response["gaps"] = rec.get("gaps", [])
        response["availability"] = rec.get("availability")
    return response


def _item_answer(conn: sqlite3.Connection, query: str) -> dict[str, Any]:
    resolved = _resolve_one(conn, "item", query)
    if resolved["status"] != "ok":
        return _base_response("item.fact", status=resolved["status"], reason=resolved.get("reason"), candidates=resolved.get("candidates"))
    rec = resolved["record"]
    fields = _select_fields(query, "item")
    values, missing = _values(rec, fields)
    empty_text = _empty_text(rec, fields)
    response = _base_response("item.fact", [rec], status=_status(rec, fields, missing))
    response.update(
        {
            "entity": {"kind": "item", "id": rec["id"], "name": rec["fields"].get("name")},
            "fields": values,
            "missing": missing,
            "empty_text": empty_text,
            "provenance": {field: rec["provenance"].get(field) for field in fields},
        }
    )
    return response


def _spell_answer(conn: sqlite3.Connection, query: str) -> dict[str, Any]:
    resolved = _resolve_one(conn, "spell", query)
    if resolved["status"] != "ok":
        return _base_response("spell.fact", status=resolved["status"], reason=resolved.get("reason"), candidates=resolved.get("candidates"))
    rec = resolved["record"]
    fields = _select_fields(query, "spell")
    values, missing = _values(rec, fields)
    empty_text = _empty_text(rec, fields)
    content_fields = fields
    if len(fields) > 1:
        content_fields = tuple(field for field in fields if field != "name") or fields
    response = _base_response("spell.fact", [rec], status=_status(rec, fields, missing, content_fields))
    response.update(
        {
            "entity": {"kind": "spell", "id": rec["id"], "name": rec["fields"].get("name")},
            "fields": values,
            "missing": missing,
            "empty_text": empty_text,
            "provenance": {field: rec["provenance"].get(field) for field in fields},
        }
    )
    return response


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


def _compare_items(conn: sqlite3.Connection, query: str) -> dict[str, Any]:
    parts = _split_compare(query)
    if parts is None:
        return _base_response("compare.items", status="clarify", reason="compare_entities_not_parsed")
    left_query, right_query = parts
    left = _resolve_one(conn, "item", left_query)
    right = _resolve_one(conn, "item", right_query)
    if left["status"] != "ok" or right["status"] != "ok":
        return _base_response(
            "compare.items",
            status=left["status"] if left["status"] != "ok" else right["status"],
            reason="compare_entity_not_resolved",
            candidates=(left.get("candidates") or []) + (right.get("candidates") or []),
        )
    recs = [left["record"], right["record"]]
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


def ask(conn: sqlite3.Connection, query: str) -> dict[str, Any]:
    """Answer one deterministic query. Returns a JSON-serializable dict."""
    text = query.strip()
    if not text:
        return _base_response("unknown", status="error", reason="empty_query")
    lowered = text.lower()
    if lowered.startswith("compare ") or " compare " in lowered or " versus " in lowered or " vs " in lowered:
        return _compare_items(conn, text)
    if re.search(r"\bspell\b", text, flags=re.IGNORECASE):
        return _spell_answer(conn, text)
    return _item_answer(conn, text)


class AskEngine:
    """Small façade so the spike can swap the parser later without callers changing."""

    def __init__(self, conn: sqlite3.Connection) -> None:
        self.conn = conn

    def ask(self, query: str) -> dict[str, Any]:
        return ask(self.conn, query)