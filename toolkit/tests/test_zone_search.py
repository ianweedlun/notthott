"""GAP-1: zones in search (API + search page) on synthetic fixtures.

Zones live in the client AreaTable (the layer /zones and /zones/{id}
read); the world DB has no zones table. Fixtures reuse the
npc/object-search client/world miniatures and add AreaTable rows for
the tiering/non-ASCII cases. No real export rows.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import unittest
import urllib.parse
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

try:
    import yaml
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None

from test_npc_object_search import NpcObjectSearchBase  # noqa: E402
from test_openapi_contract import validate_schema  # noqa: E402
from notthott import fts  # noqa: E402
from notthott.search_merge import merge_search_rows  # noqa: E402
from notthott.server import (  # noqa: E402
    _search_totals_by_kind,
    _zone_candidates,
    _zone_search_total,
    schema,
)


def _add_zones(db_path: str) -> None:
    conn = sqlite3.connect(db_path)
    try:
        rows = [(9999, "Needlewood", "Needlewood")]
        rows += [
            (100 + i, f"The Needlewood Threading {i}", f"The Needlewood Threading {i}")
            for i in range(20)
        ]
        rows.append((2000, "Ünïcode Vale", "Ünïcode Vale"))
        conn.executemany("INSERT INTO AreaTable VALUES (?, ?, ?)", rows)
        conn.commit()
    finally:
        conn.close()


class ZoneSearchBase(NpcObjectSearchBase):
    def setUp(self):
        super().setUp()
        _add_zones(self.db)


class ZoneCandidateUnitTests(ZoneSearchBase):
    def test_zone_candidates_tiering_exact_survives_cap(self):
        conn = schema.connect(self.db)
        try:
            # 20 lower-ID substring matches must not crowd the exact-name
            # zone 9999 out of a limit=5 candidate cap (cap-before-merge).
            cands = _zone_candidates(conn, "Needlewood", 5)
            self.assertEqual(cands[0], ("Needlewood", 9999))
            self.assertNotIn(100, [ident for _name, ident in cands[:1]])
            # Exact ID is the top tier.
            self.assertEqual(_zone_candidates(conn, "44", 5), [("Test Redridge", 44)])
            # Prefix beats substring within the SQL tiering.
            names = [name for name, _id in _zone_candidates(conn, "Testw", 5)]
            self.assertEqual(names, ["Testwood"])
        finally:
            conn.close()

    def test_zone_totals_agree_with_candidates(self):
        conn = schema.connect(self.db)
        wconn = sqlite3.connect(f"file:{self.world}?mode=ro", uri=True)
        try:
            self.assertEqual(_zone_search_total(conn, "Testwood"), 1)
            self.assertEqual(_zone_search_total(conn, "Needlewood"), 21)
            self.assertEqual(_zone_search_total(conn, "44"), 1)
            self.assertEqual(_zone_search_total(conn, ""), 0)
            totals = _search_totals_by_kind(conn, "Testwood", None, wconn)
            self.assertEqual(totals["zone"], 1)
            totals = _search_totals_by_kind(conn, "", None, wconn)
            self.assertEqual(totals["zone"], 0)
        finally:
            conn.close()
            wconn.close()


class ZoneSearchApiTests(ZoneSearchBase):
    def test_search_by_name_returns_zone_row_and_path(self):
        status, data, _ = self._get("/api/v1/search?q=Testwood")
        self.assertEqual(status, 200)
        zones = [r for r in data["results"] if r["kind"] == "zone"]
        self.assertEqual([(r["id"], r["name"], r["path"]) for r in zones],
                         [(10, "Testwood", "/zones/10")])
        # Totals include the zone: it is the only Testwood match anywhere.
        self.assertEqual(data["total"], 1)
        self.assertFalse(data["capped"])
        status, _, _ = self._get("/zones/10")
        self.assertEqual(status, 200)

    def test_search_by_exact_id_returns_zone_44(self):
        status, data, _ = self._get("/api/v1/search?q=44")
        self.assertEqual(status, 200)
        zones = [r for r in data["results"] if r["kind"] == "zone"]
        self.assertEqual([(r["id"], r["name"], r["path"]) for r in zones],
                         [(44, "Test Redridge", "/zones/44")])
        status, _, _ = self._get("/zones/44")
        self.assertEqual(status, 200)

    def test_search_non_ascii_zone_name(self):
        q = urllib.parse.quote("Ünïcode")
        status, data, _ = self._get(f"/api/v1/search?q={q}")
        self.assertEqual(status, 200)
        zones = [r for r in data["results"] if r["kind"] == "zone"]
        self.assertEqual([(r["id"], r["path"]) for r in zones], [(2000, "/zones/2000")])

    def test_search_cap_before_merge_surfaces_exact_zone(self):
        status, data, _ = self._get("/api/v1/search?q=Needlewood&limit=5")
        self.assertEqual(status, 200)
        self.assertEqual(data["total"], 21)
        self.assertTrue(data["capped"])
        zone_ids = [r["id"] for r in data["results"] if r["kind"] == "zone"]
        self.assertIn(9999, zone_ids)
        self.assertEqual(zone_ids[0], 9999)

    def test_search_page_has_zones_tab_with_count(self):
        status, _, html = self._get("/search?q=Testwood")
        self.assertEqual(status, 200)
        self.assertIn('data-f="zone"', html)
        self.assertIn('Zones<span class="cnt">1 of 1</span>', html)
        self.assertIn('data-kind="zone"', html)
        self.assertIn('href="/zones/10"', html)

    def test_search_page_no_zone_tab_without_zone_match(self):
        status, _, html = self._get("/search?q=Synthetic")
        self.assertEqual(status, 200)
        self.assertNotIn('data-f="zone"', html)

    def test_zone_search_with_fts_sidecar_still_returns_zones(self):
        # The sidecar indexes only items/spells; zones must be bypassed
        # around it (candidates + totals), never silently dropped.
        index = str(Path(self.tmp.name) / "fts.sqlite")
        fts.build_index(self.db, index)
        _, port = self._start(world_db=self.world, fts_db=index)
        status, data, _ = self._get("/api/v1/search?q=Testwood", port)
        self.assertEqual(status, 200)
        zones = [r for r in data["results"] if r["kind"] == "zone"]
        self.assertEqual([(r["id"], r["path"]) for r in zones], [(10, "/zones/10")])
        self.assertEqual(data["total"], 1)
        status, _, html = self._get("/search?q=Testwood", port)
        self.assertEqual(status, 200)
        self.assertIn('data-f="zone"', html)

    def test_zone_hit_validates_against_searchhit_schema(self):
        if yaml is None:
            self.skipTest("PyYAML not available")
        try:
            import jsonschema  # noqa: F401
        except ImportError:
            self.skipTest("jsonschema not available")
        spec = yaml.safe_load(
            Path(__file__).resolve().parents[1].joinpath("openapi.yaml").read_text()
        )
        components = spec["components"]["schemas"]
        self.assertIn("zone", components["SearchHit"]["properties"]["kind"]["enum"])
        status, data, _ = self._get("/api/v1/search?q=Testwood")
        self.assertEqual(status, 200)
        for hit in data["results"]:
            validate_schema(hit, "SearchHit", components)


class ZoneMergeTests(unittest.TestCase):
    def test_zone_exact_id_outranks_item_substring(self):
        rows = merge_search_rows(
            {}, None, "44", 10,
            candidates_by_kind={
                "item": [("The 44th Gleam", 7)],
                "zone": [("Test Redridge", 44)],
            },
        )
        self.assertEqual(rows[0], ("zone", 44, "Test Redridge"))

    def test_zone_candidates_kwarg_and_fair_share_presence(self):
        # Many item substring matches must not crowd the zone off the
        # capped page: the fair-share reserve keeps >=1 zone slot.
        rows = merge_search_rows(
            [(f"Alpha item {i}", i) for i in range(10)],
            [],
            "alpha",
            4,
            zone_candidates=[("Alpha Vale", 12)],
        )
        self.assertIn(("zone", 12, "Alpha Vale"), rows)
        self.assertEqual(len(rows), 4)

    def test_zone_tiers_within_kind(self):
        rows = merge_search_rows(
            {}, None, "testwood", 10,
            zone_candidates=[("Old Testwood Ruin", 3), ("Testwood", 9),
                             ("Testwood Vale", 5)],
        )
        self.assertEqual([ident for _kind, ident, _name in rows], [9, 5, 3])

    def test_openapi_json_kind_enum_includes_zone(self):
        spec = json.loads(
            Path(__file__).resolve().parents[1]
            .joinpath("notthott/data/openapi.json").read_text()
        )
        enum = spec["components"]["schemas"]["SearchHit"]["properties"]["kind"]["enum"]
        self.assertIn("zone", enum)


if __name__ == "__main__":
    unittest.main()
