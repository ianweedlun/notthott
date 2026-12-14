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
    
    # Create tables with corrected schema from fry's measurements
    cursor.execute("""
        CREATE TABLE items (
            id INTEGER PRIMARY KEY,
            name TEXT,
            item_class TEXT,
            quality TEXT,
            sell_price_copper INTEGER,
            starts_quest INTEGER,
            wowhead TEXT,
            effects TEXT,
            zone TEXT,
            faction TEXT,
            min_level INTEGER,
            max_level INTEGER
        )
    """)
    
    cursor.execute("""CREATE TABLE npcs (
        id INTEGER PRIMARY KEY,
        name TEXT,
        zone TEXT,
        faction TEXT,
        min_level INTEGER,
        max_level INTEGER
    )""")
    
    cursor.execute("""CREATE TABLE quests (
        id INTEGER PRIMARY KEY,
        name TEXT,
        quest_level INTEGER,
        required_level INTEGER,
        faction TEXT,
        zone TEXT,
        start_npc INTEGER,
        end_npc INTEGER,
        wowhead TEXT,
        start_where TEXT,
        end_where TEXT
    )""")
    
    cursor.execute("""CREATE TABLE item_sources (
        item_id INTEGER,
        kind TEXT,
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
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (868, "Example Item", "Weapon", "Epic", 12345, 1, "https://www.wowhead.com/item=868", '{"effect1": "power"}', 'Durotar', 'Horde', 10, 20))
    
    # sell_price_copper = 0 (id=869)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (869, "Cheap Item", "Armor", "Common", 0, 0, "https://www.wowhead.com/item=869", '{}', 'Elwynn Forest', 'Alliance', 5, 15))
    
    # NULL item_class/quality/sell_price_copper (id=870)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (870, "Null Fields Item", None, None, None, 0, "https://www.wowhead.com/item=870", '{}', None, None, None, None))
    
    # NULL name (id=871)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (871, None, "Consumable", "Uncommon", 50, 1, "https://www.wowhead.com/item=871", '{}', 'Stranglethorn Vale', 'Neutral', 10, 25))
    
    # Durability extract named item (id=872, we'll mark this one)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (872, "Durability Item", "Gem", "Rare", 200, 0, "https://www.wowhead.com/item=872", '{}', 'Azshara', 'Horde', 20, 30))
    
    # Regular item (id=873, not named by durability extract)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (873, "Regular Item", "Trinket", "Legendary", 5000, 1, "https://www.wowhead.com/item=873", '{}', 'Stormwind City', 'Alliance', 30, 40))
    
    # Hostile-characters row (id=874): every HTML-hostile character a name
    # can carry must round-trip as text (B11).
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (874, "Salt & Pepper 'Cursed' \"Beta\" <v2>", "Trade Goods", "Uncommon", 755, 0, "https://www.wowhead.com/item=874", '{}', 'Orgrimmar', 'Horde', 1, 60))
    
    # Insert NPCs and Quests to satisfy A2
    cursor.execute("INSERT INTO npcs (id, name, zone, faction, min_level, max_level) VALUES (1, 'NPC 1', 'Durotar', 'Horde', 10, 20)")
    cursor.execute("INSERT INTO quests (id, name, quest_level, required_level, faction, zone, start_npc, end_npc, wowhead, start_where, end_where) VALUES (1, 'Quest 1', 10, 5, 'Horde', 'Durotar', 1, 1, 'https://www.wowhead.com/quest=1', 'Durotar', 'Durotar')")
    
    # Insert item_sources (A2 also requires item_sources)
    cursor.execute("INSERT INTO item_sources (item_id, kind, source_id) VALUES (868, 'quest', 1)")
    cursor.execute("INSERT INTO item_sources (item_id, kind, source_id) VALUES (870, 'npc', 1)")
    
    # Meta table with build version
    cursor.execute("INSERT INTO meta (key, value) VALUES ('build', ?)", (BUILD_VERSION,))
    
    # Commit and close
    conn.commit()
    conn.close()
    
    # Generate db_paths.py according to fry's measurements
    # Key requirement: must define KB_DB and READ_DB as pathlib.Path, not DATABASE_PATH
    with open(db_dir / "db_paths.py", "w") as f:
        f.write("from pathlib import Path\n")
        f.write(f'KB_DB = Path("{(db_dir / "kb.db").resolve()}")\n')
        f.write(f'READ_DB = Path("{(db_dir / "wow_read.db").resolve()}")\n')
    
    # Set mtime to pinned epoch for determinism (A1)
    os.utime(db_path, (FIXTURE_EPOCH, FIXTURE_EPOCH))
    os.utime(db_dir / "db_paths.py", (FIXTURE_EPOCH, FIXTURE_EPOCH))
    
    # Create durability extract CSV and source.json - A3/A10 require this
    durability_dir = out_dir / "wow-sync" / "databases" / "polestar" / "data" / "sources" / "cmangos-item-durability-1.12.1"
    durability_dir.mkdir(parents=True, exist_ok=True)
    
    # Write durability CSV content that makes A3 and A10 testable
    durability_csv = durability_dir / "item_template_durability.csv"
    with open(durability_csv, "w") as f:
        f.write("entry,MaxDurability\n")
        f.write("872,75\n")  # Item 872 has durability (from our test data)
    
    # Write source.json for the durability extract — sha256 computed from the
    # exact bytes written above (hardcoding a hash is how a fixture lies).
    import hashlib
    extract_sha = hashlib.sha256(durability_csv.read_bytes()).hexdigest()
    source_json = durability_dir / "source.json"
    with open(source_json, "w") as f:
        f.write("{\n")
        f.write(f'  "sha256": "{extract_sha}",\n')
        f.write('  "licence": "scratch-test",\n')
        f.write('  "upstream": "https://github.com/cmangos/issues/wiki/item_template_durability"\n')
        f.write('}\n')
        
    # Set mtimes for the durability files too
    os.utime(durability_csv, (FIXTURE_EPOCH, FIXTURE_EPOCH))
    os.utime(source_json, (FIXTURE_EPOCH, FIXTURE_EPOCH))
    
    print(f"Created database at {db_path}")
    print(f"Created db_paths.py at {db_dir / 'db_paths.py'}")
    print(f"Created duration extract at {durability_csv}")

if __name__ == "__main__":
    main()