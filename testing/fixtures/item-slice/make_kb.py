#!/usr/bin/env python3
"""Generate a SQLite KB for item-slice and spell/recipe-slice read model tests.

The KB-side tables mirror the producer's own SELECT lists exactly
(`wow_read_build.py`): the recipes loader selects 19 columns from `recipes`
and 5 from `recipe_reagents`; the spells loader selects 4 from `db2_spells`
and filters NULL/empty names. Ids are TEXT there, as in the real KB. The
KB's meta `build` is 1.60.1.71139 while the recipe rows' own lineage build is
1.60.1.70000 — the two must differ, so a consumer that substitutes the row
lineage for the model's build dies by value, not by review.
"""

import os
import sys
import json
import hashlib
import tempfile
import shutil
import sqlite3
from pathlib import Path

# Pin epoch from the brief: 2026-11-18T11:06:40Z == 1795000000
FIXTURE_EPOCH = 1795000000

# Build version from brief
BUILD_VERSION = "1.60.1.71139"

# The recipe rows' own lineage build — deliberately != BUILD_VERSION.
LINEAGE_BUILD = "1.60.1.70000"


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
    
    # Spell/recipe slice: the KB-side tables, mirroring the producer's own
    # SELECT lists (wow_read_build.py:1762, :1813, :1837). Ids are TEXT, as
    # in the real KB — a non-numeric id must be dropped by the builder.
    cursor.execute("""
        CREATE TABLE db2_spells (
            spell_id TEXT PRIMARY KEY,
            name TEXT,
            subtext TEXT,
            category_name TEXT
        )
    """)
    
    cursor.execute("""
        CREATE TABLE recipes (
            spell_id TEXT PRIMARY KEY,
            name TEXT,
            profession TEXT,
            skill_tier INTEGER,
            required_skill INTEGER,
            skill_source TEXT,
            tool TEXT,
            cooldown TEXT,
            cooldown_ms INTEGER,
            cooldown_source TEXT,
            output_item_id INTEGER,
            output_item_name TEXT,
            output_count INTEGER,
            trivial_low INTEGER,
            trivial_high INTEGER,
            reagent_count INTEGER,
            source TEXT,
            build TEXT,
            generated_at TEXT
        )
    """)
    
    cursor.execute("""
        CREATE TABLE recipe_reagents (
            spell_id TEXT,
            slot TEXT,
            item_id INTEGER,
            item_name TEXT,
            count INTEGER
        )
    """)
    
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
    
    # Insert NPCs and Quests to satisfy A2. The quest id is deliberately
    # distinct from the npc id (both were 1, so a cross-kind source-table
    # swap kept every per-kind id check green — D1's blind spot).
    cursor.execute("INSERT INTO npcs (id, name, zone, faction, min_level, max_level) VALUES (1, 'NPC 1', 'Durotar', 'Horde', 10, 20)")
    cursor.execute("INSERT INTO quests (id, name, quest_level, required_level, faction, zone, start_npc, end_npc, wowhead, start_where, end_where) VALUES (2, 'Quest 1', 10, 5, 'Horde', 'Durotar', 1, 1, 'https://www.wowhead.com/quest=2', 'Durotar', 'Durotar')")

    # Filler items, ids 100-169: linkable named rows that push the index
    # past the inline top (64) — the fixture index grows to 80 rows
    # (76 items + 4 spells). Both bounded-slice contracts stay observable
    # at fixture scale: the inline-everything bound (D4) and the
    # zero-state qualification (the degraded pane must not answer
    # absence). When these rows were quests (unlinkable under #524's
    # stranded-click rule), the fixture index fell to 10 rows, top ==
    # full made honest and inline-everything bytes identical, and the
    # bounds held only degenerately (t_46eb29ab). All
    # 70 names are the same length in one kind, which also gives the
    # ranking gate's probes a same-length, same-kind band that only the
    # id tier can order.
    cursor.executemany(
        "INSERT INTO items (id, name, wowhead) VALUES (?, ?, ?)",
        [(i, f"Filler Item {i}", f"https://www.wowhead.com/item={i}")
         for i in range(100, 170)],
    )

    # Insert item_sources (A2 also requires item_sources). Kinds are the
    # builder's own served vocabulary: 'quest' is a reward, never a usable
    # source; 'drop' is usable, so item 870 is SERVED and falls outside the
    # quest-only-drop overlay's scope (the served-exclusion case). 868's
    # quest source is quest 2 — the id stays distinct from the npc id (D1).
    cursor.execute("INSERT INTO item_sources (item_id, kind, source_id) VALUES (868, 'quest', 2)")
    cursor.execute("INSERT INTO item_sources (item_id, kind, source_id) VALUES (870, 'drop', 1)")
    
    # Meta table with build version
    cursor.execute("INSERT INTO meta (key, value) VALUES ('build', ?)", (BUILD_VERSION,))
    
    # --- Spell/recipe slice rows (fry's M4 discovery brief, §2) -------------
    # db2_spells: named spells only get into r_spells (the builder filters
    # NULL/empty names), so 506's empty name must vanish and 503's absent
    # row must leave the recipe join empty — the two absences are
    # indistinguishable downstream, which is the point.
    SPELLS = [
        # spell_id, name, subtext, category_name
        ("500", "Example Recipe", "Teaches: Example Item", "Profession"),
        ("502", "Ghost Recipe", "Teaches: an item the KB never held", "Profession"),
        ("504", "Lone Spell", "A spell with no recipe at all", "Profession"),
        # 505: every HTML-hostile character a name can carry (B11 analog).
        ("505", "Salt & Pepper 'Cursed' \"Beta\" <v2>", "Hostile <sub> & text", "Profession"),
        # 506: a spell row whose name is empty — filtered out of r_spells.
        ("506", "", "Named never", "Profession"),
    ]
    cursor.executemany(
        "INSERT INTO db2_spells (spell_id, name, subtext, category_name)"
        " VALUES (?, ?, ?, ?)", SPELLS)

    RECIPES = [
        # 500 — complete recipe. skill tier 100 vs required skill 85 makes a
        # label swap visible; the KB reagent_count claim happens to agree
        # with its 3 reagent rows here; the traps live on 501–503.
        ("500", "Example Item", "Cooking", 100, 85, "kb:db2_skill_lines",
         "Cooking Fire", "30 s", 30000, "kb:recipes.cooldown",
         868, "Example Item", 1, 50, 110, 3,
         "kb:recipes", LINEAGE_BUILD, "2026-11-01T00:00:00Z"),
        # 501 — every cost field NULL; lineage source/generated_at NULL;
        # spell absent from db2_spells; one reagent with a NULL count.
        ("501", None, None, None, None, None,
         None, None, None, None,
         None, None, None, None, None, None,
         None, LINEAGE_BUILD, None),
        # 502 — output 4242 is in no r_items row; reagent_count claims 1 but
        # there are zero reagent rows (the claim is a KB claim, never the
        # list length).
        ("502", "Ghost Output", "Alchemy", 50, 25, "kb:db2_skill_lines",
         None, None, None, None,
         4242, "Ghost Output", 2, 10, 60, 1,
         "kb:recipes", LINEAGE_BUILD, "2026-11-01T00:00:00Z"),
        # 503 — spell absent from db2_spells; reagent 871 exists as an item
        # row but carries no name (NoName route).
        ("503", "Cheap Item", "Enchanting", 75, 60, "kb:db2_skill_lines",
         "Runed Rod", None, None, None,
         869, "Cheap Item", 1, 25, 90, 1,
         "kb:recipes", LINEAGE_BUILD, "2026-11-01T00:00:00Z"),
        # not-a-number — a non-integer spell id: the builder drops it
        # silently (measured), so r_recipes holds no such row and no page
        # may exist for it.
        ("not-a-number", "Dropped", "Cooking", 1, 1, "kb:db2_skill_lines",
         None, None, None, None,
         868, "Dropped", 1, 1, 1, 0,
         "kb:recipes", LINEAGE_BUILD, "2026-11-01T00:00:00Z"),
    ]
    cursor.executemany(
        "INSERT INTO recipes (spell_id, name, profession, skill_tier,"
        " required_skill, skill_source, tool, cooldown, cooldown_ms,"
        " cooldown_source, output_item_id, output_item_name, output_count,"
        " trivial_low, trivial_high, reagent_count, source, build,"
        " generated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
        RECIPES)

    REAGENTS = [
        # 500: slots 1–3; 9999 is a KB-only item no r_items row holds (NoRow);
        # slot 3 records a count of 0 — a recorded zero, never an absence.
        ("500", "1", 868, "Example Item", 2),
        ("500", "2", 9999, "KB Only Reagent", 1),
        ("500", "3", 870, "Null Fields Item", 0),
        # 501: the reagent count is NULL — preserved as NULL (an absence),
        # never coerced to 0.
        ("501", "1", 868, "Example Item", None),
        # 503: item row 871 exists but is nameless (NoName) — and the
        # reagent row's own item_name is NULL too.
        ("503", "1", 871, None, 3),
        # 600: an orphan reagent row — no recipe teaches spell 600, but the
        # cost row is real and lands in r_recipe_reagents anyway.
        ("600", "1", 868, "Example Item", 1),
    ]
    cursor.executemany(
        "INSERT INTO recipe_reagents (spell_id, slot, item_id, item_name,"
        " count) VALUES (?, ?, ?, ?, ?)", REAGENTS)
    
    # Commit and close
    conn.commit()
    conn.close()
    
    # Generate db_paths.py according to fry's measurements
    # Key requirement: must define KB_DB and READ_DB as pathlib.Path, not DATABASE_PATH
    # READ_DB honours WOW_READ_DB: the byte-equality read-model harness
    # redirects the build's output to a scratch path through that env var,
    # and a db_paths that ignores it makes the proof hash a path nobody wrote.
    with open(db_dir / "db_paths.py", "w") as f:
        f.write("import os\n")
        f.write("from pathlib import Path\n")
        f.write('_HERE = Path(__file__).resolve().parent\n')
        f.write('KB_DB = _HERE / "kb.db"\n')
        f.write('READ_DB = Path(os.environ["WOW_READ_DB"]) '
                'if os.environ.get("WOW_READ_DB") '
                'else _HERE / "wow_read.db"\n')
    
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

    # Create the Wowhead Forever citation-coverage input and its source.json
    # (t_450225fc). Item 869 is the verified absence (the citation drops and
    # the named-absence sentence renders); 868 is the verified presence; the
    # rest are unobserved (the KB's URL stands). The sha256 is computed from
    # the bytes just written, like every pinned input.
    coverage_dir = out_dir / "wow-sync" / "databases" / "wowhead-forever-coverage"
    coverage_dir.mkdir(parents=True, exist_ok=True)
    coverage_jsonl = coverage_dir / "coverage.jsonl"
    coverage_rows = [
        {"item_id": 868, "forever_page": True,
         "checked_url": "https://www.wowhead.com/forever/item=868",
         "verified_at": "2026-12-14", "method": "browser render check"},
        {"item_id": 869, "forever_page": False,
         "checked_url": "https://www.wowhead.com/forever/item=869",
         "verified_at": "2026-12-14", "method": "browser render check",
         "evidence": "Wowhead renders \"Item #869 doesn't exist. It may have been removed from the game.\""},
    ]
    with open(coverage_jsonl, "w") as f:
        for row in coverage_rows:
            f.write(json.dumps(row, sort_keys=True) + "\n")
    coverage_source = coverage_dir / "source.json"
    with open(coverage_source, "w") as f:
        f.write("{\n")
        f.write('  "name": "coverage.jsonl",\n')
        f.write('  "sha256": "%s",\n' % hashlib.sha256(coverage_jsonl.read_bytes()).hexdigest())
        f.write('  "rows": %d,\n' % len(coverage_rows))
        f.write('  "method": "live render check of wowhead.com/forever item pages",\n')
        f.write('  "verified_at": "2026-12-14"\n')
        f.write("}\n")
    os.utime(coverage_jsonl, (FIXTURE_EPOCH, FIXTURE_EPOCH))
    os.utime(coverage_source, (FIXTURE_EPOCH, FIXTURE_EPOCH))

    # ------------------------------------------------------------------
    # The quest-only-drop overlay's three fixture inputs: the pinned
    # polestar clone (item_source.jsonl + datapackage.json + object.jsonl),
    # the quest merge (quests.json + its declaring source.json), and the
    # vendor manifest that pins the clone. The REAL builder runs over these
    # unchanged (read_model_fixture.py just sets NOTTHOTT_HOME), so the
    # overlay table, its scope rule and the merge-sha refusal are all
    # exercised on CI by production code, never by a fixture fake. Every
    # file's mtime is pinned to FIXTURE_EPOCH: `built_at` is the input's
    # own recorded time, and a sampled wall clock would poison it.

    def pinned_write(path, text):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")
        os.utime(path, (FIXTURE_EPOCH, FIXTURE_EPOCH))

    sha256 = lambda p: hashlib.sha256(p.read_bytes()).hexdigest()  # noqa: E731

    polestar = out_dir / "wow-sync" / "databases" / "polestar"
    forever = polestar / "forever-db" / "data"
    overlay_rows = [
        # 868: a quest reward item_source row ('quest' is never a usable
        # source), so 868 stays IN scope: two overlay rows, an npc drop
        # (npc 1 is a fixture KB row, so zone/levels resolve) and an object.
        {"item": 868, "kind": "npc", "id": 1, "chance": 35.0},
        {"item": 868, "kind": "object", "id": 7, "chance": 100.0},
        # 874: a container (item) source, unnamed in the page vocabulary
        # sense — 869 is a KB item row, so the name resolves.
        {"item": 874, "kind": "item", "id": 869, "chance": 12.5},
        # 869 is IN scope but carries NO overlay row: the gap item whose
        # page must say so honestly. 870 is SERVED (item_sources 'drop'
        # above), so it is outside the scope and no row may exist for it.
    ]
    overlay_text = "".join(
        json.dumps(row, sort_keys=True) + "\n" for row in overlay_rows
    )
    pinned_write(forever / "item_source.jsonl", overlay_text)
    # An object-name authority row: the overlay's object sources resolve
    # their names here (the KB has no object rows).
    pinned_write(forever / "object.jsonl", json.dumps({"id": 7, "name": "Fixture Barrel"}) + "\n")
    # The dataset's own manifest: the version the pages must print, and the
    # hash the builder verifies before a single row is imported.
    pinned_write(
        polestar / "forever-db" / "datapackage.json",
        json.dumps(
            {
                "version": "0.0.1-fixture",
                "resources": [
                    {
                        "path": "forever-db/data/item_source.jsonl",
                        "hash": "sha256:" + sha256(forever / "item_source.jsonl"),
                    }
                ],
            },
            sort_keys=True,
        ) + "\n",
    )

    # The quest merge: three merge-only quests, one per scope case.
    quests = {
        "11": {
            "id": 11, "title": "Fixture Drop Quest", "level": 5, "minLevel": 1,
            "objectives": [
                {"type": "item", "id": 868, "count": 1, "text": "Example Item"},
            ],
            "start": {}, "end": {}, "pre": [], "source": ["fixture"],
        },
        "12": {
            "id": 12, "title": "Fixture Gap Quest", "level": 6, "minLevel": 1,
            "objectives": [
                {"type": "item", "id": 869, "count": 1, "text": "Cheap Item"},
            ],
            "start": {}, "end": {}, "pre": [], "source": ["fixture"],
        },
        "13": {
            "id": 13, "title": "Fixture Served Quest", "level": 7, "minLevel": 1,
            "objectives": [
                {"type": "item", "id": 870, "count": 1, "text": "Null Fields Item"},
            ],
            "start": {}, "end": {}, "pre": [], "source": ["fixture"],
        },
        "14": {
            "id": 14, "title": "Fixture Container Quest", "level": 8, "minLevel": 1,
            "objectives": [
                {"type": "item", "id": 874, "count": 1, "text": "Hostile Item"},
            ],
            "start": {}, "end": {}, "pre": [], "source": ["fixture"],
        },
    }
    quests_text = json.dumps(quests, sort_keys=True, indent=1) + "\n"
    quests_path = polestar / "data" / "forever" / "quests.json"
    pinned_write(quests_path, quests_text)
    # The merge's own declaring manifest — the honest path: the sha matches,
    # so the merge-sha refusal stays silent in the fixture build.
    pinned_write(
        quests_path.parent / "source.json",
        json.dumps(
            {
                "sha256": sha256(quests_path),
                "licence": "GPL-3.0",
                "upstream": "https://github.com/fitzforge/polestar",
            },
            sort_keys=True,
        ) + "\n",
    )

    # The vendor manifest that pins the clone: the builder resolves the
    # overlay's root, tag and commit through it (path is relative to the
    # fixture home, which IS NOTTHOTT_HOME here).
    pinned_write(
        out_dir / "vendor" / "MANIFEST.json",
        json.dumps(
            {
                "clones": [
                    {
                        "name": "polestar",
                        "path": "wow-sync/databases/polestar",
                        "tag": "v0.0.1-fixture",
                        "commit": "f" * 40,
                    }
                ],
            },
            sort_keys=True,
        ) + "\n",
    )
    # ------------------------------------------------------------------

    print(f"Created database at {db_path}")
    print(f"Created db_paths.py at {db_dir / 'db_paths.py'}")
    print(f"Created duration extract at {durability_csv}")

if __name__ == "__main__":
    main()