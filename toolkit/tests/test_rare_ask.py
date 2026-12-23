"""Rare Slice 4 tests: the deterministic `npc.rare` ask intent.

Synthetic fixtures only: invented zone/NPC labels, IDs and counts.
No world-layer text values are asserted. The client fixture pins
build 1.60.1.71542 (test_notthott.make_db), so the oracle fixture's
rare_build matches it except in the explicit drift test.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "validation"))

from test_notthott import make_db  # noqa: E402
from notthott import ask, schema  # noqa: E402
from notthott.server import make_server  # noqa: E402
import run_ask_eval  # noqa: E402

BUILD = "1.60.1.71542"
COMMIT = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"


def make_rare_dbs(directory: str, *, rare_build: str = BUILD,
                  many: bool = False) -> tuple[str, str]:
    client_path = str(Path(directory) / "export.sqlite")
    oracle_path = str(Path(directory) / "oracle.sqlite")
    make_db(client_path)
    conn = sqlite3.connect(client_path)
    conn.execute(
        "CREATE TABLE AreaTable(ID INTEGER, ZoneName TEXT, AreaName_lang TEXT, "
        "ContinentID INTEGER, ParentAreaID INTEGER, AreaBit INTEGER, "
        "FactionGroupMask INTEGER, Flags_1 INTEGER)")
    conn.execute("CREATE TABLE UiMapAssignment(AreaID INTEGER)")
    areas = [
        (12, "Testwood", "Testwood", 0, 0, 10, 0, 0),
        (13, "Testwood", "Testwood", 0, 0, 11, 0, 0),  # duplicate name
        (44, "Testridge", "Testridge", 0, 0, 12, 0, 0),
        (99, "Testzero", "Testzero", 0, 0, 13, 0, 0),
        (55, "Twinpeaks", "Twin Peaks", 0, 0, 14, 0, 0),
        (56, "Twinpeaks", "Twin Peaks", 0, 0, 15, 0, 0),
    ]
    conn.executemany("INSERT INTO AreaTable VALUES (?,?,?,?,?,?,?,?)", areas)
    conn.execute("INSERT INTO UiMapAssignment VALUES (12)")
    conn.commit()
    conn.close()

    oracle = sqlite3.connect(oracle_path)
    oracle.executescript(
        """
        CREATE TABLE oracle_meta(key TEXT PRIMARY KEY, value TEXT);
        CREATE TABLE npcs(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER,
                          rare_status TEXT, rare_src TEXT, rare_build TEXT,
                          spawns TEXT, spawn_count INTEGER, spawn_src TEXT,
                          level_min INTEGER, level_max INTEGER);
        """)
    oracle.execute("INSERT INTO oracle_meta VALUES ('rare_source_commit', ?)",
                   (COMMIT,))
    rows = [
        (9001, "Synthetic Rare One", 12, "listed",
         json.dumps({"12": [[1.0, 2.0], [3.0, 4.0]]}), 2, "world:questie", 10, 12),
        (9002, "Synthetic Rare Two", 12, "listed",
         json.dumps({}), 0, None, 20, 22),
        (9003, "Synthetic Rare Three", 12, "listed",
         json.dumps([{"map": 0, "x": 1.0, "y": 2.0}]), 1, "world:polestar", 30, 32),
        (9004, "Synthetic Plain Four", 12, "not_listed",
         json.dumps({"12": [[1.0, 2.0]]}), 1, "world:questie", 10, 12),
        (9005, "Synthetic Zero Five", 99, "not_listed", None, 0, None, 5, 6),
        (9101, "Synthetic Ridge Six", 44, "listed",
         json.dumps({"44": [[1.0, 2.0]]}), 1, "world:questie", 15, 17),
    ]
    if many:
        rows += [(9200 + i, f"Synthetic Many {i}", 44, "listed",
                  json.dumps({"44": [[1.0, 2.0]]}), 1, "world:questie", 15, 17)
                 for i in range(25)]
    oracle.executemany(
        "INSERT INTO npcs VALUES (?,?,?,?, 'community:foreverdb', ?, ?, ?, ?, ?, ?)",
        [(r[0], r[1], r[2], r[3], rare_build, r[4], r[5], r[6], r[7], r[8])
         for r in rows])
    oracle.commit()
    oracle.close()
    return client_path, oracle_path


class RareAskIntentTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.oracle_db = make_rare_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.oracle = sqlite3.connect(
            f"file:{self.oracle_db}?mode=ro", uri=True)
        self.oracle.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close()
        self.oracle.close()
        self.tmp.cleanup()

    def _rare(self, query, oracle_conn="default"):
        return ask.ask(self.conn, query,
                       oracle_conn=self.oracle if oracle_conn == "default"
                       else oracle_conn)

    def test_zone_scoped_list_with_split_and_provenance(self):
        result = self._rare("rare mobs in Testwood")
        self.assertEqual(result["intent"], "npc.rare")
        self.assertEqual(result["status"], "answered")
        view = result["view"]
        self.assertEqual(view["kind"], "rare")
        self.assertEqual(view["zone"]["id"], 12)
        self.assertEqual(view["listed"], 3)
        self.assertEqual(view["drawn"], 2)
        self.assertEqual(view["no_spawn"], 1)
        self.assertEqual([r["id"] for r in view["rows"]], [9001, 9002, 9003])
        row = view["rows"][0]
        self.assertEqual(row["href"], "/npcs/9001")
        self.assertEqual(row["spawn_count"], 2)
        self.assertEqual(row["provenance"]["source"], "community:foreverdb")
        self.assertEqual(row["provenance"]["target_build"], BUILD)
        self.assertEqual(row["provenance"]["commit"], COMMIT)
        self.assertEqual(view["rows"][1]["spawn_count"], 0)
        self.assertFalse(view["rows"][1]["has_spawn_points"])
        self.assertIn("3 listed rare NPCs in Testwood", view["alt"])
        self.assertIn(f"ForeverDB rarenpc commit {COMMIT}",
                      view["provenance"])
        self.assertIn("annotation, not client data", view["alt"])

    def test_zone_id_and_npc_wording(self):
        by_id = self._rare("rare npcs in zone 44")
        self.assertEqual(by_id["status"], "answered")
        self.assertEqual(by_id["view"]["zone"]["id"], 44)
        self.assertEqual([r["id"] for r in by_id["view"]["rows"]], [9101])

    def test_zero_zone_is_answered_not_empty(self):
        result = self._rare("rare mobs in Testzero")
        self.assertEqual(result["status"], "answered")
        view = result["view"]
        self.assertEqual(view["listed"], 0)
        self.assertEqual(view["rows"], [])
        self.assertIn("0 rare NPCs listed in the ForeverDB 414", view["note"])
        self.assertIn("not a claim that no rare NPCs exist", view["note"])

    def test_unknown_zone_not_found(self):
        result = self._rare("rare mobs in Atlantis")
        self.assertEqual(result["intent"], "npc.rare")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "area_zone_not_found")

    def test_no_zone_clarify(self):
        result = self._rare("rare mobs")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "rare_zone_required")

    def test_level_out_of_range_clarify(self):
        result = self._rare("rare mobs in Testwood at level 99")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "area_level_out_of_range")

    def test_level_band_filters_by_recorded_range(self):
        result = self._rare("rare mobs in Testwood at level 11")
        self.assertEqual(result["status"], "answered")
        self.assertEqual([r["id"] for r in result["view"]["rows"]], [9001])

    def test_ambiguous_zone_name(self):
        result = self._rare("rare mobs in Twin Peaks")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual(result["reason"], "area_zone_ambiguous")
        self.assertEqual(
            sorted(c["id"] for c in result["view"]["zone_candidates"]),
            [55, 56])

    def test_missing_oracle_is_unavailable_not_zero(self):
        result = self._rare("rare mobs in Testwood", oracle_conn=None)
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "rare_status_unavailable")
        self.assertIsNone(result["view"]["listed"])

    def test_build_drift_is_unavailable_not_zero(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        _, oracle_db = make_rare_dbs(tmp.name, rare_build="1.60.1.70000")
        oracle = sqlite3.connect(f"file:{oracle_db}?mode=ro", uri=True)
        oracle.row_factory = sqlite3.Row
        self.addCleanup(oracle.close)
        result = self._rare("rare mobs in Testwood", oracle_conn=oracle)
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "rare_build_drift")
        self.assertIsNone(result["view"]["listed"])

    def test_cap_twenty_with_total(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        _, oracle_db = make_rare_dbs(tmp.name, many=True)
        oracle = sqlite3.connect(f"file:{oracle_db}?mode=ro", uri=True)
        oracle.row_factory = sqlite3.Row
        self.addCleanup(oracle.close)
        result = self._rare("rare mobs in Testridge", oracle_conn=oracle)
        view = result["view"]
        self.assertEqual(view["listed"], 26)
        self.assertEqual(len(view["rows"]), 20)
        self.assertTrue(view["truncated"])
        self.assertEqual(view["cap"], 20)

    def test_eval_row_checker(self):
        result = self._rare("rare mobs in Testwood")
        row = {name: "" for name in run_ask_eval.FIELDNAMES}
        row.update({
            "query": "rare mobs in Testwood", "intent": "npc.rare",
            "expected_status": "answered", "expected_view_kind": "rare",
            "expected_view_zone_id": "12", "expected_view_truncated": "0",
            "expected_rare_ids": "9001;9002;9003",
            "expected_rare_listed": "3", "expected_rare_drawn": "2",
            "expected_rare_no_spawn": "1",
        })
        failures = run_ask_eval._check_row(
            row, result, check_view=True, check_rare=True)
        self.assertEqual(failures, [])
        row["expected_rare_ids"] = "9001;9002"
        failures = run_ask_eval._check_row(
            row, result, check_view=True, check_rare=True)
        self.assertTrue(any("expected_rare_ids" in f for f in failures))


class RareAskHttpTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.client, self.oracle = make_rare_dbs(str(root))
        self._servers = []
        self.server, self.port = self._start(oracle_db=self.oracle)
        self.plain, self.plain_port = self._start(oracle_db=None)

    def _start(self, oracle_db):
        server = make_server(
            self.client, str(Path(self.tmp.name) / "audit.jsonl"),
            "127.0.0.1", 0, oracle_db=oracle_db)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self._servers.append((server, thread))
        return server, server.server_address[1]

    def tearDown(self):
        for server, thread in self._servers:
            server.shutdown()
            server.server_close()
            thread.join(timeout=5)
        self.tmp.cleanup()

    def _get(self, port, path):
        try:
            with urllib.request.urlopen(
                    f"http://127.0.0.1:{port}{path}", timeout=5) as resp:
                return resp.status, resp.headers.get("Location"), \
                    resp.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as exc:
            return exc.code, exc.headers.get("Location"), \
                exc.read().decode("utf-8", "replace")

    def test_ask_resolves_intent_with_links_and_source(self):
        q = urllib.parse.quote_plus("rare mobs in Testwood")
        status, location, body = self._get(self.port, f"/ask?q={q}")
        self.assertEqual(status, 200)
        self.assertIsNone(location)
        self.assertIn('href="/npcs/9001"', body)
        self.assertIn("community:foreverdb", body)
        self.assertIn("3 listed / 2 drawn / 1 no-spawn", body)

    def test_ask_without_oracle_shows_unavailable_not_zero(self):
        q = urllib.parse.quote_plus("rare mobs in Testwood")
        status, _, body = self._get(self.plain_port, f"/ask?q={q}")
        self.assertEqual(status, 200)
        self.assertIn("Rare status unavailable", body)
        self.assertNotIn("0 listed rare NPCs", body)

    def test_api_ask_carries_rare_view(self):
        q = urllib.parse.quote_plus("rare mobs in Testzero")
        status, _, body = self._get(self.port, f"/api/v1/ask?q={q}")
        self.assertEqual(status, 200)
        self.assertIn('"intent": "npc.rare"', body)
        self.assertIn('"listed": 0', body)


if __name__ == "__main__":
    unittest.main()
