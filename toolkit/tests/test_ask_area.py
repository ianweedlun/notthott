"""Tests for the deterministic `area` ask intent (synthetic fixtures).

Client fixture: `make_db` plus a miniature AreaTable. World fixture: a
miniature v1/v2-shaped quests/npcs pair. No real export rows.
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

try:
    import yaml
    from jsonschema import validate
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None
    validate = None

from test_notthott import make_db  # noqa: E402
from notthott import ask, schema  # noqa: E402
from notthott.server import _ask_html, _ask_view, make_server  # noqa: E402


def make_area_dbs(directory: str) -> tuple[str, str]:
    client_path = str(Path(directory) / "export.sqlite")
    world_path = str(Path(directory) / "world.sqlite")
    make_db(client_path)
    conn = sqlite3.connect(client_path)
    conn.execute(
        "CREATE TABLE AreaTable(ID INTEGER, ZoneName TEXT, AreaName_lang TEXT, "
        "ContinentID INTEGER, ParentAreaID INTEGER, AreaBit INTEGER, "
        "FactionGroupMask INTEGER, Flags_1 INTEGER)"
    )
    conn.executemany(
        "INSERT INTO AreaTable VALUES (?,?,?,?,?,?,?,?)",
        [
            (44, "RedridgeMountains", "Redridge Mountains", 0, 0, 149, 0, 0),
            (40, "Westfall", "Westfall", 0, 0, 146, 2, 0),
            (206, "Westfall", "Westfall", 36, 0, 263, 0, 0),
            (3, "Badlands", "Badlands", 0, 0, 100, 0, 0),
            (139, "EasternPlaguelands", "Eastern Plaguelands", 0, 0, 100, 0, 0),
            (1537, "Ironforge", "Ironforge", 0, 0, 100, 2, 0),
            (999, "Testland", "Testland", 0, 0, 0, 0, 128),  # prototype overlay: excluded
        ],
    )
    conn.commit(); conn.close()

    world = sqlite3.connect(world_path)
    world.executescript(
        """
        CREATE TABLE quests(id INTEGER, title TEXT, level INTEGER, zone INTEGER,
            objective_text TEXT, giver_npcs TEXT, source TEXT, target_build TEXT);
        CREATE TABLE npcs(id INTEGER, name TEXT);
        CREATE TABLE import_meta(key TEXT, value TEXT);
        INSERT INTO import_meta VALUES ('schema_version', '2');
        """
    )
    quests = [
        (1, "Alpha Quest", 22, 44, "Do alpha.", "[100]"),
        (2, "Beta Quest", 24, 44, None, "[]"),
        (3, "Gamma Quest", 26, 44, "Do gamma.", "[101]"),
        (4, "Delta Quest", 30, 44, "Do delta.", "[100]"),
        (10, "Badlands Quest", 48, 3, None, "[100]"),
        (20, "EPL One", 60, 139, "Obj.", "[100]"),
        (21, "EPL Two", 59, 139, "Obj.", "[100]"),
        (22, "EPL Three", 58, 139, "Obj.", "[100]"),
        (30, "Ironforge Quest", 60, 1537, "Obj.", "[100]"),
        (40, "Westfall Quest", 15, 40, "Obj.", "[100]"),
    ]
    world.executemany(
        "INSERT INTO quests VALUES (?,?,?,?,?,?,?,?)",
        [(q[0], q[1], q[2], q[3], q[4], q[5], "world:questie", "1.60.1.69893") for q in quests],
    )
    world.executemany("INSERT INTO npcs VALUES (?,?)", [(100, "Giver One"), (101, "Giver Two")])
    world.commit(); world.close()
    return client_path, world_path


class AreaIntentTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_area_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close(); self.world.close(); self.tmp.cleanup()

    def _area(self, query):
        return ask.ask(self.conn, query, world_conn=self.world)

    def test_zone_plus_single_level_uses_plus_minus_two_band(self):
        result = self._area("What can I do at level 24 in Redridge Mountains?")
        self.assertEqual(result["intent"], "area")
        self.assertEqual(result["status"], "answered")
        view = result["view"]
        self.assertEqual(view["kind"], "area")
        self.assertEqual(view["zone"]["id"], 44)
        self.assertEqual(view["filters"]["level_min"], 22)
        self.assertEqual(view["filters"]["level_max"], 26)
        self.assertEqual(view["total_matching"], 3)
        self.assertEqual([r["id"] for r in view["rows"]], [1, 2, 3])
        self.assertEqual(view["by_level_band"], [{"min": 21, "max": 25, "count": 2}, {"min": 26, "max": 30, "count": 1}])
        self.assertEqual(view["rows"][0]["giver"], {"id": 100, "name": "Giver One"})
        self.assertIsNone(view["rows"][1]["giver"])  # honest gap, not invented
        self.assertFalse(view["rows"][1]["has_objective_text"])
        gaps = {g["code"]: g["count"] for g in view["gaps"]}
        self.assertEqual(gaps, {"objective_text_missing": 1, "giver_not_recorded": 1, "side_not_recorded": 3})
        self.assertEqual(view["rows"][0]["provenance"]["source"], "world:questie")

    def test_zone_only_has_no_band(self):
        result = self._area("What quests are in Redridge Mountains?")
        self.assertEqual(result["status"], "answered")
        self.assertIsNone(result["view"]["filters"]["level_min"])
        self.assertEqual(result["view"]["total_matching"], 4)

    def test_uncued_whats_in_redridge_resolves_substring(self):
        result = self._area("What's in Redridge?")
        self.assertEqual(result["intent"], "area")
        self.assertEqual(result["view"]["zone"]["id"], 44)
        self.assertEqual(result["view"]["total_matching"], 4)

    def test_which_quests_start_in_multiword_zone(self):
        # GAP-YELLOW-2: the leading "<word> quests" parse must not capture
        # "which" as the zone candidate for "... quests start in <Zone>".
        result = self._area("which quests start in Redridge Mountains?")
        self.assertEqual(result["intent"], "area")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["view"]["source_fragment"], "Redridge Mountains")
        self.assertEqual(result["view"]["zone"]["id"], 44)
        self.assertEqual(result["view"]["total_matching"], 4)

    def test_what_is_here_at_range_in_multiword_zone(self):
        result = self._area("what is here at 20-30 in Redridge Mountains?")
        self.assertEqual(result["intent"], "area")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["view"]["zone"]["id"], 44)
        self.assertEqual(result["view"]["filters"]["level_min"], 20)
        self.assertEqual(result["view"]["filters"]["level_max"], 30)
        self.assertEqual([r["id"] for r in result["view"]["rows"]], [1, 2, 3, 4])

    def test_which_quests_start_in_unknown_zone_names_zone_not_which(self):
        result = self._area("which quests start in Atlantis?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "area_zone_not_found")
        self.assertEqual(result["view"]["source_fragment"], "Atlantis")

    def test_unknown_zone_is_honest_not_found(self):
        result = self._area("What quests are in Atlantis at level 20?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "area_zone_not_found")
        self.assertIsNone(result["view"]["zone"])
        self.assertEqual(result["view"]["total_matching"], 0)

    def test_level_out_of_range_clarifies(self):
        result = self._area("What quests are in Redridge Mountains at level 99?")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "area_level_out_of_range")

    def test_ambiguous_zone_name_never_picks(self):
        result = self._area("What quests are in Westfall at level 15?")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual(result["reason"], "area_zone_ambiguous")
        self.assertEqual([c["id"] for c in result["view"]["zone_candidates"]], [40, 206])

    def test_zone_id_with_explicit_range(self):
        result = self._area("What quests are in zone 44 at levels 20-25?")
        self.assertEqual(result["status"], "answered")
        self.assertEqual([r["id"] for r in result["view"]["rows"]], [1, 2])
        self.assertEqual(result["view"]["filters"]["level_min"], 20)

    def test_zero_matches_honest_with_neighbour_suggestions(self):
        result = self._area("What can I do at level 60 in Redridge Mountains?")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "area_no_matches")
        self.assertEqual(result["view"]["total_matching"], 0)
        self.assertEqual([s["zone_id"] for s in result["view"]["suggestions"]], [139, 1537])

    def test_no_world_layer_clarifies_not_guesses(self):
        result = ask.ask(self.conn, "What quests are in Redridge Mountains?")
        self.assertEqual(result["intent"], "area")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "area_world_layer_unavailable")

    def test_existing_intents_unaffected_with_world_present(self):
        result = self._area("What is the item level of item 25?")
        self.assertEqual(result["intent"], "item.fact")
        self.assertEqual(result["fields"]["item_level"], 2)

    def test_area_does_not_commit_session_entity(self):
        state = ask._new_session()
        result = ask.ask(self.conn, "What quests are in Redridge Mountains?", state=state, world_conn=self.world)
        self.assertEqual(result["status"], "answered")
        self.assertIsNone(result["session"]["entity"])


class AreaServerTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_area_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close(); self.world.close(); self.tmp.cleanup()

    def test_ask_view_carries_typed_area_view(self):
        view = _ask_view(self.conn, "What can I do at level 24 in Redridge Mountains?", self.world)
        self.assertEqual(view["intent"], "area")
        self.assertEqual(view["view"]["kind"], "area")
        self.assertEqual(view["view"]["total_matching"], 3)
        self.assertIn("3 quests in Redridge Mountains", view["main"])

    def test_ask_html_renders_bars_table_and_gaps_without_js(self):
        html = _ask_html(self.conn, "What can I do at level 24 in Redridge Mountains?", self.world)
        self.assertIn("area-bars", html)
        self.assertIn("area-table", html)
        self.assertIn("/quests/1", html)
        self.assertIn("Giver One", html)
        self.assertIn("not recorded", html)  # Beta Quest: no giver, no objective text
        self.assertIn("objective text not recorded", html)

    def test_ask_html_zero_match_renders_neighbour_chips(self):
        html = _ask_html(self.conn, "What can I do at level 60 in Redridge Mountains?", self.world)
        self.assertIn("Eastern Plaguelands (3)", html)
        self.assertIn("Ironforge (1)", html)


class AreaContractTests(unittest.TestCase):
    """HTTP contract: /api/v1/ask area payload validates against AskResult."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_area_dbs(self.tmp.name)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.httpd = make_server(self.db, self.audit, "127.0.0.1", 0, world_db=self.world_db)
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown(); self.tmp.cleanup()

    def _get(self, path):
        url = f"http://127.0.0.1:{self.port}{path}"
        with urllib.request.urlopen(url, timeout=5) as resp:
            return resp.status, json.loads(resp.read().decode())

    def test_area_ask_contract(self):
        q = urllib.parse.quote("What can I do at level 24 in Redridge Mountains?")
        status, data = self._get(f"/api/v1/ask?q={q}")
        self.assertEqual(status, 200)
        self.assertEqual(data["view"]["kind"], "area")
        self.assertEqual(data["view"]["zone"]["id"], 44)
        if yaml is not None and validate is not None:
            from test_openapi_contract import resolve_refs
            spec = yaml.safe_load((Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8"))
            schema_doc = resolve_refs(spec["components"]["schemas"]["AskResult"], spec["components"]["schemas"])
            validate(instance=data, schema=schema_doc)

    def test_non_area_ask_view_is_null(self):
        q = urllib.parse.quote("What is the item level of Worn Shortsword?")
        status, data = self._get(f"/api/v1/ask?q={q}")
        self.assertEqual(status, 200)
        self.assertIsNone(data["view"])


if __name__ == "__main__":
    unittest.main()
