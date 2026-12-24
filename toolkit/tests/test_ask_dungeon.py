"""Tests for ask `dungeon.level` intent and record-targeted disambiguation links."""

from __future__ import annotations

import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott import ask  # noqa: E402
from notthott.server import _ask_area_html, _ask_html, _ask_rare_html, make_server  # noqa: E402
from scripts.density_budget import measure_html  # noqa: E402


def _make_dungeon_db() -> sqlite3.Connection:
    conn = sqlite3.connect(":memory:")
    conn.row_factory = sqlite3.Row
    conn.executescript(
        """
        CREATE TABLE _meta (key TEXT PRIMARY KEY, value TEXT);
        INSERT INTO _meta VALUES ('build_version', '1.60.1.71619');
        INSERT INTO _meta VALUES ('locale', 'enUS');
        INSERT INTO _meta VALUES ('source', 'client:db2');

        CREATE TABLE Map (
            ID INTEGER PRIMARY KEY,
            MapName_lang TEXT,
            InstanceType INTEGER,
            AreaTableID INTEGER
        );
        CREATE TABLE DungeonEncounter (
            ID INTEGER PRIMARY KEY,
            MapID INTEGER,
            Name_lang TEXT,
            OrderIndex INTEGER
        );
        CREATE TABLE GroupFinderActivity (
            ID INTEGER PRIMARY KEY,
            MapID INTEGER,
            DifficultyID INTEGER,
            MinLevel INTEGER,
            MaxLevelSuggestion INTEGER,
            MaxPlayers INTEGER,
            OrderIndex INTEGER
        );
        CREATE TABLE Difficulty (
            ID INTEGER PRIMARY KEY,
            Name_lang TEXT
        );
        CREATE TABLE AreaTable (
            ID INTEGER PRIMARY KEY,
            AreaName_lang TEXT,
            ZoneName TEXT,
            ContinentID INTEGER,
            ParentAreaID INTEGER,
            AreaBit INTEGER,
            FactionGroupMask INTEGER,
            Flags_0 INTEGER,
            Flags_1 INTEGER
        );
        CREATE TABLE Item (
            ID INTEGER PRIMARY KEY,
            IconFileDataID INTEGER,
            ClassID INTEGER,
            SubclassID INTEGER,
            InventoryType INTEGER,
            Material INTEGER,
            SheatheType INTEGER
        );
        CREATE TABLE ItemSparse (
            ID INTEGER PRIMARY KEY,
            Display_lang TEXT,
            Description_lang TEXT,
            ItemLevel INTEGER,
            RequiredLevel INTEGER,
            OverallQualityID INTEGER,
            InventoryType INTEGER,
            Stackable INTEGER,
            Bonding INTEGER,
            BuyPrice INTEGER,
            SellPrice INTEGER
        );
        CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);
        CREATE TABLE Spell (ID INTEGER PRIMARY KEY, NameSubtext_lang TEXT, Description_lang TEXT);

        INSERT INTO Difficulty VALUES (1, 'Normal'), (2, 'Heroic');

        -- Uldaman: Map 70 + two AreaTable rows (1337, 1517) that used to trigger zone ambiguity
        INSERT INTO Map VALUES (70, 'Uldaman', 1, 1337);
        INSERT INTO DungeonEncounter VALUES (1, 70, 'Revelosh', 0);
        INSERT INTO GroupFinderActivity VALUES (807, 70, 1, 41, 51, 5, 0);
        INSERT INTO AreaTable VALUES (1337, 'Uldaman', 'Uldaman', 70, 0, 437, 0, 0, 0);
        INSERT INTO AreaTable VALUES (1517, 'Uldaman', 'Uldaman', 0, 0, 686, 0, 1073741888, 0);

        -- Deadmines: Map 36
        INSERT INTO Map VALUES (36, 'Deadmines', 1, 0);
        INSERT INTO DungeonEncounter VALUES (2, 36, 'Rhahk''Zor', 0);
        INSERT INTO GroupFinderActivity VALUES (799, 36, 1, 17, 26, 5, 0);

        -- Naxxramas: ambiguous across Map 533 (raid) and Map 2921 (dungeon)
        INSERT INTO Map VALUES (533, 'Naxxramas', 2, 3456);
        INSERT INTO Map VALUES (2921, 'Naxxramas', 1, 3456);
        INSERT INTO DungeonEncounter VALUES (3, 533, 'Anub''Rekhan', 0);
        INSERT INTO DungeonEncounter VALUES (4, 2921, 'Test Boss', 0);

        -- Blackfathom Deeps: Map 48 with disagreeing GFA rows -> partial
        INSERT INTO Map VALUES (48, 'Blackfathom Deeps', 1, 0);
        INSERT INTO DungeonEncounter VALUES (5, 48, 'Ghamoo-ra', 0);
        INSERT INTO GroupFinderActivity VALUES (801, 48, 1, 20, 32, 5, 0);
        INSERT INTO GroupFinderActivity VALUES (802, 48, 2, 25, 32, 10, 1);

        -- Item 2189 for non-regression guard
        INSERT INTO Item VALUES (2189, 0, 2, 3, 21, 1, 1);
        INSERT INTO ItemSparse VALUES (2189, 'Tigole''s Boomstick (TEST)', '', 100, 95, 6, 21, 1, 1, 0, 0);
        """
    )
    return conn


class DungeonLevelAskTests(unittest.TestCase):
    def setUp(self) -> None:
        self.conn = _make_dungeon_db()

    def tearDown(self) -> None:
        self.conn.close()

    def test_uldaman_level_beats_zone_ambiguity(self) -> None:
        res = ask.ask(self.conn, "what level should I be for Uldaman?")
        self.assertEqual(res["status"], "answered")
        self.assertEqual(res["intent"], "dungeon.level")
        self.assertEqual(res["entity"], {"kind": "dungeon", "id": 70, "name": "Uldaman"})
        self.assertEqual(res["fields"]["min_level"], 41)
        self.assertEqual(res["fields"]["max_level_suggestion"], 51)
        self.assertEqual(res["fields"]["max_players"], 5)
        self.assertEqual(res["missing"], [])
        self.assertEqual(
            res["provenance"]["min_level"]["source"],
            "client:GroupFinderActivity.MinLevel",
        )

    def test_natural_variants_and_id(self) -> None:
        for q, expected_id in (
            ("what level is Uldaman?", 70),
            ("level range for Uldaman", 70),
            ("what level should I be for the Deadmines?", 36),
            ("what level is dungeon 70?", 70),
        ):
            with self.subTest(q=q):
                res = ask.ask(self.conn, q)
                self.assertEqual(res["status"], "answered")
                self.assertEqual(res["intent"], "dungeon.level")
                self.assertEqual(res["entity"]["id"], expected_id)

    def test_ambiguous_dungeon_links_to_records(self) -> None:
        res = ask.ask(self.conn, "what level should I be for Naxxramas?")
        self.assertEqual(res["status"], "ambiguous")
        self.assertEqual(res["intent"], "dungeon.level")
        self.assertEqual(res["reason"], "dungeon_ambiguous")
        self.assertEqual([c["id"] for c in res["candidates"]], [533, 2921])

        html = _ask_html(self.conn, "what level should I be for Naxxramas?")
        self.assertIn('href="/dungeons/533"', html)
        self.assertIn('href="/dungeons/2921"', html)

    def test_unknown_dungeon_is_not_found(self) -> None:
        res = ask.ask(self.conn, "what level should I be for Atlantis?")
        self.assertEqual(res["status"], "not_found")
        self.assertEqual(res["intent"], "dungeon.level")
        self.assertEqual(res["reason"], "dungeon_not_found")

    def test_disagreeing_gfa_is_partial(self) -> None:
        res = ask.ask(self.conn, "what level is Blackfathom Deeps?")
        self.assertEqual(res["status"], "partial")
        self.assertEqual(res["intent"], "dungeon.level")
        self.assertEqual(res["fields"]["max_level_suggestion"], 32)
        self.assertEqual(set(res["missing"]), {"min_level", "max_players"})

    def test_does_not_steal_item_or_npc_level(self) -> None:
        res_item = ask.ask(self.conn, "What is the required level of item 2189?")
        self.assertEqual(res_item["intent"], "item.fact")
        self.assertEqual(res_item["fields"]["required_level"], 95)

        res_npc = ask.ask(self.conn, "what level is Jitters?")
        self.assertNotEqual(res_npc["intent"], "dungeon.level")

    def test_zone_disambiguation_links_point_to_zone_records(self) -> None:
        area_html = _ask_area_html({
            "kind": "area",
            "zone_candidates": [
                {"id": 1337, "name": "Uldaman"},
                {"id": 1517, "name": "Uldaman"},
            ],
        })
        self.assertIn('href="/zones/1337"', area_html)
        self.assertIn('href="/zones/1517"', area_html)
        self.assertNotIn("/ask?q=", area_html)

        rare_html = _ask_rare_html({
            "kind": "rare",
            "zone_candidates": [
                {"id": 40, "name": "Westfall"},
                {"id": 206, "name": "Westfall"},
            ],
        })
        self.assertIn('href="/zones/40"', rare_html)
        self.assertIn('href="/zones/206"', rare_html)
        self.assertNotIn("/ask?q=", rare_html)

    def test_uldaman_answer_card_within_density_budget(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            db_path = Path(tmpdir) / "dungeon.sqlite"
            audit_path = Path(tmpdir) / "audit.jsonl"
            disk_conn = sqlite3.connect(str(db_path))
            try:
                self.conn.backup(disk_conn)
            finally:
                disk_conn.close()
            srv = make_server(db_path, audit_path, "127.0.0.1", 0)
            port = srv.server_address[1]
            thread = threading.Thread(target=srv.serve_forever, daemon=True)
            thread.start()
            try:
                url = f"http://127.0.0.1:{port}/ask?q=what+level+should+I+be+for+Uldaman%3F"
                html = urllib.request.urlopen(url).read().decode("utf-8")
            finally:
                srv.shutdown()
                srv.server_close()

        self.assertIn("41–51", html)
        self.assertIn("5 players", html)
        self.assertIn("GroupFinderActivity", html)
        self.assertIn("build 1.60.1.71619", html)
        reading_words = measure_html(html)["reading"]
        self.assertLessEqual(reading_words, 145)


if __name__ == "__main__":
    unittest.main()
