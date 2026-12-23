"""Tests for the `route` ask view (ask-graphics Card C, brief §1.5).

Synthetic client fixture only: a miniature TaxiNodes/TaxiPath/
TaxiPathNode graph plus continent UiMap assignments, layered on
test_notthott.make_db. No real export rows.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "validation"))

try:
    import yaml
    from jsonschema import validate
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None
    validate = None

from test_notthott import make_db  # noqa: E402
from notthott import ask, schema  # noqa: E402
from notthott.server import _ask_html, _ask_view  # noqa: E402

EK_REGION = (-16000.0, -19199.900390625, 7466.60009765625, 16000.0)
KAL_REGION = (-11733.2998046875, -19733.2109375, 12799.900390625, 17066.599609375)


def make_route_db(directory: str) -> str:
    path = str(Path(directory) / "route.sqlite")
    make_db(path)
    conn = sqlite3.connect(path)
    conn.executescript(
        """
        CREATE TABLE TaxiNodes(ID INTEGER, Name_lang TEXT, Pos_0 REAL,
            Pos_1 REAL, Pos_2 REAL, ContinentID INTEGER);
        CREATE TABLE TaxiPath(ID INTEGER, FromTaxiNode INTEGER,
            ToTaxiNode INTEGER, Cost INTEGER);
        CREATE TABLE TaxiPathNode(Loc_0 REAL, Loc_1 REAL, Loc_2 REAL,
            ID INTEGER, PathID INTEGER, NodeIndex INTEGER);
        CREATE TABLE UiMap(ID INTEGER, Name_lang TEXT, ParentUiMapID INTEGER,
            Type INTEGER);
        CREATE TABLE UiMapAssignment(ID INTEGER, UiMapID INTEGER, MapID INTEGER,
            AreaID INTEGER, Region_0 REAL, Region_1 REAL, Region_3 REAL,
            Region_4 REAL);
        """
    )
    nodes = [
        (2, "Stormwind, Elwynn", -8832.77, 478.62, 109.62, 0),
        (4, "Sentinel Hill, Westfall", -10628.89, 1036.68, 34.06, 0),
        (6, "Ironforge, Dun Morogh", -4821.78, -1155.44, 502.21, 0),
        (12, "Darkshire, Duskwood", -10515.46, -1261.65, 41.34, 0),
        (23, "Orgrimmar, Durotar", 1677.59, -4315.71, 61.17, 1),
        (60, "Crossmeadow", 1000.0, -4000.0, 0.0, 1),
        (70, "Twin, North", -9000.0, 0.0, 0.0, 0),
        (71, "Twin, South", -9100.0, 0.0, 0.0, 0),
        (80, "Alpha Field", -8000.0, 0.0, 0.0, 0),
        (81, "Beta Field", -7000.0, 0.0, 0.0, 0),
        (82, "Gamma Field", -6000.0, 0.0, 0.0, 0),
        # A 5-leg chain 50->51->52->53->54->55 (over the 4-leg cap).
        *[(50 + i, f"Chain {50 + i}", -5000.0 + i * 100, 0.0, 0.0, 0) for i in range(6)],
    ]
    conn.executemany("INSERT INTO TaxiNodes VALUES (?,?,?,?,?,?)", nodes)
    paths = [
        (13, 2, 6, 50), (12, 6, 2, 50),
        (6, 2, 4, 110), (250, 4, 12, 330), (23, 2, 12, 330),
        (800, 80, 81, 10), (801, 81, 82, 20),
        (600, 2, 60, 0),
        (900, 999, 2, 0), (901, 2, 999, 0),      # missing-node paths
        (902, 2, 4, 0),                            # no path-node rows: skipped
        (903, 2, 2, 0),                            # self-loop: skipped
        *[(500 + i, 50 + i, 51 + i, 5) for i in range(5)],
    ]
    conn.executemany("INSERT INTO TaxiPath VALUES (?,?,?,?)", paths)
    pts: list[tuple] = []
    nid = 0
    for pid, frm, to, _cost in paths:
        if pid == 902:
            continue  # deliberately zero TaxiPathNode rows
        frm_row = next(n for n in nodes if n[0] == frm) if frm in {n[0] for n in nodes} else nodes[0]
        to_row = next(n for n in nodes if n[0] == to) if to in {n[0] for n in nodes} else nodes[0]
        for step in range(3):
            nid += 1
            frac = step / 2
            pts.append((
                frm_row[2] + (to_row[2] - frm_row[2]) * frac,
                frm_row[3] + (to_row[3] - frm_row[3]) * frac,
                frm_row[4] + (to_row[4] - frm_row[4]) * frac,
                nid, pid, step,
            ))
    conn.executemany("INSERT INTO TaxiPathNode VALUES (?,?,?,?,?,?)", pts)
    conn.executemany(
        "INSERT INTO UiMap VALUES (?,?,?,?)",
        [(1415, "Eastern Kingdoms", 947, 2), (1414, "Kalimdor", 947, 2)],
    )
    conn.executemany(
        "INSERT INTO UiMapAssignment VALUES (?,?,?,?,?,?,?,?)",
        [
            (1, 1415, 0, 0, *EK_REGION),
            (2, 1414, 1, 0, *KAL_REGION),
        ],
    )
    conn.commit()
    conn.close()
    return path


class RouteEngineTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = make_route_db(self.tmp.name)
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def _ask(self, query):
        return ask.ask(self.conn, query)

    def test_single_leg_route_shape(self):
        result = self._ask("how do I get from Stormwind to Ironforge")
        self.assertEqual(result["intent"], "route_flight")
        self.assertEqual(result["status"], "answered")
        view = result["view"]
        self.assertEqual(view["kind"], "route")
        self.assertEqual(view["mode"], "flight")
        self.assertEqual(view["uimap"]["id"], 1415)
        self.assertEqual(view["uimap"]["name"], "Eastern Kingdoms")
        self.assertEqual(view["from"]["taxi_node"], 2)
        self.assertEqual(view["to"]["taxi_node"], 6)
        self.assertAlmostEqual(view["from"]["x"], 44.09, places=1)
        self.assertAlmostEqual(view["from"]["y"], 69.46, places=1)
        self.assertEqual(
            [(leg["path_id"], leg["cost"]) for leg in view["legs"]], [(13, 50)]
        )
        self.assertEqual(view["legs"][0]["node_count"], 3)
        self.assertEqual(len(view["legs"][0]["points"]), 3)
        self.assertEqual(view["rows"][0]["leg"], 1)
        self.assertEqual(view["rows"][0]["from"], "Stormwind, Elwynn")
        self.assertEqual(view["total_matching"], 1)
        self.assertEqual(view["cap"], 50)
        self.assertFalse(view["truncated"])
        self.assertEqual(
            view["gaps"],
            [{"code": "flight_time_unavailable", "count": 1},
             {"code": "cost_is_currency", "count": 1}],
        )
        self.assertTrue(view["provenance"])
        self.assertLessEqual(len(view["alt"]), 240)
        self.assertNotIn("fastest", view["alt"].lower())
        self.assertNotIn("eta", view["alt"].lower())

    def test_reverse_flight_path_wording(self):
        result = self._ask("flight path from Ironforge to Stormwind")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["view"]["legs"][0]["path_id"], 12)

    def test_fewest_legs_prefers_direct_path(self):
        # Direct path 23 (2->12) exists alongside 6+250; BFS picks fewest legs.
        result = self._ask("how do I get from Stormwind to Darkshire")
        self.assertEqual(
            [leg["path_id"] for leg in result["view"]["legs"]], [23]
        )

    def test_multi_leg_route(self):
        result = self._ask("how do I get from Alpha Field to Gamma Field")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(
            [leg["path_id"] for leg in result["view"]["legs"]], [800, 801]
        )
        self.assertEqual([r["leg"] for r in result["view"]["rows"]], [1, 2])
        self.assertIn("Beta Field", result["view"]["alt"])

    def test_no_path_is_not_found_not_clarify(self):
        result = self._ask("how do I get from Stormwind to Orgrimmar")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "route_no_path")
        self.assertIsNone(result.get("view"))
        self.assertEqual(result["intent"], "route_flight")

    def test_place_not_found(self):
        result = self._ask("how do I get from Stormwind to Nowhereville")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "route_place_not_found")
        self.assertIsNone(result.get("view"))

    def test_missing_destination_is_clarify(self):
        result = self._ask("how do I get from Stormwind")
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "route_missing_destination")
        self.assertIsNone(result.get("view"))

    def test_cross_map_route_names_reason(self):
        result = self._ask("how do I get from Stormwind to Crossmeadow")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "route_cross_map")
        self.assertIsNone(result.get("view"))

    def test_over_four_legs_is_no_path(self):
        result = self._ask("how do I get from Chain 50 to Chain 55")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "route_no_path")

    def test_ambiguous_place(self):
        result = self._ask("how do I get from Twin to Stormwind")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual(result["reason"], "route_place_ambiguous")
        self.assertIsNone(result.get("view"))
        self.assertEqual(sorted(c["id"] for c in result["candidates"]), [70, 71])

    def test_same_origin_and_destination(self):
        result = self._ask("how do I get from Stormwind to Stormwind")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["view"]["legs"], [])
        self.assertEqual(result["view"]["rows"], [])

    def test_missing_node_and_empty_paths_do_not_crash(self):
        # Fixture carries missing-node, self-loop and zero-point paths;
        # adjacency skipped them and the direct route still resolved above.
        adjacency = ask._route_adjacency(self.conn, {n["ID"] for n in ask._route_nodes(self.conn)})
        flat = {pid for edges in adjacency.values() for pid, _to in edges}
        self.assertNotIn(900, flat)
        self.assertNotIn(901, flat)
        self.assertNotIn(902, flat)
        self.assertNotIn(903, flat)

    def test_deterministic_view(self):
        query = "how do I get from Stormwind to Ironforge"
        first = self._ask(query)
        second = self._ask(query)
        self.assertEqual(
            json.dumps(first["view"], sort_keys=True),
            json.dumps(second["view"], sort_keys=True),
        )

    def test_non_route_queries_unchanged(self):
        result = self._ask("What is the item level of item 25?")
        self.assertEqual(result["intent"], "item.fact")
        self.assertIsNone(result.get("view"))


class RouteServerTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = make_route_db(self.tmp.name)
        self.conn = schema.connect(self.db)

    def tearDown(self):
        self.conn.close()
        self.tmp.cleanup()

    def test_api_envelope(self):
        payload = _ask_view(self.conn, "how do I get from Stormwind to Ironforge")
        self.assertEqual(payload["status"], "answered")
        self.assertEqual(payload["intent"], "route_flight")
        self.assertEqual(payload["view"]["kind"], "route")
        self.assertEqual(payload["view"]["mode"], "flight")
        self.assertIn("Flight from Stormwind", payload["main"])
        miss = _ask_view(self.conn, "how do I get from Stormwind to Orgrimmar")
        self.assertEqual(miss["status"], "not_found")
        self.assertIsNone(miss["view"])
        self.assertIn("No taxi path", miss["body"])
        self.assertIn("boats and zeppelins are not in the data yet", miss["body"])

    def test_api_route_view_validates_against_openapi(self):
        if yaml is None or validate is None:
            self.skipTest("test extras (yaml/jsonschema) not installed")
        from test_openapi_contract import resolve_refs

        payload = _ask_view(self.conn, "how do I get from Stormwind to Ironforge")
        spec = yaml.safe_load(
            (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8")
        )
        schema_doc = resolve_refs(
            spec["components"]["schemas"]["AskResult"], spec["components"]["schemas"]
        )
        validate(instance=payload, schema=schema_doc)

    def test_html_schematic_fallback_without_art(self):
        html = _ask_html(self.conn, "how do I get from Stormwind to Ironforge")
        self.assertIn('class="route-map"', html)
        self.assertIn("schematic", html)
        self.assertIn('role="img"', html)
        self.assertIn("<polyline", html)
        self.assertIn("Showing 1 of 1 legs.", html)
        self.assertIn("Cost is currency, not time", html)
        self.assertNotIn("/map-art/", html)

    def test_html_uses_sidecar_art_when_served(self):
        art_dir = Path(self.tmp.name) / "maps"
        (art_dir / "zone" / "art").mkdir(parents=True)
        (art_dir / "zone" / "art" / "1415.png").write_bytes(b"png")
        html = _ask_html(
            self.conn, "how do I get from Stormwind to Ironforge", map_art_dir=str(art_dir)
        )
        self.assertIn("/map-art/1415.png", html)
        self.assertNotIn("schematic grid, not client art", html)

    def test_html_no_path_draws_no_line(self):
        html = _ask_html(self.conn, "how do I get from Stormwind to Orgrimmar")
        self.assertIn("No taxi path", html)
        self.assertNotIn("<polyline", html)
        self.assertNotIn('class="route-map"', html)

    def test_html_escapes_query(self):
        html = _ask_html(self.conn, "how do I get from <script>alert(1)</script> to Ironforge")
        self.assertIn("&lt;script&gt;", html)
        self.assertNotIn("<script>alert(1)</script>", html)

    def test_html_deterministic(self):
        query = "how do I get from Stormwind to Ironforge"
        self.assertEqual(_ask_html(self.conn, query), _ask_html(self.conn, query))


class RouteHarnessTests(unittest.TestCase):
    def test_area_checks_skip_route_views(self):
        import run_ask_eval

        row = {name: "" for name in run_ask_eval.FIELDNAMES}
        row.update({
            "query": "how do I get from Stormwind to Ironforge",
            "expected_status": "answered", "intent": "route_flight",
            "expected_view_kind": "route", "expected_view_mode": "flight",
            "expected_view_uimap_id": "1415", "expected_view_path_id": "13",
            "expected_view_gap_codes": "flight_time_unavailable;cost_is_currency",
            "expected_view_truncated": "0",
        })
        result = {
            "status": "answered", "intent": "route_flight",
            "view": {
                "kind": "route", "mode": "flight", "uimap": {"id": 1415},
                "legs": [{"path_id": 13, "points": [[1, 2]]}],
                "rows": [{"leg": 1}],
                "gaps": [{"code": "flight_time_unavailable", "count": 1},
                         {"code": "cost_is_currency", "count": 1}],
                "truncated": False,
            },
        }
        failures = run_ask_eval._check_row(
            row, result, check_area=True, check_view=True
        )
        self.assertEqual(failures, [])


if __name__ == "__main__":
    unittest.main()
