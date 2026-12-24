"""Synthetic tests for /zones/{id} level-range line + /api/v1/zones/{id}.level_range (Z2)."""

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

try:
    import yaml
    from jsonschema import validate
except ImportError:  # pragma: no cover
    yaml = None
    validate = None

from notthott import zone_levels_surface  # noqa: E402
from notthott.server import make_server  # noqa: E402
from notthott.zones_surface import _zone_record  # noqa: E402
from test_notthott import make_db  # noqa: E402


def _make_client_db(path: str) -> None:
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
        for area_id, name, parent in (
            (12, "Synthetic Zone 12", 0),
            (16593, "Synthetic Zone 16593", 0),
            (1519, "Synthetic Zone 1519", 0),
            (19, "Synthetic Zone 19", 12),
            (491, "Synthetic Zone 491", 0),
            (21, "Synthetic Zone 21", 0),
        ):
            conn.execute(
                "INSERT INTO AreaTable VALUES (?, ?, 0, ?)",
                (area_id, name, parent),
            )
        conn.execute("INSERT INTO QuestSort VALUES (263, 'Synthetic Sort')")
        conn.execute("INSERT INTO UiMap VALUES (1429, 'Synthetic Map 12', 0, 3)")
        conn.execute(
            "INSERT INTO UiMapAssignment VALUES (1, 1429, 12, 0, 0, 1, 1, -100, -100, 0, 100, 100, 0, 0, 0)"
        )
        conn.commit()
    finally:
        conn.close()


def _make_world_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript("""
            CREATE TABLE import_meta(key TEXT PRIMARY KEY, value TEXT,
                                     source TEXT, source_commit TEXT,
                                     target_build TEXT, retrieved_at TEXT);
            CREATE TABLE quests(id INTEGER PRIMARY KEY, title TEXT, level INTEGER,
                                zone INTEGER, giver_npcs TEXT, finisher_npcs TEXT);
            CREATE TABLE npcs(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER,
                              spawns TEXT, level INTEGER);
            CREATE TABLE objects(id INTEGER PRIMARY KEY, name TEXT, zone INTEGER,
                                 spawns TEXT, quest_ids TEXT);
        """)
        conn.execute(
            "INSERT INTO quests VALUES (1, 'Synthetic Quest', 10, 1585, '[]', '[]')"
        )
        conn.commit()
    finally:
        conn.close()


def _make_oracle_db(path: str, *, rules_version: str = "1.4", empty: bool = False) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript("""
            CREATE TABLE oracle_meta (key TEXT PRIMARY KEY, value TEXT);
            CREATE TABLE oracle_zone_levels (
                area_id INTEGER PRIMARY KEY,
                ui_map_id INTEGER,
                min_level INTEGER NOT NULL,
                max_level INTEGER NOT NULL,
                method TEXT NOT NULL,
                derivation TEXT NOT NULL,
                label TEXT NOT NULL,
                attribution TEXT NOT NULL,
                tier TEXT NOT NULL,
                formula TEXT NOT NULL,
                sample_n INTEGER NOT NULL,
                inputs_json TEXT NOT NULL,
                source_commit TEXT,
                source_build TEXT,
                retrieved_at TEXT,
                rules_version TEXT NOT NULL
            );
            CREATE TABLE oracle_conflicts (
                kind TEXT NOT NULL,
                entity_id INTEGER NOT NULL,
                field TEXT NOT NULL,
                chosen_layer TEXT NOT NULL,
                chosen_value TEXT,
                chosen_build TEXT,
                other_layer TEXT NOT NULL,
                other_value TEXT,
                other_build TEXT,
                rules_version TEXT NOT NULL
            );
        """)
        meta_inputs = json.dumps({
            "questie": {"build": "1.60.1.69893"},
            "polestar": {"build": "1.60.1.71346"},
            "eglink": {"build": "1.60.1.71542"},
        })
        meta_counters = json.dumps({
            "zone_levels_areas_covered": "5/6",
            "zone_levels_rows": 5,
        })
        rows_meta = json.dumps({"oracle_zone_levels": 5})
        conn.execute("INSERT INTO oracle_meta VALUES ('rules_version', ?)", (rules_version,))
        conn.execute("INSERT INTO oracle_meta VALUES ('generated_at', '2026-12-23T00:00:00+00:00')")
        conn.execute("INSERT INTO oracle_meta VALUES ('inputs_json', ?)", (meta_inputs,))
        conn.execute("INSERT INTO oracle_meta VALUES ('meta_counters_json', ?)", (meta_counters,))
        conn.execute("INSERT INTO oracle_meta VALUES ('rows_json', ?)", (rows_meta,))

        if not empty:
            rows = [
                (
                    12, 1429, 1, 10, "anchor_wiki", "wiki_fact", "warcraft_wiki_curated",
                    "Warcraft Wiki CC BY-SA 4.0 (facts only) — https://warcraft.wiki.gg/wiki/Zones_by_level_(original)",
                    "anchor", "anchor", 0,
                    json.dumps({"subtree_areas": 5, "expl_positive": 3, "quests": 20, "npcs": 10,
                                "quest_level_src": {"world:questie": 20}, "npc_level_src": {"world:questie": 10}}),
                    "109698d4c5ec", "1.60.1.71542", "2026-12-22T00:00:00+00:00", rules_version,
                ),
                (
                    16593, 2521, 3, 12, "anchor_client", "extracted_client", "client_derived_exploration_levels",
                    "AreaTable.ExplorationLevel min/max over subzones, build 1.60.1.71542",
                    "anchor", "anchor", 0,
                    json.dumps({"subtree_areas": 24, "expl_positive": 23, "quests": 12, "npcs": 0,
                                "quest_level_src": {"world:polestar": 12}, "npc_level_src": {}}),
                    "109698d4c5ec", "1.60.1.71542", "2026-12-22T00:00:00+00:00", rules_version,
                ),
                (
                    1519, None, 18, 60, "derived_quest_levels", "derived_quest_aggregation", "quest_levels_subtree",
                    "Derived: 94 leveled quests in the zone subtree from the oracle synthesis (layers: world:questie 77, world:polestar 15, world:eglink 2), p15–p85 (n≥5, else min–max)",
                    "tier1", "p15-p85", 94,
                    json.dumps({"subtree_areas": 3, "expl_positive": 1, "quests": 94, "npcs": 279,
                                "quest_level_src": {"world:questie": 77, "world:polestar": 15, "world:eglink": 2},
                                "npc_level_src": {"world:questie": 279}}),
                    None, None, "2026-12-23T00:00:00+00:00", rules_version,
                ),
                (
                    19, None, 40, 40, "derived_client_exploration", "derived_client_exploration", "client_exploration_subtree",
                    "Derived: client AreaTable.ExplorationLevel over the zone subtree (p10–p90, n≥3, else min–max), build 1.60.1.71542",
                    "tier2", "min-max", 1,
                    json.dumps({"subtree_areas": 1, "expl_positive": 1, "quests": 0, "npcs": 0,
                                "quest_level_src": {}, "npc_level_src": {}}),
                    None, "1.60.1.71542", "2026-12-23T00:00:00+00:00", rules_version,
                ),
                (
                    491, None, 25, 31, "derived_npc_levels", "derived_npc_aggregation", "npc_levels_subtree",
                    "Derived: 41 NPCs in the zone subtree from the oracle synthesis (world:questie), p20–p80 (n≥5, else min–max)",
                    "tier1", "p20-p80", 41,
                    json.dumps({"subtree_areas": 1, "expl_positive": 0, "quests": 2, "npcs": 41,
                                "quest_level_src": {"world:questie": 2}, "npc_level_src": {"world:questie": 41}}),
                    None, None, "2026-12-23T00:00:00+00:00", rules_version,
                ),
            ]
            conn.executemany(
                "INSERT INTO oracle_zone_levels VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                rows,
            )
            conn.execute(
                "INSERT INTO oracle_conflicts VALUES (?,?,?,?,?,?,?,?,?,?)",
                ("zone_level", 12, "level_range", "anchor_wiki", "1-10", "1.60.1.71542",
                 "derived_client_exploration", "5-11", "1.60.1.71542", rules_version),
            )
        conn.commit()
    finally:
        conn.close()


class ZoneLevelSurfaceTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "client.sqlite")
        self.wdb = str(Path(self.tmp.name) / "world.sqlite")
        self.odb = str(Path(self.tmp.name) / "oracle.sqlite")
        _make_client_db(self.db)
        _make_world_db(self.wdb)
        _make_oracle_db(self.odb, rules_version="1.4", empty=False)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self.httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            world_db=self.wdb, oracle_db=self.odb, log_path=self.log,
        )
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)
        self.tmp.cleanup()

    def _get(self, path: str) -> tuple[int, str]:
        url = f"http://127.0.0.1:{self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.read().decode("utf-8")
        except urllib.error.HTTPError as exc:
            body = exc.read().decode("utf-8")
            exc.close()
            return exc.code, body

    def test_page_and_api_parity_all_methods(self):
        expected_lines = {
            12: "Levels 1–10 · derived — Warcraft Wiki (facts only, CC BY-SA 4.0)",
            16593: "Levels 3–12 · derived — client AreaTable.ExplorationLevel min/max over subzones (build 1.60.1.71542)",
            1519: "Levels 18–60 · derived — 94 quests in this zone (p15–p85)",
            19: "Level 40 · derived — client ExplorationLevel across 1 subarea (min–max, n=1)",
            491: "Levels 25–31 · derived — 41 NPCs in this zone (p20–p80)",
        }
        for zid, expected in expected_lines.items():
            status_html, html = self._get(f"/zones/{zid}")
            self.assertEqual(status_html, 200, zid)
            self.assertIn(expected, html, zid)
            self.assertIn("<details class=\"zone-level-prov\"><summary>Where this came from</summary>", html, zid)
            self.assertNotIn('href="#"', html, zid)

            status_api, body = self._get(f"/api/v1/zones/{zid}")
            self.assertEqual(status_api, 200, zid)
            rec = json.loads(body)
            lr = rec["level_range"]
            self.assertIsNotNone(lr, zid)
            self.assertEqual(lr["status"], "available")
            self.assertEqual(lr["layer"], "oracle:zone_levels")
            self.assertEqual(lr["rules_version"], "1.4")
            self.assertEqual(zone_levels_surface.format_level_range_line(lr), expected)

        # Conflict on zone 12 lives inside the drawer only, not before <details>.
        _, html_12 = self._get("/zones/12")
        before_details = html_12.split("<details", 1)[0]
        self.assertNotIn("Also derived from", before_details)
        self.assertIn("Also derived from client ExplorationLevel: 5–11 (1.60.1.71542)", html_12)
        self.assertIn(
            "world targets: questie 1.60.1.69893, polestar 1.60.1.71346, eglink 1.60.1.71542",
            html_12,
        )

    def test_not_derivable_and_existing_states(self):
        status_html, html = self._get("/zones/21")
        self.assertEqual(status_html, 200)
        self.assertIn("No level range can be derived for this zone", html)
        self.assertIn("5 of 6 areas have a derived range", html)
        self.assertIn("rules v1.4", html)
        self.assertNotIn("826 of 1,421", html)
        self.assertNotIn("Unavailable", html)

        # Absent oracle_meta counters -> honest unavailable message, never invented.
        absent_html = zone_levels_surface.render_zone_level_html({
            "state": "not_derivable",
            "meta": {"rules_version": "1.4", "client_build": "1.60.1.71619"},
        })
        self.assertIn("derived area count unavailable in oracle_meta", absent_html)
        self.assertIn("rules v1.4, live build 1.60.1.71619", absent_html)
        self.assertNotIn("826", absent_html)

        status_api, body = self._get("/api/v1/zones/21")
        self.assertEqual(status_api, 200)
        rec = json.loads(body)
        self.assertIsNone(rec["level_range"])
        self.assertIn("level_range", rec["missing"])
        self.assertEqual(rec["gaps"], ["no_uimap_assignment", "zone_level_not_derivable"])

        # area_not_in_client_table (1585) stays unchanged, no level-range block.
        st_1585, html_1585 = self._get("/zones/1585")
        self.assertEqual(st_1585, 200)
        self.assertNotIn("zone-level-range", html_1585)

        # Unknown zone -> 404 zone_not_found.
        st_404, body_404 = self._get("/api/v1/zones/999999")
        self.assertEqual(st_404, 404)
        self.assertEqual(json.loads(body_404)["gaps"], ["zone_not_found"])

    def test_unavailable_states_rules_and_empty(self):
        # rules_version < 1.4 -> unavailable
        old_odb = str(Path(self.tmp.name) / "oracle_v13.sqlite")
        _make_oracle_db(old_odb, rules_version="1.3", empty=False)
        oconn = sqlite3.connect(old_odb)
        try:
            info = zone_levels_surface.get_zone_level_range(oconn, 12)
            self.assertEqual(info["state"], "unavailable")
            self.assertIn("requires rules v1.4", zone_levels_surface.render_zone_level_html(info))
        finally:
            oconn.close()

        # empty table -> unavailable
        empty_odb = str(Path(self.tmp.name) / "oracle_empty.sqlite")
        _make_oracle_db(empty_odb, rules_version="1.4", empty=True)
        econn = sqlite3.connect(empty_odb)
        try:
            info = zone_levels_surface.get_zone_level_range(econn, 12)
            self.assertEqual(info["state"], "unavailable")
        finally:
            econn.close()

        # no oracle -> unavailable via _zone_record
        cconn = sqlite3.connect(self.db)
        cconn.row_factory = sqlite3.Row
        try:
            rec = _zone_record(cconn, 12, oracle=None)
            self.assertIsNotNone(rec)
            self.assertIsNone(rec["level_range"])
            self.assertIn("zone_level_layer_unavailable", rec["gaps"])
            self.assertNotIn("zone_level_not_derivable", rec["gaps"])
        finally:
            cconn.close()

    def test_openapi_schema_validates_zone_record_with_and_without_level_range(self):
        if yaml is None or validate is None:
            self.skipTest("PyYAML/jsonschema not installed")
        spec = yaml.safe_load(
            Path(__file__).resolve().parents[1].joinpath("openapi.yaml").read_text(encoding="utf-8")
        )
        schema = spec["components"]["schemas"]
        from test_openapi_contract import validate_schema
        for zid in (12, 1519, 19, 21):
            st, body = self._get(f"/api/v1/zones/{zid}")
            self.assertEqual(st, 200)
            validate_schema(json.loads(body), "ZoneRecord", schema)


if __name__ == "__main__":
    unittest.main()
