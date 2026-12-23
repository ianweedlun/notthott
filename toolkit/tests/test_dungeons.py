"""Dungeon/encounter detail tests on synthetic client+world fixtures.

No real export rows: hand-written miniatures shaped like the measured
Map + DungeonEncounter tables pinning the Wave 2 #3 cases: a dungeon
(Deadmines-shaped, MapID 36 on the pinned build), a raid, a custom
area-less map, the missing-Map state (MapID 3002 shape), map 0
not-an-instance, MapID 13 test-map exclusion, unknown 999999, and a
boss whose name does NOT match any world NPC.
"""

from __future__ import annotations

import json
import re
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
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None

from test_notthott import make_db  # noqa: E402
from notthott import schema  # noqa: E402
from notthott.server import make_server  # noqa: E402

COMMIT = "0123456789abcdef0123456789abcdef01234567"
TARGET_BUILD = "1.60.1.69893"
RETRIEVED = "2026-12-22T00:00:00+00:00"
CLIENT_BUILD = "1.60.1.71542"
PROV = ("world:questie", COMMIT, TARGET_BUILD, RETRIEVED)


def make_client_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE Map (ID INTEGER, MapName_lang TEXT, InstanceType INTEGER,
                              AreaTableID INTEGER);
            CREATE TABLE DungeonEncounter (ID INTEGER, Name_lang TEXT, MapID INTEGER,
                                           DifficultyID INTEGER, OrderIndex INTEGER);
            CREATE TABLE AreaTable (ID INTEGER, AreaName_lang TEXT);
            """
        )
        conn.executemany(
            "INSERT INTO Map VALUES (?,?,?,?)",
            [
                (0, "Synthetic Kingdoms", 0, 0),
                (1, "Synthetic Continent", 0, 0),
                (13, "Test Dungeon", 1, 13649),
                (36, "Synthetic Deadmines", 1, 0),
                (409, "Synthetic Raid", 2, 77),
                (2856, "Synthetic Enclave", 2, 0),
            ],
        )
        conn.execute("INSERT INTO AreaTable VALUES (77, 'Synthetic Raid Area')")
        conn.executemany(
            "INSERT INTO DungeonEncounter VALUES (?,?,?,?,?)",
            [
                # inserted out of OrderIndex order on purpose
                (902, "Synthetic Unmatched Boss", 36, 0, 1000),
                (901, "Synthetic VanCleef", 36, 0, 0),
                (903, "Synthetic Twin", 36, 0, 2000),
                (911, "Synthetic Raid Boss", 409, 0, 0),
                (921, "Synthetic Enclave Boss", 2856, 0, 0),
                (931, "Synthetic Orphan Boss", 3002, 0, 0),
                (941, "No Longer In Use", 0, 0, 0),
                (951, "Synthetic Test Boss", 13, 0, 0),
            ],
        )
        conn.commit()
    finally:
        conn.close()


def make_world_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE npcs (
                id INTEGER PRIMARY KEY, name TEXT,
                source TEXT NOT NULL, source_commit TEXT NOT NULL,
                target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
            CREATE TABLE import_meta (
                key TEXT PRIMARY KEY, value TEXT,
                source TEXT NOT NULL, source_commit TEXT NOT NULL,
                target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
            """
        )
        for key, value in (
            ("source_commit", COMMIT),
            ("target_build", TARGET_BUILD),
            ("retrieved_at", RETRIEVED),
        ):
            conn.execute("INSERT INTO import_meta VALUES (?,?,?,?,?,?)", (key, value, *PROV))
        conn.executemany(
            "INSERT INTO npcs VALUES (?,?, ?,?,?,?)",
            [
                (9001, "Synthetic VanCleef", *PROV),
                (9101, "Synthetic Raid Boss", *PROV),
                (9201, "Synthetic Enclave Boss", *PROV),
                (9301, "Synthetic Orphan Boss", *PROV),
                (9401, "Synthetic Twin", *PROV),
                (9402, "Synthetic Twin", *PROV),
            ],
        )
        conn.commit()
    finally:
        conn.close()


def _maybe_json(body: str) -> dict:
    try:
        data = json.loads(body) if body else {}
    except json.JSONDecodeError:
        return {}
    return data if isinstance(data, dict) else {}


class DungeonServeMixin:
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_client_db(self.db)
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_world_db(self.world)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self._servers: list = []
        self.httpd, self.port = self._start(world_db=self.world)

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, *, world_db=None, db=None):
        httpd = make_server(
            db or self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, world_db=world_db,
        )
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        self._servers.append(httpd)
        return httpd, httpd.server_address[1]

    def _get(self, path: str, port: int | None = None) -> tuple[int, dict, str]:
        url = f"http://127.0.0.1:{port or self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                body = resp.read().decode()
                return resp.status, _maybe_json(body), body
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, _maybe_json(body), body


class DungeonApiTests(DungeonServeMixin, unittest.TestCase):
    def test_dungeon_with_matched_and_unmatched_bosses(self):
        status, data, _ = self._get("/api/v1/dungeons/36")
        self.assertEqual(status, 200)
        self.assertEqual(data["kind"], "dungeon")
        self.assertEqual(data["id"], 36)
        self.assertEqual(data["availability"], "available")
        f = data["fields"]
        self.assertEqual(f["name"], "Synthetic Deadmines")
        self.assertEqual(f["instance_type"], "dungeon")
        self.assertEqual(f["instance_type_id"], 1)
        # ordered by OrderIndex, not insertion order
        self.assertEqual([e["id"] for e in f["encounters"]], [901, 902, 903])
        self.assertEqual(f["encounters"][0], {
            "id": 901, "name": "Synthetic VanCleef",
            "boss_npc": {"id": 9001, "name": "Synthetic VanCleef"},
            "match": "derived_name_match",
        })
        # name with no exact world NPC match: no link, never guessed
        self.assertEqual(f["encounters"][1], {
            "id": 902, "name": "Synthetic Unmatched Boss",
            "boss_npc": None, "match": None,
        })
        # ambiguous duplicate world names: no link either
        self.assertIsNone(f["encounters"][2]["boss_npc"])
        self.assertIsNone(f["encounters"][2]["match"])
        self.assertIn("derived_name_match", data["gaps"])
        self.assertIn("boss_npc_not_matched", data["gaps"])
        self.assertEqual(set(data["provenance"]), set(schema.DUNGEON_FIELDS))
        self.assertEqual(data["provenance"]["name"]["source"], "client:Map.MapName_lang")
        self.assertEqual(data["provenance"]["name"]["build"], CLIENT_BUILD)
        self.assertEqual(data["provenance"]["encounters"]["layer"], "derived")
        self.assertIn("world:npcs.name", data["provenance"]["encounters"]["source"])
        # AreaTableID 0 on this map: no zone link asserted
        self.assertIsNone(f["zone_id"])
        self.assertIsNone(f["zone_name"])
        self.assertIn("zone_not_recorded", data["gaps"])

    def test_raid_with_zone_link_via_area_table_fk(self):
        status, data, _ = self._get("/api/v1/dungeons/409")
        self.assertEqual(status, 200)
        f = data["fields"]
        self.assertEqual(f["instance_type"], "raid")
        self.assertEqual(f["instance_type_id"], 2)
        self.assertEqual(f["zone_id"], 77)
        self.assertEqual(f["zone_name"], "Synthetic Raid Area")
        self.assertEqual(f["zone_name_source"], "client:AreaTable.AreaName_lang")
        self.assertNotIn("zone_not_recorded", data["gaps"])
        self.assertEqual(f["encounters"][0]["boss_npc"], {"id": 9101, "name": "Synthetic Raid Boss"})

    def test_custom_map_without_zone(self):
        status, data, _ = self._get("/api/v1/dungeons/2856")
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["name"], "Synthetic Enclave")
        self.assertEqual(data["fields"]["instance_type"], "raid")

    def test_missing_map_row_renders_encounters_not_404(self):
        status, data, _ = self._get("/api/v1/dungeons/3002")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        f = data["fields"]
        self.assertIsNone(f["name"])
        self.assertIsNone(f["instance_type"])
        self.assertIsNone(f["instance_type_id"])
        self.assertEqual(len(f["encounters"]), 1)
        self.assertEqual(f["encounters"][0]["boss_npc"]["id"], 9301)
        self.assertIn("map_row_missing", data["gaps"])
        self.assertIn("name", data["missing"])
        self.assertEqual(data["provenance"]["name"]["reason_code"], "map_row_missing")

    def test_map_zero_is_not_an_instance_state(self):
        status, data, _ = self._get("/api/v1/dungeons/0")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        f = data["fields"]
        self.assertEqual(f["name"], "Synthetic Kingdoms")
        self.assertEqual(f["instance_type"], "none")
        self.assertEqual(f["instance_type_id"], 0)
        self.assertEqual(f["encounters"], [])
        self.assertIn("not_an_instance", data["gaps"])

    def test_test_dungeon_excluded_and_unknown_404(self):
        status, data, _ = self._get("/api/v1/dungeons/13")
        self.assertEqual(status, 404)
        self.assertEqual(data["availability"], "not_available")
        self.assertIn("test_dungeon_excluded", data["gaps"])
        for path in ("/api/v1/dungeons/999999", "/api/v1/dungeons/1"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 404, path)
            self.assertEqual(data["kind"], "dungeon", path)
            self.assertEqual(data["gaps"], ["dungeon_not_found"], path)
            self.assertEqual(data["missing"], ["record"], path)

    def test_invalid_ids(self):
        for path in ("/api/v1/dungeons/abc", "/api/v1/dungeons/-3"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(data["error"], "invalid_id", path)
        huge = "99999999999999999999"
        for path in (f"/api/v1/dungeons/{huge}", f"/dungeons/{huge}"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(data, {"error": "invalid_id"}, path)

    def test_no_world_db_is_503(self):
        _, port = self._start(world_db=None)
        status, data, _ = self._get("/api/v1/dungeons/36", port=port)
        self.assertEqual(status, 503)
        self.assertEqual(data, {"error": "world_unavailable"})
        status, _, body = self._get("/dungeons/36", port=port)
        self.assertEqual(status, 503)
        self.assertIn("world_unavailable", body)

    def test_openapi_dungeon_record_validates(self):
        if yaml is None:
            raise unittest.SkipTest("install test extras: pip install -e './toolkit[test]'")
        from test_openapi_contract import validate_schema
        spec = yaml.safe_load(
            (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8")
        )
        components = spec["components"]["schemas"]
        self.assertIn("/api/v1/dungeons/{mapId}", spec["paths"])
        responses = spec["paths"]["/api/v1/dungeons/{mapId}"]["get"]["responses"]
        self.assertEqual(set(responses), {"200", "400", "404", "503"})
        self.assertIn("DungeonRecord", components)
        self.assertIn("DungeonEncounter", components)
        for path, expected in (
            ("/api/v1/dungeons/36", 200),
            ("/api/v1/dungeons/409", 200),
            ("/api/v1/dungeons/3002", 200),
            ("/api/v1/dungeons/0", 200),
            ("/api/v1/dungeons/999999", 404),
        ):
            status, data, _ = self._get(path)
            self.assertEqual(status, expected, path)
            validate_schema(data, "DungeonRecord", components)


class DungeonHtmlTests(DungeonServeMixin, unittest.TestCase):
    def test_dungeon_page(self):
        status, _, body = self._get("/dungeons/36")
        self.assertEqual(status, 200)
        self.assertIn("<h1>Synthetic Deadmines</h1>", body)
        self.assertIn("is a dungeon with 3 encounters", body)
        self.assertIn('<a href="/npcs/9001">Synthetic VanCleef</a>', body)
        self.assertIn("derived_name_match", body)
        self.assertIn("not an identity claim", body)
        self.assertIn("Synthetic Unmatched Boss", body)
        self.assertIn("no exact-name world NPC match", body)
        self.assertIn("Loot", body)
        self.assertIn("no loot source is read", body)
        self.assertNotIn("loot_table", body)
        self.assertIn('<a class="t" href="/api/v1/dungeons/36">JSON</a>', body)
        self.assertIn("<details><summary>Where this came from</summary>", body)
        inside = body.split("<details", 1)[1]
        self.assertIn("client:Map.MapName_lang", inside)
        self.assertIn("world:npcs.name", inside)

    def test_raid_page_shows_zone_name(self):
        status, _, body = self._get("/dungeons/409")
        self.assertEqual(status, 200)
        self.assertIn("Synthetic Raid Area (ID 77)", body)
        self.assertIn("raid (raw ID 2)", body)

    def test_missing_map_page(self):
        status, _, body = self._get("/dungeons/3002")
        self.assertEqual(status, 200)
        self.assertIn("no Map row", body)
        self.assertIn("not guessed", body)
        self.assertIn("Synthetic Orphan Boss", body)

    def test_map_zero_page_not_an_instance(self):
        status, _, body = self._get("/dungeons/0")
        self.assertEqual(status, 200)
        self.assertIn("is not an instance", body)
        self.assertNotIn("No Longer In Use", body)

    def test_excluded_and_unknown_html(self):
        status, _, body = self._get("/dungeons/13")
        self.assertEqual(status, 404)
        self.assertIn("excluded test map", body)
        status, _, body = self._get("/dungeons/999999")
        self.assertEqual(status, 404)
        self.assertIn("No dungeon record with MapID 999999", body)
        status, _, _ = self._get("/dungeons/abc")
        self.assertEqual(status, 400)

    def test_css_floor(self):
        status, _, body = self._get("/dungeons/36")
        self.assertEqual(status, 200)
        sizes = re.findall(r"font-size:\s*([0-9.]+)(rem|px|em)", body)
        self.assertTrue(sizes)
        for value, unit in sizes:
            px = float(value) * (16 if unit in ("rem", "em") else 1)
            self.assertGreaterEqual(px, 11, f"font-size {value}{unit}")


if __name__ == "__main__":
    unittest.main()
