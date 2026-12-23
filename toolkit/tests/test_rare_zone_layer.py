"""Rare Slice 2 tests: `rares` pin layer on zone maps.

Synthetic miniatures shaped like the real client / world:questie /
world:polestar / oracle schemas (zone 44 Redridge box from
test_zone_map). NPC names here are invented; no world-layer text
values are asserted. Counts tie to the committed Slice 1 manifest
(zone 12 = 5 listed, zone 44 = 8 listed, 23 listed with no spawn
rows on the npc-kind count).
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
from test_zone_map import make_client, make_world  # noqa: E402

BUILD = "1.60.1.71619"
COMMIT = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
# World coords inside the Redridge region box (TaxiNode anchor in
# test_zone_map): project to ~25.34%, 58.99% on UiMap 1433.
INSIDE = (-9429.0996, -2231.3999)


def make_oracle(path: str, *, rare_build: str = BUILD, listed_zone44=True) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript("""
            CREATE TABLE oracle_meta(key TEXT PRIMARY KEY, value TEXT);
            CREATE TABLE npcs(id INTEGER PRIMARY KEY, name TEXT,
                              zone INTEGER, rare_status TEXT,
                              rare_src TEXT, rare_build TEXT);
            """)
        conn.execute("INSERT INTO oracle_meta VALUES ('rare_source_commit', ?)",
                     (COMMIT,))
        conn.execute("INSERT INTO oracle_meta VALUES ('rare_target_build', ?)",
                     (rare_build,))
        rows = [
            # 9001: listed, Questie spawns in zone 44 (drawn, Questie).
            (9001, "Rare Test One", 44, "listed"),
            # 9002: listed, no Questie zone-44 spawns; Polestar fallback.
            (9002, "Rare Test Two", 44, "listed"),
            # 9003: listed, no spawn rows anywhere (appendix).
            (9003, "Rare Test Three", 44, "listed"),
            # 9004: NOT listed, has spawns -- must never get a rare pin.
            (9004, "Rare Test Four", 44, "not_listed"),
            # 9005: listed, different zone.
            (9005, "Rare Test Five", 17, "listed"),
            (9006, "Plain Test Six", 44, "not_listed"),
        ]
        if not listed_zone44:
            rows = [(i, n, z, "not_listed") for (i, n, z, _s) in rows]
        conn.executemany(
            "INSERT INTO npcs VALUES (?, ?, ?, ?, 'community:foreverdb', ?)",
            [(i, n, z, s, rare_build) for (i, n, z, s) in rows])
        conn.commit()
    finally:
        conn.close()


def make_polestar(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript("""
            CREATE TABLE import_meta(key TEXT PRIMARY KEY, value TEXT,
                                     source TEXT, source_commit TEXT,
                                     target_build TEXT);
            CREATE TABLE spawn(kind TEXT, id INTEGER, map INTEGER,
                               x REAL, y REAL, z REAL);
            """)
        conn.execute("INSERT INTO import_meta VALUES ('source_commit', "
                     "'ca47a79499df17026c035db02f5f7e173740856e', "
                     "'world:polestar', 'ca47a79499df17026c035db02f5f7e173740856e', "
                     "'1.60.1.71346')")
        conn.execute("INSERT INTO import_meta VALUES ('target_build', "
                     "'1.60.1.71346', 'world:polestar', '', '1.60.1.71346')")
        # 9002: one spawn on map 0 inside the box, one on map 1 (wrong
        # MapID for UiMap 1433 -- must be filtered out).
        conn.execute("INSERT INTO spawn VALUES ('npc', 9002, 0, ?, ?, 0)",
                     INSIDE)
        conn.execute("INSERT INTO spawn VALUES ('npc', 9002, 1, ?, ?, 0)",
                     INSIDE)
        conn.commit()
    finally:
        conn.close()


def extend_world(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.execute(
            "INSERT INTO npcs(id, name, zone, spawns) VALUES "
            "(9001, 'Rare Test One', 44, ?)",
            (json.dumps({"44": [[10.0, 20.0], [11.0, 21.0]]}),))
        conn.execute(
            "INSERT INTO npcs(id, name, zone, spawns) VALUES "
            "(9002, 'Rare Test Two', 17, ?)",
            (json.dumps({"17": [[30.0, 40.0]]}),))
        conn.execute(
            "INSERT INTO npcs(id, name, zone, spawns) VALUES "
            "(9003, 'Rare Test Three', 44, '{}')")
        conn.execute(
            "INSERT INTO npcs(id, name, zone, spawns) VALUES "
            "(9004, 'Rare Test Four', 44, ?)",
            (json.dumps({"44": [[50.0, 50.0]]}),))
        conn.commit()
    finally:
        conn.close()


class RareLayerTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.client = str(root / "client.sqlite")
        self.world = str(root / "world.sqlite")
        self.oracle = str(root / "oracle.sqlite")
        self.polestar = str(root / "polestar.sqlite")
        make_client(self.client)
        make_world(self.world)
        extend_world(self.world)
        make_oracle(self.oracle)
        make_polestar(self.polestar)
        self.conn = sqlite3.connect(self.client)
        self.conn.row_factory = sqlite3.Row
        self.wconn = sqlite3.connect(self.world)
        self.wconn.row_factory = sqlite3.Row
        self.oconn = sqlite3.connect(self.oracle)
        self.oconn.row_factory = sqlite3.Row
        self.pconn = sqlite3.connect(self.polestar)
        self.pconn.row_factory = sqlite3.Row

    def tearDown(self):
        for c in (self.conn, self.wconn, self.oconn, self.pconn):
            c.close()
        self.tmp.cleanup()

    def _collect(self, zone=44, **kw):
        kw.setdefault("oracle", self.oconn)
        kw.setdefault("polestar", self.pconn)
        kw.setdefault("client_build", BUILD)
        return zone_map.collect_zone_map(self.conn, self.wconn, zone, **kw)

    def _rares(self, data):
        return {l["id"]: l for l in data["layers"]}["rares"]

    def test_counts_and_sources(self):
        layer = self._rares(self._collect())
        self.assertEqual(layer["rare_state"], "ok")
        self.assertEqual(layer["rare_listed"], 3)
        self.assertEqual(layer["rare_drawn"], 2)
        self.assertEqual(
            [e["id"] for e in layer["rare_no_spawn"]], [9003])
        pin_ids = {p["id"] for p in layer["pins"]}
        self.assertEqual(pin_ids, {9001, 9002})
        self.assertNotIn(9004, pin_ids)  # not_listed: no rare label
        by_id = {}
        for p in layer["pins"]:
            by_id.setdefault(p["id"], []).append(p)
        self.assertEqual(len(by_id[9001]), 1)  # one pin per rare NPC (clustered)
        self.assertEqual(by_id[9001][0]["spawn_count"], 2)
        self.assertIn("world:questie", by_id[9001][0]["source"])
        self.assertEqual(len(by_id[9002]), 1)  # Polestar fallback only
        self.assertIn("world:polestar", by_id[9002][0]["source"])
        for pin in layer["pins"]:
            self.assertEqual(pin["layer"], "rares")
            self.assertEqual(pin["kind"], "rare NPC")
            self.assertIn("ForeverDB rarenpc", pin["source"])
            self.assertIn("commit c739c0ab", pin["source"])
            self.assertIn("community:foreverdb", pin["source"])
            self.assertIn(BUILD, pin["source"])
            self.assertIn("not client data", pin["source"])
            self.assertEqual(pin["rare_status"], "listed")
            self.assertEqual(pin["rare_build"], BUILD)

    def test_render_chip_table_appendix_and_focus(self):
        data = self._collect()
        html = zone_map.render_zone_map_html(
            data, set(zone_map.LAYER_IDS), has_art=False, zone_id=44,
            focus=zone_map.parse_focus("npc-9001"), focus_raw="npc-9001")
        self.assertIn("3 listed / 2 drawn / 1 no-spawn", html)
        self.assertIn("Rare Test Three", html)
        self.assertIn("listed, no spawn points", html)
        self.assertIn("pin-focused-row", html)
        self.assertIn('data-pin-layer="rares"', html)
        self.assertNotIn("Rare Test Four", html)
        # pins=rares only: appendix present, giver pins absent from table.
        html_rares = zone_map.render_zone_map_html(
            data, {"rares"}, has_art=False, zone_id=44)
        self.assertIn("Rare Test One", html_rares)
        self.assertIn("zone-rare-appendix", html_rares)
        self.assertNotIn("Foreman Oslow", html_rares)

    def test_zero_state(self):
        path = str(Path(self.tmp.name) / "oracle-zero.sqlite")
        make_oracle(path, listed_zone44=False)
        oconn = sqlite3.connect(path)
        oconn.row_factory = sqlite3.Row
        try:
            data = zone_map.collect_zone_map(
                self.conn, self.wconn, 44, oracle=oconn,
                polestar=self.pconn, client_build=BUILD)
        finally:
            oconn.close()
        layer = self._rares(data)
        self.assertEqual(layer["rare_state"], "zero")
        self.assertEqual(layer["rare_listed"], 0)
        self.assertIn("0 rare NPCs listed in the ForeverDB 414",
                      layer["note"])
        self.assertIn("not a claim that no rare NPCs exist", layer["note"])
        html = zone_map.render_zone_map_html(
            data, set(zone_map.LAYER_IDS), has_art=False, zone_id=44)
        self.assertIn("0 listed / 0 drawn / 0 no-spawn", html)

    def test_unavailable_states(self):
        # No oracle wired.
        layer = self._rares(zone_map.collect_zone_map(
            self.conn, self.wconn, 44, client_build=BUILD))
        self.assertEqual(layer["rare_state"], "unavailable")
        self.assertEqual(layer["pins"], [])
        self.assertIn("Rare status unavailable", layer["note"])
        html = zone_map.render_zone_map_html(
            zone_map.collect_zone_map(self.conn, self.wconn, 44,
                                      client_build=BUILD),
            set(zone_map.LAYER_IDS), has_art=False, zone_id=44)
        self.assertIn("unavailable", html.split("Rare (ForeverDB)")[1][:80])
        # Build drift: annotation built for another build.
        path = str(Path(self.tmp.name) / "oracle-drift.sqlite")
        make_oracle(path, rare_build="1.60.1.71542")
        oconn = sqlite3.connect(path)
        oconn.row_factory = sqlite3.Row
        try:
            drift = self._rares(zone_map.collect_zone_map(
                self.conn, self.wconn, 44, oracle=oconn,
                polestar=self.pconn, client_build=BUILD))
        finally:
            oconn.close()
        self.assertEqual(drift["rare_state"], "unavailable")
        self.assertEqual(drift["pins"], [])
        self.assertIn("not shown as zero", drift["note"])

    def test_manifest_counts_tie_in(self):
        manifest = json.loads(
            (Path(__file__).resolve().parents[1] / "notthott" / "data"
             / "rare-annotation-manifest.json").read_text(
                 encoding="utf-8"))
        counts = manifest["counts"]
        self.assertEqual(counts["zone_12"], 5)
        self.assertEqual(counts["zone_44"], 8)
        self.assertEqual(counts["rarenpc_total"], 414)
        self.assertEqual(counts["in_questie"], 374)
        self.assertEqual(counts["spawn_either"], 391)
        self.assertEqual(counts["spawn_none"], 23)
        self.assertEqual(len(manifest["ids"]), 414)
        self.assertEqual(manifest["source"], "community:foreverdb")
        self.assertEqual(manifest["target_build"], BUILD)
        # 71619 re-measure: artifact still mined at 71542, counts
        # re-derived unchanged (see manifest remeasure_note).
        self.assertEqual(manifest["artifact_build"], "1.60.1.71542")
        self.assertEqual(
            manifest["previous_target_build"], "1.60.1.71542")
        self.assertIn("2026-12-23 re-measure at 1.60.1.71619",
                      manifest["remeasure_note"])

    def test_parse_selection_includes_rares(self):
        self.assertEqual(zone_map.parse_pin_selection("rares"), {"rares"})
        self.assertIn("rares", zone_map.parse_pin_selection(None))
        self.assertNotIn("rares", zone_map.parse_pin_selection("givers"))


class RareHttpTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.client = str(root / "client.sqlite")
        self.world = str(root / "world.sqlite")
        self.oracle = str(root / "oracle.sqlite")
        self.polestar = str(root / "polestar.sqlite")
        make_client(self.client)
        # The HTTP handler derives client_build from the client _meta
        # (make_db pins 71542); align the fixture to the annotation
        # pin so the rare layer is not in designed drift.
        _meta_conn = sqlite3.connect(self.client)
        try:
            _meta_conn.execute(
                "UPDATE _meta SET value=? WHERE key='build_version'",
                (BUILD,))
            _meta_conn.commit()
        finally:
            _meta_conn.close()
        make_world(self.world)
        extend_world(self.world)
        make_oracle(self.oracle)
        make_polestar(self.polestar)
        self._servers = []
        self.server, self.port = self._start(oracle_db=self.oracle)
        self.world_only, self.world_port = self._start(oracle_db=None)

    def _start(self, oracle_db):
        server = make_server(
            self.client, str(Path(self.tmp.name) / "audit.jsonl"),
            "127.0.0.1", 0, world_db=self.world, oracle_db=oracle_db,
            polestar_db=self.polestar)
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
                return resp.status, resp.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode("utf-8", "replace")

    def test_zone44_http_rares(self):
        status, body = self._get(self.port, "/zones/44")
        self.assertEqual(status, 200)
        self.assertIn("3 listed / 2 drawn / 1 no-spawn", body)
        self.assertIn('id="pin-rares-9001-0"', body)
        self.assertIn("listed, no spawn points", body)
        self.assertNotIn("Rare Test Four", body)
        status, body = self._get(
            self.port, "/zones/44?pins=rares&focus=npc-9001")
        self.assertEqual(status, 200)
        self.assertIn("pin-focused-row", body)
        self.assertIn("focus=npc-9001", body)

    def test_zone44_http_unavailable_without_oracle(self):
        status, body = self._get(self.world_port, "/zones/44")
        self.assertEqual(status, 200)
        self.assertIn("Rare status unavailable", body)
        self.assertNotIn("0 listed / 0 drawn", body)

    def test_zone_44_and_12_pin_count_equals_listed_and_within_budget(self):
        # RED-1 regression guard: one pin per rare NPC, count line matches
        # listed count, and SVG map_label_words stays within the 600-word cap.
        scripts_dir = str(Path(__file__).resolve().parents[1] / "scripts")
        if scripts_dir not in sys.path:
            sys.path.insert(0, scripts_dir)
        import density_budget  # noqa: E402
        # Add zone 12 (Elwynn) to client + oracle + world fixtures so both
        # zones 44 and 12 are exercised.
        c = sqlite3.connect(self.client)
        try:
            c.execute("INSERT OR IGNORE INTO UiMap VALUES (1429, 'Elwynn Forest', 1415, 3)")
            c.execute(
                "INSERT OR IGNORE INTO UiMapAssignment VALUES "
                "(10, 1429, 12, 0, 0, 1, 1, -10022.9, -3852.0, -1e6, -8575.0, -1681.25, 1e6, 0, 0)")
            c.commit()
        finally:
            c.close()
        o = sqlite3.connect(self.oracle)
        try:
            o.execute("INSERT OR IGNORE INTO npcs VALUES (9012, 'Rare Elwynn One', 12, 'listed', 'community:foreverdb', ?)", (BUILD,))
            o.commit()
        finally:
            o.close()
        w = sqlite3.connect(self.world)
        try:
            w.execute(
                "INSERT OR IGNORE INTO npcs(id, name, zone, spawns) VALUES "
                "(9012, 'Rare Elwynn One', 12, ?)",
                (json.dumps({"12": [[10.0, 20.0], [30.0, 40.0]]}),))
            w.commit()
        finally:
            w.close()
        for zid, expected_rares in ((44, 2), (12, 1)):
            with self.subTest(zone=zid):
                status, body = self._get(self.port, f"/zones/{zid}?pins=rares")
                self.assertEqual(status, 200)
                self.assertIn(f"{expected_rares} rare NPC", body)
                self.assertEqual(body.count('data-pin-layer="rares"'), expected_rares)
                m = density_budget.measure_html(body)
                self.assertLessEqual(m["map_label_words"], 600)


if __name__ == "__main__":
    unittest.main()
