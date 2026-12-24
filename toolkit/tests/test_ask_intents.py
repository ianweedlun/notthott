"""Tests for ask `item_set` and `diff` routing intents."""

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

try:
    import jsonschema
    import yaml
except ImportError:  # pragma: no cover
    jsonschema = None  # type: ignore[assignment]
    yaml = None  # type: ignore[assignment]

from notthott import ask  # noqa: E402
from notthott.server import make_server  # noqa: E402


def _make_item_set_db() -> sqlite3.Connection:
    conn = sqlite3.connect(":memory:")
    conn.row_factory = sqlite3.Row
    conn.executescript(
        """
        CREATE TABLE _meta (key TEXT PRIMARY KEY, value TEXT);
        INSERT INTO _meta VALUES ('build_version', '1.60.1.71619');
        INSERT INTO _meta VALUES ('build_key', '2544a6cbf19971cf97258bcc87b3285c');
        INSERT INTO _meta VALUES ('locale', 'enUS');
        INSERT INTO _meta VALUES ('source', 'cdn');
        INSERT INTO _meta VALUES ('dbcache_status', 'applied');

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
        CREATE TABLE ItemSet (
            ID INTEGER PRIMARY KEY,
            Name_lang TEXT,
            RequiredSkill INTEGER,
            RequiredSkillRank INTEGER,
            ItemID_0 INTEGER,
            ItemID_1 INTEGER,
            ItemID_2 INTEGER
        );
        CREATE TABLE ItemSetSpell (
            ID INTEGER PRIMARY KEY,
            ItemSetID INTEGER,
            SpellID INTEGER,
            Threshold INTEGER
        );

        INSERT INTO ItemSparse (ID, Display_lang, ItemLevel, RequiredLevel, OverallQualityID)
        VALUES (16802, 'Arcanist Belt', 66, 60, 4),
               (16799, 'Arcanist Bindings', 66, 60, 4);
        INSERT INTO SpellName (ID, Name_lang)
        VALUES (9346, 'Increase Spell Dam 18'),
               (26175, 'Increased Spell Penetration 10');
        INSERT INTO ItemSet (ID, Name_lang, RequiredSkill, RequiredSkillRank, ItemID_0, ItemID_1, ItemID_2)
        VALUES (201, 'Arcanist Regalia', 0, 0, 16802, 16799, 0),
               (2138, 'Arcanist Regalia', 0, 0, 16802, 0, 0),
               (210, 'Netherwind Regalia', 0, 0, 16802, 0, 0);
        INSERT INTO ItemSetSpell (ID, ItemSetID, SpellID, Threshold)
        VALUES (1, 201, 9346, 3),
               (2, 201, 26175, 5),
               (3, 210, 9346, 3);
        """
    )
    return conn


def _make_diff_db(path: Path) -> None:
    conn = sqlite3.connect(str(path))
    conn.executescript(
        """
        PRAGMA user_version = 1;
        CREATE TABLE diff_meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);
        INSERT INTO diff_meta VALUES ('diff.kinds', '["item","spell"]');
        INSERT INTO diff_meta VALUES ('diff.schema_version', '1');
        INSERT INTO diff_meta VALUES ('diff.tool_version', 'diff-v0-1');
        INSERT INTO diff_meta VALUES ('live._meta.product', 'wowf');
        INSERT INTO diff_meta VALUES ('live._meta.build_version', '1.60.1.71619');
        INSERT INTO diff_meta VALUES ('live._meta.build_key', 'livekey');
        INSERT INTO diff_meta VALUES ('live._meta.locale', 'enUS');
        INSERT INTO diff_meta VALUES ('live._meta.source', 'cdn');
        INSERT INTO diff_meta VALUES ('live._meta.dbcache_status', 'applied');
        INSERT INTO diff_meta VALUES ('live.file_name', 'wowf-1.60.1.71619.sqlite');
        INSERT INTO diff_meta VALUES ('era._meta.product', 'wow_classic_era');
        INSERT INTO diff_meta VALUES ('era._meta.build_version', '1.15.9.71313');
        INSERT INTO diff_meta VALUES ('era._meta.build_key', 'erakey');
        INSERT INTO diff_meta VALUES ('era._meta.locale', 'enUS');
        INSERT INTO diff_meta VALUES ('era._meta.source', 'cdn');
        INSERT INTO diff_meta VALUES ('era._meta.dbcache_status', 'missing');
        INSERT INTO diff_meta VALUES ('era.file_name', 'classicera-1.15.9.71313.sqlite');

        CREATE TABLE diff_table(
            table_name TEXT PRIMARY KEY, status TEXT NOT NULL,
            live_rows INTEGER, era_rows INTEGER,
            both INTEGER, only_live INTEGER, only_era INTEGER, changed INTEGER,
            id_column_live TEXT, id_column_era TEXT,
            only_live_columns INTEGER NOT NULL, only_era_columns INTEGER NOT NULL,
            live_column_names_json TEXT NOT NULL, era_column_names_json TEXT NOT NULL,
            duplicate_ids_live INTEGER NOT NULL, duplicate_ids_era INTEGER NOT NULL
        );
        CREATE TABLE diff_entity(
            kind TEXT NOT NULL, entity_id TEXT NOT NULL, verdict TEXT NOT NULL,
            changed_fields_json TEXT NOT NULL, live_hash TEXT, era_hash TEXT,
            PRIMARY KEY(kind, entity_id)
        );
        CREATE TABLE diff_kind_summary(
            kind TEXT NOT NULL, verdict TEXT NOT NULL,
            count INTEGER NOT NULL, PRIMARY KEY(kind, verdict)
        );
        INSERT INTO diff_kind_summary VALUES ('item', 'only_live', 10);
        INSERT INTO diff_kind_summary VALUES ('item', 'only_era', 5);
        INSERT INTO diff_kind_summary VALUES ('item', 'changed', 3);
        INSERT INTO diff_kind_summary VALUES ('item', 'unchanged', 100);
        INSERT INTO diff_kind_summary VALUES ('spell', 'only_live', 20);
        INSERT INTO diff_kind_summary VALUES ('spell', 'only_era', 4);
        INSERT INTO diff_kind_summary VALUES ('spell', 'changed', 7);
        INSERT INTO diff_kind_summary VALUES ('spell', 'unchanged', 200);
        CREATE TABLE diff_field_status(
            kind TEXT NOT NULL, field TEXT NOT NULL,
            status TEXT NOT NULL, count INTEGER NOT NULL,
            PRIMARY KEY(kind, field, status)
        );
        """
    )
    conn.commit()
    conn.close()


class AskItemSetAndDiffTests(unittest.TestCase):
    def test_item_set_by_id_preempts_area(self) -> None:
        conn = _make_item_set_db()
        res = ask.ask(conn, "what is in set 201 and what are the bonuses?")
        self.assertEqual(res["intent"], "item_set")
        self.assertEqual(res["status"], "answered")
        self.assertEqual(res["entity"]["id"], 201)
        self.assertEqual(res["fields"]["name"], "Arcanist Regalia")
        self.assertEqual(len(res["fields"]["members"]), 2)
        self.assertEqual([b["threshold"] for b in res["fields"]["bonuses"]], [3, 5])

    def test_item_set_unique_ambiguous_and_not_found(self) -> None:
        conn = _make_item_set_db()
        uniq = ask.ask(conn, "what is in the Netherwind Regalia set?")
        self.assertEqual(uniq["intent"], "item_set")
        self.assertEqual(uniq["status"], "answered")
        self.assertEqual(uniq["entity"]["id"], 210)

        ambig = ask.ask(conn, "what is in the Arcanist Regalia set?")
        self.assertEqual(ambig["intent"], "item_set")
        self.assertEqual(ambig["status"], "ambiguous")
        self.assertEqual(ambig["reason"], "item_set_ambiguous")
        self.assertEqual([c["id"] for c in ambig["candidates"]], [201, 2138])

        miss = ask.ask(conn, "what are the bonuses for set 999999?")
        self.assertEqual(miss["intent"], "item_set")
        self.assertEqual(miss["status"], "not_found")
        self.assertEqual(miss["reason"], "item_set_not_found")

    def test_diff_without_diff_db_is_honest_partial(self) -> None:
        conn = _make_item_set_db()
        res = ask.ask(conn, "what changed between Classic Era and Forever?")
        self.assertEqual(res["intent"], "diff")
        self.assertEqual(res["status"], "partial")
        self.assertEqual(res["fields"]["url"], "/diff")
        self.assertIn("diff_db", res["missing"])

    def test_http_api_and_html_with_diff_db(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            db_path = tmp_path / "client.sqlite"
            diff_path = tmp_path / "diff.sqlite"
            mem = _make_item_set_db()
            disk = sqlite3.connect(str(db_path))
            mem.backup(disk)
            disk.close()
            mem.close()
            _make_diff_db(diff_path)

            srv = make_server(
                db_path,
                tmp_path / "audit.jsonl",
                host="127.0.0.1",
                port=0,
                diff_db=diff_path,
            )
            port = srv.server_address[1]
            t = threading.Thread(target=srv.serve_forever, daemon=True)
            t.start()
            try:
                q1 = urllib.parse.quote("what is in set 201 and what are the bonuses?")
                with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/ask?q={q1}") as r:
                    p1 = json.loads(r.read().decode("utf-8"))
                self.assertEqual(p1["intent"], "item_set")
                self.assertEqual(p1["status"], "answered")
                self.assertIn("Arcanist Regalia", p1["main"])
                self.assertIn("/item-sets/201", p1["body"])

                q2 = urllib.parse.quote("what changed between Classic Era and Forever?")
                with urllib.request.urlopen(f"http://127.0.0.1:{port}/api/v1/ask?q={q2}") as r:
                    p2 = json.loads(r.read().decode("utf-8"))
                self.assertEqual(p2["intent"], "diff")
                self.assertEqual(p2["status"], "answered")
                self.assertIn("/diff", p2["main"])
                self.assertIn("10 only live", p2["body"])

                with urllib.request.urlopen(f"http://127.0.0.1:{port}/ask?q={q1}") as r:
                    h1 = r.read().decode("utf-8")
                self.assertIn('href="/item-sets/201"', h1)

                with urllib.request.urlopen(f"http://127.0.0.1:{port}/ask?q={q2}") as r:
                    h2 = r.read().decode("utf-8")
                self.assertIn('href="/diff"', h2)

                if yaml is not None and jsonschema is not None:
                    spec = yaml.safe_load(
                        (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8")
                    )
                    from test_openapi_contract import validate_schema
                    validate_schema(p1, "AskResult", spec["components"]["schemas"])
                    validate_schema(p2, "AskResult", spec["components"]["schemas"])
            finally:
                srv.shutdown()
                srv.server_close()


if __name__ == "__main__":
    unittest.main()
