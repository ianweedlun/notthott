"""Tests for Parity Slice 2: Vendors (/vendors, /vendors/{id}, /items/{id} #sold-by, API).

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

from notthott import server, vendors_surface  # noqa: E402
from tests.test_notthott import make_db  # noqa: E402


def _make_vendor_client_db(path: Path) -> None:
    """Extend test_notthott.make_db with GlobalStrings, UiMapAssignment, and synthetic items."""
    make_db(str(path))
    conn = sqlite3.connect(path)
    with conn:
        conn.execute(
            "CREATE TABLE IF NOT EXISTS GlobalStrings ("
            "ID INTEGER PRIMARY KEY, BaseTag TEXT, TagText_lang TEXT, Flags INTEGER)"
        )
        for sid, tag, label in (
            (11132, "FACTION_STANDING_LABEL1", "Hated"),
            (11133, "FACTION_STANDING_LABEL2", "Hostile"),
            (11134, "FACTION_STANDING_LABEL3", "Unfriendly"),
            (11135, "FACTION_STANDING_LABEL4", "Neutral"),
            (11136, "FACTION_STANDING_LABEL5", "Friendly"),
            (11137, "FACTION_STANDING_LABEL6", "Honored"),
            (11138, "FACTION_STANDING_LABEL7", "Revered"),
            (14197, "FACTION_STANDING_LABEL8", "Exalted"),
        ):
            conn.execute(
                "INSERT INTO GlobalStrings VALUES (?, ?, ?, 0)", (sid, tag, label)
            )
        conn.execute(
            "CREATE TABLE IF NOT EXISTS UiMapAssignment ("
            "ID INTEGER PRIMARY KEY, UiMapID INTEGER, OrderIndex INTEGER, MapID INTEGER, AreaID INTEGER)"
        )
        conn.execute("INSERT INTO UiMapAssignment VALUES (1, 1429, 0, 0, 12)")

        # Synthetic items 201..305 (201-202 for vendor 66; 204..305 = 102 items for capped vendor 67)
        for iid in [201, 202, 203] + list(range(204, 306)):
            conn.execute(
                "INSERT INTO Item (ID, ClassID, SubclassID, Material, IconFileDataID, InventoryType) "
                "VALUES (?, 2, 7, 1, 135349, 13)",
                (iid,),
            )
            conn.execute(
                "INSERT INTO ItemSparse (ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, OverallQualityID, InventoryType) "
                "VALUES (?, ?, 'Synthetic vendor item', 10, 1, 2, 13)",
                (iid, f"Vendor Item {iid}"),
            )
    conn.close()


def _make_oracle_v13_vendor_db(path: Path, *, rules_version: str = "1.3") -> None:
    conn = sqlite3.connect(path)
    conn.executescript(
        """
        CREATE TABLE oracle_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
        CREATE TABLE npcs (
            id INTEGER PRIMARY KEY,
            name TEXT,
            name_src TEXT,
            level_min INTEGER,
            level_max INTEGER,
            level_src TEXT,
            zone INTEGER,
            zone_src TEXT,
            subname TEXT,
            subname_src TEXT,
            spawns TEXT,
            spawn_count INTEGER,
            spawn_src TEXT,
            rare_status TEXT,
            rare_src TEXT,
            rare_build TEXT,
            present_in TEXT
        );
        CREATE TABLE objects (id INTEGER PRIMARY KEY, name TEXT);
        CREATE TABLE quests (id INTEGER PRIMARY KEY, title TEXT, givers TEXT, finishers TEXT);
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
        CREATE TABLE oracle_vendors (
            npc_id INTEGER PRIMARY KEY,
            name_oracle TEXT,
            vendor_present INTEGER NOT NULL,
            entries_count INTEGER NOT NULL,
            distinct_items INTEGER NOT NULL,
            visits INTEGER,
            sources_players INTEGER,
            last_seen TEXT,
            repairs INTEGER,
            positions_json TEXT,
            rules_version TEXT NOT NULL
        );
        CREATE TABLE oracle_vendor_stock (
            npc_id INTEGER NOT NULL,
            item_id INTEGER NOT NULL,
            stack INTEGER,
            costs_json TEXT,
            entry_sources INTEGER,
            client_buy_price INTEGER,
            price_key5_match INTEGER,
            rules_version TEXT NOT NULL,
            PRIMARY KEY (npc_id, item_id)
        );
        """
    )
    inputs = {
        "eglink": {
            "present": True,
            "build": "1.60.1.71542",
            "source_commit": "36695d3301cd",
            "retrieved_at": "2026-12-22T19:08:52Z",
        }
    }
    mc = {
        "vendor_count": 3,
        "vendor_stock_entries": 105,
        "vendor_distinct_items": 104,
        "vendor_key5_matches": 2,
        "vendor_key5_total": 2,
    }
    surface_states = {"vendors": "available"}
    with conn:
        conn.executemany(
            "INSERT INTO oracle_meta VALUES (?, ?)",
            [
                ("rules_version", rules_version),
                ("generated_at", "2026-12-23T00:00:00+00:00"),
                ("layers_json", json.dumps({"world:eglink": "present", "client": "present"})),
                ("inputs_json", json.dumps(inputs)),
                ("meta_counters_json", json.dumps(mc)),
                ("surface_states_json", json.dumps(surface_states)),
            ],
        )
        conn.executemany(
            "INSERT INTO npcs (id, name, name_src, present_in) VALUES (?, ?, 'world:eglink', '[\"world:eglink\"]')",
            [
                (66, "Synthetic Merchant A"),
                (67, "Synthetic Capped Vendor"),
                (214954, "Synthetic Empty Vendor"),
                (999, "Non-Vendor NPC"),
            ],
        )
        pos_a = json.dumps([{"uiMap": 1429, "mapX": 0.4191, "mapY": 0.6709, "worldX": -9492.5, "worldY": 80.9}])
        pos_b = json.dumps([{"uiMap": 9999, "mapX": 0.5, "mapY": 0.5, "worldX": 0.0, "worldY": 0.0}])
        conn.executemany(
            "INSERT INTO oracle_vendors VALUES (?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?)",
            [
                (66, "Synthetic Merchant A", 3, 3, 4, 2, "2026-12-19", 1, pos_a, rules_version),
                (67, "Synthetic Capped Vendor", 102, 102, 2, 1, "2026-12-20", 0, pos_b, rules_version),
                (214954, "Synthetic Empty Vendor", 0, 0, 1, 1, "2026-12-21", 0, pos_a, rules_version),
            ],
        )
        # Vendor 66: item 201 (key 5=125, key 6=113), item 202 (no buy price, key 4=50, key 9=45 unmapped), item 203 (key 7=45)
        conn.execute(
            "INSERT INTO oracle_vendor_stock VALUES (66, 201, 1, ?, 2, 125, 1, ?)",
            (json.dumps({"5": 125, "6": 113}), rules_version),
        )
        conn.execute(
            "INSERT INTO oracle_vendor_stock VALUES (66, 202, 5, ?, 1, 0, NULL, ?)",
            (json.dumps({"4": 50, "9": 45}), rules_version),
        )
        conn.execute(
            "INSERT INTO oracle_vendor_stock VALUES (66, 203, 1, ?, 1, 50, NULL, ?)",
            (json.dumps({"7": 45}), rules_version),
        )
        # Vendor 67: 102 items (204..305) to test CAP_ROWS=100
        for iid in range(204, 306):
            conn.execute(
                "INSERT INTO oracle_vendor_stock VALUES (67, ?, 1, ?, 1, 50, ?, ?)",
                (iid, json.dumps({"5": 50}), 1 if iid == 204 else None, rules_version),
            )
    conn.close()


class _FakeHandlerServer:
    def __init__(self, db_path: Path, oracle_path: Path | None):
        self.httpd = server.make_server(
            db_path,
            db_path.parent / "audit.jsonl",
            port=0,
            oracle_db=oracle_path,
        )
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def close(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=2)


class HeldVendorsTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.client_db = Path(self.tmp.name) / "client.sqlite"
        self.oracle_db = Path(self.tmp.name) / "oracle.sqlite"
        _make_vendor_client_db(self.client_db)
        _make_oracle_v13_vendor_db(self.oracle_db)
        self.srv = _FakeHandlerServer(self.client_db, self.oracle_db)
        self.addCleanup(self.srv.close)

    def _get(self, path: str) -> tuple[int, str]:
        url = f"http://127.0.0.1:{self.srv.port}{path}"
        try:
            with urlopen(url, timeout=10) as resp:
                return resp.status, resp.read().decode("utf-8")
        except HTTPError as err:
            return err.code, err.read().decode("utf-8")

    def test_vendors_index_page_and_api_parity_and_pagination(self):
        st_api, raw_api = self._get("/api/v1/vendors")
        self.assertEqual(st_api, 200)
        api = json.loads(raw_api)
        self.assertEqual(api["kind"], "vendor_index")
        self.assertEqual(api["total"], 3)
        self.assertEqual(api["counts"]["vendors"], 3)
        self.assertEqual(api["counts"]["stock_entries"], 105)
        self.assertEqual(api["counts"]["distinct_items"], 104)
        self.assertEqual(api["counts"]["empty_vendors"], 1)
        self.assertEqual(api["attribution"], vendors_surface.EG_ATTRIBUTION)

        st_html, html = self._get("/vendors")
        self.assertEqual(st_html, 200)
        self.assertIn("sparse sample, not a complete vendor census", html.lower())
        self.assertIn(vendors_surface.EG_ATTRIBUTION, html)
        self.assertIn("1.60.1.71542", html)
        self.assertIn("Synthetic Merchant A", html)
        self.assertIn('/vendors/66', html)
        self.assertIn('/npcs/66', html)
        self.assertIn("3 vendors", html)
        self.assertIn("105 stock entries", html)

        # Pagination & 400 validation
        st_p2, raw_p2 = self._get("/api/v1/vendors?page=2&page_size=2")
        self.assertEqual(st_p2, 200)
        p2 = json.loads(raw_p2)
        self.assertEqual(len(p2["rows"]), 1)
        self.assertEqual(p2["rows"][0]["npc_id"], 214954)

        st_bad, _ = self._get("/api/v1/vendors?page=0")
        self.assertEqual(st_bad, 400)
        st_bad2, _ = self._get("/api/v1/vendors?page_size=999")
        self.assertEqual(st_bad2, 400)

    def test_vendor_detail_standing_decode_positions_empty_and_404(self):
        st_api, raw_api = self._get("/api/v1/vendors/66")
        self.assertEqual(st_api, 200)
        api = json.loads(raw_api)
        self.assertEqual(api["kind"], "vendor")
        self.assertEqual(api["availability"], "available")
        self.assertEqual(api["hotfix"], {"status": "applied", "dbcache_sha256": "abc123"})
        self.assertEqual(len(api["stock"]), 3)
        r201 = api["stock"][0]
        self.assertEqual(r201["item_id"], 201)
        self.assertEqual(r201["client_buy_price"], 125)
        self.assertEqual(r201["costs_raw"], {"5": 125, "6": 113})
        self.assertEqual(r201["costs_decoded"][0]["standing"], "Friendly")
        self.assertEqual(r201["costs_decoded"][0]["provenance"], "client:GlobalStrings.FACTION_STANDING_LABEL5")
        self.assertEqual(r201["costs_decoded"][1]["standing"], "Honored")
        r202 = api["stock"][1]
        self.assertEqual(r202["costs_decoded"][0]["standing"], "Neutral")
        self.assertIsNone(r202["costs_decoded"][1]["standing"])
        self.assertEqual(r202["costs_decoded"][1]["provenance"], "raw_unmapped")
        self.assertEqual(api["positions"][0]["zone_id"], 12)

        st_html, html = self._get("/vendors/66")
        self.assertEqual(st_html, 200)
        self.assertIn("Friendly: 1s 25c", html)
        self.assertIn("Honored: 1s 13c", html)
        self.assertIn("Neutral: 50c", html)
        self.assertIn("standing 9: 45c", html)
        self.assertIn("no buy price in client export", html)
        self.assertIn("2/2 vendor entries", html)
        self.assertIn('/zones/12', html)
        self.assertIn(vendors_surface.EG_ATTRIBUTION, html)

        # Empty vendor 214954
        st_e_api, raw_e_api = self._get("/api/v1/vendors/214954")
        self.assertEqual(st_e_api, 200)
        e_api = json.loads(raw_e_api)
        self.assertEqual(e_api["availability"], "partial")
        self.assertEqual(e_api["gaps"], ["stock_not_recorded"])
        st_e_html, e_html = self._get("/vendors/214954")
        self.assertEqual(st_e_html, 200)
        self.assertIn("This is not a claim the vendor sells nothing", e_html)

        # Unknown vendor 999 (exists in npcs) -> 404 with /npcs/999 link
        st_404_api, raw_404_api = self._get("/api/v1/vendors/999")
        self.assertEqual(st_404_api, 404)
        self.assertEqual(json.loads(raw_404_api)["error"], "vendor_not_found")
        st_404_html, html_404 = self._get("/vendors/999")
        self.assertEqual(st_404_html, 404)
        self.assertIn('/npcs/999', html_404)

    def test_100_row_cap_and_api_uncapped(self):
        st_api, raw_api = self._get("/api/v1/vendors/67")
        self.assertEqual(st_api, 200)
        api = json.loads(raw_api)
        self.assertEqual(len(api["stock"]), 102)

        st_html, html = self._get("/vendors/67")
        self.assertEqual(st_html, 200)
        self.assertIn("Showing first 100 of 102", html)
        self.assertIn('/api/v1/vendors/67', html)

    def test_item_sold_by_and_empty_and_npc_link(self):
        st_api, raw_api = self._get("/api/v1/items/201")
        self.assertEqual(st_api, 200)
        api = json.loads(raw_api)
        self.assertEqual(api["sold_by"]["availability"], "available")
        self.assertEqual(api["sold_by"]["count"], 1)
        self.assertEqual(api["sold_by"]["rows"][0]["npc_id"], 66)

        st_html, html = self._get("/items/201")
        self.assertEqual(st_html, 200)
        self.assertIn('id="sold-by"', html)
        self.assertIn("Sold by", html)
        self.assertIn('/vendors/66', html)
        self.assertIn("Friendly: 1s 25c", html)
        self.assertIn('served client <span class="mono">1.60.1.71542</span>', html)
        self.assertIn("served client 1.60.1.71542", html)
        self.assertNotIn("{'version':", html)
        self.assertEqual(
            vendors_surface.item_sold_by_context(
                None, 201, client_build={"version": "1.60.1.71619"}
            )["meta"]["client_build"],
            "1.60.1.71619",
        )

        # Item 25 not sold by any vendor
        st_empty_api, raw_empty_api = self._get("/api/v1/items/25")
        self.assertEqual(st_empty_api, 200)
        e_api = json.loads(raw_empty_api)
        self.assertEqual(e_api["sold_by"]["availability"], "empty")
        self.assertIn("sold_by_not_recorded", e_api["gaps"])
        st_empty_html, empty_html = self._get("/items/25")
        self.assertEqual(st_empty_html, 200)
        self.assertIn("No recorded vendor in the EG Link sample sells this item", empty_html)

        # NPC 66 has "Vendor record" link; NPC 999 does not
        st_npc, npc_html = self._get("/npcs/66")
        self.assertEqual(st_npc, 200)
        self.assertIn('/vendors/66', npc_html)
        st_npc2, npc_html2 = self._get("/npcs/999")
        self.assertEqual(st_npc2, 200)
        self.assertNotIn("Vendor record", npc_html2)

    def test_oracle_absent_and_older_rules_503(self):
        old_oracle = Path(self.tmp.name) / "oracle_v12.sqlite"
        _make_oracle_v13_vendor_db(old_oracle, rules_version="1.2")
        srv_old = _FakeHandlerServer(self.client_db, old_oracle)
        self.addCleanup(srv_old.close)
        for path in ("/api/v1/vendors", "/api/v1/vendors/66", "/vendors", "/vendors/66"):
            try:
                urlopen(f"http://127.0.0.1:{srv_old.port}{path}", timeout=10)
                self.fail(f"Expected 503 for {path}")
            except HTTPError as err:
                self.assertEqual(err.code, 503, path)

    def test_openapi_schema_validates_vendor_responses(self):
        import jsonschema

        spec = json.loads((TOOLKIT / "notthott" / "data" / "openapi.json").read_text("utf-8"))
        components = spec["components"]["schemas"]
        resolver = jsonschema.RefResolver.from_schema({"components": {"schemas": components}})

        for path, schema_name in (
            ("/api/v1/vendors", "VendorIndexResponse"),
            ("/api/v1/vendors/66", "VendorRecord"),
            ("/api/v1/vendors/214954", "VendorRecord"),
            ("/api/v1/items/201", "ItemRecord"),
            ("/api/v1/items/25", "ItemRecord"),
        ):
            st, raw = self._get(path)
            self.assertEqual(st, 200, path)
            jsonschema.validate(instance=json.loads(raw), schema=components[schema_name], resolver=resolver)
