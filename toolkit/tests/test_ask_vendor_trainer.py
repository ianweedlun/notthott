"""Tests for vendors.sold_by ask intent, trainers.taught_by ask intent,
<spell> rank N resolution, and vendor search kind (QA-39 YELLOW-1 + QA-41 YELLOW-2).

Uses synthetic client + world + oracle SQLite fixtures (no real export).
"""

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
from notthott.search_merge import KIND_ORDER, merge_search_rows  # noqa: E402
from notthott.server import make_server  # noqa: E402
from test_npc_object_search import make_client_db, make_world_db  # noqa: E402


def _make_oracle_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE oracle_meta (key TEXT PRIMARY KEY, value TEXT);
            INSERT INTO oracle_meta VALUES ('rules_version', '1.4');
            INSERT INTO oracle_meta VALUES ('inputs_json', '{"eglink":{"build":"1.60.1.71542","retrieved_at":"2026-12-22T00:00:00Z"},"annot":{"build":"1.60.1.71542"}}');
            INSERT INTO oracle_meta VALUES ('surface_states_json', '{"vendors": "available", "trainers_eg": "available", "trainers_annot": "available"}');
            INSERT INTO oracle_meta VALUES ('meta_counters_json', '{"vendor_distinct_items": 1, "vendor_key5_matches": 1, "vendor_key5_total": 1}');

            CREATE TABLE oracle_vendors (
                npc_id INTEGER PRIMARY KEY,
                name_oracle TEXT,
                visits INTEGER,
                sources_players INTEGER
            );
            INSERT INTO oracle_vendors VALUES (66, 'Tharynn Bouden', 10, 5);
            INSERT INTO oracle_vendors VALUES (1286, 'Edna Mullby', 4, 2);

            CREATE TABLE oracle_vendor_stock (
                npc_id INTEGER,
                item_id INTEGER,
                stack INTEGER,
                costs_json TEXT,
                entry_sources INTEGER,
                client_buy_price INTEGER,
                price_key5_match INTEGER
            );
            INSERT INTO oracle_vendor_stock VALUES (66, 2320, 1, '{"5":10}', 3, 10, 1);
            INSERT INTO oracle_vendor_stock VALUES (1286, 2320, 1, '{"6":9}', 2, 10, 1);

            CREATE TABLE oracle_trainers (
                npc_id INTEGER PRIMARY KEY,
                name_oracle TEXT,
                sources_players INTEGER
            );
            INSERT INTO oracle_trainers VALUES (927, 'Brother Wilhelm', 4);

            CREATE TABLE oracle_trainer_services (
                npc_id INTEGER,
                spell_id INTEGER,
                rank_text TEXT,
                level INTEGER,
                skill INTEGER,
                skill_rank INTEGER,
                costs_json TEXT,
                entry_sources INTEGER
            );
            INSERT INTO oracle_trainer_services VALUES (927, 1020, 'Rank 2', 50, 0, 0, '{"6":1000}', 2);

            CREATE TABLE oracle_trainer_annotations (
                kind TEXT,
                key_a INTEGER,
                key_b INTEGER,
                key_c INTEGER,
                payload_json TEXT,
                derivation TEXT,
                label TEXT
            );
            INSERT INTO oracle_trainer_annotations VALUES ('class_spell', 2, 1020, 0, '{"class_name":"Paladin"}', 'cjber', 'Paladin');
            """
        )
        conn.commit()
    finally:
        conn.close()


def _seed_client_vendor_trainer(db_path: str) -> None:
    conn = sqlite3.connect(db_path)
    try:
        cols = {r[1] for r in conn.execute("PRAGMA table_info(ItemSparse)")}
        if "BuyPrice" not in cols:
            conn.execute("ALTER TABLE ItemSparse ADD COLUMN BuyPrice INTEGER DEFAULT 0")
        conn.executescript(
            """
            INSERT OR IGNORE INTO Item (ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID)
            VALUES (2320, 7, 5, 0, 0, 132889);
            INSERT OR IGNORE INTO ItemSparse (ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, OverallQualityID, BuyPrice)
            VALUES (2320, 'Coarse Thread', '', 1, 0, 1, 10);

            INSERT OR IGNORE INTO Spell (ID, NameSubtext_lang, Description_lang, AuraDescription_lang)
            VALUES (1020, 'Rank 2', 'Protects the paladin.', ''),
                   (642, 'Rank 1', 'Protects the paladin.', ''),
                   (205, 'Rank 2', 'Launches a bolt of frost.', '');
            INSERT OR IGNORE INTO SpellName (ID, Name_lang)
            VALUES (1020, 'Divine Shield'),
                   (642, 'Divine Shield'),
                   (205, 'Frostbolt');
            """
        )
        conn.commit()
    finally:
        conn.close()


class VendorTrainerAskAndSearchTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.db = str(root / "client.sqlite")
        make_client_db(self.db)
        _seed_client_vendor_trainer(self.db)
        self.world = str(root / "world.sqlite")
        make_world_db(self.world)
        self.oracle = str(root / "oracle.sqlite")
        _make_oracle_db(self.oracle)
        self.audit = str(root / "corrections.jsonl")
        self.log = str(root / "access.jsonl")
        self.httpd = make_server(
            self.db,
            self.audit,
            "127.0.0.1",
            0,
            log_path=self.log,
            world_db=self.world,
            oracle_db=self.oracle,
        )
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self) -> None:
        self.httpd.shutdown()
        self.httpd.server_close()
        self.tmp.cleanup()

    def _get(self, path: str) -> tuple[int, dict | None, str]:
        with urllib.request.urlopen(f"http://127.0.0.1:{self.port}{path}") as resp:
            body = resp.read().decode("utf-8")
            ctype = resp.headers.get("Content-Type", "")
            data = json.loads(body) if "json" in ctype else None
            return resp.status, data, body

    def test_vendors_sold_by_ask_and_http(self) -> None:
        conn = sqlite3.connect(self.db)
        conn.row_factory = sqlite3.Row
        oconn = sqlite3.connect(self.oracle)
        oconn.row_factory = sqlite3.Row
        try:
            for q in ("who sells coarse thread?", "where do I buy Coarse Thread?", "who sells item 2320?"):
                r = ask.ask(conn, q, oracle_conn=oconn)
                self.assertEqual(r["intent"], "vendors.sold_by", q)
                self.assertEqual(r["status"], "answered", q)
                self.assertEqual(r["entity"]["id"], 2320, q)
                self.assertEqual(r["fields"]["sold_by_count"], 2, q)
                self.assertEqual(r["fields"]["buy_price"], 10, q)
                self.assertEqual(r["provenance"]["sold_by"]["source"], "world:eglink", q)
                self.assertEqual(r["provenance"]["sold_by"]["build"], "1.60.1.71542", q)

            # Unrecorded item -> partial / sold_by_not_recorded
            r_empty = ask.ask(conn, "who sells Worn Shortsword?", oracle_conn=oconn)
            self.assertEqual(r_empty["intent"], "vendors.sold_by")
            self.assertEqual(r_empty["status"], "partial")
            self.assertEqual(r_empty["reason"], "sold_by_not_recorded")

            # Missing item -> not_found
            r_miss = ask.ask(conn, "who sells Zzyths Renderpod?", oracle_conn=oconn)
            self.assertEqual(r_miss["intent"], "vendors.sold_by")
            self.assertEqual(r_miss["status"], "not_found")

            # Unavailable oracle -> clarify
            r_unavail = ask.ask(conn, "who sells coarse thread?", oracle_conn=None)
            self.assertEqual(r_unavail["intent"], "vendors.sold_by")
            self.assertEqual(r_unavail["status"], "clarify")
        finally:
            conn.close()
            oconn.close()

        # HTTP /api/v1/ask and /ask
        status, data, _ = self._get("/api/v1/ask?q=" + urllib.parse.quote("who sells coarse thread?"))
        self.assertEqual(status, 200)
        assert data is not None
        self.assertEqual(data["intent"], "vendors.sold_by")
        self.assertEqual(data["status"], "answered")
        self.assertIn("1.60.1.71542", data["body"])
        self.assertIn("BuyPrice", data["body"])

        status, _, html = self._get("/ask?q=" + urllib.parse.quote("who sells coarse thread?"))
        self.assertEqual(status, 200)
        self.assertIn('href="/vendors/66"', html)
        self.assertIn("Tharynn Bouden", html)

    def test_trainers_taught_by_and_spell_rank(self) -> None:
        conn = sqlite3.connect(self.db)
        conn.row_factory = sqlite3.Row
        oconn = sqlite3.connect(self.oracle)
        oconn.row_factory = sqlite3.Row
        try:
            r = ask.ask(conn, "who teaches Divine Shield rank 2?", oracle_conn=oconn)
            self.assertEqual(r["intent"], "trainers.taught_by")
            self.assertEqual(r["status"], "answered")
            self.assertEqual(r["entity"]["id"], 1020)
            self.assertEqual(r["fields"]["recorded_count"], 1)
            self.assertEqual(r["fields"]["class_count"], 1)

            r_rank = ask.ask(conn, "Frostbolt rank 2", oracle_conn=oconn)
            self.assertEqual(r_rank["intent"], "spell.fact")
            self.assertEqual(r_rank["status"], "answered")
            self.assertEqual(r_rank["entity"]["id"], 205)

            # Nonexistent rank uses wave-2's unified spell_not_found vocabulary
            # (ruling t_2d90a39b OPTION A).
            r_rank_miss = ask.ask(conn, "who teaches Frostbolt rank 99?", oracle_conn=oconn)
            self.assertEqual(r_rank_miss["intent"], "trainers.taught_by")
            self.assertEqual(r_rank_miss["status"], "not_found")
            self.assertEqual(r_rank_miss["reason"], "spell_not_found")
        finally:
            conn.close()
            oconn.close()

        status, _, html = self._get("/ask?q=" + urllib.parse.quote("who teaches Divine Shield rank 2?"))
        self.assertEqual(status, 200)
        self.assertIn('href="/trainers/927"', html)
        self.assertIn("Brother Wilhelm", html)

    def test_vendor_search_kind_and_routes(self) -> None:
        self.assertIn("vendor", KIND_ORDER)
        merged = merge_search_rows(
            npc_candidates=[("Tharynn Bouden", 66)],
            vendor_candidates=[("Tharynn Bouden", 66)],
            query="Tharynn",
            limit=20,
        )
        self.assertEqual(merged, [("npc", 66, "Tharynn Bouden"), ("vendor", 66, "Tharynn Bouden")])

        status, data, _ = self._get("/api/v1/search?q=Tharynn")
        self.assertEqual(status, 200)
        assert data is not None
        vendor_hits = [r for r in data["results"] if r["kind"] == "vendor"]
        self.assertEqual(len(vendor_hits), 1)
        self.assertEqual(vendor_hits[0]["id"], 66)
        self.assertEqual(vendor_hits[0]["path"], "/vendors/66")

        status, _, html = self._get("/search?q=Tharynn")
        self.assertEqual(status, 200)
        self.assertIn('href="/vendors/66"', html)
        self.assertIn('data-f="vendor"', html)

    def test_not_found_echoes_actual_term(self) -> None:
        for q, intent, reason in (
            ("who sells Zzyths Renderpod?", "vendors.sold_by", "item_not_found"),
            ("who teaches Frobnicate rank 2?", "trainers.taught_by", "spell_not_found"),
        ):
            status, data, _ = self._get("/api/v1/ask?q=" + urllib.parse.quote(q))
            self.assertEqual(status, 200, q)
            assert data is not None
            self.assertEqual(data["intent"], intent, q)
            self.assertEqual(data["status"], "not_found", q)
            self.assertEqual(data["reason"], reason, q)
            self.assertIn(f'matched "{q}"', data["body"], q)
            self.assertNotIn('matched ""', data["body"], q)
            status, _, html = self._get("/ask?q=" + urllib.parse.quote(q))
            self.assertEqual(status, 200, q)
            self.assertIn(f"matched &quot;{q}&quot;", html, q)
            self.assertNotIn("matched &quot;&quot;", html, q)

    def test_omnibar_copy_and_chips_list_vendor_trainer(self) -> None:
        import re

        for path in ("/", "/search"):
            status, _, html = self._get(path)
            self.assertEqual(status, 200, path)
            match = re.search(r"Search covers[^<]*", html)
            self.assertIsNotNone(match, path)
            assert match is not None
            copy = match.group(0)
            self.assertIn("vendors", copy, path)
            self.assertIn("trainers", copy, path)
        # JS-off visible example chips: vendor/trainer questions on / and /ask,
        # vendor/trainer names on /search.
        for path in ("/", "/ask"):
            status, _, html = self._get(path)
            self.assertEqual(status, 200, path)
            self.assertIn('data-q="who sells coarse thread?"', html, path)
            self.assertIn('data-q="who teaches Frostbolt rank 1?"', html, path)
            self.assertIn("who sells coarse thread?", html, path)
            self.assertIn("who teaches Frostbolt rank 1?", html, path)
        status, _, html = self._get("/search")
        self.assertEqual(status, 200)
        self.assertIn('data-q="Tharynn Bouden"', html)
        self.assertIn('data-q="Brother Wilhelm"', html)


if __name__ == "__main__":
    unittest.main()
