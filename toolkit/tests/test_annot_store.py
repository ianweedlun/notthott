"""Unit tests for the shared annot:foreverdb-addon reader (owner ruling R1).

Synthetic miniature annotation store — no real ForeverDB data. Pins the
import_meta provenance fields, the honest-zero mapping (price 0 / drop chance 0
are typed unknown, never 0-claims), the missing-flag state, and the read-only
connection (writes are refused by SQLite URI mode=ro).
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

TOOLKIT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(TOOLKIT))

from notthott import annot_store  # noqa: E402

COMMIT = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
TAG = "v2026.12.22.302"
DATA_HASH = "0c26da723291724e"
RETRIEVED = "2026-12-22T19:46:03.431911+00:00"

META = {
    "layer": annot_store.LAYER,
    "source": annot_store.LAYER,
    "source_commit": COMMIT,
    "release_tag": TAG,
    "data_hash": DATA_HASH,
    "build": "2026-12-22",
    "target_build": "1.60.1.71542",
    "retrieved_at": RETRIEVED,
    "provenance_note": "source not recorded per field",
}

VP_ROWS = {
    "66": {"201": [120, 1, None, None], "202": [0, 1, None, None]},
    "5193": {"5976": [9000, 1, None, None]},
}
VLIM_ROWS = {"66": {"201": [1, 7200]}, "10618": {"13086": [1, 43200]}}
IPRICE_ROWS = {"201": [200, 0], "202": [0, 0], "203": [45, 10]}
DROP_ROWS = {"201": [[288, 0], [289, 7500]]}


def make_annot_store(path: Path) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE "vp" (entity_key TEXT PRIMARY KEY, value_json TEXT NOT NULL);
            CREATE TABLE "vlim" (entity_key TEXT PRIMARY KEY, value_json TEXT NOT NULL);
            CREATE TABLE "iprice" (entity_key TEXT PRIMARY KEY, value_json TEXT NOT NULL);
            CREATE TABLE "drop" (
                entity_key TEXT PRIMARY KEY, value_json TEXT NOT NULL,
                seen_json TEXT, seenr_json TEXT
            );
            CREATE TABLE import_meta (key TEXT PRIMARY KEY, value TEXT);
            """
        )
        for table, rows in (
            ("vp", VP_ROWS),
            ("vlim", VLIM_ROWS),
            ("iprice", IPRICE_ROWS),
        ):
            for key, value in rows.items():
                conn.execute(
                    f'INSERT INTO "{table}" (entity_key, value_json) VALUES (?, ?)',
                    (key, json.dumps(value)),
                )
        for key, links in DROP_ROWS.items():
            conn.execute(
                'INSERT INTO "drop" (entity_key, value_json, seen_json, seenr_json) '
                "VALUES (?, ?, ?, ?)",
                (
                    key,
                    json.dumps(links),
                    json.dumps({"288": 12}) if key == "201" else None,
                    json.dumps({"288": 3}) if key == "201" else None,
                ),
            )
        conn.executemany(
            "INSERT INTO import_meta (key, value) VALUES (?, ?)", list(META.items())
        )
        conn.commit()
    finally:
        conn.close()


class AnnotStoreUnitTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.db = Path(self.tmp.name) / "annot-store.sqlite"
        make_annot_store(self.db)

    def _open(self) -> sqlite3.Connection:
        conn = annot_store.open_store(self.db)
        self.assertIsNotNone(conn)
        assert conn is not None
        self.addCleanup(conn.close)
        return conn

    def test_provenance_pins_from_import_meta(self):
        prov = annot_store.provenance(self._open())
        self.assertEqual(
            prov,
            {
                "name": "annot:foreverdb-addon",
                "source_commit": COMMIT,
                "release_tag": TAG,
                "source_build": "1.60.1.71542",
                "retrieved_at": RETRIEVED,
                "data_hash": DATA_HASH,
                "honesty": "server-derived + recorded; source not recorded per field",
                "provenance_note": "source not recorded per field",
            },
        )

    def test_honest_zero_price_mapping(self):
        self.assertEqual(
            annot_store.honest_price(0),
            {"state": "unknown", "copper": None, "note": "price 0 = unknown (not free)"},
        )
        self.assertEqual(annot_store.honest_price("0")["state"], "unknown")
        self.assertEqual(annot_store.honest_price(-5)["state"], "unknown")
        self.assertEqual(annot_store.honest_price(None)["state"], "unknown")
        self.assertEqual(
            annot_store.honest_price(120),
            {"state": "recorded", "copper": 120, "note": None},
        )
        # iprice: buy 200 / sell 0 (unknown), and both-zero row
        conn = self._open()
        p201 = annot_store.item_price(conn, 201)
        assert p201 is not None
        self.assertEqual(p201["buy"]["state"], "recorded")
        self.assertEqual(p201["buy"]["copper"], 200)
        self.assertEqual(p201["sell"]["state"], "unknown")
        self.assertIsNone(p201["sell"]["copper"])
        p202 = annot_store.item_price(conn, 202)
        assert p202 is not None
        self.assertEqual(p202["buy"]["state"], "unknown")
        self.assertEqual(p202["sell"]["state"], "unknown")
        self.assertIsNone(annot_store.item_price(conn, 999))

    def test_honest_zero_drop_chance_mapping(self):
        self.assertEqual(
            annot_store.honest_chance(0),
            {
                "state": "unknown",
                "rate_per_10000": None,
                "percent": None,
                "note": "known drop, rate unknown",
            },
        )
        self.assertEqual(annot_store.honest_chance(None)["state"], "unknown")
        c = annot_store.honest_chance(7500)
        self.assertEqual(c["state"], "recorded")
        self.assertEqual(c["rate_per_10000"], 7500)
        self.assertEqual(c["percent"], 75.0)
        self.assertIsNone(c["note"])
        links = annot_store.item_drop_chances(self._open(), 201)
        self.assertEqual(len(links), 2)
        self.assertEqual(links[0]["npc_id"], 288)
        self.assertEqual(links[0]["chance"]["state"], "unknown")
        self.assertIsNone(links[0]["chance"]["rate_per_10000"])
        self.assertEqual(links[0]["seen"], 12)
        self.assertEqual(links[0]["seen_recent"], 3)
        self.assertEqual(links[1]["chance"]["state"], "recorded")
        self.assertEqual(links[1]["chance"]["percent"], 75.0)
        self.assertIsNone(links[1]["seen"])
        self.assertEqual(annot_store.item_drop_chances(self._open(), 999), [])

    def test_missing_flag_honest_state_never_error(self):
        self.assertIsNone(annot_store.open_store(None))
        self.assertIsNone(annot_store.open_store(""))
        self.assertIsNone(annot_store.open_store(Path(self.tmp.name) / "nope.sqlite"))
        self.assertIsNone(annot_store.provenance(None))
        block = annot_store.vendor_annotation(None, 66)
        self.assertEqual(block["availability"], "unavailable")
        self.assertEqual(block["reason"], "annotation_layer_not_configured")
        self.assertIsNone(block["layer"])
        self.assertEqual(block["vp"], [])
        self.assertEqual(block["vlim"], [])
        self.assertEqual(block["counts"]["vp_entries"], 0)
        self.assertEqual(block["counts"]["store_vp_npcs"], 0)
        self.assertEqual(block["not_imported_tables"], ["vend", "fvend", "nsvc"])
        self.assertIn("importer slice", block["not_imported_note"])

        # A sqlite file that is not an annotation store is refused cleanly.
        other = Path(self.tmp.name) / "other.sqlite"
        c = sqlite3.connect(other)
        c.execute("CREATE TABLE t (x INTEGER)")
        c.commit()
        c.close()
        self.assertIsNone(annot_store.open_store(other))

    def test_read_only_connection_rejects_every_write(self):
        conn = self._open()
        with self.assertRaises(sqlite3.OperationalError):
            conn.execute("INSERT INTO vp (entity_key, value_json) VALUES ('1', '{}')")
        with self.assertRaises(sqlite3.OperationalError):
            conn.execute("UPDATE vp SET value_json = '{}' WHERE entity_key = '66'")
        with self.assertRaises(sqlite3.OperationalError):
            conn.execute("DELETE FROM vp WHERE entity_key = '66'")
        with self.assertRaises(sqlite3.OperationalError):
            conn.execute("CREATE TABLE injected (x INTEGER)")
        # Raw rows untouched.
        count = conn.execute("SELECT COUNT(*) FROM vp").fetchone()[0]
        self.assertEqual(count, 2)

    def test_vendor_annotation_fields_and_sql_exact_counts(self):
        conn = self._open()
        block = annot_store.vendor_annotation(conn, 66)
        self.assertEqual(block["availability"], "available")
        self.assertIsNone(block["reason"])
        self.assertEqual(block["layer"]["name"], "annot:foreverdb-addon")
        self.assertEqual(block["layer"]["source_build"], "1.60.1.71542")
        self.assertEqual(block["layer"]["honesty"], annot_store.HONESTY_LINE)
        self.assertEqual(
            [(r["item_id"], r["price"]["state"], r["price"]["copper"]) for r in block["vp"]],
            [(201, "recorded", 120), (202, "unknown", None)],
        )
        self.assertEqual([r["values"] for r in block["vp"]], [[120, 1, None, None], [0, 1, None, None]])
        self.assertEqual(block["vlim"], [{"item_id": 201, "name": None, "values": [1, 7200]}])

        # Independent SQL scan (not through the reader) for exact counts.
        raw = sqlite3.connect(f"file:{self.db}?mode=ro", uri=True)
        self.addCleanup(raw.close)
        vp_total = 0
        vp_items: set[str] = set()
        for (vj,) in raw.execute("SELECT value_json FROM vp").fetchall():
            parsed = json.loads(vj)
            vp_total += len(parsed)
            vp_items.update(parsed.keys())
        vp_vendor = json.loads(
            raw.execute("SELECT value_json FROM vp WHERE entity_key='66'").fetchone()[0]
        )
        vlim_vendor = json.loads(
            raw.execute("SELECT value_json FROM vlim WHERE entity_key='66'").fetchone()[0]
        )
        self.assertEqual(vp_total, 3)
        self.assertEqual(len(vp_items), 3)
        expected = {
            "vp_entries": len(vp_vendor),
            "vp_items": len(vp_vendor),
            "vp_unknown_price_entries": sum(
                1 for val in vp_vendor.values() if val[0] == 0
            ),
            "vlim_entries": len(vlim_vendor),
            "vlim_items": len(vlim_vendor),
            "store_vp_npcs": raw.execute("SELECT COUNT(*) FROM vp").fetchone()[0],
            "store_vp_entries": vp_total,
            "store_vp_items": len(vp_items),
            "store_vlim_npcs": raw.execute("SELECT COUNT(*) FROM vlim").fetchone()[0],
            "store_vlim_entries": len(vlim_vendor)
            + len(
                json.loads(
                    raw.execute("SELECT value_json FROM vlim WHERE entity_key='10618'").fetchone()[0]
                )
            ),
            "store_vlim_items": 2,
        }
        self.assertEqual(block["counts"], expected)
        self.assertEqual(block["counts"]["vp_entries"], 2)
        self.assertEqual(block["counts"]["vp_unknown_price_entries"], 1)
        self.assertEqual(block["counts"]["store_vp_npcs"], 2)
        self.assertEqual(block["counts"]["store_vlim_npcs"], 2)

    def test_empty_vendor_and_not_imported_note(self):
        block = annot_store.vendor_annotation(self._open(), 999)
        self.assertEqual(block["availability"], "empty")
        self.assertIsNone(block["reason"])
        self.assertEqual(block["vp"], [])
        self.assertEqual(block["vlim"], [])
        self.assertEqual(block["layer"]["name"], "annot:foreverdb-addon")
        self.assertEqual(block["counts"]["store_vp_npcs"], 2)
        self.assertEqual(block["not_imported_tables"], ["vend", "fvend", "nsvc"])
        self.assertIn("artifact-excluded", block["not_imported_note"])
        self.assertIn("importer slice", block["not_imported_note"])


if __name__ == "__main__":
    unittest.main()
