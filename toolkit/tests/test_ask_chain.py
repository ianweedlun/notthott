"""Tests for the `chain` ask view (ask-graphics Card B, brief section 1.4).

Synthetic fixtures only: a miniature world quests/quest_relations layer
(layered on the test_quest_slice v2 schema) plus the test_notthott client
fixture with one Stalvan-named item. No real export rows.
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
from test_quest_slice import COMMIT, PROV, RETRIEVED, TARGET_BUILD, WORLD_SCHEMA  # noqa: E402
from notthott import ask, schema  # noqa: E402
from notthott.server import _ask_html, _ask_view  # noqa: E402


def make_chain_dbs(directory: str) -> tuple[str, str]:
    client_path = str(Path(directory) / "export.sqlite")
    world_path = str(Path(directory) / "world.sqlite")
    make_db(client_path)
    conn = sqlite3.connect(client_path)
    try:
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, "
            "RequiredLevel, OverallQualityID, InventoryType) VALUES "
            "(934, 'Stalvan''s Reaper', 'Desc', 30, 20, 3, 21)"
        )
        conn.commit()
    finally:
        conn.close()

    world = sqlite3.connect(world_path)
    try:
        world.executescript(WORLD_SCHEMA)
        for key, value in (
            ("source_commit", COMMIT),
            ("target_build", TARGET_BUILD),
            ("retrieved_at", RETRIEVED),
        ):
            world.execute("INSERT INTO import_meta VALUES (?,?,?,?,?,?)",
                          (key, value, *PROV))
        quests = [
            (5, "Jitters' Growling Gut", 20, 10),
            (9, "No Relations Quest", 12, 44),
            (66, "The Legend of Stalvan", 28, 10),
            (67, "The Legend of Stalvan", 28, 10),
            (68, "The Legend of Stalvan", 35, 10),
            (93, "Dusky Crab Cakes", 20, 10),
            (163, "Raven Hill", 20, 10),
            (240, "Return to Jitters", 20, 10),
            (301, "Cycle One", 10, 10),
            (302, "Cycle Two", 11, 10),
            (303, "Cycle Three", 12, 10),
        ]
        world.executemany(
            "INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?,?, ?,?,?,?)",
            [(*q, "Obj.", "Desc.", "[[288]]", "[[288]]", "[288]", "[288]",
              *PROV) for q in quests],
        )
        relations = [
            # Stalvan series with mirrored pre_quest_single rows.
            (66, "next_in_chain", 67), (67, "pre_quest_single", 66),
            (67, "next_in_chain", 68), (68, "pre_quest_single", 67),
            # Quest 5 neighbourhood (mirrors the pinned export anchors).
            (5, "next_in_chain", 93), (93, "pre_quest_single", 5),
            (5, "breadcrumb", 163), (163, "breadcrumb_for", 5),
            (163, "next_in_chain", 5),
            (93, "next_in_chain", 240), (240, "pre_quest_single", 93),
            # A relation that survives dedupe as a cycle.
            (301, "next_in_chain", 302), (302, "next_in_chain", 303),
            (303, "next_in_chain", 301),
            # Notes, never edges.
            (5, "exclusive_to", 93), (5, "in_group_with", 163),
        ]
        world.executemany(
            "INSERT INTO quest_relations VALUES (?,?,?, ?,?,?,?)",
            [(*r, *PROV) for r in relations],
        )
        world.commit()
    finally:
        world.close()
    return client_path, world_path


class ChainEngineTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_chain_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close()
        self.world.close()
        self.tmp.cleanup()

    def _ask(self, query, world_conn="default"):
        return ask.ask(
            self.conn, query,
            world_conn=self.world if world_conn == "default" else world_conn,
        )

    def test_series_chain_by_shared_title(self):
        result = self._ask("what chain leads to The Legend of Stalvan")
        self.assertEqual(result["intent"], "chain")
        self.assertEqual(result["status"], "answered")
        self.assertEqual(result["entity"],
                         {"kind": "quest", "id": 66, "name": "The Legend of Stalvan"})
        view = result["view"]
        self.assertEqual(view["kind"], "chain")
        self.assertNotIn("mode", view)
        self.assertEqual(view["focus_quest"]["id"], 66)
        self.assertEqual([n["id"] for n in view["nodes"]], [66, 67, 68])
        self.assertEqual([n["col"] for n in view["nodes"]], [0, 1, 2])
        self.assertEqual(
            [(e["from"], e["to"], e["relation"], e["style"]) for e in view["edges"]],
            [(66, 67, "next_in_chain", "solid"), (67, 68, "next_in_chain", "solid")])
        self.assertFalse(view["has_cycle"])
        self.assertFalse(view["truncated"])
        self.assertEqual(view["total_matching"], 3)
        self.assertEqual(view["cap"], 200)
        self.assertEqual(view["gaps"], [{"code": "static_relation_layer_only", "count": 1}])
        self.assertTrue(view["provenance"][0].startswith("world:questie"))
        self.assertIn(TARGET_BUILD, view["provenance"][0])
        self.assertLessEqual(len(view["alt"]), 240)
        self.assertNotIn("requires", view["alt"].lower().replace("not verified requirements", ""))

    def test_immediate_successors_only(self):
        result = self._ask("what's after quest 5")
        self.assertEqual(result["intent"], "chain")
        self.assertEqual(result["status"], "answered")
        view = result["view"]
        self.assertEqual(sorted(n["id"] for n in view["nodes"]), [5, 93, 163])
        self.assertEqual(
            {(e["from"], e["to"], e["relation"], e["style"]) for e in view["edges"]},
            {(5, 93, "next_in_chain", "solid"), (5, 163, "breadcrumb", "dashed")})
        row5 = next(r for r in view["rows"] if r["id"] == 5)
        self.assertEqual(row5["next"], [93, 163])
        self.assertEqual(row5["prev"], [])

    def test_no_prerequisites_is_honest_single_node(self):
        result = self._ask("what comes before quest 66")
        self.assertEqual(result["status"], "answered")
        view = result["view"]
        self.assertEqual([n["id"] for n in view["nodes"]], [66])
        self.assertEqual(view["edges"], [])
        self.assertEqual(
            view["gaps"],
            [{"code": "chain_no_prerequisites", "count": 1},
             {"code": "static_relation_layer_only", "count": 1}])

    def test_chain_leading_to_quest_id(self):
        result = self._ask("what chain leads to quest 93")
        view = result["view"]
        self.assertEqual(sorted(n["id"] for n in view["nodes"]), [5, 93])
        self.assertEqual(
            [(e["from"], e["to"]) for e in view["edges"]], [(5, 93)])

    def test_ambiguous_cross_kind_name(self):
        result = self._ask("what chain leads to Stalvan")
        self.assertEqual(result["intent"], "chain")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual(result["reason"], "chain_ambiguous")
        self.assertIsNone(result.get("view"))
        self.assertEqual(sorted(c["id"] for c in result["candidates"]), [66, 934])
        kinds = {c["id"]: c["kind"] for c in result["candidates"]}
        self.assertEqual(kinds, {66: "quest", 934: "item"})

    def test_unknown_quest_not_found(self):
        result = self._ask("what chain leads to Nowhere")
        self.assertEqual(result["status"], "not_found")
        self.assertEqual(result["reason"], "quest_not_found")
        self.assertIsNone(result.get("view"))

    def test_cycle_is_broken_dashed_and_named(self):
        result = self._ask("what chain leads to quest 303")
        view = result["view"]
        self.assertTrue(view["has_cycle"])
        self.assertEqual(sorted(n["id"] for n in view["nodes"]), [301, 302, 303])
        self.assertEqual(len(view["edges"]), 3)
        self.assertEqual(sum(1 for e in view["edges"] if e["style"] == "dashed"), 1)
        self.assertIn({"code": "chain_cycle", "count": 1}, view["gaps"])

    def test_isolated_quest_no_relations(self):
        result = self._ask("what chain leads to quest 9")
        view = result["view"]
        self.assertEqual([n["id"] for n in view["nodes"]], [9])
        self.assertEqual(view["edges"], [])
        self.assertEqual(view["gaps"][0], {"code": "chain_no_relations", "count": 1})

    def test_world_layer_unavailable_clarifies(self):
        result = self._ask("what chain leads to quest 93", world_conn=None)
        self.assertEqual(result["status"], "clarify")
        self.assertEqual(result["reason"], "world_layer_unavailable")
        self.assertIsNone(result.get("view"))

    def test_deterministic_view(self):
        query = "what chain leads to The Legend of Stalvan"
        first = self._ask(query)
        second = self._ask(query)
        self.assertEqual(json.dumps(first["view"], sort_keys=True),
                         json.dumps(second["view"], sort_keys=True))

    def test_non_chain_queries_unchanged(self):
        result = self._ask("What is the item level of item 25?")
        self.assertEqual(result["intent"], "item.fact")
        self.assertIsNone(result.get("view"))


class ChainServerTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db, self.world_db = make_chain_dbs(self.tmp.name)
        self.conn = schema.connect(self.db)
        self.world = sqlite3.connect(f"file:{self.world_db}?mode=ro", uri=True)
        self.world.row_factory = sqlite3.Row

    def tearDown(self):
        self.conn.close()
        self.world.close()
        self.tmp.cleanup()

    def test_api_envelope(self):
        payload = _ask_view(self.conn, "what chain leads to The Legend of Stalvan", self.world)
        self.assertEqual(payload["status"], "answered")
        self.assertEqual(payload["intent"], "chain")
        self.assertEqual(payload["view"]["kind"], "chain")
        self.assertIn("Quest chain", payload["main"])
        miss = _ask_view(self.conn, "what chain leads to Stalvan", self.world)
        self.assertEqual(miss["status"], "ambiguous")
        self.assertIsNone(miss["view"])
        self.assertEqual(sorted(c["id"] for c in miss["candidates"]), [66, 934])
        self.assertEqual(miss["trace"][0], "chain · Stalvan (unresolved)")
        self.assertNotIn("#None", json.dumps(miss))
        # Unresolved status keeps the fragment name, never a stringified None.
        not_found = _ask_view(self.conn, "what chain leads to Nowhere", self.world)
        self.assertEqual(not_found["trace"][0], "chain · Nowhere (unresolved)")
        self.assertNotIn("#None", json.dumps(not_found))

    def test_api_chain_view_validates_against_openapi(self):
        if yaml is None or validate is None:
            self.skipTest("test extras (yaml/jsonschema) not installed")
        from test_openapi_contract import resolve_refs

        payload = _ask_view(self.conn, "what's after quest 5", self.world)
        spec = yaml.safe_load(
            (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8")
        )
        schema_doc = resolve_refs(
            spec["components"]["schemas"]["AskResult"], spec["components"]["schemas"]
        )
        validate(instance=payload, schema=schema_doc)

    def test_html_dag_table_and_list(self):
        html = _ask_html(self.conn, "what chain leads to The Legend of Stalvan", self.world)
        self.assertIn('class="chain-dag"', html)
        self.assertIn('role="img"', html)
        self.assertIn("chain-svg", html)
        self.assertIn('href="/quests/66"', html)
        self.assertIn("●", html)
        self.assertIn('class="chain-table"', html)
        self.assertIn('class="chain-list"', html)
        self.assertIn("static world relation layer only", html)

    def test_html_no_prerequisite_case(self):
        html = _ask_html(self.conn, "what comes before quest 66", self.world)
        self.assertIn("No prerequisite quest is recorded", html)
        self.assertIn("no prerequisite recorded (1)", html)

    def test_empty_chain_view_renders_nothing(self):
        from notthott.server import _ask_view_html

        self.assertEqual(_ask_view_html({"kind": "chain"}), "")

    def test_html_ambiguous_draws_no_graphic(self):
        html = _ask_html(self.conn, "what chain leads to Stalvan", self.world)
        self.assertNotIn("chain-svg", html)
        self.assertNotIn("chain-dag", html)
        self.assertIn("chain · Stalvan (unresolved)", html)
        self.assertNotIn("#None", html)

    def test_html_escapes_query(self):
        html = _ask_html(
            self.conn, "what chain leads to <script>alert(1)</script>", self.world)
        self.assertIn("&lt;script&gt;", html)
        self.assertNotIn("<script>alert(1)</script>", html)

    def test_html_deterministic(self):
        query = "what chain leads to The Legend of Stalvan"
        self.assertEqual(_ask_html(self.conn, query, self.world),
                         _ask_html(self.conn, query, self.world))


class ChainHarnessTests(unittest.TestCase):
    def test_route_and_area_checks_skip_chain_views(self):
        import run_ask_eval

        row = {name: "" for name in run_ask_eval.FIELDNAMES}
        row.update({
            "query": "what chain leads to The Legend of Stalvan",
            "expected_status": "answered", "intent": "chain",
            "entity_kind": "quest", "entity_id": "66",
            "expected_view_kind": "chain",
            "expected_view_focus_kind": "quest",
            "expected_view_focus_id": "66",
            "expected_view_node_count": "13",
            "expected_view_edge_count": "12",
            "expected_view_gap_codes": "static_relation_layer_only",
            "expected_view_truncated": "0",
        })
        result = {
            "status": "answered", "intent": "chain",
            "entity": {"kind": "quest", "id": 66},
            "missing": [],
            "view": {
                "kind": "chain",
                "focus_quest": {"id": 66},
                "nodes": [{}] * 13,
                "edges": [{}] * 12,
                "rows": [],
                "gaps": [{"code": "static_relation_layer_only", "count": 1}],
                "truncated": False,
            },
        }
        failures = run_ask_eval._check_row(
            row, result, check_area=True, check_view=True, check_suggestions=True
        )
        self.assertEqual(failures, [])


if __name__ == "__main__":
    unittest.main()
