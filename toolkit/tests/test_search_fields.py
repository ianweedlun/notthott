"""Search hits carry display fields: item quality/icon and spell icon.

`/api/v1/search` used to return only {kind, id, name}, so the site fetched a
detail record for every result just to color it by quality and draw its icon.
These tests pin the inline `quality_id`/`icon_id` fields, their null semantics
(unknown, not applicable, and the export's 0 "no icon" sentinel), and that the
ranking/cap payload is otherwise unchanged.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402

from notthott import schema  # noqa: E402
from notthott.server import (  # noqa: E402
    _search_row_fields,
    _search_rows,
    _search_total,
    make_server,
)


def add_spell_misc(db: str, rows: list[tuple[int, int]]) -> None:
    """Create the export's SpellMisc icon table on a test export.

    The fixture export from ``make_db`` is a slim one; the real export carries
    SpellMisc (one distinct SpellIconFileDataID per spell, with a few extra
    DifficultyID rows). Keep the columns the search join reads.
    """
    conn = sqlite3.connect(db)
    conn.execute(
        "CREATE TABLE IF NOT EXISTS SpellMisc(ID INTEGER, DifficultyID INTEGER, "
        "SpellIconFileDataID INTEGER, SpellID INTEGER)"
    )
    conn.executemany(
        "INSERT INTO SpellMisc(DifficultyID, SpellIconFileDataID, SpellID) VALUES (0, ?, ?)",
        rows,
    )
    conn.commit()
    conn.close()


def add_item(db: str, ident: int, icon: int, name: str | None, quality: int | None) -> None:
    conn = sqlite3.connect(db)
    conn.execute(
        "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
        "VALUES (?, 1, 1, 1, 1, ?)",
        (ident, icon),
    )
    if name is not None:
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, "
            "RequiredLevel, OverallQualityID, InventoryType) VALUES (?, ?, '', 1, 1, ?, 1)",
            (ident, name, quality),
        )
    conn.commit()
    conn.close()


class SearchHitFieldTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        # 25 = Worn Shortsword (quality 1, icon 135274); 17 has no sparse row.
        add_item(self.db, 77, 4242, None, None)  # no sparse row at all
        add_item(self.db, 78, 0, "Iconless Blade", 3)  # icon 0 sentinel
        add_item(self.db, 79, 5555, "Common Rock", 0)  # quality 0 is real
        add_spell_misc(self.db, [(12345, 2)])
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def _by_id(self, rows: list[dict]) -> dict[tuple[str, int], dict]:
        return {(row["kind"], row["id"]): row for row in rows}

    def test_item_hit_carries_quality_and_icon(self):
        rows = _search_row_fields(self.conn, [("item", 25, "Worn Shortsword")])
        self.assertEqual(
            rows,
            [
                {
                    "kind": "item",
                    "id": 25,
                    "name": "Worn Shortsword",
                    "path": "/items/25",
                    "quality_id": 1,
                    "icon_id": 135274,
                }
            ],
        )

    def test_quality_is_null_when_item_has_no_sparse_row(self):
        rows = self._by_id(_search_row_fields(self.conn, [("item", 77, None)]))
        self.assertIsNone(rows[("item", 77)]["quality_id"])
        # The icon comes from Item, so it survives a missing sparse row.
        self.assertEqual(rows[("item", 77)]["icon_id"], 4242)

    def test_zero_icon_is_reported_as_null_not_a_fake_file_id(self):
        rows = self._by_id(
            _search_row_fields(self.conn, [("item", 78, "Iconless Blade"), ("item", 17, None)])
        )
        self.assertIsNone(rows[("item", 78)]["icon_id"])
        self.assertEqual(rows[("item", 78)]["quality_id"], 3)
        self.assertIsNone(rows[("item", 17)]["icon_id"])

    def test_quality_zero_is_reported_as_zero(self):
        # Quality 0 (Poor) is a real quality; only a missing sparse row is null.
        rows = self._by_id(_search_row_fields(self.conn, [("item", 79, "Common Rock")]))
        self.assertEqual(rows[("item", 79)]["quality_id"], 0)

    def test_spell_hit_carries_icon_from_spellmisc(self):
        # The export has no SpellIcon table; SpellMisc.SpellIconFileDataID is
        # the join, and quality is not an item concept so it stays null.
        rows = _search_row_fields(self.conn, [("spell", 2, "Spark")])
        self.assertEqual(
            rows,
            [
                {
                    "kind": "spell",
                    "id": 2,
                    "name": "Spark",
                    "path": "/spells/2",
                    "quality_id": None,
                    "icon_id": 12345,
                }
            ],
        )

    def test_spell_without_spellmisc_row_has_null_icon(self):
        rows = self._by_id(_search_row_fields(self.conn, [("spell", 1, "Word of Recall (OLD)")]))
        self.assertIsNone(rows[("spell", 1)]["icon_id"])
        self.assertIsNone(rows[("spell", 1)]["quality_id"])

    def test_spell_icon_zero_is_null(self):
        add_spell_misc(self.db, [(0, 3)])
        rows = self._by_id(_search_row_fields(self.conn, [("spell", 3, "Test Null")]))
        self.assertIsNone(rows[("spell", 3)]["icon_id"])

    def test_row_order_and_count_are_preserved(self):
        source = _search_rows(self.conn, "bolt", 8)
        hits = _search_row_fields(self.conn, source)
        self.assertEqual(
            [(hit["kind"], hit["id"], hit["name"]) for hit in hits],
            [(kind, ident, name) for kind, ident, name in source],
        )

    def test_unknown_item_id_degrades_to_nulls(self):
        rows = _search_row_fields(self.conn, [("item", 999999, None)])
        self.assertEqual(rows[0]["quality_id"], None)
        self.assertEqual(rows[0]["icon_id"], None)

    def test_search_total_counts_every_match_before_the_cap(self):
        # Items + spells, distinct entities, name substring or exact ID.
        self.assertEqual(_search_total(self.conn, "Test"), 2)  # Test Sword + Test Null
        self.assertEqual(_search_total(self.conn, "17"), 1)  # item by ID, no sparse row
        self.assertEqual(_search_total(self.conn, "sword"), 2)  # Worn Shortsword + Test Sword
        self.assertEqual(_search_total(self.conn, "zzzz"), 0)
        self.assertEqual(_search_total(self.conn, "  "), 0)


class SlimExportSpellIconTests(unittest.TestCase):
    """A slim export without SpellMisc must not fail the search route."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_spell_icon_is_null_without_spellmisc_table(self):
        present = self.conn.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'SpellMisc'"
        ).fetchone()
        self.assertIsNone(present)
        rows = _search_row_fields(self.conn, [("spell", 2, "Spark"), ("item", 25, "Worn Shortsword")])
        self.assertIsNone(rows[0]["icon_id"])
        self.assertEqual(rows[1]["icon_id"], 135274)


class SearchRouteFieldTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        add_spell_misc(self.db, [(12345, 2)])
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.httpd = make_server(self.db, self.audit, "127.0.0.1", 0)
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)
        self.tmp.cleanup()

    def _get(self, path: str) -> tuple[int, dict]:
        url = f"http://127.0.0.1:{self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, json.loads(resp.read().decode())
        except urllib.error.HTTPError as exc:
            body = json.loads(exc.read().decode())
            exc.close()
            return exc.code, body

    def test_search_rows_include_quality_and_icon(self):
        status, data = self._get("/api/v1/search?q=Worn")
        self.assertEqual(status, 200)
        row = next(r for r in data["results"] if r["kind"] == "item" and r["id"] == 25)
        self.assertEqual(row["quality_id"], 1)
        self.assertEqual(row["icon_id"], 135274)
        self.assertTrue(
            all(set(r) == {"kind", "id", "name", "path", "quality_id", "icon_id"} for r in data["results"])
        )

    def test_spell_search_row_includes_icon(self):
        status, data = self._get("/api/v1/search?q=Spark")
        self.assertEqual(status, 200)
        row = next(r for r in data["results"] if r["kind"] == "spell" and r["id"] == 2)
        self.assertEqual(row["icon_id"], 12345)
        self.assertIsNone(row["quality_id"])

    def test_fields_do_not_change_ranking_or_count(self):
        conn = schema.connect(self.db)
        try:
            expected = _search_rows(conn, "s", 4)
        finally:
            conn.close()
        self.assertGreater(len(expected), 1)
        status, data = self._get("/api/v1/search?q=s&limit=4")
        self.assertEqual(status, 200)
        self.assertEqual(data["count"], len(data["results"]))
        self.assertEqual(
            [(r["kind"], r["id"], r["name"]) for r in data["results"]],
            [(kind, ident, name) for kind, ident, name in expected],
        )

    def test_route_reports_uncapped_total_and_capped_flag(self):
        # The fixture has 2 matches for "Test" (Test Sword + Test Null), so a
        # limit of 1 reports one row and says the cap cut the set.
        status, data = self._get("/api/v1/search?q=Test&limit=1")
        self.assertEqual(status, 200)
        self.assertEqual(data["count"], 1)
        self.assertEqual(len(data["results"]), 1)
        self.assertEqual(data["total"], 2)
        self.assertTrue(data["capped"])

        # A complete result set is not capped, and total equals count.
        status, data = self._get("/api/v1/search?q=Worn")
        self.assertEqual(status, 200)
        self.assertEqual(data["count"], 1)
        self.assertEqual(data["total"], 1)
        self.assertFalse(data["capped"])

        # Total is honest beyond the hard 20 row cap.
        self.assertEqual(data["limit"], 20)


if __name__ == "__main__":
    unittest.main()
