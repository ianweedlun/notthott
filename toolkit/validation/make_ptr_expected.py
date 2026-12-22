#!/usr/bin/env python3
"""Derive a harness expected-CSV from the PTR 1.60.2 build-only export itself.

This is the *self-consistency* variant of `make_ask_eval.py`: values come from
the PTR export through raw SQL (Item/ItemSparse/Spell/SpellName), never through
`notthott.schema`, so the read model cannot supply its own expected values.
It answers "does the read model return what the client data says on the PTR
build?" — it does not corroborate the PTR data against an external source.

Every row is therefore labelled
`source = "PTR export self-consistency (derived, internal)"` and the url is the
export file. That label is deliberately not an external citation and must not
be counted as one when reading the harness provenance summary.

Only fields whose raw value is non-NULL are emitted: a NULL field is a data gap
for that entity, and the harness would (rightly) report it as
`match_without_provenance` rather than a pass. Free-text fields (`description`,
`subtext`, `aura_description`) are additionally skipped when the value is empty:
an empty-versus-empty comparison proves nothing about text mapping and would
pad the check count without testing anything. Spells are sampled from the pool
that has at least one non-empty text block, so the text checks carry signal.

Usage:
    python3 toolkit/validation/make_ptr_expected.py \
        --db /home/ian/wowf-ptr-1.60.2/out/wowf-1.60.2.71567-cdn.sqlite \
        --out toolkit/validation/expected.ptr-1.60.2.csv \
        --items 60 --spells 40 --retrieved-at 2026-12-22
"""

from __future__ import annotations

import argparse
import csv
import sqlite3
import sys
from datetime import date
from pathlib import Path
from typing import Any

QUALITY_NAMES = {
    0: "Poor",
    1: "Common",
    2: "Uncommon",
    3: "Rare",
    4: "Epic",
    5: "Legendary",
    6: "Artifact",
}

SOURCE_LABEL = "PTR export self-consistency (derived, internal)"

ITEM_FIELDS = (
    "name",
    "description",
    "item_level",
    "required_level",
    "quality",
    "inventory_type",
    "class_id",
    "subclass_id",
    "material",
    "icon_id",
)
SPELL_FIELDS = ("name", "subtext", "description", "aura_description")
TEXT_FIELDS = {"description", "subtext", "aura_description"}


def connect_ro(path: str) -> sqlite3.Connection:
    conn = sqlite3.connect(f"file:{Path(path).resolve()}?mode=ro", uri=True)
    conn.row_factory = sqlite3.Row
    return conn


def spread(items: list[int], count: int) -> list[int]:
    """Deterministically pick `count` entries evenly across an ordered list."""
    if count >= len(items):
        return list(items)
    if count == 1:
        return [items[0]]
    step = (len(items) - 1) / (count - 1)
    return [items[round(i * step)] for i in range(count)]


def item_ids(conn: sqlite3.Connection) -> list[int]:
    return [
        int(r["ID"])
        for r in conn.execute(
            """
            SELECT i.ID
            FROM Item i
            JOIN ItemSparse s ON s.ID = i.ID
            WHERE s.Display_lang IS NOT NULL AND TRIM(s.Display_lang) <> ''
            ORDER BY i.ID
            """
        )
    ]


def spell_ids(conn: sqlite3.Connection) -> list[int]:
    """Spells with a name and at least one non-empty text block.

    Restricting the pool keeps the description/subtext/aura checks meaningful
    instead of mostly empty-string comparisons.
    """
    return [
        int(r["ID"])
        for r in conn.execute(
            """
            SELECT s.ID
            FROM Spell s
            JOIN SpellName n ON n.ID = s.ID
            WHERE n.Name_lang IS NOT NULL AND TRIM(n.Name_lang) <> ''
              AND (
                    TRIM(COALESCE(s.Description_lang, '')) <> ''
                 OR TRIM(COALESCE(s.NameSubtext_lang, '')) <> ''
                 OR TRIM(COALESCE(s.AuraDescription_lang, '')) <> ''
              )
            ORDER BY s.ID
            """
        )
    ]


def item_values(conn: sqlite3.Connection, item_id: int) -> dict[str, Any] | None:
    row = conn.execute(
        """
        SELECT i.ID, i.ClassID, i.SubclassID, i.Material, i.IconFileDataID,
               i.InventoryType,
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
    # Same resolution order as schema.item: sparse InventoryType wins.
    inventory_type = (
        row["sparse_inventory_type"]
        if row["sparse_inventory_type"] is not None
        else row["InventoryType"]
    )
    quality_id = row["OverallQualityID"]
    return {
        "name": row["Display_lang"],
        "description": row["Description_lang"],
        "item_level": row["ItemLevel"],
        "required_level": row["RequiredLevel"],
        "quality": QUALITY_NAMES.get(quality_id) if quality_id is not None else None,
        "inventory_type": inventory_type,
        "class_id": row["ClassID"],
        "subclass_id": row["SubclassID"],
        "material": row["Material"],
        "icon_id": row["IconFileDataID"],
    }


def spell_values(conn: sqlite3.Connection, spell_id: int) -> dict[str, Any] | None:
    row = conn.execute(
        """
        SELECT s.ID, n.Name_lang, s.NameSubtext_lang, s.Description_lang,
               s.AuraDescription_lang
        FROM Spell s
        JOIN SpellName n ON n.ID = s.ID
        WHERE s.ID = ?
        """,
        (spell_id,),
    ).fetchone()
    if row is None:
        return None
    return {
        "name": row["Name_lang"],
        "subtext": row["NameSubtext_lang"],
        "description": row["Description_lang"],
        "aura_description": row["AuraDescription_lang"],
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Derive expected CSV values from the PTR export")
    parser.add_argument("--db", required=True, help="PTR build-only export (read-only)")
    parser.add_argument("--out", required=True, help="expected CSV path")
    parser.add_argument("--items", type=int, default=60)
    parser.add_argument("--spells", type=int, default=40)
    parser.add_argument(
        "--retrieved-at",
        default=date.today().isoformat(),
        help="date recorded in retrieved_at (default: today)",
    )
    args = parser.parse_args(argv)

    path = Path(args.db)
    if not path.is_file():
        print(f"make-ptr-expected: no such export: {path}", file=sys.stderr)
        return 2

    url = path.resolve().as_uri()
    conn = connect_ro(str(path))
    rows: list[dict[str, Any]] = []
    try:
        meta = {
            r["key"]: r["value"]
            for r in conn.execute("SELECT key, value FROM _meta")
        }
        for item_id in spread(item_ids(conn), args.items):
            values = item_values(conn, item_id)
            if values is None:
                continue
            for field in ITEM_FIELDS:
                value = values.get(field)
                if value is None:
                    continue
                if field in TEXT_FIELDS and not str(value).strip():
                    continue
                rows.append(
                    {
                        "kind": "item",
                        "id": item_id,
                        "field": field,
                        "expected": value,
                        "source": SOURCE_LABEL,
                        "url": url,
                        "retrieved_at": args.retrieved_at,
                    }
                )
        for spell_id in spread(spell_ids(conn), args.spells):
            values = spell_values(conn, spell_id)
            if values is None:
                continue
            for field in SPELL_FIELDS:
                value = values.get(field)
                if value is None:
                    continue
                if field in TEXT_FIELDS and not str(value).strip():
                    continue
                rows.append(
                    {
                        "kind": "spell",
                        "id": spell_id,
                        "field": field,
                        "expected": value,
                        "source": SOURCE_LABEL,
                        "url": url,
                        "retrieved_at": args.retrieved_at,
                    }
                )
    finally:
        conn.close()

    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    with out.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.DictWriter(
            fh,
            fieldnames=["kind", "id", "field", "expected", "source", "url", "retrieved_at"],
            lineterminator="\n",
        )
        writer.writeheader()
        writer.writerows(rows)

    entities = {(r["kind"], r["id"]) for r in rows}
    items = {e for e in entities if e[0] == "item"}
    spells = {e for e in entities if e[0] == "spell"}
    print(
        f"{out}: {len(entities)} entities ({len(items)} item, {len(spells)} spell), "
        f"{len(rows)} checks; build {meta.get('build_version')} "
        f"({meta.get('build_key')}), source={SOURCE_LABEL!r}"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
