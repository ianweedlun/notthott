"""Structural and baseline guards for the server.py decomposition (Option B)."""

from __future__ import annotations

import ast
import json
import unittest
from pathlib import Path

from notthott import routes

_TOOLKIT_ROOT = Path(__file__).resolve().parent.parent
_SERVER_PY = _TOOLKIT_ROOT / "notthott" / "server.py"
_HASH_MANIFEST = Path(__file__).resolve().with_name("control_route_hashes.json")


class ServerDecompositionStructuralTests(unittest.TestCase):
    def test_handle_get_is_thin_dispatcher(self) -> None:
        src = _SERVER_PY.read_text(encoding="utf-8")
        tree = ast.parse(src)
        handle_get = None
        for node in tree.body:
            if isinstance(node, ast.ClassDef) and node.name == "SliceHandler":
                for item in node.body:
                    if isinstance(item, ast.FunctionDef) and item.name == "_handle_get":
                        handle_get = item
                        break
        self.assertIsNotNone(handle_get)
        assert handle_get is not None
        assert handle_get.end_lineno is not None
        line_count = handle_get.end_lineno - handle_get.lineno + 1
        self.assertLessEqual(line_count, 120, f"_handle_get is {line_count} lines (max 120)")
        body_src = ast.get_source_segment(src, handle_get) or ""
        self.assertIn("dispatch_pre_db", body_src)
        self.assertIn("dispatch_db", body_src)
        self.assertNotIn('path == "/', body_src)

    def test_routes_registry_order_and_uniqueness(self) -> None:
        names = [r.name for r in routes.ROUTES]
        self.assertGreaterEqual(len(names), 39)
        self.assertEqual(len(names), len(set(names)), "Duplicate route names in ROUTES")
        self.assertEqual(names[-1], "misc.not_found")
        self.assertLess(names.index("api.not_found"), names.index("records.item_or_spell"))
        self.assertLess(names.index("reputation.index"), names.index("index.plurals"))
        self.assertLess(names.index("records.item_sets_index"), names.index("records.item_set"))

    def test_dummy_surface_registers_without_touching_handle_get(self) -> None:
        before_src = _SERVER_PY.read_text(encoding="utf-8")
        calls: list[str] = []

        def _dummy_handler(ctx: routes.RequestContext) -> None:
            calls.append(ctx.path)

        dummy_route = routes.Route(
            name="dummy.structural_probe",
            matcher=lambda p: p == "/__dummy_structural_probe__",
            handler=_dummy_handler,
        )
        original = list(routes.ROUTES)
        try:
            # Insert before the catch-all 404 fallback.
            routes.ROUTES.insert(-1, dummy_route)
            ctx = routes.RequestContext(handler=None, path="/__dummy_structural_probe__", qs={})
            handled = routes.dispatch_db(ctx)
            self.assertTrue(handled)
            self.assertEqual(calls, ["/__dummy_structural_probe__"])
        finally:
            routes.ROUTES[:] = original

        after_src = _SERVER_PY.read_text(encoding="utf-8")
        self.assertEqual(before_src, after_src)

    def test_surface_modules_import_cleanly(self) -> None:
        from notthott import (  # noqa: F401
            api_surface,
            ask_surface,
            coverage_surface,
            index_surface,
            misc_surface,
            records_surface,
            reputation_surface,
            search_surface,
            static_surface,
            zones_surface,
        )
        self.assertTrue(callable(records_surface._detail_html))
        self.assertTrue(callable(zones_surface._zone_record))
        self.assertTrue(callable(zones_surface._zone_candidates))

    def test_control_route_hash_manifest_present(self) -> None:
        data = json.loads(_HASH_MANIFEST.read_text(encoding="utf-8"))
        self.assertEqual(len(data["routes"]), 26)
        norm_routes = [k for k, v in data["routes"].items() if v.get("normalized_retrieved_at")]
        self.assertEqual(sorted(norm_routes), ["/api/v1/coverage", "/coverage"])


if __name__ == "__main__":
    unittest.main()
