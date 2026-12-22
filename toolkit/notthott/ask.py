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
        return _base_response("item.fact", status=resolved["status"], reason=resolved.get("reason"), candidates=resolved.get("candidates"))
    return _answer_record(conn, "item", resolved["record"], query, "item.fact")


def _spell_answer(conn: sqlite3.Connection, query: str) -> dict[str, Any]:
    resolved = _resolve_one(conn, "spell", query)
    if resolved["status"] != "ok":
        return _base_response("spell.fact", status=resolved["status"], reason=resolved.get("reason"), candidates=resolved.get("candidates"))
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
    # collapsed by this fallback.
    if re.search(r"\bwhat does\b.*\bdo\b", lowered, flags=re.IGNORECASE):
        spell = _spell_answer(conn, text)
        if spell["status"] != "not_found":
            return spell
        fragment = _name_fragment(text)
        items = _search_items(conn, fragment) if fragment else []
        if len(items) == 1:
            return _item_answer(conn, text)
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