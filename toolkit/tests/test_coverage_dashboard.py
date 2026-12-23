"""Coverage dashboard tests: /coverage + /api/v1/coverage (synthetic fixtures)."""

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

from test_notthott import make_db  # noqa: E402
from notthott import coverage, manifest, schema  # noqa: E402
from notthott.server import make_server  # noqa: E402


def make_world_db(path: str) -> None:
    conn = sqlite3.connect(path)
    conn.executescript(
        """
        CREATE TABLE import_meta(key TEXT, value TEXT);
        CREATE TABLE quests(id INTEGER, title TEXT);
        CREATE TABLE npcs(id INTEGER, name TEXT, spawns TEXT, spawn_count INTEGER);
        CREATE TABLE objects(id INTEGER, name TEXT, spawns TEXT, spawn_count INTEGER);
        """
    )
    conn.execute("INSERT INTO quests VALUES (5, 'Fixture Quest')")
    conn.execute("INSERT INTO npcs VALUES (7, 'Fixture NPC', '[1]', 1)")
    conn.execute("INSERT INTO objects VALUES (9, 'Fixture Object', NULL, 0)")
    conn.commit()
    conn.close()


class CoverageServer:
    def __init__(self, root: Path, **kwargs):
        self.db = str(root / "fixture.sqlite")
        make_db(self.db)
        self.server = make_server(
            self.db, str(root / "audit.jsonl"), "127.0.0.1", 0, **kwargs)
        self.port = self.server.server_address[1]
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    def fetch(self, path: str):
        req = urllib.request.Request(f"http://127.0.0.1:{self.port}{path}")
        try:
            with urllib.request.urlopen(req, timeout=10) as resp:
                return resp.status, resp.read()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read()

    def close(self):
        self.server.shutdown()


class CoverageDashboardTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.servers = []

    def tearDown(self):
        for srv in self.servers:
            srv.close()
        self.tmp.cleanup()

    def start(self, **kwargs):
        srv = CoverageServer(self.root, **kwargs)
        self.servers.append(srv)
        return srv

    def test_api_matrix_counts_and_honest_missing(self):
        srv = self.start()
        status, body = srv.fetch("/api/v1/coverage")
        self.assertEqual(status, 200)
        data = json.loads(body)
        self.assertEqual(set(data["matrix"]), set(coverage.KINDS))
        for kind in coverage.KINDS:
            self.assertEqual(set(data["matrix"][kind]), set(coverage.SURFACES))
        self.assertEqual(data["counts"]["item"], 3)
        self.assertEqual(data["counts"]["spell"], 3)
        # No world layer wired: quest count is unknown (None), not zero.
        self.assertIsNone(data["counts"]["quest"])
        self.assertEqual(data["matrix"]["quest"]["browse"]["status"], "missing")
        self.assertIn("unavailable", data["matrix"]["quest"]["browse"]["reason"])
        # Items without an icons sidecar: icon facet honestly missing.
        self.assertEqual(data["matrix"]["item"]["media_icon"]["status"], "missing")
        self.assertIn("sidecar", data["matrix"]["item"]["media_icon"]["reason"])
        self.assertEqual(data["matrix"]["item"]["media_map"]["status"], "n-a")
        self.assertEqual(data["matrix"]["spell"]["media_tooltip"]["status"], "ok")
        # Factions need the oracle layer.
        self.assertEqual(data["matrix"]["faction"]["browse"]["status"], "missing")
        self.assertEqual(data["matrix"]["reputation"]["record_api"]["status"], "missing")
        # Provenance + definitions ride along.
        self.assertEqual(data["build"]["version"], "1.60.1.71542")
        self.assertTrue(data["retrieved_at"])
        self.assertEqual(set(data["definitions"]), set(coverage.SURFACES))
        # Counts only: fixture record names never appear in the payload.
        self.assertNotIn("Worn Shortsword", body.decode())
        self.assertNotIn("Test Sword", body.decode())

    def test_gaps_block_matches_manifest_with_definitions(self):
        srv = self.start()
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        conn = schema.connect(srv.db)
        try:
            expected = manifest.build_manifest(conn)["gaps"]
        finally:
            conn.close()
        self.assertEqual(data["gaps"]["counts"], expected)
        self.assertEqual(
            set(data["gaps"]["counter_definitions"]),
            {"total", "open", "tool_limitation", "accepted"})
        for text in data["gaps"]["counter_definitions"].values():
            self.assertTrue(text.strip())
        self.assertEqual(len(data["gaps"]["entries"]), expected["total"])

    def test_page_agrees_with_api(self):
        srv = self.start()
        _status, api_body = srv.fetch("/api/v1/coverage")
        data = json.loads(api_body)
        status, page = srv.fetch("/coverage")
        self.assertEqual(status, 200)
        html = page.decode()
        self.assertIn("Kind × surface", html)
        self.assertIn("Manifest gaps", html)
        self.assertIn("Build <code>1.60.1.71542</code>", html)
        self.assertIn("retrieved <code>", html)
        for name in ("total", "open", "tool_limitation", "accepted"):
            self.assertIn(name, html)
        for cell_ref in data["missing"]:
            self.assertIn(cell_ref, html)
        self.assertIn("white-space: nowrap; overflow-wrap: normal;", html)
        self.assertNotIn("Worn Shortsword", html)

    def test_icons_sidecar_flips_media_icon_ok(self):
        srv = self.start(icons_dir=str(self.root / "icons"))
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        self.assertEqual(data["matrix"]["item"]["media_icon"]["status"], "ok")
        self.assertEqual(data["layers"]["icons_sidecar"], "available")

    def test_world_layer_flips_quest_and_map_cells(self):
        world = str(self.root / "world.sqlite")
        make_world_db(world)
        srv = self.start(world_db=world)
        _status, body = srv.fetch("/api/v1/coverage")
        data = json.loads(body)
        self.assertEqual(data["counts"]["quest"], 1)
        self.assertEqual(data["matrix"]["quest"]["record"]["status"], "ok")
        self.assertEqual(data["matrix"]["npc"]["media_map"]["status"], "ok")
        # Object rows exist but none carry spawns: honest missing, not n-a.
        self.assertEqual(data["matrix"]["object"]["media_map"]["status"], "missing")
        self.assertNotIn("Fixture", body.decode())


if __name__ == "__main__":
    unittest.main()
