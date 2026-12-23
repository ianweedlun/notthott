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
    try:
        for label, sql in QUERIES:
            try:
                row = conn.execute(sql).fetchone()
            except sqlite3.Error as exc:
                print(f"{label}: unavailable ({exc})")
                continue
            values = " / ".join(str(v) for v in row)
            print(f"{label}: {values}")
    finally:
        conn.close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
