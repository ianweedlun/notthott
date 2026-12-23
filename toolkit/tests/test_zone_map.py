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
        conn.execute("INSERT INTO AreaTable VALUES (17, 'The Barrens', 1, 0)")
        conn.execute("INSERT INTO AreaTable VALUES (1519, 'Stormwind City', 0, 0)")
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
        # Option-(b) fixtures: suffix attribution, not region-box.
        conn.execute("INSERT INTO TaxiNodes VALUES (6, 'Ironforge, Dun Morogh', -9429.0996, -2231.3999, 0.0, 0)")
        conn.execute("INSERT INTO TaxiNodes VALUES (7, 'Crossroads, The Barrens', -9429.0996, -2231.3999, 0.0, 1)")
        conn.execute("INSERT INTO TaxiNodes VALUES (8, 'Stormwind, Elwynn', -9429.0996, -2231.3999, 0.0, 0)")
        conn.execute("INSERT INTO TaxiNodes VALUES (9, 'Northshire Abbey', -9429.0996, -2231.3999, 0.0, 0)")
        conn.execute("INSERT INTO UiMap VALUES (1413, 'The Barrens', 1414, 3)")
        conn.execute(
            "INSERT INTO UiMapAssignment VALUES (2, 1413, 17, 0, 0, 1, 1, ?, ?, -1e6, ?, ?, 1e6, 0, 1)",
            (r[0], r[1], r[2], r[3]))
        # Stormwind City (1519) assignment reusing the Redridge box, so
        # the double-sourced services pins test can render zone 1519.
        conn.execute("INSERT INTO UiMap VALUES (1519, 'Stormwind City', 1415, 3)")
        conn.execute(
            "INSERT INTO UiMapAssignment VALUES (3, 1519, 1519, 0, 0, 1, 1, ?, ?, -1e6, ?, ?, 1e6, 0, 2)",
            (r[0], r[1], r[2], r[3]))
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
            CREATE TABLE import_meta(key TEXT PRIMARY KEY, value TEXT,
                                     source TEXT, source_commit TEXT,
                                     target_build TEXT, retrieved_at TEXT);
            CREATE TABLE quests(id INTEGER PRIMARY KEY, title TEXT, level INTEGER,
                                zone INTEGER, giver_npcs TEXT, finisher_npcs TEXT);
            CREATE TABLE npcs(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT);
            CREATE TABLE objects(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT);
            ALTER TABLE npcs ADD COLUMN level INTEGER;
            ALTER TABLE objects ADD COLUMN quest_ids TEXT;
            """)
        conn.execute("INSERT INTO import_meta(key, value, source, source_commit, target_build, retrieved_at) VALUES ('source_commit', '5a68449a377a079b', 'questie', '5a68449a377a079b', '1.60.1.69893', '2026-12-22')")
        conn.execute("INSERT INTO import_meta(key, value, source, source_commit, target_build, retrieved_at) VALUES ('target_build', '1.60.1.69893', 'questie', '5a68449a377a079b', '1.60.1.69893', '2026-12-22')")
        conn.execute("INSERT INTO quests VALUES (89, 'The Everstill Bridge', 17, 44, '[341, 342]', '[341]')")
        conn.execute("INSERT INTO quests VALUES (999, 'Ghost Quest', 10, 1585, '[]', '[]')")
        many = json.dumps({"44": [[float(i % 90), float(i % 80)] for i in range(150)]})
        conn.execute("INSERT INTO npcs(id, name, zone, spawns) VALUES (341, 'Foreman Oslow', 44, ?)",
                     (json.dumps({"44": [[27.05, 48.64], [28.0, 49.0]]}),))
        conn.execute("INSERT INTO npcs(id, name, zone, spawns) VALUES (342, 'Martie Jainrose', 10, ?)",
                     (json.dumps({"10": [[16.77, 46.33]]}),))
        conn.execute("INSERT INTO npcs(id, name, zone, spawns) VALUES (6727, 'Innkeeper Brianna', 44, ?)",
                     (json.dumps({"44": [[21.92, 44.82]]}),))
        # Innkeeper Allison (6740): double-sourced on zone 1519 -- the
        # world layer has her as an innkeeper, eglink as a vendor.
        conn.execute("INSERT INTO npcs(id, name, zone, spawns) VALUES (6740, 'Innkeeper Allison', 1519, ?)",
                     (json.dumps({"1519": [[60.39, 75.27]]}),))
        conn.execute("INSERT INTO npcs(id, name, zone, spawns) VALUES (777, 'Many Points', 44, ?)", (many,))
        conn.execute("INSERT INTO quests VALUES (1000, 'Many Quest', 20, 44, '[777]', '[]')")
        # Card C record-map fixtures: multi-zone NPC (44 x2 + 17 x1),
        # no-spawn NPC/object, and an object with one Redridge spawn.
        conn.execute("INSERT INTO npcs(id, name, zone, spawns) VALUES (900, 'Multi Zone', 44, ?)",
                     (json.dumps({"44": [[10.0, 20.0], [11.0, 21.0]],
                                  "17": [[30.0, 40.0]]}),))
        conn.execute("INSERT INTO npcs(id, name, zone, spawns) VALUES (901, 'Nowhere Spy', 44, NULL)")
        conn.execute("INSERT INTO objects(id, name, zone, spawns) VALUES (555, 'Test Chest', 44, ?)",
                     (json.dumps({"44": [[12.5, 22.5]]}),))
        conn.execute("INSERT INTO objects(id, name, zone, spawns) VALUES (556, 'Phantom Chest', 44, '{}')")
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
        conn.execute("INSERT INTO vendors VALUES (6740, 'Innkeeper Allison', ?)",
                     (json.dumps([{"uiMap": 1519, "mapX": 0.6022, "mapY": 0.7542}]),))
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
        self.assertIn("enders", zone_map.LAYER_IDS)
        # Canonical LAYER_DEFS order: enders right after givers.
        self.assertEqual(zone_map.LAYER_IDS[:2], ("givers", "enders"))

    def test_parse_focus(self):
        self.assertEqual(zone_map.parse_focus("npc-288"), ("npc", 288))
        self.assertEqual(zone_map.parse_focus("taxinode-5"), ("taxinode", 5))
        # Canonical flight key is taxi-<TaxiNodeId>; taxinode- is an
        # accepted alias and both normalise to the same kind.
        self.assertEqual(zone_map.parse_focus("taxi-5"), ("taxinode", 5))
        self.assertEqual(zone_map.parse_focus("taxi-abc"), ("taxinode", None))
        self.assertEqual(zone_map.parse_focus("npc-abc"), ("npc", None))
        self.assertIsNone(zone_map.parse_focus("bogus-1"))
        self.assertIsNone(zone_map.parse_focus(None))

    def test_openapi_zone_contract_matches_shipped_map(self):
        # RED-1 (QA-UX-ROUND-20): the /zones/{zoneId} contract must
        # document every shipped layer (enders included) and the
        # focus param with the accepted flight key, and the served
        # generated spec must agree with the YAML source.
        try:
            import yaml
        except ImportError:
            self.skipTest("PyYAML unavailable; openapi contract not checked")
        toolkit = Path(__file__).resolve().parents[1]
        spec = yaml.safe_load(
            (toolkit / "openapi.yaml").read_text(encoding="utf-8"))
        served = json.loads(
            (toolkit / "notthott" / "data" / "openapi.json").read_text(
                encoding="utf-8"))
        self.assertEqual(served, spec)
        params = {p["name"]: p for p in
                  spec["paths"]["/zones/{zoneId}"]["get"]["parameters"]}
        pins_desc = params["pins"]["description"]
        for layer_id in zone_map.LAYER_IDS:
            self.assertIn(layer_id, pins_desc)
        self.assertIn("focus", params)
        focus_desc = params["focus"]["description"]
        self.assertIn("taxi-<TaxiNodeId>", focus_desc)
        self.assertIn("taxinode-<id>", focus_desc)
        self.assertIn("npc-<npcId>", focus_desc)
        self.assertIn("no pin with that focus id exists in any", focus_desc)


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
        # Enders mirror givers via finisher_npcs: quest 89 finishes at
        # NPC 341 (2 spawn points in zone 44).
        self.assertEqual(layers["enders"]["total"], 2)
        self.assertEqual(layers["enders"]["pins"][0]["kind"], "quest ender")
        self.assertEqual(layers["enders"]["pins"][0]["id"], 341)

    def test_flight_attribution_option_b(self):
        # Barrens: Crossroads (suffix The Barrens) yes; Ironforge node
        # shares the region box but its suffix is Dun Morogh -> no.
        data = zone_map.collect_zone_map(self.conn, self.wconn, 17)
        layers = self._layers(data)
        names = [p["name"] for p in layers["flight-masters"]["pins"]]
        self.assertIn("Crossroads, The Barrens", names)
        self.assertNotIn("Ironforge, Dun Morogh", names)
        self.assertNotIn("Stormwind, Elwynn", names)
        # Unresolved nodes are excluded and counted in the layer note:
        # nodes 99 + 9 (no suffix) and 6 (suffix area absent here) of 6.
        note = layers["flight-masters"]["note"]
        self.assertIn("3 of 6 TaxiNodes excluded", note)
        self.assertIn("faction-specific", note)
        # Stormwind City must not claim Elwynn's node under (b), and
        # Elwynn claims it exactly once (suffix Elwynn -> Elwynn Forest).
        sw_pins, _info = zone_map._flight_pins(self.conn, REDRIDGE_REGION, 1519)
        self.assertEqual([p["name"] for p in sw_pins], [])
        el_pins, _info = zone_map._flight_pins(self.conn, REDRIDGE_REGION, 12)
        self.assertEqual([p["name"] for p in el_pins], ["Stormwind, Elwynn"])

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
        self.assertIn("art: client 1.60.1.71619 (display-only)", html)
        self.assertIn("world:questie 5a68449a (target 1.60.1.69893)", html)
        self.assertIn("not all pins shown", html)
        self.assertIn("pins: client 1.60.1.71619 TaxiNodes", html)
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
        # Schematic: no zoom controls, no pan/zoom transform script.
        self.assertNotIn("data-zoom-in", html)
        self.assertNotIn("zone-zoom-inner", html)
        self.assertIn('class="pin-hit"', html)
        self.assertIn('r="3.4"', html)  # schematic hit radius (24px at 390px)

    def test_zoom_controls_and_pin_card_with_art(self):
        html = zone_map.render_zone_map_html(
            self.data, set(zone_map.LAYER_IDS), has_art=True, zone_id=44)
        self.assertIn("zone-zoom-inner", html)
        self.assertIn("data-zoom-in", html)
        self.assertIn("data-zoom-out", html)
        self.assertIn("data-zoom-reset", html)
        self.assertIn('aria-live="polite"', html)
        self.assertIn("Zoom 100%", html)
        self.assertIn("scale(", html)
        self.assertIn("dblclick", html)
        self.assertIn("Escape", html)
        # Art hit target: r=34 layer-px -> 24.3px diameter at 358px column.
        self.assertIn('r="34.0"', html)
        # Pin cards: data attrs on pins, focusable <g> pins, card script.
        self.assertIn("data-pin-kind=", html)
        self.assertIn("data-pin-missing=", html)
        self.assertIn('tabindex="0"', html)
        self.assertIn("notthott-tip", html)
        self.assertIn("Not available in this build", html)

    def test_pin_count_parity_chip_map_table(self):
        import re as _re
        html = zone_map.render_zone_map_html(
            self.data, set(zone_map.LAYER_IDS), has_art=True, zone_id=44)
        layers = {l["id"]: l for l in self.data["layers"]}
        for layer_id, layer in layers.items():
            if layer_id == "rares" and \
                    layer.get("rare_state") == "unavailable":
                # No oracle wired in this fixture: chip says so
                # explicitly (brief §5 unavailable state, never zero).
                self.assertIn(f'{layer["label"]} unavailable', html)
                self.assertEqual(layer["total"], 0, layer_id)
            elif layer_id == "rares":
                # Brief §5 chip contract: rares counts listed NPCs,
                # not spawn-point pins, so the chip carries the
                # listed/drawn/no-spawn breakdown instead of the pin
                # total. Map/table parity below still pins `total`.
                chip = _re.search(
                    rf'{_re.escape(layer["label"])} (\d+) listed / '
                    rf'(\d+) drawn / (\d+) no-spawn', html)
                self.assertIsNotNone(chip, layer_id)
                self.assertEqual(int(chip.group(1)),
                                 layer["rare_listed"], layer_id)
                self.assertEqual(int(chip.group(2)),
                                 layer["rare_drawn"], layer_id)
                self.assertEqual(int(chip.group(3)),
                                 len(layer["rare_no_spawn"]), layer_id)
            else:
                chip = _re.search(
                    rf'{_re.escape(layer["label"])} (\d+)', html)
                self.assertIsNotNone(chip, layer_id)
                self.assertEqual(int(chip.group(1)), layer["total"],
                                 layer_id)
            map_pins = len(_re.findall(rf'id="pin-{layer_id}-\d+-\d+"', html))
            self.assertEqual(map_pins, min(layer["total"], 120), layer_id)
            table_rows = len(_re.findall(rf'id="pin-{layer_id}-\d+-\d+-row"', html))
            self.assertEqual(table_rows, layer["total"], layer_id)

    def _expected_count_line(self, selected):
        from collections import Counter
        counts = Counter()
        for layer in self.data["layers"]:
            if layer["id"] not in selected:
                continue
            for pin in layer["pins"]:
                counts[pin["kind"]] += 1
        if not counts:
            return "0 pins"
        parts = " · ".join(
            f"{n} {kind}{'' if n == 1 else 's'}"
            for kind, n in sorted(counts.items(), key=lambda kv: -kv[1]))
        return f"{sum(counts.values())} pins — {parts}"

    def test_density_s2_count_line_and_one_disclosure(self):
        html = zone_map.render_zone_map_html(
            self.data, set(zone_map.LAYER_IDS), has_art=True, zone_id=44)
        # Count line is computed from the rendered (layer-filtered) rows.
        self.assertIn(
            f'<p class="zone-pin-counts">'
            f'{self._expected_count_line(set(zone_map.LAYER_IDS))}</p>', html)
        # Exactly one closed disclosure holds the pin table + layer notes.
        self.assertEqual(html.count("<details>"), 1)
        self.assertIn(
            "<details><summary>Full pin table and map provenance</summary>",
            html)
        head, _, tail = html.partition("<details>")
        # Primary path: map figure, zoom controls, count line, and the
        # layer provenance tokens stay visible before the disclosure.
        self.assertIn('<img src="/map-art/1433.png"', head)
        self.assertIn("data-zoom-in", head)
        self.assertIn("zone-pin-counts", head)
        self.assertIn("world:questie 5a68449a (target 1.60.1.69893)", head)
        self.assertIn("art: client 1.60.1.71619 (display-only)", head)
        # Behind the disclosure: layer notes, truncated note, full table.
        self.assertNotIn("TaxiNodes excluded", head)
        self.assertIn("TaxiNodes excluded", tail)
        self.assertIn("not all pins shown", tail)
        self.assertIn('id="pin-givers-777-149-row"', tail)
        self.assertLess(html.index("<details>"),
                        html.index('class="zone-pin-table"'))
        self.assertGreater(html.index("</details>"),
                           html.index('id="pin-givers-777-149-row"'))

    def test_density_s2_count_line_reflects_layer_filter(self):
        html = zone_map.render_zone_map_html(
            self.data, {"givers"}, has_art=True, zone_id=44)
        import re as _re
        match = _re.search(r'<p class="zone-pin-counts">(.*?)</p>', html)
        self.assertIsNotNone(match)
        self.assertEqual(
            match.group(1), self._expected_count_line({"givers"}))
        self.assertNotIn("quest ender", match.group(1))

    def test_density_s2_empty_selection_keeps_empty_state_visible(self):
        html = zone_map.render_zone_map_html(
            self.data, set(), has_art=True, zone_id=44)
        self.assertIn('<p class="zone-pin-counts">0 pins</p>', html)
        head = html.partition("<details>")[0]
        self.assertIn(
            "No pins in the selected layers for this zone.", head)

    def test_focus_highlight_and_notes(self):
        html = zone_map.render_zone_map_html(
            self.data, {"givers", "enders"}, has_art=True, zone_id=44,
            focus=("npc", 341), focus_raw="npc-341")
        self.assertIn("pin-focused", html)
        self.assertIn("pin-focused-row", html)
        self.assertIn("Focused pin:", html)
        self.assertIn('id="pin-givers-341-0"', html)
        # Focus in an unselected layer: explicit note, no highlight row.
        html2 = zone_map.render_zone_map_html(
            self.data, {"givers"}, has_art=True, zone_id=44,
            focus=("taxinode", 5), focus_raw="taxinode-5")
        self.assertIn("not selected by ?pins=", html2)
        self.assertNotIn("pin-focused-row", html2)
        # Unknown focus id: explicit note (page is still 200 at HTTP layer).
        html3 = zone_map.render_zone_map_html(
            self.data, {"givers"}, has_art=True, zone_id=44,
            focus=("npc", 999999), focus_raw="npc-999999")
        self.assertIn("No pin for npc-999999 on this map", html3)
        # YELLOW-2: flight masters are reachable via the canonical
        # taxi-<TaxiNodeId> key (QA-UX-ROUND-20 tried taxi-25 on the
        # live Barrens page and got the no-match note).
        html4 = zone_map.render_zone_map_html(
            self.data, {"flight-masters"}, has_art=True, zone_id=44,
            focus=zone_map.parse_focus("taxi-5"), focus_raw="taxi-5")
        self.assertIn("pin-focused-row", html4)
        self.assertIn('id="pin-flight-masters-5-0"', html4)
        self.assertIn("Focused pin: Lakeshire, Redridge", html4)
        self.assertNotIn("No pin for taxi-5 on this map", html4)

    def test_cropped_webp_art_render(self):
        html = zone_map.render_zone_map_html(
            self.data, {"givers"}, has_art=True, zone_id=44,
            art_ext="webp", art_cropped=True)
        self.assertIn('<img src="/map-art/1433.webp"', html)
        self.assertIn("width:100%;height:100%", html)
        self.assertIn('width="1002" height="668"', html)


class RecordMapTests(unittest.TestCase):
    """Maps v1 Card C: per-record spawn mini-maps."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.client = str(Path(self.tmp.name) / "client.sqlite")
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_client(self.client)
        make_world(self.world)
        self.conn = sqlite3.connect(self.client); self.conn.row_factory = sqlite3.Row
        self.wconn = sqlite3.connect(self.world); self.wconn.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close(); self.wconn.close(); self.tmp.cleanup()

    def test_collect_counts_and_primary_group(self):
        data = zone_map.collect_record_map(self.conn, self.wconn, "npc", 341)
        self.assertEqual(data["state"], "ok")
        self.assertEqual(data["total_points"], 2)
        self.assertEqual(len(data["pins"]), 2)
        self.assertEqual(data["primary"]["zones"][0]["zone_id"], 44)
        self.assertEqual(data["resolved"]["uimap_id"], 1433)
        obj = zone_map.collect_record_map(self.conn, self.wconn, "object", 555)
        self.assertEqual((obj["state"], len(obj["pins"])), ("ok", 1))

    def test_no_spawn_state(self):
        for kind, ident in (("npc", 901), ("object", 556)):
            data = zone_map.collect_record_map(self.conn, self.wconn, kind, ident)
            self.assertEqual(data["state"], "no_spawns", (kind, ident))
            html = zone_map.render_record_map_html(data, has_art=True)
            self.assertIn("No spawn points in the world layer", html)
            self.assertNotIn('id="pin-spawns', html)
            self.assertIn("world:questie 5a68449a (target 1.60.1.69893)", html)

    def test_multi_zone_note_and_counts(self):
        data = zone_map.collect_record_map(self.conn, self.wconn, "npc", 900)
        self.assertEqual(data["state"], "ok")
        self.assertEqual(data["total_points"], 3)
        self.assertEqual(len(data["pins"]), 2)  # primary zone 44 only
        html = zone_map.render_record_map_html(data, has_art=False)
        self.assertIn("also has spawn points in other zones", html)
        self.assertIn("The Barrens (zone 17) — 1 point", html)
        self.assertIn("Redridge Mountains", html)
        import re as _re
        self.assertEqual(len(_re.findall(r'id="pin-spawns-900-\d+"', html)), 2)
        self.assertEqual(len(_re.findall(r'id="pin-spawns-900-\d+-row"', html)), 2)

    def test_render_focus_and_provenance(self):
        data = zone_map.collect_record_map(self.conn, self.wconn, "npc", 341)
        html = zone_map.render_record_map_html(
            data, has_art=True,
            focus=zone_map.parse_focus("npc-341"), focus_raw="npc-341")
        self.assertIn("pin-focused-row", html)
        self.assertIn('id="pin-spawns-341-0"', html)
        self.assertIn('id="pin-spawns-341-0-row"', html)
        self.assertIn("art: client 1.60.1.71619 (display-only)", html)
        self.assertIn("pins: world:questie 5a68449a (target 1.60.1.69893)", html)
        self.assertIn("data-zoom-in", html)
        self.assertIn('aria-live="polite"', html)
        # Unknown / wrong-kind focus ids: honest note, no highlight.
        for raw in ("npc-999999", "object-341"):
            html2 = zone_map.render_record_map_html(
                data, has_art=True, focus=zone_map.parse_focus(raw),
                focus_raw=raw)
            self.assertIn(f"No pin for {raw} on this map", html2)
            self.assertNotIn("pin-focused-row", html2)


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

    def test_focus_deep_links_http(self):
        status, body = self._get("/zones/44?pins=givers,enders&focus=npc-341")
        self.assertEqual(status, 200)
        self.assertIn("pin-focused-row", body)
        self.assertIn("focus=npc-341", body)  # chips preserve focus
        status, body = self._get("/zones/44?focus=npc-999999")
        self.assertEqual(status, 200)
        self.assertIn("No pin for npc-999999 on this map", body)
        status, body = self._get("/zones/44?pins=givers&focus=taxinode-5")
        self.assertEqual(status, 200)
        self.assertIn("not selected by ?pins=", body)
        # YELLOW-2: the canonical taxi-<nodeId> key highlights the
        # flight pin when its layer is selected; the taxinode- alias
        # behaves the same.
        status, body = self._get("/zones/44?pins=flight-masters&focus=taxi-5")
        self.assertEqual(status, 200)
        self.assertIn("pin-focused-row", body)
        self.assertIn('id="pin-flight-masters-5-0"', body)
        self.assertIn("Focused pin: Lakeshire, Redridge", body)
        self.assertNotIn("No pin for taxi-5 on this map", body)
        status, body = self._get(
            "/zones/44?pins=flight-masters&focus=taxinode-5")
        self.assertEqual(status, 200)
        self.assertIn("pin-focused-row", body)

    def test_zone1519_duplicate_service_pin_ids_unique(self):
        # YELLOW-1 (QA-UX-ROUND-20): Innkeeper Allison (6740) is
        # double-sourced -- innkeeper via world:questie and vendor
        # via world:eglink, both point_index 0 -- so the bare anchor
        # pin-services-6740-0 (and its -row) must not repeat.
        import re as _re
        status, body = self._get("/zones/1519?pins=services")
        self.assertEqual(status, 200)
        self.assertIn("Innkeeper Allison", body)
        self.assertIn("world:questie", body)
        self.assertIn("world:eglink", body)
        pin_ids = _re.findall(r'id="(pin-[^"]+)"', body)
        self.assertEqual(len(pin_ids), len(set(pin_ids)))
        service_ids = [i for i in pin_ids if i.startswith("pin-services-6740-")]
        self.assertEqual(len(service_ids), 4)  # 2 pins + 2 rows
        self.assertEqual(len(set(service_ids)), 4)
        self.assertNotIn('id="pin-services-6740-0"', body)
        self.assertNotIn('id="pin-services-6740-0-row"', body)
        # Both sources keep their own labelled pin (honest double pin).
        self.assertTrue(any("questie" in i for i in service_ids))
        self.assertTrue(any("eglink" in i for i in service_ids))

    def test_barrens_flight_page(self):
        status, body = self._get("/zones/17")
        self.assertEqual(status, 200)
        self.assertIn("Crossroads, The Barrens", body)
        self.assertNotIn("Ironforge, Dun Morogh", body)
        self.assertIn("TaxiNodes excluded", body)

    def test_record_spawn_maps_http(self):
        import re as _re
        # NPC with 2 spawns in zone 44: art figure + anchors + table.
        status, body = self._get("/npcs/341")
        self.assertEqual(status, 200)
        self.assertIn("Spawn map", body)
        self.assertIn('/map-art/1433.png', body)
        self.assertIn("art: client 1.60.1.71542 (display-only)", body)
        self.assertIn("pins: world:questie 5a68449a (target 1.60.1.69893)", body)
        self.assertEqual(len(_re.findall(r'id="pin-spawns-341-\d+"', body)), 2)
        self.assertEqual(len(_re.findall(r'id="pin-spawns-341-\d+-row"', body)), 2)
        # JS-off parity: SSR svg + table present without any script run.
        self.assertIn('<svg viewBox="0 0 1002 668"', body)
        self.assertIn("the no-JS equivalent of the map", body)
        # Object page with spawns.
        status, body = self._get("/objects/555")
        self.assertEqual(status, 200)
        self.assertEqual(len(_re.findall(r'id="pin-spawns-555-\d+"', body)), 1)
        # Multi-zone NPC: primary map plus corrected other-zone note.
        status, body = self._get("/npcs/900")
        self.assertEqual(status, 200)
        self.assertIn("also has spawn points in other zones", body)
        self.assertIn("The Barrens (zone 17) — 1 point", body)
        self.assertEqual(len(_re.findall(r'id="pin-spawns-900-\d+"', body)), 2)
        # No-spawn states on both kinds.
        for path in ("/npcs/901", "/objects/556"):
            status, body = self._get(path)
            self.assertEqual(status, 200, path)
            self.assertIn("No spawn points in the world layer", body)
            self.assertNotIn('id="pin-spawns', body)
        # Focus deep links on record pages.
        status, body = self._get("/npcs/341?focus=npc-341")
        self.assertEqual(status, 200)
        self.assertIn("pin-focused-row", body)
        status, body = self._get("/npcs/341?focus=npc-999999")
        self.assertEqual(status, 200)
        self.assertIn("No pin for npc-999999 on this map", body)

    def test_image_size_probe(self):
        from notthott.server import SliceHandler as _H
        probe = getattr(_H, "_image_size", None)
        self.assertIsNotNone(probe)
        root = Path(self.tmp.name)
        png = root / "x.png"
        png.write_bytes(b"\x89PNG\r\n\x1a\n" + (13).to_bytes(4, "big") + b"IHDR"
                        + (1002).to_bytes(4, "big") + (668).to_bytes(4, "big")
                        + b"\x08\x02\x00\x00\x00")
        self.assertEqual(probe(png), (1002, 668))
        webp = root / "x.webp"
        # VP8 lossy header for 1002x668 (mirrors the sidecar encoder).
        webp.write_bytes(b"RIFF\x00\x00\x00\x00WEBPVP8 " + b"\x00\x00\x00\x00"
                         + b"\x70\x7c\x06\x9d\x01\x2a\xea\x03\x9c\x02")
        self.assertEqual(probe(webp), (1002, 668))


if __name__ == "__main__":
    unittest.main()
