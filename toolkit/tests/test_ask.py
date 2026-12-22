"""Tests for the deterministic ask-engine spike scaffold (synthetic fixture)."""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from test_notthott import make_db  # noqa: E402

from notthott import ask, schema  # noqa: E402


class AskEngineTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_item_by_id_and_field(self):
        result = ask.ask(self.conn, "What is the item level of item 25?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "item.fact")
        self.assertEqual(result["entity"]["id"], 25)
        self.assertEqual(result["fields"]["item_level"], 2)
        self.assertEqual(result["missing"], [])

    def test_item_by_name_and_field(self):
        result = ask.ask(self.conn, "What is the item level of Worn Shortsword?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"]["id"], 25)
        self.assertEqual(result["fields"]["item_level"], 2)

    def test_spell_do(self):
        result = ask.ask(self.conn, "What does spell 2 do?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "spell.fact")
        self.assertEqual(result["fields"]["description"], "Desc")
        self.assertEqual(result["fields"]["aura_description"], "Aura")

    def test_spell_missing_text_is_partial(self):
        result = ask.ask(self.conn, "What does spell 3 do?")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(result["entity"]["id"], 3)
        self.assertEqual(set(result["missing"]), {"description", "aura_description"})

    def test_spell_about_missing_text_is_partial(self):
        result = ask.ask(self.conn, "Tell me about spell 3.")
        self.assertEqual(result["status"], "partial")
        self.assertEqual(set(result["missing"]), {"subtext", "description", "aura_description"})

    def test_compare_items(self):
        result = ask.ask(self.conn, "Compare item 18 and item 25.")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "compare.items")
        self.assertEqual([entity["id"] for entity in result["entities"]], [18, 25])
        self.assertEqual(result["comparison"][0]["name"], "Test Sword")
        self.assertEqual(result["comparison"][1]["item_level"], 2)

    def test_compare_with_missing_field_is_partial(self):
        result = ask.ask(self.conn, "Compare item 17 and item 25.")
        self.assertEqual(result["status"], "partial")
        self.assertIn("name", result["missing"])
        self.assertIn("item_level", result["missing"])

    def test_not_found(self):
        result = ask.ask(self.conn, "What is item 999?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "item_999_not_found")

    def test_ambiguous_name_returns_candidates(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (26, 2, 7, 1, 21, 1)"
        )
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES (26, 'Worn Shortsword', '', 3, 1, 1, 21)"
        )
        conn.commit()
        conn.close()

        result = ask.ask(self.conn, "What is the item level of Worn Shortsword?")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual({candidate["id"] for candidate in result["candidates"]}, {25, 26})

    def test_empty_text_all_is_partial(self):
        from notthott.ask import _status

        rec = {"fields": {"name": "X", "subtext": "", "description": "", "aura_description": ""}}
        fields = ("name", "subtext", "description", "aura_description")
        text_fields = ("subtext", "description", "aura_description")
        self.assertEqual(_status(rec, fields, [], text_fields), "partial")
        rec["fields"]["description"] = "Text"
        self.assertEqual(_status(rec, fields, [], text_fields), "answered")

    def test_cli_ask_json(self):
        from notthott.cli import main

        # The CLI opens its own connection; use the same fixture path.
        import io
        from contextlib import redirect_stdout

        buffer = io.StringIO()
        with redirect_stdout(buffer):
            rc = main(["ask", "--db", self.db, "What is the item level of item 25?"])
        self.assertEqual(rc, 0)
        payload = json.loads(buffer.getvalue())
        self.assertEqual(payload["status"], "answered")
        self.assertEqual(payload["fields"]["item_level"], 2)


if __name__ == "__main__":
    unittest.main()