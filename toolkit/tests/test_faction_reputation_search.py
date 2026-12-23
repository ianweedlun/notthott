"""GAP-RED-2 + zone.record_api: faction/reputation search kinds and tabs,
and GET /api/v1/zones/{id}, on synthetic fixtures.

Factions live in the client ``Faction`` table (the layer /reputation and
/factions/{id} read), exactly as zones live in ``AreaTable``; ``reputation``
is the hub-view alias kind over the same Faction records and resolves to
the same /factions/{id} record pages. Fixtures add a Faction table to the
zone-search miniature. No real export rows.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

try:
    import yaml
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None

from test_npc_object_search import CLIENT_BUILD  # noqa: E402
from test_openapi_contract import validate_schema  # noqa: E402
from test_zone_search import ZoneSearchBase  # noqa: E402
from notthott import fts  # noqa: E402
from notthott.search_merge import merge_search_rows  # noqa: E402
from notthott.server import (  # noqa: E402
    _faction_candidates,
    _faction_search_total,
    _search_totals_by_kind,
    _zone_record,
    schema,
)


def _add_factions(db_path: str) -> None:
    conn = sqlite3.connect(db_path)
    try:
        conn.execute(
            "CREATE TABLE Faction (ID INTEGER, Name_lang TEXT,"
            " ReputationIndex INTEGER)"
        )
        rows = [(21, "Testwind", 0), (9999, "Needlewind", 1)]
        rows += [
            (100 + i, f"The Needlewind Threading {i}", None) for i in range(20)
        ]
        conn.executemany("INSERT INTO Faction VALUES (?, ?, ?)", rows)
        # resolve_zone selects ParentAreaID; the npc-search miniature's
        # AreaTable predates that column.
        conn.execute("ALTER TABLE AreaTable ADD COLUMN ParentAreaID INTEGER")
        conn.commit()
    finally:
        conn.close()


class FactionSearchBase(ZoneSearchBase):
    def setUp(self):
        super().setUp()
        _add_factions(self.db)


class FactionCandidateUnitTests(FactionSearchBase):
    def test_faction_candidates_tiering_exact_survives_cap(self):
        conn = schema.connect(self.db)
        try:
            # 20 lower-ID substring matches must not crowd the exact-name
            # faction 9999 out of a limit=5 candidate cap (cap-before-merge).
            cands = _faction_candidates(conn, "Needlewind", 5)
            self.assertEqual(cands[0], ("Needlewind", 9999))
            # Exact ID is the top tier.
            self.assertEqual(_faction_candidates(conn, "21", 5), [("Testwind", 21)])
            # Prefix beats substring within the SQL tiering.
            names = [name for name, _id in _faction_candidates(conn, "Testw", 5)]
            self.assertEqual(names, ["Testwind"])
        finally:
            conn.close()

    def test_faction_totals_agree_with_candidates(self):
        conn = schema.connect(self.db)
        wconn = sqlite3.connect(f"file:{self.world}?mode=ro", uri=True)
        try:
            self.assertEqual(_faction_search_total(conn, "Testwind"), 1)
            self.assertEqual(_faction_search_total(conn, "Needlewind"), 21)
            self.assertEqual(_faction_search_total(conn, "21"), 1)
            self.assertEqual(_faction_search_total(conn, ""), 0)
            # Alias kinds share the count: faction == reputation totals.
            totals = _search_totals_by_kind(conn, "Testwind", None, wconn)
            self.assertEqual(totals["faction"], 1)
            self.assertEqual(totals["reputation"], 1)
            totals = _search_totals_by_kind(conn, "", None, wconn)
            self.assertEqual(totals["faction"], 0)
            self.assertEqual(totals["reputation"], 0)
        finally:
            conn.close()
            wconn.close()


class FactionSearchApiTests(FactionSearchBase):
    def test_search_by_name_returns_faction_and_reputation_rows(self):
        status, data, _ = self._get("/api/v1/search?q=Testwind")
        self.assertEqual(status, 200)
        factions = [r for r in data["results"] if r["kind"] == "faction"]
        self.assertEqual([(r["id"], r["name"], r["path"]) for r in factions],
                         [(21, "Testwind", "/factions/21")])
        reputations = [r for r in data["results"] if r["kind"] == "reputation"]
        self.assertEqual([(r["id"], r["name"], r["path"]) for r in reputations],
                         [(21, "Testwind", "/factions/21")])
        # Totals count both alias kinds (distinct (kind, id) rows) and
        # nothing else matches Testwind in the fixtures.
        self.assertEqual(data["total"], 2)
        self.assertFalse(data["capped"])


    def test_search_by_exact_id_returns_faction_21(self):
        status, data, _ = self._get("/api/v1/search?q=21")
        self.assertEqual(status, 200)
        factions = [r for r in data["results"] if r["kind"] == "faction"]
        self.assertEqual([(r["id"], r["path"]) for r in factions], [(21, "/factions/21")])
        reputations = [r for r in data["results"] if r["kind"] == "reputation"]
        self.assertEqual([(r["id"], r["path"]) for r in reputations], [(21, "/factions/21")])

    def test_search_cap_before_merge_surfaces_exact_faction(self):
        status, data, _ = self._get("/api/v1/search?q=Needlewind&limit=5")
        self.assertEqual(status, 200)
        # 21 Faction matches x 2 alias kinds, before the cap.
        self.assertEqual(data["total"], 42)
        self.assertTrue(data["capped"])
        faction_ids = [r["id"] for r in data["results"] if r["kind"] == "faction"]
        self.assertIn(9999, faction_ids)
        self.assertEqual(faction_ids[0], 9999)
        reputation_ids = [r["id"] for r in data["results"] if r["kind"] == "reputation"]
        self.assertIn(9999, reputation_ids)

    def test_search_page_has_faction_and_reputation_tabs_with_counts(self):
        status, _, html = self._get("/search?q=Testwind")
        self.assertEqual(status, 200)
        self.assertIn('data-f="faction"', html)
        self.assertIn('Factions<span class="cnt">1 of 1</span>', html)
        self.assertIn('data-f="reputation"', html)
        self.assertIn('Reputation<span class="cnt">1 of 1</span>', html)
        self.assertIn('data-kind="faction"', html)
        self.assertIn('data-kind="reputation"', html)
        self.assertIn('href="/factions/21"', html)

    def test_search_page_no_faction_tabs_without_faction_match(self):
        status, _, html = self._get("/search?q=Synthetic")
        self.assertEqual(status, 200)
        self.assertNotIn('data-f="faction"', html)
        self.assertNotIn('data-f="reputation"', html)

    def test_faction_search_with_fts_sidecar_still_returns_factions(self):
        # The sidecar indexes only items/spells; factions must be bypassed
        # around it (candidates + totals), never silently dropped.
        index = str(Path(self.tmp.name) / "fts.sqlite")
        fts.build_index(self.db, index)
        _, port = self._start(world_db=self.world, fts_db=index)
        status, data, _ = self._get("/api/v1/search?q=Testwind", port)
        self.assertEqual(status, 200)
        factions = [r for r in data["results"] if r["kind"] == "faction"]
        self.assertEqual([(r["id"], r["path"]) for r in factions], [(21, "/factions/21")])
        reputations = [r for r in data["results"] if r["kind"] == "reputation"]
        self.assertEqual([(r["id"], r["path"]) for r in reputations], [(21, "/factions/21")])
        self.assertEqual(data["total"], 2)
        status, _, html = self._get("/search?q=Testwind", port)
        self.assertEqual(status, 200)
        self.assertIn('data-f="faction"', html)
        self.assertIn('data-f="reputation"', html)

    def test_faction_hit_validates_against_searchhit_schema(self):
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
        enum = components["SearchHit"]["properties"]["kind"]["enum"]
        self.assertIn("faction", enum)
        self.assertIn("reputation", enum)
        status, data, _ = self._get("/api/v1/search?q=Testwind")
        self.assertEqual(status, 200)
        for hit in data["results"]:
            validate_schema(hit, "SearchHit", components)


class FactionMergeTests(unittest.TestCase):
    def test_faction_exact_id_outranks_item_substring(self):
        rows = merge_search_rows(
            {}, None, "21", 10,
            candidates_by_kind={
                "item": [("The 21st Gleam", 7)],
                "faction": [("Testwind", 21)],
            },
        )
        self.assertEqual(rows[0], ("faction", 21, "Testwind"))

    def test_faction_candidates_kwarg_and_fair_share_presence(self):
        # Many item substring matches must not crowd the faction (or its
        # reputation alias) off the capped page.
        rows = merge_search_rows(
            [(f"Alpha item {i}", i) for i in range(10)],
            [],
            "alpha",
            4,
            faction_candidates=[("Alpha Reach", 12)],
            reputation_candidates=[("Alpha Reach", 12)],
        )
        self.assertIn(("faction", 12, "Alpha Reach"), rows)
        self.assertIn(("reputation", 12, "Alpha Reach"), rows)
        self.assertEqual(len(rows), 4)

    def test_faction_tiers_within_kind(self):
        rows = merge_search_rows(
            {}, None, "testwind", 10,
            faction_candidates=[("Old Testwind Ruin", 3), ("Testwind", 9),
                                ("Testwind Vale", 5)],
        )
        self.assertEqual([ident for _kind, ident, _name in rows], [9, 5, 3])

    def test_openapi_json_kind_enum_includes_faction_and_reputation(self):
        spec = json.loads(
            Path(__file__).resolve().parents[1]
            .joinpath("notthott/data/openapi.json").read_text()
        )
        enum = spec["components"]["schemas"]["SearchHit"]["properties"]["kind"]["enum"]
        self.assertIn("faction", enum)
        self.assertIn("reputation", enum)


class ZoneRecordApiTests(FactionSearchBase):
    def test_zone_record_api_44(self):
        status, rec, _ = self._get("/api/v1/zones/44")
        self.assertEqual(status, 200)
        self.assertEqual(rec["kind"], "zone")
        self.assertEqual(rec["id"], 44)
        # Provenance pin on every record, mirroring /api/v1/factions/{id}.
        self.assertEqual(rec["build"]["version"], CLIENT_BUILD)
        self.assertEqual(rec["fields"]["name"], "Test Redridge")
        self.assertEqual(rec["fields"]["state"], "no_uimap")
        self.assertEqual(rec["provenance"]["name"]["build"], CLIENT_BUILD)
        self.assertIn("uimap_id", rec["missing"])
        self.assertIn("no_uimap_assignment", rec["gaps"])
        self.assertEqual(rec["availability"], "partial")

    def test_zone_record_api_unknown_id_is_explicit_404(self):
        status, rec, _ = self._get("/api/v1/zones/99999")
        self.assertEqual(status, 404)
        self.assertEqual(rec["kind"], "zone")
        self.assertEqual(rec["id"], 99999)
        self.assertEqual(rec["availability"], "not_available")
        self.assertEqual(rec["gaps"], ["zone_not_found"])
        self.assertEqual(rec["build"]["version"], CLIENT_BUILD)

    def test_zone_record_api_invalid_id_is_400(self):
        status, rec, _ = self._get("/api/v1/zones/abc")
        self.assertEqual(status, 400)
        self.assertEqual(rec["error"], "invalid_id")

    def test_zone_record_quest_sort_unit(self):
        # Negative QuestSort ids are not reachable via the positive-id
        # path parser; the record builder still resolves them honestly.
        conn = schema.connect(self.db)
        try:
            rec = _zone_record(conn, -5)
        finally:
            conn.close()
        self.assertIsNotNone(rec)
        self.assertEqual(rec["fields"]["state"], "quest_sort")
        self.assertEqual(rec["fields"]["name"], "Test Sort")
        self.assertIn("quest_sort_category_has_no_map", rec["gaps"])

    def test_zone_record_validates_against_record_schema(self):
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
        self.assertIn("zone", components["RecordBase"]["properties"]["kind"]["enum"])
        status, rec, _ = self._get("/api/v1/zones/44")
        self.assertEqual(status, 200)
        validate_schema(rec, "ZoneRecord", components)
        status, rec, _ = self._get("/api/v1/zones/99999")
        self.assertEqual(status, 404)
        validate_schema(rec, "ZoneRecord", components)

    def test_openapi_json_documents_zone_record_path(self):
        spec = json.loads(
            Path(__file__).resolve().parents[1]
            .joinpath("notthott/data/openapi.json").read_text()
        )
        self.assertIn("/api/v1/zones/{zoneId}", spec["paths"])
        responses = spec["paths"]["/api/v1/zones/{zoneId}"]["get"]["responses"]
        self.assertEqual(set(responses), {"200", "400", "404", "503"})


if __name__ == "__main__":
    unittest.main()
