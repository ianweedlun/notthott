"""Search relevance ranking: exact beats prefix beats substring, ID-stable within a tier.

The default LIKE path used to order candidates by ID before its per-type cap, so
lower-ID substring matches could crowd an exact or prefix match out of the cap.
These tests pin the tiering at the shared merge helper and at the server route.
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
from notthott.search_merge import merge_search_rows  # noqa: E402
from notthott.server import _search_rows, make_server  # noqa: E402


def add_items(db: str, rows: list[tuple[int, str]]) -> None:
    conn = sqlite3.connect(db)
    conn.executemany(
        "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
        "VALUES (?, 1, 1, 1, 1, 1)",
        [(ident,) for ident, _name in rows],
    )
    conn.executemany(
        "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
        "OverallQualityID, InventoryType) VALUES (?, ?, '', 1, 1, 1, 1)",
        rows,
    )
    conn.commit()
    conn.close()


class MergeTieringTests(unittest.TestCase):
    def test_exact_beats_prefix_beats_substring(self):
        rows = merge_search_rows(
            [("Firebolt", 1), ("Bolts", 2), ("Bolt", 5), ("Bolt Action", 3)],
            [],
            "bolt",
            10,
        )
        # Exact (5) first, then the two prefix matches in ID order, then substring.
        self.assertEqual([r[1] for r in rows], [5, 2, 3, 1])
        self.assertEqual([r[0] for r in rows], ["item"] * 4)

    def test_tiering_is_case_insensitive(self):
        rows = merge_search_rows([("BOLT", 9), ("Boltwork", 1)], [], "bolt", 10)
        self.assertEqual([r[1] for r in rows], [9, 1])

    def test_prefix_order_is_stable_by_id(self):
        rows = merge_search_rows([("Bolt b", 8), ("Bolt a", 3)], [], "bolt", 10)
        self.assertEqual([r[1] for r in rows], [3, 8])

    def test_items_first_across_tiers(self):
        # D1 option C: a prefix item outranks an exact-name spell — users
        # typing a name overwhelmingly want the item (Wowhead behavior).
        rows = merge_search_rows(
            [("Bolted Blade", 900)], [("Bolt", 1), ("Bolted", 2)],
            "bolt", 10,
        )
        self.assertEqual([(r[0], r[1]) for r in rows],
                         [("item", 900), ("spell", 1), ("spell", 2)])

    def test_deprecated_names_demote_within_tier(self):
        # The real record outranks its DEPRECATED clone despite the higher ID.
        rows = merge_search_rows(
            [("Bolt DEPRECATED", 1), ("Bolt, Real One", 900)], [],
            "bolt", 10,
        )
        self.assertEqual([(r[0], r[1]) for r in rows],
                         [("item", 900), ("item", 1)])

    def test_exact_id_beats_kind_priority(self):
        # A pure-ID query means the user wants that entity, whatever kind.
        rows = merge_search_rows(
            [("87 Talisman", 5)], [("Windwalk", 87)],
            "87", 10,
        )
        self.assertEqual(rows[0], ("spell", 87, "Windwalk"))


class SearchRowTieringTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        add_items(
            self.db,
            [
                (5, "Bolt"),
                (2, "Bolts"),
                (3, "Bolt Action"),
                (1, "Firebolt"),
                (4, "Blast"),
            ],
        )
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_search_rows_tiers_exact_prefix_substring(self):
        rows = _search_rows(self.conn, "bolt", 8)
        self.assertEqual([ident for _kind, ident, _name in rows], [5, 2, 3, 1])

    def test_search_rows_tiering_is_case_insensitive(self):
        rows = _search_rows(self.conn, "BOLT", 8)
        self.assertEqual([ident for _kind, ident, _name in rows], [5, 2, 3, 1])


class SearchCapTieringTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        # Ten lower-ID substring matches plus one high-ID exact match: the exact
        # match must survive the per-type cap and rank first.
        add_items(self.db, [(100 + i, f"Firebolt {i:02d}") for i in range(10)])
        add_items(self.db, [(999, "Bolt")])
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_exact_match_survives_cap_over_lower_id_substrings(self):
        rows = _search_rows(self.conn, "bolt", 4)
        self.assertEqual(rows[0][1], 999)
        self.assertEqual(rows[0][2], "Bolt")
        self.assertEqual(len(rows), 4)


class SearchServerTieringTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        add_items(
            self.db,
            [
                (5, "Bolt"),
                (2, "Bolts"),
                (3, "Bolt Action"),
                (1, "Firebolt"),
            ],
        )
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

    def test_search_route_tiers_results(self):
        status, data = self._get("/api/v1/search?q=bolt&limit=8")
        self.assertEqual(status, 200)
        self.assertEqual(
            [(r["kind"], r["id"]) for r in data["results"]],
            [("item", 5), ("item", 2), ("item", 3), ("item", 1)],
        )


if __name__ == "__main__":
    unittest.main()
