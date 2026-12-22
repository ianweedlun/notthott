#!/usr/bin/env python3
"""Build the real ask-engine eval set (50-100 queries) from the private export.

Expected values are read with direct SQL against Item/ItemSparse/Spell/SpellName,
not through `notthott.schema` or `notthott.ask`. That keeps the oracle independent
of the code under test: a bug in the read model cannot quietly write its own
expected values.

The generated CSV is the eval artifact; rerun this script only against a pinned
export and review the diff before committing. A changed expected value is a data
finding, not a reason to edit the export.

Usage:
    python toolkit/validation/make_ask_eval.py \
        --db /tmp/reexport-spell87/wowf-1.60.1.71542.sqlite \
        --out toolkit/validation/ask-eval-02.csv
"""

from __future__ import annotations

import argparse
import csv
import json
import sqlite3
import sys
from pathlib import Path
from typing import Any

COMPARE_FIELDS = (
    "name",
    "item_level",
    "quality_id",
    "required_level",
    "inventory_type",
)


def _connect(path: str) -> sqlite3.Connection:
    conn = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn


def _like(value: str) -> str:
    return "%" + value.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_") + "%"


def item_row(conn: sqlite3.Connection, item_id: int) -> dict[str, Any] | None:
    row = conn.execute(
        """
        SELECT i.ID, i.ClassID, i.SubclassID, i.InventoryType, i.IconFileDataID,
               s.Display_lang, s.Description_lang, s.ItemLevel, s.RequiredLevel,
               s.OverallQualityID, s.InventoryType AS sparse_inventory_type
        FROM Item i
        LEFT JOIN ItemSparse s ON s.ID = i.ID
        WHERE i.ID = ?
        """,
        (item_id,),
    ).fetchone()
    if row is None:
        return None
    return {
        "id": row["ID"],
        "class_id": row["ClassID"],
        "subclass_id": row["SubclassID"],
        # schema.item prefers ItemSparse.InventoryType when the sparse row exists.
        "inventory_type": row["sparse_inventory_type"]
        if row["sparse_inventory_type"] is not None
        else row["InventoryType"],
        "name": row["Display_lang"],
        "description": row["Description_lang"],
        "item_level": row["ItemLevel"],
        "required_level": row["RequiredLevel"],
        "quality_id": row["OverallQualityID"],
    }


def spell_row(conn: sqlite3.Connection, spell_id: int) -> dict[str, Any] | None:
    row = conn.execute(
        """
        SELECT s.ID, n.Name_lang, s.NameSubtext_lang, s.Description_lang, s.AuraDescription_lang
        FROM Spell s
        JOIN SpellName n ON n.ID = s.ID
        WHERE s.ID = ?
        """,
        (spell_id,),
    ).fetchone()
    if row is None:
        return None
    return {
        "id": row["ID"],
        "name": row["Name_lang"],
        "subtext": row["NameSubtext_lang"],
        "description": row["Description_lang"],
        "aura_description": row["AuraDescription_lang"],
    }


def item_name_candidates(conn: sqlite3.Connection, name: str) -> list[int]:
    return [
        int(row["ID"])
        for row in conn.execute(
            """
            SELECT i.ID
            FROM Item i
            JOIN ItemSparse s ON s.ID = i.ID
            WHERE s.Display_lang LIKE ? ESCAPE '\\'
            ORDER BY i.ID
            """,
            (_like(name),),
        )
    ]


def spell_name_candidates(conn: sqlite3.Connection, name: str) -> list[int]:
    return [
        int(row["ID"])
        for row in conn.execute(
            """
            SELECT s.ID
            FROM Spell s
            JOIN SpellName n ON n.ID = s.ID
            WHERE n.Name_lang LIKE ? ESCAPE '\\'
            ORDER BY s.ID
            """,
            (_like(name),),
        )
    ]


def pin_name(conn: sqlite3.Connection, name: str, ident: int, kind: str = "item") -> None:
    """Assert a display name resolves to exactly one known id.

    The oracle reads the export directly, so a query whose name is ambiguous or
    bound to the wrong entity fails generation instead of silently pinning a
    different expected id.
    """
    found = item_name_candidates(conn, name) if kind == "item" else spell_name_candidates(conn, name)
    assert found == [ident], f"name {name!r} should resolve to exactly {ident}, got {found}"


def compare_missing(
    left: dict[str, Any] | None, right: dict[str, Any] | None, fields: tuple[str, ...] = COMPARE_FIELDS
) -> list[str]:
    return [field for field in fields if (left or {}).get(field) is None or (right or {}).get(field) is None]


def _session(
    kind: str,
    ident: int,
    name: str | None,
    intent: str,
    fields: list[str],
    pair: list[int] | None = None,
) -> dict[str, Any]:
    return {
        "version": 1,
        "entity": {"kind": kind, "id": ident, "name": name},
        "intent": intent,
        "fields": fields,
        "compare_pair": pair,
        "last_entity_id": ident,
        "last_query": None,
        "turns": 1,
        "clarifications": 0,
        "history": [],
    }


def _row(
    *,
    query: str,
    intent: str,
    kind: str,
    entity_id: str,
    field: str,
    status: str,
    value: Any = None,
    missing: list[str] | None = None,
    empty_text: list[str] | None = None,
    event: str | None = None,
    candidates: list[int] | None = None,
    session_entity: int | None = None,
    setup: dict[str, Any] | None = None,
    reset: bool = False,
    chain: bool = False,
    reason: str = "",
    search_term: str = "",
    notes: str = "",
) -> dict[str, Any]:
    return {
        "query": query,
        "intent": intent,
        "entity_kind": kind,
        "entity_id": entity_id,
        "field": field,
        "expected_status": status,
        "expected_value": "" if value is None else value,
        "expected_missing": ";".join(missing or []),
        "expected_empty_text": ";".join(empty_text or []),
        "expected_event": event or "",
        "expected_candidate_ids": ";".join(str(i) for i in (candidates or [])),
        "expected_session_entity": "" if session_entity is None else str(session_entity),
        "setup": json.dumps(setup, ensure_ascii=False) if setup is not None else "",
        "reset": "1" if reset else "",
        "chain": "1" if chain else "",
        "expected_reason": reason,
        "search_term": search_term,
        "notes": notes,
    }


def build(conn: sqlite3.Connection) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []

    def item_fact(
        query: str,
        ident: int,
        field: str,
        status: str,
        value: Any = None,
        missing: list[str] | None = None,
        empty: list[str] | None = None,
        notes: str = "",
        search_term: str | None = None,
    ) -> None:
        row = item_row(conn, ident)
        if status == "not_found":
            assert row is None, f"expected item {ident} to be absent, but it exists"
            rows.append(
                _row(
                    query=query,
                    intent="item.fact",
                    kind="item",
                    entity_id=str(ident),
                    field=field,
                    status="not_found",
                    search_term=search_term or str(ident),
                    notes=notes,
                )
            )
            return
        assert row is not None, f"item {ident} missing from export"
        if status == "answered":
            assert value is not None, f"missing expected value for {query!r} {field}"
            assert row[field] == value, f"{query!r}: expected {value!r}, export has {row[field]!r}"
        elif status == "partial":
            if missing is None:
                missing = [field] if (row[field] is None and not empty) else []
            if not empty:
                assert field in missing, f"{query!r}: expected {field} missing, got {missing}"
        rows.append(
            _row(
                query=query,
                intent="item.fact",
                kind="item",
                entity_id=str(ident),
                field=field,
                status=status,
                value=value,
                missing=missing,
                empty_text=empty,
                search_term=search_term if search_term is not None else (row["name"] or str(ident)),
                notes=notes,
            )
        )

    def spell_fact(
        query: str,
        ident: int,
        field: str,
        status: str,
        value: Any = None,
        missing: list[str] | None = None,
        empty: list[str] | None = None,
        notes: str = "",
        search_term: str | None = None,
    ) -> None:
        row = spell_row(conn, ident)
        if status == "not_found":
            assert row is None, f"expected spell {ident} to be absent, but it exists"
            rows.append(
                _row(
                    query=query,
                    intent="spell.fact",
                    kind="spell",
                    entity_id=str(ident),
                    field=field,
                    status="not_found",
                    search_term=search_term or str(ident),
                    notes=notes,
                )
            )
            return
        assert row is not None, f"spell {ident} missing from export"
        if status == "answered":
            assert value is not None, f"missing expected value for {query!r} {field}"
            assert row[field] == value, f"{query!r}: expected {value!r}, export has {row[field]!r}"
        elif status == "partial":
            if missing is None:
                missing = [field] if (row[field] is None and not empty) else []
            if not empty:
                assert field in missing, f"{query!r}: expected {field} missing, got {missing}"
        rows.append(
            _row(
                query=query,
                intent="spell.fact",
                kind="spell",
                entity_id=str(ident),
                field=field,
                status=status,
                value=value,
                missing=missing,
                empty_text=empty,
                search_term=search_term if search_term is not None else (row["name"] or str(ident)),
                notes=notes,
            )
        )

    def item_named(
        query: str,
        name: str,
        ident: int,
        field: str,
        status: str,
        value: Any = None,
        missing: list[str] | None = None,
        empty: list[str] | None = None,
        notes: str = "",
        search_term: str | None = None,
    ) -> None:
        pin_name(conn, name, ident, "item")
        item_fact(query, ident, field, status, value, missing, empty, notes, search_term=search_term)

    def spell_named(
        query: str,
        name: str,
        ident: int,
        field: str,
        status: str,
        value: Any = None,
        missing: list[str] | None = None,
        empty: list[str] | None = None,
        notes: str = "",
        search_term: str | None = None,
    ) -> None:
        pin_name(conn, name, ident, "spell")
        spell_fact(query, ident, field, status, value, missing, empty, notes, search_term=search_term)

    def compare_row(
        query: str,
        left: int,
        right: int,
        status: str,
        missing: list[str] | None = None,
        notes: str = "",
        chain: bool = False,
        reset: bool = False,
        event: str | None = None,
        session_entity: int | None = None,
    ) -> None:
        left_row = item_row(conn, left)
        right_row = item_row(conn, right)
        if status == "not_found":
            assert left_row is None or right_row is None, f"expected a missing side in {query!r}"
        if missing is None:
            missing = compare_missing(left_row, right_row)
        rows.append(
            _row(
                query=query,
                intent="compare.items",
                kind="item",
                entity_id=f"{left};{right}",
                field="",
                status=status,
                missing=missing,
                search_term=f"{left_row['name'] or left} | {right_row['name'] or right}" if left_row and right_row else "",
                chain=chain,
                reset=reset,
                event=event,
                session_entity=session_entity,
                notes=notes,
            )
        )

    def ambiguous(
        query: str,
        intent: str,
        kind: str,
        candidates: list[int],
        field: str = "",
        search_term: str = "",
        notes: str = "",
    ) -> None:
        rows.append(
            _row(
                query=query,
                intent=intent,
                kind=kind,
                entity_id="",
                field=field,
                status="ambiguous",
                candidates=candidates,
                search_term=search_term,
                notes=notes,
            )
        )

    def compare(
        query: str,
        left: int,
        right: int,
        status: str,
        missing: list[str] | None = None,
        notes: str = "",
    ) -> None:
        left_row = item_row(conn, left)
        right_row = item_row(conn, right)
        if status == "not_found":
            assert left_row is None or right_row is None, f"expected a missing side in {query!r}"
            left_term = left_row["name"] if left_row else left
            right_term = right_row["name"] if right_row else right
            rows.append(
                _row(
                    query=query,
                    intent="compare.items",
                    kind="item",
                    entity_id=f"{left};{right}",
                    field="",
                    status="not_found",
                    search_term=f"{left_term} | {right_term}",
                    notes=notes,
                )
            )
            return
        assert left_row is not None and right_row is not None, f"compare entity missing: {query!r}"
        if missing is None:
            missing = compare_missing(left_row, right_row)
        rows.append(
            _row(
                query=query,
                intent="compare.items",
                kind="item",
                entity_id=f"{left};{right}",
                field="",
                status=status,
                missing=missing,
                search_term=f"{left_row['name'] or left} | {right_row['name'] or right}",
                notes=notes,
            )
        )

    # --- item facts by ID -------------------------------------------------
    item_fact("What is the item level of item 2189?", 2189, "item_level", "answered", 100)
    item_fact("What is the required level of item 2189?", 2189, "required_level", "answered", 95)
    item_fact("What is the quality of item 2189?", 2189, "quality_id", "answered", 6)
    item_fact("What is the name of item 2189?", 2189, "name", "answered", "Tigole's Boomstick (TEST)")
    item_fact("What is the inventory type of item 2189?", 2189, "inventory_type", "answered", 21)
    item_fact("What is the item level of item 39?", 39, "item_level", "answered", 1)
    item_fact("What is the required level of item 44?", 44, "required_level", "answered", 1)
    item_fact("What is the quality of item 44?", 44, "quality_id", "answered", 0)
    item_fact("What is the item level of item 121?", 121, "item_level", "answered", 1)
    item_fact("What is the required level of item 121?", 121, "required_level", "answered", 0)
    item_fact("What is the name of item 208424?", 208424, "name", "answered", "Sun Shades")
    item_fact(
        "What is the description of item 208424?",
        208424,
        "description",
        "answered",
        "Do not stare directly at bright objects.",
    )
    item_fact("What is the item level of item 13727?", 13727, "item_level", "answered", 100)
    item_fact("What is the required level of item 13727?", 13727, "required_level", "answered", 100)

    # --- item facts by name ----------------------------------------------
    item_fact("What is the item level of Sun Shades?", 208424, "item_level", "answered", 100)
    item_fact("What is the required level of Sun Shades?", 208424, "required_level", "answered", 0)
    item_fact("What is the quality of Neltharion's Tear?", 19379, "quality_id", "answered", 4)
    item_fact("What is the item level of Pure Elementium Band?", 19382, "item_level", "answered", 83)

    # --- item missing / empty text ---------------------------------------
    item_fact("What is the item level of item 17?", 17, "item_level", "partial", missing=["item_level"])
    rows.append(
        _row(
            query="Tell me about item 17.",
            intent="item.fact",
            kind="item",
            entity_id="17",
            field="",
            status="partial",
            missing=["name", "item_level", "quality_id", "required_level"],
            search_term="17",
            notes="No ItemSparse row: every default summary field is missing.",
        )
    )
    item_fact(
        "What is the description of item 39?",
        39,
        "description",
        "partial",
        value="",
        empty=["description"],
        notes="Empty string is an explicit no-text value, not a NULL gap.",
    )
    item_fact(
        "What is the description of item 2189?",
        2189,
        "description",
        "partial",
        value="",
        empty=["description"],
        notes="Same empty-text semantics on a known item.",
    )

    # --- spell facts by ID ------------------------------------------------
    spell_fact(
        "What does spell 56 do?",
        56,
        "description",
        "answered",
        "Stuns target for $d.",
        notes="Effect text plus aura; both present.",
    )
    spell_fact(
        "What does spell 67 do?",
        67,
        "aura_description",
        "answered",
        "Strength and Agility reduced by $s1%.",
        notes="Description is an explicit empty string; aura carries the effect.",
    )
    spell_fact("What is the name of spell 143?", 143, "name", "answered", "Fireball")
    spell_fact(
        "What does spell 143 do?",
        143,
        "description",
        "answered",
        "Hurls a fiery ball that causes $s1 Fire damage and an additional $o2 Fire damage over $d.",
    )
    spell_fact(
        "What does spell 5 do?",
        5,
        "description",
        "answered",
        "Instantly Kills the target.  I hope you feel good about yourself now.....",
        notes="Description-only spell; aura is an explicit empty string.",
    )
    spell_fact("What is the name of spell 720?", 720, "name", "answered", "Entangle")
    spell_fact("What is the aura description of spell 720?", 720, "aura_description", "answered", "Entangled")
    spell_fact("What is the subtext of spell 67?", 67, "subtext", "answered", "Rank 1")
    spell_fact(
        "What does spell 3 do?",
        3,
        "description",
        "partial",
        value="",
        empty=["description", "aura_description"],
        notes="All selected spell text is empty; partial with empty_text, not a fabricated gap.",
    )
    rows.append(
        _row(
            query="Tell me about spell 3.",
            intent="spell.fact",
            kind="spell",
            entity_id="3",
            field="",
            status="partial",
            empty_text=["subtext", "description", "aura_description"],
            search_term="3",
            notes="Name is present but not substantive for an 'about' query.",
        )
    )
    rows.append(
        _row(
            query="Tell me about spell 67.",
            intent="spell.fact",
            kind="spell",
            entity_id="67",
            field="",
            status="answered",
            empty_text=["description"],
            search_term="Vindication",
            notes="Aura and subtext present; description is an explicit empty string.",
        )
    )
    rows.append(
        _row(
            query="Tell me about spell 720.",
            intent="spell.fact",
            kind="spell",
            entity_id="720",
            field="",
            status="answered",
            empty_text=["subtext", "description"],
            search_term="Entangle",
            notes="Aura present; subtext/description are explicit empty strings.",
        )
    )
    spell_fact(
        "What does spell 45 do?",
        45,
        "description",
        "answered",
        "Knocks nearby enemies back.",
        notes="Second description-only spell.",
    )
    spell_fact("What does spell 999999 do?", 999999, "description", "not_found")
    spell_fact("What is the name of spell 999999?", 999999, "name", "not_found")
    rows.append(
        _row(
            query="What does the Flying Pig do?",
            intent="spell.fact",
            kind="spell",
            entity_id="",
            field="",
            status="not_found",
            search_term="Flying Pig",
            notes="Name search with zero hits must be explicit.",
        )
    )

    # --- comparisons ------------------------------------------------------
    compare("Compare item 39 and item 44.", 39, 44, "answered", [])
    compare("Compare item 2189 and item 208424.", 2189, 208424, "answered", [])
    compare("Compare item 13727 and item 2189.", 13727, 2189, "answered", [])
    compare("Compare item 208424 and item 19379.", 208424, 19379, "answered", [])
    compare(
        "Compare item 17 and item 25.",
        17,
        25,
        "partial",
        ["name", "item_level", "quality_id", "required_level"],
    )
    compare(
        "Compare item 121 and item 17.",
        121,
        17,
        "partial",
        ["name", "item_level", "quality_id", "required_level"],
    )
    compare("Compare item 25 and item 999999.", 25, 999999, "not_found")
    compare("Compare item 999999 and item 1000000.", 999999, 1000000, "not_found")
    rows.append(
        _row(
            query="Compare item 39 and spell 56.",
            intent="compare.items",
            kind="item",
            entity_id="",
            field="",
            status="clarify",
            reason="mixed_entity_types_not_supported",
            search_term="Recruit's Pants | Stun",
            notes="Spell compare is deferred; mixed types must not fall through to an item lookup.",
        )
    )
    rows.append(
        _row(
            query="Compare spell 56 and spell 67.",
            intent="compare.items",
            kind="item",
            entity_id="",
            field="",
            status="clarify",
            reason="spell_compare_not_supported",
            search_term="Stun | Vindication",
            notes="Spell compare is out of scope; explicit deferral, not a silent item match.",
        )
    )

    # --- ambiguous names ---------------------------------------------------
    taming = item_name_candidates(conn, "Taming Rod")
    top_right = item_name_candidates(conn, "Top-Right Map Piece")
    top_left = item_name_candidates(conn, "Top-Left Map Piece")
    assert len(taming) == 18, f"Taming Rod candidate count changed: {len(taming)}"
    assert len(top_right) == 5, f"Top-Right Map Piece candidate count changed: {len(top_right)}"
    assert len(top_left) == 5, f"Top-Left Map Piece candidate count changed: {len(top_left)}"
    ambiguous("What is the item level of Taming Rod?", "item.fact", "item", taming, "item_level", search_term="Taming Rod")
    ambiguous(
        "What is the item level of Top-Right Map Piece?",
        "item.fact",
        "item",
        top_right,
        "item_level",
        search_term="Top-Right Map Piece",
    )
    ambiguous(
        "What is the name of Top-Left Map Piece?",
        "item.fact",
        "item",
        top_left,
        "name",
        search_term="Top-Left Map Piece",
    )
    ambiguous("Tell me about Taming Rod.", "item.fact", "item", taming, search_term="Taming Rod")
    rows.append(
        _row(
            query="Compare Taming Rod and item 25.",
            intent="compare.items",
            kind="item",
            entity_id="",
            field="",
            status="ambiguous",
            candidates=taming,
            search_term="Taming Rod",
            notes="Left side ambiguous; right side resolves, but the comparison does not silently pick a winner.",
        )
    )

    # --- not-found by name --------------------------------------------------
    rows.append(
        _row(
            query="What is the item level of Unicorns?",
            intent="item.fact",
            kind="item",
            entity_id="",
            field="item_level",
            status="not_found",
            search_term="Unicorns",
            notes="Zero name hits, explicit not-found.",
        )
    )

    # --- explicit session setup rows -----------------------------------------
    rows.append(
        _row(
            query="What about its aura?",
            intent="spell.fact",
            kind="spell",
            entity_id="56",
            field="aura_description",
            status="answered",
            value="Stunned.",
            event="followup",
            session_entity=56,
            setup=_session("spell", 56, "Stun", "spell.fact", ["description"]),
            notes="Follow-up reuses the last spell and adjusts the field.",
        )
    )
    rows.append(
        _row(
            query="Compare with item 44",
            intent="compare.items",
            kind="item",
            entity_id="39;44",
            field="",
            status="answered",
            missing=[],
            event="followup",
            session_entity=44,
            setup=_session("item", 39, "Recruit's Pants", "item.fact", ["item_level"]),
            notes="Single-side compare reuses the session item for the missing side.",
        )
    )
    rows.append(
        _row(
            query="Actually, what about the required level?",
            intent="item.fact",
            kind="item",
            entity_id="39",
            field="required_level",
            status="answered",
            value=1,
            event="correction",
            session_entity=39,
            setup=_session("item", 39, "Recruit's Pants", "item.fact", ["item_level"]),
            notes="Correction without a new entity updates the field slot on the same entity.",
        )
    )

    # --- follow-up/correction chain (sequential state) -------------------------
    rows.append(
        _row(
            query="What is the item level of item 39?",
            intent="item.fact",
            kind="item",
            entity_id="39",
            field="item_level",
            status="answered",
            value=1,
            event="new",
            session_entity=39,
            reset=True,
            chain=True,
            notes="Chain start: resets any prior session.",
        )
    )
    chain_specs = [
        # query, intent, kind, entity_id, field, status, value, missing, event, session_entity, candidates, notes
        ("What is the required level?", "item.fact", "item", "39", "required_level", "answered", 1, [], "followup", 39, None, "Follow-up reuses item 39 and adjusts the field."),
        ("What about the quality?", "item.fact", "item", "39", "quality_id", "answered", 0, [], "followup", 39, None, "Another field adjustment on the same entity."),
        ("Actually, I meant item 44.", "item.fact", "item", "44", "", "answered", None, [], "correction", 44, None, "Correction with a new entity replaces the session entity."),
        ("What about the required level?", "item.fact", "item", "44", "required_level", "answered", 1, [], "followup", 44, None, "Follow-up after a correction uses the corrected entity."),
        ("compare with item 2189", "compare.items", "item", "44;2189", "", "answered", None, [], "followup", 2189, None, "Single-side compare reuses the corrected entity and stores the pair."),
        ("What is the item level of Taming Rod?", "item.fact", "item", "", "item_level", "ambiguous", None, [], "clarify", 2189, taming, "Ambiguity must not commit the new name; session stays on 2189."),
        ("What about the required level?", "item.fact", "item", "2189", "required_level", "answered", 95, [], "followup", 2189, None, "Proves the ambiguous turn did not overwrite the session."),
        ("the other one", "item.fact", "item", "44", "", "answered", None, [], "followup", 44, None, "'The other one' resolves the other side of the compare pair."),
    ]
    for (
        query,
        intent,
        kind,
        entity_id,
        field,
        status,
        value,
        missing,
        event,
        session_entity,
        candidates,
        notes,
    ) in chain_specs:
        rows.append(
            _row(
                query=query,
                intent=intent,
                kind=kind,
                entity_id=entity_id,
                field=field,
                status=status,
                value=value,
                missing=missing,
                event=event,
                candidates=candidates,
                session_entity=session_entity,
                chain=True,
                notes=notes,
            )
        )

    # --- typo cases (expected to resolve to the correctly spelled entity) ----------
    # search_term carries the typo, i.e. what a user would actually type into
    # the search box, so the baseline measures the same string the ask row does.
    item_named(
        "What is the item level of Tigole's Boomstik?",
        "Tigole's Boomstick (TEST)",
        2189,
        "item_level",
        "answered",
        100,
        notes="Dropped final letter in the name; no edit-distance fallback yet.",
        search_term="Tigole's Boomstik",
    )
    item_named(
        "What is the required level of Neltharions Tear?",
        "Neltharion's Tear",
        19379,
        "required_level",
        "answered",
        60,
        notes="Dropped apostrophe; 0 LIKE hits, so this is a gap not a resolution.",
        search_term="Neltharions Tear",
    )
    item_named(
        "What is the item level of Sun Shadez?",
        "Sun Shades",
        208424,
        "item_level",
        "answered",
        100,
        notes="Plural typo; 0 hits without tolerance.",
        search_term="Sun Shadez",
    )
    item_named(
        "What is the item level of Tigole's Boomstic?",
        "Tigole's Boomstick (TEST)",
        2189,
        "item_level",
        "answered",
        100,
        notes="Dropped k happens to be a prefix of the true name, so the substring "
        "match resolves it; not evidence of typo tolerance.",
        search_term="Tigole's Boomstic",
    )
    item_named(
        "What is the item level of Tigoles Boomstick?",
        "Tigole's Boomstick (TEST)",
        2189,
        "item_level",
        "answered",
        100,
        notes="Apostrophe dropped; 0 hits. Same gap as the other apostrophe cases.",
        search_term="Tigoles Boomstick",
    )

    # --- synonym / alternative wording ---------------------------------------
    item_fact("What is the ilvl of item 2189?", 2189, "item_level", "answered", 100)
    item_fact("What is the req level of item 39?", 39, "required_level", "answered", 1)
    item_fact("What is the quality id of item 39?", 39, "quality_id", "answered", 0)
    item_fact("What is the type of item 2189?", 2189, "inventory_type", "answered", 21)
    spell_fact(
        "What are the effects of spell 56?",
        56,
        "description",
        "answered",
        "Stuns target for $d.",
        notes="'effects' maps to the spell description field.",
    )

    # --- word order ----------------------------------------------------------
    item_named(
        "What's the item level of Tigole's Boomstick?",
        "Tigole's Boomstick (TEST)",
        2189,
        "item_level",
        "answered",
        100,
        notes="Contraction plus of-phrase; the ' of ' split recovers the name.",
    )
    item_fact("Item 2189, what is its item level?", 2189, "item_level", "answered", 100)
    spell_fact(
        "Spell 56, what does it do?",
        56,
        "description",
        "answered",
        "Stuns target for $d.",
        notes="Leading ID with an appositive; ID resolution beats name parsing.",
    )
    item_named(
        "Tigole's Boomstick item level?",
        "Tigole's Boomstick (TEST)",
        2189,
        "item_level",
        "answered",
        100,
        notes="Bare leading name with no what-is/tell-me/of cue: not parsed yet.",
    )
    item_named(
        "Tell me the item level of Sun Shades",
        "Sun Shades",
        208424,
        "item_level",
        "answered",
        100,
        notes="No question mark; of-phrase still recovers the name.",
    )

    # --- multi-entity ---------------------------------------------------------
    compare_row("Compare Sun Shades and Tigole's Boomstick", 208424, 2189, "answered")
    compare_row("Compare item 2189 and item 19379", 2189, 19379, "answered")
    rows.append(
        _row(
            query="Compare item 39 and item 44 and item 121",
            intent="compare.items",
            kind="item",
            entity_id="",
            field="",
            status="ambiguous",
            candidates=[44, 121],
            search_term="Recruit's Pants | Squire's Pants",
            notes="Three-way compare is not supported; the parser splits at the "
            "first 'and' and returns fail-closed ambiguity over the trailing "
            "operands, not a three-way table.",
        )
    )
    compare_row(
        "Compare item 2189 and item 208424",
        2189,
        208424,
        "answered",
        chain=True,
        reset=True,
        event="new",
        session_entity=208424,
        notes="Chain start for compare follow-ups: stores the pair and commits "
        "the right side as the session entity.",
    )
    rows.append(
        _row(
            query="What about the required level?",
            intent="item.fact",
            kind="item",
            entity_id="208424",
            field="required_level",
            status="answered",
            value=0,
            missing=[],
            event="followup",
            session_entity=208424,
            chain=True,
            notes="Follow-up reuses the right side of the compare pair.",
        )
    )
    rows.append(
        _row(
            query="the other one",
            intent="item.fact",
            kind="item",
            entity_id="2189",
            field="name",
            status="answered",
            value="Tigole's Boomstick (TEST)",
            event="followup",
            session_entity=2189,
            chain=True,
            notes="Resolves the other side of the stored compare pair.",
        )
    )

    # --- unknown terms ---------------------------------------------------------
    rows.append(
        _row(
            query="What is the item level of Zzyth's Renderpod?",
            intent="item.fact",
            kind="item",
            entity_id="",
            field="item_level",
            status="not_found",
            search_term="Zzyth's Renderpod",
            notes="Name with zero hits is explicit not-found, not a guessed item.",
        )
    )
    item_fact("What is the item level of item 888888?", 888888, "item_level", "not_found")
    item_fact("What is the item level of item 999999?", 999999, "item_level", "not_found")

    return rows


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--db", required=True, help="private spike SQLite export")
    parser.add_argument("--out", required=True, help="output CSV path")
    args = parser.parse_args()

    conn = _connect(args.db)
    try:
        rows = build(conn)
    finally:
        conn.close()

    fieldnames = [
        "query",
        "intent",
        "entity_kind",
        "entity_id",
        "field",
        "expected_status",
        "expected_value",
        "expected_missing",
        "expected_empty_text",
        "expected_event",
        "expected_candidate_ids",
        "expected_session_entity",
        "setup",
        "reset",
        "chain",
        "expected_reason",
        "search_term",
        "notes",
    ]
    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    with out.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.DictWriter(handle, fieldnames=fieldnames)
        writer.writeheader()
        writer.writerows(rows)

    statuses: dict[str, int] = {}
    for row in rows:
        statuses[row["expected_status"]] = statuses.get(row["expected_status"], 0) + 1
    print(f"wrote {len(rows)} rows to {out}")
    print("statuses:", ", ".join(f"{k}={v}" for k, v in sorted(statuses.items())))
    if not 50 <= len(rows) <= 100:
        print(f"ERROR: expected 50-100 rows, got {len(rows)}", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    raise SystemExit(main())