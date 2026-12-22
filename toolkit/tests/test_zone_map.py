"""Zone map v0 tests (pins/counts/transform on synthetic coordinates).

Synthetic miniatures shaped like the real client / world:questie /
world:eglink / annot:cjber schemas. Anchors use the proven spike
values (Redridge TaxiNode 5 -> 25.34%, 58.99%; style-1 layer 1002x668
over a 1024x768 canvas).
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

from notthott import zone_map  # noqa: E402
from notthott.server import make_server  # noqa: E402
from test_notthott import make_db  # noqa: E402

REDRIDGE_REGION = (-10022.916015625, -3852.083984375, -8575.0, -1681.25)


def make_client(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.executescript("""
            CREATE TABLE AreaTable(ID INTEGER, AreaName_lang TEXT, ContinentID INTEGER,
                                   ParentAreaID INTEGER);
            CREATE TABLE QuestSort(ID INTEGER, SortName_lang TEXT);
            CREATE TABLE UiMap(ID INTEGER, Name_lang TEXT, ParentUiMapID INTEGER,
                               Type INTEGER);
            CREATE TABLE UiMapAssignment(ID INTEGER, UiMapID INTEGER, AreaID INTEGER,
                                         UiMin_0 REAL, UiMin_1 REAL, UiMax_0 REAL,
                                         UiMax_1 REAL, Region_0 REAL, Region_1 REAL,
                                         Region_2 REAL, Region_3 REAL, Region_4 REAL,
                                         Region_5 REAL, OrderIndex INTEGER, MapID INTEGER);
            CREATE TABLE UiMapXMapArt(ID INTEGER, UiMapID INTEGER, UiMapArtID INTEGER,
                                      PhaseID INTEGER);
            CREATE TABLE UiMapArt(ID INTEGER, UiMapArtStyleID INTEGER);
            CREATE TABLE UiMapArtStyleLayer(ID INTEGER, LayerIndex INTEGER,
                                            LayerWidth INTEGER, LayerHeight INTEGER,
                                            TileWidth INTEGER, TileHeight INTEGER,
                                            UiMapArtStyleID INTEGER);
            CREATE TABLE UiMapArtTile(ID INTEGER, RowIndex INTEGER, ColIndex INTEGER,
                                      LayerIndex INTEGER, FileDataID INTEGER,
                                      UiMapArtID INTEGER);
            CREATE TABLE TaxiNodes(ID INTEGER, Name_lang TEXT, Pos_0 REAL, Pos_1 REAL,
                                   Pos_2 REAL, ContinentID INTEGER);
            CREATE TABLE AreaPOI(ID INTEGER, Name_lang TEXT, Pos_0 REAL, Pos_1 REAL,
                                 Pos_2 REAL, AreaID INTEGER, ContinentID INTEGER);
            CREATE TABLE Map(ID INTEGER, MapName_lang TEXT);
            """)
        conn.execute("INSERT INTO AreaTable VALUES (44, 'Redridge Mountains', 0, 0)")
        conn.execute("INSERT INTO AreaTable VALUES (12, 'Elwynn Forest', 0, 0)")
        conn.execute("INSERT INTO QuestSort VALUES (263, 'Druid')")
        conn.execute("INSERT INTO UiMap VALUES (1433, 'Redridge Mountains', 1415, 3)")
        r = REDRIDGE_REGION
        conn.execute(
            "INSERT INTO UiMapAssignment VALUES (1, 1433, 44, 0, 0, 1, 1, ?, ?, -1e6, ?, ?, 1e6, 0, 0)",
            (r[0], r[1], r[2], r[3]))
        conn.execute("INSERT INTO UiMapXMapArt VALUES (1, 1433, 2121, 0)")
        conn.execute("INSERT INTO UiMapArt VALUES (2121, 1)")
        conn.execute("INSERT INTO UiMapArtStyleLayer VALUES (1, 0, 1002, 668, 256, 256, 1)")
        conn.execute("INSERT INTO UiMapArtTile VALUES (1, 2, 3, 0, 7939730, 2121)")
        conn.execute("INSERT INTO TaxiNodes VALUES (5, 'Lakeshire, Redridge', -9429.0996, -2231.3999, 68.65, 0)")
        conn.execute("INSERT INTO TaxiNodes VALUES (99, 'Far Away', -20000.0, -20000.0, 0.0, 0)")
        # AreaID=-1 POI projects inside the box but must NOT be assigned.
        conn.execute("INSERT INTO AreaPOI VALUES (10, 'Lakeshire', -9227.69, -2201.47, 63.93, -1, 0)")
        conn.execute("INSERT INTO AreaPOI VALUES (999, 'Test POI', -9429.0996, -2231.3999, 0.0, 44, 0)")
        conn.execute("INSERT INTO Map VALUES (36, 'Deadmines')")
        conn.commit()
    finally:
        conn.close()


def make_world(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript("""
            CREATE TABLE import_meta(key TEXT PRIMARY KEY, value TEXT);
            CREATE TABLE quests(id INTEGER PRIMARY KEY, title TEXT, level INTEGER,
                                zone INTEGER, giver_npcs TEXT, finisher_npcs TEXT);
            CREATE TABLE npcs(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT);
            CREATE TABLE objects(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT);
            """)
        conn.execute("INSERT INTO import_meta VALUES ('source_commit', '5a68449a377a079b')")
        conn.execute("INSERT INTO import_meta VALUES ('target_build', '1.60.1.69893')")
        conn.execute("INSERT INTO quests VALUES (89, 'The Everstill Bridge', 17, 44, '[341, 342]', '[341]')")
        conn.execute("INSERT INTO quests VALUES (999, 'Ghost Quest', 10, 1585, '[]', '[]')")
        many = json.dumps({"44": [[float(i % 90), float(i % 80)] for i in range(150)]})
        conn.execute("INSERT INTO npcs VALUES (341, 'Foreman Oslow', 44, ?)",
                     (json.dumps({"44": [[27.05, 48.64], [28.0, 49.0]]}),))
        conn.execute("INSERT INTO npcs VALUES (342, 'Martie Jainrose', 10, ?)",
                     (json.dumps({"10": [[16.77, 46.33]]}),))
        conn.execute("INSERT INTO npcs VALUES (6727, 'Innkeeper Brianna', 44, ?)",
                     (json.dumps({"44": [[21.92, 44.82]]}),))
        conn.execute("INSERT INTO npcs VALUES (777, 'Many Points', 44, ?)", (many,))
        conn.execute("INSERT INTO quests VALUES (1000, 'Many Quest', 20, 44, '[777]', '[]')")
        conn.commit()
    finally:
        conn.close()


def make_eglink(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript("""
            CREATE TABLE import_meta(key TEXT PRIMARY KEY, value TEXT);
            CREATE TABLE vendors(npc_id INTEGER, name TEXT, positions_json TEXT);
            """)
        conn.execute("INSERT INTO import_meta VALUES ('source_version', '36695d33')")
        conn.execute("INSERT INTO import_meta VALUES ('target_build', '1.60.1.71542')")
        conn.execute("INSERT INTO vendors VALUES (256389, 'Tamelyn Aldridge', ?)",
                     (json.dumps([{"uiMap": 1433, "mapX": 0.1061, "mapY": 0.7149}]),))
        conn.commit()
    finally:
        conn.close()


def make_annot(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.execute("""
            CREATE TABLE dungeon_entrance_pins(ui_map_id INTEGER, pin_index INTEGER,
                instances_json TEXT, x REAL, y REAL, area_id INTEGER,
                source_name TEXT, source_commit TEXT, source_build TEXT)""")
        conn.execute("INSERT INTO dungeon_entrance_pins VALUES (1433, 0, '[36]', 0.382, 0.775, NULL, 'cjber/tweaks-forever', '109698d4c5ec', '1.60.1.71542')")
        conn.commit()
    finally:
        conn.close()


class TransformTests(unittest.TestCase):
    def test_world_to_uimap_rotated_frame_anchor(self):
        # TaxiNode 5 Lakeshire world (-9429.10, -2231.40) in Redridge box.
        x, y = zone_map.world_to_uimap_pct(REDRIDGE_REGION, -9429.0996, -2231.3999)
        self.assertAlmostEqual(x, 25.34, places=2)
        self.assertAlmostEqual(y, 58.99, places=2)

    def test_pct_to_layer_px_style1(self):
        self.assertEqual(zone_map.pct_to_layer_px(50.0, 50.0, 1002, 668), (501.0, 334.0))
        self.assertEqual(zone_map.pct_to_layer_px(100.0, 100.0, 1002, 668), (1002.0, 668.0))

    def test_parse_pin_selection(self):
        self.assertEqual(zone_map.parse_pin_selection(None), set(zone_map.LAYER_IDS))
        self.assertEqual(zone_map.parse_pin_selection("none"), set())
        self.assertEqual(zone_map.parse_pin_selection("givers,bogus"), {"givers"})


class CollectTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.client = str(Path(self.tmp.name) / "client.sqlite")
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_client(self.client)
        make_world(self.world)
        self.conn = sqlite3.connect(self.client)
        self.conn.row_factory = sqlite3.Row
        self.wconn = sqlite3.connect(self.world)
        self.wconn.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close()
        self.wconn.close()
        self.tmp.cleanup()

    def _layers(self, data):
        return {layer["id"]: layer for layer in data["layers"]}

    def test_resolve_redridge(self):
        resolved = zone_map.resolve_zone(self.conn, 44)
        self.assertEqual(resolved["state"], "ok")
        self.assertEqual(resolved["uimap_id"], 1433)
        self.assertEqual(resolved["zone_name"], "Redridge Mountains")
        self.assertEqual(resolved["layer"], (1002, 668))
        self.assertEqual(resolved["canvas"], (1024, 768))

    def test_resolve_states(self):
        self.assertEqual(zone_map.resolve_zone(self.conn, 1585)["state"],
                         "area_not_in_client_table")
        self.assertEqual(zone_map.resolve_zone(self.conn, -263)["state"], "quest_sort")
        self.assertEqual(zone_map.resolve_zone(self.conn, 12)["state"], "no_uimap")

    def test_pin_counts(self):
        data = zone_map.collect_zone_map(self.conn, self.wconn, 44)
        layers = self._layers(data)
        # givers: 341 x2 points + 777 x150; 342 has no zone-44 spawns.
        self.assertEqual(layers["givers"]["total"], 152)
        self.assertIn("1 of 3 distinct quest givers have no spawn points keyed to zone 44",
                      layers["givers"]["note"])
        self.assertEqual(layers["flight-masters"]["total"], 1)
        flight = layers["flight-masters"]["pins"][0]
        self.assertAlmostEqual(flight["x_pct"], 25.34, places=2)
        self.assertEqual(layers["pois"]["total"], 1)
        self.assertEqual(layers["pois"]["pins"][0]["name"], "Test POI")
        # Dungeon layer without annot wiring says so explicitly.
        self.assertEqual(layers["dungeon-entrances"]["total"], 0)
        self.assertIn("not wired", layers["dungeon-entrances"]["note"])
        # Services without eglink: innkeeper only + vendor-missing note.
        self.assertEqual(layers["services"]["total"], 1)
        self.assertEqual(layers["services"]["pins"][0]["kind"], "innkeeper")
        self.assertIn("world:eglink is not wired", layers["services"]["note"])
        self.assertIn("world:questie 5a68449a (target 1.60.1.69893)",
                      layers["givers"]["provenance"])

    def test_optional_layers_when_wired(self):
        eg_path = str(Path(self.tmp.name) / "eg.sqlite")
        an_path = str(Path(self.tmp.name) / "an.sqlite")
        make_eglink(eg_path)
        make_annot(an_path)
        econn = sqlite3.connect(eg_path); econn.row_factory = sqlite3.Row
        aconn = sqlite3.connect(an_path); aconn.row_factory = sqlite3.Row
        try:
            data = zone_map.collect_zone_map(
                self.conn, self.wconn, 44, eglink=econn, annot=aconn)
        finally:
            econn.close(); aconn.close()
        layers = self._layers(data)
        self.assertEqual(layers["dungeon-entrances"]["total"], 1)
        pin = layers["dungeon-entrances"]["pins"][0]
        self.assertEqual(pin["name"], "Deadmines")
        self.assertAlmostEqual(pin["x_pct"], 38.2)
        self.assertEqual(layers["services"]["total"], 2)
        vendor = [p for p in layers["services"]["pins"] if p["kind"] == "vendor"][0]
        self.assertAlmostEqual(vendor["x_pct"], 10.61, places=2)
        self.assertIn("world:eglink 36695d33", vendor["source"])
        # Vendor 256389 has no world-layer NPC row: no dead /npcs/ link.
        self.assertIsNone(vendor["href"])


class RenderTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.client = str(Path(self.tmp.name) / "client.sqlite")
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_client(self.client)
        make_world(self.world)
        self.conn = sqlite3.connect(self.client); self.conn.row_factory = sqlite3.Row
        self.wconn = sqlite3.connect(self.world); self.wconn.row_factory = sqlite3.Row
        self.data = zone_map.collect_zone_map(self.conn, self.wconn, 44)
        self.assertIsNotNone(self.data)

    def tearDown(self):
        self.conn.close(); self.wconn.close(); self.tmp.cleanup()

    def test_art_render_captions_cap_and_table(self):
        html = zone_map.render_zone_map_html(
            self.data, set(zone_map.LAYER_IDS), has_art=True, zone_id=44)
        self.assertIn('<img src="/map-art/1433.png"', html)
        self.assertIn("art: client 1.60.1.71542 (display-only)", html)
        self.assertIn("world:questie 5a68449a (target 1.60.1.69893)", html)
        self.assertIn("not all pins shown", html)
        self.assertIn("pins: client 1.60.1.71542 TaxiNodes", html)
        # Map drawing is capped at 120, the table still lists pin index 149.
        self.assertIn('id="pin-givers-777-149-row"', html)
        self.assertIn("Foreman Oslow", html)
        self.assertIn("/npcs/341", html)
        self.assertNotIn("http://", html)
        self.assertNotIn("https://", html)

    def test_schematic_fallback_and_filter(self):
        html = zone_map.render_zone_map_html(
            self.data, {"givers"}, has_art=False, zone_id=44)
        self.assertIn("map art unavailable", html)
        self.assertIn("Foreman Oslow", html)
        self.assertNotIn("Lakeshire, Redridge", html)  # flight layer filtered out
        self.assertIn("pins=givers", html)  # chip links keep selection state


class HttpTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.client = str(root / "client.sqlite")
        self.world = str(root / "world.sqlite")
        self.eg = str(root / "eg.sqlite")
        self.an = str(root / "an.sqlite")
        make_client(self.client); make_world(self.world)
        make_eglink(self.eg); make_annot(self.an)
        art_dir = root / "maps" / "zone" / "art"
        art_dir.mkdir(parents=True)
        (art_dir / "1433.png").write_bytes(b"\x89PNG-fake")
        self.server = make_server(
            self.client, str(root / "audit.jsonl"), "127.0.0.1", 0,
            world_db=self.world, eglink_db=self.eg, annot_db=self.an,
            map_art_dir=str(root / "maps"))
        self.port = self.server.server_address[1]
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.server.shutdown(); self.server.server_close()
        self.thread.join(timeout=5)
        self.tmp.cleanup()

    def _get(self, path):
        try:
            with urllib.request.urlopen(
                    f"http://127.0.0.1:{self.port}{path}", timeout=5) as resp:
                return resp.status, resp.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode("utf-8", "replace")

    def test_zone44_page(self):
        status, body = self._get("/zones/44")
        self.assertEqual(status, 200)
        self.assertIn("Redridge Mountains", body)
        self.assertIn('/map-art/1433.png', body)
        self.assertIn("art: client 1.60.1.71542 (display-only)", body)
        self.assertIn("Foreman Oslow", body)
        self.assertIn("Deadmines", body)
        self.assertIn('id="quest-89"', body)

    def test_zone44_pin_filter(self):
        status, body = self._get("/zones/44?pins=givers")
        self.assertEqual(status, 200)
        self.assertIn("Foreman Oslow", body)
        self.assertNotIn("Lakeshire, Redridge", body)

    def test_map_art_route(self):
        status, _body = self._get("/map-art/1433.png")
        self.assertEqual(status, 200)
        status, _body = self._get("/map-art/9999.png")
        self.assertEqual(status, 404)

    def test_area_not_in_client_table_and_unknown_404(self):
        status, body = self._get("/zones/1585")
        self.assertEqual(status, 200)
        self.assertIn("area_not_in_client_table", body)
        status, body = self._get("/zones/999999")
        self.assertEqual(status, 404)

    def test_quest_sort_zone(self):
        status, body = self._get("/zones/-263")
        self.assertEqual(status, 200)
        self.assertIn("quest-sort category", body)


if __name__ == "__main__":
    unittest.main()
