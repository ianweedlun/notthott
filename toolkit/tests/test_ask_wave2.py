"""Tests for ask-intent wave 2: named_rank resolution + item.sources drop intent.

Synthetic fixtures only — no real game or world data.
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

TOOLKIT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(TOOLKIT))

from notthott import ask, schema, server  # noqa: E402
from tests.test_held_drop_sources import _make_item_client_db, _make_oracle_v13_db  # noqa: E402
from tests.test_notthott import make_db  # noqa: E402


def _make_wave2_client_db(path: Path) -> None:
    _make_item_client_db(path)
    conn = sqlite3.connect(path)
    with conn:
        # Synthetic spells for named_rank tests
        spells = [
            (116, "Frostbolt", "Rank 1", "Launches a bolt of frost (R1)."),
            (205, "Frostbolt", "Rank 2", "Launches a bolt of frost (R2)."),
            (6949, "Weak Frostbolt", "Rank 1", "Weak frostbolt."),
            (642, "Divine Shield", "Rank 1", "Shield R1a."),
            (659, "Divine Shield", "Rank 1", "Shield R1b."),
            (1020, "Divine Shield", "Rank 2", "Shield R2."),
            (1866, "Holy Strike", "Rank 3", "Holy strike R3."),
            (759, "Conjure Mana Agate", "", "Conjures a Mana Agate."),
        ]
        for sid, name, subtext, desc in spells:
            conn.execute("INSERT OR IGNORE INTO SpellName (ID, Name_lang) VALUES (?, ?)", (sid, name))
            conn.execute(
                "INSERT OR IGNORE INTO Spell (ID, NameSubtext_lang, Description_lang, AuraDescription_lang) "
                "VALUES (?, ?, ?, '')",
                (sid, subtext, desc),
            )
        # Ambiguous Linen Cloth pair + empty-drop Thunderfury
        for iid, name in (
            (2589, "Linen Cloth"),
            (2996, "Bolt of Linen Cloth"),
            (19019, "Thunderfury, Blessed Blade of the Windseeker"),
        ):
            conn.execute(
                "INSERT OR IGNORE INTO Item (ID, ClassID, SubclassID, Material, IconFileDataID, InventoryType) "
                "VALUES (?, 7, 5, 1, 132889, 0)",
                (iid,),
            )
            conn.execute(
                "INSERT OR IGNORE INTO ItemSparse (ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, OverallQualityID, InventoryType) "
                "VALUES (?, ?, '', 5, 0, 1, 0)",
                (iid, name),
            )
    conn.close()


class NamedRankTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.db_path = Path(self.tmp.name) / "client.sqlite"
        _make_wave2_client_db(self.db_path)
        self.conn = schema.connect(str(self.db_path))

    def tearDown(self) -> None:
        self.conn.close()
        self.tmp.cleanup()

    def test_named_rank_phrasings_resolve_exact_spell(self) -> None:
        cases = [
            ("What does Holy Strike rank 3 do?", 1866),
            ("divine shield rank 2", 1020),
            ("Frostbolt R2", 205),
            ("What does Frostbolt (Rank 2) do?", 205),
            ("rank 2 Frostbolt", 205),
        ]
        for query, expected_id in cases:
            res = ask.ask(self.conn, query)
            self.assertEqual(res["status"], "answered", query)
            self.assertEqual(res["intent"], "spell.fact", query)
            self.assertEqual(res["entity"]["id"], expected_id, query)

    def test_unknown_rank_returns_not_found_without_guessing(self) -> None:
        for query in ("What does Frostbolt rank 99 do?", "What does Conjure Mana Agate rank 2 do?"):
            res = ask.ask(self.conn, query)
            self.assertEqual(res["status"], "not_found", query)
            self.assertEqual(res["intent"], "spell.fact", query)
            self.assertEqual(res["reason"], "spell_not_found", query)

    def test_duplicate_rank_stays_ambiguous_and_name_only_stays_ambiguous(self) -> None:
        res_dup = ask.ask(self.conn, "divine shield rank 1")
        self.assertEqual(res_dup["status"], "ambiguous")
        self.assertEqual([c["id"] for c in res_dup["candidates"]], [642, 659])

        res_name = ask.ask(self.conn, "What does Frostbolt do?")
        self.assertEqual(res_name["status"], "ambiguous")
        self.assertEqual([c["id"] for c in res_name["candidates"]], [116, 205, 6949])

    def test_compare_named_ranks(self) -> None:
        res = ask.ask(self.conn, "Compare Frostbolt rank 1 and rank 2.")
        self.assertEqual(res["status"], "answered")
        self.assertEqual(res["intent"], "compare.spells")
        self.assertEqual([e["id"] for e in res["entities"]], [116, 205])

    def test_trainer_question_does_not_return_spell_description(self) -> None:
        res = ask.ask(self.conn, "Who teaches Divine Shield rank 2?")
        self.assertNotEqual(res["status"], "answered")


class ItemDropSourcesTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.db_path = Path(self.tmp.name) / "client.sqlite"
        self.oracle_path = Path(self.tmp.name) / "oracle.sqlite"
        _make_wave2_client_db(self.db_path)
        _make_oracle_v13_db(self.oracle_path)
        self.conn = schema.connect(str(self.db_path))
        self.oconn = sqlite3.connect(f"file:{self.oracle_path}?mode=ro", uri=True)
        self.oconn.row_factory = sqlite3.Row

    def tearDown(self) -> None:
        self.conn.close()
        self.oconn.close()
        self.tmp.cleanup()

    def test_drop_source_answered_with_layer_pins(self) -> None:
        res = ask.ask(self.conn, "where does Synthetic Drop Blade drop?", oracle_conn=self.oconn)
        self.assertEqual(res["intent"], "item.sources")
        self.assertEqual(res["status"], "answered")
        self.assertEqual(res["entity"]["id"], 101)
        self.assertGreaterEqual(res["fields"]["designed_count"], 1)
        self.assertGreaterEqual(res["fields"]["recorded_rows"], 1)
        view = res["view"]
        self.assertEqual(view["kind"], "item_sources")
        self.assertEqual(view["layers"]["world:polestar"], "available")
        self.assertEqual(view["layers"]["world:eglink"], "available")

    def test_empty_item_uses_honest_not_a_claim_copy(self) -> None:
        payload = server._ask_view(self.conn, "what drops item 19019?", oracle_conn=self.oconn)
        self.assertEqual(payload["intent"], "item.sources")
        self.assertEqual(payload["status"], "partial")
        self.assertEqual(payload["reason"], "drop_sources_not_recorded")
        self.assertIn("not a claim", payload["body"].lower())
        self.assertIn("world:polestar", " ".join(payload["trace"]))
        self.assertIn("world:eglink", " ".join(payload["trace"]))

    def test_ambiguous_and_not_found_and_npc_control(self) -> None:
        amb = server._ask_view(self.conn, "Where does Linen Cloth drop?", oracle_conn=self.oconn)
        self.assertEqual(amb["intent"], "item.sources")
        self.assertEqual(amb["status"], "ambiguous")
        self.assertIsNone(amb["view"])
        self.assertEqual([c["id"] for c in amb["candidates"]], [2589, 2996])

        miss = server._ask_view(self.conn, "where does Zzyths Renderpod drop?", oracle_conn=self.oconn)
        self.assertEqual(miss["intent"], "item.sources")
        self.assertEqual(miss["status"], "not_found")
        self.assertIsNone(miss["view"])

        npc_ctrl = server._ask_view(self.conn, "what does Jitters drop?", oracle_conn=self.oconn)
        self.assertNotEqual(npc_ctrl["intent"], "item.sources")

    def test_http_api_and_ssr_page(self) -> None:
        srv = server.make_server(
            str(self.db_path),
            str(Path(self.tmp.name) / "audit.jsonl"),
            host="127.0.0.1",
            port=0,
            oracle_db=str(self.oracle_path),
            rate_limits={"default": 1000, "search": 1000, "ask": 1000},
        )
        port = srv.server_address[1]
        t = threading.Thread(target=srv.serve_forever, daemon=True)
        t.start()
        try:
            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/api/v1/ask?q="
                + urllib.parse.quote("where does item 101 drop?")
            ) as r:
                data = json.loads(r.read().decode("utf-8"))
            self.assertEqual(data["intent"], "item.sources")
            self.assertEqual(data["status"], "answered")
            self.assertEqual(data["view"]["kind"], "item_sources")

            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/ask?q="
                + urllib.parse.quote("where does item 101 drop?")
            ) as r:
                html = r.read().decode("utf-8")
            self.assertIn("Designed drop sources", html)
            self.assertIn("Player-recorded samples", html)
            self.assertIn("<h2>Designed drop sources", html)
            self.assertIn("<h2>Player-recorded samples", html)
            self.assertNotIn("<h3>", html)
            self.assertIn("/items/101#sources", html)
            self.assertFalse(data["view"]["truncated"])
            self.assertNotIn('class="capnote"', html)
            self.assertNotIn("Showing first", html)

            # Truncated item_sources view (item 105: 105 designed + 105 recorded)
            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/api/v1/ask?q="
                + urllib.parse.quote("where does item 105 drop?")
            ) as r:
                d105 = json.loads(r.read().decode("utf-8"))
            self.assertTrue(d105["view"]["truncated"])
            cap105 = d105["view"]["cap"]
            tot105 = d105["view"]["total_matching"]
            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/ask?q="
                + urllib.parse.quote("where does item 105 drop?")
            ) as r:
                html105 = r.read().decode("utf-8")
            self.assertIn(
                f'<div class="capnote">Showing first {cap105} of {tot105:,} — '
                f'full list in <a href="/api/v1/items/105">JSON (/api/v1/items/105)</a>.</div>',
                html105,
            )

            # Combined-zero non-truncated item_sources view (item 19019)
            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/api/v1/ask?q="
                + urllib.parse.quote("where does item 19019 drop?")
            ) as r:
                d19019 = json.loads(r.read().decode("utf-8"))
            self.assertFalse(d19019["view"]["truncated"])
            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/ask?q="
                + urllib.parse.quote("where does item 19019 drop?")
            ) as r:
                html19019 = r.read().decode("utf-8")
            self.assertNotIn('class="capnote"', html19019)
            self.assertNotIn("Showing first", html19019)
        finally:
            srv.shutdown()
            srv.server_close()


if __name__ == "__main__":
    unittest.main()
