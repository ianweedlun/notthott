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
    
    # Create tables with corrected schema from the discovery seat's measurements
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
        end_where TEXT,
        -- The AreaTable id the quest's zone names (t_1c9aa4bc): the zone
        -- pages' level ranges aggregate over it, never over the name.
        area_id INTEGER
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

    # The zone vocabulary (t_1c9aa4bc): the same two tables the world DB now
    # builds from AreaTable/Map. Durotar and Elwynn Forest are real 71427 area
    # ids; the nameless row exercises the producer's skip rule. Quest rows 700
    # and 705 name Durotar, so the /zone/14/ page's level range is the
    # fixture's own quest levels (12 and 20).
    #
    # Row 1414 (t_26ca7b7a) reuses Durotar's name with no parent, no map and
    # no quests: the one shape the renderer's duplicate-name rule and the
    # page gate's heading/stub rules exist for (the real AreaTable carries
    # 176 such collisions, four of them "Elwynn Forest").
    cursor.execute("""CREATE TABLE db2_areas (
        area_id INTEGER PRIMARY KEY,
        name TEXT,
        parent_area_id INTEGER,
        continent_id INTEGER,
        exploration_level INTEGER
    )""")
    cursor.execute("""CREATE TABLE db2_maps (
        map_id INTEGER PRIMARY KEY,
        name TEXT,
        map_type INTEGER,
        instance_type INTEGER,
        area_table_id INTEGER,
        directory TEXT
    )""")
    cursor.execute("INSERT INTO db2_areas VALUES (14, 'Durotar', 0, 1, 0)")
    cursor.execute("INSERT INTO db2_areas VALUES (12, 'Elwynn Forest', 0, 0, 0)")
    cursor.execute("INSERT INTO db2_areas VALUES (1414, 'Durotar', 0, NULL, 0)")
    cursor.execute("INSERT INTO db2_areas VALUES (9999, NULL, 0, 0, 0)")
    cursor.execute("INSERT INTO db2_maps VALUES (0, 'Eastern Kingdoms', 1, 0, 0, 'Azeroth')")
    cursor.execute("INSERT INTO db2_maps VALUES (1, 'Kalimdor', 1, 0, 0, 'Kalimdor')")
    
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
    """, (868, "Example Item", "Weapon", "Epic", 12345, 1, "https://www.wowhead.com/item=868", 'Use: Restores 25 health.', 'Durotar', 'Horde', 10, 20))
    
    # sell_price_copper = 0 (id=869)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (869, "Cheap Item", "Armor", "Common", 0, 0, "https://www.wowhead.com/item=869", None, 'Elwynn Forest', 'Alliance', 5, 15))
    
    # NULL item_class/sell_price_copper (id=870). Quality is NOT one of this
    # row's holes any more: every item in this fixture carries a quality,
    # because the read model never leaves one NULL (19,377 of 19,377 rows in
    # the model of record carry both quality and quality_id) and the item
    # gate now refuses a row without one. The remaining NULL fields still
    # exercise the absence sentences.
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (870, "Null Fields Item", None, "Common", None, 0, "https://www.wowhead.com/item=870", 'Use: Restores 100 health.', None, None, None, None))
    
    # NULL name (id=871)
    cursor.execute("""
        INSERT INTO items (id, name, item_class, quality, sell_price_copper, starts_quest, wowhead, effects, zone, faction, min_level, max_level) 
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    """, (871, None, "Consumable", "Uncommon", 50, 1, "https://www.wowhead.com/item=871", None, 'Stranglethorn Vale', 'Neutral', 10, 25))
    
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
    """, (874, "Salt & Pepper, 'Cursed' \"Beta\" <v2>", "Trade Goods", "Uncommon", 755, 0, "https://www.wowhead.com/item=874", '{}', 'Orgrimmar', 'Horde', 1, 60))
    
    # Insert NPCs and Quests to satisfy A2. The quest id is deliberately
    # distinct from the npc id (both were 1, so a cross-kind source-table
    # swap kept every per-kind id check green — D1's blind spot).
    cursor.execute("INSERT INTO npcs (id, name, zone, faction, min_level, max_level) VALUES (1, 'NPC 1', 'Durotar', 'Horde', 10, 20)")
    cursor.execute("INSERT INTO quests (id, name, quest_level, required_level, faction, zone, start_npc, end_npc, wowhead, start_where, end_where) VALUES (2, 'Quest 1', 10, 5, 'Horde', 'Durotar', 1, 1, 'https://www.wowhead.com/quest=2', 'Durotar', 'Durotar')")
    # The quest-page slice's fixture rows (CAPABILITIES row 3). 700 is the
    # complete case (client record from the snapshot, a stale disagreement);
    # 701 is the all-NULL KB row (absence sentences); 703 records a zero XP;
    # 704 is the hostile-title row with no merge detail (page-level absence);
    # 705 exercises the objective/reward route states. 702 is merge-only.
    cursor.execute(
        "INSERT INTO quests (id, name, quest_level, required_level, faction, zone, "
        "start_npc, end_npc, wowhead, start_where, end_where) VALUES "
        "(700, 'The Example Bounty', 12, 10, 'Horde', 'Durotar', 1, 1, "
        "'https://www.wowhead.com/quest=700', 'Durotar', 'Orgrimmar')")
    cursor.execute(
        "INSERT INTO quests (id, name, quest_level, required_level, faction, zone, "
        "start_npc, end_npc, wowhead, start_where, end_where) VALUES "
        "(701, 'Sparse Quest', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL)")
    cursor.execute(
        "INSERT INTO quests (id, name, quest_level, required_level, faction, zone, "
        "start_npc, end_npc, wowhead, start_where, end_where) VALUES "
        "(703, 'Empty Ledger Quest', 1, 1, 'Alliance', NULL, NULL, NULL, NULL, NULL, NULL)")
    cursor.execute(
        "INSERT INTO quests (id, name, quest_level, required_level, faction, zone, "
        "start_npc, end_npc, wowhead, start_where, end_where) VALUES "
        "(704, 'Salt & Pepper ''Cursed'' \"Beta\" <v2>', 2, 1, NULL, NULL, NULL, NULL, NULL, NULL, NULL)")
    cursor.execute(
        "INSERT INTO quests (id, name, quest_level, required_level, faction, zone, "
        "start_npc, end_npc, wowhead, start_where, end_where) VALUES "
        "(705, 'Link Trading Quest', 20, 15, 'Horde', 'Durotar', 1, 1, NULL, NULL, NULL)")
    # The two Durotar quests carry their area id; the rest stay NULL (the
    # producer must render that as the named absence).
    cursor.execute("UPDATE quests SET area_id = 14 WHERE id IN (700, 705)")
    # Quest rewards come from the KB's item_sources (kind='quest'). 870/869
    # name their items and one carries an effect; 871 is nameless (NoName).
    cursor.execute("INSERT INTO item_sources (item_id, kind, source_id) VALUES (870, 'quest', 700)")
    cursor.execute("INSERT INTO item_sources (item_id, kind, source_id) VALUES (869, 'quest', 700)")
    cursor.execute("INSERT INTO item_sources (item_id, kind, source_id) VALUES (869, 'quest', 705)")
    cursor.execute("INSERT INTO item_sources (item_id, kind, source_id) VALUES (871, 'quest', 705)")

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
        "INSERT INTO items (id, name, wowhead, quality) VALUES (?, ?, ?, ?)",
        [(i, f"Filler Item {i}", f"https://www.wowhead.com/item={i}",
          # Every row carries a quality (the model of record leaves none
          # NULL). 100/101/102 are the Artifact, Heirloom and Poor rows: the
          # tiers the old six-value lookups had no slot for or printed as
          # ink, so the fixture proves all eight colour — and the gate
          # refuses a card without its tier class.
          "Artifact" if i == 100 else "Heirloom" if i == 101 else
          "Poor" if i == 102 else "Common")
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
    
    # --- Spell/recipe slice rows (the discovery seat's M4 discovery brief, §2) -------------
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
        ("505", "Salt & Pepper, 'Cursed' \"Beta\" <v2>", "Hostile <sub> & text", "Profession"),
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
    
    # Generate db_paths.py according to the discovery seat's measurements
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

    # The replacement registry the build reads (docs/durability-source-registry.json),
    # staged into the fixture tree so the fixture build records the same
    # standing as the real tree: this source is the stale 1.12.1 extract, and
    # its row carries the replacement-pending note into the fixture goldens.
    registry_src = (Path(__file__).resolve().parents[3]
                    / 'docs' / 'durability-source-registry.json')
    registry_dst = out_dir / 'docs' / 'durability-source-registry.json'
    registry_dst.parent.mkdir(parents=True, exist_ok=True)
    registry_dst.write_text(registry_src.read_text(encoding='utf-8'), encoding='utf-8')

    # The Wowhead Forever citation-coverage input died with the citations
    # (owner ruling §2, docs/decisions/2026-12-14-owner-directives-late.md;
    # card t_0f5749e6). The fixture writes none; the item pages cite
    # nothing and the gates refuse any wowhead.com href that appears.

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
    # The NPC surfaces' two fixture inputs (CAPABILITIES row 4): the roster
    # (npc 1, the KB's own fixture row, answered by the dataset) and one
    # spawn point for it. The dataset's own manifest must declare both, the
    # same way it declares item_source.jsonl.
    npc_rows = [
        {
            "id": 1, "name": "NPC 1", "subname": "Fixture Vendor",
            "level_min": 10, "level_max": 20, "rank": 0,
            "faction_template": 7,
        },
    ]
    npc_text = "".join(json.dumps(row, sort_keys=True) + "\n" for row in npc_rows)
    pinned_write(forever / "npc.jsonl", npc_text)
    spawn_rows = [
        {"kind": "npc", "id": 1, "n": 1, "map": 1, "x": 100.0, "y": 200.0, "z": -50.0},
    ]
    spawn_text = "".join(json.dumps(row, sort_keys=True) + "\n" for row in spawn_rows)
    pinned_write(forever / "spawn.jsonl", spawn_text)
    # The item page's "Reward from" table: the pinned polestar reward rows
    # the read model ingests into `r_quest_rewards`. 705 hands out 868 (kind
    # `item`); 700 offers 870 in a choice slot (kind `choice`, imported the
    # same way); the `rep` row is not an item relation and must not land in
    # the table. 874 and 100 are named by no reward row, so their pages emit
    # no table at all (the hide-when-empty rule). 868 also has a KB
    # `item_sources` kind='quest' row (quest 2), so its page proves the
    # KB-first ordering survives the dataset import.
    reward_rows = [
        {"count": 1, "id": 868, "kind": "item", "quest": 705},
        {"count": 1, "id": 870, "kind": "choice", "quest": 700},
        {"count": 250, "id": 87, "kind": "rep", "quest": 705},
    ]
    pinned_write(
        forever / "quest_reward.jsonl",
        "".join(json.dumps(row, sort_keys=True) + "\n" for row in reward_rows),
    )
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
                    },
                    {
                        "path": "forever-db/data/npc.jsonl",
                        "hash": "sha256:" + sha256(forever / "npc.jsonl"),
                    },
                    {
                        "path": "forever-db/data/spawn.jsonl",
                        "hash": "sha256:" + sha256(forever / "spawn.jsonl"),
                    },
                    {
                        "path": "forever-db/data/quest_reward.jsonl",
                        "hash": "sha256:" + sha256(forever / "quest_reward.jsonl"),
                    },
                ],
            },
            sort_keys=True,
        ) + "\n",
    )

    # The planned Wave 3 NPC/vendor data file — the same shape the pages
    # consume: a roster of npc rows (each with spawns, drops and a vendor
    # section that is either entries or an explicit absence), the polestar
    # overlay pins and the EG snapshot stamp. The builder reads this file
    # directly, so the fixture exercises the per-standing prices, the
    # barter/cost-item/limited forms and the named absences — not the old
    # reduced {item, cost, stack} shape.
    vendors_doc = {
        "schema": "notthott.npc-vendors/1",
        "sources": {
            "polestar_overlay": {
                "path": "forever-db",
                "build": "1.60.1.70888",
                "version": "0.0.1-fixture",
                "datapackage_sha256": sha256(polestar / "forever-db" / "datapackage.json"),
                "resources": {
                    "npc.jsonl": {"sha256": sha256(forever / "npc.jsonl"), "rows": 1},
                    "spawn.jsonl": {"sha256": sha256(forever / "spawn.jsonl"), "rows": 1},
                    "item_source.jsonl": {"sha256": sha256(forever / "item_source.jsonl"), "rows": 4},
                },
            },
            "eg_snapshot": {
                "path": "vendors.json",
                "build": "1.60.1.70170",
                "sha256": "0" * 64,
                "counts": {"vendor_records": 3, "entries": 4},
            },
        },
        "npcs": [
            {
                "id": 1, "source": "overlay", "name": "NPC 1",
                "subname": "Fixture Vendor", "level_min": 10, "level_max": 20,
                "rank": 0, "faction_template": 7,
                "spawns": [{"map": 1, "x": 100.0, "y": 200.0, "z": -50.0, "n": 1}],
                "drops": [{"item": 868, "chance": 35.0}],
                "vendor": {"entries": [
                    {"item": 868, "name": "Fixture Item", "stack": 5, "sources": 1,
                     "costs": {"6": 12345}},
                    {"item": 869, "name": "Fixture Barter", "stack": 1, "sources": 1,
                     "bartered": {"2": {"6": 100}}},
                    {"item": 870, "name": "Fixture Cost Items", "stack": 1, "sources": 1,
                     "costItems": [{"amount": 15, "itemId": 20558},
                                   {"amount": 9000, "currencyId": 1792,
                                    "name": "Honor Points"}]},
                    {"item": 871, "name": "Fixture Limited", "stack": 1, "sources": 1,
                     "costs": {"5": 9, "6": 23}, "limited": True, "stockMax": 2},
                ]},
            },
            {
                "id": 2, "source": "overlay", "name": "NPC 2",
                "spawns": {"absent": "no spawn point for NPC 2 in polestar spawn.jsonl (npc kind); 1 of 2 fixture NPCs have points"},
                "drops": {"absent": "no npc-kind item_source row for NPC 2 in polestar item_source.jsonl; 1 of 2 fixture NPCs have drops"},
                "vendor": {"absent": "no vendor stock for NPC 2 in the EG Link vendors snapshot (build 1.60.1.70170); 2 vendor NPCs are in that snapshot and this NPC is not one of them"},
            },
            {
                "id": 214954, "source": "overlay", "name": "Rix Xizzix",
                "spawns": [{"map": 1, "x": 1.0, "y": 2.0, "n": 1}],
                "drops": {"absent": "no npc-kind item_source row for NPC 214954 in polestar item_source.jsonl"},
                "vendor": {"absent": "EG Link vendor record for NPC 214954 has no entries key (lastSeen 2026-12-13, repairs true, 1 source, 1 visit); there is no stock to render"},
            },
            {
                "id": 6110000, "source": "overlay",
                "name": {"absent": "polestar npc.jsonl row 6110000 carries an empty name; no substitute name is invented"},
                "spawns": [],
                "drops": [],
                "vendor": {"absent": "no vendor stock for NPC 6110000 in the EG Link vendors snapshot (build 1.60.1.70170)"},
            },
        ],
    }
    vendors_path = polestar / "data" / "forever" / "npc-vendors.json"
    pinned_write(
        vendors_path,
        json.dumps(vendors_doc, sort_keys=True, indent=1) + "\n",
    )
    pinned_write(
        vendors_path.parent / "npc-vendors.source.json",
        json.dumps(
            {
                "sha256": sha256(vendors_path),
                "build": "1.60.1.70170",
                "licence": "CC BY 4.0",
                "upstream": "https://github.com/JIVESCORP/eg-link-output-wowf",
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
        # The quest-page slice's merge rows. 700: complete record with a
        # client snapshot (the facts file, below) disagreeing on the
        # objective wording. 701: every optional field NULL/empty.
        # 702: merge-only quest (no KB row). 703: zero XP recorded, no
        # objectives/rewards. 705: objective and reward route states.
        "700": {
            "id": 700, "title": "The Example Bounty", "level": 12, "minLevel": 10,
            "start": {"npc": [1]}, "end": {"npc": [1]}, "pre": [], "next": 701,
            "objectives": [
                {"type": "item", "id": 870, "count": 1, "text": "Null Fields Item"},
            ],
            "objectiveText": "Kill the example beasts and collect their heads.",
            "xp": 335, "repeatable": False, "requiredItems": [870],
            "reputation": {"faction": 87, "value": 3000},
            "source": ["pfquest", "questie-forever"],
        },
        "701": {
            "id": 701, "title": "Sparse Quest", "level": None, "minLevel": None,
            "start": {}, "end": {}, "pre": [], "next": None,
            "objectives": [], "objectiveText": None, "xp": None,
            "repeatable": False, "requiredItems": [], "reputation": {},
            "source": ["pfquest"],
        },
        "702": {
            "id": 702, "title": "Merged Quest", "level": 7, "minLevel": 5,
            "start": {"npc": [1]}, "end": {}, "pre": [], "next": None,
            "objectives": [
                {"type": "kill", "id": 1, "count": 3, "text": "Slay NPC 1"},
            ],
            "objectiveText": "Slay three.", "xp": 100, "repeatable": True,
            "requiredItems": [], "reputation": {}, "source": ["questie-forever"],
        },
        "703": {
            "id": 703, "title": "Empty Ledger Quest", "level": 1, "minLevel": 1,
            "start": {}, "end": {}, "pre": [], "next": None,
            "objectives": [], "objectiveText": None, "xp": 0,
            "repeatable": False, "requiredItems": [], "reputation": {},
            "source": ["pfquest"],
        },
        "706": {
            "id": 706, "title": "Item-Giver Quest", "level": 9, "minLevel": 7,
            # The quest merge names an ITEM as the giver and the finisher,
            # not an NPC: the identity cells must resolve those names
            # through the shared item-mention component (D2's mechanism),
            # not print ordinary ink. 868 is Epic, 869 Common.
            "start": {"item": [868]}, "end": {"item": [869]}, "pre": [], "next": None,
            "objectives": [], "objectiveText": None, "xp": 0,
            "repeatable": False, "requiredItems": [], "reputation": {},
            "source": ["pfquest"],
        },
        "705": {
            "id": 705, "title": "Link Trading Quest", "level": 20, "minLevel": 15,
            "start": {"npc": [1]}, "end": {}, "pre": [702], "next": None,
            "objectives": [
                {"type": "item", "id": 868, "count": 1, "text": "Example Item"},
                {"type": "item", "id": 4242, "count": 2, "text": "Ghost Trinket"},
                {"type": "kill", "id": 6, "count": 4, "text": "Defias Trapper"},
                {"type": "talk", "id": 1, "count": None, "text": "Speak with NPC 1"},
            ],
            "objectiveText": "Trade the example goods.",
            "xp": 450, "repeatable": False, "requiredItems": [],
            "reputation": {}, "source": ["pfquest", "questie-forever"],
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

    # The client's own quest record (the facts input): only quest 700 has
    # one. The snapshot wording differs from the merge's, so the merge's
    # text lands in `stale` and the client's text is the stored objective
    # wording — the page must stamp it snapshot and quote the loser.
    facts = {
        "about": "Fixture client quest record for the quest-page slice.",
        "licence": "CC BY 4.0",
        "sources": {
            "snapshot/eg-link-output-wowf/1.60.1.70170": {
                "build": "1.60.1.70170",
                "locale": "enUS",
                "collected_last": "2026-10-02",
                "attribution": "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.",
            }
        },
        "scope": {"quests": 1},
        "quests": {
            "700": {
                "source": "snapshot/eg-link-output-wowf/1.60.1.70170",
                "description": "A bounty posted by the fixture giver. & <b>bold</b>",
                "completion_text": "Return to NPC 1.",
                "objectives_text": "A different client wording of the objective.",
                "flags": 8,
                "provided": [870],
                "stale": {"objective_text": "Kill the example beasts and collect their heads."},
            }
        },
    }
    facts_text = json.dumps(facts, sort_keys=True, indent=1, ensure_ascii=False) + "\n"
    facts_path = polestar / "data" / "forever" / "quest-facts.json"
    pinned_write(facts_path, facts_text)
    pinned_write(
        facts_path.parent / "quest-facts.source.json",
        json.dumps(
            {
                "sha256": sha256(facts_path),
                "licence": "CC BY 4.0",
                "upstream": "https://github.com/JIVESCORP/eg-link-output-wowf",
                "rows": 1,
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