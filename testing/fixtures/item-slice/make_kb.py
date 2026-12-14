#!/usr/bin/env python3
"""Generate a SQLite KB for item-slice read model tests."""

import os
import sys
import tempfile
import shutil
import sqlite3
from pathlib import Path

# Pin epoch from the brief: 2026-11-18T11:06:40Z == 1795000000
FIXTURE_EPOCH = 1795000000

# Build version from brief
BUILD_VERSION = "1.60.1.71139"

def main():
    if len(sys.argv) != 3 or sys.argv[1] != "--out":
        print("Usage: make_kb.py --out <dir>")
        sys.exit(1)
    
    out_dir = Path(sys.argv[2])
    out_dir.mkdir(parents=True, exist_ok=True)
    
    # Create wow-sync structure
    db_dir = out_dir / "wow-sync" / "databases" / "recipes" / "wow-forever-db"
    db_dir.mkdir(parents=True, exist_ok=True)
    
    db_path = db_dir / "kb.db"
    
    # Connect to DB
    conn = sqlite3.connect(db_path)
    cursor = conn.cursor()
    
    # Create tables with minimal necessary schema
    cursor.execute("""
        CREATE TABLE items (
            id INTEGER PRIMARY KEY,
            name TEXT,
            item_class TEXT,
            quality TEXT,
            sell_price_copper INTEGER,
            starts_quest INTEGER,
            wowhead TEXT,
            effects TEXT
        )
    """)
    
    cursor.execute("""CREATE TABLE npcs (
        id INTEGER PRIMARY KEY,
        name TEXT
    )""")
    
    cursor.execute("""CREATE TABLE quests (
        id INTEGER PRIMARY KEY,
        name TEXT
    )""")
    
    cursor.execute("""CREATE TABLE item_sources (
        item_id INTEGER,
        source_type TEXT,
        source_id INTEGER
    )""")
    
    cursor.execute("""CREATE TABLE meta (
        key TEXT PRIMARY KEY,
        value TEXT
    )""")
    
    # Insert fixture data that covers all the required cases
    # A3: complete row, sell_price_copper = 0, NULL fields, NULL name, 
    #     one id named by durability extract and one not
    
    # Complete row (id=868)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    """, (868, "Example Item", "Weapon", "Epic", 12345, 1, "https://www.wowhead.com/item=868", '{"effect1": "power"}'))
    
    # sell_price_copper = 0 (id=869)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    """, (869, "Cheap Item", "Armor", "Common", 0, 0, "https://www.wowhead.com/item=869", '{}'))
    
    # NULL item_class/quality/sell_price_copper (id=870)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    """, (870, "Null Fields Item", None, None, None, 0, "https://www.wowhead.com/item=870", '{}'))
    
    # NULL name (id=871)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    """, (871, None, "Consumable", "Uncommon", 50, 1, "https://www.wowhead.com/item=871", '{}'))
    
    # Durability extract named item (id=872, we'll mark this one)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    """, (872, "Durability Item", "Gem", "Rare", 200, 0, "https://www.wowhead.com/item=872", '{}'))
    
    # Regular item (id=873, not named by durability extract)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    """, (873, "Regular Item", "Trinket", "Legendary", 5000, 1, "https://www.wowhead.com/item=873", '{}'))
    
    # Insert NPCs and Quests to satisfy A2
    cursor.execute("INSERT INTO npcs (id, name) VALUES (1, 'NPC 1')")
    cursor.execute("INSERT INTO quests (id, name) VALUES (1, 'Quest 1')")
    
    # Insert item_sources (A2 also requires item_sources)
    cursor.execute("INSERT INTO item_sources (item_id, source_type, source_id) VALUES (868, 'quest', 1)")
    cursor.execute("INSERT INTO item_sources (item_id, source_type, source_id) VALUES (870, 'npc', 1)")
    
    # Meta table with build version
    cursor.execute("INSERT INTO meta (key, value) VALUES ('build', ?)", (BUILD_VERSION,))
    
    # Commit and close
    conn.commit()
    conn.close()
    
    # Generate db_paths.py
    with open(out_dir / "db_paths.py", "w") as f:
        f.write(f'DATABASE_PATH = "{db_path.resolve()}"\n')
    
    # Set mtime to pinned epoch for determinism (A1)
    os.utime(db_path, (FIXTURE_EPOCH, FIXTURE_EPOCH))
    os.utime(out_dir / "db_paths.py", (FIXTURE_EPOCH, FIXTURE_EPOCH))
    
    print(f"Created database at {db_path}")
    print(f"Created db_paths.py at {out_dir / 'db_paths.py'}")

if __name__ == "__main__":
    main()