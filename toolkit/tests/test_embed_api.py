"""Free API + embed contract tests (FEATURES §6.6, owner ruling Q6).

Six contract tests: (1) the public OpenAPI spec route, (2) the embed script
route, (3) tooltip JSON for each of the five live kinds, (4) unknown IDs are
404, (5) no write methods, (6) attribution text present. Fixtures are the
synthetic client+world miniatures from test_quest_slice; no real export data.
"""

from __future__ import annotations

import json
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from test_quest_slice import make_client_db, make_world_db  # noqa: E402
from notthott.server import EMBED_ATTRIBUTION, make_server  # noqa: E402


TOOLKIT = Path(__file__).resolve().parents[1]

# (kind, api path, record page prefix, display-name field, fixture id)
KINDS = [
    ("item", "/api/v1/items/25", "items", "name", 25),
    ("spell", "/api/v1/spells/2", "spells", "name", 2),
    ("quest", "/api/v1/quests/9001", "quests", "title", 9001),
    ("npc", "/api/v1/npcs/111", "npcs", "name", 111),
    ("object", "/api/v1/objects/555", "objects", "name", 555),
]

API_PATHS = {
    "/api/v1/items/{itemId}",
    "/api/v1/spells/{spellId}",
    "/api/v1/quests/{questId}",
    "/api/v1/npcs/{npcId}",
    "/api/v1/objects/{objectId}",
    "/api/v1/search",
    "/api/v1/ask",
    "/api/v1/manifest",
}


class EmbedApiContractTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_client_db(self.db)
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_world_db(self.world)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self.httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, world_db=self.world,
        )
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)
        self.tmp.cleanup()

    def _request(self, path, method="GET", data=None):
        url = f"http://127.0.0.1:{self.port}{path}"
        req = urllib.request.Request(url, method=method, data=data)
        try:
            with urllib.request.urlopen(req, timeout=5) as resp:
                return resp.status, resp.headers, resp.read().decode("utf-8")
        except urllib.error.HTTPError as exc:
            body = exc.read().decode("utf-8")
            headers = exc.headers
            exc.close()
            return exc.code, headers, body

    def _get_json(self, path):
        status, headers, body = self._request(path)
        return status, headers, (json.loads(body) if body else {}), body

    def test_1_openapi_spec_route_200_and_content_type(self):
        status, headers, data, _ = self._get_json("/api/v1/openapi.json")
        self.assertEqual(status, 200)
        self.assertTrue(
            headers.get_content_type() == "application/json",
            headers.get("Content-Type"),
        )
        self.assertEqual(headers.get("Access-Control-Allow-Origin"), "*")
        self.assertNotIn("access-control-allow-credentials", {k.lower() for k in headers.keys()})
        self.assertEqual(data["openapi"], "3.1.0")
        self.assertTrue(API_PATHS.issubset(set(data["paths"])))
        self.assertIn("/api/v1/openapi.json", data["paths"])
        self.assertIn("/embed/tooltips.js", data["paths"])
        self.assertIn("/embed", data["paths"])
        # The served spec is generated from toolkit/openapi.yaml: when PyYAML
        # is available (test extras), the two must agree exactly.
        try:
            import yaml
        except ImportError:
            self.skipTest("PyYAML unavailable; generation freshness not checked")
        spec_yaml = yaml.safe_load((TOOLKIT / "openapi.yaml").read_text(encoding="utf-8"))
        self.assertEqual(data, spec_yaml)

    def test_2_embed_script_route_and_content_type(self):
        status, headers, body = self._request("/embed/tooltips.js")
        self.assertEqual(status, 200)
        self.assertEqual(headers.get_content_type(), "text/javascript")
        self.assertEqual(headers.get("Access-Control-Allow-Origin"), "*")
        # The script wires the documented attribute and fetches the JSON API
        # from its own origin, credential-free.
        self.assertIn("data-notthott", body)
        self.assertIn("/api/v1/", body)
        self.assertIn("credentials: 'omit'", body)
        self.assertNotIn("localStorage", body)
        for plural in ("items", "spells", "quests", "npcs", "objects"):
            self.assertIn(plural, body)
        # HEAD is served like GET, without a body.
        status, headers, head_body = self._request("/embed/tooltips.js", method="HEAD")
        self.assertEqual(status, 200)
        self.assertEqual(head_body, "")
        self.assertGreater(int(headers.get("Content-Length", 0)), 0)

    def test_3_tooltip_json_per_kind(self):
        for kind, path, record_prefix, name_field, ident in KINDS:
            with self.subTest(kind=kind):
                status, _, data, _ = self._get_json(path)
                self.assertEqual(status, 200, path)
                self.assertEqual(data["kind"], kind)
                self.assertEqual(data["id"], ident)
                # The fields the tooltip script renders from: a display name,
                # key facts, and the build for the provenance line.
                self.assertTrue(data["fields"].get(name_field), data["fields"])
                self.assertEqual(data["build"]["version"], "1.60.1.71542")
                self.assertIn("provenance", data)
                self.assertNotEqual(data["availability"], "not_available")
        # Quality colour comes from the data: item 25 is quality 1 (common).
        _, _, data, _ = self._get_json("/api/v1/items/25")
        self.assertEqual(data["fields"]["quality_id"], 1)

    def test_4_unknown_id_is_404(self):
        for path in (
            "/api/v1/items/999999",
            "/api/v1/spells/999999",
            "/api/v1/quests/999999",
            "/api/v1/npcs/999999",
            "/api/v1/objects/999999",
        ):
            with self.subTest(path=path):
                status, _, data, _ = self._get_json(path)
                self.assertEqual(status, 404, path)
                self.assertEqual(data["availability"], "not_available")

    def test_5_no_write_methods(self):
        # The served spec declares GET only, for every path.
        _, _, spec, _ = self._get_json("/api/v1/openapi.json")
        for path, ops in spec["paths"].items():
            self.assertEqual(set(ops), {"get"}, f"{path}: {sorted(ops)}")
        # Write attempts against the API and the embed routes never succeed.
        for path in (
            "/api/v1/items/25",
            "/api/v1/search?q=worn",
            "/api/v1/openapi.json",
            "/embed/tooltips.js",
            "/embed",
        ):
            for method in ("POST", "PUT", "DELETE", "PATCH"):
                status, _, _ = self._request(path, method=method, data=b"x=1")
                self.assertNotEqual(status, 200, f"{method} {path}")
                self.assertIn(status, (404, 405, 501), f"{method} {path} -> {status}")
        # CORS preflight advertises GET/HEAD only, on API and embed script.
        for path in ("/api/v1/items/25", "/embed/tooltips.js", "/api/v1/openapi.json"):
            status, headers, _ = self._request(path, method="OPTIONS")
            self.assertEqual(status, 204, path)
            methods = {
                m.strip()
                for m in headers.get("Access-Control-Allow-Methods", "").split(",")
                if m.strip()
            }
            self.assertEqual(methods, {"GET", "HEAD"}, path)
            self.assertNotIn(
                "access-control-allow-credentials",
                {k.lower() for k in headers.keys()},
            )

    def test_6_attribution_text_present(self):
        self.assertEqual(
            EMBED_ATTRIBUTION, "Data: Notthott · WoW: Forever 1.60.1.71619"
        )
        status, headers, body = self._request("/embed/tooltips.js")
        self.assertEqual(status, 200)
        self.assertIn(EMBED_ATTRIBUTION, body)
        self.assertIn("Data: Notthott · WoW: Forever ", body)

        status, headers, page = self._request("/embed")
        self.assertEqual(status, 200)
        self.assertEqual(headers.get_content_type(), "text/html")
        # The docs page renders the served DB's build (fixture meta), not the fallback constant.
        self.assertIn("Data: Notthott \u00b7 WoW: Forever 1.60.1.71542", page)
        self.assertIn("/api/v1/openapi.json", page)
        self.assertIn("/embed/tooltips.js", page)
        for kind, _, _, _, ident in KINDS:
            self.assertIn(f'data-notthott="{kind}:', page)
        self.assertIn("item:19019", page)


if __name__ == "__main__":
    unittest.main()
