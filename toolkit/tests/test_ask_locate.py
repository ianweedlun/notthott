"""Tests for the `map`/`locate` ask view (ask-graphics Card D, brief 1.3).

Synthetic miniature client + world:questie fixtures shaped like the real
schemas (column identifiers copied from the zone_map/ask queries). No real
export rows.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "validation"))

try:
    import yaml
    from jsonschema import validate
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None
    validate = None

from test_notthott import make_db  # noqa: E402
from notthott import ask, schema  # noqa: E402
from notthott.server import _ask_html, _ask_view, _ask_view_html  # noqa: E402


def make_locate_dbs(directory: str) -> tuple[str, str]:
    client_path = str(Path(directory) / "export.sqlite")
    world_path = str(Path(directory) / "world.sqlite")
    make_db(client_path)
    conn = sqlite3.connect(client_path)
    try:
        conn.executescript("""
            CREATE TABLE AreaTable(ID INTEGER, AreaName_lang TEXT, ZoneName TEXT,
                                   ContinentID INTEGER, ParentAreaID INTEGER,
                                   AreaBit INTEGER, FactionGroupMask INTEGER, Flags_1 INTEGER);
            CREATE TABLE QuestSort(ID INTEGER, SortName_lang TEXT);
            CREATE TABLE UiMap(ID INTEGER, Name_lang TEXT, ParentUiMapID INTEGER);
            CREATE TABLE UiMapAssignment(ID INTEGER, UiMapID INTEGER, AreaID INTEGER,
                                         UiMin_0 REAL, UiMin_1 REAL, UiMax_0 REAL,
                                         UiMax_1 REAL, Region_0 REAL, Region_1 REAL,
                                         Region_2 REAL, Region_3 REAL, Region_4 REAL,
                                         Region_5 REAL, OrderIndex INTEGER, MapID INTEGER);
            CREATE TABLE TaxiNodes(ID INTEGER, Name_lang TEXT, Pos_0 REAL, Pos_1 REAL,
                                   Pos_2 REAL, ContinentID INTEGER);
            """)
        areas = [
            (10, "Testwood", "Testwood", 0, 0, 10, 0, 0),
            (12, "Test Vale", "Test Vale", 0, 0, 12, 0, 0),
            (9, "Test Subvale", "Test Subvale", 0, 12, 9, 0, 0),
            (40, "West Testfall", "West Testfall", 0, 0, 40, 0, 0),
            (44, "Testridge Mountains", "Testridge Mountains", 0, 0, 44, 0, 0),
            (95, "Testridge Canyons", "Testridge Canyons", 0, 44, 95, 0, 0),
            (1519, "Testcity", "Testcity", 0, 0, 1519, 0, 0),
        ]
        conn.executemany("INSERT INTO AreaTable VALUES (?,?,?,?,?,?,?,?)", areas)
        conn.execute("INSERT INTO QuestSort VALUES (263, 'Druid')")
        for uid, name in ((1431, "Testwood"), (1429, "Test Vale"),
                          (1436, "West Testfall"), (1433, "Testridge Mountains"),
                          (1453, "Testcity")):
            conn.execute("INSERT INTO UiMap VALUES (?, ?, 1415)", (uid, name))
        for aid, zid in ((10, 1431), (12, 1429), (40, 1436), (44, 1433), (1519, 1453)):
            conn.execute(
                "INSERT INTO UiMapAssignment VALUES (?, ?, ?, 0, 0, 1, 1,"
                " -10000, -10000, -1000000, 10000, 10000, 1000000, 0, 0)",
                (aid, zid, aid))
        conn.execute(
            "INSERT INTO TaxiNodes VALUES (5, 'Lakeshire, Testridge', 5000, -5000, 0, 0)")
        conn.execute(
            "INSERT INTO TaxiNodes VALUES (2, 'Testcity, Test Vale', 0, 0, 0, 0)")
        conn.commit()
    finally:
        conn.close()

    world = sqlite3.connect(world_path)
    try:
        world.executescript("""
            CREATE TABLE import_meta(key TEXT PRIMARY KEY, value TEXT);
            CREATE TABLE quests(id INTEGER PRIMARY KEY, title TEXT, level INTEGER,
                                zone INTEGER, objective_text TEXT,
                                objectives_text_lines TEXT, giver_npcs TEXT,
                                finisher_npcs TEXT, objectives TEXT);
            CREATE TABLE npcs(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT);
            CREATE TABLE objects(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT);
            CREATE TABLE items(id INTEGER PRIMARY KEY, name TEXT);
            """)
        world.execute("INSERT INTO import_meta VALUES ('source_commit', '5a68449a377a079b')")
        world.execute("INSERT INTO import_meta VALUES ('target_build', '1.60.1.69893')")
        watchers = json.dumps({"40": [[float(i % 90), float(i % 80)] for i in range(35)]})
        many = json.dumps({"44": [[float(i % 90), float(i % 80)] for i in range(150)]})
        npcs = [
            (288, "Test Jitters", 10, json.dumps({"10": [[18.38, 56.37]]})),
            (272, "Chef Test", 10, json.dumps({"10": [[73.75, 43.48]]})),
            (233, "Farmer Test", 40, json.dumps({"40": [[56.04, 31.23]]})),
            (114, "Test Watcher", 40, watchers),
            (823, "Deputy Test", 12, json.dumps({"12": [[48.17, 42.94]]})),
            (777, "Many Points", 44, many),
            (68, "Testcity Guard", 1519, json.dumps({"1519": [[50.0, 50.0]]})),
            (555, '<script>alert(1)</script>', 10, json.dumps({"10": [[10.0, 20.0]]})),
        ]
        world.executemany("INSERT INTO npcs VALUES (?,?,?,?)", npcs)
        world.execute("INSERT INTO objects VALUES (31, 'Test Statue', 44, ?)",
                      (json.dumps({"44": [[79.4, 46.83]]}),))
        world.execute("INSERT INTO items VALUES (182, 'Test Head')")
        quests = [
            (5, "Growling Test", 20, 10, "[288]", "[272]", None),
            (6, "Bounty Test", 5, 9, "[823]", "[823]", "[null, null, [[182]]]"),
            (7, "Sort Zone Test", 10, -263, "[288]", "[288]", "[[[114]]]"),
            (8, "Missing Target Test", 10, 10, "[288]", "[]", "[[[999999]]]"),
            (9, "Killing Test", 15, 40, "[233]", "[233]", "[[[114]]]"),
            (11, "Object Test", 10, 44, "[]", "[]", "[null, [[31]], null]"),
        ]
        world.executemany(
            "INSERT INTO quests(id, title, level, zone, giver_npcs, finisher_npcs,"
            " objectives) VALUES (?,?,?,?,?,?,?)", quests)
        world.commit()
    finally:
        world.close()
    return client_path, world_path


class LocateEngineTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_locate_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row
        self.engine = ask.AskEngine(self.conn, self.world)

    def tearDown(self):
        self.conn.close()
        self.world.close()
        self.tmp.cleanup()

    def _view(self, query):
        result = self.engine.ask(query)
        return result, result.get("view")

    def test_npc_by_name(self):
        result, view = self._view("where is Test Jitters")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["intent"], "map_locate")
        self.assertEqual(view["kind"], "map")
        self.assertEqual(view["mode"], "locate")
        self.assertEqual(view["zone"]["id"], 10)
        self.assertEqual(view["zone"]["uimap_id"], 1431)
        self.assertEqual(view["focus"]["entity"], {"kind": "npc", "id": 288})
        self.assertEqual(view["total_matching"], 1)
        self.assertEqual(view["rows"][0]["x"], 18.38)
        self.assertEqual(view["rows"][0]["precision"], "approx")
        self.assertEqual(view["rows"][0]["source"], "world:questie")
        self.assertTrue(any("1.60.1.69893" in p for p in view["provenance"]))

    def test_giver_of_quest_names_both_zones(self):
        result, view = self._view("where is the giver of quest 6")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(view["zone"]["id"], 9)
        self.assertEqual(view["zone"]["uimap_id"], 1429)
        self.assertEqual(view["total_matching"], 1)
        self.assertEqual(view["rows"][0]["zone"], 12)
        self.assertEqual(view["rows"][0]["roles"], ["giver"])
        self.assertEqual(view["layers"][0]["entity"], {"kind": "npc", "id": 823})

    def test_kill_quest_pins_and_merged_roles(self):
        result, view = self._view("what do I kill for quest 9")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(view["total_matching"], 36)
        self.assertEqual(view["gaps"], [])
        giver_layer = view["layers"][0]
        self.assertEqual(giver_layer["roles"], ["giver", "finisher"])
        self.assertEqual(giver_layer["total"], 1)
        self.assertEqual(view["layers"][1]["total"], 35)

    def test_do_quest_objectives_missing_gap(self):
        result, view = self._view("what do I do for quest 5")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(view["total_matching"], 2)
        self.assertEqual(view["gaps"], [{"code": "quest_objectives_missing", "count": 1}])

    def test_kill_quest_missing_target_no_pin(self):
        result, view = self._view("what do I kill for quest 6")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(view["total_matching"], 1)
        self.assertEqual(view["gaps"], [{"code": "target_npc_missing", "count": 1}])
        target_layers = [lay for lay in view["layers"] if "target" in lay["roles"]]
        self.assertEqual(len(target_layers), 1)
        self.assertEqual(target_layers[0]["total"], 0)
        self.assertEqual(target_layers[0]["points"], [])
        self.assertNotIn(182, [row["id"] for row in view["rows"]])

    def test_flight_master_zone_prefers_top_level_area(self):
        result, view = self._view("where is the flight master in Testridge")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(view["zone"]["id"], 44)
        self.assertEqual(view["zone"]["uimap_id"], 1433)
        self.assertEqual(view["layers"][0]["kind"], "flight")
        self.assertEqual(view["layers"][0]["precision"], "client")
        row = view["rows"][0]
        self.assertEqual(row["kind"], "taxi_node")
        self.assertAlmostEqual(row["x"], 75.0)
        self.assertAlmostEqual(row["y"], 25.0)

    def test_ambiguous_place(self):
        result, view = self._view("where is Testcity")
        self.assertEqual(result["status"], "ambiguous")
        self.assertIsNone(view)
        kinds = {(c["kind"], c["id"]) for c in result["candidates"]}
        self.assertIn(("npc", 68), kinds)
        self.assertIn(("taxi_node", 2), kinds)
        self.assertIn(("zone", 1519), kinds)

    def test_npc_id_not_found(self):
        result, view = self._view("where is NPC 999999")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "npc_not_found")
        self.assertIsNone(view)

    def test_quest_sort_zone_is_not_a_place(self):
        result, view = self._view("what do I kill for quest 7")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "map_quest_sort_zone")
        self.assertIsNone(view)

    def test_pin_cap_truncates_loudly(self):
        result, view = self._view("where is Many Points")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(view["total_matching"], 150)
        self.assertTrue(view["truncated"])
        self.assertEqual(len(view["rows"]), 120)
        self.assertEqual(view["layers"][0]["shown"], 120)
        self.assertEqual(view["layers"][0]["total"], 150)
        self.assertTrue(view["layers"][0]["truncated"])

    def test_objective_object_target_drawn(self):
        result, view = self._view("what do I kill for quest 11")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(view["total_matching"], 1)
        self.assertEqual(view["rows"][0]["kind"], "object")
        self.assertEqual(view["rows"][0]["label"], "Test Statue")

    def test_determinism(self):
        first = self.engine.ask("what do I kill for quest 9")["view"]
        second = self.engine.ask("what do I kill for quest 9")["view"]
        self.assertEqual(first, second)

    def test_no_world_layer_clarifies(self):
        engine = ask.AskEngine(self.conn, None)
        result = engine.ask("where is Test Jitters")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "world_layer_unavailable")
        self.assertIsNone(result.get("view"))


class LocateServerTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_locate_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close()
        self.world.close()
        self.tmp.cleanup()

    def test_api_view_validates_against_openapi(self):
        if yaml is None or validate is None:
            self.skipTest("test extras (yaml/jsonschema) not installed")
        from test_openapi_contract import resolve_refs

        spec = yaml.safe_load(
            (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8"))
        schema_doc = resolve_refs(spec["components"]["schemas"]["AskResult"],
                                  spec["components"]["schemas"])
        for query in ("where is Test Jitters", "what do I kill for quest 6",
                      "where is Testcity", "where is NPC 999999"):
            validate(instance=_ask_view(self.conn, query, self.world), schema=schema_doc)

    def test_html_schematic_without_art(self):
        page = _ask_html(self.conn, "where is Test Jitters", self.world)
        self.assertIn("locate-map", page)
        self.assertIn("schematic", page)
        self.assertNotIn("/map-art/", page)
        self.assertIn("approximate", page)
        self.assertIn('/npcs/288', page)

    def test_html_art_when_sidecar_served(self):
        art_dir = Path(self.tmp.name) / "maps"
        (art_dir / "zone" / "art").mkdir(parents=True)
        (art_dir / "zone" / "art" / "1431.png").write_bytes(b"png")
        page = _ask_html(self.conn, "where is Test Jitters", self.world, str(art_dir))
        self.assertIn("/map-art/1431.png", page)
        self.assertNotIn("schematic grid, not client art", page)

    def test_html_missing_target_copy_without_link(self):
        page = _ask_html(self.conn, "what do I kill for quest 6", self.world)
        self.assertIn("182", page)
        self.assertIn("no pin drawn", page)
        # QA-25 RED-1: the answered-locate card copy itself (a-body) and the
        # zero-pin layer chip carry the gap, not only the figure paragraph.
        self.assertIn("Target item 182 is not in the world layer; no pin drawn.", page)
        self.assertIn("Objective target (item 182):", page)
        self.assertIn("none in table", page)
        self.assertNotIn("pin(s)", page)
        self.assertIn("1 pin on the", page)
        self.assertNotIn('/npcs/182', page)
        self.assertNotIn('/objects/182', page)
        self.assertNotIn('/items/182', page)

    def test_html_escapes_npc_name(self):
        page = _ask_html(self.conn, "where is NPC 555", self.world)
        self.assertIn("&lt;script&gt;", page)
        self.assertNotIn("<script>alert(1)</script>", page)

    def test_html_miss_has_no_map(self):
        page = _ask_html(self.conn, "where is NPC 999999", self.world)
        self.assertNotIn("locate-map", page)

    def test_ambiguous_trace_is_unresolved_not_none(self):
        payload = _ask_view(self.conn, "where is Testcity", self.world)
        self.assertEqual(payload["status"], "ambiguous")
        self.assertEqual(payload["trace"][0], "locate · Testcity (unresolved)")
        self.assertNotIn("#None", json.dumps(payload))

    def test_bare_map_stub_renders_nothing(self):
        self.assertEqual(_ask_view_html({"kind": "map"}), "")


class LocateHarnessTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_locate_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close()
        self.world.close()
        self.tmp.cleanup()

    def test_check_view_accepts_locate_result(self):
        from run_ask_eval import _check_row

        result = ask.AskEngine(self.conn, self.world).ask("where is Test Jitters")
        row = {name: "" for name in (
            "expected_status", "intent", "entity_kind", "entity_id", "field",
            "expected_missing", "expected_empty_text", "expected_value",
            "expected_event", "expected_candidate_ids", "expected_session_entity",
            "expected_reason", "expected_view_kind", "expected_view_mode",
            "expected_view_zone_id", "expected_view_uimap_id",
            "expected_view_focus_kind", "expected_view_focus_id",
            "expected_view_pin_count", "expected_view_path_id",
            "expected_view_path_points", "expected_view_node_count",
            "expected_view_edge_count", "expected_view_gap_codes",
            "expected_view_truncated")}
        row.update({
            "expected_status": "answered", "intent": "map_locate",
            "entity_kind": "npc", "entity_id": "288",
            "expected_view_kind": "map", "expected_view_mode": "locate",
            "expected_view_zone_id": "10", "expected_view_uimap_id": "1431",
            "expected_view_focus_kind": "npc", "expected_view_focus_id": "288",
            "expected_view_pin_count": "1", "expected_view_truncated": "0",
        })
        self.assertEqual(_check_row(row, result, check_view=True), [])


if __name__ == "__main__":
    unittest.main()
