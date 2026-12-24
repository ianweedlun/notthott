"""Item-set record icon (MEDIA-NA-DISPOSITION-BRIEF §3 D1-2).

``icon_id`` on ``/api/v1/item-sets/{id}`` is derived from the first member
item (``ItemSet.ItemID_0..16`` order) with ``Item.IconFileDataID > 0``, with
provenance ``derived: client:ItemSet.ItemID_* → client:Item.IconFileDataID``
(never presented as a client per-set icon). ``/item-sets/{id}`` renders an
icon tile from the ``/icons/`` sidecar when a PNG exists and the deliberate
"?" placeholder (no empty-src ``<img>``) otherwise; JS-off safe.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_notthott import make_db  # noqa: E402

from notthott import schema  # noqa: E402
from notthott.server import make_server  # noqa: E402

SLOT_COLS = ", ".join(f"ItemID_{i} INTEGER" for i in range(17))


def make_item_set_db(db: str) -> None:
    make_db(db)
    conn = sqlite3.connect(db)
    try:
        conn.execute(
            "CREATE TABLE ItemSet (ID INTEGER, Name_lang TEXT, SetFlags INTEGER, "
            f"RequiredSkill INTEGER, RequiredSkillRank INTEGER, {SLOT_COLS})"
        )

        def insert_set(sid: int, name: str, ids: list[int]) -> None:
            row = list(ids) + [0] * (17 - len(ids))
            placeholders = ", ".join("?" * 17)
            conn.execute(
                f"INSERT INTO ItemSet VALUES (?,?,?,?,?,{placeholders})",
                (sid, name, 0, 0, 0, *row),
            )

        # Set 1: first member has icon 1111
        insert_set(1, "First Slot Icon Set", [101, 102])
        # Set 2: first two slots have 0 / missing Item row; third slot has icon 2222 (derivation walk)
        insert_set(2, "Walked Slot Icon Set", [103, 999, 104])
        # Set 3: all members have IconFileDataID = 0
        insert_set(3, "Zero Icon Set", [103])
        # Set 4: empty member list
        insert_set(4, "Empty Members Set", [])
        # Set 5: icon 3333 whose PNG is absent from sidecar
        insert_set(5, "Missing Png Set", [105])

        conn.executemany(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (?,?,?,?,?,?)",
            [
                (101, 4, 0, 0, 1, 1111),
                (102, 4, 0, 0, 1, 9999),
                (103, 4, 0, 0, 1, 0),
                (104, 4, 0, 0, 1, 2222),
                (105, 4, 0, 0, 1, 3333),
            ],
        )
        conn.commit()
    finally:
        conn.close()


def add_png(icons_dir: Path, fdid: int) -> None:
    icons_dir.mkdir(parents=True, exist_ok=True)
    (icons_dir / f"{fdid}.png").write_bytes(b"\x89PNG\r\n\x1a\nfixture")


class ItemSetIconSchemaTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_item_set_db(self.db)
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_first_slot_icon_and_provenance(self):
        rec = schema.item_set(self.conn, set_id=1)
        self.assertEqual(rec["fields"]["icon_id"], 1111)
        p = rec["provenance"]["icon_id"]
        self.assertEqual(p["source"], schema.ITEM_SET_ICON_SOURCE)
        self.assertEqual(p["layer"], "derived")
        self.assertEqual(p["status"], "available")
        self.assertEqual(p["build"], "1.60.1.71542")
        self.assertEqual(p["locale"], "enUS")

    def test_derivation_walk_skips_iconless_leading_slots(self):
        rec = schema.item_set(self.conn, set_id=2)
        self.assertEqual(rec["fields"]["icon_id"], 2222)
        self.assertEqual(rec["provenance"]["icon_id"]["status"], "available")

    def test_no_member_icon_is_null_not_zero(self):
        for sid in (3, 4):
            rec = schema.item_set(self.conn, set_id=sid)
            self.assertIsNone(rec["fields"]["icon_id"])
            p = rec["provenance"]["icon_id"]
            self.assertEqual(p["source"], schema.ITEM_SET_ICON_SOURCE)
            self.assertEqual(p["layer"], "derived")
            self.assertEqual(p["status"], "not_available")
            self.assertNotIn("icon_id", rec["missing"])


class ItemSetIconPageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.db = str(self.root / "export.sqlite")
        make_item_set_db(self.db)
        self.icons = self.root / "icons"
        add_png(self.icons, 1111)
        add_png(self.icons, 2222)
        self.audit = str(self.root / "corrections.jsonl")
        self.log = str(self.root / "access.jsonl")
        self.httpd = make_server(
            self.db,
            self.audit,
            "127.0.0.1",
            0,
            log_path=self.log,
            icons_dir=str(self.icons),
        )
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.tmp.cleanup()

    def _get(self, path: str) -> tuple[int, str]:
        with urllib.request.urlopen(f"http://127.0.0.1:{self.port}{path}", timeout=5) as r:
            return r.status, r.read().decode("utf-8")

    def test_derived_icon_page_and_api_parity(self):
        for sid, expected_fdid in ((1, 1111), (2, 2222)):
            _, api_raw = self._get(f"/api/v1/item-sets/{sid}")
            api = json.loads(api_raw)
            self.assertEqual(api["fields"]["icon_id"], expected_fdid)

            status, html = self._get(f"/item-sets/{sid}")
            self.assertEqual(status, 200)
            self.assertIn('data-icon-state="image"', html)
            self.assertIn(f'<img src="/icons/{expected_fdid}.png" alt="">', html)
            self.assertIn("derived: member item icon", html)
            self.assertIn("derived: client:ItemSet.ItemID_*", html)

    def test_placeholder_when_no_member_icon_or_missing_png(self):
        for sid in (3, 4, 5):
            status, html = self._get(f"/item-sets/{sid}")
            self.assertEqual(status, 200)
            self.assertIn('data-icon-state="placeholder"', html)
            self.assertNotIn('src=""', html)
            self.assertNotIn("<img ", html)
            self.assertIn('<span class="noicon">?</span>', html)


if __name__ == "__main__":
    unittest.main()
