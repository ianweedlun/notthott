"""Tests for the typed ask-view envelope (ASK-GRAPHICS-BRIEF Card A).

HTTP contract: `view` is present only on answered/partial, carries the
shared fields, and is null for not_found/ambiguous/clarify/error. The
engine's internal area view keeps candidates/suggestions for eval-05.
Synthetic fixtures only (see test_ask_area.make_area_dbs).
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.parse
import urllib.request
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

from test_ask_area import make_area_dbs  # noqa: E402
from notthott import ask, schema  # noqa: E402
from notthott.server import _ask_envelope_view, _ask_html, _ask_view, _ask_view_html, make_server  # noqa: E402


class EnvelopeHelperTests(unittest.TestCase):
    def test_caps_match_brief(self):
        self.assertEqual(ask.VIEW_CAPS, {"area": 50, "map": 120, "route": 50, "chain": 200})

    def test_cap_and_gap_helpers(self):
        shown, truncated = ask._cap_view_rows(list(range(60)), 50)
        self.assertEqual((len(shown), truncated), (50, True))
        shown, truncated = ask._cap_view_rows([1, 2], 50)
        self.assertEqual((shown, truncated), ([1, 2], False))
        self.assertEqual(
            ask._view_gap_list([("a", 0), ("b", None), ("c", 3)]),
            [{"code": "b", "count": None}, {"code": "c", "count": 3}],
        )

    def test_sort_view_points_is_kind_id_index(self):
        points = [
            {"kind": "npc", "id": 5, "index": 1},
            {"kind": "flight", "id": 9, "index": 0},
            {"kind": "npc", "id": 5, "index": 0},
            {"kind": "npc", "id": 2, "index": 7},
        ]
        ordered = ask._sort_view_points(points)
        self.assertEqual(
            [(p["kind"], p["id"], p["index"]) for p in ordered],
            [("flight", 9, 0), ("npc", 2, 7), ("npc", 5, 0), ("npc", 5, 1)],
        )

    def test_envelope_null_off_answered_partial(self):
        view = {"kind": "area", "total_matching": 3}
        for status in ("not_found", "ambiguous", "clarify", "error"):
            self.assertIsNone(_ask_envelope_view(status, view), status)
        self.assertIsNone(_ask_envelope_view("answered", None))

    def test_envelope_fills_shared_fields_without_overwriting(self):
        out = _ask_envelope_view("partial", {"kind": "chain", "total_matching": 250})
        self.assertEqual(out["cap"], 200)
        self.assertTrue(out["truncated"])
        self.assertEqual(out["alt"], "")
        self.assertEqual(out["rows"], [])
        self.assertEqual(out["gaps"], [])
        self.assertEqual(out["provenance"], [])
        kept = _ask_envelope_view(
            "answered",
            {"kind": "map", "cap": 7, "alt": "x", "truncated": False, "total_matching": 9},
        )
        self.assertEqual(kept["cap"], 7)
        self.assertEqual(kept["alt"], "x")
        self.assertFalse(kept["truncated"])

    def test_dispatch_shell(self):
        self.assertEqual(_ask_view_html(None), "")
        self.assertEqual(_ask_view_html({}), "")
        self.assertEqual(_ask_view_html({"kind": "map"}), "")  # renderer lands later
        self.assertNotEqual(_ask_view_html({"kind": "route"}), "")  # Card C renderer
        route_html = _ask_view_html({"kind": "route"})
        self.assertNotIn('font-size="44"', route_html)  # QA-19 RED-1
        self.assertIn('font-size="22"', route_html)
        self.assertEqual(_ask_view_html({"kind": "chain"}), "")
        self.assertEqual(_ask_view_html({"kind": "bogus"}), "")


class EnvelopeServerTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_area_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close(); self.world.close(); self.tmp.cleanup()

    def test_answered_area_view_has_shared_fields(self):
        payload = _ask_view(
            self.conn, "What can I do at level 24 in Redridge Mountains?", self.world
        )
        self.assertEqual(payload["status"], "answered")
        view = payload["view"]
        self.assertEqual(view["kind"], "area")
        self.assertEqual(view["alt"], "3 quests in Redridge Mountains")
        self.assertLessEqual(len(view["alt"]), 240)
        self.assertIsInstance(view["rows"], list)
        self.assertEqual(view["total_matching"], 3)
        self.assertEqual(view["cap"], 50)
        self.assertFalse(view["truncated"])
        self.assertTrue(all(isinstance(g["code"], str) for g in view["gaps"]))
        self.assertTrue(view["gaps"])
        self.assertIsInstance(view["provenance"], list)
        self.assertTrue(view["provenance"])

    def test_view_null_for_miss_statuses(self):
        cases = [
            ("What quests are in Atlantis at level 20?", "not_found"),
            ("What can I do at level 60 in Redridge Mountains?", "not_found"),
            ("What quests are in Westfall at level 15?", "ambiguous"),
            ("What quests are in Redridge Mountains at level 99?", "clarify"),
            ("What is the item level of Flying Pig?", "not_found"),
        ]
        for query, status in cases:
            payload = _ask_view(self.conn, query, self.world)
            self.assertEqual(payload["status"], status, query)
            self.assertIsNone(payload["view"], query)

    def test_view_null_for_error_and_non_area_answer(self):
        self.assertEqual(_ask_view(self.conn, "", self.world)["status"], "error")
        self.assertIsNone(_ask_view(self.conn, "", self.world)["view"])
        answered = _ask_view(self.conn, "What is the item level of item 25?", self.world)
        self.assertEqual(answered["status"], "answered")
        self.assertIsNone(answered["view"])  # no typed view for item.fact

    def test_no_new_top_level_keys(self):
        payload = _ask_view(
            self.conn, "What can I do at level 24 in Redridge Mountains?", self.world
        )
        self.assertEqual(
            set(payload),
            {"query", "status", "intent", "reason", "main", "body", "trace",
             "candidates", "suggestions", "rank", "view", "session_mode",
             "session_note", "build", "hotfix", "exported_at"},
        )

    def test_deterministic_view_and_html(self):
        query = "What can I do at level 24 in Redridge Mountains?"
        first = _ask_view(self.conn, query, self.world)
        second = _ask_view(self.conn, query, self.world)
        self.assertEqual(
            json.dumps(first["view"], sort_keys=True),
            json.dumps(second["view"], sort_keys=True),
        )
        self.assertEqual(
            _ask_html(self.conn, query, self.world),
            _ask_html(self.conn, query, self.world),
        )

    def test_html_dispatch_still_renders_area_miss_chips(self):
        html = _ask_html(
            self.conn, "What can I do at level 60 in Redridge Mountains?", self.world
        )
        self.assertIn("Eastern Plaguelands (3)", html)


class EnvelopeContractTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_area_dbs(self.tmp.name)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.httpd = make_server(self.db, self.audit, "127.0.0.1", 0, world_db=self.world_db)
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown(); self.tmp.cleanup()

    def _get(self, path):
        url = f"http://127.0.0.1:{self.port}{path}"
        with urllib.request.urlopen(url, timeout=5) as resp:
            return resp.status, json.loads(resp.read().decode())

    def test_http_area_view_validates_against_openapi(self):
        q = urllib.parse.quote("What can I do at level 24 in Redridge Mountains?")
        status, data = self._get(f"/api/v1/ask?q={q}")
        self.assertEqual(status, 200)
        self.assertEqual(data["view"]["kind"], "area")
        if yaml is not None and validate is not None:
            from test_openapi_contract import resolve_refs
            spec = yaml.safe_load(
                (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8")
            )
            schema_doc = resolve_refs(
                spec["components"]["schemas"]["AskResult"], spec["components"]["schemas"]
            )
            validate(instance=data, schema=schema_doc)

    def test_http_view_null_on_not_found(self):
        q = urllib.parse.quote("What quests are in Atlantis at level 20?")
        status, data = self._get(f"/api/v1/ask?q={q}")
        self.assertEqual(status, 200)
        self.assertEqual(data["status"], "not_found")
        self.assertIsNone(data["view"])


class CheckViewHarnessTests(unittest.TestCase):
    """run_ask_eval.check_view: header-gated, empty kind asserts null."""

    def _row(self, **overrides):
        import run_ask_eval
        row = {name: "" for name in run_ask_eval.FIELDNAMES}
        row.update({"query": "q", "expected_status": "answered"})
        row.update(overrides)
        return row

    def _result(self, view, status="answered"):
        return {"status": status, "intent": "map_locate", "view": view}

    def test_matching_view_passes(self):
        import run_ask_eval
        row = self._row(
            expected_view_kind="map", expected_view_mode="locate",
            expected_view_zone_id="10", expected_view_uimap_id="1431",
            expected_view_focus_kind="npc", expected_view_focus_id="288",
            expected_view_pin_count="1", expected_view_truncated="0",
        )
        view = {
            "kind": "map", "mode": "locate",
            "zone": {"id": 10, "uimap_id": 1431},
            "focus": {"entity": {"kind": "npc", "id": 288}, "label": "Jitters"},
            "layers": [{"points": [{"x": 18.38, "y": 56.37}]}],
            "rows": [], "gaps": [], "truncated": False,
        }
        self.assertEqual(run_ask_eval._check_row(row, self._result(view), check_view=True), [])

    def test_empty_kind_asserts_null(self):
        import run_ask_eval
        row = self._row(expected_status="not_found")
        self.assertEqual(
            run_ask_eval._check_row(row, self._result(None, "not_found"), check_view=True), []
        )
        failures = run_ask_eval._check_row(
            row, self._result({"kind": "map"}, "not_found"), check_view=True
        )
        self.assertTrue(any("expected null" in failure for failure in failures))

    def test_gap_and_truncated_mismatches_fail(self):
        import run_ask_eval
        row = self._row(
            expected_view_kind="chain", expected_view_node_count="2",
            expected_view_edge_count="1",
            expected_view_gap_codes="chain_no_prerequisites",
            expected_view_truncated="1",
        )
        view = {
            "kind": "chain", "nodes": [{"id": 5}, {"id": 93}],
            "edges": [{"from": 5, "to": 93}], "gaps": [], "truncated": False,
        }
        failures = run_ask_eval._check_row(row, self._result(view), check_view=True)
        self.assertTrue(any("expected_view_gap_codes" in failure for failure in failures))
        self.assertTrue(any("expected_view_truncated" in failure for failure in failures))

    def test_gated_off_means_no_view_checks(self):
        import run_ask_eval
        row = self._row(expected_view_kind="map")
        self.assertEqual(run_ask_eval._check_row(row, self._result(None)), [])

    def test_fieldnames_include_view_columns(self):
        import run_ask_eval
        for column in (
            "expected_view_kind", "expected_view_mode", "expected_view_zone_id",
            "expected_view_uimap_id", "expected_view_focus_kind",
            "expected_view_focus_id", "expected_view_pin_count",
            "expected_view_path_id", "expected_view_path_points",
            "expected_view_node_count", "expected_view_edge_count",
            "expected_view_gap_codes", "expected_view_truncated",
        ):
            self.assertIn(column, run_ask_eval.FIELDNAMES)


if __name__ == "__main__":
    unittest.main()
