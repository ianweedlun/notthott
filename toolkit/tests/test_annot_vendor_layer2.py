"""Vendor-depth layer-2 (annot:foreverdb-addon) tests on synthetic fixtures.

Covers the pilot consumer on /vendors/{id} + /api/v1/vendors/{id}:
- layer-2 annotation block (vp + vlim) with provenance + counts exact vs SQL;
- never merged into the EG Link tier (D3=A); price conflict visible;
- annotation-only vendors (absent from EG) surface via the layer-2 section;
- EG /api/v1/vendors count unchanged;
- missing --annot-foreverdb-db flag => honest "not configured" state;
- page <-> API parity, JS-off readable HTML, OpenAPI schema validity;
- pinned real-store parity (skipped when the private store is absent).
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

from notthott import annot_store, server, vendors_surface  # noqa: E402
from tests.test_held_vendors import (  # noqa: E402
    _make_oracle_v13_vendor_db,
    _make_vendor_client_db,
)

REAL_ANNOT = Path("/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite")
HEADING = "annot:foreverdb-addon (server-derived + recorded, source not recorded per field)"
COMMIT = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
TAG = "v2026.12.22.302"
RETRIEVED = "2026-12-22T19:46:03.431911+00:00"

ANNOT_META = {
    "layer": "annot:foreverdb-addon",
    "source": "annot:foreverdb-addon",
    "source_commit": COMMIT,
    "release_tag": TAG,
    "data_hash": "0c26da723291724e",
    "build": "2026-12-22",
    "target_build": "1.60.1.71542",
    "retrieved_at": RETRIEVED,
    "provenance_note": "source not recorded per field",
}

# Vendor 66 (EG + annotation): 201 price 120 differs from EG costs {5:125, 6:113};
# 202 price 0 => unknown (not free), no 0-claim; 203 price 45 matches EG cost {7:45}.
ANNOT_VP = {
    "66": {
        "201": [120, 1, None, None],
        "202": [0, 1, None, None],
        "203": [45, 1, None, None],
    },
    "5193": {"5976": [9000, 1, None, None]},  # vp-only, absent from EG
}
ANNOT_VLIM = {
    "66": {"201": [1, 7200]},
    "10618": {"13086": [1, 43200]},  # vlim-only, absent from EG
}


def make_annot_store(path: Path) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE "vp" (
                entity_key TEXT PRIMARY KEY, value_json TEXT NOT NULL,
                layer TEXT NOT NULL, source TEXT NOT NULL, source_commit TEXT NOT NULL,
                data_hash TEXT NOT NULL, build TEXT NOT NULL, target_build TEXT NOT NULL,
                retrieved_at TEXT NOT NULL
            );
            CREATE TABLE "vlim" (
                entity_key TEXT PRIMARY KEY, value_json TEXT NOT NULL,
                layer TEXT NOT NULL, source TEXT NOT NULL, source_commit TEXT NOT NULL,
                data_hash TEXT NOT NULL, build TEXT NOT NULL, target_build TEXT NOT NULL,
                retrieved_at TEXT NOT NULL
            );
            CREATE TABLE import_meta (
                key TEXT PRIMARY KEY, value TEXT,
                layer TEXT NOT NULL, source TEXT NOT NULL, source_commit TEXT NOT NULL,
                data_hash TEXT NOT NULL, build TEXT NOT NULL, target_build TEXT NOT NULL,
                retrieved_at TEXT NOT NULL
            );
            """
        )
        prov = (
            "annot:foreverdb-addon", "annot:foreverdb-addon", COMMIT,
            "0c26da723291724e", "2026-12-22", "1.60.1.71542", RETRIEVED,
        )
        for table, rows in (("vp", ANNOT_VP), ("vlim", ANNOT_VLIM)):
            for key, value in rows.items():
                conn.execute(
                    f'INSERT INTO "{table}" (entity_key, value_json, layer, source, '
                    "source_commit, data_hash, build, target_build, retrieved_at) "
                    "VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
                    (key, json.dumps(value), *prov),
                )
        for key, value in ANNOT_META.items():
            conn.execute(
                "INSERT INTO import_meta (key, value, layer, source, source_commit, "
                "data_hash, build, target_build, retrieved_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
                (key, value, *prov),
            )
        conn.commit()
    finally:
        conn.close()


def _make_client_and_oracle(client_db: Path, oracle_db: Path) -> None:
    _make_vendor_client_db(client_db)
    _make_oracle_v13_vendor_db(oracle_db)
    conn = sqlite3.connect(client_db)
    with conn:
        for iid, name in ((5976, "Annotation Item 5976"), (13086, "Limit Item 13086")):
            conn.execute(
                "INSERT INTO Item (ID, ClassID, SubclassID, Material, IconFileDataID, InventoryType) "
                "VALUES (?, 2, 7, 1, 135349, 13)",
                (iid,),
            )
            conn.execute(
                "INSERT INTO ItemSparse (ID, Display_lang, Description_lang, ItemLevel, "
                "RequiredLevel, OverallQualityID, InventoryType) VALUES (?, ?, 'Synthetic item', 10, 1, 2, 13)",
                (iid, name),
            )
    conn.close()
    oconn = sqlite3.connect(oracle_db)
    with oconn:
        oconn.executemany(
            "INSERT INTO npcs (id, name, name_src, present_in) VALUES (?, ?, 'oracle', '[]')",
            [
                (5193, "Synthetic Annotation-Only Vendor"),
                (10618, "Synthetic Limit-Only Vendor"),
            ],
        )
    oconn.close()


def _sql_annotation_counts(annot_db: Path, npc_id: int) -> dict[str, int]:
    """Independent SQL+JSON scan (not via annot_store) for exact comparison."""
    conn = sqlite3.connect(f"file:{annot_db}?mode=ro", uri=True)
    try:
        def scan(table: str):
            npcs = 0
            entries = 0
            items: set[str] = set()
            for (vj,) in conn.execute(f'SELECT value_json FROM "{table}"').fetchall():
                npcs += 1
                d = json.loads(vj)
                entries += len(d)
                items.update(d.keys())
            return npcs, entries, len(items)

        def vendor(table: str):
            row = conn.execute(
                f'SELECT value_json FROM "{table}" WHERE entity_key = ?', (str(npc_id),)
            ).fetchone()
            return json.loads(row[0]) if row else {}

        vp_npcs, vp_entries, vp_items = scan("vp")
        vlim_npcs, vlim_entries, vlim_items = scan("vlim")
        vp_v = vendor("vp")
        vlim_v = vendor("vlim")
        return {
            "vp_entries": len(vp_v),
            "vp_items": len({str(k) for k in vp_v}),
            "vp_unknown_price_entries": sum(
                1 for val in vp_v.values() if isinstance(val, list) and val and val[0] == 0
            ),
            "vlim_entries": len(vlim_v),
            "vlim_items": len({str(k) for k in vlim_v}),
            "store_vp_npcs": vp_npcs,
            "store_vp_entries": vp_entries,
            "store_vp_items": vp_items,
            "store_vlim_npcs": vlim_npcs,
            "store_vlim_entries": vlim_entries,
            "store_vlim_items": vlim_items,
        }
    finally:
        conn.close()


def _counts_text(c: dict[str, int]) -> str:
    return (
        f'<p class="sources-sample-lead">This vendor: vp {c["vp_entries"]:,} entries / '
        f'{c["vp_items"]:,} items ({c["vp_unknown_price_entries"]:,} unknown price) · '
        f'vlim {c["vlim_entries"]:,} entries / {c["vlim_items"]:,} items.</p>'
        f'<p class="sources-sample-lead">Store totals: vp {c["store_vp_npcs"]:,} NPCs / '
        f'{c["store_vp_entries"]:,} entries / {c["store_vp_items"]:,} items · '
        f'vlim {c["store_vlim_npcs"]:,} NPCs / {c["store_vlim_entries"]:,} entries / '
        f'{c["store_vlim_items"]:,} items.</p>'
    )


class _FakeServer:
    def __init__(self, db_path: Path, oracle_path: Path, annot_path: Path | None):
        self.httpd = server.make_server(
            db_path,
            db_path.parent / "audit.jsonl",
            port=0,
            oracle_db=oracle_path,
            annot_foreverdb_db=annot_path,
        )
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def close(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=2)


class VendorAnnotationLayer2Tests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.client_db = Path(self.tmp.name) / "client.sqlite"
        self.oracle_db = Path(self.tmp.name) / "oracle.sqlite"
        self.annot_db = Path(self.tmp.name) / "annot.sqlite"
        _make_client_and_oracle(self.client_db, self.oracle_db)
        make_annot_store(self.annot_db)
        self.srv = _FakeServer(self.client_db, self.oracle_db, self.annot_db)
        self.addCleanup(self.srv.close)

    def _get(self, srv: _FakeServer, path: str) -> tuple[int, str]:
        url = f"http://127.0.0.1:{srv.port}{path}"
        try:
            with urlopen(url, timeout=10) as resp:
                return resp.status, resp.read().decode("utf-8")
        except HTTPError as err:
            return err.code, err.read().decode("utf-8")

    def test_vendor_66_annotation_block_counts_sql_exact_and_conflict(self):
        st, raw = self._get(self.srv, "/api/v1/vendors/66")
        self.assertEqual(st, 200)
        api = json.loads(raw)
        self.assertTrue(api["eg_present"])
        ann = api["annotation"]
        self.assertEqual(ann["availability"], "available")
        self.assertIsNone(ann["reason"])
        self.assertEqual(
            ann["layer"],
            {
                "name": "annot:foreverdb-addon",
                "source_commit": COMMIT,
                "release_tag": TAG,
                "source_build": "1.60.1.71542",
                "retrieved_at": RETRIEVED,
                "data_hash": "0c26da723291724e",
                "honesty": "server-derived + recorded; source not recorded per field",
                "provenance_note": "source not recorded per field",
            },
        )
        self.assertEqual(ann["counts"], _sql_annotation_counts(self.annot_db, 66))
        self.assertEqual(ann["counts"]["vp_entries"], 3)
        self.assertEqual(ann["counts"]["vp_unknown_price_entries"], 1)
        self.assertEqual(ann["counts"]["vlim_entries"], 1)
        self.assertEqual(ann["counts"]["store_vp_npcs"], 2)
        self.assertEqual(ann["counts"]["store_vp_entries"], 4)
        self.assertEqual(ann["counts"]["store_vp_items"], 4)
        self.assertEqual(ann["counts"]["store_vlim_npcs"], 2)
        self.assertEqual(ann["counts"]["store_vlim_entries"], 2)
        self.assertEqual(ann["not_imported_tables"], ["vend", "fvend", "nsvc"])

        vp = {r["item_id"]: r for r in ann["vp"]}
        self.assertEqual(sorted(vp), [201, 202, 203])
        self.assertEqual(vp[201]["name"], "Vendor Item 201")
        self.assertEqual(vp[201]["price"], {"state": "recorded", "copper": 120, "note": None})
        self.assertEqual(vp[201]["values"], [120, 1, None, None])
        self.assertEqual(
            vp[201]["conflict"],
            {
                "annotation_copper": 120,
                "eg_costs_copper": [113, 125],
                "eg_client_buy_price": 125,
            },
        )
        # price 0 => typed unknown, never a free/0 claim
        self.assertEqual(
            vp[202]["price"],
            {"state": "unknown", "copper": None, "note": "price 0 = unknown (not free)"},
        )
        self.assertIsNone(vp[202]["price"]["copper"])
        self.assertIsNone(vp[202]["conflict"])
        # 45 matches the EG recorded cost (key 7 = 45): no conflict
        self.assertEqual(vp[203]["price"]["copper"], 45)
        self.assertIsNone(vp[203]["conflict"])
        self.assertEqual(
            ann["vlim"],
            [{"item_id": 201, "name": "Vendor Item 201", "values": [1, 7200]}],
        )
        self.assertEqual(api["layers"]["annot:foreverdb-addon"], "available")

        # D3=A: EG stock tier untouched — annotation never merged in or preferred.
        stock = {s["item_id"]: s for s in api["stock"]}
        self.assertEqual(stock[201]["costs_raw"], {"5": 125, "6": 113})
        self.assertEqual(stock[201]["client_buy_price"], 125)
        self.assertEqual(stock[201]["costs_decoded"][0]["standing"], "Friendly")

        # HTML page <-> API parity on the annotation block (JS-off readable).
        st_h, html = self._get(self.srv, "/vendors/66")
        self.assertEqual(st_h, 200)
        self.assertIn(f"<h2>{HEADING}</h2>", html)
        self.assertIn(_counts_text(ann["counts"]), html)
        self.assertIn("unknown (not free)", html)
        self.assertIn("annotation 1s 20c vs EG recorded 1s 13c, 1s 25c", html)
        self.assertIn("both shown; no layer preferred", html)
        self.assertIn("<td class=\"mono\">[120, 1, null, null]</td>", html)
        self.assertIn("<td class=\"mono\">[1, 7200]</td>", html)
        self.assertIn(vendors_surface.ANNOT_LAYER_HEADING, html)
        self.assertIn("Not imported: vend, fvend, nsvc", html)
        self.assertIn(COMMIT, html)
        self.assertIn("v2026.12.22.302", html)

    def test_eg_index_count_unchanged_with_annotation_flag(self):
        st, raw = self._get(self.srv, "/api/v1/vendors")
        self.assertEqual(st, 200)
        api = json.loads(raw)
        self.assertEqual(api["counts"]["vendors"], 3)
        self.assertEqual(api["counts"]["stock_entries"], 105)
        self.assertEqual(api["counts"]["distinct_items"], 104)
        self.assertEqual(api["total"], 3)
        self.assertNotIn("annotation", api)
        st_h, html = self._get(self.srv, "/vendors")
        self.assertEqual(st_h, 200)
        self.assertIn("3 vendors", html)
        self.assertIn("105 stock entries", html)
        self.assertNotIn("Synthetic Annotation-Only Vendor", html)

    def test_annotation_only_vp_vendor_surfaces_under_heading(self):
        st, raw = self._get(self.srv, "/api/v1/vendors/5193")
        self.assertEqual(st, 200)
        api = json.loads(raw)
        self.assertEqual(api["kind"], "vendor")
        self.assertFalse(api["eg_present"])
        self.assertEqual(api["availability"], "partial")
        self.assertEqual(api["fields"]["name"], "Synthetic Annotation-Only Vendor")
        self.assertEqual(api["fields"]["entries_count"], 0)
        self.assertEqual(api["stock"], [])
        self.assertEqual(api["gaps"], ["vendor_not_in_eg_sample", "stock_not_recorded"])
        self.assertEqual(api["layers"]["world:eglink"], "empty")
        ann = api["annotation"]
        self.assertEqual(ann["availability"], "available")
        self.assertEqual(ann["counts"], _sql_annotation_counts(self.annot_db, 5193))
        self.assertEqual(ann["counts"]["vp_entries"], 1)
        self.assertEqual(ann["counts"]["vlim_entries"], 0)
        self.assertEqual(
            ann["vp"],
            [
                {
                    "item_id": 5976,
                    "name": "Annotation Item 5976",
                    "price": {"state": "recorded", "copper": 9000, "note": None},
                    "values": [9000, 1, None, None],
                    "conflict": None,
                }
            ],
        )
        self.assertEqual(ann["vlim"], [])

        st_h, html = self._get(self.srv, "/vendors/5193")
        self.assertEqual(st_h, 200)
        self.assertIn("Synthetic Annotation-Only Vendor", html)
        self.assertIn(f"<h2>{HEADING}</h2>", html)
        self.assertIn("Not in the EG Link recorded-vendor sample", html)
        self.assertIn(_counts_text(ann["counts"]), html)
        self.assertIn('<a href="/items/5976">Annotation Item 5976</a>', html)
        self.assertIn("90s", html)
        self.assertIn('id="annotation-layer2"', html)
        # JS-off: raw HTML already carries the annotation table rows.
        self.assertIn("<th>Annotation price</th>", html)
        self.assertIn("<th>vp entry (positional)</th>", html)
        self.assertIn("No vlim rows recorded for this vendor in the annotation store.", html)

    def test_vlim_only_vendor_and_eg_empty_vendor(self):
        st, raw = self._get(self.srv, "/api/v1/vendors/10618")
        self.assertEqual(st, 200)
        api = json.loads(raw)
        self.assertFalse(api["eg_present"])
        ann = api["annotation"]
        self.assertEqual(ann["availability"], "available")
        self.assertEqual(ann["counts"], _sql_annotation_counts(self.annot_db, 10618))
        self.assertEqual(ann["vp"], [])
        self.assertEqual(
            ann["vlim"],
            [{"item_id": 13086, "name": "Limit Item 13086", "values": [1, 43200]}],
        )
        st_h, html = self._get(self.srv, "/vendors/10618")
        self.assertEqual(st_h, 200)
        self.assertIn(f"<h2>{HEADING}</h2>", html)
        self.assertIn("vlim 1 entries / 1 items", html)
        self.assertIn("No vp rows recorded for this vendor in the annotation store.", html)
        self.assertIn("<th>vlim entry (positional)</th>", html)
        self.assertIn("Limit Item 13086", html)

        # EG vendor with no annotation rows: honest empty layer-2 state.
        st2, raw2 = self._get(self.srv, "/api/v1/vendors/214954")
        self.assertEqual(st2, 200)
        api2 = json.loads(raw2)
        self.assertEqual(api2["annotation"]["availability"], "empty")
        self.assertEqual(api2["annotation"]["vp"], [])
        self.assertEqual(api2["annotation"]["vlim"], [])
        st2_h, html2 = self._get(self.srv, "/vendors/214954")
        self.assertEqual(st2_h, 200)
        self.assertIn("No vp or vlim rows recorded for this vendor", html2)

        # Unknown NPC stays 404.
        st3, _ = self._get(self.srv, "/api/v1/vendors/999")
        self.assertEqual(st3, 404)

    def test_missing_flag_is_honest_state_not_error(self):
        srv = _FakeServer(self.client_db, self.oracle_db, None)
        self.addCleanup(srv.close)
        st, raw = self._get(srv, "/api/v1/vendors/66")
        self.assertEqual(st, 200)
        api = json.loads(raw)
        ann = api["annotation"]
        self.assertEqual(ann["availability"], "unavailable")
        self.assertEqual(ann["reason"], "annotation_layer_not_configured")
        self.assertIsNone(ann["layer"])
        self.assertEqual(ann["vp"], [])
        self.assertEqual(ann["vlim"], [])
        self.assertEqual(ann["counts"]["vp_entries"], 0)
        self.assertEqual(api["layers"]["annot:foreverdb-addon"], "unavailable")
        st_h, html = self._get(srv, "/vendors/66")
        self.assertEqual(st_h, 200)
        self.assertIn(f"<h2>{HEADING}</h2>", html)
        self.assertIn("Annotation layer not configured", html)
        self.assertIn("No annotation data is claimed", html)
        # Annotation-only vendor cannot be known without the flag -> 404.
        st404, _ = self._get(srv, "/api/v1/vendors/5193")
        self.assertEqual(st404, 404)
        st404_h, _ = self._get(srv, "/vendors/5193")
        self.assertEqual(st404_h, 404)

    def test_openapi_schema_validates_vendor_responses_with_annotation(self):
        import jsonschema

        spec = json.loads(
            (TOOLKIT / "notthott" / "data" / "openapi.json").read_text("utf-8")
        )
        components = spec["components"]["schemas"]
        resolver = jsonschema.RefResolver.from_schema(
            {"components": {"schemas": components}}
        )
        for path in (
            "/api/v1/vendors/66",
            "/api/v1/vendors/5193",
            "/api/v1/vendors/10618",
            "/api/v1/vendors/214954",
        ):
            st, raw = self._get(self.srv, path)
            self.assertEqual(st, 200, path)
            jsonschema.validate(
                instance=json.loads(raw),
                schema=components["VendorRecord"],
                resolver=resolver,
            )
        srv = _FakeServer(self.client_db, self.oracle_db, None)
        self.addCleanup(srv.close)
        st, raw = self._get(srv, "/api/v1/vendors/66")
        self.assertEqual(st, 200)
        jsonschema.validate(
            instance=json.loads(raw),
            schema=components["VendorRecord"],
            resolver=resolver,
        )


@unittest.skipUnless(REAL_ANNOT.exists(), "pinned annot store not present on this host")
class RealAnnotStoreParityTests(unittest.TestCase):
    def test_store_counts_match_sql_exactly(self):
        conn = annot_store.open_store(REAL_ANNOT)
        self.assertIsNotNone(conn)
        assert conn is not None
        self.addCleanup(conn.close)
        counts = annot_store.store_counts(conn)
        self.assertEqual(
            counts,
            {
                "vp_npcs": 615,
                "vp_entries": 9207,
                "vp_items": 1754,
                "vlim_npcs": 296,
                "vlim_entries": 1038,
                "vlim_items": 341,
            },
        )
        # Independent SQL+JSON scan on the private store.
        expected = _sql_annotation_counts(REAL_ANNOT, 66)
        self.assertEqual(
            {k: expected[k] for k in expected if k.startswith("store_")},
            {
                "store_vp_npcs": counts["vp_npcs"],
                "store_vp_entries": counts["vp_entries"],
                "store_vp_items": counts["vp_items"],
                "store_vlim_npcs": counts["vlim_npcs"],
                "store_vlim_entries": counts["vlim_entries"],
                "store_vlim_items": counts["vlim_items"],
            },
        )

    def test_provenance_pin_and_vendor_66_counts(self):
        conn = annot_store.open_store(REAL_ANNOT)
        assert conn is not None
        self.addCleanup(conn.close)
        prov = annot_store.provenance(conn)
        assert prov is not None
        self.assertEqual(prov["name"], "annot:foreverdb-addon")
        self.assertEqual(prov["source_commit"], COMMIT)
        self.assertEqual(prov["release_tag"], TAG)
        self.assertEqual(prov["source_build"], "1.60.1.71542")
        self.assertEqual(prov["retrieved_at"], RETRIEVED)
        self.assertEqual(
            prov["honesty"],
            "server-derived + recorded; source not recorded per field",
        )
        block = annot_store.vendor_annotation(conn, 66)
        self.assertEqual(block["availability"], "available")
        self.assertEqual(block["counts"], _sql_annotation_counts(REAL_ANNOT, 66))
        self.assertEqual(block["counts"]["vp_entries"], 21)
        self.assertEqual(block["counts"]["vlim_entries"], 1)


if __name__ == "__main__":
    unittest.main()
