"""Tests for ask `zone.level` intent (issue #237)."""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.parse
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from notthott import ask  # noqa: E402
from notthott.server import make_server  # noqa: E402
from scripts.density_budget import measure_html  # noqa: E402


def _make_client_db() -> sqlite3.Connection:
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
        CREATE TABLE UiMap (
            ID INTEGER PRIMARY KEY,
            Name_lang TEXT,
            ParentUiMapID INTEGER,
            Type INTEGER
        );
        CREATE TABLE UiMapAssignment (
            ID INTEGER PRIMARY KEY,
            UiMapID INTEGER,
            AreaID INTEGER,
            Region_0 REAL,
            Region_1 REAL,
            Region_2 REAL,
            Region_3 REAL,
            Region_4 REAL,
            Region_5 REAL,
            UiMin_0 REAL,
            UiMin_1 REAL,
            UiMax_0 REAL,
            UiMax_1 REAL,
            OrderIndex INTEGER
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

        INSERT INTO Difficulty VALUES (1, 'Normal');
        INSERT INTO Map VALUES (70, 'Uldaman', 1, 1337);
        INSERT INTO DungeonEncounter VALUES (1, 70, 'Revelosh', 0);
        INSERT INTO GroupFinderActivity VALUES (807, 70, 1, 41, 51, 5, 0);
        INSERT INTO AreaTable VALUES (1337, 'Uldaman', 'Uldaman', 70, 0, 437, 0, 0, 0);

        -- Redridge Mountains (44) + prototype overlay (16113, Flags_1=128)
        INSERT INTO AreaTable VALUES (44, 'Redridge Mountains', 'Redridge', 0, 0, 149, 0, 0, 0);
        INSERT INTO AreaTable VALUES (16113, 'Redridge Mountains', 'Redridge', 0, 0, 149, 0, 0, 128);
        INSERT INTO UiMap VALUES (1433, 'Redridge Mountains', 1415, 3);
        INSERT INTO UiMapAssignment VALUES (1, 1433, 44, -9900, -3500, 0, -8500, -1500, 0, 0, 0, 1, 1, 0);

        -- Westfall (40) + unmapped duplicate (206) -> UiMapAssignment tie-breaker picks 40
        INSERT INTO AreaTable VALUES (40, 'Westfall', 'Westfall', 0, 0, 146, 0, 0, 0);
        INSERT INTO AreaTable VALUES (206, 'Westfall', 'Westfall', 0, 0, 263, 0, 0, 0);
        INSERT INTO UiMap VALUES (1436, 'Westfall', 1415, 3);
        INSERT INTO UiMapAssignment VALUES (2, 1436, 40, -11000, 500, 0, -9000, 2500, 0, 0, 0, 1, 1, 0);

        -- Kul Tiras (21) -> present in AreaTable, not derivable in oracle_zone_levels
        INSERT INTO AreaTable VALUES (21, 'Kul Tiras', 'Kul Tiras', 0, 0, 130, 0, 0, 0);
        INSERT INTO UiMap VALUES (1450, 'Kul Tiras', 1415, 3);
        INSERT INTO UiMapAssignment VALUES (3, 1450, 21, -5000, 500, 0, -4000, 1500, 0, 0, 0, 1, 1, 0);

        -- Item 2189 for non-regression guard
        INSERT INTO Item VALUES (2189, 0, 2, 3, 21, 1, 1);
        INSERT INTO ItemSparse VALUES (2189, 'Tigole''s Boomstick (TEST)', '', 100, 95, 6, 21, 1, 1, 0, 0);
        """
    )
    return conn


def _make_oracle_db(rules_version: str = "1.4") -> sqlite3.Connection:
    oconn = sqlite3.connect(":memory:")
    oconn.row_factory = sqlite3.Row
    oconn.executescript(
        f"""
        CREATE TABLE oracle_meta (key TEXT PRIMARY KEY, value TEXT);
        INSERT INTO oracle_meta VALUES ('rules_version', '{rules_version}');
        INSERT INTO oracle_meta VALUES ('generated_at', '2026-12-23T14:24:00Z');
        INSERT INTO oracle_meta VALUES ('meta_counters_json', '{{"zone_levels_areas_covered": "826/1421"}}');

        CREATE TABLE oracle_zone_levels (
            area_id INTEGER PRIMARY KEY,
            ui_map_id INTEGER,
            min_level INTEGER NOT NULL,
            max_level INTEGER NOT NULL,
            method TEXT NOT NULL,
            derivation TEXT NOT NULL,
            label TEXT NOT NULL,
            attribution TEXT NOT NULL,
            tier TEXT NOT NULL,
            formula TEXT NOT NULL,
            sample_n INTEGER NOT NULL,
            inputs_json TEXT NOT NULL,
            source_commit TEXT,
            source_build TEXT,
            retrieved_at TEXT,
            rules_version TEXT NOT NULL
        );
        CREATE TABLE oracle_conflicts (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            kind TEXT NOT NULL,
            entity_id INTEGER NOT NULL,
            other_layer TEXT NOT NULL,
            other_value TEXT,
            other_build TEXT
        );

        INSERT INTO oracle_zone_levels VALUES (
            44, 1433, 15, 25,
            'anchor_wiki', 'wiki_fact', 'anchor: Warcraft Wiki',
            'Warcraft Wiki CC BY-SA 4.0 (facts only) — https://warcraft.wiki.gg/wiki/Zones_by_level_(original)',
            'anchor', 'wiki_anchor', 1,
            '{{"subtree_areas": 12, "expl_positive": 11, "quests": 40, "npcs": 35}}',
            'abc123def456', '1.60.1.71542', '2026-12-22T14:32:00Z', '1.4'
        );
        INSERT INTO oracle_zone_levels VALUES (
            40, 1436, 10, 20,
            'anchor_wiki', 'wiki_fact', 'anchor: Warcraft Wiki',
            'Warcraft Wiki CC BY-SA 4.0 (facts only) — https://warcraft.wiki.gg/wiki/Zones_by_level_(original)',
            'anchor', 'wiki_anchor', 1,
            '{{"subtree_areas": 15, "expl_positive": 14, "quests": 50, "npcs": 45}}',
            'abc123def456', '1.60.1.71542', '2026-12-22T14:32:00Z', '1.4'
        );
        """
    )
    return oconn


class ZoneLevelAskTests(unittest.TestCase):
    def setUp(self) -> None:
        self.conn = _make_client_db()
        self.oconn = _make_oracle_db("1.4")

    def tearDown(self) -> None:
        self.conn.close()
        self.oconn.close()

    def test_redridge_mountains_answered_from_oracle(self) -> None:
        res = ask.ask(self.conn, "what level is Redridge Mountains", oracle_conn=self.oconn)
        self.assertEqual(res["status"], "answered")
        self.assertEqual(res["intent"], "zone.level")
        self.assertEqual(res["entity"], {"kind": "zone", "id": 44, "name": "Redridge Mountains"})
        self.assertEqual(res["fields"]["min_level"], 15)
        self.assertEqual(res["fields"]["max_level"], 25)
        self.assertIn("Warcraft Wiki CC BY-SA 4.0", res["fields"]["attribution"])
        self.assertEqual(res["missing"], [])
        self.assertEqual(
            res["provenance"]["level_range"]["source"],
            "oracle:oracle_zone_levels.anchor_wiki",
        )

    def test_explicit_cues_and_westfall_disambiguation(self) -> None:
        for q, expected_id in (
            ("what level should I be for Westfall", 40),
            ("level range for Redridge Mountains", 44),
            ("what level is zone 44?", 44),
        ):
            with self.subTest(q=q):
                res = ask.ask(self.conn, q, oracle_conn=self.oconn)
                self.assertEqual(res["status"], "answered")
                self.assertEqual(res["intent"], "zone.level")
                self.assertEqual(res["entity"]["id"], expected_id)

    def test_not_derivable_zone_is_honest_not_found(self) -> None:
        res = ask.ask(self.conn, "what level is Kul Tiras", oracle_conn=self.oconn)
        self.assertEqual(res["status"], "not_found")
        self.assertEqual(res["intent"], "zone.level")
        self.assertEqual(res["reason"], "zone_level_not_derivable")
        self.assertEqual(res["entity"], {"kind": "zone", "id": 21, "name": "Kul Tiras"})

    def test_unavailable_oracle_is_clarify(self) -> None:
        res_none = ask.ask(self.conn, "what level is Redridge Mountains", oracle_conn=None)
        self.assertEqual(res_none["status"], "clarify")
        self.assertEqual(res_none["intent"], "zone.level")
        self.assertEqual(res_none["reason"], "zone_level_layer_unavailable")

        old_oracle = _make_oracle_db("1.3")
        try:
            res_old = ask.ask(self.conn, "what level is Redridge Mountains", oracle_conn=old_oracle)
            self.assertEqual(res_old["status"], "clarify")
            self.assertEqual(res_old["intent"], "zone.level")
            self.assertEqual(res_old["reason"], "zone_level_layer_unavailable")
        finally:
            old_oracle.close()

    def test_unresolved_fallthrough_and_dungeon_preserved(self) -> None:
        res_unknown = ask.ask(self.conn, "what level is Atlantis?", oracle_conn=self.oconn)
        self.assertEqual(res_unknown["status"], "not_found")
        self.assertEqual(res_unknown["intent"], "item.fact")
        self.assertEqual(res_unknown["reason"], "item_not_found")

        res_zone_id = ask.ask(self.conn, "what level is zone 999999?", oracle_conn=self.oconn)
        self.assertEqual(res_zone_id["status"], "not_found")
        self.assertEqual(res_zone_id["intent"], "zone.level")
        self.assertEqual(res_zone_id["reason"], "zone_not_found")

        res_dungeon = ask.ask(self.conn, "what level should I be for Uldaman?", oracle_conn=self.oconn)
        self.assertEqual(res_dungeon["status"], "answered")
        self.assertEqual(res_dungeon["intent"], "dungeon.level")
        self.assertEqual(res_dungeon["entity"]["id"], 70)

        res_atlantis_dungeon = ask.ask(self.conn, "what level should I be for Atlantis?", oracle_conn=self.oconn)
        self.assertEqual(res_atlantis_dungeon["status"], "not_found")
        self.assertEqual(res_atlantis_dungeon["intent"], "dungeon.level")
        self.assertEqual(res_atlantis_dungeon["reason"], "dungeon_not_found")

        res_item = ask.ask(self.conn, "What is the required level of item 2189?", oracle_conn=self.oconn)
        self.assertEqual(res_item["intent"], "item.fact")

    def test_live_http_api_and_html_and_density_budget(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            db_path = Path(tmpdir) / "client.sqlite"
            oracle_path = Path(tmpdir) / "oracle.sqlite"
            audit_path = Path(tmpdir) / "audit.jsonl"
            for src, dst in ((self.conn, db_path), (self.oconn, oracle_path)):
                disk = sqlite3.connect(str(dst))
                try:
                    src.backup(disk)
                finally:
                    disk.close()
            srv = make_server(db_path, audit_path, "127.0.0.1", 0, oracle_db=oracle_path)
            port = srv.server_address[1]
            thread = threading.Thread(target=srv.serve_forever, daemon=True)
            thread.start()
            try:
                q = urllib.parse.quote("what level is Redridge Mountains")
                with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/ask?q={q}") as r:
                    payload = json.loads(r.read().decode("utf-8"))
                with urllib.request.urlopen(f"http://127.0.0.1:{port}/ask?q={q}") as r:
                    html = r.read().decode("utf-8")
            finally:
                srv.shutdown()
                srv.server_close()

        self.assertEqual(payload["intent"], "zone.level")
        self.assertEqual(payload["status"], "answered")
        self.assertIn("Levels 15–25", payload["main"])
        self.assertIn("Warcraft Wiki", payload["body"])
        self.assertIn("Levels 15–25", html)
        self.assertIn("Warcraft Wiki", html)
        self.assertIn('href="/zones/44">[Redridge Mountains]</a>', html)
        self.assertLessEqual(measure_html(html)["reading"], 175)


if __name__ == "__main__":
    unittest.main()
