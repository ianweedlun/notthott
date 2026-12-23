#!/usr/bin/env python3
"""Measure-first model coverage counts (MODEL-VIEWER-BRIEF §7/§11/§12).

Runs the documented read-only joins against the pinned export and prints
the measured baseline. Re-run on any new export/build before quoting a
coverage number; the /models/coverage page runs the same queries live.

Usage: python3 scripts/measure_model_coverage.py <export.sqlite>
"""
from __future__ import annotations

import sqlite3
import sys
from pathlib import Path

QUERIES: list[tuple[str, str]] = [
    ("Item rows", "SELECT count(*) FROM Item"),
    ("Creature rows", "SELECT count(*) FROM Creature"),
    ("Items reaching a display info (appearance chain)",
     "SELECT count(distinct ima.ItemID) FROM ItemModifiedAppearance ima "
     "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
     "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID"),
    ("Items resolving a model (appearance chain) / distinct FDIDs",
     "SELECT count(distinct ima.ItemID), count(distinct m.FileDataID) "
     "FROM ItemModifiedAppearance ima JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
     "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID "
     "JOIN ModelFileData m ON m.ModelResourcesID IN (d.ModelResourcesID_0, d.ModelResourcesID_1) "
     "WHERE m.ModelResourcesID <> 0"),
    ("Distinct creature model FDIDs (nonzero)",
     "SELECT count(distinct FileDataID) FROM CreatureModelData WHERE FileDataID <> 0"),
    ("Items with a display-info row (direct or appearance chain, Item rows)",
     "SELECT count(*) FROM Item WHERE ID IN ("
     "SELECT ima.ItemID FROM ItemModifiedAppearance ima "
     "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
     "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID "
     "UNION SELECT i.ID FROM Item i JOIN ItemDisplayInfo d ON d.ID = i.ID)"),
    ("Items resolving a model FDID (union of paths) / distinct FDIDs",
     "SELECT count(distinct id), count(distinct fdid) FROM ("
     "SELECT ima.ItemID id, m.FileDataID fdid FROM ItemModifiedAppearance ima "
     "JOIN ItemAppearance ia ON ia.ID = ima.ItemAppearanceID "
     "JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID "
     "JOIN ModelFileData m ON m.ModelResourcesID IN (d.ModelResourcesID_0, d.ModelResourcesID_1) "
     "WHERE m.ModelResourcesID <> 0 "
     "UNION SELECT i.ID, m.FileDataID FROM Item i "
     "JOIN ItemDisplayInfo d ON d.ID = i.ID "
     "JOIN ModelFileData m ON m.ModelResourcesID = d.ModelResourcesID_0 "
     "WHERE m.ModelResourcesID <> 0)"),
    ("Creatures with a display-info row",
     "SELECT count(*) FROM Creature c JOIN CreatureDisplayInfo d ON d.ID = c.DisplayID_0"),
    ("Creature rows resolving a model",
     "SELECT count(*) FROM Creature c JOIN CreatureDisplayInfo d ON d.ID = c.DisplayID_0 "
     "JOIN CreatureModelData cmd ON cmd.ID = d.ModelID WHERE cmd.FileDataID <> 0"),
    ("Item 733 display-info rows / NPC 1 Creature rows (negative controls)",
     "SELECT (SELECT count(*) FROM ItemModifiedAppearance ima JOIN ItemAppearance ia "
     "ON ia.ID = ima.ItemAppearanceID JOIN ItemDisplayInfo d ON d.ID = ia.ItemDisplayInfoID "
     "WHERE ima.ItemID = 733), (SELECT count(*) FROM Creature WHERE ID = 1)"),
]


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    db = Path(argv[1])
    conn = sqlite3.connect(f"file:{db}?mode=ro", uri=True)
    measured: dict[str, tuple] = {}
    try:
        for label, sql in QUERIES:
            try:
                row = conn.execute(sql).fetchone()
            except sqlite3.Error as exc:
                print(f"{label}: unavailable ({exc})")
                continue
            measured[label] = row
            values = " / ".join(str(v) for v in row)
            print(f"{label}: {values}")
        # Complements, derived live (never typed): must match the page.
        def _one(label: str):
            row = measured.get(label)
            return row[0] if row and isinstance(row[0], int) else None

        derived = [
            ("Items with no display-info row", _one("Item rows"),
             _one("Items with a display-info row (direct or appearance chain, Item rows)")),
            ("Items not resolving a model in this export", _one("Item rows"),
             (measured.get("Items resolving a model FDID (union of paths) / distinct FDIDs") or (None,))[0]),
            ("Creatures with no display-info row", _one("Creature rows"),
             _one("Creatures with a display-info row")),
            ("Creatures not resolving a model in this export", _one("Creature rows"),
             _one("Creature rows resolving a model")),
        ]
        for label, total, part in derived:
            if isinstance(total, int) and isinstance(part, int):
                print(f"{label}: {total - part}")
            else:
                print(f"{label}: unavailable")
    finally:
        conn.close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
