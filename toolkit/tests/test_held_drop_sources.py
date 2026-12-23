"""Tests for Parity Slice 1: Drop sources (/items/{id} #sources + API).

All fixtures are tiny synthetic SQLite DBs — no real game or world data.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import urlopen

TOOLKIT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(TOOLKIT))

from notthott import held_drops, server  # noqa: E402
from tests.test_notthott import make_db  # noqa: E402


def _make_item_client_db(path: Path) -> None:
    """Extend test_notthott.make_db with extra synthetic items 101..105."""
    make_db(str(path))
    conn = sqlite3.connect(path)
    with conn:
        for iid, name in (
            (101, "Synthetic Drop Blade"),
            (102, "Synthetic Null Chance Orb"),
            (103, "Synthetic Polestar Only Ring"),
            (104, "Synthetic EG Only Herb"),
            (105, "Synthetic Capped Token"),
        ):
            conn.execute(
                "INSERT INTO Item (ID, ClassID, SubclassID, Material, IconFileDataID, InventoryType) "
                "VALUES (?, 2, 7, 1, 135349, 13)",
                (iid,),
            )
            conn.execute(
                "INSERT INTO ItemSparse (ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, OverallQualityID, InventoryType) "
                "VALUES (?, ?, 'Synthetic test item', 10, 1, 2, 13)",
                (iid, name),
            )
    conn.close()


def _make_oracle_v13_db(path: Path, *, rules_version: str = "1.3") -> None:
    conn = sqlite3.connect(path)
    conn.executescript(
        """
        CREATE TABLE oracle_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
        CREATE TABLE npcs (id INTEGER PRIMARY KEY, name TEXT);
        CREATE TABLE objects (id INTEGER PRIMARY KEY, name TEXT);
        CREATE TABLE oracle_item_sources (
            item_id INTEGER NOT NULL,
            source_kind TEXT NOT NULL,
            source_id INTEGER NOT NULL,
            chosen_chance REAL,
            chosen_src TEXT NOT NULL,
            eg_windows INTEGER,
            eg_drops INTEGER,
            eg_chance REAL,
            eg_players INTEGER,
            eg_source_keys_json TEXT,
            polestar_present INTEGER NOT NULL,
            eg_present INTEGER NOT NULL,
            rules_version TEXT NOT NULL,
            PRIMARY KEY (item_id, source_kind, source_id)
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
        """
    )
    inputs = {
        "polestar": {
            "present": True,
            "build": "1.60.1.71346",
            "source_commit": "ca47a79499df",
            "retrieved_at": "2026-12-22T19:07:35Z",
        },
        "eglink": {
            "present": True,
            "build": "1.60.1.71542",
            "source_commit": "36695d3301cd",
            "retrieved_at": "2026-12-22T19:08:52Z",
        },
    }
    mc = {
        "item_source_polestar_items": 4,
        "item_source_eg_items": 3,
        "item_source_eg_base_sources": 5,
    }
    surface_states = {"item_sources": "available"}
    with conn:
        conn.executemany(
            "INSERT INTO oracle_meta VALUES (?, ?)",
            [
                ("rules_version", rules_version),
                ("inputs_json", json.dumps(inputs)),
                ("meta_counters_json", json.dumps(mc)),
                ("surface_states_json", json.dumps(surface_states)),
            ],
        )
        conn.executemany(
            "INSERT INTO npcs VALUES (?, ?)",
            [(10, "Alpha Mob"), (11, "Beta Mob"), (12, "Gamma Mob")],
        )
        conn.executemany("INSERT INTO objects VALUES (?, ?)", [(20, "Test Chest")])

        # Item 101: both Polestar and EG (with context rows) + conflict
        conn.execute(
            "INSERT INTO oracle_item_sources VALUES (101, 'npc', 10, 17.0, 'world:polestar', 12, 2, 16.67, 2, ?, 1, 1, ?)",
            (
                json.dumps(
                    [
                        {
                            "source_key": "npc:10",
                            "context": None,
                            "windows": 12,
                            "sources": 2,
                            "drops": 2,
                            "quantity": 2,
                            "chance": 16.67,
                        },
                        {
                            "source_key": "npc:10|group",
                            "context": "group",
                            "windows": 5,
                            "sources": 1,
                            "drops": 1,
                            "quantity": 1,
                            "chance": 20.0,
                        },
                    ]
                ),
                rules_version,
            ),
        )
        # Unresolved target npc 9999 for item 101
        conn.execute(
            "INSERT INTO oracle_item_sources VALUES (101, 'npc', 9999, 5.5, 'world:polestar', NULL, NULL, NULL, NULL, NULL, 1, 0, ?)",
            (rules_version,),
        )
        conn.execute(
            "INSERT INTO oracle_conflicts VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (
                "item_source",
                101,
                "chance",
                "world:polestar",
                json.dumps({"chance": 17.0, "source_kind": "npc", "source_id": 10}),
                "1.60.1.71346",
                "world:eglink",
                json.dumps({"chance": 16.67, "source_kind": "npc", "source_id": 10, "windows": 12}),
                "1.60.1.71542",
                rules_version,
            ),
        )

        # Item 102: Polestar row with NULL chance
        conn.execute(
            "INSERT INTO oracle_item_sources VALUES (102, 'object', 20, NULL, 'world:polestar', NULL, NULL, NULL, NULL, NULL, 1, 0, ?)",
            (rules_version,),
        )

        # Item 103: Polestar only (chance present)
        conn.execute(
            "INSERT INTO oracle_item_sources VALUES (103, 'npc', 11, 42.5, 'world:polestar', NULL, NULL, NULL, NULL, NULL, 1, 0, ?)",
            (rules_version,),
        )

        # Item 104: EG only
        conn.execute(
            "INSERT INTO oracle_item_sources VALUES (104, 'npc', 12, NULL, 'world:eglink', 8, 3, 37.5, 1, ?, 0, 1, ?)",
            (
                json.dumps(
                    [
                        {
                            "source_key": "npc:12|quest",
                            "context": "quest",
                            "windows": 8,
                            "sources": 1,
                            "drops": 3,
                            "quantity": 3,
                            "chance": 37.5,
                        }
                    ]
                ),
                rules_version,
            ),
        )

        # Item 105: 105 Polestar rows + 105 EG rows (cap test)
        for i in range(1, 106):
            conn.execute(
                "INSERT INTO oracle_item_sources VALUES (105, 'npc', ?, ?, 'world:polestar', ?, 1, 10.0, 1, ?, 1, 1, ?)",
                (
                    1000 + i,
                    float(i) * 0.5,
                    i,
                    json.dumps(
                        [
                            {
                                "source_key": f"npc:{1000 + i}",
                                "context": None,
                                "windows": i,
                                "sources": 1,
                                "drops": 1,
                                "quantity": 1,
                                "chance": 10.0,
                            }
                        ]
                    ),
                    rules_version,
                ),
            )
    conn.close()


class HeldDropSourcesTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db_path = Path(self.tmp.name) / "client.sqlite"
        self.oracle_path = Path(self.tmp.name) / "oracle.sqlite"
        self.old_oracle_path = Path(self.tmp.name) / "oracle-v1.sqlite"
        _make_item_client_db(self.db_path)
        _make_oracle_v13_db(self.oracle_path, rules_version="1.3")
        _make_oracle_v13_db(self.old_oracle_path, rules_version="1.2")

    def tearDown(self):
        self.tmp.cleanup()

    def _serve(self, oracle_db: Path | None):
        httpd = server.make_server(
            self.db_path,
            Path(self.tmp.name) / "audit.jsonl",
            port=0,
            oracle_db=oracle_db,
        )
        port = httpd.server_address[1]
        t = threading.Thread(target=httpd.serve_forever, daemon=True)
        t.start()
        return httpd, port

    def _get(self, port: int, path: str) -> tuple[int, str]:
        try:
            with urlopen(f"http://127.0.0.1:{port}{path}", timeout=5) as resp:
                return resp.status, resp.read().decode("utf-8")
        except HTTPError as err:
            return err.code, err.read().decode("utf-8")

    def test_item_101_both_tables_drawer_and_api_parity(self):
        httpd, port = self._serve(self.oracle_path)
        try:
            st_api, body_api = self._get(port, "/api/v1/items/101")
            st_html, body_html = self._get(port, "/items/101")
        finally:
            httpd.shutdown()
            httpd.server_close()

        self.assertEqual(st_api, 200)
        self.assertEqual(st_html, 200)
        data = json.loads(body_api)
        ds = data["drop_sources"]
        self.assertEqual(ds["availability"], "available")
        self.assertEqual(ds["counts"]["designed"], 2)
        self.assertEqual(ds["counts"]["recorded_rows"], 2)
        self.assertEqual(ds["counts"]["recorded_base_sources"], 1)
        self.assertEqual(len(ds["conflicts"]), 1)
        self.assertEqual(ds["conflicts"][0]["other_value"], 16.67)

        # Page checks
        self.assertIn('id="sources"', body_html)
        self.assertIn("Where this item comes from", body_html)
        self.assertIn("Alpha Mob", body_html)
        self.assertIn('href="/npcs/10"', body_html)
        # Unresolved target is plain text, not a broken link
        self.assertIn("npc #9999", body_html)
        self.assertNotIn('href="/npcs/9999"', body_html)
        # EG context + sample wording + attribution
        self.assertIn("group", body_html)
        self.assertIn("Sample of 12 recorded loot windows · 2 players", body_html)
        self.assertIn("Sample of 5 recorded loot windows · 1 player", body_html)
        self.assertIn(held_drops.EG_ATTRIBUTION, body_html)
        # Drawer: pins, attributions, conflict
        self.assertIn("Reformatted into SQLite; no values altered.", body_html)
        self.assertIn("licensed GPL-3.0-only", body_html)
        self.assertIn("Also in world:eglink: 16.67% over 12 windows", body_html)
        # Conflict must NOT appear outside the closed drawer (before <details>)
        before_drawer = body_html.split("<details><summary>Where this came from</summary>")[0]
        self.assertNotIn("Also in world:eglink", before_drawer)

    def test_null_chance_and_single_layer_absence_and_empty_and_404(self):
        httpd, port = self._serve(self.oracle_path)
        try:
            # 102: NULL chance -> chance not recorded, partial availability
            _, b102_api = self._get(port, "/api/v1/items/102")
            _, b102_html = self._get(port, "/items/102")
            # 103: Polestar only -> EG absence sentence
            _, b103_html = self._get(port, "/items/103")
            # 104: EG only -> Polestar absence sentence
            _, b104_html = self._get(port, "/items/104")
            # 25: Combined zero
            _, b25_api = self._get(port, "/api/v1/items/25")
            _, b25_html = self._get(port, "/items/25")
            # 999: 404 unchanged
            st999, b999_api = self._get(port, "/api/v1/items/999")
        finally:
            httpd.shutdown()
            httpd.server_close()

        d102 = json.loads(b102_api)
        self.assertEqual(d102["drop_sources"]["availability"], "partial")
        self.assertEqual(d102["drop_sources"]["designed"][0]["chance_note"], "chance_not_recorded")
        self.assertIn("chance not recorded", b102_html)
        self.assertNotIn(">0%<", b102_html)
        self.assertIn('href="/objects/20"', b102_html)

        self.assertIn("No EG Link sample for this item", b103_html)
        self.assertIn("No Polestar source recorded for this item.", b104_html)

        d25 = json.loads(b25_api)
        self.assertEqual(d25["drop_sources"]["availability"], "empty")
        self.assertIn("drop_sources", d25["missing"])
        self.assertIn("drop_sources_not_recorded", d25["gaps"])
        self.assertIn("No drop source recorded in either wired layer.", b25_html)

        self.assertEqual(st999, 404)
        self.assertNotIn("drop_sources", json.loads(b999_api))

    def test_100_row_cap_and_api_uncapped(self):
        httpd, port = self._serve(self.oracle_path)
        try:
            _, b105_api = self._get(port, "/api/v1/items/105")
            _, b105_html = self._get(port, "/items/105")
        finally:
            httpd.shutdown()
            httpd.server_close()

        d105 = json.loads(b105_api)
        self.assertEqual(len(d105["drop_sources"]["designed"]), 105)
        self.assertEqual(len(d105["drop_sources"]["recorded"]), 105)
        self.assertIn("Showing first 100 of 105", b105_html)
        self.assertIn('href="/api/v1/items/105"', b105_html)
        # Highest chance (52.5%) is first; lowest (0.5%) is capped out of HTML
        self.assertIn("52.5%", b105_html)
        self.assertNotIn(">0.5%<", b105_html)

    def test_oracle_absent_and_older_rules_version(self):
        # Older rules v1.2
        httpd, port = self._serve(self.old_oracle_path)
        try:
            _, b_api = self._get(port, "/api/v1/items/101")
            _, b_html = self._get(port, "/items/101")
        finally:
            httpd.shutdown()
            httpd.server_close()

        d = json.loads(b_api)
        self.assertEqual(d["drop_sources"]["availability"], "unavailable")
        self.assertIn("drop_sources", d["missing"])
        self.assertIn("drop_sources_unavailable", d["gaps"])
        self.assertIn("rules v1.3 required", b_html)

        # No oracle configured
        httpd2, port2 = self._serve(None)
        try:
            _, b2_api = self._get(port2, "/api/v1/items/25")
            _, b2_html = self._get(port2, "/items/25")
        finally:
            httpd2.shutdown()
            httpd2.server_close()

        d2 = json.loads(b2_api)
        self.assertEqual(d2["drop_sources"]["availability"], "unavailable")
        self.assertEqual(d2["missing"], [])
        self.assertEqual(d2["gaps"], [])
        self.assertIn("rules v1.3 required", b2_html)

    def test_openapi_schema_validates_drop_sources(self):
        import jsonschema

        spec = json.loads((TOOLKIT / "notthott" / "data" / "openapi.json").read_text("utf-8"))
        components = spec["components"]["schemas"]
        httpd, port = self._serve(self.oracle_path)
        try:
            for iid in (101, 102, 25):
                _, raw = self._get(port, f"/api/v1/items/{iid}")
                data = json.loads(raw)
                resolver = jsonschema.RefResolver.from_schema({"components": {"schemas": components}})
                jsonschema.validate(instance=data, schema=components["ItemRecord"], resolver=resolver)
        finally:
            httpd.shutdown()
            httpd.server_close()

    def test_client_build_normalization_no_raw_dict(self):
        # 1) Direct dict-valued client_build (the real server.py call shape)
        oconn = sqlite3.connect(self.oracle_path)
        oconn.row_factory = sqlite3.Row
        try:
            ctx_dict = held_drops.item_drop_sources_context(
                oconn,
                101,
                client_build={
                    "version": "1.60.1.71619",
                    "build_key": "2544a6cbf19971cf97258bcc87b3285c",
                    "locale": "enUS",
                    "source": "cdn",
                },
            )
            self.assertEqual(ctx_dict["meta"]["client_build"], "1.60.1.71619")
            sec_html = held_drops.render_drop_sources_section(ctx_dict, 101)
            drawer_html = held_drops.drop_sources_drawer_rows(ctx_dict)
            self.assertIn('served client <span class="mono">1.60.1.71619</span>', sec_html)
            self.assertEqual(drawer_html.count("served client 1.60.1.71619"), 2)
            for html_part in (sec_html, drawer_html):
                self.assertNotIn("{'version'", html_part)
                self.assertNotIn("&#x27;version&#x27;", html_part)
                self.assertNotIn("build_key", html_part)

            # 2) String-valued client_build passes through unchanged
            ctx_str = held_drops.item_drop_sources_context(oconn, 101, client_build="1.60.1.71542")
            self.assertEqual(ctx_str["meta"]["client_build"], "1.60.1.71542")

            # 3) Missing version / None normalizes to None (renders as em-dash)
            ctx_empty = held_drops.item_drop_sources_context(oconn, 101, client_build={"build_key": "abc"})
            self.assertIsNone(ctx_empty["meta"]["client_build"])
            ctx_none = held_drops.item_drop_sources_context(oconn, 101, client_build=None)
            self.assertIsNone(ctx_none["meta"]["client_build"])
        finally:
            oconn.close()

        # 4) Unavailable path also normalizes client_build before _unavailable_context
        ctx_unavail = held_drops.item_drop_sources_context(
            None,
            101,
            client_build={"version": "1.60.1.71619", "build_key": "abc"},
        )
        self.assertEqual(ctx_unavail["meta"]["client_build"], "1.60.1.71619")

        # 5) End-to-end HTTP /items/101 and /items/25 (empty) through server.py
        httpd, port = self._serve(self.oracle_path)
        try:
            _, b101_html = self._get(port, "/items/101")
            _, b25_html = self._get(port, "/items/25")
        finally:
            httpd.shutdown()
            httpd.server_close()

        for body in (b101_html, b25_html):
            self.assertNotIn("{'version'", body)
            self.assertNotIn("&#x27;version&#x27;", body)
            self.assertNotIn("build_key", body)
            self.assertIn("served client", body)
        self.assertEqual(b101_html.count("served client"), 3)
        self.assertIn('served client <span class="mono">1.60.1.71542</span>', b101_html)
        self.assertEqual(b101_html.count("served client 1.60.1.71542"), 2)


if __name__ == "__main__":
    unittest.main()
