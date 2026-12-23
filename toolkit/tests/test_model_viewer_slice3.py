"""3D Slice 3 viewer tests (MODEL-VIEWER-BRIEF §6, synthetic fixtures).

Pins: strict IntersectionObserver lazy-load (no rootMargin prefetch),
byte-count loading progress, error state with manifest status + Retry,
reduced-motion branch, all keyboard actions also as buttons, server
table (Name/FDID/build/source/triangles/status/manifest counts), honest
no-model wording per §3.6, no download affordance, footer edge CSS.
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

from test_model_slice import GLB_BYTES, _sha, make_model_db, make_models_dir  # noqa: E402
from notthott import server  # noqa: E402


class ModelViewerSlice3Tests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.tmp = tempfile.TemporaryDirectory()
        root = Path(cls.tmp.name)
        cls.db = str(root / "fixture.sqlite")
        make_model_db(cls.db)
        cls.models = root / "models"
        cls.sha = make_models_dir(cls.models)
        # Enrich the synthetic manifest with name + top-level counts.
        manifest_path = cls.models / "manifest.json"
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        manifest["counts"] = {"requested": 1500, "exported": 1473,
                              "no-model-in-export": 0, "export-failed": 27}
        for row in manifest["models"].values():
            row.setdefault("name", "synthetic_model.m2")
        manifest_path.write_text(json.dumps(manifest), encoding="utf-8")

    @classmethod
    def tearDownClass(cls) -> None:
        cls.tmp.cleanup()

    def section(self, kind: str, ident: int, models_dir: str | None = None) -> str:
        conn = sqlite3.connect(self.db)
        try:
            return server._model_section_html(conn, kind, ident,
                                              str(self.models) if models_dir is None else models_dir)
        finally:
            conn.close()

    def test_lazy_load_is_strict_intersection_no_prefetch(self):
        html = self.section("item", 19019)
        self.assertIn("IntersectionObserver", html)
        self.assertNotIn("rootMargin:", html)
        self.assertNotIn("240px", html)
        # Exactly one model URL reference; no list/bulk prefetch hints.
        self.assertEqual(html.count("data-model-url="), 1)

    def test_loading_progress_and_error_retry_markup(self):
        html = self.section("item", 19019)
        self.assertIn("bytes received", html)
        self.assertIn("loadedBytes", html)
        self.assertIn("manifestStatus", html)
        self.assertIn('class="model-retry" hidden>Retry', html)
        self.assertIn('data-model-status="exported"', html)
        self.assertIn('dataset.state', html)  # skeleton state hook in JS
        self.assertIn('.model-canvas-wrap[data-state="loading"]', server._SHELL_CSS)

    def test_reduced_motion_branch_present(self):
        html = self.section("item", 19019)
        self.assertIn("prefers-reduced-motion: reduce", html)
        self.assertIn("dataset.motion", html)

    def test_keyboard_surface_and_all_actions_as_buttons(self):
        html = self.section("item", 19019)
        self.assertIn('tabindex="0" role="img"', html)
        self.assertIn('canvas:focus-visible', server._SHELL_CSS)
        for action in ("left", "right", "up", "down", "in", "out", "reset"):
            self.assertIn(f'data-model-action="{action}"', html)
        self.assertIn("ArrowLeft", html)
        self.assertIn("Escape", html)

    def test_server_table_fields_and_triangles_wording(self):
        html = self.section("npc", 2671)
        for label in ("Name", "FileDataID", "Triangles", "Materials",
                      "Textures", "Status", "Build", "Source path",
                      "Manifest counts"):
            self.assertIn(f"<td>{label}</td>", html)
        self.assertIn("<td>synthetic_model.m2</td>", html)
        self.assertIn("1,473 exported of 1,500 requested", html)
        self.assertIn("<td>Triangles</td><td>292</td>", html)
        self.assertNotIn("<td>Indices</td>", html)
        self.assertIn("works without JavaScript", html)
        self.assertIn('href="/models/coverage"', html)

    def test_no_download_affordance(self):
        html = self.section("item", 19019)
        self.assertNotIn('<a href="/model-files/', html)
        self.assertNotIn("download", html.lower().split('<script type="module">')[0])

    def test_item_control_honest_state_exact_wording(self):
        html = self.section("item", 733)
        self.assertIn("No model in this client build", html)
        self.assertIn("0 ItemDisplayInfo rows", html)
        self.assertIn('href="/models/coverage"', html)
        self.assertNotIn("<canvas", html)
        self.assertNotIn("data-model-url", html)

    def test_npc_control_honest_state_exact_wording(self):
        html = self.section("npc", 1)
        self.assertIn("Not in this client build", html)
        self.assertIn("0 Creature rows", html)
        self.assertIn('href="/models/coverage"', html)
        self.assertNotIn("<canvas", html)
        self.assertNotIn("data-model-url", html)

    def test_missing_manifest_row_renders_no_model_in_export_wording(self):
        html = self.section("item", 19019, models_dir="")
        self.assertIn("No model in this client export \u2014 install-wide check pending", html)
        self.assertIn("no-model-in-export", html)
        self.assertNotIn("<canvas", html)
        self.assertNotIn("data-model-url", html)

    def test_footer_edge_css_present(self):
        html = self.section("item", 19019)
        # Footer rule lives in the shell CSS on every page; assert via page
        # builder constant instead of section html.
        self.assertIn("footer > div", server._SHELL_CSS)


if __name__ == "__main__":
    unittest.main()
